// Command-line entry point for backbone (§16.2); see main.go for
// the process entry that calls Main.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lifecycle"
	"github.com/huseyinonalcom/hoc-backbone/internal/lsp"
	"github.com/huseyinonalcom/hoc-backbone/internal/mask"
	rootpkg "github.com/huseyinonalcom/hoc-backbone/internal/root"
	"github.com/huseyinonalcom/hoc-backbone/internal/schemaemit"
)

// Usage is the text printed for --help.
const Usage = `backbone — structural analysis for a repository (v0.0.1, Draft v3.12)

usage: backbone <command> [flags]

commands:
  check        Evaluate and write artifacts (§16.2)
  prep         Write generated outputs, then evaluate
  report       check, and write .backbone/reports/
  ir           Print the final IR as one line of canonical JSON
  ignore list  List ignore entries (§14.5)
  lsp          Language server over stdio (§22.3)
  schema       Regenerate schema/*.json from the Go types

common flags:
  --root <dir>         Repository root (§3.1)
  --no-housekeeping    Skip .gitignore and config creation (§3.5)
  --no-cache           Ignore caches (§23)
  --fail-on <level>    error (default) | warning | info (§15.7)

check, prep, report, ignore list:
  --severity <id>=<level|off>   Repeatable (§5.6)
  --format text|json            Default text (§22.1)
  --file <mask>  --node <idGlob>
  --show-suppressed

ignore list also: --rule <id>  --stale
`

// Main runs the CLI and returns the process exit code (§15.7).
func Main(args []string, stdout, stderr io.Writer, env []string, getwd func() (string, error)) int {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "backbone: error backbone/tool/usage: a command is required")
		fmt.Fprint(stderr, Usage)
		return 2
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(stdout, Usage)
		return 0
	}
	opts, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "backbone: error backbone/tool/usage: %s\n", err.Error())
		return 2
	}
	cwd, err := getwd()
	if err != nil {
		fmt.Fprintf(stderr, "backbone: error backbone/tool/io: %s\n", err.Error())
		return 2
	}
	if opts.command == "lsp" {
		r, err := rootpkg.Find(cwd, opts.root)
		if err != nil {
			fmt.Fprintf(stderr, "backbone: error backbone/tool/io: %s\n", err.Error())
			return 2
		}
		return lsp.Serve(r, opts.root != "", opts.noHousekeeping, env, os.Stdin, stdout)
	}
	if opts.command == "schema" {
		root := opts.root
		if root == "" {
			root = cwd
		}
		if err := schemaemit.Write(filepath.Join(root, "schema")); err != nil {
			fmt.Fprintf(stderr, "backbone: error backbone/tool/io: %s\n", err.Error())
			return 2
		}
		return 0
	}
	return lifecycle.Run(lifecycle.Request{
		Command:        opts.command,
		CWD:            cwd,
		ExplicitRoot:   opts.root,
		Env:            env,
		NoHousekeeping: opts.noHousekeeping,
		NoCache:        opts.noCache,
		FailOn:         opts.failOn,
		Stdout:         stdout,
		Stderr:         stderr,
		Severity:       opts.severity,
		Format:         opts.format,
		File:           opts.file,
		Node:           opts.node,
		Stale:          opts.stale,
		ShowSuppressed: opts.showSuppressed,
		Rule:           opts.rule,
	})
}

type options struct {
	command        string
	root           string
	noHousekeeping bool
	noCache        bool
	failOn         string
	format         string
	showSuppressed bool
	severity       []string
	file           string
	node           string
	rule           string
	stale          bool
}

