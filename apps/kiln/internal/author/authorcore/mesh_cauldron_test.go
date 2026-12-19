package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCauldronAllStylesGeometryAndGrounding(t *testing.T) {
	for _, style := range CauldronStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultCauldronOptions()
			opts.Style = style
			built, rep, err := BuildMeshCauldron(opts)
			if err != nil {
				t.Fatalf("BuildMeshCauldron(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if !rep.HasUVs {
				t.Fatalf("expected HasUVs=true for %s", style)
			}
			if !rep.Liquid || !rep.Glow || rep.Bubbles == 0 {
				t.Fatalf("expected liquid+glow+bubbles for %s, got liquid=%v glow=%v bubbles=%d",
					style, rep.Liquid, rep.Glow, rep.Bubbles)
			}
			// Grounded at Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("not grounded at Y=0: minY=%v", rep.Bounds.Min[1])
			}
			if rep.Height <= 0.1 {
				t.Fatalf("unexpected height: %v", rep.Height)
			}

			// Verify finite unit normals, outward winding agreement, and valid indices on every part.
			foundLiquid := false
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if part.Material.Name == "cauldron_liquid" {
						foundLiquid = true
						em := part.Material.Emissive
						if em.X == 0 && em.Y == 0 && em.Z == 0 {
							t.Fatalf("expected non-zero emissive on glowing liquid for %s", style)
						}
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("part %s attribute length mismatch: pos=%d nrm=%d uv=%d",
							part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s vertex %d non-unit normal %+v (len=%v)", part.Material.Name, i, n, l)
						}
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("part %s indices not divisible by 3: %d", part.Material.Name, len(m.Indices))
					}
					for ti := 0; ti < len(m.Indices); ti += 3 {
						i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
						p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
						ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
						vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
						cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
						area2 := math.Sqrt(cx*cx + cy*cy + cz*cz)
						if area2 < 1e-9 {
							continue
						}
						fnx, fny, fnz := cx/area2, cy/area2, cz/area2
						n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
						avgx := float64(n0.X + n1.X + n2.X)
						avgy := float64(n0.Y + n1.Y + n2.Y)
						avgz := float64(n0.Z + n1.Z + n2.Z)
						if fnx*avgx+fny*avgy+fnz*avgz <= 0 {
							t.Fatalf("part %s tri %d winding disagrees with outward vertex normals", part.Material.Name, ti/3)
						}
					}
				}
			}
			if !foundLiquid {
				t.Fatalf("expected cauldron_liquid part for %s", style)
			}
		})
	}
}

func TestMeshCauldronTripodAutoScalesTaller(t *testing.T) {
	witchOpts := DefaultCauldronOptions()
	witchOpts.Style = CauldronStyleWitch
	_, witchRep, err := BuildMeshCauldron(witchOpts)
	if err != nil {
		t.Fatalf("witch: %v", err)
	}

	tripodOpts := DefaultCauldronOptions()
	tripodOpts.Style = CauldronStyleTripod
	_, tripodRep, err := BuildMeshCauldron(tripodOpts)
	if err != nil {
		t.Fatalf("tripod: %v", err)
	}

	if tripodRep.Height <= witchRep.Height*2.0 {
		t.Fatalf("expected tripod height (%v) to auto-scale significantly taller than witch (%v)",
			tripodRep.Height, witchRep.Height)
	}
}

func TestMeshCauldronLiquidAndGlowToggles(t *testing.T) {
	opts := DefaultCauldronOptions()
	opts.Style = CauldronStyleWitch
	opts.Liquid = true
	opts.Glow = false
	builtNoGlow, repNoGlow, err := BuildMeshCauldron(opts)
	if err != nil {
		t.Fatalf("BuildMeshCauldron no-glow: %v", err)
	}
	if !repNoGlow.Liquid || repNoGlow.Glow {
		t.Fatalf("expected liquid=true glow=false, got liquid=%v glow=%v", repNoGlow.Liquid, repNoGlow.Glow)
	}
	for _, d := range builtNoGlow.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "cauldron_liquid" {
				if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
					t.Fatalf("expected zero emissive when Glow=false, got %+v", p.Material.Emissive)
				}
			}
		}
	}

	opts.Liquid = false
	opts.Glow = true
	builtNoLiq, repNoLiq, err := BuildMeshCauldron(opts)
	if err != nil {
		t.Fatalf("BuildMeshCauldron no-liquid: %v", err)
	}
	if repNoLiq.Liquid || repNoLiq.Glow || repNoLiq.Bubbles != 0 {
		t.Fatalf("expected no liquid/glow/bubbles, got %+v", repNoLiq)
	}
	if repNoLiq.Triangles >= repNoGlow.Triangles {
		t.Fatalf("expected fewer triangles without liquid: %d vs %d", repNoLiq.Triangles, repNoGlow.Triangles)
	}
	for _, d := range builtNoLiq.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "cauldron_liquid" {
				t.Fatalf("unexpected cauldron_liquid part when Liquid=false")
			}
		}
	}
}

func TestMeshCauldronDeterminismAndGLBRoundTrip(t *testing.T) {
	opts := DefaultCauldronOptions()
	opts.Style = CauldronStyleAlchemy
	opts.Seed = 42
	opts.BodyColor = "#20242a"
	opts.LiquidColor = "#ff44cc"
	opts.TrimColor = "#d4af37"

	b1, _, err := BuildMeshCauldron(opts)
	if err != nil {
		t.Fatalf("build 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}

	b2, _, err := BuildMeshCauldron(opts)
	if err != nil {
		t.Fatalf("build 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output for identical options and seed")
	}

	// Verify WriteMeshCauldronGLB and gltf.Load round-trip.
	outPath := filepath.Join(t.TempDir(), "cauldron.glb")
	rep, err := WriteMeshCauldronGLB(outPath, opts)
	if err != nil {
		t.Fatalf("WriteMeshCauldronGLB: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written GLB: %v", err)
	}
	if rep.Bytes != len(raw) || len(raw) == 0 {
		t.Fatalf("bytes mismatch: report=%d file=%d", rep.Bytes, len(raw))
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Materials) < 3 {
		t.Fatalf("unexpected gltf doc counts: meshes=%d materials=%d", len(doc.Meshes), len(doc.Materials))
	}
}

func TestMeshCauldronValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*CauldronOptions)
	}{
		{"bad-style", func(o *CauldronOptions) { o.Style = "unknown" }},
		{"neg-radius", func(o *CauldronOptions) { o.Radius = -0.2 }},
		{"tiny-radius", func(o *CauldronOptions) { o.Radius = 0.01 }},
		{"neg-height", func(o *CauldronOptions) { o.Height = -1 }},
		{"low-segments", func(o *CauldronOptions) { o.Segments = 3 }},
		{"high-segments", func(o *CauldronOptions) { o.Segments = 200 }},
		{"bad-body-color", func(o *CauldronOptions) { o.BodyColor = "#zzzzzz" }},
		{"bad-liquid-color", func(o *CauldronOptions) { o.LiquidColor = "123" }},
		{"bad-trim-color", func(o *CauldronOptions) { o.TrimColor = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultCauldronOptions()
			tc.mod(&o)
			if _, _, err := BuildMeshCauldron(o); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}
}
