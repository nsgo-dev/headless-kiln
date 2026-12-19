package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBasketballAllPresets(t *testing.T) {
	presets := []string{"arena", "streetball", "driveway", "court", "arcade"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshBasketballOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshBasketball(opts)
			if err != nil {
				t.Fatalf("BuildMeshBasketball(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=7 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive LED material for %s with shotClock=true", preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildBasketballOptionsToggles(t *testing.T) {
	base := DefaultMeshBasketballOptions()
	base.Preset = "arena"
	_, repFull, err := BuildMeshBasketball(base)
	if err != nil {
		t.Fatalf("arena full: %v", err)
	}

	noClock := base
	noClock.ShotClock = false
	_, repNoClock, err := BuildMeshBasketball(noClock)
	if err != nil {
		t.Fatalf("arena no shotClock: %v", err)
	}
	if repNoClock.HasEmissive {
		t.Fatalf("expected HasEmissive=false when shotClock=false")
	}
	if repFull.Triangles <= repNoClock.Triangles {
		t.Fatalf("expected shotClock to add triangles: full=%d noClock=%d", repFull.Triangles, repNoClock.Triangles)
	}

	noBall := base
	noBall.Ball = false
	_, repNoBall, err := BuildMeshBasketball(noBall)
	if err != nil {
		t.Fatalf("arena no ball: %v", err)
	}
	if repFull.Triangles <= repNoBall.Triangles {
		t.Fatalf("expected ball to add triangles: full=%d noBall=%d", repFull.Triangles, repNoBall.Triangles)
	}

	coarse := base
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshBasketball(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshBasketball(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildBasketballDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "hoop_a.glb")
	outB := filepath.Join(dir, "hoop_b.glb")
	outC := filepath.Join(dir, "hoop_c.glb")

	opts := DefaultMeshBasketballOptions()
	opts.Preset = "court"
	opts.PostColor = "#22262e"
	opts.PadColor = "#8c1d18"
	opts.GlassColor = "#c8e4f4"
	opts.RimColor = "#f04c10"
	opts.NetColor = "#f5f7fa"
	opts.BallColor = "#d8641c"
	opts.Seed = 19

	repA, err := WriteMeshBasketballGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBasketballGLB A: %v", err)
	}
	repB, err := WriteMeshBasketballGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBasketballGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 77
	if _, err := WriteMeshBasketballGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBasketballGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildBasketballValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBasketballOptions)
	}{
		{"bad preset", func(o *MeshBasketballOptions) { o.Preset = "soccer" }},
		{"zero height", func(o *MeshBasketballOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshBasketballOptions) { o.Height = -2.0 }},
		{"nan height", func(o *MeshBasketballOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshBasketballOptions) { o.Height = math.Inf(1) }},
		{"zero backboard width", func(o *MeshBasketballOptions) { o.BackboardWidth = 0 }},
		{"neg backboard height", func(o *MeshBasketballOptions) { o.BackboardHeight = -1 }},
		{"zero rim radius", func(o *MeshBasketballOptions) { o.RimRadius = 0 }},
		{"low segments", func(o *MeshBasketballOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshBasketballOptions) { o.Segments = 49 }},
		{"bad post color", func(o *MeshBasketballOptions) { o.PostColor = "black" }},
		{"bad pad color", func(o *MeshBasketballOptions) { o.PadColor = "#12345" }},
		{"bad glass color", func(o *MeshBasketballOptions) { o.GlassColor = "#zzzzzz" }},
		{"bad rim color", func(o *MeshBasketballOptions) { o.RimColor = "orange" }},
		{"bad net color", func(o *MeshBasketballOptions) { o.NetColor = "#fff" }},
		{"bad ball color", func(o *MeshBasketballOptions) { o.BallColor = "brown" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBasketballOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBasketball(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBasketballGLB("   ", DefaultMeshBasketballOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
