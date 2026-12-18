package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

// This file is the §4.2 static evaluator (subset) plus §4.3 module
// resolution. The kernel parses config files itself (lex.go,
// parse.go); language adapters are never involved in config
// evaluation. The accepted language covers the constructs §4.2
// lists; anything else is backbone/config/not-static.

// ModuleInfo is one evaluated config module (§4.6 inputs.json).
type ModuleInfo struct {
	Source string // source id (§4.4)
	SHA256 string // hex of the file bytes
	Path   string // real filesystem path ("" for built-in presets)
}

// EvalResult is the evaluated root config plus provenance.
type EvalResult struct {
	Value     any // plain JSON-ish value of the root default export
	Modules   []ModuleInfo
	Identity  map[uintptr]string   // object identity -> "<source>#<binding>" (§5.5)
	Order     map[uintptr][]string // object identity -> declaration key order (§5.2)
	Positions map[uintptr]SrcPos   // object/array identity -> literal start (§15.2 reporting)
}

// SrcPos is a 1-based source position in a config module.
type SrcPos struct {
	File string
	Line int
	Col  int
}

// missingVal is the sentinel substituted for a failed property
// access or unbound name during evaluation. The failure is
// collected for reporting; the sentinel propagates silently (any
// further access yields the sentinel) so one pass reports every
// missing reference instead of stopping at the first. It never
// reaches a successful load: collected errors fail the load.
type missingVal struct{}

func (missingVal) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

var missingSentinel = missingVal{}

// multiEvalError carries every collected missing-reference error
// from one evaluation pass, in source order.
type multiEvalError struct {
	errs []*evalError
}

func (e *multiEvalError) Error() string {
	if len(e.errs) == 0 {
		return "backbone/config/not-static: missing references"
	}
	msg := e.errs[0].Error()
	if len(e.errs) > 1 {
		msg += " (and " + strconv.Itoa(len(e.errs)-1) + " more)"
	}
	return msg
}

// evalError is a static-evaluation failure with a §25 id.
type evalError struct {
	id        string
	msg       string
	file      string
	line, col int
}

func (e *evalError) Error() string { return e.id + ": " + e.msg }

type evaluator struct {
	root      string
	byPath    map[string]*evalModule
	bySource  map[string]*evalModule
	modules   []ModuleInfo
	identity  map[uintptr]string
	order     map[uintptr][]string
	positions map[uintptr]SrcPos
	// missing collects failed property accesses and unbound
	// names in evaluation order; evaluation continues with the
	// sentinel so every missing reference is reported at once.
	missing []*evalError
	// overlays holds editor buffer contents by cleaned absolute
	// path (and symlink-resolved alias) for modules whose on-disk
	// bytes are stale; loadModule prefers them over disk (§22.3
	// file-local runs over the config document itself).
	overlays map[string][]byte
}

// normalizeOverlays keys overlay buffers by cleaned absolute path
// and, when resolvable, by symlink-resolved real path, matching
// the keys loadModule looks up.
func normalizeOverlays(overlays map[string][]byte) map[string][]byte {
	if len(overlays) == 0 {
		return nil
	}
	out := make(map[string][]byte, len(overlays)*2)
	for p, b := range overlays {
		key := filepath.Clean(p)
		out[key] = b
		if real, err := filepath.EvalSymlinks(key); err == nil {
			out[real] = b
		}
	}
	return out
}

func (ev *evaluator) overlayBytes(realPath string) ([]byte, bool) {
	if ev.overlays == nil {
		return nil, false
	}
	b, ok := ev.overlays[realPath]
	return b, ok
}

type evalModule struct {
	info       ModuleInfo
	exports    map[string]any
	bindings   map[string]any
	evaluating bool // true between load start and eval completion (cycle detection)
}

func identityKey(v any) uintptr {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map, reflect.Slice:
		return rv.Pointer()
	}
	return 0
}

