package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildAirfieldAllPresets(t *testing.T) {
	presets := []string{"modern", "ww2", "desert", "carrier", "bush"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshAirfieldOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshAirfield(opts)
			if err != nil {
				t.Fatalf("BuildMeshAirfield(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < opts.TowerHeight-0.05 {
				t.Fatalf("%s height too short: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.TowerHeight)
			}

			var hasGlassBlend, hasEmissive bool
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "airfield_glass" && part.Material.AlphaMode == render3d.AlphaBlend {
					hasGlassBlend = true
				}
				em := part.Material.Emissive
				if part.Material.Name == "airfield_lights" && (em.X > 0 || em.Y > 0 || em.Z > 0) {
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
				// Verify outward CCW triangle winding aligns with vertex normals.
				for ti := 0; ti < len(m.Indices); ti += 3 {
					a := m.Positions[m.Indices[ti]]
					b := m.Positions[m.Indices[ti+1]]
					c := m.Positions[m.Indices[ti+2]]
					ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
					vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
					gx, gy, gz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
					gl := math.Sqrt(gx*gx + gy*gy + gz*gz)
					if gl < 1e-8 {
						continue
					}
					na := m.Normals[m.Indices[ti]]
					nb := m.Normals[m.Indices[ti+1]]
					nc := m.Normals[m.Indices[ti+2]]
					nx := float64(na.X+nb.X+nc.X) / 3.0
					ny := float64(na.Y+nb.Y+nc.Y) / 3.0
					nz := float64(na.Z+nb.Z+nc.Z) / 3.0
					dot := (gx*nx + gy*ny + gz*nz) / gl
					if dot < 0 {
						t.Fatalf("%s part %d (%s) tri %d inverted winding: dot=%v", preset, pi, part.Material.Name, ti/3, dot)
					}
				}
			}
			if !hasGlassBlend {
				t.Fatalf("%s missing blended glass material", preset)
			}
			if !hasEmissive {
				t.Fatalf("%s missing emissive lights material", preset)
			}
		})
	}
}

func TestBuildAirfieldOptions(t *testing.T) {
	base := DefaultMeshAirfieldOptions()
	base.Preset = "modern"
	base.Windsock = true
	base.LightPairs = 8
	_, repBase, err := BuildMeshAirfield(base)
	if err != nil {
		t.Fatalf("base modern: %v", err)
	}

	noSock := base
	noSock.Windsock = false
	_, repNoSock, err := BuildMeshAirfield(noSock)
	if err != nil {
		t.Fatalf("no windsock: %v", err)
	}
	if repBase.Triangles <= repNoSock.Triangles {
		t.Fatalf("expected windsock to add triangles: with=%d without=%d", repBase.Triangles, repNoSock.Triangles)
	}

	noLights := base
	noLights.LightPairs = 0
	_, repNoLights, err := BuildMeshAirfield(noLights)
	if err != nil {
		t.Fatalf("zero light pairs: %v", err)
	}
	if repBase.Triangles <= repNoLights.Triangles {
		t.Fatalf("expected light pairs to add triangles: 8=%d 0=%d", repBase.Triangles, repNoLights.Triangles)
	}

	tall := DefaultMeshAirfieldOptions()
	tall.Preset = "desert"
	tall.TowerHeight = 14.0
	tall.RunwayLength = 48.0
	tall.RunwayWidth = 14.0
	tall.Segments = 32
	_, repTall, err := BuildMeshAirfield(tall)
	if err != nil {
		t.Fatalf("tall desert: %v", err)
	}
	if math.Abs(repTall.BoundsMin[1]) > 1e-4 || repTall.BoundsMax[1] < 13.95 {
		t.Fatalf("tall desert bounds mismatch: min=%v max=%v", repTall.BoundsMin, repTall.BoundsMax)
	}

	coarse := tall
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshAirfield(coarse)
	if err != nil {
		t.Fatalf("coarse desert: %v", err)
	}
	if repTall.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d", repTall.Triangles, repCoarse.Triangles)
	}
}

func TestBuildAirfieldDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "airfield_a.glb")
	outB := filepath.Join(dir, "airfield_b.glb")
	outC := filepath.Join(dir, "airfield_c.glb")

	opts := DefaultMeshAirfieldOptions()
	opts.Preset = "carrier"
	opts.AsphaltColor = "#343a42"
	opts.MarkingColor = "#f0c848"
	opts.TowerColor = "#7a8490"
	opts.GlassColor = "#3c6e8c"
	opts.LightColor = "#ff5522"
	opts.Seed = 42

	repA, err := WriteMeshAirfieldGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshAirfieldGLB A: %v", err)
	}
	repB, err := WriteMeshAirfieldGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshAirfieldGLB B: %v", err)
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
	if _, err := WriteMeshAirfieldGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshAirfieldGLB C: %v", err)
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

func TestBuildAirfieldValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshAirfieldOptions)
	}{
		{"bad preset", func(o *MeshAirfieldOptions) { o.Preset = "spaceport" }},
		{"zero length", func(o *MeshAirfieldOptions) { o.RunwayLength = 0 }},
		{"neg length", func(o *MeshAirfieldOptions) { o.RunwayLength = -5 }},
		{"nan length", func(o *MeshAirfieldOptions) { o.RunwayLength = math.NaN() }},
		{"zero width", func(o *MeshAirfieldOptions) { o.RunwayWidth = 0 }},
		{"zero tower height", func(o *MeshAirfieldOptions) { o.TowerHeight = 0 }},
		{"neg light pairs", func(o *MeshAirfieldOptions) { o.LightPairs = -1 }},
		{"high light pairs", func(o *MeshAirfieldOptions) { o.LightPairs = 25 }},
		{"low segments", func(o *MeshAirfieldOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshAirfieldOptions) { o.Segments = 49 }},
		{"bad asphalt color", func(o *MeshAirfieldOptions) { o.AsphaltColor = "black" }},
		{"bad marking color", func(o *MeshAirfieldOptions) { o.MarkingColor = "#12345" }},
		{"bad tower color", func(o *MeshAirfieldOptions) { o.TowerColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshAirfieldOptions) { o.GlassColor = "blue" }},
		{"bad light color", func(o *MeshAirfieldOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshAirfieldOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshAirfield(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshAirfieldGLB("   ", DefaultMeshAirfieldOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
