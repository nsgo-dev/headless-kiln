package blendmod

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestShrinkwrapTargetNormalMatchesBlender runs the Target Normal Project fixture (testdata/gen/make_shrinkwrap_target_normal.py), every wrap mode onto smooth and flat-shaded closed targets and an open one, and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal; the objects with vertices kiln cannot place as Blender does must fail with an error naming why.
func TestShrinkwrapTargetNormalMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/shrinkwrap_target_normal_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/shrinkwrap_target_normal_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Deformed map[string][][3]float64 `json:"deformed"`
		Reported map[string]string       `json:"reported"`
	}
	if err := json.NewDecoder(zr).Decode(&golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		want, deformed := golden.Deformed[o.Name]
		msg, reported := golden.Reported[o.Name]
		if !deformed && !reported {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if reported {
				if err == nil || !strings.Contains(err.Error(), msg) {
					t.Fatalf("got error %v, want one naming %q", err, msg)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, want)
		})
	}
	if want := len(golden.Deformed) + len(golden.Reported); seen != want {
		t.Errorf("found %d of the golden's %d objects", seen, want)
	}
}

// TestCubicRoots holds the cubic solver to polynomials with known roots, of every degree and with roots of very different sizes.
func TestCubicRoots(t *testing.T) {
	for _, tc := range []struct {
		k    [4]float64
		want []float64
	}{
		{[4]float64{-6, 11, -6, 1}, []float64{1, 2, 3}},
		{[4]float64{6, -5, 1, 0}, []float64{2, 3}},
		{[4]float64{-3, 2, 0, 0}, []float64{1.5}},
		{[4]float64{1, 0, 1, 0}, nil},
		{[4]float64{-1, 0, 0, 1}, []float64{1}},
		{[4]float64{0, 0, 0, 1}, []float64{0}},
		// (x - 1e-3)(x - 1)(x - 1e3): Newton polishing keeps the small root's relative precision.
		{[4]float64{-1, 1e3 + 1 + 1e-3, -(1e3 + 1 + 1e-3), 1}, []float64{1e-3, 1, 1e3}},
	} {
		got := cubicRoots(tc.k)
		if len(got) != len(tc.want) {
			t.Errorf("%v: got roots %v, want %v", tc.k, got, tc.want)
			continue
		}
		for _, w := range tc.want {
			best := math.Inf(1)
			for _, g := range got {
				best = min(best, math.Abs(g-w))
			}
			if best > 1e-9*max(1, math.Abs(w)) {
				t.Errorf("%v: got roots %v, want %v", tc.k, got, tc.want)
			}
		}
	}
}
