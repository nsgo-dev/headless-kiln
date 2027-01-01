// Package glassvolume makes glass whose colour is in the glass, not on it: light loses it with the way it goes through (KHR_materials_volume), so a rim is pale and a thick gem deep.
package glassvolume

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Fill makes m, whose base colour is the glass's, transmit light through a solid: the colour moves into the volume, but for the share of light that does not go through and shows it on the surface. From [clear] on that share stays in the glass instead, since on the surface it is a white haze over what lies behind. Light takes the colour over depth metres, or for 0 over the way [Fit] finds. ior is the index of refraction, 0 for window glass.
func Fill(m *scenemodel.Material, transmission, ior, depth float64) {
	t := float32(transmission)
	c := m.BaseColor
	if t >= clear {
		c.X, c.Y, c.Z, t = c.X*t, c.Y*t, c.Z*t, 1
	}
	least := func(v float32) float32 { return max(v, 1e-4) }
	m.Transmission, m.IOR = t, float32(ior)
	m.Volume = scenemodel.MaterialVolume{AttenuationDistance: float32(depth), AttenuationColor: math3d.Vec3{X: least(c.X), Y: least(c.Y), Z: least(c.Z)}}
	m.BaseColor = math3d.Vec4{X: c.X + (1-c.X)*t, Y: c.Y + (1-c.Y)*t, Z: c.Z + (1-c.Z)*t, W: c.W}
}

// clear is the transmission from which a material is clear glass and not a milky one.
const clear = 0.85

// Clear is the colour of glass whose author names none.
const Clear = "#eef7f3"

// Roughness is how rough glass is unless its author says.
const Roughness = 0.03

// Filled reports whether [Fill] made m.
func Filled(m *scenemodel.Material) bool {
	return m.Transmission > 0 && m.Volume.AttenuationColor != math3d.Vec3{}
}

// Fit gives the glass of m the way a line goes through the solids made of it, through metres on average. Light goes farther, since it is bent and thrown back inside, up to the square of the index of refraction as far where it goes every way: two thirds of that shows a bottle and a cut gem in the colour their author wrote.
func Fit(m *scenemodel.Material, through float64) {
	if !Filled(m) || !(through > 0) {
		return
	}
	n := float64(m.EffectiveIOR())
	through *= max(1, n*n/1.5)
	m.Volume.ThicknessFactor = float32(through)
	depth := through
	if d := m.Volume.AttenuationDistance; d > 0 {
		depth = float64(d)
	}
	m.Volume.AttenuationColor, m.Volume.AttenuationDistance = Medium(m.Volume.AttenuationColor, depth)
}

// Measured reports whether the thickness of m is measured at each vertex, its map being read at the second texture coordinates of the mesh, which an unwrap must leave alone.
func Measured(m *scenemodel.Material) bool {
	return m.ThicknessTexture != nil && m.LobeUVs != nil && m.LobeUVs.Thickness.UVSet == 1
}

// Scale makes m the same to look at in a mesh that is k times as big.
func Scale(m *scenemodel.Material, k float32) {
	m.Volume.ThicknessFactor *= k
	m.Volume.AttenuationDistance *= k
}

// Medium is the attenuation of a medium that leaves the colour c of white light after depth metres, said of a shorter way that leaves it nearly white. To a renderer that follows KHR_materials_volume the two are the same medium. Blender's importer makes a volume that absorbs 1-c over the distance where the extension says -log(c), so a deep colour over a long way comes out as grey glass, and the two agree for a pale one.
func Medium(c math3d.Vec3, depth float64) (math3d.Vec3, float32) {
	const pale = 0.95
	least := float64(min(c.X, c.Y, c.Z))
	if least >= pale || !(least > 0) {
		return c, float32(depth)
	}
	k := math.Log(pale) / math.Log(least)
	ch := func(v float32) float32 { return float32(math.Pow(float64(v), k)) }
	return math3d.Vec3{X: ch(c.X), Y: ch(c.Y), Z: ch(c.Z)}, float32(depth * k)
}

// Through is how far light goes through a solid of the given volume and surface area, averaged over every line that crosses it.
func Through(volume, area float64) float64 {
	if !(area > 0) {
		return 0
	}
	return 4 * math.Abs(volume) / area
}

