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

func TestMeshBalconyAllStyles(t *testing.T) {
	styles := []struct {
		name      string
		submeshes int
		mats      []string
	}{
		{"iron", 2, []string{"deck", "rail"}},
		{"stone", 2, []string{"deck", "rail"}},
		{"modern", 3, []string{"deck", "rail", "glass"}},
		{"fireescape", 2, []string{"deck", "rail"}},
		{"medieval", 2, []string{"deck", "rail"}},
	}
	dir := t.TempDir()

	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			opts := DefaultMeshBalconyOptions()
			opts.Style = st.name

			built, rep, err := BuildMeshBalcony(opts)
			if err != nil {
				t.Fatalf("BuildMeshBalcony(%s): %v", st.name, err)
			}
			if rep.Style != st.name {
				t.Fatalf("style = %q, want %q", rep.Style, st.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != st.submeshes {
				t.Fatalf("unexpected counts for %s: %+v", st.name, rep)
			}
			// Wall-mounted origin: Z starts at 0 and projects toward +Z; deck slab extends below Y=0, rail above Y=0.
			if rep.BoundsMin[2] != 0 {
				t.Fatalf("%s: expected wall-mounted BoundsMin[2]==0, got %g", st.name, rep.BoundsMin[2])
			}
			if rep.BoundsMax[2] < opts.Depth*0.95 {
				t.Fatalf("%s: expected BoundsMax[2] >= %g, got %g", st.name, opts.Depth*0.95, rep.BoundsMax[2])
			}
			if rep.BoundsMin[1] >= 0 {
				t.Fatalf("%s: expected slab/corbels below Y=0, got BoundsMin[1]=%g", st.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.RailHeight-1e-4 {
				t.Fatalf("%s: expected railing reaching railHeight %g, got BoundsMax[1]=%g", st.name, opts.RailHeight, rep.BoundsMax[1])
			}

			matNames := make(map[string]bool)
			for pi, part := range built.Drawables[0].Parts {
				matNames[part.Material.Name] = true
				nVerts := len(part.Mesh.Positions)
				if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
					t.Fatalf("%s part %d: attribute length mismatch", st.name, pi)
				}
				for vi, n := range part.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("%s part %d vert %d: normal not unit length (%g)", st.name, pi, vi, l)
					}
				}
				for vi, uv := range part.Mesh.UVs {
					if !mblcIsFinite(float64(uv.X)) || !mblcIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d: non-finite UV (%v)", st.name, pi, vi, uv)
					}
				}
				for ii, idx := range part.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("%s part %d index %d out of range (%d >= %d)", st.name, pi, ii, idx, nVerts)
					}
				}
				if part.Material.Name == "glass" {
					if part.Material.AlphaMode != render3d.AlphaBlend {
						t.Fatalf("%s: glass alpha mode = %v, want AlphaBlend", st.name, part.Material.AlphaMode)
					}
					if !part.Material.DoubleSided {
						t.Fatalf("%s: glass should be DoubleSided", st.name)
					}
					if math.Abs(float64(part.Material.Roughness)-0.08) > 1e-5 {
						t.Fatalf("%s: glass roughness = %g, want 0.08", st.name, part.Material.Roughness)
					}
					if math.Abs(float64(part.Material.BaseColor.W)-0.35) > 1e-5 {
						t.Fatalf("%s: glass alpha = %g, want 0.35", st.name, part.Material.BaseColor.W)
					}
				}
			}
			for _, want := range st.mats {
				if !matNames[want] {
					t.Fatalf("%s: missing expected material %q (got %v)", st.name, want, matNames)
				}
			}

			// GLB round-trip check.
			outPath := filepath.Join(dir, st.name+".glb")
			wRep, err := WriteMeshBalconyGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBalconyGLB(%s): %v", st.name, err)
			}
			if wRep.Output != outPath || wRep.Triangles != rep.Triangles || wRep.Submeshes != rep.Submeshes {
				t.Fatalf("%s: write report mismatch: %+v vs %+v", st.name, wRep, rep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", st.name, err)
			}
			if len(g.Materials) != st.submeshes {
				t.Fatalf("%s: glTF materials = %d, want %d", st.name, len(g.Materials), st.submeshes)
			}
		})
	}
}

