// Command kiln renders NSGo Game scene files to images without a window or GPU, and reports what it built so an agent can check its work.
package main

import (
	"os"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
