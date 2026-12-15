// Package ignore matches the ignore list (§14).
package ignore

import (
	"fmt"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/selector"
)

// Match suppresses or downgrades results matched by entries (§14.2, §5.4
// step 4) and computes per-entry matched counts and statuses (§14.4).
// forbidden lists rule ids that must not be ignored (§14.3). In a
// partial run (§14.4) stale is not computed: entries that matched
// nothing and are not unreachable are omitted from the status list.
func Match(entries []config.IgnoreEntry, results []ir.Result, doc *ir.IR, forbidden []string, partial bool) (kept, suppressed []ir.Result, status []ir.IgnoreStatus, err error) {
	forbiddenSet := map[string]bool{"backbone/kernel-fault": true}
	for _, id := range forbidden {
		forbiddenSet[id] = true
	}
	for _, e := range entries {
		if err := validateEntry(e); err != nil {
			return nil, nil, nil, err
		}
		for _, rid := range e.Rules {
			if forbiddenSet[rid] {
				return nil, nil, nil, &diagnostics.ToolError{
					ID:      "backbone/ignore/forbidden",
					Message: fmt.Sprintf("ignore entry %q names forbidden rule %q", e.ID, rid),
				}
			}
		}
	}
	matcher := selector.NewMatcher(doc)
	// Precompile edgeTo selectors and file masks. (Unknown node
	// types were already rejected at lowering against the
	// configured nodeTypes, §13.4; here only syntax/context apply,
	// so a declared type with no nodes in this repo still matches
	// nothing instead of erroring.)
	var preps []preparedEntry
	for _, e := range entries {
		p := preparedEntry{entry: e}
		if e.EdgeTo != "" {
			sel, serr := selector.Compile(e.EdgeTo, selector.CtxGeneratorOrIgnore, selector.Options{})
			if serr != nil {
				return nil, nil, nil, serr
			}
			s := sel
			p.edgeTo = &s
		}
		if e.File != "" {
			mk, merr := mask.Compile(e.File)
			if merr != nil {
				return nil, nil, nil, invalidEntry(e, "invalid file mask: %v", merr)
			}
			m := mk
			p.fileMask = &m
		}
		preps = append(preps, p)
	}
	kept = []ir.Result{}
	suppressed = []ir.Result{}
	for _, r := range results {
		var matchedBy []int
		for i := range preps {
			if entryMatches(&preps[i], r, matcher) {
				matchedBy = append(matchedBy, i)
				preps[i].matched++
			}
		}
		if len(matchedBy) == 0 {
			kept = append(kept, r)
			continue
		}
		ids := make([]string, len(matchedBy))
		for i, pi := range matchedBy {
			ids[i] = preps[pi].entry.ID
		}
		sort.Strings(ids)
		// Any matched entry without downgradeTo suppresses outright.
		suppress := false
		lowest := ""
		for _, pi := range matchedBy {
			d := preps[pi].entry.DowngradeTo
			if d == "" {
				suppress = true
				break
			}
			if lowest == "" || sevRank(d) < sevRank(lowest) {
				lowest = d
			}
		}
		r.IgnoreIDs = ids
		if suppress {
			suppressed = append(suppressed, r)
			continue
		}
		if lowest != "" && sevRank(lowest) < sevRank(r.Severity) {
			r.OriginalSeverity = r.Severity
			r.Severity = lowest
		}
		kept = append(kept, r)
	}
	// Per-entry facts (§14.4).
	filesByPath := map[string]*ir.FileEntry{}
	for i := range doc.Files {
		filesByPath[doc.Files[i].Path] = &doc.Files[i]
	}
	for i := range preps {
		p := &preps[i]
		st := "stale"
		if p.matched >= 1 {
			st = "used"
		} else if isUnreachable(p.entry, doc, filesByPath) {
			st = "unreachable"
		} else if partial {
			continue // §14.4: partial runs do not compute stale
		}
		status = append(status, ir.IgnoreStatus{ID: p.entry.ID, Matched: p.matched, Status: st})
	}
	sort.Slice(status, func(i, j int) bool { return status[i].ID < status[j].ID })
	return kept, suppressed, status, nil
}

func sevRank(s string) int {
	switch s {
	case "info":
		return 1
	case "warning":
		return 2
	case "error":
		return 3
	}
	return 0
}

// invalidEntry builds the §14.1 tool error for one entry.
func invalidEntry(e config.IgnoreEntry, format string, args ...any) error {
	return &diagnostics.ToolError{
		ID:      "backbone/config/ignore-invalid",
		Message: fmt.Sprintf("ignore entry %q: %s", e.ID, fmt.Sprintf(format, args...)),
	}
}

