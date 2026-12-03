// Command trama is the entry point of the trama CLI.
package main

import (
	"os"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}
