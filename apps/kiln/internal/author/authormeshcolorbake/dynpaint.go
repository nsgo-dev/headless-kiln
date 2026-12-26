package authormeshcolorbake

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DynPaintSurface is the kind of data a dynamic paint canvas accumulates, as Blender's Dynamic Paint surface types.
type DynPaintSurface string

const (
	DynPaintPaint    DynPaintSurface = "paint"
	DynPaintWetmap   DynPaintSurface = "wetmap"
	DynPaintDisplace DynPaintSurface = "displace"
	DynPaintWaves    DynPaintSurface = "waves"
)

// DynPaintBrushMode selects which canvas points a brush reaches.
type DynPaintBrushMode string

const (
	DynPaintVolume    DynPaintBrushMode = "volume"
	DynPaintProximity DynPaintBrushMode = "proximity"
)

// DynPaintFalloff shapes a proximity brush's influence over its radius.
type DynPaintFalloff string

const (
	DynPaintSmooth   DynPaintFalloff = "smooth"
	DynPaintConstant DynPaintFalloff = "constant"
	DynPaintRamp     DynPaintFalloff = "ramp"
)

// DynPaintFormat selects whether the bake lands in UV image maps or on the canvas vertices.
type DynPaintFormat string

const (
	DynPaintImage  DynPaintFormat = "image"
	DynPaintVertex DynPaintFormat = "vertex"
)

const (
	DefaultDynPaintRadius   = 0.25
	DefaultDynPaintMaxDepth = 0.05
	DefaultDynPaintSize     = 1024
	DefaultDynPaintDilate   = 4
	DefaultDynPaintFPS      = 30
	MinDynPaintSize         = 8
	MaxDynPaintSize         = 8192
	MaxDynPaintFrames       = 10000
	MaxDynPaintSubsteps     = 64
	MaxDynPaintStrength     = 10

	// dpntAutoTravel is the share of the radius auto substeps keep the brush's travel per step within, so tracks stay continuous.
	dpntAutoTravel = 0.5
	// dpntAutoMaxSubsteps caps auto substeps, which a teleporting brush would otherwise drive to the limit.
	dpntAutoMaxSubsteps = 32
	// dpntSplineSamples is how many points each Catmull-Rom path segment is flattened to before arc-length timing.
	dpntSplineSamples = 32
)

// ParseDynPaintSurface validates a surface type name.
func ParseDynPaintSurface(s string) (DynPaintSurface, error) {
	switch v := DynPaintSurface(strings.ToLower(strings.TrimSpace(s))); v {
	case DynPaintPaint, DynPaintWetmap, DynPaintDisplace, DynPaintWaves:
		return v, nil
	}
	return "", fmt.Errorf("unknown surface %q (want paint, wetmap, displace or waves)", s)
}

// ParseDynPaintBrushMode validates a brush mode name.
func ParseDynPaintBrushMode(s string) (DynPaintBrushMode, error) {
	switch v := DynPaintBrushMode(strings.ToLower(strings.TrimSpace(s))); v {
	case DynPaintVolume, DynPaintProximity:
		return v, nil
	}
	return "", fmt.Errorf("unknown brush mode %q (want volume or proximity)", s)
}

// ParseDynPaintFalloff validates a falloff name.
func ParseDynPaintFalloff(s string) (DynPaintFalloff, error) {
	switch v := DynPaintFalloff(strings.ToLower(strings.TrimSpace(s))); v {
	case DynPaintSmooth, DynPaintConstant, DynPaintRamp:
		return v, nil
	}
	return "", fmt.Errorf("unknown falloff %q (want smooth, constant or ramp)", s)
}

// ParseDynPaintFormat validates an output format name.
func ParseDynPaintFormat(s string) (DynPaintFormat, error) {
	switch v := DynPaintFormat(strings.ToLower(strings.TrimSpace(s))); v {
	case DynPaintImage, DynPaintVertex:
		return v, nil
	}
	return "", fmt.Errorf("unknown format %q (want image or vertex)", s)
}

// DynPaintBrush is what paints the canvas: brush meshes posed by a glTF clip of Built, or a point moving along Path.
type DynPaintBrush struct {
	// Built holds the brush meshes and the clip that animates them; it may be the canvas's own Built.
	Built *scenemodel.Built
	// Drawables are the brush meshes within Built.
	Drawables []*scenemodel.Drawable
	// Clip names the glTF animation that moves the brush; empty takes the only one, if any, and fails when there are several.
	Clip string
	// Path is a point brush's route in world space, travelled at constant speed from the first frame to the last.
	Path [][3]float64
	// Spline routes the point through Path on a Catmull-Rom spline instead of straight segments.
	Spline bool
}

