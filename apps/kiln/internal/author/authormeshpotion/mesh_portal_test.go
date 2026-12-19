package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshPortalAllStyles(t *testing.T) {
	styles := []string{"stargate", "arcane", "obsidian", "scifi", "telepad"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshPortalOptions()
			opts.Style = style

			built, rep, err := BuildMeshPortal(opts)
			if err != nil {
				t.Fatalf("BuildMeshPortal(%s): %v", style, err)
			}
			if rep.Style != style || !rep.Active || !rep.Steps || rep.Submeshes != 3 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin[1]=%g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= opts.Radius {
				t.Fatalf("%s height too small: BoundsMax[1]=%g", style, rep.BoundsMax[1])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("%s expected 3 parts, got %d", style, len(parts))
			}

			foundVortex := false
			for _, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %s invalid topology", style, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %s mismatched attribute lengths", style, part.Material.Name)
				}
				for i, p := range m.Positions {
					if float64(p.Y) < -1e-5 {
						t.Fatalf("%s part %s vert %d below ground: Y=%g", style, part.Material.Name, i, p.Y)
					}
					n := m.Normals[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-4 {
						t.Fatalf("%s part %s vert %d non-unit normal (%g,%g,%g) len=%g", style, part.Material.Name, i, n.X, n.Y, n.Z, nl)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %s index %d out of range %d", style, part.Material.Name, idx, len(m.Positions))
					}
				}

				if part.Material.Name == "portal_vortex" {
					foundVortex = true
					if !part.Material.DoubleSided {
						t.Fatalf("%s portal_vortex must be DoubleSided", style)
					}
					if part.Material.AlphaMode != render3d.AlphaBlend {
						t.Fatalf("%s portal_vortex must use AlphaBlend, got %v", style, part.Material.AlphaMode)
					}
					em := part.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Fatalf("%s portal_vortex must be emissive, got %+v", style, em)
					}
					for i, uv := range m.UVs {
						if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
							t.Fatalf("%s portal_vortex UV[%d] out of [0,1]^2: (%g,%g)", style, i, uv.X, uv.Y)
						}
					}
				}
			}
			if !foundVortex {
				t.Fatalf("%s missing portal_vortex submesh", style)
			}
		})
	}
}

func TestMeshPortalActiveAndStepsToggles(t *testing.T) {
	styles := []string{"stargate", "arcane", "obsidian", "scifi", "telepad"}
	for _, style := range styles {
		optsActive := DefaultMeshPortalOptions()
		optsActive.Style = style
		optsActive.Active = true
		_, repActive, err := BuildMeshPortal(optsActive)
		if err != nil {
			t.Fatalf("%s active: %v", style, err)
		}

		optsInactive := optsActive
		optsInactive.Active = false
		_, repInactive, err := BuildMeshPortal(optsInactive)
		if err != nil {
			t.Fatalf("%s inactive: %v", style, err)
		}
		if repInactive.Submeshes != 2 {
			t.Fatalf("%s inactive expected 2 submeshes, got %d", style, repInactive.Submeshes)
		}
		if repInactive.Triangles >= repActive.Triangles {
			t.Fatalf("%s inactive should have fewer triangles than active (%d >= %d)", style, repInactive.Triangles, repActive.Triangles)
		}

		optsNoSteps := optsActive
		optsNoSteps.Steps = false
		_, repNoSteps, err := BuildMeshPortal(optsNoSteps)
		if err != nil {
			t.Fatalf("%s no-steps: %v", style, err)
		}
		if math.Abs(repNoSteps.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s no-steps should remain grounded at Y=0, got %g", style, repNoSteps.BoundsMin[1])
		}
		if repNoSteps.Triangles == repActive.Triangles {
			t.Fatalf("%s expected -steps=false to change geometry triangle count (%d)", style, repNoSteps.Triangles)
		}
	}
}

func TestMeshPortalChevronsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "portal_a.glb")
	outB := filepath.Join(dir, "portal_b.glb")

	opts := DefaultMeshPortalOptions()
	opts.Style = "arcane"
	opts.Radius = 2.0
	opts.Chevrons = 9
	opts.FrameColor = "#55504a"
	opts.VortexColor = "#00ffcc"
	opts.AccentColor = "#ffaa22"
	opts.Seed = 42

	repA, err := WriteMeshPortalGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPortalGLB A: %v", err)
	}
	repB, err := WriteMeshPortalGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPortalGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", repA, repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("same seed produced non-identical GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}
	foundDoubleSided := false
	for _, m := range g.Materials {
		if m.Name == "portal_vortex" && m.DoubleSided {
			foundDoubleSided = true
		}
	}
	if !foundDoubleSided {
		t.Fatalf("expected double-sided portal_vortex material after gltf.Load")
	}

	// Verify chevron count changes triangle count.
	optsLow := opts
	optsLow.Chevrons = 4
	_, repLow, err := BuildMeshPortal(optsLow)
	if err != nil {
		t.Fatalf("chevrons=4: %v", err)
	}
	if repLow.Triangles >= repA.Triangles {
		t.Fatalf("expected chevrons=4 (%d tris) < chevrons=9 (%d tris)", repLow.Triangles, repA.Triangles)
	}

	// Different seed should vary organic stone geometry.
	optsSeed2 := opts
	optsSeed2.Seed = 99
	built1, _, _ := BuildMeshPortal(opts)
	built2, _, _ := BuildMeshPortal(optsSeed2)
	pos1 := built1.Drawables[0].Parts[0].Mesh.Positions
	pos2 := built2.Drawables[0].Parts[0].Mesh.Positions
	diffs := 0
	for i := range pos1 {
		if pos1[i] != pos2[i] {
			diffs++
		}
	}
	if diffs == 0 {
		t.Fatalf("expected different seed to vary arcane stone positions")
	}
}

func TestMeshPortalValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		mod  func(*MeshPortalOptions)
	}{
		{"bad style", func(o *MeshPortalOptions) { o.Style = "dungeon" }},
		{"zero radius", func(o *MeshPortalOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshPortalOptions) { o.Radius = -1 }},
		{"nan radius", func(o *MeshPortalOptions) { o.Radius = math.NaN() }},
		{"low chevrons", func(o *MeshPortalOptions) { o.Chevrons = 3 }},
		{"high chevrons", func(o *MeshPortalOptions) { o.Chevrons = 13 }},
		{"bad frame color", func(o *MeshPortalOptions) { o.FrameColor = "blue" }},
		{"bad vortex color", func(o *MeshPortalOptions) { o.VortexColor = "#12345" }},
		{"bad accent color", func(o *MeshPortalOptions) { o.AccentColor = "#zzzzzz" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPortalOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPortal(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPortalGLB("", DefaultMeshPortalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
