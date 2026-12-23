package legacytex

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestNoiseTextureDistributionMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/noisetex.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Depth int            `json:"depth"`
			Draws int            `json:"draws"`
			Hist  map[string]int `json:"hist"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, tc := range doc.Cases {
		tex := Default(Noise)
		tex.NoiseDepth = tc.Depth
		scale := math.Pow(3, float64(tc.Depth+1))
		got := map[string]int{}
		for i := 0; i < tc.Draws; i++ {
			r := tex.Evaluate([3]float32{0.1 * float32(i), 0.2, 0.3})
			got[strconv.Itoa(int(math.Round(float64(r.Intensity)*scale)))]++
		}
		for k, want := range tc.Hist {
			// Both histograms are binomial samples of the same bin probability; allow five standard deviations of their difference.
			p := float64(want) / float64(tc.Draws)
			sd := math.Sqrt(2 * float64(tc.Draws) * p * (1 - p))
			if d := math.Abs(float64(got[k] - want)); d > 5*sd+1 {
				t.Errorf("depth %d value %s/%g: %d draws, Blender %d", tc.Depth, k, scale, got[k], want)
			}
		}
		for k := range got {
			if _, ok := tc.Hist[k]; !ok {
				t.Errorf("depth %d: value %s/%g never drawn by Blender", tc.Depth, k, scale)
			}
		}
	}
}
