// Package gitwalk walks a directory while honouring .gitignore.
package gitwalk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitignored"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitrules"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/gitrule"
)

// Walk calls fn with the repo-relative slash path of every regular file
// under baseRel (a repo-relative slash dir, "" or "." for the root) that
// no .gitignore between root and the file ignores. Directories named in
// skip are not entered. A missing baseRel walks nothing.
func Walk(root, baseRel string, skip map[string]bool, fn func(rel string) error) error {
	baseRel = strings.Trim(baseRel, "/")
	if baseRel == "." {
		baseRel = ""
	}
	var rules []gitrule.Rule
	load := func(dirRel string) int {
		mark := len(rules)
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dirRel), ".gitignore")); err == nil {
			rules = append(rules, gitrules.Parse(dirRel, string(data))...)
		}
		return mark
	}
	// Ancestors of the base contribute their .gitignore; an ignored or
	// skipped ancestor hides the whole base.
	load("")
	if baseRel != "" {
		segs := strings.Split(baseRel, "/")
		for i := range segs {
			dirRel := strings.Join(segs[:i+1], "/")
			if skip[segs[i]] || gitignored.Ignored(rules, dirRel, true) {
				return nil
			}
			if i < len(segs)-1 {
				load(dirRel)
			}
		}
	}
	type frame struct {
		rel  string
		mark int
	}
	var stack []frame
	base := filepath.Join(root, filepath.FromSlash(baseRel))
	return filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			rel = ""
		}
		for len(stack) > 0 && !within(rel, stack[len(stack)-1].rel) {
			rules = rules[:stack[len(stack)-1].mark]
			stack = stack[:len(stack)-1]
		}
		if d.IsDir() {
			if p != base && (skip[d.Name()] || gitignored.Ignored(rules, rel, true)) {
				return filepath.SkipDir
			}
			if rel != "" {
				stack = append(stack, frame{rel: rel, mark: load(rel)})
			}
			return nil
		}
		if !d.Type().IsRegular() || gitignored.Ignored(rules, rel, false) {
			return nil
		}
		return fn(rel)
	})
}

func within(rel, dir string) bool {
	return strings.HasPrefix(rel, dir+"/")
}
