package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCarAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range MeshCarStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshCarOptions()
			opts.Style = style

			built, rep, err := BuildMeshCar(opts)
			if err != nil {
				t.Fatalf("BuildMeshCar(%s) error: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if !rep.HasUVs {
				t.Fatalf("expected HasUVs=true")
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("MinY = %v, want 0 (grounded)", rep.Bounds.Min[1])
			}
			if math.Abs(rep.Bounds.Min[0]+rep.Bounds.Max[0]) > 1e-3 {
				t.Fatalf("X not centered: [%v, %v]", rep.Bounds.Min[0], rep.Bounds.Max[0])
			}
			if math.Abs(rep.Bounds.Min[2]+rep.Bounds.Max[2]) > 1e-3 {
				t.Fatalf("Z not centered: [%v, %v]", rep.Bounds.Min[2], rep.Bounds.Max[2])
			}
			wantLen := MeshCarDefaultLength(style)
			if math.Abs(rep.Length-wantLen) > 1e-3 {
				t.Fatalf("Length = %v, want %v", rep.Length, wantLen)
			}

			wantMinMats := 7
			if style == MeshCarPolice || style == MeshCarHovercar {
				wantMinMats = 8
			}
			if len(rep.Materials) < wantMinMats {
				t.Fatalf("Materials = %v (count %d), want >= %d", rep.Materials, len(rep.Materials), wantMinMats)
			}

			// Verify unit normals, finite UVs, and +Z facing (headlights ahead of taillights).
			var headSumZ, tailSumZ float64
			var headCount, tailCount int
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
						t.Fatalf("part %s normal count mismatch", part.Material.Name)
					}
					if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
						t.Fatalf("part %s UV count mismatch", part.Material.Name)
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s vertex %d non-unit normal %v (len=%v)", part.Material.Name, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) {
							t.Fatalf("part %s vertex %d NaN UV", part.Material.Name, i)
						}
					}
					if part.Material.Name == "car_headlight" {
						for _, p := range part.Mesh.Positions {
							headSumZ += float64(p.Z)
							headCount++
						}
					}
					if part.Material.Name == "car_taillight" {
						for _, p := range part.Mesh.Positions {
							tailSumZ += float64(p.Z)
							tailCount++
						}
					}
				}
			}
			if headCount == 0 || tailCount == 0 {
				t.Fatalf("missing headlight (%d) or taillight (%d) geometry", headCount, tailCount)
			}
			if headSumZ/float64(headCount) <= tailSumZ/float64(tailCount) {
				t.Fatalf("car not facing +Z: headlight avgZ=%v <= taillight avgZ=%v",
					headSumZ/float64(headCount), tailSumZ/float64(tailCount))
			}

			// Verify GLB export and gltf.Load round-trip.
			outPath := filepath.Join(dir, string(style)+".glb")
			wrep, err := WriteMeshCarGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshCarGLB error: %v", err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report Output = %q, want %q", wrep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile error: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load error: %v", err)
			}
			if len(parsed.Materials) != len(rep.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(rep.Materials))
			}
		})
	}
}

func TestMeshCarLitAndLengthAndColors(t *testing.T) {
	// Lit vs Unlit on police (checks headlight, taillight, and accent light)
	litOpts := DefaultMeshCarOptions()
	litOpts.Style = MeshCarPolice
	litOpts.Lit = true
	litBuilt, _, err := BuildMeshCar(litOpts)
	if err != nil {
		t.Fatalf("BuildMeshCar lit error: %v", err)
	}
	unlitOpts := litOpts
	unlitOpts.Lit = false
	unlitBuilt, _, err := BuildMeshCar(unlitOpts)
	if err != nil {
		t.Fatalf("BuildMeshCar unlit error: %v", err)
	}

	litEmissiveCount := 0
	for _, part := range litBuilt.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissiveCount++
		}
	}
	if litEmissiveCount != 3 {
		t.Fatalf("lit police emissive materials = %d, want 3", litEmissiveCount)
	}
	for _, part := range unlitBuilt.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X != 0 || e.Y != 0 || e.Z != 0 {
			t.Fatalf("unlit police part %s has non-zero emissive %v", part.Material.Name, e)
		}
	}

	// Custom length & hex colors
	customOpts := MeshCarOptions{
		Style:      MeshCarSports,
		Length:     6.2,
		Lit:        true,
		BodyColor:  "#11aa33",
		GlassColor: "#223344",
		WheelColor: "#101010",
	}
	_, rep, err := BuildMeshCar(customOpts)
	if err != nil {
		t.Fatalf("BuildMeshCar custom error: %v", err)
	}
	if math.Abs(rep.Length-6.2) > 1e-3 {
		t.Fatalf("custom Length = %v, want 6.2", rep.Length)
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("custom MinY = %v, want 0", rep.Bounds.Min[1])
	}
	if rep.BodyColor != "#11AA33" || rep.GlassColor != "#223344" || rep.WheelColor != "#101010" {
		t.Fatalf("unexpected normalized colors: %+v", rep)
	}
}

func TestMeshCarDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshCarOptions()
	opts.Style = MeshCarHovercar
	opts.Length = 4.8

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshCarGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshCarGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshCarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshCarOptions
	}{
		{"bad_style", MeshCarOptions{Style: "tank"}},
		{"neg_length", MeshCarOptions{Style: MeshCarSedan, Length: -2.0}},
		{"tiny_length", MeshCarOptions{Style: MeshCarSedan, Length: 0.1}},
		{"huge_length", MeshCarOptions{Style: MeshCarSedan, Length: 99.0}},
		{"nan_length", MeshCarOptions{Style: MeshCarSedan, Length: math.NaN()}},
		{"inf_length", MeshCarOptions{Style: MeshCarSedan, Length: math.Inf(1)}},
		{"bad_body_color", MeshCarOptions{Style: MeshCarSedan, BodyColor: "red"}},
		{"bad_glass_color", MeshCarOptions{Style: MeshCarSedan, GlassColor: "#12345"}},
		{"bad_wheel_color", MeshCarOptions{Style: MeshCarSedan, WheelColor: "#GGGGGG"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshCar(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshCarGLB("", DefaultMeshCarOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
