package mask

import "testing"

// Only * and ** are wildcards; ?, character classes and
// braces are unsupported.
func TestCompileRejectsUnsupported(t *testing.T) {
	for _, raw := range []string{"src/?.ts", "src/[ab].ts", "src/{a,b}.ts", "src/*.ts"} {
		_, err := Compile(raw)
		wantErr := raw != "src/*.ts"
		if wantErr && err == nil {
			t.Errorf("Compile(%q) accepted, want error", raw)
		}
		if !wantErr && err != nil {
			t.Errorf("Compile(%q) rejected: %v", raw, err)
		}
	}
}
