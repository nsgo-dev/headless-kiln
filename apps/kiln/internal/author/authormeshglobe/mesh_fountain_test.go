package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func mfntBoolPtr(v bool) *bool { return &v }

func TestMeshFountainAllStyles(t *testing.T) {
	styles := MeshFountainStyles()
	if len(styles) != 5 {
		t.Fatalf("MeshFountainStyles() len=%d, want 5", len(styles))
	}
	for _, style := range styles {
		t.Run(string(style), func(t *testing.T) {
			built, rep, err := BuildMeshFountain(MeshFountainOptions{
				Style: style,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMeshFountain(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("empty built scene for %s", style)
			}
			if rep.Style != style {
				t.Errorf("report.Style=%q, want %q", rep.Style, style)
			}
			if rep.Vertices < 80 || rep.Triangles < 40 {
				t.Errorf("unexpectedly small mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 3 {
				t.Errorf("expected 3 PBR materials (stone, accent, water) for %s, got %v", style, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("%s missing UVs (%v) or tangents (%v)", style, rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s not grounded at y=0: minY=%v", style, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s unexpectedly flat: maxY=%v", style, rep.Bounds.Max[1])
			}

			var sawWater bool
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Normals) != len(m.Positions) {
						t.Fatalf("%s part %s normal count mismatch", style, p.Material.Name)
					}
					if len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s UV count mismatch", style, p.Material.Name)
					}
					if len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s tangent count mismatch", style, p.Material.Name)
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal[%d] not unit length: %v", style, p.Material.Name, i, l)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index out of range: %d >= %d", style, p.Material.Name, idx, len(m.Positions))
						}
					}
					if p.Material.Name == "fountain_water" {
						sawWater = true
						if p.Material.AlphaMode != render3d.AlphaBlend {
							t.Errorf("%s water AlphaMode=%v, want AlphaBlend", style, p.Material.AlphaMode)
						}
						if p.Material.Roughness > 0.2 {
							t.Errorf("%s water Roughness=%v, want low roughness <= 0.2", style, p.Material.Roughness)
						}
					}
				}
			}
			if !sawWater {
				t.Errorf("%s missing fountain_water material part when Water=true", style)
			}
		})
	}
}

func TestMeshFountainWaterToggle(t *testing.T) {
	for _, style := range MeshFountainStyles() {
		_, withWater, err := BuildMeshFountain(MeshFountainOptions{Style: style, Water: mfntBoolPtr(true)})
		if err != nil {
			t.Fatalf("with water (%s): %v", style, err)
		}
		_, noWater, err := BuildMeshFountain(MeshFountainOptions{Style: style, Water: mfntBoolPtr(false)})
		if err != nil {
			t.Fatalf("without water (%s): %v", style, err)
		}
		if !slices.Contains(withWater.Materials, "fountain_water") {
			t.Errorf("%s with water missing fountain_water material", style)
		}
		if slices.Contains(noWater.Materials, "fountain_water") {
			t.Errorf("%s without water should omit fountain_water material, got %v", style, noWater.Materials)
		}
		if noWater.Water {
			t.Errorf("%s without water reported Water=true", style)
		}
		if noWater.Triangles >= withWater.Triangles {
			t.Errorf("%s without water tris=%d should be < with water tris=%d", style, noWater.Triangles, withWater.Triangles)
		}
	}
}

func TestMeshFountainTiers(t *testing.T) {
	for _, style := range []MeshFountainStyle{MeshFountainTiered, MeshFountainModern} {
		prevTris := 0
		for tiers := 1; tiers <= 4; tiers++ {
			_, rep, err := BuildMeshFountain(MeshFountainOptions{
				Style: style,
				Tiers: tiers,
			})
			if err != nil {
				t.Fatalf("%s tiers=%d: %v", style, tiers, err)
			}
			if rep.Tiers != tiers {
				t.Errorf("%s report.Tiers=%d, want %d", style, rep.Tiers, tiers)
			}
			if rep.Triangles <= prevTris {
				t.Errorf("%s tiers=%d tris=%d did not increase over previous %d", style, tiers, rep.Triangles, prevTris)
			}
			prevTris = rep.Triangles
		}
	}
}

func TestMeshFountainDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := MeshFountainOptions{
		Style:       MeshFountainTiered,
		Radius:      2.0,
		Height:      2.8,
		Tiers:       3,
		Segments:    24,
		StoneColor:  "#b5aa99",
		WaterColor:  "#1e90ff",
		AccentColor: "#7c6238",
		Seed:        42,
	}

	repA, err := WriteMeshFountainGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshFountainGLB A: %v", err)
	}
	repB, err := WriteMeshFountainGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshFountainGLB B: %v", err)
	}
	if repA.Bytes <= 12 || repA.Bytes != repB.Bytes {
		t.Fatalf("unexpected GLB byte counts: A=%d B=%d", repA.Bytes, repB.Bytes)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("WriteMeshFountainGLB not deterministic for identical seed/options")
	}
	if string(dataA[:4]) != "glTF" {
		t.Fatalf("invalid GLB magic header: %q", string(dataA[:4]))
	}

	doc, err := gltf.Load(dataA, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Materials) < 3 {
		t.Fatalf("round-trip GLB missing meshes/materials: meshes=%d mats=%d", len(doc.Meshes), len(doc.Materials))
	}
}

func TestMeshFountainValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshFountainOptions
	}{
		{name: "bad style", opts: MeshFountainOptions{Style: "gothic"}},
		{name: "negative radius", opts: MeshFountainOptions{Radius: -1}},
		{name: "nan height", opts: MeshFountainOptions{Height: math.NaN()}},
		{name: "inf radius", opts: MeshFountainOptions{Radius: math.Inf(1)}},
		{name: "tiers too high", opts: MeshFountainOptions{Tiers: 5}},
		{name: "tiers negative", opts: MeshFountainOptions{Tiers: -1}},
		{name: "segments too low", opts: MeshFountainOptions{Segments: 3}},
		{name: "segments too high", opts: MeshFountainOptions{Segments: 256}},
		{name: "bad stone color", opts: MeshFountainOptions{StoneColor: "not-a-hex"}},
		{name: "bad water color", opts: MeshFountainOptions{WaterColor: "#12"}},
		{name: "bad accent color", opts: MeshFountainOptions{AccentColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshFountain(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshFountainGLB("", MeshFountainOptions{}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
