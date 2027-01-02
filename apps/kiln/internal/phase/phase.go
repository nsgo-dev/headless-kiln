// Package phase is a temporary stopwatch for measuring.
package phase

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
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

var tags sync.Map

// Tag adds a thing of tag that took d.
func Tag(what string, tag int32, n int, d time.Duration) {
	v, _ := tags.LoadOrStore([2]any{what, tag}, &[2]atomic.Int64{})
	c := v.(*[2]atomic.Int64)
	c[0].Add(int64(n))
	c[1].Add(int64(d))
}

// Tags prints what Tag added up.
func Tags() {
	if os.Getenv("KPHASE") == "" {
		return
	}
	tags.Range(func(k, v any) bool {
		c := v.(*[2]atomic.Int64)
		fmt.Fprintf(os.Stderr, "TAG %v %v n %d s %.2f\n", k.([2]any)[0], k.([2]any)[1], c[0].Load(), float64(c[1].Load())/1e9)
		return true
	})
	tags.Clear()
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
