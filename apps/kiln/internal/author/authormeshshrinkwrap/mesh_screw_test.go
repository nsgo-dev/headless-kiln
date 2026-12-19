package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

func TestMeshScrewBuiltInPresets(t *testing.T) {
	presets := []string{"vase", "goblet", "bottle", "column", "spring", "bolt-thread", "nozzle"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshScrewOptions()
			opts.Preset = preset

			b, rep, err := ScrewMeshBuild(opts)
			if err != nil {
				t.Fatalf("ScrewMeshBuild(%s): %v", preset, err)
			}
			if b == nil || len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != 1 {
				t.Fatalf("expected 1 drawable with 1 part")
			}
			m := b.Drawables[0].Parts[0].Mesh
			if rep.Preset != preset {
				t.Errorf("preset = %q, want %q", rep.Preset, preset)
			}
			if rep.Axis != "y" {
				t.Errorf("axis = %q, want y", rep.Axis)
			}
			if rep.Vertices == 0 || rep.Vertices != len(m.Positions) {
				t.Errorf("vertices = %d (mesh %d), want > 0", rep.Vertices, len(m.Positions))
			}
			if rep.Triangles == 0 || rep.Triangles != len(m.Indices)/3 {
				t.Errorf("triangles = %d (mesh %d), want > 0", rep.Triangles, len(m.Indices)/3)
			}
			if len(m.Normals) != len(m.Positions) {
				t.Errorf("normals len %d != positions len %d", len(m.Normals), len(m.Positions))
			}
			if len(m.UVs) != len(m.Positions) {
				t.Errorf("uvs len %d != positions len %d", len(m.UVs), len(m.Positions))
			}
			if len(m.Tangents) != len(m.Positions) {
				t.Errorf("tangents len %d != positions len %d", len(m.Tangents), len(m.Positions))
			}
			// Grounded at y = 0 when Axis == "y".
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Errorf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Errorf("expected positive Y height, got min=%v max=%v", rep.BoundsMin[1], rep.BoundsMax[1])
			}
			// Validate unit normals and index bounds.
			for i, n := range m.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("normal[%d] length = %v, want 1", i, l)
				}
			}
			for i, idx := range m.Indices {
				if int(idx) >= len(m.Positions) {
					t.Fatalf("index[%d] = %d out of range [0, %d)", i, idx, len(m.Positions))
				}
			}
			// Check preset-specific helical defaults.
			switch preset {
			case "spring":
				if rep.Screw <= 0 || rep.Iterations != mscrSpringIterations {
					t.Errorf("spring defaults: screw=%v iter=%d, want >0 and %d", rep.Screw, rep.Iterations, mscrSpringIterations)
				}
			case "bolt-thread":
				if rep.Screw <= 0 || rep.Iterations != mscrBoltIterations {
					t.Errorf("bolt-thread defaults: screw=%v iter=%d, want >0 and %d", rep.Screw, rep.Iterations, mscrBoltIterations)
				}
			default:
				if rep.Screw != 0 || rep.Iterations != 1 {
					t.Errorf("%s defaults: screw=%v iter=%d, want 0 and 1", preset, rep.Screw, rep.Iterations)
				}
			}
		})
	}
}

func TestMeshScrewCustomProfileAndCaps(t *testing.T) {
	optsCapped := DefaultMeshScrewOptions()
	optsCapped.Preset = "custom"
	optsCapped.Profile = "0.5:0,0.2:0.5,0.4:1.0"
	optsCapped.Steps = 24
	optsCapped.CapEnds = true

	_, repCapped, err := ScrewMeshBuild(optsCapped)
	if err != nil {
		t.Fatalf("ScrewMeshBuild(capped): %v", err)
	}
	if repCapped.Preset != "custom" {
		t.Errorf("preset = %q, want custom", repCapped.Preset)
	}
	if math.Abs(repCapped.BoundsMin[1]) > 1e-5 || math.Abs(repCapped.BoundsMax[1]-1.0) > 1e-5 {
		t.Errorf("height bounds = [%v, %v], want [0, 1]", repCapped.BoundsMin[1], repCapped.BoundsMax[1])
	}
	if math.Abs(repCapped.BoundsMax[0]-0.5) > 1e-3 {
		t.Errorf("max radius = %v, want 0.5", repCapped.BoundsMax[0])
	}

	optsUncapped := optsCapped
	optsUncapped.CapEnds = false
	_, repUncapped, err := ScrewMeshBuild(optsUncapped)
	if err != nil {
		t.Fatalf("ScrewMeshBuild(uncapped): %v", err)
	}
	// Two open rings at r=0.5 and r=0.4 add 2*Steps cap triangles when CapEnds=true.
	wantDiff := 2 * optsCapped.Steps
	if repCapped.Triangles-repUncapped.Triangles != wantDiff {
		t.Errorf("cap triangles = %d, want %d (capped=%d uncapped=%d)",
			repCapped.Triangles-repUncapped.Triangles, wantDiff, repCapped.Triangles, repUncapped.Triangles)
	}
}

