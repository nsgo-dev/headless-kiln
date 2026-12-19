package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshStageAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []string{"concert", "ring", "medieval", "podium", "dj"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshStageOptions()
			opts.Style = style

			built, rep, err := BuildMeshStage(opts)
			if err != nil {
				t.Fatalf("BuildMeshStage(%s): %v", style, err)
			}
			if rep.Style != style || rep.Materials != 3 || !rep.Lit {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Fatalf("expected positive resolved dimensions for %s, got %+v", style, rep)
			}
			if rep.Vertices < 150 || rep.Triangles < 100 {
				t.Fatalf("expected rich stage geometry for %s, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded Y=0, got BoundsMin[1]=%g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < rep.Height*0.92 || rep.BoundsMax[1] > rep.Height*1.08 {
				t.Fatalf("%s: expected top near height %g, got BoundsMax[1]=%g", style, rep.Height, rep.BoundsMax[1])
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("%s: expected 3 parts (deck/truss/glow), got %d", style, len(parts))
			}

			for pi, p := range parts {
				m := p.Mesh
				if len(m.Positions) == 0 || len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d: inconsistent vertex buffers", style, pi)
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d: non-unit normal (%g,%g,%g) len=%g", style, pi, vi, n.X, n.Y, n.Z, l)
					}
				}
				for vi, uv := range m.UVs {
					if !mstgIsFinite(float64(uv.X)) || !mstgIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d: non-finite UV %+v", style, pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					fnx, fny, fnz := mstgTriNormal(m.Positions[i0], m.Positions[i1], m.Positions[i2])
					n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
					avgX := float64(n0.X+n1.X+n2.X) / 3.0
					avgY := float64(n0.Y+n1.Y+n2.Y) / 3.0
					avgZ := float64(n0.Z+n1.Z+n2.Z) / 3.0
					dot := fnx*avgX + fny*avgY + fnz*avgZ
					if dot <= 0 {
						t.Fatalf("%s part %d tri %d: inverted winding (dot=%g)", style, pi, ti/3, dot)
					}
				}
			}

			// Lit glow part must have non-zero emissive vector.
			em := parts[2].Material.Emissive
			if em == (math3d.Vec3{}) {
				t.Fatalf("%s: expected non-zero emissive when lit=true", style)
			}
		})
	}
}

func TestMeshStageLitToggleAndCustomDimensions(t *testing.T) {
	offOpts := DefaultMeshStageOptions()
	offOpts.Style = "dj"
	offOpts.Width = 8.5
	offOpts.Depth = 5.5
	offOpts.Height = 5.0
	offOpts.Lit = false

	offBuilt, offRep, err := BuildMeshStage(offOpts)
	if err != nil {
		t.Fatalf("BuildMeshStage(lit=false): %v", err)
	}
	if offRep.Lit || offRep.Materials != 3 || offRep.Width != 8.5 || offRep.Depth != 5.5 || offRep.Height != 5.0 {
		t.Fatalf("unexpected off report: %+v", offRep)
	}
	if em := offBuilt.Drawables[0].Parts[2].Material.Emissive; em != (math3d.Vec3{}) {
		t.Fatalf("expected zero emissive when lit=false, got %+v", em)
	}
	if math.Abs(offRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0, got %g", offRep.BoundsMin[1])
	}
	if offRep.BoundsMax[1] < 4.7 || offRep.BoundsMax[1] > 5.3 {
		t.Fatalf("expected top near custom height 5.0, got %g", offRep.BoundsMax[1])
	}
}

func TestMeshStageGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "stage_a.glb")
	outB := filepath.Join(dir, "stage_b.glb")

	opts := DefaultMeshStageOptions()
	opts.Style = "concert"
	opts.Width = 9.0
	opts.Depth = 6.0
	opts.Height = 5.2
	opts.DeckColor = "#22242a"
	opts.TrussColor = "#c0c8d0"
	opts.GlowColor = "#ffaa22"

	repA, err := WriteMeshStageGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshStageGLB A: %v", err)
	}
	repB, err := WriteMeshStageGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshStageGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Materials != 3 {
		t.Fatalf("determinism report mismatch: A=%+v B=%+v", repA, repB)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB outputs")
	}

	g, err := gltf.Load(rawA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}
}

func TestMeshStageValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshStageOptions)
	}{
		{"bad style", func(o *MeshStageOptions) { o.Style = "opera" }},
		{"neg width", func(o *MeshStageOptions) { o.Width = -1 }},
		{"nan width", func(o *MeshStageOptions) { o.Width = math.NaN() }},
		{"neg depth", func(o *MeshStageOptions) { o.Depth = -2 }},
		{"inf depth", func(o *MeshStageOptions) { o.Depth = math.Inf(1) }},
		{"neg height", func(o *MeshStageOptions) { o.Height = -0.5 }},
		{"bad deck color", func(o *MeshStageOptions) { o.DeckColor = "xyz" }},
		{"bad truss color", func(o *MeshStageOptions) { o.TrussColor = "#12345" }},
		{"bad glow color", func(o *MeshStageOptions) { o.GlowColor = "#gggggg" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshStageOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshStage(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshStageGLB("", DefaultMeshStageOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
