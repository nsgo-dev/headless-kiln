// Command kiln, with a stopwatch and a profile for measuring.
package main

import (
	"os"
	"runtime/pprof"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/phase"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kilncli"
)

func main() {
	if p := os.Getenv("KPROF"); p != "" {
		f, _ := os.Create(p)
		_ = pprof.StartCPUProfile(f)
		code := kilncli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
		phase.Mark("end")
		pprof.StopCPUProfile()
		f.Close()
		os.Exit(code)
	}
	kilncli.Main()
}
