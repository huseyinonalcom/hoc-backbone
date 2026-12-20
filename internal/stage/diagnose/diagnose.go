package diagnose

import (
	"fmt"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/version"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/warning"
)

// Input carries the warnings and settings diagnostics are built from.
type Input struct {
	CliSeverity map[string]string // --severity
	// AssembleWarnings and LoweringWarnings become diagnostic results.
	AssembleWarnings []warning.Warning
	LoweringWarnings []config.Warning
	ScanTies         []scanset.TieWarning
	// RunID names the crash report in the kernel-fault detail.
	RunID string
}

// Diagnose builds broken-code, kernel-fault, and configuration
// warning results from the IR and caller-supplied warnings.
func Diagnose(doc *ir.IR, cfg *config.Config, opts Input) []ir.Result {
	var out []ir.Result
	brokenSev := classSeverity(cfg, true)
	kernelSev := classSeverity(cfg, false)
	push := func(r ir.Result) { out = append(out, r) }
	// Kernel faults aggregate into exactly one
	// backbone/kernel-fault result with no subjects; the fault
	// entries themselves stay on the IR files.
	faultCount := 0
	// dependency-missing results are given only to the
	// first entry per (language, specifier) in (path, range.start)
	// order; doc.Files is path-sorted and entries are in
	// range order, so first-seen here is first overall.
	depSeen := map[string]bool{}
	brokenResult := func(id, lang, file string, rng *ir.Range, detail string) (ir.Result, bool) {
		if id == "backbone/harvest/dependency-missing" {
			key := lang + "|" + depSpecifier(detail)
			if depSeen[key] {
				return ir.Result{}, false
			}
			depSeen[key] = true
		}
		return ir.Result{
			RuleID: id, Code: id, Class: "brokenCode", Severity: brokenSev,
			Message: brokenMessage(id), Detail: detail, File: file, Range: rng,
		}, true
	}
	for _, f := range doc.Files {
		for _, er := range f.Errors {
			if er.Class == "kernel" {
				faultCount++
				continue
			}
			if brokenSev == "off" {
				continue
			}
			if r, ok := brokenResult(er.ID, f.Language, f.Path, er.Range, er.Detail); ok {
				push(r)
			}
		}
	}
	for _, er := range doc.Errors {
		if er.Class == "kernel" {
			faultCount++
			continue
		}
		if brokenSev == "off" {
			continue
		}
		if r, ok := brokenResult(er.ID, "", er.File, er.Range, er.Detail); ok {
			push(r)
		}
	}
	if faultCount > 0 {
		push(ir.Result{
			RuleID: "backbone/kernel-fault", Code: "backbone/kernel-fault",
			Class: "kernelFault", Severity: kernelSev,
			Message: "Backbone kernel fault: this is a bug in Backbone, not in your code. See the crash report.",
			Detail:  fmt.Sprintf("%d kernel fault(s); kernel backbone %s; crash report .backbone/artifacts/crash/%s.json", faultCount, version.Version, opts.RunID),
		})
	}
	// Check-runner --severity applies to diagnostic warning ids
	// (broken-code and kernel-fault ids are restricted there).
	cliSev := func(id, def string) (string, bool) {
		if s, ok := opts.CliSeverity[id]; ok {
			if s == "off" {
				return "", false
			}
			switch s {
			case "error", "warning", "info":
				return s, true
			}
		}
		return def, true
	}
	for _, w := range opts.AssembleWarnings {
		kind := w.Kind
		if kind == "" {
			kind = "config"
		}
		sev, keep := cliSev(w.ID, "warning")
		if !keep {
			continue
		}
		push(ir.Result{
			RuleID: w.ID, Code: w.ID, Class: "diagnostic", Severity: sev,
			Message: w.Message, Target: &ir.Target{Kind: kind, Key: w.Key},
		})
	}
	for _, w := range opts.LoweringWarnings {
		sev, keep := cliSev(w.ID, "warning")
		if !keep {
			continue
		}
		push(ir.Result{
			RuleID: w.ID, Code: w.ID, Class: "diagnostic", Severity: sev,
			Message: w.Message, Target: &ir.Target{Kind: "config", Key: w.Key},
		})
	}
	if sev, keep := cliSev("backbone/config/directories-tie", "warning"); keep {
		for _, t := range opts.ScanTies {
			key := t.A + "|" + t.B
			push(ir.Result{
				RuleID: "backbone/config/directories-tie", Code: "backbone/config/directories-tie",
				Class: "diagnostic", Severity: sev,
				Message: fmt.Sprintf("directory entries %q and %q tie for %s; the later entry governs", t.A, t.B, t.File),
				File:    t.File, Target: &ir.Target{Kind: "config", Key: key},
			})
		}
	}
	return out
}

// brokenMessage is the human message for a broken-code id;
// the toolchain's own text rides in Result.Detail.
func brokenMessage(id string) string {
	switch {
	case strings.HasPrefix(id, "backbone/ts/ts"):
		return "TypeScript reports " + strings.ToUpper("ts"+strings.TrimPrefix(id, "backbone/ts/ts")) + " here."
	case id == "backbone/go/syntax":
		return "Go reports a syntax error here."
	case id == "backbone/go/load":
		return "Go reports a package load error here."
	case strings.HasPrefix(id, "backbone/dart/"):
		return "Dart reports an analyzer error here."
	case id == "backbone/harvest/unreadable":
		return "The file cannot be read as UTF-8 text."
	case id == "backbone/harvest/dependency-missing":
		return "A dependency cannot be found."
	default:
		return "Broken code reported here."
	}
}

// depSpecifier extracts the module specifier from a
// dependency-missing detail (Go adapters emit the bare specifier;
// the TS adapter wraps it as Cannot resolve '<specifier>').
func depSpecifier(detail string) string {
	const pre = "Cannot resolve '"
	if strings.HasPrefix(detail, pre) && strings.HasSuffix(detail, "'") && len(detail) > len(pre) {
		return detail[len(pre) : len(detail)-1]
	}
	return detail
}

func classSeverity(cfg *config.Config, broken bool) string {
	// Class defaults: brokenCode defaults to
	// warning and may be off; kernelFault defaults to error.
	if broken {
		if cfg != nil && cfg.Failures != nil {
			switch cfg.Failures.BrokenCode {
			case "warning", "error", "info", "off":
				return cfg.Failures.BrokenCode
			}
		}
		return "warning"
	}
	if cfg != nil && cfg.Failures != nil {
		switch cfg.Failures.KernelFault {
		case "error", "warning":
			return cfg.Failures.KernelFault
		}
	}
	return "error"
}
