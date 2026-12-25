package blendshader

import (
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// World is a world's node tree compiled to shade the background along a direction, as Cycles' shader_setup_from_background sets a background point up: its position and Generated and Object coordinates are the direction, its normal and incoming direction point back along it, and it belongs to no object, so object attributes read zero.
type World struct {
	World *blend.World
	p     *program
	// color is the world's colour when it draws without nodes.
	color vec
	warn  func(kind, format string, args ...any)
}

// CompileWorld compiles the node tree of w's world output, or its colour when it uses none.
func CompileWorld(w *blend.World, opts Options) *World {
	cw := &World{World: w, color: vec{X: w.Color[0], Y: w.Color[1], Z: w.Color[2]}}
	cw.warn = func(kind, format string, args ...any) {
		if opts.Warn != nil {
			opts.Warn(kind, fmt.Sprintf(format, args...))
		}
	}
	if !w.Nodes {
		return cw
	}
	cw.p = compileTree(w.Value, "ShaderNodeOutputWorld", "world", opts, cw.warn)
	if cw.p.volume >= 0 {
		cw.warn("shader_node", "the world's volume is not in the GLB, as glTF has no volume in the air; kiln import draws a uniform one as the scene's fog")
	}
	return cw
}

// compileTree compiles the Surface (and Volume) of the active output of the given kind in v's node tree; what names the data-block in a warning.
func compileTree(v blend.Value, output, what string, opts Options, warn func(kind, format string, args ...any)) *program {
	g := &graph{warn: warn}
	t := g.readTree(v.Get("nodetree"), nil, "")
	g.output = shaderOutput(t, output)
	g.resolve()
	if g.output == nil {
		warn("shader_node", "the %s has no output node; it draws black", what)
	}
	return compile(g, opts, warn, compileFor{}).p
}

// Constant returns the world's colour when it is the same in every direction.
func (w *World) Constant() ([3]float32, bool) {
	if w.p == nil {
		return arr(w.color), true
	}
	if w.p.surface >= 0 && w.p.cvary[w.p.surface] {
		return [3]float32{}, false
	}
	if w.p.surface < 0 {
		return [3]float32{}, true
	}
	return arr(w.p.clos[w.p.surface].emit), true
}

// background returns an evaluator of the world along Blender world-space directions; each evaluator is for one goroutine.
func (w *World) background() func(d vec) vec {
	if c, ok := w.Constant(); ok {
		k := vec{X: c[0], Y: c[1], Z: c[2]}
		return func(vec) vec { return k }
	}
	p := w.p
	e := &ectx{vals: make([]vec, len(p.vals)), clos: make([]closure, len(p.clos)), scratch: map[*bumpEval][]vec{}}
	pt := &point{}
	return func(d vec) vec {
		n := d.Neg()
		*pt = point{P: d, N: n, Ng: n, Pobj: d, Nobj: n, Nsmooth: n, gen: d, tri: -1}
		copy(e.vals, p.vals)
		copy(e.clos, p.clos)
		e.p = pt
		for _, st := range p.steps {
			st.run(e)
		}
		return e.clos[p.surface].emit
	}
}

// Eval returns the world's light along the Blender world-space direction d, in scene-linear Rec.709.
func (w *World) Eval(d [3]float32) [3]float32 {
	return arr(w.background()(vec{X: d[0], Y: d[1], Z: d[2]}))
}

// Equirect bakes the world into a w x h equirectangular image of linear RGBA, top row first, in Blender's layout (Cycles' equirectangular_range_to_direction), which an equirectangular panoramic camera turned (90°, 0, -90°) renders: +Z at the top, the image's centre looking along +X, its edges along -X and its first quarter along +Y. glTF's and NSGo Game's sky, with Blender's Z up made Y up and -Y made +Z, read it the same way.
func (w *World) Equirect(width, height int) []float32 {
	out := make([]float32, width*height*4)
	if width <= 0 || height <= 0 {
		return out
	}
	rows := make(chan int, height)
	for y := range height {
		rows <- y
	}
	close(rows)
	onWorkers(height, func() {
		eval := w.background()
		for y := range rows {
			v := 1 - (float64(y)+0.5)/float64(height)
			theta := math.Pi - math.Pi*v
			st, ct := math.Sincos(theta)
			for x := range width {
				u := (float64(x) + 0.5) / float64(width)
				phi := math.Pi - 2*math.Pi*u
				sp, cp := math.Sincos(phi)
				c := eval(vec{X: float32(st * cp), Y: float32(st * sp), Z: float32(ct)})
				o := (y*width + x) * 4
				out[o], out[o+1], out[o+2], out[o+3] = c.X, c.Y, c.Z, 1
			}
		}
	})
	return out
}

// onWorkers runs f, which takes its work from a channel, on as many goroutines as the machine runs at once, n at most, and waits for them all. A panic in one goes on in the caller, so that the import of a damaged file can turn it into an error.
func onWorkers(n int, f func()) {
	var wg sync.WaitGroup
	var once sync.Once
	var failed any
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if p := recover(); p != nil {
					once.Do(func() { failed = p })
				}
			}()
			f()
		}()
	}
	wg.Wait()
	if failed != nil {
		panic(failed)
	}
}

