package watch

import (
	"slices"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/watchmatch"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

func TestWatch(t *testing.T) {
	cfg := &config.Config{Codegen: &config.Codegen{
		GlobalConfig: &config.CodegenGlobal{TokenShape: &config.TokenShape{Start: "{{", End: "}}"}},
		Generators: []config.Generator{
			{ID: "docs", Template: "docs/templates/f.md", Output: "docs/f/{{feature}}/{{node.props.ID}}.md",
				Tokens: map[string]config.Token{"feature": {Path: "node.props.Feature"}}},
			{ID: "index", Template: "docs/templates/i.md", Output: "docs/index.md"},
			{ID: "root", Template: "t.txt", Output: "{{node.props.ID}}.txt"},
		},
	}}
	w := Watch(cfg)
	want := []string{"**", "docs/f/**", "docs/index.md", "docs/templates/f.md", "docs/templates/i.md", "t.txt"}
	if !slices.Equal(w.Globs, want) {
		t.Fatalf("globs = %v, want %v", w.Globs, want)
	}
	for rel, has := range map[string]bool{
		"docs/templates/f.md":   true,
		"docs/f/auth/login.md":  true,
		"docs/index.md":         true,
		"x.txt":                 true,
		"docs/f/auth/login.txt": true,
		"src/a.go":              false,
		".backbone/x.txt":       false,
	} {
		if got := watchmatch.Match(w, rel); got != has {
			t.Errorf("Has(%q) = %v, want %v", rel, got, has)
		}
	}
	if watchmatch.Match(Watch(nil), "a") {
		t.Error("empty watch has a path")
	}
}