// After is the share of white light left after through metres in the glass of m.
func After(m *scenemodel.Material, through float64) math3d.Vec3 {
	d := float64(m.Volume.AttenuationDistance)
	if !(d > 0) || math.IsInf(d, 0) {
		return math3d.Vec3{X: 1, Y: 1, Z: 1}
	}
	ch := func(v float32) float32 { return float32(math.Pow(float64(v), through/d)) }
	a := m.Volume.AttenuationColor
	return math3d.Vec3{X: ch(a.X), Y: ch(a.Y), Z: ch(a.Z)}
}

// Tint is the one colour of m for a format that has no volumes: its base colour seen through the glass.
func Tint(m *scenemodel.Material) math3d.Vec4 {
	c := m.BaseColor
	if m.Transmission > 0 && m.Volume.ThicknessFactor > 0 {
		a := After(m, float64(m.Volume.ThicknessFactor)*mean(m.ThicknessTexture))
		c.X, c.Y, c.Z = c.X*a.X, c.Y*a.Y, c.Z*a.Z
	}
	return c
}

// mean is the mean of a thickness map, 1 without one.
func mean(t *scenemodel.Texture) float64 {
	if t == nil || t.Image == nil || t.Image.Bounds().Empty() {
		return 1
	}
	b := t.Image.Bounds()
	sum := 0.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, g, _, _ := t.Image.At(x, y).RGBA()
			sum += float64(g) / 0xffff
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}

// MeshThrough is [Through] of the solids whose surface the triangles are. Each hole, such as the one a lens leaves where it meets its frame, is closed from its middle.
func MeshThrough(pos []math3d.Vec3, idx []uint32) float64 {
	// One number for each place, since seams split vertices.
	at := make(map[math3d.Vec3]int32, len(pos))
	place := make([]int32, len(pos))
	var points []math3d.Vec3
	for i, p := range pos {
		id, ok := at[p]
		if !ok {
			id = int32(len(points))
			at[p] = id
			points = append(points, p)
		}
		place[i] = id
	}
	up := make([]int32, len(points))
	for i := range up {
		up[i] = int32(i)
	}
	find := func(i int32) int32 {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	edges := make(map[[2]int32]int32, len(idx))
	volume, area := 0.0, 0.0
	v := func(i int32) [3]float64 {
		p := points[i]
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	tri := func(a, b, c [3]float64) (vol, size float64) {
		u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		w := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		n := [3]float64{u[1]*w[2] - u[2]*w[1], u[2]*w[0] - u[0]*w[2], u[0]*w[1] - u[1]*w[0]}
		return (a[0]*n[0] + a[1]*n[1] + a[2]*n[2]) / 6, math.Sqrt(n[0]*n[0]+n[1]*n[1]+n[2]*n[2]) / 2
	}
	for t := 0; t+2 < len(idx); t += 3 {
		q := [3]int32{place[idx[t]], place[idx[t+1]], place[idx[t+2]]}
		vol, size := tri(v(q[0]), v(q[1]), v(q[2]))
		volume += vol
		area += size
		for c := range 3 {
			edges[[2]int32{q[c], q[(c+1)%3]}]++
		}
	}
	// The edges of a hole are those no other triangle runs along the other way.
	var rims [][2]int32
	for t := 0; t+2 < len(idx); t += 3 {
		q := [3]int32{place[idx[t]], place[idx[t+1]], place[idx[t+2]]}
		for c := range 3 {
			e := [2]int32{q[c], q[(c+1)%3]}
			if e[0] != e[1] && edges[e] > edges[[2]int32{e[1], e[0]}] {
				rims = append(rims, e)
				up[find(e[0])] = find(e[1])
			}
		}
	}
	type hole struct {
		sum [3]float64
		n   float64
	}
	holes := map[int32]*hole{}
	for _, e := range rims {
		id := find(e[0])
		h := holes[id]
		if h == nil {
			h = &hole{}
			holes[id] = h
		}
		p := v(e[0])
		for c := range 3 {
			h.sum[c] += p[c]
		}
		h.n++
	}
	for _, e := range rims {
		h := holes[find(e[0])]
		vol, _ := tri([3]float64{h.sum[0] / h.n, h.sum[1] / h.n, h.sum[2] / h.n}, v(e[1]), v(e[0]))
		volume += vol
	}
	return Through(volume, area)
}
