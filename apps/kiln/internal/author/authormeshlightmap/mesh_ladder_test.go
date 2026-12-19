package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLadderAllStyles(t *testing.T) {
	styles := []struct {
		name      string
		wantMats  int
		minZDepth float64
	}{
		{name: "wood", wantMats: 3, minZDepth: 0.05},
		{name: "steel", wantMats: 3, minZDepth: 0.15},
		{name: "caged", wantMats: 3, minZDepth: 0.55},
		{name: "rope", wantMats: 2, minZDepth: 0.03},
		{name: "step", wantMats: 3, minZDepth: 0.45},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLadderOptions()
			opts.Style = tc.name
			opts.Height = 3.0
			opts.Width = 0.5

			built, rep, err := BuildMeshLadder(opts)
			if err != nil {
				t.Fatalf("BuildMeshLadder(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry: %+v", rep)
			}
			if len(rep.Materials) != tc.wantMats {
				t.Fatalf("materials = %v (len %d), want %d", rep.Materials, len(rep.Materials), tc.wantMats)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0, got BoundsMin[1]=%g", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.92 || rep.BoundsMax[1] > opts.Height*1.08 {
				t.Fatalf("unexpected height BoundsMax[1]=%g for target %g", rep.BoundsMax[1], opts.Height)
			}
			zDepth := rep.BoundsMax[2] - rep.BoundsMin[2]
			if zDepth < tc.minZDepth {
				t.Fatalf("expected Z depth >= %g, got %g", tc.minZDepth, zDepth)
			}

			// Verify unit normals, finite UVs, and valid indices on every part.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("part %d vert %d non-unit normal len=%g", pi, vi, l)
					}
				}
				for vi, uv := range m.UVs {
					if !mldrIsFinite(float64(uv.X)) || !mldrIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %+v", pi, vi, uv)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index %d out of range (%d >= %d)", pi, ii, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through GLB export + gltf.Load.
			outPath := filepath.Join(dir, "ladder_"+tc.name+".glb")
			wrep, err := WriteMeshLadderGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshLadderGLB(%s): %v", tc.name, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != tc.wantMats {
				t.Fatalf("gltf materials = %d, want %d", len(g.Materials), tc.wantMats)
			}
			if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) != tc.wantMats {
				t.Fatalf("unexpected gltf primitives: %+v", g.Meshes)
			}
		})
	}
}

func TestMeshLadderRungsAutoVsExplicit(t *testing.T) {
	autoOpts := DefaultMeshLadderOptions()
	autoOpts.Style = "wood"
	autoOpts.Height = 3.0
	autoOpts.Rungs = 0

	_, autoRep, err := BuildMeshLadder(autoOpts)
	if err != nil {
		t.Fatalf("auto rungs: %v", err)
	}
	if autoRep.Rungs != 10 {
		t.Fatalf("expected 10 auto rungs for 3.0m height, got %d", autoRep.Rungs)
	}
	if autoRep.RungSpacing < 0.22 || autoRep.RungSpacing > 0.35 {
		t.Fatalf("unexpected auto rung spacing: %g", autoRep.RungSpacing)
	}

	expOpts := autoOpts
	expOpts.Rungs = 14
	_, expRep, err := BuildMeshLadder(expOpts)
	if err != nil {
		t.Fatalf("explicit rungs: %v", err)
	}
	if expRep.Rungs != 14 {
		t.Fatalf("expected 14 rungs, got %d", expRep.Rungs)
	}
	if expRep.Triangles <= autoRep.Triangles {
		t.Fatalf("expected more triangles with 14 rungs (%d) than 10 rungs (%d)", expRep.Triangles, autoRep.Triangles)
	}
	if expRep.RungSpacing >= autoRep.RungSpacing {
		t.Fatalf("expected tighter rung spacing with 14 rungs (%g) than 10 rungs (%g)", expRep.RungSpacing, autoRep.RungSpacing)
	}
}

func TestMeshLadderLeanAngle(t *testing.T) {
	for _, style := range []string{"wood", "steel"} {
		straight := DefaultMeshLadderOptions()
		straight.Style = style
		straight.Height = 3.0
		straight.Lean = 0
		_, sRep, err := BuildMeshLadder(straight)
		if err != nil {
			t.Fatalf("%s straight: %v", style, err)
		}

		leaned := straight
		leaned.Lean = 18.0
		_, lRep, err := BuildMeshLadder(leaned)
		if err != nil {
			t.Fatalf("%s leaned: %v", style, err)
		}
		if math.Abs(lRep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s leaned not grounded at Y=0: %g", style, lRep.BoundsMin[1])
		}
		sZ := sRep.BoundsMax[2] - sRep.BoundsMin[2]
		lZ := lRep.BoundsMax[2] - lRep.BoundsMin[2]
		if lZ <= sZ+0.5 {
			t.Fatalf("%s leaned Z extent (%g) should exceed straight (%g) by > 0.5m", style, lZ, sZ)
		}
		if lRep.BoundsMax[1] < 2.85 || lRep.BoundsMax[1] > 3.25 {
			t.Fatalf("%s leaned height = %g, want near 3.0m", style, lRep.BoundsMax[1])
		}
	}
}

