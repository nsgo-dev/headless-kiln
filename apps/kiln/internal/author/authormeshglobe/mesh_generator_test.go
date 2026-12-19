package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mgnrCheckMeshInvariants(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) != 1 {
		t.Fatalf("%s: Drawables = %d, want 1", label, len(built.Drawables))
	}
	parts := built.Drawables[0].Parts
	if len(parts) != 4 {
		t.Fatalf("%s: Parts = %d, want 4 (body, frame, detail, glow)", label, len(parts))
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
		for i := 0; i < len(m.Indices); i += 3 {
			i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				t.Fatalf("%s/%s: index out of range (%d, %d, %d) >= %d", label, p.Material.Name, i0, i1, i2, n)
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
			cr := mgnrVecCross(e1, e2)
			if mgnrVecLen(cr) < 1e-10 {
				continue
			}
			fn := mgnrVecNorm(cr)
			avgN := mgnrVecNorm([3]float64{
				float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
				float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
				float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
			})
			if mgnrVecDot(fn, avgN) <= 0 {
				t.Fatalf("%s/%s: triangle %d winding opposes vertex normal (dot=%v)", label, p.Material.Name, i/3, mgnrVecDot(fn, avgN))
			}
		}
	}
}

func TestMeshGeneratorAllStylesAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, style := range MeshGeneratorStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshGeneratorOptions()
			opts.Style = style
			built, rep, err := BuildMeshGenerator(opts)
			if err != nil {
				t.Fatalf("BuildMeshGenerator(%s): %v", style, err)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: minY=%v", style, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.4 {
				t.Fatalf("style %s unexpectedly flat: maxY=%v", style, rep.Bounds.Max[1])
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("style %s missing UVs/Tangents: uv=%v tan=%v", style, rep.HasUVs, rep.HasTangents)
			}
			if rep.Vertices < 200 || rep.Triangles < 200 {
				t.Fatalf("style %s unexpectedly small mesh: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			mgnrCheckMeshInvariants(t, string(style), built)

			outPath := filepath.Join(dir, string(style)+".glb")
			wrep, err := WriteMeshGeneratorGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshGeneratorGLB(%s): %v", style, err)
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
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != 4 {
				t.Fatalf("gltf.Load(%s): meshes=%d materials=%d, want >0 and 4", style, len(parsed.Meshes), len(parsed.Materials))
			}
		})
	}
}

func TestMeshGeneratorLitToggle(t *testing.T) {
	for _, style := range []MeshGeneratorStyle{MeshGeneratorDiesel, MeshGeneratorFusion} {
		litOpts := DefaultMeshGeneratorOptions()
		litOpts.Style = style
		litOpts.Lit = true
		litBuilt, _, err := BuildMeshGenerator(litOpts)
		if err != nil {
			t.Fatalf("BuildMeshGenerator(%s lit): %v", style, err)
		}

		unlitOpts := litOpts
		unlitOpts.Lit = false
		unlitBuilt, _, err := BuildMeshGenerator(unlitOpts)
		if err != nil {
			t.Fatalf("BuildMeshGenerator(%s unlit): %v", style, err)
		}

		findGlow := func(b *scenemodel.Built) scenemodel.Material {
			for _, p := range b.Drawables[0].Parts {
				if p.Material.Name == "generator_glow" {
					return p.Material
				}
			}
			t.Fatalf("generator_glow material not found")
			return scenemodel.Material{}
		}

		litMat := findGlow(litBuilt)
		unlitMat := findGlow(unlitBuilt)
		if litMat.Emissive.X <= 0.1 && litMat.Emissive.Y <= 0.1 && litMat.Emissive.Z <= 0.1 {
			t.Fatalf("%s lit emissive = %+v, want bright emissive", style, litMat.Emissive)
		}
		if unlitMat.Emissive.X != 0 || unlitMat.Emissive.Y != 0 || unlitMat.Emissive.Z != 0 {
			t.Fatalf("%s unlit emissive = %+v, want zero", style, unlitMat.Emissive)
		}
		if unlitMat.BaseColor.X+unlitMat.BaseColor.Y+unlitMat.BaseColor.Z >= litMat.BaseColor.X+litMat.BaseColor.Y+litMat.BaseColor.Z {
			t.Fatalf("%s unlit baseColor %+v should be darker than lit baseColor %+v", style, unlitMat.BaseColor, litMat.BaseColor)
		}
	}
}

func TestMeshGeneratorScaleAndGrounding(t *testing.T) {
	baseOpts := DefaultMeshGeneratorOptions()
	baseOpts.Style = MeshGeneratorSteam
	baseOpts.Scale = 1.0
	_, rep1, err := BuildMeshGenerator(baseOpts)
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}

	scaledOpts := baseOpts
	scaledOpts.Scale = 1.75
	_, rep2, err := BuildMeshGenerator(scaledOpts)
	if err != nil {
		t.Fatalf("scale 1.75: %v", err)
	}

	if math.Abs(rep2.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded at Y=0: minY=%v", rep2.Bounds.Min[1])
	}
	ratio := (rep2.Bounds.Max[1] - rep2.Bounds.Min[1]) / (rep1.Bounds.Max[1] - rep1.Bounds.Min[1])
	if math.Abs(ratio-1.75) > 1e-3 {
		t.Fatalf("height ratio = %v, want 1.75", ratio)
	}
}

func TestMeshGeneratorDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshGeneratorOptions()
	opts.Style = MeshGeneratorTransformer
	opts.Scale = 1.25
	opts.BodyColor = "#445566"
	opts.FrameColor = "#222529"
	opts.GlowColor = "#ff9900"

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshGeneratorGLB(p1, opts); err != nil {
		t.Fatalf("WriteMeshGeneratorGLB 1: %v", err)
	}
	if _, err := WriteMeshGeneratorGLB(p2, opts); err != nil {
		t.Fatalf("WriteMeshGeneratorGLB 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshGeneratorValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshGeneratorOptions
	}{
		{"unknown-style", MeshGeneratorOptions{Style: "nuclear", Scale: 1.0}},
		{"scale-too-small", MeshGeneratorOptions{Style: MeshGeneratorDiesel, Scale: 0.2}},
		{"scale-too-large", MeshGeneratorOptions{Style: MeshGeneratorDiesel, Scale: 3.5}},
		{"scale-nan", MeshGeneratorOptions{Style: MeshGeneratorDiesel, Scale: math.NaN()}},
		{"bad-body-color", MeshGeneratorOptions{Style: MeshGeneratorDiesel, Scale: 1.0, BodyColor: "xyz"}},
		{"bad-frame-color", MeshGeneratorOptions{Style: MeshGeneratorDiesel, Scale: 1.0, FrameColor: "#12345"}},
		{"bad-glow-color", MeshGeneratorOptions{Style: MeshGeneratorDiesel, Scale: 1.0, GlowColor: "#gggggg"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshGenerator(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshGeneratorGLB("", DefaultMeshGeneratorOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}