func parse(args []string) (options, error) {
	var opt options
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "check", "prep", "report", "ir", "lsp", "schema":
		opt.command = cmd
	case "ignore":
		if len(rest) == 0 || rest[0] == "--" || strings.HasPrefix(rest[0], "-") {
			return opt, fmt.Errorf("usage: backbone ignore list")
		}
		if rest[0] != "list" {
			return opt, fmt.Errorf("unknown ignore subcommand %q", rest[0])
		}
		opt.command = "ignore"
		rest = rest[1:]
	default:
		return opt, fmt.Errorf("unknown command %q", cmd)
	}
	allowed := flagsFor(opt.command)
	seen := map[string]bool{}
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if a == "--" {
			return opt, fmt.Errorf("unexpected argument")
		}
		if !strings.HasPrefix(a, "--") {
			return opt, fmt.Errorf("unexpected argument %q", a)
		}
		name := strings.TrimPrefix(a, "--")
		val := ""
		if i := strings.IndexByte(name, '='); i >= 0 {
			val = name[i+1:]
			name = name[:i]
		}
		if !allowed[name] {
			return opt, fmt.Errorf("flag --%s is not valid for %s", name, opt.command)
		}
		takesValue := !boolFlag(name)
		if takesValue && val == "" {
			if i+1 >= len(rest) || strings.HasPrefix(rest[i+1], "--") {
				return opt, fmt.Errorf("--%s requires a value", name)
			}
			i++
			val = rest[i]
		}
		if !takesValue && val != "" {
			return opt, fmt.Errorf("--%s does not take a value", name)
		}
		repeatable := name == "severity"
		if seen[name] && !repeatable {
			return opt, fmt.Errorf("--%s repeated", name)
		}
		seen[name] = true
		switch name {
		case "root":
			opt.root = val
		case "no-housekeeping":
			opt.noHousekeeping = true
		case "no-cache":
			opt.noCache = true
		case "fail-on":
			switch val {
			case "error", "warning", "info":
				opt.failOn = val
			default:
				return opt, fmt.Errorf("--fail-on must be error, warning, or info")
			}
		case "format":
			switch val {
			case "text", "json":
				opt.format = val
			default:
				return opt, fmt.Errorf("--format must be text or json")
			}
		case "severity":
			if err := checkSeverity(val); err != nil {
				return opt, err
			}
			opt.severity = append(opt.severity, val)
		case "file":
			if _, err := mask.Compile(val); err != nil {
				return opt, fmt.Errorf("--file mask %q is invalid: %v", val, err)
			}
			opt.file = val
		case "node":
			opt.node = val
		case "rule":
			opt.rule = val
		case "show-suppressed":
			opt.showSuppressed = true
		case "stale":
			opt.stale = true
		case "stdio":
			// Accepted for LSP client compatibility; stdio is the
			// only transport.
		default:
			return opt, fmt.Errorf("flag --%s is not valid for %s", name, opt.command)
		}
	}
	return opt, nil
}

func flagsFor(command string) map[string]bool {
	m := map[string]bool{"root": true, "no-housekeeping": true}
	switch command {
	case "check", "prep", "report":
		add(m, "no-cache", "fail-on", "severity", "format", "file", "node", "show-suppressed")
	case "ignore":
		add(m, "no-cache", "fail-on", "severity", "format", "file", "node", "show-suppressed", "rule", "stale")
	case "ir":
		add(m, "no-cache", "fail-on")
	case "lsp":
		// Housekeeping flags only, plus root. --stdio is appended by
		// vscode-languageclient; the server always speaks stdio, so
		// it is accepted and ignored.
		add(m, "stdio")
	}
	return m
}

func add(m map[string]bool, names ...string) {
	for _, n := range names {
		m[n] = true
	}
}

func boolFlag(name string) bool {
	switch name {
	case "no-housekeeping", "no-cache", "show-suppressed", "stale", "stdio":
		return true
	default:
		return false
	}
}

func checkSeverity(spec string) error {
	id, level, ok := strings.Cut(spec, "=")
	if !ok || id == "" || level == "" {
		return fmt.Errorf("--severity must be <ruleId>=<error|warning|info|off>")
	}
	switch level {
	case "error", "warning", "info", "off":
	default:
		return fmt.Errorf("--severity level must be error, warning, info, or off")
	}
	// Restricted ids are rejected by the lifecycle run, which owns the
	// §15.2 tool-error artifacts (evaluation.json, cleanup).
	return nil
}
