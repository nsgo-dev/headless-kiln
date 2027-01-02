package scenesurface

import (
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
)

// wear is how much lighter use leaves a surface's edges, and how much darker dirt and shade leave its joints, as fractions of its colour.
var wear = map[Surface][2]float64{
	Wood: {0.3, 0.5}, PolishedWood: {0.1, 0.3}, planks: {0.3, 0.5}, Stone: {0.3, 0.5}, Brick: {0, 0.5}, Masonry: {0.3, 0.5}, Bark: {0, 0.45}, Leather: {0.1, 0.35}, Paint: {0.2, 0.4}, PaintedWood: {0.2, 0.45}, Cloth: {0.08, 0.3}, Velvet: {0, 0.25}, Rope: {0, 0.45}, Foliage: {0, 0.45}, Grass: {0, 0.45}, Straw: {0, 0.45}, Moss: {0, 0.45}, Soil: {0, 0.45},
	Marble: {0.06, 0.35}, Concrete: {0.15, 0.4}, Plaster: {0.08, 0.35}, Terracotta: {0.12, 0.4}, Sand: {0, 0.4}, Tiles: {0.1, 0.4}, Roof: {0.1, 0.5}, Slate: {0.2, 0.5}, Shingle: {0.2, 0.5}, Thatch: {0, 0.5}, Twill: {0.12, 0.3}, Knit: {0, 0.35}, Wicker: {0.1, 0.5},
	Polished: {0.12, 0.3}, Brushed: {0.25, 0.4}, Cast: {0.35, 0.5}, Worn: {0.4, 0.55},
}

const (
	jointRays = 16
	// A joint shades what lies within a twentieth of the model's longest side of it, but no more than farthestJoint metres.
	farthestJoint = 0.2
	// mostJointed is the number of vertices past which shade leaves the joints out, whose rays would take minutes.
	mostJointed = 400_000
)

// shaded is a dressed part with what its own shape does to its colour.
type shaded struct {
	p       *scenemodel.Part
	surface Surface
	// edge says for each vertex how much it lies on a worn edge, joint how deep in a joint, both 0 to 1; nil for none.
	edge, joint []float64
}

// shade writes the wear of each dressed part's own shape into its vertex colours: lighter along bevels, darker where parts meet and in creases. It adds no triangle, so a joint only darkens where the mesh has vertices close to it. Parts that bend keep an even colour, since splitting their vertices would part their morph targets.
func shade(ctx context.Context, b *scenemodel.Built, surface map[*scenemodel.Part]Surface, strength float64) error {
	var (
		parts []*shaded
		tris  [][3][3]float64
		verts int
	)
	groups := map[uint32][]*shaded{}
	size := extent(b)
	if size <= 0 || strength <= 0 {
		return nil
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		for i := range d.Parts {
			if err := ctx.Err(); err != nil {
				return err
			}
			p := &d.Parts[i]
			bends := scenecore2.PartSkinned(d, p) || len(d.MorphTargets(i)) > 0
			if !bends && p.Material.AlphaMode == 0 {
				pos := worldPositions(p, world)
				scenecore2.ForEachTriangle(p.Mesh, func(a, b, c int) { tris = append(tris, [3][3]float64{pos[a], pos[b], pos[c]}) })
			}
			s, ok := surface[p]
			if !ok || s == Plain || s == Kept || !dressed(p) {
				continue
			}
			o := &shaded{p: p, surface: s}
			if !bends {
				o.edge = splitEdges(p, world)
				verts += len(p.Mesh.Positions)
			}
			parts = append(parts, o)
			groups[p.MaterialID] = append(groups[p.MaterialID], o)
		}
	}
	if verts <= mostJointed {
		bvh := scenecore8.NewSurfaceBVH(tris)
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil {
				continue
			}
			world := d.Node.WorldMatrix()
			for i := range d.Parts {
				j := slices.IndexFunc(parts, func(o *shaded) bool { return o.p == &d.Parts[i] })
				if j < 0 || parts[j].edge == nil {
					continue
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				o := parts[j]
				pos := worldPositions(o.p, world)
				flip := world.Det() < 0
				turn := math3d.Mat3FromMat4(world)
				if inv, ok := turn.Inverse(); ok {
					turn = inv.Transpose()
				}
				normals := scenevetclinic.ComputeWorldNormals(&o.p.Mesh, pos, turn, flip)
				topo := scenevetclinic.BuildWeldedTopology(pos, o.p.Mesh, flip)
				reach := min(size*0.05, farthestJoint)
				ao := scenevetclinic.ComputeVertexAO(bvh, pos, normals, topo, jointRays, reach*4e-3, reach, j)
				o.joint = joints(o, pos, ao, reach)
			}
		}
	}
	for _, o := range parts {
		g := groups[o.p.MaterialID]
		if g == nil {
			continue
		}
		delete(groups, o.p.MaterialID)
		light, dark := wear[o.surface][0]*strength, min(0.9, wear[o.surface][1]*strength)
		marked := func(vs []float64) bool { return slices.ContainsFunc(vs, func(v float64) bool { return v > 0.02 }) }
		if !slices.ContainsFunc(g, func(o *shaded) bool { return light > 0 && marked(o.edge) || marked(o.joint) }) {
			continue
		}
		// COLOR_0 stops at white, so the edges are the material's own colour raised by gain and the faces are as far below it.
		c := &o.p.Material.BaseColor
		gain := 1.0
		if top := float64(max(c.X, c.Y, c.Z)); light > 0 && slices.ContainsFunc(g, func(o *shaded) bool { return marked(o.edge) }) {
			gain = 1 + light
			if top > 0 {
				gain = max(1, min(gain, 1/top))
			}
		}
		for _, q := range g {
			q.paint(gain, light, dark)
		}
	}
	return nil
}

