package meshwi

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

func TestMeshWineRackAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"cellar", "diamond", "iron", "barrel", "cooler", "counter"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "winerack",
				"-preset", preset,
				"-rows", "4",
				"-cols", "5",
				"-fill", "0.9",
				"-glasses=true",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshwinerack %s exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mwnrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 || doc.Bottles <= 0 || doc.GlassCount <= 0 {
				t.Fatalf("expected stocked multi-material rack for %s, got %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v boundsMax=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d, report submeshes=%d", preset, len(g.Materials), doc.Submeshes)
			}

			// Cooler must emit warm LED emissive material.
			if preset == "cooler" {
				foundLED := false
				for _, name := range doc.Materials {
					if name == "cooler_warm_led" {
						foundLED = true
						break
					}
				}
				if !foundLED {
					t.Fatalf("cooler preset missing cooler_warm_led material: %v", doc.Materials)
				}
			}
		})
	}
}

func TestMeshWineRackFinishesAndFlags(t *testing.T) {
	dir := t.TempDir()
	finishes := []string{"oak", "walnut", "iron", "steel", "weathered"}

	for _, finish := range finishes {
		t.Run(finish, func(t *testing.T) {
			outPath := filepath.Join(dir, finish+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "winerack",
				"-preset", "cellar",
				"-finish", finish,
				"-scale", "1.25",
				"-rows", "3",
				"-cols", "4",
				"-fill", "0.5",
				"-glasses=false",
				"-seed", "42",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("finish %s failed (%d): %s", finish, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "finish="+finish) || !strings.Contains(stdout.String(), "glasses=0") {
				t.Fatalf("unexpected plain output: %q", stdout.String())
			}
		})
	}

	// Verify uniform scale doubles bounding height.
	_, rep1, err := mwnrBuild(mwnrOptions{
		Preset: "counter", Scale: 1.0, Rows: 3, Cols: 4, Fill: 1.0, Glasses: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mwnrBuild scale=1: %v", err)
	}
	_, rep2, err := mwnrBuild(mwnrOptions{
		Preset: "counter", Scale: 2.0, Rows: 3, Cols: 4, Fill: 1.0, Glasses: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mwnrBuild scale=2: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2*h1) > 1e-4 {
		t.Fatalf("expected height to scale 2x: h1=%v h2=%v", h1, h2)
	}
}

func TestMeshWineRackDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mwnrOptions{
		Preset:  "barrel",
		Scale:   1.0,
		Rows:    4,
		Cols:    5,
		Fill:    0.75,
		Glasses: true,
		Finish:  "weathered",
		Seed:    99,
	}
	if _, err := mwnrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwnrWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Validate finite positions, unit normals, and valid indices across all presets.
	for _, preset := range []string{"cellar", "diamond", "iron", "barrel", "cooler", "counter"} {
		built, _, err := mwnrBuild(mwnrOptions{
			Preset:  preset,
			Scale:   1.0,
			Rows:    4,
			Cols:    5,
			Fill:    0.85,
			Glasses: true,
			Seed:    11,
		})
		if err != nil {
			t.Fatalf("mwnrBuild(%s): %v", preset, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("preset %s part %s attribute length mismatch", preset, p.Material.Name)
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("preset %s part %s invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("preset %s part %s index %d out of range [0,%d)", preset, p.Material.Name, idx, nPos)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("preset %s part %s non-finite position at %d", preset, p.Material.Name, i)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("preset %s part %s non-unit normal at %d (len=%v)", preset, p.Material.Name, i, l)
					}
				}
			}
		}
	}
}

func TestMeshWineRackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "winerack"},
		{"gen", "mesh", "winerack", "extra.glb", "-out", outPath},
		{"gen", "mesh", "winerack", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "winerack", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "winerack", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "winerack", "-rows", "1", "-out", outPath},
		{"gen", "mesh", "winerack", "-rows", "7", "-out", outPath},
		{"gen", "mesh", "winerack", "-cols", "2", "-out", outPath},
		{"gen", "mesh", "winerack", "-cols", "9", "-out", outPath},
		{"gen", "mesh", "winerack", "-fill", "0.1", "-out", outPath},
		{"gen", "mesh", "winerack", "-fill", "1.1", "-out", outPath},
		{"gen", "mesh", "winerack", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
