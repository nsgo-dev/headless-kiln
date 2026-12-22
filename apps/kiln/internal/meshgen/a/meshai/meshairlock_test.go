package meshai

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAirlockAllPresets(t *testing.T) {
	presets := []string{"bulkhead", "iris", "chamber", "vault", "submarine", "breached"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "airlock",
				"-preset", preset,
				"-scale", "1.0",
				"-open", "0.35",
				"-locked=false",
				"-hazard=true",
				"-finish", "titanium",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s: exit %d, stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc malcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s: unmarshal json: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset || !doc.HasEmissive {
				t.Fatalf("preset %s: unexpected doc header: %+v", preset, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
				t.Fatalf("preset %s: expected rich multi-material mesh, got verts=%d tris=%d submeshes=%d",
					preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded on y=0, got boundsMin.y=%v", preset, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 1.5 {
				t.Fatalf("preset %s: expected positive height > 1.5m, got boundsMax.y=%v", preset, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("preset %s: read glb: %v", preset, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("preset %s: gltf.Load failed: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: glb materials=%d, report submeshes=%d", preset, len(g.Materials), doc.Submeshes)
			}

			// Validate scene mesh geometry directly for finite positions, unit normals, and valid indices.
			built, _, err := malcBuildScene(malcOptions{
				preset: preset,
				scale:  1.0,
				open:   0.35,
				locked: false,
				hazard: true,
				finish: "titanium",
				seed:   42,
			})
			if err != nil {
				t.Fatalf("preset %s: build scene: %v", preset, err)
			}
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid counts pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s: attribute length mismatch", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite position at %d", preset, part.Material.Name, i)
						}
						if p.Y < -1e-4 {
							t.Fatalf("preset %s part %s: vertex %d below ground y=%v", preset, part.Material.Name, i, p.Y)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s: non-unit normal at %d len=%v", preset, part.Material.Name, i, l)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %s: index %d out of range %d", preset, part.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshAirlockFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical seed produces byte-for-byte identical GLB, different seed differs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	baseArgs := func(out string, seed string) []string {
		return []string{"gen", "mesh", "airlock", "-preset", "bulkhead", "-open", "0.25", "-seed", seed, "-out", out}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(baseArgs(outA, "17"), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outA) || !strings.Contains(stdout.String(), "preset=bulkhead") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(baseArgs(outB, "17"), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(baseArgs(outC, "99"), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run C failed: %d %s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB for different seeds")
	}

	// -locked toggles status material between green and red.
	_, repOpen, err := malcBuildScene(malcOptions{
		preset: "bulkhead", scale: 1.0, open: 0.0, locked: false, hazard: true, finish: "titanium", seed: 1,
	})
	if err != nil {
		t.Fatalf("build unlocked: %v", err)
	}
	_, repLocked, err := malcBuildScene(malcOptions{
		preset: "bulkhead", scale: 1.0, open: 0.0, locked: true, hazard: true, finish: "titanium", seed: 1,
	})
	if err != nil {
		t.Fatalf("build locked: %v", err)
	}
	if !slices.Contains(repOpen.Materials, "airlock_status_green") {
		t.Fatalf("expected airlock_status_green when unlocked, got %v", repOpen.Materials)
	}
	if !slices.Contains(repLocked.Materials, "airlock_status_red") {
		t.Fatalf("expected airlock_status_red when locked, got %v", repLocked.Materials)
	}

	// -hazard=false omits yellow hazard material and reduces triangle count.
	_, repNoHazard, err := malcBuildScene(malcOptions{
		preset: "bulkhead", scale: 1.0, open: 0.0, locked: false, hazard: false, finish: "titanium", seed: 1,
	})
	if err != nil {
		t.Fatalf("build no hazard: %v", err)
	}
	if slices.Contains(repNoHazard.Materials, "airlock_hazard_yellow") {
		t.Fatalf("expected no airlock_hazard_yellow when -hazard=false, got %v", repNoHazard.Materials)
	}
	if repNoHazard.Triangles >= repOpen.Triangles {
		t.Fatalf("expected -hazard=true to add triangles: with=%d without=%d", repOpen.Triangles, repNoHazard.Triangles)
	}

	// -scale scales bounding box proportionally while keeping y=0 grounded.
	_, repScaled, err := malcBuildScene(malcOptions{
		preset: "vault", scale: 2.0, open: 0.0, locked: false, hazard: true, finish: "industrial", seed: 1,
	})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, repUnit, err := malcBuildScene(malcOptions{
		preset: "vault", scale: 1.0, open: 0.0, locked: false, hazard: true, finish: "industrial", seed: 1,
	})
	if err != nil {
		t.Fatalf("build unit: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnit.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height for scale=2: unit=%v scaled=%v", repUnit.BoundsMax[1], repScaled.BoundsMax[1])
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mesh grounded at y=0, got %v", repScaled.BoundsMin[1])
	}

	// -open shifts bounds on vault door (rolling right) and submarine door (swinging forward).
	_, repVaultOpen, err := malcBuildScene(malcOptions{
		preset: "vault", scale: 1.0, open: 1.0, locked: false, hazard: true, finish: "industrial", seed: 1,
	})
	if err != nil {
		t.Fatalf("build vault open: %v", err)
	}
	if repVaultOpen.BoundsMax[0] <= repUnit.BoundsMax[0]+0.2 {
		t.Fatalf("expected open vault door to extend maxX: closed=%v open=%v", repUnit.BoundsMax[0], repVaultOpen.BoundsMax[0])
	}
	_, repSubClosed, err := malcBuildScene(malcOptions{
		preset: "submarine", scale: 1.0, open: 0.0, locked: false, hazard: true, finish: "olive", seed: 1,
	})
	if err != nil {
		t.Fatalf("build submarine closed: %v", err)
	}
	_, repSubOpen, err := malcBuildScene(malcOptions{
		preset: "submarine", scale: 1.0, open: 1.0, locked: false, hazard: true, finish: "olive", seed: 1,
	})
	if err != nil {
		t.Fatalf("build submarine open: %v", err)
	}
	if repSubOpen.BoundsMax[2] <= repSubClosed.BoundsMax[2]+0.5 {
		t.Fatalf("expected open submarine door to swing forward in +Z: closed=%v open=%v", repSubClosed.BoundsMax[2], repSubOpen.BoundsMax[2])
	}

	// All -finish variants succeed and name materials accordingly.
	for _, finish := range []string{"titanium", "white", "industrial", "olive", "rusted"} {
		_, repFin, err := malcBuildScene(malcOptions{
			preset: "bulkhead", scale: 1.0, open: 0.0, locked: false, hazard: true, finish: finish, seed: 1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if !slices.Contains(repFin.Materials, "airlock_hull_"+finish) {
			t.Fatalf("finish %s: expected material airlock_hull_%s, got %v", finish, finish, repFin.Materials)
		}
	}
}

func TestMeshAirlockUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "airlock"},
		{"gen", "mesh", "airlock", "-out", out, "extra"},
		{"gen", "mesh", "airlock", "-out", out, "-preset", "invalid"},
		{"gen", "mesh", "airlock", "-out", out, "-scale", "0"},
		{"gen", "mesh", "airlock", "-out", out, "-scale", "-1"},
		{"gen", "mesh", "airlock", "-out", out, "-open", "-0.1"},
		{"gen", "mesh", "airlock", "-out", out, "-open", "1.5"},
		{"gen", "mesh", "airlock", "-out", out, "-finish", "chrome"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
