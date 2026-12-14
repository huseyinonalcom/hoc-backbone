// Command backbone-adapter-go is the Go language adapter skeleton (§6.4).
// It implements --describe. Harvest is a stub: real harvesting must use
// go/packages, go/ast, and go/types, not a generic parser (§6.4, §6.6).
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const adapterVersion = "0.0.0-starter"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--describe" {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(describe()); err != nil {
			fmt.Fprintf(stderr, "backbone-adapter-go: %s\n", err.Error())
			return 1
		}
		return 0
	}
	if len(args) == 1 && args[0] == "harvest" {
		fmt.Fprintln(stderr, "backbone-adapter-go: TODO(§6.5): harvest is not implemented")
		return 1
	}
	fmt.Fprintln(stderr, "usage: backbone-adapter-go --describe | harvest")
	return 2
}

func describe() DescribeInfo {
	return DescribeInfo{
		Adapter:        "backbone-adapter-go",
		AdapterVersion: adapterVersion,
		Protocol:       1,
		Language:       "go",
		Toolchain:      goToolchain(),
	}
}

func goToolchain() *Toolchain {
	out, err := exec.Command("go", "version").Output()
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(out))
	if len(fields) < 3 || !strings.HasPrefix(fields[2], "go") {
		return nil
	}
	return &Toolchain{Name: "go", Version: fields[2]}
}
