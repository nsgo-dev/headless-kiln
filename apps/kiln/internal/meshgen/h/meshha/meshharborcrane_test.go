package meshha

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

func TestMeshHarborCraneAllPresetsValidAndGrounded(t *testing.T) {
	presets := []string{"gantry", "rtg", "jib", "wooden", "derrick", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mhbcBuildScene(mhbcOptions{
				Preset:    preset,
				Scale:     1.0,
				Container: true,
				Trolley:   0.5,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mhbcBuildScene(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty mesh: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("%s: expected >= 6 material submeshes with container, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded mesh on y=0, boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 5.0 {
				t.Fatalf("%s: expected tall harbor crane structure, boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", preset, part.Material.Name)
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
							preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s index count %d not divisible by 3", preset, part.Material.Name, len(m.Indices))
					}
					for i, p := range m.Positions {
						if !mhbcIsFinite(float64(p.X)) || !mhbcIsFinite(float64(p.Y)) || !mhbcIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite position %v", preset, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mhbcIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", preset, part.Material.Name, i, n, nl)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index %d out of range (%d >= %d)", preset, part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshHarborCraneFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "gantry_a.glb")
	outB := filepath.Join(dir, "gantry_b.glb")
	opts := mhbcOptions{
		Preset:    "gantry",
		Scale:     1.25,
		Container: true,
		Trolley:   0.65,
		Color:     "blue",
		Seed:      1337,
	}
	if _, err := mhbcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhbcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Scale doubles height proportionally.
	_, rep1, err := mhbcBuildScene(mhbcOptions{Preset: "rtg", Scale: 1.0, Container: true, Trolley: 0.5, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, rep2, err := mhbcBuildScene(mhbcOptions{Preset: "rtg", Scale: 2.0, Container: true, Trolley: 0.5, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scale 2 height %.3f, got %.3f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Container toggle omits crane_cargo submesh and reduces triangle count.
	_, repNoCont, err := mhbcBuildScene(mhbcOptions{Preset: "gantry", Scale: 1.0, Container: false, Trolley: 0.5, Seed: 1})
	if err != nil {
		t.Fatalf("no container: %v", err)
	}
	_, repWithCont, err := mhbcBuildScene(mhbcOptions{Preset: "gantry", Scale: 1.0, Container: true, Trolley: 0.5, Seed: 1})
	if err != nil {
		t.Fatalf("with container: %v", err)
	}
	if repNoCont.Triangles >= repWithCont.Triangles {
		t.Fatalf("expected fewer triangles without container: no=%d with=%d", repNoCont.Triangles, repWithCont.Triangles)
	}
	for _, m := range repNoCont.Materials {
		if m == "crane_cargo" {
			t.Fatalf("did not expect crane_cargo material when container=false")
		}
	}

	// Boom angle changes jib height on luffing jib preset.
	_, repLow, err := mhbcBuildScene(mhbcOptions{Preset: "jib", Scale: 1.0, Container: true, BoomAngle: 25, Seed: 1})
	if err != nil {
		t.Fatalf("boom low: %v", err)
	}
	_, repHigh, err := mhbcBuildScene(mhbcOptions{Preset: "jib", Scale: 1.0, Container: true, BoomAngle: 65, Seed: 1})
	if err != nil {
		t.Fatalf("boom high: %v", err)
	}
	if repHigh.BoundsMax[1] <= repLow.BoundsMax[1]+1.0 {
		t.Fatalf("expected boom-angle 65 to raise jib tip: low=%.2f high=%.2f", repLow.BoundsMax[1], repHigh.BoundsMax[1])
	}

	// All color themes build cleanly.
	for _, col := range []string{"red", "blue", "yellow", "green", "rusted", "scifi"} {
		_, repCol, err := mhbcBuildScene(mhbcOptions{Preset: "derrick", Scale: 1.0, Container: true, BoomAngle: 37.6, Color: col, Seed: 3})
		if err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
		if repCol.Color != col {
			t.Fatalf("expected color %s, got %s", col, repCol.Color)
		}
	}
}

func TestMeshHarborCraneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGantry := filepath.Join(dir, "sts_gantry.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "harborcrane",
		"-preset", "gantry",
		"-scale", "1.1",
		"-container=true",
		"-trolley", "0.7",
		"-color", "red",
		"-seed", "9",
		"-json",
		"-o", outGantry,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harborcrane gantry exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhbcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGantry ||
		doc.Preset != "gantry" || doc.Color != "red" || !doc.Container ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded crane, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outGantry)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >= 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scifi preset without container.
	outScifi := filepath.Join(dir, "scifi_crane.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "harborcrane",
		"-preset", "scifi",
		"-container=false",
		"-o", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harborcrane scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScifi) ||
		!strings.Contains(stdout.String(), "preset=scifi") ||
		!strings.Contains(stdout.String(), "container=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHarborCraneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "harborcrane"},
		{"gen", "mesh", "harborcrane", "extra.glb", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-scale", "-1.5", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-trolley", "-0.1", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-trolley", "1.2", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-boom-angle", "40", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "jib", "-boom-angle", "0.7", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "jib", "-boom-angle", "70", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "derrick", "-trolley", "0.5", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-color", "magenta", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
