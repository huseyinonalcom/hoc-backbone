package hooks

import "testing"

func TestParse(t *testing.T) {
	logLine := Parse("hello")
	if logLine.Kind != KindLog {
		t.Fatal("expected log")
	}
	wait := Parse("backbone:wait token=abc timeout=1.5")
	if wait.Malformed || wait.TokenMissing || wait.Verb != "wait" || wait.Args["token"] != "abc" {
		t.Fatalf("%+v", wait)
	}
	tag := Parse(`backbone:tagIR token=abc {"target":"repo","value":1}`)
	if tag.Malformed || string(tag.JSON) == "" {
		t.Fatalf("%+v", tag)
	}
	missing := Parse("backbone:continue")
	if !missing.TokenMissing {
		t.Fatal("expected missing token")
	}
	bad := Parse("backbone:wait token=abc timeout=nope")
	if !bad.Malformed || bad.TokenMissing {
		t.Fatalf("%+v", bad)
	}
	unknown := Parse("backbone:dance token=abc")
	if !unknown.Malformed {
		t.Fatal("expected malformed verb")
	}
	cr := Parse("backbone:continue token=abc\r")
	if cr.Malformed || cr.Args["token"] != "abc" {
		t.Fatalf("%+v", cr)
	}
}
