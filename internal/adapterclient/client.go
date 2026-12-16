package adapterclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/internal/ir"
)

// DefaultTimeoutSeconds is the §6.4 adapter request timeout default.
const DefaultTimeoutSeconds = 600

// LocateBridge returns the adapter-bridge executable and the
// locations tried. The kernel talks only to the bridge; the
// bridge routes each request to a payload by language. Order:
// the absolute path in BACKBONE_ADAPTER_BRIDGE, then
// adapter-bridge beside the kernel executable, then
// adapter-bridge on PATH (PATHEXT extensions on Windows).
func LocateBridge(kernelExe string, env []string) (string, []string) {
	var tried []string
	if v := getenv(env, "BACKBONE_ADAPTER_BRIDGE"); v != "" {
		tried = append(tried, v)
		if filepath.IsAbs(v) && isFile(v) {
			return v, tried
		}
	}
	name := bridgeExeName()
	if kernelExe != "" {
		cand := filepath.Join(filepath.Dir(kernelExe), name)
		tried = append(tried, cand)
		if isFile(cand) {
			return cand, tried
		}
	}
	pathEnv := getenv(env, "PATH")
	if pathEnv == "" {
		pathEnv = os.Getenv("PATH")
	}
	for _, dir := range strings.Split(pathEnv, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		for _, cand := range pathCandidates(dir, env) {
			tried = append(tried, cand)
			if isFile(cand) {
				return cand, tried
			}
		}
	}
	return "", tried
}

func bridgeExeName() string {
	name := "adapter-bridge"
	if isWindows() {
		name += ".exe"
	}
	return name
}

func pathCandidates(dir string, env []string) []string {
	base := filepath.Join(dir, "adapter-bridge")
	if !isWindows() {
		return []string{base}
	}
	exts := pathext(env)
	out := []string{base + ".exe"}
	for _, ext := range exts {
		if strings.EqualFold(ext, ".exe") {
			continue
		}
		out = append(out, base+ext)
	}
	out = append(out, base)
	return out
}

func pathext(env []string) []string {
	v := getenv(env, "PATHEXT")
	if v == "" {
		v = os.Getenv("PATHEXT")
	}
	if v == "" {
		return []string{".COM", ".EXE", ".BAT", ".CMD"}
	}
	return strings.Split(v, ";")
}

func isWindows() bool { return filepath.Separator == '\\' }

// DescribeStatus is the §6.4 gating outcome for one adapter.
type DescribeStatus string

const (
	DescribeOK           DescribeStatus = "ok"
	DescribeMissing      DescribeStatus = "missing"
	DescribeIncompatible DescribeStatus = "incompatible"
)

// CheckDescribe gates a --describe result for lang (§6.4): a missing
// toolchain is "missing"; a failed describe, protocol mismatch, or
// language mismatch is "incompatible".
func CheckDescribe(d *Describe, err error, lang string) DescribeStatus {
	if err != nil || d == nil {
		return DescribeIncompatible
	}
	if d.Protocol != ProtocolVersion || d.Language != lang {
		return DescribeIncompatible
	}
	if d.Toolchain == nil {
		return DescribeMissing
	}
	return DescribeOK
}

// TransportError is an adapter request failure (§6.4): the adapter
// exited non-zero, timed out, or violated §6.5. Kind is one of
// "crash", "timeout", "violation". Records received before the
// failure are returned alongside it.
type TransportError struct {
	Kind   string
	Msg    string
	Stderr string
}

func (e *TransportError) Error() string { return e.Msg }

// Harvest runs one harvest request (§6.5) through the bridge for
// lang and validates the NDJSON record order. On failure it
// returns the records received so far with a *TransportError
// (§6.4: valid records are kept).
func Harvest(bridge, lang string, req HarvestRequest, timeoutSeconds int) ([]HarvestRecord, error) {
	return HarvestContext(context.Background(), bridge, lang, req, timeoutSeconds)
}

// HarvestContext is Harvest with a caller context: cancelling ctx
// kills the bridge process (the payload child then exits on its
// broken pipe), so superseded LSP runs stop harvesting instead of
// running to completion (§22.3 cancellation).
func HarvestContext(ctx context.Context, bridge, lang string, req HarvestRequest, timeoutSeconds int) ([]HarvestRecord, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error()}
	}
	records, terr := runNDJSON(ctx, bridge, lang, "harvest", req.RepoRoot, timeoutSeconds, body)
	if terr != nil {
		return records, terr
	}
	if verr := validateHarvest(records, req); verr != nil {
		return records, verr
	}
	return records, nil
}

// Parse runs the parse operation (§6.5) for lang through the
// bridge in the caller's working directory. Parse requests carry
// no repoRoot, so callers that resolve files against a repository
// root should use ParseInDir.
func Parse(bridge, lang string, req ParseRequest, timeoutSeconds int) ([]ParseRecord, error) {
	return ParseInDir(bridge, lang, "", req, timeoutSeconds)
}

