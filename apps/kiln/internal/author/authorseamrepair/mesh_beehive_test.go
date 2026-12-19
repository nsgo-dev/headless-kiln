package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mbhvBoolPtr(v bool) *bool { return &v }

func TestMeshBeehiveAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []string{"langstroth", "skep", "wild", "log", "hotel"}

	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			opts := DefaultMeshBeehiveOptions()
			opts.Style = st
			built, rep, err := BuildMeshBeehive(opts)
			if err != nil {
				t.Fatalf("BuildMeshBeehive(%s) failed: %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("style = %q, want %q", rep.Style, st)
			}
			if !rep.Honey {
				t.Fatalf("expected honey=true by default for %s", st)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", st, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 3 {
				t.Fatalf("expected 3 PBR materials (body, roof, honey) for %s, got %v", st, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", st, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 0.45 {
				t.Fatalf("%s maxY=%.3f unexpectedly small", st, rep.BoundsMax[1])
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
					if !mbhvIsFinite(float64(uv.X)) || !mbhvIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %v", pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := mbhvVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := mbhvVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					geo := e1.Cross(e2)
					if geo.Len() <= 1e-10 {
						continue
					}
					vn := mbhvVec3{float64(m.Normals[i0].X), float64(m.Normals[i0].Y), float64(m.Normals[i0].Z)}
					if geo.Dot(vn) <= 0 {
						t.Fatalf("part %d tri %d winding disagrees with vertex normal", pi, ti/3)
					}
				}
			}
		})
	}
}

func TestMeshBeehiveBoxesAndHoneyToggles(t *testing.T) {
	// Langstroth: increasing boxes increases height and triangle count.
	opts1 := DefaultMeshBeehiveOptions()
	opts1.Style = "langstroth"
	opts1.Boxes = 1
	_, rep1, err := BuildMeshBeehive(opts1)
	if err != nil {
		t.Fatalf("langstroth 1 box failed: %v", err)
	}

	opts4 := opts1
	opts4.Boxes = 4
	_, rep4, err := BuildMeshBeehive(opts4)
	if err != nil {
		t.Fatalf("langstroth 4 boxes failed: %v", err)
	}
	if rep4.Triangles <= rep1.Triangles {
		t.Fatalf("expected more tris with 4 boxes than 1: %d vs %d", rep4.Triangles, rep1.Triangles)
	}
	if rep4.BoundsMax[1] <= rep1.BoundsMax[1]+0.4 {
		t.Fatalf("expected taller hive with 4 boxes than 1: %.3f vs %.3f", rep4.BoundsMax[1], rep1.BoundsMax[1])
	}

	// Disabling honey across all 5 styles reduces material count to 2, reduces triangles, and stays grounded.
	for _, st := range []string{"langstroth", "skep", "wild", "log", "hotel"} {
		withHoney := DefaultMeshBeehiveOptions()
		withHoney.Style = st
		_, repWith, err := BuildMeshBeehive(withHoney)
		if err != nil {
			t.Fatalf("%s with honey failed: %v", st, err)
		}

		noHoney := withHoney
		noHoney.Honey = mbhvBoolPtr(false)
		_, repNo, err := BuildMeshBeehive(noHoney)
		if err != nil {
			t.Fatalf("%s without honey failed: %v", st, err)
		}
		if repNo.Honey {
			t.Fatalf("%s expected honey=false", st)
		}
		if len(repNo.Materials) != 2 {
			t.Fatalf("%s without honey expected 2 materials, got %v", st, repNo.Materials)
		}
		if repNo.Triangles >= repWith.Triangles {
			t.Fatalf("%s without honey should have fewer tris: %d vs %d", st, repNo.Triangles, repWith.Triangles)
		}
		if math.Abs(repNo.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s without honey not grounded at Y=0: boundsMin=%v", st, repNo.BoundsMin)
		}
	}
}

func TestMeshBeehiveDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "hive_a.glb")
	outB := filepath.Join(dir, "hive_b.glb")
	outC := filepath.Join(dir, "hive_c.glb")

	opts := DefaultMeshBeehiveOptions()
	opts.Style = "skep"
	opts.BodyColor = "#d4ab55"
	opts.RoofColor = "#5e3e22"
	opts.HoneyColor = "#f2a413"
	opts.Seed = 42

	repA, err := WriteMeshBeehiveGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBeehiveGLB A failed: %v", err)
	}
	repB, err := WriteMeshBeehiveGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBeehiveGLB B failed: %v", err)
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
		t.Fatalf("same seed produced non-deterministic GLB bytes")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ for same seed: %+v vs %+v", repA, repB)
	}

	// Different seed yields distinct geometry.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshBeehiveGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshBeehiveGLB C failed: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}

	// gltf.Load round-trip check.
	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(doc.Materials))
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}
}

func TestMeshBeehiveValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBeehiveOptions)
	}{
		{"bad style", func(o *MeshBeehiveOptions) { o.Style = "anthill" }},
		{"boxes too low", func(o *MeshBeehiveOptions) { o.Boxes = 0 }},
		{"boxes too high", func(o *MeshBeehiveOptions) { o.Boxes = 5 }},
		{"bad body color", func(o *MeshBeehiveOptions) { o.BodyColor = "xyz" }},
		{"bad roof color", func(o *MeshBeehiveOptions) { o.RoofColor = "#12345" }},
		{"bad honey color", func(o *MeshBeehiveOptions) { o.HoneyColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBeehiveOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBeehive(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBeehiveGLB("   ", DefaultMeshBeehiveOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