func TestMeshBalconyCorbelsToggle(t *testing.T) {
	for _, style := range []string{"iron", "stone", "modern", "fireescape", "medieval"} {
		t.Run(style, func(t *testing.T) {
			withOpts := DefaultMeshBalconyOptions()
			withOpts.Style = style
			withOpts.Corbels = true
			_, repWith, err := BuildMeshBalcony(withOpts)
			if err != nil {
				t.Fatalf("with corbels: %v", err)
			}

			withoutOpts := DefaultMeshBalconyOptions()
			withoutOpts.Style = style
			withoutOpts.Corbels = false
			_, repWithout, err := BuildMeshBalcony(withoutOpts)
			if err != nil {
				t.Fatalf("without corbels: %v", err)
			}

			if !repWith.Corbels || repWithout.Corbels {
				t.Fatalf("corbels flags not preserved: with=%t without=%t", repWith.Corbels, repWithout.Corbels)
			}
			if repWith.Triangles <= repWithout.Triangles {
				t.Fatalf("%s: enabling corbels should add triangles (with=%d, without=%d)", style, repWith.Triangles, repWithout.Triangles)
			}
			if repWith.BoundsMin[1] >= repWithout.BoundsMin[1] {
				t.Fatalf("%s: enabling corbels should extend underside lower (with=%g, without=%g)", style, repWith.BoundsMin[1], repWithout.BoundsMin[1])
			}
		})
	}
}

func TestMeshBalconyDimensionScaling(t *testing.T) {
	small := DefaultMeshBalconyOptions()
	small.Style = "stone"
	small.Width = 1.6
	small.Depth = 0.8
	small.RailHeight = 0.9
	_, repSmall, err := BuildMeshBalcony(small)
	if err != nil {
		t.Fatalf("small: %v", err)
	}

	large := DefaultMeshBalconyOptions()
	large.Style = "stone"
	large.Width = 4.2
	large.Depth = 1.6
	large.RailHeight = 1.3
	_, repLarge, err := BuildMeshBalcony(large)
	if err != nil {
		t.Fatalf("large: %v", err)
	}

	smallSpanX := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	largeSpanX := repLarge.BoundsMax[0] - repLarge.BoundsMin[0]
	if largeSpanX <= smallSpanX*2.0 {
		t.Fatalf("expected width scaling: smallSpanX=%g largeSpanX=%g", smallSpanX, largeSpanX)
	}
	if repLarge.BoundsMax[2] <= repSmall.BoundsMax[2]*1.5 {
		t.Fatalf("expected depth scaling: smallZ=%g largeZ=%g", repSmall.BoundsMax[2], repLarge.BoundsMax[2])
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]+0.3 {
		t.Fatalf("expected rail-height scaling: smallY=%g largeY=%g", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
	if repLarge.Triangles <= repSmall.Triangles {
		t.Fatalf("expected larger balcony to generate more balusters/corbels: small=%d large=%d", repSmall.Triangles, repLarge.Triangles)
	}
}

func TestMeshBalconyDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshBalconyOptions()
	opts.Style = "medieval"
	opts.Width = 3.1
	opts.Depth = 1.25
	opts.RailHeight = 1.1

	p1 := filepath.Join(dir, "b1.glb")
	p2 := filepath.Join(dir, "b2.glb")
	if _, err := WriteMeshBalconyGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshBalconyGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("gen mesh balcony GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshBalconyInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBalconyOptions)
	}{
		{"bad style", func(o *MeshBalconyOptions) { o.Style = "baroque" }},
		{"zero width", func(o *MeshBalconyOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshBalconyOptions) { o.Depth = -0.5 }},
		{"zero rail height", func(o *MeshBalconyOptions) { o.RailHeight = 0 }},
		{"inf width", func(o *MeshBalconyOptions) { o.Width = math.Inf(1) }},
		{"nan depth", func(o *MeshBalconyOptions) { o.Depth = math.NaN() }},
		{"nan rail height", func(o *MeshBalconyOptions) { o.RailHeight = math.NaN() }},
		{"bad deck color", func(o *MeshBalconyOptions) { o.DeckColor = "stone" }},
		{"bad rail color", func(o *MeshBalconyOptions) { o.RailColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBalconyOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBalcony(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBalconyGLB("", DefaultMeshBalconyOptions()); err == nil {
		t.Fatalf("expected error for empty output path, got nil")
	}
}
