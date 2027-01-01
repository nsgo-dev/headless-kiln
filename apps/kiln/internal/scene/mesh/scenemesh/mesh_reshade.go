package scenemesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// reshadeFewer is how many times fewer triangles than its source a mesh needs before its normals are averaged over their area; above that a normal of one point of the source still stands for about its own area.
	reshadeFewer = 3
	// reshadeHardCos is the cosine of the angle between the normals of the two sides of an edge from which on it is hard, about 14 degrees, as render3d.SimplifyMesh has it.
	reshadeHardCos = 0.97
	// reshadeKeepCos leaves the normals around a corner alone while all of them lie within 8 degrees of the average, so the exact normals of machined parts stay.
	reshadeKeepCos = 0.990268
	// reshadeEdgeShare is the share of a hard edge that has to run along hard edges of the source, within reshadeEdgeReach of its length, for it to stay hard.
	reshadeEdgeShare = 0.75
	reshadeEdgeReach = 0.1
	reshadeEdgeSteps = 8
	// reshadeLooseShare is the share of the points along a source's hard edges at which such an edge has to end for the edges to be cracks: over two fifths of them do in a rock shaded smooth by angle, none in a machined part, whose hard edges close into outlines, and an eighth in a sculpted figure.
	reshadeLooseShare = 0.25
	// reshadeTurnCos is the cosine of 40 degrees: a hard edge across which the source, averaged over the triangle on either side, turns further than that is a ledge of the rock and stays hard.
	reshadeTurnCos = 0.766
)

// reshadeSamples are the barycentric weights, the corner's own first, of the points that stand for the third of a triangle nearest to one of its corners.
var reshadeSamples = [...][3]float64{{.88, .06, .06}, {.7, .24, .06}, {.7, .06, .24}, {.5, .34, .16}, {.5, .16, .34}, {.42, .29, .29}}

// ReshadeDecimated gives m, a decimation of a rough src to less than a third of its triangles, the normals src has on average over the area each corner of m stands for, and softens the hard edges src has only in short pieces.
// A corner the simplifier kept carries the normal of one point of src. Where src has relief finer than m's triangles, three such normals shade a triangle like none of the surface under it, and a crack of a few source edges grows into a crease as long as a triangle.
// It leaves alone sources whose hard edges do not end loose like cracks, for theirs outline faces that have exact normals, corners whose normals are close to the average already, and the split of vertices: only the values of m.Normals change, in a new slice.
func ReshadeDecimated(src, m render3d.Mesh) render3d.Mesh {
	nt := len(m.Indices) / 3
	if nt == 0 || len(src.Indices)/3 < reshadeFewer*nt || len(src.Normals) != len(src.Positions) || len(m.Normals) != len(m.Positions) {
		return m
	}
	from, ok := newReshadeSource(src)
	if !ok {
		return m
	}

	// The normals of src averaged over the third of each triangle next to each corner, weighted by the triangle's area.
	sums := make([][3]float64, 3*nt)
	scenesculpt.Parallel(nt, func(t int) {
		var p [3][3]float64
		for k := range 3 {
			p[k] = vec3d(m.Positions[m.Indices[3*t+k]])
		}
		face := scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0]))
		area := scenesculpt.Norm3(face)
		if !(area > 0) {
			return
		}
		for k := range 3 {
			var s [3]float64
			for _, w := range reshadeSamples {
				var q [3]float64
				for a := range 3 {
					q[a] = w[0]*p[k][a] + w[1]*p[(k+1)%3][a] + w[2]*p[(k+2)%3][a]
				}
				n := from.normal(q, face)
				for a := range 3 {
					s[a] += n[a] * area
				}
			}
			sums[3*t+k] = s
		}
	})

	// Corners that meet at a soft edge, or at a hard one src neither has nor turns at, share one normal.
	fan := newCornerFans(3 * nt)
	var hard []bool
	var pairs [][4]int32
	for _, e := range meshEdges(m) {
		if e.faces != 2 {
			continue
		}
		c, d := e.at[0], e.at[1]
		pairs = append(pairs, [4]int32{c[0], d[0], c[1], d[1]})
		hard = append(hard, !alike(m, c[0], d[0]) || !alike(m, c[1], d[1]))
	}
	scenesculpt.Parallel(len(pairs), func(i int) {
		if hard[i] {
			hard[i] = turns(sums, pairs[i][0]/3, pairs[i][1]/3) || from.hardAlong(vec3d(m.Positions[m.Indices[pairs[i][0]]]), vec3d(m.Positions[m.Indices[pairs[i][2]]]))
		}
	})
	for i, p := range pairs {
		if !hard[i] {
			fan.join(p[0], p[1])
			fan.join(p[2], p[3])
		}
	}

	total := make([][3]float64, 3*nt)
	for c := range sums {
		r := fan.root(int32(c))
		for a := range 3 {
			total[r][a] += sums[c][a]
		}
	}
	stale := make([]bool, 3*nt)
	for c := range total {
		total[c] = scenesculpt.Unit3(total[c])
	}
	for c := range sums {
		r := fan.root(int32(c))
		if n := vec3d(m.Normals[m.Indices[c]]); scenecore3.Dot3(n, total[r]) < reshadeKeepCos {
			stale[r] = true
		}
	}
	normals := append([]math3d.Vec3(nil), m.Normals...)
	for c := range sums {
		if r := fan.root(int32(c)); stale[r] && total[r] != ([3]float64{}) {
			n := total[r]
			normals[m.Indices[c]] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		}
	}
	m.Normals = normals
	return m
}

