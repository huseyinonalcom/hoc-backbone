package c

import (
	"example.com/app/internal/define"
	"example.com/app/internal/helpers"
)

var C = define.DefineFn(define.Props{ID: "c", Handler: func() { helpers.H2() }})
