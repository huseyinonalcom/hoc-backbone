package resultsort

import "testing"

// The canonical body drops meta and kernel detail/messages
// but never touches user data (props, $expr contents, tags).
func TestCanonicalBody(t *testing.T) {
	doc := map[string]any{
		"meta":      map[string]any{"runId": "r1"},
		"irVersion": "1.0",
		"toolError": map[string]any{"id": "x", "message": "boom", "detail": "path /abs"},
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
	body := canonicalBody(doc).(map[string]any)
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
		t.Error("canonicalBody mutated its input")
	}
}
