package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBlimpAllPresets(t *testing.T) {
	presets := []string{"stadium", "patrol", "barrage", "tour", "survey"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshBlimpOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshBlimp(opts)
			if err != nil {
				t.Fatalf("BuildMeshBlimp(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable for %s, got %d", preset, len(built.Drawables))
			}
			minSubmeshes := 5
			if preset == "barrage" {
				// Barrage balloon has no glass cabin; expects hull, stripe, gondola, metal, light.
				minSubmeshes = 5
			} else {
				minSubmeshes = 6
			}
			if rep.Submeshes < minSubmeshes || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=%d submeshes for %s, got %d (%v)", minSubmeshes, preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true by default for %s", preset)
			}
			zSpan := rep.BoundsMax[2] - rep.BoundsMin[2]
			if zSpan < opts.Length*0.95 {
				t.Fatalf("%s Z span %.3f smaller than expected for length %.3f", preset, zSpan, opts.Length)
			}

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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d pos[%d] non-finite: %v", preset, pi, i, p)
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

func TestBuildBlimpParameters(t *testing.T) {
	// LED sign toggle affects both emissive and geometry count on stadium preset.
	onOpts := DefaultMeshBlimpOptions()
	onOpts.Preset = "stadium"
	onOpts.LEDSign = true
	builtOn, repOn, err := BuildMeshBlimp(onOpts)
	if err != nil {
		t.Fatalf("stadium ledSign=true: %v", err)
	}
	offOpts := onOpts
	offOpts.LEDSign = false
	builtOff, repOff, err := BuildMeshBlimp(offOpts)
	if err != nil {
		t.Fatalf("stadium ledSign=false: %v", err)
	}
	if !repOn.HasEmissive || repOff.HasEmissive {
		t.Fatalf("unexpected HasEmissive: on=%v off=%v", repOn.HasEmissive, repOff.HasEmissive)
	}
	if repOn.Triangles <= repOff.Triangles {
		t.Fatalf("expected ledSign=true to add side LED banner geometry: on=%d off=%d", repOn.Triangles, repOff.Triangles)
	}
	for _, p := range builtOff.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X != 0 || em.Y != 0 || em.Z != 0 {
			t.Fatalf("expected zero emissive when ledSign=false, got %v on %s", em, p.Material.Name)
		}
	}
	foundEmissive := false
	for _, p := range builtOn.Drawables[0].Parts {
		em := p.Material.Emissive
		if em.X+em.Y+em.Z > 0 {
			foundEmissive = true
		}
	}
	if !foundEmissive {
		t.Fatalf("expected positive emissive material when ledSign=true")
	}

	// Larger length, radius, finSpan expand bounding box.
	small := DefaultMeshBlimpOptions()
	small.Preset = "tour"
	small.Length = 18.0
	small.Radius = 3.0
	small.FinSpan = 3.2
	small.Segments = 12
	_, repSmall, err := BuildMeshBlimp(small)
	if err != nil {
		t.Fatalf("small tour: %v", err)
	}

	large := small
	large.Length = 32.0
	large.Radius = 5.5
	large.FinSpan = 6.0
	large.Segments = 32
	_, repLarge, err := BuildMeshBlimp(large)
	if err != nil {
		t.Fatalf("large tour: %v", err)
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg12=%d", repLarge.Triangles, repSmall.Triangles)
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected larger length to increase Z span")
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected larger radius/finSpan to increase X span")
	}

	// PropAngle changes propeller/fan vertex positions.
	dir := t.TempDir()
	p0 := DefaultMeshBlimpOptions()
	p0.Preset = "tour"
	p0.PropAngle = 0
	p1 := p0
	p1.PropAngle = 45
	out0 := filepath.Join(dir, "prop0.glb")
	out1 := filepath.Join(dir, "prop45.glb")
	if _, err := WriteMeshBlimpGLB(out0, p0); err != nil {
		t.Fatalf("write prop0: %v", err)
	}
	if _, err := WriteMeshBlimpGLB(out1, p1); err != nil {
		t.Fatalf("write prop45: %v", err)
	}
	b0, _ := os.ReadFile(out0)
	b1, _ := os.ReadFile(out1)
	if bytes.Equal(b0, b1) {
		t.Fatalf("expected propAngle change to alter GLB geometry")
	}
}

func TestBuildBlimpDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "blimp_a.glb")
	outB := filepath.Join(dir, "blimp_b.glb")
	outC := filepath.Join(dir, "blimp_c.glb")

	opts := DefaultMeshBlimpOptions()
	opts.Preset = "survey"
	opts.HullColor = "#d0dae4"
	opts.StripeColor = "#223040"
	opts.GondolaColor = "#182430"
	opts.MetalColor = "#90a0b0"
	opts.LightColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshBlimpGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBlimpGLB A: %v", err)
	}
	repB, err := WriteMeshBlimpGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBlimpGLB B: %v", err)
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
	if _, err := WriteMeshBlimpGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshBlimpGLB C: %v", err)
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

func TestBuildBlimpValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBlimpOptions)
	}{
		{"bad preset", func(o *MeshBlimpOptions) { o.Preset = "zeppelin" }},
		{"zero length", func(o *MeshBlimpOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshBlimpOptions) { o.Length = -10 }},
		{"nan length", func(o *MeshBlimpOptions) { o.Length = math.NaN() }},
		{"inf length", func(o *MeshBlimpOptions) { o.Length = math.Inf(1) }},
		{"zero radius", func(o *MeshBlimpOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshBlimpOptions) { o.Radius = -2 }},
		{"zero finSpan", func(o *MeshBlimpOptions) { o.FinSpan = 0 }},
		{"nan propAngle", func(o *MeshBlimpOptions) { o.PropAngle = math.NaN() }},
		{"low segments", func(o *MeshBlimpOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshBlimpOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshBlimpOptions) { o.HullColor = "blue" }},
		{"bad stripe color", func(o *MeshBlimpOptions) { o.StripeColor = "#12345" }},
		{"bad gondola color", func(o *MeshBlimpOptions) { o.GondolaColor = "#zzzzzz" }},
		{"bad metal color", func(o *MeshBlimpOptions) { o.MetalColor = "#12" }},
		{"bad light color", func(o *MeshBlimpOptions) { o.LightColor = "invalid" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBlimpOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBlimp(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBlimpGLB("   ", DefaultMeshBlimpOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
