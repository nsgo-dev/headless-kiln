package bedrock

import (
	"image"
	"math"
)

// Faces in Bedrock's order. Their names are those of Blockbench's frame, where north is -Z, the entity's front, and east is +X, its right; Bedrock's files keep the names and mirror X, so east lies at their -X.
const (
	north = iota
	east
	south
	west
	up
	down
)

var faceNames = [6]string{"north", "east", "south", "west", "up", "down"}

// faceNormal is each face's outward axis and sign.
var faceNormal = [6]struct{ axis, sign int }{{2, -1}, {0, 1}, {2, 1}, {0, -1}, {1, 1}, {1, -1}}

// geo is the converted model in Blockbench's frame, in Bedrock units: what both the Bedrock files and the .bbmodel are written from.
type geo struct {
	id     string
	bones  []geoBone
	atlas  *image.NRGBA
	report Report
	// rest is each bone's rest rotation relative to its parent, ZYX radians, which keyframes add to.
	rest  []Vec3
	clips []clipKeys
}

type geoBone struct {
	name   string
	parent int
	pivot  Vec3
	// rot is the rest rotation relative to the parent, ZYX degrees in Blockbench's frame.
	rot   Vec3
	cubes []geoCube
	poly  *geoPoly
	// grid is the voxels the bone's voxel cubes were merged from.
	grid *voxelGrid
}

type geoCube struct {
	from, to Vec3
	inflate  float64
	// faces are the per-face UV rectangles, nil for a face hidden by the cubes around it; boxUV is the box UV origin.
	faces [6]*uvRect
	boxUV [2]float64
	// src is how the cube's texels are coloured: the triangles of a box, or the bone's voxels.
	src  []Tri
	voxe bool
}

type uvRect struct{ x, y, w, h float64 }

type geoPoly struct {
	pos  []Vec3
	norm []Vec3
	uv   [][2]float64
	// tris index pos, norm and uv alike, three corners each.
	tris [][3]int
	src  []Tri
}

// build places m's bones in Blockbench's frame and Bedrock units and turns their triangles into cubes and poly meshes.
func build(m *Model, o Options) (*geo, error) {
	g := &geo{id: o.Identifier}
	g.report.Identifier = o.Identifier
	g.report.BoxUV = o.BoxUV
	drawn := false
	for i := range m.Bones {
		b := &m.Bones[i]
		gb := geoBone{name: b.Name, parent: b.Parent}
		local := b.Rot
		if b.Parent < 0 {
			gb.pivot = scale(turn(b.Origin), UnitsPerMetre)
		} else {
			p := &m.Bones[b.Parent]
			gb.pivot = add(g.bones[b.Parent].pivot, scale(turn(qrot(qconj(p.Rot), sub(b.Origin, p.Origin))), UnitsPerMetre))
			local = qmul(qconj(p.Rot), b.Rot)
		}
		g.rest = append(g.rest, eulerNear(turnQ(local), Vec3{}))
		gb.rot = degrees(g.rest[i])
		tris := make([]Tri, len(b.Tris))
		for ti, t := range b.Tris {
			tris[ti] = t
			for k := range 3 {
				tris[ti].P[k] = add(gb.pivot, scale(turn(t.P[k]), UnitsPerMetre))
			}
		}
		var rest []Tri
		for _, comp := range components(tris) {
			if lo, hi, ok := fitBox(comp); ok {
				gb.cubes = append(gb.cubes, geoCube{from: lo, to: hi, src: comp})
				g.report.BoxCubes++
				continue
			}
			rest = append(rest, comp...)
		}
		g.report.Inflated += inflateShells(gb.cubes)
		if len(rest) > 0 {
			if o.PolyMesh {
				gb.poly = polyMesh(rest)
				g.report.PolyMeshes++
				g.report.Polys += len(gb.poly.tris)
			} else {
				grid := voxelize(rest, o.CubeSize, m.Textures)
				boxes := grid.boxes()
				for _, bx := range boxes {
					c := geoCube{from: grid.corner(bx.lo), to: grid.corner(bx.hi), voxe: true}
					if !o.BoxUV {
						for f := range 6 {
							if !grid.faceHidden(bx, f) {
								c.faces[f] = &uvRect{}
							}
						}
					}
					gb.cubes = append(gb.cubes, c)
				}
				gb.grid = grid
				g.report.VoxelCubes += len(boxes)
			}
		}
		for ci := range gb.cubes {
			c := &gb.cubes[ci]
			if !c.voxe && !o.BoxUV {
				for f := range 6 {
					c.faces[f] = &uvRect{}
				}
			}
		}
		// Triangles without area may leave nothing to draw.
		drawn = drawn || len(gb.cubes) > 0 || gb.poly != nil
		g.report.Cubes += len(gb.cubes)
		g.bones = append(g.bones, gb)
	}
	if !drawn {
		return nil, ErrEmpty
	}
	g.report.Bones = len(g.bones)
	return g, nil
}

