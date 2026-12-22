package meshma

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

func TestMeshMaceAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"flanged", "morningstar", "paladin", "maul", "scepter", "club"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mmceOptions{
				Preset:  preset,
				Scale:   1.0,
				Flanges: 6,
				Spikes:  true,
				Stand:   false,
				Finish:  "steel",
				Seed:    7,
			}
			built, rep, err := mmceBuildScene(opts)
			if err != nil {
				t.Fatalf("mmceBuildScene(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 5 {
				t.Fatalf("preset %s without stand: got %d submeshes, want 5", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					mesh := part.Mesh
					if len(mesh.Positions) != len(mesh.Normals) || len(mesh.Positions) != len(mesh.UVs) {
						t.Fatalf("preset %s part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							preset, part.Material.Name, len(mesh.Positions), len(mesh.Normals), len(mesh.UVs))
					}
					if len(mesh.Indices) == 0 || len(mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count: %d", preset, part.Material.Name, len(mesh.Indices))
					}
					vCount := uint32(len(mesh.Positions))
					for i, idx := range mesh.Indices {
						if idx >= vCount {
							t.Fatalf("preset %s part %s index[%d]=%d out of range (%d)", preset, part.Material.Name, i, idx, vCount)
						}
					}
					for i, pos := range mesh.Positions {
						if !mmceIsFinite(float64(pos.X)) || !mmceIsFinite(float64(pos.Y)) || !mmceIsFinite(float64(pos.Z)) {
							t.Fatalf("preset %s part %s non-finite position at %d: %+v", preset, part.Material.Name, i, pos)
						}
					}
					for i, n := range mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mmceIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s non-unit normal at %d: %+v (len=%f)", preset, part.Material.Name, i, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshMaceFlagsAndStandAndFinishes(t *testing.T) {
	finishes := []string{"steel", "darkiron", "gold", "bronze", "weathered"}
	for _, fin := range finishes {
		built, rep, err := mmceBuildScene(mmceOptions{
			Preset:  "paladin",
			Scale:   1.5,
			Flanges: 8,
			Spikes:  false,
			Stand:   true,
			Finish:  fin,
			Seed:    42,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if rep.Submeshes != 6 || len(built.Drawables[0].Parts) != 6 {
			t.Fatalf("finish %s with stand: got %d submeshes, want 6", fin, rep.Submeshes)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("finish %s with stand not grounded: boundsMin=%v", fin, rep.BoundsMin)
		}
	}

	// Verify flange count changes geometry count.
	_, rep4, err := mmceBuildScene(mmceOptions{Preset: "flanged", Scale: 1, Flanges: 4, Spikes: true, Finish: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("flanges=4 failed: %v", err)
	}
	_, rep10, err := mmceBuildScene(mmceOptions{Preset: "flanged", Scale: 1, Flanges: 10, Spikes: true, Finish: "steel", Seed: 1})
	if err != nil {
		t.Fatalf("flanges=10 failed: %v", err)
	}
	if rep10.Triangles <= rep4.Triangles {
		t.Fatalf("expected more triangles with flanges=10 (%d) than flanges=4 (%d)", rep10.Triangles, rep4.Triangles)
	}

	// Verify -spikes=true adds height compared to -spikes=false.
	_, repNoSpike, err := mmceBuildScene(mmceOptions{Preset: "morningstar", Scale: 1, Flanges: 6, Spikes: false, Finish: "darkiron", Seed: 1})
	if err != nil {
		t.Fatalf("spikes=false failed: %v", err)
	}
	_, repSpike, err := mmceBuildScene(mmceOptions{Preset: "morningstar", Scale: 1, Flanges: 6, Spikes: true, Finish: "darkiron", Seed: 1})
	if err != nil {
		t.Fatalf("spikes=true failed: %v", err)
	}
	if repSpike.BoundsMax[1] <= repNoSpike.BoundsMax[1] {
		t.Fatalf("expected spikes=true height (%f) > spikes=false height (%f)", repSpike.BoundsMax[1], repNoSpike.BoundsMax[1])
	}

	// Verify -scale scales height proportionally.
	_, rep1, err := mmceBuildScene(mmceOptions{Preset: "maul", Scale: 1.0, Flanges: 6, Spikes: true, Finish: "steel", Seed: 3})
	if err != nil {
		t.Fatalf("scale=1 failed: %v", err)
	}
	_, rep2, err := mmceBuildScene(mmceOptions{Preset: "maul", Scale: 2.0, Flanges: 6, Spikes: true, Finish: "steel", Seed: 3})
	if err != nil {
		t.Fatalf("scale=2 failed: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-4 {
		t.Fatalf("scale=2 height %f != 2 * scale=1 height %f", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}
}

func TestMeshMaceDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mmceOptions{
		Preset:  "club",
		Scale:   1.1,
		Flanges: 7,
		Spikes:  true,
		Stand:   true,
		Finish:  "weathered",
		Seed:    99,
	}
	if _, err := mmceWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmceWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	opts.Seed = 100
	if _, err := mmceWriteGLB(outC, opts); err != nil {
		t.Fatalf("write C: %v", err)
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
		t.Fatalf("identical options produced non-deterministic GLB output")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshMaceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "flanged.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mace",
		"-preset", "flanged",
		"-finish", "gold",
		"-flanges", "8",
		"-spikes=true",
		"-stand=true",
		"-scale", "1.25",
		"-seed", "11",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmace json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmceResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "flanged" || doc.Finish != "gold" || doc.Flanges != 8 ||
		!doc.Spikes || !doc.Stand || doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scepter without stand.
	outPlain := filepath.Join(dir, "scepter.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mace",
		"-preset", "scepter",
		"-finish", "bronze",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmace scepter exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=scepter") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMaceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mace"},
		{"gen", "mesh", "mace", "extra.glb", "-out", outPath},
		{"gen", "mesh", "mace", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "mace", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "mace", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "mace", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "mace", "-flanges", "3", "-out", outPath},
		{"gen", "mesh", "mace", "-flanges", "11", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
