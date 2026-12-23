package meshsh

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshShootingGalleryStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: "carnival", minMats: 11},
		{name: "western", minMats: 9},
		{name: "tactical", minMats: 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "shootinggallery",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh shootinggallery %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msglResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			// Verify mesh geometry integrity directly via msglBuildScene.
			built, _, err := msglBuildScene(msglOptions{
				Style:   tc.name,
				Width:   msglDefaultWidth,
				Depth:   msglDefaultDepth,
				Height:  msglDefaultHeight,
				Lit:     true,
				Rifles:  msglDefaultRifles,
				Targets: msglDefaultTargets,
				Seed:    msglDefaultSeed,
			})
			if err != nil {
				t.Fatalf("msglBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s has invalid counts verts=%d indices=%d", tc.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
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
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s uv %d non-finite: %v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d not unit-length (mag=%v): %v", tc.name, p.Material.Name, i, mag, n)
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

func TestMeshShootingGalleryLitToggleAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "gallery_a.glb")
	outB := filepath.Join(dir, "gallery_b.glb")
	outUnlit := filepath.Join(dir, "gallery_unlit.glb")

	argsA := []string{
		"gen", "mesh", "shootinggallery",
		"-style", "carnival",
		"-width", "4.4",
		"-depth", "3.0",
		"-height", "3.2",
		"-lit=true",
		"-rifles", "3",
		"-targets", "8",
		"-seed", "42",
		"-json",
		"-o", outA,
	}
	argsB := []string{
		"gen", "mesh", "shootinggallery",
		"-style", "carnival",
		"-width", "4.4",
		"-depth", "3.0",
		"-height", "3.2",
		"-lit=true",
		"-rifles", "3",
		"-targets", "8",
		"-seed", "42",
		"-json",
		"-o", outB,
	}
	argsUnlit := []string{
		"gen", "mesh", "shootinggallery",
		"-style", "tactical",
		"-lit=false",
		"-rifles", "1",
		"-targets", "4",
		"-seed", "7",
		"-json",
		"-o", outUnlit,
	}

	var stdoutA, stderrA, stdoutB, stderrB, stdoutU, stderrU bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderrB.String())
	}
	if code := Run(argsUnlit, nil, &stdoutU, &stderrU); code != ExitOK {
		t.Fatalf("run unlit exit %d: %s", code, stderrU.String())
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
		t.Fatalf("expected byte-identical deterministic GLB output for identical flags")
	}

	var docU msglResult
	if err := json.Unmarshal(stdoutU.Bytes(), &docU); err != nil {
		t.Fatalf("unmarshal unlit json: %v", err)
	}
	if docU.Lit || docU.HasEmissive {
		t.Fatalf("expected unlit gallery to report lit=false and has_emissive=false, got %+v", docU)
	}
}

func TestMeshShootingGalleryErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_out", args: []string{"gen", "mesh", "shootinggallery"}},
		{name: "bad_style", args: []string{"gen", "mesh", "shootinggallery", "-style", "laser", "-o", out}},
		{name: "bad_width", args: []string{"gen", "mesh", "shootinggallery", "-width", "0.5", "-o", out}},
		{name: "bad_depth", args: []string{"gen", "mesh", "shootinggallery", "-depth", "99", "-o", out}},
		{name: "bad_height", args: []string{"gen", "mesh", "shootinggallery", "-height", "0.9", "-o", out}},
		{name: "bad_rifles", args: []string{"gen", "mesh", "shootinggallery", "-rifles", "9", "-o", out}},
		{name: "bad_targets", args: []string{"gen", "mesh", "shootinggallery", "-targets", "1", "-o", out}},
		{name: "extra_arg", args: []string{"gen", "mesh", "shootinggallery", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected error for %s, got ExitOK", tc.name)
			}
		})
	}
}
