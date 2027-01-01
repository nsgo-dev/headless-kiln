// Package landtest holds tests to what stands on a landscape touching its ground.
package landtest

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The tests that use this package look at where things stand and at the files they make, not at how finely their pictures are painted.
func init() { landscape.Coarse = 4 }

// Standing checks one tree or rock of a scene against the ground under it: its foot, the lowest of its first part, which a tree has its bark in, is covered all round, a good part of it shows, and it does not lean further than most degrees. Rotation is Rz*Ry*Rx in radians, as an object of a scene has it.
func Standing(t *testing.T, id string, model *scenemodel.Built, position, rotation [3]float64, scale, most float64, ground func(x, z float64) float64) {
	t.Helper()
	sx, cx := math.Sincos(rotation[0])
	sy, cy := math.Sincos(rotation[1])
	sz, cz := math.Sincos(rotation[2])
	turn := func(x, y, z float64) (float64, float64, float64) {
		y, z = y*cx-z*sx, y*sx+z*cx
		x, z = x*cy+z*sy, -x*sy+z*cy
		x, y = x*cz-y*sz, x*sz+y*cz
		return x, y, z
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, v := range model.Drawables[0].Parts[0].Mesh.Positions {
		low, high = min(low, float64(v.Y)), max(high, float64(v.Y))
	}
	gap, above, count := math.Inf(-1), 0, 0
	for _, d := range model.Drawables {
		for i, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				x, y, z := turn(float64(v.X)*scale, float64(v.Y)*scale, float64(v.Z)*scale)
				rise := y + position[1] - ground(x+position[0], z+position[2])
				if i == 0 && float64(v.Y) < low+0.004*(high-low) {
					gap = max(gap, rise)
				}
				if count++; rise > 0 {
					above++
				}
			}
		}
	}
	if gap > 0.02 {
		t.Errorf("%s stands %.3f m clear of the ground", id, gap)
	}
	if share := float64(above) / float64(count); share < 0.25 {
		t.Errorf("only %.0f%% of %s shows above the ground", share*100, id)
	}
	if _, up, _ := turn(0, 1, 0); up < math.Cos(most*math.Pi/180) {
		t.Errorf("%s leans %.0f degrees", id, math.Acos(up)*180/math.Pi)
	}
}
