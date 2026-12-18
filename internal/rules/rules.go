// Package rules evaluates config rules and directory entries (§13) and applies
// preset qualification and overrides (§5.3, §5.5).
package rules

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/scan"
	"github.com/huseyinonalcom/hoc-backbone/internal/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/version"
)

// Qualify prefixes ids declared in a preset (§5.3): dag-cycle in recommended
// becomes recommended/dag-cycle. Root ids stay unqualified. Node type names
// are not namespaced.
func Qualify(presetName, id string) string {
	if presetName == "" || strings.Contains(id, "/") {
		return id
	}
	return presetName + "/" + id
}

// Options carries evaluation inputs beyond the IR and config.
type Options struct {
	Scan          *scan.Result
	CliSeverity   map[string]string          // --severity (§5.4 step 3)
	IgnoreFacts   map[string]ir.IgnoreStatus // for on:"ignoreEntry" rules (§14.4)
	// AssembleWarnings and LoweringWarnings become diagnostic results.
	AssembleWarnings []DiagWarning
	LoweringWarnings []config.Warning
	ScanTies         []scan.TieWarning
	// RunID names the crash report in the kernel-fault detail (§15.4).
	RunID string
}

// DiagWarning is a §15.6 warning from assembly.
type DiagWarning struct {
	ID      string
	Key     string
	Kind    string // target kind override ("adapter"); "" = "config"
	Message string
}

type evaluator struct {
	doc     *ir.IR
	cfg     *config.Config
	opts    Options
	matcher *selector.Matcher
	nodes   map[string]*ir.Node
	files   map[string]*ir.FileEntry
	// subjects is the current rule's node subjects (§13.5.3 rule.subjects);
	// set only while evaluating a node-subject rule.
	subjects      []*ir.Node
	subjectsViews []any
	known         map[string]bool
	groups        bool
	// View caches: predicate contexts are built per edge, so node,
	// file, caller, and declaration views are computed once.
	nodeViews   map[string]map[string]any
	fileViews   map[string]map[string]any
	callerViews map[string][]any
	declViews   map[string]any // declaration backbone-id -> view; nil = unbuilt
}

func newEvaluator(doc *ir.IR, cfg *config.Config, opts Options) *evaluator {
	e := &evaluator{doc: doc, cfg: cfg, opts: opts, matcher: selector.NewMatcher(doc),
		nodes: map[string]*ir.Node{}, files: map[string]*ir.FileEntry{}, known: map[string]bool{},
		nodeViews: map[string]map[string]any{}, fileViews: map[string]map[string]any{},
		callerViews: map[string][]any{}}
	for i := range doc.Nodes {
		e.nodes[doc.Nodes[i].BackboneID] = &doc.Nodes[i]
	}
	for i := range doc.Files {
		e.files[doc.Files[i].Path] = &doc.Files[i]
	}
	if cfg != nil {
		for t := range cfg.NodeTypes {
			e.known[t] = true
		}
		e.groups = false
	}
	return e
}

func (e *evaluator) selOpts() selector.Options {
	return selector.Options{KnownTypes: e.known, HasGroups: e.groups}
}

// severityFor applies §5.4 steps 1–3 (the ignore list, step 4, runs
// later in suppression). Returns ("", off) when off.
func (e *evaluator) severityFor(id, base string) (string, bool) {
	sev := base
	if v, ok := e.opts.CliSeverity[id]; ok {
		if v == "off" {
			return "", true
		}
		sev = v
	}
	if sev == "" {
		sev = "error"
	}
	return sev, false
}

func ruleErr(id, format string, args ...any) error {
	return &diagnostics.ToolError{
		ID:      "backbone/config/rule-invalid",
		Message: fmt.Sprintf("rule %q: %s", id, fmt.Sprintf(format, args...)),
	}
}

// Evaluate produces raw results for rules and directory entries (§13).
// Overridden-off rules are not evaluated (§16.1 S9). Results are unsorted;
// the caller sorts them (§17).
func Evaluate(doc *ir.IR, cfg *config.Config, opts Options) ([]ir.Result, error) {
	e := newEvaluator(doc, cfg, opts)
	var out []ir.Result
	// Top-level rules.
	for i := range cfg.Rules {
		r := &cfg.Rules[i]
		res, err := e.evalTopRule(r)
		if err != nil {
			return nil, err
		}
		out = append(out, res...)
	}
	// Directory entries (§13.7, §13.8).
	res, err := e.evalDirectories()
	if err != nil {
		return nil, err
	}
	out = append(out, res...)
	return out, nil
}

func (e *evaluator) compileSubject(r *config.Rule, ctx selector.Context) ([]selector.Selector, error) {
	if r.Subject == nil {
		return nil, nil
	}
	raws := r.Subject.Many
	if r.Subject.One != "" || raws == nil {
		raws = []string{r.Subject.One}
	}
	var sels []selector.Selector
	for _, raw := range raws {
		sel, err := selector.Compile(raw, ctx, e.selOpts())
		if err != nil {
			return nil, err
		}
		sels = append(sels, sel)
	}
	return sels, nil
}

