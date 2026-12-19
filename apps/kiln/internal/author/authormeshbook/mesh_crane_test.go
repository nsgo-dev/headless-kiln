package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mcrnAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatal("expected non-empty built scene")
	}
	for di, d := range built.Drawables {
		if len(d.Parts) == 0 {
			t.Fatalf("drawable %d has no parts", di)
		}
		for pi, p := range d.Parts {
			m := p.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 || len(m.Indices) == 0 {
				t.Fatalf("drawable %d part %d (%s) has empty mesh", di, pi, p.Material.Name)
			}
			if len(m.Normals) != nVerts {
				t.Fatalf("drawable %d part %d normals=%d != positions=%d", di, pi, len(m.Normals), nVerts)
			}
			if len(m.UVs) != nVerts {
				t.Fatalf("drawable %d part %d uvs=%d != positions=%d", di, pi, len(m.UVs), nVerts)
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("drawable %d part %d indices=%d not divisible by 3", di, pi, len(m.Indices))
			}
			for i, v := range m.Positions {
				if !mcrnIsFinite(float64(v.X)) || !mcrnIsFinite(float64(v.Y)) || !mcrnIsFinite(float64(v.Z)) {
					t.Fatalf("non-finite position at vertex %d: %+v", i, v)
				}
			}
			for i, n := range m.Normals {
				if !mcrnIsFinite(float64(n.X)) || !mcrnIsFinite(float64(n.Y)) || !mcrnIsFinite(float64(n.Z)) {
					t.Fatalf("non-finite normal at vertex %d: %+v", i, n)
				}
				length := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(length-1.0) > 1e-3 {
					t.Fatalf("non-unit normal at vertex %d: %+v (len=%g)", i, n, length)
				}
			}
			for i, uv := range m.UVs {
				if !mcrnIsFinite(float64(uv.X)) || !mcrnIsFinite(float64(uv.Y)) {
					t.Fatalf("non-finite UV at vertex %d: %+v", i, uv)
				}
			}
			for ti := 0; ti < len(m.Indices); ti += 3 {
				i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
				if int(i0) >= nVerts || int(i1) >= nVerts || int(i2) >= nVerts {
					t.Fatalf("triangle %d index out of range [0, %d): %d,%d,%d", ti/3, nVerts, i0, i1, i2)
				}
				p0 := mcrnV(float64(m.Positions[i0].X), float64(m.Positions[i0].Y), float64(m.Positions[i0].Z))
				p1 := mcrnV(float64(m.Positions[i1].X), float64(m.Positions[i1].Y), float64(m.Positions[i1].Z))
				p2 := mcrnV(float64(m.Positions[i2].X), float64(m.Positions[i2].Y), float64(m.Positions[i2].Z))
				gNorm := mcrnCross(mcrnSub(p1, p0), mcrnSub(p2, p0))
				if mcrnLen(gNorm) < 1e-10 {
					continue
				}
				avgN := mcrnV(
					float64(m.Normals[i0].X+m.Normals[i1].X+m.Normals[i2].X),
					float64(m.Normals[i0].Y+m.Normals[i1].Y+m.Normals[i2].Y),
					float64(m.Normals[i0].Z+m.Normals[i1].Z+m.Normals[i2].Z),
				)
				if mcrnDot(gNorm, avgN) <= 0 {
					t.Fatalf("part %s triangle %d has inward-facing winding (dot=%g)", p.Material.Name, ti/3, mcrnDot(gNorm, avgN))
				}
			}
		}
	}
}

func TestMeshCraneAllStylesGrounded(t *testing.T) {
	wantDefaults := map[string][2]float64{
		"tower":   {12.0, 10.0},
		"harbor":  {5.5, 4.0},
		"gantry":  {5.5, 6.0},
		"jib":     {3.5, 3.5},
		"derrick": {5.5, 6.5},
	}

	for style, def := range wantDefaults {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCraneOptions()
			opts.Style = style

			built, rep, err := BuildMeshCrane(opts)
			if err != nil {
				t.Fatalf("BuildMeshCrane(%s): %v", style, err)
			}
			mcrnAssertValidBuilt(t, built)

			if rep.Style != style {
				t.Fatalf("Style=%q, want %q", rep.Style, style)
			}
			if math.Abs(rep.Height-def[0]) > 1e-6 {
				t.Fatalf("%s default Height=%g, want %g", style, rep.Height, def[0])
			}
			if math.Abs(rep.Reach-def[1]) > 1e-6 {
				t.Fatalf("%s default Reach=%g, want %g", style, rep.Reach, def[1])
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("%s expected non-zero geometry: %+v", style, rep)
			}
			if rep.Materials != 3 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("%s expected 3 material parts, got %d", style, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s BoundsMin[1]=%g, want ~0 (grounded)", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < def[0]*0.95 {
				t.Fatalf("%s BoundsMax[1]=%g, expected >= %g", style, rep.BoundsMax[1], def[0]*0.95)
			}
		})
	}
}

