package declid

import (
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol/esc"
)

// Of builds a declaration id: decl:<esc path>#<escaped name>.
func Of(path, name string) string {
	return "decl:" + esc.Esc(path, protocol.ReservedPath) + "#" + name
}
