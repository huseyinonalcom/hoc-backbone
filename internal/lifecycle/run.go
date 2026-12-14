// Package lifecycle runs S0, S1, and the empty-configuration S11 (§2.3, §16).
// Harvest, derive, hooks, codegen, rules, and suppression are stubs.
package lifecycle

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hoc/backbone/internal/artifacts"
	"github.com/hoc/backbone/internal/canon"
	"github.com/hoc/backbone/internal/config"
	"github.com/hoc/backbone/internal/diagnostics"
	"github.com/hoc/backbone/internal/exitcode"
	"github.com/hoc/backbone/internal/graph"
	"github.com/hoc/backbone/internal/housekeeping"
	"github.com/hoc/backbone/internal/ir"
	"github.com/hoc/backbone/internal/root"
	"github.com/hoc/backbone/internal/stub"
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
		return fail(req, stderr, &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}, "")
	}
	lock, err := housekeeping.Acquire(root, stderr)
	if err != nil {
		return fail(req, stderr, &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot lock .backbone/lock: " + err.Error()}, "")
	}
	defer lock.Release()

	skip := housekeeping.Skip(req.NoHousekeeping, req.Env)
	if !skip {
		if terr := s0(root); terr != nil {
			return fail(req, stderr, terr, root)
		}
	}

	// S1 (§4, §5).
	loaded, terr := config.Load(root)
	if terr != nil {
		if !skip {
			if merr := dropConfigLine(root); merr != nil {
				return fail(req, stderr, merr, root)
			}
		}
		return fail(req, stderr, terr, root)
	}
	if loaded.Empty {
		// S2–S10 do not run (§2.3). S11 writes the empty artifacts.
		if terr := emitEmpty(root, req.Command, loaded, stdout); terr != nil {
			return fail(req, stderr, terr, root)
		}
		return exitcode.Decide(false, req.FailOn, nil)
	}

	// TODO(§16.1): S2 harvest (§6), S3 derive (§12), S4 hooks (§19),
	// S5–S7 codegen (§20), S8 graph (§18), S9 rules (§13), S10 ignore (§14).
	// TODO(§23): honour req.NoCache once the harvest cache exists.
	_ = stub.TODO("§16.1", "non-empty lifecycle")
	return fail(req, stderr, &diagnostics.ToolError{
		ID:      "backbone/config/parser-missing",
		Message: "non-empty configuration cannot be lowered in this starter",
		File:    config.FileName,
	}, root)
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

func fail(req Request, stderr io.Writer, terr *diagnostics.ToolError, root string) int {
	fmt.Fprintln(stderr, terr.Format())
	if root != "" {
		_ = artifacts.CleanToolError(root)
		if hasEvaluation(req.Command) {
			runID, err := artifacts.NewRunID()
			if err == nil {
				body := ir.ToolErrorBody{ID: terr.ID, Message: terr.Message, File: terr.File, Detail: terr.Detail}
				ev := ir.ToolEvaluation(runID, body, "")
				if b, err := canon.MarshalFile(ev); err == nil {
					_ = artifacts.WriteAtomic(filepath.Join(root, ".backbone", "artifacts", "eval", "evaluation.json"), b)
				}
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
	if loaded.Exists {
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
	case "check", "prep", "report", "fix", "ignore", "lsp":
		return true
	default:
		return false
	}
}
