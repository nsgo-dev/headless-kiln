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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshTramCarStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		width        float64
		depth        float64
		height       float64
		minSubmeshes int
	}{
		{"modern", 2.45, 13.5, 3.85, 8},
		{"lisbon", 2.35, 8.8, 3.90, 8},
		{"doubledeck", 2.25, 9.6, 4.65, 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mtrmcBuild(mtrmcOptions{
				Style:  tc.name,
				Width:  tc.width,
				Depth:  tc.depth,
				Height: tc.height,
				Open:   false,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mtrmcBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", tc.name, rep)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.minSubmeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when Lit=true", tc.name)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: wheels not grounded at Y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(spanX-tc.width) > 1e-2 || math.Abs(spanZ-tc.depth) > 1e-2 {
				t.Fatalf("%s: expected %.2fx%.2f footprint, got %.3fx%.3f", tc.name, tc.width, tc.depth, spanX, spanZ)
			}
			if math.Abs(rep.BoundsMax[1]-tc.height) > 1e-2 {
				t.Fatalf("%s: expected height ~%.2f, got %.3f", tc.name, tc.height, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshTramCarFlags(t *testing.T) {
	// -lit=false disables emissive materials.
	_, unlitRep, err := mtrmcBuild(mtrmcOptions{
		Style:  "modern",
		Width:  2.45,
		Depth:  13.5,
		Height: 3.85,
		Open:   false,
		Lit:    false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Lit=false")
	}

	// -open=true changes door geometry/positions across all styles and remains grounded.
	for _, style := range []string{"modern", "lisbon", "doubledeck"} {
		dir := t.TempDir()
		closedPath := filepath.Join(dir, style+"_closed.glb")
		openPath := filepath.Join(dir, style+"_open.glb")
		baseOpts := mtrmcOptions{
			Style:  style,
			Width:  2.45,
			Depth:  11.0,
			Height: 4.0,
			Lit:    true,
			Seed:   3,
		}
		closedOpts := baseOpts
		closedOpts.Open = false
		openOpts := baseOpts
		openOpts.Open = true

		if _, err := mtrmcWriteGLB(closedPath, closedOpts); err != nil {
			t.Fatalf("%s closed write: %v", style, err)
		}
		openRep, err := mtrmcWriteGLB(openPath, openOpts)
		if err != nil {
			t.Fatalf("%s open write: %v", style, err)
		}
		if math.Abs(openRep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s open: not grounded at Y=0, boundsMin=%v", style, openRep.BoundsMin)
		}
		bClosed, err := os.ReadFile(closedPath)
		if err != nil {
			t.Fatalf("read closed: %v", err)
		}
		bOpen, err := os.ReadFile(openPath)
		if err != nil {
			t.Fatalf("read open: %v", err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("%s: expected -open=true to differ from -open=false", style)
		}
	}
}

func TestMeshTramCarDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrmcOptions{
		Style:  "lisbon",
		Width:  2.35,
		Depth:  8.8,
		Height: 3.9,
		Open:   true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mtrmcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrmcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLB output for identical seed and options")
	}
}

func TestMeshTramCarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tramcar.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mtrmcCommand}, []string{
		"gen", "mesh", "streetcar",
		"-style", "modern",
		"-width", "2.45",
		"-depth", "13.5",
		"-height", "3.85",
		"-open=1",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh streetcar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrmcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "modern" || !doc.Open || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 || doc.Bytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 8 {
		t.Fatalf("expected >= 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for doubledeck style.
	outDD := filepath.Join(dir, "doubledeck.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mtrmcCommand}, []string{
		"gen", "mesh", "streetcar",
		"-style", "doubledeck",
		"-lit=false",
		"-o", outDD,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh streetcar doubledeck exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDD) || !strings.Contains(stdout.String(), "style=doubledeck") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTramCarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "streetcar"},
		{"gen", "mesh", "streetcar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "streetcar", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "streetcar", "-style", "subway", "-o", outPath},
		{"gen", "mesh", "streetcar", "-width", "0", "-o", outPath},
		{"gen", "mesh", "streetcar", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "streetcar", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "streetcar", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "streetcar", "-width", "500", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mtrmcCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
