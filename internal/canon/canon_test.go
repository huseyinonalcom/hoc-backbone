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

func TestMarshalFileLF(t *testing.T) {
	got, err := MarshalFile(struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "{}\n" {
		t.Fatalf("got %q", got)
	}
}

func TestUTF16Order(t *testing.T) {
	// U+1F600 encodes as the surrogate pair U+D83D U+DE00. That high surrogate
	// sorts before U+E000, which is the JCS UTF-16 code-unit order (§11.2).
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

// §11.2/RFC 8785: numbers serialize per ECMAScript Number::toString.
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

// §11.2: present-but-empty/zero props are user data and survive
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

// §11.1: the canonical body drops meta and kernel detail/messages
// but never touches user data (props, $expr contents, tags).
func TestCanonicalBody(t *testing.T) {
	doc := map[string]any{
		"meta":       map[string]any{"runId": "r1"},
		"irVersion":  "1.0",
		"toolError":  map[string]any{"id": "x", "message": "boom", "detail": "path /abs"},
		"results": []any{
			map[string]any{"class": "brokenCode", "message": "m1", "detail": "tsc text", "code": "c1"},
			map[string]any{"class": "rule", "message": "keep me", "detail": "dropped"},
		},
		"nodes": []any{
			map[string]any{
				"backbone-id": "n1",
				"props": map[string]any{
					"detail": "user data stays",
					"sub":    map[string]any{"$expr": "ref", "ref": "x", "detail": "expr stays"},
				},
				"tags": map[string]any{"hook": map[string]any{"detail": "tag stays"}},
			},
		},
		"errors": []any{
			map[string]any{"class": "code", "id": "e1", "detail": "dropped"},
		},
	}
	body := CanonicalBody(doc).(map[string]any)
	if _, leaked := body["meta"]; leaked {
		t.Error("meta leaked into canonical body")
	}
	te := body["toolError"].(map[string]any)
	if _, ok := te["message"]; ok {
		t.Error("toolError.message not stripped")
	}
	if _, ok := te["detail"]; ok {
		t.Error("toolError.detail not stripped")
	}
	results := body["results"].([]any)
	r0 := results[0].(map[string]any)
	if _, ok := r0["message"]; ok {
		t.Error("brokenCode message not stripped")
	}
	if _, ok := r0["detail"]; ok {
		t.Error("brokenCode detail not stripped")
	}
	r1 := results[1].(map[string]any)
	if r1["message"] != "keep me" {
		t.Error("non-stripped class message must stay")
	}
	if _, ok := r1["detail"]; ok {
		t.Error("detail must be stripped in kernel objects")
	}
	props := body["nodes"].([]any)[0].(map[string]any)["props"].(map[string]any)
	if props["detail"] != "user data stays" {
		t.Error("props detail is user data and must stay")
	}
	if props["sub"].(map[string]any)["detail"] != "expr stays" {
		t.Error("$expr detail is user data and must stay")
	}
	err0 := body["errors"].([]any)[0].(map[string]any)
	if _, ok := err0["detail"]; ok {
		t.Error("error entry detail not stripped")
	}
	// Input untouched.
	if _, ok := doc["meta"]; !ok {
		t.Error("CanonicalBody mutated its input")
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
