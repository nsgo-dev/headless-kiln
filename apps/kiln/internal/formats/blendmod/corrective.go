package blendmod

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Corrective Smooth flags, smoothing types and rest sources.
const (
	correctiveInvert     = 1
	correctiveOnlySmooth = 2
	correctivePin        = 4

	correctiveLengthWeighted = 1
	correctiveRestBind       = 1
)

// CorrectiveSmooth is the Corrective Smooth modifier, Mancewicz et al.'s delta mush as Blender's evaluated meshes show it. It smooths both the rest positions (the mesh's own, or those bound) and the deformed ones: each repeat moves every vertex, all at once, by the factor times its vertex group weight towards the mean of its edge neighbours, or with length weighting towards their mean weighted by the edges' current lengths, by twice the factor over its edge count; pinning the boundary keeps the vertices of edges on one face in place. Every face corner of a vertex has a frame from its two edges: the normal along their cross product, the tangent halving the angle between them. The vertex's offset from its smoothed rest position, taken into each corner's rest frame and out of the same corner's deformed frame, is averaged over its corners weighted by π less the deformed corner's angle, scaled and added to its smoothed deformed position.
func CorrectiveSmooth(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	var rest [][3]float32
	if v.Int("rest_source") == correctiveRestBind {
		fs := v.Float32s("bind_coords")
		n := min(int(v.Int("bind_coords_num")), len(fs)/3)
		if n == 0 {
			return nil, fmt.Errorf("the rest positions are not bound")
		}
		if n != len(m.Positions) {
			return nil, fmt.Errorf("the %d bound rest positions do not match the mesh's %d vertices", n, len(m.Positions))
		}
		rest = make([][3]float32, n)
		for i := range rest {
			rest[i] = [3]float32{fs[3*i], fs[3*i+1], fs[3*i+2]}
		}
	} else {
		if o.Mesh == nil || len(o.Mesh.Positions) != len(m.Positions) {
			return nil, fmt.Errorf("the original rest positions after a modifier that changes the vertices are not evaluated")
		}
		rest = o.Mesh.Positions
	}
	cs := correctiveSmooth{
		factor:   v.Float("lambda"),
		repeat:   int(v.Int("repeat")),
		length:   v.Int("smooth_type") == correctiveLengthWeighted,
		weights:  groupWeights(o, m, v.String("defgrp_name"), flag&correctiveInvert != 0),
		edges:    meshEdges(m),
		boundary: boundaryVertices(m, flag&correctivePin != 0),
		m:        m,
	}
	only, scale := flag&correctiveOnlySmooth != 0, v.Float("scale")
	smoothRest := cs.smooth(rest)
	var restFrames [][]cornerFrame
	if !only {
		restFrames = cs.frames(smoothRest)
	}
	return movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		sd := cs.smooth(ps)
		if only {
			return func(i int, _ [3]float64) [3]float64 { return sd[i] }
		}
		frames := cs.frames(sd)
		return func(i int, _ [3]float64) [3]float64 {
			d := sub(f64(rest[i]), smoothRest[i])
			var sum [3]float64
			total := 0.0
			for c, fd := range frames[i] {
				fr := restFrames[i][c]
				if !fd.ok || !fr.ok {
					continue
				}
				local := [3]float64{dot(fr.axes[0], d), dot(fr.axes[1], d), dot(fr.axes[2], d)}
				for k := range 3 {
					sum[k] += fd.weight * (local[0]*fd.axes[0][k] + local[1]*fd.axes[1][k] + local[2]*fd.axes[2][k])
				}
				total += fd.weight
			}
			if total == 0 {
				return sd[i]
			}
			p := sd[i]
			for k := range 3 {
				p[k] += scale * sum[k] / total
			}
			return p
		}
	}), nil
}

type correctiveSmooth struct {
	factor   float64
	repeat   int
	length   bool
	weights  []float64
	edges    [][2]int32
	boundary []bool
	m        *blend.Mesh
}

// smooth returns ps after the modifier's smoothing repeats.
func (cs *correctiveSmooth) smooth(ps [][3]float32) [][3]float64 {
	cur := make([][3]float64, len(ps))
	for i, p := range ps {
		cur[i] = f64(p)
	}
	sum := make([][3]float64, len(ps))
	total := make([]float64, len(ps))
	count := make([]int, len(ps))
	for range cs.repeat {
		clear(sum)
		clear(total)
		clear(count)
		for _, e := range cs.edges {
			a, b := e[0], e[1]
			w := 1.0
			if cs.length {
				w = dist(cur[a], cur[b])
			}
			for k := range 3 {
				sum[a][k] += w * cur[b][k]
				sum[b][k] += w * cur[a][k]
			}
			total[a] += w
			total[b] += w
			count[a]++
			count[b]++
		}
		for i := range cur {
			if total[i] == 0 || (cs.boundary != nil && cs.boundary[i]) {
				continue
			}
			f := cs.factor * weightAt(cs.weights, i)
			if cs.length {
				f *= 2 / float64(count[i])
			}
			for k := range 3 {
				cur[i][k] += f * (sum[i][k]/total[i] - cur[i][k])
			}
		}
	}
	return cur
}

// cornerFrame is a face corner's frame, its tangent, bitangent and normal, and its weight, π less its angle; ok is false for a corner whose edges have no angle.
type cornerFrame struct {
	axes   [3][3]float64
	weight float64
	ok     bool
}

// frames returns each vertex's corner frames at the positions ps, in the order of the mesh's faces.
func (cs *correctiveSmooth) frames(ps [][3]float64) [][]cornerFrame {
	m := cs.m
	out := make([][]cornerFrame, len(ps))
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		n := len(corners)
		for i, c := range corners {
			next, prev := corners[(i+1)%n], corners[(i+n-1)%n]
			e1, e2 := unit(sub(ps[next], ps[c])), unit(sub(ps[prev], ps[c]))
			normal, tangent := unit(cross(e1, e2)), unit(add(e1, e2))
			fr := cornerFrame{ok: normal != [3]float64{} && tangent != [3]float64{}}
			if fr.ok {
				fr.axes = [3][3]float64{tangent, cross(normal, tangent), normal}
				fr.weight = math.Pi - math.Acos(max(-1, min(1, dot(e1, e2))))
			}
			out[c] = append(out[c], fr)
		}
	}
	return out
}

// boundaryVertices marks the vertices of edges on one face, nil when pin is false.
func boundaryVertices(m *blend.Mesh, pin bool) []bool {
	if !pin {
		return nil
	}
	faces := map[[2]int32]int{}
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for i, a := range corners {
			b := corners[(i+1)%len(corners)]
			faces[[2]int32{min(a, b), max(a, b)}]++
		}
	}
	out := make([]bool, len(m.Positions))
	for e, n := range faces {
		if n == 1 {
			out[e[0]], out[e[1]] = true, true
		}
	}
	return out
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// unit returns d scaled to length 1, or zero for a zero d.
func unit(d [3]float64) [3]float64 {
	l := sqrt3(d)
	if l == 0 {
		return [3]float64{}
	}
	return [3]float64{d[0] / l, d[1] / l, d[2] / l}
}
