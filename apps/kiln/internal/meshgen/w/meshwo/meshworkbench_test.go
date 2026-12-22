package meshwo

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

func TestMeshWorkbenchAllPresetsAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	presets := []struct {
		name          string
		defaultFinish string
	}{
		{"garage", "garage"},
		{"carpenter", "oak"},
		{"weapon", "industrial"},
		{"electronics", "industrial"},
		{"alchemist", "weathered"},
		{"scifi", "scifi"},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "workbench",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshworkbench %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwbhResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Finish != tc.defaultFinish ||
				!doc.Pegboard || !doc.Vise || !doc.Tools || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 5 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh geometry validity directly via builder.
			built, _, err := mwbhBuild(mwbhOptions{
				Preset:   tc.name,
				Scale:    1.0,
				Pegboard: true,
				Vise:     true,
				Tools:    true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mwbhBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshWorkbenchFlagsAndFinishes(t *testing.T) {
	dir := t.TempDir()

	// Compare full garage bench vs bare bench (-pegboard=false -vise=false -tools=false).
	_, fullRep, err := mwbhBuild(mwbhOptions{
		Preset:   "garage",
		Scale:    1.0,
		Pegboard: true,
		Vise:     true,
		Tools:    true,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareRep, err := mwbhBuild(mwbhOptions{
		Preset:   "garage",
		Scale:    1.0,
		Pegboard: false,
		Vise:     false,
		Tools:    false,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare bench tris (%d) < full bench tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}
	if bareRep.BoundsMax[1] >= fullRep.BoundsMax[1] {
		t.Fatalf("expected bare bench height (%.3f) < full bench height (%.3f)", bareRep.BoundsMax[1], fullRep.BoundsMax[1])
	}

	// Verify -scale scales bounds proportionally and stays grounded.
	_, scaledRep, err := mwbhBuild(mwbhOptions{
		Preset:   "carpenter",
		Scale:    2.0,
		Pegboard: true,
		Vise:     true,
		Tools:    true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	_, unitRep, err := mwbhBuild(mwbhOptions{
		Preset:   "carpenter",
		Scale:    1.0,
		Pegboard: true,
		Vise:     true,
		Tools:    true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("unit build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled bench not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-unitRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", unitRep.BoundsMax[1]*2.0, scaledRep.BoundsMax[1])
	}

	// Verify all explicit finishes via CLI.
	for _, fin := range []string{"garage", "oak", "industrial", "weathered", "scifi"} {
		outPath := filepath.Join(dir, "finish_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "workbench",
			"-preset", "garage",
			"-finish", fin,
			"-pegboard=false",
			"-vise=false",
			"-tools=false",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
		outText := stdout.String()
		if !strings.Contains(outText, outPath) || !strings.Contains(outText, "finish="+fin) ||
			!strings.Contains(outText, "pegboard=false") || !strings.Contains(outText, "vise=false") ||
			!strings.Contains(outText, "tools=false") {
			t.Fatalf("unexpected plain stdout for finish %s: %q", fin, outText)
		}
	}
}

func TestMeshWorkbenchDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "workbench",
			"-preset", "scifi",
			"-scale", "1.25",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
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
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshWorkbenchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "workbench"},
		{"gen", "mesh", "workbench", "extra.glb", "-out", outPath},
		{"gen", "mesh", "workbench", "-preset", "blacksmith", "-out", outPath},
		{"gen", "mesh", "workbench", "-finish", "marble", "-out", outPath},
		{"gen", "mesh", "workbench", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "workbench", "-scale", "25", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
