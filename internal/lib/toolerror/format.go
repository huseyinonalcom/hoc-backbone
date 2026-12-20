// Package toolerror formats tool errors for stderr.
package toolerror

import (
	"strconv"

	"github.com/huseyinonalcom/hoc-backbone/internal/model/diagnostics"
)

// Format is the stderr line(s): optional path:line:col prefix, then
// "backbone: error <id>: <message>". Each entry in More formats on
// its own following line.
func Format(e *diagnostics.ToolError) string {
	msg := "backbone: error " + e.ID + ": " + e.Message
	if e.File != "" && e.Line > 0 {
		msg = e.File + ":" + strconv.Itoa(e.Line) + ":" + strconv.Itoa(e.Col) + " " + msg
	}
	for _, m := range e.More {
		msg += "\n" + Format(m)
	}
	return msg
}
