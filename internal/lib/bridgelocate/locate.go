// Package bridgelocate finds the adapter-bridge executable.
package bridgelocate

import (
	"os"
	"path/filepath"
	"strings"
)

// Locate returns the adapter-bridge executable and the
// locations tried. The kernel talks only to the bridge; the
// bridge routes each request to a payload by language. Order:
// the absolute path in BACKBONE_ADAPTER_BRIDGE, then
// adapter-bridge beside the kernel executable, then
// adapter-bridge on PATH (PATHEXT extensions on Windows).
func Locate(kernelExe string, env []string) (string, []string) {
	var tried []string
	if v := getenv(env, "BACKBONE_ADAPTER_BRIDGE"); v != "" {
		tried = append(tried, v)
		if filepath.IsAbs(v) && isFile(v) {
			return v, tried
		}
	}
	name := bridgeExeName()
	if kernelExe != "" {
		cand := filepath.Join(filepath.Dir(kernelExe), name)
		tried = append(tried, cand)
		if isFile(cand) {
			return cand, tried
		}
	}
	pathEnv := getenv(env, "PATH")
	if pathEnv == "" {
		pathEnv = os.Getenv("PATH")
	}
	for _, dir := range strings.Split(pathEnv, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		for _, cand := range pathCandidates(dir, env) {
			tried = append(tried, cand)
			if isFile(cand) {
				return cand, tried
			}
		}
	}
	return "", tried
}

func bridgeExeName() string {
	name := "adapter-bridge"
	if isWindows() {
		name += ".exe"
	}
	return name
}

func pathCandidates(dir string, env []string) []string {
	base := filepath.Join(dir, "adapter-bridge")
	if !isWindows() {
		return []string{base}
	}
	exts := pathext(env)
	out := []string{base + ".exe"}
	for _, ext := range exts {
		if strings.EqualFold(ext, ".exe") {
			continue
		}
		out = append(out, base+ext)
	}
	out = append(out, base)
	return out
}

func pathext(env []string) []string {
	v := getenv(env, "PATHEXT")
	if v == "" {
		v = os.Getenv("PATHEXT")
	}
	if v == "" {
		return []string{".COM", ".EXE", ".BAT", ".CMD"}
	}
	return strings.Split(v, ";")
}

func isWindows() bool { return filepath.Separator == '\\' }

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func getenv(env []string, key string) string {
	prefix := key + "="
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			return strings.TrimPrefix(e, prefix)
		}
	}
	return ""
}
