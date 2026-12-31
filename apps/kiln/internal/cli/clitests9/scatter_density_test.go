package clitests9

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeDensityFloorGLB writes a 10x10 m floor whose COLOR_0 red ramps from 0 at x = -5 to 1 at x = 5, with u = (x+5)/10.
func writeDensityFloorGLB(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("floor")
	_ = root.AddChild(node)
	d := &scenemodel.Drawable{Node: node, Object: "floor", Parts: []scenemodel.Part{{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{X: -5, Z: -5}, {X: -5, Z: 5}, {X: 5, Z: 5}, {X: 5, Z: -5}},
			Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
			UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		},
		VertexColors: []math3d.Vec4{{W: 1}, {W: 1}, {X: 1, W: 1}, {X: 1, W: 1}},
		MeshID:       0,
		MaterialID:   0,
		Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
	}}}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"floor": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "floor.glb")
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runScatterDensity(t *testing.T, args ...string) clispatial.ScatterResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"scatter"}, append(args, "-points-only", "-json")...), bytes.NewReader(nil), &out, &errBuf); code != clicore.ExitOK {
		t.Fatalf("scatter %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc clispatial.ScatterResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestScatterCLIDensityAttr(t *testing.T) {
	dir := t.TempDir()
	floor := writeDensityFloorGLB(t, dir)

	// Red averages 0.5 over the floor, so 2 pts/m^2 places 100 instead of 200; the threshold then keeps the x >= 0 half.
	plain := runScatterDensity(t, floor, "-density", "2", "-seed", "5")
	ramp := runScatterDensity(t, floor, "-density", "2", "-seed", "5", "-density-attr", "color:r")
	if plain.Stats.PlacedCount != 200 || ramp.Stats.PlacedCount != 100 || ramp.Stats.WeightedArea != 50 {
		t.Fatalf("placed %d uniform and %d with red density (weighted area %v), want 200 and 100 (50)", plain.Stats.PlacedCount, ramp.Stats.PlacedCount, ramp.Stats.WeightedArea)
	}
	again := runScatterDensity(t, floor, "-density", "2", "-seed", "5", "-density-attr", "color:r")
	for i := range ramp.Points {
		if ramp.Points[i] != again.Points[i] {
			t.Fatalf("point %d differs across identical runs", i)
		}
	}
	cut := runScatterDensity(t, floor, "-count", "40", "-seed", "5", "-density-attr", "color:r", "-density-threshold", "0.5", "-normal-align", "1", "-scale-range", "0.5,2")
	if len(cut.Points) != 40 {
		t.Fatalf("placed %d of 40 above the threshold", len(cut.Points))
	}
	for _, p := range cut.Points {
		if p.Pos[0] < -1e-6 || p.Density < 0.5 || p.Scale < 0.5 || p.Scale > 2 {
			t.Fatalf("point %+v breaks the threshold or scale range", p)
		}
	}
	if none := runScatterDensity(t, floor, "-count", "10", "-density-attr", "color:g"); none.Stats.PlacedCount != 0 {
		t.Fatalf("zero green channel placed %d", none.Stats.PlacedCount)
	}

	// A formula of place gives the ramp red gives, and a condition of slope takes all of a flat floor or none of it.
	formula := runScatterDensity(t, floor, "-density", "2", "-seed", "5", "-density-attr", "formula:bx")
	if formula.Stats.PlacedCount != 100 || formula.Points[7] != ramp.Points[7] {
		t.Fatalf("formula:bx placed %d, %+v; want the points of color:r, %+v", formula.Stats.PlacedCount, formula.Points[7], ramp.Points[7])
	}
	flat, steep := runScatterDensity(t, floor, "-count", "30", "-density-attr", "formula:slope < 25"), runScatterDensity(t, floor, "-count", "30", "-density-attr", "formula:slope > 25")
	if flat.Stats.PlacedCount != 30 || steep.Stats.PlacedCount != 0 {
		t.Fatalf("placed %d of 30 where the floor is flat and %d where it is steep", flat.Stats.PlacedCount, steep.Stats.PlacedCount)
	}

	// A mask that is white only on its right half keeps points off the left half, away from the wrapped edge texel.
	img := image.NewGray(image.Rect(0, 0, 16, 4))
	for y := range 4 {
		for x := 8; x < 16; x++ {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	mask := filepath.Join(dir, "mask.png")
	f, err := os.Create(mask)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	tex := runScatterDensity(t, floor, "-count", "50", "-seed", "8", "-density-attr", "texture:r", "-density-texture", mask)
	if len(tex.Points) != 50 {
		t.Fatalf("texture density placed %d of 50", len(tex.Points))
	}
	for _, p := range tex.Points {
		if u := (p.Pos[0] + 5) / 10; u > 1.0/32 && u < 15.0/32 {
			t.Fatalf("point at u=%v landed on black texels", u)
		}
	}
}

func TestScatterCLIDensityAttrUsageErrors(t *testing.T) {
	dir := t.TempDir()
	floor := writeDensityFloorGLB(t, dir)
	for _, args := range [][]string{
		{"scatter", floor, "-points-only", "-density-attr", "color"},
		{"scatter", floor, "-points-only", "-density-attr", "color:q"},
		{"scatter", floor, "-points-only", "-density-attr", "formula:slop < 25"},
		{"scatter", floor, "-points-only", "-density-attr", "vgroup:a"},
		{"scatter", floor, "-points-only", "-density-threshold", "0.5"},
		{"scatter", floor, "-points-only", "-density-texture", "m.png"},
		{"scatter", floor, "-points-only", "-density-attr", "texture:r"},
		{"scatter", floor, "-points-only", "-density-attr", "color:r", "-density-texture", "m.png"},
		{"scatter", floor, "-points-only", "-density-attr", "color:r", "-density-threshold", "1.5"},
	} {
		var out, errBuf bytes.Buffer
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args[2:], code, clicore.ExitUsage, errBuf.String())
		}
	}
}
