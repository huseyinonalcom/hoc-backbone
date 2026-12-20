package watch

import (
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/tmplparse"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/tmplpattern"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/watchset"
)

// Watch lists the files cfg's generators read. Generators whose output
// path does not parse are skipped; the full run reports them.
func Watch(cfg *config.Config) *watchset.Set {
	w := &watchset.Set{Exact: map[string]bool{}}
	if cfg == nil || cfg.Codegen == nil {
		return w
	}
	var global *config.TokenShape
	if cfg.Codegen.GlobalConfig != nil {
		global = cfg.Codegen.GlobalConfig.TokenShape
	}
	globs := map[string]bool{}
	for i := range cfg.Codegen.Generators {
		g := &cfg.Codegen.Generators[i]
		if g.Template != "" {
			w.Exact[g.Template] = true
			globs[g.Template] = true
		}
		shape := g.TokenShape
		if shape == nil {
			shape = global
		}
		nodes, err := tmplparse.Parse(g.Output, shape, g.Tokens, false)
		if err != nil {
			continue
		}
		re, prefix, tagged := tmplpattern.Pattern(nodes)
		if !tagged {
			w.Exact[g.Output] = true
			globs[g.Output] = true
			continue
		}
		w.Patterns = append(w.Patterns, re)
		if prefix == "" {
			globs["**"] = true
		} else {
			globs[prefix+"/**"] = true
		}
	}
	for g := range globs {
		w.Globs = append(w.Globs, g)
	}
	sort.Strings(w.Globs)
	return w
}
