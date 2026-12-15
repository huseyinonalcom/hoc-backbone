package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/adapterclient"
	"github.com/huseyinonalcom/hoc-backbone/internal/artifacts"
	"github.com/huseyinonalcom/hoc-backbone/internal/assemble"
	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/derive"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/exitcode"
	"github.com/huseyinonalcom/hoc-backbone/internal/graph"
	"github.com/huseyinonalcom/hoc-backbone/internal/housekeeping"
	"github.com/huseyinonalcom/hoc-backbone/internal/ignore"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/rules"
	"github.com/huseyinonalcom/hoc-backbone/internal/scan"
	"github.com/huseyinonalcom/hoc-backbone/internal/version"
)

// pipelineOutput is one scan→suppression evaluation without artifact
// emission or console output (shared by check, fix, and the LSP, §22.3).
// Kept and Suppressed are unsorted and unfiltered (no partial filters).
type pipelineOutput struct {
	Doc          *ir.IR
	ScanRes      *scan.Result
	Cfg          *config.Config
	Loaded       config.LoadResult
	LoweredBytes []byte
	ConfigHash   string
	RunID        string
	Meta         ir.Meta
	Kept         []ir.Result
	Suppressed   []ir.Result
	Status       []ir.IgnoreStatus
	DiagResults  []ir.Result
	// Graph artifacts rendered at S5 (§16.1), written at S8.
	Graph     ir.Graph
	GraphJSON []byte
	GraphMMD  []byte
	GraphDOT  []byte
}

// ErrCancelled reports a pipeline run cancelled before it reached the
// emit state (LSP superseding runs, §22.3). No artifacts are written.
var ErrCancelled = errors.New("backbone: run cancelled")

