package meshto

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

func TestMeshTorpedoPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name           string
		wantMinSubmesh int
	}{
		{"ww2", 4},
		{"modern", 4},
		{"rack", 4},
		{"launcher", 4},
		{"mini", 4},
		{"photon", 5},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mtpdBuildScene(mtpdOptions{
				preset: tc.name,
				scale:  1.0,
				cradle: true,
				fins:   4,
				finish: "",
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mtpdBuildScene(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected non-empty mesh, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("%s: expected at least %d submeshes, got %d", tc.name, tc.wantMinSubmesh, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded on y=0, got boundsMin[1]=%v", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("%s: invalid Y bounds [%v, %v]", tc.name, rep.BoundsMin[1], rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %q: mismatched attribute lengths pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %q: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %q: index %d out of range (%d)", tc.name, p.Material.Name, idx, nPos)
						}
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %q: non-finite position at %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("%s part %q: non-unit normal at %d: %+v (len=%v)", tc.name, p.Material.Name, i, n, mag)
						}
					}
				}
			}
		})
	}
}

func TestMeshTorpedoOptionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mtpdOptions{
		preset: "ww2",
		scale:  1.25,
		cradle: true,
		fins:   6,
		finish: "brass",
		seed:   42,
	}
	if _, err := mtpdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtpdWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// Cradle toggle changes triangle count and stays grounded on y=0.
	_, repWithCradle, err := mtpdBuildScene(mtpdOptions{preset: "ww2", scale: 1, cradle: true, fins: 4, seed: 1})
	if err != nil {
		t.Fatalf("with cradle: %v", err)
	}
	_, repNoCradle, err := mtpdBuildScene(mtpdOptions{preset: "ww2", scale: 1, cradle: false, fins: 4, seed: 1})
	if err != nil {
		t.Fatalf("without cradle: %v", err)
	}
	if repWithCradle.Triangles <= repNoCradle.Triangles {
		t.Fatalf("expected cradle to add triangles: with=%d without=%d", repWithCradle.Triangles, repNoCradle.Triangles)
	}
	if math.Abs(repNoCradle.BoundsMin[1]) > 1e-4 {
		t.Fatalf("no-cradle torpedo not grounded on y=0: %v", repNoCradle.BoundsMin[1])
	}

	// 6 fins vs 4 fins adds triangles.
	_, rep6Fins, err := mtpdBuildScene(mtpdOptions{preset: "modern", scale: 1, cradle: false, fins: 6, seed: 1})
	if err != nil {
		t.Fatalf("6 fins: %v", err)
	}
	_, rep4Fins, err := mtpdBuildScene(mtpdOptions{preset: "modern", scale: 1, cradle: false, fins: 4, seed: 1})
	if err != nil {
		t.Fatalf("4 fins: %v", err)
	}
	if rep6Fins.Triangles <= rep4Fins.Triangles {
		t.Fatalf("expected 6 fins to have more triangles than 4 fins: 6=%d 4=%d", rep6Fins.Triangles, rep4Fins.Triangles)
	}

	// Scale scales bounding box proportionally.
	_, repDouble, err := mtpdBuildScene(mtpdOptions{preset: "mini", scale: 2.0, cradle: true, fins: 4, seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	_, repSingle, err := mtpdBuildScene(mtpdOptions{preset: "mini", scale: 1.0, cradle: true, fins: 4, seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	ratio := repDouble.BoundsMax[1] / repSingle.BoundsMax[1]
	if math.Abs(ratio-2.0) > 1e-3 {
		t.Fatalf("expected scale 2.0 to double height, got ratio=%v", ratio)
	}

	// Every finish value builds cleanly.
	for _, fin := range []string{"naval", "olive", "black", "brass", "scifi"} {
		_, rep, err := mtpdBuildScene(mtpdOptions{preset: "ww2", scale: 1, cradle: true, fins: 4, finish: fin, seed: 3})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if rep.Finish != fin {
			t.Fatalf("finish %s: report got %q", fin, rep.Finish)
		}
	}
}

func TestMeshTorpedoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPhoton := filepath.Join(dir, "photon.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "torpedo",
		"-preset", "photon",
		"-scale", "1.5",
		"-cradle=true",
		"-fins", "6",
		"-finish", "scifi",
		"-seed", "99",
		"-json",
		"-out", outPhoton,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtorpedo photon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtpdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPhoton ||
		doc.Preset != "photon" || doc.Finish != "scifi" || doc.Fins != 6 ||
		!doc.Cradle || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPhoton)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in photon GLB, got %d", len(g.Materials))
	}

	// Plain text run for triple-tube deck launcher.
	outLauncher := filepath.Join(dir, "launcher.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "torpedo",
		"-preset", "launcher",
		"-finish", "naval",
		"-out", outLauncher,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtorpedo launcher exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLauncher) || !strings.Contains(stdout.String(), "preset=launcher") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	launcherBytes, err := os.ReadFile(outLauncher)
	if err != nil {
		t.Fatalf("read launcher glb: %v", err)
	}
	if _, err := gltf.Load(launcherBytes, nil); err != nil {
		t.Fatalf("gltf.Load launcher failed: %v", err)
	}
}

func TestMeshTorpedoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "torpedo"},
		{"gen", "mesh", "torpedo", "extra.glb", "-out", outPath},
		{"gen", "mesh", "torpedo", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "torpedo", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "torpedo", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "torpedo", "-fins", "3", "-out", outPath},
		{"gen", "mesh", "torpedo", "-fins", "8", "-out", outPath},
		{"gen", "mesh", "torpedo", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
