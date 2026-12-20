package emit

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/atomicwrite"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/canonfile"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
)

func writeReports(root string, evaluation ir.Evaluation, g ir.Graph, evBytes []byte) *diagnostics.ToolError {
	// backbone-report.json: the evaluation output plus graph counts.
	var base map[string]any
	_ = json.Unmarshal(evBytes, &base)
	if base == nil {
		base = map[string]any{}
	}
	base["graph"] = map[string]any{"vertices": len(g.Vertices), "edges": len(g.Edges)}
	reportBytes, err := canonfile.Marshal(base)
	if err != nil {
		return ioErr(err)
	}
	if terr := func() *diagnostics.ToolError {
		if err := atomicwrite.Write(filepath.Join(root, ".backbone", "reports", "backbone-report.json"), reportBytes); err != nil {
			return ioErr(err)
		}
		return nil
	}(); terr != nil {
		return terr
	}
	var b strings.Builder
	b.WriteString("# Backbone report\n\n")
	fmt.Fprintf(&b, "- Errors: %d\n- Warnings: %d\n- Info: %d\n- Suppressed: %d\n\n",
		evaluation.Summary.Error, evaluation.Summary.Warning, evaluation.Summary.Info, evaluation.Summary.Suppressed)
	b.WriteString("Graph: [graph.mmd](../artifacts/graph/graph.mmd), [graph.dot](../artifacts/graph/graph.dot), [graph.json](../artifacts/graph/graph.json)\n\n")
	for _, r := range evaluation.Results {
		writeReportResult(&b, r)
	}
	if len(evaluation.Suppressed) > 0 {
		b.WriteString("\n## Suppressed\n\n")
		for _, r := range evaluation.Suppressed {
			writeReportResult(&b, r)
		}
	}
	b.WriteString("\n## Ignore entries\n\n")
	for _, s := range evaluation.IgnoreStatus {
		fmt.Fprintf(&b, "- %s %s (matched %d)\n", s.ID, s.Status, s.Matched)
	}
	if err := atomicwrite.Write(filepath.Join(root, ".backbone", "reports", "backbone-report.md"), []byte(b.String())); err != nil {
		return ioErr(err)
	}
	return nil
}

// writeReportResult renders one result line for backbone-report.md:
// severity and code, location (file:line:col when present), message,
// ignore attribution, and the detail text on its own line.
func writeReportResult(b *strings.Builder, r ir.Result) {
	loc := ""
	if r.File != "" {
		loc = r.File
		if r.Range != nil {
			loc += fmt.Sprintf(":%d:%d", r.Range.Start[0], r.Range.Start[1])
		}
		loc += ": "
	}
	ignored := ""
	if len(r.IgnoreIDs) > 0 {
		ignored = " (ignored by: " + strings.Join(r.IgnoreIDs, ", ") + ")"
	}
	fmt.Fprintf(b, "- %s %s: %s%s%s\n", r.Severity, r.Code, loc, r.Message, ignored)
	if r.Detail != "" {
		fmt.Fprintf(b, "  %s\n", r.Detail)
	}
}

func repoDTS(cfg *config.Config) string {
	var types []string
	for t := range cfg.NodeTypes {
		types = append(types, t)
	}
	sort.Strings(types)
	inner := ""
	if len(types) > 0 {
		inner = " nodeType: " + quoteUnion(types) + "; "
	}
	return "declare module \"hoc-backbone\" {\n  interface RepoNames {" + inner + "}\n}\nexport {};\n"
}

func quoteUnion(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "\"" + n + "\""
	}
	return strings.Join(quoted, " | ")
}