// turns reports whether the normals in sums, three for each triangle, turn sharply from triangle t to triangle u.
func turns(sums [][3]float64, t, u int32) bool {
	var n [2][3]float64
	for i, f := range [2]int32{t, u} {
		for k := range int32(3) {
			for a := range 3 {
				n[i][a] += sums[3*f+k][a]
			}
		}
		n[i] = scenesculpt.Unit3(n[i])
	}
	return scenecore3.Dot3(n[0], n[1]) < reshadeTurnCos
}

// ShadingError is the angle in degrees between the shading normals of m and those of src at the nearest point that faces the same way, averaged over the surface of m, and the area of m it is the average of. It is what m, a decimation of src, lost of the relief light falls on.
func ShadingError(src, m render3d.Mesh) (degrees, area float64) {
	if len(src.Normals) != len(src.Positions) || len(m.Normals) != len(m.Positions) || len(src.Indices) == 0 {
		return 0, 0
	}
	from := newSurfaceNormals(src)
	nt := len(m.Indices) / 3
	sums := make([][2]float64, nt)
	scenesculpt.Parallel(nt, func(t int) {
		var p, n [3][3]float64
		for k := range 3 {
			p[k], n[k] = vec3d(m.Positions[m.Indices[3*t+k]]), vec3d(m.Normals[m.Indices[3*t+k]])
		}
		face := scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0]))
		part := scenesculpt.Norm3(face) / 2 / float64(3*len(reshadeSamples))
		for k := range 3 {
			for _, w := range reshadeSamples {
				var q, got [3]float64
				for a := range 3 {
					q[a] = w[0]*p[k][a] + w[1]*p[(k+1)%3][a] + w[2]*p[(k+2)%3][a]
					got[a] = w[0]*n[k][a] + w[1]*n[(k+1)%3][a] + w[2]*n[(k+2)%3][a]
				}
				want := from.normal(q, face)
				if want == ([3]float64{}) {
					continue
				}
				c := scenecore3.Dot3(scenesculpt.Unit3(got), want)
				sums[t][0] += part * math.Acos(max(-1, min(1, c)))
				sums[t][1] += part
			}
		}
	})
	for _, s := range sums {
		degrees += s[0]
		area += s[1]
	}
	if !(area > 0) {
		return 0, 0
	}
	return degrees / area * 180 / math.Pi, area
}

// reshadeSource answers what the surface of a source mesh is like near a point.
type reshadeSource struct {
	m render3d.Mesh
	// faces are the geometric normals of tris, as long as twice their area.
	faces   [][3]float64
	tris    [][3][3]float64
	surface *scenecore7.SurfaceBVH
	// edges holds the hard edges as triangles whose last two corners coincide.
	edges *scenecore7.SurfaceBVH
}

// newReshadeSource indexes m, or returns false unless m is rough: its hard edges, at most half of all, are cracks that end in the middle of the surface.
func newReshadeSource(m render3d.Mesh) (*reshadeSource, bool) {
	var hard [][3][3]float64
	edges := meshEdges(m)
	// The number of edges that are not soft at each position, and whether one of them lies between two triangles.
	sharp := map[math3d.Vec3]int{}
	inner := map[math3d.Vec3]bool{}
	for _, e := range edges {
		if e.faces == 2 && alike(m, e.at[0][0], e.at[1][0]) && alike(m, e.at[0][1], e.at[1][1]) {
			continue
		}
		p, q := m.Positions[m.Indices[e.at[0][0]]], m.Positions[m.Indices[e.at[0][1]]]
		sharp[p]++
		sharp[q]++
		if e.faces == 2 {
			inner[p], inner[q] = true, true
		}
		a, b := vec3d(p), vec3d(q)
		hard = append(hard, [3][3]float64{a, b, b})
	}
	loose := 0
	for p := range inner {
		if sharp[p] == 1 {
			loose++
		}
	}
	if len(inner) == 0 || float64(loose) < reshadeLooseShare*float64(len(inner)) || 2*len(hard) > len(edges) {
		return nil, false
	}
	s := newSurfaceNormals(m)
	s.edges = scenecore8.NewSurfaceBVH(hard)
	return s, true
}

