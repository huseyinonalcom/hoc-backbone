package ignore

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

func matchErr(t *testing.T, e config.IgnoreEntry) error {
	t.Helper()
	doc := &ir.IR{Files: []ir.FileEntry{{Path: "src/a.go"}}}
	_, _, _, err := Match([]config.IgnoreEntry{e}, nil, doc, nil, false)
	return err
}

func errID(err error) string {
	if te, ok := err.(*diagnostics.ToolError); ok {
		return te.ID
	}
	return ""
}

// §14.1: downgradeTo is warning|info; a declaration subject needs a
// file and a name; a target key is omitted only for kind repo.
func TestValidateEntry14_1(t *testing.T) {
	base := func() config.IgnoreEntry {
		return config.IgnoreEntry{
			ID: "e1", File: "src/a.go", Rules: []string{"r1"}, Reason: "because",
		}
	}
	bad := func(mut func(*config.IgnoreEntry), why string) {
		e := base()
		mut(&e)
		err := matchErr(t, e)
		if errID(err) != "backbone/config/ignore-invalid" {
			t.Errorf("%s: err %v, want backbone/config/ignore-invalid", why, err)
		}
	}
	bad(func(e *config.IgnoreEntry) { e.DowngradeTo = "error" }, "downgradeTo error")
	bad(func(e *config.IgnoreEntry) { e.DowngradeTo = "off" }, "downgradeTo off")
	bad(func(e *config.IgnoreEntry) {
		e.File = ""
		e.Declaration = &config.DeclSubject{File: "src/a.go"}
	}, "declaration without name")
	bad(func(e *config.IgnoreEntry) {
		e.File = ""
		e.Declaration = &config.DeclSubject{Name: "run"}
	}, "declaration without file")
	bad(func(e *config.IgnoreEntry) {
		e.File = ""
		e.Target = &config.Target{Kind: "route"}
	}, "target route without key")
	bad(func(e *config.IgnoreEntry) {
		e.File = ""
		e.Target = &config.Target{}
	}, "target without kind")

	good := func(mut func(*config.IgnoreEntry), why string) {
		e := base()
		mut(&e)
		if err := matchErr(t, e); err != nil {
			t.Errorf("%s: unexpected err %v", why, err)
		}
	}
	good(func(e *config.IgnoreEntry) { e.DowngradeTo = "warning" }, "downgradeTo warning")
	good(func(e *config.IgnoreEntry) { e.DowngradeTo = "info" }, "downgradeTo info")
	good(func(e *config.IgnoreEntry) {
		e.File = ""
		e.Target = &config.Target{Kind: "repo"}
	}, "target repo without key")
}

// §14.3: backbone/kernel-fault cannot be ignored.
func TestForbiddenKernelFault14_3(t *testing.T) {
	e := config.IgnoreEntry{
		ID: "e1", File: "src/a.go",
		Rules: []string{"backbone/kernel-fault"}, Reason: "because",
	}
	if errID(matchErr(t, e)) != "backbone/ignore/forbidden" {
		t.Fatalf("err %v, want backbone/ignore/forbidden", matchErr(t, e))
	}
}

// §14.4: partial runs omit stale entries from the status list; full
// runs list them. Used and unreachable are listed in both.
func TestMatchPartial14_4(t *testing.T) {
	doc := &ir.IR{Files: []ir.FileEntry{{Path: "src/a.go"}}}
	entries := []config.IgnoreEntry{
		{ID: "used", File: "src/a.go", Rules: []string{"r1"}, Reason: "x"},
		{ID: "stale", File: "src/a.go", Rules: []string{"r2"}, Reason: "x"},
		{ID: "unreach", Declaration: &config.DeclSubject{File: "src/gone.go", Name: "Nope"}, Rules: []string{"r1"}, Reason: "x"},
	}
	results := []ir.Result{{RuleID: "r1", File: "src/a.go"}}

	_, _, full, err := Match(entries, results, doc, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	fullByID := map[string]string{}
	for _, s := range full {
		fullByID[s.ID] = s.Status
	}
	if fullByID["used"] != "used" || fullByID["stale"] != "stale" || fullByID["unreach"] != "unreachable" {
		t.Fatalf("full statuses = %v", fullByID)
	}

	_, _, part, err := Match(entries, results, doc, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	partByID := map[string]string{}
	for _, s := range part {
		partByID[s.ID] = s.Status
	}
	if _, stale := partByID["stale"]; stale {
		t.Errorf("partial statuses must omit stale: %v", partByID)
	}
	if partByID["used"] != "used" || partByID["unreach"] != "unreachable" {
		t.Fatalf("partial statuses = %v", partByID)
	}
}