// DynPaintOptions configures DynPaint.
type DynPaintOptions struct {
	Surface  DynPaintSurface
	Mode     DynPaintBrushMode
	Falloff  DynPaintFalloff
	Format   DynPaintFormat
	Radius   float64
	Color    [3]float64 // sRGB in [0, 1]
	Strength float64
	MaxDepth float64 // metres: displace's deepest point; for waves how deep a full-strength brush pushes and the height maps' +- range
	Dry      float64 // seconds a fully wet point takes to dry, wetmap only; 0 never dries
	Dissolve float64 // seconds a full value takes to fade away; 0 never fades
	Frames   int
	FPS      int
	Substeps int // -1 picks enough to keep each step's brush travel within half the radius
	Size     int // image format texture size
	Dilate   int // image format gutter in pixels
	Final    bool
	// Waves settings, as Blender's: speed relative to the canvas size, damping as the share of velocity lost per 1/24 s of wave time, spring pulling heights back to rest, smoothness limiting slopes (0 off), timescale of wave time per second, and the brush's wave factor (negative pulls up), clamp (deepest metres it counts, 0 off) and type.
	WaveSpeed      float64
	WaveDamping    float64
	WaveSpring     float64
	WaveSmoothness float64
	WaveTimescale  float64
	WaveFactor     float64
	WaveClamp      float64
	WaveType       DynPaintWaveType
	// Wrap links opposite edges of an image canvas's UV grid so the waves maps tile.
	Wrap bool
	// Loop simulates Loop frames past the last and cross-fades them into the first Loop frames, so the waves sequence repeats seamlessly.
	Loop int
	// OnNormal receives each waves frame's normal map alongside its OnFrame height map.
	OnNormal func(frame int, img *image.NRGBA) error
	// OnFrame receives each frame's map (1-based frame numbers) in image format, or only the last with Final.
	OnFrame func(frame int, img *image.NRGBA) error
}

// DynPaintReport summarizes a bake.
type DynPaintReport struct {
	Surface        string  `json:"surface"`
	Format         string  `json:"format"`
	BrushMode      string  `json:"brushMode"`
	Falloff        string  `json:"falloff"`
	Brush          string  `json:"brush"`
	Clip           string  `json:"clip,omitempty"`
	BrushTriangles int     `json:"brushTriangles,omitempty"`
	Samples        int     `json:"samples"`
	Size           int     `json:"size,omitempty"`
	Frames         int     `json:"frames"`
	FPS            int     `json:"fps"`
	Substeps       int     `json:"substeps"`
	Steps          int     `json:"steps"`
	MaxStepTravel  float64 `json:"maxStepTravel"`
	Painted        int     `json:"painted"`
	Coverage       float64 `json:"coverage"`
	MaxValue       float64 `json:"maxValue"`
	MeanValue      float64 `json:"meanValue"`
	MaxDepth       float64 `json:"maxDepth,omitempty"`
	WaveSteps      int     `json:"waveSteps,omitempty"`
	Loop           int     `json:"loop,omitempty"`
	Morphs         int     `json:"morphs,omitempty"`
	// Animation is the vertex-format waves clip that plays the morph targets DynPaint added.
	Animation *scenemodel.GLBAnimation `json:"-"`
}

// DynPaintSplitNodes splits b's drawables into those whose node or an ancestor has a name matching glob, the brush, and the rest, the canvas.
func DynPaintSplitNodes(b *scenemodel.Built, glob string) (brush, canvas []*scenemodel.Drawable, err error) {
	if _, err := path.Match(glob, ""); err != nil {
		return nil, nil, fmt.Errorf("dynpaint: bad node glob %q: %w", glob, err)
	}
	if b == nil {
		return nil, nil, nil
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if dpntNodeMatches(d.Node, glob) {
			brush = append(brush, d)
		} else {
			canvas = append(canvas, d)
		}
	}
	return brush, canvas, nil
}

func dpntNodeMatches(n *scene3d.Node, glob string) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if ok, _ := path.Match(glob, cur.Name); ok {
			return true
		}
	}
	return false
}

// dpntSample is one canvas point: a vertex in vertex format, a texel centre in image format.
type dpntSample struct {
	pos    [3]float64
	normal [3]float64
}

type dpntVertexPart struct {
	d     *scenemodel.Drawable
	pi    int
	part  *scenemodel.Part
	wm    math3d.Mat4
	start int
	n     int
	flip  bool
}

