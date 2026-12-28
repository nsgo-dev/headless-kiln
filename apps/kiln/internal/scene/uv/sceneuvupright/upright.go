// Package sceneuvupright finishes the UVs of generated meshes, so that a texture with a direction, such as text, a stencil or a brick wall lit from above, reads the right way round and the right way up on every face.
package sceneuvupright

import (
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// noArea is the UV area below which a triangle has no orientation, as kiln meshuvcheck counts it.
const noArea = 1e-10

// Mesh returns m with UVs that show an image unmirrored and, on faces that are not level, upright. glTF's V points down the image, so a counter-clockwise face reads right when its UV area is negative and V runs down the face, while a generator that lets V grow with the height, or an angle grow clockwise, writes a mirrored one.
//
// Each chart, the triangles over which the image runs on without a break, is reflected in V when V runs up it and in U when it is still mirrored then; a mirrored chart on which V runs neither up nor down is reflected in V. Reflecting stays within the whole texture repeats a chart covers, so a tiling texture still meets at the edges of charts and UVs in [0, 1] stay there.
//
// Where triangles that share vertices turn opposite ways, the fewer get vertices of their own, which copy every attribute: where a ring that shares its first and last vertices jumps back from the end of the texture to its start, they carry on past the end, and where the surface folds back over itself they become a chart of their own. m's own slices are left as they are.
//
// It is for generators, whose helpers build parts along any axis and in either direction. It must run before what depends on the UVs or the vertex count, such as tangents and skins, and not on UVs laid out for an image.
func Mesh(m render3d.Mesh) render3d.Mesh {
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n || len(m.Indices) < 3 {
		return m
	}
	u := upright{m: m}
	u.m.UVs = slices.Clone(m.UVs)
	for _, tris := range u.charts(false) {
		u.separate(tris)
	}
	for _, tris := range u.charts(true) {
		u.orient(tris)
	}
	return u.m
}

type upright struct {
	m      render3d.Mesh
	copied bool // m's vertex slices and indices are this package's own
}

// charts divides the triangles into those joined by shared vertices and, with welded, also by edges that lie at one place in space and in the image and whose triangles turn the same way. Triangles without a UV area go with the ones they share vertices with, so that they stay without one.
func (u *upright) charts(welded bool) [][]int {
	parent := make([]int32, len(u.m.Positions))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(v uint32) int32 {
		c := int32(v)
		for parent[c] != c {
			parent[c] = parent[parent[c]]
			c = parent[c]
		}
		return c
	}
	join := func(a, b uint32) {
		ca, cb := find(a), find(b)
		parent[max(ca, cb)] = min(ca, cb)
	}
	var place []int32
	if welded {
		place = u.places()
	}
	type edge struct {
		a, b     int32
		mirrored bool
	}
	edges := map[edge]uint32{}
	count := len(u.m.Indices) / 3
	for t := range count {
		area, v := u.area(t), u.corners(t)
		join(v[0], v[1])
		join(v[0], v[2])
		if !welded || area == 0 {
			continue
		}
		for k := range 3 {
			a, b := place[v[k]], place[v[(k+1)%3]]
			e := edge{min(a, b), max(a, b), area > 0}
			if w, ok := edges[e]; ok {
				join(v[0], w)
			} else {
				edges[e] = v[0]
			}
		}
	}
	var charts [][]int // in the order of their first triangle
	at := map[int32]int{}
	for t := range count {
		c := find(u.corners(t)[0])
		i, ok := at[c]
		if !ok {
			i = len(charts)
			at[c] = i
			charts = append(charts, nil)
		}
		charts[i] = append(charts[i], t)
	}
	return charts
}

// places numbers the vertices so that those at one place in space and in the image share a number.
func (u *upright) places() []int32 {
	round := func(x float32) int64 { return int64(math.Round(float64(x) * 1e5)) }
	seen := make(map[[5]int64]int32, len(u.m.Positions))
	place := make([]int32, len(u.m.Positions))
	for i, p := range u.m.Positions {
		uv := u.m.UVs[i]
		key := [5]int64{round(p.X), round(p.Y), round(p.Z), round(uv.X), round(uv.Y)}
		id, ok := seen[key]
		if !ok {
			id = int32(len(seen))
			seen[key] = id
		}
		place[i] = id
	}
	return place
}

func (u *upright) corners(t int) []uint32 { return u.m.Indices[t*3 : t*3+3] }

// uvs returns the corners of triangle t in the image.
func (u *upright) uvs(t int) (uv [3][2]float64) {
	for k, v := range u.corners(t) {
		uv[k] = [2]float64{float64(u.m.UVs[v].X), float64(u.m.UVs[v].Y)}
	}
	return uv
}

// area is triangle t's signed UV area, positive when it is mirrored and 0 when it has none.
func (u *upright) area(t int) float64 { return signedArea(u.uvs(t)) }

func signedArea(p [3][2]float64) float64 {
	a := 0.5 * ((p[1][0]-p[0][0])*(p[2][1]-p[0][1]) - (p[1][1]-p[0][1])*(p[2][0]-p[0][0]))
	if math.Abs(a) < noArea || math.IsNaN(a) {
		return 0
	}
	return a
}

// separate leaves only triangles that turn the same way on each vertex of the chart tris.
func (u *upright) separate(tris []int) {
	most, against := u.split(tris)
	if len(against) == 0 {
		return
	}
	u.closeRing(against, most)
	_, against = u.split(tris)
	own := map[uint32]uint32{}
	for _, t := range against {
		for k, v := range u.corners(t) {
			w, ok := own[v]
			if !ok {
				w = u.copyVertex(v)
				own[v] = w
			}
			u.m.Indices[t*3+k] = w
		}
	}
}

// split divides tris into those that turn the way most of them do and those against them, and leaves out those without a UV area.
func (u *upright) split(tris []int) (most, against []int) {
	var mirrored, right []int
	for _, t := range tris {
		if a := u.area(t); a > 0 {
			mirrored = append(mirrored, t)
		} else if a < 0 {
			right = append(right, t)
		}
	}
	if len(mirrored) > len(right) {
		return mirrored, right
	}
	return right, mirrored
}

// closeRing finds the triangles of against that span the jump of a ring from its last vertices to its first, along U or V, and carries them on past the end on vertices of their own.
func (u *upright) closeRing(against, most []int) {
	lo, hi := u.bounds(slices.Concat(against, most))
	var step [2]float64 // the widest triangle of the rest
	for _, t := range most {
		l, h := u.bounds([]int{t})
		for a := range step {
			step[a] = max(step[a], h[a]-l[a])
		}
	}
	type past struct {
		v    uint32
		axis int
	}
	own := map[past]uint32{}
	for _, t := range against {
		l, h := u.bounds([]int{t})
		sign := math.Signbit(u.area(t))
		for a := range 2 {
			width := hi[a] - lo[a]
			if step[a] >= width/2 || h[a]-l[a] <= width/2 {
				continue
			}
			period := width + step[a]
			if r := math.Round(period); math.Abs(period-r) < 1e-3 {
				period = r
			}
			uv := u.uvs(t)
			var low [3]bool
			for k := range uv {
				if low[k] = uv[k][a] < (l[a]+h[a])/2; low[k] {
					uv[k][a] += period
				}
			}
			if s := signedArea(uv); s == 0 || math.Signbit(s) == sign {
				continue
			}
			for k := range uv {
				if !low[k] {
					continue
				}
				v := u.corners(t)[k]
				w, ok := own[past{v, a}]
				if !ok {
					w = u.copyVertex(v)
					own[past{v, a}] = w
					u.m.UVs[w] = math3d.Vec2{X: float32(uv[k][0]), Y: float32(uv[k][1])}
				}
				u.m.Indices[t*3+k] = w
			}
			break
		}
	}
}

func (u *upright) bounds(tris []int) (lo, hi [2]float64) {
	lo, hi = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range u.uvs(t) {
			for a := range p {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	return lo, hi
}

// orient turns tris, which all turn the same way and whose vertices no other triangle uses, the right way round and up.
func (u *upright) orient(tris []int) {
	i := slices.IndexFunc(tris, func(t int) bool { return u.area(t) != 0 })
	if i < 0 {
		return
	}
	mirrored := u.area(tris[i]) > 0
	run := u.runs(tris)
	if run > 0.25 || mirrored && run >= -0.25 {
		u.reflect(tris, 1)
		mirrored = !mirrored
	}
	if mirrored {
		u.reflect(tris, 0)
	}
}

// reflect mirrors the UVs of tris along axis, 0 for U and 1 for V.
func (u *upright) reflect(tris []int, axis int) {
	const eps = 1e-4
	lo, hi := u.bounds(tris)
	sum := float32(math.Floor(lo[axis]+eps) + math.Ceil(hi[axis]-eps))
	done := map[uint32]bool{}
	for _, t := range tris {
		for _, v := range u.corners(t) {
			if done[v] {
				continue
			}
			done[v] = true
			if p := &u.m.UVs[v]; axis == 0 {
				p.X = sum - p.X
			} else {
				p.Y = sum - p.Y
			}
		}
	}
}

// runs returns how steeply V grows upwards over the surface of tris: 1 straight up, -1 straight down as in the image, 0 where it stays level.
func (u *upright) runs(tris []int) float64 {
	var up, area float64
	for _, t := range tris {
		if u.area(t) == 0 {
			continue
		}
		v, uv := u.corners(t), u.uvs(t)
		p := u.m.Positions[v[0]]
		e1, e2 := u.m.Positions[v[1]].Sub(p), u.m.Positions[v[2]].Sub(p)
		// The direction V grows in, by the triangle's edges in space and in the image.
		d := e2.Scale(float32(uv[1][0] - uv[0][0])).Sub(e1.Scale(float32(uv[2][0] - uv[0][0])))
		if u.area(t) < 0 {
			d = d.Scale(-1)
		}
		if l := d.Len(); l > 0 {
			a := float64(e1.Cross(e2).Len())
			up += a * float64(d.Y/l)
			area += a
		}
	}
	return up / max(area, 1e-30)
}

// copyVertex appends a copy of vertex v.
func (u *upright) copyVertex(v uint32) uint32 {
	m := &u.m
	n := len(m.Positions)
	if !u.copied {
		u.copied = true
		m.Indices = slices.Clone(m.Indices)
		// Appending below must not write behind the end of m's slices, whose arrays a generator may share.
		m.Positions = slices.Clip(m.Positions)
		m.Normals = slices.Clip(m.Normals)
		m.UV2s = slices.Clip(m.UV2s)
		m.Tangents = slices.Clip(m.Tangents)
		m.Colors = slices.Clip(m.Colors)
		m.LinearColors = slices.Clip(m.LinearColors)
		m.ExtraUVs, m.ExtraColors, m.Custom = slices.Clone(m.ExtraUVs), slices.Clone(m.ExtraColors), maps.Clone(m.Custom)
		for i, set := range m.ExtraUVs {
			m.ExtraUVs[i] = slices.Clip(set)
		}
		for i, set := range m.ExtraColors {
			m.ExtraColors[i] = slices.Clip(set)
		}
		for name, a := range m.Custom {
			a.Data = slices.Clip(a.Data)
			m.Custom[name] = a
		}
	}
	for i, set := range m.ExtraUVs {
		m.ExtraUVs[i] = copyOf(set, v, n)
	}
	for i, set := range m.ExtraColors {
		m.ExtraColors[i] = copyOf(set, v, n)
	}
	for name, a := range m.Custom {
		if c := a.Components; len(a.Data) == n*c {
			a.Data = append(a.Data, a.Data[int(v)*c:(int(v)+1)*c]...)
			m.Custom[name] = a
		}
	}
	m.Normals = copyOf(m.Normals, v, n)
	m.UVs = copyOf(m.UVs, v, n)
	m.UV2s = copyOf(m.UV2s, v, n)
	m.Tangents = copyOf(m.Tangents, v, n)
	m.Colors = copyOf(m.Colors, v, n)
	m.LinearColors = copyOf(m.LinearColors, v, n)
	m.Positions = append(m.Positions, m.Positions[v])
	return uint32(n)
}

// copyOf appends a copy of element v to an attribute that every one of n vertices has.
func copyOf[T any](s []T, v uint32, n int) []T {
	if len(s) != n {
		return s
	}
	return append(s, s[v])
}
