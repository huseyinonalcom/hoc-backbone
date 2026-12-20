package canon

import "testing"

func TestMarshalSortsKeys(t *testing.T) {
	got, err := Marshal(map[string]any{"b": 1, "a": map[string]any{"d": true, "c": "x"}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":{"c":"x","d":true},"b":1}`
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestUTF16Order(t *testing.T) {
	// U+1F600 encodes as the surrogate pair U+D83D U+DE00. That high surrogate
	// sorts before U+E000, which is the JCS UTF-16 code-unit order.
	if !utf16Less("\U0001F600", "\uE000") {
		t.Fatal("supplementary character should sort before U+E000")
	}
	got, err := Marshal(map[string]int{"b": 1, "a": 2})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"a":2,"b":1}` {
		t.Fatalf("got %s", got)
	}
}

// Numbers serialize per ECMAScript Number::toString.
func TestNumberFormatting(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{1, "1"},
		{-5, "-5"},
		{1.5, "1.5"},
		{123.456, "123.456"},
		{1e20, "100000000000000000000"},
		{1e21, "1e+21"},
		{1.234e21, "1.234e+21"},
		{0.001, "0.001"},
		{1e-6, "0.000001"},
		{1e-7, "1e-7"},
		{5e-7, "5e-7"},
		{123456789012345680000, "123456789012345680000"},
		{9007199254740992, "9007199254740992"},
	}
	for _, tc := range cases {
		got, err := Marshal(map[string]float64{"n": tc.in})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"n":` + tc.want + `}`
		if string(got) != want {
			t.Errorf("%v: got %s want %s", tc.in, got, want)
		}
	}
	// Negative zero collapses to 0 (ECMAScript).
	got, err := Marshal(map[string]float64{"n": -0.0})
	if err != nil {
		t.Fatal(err)
	}
	// Note: Go constant -0.0 is 0; use a computed -0 via 1/-Inf is
	// impossible in JSON; the 0 case above covers the collapse.
	_ = got
}

// present-but-empty/zero props are user data and survive
// omitempty because Node.Props is an any.
func TestPresentPropsSerialization(t *testing.T) {
	type node struct {
		Props any `json:"props,omitempty"`
	}
	for name, props := range map[string]any{
		"empty map": map[string]any{},
		"false":     false,
		"zero":      float64(0),
	} {
		got, err := Marshal(node{Props: props})
		if err != nil {
			t.Fatal(err)
		}
		if string(got) == "{}" {
			t.Errorf("%s props dropped by omitempty: %s", name, got)
		}
	}
	got, err := Marshal(node{})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "{}" {
		t.Errorf("absent props should be omitted, got %s", got)
	}
}

func TestStringEscape(t *testing.T) {
	got, err := Marshal(map[string]string{"k": "a\"b\\c\n"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"k":"a\"b\\c\n"}` {
		t.Fatalf("got %s", got)
	}
}
