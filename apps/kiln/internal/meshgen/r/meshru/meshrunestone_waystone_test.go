package meshru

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

func TestMeshWaystoneAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"waystone", "leyline", "celtic"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwysCommand}, []string{
				"gen", "mesh", "runestone",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh runestone %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mwysResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || !doc.Active || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != 6 || len(doc.Materials) != 6 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 2.5 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mwysBuildScene(mwysOptions{
				Style:  style,
				Width:  mwysDefaultWidth,
				Depth:  mwysDefaultDepth,
				Height: mwysDefaultHeight,
				Active: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mwysBuildScene %s: %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite uv %v", style, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshWaystoneActiveToggleAndScaling(t *testing.T) {
	// Active vs dormant emissive check.
	for _, style := range []string{"waystone", "leyline", "celtic"} {
		activeBuilt, _, err := mwysBuildScene(mwysOptions{
			Style:  style,
			Width:  mwysDefaultWidth,
			Depth:  mwysDefaultDepth,
			Height: mwysDefaultHeight,
			Active: true,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("active build %s: %v", style, err)
		}
		dormantBuilt, _, err := mwysBuildScene(mwysOptions{
			Style:  style,
			Width:  mwysDefaultWidth,
			Depth:  mwysDefaultDepth,
			Height: mwysDefaultHeight,
			Active: false,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("dormant build %s: %v", style, err)
		}

		activeGlowCount := 0
		for _, p := range activeBuilt.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				activeGlowCount++
			}
		}
		if activeGlowCount < 2 {
			t.Fatalf("%s active should have at least 2 emissive materials, got %d", style, activeGlowCount)
		}

		for _, p := range dormantBuilt.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("%s dormant material %s should have zero emissive, got %v", style, p.Material.Name, e)
			}
		}
	}

	// Non-uniform scaling check: width x1.5, depth x0.75, height x1.5.
	_, unitRep, err := mwysBuildScene(mwysOptions{
		Style:  "waystone",
		Width:  mwysDefaultWidth,
		Depth:  mwysDefaultDepth,
		Height: mwysDefaultHeight,
		Active: true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("unit build: %v", err)
	}
	scaledBuilt, scaledRep, err := mwysBuildScene(mwysOptions{
		Style:  "waystone",
		Width:  mwysDefaultWidth * 1.5,
		Depth:  mwysDefaultDepth * 0.75,
		Height: mwysDefaultHeight * 1.5,
		Active: false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled waystone not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*1.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", unitRep.BoundsMax[1]*1.5, scaledRep.BoundsMax[1])
	}
	// Normals must remain unit length after non-uniform scaling.
	for _, p := range scaledBuilt.Drawables[0].Parts {
		for _, n := range p.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("non-unit normal after non-uniform scale in %s: %v (len=%v)", p.Material.Name, n, nLen)
			}
		}
	}
}

func TestMeshWaystoneDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")
	out3 := filepath.Join(dir, "c.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mwysCommand}, []string{"gen", "mesh", "runestone", "-style", "leyline", "-seed", "99", "-lit=false", "-o", out1}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run 1 failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), out1) || !strings.Contains(stdout.String(), "style=leyline") || !strings.Contains(stdout.String(), "active=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	if code := clikit.Run([]*clikit.Command{mwysCommand}, []string{"gen", "mesh", "runestone", "-style", "leyline", "-seed", "99", "-lit=false", "-o", out2}, nil, &bytes.Buffer{}, &bytes.Buffer{}); code != ExitOK {
		t.Fatalf("run 2 failed")
	}
	if code := clikit.Run([]*clikit.Command{mwysCommand}, []string{"gen", "mesh", "runestone", "-style", "leyline", "-seed", "100", "-lit=false", "-o", out3}, nil, &bytes.Buffer{}, &bytes.Buffer{}); code != ExitOK {
		t.Fatalf("run 3 failed")
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	b3, err := os.ReadFile(out3)
	if err != nil {
		t.Fatalf("read out3: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected identical GLB bytes for identical seed")
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
}

func TestMeshWaystoneValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "runestone"}},
		{"bad_style", []string{"gen", "mesh", "runestone", "-o", outPath, "-style", "obelisk"}},
		{"bad_width", []string{"gen", "mesh", "runestone", "-o", outPath, "-width", "0.1"}},
		{"bad_depth", []string{"gen", "mesh", "runestone", "-o", outPath, "-depth", "99"}},
		{"bad_height", []string{"gen", "mesh", "runestone", "-o", outPath, "-height", "0.2"}},
		{"extra_arg", []string{"gen", "mesh", "runestone", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mwysCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
