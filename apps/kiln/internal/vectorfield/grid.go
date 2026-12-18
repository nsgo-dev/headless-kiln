package vectorfield

import (
	"math"
	"runtime"
	"sync"
)

// MaxCells bounds a grid's cell count, a 256³ volume.
const MaxCells = 256 * 256 * 256

// Grid is a velocity field sampled at cell centres: cell (i, j, k) is centred at Min + (i+0.5, j+0.5, k+0.5)·(Max-Min)/Dims, and Vel holds it at i + Dims[0]·(j + Dims[1]·k), X varying fastest.
type Grid struct {
	Dims     [3]int
	Min, Max Vec
	Vel      [][3]float32
}

// Sample evaluates f at every cell centre of the box. Each cell is computed on its own, so the grid is identical for any worker count.
func Sample(f *Field, dims [3]int, lo, hi Vec) *Grid {
	g := &Grid{Dims: dims, Min: lo, Max: hi, Vel: make([][3]float32, dims[0]*dims[1]*dims[2])}
	var next int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), dims[2]) {
		wg.Go(func() {
			for {
				mu.Lock()
				k := next
				next++
				mu.Unlock()
				if k >= dims[2] {
					return
				}
				for j := range dims[1] {
					for i := range dims[0] {
						v := f.At(g.Centre(i, j, k))
						g.Vel[g.Index(i, j, k)] = [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
					}
				}
			}
		})
	}
	wg.Wait()
	return g
}

// Index is cell (i, j, k)'s position in Vel.
func (g *Grid) Index(i, j, k int) int { return i + g.Dims[0]*(j+g.Dims[1]*k) }

// Centre is cell (i, j, k)'s centre.
func (g *Grid) Centre(i, j, k int) Vec {
	c := [3]int{i, j, k}
	var p Vec
	for a := range 3 {
		p[a] = g.Min[a] + (float64(c[a])+0.5)*(g.Max[a]-g.Min[a])/float64(g.Dims[a])
	}
	return p
}

// MaxMagnitude is the largest speed in the grid.
func (g *Grid) MaxMagnitude() float64 {
	var m float64
	for _, v := range g.Vel {
		m = max(m, math.Sqrt(float64(v[0])*float64(v[0])+float64(v[1])*float64(v[1])+float64(v[2])*float64(v[2])))
	}
	return m
}

// Scale multiplies every velocity by s.
func (g *Grid) Scale(s float64) {
	for i, v := range g.Vel {
		g.Vel[i] = [3]float32{float32(float64(v[0]) * s), float32(float64(v[1]) * s), float32(float64(v[2]) * s)}
	}
}

// Frame is an engine's axes and units. Kiln's are glTF's: right-handed, Y up, metres.
type Frame struct {
	Name string `json:"name"`
	// Axes describes the frame and how it is reached from glTF.
	Axes string `json:"axes"`
	// Perm and Sign give engine axis a as Sign[a]·glTF axis Perm[a].
	Perm [3]int     `json:"-"`
	Sign [3]float64 `json:"-"`
	// Units is the length unit; velocities are that unit per second.
	Units string `json:"units"`
	// PerMetre is the engine's units per metre.
	PerMetre float64 `json:"unitsPerMetre"`
}

// The frames each output is written in. They are the glTF importers' conversions author's ragdoll export, interact and physprop use, so a field lines up with a model exported beside it.
var (
	GLTF = Frame{Name: "gltf", Axes: "glTF and Kiln: right-handed, Y up, metres", Perm: [3]int{0, 1, 2}, Sign: [3]float64{1, 1, 1}, Units: "m", PerMetre: 1}
	// Unreal's glTF importer swaps Y and Z into its left-handed Z-up space and imports metres as centimetres.
	Unreal = Frame{Name: "unreal", Axes: "Unreal: left-handed, Z up, centimetres; glTF Y and Z swapped (Unreal's glTF importer)", Perm: [3]int{0, 2, 1}, Sign: [3]float64{1, 1, 1}, Units: "cm", PerMetre: 100}
	// glTFast and UnityGLTF mirror X into Unity's left-handed space.
	Unity = Frame{Name: "unity", Axes: "Unity: left-handed, Y up, metres; glTF X mirrored (glTFast, UnityGLTF)", Perm: [3]int{0, 1, 2}, Sign: [3]float64{-1, 1, 1}, Units: "m", PerMetre: 1}
)

// Vector maps a glTF point or velocity into f.
func (f Frame) Vector(v Vec) Vec {
	var out Vec
	for a := range 3 {
		out[a] = f.Sign[a] * v[f.Perm[a]] * f.PerMetre
	}
	return out
}

// Box maps a glTF box into f, its corners sorted again where an axis is mirrored.
func (f Frame) Box(lo, hi Vec) (Vec, Vec) {
	a, b := f.Vector(lo), f.Vector(hi)
	for i := range 3 {
		a[i], b[i] = min(a[i], b[i]), max(a[i], b[i])
	}
	return a, b
}

// In resamples g into f exactly: its axes are permuted and mirrored, its cells reordered so X still varies fastest in f, and its bounds and velocities scaled to f's units.
func (g *Grid) In(f Frame) *Grid {
	out := &Grid{Vel: make([][3]float32, len(g.Vel))}
	for a := range 3 {
		out.Dims[a] = g.Dims[f.Perm[a]]
	}
	out.Min, out.Max = f.Box(g.Min, g.Max)
	for k := range out.Dims[2] {
		for j := range out.Dims[1] {
			for i := range out.Dims[0] {
				var src [3]int
				for a, c := range [3]int{i, j, k} {
					if f.Sign[a] < 0 {
						c = out.Dims[a] - 1 - c
					}
					src[f.Perm[a]] = c
				}
				v := g.Vel[g.Index(src[0], src[1], src[2])]
				w := f.Vector(Vec{float64(v[0]), float64(v[1]), float64(v[2])})
				out.Vel[out.Index(i, j, k)] = [3]float32{float32(w[0]), float32(w[1]), float32(w[2])}
			}
		}
	}
	return out
}
