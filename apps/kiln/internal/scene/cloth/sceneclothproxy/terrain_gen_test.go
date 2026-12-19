package sceneclothproxy

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestTerrainGLBKeepsSplatWeightsOutOfColor0 holds that an exported terrain .glb carries its splat weights in TerrainSplatAttribute and a terrain preview colour in COLOR_0, which glTF viewers and kiln render multiply into the base colour.
func TestTerrainGLBKeepsSplatWeightsOutOfColor0(t *testing.T) {
	res, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{Preset: sceneterraingen.TerrainPresetMountains, ResX: 16, ResZ: 16, SizeX: 32, SizeZ: 32, Height: 16, Seed: 3})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}
	glb, _, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	splat, comps, err := ReadVertexAttributeGLB(glb, sceneterraingen.TerrainSplatAttribute)
	if err != nil || len(splat) != 1 || comps != 4 {
		t.Fatalf("%s: %d primitives, %d components, err %v; want 1 primitive of VEC4", sceneterraingen.TerrainSplatAttribute, len(splat), comps, err)
	}
	colors, colorComps, err := ReadVertexAttributeGLB(glb, "COLOR_0")
	if err != nil || len(colors) != 1 || colorComps != 4 || len(colors[0]) != len(splat[0]) {
		t.Fatalf("COLOR_0: %d primitives, %d components, err %v; want 1 primitive of VEC4 matching %s", len(colors), colorComps, err, sceneterraingen.TerrainSplatAttribute)
	}
	for i := 0; i < len(splat[0]); i += 4 {
		w := math3d.Vec4{X: splat[0][i], Y: splat[0][i+1], Z: splat[0][i+2], W: splat[0][i+3]}
		if sum := w.X + w.Y + w.Z + w.W; math.Abs(float64(sum)-1) > 1e-4 {
			t.Fatalf("vertex %d splat weights %v sum to %f, want 1", i/4, w, sum)
		}
		want := sceneterraingen.TerrainPreviewColor(w)
		got := colors[0][i : i+4]
		if math.Abs(float64(got[0]-want.X)) > 1e-3 || math.Abs(float64(got[1]-want.Y)) > 1e-3 || math.Abs(float64(got[2]-want.Z)) > 1e-3 || got[3] != 1 {
			t.Fatalf("vertex %d COLOR_0 = %v, want preview %v of weights %v", i/4, got, want, w)
		}
	}
}
