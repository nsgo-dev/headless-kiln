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

func mbokTestVerifyBuilt(t *testing.T, style string, built *scenemodel.Built, rep MeshBookReport, wantSubmeshes int) {
	t.Helper()
	if rep.Style != style {
		t.Fatalf("style = %q, want %q", rep.Style, style)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("%s: BoundsMin[1] = %v, want 0 (grounded)", style, rep.BoundsMin[1])
	}
	if rep.BoundsMax[1] <= 0 {
		t.Fatalf("%s: BoundsMax[1] = %v, want > 0", style, rep.BoundsMax[1])
	}
	if rep.Vertices == 0 || rep.Triangles == 0 {
		t.Fatalf("%s: empty mesh verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
	}
	if rep.Submeshes != wantSubmeshes {
		t.Fatalf("%s: Submeshes = %d, want %d", style, rep.Submeshes, wantSubmeshes)
	}
	if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != wantSubmeshes {
		t.Fatalf("%s: unexpected drawable/parts count", style)
	}

	for _, part := range built.Drawables[0].Parts {
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
			t.Fatalf("%s/%s: invalid mesh verts=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
		}
		if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
			t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uv=%d", style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		for i, p := range m.Positions {
			if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
				math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
				t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
			}
		}
		for i, n := range m.Normals {
			if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
				t.Fatalf("%s/%s: NaN normal at %d: %+v", style, part.Material.Name, i, n)
			}
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-4 {
				t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, l, n)
			}
		}
		for i, u := range m.UVs {
			if math.IsNaN(float64(u.X)) || math.IsNaN(float64(u.Y)) ||
				math.IsInf(float64(u.X), 0) || math.IsInf(float64(u.Y), 0) {
				t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, u)
			}
		}
		for i := 0; i < len(m.Indices); i += 3 {
			i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("%s/%s: triangle %d index out of range", style, part.Material.Name, i/3)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := mbokV3(float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z))
			e2 := mbokV3(float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z))
			fn := e1.Cross(e2)
			area2 := math.Sqrt(fn.Dot(fn))
			if area2 < 1e-12 {
				continue
			}
			n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
			avgN := mbokV3(
				float64(n0.X+n1.X+n2.X),
				float64(n0.Y+n1.Y+n2.Y),
				float64(n0.Z+n1.Z+n2.Z),
			)
			if fn.Dot(avgN) <= 0 {
				t.Fatalf("%s/%s: triangle %d winding opposes vertex normals (dot=%v)", style, part.Material.Name, i/3, fn.Dot(avgN))
			}
		}
	}
}

func TestMeshBookAllStyles(t *testing.T) {
	cases := []struct {
		style         string
		wantSubmeshes int
	}{
		{"tome", 3},
		{"open", 3},
		{"grimoire", 4},
		{"stack", 3},
		{"scroll", 3},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshBookOptions()
			opts.Style = tc.style
			if tc.style == "grimoire" {
				opts.Glow = true
			}
			built, rep, err := BuildMeshBook(opts)
			if err != nil {
				t.Fatalf("BuildMeshBook(%s) failed: %v", tc.style, err)
			}
			mbokTestVerifyBuilt(t, tc.style, built, rep, tc.wantSubmeshes)

			// Verify GLB round-trip via gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshBookGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBookGLB(%s) failed: %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("%s: report Output = %q, want %q", tc.style, wrep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.style, err)
			}
			if len(doc.Materials) != tc.wantSubmeshes {
				t.Fatalf("%s: gltf materials = %d, want %d", tc.style, len(doc.Materials), tc.wantSubmeshes)
			}
		})
	}
}

