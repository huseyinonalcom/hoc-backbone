package harvest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/bridgelocate"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/bridgerun"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/version"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/warning"
	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

// Outcome is the S2 result across all enabled languages.
type Outcome struct {
	Records []protocol.HarvestRecord
	Descs   map[string]protocol.Describe
	Missing map[string]string
	Crashed map[string]bool
	// Crashes carries the adapter's error and captured stderr per
	// crashed language, for the crash report.
	Crashes      map[string]ir.FaultDetail
	Warnings     []warning.Warning
	TrackedTypes []string
}

// Input is one harvest over the scanned files.
type Input struct {
	Root         string
	Config       *config.Config
	Scan         *scanset.Result
	Overlays     map[string][]byte // absolute path -> unsaved buffer
	NoCache      bool
	LoweredBytes []byte
	Cancelled    func() bool
	// Observe, when set, receives harvest timings. kind is "full"
	// (cache off or cold manifest miss), "probe" (empty emit), "emit"
	// (changed units), or "rehash" (unit keys and cache loads); n is the
	// emit or unit count.
	Observe func(kind string, n int, d time.Duration)
}

// Harvest runs S2: per-language adapter harvest with
// the harvest cache. The kernel groups scanned filepaths by
// language (declared per directory, else by extension) and hands
// each group to the adapter bridge; the bridge routes it to the
// payload. The kernel locates only the bridge, never a payload.
// There is no in-process path for any language.
func Harvest(in Input) Outcome {
	root, cfg, scanRes, overlays, noCache, loweredBytes, cancelled := in.Root, in.Config, in.Scan, in.Overlays, in.NoCache, in.LoweredBytes, in.Cancelled
	// Cancellation: cancelled is polled into a context so a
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
	out := Outcome{
		Descs:   map[string]protocol.Describe{},
		Missing: map[string]string{},
		Crashed: map[string]bool{},
		Crashes: map[string]ir.FaultDetail{},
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
		out.TrackedTypes = append(out.TrackedTypes, tt.NodeType)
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

	bridge, tried := bridgelocate.Locate(kernelExe, env)
	cacheDir := filepath.Join(root, ".backbone", "cache", "harvest")
	if !noCache && len(overlays) == 0 {
		defer pruneCache(cacheDir, time.Now())
	}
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
			"extensions":   scanset.Extensions[lang],
			"trackedTypes": trackedWire,
		}
		var desc *protocol.Describe
		status := describeMissing
		if bridge != "" {
			d, derr := describeAdapter(bridge, lang)
			status = checkDescribe(d, derr, lang)
			if status == describeOK {
				desc = d
			}
		}
		if status != describeOK {
			out.Missing[lang] = "adapter-missing"
			id := "backbone/adapter/missing"
			if status == describeIncompatible {
				id = "backbone/adapter/incompatible"
			}
			out.Warnings = append(out.Warnings, warning.Warning{
				ID: id, Key: lang, Kind: "adapter",
				Message: fmt.Sprintf("no usable %s adapter; tried: %s", lang, strings.Join(tried, ", ")),
				Detail:  lang,
			})
			continue
		}
		out.Descs[lang] = *desc
		req := protocol.HarvestRequest{
			Protocol: protocol.ProtocolVersion, Op: "harvest",
			RepoRoot: root, Language: lang, Scope: scope, Settings: settings,
		}
		var dirty map[string]bool
		if len(overlays) > 0 {
			dirty = map[string]bool{}
			for _, ov := range overlayList(root, scope, overlays) {
				req.Overlays = append(req.Overlays, ov)
				dirty[ov.Path] = true
			}
		}
		cacheEnabled := !noCache
		recs, herr := harvestViaTransport(hctx, bridge, lang, req, timeout, transportCache{
			enabled:      cacheEnabled,
			cacheDir:     cacheDir,
			root:         root,
			scanSet:      scanSet,
			loweredBytes: loweredBytes,
			desc:         desc,
			build:        adapterBuild(cacheEnabled, bridge, lang),
			dirty:        dirty,
			observer:     in.Observe,
		})

		out.Records = append(out.Records, recs...)
		if herr != nil {
			out.Crashed[lang] = true
			detail := ir.FaultDetail{Message: herr.Error()}
			var te *bridgerun.TransportError
			if errors.As(herr, &te) {
				detail.Stderr = te.Stderr
			}
			out.Crashes[lang] = detail
		}
	}
	return out
}

