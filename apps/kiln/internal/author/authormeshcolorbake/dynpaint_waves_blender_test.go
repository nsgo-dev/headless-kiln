package authormeshcolorbake

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// wavesBlenderGolden is testdata/waves_blender.json, written by testdata/gen/waves.py from Blender's Dynamic Paint waves surface.
type wavesBlenderGolden struct {
	Frames int `json:"frames"`
	Cases  []struct {
		Name     string `json:"name"`
		Settings struct {
			N          *int     `json:"n"`
			Size       *float64 `json:"size"`
			SY         *float64 `json:"sy"`
			Speed      *float64 `json:"wave_speed"`
			Damping    *float64 `json:"wave_damping"`
			Spring     *float64 `json:"wave_spring"`
			Smoothness *float64 `json:"wave_smoothness"`
			Timescale  *float64 `json:"wave_timescale"`
			Factor     *float64 `json:"factor"`
			Clamp      *float64 `json:"clamp"`
			WaveType   string   `json:"wave_type"`
		} `json:"settings"`
		Depth  float64 `json:"depth"`
		Frames []struct {
			Row []float64 `json:"row"`
			Col []float64 `json:"col"`
		} `json:"frames"`
	} `json:"cases"`
}

// TestDynPaintWavesMatchBlender drives the waves simulation on the same vertex grids as the golden, with the brush's depth applied to the centre vertex on frame 1, and compares the centre row and column heights of every frame with Blender's.
func TestDynPaintWavesMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/waves_blender.json")
	if err != nil {
		t.Fatal(err)
	}
	var g wavesBlenderGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cases) == 0 {
		t.Fatal("golden has no cases")
	}
	or := func(p *float64, d float64) float64 {
		if p != nil {
			return *p
		}
		return d
	}
	for _, c := range g.Cases {
		s := c.Settings
		segs := 32
		if s.N != nil {
			segs = *s.N
		}
		size, sy := or(s.Size, 2), or(s.SY, 1)
		side := segs + 1
		var samples []dpntSample
		var texIndex []int
		for j := range side {
			for i := range side {
				x := -size/2 + size*float64(i)/float64(segs)
				y := (-size/2 + size*float64(j)/float64(segs)) * sy
				samples = append(samples, dpntSample{pos: [3]float64{x, 0, y}, normal: [3]float64{0, 1, 0}})
				texIndex = append(texIndex, j*side+i)
			}
		}
		w := dpntNewGridWaveSim(samples, texIndex, side, false)
		opts := DynPaintOptions{
			WaveSpeed:      or(s.Speed, DefaultDynPaintWaveSpeed),
			WaveDamping:    or(s.Damping, DefaultDynPaintWaveDamping),
			WaveSpring:     or(s.Spring, DefaultDynPaintWaveSpring),
			WaveSmoothness: or(s.Smoothness, DefaultDynPaintWaveSmoothness),
			WaveTimescale:  or(s.Timescale, DefaultDynPaintWaveTimescale),
			WaveFactor:     or(s.Factor, DefaultDynPaintWaveFactor),
			WaveClamp:      or(s.Clamp, 0),
			WaveType:       DynPaintWaveChange,
		}
		if s.WaveType == "FORCE" {
			opts.WaveType = DynPaintWaveForce
		}
		mid := segs / 2
		var worst, peak float64
		worstAt := ""
		for f, fr := range c.Frames {
			if f == 0 {
				w.mix(mid*side+mid, c.Depth, &opts)
			}
			w.advance(opts.WaveTimescale*dpntWaveFrame, &opts)
			w.Reset()
			for k, want := range fr.Row {
				got := w.h[mid*side+mid+k]
				peak = max(peak, math.Abs(want))
				if d := math.Abs(got - want); d > worst {
					worst, worstAt = d, "row"
				}
			}
			for k, want := range fr.Col {
				got := w.h[(mid+k)*side+mid]
				if d := math.Abs(got - want); d > worst {
					worst, worstAt = d, "col"
				}
			}
		}
		// Blender stores heights as float32 and the golden rounds them to 1e-8.
		tol := max(2e-6*peak, 2e-8)
		t.Logf("%s: max error %.3g of peak %.3g (%s)", c.Name, worst, peak, worstAt)
		if worst > tol {
			t.Errorf("%s: max height error %.3g against Blender, over %.3g (peak %.3g)", c.Name, worst, tol, peak)
		}
	}
}
