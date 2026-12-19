package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mptnTestSignedVolume(pos []math3d.Vec3, idx []uint32) float64 {
	var vol6 float64
	for i := 0; i+2 < len(idx); i += 3 {
		a := pos[idx[i]]
		b := pos[idx[i+1]]
		c := pos[idx[i+2]]
		// dot(a, cross(b, c))
		cx := float64(b.Y)*float64(c.Z) - float64(b.Z)*float64(c.Y)
		cy := float64(b.Z)*float64(c.X) - float64(b.X)*float64(c.Z)
		cz := float64(b.X)*float64(c.Y) - float64(b.Y)*float64(c.X)
		vol6 += float64(a.X)*cx + float64(a.Y)*cy + float64(a.Z)*cz
	}
	return vol6 / 6.0
}

func mptnTestVerifyParts(t *testing.T, style string, parts []scenemodel.Part) {
	t.Helper()
	for _, p := range parts {
		name := p.Material.Name
		mesh := p.Mesh
		if len(mesh.Positions) == 0 || len(mesh.Indices) == 0 || len(mesh.Indices)%3 != 0 {
			t.Fatalf("%s/%s: invalid geometry pos=%d idx=%d", style, name, len(mesh.Positions), len(mesh.Indices))
		}
		if len(mesh.Positions) != len(mesh.Normals) || len(mesh.Positions) != len(mesh.UVs) {
			t.Fatalf("%s/%s: attribute mismatch pos=%d nrm=%d uv=%d", style, name, len(mesh.Positions), len(mesh.Normals), len(mesh.UVs))
		}
		for i, pos := range mesh.Positions {
			if !mptnIsFinite(float64(pos.X)) || !mptnIsFinite(float64(pos.Y)) || !mptnIsFinite(float64(pos.Z)) {
				t.Fatalf("%s/%s: non-finite position at %d: %+v", style, name, i, pos)
			}
		}
		for i, n := range mesh.Normals {
			if !mptnIsFinite(float64(n.X)) || !mptnIsFinite(float64(n.Y)) || !mptnIsFinite(float64(n.Z)) {
				t.Fatalf("%s/%s: non-finite normal at %d: %+v", style, name, i, n)
			}
			l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
			if math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, name, i, l, n)
			}
		}
		for i, u := range mesh.UVs {
			if !mptnIsFinite(float64(u.X)) || !mptnIsFinite(float64(u.Y)) {
				t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, name, i, u)
			}
		}
		for i := 0; i < len(mesh.Indices); i += 3 {
			i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
			if int(i0) >= len(mesh.Positions) || int(i1) >= len(mesh.Positions) || int(i2) >= len(mesh.Positions) {
				t.Fatalf("%s/%s: index out of range at tri %d", style, name, i/3)
			}
			a, b, c := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
			fn := mptnCross3(mptnSub3(b, a), mptnSub3(c, a))
			fl := math.Sqrt(float64(fn.X)*float64(fn.X) + float64(fn.Y)*float64(fn.Y) + float64(fn.Z)*float64(fn.Z))
			if fl < 1e-10 {
				continue
			}
			avgN := math3d.Vec3{
				X: mesh.Normals[i0].X + mesh.Normals[i1].X + mesh.Normals[i2].X,
				Y: mesh.Normals[i0].Y + mesh.Normals[i1].Y + mesh.Normals[i2].Y,
				Z: mesh.Normals[i0].Z + mesh.Normals[i1].Z + mesh.Normals[i2].Z,
			}
			dot := float64(fn.X)*float64(avgN.X) + float64(fn.Y)*float64(avgN.Y) + float64(fn.Z)*float64(avgN.Z)
			if dot < -1e-6 {
				t.Fatalf("%s/%s: inverted winding on tri %d (dot=%v)", style, name, i/3, dot)
			}
		}
		vol := mptnTestSignedVolume(mesh.Positions, mesh.Indices)
		if vol <= 0 {
			t.Fatalf("%s/%s: expected positive outward signed volume, got %v", style, name, vol)
		}
	}
}

