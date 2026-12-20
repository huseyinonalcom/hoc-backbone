package harvest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/bridgerun"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

// probeTimeoutSeconds bounds the --describe and --payload-hash probes.
const probeTimeoutSeconds = 60

// describeStatus is the gating outcome for one adapter.
type describeStatus string

const (
	describeOK           describeStatus = "ok"
	describeMissing      describeStatus = "missing"
	describeIncompatible describeStatus = "incompatible"
)

// checkDescribe gates a --describe result for lang: a missing
// toolchain is "missing"; a failed describe, protocol mismatch, or
// language mismatch is "incompatible".
func checkDescribe(d *protocol.Describe, err error, lang string) describeStatus {
	if err != nil || d == nil {
		return describeIncompatible
	}
	if d.Protocol != protocol.ProtocolVersion || d.Language != lang {
		return describeIncompatible
	}
	if d.Toolchain == nil {
		return describeMissing
	}
	return describeOK
}

// describeAdapter runs `<bridge> <lang> --describe` and decodes
// the object the payload prints.
func describeAdapter(bridge, lang string) (*protocol.Describe, error) {
	lines, err := bridgerun.Run(context.Background(), bridge, lang, "--describe", "", probeTimeoutSeconds, nil)
	if err != nil {
		return nil, err
	}
	var d protocol.Describe
	if err := json.Unmarshal(bytes.Join(lines, []byte("\n")), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// payloadHash asks the bridge for the hash of lang's adapter payload;
// "" when the bridge cannot tell, which keys by version only.
func payloadHash(bridge, lang string) string {
	lines, err := bridgerun.Run(context.Background(), bridge, lang, "--payload-hash", "", probeTimeoutSeconds, nil)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(bytes.Join(lines, []byte("\n"))))
}

// harvestAdapter runs one harvest request through the bridge for
// lang and validates the NDJSON record order. On failure it
// returns the records received so far with a *bridgerun.TransportError.
// Cancelling ctx kills the bridge and the payload it spawned, so
// superseded LSP runs stop harvesting instead of running to completion.
func harvestAdapter(ctx context.Context, bridge, lang string, req protocol.HarvestRequest, timeoutSeconds int) ([]protocol.HarvestRecord, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, &bridgerun.TransportError{Kind: "crash", Msg: err.Error()}
	}
	lines, terr := bridgerun.Run(ctx, bridge, lang, "harvest", req.RepoRoot, timeoutSeconds, body)
	var records []protocol.HarvestRecord
	for i, line := range lines {
		var rec protocol.HarvestRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			if terr != nil {
				return records, terr
			}
			return records, &bridgerun.TransportError{Kind: "violation", Msg: fmt.Sprintf("record %d: %v", i, err)}
		}
		records = append(records, rec)
	}
	if terr != nil {
		return records, terr
	}
	if verr := validateHarvest(records, req); verr != nil {
		return records, verr
	}
	return records, nil
}

func validateHarvest(records []protocol.HarvestRecord, req protocol.HarvestRequest) error {
	violation := func(format string, args ...any) error {
		return &bridgerun.TransportError{Kind: "violation", Msg: fmt.Sprintf(format, args...)}
	}
	rank := func(kind string) int {
		switch kind {
		case "package":
			return 0
		case "unit":
			return 1
		case "file":
			return 2
		case "diagnostic":
			return 3
		case "end":
			return 4
		}
		return -1
	}
	scopeSet := map[string]bool{}
	for _, p := range req.Scope {
		scopeSet[p] = true
	}
	phase := 0
	seenEnd := false
	var prevPkg, prevUnitFirst string
	var prevDiag diagnosticKey
	diagStarted := false
	unitMembers := map[string]bool{}
	fileIdx := 0
	for i, rec := range records {
		if seenEnd {
			return violation("record %d (%s) after end", i, rec.Record)
		}
		r := rank(rec.Record)
		if r < 0 {
			return violation("record %d: unknown kind %q", i, rec.Record)
		}
		if r < phase {
			return violation("record %d (%s) out of order", i, rec.Record)
		}
		phase = r
		switch rec.Record {
		case "package":
			if rec.Path == "" {
				return violation("record %d: package without path", i)
			}
			if prevPkg != "" && rec.Path < prevPkg {
				return violation("record %d: packages not sorted", i)
			}
			prevPkg = rec.Path
		case "unit":
			if len(rec.Members) == 0 {
				return violation("record %d: unit without members", i)
			}
			if prevUnitFirst != "" && rec.Members[0] < prevUnitFirst {
				return violation("record %d: units not sorted", i)
			}
			prevUnitFirst = rec.Members[0]
			for _, m := range rec.Members {
				if unitMembers[m] {
					return violation("record %d: file %s in two units", i, m)
				}
				unitMembers[m] = true
				if !scopeSet[m] {
					return violation("record %d: unit member %s outside scope", i, m)
				}
			}
		case "file":
			if rec.Path == "" || rec.ContentHash == "" {
				return violation("record %d: file without path/contentHash", i)
			}
			if !scopeSet[rec.Path] {
				return violation("record %d: file %s outside scope", i, rec.Path)
			}
			if req.Emit != nil {
				if fileIdx >= len(req.Emit) || rec.Path != req.Emit[fileIdx] {
					return violation("record %d: file %s not in emit order", i, rec.Path)
				}
			}
			fileIdx++
		case "diagnostic":
			if rec.ID == "" {
				return violation("record %d: diagnostic without id", i)
			}
			k := diagnosticKeyOf(rec)
			if diagStarted && diagKeyLess(k, prevDiag) {
				return violation("record %d: diagnostics not sorted", i)
			}
			prevDiag = k
			diagStarted = true
		case "end":
			seenEnd = true
			if rec.Files != fileIdx {
				return violation("end files=%d but %d file records", rec.Files, fileIdx)
			}
		}
	}
	if !seenEnd {
		return violation("missing end record")
	}
	if req.Emit != nil && fileIdx != len(req.Emit) {
		return violation("end files=%d but emit has %d files", fileIdx, len(req.Emit))
	}
	return nil
}

type diagnosticKey struct {
	path  string
	start ir.Pos
	id    string
}

func diagnosticKeyOf(rec protocol.HarvestRecord) diagnosticKey {
	k := diagnosticKey{path: rec.Path, id: rec.ID}
	if rec.Range != nil {
		k.start = rec.Range.Start
	}
	return k
}

// diagKeyLess reports whether a sorts before b (file-less first).
func diagKeyLess(a, b diagnosticKey) bool {
	if (a.path == "") != (b.path == "") {
		return a.path == ""
	}
	if a.path != b.path {
		return a.path < b.path
	}
	if a.start != b.start {
		return posLess(a.start, b.start)
	}
	return a.id < b.id
}

func posLess(a, b ir.Pos) bool {
	return a[0] < b[0] || (a[0] == b[0] && a[1] < b[1])
}

// sortDiagnostics sorts diagnostic records (path, range.start, id;
// file-less first), the order validateHarvest enforces.
func sortDiagnostics(recs []protocol.HarvestRecord) {
	sort.SliceStable(recs, func(i, j int) bool {
		return diagKeyLess(diagnosticKeyOf(recs[i]), diagnosticKeyOf(recs[j]))
	})
}