// components splits tris into the groups that share corners, in the order of their first triangles.
func components(tris []Tri) [][]Tri {
	parent := make([]int, len(tris))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	type key [3]int64
	seen := map[key]int{}
	for ti, t := range tris {
		for _, p := range t.P {
			k := key{int64(math.Round(p[0] * 1e4)), int64(math.Round(p[1] * 1e4)), int64(math.Round(p[2] * 1e4))}
			if o, ok := seen[k]; ok {
				a, b := find(o), find(ti)
				if a != b {
					parent[max(a, b)] = min(a, b)
				}
			} else {
				seen[k] = ti
			}
		}
	}
	index := map[int]int{}
	var out [][]Tri
	for ti, t := range tris {
		r := find(ti)
		ci, ok := index[r]
		if !ok {
			ci = len(out)
			index[r] = ci
			out = append(out, nil)
		}
		out[ci] = append(out[ci], t)
	}
	return out
}

// fitBox reports whether tris are the surface of an axis-aligned box, every triangle on one of its faces and their area its surface's, or a flat rectangle covered once or from both sides, and returns its corners.
func fitBox(tris []Tri) (lo, hi Vec3, ok bool) {
	lo = Vec3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = Vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t.P {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	size := sub(hi, lo)
	tol := max(1e-3, 1e-3*length(size))
	var area float64
	for _, t := range tris {
		onFace := false
		for a := 0; a < 3 && !onFace; a++ {
			for _, bound := range []float64{lo[a], hi[a]} {
				if math.Abs(t.P[0][a]-bound) <= tol && math.Abs(t.P[1][a]-bound) <= tol && math.Abs(t.P[2][a]-bound) <= tol {
					onFace = true
					break
				}
			}
		}
		if !onFace {
			return lo, hi, false
		}
		area += length(cross(sub(t.P[1], t.P[0]), sub(t.P[2], t.P[0]))) / 2
	}
	sides := []float64{size[0] * size[1], size[1] * size[2], size[2] * size[0]}
	whole := 2 * (sides[0] + sides[1] + sides[2])
	near := func(want float64) bool { return want > 0 && math.Abs(area-want) <= 0.01*want }
	if near(whole) {
		return lo, hi, true
	}
	flat := 0
	for a := range 3 {
		if size[a] <= tol {
			flat++
		}
	}
	return lo, hi, flat == 1 && near(whole/2)
}

// inflateShells turns a box that wraps another of the same bone by an even margin, as a skin's hat and jacket layers wrap the head and body, into a cube of the inner box's size inflated by the margin, so both share one UV layout. It returns how many it turned.
func inflateShells(cubes []geoCube) int {
	n := 0
	for oi := range cubes {
		outer := &cubes[oi]
		for ii := range cubes {
			inner := &cubes[ii]
			if ii == oi || inner.inflate != 0 {
				continue
			}
			m := inner.from[0] - outer.from[0]
			if m <= 1e-3 {
				continue
			}
			even := true
			for a := range 3 {
				if math.Abs(inner.from[a]-outer.from[a]-m) > 1e-3 || math.Abs(outer.to[a]-inner.to[a]-m) > 1e-3 {
					even = false
				}
			}
			if even {
				outer.from, outer.to, outer.inflate = inner.from, inner.to, m
				n++
				break
			}
		}
	}
	return n
}

// polyMesh indexes tris for a poly_mesh: positions welded, a normal per triangle and a UV per corner, placed when the texture is laid out.
func polyMesh(tris []Tri) *geoPoly {
	p := &geoPoly{src: tris, uv: make([][2]float64, 3*len(tris))}
	type key [3]int64
	posIdx := map[key]int{}
	for _, t := range tris {
		var c [3]int
		for k, v := range t.P {
			q := key{int64(math.Round(v[0] * 1e4)), int64(math.Round(v[1] * 1e4)), int64(math.Round(v[2] * 1e4))}
			i, ok := posIdx[q]
			if !ok {
				i = len(p.pos)
				posIdx[q] = i
				p.pos = append(p.pos, round4v(v))
			}
			c[k] = i
		}
		n := cross(sub(t.P[1], t.P[0]), sub(t.P[2], t.P[0]))
		if l := length(n); l > 0 {
			n = scale(n, 1/l)
		}
		p.norm = append(p.norm, round4v(n))
		p.tris = append(p.tris, c)
	}
	return p
}

// bounds returns the corners of everything g draws.
func (g *geo) bounds() (lo, hi Vec3) {
	lo = Vec3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = Vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	grow := func(p Vec3) {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	for _, b := range g.bones {
		for _, c := range b.cubes {
			grow(sub(c.from, Vec3{c.inflate, c.inflate, c.inflate}))
			grow(add(c.to, Vec3{c.inflate, c.inflate, c.inflate}))
		}
		if b.poly != nil {
			for _, p := range b.poly.pos {
				grow(p)
			}
		}
	}
	return lo, hi
}

// visibleBounds is the description's culling box: width and height in blocks around the model, and its centre.
func (g *geo) visibleBounds() (w, h float64, off Vec3) {
	lo, hi := g.bounds()
	r := 0.0
	for _, a := range []int{0, 2} {
		r = max(r, math.Abs(lo[a]), math.Abs(hi[a]))
	}
	up := func(v float64) float64 { return math.Ceil(v*100-1e-9) / 100 }
	w = up(2 * r / UnitsPerMetre)
	h = up((hi[1] - min(0, lo[1])) / UnitsPerMetre)
	off = Vec3{0, round4((hi[1] + lo[1]) / 2 / UnitsPerMetre), 0}
	return max(w, 0.01), max(h, 0.01), off
}
