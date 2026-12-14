package housekeeping

import "testing"

func TestApplyNewFile(t *testing.T) {
	got, err := ApplyGitignore("", true)
	if err != nil {
		t.Fatal(err)
	}
	want := "# >>> backbone (managed) >>>\n.backbone/\nbackbone.config.mts\n# <<< backbone (managed) <<<\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	again, err := ApplyGitignore(got, true)
	if err != nil {
		t.Fatal(err)
	}
	if again != got {
		t.Fatalf("not idempotent: %q", again)
	}
}

func TestApplyPreservesOutside(t *testing.T) {
	in := "node_modules/\n"
	got, err := ApplyGitignore(in, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "node_modules/\n# >>> backbone (managed) >>>\n.backbone/\n# <<< backbone (managed) <<<\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	if !BlockHasConfigLine(ApplyMust(t, got, true)) {
		t.Fatal("expected config line")
	}
	dropped := ApplyMust(t, got, false)
	if BlockHasConfigLine(dropped) {
		t.Fatal("config line should be gone")
	}
	if dropped[:len("node_modules/\n")] != "node_modules/\n" {
		t.Fatalf("outside lines changed: %q", dropped)
	}
}

func TestApplyAddsMissingFinalNewline(t *testing.T) {
	got, err := ApplyGitignore("keep", false)
	if err != nil {
		t.Fatal(err)
	}
	want := "keep\n# >>> backbone (managed) >>>\n.backbone/\n# <<< backbone (managed) <<<\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestMarkersInvalid(t *testing.T) {
	_, err := ApplyGitignore("# >>> backbone (managed) >>>\n.backbone/\n", false)
	if err == nil || err.ID != "backbone/gitignore/markers-invalid" {
		t.Fatalf("got %v", err)
	}
	_, err = ApplyGitignore("# >>> backbone (managed) >>> extra\n# <<< backbone (managed) <<<\n", false)
	if err == nil {
		t.Fatal("expected invalid marker")
	}
}

func TestCRLFPreserved(t *testing.T) {
	in := "keep\r\n"
	got, err := ApplyGitignore(in, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "keep\r\n# >>> backbone (managed) >>>\r\n.backbone/\r\n# <<< backbone (managed) <<<\r\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func ApplyMust(t *testing.T, in string, include bool) string {
	t.Helper()
	got, err := ApplyGitignore(in, include)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
