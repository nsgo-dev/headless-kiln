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

func TestMeshLawnmowerAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		minMats   int
		wantColor string
	}{
		{name: "push", minMats: 5, wantColor: "red"},
		{name: "riding", minMats: 6, wantColor: "green"},
		{name: "zeroturn", minMats: 5, wantColor: "orange"},
		{name: "reel", minMats: 5, wantColor: "red"},
		{name: "robot", minMats: 5, wantColor: "blue"},
		{name: "electric", minMats: 6, wantColor: "green"},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "lawnmower",
				"-preset", tc.name,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshlawnmower %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlwmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Color != tc.wantColor ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.1 {
				t.Fatalf("expected positive height, got BoundsMax=%v", doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			// Verify mesh validity directly on built scene.
			built, _, err := mlwmBuildScene(mlwmOptions{
				Preset: tc.name,
				Scale:  1.0,
				Bag:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mlwmBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nPos)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
						n := p.Mesh.Normals[i]
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s non-unit normal at %d: %v (len=%v)", tc.name, p.Material.Name, i, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshLawnmowerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Bag toggle removes fabric_bag material and lowers triangle count.
	_, repWithBag, err := mlwmBuildScene(mlwmOptions{Preset: "push", Scale: 1.0, Bag: true, Seed: 3})
	if err != nil {
		t.Fatalf("with bag: %v", err)
	}
	_, repNoBag, err := mlwmBuildScene(mlwmOptions{Preset: "push", Scale: 1.0, Bag: false, Seed: 3})
	if err != nil {
		t.Fatalf("without bag: %v", err)
	}
	if repNoBag.Triangles >= repWithBag.Triangles {
		t.Fatalf("expected -bag=false to have fewer triangles: noBag=%d withBag=%d", repNoBag.Triangles, repWithBag.Triangles)
	}
	for _, m := range repNoBag.Materials {
		if m == "fabric_bag" {
			t.Fatalf("expected fabric_bag omitted when -bag=false, got %v", repNoBag.Materials)
		}
	}

	// Scale doubles bounding box extents while staying grounded at Y=0.
	_, repScaled, err := mlwmBuildScene(mlwmOptions{Preset: "riding", Scale: 2.0, Bag: true, Seed: 1})
	if err != nil {
		t.Fatalf("scaled: %v", err)
	}
	_, repUnit, err := mlwmBuildScene(mlwmOptions{Preset: "riding", Scale: 1.0, Bag: true, Seed: 1})
	if err != nil {
		t.Fatalf("unit: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled not grounded: %v", repScaled.BoundsMin)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnit.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected height 2x: unit=%v scaled=%v", repUnit.BoundsMax[1], repScaled.BoundsMax[1])
	}

	// Color override applies to all supported colors.
	for _, col := range []string{"red", "green", "yellow", "orange", "blue"} {
		_, rep, err := mlwmBuildScene(mlwmOptions{Preset: "push", Scale: 1.0, Bag: false, Color: col, Seed: 1})
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("color %s: got %q", col, rep.Color)
		}
	}

	// Determinism: identical inputs produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	outDiff := filepath.Join(dir, "detDiff.glb")
	if _, err := mlwmWriteGLB(outA, mlwmOptions{Preset: "push", Scale: 1.0, Bag: true, Color: "yellow", Seed: 42}); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mlwmWriteGLB(outB, mlwmOptions{Preset: "push", Scale: 1.0, Bag: true, Color: "yellow", Seed: 42}); err != nil {
		t.Fatalf("write B: %v", err)
	}
	if _, err := mlwmWriteGLB(outDiff, mlwmOptions{Preset: "push", Scale: 1.0, Bag: true, Color: "yellow", Seed: 99}); err != nil {
		t.Fatalf("write Diff: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesDiff, err := os.ReadFile(outDiff)
	if err != nil {
		t.Fatalf("read Diff: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for same seed")
	}
	if bytes.Equal(bytesA, bytesDiff) {
		t.Fatalf("expected different GLB bytes for different seed")
	}

	// Plain text CLI output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lawnmower",
		"-preset", "electric",
		"-color", "blue",
		"-bag=false",
		"-scale", "1.25",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=electric") ||
		!strings.Contains(stdout.String(), "color=blue") ||
		!strings.Contains(stdout.String(), "bag=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLawnmowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lawnmower"},
		{"gen", "mesh", "lawnmower", "extra.glb", "-out", outPath},
		{"gen", "mesh", "lawnmower", "-preset", "hover", "-out", outPath},
		{"gen", "mesh", "lawnmower", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "lawnmower", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "lawnmower", "-scale", "101", "-out", outPath},
		{"gen", "mesh", "lawnmower", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
