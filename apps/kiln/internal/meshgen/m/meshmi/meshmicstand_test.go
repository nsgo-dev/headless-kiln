package meshmi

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

func TestMeshMicStandPresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		mmcsPresetVintage,
		mmcsPresetBoom,
		mmcsPresetStudio,
		mmcsPresetBroadcast,
		mmcsPresetOverhead,
		mmcsPresetBoxing,
	}

	heights := make(map[string]float64, len(presets))
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mmcsBuild(mmcsOptions{
				Preset:    preset,
				Scale:     1.0,
				PopFilter: false,
				Cable:     true,
				Finish:    mmcsFinishChrome,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mmcsBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 5 {
				t.Fatalf("expected at least 5 materials (including XLR cable) for %s, got %v", preset, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height for %s, got min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}
			heights[preset] = rep.BoundsMax[1] - rep.BoundsMin[1]

			// Verify every part has valid indices and finite coordinates/normals/UVs.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, preset, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", preset, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, preset, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", preset, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						if math.IsNaN(float64(n.X)) || math.IsInf(float64(n.X), 0) ||
							math.IsNaN(float64(n.Y)) || math.IsInf(float64(n.Y), 0) ||
							math.IsNaN(float64(n.Z)) || math.IsInf(float64(n.Z), 0) {
							t.Fatalf("non-finite normal in %s/%s: %+v", preset, p.Material.Name, n)
						}
					}
				}
			}
		})
	}

	// Overhead stand should be taller than vintage floor stand and desk-mounted broadcast arm.
	if !(heights[mmcsPresetOverhead] > heights[mmcsPresetVintage] && heights[mmcsPresetVintage] > heights[mmcsPresetBroadcast]) {
		t.Fatalf("expected overhead > vintage > broadcast height, got %+v", heights)
	}
}

func TestMeshMicStandFlagsAndFinishes(t *testing.T) {
	// -popfilter adds gooseneck & circular mesh screen material on vintage stand.
	_, repNoPop, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetVintage, Scale: 1.0, PopFilter: false, Cable: true, Finish: mmcsFinishChrome, Seed: 1,
	})
	if err != nil {
		t.Fatalf("no popfilter: %v", err)
	}
	_, repWithPop, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetVintage, Scale: 1.0, PopFilter: true, Cable: true, Finish: mmcsFinishChrome, Seed: 1,
	})
	if err != nil {
		t.Fatalf("with popfilter: %v", err)
	}
	if repWithPop.Vertices <= repNoPop.Vertices || len(repWithPop.Materials) <= len(repNoPop.Materials) {
		t.Fatalf("expected -popfilter=true to add geometry and shield material: with=%+v without=%+v", repWithPop, repNoPop)
	}

	// -cable=false removes XLR cable geometry and material.
	_, repNoCable, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetBoom, Scale: 1.0, PopFilter: false, Cable: false, Finish: mmcsFinishBlack, Seed: 2,
	})
	if err != nil {
		t.Fatalf("no cable: %v", err)
	}
	_, repWithCable, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetBoom, Scale: 1.0, PopFilter: false, Cable: true, Finish: mmcsFinishBlack, Seed: 2,
	})
	if err != nil {
		t.Fatalf("with cable: %v", err)
	}
	if repWithCable.Vertices <= repNoCable.Vertices || len(repWithCable.Materials) <= len(repNoCable.Materials) {
		t.Fatalf("expected -cable=true to add geometry and cable material: with=%+v without=%+v", repWithCable, repNoCable)
	}

	// Studio preset includes all 6 materials with cable enabled (includes curved acoustic reflection shield).
	_, repStudio, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetStudio, Scale: 1.0, PopFilter: true, Cable: true, Finish: mmcsFinishGold, Seed: 3,
	})
	if err != nil {
		t.Fatalf("studio: %v", err)
	}
	if len(repStudio.Materials) != 6 {
		t.Fatalf("expected 6 materials for studio preset, got %v", repStudio.Materials)
	}

	// Scale factor scales bounding height linearly while staying grounded at y=0.
	_, rep1x, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetVintage, Scale: 1.0, PopFilter: false, Cable: false, Finish: mmcsFinishChrome, Seed: 5,
	})
	if err != nil {
		t.Fatalf("scale 1x: %v", err)
	}
	_, rep2x, err := mmcsBuild(mmcsOptions{
		Preset: mmcsPresetVintage, Scale: 2.0, PopFilter: false, Cable: false, Finish: mmcsFinishChrome, Seed: 5,
	})
	if err != nil {
		t.Fatalf("scale 2x: %v", err)
	}
	h1 := rep1x.BoundsMax[1] - rep1x.BoundsMin[1]
	h2 := rep2x.BoundsMax[1] - rep2x.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-4 {
		t.Fatalf("expected 2x scale height %.5f, got %.5f", 2.0*h1, h2)
	}
	if math.Abs(rep2x.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected scaled prop grounded at y=0, got %v", rep2x.BoundsMin)
	}

	// All 5 finishes produce distinct tube metal base colors.
	finishes := []string{mmcsFinishChrome, mmcsFinishBlack, mmcsFinishGold, mmcsFinishBrass, mmcsFinishRetro}
	seen := make(map[[3]int]string)
	for _, f := range finishes {
		built, _, err := mmcsBuild(mmcsOptions{
			Preset: mmcsPresetVintage, Scale: 1.0, PopFilter: false, Cable: false, Finish: f, Seed: 1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", f, err)
		}
		col := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
		if prev, dup := seen[key]; dup {
			t.Fatalf("finish %s duplicated tube color of %s", f, prev)
		}
		seen[key] = f
	}
}

func TestMeshMicStandDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mmcsOptions{
		Preset:    mmcsPresetStudio,
		Scale:     1.15,
		PopFilter: true,
		Cable:     true,
		Finish:    mmcsFinishBrass,
		Seed:      99,
	}
	if _, err := mmcsWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmcsWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}
}

func TestMeshMicStandCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "studio_micstand.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "micstand",
		"-preset", "studio",
		"-scale", "1.0",
		"-popfilter=true",
		"-cable=true",
		"-finish", "gold",
		"-seed", "7",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmicstand exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmcsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "studio" || doc.Finish != "gold" ||
		!doc.PopFilter || !doc.Cable || doc.Seed != 7 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 6 ||
		math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text run with broadcast preset and -cable=false.
	outPlain := filepath.Join(dir, "broadcast.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "micstand",
		"-preset", "broadcast",
		"-popfilter=false",
		"-cable=false",
		"-finish", "black",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmicstand broadcast exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=broadcast") ||
		!strings.Contains(stdout.String(), "finish=black") ||
		!strings.Contains(stdout.String(), "cable=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMicStandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "micstand"}},
		{"extra positional arg", []string{"gen", "mesh", "micstand", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "micstand", "-preset", "megaphone", "-out", out}},
		{"bad finish", []string{"gen", "mesh", "micstand", "-finish", "neon", "-out", out}},
		{"scale zero", []string{"gen", "mesh", "micstand", "-scale", "0", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "micstand", "-scale", "50", "-out", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage for %s, got %d (stderr=%s)", tc.name, code, stderr.String())
			}
		})
	}
}
