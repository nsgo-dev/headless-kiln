package meshal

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

func TestMeshAlchemyStandAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
		minHeight    float64
	}{
		{"workbench", 10, 1.3},
		{"distiller", 9, 1.8},
		{"apothecary", 10, 1.9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "alchemystand",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh alchemystand %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc malsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result envelope: %+v", doc)
			}
			if doc.Style != tc.name {
				t.Fatalf("style=%s, want %s", doc.Style, tc.name)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d (min=%d)",
					doc.Vertices, doc.Triangles, doc.Submeshes, tc.minMaterials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("expected %s height >= %.2fm, got %v", tc.name, tc.minHeight, doc.BoundsMax[1])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb material count=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshAlchemyStandMeshValidity(t *testing.T) {
	for _, style := range []string{"workbench", "distiller", "apothecary"} {
		built, rep, err := malsBuildScene(malsOptions{
			Style:  style,
			Width:  1.8,
			Depth:  0.85,
			Height: 0.95,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("malsBuildScene(%s): %v", style, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
			t.Fatalf("%s: expected 1 drawable with parts", style)
		}
		for _, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s/%s: mismatched attribute lengths", style, p.Material.Name)
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s/%s: invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", style, p.Material.Name, i, v)
				}
			}
			for i, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s/%s: non-finite uv at %d: %+v", style, p.Material.Name, i, uv)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: len=%v", style, p.Material.Name, i, l)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s/%s: index %d out of range at %d (verts=%d)", style, p.Material.Name, idx, i, nVerts)
				}
			}
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s: not grounded on y=0, minY=%v", style, rep.BoundsMin[1])
		}
	}
}

func TestMeshAlchemyStandDeterminismAndDimensions(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "alchemystand",
			"-style", "workbench",
			"-width", "2.0",
			"-depth", "0.9",
			"-height", "1.0",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=workbench") ||
			!strings.Contains(stdout.String(), "width=2.00") ||
			!strings.Contains(stdout.String(), "depth=0.90") ||
			!strings.Contains(stdout.String(), "height=1.00") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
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
		t.Fatalf("expected byte-for-byte identical GLB for identical flags and seed")
	}

	outC := filepath.Join(dir, "det_c.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "alchemystand",
		"-style", "workbench",
		"-width", "2.0",
		"-depth", "0.9",
		"-height", "1.0",
		"-seed", "78",
		"-o", outC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("seed 78 failed: %d stderr=%s", code, stderr.String())
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seed")
	}

	// Verify dimensions scale bounding extents across styles.
	_, repSmall, err := malsBuildScene(malsOptions{Style: "apothecary", Width: 1.2, Depth: 0.6, Height: 0.8, Seed: 3})
	if err != nil {
		t.Fatalf("build small: %v", err)
	}
	_, repLarge, err := malsBuildScene(malsOptions{Style: "apothecary", Width: 2.4, Depth: 1.2, Height: 1.2, Seed: 3})
	if err != nil {
		t.Fatalf("build large: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected larger width to increase X span")
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected larger depth to increase Z span")
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected larger height to increase Y max")
	}
}

func TestMeshAlchemyStandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "alchemystand"}},
		{"extra positional arg", []string{"gen", "mesh", "alchemystand", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "alchemystand", "-style", "cauldron", "-o", out}},
		{"width too small", []string{"gen", "mesh", "alchemystand", "-width", "0.2", "-o", out}},
		{"width too large", []string{"gen", "mesh", "alchemystand", "-width", "5.0", "-o", out}},
		{"depth too small", []string{"gen", "mesh", "alchemystand", "-depth", "0.1", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "alchemystand", "-depth", "3.0", "-o", out}},
		{"height too small", []string{"gen", "mesh", "alchemystand", "-height", "0.2", "-o", out}},
		{"height too large", []string{"gen", "mesh", "alchemystand", "-height", "3.5", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