// DynPaint paints canvasDrawables of canvas with brush over opts.Frames frames and writes the result: per-frame maps through OnFrame (and waves normal maps through OnNormal) in image format, or onto the canvas meshes in vertex format: the final state as COLOR_0 for paint and wetmap and moved positions for displace, and every waves frame as a morph target played by the report's Animation. The canvas is taken at its rest pose; only the brush moves.
func DynPaint(canvas *scenemodel.Built, canvasDrawables []*scenemodel.Drawable, brush DynPaintBrush, opts DynPaintOptions) (DynPaintReport, error) {
	if err := opts.dpntNormalize(); err != nil {
		return DynPaintReport{}, err
	}
	if canvas == nil {
		return DynPaintReport{}, errors.New("dynpaint: nil canvas")
	}
	if canvasDrawables == nil {
		canvasDrawables = canvas.Drawables
	}
	pathBrush := len(brush.Path) > 0
	if !pathBrush && len(brush.Drawables) == 0 {
		return DynPaintReport{}, errors.New("dynpaint: brush has no meshes and no path")
	}

	rep := DynPaintReport{
		Surface:   string(opts.Surface),
		Format:    string(opts.Format),
		BrushMode: string(opts.Mode),
		Falloff:   string(opts.Falloff),
		Brush:     "mesh",
		FPS:       opts.FPS,
	}
	if pathBrush {
		rep.Brush = "path"
	}
	waves := opts.Surface == DynPaintWaves
	if opts.Surface == DynPaintDisplace || waves {
		rep.MaxDepth = opts.MaxDepth
	}

	// Canvas samples at rest, before the brush clip poses anything.
	view := &scenemodel.Built{Drawables: canvasDrawables}
	var samples []dpntSample
	var texIndex []int // texel index of each sample in image format
	var vparts []dpntVertexPart
	switch opts.Format {
	case DynPaintImage:
		if err := dpntCheckUVs(canvasDrawables); err != nil {
			return DynPaintReport{}, err
		}
		tris, _, _, _, err := extractDecalStampTriangles(view)
		if err != nil {
			return DynPaintReport{}, fmt.Errorf("dynpaint: canvas: %s", strings.TrimPrefix(err.Error(), "decalstamp: "))
		}
		texels := rasterizeDecalStampTexels(tris, opts.Size)
		for i, tx := range texels {
			if tx.valid {
				samples = append(samples, dpntSample{pos: tx.pos, normal: tx.normal})
				texIndex = append(texIndex, i)
			}
		}
		rep.Size = opts.Size
	case DynPaintVertex:
		for _, d := range canvasDrawables {
			if d == nil {
				continue
			}
			wm := math3d.Mat4Identity()
			if d.Node != nil {
				wm = d.Node.WorldMatrix()
			}
			parts, _, _, _ := vbakCollectParts(&scenemodel.Built{Drawables: []*scenemodel.Drawable{d}})
			for _, pd := range parts {
				pi := 0
				for k := range d.Parts {
					if &d.Parts[k] == pd.part {
						pi = k
					}
				}
				vparts = append(vparts, dpntVertexPart{d: d, pi: pi, part: pd.part, wm: wm, start: len(samples), n: len(pd.wPos), flip: pd.flip})
				for i := range pd.wPos {
					samples = append(samples, dpntSample{pos: pd.wPos[i], normal: pd.wNorm[i]})
				}
			}
		}
	}
	if len(samples) == 0 {
		return DynPaintReport{}, errors.New("dynpaint: canvas has no mesh surface to paint")
	}
	var ws *dpntWaveSim
	var weldOf [][]int // vertex-format waves: each canvas part vertex's welded sample
	if waves {
		if opts.Format == DynPaintImage {
			ws = dpntNewGridWaveSim(samples, texIndex, opts.Size, opts.Wrap)
		} else {
			samples, weldOf, ws = dpntWeldWaveSamples(vparts, samples)
		}
	}
	rep.Samples = len(samples)

	// Brush motion.
	var mb *dpntMeshBrush
	var route *dpntRoute
	if pathBrush {
		route = dpntNewRoute(brush.Path, brush.Spline)
	} else {
		var err error
		mb, err = dpntNewMeshBrush(brush)
		if err != nil {
			return DynPaintReport{}, err
		}
		defer mb.Restore()
		rep.Clip = mb.clipName
		if opts.Frames == 0 {
			opts.Frames = 1
			if mb.anim != nil {
				opts.Frames = min(MaxDynPaintFrames, int(math.Round(mb.duration*float64(opts.FPS)))+1)
			}
		}
	}
	if opts.Frames == 0 {
		opts.Frames = opts.FPS + 1
	}
	rep.Frames = opts.Frames
	if waves {
		switch {
		case opts.Loop > 0 && opts.Loop >= opts.Frames:
			return DynPaintReport{}, fmt.Errorf("dynpaint: loop must be below the %d frames, got %d", opts.Frames, opts.Loop)
		case opts.Format == DynPaintVertex && opts.Frames > MaxDynPaintWaveMorphs:
			return DynPaintReport{}, fmt.Errorf("dynpaint: vertex waves make one morph target per frame, at most %d, got %d frames", MaxDynPaintWaveMorphs, opts.Frames)
		}
		rep.Loop = opts.Loop
	}
	endTime := float64(opts.Frames-1) / float64(opts.FPS)
	frameTime := func(k int) float64 { return float64(k) / float64(opts.FPS) }
	center := func(t float64) [3]float64 {
		if route != nil {
			s := 0.0
			if endTime > 0 {
				s = t / endTime
			}
			return route.at(s)
		}
		return mb.centerAt(t)
	}

	if opts.Substeps < 0 {
		opts.Substeps = 0
		if opts.Frames > 1 {
			var travel float64
			prev := center(0)
			for k := 1; k < opts.Frames; k++ {
				c := center(frameTime(k))
				travel = max(travel, vbakVecLen(vbakVecSub(c, prev)))
				prev = c
			}
			if limit := dpntAutoTravel * opts.Radius; travel > limit {
				opts.Substeps = min(dpntAutoMaxSubsteps, int(math.Ceil(travel/limit))-1)
			}
		}
	}
	rep.Substeps = opts.Substeps

	state := make([]float64, len(samples))
	decay := 0.0 // value lost per second
	if opts.Dissolve > 0 {
		decay += 1 / opts.Dissolve
	}
	if opts.Dry > 0 {
		decay += 1 / opts.Dry
	}

	var valid []bool
	if opts.Format == DynPaintImage {
		valid = make([]bool, opts.Size*opts.Size)
		for _, ti := range texIndex {
			valid[ti] = true
		}
	}

	var morphFrames [][]float32
	if waves && opts.Format == DynPaintVertex {
		morphFrames = make([][]float32, opts.Frames)
	}
	var loopHead [][]float64
	var blend []float64
	// emitWaves writes output frame f (0-based) of heights h.
	emitWaves := func(f int, h []float64) error {
		for _, v := range h {
			rep.MaxValue = max(rep.MaxValue, math.Abs(v))
		}
		if morphFrames != nil {
			fr := make([]float32, len(h))
			for i, v := range h {
				fr[i] = float32(v)
			}
			morphFrames[f] = fr
			return nil
		}
		if opts.OnFrame == nil && opts.OnNormal == nil {
			return nil
		}
		hm, nm, err := opts.encodeWaves(ws, valid, texIndex, h)
		if err != nil {
			return err
		}
		if opts.OnFrame != nil {
			if err := opts.OnFrame(f+1, hm); err != nil {
				return err
			}
		}
		if opts.OnNormal != nil {
			return opts.OnNormal(f+1, nm)
		}
		return nil
	}

	prevT := 0.0
	prevC := center(0)
	steps := 0
	for k := range opts.Frames + opts.Loop {
		tk := frameTime(k)
		var times []float64
		if k > 0 {
			t0 := frameTime(k - 1)
			for s := 1; s <= opts.Substeps; s++ {
				times = append(times, t0+(tk-t0)*float64(s)/float64(opts.Substeps+1))
			}
		}
		times = append(times, tk)
		for _, t := range times {
			if dt := t - prevT; dt > 0 && decay > 0 {
				loss := dt * decay
				for i := range state {
					state[i] = max(0, state[i]-loss)
				}
			}
			var inf func(p [3]float64) float64
			if route != nil {
				c := route.at(dpntSafeDiv(t, endTime))
				rep.MaxStepTravel = max(rep.MaxStepTravel, vbakVecLen(vbakVecSub(c, prevC)))
				prevC = c
				inf = func(p [3]float64) float64 { return opts.pointInfluence(vbakVecLen(vbakVecSub(p, c))) }
			} else {
				c := mb.centerAt(t)
				rep.MaxStepTravel = max(rep.MaxStepTravel, vbakVecLen(vbakVecSub(c, prevC)))
				prevC = c
				inf = mb.influence(&opts)
				rep.BrushTriangles = max(rep.BrushTriangles, mb.triCount())
			}
			if ws != nil {
				dpntParallel(len(samples), func(lo, hi int) {
					for i := lo; i < hi; i++ {
						if f := inf(samples[i].pos); f > 0 {
							ws.mix(i, min(1, f*opts.Strength)*opts.MaxDepth, &opts)
						}
					}
				})
				rep.WaveSteps = max(rep.WaveSteps, ws.advance((t-prevT)*opts.WaveTimescale, &opts))
				ws.Reset()
			} else {
				opts.applyBrush(samples, state, inf)
			}
			prevT = t
			steps++
		}
		if ws != nil {
			var err error
			switch {
			case k < opts.Loop:
				loopHead = append(loopHead, slices.Clone(ws.h))
			case k < opts.Frames:
				if morphFrames != nil || !opts.Final || k == opts.Frames-1 {
					err = emitWaves(k, ws.h)
				}
			default:
				// Frame k-Frames of the loop fades from this continuation of the last frame into the simulated one.
				f := k - opts.Frames
				a := float64(f) / float64(opts.Loop)
				blend = slices.Grow(blend[:0], len(ws.h))[:len(ws.h)]
				for i, v := range ws.h {
					blend[i] = v*(1-a) + loopHead[f][i]*a
				}
				err = emitWaves(f, blend)
			}
			if err != nil {
				return DynPaintReport{}, err
			}
			continue
		}
		if valid != nil && opts.OnFrame != nil && (!opts.Final || k == opts.Frames-1) {
			frame, err := opts.encodeImage(valid, texIndex, state)
			if err != nil {
				return DynPaintReport{}, err
			}
			if err := opts.OnFrame(k+1, frame); err != nil {
				return DynPaintReport{}, err
			}
		}
	}
	rep.Steps = steps
	rep.MaxStepTravel = dpntRound(rep.MaxStepTravel)

	if ws != nil {
		var sum float64
		for i, v := range ws.h {
			if ws.touched[i] {
				rep.Painted++
			}
			sum += math.Abs(v)
		}
		rep.Coverage = dpntRound(float64(rep.Painted) / float64(len(samples)))
		rep.MaxValue = dpntRound(rep.MaxValue)
		rep.MeanValue = dpntRound(sum / float64(len(samples)))
		if morphFrames != nil {
			anim, err := opts.writeWaveMorphs(vparts, weldOf, samples, morphFrames)
			if err != nil {
				return DynPaintReport{}, err
			}
			rep.Animation, rep.Morphs = anim, len(morphFrames)
		}
		return rep, nil
	}

	var sum float64
	for _, v := range state {
		if v > 0 {
			rep.Painted++
		}
		sum += v
		rep.MaxValue = max(rep.MaxValue, v)
	}
	if opts.Surface == DynPaintDisplace {
		rep.MaxValue *= opts.MaxDepth
		sum *= opts.MaxDepth
	}
	rep.Coverage = dpntRound(float64(rep.Painted) / float64(len(samples)))
	rep.MaxValue = dpntRound(rep.MaxValue)
	rep.MeanValue = dpntRound(sum / float64(len(samples)))

	if opts.Format == DynPaintVertex {
		opts.writeVertices(vparts, samples, state)
	}
	return rep, nil
}

