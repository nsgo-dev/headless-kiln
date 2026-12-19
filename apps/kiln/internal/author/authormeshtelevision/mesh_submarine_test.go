package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSubmarineAllStyles(t *testing.T) {
	expectedLen := map[string]float64{
		"research":    5.5,
		"naval":       18.0,
		"nautilus":    18.0,
		"bathyscaphe": 4.0,
		"scifi":       5.5,
	}
	styles := []string{"research", "naval", "nautilus", "bathyscaphe", "scifi"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshSubmarineOptions()
			opts.Style = style
			built, rep, err := BuildMeshSubmarine(opts)
			if err != nil {
				t.Fatalf("BuildMeshSubmarine(%s): %v", style, err)
			}
			if rep.Style != style || rep.Length != expectedLen[style] || !rep.Lit {
				t.Fatalf("unexpected report header for %s: %+v", style, rep)
			}
			if rep.Submeshes != 4 || len(rep.Materials) != 4 {
				t.Fatalf("%s expected 4 submeshes/materials, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", style, rep)
			}

			// Centered at origin (0, 0, 0) for underwater controllers.
			for axis, name := range []string{"X", "Y", "Z"} {
				mid := (rep.BoundsMin[axis] + rep.BoundsMax[axis]) * 0.5
				if math.Abs(mid) > 1e-3 {
					t.Fatalf("%s %s bounds not centered: [%g, %g] (mid=%g)", style, name, rep.BoundsMin[axis], rep.BoundsMax[axis], mid)
				}
			}

			// Overall Z length should closely track requested length.
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ < rep.Length*0.85 || spanZ > rep.Length*1.20 {
				t.Fatalf("%s Z span %g out of expected range for length %g", style, spanZ, rep.Length)
			}

			parts := built.Drawables[0].Parts
			if len(parts) != 4 {
				t.Fatalf("%s expected 4 parts, got %d", style, len(parts))
			}
			wantMats := []string{"sub_hull", "sub_trim", "sub_glass", "sub_light"}
			for i, want := range wantMats {
				if parts[i].Material.Name != want {
					t.Fatalf("%s part %d material: got %q, want %q", style, i, parts[i].Material.Name, want)
				}
			}

			for pi, part := range parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d attribute length mismatch", style, pi)
				}
				for ni, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("%s part %d normal %d not unit length: %g (%+v)", style, pi, ni, l, n)
					}
				}
				for ui, uv := range m.UVs {
					if !msubIsFinite(float64(uv.X)) || !msubIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv %d non-finite: %+v", style, pi, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index %d out of range %d", style, pi, idx, len(m.Positions))
					}
				}

				// Verify outward winding: non-degenerate triangle face normals align with average vertex normal.
				aligned := 0
				checked := 0
				for ti := 0; ti < len(m.Indices); ti += 3 {
					p0 := m.Positions[m.Indices[ti]]
					p1 := m.Positions[m.Indices[ti+1]]
					p2 := m.Positions[m.Indices[ti+2]]
					e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					fn := msubCross3(e1, e2)
					if msubLen3(fn) < 1e-9 {
						continue
					}
					n0 := m.Normals[m.Indices[ti]]
					n1 := m.Normals[m.Indices[ti+1]]
					n2 := m.Normals[m.Indices[ti+2]]
					avgN := [3]float64{
						float64(n0.X + n1.X + n2.X),
						float64(n0.Y + n1.Y + n2.Y),
						float64(n0.Z + n1.Z + n2.Z),
					}
					dot := fn[0]*avgN[0] + fn[1]*avgN[1] + fn[2]*avgN[2]
					checked++
					if dot > 0 {
						aligned++
					}
				}
				if checked == 0 || float64(aligned)/float64(checked) < 0.99 {
					t.Fatalf("%s part %d outward winding check failed: %d/%d aligned", style, pi, aligned, checked)
				}
			}
		})
	}
}

func TestMeshSubmarineLengthAndLit(t *testing.T) {
	optsSmall := DefaultMeshSubmarineOptions()
	optsSmall.Style = "naval"
	optsSmall.Length = 10.0
	optsSmall.Lit = true
	builtLit, repSmall, err := BuildMeshSubmarine(optsSmall)
	if err != nil {
		t.Fatalf("small naval: %v", err)
	}

	optsBig := optsSmall
	optsBig.Length = 25.0
	optsBig.Lit = false
	builtDark, repBig, err := BuildMeshSubmarine(optsBig)
	if err != nil {
		t.Fatalf("big naval: %v", err)
	}

	spanSmall := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	spanBig := repBig.BoundsMax[2] - repBig.BoundsMin[2]
	ratio := spanBig / spanSmall
	if math.Abs(ratio-2.5) > 0.02 {
		t.Fatalf("expected length ratio ~2.5, got %g (small=%g, big=%g)", ratio, spanSmall, spanBig)
	}

	// Verify -lit controls emissive glow on glass and light materials.
	litGlass := builtLit.Drawables[0].Parts[2].Material.Emissive
	litLight := builtLit.Drawables[0].Parts[3].Material.Emissive
	if litLight.X+litLight.Y+litLight.Z <= 0 || litGlass.X+litGlass.Y+litGlass.Z <= 0 {
		t.Fatalf("expected positive emissive when lit=true: glass=%+v light=%+v", litGlass, litLight)
	}

	darkGlass := builtDark.Drawables[0].Parts[2].Material.Emissive
	darkLight := builtDark.Drawables[0].Parts[3].Material.Emissive
	if darkLight.X != 0 || darkLight.Y != 0 || darkLight.Z != 0 ||
		darkGlass.X != 0 || darkGlass.Y != 0 || darkGlass.Z != 0 {
		t.Fatalf("expected zero emissive when lit=false: glass=%+v light=%+v", darkGlass, darkLight)
	}
}

func TestMeshSubmarineWriteGLBDeterministicAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "sub1.glb")
	out2 := filepath.Join(dir, "sub2.glb")

	opts := MeshSubmarineOptions{
		Style:      "nautilus",
		Length:     16.0,
		Lit:        true,
		HullColor:  "#342d26",
		TrimColor:  "#d4a43a",
		GlassColor: "#55e0c2",
	}

	rep1, err := WriteMeshSubmarineGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshSubmarineGLB 1: %v", err)
	}
	rep2, err := WriteMeshSubmarineGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshSubmarineGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	g, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected non-empty meshes in GLB")
	}
}

func TestMeshSubmarineValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshSubmarineOptions
	}{
		{"bad style", MeshSubmarineOptions{Style: "spaceship", Lit: true}},
		{"negative length", MeshSubmarineOptions{Style: "research", Length: -1}},
		{"nan length", MeshSubmarineOptions{Style: "research", Length: math.NaN()}},
		{"inf length", MeshSubmarineOptions{Style: "research", Length: math.Inf(1)}},
		{"bad hull color", MeshSubmarineOptions{Style: "research", HullColor: "yellow"}},
		{"bad trim color", MeshSubmarineOptions{Style: "research", TrimColor: "#12345"}},
		{"bad glass color", MeshSubmarineOptions{Style: "research", GlassColor: "#GGGGGG"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshSubmarine(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSubmarineGLB("   ", DefaultMeshSubmarineOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
