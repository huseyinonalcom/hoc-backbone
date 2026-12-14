// Package lsp is the language server (§22.3).
package lsp

import "github.com/hoc/backbone/internal/stub"

// Serve speaks LSP over stdio.
//
// TODO(§22.3): housekeeping once at startup, debounced full runs, file-local
// results from buffer overlays, graphDiagnostics freshness, quickfix code
// actions. On an empty configuration the process runs S0, S1, and S11 and
// exits 0 without publishing diagnostics (§2.3); that path lives in lifecycle.
func Serve() error {
	return stub.TODO("§22.3", "LSP server")
}
