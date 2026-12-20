package load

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

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/modresolve"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

// This file is the static evaluator (subset) plus module
// resolution. The kernel parses config files itself (lex.go,
// parse.go); language adapters are never involved in config
// evaluation. The accepted language covers the constructs
// lists; anything else is backbone/config/not-static.

// EvalResult is the evaluated root config plus provenance.
type EvalResult struct {
	Value     any // plain JSON-ish value of the root default export
	Modules   []config.ModuleInfo
	Identity  map[uintptr]string   // object identity -> "<source>#<binding>"
	Order     map[uintptr][]string // object identity -> declaration key order
	Positions map[uintptr]SrcPos   // object/array identity -> literal start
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

// evalError is a static-evaluation failure with an id.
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
	modules   []config.ModuleInfo
	identity  map[uintptr]string
	order     map[uintptr][]string
	positions map[uintptr]SrcPos
	// missing collects failed property accesses and unbound
	// names in evaluation order; evaluation continues with the
	// sentinel so every missing reference is reported at once.
	missing []*evalError
	// overlays holds editor buffer contents by cleaned absolute
	// path (and symlink-resolved alias) for modules whose on-disk
	// bytes are stale; loadModule prefers them over disk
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
	info       config.ModuleInfo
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

// evaluateConfig statically evaluates root/backbone.config.mts.
func evaluateConfig(root string) (*EvalResult, error) {
	return evaluateConfigOverlays(root, nil)
}

// evaluateConfigOverlays is evaluateConfig with editor buffer
// overlays: modules present in overlays (keyed by absolute
// path) evaluate from the buffer bytes instead of disk.
func evaluateConfigOverlays(root string, overlays map[string][]byte) (*EvalResult, error) {
	ev := &evaluator{
		root:      root,
		byPath:    map[string]*evalModule{},
		bySource:  map[string]*evalModule{},
		identity:  map[uintptr]string{},
		order:     map[uintptr][]string{},
		positions: map[uintptr]SrcPos{},
		overlays:  normalizeOverlays(overlays),
	}
	// Key the root by its real path (resolution follows
	// symlinks; two specifiers resolving to the same real path are
	// the same module) so a self-import is a cycle, not a re-read.
	rootPath := filepath.Join(root, config.FileName)
	if real, err := filepath.EvalSymlinks(rootPath); err == nil {
		rootPath = real
	}
	mod, err := ev.loadModule(rootPath, displayPath(root, rootPath))
	if err != nil {
		return nil, err
	}
	def, ok := mod.exports["default"]
	if !ok {
		return nil, &evalError{id: "backbone/config/not-static", msg: "root module has no default export", file: config.FileName}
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
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return sourceIDFor(root, realPath)
}

// canonicalPath resolves symlinks so a repo root reached through an
// alias (/tmp, /var/folders) still compares equal to a module's real
// path. Module resolution already identifies files by real path.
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
// a node_modules segment and a readable package.json names it.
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
	// it: the binding that wrote the literal owns the identity,
	// so re-exports never steal it.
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
	// Two installs of the same package version at different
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
		info: config.ModuleInfo{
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

// resolveSpecifier resolves one specifier imported from fromDir.
func (ev *evaluator) resolveSpecifier(spec, fromDir string) (*evalModule, error) {
	var (
		realPath string
		found    bool
	)
	realPath, found = modresolve.Resolve(spec, fromDir)
	if !found {
		return nil, &evalError{id: "backbone/config/import-not-found", msg: "cannot resolve import " + strconv.Quote(spec)}
	}
	if realPath == "" { // cycle is reported by loadModule
		return nil, &evalError{id: "backbone/config/import-cycle", msg: "import cycle involving " + spec}
	}
	return ev.loadModule(realPath, displayPath(ev.root, realPath))
}
