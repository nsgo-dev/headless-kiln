// Package parallel renders independent cells or frames side by side on replicas of a scene, committing the results in order, for kiln frames, kiln sprite and the Go API's sprite baking.
package parallel

import (
	"errors"
	"runtime"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MaxReplicas bounds the scene replicas kiln sprite and kiln frames render on in parallel, and so their memory: each replica is a whole copy of the loaded scene and its renderer, about 1.3 GB for the 540,000-triangle pelican demo.
const MaxReplicas = 8

// Workers returns how many workers render jobs independent cells or frames: n when -workers set it (n > 0), else min(GOMAXPROCS, MaxReplicas); never more than jobs, never less than 1.
//
// One small frame keeps about one core busy: NSGo's software GPU splits rasterization across cores only for targets of 128x128 pixels or more, and vertex shading in chunks of 256 triangles whose hand-offs cost about as much as the work on a small frame, so frames render side by side on replicas.
func Workers(n, jobs int) int {
	if n <= 0 {
		n = min(runtime.GOMAXPROCS(0), MaxReplicas)
	}
	return max(1, min(n, jobs))
}

// HistoryFree reports whether a frame of b renders the same whatever was rendered before it, so frames can render on separate replicas in any order. It is false only when b has smoke domains, whose grids step forward from wherever they were last posed. LOD and visibility-range hysteresis do not count: render.Session clears that history before every frame, so each frame picks its levels and visibility ranges from its own camera.
func HistoryFree(b *scenemodel.Built) bool {
	return len(b.SmokeDomains) == 0
}

// Replicas returns workers[0] = main followed by n-1 replicas made by build, built side by side. On error it closes the replicas it built with closeRep and returns the first error in replica order.
func Replicas[W any](main W, n int, build func() (W, error), closeRep func(W)) ([]W, error) {
	ws := make([]W, n)
	ws[0] = main
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 1; i < n; i++ {
		wg.Go(func() { ws[i], errs[i] = build() })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		for i := 1; i < n; i++ {
			if errs[i] == nil {
				closeRep(ws[i])
			}
		}
		return nil, err
	}
	return ws, nil
}

// Ordered runs jobs 0..n-1 on the workers: each worker takes the next job k, runs work(w, k) alongside the other workers, then waits until every earlier job is committed and runs commit(k, result) on its own goroutine, so commits run one at a time in job order and see exactly what a serial loop would. A worker takes its next job only after committing, so at most len(workers) results are held at once and a result may point into its worker's buffers. commit returns false to stop: no later job is committed, and the workers take no more jobs.
func Ordered[W, R any](workers []W, n int, work func(w W, k int) R, commit func(k int, r R) bool) {
	var (
		mu      sync.Mutex
		turn    = sync.NewCond(&mu)
		taken   int // next job to hand out
		done    int // next job to commit
		stopped bool
	)
	var wg sync.WaitGroup
	for _, w := range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				if stopped || taken >= n {
					mu.Unlock()
					return
				}
				k := taken
				taken++
				mu.Unlock()

				r := work(w, k)

				mu.Lock()
				for done != k && !stopped {
					turn.Wait()
				}
				if stopped {
					mu.Unlock()
					return
				}
				// Only the goroutine holding job done commits, so commit runs without the lock and the other workers keep taking jobs meanwhile.
				mu.Unlock()
				ok := commit(k, r)
				mu.Lock()
				stopped = stopped || !ok
				done++
				turn.Broadcast()
				mu.Unlock()
			}
		})
	}
	wg.Wait()
}
