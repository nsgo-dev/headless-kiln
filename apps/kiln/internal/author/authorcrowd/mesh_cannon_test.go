package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCannonAllStyles(t *testing.T) {
	styles := []struct {
		style       MeshCannonStyle
		defaultElev float64
		wantGlow    bool
	}{
		{MeshCannonNaval, 10, false},
		{MeshCannonField, 10, false},
		{MeshCannonMortar, 45, false},
		{MeshCannonFortress, 10, false},
		{MeshCannonSciFi, 10, true},
	}

	for _, tc := range styles {
		t.Run(string(tc.style), func(t *testing.T) {
			built, rep, err := BuildMeshCannon(MeshCannonOptions{
				Style:  tc.style,
				Length: 1.8,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("BuildMeshCannon(%s): %v", tc.style, err)
			}
			if rep.Style != string(tc.style) {
				t.Fatalf("Style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Elevation-tc.defaultElev) > 1e-6 {
				t.Fatalf("default Elevation = %v, want %v", rep.Elevation, tc.defaultElev)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 3 {
				t.Fatalf("Materials = %v, want 3 materials without ammo", rep.Materials)
			}
			if math.Abs(rep.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want 0 (grounded)", rep.MinY)
			}
			if rep.MaxY <= 0.3 {
				t.Fatalf("MaxY = %v, expected > 0.3m", rep.MaxY)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("unexpected drawables/parts: %d", len(built.Drawables))
			}

			sawAccentGlow := false
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid mesh part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, n := range m.Normals {
					nLen := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %s normal[%d] not unit length: %v (len=%v)", part.Material.Name, i, n, nLen)
					}
				}
				for i, uv := range m.UVs {
					if !mcnnIsFinite(float64(uv.X)) || !mcnnIsFinite(float64(uv.Y)) {
						t.Fatalf("part %s uv[%d] non-finite: %v", part.Material.Name, i, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %s index %d out of range [0, %d)", part.Material.Name, idx, len(m.Positions))
					}
				}
				if part.Material.Name == "cannon_accent" {
					e := part.Material.Emissive
					if e.X+e.Y+e.Z > 0.1 {
						sawAccentGlow = true
					}
				}
			}
			if sawAccentGlow != tc.wantGlow {
				t.Fatalf("style %s accent emissive = %v, want %v", tc.style, sawAccentGlow, tc.wantGlow)
			}
		})
	}
}

func TestMeshCannonElevationAndAmmo(t *testing.T) {
	_, repLow, err := BuildMeshCannon(MeshCannonOptions{
		Style:        MeshCannonNaval,
		Length:       2.0,
		Elevation:    0,
		HasElevation: true,
	})
	if err != nil {
		t.Fatalf("low elevation: %v", err)
	}
	if repLow.Elevation != 0 {
		t.Fatalf("explicit 0 elevation = %v, want 0", repLow.Elevation)
	}

	_, repHigh, err := BuildMeshCannon(MeshCannonOptions{
		Style:        MeshCannonNaval,
		Length:       2.0,
		Elevation:    45,
		HasElevation: true,
	})
	if err != nil {
		t.Fatalf("high elevation: %v", err)
	}
	if repHigh.MaxY <= repLow.MaxY+0.25 {
		t.Fatalf("expected 45deg elevation to raise MaxY significantly: low=%v high=%v", repLow.MaxY, repHigh.MaxY)
	}

	_, repAmmo, err := BuildMeshCannon(MeshCannonOptions{
		Style:        MeshCannonNaval,
		Length:       2.0,
		Elevation:    10,
		HasElevation: true,
		Ammo:         true,
	})
	if err != nil {
		t.Fatalf("with ammo: %v", err)
	}
	if !repAmmo.Ammo {
		t.Fatalf("Ammo = false, want true")
	}
	if len(repAmmo.Materials) != 4 {
		t.Fatalf("Materials with ammo = %v, want 4", repAmmo.Materials)
	}
	if repAmmo.Triangles <= repLow.Triangles {
		t.Fatalf("expected ammo to add triangles: without=%d with=%d", repLow.Triangles, repAmmo.Triangles)
	}
	if repAmmo.Bounds[1][0] <= repLow.Bounds[1][0]+0.1 {
		t.Fatalf("expected ammo stack beside carriage to widen +X bound: without=%v with=%v", repLow.Bounds[1][0], repAmmo.Bounds[1][0])
	}
	if math.Abs(repAmmo.MinY) > 1e-4 {
		t.Fatalf("MinY with ammo = %v, want 0", repAmmo.MinY)
	}
}

func TestMeshCannonDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "cannon1.glb")
	out2 := filepath.Join(dir, "cannon2.glb")

	opts := MeshCannonOptions{
		Style:         MeshCannonField,
		Length:        2.2,
		Elevation:     15,
		HasElevation:  true,
		Ammo:          true,
		BarrelColor:   "#B08D57",
		CarriageColor: "#4E3620",
		AccentColor:   "#1E2024",
		Seed:          12345,
	}

	rep1, err := WriteMeshCannonGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshCannonGLB 1: %v", err)
	}
	rep2, err := WriteMeshCannonGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshCannonGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output for identical seed/options")
	}
	if rep1.Triangles != rep2.Triangles || rep1.Vertices != rep2.Vertices {
		t.Fatalf("report mismatch: %+v vs %+v", rep1, rep2)
	}

	parsed, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != 4 {
		t.Fatalf("unexpected decoded glb: meshes=%d mats=%d", len(parsed.Meshes), len(parsed.Materials))
	}
}

func TestMeshCannonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshCannonOptions
	}{
		{"unknown style", MeshCannonOptions{Style: "trebuchet", Length: 1.8}},
		{"length too small", MeshCannonOptions{Style: MeshCannonNaval, Length: 0.1}},
		{"length too large", MeshCannonOptions{Style: MeshCannonNaval, Length: 50}},
		{"length NaN", MeshCannonOptions{Style: MeshCannonNaval, Length: math.NaN()}},
		{"elevation too low", MeshCannonOptions{Style: MeshCannonNaval, Length: 1.8, Elevation: -20, HasElevation: true}},
		{"elevation too high", MeshCannonOptions{Style: MeshCannonNaval, Length: 1.8, Elevation: 75, HasElevation: true}},
		{"elevation Inf", MeshCannonOptions{Style: MeshCannonNaval, Length: 1.8, Elevation: math.Inf(1), HasElevation: true}},
		{"bad barrel color", MeshCannonOptions{Style: MeshCannonNaval, Length: 1.8, BarrelColor: "not-a-color"}},
		{"bad carriage color", MeshCannonOptions{Style: MeshCannonNaval, Length: 1.8, CarriageColor: "#12345"}},
		{"bad accent color", MeshCannonOptions{Style: MeshCannonNaval, Length: 1.8, AccentColor: "#GGGGGG"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshCannon(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCannonGLB("   ", DefaultMeshCannonOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
