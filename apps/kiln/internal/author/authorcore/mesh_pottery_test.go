package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPotteryAllStyles(t *testing.T) {
	styles := MeshPotteryStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d: %v", len(styles), styles)
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshPotteryOptions()
			opts.Style = style
			opts.HandlesExplicit = false

			b, rep, err := BuildMeshPottery(opts)
			if err != nil {
				t.Fatalf("BuildMeshPottery(%s): %v", style, err)
			}
			if b == nil || len(b.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %v", b)
			}
			wantHandles := style == "amphora" || style == "urn"
			if rep.Handles != wantHandles {
				t.Errorf("handles = %t, want %t", rep.Handles, wantHandles)
			}
			wantMats := 2
			if style == "planter" {
				wantMats = 3
			}
			if rep.Materials != wantMats || rep.Submeshes != wantMats {
				t.Errorf("materials=%d submeshes=%d, want %d", rep.Materials, rep.Submeshes, wantMats)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Errorf("expected non-empty mesh, got %d verts, %d tris", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Errorf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Errorf("BoundsMax[1] = %v, want >= %v", rep.BoundsMax[1], opts.Height*0.95)
			}

			var sumVerts, sumTris int
			for pi, part := range b.Drawables[0].Parts {
				m := part.Mesh
				sumVerts += len(m.Positions)
				sumTris += len(m.Indices) / 3
				if len(m.Normals) != len(m.Positions) {
					t.Fatalf("part %d: normals len %d != positions len %d", pi, len(m.Normals), len(m.Positions))
				}
				if len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d: uvs len %d != positions len %d", pi, len(m.UVs), len(m.Positions))
				}
				if len(m.Tangents) != len(m.Positions) {
					t.Fatalf("part %d: tangents len %d != positions len %d", pi, len(m.Tangents), len(m.Positions))
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] length = %v, want 1", pi, i, l)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || uv.X < -1e-4 || uv.X > 1.0001 || uv.Y < -1e-4 || uv.Y > 1.0001 {
						t.Fatalf("part %d uv[%d] = (%v, %v) out of [0,1]", pi, i, uv.X, uv.Y)
					}
				}
				for i := 0; i+2 < len(m.Indices); i += 3 {
					i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
					if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
						t.Fatalf("part %d tri %d index out of bounds", pi, i/3)
					}
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					fn := mpotCross3(e1, e2)
					n0, n1, n2 := m.Normals[i0], m.Normals[i1], m.Normals[i2]
					avgN := [3]float64{
						float64(n0.X + n1.X + n2.X),
						float64(n0.Y + n1.Y + n2.Y),
						float64(n0.Z + n1.Z + n2.Z),
					}
					if mpotDot3(fn, avgN) <= 0 {
						t.Fatalf("part %d tri %d has inverted winding relative to vertex normals", pi, i/3)
					}
				}
			}
			if sumVerts != rep.Vertices || sumTris != rep.Triangles {
				t.Errorf("report counts (%d, %d) != sum (%d, %d)", rep.Vertices, rep.Triangles, sumVerts, sumTris)
			}
		})
	}
}

