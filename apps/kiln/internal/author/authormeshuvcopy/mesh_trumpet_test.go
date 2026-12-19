package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTrumpetAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		wantSubmesh  int
		wantMatNames []string
	}{
		{"jazz", 3, []string{"trumpet_brass", "trumpet_silver", "trumpet_pearl"}},
		{"herald", 3, []string{"trumpet_brass", "trumpet_silver", "trumpet_banner"}},
		{"bugle", 3, []string{"trumpet_brass", "trumpet_silver", "trumpet_cord"}},
		{"frenchhorn", 3, []string{"trumpet_brass", "trumpet_silver", "trumpet_pearl"}},
		{"flugelhorn", 3, []string{"trumpet_brass", "trumpet_silver", "trumpet_pearl"}},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrumpetOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshTrumpet(opts)
			if err != nil {
				t.Fatalf("BuildMeshTrumpet(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes != tc.wantSubmesh || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmesh {
				t.Fatalf("%s: got %d submeshes, want %d", tc.name, rep.Submeshes, tc.wantSubmesh)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty geometry verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}

			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name != tc.wantMatNames[pi] {
					t.Fatalf("%s part %d material name=%q, want %q", tc.name, pi, part.Material.Name, tc.wantMatNames[pi])
				}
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d pos[%d] non-finite: %v", tc.name, pi, i, p)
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

func TestBuildTrumpetOptionsAffectGeometry(t *testing.T) {
	// Valves toggle on jazz preset.
	withValves := DefaultMeshTrumpetOptions()
	withValves.Preset = "jazz"
	withValves.Valves = 3
	_, repV3, err := BuildMeshTrumpet(withValves)
	if err != nil {
		t.Fatalf("jazz valves=3: %v", err)
	}
	noValves := withValves
	noValves.Valves = 0
	_, repV0, err := BuildMeshTrumpet(noValves)
	if err != nil {
		t.Fatalf("jazz valves=0: %v", err)
	}
	if repV3.Triangles <= repV0.Triangles || repV3.Submeshes != 3 || repV0.Submeshes != 2 {
		t.Fatalf("expected valves to add geometry & pearl submesh: v3=(%d tris, %d subs) v0=(%d tris, %d subs)",
			repV3.Triangles, repV3.Submeshes, repV0.Triangles, repV0.Submeshes)
	}

	// Banner toggle on herald preset.
	heraldOn := DefaultMeshTrumpetOptions()
	heraldOn.Preset = "herald"
	heraldOn.Banner = true
	_, repHOn, err := BuildMeshTrumpet(heraldOn)
	if err != nil {
		t.Fatalf("herald banner=true: %v", err)
	}
	heraldOff := heraldOn
	heraldOff.Banner = false
	_, repHOff, err := BuildMeshTrumpet(heraldOff)
	if err != nil {
		t.Fatalf("herald banner=false: %v", err)
	}
	if repHOn.Triangles <= repHOff.Triangles || repHOn.Submeshes != 3 || repHOff.Submeshes != 2 {
		t.Fatalf("expected banner to add geometry & banner submesh: on=(%d tris, %d subs) off=(%d tris, %d subs)",
			repHOn.Triangles, repHOn.Submeshes, repHOff.Triangles, repHOff.Submeshes)
	}

	// Scale and bellRadius affect bounds.
	scaled := DefaultMeshTrumpetOptions()
	scaled.Preset = "flugelhorn"
	scaled.Scale = 2.0
	scaled.Segments = 32
	_, repBig, err := BuildMeshTrumpet(scaled)
	if err != nil {
		t.Fatalf("scaled flugelhorn: %v", err)
	}
	base := DefaultMeshTrumpetOptions()
	base.Preset = "flugelhorn"
	base.Segments = 10
	_, repSmall, err := BuildMeshTrumpet(base)
	if err != nil {
		t.Fatalf("base flugelhorn: %v", err)
	}
	bigSpanX := repBig.BoundsMax[0] - repBig.BoundsMin[0]
	smallSpanX := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	if math.Abs(bigSpanX/smallSpanX-2.0) > 0.02 {
		t.Fatalf("expected 2x scale to double X span: big=%v small=%v", bigSpanX, smallSpanX)
	}
	if repBig.Triangles <= repSmall.Triangles {
		t.Fatalf("expected more segments to produce more triangles: seg32=%d seg10=%d", repBig.Triangles, repSmall.Triangles)
	}
}

func TestBuildTrumpetDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "trumpet_a.glb")
	outB := filepath.Join(dir, "trumpet_b.glb")
	outC := filepath.Join(dir, "trumpet_c.glb")

	opts := DefaultMeshTrumpetOptions()
	opts.Preset = "herald"
	opts.Banner = true
	opts.BrassColor = "#e0b040"
	opts.BannerColor = "#8a1420"
	opts.Seed = 42

	repA, err := WriteMeshTrumpetGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTrumpetGLB A: %v", err)
	}
	repB, err := WriteMeshTrumpetGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTrumpetGLB B: %v", err)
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
	if _, err := WriteMeshTrumpetGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTrumpetGLB C: %v", err)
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
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildTrumpetValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTrumpetOptions)
	}{
		{"bad preset", func(o *MeshTrumpetOptions) { o.Preset = "tuba" }},
		{"zero scale", func(o *MeshTrumpetOptions) { o.Scale = 0 }},
		{"neg scale", func(o *MeshTrumpetOptions) { o.Scale = -1 }},
		{"nan scale", func(o *MeshTrumpetOptions) { o.Scale = math.NaN() }},
		{"zero length", func(o *MeshTrumpetOptions) { o.Length = 0 }},
		{"inf length", func(o *MeshTrumpetOptions) { o.Length = math.Inf(1) }},
		{"zero bell radius", func(o *MeshTrumpetOptions) { o.BellRadius = 0 }},
		{"neg valves", func(o *MeshTrumpetOptions) { o.Valves = -1 }},
		{"high valves", func(o *MeshTrumpetOptions) { o.Valves = 5 }},
		{"low segments", func(o *MeshTrumpetOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshTrumpetOptions) { o.Segments = 65 }},
		{"bad brass color", func(o *MeshTrumpetOptions) { o.BrassColor = "gold" }},
		{"bad silver color", func(o *MeshTrumpetOptions) { o.SilverColor = "#12345" }},
		{"bad pearl color", func(o *MeshTrumpetOptions) { o.PearlColor = "#gggggg" }},
		{"bad banner color", func(o *MeshTrumpetOptions) { o.BannerColor = "crimson" }},
		{"bad cord color", func(o *MeshTrumpetOptions) { o.CordColor = "#1234" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrumpetOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTrumpet(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTrumpetGLB("   ", DefaultMeshTrumpetOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
