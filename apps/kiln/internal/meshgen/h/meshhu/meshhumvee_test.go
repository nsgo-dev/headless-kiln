package meshhu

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

func TestMeshHumveeAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"guntruck", "slantback", "cargo"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "humvee",
				"-style", style,
				"-width", "2.20",
				"-depth", "4.70",
				"-height", "1.90",
				"-turret", "25",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh humvee %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mhmwvResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s expected grounded tires at Y=0, got boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 1.8 {
				t.Fatalf("%s expected realistic Humvee height, got boundsMax=%v", style, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s expected %d GLB materials, got %d", style, doc.Submeshes, len(g.Materials))
			}

			// Validate built mesh buffers directly.
			built, _, err := mhmwvBuild(mhmwvOptions{
				Style:  style,
				Width:  2.20,
				Depth:  4.70,
				Height: 1.90,
				Turret: 25,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mhmwvBuild(%s): %v", style, err)
			}
			for _, drawable := range built.Drawables {
				for _, part := range drawable.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s invalid buffer lengths: pos=%d idx=%d", style, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d", style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, p := range m.Positions {
						if !mhmwvIsFinite(float64(p.X)) || !mhmwvIsFinite(float64(p.Y)) || !mhmwvIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", style, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%f)", style, part.Material.Name, i, n, nLen)
						}
					}
					for i, uv := range m.UVs {
						if !mhmwvIsFinite(float64(uv.X)) || !mhmwvIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s non-finite uv at %d: %+v", style, part.Material.Name, i, uv)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s index out of range at %d: %d >= %d", style, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshHumveeTurretAndLitVariations(t *testing.T) {
	// Turret yaw rotation should measurably change vertex positions and stay grounded.
	built0, rep0, err := mhmwvBuild(mhmwvOptions{Style: "guntruck", Width: 2.16, Depth: 4.65, Height: 1.88, Turret: 0, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("guntruck turret=0: %v", err)
	}
	built90, rep90, err := mhmwvBuild(mhmwvOptions{Style: "guntruck", Width: 2.16, Depth: 4.65, Height: 1.88, Turret: 90, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("guntruck turret=90: %v", err)
	}
	if math.Abs(rep0.BoundsMin[1]) > 1e-3 || math.Abs(rep90.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded bounds for both turret angles: 0=%v 90=%v", rep0.BoundsMin, rep90.BoundsMin)
	}
	moved := false
	for pi := range built0.Drawables[0].Parts {
		p0 := built0.Drawables[0].Parts[pi].Mesh.Positions
		p1 := built90.Drawables[0].Parts[pi].Mesh.Positions
		if len(p0) != len(p1) {
			moved = true
			break
		}
		for i := range p0 {
			if math.Abs(float64(p0[i].X-p1[i].X)) > 0.1 || math.Abs(float64(p0[i].Z-p1[i].Z)) > 0.1 {
				moved = true
				break
			}
		}
		if moved {
			break
		}
	}
	if !moved {
		t.Fatalf("expected -turret 90 to rotate roof turret geometry")
	}

	// Lit flag should toggle emissive headlights, taillights, and convoy beacon.
	builtUnlit, _, err := mhmwvBuild(mhmwvOptions{Style: "guntruck", Width: 2.16, Depth: 4.65, Height: 1.88, Turret: 0, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	builtLit, _, err := mhmwvBuild(mhmwvOptions{Style: "guntruck", Width: 2.16, Depth: 4.65, Height: 1.88, Turret: 0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	foundEmissive := false
	for _, part := range builtLit.Drawables[0].Parts {
		if part.Material.Name == "humvee_headlight" || part.Material.Name == "humvee_taillight" || part.Material.Name == "humvee_beacon" {
			e := part.Material.Emissive
			if e.X > 0.5 || e.Y > 0.5 || e.Z > 0.5 {
				foundEmissive = true
			}
		}
	}
	if !foundEmissive {
		t.Fatalf("expected -lit=true to set emissive light materials")
	}
	for _, part := range builtUnlit.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X != 0 || e.Y != 0 || e.Z != 0 {
			t.Fatalf("expected -lit=false to have zero emissive on %s, got %+v", part.Material.Name, e)
		}
	}

	// Plain text stdout check
	dir := t.TempDir()
	out := filepath.Join(dir, "slantback.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "humvee",
		"-style", "slantback",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain slantback run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=slantback") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHumveeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "humvee",
			"-style", "cargo",
			"-width", "2.25",
			"-depth", "4.80",
			"-height", "1.92",
			"-turret", "-35",
			"-lit=true",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(aBytes), len(bBytes))
	}
}

func TestMeshHumveeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "humvee"},
		{"gen", "mesh", "humvee", "extra.glb", "-o", outPath},
		{"gen", "mesh", "humvee", "-style", "tank", "-o", outPath},
		{"gen", "mesh", "humvee", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "humvee", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "humvee", "-depth", "2.0", "-o", outPath},
		{"gen", "mesh", "humvee", "-depth", "9.0", "-o", outPath},
		{"gen", "mesh", "humvee", "-height", "0.8", "-o", outPath},
		{"gen", "mesh", "humvee", "-height", "4.5", "-o", outPath},
		{"gen", "mesh", "humvee", "-turret", "200", "-o", outPath},
		{"gen", "mesh", "humvee", "-turret", "-190", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
