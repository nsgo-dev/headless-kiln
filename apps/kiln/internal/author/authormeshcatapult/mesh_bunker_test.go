package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBunkerAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		defaultAccent string
		wantEmissive  bool
	}{
		{"pillbox", "#9e8b66", false},
		{"shelter", "#c48a2b", false},
		{"guardhouse", "#2b3d4a", false},
		{"dugout", "#9e8b66", false},
		{"scifi", "#33d6ff", true},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshBunkerOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshBunker(opts)
			if err != nil {
				t.Fatalf("BuildMeshBunker(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Width != 4.5 || rep.Depth != 4.0 || rep.Height != 2.6 {
				t.Fatalf("unexpected default dimensions: %+v", rep)
			}
			if rep.Slits != 3 {
				t.Fatalf("slits = %d, want 3", rep.Slits)
			}
			if rep.AccentColor != tc.defaultAccent {
				t.Fatalf("accentColor = %q, want %q", rep.AccentColor, tc.defaultAccent)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("submeshes = %d, want 3", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want ~%v", rep.BoundsMax[1], opts.Height)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("expected 1 drawable with 3 parts, got %d drawables", len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			if parts[0].Material.Name != "bunker_wall" ||
				parts[1].Material.Name != "bunker_metal" ||
				parts[2].Material.Name != "bunker_accent" {
				t.Fatalf("unexpected material names: %q, %q, %q",
					parts[0].Material.Name, parts[1].Material.Name, parts[2].Material.Name)
			}

			em := parts[2].Material.Emissive
			hasEmissive := em.X > 0 || em.Y > 0 || em.Z > 0
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("style %s emissive=%v (%+v), want %v", tc.style, hasEmissive, em, tc.wantEmissive)
			}

			// Verify outward unit normals, finite UVs, and valid indices on every submesh.
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d nrm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: len=%v n=%+v", pi, ni, l, n)
					}
				}
				for ui, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("part %d uv %d non-finite: %+v", pi, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through WriteMeshBunkerGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshBunkerGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBunkerGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(doc.Materials) != 3 {
				t.Fatalf("gltf materials = %d, want 3", len(doc.Materials))
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshBunkerSlitsAndDimensions(t *testing.T) {
	// Verify slit counts 1..5 increase geometry detail on pillbox and scifi.
	for _, style := range []string{"pillbox", "scifi"} {
		t.Run(style, func(t *testing.T) {
			var prevTris int
			for slits := 1; slits <= 5; slits++ {
				opts := DefaultMeshBunkerOptions()
				opts.Style = style
				opts.Slits = slits
				_, rep, err := BuildMeshBunker(opts)
				if err != nil {
					t.Fatalf("BuildMeshBunker(%s, slits=%d): %v", style, slits, err)
				}
				if rep.Slits != slits {
					t.Fatalf("rep.Slits = %d, want %d", rep.Slits, slits)
				}
				if slits > 1 && rep.Triangles <= prevTris {
					t.Fatalf("%s slits=%d triangles=%d did not grow over slits=%d (%d)",
						style, slits, rep.Triangles, slits-1, prevTris)
				}
				prevTris = rep.Triangles
			}
		})
	}

	// Verify dimension scaling and custom colors.
	opts := MeshBunkerOptions{
		Style:       "shelter",
		Width:       7.0,
		Depth:       6.2,
		Height:      3.4,
		Slits:       2,
		WallColor:   "#666b63",
		MetalColor:  "#2b3036",
		AccentColor: "#dd9922",
		Seed:        42,
	}
	_, rep, err := BuildMeshBunker(opts)
	if err != nil {
		t.Fatalf("BuildMeshBunker custom: %v", err)
	}
	if rep.BoundsMin[1] != 0 || math.Abs(rep.BoundsMax[1]-3.4) > 1e-3 {
		t.Fatalf("unexpected Y bounds: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}
	spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
	spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
	if spanX < 6.0 || spanX > 7.5 {
		t.Fatalf("unexpected X span %.3f for width 7.0", spanX)
	}
	if spanZ < 5.5 || spanZ > 6.8 {
		t.Fatalf("unexpected Z span %.3f for depth 6.2", spanZ)
	}
	if rep.WallColor != "#666b63" || rep.MetalColor != "#2b3036" || rep.AccentColor != "#dd9922" {
		t.Fatalf("unexpected colors in report: %+v", rep)
	}
}

func TestMeshBunkerDeterministicAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshBunkerOptions()
	opts.Style = "dugout"
	opts.Seed = 77

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshBunkerGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshBunkerGLB(p2, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// Different seed should yield deterministic distinct variation.
	opts.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshBunkerGLB(p3, opts); err != nil {
		t.Fatalf("third write: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read third: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshBunkerInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts MeshBunkerOptions
	}{
		{"bad style", MeshBunkerOptions{Style: "castle"}},
		{"negative width", MeshBunkerOptions{Style: "pillbox", Width: -2}},
		{"nan width", MeshBunkerOptions{Style: "pillbox", Width: math.NaN()}},
		{"inf depth", MeshBunkerOptions{Style: "pillbox", Depth: math.Inf(1)}},
		{"negative height", MeshBunkerOptions{Style: "shelter", Height: -1}},
		{"slits too high", MeshBunkerOptions{Style: "pillbox", Slits: 6}},
		{"slits negative", MeshBunkerOptions{Style: "pillbox", Slits: -1}},
		{"bad wall color", MeshBunkerOptions{Style: "pillbox", WallColor: "concrete"}},
		{"bad metal color", MeshBunkerOptions{Style: "pillbox", MetalColor: "#12345"}},
		{"bad accent color", MeshBunkerOptions{Style: "scifi", AccentColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshBunker(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshBunkerGLB("", DefaultMeshBunkerOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
