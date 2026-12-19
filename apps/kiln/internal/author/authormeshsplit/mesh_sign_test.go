package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSignAllStylesGroundedAndRoundTrip(t *testing.T) {
	styles := []struct {
		name      string
		defHeight float64
	}{
		{"waypost", 2.4},
		{"tavern", 2.4},
		{"noticeboard", 2.2},
		{"roadsign", 2.4},
		{"billboard", 4.5},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			opts := DefaultMeshSignOptions()
			opts.Style = st.name

			built, rep, err := BuildMeshSign(opts)
			if err != nil {
				t.Fatalf("BuildMeshSign(%s) failed: %v", st.name, err)
			}
			if rep.Style != st.name {
				t.Fatalf("style = %q, want %q", rep.Style, st.name)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("submeshes = %d, want 2", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected positive geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("expected grounded BoundsMin[1] == 0, got %v", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-st.defHeight) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want ~%v", rep.BoundsMax[1], st.defHeight)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 2 {
				t.Fatalf("expected 2 parts, got %d", len(parts))
			}
			if parts[0].Material.Name != "sign_post" || parts[1].Material.Name != "sign_panel" {
				t.Fatalf("unexpected material names: %q, %q", parts[0].Material.Name, parts[1].Material.Name)
			}

			// Verify all normals are unit-length across both submeshes.
			for pi, part := range parts {
				if len(part.Mesh.Positions) == 0 || len(part.Mesh.Indices) == 0 {
					t.Fatalf("part %d has empty mesh", pi)
				}
				if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
					t.Fatalf("part %d normals count %d != positions %d", pi, len(part.Mesh.Normals), len(part.Mesh.Positions))
				}
				if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
					t.Fatalf("part %d uvs count %d != positions %d", pi, len(part.Mesh.UVs), len(part.Mesh.Positions))
				}
				for ni, n := range part.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] not unit length: len=%v (%v)", pi, ni, l, n)
					}
				}
			}

			// Verify sign_panel UVs lie cleanly inside [0, 1] x [0, 1].
			for ui, uv := range parts[1].Mesh.UVs {
				if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
					t.Fatalf("sign_panel UV[%d] out of [0,1]^2: %v", ui, uv)
				}
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, st.name+".glb")
			wrep, err := WriteMeshSignGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshSignGLB(%s) failed: %v", st.name, err)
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
				t.Fatalf("gltf.Load(%s) failed: %v", st.name, err)
			}
			if len(g.Materials) != 2 {
				t.Fatalf("gltf materials = %d, want 2", len(g.Materials))
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("expected glTF meshes in %s", st.name)
			}
			totalPrims := 0
			for _, m := range g.Meshes {
				totalPrims += len(m.Primitives)
			}
			if totalPrims != 2 {
				t.Fatalf("expected 2 glTF primitives, got %d", totalPrims)
			}
		})
	}
}

func TestMeshSignExplicitHeight(t *testing.T) {
	for _, style := range []string{"waypost", "tavern", "noticeboard", "roadsign", "billboard"} {
		opts := DefaultMeshSignOptions()
		opts.Style = style
		opts.Height = 3.0

		_, rep, err := BuildMeshSign(opts)
		if err != nil {
			t.Fatalf("BuildMeshSign(%s, height=3.0) failed: %v", style, err)
		}
		if rep.BoundsMin[1] != 0 {
			t.Fatalf("%s: BoundsMin[1] = %v, want 0", style, rep.BoundsMin[1])
		}
		if math.Abs(rep.BoundsMax[1]-3.0) > 1e-3 {
			t.Fatalf("%s: BoundsMax[1] = %v, want ~3.0", style, rep.BoundsMax[1])
		}
	}
}

func TestMeshSignWaypostBoardsScaling(t *testing.T) {
	opts1 := DefaultMeshSignOptions()
	opts1.Style = "waypost"
	opts1.Boards = 1
	_, rep1, err := BuildMeshSign(opts1)
	if err != nil {
		t.Fatalf("Boards=1 failed: %v", err)
	}

	opts5 := DefaultMeshSignOptions()
	opts5.Style = "waypost"
	opts5.Boards = 5
	_, rep5, err := BuildMeshSign(opts5)
	if err != nil {
		t.Fatalf("Boards=5 failed: %v", err)
	}

	if rep1.Boards != 1 || rep5.Boards != 5 {
		t.Fatalf("unexpected boards counts: %d, %d", rep1.Boards, rep5.Boards)
	}
	if rep5.Triangles <= rep1.Triangles {
		t.Fatalf("expected Boards=5 (%d tris) > Boards=1 (%d tris)", rep5.Triangles, rep1.Triangles)
	}
}

func TestMeshSignDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshSignOptions{
		Style:      "waypost",
		Height:     2.6,
		Boards:     4,
		PostColor:  "#4a3525",
		PanelColor: "#d8bc8e",
		Seed:       42,
	}

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshSignGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshSignGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLBs across repeated runs")
	}
}

func TestMeshSignInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts MeshSignOptions
	}{
		{"bad style", MeshSignOptions{Style: "neon"}},
		{"negative height", MeshSignOptions{Height: -1}},
		{"nan height", MeshSignOptions{Height: math.NaN()}},
		{"inf height", MeshSignOptions{Height: math.Inf(1)}},
		{"negative boards", MeshSignOptions{Boards: -1}},
		{"too many boards", MeshSignOptions{Boards: 7}},
		{"bad post color", MeshSignOptions{PostColor: "not-hex"}},
		{"short panel color", MeshSignOptions{PanelColor: "#123"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshSign(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSignGLB("", DefaultMeshSignOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