func TestMeshScrewHelicalPitchAndIterations(t *testing.T) {
	base := DefaultMeshScrewOptions()
	base.Profile = "0.3:0,0.3:0.2"
	base.Steps = 24
	base.Screw = 0
	base.ScrewExplicit = true
	base.Iterations = 1

	_, repBase, err := ScrewMeshBuild(base)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	baseHeight := repBase.BoundsMax[1] - repBase.BoundsMin[1]

	helical := base
	helical.Screw = 0.25
	helical.Iterations = 3

	_, repHelix, err := ScrewMeshBuild(helical)
	if err != nil {
		t.Fatalf("helical build: %v", err)
	}
	helixHeight := repHelix.BoundsMax[1] - repHelix.BoundsMin[1]
	wantHeight := baseHeight + 3*0.25
	if math.Abs(helixHeight-wantHeight) > 1e-5 {
		t.Errorf("helical height = %v, want %v (base=%v + 3*0.25)", helixHeight, wantHeight, baseHeight)
	}
	if repHelix.Iterations != 3 || math.Abs(repHelix.Screw-0.25) > 1e-9 {
		t.Errorf("report screw=%v iter=%d, want 0.25 and 3", repHelix.Screw, repHelix.Iterations)
	}
}

func TestMeshScrewAxes(t *testing.T) {
	for _, tc := range []struct {
		axis      string
		majorAxis int
	}{
		{"x", 0},
		{"y", 1},
		{"z", 2},
	} {
		t.Run(tc.axis, func(t *testing.T) {
			opts := DefaultMeshScrewOptions()
			opts.Profile = "0.1:0,0.1:2.0"
			opts.Axis = tc.axis
			opts.Steps = 16

			_, rep, err := ScrewMeshBuild(opts)
			if err != nil {
				t.Fatalf("ScrewMeshBuild(axis=%s): %v", tc.axis, err)
			}
			if rep.Axis != tc.axis {
				t.Errorf("axis = %q, want %q", rep.Axis, tc.axis)
			}
			extents := [3]float64{
				rep.BoundsMax[0] - rep.BoundsMin[0],
				rep.BoundsMax[1] - rep.BoundsMin[1],
				rep.BoundsMax[2] - rep.BoundsMin[2],
			}
			if math.Abs(extents[tc.majorAxis]-2.0) > 1e-4 {
				t.Errorf("major axis %d extent = %v, want 2.0 (extents=%v)", tc.majorAxis, extents[tc.majorAxis], extents)
			}
			for k := 0; k < 3; k++ {
				if k == tc.majorAxis {
					continue
				}
				if math.Abs(extents[k]-0.2) > 1e-3 {
					t.Errorf("radial axis %d extent = %v, want 0.2 (extents=%v)", k, extents[k], extents)
				}
			}
		})
	}
}