func matchesAnySubject(sels []selector.Selector, hit func(selector.Selector) bool) bool {
	if len(sels) == 0 {
		return true
	}
	for _, s := range sels {
		if hit(s) {
			return true
		}
	}
	return false
}

// nodeSubjects returns nodes matching a node rule's subject.
func (e *evaluator) nodeSubjects(r *config.Rule, typeName string, sels []selector.Selector) []*ir.Node {
	var out []*ir.Node
	for i := range e.doc.Nodes {
		n := &e.doc.Nodes[i]
		if typeName != "" && n.Type != typeName {
			continue
		}
		if !matchesAnySubject(sels, func(s selector.Selector) bool {
			return e.matcher.MatchNode(s, n.BackboneID, n.BackboneID)
		}) {
			continue
		}
		out = append(out, n)
	}
	return out
}

func (e *evaluator) evalNodeRule(r *config.Rule, typeName string) ([]ir.Result, error) {
	if r.On != "" {
		return nil, ruleErr(r.ID, "node-type rules must not set on")
	}
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	sels, err := e.compileSubject(r, selector.CtxNodeSubject)
	if err != nil {
		return nil, err
	}
	subjects := e.nodeSubjects(r, typeName, sels)
	return e.evalNodeCondition(r, subjects)
}

func (e *evaluator) evalTopRule(r *config.Rule) ([]ir.Result, error) {
	// §16.1 S6: rules disabled at severity step 3 are not evaluated
	// at all — no selector/predicate validation runs for them.
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	on := r.On
	if on == "" {
		on = "node"
	}
	switch on {
	case "node":
		if _, off := e.severityFor(r.ID, r.Result.Severity); off {
			return nil, nil
		}
		sels, err := e.compileSubject(r, selector.CtxNodeSubject)
		if err != nil {
			return nil, err
		}
		return e.evalNodeCondition(r, e.nodeSubjects(r, "", sels))
	case "edge":
		return e.evalEdgeRule(r)
	case "file":
		return e.evalFileRule(r)
	case "declaration":
		return e.evalDeclRule(r)
	case "import":
		return e.evalImportRule(r)
	case "package":
		return e.evalPackageRule(r)
	case "repo":
		return e.evalRepoRule(r)
	case "ignoreEntry":
		return e.evalIgnoreEntryRule(r)
	default:
		return nil, ruleErr(r.ID, "unknown on %q", r.On)
	}
}

type callForm int

const (
	formNone callForm = iota
	formCanCall
	formCanNotCall
	formCanBeCalledBy
	formCanNotBeCalledBy
)

func conditionForm(c config.Condition) (callForm, int) {
	n := 0
	f := formNone
	if c.CanCall != nil {
		f, n = formCanCall, n+1
	}
	if c.CanNotCall != nil {
		f, n = formCanNotCall, n+1
	}
	if c.CanBeCalledBy != nil {
		f, n = formCanBeCalledBy, n+1
	}
	if c.CanNotBeCalledBy != nil {
		f, n = formCanNotBeCalledBy, n+1
	}
	return f, n
}

// §13.5 root availability: node-rule subject context (no call form)
// has caller aggregates but no callee/edge/target.
var nodeWhereRoots = map[string]bool{
	"node": true, "caller": true, "declaration": true, "file": true, "repo": true, "rule": true,
}
var edgeCtxRoots = map[string]bool{
	"node": true, "caller": true, "callee": true, "edge": true, "target": true,
	"declaration": true, "file": true, "repo": true, "rule": true,
}