// EvaluateConfig statically evaluates root/backbone.config.mts (§4.2).
func EvaluateConfig(root string) (*EvalResult, error) {
	return EvaluateConfigOverlays(root, nil)
}

// EvaluateConfigOverlays is EvaluateConfig with editor buffer
// overlays (§22.3): modules present in overlays (keyed by absolute
// path) evaluate from the buffer bytes instead of disk.
func EvaluateConfigOverlays(root string, overlays map[string][]byte) (*EvalResult, error) {
	ev := &evaluator{
		root:      root,
		byPath:    map[string]*evalModule{},
		bySource:  map[string]*evalModule{},
		identity:  map[uintptr]string{},
		order:     map[uintptr][]string{},
		positions: map[uintptr]SrcPos{},
		overlays:  normalizeOverlays(overlays),
	}
	// Key the root by its real path (§4.3: resolution follows
	// symlinks; two specifiers resolving to the same real path are
	// the same module) so a self-import is a cycle, not a re-read.
	rootPath := filepath.Join(root, FileName)
	if real, err := filepath.EvalSymlinks(rootPath); err == nil {
		rootPath = real
	}
	mod, err := ev.loadModule(rootPath, displayPath(root, rootPath))
	if err != nil {
		return nil, err
	}
	def, ok := mod.exports["default"]
	if !ok {
		return nil, &evalError{id: "backbone/config/not-static", msg: "root module has no default export", file: FileName}
	}
	res := &EvalResult{
		Value: def, Modules: ev.modules, Identity: ev.identity,
		Order: ev.order, Positions: ev.positions,
	}
	if len(ev.missing) > 0 {
		// The value is still returned: lowering runs on it so
		// validation errors (for example directories modes)
		// report in the same pass instead of waiting a round.
		return res, &multiEvalError{errs: ev.missing}
	}
	return res, nil
}

func displayPath(root, realPath string) string {
	rel, err := filepath.Rel(canonicalPath(root), canonicalPath(realPath))
	if err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return sourceIDFor(root, realPath)
}

// canonicalPath resolves symlinks so a repo root reached through an
// alias (/tmp, /var/folders) still compares equal to a module's real
// path. Module resolution already identifies files by real path (§4.4).
func canonicalPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

func sourceIDFor(root, realPath string) string {
	realPath = canonicalPath(realPath)
	slash := filepath.ToSlash(realPath)
	if rel, ok := underNodeModules(slash); ok {
		return rel
	}
	rel, err := filepath.Rel(canonicalPath(root), realPath)
	if err == nil && !strings.HasPrefix(filepath.ToSlash(rel), "../") && rel != ".." {
		return filepath.ToSlash(rel)
	}
	return "outside:" + filepath.ToSlash(rel)
}

// underNodeModules returns npm:<name>@<version>/<subpath> when the path has
// a node_modules segment and a readable package.json names it (§4.4).
func underNodeModules(slashPath string) (string, bool) {
	parts := strings.Split(slashPath, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "node_modules" || i+1 >= len(parts) {
			continue
		}
		pkgDir := strings.Join(parts[:i+2], "/")
		if strings.HasPrefix(parts[i+1], "@") && i+2 < len(parts) {
			pkgDir = strings.Join(parts[:i+3], "/")
		}
		raw, err := os.ReadFile(filepath.FromSlash(pkgDir + "/package.json"))
		if err != nil {
			continue
		}
		var pj struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(raw, &pj) != nil || pj.Name == "" || pj.Version == "" {
			continue
		}
		sub := strings.TrimPrefix(slashPath, pkgDir+"/")
		return fmt.Sprintf("npm:%s@%s/%s", pj.Name, pj.Version, sub), true
	}
	return "", false
}

