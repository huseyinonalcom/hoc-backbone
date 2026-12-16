package tracked

import (
	"example.com/callables/src/define"
	"example.com/callables/src/restricted"
)

var Tracked = define.DefineFn(define.Props{
	ID: "tracked",
	Handler: func() {
		restricted.Target.Restricted()
	},
})
