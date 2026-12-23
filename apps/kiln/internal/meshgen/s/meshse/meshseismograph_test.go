package meshse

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

func TestMeshSeismographAllStylesAndValidity(t *testing.T) {
	styles := []string{"vintage", "cased", "field"}
	dir := t.TempDir()

	for i, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := msmghOptions{
				Style:  style,
				Tremor: 0.25 + 0.30*float64(i),
				Lit:    true,
				Seed:   int64(10 + i),
			}
			built, rep, err := msmghBuild(opts)
			if err != nil {
				t.Fatalf("style=%s: msmghBuild failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 || !rep.HasEmissive {
				t.Fatalf("style=%s: unexpected report counts verts=%d tris=%d submeshes=%d emissive=%v",
					style, rep.Vertices, rep.Triangles, rep.Submeshes, rep.HasEmissive)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style=%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("style=%s: degenerate Y bounds [%v, %v]", style, rep.BoundsMin[1], rep.BoundsMax[1])
			}

			sawGlass := false
			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					if part.Material.Name == "seismograph_glass" {
						sawGlass = true
						if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
							t.Fatalf("style=%s: expected translucent double-sided glass material", style)
						}
					}
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style=%s part=%d: invalid mesh counts pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style=%s part=%d: attribute length mismatch", style, pi)
					}
					for vi, p := range m.Positions {
						if !msmghIsFinite(float64(p.X)) || !msmghIsFinite(float64(p.Y)) || !msmghIsFinite(float64(p.Z)) {
							t.Fatalf("style=%s part=%d vert=%d: non-finite position %+v", style, pi, vi, p)
						}
						n := m.Normals[vi]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !msmghIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("style=%s part=%d vert=%d: non-unit normal %+v (len=%v)", style, pi, vi, n, nLen)
						}
						uv := m.UVs[vi]
						if !msmghIsFinite(float64(uv.X)) || !msmghIsFinite(float64(uv.Y)) {
							t.Fatalf("style=%s part=%d vert=%d: non-finite UV %+v", style, pi, vi, uv)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for ii, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("style=%s part=%d idx=%d: out of range %d >= %d", style, pi, ii, idx, maxIdx)
						}
					}
				}
			}
			if (style == "vintage" || style == "cased") && !sawGlass {
				t.Fatalf("style=%s: expected translucent glass submesh", style)
			}

			outPath := filepath.Join(dir, style+".glb")
			if _, err := msmghWriteGLB(outPath, opts); err != nil {
				t.Fatalf("style=%s: write GLB failed: %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("style=%s: read GLB failed: %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("style=%s: gltf.Load failed: %v", style, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("style=%s: expected %d GLB materials, got %d", style, rep.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshSeismographDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "vintage_a.glb")
	outB := filepath.Join(dir, "vintage_b.glb")

	opts := msmghOptions{
		Style:  "vintage",
		Width:  0.90,
		Depth:  0.50,
		Height: 0.60,
		Tremor: 0.65,
		Lit:    true,
		Seed:   42,
	}
	repA, err := msmghWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msmghWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	if math.Abs(repA.Width-0.90) > 1e-3 || math.Abs(repA.Depth-0.50) > 1e-3 || math.Abs(repA.Height-0.60) > 1e-3 {
		t.Fatalf("expected scaled dims (0.90, 0.50, 0.60), got (%.4f, %.4f, %.4f)", repA.Width, repA.Depth, repA.Height)
	}

	// Tremor variation changes waveform & stylus geometry.
	outCalm := filepath.Join(dir, "vintage_calm.glb")
	calmOpts := opts
	calmOpts.Tremor = 0.0
	if _, err := msmghWriteGLB(outCalm, calmOpts); err != nil {
		t.Fatalf("write calm: %v", err)
	}
	bytesCalm, err := os.ReadFile(outCalm)
	if err != nil {
		t.Fatalf("read calm: %v", err)
	}
	if bytes.Equal(bytesA, bytesCalm) {
		t.Fatalf("expected different GLB geometry when tremor changes from 0.65 to 0.0")
	}

	// Unlit disables emissive material flag.
	unlitOpts := opts
	unlitOpts.Lit = false
	_, unlitRep, err := msmghBuild(unlitOpts)
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}
}

func TestMeshSeismographCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outField := filepath.Join(dir, "field.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "seismograph",
		"-style", "field",
		"-width", "0.85",
		"-depth", "0.80",
		"-height", "1.25",
		"-tremor", "0.8",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-o", outField,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh seismograph field exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msmghResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outField ||
		doc.Style != "field" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outField)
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

	// Plain text output for cased style.
	outCased := filepath.Join(dir, "cased.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "seismograph",
		"-style", "cased",
		"-lit=false",
		"-o", outCased,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh seismograph cased exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCased) || !strings.Contains(stdout.String(), "style=cased") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSeismographCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "seismograph"},
		{"gen", "mesh", "seismograph", "extra.glb", "-o", outPath},
		{"gen", "mesh", "seismograph", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "seismograph", "-width", "0", "-o", outPath},
		{"gen", "mesh", "seismograph", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "seismograph", "-height", "0", "-o", outPath},
		{"gen", "mesh", "seismograph", "-tremor", "-0.1", "-o", outPath},
		{"gen", "mesh", "seismograph", "-tremor", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
