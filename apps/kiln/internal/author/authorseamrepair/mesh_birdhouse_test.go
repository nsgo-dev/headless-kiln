package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mbrdBoolPtr(v bool) *bool { return &v }

func TestMeshBirdhouseAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []struct {
		name           string
		wantHeight     float64
		wantPost       bool
		wantMaterials  int
		wantAccentName string
	}{
		{"cottage", 1.5, true, 4, "birdhouse_recess"},
		{"dovecote", 2.2, false, 4, "dovecote_recess"},
		{"feeder", 1.5, true, 4, "feeder_seeds"},
		{"birdbath", 0.9, false, 4, "birdbath_water"},
		{"gourd", 1.5, true, 4, "gourd_recess"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBirdhouseOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshBirdhouse(opts)
			if err != nil {
				t.Fatalf("BuildMeshBirdhouse(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Post != tc.wantPost {
				t.Fatalf("%s post = %v, want %v", tc.name, rep.Post, tc.wantPost)
			}
			if math.Abs(rep.Height-tc.wantHeight) > 1e-6 {
				t.Fatalf("%s height = %.3f, want %.3f", tc.name, rep.Height, tc.wantHeight)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != tc.wantMaterials {
				t.Fatalf("expected %d PBR materials for %s, got %v", tc.wantMaterials, tc.name, rep.Materials)
			}
			if rep.Materials[len(rep.Materials)-1] != tc.wantAccentName {
				t.Fatalf("%s accent material = %q, want %q", tc.name, rep.Materials[len(rep.Materials)-1], tc.wantAccentName)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-tc.wantHeight) > 1e-3 {
				t.Fatalf("%s maxY = %.4f, want %.4f", tc.name, rep.BoundsMax[1], tc.wantHeight)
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
					if !mbrdIsFinite(float64(uv.X)) || !mbrdIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %v", pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := mbrdVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := mbrdVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					geo := e1.Cross(e2)
					if geo.Len() <= 1e-10 {
						continue
					}
					vn := mbrdVec3{float64(m.Normals[i0].X), float64(m.Normals[i0].Y), float64(m.Normals[i0].Z)}
					if geo.Dot(vn) <= 0 {
						t.Fatalf("part %d tri %d winding disagrees with vertex normal", pi, ti/3)
					}
				}
			}
		})
	}
}

func TestMeshBirdhousePostToggleAndHeightOverride(t *testing.T) {
	for _, st := range []string{"cottage", "feeder", "gourd"} {
		t.Run(st, func(t *testing.T) {
			withPost := DefaultMeshBirdhouseOptions()
			withPost.Style = st
			withPost.Post = mbrdBoolPtr(true)
			_, repWith, err := BuildMeshBirdhouse(withPost)
			if err != nil {
				t.Fatalf("%s with post failed: %v", st, err)
			}

			noPost := DefaultMeshBirdhouseOptions()
			noPost.Style = st
			noPost.Post = mbrdBoolPtr(false)
			_, repNo, err := BuildMeshBirdhouse(noPost)
			if err != nil {
				t.Fatalf("%s without post failed: %v", st, err)
			}

			if !repWith.Post || repNo.Post {
				t.Fatalf("%s post flags mismatch: with=%v no=%v", st, repWith.Post, repNo.Post)
			}
			if math.Abs(repWith.BoundsMax[1]-1.5) > 1e-3 {
				t.Fatalf("%s with post maxY=%.4f, want 1.5", st, repWith.BoundsMax[1])
			}
			if math.Abs(repNo.BoundsMax[1]-0.36) > 1e-3 {
				t.Fatalf("%s without post maxY=%.4f, want 0.36", st, repNo.BoundsMax[1])
			}
			if math.Abs(repNo.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s without post not grounded: minY=%v", st, repNo.BoundsMin[1])
			}
		})
	}

	// Explicit height override scales the prop accurately.
	custom := DefaultMeshBirdhouseOptions()
	custom.Style = "birdbath"
	custom.Height = 1.25
	_, repCustom, err := BuildMeshBirdhouse(custom)
	if err != nil {
		t.Fatalf("custom height birdbath failed: %v", err)
	}
	if math.Abs(repCustom.BoundsMax[1]-1.25) > 1e-3 {
		t.Fatalf("birdbath custom height maxY=%.4f, want 1.25", repCustom.BoundsMax[1])
	}
}

func TestMeshBirdhouseDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := DefaultMeshBirdhouseOptions()
	opts.Style = "dovecote"
	opts.BodyColor = "#e5dccb"
	opts.RoofColor = "#3d4c5c"
	opts.PostColor = "#6e4b2c"
	opts.Seed = 42

	repA, err := WriteMeshBirdhouseGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBirdhouseGLB A failed: %v", err)
	}
	repB, err := WriteMeshBirdhouseGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBirdhouseGLB B failed: %v", err)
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
		t.Fatalf("expected byte-identical GLB for same seed")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch for identical runs")
	}

	// Verify glTF round-trip.
	g, err := gltf.Load(rawA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) != 4 {
		t.Fatalf("unexpected glTF structure: meshes=%d materials=%d", len(g.Meshes), len(g.Materials))
	}

	// Different seed produces different geometry.
	opts.Seed = 99
	if _, err := WriteMeshBirdhouseGLB(outC, opts); err != nil {
		t.Fatalf("WriteMeshBirdhouseGLB C failed: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}
}

func TestMeshBirdhouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBirdhouseOptions)
	}{
		{"bad style", func(o *MeshBirdhouseOptions) { o.Style = "treehouse" }},
		{"negative height", func(o *MeshBirdhouseOptions) { o.Height = -0.5 }},
		{"too short", func(o *MeshBirdhouseOptions) { o.Height = 0.05 }},
		{"too tall", func(o *MeshBirdhouseOptions) { o.Height = 15.0 }},
		{"nan height", func(o *MeshBirdhouseOptions) { o.Height = math.NaN() }},
		{"bad body color", func(o *MeshBirdhouseOptions) { o.BodyColor = "red" }},
		{"bad roof color", func(o *MeshBirdhouseOptions) { o.RoofColor = "#12345" }},
		{"bad post color", func(o *MeshBirdhouseOptions) { o.PostColor = "#gggggg" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBirdhouseOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBirdhouse(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBirdhouseGLB("", DefaultMeshBirdhouseOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
