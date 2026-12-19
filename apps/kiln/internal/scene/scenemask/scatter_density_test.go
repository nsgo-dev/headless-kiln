package scenemask

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestScatterPointsFromSceneWeightDensity(t *testing.T) {
	// A 10x10 quad skinned to two joints: "moss" weighs the x = 5 edge fully and the x = -5 edge not at all.
	positions := []math3d.Vec3{{X: -5, Z: -5}, {X: -5, Z: 5}, {X: 5, Z: 5}, {X: 5, Z: -5}}
	joints := [][4]uint16{{0, 1}, {0, 1}, {0, 1}, {0, 1}}
	weights := []math3d.Vec4{{X: 1}, {X: 1}, {Y: 1}, {Y: 1}}
	sc := &sceneclothedit1.Scene{Built: makeTestSkinnedScene([]string{"root", "moss"}, positions, []uint32{0, 1, 2, 0, 2, 3}, joints, weights)}
	pts, _, err := sceneclothedit3.ScatterPointsFromScene(sc, scenescatter.ScatterOptions{Count: 50, Seed: 9, DensityAttr: &scenescatter.ScatterDensityAttr{Kind: scenescatter.ScatterDensityWeight, Joint: "moss", Threshold: 0.75}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 50 {
		t.Fatalf("placed %d of 50", len(pts))
	}
	for _, p := range pts {
		if p.Pos[0] < 2.5-1e-6 {
			t.Fatalf("point at %v has moss weight below 0.75", p.Pos)
		}
	}
	if _, _, err := sceneclothedit3.ScatterPointsFromScene(sc, scenescatter.ScatterOptions{Count: 5, DensityAttr: &scenescatter.ScatterDensityAttr{Kind: scenescatter.ScatterDensityWeight, Joint: "nope"}}); err == nil {
		t.Fatal("an unknown joint must be an error")
	}
}
