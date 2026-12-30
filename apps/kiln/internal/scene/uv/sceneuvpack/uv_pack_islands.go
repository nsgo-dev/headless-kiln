package sceneuvpack

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// vertexLinks groups the vertices of a triangle list in a union-find whose roots are each group's lowest vertex.
type vertexLinks struct {
	parent []int32
	// used marks the vertices some triangle uses.
	used []bool
}

// linkTriangles links the vertices of each triangle of n vertices; indices may be nil for an unindexed list.
func linkTriangles(n int, indices []uint32) *vertexLinks {
	l := &vertexLinks{parent: make([]int32, n), used: make([]bool, n)}
	for i := range l.parent {
		l.parent[i] = int32(i)
	}
	for t := range triangleCount(n, indices) {
		v := triangleAt(indices, t)
		l.union(v[0], v[1])
		l.union(v[0], v[2])
		for _, k := range v {
			l.used[k] = true
		}
	}
	return l
}

func triangleCount(n int, indices []uint32) int {
	if len(indices) > 0 {
		return len(indices) / 3
	}
	return n / 3
}

func triangleAt(indices []uint32, t int) [3]int32 {
	if len(indices) > 0 {
		return [3]int32{int32(indices[3*t]), int32(indices[3*t+1]), int32(indices[3*t+2])}
	}
	return [3]int32{int32(3 * t), int32(3*t + 1), int32(3*t + 2)}
}

func (l *vertexLinks) find(i int32) int32 {
	for l.parent[i] != i {
		l.parent[i] = l.parent[l.parent[i]]
		i = l.parent[i]
	}
	return i
}

func (l *vertexLinks) union(a, b int32) {
	ra, rb := l.find(a), l.find(b)
	l.parent[max(ra, rb)] = min(ra, rb)
}

// label numbers the groups from 0 in the order of their lowest vertex and returns each vertex's, or -1 for a vertex no triangle uses, and their count.
func (l *vertexLinks) label() ([]int, int) {
	out := make([]int, len(l.parent))
	index := map[int32]int{}
	for v := range out {
		out[v] = -1
		if !l.used[v] {
			continue
		}
		r := l.find(int32(v))
		ci, ok := index[r]
		if !ok {
			ci = len(index)
			index[r] = ci
		}
		out[v] = ci
	}
	return out, len(index)
}

// packIslands labels the vertices of a triangle list with the UV islands packing moves, numbered as UVIslands numbers its own: the triangles linked through a shared vertex or a mesh edge, one with the same two positions and UVs in both, so islands that share UVs but no edge, such as copies stacked on one another or tiles that touch, are apart. An island without UV area covers no texels, and stays with the first other island that has a UV of its own.
func packIslands(positions []math3d.Vec3, uvs []math3d.Vec2, indices []uint32) ([]int, int) {
	n := len(uvs)
	l := linkTriangles(n, indices)
	// Vertices split along a normal seam share their position and UV; point numbers those, and only their edges can link triangles that share no vertex.
	type pointKey struct {
		p  math3d.Vec3
		uv math3d.Vec2
	}
	point, copies := make([]int32, n), make([]int32, 0, n)
	points := make(map[pointKey]int32, n)
	for v := range n {
		if !l.used[v] {
			continue
		}
		k := pointKey{positions[v], uvs[v]}
		id, ok := points[k]
		if !ok {
			id = int32(len(copies))
			points[k] = id
			copies = append(copies, 0)
		}
		point[v] = id
		copies[id]++
	}
	nt := triangleCount(n, indices)
	edges := map[[2]int32]int32{}
	for t := range nt {
		v := triangleAt(indices, t)
		for k := range 3 {
			a, b := v[k], v[(k+1)%3]
			pa, pb := point[a], point[b]
			if copies[pa] < 2 || copies[pb] < 2 || pa == pb {
				continue
			}
			e := [2]int32{min(pa, pb), max(pa, pb)}
			if o, ok := edges[e]; ok {
				l.union(o, a)
			} else {
				edges[e] = a
			}
		}
	}

	area := make([]float64, n)
	for t := range nt {
		v := triangleAt(indices, t)
		area[l.find(v[0])] += uvTriArea(uvs[v[0]], uvs[v[1]], uvs[v[2]])
	}
	root := make([]int32, n)
	flat := false
	for v := range n {
		root[v] = l.find(int32(v))
		flat = flat || l.used[v] && area[root[v]] <= minIslandUVArea
	}
	if !flat {
		return l.label()
	}
	// The first vertex at each UV, of an island with area where there is one.
	byUV := make(map[math3d.Vec2]int32, n)
	for v := range n {
		if !l.used[v] {
			continue
		}
		if o, ok := byUV[uvs[v]]; !ok || area[root[o]] <= minIslandUVArea && area[root[v]] > minIslandUVArea {
			byUV[uvs[v]] = int32(v)
		}
	}
	joined := make([]bool, n)
	for v := range n {
		r := root[v]
		if !l.used[v] || joined[r] || area[r] > minIslandUVArea {
			continue
		}
		if o := byUV[uvs[v]]; root[o] != r {
			l.union(o, r)
			joined[r] = true
		}
	}
	return l.label()
}

