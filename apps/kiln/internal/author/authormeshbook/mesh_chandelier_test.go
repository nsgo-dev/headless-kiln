package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mchdTestVerifyBuilt(t *testing.T, label string, built *scenemodel.Built, rep MeshChandelierReport) {
	t.Helper()
	if rep.Vertices == 0 || rep.Triangles == 0 {
		t.Fatalf("%s: empty mesh verts=%d tris=%d", label, rep.Vertices, rep.Triangles)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
		t.Fatalf("%s: unexpected drawables/parts layout: drawables=%d submeshes=%d", label, len(built.Drawables), rep.Submeshes)
	}

	hasEmissive := false
	for _, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("%s/%s: empty part mesh", label, part.Material.Name)
		}
		if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
			t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uv=%d",
				label, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("%s/%s: index count %d not divisible by 3", label, part.Material.Name, len(m.Indices))
		}
		for i, n := range m.Normals {
			if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
				t.Fatalf("%s/%s: NaN normal at %d: %+v", label, part.Material.Name, i, n)
			}
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", label, part.Material.Name, i, l, n)
			}
		}
		for i, u := range m.UVs {
			if math.IsNaN(float64(u.X)) || math.IsNaN(float64(u.Y)) {
				t.Fatalf("%s/%s: NaN UV at %d: %+v", label, part.Material.Name, i, u)
			}
		}
		// Check index bounds and winding agreement with vertex normals.
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("%s/%s: triangle %d index out of range (%d,%d,%d >= %d)",
					label, part.Material.Name, ti/3, i0, i1, i2, len(m.Positions))
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := mchdVecSub(p1, p0)
			e2 := mchdVecSub(p2, p0)
			fn := mchdVecCross(e1, e2)
			if mchdVecLen(fn) < 1e-10 {
				continue
			}
			avgN := math3d.Vec3{
				X: m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X,
				Y: m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y,
				Z: m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z,
			}
			if mchdVecDot(fn, avgN) <= 0 {
				t.Fatalf("%s/%s: inverted winding on tri %d (dot=%v)", label, part.Material.Name, ti/3, mchdVecDot(fn, avgN))
			}
		}

		em := part.Material.Emissive
		if em.X > 0 || em.Y > 0 || em.Z > 0 {
			hasEmissive = true
		}
	}

	if rep.Lit && !hasEmissive {
		t.Fatalf("%s: expected emissive material when lit=true", label)
	}
	if !rep.Lit && hasEmissive {
		t.Fatalf("%s: unexpected emissive material when lit=false", label)
	}
}

func TestMeshChandelierAllStyles(t *testing.T) {
	styles := []string{"wheel", "gothic", "crystal", "candelabra", "industrial"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshChandelierOptions()
			opts.Style = style
			built, rep, err := BuildMeshChandelier(opts)
			if err != nil {
				t.Fatalf("BuildMeshChandelier(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			mchdTestVerifyBuilt(t, style, built, rep)

			if style == "candelabra" {
				if math.Abs(rep.BoundsMin[1]) > 1e-5 {
					t.Fatalf("candelabra must be grounded at Y=0, got BoundsMin[1]=%v", rep.BoundsMin[1])
				}
				if rep.BoundsMax[1] <= 0.5 {
					t.Fatalf("candelabra expected positive height, got BoundsMax[1]=%v", rep.BoundsMax[1])
				}
			} else {
				if math.Abs(rep.BoundsMax[1]) > 1e-5 {
					t.Fatalf("%s ceiling mount must be flush at Y=0, got BoundsMax[1]=%v", style, rep.BoundsMax[1])
				}
				if rep.BoundsMin[1] >= -0.5 {
					t.Fatalf("%s expected hanging fixture below Y=0, got BoundsMin[1]=%v", style, rep.BoundsMin[1])
				}
			}
		})
	}
}

