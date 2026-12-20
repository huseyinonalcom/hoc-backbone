package load

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/toolerror"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Missing property accesses are collected across the whole
// evaluation (no cascade from chained accesses), and lowering
// still runs so directories errors join the same report.
func TestLowerCollectsMissingRefsAndDirectoryErrors(t *testing.T) {
	dir := t.TempDir()
	body := "export default {\n" + // line 1
		"  version: 1,\n" + // line 2
		"  nodeTypes: { api: { Thing: { type: \"*Thing\" } } },\n" + // line 3
		"  directories: [\n" + // line 4
		"    { id: \"bad\", path: \"bad/**\", canContain: [], canNotContain: [] },\n" + // line 5
		"    { id: \"bad2\", path: \"bad2/**\" },\n" + // line 6
		"  ],\n" +
		"  rules: [\n" +
		"    { id: \"r1\", subject: nodeTypes.api.Nope.deeper, condition: {}, result: {} },\n" + // line 9
		"    { id: \"r2\", subject: nodeTypes.api.AlsoNope, condition: {}, result: {} },\n" + // line 10
		"  ],\n" +
		"};\n"
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := lower(dir)
	var te *diagnostics.ToolError
	if !errors.As(err, &te) {
		t.Fatalf("Lower error = %v, want *ToolError", err)
	}
	all := append([]*diagnostics.ToolError{te}, te.More...)
	if len(all) != 4 {
		t.Fatalf("got %d errors (%v), want 4 (2 missing refs + 2 directories)", len(all), err)
	}
	if all[0].ID != "backbone/config/not-static" || all[0].Line != 9 {
		t.Errorf("error[0] = %+v, want not-static at line 9", all[0])
	}
	if all[1].ID != "backbone/config/not-static" || all[1].Line != 10 {
		t.Errorf("error[1] = %+v, want not-static at line 10", all[1])
	}
	if all[2].ID != "backbone/config/directories-mode-invalid" || all[2].Line != 5 {
		t.Errorf("error[2] = %+v, want directories-mode-invalid at line 5", all[2])
	}
	if all[3].ID != "backbone/config/directories-mode-invalid" || all[3].Line != 6 {
		t.Errorf("error[3] = %+v, want directories-mode-invalid at line 6", all[3])
	}
	// Format prints each error exactly once (no sibling duplication
	// from the combined sub-report's own More chain).
	formatted := toolerror.Format(te)
	if n := strings.Count(formatted, "backbone/config/not-static"); n != 2 {
		t.Errorf("Format has %d not-static lines, want 2:\n%s", n, formatted)
	}
	if n := strings.Count(formatted, "backbone/config/directories-mode-invalid"); n != 2 {
		t.Errorf("Format has %d directories-mode-invalid lines, want 2:\n%s", n, formatted)
	}
}

// Unknown node types in rule subjects are all reported in one
// pass, positioned at their type-object literals.
func TestLowerUnknownSelectorTypesMultiple(t *testing.T) {
	dir := t.TempDir()
	body := "export default {\n" + // line 1
		"  version: 1,\n" + // line 2
		"  nodeTypes: { api: { Thing: { type: \"*Thing\" } } },\n" + // line 3
		"  directories: [{ id: \"src\", path: \"src/**\", ignore: true }],\n" + // line 4
		"  rules: [\n" + // line 5
		"    { id: \"r1\", subject: { type: \"*Nope1\" }, condition: {}, result: {} },\n" + // line 6
		"    { id: \"r2\", subject: [{ type: \"*Nope2\" }], condition: {}, result: {} },\n" + // line 7
		"  ],\n" +
		"};\n"
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := lower(dir)
	var te *diagnostics.ToolError
	if !errors.As(err, &te) {
		t.Fatalf("Lower error = %v, want *ToolError", err)
	}
	all := append([]*diagnostics.ToolError{te}, te.More...)
	if len(all) != 2 {
		t.Fatalf("got %d errors (%v), want 2 unknown-type errors", len(all), err)
	}
	for i, wantLine := range []int{6, 7} {
		if all[i].ID != "backbone/config/selector-unknown-type" || all[i].Line != wantLine {
			t.Errorf("error[%d] = %+v, want selector-unknown-type at line %d", i, all[i], wantLine)
		}
	}
}

// Lowering reports every invalid directories entry in one pass,
// each positioned at its entry literal, instead of stopping at
// the first.
func TestLowerDirectoriesMultipleErrorsWithPositions(t *testing.T) {
	dir := t.TempDir()
	body := "export default {\n" + // line 1
		"  version: 1,\n" + // line 2
		"  nodeTypes: { Thing: { type: \"*Thing\" } },\n" + // line 3
		"  directories: [\n" + // line 4
		"    { id: \"a\", path: \"a/**\", canContain: [], canNotContain: [] },\n" + // line 5
		"    { id: \"b\", path: \"b/**\", ignore: true, canContain: [] },\n" + // line 6
		"    { id: \"c\", path: \"c/**\" },\n" + // line 7
		"  ],\n" +
		"};\n"
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := lower(dir)
	var te *diagnostics.ToolError
	if !errors.As(err, &te) {
		t.Fatalf("Lower error = %v, want *ToolError", err)
	}
	all := append([]*diagnostics.ToolError{te}, te.More...)
	if len(all) != 3 {
		t.Fatalf("got %d errors (%v), want 3 (one per bad entry)", len(all), err)
	}
	wantLines := []int{5, 6, 7}
	wantIDs := []string{`"a"`, `"b"`, `"c"`}
	for i, e := range all {
		if e.ID != "backbone/config/directories-mode-invalid" {
			t.Errorf("error[%d] ID = %q", i, e.ID)
		}
		if !strings.Contains(e.Message, wantIDs[i]) {
			t.Errorf("error[%d] message %q does not name entry %s", i, e.Message, wantIDs[i])
		}
		if e.Line != wantLines[i] {
			t.Errorf("error[%d] line = %d, want %d (entry literal line)", i, e.Line, wantLines[i])
		}
		if e.Col <= 0 {
			t.Errorf("error[%d] col = %d, want > 0", i, e.Col)
		}
		if !strings.HasSuffix(e.File, config.FileName) {
			t.Errorf("error[%d] file = %q, want config file", i, e.File)
		}
	}
}