// minIslandUVArea is the UV area an island must exceed to have a scale of its own; islands below it collapse to a point.
const minIslandUVArea = 1e-18

func uvTriArea(a, b, c math3d.Vec2) float64 {
	return 0.5 * math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X)))
}

// islandSize sums an island's triangles: their areas and the lengths of their edges, in UV space and in metres.
type islandSize struct {
	uvArea, worldArea     float64
	uvLength, worldLength float64
}

// addTriangle adds a triangle's world area and edge lengths; the caller adds its UV area.
func (s *islandSize) addTriangle(ua, ub, uc math3d.Vec2, a, b, c [3]float64) {
	s.worldArea += 0.5 * scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)))
	for _, e := range [3][2]math3d.Vec2{{ua, ub}, {ub, uc}, {uc, ua}} {
		s.uvLength += math.Hypot(float64(e[1].X)-float64(e[0].X), float64(e[1].Y)-float64(e[0].Y))
	}
	for _, e := range [3][2][3]float64{{a, b}, {b, c}, {c, a}} {
		s.worldLength += scenesculpt.Norm3(scenecore3.Sub3(e[1], e[0]))
	}
}

func (s *islandSize) add(o islandSize) {
	s.uvArea += o.uvArea
	s.worldArea += o.worldArea
	s.uvLength += o.uvLength
	s.worldLength += o.worldLength
}

// maxAreaOverLength is how far the scale an island's areas give may exceed the one its edges give. The two agree on an island that keeps its shape, and differ by this much on one squeezed about 60 times more one way than the other.
const maxAreaOverLength = 4

// scale is the factor from the island's UVs to metres on its plane: the square root of its world area over its UV area, which gives every island one texel density, or 0 for an island without UV area. A sliver's UV area is mostly rounding, though, and its square root can blow the sliver up to hundreds of times its length, so past maxAreaOverLength the scale is the length of the island's edges in metres over their length in UV space.
func (s *islandSize) scale() float64 {
	if !(s.uvArea > minIslandUVArea && s.worldArea > 0) {
		return 0
	}
	byArea, byLength := math.Sqrt(s.worldArea/s.uvArea), s.worldLength/s.uvLength
	if byArea > maxAreaOverLength*byLength {
		return byLength
	}
	return byArea
}