func (ev *evaluator) registerIdentity(v any, sourceBinding string) {
	k := identityKey(v)
	if k == 0 {
		return
	}
	// A value that already carries another module's source keeps
	// it: the binding that wrote the literal owns the identity
	// (§5.5), so re-exports never steal it.
	if prev, ok := ev.identity[k]; ok {
		prevSource, _, _ := strings.Cut(prev, "#")
		newSource, _, _ := strings.Cut(sourceBinding, "#")
		if prevSource != newSource {
			return
		}
	}
	ev.identity[k] = sourceBinding
}

func (ev *evaluator) registerOrder(v any, keys []string) {
	if k := identityKey(v); k != 0 {
		cp := append([]string(nil), keys...)
		ev.order[k] = cp
	}
}

func (ev *evaluator) orderOf(v any) []string {
	if k := identityKey(v); k != 0 {
		return ev.order[k]
	}
	return nil
}

func (ev *evaluator) loadModule(realPath, display string) (*evalModule, error) {
	if m, ok := ev.byPath[realPath]; ok {
		if m.evaluating {
			return nil, &evalError{id: "backbone/config/import-cycle", msg: "import cycle involving " + display, file: display}
		}
		return m, nil
	}
	raw, fromOverlay := ev.overlayBytes(realPath)
	var err error
	if !fromOverlay {
		raw, err = os.ReadFile(realPath)
	}
	if err != nil {
		return nil, &evalError{id: "backbone/config/import-not-found", msg: "cannot read " + display + ": " + err.Error(), file: display}
	}
	sum := sha256.Sum256(raw)
	sha := hex.EncodeToString(sum[:])
	sourceID := sourceIDFor(ev.root, realPath)
	// §4.4: two installs of the same package version at different
	// real paths are one module (the first in resolution order);
	// differing bytes stop the run.
	if prev, ok := ev.bySource[sourceID]; ok {
		if prev.info.SHA256 != sha {
			return nil, &evalError{id: "backbone/config/invalid", msg: "conflicting installs of " + sourceID + " at " + prev.info.Path + " and " + realPath, file: display}
		}
		if prev.evaluating {
			return nil, &evalError{id: "backbone/config/import-cycle", msg: "import cycle involving " + display, file: display}
		}
		ev.byPath[realPath] = prev
		return prev, nil
	}
	m := &evalModule{
		info: ModuleInfo{
			Source: sourceID,
			SHA256: sha,
			Path:   realPath,
		},
		bindings: map[string]any{},
	}
	m.evaluating = true
	ev.byPath[realPath] = m
	ev.bySource[sourceID] = m
	ev.modules = append(ev.modules, m.info)
	if e := ev.evalFile(m, raw, display); e != nil {
		return nil, e
	}
	m.evaluating = false
	return m, nil
}

// resolveSpecifier resolves one §4.3 specifier imported from fromDir.
func (ev *evaluator) resolveSpecifier(spec, fromDir string) (*evalModule, error) {
	var (
		realPath string
		found    bool
	)
	if strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == ".." {
		realPath, found = findWithExtensions(filepath.Join(fromDir, filepath.FromSlash(spec)))
	} else {
		realPath, found = ev.findPackage(spec, fromDir)
	}
	if !found {
		return nil, &evalError{id: "backbone/config/import-not-found", msg: "cannot resolve import " + strconv.Quote(spec)}
	}
	if realPath == "" { // cycle is reported by loadModule
		return nil, &evalError{id: "backbone/config/import-cycle", msg: "import cycle involving " + spec}
	}
	return ev.loadModule(realPath, displayPath(ev.root, realPath))
}

var configExtensions = []string{".mts", ".ts", ".mjs", ".js"}

func findWithExtensions(base string) (string, bool) {
	candidates := []string{base}
	for _, ext := range configExtensions {
		candidates = append(candidates, base+ext)
	}
	for _, ext := range configExtensions {
		candidates = append(candidates, filepath.Join(base, "index"+ext))
	}
	for _, c := range candidates {
		ext := strings.ToLower(filepath.Ext(c))
		if !contains(configExtensions, ext) {
			continue
		}
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			if real, err := filepath.EvalSymlinks(c); err == nil {
				return real, true
			}
			return filepath.Clean(c), true
		}
	}
	return "", false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// findPackage resolves a package specifier via node_modules ancestors (§4.3
