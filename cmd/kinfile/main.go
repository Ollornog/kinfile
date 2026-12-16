// Command kinfile checks, renders and exports a genealogy archive of Markdown files.
package main

import (
	"os"

	"github.com/Ollornog/kinfile/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
