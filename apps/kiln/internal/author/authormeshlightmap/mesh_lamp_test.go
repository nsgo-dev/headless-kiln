package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLampAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		defaultHeight float64
		defaultGlow   string
	}{
		{"streetlamp", 3.5, "#ffcc66"},
		{"torch", 0.6, "#ffcc66"},
		{"lantern", 0.4, "#ffcc66"},
		{"bollard", 1.0, "#fff2d6"},
		{"scifi", 3.5, "#66eeff"},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshLampOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshLamp(opts)
			if err != nil {
				t.Fatalf("BuildMeshLamp(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Height-tc.defaultHeight) > 1e-6 {
				t.Fatalf("height = %v, want %v", rep.Height, tc.defaultHeight)
			}
			if rep.GlowColor != tc.defaultGlow {
				t.Fatalf("glowColor = %q, want %q", rep.GlowColor, tc.defaultGlow)
			}
			if rep.GlowStrength != 2.5 {
				t.Fatalf("glowStrength = %v, want 2.5", rep.GlowStrength)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("submeshes = %d, want 2", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-tc.defaultHeight) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want ~%v", rep.BoundsMax[1], tc.defaultHeight)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 2 {
				t.Fatalf("expected 1 drawable with 2 parts, got %d drawables", len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			if parts[0].Material.Name != "lamp_body" || parts[1].Material.Name != "lamp_glow" {
				t.Fatalf("unexpected material names: %q, %q", parts[0].Material.Name, parts[1].Material.Name)
			}
			em := parts[1].Material.Emissive
			if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
				t.Fatalf("expected positive emissive on lamp_glow, got %+v", em)
			}

			// Verify unit normals, finite UVs, and valid indices on every submesh.
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: len=%v n=%+v", pi, ni, l, n)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through WriteMeshLampGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshLampGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshLampGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(doc.Materials) != 2 {
				t.Fatalf("gltf materials = %d, want 2", len(doc.Materials))
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshLampHeightAndGlowCustomization(t *testing.T) {
	opts := MeshLampOptions{
		Style:        "bollard",
		Height:       2.0,
		BodyColor:    "#112233",
		GlowColor:    "#ff44aa",
		GlowStrength: 4.0,
	}
	built, rep, err := BuildMeshLamp(opts)
	if err != nil {
		t.Fatalf("BuildMeshLamp: %v", err)
	}
	if rep.BoundsMin[1] != 0 {
		t.Fatalf("BoundsMin[1] = %v, want 0", rep.BoundsMin[1])
	}
	if math.Abs(rep.BoundsMax[1]-2.0) > 1e-3 {
		t.Fatalf("BoundsMax[1] = %v, want ~2.0", rep.BoundsMax[1])
	}
	if rep.GlowColor != "#ff44aa" || rep.GlowStrength != 4.0 {
		t.Fatalf("unexpected glow report: %+v", rep)
	}
	em := built.Drawables[0].Parts[1].Material.Emissive
	if em.X <= 1.0 {
		t.Fatalf("expected boosted red emissive > 1.0 at strength 4.0, got %+v", em)
	}

	// GlowStrength = 0 disables emissive.
	opts.GlowStrength = 0
	builtZero, repZero, err := BuildMeshLamp(opts)
	if err != nil {
		t.Fatalf("BuildMeshLamp strength=0: %v", err)
	}
	if repZero.GlowStrength != 0 {
		t.Fatalf("GlowStrength = %v, want 0", repZero.GlowStrength)
	}
	emZero := builtZero.Drawables[0].Parts[1].Material.Emissive
	if emZero.X != 0 || emZero.Y != 0 || emZero.Z != 0 {
		t.Fatalf("expected zero emissive at strength=0, got %+v", emZero)
	}
}

func TestMeshLampDeterministic(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshLampOptions()
	opts.Style = "scifi"
	opts.Height = 2.8

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshLampGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshLampGLB(p2, opts); err != nil {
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

func TestMeshLampInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts MeshLampOptions
	}{
		{"bad style", MeshLampOptions{Style: "chandelier", GlowStrength: 1}},
		{"negative height", MeshLampOptions{Style: "lantern", Height: -1, GlowStrength: 1}},
		{"nan height", MeshLampOptions{Style: "lantern", Height: math.NaN(), GlowStrength: 1}},
		{"inf height", MeshLampOptions{Style: "lantern", Height: math.Inf(1), GlowStrength: 1}},
		{"bad body color", MeshLampOptions{Style: "torch", BodyColor: "gray", GlowStrength: 1}},
		{"bad glow color", MeshLampOptions{Style: "torch", GlowColor: "#12345", GlowStrength: 1}},
		{"negative glow strength", MeshLampOptions{Style: "bollard", GlowStrength: -0.5}},
		{"nan glow strength", MeshLampOptions{Style: "bollard", GlowStrength: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshLamp(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshLampGLB("", DefaultMeshLampOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
