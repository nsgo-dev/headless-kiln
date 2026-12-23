package meshho

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshHologramAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"pedestal", 7},
		{"kiosk", 7},
		{"starmap", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "hologram",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh hologram %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhlmHoloResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Active || !doc.HasEmissive {
				t.Fatalf("style %s: expected active=true and hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s: got %d submeshes, want >= %d", tc.name, doc.Submeshes, tc.minSubmeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty mesh verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 {
				t.Fatalf("style %s: expected maxY > 0, got %v", tc.name, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshHologramMeshValidity(t *testing.T) {
	styles := []string{"pedestal", "kiosk", "starmap"}
	for _, style := range styles {
		for _, active := range []bool{true, false} {
			built, rep, err := mhlmHoloBuild(mhlmHoloOptions{
				Style:    style,
				Width:    2.0,
				Depth:    1.9,
				Height:   2.8,
				Color:    "magenta",
				Rings:    4,
				Segments: 24,
				Active:   active,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mhlmHoloBuild(%s, active=%t): %v", style, active, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s active=%t: minY=%v, want 0", style, active, rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", style, p.Material.Name, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s: mismatched attribute lengths", style, p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", style, p.Material.Name, i)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nPos || int(b) >= nPos || int(c) >= nPos {
							t.Fatalf("style %s part %s: index out of bounds", style, p.Material.Name)
						}
						if a == b || b == c || c == a {
							t.Fatalf("style %s part %s: degenerate index triple (%d,%d,%d)", style, p.Material.Name, a, b, c)
						}
					}
				}
			}
		}
	}
}

func TestMeshHologramFlagsAndDeterminism(t *testing.T) {
	// Increasing -rings should increase triangle count monotonically on starmap.
	prevTris := 0
	for rings := 1; rings <= 6; rings++ {
		_, rep, err := mhlmHoloBuild(mhlmHoloOptions{
			Style:    "starmap",
			Width:    1.8,
			Depth:    1.8,
			Height:   2.6,
			Color:    "cyan",
			Rings:    rings,
			Segments: 20,
			Active:   true,
			Seed:     3,
		})
		if err != nil {
			t.Fatalf("rings=%d: %v", rings, err)
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("rings=%d: expected triangles > %d, got %d", rings, prevTris, rep.Triangles)
		}
		prevTris = rep.Triangles
	}

	// All color themes should build cleanly.
	for _, color := range []string{"cyan", "magenta", "amber", "emerald", "crimson"} {
		_, rep, err := mhlmHoloBuild(mhlmHoloOptions{
			Style:    "kiosk",
			Width:    1.8,
			Depth:    1.6,
			Height:   2.8,
			Color:    color,
			Rings:    3,
			Segments: 20,
			Active:   true,
			Seed:     5,
		})
		if err != nil {
			t.Fatalf("color=%s: %v", color, err)
		}
		if rep.Color != color || rep.Triangles <= 0 {
			t.Fatalf("color=%s: unexpected report %+v", color, rep)
		}
	}

	// Active vs standby (-active=false) should reduce submeshes and height.
	_, activeRep, err := mhlmHoloBuild(mhlmHoloOptions{
		Style: "pedestal", Width: 1.8, Depth: 1.8, Height: 2.6, Color: "cyan", Rings: 3, Segments: 24, Active: true, Seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, standbyRep, err := mhlmHoloBuild(mhlmHoloOptions{
		Style: "pedestal", Width: 1.8, Depth: 1.8, Height: 2.6, Color: "cyan", Rings: 3, Segments: 24, Active: false, Seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if standbyRep.Submeshes >= activeRep.Submeshes {
		t.Fatalf("standby should have fewer submeshes than active: standby=%d active=%d", standbyRep.Submeshes, activeRep.Submeshes)
	}
	if standbyRep.BoundsMax[1] >= activeRep.BoundsMax[1]*0.5 {
		t.Fatalf("standby pedestal should be much shorter than active: standby=%v active=%v", standbyRep.BoundsMax[1], activeRep.BoundsMax[1])
	}

	// Determinism: identical CLI runs produce byte-identical GLB files.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	argsBase := []string{"gen", "mesh", "hologram", "-style", "starmap", "-color", "amber", "-rings", "4", "-segments", "24", "-seed", "42"}
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		args := append(append([]string{}, argsBase...), "-o", out)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %s", stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshHologramCLIPlainAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "kiosk.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hologram",
		"-style", "kiosk",
		"-color", "magenta",
		"-width", "2.0",
		"-depth", "1.6",
		"-height", "3.0",
		"-rings", "2",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style=kiosk") || !strings.Contains(stdout.String(), "color=magenta") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"gen", "mesh", "hologram"},
		{"gen", "mesh", "hologram", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hologram", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hologram", "-width", "0", "-o", outPath},
		{"gen", "mesh", "hologram", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "hologram", "-height", "0", "-o", outPath},
		{"gen", "mesh", "hologram", "-color", "ultraviolet", "-o", outPath},
		{"gen", "mesh", "hologram", "-rings", "0", "-o", outPath},
		{"gen", "mesh", "hologram", "-rings", "7", "-o", outPath},
		{"gen", "mesh", "hologram", "-segments", "11", "-o", outPath},
		{"gen", "mesh", "hologram", "-segments", "65", "-o", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
