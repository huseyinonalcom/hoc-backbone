package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/bridgelocate"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/bridgerun"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

// onSignatureAt answers backbone/signatureAt: resolve the
// tracked-type signature of the trackable function at a buffer
// position by running the language adapter's signatureAt op
// through the bridge. The call is synchronous in the read loop,
// so other messages wait for the adapter; it is an explicit user
// command, not a hot path. The returned triple is
// (result, rpcErrorCode, errorMessage).
func (s *server) onSignatureAt(params json.RawMessage) (any, int, string) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position struct {
			Line      int `json:"line"`
			Character int `json:"character"`
		} `json:"position"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.TextDocument.URI == "" {
		return nil, -32602, "backbone/signatureAt: bad params"
	}
	rel := s.uriToRel(p.TextDocument.URI)
	if rel == "" {
		return nil, -32602, "backbone/signatureAt: file is outside the workspace root"
	}
	abs := filepath.Join(s.root, filepath.FromSlash(rel))
	lang := languageForPath(abs)
	if lang == "" {
		return nil, -32602, fmt.Sprintf("backbone/signatureAt: no language adapter for %s", filepath.Base(abs))
	}
	text := ""
	open := false
	s.mu.Lock()
	if d, ok := s.docs[p.TextDocument.URI]; ok {
		text, open = d.text, true
	}
	s.mu.Unlock()
	if !open {
		b, err := os.ReadFile(abs)
		if err != nil {
			return nil, -32602, fmt.Sprintf("backbone/signatureAt: cannot read file: %v", err)
		}
		text = string(b)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	lineText := ""
	if p.Position.Line >= 0 && p.Position.Line < len(lines) {
		lineText = lines[p.Position.Line]
	}
	col := unitsToCodePoints(lineText, p.Position.Character, s.encoding) + 1
	kernelExe, _ := os.Executable()
	env := s.env
	if len(env) == 0 {
		env = os.Environ()
	}
	bridge, _ := bridgelocate.Locate(kernelExe, env)
	if bridge == "" {
		return nil, -32000, "backbone/signatureAt: adapter bridge not found beside the kernel or on PATH"
	}
	req := protocol.SignatureRequest{
		Protocol: protocol.ProtocolVersion,
		Op:       "signatureAt",
		RepoRoot: s.root,
		Language: lang,
		Path:     abs,
		Line:     p.Position.Line + 1,
		Column:   col,
	}
	if open {
		req.Text = text
	}
	rec, err := signatureAt(bridge, lang, req, 0)
	if err != nil {
		return nil, -32000, "backbone/signatureAt: adapter lookup failed: " + err.Error()
	}
	if rec.Error != "" {
		return nil, -32000, "backbone/signatureAt: " + rec.Error
	}
	if rec.Signature == "" {
		return nil, -32000, "backbone/signatureAt: no trackable signature at this position"
	}
	return map[string]any{"signature": rec.Signature}, 0, ""
}

// signatureAt runs the adapter's signatureAt operation. The adapter
// answers with exactly one SignatureRecord line; a resolution failure
// rides in its Error field, not in the transport error.
func signatureAt(bridge, lang string, req protocol.SignatureRequest, timeoutSeconds int) (*protocol.SignatureRecord, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, &bridgerun.TransportError{Kind: "crash", Msg: err.Error()}
	}
	raw, terr := bridgerun.Run(context.Background(), bridge, lang, "signatureAt", req.RepoRoot, timeoutSeconds, body)
	if terr != nil {
		return nil, terr
	}
	if len(raw) != 1 {
		return nil, &bridgerun.TransportError{Kind: "violation", Msg: fmt.Sprintf("signatureAt response has %d records, want 1", len(raw))}
	}
	var rec protocol.SignatureRecord
	if err := json.Unmarshal(raw[0], &rec); err != nil {
		return nil, &bridgerun.TransportError{Kind: "violation", Msg: fmt.Sprintf("signatureAt record: %v", err)}
	}
	return &rec, nil
}

// languageForPath maps a file path to its adapter language by
// extension, using the fixed table.
func languageForPath(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	for lang, exts := range scanset.Extensions {
		for _, e := range exts {
			if strings.EqualFold(e, ext) {
				return lang
			}
		}
	}
	return ""
}

// unitsToCodePoints converts an offset in negotiated-encoding
// units on one line to a code-point count (inverse of
// convertCol).
func unitsToCodePoints(line string, units int, enc string) int {
	if units <= 0 {
		return 0
	}
	if enc == "utf-8" {
		n, b := 0, 0
		for b < len(line) && b < units {
			_, size := utf8.DecodeRuneInString(line[b:])
			b += size
			n++
		}
		return n
	}
	n, u := 0, 0
	for _, ru := range line {
		w := 1
		if ru > 0xFFFF {
			w = 2
		}
		if u+w > units {
			break
		}
		u += w
		n++
	}
	return n
}