func (o *DynPaintOptions) dpntNormalize() error {
	var err error
	if o.Surface == "" {
		o.Surface = DynPaintPaint
	}
	if o.Surface, err = ParseDynPaintSurface(string(o.Surface)); err != nil {
		return fmt.Errorf("dynpaint: %w", err)
	}
	if o.Mode == "" {
		o.Mode = DynPaintProximity
	}
	if o.Mode, err = ParseDynPaintBrushMode(string(o.Mode)); err != nil {
		return fmt.Errorf("dynpaint: %w", err)
	}
	if o.Falloff == "" {
		o.Falloff = DynPaintSmooth
	}
	if o.Falloff, err = ParseDynPaintFalloff(string(o.Falloff)); err != nil {
		return fmt.Errorf("dynpaint: %w", err)
	}
	if o.Format == "" {
		o.Format = DynPaintImage
	}
	if o.Format, err = ParseDynPaintFormat(string(o.Format)); err != nil {
		return fmt.Errorf("dynpaint: %w", err)
	}
	if o.FPS == 0 {
		o.FPS = DefaultDynPaintFPS
	}
	if o.Size == 0 {
		o.Size = DefaultDynPaintSize
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(o.Radius) || o.Radius <= 0:
		return fmt.Errorf("dynpaint: radius must be > 0, got %v", o.Radius)
	case !finite(o.Strength) || o.Strength < 0 || o.Strength > MaxDynPaintStrength:
		return fmt.Errorf("dynpaint: strength must be in [0, %d], got %v", MaxDynPaintStrength, o.Strength)
	case (o.Surface == DynPaintDisplace || o.Surface == DynPaintWaves) && (!finite(o.MaxDepth) || o.MaxDepth <= 0):
		return fmt.Errorf("dynpaint: max depth must be > 0, got %v", o.MaxDepth)
	case !finite(o.Dry) || o.Dry < 0:
		return fmt.Errorf("dynpaint: dry time must be >= 0, got %v", o.Dry)
	case o.Dry > 0 && o.Surface != DynPaintWetmap:
		return errors.New("dynpaint: dry applies to the wetmap surface")
	case !finite(o.Dissolve) || o.Dissolve < 0:
		return fmt.Errorf("dynpaint: dissolve time must be >= 0, got %v", o.Dissolve)
	case o.Frames < 0 || o.Frames > MaxDynPaintFrames:
		return fmt.Errorf("dynpaint: frames must be in [0, %d], got %d", MaxDynPaintFrames, o.Frames)
	case o.FPS < 1 || o.FPS > 240:
		return fmt.Errorf("dynpaint: fps must be in [1, 240], got %d", o.FPS)
	case o.Substeps < -1 || o.Substeps > MaxDynPaintSubsteps:
		return fmt.Errorf("dynpaint: substeps must be -1 (auto) or in [0, %d], got %d", MaxDynPaintSubsteps, o.Substeps)
	case o.Surface != DynPaintWaves && (o.Wrap || o.Loop != 0):
		return errors.New("dynpaint: wrap and loop apply to the waves surface")
	case o.Size < MinDynPaintSize || o.Size > MaxDynPaintSize:
		return fmt.Errorf("dynpaint: size must be in [%d, %d], got %d", MinDynPaintSize, MaxDynPaintSize, o.Size)
	case o.Dilate < 0 || o.Dilate > o.Size:
		return fmt.Errorf("dynpaint: dilate must be in [0, %d], got %d", o.Size, o.Dilate)
	}
	if o.Surface == DynPaintWaves {
		if err := o.dpntNormalizeWaves(); err != nil {
			return err
		}
	}
	for _, c := range o.Color {
		if !finite(c) || c < 0 || c > 1 {
			return fmt.Errorf("dynpaint: color channels must be in [0, 1], got %v", o.Color)
		}
	}
	return nil
}