func TestMeshBookOpenPageUVs(t *testing.T) {
	opts := DefaultMeshBookOptions()
	opts.Style = "open"
	built, _, err := BuildMeshBook(opts)
	if err != nil {
		t.Fatalf("BuildMeshBook(open) failed: %v", err)
	}

	var pagesPart *scenemodel.Part
	for i := range built.Drawables[0].Parts {
		if built.Drawables[0].Parts[i].Material.Name == "pages" {
			pagesPart = &built.Drawables[0].Parts[i]
			break
		}
	}
	if pagesPart == nil {
		t.Fatal("open style missing pages submesh")
	}

	minU, maxU := 1e9, -1e9
	minV, maxV := 1e9, -1e9
	for _, uv := range pagesPart.Mesh.UVs {
		u, v := float64(uv.X), float64(uv.Y)
		if u < -1e-5 || u > 1.0+1e-5 || v < -1e-5 || v > 1.0+1e-5 {
			t.Fatalf("open pages UV out of [0,1]^2: (%v, %v)", u, v)
		}
		if u < minU {
			minU = u
		}
		if u > maxU {
			maxU = u
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if minU > 1e-4 || maxU < 1.0-1e-4 || minV > 1e-4 || maxV < 1.0-1e-4 {
		t.Fatalf("open pages UVs do not span [0,1]^2: u=[%v,%v] v=[%v,%v]", minU, maxU, minV, maxV)
	}
}

func TestMeshBookStackCountAndDeterminism(t *testing.T) {
	opts2 := DefaultMeshBookOptions()
	opts2.Style = "stack"
	opts2.Count = 2
	opts2.Seed = 7
	_, rep2, err := BuildMeshBook(opts2)
	if err != nil {
		t.Fatalf("stack count=2 failed: %v", err)
	}

	opts6 := DefaultMeshBookOptions()
	opts6.Style = "stack"
	opts6.Count = 6
	opts6.Seed = 7
	_, rep6, err := BuildMeshBook(opts6)
	if err != nil {
		t.Fatalf("stack count=6 failed: %v", err)
	}

	if rep6.Count != 6 || rep2.Count != 2 {
		t.Fatalf("unexpected stack counts: %d vs %d", rep2.Count, rep6.Count)
	}
	if rep6.Triangles <= rep2.Triangles {
		t.Fatalf("stack count=6 tris (%d) should exceed count=2 (%d)", rep6.Triangles, rep2.Triangles)
	}
	if rep6.BoundsMax[1] <= rep2.BoundsMax[1] {
		t.Fatalf("stack count=6 height (%v) should exceed count=2 (%v)", rep6.BoundsMax[1], rep2.BoundsMax[1])
	}

	// Same seed produces byte-identical GLB.
	dir := t.TempDir()
	pA := filepath.Join(dir, "stack_a.glb")
	pB := filepath.Join(dir, "stack_b.glb")
	if _, err := WriteMeshBookGLB(pA, opts6); err != nil {
		t.Fatalf("write stack A: %v", err)
	}
	if _, err := WriteMeshBookGLB(pB, opts6); err != nil {
		t.Fatalf("write stack B: %v", err)
	}
	bA, _ := os.ReadFile(pA)
	bB, _ := os.ReadFile(pB)
	if !bytes.Equal(bA, bB) {
		t.Fatal("same seed stack GLBs differ (not deterministic)")
	}

	// Different seed produces distinct stack geometry.
	optsOther := opts6
	optsOther.Seed = 999
	pC := filepath.Join(dir, "stack_c.glb")
	if _, err := WriteMeshBookGLB(pC, optsOther); err != nil {
		t.Fatalf("write stack C: %v", err)
	}
	bC, _ := os.ReadFile(pC)
	if bytes.Equal(bA, bC) {
		t.Fatal("different seed stack GLBs should differ")
	}
}

func TestMeshBookGrimoireGlow(t *testing.T) {
	optsGlow := DefaultMeshBookOptions()
	optsGlow.Style = "grimoire"
	optsGlow.Glow = true
	builtGlow, repGlow, err := BuildMeshBook(optsGlow)
	if err != nil {
		t.Fatalf("grimoire glow=true failed: %v", err)
	}
	if !repGlow.Glow || !repGlow.HasEmissive {
		t.Fatalf("expected Glow=true and HasEmissive=true, got %+v", repGlow)
	}
	gemGlow := builtGlow.Drawables[0].Parts[3].Material
	if gemGlow.Name != "gem" || (gemGlow.Emissive.X == 0 && gemGlow.Emissive.Y == 0 && gemGlow.Emissive.Z == 0) {
		t.Fatalf("expected emissive gem material, got %+v", gemGlow)
	}

	optsDark := DefaultMeshBookOptions()
	optsDark.Style = "grimoire"
	optsDark.Glow = false
	builtDark, repDark, err := BuildMeshBook(optsDark)
	if err != nil {
		t.Fatalf("grimoire glow=false failed: %v", err)
	}
	if repDark.Glow || repDark.HasEmissive {
		t.Fatalf("expected Glow=false and HasEmissive=false, got %+v", repDark)
	}
	gemDark := builtDark.Drawables[0].Parts[3].Material
	if gemDark.Emissive.X != 0 || gemDark.Emissive.Y != 0 || gemDark.Emissive.Z != 0 {
		t.Fatalf("expected non-emissive gem material when glow=false, got %+v", gemDark)
	}
}

func TestMeshBookValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshBookOptions)
	}{
		{"unknown style", func(o *MeshBookOptions) { o.Style = "codex" }},
		{"zero width", func(o *MeshBookOptions) { o.Width = 0 }},
		{"negative height", func(o *MeshBookOptions) { o.Height = -0.2 }},
		{"nan thickness", func(o *MeshBookOptions) { o.Thickness = math.NaN() }},
		{"count too low", func(o *MeshBookOptions) { o.Count = 1 }},
		{"count too high", func(o *MeshBookOptions) { o.Count = 9 }},
		{"bad cover color", func(o *MeshBookOptions) { o.CoverColor = "red" }},
		{"bad page color", func(o *MeshBookOptions) { o.PageColor = "#123" }},
		{"bad trim color", func(o *MeshBookOptions) { o.TrimColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBookOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshBook(opts); err == nil {
				t.Fatalf("%s: expected validation error, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBookGLB("   ", DefaultMeshBookOptions()); err == nil {
		t.Fatal("expected error for blank output path")
	}
}