func (e *evaluator) evalNodeCondition(r *config.Rule, subjects []*ir.Node) ([]ir.Result, error) {
	// §13.5 rule.subjects node order: (file, range.start, backbone-id).
	sorted := append([]*ir.Node(nil), subjects...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Range.Start != b.Range.Start {
			return rangeStartLess(a.Range.Start, b.Range.Start)
		}
		return a.BackboneID < b.BackboneID
	})
	e.subjects = sorted
	e.subjectsViews = make([]any, len(sorted))
	for i, s := range sorted {
		e.subjectsViews[i] = e.nodeView(s)
	}
	defer func() { e.subjects = nil; e.subjectsViews = nil }()
	cond := r.Condition
	switch cond.Source {
	case "", "any", "declared", "observed":
	default:
		return nil, ruleErr(r.ID, "unknown condition.source %q", cond.Source)
	}
	form, count := conditionForm(cond)
	if count > 1 {
		return nil, ruleErr(r.ID, "condition has more than one call form")
	}
	if form == formNone && cond.Where == nil {
		return nil, ruleErr(r.ID, "condition has neither a call form nor where")
	}
	if cond.Where != nil {
		roots := nodeWhereRoots
		if form != formNone {
			roots = edgeCtxRoots
		}
		if err := validatePredicate(cond.Where, roots, e.known); err != nil {
			return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
		}
	}
	// Compile call-form selectors.
	var callSels []selector.Selector
	if form != formNone {
		var raws []string
		switch form {
		case formCanCall:
			raws = cond.CanCall
		case formCanNotCall:
			raws = cond.CanNotCall
		case formCanBeCalledBy:
			raws = cond.CanBeCalledBy
		case formCanNotBeCalledBy:
			raws = cond.CanNotBeCalledBy
		}
		for _, raw := range raws {
			sel, err := selector.Compile(raw, selector.CtxCallForm, e.selOpts())
			if err != nil {
				return nil, err
			}
			callSels = append(callSels, sel)
		}
	}
	valueRoots := edgeCtxRoots
	if form == formNone {
		valueRoots = nodeWhereRoots
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "type": true, "file": true, "rule": true,
		"value": true,
		"from":  form != formNone, "to": form != formNone, "kind": form != formNone,
	}, valueRoots); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	// Vacuous warning (§13.3) — after placeholder validation, so an
	// invalid message still errors instead of being masked.
	if (form == formCanNotCall || form == formCanNotBeCalledBy) && len(callSels) == 0 {
		return []ir.Result{e.vacuousResult(r)}, nil
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	kinds := cond.Edges
	if len(kinds) == 0 {
		kinds = []string{"call"}
	}
	for _, n := range sorted {
		if form == formNone {
			ctx := e.nodeCtxRule(n, r.ID)
			if evalPredicate(cond.Where, ctx) {
				out = append(out, e.nodeResult(r, sev, n, ctx, nil, nil))
			}
			continue
		}
		incoming := form == formCanBeCalledBy || form == formCanNotBeCalledBy
		for i := range e.doc.Edges {
			edge := &e.doc.Edges[i]
			if incoming {
				if edge.To != n.BackboneID {
					continue
				}
			} else if edge.From != n.BackboneID {
				continue
			}
			if !edgeInScope(edge, kinds, cond.Source) {
				continue
			}
			ctx := e.edgeCtxRule(n, edge, incoming, r.ID)
			if cond.Where != nil && !evalPredicate(cond.Where, ctx) {
				continue
			}
			other := edge.To
			if incoming {
				other = edge.From
			}
			matched := false
			for _, sel := range callSels {
				if e.matcher.MatchEdgeTarget(sel, other, n.BackboneID) {
					matched = true
					break
				}
			}
			violation := false
			switch form {
			case formCanCall, formCanBeCalledBy:
				violation = !matched
			default:
				violation = matched
			}
			if violation {
				out = append(out, e.nodeResult(r, sev, n, ctx, edge, &incoming))
			}
		}
	}
	return out, nil
}

func edgeInScope(edge *ir.Edge, kinds []string, source string) bool {
	if edge.Derived.Unresolved {
		return false
	}
	kindOK := false
	for _, k := range kinds {
		if edge.Kind == k {
			kindOK = true
			break
		}
	}
	if !kindOK {
		return false
	}
	switch source {
	case "", "any":
		return true
	case "declared":
		return containsStr(edge.Sources, "declared")
	case "observed":
		return containsStr(edge.Sources, "observed")
	}
	return false
}

func rangeStartLess(a, b ir.Pos) bool {
	if a[0] != b[0] {
		return a[0] < b[0]
	}
	return a[1] < b[1]
}

func (e *evaluator) vacuousResult(r *config.Rule) ir.Result {
	return ir.Result{
		RuleID:   r.ID,
		Code:     "backbone/config/rule-vacuous",
		Class:    "diagnostic",
		Severity: "warning",
		Message:  fmt.Sprintf("rule %q can never fire (empty selector list)", r.ID),
		Target:   &ir.Target{Kind: "config", Key: r.ID},
	}
}

func (e *evaluator) nodeResult(r *config.Rule, sev string, n *ir.Node, ctx *predContext, edge *ir.Edge, incoming *bool) ir.Result {
	return e.nodeResultID(r, sev, n, ctx, edge, "", "")
}

