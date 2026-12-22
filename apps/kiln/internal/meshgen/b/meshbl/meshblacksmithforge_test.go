package meshbl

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

func TestMeshBlacksmithForgeStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mblsfStyleMedieval, 10},
		{mblsfStyleDwarven, 10},
		{mblsfStyleField, 8},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "blacksmithforge",
				"-style", tc.name,
				"-width", "2.4",
				"-depth", "1.5",
				"-height", "3.2",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mblsfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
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

			built, _, err := mblsfBuildScene(mblsfOptions{
				Style:    tc.name,
				Material: mblsfResolveMaterial(tc.name, ""),
				Width:    2.4,
				Depth:    1.5,
				Height:   3.2,
				Lit:      true,
				Bellows:  true,
				Tools:    true,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mblsfBuildScene(%s): %v", tc.name, err)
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
							t.Fatalf("style %s part %s: index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBlacksmithForgeDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	run := func(out string, extra ...string) mblsfResult {
		t.Helper()
		args := append([]string{"gen", "mesh", "blacksmithforge", "-out", out, "-json"}, extra...)
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("command failed (%v): exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc mblsfResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		return doc
	}

	docA := run(outA, "-style", "medieval", "-material", "brick", "-seed", "42")
	docB := run(outB, "-style", "medieval", "-material", "brick", "-seed", "42")
	docC := run(outC, "-style", "medieval", "-material", "brick", "-seed", "99")

	if docA.Material != mblsfMatBrick {
		t.Fatalf("expected material=brick, got %q", docA.Material)
	}
	if docB.Vertices != docA.Vertices || docB.Triangles != docA.Triangles {
		t.Fatalf("expected identical counts for same seed: %+v vs %+v", docA, docB)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLBs for different seeds")
	}
	if docC.Vertices != docA.Vertices {
		t.Fatalf("same topology should keep vertex count stable: %d vs %d", docA.Vertices, docC.Vertices)
	}

	outUnlit := filepath.Join(dir, "unlit.glb")
	docUnlit := run(outUnlit, "-style", "dwarven", "-lit=false", "-bellows=false", "-tools=false")
	if docUnlit.Lit || docUnlit.HasEmissive {
		t.Fatalf("expected unlit forge to have lit=false and hasEmissive=false, got %+v", docUnlit)
	}
	if docUnlit.Bellows || docUnlit.Tools {
		t.Fatalf("expected bellows=false and tools=false, got %+v", docUnlit)
	}

	outFull := filepath.Join(dir, "full.glb")
	docFull := run(outFull, "-style", "dwarven", "-lit=true", "-bellows=true", "-tools=true")
	if docFull.Triangles <= docUnlit.Triangles {
		t.Fatalf("expected full forge with bellows and tools to have more triangles (%d) than stripped (%d)", docFull.Triangles, docUnlit.Triangles)
	}
}

func TestMeshBlacksmithForgeValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing out", []string{"gen", "mesh", "blacksmithforge"}, "-out"},
		{"bad style", []string{"gen", "mesh", "blacksmithforge", "-out", out, "-style", "cyberpunk"}, "-style"},
		{"bad material", []string{"gen", "mesh", "blacksmithforge", "-out", out, "-material", "mithril"}, "-material"},
		{"width too small", []string{"gen", "mesh", "blacksmithforge", "-out", out, "-width", "0.2"}, "-width"},
		{"depth too large", []string{"gen", "mesh", "blacksmithforge", "-out", out, "-depth", "9.0"}, "-depth"},
		{"height too small", []string{"gen", "mesh", "blacksmithforge", "-out", out, "-height", "0.5"}, "-height"},
		{"positional arg", []string{"gen", "mesh", "blacksmithforge", "-out", out, "extra"}, "positional"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected failure for %s, got ExitOK", tc.name)
			}
			msg := stderr.String() + stdout.String()
			if !strings.Contains(msg, tc.want) {
				t.Fatalf("expected error mentioning %q, got: %s", tc.want, msg)
			}
		})
	}
}
