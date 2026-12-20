package extref

import (
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol"
	"github.com/huseyinonalcom/hoc-backbone/adapters/go/internal/protocol/esc"
)

// Of builds an external reference: ext:<esc module>#<esc name>.
func Of(module, name string) string {
	return "ext:" + esc.Esc(module, protocol.ReservedExtModule) + "#" + esc.Esc(name, protocol.ReservedExtName)
}
