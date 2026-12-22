package meshgr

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

func TestMeshGrenadePresetsAndValidity(t *testing.T) {
	presets := []string{"pineapple", "frag", "smoke", "flashbang", "stick", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mgrnBuild(mgrnOptions{
				Preset: preset,
				Scale:  1.0,
				Count:  1,
				Pin:    true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mgrnBuild(%s) error: %v", preset, err)
			}
			if rep.Preset != preset || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s invalid vertical bounds: min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s has invalid mesh counts: pos=%d idx=%d", preset, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %s attribute length mismatch", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if !mgrnIsFinite(float64(p.X)) || !mgrnIsFinite(float64(p.Y)) || !mgrnIsFinite(float64(p.Z)) {
							t.Fatalf("preset %s part %s vertex %d non-finite: %v", preset, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s normal %d not unit length: %v (len=%f)", preset, part.Material.Name, i, n, l)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("preset %s part %s index %d out of range: %d >= %d", preset, part.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshGrenadeFlagsAndDeterminism(t *testing.T) {
	// Pin flag toggles pull ring geometry.
	_, withPin, err := mgrnBuild(mgrnOptions{Preset: "pineapple", Scale: 1, Count: 1, Pin: true, Seed: 1})
	if err != nil {
		t.Fatalf("withPin: %v", err)
	}
	_, withoutPin, err := mgrnBuild(mgrnOptions{Preset: "pineapple", Scale: 1, Count: 1, Pin: false, Seed: 1})
	if err != nil {
		t.Fatalf("withoutPin: %v", err)
	}
	if withoutPin.Triangles >= withPin.Triangles {
		t.Fatalf("expected -pin=false (%d tris) < -pin=true (%d tris)", withoutPin.Triangles, withPin.Triangles)
	}

	// Scale doubles height.
	_, scaled, err := mgrnBuild(mgrnOptions{Preset: "frag", Scale: 2.0, Count: 1, Pin: true, Seed: 1})
	if err != nil {
		t.Fatalf("scaled: %v", err)
	}
	_, unscaled, err := mgrnBuild(mgrnOptions{Preset: "frag", Scale: 1.0, Count: 1, Pin: true, Seed: 1})
	if err != nil {
		t.Fatalf("unscaled: %v", err)
	}
	if math.Abs(scaled.BoundsMax[1]-unscaled.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("scale=2 height mismatch: got %.5f, want %.5f", scaled.BoundsMax[1], unscaled.BoundsMax[1]*2.0)
	}

	// Crate and multi-count cluster.
	_, cluster, err := mgrnBuild(mgrnOptions{Preset: "smoke", Scale: 1.0, Count: 4, Crate: false, Pin: true, Seed: 7})
	if err != nil {
		t.Fatalf("cluster: %v", err)
	}
	_, crated, err := mgrnBuild(mgrnOptions{Preset: "smoke", Scale: 1.0, Count: 4, Crate: true, Pin: true, Seed: 7})
	if err != nil {
		t.Fatalf("crated: %v", err)
	}
	if crated.Triangles <= cluster.Triangles || crated.Submeshes <= cluster.Submeshes {
		t.Fatalf("expected crate to add geometry and materials: cluster=%+v crated=%+v", cluster, crated)
	}
	if math.Abs(crated.BoundsMin[1]) > 1e-6 {
		t.Fatalf("crated mesh not grounded at y=0: boundsMin=%v", crated.BoundsMin)
	}

	// All finishes succeed.
	for _, finish := range []string{"olive", "tan", "black", "smoke", "scifi"} {
		_, rep, err := mgrnBuild(mgrnOptions{Preset: "pineapple", Finish: finish, Scale: 1, Count: 2, Pin: true, Seed: 3})
		if err != nil {
			t.Fatalf("finish %s failed: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("finish mismatch: got %q, want %q", rep.Finish, finish)
		}
	}

	// Byte-for-byte determinism.
	dir := t.TempDir()
	outA := filepath.Join(dir, "det-a.glb")
	outB := filepath.Join(dir, "det-b.glb")
	opts := mgrnOptions{Preset: "scifi", Finish: "scifi", Scale: 1.25, Count: 6, Crate: true, Pin: true, Seed: 42}
	if _, err := mgrnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mgrnWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshGrenadeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi-crate.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "grenade",
		"-preset", "scifi",
		"-finish", "scifi",
		"-scale", "1.5",
		"-count", "4",
		"-crate",
		"-pin=true",
		"-seed", "9",
		"-json",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgrenade scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Preset != "scifi" || doc.Finish != "scifi" || doc.Count != 4 ||
		!doc.Crate || !doc.Pin || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for stick grenade.
	outStick := filepath.Join(dir, "stick.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "grenade",
		"-preset", "stick",
		"-count", "2",
		"-out", outStick,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgrenade stick exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStick) || !strings.Contains(stdout.String(), "preset=stick") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGrenadeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "grenade"},
		{"gen", "mesh", "grenade", "extra.glb", "-out", outPath},
		{"gen", "mesh", "grenade", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "grenade", "-finish", "chrome", "-out", outPath},
		{"gen", "mesh", "grenade", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "grenade", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "grenade", "-count", "0", "-out", outPath},
		{"gen", "mesh", "grenade", "-count", "7", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
