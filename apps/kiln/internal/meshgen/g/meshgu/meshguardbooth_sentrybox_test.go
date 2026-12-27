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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshSentryBoxAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		expectMat    string
	}{
		{"royal", 6, "brass_gold"},
		{"military", 6, "enamel_red"},
		{"stone", 5, "castle_stone"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{msnbCommand}, []string{
				"gen", "mesh", "guardbooth",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh guardbooth %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msnbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || !doc.Detail || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.expectMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 2.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := msnbBuild(msnbOptions{
				Style:  tc.name,
				Lit:    true,
				Detail: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("msnbBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshSentryBoxFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Compare -detail=true vs -detail=false across all styles.
	for _, style := range []string{"royal", "military", "stone"} {
		_, fullRep, err := msnbBuild(msnbOptions{Style: style, Lit: true, Detail: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s full build: %v", style, err)
		}
		_, bareRep, err := msnbBuild(msnbOptions{Style: style, Lit: true, Detail: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s bare build: %v", style, err)
		}
		if bareRep.Triangles >= fullRep.Triangles {
			t.Fatalf("%s expected detail=false tris (%d) < detail=true tris (%d)", style, bareRep.Triangles, fullRep.Triangles)
		}
	}

	// Verify -lit=true sets emissive glow and -lit=false turns emissive off.
	litBuilt, _, err := msnbBuild(msnbOptions{Style: "military", Lit: true, Detail: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := msnbBuild(msnbOptions{Style: "military", Lit: false, Detail: true, Seed: 1})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	msnbAssertGlowEmissive(t, litBuilt.Drawables[0].Parts, true)
	msnbAssertGlowEmissive(t, unlitBuilt.Drawables[0].Parts, false)

	// Verify custom dimensions propagate into bounds.
	_, tallRep, err := msnbBuild(msnbOptions{Style: "royal", Width: 2.0, Depth: 1.8, Height: 4.2, Lit: true, Detail: true, Seed: 1})
	if err != nil {
		t.Fatalf("tall build: %v", err)
	}
	if tallRep.BoundsMax[1] < 3.8 {
		t.Fatalf("expected taller royal sentry box >= 3.8m, got boundsMax=%v", tallRep.BoundsMax)
	}
	if tallRep.BoundsMax[0]-tallRep.BoundsMin[0] < 2.0 {
		t.Fatalf("expected wider royal sentry box >= 2.0m, got bounds=[%v, %v]", tallRep.BoundsMin, tallRep.BoundsMax)
	}

	// Verify byte-for-byte determinism for identical options and seed.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	if _, err := msnbWriteGLB(p1, msnbOptions{Style: "stone", Lit: true, Detail: true, Seed: 99}); err != nil {
		t.Fatalf("write det1: %v", err)
	}
	if _, err := msnbWriteGLB(p2, msnbOptions{Style: "stone", Lit: true, Detail: true, Seed: 99}); err != nil {
		t.Fatalf("write det2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("gen mesh guardbooth output not byte-for-byte deterministic")
	}
}

func msnbAssertGlowEmissive(t *testing.T, parts []scenemodel.Part, wantEmissive bool) {
	t.Helper()
	for _, p := range parts {
		if p.Material.Name != "emissive_glow" {
			continue
		}
		mag := p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
		if wantEmissive && mag <= 0.1 {
			t.Fatalf("expected emissive_glow to emit when lit=true, got %v", p.Material.Emissive)
		}
		if !wantEmissive && mag != 0 {
			t.Fatalf("expected emissive_glow to be zero when lit=false, got %v", p.Material.Emissive)
		}
		return
	}
	t.Fatalf("emissive_glow part not found")
}

func TestMeshSentryBoxValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "guardbooth"}, "needs -o"},
		{"bad_style", []string{"gen", "mesh", "guardbooth", "-o", outPath, "-style", "bunker"}, "-style must be"},
		{"negative_width", []string{"gen", "mesh", "guardbooth", "-o", outPath, "-width", "-1"}, "-width must be"},
		{"huge_height", []string{"gen", "mesh", "guardbooth", "-o", outPath, "-height", "99"}, "-height must be"},
		{"extra_arg", []string{"gen", "mesh", "guardbooth", "-o", outPath, "extra"}, "no positional arguments"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{msnbCommand}, tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("%s unexpectedly succeeded", tc.name)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s stderr=%q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
