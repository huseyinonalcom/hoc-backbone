// Command backbone is the HOC Backbone kernel (Draft v3.9).
package main

import (
	"os"

	"github.com/hoc/backbone/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr, os.Environ(), os.Getwd))
}
