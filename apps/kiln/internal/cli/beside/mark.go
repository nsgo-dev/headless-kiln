package beside

import (
	"fmt"
	"os"
	"runtime/pprof"
	"sync"
	"syscall"
	"time"
)

var (
	t0   = time.Now()
	mu   sync.Mutex
	last = t0
	lcpu float64
	prof *os.File
)

func cpu() (s float64) {
	var r syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &r)
	return float64(r.Utime.Sec+r.Stime.Sec) + float64(r.Utime.Usec+r.Stime.Usec)/1e6
}

func init() {
	if p := os.Getenv("KILN_PROF"); p != "" {
		prof, _ = os.Create(p)
		_ = pprof.StartCPUProfile(prof)
	}
}

// Mark prints the time since the last mark and the processor time in it.
func Mark(name string) {
	mu.Lock()
	defer mu.Unlock()
	now, c := time.Now(), cpu()
	fmt.Fprintf(os.Stderr, "%-16s +%6.2f s  cpu +%5.2f  at %6.2f\n", name, now.Sub(last).Seconds(), c-lcpu, now.Sub(t0).Seconds())
	last, lcpu = now, c
}

// Done prints the last mark and ends the profile.
func Done() {
	Mark("end")
	if prof != nil {
		pprof.StopCPUProfile()
		prof.Close()
	}
}
