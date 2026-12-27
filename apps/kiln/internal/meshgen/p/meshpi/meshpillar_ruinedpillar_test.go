package meshpi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshRuinedPillarAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name      string
		wantSlots int
		wantMats  []string
	}{
		{
			name:      "classical",
			wantSlots: 5,
			wantMats:  []string{"weathered_marble", "marble_fracture", "rubble_stone", "mossy_ivy", "rusted_iron"},
		},
		{
			name:      "dungeon",
			wantSlots: 4,
			wantMats:  []string{"dark_dungeon_ashlar", "rubble_stone", "mossy_ivy", "rusted_iron"},
		},
		{
			name:      "egyptian",
			wantSlots: 4,
			wantMats:  []string{"carved_sandstone", "sandstone_relief", "rubble_stone", "desert_sand"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := mrplOptions{
				Style:  tc.name,
				Width:  1.2,
				Depth:  1.2,
				Height: 3.8,
				Break:  0.58,
				Flutes: 16,
				Seed:   42,
			}
			built, rep, err := mrplBuildScene(opts)
			if err != nil {
				t.Fatalf("mrplBuildScene(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected positive geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != tc.wantSlots {
				t.Fatalf("submeshes: got %d, want %d (materials=%v)", rep.Submeshes, tc.wantSlots, rep.Materials)
			}
			for _, wantMat := range tc.wantMats {
				found := false
				for _, gotMat := range rep.Materials {
					if gotMat == wantMat {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("style %s missing expected material %q (got %v)", tc.name, wantMat, rep.Materials)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 {
				t.Fatalf("expected grounded on y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin[1], rep.BoundsMax[1])
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh buffers for material %s", part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute count mismatch for material %s", part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %+v", i, part.Material.Name, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, part.Material.Name, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s: %+v", i, part.Material.Name, uv)
						}
					}
					vCount := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= vCount {
							t.Fatalf("out-of-range index %d at %d (verts=%d) in %s", idx, i, vCount, part.Material.Name)
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			if _, err := mrplWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mrplWriteGLB(%s): %v", tc.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != tc.wantSlots {
				t.Fatalf("loaded glb materials: got %d, want %d", len(g.Materials), tc.wantSlots)
			}
		})
	}
}

func TestMeshRuinedPillarBreakHeightAndFlutes(t *testing.T) {
	for _, style := range []string{"classical", "dungeon", "egyptian"} {
		t.Run(style, func(t *testing.T) {
			_, lowRep, err := mrplBuildScene(mrplOptions{
				Style:  style,
				Width:  1.2,
				Depth:  1.2,
				Height: 4.0,
				Break:  0.25,
				Flutes: 16,
				Seed:   9,
			})
			if err != nil {
				t.Fatalf("low break: %v", err)
			}
			_, highRep, err := mrplBuildScene(mrplOptions{
				Style:  style,
				Width:  1.2,
				Depth:  1.2,
				Height: 4.0,
				Break:  0.85,
				Flutes: 16,
				Seed:   9,
			})
			if err != nil {
				t.Fatalf("high break: %v", err)
			}
			if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+0.5 {
				t.Fatalf("style %s: expected higher -break to produce taller pillar: low=%.3f high=%.3f",
					style, lowRep.BoundsMax[1], highRep.BoundsMax[1])
			}
		})
	}

	// Flutes scaling on classical style
	_, rep12, err := mrplBuildScene(mrplOptions{
		Style: "classical", Width: 1.2, Depth: 1.2, Height: 3.8, Break: 0.58, Flutes: 12, Seed: 5,
	})
	if err != nil {
		t.Fatalf("flutes=12: %v", err)
	}
	_, rep24, err := mrplBuildScene(mrplOptions{
		Style: "classical", Width: 1.2, Depth: 1.2, Height: 3.8, Break: 0.58, Flutes: 24, Seed: 5,
	})
	if err != nil {
		t.Fatalf("flutes=24: %v", err)
	}
	if rep24.Vertices <= rep12.Vertices {
		t.Fatalf("expected more vertices for 24 flutes than 12: got %d <= %d", rep24.Vertices, rep12.Vertices)
	}
}

func TestMeshRuinedPillarDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := mrplOptions{
		Style:  "classical",
		Width:  1.3,
		Depth:  1.3,
		Height: 4.2,
		Break:  0.52,
		Flutes: 16,
		Seed:   77,
	}
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := mrplWriteGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := mrplWriteGLB(p2, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}

	opts.Seed = 78
	p3 := filepath.Join(dir, "c.glb")
	if _, err := mrplWriteGLB(p3, opts); err != nil {
		t.Fatalf("third write: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read third: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB output for different seed")
	}
}

func TestMeshRuinedPillarCLIAndValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pillar.glb")

	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mrplCommand}, []string{
		"gen", "mesh", "pillar",
		"-o", out,
		"-style", "dungeon",
		"-width", "1.4",
		"-depth", "1.4",
		"-height", "4.0",
		"-break", "0.62",
		"-seed", "11",
		"-json",
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrplResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json output: %v (raw=%s)", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "dungeon" {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("expected non-empty mesh in report: %+v", doc)
	}

	// Validation error cases
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing out", []string{"gen", "mesh", "pillar"}, "needs -o"},
		{"bad style", []string{"gen", "mesh", "pillar", "-o", out, "-style", "baroque"}, "-style must be"},
		{"bad break high", []string{"gen", "mesh", "pillar", "-o", out, "-break", "1.5"}, "-break must be"},
		{"bad break low", []string{"gen", "mesh", "pillar", "-o", out, "-break", "-0.1"}, "-break must be"},
		{"bad width", []string{"gen", "mesh", "pillar", "-o", out, "-width", "0"}, "-width must be"},
		{"bad depth", []string{"gen", "mesh", "pillar", "-o", out, "-depth", "-1"}, "-depth must be"},
		{"bad height", []string{"gen", "mesh", "pillar", "-o", out, "-height", "0"}, "-height must be"},
		{"bad flutes", []string{"gen", "mesh", "pillar", "-o", out, "-flutes", "4"}, "-flutes must be"},
		{"extra arg", []string{"gen", "mesh", "pillar", "-o", out, "extra"}, "no positional arguments"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var oBuf, eBuf bytes.Buffer
			if c := clikit.Run([]*clikit.Command{mrplCommand}, tc.args, nil, &oBuf, &eBuf); c == 0 {
				t.Fatalf("expected non-zero exit for %v", tc.args)
			}
			if !strings.Contains(eBuf.String(), tc.want) {
				t.Fatalf("stderr %q does not contain %q", eBuf.String(), tc.want)
			}
		})
	}
}
