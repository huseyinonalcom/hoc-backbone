// Package fix invokes fix commands (§21).
package fix

import "github.com/hoc/backbone/internal/stub"

// Request is the stdin document of a cli fix command (§21).
type Request struct {
	IRVersion  string `json:"irVersion"`
	Result     any    `json:"result"`
	RepoRoot   string `json:"repoRoot"`
	ConfigPath string `json:"configPath"`
	DryRun     bool   `json:"dryRun"`
}

// Apply runs the commands for a fix invocation.
//
// TODO(§21): builtin prep, add-ignore, and remove-ignore; cli argv; lsp
// commands are skipped on the CLI. One command per result, then re-run
// without hooks. --dry-run prints diffs and does not re-run.
func Apply(dryRun bool) error {
	return stub.TODO("§21", "fix commands")
}
