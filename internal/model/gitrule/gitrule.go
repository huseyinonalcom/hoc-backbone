// Package gitrule holds one parsed .gitignore pattern.
package gitrule

// Rule is one .gitignore line.
type Rule struct {
	BaseDir  string // repo-relative slash dir the .gitignore sits in ("" = root)
	Pattern  string
	Negate   bool
	DirOnly  bool
	Anchored bool
}
