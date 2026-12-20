package execute

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/confighash"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/restrictedsev"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/runid"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/runout"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/version"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/warning"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/assemble"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/derive"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/diagnose"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/evaluate"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/generate"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/graph"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/harvest"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/scan"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/suppress"
	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

// Input is one pipeline run over a lowered non-empty configuration.
type Input struct {
	Root     string
	Loaded   config.LoadResult
	Severity []string // --severity <id>=<level|off>
	// Overlays maps absolute paths to unsaved buffer contents (LSP
	// file-local runs).
	Overlays map[string][]byte
	// Cancelled, when non-nil, is consulted after the harvest stage
	// and again before returning.
	Cancelled func() bool
	NoCache   bool
	// Partial marks a partial run (LSP buffers, --file, --node): stale
	// facts are not computed and on:"ignoreEntry" rules are not
	// evaluated.
	Partial bool
	// WriteOutputs makes generators write missing and stale outputs
	// (LSP full runs).
	WriteOutputs bool
	// Observe receives harvest timings (benchmarks).
	Observe func(kind string, n int, d time.Duration)
}

// Execute runs scan, harvest, assemble, derive, rules, and
// suppression. A cancelled run returns runout.Cancelled.
func Execute(in Input) (out *runout.Output, err error) {
	root, loaded, severity, overlays, cancelled, noCache, partial, writeOutputs := in.Root, in.Loaded, in.Severity, in.Overlays, in.Cancelled, in.NoCache, in.Partial, in.WriteOutputs
	// On error after lowering, callers get a partial output carrying
	// the run id and config hash. An
	// uncontained panic becomes backbone/tool/crash.
	var partialOut *runout.Output
	defer func() {
		if r := recover(); r != nil {
			out = partialOut
			err = &diagnostics.ToolError{ID: "backbone/tool/crash", Message: fmt.Sprintf("internal crash: %v", r)}
			return
		}
		if err != nil && out == nil {
			out = partialOut
		}
	}()
	cfg := loaded.Lowered.Config
	low := loaded.Lowered

	// Config hash over the canonical lowered configuration.
	loweredBytes, merr := canon.Marshal(cfg)
	if merr != nil {
		return nil, ioErr(merr)
	}
	configHash := confighash.Hash(loweredBytes)
	runID, err := runid.New()
	if err != nil {
		return nil, ioErr(err)
	}
	partialOut = &runout.Output{RunID: runID, ConfigHash: configHash}

	var modulePaths []string
	for _, m := range low.Modules {
		modulePaths = append(modulePaths, m.Source)
	}
	var crashes map[string]ir.FaultDetail
	stage := func() (*ir.IR, *scanset.Result, []warning.Warning, ir.Meta, *diagnostics.ToolError) {
		scanRes, serr := scan.Compute(root, cfg, modulePaths, nil)
		if serr != nil {
			return nil, nil, nil, ir.Meta{}, asToolErr(serr)
		}
		// S2: harvest per enabled language through the bridge
		// with the cache.
		outcome := harvest.Harvest(harvest.Input{
			Root: root, Config: cfg, Scan: scanRes, Overlays: overlays, NoCache: noCache,
			LoweredBytes: loweredBytes, Cancelled: cancelled, Observe: in.Observe,
		})
		crashes = outcome.Crashes
		meta := ir.Meta{
			Kernel:   ir.Kernel{Name: "backbone", Version: version.Version},
			Adapters: []ir.AdapterInfo{},
			RunID:    runID,
			Stage:    "final",
		}
		// Adapters sorted by language.
		metaLangs := make([]string, 0, len(outcome.Descs))
		for lang := range outcome.Descs {
			metaLangs = append(metaLangs, lang)
		}
		sort.Strings(metaLangs)
		for _, lang := range metaLangs {
			if ai := adapterInfo(outcome.Descs[lang]); ai != nil {
				meta.Adapters = append(meta.Adapters, *ai)
			}
		}
		asmRes, aerr := assemble.Build(assemble.Input{
			Root: root, Config: cfg, ConfigHash: configHash,
			Scan: scanRes, Meta: meta,
			Records: outcome.Records, TrackedTypes: outcome.TrackedTypes,
			AdapterMissing: outcome.Missing, CrashedLangs: outcome.Crashed,
		})
		if aerr != nil {
			return nil, nil, nil, meta, asToolErr(aerr)
		}
		doc := asmRes.IR
		doc.Meta = meta
		// S3: derived facts.
		derive.Derive(doc, cfg, scanRes)

		var asmWarnings []warning.Warning
		for _, w := range asmRes.Warnings {
			asmWarnings = append(asmWarnings, w)
		}
		for _, w := range outcome.Warnings {
			asmWarnings = append(asmWarnings, w)
		}
		// A non-empty configuration with no non-ignore
		// directory entry scans nothing and reports
		// backbone/config/no-directories (the note is written in
		// emitNonEmpty under the same condition).
		hasNonIgnoreDir := false
		for _, d := range cfg.Directories {
			if !d.Ignore {
				hasNonIgnoreDir = true
				break
			}
		}
		if !hasNonIgnoreDir {
			asmWarnings = append(asmWarnings, warning.Warning{
				ID: "backbone/config/no-directories", Key: "directories",
				Message: "configuration declares no directories; nothing is scanned",
			})
		}
		return doc, scanRes, asmWarnings, meta, nil
	}

	doc, scanRes, asmWarnings, meta, terr := stage()
	if terr != nil {
		return nil, terr
	}
	if cancelled != nil && cancelled() {
		return nil, runout.Cancelled{}
	}
	// S5: render graph artifacts now (written at S8).
	// Rendering faults join the document errors so evaluation and
	// the crash report see them; emit strips them back out
	// of ir.json.
	g, graphJSON, graphMMD, graphDOT, renderFaults := graph.Render(*doc)
	if len(renderFaults) > 0 {
		doc.Errors = append(doc.Errors, renderFaults...)
	}
	// Check-runner severities: restricted ids are a usage
	// error; unknown ids are a stale-reference.
	cliSev := map[string]string{}
	for _, spec := range severity {
		id, level, found := strings.Cut(spec, "=")
		if !found || level == "" {
			return nil, &diagnostics.ToolError{ID: "backbone/tool/usage", Message: fmt.Sprintf("invalid --severity %q (want <id>=<error|warning|info|off>)", spec)}
		}
		switch level {
		case "error", "warning", "info", "off":
		default:
			return nil, &diagnostics.ToolError{ID: "backbone/tool/usage", Message: fmt.Sprintf("invalid --severity level %q", level)}
		}
		if restrictedsev.Restricted(id) {
			return nil, &diagnostics.ToolError{ID: "backbone/tool/usage", Message: fmt.Sprintf("--severity must not name restricted id %q", id)}
		}
		cliSev[id] = level
	}
	for id := range cliSev {
		if !severityIDKnown(cfg, id) {
			asmWarnings = append(asmWarnings, warning.Warning{
				ID: "backbone/config/stale-reference", Key: id, Kind: "cli",
				Message: fmt.Sprintf("--severity references unknown id %q", id),
			})
		}
	}
	opts := evaluate.Options{Scan: scanRes, CliSeverity: cliSev}

	// Rules plus kernel diagnostics.
	ruleResults, rerr := evaluate.Evaluate(doc, cfg, opts)
	if rerr != nil {
		return nil, asToolErr(rerr)
	}
	diagResults := diagnose.Diagnose(doc, cfg, diagnose.Input{
		CliSeverity:      cliSev,
		AssembleWarnings: asmWarnings,
		LoweringWarnings: low.Warnings,
		ScanTies:         scanRes.Ties,
		RunID:            runID,
	})
	all := append(append([]ir.Result{}, ruleResults...), diagResults...)
	// Code generation on the final IR; buffer-overlay runs see
	// unsaved sources, so they neither read nor write outputs.
	if overlays == nil {
		genResults, gerr := generate.Run(generate.Input{
			Root: root, Doc: doc, Cfg: cfg, CliSeverity: cliSev, Write: writeOutputs,
		})
		if gerr != nil {
			return nil, asToolErr(gerr)
		}
		all = append(all, genResults...)
	}

	// Suppression, then ignoreEntry rules (step 3),
	// then meta entries (step 4).
	var forbidden []string
	var ordinary, metaEntries []config.IgnoreEntry
	for _, e := range cfg.Ignore {
		if e.Target != nil && e.Target.Kind == "ignoreEntry" {
			metaEntries = append(metaEntries, e)
		} else {
			ordinary = append(ordinary, e)
		}
	}
	kept, suppressed, status1, merr2 := suppress.Match(ordinary, all, doc, forbidden, partial)
	if merr2 != nil {
		return nil, asToolErr(merr2)
	}
	var metaResults []ir.Result
	if !partial {
		facts := map[string]ir.IgnoreStatus{}
		for _, s := range status1 {
			facts[s.ID] = s
		}
		opts.IgnoreFacts = facts
		opts.IgnoreEntries = true
		var rerr error
		metaResults, rerr = evaluate.Evaluate(doc, cfg, opts)
		if rerr != nil {
			return nil, asToolErr(rerr)
		}
	}
	kept2, suppressed2, status2, merr3 := suppress.Match(metaEntries, metaResults, doc, forbidden, partial)
	if merr3 != nil {
		return nil, asToolErr(merr3)
	}
	kept = append(kept, kept2...)
	suppressed = append(suppressed, suppressed2...)
	if cancelled != nil && cancelled() {
		return nil, runout.Cancelled{}
	}
	return &runout.Output{
		Doc:          doc,
		ScanRes:      scanRes,
		Cfg:          cfg,
		Loaded:       loaded,
		LoweredBytes: loweredBytes,
		ConfigHash:   configHash,
		RunID:        runID,
		Meta:         meta,
		Kept:         kept,
		Suppressed:   suppressed,
		Status:       append(append([]ir.IgnoreStatus{}, status1...), status2...),
		DiagResults:  diagResults,
		Graph:        g,
		GraphJSON:    graphJSON,
		GraphMMD:     graphMMD,
		GraphDOT:     graphDOT,
		Crashes:      crashes,
	}, nil
}

