package meshro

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

func TestMeshRoadRollerAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"compactor", "tandem", "steamroller"}
	for _, style := range styles {
		for _, lit := range []bool{true, false} {
			name := style + "_lit"
			if !lit {
				name = style + "_unlit"
			}
			t.Run(name, func(t *testing.T) {
				opts := mrrlrOptions{
					Style: style,
					Steer: 0,
					Lit:   lit,
					Seed:  42,
				}
				built, rep, err := mrrlrBuild(opts)
				if err != nil {
					t.Fatalf("mrrlrBuild(%s, lit=%t): %v", style, lit, err)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 {
					t.Fatalf("%s: empty geometry: %+v", name, rep)
				}
				if rep.Submeshes < 7 || len(rep.Materials) != rep.Submeshes {
					t.Fatalf("%s: expected >= 7 material slots, got submeshes=%d mats=%v", name, rep.Submeshes, rep.Materials)
				}
				if rep.HasEmissive != lit {
					t.Fatalf("%s: expected HasEmissive=%t, got %t", name, lit, rep.HasEmissive)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s: expected grounded minY=0, got %v", name, rep.BoundsMin[1])
				}
				if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
					t.Fatalf("%s: expected positive dimensions, got %.4fx%.4fx%.4f", name, rep.Width, rep.Depth, rep.Height)
				}

				if len(built.Drawables) != 1 {
					t.Fatalf("%s: expected 1 drawable, got %d", name, len(built.Drawables))
				}
				for _, part := range built.Drawables[0].Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid counts pos=%d idx=%d", name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: mismatched attribute lengths", name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s vert %d: non-finite position %v", name, part.Material.Name, i, p)
						}
						n := m.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s vert %d: non-unit normal len=%f", name, part.Material.Name, i, nLen)
						}
						uv := m.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s vert %d: non-finite UV %v", name, part.Material.Name, i, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d >= %d)", name, part.Material.Name, i, idx, nVerts)
						}
					}
				}
			})
		}
	}
}

func TestMeshRoadRollerDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "roadroller", "-style", "steamroller", "-steer", "18", "-lit=true", "-seed", "77", "-height", "3.2"}

	var stdout, stderr bytes.Buffer
	if code := Run(append(append([]string{}, argsBase...), "-o", outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(append(append([]string{}, argsBase...), "-o", outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderr.String())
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Verify articulated steering (-steer) changes horizontal footprint while remaining grounded.
	for _, style := range []string{"compactor", "tandem", "steamroller"} {
		_, repStraight, err := mrrlrBuild(mrrlrOptions{Style: style, Steer: 0, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s straight: %v", style, err)
		}
		_, repTurned, err := mrrlrBuild(mrrlrOptions{Style: style, Steer: 25, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s turned: %v", style, err)
		}
		if math.Abs(repTurned.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s turned: expected grounded minY=0, got %v", style, repTurned.BoundsMin[1])
		}
		if math.Abs(repTurned.Width-repStraight.Width) < 1e-2 && math.Abs(repTurned.Depth-repStraight.Depth) < 1e-2 {
			t.Fatalf("%s: expected -steer=25 to alter footprint (straight=%.3fx%.3f turned=%.3fx%.3f)",
				style, repStraight.Width, repStraight.Depth, repTurned.Width, repTurned.Depth)
		}
	}

	// Verify explicit dimension overrides (-width, -depth, -height).
	_, repCustom, err := mrrlrBuild(mrrlrOptions{
		Style:  "tandem",
		Width:  2.20,
		Depth:  4.80,
		Height: 2.90,
		Steer:  -12,
		Lit:    false,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs(repCustom.Width-2.20) > 1e-3 || math.Abs(repCustom.Depth-4.80) > 1e-3 || math.Abs(repCustom.Height-2.90) > 1e-3 {
		t.Fatalf("expected 2.20x4.80x2.90, got %.4fx%.4fx%.4f", repCustom.Width, repCustom.Depth, repCustom.Height)
	}
}

func TestMeshRoadRollerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outComp := filepath.Join(dir, "compactor.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "roadroller",
		"-style", "compactor",
		"-steer", "-15",
		"-lit=true",
		"-width", "2.4",
		"-seed", "13",
		"-json",
		"-o", outComp,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roadroller exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrrlrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outComp ||
		doc.Style != "compactor" || !doc.Lit || !doc.HasEmissive ||
		doc.Steer != -15 || doc.Seed != 13 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.Width-2.4) > 1e-3 {
		t.Fatalf("expected width ~2.4, got %v", doc.Width)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outComp)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 7 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for tandem style with -lit=false.
	outTandem := filepath.Join(dir, "tandem.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "roadroller",
		"-style", "tandem",
		"-lit=false",
		"-o", outTandem,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roadroller tandem exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTandem) ||
		!strings.Contains(stdout.String(), "style=tandem") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRoadRollerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "roadroller"}},
		{"extra positional arg", []string{"gen", "mesh", "roadroller", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "roadroller", "-style", "bulldozer", "-o", out}},
		{"steer too low", []string{"gen", "mesh", "roadroller", "-steer", "-35", "-o", out}},
		{"steer too high", []string{"gen", "mesh", "roadroller", "-steer", "45", "-o", out}},
		{"negative width", []string{"gen", "mesh", "roadroller", "-width", "-1", "-o", out}},
		{"too small height", []string{"gen", "mesh", "roadroller", "-height", "0.05", "-o", out}},
		{"too large depth", []string{"gen", "mesh", "roadroller", "-depth", "50", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%q)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
