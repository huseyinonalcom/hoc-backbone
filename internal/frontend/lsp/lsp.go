// Package lsp is the language server: full pipeline runs on
// save and on external file changes (debounced, superseding runs
// cancel), file-local diagnostics from buffer overlays on change, and
// freshness-aware graph diagnostics for every file with results, open
// or not.
package lsp

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/toolerror"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/watchmatch"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/ir"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/runout"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/scanset"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/version"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/watchset"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/lsprun"
	"github.com/huseyinonalcom/hoc-backbone/internal/pipeline/lspstart"
)

const (
	fullDebounce  = 1000 * time.Millisecond
	localDebounce = 250 * time.Millisecond
)

// sourceExtensions are the file extensions of every enabled language;
// creating or deleting such a file can change the scan set.
var sourceExtensions = func() map[string]bool {
	out := map[string]bool{}
	for _, exts := range scanset.Extensions {
		for _, ext := range exts {
			out[ext] = true
		}
	}
	return out
}()

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type docState struct {
	uri      string
	text     string
	version  int
	gen      atomic.Int64
	timer    *time.Timer
	local    []ir.Result
	localSup []ir.Result
	hasLocal bool
}

type server struct {
	root         string
	explicitRoot bool
	noHK         bool
	env          []string
	in           io.Reader
	out          io.Writer

	writeMu sync.Mutex
	mu      sync.Mutex
	// runWG counts scheduled full/local runs (one unit per timer,
	// balanced when a debounce replaces a pending timer). The loop
	// waits for it on exit/EOF so an in-flight run finishes
	// publishing before Serve returns.
	runWG       sync.WaitGroup
	docs        map[string]*docState
	started     bool
	empty       bool
	startedRoot string
	// encoding is the negotiated LSP position encoding:
	// "utf-16" (LSP default) or "utf-8" when the client offers it.
	encoding string
	// configPaths holds the absolute paths of config modules from
	// the last full run, for the didChangeWatchedFiles trigger.
	configPaths map[string]bool
	// Config-error reporting: initialized gates publishing (clients
	// may drop notifications sent before initialize completes), so
	// errors found during startup are held pending and flushed on
	// `initialized`. publishedConfig holds the diagnostics
	// currently published per config uri (a run can report several
	// errors); publish() re-attaches them so ordinary
	// per-document publishes never wipe them client-side.
	initialized     bool
	pendingConfig   []configDiagEntry
	publishedConfig map[string][]lspDiagnostic

	fullGen   atomic.Int64
	fullTimer *time.Timer
	lastFull  *lsprun.FullOutput
	lastIndex *graphIndex
	// graphURIs are the documents the last full run published
	// graph-wide results to, so the next run clears the ones that
	// no longer have any.
	graphURIs  map[string]bool
	shutdownOK bool

	// codegen is what the last full run's generators read; changes
	// to those files trigger a full run. dynWatch reports that the
	// client accepts watcher registrations, watchGlobs the globs
	// registered, and reqSeq numbers server requests.
	codegen    *watchset.Set
	dynWatch   bool
	watchGlobs []string
	reqSeq     int
}

// graphIndex is a full run's results grouped by file, each with its
// presentation range resolved once.
type graphIndex struct {
	hashes     map[string]string // scanned file -> contentHash
	kept       map[string][]placedResult
	suppressed map[string][]placedResult
}

type placedResult struct {
	r   ir.Result
	rng *ir.Range
}

func newGraphIndex(out *lsprun.FullOutput) *graphIndex {
	ix := &graphIndex{hashes: map[string]string{}, kept: map[string][]placedResult{}, suppressed: map[string][]placedResult{}}
	if out == nil || out.Doc == nil {
		return ix
	}
	for _, f := range out.Doc.Files {
		ix.hashes[f.Path] = f.ContentHash
	}
	place := func(into map[string][]placedResult, results []ir.Result) {
		for _, r := range results {
			if file, rng := resultFileRange(out, r); file != "" {
				into[file] = append(into[file], placedResult{r: r, rng: rng})
			}
		}
	}
	place(ix.kept, out.Kept)
	place(ix.suppressed, out.Suppressed)
	return ix
}

// Serve runs the LSP server over in/out and returns the
// process exit code. An empty configuration stays alive
// publishing no diagnostics and exits 0 on shutdown or EOF.
func Serve(root string, explicitRoot, noHousekeeping bool, env []string, in io.Reader, out io.Writer) int {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	s := &server{
		root:         root,
		explicitRoot: explicitRoot,
		noHK:         noHousekeeping,
		env:          env,
		in:           in,
		out:          out,
		docs:         map[string]*docState{},
		encoding:     "utf-16",
		configPaths:  map[string]bool{},
	}
	// An empty configuration publishes no diagnostics. The
	// server stays alive regardless (clients write shutdown to a
	// dead process otherwise); the startup root may still be
	// overridden by the initialize rootUri.
	s.startup(root)
	return s.loop()
}

