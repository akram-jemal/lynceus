// Lynceus finds out why a website will not open, one layer at a time.
package main

import (
	"os"

	"github.com/akram-jemal/lynceus/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
