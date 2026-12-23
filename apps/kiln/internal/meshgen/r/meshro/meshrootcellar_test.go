package meshro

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

func TestMeshRootCellarAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		minSubmeshes   int
		expectMaterial string
	}{
		{"mound", 8, "clay_brick"},
		{"storm", 7, "bulkhead_steel"},
		{"vault", 7, "forged_iron"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "rootcellar",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh rootcellar %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrclResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lantern || !doc.Props || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundExpectedMat := false
			for _, m := range doc.Materials {
				if m == tc.expectMaterial {
					foundExpectedMat = true
					break
				}
			}
			if !foundExpectedMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectMaterial, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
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

			defW, defD, defH := mrclStyleDefaults(tc.name)
			built, _, err := mrclBuild(mrclOptions{
				Style:   tc.name,
				Width:   defW,
				Depth:   defD,
				Height:  defH,
				Open:    0,
				Lantern: true,
				Props:   true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mrclBuild %s: %v", tc.name, err)
			}
			mrclAssertMeshValid(t, tc.name, built)
		})
	}
}

func TestMeshRootCellarOpenDoorArticulation(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"mound", "storm", "vault"} {
		t.Run(style, func(t *testing.T) {
			closedPath := filepath.Join(dir, style+"_closed.glb")
			openPath := filepath.Join(dir, style+"_open.glb")

			var out1, err1 bytes.Buffer
			if code := Run([]string{"gen", "mesh", "rootcellar", "-style", style, "-open", "0", "-o", closedPath}, nil, &out1, &err1); code != ExitOK {
				t.Fatalf("closed %s failed: %s", style, err1.String())
			}
			var out2, err2 bytes.Buffer
			if code := Run([]string{"gen", "mesh", "rootcellar", "-style", style, "-open", "0.85", "-json", "-o", openPath}, nil, &out2, &err2); code != ExitOK {
				t.Fatalf("open %s failed: %s", style, err2.String())
			}

			var doc mrclResult
			if err := json.Unmarshal(out2.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal open json for %s: %v", style, err)
			}
			if math.Abs(doc.Open-0.85) > 1e-6 {
				t.Fatalf("%s open report mismatch: got %v", style, doc.Open)
			}

			closedBytes, err := os.ReadFile(closedPath)
			if err != nil {
				t.Fatalf("read closed %s: %v", style, err)
			}
			openBytes, err := os.ReadFile(openPath)
			if err != nil {
				t.Fatalf("read open %s: %v", style, err)
			}
			if bytes.Equal(closedBytes, openBytes) {
				t.Fatalf("%s -open 0.85 produced identical GLB to -open 0", style)
			}
			if _, err := gltf.Load(openBytes, nil); err != nil {
				t.Fatalf("gltf.Load open %s failed: %v", style, err)
			}

			defW, defD, defH := mrclStyleDefaults(style)
			built, _, err := mrclBuild(mrclOptions{
				Style:   style,
				Width:   defW,
				Depth:   defD,
				Height:  defH,
				Open:    0.85,
				Lantern: true,
				Props:   true,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("mrclBuild open %s: %v", style, err)
			}
			mrclAssertMeshValid(t, style+"_open", built)
		})
	}
}

func TestMeshRootCellarDimensionsTogglesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "rootcellar", "-style", "mound", "-seed", "99", "-open", "0.4", "-o", p1}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("det1 failed: %s", stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "rootcellar", "-style", "mound", "-seed", "99", "-open", "0.4", "-o", p2}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("det2 failed: %s", stderr.String())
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
		t.Fatalf("gen mesh rootcellar output is not deterministic for same seed")
	}

	// Toggle off lantern & props + custom dimensions
	pMinimal := filepath.Join(dir, "minimal.glb")
	stdout.Reset()
	stderr.Reset()
	code := Run([]string{
		"gen", "mesh", "rootcellar",
		"-style", "vault",
		"-width", "5.0",
		"-depth", "6.0",
		"-height", "3.5",
		"-lantern=false",
		"-props=false",
		"-json",
		"-o", pMinimal,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("minimal vault failed: %s", stderr.String())
	}
	var doc mrclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal minimal json: %v", err)
	}
	if doc.Lantern || doc.Props || doc.Width != 5.0 || doc.Depth != 6.0 || doc.Height != 3.5 {
		t.Fatalf("unexpected minimal doc: %+v", doc)
	}
	for _, m := range doc.Materials {
		if m == "lantern_glow" {
			t.Fatalf("expected no lantern_glow when -lantern=false, got %v", doc.Materials)
		}
	}
}

func TestMeshRootCellarValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "rootcellar"}, "needs -o"},
		{"bad_ext", []string{"gen", "mesh", "rootcellar", "-o", filepath.Join(dir, "out.obj")}, ".glb"},
		{"bad_style", []string{"gen", "mesh", "rootcellar", "-style", "bunker", "-o", validOut}, "-style"},
		{"bad_open_neg", []string{"gen", "mesh", "rootcellar", "-open", "-0.1", "-o", validOut}, "-open"},
		{"bad_open_high", []string{"gen", "mesh", "rootcellar", "-open", "1.5", "-o", validOut}, "-open"},
		{"bad_width", []string{"gen", "mesh", "rootcellar", "-width", "-2", "-o", validOut}, "-width"},
		{"extra_arg", []string{"gen", "mesh", "rootcellar", "-o", validOut, "extra"}, "no positional arguments"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("%s expected failure, got ExitOK", tc.name)
			}
			combined := stderr.String() + stdout.String()
			if !strings.Contains(combined, tc.want) {
				t.Fatalf("%s expected %q in output, got %q", tc.name, tc.want, combined)
			}
		})
	}
}

func mrclAssertMeshValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch (pos=%d nrm=%d uv=%d)",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3 (%d)", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for i, p := range part.Mesh.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s non-finite position at %d: %v", label, part.Material.Name, i, p)
				}
			}
			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("%s part %s non-unit normal at %d: %v (len=%v)", label, part.Material.Name, i, n, l)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV at %d: %v", label, part.Material.Name, i, uv)
				}
			}
		}
	}
}