func TestMeshChandelierLightsTiersAndLit(t *testing.T) {
	// Lights scaling on wheel.
	var prevTris int
	for _, lights := range []int{4, 8, 16} {
		opts := DefaultMeshChandelierOptions()
		opts.Style = "wheel"
		opts.Lights = lights
		built, rep, err := BuildMeshChandelier(opts)
		if err != nil {
			t.Fatalf("wheel lights=%d failed: %v", lights, err)
		}
		mchdTestVerifyBuilt(t, "wheel-lights", built, rep)
		if rep.Triangles <= prevTris {
			t.Fatalf("lights=%d tris=%d expected > prev=%d", lights, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}

	// Multi-tier scaling on gothic and crystal.
	for _, style := range []string{"gothic", "crystal"} {
		prevTierTris := 0
		for _, tiers := range []int{1, 2, 3} {
			opts := DefaultMeshChandelierOptions()
			opts.Style = style
			opts.Tiers = tiers
			built, rep, err := BuildMeshChandelier(opts)
			if err != nil {
				t.Fatalf("%s tiers=%d failed: %v", style, tiers, err)
			}
			mchdTestVerifyBuilt(t, style+"-tiers", built, rep)
			if rep.Triangles <= prevTierTris {
				t.Fatalf("%s tiers=%d tris=%d expected > prev=%d", style, tiers, rep.Triangles, prevTierTris)
			}
			prevTierTris = rep.Triangles
		}
	}

	// Lit vs unlit across all styles.
	for _, style := range []string{"wheel", "gothic", "crystal", "candelabra", "industrial"} {
		litOpts := DefaultMeshChandelierOptions()
		litOpts.Style = style
		litOpts.Lit = true
		litBuilt, litRep, err := BuildMeshChandelier(litOpts)
		if err != nil {
			t.Fatalf("%s lit=true failed: %v", style, err)
		}
		mchdTestVerifyBuilt(t, style+"-lit", litBuilt, litRep)

		unlitOpts := litOpts
		unlitOpts.Lit = false
		unlitBuilt, unlitRep, err := BuildMeshChandelier(unlitOpts)
		if err != nil {
			t.Fatalf("%s lit=false failed: %v", style, err)
		}
		mchdTestVerifyBuilt(t, style+"-unlit", unlitBuilt, unlitRep)

		if unlitRep.Submeshes != litRep.Submeshes-1 {
			t.Fatalf("%s: unlit submeshes=%d, want lit-1 (%d)", style, unlitRep.Submeshes, litRep.Submeshes-1)
		}
		if unlitRep.Triangles >= litRep.Triangles {
			t.Fatalf("%s: unlit tris=%d expected < lit tris=%d", style, unlitRep.Triangles, litRep.Triangles)
		}
	}
}

func TestMeshChandelierDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := DefaultMeshChandelierOptions()
	opts.Style = "crystal"
	opts.Tiers = 2
	opts.Lights = 10
	opts.Seed = 42
	opts.FrameColor = "#c0a050"
	opts.CandleColor = "#fff6e5"
	opts.GlowColor = "#ffaa33"

	repA, err := WriteMeshChandelierGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshChandelierGLB A: %v", err)
	}
	repB, err := WriteMeshChandelierGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshChandelierGLB B: %v", err)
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
		t.Fatalf("same seed produced different GLB bytes")
	}

	// Different seed should vary candle heights -> different GLB bytes.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshChandelierGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshChandelierGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}

	// gltf.Load round-trip check.
	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Materials) != repA.Submeshes {
		t.Fatalf("GLB materials=%d, want %d", len(doc.Materials), repA.Submeshes)
	}
}

func TestMeshChandelierValidationErrors(t *testing.T) {
	base := DefaultMeshChandelierOptions()

	cases := []struct {
		name string
		mod  func(*MeshChandelierOptions)
	}{
		{"unknown style", func(o *MeshChandelierOptions) { o.Style = "victorian" }},
		{"zero radius", func(o *MeshChandelierOptions) { o.Radius = 0 }},
		{"nan radius", func(o *MeshChandelierOptions) { o.Radius = math.NaN() }},
		{"negative drop", func(o *MeshChandelierOptions) { o.Drop = -1.0 }},
		{"inf drop", func(o *MeshChandelierOptions) { o.Drop = math.Inf(1) }},
		{"lights too low", func(o *MeshChandelierOptions) { o.Lights = 3 }},
		{"lights too high", func(o *MeshChandelierOptions) { o.Lights = 17 }},
		{"tiers too low", func(o *MeshChandelierOptions) { o.Tiers = 0 }},
		{"tiers too high", func(o *MeshChandelierOptions) { o.Tiers = 4 }},
		{"bad frame color", func(o *MeshChandelierOptions) { o.FrameColor = "wood" }},
		{"bad candle color", func(o *MeshChandelierOptions) { o.CandleColor = "#12345" }},
		{"bad glow color", func(o *MeshChandelierOptions) { o.GlowColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mod(&o)
			if _, _, err := BuildMeshChandelier(o); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshChandelierGLB("", base); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}
