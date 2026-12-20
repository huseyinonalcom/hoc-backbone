package load

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/masknorm"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/selector"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Lowering: node type tree flattening, type-value
// selector expansion, id and reference validation, source
// tracking, and normalisation. Section-level validation beyond
// ids (selectors, predicates, masks) happens where those parts are
// consumed.

const (
	idRulePattern   = "^[a-z0-9][a-z0-9._-]*$"
	leafNamePattern = "^[A-Z][A-Za-z0-9]*$"
	groupKeyPattern = "^[A-Za-z][A-Za-z0-9_-]*$"
)

var (
	reRuleID   = regexp.MustCompile(idRulePattern)
	reLeafName = regexp.MustCompile(leafNamePattern)
	reGroupKey = regexp.MustCompile(groupKeyPattern)
)

var rootKeys = map[string]bool{
	"version": true, "nodeTypes": true, "directories": true, "rules": true,
	"ignore": true, "lsp": true,
	"limits": true, "failures": true, "codegen": true,
}

// generatorsOf returns the codegen.generators items of a working
// config, or nil.
func generatorsOf(work map[string]any) []any {
	cg, _ := work["codegen"].(map[string]any)
	gens, _ := cg["generators"].([]any)
	return gens
}

// emptyResult reports whether every top-level key dropped out.
func emptyResult(l *config.Lowered) bool {
	b, err := json.Marshal(l.Config)
	return err == nil && string(b) == "{}"
}

func toolErr(id, msg string) error {
	return &diagnostics.ToolError{ID: id, Message: msg}
}

// lower evaluates and lowers the config at root. Errors are
// *evalError or *diagnostics.ToolError; Load converts them.
func lower(root string) (*config.Lowered, error) {
	return lowerOverlays(root, nil)
}

// lowerOverlays is lower with editor buffer overlays:
// config modules present in overlays evaluate from buffer bytes.
func lowerOverlays(root string, overlays map[string][]byte) (*config.Lowered, error) {
	res, err := evaluateConfigOverlays(root, overlays)
	if err == nil {
		return lowerEvaluated(root, res)
	}
	var me *multiEvalError
	if res == nil || !errors.As(err, &me) {
		return nil, err
	}
	// Missing-reference errors were collected without aborting
	// evaluation. Lowering still runs on the sentinel-poisoned
	// value so validation errors (directories modes, unknown
	// keys, ...) report in the same pass; the combined error
	// leads with the evaluation failures.
	errs := toolErrorsOf(err)
	if _, lerr := lowerEvaluated(root, res); lerr != nil {
		errs = append(errs, toolErrorsOf(lerr)...)
	}
	return nil, combineToolErrs(errs)
}

