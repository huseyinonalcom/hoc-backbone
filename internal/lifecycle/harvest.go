package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/adapterclient"
	"github.com/huseyinonalcom/hoc-backbone/internal/assemble"
	"github.com/huseyinonalcom/hoc-backbone/internal/cache"
	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/scan"
	"github.com/huseyinonalcom/hoc-backbone/internal/version"
)

// harvestOutcome is the S2 result across all enabled languages.
type harvestOutcome struct {
	records      []adapterclient.HarvestRecord
	descs        map[string]adapterclient.Describe
	missing      map[string]string
	crashed      map[string]bool
	warnings     []assemble.ConfigWarning
	trackedTypes []string
}

// harvestAll runs S2: per-language adapter harvest (§6.4–§6.5) with
// the §23 harvest cache. The kernel groups scanned filepaths by
// language (declared per directory, else by extension) and hands
// each group to the adapter bridge; the bridge routes it to the
// payload. The kernel locates only the bridge, never a payload.
// There is no in-process path for any language.
func harvestAll(root string, cfg *config.Config, scanRes *scan.Result, overlays map[string][]byte, noCache bool, loweredBytes []byte, cancelled func() bool) harvestOutcome {
	// Cancellation (§22.3): cancelled is polled into a context so a
	// superseded LSP run stops mid-harvest (bridge processes are
	// killed), not only at the post-harvest checkpoint.
	hctx, hcancel := context.WithCancel(context.Background())
	defer hcancel()
	if cancelled != nil {
		go func() {
			t := time.NewTicker(10 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-hctx.Done():
					return
				case <-t.C:
					if cancelled() {
						hcancel()
						return
					}
				}
			}
		}()
	}
	out := harvestOutcome{
		descs:   map[string]adapterclient.Describe{},
		missing: map[string]string{},
		crashed: map[string]bool{},
	}
	byLang := map[string][]string{}
	for _, f := range scanRes.Files {
		for _, lang := range f.Languages {
			byLang[lang] = append(byLang[lang], f.Path)
		}
	}
	langs := make([]string, 0, len(byLang))
	for lang := range byLang {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	// Tracked types in wire order (sorted by node type, as before).
	specs := trackedTypeSpecs(cfg)
	for _, tt := range specs {
		out.trackedTypes = append(out.trackedTypes, tt.NodeType)
	}
	trackedWire := make([]map[string]string, 0, len(specs))
	for _, tt := range specs {
		trackedWire = append(trackedWire, map[string]string{"signature": tt.Type, "nodeType": tt.NodeType})
	}
	timeout := 0
	if cfg.Limits != nil && cfg.Limits.AdapterTimeout != nil {
		timeout = *cfg.Limits.AdapterTimeout
	}
	kernelExe, _ := os.Executable()
	env := os.Environ()
	scanSet := make([]string, 0, len(scanRes.Files))
	for _, f := range scanRes.Files {
		scanSet = append(scanSet, f.Path)
	}
	sort.Strings(scanSet)

	bridge, tried := adapterclient.LocateBridge(kernelExe, env)
	for _, lang := range langs {
		if hctx.Err() != nil {
			break // cancelled between languages
		}
		scope := byLang[lang]
		if len(scope) == 0 {
			continue
		}
		sort.Strings(scope)
		settings := map[string]any{
			"extensions":   scan.EnabledLanguages()[lang],
			"trackedTypes": trackedWire,
		}
		var desc *adapterclient.Describe
		status := adapterclient.DescribeMissing
		if bridge != "" {
			d, derr := adapterclient.DescribeAdapter(bridge, lang)
			status = adapterclient.CheckDescribe(d, derr, lang)
			if status == adapterclient.DescribeOK {
				desc = d
			}
		}
		if status != adapterclient.DescribeOK {
			out.missing[lang] = "adapter-missing"
			id := "backbone/adapter/missing"
			if status == adapterclient.DescribeIncompatible {
				id = "backbone/adapter/incompatible"
			}
			out.warnings = append(out.warnings, assemble.ConfigWarning{
				ID: id, Key: lang, Kind: "adapter",
				Message: fmt.Sprintf("no usable %s adapter; tried: %s", lang, strings.Join(tried, ", ")),
				Detail:  lang,
			})
			continue
		}
		out.descs[lang] = *desc
		req := adapterclient.HarvestRequest{
			Protocol: adapterclient.ProtocolVersion, Op: "harvest",
			RepoRoot: root, Language: lang, Scope: scope, Settings: settings,
		}
		if len(overlays) > 0 {
			for _, ov := range overlayList(root, scope, overlays) {
				req.Overlays = append(req.Overlays, ov)
			}
		}
		cacheEnabled := !noCache && len(overlays) == 0
		recs, crashed := harvestViaTransport(hctx, bridge, lang, req, timeout, transportCache{
			enabled:      cacheEnabled,
			cacheDir:     filepath.Join(root, ".backbone", "cache", "harvest"),
			root:         root,
			scanSet:      scanSet,
			loweredBytes: loweredBytes,
			desc:         desc,
		})
		out.records = append(out.records, recs...)
		if crashed {
			out.crashed[lang] = true
		}
	}
	return out
}

