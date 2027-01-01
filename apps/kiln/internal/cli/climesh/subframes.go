package climesh

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// How renderSampledFrame renders -motion-blur sub-frames.
const (
	// subframeAuto renders them in parallel when parallelSubframes allows it.
	SubframeAuto = iota
	// subframeSerial renders every sub-frame on the main scene, one after another.
	SubframeSerial
	// subframeParallel renders them on replicas whenever correctness allows it (see parallelSubframes), whatever the frame size and core count.
	SubframeParallel
)

// subframeMode chooses how -motion-blur sub-frames render; tests set it to compare the serial and parallel paths.
var SubframeMode = SubframeAuto

const (
	// maxSubframeReplicas bounds the scene replicas a command keeps for parallel sub-frames, and so the extra memory they take.
	MaxSubframeReplicas = 4
	// maxParallelSubframePixels is the largest supersampled frame (output width x height x ss²) whose sub-frames render in parallel. One small frame keeps only 2.4-3.3 of 12 cores busy, because NSGo's software GPU has fixed per-draw costs, so rendering sub-frames side by side on replicas measured 1.8-2.15x faster for -motion-blur 4-8 on the 240x135 pelican at -ss 1 but only 1.2x at -ss 2; larger frames already fill the cores on their own.
	MaxParallelSubframePixels = 500_000
)

// subframeReplica is an independent copy of a command's scene, cutscene and session that one goroutine poses and renders sub-frames on.
type SubframeReplica struct {
	Sc   *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	Clip *animimport.Clip
	Sess *renderanime.Session
}

// subframePool holds the replicas one command renders -motion-blur sub-frames on in parallel. It builds them lazily, keeps them for the whole command so every frame reuses them, and Close closes their sessions. A nil pool keeps sub-frames serial.
type SubframePool struct {
	build func() (*SubframeReplica, error)
	reps  []*SubframeReplica
}

// newSubframePool returns a pool that builds replicas with build.
func NewSubframePool(build func() (*SubframeReplica, error)) *SubframePool {
	return &SubframePool{build: build}
}

// replicas returns n replicas, building the ones the pool does not have yet.
func (p *SubframePool) replicas(n int) ([]*SubframeReplica, error) {
	for len(p.reps) < n {
		r, err := p.build()
		if err != nil {
			return nil, fmt.Errorf("motion-blur replica: %w", err)
		}
		p.reps = append(p.reps, r)
	}
	return p.reps[:n], nil
}

// Close closes every replica's session. It is safe on a nil pool and idempotent.
func (p *SubframePool) Close() error {
	if p == nil {
		return nil
	}
	var errs []error
	for _, r := range p.reps {
		if r.Sess != nil {
			errs = append(errs, r.Sess.Close())
		}
	}
	p.reps = nil
	return errors.Join(errs...)
}

// parallelSubframes returns how many replicas renderSampledFrame renders -motion-blur sub-frames of sc on, or 0 to render them serially on the main scene. They stay serial without a pool, with fewer than two samples, with the path tracer (which already spreads one frame over every core), with -panorama (whose per-sample camera diagnostics are reported in sample order), when sc has a smoke domain, and, unless subframeMode forces parallel, for frames larger than maxParallelSubframePixels or when half the cores are fewer than two.
//
// Rendering sub-frames on replicas spreads small frames over the cores, which NSGo's software GPU does not do within one: it rasterizes targets under 128x128 pixels on one goroutine.
//
// Smoke domains keep sub-frames serial because their grids depend on history: SmokeDomain.SeekTime in NSGo Game steps the simulation forward from wherever it last stood and reads the source and domain transforms at the current pose for every catch-up step, so a replica that jumps from sub-frame k-W to k steps different grids than the main scene stepping through every sub-frame when a cutscene moves a source or the domain.
func ParallelSubframes(pool *SubframePool, sc *sceneclothedit1.Scene, c *clicore.Common, o *OutputFlags) int {
	if pool == nil || SubframeMode == SubframeSerial || o.MotionBlur < 2 || o.Renderer == RendererPathtrace || o.Panorama == renderpasses.PanoramaEquirect || len(sc.Built.SmokeDomains) > 0 {
		return 0
	}
	if SubframeMode == SubframeParallel {
		return max(2, min(o.MotionBlur, MaxSubframeReplicas))
	}
	// Sub-frames on the hardware GPU stay serial, as its frames do (see framesWorkers).
	if c.SessionDevice() == rendercore.DeviceGPU {
		return 0
	}
	outW, outH := o.OutputSize(c)
	if outW*outH*c.Ss*c.Ss > MaxParallelSubframePixels {
		return 0
	}
	w := min(o.MotionBlur, max(1, runtime.GOMAXPROCS(0)/2), MaxSubframeReplicas)
	if w < 2 {
		return 0
	}
	return w
}

