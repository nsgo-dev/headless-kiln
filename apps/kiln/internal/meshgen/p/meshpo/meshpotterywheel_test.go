package meshpo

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

func TestMeshPotteryWheelPresetsAndValidity(t *testing.T) {
	presets := []string{"studio", "kickwheel", "japanese", "workshop", "tabletop", "ancient"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mptwOptions{
				Preset: preset,
				Scale:  1.0,
				Vessel: "vase",
				Stool:  true,
				Finish: "studio",
				Seed:   42,
			}
			built, rep, err := mptwBuild(opts)
			if err != nil {
				t.Fatalf("mptwBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("preset %s: unexpected counts: verts=%d tris=%d submeshes=%d",
					preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded BoundsMin.Y=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("preset %s: expected positive height, got BoundsMax=%v", preset, rep.BoundsMax)
			}

			// Verify mesh integrity: finite positions/normals, valid indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
							preset, p.MeshID, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("preset %s part %d: bad index count %d", preset, p.MeshID, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %d: non-finite vertex %v", preset, p.MeshID, pos)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %d: out-of-range index %d >= %d", preset, p.MeshID, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshPotteryWheelVesselsFinishesAndFlags(t *testing.T) {
	vessels := []string{"vase", "bowl", "amphora", "teapot", "none"}
	triByVessel := make(map[string]int, len(vessels))
	for _, v := range vessels {
		_, rep, err := mptwBuild(mptwOptions{
			Preset: "studio",
			Scale:  1.0,
			Vessel: v,
			Stool:  true,
			Finish: "studio",
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("vessel %s: %v", v, err)
		}
		triByVessel[v] = rep.Triangles
	}
	if triByVessel["none"] >= triByVessel["vase"] || triByVessel["amphora"] <= triByVessel["bowl"] {
		t.Fatalf("unexpected vessel triangle counts: %+v", triByVessel)
	}

	// Verify -stool=false reduces geometry compared to -stool=true.
	_, withStool, err := mptwBuild(mptwOptions{
		Preset: "studio", Scale: 1.0, Vessel: "vase", Stool: true, Finish: "studio", Seed: 1,
	})
	if err != nil {
		t.Fatalf("with stool: %v", err)
	}
	_, noStool, err := mptwBuild(mptwOptions{
		Preset: "studio", Scale: 1.0, Vessel: "vase", Stool: false, Finish: "studio", Seed: 1,
	})
	if err != nil {
		t.Fatalf("without stool: %v", err)
	}
	if noStool.Triangles >= withStool.Triangles {
		t.Fatalf("expected -stool=false (%d tris) < -stool=true (%d tris)", noStool.Triangles, withStool.Triangles)
	}

	// Verify -scale scales bounds uniformly.
	_, scaled, err := mptwBuild(mptwOptions{
		Preset: "studio", Scale: 2.0, Vessel: "vase", Stool: true, Finish: "studio", Seed: 1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaled.BoundsMax[1]-withStool.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", withStool.BoundsMax[1]*2.0, scaled.BoundsMax[1])
	}

	// Verify all finishes produce distinct or valid materials.
	finishes := []string{"studio", "oak", "cedar", "stone", "weathered"}
	for _, fin := range finishes {
		built, _, err := mptwBuild(mptwOptions{
			Preset: "studio", Scale: 1.0, Vessel: "vase", Stool: false, Finish: fin, Seed: 1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", fin, err)
		}
		if len(built.Drawables) == 0 || len(built.Drawables[0].Parts) == 0 {
			t.Fatalf("finish %s: empty drawable", fin)
		}
	}
}

func TestMeshPotteryWheelDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mptwOptions{
		Preset: "workshop",
		Scale:  1.0,
		Vessel: "amphora",
		Stool:  true,
		Finish: "oak",
		Seed:   12345,
	}
	if _, err := mptwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mptwWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes differing", len(bytesA), len(bytesB))
	}
}

func TestMeshPotteryWheelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWorkshop := filepath.Join(dir, "workshop.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "potterywheel",
		"-preset", "workshop",
		"-scale", "1.25",
		"-vessel", "teapot",
		"-stool=true",
		"-finish", "cedar",
		"-seed", "9",
		"-json",
		"-out", outWorkshop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpotterywheel workshop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mptwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWorkshop ||
		doc.Preset != "workshop" || doc.Vessel != "teapot" || doc.Finish != "cedar" ||
		!doc.Stool || doc.Seed != 9 || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWorkshop)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for ancient preset.
	outAncient := filepath.Join(dir, "ancient.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "potterywheel",
		"-preset", "ancient",
		"-vessel", "amphora",
		"-finish", "stone",
		"-out", outAncient,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpotterywheel ancient exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAncient) || !strings.Contains(stdout.String(), "preset=ancient") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPotteryWheelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "potterywheel"},
		{"gen", "mesh", "potterywheel", "extra.glb", "-out", outPath},
		{"gen", "mesh", "potterywheel", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "potterywheel", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "potterywheel", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "potterywheel", "-vessel", "mug", "-out", outPath},
		{"gen", "mesh", "potterywheel", "-finish", "marble", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
