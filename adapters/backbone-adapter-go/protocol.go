// Protocol types for adapter protocol version 1 (spec §6.5, Appendix A.6).
// The kernel keeps the matching structs in internal/adapterclient.
package main

// DescribeInfo is the --describe object (§6.4). Toolchain is null when the
// adapter cannot find the go command.
type DescribeInfo struct {
	Adapter        string     `json:"adapter"`
	AdapterVersion string     `json:"adapterVersion"`
	Protocol       int        `json:"protocol"`
	Language       string     `json:"language"`
	Toolchain      *Toolchain `json:"toolchain"`
	ImmutableRoots []string   `json:"immutableRoots,omitempty"`
}

// Toolchain is the native tool this adapter is built on (§6.4).
type Toolchain struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// HarvestRequest is the harvest stdin document (§6.5).
type HarvestRequest struct {
	Protocol   int              `json:"protocol"`
	Op         string           `json:"op"`
	RepoRoot   string           `json:"repoRoot"`
	Language   string           `json:"language"`
	Scope      []string         `json:"scope"`
	Emit       []string         `json:"emit"`
	Settings   map[string]any   `json:"settings"`
	TypeErrors string           `json:"typeErrors"`
	Overlays   []map[string]any `json:"overlays,omitempty"`
}

// FileRecord is one harvest file record. Declarations, references, and
// imports are stubs until go/packages harvesting exists (§7.4, §10.4).
type FileRecord struct {
	Record       string           `json:"record"`
	Path         string           `json:"path"`
	ContentHash  string           `json:"contentHash"`
	Generated    bool             `json:"generated"`
	Skipped      string           `json:"skipped,omitempty"`
	Declarations []map[string]any `json:"declarations"`
	References   []map[string]any `json:"references"`
	Imports      []map[string]any `json:"imports"`
	Unsupported  []map[string]any `json:"unsupported"`
}

// UnitRecord is a resolution unit (§6.5, §23).
type UnitRecord struct {
	Record      string           `json:"record"`
	Members     []string         `json:"members"`
	Reads       []map[string]any `json:"reads"`
	Uncacheable bool             `json:"uncacheable,omitempty"`
}

// EndRecord closes a harvest response (§6.5).
type EndRecord struct {
	Record                 string           `json:"record"`
	Files                  int              `json:"files"`
	UnresolvedConstructors []map[string]any `json:"unresolvedConstructors"`
}
