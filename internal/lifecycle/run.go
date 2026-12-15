// Package lifecycle runs S0, S1, and the empty-configuration S11 (§2.3, §16).
// Harvest, derive, hooks, codegen, rules, and suppression are stubs.
package lifecycle

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/artifacts"
	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/exitcode"
	"github.com/huseyinonalcom/hoc-backbone/internal/graph"
	"github.com/huseyinonalcom/hoc-backbone/internal/housekeeping"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/root"
	"github.com/huseyinonalcom/hoc-backbone/internal/version"
)

// Request is one CLI invocation after flag parsing.
type Request struct {
	Command        string
	CWD            string
	ExplicitRoot   string
	Env            []string
	NoHousekeeping bool
	NoCache        bool
	FailOn         string
	Stdout         io.Writer
	Stderr         io.Writer
	Severity       []string // --severity <id>=<level|off>
	Format         string   // "", "text", or "json"
	File           string   // --file mask filter
	Node           string   // --node idGlob filter
	Stale          bool     // ignore list --stale
	ShowSuppressed bool     // --show-suppressed
	Rule           string   // ignore list --rule filter
}

// Run executes the command. Empty configurations finish here. Any other
// config stops with backbone/config/parser-missing until §4.2 exists.
func Run(req Request) int {
	stdout := req.Stdout
	stderr := req.Stderr
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	root, err := rootOf(req)
	if err != nil {
		return fail(req, stderr, &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}, "", "", "")
	}
	// §16.2: an invalid --file mask is a usage error, not a silently
	// unfiltered run (the CLI validates too; this guards direct
	// lifecycle.Run callers).
	if req.File != "" {
		if _, merr := mask.Compile(req.File); merr != nil {
			return fail(req, stderr, &diagnostics.ToolError{
				ID: "backbone/tool/usage", Message: fmt.Sprintf("--file mask %q is invalid: %v", req.File, merr),
			}, root, "", "")
		}
	}
	lock, err := housekeeping.Acquire(root, stderr)
	if err != nil {
		return fail(req, stderr, &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot lock .backbone/lock: " + err.Error()}, "", "", "")
	}
	defer lock.Release()

	skip := housekeeping.Skip(req.NoHousekeeping, req.Env)
	if !skip {
		if terr := s0(root); terr != nil {
			return fail(req, stderr, terr, root, "", "")
		}
	}

	// S1 (§4, §5).
	loaded, terr := config.Load(root)
	if terr != nil {
		if !skip {
			if merr := dropConfigLine(root); merr != nil {
				return fail(req, stderr, merr, root, "", "")
			}
		}
		return fail(req, stderr, terr, root, "", "")
	}
	if !skip && !loaded.Empty {
		// §3.4 item 2: a configuration that is no longer empty loses the
		// generated-config line from the managed block.
		if merr := dropConfigLine(root); merr != nil {
			return fail(req, stderr, merr, root, "", "")
		}
	}
	if loaded.Empty {
		// §15.2/§17: --severity must not name a restricted id. The
		// empty path rejects here (hash of the empty lowered config,
		// as emitEmpty records); non-empty runs reject in the
		// pipeline with the lowered config hash attached.
		for _, spec := range req.Severity {
			id, _, found := strings.Cut(spec, "=")
			if found && diagnostics.RestrictedSeverityID(id) {
				return fail(req, stderr, &diagnostics.ToolError{
					ID: "backbone/tool/usage", Message: fmt.Sprintf("--severity must not name restricted id %q", id),
				}, root, artifacts.ConfigHash([]byte("{}")), "")
			}
		}
		// S2–S10 do not run (§2.3). S11 writes the empty artifacts.
		if terr := emitEmpty(root, req.Command, loaded, stdout); terr != nil {
			return fail(req, stderr, terr, root, "", "")
		}
		return exitcode.Decide(false, req.FailOn, nil)
	}

	// S2–S11 for a non-empty configuration (§16.1). lsp is dispatched
	// before the lock (it acquires per run).
	switch req.Command {
	case "check", "prep", "report", "ir", "ignore":
		return runNonEmpty(req, root, loaded, stdout, stderr)
	default:
		// "lsp" never reaches here from the CLI (pre-dispatched to
		// lsp.Serve); anything else is not a §16.2 command.
		return fail(req, stderr, &diagnostics.ToolError{
			ID:      "backbone/tool/usage",
			Message: fmt.Sprintf("unknown command %q", req.Command),
		}, root, "", "")
	}
}

func rootOf(req Request) (string, error) {
	cwd := req.CWD
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return root.Find(cwd, req.ExplicitRoot)
}