func adapterInfo(d protocol.Describe) *ir.AdapterInfo {
	ai := &ir.AdapterInfo{
		Language:       d.Language,
		Adapter:        d.Adapter,
		AdapterVersion: d.AdapterVersion,
		Protocol:       d.Protocol,
	}
	if d.Toolchain != nil {
		ai.Toolchain = &ir.Toolchain{Name: d.Toolchain.Name, Version: d.Toolchain.Version}
	}
	return ai
}

// severityIDKnown reports whether id may be named by --severity: a
// rule, directory-entry or generator id, or a code-table id.
func severityIDKnown(cfg *config.Config, id string) bool {
	for _, r := range cfg.Rules {
		if r.ID == id {
			return true
		}
	}
	for _, d := range cfg.Directories {
		if d.ID == id {
			return true
		}
	}
	if cfg.Codegen != nil {
		for _, g := range cfg.Codegen.Generators {
			if g.ID == id {
				return true
			}
		}
	}
	for _, e := range diagnostics.Table {
		if e.ID == id {
			return true
		}
	}
	return strings.HasPrefix(id, "backbone/ts/ts") || strings.HasPrefix(id, "backbone/dart/")
}

func asToolErr(err error) *diagnostics.ToolError {
	var te *diagnostics.ToolError
	if errors.As(err, &te) {
		return te
	}
	return &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
}

func ioErr(err error) *diagnostics.ToolError {
	return &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
}