func overlayList(root string, scope []string, overlays map[string][]byte) []adapterclient.Overlay {
	scopeSet := map[string]bool{}
	for _, rel := range scope {
		scopeSet[rel] = true
	}
	var out []adapterclient.Overlay
	for abs, text := range overlays {
		rel, err := filepath.Rel(root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		rel = filepath.ToSlash(rel)
		if scopeSet[rel] {
			out = append(out, adapterclient.Overlay{Path: rel, Text: string(text)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// --- transport + cache (§6.5, §23) ---

type transportCache struct {
	enabled      bool
	cacheDir     string
	root         string
	scanSet      []string
	loweredBytes []byte
	desc         *adapterclient.Describe
	env          []string
}

// harvestObserver is nil outside benchmarks. kind is "full" (cache off
// or cold manifest miss), "probe" (empty emit), "emit" (changed units),
// or "rehash" (unit keys and cache loads); n is the emit or unit count.
var harvestObserver func(kind string, n int, d time.Duration)

func observe(kind string, n int, start time.Time) {
	if harvestObserver != nil {
		harvestObserver(kind, n, time.Since(start))
	}
}

type unitEntry struct {
	Members     []string                      `json:"members"`
	Files       []adapterclient.HarvestRecord `json:"files"`
	Diagnostics []adapterclient.HarvestRecord `json:"diagnostics"`
}

type harvestManifest struct {
	Packages []adapterclient.HarvestRecord `json:"packages"`
	Units    []adapterclient.HarvestRecord `json:"units"`
}

func harvestViaTransport(ctx context.Context, bridge, lang string, req adapterclient.HarvestRequest, timeout int, tc transportCache) ([]adapterclient.HarvestRecord, bool) {
	if !tc.enabled {
		r := req
		r.Emit = append([]string(nil), req.Scope...)
		start := time.Now()
		recs, err := adapterclient.HarvestContext(ctx, bridge, lang, r, timeout)
		observe("full", len(r.Emit), start)
		return recs, err != nil
	}
	tc.env = closureEnv()
	memo := map[string]*string{}
	mkey, merr := manifestKeyFor(tc, lang)
	var manifest harvestManifest
	hasManifest := false
	if merr == nil {
		if data, ok := cache.LoadEntry(tc.cacheDir, mkey); ok {
			if err := json.Unmarshal(data, &manifest); err == nil && len(manifest.Units) > 0 {
				hasManifest = true
			}
		}
	}
	if !hasManifest {
		// Cold cache (no manifest): one full harvest populates both
		// the unit entries and the manifest.
		r := req
		r.Emit = append([]string(nil), req.Scope...)
		start := time.Now()
		recs, err := adapterclient.HarvestContext(ctx, bridge, lang, r, timeout)
		observe("full", len(r.Emit), start)
		if err == nil {
			unitKeys := keysForUnits(tc, recs, memo)
			storeUnits(tc, recs, unitKeys)
			if merr == nil {
				saveManifest(tc.cacheDir, mkey, recs)
			}
		}
		return recs, err != nil
	}

	// Warm path: rehash the manifest's read sets and load cached units
	// before starting any adapter process.
	start := time.Now()
	cachedFiles := map[string]adapterclient.HarvestRecord{}
	var cachedDiags []adapterclient.HarvestRecord
	var emitNeeded []string
	for _, rec := range manifest.Units {
		if rec.Uncacheable {
			emitNeeded = append(emitNeeded, rec.Members...)
			continue
		}
		key, kerr := unitKeyFor(tc, rec, memo)
		if kerr != nil {
			emitNeeded = append(emitNeeded, rec.Members...)
			continue
		}
		data, ok := cache.LoadEntry(tc.cacheDir, key)
		if !ok {
			emitNeeded = append(emitNeeded, rec.Members...)
			continue
		}
		var entry unitEntry
		if err := json.Unmarshal(data, &entry); err != nil || !equalStrings(entry.Members, rec.Members) {
			emitNeeded = append(emitNeeded, rec.Members...)
			continue
		}
		for _, f := range entry.Files {
			cachedFiles[f.Path] = f
		}
		cachedDiags = append(cachedDiags, entry.Diagnostics...)
	}
	observe("rehash", len(manifest.Units), start)
	requestLevel := make([]adapterclient.HarvestRecord, 0, len(manifest.Packages)+len(manifest.Units))
	requestLevel = append(requestLevel, manifest.Packages...)
	requestLevel = append(requestLevel, manifest.Units...)
	sort.Strings(emitNeeded)
	if len(emitNeeded) == 0 {
		return mergeRecords(requestLevel, requestLevel, cachedFiles, cachedDiags, nil), false
	}

	// Some units missed: emit only those units in one adapter call.
	r2 := req
	r2.Emit = emitNeeded
	start = time.Now()
	recs2, err2 := adapterclient.HarvestContext(ctx, bridge, lang, r2, timeout)
	observe("emit", len(emitNeeded), start)
	if err2 != nil {
		return mergeRecords(recs2, requestLevel, cachedFiles, cachedDiags, recs2), true
	}

	// Verify fresh unit records against what we emitted. If membership
	// moved or a non-emitted unit's fresh key is not in cache, emit
	// those units in a follow-up call.
	emitted := map[string]bool{}
	for _, p := range emitNeeded {
		emitted[p] = true
	}
	var followUp []string
	unitKeys := map[string]string{}
	for _, u := range recs2 {
		if u.Record != "unit" {
			continue
		}
		allEmitted := true
		for _, m := range u.Members {
			if !emitted[m] {
				allEmitted = false
				break
			}
		}
		if allEmitted {
			if !u.Uncacheable {
				if key, kerr := unitKeyFor(tc, u, memo); kerr == nil {
					unitKeys[strings.Join(u.Members, "\x00")] = key
				}
			}
			continue
		}
		// Non-emitted unit: ensure its fresh key is cached and its
		// files are loaded into cachedFiles.
		if u.Uncacheable {
			followUp = append(followUp, u.Members...)
			continue
		}
		key, kerr := unitKeyFor(tc, u, memo)
		if kerr != nil {
			followUp = append(followUp, u.Members...)
			continue
		}
		data, ok := cache.LoadEntry(tc.cacheDir, key)
		if !ok {
			followUp = append(followUp, u.Members...)
			continue
		}
		var entry unitEntry
		if err := json.Unmarshal(data, &entry); err != nil || !equalStrings(entry.Members, u.Members) {
			followUp = append(followUp, u.Members...)
			continue
		}
		for _, f := range entry.Files {
			if _, present := cachedFiles[f.Path]; !present {
				cachedFiles[f.Path] = f
			}
		}
	}
	storeUnits(tc, recs2, unitKeys)

	latestFresh := recs2
	allFresh := recs2
	if len(followUp) > 0 {
		sort.Strings(followUp)
		r3 := req
		r3.Emit = followUp
		start = time.Now()
		recs3, err3 := adapterclient.HarvestContext(ctx, bridge, lang, r3, timeout)
		observe("emit", len(followUp), start)
		if err3 != nil {
			return mergeRecords(recs3, requestLevel, cachedFiles, cachedDiags, append(allFresh, recs3...)), true
		}
		storeUnits(tc, recs3, keysForUnits(tc, recs3, memo))
		latestFresh = recs3
		allFresh = append(allFresh, recs3...)
	}
	if merr == nil {
		saveManifest(tc.cacheDir, mkey, latestFresh)
	}
	return mergeRecords(latestFresh, requestLevel, cachedFiles, cachedDiags, allFresh), false
}

func manifestKeyFor(tc transportCache, lang string) (string, error) {
	toolVersion := ""
	if tc.desc != nil && tc.desc.Toolchain != nil {
		toolVersion = tc.desc.Toolchain.Version
	}
	adapterVersion := ""
	var immutable []string
	if tc.desc != nil {
		adapterVersion = tc.desc.AdapterVersion
		immutable = tc.desc.ImmutableRoots
	}
	key, err := cache.UnitKey(cache.HarvestKeyInputs{
		ScanSet:          tc.scanSet,
		LoweredConfig:    tc.loweredBytes,
		Env:              tc.env,
		RepoRoot:         tc.root,
		KernelVersion:    version.Version,
		AdapterVersion:   adapterVersion,
		ToolchainVersion: toolVersion,
		ImmutableRoots:   immutable,
	})
	if err != nil {
		return "", err
	}
	return "manifest-" + lang + "-" + key, nil
}

func saveManifest(cacheDir, key string, records []adapterclient.HarvestRecord) {
	m := harvestManifest{}
	for _, r := range records {
		switch r.Record {
		case "package":
			m.Packages = append(m.Packages, r)
		case "unit":
			m.Units = append(m.Units, r)
		}
	}
	if len(m.Units) == 0 {
		return
	}
	if data, err := json.Marshal(m); err == nil {
		_ = cache.SaveEntry(cacheDir, key, data)
	}
}

func keysForUnits(tc transportCache, records []adapterclient.HarvestRecord, memo map[string]*string) map[string]string {
	out := map[string]string{}
	for _, r := range records {
		if r.Record != "unit" || r.Uncacheable {
			continue
		}
		if key, err := unitKeyFor(tc, r, memo); err == nil {
			out[strings.Join(r.Members, "\x00")] = key
		}
	}
	return out
}

func mergeRecords(requestLevel []adapterclient.HarvestRecord, _ []adapterclient.HarvestRecord, cachedFiles map[string]adapterclient.HarvestRecord, cachedDiags []adapterclient.HarvestRecord, fresh []adapterclient.HarvestRecord) []adapterclient.HarvestRecord {
	var out []adapterclient.HarvestRecord
	seenEnd := false
	for _, r := range requestLevel {
		if r.Record == "package" || r.Record == "unit" {
			out = append(out, r)
		}
	}
	filesByPath := map[string]adapterclient.HarvestRecord{}
	var fileOrder []string
	addFile := func(r adapterclient.HarvestRecord) {
		if _, ok := filesByPath[r.Path]; !ok {
			fileOrder = append(fileOrder, r.Path)
		}
		filesByPath[r.Path] = r
	}
	for _, r := range fresh {
		if r.Record == "file" {
			addFile(r)
		}
	}
	for p, r := range cachedFiles {
		if _, ok := filesByPath[p]; !ok {
			addFile(r)
		}
	}
	sort.Strings(fileOrder)
	// Emit order is the per-language scope order; the caller sorts
	// scope, and file records here are merged per language, so
	// path order equals emit order within one language. Records
	// from several languages are appended per language by the caller.
	for _, p := range fileOrder {
		out = append(out, filesByPath[p])
	}
	var diags []adapterclient.HarvestRecord
	for _, r := range fresh {
		if r.Record == "diagnostic" {
			diags = append(diags, r)
		}
	}
	diags = append(diags, cachedDiags...)
	adapterclient.SortDiagnostics(diags)
	out = append(out, diags...)
	_ = seenEnd
	out = append(out, adapterclient.HarvestRecord{Record: "end", Files: len(fileOrder)})
	return out
}

func storeUnits(tc transportCache, records []adapterclient.HarvestRecord, unitKeys map[string]string) {
	filesByPath := map[string]adapterclient.HarvestRecord{}
	var diags []adapterclient.HarvestRecord
	var units []adapterclient.HarvestRecord
	for _, r := range records {
		switch r.Record {
		case "file":
			filesByPath[r.Path] = r
		case "diagnostic":
			diags = append(diags, r)
		case "unit":
			units = append(units, r)
		}
	}
	for _, u := range units {
		if u.Uncacheable {
			continue
		}
		key, ok := unitKeys[strings.Join(u.Members, "\x00")]
		if !ok {
			continue
		}
		entry := unitEntry{Members: u.Members}
		complete := true
		for _, m := range u.Members {
			f, present := filesByPath[m]
			if !present {
				complete = false
				break
			}
			entry.Files = append(entry.Files, f)
		}
		if !complete {
			continue
		}
		memberSet := map[string]bool{}
		for _, m := range u.Members {
			memberSet[m] = true
		}
		for _, d := range diags {
			if memberSet[d.Path] {
				entry.Diagnostics = append(entry.Diagnostics, d)
			}
		}
		if entry.Files == nil {
			entry.Files = []adapterclient.HarvestRecord{}
		}
		if entry.Diagnostics == nil {
			entry.Diagnostics = []adapterclient.HarvestRecord{}
		}
		data, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		_ = cache.SaveEntry(tc.cacheDir, key, data)
	}
}

func unitKeyFor(tc transportCache, unit adapterclient.HarvestRecord, memo map[string]*string) (string, error) {
	reads := rehashReads(tc.root, unit.Reads, memo)
	toolVersion := ""
	if tc.desc != nil && tc.desc.Toolchain != nil {
		toolVersion = tc.desc.Toolchain.Version
	}
	adapterVersion := ""
	var immutable []string
	if tc.desc != nil {
		adapterVersion = tc.desc.AdapterVersion
		immutable = tc.desc.ImmutableRoots
	}
	env := tc.env
	if env == nil {
		env = closureEnv()
	}
	return cache.UnitKey(cache.HarvestKeyInputs{
		ReadSet:          reads,
		ScanSet:          tc.scanSet,
		LoweredConfig:    tc.loweredBytes,
		Env:              env,
		RepoRoot:         tc.root,
		KernelVersion:    version.Version,
		AdapterVersion:   adapterVersion,
		ToolchainVersion: toolVersion,
		ImmutableRoots:   immutable,
	})
}

func rehashReads(root string, reads []adapterclient.Read, memo map[string]*string) []cache.Read {
	out := make([]cache.Read, 0, len(reads))
	for _, r := range reads {
		if memo != nil {
			if sum, ok := memo[r.Path]; ok {
				out = append(out, cache.Read{Path: r.Path, SHA256: sum})
				continue
			}
		}
		abs := r.Path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(abs, "/")))
		}
		var sum *string
		if strings.HasSuffix(r.Path, "/") {
			if entries, err := os.ReadDir(abs); err == nil {
				names := make([]string, 0, len(entries))
				for _, e := range entries {
					names = append(names, e.Name())
				}
				sort.Strings(names)
				s := "sha256:" + hashBytes([]byte(strings.Join(names, "\n")))
				sum = &s
			}
		} else if b, err := os.ReadFile(abs); err == nil {
			s := "sha256:" + hashBytes(b)
			sum = &s
		}
		if memo != nil {
			memo[r.Path] = sum
		}
		out = append(out, cache.Read{Path: r.Path, SHA256: sum})
	}
	return out
}

func hashBytes(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// closureEnv returns the §11.1 environment variables consulted by the
// kernel and adapters, as sorted KEY=value entries.
func closureEnv() []string {
	plain := map[string]bool{
		"CI": true, "PATH": true, "PATHEXT": true,
		"GOROOT": true, "GOPATH": true, "GOMODCACHE": true, "GOFLAGS": true, "GOWORK": true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if plain[k] || strings.HasPrefix(k, "BACKBONE_") {
			out = append(out, kv)
		}
	}
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
