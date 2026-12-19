package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBellAllStyles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		style         string
		defaultRadius float64
		defaultFrame  bool
		defaultBell   string
		wantSubmeshes int
	}{
		{"church", 0.45, true, "#9e7b47", 3},
		{"temple", 0.45, true, "#4f5d4e", 3},
		{"ship", 0.16, false, "#d4af37", 3},
		{"handbell", 0.06, false, "#cfa33a", 3},
		{"desk", 0.06, false, "#d6b244", 2},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshBellOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshBell(opts)
			if err != nil {
				t.Fatalf("BuildMeshBell(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if math.Abs(rep.Radius-tc.defaultRadius) > 1e-6 {
				t.Fatalf("radius = %v, want %v", rep.Radius, tc.defaultRadius)
			}
			if rep.Frame != tc.defaultFrame {
				t.Fatalf("frame = %v, want %v", rep.Frame, tc.defaultFrame)
			}
			if rep.BellColor != tc.defaultBell {
				t.Fatalf("bellColor = %q, want %q", rep.BellColor, tc.defaultBell)
			}
			if rep.Submeshes != tc.wantSubmeshes {
				t.Fatalf("submeshes = %d, want %d", rep.Submeshes, tc.wantSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded)", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmeshes {
				t.Fatalf("expected 1 drawable with %d parts, got %d drawables", tc.wantSubmeshes, len(built.Drawables))
			}

			parts := built.Drawables[0].Parts
			if parts[0].Material.Name != "bell_metal" {
				t.Fatalf("first material = %q, want bell_metal", parts[0].Material.Name)
			}
			if parts[0].Material.Metallic < 0.7 {
				t.Fatalf("expected metallic bell material, got %v", parts[0].Material.Metallic)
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
						t.Fatalf("part %d uv %d not finite: %+v", pi, ui, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index out of range: %d >= %d", pi, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through WriteMeshBellGLB and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshBellGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBellGLB(%s): %v", tc.style, err)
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
			if len(doc.Materials) != tc.wantSubmeshes {
				t.Fatalf("gltf materials = %d, want %d", len(doc.Materials), tc.wantSubmeshes)
			}
			if len(doc.Meshes) == 0 {
				t.Fatalf("gltf has no meshes")
			}
		})
	}
}

func TestMeshBellFrameToggle(t *testing.T) {
	for _, style := range []string{"church", "temple"} {
		t.Run(style, func(t *testing.T) {
			withOpts := DefaultMeshBellOptions()
			withOpts.Style = style
			withOpts.Frame = true
			_, withRep, err := BuildMeshBell(withOpts)
			if err != nil {
				t.Fatalf("with frame: %v", err)
			}

			noOpts := DefaultMeshBellOptions()
			noOpts.Style = style
			noOpts.Frame = false
			_, noRep, err := BuildMeshBell(noOpts)
			if err != nil {
				t.Fatalf("without frame: %v", err)
			}

			if !withRep.Frame || noRep.Frame {
				t.Fatalf("unexpected frame flags: with=%v without=%v", withRep.Frame, noRep.Frame)
			}
			if noRep.BoundsMin[1] != 0 {
				t.Fatalf("unframed %s not grounded: BoundsMin[1]=%v", style, noRep.BoundsMin[1])
			}
			if withRep.Triangles <= noRep.Triangles {
				t.Fatalf("expected framed %s to have more triangles (%d <= %d)", style, withRep.Triangles, noRep.Triangles)
			}
		})
	}
}

