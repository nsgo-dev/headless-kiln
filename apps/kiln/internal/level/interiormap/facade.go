package interiormap

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// InteriorMaterial names the material of the window faces TagFacade moves out of the glass, which a game gives the interior shader.
const InteriorMaterial = "interior"

// Facade defaults.
const (
	DefaultGlass     = "glass,emissive"
	DefaultMinWindow = 0.3
	DefaultLitRatio  = 0.35
)

// FacadeOptions configures TagFacade.
type FacadeOptions struct {
	// Glass lists the material names, case-insensitively, whose outward vertical faces are windows.
	Glass []string
	// MinSize is the smallest width and height in metres a window face has; smaller glass (a lantern, a glazing strip's edge) is left as it was.
	MinSize  float64
	Rooms    int
	Variants []Variant
	// LitRatio is the share of windows given a lit variant, rounded to whole windows.
	LitRatio float64
	Seed     int64
}

// Window is one tagged window: the cell its interior shows and where it is.
type Window struct {
	Index   int        `json:"index"`
	Object  string     `json:"object"`
	Cell    int        `json:"cell"`
	Room    int        `json:"room"`
	Variant int        `json:"variant"`
	Lit     bool       `json:"lit"`
	Center  [3]float64 `json:"center"`
	Normal  [3]float64 `json:"normal"`
	Width   float64    `json:"width"`
	Height  float64    `json:"height"`

	// corner is the world position of window UV (0, 0), its top left seen from outside; right and up are the world directions of +u and of -v.
	corner, right, up vec3
	// drawable, part and verts locate its vertices in the interior part TagFacade added.
	drawable, part int
	verts          [2]int
}

// FacadeReport is what TagFacade found and wrote.
type FacadeReport struct {
	Windows []Window `json:"windows"`
	Lit     int      `json:"lit"`
	// RoomUse and VariantUse count the windows showing each room and each variant.
	RoomUse    []int `json:"roomUse"`
	VariantUse []int `json:"variantUse"`
	// Parts is the number of interior parts written.
	Parts int `json:"parts"`
}

type vec3 [3]float64