func dressed(p *scenemodel.Part) bool {
	return p.Material.MetallicRoughnessTexture != nil && len(p.Mesh.UVs) == len(p.Mesh.Positions)
}

func worldPositions(p *scenemodel.Part, world math3d.Mat4) [][3]float64 {
	pos := make([][3]float64, len(p.Mesh.Positions))
	for i, v := range p.Mesh.Positions {
		q := world.TransformPoint(v)
		pos[i] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
	}
	return pos
}

// joints turns the open sky ao of each vertex into how deep it lies in a joint. A vertex of a face much wider than reach counts less, since its shade would spread over the whole face.
func joints(o *shaded, pos [][3]float64, ao []float64, reach float64) []float64 {
	long := make([]float64, len(pos))
	scenecore2.ForEachTriangle(o.p.Mesh, func(a, b, c int) {
		l := max(length(sub(pos[a], pos[b])), length(sub(pos[b], pos[c])), length(sub(pos[c], pos[a])))
		long[a], long[b], long[c] = max(long[a], l), max(long[b], l), max(long[c], l)
	})
	out := make([]float64, len(pos))
	for i := range out {
		out[i] = min(1, max(0, 0.92-ao[i])/0.75)
		if o.edge[i] <= 0 {
			out[i] *= 1 - ease(reach*1.5, reach*5, long[i])
		}
	}
	return out
}