// falloff maps a distance as a share of the radius, in [0, 1], to the proximity influence.
func (o *DynPaintOptions) falloff(x float64) float64 {
	switch o.Falloff {
	case DynPaintConstant:
		return 1
	case DynPaintRamp:
		return 1 - x
	default:
		return 1 - dsSmoothstep(0, 1, x)
	}
}

// pointInfluence is a path brush's influence at distance d from its centre: a solid sphere of the radius in volume mode, the falloff over it in proximity mode.
func (o *DynPaintOptions) pointInfluence(d float64) float64 {
	if d > o.Radius {
		return 0
	}
	if o.Mode == DynPaintVolume {
		return 1
	}
	return o.falloff(d / o.Radius)
}

// applyBrush folds one step of brush influence into state: paint alpha composites over, wetness keeps the wettest, depth keeps the deepest up to max depth (state holds depth as a share of it).
func (o *DynPaintOptions) applyBrush(samples []dpntSample, state []float64, inf func([3]float64) float64) {
	dpntParallel(len(samples), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			f := inf(samples[i].pos)
			if f <= 0 {
				continue
			}
			a := min(1, f*o.Strength)
			switch o.Surface {
			case DynPaintPaint:
				state[i] = a + state[i]*(1-a)
			default:
				state[i] = max(state[i], a)
			}
		}
	})
}

