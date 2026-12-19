package cli

import (
	"errors"
	"fmt"
	"image"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/parallel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// maxRenderReplicas bounds the scene replicas kiln sprite and kiln frames render on in parallel (see parallel.MaxReplicas).
const maxRenderReplicas = parallel.MaxReplicas

// renderWorkers is parallel.Workers.
func renderWorkers(n, jobs int) int { return parallel.Workers(n, jobs) }

// historyFree is parallel.HistoryFree.
func historyFree(b *scenemodel.Built) bool { return parallel.HistoryFree(b) }

// buildReplicas is parallel.Replicas.
func buildReplicas[W any](main W, n int, build func() (W, error), closeRep func(W)) ([]W, error) {
	return parallel.Replicas(main, n, build, closeRep)
}

// orderedJobs is parallel.Ordered.
func orderedJobs[W, R any](workers []W, n int, work func(w W, k int) R, commit func(k int, r R) bool) {
	parallel.Ordered(workers, n, work, commit)
}

// framesWorkers returns how many frames kiln frames renders at once: 1 with -renderer pathtrace or -fast (which already spread one frame over every core), with -panorama (which warns about the camera once per command), and when sc's frames depend on the ones before (see historyFree); otherwise -workers n, or, when n is 0, renderWorkers' choice for frames of at most maxParallelSubframePixels supersampled pixels and 1 for larger ones, whose rasterisation already fills more cores and whose replicas would take more memory.
//
// A run on the hardware GPU renders on one replica unless -workers sets more: a frame there takes milliseconds, the replicas would share one GPU and queue on it, and each would still hold a whole copy of the scene (on an M4 Pro, 24 pelican frames at 320x180 took 6 ms each on one replica and 12 ms each on four, for about the same wall time).
func framesWorkers(n int, sc *sceneclothedit1.Scene, c *common, o *outputFlags, jobs int) int {
	if o.renderer == rendererPathtrace || o.fast || o.panorama == renderpasses.PanoramaEquirect || !historyFree(sc.Built) {
		return 1
	}
	if n == 0 && c.sessionDevice() == rendercore.DeviceGPU {
		return 1
	}
	if outW, outH := o.outputSize(c); n == 0 && outW*outH*c.ss*c.ss > maxParallelSubframePixels {
		return 1
	}
	return renderWorkers(n, jobs)
}

// frameWorker is one copy of the scene kiln frames renders frames on: the scene, the cutscene posing it, its session, and the pool its -motion-blur sub-frames may use (nil keeps them serial).
type frameWorker struct {
	sc        *sceneclothedit1.Scene
	clip      *animimport.Clip
	sess      *renderanime.Session
	pool      *subframePool
	warnedFOV bool
}

// frameOut is what a frameWorker rendered for one frame: the beauty frame with its overlays (err is its render error or render.ErrEmptyRender) and, in auxList's order, the auxiliary passes (auxErr is the first pass that failed).
type frameOut struct {
	sf       *sampledFrame
	err      error
	aux      []*image.RGBA
	auxChans map[string][]renderpasses.PassChannel
	auxErr   error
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
		out.sf.cam, out.sf.track, ok = resolveCamera(w.sc, w.clip, w.sess, t, float32(c.size.W)/float32(c.size.H), o)
		out.sf.noCam = !ok
	}
	sf := out.sf
	if sf.noCam || diag.HasErrors(sf.extra) || (out.err != nil && !errors.Is(out.err, rendercore.ErrEmptyRender)) {
		return out
	}
	if o.wantsBeauty() && !exrPasses {
		if o.onionSkin > 0 {
			if err := applyOnionSkin(sf, w.sc, w.clip, w.sess, c, o, n, t, &w.warnedFOV); err != nil {
				out.err = err
				return out
			}
		}
		if o.freestyle || o.grid || o.bounds || o.wireframe || o.skeleton || o.gizmos || o.colliders {
			w.clip.Pose(t)
		}
		applyPostOverlays(sf, w.sc, c, o, tracks, w.clip.FPS, w.clip.Loop, n, scenePath, t.Seconds())
	}
	if len(auxList) > 0 {
		w.clip.Pose(t)
		auxImgs, auxChans, err := renderAuxPasses(w.sc, w.clip, t, w.sess, sf, auxList, c, o)
		if err != nil {
			out.auxErr = fmt.Errorf("frame %d passes: %w", n, err)
			return out
		}
		out.aux = make([]*image.RGBA, len(auxList))
		for j, p := range auxList {
			out.aux[j] = auxImgs[p]
		}
		out.auxChans = auxChans
	}
	return out
}
