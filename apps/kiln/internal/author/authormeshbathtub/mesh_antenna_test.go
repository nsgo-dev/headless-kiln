package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAntennaAllStyles(t *testing.T) {
	cases := []struct {
		style         string
		defaultHeight float64
	}{
		{style: "yagi", defaultHeight: 3.5},
		{style: "cell", defaultHeight: 10.0},
		{style: "military", defaultHeight: 3.5},
		{style: "broadcast", defaultHeight: 10.0},
		{style: "scifi", defaultHeight: 6.0},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshAntennaOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshAntenna(opts)
			if err != nil {
				t.Fatalf("BuildMeshAntenna(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Height-tc.defaultHeight) > 1e-6 {
				t.Fatalf("default height = %g, want %g", rep.Height, tc.defaultHeight)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry: %+v", rep)
			}
			if len(rep.Materials) != 3 || rep.Submeshes != 3 {
				t.Fatalf("materials = %v (submeshes=%d), want 3", rep.Materials, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0, got BoundsMin[1]=%g", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-tc.defaultHeight) > 1e-3 {
				t.Fatalf("expected BoundsMax[1]=%g, got %g", tc.defaultHeight, rep.BoundsMax[1])
			}

			// Verify unit normals, finite UVs, and valid indices on every part.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid index count: %d", pi, len(m.Indices))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("part %d vert %d non-unit normal len=%g", pi, vi, l)
					}
				}
				for vi, uv := range m.UVs {
					if !mantIsFinite(float64(uv.X)) || !mantIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %+v", pi, vi, uv)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index %d out of range (%d >= %d)", pi, ii, idx, len(m.Positions))
					}
				}
			}

			// Round-trip GLB export + gltf.Load.
			outPath := filepath.Join(dir, "antenna_"+tc.style+".glb")
			wrep, err := WriteMeshAntennaGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshAntennaGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath || wrep.Bytes == 0 {
				t.Fatalf("unexpected write report: %+v", wrep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("gltf materials = %d, want 3", len(g.Materials))
			}
			if len(g.Meshes) == 0 || len(g.Meshes[0].Primitives) != 3 {
				t.Fatalf("unexpected gltf primitives: %+v", g.Meshes)
			}
		})
	}
}

func TestMeshAntennaElementsAndLitToggle(t *testing.T) {
	for _, style := range MeshAntennaStyles() {
		t.Run(style, func(t *testing.T) {
			lowOpts := DefaultMeshAntennaOptions()
			lowOpts.Style = style
			lowOpts.Elements = 3
			lowOpts.Lit = true

			highOpts := DefaultMeshAntennaOptions()
			highOpts.Style = style
			highOpts.Elements = 12
			highOpts.Lit = false

			lowBuilt, lowRep, err := BuildMeshAntenna(lowOpts)
			if err != nil {
				t.Fatalf("low build: %v", err)
			}
			highBuilt, highRep, err := BuildMeshAntenna(highOpts)
			if err != nil {
				t.Fatalf("high build: %v", err)
			}

			if highRep.Triangles <= lowRep.Triangles {
				t.Fatalf("style %s: expected more triangles with 12 elements (%d) than 3 elements (%d)",
					style, highRep.Triangles, lowRep.Triangles)
			}

			// Lit beacon has non-zero emissive; unlit beacon has zero emissive.
			litMat := lowBuilt.Drawables[0].Parts[2].Material
			if litMat.Emissive.X+litMat.Emissive.Y+litMat.Emissive.Z <= 0 {
				t.Fatalf("style %s: expected positive emissive when lit=true, got %+v", style, litMat.Emissive)
			}
			unlitMat := highBuilt.Drawables[0].Parts[2].Material
			if unlitMat.Emissive.X != 0 || unlitMat.Emissive.Y != 0 || unlitMat.Emissive.Z != 0 {
				t.Fatalf("style %s: expected zero emissive when lit=false, got %+v", style, unlitMat.Emissive)
			}
		})
	}
}

func TestMeshAntennaDeterminismAndCustomColors(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshAntennaOptions()
	opts.Style = "scifi"
	opts.Height = 7.5
	opts.Elements = 8
	opts.Lit = true
	opts.MastColor = "#1f252e"
	opts.PanelColor = "#d0dae5"
	opts.GlowColor = "#ffaa22"

	p1 := filepath.Join(dir, "a1.glb")
	p2 := filepath.Join(dir, "a2.glb")

	r1, err := WriteMeshAntennaGLB(p1, opts)
	if err != nil {
		t.Fatalf("first write: %v", err)
	}
	r2, err := WriteMeshAntennaGLB(p2, opts)
	if err != nil {
		t.Fatalf("second write: %v", err)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles ||
		r1.MastColor != "#1f252e" || r1.PanelColor != "#d0dae5" || r1.GlowColor != "#ffaa22" {
		t.Fatalf("unexpected reports: r1=%+v r2=%+v", r1, r2)
	}

	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read a2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB bytes")
	}
}

func TestMeshAntennaValidationErrors(t *testing.T) {
	bad := []MeshAntennaOptions{
		{Style: "dish", Elements: 6},
		{Style: "yagi", Height: 0.2, Elements: 6},
		{Style: "yagi", Height: 99.0, Elements: 6},
		{Style: "yagi", Height: math.NaN(), Elements: 6},
		{Style: "yagi", Elements: 2},
		{Style: "yagi", Elements: 13},
		{Style: "yagi", Elements: 6, MastColor: "red"},
		{Style: "yagi", Elements: 6, PanelColor: "#12345"},
		{Style: "yagi", Elements: 6, GlowColor: "#zzzzzz"},
	}
	for i, opts := range bad {
		if _, _, err := BuildMeshAntenna(opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
	if _, err := WriteMeshAntennaGLB("", DefaultMeshAntennaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
