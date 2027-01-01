// Package glassdepth measures how far light goes through glass from each place on its surface, for the renderers that draw triangles and so cannot follow it: with one thickness everywhere a bottle's neck is as dark as its base.
package glassdepth

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	// deepest is the thickness the map ends at, in times what [glassvolume.Fit] gave the glass: glass that much thicker is nearly black.
	deepest = 4
	// rays is how many ways light is followed from each vertex, and spread the cosine of the widest angle between one and straight in: glass bends what comes in from the side.
	rays   = 12
	spread = 0.85
	// inward is how far a vertex is measured from its triangles' middles, since at a sharp edge there is no glass straight in.
	inward = 0.4
	steps  = 256
	// bounce is how much farther than straight through light goes in glass that bends it more than window glass does, for each time 1.5 its index is over that: a cut gem throws it back and forth, which is why it is deep in colour.
	bounce = 4
)

// Apply gives every glass of b that [glassvolume.Fit] sized a thickness map: a ramp, read at second texture coordinates that say how thick the glass is under each vertex. Glass whose mesh has second coordinates already, other than the copy of the first that an unwrap leaves, keeps its one thickness.
func Apply(b *scenemodel.Built) {
	if b == nil {
		return
	}
	type key struct {
		id   uint32
		name string
	}
	taken := map[key]bool{}
	glass := func(p *scenemodel.Part) bool {
		m := &p.Material
		return glassvolume.Filled(m) && m.Volume.ThicknessFactor > 0 && m.ThicknessTexture == nil && m.LobeUVs == nil
	}
	found := false
	for _, d := range b.Drawables {
		for i := range d.Parts {
			if p := &d.Parts[i]; glass(p) {
				found = true
				if len(p.Mesh.UV2s) > 0 && !slices.Equal(p.Mesh.UV2s, p.Mesh.UVs) || len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					taken[key{p.MaterialID, p.Material.Name}] = true
				}
			}
		}
	}
	if !found {
		return
	}
	ramp, uvs := Ramp(), &scenemodel.MaterialLobeUVs{Thickness: render3d.TextureUV{UVSet: 1}}
	for _, d := range b.Drawables {
		var of [][2]int
		for i := range d.Parts {
			if p := &d.Parts[i]; glass(p) {
				for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
					of = append(of, [2]int{i, t})
				}
			}
		}
		if len(of) == 0 {
			continue
		}
		at := func(id, c int) [3]float64 {
			m := &d.Parts[of[id][0]].Mesh
			p := m.Positions[m.Indices[of[id][1]+c]]
			return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		ids := make([]int, len(of))
		for i := range ids {
			ids[i] = i
		}
		tree := raytree.Build(ids, func(id int) (a, b, c [3]float64) { return at(id, 0), at(id, 1), at(id, 2) })
		facing := make([][3]float64, len(of))
		for id := range facing {
			a, b, c := at(id, 0), at(id, 1), at(id, 2)
			facing[id] = cross(sub(b, a), sub(c, a))
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			if !glass(p) || taken[key{p.MaterialID, p.Material.Name}] {
				continue
			}
			far := float64(p.Material.Volume.ThicknessFactor) * deepest
			p.Mesh.UV2s = measure(&p.Mesh, tree, facing, far, 1+bounce*max(0, float64(p.Material.EffectiveIOR())/1.5-1))
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				// glTF has no second coordinates without first ones, and stores the same ones once.
				p.Mesh.UVs = slices.Clone(p.Mesh.UV2s)
			}
			p.Material.Volume.ThicknessFactor = float32(far)
			p.Material.ThicknessTexture = ramp
			p.Material.LobeUVs = uvs
		}
	}
}

// Ramp is the thickness map: the cube of how far across it lies, so that its steps are finest where glass is thin and its mean is the thickness [glassvolume.Fit] gave.
func Ramp() *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, steps, 2))
	for x := range steps {
		u := float64(x) / (steps - 1)
		c := color.NRGBA{G: uint8(math.Round(255 * u * u * u)), A: 255}
		img.SetNRGBA(x, 0, c)
		img.SetNRGBA(x, 1, c)
	}
	return &scenemodel.Texture{Name: "glass_thickness", Image: img, Sampler: render3d.SamplerOptions{MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, AddressU: gpu.AddressClampToEdge, AddressV: gpu.AddressClampToEdge}}
}

// measure is where on the ramp, which ends at far, each vertex of m lies, light going times as far as straight through.
func measure(m *render3d.Mesh, tree *raytree.Tree, facing [][3]float64, far, times float64) []math3d.Vec2 {
	middle, n := make([][3]float64, len(m.Positions)), make([]float64, len(m.Positions))
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for c := range 3 {
			v := m.Indices[t+c]
			n[v]++
			for o := range 3 {
				p := m.Positions[m.Indices[t+o]]
				middle[v][0] += float64(p.X) / 3
				middle[v][1] += float64(p.Y) / 3
				middle[v][2] += float64(p.Z) / 3
			}
		}
	}
	lo, hi := tree.Bounds()
	size := math.Sqrt(dot(sub(hi, lo), sub(hi, lo)))
	out := make([]math3d.Vec2, len(m.Positions))
	parallel(len(out), func(v int) {
		out[v].Y = 0.5
		q := m.Normals[v]
		in := [3]float64{-float64(q.X), -float64(q.Y), -float64(q.Z)}
		if l := math.Sqrt(dot(in, in)); l > 0 && n[v] > 0 {
			in = scale(in, 1/l)
		} else {
			return
		}
		p := m.Positions[v]
		o := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for c := range 3 {
			o[c] += inward*(middle[v][c]/n[v]-o[c]) + in[c]*size*1e-5
		}
		side := [3]float64{1, 0, 0}
		if math.Abs(in[0]) > 0.6 {
			side = [3]float64{0, 1, 0}
		}
		x := cross(in, side)
		x = scale(x, 1/math.Sqrt(dot(x, x)))
		y := cross(in, x)
		sum := 0.0
		for k := range rays {
			cos := 1 - (1-spread)*(float64(k)+0.5)/rays
			sin, a := math.Sqrt(1-cos*cos), float64(k)*2.399963229728653
			s, c := math.Sincos(a)
			dir := [3]float64{}
			for i := range 3 {
				dir[i] = cos*in[i] + sin*(c*x[i]+s*y[i])
			}
			// Light in the glass leaves it at every triangle it meets from behind and is back in it at every one it meets from before.
			through := 0.0
			tree.Each(o, dir, 0, 2*size, func(id int, t float64) {
				if dot(facing[id], dir) > 0 {
					through += t
				} else {
					through -= t
				}
			})
			sum += min(max(through*times, 0), far)
		}
		out[v].X = float32(math.Cbrt(sum / rays / far))
	})
	return out
}

func parallel(n int, do func(i int)) {
	workers := runtime.GOMAXPROCS(0)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := n * w / workers; i < n*(w+1)/workers; i++ {
				do(i)
			}
		})
	}
	wg.Wait()
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
