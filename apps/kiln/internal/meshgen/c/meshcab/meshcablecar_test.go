package meshcab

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

func TestMeshCableCarStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
		maxHeight    float64
	}{
		{"street", 7, 2.8, 3.6},
		{"aerial", 7, 5.8, 6.6},
		{"funicular", 7, 3.3, 4.1},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mcbcrBuild(mcbcrOptions{
				style: tc.name,
				open:  false,
				lit:   true,
				seed:  7,
			})
			if err != nil {
				t.Fatalf("mcbcrBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", tc.name, rep)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded on Y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.Height < tc.minHeight || rep.Height > tc.maxHeight {
				t.Fatalf("%s: height=%v outside [%v, %v]", tc.name, rep.Height, tc.minHeight, tc.maxHeight)
			}

			foundGlass := false
			foundLamp := false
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
							t.Fatalf("%s part %s: non-finite uv at %d: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nPos)
						}
					}
					if strings.Contains(p.Material.Name, "glass") {
						foundGlass = true
						if p.Material.AlphaMode != render3d.AlphaBlend {
							t.Fatalf("%s glass material expected AlphaBlend, got %v", tc.name, p.Material.AlphaMode)
						}
					}
					if strings.Contains(p.Material.Name, "lamp") {
						foundLamp = true
						if p.Material.Emissive.X <= 0 && p.Material.Emissive.Y <= 0 && p.Material.Emissive.Z <= 0 {
							t.Fatalf("%s lamp material expected non-zero emissive when lit=true", tc.name)
						}
					}
				}
			}
			if !foundGlass {
				t.Fatalf("%s: missing glass material part", tc.name)
			}
			if !foundLamp {
				t.Fatalf("%s: missing lamp material part", tc.name)
			}
		})
	}
}

func TestMeshCableCarOpenAndLitVariations(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"street", "aerial", "funicular"} {
		t.Run(style, func(t *testing.T) {
			closedPath := filepath.Join(dir, style+"_closed.glb")
			openPath := filepath.Join(dir, style+"_open.glb")

			if _, err := mcbcrWriteGLB(closedPath, mcbcrOptions{
				style: style,
				open:  false,
				lit:   true,
				seed:  5,
			}); err != nil {
				t.Fatalf("write closed %s: %v", style, err)
			}
			if _, err := mcbcrWriteGLB(openPath, mcbcrOptions{
				style: style,
				open:  true,
				lit:   true,
				seed:  5,
			}); err != nil {
				t.Fatalf("write open %s: %v", style, err)
			}

			closedBytes, err := os.ReadFile(closedPath)
			if err != nil {
				t.Fatalf("read closed %s: %v", style, err)
			}
			openBytes, err := os.ReadFile(openPath)
			if err != nil {
				t.Fatalf("read open %s: %v", style, err)
			}
			if bytes.Equal(closedBytes, openBytes) {
				t.Fatalf("%s: expected -open=true to alter sliding door geometry", style)
			}

			builtUnlit, _, err := mcbcrBuild(mcbcrOptions{
				style: style,
				open:  true,
				lit:   false,
				seed:  5,
			})
			if err != nil {
				t.Fatalf("build unlit %s: %v", style, err)
			}
			for _, d := range builtUnlit.Drawables {
				for _, p := range d.Parts {
					if strings.Contains(p.Material.Name, "lamp") {
						if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
							t.Fatalf("%s: expected zero emissive when lit=false, got %v", style, p.Material.Emissive)
						}
					}
				}
			}
		})
	}
}

func TestMeshCableCarDimensionsAndNormals(t *testing.T) {
	built, rep, err := mcbcrBuild(mcbcrOptions{
		style:  "funicular",
		width:  2.80,
		depth:  9.10,
		height: 3.90,
		open:   true,
		lit:    false,
		seed:   3,
	})
	if err != nil {
		t.Fatalf("mcbcrBuild anisotropic failed: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-2.80) > 1e-3 || math.Abs(rep.Depth-9.10) > 1e-3 || math.Abs(rep.Height-3.90) > 1e-3 {
		t.Fatalf("dimension mismatch: got %.4fx%.4fx%.4f, want 2.80x9.10x3.90", rep.Width, rep.Depth, rep.Height)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for i, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after anisotropic scale at %d: len=%v", i, l)
				}
			}
		}
	}
}

func TestMeshCableCarDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mcbcrOptions{
		style:  "street",
		height: 3.2,
		open:   true,
		lit:    true,
		seed:   42,
	}
	if _, err := mcbcrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcbcrWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.seed = 99
	if _, err := mcbcrWriteGLB(outC, optsDiff); err != nil {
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
		t.Fatalf("expected byte-identical GLB output for identical seed/options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshCableCarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "aerial.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cablecar",
		"-style", "aerial",
		"-height", "6.0",
		"-open=true",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cablecar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcbcrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "aerial" || !doc.Open || !doc.Lit || doc.Submeshes != 7 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin)
	}
	if math.Abs(doc.Height-6.0) > 1e-3 {
		t.Fatalf("expected height 6.0, got %v", doc.Height)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for street style.
	outStreet := filepath.Join(dir, "street.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cablecar",
		"-style", "street",
		"-o", outStreet,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cablecar street exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStreet) || !strings.Contains(stdout.String(), "style=street") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCableCarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cablecar"},
		{"gen", "mesh", "cablecar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cablecar", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "cablecar", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "cablecar", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "cablecar", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
