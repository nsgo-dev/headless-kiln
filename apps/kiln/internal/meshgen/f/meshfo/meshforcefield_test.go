package meshfo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshForceFieldAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"gate", "cover", "lasergrid"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mffdOptions{
				Style:  style,
				Active: true,
				Seed:   42,
			}
			built, rep, err := mffdBuildForceField(opts)
			if err != nil {
				t.Fatalf("mffdBuildForceField(%s): %v", style, err)
			}
			if rep.Style != style || !rep.Active || !rep.HasEmissive {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 6 {
				t.Fatalf("style %s produced insufficient geometry: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.9 {
				t.Fatalf("style %s height too small: boundsMax=%v", style, rep.BoundsMax)
			}

			foundTranslucent := false
			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					if part.Material.AlphaMode == render3d.AlphaBlend && part.Material.DoubleSided {
						foundTranslucent = true
					}
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid counts pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, pi)
					}
					for vi, p := range m.Positions {
						if !mffdIsFinite(float64(p.X)) || !mffdIsFinite(float64(p.Y)) || !mffdIsFinite(float64(p.Z)) {
							t.Fatalf("style %s part %d vertex %d non-finite: %+v", style, pi, vi, p)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mffdIsFinite(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("style %s part %d normal %d not unit: %+v (len=%v)", style, pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if !mffdIsFinite(float64(uv.X)) || !mffdIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %d uv %d non-finite: %+v", style, pi, vi, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for ii, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index[%d]=%d out of range [0,%d)", style, pi, ii, idx, nVerts)
						}
					}
				}
			}
			if !foundTranslucent {
				t.Fatalf("style %s active=true missing translucent double-sided energy field material", style)
			}

			// Verify inactive mode omits energy field and energy core submeshes.
			offOpts := opts
			offOpts.Active = false
			_, offRep, err := mffdBuildForceField(offOpts)
			if err != nil {
				t.Fatalf("mffdBuildForceField(%s, active=false): %v", style, err)
			}
			if offRep.Submeshes >= rep.Submeshes {
				t.Fatalf("style %s inactive submeshes=%d should be < active submeshes=%d", style, offRep.Submeshes, rep.Submeshes)
			}
		})
	}
}

func TestMeshForceFieldDeterminismAndSeed(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	baseOpts := mffdOptions{
		Style:  "gate",
		Width:  3.4,
		Height: 2.8,
		Depth:  0.7,
		Active: true,
		Seed:   77,
	}
	if _, err := mffdWriteGLB(outA, baseOpts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mffdWriteGLB(outB, baseOpts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	diffOpts := baseOpts
	diffOpts.Seed = 78
	if _, err := mffdWriteGLB(outC, diffOpts); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("gen mesh forcefield output is not deterministic for identical options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to change geometry micro-detail")
	}
}

func TestMeshForceFieldCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGate := filepath.Join(dir, "gate.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "forcefield",
		"-style", "gate",
		"-width", "3.6",
		"-height", "2.9",
		"-depth", "0.72",
		"-active",
		"-energy-color", "#00e5ff",
		"-frame-color", "#303844",
		"-seed", "11",
		"-json",
		"-o", outGate,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh forcefield gate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mffdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGate ||
		doc.Style != "gate" || !doc.Active || !doc.HasEmissive ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outGate)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for lasergrid.
	outLaser := filepath.Join(dir, "lasergrid.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "forcefield",
		"-style", "lasergrid",
		"-o", outLaser,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh forcefield lasergrid exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outLaser) || !strings.Contains(outText, "style=lasergrid") || !strings.Contains(outText, "active=true") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}

	// Plain text run for cover with -active=false.
	outCover := filepath.Join(dir, "cover.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "forcefield",
		"-style", "cover",
		"-active=false",
		"-o", outCover,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh forcefield cover exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=cover") || !strings.Contains(stdout.String(), "active=false") {
		t.Fatalf("unexpected cover stdout: %q", stdout.String())
	}
}

func TestMeshForceFieldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "forcefield"},
		{"gen", "mesh", "forcefield", "extra.glb", "-o", outPath},
		{"gen", "mesh", "forcefield", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "forcefield", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "forcefield", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "forcefield", "-depth", "-0.2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in builder layer (ExitFailed).
	for _, bad := range [][]string{
		{"gen", "mesh", "forcefield", "-energy-color", "not-hex", "-o", outPath},
		{"gen", "mesh", "forcefield", "-frame-color", "#12345", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(bad, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", bad, code, ExitFailed, stderr.String())
		}
	}
}
