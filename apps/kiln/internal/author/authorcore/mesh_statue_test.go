package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshStatueAllStyles(t *testing.T) {
	for _, style := range StatueStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := DefaultMeshStatueOptions()
			opts.Style = style
			opts.Height = 2.8

			built, rep, err := BuildMeshStatue(opts)
			if err != nil {
				t.Fatalf("BuildMeshStatue(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("expected non-empty built scene for %s", style)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got %d verts / %d tris", rep.Vertices, rep.Triangles)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected HasUVs and HasTangents true, got UVs=%v Tangents=%v", rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got minY=%.6f", rep.Bounds.Min[1])
			}
			if math.Abs(rep.Height-opts.Height) > 1e-3 {
				t.Fatalf("height = %.6f, want %.6f", rep.Height, opts.Height)
			}
			if len(rep.Materials) < 3 {
				t.Fatalf("expected multi-material assignment (>=3), got %v", rep.Materials)
			}

			// Verify every vertex has finite position, unit normal, and valid UV.
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("attribute length mismatch on %s: pos=%d nrm=%d uv=%d",
							part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal on %s[%d]: len=%v (%v)", part.Material.Name, i, nl, n)
						}
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
							t.Fatalf("NaN position on %s[%d]", part.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshStatuePlinthToggle(t *testing.T) {
	for _, style := range StatueStyles() {
		t.Run(string(style), func(t *testing.T) {
			withPlinth := DefaultMeshStatueOptions()
			withPlinth.Style = style
			withPlinth.Plinth = true

			noPlinth := withPlinth
			noPlinth.Plinth = false

			_, repWith, err := BuildMeshStatue(withPlinth)
			if err != nil {
				t.Fatalf("with plinth: %v", err)
			}
			_, repWithout, err := BuildMeshStatue(noPlinth)
			if err != nil {
				t.Fatalf("without plinth: %v", err)
			}
			if repWith.Triangles <= repWithout.Triangles {
				t.Fatalf("expected more triangles with plinth (%d) than without (%d)", repWith.Triangles, repWithout.Triangles)
			}
			if math.Abs(repWithout.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("without plinth not grounded at Y=0: minY=%.6f", repWithout.Bounds.Min[1])
			}
			if math.Abs(repWithout.Height-noPlinth.Height) > 1e-3 {
				t.Fatalf("without plinth height = %.6f, want %.6f", repWithout.Height, noPlinth.Height)
			}
		})
	}
}

func TestMeshStatueGlowToggle(t *testing.T) {
	for _, style := range StatueStyles() {
		t.Run(string(style), func(t *testing.T) {
			offOpts := DefaultMeshStatueOptions()
			offOpts.Style = style
			offOpts.Glow = false

			onOpts := offOpts
			onOpts.Glow = true

			builtOff, _, err := BuildMeshStatue(offOpts)
			if err != nil {
				t.Fatalf("glow off: %v", err)
			}
			builtOn, _, err := BuildMeshStatue(onOpts)
			if err != nil {
				t.Fatalf("glow on: %v", err)
			}

			findEmissive := func(partsCount int, parts []struct {
				name string
				e    [3]float32
			}) ([3]float32, bool) {
				for _, p := range parts {
					if p.name == "statue_glow" {
						return p.e, true
					}
				}
				return [3]float32{}, false
			}

			var offParts, onParts []struct {
				name string
				e    [3]float32
			}
			for _, p := range builtOff.Drawables[0].Parts {
				offParts = append(offParts, struct {
					name string
					e    [3]float32
				}{p.Material.Name, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}})
			}
			for _, p := range builtOn.Drawables[0].Parts {
				onParts = append(onParts, struct {
					name string
					e    [3]float32
				}{p.Material.Name, [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}})
			}

			eOff, okOff := findEmissive(len(offParts), offParts)
			eOn, okOn := findEmissive(len(onParts), onParts)
			if !okOff || !okOn {
				t.Fatalf("expected statue_glow material part on %s", style)
			}
			if eOff != [3]float32{0, 0, 0} {
				t.Fatalf("expected zero emissive when glow=false, got %v", eOff)
			}
			if eOn[0] <= 0 && eOn[1] <= 0 && eOn[2] <= 0 {
				t.Fatalf("expected positive emissive when glow=true, got %v", eOn)
			}
		})
	}
}

func TestMeshStatueDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "monolith_a.glb")
	outB := filepath.Join(dir, "monolith_b.glb")
	outC := filepath.Join(dir, "monolith_c.glb")

	opts := DefaultMeshStatueOptions()
	opts.Style = StatueStyleMonolith
	opts.Glow = true
	opts.Wear = 0.4
	opts.Seed = 42
	opts.StatueColor = "#7a8288"
	opts.PlinthColor = "#44484c"
	opts.AccentColor = "#38d4ff"

	repA, err := WriteMeshStatueGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshStatueGLB A: %v", err)
	}
	repB, err := WriteMeshStatueGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshStatueGLB B: %v", err)
	}
	if repA.Bytes <= 0 || repA.Bytes != repB.Bytes {
		t.Fatalf("unexpected byte counts: A=%d B=%d", repA.Bytes, repB.Bytes)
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
		t.Fatalf("expected identical deterministic GLB bytes for identical options")
	}

	// Verify gltf.Load round-trip.
	doc, err := gltf.Load(rawA, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected loaded GLB to contain meshes")
	}

	// Different seed with wear > 0 should produce distinct GLB bytes.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshStatueGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshStatueGLB C: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different GLB bytes when seed changes with wear > 0")
	}
}

func TestMeshStatueValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshStatueOptions)
	}{
		{"bad style", func(o *MeshStatueOptions) { o.Style = "dragon" }},
		{"negative height", func(o *MeshStatueOptions) { o.Height = -1 }},
		{"too small height", func(o *MeshStatueOptions) { o.Height = 0.05 }},
		{"too large height", func(o *MeshStatueOptions) { o.Height = 100 }},
		{"NaN height", func(o *MeshStatueOptions) { o.Height = math.NaN() }},
		{"negative wear", func(o *MeshStatueOptions) { o.Wear = -0.1 }},
		{"wear > 1", func(o *MeshStatueOptions) { o.Wear = 1.5 }},
		{"bad statue color", func(o *MeshStatueOptions) { o.StatueColor = "not-a-color" }},
		{"bad plinth color", func(o *MeshStatueOptions) { o.PlinthColor = "#12345" }},
		{"bad accent color", func(o *MeshStatueOptions) { o.AccentColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshStatueOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshStatue(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshStatueGLB("", DefaultMeshStatueOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
