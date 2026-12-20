package housekeep

import (
	"os"
	"path/filepath"

	"github.com/huseyinonalcom/hoc-backbone/internal/lib/atomicwrite"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/gitblock"
	"github.com/huseyinonalcom/hoc-backbone/internal/lib/modresolve"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/config"
	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Mode selects the housekeeping step.
type Mode int

const (
	// Bootstrap keeps the managed .gitignore block and creates the
	// configuration file (with its .gitignore line) when missing.
	Bootstrap Mode = iota
	// DropConfigLine removes the generated-config line from the
	// managed block once the configuration is no longer empty.
	DropConfigLine
)

// Housekeep runs one housekeeping step in root.
func Housekeep(root string, mode Mode) *diagnostics.ToolError {
	if mode == DropConfigLine {
		return dropConfigLine(root)
	}
	return s0(root)
}
func s0(root string) *diagnostics.ToolError {
	gitPath := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(gitPath)
	if err != nil && !os.IsNotExist(err) {
		return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot read .gitignore: " + err.Error()}
	}
	content := string(raw)
	if _, terr := gitblock.Apply(content, gitblock.Keep); terr != nil {
		return terr
	}
	configPath := filepath.Join(root, config.FileName)
	_, statErr := os.Stat(configPath)
	created := false
	if statErr != nil {
		if !os.IsNotExist(statErr) {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: statErr.Error()}
		}
		tmpl := config.UntypedTemplate
		if resolveBackbonePackage(root) {
			tmpl = config.TypedTemplate
		}
		if err := atomicwrite.Write(configPath, []byte(tmpl)); err != nil {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot write " + config.FileName + ": " + err.Error()}
		}
		created = true
	}
	mode := gitblock.Keep
	if created {
		mode = gitblock.Add
	}
	next, terr := gitblock.Apply(content, mode)
	if terr != nil {
		return terr
	}
	if next != content {
		if err := atomicwrite.Write(gitPath, []byte(next)); err != nil {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot write .gitignore: " + err.Error()}
		}
	}
	return nil
}

func dropConfigLine(root string) *diagnostics.ToolError {
	gitPath := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(gitPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot read .gitignore: " + err.Error()}
	}
	next, terr := gitblock.Apply(string(raw), gitblock.Drop)
	if terr != nil {
		return terr
	}
	if next != string(raw) {
		if err := atomicwrite.Write(gitPath, []byte(next)); err != nil {
			return &diagnostics.ToolError{ID: "backbone/tool/io", Message: "cannot write .gitignore: " + err.Error()}
		}
	}
	return nil
}

// resolveBackbonePackage reports whether the typed template should be
// written: package "hoc-backbone" resolves from the repo root (full
// package resolution: node_modules ancestors, exports/main entry).
func resolveBackbonePackage(root string) bool {
	abs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	_, ok := modresolve.Resolve("hoc-backbone", abs)
	return ok
}
