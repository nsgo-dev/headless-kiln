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

func mstrAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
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
				t.Fatalf("drawable %d part %d has empty mesh", di, pi)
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
				if !mstrIsFinite(float64(v.X)) || !mstrIsFinite(float64(v.Y)) || !mstrIsFinite(float64(v.Z)) {
					t.Fatalf("non-finite position at vertex %d: %+v", i, v)
				}
			}
			for i, n := range m.Normals {
				if !mstrIsFinite(float64(n.X)) || !mstrIsFinite(float64(n.Y)) || !mstrIsFinite(float64(n.Z)) {
					t.Fatalf("non-finite normal at vertex %d: %+v", i, n)
				}
				length := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(length-1.0) > 1e-3 {
					t.Fatalf("non-unit normal at vertex %d: %+v (len=%g)", i, n, length)
				}
			}
			for i, uv := range m.UVs {
				if !mstrIsFinite(float64(uv.X)) || !mstrIsFinite(float64(uv.Y)) {
					t.Fatalf("non-finite UV at vertex %d: %+v", i, uv)
				}
			}
			for _, idx := range m.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("index %d out of range [0, %d)", idx, nVerts)
				}
			}
		}
	}
}

func TestMeshStairsAllLayoutsGrounded(t *testing.T) {
	layouts := []string{"straight", "l-turn", "u-turn", "spiral"}
	for _, layout := range layouts {
		t.Run(layout, func(t *testing.T) {
			opts := DefaultMeshStairsOptions()
			opts.Layout = layout
			opts.Steps = 12
			opts.Width = 1.6
			opts.Height = 3.0
			opts.Depth = 0.3
			opts.Solid = true
			opts.Railings = false

			built, rep, err := BuildMeshStairs(opts)
			if err != nil {
				t.Fatalf("BuildMeshStairs(%s): %v", layout, err)
			}
			mstrAssertValidBuilt(t, built)

			if rep.Layout != layout || rep.Steps != 12 {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-zero geometry: %+v", rep)
			}
			if math.Abs(rep.StepRise-0.25) > 1e-6 {
				t.Fatalf("StepRise=%g, want 0.25", rep.StepRise)
			}
			if rep.StepRun <= 0 {
				t.Fatalf("StepRun=%g, want > 0", rep.StepRun)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s BoundsMin[1]=%g, want ~0", layout, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-5 {
				t.Fatalf("%s BoundsMax[1]=%g, want ~%g", layout, rep.BoundsMax[1], opts.Height)
			}
			if len(built.Drawables[0].Parts) != 1 || built.Drawables[0].Parts[0].Material.Name != "stairs" {
				t.Fatalf("expected single 'stairs' material part, got %d", len(built.Drawables[0].Parts))
			}
		})
	}
}

func TestMeshStairsRailingsAndFloatingTreads(t *testing.T) {
	for _, layout := range []string{"straight", "l-turn", "u-turn", "spiral"} {
		t.Run(layout, func(t *testing.T) {
			baseOpts := DefaultMeshStairsOptions()
			baseOpts.Layout = layout
			_, baseRep, err := BuildMeshStairs(baseOpts)
			if err != nil {
				t.Fatalf("base build: %v", err)
			}

			railOpts := baseOpts
			railOpts.Railings = true
			railBuilt, railRep, err := BuildMeshStairs(railOpts)
			if err != nil {
				t.Fatalf("rail build: %v", err)
			}
			mstrAssertValidBuilt(t, railBuilt)

			if railRep.Triangles <= baseRep.Triangles {
				t.Fatalf("%s: railings did not increase triangles (%d <= %d)", layout, railRep.Triangles, baseRep.Triangles)
			}
			if !railRep.Railings {
				t.Fatalf("%s: expected Railings=true in report", layout)
			}
			parts := railBuilt.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("%s: expected 2 parts (stairs + railing), got %d", layout, len(parts))
			}
			if parts[1].Material.Name != "railing" {
				t.Fatalf("%s: expected second material 'railing', got %q", layout, parts[1].Material.Name)
			}
			if railRep.BoundsMax[1] <= baseRep.BoundsMax[1] {
				t.Fatalf("%s: railings should extend above stair top (%g <= %g)", layout, railRep.BoundsMax[1], baseRep.BoundsMax[1])
			}

			openOpts := baseOpts
			openOpts.Solid = false
			openBuilt, openRep, err := BuildMeshStairs(openOpts)
			if err != nil {
				t.Fatalf("open tread build: %v", err)
			}
			mstrAssertValidBuilt(t, openBuilt)
			if openRep.Solid {
				t.Fatalf("%s: expected Solid=false in report", layout)
			}
			if math.Abs(openRep.BoundsMax[1]-openOpts.Height) > 1e-5 {
				t.Fatalf("%s: open tread BoundsMax[1]=%g, want %g", layout, openRep.BoundsMax[1], openOpts.Height)
			}
			if layout != "spiral" && openRep.BoundsMin[1] <= 0.05 {
				t.Fatalf("%s: floating treads should be above Y=0, got BoundsMin[1]=%g", layout, openRep.BoundsMin[1])
			}
		})
	}
}

func TestMeshStairsDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "stairs1.glb")
	out2 := filepath.Join(dir, "stairs2.glb")

	opts := DefaultMeshStairsOptions()
	opts.Layout = "u-turn"
	opts.Steps = 10
	opts.Railings = true

	rep1, err := WriteMeshStairsGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshStairsGLB 1: %v", err)
	}
	rep2, err := WriteMeshStairsGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshStairsGLB 2: %v", err)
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
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("expected 2 materials in GLB, got %d", len(doc.Materials))
	}
}

func TestMeshStairsInvalidOptions(t *testing.T) {
	base := DefaultMeshStairsOptions()

	cases := []struct {
		name   string
		mutate func(*MeshStairsOptions)
	}{
		{"steps_lt_2", func(o *MeshStairsOptions) { o.Steps = 1 }},
		{"steps_gt_128", func(o *MeshStairsOptions) { o.Steps = 129 }},
		{"width_zero", func(o *MeshStairsOptions) { o.Width = 0 }},
		{"width_neg", func(o *MeshStairsOptions) { o.Width = -1 }},
		{"height_zero", func(o *MeshStairsOptions) { o.Height = 0 }},
		{"depth_neg", func(o *MeshStairsOptions) { o.Depth = -0.2 }},
		{"unknown_layout", func(o *MeshStairsOptions) { o.Layout = "zigzag" }},
		{"spiral_deg_zero", func(o *MeshStairsOptions) { o.Layout = "spiral"; o.SpiralDeg = 0 }},
		{"bad_color", func(o *MeshStairsOptions) { o.Color = "notacolor" }},
		{"bad_rail_color", func(o *MeshStairsOptions) { o.RailColor = "#12345" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := BuildMeshStairs(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
