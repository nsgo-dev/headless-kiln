package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSofaAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []struct {
		name        string
		wantMat0    string
		extraDepthZ bool
	}{
		{"modern", "sofa_fabric", false},
		{"chesterfield", "sofa_leather", false},
		{"sectional", "sofa_fabric", true},
		{"loveseat", "sofa_fabric", false},
		{"daybed", "sofa_velvet", false},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSofaOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshSofa(opts)
			if err != nil {
				t.Fatalf("BuildMeshSofa(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 4 || rep.Materials[0] != tc.wantMat0 {
				t.Fatalf("expected 4 PBR materials, two of them pillows', starting with %q for %s, got %v", tc.wantMat0, tc.name, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.85 || rep.BoundsMax[1] > opts.Height*1.20 {
				t.Fatalf("%s maxY=%.3f out of expected range for height=%.3f", tc.name, rep.BoundsMax[1], opts.Height)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-opts.Length) > 0.25 {
				t.Fatalf("%s X span=%.3f far from length=%.3f", tc.name, spanX, opts.Length)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if tc.extraDepthZ {
				if spanZ <= opts.Depth*1.30 {
					t.Fatalf("sectional expected extended chaise Z span > %.3f, got %.3f", opts.Depth*1.30, spanZ)
				}
			} else if math.Abs(spanZ-opts.Depth) > 0.25 {
				t.Fatalf("%s Z span=%.3f far from depth=%.3f", tc.name, spanZ, opts.Depth)
			}

			// Verify unit outward normals, finite UVs, and valid winding on every triangle.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch", pi)
				}
				for vi, n := range m.Normals {
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal len=%.6f", pi, vi, nl)
					}
				}
				for vi, uv := range m.UVs {
					if !msfaIsFinite(float64(uv.X)) || !msfaIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %v", pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := msfaVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := msfaVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					geo := e1.Cross(e2)
					if geo.Len() <= 1e-10 {
						continue
					}
					vn := msfaVec3{float64(m.Normals[i0].X), float64(m.Normals[i0].Y), float64(m.Normals[i0].Z)}
					if geo.Dot(vn) <= 0 {
						t.Fatalf("part %d tri %d winding disagrees with vertex normal (dot=%.6f)", pi, ti/3, geo.Dot(vn))
					}
				}
			}
		})
	}
}

func TestMeshSofaSeatsAndPillowsOptions(t *testing.T) {
	base := DefaultMeshSofaOptions()
	base.Style = "modern"
	base.Seats = 2
	base.Pillows = 0
	_, rep2NoPillows, err := BuildMeshSofa(base)
	if err != nil {
		t.Fatalf("2-seat 0-pillow failed: %v", err)
	}
	if len(rep2NoPillows.Materials) != 2 {
		t.Fatalf("expected 2 materials with 0 pillows, got %v", rep2NoPillows.Materials)
	}

	moreSeats := base
	moreSeats.Seats = 4
	_, rep4NoPillows, err := BuildMeshSofa(moreSeats)
	if err != nil {
		t.Fatalf("4-seat 0-pillow failed: %v", err)
	}
	if rep4NoPillows.Triangles <= rep2NoPillows.Triangles {
		t.Fatalf("expected more triangles with 4 seats than 2: %d vs %d", rep4NoPillows.Triangles, rep2NoPillows.Triangles)
	}

	withPillows := base
	withPillows.Pillows = 4
	_, repWithPillows, err := BuildMeshSofa(withPillows)
	if err != nil {
		t.Fatalf("2-seat 4-pillow failed: %v", err)
	}
	if len(repWithPillows.Materials) != 4 {
		t.Fatalf("expected 4 materials with 4 pillows, got %v", repWithPillows.Materials)
	}
	if repWithPillows.Triangles <= rep2NoPillows.Triangles {
		t.Fatalf("expected more triangles with 4 pillows than 0: %d vs %d", repWithPillows.Triangles, rep2NoPillows.Triangles)
	}

	// Daybed with 0 pillows should also omit pillow material cleanly.
	db := DefaultMeshSofaOptions()
	db.Style = "daybed"
	db.Pillows = 0
	_, repDB, err := BuildMeshSofa(db)
	if err != nil {
		t.Fatalf("daybed 0 pillows failed: %v", err)
	}
	if len(repDB.Materials) != 2 {
		t.Fatalf("expected 2 materials for daybed with 0 pillows, got %v", repDB.Materials)
	}
}

func TestMeshSofaDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sofa_a.glb")
	outB := filepath.Join(dir, "sofa_b.glb")
	outC := filepath.Join(dir, "sofa_c.glb")

	opts := DefaultMeshSofaOptions()
	opts.Style = "chesterfield"
	opts.Length = 2.4
	opts.Depth = 0.95
	opts.Height = 0.82
	opts.Seats = 3
	opts.Pillows = 2
	opts.FabricColor = "#5a281d"
	opts.PillowColor = "#b58d42"
	opts.LegColor = "#2f1b10"
	opts.Seed = 42

	repA, err := WriteMeshSofaGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSofaGLB A failed: %v", err)
	}
	repB, err := WriteMeshSofaGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSofaGLB B failed: %v", err)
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
		t.Fatalf("non-deterministic GLB bytes for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between deterministic runs: %+v vs %+v", repA, repB)
	}

	// Different seed produces distinct geometry bytes.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshSofaGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSofaGLB C failed: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to vary cushion/pillow placement")
	}

	// gltf.Load round-trip check.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected non-empty meshes in GLB")
	}
}

func TestMeshSofaValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshSofaOptions)
	}{
		{"bad style", func(o *MeshSofaOptions) { o.Style = "hammock" }},
		{"length too small", func(o *MeshSofaOptions) { o.Length = 0.5 }},
		{"length too large", func(o *MeshSofaOptions) { o.Length = 6.0 }},
		{"length NaN", func(o *MeshSofaOptions) { o.Length = math.NaN() }},
		{"depth too small", func(o *MeshSofaOptions) { o.Depth = 0.3 }},
		{"depth too large", func(o *MeshSofaOptions) { o.Depth = 3.5 }},
		{"height too small", func(o *MeshSofaOptions) { o.Height = 0.3 }},
		{"height too large", func(o *MeshSofaOptions) { o.Height = 2.0 }},
		{"seats too small", func(o *MeshSofaOptions) { o.Seats = 1 }},
		{"seats too large", func(o *MeshSofaOptions) { o.Seats = 5 }},
		{"pillows negative", func(o *MeshSofaOptions) { o.Pillows = -1 }},
		{"pillows too large", func(o *MeshSofaOptions) { o.Pillows = 5 }},
		{"bad fabric color", func(o *MeshSofaOptions) { o.FabricColor = "blue" }},
		{"bad pillow color", func(o *MeshSofaOptions) { o.PillowColor = "#123" }},
		{"bad second pillow color", func(o *MeshSofaOptions) { o.PillowColor = "#112233,red" }},
		{"bad pillow pattern", func(o *MeshSofaOptions) { o.PillowPattern = "paisley" }},
		{"bad fabric", func(o *MeshSofaOptions) { o.Fabric = "chain mail" }},
		{"bad throw", func(o *MeshSofaOptions) { o.Throw = "front" }},
		{"throw without arms", func(o *MeshSofaOptions) { o.Style, o.Throw = "daybed", "right" }},
		{"bad leg color", func(o *MeshSofaOptions) { o.LegColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSofaOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshSofa(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSofaGLB("", DefaultMeshSofaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// TestMeshSofaThrowAndPatterns checks that a blanket and woven pillows bring their own materials, that a colour alone lays the blanket, and that pillows of one colour share a material.
func TestMeshSofaThrowAndPatterns(t *testing.T) {
	materials := func(change func(*MeshSofaOptions)) string {
		opts := DefaultMeshSofaOptions()
		opts.Pillows = 4
		change(&opts)
		_, rep, err := BuildMeshSofa(opts)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(rep.Materials, " ")
	}
	for _, c := range []struct {
		change func(*MeshSofaOptions)
		want   string
	}{
		{func(o *MeshSofaOptions) { o.PillowColor = "#a04030" }, "sofa_fabric sofa_pillow sofa_legs"},
		{func(o *MeshSofaOptions) { o.PillowColor, o.ThrowColor = "#a04030", "#d0c0a0" }, "sofa_fabric sofa_pillow throw_wool throw_fringe sofa_legs"},
		{func(o *MeshSofaOptions) { o.Throw, o.PillowPattern = "left", "stripes" }, "sofa_fabric sofa_pillow sofa_pillow_2_stripes throw_wool throw_fringe sofa_legs"},
		{func(o *MeshSofaOptions) { o.Fabric, o.PillowColor = "velvet", "#a04030" }, "sofa_velvet sofa_pillow sofa_legs"},
	} {
		if got := materials(c.change); got != c.want {
			t.Errorf("materials %q, want %q", got, c.want)
		}
	}
}
