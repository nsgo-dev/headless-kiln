package meshtr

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

func TestMeshTrapdoorAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "cellar", minSubmeshes: 5},
		{name: "pit", minSubmeshes: 4},
		{name: "bunker", minSubmeshes: 6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "trapdoor",
				"-style", tc.name,
				"-width", "1.3",
				"-depth", "1.2",
				"-height", "0.6",
				"-open", "0.35",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh trapdoor %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtdrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("style %s: got %d submeshes, want >= %d", tc.name, doc.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: not grounded on y=0, boundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s: degenerate vertical bounds %v..%v", tc.name, doc.BoundsMin[1], doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshTrapdoorOpenSwingsDoorAndGeometryValid(t *testing.T) {
	for _, style := range []string{"cellar", "pit", "bunker"} {
		t.Run(style, func(t *testing.T) {
			closedBuilt, closedRep, err := mtdrBuild(mtdrOptions{
				Style:  style,
				Width:  1.2,
				Depth:  1.2,
				Height: 0.55,
				Open:   0.0,
				Seed:   3,
			})
			if err != nil {
				t.Fatalf("closed build: %v", err)
			}
			openBuilt, openRep, err := mtdrBuild(mtdrOptions{
				Style:  style,
				Width:  1.2,
				Depth:  1.2,
				Height: 0.55,
				Open:   0.85,
				Seed:   3,
			})
			if err != nil {
				t.Fatalf("open build: %v", err)
			}

			if openRep.BoundsMax[1] <= closedRep.BoundsMax[1]+0.05 {
				t.Fatalf("style %s: expected open door to raise boundsMax[1]: closed=%v open=%v",
					style, closedRep.BoundsMax[1], openRep.BoundsMax[1])
			}
			if math.Abs(openRep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: open door shifted ground minY=%v", style, openRep.BoundsMin[1])
			}

			mtdrAssertValidBuilt(t, style+"-closed", closedBuilt)
			mtdrAssertValidBuilt(t, style+"-open", openBuilt)
		})
	}
}

func TestMeshTrapdoorDeterministicOutput(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "trapdoor",
			"-style", "cellar",
			"-width", "1.4",
			"-depth", "1.1",
			"-height", "0.6",
			"-open", "0.5",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s failed (%d): %s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=cellar") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read %s: %v", out1, err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read %s: %v", out2, err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output for identical flags and seed")
	}
}

func TestMeshTrapdoorUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "trapdoor"}},
		{name: "extra_positional", args: []string{"gen", "mesh", "trapdoor", "-o", out, "extra"}},
		{name: "bad_style", args: []string{"gen", "mesh", "trapdoor", "-o", out, "-style", "spaceship"}},
		{name: "bad_width", args: []string{"gen", "mesh", "trapdoor", "-o", out, "-width", "0"}},
		{name: "bad_depth", args: []string{"gen", "mesh", "trapdoor", "-o", out, "-depth", "-1"}},
		{name: "bad_height", args: []string{"gen", "mesh", "trapdoor", "-o", out, "-height", "0"}},
		{name: "open_negative", args: []string{"gen", "mesh", "trapdoor", "-o", out, "-open", "-0.1"}},
		{name: "open_above_one", args: []string{"gen", "mesh", "trapdoor", "-o", out, "-open", "1.2"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want %d (stderr=%q)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}

func mtdrAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: empty scene", label)
	}
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			nPos := len(part.Mesh.Positions)
			if nPos == 0 || len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
				t.Fatalf("%s part %s: mismatched attribute lengths (pos=%d norm=%d uv=%d)",
					label, part.Material.Name, nPos, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 || len(part.Mesh.Indices) == 0 {
				t.Fatalf("%s part %s: invalid index count %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, p := range part.Mesh.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s: non-finite vertex %v", label, part.Material.Name, p)
				}
			}
			for _, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %s: non-unit normal %v (len=%v)", label, part.Material.Name, n, l)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s: non-finite uv %v", label, part.Material.Name, uv)
				}
			}
			for _, idx := range part.Mesh.Indices {
				if int(idx) >= nPos {
					t.Fatalf("%s part %s: index %d out of range [0, %d)", label, part.Material.Name, idx, nPos)
				}
			}
		}
	}
}
