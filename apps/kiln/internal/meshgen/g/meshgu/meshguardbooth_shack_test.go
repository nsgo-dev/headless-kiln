package meshgu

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

// mgrdsTestPresets maps the builder's style names to the guardbooth -preset values that run them.
var mgrdsTestPresets = map[string]string{mgrdsStyleModern: "modern", mgrdsStyleMilitary: "concrete-checkpoint", mgrdsStyleVintage: "vintage"}

func TestMeshGuardShackStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		defaultMat   string
		minSubmeshes int
	}{
		{mgrdsStyleModern, mgrdsMatAluminum, 9},
		{mgrdsStyleMilitary, mgrdsMatConcrete, 9},
		{mgrdsStyleVintage, mgrdsMatTimber, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "guardbooth",
				"-preset", mgrdsTestPresets[tc.name],
				"-width", "2.6",
				"-depth", "2.2",
				"-height", "2.9",
				"-open", "0.45",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgrdsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Material != tc.defaultMat {
				t.Fatalf("style %s expected default material %q, got %q", tc.name, tc.defaultMat, doc.Material)
			}
			if !doc.Lit || !doc.HasEmissive || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("style %s expected lit/emissive/uvs/tangents true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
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

			built, _, err := mgrdsBuildScene(mgrdsOptions{
				Style:  tc.name,
				Width:  2.6,
				Depth:  2.2,
				Height: 2.9,
				Open:   0.45,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mgrdsBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts || len(p.Mesh.Tangents) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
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
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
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

func TestMeshGuardShackDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "guardbooth",
			"-preset", "concrete-checkpoint",
			"-finish", "steel",
			"-width", "2.8",
			"-depth", "2.4",
			"-height", "3.0",
			"-open", "0.5",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("military run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=military") || !strings.Contains(stdout.String(), "material=steel") {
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

	// -open variation: closed (0.0) vs open (1.0) shifts sliding pass window and hinged door in every style.
	for _, style := range []string{mgrdsStyleModern, mgrdsStyleMilitary, mgrdsStyleVintage} {
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mgrdsWriteGLB(outClosed, mgrdsOptions{
			Style: style, Width: 2.4, Depth: 2.0, Height: 2.8, Open: 0.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mgrdsWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mgrdsWriteGLB(outOpen, mgrdsOptions{
			Style: style, Width: 2.4, Depth: 2.0, Height: 2.8, Open: 1.0, Lit: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mgrdsWriteGLB(%s open): %v", style, err)
		}
		bClosed, err := os.ReadFile(outClosed)
		if err != nil {
			t.Fatalf("read %s closed: %v", style, err)
		}
		bOpen, err := os.ReadFile(outOpen)
		if err != nil {
			t.Fatalf("read %s open: %v", style, err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("style %s: expected -open=0.0 and -open=1.0 to produce distinct geometry", style)
		}
	}

	// -lit variation: toggling -lit=false removes emissive output cleanly.
	_, repLit, err := mgrdsBuildScene(mgrdsOptions{
		Style: mgrdsStyleVintage, Width: 2.4, Depth: 2.0, Height: 2.8, Open: 0.35, Lit: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mgrdsBuildScene lit: %v", err)
	}
	_, repUnlit, err := mgrdsBuildScene(mgrdsOptions{
		Style: mgrdsStyleVintage, Width: 2.4, Depth: 2.0, Height: 2.8, Open: 0.35, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mgrdsBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit HasEmissive=true and unlit HasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// -material preset override changes primary cladding material.
	_, repAlum, err := mgrdsBuildScene(mgrdsOptions{
		Style: mgrdsStyleModern, Material: mgrdsMatAluminum, Width: 2.4, Depth: 2.0, Height: 2.8, Open: 0.35, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mgrdsBuildScene aluminum: %v", err)
	}
	_, repWeathered, err := mgrdsBuildScene(mgrdsOptions{
		Style: mgrdsStyleModern, Material: mgrdsMatWeathered, Width: 2.4, Depth: 2.0, Height: 2.8, Open: 0.35, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mgrdsBuildScene weathered: %v", err)
	}
	if repAlum.Materials[0] == repWeathered.Materials[0] {
		t.Fatalf("expected distinct primary material for aluminum vs weathered, both got %q", repAlum.Materials[0])
	}
}

func TestMeshGuardShackUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "guardbooth", "-preset", "modern"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "extra"},
		{"gen", "mesh", "guardbooth", "-o", out, "-preset", "unknown"},
		{"gen", "mesh", "guardbooth", "-preset", "vintage", "-o", out, "-finish", "marble"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "-width", "0.5"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "-depth", "12.0"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "-height", "1.0"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "-open", "1.5"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "-open", "-0.1"},
		{"gen", "mesh", "guardbooth", "-preset", "modern", "-o", out, "-gate-open"},
		{"gen", "mesh", "guardbooth", "-preset", "concrete-checkpoint", "-o", out, "-scale", "2"},
		{"gen", "mesh", "guardbooth", "-preset", "military", "-o", out, "-open", "0.5"},
		{"gen", "mesh", "guardbooth", "-preset", "toll", "-o", out, "-width", "3"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected error for args %v, got ExitOK", args)
		}
	}
}
