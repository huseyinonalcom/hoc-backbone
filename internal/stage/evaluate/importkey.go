package evaluate

import (
	"github.com/huseyinonalcom/hoc-backbone/protocol"
	"github.com/huseyinonalcom/hoc-backbone/protocol/esc"
)

// importKey is the import key: P `#` S, P escaped with reserved
// { # | ~ }, S the specifier unescaped.
func importKey(file, specifier string) string {
	return esc.Esc(file, protocol.ReservedPath) + "#" + specifier
}
