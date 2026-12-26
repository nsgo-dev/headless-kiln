package meshbe

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshBeehiveBoxAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"tiered-langstroth", 5},
		{"sheltered-skep", 6},
		{"topbar", 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "beehive",
				"-style", tc.name,
				"-seed", "17",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh beehive %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbhbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Finish != mbhbDefaultFinish ||
				doc.Tiers != mbhbDefaultTiers || !doc.Props || doc.Seed != 17 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes ||
				len(doc.Materials) != doc.Submeshes || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v bytes=%d",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials, doc.Bytes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 0.7 {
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

			built, _, err := mbhbBuild(mbhbOptions{
				Style:  map[string]string{"tiered-langstroth": "langstroth", "sheltered-skep": "skep", "topbar": "topbar"}[tc.name], // the builder has its own names
				Finish: mbhbDefaultFinish,
				Tiers:  mbhbDefaultTiers,
				Props:  true,
				Seed:   17,
			})
			if err != nil {
				t.Fatalf("mbhbBuild %s: %v", tc.name, err)
			}
			mbhbAssertValidBuilt(t, tc.name, built.Drawables)
		})
	}
}

func TestMeshBeehiveBoxFlagsFinishesAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare 2-tier vs 4-tier langstroth.
	_, lowRep, err := mbhbBuild(mbhbOptions{
		Style:  "langstroth",
		Finish: "cream",
		Tiers:  2,
		Props:  false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("2-tier build: %v", err)
	}
	_, tallRep, err := mbhbBuild(mbhbOptions{
		Style:  "langstroth",
		Finish: "cream",
		Tiers:  4,
		Props:  true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("4-tier build: %v", err)
	}
	if tallRep.BoundsMax[1] <= lowRep.BoundsMax[1] {
		t.Fatalf("expected 4-tier height (%.3f) > 2-tier height (%.3f)", tallRep.BoundsMax[1], lowRep.BoundsMax[1])
	}
	if tallRep.Triangles <= lowRep.Triangles {
		t.Fatalf("expected 4-tier+props tris (%d) > 2-tier bare tris (%d)", tallRep.Triangles, lowRep.Triangles)
	}

	// Verify custom -width, -depth, -height scaling and unit normals after non-uniform scale.
	scaledBuilt, scaledRep, err := mbhbBuild(mbhbOptions{
		Style:  "topbar",
		Finish: "sage",
		Width:  1.40,
		Depth:  0.85,
		Height: 1.25,
		Tiers:  3,
		Props:  true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	mbhbAssertValidBuilt(t, "scaled-topbar", scaledBuilt.Drawables)
	gotW := scaledRep.BoundsMax[0] - scaledRep.BoundsMin[0]
	gotH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	gotD := scaledRep.BoundsMax[2] - scaledRep.BoundsMin[2]
	if math.Abs(gotW-1.40) > 1e-3 || math.Abs(gotH-1.25) > 1e-3 || math.Abs(gotD-0.85) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: got (%.4f, %.4f, %.4f), want (1.40, 1.25, 0.85)", gotW, gotH, gotD)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled topbar not grounded: %v", scaledRep.BoundsMin)
	}

	// Verify all finishes via CLI text output.
	for _, fin := range []string{"cream", "sage", "honey", "weathered"} {
		outPath := filepath.Join(dir, "finish_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "beehive",
			"-style", "sheltered-skep",
			"-finish", fin,
			"-props=false",
			"-o", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
		outText := stdout.String()
		if !strings.Contains(outText, outPath) || !strings.Contains(outText, "finish="+fin) || !strings.Contains(outText, "props=false") {
			t.Fatalf("unexpected stdout for finish %s: %q", fin, outText)
		}
	}
}

func TestMeshBeehiveBoxDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "99"},
		{outB, "99"},
		{outC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "beehive", "-style", "sheltered-skep", "-seed", tc.seed, "-o", tc.out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed %s failed: %s", tc.seed, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshBeehiveBoxUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "hive.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-o", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth"}},
		{"bad-ext", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", filepath.Join(dir, "hive.obj")}},
		{"bad-style", []string{"gen", "mesh", "beehive", "-o", validOut, "-style", "modern"}},
		{"bad-finish", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "-finish", "neon"}},
		{"bad-tiers-low", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "-tiers", "1"}},
		{"bad-tiers-high", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "-tiers", "5"}},
		{"bad-width", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "-width", "-1"}},
		{"bad-depth", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "-depth", "99"}},
		{"bad-height", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "-height", "0.01"}},
		{"extra-arg", []string{"gen", "mesh", "beehive", "-style", "tiered-langstroth", "-o", validOut, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "beehive", "-json", "-style", "invalid", "-o", validOut}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json error: expected ExitUsage, got %d", code)
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "gen" || doc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", doc)
	}
}

func mbhbAssertValidBuilt(t *testing.T, label string, drawables []*scenemodel.Drawable) {
	t.Helper()
	for _, d := range drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch", label, part.Material.Name)
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3", label, part.Material.Name)
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}
