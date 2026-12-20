package d

import (
	"example.com/app/internal/define"
	"example.com/app/internal/helpers"
)

var D = define.DefineFn(define.Props{ID: "d", Handler: func() { helpers.H2() }})