// nodeResultID is nodeResult with {id}/{name} overrides (the edge key
// for on:"edge", where {name} is the edge key and {type} is empty).
func (e *evaluator) nodeResultID(r *config.Rule, sev string, n *ir.Node, ctx *predContext, edge *ir.Edge, idOverride, nameOverride string) ir.Result {
	res := ir.Result{
		RuleID:     r.ID,
		Code:       codeOf(r.Result.Code, r.ID),
		Class:      "rule",
		Severity:   sev,
		Source:     r.Source,
		BackboneID: n.BackboneID,
		File:       n.File,
	}
	rng := n.Range
	res.Range = &rng
	idValue := n.BackboneID
	if idOverride != "" {
		idValue = idOverride
	}
	ph := map[string]string{
		"id": idValue, "name": declNameOfNode(e.doc, n), "type": n.Type, "file": n.File, "rule": r.ID,
	}
	if nameOverride != "" {
		ph["name"] = nameOverride
		delete(ph, "type")
	}
	if edge != nil {
		res.Edge = &ir.EdgeRef{From: edge.From, To: edge.To, Kind: edge.Kind, Sources: edge.Sources}
		ph["from"], ph["to"], ph["kind"] = edge.From, edge.To, edge.Kind
		if len(edge.Locations) > 0 {
			loc := edge.Locations[0]
			res.File = loc.File
			lr := loc.Range
			res.Range = &lr
			if len(loc.Through) > 0 {
				res.Detail = canonicalJSON(loc.Through)
			}
		}
	}
	res.Message = renderPlaceholders(r.Result.Message, ph, ctx)
	return res
}

func declNameOfNode(doc *ir.IR, n *ir.Node) string {
	// Top-level nodes carry their declaration id as backbone-id (§8.5).
	for _, f := range doc.Files {
		for _, d := range f.Declarations {
			if d.ID == n.BackboneID {
				return d.Name
			}
		}
	}
	return n.BackboneID
}

// --- contexts ---

func viewOf(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}

func (e *evaluator) declarationOfNode(n *ir.Node) any {
	if n == nil {
		return nil
	}
	if e.declViews == nil {
		e.declViews = map[string]any{}
		for i := range e.doc.Files {
			f := &e.doc.Files[i]
			for j := range f.Declarations {
				d := &f.Declarations[j]
				if _, dup := e.declViews[d.ID]; !dup {
					e.declViews[d.ID] = viewOf(*d)
				}
			}
		}
	}
	return e.declViews[n.BackboneID]
}

// nodeView returns the cached JSON view of a node.
func (e *evaluator) nodeView(n *ir.Node) map[string]any {
	if n == nil {
		return nil
	}
	if v, ok := e.nodeViews[n.BackboneID]; ok {
		return v
	}
	v := viewOf(*n)
	e.nodeViews[n.BackboneID] = v
	return v
}

// fileView returns the cached JSON view of a file entry.
func (e *evaluator) fileView(f *ir.FileEntry) map[string]any {
	if f == nil {
		return nil
	}
	if v, ok := e.fileViews[f.Path]; ok {
		return v
	}
	v := viewOf(*f)
	e.fileViews[f.Path] = v
	return v
}

func (e *evaluator) nodeCtx(n *ir.Node) *predContext {
	return e.nodeCtxRule(n, "")
}

func (e *evaluator) nodeCtxRule(n *ir.Node, ruleID string) *predContext {
	ctx := newPredContext()
	ctx.set("node", e.nodeView(n))
	// Node-context caller root (§13.5.1): the view list of every caller
	// (derived.callers.ids), resolved by the aggregate list paths.
	// Always set (even empty) so caller.count resolves to 0.
	ctx.set("caller", e.callerViewList(n))
	if e.subjects != nil {
		ruleView := map[string]any{"subjects": e.subjectsViews}
		if ruleID != "" {
			ruleView["id"] = ruleID
		}
		ctx.set("rule", ruleView)
	} else if ruleID != "" {
		ctx.set("rule", map[string]any{"id": ruleID})
	}
	ctx.set("declaration", e.declarationOfNode(n))
	if f, ok := e.files[n.File]; ok {
		ctx.set("file", e.fileView(f))
	}
	ctx.set("repo", e.repoView())
	return ctx
}

// callerViewList returns the cached caller-view list for a node.
func (e *evaluator) callerViewList(n *ir.Node) []any {
	if n == nil {
		return []any{}
	}
	if v, ok := e.callerViews[n.BackboneID]; ok {
		return v
	}
	out := []any{}
	for _, id := range n.Derived.Callers.IDs {
		if cn, ok := e.nodes[id]; ok && cn != nil {
			out = append(out, e.nodeView(cn))
		}
	}
	e.callerViews[n.BackboneID] = out
	return out
}

func (e *evaluator) edgeCtx(subject *ir.Node, edge *ir.Edge, incoming bool) *predContext {
	return e.edgeCtxRule(subject, edge, incoming, "")
}

func (e *evaluator) edgeCtxRule(subject *ir.Node, edge *ir.Edge, incoming bool, ruleID string) *predContext {
	ctx := e.nodeCtxRule(subject, ruleID)
	fromN := e.nodes[edge.From]
	toN := e.nodes[edge.To]
	ctx.set("edge", viewOf(*edge))
	if fromN != nil {
		ctx.set("caller", e.nodeView(fromN))
	}
	if toN != nil {
		ctx.set("callee", e.nodeView(toN))
	}
	other := toN
	if incoming {
		other = fromN
	}
	if other != nil {
		ctx.set("target", e.nodeView(other))
	}
	if fromN != nil {
		if f, ok := e.files[fromN.File]; ok {
			ctx.set("file", e.fileView(f))
		}
	}
	return ctx
}

