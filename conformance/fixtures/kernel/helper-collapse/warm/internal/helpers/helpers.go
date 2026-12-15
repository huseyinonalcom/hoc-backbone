package helpers

import "example.com/app/internal/b"

func H1() { _ = b.B }
func H2() { H1(); _ = b.B }
