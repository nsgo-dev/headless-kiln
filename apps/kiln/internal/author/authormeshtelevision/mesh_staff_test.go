package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshStaffAllStylesAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, style := range MeshStaffStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshStaffOptions()
			opts.Style = style
			built, rep, err := BuildMeshStaff(opts)
			if err != nil {
				t.Fatalf("BuildMeshStaff(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("Style = %q, want %q", rep.Style, style)
			}
			if rep.Meshes != 4 {
				t.Fatalf("Meshes = %d, want 4", rep.Meshes)
			}
			if rep.Vertices < 100 || rep.Triangles < 100 {
				t.Fatalf("unexpected low geometry count: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			// Grip-centered origin: ferrule/pommel below 0, arcane head above 0.
			if rep.MinY >= -0.15 {
				t.Fatalf("MinY = %.4f, want < -0.15 (grip-centered origin)", rep.MinY)
			}
			if rep.MaxY <= 0.25 {
				t.Fatalf("MaxY = %.4f, want > 0.25 (grip-centered origin)", rep.MaxY)
			}
			wantLen := mstfDefaultStaffLength
			if style == MeshStaffScepter {
				wantLen = mstfDefaultScepterLength
			}
			if math.Abs(rep.Length-wantLen) > wantLen*0.12 {
				t.Fatalf("Length = %.4f, want within 12%% of %.4f", rep.Length, wantLen)
			}

			// Verify unit normals, outward winding consistency, clean UVs, and glowing gem.
			sawGemGlow := false
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("part %s attribute length mismatch", part.Material.Name)
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s normal[%d] not unit length: %v (len=%v)", part.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv[%d] non-finite: %v", part.Material.Name, i, uv)
						}
					}
					// Check triangle winding agrees with stored vertex normals.
					for ti := 0; ti+2 < len(m.Indices); ti += 3 {
						i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
						p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
						e1 := mstfVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
						e2 := mstfVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
						fn := e1.Cross(e2)
						if fn.Len() <= 1e-10 {
							continue
						}
						fn = fn.Norm()
						nAvg := mstfVec3{
							float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
							float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
							float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
						}.Norm()
						if fn.Dot(nAvg) <= 0 {
							t.Fatalf("part %s tri %d inverted winding: dot=%.4f", part.Material.Name, ti/3, fn.Dot(nAvg))
						}
					}
					if part.Material.Name == "staff_gem" {
						em := part.Material.Emissive
						if em.X > 0 || em.Y > 0 || em.Z > 0 {
							sawGemGlow = true
						}
					}
				}
			}
			if !sawGemGlow {
				t.Fatalf("expected emissive staff_gem material when Glow=true")
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, string(style)+".glb")
			wrep, err := WriteMeshStaffGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshStaffGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read GLB: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != 4 {
				t.Fatalf("gltf round-trip: meshes=%d materials=%d", len(doc.Meshes), len(doc.Materials))
			}
		})
	}
}

func TestMeshStaffGlowAndLengthOptions(t *testing.T) {
	opts := DefaultMeshStaffOptions()
	opts.Style = MeshStaffArcane
	opts.Length = 2.40
	opts.Glow = false
	opts.ShaftColor = "#221108"
	opts.MetalColor = "#ddeeff"
	opts.GemColor = "#ff44aa"

	built, rep, err := BuildMeshStaff(opts)
	if err != nil {
		t.Fatalf("BuildMeshStaff: %v", err)
	}
	if rep.Glow {
		t.Fatalf("report Glow = true, want false")
	}
	if math.Abs(rep.Length-2.40) > 0.25 {
		t.Fatalf("Length = %.4f, want ~2.40", rep.Length)
	}
	if rep.MinY >= 0 || rep.MaxY <= 0 {
		t.Fatalf("bounds not grip-centered: [%.4f..%.4f]", rep.MinY, rep.MaxY)
	}
	for _, dr := range built.Drawables {
		for _, p := range dr.Parts {
			if p.Material.Name == "staff_gem" && p.Material.Emissive != (math3d.Vec3{}) {
				t.Fatalf("expected zero emissive when Glow=false, got %+v", p.Material.Emissive)
			}
		}
	}
}

func TestMeshStaffDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	optsA := DefaultMeshStaffOptions()
	optsA.Style = MeshStaffDruid
	optsA.Seed = 42

	path1 := filepath.Join(dir, "druid1.glb")
	path2 := filepath.Join(dir, "druid2.glb")
	if _, err := WriteMeshStaffGLB(path1, optsA); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshStaffGLB(path2, optsA); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(path1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(path2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("identical options produced non-deterministic GLB output")
	}

	optsB := optsA
	optsB.Seed = 999
	path3 := filepath.Join(dir, "druid3.glb")
	if _, err := WriteMeshStaffGLB(path3, optsB); err != nil {
		t.Fatalf("write 3: %v", err)
	}
	b3, err := os.ReadFile(path3)
	if err != nil {
		t.Fatalf("read 3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical druid GLB output")
	}
}

func TestMeshStaffValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshStaffOptions
	}{
		{name: "unknown style", opts: MeshStaffOptions{Style: "halberd", Glow: true}},
		{name: "too short", opts: MeshStaffOptions{Style: MeshStaffArcane, Length: 0.05}},
		{name: "too long", opts: MeshStaffOptions{Style: MeshStaffArcane, Length: 20.0}},
		{name: "nan length", opts: MeshStaffOptions{Style: MeshStaffArcane, Length: math.NaN()}},
		{name: "bad shaft color", opts: MeshStaffOptions{Style: MeshStaffArcane, ShaftColor: "not-a-hex"}},
		{name: "bad metal color", opts: MeshStaffOptions{Style: MeshStaffArcane, MetalColor: "#12345"}},
		{name: "bad gem color", opts: MeshStaffOptions{Style: MeshStaffArcane, GemColor: "#gggggg"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshStaff(tc.opts); err == nil {
				t.Fatalf("BuildMeshStaff(%s) succeeded, want error", tc.name)
			}
		})
	}
	if _, err := WriteMeshStaffGLB("   ", DefaultMeshStaffOptions()); err == nil {
		t.Fatalf("WriteMeshStaffGLB with empty path succeeded, want error")
	}
}
