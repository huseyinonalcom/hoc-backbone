package rules

import (
	"encoding/json"
	"sort"

	"github.com/huseyinonalcom/hoc-backbone/internal/canon"
	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// sortResultsImpl orders results per §17: (file, range.start,
// range.end, ruleId, backbone-id, declaration, edge.from, edge.to,
// edge.kind, target.kind, target.key, message for rule and hook
// results, then the JCS form of the result's canonical part, §11.1).
// Absent values sort before present ones.
func sortResultsImpl(results []ir.Result) {
	type decorated struct {
		r   ir.Result
		key string // JCS of the canonical part
	}
	dec := make([]decorated, len(results))
	for i, r := range results {
		dec[i] = decorated{r: r, key: canonicalPartKey(r)}
	}
	sort.SliceStable(dec, func(i, j int) bool {
		return resultLess(dec[i].r, dec[j].r, dec[i].key, dec[j].key)
	})
	for i := range dec {
		results[i] = dec[i].r
	}
}

// canonicalPartKey is the JCS form of a result's canonical part
// (§11.1: meta fields stripped).
func canonicalPartKey(r ir.Result) string {
	b, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return ""
	}
	cb, err := canon.Marshal(canon.CanonicalBody(m))
	if err != nil {
		return ""
	}
	return string(cb)
}

func resultLess(a, b ir.Result, aKey, bKey string) bool {
	if c := compareStrOpt(a.File, b.File); c != 0 {
		return c < 0
	}
	if c := compareRangeStart(a.Range, b.Range); c != 0 {
		return c < 0
	}
	if c := compareRangeEnd(a.Range, b.Range); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(a.RuleID, b.RuleID); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(a.BackboneID, b.BackboneID); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(a.Declaration, b.Declaration); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(edgeField(a, "from"), edgeField(b, "from")); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(edgeField(a, "to"), edgeField(b, "to")); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(edgeField(a, "kind"), edgeField(b, "kind")); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(targetField(a, "kind"), targetField(b, "kind")); c != 0 {
		return c < 0
	}
	if c := compareStrOpt(targetField(a, "key"), targetField(b, "key")); c != 0 {
		return c < 0
	}
	// §17: the message key applies to rule and hook results only;
	// other classes carry no message key (absent sorts first).
	if c := compareStrOpt(messageKey(a), messageKey(b)); c != 0 {
		return c < 0
	}
	return aKey < bKey
}

func messageKey(r ir.Result) string {
	if r.Class == "rule" || r.Class == "hook" {
		return r.Message
	}
	return ""
}

func compareStrOpt(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return -1
	}
	if b == "" {
		return 1
	}
	if ir.StringLess(a, b) {
		return -1
	}
	return 1
}

func compareRangeStart(a, b *ir.Range) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	return comparePos(a.Start, b.Start)
}

func compareRangeEnd(a, b *ir.Range) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	return comparePos(a.End, b.End)
}

func comparePos(a, b ir.Pos) int {
	if a[0] != b[0] {
		if a[0] < b[0] {
			return -1
		}
		return 1
	}
	if a[1] < b[1] {
		return -1
	}
	if a[1] > b[1] {
		return 1
	}
	return 0
}

func edgeField(r ir.Result, which string) string {
	if r.Edge == nil {
		return ""
	}
	switch which {
	case "from":
		return r.Edge.From
	case "to":
		return r.Edge.To
	default:
		return r.Edge.Kind
	}
}

func targetField(r ir.Result, which string) string {
	if r.Target == nil {
		return ""
	}
	if which == "kind" {
		return r.Target.Kind
	}
	return r.Target.Key
}
