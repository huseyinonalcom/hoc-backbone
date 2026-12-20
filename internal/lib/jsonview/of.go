// Package jsonview turns a value into the JSON object predicates read.
package jsonview

import "encoding/json"

// Of is v round-tripped through JSON as an object; nil when v does
// not encode to one.
func Of(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}
