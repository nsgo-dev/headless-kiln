package meshda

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

func TestMeshDataDiskAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"disk", "datapad", "holocron"}
	for _, style := range styles {
		for _, dock := range []bool{true, false} {
			name := style + "_docked"
			if !dock {
				name = style + "_standalone"
			}
			t.Run(name, func(t *testing.T) {
				opts := mddkOptions{
					Style: style,
					Dock:  dock,
					Glow:  "cyan",
					Seed:  42,
				}
				built, rep, err := mddkBuild(opts)
				if err != nil {
					t.Fatalf("mddkBuild(%s, dock=%t): %v", style, dock, err)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 {
					t.Fatalf("%s: empty geometry: %+v", name, rep)
				}
				if rep.Submeshes < 5 || len(rep.Materials) != rep.Submeshes {
					t.Fatalf("%s: expected >= 5 material slots, got submeshes=%d mats=%v", name, rep.Submeshes, rep.Materials)
				}
				if !rep.HasEmissive {
					t.Fatalf("%s: expected emissive material", name)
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

func TestMeshDataDiskDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical runs produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	argsBase := []string{"gen", "mesh", "datadisk", "-style", "holocron", "-glow", "violet", "-seed", "99", "-height", "0.40"}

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

	// Verify -dock=false reduces triangle count on all styles.
	for _, style := range []string{"disk", "datapad", "holocron"} {
		_, repWith, err := mddkBuild(mddkOptions{Style: style, Dock: true, Glow: "cyan", Seed: 1})
		if err != nil {
			t.Fatalf("%s docked: %v", style, err)
		}
		_, repWithout, err := mddkBuild(mddkOptions{Style: style, Dock: false, Glow: "cyan", Seed: 1})
		if err != nil {
			t.Fatalf("%s standalone: %v", style, err)
		}
		if repWithout.Triangles >= repWith.Triangles {
			t.Fatalf("%s: expected fewer triangles without dock (%d >= %d)", style, repWithout.Triangles, repWith.Triangles)
		}
	}

	// Verify explicit dimension overrides (-width, -depth, -height).
	_, repCustom, err := mddkBuild(mddkOptions{
		Style:  "datapad",
		Width:  0.50,
		Depth:  0.30,
		Height: 0.60,
		Dock:   true,
		Glow:   "amber",
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if math.Abs(repCustom.Width-0.50) > 1e-3 || math.Abs(repCustom.Depth-0.30) > 1e-3 || math.Abs(repCustom.Height-0.60) > 1e-3 {
		t.Fatalf("expected 0.50x0.30x0.60, got %.4fx%.4fx%.4f", repCustom.Width, repCustom.Depth, repCustom.Height)
	}

	// Verify all glow color palettes.
	for _, glow := range []string{"cyan", "amber", "violet", "emerald", "crimson"} {
		_, rep, err := mddkBuild(mddkOptions{Style: "disk", Dock: true, Glow: glow, Seed: 3})
		if err != nil {
			t.Fatalf("glow %s: %v", glow, err)
		}
		wantMat := "data_glow_" + glow
		found := false
		for _, m := range rep.Materials {
			if m == wantMat {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("glow %s: expected material %q in %v", glow, wantMat, rep.Materials)
		}
	}
}

func TestMeshDataDiskCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDisk := filepath.Join(dir, "optical_disk.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "datadisk",
		"-style", "disk",
		"-glow", "emerald",
		"-width", "0.32",
		"-dock=true",
		"-seed", "11",
		"-json",
		"-o", outDisk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh datadisk exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mddkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDisk ||
		doc.Style != "disk" || doc.Glow != "emerald" || !doc.Dock || !doc.HasEmissive ||
		doc.Seed != 11 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.Width-0.32) > 1e-3 {
		t.Fatalf("expected width ~0.32, got %v", doc.Width)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outDisk)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for datapad style.
	outPad := filepath.Join(dir, "datapad.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "datadisk",
		"-style", "datapad",
		"-glow", "crimson",
		"-o", outPad,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh datadisk datapad exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPad) ||
		!strings.Contains(stdout.String(), "style=datapad") ||
		!strings.Contains(stdout.String(), "glow=crimson") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDataDiskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "datadisk"}},
		{"extra positional arg", []string{"gen", "mesh", "datadisk", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "datadisk", "-style", "floppy", "-o", out}},
		{"bad glow", []string{"gen", "mesh", "datadisk", "-glow", "ultraviolet", "-o", out}},
		{"negative width", []string{"gen", "mesh", "datadisk", "-width", "-0.5", "-o", out}},
		{"too small height", []string{"gen", "mesh", "datadisk", "-height", "0.001", "-o", out}},
		{"too large depth", []string{"gen", "mesh", "datadisk", "-depth", "25", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