func lowerEvaluated(root string, res *EvalResult) (*config.Lowered, error) {
	plain, ok := res.Value.(map[string]any)
	if !ok {
		return nil, toolErr("backbone/config/invalid", "config default export must be an object")
	}
	// Root "name" is backbone/config/invalid, checked before
	// the unknown-key sweep (name is not a root key either).
	if _, hasName := plain["name"]; hasName {
		return nil, toolErr("backbone/config/invalid", "root configuration must not contain name")
	}
	for k := range plain {
		if strings.HasPrefix(k, "x-") {
			continue
		}
		if !rootKeys[k] {
			return nil, toolErr("backbone/config/unknown-key", fmt.Sprintf("unknown top-level key %q", k))
		}
	}
	if lim, ok := plain["limits"].(map[string]any); ok {
		for k := range lim {
			if k != "adapterTimeout" {
				return nil, toolErr("backbone/config/unknown-key", fmt.Sprintf("unknown key %q in limits", k))
			}
		}
	}
	if v, present := plain["version"]; present {
		f, isNum := v.(float64)
		if !isNum || f != 1 {
			return nil, toolErr("backbone/config/invalid", "version must be 1")
		}
	}
	rootSource := ""
	rootPath := filepath.Join(root, config.FileName)
	for _, m := range res.Modules {
		if m.Path == rootPath {
			rootSource = m.Source
		}
	}
	if rootSource == "" {
		rootSource = config.FileName
	}
	sources := captureSources(plain, res.Identity)

	// Working copy without x- keys.
	work := map[string]any{}
	for k, v := range plain {
		if strings.HasPrefix(k, "x-") {
			continue
		}
		work[k] = v
	}

	orderOf := func(v any) []string {
		if res != nil && res.Order != nil {
			return res.Order[identityKey(v)]
		}
		return nil
	}
	// Flatten the nodeTypes tree.
	var leaves []leafInfo
	var typeRefs map[uintptr]any
	if raw, present := work["nodeTypes"]; present && raw != nil {
		flat, ls, err := flattenNodeTypes(raw, orderOf)
		if err != nil {
			return nil, err
		}
		leaves = ls
		typeRefs = nodeTypeRefs(raw, orderOf)
		work["nodeTypes"] = flat
	}
	// Expand type objects in every selector position.
	if err := expandSelectorValues(work, leaves, orderOf, res.Positions); err != nil {
		return nil, err
	}
	expandPredicateValues(work, typeRefs)
	// Exactly one containment mode per directory entry;
	// ignore MUST be true. Presence is judged on the evaluated map
	// (typed decoding cannot tell ignore:false from absent). Every
	// offending entry is reported, positioned at its literal.
	if dirs, ok := work["directories"].([]any); ok {
		var dirErrs []*diagnostics.ToolError
		for i, item := range dirs {
			dir, ok := item.(map[string]any)
			if !ok {
				continue
			}
			modeErr := func(msg string) {
				te := &diagnostics.ToolError{ID: "backbone/config/directories-mode-invalid", Message: msg}
				if res != nil {
					if p, ok := res.Positions[identityKey(dir)]; ok {
						te.File, te.Line, te.Col = p.File, p.Line, p.Col
					}
				}
				dirErrs = append(dirErrs, te)
			}
			modes := 0
			for _, k := range []string{"canContain", "canNotContain", "ignore"} {
				if _, present := dir[k]; present {
					modes++
				}
			}
			idv, _ := dir["id"].(string)
			if modes != 1 {
				modeErr(fmt.Sprintf("directory entry %q (directories[%d]) must set exactly one of canContain, canNotContain, ignore", idv, i))
				continue
			}
			if v, present := dir["ignore"]; present {
				if b, isBool := v.(bool); !isBool || !b {
					modeErr(fmt.Sprintf("directory entry %q (directories[%d]): ignore must be true", idv, i))
				}
			}
		}
		if len(dirErrs) > 0 {
			return nil, combineToolErrs(dirErrs)
		}
	}

	var cfg config.Config
	if err := plainToStruct(work, &cfg); err != nil {
		return nil, toolErr("backbone/config/invalid", "cannot decode configuration: "+err.Error())
	}
	assignSources(&cfg, sources, rootSource, leaves)

	low := &config.Lowered{
		Config:     &cfg,
		Modules:    res.Modules,
		RootSource: rootSource,
	}
	if err := validateIDs(low); err != nil {
		return nil, err
	}
	normalize(low)
	return low, nil
}