// SceneOverrides returns the overrides a replica needs to match the main scene of render and frames: -isolate and -hide, then -studio / -studio-preset / -hdri, and the light of the paper SetStage stood the main scene on.
func SceneOverrides(o *OutputFlags) func(*sceneclothedit1.Scene) error {
	return func(sc *sceneclothedit1.Scene) error {
		if _, err := scenecore6.ApplyVisibility(sc.Built, o.IsolateIDs, o.HideIDs); err != nil {
			return err
		}
		if _, err := o.ApplyLightingOverrides(sc.Built); err != nil {
			return err
		}
		o.standReplica(sc.Built)
		return nil
	}
}

// shareBakedProbes gives dst's unbaked reflection probes and light probe grids the data scene.BakeProbes baked into the matching probes of src, so a replica renders with exactly the probes the main scene does without baking them again.
func ShareBakedProbes(src, dst *sceneclothedit1.Scene) {
	sb, db := src.Built, dst.Built
	if len(sb.ReflectionProbes) == len(db.ReflectionProbes) {
		for i, rp := range db.ReflectionProbes {
			s := sb.ReflectionProbes[i]
			if rp == nil || s == nil || rp.Object != s.Object || rp.Prefiltered != nil || s.Prefiltered == nil {
				continue
			}
			rp.Cubemap, rp.Prefiltered = s.Cubemap, s.Prefiltered
		}
	}
	if len(sb.LightProbeGrids) == len(db.LightProbeGrids) {
		for i, g := range db.LightProbeGrids {
			s := sb.LightProbeGrids[i]
			if g == nil || s == nil || g.Object != s.Object || g.Grid != nil || s.Grid == nil {
				continue
			}
			g.Grid = s.Grid
		}
	}
}

// sampleAccumulator averages a frame's -motion-blur samples, in the integer accumulator for 8- and 16-bit PNG or the floating-point one, whose sums depend on the order samples arrive in, for linear formats.
type sampleAccumulator struct {
	acc   *renderanime.Accumulator
	lin   *renderpasses.LinearAccumulator
	Last  renderlookdev.Stats `json:"-" yaml:"-" xml:"-"`
	empty int
}

func NewSampleAccumulator(w, h int, format string) *sampleAccumulator {
	if rendercore.IsLinearFormat(format) {
		return &sampleAccumulator{lin: renderpasses.NewLinearAccumulator(w, h)}
	}
	return &sampleAccumulator{acc: renderanime.NewAccumulator(w, h, format == rendercore.FormatPNG16)}
}

// add adds one rendered sample; err is nil or render.ErrEmptyRender, which counts the sample as empty and still adds its image.
func (a *sampleAccumulator) Add(img image.Image, lin *renderpasses.LinearImage, prev *image.RGBA, st renderlookdev.Stats, err error) {
	if errors.Is(err, rendercore.ErrEmptyRender) {
		a.empty++
	}
	st.SamplesTraced += a.Last.SamplesTraced
	st.GPUReadbacks += a.Last.GPUReadbacks
	st.GPULightSamples += a.Last.GPULightSamples
	a.Last = st
	if a.lin != nil {
		a.lin.Add(lin, prev)
	} else {
		a.acc.Add(img, prev)
	}
}

// addParallel renders the samples at times on reps, sample k on replica k mod len(reps), each replica posing its own scene and picking its own camera, and adds them strictly in k order, as the serial loop does: a replica waits for every earlier sample to be added before adding its own, then renders its next one, so no image is copied and its session buffers are not overwritten before they are read. It stops at the first sample, in k order, with no camera or a render error: failed is true, and err is that error or nil for a missing camera.
func (a *sampleAccumulator) addParallel(reps []*SubframeReplica, times []time.Duration, c *clicore.Common, o *OutputFlags) (failed bool, err error) {
	var (
		mu      sync.Mutex
		turn    = sync.NewCond(&mu)
		next    int
		stopped bool
	)
	// commit waits for sample k's turn, then adds it or records the failure; it reports whether the replica should go on.
	commit := func(k int, add func()) bool {
		mu.Lock()
		defer mu.Unlock()
		for next != k && !stopped {
			turn.Wait()
		}
		if stopped {
			return false
		}
		add()
		if !stopped {
			next++
		}
		turn.Broadcast()
		return !stopped
	}
	var wg sync.WaitGroup
	for i, rep := range reps {
		wg.Go(func() {
			renderSample, pickCam := sampleRenderer(rep.Sc, rep.Clip, rep.Sess, c, o)
			for k := i; k < len(times); k += len(reps) {
				rep.Clip.Pose(times[k])
				cam, _, ok := pickCam(times[k])
				if !ok {
					commit(k, func() { stopped, failed = true, true })
					return
				}
				img, lin, prev, st, serr := renderSample(cam)
				if !commit(k, func() {
					if serr != nil && !errors.Is(serr, rendercore.ErrEmptyRender) {
						stopped, failed, err = true, true, serr
						return
					}
					a.Add(img, lin, prev, st, serr)
				}) {
					return
				}
			}
		})
	}
	wg.Wait()
	return failed, err
}
