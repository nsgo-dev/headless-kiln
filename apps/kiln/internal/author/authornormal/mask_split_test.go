package authornormal

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mskpTestBuildTerrainScene builds a synthetic 5-region mesh spanning y in [0, 10]:
//   - 2 low flat triangles at y = 0.5 (norm elev 0.05 < 0.2, slope 0 deg) -> low
//   - 2 mid gentle-slope triangles around y = 4.5 (norm elev 0.45, slope ~14 deg) -> mid
//   - 2 steep vertical cliff triangles at x = 2 (slope 90 deg) -> steep
//   - 2 high flat summit triangles at y = 9.5 (norm elev 0.95 >= 0.72, slope 0 deg) -> high
//   - 2 overhang underside triangles facing down (slope ~153 deg >= 105 deg) -> overhang
func mskpTestBuildTerrainScene(withAttrs bool) *scenemodel.Built {
	var positions []math3d.Vec3
	var indices []uint32

	addQuad := func(a, b, c, d math3d.Vec3) {
		base := uint32(len(positions))
		positions = append(positions, a, b, c, d)
		// CCW when viewed from the front face normal.
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	// 1. Low flat valley quad (y = 0.5, normal +Y).
	addQuad(
		math3d.Vec3{X: 0, Y: 0.5, Z: 1},
		math3d.Vec3{X: 1, Y: 0.5, Z: 1},
		math3d.Vec3{X: 1, Y: 0.5, Z: 0},
		math3d.Vec3{X: 0, Y: 0.5, Z: 0},
	)

	// 2. Mid gentle-slope quad (y from 4.0 to 4.25 over x in [0,1], slope ~14 deg, normal +Y tilted -X).
	addQuad(
		math3d.Vec3{X: 0, Y: 4.0, Z: 1},
		math3d.Vec3{X: 1, Y: 4.25, Z: 1},
		math3d.Vec3{X: 1, Y: 4.25, Z: 0},
		math3d.Vec3{X: 0, Y: 4.0, Z: 0},
	)

	// 3. Steep vertical cliff quad (y from 0 to 10, normal +X, slope 90 deg).
	addQuad(
		math3d.Vec3{X: 2, Y: 0, Z: 1},
		math3d.Vec3{X: 2, Y: 0, Z: 0},
		math3d.Vec3{X: 2, Y: 10, Z: 0},
		math3d.Vec3{X: 2, Y: 10, Z: 1},
	)

	// 4. High flat summit quad (y = 9.5, normal +Y).
	addQuad(
		math3d.Vec3{X: 3, Y: 9.5, Z: 1},
		math3d.Vec3{X: 4, Y: 9.5, Z: 1},
		math3d.Vec3{X: 4, Y: 9.5, Z: 0},
		math3d.Vec3{X: 3, Y: 9.5, Z: 0},
	)

	// 5. Overhang underside quad (facing -Y, slope 180 deg).
	addQuad(
		math3d.Vec3{X: 5, Y: 6.0, Z: 0},
		math3d.Vec3{X: 6, Y: 6.0, Z: 0},
		math3d.Vec3{X: 6, Y: 6.0, Z: 1},
		math3d.Vec3{X: 5, Y: 6.0, Z: 1},
	)

	mesh := render3d.Mesh{
		Positions: positions,
		Indices:   indices,
	}
	var vcols []math3d.Vec4
	var skin *scenemodel.PartSkin
	if withAttrs {
		n := len(positions)
		mesh.Normals = make([]math3d.Vec3, n)
		mesh.UVs = make([]math3d.Vec2, n)
		mesh.Tangents = make([]math3d.Vec4, n)
		vcols = make([]math3d.Vec4, n)
		skin = &scenemodel.PartSkin{
			Joints:  make([][4]uint16, n),
			Weights: make([]math3d.Vec4, n),
		}
		for i := range n {
			mesh.Normals[i] = math3d.Vec3{Y: 1}
			mesh.UVs[i] = math3d.Vec2{X: float32(i % 4), Y: float32(i / 4)}
			mesh.Tangents[i] = math3d.Vec4{X: 1, W: 1}
			vcols[i] = math3d.Vec4{X: 0.9, Y: 0.8, Z: 0.7, W: 1}
			skin.Joints[i] = [4]uint16{0, 0, 0, 0}
			skin.Weights[i] = math3d.Vec4{X: 1}
		}
		mesh.LinearColors = vcols
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("terrain")
	_ = root.AddChild(node)

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"terrain": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "terrain",
			Parts: []scenemodel.Part{{
				MeshID:       1,
				MaterialID:   1,
				Mesh:         mesh,
				VertexColors: vcols,
				Skin:         skin,
				Material: scenemodel.Material{
					Name:      "untextured_gray",
					BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
					Roughness: 0.8,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func mskpTestBuildBoxScene() *scenemodel.Built {
	// Unit cube y in [0, 1], 12 triangles: 2 top (high), 8 sides (steep), 2 bottom (overhang).
	positions := []math3d.Vec3{
		// Top (+Y)
		{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
		// Bottom (-Y)
		{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
		// Front (+Z)
		{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1},
		// Back (-Z)
		{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0},
		// Right (+X)
		{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1},
		// Left (-X)
		{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0},
	}
	var indices []uint32
	for f := uint32(0); f < 6; f++ {
		b := f * 4
		indices = append(indices, b, b+1, b+2, b, b+2, b+3)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh:       render3d.Mesh{Positions: positions, Indices: indices},
				Material:   scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.7},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMaskSplitPresetsAndClassification(t *testing.T) {
	expectedNames := map[MaskSplitPreset][]string{
		MaskSplitPresetAlpine:    {"valley_mud", "alpine_grass", "cliff_granite", "peak_snow", "overhang_slate"},
		MaskSplitPresetDesert:    {"wadi_sand", "dune_ochre", "canyon_sandstone", "mesa_caprock", "overhang_shale"},
		MaskSplitPresetVolcanic:  {"lava_crust", "basalt_ash", "obsidian_cliff", "sulfur_rim", "overhang_basalt"},
		MaskSplitPresetCoastal:   {"wet_sand", "coastal_turf", "sea_cliff", "chalk_crest", "overhang_rock"},
		MaskSplitPresetMossyRuin: {"damp_earth", "top_moss", "weathered_stone", "bleached_limestone", "overhang_shadow_stone"},
	}

	presets := ListMaskSplitPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d", len(presets))
	}

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			parsed, err := ParseMaskSplitPreset(string(preset))
			if err != nil || parsed != preset {
				t.Fatalf("ParseMaskSplitPreset(%q) = (%q, %v)", preset, parsed, err)
			}

			b := mskpTestBuildTerrainScene(true)
			rep, err := MaskSplitBuilt(b, MaskSplitOptions{Preset: preset})
			if err != nil {
				t.Fatalf("MaskSplitBuilt(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Errorf("report preset = %q, want %q", rep.Preset, preset)
			}
			if rep.TotalTriangles != 10 {
				t.Fatalf("TotalTriangles = %d, want 10", rep.TotalTriangles)
			}
			if rep.MaterialCount != 5 || len(rep.Buckets) != 5 {
				t.Fatalf("MaterialCount=%d len(Buckets)=%d, want 5", rep.MaterialCount, len(rep.Buckets))
			}

			sum := 0
			wantNames := expectedNames[preset]
			for i, bk := range rep.Buckets {
				if bk.Material != wantNames[i] {
					t.Errorf("bucket[%d].Material = %q, want %q", i, bk.Material, wantNames[i])
				}
				if bk.Triangles != 2 {
					t.Errorf("bucket[%d] (%s) triangles = %d, want 2", i, bk.Material, bk.Triangles)
				}
				sum += bk.Triangles
			}
			if sum != rep.TotalTriangles {
				t.Errorf("sum of bucket triangles %d != TotalTriangles %d", sum, rep.TotalTriangles)
			}

			// Verify per-primitive vertex compaction and attribute preservation.
			parts := b.Drawables[0].Parts
			if len(parts) != 5 {
				t.Fatalf("expected 5 split parts, got %d", len(parts))
			}
			for i, p := range parts {
				if len(p.Mesh.Positions) != 4 {
					t.Errorf("part[%d] positions = %d, want 4 (compacted)", i, len(p.Mesh.Positions))
				}
				if len(p.Mesh.Normals) != 4 || len(p.Mesh.UVs) != 4 || len(p.Mesh.Tangents) != 4 {
					t.Errorf("part[%d] missing compacted normals/UVs/tangents", i)
				}
				if len(p.VertexColors) != 4 || len(p.Mesh.LinearColors) != 4 {
					t.Errorf("part[%d] missing compacted vertex colors", i)
				}
				if p.Skin == nil || len(p.Skin.Joints) != 4 || len(p.Skin.Weights) != 4 {
					t.Errorf("part[%d] missing compacted skin data", i)
				}
			}

			if preset == MaskSplitPresetVolcanic {
				em := parts[0].Material.Emissive
				if em.X <= 0 {
					t.Errorf("volcanic lava_crust expected warm emissive, got %+v", em)
				}
			}
		})
	}
}

func TestMaskSplitBoxMesh(t *testing.T) {
	b := mskpTestBuildBoxScene()
	rep, err := MaskSplitBuilt(b, DefaultMaskSplitOptions())
	if err != nil {
		t.Fatalf("MaskSplitBuilt box: %v", err)
	}
	if rep.TotalTriangles != 12 {
		t.Fatalf("TotalTriangles = %d, want 12", rep.TotalTriangles)
	}
	if rep.MaterialCount != 3 {
		t.Fatalf("MaterialCount = %d, want 3 (steep, high, overhang)", rep.MaterialCount)
	}
	got := make(map[string]int, len(rep.Buckets))
	sum := 0
	for _, bk := range rep.Buckets {
		got[bk.Material] = bk.Triangles
		sum += bk.Triangles
	}
	if sum != rep.TotalTriangles {
		t.Errorf("bucket sum %d != total %d", sum, rep.TotalTriangles)
	}
	if got["cliff_granite"] != 8 || got["peak_snow"] != 2 || got["overhang_slate"] != 2 {
		t.Errorf("unexpected box bucket counts: %+v", got)
	}
}

func TestMaskSplitGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	srcBuilt := mskpTestBuildTerrainScene(false)
	inBytes, _, err := sceneexportglb.ExportGLB(srcBuilt, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}
	if err := os.WriteFile(inPath, inBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := MaskSplitOptions{
		Preset:           MaskSplitPresetVolcanic,
		SteepAngleDeg:    35.0,
		LowHeightPct:     0.2,
		HighHeightPct:    0.72,
		OverhangAngleDeg: 105.0,
	}

	rep1, err := MaskSplitGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("MaskSplitGLB 1: %v", err)
	}
	rep2, err := MaskSplitGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("MaskSplitGLB 2: %v", err)
	}

	if rep1.TotalTriangles != 10 || rep1.MaterialCount != 5 {
		t.Fatalf("unexpected rep1: %+v", rep1)
	}
	if rep2.TotalTriangles != rep1.TotalTriangles || rep2.MaterialCount != rep1.MaterialCount {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("MaskSplitGLB output not byte-deterministic (%d vs %d bytes)", len(raw1), len(raw2))
	}

	doc, err := gltf.Load(raw1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Materials) != 5 {
		t.Fatalf("expected 5 glTF materials, got %d", len(doc.Materials))
	}
	wantMats := []string{"lava_crust", "basalt_ash", "obsidian_cliff", "sulfur_rim", "overhang_basalt"}
	for i, want := range wantMats {
		if doc.Materials[i].Name != want {
			t.Errorf("material[%d].Name = %q, want %q", i, doc.Materials[i].Name, want)
		}
	}
}

func TestMaskSplitValidation(t *testing.T) {
	if _, err := ParseMaskSplitPreset("swamp-magic"); err == nil {
		t.Error("expected error for unknown preset")
	}
	if p, err := ParseMaskSplitPreset(""); err != nil || p != MaskSplitPresetAlpine {
		t.Errorf("empty preset = (%q, %v), want alpine", p, err)
	}

	b := mskpTestBuildBoxScene()
	if _, err := MaskSplitBuilt(b, MaskSplitOptions{LowHeightPct: 0.8, HighHeightPct: 0.2}); err == nil {
		t.Error("expected error when low-pct > high-pct")
	}
	if _, err := MaskSplitBuilt(b, MaskSplitOptions{SteepAngleDeg: 120, OverhangAngleDeg: 90}); err == nil {
		t.Error("expected error when overhang-angle < steep-angle")
	}
	if _, err := MaskSplitBuilt(nil, DefaultMaskSplitOptions()); err == nil {
		t.Error("expected error for nil built scene")
	}
}
