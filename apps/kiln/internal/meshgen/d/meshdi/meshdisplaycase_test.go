package meshdi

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

func TestMeshDisplayCasePresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name           string
		wantMinSubmesh int
		wantDefaultFin string
		wantDefaultArt string
		wantMinHeight  float64
	}{
		{"museum", 6, "marble", "crown", 1.60},
		{"jewelry", 6, "brass", "diamond", 0.95},
		{"trophy", 6, "walnut", "trophies", 1.90},
		{"bakery", 6, "steel", "pastries", 1.15},
		{"broken", 5, "marble", "none", 1.25},
		{"scifi", 6, "scifi", "diamond", 1.80},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mdpcBuild(mdpcOptions{
				Preset: tc.name,
				Scale:  1.0,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mdpcBuild(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name || rep.Finish != tc.wantDefaultFin || rep.Artifact != tc.wantDefaultArt {
				t.Fatalf("unexpected resolved metadata: %+v", rep)
			}
			if rep.Submeshes < tc.wantMinSubmesh || rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < tc.wantMinHeight {
				t.Fatalf("preset %s height %.3f < %.3f", tc.name, rep.BoundsMax[1], tc.wantMinHeight)
			}

			// Validate every vertex, normal, UV, and triangle index across all submeshes.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid submesh %s: verts=%d indices=%d", p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute count mismatch in %s: pos=%d norm=%d uv=%d", p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %v", p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %s[%d]: %v (len=%.4f)", p.Material.Name, i, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshDisplayCaseFlagsAndDeterminism(t *testing.T) {
	// Determinism: identical seed and options produce byte-identical GLB.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mdpcOptions{
		Preset:   "broken",
		Scale:    1.25,
		Lit:      true,
		Artifact: "vase",
		Finish:   "walnut",
		Seed:     99,
	}
	if _, err := mdpcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdpcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic across identical runs")
	}

	// Unlit mode omits the emissive light submesh.
	_, repLit, err := mdpcBuild(mdpcOptions{Preset: "museum", Scale: 1.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	_, repUnlit, err := mdpcBuild(mdpcOptions{Preset: "museum", Scale: 1.0, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if repUnlit.Submeshes != repLit.Submeshes-1 {
		t.Fatalf("expected unlit to drop light submesh: lit=%d unlit=%d", repLit.Submeshes, repUnlit.Submeshes)
	}

	// Scale multiplies bounds proportionally while remaining grounded at y=0.
	_, repScaled, err := mdpcBuild(mdpcOptions{Preset: "museum", Scale: 2.0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", repScaled.BoundsMin)
	}
	if math.Abs(repScaled.BoundsMax[1]-repLit.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height: base=%.4f scaled=%.4f", repLit.BoundsMax[1], repScaled.BoundsMax[1])
	}

	// All artifact and finish overrides succeed cleanly.
	for _, art := range []string{"diamond", "crown", "vase", "trophies", "pastries"} {
		for _, fin := range []string{"marble", "walnut", "brass", "steel", "scifi"} {
			if _, rep, err := mdpcBuild(mdpcOptions{
				Preset:   "museum",
				Scale:    1.0,
				Lit:      true,
				Artifact: art,
				Finish:   fin,
				Seed:     3,
			}); err != nil || rep.Artifact != art || rep.Finish != fin {
				t.Fatalf("override (%s,%s) failed: err=%v rep=%+v", art, fin, err, rep)
			}
		}
	}
}

func TestMeshDisplayCaseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMuseum := filepath.Join(dir, "museum.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "displaycase",
		"-preset", "museum",
		"-finish", "marble",
		"-artifact", "crown",
		"-scale", "1.1",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-out", outMuseum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdisplaycase museum exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdpcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMuseum ||
		doc.Preset != "museum" || doc.Finish != "marble" || doc.Artifact != "crown" || !doc.Lit ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMuseum)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for sci-fi stasis display case.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "displaycase",
		"-preset", "scifi",
		"-lit=false",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdisplaycase scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDisplayCaseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "displaycase"},
		{"gen", "mesh", "displaycase", "extra.glb", "-out", outPath},
		{"gen", "mesh", "displaycase", "-preset", "aquarium", "-out", outPath},
		{"gen", "mesh", "displaycase", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "displaycase", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "displaycase", "-scale", "100", "-out", outPath},
		{"gen", "mesh", "displaycase", "-artifact", "sword", "-out", outPath},
		{"gen", "mesh", "displaycase", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