func (e *evaluator) repoView() any {
	return map[string]any{
		"derived":   e.doc.Derived,
		"tags":      e.doc.Tags,
		"irVersion": e.doc.IRVersion,
		"meta":      e.doc.Meta,
	}
}

// --- non-node subjects ---

// §13.5 roots for on:"edge" predicates: caller, callee, edge, file,
// repo (no node/rule/target/declaration in this context).
var onEdgeRoots = map[string]bool{
	"caller": true, "callee": true, "edge": true, "file": true, "repo": true,
}

func (e *evaluator) evalEdgeRule(r *config.Rule) ([]ir.Result, error) {
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	if err := validatePredicate(r.Condition.Where, onEdgeRoots, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "type": true, "file": true, "rule": true, "value": true,
		"from": true, "to": true, "kind": true,
	}, onEdgeRoots); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	for i := range e.doc.Edges {
		edge := &e.doc.Edges[i]
		fromN := e.nodes[edge.From]
		if fromN == nil {
			continue
		}
		ctx := e.edgeCtx(fromN, edge, false)
		if !evalPredicate(r.Condition.Where, ctx) {
			continue
		}
		edgeKey := ir.EdgeKey(edge.From, edge.To, edge.Kind, edge.Derived.Unresolved)
		res := e.nodeResultID(r, sev, fromN, ctx, edge, edgeKey, edgeKey)
		out = append(out, res)
	}
	return out, nil
}

func (e *evaluator) requireWhereOnly(r *config.Rule) error {
	form, count := conditionForm(r.Condition)
	if count > 0 || form != formNone {
		return ruleErr(r.ID, "rules with on other than node must use a where condition")
	}
	if r.Condition.Where == nil {
		return ruleErr(r.ID, "condition needs where")
	}
	return nil
}

func boolPtr(b bool) *bool { return &b }

func (e *evaluator) evalFileRule(r *config.Rule) ([]ir.Result, error) {
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	if err := validatePredicate(r.Condition.Where, map[string]bool{"file": true, "repo": true}, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "file": true, "rule": true, "value": true,
	}, map[string]bool{"file": true, "repo": true}); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	for i := range e.doc.Files {
		f := &e.doc.Files[i]
		ctx := newPredContext()
		ctx.set("file", viewOf(*f))
		ctx.set("repo", e.repoView())
		if evalPredicate(r.Condition.Where, ctx) {
			ph := map[string]string{"id": f.Path, "name": path.Base(f.Path), "file": f.Path, "rule": r.ID}
			out = append(out, ir.Result{
				RuleID: r.ID, Code: codeOf(r.Result.Code, r.ID), Class: "rule", Severity: sev,
				Source: r.Source, File: f.Path,
				Message: renderPlaceholders(r.Result.Message, ph, ctx),
			})
		}
	}
	return out, nil
}

func (e *evaluator) evalDeclRule(r *config.Rule) ([]ir.Result, error) {
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	roots := map[string]bool{"declaration": true, "node": true, "file": true, "repo": true}
	if err := validatePredicate(r.Condition.Where, roots, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "type": true, "file": true, "rule": true, "value": true,
	}, roots); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sels, err := e.compileSubject(r, selector.CtxDeclSubject)
	if err != nil {
		return nil, err
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	for _, f := range e.doc.Files {
		for _, d := range f.Declarations {
			dv := selector.DeclView{Decl: d, File: f.Path, Language: f.Language, BackboneID: d.BackboneID}
			if !matchesAnySubject(sels, func(s selector.Selector) bool {
				return e.matcher.MatchDecl(s, dv, dv.BackboneID)
			}) {
				continue
			}
			ctx := newPredContext()
			ctx.set("declaration", viewOf(d))
			if d.BackboneID != "" {
				if n, ok := e.nodes[d.BackboneID]; ok {
					ctx.set("node", viewOf(*n))
				}
			}
			ctx.set("file", viewOf(f))
			ctx.set("repo", e.repoView())
			if evalPredicate(r.Condition.Where, ctx) {
				rng := d.Range
				ph := map[string]string{
					"id": d.ID, "name": d.Name, "file": f.Path, "rule": r.ID,
				}
				if d.BackboneID != "" {
					if n, ok := e.nodes[d.BackboneID]; ok {
						ph["type"] = n.Type
					}
				}
				out = append(out, ir.Result{
					RuleID: r.ID, Code: codeOf(r.Result.Code, r.ID), Class: "rule", Severity: sev,
					Source: r.Source, BackboneID: d.BackboneID,
					Declaration: d.Name, File: f.Path, Range: &rng,
					Message: renderPlaceholders(r.Result.Message, ph, ctx),
				})
			}
		}
	}
	return out, nil
}

