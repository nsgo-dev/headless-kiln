package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshBarricadeAllStyles(t *testing.T) {
	styles := []struct {
		name     string
		minParts int
	}{
		{"sandbag", 2},
		{"jersey", 2},
		{"spikes", 2},
		{"sawhorse", 3},
		{"scifi", 3},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBarricadeOptions()
			opts.Style = tc.name
			opts.Length = 2.4
			opts.Height = 1.1
			opts.Seed = 42

			built, rep, err := BuildMeshBarricade(opts)
			if err != nil {
				t.Fatalf("BuildMeshBarricade(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Parts < tc.minParts || rep.Materials < tc.minParts {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded at Y=0, got BoundsMin[1]=%g", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.85 || rep.BoundsMax[1] > opts.Height*1.25 {
				t.Fatalf("unexpected height bounds: maxY=%g (target=%g)", rep.BoundsMax[1], opts.Height)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanX < opts.Length*0.85 || spanX > opts.Length*1.20 {
				t.Fatalf("unexpected X span: %g (target length=%g)", spanX, opts.Length)
			}

			// Verify outward unit normals, UV counts, and triangle winding consistency.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d: attribute count mismatch pos=%d norm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d: non-unit normal length %g", pi, vi, nLen)
					}
				}
				for vi, uv := range m.UVs {
					if !mbrcIsFinite(float64(uv.X)) || !mbrcIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d: non-finite UV %+v", pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0 := [3]float64{float64(m.Positions[i0].X), float64(m.Positions[i0].Y), float64(m.Positions[i0].Z)}
					p1 := [3]float64{float64(m.Positions[i1].X), float64(m.Positions[i1].Y), float64(m.Positions[i1].Z)}
					p2 := [3]float64{float64(m.Positions[i2].X), float64(m.Positions[i2].Y), float64(m.Positions[i2].Z)}
					fn := mbrcCross3(mbrcSub3(p1, p0), mbrcSub3(p2, p0))
					if mbrcLen3(fn) < 1e-10 {
						continue
					}
					fn = mbrcNorm3Arr(fn)
					vn := [3]float64{
						float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
						float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
						float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
					}
					dot := fn[0]*vn[0] + fn[1]*vn[1] + fn[2]*vn[2]
					if dot <= 0 {
						t.Fatalf("part %d tri %d: inverted winding relative to vertex normals (dot=%g)", pi, ti/3, dot)
					}
				}
			}

			// Verify GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, tc.name+".glb")
			wRep, err := WriteMeshBarricadeGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBarricadeGLB(%s): %v", tc.name, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("expected Output=%q, got %q", outPath, wRep.Output)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minParts {
				t.Fatalf("%s: expected >= %d materials in GLB, got %d", tc.name, tc.minParts, len(g.Materials))
			}
		})
	}
}

func TestMeshBarricadeSciFiTranslucentShield(t *testing.T) {
	opts := DefaultMeshBarricadeOptions()
	opts.Style = "scifi"
	opts.BodyColor = "#222830"
	opts.AccentColor = "#00ffaa"

	built, rep, err := BuildMeshBarricade(opts)
	if err != nil {
		t.Fatalf("BuildMeshBarricade(scifi): %v", err)
	}
	if rep.BodyColor != "#222830" || rep.AccentColor != "#00ffaa" {
		t.Fatalf("unexpected colors in report: %+v", rep)
	}

	foundShield := false
	for _, p := range built.Drawables[0].Parts {
		if p.Material.Name == "barricade_energy_shield" {
			foundShield = true
			if p.Material.AlphaMode != render3d.AlphaBlend {
				t.Fatalf("expected AlphaBlend on energy shield, got %v", p.Material.AlphaMode)
			}
			if p.Material.BaseColor.W >= 0.9 {
				t.Fatalf("expected translucent alpha on energy shield, got %g", p.Material.BaseColor.W)
			}
			if p.Material.Emissive.Y <= 0 {
				t.Fatalf("expected emissive glow on energy shield, got %+v", p.Material.Emissive)
			}
		}
	}
	if !foundShield {
		t.Fatalf("expected barricade_energy_shield part in scifi style")
	}
}

func TestMeshBarricadeCurveArcGeometry(t *testing.T) {
	straightOpts := DefaultMeshBarricadeOptions()
	straightOpts.Style = "jersey"
	straightOpts.Length = 3.0
	straightOpts.Height = 1.1
	straightOpts.Curve = 0

	_, straightRep, err := BuildMeshBarricade(straightOpts)
	if err != nil {
		t.Fatalf("straight jersey: %v", err)
	}

	curvedOpts := straightOpts
	curvedOpts.Curve = 60

	_, curvedRep, err := BuildMeshBarricade(curvedOpts)
	if err != nil {
		t.Fatalf("curved jersey: %v", err)
	}

	if math.Abs(curvedRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("curved barricade must remain grounded at Y=0, got %g", curvedRep.BoundsMin[1])
	}
	// Bending along a 60° arc pulls the wings back toward -Z, increasing total Z depth.
	if curvedRep.BoundsMin[2] >= straightRep.BoundsMin[2]-0.25 {
		t.Fatalf("expected curved BoundsMin[2] (%g) to extend further -Z than straight (%g)", curvedRep.BoundsMin[2], straightRep.BoundsMin[2])
	}
	straightSpanZ := straightRep.BoundsMax[2] - straightRep.BoundsMin[2]
	curvedSpanZ := curvedRep.BoundsMax[2] - curvedRep.BoundsMin[2]
	if curvedSpanZ <= straightSpanZ+0.25 {
		t.Fatalf("expected curved Z span (%g) to exceed straight Z span (%g) by > 0.25m", curvedSpanZ, straightSpanZ)
	}
}

func TestMeshBarricadeDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "s1.glb")
	out2 := filepath.Join(dir, "s2.glb")
	out3 := filepath.Join(dir, "s3.glb")

	opts := DefaultMeshBarricadeOptions()
	opts.Style = "sandbag"
	opts.Curve = 25
	opts.Seed = 123

	if _, err := WriteMeshBarricadeGLB(out1, opts); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if _, err := WriteMeshBarricadeGLB(out2, opts); err != nil {
		t.Fatalf("run 2: %v", err)
	}
	opts.Seed = 999
	if _, err := WriteMeshBarricadeGLB(out3, opts); err != nil {
		t.Fatalf("run 3: %v", err)
	}

	b1, _ := os.ReadFile(out1)
	b2, _ := os.ReadFile(out2)
	b3, _ := os.ReadFile(out3)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB for same options and seed")
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshBarricadeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBarricadeOptions)
	}{
		{"unknown style", func(o *MeshBarricadeOptions) { o.Style = "bunker" }},
		{"zero length", func(o *MeshBarricadeOptions) { o.Length = 0 }},
		{"negative height", func(o *MeshBarricadeOptions) { o.Height = -0.5 }},
		{"nan length", func(o *MeshBarricadeOptions) { o.Length = math.NaN() }},
		{"curve negative", func(o *MeshBarricadeOptions) { o.Curve = -5 }},
		{"curve over 90", func(o *MeshBarricadeOptions) { o.Curve = 95 }},
		{"bad body color", func(o *MeshBarricadeOptions) { o.BodyColor = "xyz" }},
		{"bad accent color", func(o *MeshBarricadeOptions) { o.AccentColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBarricadeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBarricade(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBarricadeGLB("   ", DefaultMeshBarricadeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
