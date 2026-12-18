// Package hooks is the §19 hook runner. Control lines on stdout are parsed
// here; starting processes is not implemented.
package hooks

import (
	"encoding/json"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/stub"
)

// Kind classifies one stdout line (§19.4).
type Kind int

const (
	// KindLog is ordinary stdout, written to the hook log.
	KindLog Kind = iota
	// KindControl is a backbone: line.
	KindControl
)

// Line is one parsed stdout line.
type Line struct {
	Kind         Kind
	Verb         string
	Args         map[string]string
	JSON         json.RawMessage
	TokenMissing bool
	Malformed    bool
	Text         string
}

// Parse classifies a stdout line. A trailing CR is ignored (§19.4).
// A missing token is TokenMissing (backbone/hook/token-invalid). Any other
// structural problem on a line that has a token is Malformed
// (backbone/hook/control-malformed).
func Parse(text string) Line {
	text = strings.TrimSuffix(text, "\r")
	if !strings.HasPrefix(text, "backbone:") {
		return Line{Kind: KindLog, Text: text}
	}
	rest := strings.TrimPrefix(text, "backbone:")
	line := Line{Kind: KindControl, Text: text, Args: map[string]string{}}
	if rest == "" || strings.HasPrefix(rest, " ") {
		line.TokenMissing = true
		line.Malformed = true
		return line
	}
	verb, rest := cut(rest)
	line.Verb = verb
	for rest != "" {
		if strings.HasPrefix(rest, "{") {
			line.JSON = json.RawMessage(rest)
			rest = ""
			break
		}
		field, next := cut(rest)
		rest = next
		key, val, ok := strings.Cut(field, "=")
		if !ok || !argKey(key) || val == "" || strings.ContainsAny(val, " {") {
			line.Malformed = true
			continue
		}
		if _, dup := line.Args[key]; dup {
			line.Malformed = true
			continue
		}
		line.Args[key] = val
	}
	token := line.Args["token"]
	if token == "" {
		line.TokenMissing = true
		return line
	}
	if !knownVerb(verb) {
		line.Malformed = true
	}
	switch verb {
	case "wait":
		if line.JSON != nil {
			line.Malformed = true
		}
		for k := range line.Args {
			if k != "token" && k != "timeout" {
				line.Malformed = true
			}
		}
		if t, ok := line.Args["timeout"]; ok && !timeoutOK(t) {
			line.Malformed = true
		}
	case "continue":
		if line.JSON != nil || len(line.Args) != 1 {
			line.Malformed = true
		}
	case "tagIR", "result":
		for k := range line.Args {
			if k != "token" {
				line.Malformed = true
			}
		}
		if !jsonObject(line.JSON) {
			line.Malformed = true
		}
	default:
		line.Malformed = true
	}
	return line
}

// Run executes configured hooks.
//
// TODO(§19.3): start every hook in parallel with an empty stdin.
// TODO(§19.4): fresh 128-bit token, BACKBONE_* environment, log lines.
// TODO(§19.5): wait, continue, timeout, onTimeout fail versus warn-and-continue.
// TODO(§19.6): merge tagIR values per namespace.
// TODO(§19.10): stat snapshot for files-changed.
func Run(names []string) error {
	return stub.TODO("§19", "hook execution")
}

func cut(s string) (string, string) {
	i := strings.IndexByte(s, ' ')
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i+1:]
}

func knownVerb(v string) bool {
	switch v {
	case "wait", "continue", "tagIR", "result":
		return true
	default:
		return false
	}
}

func argKey(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

func timeoutOK(s string) bool {
	dot := false
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '.' {
			if dot || i == 0 || i == len(s)-1 {
				return false
			}
			dot = true
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func jsonObject(raw json.RawMessage) bool {
	if len(raw) == 0 || raw[0] != '{' {
		return false
	}
	var v any
	return json.Unmarshal(raw, &v) == nil
}
