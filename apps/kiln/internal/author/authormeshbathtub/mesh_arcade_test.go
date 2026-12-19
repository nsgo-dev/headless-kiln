package authormeshbathtub

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshArcadeAllStyles(t *testing.T) {
	styles := []string{"upright", "candy", "cocktail", "pinball", "racing"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshArcadeOptions()
			opts.Style = style
			built, rep, err := BuildMeshArcade(opts)
			if err != nil {
				t.Fatalf("BuildMeshArcade(%s) error: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("got style %q, want %q", rep.Style, style)
			}
			if !rep.Lit {
				t.Fatalf("expected Lit=true by default")
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("expected 6 submeshes (body/trim/metal/controls/screen/marquee), got %d", rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded at Y=0: boundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("unexpectedly short cabinet: boundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			parts := built.Drawables[0].Parts
			var sawScreen, sawMarquee bool
			for _, p := range parts {
				mesh := p.Mesh
				if len(mesh.Positions) == 0 || len(mesh.Indices) == 0 || len(mesh.Indices)%3 != 0 {
					t.Fatalf("invalid mesh counts in %s: pos=%d idx=%d", p.Material.Name, len(mesh.Positions), len(mesh.Indices))
				}
				if len(mesh.Normals) != len(mesh.Positions) || len(mesh.UVs) != len(mesh.Positions) {
					t.Fatalf("attribute count mismatch in %s", p.Material.Name)
				}
				for i, n := range mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s normal[%d] not unit length: %v (len=%v)", p.Material.Name, i, n, l)
					}
				}
				for i, uv := range mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) {
						t.Fatalf("%s uv[%d] is NaN", p.Material.Name, i)
					}
				}
				for _, idx := range mesh.Indices {
					if int(idx) >= len(mesh.Positions) {
						t.Fatalf("%s index %d out of range %d", p.Material.Name, idx, len(mesh.Positions))
					}
				}

				if p.Material.Name == "arcade_screen" || p.Material.Name == "arcade_marquee" {
					if p.Material.Name == "arcade_screen" {
						sawScreen = true
					} else {
						sawMarquee = true
					}
					if p.Material.Emissive == (math3d.Vec3{}) {
						t.Fatalf("%s should be emissive when Lit=true", p.Material.Name)
					}
					minU, maxU := 1e9, -1e9
					minV, maxV := 1e9, -1e9
					for _, uv := range mesh.UVs {
						u, v := float64(uv.X), float64(uv.Y)
						if u < -1e-5 || u > 1+1e-5 || v < -1e-5 || v > 1+1e-5 {
							t.Fatalf("%s UV out of [0,1]^2: %v", p.Material.Name, uv)
						}
						minU = math.Min(minU, u)
						maxU = math.Max(maxU, u)
						minV = math.Min(minV, v)
						maxV = math.Max(maxV, v)
					}
					if minU > 1e-4 || maxU < 1-1e-4 || minV > 1e-4 || maxV < 1-1e-4 {
						t.Fatalf("%s UV does not span [0,1]^2: u=[%v,%v] v=[%v,%v]", p.Material.Name, minU, maxU, minV, maxV)
					}
				}
			}
			if !sawScreen || !sawMarquee {
				t.Fatalf("missing screen (%v) or marquee (%v) submesh", sawScreen, sawMarquee)
			}
		})
	}
}

func TestMeshArcadePlayersAndLitToggle(t *testing.T) {
	for _, style := range []string{"upright", "candy", "cocktail"} {
		opts1 := DefaultMeshArcadeOptions()
		opts1.Style = style
		opts1.Players = 1
		_, rep1, err := BuildMeshArcade(opts1)
		if err != nil {
			t.Fatalf("%s 1P error: %v", style, err)
		}

		opts2 := DefaultMeshArcadeOptions()
		opts2.Style = style
		opts2.Players = 2
		_, rep2, err := BuildMeshArcade(opts2)
		if err != nil {
			t.Fatalf("%s 2P error: %v", style, err)
		}

		if rep2.Triangles <= rep1.Triangles {
			t.Fatalf("%s: expected 2P tris (%d) > 1P tris (%d)", style, rep2.Triangles, rep1.Triangles)
		}
	}

	optsOff := DefaultMeshArcadeOptions()
	optsOff.Style = "upright"
	optsOff.Lit = false
	builtOff, repOff, err := BuildMeshArcade(optsOff)
	if err != nil {
		t.Fatalf("lit=false error: %v", err)
	}
	if repOff.Lit {
		t.Fatalf("expected repOff.Lit=false")
	}
	for _, p := range builtOff.Drawables[0].Parts {
		if p.Material.Emissive != (math3d.Vec3{}) {
			t.Fatalf("powered-off material %s has non-zero Emissive: %+v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshArcadeDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultMeshArcadeOptions()
	optsA.Style = "upright"
	optsA.Seed = 42
	builtA1, repA1, err := BuildMeshArcade(optsA)
	if err != nil {
		t.Fatalf("run 1 error: %v", err)
	}
	builtA2, repA2, err := BuildMeshArcade(optsA)
	if err != nil {
		t.Fatalf("run 2 error: %v", err)
	}
	if repA1 != repA2 {
		t.Fatalf("non-deterministic reports: %+v vs %+v", repA1, repA2)
	}
	pos1 := builtA1.Drawables[0].Parts[0].Mesh.Positions
	pos2 := builtA2.Drawables[0].Parts[0].Mesh.Positions
	if len(pos1) != len(pos2) {
		t.Fatalf("vertex count mismatch: %d vs %d", len(pos1), len(pos2))
	}
	for i := range pos1 {
		if pos1[i] != pos2[i] {
			t.Fatalf("non-deterministic vertex[%d]: %v vs %v", i, pos1[i], pos2[i])
		}
	}

	optsB := optsA
	optsB.Seed = 999
	_, repB, err := BuildMeshArcade(optsB)
	if err != nil {
		t.Fatalf("seed 999 error: %v", err)
	}
	if repA1.BoundsMax == repB.BoundsMax {
		t.Fatalf("expected different seeds to produce subtle proportion variation: %v vs %v", repA1.BoundsMax, repB.BoundsMax)
	}
}

func TestMeshArcadeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshArcadeOptions)
	}{
		{"bad style", func(o *MeshArcadeOptions) { o.Style = "jukebox" }},
		{"players too low", func(o *MeshArcadeOptions) { o.Players = -1 }},
		{"players too high", func(o *MeshArcadeOptions) { o.Players = 3 }},
		{"bad body color", func(o *MeshArcadeOptions) { o.BodyColor = "not-a-color" }},
		{"bad trim color", func(o *MeshArcadeOptions) { o.TrimColor = "#12345" }},
		{"bad screen color", func(o *MeshArcadeOptions) { o.ScreenColor = "#zzzzzz" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshArcadeOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshArcade(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshArcadeGLB("  ", DefaultMeshArcadeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestMeshArcadeGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"upright", "candy", "cocktail", "pinball", "racing"} {
		out := filepath.Join(dir, style+".glb")
		opts := DefaultMeshArcadeOptions()
		opts.Style = style
		rep, err := WriteMeshArcadeGLB(out, opts)
		if err != nil {
			t.Fatalf("WriteMeshArcadeGLB(%s): %v", style, err)
		}
		if rep.Output != out {
			t.Fatalf("rep.Output = %q, want %q", rep.Output, out)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("gltf.Load(%s): %v", style, err)
		}
		if len(g.Materials) != 6 {
			t.Fatalf("%s: expected 6 materials in GLB, got %d", style, len(g.Materials))
		}
	}
}
