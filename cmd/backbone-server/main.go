// Command backbone-server is the language-server payload bundled
// with the Backbone editor extension. It is not a user CLI: the
// extension launches it directly and it speaks LSP over stdio.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/frontend/lsp"
	rootpkg "github.com/huseyinonalcom/hoc-backbone/internal/lib/root"
)

type options struct {
	root           string
	explicitRoot   bool
	noHousekeeping bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Environ(), os.Getwd))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, env []string, getwd func() (string, error)) int {
	opts, err := parse(args)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}
	cwd, err := getwd()
	if err != nil {
		fmt.Fprintln(stderr, "backbone-server: cannot determine working directory:", err)
		return 2
	}
	root, err := rootpkg.Find(cwd, opts.root)
	if err != nil {
		fmt.Fprintln(stderr, "backbone-server:", err)
		return 2
	}
	return lsp.Serve(root, opts.explicitRoot, opts.noHousekeeping, env, stdin, stdout)
}

func parse(args []string) (options, error) {
	var opt options
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, ok := strings.CutPrefix(a, "--")
		if !ok {
			return opt, fmt.Errorf("backbone-server: unexpected argument %q (the server takes no command)", a)
		}
		val := ""
		if i := strings.IndexByte(name, '='); i >= 0 {
			val, name = name[i+1:], name[:i]
		}
		switch name {
		case "root":
			if opt.explicitRoot {
				return opt, fmt.Errorf("backbone-server: --root repeated")
			}
			if !strings.Contains(a, "=") {
				if i+1 >= len(args) {
					return opt, fmt.Errorf("backbone-server: --root requires a value")
				}
				i++
				val = args[i]
			}
			if val == "" {
				return opt, fmt.Errorf("backbone-server: --root requires a value")
			}
			opt.root, opt.explicitRoot = val, true
		case "no-housekeeping":
			if strings.Contains(a, "=") {
				return opt, fmt.Errorf("backbone-server: --no-housekeeping does not take a value")
			}
			opt.noHousekeeping = true
		case "stdio":
			// Accepted for LSP client compatibility; stdio is the
			// only transport and the default.
			if strings.Contains(a, "=") {
				return opt, fmt.Errorf("backbone-server: --stdio does not take a value")
			}
		default:
			return opt, fmt.Errorf("backbone-server: unknown flag --%s", name)
		}
	}
	return opt, nil
}