func (a vec3) add(b vec3) vec3      { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3      { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) scale(s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func (a vec3) dot(b vec3) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a vec3) len() float64 { return math.Sqrt(a.dot(a)) }
func (a vec3) norm() vec3 {
	if l := a.len(); l > 0 {
		return a.scale(1 / l)
	}
	return a
}

func fromVec(v math3d.Vec3) vec3 { return vec3{float64(v.X), float64(v.Y), float64(v.Z)} }

// worldTri is a triangle in world space, for the outward test.
type worldTri struct{ a, b, c vec3 }

type triBox struct {
	min, max vec3
	tris     []worldTri
}

// candidate is a window face found in one part before windows are numbered.
type candidate struct {
	drawable, part int
	tris           []int // triangle indices into the part's index list
	normal         vec3
	right, up      vec3
	umin, umax     float64
	vmin, vmax     float64
	object         string
	// d is the window plane's offset along its normal.
	d float64
}

func (c *candidate) center() vec3 {
	plane := c.normal.scale(c.d)
	return plane.add(c.right.scale((c.umin + c.umax) / 2)).add(c.up.scale((c.vmin + c.vmax) / 2))
}

// TagFacade finds the windows of b, the outward-facing vertical faces of its glass materials at least MinSize across, moves each into an interior part with window-local UVs, and picks a room and variant per window from Seed. Each window's vertices carry TEXCOORD_0, its own UVs from 0 to 1 (u to the right and v down seen from outside, as glTF has them), and TEXCOORD_1 (cell, lit), the atlas cell variant*Rooms + room and 1 for a lit variant or 0.
func TagFacade(b *scenemodel.Built, opts FacadeOptions) (FacadeReport, error) {
	if err := validateGrid(opts.Rooms, opts.Variants); err != nil {
		return FacadeReport{}, err
	}
	if math.IsNaN(opts.LitRatio) || opts.LitRatio < 0 || opts.LitRatio > 1 {
		return FacadeReport{}, fmt.Errorf("lit ratio must be in 0..1, got %g", opts.LitRatio)
	}
	var litV, darkV []int
	for i, v := range opts.Variants {
		if v.Lit {
			litV = append(litV, i)
		} else {
			darkV = append(darkV, i)
		}
	}
	glass := map[string]bool{}
	for _, g := range opts.Glass {
		glass[strings.ToLower(strings.TrimSpace(g))] = true
	}

	// Every visible triangle in world space, per drawable box, for the outward test.
	var boxes []triBox
	var cands []candidate
	var maxMesh, maxMat uint32
	for di, d := range b.Drawables {
		if d == nil || d.Node == nil || !chainVisible(d) {
			continue
		}
		m := d.Node.WorldMatrix()
		flip := m.Det() < 0
		box := triBox{min: vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, max: vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			maxMesh = max(maxMesh, p.MeshID)
			maxMat = max(maxMat, p.MaterialID)
			world := make([]vec3, len(p.Mesh.Positions))
			for i, pos := range p.Mesh.Positions {
				world[i] = fromVec(m.TransformPoint(pos))
				for k := range 3 {
					box.min[k] = min(box.min[k], world[i][k])
					box.max[k] = max(box.max[k], world[i][k])
				}
			}
			idx := p.Mesh.Indices
			for t := 0; t+2 < len(idx); t += 3 {
				box.tris = append(box.tris, worldTri{world[idx[t]], world[idx[t+1]], world[idx[t+2]]})
			}
			if p.Skin == nil && glass[strings.ToLower(p.MaterialExportName())] {
				cands = append(cands, findFaces(world, idx, flip, opts.MinSize, di, pi, d.Object)...)
			}
		}
		boxes = append(boxes, box)
	}

	var wins []candidate
	for _, c := range cands {
		if outward(&c, boxes) {
			wins = append(wins, c)
		}
	}
	// Number windows by floor, then by the way they face, then along the facade, so the seed's picks do not depend on the order of the file's parts.
	q := func(x float64) int64 { return int64(math.Round(x * 100)) }
	slices.SortStableFunc(wins, func(a, b candidate) int {
		ca, cb := a.center(), b.center()
		return cmp.Or(
			cmp.Compare(q(ca[1]), q(cb[1])),
			cmp.Compare(q(math.Atan2(a.normal[0], a.normal[2])), q(math.Atan2(b.normal[0], b.normal[2]))),
			cmp.Compare(q(ca.dot(a.right)), q(cb.dot(b.right))),
			cmp.Compare(a.drawable, b.drawable),
			cmp.Compare(a.part, b.part),
			cmp.Compare(q(ca[2]), q(cb[2])),
			cmp.Compare(q(ca[0]), q(cb[0])),
		)
	})

	n := len(wins)
	rep := FacadeReport{RoomUse: make([]int, opts.Rooms), VariantUse: make([]int, len(opts.Variants))}
	r := newRNG(opts.Seed, 2)
	// Rooms are dealt evenly, so each one shows behind n/Rooms windows give or take one, then shuffled.
	rooms := make([]int, n)
	for i := range rooms {
		rooms[i] = i % opts.Rooms
	}
	shuffle(r, rooms)
	litCount := int(math.Round(opts.LitRatio * float64(n)))
	if litCount > 0 && len(litV) == 0 {
		return FacadeReport{}, fmt.Errorf("lit ratio %g needs a lit variant", opts.LitRatio)
	}
	if litCount < n && len(darkV) == 0 {
		return FacadeReport{}, fmt.Errorf("lit ratio %g leaves windows dark, which needs a variant without lit", opts.LitRatio)
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	shuffle(r, order)
	lit := make([]bool, n)
	for _, i := range order[:litCount] {
		lit[i] = true
	}

	rep.Windows = make([]Window, n)
	for i, c := range wins {
		pool := darkV
		if lit[i] {
			pool = litV
		}
		v := pool[r.intn(len(pool))]
		ctr := c.center()
		rep.Windows[i] = Window{
			Index:   i,
			Object:  c.object,
			Room:    rooms[i],
			Variant: v,
			Cell:    v*opts.Rooms + rooms[i],
			Lit:     lit[i],
			Center:  round6(ctr),
			Normal:  round6(c.normal),
			Width:   sig(c.umax - c.umin),
			Height:  sig(c.vmax - c.vmin),
			corner:  c.normal.scale(c.d).add(c.right.scale(c.umin)).add(c.up.scale(c.vmax)),
			right:   c.right,
			up:      c.up,
		}
		rep.RoomUse[rooms[i]]++
		rep.VariantUse[v]++
		if lit[i] {
			rep.Lit++
		}
	}
	parts, err := rewriteParts(b, wins, rep.Windows, maxMesh+1, maxMat+1)
	rep.Parts = parts
	return rep, err
}

func chainVisible(d *scenemodel.Drawable) bool {
	for n := d.Node; n != nil; n = n.Parent() {
		if !n.Visible {
			return false
		}
	}
	return true
}

func shuffle(r *rng, s []int) {
	for i := len(s) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

func sig(x float64) float64 { return math.Round(x*1e6) / 1e6 }

func round6(v vec3) [3]float64 { return [3]float64{sig(v[0]), sig(v[1]), sig(v[2])} }

// findFaces groups a glass part's near-vertical triangles into planar, connected faces and keeps those at least minSize wide and tall.
func findFaces(world []vec3, idx []uint32, flip bool, minSize float64, di, pi int, object string) []candidate {
	type planeKey struct{ nx, ny, nz, d int64 }
	planes := map[planeKey][]int{}
	var keys []planeKey
	normals := map[int]vec3{}
	for t := 0; t+2 < len(idx); t += 3 {
		a, b, c := world[idx[t]], world[idx[t+1]], world[idx[t+2]]
		n := b.sub(a).cross(c.sub(a))
		if n.len() < 1e-9 {
			continue
		}
		n = n.norm()
		if flip {
			n = n.scale(-1)
		}
		if math.Abs(n[1]) > 0.25 {
			continue
		}
		// Windows stand upright, so their faces are levelled to a horizontal normal.
		n = vec3{n[0], 0, n[2]}.norm()
		k := planeKey{int64(math.Round(n[0] * 1000)), 0, int64(math.Round(n[2] * 1000)), int64(math.Round(n.dot(a) * 1000))}
		if _, ok := planes[k]; !ok {
			keys = append(keys, k)
		}
		planes[k] = append(planes[k], t)
		normals[t] = n
	}
	var out []candidate
	for _, k := range keys {
		tris := planes[k]
		// Connected components through shared, welded vertex positions.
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
		owner := map[[3]int64]int{}
		for i, t := range tris {
			for c := range 3 {
				p := world[idx[t+c]]
				key := [3]int64{int64(math.Round(p[0] * 1e4)), int64(math.Round(p[1] * 1e4)), int64(math.Round(p[2] * 1e4))}
				if j, ok := owner[key]; ok {
					parent[find(i)] = find(j)
				} else {
					owner[key] = i
				}
			}
		}
		groups := map[int][]int{}
		var roots []int
		for i := range tris {
			r := find(i)
			if _, ok := groups[r]; !ok {
				roots = append(roots, r)
			}
			groups[r] = append(groups[r], tris[i])
		}
		for _, r := range roots {
			g := groups[r]
			n := normals[g[0]]
			right := vec3{0, 1, 0}.cross(n).norm()
			up := n.cross(right)
			c := candidate{drawable: di, part: pi, tris: g, normal: n, right: right, up: up, object: object,
				umin: math.Inf(1), umax: math.Inf(-1), vmin: math.Inf(1), vmax: math.Inf(-1)}
			c.d = n.dot(world[idx[g[0]]])
			for _, t := range g {
				for k := range 3 {
					p := world[idx[t+k]]
					u, v := p.dot(right), p.dot(up)
					c.umin, c.umax = min(c.umin, u), max(c.umax, u)
					c.vmin, c.vmax = min(c.vmin, v), max(c.vmax, v)
				}
			}
			if c.umax-c.umin >= minSize && c.vmax-c.vmin >= minSize {
				out = append(out, c)
			}
		}
	}
	return out
}

// outward reports whether the face can be seen from outside: a ray along its normal from any of five points on it leaves every triangle behind.
func outward(c *candidate, boxes []triBox) bool {
	plane := c.normal.scale(c.d + 1e-3)
	for _, f := range [5][2]float64{{0.5, 0.5}, {0.2, 0.2}, {0.8, 0.2}, {0.2, 0.8}, {0.8, 0.8}} {
		u := c.umin + f[0]*(c.umax-c.umin)
		v := c.vmin + f[1]*(c.vmax-c.vmin)
		o := plane.add(c.right.scale(u)).add(c.up.scale(v))
		if !rayBlocked(o, c.normal, boxes) {
			return true
		}
	}
	return false
}

func rayBlocked(o, d vec3, boxes []triBox) bool {
	for bi := range boxes {
		bx := &boxes[bi]
		if !rayHitsBox(o, d, bx.min, bx.max) {
			continue
		}
		for _, t := range bx.tris {
			if rayTri(o, d, t) {
				return true
			}
		}
	}
	return false
}

func rayHitsBox(o, d, lo, hi vec3) bool {
	t0, t1 := 0.0, math.Inf(1)
	for k := range 3 {
		if math.Abs(d[k]) < 1e-12 {
			if o[k] < lo[k] || o[k] > hi[k] {
				return false
			}
			continue
		}
		a, b := (lo[k]-o[k])/d[k], (hi[k]-o[k])/d[k]
		if a > b {
			a, b = b, a
		}
		t0, t1 = max(t0, a), min(t1, b)
		if t0 > t1 {
			return false
		}
	}
	return true
}

// rayTri is Möller-Trumbore, counting hits in front of o from either side.
func rayTri(o, d vec3, t worldTri) bool {
	e1, e2 := t.b.sub(t.a), t.c.sub(t.a)
	p := d.cross(e2)
	det := e1.dot(p)
	if math.Abs(det) < 1e-12 {
		return false
	}
	inv := 1 / det
	s := o.sub(t.a)
	u := s.dot(p) * inv
	if u < 0 || u > 1 {
		return false
	}
	q := s.cross(e1)
	v := d.dot(q) * inv
	if v < 0 || u+v > 1 {
		return false
	}
	return e2.dot(q)*inv > 1e-6
}

// rewriteParts moves every window's triangles out of its glass part into an interior part of the same drawable, with fresh mesh ids for both, since a shared mesh no longer matches.
func rewriteParts(b *scenemodel.Built, cands []candidate, wins []Window, nextMesh, interiorMat uint32) (int, error) {
	type key struct{ d, p int }
	byPart := map[key][]int{}
	var order []key
	for i, c := range cands {
		k := key{c.drawable, c.part}
		if _, ok := byPart[k]; !ok {
			order = append(order, k)
		}
		byPart[k] = append(byPart[k], i)
	}
	slices.SortFunc(order, func(a, b key) int { return cmp.Or(cmp.Compare(a.d, b.d), cmp.Compare(a.p, b.p)) })
	written := 0
	// New parts are appended after the loop so the part indices of order stay valid.
	added := map[int][]scenemodel.Part{}
	drop := map[key]bool{}
	for _, k := range order {
		d := b.Drawables[k.d]
		src := d.Parts[k.p]
		m := d.Node.WorldMatrix()
		moved := map[int]bool{}
		var mesh render3d.Mesh
		var colors []math3d.Vec4
		hasN := len(src.Mesh.Normals) == len(src.Mesh.Positions)
		hasC := len(src.VertexColors) == len(src.Mesh.Positions)
		addedIndex := len(added[k.d])
		for _, wi := range byPart[k] {
			c := cands[wi]
			start := len(mesh.Positions)
			remap := map[uint32]uint32{}
			for _, t := range c.tris {
				moved[t] = true
				for j := range 3 {
					vi := src.Mesh.Indices[t+j]
					ni, ok := remap[vi]
					if !ok {
						ni = uint32(len(mesh.Positions))
						remap[vi] = ni
						p := src.Mesh.Positions[vi]
						w := fromVec(m.TransformPoint(p))
						u := (w.dot(c.right) - c.umin) / (c.umax - c.umin)
						v := (c.vmax - w.dot(c.up)) / (c.vmax - c.vmin)
						mesh.Positions = append(mesh.Positions, p)
						if hasN {
							mesh.Normals = append(mesh.Normals, src.Mesh.Normals[vi])
						} else {
							mesh.Normals = append(mesh.Normals, faceNormal(src.Mesh, c.tris[0]))
						}
						mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(clamp01(u)), Y: float32(clamp01(v))})
						lit := float32(0)
						if wins[wi].Lit {
							lit = 1
						}
						mesh.UV2s = append(mesh.UV2s, math3d.Vec2{X: float32(wins[wi].Cell), Y: lit})
						if hasC {
							colors = append(colors, src.VertexColors[vi])
						}
					}
					mesh.Indices = append(mesh.Indices, ni)
				}
			}
			wins[wi].drawable, wins[wi].part, wins[wi].verts = k.d, addedIndex, [2]int{start, len(mesh.Positions)}
		}
		if err := mesh.GenerateMikkTSpaceTangents(); err != nil {
			return written, fmt.Errorf("object %q interior tangents: %w", d.Object, err)
		}
		added[k.d] = append(added[k.d], scenemodel.Part{
			Mesh:         mesh,
			MeshID:       nextMesh,
			MaterialID:   interiorMat,
			VertexColors: colors,
			Material: scenemodel.Material{
				Name:      InteriorMaterial,
				BaseColor: math3d.Vec4{X: 0.04, Y: 0.05, Z: 0.06, W: 1},
				Roughness: 0.1,
			},
		})
		nextMesh++
		written++

		var keep []uint32
		for t := 0; t+2 < len(src.Mesh.Indices); t += 3 {
			if !moved[t] {
				keep = append(keep, src.Mesh.Indices[t], src.Mesh.Indices[t+1], src.Mesh.Indices[t+2])
			}
		}
		if len(keep) == 0 {
			drop[k] = true
			continue
		}
		rest := src.Mesh
		rest.Indices = keep
		// A fresh part loses the name its glTF material came with, so the name moves onto the material.
		mat := src.Material
		mat.Name = src.MaterialExportName()
		d.Parts[k.p] = scenemodel.Part{Mesh: rest, MeshID: nextMesh, MaterialID: src.MaterialID, Material: mat, VertexColors: src.VertexColors}
		nextMesh++
	}
	// Mesh and material ids index the scene's counts, so the counts grow to cover the new ones.
	b.Meshes = max(b.Meshes, int(nextMesh))
	b.Materials = max(b.Materials, int(interiorMat)+1)
	for di, parts := range added {
		d := b.Drawables[di]
		var kept []scenemodel.Part
		for pi, p := range d.Parts {
			if !drop[key{di, pi}] {
				kept = append(kept, p)
			}
		}
		base := len(kept)
		d.Parts = append(kept, parts...)
		for i := range wins {
			if wins[i].drawable == di {
				wins[i].part += base
			}
		}
	}
	return written, nil
}

// faceNormal is the object-space unit normal of the triangle at t.
func faceNormal(m render3d.Mesh, t int) math3d.Vec3 {
	a, b, c := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
	return b.Sub(a).Cross(c.Sub(a)).Norm()
}

func clamp01(x float64) float64 { return min(1, max(0, x)) }
