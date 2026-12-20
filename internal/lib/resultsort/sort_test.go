package resultsort

import (
	"testing"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

func sortResult(class, ruleID, msg string) ir.Result {
	return ir.Result{
		Class: class, RuleID: ruleID, Code: ruleID, Severity: "warning",
		File: "src/a.go", Message: msg,
		Range: &ir.Range{Start: ir.Pos{1, 1}, End: ir.Pos{1, 2}},
	}
}

// The message key applies to rule results only. For
// diagnostic results the canonical part (message stripped)
// ties, so input order is preserved regardless of the messages.
func TestSortMessageKeyRuleOnly(t *testing.T) {
	diag := []ir.Result{
		sortResult("diagnostic", "d1", "zzz message"),
		sortResult("diagnostic", "d1", "aaa message"),
	}
	Sort(diag)
	if diag[0].Message != "zzz message" {
		t.Errorf("diagnostic results must not sort by message; got %q first", diag[0].Message)
	}

	rulesRes := []ir.Result{
		sortResult("rule", "r1", "zzz message"),
		sortResult("rule", "r1", "aaa message"),
	}
	Sort(rulesRes)
	if rulesRes[0].Message != "aaa message" {
		t.Errorf("rule results must sort by message; got %q first", rulesRes[0].Message)
	}
}

// Final tie-break is the JCS form of the canonical part — meta
// fields (detail) do not participate.
func TestSortCanonicalPartTieBreak(t *testing.T) {
	a := sortResult("rule", "r1", "same")
	a.Detail = "zzz detail"
	b := sortResult("rule", "r1", "same")
	b.Detail = "aaa detail"
	res := []ir.Result{a, b}
	Sort(res)
	if res[0].Detail != "zzz detail" {
		t.Errorf("detail must not break the tie (stable order); got %q first", res[0].Detail)
	}
}

// Target kind/key participate; adapter warnings carry
// {kind: "adapter", key: "<language>"} and order by language.
func TestSortAdapterTargets(t *testing.T) {
	mk := func(lang string) ir.Result {
		r := sortResult("diagnostic", "backbone/adapter/missing", "adapter missing")
		r.File = ""
		r.Range = nil
		r.Target = &ir.Target{Kind: "adapter", Key: lang}
		return r
	}
	res := []ir.Result{mk("ts"), mk("go"), mk("dart")}
	Sort(res)
	got := []string{res[0].Target.Key, res[1].Target.Key, res[2].Target.Key}
	want := []string{"dart", "go", "ts"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("adapter target order = %v, want %v", got, want)
		}
	}
}

// Absent file/range sorts before present values.
func TestSortAbsentFirst(t *testing.T) {
	located := sortResult("rule", "r1", "located")
	unlocated := sortResult("diagnostic", "d1", "unlocated")
	unlocated.File = ""
	unlocated.Range = nil
	res := []ir.Result{located, unlocated}
	Sort(res)
	if res[0].RuleID != "d1" {
		t.Fatalf("absent file must sort first; got %q first", res[0].RuleID)
	}
}
