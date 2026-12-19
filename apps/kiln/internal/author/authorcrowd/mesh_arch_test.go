package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshArchAllStyles(t *testing.T) {
	styles := []string{"roman", "gothic", "torii", "ruin", "scifi"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshArchOptions()
			opts.Style = style
			opts.Span = 3.2
			opts.Height = 4.2
			opts.Depth = 0.85
			opts.Segments = 12
			opts.Seed = 7

			built, rep, err := BuildMeshArch(opts)
			if err != nil {
				t.Fatalf("BuildMeshArch(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Submeshes != 2 {
				t.Fatalf("submeshes = %d, want 2", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("expected grounded BoundsMin[1] == 0, got %g", rep.BoundsMin[1])
			}
			totalW := rep.BoundsMax[0] - rep.BoundsMin[0]
			if totalW <= opts.Span {
				t.Fatalf("overall width %g must exceed Span %g", totalW, opts.Span)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 2 {
				t.Fatalf("expected 1 drawable with 2 parts, got %d drawables", len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			if parts[0].Material.Name != "arch_body" || parts[1].Material.Name != "arch_trim" {
				t.Fatalf("unexpected material names: %q, %q", parts[0].Material.Name, parts[1].Material.Name)
			}
			if style == "scifi" {
				em := parts[1].Material.Emissive
				if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
					t.Fatalf("expected scifi arch_trim to have non-zero emissive, got %+v", em)
				}
			}

			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("part %d (%s) is empty", pi, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) {
					t.Fatalf("part %d normals len %d != positions len %d", pi, len(m.Normals), len(m.Positions))
				}
				if len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d uvs len %d != positions len %d", pi, len(m.UVs), len(m.Positions))
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: len=%g (%+v)", pi, ni, l, n)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index %d out of range (%d >= %d)", pi, ii, idx, len(m.Positions))
					}
				}
			}

			// GLB write & gltf.Load round-trip.
			outPath := filepath.Join(dir, style+".glb")
			wrep, err := WriteMeshArchGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshArchGLB(%s) failed: %v", style, err)
			}
			if wrep.Output != outPath || wrep.Vertices != rep.Vertices || wrep.Triangles != rep.Triangles {
				t.Fatalf("write report mismatch: %+v vs %+v", wrep, rep)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != 2 {
				t.Fatalf("gltf materials = %d, want 2", len(g.Materials))
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
			primCount := 0
			for _, gm := range g.Meshes {
				primCount += len(gm.Primitives)
			}
			if primCount != 2 {
				t.Fatalf("gltf primitive count = %d, want 2", primCount)
			}
		})
	}
}

func TestMeshArchDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshArchOptions()
	opts.Style = "ruin"
	opts.Seed = 42

	p1 := filepath.Join(dir, "ruin1.glb")
	p2 := filepath.Join(dir, "ruin2.glb")
	if _, err := WriteMeshArchGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshArchGLB(p2, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output for ruin seed 42")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	p3 := filepath.Join(dir, "ruin3.glb")
	if _, err := WriteMeshArchGLB(p3, optsDiff); err != nil {
		t.Fatalf("write 3: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read 3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seeds to produce distinct ruin GLB output")
	}
}

func TestMeshArchColorOverrides(t *testing.T) {
	opts := DefaultMeshArchOptions()
	opts.Style = "roman"
	opts.Color = "#ff0000"
	opts.TrimColor = "#00ff00"

	built, _, err := BuildMeshArch(opts)
	if err != nil {
		t.Fatalf("BuildMeshArch color override failed: %v", err)
	}
	bodyColor := built.Drawables[0].Parts[0].Material.BaseColor
	trimColor := built.Drawables[0].Parts[1].Material.BaseColor
	if bodyColor.X < 0.9 || bodyColor.Y > 0.05 || bodyColor.Z > 0.05 {
		t.Fatalf("unexpected body base color: %+v", bodyColor)
	}
	if trimColor.Y < 0.9 || trimColor.X > 0.05 || trimColor.Z > 0.05 {
		t.Fatalf("unexpected trim base color: %+v", trimColor)
	}
}

func TestMeshArchInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshArchOptions)
	}{
		{"unknown style", func(o *MeshArchOptions) { o.Style = "baroque" }},
		{"zero span", func(o *MeshArchOptions) { o.Span = 0 }},
		{"neg span", func(o *MeshArchOptions) { o.Span = -1 }},
		{"nan span", func(o *MeshArchOptions) { o.Span = math.NaN() }},
		{"zero height", func(o *MeshArchOptions) { o.Height = 0 }},
		{"inf height", func(o *MeshArchOptions) { o.Height = math.Inf(1) }},
		{"zero depth", func(o *MeshArchOptions) { o.Depth = 0 }},
		{"segments too low", func(o *MeshArchOptions) { o.Segments = 3 }},
		{"segments too high", func(o *MeshArchOptions) { o.Segments = 49 }},
		{"bad color", func(o *MeshArchOptions) { o.Color = "red" }},
		{"bad trim color", func(o *MeshArchOptions) { o.TrimColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshArchOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshArch(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshArchGLB("", DefaultMeshArchOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
