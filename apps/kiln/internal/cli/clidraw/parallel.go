package clidraw

import (
	"errors"
	"fmt"
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/parallel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// maxRenderReplicas bounds the scene replicas kiln sprite and kiln frames render on in parallel (see parallel.MaxReplicas).
const MaxRenderReplicas = parallel.MaxReplicas

// renderWorkers is parallel.Workers.
func renderWorkers(n, jobs int) int { return parallel.Workers(n, jobs) }

// historyFree is parallel.HistoryFree.
func HistoryFree(b *scenemodel.Built) bool { return parallel.HistoryFree(b) }

// buildReplicas is parallel.Replicas.
func BuildReplicas[W any](main W, n int, build func() (W, error), closeRep func(W)) ([]W, error) {
	return parallel.Replicas(main, n, build, closeRep)
}

// orderedJobs is parallel.Ordered.
func OrderedJobs[W, R any](workers []W, n int, work func(w W, k int) R, commit func(k int, r R) bool) {
	parallel.Ordered(workers, n, work, commit)
}

// framesWorkers returns how many frames kiln frames renders at once: 1 with -renderer pathtrace or -fast (which already spread one frame over every core), with -panorama (which warns about the camera once per command), and when sc's frames depend on the ones before (see historyFree); otherwise -workers n, or, when n is 0, renderWorkers' choice for frames of at most maxParallelSubframePixels supersampled pixels and 1 for larger ones, whose rasterisation already fills more cores and whose replicas would take more memory.
//
// A run on the hardware GPU renders on one replica unless -workers sets more: a frame there takes milliseconds, the replicas would share one GPU and queue on it, and each would still hold a whole copy of the scene (on an M4 Pro, 24 pelican frames at 320x180 took 6 ms each on one replica and 12 ms each on four, for about the same wall time).
func FramesWorkers(n int, sc *sceneclothedit1.Scene, c *clicore.Common, o *climesh.OutputFlags, jobs int) int {
	if o.Renderer == climesh.RendererPathtrace || o.Fast || o.Panorama == renderpasses.PanoramaEquirect || !HistoryFree(sc.Built) {
		return 1
	}
	if n == 0 && c.SessionDevice() == rendercore.DeviceGPU {
		return 1
	}
	if outW, outH := o.OutputSize(c); n == 0 && outW*outH*c.Ss*c.Ss > climesh.MaxParallelSubframePixels {
		return 1
	}
	return renderWorkers(n, jobs)
}

// frameWorker is one copy of the scene kiln frames renders frames on: the scene, the cutscene posing it, its session, and the pool its -motion-blur sub-frames may use (nil keeps them serial).
type FrameWorker struct {
	Sc        *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	Clip      *animimport.Clip       `json:"-" yaml:"-" xml:"-"`
	Sess      *renderanime.Session
	Pool      *climesh.SubframePool `json:"-" yaml:"-" xml:"-"`
	warnedFOV bool
}

// frameOut is what a frameWorker rendered for one frame: the beauty frame with its overlays (err is its render error or render.ErrEmptyRender) and, in auxList's order, the auxiliary passes (auxErr is the first pass that failed).
type FrameOut struct {
	Sf       *climesh.SampledFrame `json:"-" yaml:"-" xml:"-"`
	Err      error
	Aux      []*image.RGBA
	AuxChans map[string][]renderpasses.PassChannel `json:"-" yaml:"-" xml:"-"`
	AuxErr   error                                 `json:"-" yaml:"-" xml:"-"`
}

// render renders frame n on w: the beauty frame (or, without one, the pose and camera), and, unless the frame failed or has no camera, its overlays and auxiliary passes. Writing them is left to the caller, in frame order.
func (w *FrameWorker) Render(n int, c *clicore.Common, o *climesh.OutputFlags, tracks map[string][][3]float32, scenePath string, auxList []string, exrPasses bool) *FrameOut {
	t := w.Clip.Time(n)
	out := &FrameOut{}
	if o.WantsBeauty() {
		out.Sf, out.Err = climesh.RenderSampledFrame(w.Sc, w.Clip, w.Sess, w.Pool, c, o, t, &w.warnedFOV)
	} else {
		out.Sf = &climesh.SampledFrame{}
		w.Clip.Pose(t)
		var ok bool
		out.Sf.Cam, out.Sf.Track, ok = climesh.ResolveCamera(w.Sc, w.Clip, w.Sess, t, float32(c.Size.W)/float32(c.Size.H), o)
		out.Sf.NoCam = !ok
	}
	sf := out.Sf
	if sf.NoCam || diag.HasErrors(sf.Extra) || (out.Err != nil && !errors.Is(out.Err, rendercore.ErrEmptyRender)) {
		return out
	}
	if o.WantsBeauty() && !exrPasses {
		if o.OnionSkin > 0 {
			if err := climesh.ApplyOnionSkin(sf, w.Sc, w.Clip, w.Sess, c, o, n, t, &w.warnedFOV); err != nil {
				out.Err = err
				return out
			}
		}
		if o.Freestyle || o.Grid || o.Bounds || o.Wireframe || o.Skeleton || o.Gizmos || o.Colliders {
			w.Clip.Pose(t)
		}
		climesh.ApplyPostOverlays(sf, w.Sc, c, o, tracks, w.Clip.FPS, w.Clip.Loop, n, scenePath, t.Seconds())
	}
	if len(auxList) > 0 {
		w.Clip.Pose(t)
		auxImgs, auxChans, err := climesh.RenderAuxPasses(w.Sc, w.Clip, t, w.Sess, sf, auxList, c, o)
		if err != nil {
			out.AuxErr = fmt.Errorf("frame %d passes: %w", n, err)
			return out
		}
		out.Aux = make([]*image.RGBA, len(auxList))
		for j, p := range auxList {
			out.Aux[j] = auxImgs[p]
		}
		out.AuxChans = auxChans
	}
	return out
}