func (o *DynPaintOptions) encodeImage(valid []bool, texIndex []int, state []float64) (*image.NRGBA, error) {
	fill := color.NRGBA{A: 255}
	if o.Surface == DynPaintPaint {
		fill = color.NRGBA{R: dsQuantizeU8(o.Color[0]), G: dsQuantizeU8(o.Color[1]), B: dsQuantizeU8(o.Color[2])}
	}
	out := image.NewNRGBA(image.Rect(0, 0, o.Size, o.Size))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = fill.R, fill.G, fill.B, fill.A
	}
	for si, ti := range texIndex {
		v := dsQuantizeU8(state[si])
		o4 := ti * 4
		if o.Surface == DynPaintPaint {
			out.Pix[o4+3] = v
		} else {
			out.Pix[o4], out.Pix[o4+1], out.Pix[o4+2] = v, v, v
		}
	}
	return o.dilateMap(out, valid)
}

// dilateMap bleeds out's canvas texels into the UV gutter -dilate pixels wide.
func (o *DynPaintOptions) dilateMap(out *image.NRGBA, valid []bool) (*image.NRGBA, error) {
	if o.Dilate == 0 {
		return out, nil
	}
	mask := image.NewNRGBA(out.Rect)
	for i, ok := range valid {
		if ok {
			mask.Pix[i*4], mask.Pix[i*4+1], mask.Pix[i*4+2], mask.Pix[i*4+3] = 255, 255, 255, 255
		}
	}
	dil, _, err := mediatexfoam.DilateTexture(out, mediatexfoam.DilateOptions{
		Mode:         mediatexfoam.DilateModeMask,
		Method:       mediatexfoam.DilateMethodNearest,
		Margin:       o.Dilate,
		MarginSet:    true,
		Mask:         mask,
		KeepAlpha:    false,
		KeepAlphaSet: true,
	})
	if err != nil {
		return nil, fmt.Errorf("dynpaint: dilate: %w", err)
	}
	return dil, nil
}

// writeVertices stores the final state on the canvas meshes: paint as COLOR_0 composited over white with the paint alpha, wetness as grey COLOR_0, depth by moving each vertex into the surface along its normal.
func (o *DynPaintOptions) writeVertices(vparts []dpntVertexPart, samples []dpntSample, state []float64) {
	lin := [3]float64{out3SRGBToLinear(o.Color[0]), out3SRGBToLinear(o.Color[1]), out3SRGBToLinear(o.Color[2])}
	for _, vp := range vparts {
		p := vp.part
		m := &p.Mesh
		if o.Surface == DynPaintDisplace {
			inv, ok := vp.wm.Inverse()
			if !ok {
				continue
			}
			for i := range vp.n {
				s := samples[vp.start+i]
				w := vbakVecSub(s.pos, vbakVecScale(s.normal, state[vp.start+i]*o.MaxDepth))
				m.Positions[i] = inv.TransformPoint(math3d.Vec3{X: float32(w[0]), Y: float32(w[1]), Z: float32(w[2])})
			}
			if len(m.Normals) == len(m.Positions) {
				authormeshshrinkwrap.MshwRecalcSmoothNormals(m)
				authormeshshrinkwrap.MshwRefreshTangents(m)
			}
			continue
		}
		dst := make([]math3d.Vec4, vp.n)
		for i := range vp.n {
			v := state[vp.start+i]
			if o.Surface == DynPaintPaint {
				dst[i] = math3d.Vec4{
					X: float32(1 + (lin[0]-1)*v),
					Y: float32(1 + (lin[1]-1)*v),
					Z: float32(1 + (lin[2]-1)*v),
					W: float32(v),
				}
			} else {
				dst[i] = math3d.Vec4{X: float32(v), Y: float32(v), Z: float32(v), W: 1}
			}
		}
		p.VertexColors = dst
		if len(m.LinearColors) == vp.n {
			m.LinearColors = append(m.LinearColors[:0], dst...)
		}
		if len(m.Colors) == vp.n {
			for i, c := range dst {
				m.Colors[i] = vbakPackColor(c)
			}
		}
	}
}

func dpntCheckUVs(ds []*scenemodel.Drawable) error {
	for _, d := range ds {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) >= 3 && len(m.UVs) != len(m.Positions) {
				return errors.New("dynpaint: canvas mesh has no TEXCOORD_0 UVs; use -format vertex or unwrap it first (kiln uv)")
			}
		}
	}
	return nil
}

// dpntParallel splits [0, n) across the CPUs; each index is written by one worker only, so results do not depend on scheduling.
func dpntParallel(n int, fn func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, n/4096))
	if workers <= 1 {
		fn(0, n)
		return
	}
	chunk := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for lo := 0; lo < n; lo += chunk {
		hi := min(n, lo+chunk)
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(lo, hi)
		}()
	}
	wg.Wait()
}

func dpntSafeDiv(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}

