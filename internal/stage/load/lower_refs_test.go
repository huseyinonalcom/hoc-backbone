package load

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
)

// References into the nodeTypes tree lower to node type names in every
// selector position and in predicate values; a literal { type: … } in a
// predicate value stays data.
func TestLowerNodeTypeReferences(t *testing.T) {
	dir := t.TempDir()
	body := "const nodeTypes = { api: { Fn: { type: \"*Fn\" }, Db: { type: \"*Db\" } }, ui: { Page: { type: \"*Page\" } } };\n" +
		"export default {\n" +
		"  nodeTypes,\n" +
		"  directories: [{ id: \"src\", path: \"src/**\", ignore: true }],\n" +
		"  rules: [\n" +
		"    { id: \"calls\", subject: nodeTypes.api.Db, condition: { canBeCalledBy: [nodeTypes.api.Fn], canNotCall: [] }, result: { message: \"x\", severity: \"error\" } },\n" +
		"    { id: \"values\", on: \"edge\", condition: { where: { allOf: [\n" +
		"      { operand: \"caller.type\", op: \"equals\", value: nodeTypes.api.Fn },\n" +
		"      { not: { operand: \"callee.type\", op: \"in\", value: [nodeTypes.ui, nodeTypes.api.Db] } },\n" +
		"      { operand: \"callee.type\", op: \"in\", value: nodeTypes.api },\n" +
		"      { operand: \"callee.props.shape\", op: \"equals\", value: { type: \"*Fn\" } },\n" +
		"    ] } }, result: { message: \"x\", severity: \"error\" } },\n" +
		"  ],\n" +
		"  ignore: [{ id: \"i1\", rules: [\"calls\"], edgeTo: nodeTypes.api.Fn, reason: \"r\" }],\n" +
		"};\n"
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	low, err := lower(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := low.Config
	calls := cfg.Rules[0]
	if len(calls.Condition.CanBeCalledBy) != 1 || calls.Condition.CanBeCalledBy[0] != "Fn" {
		t.Errorf("canBeCalledBy = %v, want [Fn]", calls.Condition.CanBeCalledBy)
	}
	if calls.Condition.CanNotCall == nil || len(calls.Condition.CanNotCall) != 0 {
		t.Errorf("canNotCall = %#v, want an empty list", calls.Condition.CanNotCall)
	}
	if cfg.Ignore[0].EdgeTo != "Fn" {
		t.Errorf("edgeTo = %q, want Fn", cfg.Ignore[0].EdgeTo)
	}
	where := cfg.Rules[1].Condition.Where.AllOf
	want := []string{`"Fn"`, `["Page","Db"]`, `["Fn","Db"]`, `{"type":"*Fn"}`}
	got := []json.RawMessage{where[0].Value, where[1].Not.Value, where[2].Value, where[3].Value}
	for i := range want {
		var a, b any
		_ = json.Unmarshal(got[i], &a)
		_ = json.Unmarshal([]byte(want[i]), &b)
		ab, _ := json.Marshal(a)
		bb, _ := json.Marshal(b)
		if string(ab) != string(bb) {
			t.Errorf("value[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}