// runPipeline executes scan, harvest, assemble, derive, rules, and
// suppression for a lowered non-empty configuration (§16.1). overlays
// maps absolute paths to unsaved buffer contents (LSP file-local runs);
// cancelled, when non-nil, is consulted after the harvest stage and
// again before returning. partial marks a partial run (§14.4: LSP
// buffers, --file, --node): stale facts are not computed and
// on:"ignoreEntry" rules are not evaluated.
func runPipeline(root string, loaded config.LoadResult, severity []string, overlays map[string][]byte, cancelled func() bool, noCache bool, partial bool) (out *pipelineOutput, err error) {
	// On error after lowering, callers get a partial output carrying
	// the run id and config hash (§15.2 tool-error evaluation). An
	// uncontained panic becomes backbone/tool/crash (§15.2).
	var partialOut *pipelineOutput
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
	configHash := artifacts.ConfigHash(loweredBytes)
	runID, err := artifacts.NewRunID()
	if err != nil {
		return nil, ioErr(err)
	}
	partialOut = &pipelineOutput{RunID: runID, ConfigHash: configHash}

	var modulePaths []string
	for _, m := range low.Modules {
		modulePaths = append(modulePaths, m.Source)
	}
	stage := func() (*ir.IR, *scan.Result, []rules.DiagWarning, ir.Meta, *diagnostics.ToolError) {
		scanRes, serr := scan.Compute(root, cfg, modulePaths, nil)
		if serr != nil {
			return nil, nil, nil, ir.Meta{}, asToolErr(serr)
		}
		// S2: harvest per enabled language through the bridge
		// (§6.4–§6.5) with the §23 cache.
		outcome := harvestAll(root, cfg, scanRes, overlays, noCache, loweredBytes, cancelled)
		meta := ir.Meta{
			Kernel:   ir.Kernel{Name: "backbone", Version: version.Version},
			Adapters: []ir.AdapterInfo{},
			RunID:    runID,
			Stage:    "final",
		}
		// §11.12: adapters sorted by language.
		metaLangs := make([]string, 0, len(outcome.descs))
		for lang := range outcome.descs {
			metaLangs = append(metaLangs, lang)
		}
		sort.Strings(metaLangs)
		for _, lang := range metaLangs {
			if ai := adapterInfo(outcome.descs[lang]); ai != nil {
				meta.Adapters = append(meta.Adapters, *ai)
			}
		}
		asmRes, aerr := assemble.Build(assemble.Input{
			Root: root, Config: cfg, ConfigHash: configHash,
			Scan: scanRes, Meta: meta,
			Records: outcome.records, TrackedTypes: outcome.trackedTypes,
			AdapterMissing: outcome.missing, CrashedLangs: outcome.crashed,
		})
		if aerr != nil {
			return nil, nil, nil, meta, asToolErr(aerr)
		}
		doc := asmRes.IR
		doc.Meta = meta
		// S3: derived facts (§12).
		derive.Derive(doc, cfg, scanRes)

		var asmWarnings []rules.DiagWarning
		for _, w := range asmRes.Warnings {
			asmWarnings = append(asmWarnings, rules.DiagWarning{ID: w.ID, Key: w.Key, Kind: w.Kind, Message: w.Message})
		}
		for _, w := range outcome.warnings {
			asmWarnings = append(asmWarnings, rules.DiagWarning{ID: w.ID, Key: w.Key, Kind: w.Kind, Message: w.Message})
		}
		// §2.3: a non-empty configuration with no non-ignore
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
			asmWarnings = append(asmWarnings, rules.DiagWarning{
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
		return nil, ErrCancelled
	}
	// S5 (§16.1, §18): render graph artifacts now (written at S8).
	// Rendering faults join the document errors so evaluation and
	// the crash report see them (§15.4); emit strips them back out
	// of ir.json (§18.4).
	g, graphJSON, graphMMD, graphDOT, renderFaults := graph.Render(*doc)
	if len(renderFaults) > 0 {
		doc.Errors = append(doc.Errors, renderFaults...)
	}
	// CLI severities (§5.4 step 3): restricted ids are a usage
	// error; unknown ids are a stale-reference (§17).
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
		if diagnostics.RestrictedSeverityID(id) {
			return nil, &diagnostics.ToolError{ID: "backbone/tool/usage", Message: fmt.Sprintf("--severity must not name restricted id %q", id)}
		}
		cliSev[id] = level
	}
	for id := range cliSev {
		if !severityIDKnown(cfg, id) {
			asmWarnings = append(asmWarnings, rules.DiagWarning{
				ID: "backbone/config/stale-reference", Key: id, Kind: "cli",
				Message: fmt.Sprintf("--severity references unknown id %q", id),
			})
		}
	}
	opts := rules.Options{
		Scan:             scanRes,
		CliSeverity:      cliSev,
		AssembleWarnings: asmWarnings,
		LoweringWarnings: low.Warnings,
		ScanTies:         scanRes.Ties,
		RunID:            runID,
	}

	// Rules (§13) plus kernel diagnostics (§15).
	ruleResults, rerr := rules.Evaluate(doc, cfg, opts)
	if rerr != nil {
		return nil, asToolErr(rerr)
	}
	diagResults := rules.DiagnosticResults(doc, cfg, opts)
	all := append(append([]ir.Result{}, ruleResults...), diagResults...)

	// Suppression (§14.4 steps 1–2), then ignoreEntry rules (step 3),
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
	kept, suppressed, status1, merr2 := ignore.Match(ordinary, all, doc, forbidden, partial)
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
		var rerr error
		metaResults, rerr = rules.EvaluateIgnoreEntryRules(doc, cfg, opts)
		if rerr != nil {
			return nil, asToolErr(rerr)
		}
	}
	kept2, suppressed2, status2, merr3 := ignore.Match(metaEntries, metaResults, doc, forbidden, partial)
	if merr3 != nil {
		return nil, asToolErr(merr3)
	}
	kept = append(kept, kept2...)
	suppressed = append(suppressed, suppressed2...)
	if cancelled != nil && cancelled() {
		return nil, ErrCancelled
	}
	return &pipelineOutput{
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
	}, nil
}