func dpntRound(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// dpntRoute is a path brush's route flattened to a polyline with cumulative arc lengths.
type dpntRoute struct {
	pts [][3]float64
	cum []float64
}

func dpntNewRoute(pts [][3]float64, spline bool) *dpntRoute {
	poly := slices.Clone(pts)
	if spline && len(pts) > 2 {
		poly = poly[:0:0]
		at := func(i int) [3]float64 { return pts[min(max(i, 0), len(pts)-1)] }
		for i := 0; i+1 < len(pts); i++ {
			p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
			for s := range dpntSplineSamples {
				t := float64(s) / dpntSplineSamples
				t2, t3 := t*t, t*t*t
				var q [3]float64
				for k := range 3 {
					q[k] = 0.5 * (2*p1[k] + (p2[k]-p0[k])*t + (2*p0[k]-5*p1[k]+4*p2[k]-p3[k])*t2 + (3*p1[k]-p0[k]-3*p2[k]+p3[k])*t3)
				}
				poly = append(poly, q)
			}
		}
		poly = append(poly, pts[len(pts)-1])
	}
	r := &dpntRoute{pts: poly, cum: make([]float64, len(poly))}
	for i := 1; i < len(poly); i++ {
		r.cum[i] = r.cum[i-1] + vbakVecLen(vbakVecSub(poly[i], poly[i-1]))
	}
	return r
}

// at returns the point a share s in [0, 1] of the route's length along it.
func (r *dpntRoute) at(s float64) [3]float64 {
	total := r.cum[len(r.cum)-1]
	if total <= 0 || s <= 0 {
		return r.pts[0]
	}
	if s >= 1 {
		return r.pts[len(r.pts)-1]
	}
	target := s * total
	i, _ := slices.BinarySearch(r.cum, target)
	i = min(max(i, 1), len(r.cum)-1)
	seg := r.cum[i] - r.cum[i-1]
	f := 0.0
	if seg > 0 {
		f = (target - r.cum[i-1]) / seg
	}
	a, b := r.pts[i-1], r.pts[i]
	return [3]float64{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f, a[2] + (b[2]-a[2])*f}
}

// dpntMeshBrush poses brush meshes by a glTF clip and answers influence queries against their world triangles.
type dpntMeshBrush struct {
	drawables []*scenemodel.Drawable
	model     *scenemodel.Model
	anim      *gltf.Animation
	clipName  string
	duration  float64
	rests     []dpntNodeRest
	posedAt   float64
	posed     bool
	bvh       *authormeshshrinkwrap.MshwBVH
	bMin      [3]float64
	bMax      [3]float64
}

type dpntNodeRest struct {
	node  *scene3d.Node
	local math3d.Transform
}

func dpntNewMeshBrush(b DynPaintBrush) (*dpntMeshBrush, error) {
	mb := &dpntMeshBrush{drawables: b.Drawables}
	if b.Built != nil {
		ids := make([]string, 0, len(b.Built.Models))
		for id := range b.Built.Models {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		if b.Clip != "" {
			b.Clip = scenecore3.ResolveClip(b.Built, b.Clip)
		}
		var names []string
	search:
		for _, id := range ids {
			m := b.Built.Models[id]
			if m == nil || m.Doc == nil {
				continue
			}
			for ai := range m.Doc.Animations {
				a := &m.Doc.Animations[ai]
				name := a.Name
				if name == "" {
					name = fmt.Sprintf("animation%d", ai)
				}
				if b.Clip != "" && name == b.Clip {
					mb.model, mb.anim, mb.clipName = m, a, name
					break search
				}
				if b.Clip == "" && mb.anim == nil {
					mb.model, mb.anim, mb.clipName = m, a, name
				}
				names = append(names, name)
			}
		}
		if b.Clip == "" && len(names) > 1 {
			return nil, diag.Usagef("dynpaint: the brush has %d clips (%s); name the one that moves it with -clip", len(names), strings.Join(names, ", "))
		}
		if b.Clip != "" && mb.anim == nil {
			if len(names) == 0 {
				return nil, diag.Usagef("dynpaint: brush clip %q not found: the brush has no animations", b.Clip)
			}
			return nil, diag.Usagef("dynpaint: brush clip %q not found (available: %s)", b.Clip, strings.Join(names, ", "))
		}
	}
	if mb.anim != nil {
		mb.duration = dpntClipDuration(mb.anim)
		for _, n := range mb.model.Nodes {
			if n != nil {
				mb.rests = append(mb.rests, dpntNodeRest{node: n, local: n.Local})
			}
		}
	}
	return mb, nil
}

// dpntClipDuration is the clip's last key time.
func dpntClipDuration(a *gltf.Animation) float64 {
	end := float64(a.Duration)
	if math.IsNaN(end) || math.IsInf(end, 0) || end < 0 {
		end = 0
	}
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if tf := float64(t); !math.IsNaN(tf) && !math.IsInf(tf, 0) && tf > end {
				end = tf
			}
		}
	}
	return end
}

func (mb *dpntMeshBrush) Restore() {
	for _, r := range mb.rests {
		r.node.SetLocal(r.local)
	}
}

