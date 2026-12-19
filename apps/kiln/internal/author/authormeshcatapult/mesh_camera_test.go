package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCameraAllPresets(t *testing.T) {
	cases := []struct {
		preset        string
		wantSubmeshes int
		wantTripod    bool
		wantEmissive  bool
		wallMounted   bool
	}{
		{"slr", 5, false, true, false},
		{"cinema", 5, true, true, false},
		{"cctv", 5, false, true, true},
		{"bellows", 4, true, false, false},
		{"rig", 5, false, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			opts := DefaultMeshCameraOptions()
			opts.Preset = tc.preset
			built, rep, err := BuildCamera(opts)
			if err != nil {
				t.Fatalf("BuildCamera(%s): %v", tc.preset, err)
			}
			if rep.Preset != tc.preset {
				t.Fatalf("preset = %q, want %q", rep.Preset, tc.preset)
			}
			if rep.Tripod != tc.wantTripod {
				t.Fatalf("tripod = %v, want %v", rep.Tripod, tc.wantTripod)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive = %v, want %v", rep.HasEmissive, tc.wantEmissive)
			}
			if rep.Submeshes != tc.wantSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmeshes {
				t.Fatalf("submeshes = %d, want %d", rep.Submeshes, tc.wantSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.preset, rep.Vertices, rep.Triangles)
			}
			if tc.wallMounted {
				if math.Abs(rep.BoundsMin[2]) > 1e-4 {
					t.Fatalf("%s not wall-aligned at Z=0: boundsMin=%v", tc.preset, rep.BoundsMin)
				}
			} else {
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.preset, rep.BoundsMin)
				}
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildCameraParameters(t *testing.T) {
	// Tripod toggle on SLR adds tripod height and geometry.
	baseOpts := DefaultMeshCameraOptions()
	baseOpts.Preset = "slr"
	_, repBase, err := BuildCamera(baseOpts)
	if err != nil {
		t.Fatalf("slr base: %v", err)
	}

	tripodOn := true
	tripodOpts := baseOpts
	tripodOpts.Tripod = &tripodOn
	_, repTripod, err := BuildCamera(tripodOpts)
	if err != nil {
		t.Fatalf("slr tripod: %v", err)
	}
	if !repTripod.Tripod || repTripod.BoundsMax[1] <= repBase.BoundsMax[1]+0.8 {
		t.Fatalf("expected tripod to raise SLR height: base=%v tripod=%v", repBase.BoundsMax[1], repTripod.BoundsMax[1])
	}
	if repTripod.Triangles <= repBase.Triangles {
		t.Fatalf("expected tripod to add triangles: base=%d tripod=%d", repBase.Triangles, repTripod.Triangles)
	}

	// LensLength extends +Z reach.
	longLens := baseOpts
	longLens.LensLength = 2.2
	_, repLong, err := BuildCamera(longLens)
	if err != nil {
		t.Fatalf("slr long lens: %v", err)
	}
	if repLong.BoundsMax[2] <= repBase.BoundsMax[2]+0.05 {
		t.Fatalf("expected longer lens to extend +Z: base=%v long=%v", repBase.BoundsMax[2], repLong.BoundsMax[2])
	}

	// Scale doubles bounding extents.
	scaledOpts := baseOpts
	scaledOpts.Scale = 2.0
	_, repScaled, err := BuildCamera(scaledOpts)
	if err != nil {
		t.Fatalf("slr scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repBase.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 height mismatch: got %v, want %v", repScaled.BoundsMax[1], repBase.BoundsMax[1]*2.0)
	}

	// TiltAngle shifts camera vertical bounds.
	tiltedOpts := baseOpts
	tiltedOpts.TiltAngle = 30.0
	_, repTilted, err := BuildCamera(tiltedOpts)
	if err != nil {
		t.Fatalf("slr tilted: %v", err)
	}
	if math.Abs(repTilted.BoundsMax[1]-repBase.BoundsMax[1]) < 1e-3 {
		t.Fatalf("expected tilt=30 to alter vertical bounds: base=%v tilted=%v", repBase.BoundsMax[1], repTilted.BoundsMax[1])
	}

	// Segments increases triangle count.
	hiSegs := baseOpts
	hiSegs.Segments = 48
	loSegs := baseOpts
	loSegs.Segments = 10
	_, repHi, err := BuildCamera(hiSegs)
	if err != nil {
		t.Fatalf("slr hi segments: %v", err)
	}
	_, repLo, err := BuildCamera(loSegs)
	if err != nil {
		t.Fatalf("slr lo segments: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg48=%d seg10=%d", repHi.Triangles, repLo.Triangles)
	}
}

func TestBuildCameraDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "cam_a.glb")
	outB := filepath.Join(dir, "cam_b.glb")
	outC := filepath.Join(dir, "cam_c.glb")

	opts := DefaultMeshCameraOptions()
	opts.Preset = "cinema"
	opts.BodyColor = "#222428"
	opts.LeatherColor = "#161618"
	opts.ChromeColor = "#d0d4dc"
	opts.GlassColor = "#0f2036"
	opts.LEDColor = "#ff2020"
	opts.Seed = 42

	repA, err := WriteMeshCameraGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCameraGLB A: %v", err)
	}
	repB, err := WriteMeshCameraGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCameraGLB B: %v", err)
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
	optsDiff.Seed = 99
	if _, err := WriteMeshCameraGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCameraGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in cinema GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCameraValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCameraOptions)
	}{
		{"bad preset", func(o *MeshCameraOptions) { o.Preset = "polaroid" }},
		{"zero scale", func(o *MeshCameraOptions) { o.Scale = 0 }},
		{"neg scale", func(o *MeshCameraOptions) { o.Scale = -1 }},
		{"nan scale", func(o *MeshCameraOptions) { o.Scale = math.NaN() }},
		{"low lensLength", func(o *MeshCameraOptions) { o.LensLength = 0.1 }},
		{"high lensLength", func(o *MeshCameraOptions) { o.LensLength = 4.0 }},
		{"low lensRadius", func(o *MeshCameraOptions) { o.LensRadius = 0.2 }},
		{"high lensRadius", func(o *MeshCameraOptions) { o.LensRadius = 3.0 }},
		{"low tilt", func(o *MeshCameraOptions) { o.TiltAngle = -75 }},
		{"high tilt", func(o *MeshCameraOptions) { o.TiltAngle = 75 }},
		{"low segments", func(o *MeshCameraOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCameraOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshCameraOptions) { o.BodyColor = "black" }},
		{"bad leather color", func(o *MeshCameraOptions) { o.LeatherColor = "#12345" }},
		{"bad chrome color", func(o *MeshCameraOptions) { o.ChromeColor = "#gggggg" }},
		{"bad glass color", func(o *MeshCameraOptions) { o.GlassColor = "blue" }},
		{"bad led color", func(o *MeshCameraOptions) { o.LEDColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCameraOptions()
			tc.mod(&opts)
			if _, _, err := BuildCamera(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCameraGLB("   ", DefaultMeshCameraOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
