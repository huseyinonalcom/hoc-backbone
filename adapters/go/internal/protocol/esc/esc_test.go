package esc

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
)

func TestEsc(t *testing.T) {
	cases := []struct{ got, want string }{
		{Esc("ir.Meta.stage", protocol.ReservedMemberKey), "ir%2EMeta%2Estage"},
		{Esc("a[0]", protocol.ReservedMemberKey), "a%5B0%5D"},
		{Esc("100%", protocol.ReservedSegment), "100%25"},
		{Esc("plain", protocol.ReservedSegment), "plain"},
		{Esc("é~", "é~"), "%C3%A9%7E"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
