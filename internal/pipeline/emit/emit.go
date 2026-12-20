package emit

import (
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/atomicwrite"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canonfile"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/confighash"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/runid"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/sha256hex"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/note"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/runout"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/version"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/graph"
)

// Input is one artifact emission. Exactly one of three outcomes is
// written: a tool error (ToolError set), an empty configuration
// (Output nil), or a completed non-empty run.
type Input struct {
	Root    string
	Command string
	Loaded  config.LoadResult
	// Output and Evaluation are the completed non-empty run.
	Output     *runout.Output
	Evaluation ir.Evaluation
	Stdout     io.Writer
	// ToolError replaces the run artifacts with the tool-error
	// evaluation (ConfigHash only when lowering succeeded) and, for
	// backbone/tool/crash, a crash report. RunID is the pipeline run id
	// when one exists; a fresh one is minted otherwise.
	ToolError  *diagnostics.ToolError
	ConfigHash string
	RunID      string
}

// Emit writes the S11 artifacts for one run outcome.
func Emit(in Input) *diagnostics.ToolError {
	stdout := in.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	switch {
	case in.ToolError != nil:
		emitToolError(in.Root, in.Command, in.ToolError, in.ConfigHash, in.RunID)
		return nil
	case in.Output == nil:
		return emitEmpty(in.Root, in.Command, in.Loaded, stdout)
	default:
		return emitNonEmpty(in.Root, in.Command, in.Loaded, in.Output, in.Evaluation, stdout)
	}
}

// emitToolError cleans the artifacts a tool error invalidates and
// writes the tool-error evaluation and crash report.
func emitToolError(root, command string, terr *diagnostics.ToolError, configHash, runID string) {
	if root == "" {
		return
	}
	_ = cleanToolError(root)
	if runID == "" {
		if id, err := runid.New(); err == nil {
			runID = id
		}
	}
	if terr.ID == "backbone/tool/crash" && runID != "" {
		doc := &ir.IR{
			Meta:   ir.Meta{Kernel: ir.Kernel{Name: "backbone", Version: version.Version}, RunID: runID},
			Errors: []ir.DocError{{Class: "kernel", ID: terr.ID, File: terr.File, Detail: terr.Message}},
		}
		if terr.Line > 0 {
			col := terr.Col
			if col < 1 {
				col = 1
			}
			doc.Errors[0].Range = &ir.Range{Start: ir.Pos{terr.Line, col}, End: ir.Pos{terr.Line, col + 1}}
		}
		_ = writeCrashReport(root, doc, nil)
	}
	if hasEvaluation(command) && runID != "" {
		body := ir.ToolErrorBody{ID: terr.ID, Message: terr.Message, File: terr.File, Detail: terr.Detail}
		ev := toolEvaluation(runID, body, configHash)
		if b, err := canonfile.Marshal(ev); err == nil {
			_ = atomicwrite.Write(filepath.Join(root, ".backbone", "artifacts", "eval", "evaluation.json"), b)
		}
	}
}