func TestMeshScrewPartialAngleAndScale(t *testing.T) {
	optsFull := DefaultMeshScrewOptions()
	optsFull.Profile = "0.5:0,0.5:1.0"
	optsFull.Steps = 32
	optsFull.CapEnds = false
	optsFull.AngleDeg = 360

	_, repFull, err := ScrewMeshBuild(optsFull)
	if err != nil {
		t.Fatalf("full build: %v", err)
	}

	optsHalf := optsFull
	optsHalf.AngleDeg = 180
	bHalf, repHalf, err := ScrewMeshBuild(optsHalf)
	if err != nil {
		t.Fatalf("half build: %v", err)
	}
	if repHalf.AngleDeg != 180 {
		t.Errorf("angle = %v, want 180", repHalf.AngleDeg)
	}
	// Half circle on Y axis sweeps theta in [0, pi], so z = -r*sin(theta) <= 0.
	if repHalf.BoundsMax[2] > 1e-5 {
		t.Errorf("180-deg half-cylinder BoundsMax[2] = %v, want <= 0", repHalf.BoundsMax[2])
	}
	if repHalf.BoundsMin[2] > -0.49 {
		t.Errorf("180-deg half-cylinder BoundsMin[2] = %v, want ~ -0.5", repHalf.BoundsMin[2])
	}
	if repHalf.Triangles != repFull.Triangles {
		t.Errorf("half triangles = %d, full uncapped = %d (same step count)", repHalf.Triangles, repFull.Triangles)
	}

	// Negative angle sweep (-180) reverses winding and keeps normals outward-facing (dot(pos_radial, normal) > 0).
	optsNeg := optsFull
	optsNeg.AngleDeg = -180
	bNeg, repNeg, err := ScrewMeshBuild(optsNeg)
	if err != nil {
		t.Fatalf("negative angle build: %v", err)
	}
	if repNeg.BoundsMin[2] < -1e-5 {
		t.Errorf("-180-deg half-cylinder BoundsMin[2] = %v, want >= 0", repNeg.BoundsMin[2])
	}
	mNeg := bNeg.Drawables[0].Parts[0].Mesh
	for i := range mNeg.Positions {
		p := mNeg.Positions[i]
		n := mNeg.Normals[i]
		if p.X*n.X+p.Z*n.Z <= 0 {
			t.Fatalf("vertex %d normal (%v) points inward at pos (%v)", i, n, p)
		}
	}
	_ = bHalf

	// Scale = 2.0 doubles dimensions.
	optsScaled := optsFull
	optsScaled.Scale = 2.0
	_, repScaled, err := ScrewMeshBuild(optsScaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs((repScaled.BoundsMax[1]-repScaled.BoundsMin[1])-2.0) > 1e-4 {
		t.Errorf("scaled height = %v, want 2.0", repScaled.BoundsMax[1]-repScaled.BoundsMin[1])
	}
}

func TestMeshScrewGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "vase1.glb")
	out2 := filepath.Join(dir, "vase2.glb")

	opts := DefaultMeshScrewOptions()
	opts.Preset = "vase"
	opts.Steps = 24

	rep1, err := ScrewMeshGLB(out1, opts)
	if err != nil {
		t.Fatalf("ScrewMeshGLB(1): %v", err)
	}
	rep2, err := ScrewMeshGLB(out2, opts)
	if err != nil {
		t.Fatalf("ScrewMeshGLB(2): %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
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

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "vase1.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS: %v", err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		t.Fatalf("loaded GLB has errors: %v", ds)
	}
	var loadedVerts, loadedTris int
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			loadedVerts += len(p.Mesh.Positions)
			loadedTris += len(p.Mesh.Indices) / 3
		}
	}
	if loadedVerts != rep1.Vertices || loadedTris != rep1.Triangles {
		t.Errorf("round-trip mismatch: loaded (%d verts, %d tris) != report (%d verts, %d tris)",
			loadedVerts, loadedTris, rep1.Vertices, rep1.Triangles)
	}
}

func TestMeshScrewInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshScrewOptions)
	}{
		{"unknown preset", func(o *MeshScrewOptions) { o.Preset = "teapot" }},
		{"custom without profile", func(o *MeshScrewOptions) { o.Preset = "custom"; o.Profile = "" }},
		{"single point profile", func(o *MeshScrewOptions) { o.Profile = "0.5:0" }},
		{"negative radius", func(o *MeshScrewOptions) { o.Profile = "-0.5:0,0.5:1" }},
		{"all zero radius", func(o *MeshScrewOptions) { o.Profile = "0:0,0:1" }},
		{"malformed profile", func(o *MeshScrewOptions) { o.Profile = "0.5,0;0.5,1" }},
		{"bad axis", func(o *MeshScrewOptions) { o.Axis = "w" }},
		{"steps too low", func(o *MeshScrewOptions) { o.Steps = 2 }},
		{"steps too high", func(o *MeshScrewOptions) { o.Steps = 257 }},
		{"angle zero", func(o *MeshScrewOptions) { o.AngleDeg = 0 }},
		{"angle out of range", func(o *MeshScrewOptions) { o.AngleDeg = 400 }},
		{"iterations negative", func(o *MeshScrewOptions) { o.Iterations = -1 }},
		{"iterations too high", func(o *MeshScrewOptions) { o.Iterations = 33 }},
		{"scale zero", func(o *MeshScrewOptions) { o.Scale = 0 }},
		{"scale negative", func(o *MeshScrewOptions) { o.Scale = -1 }},
		{"bad color", func(o *MeshScrewOptions) { o.Color = "#12345" }},
		{"metallic negative", func(o *MeshScrewOptions) { o.Metallic = -0.1 }},
		{"metallic over 1", func(o *MeshScrewOptions) { o.Metallic = 1.5 }},
		{"roughness negative", func(o *MeshScrewOptions) { o.Roughness = -0.1 }},
		{"roughness over 1", func(o *MeshScrewOptions) { o.Roughness = 1.2 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshScrewOptions()
			tc.mutate(&opts)
			if _, _, err := ScrewMeshBuild(opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := ScrewMeshGLB("", DefaultMeshScrewOptions()); err == nil {
		t.Errorf("expected error for empty output path")
	}
}
