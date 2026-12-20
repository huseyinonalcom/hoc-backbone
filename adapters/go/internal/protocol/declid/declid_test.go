package declid

import "testing"

func TestOf(t *testing.T) {
	if got := Of("a#b.go", "Fn"); got != "decl:a%23b.go#Fn" {
		t.Errorf("got %q", got)
	}
}