func TestMeshLadderBracketsAndCage(t *testing.T) {
	noBr := DefaultMeshLadderOptions()
	noBr.Style = "steel"
	noBr.Brackets = false
	_, nbRep, err := BuildMeshLadder(noBr)
	if err != nil {
		t.Fatalf("steel no brackets: %v", err)
	}
	if nbRep.Brackets {
		t.Fatalf("expected Brackets=false in report")
	}

	withBr := noBr
	withBr.Brackets = true
	_, wbRep, err := BuildMeshLadder(withBr)
	if err != nil {
		t.Fatalf("steel with brackets: %v", err)
	}
	if !wbRep.Brackets || wbRep.Triangles <= nbRep.Triangles {
		t.Fatalf("expected brackets to add geometry: noBr=%d withBr=%d", nbRep.Triangles, wbRep.Triangles)
	}
	if wbRep.BoundsMin[2] >= nbRep.BoundsMin[2]-0.1 {
		t.Fatalf("expected brackets to extend toward -Z: noBr=%g withBr=%g", nbRep.BoundsMin[2], wbRep.BoundsMin[2])
	}

	caged := withBr
	caged.Style = "caged"
	_, cgRep, err := BuildMeshLadder(caged)
	if err != nil {
		t.Fatalf("caged: %v", err)
	}
	if cgRep.BoundsMax[2] <= wbRep.BoundsMax[2]+0.4 {
		t.Fatalf("expected safety cage hoops to protrude toward +Z: steel=%g caged=%g", wbRep.BoundsMax[2], cgRep.BoundsMax[2])
	}
}

func TestMeshLadderDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"wood", "rope"} {
		opts := DefaultMeshLadderOptions()
		opts.Style = style
		opts.Seed = 42

		p1 := filepath.Join(dir, style+"_a.glb")
		p2 := filepath.Join(dir, style+"_b.glb")
		if _, err := WriteMeshLadderGLB(p1, opts); err != nil {
			t.Fatalf("%s run 1: %v", style, err)
		}
		if _, err := WriteMeshLadderGLB(p2, opts); err != nil {
			t.Fatalf("%s run 2: %v", style, err)
		}
		b1, _ := os.ReadFile(p1)
		b2, _ := os.ReadFile(p2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s GLB output is not deterministic for same seed", style)
		}

		optsDiff := opts
		optsDiff.Seed = 99
		p3 := filepath.Join(dir, style+"_c.glb")
		if _, err := WriteMeshLadderGLB(p3, optsDiff); err != nil {
			t.Fatalf("%s run 3: %v", style, err)
		}
		b3, _ := os.ReadFile(p3)
		if bytes.Equal(b1, b3) {
			t.Fatalf("%s GLB output should vary with different seed", style)
		}
	}
}

func TestMeshLadderCustomColors(t *testing.T) {
	opts := DefaultMeshLadderOptions()
	opts.Style = "wood"
	opts.RailColor = "#ff0000"
	opts.RungColor = "#00ff00"

	built, _, err := BuildMeshLadder(opts)
	if err != nil {
		t.Fatalf("BuildMeshLadder custom colors: %v", err)
	}
	railCol := built.Drawables[0].Parts[0].Material.BaseColor
	rungCol := built.Drawables[0].Parts[1].Material.BaseColor
	if railCol.X < 0.99 || railCol.Y > 0.01 || railCol.Z > 0.01 {
		t.Fatalf("unexpected rail color: %+v", railCol)
	}
	if rungCol.X > 0.01 || rungCol.Y < 0.99 || rungCol.Z > 0.01 {
		t.Fatalf("unexpected rung color: %+v", rungCol)
	}
}

func TestMeshLadderValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshLadderOptions)
	}{
		{"bad style", func(o *MeshLadderOptions) { o.Style = "bamboo" }},
		{"height too small", func(o *MeshLadderOptions) { o.Height = 0.2 }},
		{"height too large", func(o *MeshLadderOptions) { o.Height = 50 }},
		{"height nan", func(o *MeshLadderOptions) { o.Height = math.NaN() }},
		{"width too small", func(o *MeshLadderOptions) { o.Width = 0.1 }},
		{"width too large", func(o *MeshLadderOptions) { o.Width = 3.0 }},
		{"rungs negative", func(o *MeshLadderOptions) { o.Rungs = -1 }},
		{"rungs one", func(o *MeshLadderOptions) { o.Rungs = 1 }},
		{"rungs too many", func(o *MeshLadderOptions) { o.Rungs = 101 }},
		{"lean negative", func(o *MeshLadderOptions) { o.Lean = -5 }},
		{"lean too steep", func(o *MeshLadderOptions) { o.Lean = 30 }},
		{"lean on caged", func(o *MeshLadderOptions) { o.Style = "caged"; o.Lean = 10 }},
		{"lean on rope", func(o *MeshLadderOptions) { o.Style = "rope"; o.Lean = 10 }},
		{"lean on step", func(o *MeshLadderOptions) { o.Style = "step"; o.Lean = 10 }},
		{"bad rail color", func(o *MeshLadderOptions) { o.RailColor = "red" }},
		{"bad rung color", func(o *MeshLadderOptions) { o.RungColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLadderOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshLadder(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshLadderGLB("", DefaultMeshLadderOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
