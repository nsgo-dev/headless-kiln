package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildJetskiAllPresets(t *testing.T) {
	presets := []struct {
		name       string
		minSubmesh int
	}{
		{"racing", 6},
		{"standup", 6},
		{"rescue", 6},
		{"touring", 7},
		{"hydrofoil", 7},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshJetskiOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshJetski(opts)
			if err != nil {
				t.Fatalf("BuildMeshJetski(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minSubmesh || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected at least %d submeshes for %s, got %d", tc.minSubmesh, tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", tc.name, rep.BoundsMax)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildJetskiParameters(t *testing.T) {
	// Sponsons toggle adds geometry.
	withSponsons := DefaultMeshJetskiOptions()
	withSponsons.Sponsons = true
	_, repWith, err := BuildMeshJetski(withSponsons)
	if err != nil {
		t.Fatalf("with sponsons: %v", err)
	}

	noSponsons := withSponsons
	noSponsons.Sponsons = false
	_, repNo, err := BuildMeshJetski(noSponsons)
	if err != nil {
		t.Fatalf("without sponsons: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected sponsons to add geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repNo.Vertices, repNo.Triangles)
	}

	// Higher segments increases triangle count.
	fine := DefaultMeshJetskiOptions()
	fine.Preset = "touring"
	fine.Segments = 32
	_, repFine, err := BuildMeshJetski(fine)
	if err != nil {
		t.Fatalf("fine touring: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshJetski(coarse)
	if err != nil {
		t.Fatalf("coarse touring: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}

	// Rescue preset extends significantly further aft due to rear rescue sled board.
	racingOpts := DefaultMeshJetskiOptions()
	racingOpts.Preset = "racing"
	_, repRacing, err := BuildMeshJetski(racingOpts)
	if err != nil {
		t.Fatalf("racing: %v", err)
	}
	rescueOpts := DefaultMeshJetskiOptions()
	rescueOpts.Preset = "rescue"
	_, repRescue, err := BuildMeshJetski(rescueOpts)
	if err != nil {
		t.Fatalf("rescue: %v", err)
	}
	racingLen := repRacing.BoundsMax[2] - repRacing.BoundsMin[2]
	rescueLen := repRescue.BoundsMax[2] - repRescue.BoundsMin[2]
	if rescueLen <= racingLen*1.25 {
		t.Fatalf("expected rescue preset with rear sled to be substantially longer than racing: rescue=%.2f racing=%.2f",
			rescueLen, racingLen)
	}

	// Steer angle changes geometry deterministically.
	dir := t.TempDir()
	straight := DefaultMeshJetskiOptions()
	straight.SteerAngle = 0
	turned := straight
	turned.SteerAngle = 25
	outStraight := filepath.Join(dir, "straight.glb")
	outTurned := filepath.Join(dir, "turned.glb")
	if _, err := WriteMeshJetskiGLB(outStraight, straight); err != nil {
		t.Fatalf("write straight: %v", err)
	}
	if _, err := WriteMeshJetskiGLB(outTurned, turned); err != nil {
		t.Fatalf("write turned: %v", err)
	}
	bStraight, _ := os.ReadFile(outStraight)
	bTurned, _ := os.ReadFile(outTurned)
	if bytes.Equal(bStraight, bTurned) {
		t.Fatalf("expected non-zero steer-angle to produce distinct GLB bytes")
	}
}

func TestBuildJetskiDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "jetski_a.glb")
	outB := filepath.Join(dir, "jetski_b.glb")
	outC := filepath.Join(dir, "jetski_c.glb")

	opts := DefaultMeshJetskiOptions()
	opts.Preset = "hydrofoil"
	opts.Length = 2.80
	opts.Width = 1.02
	opts.Height = 1.28
	opts.SteerAngle = -15
	opts.HullColor = "#12161e"
	opts.DeckColor = "#243042"
	opts.AccentColor = "#00e5ff"
	opts.SeatColor = "#1b1e24"
	opts.TrimColor = "#9aa6b4"
	opts.Seed = 42

	repA, err := WriteMeshJetskiGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshJetskiGLB A: %v", err)
	}
	repB, err := WriteMeshJetskiGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshJetskiGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshJetskiGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshJetskiGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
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

func TestBuildJetskiValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshJetskiOptions)
	}{
		{"bad preset", func(o *MeshJetskiOptions) { o.Preset = "kayak" }},
		{"neg length", func(o *MeshJetskiOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshJetskiOptions) { o.Length = math.NaN() }},
		{"inf length", func(o *MeshJetskiOptions) { o.Length = math.Inf(1) }},
		{"neg width", func(o *MeshJetskiOptions) { o.Width = -0.5 }},
		{"neg height", func(o *MeshJetskiOptions) { o.Height = -0.5 }},
		{"low steer", func(o *MeshJetskiOptions) { o.SteerAngle = -45 }},
		{"high steer", func(o *MeshJetskiOptions) { o.SteerAngle = 45 }},
		{"nan steer", func(o *MeshJetskiOptions) { o.SteerAngle = math.NaN() }},
		{"low segments", func(o *MeshJetskiOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshJetskiOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshJetskiOptions) { o.HullColor = "blue" }},
		{"bad deck color", func(o *MeshJetskiOptions) { o.DeckColor = "#12345" }},
		{"bad accent color", func(o *MeshJetskiOptions) { o.AccentColor = "#zzzzzz" }},
		{"bad seat color", func(o *MeshJetskiOptions) { o.SeatColor = "black" }},
		{"bad trim color", func(o *MeshJetskiOptions) { o.TrimColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshJetskiOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshJetski(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshJetskiGLB("   ", DefaultMeshJetskiOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