// newSurfaceNormals indexes the surface of m alone, without its hard edges.
func newSurfaceNormals(m render3d.Mesh) *reshadeSource {
	s := &reshadeSource{m: m, tris: make([][3][3]float64, len(m.Indices)/3), faces: make([][3]float64, len(m.Indices)/3)}
	for t := range s.tris {
		for k := range 3 {
			s.tris[t][k] = vec3d(m.Positions[m.Indices[3*t+k]])
		}
		s.faces[t] = scenecore3.Cross3(scenecore3.Sub3(s.tris[t][1], s.tris[t][0]), scenecore3.Sub3(s.tris[t][2], s.tris[t][0]))
	}
	s.surface = scenecore8.NewSurfaceBVH(s.tris)
	return s
}

// normal is the shading normal of the surface nearest to p among what faces the same way as face, or zero without any.
func (s *reshadeSource) normal(p, face [3]float64) [3]float64 {
	ti, _ := s.surface.Closest(p, func(ti int32) bool { return scenecore3.Dot3(s.faces[ti], face) > 0 })
	if ti < 0 {
		return [3]float64{}
	}
	t := &s.tris[ti]
	_, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	var n [3]float64
	for k, w := range [3]float64{1 - u - v, u, v} {
		x := vec3d(s.m.Normals[s.m.Indices[3*int(ti)+k]])
		for a := range 3 {
			n[a] += w * x[a]
		}
	}
	return scenesculpt.Unit3(n)
}

// hardAlong reports whether hard edges of the source run along most of the segment from a to b.
func (s *reshadeSource) hardAlong(a, b [3]float64) bool {
	d := scenecore3.Sub3(b, a)
	reach := reshadeEdgeReach * scenesculpt.Norm3(d)
	near := 0
	for i := range reshadeEdgeSteps {
		w := (float64(i) + 0.5) / reshadeEdgeSteps
		if ti, _ := s.edges.ClosestWithin([3]float64{a[0] + w*d[0], a[1] + w*d[1], a[2] + w*d[2]}, nil, reach); ti >= 0 {
			near++
		}
	}
	return float64(near) >= reshadeEdgeShare*reshadeEdgeSteps
}

// alike reports whether the normals at corners c and d of m belong to one smooth surface.
func alike(m render3d.Mesh, c, d int32) bool {
	return scenecore3.Dot3(vec3d(m.Normals[m.Indices[c]]), vec3d(m.Normals[m.Indices[d]])) >= reshadeHardCos
}

func vec3d(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

// meshEdge is an edge between two positions: how many triangles lie along it, and for the first two of them the corners at the first and at the second position.
type meshEdge struct {
	faces int32
	at    [2][2]int32
}

// meshEdges lists the edges of m in the order they appear, those of vertices at one position as one.
func meshEdges(m render3d.Mesh) []meshEdge {
	first := make(map[math3d.Vec3]uint32, len(m.Positions))
	ids := make([]uint32, len(m.Positions))
	for i, p := range m.Positions {
		id, ok := first[p]
		if !ok {
			id = uint32(i)
			first[p] = id
		}
		ids[i] = id
	}
	// The edges from a position to those after it hang in a chain: last is the newest edge of each position, and before, for each edge, the one that was so until it came. A position has few edges, so walking its chain is far faster than a map of all.
	last := make([]int32, len(m.Positions))
	for i := range last {
		last[i] = -1
	}
	edges := make([]meshEdge, 0, len(m.Indices)/2+1)
	before, to := make([]int32, 0, cap(edges)), make([]uint32, 0, cap(edges))
	for c := range m.Indices {
		d := c + 1
		if c%3 == 2 {
			d = c - 2
		}
		a, b, ca, cb := ids[m.Indices[c]], ids[m.Indices[d]], int32(c), int32(d)
		if a == b {
			continue
		}
		if a > b {
			a, b, ca, cb = b, a, cb, ca
		}
		i := last[a]
		for i >= 0 && to[i] != b {
			i = before[i]
		}
		if i < 0 {
			i = int32(len(edges))
			edges, before, to = append(edges, meshEdge{}), append(before, last[a]), append(to, b)
			last[a] = i
		}
		e := &edges[i]
		if e.faces < 2 {
			e.at[e.faces] = [2]int32{ca, cb}
		}
		e.faces++
	}
	return edges
}

// cornerFans joins corners into the fans that share a normal.
type cornerFans []int32

func newCornerFans(n int) cornerFans {
	f := make(cornerFans, n)
	for i := range f {
		f[i] = int32(i)
	}
	return f
}

func (f cornerFans) root(c int32) int32 {
	for f[c] != c {
		f[c] = f[f[c]]
		c = f[c]
	}
	return c
}

func (f cornerFans) join(a, b int32) {
	if a, b = f.root(a), f.root(b); a != b {
		f[max(a, b)] = min(a, b)
	}
}
