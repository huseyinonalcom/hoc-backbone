// Command backbone is the HOC Backbone kernel (Draft v3.9).
package main

import (
	"os"
)

func main() {
	os.Exit(Main(os.Args[1:], os.Stdout, os.Stderr, os.Environ(), os.Getwd))
}
