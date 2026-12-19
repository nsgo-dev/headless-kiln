package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshHourglassAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		defaultHeight float64
		defaultGlow   bool
		submeshes     int
		pillars       int
	}{
		{"brass", 0.28, false, 3, 4},
		{"wood", 0.28, false, 3, 4},
		{"gothic", 0.28, true, 3, 4},
		{"giant", 2.2, false, 4, 4},
		{"modern", 0.28, false, 3, 0},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshHourglassOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshHourglass(opts)
			if err != nil {
				t.Fatalf("BuildMeshHourglass(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Height-tc.defaultHeight) > 1e-6 {
				t.Fatalf("height = %v, want %v", rep.Height, tc.defaultHeight)
			}
			if rep.Glow != tc.defaultGlow {
				t.Fatalf("glow = %v, want %v", rep.Glow, tc.defaultGlow)
			}
			if rep.Pillars != tc.pillars {
				t.Fatalf("pillars = %d, want %d", rep.Pillars, tc.pillars)
			}
			if rep.Submeshes != tc.submeshes {
				t.Fatalf("submeshes = %d, want %d", rep.Submeshes, tc.submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-tc.defaultHeight) > 1e-3 {
				t.Fatalf("BoundsMax[1] = %v, want ~%v", rep.BoundsMax[1], tc.defaultHeight)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.submeshes {
				t.Fatalf("expected 1 drawable with %d parts, got %d drawables", tc.submeshes, len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			glassPart := parts[len(parts)-2]
			sandPart := parts[len(parts)-1]
			if glassPart.Material.Name != "hourglass_glass" || glassPart.Material.AlphaMode != render3d.AlphaBlend || !glassPart.Material.DoubleSided {
				t.Fatalf("unexpected glass material: %+v", glassPart.Material)
			}
			if sandPart.Material.Name != "hourglass_sand" {
				t.Fatalf("unexpected sand material name: %q", sandPart.Material.Name)
			}
			em := sandPart.Material.Emissive
			hasEmissive := em.X > 0 || em.Y > 0 || em.Z > 0
			if hasEmissive != tc.defaultGlow {
				t.Fatalf("sand emissive present=%v, want %v (em=%+v)", hasEmissive, tc.defaultGlow, em)
			}

			// Verify unit normals, finite UVs, and valid indices on every submesh.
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
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("part %d uv %d not finite: %+v", pi, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through WriteMeshHourglassGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshHourglassGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshHourglassGLB(%s): %v", tc.style, err)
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
			if len(doc.Materials) != tc.submeshes {
				t.Fatalf("gltf materials = %d, want %d", len(doc.Materials), tc.submeshes)
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshHourglassProgressStates(t *testing.T) {
	sandYRange := func(progress float64) (minY, maxY float64, verts int) {
		opts := DefaultMeshHourglassOptions()
		opts.Style = "brass"
		opts.Height = 1.0
		opts.Progress = progress
		built, _, err := BuildMeshHourglass(opts)
		if err != nil {
			t.Fatalf("BuildMeshHourglass(progress=%v): %v", progress, err)
		}
		parts := built.Drawables[0].Parts
		sandMesh := parts[len(parts)-1].Mesh
		minY, maxY = math.Inf(1), math.Inf(-1)
		for _, p := range sandMesh.Positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
		return minY, maxY, len(sandMesh.Positions)
	}

	min0, max0, verts0 := sandYRange(0.0)
	minMid, maxMid, vertsMid := sandYRange(0.5)
	min1, max1, verts1 := sandYRange(1.0)

	// At progress=0, all sand is in the upper half (minY > 0.5).
	if min0 <= 0.49 || max0 <= 0.7 {
		t.Fatalf("progress=0 sand should sit in upper bulb, got y=[%v, %v]", min0, max0)
	}
	// At progress=1, all sand is in the lower half (maxY < 0.5).
	if max1 >= 0.51 || min1 >= 0.2 {
		t.Fatalf("progress=1 sand should sit in lower bulb, got y=[%v, %v]", min1, max1)
	}
	// At progress=0.5, sand spans both bulbs plus falling stream, so it has more vertices than either extreme.
	if minMid >= 0.2 || maxMid <= 0.65 {
		t.Fatalf("progress=0.5 sand should span both bulbs, got y=[%v, %v]", minMid, maxMid)
	}
	if vertsMid <= verts0 || vertsMid <= verts1 {
		t.Fatalf("expected progress=0.5 sand verts (%d) > progress=0 (%d) and progress=1 (%d)", vertsMid, verts0, verts1)
	}
}

func TestMeshHourglassGlowAndPillars(t *testing.T) {
	// Enabling glow on brass adds emissive to sand.
	opts := DefaultMeshHourglassOptions()
	opts.Style = "brass"
	opts.Glow = true
	opts.GlowSet = true
	opts.SandColor = "#ffaa33"
	built, rep, err := BuildMeshHourglass(opts)
	if err != nil {
		t.Fatalf("BuildMeshHourglass(brass glow): %v", err)
	}
	if !rep.Glow || rep.SandColor != "#ffaa33" {
		t.Fatalf("unexpected glow report: %+v", rep)
	}
	sandEm := built.Drawables[0].Parts[2].Material.Emissive
	if sandEm.X <= 0 {
		t.Fatalf("expected positive emissive on glowing brass sand, got %+v", sandEm)
	}

	// Explicitly disabling glow on gothic turns off emissive.
	gOpts := DefaultMeshHourglassOptions()
	gOpts.Style = "gothic"
	gOpts.Glow = false
	gOpts.GlowSet = true
	gBuilt, gRep, err := BuildMeshHourglass(gOpts)
	if err != nil {
		t.Fatalf("BuildMeshHourglass(gothic no-glow): %v", err)
	}
	if gRep.Glow {
		t.Fatalf("expected glow=false when explicitly disabled on gothic")
	}
	gEm := gBuilt.Drawables[0].Parts[2].Material.Emissive
	if gEm.X != 0 || gEm.Y != 0 || gEm.Z != 0 {
		t.Fatalf("expected zero emissive when glow disabled on gothic, got %+v", gEm)
	}

	// Varying pillars from 3 to 6 strictly increases vertex count.
	prevVerts := 0
	for p := 3; p <= 6; p++ {
		pOpts := DefaultMeshHourglassOptions()
		pOpts.Style = "wood"
		pOpts.Pillars = p
		_, pRep, err := BuildMeshHourglass(pOpts)
		if err != nil {
			t.Fatalf("BuildMeshHourglass(pillars=%d): %v", p, err)
		}
		if pRep.Pillars != p {
			t.Fatalf("pillars = %d, want %d", pRep.Pillars, p)
		}
		if pRep.Vertices <= prevVerts {
			t.Fatalf("expected vertices to grow with pillars=%d (%d <= %d)", p, pRep.Vertices, prevVerts)
		}
		prevVerts = pRep.Vertices
	}
}

func TestMeshHourglassDeterministic(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshHourglassOptions()
	opts.Style = "gothic"
	opts.Height = 0.35
	opts.Progress = 0.42
	opts.Pillars = 5

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshHourglassGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshHourglassGLB(p2, opts); err != nil {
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
}

func TestMeshHourglassInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts MeshHourglassOptions
	}{
		{"bad style", MeshHourglassOptions{Style: "crystal", Pillars: 4}},
		{"negative height", MeshHourglassOptions{Style: "brass", Height: -0.5, Pillars: 4}},
		{"nan height", MeshHourglassOptions{Style: "brass", Height: math.NaN(), Pillars: 4}},
		{"inf height", MeshHourglassOptions{Style: "brass", Height: math.Inf(1), Pillars: 4}},
		{"negative progress", MeshHourglassOptions{Style: "brass", Progress: -0.1, Pillars: 4}},
		{"progress > 1", MeshHourglassOptions{Style: "brass", Progress: 1.2, Pillars: 4}},
		{"nan progress", MeshHourglassOptions{Style: "brass", Progress: math.NaN(), Pillars: 4}},
		{"too few pillars", MeshHourglassOptions{Style: "brass", Pillars: 2}},
		{"too many pillars", MeshHourglassOptions{Style: "brass", Pillars: 7}},
		{"bad frame color", MeshHourglassOptions{Style: "brass", Pillars: 4, FrameColor: "gold"}},
		{"bad sand color", MeshHourglassOptions{Style: "brass", Pillars: 4, SandColor: "#12345"}},
		{"bad glass color", MeshHourglassOptions{Style: "brass", Pillars: 4, GlassColor: "clear"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshHourglass(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshHourglassGLB("", DefaultMeshHourglassOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
