// Command schemaemit regenerates schema/*.json (and the copy in
// npm/hoc-backbone/schema/) from the Go types. Developer tool only; it
// is not shipped with the extension.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/frontend/schema"
)

func main() {
	root := ""
	for i := 1; i < len(os.Args); i++ {
		a := os.Args[i]
		rest, ok := strings.CutPrefix(a, "--")
		name, val, _ := strings.Cut(rest, "=")
		switch {
		case !ok:
			fmt.Fprintln(os.Stderr, "schemaemit: unexpected argument", a)
			os.Exit(2)
		case name == "root":
			if strings.Contains(a, "=") {
				root = val
			} else if i+1 < len(os.Args) {
				i++
				root = os.Args[i]
			} else {
				fmt.Fprintln(os.Stderr, "schemaemit: --root requires a value")
				os.Exit(2)
			}
		default:
			fmt.Fprintln(os.Stderr, "schemaemit: unknown flag", a)
			os.Exit(2)
		}
	}
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, "schemaemit:", err)
			os.Exit(1)
		}
		root = cwd
	}
	if err := write(filepath.Join(root, "schema")); err != nil {
		fmt.Fprintln(os.Stderr, "schemaemit:", err)
		os.Exit(1)
	}
	npmDir := filepath.Join(root, "npm", "hoc-backbone", "schema")
	if st, err := os.Stat(npmDir); err == nil && st.IsDir() {
		if err := write(npmDir); err != nil {
			fmt.Fprintln(os.Stderr, "schemaemit:", err)
			os.Exit(1)
		}
	}
}

// write regenerates every schema file into dir.
func write(dir string) error {
	files, err := schema.Generate()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