func TestMeshBellSwingAndScaling(t *testing.T) {
	for _, style := range []string{"church", "temple", "ship", "handbell", "desk"} {
		t.Run(style, func(t *testing.T) {
			baseOpts := DefaultMeshBellOptions()
			baseOpts.Style = style
			baseBuilt, baseRep, err := BuildMeshBell(baseOpts)
			if err != nil {
				t.Fatalf("base build: %v", err)
			}

			for _, angle := range []float64{-35, 45} {
				swingOpts := baseOpts
				swingOpts.Swing = angle
				swingBuilt, swingRep, err := BuildMeshBell(swingOpts)
				if err != nil {
					t.Fatalf("swing %.0f build: %v", angle, err)
				}
				if swingRep.BoundsMin[1] != 0 {
					t.Fatalf("swing %.0f not grounded: BoundsMin[1]=%v", angle, swingRep.BoundsMin[1])
				}
				if swingRep.Swing != angle {
					t.Fatalf("report swing = %v, want %v", swingRep.Swing, angle)
				}

				// Confirm vertex positions changed when swung.
				pBase := baseBuilt.Drawables[0].Parts[0].Mesh.Positions
				pSwing := swingBuilt.Drawables[0].Parts[0].Mesh.Positions
				if len(pBase) != len(pSwing) {
					t.Fatalf("vertex count mismatch on swing: %d vs %d", len(pBase), len(pSwing))
				}
				maxDelta := 0.0
				for i := range pBase {
					dx := float64(pSwing[i].X - pBase[i].X)
					dy := float64(pSwing[i].Y - pBase[i].Y)
					dz := float64(pSwing[i].Z - pBase[i].Z)
					d := math.Sqrt(dx*dx + dy*dy + dz*dz)
					if d > maxDelta {
						maxDelta = d
					}
				}
				if maxDelta < 1e-4 {
					t.Fatalf("style %s swing %.0f produced no noticeable pose change (maxDelta=%v)", style, angle, maxDelta)
				}
			}

			// Verify radius scaling doubles overall height.
			bigOpts := baseOpts
			bigOpts.Radius = baseRep.Radius * 2.0
			_, bigRep, err := BuildMeshBell(bigOpts)
			if err != nil {
				t.Fatalf("double radius build: %v", err)
			}
			ratio := bigRep.BoundsMax[1] / baseRep.BoundsMax[1]
			if math.Abs(ratio-2.0) > 1e-2 {
				t.Fatalf("expected height ratio ~2.0, got %v", ratio)
			}
		})
	}
}

func TestMeshBellDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshBellOptions{
		Style:     "church",
		Radius:    0.52,
		Swing:     22.5,
		Frame:     true,
		BellColor: "#B08D57",
		WoodColor: "#4A2E1B",
	}
	p1 := filepath.Join(dir, "bell1.glb")
	p2 := filepath.Join(dir, "bell2.glb")

	r1, err := WriteMeshBellGLB(p1, opts)
	if err != nil {
		t.Fatalf("write 1: %v", err)
	}
	r2, err := WriteMeshBellGLB(p2, opts)
	if err != nil {
		t.Fatalf("write 2: %v", err)
	}
	if r1.BellColor != "#b08d57" || r1.WoodColor != "#4a2e1b" {
		t.Fatalf("expected normalized lowercase hex colors, got bell=%q wood=%q", r1.BellColor, r1.WoodColor)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("determinism mismatch in counts: %+v vs %+v", r1, r2)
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
		t.Fatalf("expected byte-identical GLB outputs")
	}
}

func TestMeshBellValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		opts MeshBellOptions
	}{
		{"bad style", MeshBellOptions{Style: "cowbell"}},
		{"negative radius", MeshBellOptions{Style: "church", Radius: -0.2}},
		{"nan radius", MeshBellOptions{Style: "church", Radius: math.NaN()}},
		{"inf radius", MeshBellOptions{Style: "church", Radius: math.Inf(1)}},
		{"swing too low", MeshBellOptions{Style: "church", Swing: -46}},
		{"swing too high", MeshBellOptions{Style: "church", Swing: 50}},
		{"nan swing", MeshBellOptions{Style: "church", Swing: math.NaN()}},
		{"bad bell color", MeshBellOptions{Style: "church", BellColor: "bronze"}},
		{"short bell color", MeshBellOptions{Style: "church", BellColor: "#abc"}},
		{"bad wood color", MeshBellOptions{Style: "church", WoodColor: "#zzzzzz"}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshBell(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBellGLB("   ", DefaultMeshBellOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
