package scenevertex

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// vwGolden holds weights Blender 5.2 computed with the Vertex Weight Edit, Mix and Proximity modifiers; testdata/gen/vertex_weight.py writes it.
type vwGolden struct {
	X         []float64            `json:"x"`
	Falloff   map[string][]float64 `json:"falloff"`
	Pairs     [][2]float64         `json:"pairs"`
	Mix       map[string][]float64 `json:"mix"`
	Dists     []float64            `json:"dists"`
	Ranges    [][2]float64         `json:"ranges"`
	Proximity [][]float64          `json:"proximity"`
}

func TestVWeightMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/vertex_weight.json")
	if err != nil {
		t.Fatal(err)
	}
	var g vwGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	// Blender stores weights as float32.
	const tol = 2e-7
	var worst float64
	check := func(name string, got, want float64) {
		t.Helper()
		d := math.Abs(got - want)
		worst = max(worst, d)
		if d > tol {
			t.Errorf("%s: got %v, Blender %v", name, got, want)
		}
	}
	identity := mediatexdelight.ToneCurve{}
	if len(g.Falloff) != 12 || len(g.Mix) != 9 || len(g.Proximity) != len(g.Ranges) {
		t.Fatalf("golden is incomplete: %d falloffs, %d mix modes, %d proximity rows", len(g.Falloff), len(g.Mix), len(g.Proximity))
	}
	for key, want := range g.Falloff {
		name, inv := strings.CutSuffix(key, "/invert")
		for i, x := range g.X {
			check(key, VwFalloff(VWeightFalloff(name), identity, inv, x, 0), want[i])
		}
	}
	modes := map[string]VWeightMixMode{"set": VWeightMixSet, "add": VWeightMixAdd, "sub": VWeightMixSubtract, "mul": VWeightMixMultiply, "div": VWeightMixDivide, "dif": VWeightMixDifference, "avg": VWeightMixAverage, "min": VWeightMixMin, "max": VWeightMixMax}
	for key, want := range g.Mix {
		for i, p := range g.Pairs {
			check("mix "+key, min(max(VwMix(modes[key], p[0], p[1]), 0), 1), want[i])
		}
	}
	for r, lohi := range g.Ranges {
		for i, d := range g.Dists {
			check("proximity", VwDistanceWeight(d, lohi[0], lohi[1]), g.Proximity[r][i])
		}
	}
	t.Logf("max error vs Blender %.3g", worst)
}
