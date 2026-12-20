package check

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canonfile"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/evalbuild"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/maskprefix"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/resultsort"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/exitcode"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/emit"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/execute"
)

// runNonEmpty executes the pipeline for a lowered, non-empty
// configuration, emits artifacts, and prints per the command.
func runNonEmpty(req Request, root string, loaded config.LoadResult, stdout io.Writer, stderr io.Writer) int {
	// The ignore listing is a full run: --file/--node do not
	// make it partial, so every entry carries a computed status.
	out, perr := execute.Execute(execute.Input{
		Root: root, Loaded: loaded, Severity: req.Severity, NoCache: req.NoCache,
		Partial: req.Command != "ignore" && (req.File != "" || req.Node != ""), Observe: req.Observe,
	})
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

	// Partial filters: --file / --node filter results, summary and
	// exit code; ignoreStatus then lists only used or unreachable entries.
	// The ignore listing stays full.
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
	resultsort.Sort(kept)
	resultsort.Sort(suppressed)
	sort.Slice(status, func(i, j int) bool { return status[i].ID < status[j].ID })
	evaluation := evalbuild.Build(out, kept, suppressed, status)

	// S11: emit artifacts.
	if terr := emit.Emit(emit.Input{Root: root, Command: req.Command, Loaded: loaded, Output: out, Evaluation: evaluation, Stdout: stdout}); terr != nil {
		return fail(req, stderr, terr, root, out.ConfigHash, out.RunID)
	}

	switch req.Command {
	case "ir":
		return irExitCode(req, diagResults)
	case "ignore":
		if terr := printIgnoreList(stdout, cfg.Ignore, status, req); terr != nil {
			return fail(req, stderr, ioErr(terr), root, out.ConfigHash, out.RunID)
		}
		return decide(false, req.FailOn, toExitResults(kept))
	default: // check, report
		if req.Format == "json" {
			b, err := canonfile.Marshal(evaluation)
			if err != nil {
				return fail(req, stderr, ioErr(err), root, out.ConfigHash, out.RunID)
			}
			_, _ = stdout.Write(b)
		} else {
			printTextResults(stdout, kept, suppressed, req.ShowSuppressed, doc)
		}
		return decide(false, req.FailOn, toExitResults(kept))
	}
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
		if r.Class == "kernelFault" && meets(r.Severity, failOn) {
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
		if fileMask != nil && !maskprefix.Match(*fileMask, file) {
			continue
		}
		if req.Node != "" {
			if r.BackboneID == "" || !globMatch(req.Node, r.BackboneID) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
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

// printIgnoreList prints the listing: every entry with status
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
		b, err := canonfile.Marshal(rows)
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

func ioErr(err error) *diagnostics.ToolError {
	return &diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}
}

func asToolErr(err error) *diagnostics.ToolError {
	var te *diagnostics.ToolError
	if errors.As(err, &te) {
		return te
	}
	return ioErr(err)
}
