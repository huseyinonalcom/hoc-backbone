package a

import (
	"example.com/app/internal/b"
	"example.com/app/internal/define"
	"example.com/app/internal/helpers"
)

var A = define.DefineFn(define.Props{ID: "a", Handler: func() { helpers.H1(); b.B.Handler() }})
