package meshci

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

func TestMeshCiderPressStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"twintub", 7, 1.2},
		{"rack", 6, 1.5},
		{"tabletop", 5, 0.5},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "ciderpress",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh ciderpress %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcdpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Apples || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Height < tc.minHeight {
				t.Fatalf("%s height too small: %.3f < %.3f", tc.name, doc.Height, tc.minHeight)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh invariants directly via builder.
			built, _, err := mcdpBuildModel(mcdpOptions{
				Style:  tc.name,
				Apples: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcdpBuildModel %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", tc.name, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %d attribute length mismatch", tc.name, pi)
					}
					for vi, v := range m.Positions {
						if !mcdpIsFinite(float64(v.X)) || !mcdpIsFinite(float64(v.Y)) || !mcdpIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %d vert %d non-finite position: %v", tc.name, pi, vi, v)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %d vert %d non-unit normal %v (len=%v)", tc.name, pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if !mcdpIsFinite(float64(uv.X)) || !mcdpIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %d vert %d non-finite uv: %v", tc.name, pi, vi, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %d index %d out of range (%d)", tc.name, pi, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshCiderPressFlagsDeterminismAndValidation(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical writes produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	opts := mcdpOptions{
		Style:  "twintub",
		Width:  1.6,
		Depth:  1.0,
		Height: 1.8,
		Apples: true,
		Seed:   99,
	}
	rep1, err := mcdpWriteGLB(p1, opts)
	if err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := mcdpWriteGLB(p2, opts); err != nil {
		t.Fatalf("write p2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output for identical options")
	}

	// Custom dimensions fit accurately and remain grounded.
	if math.Abs(rep1.Width-1.6) > 1e-3 || math.Abs(rep1.Depth-1.0) > 1e-3 || math.Abs(rep1.Height-1.8) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got %.4fx%.4fx%.4f", rep1.Width, rep1.Depth, rep1.Height)
	}
	if math.Abs(rep1.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled press not grounded: boundsMin=%v", rep1.BoundsMin)
	}

	// -apples=false reduces geometry and material count.
	_, fullRep, err := mcdpBuildModel(mcdpOptions{Style: "rack", Apples: true, Seed: 1})
	if err != nil {
		t.Fatalf("full rack: %v", err)
	}
	_, bareRep, err := mcdpBuildModel(mcdpOptions{Style: "rack", Apples: false, Seed: 1})
	if err != nil {
		t.Fatalf("bare rack: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles || bareRep.Submeshes >= fullRep.Submeshes {
		t.Fatalf("expected -apples=false to reduce geometry: bare=(%d tris, %d subs) full=(%d tris, %d subs)",
			bareRep.Triangles, bareRep.Submeshes, fullRep.Triangles, fullRep.Submeshes)
	}

	// Non-JSON text output works.
	outTxt := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "ciderpress", "-style", "tabletop", "-o", outTxt}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text output exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tabletop") || !strings.Contains(stdout.String(), outTxt) {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	// Validation error cases.
	badCases := [][]string{
		{"gen", "mesh", "ciderpress"},
		{"gen", "mesh", "ciderpress", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "ciderpress", "-o", filepath.Join(dir, "x.glb"), "-style", "unknown"},
		{"gen", "mesh", "ciderpress", "-o", filepath.Join(dir, "x.glb"), "-width", "-1"},
		{"gen", "mesh", "ciderpress", "-o", filepath.Join(dir, "x.glb"), "-depth", "99"},
		{"gen", "mesh", "ciderpress", "-o", filepath.Join(dir, "x.glb"), "-height", "0.01"},
	}
	for _, args := range badCases {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code == ExitOK {
			t.Fatalf("expected failure for args %v, got ExitOK", args)
		}
	}
}
