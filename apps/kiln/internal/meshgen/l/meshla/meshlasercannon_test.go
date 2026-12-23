package meshla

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

func TestMeshLaserCannonAllStyles(t *testing.T) {
	styles := []struct {
		name        string
		defaultLens string
		minTris     int
	}{
		{"quad", "green", 600},
		{"orbital", "cyan", 800},
		{"tripod", "red", 500},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "lasercannon",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh lasercannon %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlcnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.LensColor != tc.defaultLens {
				t.Fatalf("style %s: got default lens %q, want %q", tc.name, doc.LensColor, tc.defaultLens)
			}
			if !doc.Glow || !doc.HasEmissive {
				t.Fatalf("style %s: expected glow and emissive true, got glow=%t hasEmissive=%t", tc.name, doc.Glow, doc.HasEmissive)
			}
			if doc.Submeshes != 6 {
				t.Fatalf("style %s: got %d submeshes, want 6", tc.name, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles < tc.minTris {
				t.Fatalf("style %s: unexpected geometry verts=%d tris=%d (minTris=%d)", tc.name, doc.Vertices, doc.Triangles, tc.minTris)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0 || doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
				t.Fatalf("style %s: invalid dimensions %+v", tc.name, doc)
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

func TestMeshLaserCannonMeshValidity(t *testing.T) {
	configs := []mlcnOptions{
		{Style: "quad", Yaw: 0, Pitch: 12, Glow: true, LensColor: "green", Seed: 1},
		{Style: "quad", Width: 4.5, Depth: 6.0, Height: 3.2, Yaw: 45, Pitch: 30, Glow: false, LensColor: "red", Seed: 7},
		{Style: "orbital", Yaw: -35, Pitch: 20, Glow: true, LensColor: "cyan", Seed: 2},
		{Style: "tripod", Yaw: 25, Pitch: -10, Glow: true, LensColor: "red", Seed: 9},
	}

	for _, cfg := range configs {
		built, rep, err := mlcnBuild(cfg)
		if err != nil {
			t.Fatalf("mlcnBuild(%+v): %v", cfg, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("cfg %+v: minY=%v, want 0", cfg, rep.BoundsMin[1])
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", cfg.Style, p.Material.Name, nPos, len(p.Mesh.Indices))
				}
				if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s: mismatched attribute lengths", cfg.Style, p.Material.Name)
				}
				for i, pos := range p.Mesh.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
						math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("style %s part %s: non-finite position at %d", cfg.Style, p.Material.Name, i)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s: non-finite uv at %d", cfg.Style, p.Material.Name, i)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", cfg.Style, p.Material.Name, i, l)
					}
				}
				for i := 0; i < len(p.Mesh.Indices); i += 3 {
					a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
					if int(a) >= nPos || int(b) >= nPos || int(c) >= nPos {
						t.Fatalf("style %s part %s: index out of bounds", cfg.Style, p.Material.Name)
					}
					if a == b || b == c || c == a {
						t.Fatalf("style %s part %s: degenerate index triple (%d,%d,%d)", cfg.Style, p.Material.Name, a, b, c)
					}
				}
			}
		}
	}
}

func TestMeshLaserCannonFlagsAndDeterminism(t *testing.T) {
	// Dimension overrides scale bounds to exact requested size.
	_, scaledRep, err := mlcnBuild(mlcnOptions{
		Style:  "orbital",
		Width:  6.0,
		Depth:  9.5,
		Height: 5.0,
		Glow:   true,
		Seed:   3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(scaledRep.Width-6.0) > 1e-3 || math.Abs(scaledRep.Depth-9.5) > 1e-3 || math.Abs(scaledRep.Height-5.0) > 1e-3 {
		t.Fatalf("unexpected scaled dims: got (%.3f, %.3f, %.3f), want (6.0, 9.5, 5.0)",
			scaledRep.Width, scaledRep.Depth, scaledRep.Height)
	}

	// -glow=false disables emissive.
	_, darkRep, err := mlcnBuild(mlcnOptions{
		Style:     "quad",
		Glow:      false,
		LensColor: "cyan",
		Seed:      1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if darkRep.Glow || darkRep.HasEmissive {
		t.Fatalf("expected glow=false and hasEmissive=false, got glow=%t hasEmissive=%t", darkRep.Glow, darkRep.HasEmissive)
	}

	// Pitch elevation changes overall height.
	_, lowRep, err := mlcnBuild(mlcnOptions{Style: "quad", Pitch: 0, Glow: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, highRep, err := mlcnBuild(mlcnOptions{Style: "quad", Pitch: 60, Glow: true, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if highRep.Height <= lowRep.Height {
		t.Fatalf("expected high pitch to raise height: pitch0=%.3f pitch60=%.3f", lowRep.Height, highRep.Height)
	}

	// Identical CLI runs produce byte-identical GLB files.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	argsBase := []string{"gen", "mesh", "lasercannon", "-style", "tripod", "-yaw", "15", "-pitch", "8", "-lens-color", "cyan", "-seed", "42"}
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

func TestMeshLaserCannonCLIPlainAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "orbital.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lasercannon",
		"-style", "orbital",
		"-yaw", "30",
		"-pitch", "18",
		"-lens-color", "red",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style=orbital") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"gen", "mesh", "lasercannon"},
		{"gen", "mesh", "lasercannon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-style", "plasma", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-width", "0", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-width", "99", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-yaw", "200", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-pitch", "-40", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-pitch", "90", "-o", outPath},
		{"gen", "mesh", "lasercannon", "-lens-color", "purple", "-o", outPath},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