func overlayList(root string, scope []string, overlays map[string][]byte) []protocol.Overlay {
	scopeSet := map[string]bool{}
	for _, rel := range scope {
		scopeSet[rel] = true
	}
	var out []protocol.Overlay
	for abs, text := range overlays {
		rel, err := filepath.Rel(root, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		rel = filepath.ToSlash(rel)
		if scopeSet[rel] {
			out = append(out, protocol.Overlay{Path: rel, Text: string(text)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// --- transport + cache ---

type transportCache struct {
	enabled      bool
	cacheDir     string
	root         string
	scanSet      []string
	loweredBytes []byte
	desc         *protocol.Describe
	build        string // adapter payload hash
	env          []string
	// dirty holds the overlaid paths of a buffer run. Such runs read
	// the cache but never write it: units that hold or read a dirty
	// path are harvested from the overlays, the rest load from cache.
	dirty    map[string]bool
	observer func(kind string, n int, d time.Duration)
}

// touchesDirty reports whether unit holds or reads an overlaid path.
func (tc transportCache) touchesDirty(unit protocol.HarvestRecord) bool {
	if len(tc.dirty) == 0 {
		return false
	}
	for _, m := range unit.Members {
		if tc.dirty[m] {
			return true
		}
	}
	for _, r := range unit.Reads {
		p := filepath.ToSlash(r.Path)
		if filepath.IsAbs(r.Path) {
			rel, err := filepath.Rel(tc.root, r.Path)
			if err != nil {
				continue
			}
			p = filepath.ToSlash(rel)
		}
		if tc.dirty[strings.TrimSuffix(p, "/")] {
			return true
		}
	}
	return false
}

// adapterBuild is the payload hash of lang's adapter when the run uses
// the cache; uncached runs need no key.
func adapterBuild(cacheEnabled bool, bridge, lang string) string {
	if !cacheEnabled {
		return ""
	}
	return payloadHash(bridge, lang)
}

func (tc transportCache) observe(kind string, n int, start time.Time) {
	if tc.observer != nil {
		tc.observer(kind, n, time.Since(start))
	}
}

type unitEntry struct {
	Members     []string                 `json:"members"`
	Files       []protocol.HarvestRecord `json:"files"`
	Diagnostics []protocol.HarvestRecord `json:"diagnostics"`
}

type harvestManifest struct {
	Scope    []string                 `json:"scope"`
	Packages []protocol.HarvestRecord `json:"packages"`
	Units    []protocol.HarvestRecord `json:"units"`
}

func harvestViaTransport(ctx context.Context, bridge, lang string, req protocol.HarvestRequest, timeout int, tc transportCache) ([]protocol.HarvestRecord, error) {
	if !tc.enabled {
		r := req
		r.Emit = append([]string(nil), req.Scope...)
		start := time.Now()
		recs, err := harvestAdapter(ctx, bridge, lang, r, timeout)
		tc.observe("full", len(r.Emit), start)
		return recs, err
	}
	tc.env = closureEnv()
	memo := map[string]*string{}
	mkey, merr := manifestKeyFor(tc, lang)
	var manifest harvestManifest
	hasManifest := false
	if merr == nil {
		if data, ok := loadCacheEntry(tc.cacheDir, mkey); ok {
			if err := json.Unmarshal(data, &manifest); err == nil && len(manifest.Units) > 0 {
				hasManifest = true
			}
		}
	}
	readOnly := len(tc.dirty) > 0
	if !hasManifest {
		// Cold cache (no manifest): one full harvest populates both
		// the unit entries and the manifest.
		r := req
		r.Emit = append([]string(nil), req.Scope...)
		start := time.Now()
		recs, err := harvestAdapter(ctx, bridge, lang, r, timeout)
		tc.observe("full", len(r.Emit), start)
		if err == nil && !readOnly {
			unitKeys := keysForUnits(tc, recs, memo)
			storeUnits(tc, recs, unitKeys)
			if merr == nil {
				saveManifest(tc.cacheDir, mkey, req.Scope, recs)
			}
		}
		return recs, err
	}

	// Warm path: rehash the manifest's read sets and load cached units
	// before starting any adapter process.
	start := time.Now()
	cachedFiles := map[string]protocol.HarvestRecord{}
	var cachedDiags []protocol.HarvestRecord
	var emitNeeded []string
	for _, rec := range manifest.Units {
		if rec.Uncacheable || tc.touchesDirty(rec) {
			emitNeeded = append(emitNeeded, rec.Members...)
			continue
		}
		key, kerr := unitKeyFor(tc, rec, memo)
		if kerr != nil {
			emitNeeded = append(emitNeeded, rec.Members...)
			continue
		}
		data, ok := loadCacheEntry(tc.cacheDir, key)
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
	// Scope changes: scanned files no manifest unit holds are emitted,
	// and files that left the scan are dropped from the emit list. The
	// manifest's package and unit records are then stale, so the
	// adapter is always asked, with an empty emit if nothing else.
	inScope := make(map[string]bool, len(req.Scope))
	for _, p := range req.Scope {
		inScope[p] = true
	}
	known := map[string]bool{}
	for _, u := range manifest.Units {
		for _, m := range u.Members {
			known[m] = true
		}
	}
	for _, p := range req.Scope {
		if !known[p] {
			emitNeeded = append(emitNeeded, p)
		}
	}
	scopeChanged := !equalStrings(manifest.Scope, req.Scope)
	emitNeeded = scopedUnique(emitNeeded, inScope)
	tc.observe("rehash", len(manifest.Units), start)
	requestLevel := make([]protocol.HarvestRecord, 0, len(manifest.Packages)+len(manifest.Units))
	requestLevel = append(requestLevel, manifest.Packages...)
	requestLevel = append(requestLevel, manifest.Units...)
	if len(emitNeeded) == 0 && !scopeChanged {
		return mergeRecords(requestLevel, requestLevel, cachedFiles, cachedDiags, nil), nil
	}
	if emitNeeded == nil {
		emitNeeded = []string{}
	}

	// Some units missed: emit only those units in one adapter call.
	r2 := req
	r2.Emit = emitNeeded
	start = time.Now()
	recs2, err2 := harvestAdapter(ctx, bridge, lang, r2, timeout)
	kind := "emit"
	if len(emitNeeded) == 0 {
		kind = "probe"
	}
	tc.observe(kind, len(emitNeeded), start)
	if err2 != nil {
		return mergeRecords(recs2, requestLevel, cachedFiles, cachedDiags, recs2), err2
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
			if !u.Uncacheable && !readOnly {
				if key, kerr := unitKeyFor(tc, u, memo); kerr == nil {
					unitKeys[strings.Join(u.Members, "\x00")] = key
				}
			}
			continue
		}
		// Non-emitted unit: ensure its fresh key is cached and its
		// files are loaded into cachedFiles.
		if u.Uncacheable || tc.touchesDirty(u) {
			followUp = append(followUp, u.Members...)
			continue
		}
		key, kerr := unitKeyFor(tc, u, memo)
		if kerr != nil {
			followUp = append(followUp, u.Members...)
			continue
		}
		data, ok := loadCacheEntry(tc.cacheDir, key)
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
		recs3, err3 := harvestAdapter(ctx, bridge, lang, r3, timeout)
		tc.observe("emit", len(followUp), start)
		if err3 != nil {
			return mergeRecords(recs3, requestLevel, cachedFiles, cachedDiags, append(allFresh, recs3...)), err3
		}
		if !readOnly {
			storeUnits(tc, recs3, keysForUnits(tc, recs3, memo))
		}
		latestFresh = recs3
		allFresh = append(allFresh, recs3...)
	}
	if merr == nil && !readOnly {
		saveManifest(tc.cacheDir, mkey, req.Scope, latestFresh)
	}
	return mergeRecords(latestFresh, requestLevel, cachedFiles, cachedDiags, allFresh), nil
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
	key, err := unitKey(harvestKeyInputs{
		ScanSet:          tc.scanSet,
		LoweredConfig:    tc.loweredBytes,
		Env:              tc.env,
		RepoRoot:         tc.root,
		KernelVersion:    version.Version,
		AdapterVersion:   adapterVersion,
		AdapterBuild:     tc.build,
		ToolchainVersion: toolVersion,
		ImmutableRoots:   immutable,
	})
	if err != nil {
		return "", err
	}
	return "manifest-" + lang + "-" + key, nil
}

func saveManifest(cacheDir, key string, scope []string, records []protocol.HarvestRecord) {
	m := harvestManifest{Scope: scope}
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
		_ = saveCacheEntry(cacheDir, key, data)
	}
}

func keysForUnits(tc transportCache, records []protocol.HarvestRecord, memo map[string]*string) map[string]string {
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

func mergeRecords(requestLevel []protocol.HarvestRecord, _ []protocol.HarvestRecord, cachedFiles map[string]protocol.HarvestRecord, cachedDiags []protocol.HarvestRecord, fresh []protocol.HarvestRecord) []protocol.HarvestRecord {
	var out []protocol.HarvestRecord
	for _, r := range requestLevel {
		if r.Record == "package" || r.Record == "unit" {
			out = append(out, r)
		}
	}
	filesByPath := map[string]protocol.HarvestRecord{}
	var fileOrder []string
	addFile := func(r protocol.HarvestRecord) {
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
	var diags []protocol.HarvestRecord
	for _, r := range fresh {
		if r.Record == "diagnostic" {
			diags = append(diags, r)
		}
	}
	diags = append(diags, cachedDiags...)
	sortDiagnostics(diags)
	out = append(out, diags...)
	out = append(out, protocol.HarvestRecord{Record: "end", Files: len(fileOrder)})
	return out
}

func storeUnits(tc transportCache, records []protocol.HarvestRecord, unitKeys map[string]string) {
	filesByPath := map[string]protocol.HarvestRecord{}
	var diags []protocol.HarvestRecord
	var units []protocol.HarvestRecord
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
			entry.Files = []protocol.HarvestRecord{}
		}
		if entry.Diagnostics == nil {
			entry.Diagnostics = []protocol.HarvestRecord{}
		}
		data, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		_ = saveCacheEntry(tc.cacheDir, key, data)
	}
}

func unitKeyFor(tc transportCache, unit protocol.HarvestRecord, memo map[string]*string) (string, error) {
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
	return unitKey(harvestKeyInputs{
		ReadSet:          reads,
		ScanSet:          tc.scanSet,
		LoweredConfig:    tc.loweredBytes,
		Env:              env,
		RepoRoot:         tc.root,
		KernelVersion:    version.Version,
		AdapterVersion:   adapterVersion,
		AdapterBuild:     tc.build,
		ToolchainVersion: toolVersion,
		ImmutableRoots:   immutable,
	})
}

func rehashReads(root string, reads []protocol.Read, memo map[string]*string) []cacheRead {
	out := make([]cacheRead, 0, len(reads))
	for _, r := range reads {
		if memo != nil {
			if sum, ok := memo[r.Path]; ok {
				out = append(out, cacheRead{Path: r.Path, SHA256: sum})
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
		out = append(out, cacheRead{Path: r.Path, SHA256: sum})
	}
	return out
}

func hashBytes(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// closureEnv returns the environment variables that can change an
// adapter's records, as sorted KEY=value entries. PATH is left out: the
// toolchain it selects is keyed by its version.
func closureEnv() []string {
	plain := map[string]bool{
		"CI":     true,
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

// scopedUnique returns the sorted distinct paths of ps that are in scope.
func scopedUnique(ps []string, scope map[string]bool) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range ps {
		if scope[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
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

type trackedTypeSpec struct {
	Type     string
	NodeType string
}

func trackedTypeSpecs(cfg *config.Config) []trackedTypeSpec {
	var specs []trackedTypeSpec
	for tname, leaf := range cfg.NodeTypes {
		if leaf.Type == "" || strings.HasPrefix(leaf.Type, "languagePrimitives.") {
			continue
		}
		specs = append(specs, trackedTypeSpec{Type: leaf.Type, NodeType: tname})
	}
	sort.Slice(specs, func(i, j int) bool {
		return specs[i].NodeType < specs[j].NodeType
	})
	return specs
}
