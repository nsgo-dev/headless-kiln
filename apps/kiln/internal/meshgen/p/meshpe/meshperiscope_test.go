package meshpe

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

func TestMeshPeriscopePresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"submarine", "mast", "trench", "tank", "steampunk", "scifi"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "periscope",
				"-preset", preset,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshperiscope %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mprscResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid height bounds: min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: expected %d materials in GLB, got %d", preset, doc.Submeshes, len(g.Materials))
			}

			// Validate mesh geometry directly via builder.
			built, _, err := mprscBuild(mprscOptions{
				Preset:  preset,
				Scale:   1.0,
				Handles: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mprscBuild(%s): %v", preset, err)
			}
			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %d mismatched attribute lengths", preset, pi)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d invalid index count %d", preset, pi, len(part.Mesh.Indices))
					}
					for vi, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %d vert %d non-finite position %v", preset, pi, vi, p)
						}
					}
					for vi, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %d vert %d non-unit normal %v (len=%v)", preset, pi, vi, n, l)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %d index %d out of range (%d)", preset, pi, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshPeriscopeFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical runs must yield byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "periscope",
			"-preset", "steampunk",
			"-finish", "brass",
			"-height", "3.1",
			"-scale", "1.25",
			"-handles=true",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=steampunk") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("meshperiscope output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Handles toggle must change vertex/triangle count.
	_, repWithHandles, err := mprscBuild(mprscOptions{Preset: "submarine", Scale: 1, Handles: true, Seed: 7})
	if err != nil {
		t.Fatalf("mprscBuild with handles: %v", err)
	}
	_, repNoHandles, err := mprscBuild(mprscOptions{Preset: "submarine", Scale: 1, Handles: false, Seed: 7})
	if err != nil {
		t.Fatalf("mprscBuild without handles: %v", err)
	}
	if repWithHandles.Triangles <= repNoHandles.Triangles {
		t.Fatalf("expected handles=true (%d tris) > handles=false (%d tris)", repWithHandles.Triangles, repNoHandles.Triangles)
	}

	// Scale and height override check.
	_, repScaled, err := mprscBuild(mprscOptions{Preset: "mast", Scale: 2.0, Height: 4.0, Handles: true, Seed: 1})
	if err != nil {
		t.Fatalf("mprscBuild scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mast not grounded: %v", repScaled.BoundsMin)
	}
	if repScaled.BoundsMax[1] < 7.5 {
		t.Fatalf("expected scaled height ~8m, got boundsMax=%v", repScaled.BoundsMax)
	}

	// All finishes accepted.
	for _, fin := range []string{"steel", "naval", "olive", "brass", "scifi"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "periscope",
			"-preset", "submarine",
			"-finish", fin,
			"-json",
			"-out", outFin,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed: exit=%d stderr=%s", fin, code, stderr.String())
		}
		var doc mprscResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal finish %s: %v", fin, err)
		}
		if doc.Finish != fin {
			t.Fatalf("expected finish %q, got %q", fin, doc.Finish)
		}
	}
}

func TestMeshPeriscopeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "periscope"},
		{"gen", "mesh", "periscope", "extra.glb", "-out", outPath},
		{"gen", "mesh", "periscope", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "periscope", "-finish", "chrome", "-out", outPath},
		{"gen", "mesh", "periscope", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "periscope", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "periscope", "-height", "0", "-out", outPath},
		{"gen", "mesh", "periscope", "-height", "-2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
