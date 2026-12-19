package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mlntCheckMeshInvariants(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) != 1 {
		t.Fatalf("%s: Drawables = %d, want 1", label, len(built.Drawables))
	}
	parts := built.Drawables[0].Parts
	if len(parts) != 3 {
		t.Fatalf("%s: Parts = %d, want 3 (frame, accent, glow)", label, len(parts))
	}
	for _, p := range parts {
		m := p.Mesh
		n := len(m.Positions)
		if n == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
			t.Fatalf("%s/%s: invalid counts pos=%d idx=%d", label, p.Material.Name, n, len(m.Indices))
		}
		if len(m.Normals) != n || len(m.UVs) != n || len(m.Tangents) != n {
			t.Fatalf("%s/%s: mismatched attribute lengths pos=%d nrm=%d uv=%d tan=%d",
				label, p.Material.Name, n, len(m.Normals), len(m.UVs), len(m.Tangents))
		}
		for i, v := range m.Positions {
			if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
				math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
				t.Fatalf("%s/%s: non-finite position[%d] = %+v", label, p.Material.Name, i, v)
			}
			nrm := m.Normals[i]
			l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
			if math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("%s/%s: normal[%d] length = %v, want 1", label, p.Material.Name, i, l)
			}
			uv := m.UVs[i]
			if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
				t.Fatalf("%s/%s: non-finite uv[%d] = %+v", label, p.Material.Name, i, uv)
			}
		}
		// Check triangle indices and outward winding agreement with stored normals.
		for i := 0; i < len(m.Indices); i += 3 {
			i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				t.Fatalf("%s/%s: index out of range (%d, %d, %d) >= %d", label, p.Material.Name, i0, i1, i2, n)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
			cr := mlntVecCross(e1, e2)
			if mlntVecLen(cr) < 1e-10 {
				continue
			}
			fn := mlntVecNorm(cr)
			avgN := mlntVecNorm([3]float64{
				float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
				float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
				float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
			})
			if mlntVecDot(fn, avgN) <= 0 {
				t.Fatalf("%s/%s: triangle %d winding opposes vertex normal (dot=%v)", label, p.Material.Name, i/3, mlntVecDot(fn, avgN))
			}
		}
	}
}

func TestMeshLanternAllStylesAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, style := range MeshLanternStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshLanternOptions()
			opts.Style = style
			built, rep, err := BuildMeshLantern(opts)
			if err != nil {
				t.Fatalf("BuildMeshLantern(%s): %v", style, err)
			}
			wantH := MeshLanternDefaultHeight(style)
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: minY=%v", style, rep.Bounds.Min[1])
			}
			if math.Abs(rep.Height-wantH) > 1e-3 {
				t.Fatalf("style %s height = %v, want %v", style, rep.Height, wantH)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("style %s missing UVs/Tangents: uv=%v tan=%v", style, rep.HasUVs, rep.HasTangents)
			}
			if rep.Vertices < 100 || rep.Triangles < 100 {
				t.Fatalf("style %s unexpectedly small mesh: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			mlntCheckMeshInvariants(t, string(style), built)

			outPath := filepath.Join(dir, string(style)+".glb")
			wrep, err := WriteMeshLanternGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshLanternGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("Output = %q, want %q", wrep.Output, outPath)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != 3 {
				t.Fatalf("gltf.Load(%s): meshes=%d materials=%d, want >0 and 3", style, len(parsed.Meshes), len(parsed.Materials))
			}
		})
	}
}

