package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildProjectorAllPresets(t *testing.T) {
	for _, preset := range MeshProjectorPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshProjectorOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshProjector(opts)
			if err != nil {
				t.Fatalf("BuildMeshProjector(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s with beam enabled, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 && preset != "holo" {
				// Beam cone can dip slightly below Y=0 only if tilted or very wide,
				// but at default tilt=0 the projector should rest cleanly near Y=0.
				if rep.BoundsMin[1] > 1e-3 {
					t.Fatalf("%s floating above Y=0: boundsMin=%v", preset, rep.BoundsMin)
				}
			}

			foundEmissive := false
			foundBeamBlend := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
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
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
				}
				if part.Material.Name == "projector_beam" && part.Material.AlphaMode == render3d.AlphaBlend && part.Material.DoubleSided {
					foundBeamBlend = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected at least one emissive material", preset)
			}
			if !foundBeamBlend {
				t.Fatalf("%s expected translucent double-sided projector_beam material", preset)
			}
		})
	}
}

func TestBuildProjectorParameters(t *testing.T) {
	// BeamLength = 0 disables the volumetric beam submesh.
	noBeam := DefaultMeshProjectorOptions()
	noBeam.Preset = "cinema"
	noBeam.BeamLength = 0
	_, repNoBeam, err := BuildMeshProjector(noBeam)
	if err != nil {
		t.Fatalf("cinema no beam: %v", err)
	}
	if repNoBeam.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes without beam, got %d", repNoBeam.Submeshes)
	}
	if math.Abs(repNoBeam.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded chassis at Y=0, got boundsMin=%v", repNoBeam.BoundsMin)
	}

	// Scale doubles overall bounds.
	scaled := noBeam
	scaled.Scale = 2.0
	_, repScaled, err := BuildMeshProjector(scaled)
	if err != nil {
		t.Fatalf("cinema scaled: %v", err)
	}
	hBase := repNoBeam.BoundsMax[1] - repNoBeam.BoundsMin[1]
	hScaled := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(hScaled-2.0*hBase) > 1e-3 {
		t.Fatalf("scale 2.0 height mismatch: base=%v scaled=%v", hBase, hScaled)
	}

	// Larger reel radius increases cinema projector height.
	bigReel := noBeam
	bigReel.ReelRadius = 0.28
	_, repBigReel, err := BuildMeshProjector(bigReel)
	if err != nil {
		t.Fatalf("cinema big reel: %v", err)
	}
	if repBigReel.BoundsMax[1] <= repNoBeam.BoundsMax[1] {
		t.Fatalf("expected larger reel radius to increase height: big=%v base=%v",
			repBigReel.BoundsMax[1], repNoBeam.BoundsMax[1])
	}

	// Longer lens extends forward +Z bound.
	longLens := noBeam
	longLens.LensLength = 0.35
	_, repLongLens, err := BuildMeshProjector(longLens)
	if err != nil {
		t.Fatalf("cinema long lens: %v", err)
	}
	if repLongLens.BoundsMax[2] <= repNoBeam.BoundsMax[2] {
		t.Fatalf("expected longer lens to extend +Z bound: long=%v base=%v",
			repLongLens.BoundsMax[2], repNoBeam.BoundsMax[2])
	}

	// Positive tiltAngle pitches the beam upward (+Y).
	tilted := DefaultMeshProjectorOptions()
	tilted.Preset = "digital"
	tilted.TiltAngle = 20.0
	_, repTilted, err := BuildMeshProjector(tilted)
	if err != nil {
		t.Fatalf("digital tilted: %v", err)
	}
	level := tilted
	level.TiltAngle = 0
	_, repLevel, err := BuildMeshProjector(level)
	if err != nil {
		t.Fatalf("digital level: %v", err)
	}
	if repTilted.BoundsMax[1] <= repLevel.BoundsMax[1] {
		t.Fatalf("expected positive tiltAngle to raise max Y: tilted=%v level=%v",
			repTilted.BoundsMax[1], repLevel.BoundsMax[1])
	}

	// More segments yield more triangles.
	fine := DefaultMeshProjectorOptions()
	fine.Preset = "holo"
	fine.Segments = 36
	_, repFine, err := BuildMeshProjector(fine)
	if err != nil {
		t.Fatalf("holo fine: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshProjector(coarse)
	if err != nil {
		t.Fatalf("holo coarse: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildProjectorDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "proj_a.glb")
	outB := filepath.Join(dir, "proj_b.glb")
	outC := filepath.Join(dir, "proj_c.glb")

	opts := DefaultMeshProjectorOptions()
	opts.Preset = "holo"
	opts.BodyColor = "#1F2833"
	opts.MetalColor = "#8899AA"
	opts.ReelColor = "#202A36"
	opts.GlassColor = "#40E0FF"
	opts.LightColor = "#00F0FF"
	opts.Seed = 42

	repA, err := WriteMeshProjectorGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshProjectorGLB A: %v", err)
	}
	repB, err := WriteMeshProjectorGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshProjectorGLB B: %v", err)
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
	optsDiff.Seed = 1337
	if _, err := WriteMeshProjectorGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshProjectorGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildProjectorValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshProjectorOptions)
	}{
		{"bad preset", func(o *MeshProjectorOptions) { o.Preset = "imax" }},
		{"zero scale", func(o *MeshProjectorOptions) { o.Scale = 0 }},
		{"nan scale", func(o *MeshProjectorOptions) { o.Scale = math.NaN() }},
		{"low reel radius", func(o *MeshProjectorOptions) { o.ReelRadius = 0.01 }},
		{"high lens length", func(o *MeshProjectorOptions) { o.LensLength = 2.0 }},
		{"neg beam length", func(o *MeshProjectorOptions) { o.BeamLength = -0.5 }},
		{"high tilt angle", func(o *MeshProjectorOptions) { o.TiltAngle = 60 }},
		{"low segments", func(o *MeshProjectorOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshProjectorOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshProjectorOptions) { o.BodyColor = "black" }},
		{"bad metal color", func(o *MeshProjectorOptions) { o.MetalColor = "#12345" }},
		{"bad reel color", func(o *MeshProjectorOptions) { o.ReelColor = "#GGGGGG" }},
		{"bad glass color", func(o *MeshProjectorOptions) { o.GlassColor = "#12" }},
		{"bad light color", func(o *MeshProjectorOptions) { o.LightColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshProjectorOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshProjector(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshProjectorGLB("   ", DefaultMeshProjectorOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
