package authormeshrocket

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

func mrktAssertValidBuilt(t *testing.T, built *scenemodel.Built, rep MeshRocketReport) {
	t.Helper()
	if len(built.Drawables) != 1 {
		t.Fatalf("drawables = %d, want 1", len(built.Drawables))
	}
	parts := built.Drawables[0].Parts
	if len(parts) != 4 {
		t.Fatalf("parts = %d, want 4 (hull, trim, engine, glow)", len(parts))
	}
	if rep.Materials != 4 {
		t.Fatalf("report.Materials = %d, want 4", rep.Materials)
	}
	if math.Abs(rep.MinY) > 1e-4 {
		t.Fatalf("style %s not grounded at Y=0: MinY = %v", rep.Style, rep.MinY)
	}
	if math.Abs(rep.MaxY-rep.Height) > 0.05*rep.Height {
		t.Fatalf("style %s MaxY = %v, want close to Height (%v)", rep.Style, rep.MaxY, rep.Height)
	}

	wantMats := []string{"rocket_hull", "rocket_trim", "rocket_engine", "rocket_glow"}
	totalVerts := 0
	totalTris := 0
	for pIdx, part := range parts {
		if part.Material.Name != wantMats[pIdx] {
			t.Fatalf("part[%d].Material.Name = %q, want %q", pIdx, part.Material.Name, wantMats[pIdx])
		}
		m := part.Mesh
		if len(m.Positions) == 0 || len(m.Indices) == 0 {
			t.Fatalf("part %q is empty", part.Material.Name)
		}
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("part %q attribute length mismatch: pos=%d norm=%d uv=%d",
				part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
		}
		if len(m.Indices)%3 != 0 {
			t.Fatalf("part %q indices length %d not divisible by 3", part.Material.Name, len(m.Indices))
		}

		for i, p := range m.Positions {
			if !mrktIsFinite(float64(p.X)) || !mrktIsFinite(float64(p.Y)) || !mrktIsFinite(float64(p.Z)) {
				t.Fatalf("part %q vertex %d non-finite position: %+v", part.Material.Name, i, p)
			}
			n := m.Normals[i]
			if !mrktIsFinite(float64(n.X)) || !mrktIsFinite(float64(n.Y)) || !mrktIsFinite(float64(n.Z)) {
				t.Fatalf("part %q vertex %d non-finite normal: %+v", part.Material.Name, i, n)
			}
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("part %q vertex %d normal length = %v, want 1.0", part.Material.Name, i, nLen)
			}
			uv := m.UVs[i]
			if !mrktIsFinite(float64(uv.X)) || !mrktIsFinite(float64(uv.Y)) {
				t.Fatalf("part %q vertex %d non-finite UV: %+v", part.Material.Name, i, uv)
			}
		}

		// Verify outward CCW winding matches vertex normals
		for ti := 0; ti < len(m.Indices); ti += 3 {
			i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
			if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
				t.Fatalf("part %q triangle %d index out of bounds", part.Material.Name, ti/3)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
			e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
			cx := float64(e1.Y*e2.Z - e1.Z*e2.Y)
			cy := float64(e1.Z*e2.X - e1.X*e2.Z)
			cz := float64(e1.X*e2.Y - e1.Y*e2.X)
			n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
			nx := float64(n0.X+n1.X+n2.X) / 3.0
			ny := float64(n0.Y+n1.Y+n2.Y) / 3.0
			nz := float64(n0.Z+n1.Z+n2.Z) / 3.0
			if cx*nx+cy*ny+cz*nz <= 0 {
				t.Fatalf("part %q triangle %d has inward winding (dot <= 0)", part.Material.Name, ti/3)
			}
		}
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
	}
	if rep.Vertices != totalVerts || rep.Triangles != totalTris {
		t.Fatalf("report counts (%d verts, %d tris) != actual (%d verts, %d tris)",
			rep.Vertices, rep.Triangles, totalVerts, totalTris)
	}
}

