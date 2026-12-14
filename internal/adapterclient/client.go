package adapterclient

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hoc/backbone/internal/stub"
)

// Locate returns the adapter executable for lang and the locations tried (§6.4).
// Order: BACKBONE_ADAPTER_<LANG>, then adapters/backbone-adapter-<lang> beside
// the kernel executable, then PATH.
func Locate(lang, kernelExe string, env []string) (string, []string) {
	key := "BACKBONE_ADAPTER_" + strings.ToUpper(lang)
	var tried []string
	if v := getenv(env, key); v != "" {
		tried = append(tried, v)
		if isFile(v) {
			return v, tried
		}
	}
	if kernelExe != "" {
		cand := filepath.Join(filepath.Dir(kernelExe), "backbone-adapter-"+lang)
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
		cand := filepath.Join(dir, "backbone-adapter-"+lang)
		tried = append(tried, cand)
		if isFile(cand) {
			return cand, tried
		}
	}
	return "", tried
}

// Harvest runs one adapter request.
//
// TODO(§6.5): write the request to stdin, read NDJSON until end, enforce
// record order, and map violations to backbone/adapter/crash (§6.4).
// TODO(§23): cache file records per unit; never cache overlays.
func Harvest(exe string, req HarvestRequest) ([]HarvestRecord, error) {
	return nil, stub.TODO("§6.5", "adapter harvest")
}

// Parse runs the TS parse operation for config modules.
//
// TODO(§4.2): accept only the A.6 syntax-tree subset.
func Parse(exe string, req ParseRequest) ([]ParseRecord, error) {
	return nil, stub.TODO("§6.5", "adapter parse")
}

// Describe runs `<exe> --describe` and decodes the object.
func DescribeAdapter(exe string) (*Describe, error) {
	cmd := exec.Command(exe, "--describe")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return DecodeDescribe(out)
}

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