func TestMeshPotionAllStyles(t *testing.T) {
	styles := []struct {
		name        string
		wantSubmesh int
		expectMetal bool
	}{
		{"round", 3, false},
		{"conical", 3, false},
		{"vial", 4, true},
		{"square", 4, true},
		{"elixir", 4, true},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPotionOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshPotion(opts)
			if err != nil {
				t.Fatalf("BuildMeshPotion(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("Style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Submeshes != tc.wantSubmesh {
				t.Fatalf("%s: Submeshes = %d, want %d", tc.name, rep.Submeshes, tc.wantSubmesh)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: BoundsMin[1] = %v, want 0 (grounded)", tc.name, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-4 {
				t.Fatalf("%s: BoundsMax[1] = %v, want %v", tc.name, rep.BoundsMax[1], opts.Height)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("%s: expected 1 drawable, got %d", tc.name, len(built.Drawables))
			}
			parts := built.Drawables[0].Parts
			mptnTestVerifyParts(t, tc.name, parts)

			hasGlass, hasLiquid, hasCork, hasMetal := false, false, false, false
			for _, p := range parts {
				switch p.Material.Name {
				case "glass":
					hasGlass = true
					if p.Material.AlphaMode != render3d.AlphaBlend {
						t.Fatalf("%s: glass AlphaMode = %v, want AlphaBlend", tc.name, p.Material.AlphaMode)
					}
					if p.Material.BaseColor.W >= 0.9 {
						t.Fatalf("%s: glass alpha = %v, want translucent (< 0.9)", tc.name, p.Material.BaseColor.W)
					}
				case "liquid":
					hasLiquid = true
					em := p.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Fatalf("%s: expected glowing liquid emissive > 0", tc.name)
					}
				case "cork":
					hasCork = true
				case "metal":
					hasMetal = true
					if p.Material.Metallic < 0.5 {
						t.Fatalf("%s: metal metallic = %v, want >= 0.5", tc.name, p.Material.Metallic)
					}
				}
			}
			if !hasGlass || !hasLiquid || !hasCork {
				t.Fatalf("%s: missing expected submesh glass=%t liquid=%t cork=%t", tc.name, hasGlass, hasLiquid, hasCork)
			}
			if hasMetal != tc.expectMetal {
				t.Fatalf("%s: hasMetal = %t, want %t", tc.name, hasMetal, tc.expectMetal)
			}
		})
	}
}

func TestMeshPotionFillLevels(t *testing.T) {
	emptyOpts := DefaultMeshPotionOptions()
	emptyOpts.Style = "round"
	emptyOpts.Fill = 0
	emptyBuilt, emptyRep, err := BuildMeshPotion(emptyOpts)
	if err != nil {
		t.Fatalf("empty BuildMeshPotion failed: %v", err)
	}
	if emptyRep.Submeshes != 2 {
		t.Fatalf("fill=0 submeshes = %d, want 2 (glass + cork)", emptyRep.Submeshes)
	}
	for _, p := range emptyBuilt.Drawables[0].Parts {
		if p.Material.Name == "liquid" {
			t.Fatalf("fill=0 should not produce a liquid submesh")
		}
	}

	lowOpts := DefaultMeshPotionOptions()
	lowOpts.Style = "round"
	lowOpts.Fill = 0.25
	lowBuilt, _, err := BuildMeshPotion(lowOpts)
	if err != nil {
		t.Fatalf("low fill BuildMeshPotion failed: %v", err)
	}

	highOpts := DefaultMeshPotionOptions()
	highOpts.Style = "round"
	highOpts.Fill = 0.80
	highBuilt, highRep, err := BuildMeshPotion(highOpts)
	if err != nil {
		t.Fatalf("high fill BuildMeshPotion failed: %v", err)
	}
	if highRep.Submeshes != 3 {
		t.Fatalf("fill=0.8 submeshes = %d, want 3", highRep.Submeshes)
	}
	if highRep.Triangles <= emptyRep.Triangles {
		t.Fatalf("fill=0.8 tris (%d) should exceed fill=0 tris (%d)", highRep.Triangles, emptyRep.Triangles)
	}

	maxY := func(b *scenemodel.Built) float32 {
		var hi float32 = -1
		for _, p := range b.Drawables[0].Parts {
			if p.Material.Name == "liquid" {
				for _, v := range p.Mesh.Positions {
					if v.Y > hi {
						hi = v.Y
					}
				}
			}
		}
		return hi
	}
	lowY := maxY(lowBuilt)
	highY := maxY(highBuilt)
	if highY <= lowY {
		t.Fatalf("expected fill=0.8 liquid top (%v) > fill=0.25 liquid top (%v)", highY, lowY)
	}
}