// startup runs S0 and the config load for root; it reports the empty
// configuration.
func (s *server) startup(root string) bool {
	empty, terr := lspstart.Startup(root, s.noHK, s.env)
	if terr != nil {
		fmt.Fprintln(os.Stderr, "backbone: "+toolerror.Format(terr))
		s.reportConfigError(terr)
	}
	s.mu.Lock()
	s.started = true
	s.empty = empty
	s.startedRoot = root
	s.mu.Unlock()
	if !empty {
		// Startup: a full run in the background right away,
		// not only after `initialized`.
		s.scheduleFull(0)
	}
	return empty
}

func (s *server) loop() int {
	r := bufio.NewReader(s.in)
	for {
		body, err := readMessage(r)
		if err != nil {
			s.runWG.Wait()
			s.mu.Lock()
			empty := s.empty
			s.mu.Unlock()
			if s.shutdownOK || empty {
				return 0
			}
			return 1
		}
		var msg rpcMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			continue
		}
		exitNow, code := s.handle(msg)
		if exitNow {
			s.runWG.Wait()
			return code
		}
	}
}

func readMessage(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			n, err := strconv.Atoi(strings.TrimSpace(line[len("content-length:"):]))
			if err != nil {
				return nil, err
			}
			length = n
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

func (s *server) send(msg rpcMessage) {
	msg.JSONRPC = "2.0"
	body, err := json.Marshal(msg)
	if err != nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n", len(body))
	_, _ = s.out.Write(body)
}

func (s *server) reply(id json.RawMessage, value any) {
	b, err := json.Marshal(value)
	if err != nil {
		b = []byte("null")
	}
	s.send(rpcMessage{ID: id, Result: b})
}

func (s *server) replyError(id json.RawMessage, code int, message string) {
	s.send(rpcMessage{ID: id, Error: &rpcError{Code: code, Message: message}})
}

func (s *server) notify(method string, params any) {
	b, _ := json.Marshal(params)
	s.send(rpcMessage{Method: method, Params: b})
}

// handle dispatches one message; exitNow asks the loop to terminate
// with the returned code.
func (s *server) handle(msg rpcMessage) (bool, int) {
	isRequest := len(msg.ID) > 0 && string(msg.ID) != "null"
	if msg.Method == "" {
		return false, 0 // a response to a server request
	}
	switch msg.Method {
	case "initialize":
		resp, exitNow := s.onInitialize(msg.Params)
		s.reply(msg.ID, resp)
		return exitNow, 0
	case "initialized":
		s.mu.Lock()
		s.initialized = true
		pending := s.pendingConfig
		s.pendingConfig = nil
		started, empty := s.started, s.empty
		s.mu.Unlock()
		if len(pending) > 0 {
			s.publishConfigDiags(pending)
		}
		if started && !empty {
			s.scheduleFull(fullDebounce)
		}
		return false, 0
	case "shutdown":
		s.mu.Lock()
		s.shutdownOK = true
		s.mu.Unlock()
		s.reply(msg.ID, nil)
		return false, 0
	case "exit":
		if s.shutdownOK {
			return true, 0
		}
		return true, 1
	case "textDocument/didOpen":
		s.onDidOpen(msg.Params)
	case "textDocument/didChange":
		s.onDidChange(msg.Params)
	case "textDocument/didSave":
		s.onDidSave(msg.Params)
	case "textDocument/didClose":
		s.onDidClose(msg.Params)
	case "workspace/didChangeWatchedFiles":
		s.onDidChangeWatchedFiles(msg.Params)
	case "$/cancelRequest":
		// Superseding runs cancel their predecessors; nothing to do.
	case "backbone/rerun":
		// The client built an adapter the last run lacked.
		s.mu.Lock()
		started, empty := s.started, s.empty
		s.mu.Unlock()
		if started && !empty {
			s.scheduleFull(fullDebounce)
		}
	case "backbone/signatureAt":
		result, code, errmsg := s.onSignatureAt(msg.Params)
		if errmsg != "" {
			s.replyError(msg.ID, code, errmsg)
		} else {
			s.reply(msg.ID, result)
		}
		return false, 0
	default:
		if isRequest {
			s.replyError(msg.ID, -32601, "method not found: "+msg.Method)
		}
	}
	return false, 0
}

func (s *server) onInitialize(params json.RawMessage) (any, bool) {
	var p struct {
		RootURI      string `json:"rootUri"`
		RootPath     string `json:"rootPath"`
		Capabilities struct {
			General struct {
				PositionEncodings []string `json:"positionEncodings"`
			} `json:"general"`
			Workspace struct {
				DidChangeWatchedFiles struct {
					DynamicRegistration bool `json:"dynamicRegistration"`
				} `json:"didChangeWatchedFiles"`
			} `json:"workspace"`
		} `json:"capabilities"`
	}
	_ = json.Unmarshal(params, &p)
	s.mu.Lock()
	s.dynWatch = p.Capabilities.Workspace.DidChangeWatchedFiles.DynamicRegistration
	s.mu.Unlock()
	// Negotiate the position encoding; utf-8 only when the
	// client offers it, utf-16 otherwise (the LSP default).
	enc := "utf-16"
	for _, e := range p.Capabilities.General.PositionEncodings {
		if e == "utf-8" {
			enc = "utf-8"
			break
		}
	}
	s.mu.Lock()
	s.encoding = enc
	s.mu.Unlock()
	s.mu.Lock()
	if !s.explicitRoot {
		if p.RootURI != "" {
			if path := uriToPath(p.RootURI); path != "" {
				s.root = path
			}
		} else if p.RootPath != "" {
			s.root = p.RootPath
		}
	}
	root := s.root
	changed := s.startedRoot != root
	s.mu.Unlock()

	empty := false
	if changed {
		empty = s.startup(root)
	} else {
		s.mu.Lock()
		empty = s.empty
		s.mu.Unlock()
	}

	resp := map[string]any{
		"capabilities": map[string]any{
			"positionEncoding": enc,
			"textDocumentSync": map[string]any{
				"openClose": true,
				"change":    1, // Full
				// didSave drives the full run that re-reads the
				// config from disk; clients only send it when
				// save sync is advertised, and watched-file
				// events do not fire for open documents.
				"save": true,
			},
		},
		"serverInfo": map[string]any{"name": "backbone", "version": version.Version},
	}
	// An empty configuration stays alive publishing nothing;
	// exiting here would leave the client writing shutdown to a
	// dead process.
	_ = empty
	return resp, false
}

// --- URI helpers ---

func uriToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	p := u.Path
	// file:///C:/... → C:/...
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// pathKey canonicalizes an absolute path for equality checks:
// cleaned, and case-folded on Windows, where paths are
// case-insensitive. Clients send lowercase-drive URIs
// (file:///g%3A/...) while an explicit --root arrives as an
// uppercase-drive fsPath (G:\...), so exact-string comparison
// would miss watched-file changes on Windows.
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

func (s *server) uriToRel(uri string) string {
	abs := uriToPath(uri)
	if abs == "" {
		return ""
	}
	rel, err := filepath.Rel(s.root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// isConfigDoc reports whether uri is the root config or a config
// module a full run loaded. Edits there are validated as
// configuration, not as ordinary source buffers.
func (s *server) isConfigDoc(uri string) bool {
	abs := uriToPath(uri)
	if abs == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if pathKey(abs) == pathKey(filepath.Join(s.root, config.FileName)) {
		return true
	}
	return s.configPaths[pathKey(abs)]
}

func (s *server) relToAbs(rel string) string {
	return filepath.Join(s.root, filepath.FromSlash(rel))
}

// --- document sync ---

type textDocParam struct {
	TextDocument struct {
		URI        string `json:"uri"`
		LanguageID string `json:"languageId"`
		Version    int    `json:"version"`
		Text       string `json:"text"`
	} `json:"textDocument"`
}

func (s *server) onDidOpen(params json.RawMessage) {
	var p textDocParam
	if err := json.Unmarshal(params, &p); err != nil || p.TextDocument.URI == "" {
		return
	}
	s.mu.Lock()
	d := &docState{uri: p.TextDocument.URI, text: p.TextDocument.Text, version: p.TextDocument.Version}
	s.docs[d.uri] = d
	s.mu.Unlock()
	s.scheduleLocal(d)
	s.publish(d.uri)
	s.sendIRStatus()
}

func (s *server) onDidChange(params json.RawMessage) {
	var p struct {
		TextDocument struct {
			URI     string `json:"uri"`
			Version int    `json:"version"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Text string `json:"text"`
		} `json:"contentChanges"`
	}
	if err := json.Unmarshal(params, &p); err != nil || len(p.ContentChanges) == 0 {
		return
	}
	s.mu.Lock()
	d, ok := s.docs[p.TextDocument.URI]
	if ok {
		d.text = p.ContentChanges[len(p.ContentChanges)-1].Text
		d.version = p.TextDocument.Version
	}
	s.mu.Unlock()
	if ok {
		s.scheduleLocal(d)
	}
}

func (s *server) onDidSave(params json.RawMessage) {
	s.scheduleFull(fullDebounce)
}

// onDidChangeWatchedFiles schedules a debounced full run for changes
// made outside editor buffers (another tool, a checkout): a change to
// any config module the last full run loaded (or the root config
// file), a change to a scanned file, or a source file created or
// deleted under the root.
func (s *server) onDidChangeWatchedFiles(params json.RawMessage) {
	var p struct {
		Changes []struct {
			URI  string `json:"uri"`
			Type int    `json:"type"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	const fileChanged = 2
	s.mu.Lock()
	rootConfig := filepath.Join(s.root, config.FileName)
	hit := false
	for _, c := range p.Changes {
		abs := uriToPath(c.URI)
		if abs == "" {
			continue
		}
		if pathKey(abs) == pathKey(rootConfig) || s.configPaths[pathKey(abs)] {
			hit = true
			break
		}
		rel := s.uriToRel(c.URI)
		if rel == "" {
			continue
		}
		if watchmatch.Match(s.codegen, rel) {
			hit = true
			break
		}
		if c.Type == fileChanged {
			if s.lastIndex != nil {
				if _, scanned := s.lastIndex.hashes[rel]; scanned {
					hit = true
					break
				}
			}
			continue
		}
		if sourceExtensions[strings.ToLower(path.Ext(rel))] {
			hit = true
			break
		}
	}
	s.mu.Unlock()
	if hit {
		s.scheduleFull(fullDebounce)
	}
}

func (s *server) onDidClose(params json.RawMessage) {
	var p textDocParam
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}
	s.mu.Lock()
	if d, ok := s.docs[p.TextDocument.URI]; ok {
		if d.timer != nil && d.timer.Stop() {
			// Pending local run will never fire: balance its Add(1).
			s.runWG.Done()
		}
		delete(s.docs, p.TextDocument.URI)
	}
	s.mu.Unlock()
	// The file keeps its graph-wide results, now read against disk.
	s.publish(p.TextDocument.URI)
}

// --- full runs ---

func (s *server) scheduleFull(delay time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fullTimer != nil && s.fullTimer.Stop() {
		// Replaced before firing: balance its Add(1).
		s.runWG.Done()
	}
	seq := s.fullGen.Add(1)
	s.runWG.Add(1)
	s.fullTimer = time.AfterFunc(delay, func() {
		defer s.runWG.Done()
		s.runFull(seq)
	})
}

func (s *server) runFull(seq int64) {
	cancelled := func() bool { return s.fullGen.Load() > seq }
	out, err := lsprun.FullRun(lsprun.Request{Root: s.root, Emit: true, Cancelled: cancelled})
	if err != nil {
		if errors.Is(err, runout.Cancelled{}) {
			return
		}
		if s.fullGen.Load() != seq {
			return // superseded while running; a newer run reports
		}
		s.reportConfigError(err)
		return
	}
	if out == nil {
		return
	}
	if out.Empty {
		if s.fullGen.Load() == seq {
			s.clearConfigDiag()
		}
		return
	}
	s.mu.Lock()
	if s.fullGen.Load() != seq {
		s.mu.Unlock()
		return // superseded while running; a newer run publishes
	}
	s.lastFull = out
	s.lastIndex = newGraphIndex(out)
	s.codegen = out.Watch
	s.configPaths = map[string]bool{}
	for _, p := range out.ConfigPaths {
		s.configPaths[pathKey(p)] = true
	}
	// Every file with results gets them, open or not; files that had
	// results last time and open documents are republished too, so
	// fixed problems clear.
	showSup := out.Config != nil && out.Config.LSP != nil && out.Config.LSP.ShowSuppressed
	targets := map[string]bool{}
	for rel := range s.lastIndex.kept {
		targets[s.uriForRelLocked(rel)] = true
	}
	if showSup {
		for rel := range s.lastIndex.suppressed {
			targets[s.uriForRelLocked(rel)] = true
		}
	}
	uris := map[string]bool{}
	for uri := range s.graphURIs {
		uris[uri] = true
	}
	for uri := range targets {
		uris[uri] = true
	}
	for uri := range s.docs {
		uris[uri] = true
	}
	s.graphURIs = targets
	s.mu.Unlock()
	s.registerCodegenWatch()
	s.clearConfigDiag()
	ordered := make([]string, 0, len(uris))
	for uri := range uris {
		ordered = append(ordered, uri)
	}
	sort.Strings(ordered)
	for _, uri := range ordered {
		s.publish(uri)
	}
	s.sendIRStatus()
}

const codegenWatchID = "backbone/codegen-watch"

// registerCodegenWatch asks the client to watch the generator
// templates and outputs of the last full run, replacing an earlier
// registration when the globs changed. Clients only watch the source
// files they were configured with, so without it edits to a template
// or a generated file never reach the server.
func (s *server) registerCodegenWatch() {
	s.mu.Lock()
	if !s.dynWatch || s.codegen == nil || slices.Equal(s.codegen.Globs, s.watchGlobs) {
		s.mu.Unlock()
		return
	}
	old, globs := s.watchGlobs, s.codegen.Globs
	s.watchGlobs = globs
	root := s.root
	s.mu.Unlock()
	if len(old) > 0 {
		s.request("client/unregisterCapability", map[string]any{
			"unregisterations": []map[string]any{{"id": codegenWatchID, "method": "workspace/didChangeWatchedFiles"}},
		})
	}
	if len(globs) == 0 {
		return
	}
	base := pathToURI(root)
	watchers := make([]map[string]any, 0, len(globs))
	for _, g := range globs {
		watchers = append(watchers, map[string]any{"globPattern": map[string]any{"baseUri": base, "pattern": g}})
	}
	s.request("client/registerCapability", map[string]any{
		"registrations": []map[string]any{{
			"id":              codegenWatchID,
			"method":          "workspace/didChangeWatchedFiles",
			"registerOptions": map[string]any{"watchers": watchers},
		}},
	})
}

// request sends a server-to-client request; its response is ignored.
func (s *server) request(method string, params any) {
	s.mu.Lock()
	s.reqSeq++
	id := s.reqSeq
	s.mu.Unlock()
	b, _ := json.Marshal(params)
	s.send(rpcMessage{ID: json.RawMessage(fmt.Sprintf(`"backbone-%d"`, id)), Method: method, Params: b})
}

// uriForRelLocked returns the URI to publish rel under: an open
// document's own URI when one maps to rel, else a file URI. s.mu is held.
func (s *server) uriForRelLocked(rel string) string {
	for uri := range s.docs {
		if s.uriToRel(uri) == rel {
			return uri
		}
	}
	return pathToURI(s.relToAbs(rel))
}

// docForLocked returns the open document for uri, matching by path so
// the client's URI spelling and a server-built one find the same buffer.
// s.mu is held.
func (s *server) docForLocked(uri string) *docState {
	if d, ok := s.docs[uri]; ok {
		return d
	}
	key := pathKey(uriToPath(uri))
	for docURI, d := range s.docs {
		if pathKey(uriToPath(docURI)) == key {
			return d
		}
	}
	return nil
}

// sendIRStatus reports the age and freshness of the last full run.
// Fresh means every open buffer matches its file in the
// last full IR.
func (s *server) sendIRStatus() {
	s.mu.Lock()
	last, ix := s.lastFull, s.lastIndex
	docs := make([]*docState, 0, len(s.docs))
	for _, d := range s.docs {
		docs = append(docs, d)
	}
	s.mu.Unlock()
	if last == nil {
		return
	}
	fresh := true
	for _, d := range docs {
		if !s.bufferFresh(ix, d) {
			fresh = false
		}
	}
	s.notify("backbone/irStatus", map[string]any{
		"runId":      last.RunID,
		"ageMs":      time.Since(last.FinishedAt).Milliseconds(),
		"fresh":      fresh,
		"finishedAt": last.FinishedAt.UnixMilli(),
		"languages":  last.Languages,
	})
}

func (s *server) bufferFresh(ix *graphIndex, d *docState) bool {
	rel := s.uriToRel(d.uri)
	if rel == "" || ix == nil {
		return true
	}
	hash, inScan := ix.hashes[rel]
	if !inScan {
		return true // outside the scan set: nothing to be stale against
	}
	s.mu.Lock()
	text := d.text
	s.mu.Unlock()
	return contentHash(text) == hash
}

// --- file-local runs ---

func (s *server) scheduleLocal(d *docState) {
	d.gen.Add(1)
	s.mu.Lock()
	if d.timer != nil && d.timer.Stop() {
		// Replaced before firing: balance its Add(1).
		s.runWG.Done()
	}
	seq := d.gen.Load()
	s.runWG.Add(1)
	d.timer = time.AfterFunc(localDebounce, func() {
		defer s.runWG.Done()
		s.runLocal(d, seq)
	})
	s.mu.Unlock()
}

func (s *server) runLocal(d *docState, seq int64) {
	s.mu.Lock()
	if _, ok := s.docs[d.uri]; !ok {
		s.mu.Unlock()
		return
	}
	text := d.text
	s.mu.Unlock()
	rel := s.uriToRel(d.uri)
	if rel == "" {
		return
	}
	overlays := map[string][]byte{s.relToAbs(rel): []byte(text)}
	cancelled := func() bool { return d.gen.Load() > seq }
	out, err := lsprun.FullRun(lsprun.Request{Root: s.root, Overlays: overlays, Cancelled: cancelled})
	if err != nil {
		// An invalid edit to the config document itself must
		// warn in the buffer; other run errors stay silent here
		// (the next full run reports them). Superseded runs
		// report nothing, like runFull.
		if s.isConfigDoc(d.uri) && !errors.Is(err, runout.Cancelled{}) && d.gen.Load() == seq {
			s.reportConfigError(err)
		}
		return
	}
	if out == nil || out.Empty || out.Config == nil {
		if out != nil && out.Empty && s.isConfigDoc(d.uri) {
			// Buffer is a valid empty configuration.
			s.clearConfigDiag()
			s.publish(d.uri)
		}
		return
	}
	if s.isConfigDoc(d.uri) {
		// The buffer now evaluates as a valid configuration:
		// drop any config diagnostic an earlier edit raised.
		s.clearConfigDiag()
	}
	kept, sup := fileLocalResults(out, rel)
	s.mu.Lock()
	if d.gen.Load() != seq {
		s.mu.Unlock()
		return
	}
	if _, ok := s.docs[d.uri]; !ok {
		s.mu.Unlock()
		return
	}
	d.local = kept
	d.localSup = sup
	d.hasLocal = true
	s.mu.Unlock()
	s.publish(d.uri)
}

// --- diagnostics publishing ---

type lspPos struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type lspRange struct {
	Start lspPos `json:"start"`
	End   lspPos `json:"end"`
}

type lspDiagnostic struct {
	Range    lspRange `json:"range"`
	Severity int      `json:"severity"`
	Code     string   `json:"code"`
	Source   string   `json:"source"`
	Message  string   `json:"message"`
	Tags     []int    `json:"tags,omitempty"`
}

// toLSPRange converts a kernel range (1-based lines and code-point
// columns) to LSP positions in the negotiated encoding, using
// the buffer lines when available.
func toLSPRange(r *ir.Range, lines []string, enc string) lspRange {
	if r == nil {
		return lspRange{}
	}
	clamp := func(v int) int {
		if v < 1 {
			return 0
		}
		return v - 1
	}
	return lspRange{
		Start: lspPos{Line: clamp(r.Start[0]), Character: convertCol(lines, r.Start[0], r.Start[1], enc)},
		End:   lspPos{Line: clamp(r.End[0]), Character: convertCol(lines, r.End[0], r.End[1], enc)},
	}
}

// convertCol maps a 1-based code-point column on a 1-based line to
// an offset in the negotiated encoding's units. Lines beyond the
// buffer fall back to the code-point offset.
func convertCol(lines []string, line1, col1 int, enc string) int {
	cp := col1 - 1
	if cp < 0 {
		cp = 0
	}
	if line1 < 1 || line1 > len(lines) {
		return cp
	}
	runes := []rune(lines[line1-1])
	if cp > len(runes) {
		cp = len(runes)
	}
	n := 0
	for _, ru := range runes[:cp] {
		switch enc {
		case "utf-8":
			n += utf8.RuneLen(ru)
		default: // utf-16
			if ru > 0xFFFF {
				n += 2
			} else {
				n++
			}
		}
	}
	return n
}

func severityOf(r ir.Result, suppressed bool) int {
	if suppressed {
		return 4 // Hint
	}
	switch r.Severity {
	case "error":
		return 1
	case "warning":
		return 2
	default:
		return 3
	}
}

// pathToURI renders an absolute filesystem path as a file URI.
func pathToURI(abs string) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/x → /C:/x
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// configErrorDiag maps a run-stopping tool error to a diagnostic on
// the config file that caused it (the root config when the error
// names no file, as most validation errors do not). When the file is
// open in the client, its exact document URI is reused so the
// diagnostic attaches to the editor buffer. Non-tool errors report
// ok=false.
func (s *server) configErrorDiag(err error) (string, lspDiagnostic, bool) {
	var te *diagnostics.ToolError
	if !errors.As(err, &te) {
		return "", lspDiagnostic{}, false
	}
	file := te.File
	if file == "" {
		file = filepath.Join(s.root, config.FileName)
	} else if !filepath.IsAbs(file) {
		file = filepath.Join(s.root, file)
	}
	uri := pathToURI(file)
	s.mu.Lock()
	for docURI := range s.docs {
		if pathKey(uriToPath(docURI)) == pathKey(file) {
			uri = docURI
			break
		}
	}
	s.mu.Unlock()
	line, ch := 0, 0
	if te.Line > 0 {
		line = te.Line - 1
		if te.Col > 0 {
			ch = te.Col - 1
		}
	}
	msg := te.ID + ": " + te.Message
	return uri, lspDiagnostic{
		Range: lspRange{
			Start: lspPos{Line: line, Character: ch},
			End:   lspPos{Line: line, Character: ch + 1},
		},
		Severity: 1,
		Code:     te.ID,
		Source:   "backbone",
		Message:  msg,
	}, true
}

// configDiagEntry is one config diagnostic and the URI it
// publishes on.
type configDiagEntry struct {
	uri  string
	diag lspDiagnostic
}

// configErrorDiags converts an error to one diagnostic entry per
// reported problem: a ToolError publishes itself and every More
// sibling, each on its own responsible file.
func (s *server) configErrorDiags(err error) []configDiagEntry {
	var te *diagnostics.ToolError
	if !errors.As(err, &te) {
		return nil
	}
	var out []configDiagEntry
	for _, one := range append([]*diagnostics.ToolError{te}, te.More...) {
		if uri, diag, ok := s.configErrorDiag(one); ok {
			out = append(out, configDiagEntry{uri: uri, diag: diag})
		}
	}
	return out
}

// reportConfigError surfaces a run-stopping error (invalid config)
// as diagnostics on the responsible config file, instead of
// dropping it silently. Before `initialized` the diagnostics are
// held pending, since clients may drop early notifications.
func (s *server) reportConfigError(err error) {
	entries := s.configErrorDiags(err)
	if len(entries) == 0 {
		return
	}
	s.mu.Lock()
	if !s.initialized {
		s.pendingConfig = entries
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.publishConfigDiags(entries)
}

// publishConfigDiags publishes the given config diagnostics
// grouped per URI, clearing any previously published set on URIs
// no longer carrying errors, and mirrors each error to the
// client's log output and the status bar signal.
func (s *server) publishConfigDiags(entries []configDiagEntry) {
	grouped := make(map[string][]lspDiagnostic, len(entries))
	var order []string
	for _, e := range entries {
		if _, seen := grouped[e.uri]; !seen {
			order = append(order, e.uri)
		}
		grouped[e.uri] = append(grouped[e.uri], e.diag)
	}
	s.mu.Lock()
	prev := s.publishedConfig
	s.publishedConfig = grouped
	s.mu.Unlock()
	for uri := range prev {
		if _, still := grouped[uri]; !still {
			s.notify("textDocument/publishDiagnostics", map[string]any{
				"uri":         uri,
				"diagnostics": []lspDiagnostic{},
			})
		}
	}
	for _, uri := range order {
		s.notify("textDocument/publishDiagnostics", map[string]any{
			"uri":         uri,
			"diagnostics": grouped[uri],
		})
	}
	for _, e := range entries {
		s.notify("window/logMessage", map[string]any{
			"type":    1, // Error
			"message": "backbone: " + e.diag.Message,
		})
		s.notify("backbone/irStatus", map[string]any{
			"fresh": false,
			"error": e.diag.Message,
		})
	}
}

// clearConfigDiag removes previously published config diagnostics
// after a successful run.
func (s *server) clearConfigDiag() {
	s.mu.Lock()
	uris := make(map[string]bool, len(s.publishedConfig))
	for uri := range s.publishedConfig {
		uris[uri] = true
	}
	for _, e := range s.pendingConfig {
		uris[e.uri] = true
	}
	s.publishedConfig = nil
	s.pendingConfig = nil
	initialized := s.initialized
	s.mu.Unlock()
	if initialized {
		for uri := range uris {
			s.notify("textDocument/publishDiagnostics", map[string]any{
				"uri":         uri,
				"diagnostics": []lspDiagnostic{},
			})
		}
	}
}

// configDiagsFor returns the stored (or startup-pending) config
// diagnostics for uri, if that document is a config file
// currently carrying any.
func (s *server) configDiagsFor(uri string) []lspDiagnostic {
	key := pathKey(uriToPath(uri))
	s.mu.Lock()
	defer s.mu.Unlock()
	lookup := func(entries map[string][]lspDiagnostic) []lspDiagnostic {
		if diags, ok := entries[uri]; ok {
			return append([]lspDiagnostic{}, diags...)
		}
		for storedURI, diags := range entries {
			if pathKey(uriToPath(storedURI)) == key {
				return append([]lspDiagnostic{}, diags...)
			}
		}
		return nil
	}
	if s.publishedConfig != nil {
		if diags := lookup(s.publishedConfig); diags != nil {
			return diags
		}
	}
	grouped := make(map[string][]lspDiagnostic, len(s.pendingConfig))
	for _, e := range s.pendingConfig {
		grouped[e.uri] = append(grouped[e.uri], e.diag)
	}
	return lookup(grouped)
}

// publish sends the complete diagnostic set for uri: config
// diagnostics, file-local results of an open buffer, and the last full
// run's graph-wide results for the file. An open file is read from its
// buffer and a closed one from disk; either way the text is what
// freshness and position encoding are judged against.
func (s *server) publish(uri string) {
	// A config diagnostic on this document rides along with
	// every publish: publishDiagnostics replaces the whole set
	// per URI, so an ordinary empty publish would wipe it.
	extra := s.configDiagsFor(uri)
	s.mu.Lock()
	d := s.docForLocked(uri)
	last, ix := s.lastFull, s.lastIndex
	enc := s.encoding
	var text string
	var local, localSup []ir.Result
	hasLocal := false
	if d != nil {
		text, local, localSup, hasLocal = d.text, d.local, d.localSup, d.hasLocal
	}
	s.mu.Unlock()
	diags := []lspDiagnostic{}
	diags = append(diags, extra...)
	send := func() {
		s.notify("textDocument/publishDiagnostics", map[string]any{"uri": uri, "diagnostics": diags})
	}
	rel := s.uriToRel(uri)
	if last == nil || ix == nil || rel == "" {
		send()
		return
	}
	fileHash, inScan := ix.hashes[rel]
	if !inScan && len(ix.kept[rel]) == 0 && len(ix.suppressed[rel]) == 0 {
		send()
		return
	}
	if d == nil || !inScan {
		b, err := os.ReadFile(s.relToAbs(rel))
		if err != nil {
			send() // deleted since the run; the next run settles it
			return
		}
		if d == nil {
			text = string(b)
		}
		// Files outside the scan (generator outputs) have no
		// IR hash; the run read them from disk, so an open buffer is
		// fresh while it matches the disk.
		if !inScan {
			fileHash = contentHash(string(b))
		}
	}
	cfg := last.Config
	showSup := cfg != nil && cfg.LSP != nil && cfg.LSP.ShowSuppressed
	mode := "withholdStaleFiles"
	if cfg != nil && cfg.LSP != nil && cfg.LSP.GraphDiagnostics != "" {
		mode = cfg.LSP.GraphDiagnostics
	}
	fresh := contentHash(text) == fileHash
	lines := strings.Split(text, "\n")
	if hasLocal {
		for _, r := range local {
			diags = append(diags, toDiagnostic(r, false, "", lines, enc))
		}
		if showSup {
			for _, r := range localSup {
				diags = append(diags, toDiagnostic(r, true, "", lines, enc))
			}
		}
	}
	if mode != "off" && (fresh || mode == "showStale") {
		suffix := ""
		if !fresh {
			suffix = " (stale)"
		}
		for _, p := range ix.kept[rel] {
			diags = append(diags, toDiagnosticRange(p.r, false, suffix, p.rng, lines, enc))
		}
		if showSup {
			for _, p := range ix.suppressed[rel] {
				diags = append(diags, toDiagnosticRange(p.r, true, suffix, p.rng, lines, enc))
			}
		}
	}
	send()
}

// resultFileRange resolves the file a result belongs to and its
// range: the result's own file/range win;
// backbone-id-only results fall back to the last full IR's node (or
// declaration) for both.
func resultFileRange(last *lsprun.FullOutput, r ir.Result) (string, *ir.Range) {
	file, rng := r.File, r.Range
	if last == nil || last.Doc == nil {
		return file, rng
	}
	if r.BackboneID != "" && (file == "" || rng == nil) {
		for i := range last.Doc.Nodes {
			n := &last.Doc.Nodes[i]
			if n.BackboneID == r.BackboneID {
				if file == "" {
					file = n.File
				}
				// The node's range only locates results in its own
				// file (a generator output names the node elsewhere).
				if rng == nil && file == n.File {
					nr := n.Range
					rng = &nr
				}
				break
			}
		}
	}
	if file == "" && r.Declaration != "" {
		for _, f := range last.Doc.Files {
			for i := range f.Declarations {
				if f.Declarations[i].ID == r.Declaration {
					file = f.Path
					if rng == nil {
						dr := f.Declarations[i].Range
						rng = &dr
					}
					break
				}
			}
			if file != "" {
				break
			}
		}
	}
	if file == "" && r.BackboneID != "" {
		for _, f := range last.Doc.Files {
			for i := range f.Declarations {
				if f.Declarations[i].BackboneID == r.BackboneID {
					file = f.Path
					if rng == nil {
						dr := f.Declarations[i].Range
						rng = &dr
					}
					break
				}
			}
			if file != "" {
				break
			}
		}
	}
	return file, rng
}

func toDiagnostic(r ir.Result, suppressed bool, suffix string, lines []string, enc string) lspDiagnostic {
	return toDiagnosticRange(r, suppressed, suffix, r.Range, lines, enc)
}

func toDiagnosticRange(r ir.Result, suppressed bool, suffix string, rng *ir.Range, lines []string, enc string) lspDiagnostic {
	d := lspDiagnostic{
		Range:    toLSPRange(rng, lines, enc),
		Severity: severityOf(r, suppressed),
		Code:     r.Code,
		Source:   "backbone",
		Message:  r.Message + suffix,
	}
	if suppressed {
		d.Tags = []int{1} // Unnecessary
	}
	return d
}

func contentHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// --- file-local eligibility ---

// fileLocalResults filters a pipeline evaluation to the results a
// file-local recompute may publish for rel: broken-code diagnostics,
// directory containment results, and declaration/file rules
// that read no graph-wide paths.
func fileLocalResults(out *lsprun.FullOutput, rel string) (kept, suppressed []ir.Result) {
	cfg := out.Config
	dirIDs := map[string]bool{}
	eligible := map[string]bool{}
	if cfg != nil {
		for _, e := range cfg.Directories {
			dirIDs[e.ID] = true
		}
		for _, r := range cfg.Rules {
			if ruleFileLocal(&r) {
				eligible[r.ID] = true
			}
		}
	}
	keep := func(r ir.Result) bool {
		if r.File != rel {
			return false
		}
		if r.Class == "brokenCode" {
			return true
		}
		if dirIDs[r.RuleID] {
			return true
		}
		return eligible[r.RuleID]
	}
	for _, r := range out.Kept {
		if keep(r) {
			kept = append(kept, r)
		}
	}
	for _, r := range out.Suppressed {
		if keep(r) {
			suppressed = append(suppressed, r)
		}
	}
	return kept, suppressed
}

var graphRoots = map[string]bool{
	"caller": true, "callee": true, "edge": true, "rule": true, "repo": true,
}

var valuePlaceholder = regexp.MustCompile(`\{value:([^}]+)\}`)

// pathReadsGraph reports whether a path reads graph-wide data:
// a caller/callee/edge/rule/repo root, or a derived/tags segment.
func pathReadsGraph(p string) bool {
	segs := strings.FieldsFunc(p, func(r rune) bool {
		return r == '.' || r == '[' || r == ']'
	})
	for i, seg := range segs {
		seg = strings.Trim(strings.TrimSpace(seg), "\"'")
		if i == 0 && graphRoots[seg] {
			return true
		}
		if seg == "derived" || seg == "tags" {
			return true
		}
	}
	return false
}

func predicatePaths(p *config.Predicate, out *[]string) {
	if p == nil {
		return
	}
	for i := range p.AllOf {
		predicatePaths(&p.AllOf[i], out)
	}
	for i := range p.AnyOf {
		predicatePaths(&p.AnyOf[i], out)
	}
	if p.Not != nil {
		predicatePaths(p.Not, out)
	}
	if p.Operand != "" {
		*out = append(*out, p.Operand)
	}
	if len(p.Value) > 0 {
		var v any
		if err := json.Unmarshal(p.Value, &v); err == nil {
			if m, ok := v.(map[string]any); ok {
				if ref, isRef := m["$ref"].(string); isRef {
					*out = append(*out, ref)
				}
			}
		}
	}
}

// ruleFileLocal reports whether a declaration/file rule's predicate
// and message read no graph-wide paths.
func ruleFileLocal(r *config.Rule) bool {
	if r.On != "declaration" && r.On != "file" {
		return false
	}
	var paths []string
	predicatePaths(r.Condition.Where, &paths)
	for _, m := range valuePlaceholder.FindAllStringSubmatch(r.Result.Message, -1) {
		paths = append(paths, m[1])
	}
	for _, p := range paths {
		if pathReadsGraph(p) {
			return false
		}
	}
	return true
}
