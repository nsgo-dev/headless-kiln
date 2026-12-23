package meshsu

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

func TestMeshSubmarineHullStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		style        string
		defaultMat   string
		minSubmeshes int
	}{
		{msbmhStyleNuclear, "nuclear", msbmhMatStealth, 10},
		{msbmhStyleWWII, "wwii", msbmhMatKriegsmarine, 10},
		{msbmhStyleResearch, "bathyscaphe-explorer", msbmhMatYellow, 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "submarine",
				"-style", tc.style,
				"-cradle=true",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msbmhResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.defaultMat {
				t.Fatalf("style %s expected default material %q, got %q", tc.name, tc.defaultMat, doc.Material)
			}
			if !doc.Cradle || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected cradle=true lit=true hasEmissive=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.Length <= 0 || doc.Beam <= 0 || doc.Height <= 0 {
				t.Fatalf("style %s invalid dimensions: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			// Verify mesh buffers directly via msbmhBuildScene.
			built, _, err := msbmhBuildScene(msbmhOptions{
				Style:  tc.name,
				Cradle: true,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("msbmhBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if !msbmhIsFinite(float64(v.X)) || !msbmhIsFinite(float64(v.Y)) || !msbmhIsFinite(float64(v.Z)) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !msbmhIsFinite(float64(uv.X)) || !msbmhIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSubmarineHullDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "submarine",
			"-style", "wwii",
			"-material", "weathered",
			"-length", "36",
			"-beam", "4.5",
			"-height", "8.0",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("wwii run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=wwii") || !strings.Contains(stdout.String(), "material=weathered") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// Custom dimensions fit accurately.
	_, repFit, err := msbmhBuildScene(msbmhOptions{
		Style:    msbmhStyleNuclear,
		Material: msbmhMatArctic,
		Length:   44.0,
		Beam:     5.5,
		Height:   10.0,
		Cradle:   true,
		Lit:      true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("msbmhBuildScene fit: %v", err)
	}
	if math.Abs(repFit.Length-44.0) > 1e-2 || math.Abs(repFit.Beam-5.5) > 1e-2 || math.Abs(repFit.Height-10.0) > 1e-2 {
		t.Fatalf("expected fitted dimensions 44x5.5x10, got length=%.4f beam=%.4f height=%.4f", repFit.Length, repFit.Beam, repFit.Height)
	}
	if repFit.Material != msbmhMatArctic {
		t.Fatalf("expected material arctic, got %q", repFit.Material)
	}

	// -cradle variation: disabling cradle removes cradle blocks cleanly.
	_, repCradleOn, err := msbmhBuildScene(msbmhOptions{
		Style: msbmhStyleResearch, Cradle: true, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("msbmhBuildScene cradle=true: %v", err)
	}
	_, repCradleOff, err := msbmhBuildScene(msbmhOptions{
		Style: msbmhStyleResearch, Cradle: false, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("msbmhBuildScene cradle=false: %v", err)
	}
	if repCradleOff.Triangles >= repCradleOn.Triangles {
		t.Fatalf("expected fewer triangles with -cradle=false: on=%d off=%d", repCradleOn.Triangles, repCradleOff.Triangles)
	}
	if repCradleOff.Submeshes >= repCradleOn.Submeshes {
		t.Fatalf("expected fewer submeshes with -cradle=false: on=%d off=%d", repCradleOn.Submeshes, repCradleOff.Submeshes)
	}
	if math.Abs(repCradleOff.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected uncradled hull still grounded at y=0: boundsMin=%v", repCradleOff.BoundsMin)
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := msbmhBuildScene(msbmhOptions{
		Style: msbmhStyleNuclear, Cradle: true, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("msbmhBuildScene lit: %v", err)
	}
	_, repUnlit, err := msbmhBuildScene(msbmhOptions{
		Style: msbmhStyleNuclear, Cradle: true, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("msbmhBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}
}

func TestMeshSubmarineHullUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "submarine", "-style", "nuclear"},
		{"gen", "mesh", "submarine", "-style", "nuclear", "extra.glb", "-o", out},
		{"gen", "mesh", "submarine", "-style", "unknown", "-o", out},
		{"gen", "mesh", "submarine", "-style", "nuclear", "-material", "unknown", "-o", out},
		{"gen", "mesh", "submarine", "-style", "nuclear", "-length", "-5", "-o", out},
		{"gen", "mesh", "submarine", "-style", "nuclear", "-beam", "-2", "-o", out},
		{"gen", "mesh", "submarine", "-style", "nuclear", "-height", "-3", "-o", out},
		{"gen", "mesh", "submarine", "-style", "nuclear", "-arms=false", "-o", out},
		{"gen", "mesh", "submarine", "-style", "wwii", "-hull-color", "#112233", "-o", out},
		{"gen", "mesh", "submarine", "-style", "naval", "-beam", "3", "-o", out},
		{"gen", "mesh", "submarine", "-style", "research", "-seed", "3", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
