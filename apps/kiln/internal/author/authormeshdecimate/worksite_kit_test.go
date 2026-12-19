package authormeshdecimate

import (
	"bytes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestWorksiteAllKindsBuildAndGround(t *testing.T) {
	kinds := WorksiteKinds()
	if len(kinds) != 8 {
		t.Fatalf("WorksiteKinds len = %d, want 8", len(kinds))
	}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			built, rep, err := BuildWorksiteKit(WorksiteOptions{Kind: kind, Seed: 7})
			if err != nil {
				t.Fatalf("BuildWorksiteKit(%s): %v", kind, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildWorksiteKit(%s) returned empty built scene", kind)
			}
			if rep.Kind != kind {
				t.Errorf("Kind = %q, want %q", rep.Kind, kind)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 3 {
				t.Errorf("expected at least 3 PBR materials for %s, got %v", kind, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("missing UVs or tangents: hasUVs=%v hasTangents=%v", rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("prop not grounded on y=0: minY=%f", rep.Bounds.Min[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("normal count mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("tangent count mismatch in %s", p.Material.Name)
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %s[%d]: len=%f", p.Material.Name, i, l)
						}
					}
				}
			}
		})
	}
}

func TestWorksiteDeterminism(t *testing.T) {
	opts := WorksiteOptions{Kind: WorksiteYard, Seed: 42}
	b1, r1, err := BuildWorksiteKit(opts)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	b2, r2, err := BuildWorksiteKit(opts)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", r1, r2)
	}
	g1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export first GLB: %v", err)
	}
	g2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export second GLB: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("GLB bytes differ for identical seed (%d vs %d bytes)", len(g1), len(g2))
	}
}

func TestWorksiteDimensionOverrides(t *testing.T) {
	_, baseRep, err := BuildWorksiteKit(WorksiteOptions{Kind: WorksitePortaCabin, Seed: 3})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, scaledRep, err := BuildWorksiteKit(WorksiteOptions{
		Kind:   WorksitePortaCabin,
		Width:  baseRep.Width * 1.5,
		Depth:  baseRep.Depth * 1.25,
		Height: baseRep.Height * 1.2,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	baseSpanX := baseRep.Bounds.Max[0] - baseRep.Bounds.Min[0]
	scaledSpanX := scaledRep.Bounds.Max[0] - scaledRep.Bounds.Min[0]
	if math.Abs(scaledSpanX/baseSpanX-1.5) > 0.02 {
		t.Errorf("width scale ratio = %.4f, want ~1.5", scaledSpanX/baseSpanX)
	}
	baseSpanY := baseRep.Bounds.Max[1] - baseRep.Bounds.Min[1]
	scaledSpanY := scaledRep.Bounds.Max[1] - scaledRep.Bounds.Min[1]
	if math.Abs(scaledSpanY/baseSpanY-1.2) > 0.02 {
		t.Errorf("height scale ratio = %.4f, want ~1.2", scaledSpanY/baseSpanY)
	}
}

func TestWorksiteWriteGLB(t *testing.T) {
	out := filepath.Join(t.TempDir(), "sub", "mixer.glb")
	rep, nBytes, err := WriteWorksiteGLB(out, WorksiteOptions{Kind: WorksiteCementMixer, Seed: 11})
	if err != nil {
		t.Fatalf("WriteWorksiteGLB: %v", err)
	}
	if nBytes <= 0 || rep.Triangles <= 0 {
		t.Fatalf("unexpected write report: bytes=%d rep=%+v", nBytes, rep)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(raw) != nBytes || len(raw) < 12 || string(raw[:4]) != "glTF" {
		t.Fatalf("invalid GLB output: len=%d", len(raw))
	}
}

func TestWorksiteValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts WorksiteOptions
	}{
		{"unknown kind", WorksiteOptions{Kind: "bulldozer"}},
		{"negative width", WorksiteOptions{Kind: WorksiteCraneBase, Width: -1}},
		{"negative depth", WorksiteOptions{Kind: WorksiteCraneBase, Depth: -2}},
		{"negative height", WorksiteOptions{Kind: WorksiteCraneBase, Height: -3}},
		{"nan width", WorksiteOptions{Kind: WorksiteCraneBase, Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildWorksiteKit(tc.opts); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
