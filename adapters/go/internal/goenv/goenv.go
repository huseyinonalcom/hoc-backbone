package goenv

import (
	"os"
	"path/filepath"
	"strings"
)

// Build is the go command environment for loading packages under root.
func Build(root string) []string {
	// Fixed build context: linux/amd64, cgo off, no build tags.
	goos := "linux"
	goarch := "amd64"
	cgo := "0"
	env := []string{}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GOOS", "GOARCH", "CGO_ENABLED", "GOWORK", "GOFLAGS":
			continue
		}
		env = append(env, kv)
	}
	gowork := "off"
	if _, err := os.Stat(filepath.Join(root, "go.work")); err == nil {
		gowork = filepath.Join(root, "go.work")
	}
	flags := "-mod=readonly"
	env = append(env,
		"GOOS="+goos,
		"GOARCH="+goarch,
		"CGO_ENABLED="+cgo,
		"GOWORK="+gowork,
		"GOFLAGS="+flags,
		"GOPROXY=off",
	)
	return env
}
