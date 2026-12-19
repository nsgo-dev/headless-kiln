package sceneoffice

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// heatCylinder is a capped cylinder of radius r along +Y from 0 to length, rings+1 rings of segs vertices each, wound outward, and the bottom and top cap centres last.
func heatCylinder(r, length float64, segs, rings int) ([][3]float64, [][3]int) {
	var pos [][3]float64
	var tris [][3]int
	for k := 0; k <= rings; k++ {
		y := length * float64(k) / float64(rings)
		for s := range segs {
			a := 2 * math.Pi * float64(s) / float64(segs)
			pos = append(pos, [3]float64{r * math.Cos(a), y, r * math.Sin(a)})
		}
	}
	at := func(k, s int) int { return k*segs + s%segs }
	for k := range rings {
		for s := range segs {
			a, b, c, d := at(k, s), at(k, s+1), at(k+1, s+1), at(k+1, s)
			tris = append(tris, [3]int{a, c, b}, [3]int{a, d, c})
		}
	}
	bottom, top := len(pos), len(pos)+1
	pos = append(pos, [3]float64{}, [3]float64{0, length, 0})
	for s := range segs {
		tris = append(tris, [3]int{bottom, at(0, s), at(0, s+1)}, [3]int{top, at(rings, s+1), at(rings, s)})
	}
	return pos, tris
}

// twoBones is a chain jointed at y = 1: bone 0 from 0 to 1, bone 1 from 1 to 2.
var twoBones = struct{ heads, tails [][3]float64 }{
	heads: [][3]float64{{0, 0, 0}, {0, 1, 0}},
	tails: [][3]float64{{0, 1, 0}, {0, 2, 0}},
}

// nearestBoneWeights binds each vertex wholly to the bone segment nearest it.
func nearestBoneWeights(pos [][3]float64, heads, tails [][3]float64) [][]float64 {
	out := make([][]float64, len(pos))
	for g, p := range pos {
		best, bestD := 0, math.Inf(1)
		for j := range heads {
			if d := scenesculpt.PointSegmentDist(p, heads[j], tails[j]); d < bestD {
				best, bestD = j, d
			}
		}
		out[g] = make([]float64, len(heads))
		out[g][best] = 1
	}
	return out
}

// maxEdgeStep is the largest change in bone j's weight across an edge of tris.
func maxEdgeStep(w [][]float64, tris [][3]int, j int) float64 {
	worst := 0.0
	for _, t := range tris {
		for k := range 3 {
			worst = math.Max(worst, math.Abs(w[t[k]][j]-w[t[(k+1)%3]][j]))
		}
	}
	return worst
}

// checkRows fails unless every row of w is finite, non-negative and sums to 1.
func checkRows(t *testing.T, w [][]float64, n int) {
	t.Helper()
	if len(w) != n {
		t.Fatalf("%d weight rows, want %d", len(w), n)
	}
	for g, row := range w {
		s := 0.0
		for _, x := range row {
			if !(x >= 0) || math.IsInf(x, 0) {
				t.Fatalf("vertex %d weights %v", g, row)
			}
			s += x
		}
		if math.Abs(s-1) > 1e-9 {
			t.Fatalf("vertex %d weights %v sum to %v", g, row, s)
		}
	}
}

// TestBoneHeatCylinder weights a 2 m cylinder to a two-bone chain jointed halfway: bone 0's weight falls monotonically and without a jump up every column of the side, each bone owns the middle of its length, and every vertex sees a bone.
func TestBoneHeatCylinder(t *testing.T) {
	const segs, rings = 16, 40
	pos, tris := heatCylinder(0.15, 2, segs, rings)
	res := BoneHeatWeights(pos, tris, twoBones.heads, twoBones.tails)
	checkRows(t, res.Weights, len(pos))
	if res.NoVisibleBone != 0 {
		t.Errorf("%d vertices without a visible bone, want 0", res.NoVisibleBone)
	}
	for s := range segs {
		prev := 1.0
		for k := 0; k <= rings; k++ {
			w := res.Weights[k*segs+s][0]
			if w > prev+1e-9 {
				t.Fatalf("column %d: bone 0's weight rises from %v to %v at ring %d", s, prev, w, k)
			}
			if prev-w > 0.2 {
				t.Fatalf("column %d: bone 0's weight jumps from %v to %v at ring %d", s, prev, w, k)
			}
			prev = w
		}
	}
	// Rings 10 and 30 lie at y = 0.5 and 1.5, halfway along each bone.
	if w := res.Weights[10*segs][0]; w < 0.95 {
		t.Errorf("halfway up bone 0 its weight is %v, want >= 0.95", w)
	}
	if w := res.Weights[30*segs][1]; w < 0.95 {
		t.Errorf("halfway up bone 1 its weight is %v, want >= 0.95", w)
	}
}