// emitNonEmpty writes the S11 artifacts for a non-empty run.
func emitNonEmpty(root, command string, loaded config.LoadResult, out *runout.Output, evaluation ir.Evaluation, stdout io.Writer) *diagnostics.ToolError {
	cfg := out.Cfg
	doc := out.Doc
	bb := filepath.Join(root, ".backbone")
	write := func(rel string, b []byte) *diagnostics.ToolError {
		if err := atomicwrite.Write(filepath.Join(root, rel), b); err != nil {
			return ioErr(err)
		}
		return nil
	}
	// Config artifacts.
	configFileBytes, err := canonfile.Marshal(cfg)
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
	inBytes, err := canonfile.Marshal(inputs)
	if err != nil {
		return ioErr(err)
	}
	if terr := write(".backbone/artifacts/config/inputs.json", inBytes); terr != nil {
		return terr
	}
	// Crash report first: it reads rendering faults from
	// doc.Errors, which are stripped from ir.json below.
	if terr := writeCrashReport(root, doc, out.Crashes); terr != nil {
		return terr
	}
	stripRenderFaults(doc)
	// Final IR — the only write of ir.json.
	irBytes, err := canonfile.Marshal(doc)
	if err != nil {
		return ioErr(err)
	}
	if terr := write(".backbone/artifacts/ir/ir.json", irBytes); terr != nil {
		return terr
	}
	// Graph artifacts, rendered at S5.
	if terr := write(".backbone/artifacts/graph/graph.json", out.GraphJSON); terr != nil {
		return terr
	}
	if terr := write(".backbone/artifacts/graph/graph.mmd", out.GraphMMD); terr != nil {
		return terr
	}
	if terr := write(".backbone/artifacts/graph/graph.dot", out.GraphDOT); terr != nil {
		return terr
	}
	// Evaluation output for commands that have one.
	if hasEvaluation(command) {
		evBytes, err := canonfile.Marshal(evaluation)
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
	// NOTE.md: present only when no non-ignore directory entry exists.
	hasNonIgnore := false
	for _, d := range cfg.Directories {
		if !d.Ignore {
			hasNonIgnore = true
			break
		}
	}
	if hasNonIgnore {
		if err := removeIfExists(filepath.Join(bb, "NOTE.md")); err != nil {
			return ioErr(err)
		}
	} else {
		if terr := write(".backbone/NOTE.md", []byte(note.NoteMD)); terr != nil {
			return terr
		}
	}
	// repo.d.ts.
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

// stripRenderFaults removes rendering-fault entries from the
// document errors: they appear in graph.json, the crash report, and
// the kernel-fault result, but never in ir.json.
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

func emitEmpty(root, command string, loaded config.LoadResult, stdout io.Writer) *diagnostics.ToolError {
	runID, err := runid.New()
	if err != nil {
		return &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
	}
	bb := filepath.Join(root, ".backbone")
	if err := removeIfExists(filepath.Join(bb, "types", "repo.d.ts")); err != nil {
		return ioErr(err)
	}
	if err := removeIfExists(filepath.Join(bb, "reports")); err != nil {
		return ioErr(err)
	}
	if err := atomicwrite.Write(filepath.Join(bb, "NOTE.md"), []byte(note.NoteMD)); err != nil {
		return ioErr(err)
	}
	lowered := []byte("{}")
	if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "config", "config.json"), append(append([]byte{}, lowered...), '\n')); err != nil {
		return ioErr(err)
	}
	var inputs []ir.Input
	if loaded.Lowered != nil {
		// Every evaluated module, sorted by source.
		for _, m := range loaded.Lowered.Modules {
			inputs = append(inputs, ir.Input{SHA256: m.SHA256, Source: m.Source})
		}
		sort.Slice(inputs, func(i, j int) bool { return inputs[i].Source < inputs[j].Source })
		if inputs == nil {
			inputs = []ir.Input{}
		}
	} else if loaded.Exists {
		inputs = []ir.Input{{
			SHA256: sha256hex.Of(loaded.Bytes),
			Source: config.FileName,
		}}
	} else {
		inputs = []ir.Input{}
	}
	inBytes, err := canonfile.Marshal(inputs)
	if err != nil {
		return ioErr(err)
	}
	if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "config", "inputs.json"), inBytes); err != nil {
		return ioErr(err)
	}
	hash := confighash.Hash(lowered)
	doc := emptyIR(hash, runID)
	irBytes, err := canonfile.Marshal(doc)
	if err != nil {
		return ioErr(err)
	}
	if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "ir", "ir.json"), irBytes); err != nil {
		return ioErr(err)
	}
	gbytes, err := canonfile.Marshal(emptyGraph(runID))
	if err != nil {
		return ioErr(err)
	}
	if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "graph", "graph.json"), gbytes); err != nil {
		return ioErr(err)
	}
	if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "graph", "graph.mmd"), []byte(ir.EmptyGraphMMD)); err != nil {
		return ioErr(err)
	}
	if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "graph", "graph.dot"), []byte(ir.EmptyGraphDOT)); err != nil {
		return ioErr(err)
	}
	if hasEvaluation(command) {
		ev, err := canonfile.Marshal(emptyEvaluation(hash, runID))
		if err != nil {
			return ioErr(err)
		}
		if err := atomicwrite.Write(filepath.Join(bb, "artifacts", "eval", "evaluation.json"), ev); err != nil {
			return ioErr(err)
		}
	}
	if command == "ir" {
		if _, err := stdout.Write(irBytes); err != nil {
			return ioErr(err)
		}
	}
	return nil
}

func ioErr(err error) *diagnostics.ToolError {
	return &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
}

func hasEvaluation(command string) bool {
	switch command {
	case "check", "report", "ignore", "lsp":
		return true
	default:
		return false
	}
}

// removeIfExists removes path if it exists.
func removeIfExists(path string) error {
	err := os.RemoveAll(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// cleanToolError deletes the artifacts a tool error invalidates. Crash
// reports already written are left in place. The caller deletes the run
// directory as well.
func cleanToolError(root string) error {
	bb := filepath.Join(root, ".backbone")
	paths := []string{
		filepath.Join(bb, "artifacts", "run"),
		filepath.Join(bb, "artifacts", "ir", "ir.json"),
		filepath.Join(bb, "artifacts", "graph", "graph.json"),
		filepath.Join(bb, "artifacts", "graph", "graph.mmd"),
		filepath.Join(bb, "artifacts", "graph", "graph.dot"),
		filepath.Join(bb, "artifacts", "config", "config.json"),
		filepath.Join(bb, "artifacts", "config", "inputs.json"),
		filepath.Join(bb, "types", "repo.d.ts"),
		filepath.Join(bb, "NOTE.md"),
		filepath.Join(bb, "reports"),
	}
	for _, p := range paths {
		if err := removeIfExists(p); err != nil {
			return err
		}
	}
	return nil
}