func validateEntry(e config.IgnoreEntry) error {
	subjects := 0
	if e.Declaration != nil {
		subjects++
	}
	if e.File != "" {
		subjects++
	}
	if e.Target != nil {
		subjects++
	}
	if subjects != 1 {
		return invalidEntry(e, "must have exactly one subject")
	}
	if e.Declaration != nil {
		if e.Declaration.File == "" || e.Declaration.Name == "" {
			return invalidEntry(e, "declaration subject needs a file and a name")
		}
	}
	if e.Target != nil {
		if e.Target.Kind == "" {
			return invalidEntry(e, "target subject needs a kind")
		}
		// §14.1: key is omitted only for kind repo.
		if e.Target.Kind != "repo" && e.Target.Key == "" {
			return invalidEntry(e, "target kind %q needs a key", e.Target.Kind)
		}
	}
	if len(e.Rules) == 0 {
		return invalidEntry(e, "must list at least one rule")
	}
	if e.Reason == "" {
		return invalidEntry(e, "must have a reason")
	}
	switch e.DowngradeTo {
	case "", "warning", "info":
	default:
		return invalidEntry(e, "downgradeTo must be warning or info, got %q", e.DowngradeTo)
	}
	return nil
}

func entryMatches(p *preparedEntry, r ir.Result, matcher *selector.Matcher) bool {
	e := p.entry
	ruleOK := false
	for _, rid := range e.Rules {
		if rid == r.RuleID {
			ruleOK = true
			break
		}
	}
	if !ruleOK {
		return false
	}
	// Subject.
	switch {
	case e.Declaration != nil:
		if r.File != e.Declaration.File || r.Declaration != e.Declaration.Name {
			// Node results carry no declaration field; their
			// backbone-id is the declaration id for top-level nodes (§8.5).
			if r.BackboneID != ir.DeclID(e.Declaration.File, e.Declaration.Name) {
				return false
			}
		}
	case e.File != "":
		if r.File == "" || p.fileMask == nil {
			return false
		}
		if !p.fileMask.Match(r.File) && !p.fileMask.PrefixMatch(r.File) {
			return false
		}
	case e.Target != nil:
		// Edge and node targets (§21 add-ignore subjects) match the
		// result's edge ref / backbone-id; other targets match
		// result.target verbatim.
		switch {
		case e.Target.Kind == "edge" && r.Edge != nil:
			plain := ir.EdgeKey(r.Edge.From, r.Edge.To, r.Edge.Kind, false)
			esc := ir.EdgeKey(r.Edge.From, r.Edge.To, r.Edge.Kind, true)
			if e.Target.Key != plain && e.Target.Key != esc {
				return false
			}
		case e.Target.Kind == "node" && r.BackboneID != "":
			if e.Target.Key != r.BackboneID {
				return false
			}
		default:
			if r.Target == nil {
				return false
			}
			if r.Target.Kind != e.Target.Kind || r.Target.Key != e.Target.Key {
				return false
			}
		}
	}
	// edgeTo.
	if p.edgeTo != nil {
		if r.Edge == nil {
			return false
		}
		if !matcher.MatchNode(*p.edgeTo, r.Edge.To, r.BackboneID) {
			return false
		}
	}
	return true
}

// preparedEntry mirrors the prep struct built in Match.
type preparedEntry struct {
	entry    config.IgnoreEntry
	edgeTo   *selector.Selector
	fileMask *mask.Mask
	matched  int
}

func isUnreachable(e config.IgnoreEntry, doc *ir.IR, files map[string]*ir.FileEntry) bool {
	harvestFailed := func(path string) bool {
		f, ok := files[path]
		if !ok {
			return true
		}
		for _, er := range f.Errors {
			if er.Class == "kernel" || er.ID == "backbone/harvest/unreadable" || er.Syntax {
				return true
			}
		}
		return false
	}
	switch {
	case e.Declaration != nil:
		f, ok := files[e.Declaration.File]
		if !ok {
			return true
		}
		if harvestFailed(e.Declaration.File) {
			return true
		}
		for _, d := range f.Declarations {
			if d.Name == e.Declaration.Name {
				return false
			}
		}
		return true
	case e.File != "":
		if strings.Contains(e.File, "*") {
			return false
		}
		if _, ok := files[e.File]; !ok {
			return true
		}
		return harvestFailed(e.File)
	}
	return false
}