// pose sets the brush clip's pose at t seconds and rebuilds the world-space triangle BVH.
func (mb *dpntMeshBrush) pose(t float64) {
	if mb.posed && (mb.anim == nil || mb.posedAt == t) {
		return
	}
	mb.posed, mb.posedAt = true, t
	if mb.anim != nil {
		mb.Restore()
		for ci := range mb.anim.Channels {
			ch := &mb.anim.Channels[ci]
			if ch.TargetNode < 0 || ch.TargetNode >= len(mb.model.Nodes) || mb.model.Nodes[ch.TargetNode] == nil || len(ch.Times) == 0 {
				continue
			}
			node := mb.model.Nodes[ch.TargetNode]
			s := ch.Sample(float32(t))
			switch ch.Path {
			case gltf.PathTranslation:
				node.SetPosition(s.Translation)
			case gltf.PathRotation:
				node.SetRotation(s.Rotation.Norm())
			case gltf.PathScale:
				node.SetScale(s.Scale)
			}
		}
	}
	var tris []authormeshshrinkwrap.MshwTri
	for _, d := range mb.drawables {
		for pi := range d.Parts {
			posed, world := d.PosedMesh(pi)
			n := len(posed.Positions)
			wp := make([][3]float64, n)
			for i, p := range posed.Positions {
				q := world.TransformPoint(p)
				wp[i] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
			}
			add := func(i0, i1, i2 int) {
				if i0 >= n || i1 >= n || i2 >= n {
					return
				}
				a, b, c := wp[i0], wp[i1], wp[i2]
				cr := vbakVecCross(vbakVecSub(b, a), vbakVecSub(c, a))
				if vbakVecLen(cr) < 1e-14 {
					return
				}
				tr := authormeshshrinkwrap.MshwTri{V0: a, V1: b, V2: c, Normal: vbakVecNorm(cr)}
				for k := range 3 {
					tr.MinB[k] = min(a[k], b[k], c[k])
					tr.MaxB[k] = max(a[k], b[k], c[k])
					tr.Centroid[k] = (a[k] + b[k] + c[k]) / 3
				}
				tris = append(tris, tr)
			}
			if len(posed.Indices) >= 3 {
				for k := 0; k+2 < len(posed.Indices); k += 3 {
					add(int(posed.Indices[k]), int(posed.Indices[k+1]), int(posed.Indices[k+2]))
				}
			} else {
				for k := 0; k+2 < n; k += 3 {
					add(k, k+1, k+2)
				}
			}
		}
	}
	mb.bvh = nil
	mb.bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	mb.bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	if len(tris) == 0 {
		return
	}
	for _, tr := range tris {
		for k := range 3 {
			mb.bMin[k] = min(mb.bMin[k], tr.MinB[k])
			mb.bMax[k] = max(mb.bMax[k], tr.MaxB[k])
		}
	}
	mb.bvh = authormeshshrinkwrap.MshwBuildBVH(tris)
}

func (mb *dpntMeshBrush) triCount() int {
	if mb.bvh == nil {
		return 0
	}
	return len(mb.bvh.Tris)
}

// centerAt is the centre of the posed brush's bounds, which auto substeps and the travel report follow.
func (mb *dpntMeshBrush) centerAt(t float64) [3]float64 {
	mb.pose(t)
	if mb.bvh == nil {
		return [3]float64{}
	}
	return vbakVecScale(vbakVecAdd(mb.bMin, mb.bMax), 0.5)
}

// dpntInsideDir is the parity ray's direction, skewed off every axis and diagonal so it rarely grazes an edge of an authored mesh.
var dpntInsideDir = vbakVecNorm([3]float64{0.2718281828, 0.5772156649, 0.7853981634})

// influence returns the brush's influence query at its current pose: 1 inside the closed brush mesh, and in proximity mode the falloff over the radius outside it.
func (mb *dpntMeshBrush) influence(o *DynPaintOptions) func([3]float64) float64 {
	if mb.bvh == nil {
		return func([3]float64) float64 { return 0 }
	}
	reach := 0.0
	if o.Mode == DynPaintProximity {
		reach = o.Radius
	}
	lo := [3]float64{mb.bMin[0] - reach, mb.bMin[1] - reach, mb.bMin[2] - reach}
	hi := [3]float64{mb.bMax[0] + reach, mb.bMax[1] + reach, mb.bMax[2] + reach}
	bvh := mb.bvh
	return func(p [3]float64) float64 {
		for k := range 3 {
			if p[k] < lo[k] || p[k] > hi[k] {
				return 0
			}
		}
		if dpntInside(bvh, p) {
			return 1
		}
		if reach == 0 {
			return 0
		}
		cp, _, ok := authormeshshrinkwrap.MshwNearestPointBVH(bvh, p)
		if !ok {
			return 0
		}
		d := vbakVecLen(vbakVecSub(p, cp))
		if d > reach {
			return 0
		}
		return o.falloff(d / reach)
	}
}

// dpntInside counts the brush surface crossings of a ray from p; an odd count puts p inside a closed mesh.
func dpntInside(b *authormeshshrinkwrap.MshwBVH, p [3]float64) bool {
	if len(b.Nodes) == 0 {
		return false
	}
	dir := dpntInsideDir
	crossings := 0
	var stack [128]int
	stack[0] = 0
	sp := 1
	for sp > 0 {
		sp--
		node := b.Nodes[stack[sp]]
		if _, ok := authormeshshrinkwrap.MshwRayAABB(p, dir, node.MinB, node.MaxB, math.Inf(1)); !ok {
			continue
		}
		if node.Count > 0 {
			for i := node.Start; i < node.Start+node.Count; i++ {
				if t, ok := authormeshshrinkwrap.MshwRayTri(p, dir, b.Tris[b.TriIdx[i]]); ok && t > 0 {
					crossings++
				}
			}
			continue
		}
		stack[sp] = node.Left
		stack[sp+1] = node.Right
		sp += 2
	}
	return crossings%2 == 1
}

func out3SRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
