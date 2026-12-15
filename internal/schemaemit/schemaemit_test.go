package schemaemit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSchemasFresh pins the committed schema/*.json files to the Go
// types: regenerate with `backbone schema` after changing a type.
// The backbone npm package ships byte-identical copies under
// npm/backbone/schema (Appendix A).
func TestSchemasFresh(t *testing.T) {
	files, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range Files {
		committed, err := os.ReadFile(filepath.Join("..", "..", "schema", name))
		if err != nil {
			t.Fatalf("%s: %v (run `backbone schema`)", name, err)
		}
		if string(committed) != string(files[name]) {
			t.Errorf("%s is stale; run `backbone schema` and commit the result", name)
		}
		pkg, err := os.ReadFile(filepath.Join("..", "..", "npm", "backbone", "schema", name))
		if err != nil {
			t.Fatalf("npm copy %s: %v (run `backbone schema` and copy schema/ into npm/backbone/schema)", name, err)
		}
		if string(pkg) != string(files[name]) {
			t.Errorf("npm/backbone/schema/%s is stale; copy the regenerated schema", name)
		}
	}
}

type schemaDoc struct {
	Defs map[string]map[string]any `json:"$defs"`
}

func loadDefs(t *testing.T, files map[string][]byte, name string) map[string]map[string]any {
	t.Helper()
	var doc schemaDoc
	if err := json.Unmarshal(files[name], &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Defs
}

func prop(t *testing.T, defs map[string]map[string]any, def, name string) map[string]any {
	t.Helper()
	d, ok := defs[def]
	if !ok {
		t.Fatalf("missing $defs.%s", def)
	}
	props, _ := d["properties"].(map[string]any)
	p, ok := props[name].(map[string]any)
	if !ok {
		t.Fatalf("%s.%s missing or not an object schema", def, name)
	}
	return p
}

// Appendix A fidelity pins: consts, enums, tuples, nullability,
// closed objects, and the discriminated record unions must survive
// generation (TestSchemasFresh alone would happily pin a regression).
func TestSchemaFidelityAppendixA(t *testing.T) {
	files, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	irDefs := loadDefs(t, files, "ir.schema.json")
	if got := prop(t, irDefs, "IR", "irVersion")["const"]; got != "1.0" {
		t.Errorf("IR.irVersion const = %v, want 1.0", got)
	}
	if _, closed := irDefs["Node"]["additionalProperties"]; !closed {
		t.Error("IR Node def must be closed (additionalProperties)")
	}
	rng := prop(t, irDefs, "Range", "start")
	if _, ok := rng["prefixItems"]; !ok {
		t.Errorf("Range.start must be a Pos tuple (prefixItems), got %v", rng)
	}
	if got := prop(t, irDefs, "FileEntry", "skipped")["const"]; got != "build-constraints" {
		t.Errorf("FileEntry.skipped const = %v", got)
	}

	cfgDefs := loadDefs(t, files, "config.schema.json")
	if got := prop(t, cfgDefs, "RuleResult", "severity")["enum"]; got == nil {
		t.Error("RuleResult.severity must be an enum")
	}
	if props, _ := cfgDefs["Config"]["properties"].(map[string]any); props != nil {
		if _, has := props["source"]; has {
			t.Error("Config.source must not exist (A.1 has no root source)")
		}
	}
	if _, closed := cfgDefs["Config"]["additionalProperties"]; closed {
		t.Error("Config def must stay open for x-* keys")
	}

	evDefs := loadDefs(t, files, "evaluation.schema.json")
	cls, _ := prop(t, evDefs, "Result", "class")["enum"].([]any)
	found := false
	for _, v := range cls {
		if v == "kernelFault" {
			found = true
		}
	}
	if !found {
		t.Errorf("Result.class enum must contain kernelFault, got %v", cls)
	}

	protoDefs := loadDefs(t, files, "adapter-protocol.schema.json")
	hr, ok := protoDefs["HarvestRecord"]["anyOf"].([]any)
	if !ok || len(hr) != 5 {
		t.Fatalf("HarvestRecord must be a 5-variant union, got %v", protoDefs["HarvestRecord"])
	}
	for _, v := range hr {
		m, _ := v.(map[string]any)
		props, _ := m["properties"].(map[string]any)
		rec, _ := props["record"].(map[string]any)
		if rec["const"] == nil {
			t.Errorf("record variant missing const: %v", m)
		}
	}
	desc := prop(t, protoDefs, "Describe", "toolchain")
	ao, _ := desc["anyOf"].([]any)
	hasNull := false
	for _, v := range ao {
		if m, _ := v.(map[string]any); m["type"] == "null" {
			hasNull = true
		}
	}
	if !hasNull {
		t.Errorf("Describe.toolchain must allow null (§6.4), got %v", desc)
	}
}
