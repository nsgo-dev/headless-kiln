package cli

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// maxRenderReplicas bounds the scene replicas kiln sprite and kiln frames render on in parallel, and so their memory: each replica is a whole copy of the loaded scene and its renderer, about 1.3 GB for the 540,000-triangle pelican demo.
const maxRenderReplicas = 8

// renderWorkers returns how many workers render jobs independent cells or frames: n when -workers set it (n > 0), else min(GOMAXPROCS, maxRenderReplicas); never more than jobs, never less than 1.
//
// One small frame keeps about one core busy: NSGo's software GPU splits rasterization across cores only for targets of 128x128 pixels or more, and vertex shading in chunks of 256 triangles whose hand-offs cost about as much as the work on a small frame, so frames render side by side on replicas.
func renderWorkers(n, jobs int) int {
	if n <= 0 {
		n = min(runtime.GOMAXPROCS(0), maxRenderReplicas)
	}
	return max(1, min(n, jobs))
}

// historyFree reports whether a frame of b renders the same whatever was rendered before it, so frames can render on separate replicas in any order. It is false only when b has smoke domains, whose grids step forward from wherever they were last posed. LOD and visibility-range hysteresis do not count: render.Session clears that history before every frame, so each frame picks its levels and visibility ranges from its own camera.
func historyFree(b *scenemodel.Built) bool {
	return len(b.SmokeDomains) == 0
}

// buildReplicas returns workers[0] = main followed by n-1 replicas made by build, built side by side. On error it closes the replicas it built with closeRep and returns the first error in replica order.
func buildReplicas[W any](main W, n int, build func() (W, error), closeRep func(W)) ([]W, error) {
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

// orderedJobs runs jobs 0..n-1 on the workers: each worker takes the next job k, runs work(w, k) alongside the other workers, then waits until every earlier job is committed and runs commit(k, result) on its own goroutine, so commits run one at a time in job order and see exactly what a serial loop would. A worker takes its next job only after committing, so at most len(workers) results are held at once and a result may point into its worker's buffers. commit returns false to stop: no later job is committed, and the workers take no more jobs.
func orderedJobs[W, R any](workers []W, n int, work func(w W, k int) R, commit func(k int, r R) bool) {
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

// framesWorkers returns how many frames kiln frames renders at once: 1 with -renderer pathtrace or -fast (which already spread one frame over every core), with -panorama (which warns about the camera once per command), and when sc's frames depend on the ones before (see historyFree); otherwise -workers n, or, when n is 0, renderWorkers' choice for frames of at most maxParallelSubframePixels supersampled pixels and 1 for larger ones, whose rasterisation already fills more cores and whose replicas would take more memory.
//
// A run on the hardware GPU renders on one replica unless -workers sets more: a frame there takes milliseconds, the replicas would share one GPU and queue on it, and each would still hold a whole copy of the scene (on an M4 Pro, 24 pelican frames at 320x180 took 6 ms each on one replica and 12 ms each on four, for about the same wall time).
func framesWorkers(n int, sc *scene.Scene, c *common, o *outputFlags, jobs int) int {
	if o.renderer == rendererPathtrace || o.fast || o.panorama == render.PanoramaEquirect || !historyFree(sc.Built) {
		return 1
	}
	if n == 0 && c.sessionDevice() == render.DeviceGPU {
		return 1
	}
	if outW, outH := o.outputSize(c); n == 0 && outW*outH*c.ss*c.ss > maxParallelSubframePixels {
		return 1
	}
	return renderWorkers(n, jobs)
}

// frameWorker is one copy of the scene kiln frames renders frames on: the scene, the cutscene posing it, its session, and the pool its -motion-blur sub-frames may use (nil keeps them serial).
type frameWorker struct {
	sc        *scene.Scene
	clip      *anim.Clip
	sess      *render.Session
	pool      *subframePool
	warnedFOV bool
}

// frameOut is what a frameWorker rendered for one frame: the beauty frame with its overlays (err is its render error or render.ErrEmptyRender) and, in auxList's order, the auxiliary passes (auxErr is the first pass that failed).
type frameOut struct {
	sf     *sampledFrame
	err    error
	aux    []*image.RGBA
	auxErr error
}

// render renders frame n on w: the beauty frame (or, without one, the pose and camera), and, unless the frame failed or has no camera, its overlays and auxiliary passes. Writing them is left to the caller, in frame order.
func (w *frameWorker) render(n int, c *common, o *outputFlags, tracks map[string][][3]float32, scenePath string, auxList []string, exrPasses bool) *frameOut {
	t := w.clip.Time(n)
	out := &frameOut{}
	if o.wantsBeauty() {
		out.sf, out.err = renderSampledFrame(w.sc, w.clip, w.sess, w.pool, c, o, t, &w.warnedFOV)
	} else {
		out.sf = &sampledFrame{}
		w.clip.Pose(t)
		var ok bool
		out.sf.cam, out.sf.track, ok = frameCamera(w.clip, t, w.sess)
		out.sf.noCam = !ok
	}
	sf := out.sf
	if sf.noCam || diag.HasErrors(sf.extra) || (out.err != nil && !errors.Is(out.err, render.ErrEmptyRender)) {
		return out
	}
	if o.wantsBeauty() && !exrPasses {
		if o.grid || o.bounds || o.wireframe || o.skeleton || o.gizmos || o.colliders {
			w.clip.Pose(t)
		}
		applyPostOverlays(sf, w.sc, c, o, tracks, w.clip.FPS, w.clip.Loop, n, scenePath, t.Seconds())
	}
	if len(auxList) > 0 {
		w.clip.Pose(t)
		out.aux = make([]*image.RGBA, len(auxList))
		for j, p := range auxList {
			img, err := w.sess.FramePass(sf.cam, p)
			if err != nil {
				out.auxErr = fmt.Errorf("frame %d pass %s: %w", n, p, err)
				return out
			}
			out.aux[j] = img
		}
	}
	return out
}
