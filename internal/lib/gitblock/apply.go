// Package gitblock maintains the managed block in .gitignore.
package gitblock

import (
	"strings"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Mode says what Apply does with the config-file line.
type Mode int

const (
	// Keep ensures the block exists and keeps the config line's
	// current presence.
	Keep Mode = iota
	// Add ensures the block exists and lists the config file.
	Add
	// Drop removes the config line from an existing block; content
	// without the line (or with malformed markers) is returned as is.
	Drop
)

const (
	markerStart = "# >>> backbone (managed) >>>"
	markerEnd   = "# <<< backbone (managed) <<<"
	ignoreDir   = ".backbone/"
	configLine  = "backbone.config.mts"
)

// Apply returns the file contents with the managed block set per mode.
// The bytes are unchanged when the block is already correct. A
// malformed marker set returns backbone/gitignore/markers-invalid and
// the original content (except in Drop mode).
func Apply(content string, mode Mode) (string, *diagnostics.ToolError) {
	lines, nl, finalNL, err := split(content)
	if mode == Drop {
		if err != nil || !hasConfigLine(lines) {
			return content, nil
		}
	}
	if err != nil {
		return content, err
	}
	includeConfig := mode == Add || (mode == Keep && hasConfigLine(lines))
	block := []string{markerStart, ignoreDir}
	if includeConfig {
		block = append(block, configLine)
	}
	block = append(block, markerEnd)

	start, end := markerSpan(lines)
	var out []string
	if start < 0 {
		out = append(out, lines...)
		out = append(out, block...)
		finalNL = true
	} else {
		out = append(out, lines[:start]...)
		out = append(out, block...)
		out = append(out, lines[end+1:]...)
	}
	return join(out, nl, finalNL), nil
}

func hasConfigLine(lines []string) bool {
	start, end := markerSpan(lines)
	if start < 0 {
		return false
	}
	for _, ln := range lines[start : end+1] {
		if lineText(ln) == configLine {
			return true
		}
	}
	return false
}

func split(content string) (lines []string, nl string, finalNL bool, err *diagnostics.ToolError) {
	nl = "\n"
	body := content
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
		body = strings.ReplaceAll(content, "\r\n", "\n")
	}
	if body == "" {
		return nil, nl, true, nil
	}
	finalNL = strings.HasSuffix(body, "\n")
	parts := strings.Split(body, "\n")
	if finalNL {
		parts = parts[:len(parts)-1]
	}
	var starts, ends []int
	for i, ln := range parts {
		t := lineText(ln)
		if strings.Contains(t, markerStart) {
			if t != markerStart {
				return nil, nl, finalNL, markersInvalid()
			}
			starts = append(starts, i)
		}
		if strings.Contains(t, markerEnd) {
			if t != markerEnd {
				return nil, nl, finalNL, markersInvalid()
			}
			ends = append(ends, i)
		}
	}
	if len(starts) > 1 || len(ends) > 1 || len(starts) != len(ends) {
		return nil, nl, finalNL, markersInvalid()
	}
	if len(starts) == 1 && ends[0] < starts[0] {
		return nil, nl, finalNL, markersInvalid()
	}
	return parts, nl, finalNL, nil
}

func markerSpan(lines []string) (start, end int) {
	start, end = -1, -1
	for i, ln := range lines {
		switch lineText(ln) {
		case markerStart:
			start = i
		case markerEnd:
			end = i
		}
	}
	if start < 0 || end < start {
		return -1, -1
	}
	return start, end
}

func lineText(s string) string {
	return strings.TrimRight(s, "\r")
}

func join(lines []string, nl string, finalNL bool) string {
	if len(lines) == 0 {
		return ""
	}
	s := strings.Join(lines, nl)
	if finalNL {
		s += nl
	}
	return s
}

func markersInvalid() *diagnostics.ToolError {
	return &diagnostics.ToolError{
		ID:      "backbone/gitignore/markers-invalid",
		Message: "managed .gitignore markers are malformed",
	}
}
