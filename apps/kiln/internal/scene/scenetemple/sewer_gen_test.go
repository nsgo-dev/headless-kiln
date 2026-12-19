package scenetemple

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSewerAllPresets(t *testing.T) {
	for _, preset := range SewerTypes() {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildSewer(SewerSpec{
				Type:  preset,
				Style: SewerStyleBrick,
				Water: SewerWaterMurky,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildSewer(%s): %v", preset, err)
			}
			if stats.Type != preset || stats.Style != SewerStyleBrick || stats.Water != SewerWaterMurky {
				t.Fatalf("unexpected stats identity: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Fatalf("missing UVs or tangents for %s: uvs=%v tangents=%v", preset, stats.HasUVs, stats.HasTangents)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s not grounded at Y=0: minY=%v", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] < 1.5 {
				t.Errorf("%s unexpectedly flat: maxY=%v", preset, stats.Bounds.Max[1])
			}
			if !slices.Contains(stats.Materials, "water") {
				t.Errorf("%s with murky water missing water material: %v", preset, stats.Materials)
			}

			for pi, part := range sc.Built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
					t.Fatalf("part %d (%s) attribute mismatch: pos=%d nrm=%d uv=%d tan=%d",
						pi, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
				}
				for vi, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
						t.Fatalf("NaN position at part %d vert %d", pi, vi)
					}
					n := m.Normals[vi]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-2 {
						t.Fatalf("non-unit normal at part %d (%s) vert %d: len=%v", pi, part.Material.Name, vi, nl)
					}
				}
			}

			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" || rep.Meshes == 0 {
				t.Fatalf("invalid GLB for %s: bytes=%d meshes=%d", preset, len(glb), rep.Meshes)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) == 0 {
				t.Fatalf("loaded glTF empty for %s: meshes=%d materials=%d", preset, len(doc.Meshes), len(doc.Materials))
			}
		})
	}
}

func TestBuildSewerStyles(t *testing.T) {
	colors := make(map[string]struct{})
	for _, style := range SewerStyles() {
		t.Run(style, func(t *testing.T) {
			sc, stats, err := BuildSewer(SewerSpec{
				Type:  SewerTypeTunnelStraight,
				Style: style,
				Water: SewerWaterMurky,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildSewer(style=%s): %v", style, err)
			}
			if stats.Style != style {
				t.Fatalf("style = %q, want %q", stats.Style, style)
			}
			c := sc.Built.Drawables[0].Parts[0].Material.BaseColor
			key := string(rune(int(c.X*255))) + ":" + string(rune(int(c.Y*255))) + ":" + string(rune(int(c.Z*255)))
			colors[key] = struct{}{}
		})
	}
	if len(colors) != len(SewerStyles()) {
		t.Errorf("expected %d distinct masonry colors across styles, got %d", len(SewerStyles()), len(colors))
	}
}

func TestBuildSewerWaterModes(t *testing.T) {
	scMurky, statsMurky, err := BuildSewer(SewerSpec{
		Type:  SewerTypeSewerCistern,
		Style: SewerStyleBrick,
		Water: SewerWaterMurky,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("BuildSewer murky: %v", err)
	}
	scSlime, statsSlime, err := BuildSewer(SewerSpec{
		Type:  SewerTypeSewerCistern,
		Style: SewerStyleBrick,
		Water: SewerWaterSlime,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("BuildSewer slime: %v", err)
	}
	_, statsDry, err := BuildSewer(SewerSpec{
		Type:  SewerTypeSewerCistern,
		Style: SewerStyleBrick,
		Water: SewerWaterDry,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("BuildSewer dry: %v", err)
	}

	if !slices.Contains(statsMurky.Materials, "water") {
		t.Fatalf("murky mode missing water material: %v", statsMurky.Materials)
	}
	if !slices.Contains(statsSlime.Materials, "water") {
		t.Fatalf("slime mode missing water material: %v", statsSlime.Materials)
	}
	if slices.Contains(statsDry.Materials, "water") {
		t.Fatalf("dry mode must omit water material, got %v", statsDry.Materials)
	}
	if statsDry.Triangles >= statsMurky.Triangles {
		t.Fatalf("dry mode should have fewer triangles than murky: dry=%d murky=%d", statsDry.Triangles, statsMurky.Triangles)
	}

	var murkyEmissive, slimeEmissive float32
	for _, p := range scMurky.Built.Drawables[0].Parts {
		if p.Material.Name == "water" {
			murkyEmissive = p.Material.Emissive.Y
		}
	}
	for _, p := range scSlime.Built.Drawables[0].Parts {
		if p.Material.Name == "water" {
			slimeEmissive = p.Material.Emissive.Y
		}
	}
	if murkyEmissive != 0 {
		t.Errorf("murky water should have zero emissive, got %v", murkyEmissive)
	}
	if slimeEmissive <= 0.1 {
		t.Errorf("slime water should have green emissive glow, got %v", slimeEmissive)
	}
}

func TestBuildSewerDeterminismAndOverrides(t *testing.T) {
	spec := SewerSpec{
		Type:   SewerTypeSluiceGate,
		Style:  SewerStyleAncientStone,
		Water:  SewerWaterSlime,
		Width:  5.0,
		Depth:  2.0,
		Height: 4.5,
		Seed:   42,
	}
	scA, statsA, err := BuildSewer(spec)
	if err != nil {
		t.Fatalf("BuildSewer A: %v", err)
	}
	scB, statsB, err := BuildSewer(spec)
	if err != nil {
		t.Fatalf("BuildSewer B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("sewer GLB output is not byte-identical across runs")
	}
	if statsA.Triangles != statsB.Triangles || statsA.Width != 5.0 || statsA.Depth != 2.0 || statsA.Height != 4.5 {
		t.Fatalf("unexpected override stats: %+v", statsA)
	}
	spanX := statsA.Bounds.Max[0] - statsA.Bounds.Min[0]
	if spanX < 4.8 {
		t.Errorf("expected overridden width ~5.0m, got spanX=%.3f", spanX)
	}
}

func TestBuildSewerSceneYAML(t *testing.T) {
	_, stats, err := BuildSewer(SewerSpec{
		Type:  SewerTypeSewerCistern,
		Style: SewerStyleConcrete,
		Water: SewerWaterSlime,
		Seed:  9,
	})
	if err != nil {
		t.Fatalf("BuildSewer: %v", err)
	}
	raw, err := BuildSewerSceneYAML("cistern.glb", stats)
	if err != nil {
		t.Fatalf("BuildSewerSceneYAML: %v", err)
	}
	doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "cistern.scene.yaml"})
	if err != nil {
		t.Fatalf("sceneformat.ParseWith: %v\n%s", err, string(raw))
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
	if doc.Version != sceneformat.CurrentVersion {
		t.Errorf("version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
	}
	if !strings.Contains(string(raw), "cistern.glb") {
		t.Errorf("scene YAML missing model reference cistern.glb")
	}
	if !strings.Contains(string(raw), "#42ff66") {
		t.Errorf("slime sewer scene YAML missing green accent light")
	}
}

func TestBuildSewerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec SewerSpec
	}{
		{"bad_type", SewerSpec{Type: "volcano"}},
		{"bad_style", SewerSpec{Style: "marble"}},
		{"bad_water", SewerSpec{Water: "lava"}},
		{"neg_width", SewerSpec{Width: -1}},
		{"neg_depth", SewerSpec{Depth: -2}},
		{"neg_height", SewerSpec{Height: -3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSewer(tc.spec); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