// subset: package.json exports with conditions backbone/import/default, or
// main/subpath without exports).
func (ev *evaluator) findPackage(spec, fromDir string) (string, bool) {
	return findPackage(spec, fromDir)
}

func findPackage(spec, fromDir string) (string, bool) {
	name, subpath := splitPackageSpecifier(spec)
	dir := fromDir
	for {
		pkgDir := filepath.Join(dir, "node_modules", filepath.FromSlash(name))
		if info, err := os.Stat(filepath.Join(pkgDir, "package.json")); err == nil && !info.IsDir() {
			if real, ok := resolvePackageEntry(pkgDir, subpath); ok {
				return real, true
			}
			return "", false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func splitPackageSpecifier(spec string) (name, subpath string) {
	parts := strings.Split(spec, "/")
	if strings.HasPrefix(spec, "@") && len(parts) >= 2 {
		name = parts[0] + "/" + parts[1]
		if len(parts) > 2 {
			subpath = strings.Join(parts[2:], "/")
		}
		return name, subpath
	}
	name = parts[0]
	if len(parts) > 1 {
		subpath = strings.Join(parts[1:], "/")
	}
	return name, subpath
}

func resolvePackageEntry(pkgDir, subpath string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(pkgDir, "package.json"))
	if err != nil {
		return "", false
	}
	var pj struct {
		Main    string          `json:"main"`
		Exports json.RawMessage `json:"exports"`
	}
	if json.Unmarshal(raw, &pj) != nil {
		return "", false
	}
	if len(pj.Exports) > 0 {
		for _, target := range exportTargets(pj.Exports, subpath) {
			if real, ok := findWithExtensions(filepath.Join(pkgDir, filepath.FromSlash(target))); ok {
				return real, true
			}
		}
		return "", false
	}
	if subpath == "" {
		if pj.Main != "" {
			return findWithExtensions(filepath.Join(pkgDir, filepath.FromSlash(pj.Main)))
		}
		return findWithExtensions(filepath.Join(pkgDir, "index"))
	}
	return findWithExtensions(filepath.Join(pkgDir, filepath.FromSlash(subpath)))
}

// exportTargets reads an exports value (string, conditions
// object, subpath map, wildcard keys, or fallback array) and
// returns candidate targets in resolution order under the §4.3
// condition order backbone, import, default.
func exportTargets(raw json.RawMessage, subpath string) []string {
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		if subpath == "" {
			return []string{asString}
		}
		return nil
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		var out []string
		for _, item := range arr {
			out = append(out, exportTargets(item, subpath)...)
		}
		return out
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	key := "."
	if subpath != "" {
		key = "./" + subpath
	}
	if v, ok := obj[key]; ok {
		return exportTargets(v, "")
	}
	// Wildcard subpath keys ("./features/*"): longest prefix wins,
	// the captured middle substitutes into the target.
	best, bestMid := "", ""
	for k := range obj {
		i := strings.Index(k, "*")
		if i < 0 {
			continue
		}
		prefix, suffix := k[:i], k[i+1:]
		if strings.HasPrefix(key, prefix) && strings.HasSuffix(key, suffix) && len(key) >= len(prefix)+len(suffix) {
			if len(prefix) > len(best) {
				best, bestMid = k, key[len(prefix):len(key)-len(suffix)]
			}
		}
	}
	if best != "" {
		var out []string
		for _, t := range exportTargets(obj[best], "") {
			out = append(out, strings.Replace(t, "*", bestMid, 1))
		}
		return out
	}
	for _, cond := range []string{"backbone", "import", "default"} {
		if v, ok := obj[cond]; ok {
			return exportTargets(v, subpath)
		}
	}
	return nil
}
