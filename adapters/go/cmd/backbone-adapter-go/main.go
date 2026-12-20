// Command backbone-adapter-go is the Go language adapter.
// It is a thin NDJSON shell over adapters/go/harvest, which does the
// real harvesting with go/packages, go/ast, and go/types.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/describe"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/harvest"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/records"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/signature"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--describe" {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(describe.Describe()); err != nil {
			fmt.Fprintf(stderr, "backbone-adapter-go: %s\n", err.Error())
			return 1
		}
		return 0
	}
	if len(args) == 1 && args[0] == "harvest" {
		return runHarvest(stdin, stdout, stderr)
	}
	if len(args) == 1 && args[0] == "signatureAt" {
		return runSignatureAt(stdin, stdout, stderr)
	}
	fmt.Fprintln(stderr, "usage: backbone-adapter-go --describe | harvest | signatureAt")
	return 2
}

// runSignatureAt answers one signatureAt request with a single
// SignatureRecord line. Resolution failures ride in the record;
// only a malformed request exits non-zero.
func runSignatureAt(stdin io.Reader, stdout, stderr io.Writer) int {
	var req protocol.SignatureRequest
	if err := json.NewDecoder(stdin).Decode(&req); err != nil {
		fmt.Fprintf(stderr, "backbone-adapter-go: bad signatureAt request: %s\n", err.Error())
		return 1
	}
	if req.Protocol != protocol.ProtocolVersion || req.Op != "signatureAt" || req.Language != "go" {
		fmt.Fprintf(stderr, "backbone-adapter-go: unsupported signatureAt request (protocol %d op %q language %q)\n", req.Protocol, req.Op, req.Language)
		return 1
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(signature.At(req)); err != nil {
		fmt.Fprintf(stderr, "backbone-adapter-go: %s\n", err.Error())
		return 1
	}
	return 0
}

type wireSettings struct {
	TrackedTypes []struct {
		Signature string `json:"signature"`
		NodeType  string `json:"nodeType"`
	} `json:"trackedTypes"`
}

func runHarvest(stdin io.Reader, stdout, stderr io.Writer) int {
	var req protocol.HarvestRequest
	if err := json.NewDecoder(stdin).Decode(&req); err != nil {
		fmt.Fprintf(stderr, "backbone-adapter-go: bad harvest request: %s\n", err.Error())
		return 1
	}
	if req.Protocol != protocol.ProtocolVersion || req.Op != "harvest" || req.Language != "go" {
		fmt.Fprintf(stderr, "backbone-adapter-go: unsupported harvest request (protocol %d op %q language %q)\n", req.Protocol, req.Op, req.Language)
		return 1
	}
	var ws wireSettings
	if req.Settings != nil {
		raw, err := json.Marshal(req.Settings)
		if err != nil {
			fmt.Fprintf(stderr, "backbone-adapter-go: bad settings: %s\n", err.Error())
			return 1
		}
		if err := json.Unmarshal(raw, &ws); err != nil {
			fmt.Fprintf(stderr, "backbone-adapter-go: bad settings: %s\n", err.Error())
			return 1
		}
	}
	st := harvest.Settings{Emit: req.Emit}
	for _, tt := range ws.TrackedTypes {
		st.TrackedTypes = append(st.TrackedTypes, harvest.TrackedType{Type: tt.Signature, NodeType: tt.NodeType})
	}
	if len(req.Overlays) > 0 {
		st.Overlays = map[string][]byte{}
		for _, ov := range req.Overlays {
			abs := ov.Path
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(req.RepoRoot, filepath.FromSlash(ov.Path))
			}
			st.Overlays[abs] = []byte(ov.Text)
		}
	}
	scope := make([]harvest.FileInput, 0, len(req.Scope))
	for _, rel := range req.Scope {
		scope = append(scope, harvest.FileInput{Rel: rel, Abs: filepath.Join(req.RepoRoot, filepath.FromSlash(rel))})
	}
	res, err := harvest.Harvest(req.RepoRoot, scope, st)
	if err != nil {
		fmt.Fprintf(stderr, "backbone-adapter-go: harvest failed: %s\n", err.Error())
		return 1
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	for _, rec := range records.Of(res) {
		if err := enc.Encode(encodeRecord(rec)); err != nil {
			fmt.Fprintf(stderr, "backbone-adapter-go: write failed: %s\n", err.Error())
			return 1
		}
	}
	return 0
}

// encodeRecord renders one NDJSON record as a map so required wire
// fields survive omitempty (generated:false, end files:0, empty
// arrays), and file-record imports drop their kernel-side file field.
func encodeRecord(rec protocol.HarvestRecord) map[string]any {
	m := map[string]any{"record": rec.Record}
	switch rec.Record {
	case "package":
		m["path"] = rec.Path
		if rec.ImportPath != "" {
			m["importPath"] = rec.ImportPath
		}
		if rec.Name != "" {
			m["name"] = rec.Name
		}
	case "unit":
		m["members"] = rec.Members
		reads := make([]any, 0, len(rec.Reads))
		for _, r := range rec.Reads {
			var sha any
			if r.SHA256 != nil {
				sha = *r.SHA256
			}
			reads = append(reads, map[string]any{"path": r.Path, "sha256": sha})
		}
		m["reads"] = reads
		if rec.Uncacheable {
			m["uncacheable"] = true
		}
	case "file":
		m["path"] = rec.Path
		m["contentHash"] = rec.ContentHash
		m["generated"] = rec.Generated
		if rec.Skipped != "" {
			m["skipped"] = rec.Skipped
		}
		m["declarations"] = orEmpty(rec.Declarations)
		m["references"] = orEmpty(rec.References)
		imports := make([]any, 0, len(rec.Imports))
		for _, imp := range rec.Imports {
			raw, _ := json.Marshal(imp)
			var im map[string]any
			_ = json.Unmarshal(raw, &im)
			delete(im, "file")
			imports = append(imports, im)
		}
		m["imports"] = imports
		m["unsupported"] = orEmpty(rec.Unsupported)
	case "diagnostic":
		m["id"] = rec.ID
		if rec.Path != "" {
			m["path"] = rec.Path
		}
		if rec.Range != nil {
			m["range"] = rec.Range
		}
		if rec.Syntax {
			m["syntax"] = true
		}
		if rec.Detail != "" {
			m["detail"] = rec.Detail
		}
	case "end":
		m["files"] = rec.Files
	}
	return m
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
