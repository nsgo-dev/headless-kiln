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

func TestMeshPhoneboothAllStyles(t *testing.T) {
	styles := []string{"british", "retro", "japanese", "police", "cyberpunk"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshPhoneboothOptions()
			opts.Style = style
			opts.Height = 2.6

			built, rep, err := BuildMeshPhonebooth(opts)
			if err != nil {
				t.Fatalf("BuildMeshPhonebooth(%s): %v", style, err)
			}

			if rep.Style != style {
				t.Fatalf("style=%q, want %q", rep.Style, style)
			}
			if rep.Submeshes != 4 {
				t.Fatalf("submeshes=%d, want 4", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("not grounded at Y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-2.6) > 1e-4 {
				t.Fatalf("BoundsMax[1]=%v, want 2.6", rep.BoundsMax[1])
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("unexpected drawables/parts structure")
			}

			parts := built.Drawables[0].Parts
			// Verify glass material is translucent AlphaBlend + DoubleSided.
			glassMat := parts[2].Material
			if glassMat.Name != "booth_glass" || glassMat.AlphaMode != render3d.AlphaBlend || !glassMat.DoubleSided || glassMat.BaseColor.W >= 0.9 {
				t.Fatalf("unexpected glass material: %+v", glassMat)
			}
			// Verify glow material is emissive when Lit=true.
			glowMat := parts[3].Material
			if glowMat.Name != "booth_glow" || (glowMat.Emissive.X+glowMat.Emissive.Y+glowMat.Emissive.Z) <= 0 {
				t.Fatalf("expected emissive glow material when lit=true: %+v", glowMat)
			}

			// Verify finite positions, unit normals, clean UVs, and outward winding on all submeshes.
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d (%s) invalid mesh counts", pi, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch", pi)
				}
				for i, p := range m.Positions {
					if !mphbIsFinite(float64(p.X)) || !mphbIsFinite(float64(p.Y)) || !mphbIsFinite(float64(p.Z)) {
						t.Fatalf("part %d non-finite position at %d: %+v", pi, i, p)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d non-unit normal at %d: len=%v", pi, i, nLen)
					}
					uv := m.UVs[i]
					if !mphbIsFinite(float64(uv.X)) || !mphbIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d non-finite UV at %d: %+v", pi, i, uv)
					}
				}
				for i := 0; i < len(m.Indices); i += 3 {
					i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
					if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
						t.Fatalf("part %d index out of range at tri %d", pi, i/3)
					}
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					fn := mphbVecCross(e1, e2)
					n0 := m.Normals[i0]
					vn := [3]float64{float64(n0.X), float64(n0.Y), float64(n0.Z)}
					if mphbVecDot(fn, vn) <= 0 {
						t.Fatalf("part %d tri %d winding disagrees with vertex normal", pi, i/3)
					}
				}
			}

			// GLB write & gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshPhoneboothGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshPhoneboothGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report Output=%q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 4 {
				t.Fatalf("gltf materials=%d, want 4", len(g.Materials))
			}
		})
	}
}

func TestMeshPhoneboothDoorAngleAndLitToggle(t *testing.T) {
	closedOpts := DefaultMeshPhoneboothOptions()
	closedOpts.Style = "british"
	closedOpts.DoorAngle = 0
	closedOpts.Lit = true

	openOpts := closedOpts
	openOpts.DoorAngle = 75
	openOpts.Lit = false

	_, repClosed, err := BuildMeshPhonebooth(closedOpts)
	if err != nil {
		t.Fatalf("BuildMeshPhonebooth closed: %v", err)
	}
	builtOpen, repOpen, err := BuildMeshPhonebooth(openOpts)
	if err != nil {
		t.Fatalf("BuildMeshPhonebooth open: %v", err)
	}

	// Opening the front door outward should extend BoundsMax[2] (+Z) while preserving height and grounding.
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.2 {
		t.Fatalf("expected open door to extend +Z bounds: closed=%v open=%v", repClosed.BoundsMax[2], repOpen.BoundsMax[2])
	}
	if repOpen.BoundsMin[1] != 0 || math.Abs(repOpen.BoundsMax[1]-repClosed.BoundsMax[1]) > 1e-4 {
		t.Fatalf("opening door altered height/grounding: closed=[%v,%v] open=[%v,%v]",
			repClosed.BoundsMin[1], repClosed.BoundsMax[1], repOpen.BoundsMin[1], repOpen.BoundsMax[1])
	}

	// Lit=false should turn off emissive on booth_glow.
	glowMat := builtOpen.Drawables[0].Parts[3].Material
	if glowMat.Emissive.X != 0 || glowMat.Emissive.Y != 0 || glowMat.Emissive.Z != 0 {
		t.Fatalf("expected zero emissive when lit=false, got %+v", glowMat.Emissive)
	}
}

func TestMeshPhoneboothDeterminismAndColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshPhoneboothOptions()
	opts.Style = "cyberpunk"
	opts.DoorAngle = 35
	opts.BodyColor = "#121824"
	opts.GlassColor = "#33aaff"
	opts.GlowColor = "#ff2288"
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	r1, err := WriteMeshPhoneboothGLB(p1, opts)
	if err != nil {
		t.Fatalf("write 1: %v", err)
	}
	r2, err := WriteMeshPhoneboothGLB(p2, opts)
	if err != nil {
		t.Fatalf("write 2: %v", err)
	}
	if r1.BodyColor != "#121824" || r1.GlassColor != "#33aaff" || r1.GlowColor != "#ff2288" {
		t.Fatalf("unexpected canonical colors: %+v", r1)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic counts")
	}
	b1, _ := os.ReadFile(p1)
	b2, _ := os.ReadFile(p2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for same seed")
	}

	// Different seed should still succeed and produce slightly varied geometry.
	opts2 := opts
	opts2.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshPhoneboothGLB(p3, opts2); err != nil {
		t.Fatalf("write 3: %v", err)
	}
	b3, _ := os.ReadFile(p3)
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce distinct variation")
	}
}

func TestMeshPhoneboothValidationErrors(t *testing.T) {
	bad := []MeshPhoneboothOptions{
		{Style: "tardis", Height: 2.4},
		{Style: "british", Height: -1},
		{Style: "british", Height: math.NaN()},
		{Style: "british", Height: 2.4, DoorAngle: -5},
		{Style: "british", Height: 2.4, DoorAngle: 120},
		{Style: "british", Height: 2.4, DoorAngle: math.Inf(1)},
		{Style: "british", Height: 2.4, BodyColor: "red"},
		{Style: "british", Height: 2.4, GlassColor: "#123"},
		{Style: "british", Height: 2.4, GlowColor: "#zzzzzz"},
	}
	for i, opts := range bad {
		if _, _, err := BuildMeshPhonebooth(opts); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
	if _, err := WriteMeshPhoneboothGLB("", DefaultMeshPhoneboothOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
