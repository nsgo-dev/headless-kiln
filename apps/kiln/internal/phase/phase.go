// Package phase is a temporary stopwatch for measuring.
package phase

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

var (
	mu    sync.Mutex
	start = time.Now()
	last  = start
	cpu   float64
)

func used() float64 {
	var r syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
}

// Mark says what ended now.
func Mark(name string) {
	if os.Getenv("KPHASE") == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	now, c := time.Now(), used()
	fmt.Fprintf(os.Stderr, "PHASE %-24s real %7.2f cpu %7.2f at %7.2f\n", name, now.Sub(last).Seconds(), c-cpu, now.Sub(start).Seconds())
	last, cpu = now, c
}

// Span starts a stretch that may run beside others and returns what ends it.
func Span(name string) func() {
	from := time.Now()
	return func() {
		if os.Getenv("KPHASE") != "" {
			fmt.Fprintf(os.Stderr, "SPAN %-24s real %7.2f from %7.2f to %7.2f\n", name, time.Since(from).Seconds(), from.Sub(start).Seconds(), time.Since(start).Seconds())
		}
	}
}