func TestMeshPotteryHandlesAndLidToggles(t *testing.T) {
	base := DefaultMeshPotteryOptions()
	base.Style = "urn"
	base.Handles = false
	base.HandlesExplicit = true
	base.Lid = false

	_, repPlain, err := BuildMeshPottery(base)
	if err != nil {
		t.Fatalf("plain urn: %v", err)
	}
	if repPlain.Handles || repPlain.Lid {
		t.Fatalf("expected handles=false lid=false, got %+v", repPlain)
	}

	withHandles := base
	withHandles.Handles = true
	withHandles.HandlesExplicit = true
	_, repHandles, err := BuildMeshPottery(withHandles)
	if err != nil {
		t.Fatalf("urn with handles: %v", err)
	}
	if !repHandles.Handles {
		t.Errorf("expected handles=true")
	}
	if repHandles.Triangles <= repPlain.Triangles {
		t.Errorf("expected handles to add triangles: plain=%d handles=%d", repPlain.Triangles, repHandles.Triangles)
	}
	if repHandles.BoundsMax[0] <= repPlain.BoundsMax[0] {
		t.Errorf("expected handles to widen +X bound: plain=%v handles=%v", repPlain.BoundsMax[0], repHandles.BoundsMax[0])
	}

	withLid := base
	withLid.Lid = true
	_, repLid, err := BuildMeshPottery(withLid)
	if err != nil {
		t.Fatalf("urn with lid: %v", err)
	}
	if !repLid.Lid {
		t.Errorf("expected lid=true")
	}
	if repLid.Triangles <= repPlain.Triangles {
		t.Errorf("expected lid to add triangles: plain=%d lid=%d", repPlain.Triangles, repLid.Triangles)
	}
	if repLid.BoundsMax[1] <= repPlain.BoundsMax[1]+0.05 {
		t.Errorf("expected lid to increase height: plain=%v lid=%v", repPlain.BoundsMax[1], repLid.BoundsMax[1])
	}
	if math.Abs(repLid.BoundsMin[1]) > 1e-5 {
		t.Errorf("expected grounded lid urn, got BoundsMin[1]=%v", repLid.BoundsMin[1])
	}
}

func TestMeshPotteryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "pot1.glb")
	out2 := filepath.Join(dir, "pot2.glb")
	out3 := filepath.Join(dir, "pot3.glb")

	opts := DefaultMeshPotteryOptions()
	opts.Style = "amphora"
	opts.Height = 0.80
	opts.Radius = 0.28
	opts.Segments = 20
	opts.Lid = true
	opts.Seed = 42

	rep1, err := MeshPotteryGLB(out1, opts)
	if err != nil {
		t.Fatalf("MeshPotteryGLB 1: %v", err)
	}
	rep2, err := MeshPotteryGLB(out2, opts)
	if err != nil {
		t.Fatalf("MeshPotteryGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read pot1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read pot2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output for same seed")
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Errorf("reports diverged: %+v vs %+v", rep1, rep2)
	}

	// Verify gltf.Load round-trip.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Materials) < 2 {
		t.Errorf("unexpected loaded glTF counts: meshes=%d materials=%d", len(doc.Meshes), len(doc.Materials))
	}

	// Different seed should still succeed and produce distinct bytes.
	opts.Seed = 99
	if _, err := MeshPotteryGLB(out3, opts); err != nil {
		t.Fatalf("MeshPotteryGLB seed 99: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read pot3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Errorf("expected different seed to produce distinct handmade profile")
	}
	if _, err := gltf.Load(b3, nil); err != nil {
		t.Fatalf("gltf.Load seed 99 failed: %v", err)
	}
}

func TestMeshPotteryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshPotteryOptions)
	}{
		{"unknown style", func(o *MeshPotteryOptions) { o.Style = "teapot" }},
		{"zero height", func(o *MeshPotteryOptions) { o.Height = 0 }},
		{"negative height", func(o *MeshPotteryOptions) { o.Height = -0.5 }},
		{"nan height", func(o *MeshPotteryOptions) { o.Height = math.NaN() }},
		{"zero radius", func(o *MeshPotteryOptions) { o.Radius = 0 }},
		{"inf radius", func(o *MeshPotteryOptions) { o.Radius = math.Inf(1) }},
		{"segments too low", func(o *MeshPotteryOptions) { o.Segments = 5 }},
		{"segments too high", func(o *MeshPotteryOptions) { o.Segments = 200 }},
		{"bad body color", func(o *MeshPotteryOptions) { o.BodyColor = "red" }},
		{"bad trim color", func(o *MeshPotteryOptions) { o.TrimColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPotteryOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshPottery(opts); err == nil {
				t.Errorf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := MeshPotteryGLB("", DefaultMeshPotteryOptions()); err == nil {
		t.Errorf("expected error for empty output path")
	}
}
