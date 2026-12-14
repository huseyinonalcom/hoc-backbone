package config

import (
	"encoding/json"
	"testing"

	"github.com/hoc/backbone/presets"
)

func TestRecommendedPreset(t *testing.T) {
	var p Preset
	if err := json.Unmarshal(presets.Recommended, &p); err != nil {
		t.Fatal(err)
	}
	if p.Name != "recommended" {
		t.Fatalf("name %q", p.Name)
	}
	if len(p.Rules) != 23 {
		t.Fatalf("rules %d", len(p.Rules))
	}
	fn := p.NodeTypes["Functionality"]
	if fn.Edges["tools"] != "owns" || fn.Edges["children"] != "composes" || fn.Slots == nil || fn.Slots.Effect != "effect" {
		t.Fatalf("functionality slots/edges: %+v", fn)
	}
	if !p.NodeTypes["EntryPoint"].Entry {
		t.Fatal("EntryPoint should be an entry root")
	}
	if p.Groups == nil || p.Groups.IDSegments != 1 || p.Groups.NodeType != "Feature" {
		t.Fatalf("groups %+v", p.Groups)
	}
	if p.Commands["regen"].Builtin != "prep" {
		t.Fatalf("regen %+v", p.Commands["regen"])
	}
	ids := map[string]bool{}
	for _, r := range p.Rules {
		ids[r.ID] = true
	}
	for _, id := range []string{"dag-cycle", "orphan-node", "effect-chain", "codegen-stale", "ignore-stale"} {
		if !ids[id] {
			t.Fatalf("missing rule %s", id)
		}
	}
}
