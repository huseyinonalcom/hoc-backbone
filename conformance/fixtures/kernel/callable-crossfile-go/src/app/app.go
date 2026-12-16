package app

import (
	"example.com/callables/src/define"
	"example.com/callables/src/restricted"
)

var Feature = define.DefineFn(define.Props{
	ID: "feature",
	Handler: func() {
		restricted.Target.Restricted()
	},
})