func TestMeshPotionGlowAndCorkToggles(t *testing.T) {
	opts := DefaultMeshPotionOptions()
	opts.Style = "conical"
	opts.Glow = false
	opts.Cork = false
	built, rep, err := BuildMeshPotion(opts)
	if err != nil {
		t.Fatalf("BuildMeshPotion failed: %v", err)
	}
	if rep.Submeshes != 2 {
		t.Fatalf("cork=false submeshes = %d, want 2 (liquid + glass)", rep.Submeshes)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("cork=false BoundsMin[1] = %v, want 0", rep.BoundsMin[1])
	}
	if rep.BoundsMax[1] >= opts.Height {
		t.Fatalf("cork=false BoundsMax[1] = %v, expected < %v without stopper", rep.BoundsMax[1], opts.Height)
	}
	for _, p := range built.Drawables[0].Parts {
		if p.Material.Name == "cork" {
			t.Fatalf("cork=false should not produce cork submesh")
		}
		if p.Material.Name == "liquid" {
			if p.Material.Emissive != (math3d.Vec3{}) {
				t.Fatalf("glow=false should produce zero emissive, got %+v", p.Material.Emissive)
			}
		}
	}
}

func TestMeshPotionDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "potion1.glb")
	out2 := filepath.Join(dir, "potion2.glb")
	out3 := filepath.Join(dir, "potion3.glb")

	opts := DefaultMeshPotionOptions()
	opts.Style = "elixir"
	opts.Seed = 77
	rep1, err := WriteMeshPotionGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshPotionGLB 1 failed: %v", err)
	}
	rep2, err := WriteMeshPotionGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshPotionGLB 2 failed: %v", err)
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
		t.Fatalf("identical seed produced non-identical GLBs (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("report mismatch for identical seed: %+v vs %+v", rep1, rep2)
	}

	// Different seed produces distinct GLB.
	opts.Seed = 12345
	if _, err := WriteMeshPotionGLB(out3, opts); err != nil {
		t.Fatalf("WriteMeshPotionGLB 3 failed: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read out3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLBs")
	}

	// gltf.Load round-trip check.
	gdoc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 4 {
		t.Fatalf("expected 4 materials in elixir GLB, got %d", len(gdoc.Materials))
	}
	if len(gdoc.Meshes) == 0 {
		t.Fatalf("expected non-empty meshes in elixir GLB")
	}
}

func TestMeshPotionValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPotionOptions)
	}{
		{"unknown style", func(o *MeshPotionOptions) { o.Style = "cauldron" }},
		{"zero height", func(o *MeshPotionOptions) { o.Height = 0 }},
		{"negative height", func(o *MeshPotionOptions) { o.Height = -0.2 }},
		{"nan height", func(o *MeshPotionOptions) { o.Height = math.NaN() }},
		{"negative fill", func(o *MeshPotionOptions) { o.Fill = -0.1 }},
		{"fill over 1", func(o *MeshPotionOptions) { o.Fill = 1.2 }},
		{"bad liquid color", func(o *MeshPotionOptions) { o.LiquidColor = "red" }},
		{"bad glass color", func(o *MeshPotionOptions) { o.GlassColor = "#12345" }},
		{"bad cork color", func(o *MeshPotionOptions) { o.CorkColor = "#zzzzzz" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPotionOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPotion(opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPotionGLB("", DefaultMeshPotionOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}