func arr(v vec) [3]float32 { return [3]float32{v.X, v.Y, v.Z} }

// LightEmission returns the colour the node tree of l multiplies its colour and power by, as Cycles shades a light with the emission of its tree's light output: white for a light without nodes. A tree that varies over the light or with the point it lights is read at the light's centre, facing down its axis, and reported.
func LightEmission(l *blend.Light, opts Options) [3]float32 {
	if !l.Nodes {
		return [3]float32{1, 1, 1}
	}
	warn := func(kind, format string, args ...any) {
		if opts.Warn != nil {
			opts.Warn(kind, fmt.Sprintf(format, args...))
		}
	}
	p := compileTree(l.Value, "ShaderNodeOutputLight", "light", opts, warn)
	if p.surface < 0 {
		return [3]float32{}
	}
	if !p.cvary[p.surface] {
		return arr(p.clos[p.surface].emit)
	}
	warn("shader_node", "the light's node tree varies over the light or with what it lights; glTF lights have one colour and strength, so its value at the light's centre is used")
	down := vec{Z: -1}
	e := &ectx{vals: make([]vec, len(p.vals)), clos: make([]closure, len(p.clos)), scratch: map[*bumpEval][]vec{}}
	copy(e.vals, p.vals)
	copy(e.clos, p.clos)
	e.p = &point{N: down, Ng: down, Nobj: down, Nsmooth: down, tri: -1}
	for _, st := range p.steps {
		st.run(e)
	}
	return arr(e.clos[p.surface].emit)
}

// WorldVolume is a world's or material's volume per unit of length: how much light it takes out, scatters and emits, and the anisotropy of its scattering, from -1 (back) to 1 (forward).
type WorldVolume struct {
	Extinction, Scattering, Emission [3]float32
	Anisotropy                       float32
}

// volumeOf returns closure c's volume.
func volumeOf(c closure) WorldVolume {
	v := WorldVolume{Extinction: arr(c.ext), Scattering: arr(c.scat), Emission: arr(c.vemit)}
	if s := (c.scat.X + c.scat.Y + c.scat.Z) / 3; s > 0 {
		v.Anisotropy = c.vaniso / s
	}
	return v
}

// MaterialVolume returns the volume the Volume output of material m's node tree fills a volume object with, per unit of length where its density grid is 1, when it is the same everywhere: the Principled Volume's Density scales the grid, as Cycles reads its density attribute, while the grid attributes the material reads through other nodes read zero, as on a mesh. ok is false for a material without a volume, and uniform false for one that varies through space. A nil material is Cycles' default volume, a Principled Volume with its default inputs.
func MaterialVolume(m *blend.Material, opts Options) (v WorldVolume, ok, uniform bool) {
	if m == nil {
		return WorldVolume{Extinction: [3]float32{1, 1, 1}, Scattering: [3]float32{0.5, 0.5, 0.5}}, true, true
	}
	if !m.Nodes {
		return v, false, false
	}
	warn := func(kind, format string, args ...any) {
		if opts.Warn != nil {
			opts.Warn(kind, fmt.Sprintf(format, args...))
		}
	}
	p := compileTree(m.Value, "ShaderNodeOutputMaterial", "material", opts, warn)
	if p.volume < 0 {
		return v, false, false
	}
	if p.cvary[p.volume] {
		return v, true, false
	}
	return volumeOf(p.clos[p.volume]), true, true
}

// Volume returns the volume the world's Volume output fills the air with when it is the same everywhere; ok is false for a world without one, and uniform false for one that varies through space.
func (w *World) Volume() (v WorldVolume, ok, uniform bool) {
	if w.p == nil || w.p.volume < 0 {
		return v, false, false
	}
	if w.p.cvary[w.p.volume] {
		return v, true, false
	}
	return volumeOf(w.p.clos[w.p.volume]), true, true
}

// ImageWidth returns the width of the widest image the world samples, 0 for none.
func (w *World) ImageWidth() int {
	n := 0
	if w.p != nil {
		for _, t := range w.p.images {
			n = max(n, t.w)
		}
	}
	return n
}