// TestBoneHeatSmootherThanNearest measures the largest step of a bone's weight across an edge: binding to the nearest bone steps all the way at the joint, heat spreads the change over the rings around it.
func TestBoneHeatSmootherThanNearest(t *testing.T) {
	pos, tris := heatCylinder(0.15, 2, 16, 40)
	heat := BoneHeatWeights(pos, tris, twoBones.heads, twoBones.tails).Weights
	h, n := maxEdgeStep(heat, tris, 0), maxEdgeStep(nearestBoneWeights(pos, twoBones.heads, twoBones.tails), tris, 0)
	t.Logf("largest edge step: heat %.3f, nearest bone %.3f", h, n)
	if n < 0.99 {
		t.Errorf("nearest-bone largest edge step %v, want 1", n)
	}
	if h > n/4 {
		t.Errorf("heat largest edge step %v, want under a quarter of nearest-bone's %v", h, n)
	}
}

// TestBoneHeatDisconnected weights a cylinder and a separate box beside it: the box, a connected part of its own, still gets weights, mostly the nearer bone 1's, though the cylinder hides the bones from all eight of its vertices, which fall back to the nearest bones and are counted.
func TestBoneHeatDisconnected(t *testing.T) {
	pos, tris := heatCylinder(0.15, 2, 16, 20)
	base := len(pos)
	for i := range 8 {
		pos = append(pos, [3]float64{0.6 + 0.2*float64(i&1), 1.4 + 0.2*float64(i>>1&1), -0.1 + 0.2*float64(i>>2&1)})
	}
	for _, f := range [6][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		tris = append(tris, [3]int{base + f[0], base + f[1], base + f[2]}, [3]int{base + f[0], base + f[2], base + f[3]})
	}
	res := BoneHeatWeights(pos, tris, twoBones.heads, twoBones.tails)
	checkRows(t, res.Weights, len(pos))
	if res.NoVisibleBone != 8 {
		t.Errorf("%d vertices without a visible bone, want the box's 8", res.NoVisibleBone)
	}
	for g := base; g < len(pos); g++ {
		if w := res.Weights[g][1]; w < 0.5 {
			t.Errorf("box vertex %d gives the nearer bone 1 only %v", g, w)
		}
	}
}

// TestBoneHeatDeterministicAndFast weights a 5k-vertex cylinder to a three-bone chain twice: the weights match exactly, and each run takes seconds at most.
func TestBoneHeatDeterministicAndFast(t *testing.T) {
	pos, tris := heatCylinder(0.15, 3, 64, 80)
	if len(pos) < 5000 {
		t.Fatalf("%d vertices, want 5000 or more", len(pos))
	}
	heads := [][3]float64{{0, 0, 0}, {0, 1, 0}, {0, 2, 0}}
	tails := [][3]float64{{0, 1, 0}, {0, 2, 0}, {0, 2.5, 0}}
	var runs [2][][]float64
	for i := range runs {
		start := time.Now()
		runs[i] = BoneHeatWeights(pos, tris, heads, tails).Weights
		if el := time.Since(start); el > 10*time.Second {
			t.Errorf("run %d took %v, want a few seconds", i, el)
		}
	}
	checkRows(t, runs[0], len(pos))
	for g := range runs[0] {
		if !slices.Equal(runs[0][g], runs[1][g]) {
			t.Fatalf("vertex %d: %v, then %v", g, runs[0][g], runs[1][g])
		}
	}
}