func TestMeshLanternLitToggle(t *testing.T) {
	litOpts := DefaultMeshLanternOptions()
	litOpts.Style = MeshLanternMedieval
	litOpts.Lit = true
	litBuilt, _, err := BuildMeshLantern(litOpts)
	if err != nil {
		t.Fatalf("BuildMeshLantern(lit): %v", err)
	}

	unlitOpts := litOpts
	unlitOpts.Lit = false
	unlitBuilt, _, err := BuildMeshLantern(unlitOpts)
	if err != nil {
		t.Fatalf("BuildMeshLantern(unlit): %v", err)
	}

	findGlow := func(b *scenemodel.Built) scenemodel.Material {
		for _, p := range b.Drawables[0].Parts {
			if p.Material.Name == "lantern_glow" {
				return p.Material
			}
		}
		t.Fatalf("lantern_glow material not found")
		return scenemodel.Material{}
	}

	litMat := findGlow(litBuilt)
	unlitMat := findGlow(unlitBuilt)
	if litMat.Emissive.X <= 0.1 && litMat.Emissive.Y <= 0.1 && litMat.Emissive.Z <= 0.1 {
		t.Fatalf("lit emissive = %+v, want bright emissive", litMat.Emissive)
	}
	if unlitMat.Emissive.X != 0 || unlitMat.Emissive.Y != 0 || unlitMat.Emissive.Z != 0 {
		t.Fatalf("unlit emissive = %+v, want zero", unlitMat.Emissive)
	}
	if unlitMat.BaseColor.X >= litMat.BaseColor.X {
		t.Fatalf("unlit baseColor %+v should be darker than lit baseColor %+v", unlitMat.BaseColor, litMat.BaseColor)
	}
}

func TestMeshLanternHandleToggle(t *testing.T) {
	for _, style := range MeshLanternStyles() {
		withHandle := DefaultMeshLanternOptions()
		withHandle.Style = style
		withHandle.Handle = true
		_, repWith, err := BuildMeshLantern(withHandle)
		if err != nil {
			t.Fatalf("%s with handle: %v", style, err)
		}

		noHandle := withHandle
		noHandle.Handle = false
		_, repWithout, err := BuildMeshLantern(noHandle)
		if err != nil {
			t.Fatalf("%s without handle: %v", style, err)
		}
		if repWith.Triangles <= repWithout.Triangles || repWith.Vertices <= repWithout.Vertices {
			t.Fatalf("%s: expected handle=true (%d v, %d t) > handle=false (%d v, %d t)",
				style, repWith.Vertices, repWith.Triangles, repWithout.Vertices, repWithout.Triangles)
		}
		if math.Abs(repWithout.Bounds.Min[1]) > 1e-4 {
			t.Fatalf("%s handle=false not grounded: minY=%v", style, repWithout.Bounds.Min[1])
		}
	}
}

func TestMeshLanternCustomHeightColorsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshLanternOptions()
	opts.Style = MeshLanternHurricane
	opts.Height = 0.75
	opts.FrameColor = "#334455"
	opts.GlowColor = "#22ccff"
	opts.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	r1, err := WriteMeshLanternGLB(p1, opts)
	if err != nil {
		t.Fatalf("WriteMeshLanternGLB a: %v", err)
	}
	r2, err := WriteMeshLanternGLB(p2, opts)
	if err != nil {
		t.Fatalf("WriteMeshLanternGLB b: %v", err)
	}
	if math.Abs(r1.Height-0.75) > 1e-3 {
		t.Fatalf("Height = %v, want 0.75", r1.Height)
	}
	if r1.FrameColor != "#334455" || r1.GlowColor != "#22ccff" {
		t.Fatalf("colors = (%q, %q), want (#334455, #22ccff)", r1.FrameColor, r1.GlowColor)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", r1, r2)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not byte-identical for identical options and seed")
	}

	// Different seed should still succeed and produce distinct variation.
	opts2 := opts
	opts2.Seed = 999
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshLanternGLB(p3, opts2); err != nil {
		t.Fatalf("WriteMeshLanternGLB c: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce variation in GLB bytes")
	}
}

func TestMeshLanternValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshLanternOptions)
	}{
		{"unknown-style", func(o *MeshLanternOptions) { o.Style = "plasma" }},
		{"negative-height", func(o *MeshLanternOptions) { o.Height = -0.5 }},
		{"tiny-height", func(o *MeshLanternOptions) { o.Height = 0.01 }},
		{"huge-height", func(o *MeshLanternOptions) { o.Height = 50.0 }},
		{"nan-height", func(o *MeshLanternOptions) { o.Height = math.NaN() }},
		{"bad-frame-color", func(o *MeshLanternOptions) { o.FrameColor = "#zzz" }},
		{"bad-glow-color", func(o *MeshLanternOptions) { o.GlowColor = "12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLanternOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshLantern(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshLanternGLB("", DefaultMeshLanternOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
