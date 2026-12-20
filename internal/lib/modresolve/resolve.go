// Package modresolve resolves config module specifiers the way the
// config evaluator does: relative paths with the config extensions, and
// packages via node_modules ancestors (package.json exports with
// conditions backbone/import/default, or main/subpath without exports).
package modresolve

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Resolve returns the real path spec names when imported from fromDir.
func Resolve(spec, fromDir string) (string, bool) {
	if strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == ".." {
		return findWithExtensions(filepath.Join(fromDir, filepath.FromSlash(spec)))
	}
	return findPackage(spec, fromDir)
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
// returns candidate targets in resolution order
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
