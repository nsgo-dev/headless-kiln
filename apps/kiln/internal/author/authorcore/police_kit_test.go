package authorcore

import (
	"bytes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPoliceKitAllKinds(t *testing.T) {
	kinds := PoliceKinds()
	if len(kinds) != 8 {
		t.Fatalf("PoliceKinds() len = %d, want 8", len(kinds))
	}
	for _, k := range kinds {
		t.Run(k, func(t *testing.T) {
			built, rep, err := BuildPoliceKit(PoliceOptions{Kind: PoliceKind(k), Seed: 7})
			if err != nil {
				t.Fatalf("BuildPoliceKit(%s): %v", k, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("expected non-empty built scene for %s", k)
			}
			if rep.Kind != PoliceKind(k) {
				t.Errorf("Kind = %q, want %q", rep.Kind, k)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Errorf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 4 {
				t.Errorf("expected at least 4 PBR materials, got %v", rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("expected HasUVs and HasTangents true, got UVs=%v Tangents=%v", rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("expected prop grounded at y=0, got minY=%v", rep.Bounds.Min[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal[%d] not unit length: %v", k, p.Material.Name, i, l)
						}
					}
				}
			}
		})
	}
}

func TestPoliceKitDeterminism(t *testing.T) {
	opts := PoliceOptions{Kind: PolicePrecinctBullpen, Seed: 42}
	b1, r1, err := BuildPoliceKit(opts)
	if err != nil {
		t.Fatalf("BuildPoliceKit 1: %v", err)
	}
	b2, r2, err := BuildPoliceKit(opts)
	if err != nil {
		t.Fatalf("BuildPoliceKit 2: %v", err)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", r1, r2)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB bytes not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}

func TestPoliceKitDimensionOverrides(t *testing.T) {
	_, base, err := BuildPoliceKit(PoliceOptions{Kind: PoliceDetectiveDesk, Seed: 3})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, scaled, err := BuildPoliceKit(PoliceOptions{
		Kind:   PoliceDetectiveDesk,
		Width:  3.12,
		Depth:  1.64,
		Height: 2.36,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaled.Width-base.Width*2.0) > 1e-3 {
		t.Errorf("scaled width = %.4f, want ~%.4f", scaled.Width, base.Width*2.0)
	}
	if math.Abs(scaled.Depth-base.Depth*2.0) > 1e-3 {
		t.Errorf("scaled depth = %.4f, want ~%.4f", scaled.Depth, base.Depth*2.0)
	}
	if math.Abs(scaled.Height-base.Height*2.0) > 1e-3 {
		t.Errorf("scaled height = %.4f, want ~%.4f", scaled.Height, base.Height*2.0)
	}
	if math.Abs(scaled.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled prop not grounded at y=0: minY=%v", scaled.Bounds.Min[1])
	}
}

func TestPoliceKitWriteGLB(t *testing.T) {
	out := filepath.Join(t.TempDir(), "nested", "evidence.glb")
	rep, n, err := WritePoliceGLB(out, PoliceOptions{Kind: PoliceEvidenceBoard, Seed: 9})
	if err != nil {
		t.Fatalf("WritePoliceGLB: %v", err)
	}
	if n <= 12 || rep.Meshes == 0 {
		t.Fatalf("unexpected write result: bytes=%d report=%+v", n, rep)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(raw) != n || string(raw[:4]) != "glTF" {
		t.Fatalf("invalid GLB file: len=%d header=%q", len(raw), string(raw[:min(4, len(raw))]))
	}
}

func TestPoliceKitValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts PoliceOptions
	}{
		{"unknown kind", PoliceOptions{Kind: "donut-shop"}},
		{"negative width", PoliceOptions{Kind: PoliceHoldingBench, Width: -1}},
		{"negative depth", PoliceOptions{Kind: PoliceHoldingBench, Depth: -0.5}},
		{"negative height", PoliceOptions{Kind: PoliceHoldingBench, Height: -2}},
		{"nan width", PoliceOptions{Kind: PoliceHoldingBench, Width: math.NaN()}},
		{"inf height", PoliceOptions{Kind: PoliceHoldingBench, Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildPoliceKit(tc.opts); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
