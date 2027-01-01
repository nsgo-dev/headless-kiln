package smokesim

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/gpu"
)

// BakeOptions configures Bake. Sim.DT is set from FPS and Substeps, the steps per frame; 0 takes as many as Sim.Frame does.
type BakeOptions struct {
	Sim    Options
	Render RenderOptions
	// Frames are the frames output; Warmup frames are simulated before the first and not output.
	Frames, Warmup, Substeps int
	FPS                      float64
	// Loop simulates LoopFrames more frames and crossfades them into the first ones, so the last frame leads into the first.
	Loop       bool
	LoopFrames int
	// Volume, when set, also keeps output frames as 3D grids; a loop crossfades them as it does the images.
	Volume *VolumeOptions

	// Inspect, when set, is called with each output frame's index and the simulation after the frame renders, before a loop crossfades it.
	Inspect func(frame int, s *Sim)

	// Hardware, when set, steps the gas on that GPU through NSGo Game's gpufluid.GPUDomain; Bake fails when SmokeGPUGap names a feature it cannot run there. Emission and rendering stay on the CPU.
	Hardware *gpu.HardwareRenderer
}

// BakeResult is the rendered frames and what the run did.
type BakeResult struct {
	Frames []Frame
	Grid   [3]int
	DX     float64
	// Steps are the simulation steps taken, warmup and loop frames included.
	Steps int
	// PeakDensity is the largest cell density over the output frames.
	PeakDensity float64
	// PivotX and PivotY are the first emitter's centre in the frame, as fractions from its top left.
	PivotX, PivotY float64
	// Volumes are the frames BakeOptions.Volume keeps, in order.
	Volumes []*Volume
}

// Bake simulates and renders o.Frames frames.
func Bake(o BakeOptions) (*BakeResult, error) {
	if o.Frames < 1 || o.Substeps < 0 || o.Warmup < 0 || !(o.FPS > 0) {
		return nil, fmt.Errorf("frames must be >= 1, substeps and warmup >= 0 and fps > 0")
	}
	extra := 0
	if o.Loop {
		if o.LoopFrames < 1 || o.LoopFrames > o.Frames {
			return nil, fmt.Errorf("loop frames must be between 1 and %d, got %d", o.Frames, o.LoopFrames)
		}
		extra = o.LoopFrames
	}
	o.Sim.DT = 1 / o.FPS / float64(max(o.Substeps, 1))
	s, err := New(o.Sim)
	if err != nil {
		return nil, err
	}
	o.Render.FPS = o.FPS
	var vdims [3]int
	if v := o.Volume; v != nil {
		vdims = v.Dims
		if vdims == [3]int{} {
			vdims = [3]int{s.NX, s.NY, s.NZ}
		}
		if v.Every < 1 || vdims[0] < 1 || vdims[1] < 1 || vdims[2] < 1 || vdims[0] > s.NX || vdims[1] > s.NY || vdims[2] > s.NZ {
			return nil, fmt.Errorf("volume needs every >= 1 and a grid within the simulation's %dx%dx%d, got every %d and %v", s.NX, s.NY, s.NZ, v.Every, vdims)
		}
	}
	var tails []*Volume
	res := &BakeResult{Grid: [3]int{s.NX, s.NY, s.NZ}, DX: s.DX, PivotX: 0.5, PivotY: 1}
	if len(o.Sim.Emitters) > 0 {
		res.PivotX, res.PivotY = s.viewUV(o.Render.View, o.Sim.Emitters[0].Center)
	}
	var g *smokeGPU
	if o.Hardware != nil {
		if gap := SmokeGPUGap(o); gap != "" {
			return nil, fmt.Errorf("NSGo Game's GPU gas solver cannot run kiln's %s", gap)
		}
		if g, err = newSmokeGPU(o.Hardware, s); err != nil {
			return nil, err
		}
		defer g.close()
	}
	step := func() error {
		if g == nil {
			s.Frame(1/o.FPS, o.Substeps)
			return nil
		}
		for range max(o.Substeps, 1) {
			if err := g.step(s); err != nil {
				return err
			}
		}
		return nil
	}
	for range o.Warmup {
		if err := step(); err != nil {
			return nil, err
		}
	}
	for range o.Frames + extra {
		if err := step(); err != nil {
			return nil, err
		}
		if g != nil {
			if err := g.sync(s); err != nil {
				return nil, err
			}
		}
		fr, err := s.Render(o.Render)
		if err != nil {
			return nil, err
		}
		for _, d := range s.Density() {
			res.PeakDensity = max(res.PeakDensity, float64(d))
		}
		res.Frames = append(res.Frames, fr)
		if i := len(res.Frames) - 1; o.Inspect != nil && i < o.Frames {
			o.Inspect(i, s)
		}
		if v := o.Volume; v != nil {
			i := len(res.Frames) - 1
			if j := i - o.Frames; j < 0 && i%v.Every == 0 || j >= 0 && j%v.Every == 0 {
				vol := s.Volume(vdims, v.Velocity)
				vol.Frame = i
				if j < 0 {
					res.Volumes = append(res.Volumes, vol)
				} else {
					vol.Frame = j
					tails = append(tails, vol)
				}
			}
		}
	}
	for _, tail := range tails {
		res.Volumes[tail.Frame/o.Volume.Every].crossfade(tail, float64(tail.Frame+1)/float64(extra+1))
	}
	for j := range extra {
		t := float64(j+1) / float64(extra+1)
		tail, head := res.Frames[o.Frames+j], res.Frames[j]
		Crossfade(head.Color, tail.Color, head.Color, t)
		if head.Normal != nil {
			Crossfade(head.Normal, tail.Normal, head.Normal, t)
		}
		if head.Motion != nil {
			Crossfade(head.Motion, tail.Motion, head.Motion, t)
		}
		if head.SixWayPositive != nil {
			crossfadePix(head.SixWayPositive.Pix, tail.SixWayPositive.Pix, head.SixWayPositive.Pix, t)
			crossfadePix(head.SixWayNegative.Pix, tail.SixWayNegative.Pix, head.SixWayNegative.Pix, t)
		}
	}
	res.Frames = res.Frames[:o.Frames]
	res.Steps = s.Steps
	return res, nil
}

// viewUV is where point p in the domain's frame falls in view, as fractions of the frame from its top left, clamped to it.
func (s *Sim) viewUV(name string, p [3]float64) (float64, float64) {
	size := s.Size()
	gx, gy, gz := (p[0]+size[0]/2)/size[0], p[1]/size[1], (p[2]+size[2]/2)/size[2]
	clamp := func(v float64) float64 { return math.Round(min(max(v, 0), 1)*1e4) / 1e4 }
	switch name {
	case ViewSide:
		return clamp(1 - gz), clamp(1 - gy)
	case ViewTop:
		return clamp(gx), clamp(gz)
	}
	return clamp(gx), clamp(1 - gy)
}