// fail handles a tool error (§15.2): stderr line, artifact cleanup,
// the tool-error evaluation (configHash only when lowering succeeded,
// i.e. configHash != ""), and a crash report for backbone/tool/crash.
// runID is the pipeline run id when one exists; a fresh one is minted
// otherwise.
func fail(req Request, stderr io.Writer, terr *diagnostics.ToolError, root, configHash, runID string) int {
	fmt.Fprintln(stderr, terr.Format())
	if root != "" {
		_ = artifacts.CleanToolError(root)
		if runID == "" {
			if id, err := artifacts.NewRunID(); err == nil {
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
			_ = writeCrashReport(root, doc)
		}
		if hasEvaluation(req.Command) && runID != "" {
			body := ir.ToolErrorBody{ID: terr.ID, Message: terr.Message, File: terr.File, Detail: terr.Detail}
			ev := ir.ToolEvaluation(runID, body, configHash)
			if b, err := canon.MarshalFile(ev); err == nil {
				_ = artifacts.WriteAtomic(filepath.Join(root, ".backbone", "artifacts", "eval", "evaluation.json"), b)
			}
		}
	}
	return exitcode.ToolError
}

func s0(root string) *diagnostics.ToolError {
	gitPath := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(gitPath)
	if err != nil && !os.IsNotExist(err) {
		return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot read .gitignore: " + err.Error()}
	}
	content := string(raw)
	if _, terr := housekeeping.ApplyGitignore(content, housekeeping.BlockHasConfigLine(content)); terr != nil {
		return terr
	}
	configPath := filepath.Join(root, config.FileName)
	_, statErr := os.Stat(configPath)
	created := false
	if statErr != nil {
		if !os.IsNotExist(statErr) {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: statErr.Error()}
		}
		tmpl := config.UntypedTemplate
		if config.ResolveBackbonePackage(root) {
			tmpl = config.TypedTemplate
		}
		if err := artifacts.WriteAtomic(configPath, []byte(tmpl)); err != nil {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot write " + config.FileName + ": " + err.Error()}
		}
		created = true
	}
	include := created || housekeeping.BlockHasConfigLine(content)
	next, terr := housekeeping.ApplyGitignore(content, include)
	if terr != nil {
		return terr
	}
	if next != content {
		if err := artifacts.WriteAtomic(gitPath, []byte(next)); err != nil {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot write .gitignore: " + err.Error()}
		}
	}
	return nil
}

func dropConfigLine(root string) *diagnostics.ToolError {
	gitPath := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(gitPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot read .gitignore: " + err.Error()}
	}
	if !housekeeping.BlockHasConfigLine(string(raw)) {
		return nil
	}
	next, terr := housekeeping.ApplyGitignore(string(raw), false)
	if terr != nil {
		return terr
	}
	if next != string(raw) {
		if err := artifacts.WriteAtomic(gitPath, []byte(next)); err != nil {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot write .gitignore: " + err.Error()}
		}
	}
	return nil
}

func emitEmpty(root, command string, loaded config.LoadResult, stdout io.Writer) *diagnostics.ToolError {
	runID, err := artifacts.NewRunID()
	if err != nil {
		return &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
	}
	bb := filepath.Join(root, ".backbone")
	if err := artifacts.RemoveAll(filepath.Join(bb, "types", "repo.d.ts")); err != nil {
		return ioErr(err)
	}
	if err := artifacts.RemoveAll(filepath.Join(bb, "reports")); err != nil {
		return ioErr(err)
	}
	if err := artifacts.WriteAtomic(filepath.Join(bb, "NOTE.md"), []byte(housekeeping.NoteMD)); err != nil {
		return ioErr(err)
	}
	lowered := []byte("{}")
	if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "config", "config.json"), append(append([]byte{}, lowered...), '\n')); err != nil {
		return ioErr(err)
	}
	var inputs []ir.Input
	if loaded.Lowered != nil {
		// §4.6: every evaluated module, sorted by source.
		for _, m := range loaded.Lowered.Modules {
			inputs = append(inputs, ir.Input{SHA256: m.SHA256, Source: m.Source})
		}
		sort.Slice(inputs, func(i, j int) bool { return inputs[i].Source < inputs[j].Source })
		if inputs == nil {
			inputs = []ir.Input{}
		}
	} else if loaded.Exists {
		inputs = []ir.Input{{
			SHA256: artifacts.SHA256Hex(loaded.Bytes),
			Source: config.FileName,
		}}
	} else {
		inputs = []ir.Input{}
	}
	inBytes, err := canon.MarshalFile(inputs)
	if err != nil {
		return ioErr(err)
	}
	if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "config", "inputs.json"), inBytes); err != nil {
		return ioErr(err)
	}
	hash := artifacts.ConfigHash(lowered)
	doc := ir.EmptyIR(hash, runID)
	irBytes, err := canon.MarshalFile(doc)
	if err != nil {
		return ioErr(err)
	}
	if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "ir", "ir.json"), irBytes); err != nil {
		return ioErr(err)
	}
	gbytes, err := canon.MarshalFile(ir.EmptyGraph(runID))
	if err != nil {
		return ioErr(err)
	}
	if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "graph", "graph.json"), gbytes); err != nil {
		return ioErr(err)
	}
	if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "graph", "graph.mmd"), graph.EmptyMMD()); err != nil {
		return ioErr(err)
	}
	if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "graph", "graph.dot"), graph.EmptyDOT()); err != nil {
		return ioErr(err)
	}
	if hasEvaluation(command) {
		ev, err := canon.MarshalFile(ir.EmptyEvaluation(hash, runID))
		if err != nil {
			return ioErr(err)
		}
		if err := artifacts.WriteAtomic(filepath.Join(bb, "artifacts", "eval", "evaluation.json"), ev); err != nil {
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
	case "check", "prep", "report", "ignore", "lsp":
		return true
	default:
		return false
	}
}
