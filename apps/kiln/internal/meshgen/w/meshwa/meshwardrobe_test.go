package meshwa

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

func TestMeshWardrobeAllStylesAndGeometryValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSub       int
		minHeight    float64
		expectMirror bool
	}{
		{name: "armoire", minSub: 8, minHeight: 2.0, expectMirror: false},
		{name: "victorian", minSub: 9, minHeight: 2.2, expectMirror: true},
		{name: "locker", minSub: 8, minHeight: 1.9, expectMirror: false},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "wardrobe",
				"-style", tc.name,
				"-open", "0.25",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh wardrobe %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwdrbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || math.Abs(doc.Open-0.25) > 1e-6 || doc.Seed != 42 {
				t.Fatalf("unexpected json report for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSub || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %.2f)", tc.name, doc.BoundsMax, tc.minHeight)
			}

			hasMirror := false
			for _, m := range doc.Materials {
				if m == "mirror_glass" {
					hasMirror = true
					break
				}
			}
			if hasMirror != tc.expectMirror {
				t.Fatalf("%s mirror_glass presence = %v, want %v (mats=%v)", tc.name, hasMirror, tc.expectMirror, doc.Materials)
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

			built, _, err := mwdrbBuild(mwdrbOptions{
				Style: tc.name,
				Open:  0.25,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mwdrbBuild %s: %v", tc.name, err)
			}
			mwdrbAssertValidBuilt(t, tc.name, built)
		})
	}
}

func mwdrbAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: built has no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if nVerts == 0 || len(part.Mesh.Indices) == 0 {
				t.Fatalf("%s part %s has empty mesh", label, part.Material.Name)
			}
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s index count %d not multiple of 3", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV %v", label, part.Material.Name, uv)
				}
			}
		}
	}
}

func TestMeshWardrobeOpenAngleAndCustomDimensions(t *testing.T) {
	closedBuilt, closedRep, err := mwdrbBuild(mwdrbOptions{
		Style: "armoire",
		Open:  0.0,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("closed build: %v", err)
	}
	mwdrbAssertValidBuilt(t, "armoire_closed", closedBuilt)

	openBuilt, openRep, err := mwdrbBuild(mwdrbOptions{
		Style: "armoire",
		Open:  0.85,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("open build: %v", err)
	}
	mwdrbAssertValidBuilt(t, "armoire_open", openBuilt)

	if openRep.Depth <= closedRep.Depth+0.25 {
		t.Fatalf("expected open doors to expand depth significantly: closed=%.4f open=%.4f", closedRep.Depth, openRep.Depth)
	}
	if math.Abs(closedRep.BoundsMin[1]) > 1e-5 || math.Abs(openRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("grounding failed: closed=%v open=%v", closedRep.BoundsMin, openRep.BoundsMin)
	}

	scaledBuilt, scaledRep, err := mwdrbBuild(mwdrbOptions{
		Style:  "locker",
		Width:  1.65,
		Depth:  0.95,
		Height: 2.50,
		Open:   0.40,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("scaled locker build: %v", err)
	}
	mwdrbAssertValidBuilt(t, "locker_scaled", scaledBuilt)
	if math.Abs(scaledRep.Width-1.65) > 1e-3 || math.Abs(scaledRep.Depth-0.95) > 1e-3 || math.Abs(scaledRep.Height-2.50) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: got (%.4f, %.4f, %.4f) want (1.65, 0.95, 2.50)",
			scaledRep.Width, scaledRep.Depth, scaledRep.Height)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled locker not grounded at y=0: boundsMin=%v", scaledRep.BoundsMin)
	}
}

func TestMeshWardrobeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, seed string) []byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "wardrobe",
			"-style", "victorian",
			"-open", "0.55",
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen mesh wardrobe failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=victorian") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return data
	}

	rawA := run(outA, "123")
	rawB := run(outB, "123")
	rawC := run(outC, "999")

	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-for-byte identical GLB for identical seed, lenA=%d lenB=%d", len(rawA), len(rawB))
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected distinct GLB output for different seeds")
	}
}

func TestMeshWardrobeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_output", args: []string{"gen", "mesh", "wardrobe"}},
		{name: "bad_style", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "-style", "baroque"}},
		{name: "open_negative", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "-open", "-0.1"}},
		{name: "open_above_one", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "-open", "1.2"}},
		{name: "width_too_small", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "-width", "0.2"}},
		{name: "depth_too_large", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "-depth", "9.0"}},
		{name: "height_too_small", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "-height", "0.3"}},
		{name: "extra_positional", args: []string{"gen", "mesh", "wardrobe", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