func TestMeshRocketAllStyles(t *testing.T) {
	cases := []struct {
		style      MeshRocketStyle
		wantHeight float64
		wantFins   int
	}{
		{MeshRocketRetro, 12.0, 3},
		{MeshRocketOrbital, 24.0, 4},
		{MeshRocketBooster, 12.0, 4},
		{MeshRocketLander, 6.5, 4},
		{MeshRocketMissile, 8.0, 4},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(string(tc.style), func(t *testing.T) {
			opts := DefaultMeshRocketOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshRocket(opts)
			if err != nil {
				t.Fatalf("BuildMeshRocket(%s): %v", tc.style, err)
			}
			if rep.Style != string(tc.style) {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Height != tc.wantHeight {
				t.Fatalf("rep.Height = %v, want %v", rep.Height, tc.wantHeight)
			}
			if rep.Fins != tc.wantFins {
				t.Fatalf("rep.Fins = %d, want %d", rep.Fins, tc.wantFins)
			}
			if !rep.Lit {
				t.Fatalf("rep.Lit = false, want true")
			}
			mrktAssertValidBuilt(t, built, rep)

			outPath := filepath.Join(dir, string(tc.style)+".glb")
			wRep, err := WriteMeshRocketGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshRocketGLB(%s): %v", tc.style, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wRep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(parsed.Materials) != 4 {
				t.Fatalf("gltf.Load(%s) materials = %d, want 4", tc.style, len(parsed.Materials))
			}
		})
	}
}

func TestMeshRocketFinsAndLitOptions(t *testing.T) {
	opts3 := DefaultMeshRocketOptions()
	opts3.Style = MeshRocketRetro
	opts3.Fins = 3
	opts3.Lit = true

	built3, rep3, err := BuildMeshRocket(opts3)
	if err != nil {
		t.Fatalf("BuildMeshRocket(3 fins): %v", err)
	}
	mrktAssertValidBuilt(t, built3, rep3)

	opts6 := opts3
	opts6.Fins = 6
	built6, rep6, err := BuildMeshRocket(opts6)
	if err != nil {
		t.Fatalf("BuildMeshRocket(6 fins): %v", err)
	}
	mrktAssertValidBuilt(t, built6, rep6)
	if rep6.Triangles <= rep3.Triangles {
		t.Fatalf("expected more triangles with 6 fins (%d) than 3 fins (%d)", rep6.Triangles, rep3.Triangles)
	}

	// Compare lit vs unlit emissive and geometry
	optsUnlit := opts3
	optsUnlit.Lit = false
	builtUnlit, repUnlit, err := BuildMeshRocket(optsUnlit)
	if err != nil {
		t.Fatalf("BuildMeshRocket(unlit): %v", err)
	}
	mrktAssertValidBuilt(t, builtUnlit, repUnlit)

	litGlow := built3.Drawables[0].Parts[3].Material.Emissive
	if litGlow.X <= 0 && litGlow.Y <= 0 && litGlow.Z <= 0 {
		t.Fatalf("expected non-zero emissive when lit=true, got %+v", litGlow)
	}
	unlitGlow := builtUnlit.Drawables[0].Parts[3].Material.Emissive
	if unlitGlow.X != 0 || unlitGlow.Y != 0 || unlitGlow.Z != 0 {
		t.Fatalf("expected zero emissive when lit=false, got %+v", unlitGlow)
	}
	if repUnlit.Triangles >= rep3.Triangles {
		t.Fatalf("expected fewer triangles when lit=false (%d) vs lit=true (%d)", repUnlit.Triangles, rep3.Triangles)
	}
}

func TestMeshRocketDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshRocketOptions{
		Style:     MeshRocketLander,
		Height:    7.5,
		Fins:      4,
		Lit:       true,
		HullColor: "#D0D4DA",
		TrimColor: "#E0B030",
		GlowColor: "#66CCFF",
	}
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshRocketGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshRocketGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("WriteMeshRocketGLB output is non-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshRocketValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshRocketOptions
	}{
		{"bad_style", MeshRocketOptions{Style: "ufo", Lit: true}},
		{"neg_height", MeshRocketOptions{Style: MeshRocketRetro, Height: -5}},
		{"nan_height", MeshRocketOptions{Style: MeshRocketRetro, Height: math.NaN()}},
		{"inf_height", MeshRocketOptions{Style: MeshRocketRetro, Height: math.Inf(1)}},
		{"fins_too_low", MeshRocketOptions{Style: MeshRocketRetro, Fins: 2}},
		{"fins_too_high", MeshRocketOptions{Style: MeshRocketRetro, Fins: 7}},
		{"bad_hull_color", MeshRocketOptions{Style: MeshRocketRetro, HullColor: "#XYZ"}},
		{"bad_trim_color", MeshRocketOptions{Style: MeshRocketRetro, TrimColor: "red"}},
		{"bad_glow_color", MeshRocketOptions{Style: MeshRocketRetro, GlowColor: "#12345"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshRocket(tc.opts); err == nil {
				t.Fatalf("BuildMeshRocket(%+v) succeeded, want error", tc.opts)
			}
		})
	}
	if _, err := WriteMeshRocketGLB("", DefaultMeshRocketOptions()); err == nil {
		t.Fatalf("WriteMeshRocketGLB empty path succeeded, want error")
	}
}