func (e *evaluator) evalImportRule(r *config.Rule) ([]ir.Result, error) {
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	roots := map[string]bool{"import": true, "file": true, "repo": true}
	if err := validatePredicate(r.Condition.Where, roots, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "file": true, "rule": true, "value": true,
	}, roots); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	for _, im := range e.doc.Imports {
		ctx := newPredContext()
		ctx.set("import", viewOf(im))
		if f, ok := e.files[im.File]; ok {
			ctx.set("file", viewOf(*f))
		}
		ctx.set("repo", e.repoView())
		if evalPredicate(r.Condition.Where, ctx) {
			key := ir.ImportKey(im.File, im.Specifier)
			rng := im.Range
			ph := map[string]string{"id": key, "name": key, "file": im.File, "rule": r.ID}
			out = append(out, ir.Result{
				RuleID: r.ID, Code: codeOf(r.Result.Code, r.ID), Class: "rule", Severity: sev,
				Source: r.Source, File: im.File, Range: &rng,
				Target:  &ir.Target{Kind: "import", Key: key},
				Message: renderPlaceholders(r.Result.Message, ph, ctx),
			})
		}
	}
	return out, nil
}

func (e *evaluator) evalPackageRule(r *config.Rule) ([]ir.Result, error) {
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	if err := validatePredicate(r.Condition.Where, map[string]bool{"package": true, "repo": true}, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "rule": true, "value": true,
	}, map[string]bool{"package": true, "repo": true}); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	for _, p := range e.doc.Packages {
		ctx := newPredContext()
		ctx.set("package", viewOf(p))
		ctx.set("repo", e.repoView())
		if evalPredicate(r.Condition.Where, ctx) {
			ph := map[string]string{"id": p.Path, "name": p.Path, "rule": r.ID}
			out = append(out, ir.Result{
				RuleID: r.ID, Code: codeOf(r.Result.Code, r.ID), Class: "rule", Severity: sev,
				Source:  r.Source,
				Target:  &ir.Target{Kind: "package", Key: p.Path},
				Message: renderPlaceholders(r.Result.Message, ph, ctx),
			})
		}
	}
	return out, nil
}

func (e *evaluator) evalRepoRule(r *config.Rule) ([]ir.Result, error) {
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	if err := validatePredicate(r.Condition.Where, map[string]bool{"repo": true}, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "rule": true, "value": true,
	}, map[string]bool{"repo": true}); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	ctx := newPredContext()
	ctx.set("repo", e.repoView())
	if !evalPredicate(r.Condition.Where, ctx) {
		return nil, nil
	}
	ph := map[string]string{"id": "repo", "name": "repo", "rule": r.ID}
	return []ir.Result{{
		RuleID: r.ID, Code: codeOf(r.Result.Code, r.ID), Class: "rule", Severity: sev,
		Source:  r.Source,
		Target:  &ir.Target{Kind: "repo"},
		Message: renderPlaceholders(r.Result.Message, ph, ctx),
	}}, nil
}

func (e *evaluator) evalIgnoreEntryRule(r *config.Rule) ([]ir.Result, error) {
	if e.opts.IgnoreFacts == nil {
		return nil, nil
	}
	if _, off := e.severityFor(r.ID, r.Result.Severity); off {
		return nil, nil
	}
	if err := e.requireWhereOnly(r); err != nil {
		return nil, err
	}
	roots := map[string]bool{"ignoreEntry": true, "repo": true}
	if err := validatePredicate(r.Condition.Where, roots, e.known); err != nil {
		return nil, ruleErr(r.ID, "invalid where predicate: %v", err)
	}
	if err := validatePlaceholders(r.Result.Message, map[string]bool{
		"id": true, "name": true, "rule": true, "value": true,
	}, roots); err != nil {
		return nil, ruleErr(r.ID, "%v", err)
	}
	sev, _ := e.severityFor(r.ID, r.Result.Severity)
	var out []ir.Result
	for _, entry := range e.cfg.Ignore {
		if entry.Target != nil && entry.Target.Kind == "ignoreEntry" {
			continue // meta entries are never ordinary subjects (§14.4)
		}
		fact := e.opts.IgnoreFacts[entry.ID]
		view := ignoreEntryView(entry, fact)
		ctx := newPredContext()
		ctx.set("ignoreEntry", view)
		ctx.set("repo", e.repoView())
		if evalPredicate(r.Condition.Where, ctx) {
			ph := map[string]string{"id": entry.ID, "name": entry.ID, "rule": r.ID}
			out = append(out, ir.Result{
				RuleID: r.ID, Code: codeOf(r.Result.Code, r.ID), Class: "rule", Severity: sev,
				Source:  r.Source,
				Target:  &ir.Target{Kind: "ignoreEntry", Key: entry.ID},
				Message: renderPlaceholders(r.Result.Message, ph, ctx),
			})
		}
	}
	return out, nil
}

