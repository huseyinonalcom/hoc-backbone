package helpers

import "example.com/app/internal/b"

func H1() { H2() }
func H2() { H1(); _ = b.B }
