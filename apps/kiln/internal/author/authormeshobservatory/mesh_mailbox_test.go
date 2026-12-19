package authormeshobservatory

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshMailboxAllStylesGroundedAndValid(t *testing.T) {
	styles := []string{"suburban", "pillar", "street", "japanese", "wall"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshMailboxOptions()
			opts.Style = style
			opts.Height = 1.30

			built, rep, err := BuildMeshMailbox(opts)
			if err != nil {
				t.Fatalf("BuildMeshMailbox(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("submeshes = %d, want 3", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("not grounded at Y=0: boundsMin=%v", rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("height mismatch: boundsMax[1]=%v, want %v", rep.BoundsMax[1], opts.Height)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("expected 3 parts, got %d", len(parts))
			}
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("part %d empty mesh", pi)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute count mismatch: pos=%d nrm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("part %d vert %d non-unit normal %v (len=%v)", pi, vi, n, l)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0 := [3]float64{float64(m.Positions[i0].X), float64(m.Positions[i0].Y), float64(m.Positions[i0].Z)}
					p1 := [3]float64{float64(m.Positions[i1].X), float64(m.Positions[i1].Y), float64(m.Positions[i1].Z)}
					p2 := [3]float64{float64(m.Positions[i2].X), float64(m.Positions[i2].Y), float64(m.Positions[i2].Z)}
					face := mmlbVecCross(mmlbVecSub(p1, p0), mmlbVecSub(p2, p0))
					avgN := [3]float64{
						float64(m.Normals[i0].X + m.Normals[i1].X + m.Normals[i2].X),
						float64(m.Normals[i0].Y + m.Normals[i1].Y + m.Normals[i2].Y),
						float64(m.Normals[i0].Z + m.Normals[i1].Z + m.Normals[i2].Z),
					}
					if mmlbVecDot(face, avgN) < -1e-7 {
						t.Fatalf("part %d tri %d inverted winding", pi, ti/3)
					}
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshMailboxGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshMailboxGLB(%s): %v", style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("gltf materials = %d, want 3", len(g.Materials))
			}
		})
	}
}

func TestMeshMailboxFlagUpAndOpenAngle(t *testing.T) {
	baseOpts := DefaultMeshMailboxOptions()
	baseOpts.Style = "suburban"
	baseOpts.FlagUp = false
	baseOpts.OpenAngle = 0

	upOpts := baseOpts
	upOpts.FlagUp = true

	builtDown, _, err := BuildMeshMailbox(baseOpts)
	if err != nil {
		t.Fatalf("BuildMeshMailbox(down): %v", err)
	}
	builtUp, _, err := BuildMeshMailbox(upOpts)
	if err != nil {
		t.Fatalf("BuildMeshMailbox(up): %v", err)
	}

	// Compare max Y of side signal flag vertices (X > 0.05) in flag submesh (part 2).
	downFlagMesh := builtDown.Drawables[0].Parts[2].Mesh
	upFlagMesh := builtUp.Drawables[0].Parts[2].Mesh
	downMaxY := float32(-1e9)
	for _, p := range downFlagMesh.Positions {
		if p.X > 0.05 && p.Y > downMaxY {
			downMaxY = p.Y
		}
	}
	upMaxY := float32(-1e9)
	for _, p := range upFlagMesh.Positions {
		if p.X > 0.05 && p.Y > upMaxY {
			upMaxY = p.Y
		}
	}
	if upMaxY <= downMaxY+0.08 {
		t.Fatalf("expected flag-up to raise side signal flag top Y: down=%v up=%v", downMaxY, upMaxY)
	}

	// Open-angle should extend the front door forward (+Z) on suburban, street, and wall.
	for _, style := range []string{"suburban", "street", "wall"} {
		closed := DefaultMeshMailboxOptions()
		closed.Style = style
		closed.OpenAngle = 0
		opened := closed
		opened.OpenAngle = 75

		_, repClosed, err := BuildMeshMailbox(closed)
		if err != nil {
			t.Fatalf("BuildMeshMailbox(%s closed): %v", style, err)
		}
		_, repOpened, err := BuildMeshMailbox(opened)
		if err != nil {
			t.Fatalf("BuildMeshMailbox(%s opened): %v", style, err)
		}
		if math.Abs(repOpened.BoundsMax[2]-repClosed.BoundsMax[2]) < 1e-3 &&
			math.Abs(repOpened.BoundsMax[1]-repClosed.BoundsMax[1]) < 1e-3 {
			t.Fatalf("style %s: open-angle=75 did not change bounds (closed=%v opened=%v)",
				style, repClosed.BoundsMax, repOpened.BoundsMax)
		}
	}
}

func TestMeshMailboxDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshMailboxOptions()
	opts.Style = "japanese"
	opts.Seed = 42
	opts.OpenAngle = 25
	opts.BodyColor = "#d92027"
	opts.PostColor = "#20242a"
	opts.FlagColor = "#fafafa"

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshMailboxGLB(p1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshMailboxGLB(p2, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("same seed produced different GLB bytes")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshMailboxGLB(p3, optsDiff); err != nil {
		t.Fatalf("write c: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshMailboxValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshMailboxOptions
	}{
		{"bad style", MeshMailboxOptions{Style: "owl"}},
		{"negative height", MeshMailboxOptions{Style: "suburban", Height: -0.5}},
		{"nan height", MeshMailboxOptions{Style: "suburban", Height: math.NaN()}},
		{"inf height", MeshMailboxOptions{Style: "suburban", Height: math.Inf(1)}},
		{"negative open angle", MeshMailboxOptions{Style: "suburban", OpenAngle: -1}},
		{"too large open angle", MeshMailboxOptions{Style: "suburban", OpenAngle: 111}},
		{"nan open angle", MeshMailboxOptions{Style: "suburban", OpenAngle: math.NaN()}},
		{"bad body color", MeshMailboxOptions{Style: "suburban", BodyColor: "red"}},
		{"bad post color", MeshMailboxOptions{Style: "suburban", PostColor: "#12345"}},
		{"bad flag color", MeshMailboxOptions{Style: "suburban", FlagColor: "#zzzzzz"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshMailbox(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMailboxGLB("", DefaultMeshMailboxOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