// ParseInDir runs the parse operation for lang through the bridge
// with the payload's working directory set to dir, so relative
// request files resolve there.
func ParseInDir(bridge, lang, dir string, req ParseRequest, timeoutSeconds int) ([]ParseRecord, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error()}
	}
	raw, terr := runNDJSONLines(context.Background(), bridge, lang, "parse", dir, timeoutSeconds, body)
	if terr != nil {
		return nil, terr
	}
	var out []ParseRecord
	seenEnd := false
	for i, line := range raw {
		var rec ParseRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			return out, &TransportError{Kind: "violation", Msg: fmt.Sprintf("parse record %d: %v", i, err)}
		}
		if seenEnd {
			return out, &TransportError{Kind: "violation", Msg: "parse record after end"}
		}
		out = append(out, rec)
		seenEnd = rec.Record == "end"
	}
	if !seenEnd || len(out) == 0 || out[len(out)-1].Record != "end" {
		return out, &TransportError{Kind: "violation", Msg: "parse response missing end record"}
	}
	end := out[len(out)-1]
	files := out[:len(out)-1]
	if end.Files != len(files) {
		return out, &TransportError{Kind: "violation", Msg: fmt.Sprintf("parse end files=%d but %d syntax records", end.Files, len(files))}
	}
	for i, f := range files {
		if f.Record != "syntax" || i >= len(req.Files) || f.Path != req.Files[i] {
			return out, &TransportError{Kind: "violation", Msg: fmt.Sprintf("parse syntax record %d out of order", i)}
		}
	}
	return out, nil
}

// SignatureAt runs the signatureAt operation (§7.5): resolve the
// tracked-type signature of the trackable function at the
// request position. The adapter answers with exactly one
// SignatureRecord line; a resolution failure rides in its Error
// field, not in the transport error.
func SignatureAt(bridge, lang string, req SignatureRequest, timeoutSeconds int) (*SignatureRecord, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error()}
	}
	raw, terr := runNDJSONLines(context.Background(), bridge, lang, "signatureAt", req.RepoRoot, timeoutSeconds, body)
	if terr != nil {
		return nil, terr
	}
	if len(raw) != 1 {
		return nil, &TransportError{Kind: "violation", Msg: fmt.Sprintf("signatureAt response has %d records, want 1", len(raw))}
	}
	var rec SignatureRecord
	if err := json.Unmarshal(raw[0], &rec); err != nil {
		return nil, &TransportError{Kind: "violation", Msg: fmt.Sprintf("signatureAt record: %v", err)}
	}
	return &rec, nil
}

// DescribeAdapter runs `<bridge> <lang> --describe` and decodes
// the object the payload prints.
func DescribeAdapter(bridge, lang string) (*Describe, error) {
	cmd := exec.Command(bridge, lang, "--describe")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return DecodeDescribe(out)
}

func runNDJSON(ctx context.Context, bridge, lang, op, dir string, timeoutSeconds int, body []byte) ([]HarvestRecord, error) {
	lines, terr := runNDJSONLines(ctx, bridge, lang, op, dir, timeoutSeconds, body)
	var out []HarvestRecord
	for i, line := range lines {
		var rec HarvestRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			if terr != nil {
				return out, terr
			}
			return out, &TransportError{Kind: "violation", Msg: fmt.Sprintf("record %d: %v", i, err)}
		}
		out = append(out, rec)
	}
	if terr != nil {
		return out, terr
	}
	return out, nil
}

func runNDJSONLines(parent context.Context, bridge, lang, op, dir string, timeoutSeconds int, body []byte) ([][]byte, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = DefaultTimeoutSeconds
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bridge, lang, op)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin = bytes.NewReader(body)
	var stderrBuf cappedBuffer
	cmd.Stderr = &stderrBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error(), Stderr: stderrBuf.String()}
	}
	if err := cmd.Start(); err != nil {
		return nil, &TransportError{Kind: "crash", Msg: err.Error(), Stderr: stderrBuf.String()}
	}
	var lines [][]byte
	reader := bufio.NewReaderSize(stdout, 1<<20)
	for {
		line, rerr := reader.ReadBytes('\n')
		trimmed := bytes.TrimRight(line, "\r\n")
		if len(bytes.TrimSpace(trimmed)) > 0 {
			cp := make([]byte, len(trimmed))
			copy(cp, trimmed)
			lines = append(lines, cp)
		}
		if rerr != nil {
			if rerr != io.EOF {
				_ = cmd.Wait()
				return lines, &TransportError{Kind: "crash", Msg: rerr.Error(), Stderr: stderrBuf.String()}
			}
			break
		}
	}
	werr := cmd.Wait()
	if ctx.Err() != nil {
		return lines, &TransportError{Kind: "timeout", Msg: fmt.Sprintf("adapter %s timed out after %ds", op, timeoutSeconds), Stderr: stderrBuf.String()}
	}
	if werr != nil {
		return lines, &TransportError{Kind: "crash", Msg: fmt.Sprintf("adapter %s exited: %v", op, werr), Stderr: stderrBuf.String()}
	}
	return lines, nil
}

func validateHarvest(records []HarvestRecord, req HarvestRequest) error {
	violation := func(format string, args ...any) error {
		return &TransportError{Kind: "violation", Msg: fmt.Sprintf(format, args...)}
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

func diagnosticKeyOf(rec HarvestRecord) diagnosticKey {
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

// SortDiagnostics sorts diagnostic records per §6.5 (path,
// range.start, id; file-less first). Exported for producers that
// reuse the transport ordering.
func SortDiagnostics(recs []HarvestRecord) {
	sort.SliceStable(recs, func(i, j int) bool {
		return diagKeyLess(diagnosticKeyOf(recs[i]), diagnosticKeyOf(recs[j]))
	})
}

type cappedBuffer struct {
	buf bytes.Buffer
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	const capBytes = 1 << 20
	if c.buf.Len() < capBytes {
		room := capBytes - c.buf.Len()
		if len(p) > room {
			p = p[:room]
		}
		_, _ = c.buf.Write(p)
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string { return c.buf.String() }

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func getenv(env []string, key string) string {
	prefix := key + "="
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			return strings.TrimPrefix(e, prefix)
		}
	}
	return ""
}