func ignoreEntryView(entry config.IgnoreEntry, fact ir.IgnoreStatus) map[string]any {
	m := map[string]any{
		"id":      entry.ID,
		"rules":   entry.Rules,
		"reason":  entry.Reason,
		"matched": fact.Matched,
		"status":  fact.Status,
	}
	if entry.Declaration != nil {
		m["declaration"] = map[string]any{"file": entry.Declaration.File, "name": entry.Declaration.Name}
	}
	if entry.File != "" {
		m["file"] = entry.File
	}
	if entry.Target != nil {
		tv := map[string]any{"kind": entry.Target.Kind}
		if entry.Target.Key != "" {
			tv["key"] = entry.Target.Key
		}
		m["target"] = tv
	}
	if entry.EdgeTo != "" {
		m["edgeTo"] = entry.EdgeTo
	}
	if entry.DowngradeTo != "" {
		m["downgradeTo"] = entry.DowngradeTo
	}
	return m
}

func codeOf(code, id string) string {
	if code != "" {
		return code
	}
	return id
}

func containsStr(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// --- placeholders (§13.6) ---

func validatePlaceholders(message string, allowedSimple map[string]bool, valueRoots map[string]bool) error {
	for _, tok := range placeholderTokens(message) {
		if strings.HasPrefix(tok, "value:") {
			if !allowedSimple["value"] {
				return fmt.Errorf("placeholder {%s} is not available in this context", tok)
			}
			root, _, err := parsePredPath(strings.TrimPrefix(tok, "value:"))
			if err != nil {
				return err
			}
			if !valueRoots[root] {
				return fmt.Errorf("placeholder {%s} uses unavailable root %q", tok, root)
			}
			continue
		}
		if !allowedSimple[tok] {
			return fmt.Errorf("unknown placeholder {%s}", tok)
		}
	}
	return nil
}

func placeholderTokens(message string) []string {
	var out []string
	for {
		i := strings.Index(message, "{")
		if i < 0 {
			return out
		}
		j := strings.Index(message[i:], "}")
		if j < 0 {
			return out
		}
		out = append(out, message[i+1:i+j])
		message = message[i+j+1:]
	}
}

func renderPlaceholders(message string, simple map[string]string, ctx *predContext) string {
	var b strings.Builder
	for {
		i := strings.Index(message, "{")
		if i < 0 {
			b.WriteString(message)
			return b.String()
		}
		j := strings.Index(message[i:], "}")
		if j < 0 {
			b.WriteString(message)
			return b.String()
		}
		b.WriteString(message[:i])
		tok := message[i+1 : i+j]
		if strings.HasPrefix(tok, "value:") {
			p := strings.TrimPrefix(tok, "value:")
			if ctx == nil {
				b.WriteString("<absent>")
			} else if v, present, err := ctx.resolvePath(p); err != nil || !present {
				b.WriteString("<absent>")
			} else if s, isStr := v.(string); isStr {
				b.WriteString(s)
			} else {
				b.WriteString(canonicalJSON(v))
			}
		} else if v, ok := simple[tok]; ok {
			b.WriteString(v)
		}
		// §13.6: an available-but-unset simple placeholder renders
		// empty (unknown names are rule-invalid at compile time).
		message = message[i+j+1:]
	}
}

// --- directories (§13.7) ---

func (e *evaluator) evalDirectories() ([]ir.Result, error) {
	if e.opts.Scan == nil || len(e.cfg.Directories) == 0 {
		return nil, nil
	}
	entryByID := map[string]config.DirectoryEntry{}
	for _, d := range e.cfg.Directories {
		entryByID[d.ID] = d
	}
	entryOf := map[string]string{}
	for _, f := range e.opts.Scan.Files {
		entryOf[f.Path] = f.EntryID
	}
	// Compile allow/deny selector sets per entry.
	allowSels := map[string][]selector.Selector{}
	denySels := map[string][]selector.Selector{}
	compileSet := func(raws []string) ([]selector.Selector, error) {
		var sels []selector.Selector
		for _, raw := range raws {
			sel, err := selector.Compile(raw, selector.CtxDeclSubject, e.selOpts())
			if err != nil {
				return nil, err
			}
			sels = append(sels, sel)
		}
		return sels, nil
	}
	for id, d := range entryByID {
		// §16.1 S6: entries disabled at severity step 3 are not
		// evaluated — their selectors are not even compiled.
		if _, off := e.severityFor(id, "error"); off {
			continue
		}
		if d.CanContain != nil {
			sels, err := compileSet(d.CanContain)
			if err != nil {
				return nil, err
			}
			allowSels[id] = sels
		}
		if d.CanNotContain != nil {
			sels, err := compileSet(d.CanNotContain)
			if err != nil {
				return nil, err
			}
			denySels[id] = sels
		}
	}
	var out []ir.Result
	for i := range e.doc.Files {
		f := &e.doc.Files[i]
		entry, ok := entryByID[entryOf[f.Path]]
		if !ok || entry.Ignore {
			continue
		}
		for _, decl := range f.Declarations {
			dv := selector.DeclView{Decl: decl, File: f.Path, Language: f.Language, BackboneID: decl.BackboneID}
			failing := false
			if sels, has := allowSels[entry.ID]; has {
				matched := false
				for _, sel := range sels {
					if e.matcher.MatchDecl(sel, dv, dv.BackboneID) {
						matched = true
						break
					}
				}
				if !matched {
					failing = true
				}
			}
			if !failing {
				for _, sel := range denySels[entry.ID] {
					if e.matcher.MatchDecl(sel, dv, dv.BackboneID) {
						failing = true
						break
					}
				}
			}
			if failing {
				if res, off := e.dirContainmentResult(&entry, f, decl); !off {
					out = append(out, res)
				}
			}
		}
	}
	return out, nil
}

func (e *evaluator) dirContainmentResult(entry *config.DirectoryEntry, f *ir.FileEntry, decl ir.Declaration) (ir.Result, bool) {
	sev, off := e.severityFor(entry.ID, "error")
	if off {
		return ir.Result{}, true
	}
	ctx := newPredContext()
	ctx.set("file", viewOf(*f))
	ctx.set("declaration", viewOf(decl))
	if decl.BackboneID != "" {
		if n, ok := e.nodes[decl.BackboneID]; ok {
			ctx.set("node", viewOf(*n))
		}
	}
	msg := "'{name}' is not allowed in '{file}' ({rule})."
	ph := map[string]string{"name": decl.Name, "file": f.Path, "rule": entry.ID, "id": decl.ID}
	if decl.BackboneID != "" {
		if n, ok := e.nodes[decl.BackboneID]; ok {
			ph["type"] = n.Type
		}
	}
	rng := decl.Range
	return ir.Result{
		RuleID: entry.ID, Code: entry.ID, Class: "rule", Severity: sev,
		Source: entry.Source, BackboneID: decl.BackboneID,
		Declaration: decl.Name, File: f.Path, Range: &rng,
		Message: renderPlaceholders(msg, ph, ctx),
	}, false
}

// DiagnosticResults builds broken-code, kernel-fault, and configuration
// warning results from the IR and caller-supplied warnings (§15, §13.3).
func DiagnosticResults(doc *ir.IR, cfg *config.Config, opts Options) []ir.Result {
	e := newEvaluator(doc, cfg, opts)
	var out []ir.Result
	brokenSev := classSeverity(cfg, true, opts, e)
	kernelSev := classSeverity(cfg, false, opts, e)
	push := func(r ir.Result) { out = append(out, r) }
	// §15.4: kernel faults aggregate into exactly one
	// backbone/kernel-fault result with no subjects; the fault
	// entries themselves stay on the IR files.
	faultCount := 0
	// §6.7/§15.3: dependency-missing results are given only to the
	// first entry per (language, specifier) in (path, range.start)
	// order; doc.Files is path-sorted (§11.13) and entries are in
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
	// §5.4 step 3: CLI --severity applies to diagnostic warning ids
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

// brokenMessage is the §15.3 human message for a broken-code id;
// the toolchain's own text rides in Result.Detail.
func brokenMessage(id string) string {
	switch {
	case strings.HasPrefix(id, "backbone/ts/ts"):
		return "TypeScript reports " + strings.ToUpper("ts" + strings.TrimPrefix(id, "backbone/ts/ts")) + " here."
	case id == "backbone/go/syntax":
		return "Go reports a syntax error here."
	case id == "backbone/go/type":
		return "Go reports a type error here."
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

func classSeverity(cfg *config.Config, broken bool, opts Options, e *evaluator) string {
	// §15.6 class defaults (§5.4 step 2): brokenCode defaults to
	// warning and may be off; kernelFault defaults to error.
	_ = opts
	_ = e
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

// SortResults orders results per §17.
func SortResults(results []ir.Result) {
	sortResultsImpl(results)
}

// EvaluateIgnoreEntryRules evaluates only on:"ignoreEntry" rules, using the
// ordinary entries' facts from opts.IgnoreFacts (§14.4 step 3).
func EvaluateIgnoreEntryRules(doc *ir.IR, cfg *config.Config, opts Options) ([]ir.Result, error) {
	e := newEvaluator(doc, cfg, opts)
	var out []ir.Result
	for i := range cfg.Rules {
		r := &cfg.Rules[i]
		if r.On != "ignoreEntry" {
			continue
		}
		res, err := e.evalIgnoreEntryRule(r)
		if err != nil {
			return nil, err
		}
		out = append(out, res...)
	}
	return out, nil
}
