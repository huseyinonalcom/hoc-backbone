// Command backbone-internal is the internal one-shot runner used by
// the GitHub Action and the conformance harness. It is not
// shipped in the editor extension or any release archive, and it is
// not a supported user CLI; users interact through the extension.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/mask"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/root"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/toolerror"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/exitcode"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/check"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/languages"
)

const Usage = `backbone-internal — internal one-shot runner (not a user CLI)

usage: backbone-internal <--check|--report|--ir|--ignore-list|--languages> [flags]

modes:
  --check        Evaluate and write artifacts
  --report       --check, and write .backbone/reports/
  --ir           Print the final IR as one line of canonical JSON
  --ignore-list  List ignore entries
  --languages    Print the languages the configuration scans, one per
                 line; writes nothing

common flags:
  --root <dir>         Repository root
  --no-housekeeping    Skip .gitignore and config creation
  --no-cache           Ignore caches
  --fail-on <level>    error (default) | warning | info

--check, --report, --ignore-list:
  --severity <id>=<level|off>   Repeatable
  --format text|json            Default text
  --file <mask>  --node <idGlob>
  --show-suppressed

--ignore-list also: --rule <id>  --stale
`

func main() {
	os.Exit(Main(os.Args[1:], os.Stdout, os.Stderr, os.Environ(), os.Getwd))
}

// Main runs one internal mode and returns the process exit code.
func Main(args []string, stdout, stderr io.Writer, env []string, getwd func() (string, error)) int {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "backbone-internal: error backbone/tool/usage: a mode is required")
		fmt.Fprint(stderr, Usage)
		return 2
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(stdout, Usage)
		return 0
	}
	opts, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "backbone-internal: error backbone/tool/usage: %s\n", err.Error())
		return 2
	}
	cwd, err := getwd()
	if err != nil {
		fmt.Fprintf(stderr, "backbone-internal: error backbone/tool/io: %s\n", err.Error())
		return 2
	}
	if opts.command == "languages" {
		return printLanguages(cwd, opts.root, stdout, stderr)
	}
	return check.Run(check.Request{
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
	case "--check":
		opt.command = "check"
	case "--report":
		opt.command = "report"
	case "--ir":
		opt.command = "ir"
	case "--ignore-list":
		opt.command = "ignore"
	case "--languages":
		opt.command = "languages"
	default:
		return opt, fmt.Errorf("unknown mode %q (want --check, --report, --ir, --ignore-list or --languages)", cmd)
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
		default:
			return opt, fmt.Errorf("flag --%s is not valid for %s", name, opt.command)
		}
	}
	return opt, nil
}

func flagsFor(command string) map[string]bool {
	if command == "languages" {
		return map[string]bool{"root": true}
	}
	m := map[string]bool{"root": true, "no-housekeeping": true}
	switch command {
	case "check", "report":
		add(m, "no-cache", "fail-on", "severity", "format", "file", "node", "show-suppressed")
	case "ignore":
		add(m, "no-cache", "fail-on", "severity", "format", "file", "node", "show-suppressed", "rule", "stale")
	case "ir":
		add(m, "no-cache", "fail-on")
	}
	return m
}

func printLanguages(cwd, explicitRoot string, stdout, stderr io.Writer) int {
	dir, err := root.Find(cwd, explicitRoot)
	if err != nil {
		fmt.Fprintln(stderr, toolerror.Format(&diagnostics.ToolError{ID: "backbone/tool/io", Message: err.Error()}))
		return exitcode.ToolError
	}
	langs, terr := languages.Languages(dir)
	if terr != nil {
		fmt.Fprintln(stderr, toolerror.Format(terr))
		return exitcode.ToolError
	}
	for _, l := range langs {
		fmt.Fprintln(stdout, l)
	}
	return 0
}

func add(m map[string]bool, names ...string) {
	for _, n := range names {
		m[n] = true
	}
}

func boolFlag(name string) bool {
	switch name {
	case "no-housekeeping", "no-cache", "show-suppressed", "stale":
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
	// tool-error artifacts (evaluation.json, cleanup).
	return nil
}
