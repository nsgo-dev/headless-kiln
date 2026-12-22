package meshlo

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

func TestMeshLockerAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"school", "gym", "station", "military", "parcel", "horror"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "locker",
				"-preset", preset,
				"-bays", "4",
				"-open-bay", "2",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshlocker %s exit %d: stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var doc mlckrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != preset || doc.Bays != 4 || doc.OpenBay != 2 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 4 {
				t.Fatalf("unexpected doc for %s: %+v", preset, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}
			if preset == "gym" && !doc.Bench {
				t.Fatalf("expected gym preset to include bench")
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s: GLB materials=%d, want %d", preset, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshLockerFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := func(out string) []string {
		return []string{
			"gen", "mesh", "locker",
			"-preset", "school",
			"-scale", "1.25",
			"-bays", "5",
			"-open-bay", "3",
			"-bench=true",
			"-color", "red",
			"-seed", "42",
			"-out", out,
		}
	}

	var stdoutA, stderrA bytes.Buffer
	if code := Run(args(outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (exit %d): %s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), "preset=school") || !strings.Contains(stdoutA.String(), "bench=true") || !strings.Contains(stdoutA.String(), "color=red") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(args(outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (exit %d): %s", code, stderrB.String())
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("meshlocker output is not deterministic across identical runs")
	}

	// Verify all valid color options produce valid meshes.
	for _, col := range []string{"blue", "gray", "red", "green", "olive", "rusted"} {
		outCol := filepath.Join(dir, "col_"+col+".glb")
		var out, errBuf bytes.Buffer
		if code := Run([]string{"gen", "mesh", "locker", "-color", col, "-bays", "2", "-out", outCol}, nil, &out, &errBuf); code != ExitOK {
			t.Fatalf("color %s failed (exit %d): %s", col, code, errBuf.String())
		}
	}
}

func TestMeshLockerOpenBayAndScaleBounds(t *testing.T) {
	closedBuilt, closedRep, err := mlckrBuild(mlckrOptions{
		preset: "school", scale: 1.0, bays: 3, openBay: 0, bench: false, color: "blue", seed: 1,
	})
	if err != nil || closedBuilt == nil {
		t.Fatalf("closed build failed: %v", err)
	}
	openBuilt, openRep, err := mlckrBuild(mlckrOptions{
		preset: "school", scale: 1.0, bays: 3, openBay: 2, bench: false, color: "blue", seed: 1,
	})
	if err != nil || openBuilt == nil {
		t.Fatalf("open build failed: %v", err)
	}
	if openRep.BoundsMax[2] <= closedRep.BoundsMax[2] {
		t.Fatalf("expected open door to extend +Z bounds: closed=%v open=%v", closedRep.BoundsMax, openRep.BoundsMax)
	}

	_, scaledRep, err := mlckrBuild(mlckrOptions{
		preset: "school", scale: 2.0, bays: 3, openBay: 0, bench: false, color: "blue", seed: 1,
	})
	if err != nil {
		t.Fatalf("scaled build failed: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-closedRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height: got %.4f want %.4f", scaledRep.BoundsMax[1], closedRep.BoundsMax[1]*2.0)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded at y=0: min=%v", scaledRep.BoundsMin)
	}
}

func TestMeshLockerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "locker"},
		{"gen", "mesh", "locker", "extra.glb", "-out", outPath},
		{"gen", "mesh", "locker", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "locker", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "locker", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "locker", "-bays", "1", "-out", outPath},
		{"gen", "mesh", "locker", "-bays", "7", "-out", outPath},
		{"gen", "mesh", "locker", "-open-bay", "-1", "-out", outPath},
		{"gen", "mesh", "locker", "-open-bay", "7", "-out", outPath},
		{"gen", "mesh", "locker", "-bays", "3", "-open-bay", "4", "-out", outPath},
		{"gen", "mesh", "locker", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
