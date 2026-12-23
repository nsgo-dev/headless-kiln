package meshsa

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshSailboatAllStylesAndGLBValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"sloop", 12},
		{"ketch", 12},
		{"cutter", 12},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sailboat",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh sailboat %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mslbtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Sails || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Width < 2.0 || doc.Depth < 8.0 || doc.Height < 9.0 {
				t.Fatalf("%s default dimensions unexpectedly small: w=%.3f d=%.3f h=%.3f", tc.name, doc.Width, doc.Depth, doc.Height)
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
		})
	}
}

func TestMeshSailboatGeometryAttributes(t *testing.T) {
	for _, style := range []string{"sloop", "ketch", "cutter"} {
		built, rep, err := mslbtBuild(mslbtOptions{
			Style:  style,
			Width:  3.4,
			Depth:  11.0,
			Height: 13.5,
			Sails:  true,
			Lit:    true,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("mslbtBuild %s: %v", style, err)
		}
		if math.Abs(rep.Width-3.4) > 1e-3 || math.Abs(rep.Depth-11.0) > 1e-3 || math.Abs(rep.Height-13.5) > 1e-3 {
			t.Fatalf("%s scaled dimensions mismatch: w=%.4f d=%.4f h=%.4f", style, rep.Width, rep.Depth, rep.Height)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s not grounded after scaling: boundsMin=%v", style, rep.BoundsMin)
		}
		for _, d := range built.Drawables {
			for _, part := range d.Parts {
				nVerts := uint32(len(part.Mesh.Positions))
				if nVerts == 0 || len(part.Mesh.Indices) == 0 {
					t.Fatalf("%s part %s has empty geometry", style, part.Material.Name)
				}
				if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
					t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
				}
				if len(part.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
				}
				for _, idx := range part.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
					}
				}
				for _, v := range part.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("%s part %s non-finite vertex %v", style, part.Material.Name, v)
					}
				}
				for _, uv := range part.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %s non-finite UV %v", style, part.Material.Name, uv)
					}
				}
				for _, n := range part.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
					}
				}
			}
		}
	}
}

func TestMeshSailboatSailsAndLitVariations(t *testing.T) {
	// Sails=true vs Sails=false.
	_, fullRep, err := mslbtBuild(mslbtOptions{Style: "ketch", Sails: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareRep, err := mslbtBuild(mslbtOptions{Style: "ketch", Sails: false, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare rigging tris (%d) < full sails tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}
	if bareRep.Submeshes >= fullRep.Submeshes {
		t.Fatalf("expected bare submeshes (%d) < full submeshes (%d)", bareRep.Submeshes, fullRep.Submeshes)
	}

	// Lit=true vs Lit=false emissive verification.
	litBuilt, _, err := mslbtBuild(mslbtOptions{Style: "sloop", Sails: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := mslbtBuild(mslbtOptions{Style: "sloop", Sails: true, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}

	mslbtCheckEmissive := func(b *scenemodel.Built, wantLit bool) {
		found := map[string]bool{}
		for _, part := range b.Drawables[0].Parts {
			name := part.Material.Name
			if name == "portlight_glass" || name == "nav_port" || name == "nav_starboard" {
				found[name] = true
				e := part.Material.Emissive
				sum := float64(e.X + e.Y + e.Z)
				if wantLit && sum <= 0.1 {
					t.Fatalf("expected emissive > 0 for %s when lit=true, got %v", name, e)
				}
				if !wantLit && sum > 1e-6 {
					t.Fatalf("expected zero emissive for %s when lit=false, got %v", name, e)
				}
			}
		}
		if len(found) != 3 {
			t.Fatalf("expected portlight_glass, nav_port, nav_starboard materials, found %v", found)
		}
	}
	mslbtCheckEmissive(litBuilt, true)
	mslbtCheckEmissive(unlitBuilt, false)
}

func TestMeshSailboatDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	var lastStdout string
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "sailboat", "-style", "cutter", "-sails=true", "-lit=false", "-seed", "99", "-o", out}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		lastStdout = stdout.String()
	}
	if !strings.Contains(lastStdout, outB) || !strings.Contains(lastStdout, "style=cutter") ||
		!strings.Contains(lastStdout, "sails=true") || !strings.Contains(lastStdout, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", lastStdout)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("deterministic build mismatch: lenA=%d lenB=%d", len(rawA), len(rawB))
	}
}

func TestMeshSailboatValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "sailboat"},
		{"gen", "mesh", "sailboat", "extra.glb", "-o", out},
		{"gen", "mesh", "sailboat", "-style", "galleon", "-o", out},
		{"gen", "mesh", "sailboat", "-width", "-1", "-o", out},
		{"gen", "mesh", "sailboat", "-width", "0.2", "-o", out},
		{"gen", "mesh", "sailboat", "-width", "55", "-o", out},
		{"gen", "mesh", "sailboat", "-depth", "0.1", "-o", out},
		{"gen", "mesh", "sailboat", "-height", "60", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
