package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMeshSpearAllStyles(t *testing.T) {
	styles := []string{"spear", "lance", "trident", "glaive", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshSpearOptions()
			opts.Style = style
			opts.Length = 2.2

			built, rep, err := BuildMeshSpear(opts)
			if err != nil {
				t.Fatalf("BuildMeshSpear(%s) failed: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style: got %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 3 {
				t.Fatalf("submeshes for %s: got %d, want 3", style, rep.Submeshes)
			}
			// Grip-centered origin: butt at Y < 0, tip at Y > 0, total span == Length.
			if rep.BoundsMin[1] >= 0 || rep.BoundsMax[1] <= 0 {
				t.Fatalf("%s not grip-centered around Y=0: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			if math.Abs(spanY-opts.Length) > 1e-4 {
				t.Fatalf("%s length mismatch: spanY=%v, want %v (min=%v max=%v)", style, spanY, opts.Length, rep.BoundsMin, rep.BoundsMax)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 3 {
				t.Fatalf("%s expected 3 parts, got %d", style, len(parts))
			}

			// Verify scifi blade has emissive glow.
			if style == "scifi" {
				em := parts[0].Material.Emissive
				if em == (math3d.Vec3{}) {
					t.Fatalf("scifi blade expected non-zero emissive vector")
				}
			}

			// Verify grip submesh (part 2) straddles Y = 0.
			gripMinY, gripMaxY := math.Inf(1), math.Inf(-1)
			for _, p := range parts[2].Mesh.Positions {
				y := float64(p.Y)
				if y < gripMinY {
					gripMinY = y
				}
				if y > gripMaxY {
					gripMaxY = y
				}
			}
			if gripMinY >= 0 || gripMaxY <= 0 {
				t.Fatalf("%s grip submesh does not span Y=0: [%v, %v]", style, gripMinY, gripMaxY)
			}

			// Validate mesh integrity: unit normals, finite UVs, valid indices, positive outward signed volume.
			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", style, pi)
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d non-unit normal: %v (len=%v)", style, pi, vi, n, l)
					}
				}
				for vi, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d vert %d non-finite UV: %v", style, pi, vi, uv)
					}
				}
				vol6 := 0.0
				for ti := 0; ti < len(m.Indices); ti += 3 {
					ia, ib, ic := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					if int(ia) >= len(m.Positions) || int(ib) >= len(m.Positions) || int(ic) >= len(m.Positions) {
						t.Fatalf("%s part %d index out of range", style, pi)
					}
					a := m.Positions[ia]
					b := m.Positions[ib]
					c := m.Positions[ic]
					cx := float64(b.Y)*float64(c.Z) - float64(b.Z)*float64(c.Y)
					cy := float64(b.Z)*float64(c.X) - float64(b.X)*float64(c.Z)
					cz := float64(b.X)*float64(c.Y) - float64(b.Y)*float64(c.X)
					vol6 += float64(a.X)*cx + float64(a.Y)*cy + float64(a.Z)*cz
				}
				if vol6 <= 0 {
					t.Fatalf("%s part %d expected positive outward signed volume, got %v", style, pi, vol6/6.0)
				}
			}
		})
	}
}

func TestMeshSpearLengthScaling(t *testing.T) {
	shortOpts := DefaultMeshSpearOptions()
	shortOpts.Style = "lance"
	shortOpts.Length = 1.8

	longOpts := DefaultMeshSpearOptions()
	longOpts.Style = "lance"
	longOpts.Length = 3.6

	_, repShort, err := BuildMeshSpear(shortOpts)
	if err != nil {
		t.Fatalf("short BuildMeshSpear failed: %v", err)
	}
	_, repLong, err := BuildMeshSpear(longOpts)
	if err != nil {
		t.Fatalf("long BuildMeshSpear failed: %v", err)
	}

	shortSpan := repShort.BoundsMax[1] - repShort.BoundsMin[1]
	longSpan := repLong.BoundsMax[1] - repLong.BoundsMin[1]
	if math.Abs(longSpan-2*shortSpan) > 1e-4 {
		t.Fatalf("expected 2x length scaling: short=%v long=%v", shortSpan, longSpan)
	}
}

func TestMeshSpearDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "trident_a.glb")
	outB := filepath.Join(dir, "trident_b.glb")
	outC := filepath.Join(dir, "trident_c.glb")

	opts := DefaultMeshSpearOptions()
	opts.Style = "trident"
	opts.Length = 2.4
	opts.BladeColor = "#d4af37"
	opts.ShaftColor = "#7a5c32"
	opts.GripColor = "#2c1d12"
	opts.Seed = 42

	repA, err := WriteMeshSpearGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSpearGLB A failed: %v", err)
	}
	repB, err := WriteMeshSpearGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSpearGLB B failed: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("expected byte-identical GLB for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshSpearGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSpearGLB C failed: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB")
	}
}

func TestMeshSpearValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*MeshSpearOptions)
	}{
		{"bad style", func(o *MeshSpearOptions) { o.Style = "halberd" }},
		{"zero length", func(o *MeshSpearOptions) { o.Length = 0 }},
		{"negative length", func(o *MeshSpearOptions) { o.Length = -1.5 }},
		{"nan length", func(o *MeshSpearOptions) { o.Length = math.NaN() }},
		{"inf length", func(o *MeshSpearOptions) { o.Length = math.Inf(1) }},
		{"bad blade color", func(o *MeshSpearOptions) { o.BladeColor = "silver" }},
		{"bad shaft color", func(o *MeshSpearOptions) { o.ShaftColor = "#12345" }},
		{"bad grip color", func(o *MeshSpearOptions) { o.GripColor = "#zzzzzz" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSpearOptions()
			tc.mut(&opts)
			if _, _, err := BuildMeshSpear(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSpearGLB("   ", DefaultMeshSpearOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
