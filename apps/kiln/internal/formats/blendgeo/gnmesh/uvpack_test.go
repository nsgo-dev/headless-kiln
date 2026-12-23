package gnmesh

import (
	"math"
	"math/rand/v2"
	"testing"
)

// packed packs islands of one face each, a rectangle of each width and height in boxes, or a right triangle where the third number is 1, placed apart, with PackUVIslands, and returns each island's bounding box after packing, as its bottom-left corner and size.
func packed(boxes [][3]float64, opts PackOptions) [][4]float64 {
	islands := make([][][][2]float64, len(boxes))
	for i, b := range boxes {
		x := float64(i) * 10
		face := [][2]float64{{x, 1}, {x + b[0], 1}, {x + b[0], 1 + b[1]}, {x, 1 + b[1]}}
		if b[2] == 1 {
			face = face[:3]
		}
		islands[i] = [][][2]float64{face}
	}
	out := make([][4]float64, len(boxes))
	for i, is := range PackUVIslands(islands, opts) {
		lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, p := range is[0] {
			for k := range 2 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
		out[i] = [4]float64{lo[0], lo[1], hi[0] - lo[0], hi[1] - lo[1]}
	}
	return out
}

// TestPackUVIslandsBlender checks layouts whose islands Blender 5.2's Pack UV Islands node puts in the same places, observed through its Python API: the margin and the scale, and a placement that has no ties.
func TestPackUVIslandsBlender(t *testing.T) {
	unit := PackOptions{Max: [2]float64{1, 1}}
	withMargin := func(o PackOptions, m float64) PackOptions { o.Margin = m; return o }
	cases := []struct {
		name  string
		boxes [][3]float64
		opts  PackOptions
		want  [][4]float64
	}{
		{"one with margin", [][3]float64{{2, 2, 0}}, withMargin(unit, 0.1), [][4]float64{{0.009804, 0.009804, 0.980392, 0.980392}}},
		{"three with margin", [][3]float64{{1, 1, 0}, {0.5, 0.5, 0}, {2, 1, 0}}, withMargin(unit, 0.05), [][4]float64{{0.007079, 0.507079, 0.485842, 0.485842}, {0.507079, 0.507079, 0.242921, 0.242921}, {0.007079, 0.007079, 0.971683, 0.485842}}},
		{"mixed", [][3]float64{{1, 3, 0}, {2, 1, 0}, {0.5, 0.7, 0}, {1.2, 1.1, 0}}, unit, [][4]float64{{0, 0, 1.0 / 3, 1}, {1.0 / 3, 0, 2.0 / 3, 1.0 / 3}, {1.0 / 3, 0.7, 0.5 / 3, 0.7 / 3}, {1.0 / 3, 1.0 / 3, 0.4, 1.1 / 3}}},
		{"offset box", [][3]float64{{1, 2, 0}}, PackOptions{Min: [2]float64{0.5, 0.5}, Max: [2]float64{1.5, 1}}, [][4]float64{{0.5, 0.5, 0.25, 0.5}}},
	}
	for _, tc := range cases {
		got := packed(tc.boxes, tc.opts)
		for i := range got {
			for k := range 4 {
				if math.Abs(got[i][k]-tc.want[i][k]) > 1e-5 {
					t.Errorf("%s: island %d is %v, want %v", tc.name, i, got[i], tc.want[i])
					break
				}
			}
		}
	}
}

// TestPackUVIslandsFits checks that islands PackUVIslands packs keep their margins from each other and the box's sides, and stay in the box, for random islands with and without rotation.
func TestPackUVIslandsFits(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	for trial := range 200 {
		boxes := make([][3]float64, 1+r.IntN(12))
		for i := range boxes {
			w, h := 0.05+r.Float64()*2, 0.05+r.Float64()*2
			boxes[i] = [3]float64{w, h, float64(r.IntN(2))}
		}
		opts := PackOptions{Margin: r.Float64() * 0.3, Rotate: trial%2 == 1, Min: [2]float64{r.Float64(), r.Float64()}}
		opts.Max = [2]float64{opts.Min[0] + 0.2 + r.Float64()*2, opts.Min[1] + 0.2 + r.Float64()*2}
		var sqrtArea float64
		for _, b := range boxes {
			sqrtArea += math.Sqrt(b[0] * b[1] / (1 + b[2]))
		}
		got := packed(boxes, opts)
		// The margin is Margin/10 of the summed square roots of the areas before scaling, and turning keeps an island's longer side.
		scale := max(got[0][2], got[0][3]) / max(boxes[0][0], boxes[0][1])
		gap := opts.Margin / 10 * sqrtArea * scale
		const eps = 1e-9
		for i, a := range got {
			if a[0] < opts.Min[0]+gap-eps || a[1] < opts.Min[1]+gap-eps || a[0]+a[2] > opts.Max[0]-gap+eps || a[1]+a[3] > opts.Max[1]-gap+eps {
				t.Fatalf("trial %d: island %d at %v leaves the box %v-%v less its margin %v", trial, i, a, opts.Min, opts.Max, gap)
			}
			for j, b := range got[:i] {
				if a[0] < b[0]+b[2]+2*gap-eps && b[0] < a[0]+a[2]+2*gap-eps && a[1] < b[1]+b[3]+2*gap-eps && b[1] < a[1]+a[3]+2*gap-eps {
					t.Fatalf("trial %d: islands %d %v and %d %v are closer than twice the margin %v", trial, i, a, j, b, gap)
				}
			}
		}
	}
}