func TestMeshCraneYawAndHookDrop(t *testing.T) {
	for _, style := range []string{"tower", "harbor", "gantry", "jib", "derrick"} {
		t.Run(style, func(t *testing.T) {
			o0 := DefaultMeshCraneOptions()
			o0.Style = style
			o0.Yaw = 0
			b0, r0, err := BuildMeshCrane(o0)
			if err != nil {
				t.Fatalf("yaw=0: %v", err)
			}

			o90 := o0
			o90.Yaw = 90
			b90, r90, err := BuildMeshCrane(o90)
			if err != nil {
				t.Fatalf("yaw=90: %v", err)
			}
			mcrnAssertValidBuilt(t, b90)
			if r90.Yaw != 90 {
				t.Fatalf("report Yaw=%g, want 90", r90.Yaw)
			}

			// Verify slewed vertices differ from yaw=0.
			changed := false
			for pi := range b0.Drawables[0].Parts {
				p0 := b0.Drawables[0].Parts[pi].Mesh.Positions
				p9 := b90.Drawables[0].Parts[pi].Mesh.Positions
				for i := range p0 {
					if math.Abs(float64(p0[i].X-p9[i].X)) > 1e-3 || math.Abs(float64(p0[i].Z-p9[i].Z)) > 1e-3 {
						changed = true
						break
					}
				}
			}
			if !changed {
				t.Fatalf("%s: -yaw 90 did not rotate any geometry", style)
			}
			if math.Abs(r0.BoundsMin[1]) > 1e-5 || math.Abs(r90.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: yaw broke grounding (%g vs %g)", style, r0.BoundsMin[1], r90.BoundsMin[1])
			}

			// Extreme hook-drop should still stay grounded at Y >= 0.
			oDrop := o0
			oDrop.HookDrop = 50.0
			bDrop, rDrop, err := BuildMeshCrane(oDrop)
			if err != nil {
				t.Fatalf("large hook-drop: %v", err)
			}
			mcrnAssertValidBuilt(t, bDrop)
			if rDrop.BoundsMin[1] < -1e-5 {
				t.Fatalf("%s: large hook-drop penetrated ground plane: BoundsMin[1]=%g", style, rDrop.BoundsMin[1])
			}
		})
	}
}

func TestMeshCraneDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "crane1.glb")
	out2 := filepath.Join(dir, "crane2.glb")

	opts := DefaultMeshCraneOptions()
	opts.Style = "tower"
	opts.Height = 14.0
	opts.Reach = 11.0
	opts.Yaw = 35.0
	opts.HookDrop = 3.2
	opts.FrameColor = "#e5a010"
	opts.AccentColor = "#7e8082"
	opts.Seed = 42

	rep1, err := WriteMeshCraneGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshCraneGLB 1: %v", err)
	}
	rep2, err := WriteMeshCraneGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshCraneGLB 2: %v", err)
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.Triangles != rep2.Triangles || rep1.Vertices != rep2.Vertices {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(doc.Materials))
	}
	if len(doc.Meshes) == 0 {
		t.Fatal("expected at least 1 mesh in GLB")
	}

	// Different seed produces valid output with slightly different trolley placement.
	optsSeed2 := opts
	optsSeed2.Seed = 99
	out3 := filepath.Join(dir, "crane3.glb")
	if _, err := WriteMeshCraneGLB(out3, optsSeed2); err != nil {
		t.Fatalf("WriteMeshCraneGLB seed 99: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read out3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatal("expected different seeds to produce distinct GLB bytes")
	}
}

func TestMeshCraneValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		mod  func(*MeshCraneOptions)
	}{
		{"unknown style", func(o *MeshCraneOptions) { o.Style = "space" }},
		{"negative height", func(o *MeshCraneOptions) { o.Height = -2 }},
		{"tiny height", func(o *MeshCraneOptions) { o.Height = 0.2 }},
		{"huge height", func(o *MeshCraneOptions) { o.Height = 500 }},
		{"nan height", func(o *MeshCraneOptions) { o.Height = math.NaN() }},
		{"negative reach", func(o *MeshCraneOptions) { o.Reach = -1 }},
		{"tiny reach", func(o *MeshCraneOptions) { o.Reach = 0.1 }},
		{"inf yaw", func(o *MeshCraneOptions) { o.Yaw = math.Inf(1) }},
		{"negative hook-drop", func(o *MeshCraneOptions) { o.HookDrop = -0.5 }},
		{"bad frame-color", func(o *MeshCraneOptions) { o.FrameColor = "yellow" }},
		{"bad accent-color", func(o *MeshCraneOptions) { o.AccentColor = "#zzzzzz" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCraneOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCrane(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCraneGLB("", DefaultMeshCraneOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
