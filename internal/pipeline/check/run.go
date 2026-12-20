package check

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/confighash"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/hkskip"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/lock"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/restrictedsev"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/root"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/toolerror"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/exitcode"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/emit"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/housekeep"
	"github.com/huseyinonalcom/hoc-backbone/internal/stage/load"
)

// Request is one internal runner invocation after flag parsing.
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
	// Observe receives harvest timings (benchmarks).
	Observe func(kind string, n int, d time.Duration)
}

// Run executes one runner mode and returns its exit code. Empty
// configurations finish here; others run the full pipeline.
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
	// An invalid --file mask is a usage error, not a silently
	// unfiltered run (the runner validates too; this guards direct
	// check.Run callers).
	if req.File != "" {
		if _, merr := mask.Compile(req.File); merr != nil {
			return fail(req, stderr, &diagnostics.ToolError{
				ID: "backbone/tool/usage", Message: fmt.Sprintf("--file mask %q is invalid: %v", req.File, merr),
			}, root, "", "")
		}
	}
	release, err := lock.Acquire(root, stderr)
	if err != nil {
		return fail(req, stderr, &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot lock .backbone/lock: " + err.Error()}, "", "", "")
	}
	defer release()

	skip := hkskip.Skip(req.NoHousekeeping, req.Env)
	if !skip {
		if terr := housekeep.Housekeep(root, housekeep.Bootstrap); terr != nil {
			return fail(req, stderr, terr, root, "", "")
		}
	}

	// S1.
	loaded, terr := load.Load(root, nil)
	if terr != nil {
		if !skip {
			if merr := housekeep.Housekeep(root, housekeep.DropConfigLine); merr != nil {
				return fail(req, stderr, merr, root, "", "")
			}
		}
		return fail(req, stderr, terr, root, "", "")
	}
	if !skip && !loaded.Empty {
		// A configuration that is no longer empty loses the
		// generated-config line from the managed block.
		if merr := housekeep.Housekeep(root, housekeep.DropConfigLine); merr != nil {
			return fail(req, stderr, merr, root, "", "")
		}
	}
	if loaded.Empty {
		// --severity must not name a restricted id. The
		// empty path rejects here (hash of the empty lowered config,
		// as emitEmpty records); non-empty runs reject in the
		// pipeline with the lowered config hash attached.
		for _, spec := range req.Severity {
			id, _, found := strings.Cut(spec, "=")
			if found && restrictedsev.Restricted(id) {
				return fail(req, stderr, &diagnostics.ToolError{
					ID: "backbone/tool/usage", Message: fmt.Sprintf("--severity must not name restricted id %q", id),
				}, root, confighash.Hash([]byte("{}")), "")
			}
		}
		// S2–S10 do not run. S11 writes the empty artifacts.
		if terr := emit.Emit(emit.Input{Root: root, Command: req.Command, Loaded: loaded, Stdout: stdout}); terr != nil {
			return fail(req, stderr, terr, root, "", "")
		}
		return decide(false, req.FailOn, nil)
	}

	// S2–S11 for a non-empty configuration. lsp is dispatched
	// before the lock (it acquires per run).
	switch req.Command {
	case "check", "report", "ir", "ignore":
		return runNonEmpty(req, root, loaded, stdout, stderr)
	default:
		// The LSP server never reaches here (it is a separate
		// binary); anything else is not an execution mode.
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

// fail handles a tool error: stderr line, artifact cleanup,
// the tool-error evaluation (configHash only when lowering succeeded,
// i.e. configHash != ""), and a crash report for backbone/tool/crash.
// runID is the pipeline run id when one exists; a fresh one is minted
// otherwise.
func fail(req Request, stderr io.Writer, terr *diagnostics.ToolError, root, configHash, runID string) int {
	fmt.Fprintln(stderr, toolerror.Format(terr))
	_ = emit.Emit(emit.Input{Root: root, Command: req.Command, ToolError: terr, ConfigHash: configHash, RunID: runID})
	return exitcode.ToolError
}
