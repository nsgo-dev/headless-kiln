package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCarouselAllPresets(t *testing.T) {
	for _, preset := range CarouselPresetNames() {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCarouselOptionsForPreset(preset)
			built, rep, err := BuildMeshCarousel(opts)
			if err != nil {
				t.Fatalf("BuildMeshCarousel(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.05 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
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
				// Verify triangle winding agrees with vertex normals.
				for i := 0; i < len(m.Indices); i += 3 {
					a := m.Positions[m.Indices[i]]
					b := m.Positions[m.Indices[i+1]]
					c := m.Positions[m.Indices[i+2]]
					e1 := mcrsCarVec3{float64(b.X - a.X), float64(b.Y - a.Y), float64(b.Z - a.Z)}
					e2 := mcrsCarVec3{float64(c.X - a.X), float64(c.Y - a.Y), float64(c.Z - a.Z)}
					gn := mcrsCarCross(e1, e2)
					area2 := math.Sqrt(gn.x*gn.x + gn.y*gn.y + gn.z*gn.z)
					if area2 < 1e-10 {
						continue
					}
					na := m.Normals[m.Indices[i]]
					nb := m.Normals[m.Indices[i+1]]
					nc := m.Normals[m.Indices[i+2]]
					avgN := mcrsCarVec3{
						float64(na.X+nb.X+nc.X) / 3.0,
						float64(na.Y+nb.Y+nc.Y) / 3.0,
						float64(na.Z+nb.Z+nc.Z) / 3.0,
					}
					if mcrsCarDot(gn, avgN) < -1e-6 {
						t.Fatalf("%s part %d (%s) tri %d inverted winding: dot=%v",
							preset, pi, part.Material.Name, i/3, mcrsCarDot(gn, avgN))
					}
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material", preset)
			}
		})
	}
}

func TestBuildCarouselParameters(t *testing.T) {
	base := DefaultMeshCarouselOptions()
	base.Mounts = 6
	base.Rings = 1
	base.Segments = 16
	_, repBase, err := BuildMeshCarousel(base)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	rich := base
	rich.Mounts = 12
	rich.Rings = 2
	rich.Segments = 32
	_, repRich, err := BuildMeshCarousel(rich)
	if err != nil {
		t.Fatalf("rich build: %v", err)
	}
	if repRich.Triangles <= repBase.Triangles {
		t.Fatalf("expected more mounts/rings/segments to increase triangles: rich=%d base=%d",
			repRich.Triangles, repBase.Triangles)
	}

	spun := base
	spun.SpinAngle = 45.0
	bBase, _, err := BuildMeshCarousel(base)
	if err != nil {
		t.Fatalf("base build 2: %v", err)
	}
	bSpun, repSpun, err := BuildMeshCarousel(spun)
	if err != nil {
		t.Fatalf("spun build: %v", err)
	}
	if repSpun.SpinAngle != 45.0 {
		t.Fatalf("got spinAngle %v, want 45", repSpun.SpinAngle)
	}
	if len(bBase.Drawables[0].Parts[0].Mesh.Positions) == len(bSpun.Drawables[0].Parts[0].Mesh.Positions) {
		same := true
		for i, p := range bBase.Drawables[0].Parts[0].Mesh.Positions {
			if p != bSpun.Drawables[0].Parts[0].Mesh.Positions[i] {
				same = false
				break
			}
		}
		if same {
			t.Fatalf("expected spinAngle=45 to rotate geometry")
		}
	}
}

func TestBuildCarouselDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "carousel_a.glb")
	outB := filepath.Join(dir, "carousel_b.glb")
	outC := filepath.Join(dir, "carousel_c.glb")

	opts := DefaultMeshCarouselOptionsForPreset(CarouselPresetHaunted)
	opts.Seed = 42
	opts.CanopyA = "#442233"
	opts.CanopyB = "#776655"
	opts.Gold = "#887744"
	opts.Wood = "#332211"
	opts.Light = "#66ff88"

	repA, err := WriteMeshCarouselGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCarouselGLB A: %v", err)
	}
	repB, err := WriteMeshCarouselGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCarouselGLB B: %v", err)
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
	if _, err := WriteMeshCarouselGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCarouselGLB C: %v", err)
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
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCarouselValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCarouselOptions)
	}{
		{"bad preset", func(o *MeshCarouselOptions) { o.Preset = "ferris" }},
		{"low radius", func(o *MeshCarouselOptions) { o.Radius = 0.2 }},
		{"high radius", func(o *MeshCarouselOptions) { o.Radius = 50.0 }},
		{"nan radius", func(o *MeshCarouselOptions) { o.Radius = math.NaN() }},
		{"low height", func(o *MeshCarouselOptions) { o.Height = 0.1 }},
		{"high height", func(o *MeshCarouselOptions) { o.Height = 100.0 }},
		{"low mounts", func(o *MeshCarouselOptions) { o.Mounts = 1 }},
		{"high mounts", func(o *MeshCarouselOptions) { o.Mounts = 40 }},
		{"low rings", func(o *MeshCarouselOptions) { o.Rings = 0 }},
		{"high rings", func(o *MeshCarouselOptions) { o.Rings = 4 }},
		{"low roof pitch", func(o *MeshCarouselOptions) { o.RoofPitch = 0.01 }},
		{"high roof pitch", func(o *MeshCarouselOptions) { o.RoofPitch = 2.0 }},
		{"nan spin angle", func(o *MeshCarouselOptions) { o.SpinAngle = math.NaN() }},
		{"low segments", func(o *MeshCarouselOptions) { o.Segments = 8 }},
		{"high segments", func(o *MeshCarouselOptions) { o.Segments = 80 }},
		{"bad canopyA", func(o *MeshCarouselOptions) { o.CanopyA = "red" }},
		{"bad canopyB", func(o *MeshCarouselOptions) { o.CanopyB = "#12345" }},
		{"bad gold", func(o *MeshCarouselOptions) { o.Gold = "gold" }},
		{"bad wood", func(o *MeshCarouselOptions) { o.Wood = "#zzzzzz" }},
		{"bad light", func(o *MeshCarouselOptions) { o.Light = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCarouselOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCarousel(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCarouselGLB("   ", DefaultMeshCarouselOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