// OverlappingTriangles counts the triangles of a triangle list that share inside area in UV space with one of about their size or larger, so of two stacked copies one counts. Triangles too thin to cover texels are left out, and each is shrunk by a hundredth, so neighbours whose edges meet within rounding do not count.
func OverlappingTriangles(uvs []math3d.Vec2, indices []uint32) int {
	nt := triangleCount(len(uvs), indices)
	total := 0.0
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for t := range nt {
		v := triangleAt(indices, t)
		total += uvTriArea(uvs[v[0]], uvs[v[1]], uvs[v[2]])
		for _, k := range v {
			x, y := float64(uvs[k].X), float64(uvs[k].Y)
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
	}
	extent := max(x1-x0, y1-y0)
	if !(total > 0) || !(extent > 0) || math.IsInf(total, 1) || math.IsInf(extent, 1) {
		return 0
	}
	// An average triangle is about 1 across, or more where the layout is mostly empty.
	scale := min(math.Sqrt(float64(nt)/total), 512/extent)
	type tri struct {
		p     [3][2]float64
		level int
	}
	tris := make([]tri, 0, nt)
	for t := range nt {
		v := triangleAt(indices, t)
		var p [3][2]float64
		var c [2]float64
		for k, i := range v {
			p[k] = [2]float64{(float64(uvs[i].X) - x0) * scale, (float64(uvs[i].Y) - y0) * scale}
			c[0], c[1] = c[0]+p[k][0]/3, c[1]+p[k][1]/3
		}
		area := (p[1][0]-p[0][0])*(p[2][1]-p[0][1]) - (p[1][1]-p[0][1])*(p[2][0]-p[0][0])
		longest := 0.0
		for k := range 3 {
			q := p[(k+1)%3]
			longest = max(longest, math.Hypot(q[0]-p[k][0], q[1]-p[k][1]))
		}
		if math.Abs(area) <= 1e-3*longest {
			continue
		}
		if area < 0 {
			p[1], p[2] = p[2], p[1]
		}
		for k := range p {
			p[k] = [2]float64{p[k][0] + (c[0]-p[k][0])*0.01, p[k][1] + (c[1]-p[k][1])*0.01}
		}
		tris = append(tris, tri{p: p, level: int(math.Ceil(math.Log2(longest) / 2))})
	}
	// Each level holds the triangles that fit its cells, four times as wide as the next one's. Going from the largest down, a triangle meets those before it in a few cells of each level, however uneven their sizes.
	slices.SortStableFunc(tris, func(a, b tri) int { return cmp.Compare(b.level, a.level) })
	var levels []int
	cells := map[[3]int][]int32{}
	count := 0
	for i := range tris {
		t := &tris[i]
		if len(levels) == 0 || levels[len(levels)-1] != t.level {
			levels = append(levels, t.level)
		}
		lo := [2]float64{min(t.p[0][0], t.p[1][0], t.p[2][0]), min(t.p[0][1], t.p[1][1], t.p[2][1])}
		hi := [2]float64{max(t.p[0][0], t.p[1][0], t.p[2][0]), max(t.p[0][1], t.p[1][1], t.p[2][1])}
		overlaps := false
		for _, level := range levels {
			size := math.Ldexp(1, 2*level)
			for x := int(math.Floor(lo[0] / size)); x <= int(math.Floor(hi[0]/size)); x++ {
				for y := int(math.Floor(lo[1] / size)); y <= int(math.Floor(hi[1]/size)); y++ {
					k := [3]int{level, x, y}
					overlaps = overlaps || slices.ContainsFunc(cells[k], func(o int32) bool { return scenemesh.TrianglesOverlap(t.p, tris[o].p) })
					if level == t.level {
						cells[k] = append(cells[k], int32(i))
					}
				}
			}
		}
		if overlaps {
			count++
		}
	}
	return count
}

// OverlappingUVs counts, for each object of b that has some, the triangles that overlap others of their own part in UV set channel, as those of an island folded over itself still do once PackBuiltUVs packed it with opts. It looks at the parts that packs: the visible ones of objectID and its descendants, or of every object when it is empty, without the pinned ones.
func OverlappingUVs(b *scenemodel.Built, objectID string, opts UVPackOptions, channel int) (map[string]int, error) {
	root := b.Objects[objectID]
	if objectID != "" && root == nil {
		return nil, fmt.Errorf("unknown object id %q", objectID)
	}
	pin, err := newUVPinMatcher(b, opts.PinMaterials, opts.PinObjects)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			uvs := p.Mesh.UVs
			if channel == 1 {
				uvs = p.Mesh.UV2s
			}
			if len(uvs) != len(p.Mesh.Positions) || pin.match(d, p) {
				continue
			}
			if n := OverlappingTriangles(uvs, p.Mesh.Indices); n > 0 {
				out[d.Object] += n
			}
		}
	}
	return out, nil
}
