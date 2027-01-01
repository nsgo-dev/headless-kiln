package sceneproject

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestFlattenImage holds FlattenImage, which works in tiles and finds the likeness of each pair of texels once, to the plain filter bit for bit, over an image several tiles wide and high with holes and charts.
func TestFlattenImage(t *testing.T) {
	const w, h = flattenTileW*2 + 37, flattenTileH*2 + 11
	rnd := rand.New(rand.NewPCG(5, 6))
	lin, mask, group := make([]float32, 3*w*h), make([]bool, w*h), make([]int32, w*h)
	for i := range mask {
		x, y := i%w, i/w
		mask[i], group[i] = rnd.IntN(12) > 0, int32(x/90+y/50)
		for c := range 3 {
			lin[3*i+c] = float32(.3 + .2*math.Sin(float64(x*(c+1)+y)/40) + .04*rnd.Float64())
		}
	}
	for _, charts := range [][]int32{nil, group} {
		got, want := slices.Clone(lin), slices.Clone(lin)
		FlattenImage(got, mask, charts, w, h, .8)
		plainFlatten(want, mask, charts, w, h, .8)
		for i := range got {
			if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
				t.Fatalf("charts %v: texel %d,%d: %v, want %v", charts != nil, i/3%w, i/3/w, got[i], want[i])
			}
		}
		if slices.Equal(got, lin) {
			t.Error("nothing was flattened")
		}
	}
}

// plainFlatten is FlattenImage a texel at a time.
func plainFlatten(lin []float32, mask []bool, group []int32, w, h int, strength float64) {
	r := max(2, int(math.Round(float64(max(w, h))/300)))
	sig := float64(r) / 2
	lab := make([][3]float64, w*h)
	for i := range lab {
		if mask[i] {
			lab[i] = scenecore3.LinearToOklab([3]float64{float64(lin[3*i]), float64(lin[3*i+1]), float64(lin[3*i+2])})
		}
	}
	inv := 1 / (2 * flattenRange * flattenRange)
	for range flattenPasses {
		next := make([][3]float64, w*h)
		for o := range lab {
			if !mask[o] {
				continue
			}
			var s [3]float64
			ws := 0.0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					x, y := o%w+dx, o/w+dy
					if x < 0 || y < 0 || x >= w || y >= h || !mask[y*w+x] || group != nil && group[y*w+x] != group[o] {
						continue
					}
					n := lab[y*w+x]
					d := scenecore3.Sub3(n, lab[o])
					wt := math.Exp(-float64(dx*dx+dy*dy)/(2*sig*sig)) * math.Exp(-scenecore3.Dot3(d, d)*inv)
					s = scenecore1.Add3(s, scenesculpt.Scale3(n, wt))
					ws += wt
				}
			}
			next[o] = scenesculpt.Scale3(s, 1/ws)
		}
		lab = next
	}
	for i := range lab {
		if mask[i] {
			o := [3]float64{float64(lin[3*i]), float64(lin[3*i+1]), float64(lin[3*i+2])}
			c := scenecore1.Add3(o, scenesculpt.Scale3(scenecore3.Sub3(scenecore3.OklabToLinear(lab[i]), o), strength))
			lin[3*i], lin[3*i+1], lin[3*i+2] = float32(max(c[0], 0)), float32(max(c[1], 0)), float32(max(c[2], 0))
		}
	}
}