func (o *shaded) paint(gain, light, dark float64) {
	p := o.p
	n := len(p.Mesh.Positions)
	colors := p.VertexColors
	if len(colors) != n {
		colors = make([]math3d.Vec4, n)
		for i := range colors {
			colors[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		}
	} else {
		colors = slices.Clone(colors)
	}
	for i := range colors {
		v := 1.0
		if o.edge != nil {
			v += light * o.edge[i]
		}
		if o.joint != nil {
			v *= 1 - dark*o.joint[i]
		}
		f := float32(min(1, v/gain))
		c := &colors[i]
		c.X, c.Y, c.Z = c.X*f, c.Y*f, c.Z*f
	}
	p.VertexColors = colors
	p.Mesh.LinearColors = slices.Clone(colors)
	g := float32(gain)
	b := &p.Material.BaseColor
	b.X, b.Y, b.Z = min(1, b.X*g), min(1, b.Y*g), min(1, b.Z*g)
}

// splitEdges finds the bevels of p, the narrow strips that turn from one broad face into another, gives them vertices of their own, and returns for each vertex how sharply its strip turns, 0 to 1.
func splitEdges(p *scenemodel.Part, world math3d.Mat4) []float64 {
	m := &p.Mesh
	pos, tri, n := corners(*m, world)
	shells := layOut(pos, tri, n, 0)
	flip := 1.0
	if world.Det() < 0 {
		flip = -1
	}
	index := func(i int) int { return i }
	if len(m.Indices) >= 3 {
		index = func(i int) int { return int(m.Indices[i]) }
	}
	// Corners join by place, so that a hard edge or a seam still has two faces.
	at := map[math3d.Vec3]int32{}
	id := make([]int32, len(m.Positions))
	for v, q := range m.Positions {
		k, ok := at[q]
		if !ok {
			k = int32(len(at))
			at[q] = k
		}
		id[v] = k
	}
	type side struct {
		tri   int32
		twice bool
	}
	sides := map[[2]int32]side{}
	normal, area := make([]vec, len(tri)), make([]float64, len(tri))
	// Triangles in one plane are one face, however it is cut up; face finds the first of them.
	parent := make([]int32, len(tri))
	face := func(t int32) int32 {
		for parent[t] != t {
			parent[t] = parent[parent[t]]
			t = parent[t]
		}
		return t
	}
	type fold struct {
		a, b         int32
		from, to     int32
		turn, length float64
	}
	var folds []fold
	for t := range tri {
		c := cross(sub(pos[t*3+1], pos[t*3]), sub(pos[t*3+2], pos[t*3]))
		normal[t], area[t], parent[t] = unit(c), length(c)/2, int32(t)
	}
	for t := range tri {
		if area[t] < 1e-14 {
			continue
		}
		for k := range 3 {
			a, b := id[index(t*3+k)], id[index(t*3+(k+1)%3)]
			e := sub(pos[t*3+(k+1)%3], pos[t*3+k])
			l := length(e)
			if l < 1e-9 {
				continue
			}
			other, ok := sides[[2]int32{b, a}]
			if !ok || other.twice {
				_, dup := sides[[2]int32{a, b}]
				sides[[2]int32{a, b}] = side{int32(t), dup}
				continue
			}
			o := normal[other.tri]
			// Along the edge as this triangle runs it, its neighbour turns away to the back where the edge is convex.
			turn := math.Atan2(dot(cross(o, normal[t]), e)/l, dot(o, normal[t])) * -flip
			switch {
			case math.Abs(turn) < 0.01:
				if x, y := face(int32(t)), face(other.tri); x != y {
					parent[max(x, y)] = min(x, y)
				}
			case math.Abs(turn) < 2.6: // past that they are the two sides of a sheet
				folds = append(folds, fold{int32(t), other.tri, a, b, turn, l})
			}
		}
	}
	// bend is how much a face turns away at its sides for its width, and around the length of its outline. Two faces share the turn between them by how far they reach from the edge, which goes by their areas: it belongs to a bevel and not to the broad faces beside it, however narrow the side of a plate is for its length, and the facets of a rounded corner have half of it each, the last ones beside the wall too.
	bend, around, whole := make([]float64, len(tri)), make([]float64, len(tri)), make([]float64, len(tri))
	for t := range tri {
		whole[face(int32(t))] += area[t]
	}
	for _, h := range folds {
		a, b := face(h.a), face(h.b)
		around[a] += h.length
		around[b] += h.length
		most := 1.0
		if math.Abs(h.turn) < sharpest {
			most = 0.5
		}
		bend[a] += h.turn * h.length / whole[a] * min(most, whole[b]/(whole[a]+whole[b]))
		bend[b] += h.turn * h.length / whole[b] * min(most, whole[a]/(whole[a]+whole[b]))
	}
	worn := make([]float64, len(tri))
	touched := make([]bool, len(at))
	thick := func(t int) float64 {
		s := shells[tri[t]].size
		return min(s[0], s[1], s[2])
	}
	for t := range tri {
		// A strip is at least four times as long as it is wide, which a facet of a rough stone is not. A round post turns 2 times in its thickness and a cube's face 3.
		f := face(int32(t))
		if area[t] < 1e-14 || around[f]*around[f] < 25*whole[f] {
			continue
		}
		if worn[t] = ease(8, 14, bend[f]*thick(t)); worn[t] > 0 {
			for k := range 3 {
				touched[id[index(t*3+k)]] = true
			}
		}
	}
	// Round a corner a bevel is cut into facets too short to be strips, which wear as its straight runs do.
	beside := map[int32][]int32{}
	for _, h := range folds {
		if a, b := face(h.a), face(h.b); math.Abs(h.turn) < sharpest {
			beside[a], beside[b] = append(beside[a], b), append(beside[b], a)
		}
	}
	var spread []int32
	reached := map[int32]bool{}
	for t, w := range worn {
		if f := face(int32(t)); w > 0 && !reached[f] {
			reached[f], spread = true, append(spread, f)
		}
	}
	for len(spread) > 0 {
		f := spread[0]
		spread = spread[1:]
		for _, g := range beside[f] {
			if !reached[g] && bend[g]*thick(int(g)) > 8 {
				reached[g], spread = true, append(spread, g)
			}
		}
	}
	for t := range tri {
		if f := face(int32(t)); worn[t] == 0 && reached[f] && area[t] >= 1e-14 {
			worn[t] = ease(8, 14, bend[f]*thick(t))
			for k := range 3 {
				touched[id[index(t*3+k)]] = true
			}
		}
	}
	// The small patch where three bevels meet is no strip, but wears with them.
	for t := range tri {
		f := face(int32(t))
		if worn[t] == 0 && around[f]*around[f] < 25*whole[f] && bend[f]*thick(t) > 10 && touched[id[index(t*3)]] && touched[id[index(t*3+1)]] && touched[id[index(t*3+2)]] {
			worn[t] = ease(8, 14, bend[f]*thick(t))
		}
	}
	// The sides of a flute or a rib are as narrow as a bevel, but one of their long edges is hollow. Light on them would show their facets, so it lies on the ridges between them and fades down the sides.
	hollow := make([]float64, len(tri))
	for _, h := range folds {
		if h.turn < -0.03 {
			hollow[face(h.a)] += h.length
			hollow[face(h.b)] += h.length
		}
	}
	ribbed := make([]bool, len(tri))
	for f := range tri {
		ribbed[f] = hollow[f] > 0.25*around[f]
	}
	for _, h := range folds {
		// A facet may be two triangles that lie a little out of one plane.
		if a, b := face(h.a), face(h.b); math.Abs(h.turn) < 0.1 && max(whole[a], whole[b]) < 4*min(whole[a], whole[b]) {
			ribbed[h.a] = ribbed[h.a] || hollow[b] > 0.25*around[b]
			ribbed[h.b] = ribbed[h.b] || hollow[a] > 0.25*around[a]
		}
	}
	ribs := map[int32]bool{}
	for t := range tri {
		if worn[t] > 0 && (ribbed[t] || ribbed[face(int32(t))]) {
			worn[t], ribs[tri[t]] = 0, true
		}
	}
	ridge := make([]float64, len(at))
	for _, h := range folds {
		if ribs[tri[h.a]] && (ribbed[face(h.a)] || ribbed[h.a]) && (ribbed[face(h.b)] || ribbed[h.b]) {
			w := ease(0.2, 1.2, h.turn)
			ridge[h.from], ridge[h.to] = max(ridge[h.from], w), max(ridge[h.to], w)
		}
	}
	sum, count := make([]float64, len(at)), make([]float64, len(at))
	any := false
	for t, w := range worn {
		if w <= 0 {
			continue
		}
		any = true
		for k := range 3 {
			v := id[index(t*3+k)]
			sum[v] += w
			count[v]++
		}
	}
	edge := make([]float64, len(m.Positions))
	for v := range edge {
		edge[v] = ridge[id[v]]
	}
	if !any {
		return edge
	}
	if len(m.Indices) < 3 {
		m.Indices = make([]uint32, len(tri)*3)
		for i := range m.Indices {
			m.Indices[i] = uint32(i)
		}
	} else {
		m.Indices = slices.Clone(m.Indices)
	}
	// A vertex that a strip shares with a broad face is split, so that the light stops at the bevel's border.
	broad, strip := make([]bool, len(m.Positions)), make([]bool, len(m.Positions))
	for t, w := range worn {
		for k := range 3 {
			if v := m.Indices[t*3+k]; w > 0 {
				strip[v] = true
			} else {
				broad[v] = true
			}
		}
	}
	twin := make([]uint32, len(m.Positions))
	for v := range len(twin) {
		if !strip[v] {
			continue
		}
		e := sum[id[v]] / count[id[v]]
		if !broad[v] {
			edge[v] = e
			continue
		}
		twin[v] = uint32(len(edge))
		edge = append(edge, e)
		m.Positions = append(m.Positions, m.Positions[v])
		m.Normals = again(m.Normals, v)
		m.UVs = again(m.UVs, v)
		m.UV2s = again(m.UV2s, v)
		m.Tangents = again(m.Tangents, v)
		m.Colors = again(m.Colors, v)
		m.LinearColors = again(m.LinearColors, v)
		p.VertexColors = again(p.VertexColors, v)
	}
	for t, w := range worn {
		if w <= 0 {
			continue
		}
		for k := range 3 {
			if v := m.Indices[t*3+k]; twin[v] > 0 {
				m.Indices[t*3+k] = twin[v]
			}
		}
	}
	return edge
}

// again appends s[v] to an attribute that has one value per vertex.
func again[T any](s []T, v int) []T {
	if v >= len(s) {
		return s
	}
	return append(s, s[v])
}

func length(a vec) float64 { return math.Sqrt(dot(a, a)) }

// ease rises smoothly from 0 at lo to 1 at hi.
func ease(lo, hi, x float64) float64 {
	x = min(1, max(0, (x-lo)/(hi-lo)))
	return x * x * (3 - 2*x)
}
