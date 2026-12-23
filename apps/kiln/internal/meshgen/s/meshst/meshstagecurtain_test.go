package meshst

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshStageCurtainStylesAndMeshValidity(t *testing.T) {
	styles := []string{
		mstgcStyleOpera,
		mstgcStyleCinema,
		mstgcStyleVaudeville,
	}

	dir := t.TempDir()
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mstgcOptions{
				Style:  style,
				Width:  8.0,
				Depth:  2.6,
				Height: 5.4,
				Open:   0.45,
				Pleats: 16,
				Lit:    true,
				Seed:   7,
			}
			built, rep, err := mstgcBuild(opts)
			if err != nil {
				t.Fatalf("mstgcBuild(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 || !rep.HasEmissive {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("style %s degenerate bounds on axis %d: min=%v max=%v", style, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts: pos=%d idx=%d", style, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s mismatched vertex attributes", style, p.Material.Name)
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s non-finite position at %d: %v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %s non-unit normal at %d: len=%v", style, p.Material.Name, i, nl)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite UV at %d: %v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s part %s out-of-range index %d >= %d", style, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			if _, err := mstgcWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mstgcWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style %s GLB materials=%d want %d", style, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshStageCurtainOpenLitAndPleatsVariation(t *testing.T) {
	closedBuilt, closedRep, err := mstgcBuild(mstgcOptions{
		Style:  mstgcStyleOpera,
		Width:  8.0,
		Depth:  2.6,
		Height: 5.4,
		Open:   0.0,
		Pleats: 14,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	openBuilt, openRep, err := mstgcBuild(mstgcOptions{
		Style:  mstgcStyleOpera,
		Width:  8.0,
		Depth:  2.6,
		Height: 5.4,
		Open:   0.75,
		Pleats: 14,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	// Parted opera curtains add gold rope tiebacks and bullion tassels.
	if openRep.Triangles <= closedRep.Triangles {
		t.Fatalf("expected tiebacks/tassels to add triangles when open=0.75 vs 0.0: open=%d closed=%d", openRep.Triangles, closedRep.Triangles)
	}

	// Verify center mid-height region clears out when open=0.75 vs open=0.0.
	closedCenterVerts := mstgcCountCenterCurtainVerts(closedBuilt)
	openCenterVerts := mstgcCountCenterCurtainVerts(openBuilt)
	if closedCenterVerts == 0 {
		t.Fatalf("expected closed curtain vertices near x=0 at mid-height")
	}
	if openCenterVerts >= closedCenterVerts {
		t.Fatalf("expected fewer curtain vertices near center when open=0.75: open=%d closed=%d", openCenterVerts, closedCenterVerts)
	}

	// Lit vs unlit emissive check.
	unlitBuilt, unlitRep, err := mstgcBuild(mstgcOptions{
		Style:  mstgcStyleCinema,
		Width:  8.0,
		Depth:  2.6,
		Height: 5.4,
		Open:   0.45,
		Pleats: 14,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.Lit || unlitRep.HasEmissive {
		t.Fatalf("expected Lit=false and HasEmissive=false when -lit=false, got %+v", unlitRep)
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive on %s when lit=false, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Pleat count variation.
	_, lowRep, err := mstgcBuild(mstgcOptions{
		Style:  mstgcStyleVaudeville,
		Width:  8.0,
		Depth:  2.6,
		Height: 5.4,
		Open:   0.3,
		Pleats: 6,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("low pleat build: %v", err)
	}
	_, highRep, err := mstgcBuild(mstgcOptions{
		Style:  mstgcStyleVaudeville,
		Width:  8.0,
		Depth:  2.6,
		Height: 5.4,
		Open:   0.3,
		Pleats: 24,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("high pleat build: %v", err)
	}
	if highRep.Triangles <= lowRep.Triangles {
		t.Fatalf("expected more triangles with 24 pleats vs 6 pleats: high=%d low=%d", highRep.Triangles, lowRep.Triangles)
	}
}

func mstgcCountCenterCurtainVerts(built *scenemodel.Built) int {
	count := 0
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name != "curtain_velvet" {
				continue
			}
			for _, v := range p.Mesh.Positions {
				if math.Abs(float64(v.X)) < 0.6 && v.Y > 1.2 && v.Y < 3.2 {
					count++
				}
			}
		}
	}
	return count
}

func TestMeshStageCurtainDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mstgcOptions{
		Style:  mstgcStyleOpera,
		Width:  9.0,
		Depth:  3.0,
		Height: 6.0,
		Open:   0.55,
		Pleats: 20,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mstgcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mstgcWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("non-deterministic GLB output for identical options and seed")
	}
}

func TestMeshStageCurtainCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOpera := filepath.Join(dir, "opera.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stagecurtain",
		"-style", "opera",
		"-width", "8.5",
		"-depth", "2.8",
		"-height", "5.6",
		"-open", "0.5",
		"-pleats", "16",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outOpera,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stagecurtain opera exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstgcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOpera ||
		doc.Style != "opera" || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("opera not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOpera)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("GLB materials=%d want %d", len(g.Materials), doc.Submeshes)
	}

	// Plain text run for cinema style with -lit=false.
	outCinema := filepath.Join(dir, "cinema.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "stagecurtain",
		"-style", "cinema",
		"-open", "0.25",
		"-lit=false",
		"-o", outCinema,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stagecurtain cinema exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCinema) || !strings.Contains(stdout.String(), "style=cinema") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStageCurtainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stagecurtain"},
		{"gen", "mesh", "stagecurtain", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-width", "50", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-open", "1.2", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-pleats", "2", "-o", outPath},
		{"gen", "mesh", "stagecurtain", "-pleats", "64", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
