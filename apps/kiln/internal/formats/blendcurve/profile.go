package blendcurve

import (
	"math"
	"slices"
)

// ProfilePoint is one control point of a custom bevel profile (Curve.bevel_profile): its position and its handles' as Blender stores them, the left handle towards the previous point. A vector handle marks a straight side.
type ProfilePoint struct {
	Pos, Left, Right        [2]float64
	LeftVector, RightVector bool
}

// profileTableRes is the points per edge of the polyline an even-lengths profile is resampled along.
const profileTableRes = 16

// SampleProfile returns segments+1 points along a custom bevel profile, which runs from (1, 0) to (0, 1), as Blender samples it for a bevel of that many segments a quarter. Each edge between control points is a cubic Bézier sampled at even steps of its parameter. Every edge gets a segment and the rest go round the edges by how far their handles turn, most first, ties to the later edge; without straight, edges with vector handles at both ends keep one segment unless every edge is straight. With fewer segments than edges only the edges that turn most get one, and the points are their starts. With even, the points are instead spaced evenly along the profile drawn with 16 points an edge.
//
// Blender's source was not read: the rules were derived by sampling profiles of up to five edges of auto, vector, free and aligned handles at 1 to 16 segments in Blender 5.2 and matching its bevel rings to 1e-7. Handle turns are measured in single precision as the angle between the unit handle directions, 2·asin(|a−b|/2), so near-straight edges tie as Blender's do.
func SampleProfile(pts []ProfilePoint, segments int, straight, even bool) [][2]float64 {
	if len(pts) < 2 || segments < 1 {
		return nil
	}
	if even {
		table := sampleEdges(pts, slices.Repeat([]int{profileTableRes}, len(pts)-1))
		return resampleEven(table, segments)
	}
	return sampleEdges(pts, profileCounts(pts, segments, straight))
}

// profileCounts returns the segments each edge of the profile gets.
func profileCounts(pts []ProfilePoint, segments int, straight bool) []int {
	edges := len(pts) - 1
	turn := make([]float32, edges)
	isStraight := make([]bool, edges)
	for e := range edges {
		a, b := pts[e], pts[e+1]
		turn[e] = handleTurn(sub2(a.Right, a.Pos), sub2(b.Pos, b.Left))
		isStraight[e] = a.RightVector && b.LeftVector
	}
	order := make([]int, edges)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		switch {
		case turn[i] > turn[j]:
			return -1
		case turn[i] < turn[j]:
			return 1
		}
		return j - i
	})
	n := make([]int, edges)
	if segments < edges {
		for _, e := range order[:segments] {
			n[e] = 1
		}
		return n
	}
	var free []int
	for _, e := range order {
		if straight || !isStraight[e] {
			free = append(free, e)
		}
	}
	if len(free) == 0 {
		free = order
	}
	for e := range n {
		n[e] = 1
	}
	for k := range segments - edges {
		n[free[k%len(free)]]++
	}
	return n
}

// handleTurn is the angle between two handle directions, in single precision; each product is rounded on its own, so no fused multiply-add changes a tie between architectures.
func handleTurn(a, b [2]float64) float32 {
	unit := func(v [2]float64) [2]float32 {
		x, y := float32(v[0]), float32(v[1])
		l := float32(math.Sqrt(float64(float32(x*x) + float32(y*y))))
		if l == 0 {
			return [2]float32{}
		}
		return [2]float32{x / l, y / l}
	}
	u, v := unit(a), unit(b)
	half := func(x, y float32) float32 {
		return float32(math.Asin(float64(float32(math.Sqrt(float64(float32(x*x)+float32(y*y)))) / 2)))
	}
	if float32(u[0]*v[0])+float32(u[1]*v[1]) >= 0 {
		return 2 * half(u[0]-v[0], u[1]-v[1])
	}
	return float32(math.Pi) - 2*half(u[0]+v[0], u[1]+v[1])
}

// sampleEdges samples each edge at n[e] even steps of its parameter from its start, then the last point; the first point is always the profile's start.
func sampleEdges(pts []ProfilePoint, n []int) [][2]float64 {
	var out [][2]float64
	for e, k := range n {
		a, b := pts[e], pts[e+1]
		for s := range k {
			out = append(out, bezier2(a.Pos, a.Right, b.Left, b.Pos, float64(s)/float64(k)))
		}
	}
	out = append(out, pts[len(pts)-1].Pos)
	out[0] = pts[0].Pos
	return out
}

// resampleEven returns segments+1 points spaced evenly along the polyline.
func resampleEven(table [][2]float64, segments int) [][2]float64 {
	at := make([]float64, len(table))
	for i := 1; i < len(table); i++ {
		d := sub2(table[i], table[i-1])
		at[i] = at[i-1] + math.Hypot(d[0], d[1])
	}
	total := at[len(at)-1]
	out := make([][2]float64, 0, segments+1)
	k := 0
	for i := range segments + 1 {
		s := total * float64(i) / float64(segments)
		for k < len(table)-2 && at[k+1] < s {
			k++
		}
		t := 0.0
		if span := at[k+1] - at[k]; span > 0 {
			t = (s - at[k]) / span
		}
		a, b := table[k], table[k+1]
		out = append(out, [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t})
	}
	return out
}

func sub2(a, b [2]float64) [2]float64 { return [2]float64{a[0] - b[0], a[1] - b[1]} }

func bezier2(p0, p1, p2, p3 [2]float64, t float64) [2]float64 {
	u := 1 - t
	var out [2]float64
	for i := range 2 {
		out[i] = u*u*u*p0[i] + 3*u*u*t*p1[i] + 3*u*t*t*p2[i] + t*t*t*p3[i]
	}
	return out
}
