// Command kiln renders NSGo Game scene files to images without a window or GPU, and reports what it built so an agent can check its work.
package main

import (
	"os"
	"runtime/debug"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli"
)

// gcPercent is the garbage collection target kiln runs with when GOGC is unset. Rendering allocates many short-lived buffers on a small live heap, so the default of 100 collects far more often than it needs to: on an idle 12-core machine 800 rendered frames 25-30% faster than 100 in every render mode, and 400 sits between them to keep the peak heap lower. It changes no pixel.
const gcPercent = 400

func main() {
	if _, set := os.LookupEnv("GOGC"); !set {
		debug.SetGCPercent(gcPercent)
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
