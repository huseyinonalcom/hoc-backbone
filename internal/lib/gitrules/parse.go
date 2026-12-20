// Package gitrules parses .gitignore files.
package gitrules

import (
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/gitrule"
)

// Parse returns the rules of one .gitignore file in baseDir (a
// repo-relative slash dir, "" for the root). It supports the gitignore(5)
// subset Backbone documents: `!` negation, leading `/` anchoring,
// trailing `/` directory-only, and `**` segments.
func Parse(baseDir, data string) []gitrule.Rule {
	var out []gitrule.Rule
	for _, line := range strings.Split(data, "\n") {
		if r, ok := parseLine(baseDir, strings.TrimSuffix(line, "\r")); ok {
			out = append(out, r)
		}
	}
	return out
}

func parseLine(baseDir, line string) (gitrule.Rule, bool) {
	if line == "" || strings.HasPrefix(line, "#") {
		return gitrule.Rule{}, false
	}
	// Trailing spaces are stripped unless escaped with backslash.
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, "\\ ") {
		line = strings.TrimSuffix(line, " ")
	}
	line = strings.ReplaceAll(line, `\ `, " ")
	line = strings.ReplaceAll(line, `\#`, "#")
	r := gitrule.Rule{BaseDir: baseDir}
	if strings.HasPrefix(line, "!") {
		r.Negate = true
		line = line[1:]
	} else if strings.HasPrefix(line, `\!`) {
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		r.DirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	if strings.HasPrefix(line, "/") {
		r.Anchored = true
		line = line[1:]
	} else if strings.Contains(line[:max(0, len(line)-1)], "/") {
		// A slash anywhere but the end anchors the pattern.
		r.Anchored = true
	}
	if line == "" {
		return gitrule.Rule{}, false
	}
	r.Pattern = norm.NFC.String(line)
	return r, true
}
