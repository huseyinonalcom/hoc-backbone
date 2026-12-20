package signature

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

const signatureFixtureSrc = `package app

type Widget struct{ ID string }

func NewWidget(id string) *Widget { return &Widget{ID: id} }

func MakeWidget() Widget { return Widget{} }

type S struct{}

func (s S) Method() *Widget { return &Widget{} }

func Pair() (*Widget, error) { return &Widget{}, nil }
`

func signatureRequest(t *testing.T, root string, line, col int) protocol.SignatureRequest {
	t.Helper()
	return protocol.SignatureRequest{
		Protocol: protocol.ProtocolVersion,
		Op:       "signatureAt",
		RepoRoot: root,
		Language: "go",
		Path:     filepath.Join(root, "a.go"),
		Line:     line,
		Column:   col,
	}
}

func TestSignatureAtPointerResult(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "a.go", signatureFixtureSrc)
	// Line 5 is func NewWidget; column 8 sits inside the name.
	rec := At(signatureRequest(t, root, 5, 8))
	if rec.Signature != "*example.com/fix.Widget" {
		t.Fatalf("signature = %q (error %q), want *example.com/fix.Widget", rec.Signature, rec.Error)
	}
}

func TestSignatureAtValueResult(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "a.go", signatureFixtureSrc)
	rec := At(signatureRequest(t, root, 7, 8))
	if rec.Signature != "example.com/fix.Widget" {
		t.Fatalf("signature = %q (error %q), want example.com/fix.Widget", rec.Signature, rec.Error)
	}
}

func TestSignatureAtSubdirectoryPackage(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "src/a.go", "package src\n\ntype Thing struct{ ID string }\n\nfunc MakeThing() *Thing { return &Thing{} }\n")
	req := protocol.SignatureRequest{
		Protocol: protocol.ProtocolVersion,
		Op:       "signatureAt",
		RepoRoot: root,
		Language: "go",
		Path:     filepath.Join(root, "src", "a.go"),
		Line:     5,
		Column:   8,
	}
	rec := At(req)
	if rec.Signature != "*example.com/fix/src.Thing" {
		t.Fatalf("signature = %q (error %q), want *example.com/fix/src.Thing", rec.Signature, rec.Error)
	}
}

func TestSignatureAtRejectsUntrackablePositions(t *testing.T) {
	root := t.TempDir()
	writeFix(t, root, "go.mod", "module example.com/fix\n\ngo 1.24\n")
	writeFix(t, root, "a.go", signatureFixtureSrc)
	cases := []struct {
		name    string
		line    int
		wantSub string
	}{
		{"type declaration", 3, "no function declaration"},
		{"method", 11, "methods cannot be tracked"},
		{"two results", 13, "exactly one"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := At(signatureRequest(t, root, tc.line, 3))
			if rec.Signature != "" {
				t.Fatalf("signature = %q, want empty with error", rec.Signature)
			}
			if !strings.Contains(rec.Error, tc.wantSub) {
				t.Fatalf("error = %q, want substring %q", rec.Error, tc.wantSub)
			}
		})
	}
}

func writeFix(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
