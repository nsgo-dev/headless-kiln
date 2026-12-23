package meshdu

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

func TestMeshDungeonCellAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "medieval", minSubmeshes: 6},
		{name: "cage", minSubmeshes: 4},
		{name: "scifi", minSubmeshes: 5},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dungeoncell",
				"-style", tc.name,
				"-width", "3.4",
				"-depth", "3.1",
				"-height", "3.2",
				"-open", "0.25",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dungeoncell %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdgcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Seed != 42 ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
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

func TestMeshDungeonCellMeshValidityAndOpen(t *testing.T) {
	styles := []string{"medieval", "cage", "scifi"}
	for _, st := range styles {
		builtClosed, repClosed, err := mdgcBuild(mdgcOptions{
			style:  st,
			width:  3.2,
			depth:  3.0,
			height: 3.0,
			open:   0.0,
			seed:   7,
		})
		if err != nil {
			t.Fatalf("mdgcBuild %s closed: %v", st, err)
		}
		if repClosed.vertices == 0 || repClosed.triangles == 0 {
			t.Fatalf("style %s: empty mesh", st)
		}

		for _, dr := range builtClosed.Drawables {
			for _, part := range dr.Parts {
				nPos := len(part.Mesh.Positions)
				if nPos == 0 || len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s: mismatched attribute lengths", st, part.Material.Name)
				}
				if len(part.Mesh.Indices)%3 != 0 || len(part.Mesh.Indices) == 0 {
					t.Fatalf("style %s part %s: invalid index count %d", st, part.Material.Name, len(part.Mesh.Indices))
				}
				for _, p := range part.Mesh.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("style %s part %s: non-finite vertex %v", st, part.Material.Name, p)
					}
				}
				for _, n := range part.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("style %s part %s: non-unit normal %v (len=%v)", st, part.Material.Name, n, l)
					}
				}
				for _, uv := range part.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s: non-finite uv %v", st, part.Material.Name, uv)
					}
				}
				for _, idx := range part.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("style %s part %s: index %d out of range [0, %d)", st, part.Material.Name, idx, nPos)
					}
				}
			}
		}

		// Opening the cell door swings it outward toward +Z, extending boundsMax[2].
		_, repOpen, err := mdgcBuild(mdgcOptions{
			style:  st,
			width:  3.2,
			depth:  3.0,
			height: 3.0,
			open:   0.85,
			seed:   7,
		})
		if err != nil {
			t.Fatalf("mdgcBuild %s open: %v", st, err)
		}
		if repOpen.boundsMax[2] <= repClosed.boundsMax[2]+0.15 {
			t.Fatalf("style %s: expected open door to extend +Z bounds: closed=%v open=%v",
				st, repClosed.boundsMax[2], repOpen.boundsMax[2])
		}
	}

	// Deterministic byte-identical GLB output for identical arguments.
	dir := t.TempDir()
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")
	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dungeoncell",
			"-style", "medieval",
			"-open", "0.5",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=medieval") || !strings.Contains(stdout.String(), "open=0.50") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
}

func TestMeshDungeonCellUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dungeoncell"},
		{"gen", "mesh", "dungeoncell", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-width", "0", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "dungeoncell", "-open", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
