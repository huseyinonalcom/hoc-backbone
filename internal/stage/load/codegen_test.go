package load

import (
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

// A generator's unfilled predicate is lowered like its
// where (node type references expand) and needs fill markers.
func TestLowerGeneratorUnfilled(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, config.FileName, `const nodeTypes = { Fn: { type: "Functionality" } };
export default {
  nodeTypes,
  codegen: { generators: [{
    id: "docs", template: "t.md", output: "o.md",
    fill: { start: "<!-- {{key}} -->", end: "<!-- /{{key}} -->" },
    unfilled: { allOf: [
      { operand: "fill.content", op: "matches", value: { regex: "TODO" } },
      { operand: "node.type", op: "equals", value: nodeTypes.Fn },
    ] },
  }] },
};
`)
	l, err := lower(root)
	if err != nil {
		t.Fatal(err)
	}
	u := l.Config.Codegen.Generators[0].Unfilled
	if u == nil || len(u.AllOf) != 2 {
		t.Fatalf("unfilled = %+v, want two allOf terms", u)
	}
	if got := strings.TrimSpace(string(u.AllOf[1].Value)); got != `"Fn"` {
		t.Fatalf("node type reference lowered to %s, want \"Fn\"", got)
	}

	writeFile(t, root, config.FileName, `export default {
  codegen: { generators: [{
    id: "docs", template: "t.md", output: "o.md",
    unfilled: { operand: "fill.content", op: "matches", value: { regex: "TODO" } },
  }] },
};
`)
	if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/generator-invalid" {
		t.Fatalf("unfilled without fill: err = %v, want generator-invalid", err)
	}
}

func TestLowerGeneratorTemplatePath(t *testing.T) {
	root := t.TempDir()
	for _, tmpl := range []string{"../t.md", "/abs/t.md", "C:/t.md", "a/../t.md", `a\\t.md`, "backbone.config.mts"} {
		writeFile(t, root, config.FileName, `export default { codegen: { generators: [{ id: "docs", template: "`+tmpl+`", output: "o.md" }] } };`)
		if _, err := lower(root); err == nil || toolErrID(err) != "backbone/config/generator-invalid" {
			t.Errorf("template %q: err = %v, want generator-invalid", tmpl, err)
		}
	}
}
