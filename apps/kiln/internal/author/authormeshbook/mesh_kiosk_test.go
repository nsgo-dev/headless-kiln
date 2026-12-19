package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshKioskAllStyles(t *testing.T) {
	styles := []string{"yatai", "newsstand", "ticket", "foodcart", "cyberpunk"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshKioskOptions()
			opts.Style = style
			opts.Stools = style == "yatai" || style == "cyberpunk"

			built, rep, err := BuildMeshKiosk(opts)
			if err != nil {
				t.Fatalf("BuildMeshKiosk(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("%s geometry too sparse: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 3 {
				t.Fatalf("%s expected multi-material submeshes (>=3), got %d", style, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s with Lit=true must have emissive material", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s must be grounded at Y=0, got BoundsMin[1]=%v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < rep.Height*0.85 {
				t.Fatalf("%s height too short: BoundsMax[1]=%v, target height=%v", style, rep.BoundsMax[1], rep.Height)
			}

			// Verify unit normals, finite positions, and valid UVs on every submesh.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s/%s mismatched attribute lengths", style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s/%s indices not multiple of 3", style, part.Material.Name)
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s/%s normal[%d] not unit length: %v (len=%v)", style, part.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							uv.X < -1e-4 || uv.X > 1.0+1e-4 || uv.Y < -1e-4 || uv.Y > 1.0+1e-4 {
							t.Fatalf("%s/%s uv[%d] out of [0,1]^2: %v", style, part.Material.Name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s/%s index %d out of range %d", style, part.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}

			// GLB round-trip via gltf.Load.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			wrep, err := WriteMeshKioskGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshKioskGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != rep.Submeshes {
				t.Fatalf("%s glb mismatch: meshes=%d materials=%d want=%d", style, len(doc.Meshes), len(doc.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshKioskLitToggle(t *testing.T) {
	litOpts := DefaultMeshKioskOptions()
	litOpts.Style = "cyberpunk"
	litOpts.Lit = true
	_, litRep, err := BuildMeshKiosk(litOpts)
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	if !litRep.HasEmissive || !litRep.Lit {
		t.Fatalf("expected lit emissive report, got %+v", litRep)
	}

	unlitOpts := litOpts
	unlitOpts.Lit = false
	builtUnlit, unlitRep, err := BuildMeshKiosk(unlitOpts)
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.HasEmissive || unlitRep.Lit {
		t.Fatalf("expected unlit non-emissive report, got %+v", unlitRep)
	}
	for _, d := range builtUnlit.Drawables {
		for _, part := range d.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("unlit material %s still has emissive %v", part.Material.Name, e)
			}
		}
	}
}

func TestMeshKioskStoolsToggle(t *testing.T) {
	noStools := DefaultMeshKioskOptions()
	noStools.Style = "yatai"
	noStools.Stools = false
	_, repNo, err := BuildMeshKiosk(noStools)
	if err != nil {
		t.Fatalf("no-stools build: %v", err)
	}

	withStools := noStools
	withStools.Stools = true
	_, repYes, err := BuildMeshKiosk(withStools)
	if err != nil {
		t.Fatalf("with-stools build: %v", err)
	}
	if repYes.Triangles <= repNo.Triangles {
		t.Fatalf("expected stools to add triangles: with=%d without=%d", repYes.Triangles, repNo.Triangles)
	}
	if repYes.BoundsMax[2] <= repNo.BoundsMax[2] {
		t.Fatalf("expected stools to extend front +Z bounds: with=%v without=%v", repYes.BoundsMax[2], repNo.BoundsMax[2])
	}
	if math.Abs(repYes.BoundsMin[1]) > 1e-4 {
		t.Fatalf("stools must stay grounded at Y=0, got %v", repYes.BoundsMin[1])
	}
}

func TestMeshKioskTicketMarqueeUV(t *testing.T) {
	opts := DefaultMeshKioskOptions()
	opts.Style = "ticket"
	opts.Stools = false
	built, _, err := BuildMeshKiosk(opts)
	if err != nil {
		t.Fatalf("ticket build: %v", err)
	}
	foundFullUV := false
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			if part.Material.Name != "glow" {
				continue
			}
			var has00, has10, has11, has01 bool
			for _, uv := range part.Mesh.UVs {
				if uv.X == 0 && uv.Y == 0 {
					has00 = true
				}
				if uv.X == 1 && uv.Y == 0 {
					has10 = true
				}
				if uv.X == 1 && uv.Y == 1 {
					has11 = true
				}
				if uv.X == 0 && uv.Y == 1 {
					has01 = true
				}
			}
			if has00 && has10 && has11 && has01 {
				foundFullUV = true
			}
		}
	}
	if !foundFullUV {
		t.Fatalf("ticket marquee glow panel missing full [0,1]^2 UV corners")
	}
}

func TestMeshKioskDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshKioskOptions{
		Style:       "newsstand",
		Width:       2.5,
		Depth:       2.5,
		Height:      3.4,
		Lit:         true,
		Stools:      true,
		BodyColor:   "#1f4d36",
		AwningColor: "#2b382f",
		GlowColor:   "#ffe3a1",
	}
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshKioskGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshKioskGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshKioskValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshKioskOptions
	}{
		{"unknown style", MeshKioskOptions{Style: "igloo"}},
		{"negative width", MeshKioskOptions{Width: -1}},
		{"tiny width", MeshKioskOptions{Width: 0.2}},
		{"huge width", MeshKioskOptions{Width: 20}},
		{"nan depth", MeshKioskOptions{Depth: math.NaN()}},
		{"inf height", MeshKioskOptions{Height: math.Inf(1)}},
		{"tiny height", MeshKioskOptions{Height: 0.5}},
		{"bad body color", MeshKioskOptions{BodyColor: "red"}},
		{"bad awning color", MeshKioskOptions{AwningColor: "#12345"}},
		{"bad glow color", MeshKioskOptions{GlowColor: "#gggggg"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshKiosk(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshKioskGLB("", DefaultMeshKioskOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
