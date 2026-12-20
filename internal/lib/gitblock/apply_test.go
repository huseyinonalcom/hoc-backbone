package gitblock

import "testing"

func TestApplyNewFile(t *testing.T) {
	got := applyMust(t, "", Add)
	want := "# >>> backbone (managed) >>>\n.backbone/\nbackbone.config.mts\n# <<< backbone (managed) <<<\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	if again := applyMust(t, got, Keep); again != got {
		t.Fatalf("not idempotent: %q", again)
	}
}

func TestApplyPreservesOutside(t *testing.T) {
	in := "node_modules/\n"
	got := applyMust(t, in, Keep)
	want := "node_modules/\n# >>> backbone (managed) >>>\n.backbone/\n# <<< backbone (managed) <<<\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	added := applyMust(t, got, Add)
	if applyMust(t, added, Keep) != added {
		t.Fatal("Keep should preserve the config line")
	}
	dropped := applyMust(t, added, Drop)
	if dropped != got {
		t.Fatalf("Drop = %q, want %q", dropped, got)
	}
	if dropped[:len("node_modules/\n")] != "node_modules/\n" {
		t.Fatalf("outside lines changed: %q", dropped)
	}
}

// Drop never creates a block and ignores malformed markers.
func TestDropLeavesOtherContent(t *testing.T) {
	for _, in := range []string{"", "keep\n", "# >>> backbone (managed) >>>\n.backbone/\n"} {
		if got := applyMust(t, in, Drop); got != in {
			t.Errorf("Drop(%q) = %q", in, got)
		}
	}
}

func TestApplyAddsMissingFinalNewline(t *testing.T) {
	got := applyMust(t, "keep", Keep)
	want := "keep\n# >>> backbone (managed) >>>\n.backbone/\n# <<< backbone (managed) <<<\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestMarkersInvalid(t *testing.T) {
	_, err := Apply("# >>> backbone (managed) >>>\n.backbone/\n", Keep)
	if err == nil || err.ID != "backbone/gitignore/markers-invalid" {
		t.Fatalf("got %v", err)
	}
	_, err = Apply("# >>> backbone (managed) >>> extra\n# <<< backbone (managed) <<<\n", Keep)
	if err == nil {
		t.Fatal("expected invalid marker")
	}
}

func TestCRLFPreserved(t *testing.T) {
	got := applyMust(t, "keep\r\n", Keep)
	want := "keep\r\n# >>> backbone (managed) >>>\r\n.backbone/\r\n# <<< backbone (managed) <<<\r\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func applyMust(t *testing.T, in string, mode Mode) string {
	t.Helper()
	got, err := Apply(in, mode)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
