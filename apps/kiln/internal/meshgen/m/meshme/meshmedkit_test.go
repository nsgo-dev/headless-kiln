package meshme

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

func TestMeshMedkitPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		defaultColor string
		defaultOpen  bool
		minMaterials int
	}{
		{"classic", "white", false, 4},
		{"military", "olive", false, 4},
		{"scifi", "scifi", false, 5},
		{"open", "white", true, 6},
		{"aed", "yellow", false, 6},
		{"wallstation", "white", false, 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "medkit",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmdkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Color != tc.defaultColor || doc.Open != tc.defaultOpen {
				t.Fatalf("unexpected preset metadata: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("expected >=%d materials and non-empty mesh, got verts=%d tris=%d submeshes=%d",
					tc.minMaterials, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected medkit grounded at y=0, got BoundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("expected >=%d GLB materials, got %d", tc.minMaterials, len(g.Materials))
			}

			// Verify geometry integrity directly via mmdkBuildScene.
			built, _, err := mmdkBuildScene(mmdkOptions{
				Preset: tc.name,
				Scale:  1.0,
				Open:   tc.defaultOpen,
				Emblem: "cross",
				Color:  tc.defaultColor,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mmdkBuildScene failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid index count: %d", len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range [0,%d)", idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %d: %v", i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %d: %v (len=%v)", i, nrm, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshMedkitFlagsEmblemsColorsAndScale(t *testing.T) {
	dir := t.TempDir()

	// All emblems on classic with -open=true and custom color.
	emblems := []string{"cross", "caduceus", "heart", "plus"}
	colors := []string{"white", "red", "olive", "yellow", "scifi"}
	for i, emb := range emblems {
		col := colors[i%len(colors)]
		outPath := filepath.Join(dir, "emb_"+emb+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "medkit",
			"-preset", "classic",
			"-open",
			"-emblem", emb,
			"-color", col,
			"-seed", "42",
			"-json",
			"-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("emblem %s failed: exit=%d stderr=%s", emb, code, stderr.String())
		}
		var doc mmdkResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if !doc.Open || doc.Emblem != emb || doc.Color != col || doc.Seed != 42 {
			t.Fatalf("unexpected doc for %s: %+v", emb, doc)
		}
		if doc.Submeshes < 6 {
			t.Fatalf("expected open classic medkit to include interior supplies (>=6 materials), got %d", doc.Submeshes)
		}
	}

	// Explicit -open=false on open preset and -scale scaling check.
	outBase := filepath.Join(dir, "scale1.glb")
	outScaled := filepath.Join(dir, "scale25.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "medkit", "-preset", "open", "-open=false", "-scale", "1.0", "-json", "-out", outBase}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("scale1 failed: %s", stderr.String())
	}
	var docBase mmdkResult
	if err := json.Unmarshal(stdout.Bytes(), &docBase); err != nil {
		t.Fatalf("unmarshal base: %v", err)
	}
	if docBase.Open {
		t.Fatalf("expected explicit -open=false to close open preset")
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "medkit", "-preset", "open", "-open=false", "-scale", "2.5", "-json", "-out", outScaled}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("scale25 failed: %s", stderr.String())
	}
	var docScaled mmdkResult
	if err := json.Unmarshal(stdout.Bytes(), &docScaled); err != nil {
		t.Fatalf("unmarshal scaled: %v", err)
	}
	if math.Abs(docScaled.BoundsMax[1]-docBase.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", docBase.BoundsMax[1]*2.5, docScaled.BoundsMax[1])
	}

	// Plain-text output check for military open + scifi color.
	outPlain := filepath.Join(dir, "plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "medkit",
		"-preset", "military",
		"-open",
		"-color", "scifi",
		"-emblem", "heart",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: %s", stderr.String())
	}
	got := stdout.String()
	if !strings.Contains(got, outPlain) || !strings.Contains(got, "preset=military") || !strings.Contains(got, "open=true") {
		t.Fatalf("unexpected plain stdout: %q", got)
	}
}

func TestMeshMedkitDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "medkit",
			"-preset", "scifi",
			"-open",
			"-emblem", "caduceus",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %s", stderr.String())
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
		t.Fatalf("expected byte-identical GLB output for identical seed/flags (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshMedkitUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "medkit"}},
		{"extra positional arg", []string{"gen", "mesh", "medkit", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "medkit", "-preset", "medieval", "-out", out}},
		{"bad emblem", []string{"gen", "mesh", "medkit", "-emblem", "skull", "-out", out}},
		{"bad color", []string{"gen", "mesh", "medkit", "-color", "purple", "-out", out}},
		{"zero scale", []string{"gen", "mesh", "medkit", "-scale", "0", "-out", out}},
		{"negative scale", []string{"gen", "mesh", "medkit", "-scale", "-1", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "medkit", "-scale", "25", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
