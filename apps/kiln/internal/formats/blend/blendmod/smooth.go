package blendmod

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Smooth flags.
const (
	smoothInvert = 1
	smoothX      = 2
	smoothY      = 4
	smoothZ      = 8
)

// Smooth is the Smooth modifier: each repeat moves every vertex, all at once, by factor (times its vertex group weight) towards the mean of the midpoints of its edges, along the enabled axes. A vertex on no edge has no midpoints and moves towards the origin, as Blender's does.
func Smooth(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	axes := [3]bool{flag&smoothX != 0, flag&smoothY != 0, flag&smoothZ != 0}
	factor, repeat := v.Float("fac"), int(v.Int("repeat"))
	weights := groupWeights(o, m, v.String("defgrp_name"), flag&smoothInvert != 0)
	edges := meshEdges(m)
	smooth := func(ps [][3]float32) [][3]float32 {
		cur := make([][3]float64, len(ps))
		for i, p := range ps {
			cur[i] = f64(p)
		}
		sum := make([][3]float64, len(ps))
		count := make([]int, len(ps))
		for range repeat {
			clear(sum)
			clear(count)
			for _, e := range edges {
				a, b := e[0], e[1]
				mid := lerp3(cur[a], cur[b], 0.5)
				for _, x := range [2]int32{a, b} {
					count[x]++
					for i := range 3 {
						sum[x][i] += mid[i]
					}
				}
			}
			for x := range cur {
				f := factor * weightAt(weights, x)
				var mean [3]float64
				if count[x] > 0 {
					for i := range 3 {
						mean[i] = sum[x][i] / float64(count[x])
					}
				}
				for i := range 3 {
					if axes[i] {
						cur[x][i] += f * (mean[i] - cur[x][i])
					}
				}
			}
		}
		out := make([][3]float32, len(ps))
		for i, p := range cur {
			out[i] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
		}
		return out
	}
	out := *m
	out.Positions = smooth(m.Positions)
	if len(m.ShapeKeys) > 0 {
		out.ShapeKeys = append([]blend.ShapeKey(nil), m.ShapeKeys...)
		for i := range out.ShapeKeys {
			out.ShapeKeys[i].Positions = smooth(m.ShapeKeys[i].Positions)
		}
	}
	return &out, nil
}

// meshEdges returns m's edges, or, when the file stores none, the edges of its faces, each once.
func meshEdges(m *blend.Mesh) [][2]int32 {
	if m.Edges != nil {
		return m.Edges
	}
	seen := map[[2]int32]bool{}
	var out [][2]int32
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		cs := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for i, a := range cs {
			b := cs[(i+1)%len(cs)]
			k := [2]int32{min(a, b), max(a, b)}
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}
