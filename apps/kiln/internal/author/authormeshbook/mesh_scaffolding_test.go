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

func mscfAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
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
				if !mscfIsFinite(float64(v.X)) || !mscfIsFinite(float64(v.Y)) || !mscfIsFinite(float64(v.Z)) {
					t.Fatalf("non-finite position at vertex %d: %+v", i, v)
				}
			}
			for i, n := range m.Normals {
				if !mscfIsFinite(float64(n.X)) || !mscfIsFinite(float64(n.Y)) || !mscfIsFinite(float64(n.Z)) {
					t.Fatalf("non-finite normal at vertex %d: %+v", i, n)
				}
				length := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(length-1.0) > 1e-3 {
					t.Fatalf("non-unit normal at vertex %d: %+v (len=%g)", i, n, length)
				}
			}
			for i, uv := range m.UVs {
				if !mscfIsFinite(float64(uv.X)) || !mscfIsFinite(float64(uv.Y)) {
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

func TestMeshScaffoldingAllStylesGrounded(t *testing.T) {
	styles := []string{"steel", "timber", "bamboo", "rolling", "stage"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshScaffoldingOptions()
			opts.Style = style

			built, rep, err := BuildMeshScaffolding(opts)
			if err != nil {
				t.Fatalf("BuildMeshScaffolding(%s): %v", style, err)
			}
			mscfAssertValidBuilt(t, built)

			if rep.Style != style || rep.Bays != 2 || rep.Floors != 2 {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-zero geometry: %+v", rep)
			}
			if rep.Materials < 2 {
				t.Fatalf("expected multi-material output, got %d", rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s BoundsMin[1]=%g, want ~0", style, rep.BoundsMin[1])
			}
			wantMinTop := float64(opts.Floors) * opts.FloorHeight
			if rep.BoundsMax[1] < wantMinTop {
				t.Fatalf("%s BoundsMax[1]=%g, want >= %g", style, rep.BoundsMax[1], wantMinTop)
			}
		})
	}
}

func TestMeshScaffoldingBaysAndFloorsScaling(t *testing.T) {
	baseOpts := DefaultMeshScaffoldingOptions()
	baseOpts.Style = "steel"
	baseOpts.Bays = 1
	baseOpts.Floors = 1
	_, r11, err := BuildMeshScaffolding(baseOpts)
	if err != nil {
		t.Fatalf("1x1 build: %v", err)
	}

	wideOpts := baseOpts
	wideOpts.Bays = 4
	_, r41, err := BuildMeshScaffolding(wideOpts)
	if err != nil {
		t.Fatalf("4x1 build: %v", err)
	}
	if r41.Triangles <= r11.Triangles {
		t.Fatalf("expected more bays to increase triangles: 4-bay=%d <= 1-bay=%d", r41.Triangles, r11.Triangles)
	}
	span1 := r11.BoundsMax[0] - r11.BoundsMin[0]
	span4 := r41.BoundsMax[0] - r41.BoundsMin[0]
	if span4 <= span1+2.0*baseOpts.BayWidth {
		t.Fatalf("expected 4-bay X span (%g) to be much wider than 1-bay (%g)", span4, span1)
	}

	tallOpts := baseOpts
	tallOpts.Floors = 4
	_, r14, err := BuildMeshScaffolding(tallOpts)
	if err != nil {
		t.Fatalf("1x4 build: %v", err)
	}
	if r14.Triangles <= r11.Triangles {
		t.Fatalf("expected more floors to increase triangles: 4-floor=%d <= 1-floor=%d", r14.Triangles, r11.Triangles)
	}
	if r14.BoundsMax[1] <= r11.BoundsMax[1]+2.0*baseOpts.FloorHeight {
		t.Fatalf("expected 4-floor height (%g) to exceed 1-floor (%g)", r14.BoundsMax[1], r11.BoundsMax[1])
	}
}

func TestMeshScaffoldingLadderAndRailsToggles(t *testing.T) {
	styles := []string{"steel", "timber", "bamboo", "rolling", "stage"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			bare := DefaultMeshScaffoldingOptions()
			bare.Style = style
			bare.Ladder = false
			bare.Rails = false
			bBare, rBare, err := BuildMeshScaffolding(bare)
			if err != nil {
				t.Fatalf("bare build: %v", err)
			}
			mscfAssertValidBuilt(t, bBare)

			withLadder := bare
			withLadder.Ladder = true
			bLad, rLad, err := BuildMeshScaffolding(withLadder)
			if err != nil {
				t.Fatalf("ladder build: %v", err)
			}
			mscfAssertValidBuilt(t, bLad)
			if rLad.Triangles <= rBare.Triangles {
				t.Fatalf("%s: expected ladder to add triangles (%d <= %d)", style, rLad.Triangles, rBare.Triangles)
			}

			withRails := bare
			withRails.Rails = true
			bRails, rRails, err := BuildMeshScaffolding(withRails)
			if err != nil {
				t.Fatalf("rails build: %v", err)
			}
			mscfAssertValidBuilt(t, bRails)
			if rRails.Triangles <= rBare.Triangles {
				t.Fatalf("%s: expected rails to add triangles (%d <= %d)", style, rRails.Triangles, rBare.Triangles)
			}
			if rRails.BoundsMax[1] <= rBare.BoundsMax[1]+0.3 {
				t.Fatalf("%s: expected rails to raise top height (%g <= %g)", style, rRails.BoundsMax[1], rBare.BoundsMax[1])
			}
		})
	}
}

func TestMeshScaffoldingDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "scaf1.glb")
	out2 := filepath.Join(dir, "scaf2.glb")
	out3 := filepath.Join(dir, "scaf3.glb")

	opts := DefaultMeshScaffoldingOptions()
	opts.Style = "stage"
	opts.Bays = 2
	opts.Floors = 2
	opts.Seed = 42
	opts.FrameColor = "#aeb4ba"
	opts.PlankColor = "#333840"

	rep1, err := WriteMeshScaffoldingGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshScaffoldingGLB 1: %v", err)
	}
	rep2, err := WriteMeshScaffoldingGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshScaffoldingGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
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
		t.Fatal("expected byte-identical GLB output for identical options and seed")
	}

	// Different seed should alter plank micro-variation deterministically.
	optsDiff := opts
	optsDiff.Seed = 999
	if _, err := WriteMeshScaffoldingGLB(out3, optsDiff); err != nil {
		t.Fatalf("WriteMeshScaffoldingGLB 3: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read out3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatal("expected different seed to produce distinct plank variation")
	}

	gdoc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 3 {
		t.Fatalf("expected 3 PBR materials (frame, planks, accent), got %d", len(gdoc.Materials))
	}
	if len(gdoc.Meshes) == 0 {
		t.Fatal("expected non-empty gltf meshes")
	}
}

func TestMeshScaffoldingValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshScaffoldingOptions)
	}{
		{"unknown style", func(o *MeshScaffoldingOptions) { o.Style = "concrete" }},
		{"bays too low", func(o *MeshScaffoldingOptions) { o.Bays = 0 }},
		{"bays too high", func(o *MeshScaffoldingOptions) { o.Bays = 7 }},
		{"floors too low", func(o *MeshScaffoldingOptions) { o.Floors = 0 }},
		{"floors too high", func(o *MeshScaffoldingOptions) { o.Floors = 7 }},
		{"zero bay width", func(o *MeshScaffoldingOptions) { o.BayWidth = 0 }},
		{"negative depth", func(o *MeshScaffoldingOptions) { o.Depth = -1 }},
		{"nan floor height", func(o *MeshScaffoldingOptions) { o.FloorHeight = math.NaN() }},
		{"bad frame color", func(o *MeshScaffoldingOptions) { o.FrameColor = "red" }},
		{"bad plank color", func(o *MeshScaffoldingOptions) { o.PlankColor = "#12345z" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshScaffoldingOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshScaffolding(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshScaffoldingGLB("", DefaultMeshScaffoldingOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
