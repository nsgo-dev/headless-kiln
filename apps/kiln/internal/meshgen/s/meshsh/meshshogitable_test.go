package meshsh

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

func TestMeshShogiTableStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name       string
		wantWidth  float64
		wantDepth  float64
		wantHeight float64
		minMats    int
	}{
		{name: "traditional", wantWidth: 0.86, wantDepth: 1.44, wantHeight: 0.28, minMats: 7},
		{name: "castle", wantWidth: 0.98, wantDepth: 1.56, wantHeight: 0.34, minMats: 7},
		{name: "club", wantWidth: 1.08, wantDepth: 0.86, wantHeight: 0.74, minMats: 10},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "shogitable",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh shogitable %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mshgtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Width != tc.wantWidth || doc.Depth != tc.wantDepth ||
				doc.Height != tc.wantHeight || !doc.Pieces {
				t.Fatalf("style %s defaults mismatch: got %+v", tc.name, doc.mshgtReport)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("style %s geometry/material counts too low: %+v", tc.name, doc.mshgtReport)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] < tc.wantHeight*0.95 {
				t.Fatalf("style %s unexpected low height: bounds_max=%v want>=%.3f", tc.name, doc.BoundsMax, tc.wantHeight*0.95)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s glb materials=%d, want submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mshgtBuild(mshgtOptions{
				Style:  doc.Style,
				Width:  doc.Width,
				Depth:  doc.Depth,
				Height: doc.Height,
				Pieces: doc.Pieces,
				Seed:   doc.Seed,
			})
			if err != nil {
				t.Fatalf("mshgtBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts verts=%d indices=%d", tc.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s vertex %d non-finite: %v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d not unit-length (mag=%v): %v", tc.name, p.Material.Name, i, mag, n)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s uv %d non-finite: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s index %d out of bounds (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshShogiTablePiecesToggleCustomDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -pieces=true vs -pieces=false adds/removes the boxwood piece submesh & vertices.
	_, repWith, err := mshgtBuild(mshgtOptions{
		Style: "traditional", Width: 0.92, Depth: 1.50, Height: 0.30, Pieces: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mshgtBuild with pieces: %v", err)
	}
	_, repWithout, err := mshgtBuild(mshgtOptions{
		Style: "traditional", Width: 0.92, Depth: 1.50, Height: 0.30, Pieces: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mshgtBuild without pieces: %v", err)
	}
	if repWith.Vertices <= repWithout.Vertices || repWith.Triangles <= repWithout.Triangles {
		t.Fatalf("expected pieces=true to produce more geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repWithout.Vertices, repWithout.Triangles)
	}
	mshgtHasMat := func(mats []string, target string) bool {
		for _, m := range mats {
			if m == target {
				return true
			}
		}
		return false
	}
	if !mshgtHasMat(repWith.Materials, "shogi_boxwood_piece") {
		t.Fatalf("expected shogi_boxwood_piece material when pieces=true, got %v", repWith.Materials)
	}
	if mshgtHasMat(repWithout.Materials, "shogi_boxwood_piece") {
		t.Fatalf("unexpected shogi_boxwood_piece material when pieces=false, got %v", repWithout.Materials)
	}

	// Verify custom dimensions & determinism via CLI.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_seed2.glb")

	runArgs := func(out string, seed string) string {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "shogitable",
			"-style", "club",
			"-width", "1.20",
			"-depth", "0.94",
			"-height", "0.78",
			"-pieces=true",
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed (%s): %s", out, stderr.String())
		}
		return stdout.String()
	}

	plain := runArgs(outA, "42")
	runArgs(outB, "42")
	runArgs(outC, "99")

	if !strings.Contains(plain, "style=club") || !strings.Contains(plain, "1.20x0.94x0.78m") || !strings.Contains(plain, "pieces=true") {
		t.Fatalf("unexpected plain stdout: %q", plain)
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
		t.Fatalf("expected byte-identical deterministic GLB output")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB geometry")
	}
}

func TestMeshShogiTableValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "shogitable"}},
		{"positional_arg", []string{"gen", "mesh", "shogitable", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "shogitable", "-o", out, "-style", "tatami"}},
		{"bad_width", []string{"gen", "mesh", "shogitable", "-o", out, "-width", "-0.5"}},
		{"bad_depth", []string{"gen", "mesh", "shogitable", "-o", out, "-depth", "0"}},
		{"bad_height", []string{"gen", "mesh", "shogitable", "-o", out, "-height", "-1"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want ExitUsage (%d); stdout=%s stderr=%s", tc.name, code, ExitUsage, stdout.String(), stderr.String())
			}
		})
	}
}
