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

func TestMeshHotdogCartAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name         string
		defaultColor string
		minMaterials int
	}{
		{"nyc", "nyc", 8},
		{"pretzel", "yellow", 8},
		{"icecream", "pink", 8},
		{"coffee", "green", 8},
		{"boardwalk", "red", 8},
		{"taco", "red", 8},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hotdogcart",
				"-preset", tc.name,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshhotdogcart %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhdcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Color != tc.defaultColor ||
				!doc.Umbrella || !doc.Condiments || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("preset %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.5 {
				t.Fatalf("preset %s: expected umbrella height > 1.5m, got maxY=%.3f", tc.name, doc.BoundsMax[1])
			}

			// Verify GLB loads cleanly and has matching material count.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB materials=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Verify mesh validity directly on built scene.
			built, _, err := mhdcBuildScene(mhdcOptions{
				preset:     tc.name,
				scale:      1.0,
				umbrella:   true,
				condiments: true,
				seed:       7,
			})
			if err != nil {
				t.Fatalf("mhdcBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range (%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite position at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s: non-unit normal at %d (len=%v)", tc.name, p.Material.Name, i, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshHotdogCartFlagsScaleColorsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: two runs with identical options must produce identical GLB bytes.
	outA := filepath.Join(dir, "nyc_a.glb")
	outB := filepath.Join(dir, "nyc_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hotdogcart", "-preset", "nyc", "-color", "red", "-seed", "42", "-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=nyc") || !strings.Contains(stdout.String(), "color=red") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected byte-for-byte deterministic GLB output")
	}

	// Verify -umbrella=false and -condiments=false reduce geometry and height.
	_, fullRep, err := mhdcBuildScene(mhdcOptions{preset: "nyc", scale: 1.0, umbrella: true, condiments: true, color: "nyc", seed: 1})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, noUmbRep, err := mhdcBuildScene(mhdcOptions{preset: "nyc", scale: 1.0, umbrella: false, condiments: true, color: "nyc", seed: 1})
	if err != nil {
		t.Fatalf("no-umbrella build: %v", err)
	}
	if noUmbRep.BoundsMax[1] >= fullRep.BoundsMax[1]-0.5 {
		t.Fatalf("expected -umbrella=false to reduce height: full=%.3f noUmb=%.3f", fullRep.BoundsMax[1], noUmbRep.BoundsMax[1])
	}
	if noUmbRep.Vertices >= fullRep.Vertices {
		t.Fatalf("expected -umbrella=false to reduce vertices: full=%d noUmb=%d", fullRep.Vertices, noUmbRep.Vertices)
	}

	_, noCondRep, err := mhdcBuildScene(mhdcOptions{preset: "nyc", scale: 1.0, umbrella: true, condiments: false, color: "nyc", seed: 1})
	if err != nil {
		t.Fatalf("no-condiments build: %v", err)
	}
	if noCondRep.Vertices >= fullRep.Vertices {
		t.Fatalf("expected -condiments=false to reduce vertices: full=%d noCond=%d", fullRep.Vertices, noCondRep.Vertices)
	}

	// Verify -scale 2.0 doubles bounding box height and stays grounded.
	_, scaledRep, err := mhdcBuildScene(mhdcOptions{preset: "nyc", scale: 2.0, umbrella: true, condiments: true, color: "nyc", seed: 1})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled cart not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-fullRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled maxY=%.4f, got %.4f", fullRep.BoundsMax[1]*2.0, scaledRep.BoundsMax[1])
	}

	// Verify all color themes work.
	for _, col := range []string{"nyc", "red", "yellow", "pink", "green"} {
		outCol := filepath.Join(dir, "col_"+col+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hotdogcart", "-preset", "nyc", "-color", col, "-json", "-out", outCol,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s failed: code=%d stderr=%s", col, code, stderr.String())
		}
		var doc mhdcResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal color %s: %v", col, err)
		}
		if doc.Color != col {
			t.Fatalf("color %s: got doc.Color=%q", col, doc.Color)
		}
	}
}

func TestMeshHotdogCartCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hotdogcart"},
		{"gen", "mesh", "hotdogcart", "extra.glb", "-out", outPath},
		{"gen", "mesh", "hotdogcart", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "hotdogcart", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "hotdogcart", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "hotdogcart", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
