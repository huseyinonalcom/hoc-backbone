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

func TestStringEscape(t *testing.T) {
	got, err := Marshal(map[string]string{"k": "a\"b\\c\n"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"k":"a\"b\\c\n"}` {
		t.Fatalf("got %s", got)
	}
}