// buildEvaluation assembles the §17 evaluation from a pipeline output
// with already-filtered result lists.
func buildEvaluation(out *pipelineOutput, kept, suppressed []ir.Result, status []ir.IgnoreStatus) ir.Evaluation {
	if kept == nil {
		kept = []ir.Result{}
	}
	if suppressed == nil {
		suppressed = []ir.Result{}
	}
	if status == nil {
		status = []ir.IgnoreStatus{}
	}
	summary := ir.Summary{Suppressed: len(suppressed)}
	for _, r := range kept {
		switch r.Severity {
		case "error":
			summary.Error++
		case "warning":
			summary.Warning++
		case "info":
			summary.Info++
		}
	}
	return ir.Evaluation{
		IRVersion:    ir.IRVersion,
		ConfigHash:   out.ConfigHash,
		Results:      kept,
		Suppressed:   suppressed,
		IgnoreStatus: status,
		Summary:      summary,
		Meta: ir.EvalMeta{
			Kernel:   out.Meta.Kernel,
			Adapters: out.Meta.Adapters,
			RunID:    out.RunID,
		},
	}
}

// runNonEmpty executes the pipeline for a lowered, non-empty
// configuration, emits artifacts, and prints per the command (§16.2).
func runNonEmpty(req Request, root string, loaded config.LoadResult, stdout io.Writer, stderr io.Writer) int {
	// The ignore listing is a full run (§14.5): --file/--node do not
	// make it partial, so every entry carries a computed status.
	out, perr := runPipeline(root, loaded, req.Severity, nil, nil, req.NoCache, req.Command != "ignore" && (req.File != "" || req.Node != ""))
	if perr != nil {
		hash, rid := "", ""
		if out != nil {
			hash, rid = out.ConfigHash, out.RunID
		}
		if terr, ok := perr.(*diagnostics.ToolError); ok {
			return fail(req, stderr, terr, root, hash, rid)
		}
		return fail(req, stderr, asToolErr(perr), root, hash, rid)
	}
	cfg := out.Cfg
	doc := out.Doc
	kept := out.Kept
	suppressed := out.Suppressed
	status := out.Status
	diagResults := out.DiagResults

	// Partial filters (§16.2): --file / --node filter results, summary and
	// exit code; ignoreStatus then lists only used or unreachable entries.
	// The ignore listing stays full (§14.5).
	partial := req.Command != "ignore" && (req.File != "" || req.Node != "")
	if partial {
		kept = filterResults(kept, req, doc)
		suppressed = filterResults(suppressed, req, doc)
		filtered := status[:0]
		for _, s := range status {
			if s.Status == "used" || s.Status == "unreachable" {
				filtered = append(filtered, s)
			}
		}
		status = filtered
	}
	rules.SortResults(kept)
	rules.SortResults(suppressed)
	sort.Slice(status, func(i, j int) bool { return status[i].ID < status[j].ID })
	evaluation := buildEvaluation(out, kept, suppressed, status)

	// S11: emit artifacts.
	if terr := emitNonEmpty(root, req.Command, loaded, out, evaluation, stdout); terr != nil {
		return fail(req, stderr, terr, root, out.ConfigHash, out.RunID)
	}

	switch req.Command {
	case "ir":
		return irExitCode(req, diagResults)
	case "ignore":
		if terr := printIgnoreList(stdout, cfg.Ignore, status, req); terr != nil {
			return fail(req, stderr, ioErr(terr), root, out.ConfigHash, out.RunID)
		}
		return exitcode.Decide(false, req.FailOn, toExitResults(kept))
	default: // check, prep, report
		if req.Format == "json" {
			b, err := canon.MarshalFile(evaluation)
			if err != nil {
				return fail(req, stderr, ioErr(err), root, out.ConfigHash, out.RunID)
			}
			_, _ = stdout.Write(b)
		} else {
			printTextResults(stdout, kept, suppressed, req.ShowSuppressed, doc)
		}
		return exitcode.Decide(false, req.FailOn, toExitResults(kept))
	}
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

func adapterInfo(d adapterclient.Describe) *ir.AdapterInfo {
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

// writeCrashReport writes .backbone/artifacts/crash/<runId>.json
// when the run contained kernel faults (§15.4–§15.5), faults sorted
// by (file, range.start, id) with absent values first.
func writeCrashReport(root string, doc *ir.IR) *diagnostics.ToolError {
	adapterFor := map[string]ir.FaultAdapter{}
	for _, ai := range doc.Meta.Adapters {
		adapterFor[ai.Language] = ir.FaultAdapter{Language: ai.Language, AdapterVersion: ai.AdapterVersion}
	}
	detail := func(id, msg, lang string) ir.FaultDetail {
		if msg == "" {
			msg = id
		}
		d := ir.FaultDetail{Message: msg}
		if id == "backbone/adapter/crash" {
			if a, ok := adapterFor[lang]; ok {
				aa := a
				d.Adapter = &aa
			}
		}
		return d
	}
	var faults []ir.Fault
	for _, f := range doc.Files {
		for _, er := range f.Errors {
			if er.Class != "kernel" {
				continue
			}
			faults = append(faults, ir.Fault{ID: er.ID, File: f.Path, Range: er.Range, Detail: detail(er.ID, er.Detail, f.Language)})
		}
	}
	for _, er := range doc.Errors {
		if er.Class != "kernel" {
			continue
		}
		faults = append(faults, ir.Fault{ID: er.ID, File: er.File, Range: er.Range, Detail: detail(er.ID, er.Detail, "")})
	}
	if len(faults) == 0 {
		return nil
	}
	sort.SliceStable(faults, func(i, j int) bool {
		a, b := faults[i], faults[j]
		if a.File != b.File {
			return ir.StringLess(a.File, b.File)
		}
		aNil, bNil := a.Range == nil, b.Range == nil
		if aNil != bNil {
			return aNil
		}
		if !aNil {
			as, bs := a.Range.Start, b.Range.Start
			if as != bs {
				return as[0] < bs[0] || (as[0] == bs[0] && as[1] < bs[1])
			}
		}
		return a.ID < b.ID
	})
	report := ir.CrashReport{
		Faults: faults,
		Meta:   ir.CrashMeta{Kernel: doc.Meta.Kernel, RunID: doc.Meta.RunID, Adapters: doc.Meta.Adapters},
	}
	b, err := canon.Marshal(report)
	if err != nil {
		return ioErr(err)
	}
	rel := ".backbone/artifacts/crash/" + doc.Meta.RunID + ".json"
	if err := artifacts.WriteAtomic(filepath.Join(root, filepath.FromSlash(rel)), b); err != nil {
		return ioErr(err)
	}
	return nil
}

// severityIDKnown reports whether id may be named by --severity
// (§5.4 step 3): a rule or directory-entry id, a §25 code-table
// diagnostic id, or a hook result id hook/<hookName>.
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
	for _, h := range cfg.Hooks {
		if id == "hook/"+h.Name {
			return true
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

func toExitResults(results []ir.Result) []exitcode.Result {
	out := make([]exitcode.Result, len(results))
	for i, r := range results {
		out[i] = exitcode.Result{Class: r.Class, Severity: r.Severity}
	}
	return out
}

func irExitCode(req Request, diagResults []ir.Result) int {
	failOn := req.FailOn
	if failOn == "" {
		failOn = "error"
	}
	for _, r := range diagResults {
		if r.Class == "kernelFault" && exitcode.Meets(r.Severity, failOn) {
			return exitcode.KernelFault
		}
	}
	return exitcode.OK
}

func filterResults(results []ir.Result, req Request, doc *ir.IR) []ir.Result {
	var fileMask *mask.Mask
	if req.File != "" {
		if mk, err := mask.Compile(req.File); err == nil {
			m := mk
			fileMask = &m
		}
	}
	nodeByID := map[string]*ir.Node{}
	for i := range doc.Nodes {
		nodeByID[doc.Nodes[i].BackboneID] = &doc.Nodes[i]
	}
	out := results[:0]
	for _, r := range results {
		file := r.File
		if file == "" && r.BackboneID != "" {
			if n, ok := nodeByID[r.BackboneID]; ok {
				file = n.File
			}
		}
		if fileMask != nil && !fileMask.Match(file) && !fileMask.PrefixMatch(file) {
			continue
		}
		if req.Node != "" {
			if r.BackboneID == "" || !mask.GlobMatch(req.Node, r.BackboneID) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// emitNonEmpty writes the S11 artifacts for a non-empty run (§16.1).
func emitNonEmpty(root, command string, loaded config.LoadResult, out *pipelineOutput, evaluation ir.Evaluation, stdout io.Writer) *diagnostics.ToolError {
	cfg := out.Cfg
	doc := out.Doc
	bb := filepath.Join(root, ".backbone")
	write := func(rel string, b []byte) *diagnostics.ToolError {
		if err := artifacts.WriteAtomic(filepath.Join(root, rel), b); err != nil {
			return ioErr(err)
		}
		return nil
	}
	// Config artifacts (§4.6).
	configFileBytes, err := canon.MarshalFile(cfg)
	if err != nil {
		return ioErr(err)
	}
	if terr := write(".backbone/artifacts/config/config.json", configFileBytes); terr != nil {
		return terr
	}
	var inputs []ir.Input
	if loaded.Lowered != nil {
		for _, m := range loaded.Lowered.Modules {
			inputs = append(inputs, ir.Input{SHA256: m.SHA256, Source: m.Source})
		}
		sort.Slice(inputs, func(i, j int) bool { return inputs[i].Source < inputs[j].Source })
	}
	if inputs == nil {
		inputs = []ir.Input{}
	}
	inBytes, err := canon.MarshalFile(inputs)
	if err != nil {
		return ioErr(err)
	}
	if terr := write(".backbone/artifacts/config/inputs.json", inBytes); terr != nil {
		return terr
	}
	// Crash report (§15.5) first: it reads rendering faults from
	// doc.Errors, which are stripped from ir.json below (§18.4).
	if terr := writeCrashReport(root, doc); terr != nil {
		return terr
	}
	stripRenderFaults(doc)
	// Final IR (§11) — the only write of ir.json.
	irBytes, err := canon.MarshalFile(doc)
	if err != nil {
		return ioErr(err)
	}
	if terr := write(".backbone/artifacts/ir/ir.json", irBytes); terr != nil {
		return terr
	}
	// Graph artifacts (§18), rendered at S5.
	if terr := write(".backbone/artifacts/graph/graph.json", out.GraphJSON); terr != nil {
		return terr
	}
	if terr := write(".backbone/artifacts/graph/graph.mmd", out.GraphMMD); terr != nil {
		return terr
	}
	if terr := write(".backbone/artifacts/graph/graph.dot", out.GraphDOT); terr != nil {
		return terr
	}
	// Evaluation output (§17) for commands that have one.
	if hasEvaluation(command) {
		evBytes, err := canon.MarshalFile(evaluation)
		if err != nil {
			return ioErr(err)
		}
		if terr := write(".backbone/artifacts/eval/evaluation.json", evBytes); terr != nil {
			return terr
		}
		if command == "report" {
			if terr := writeReports(root, evaluation, out.Graph, evBytes); terr != nil {
				return terr
			}
		}
	}
	// NOTE.md (§3.7): present only when no non-ignore directory entry exists.
	hasNonIgnore := false
	for _, d := range cfg.Directories {
		if !d.Ignore {
			hasNonIgnore = true
			break
		}
	}
	if hasNonIgnore {
		if err := artifacts.RemoveAll(filepath.Join(bb, "NOTE.md")); err != nil {
			return ioErr(err)
		}
	} else {
		if terr := write(".backbone/NOTE.md", []byte(housekeeping.NoteMD)); terr != nil {
			return terr
		}
	}
	// repo.d.ts (§3.6).
	if terr := write(".backbone/types/repo.d.ts", []byte(repoDTS(cfg))); terr != nil {
		return terr
	}
	if command == "ir" {
		if _, err := stdout.Write(irBytes); err != nil {
			return ioErr(err)
		}
	}
	return nil
}

// stripRenderFaults removes §18.4 rendering-fault entries from the
// document errors: they appear in graph.json, the crash report, and
// the kernel-fault result, but never in ir.json (§18.4).
func stripRenderFaults(doc *ir.IR) {
	kept := doc.Errors[:0]
	for _, e := range doc.Errors {
		if e.ID == graph.RenderFaultID {
			continue
		}
		kept = append(kept, e)
	}
	doc.Errors = kept
}

func repoDTS(cfg *config.Config) string {
	var types []string
	for t := range cfg.NodeTypes {
		types = append(types, t)
	}
	sort.Strings(types)
	var hooks []string
	for _, h := range cfg.Hooks {
		hooks = append(hooks, h.Name)
	}
	sort.Strings(hooks)
	var fields []string
	if len(types) > 0 {
		fields = append(fields, "nodeType: "+quoteUnion(types))
	}
	if len(hooks) > 0 {
		fields = append(fields, "hook: "+quoteUnion(hooks))
	}
	inner := ""
	if len(fields) > 0 {
		inner = " " + strings.Join(fields, "; ") + "; "
	}
	return "declare module \"backbone\" {\n  interface RepoNames {" + inner + "}\n}\nexport {};\n"
}

func quoteUnion(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "\"" + n + "\""
	}
	return strings.Join(quoted, " | ")
}

// writeReportResult renders one result line for backbone-report.md:
// severity and code, location (file:line:col when present), message,
// ignore attribution, and the detail text on its own line.
func writeReportResult(b *strings.Builder, r ir.Result) {
	loc := ""
	if r.File != "" {
		loc = r.File
		if r.Range != nil {
			loc += fmt.Sprintf(":%d:%d", r.Range.Start[0], r.Range.Start[1])
		}
		loc += ": "
	}
	ignored := ""
	if len(r.IgnoreIDs) > 0 {
		ignored = " (ignored by: " + strings.Join(r.IgnoreIDs, ", ") + ")"
	}
	fmt.Fprintf(b, "- %s %s: %s%s%s\n", r.Severity, r.Code, loc, r.Message, ignored)
	if r.Detail != "" {
		fmt.Fprintf(b, "  %s\n", r.Detail)
	}
}

func writeReports(root string, evaluation ir.Evaluation, g ir.Graph, evBytes []byte) *diagnostics.ToolError {
	// backbone-report.json: the evaluation output plus graph counts,
	// hooks and outputs summaries (§22.2). Reports are not conformance
	// artifacts.
	var base map[string]any
	_ = json.Unmarshal(evBytes, &base)
	if base == nil {
		base = map[string]any{}
	}
	base["graph"] = map[string]any{"vertices": len(g.Vertices), "edges": len(g.Edges)}
	base["hooks"] = map[string]any{}
	reportBytes, err := canon.MarshalFile(base)
	if err != nil {
		return ioErr(err)
	}
	if terr := func() *diagnostics.ToolError {
		if err := artifacts.WriteAtomic(filepath.Join(root, ".backbone", "reports", "backbone-report.json"), reportBytes); err != nil {
			return ioErr(err)
		}
		return nil
	}(); terr != nil {
		return terr
	}
	var b strings.Builder
	b.WriteString("# Backbone report\n\n")
	fmt.Fprintf(&b, "- Errors: %d\n- Warnings: %d\n- Info: %d\n- Suppressed: %d\n\n",
		evaluation.Summary.Error, evaluation.Summary.Warning, evaluation.Summary.Info, evaluation.Summary.Suppressed)
	b.WriteString("Graph: [graph.mmd](../artifacts/graph/graph.mmd), [graph.dot](../artifacts/graph/graph.dot), [graph.json](../artifacts/graph/graph.json)\n\n")
	for _, r := range evaluation.Results {
		writeReportResult(&b, r)
	}
	if len(evaluation.Suppressed) > 0 {
		b.WriteString("\n## Suppressed\n\n")
		for _, r := range evaluation.Suppressed {
			writeReportResult(&b, r)
		}
	}
	b.WriteString("\n## Ignore entries\n\n")
	for _, s := range evaluation.IgnoreStatus {
		fmt.Fprintf(&b, "- %s %s (matched %d)\n", s.ID, s.Status, s.Matched)
	}
	if err := artifacts.WriteAtomic(filepath.Join(root, ".backbone", "reports", "backbone-report.md"), []byte(b.String())); err != nil {
		return ioErr(err)
	}
	return nil
}

func printTextResults(stdout io.Writer, kept, suppressed []ir.Result, showSuppressed bool, doc *ir.IR) {
	nodeLoc := map[string]string{}
	for _, n := range doc.Nodes {
		nodeLoc[n.BackboneID] = fmt.Sprintf("%s:%d:%d", n.File, n.Range.Start[0], n.Range.Start[1])
	}
	line := func(r ir.Result) string {
		loc := "-"
		switch {
		case r.File != "" && r.Range != nil:
			loc = fmt.Sprintf("%s:%d:%d", r.File, r.Range.Start[0], r.Range.Start[1])
		case r.File != "":
			loc = r.File
		case r.BackboneID != "" && nodeLoc[r.BackboneID] != "":
			loc = nodeLoc[r.BackboneID]
		}
		text := r.Message
		if r.Detail != "" {
			text = r.Detail
		}
		return fmt.Sprintf("%s %s %s: %s", loc, r.Severity, r.RuleID, text)
	}
	errs, warns, infos := 0, 0, 0
	for _, r := range kept {
		fmt.Fprintln(stdout, line(r))
		switch r.Severity {
		case "error":
			errs++
		case "warning":
			warns++
		case "info":
			infos++
		}
	}
	if showSuppressed {
		for _, r := range suppressed {
			fmt.Fprintf(stdout, "%s (suppressed: %s)\n", line(r), strings.Join(r.IgnoreIDs, ", "))
		}
	}
	fmt.Fprintf(stdout, "%d error(s), %d warning(s), %d info(s), %d suppressed\n",
		errs, warns, infos, len(suppressed))
}

// printIgnoreList prints the §14.5 listing: every entry with status
// and match count, filtered by --stale and/or --rule when given.
// --format json emits a canonical JSON array of the same rows.
func printIgnoreList(stdout io.Writer, entries []config.IgnoreEntry, status []ir.IgnoreStatus, req Request) error {
	byID := map[string]ir.IgnoreStatus{}
	for _, s := range status {
		byID[s.ID] = s
	}
	type row struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Matched int    `json:"matched"`
	}
	var rows []row
	for _, e := range entries {
		if req.Rule != "" {
			found := false
			for _, rid := range e.Rules {
				if rid == req.Rule {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		s, ok := byID[e.ID]
		st := "-"
		matched := 0
		if ok {
			st = s.Status
			matched = s.Matched
		}
		if req.Stale && st != "stale" {
			continue
		}
		rows = append(rows, row{ID: e.ID, Status: st, Matched: matched})
	}
	if req.Format == "json" {
		if rows == nil {
			rows = []row{}
		}
		b, err := canon.MarshalFile(rows)
		if err != nil {
			return err
		}
		_, err = stdout.Write(b)
		return err
	}
	for _, r := range rows {
		fmt.Fprintf(stdout, "%s %s %d\n", r.ID, r.Status, r.Matched)
	}
	return nil
}