func plainToStruct(v any, out any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// captureSources walks the plain root value and records, for every
// identified item path, its identity-tracked source. Paths mirror
// the JSON shape: rules[0], directories[1], nodeTypes.go.api.Feature.
func captureSources(plain map[string]any, identity map[uintptr]string) map[string]string {
	out := map[string]string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		if k := identityKey(v); k != 0 {
			if s, ok := identity[k]; ok {
				out[path] = s
			}
		}
		switch c := v.(type) {
		case map[string]any:
			for key, val := range c {
				walk(joinPath(path, key), val)
			}
		case []any:
			for i, val := range c {
				walk(fmt.Sprintf("%s[%d]", path, i), val)
			}
		}
	}
	walk("", plain)
	return out
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func srcOr(sources map[string]string, path, fallback string) string {
	if s, ok := sources[path]; ok {
		return s
	}
	return fallback
}

// leafInfo is one flattened node type leaf.
type leafInfo struct {
	Name     string // leaf key in its parent object
	Type     string // the leaf's type value
	TreePath string // "nodeTypes.<group>.<...>.<name>" in the evaluated config
}

// orderedKeys returns obj's keys in declaration order when the
// evaluator recorded one, with any unrecorded
// keys appended in sorted order.
func orderedKeys(obj map[string]any, orderOf func(any) []string) []string {
	seen := map[string]bool{}
	var out []string
	if orderOf != nil {
		for _, k := range orderOf(obj) {
			if _, present := obj[k]; present && !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	var rest []string
	for k := range obj {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// flattenNodeTypes flattens the evaluated nodeTypes tree into the
// flat map shape { "<leaf name>": { "type": <value> } }.
func flattenNodeTypes(raw any, orderOf func(any) []string) (map[string]any, []leafInfo, error) {
	top, ok := raw.(map[string]any)
	if !ok {
		return nil, nil, toolErr("backbone/config/invalid", "nodeTypes must be an object")
	}
	flat := map[string]any{}
	var leaves []leafInfo
	byName := map[string]bool{}
	byType := map[string]bool{}
	var walk func(path []string, obj map[string]any) (int, error)
	walk = func(path []string, obj map[string]any) (int, error) {
		keys := orderedKeys(obj, orderOf)
		count := 0
		for _, key := range keys {
			val := obj[key]
			child, isObj := val.(map[string]any)
			if !isObj {
				return 0, toolErr("backbone/config/invalid", fmt.Sprintf("nodeTypes.%s must be an object", strings.Join(append(path, key), ".")))
			}
			if tv, isLeaf := child["type"]; isLeaf {
				if len(child) != 1 {
					return 0, toolErr("backbone/config/invalid", fmt.Sprintf("node type leaf %q must carry only the type key", strings.Join(append(path, key), ".")))
				}
				typeStr, isStr := tv.(string)
				if !isStr || typeStr == "" {
					return 0, toolErr("backbone/config/invalid", fmt.Sprintf("node type leaf %q type must be a non-empty string", key))
				}
				if !reLeafName.MatchString(key) {
					return 0, toolErr("backbone/config/invalid", fmt.Sprintf("node type leaf name %q does not match %s", key, leafNamePattern))
				}
				if byName[key] {
					return 0, toolErr("backbone/config/invalid", fmt.Sprintf("leaf name %q declared twice in the nodeTypes tree", key))
				}
				if byType[typeStr] {
					return 0, toolErr("backbone/config/invalid", fmt.Sprintf("type value %q declared by two leaves", typeStr))
				}
				byName[key] = true
				byType[typeStr] = true
				flat[key] = map[string]any{"type": typeStr}
				leaves = append(leaves, leafInfo{
					Name:     key,
					Type:     typeStr,
					TreePath: "nodeTypes." + strings.Join(append(append([]string{}, path...), key), "."),
				})
				count++
				continue
			}
			if !reGroupKey.MatchString(key) {
				return 0, toolErr("backbone/config/invalid", fmt.Sprintf("nodeTypes group key %q does not match %s", key, groupKeyPattern))
			}
			n, err := walk(append(path, key), child)
			if err != nil {
				return 0, err
			}
			if n == 0 {
				return 0, toolErr("backbone/config/invalid", fmt.Sprintf("nodeTypes group %q has no leaves below it", strings.Join(append(path, key), ".")))
			}
			count += n
		}
		return count, nil
	}
	if _, err := walk(nil, top); err != nil {
		return nil, nil, err
	}
	if len(leaves) == 0 {
		// The root object is a group; a group with no leaves
		// below it (nodeTypes: {}) is invalid.
		return nil, nil, toolErr("backbone/config/invalid", "nodeTypes group has no leaves below it")
	}
	return flat, leaves, nil
}

// nodeTypeRefs maps the identity of every object in the evaluated
// nodeTypes tree to what a reference to it means as a predicate value:
// a leaf stands for its name, a group (and the root) for the names of
// the leaves below it in tree order.
func nodeTypeRefs(raw any, orderOf func(any) []string) map[uintptr]any {
	refs := map[uintptr]any{}
	var walk func(obj map[string]any) []any
	walk = func(obj map[string]any) []any {
		names := []any{}
		for _, key := range orderedKeys(obj, orderOf) {
			child, isObj := obj[key].(map[string]any)
			if !isObj {
				continue
			}
			if _, isLeaf := child["type"]; isLeaf {
				refs[identityKey(child)] = key
				names = append(names, key)
				continue
			}
			names = append(names, walk(child)...)
		}
		refs[identityKey(obj)] = names
		return names
	}
	if top, isObj := raw.(map[string]any); isObj {
		walk(top)
	}
	return refs
}

// expandPredicateValues replaces references into the nodeTypes tree
// inside rule predicate values with node type names: a leaf becomes its
// name and a group the list of its leaf names, spliced into an
// enclosing array. Only object identity counts, so a literal
// { type: … } stays data. It mutates work in place.
func expandPredicateValues(work map[string]any, refs map[uintptr]any) {
	if len(refs) == 0 {
		return
	}
	expand := func(v any) any {
		if r, isRef := refs[identityKey(v)]; isRef {
			return r
		}
		arr, isArr := v.([]any)
		if !isArr {
			return v
		}
		out := make([]any, 0, len(arr))
		for _, el := range arr {
			r, isRef := refs[identityKey(el)]
			if !isRef {
				out = append(out, el)
				continue
			}
			if names, isGroup := r.([]any); isGroup {
				out = append(out, names...)
			} else {
				out = append(out, r)
			}
		}
		return out
	}
	var walk func(p any)
	walk = func(p any) {
		m, isObj := p.(map[string]any)
		if !isObj {
			return
		}
		for _, k := range []string{"allOf", "anyOf"} {
			if list, isList := m[k].([]any); isList {
				for _, el := range list {
					walk(el)
				}
			}
		}
		if not, present := m["not"]; present {
			walk(not)
		}
		if v, present := m["value"]; present {
			m["value"] = expand(v)
		}
	}
	rules, _ := work["rules"].([]any)
	for _, item := range rules {
		rule, _ := item.(map[string]any)
		cond, _ := rule["condition"].(map[string]any)
		if where, present := cond["where"]; present {
			walk(where)
		}
	}
	for _, item := range generatorsOf(work) {
		gen, _ := item.(map[string]any)
		for _, k := range []string{"where", "unfilled"} {
			if p, present := gen[k]; present {
				walk(p)
			}
		}
	}
}

// expandSelectorValues expands node type objects in every selector
// position: rule subjects, call forms, directory containment
// and ignore edgeTo. It mutates work in place. An
// unknown type value expands to nothing and is caught by the usual
// unknown-type validation (the selector error id).
func expandSelectorValues(work map[string]any, leaves []leafInfo, orderOf func(any) []string, positions map[uintptr]SrcPos) error {
	byType := map[string]string{}
	for _, lf := range leaves {
		byType[lf.Type] = lf.Name
	}
	var errs []*diagnostics.ToolError
	var expandOne func(v any) []any
	expandOne = func(v any) []any {
		switch c := v.(type) {
		case string:
			return []any{c}
		case map[string]any:
			if tv, hasType := c["type"]; hasType {
				if s, ok := tv.(string); ok {
					// languagePrimitives.… values expand to the
					// selector term itself, never to a leaf name.
					if strings.HasPrefix(s, "languagePrimitives.") {
						return []any{s}
					}
					if name, known := byType[s]; known {
						return []any{name}
					}
					te := &diagnostics.ToolError{ID: "backbone/config/selector-unknown-type", Message: fmt.Sprintf("unknown node type %q", s)}
					if p, ok := positions[identityKey(c)]; ok {
						te.File, te.Line, te.Col = p.File, p.Line, p.Col
					}
					errs = append(errs, te)
					return nil
				}
				return []any{v}
			}
			// Subtree reference: every leaf below, in tree order.
			var out []any
			keys := orderedKeys(c, orderOf)
			for _, k := range keys {
				sub := c[k]
				if sm, ok := sub.(map[string]any); ok {
					if _, isLeaf := sm["type"]; isLeaf {
						out = append(out, k)
						continue
					}
				}
				out = append(out, expandOne(sub)...)
			}
			return out
		default:
			return []any{v}
		}
	}
	expandList := func(list []any) []any {
		out := make([]any, 0, len(list))
		for _, item := range list {
			out = append(out, expandOne(item)...)
		}
		return out
	}
	selectorList := func(v any) any {
		switch c := v.(type) {
		case []any:
			return expandList(c)
		case map[string]any:
			out := expandOne(c)
			if len(out) == 1 {
				if s, ok := out[0].(string); ok {
					return s
				}
			}
			return out
		default:
			return v
		}
	}
	if rules, ok := work["rules"].([]any); ok {
		for _, item := range rules {
			if rule, ok := item.(map[string]any); ok {
				if subj, present := rule["subject"]; present {
					rule["subject"] = selectorList(subj)
				}
				if cond, ok := rule["condition"].(map[string]any); ok {
					for _, key := range []string{"canCall", "canNotCall", "canBeCalledBy", "canNotBeCalledBy"} {
						if list, ok := cond[key].([]any); ok {
							cond[key] = expandList(list)
						}
					}
				}
			}
		}
	}
	for _, item := range generatorsOf(work) {
		if gen, ok := item.(map[string]any); ok {
			if subj, present := gen["subject"]; present {
				gen["subject"] = selectorList(subj)
			}
		}
	}
	if ignores, ok := work["ignore"].([]any); ok {
		for _, item := range ignores {
			if entry, ok := item.(map[string]any); ok {
				if to, present := entry["edgeTo"]; present {
					entry["edgeTo"] = selectorList(to)
				}
			}
		}
	}
	if dirs, ok := work["directories"].([]any); ok {
		for _, item := range dirs {
			if dir, ok := item.(map[string]any); ok {
				for _, key := range []string{"canContain", "canNotContain"} {
					switch c := dir[key].(type) {
					case []any:
						dir[key] = expandList(c)
					case map[string]any:
						// A single containment object expands like
						// a one-element list.
						dir[key] = expandOne(c)
					}
				}
			}
		}
	}
	return combineToolErrs(errs)
}

func assignSources(cfg *config.Config, sources map[string]string, rootSource string, leaves []leafInfo) {
	fb := rootSource + "#default"
	for i := range cfg.Rules {
		cfg.Rules[i].Source = srcOr(sources, fmt.Sprintf("rules[%d]", i), fb)
	}
	for i := range cfg.Directories {
		cfg.Directories[i].Source = srcOr(sources, fmt.Sprintf("directories[%d]", i), fb)
	}
	for i := range cfg.Ignore {
		cfg.Ignore[i].Source = srcOr(sources, fmt.Sprintf("ignore[%d]", i), fb)
	}
	if cfg.Codegen != nil {
		for i := range cfg.Codegen.Generators {
			cfg.Codegen.Generators[i].Source = srcOr(sources, fmt.Sprintf("codegen.generators[%d]", i), fb)
		}
	}
	leafPath := map[string]string{}
	for _, lf := range leaves {
		leafPath[lf.Name] = lf.TreePath
	}
	for name, nt := range cfg.NodeTypes {
		nt.Source = srcOr(sources, leafPath[name], fb)
		cfg.NodeTypes[name] = nt
	}
}

// validateIDs checks uniqueness and id shapes on the lowered
// config.
func validateIDs(l *config.Lowered) error {
	cfg := l.Config
	seen := map[string]string{}
	add := func(id, kind string) error {
		if id == "" {
			return toolErr("backbone/config/invalid", kind+" with empty id")
		}
		if prev, dup := seen[id]; dup {
			return toolErr("backbone/config/duplicate-id", fmt.Sprintf("id %q declared by both %s and %s", id, prev, kind))
		}
		seen[id] = kind
		return nil
	}
	for _, r := range cfg.Rules {
		if err := add(r.ID, "rule"); err != nil {
			return err
		}
	}
	for _, d := range cfg.Directories {
		if err := add(d.ID, "directory entry"); err != nil {
			return err
		}
	}
	var generators []config.Generator
	if cfg.Codegen != nil {
		generators = cfg.Codegen.Generators
	}
	for _, g := range generators {
		if err := add(g.ID, "generator"); err != nil {
			return err
		}
	}
	ignoreSeen := map[string]bool{}
	for _, ig := range cfg.Ignore {
		if ig.ID == "" {
			return toolErr("backbone/config/invalid", "ignore entry with empty id")
		}
		if ignoreSeen[ig.ID] {
			return toolErr("backbone/config/duplicate-id", "ignore id "+strconvQuote(ig.ID)+" declared twice")
		}
		ignoreSeen[ig.ID] = true
	}
	// The first segment backbone/ is reserved in every id namespace;
	// ignore-entry ids follow the rule-id shape.
	reserved := func(id, kind string) error {
		if id == "backbone" || strings.HasPrefix(id, "backbone/") {
			return toolErr("backbone/config/invalid", fmt.Sprintf("%s id %q uses a reserved first segment", kind, id))
		}
		return nil
	}
	for _, r := range cfg.Rules {
		if err := reserved(r.ID, "rule"); err != nil {
			return err
		}
	}
	for _, d := range cfg.Directories {
		if err := reserved(d.ID, "directory entry"); err != nil {
			return err
		}
	}
	for _, ig := range cfg.Ignore {
		if err := reserved(ig.ID, "ignore entry"); err != nil {
			return err
		}
	}
	checkShape := func(id, kind string) error {
		if !reRuleID.MatchString(id) {
			return toolErr("backbone/config/invalid", fmt.Sprintf("%s id %q does not match %s", kind, id, idRulePattern))
		}
		return nil
	}
	for _, r := range cfg.Rules {
		if err := checkShape(r.ID, "rule"); err != nil {
			return err
		}
	}
	for _, d := range cfg.Directories {
		if err := checkShape(d.ID, "directory entry"); err != nil {
			return err
		}
	}
	for _, ig := range cfg.Ignore {
		if err := checkShape(ig.ID, "ignore entry"); err != nil {
			return err
		}
	}
	for _, g := range generators {
		if err := reserved(g.ID, "generator"); err != nil {
			return err
		}
		if err := checkShape(g.ID, "generator"); err != nil {
			return err
		}
		if err := validateGenerator(g, cfg.Codegen.GlobalConfig); err != nil {
			return err
		}
	}
	// Identical normalised masks are
	// directories-duplicate; masks differing only in letter case
	// are directories-case-conflict.
	{
		seenMask := map[string]string{}
		seenFold := map[string]string{}
		for _, d := range cfg.Directories {
			normMask := masknorm.Normalize(d.Path)
			if prev, dup := seenMask[normMask]; dup {
				return toolErr("backbone/config/directories-duplicate", fmt.Sprintf("directory entries %q and %q have identical mask %q", prev, d.ID, normMask))
			}
			seenMask[normMask] = d.ID
			fold := strings.ToLower(normMask)
			if prev, conflict := seenFold[fold]; conflict {
				return toolErr("backbone/config/directories-case-conflict", fmt.Sprintf("directory entries %q and %q have masks differing only in letter case (%q)", prev, d.ID, normMask))
			}
			seenFold[fold] = d.ID
		}
	}
	// per-section validation (enumerations):
	// failure severities are closed sets.
	if cfg.Failures != nil {
		switch cfg.Failures.BrokenCode {
		case "", "warning", "error", "info", "off":
		default:
			return toolErr("backbone/config/invalid", fmt.Sprintf("failures.brokenCode %q is not warning, error, info or off", cfg.Failures.BrokenCode))
		}
		switch cfg.Failures.KernelFault {
		case "", "error", "warning":
		default:
			return toolErr("backbone/config/invalid", fmt.Sprintf("failures.kernelFault %q is not error or warning", cfg.Failures.KernelFault))
		}
	}
	// Ignore edgeTo selectors validate against the
	// lowered node types (unknown type is selector-unknown-type).
	{
		knownTypes := make(map[string]bool, len(cfg.NodeTypes))
		for name := range cfg.NodeTypes {
			knownTypes[name] = true
		}
		for _, ig := range cfg.Ignore {
			if ig.EdgeTo == "" {
				continue
			}
			if _, err := selector.Compile(ig.EdgeTo, selector.CtxGeneratorOrIgnore, selector.Options{KnownTypes: knownTypes}); err != nil {
				return err
			}
		}
	}
	// meta-entry targets must resolve to an existing ignore
	// entry id, else backbone/config/unknown-reference.
	for _, ig := range cfg.Ignore {
		if ig.Target != nil && ig.Target.Kind == "ignoreEntry" && !ignoreSeen[ig.Target.Key] {
			return toolErr("backbone/config/unknown-reference", fmt.Sprintf("ignore entry %q targets unknown ignore entry %q", ig.ID, ig.Target.Key))
		}
	}
	// Ignore-entry rule references: unknown ids are stale warnings.
	knownRules := map[string]bool{}
	for id := range seen {
		knownRules[id] = true
	}
	for idx, ig := range cfg.Ignore {
		for _, ref := range ig.Rules {
			if !knownRules[ref] && !isKnownResultID(ref) {
				l.Warnings = append(l.Warnings, config.Warning{
					ID:      "backbone/config/stale-reference",
					Message: fmt.Sprintf("ignore entry %q references unknown rule %q", ig.ID, ref),
					Key:     fmt.Sprintf("ignore[%d].rules", idx),
				})
			}
		}
	}
	return nil
}

func strconvQuote(s string) string { return fmt.Sprintf("%q", s) }

// checkTemplatePath returns why p cannot name a generator template, or
// "". Templates are repo-relative slash paths inside the repository.
func checkTemplatePath(p string) string {
	switch {
	case strings.Contains(p, "\\"):
		return "contains a backslash"
	case path.IsAbs(p) || filepath.IsAbs(p) || (len(p) >= 2 && p[1] == ':'):
		return "is absolute"
	case path.Clean(p) != p:
		return "is not a clean relative path"
	case p == ".." || strings.HasPrefix(p, "../"):
		return "leaves the repository"
	case p == config.FileName:
		return "is the configuration file"
	}
	return ""
}

// validateGenerator checks the shape of one generator;
// template contents are checked when the generator runs.
func validateGenerator(g config.Generator, global *config.CodegenGlobal) error {
	bad := func(format string, args ...any) error {
		return toolErr("backbone/config/generator-invalid", fmt.Sprintf("generator %q: %s", g.ID, fmt.Sprintf(format, args...)))
	}
	if g.Template == "" {
		return bad("template is required")
	}
	if msg := checkTemplatePath(g.Template); msg != "" {
		return bad("template %q %s", g.Template, msg)
	}
	if g.Output == "" {
		return bad("output is required")
	}
	shape := g.TokenShape
	if shape == nil && global != nil {
		shape = global.TokenShape
	}
	if shape != nil && (shape.Start == "" || shape.End == "") {
		return bad("tokenShape start and end must be non-empty")
	}
	if global != nil && global.TokenShape != nil && (global.TokenShape.Start == "" || global.TokenShape.End == "") {
		return bad("codegen.globalConfig.tokenShape start and end must be non-empty")
	}
	if g.Fill != nil && (g.Fill.Start == "" || g.Fill.End == "") {
		return bad("fill start and end must be non-empty")
	}
	if g.Unfilled != nil && g.Fill == nil {
		return bad("unfilled needs fill markers")
	}
	switch g.Severity {
	case "", "error", "warning", "info":
	default:
		return bad("severity %q is not error, warning or info", g.Severity)
	}
	for name, t := range g.Tokens {
		if name == "" {
			return bad("token names must be non-empty")
		}
		if t.Path == "" {
			return bad("token %q has no path", name)
		}
		switch t.Transform {
		case "", "slug", "lower", "upper":
		default:
			return bad("token %q transform %q is not slug, lower or upper", name, t.Transform)
		}
	}
	return nil
}

// normalize drops version and empty top-level values.
func normalize(l *config.Lowered) {
	cfg := l.Config
	cfg.Version = nil
	if len(cfg.Rules) == 0 {
		cfg.Rules = nil
	}
	if len(cfg.Directories) == 0 {
		cfg.Directories = nil
	}
	if len(cfg.Ignore) == 0 {
		cfg.Ignore = nil
	}
	if len(cfg.NodeTypes) == 0 {
		cfg.NodeTypes = nil
	}
	if cfg.Limits != nil && cfg.Limits.AdapterTimeout == nil {
		cfg.Limits = nil
	}
	if cfg.Failures != nil && cfg.Failures.BrokenCode == "" && cfg.Failures.KernelFault == "" {
		cfg.Failures = nil
	}
	if cfg.LSP != nil && cfg.LSP.GraphDiagnostics == "" && !cfg.LSP.ShowSuppressed {
		cfg.LSP = nil
	}
	if cfg.Codegen != nil {
		if len(cfg.Codegen.Generators) == 0 {
			cfg.Codegen.Generators = nil
		}
		if cfg.Codegen.GlobalConfig != nil && cfg.Codegen.GlobalConfig.TokenShape == nil {
			cfg.Codegen.GlobalConfig = nil
		}
		if cfg.Codegen.Generators == nil && cfg.Codegen.GlobalConfig == nil {
			cfg.Codegen = nil
		}
	}
}
