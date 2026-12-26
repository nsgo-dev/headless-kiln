package clitests10

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeSplitTestGLB(t *testing.T, path string) {
	t.Helper()
	makeHardCube := func(cx, cy, cz, h float32) render3d.Mesh {
		type face struct {
			n math3d.Vec3
			p [4]math3d.Vec3
		}
		faces := []face{
			{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
			{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
			{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
			{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
			{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
			{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
		}
		var m render3d.Mesh
		for _, f := range faces {
			base := uint32(len(m.Positions))
			for _, pt := range f.p {
				m.Positions = append(m.Positions, math3d.Vec3{X: pt.X + cx, Y: pt.Y + cy, Z: pt.Z + cz})
				m.Normals = append(m.Normals, f.n)
				m.UVs = append(m.UVs, math3d.Vec2{X: 0.5, Y: 0.5})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
		return m
	}

	matStone := scenemodel.Material{Name: "stone", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}}
	matGold := scenemodel.Material{Name: "gold", BaseColor: math3d.Vec4{X: 0.9, Y: 0.75, Z: 0.2, W: 1}}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("kitbash")
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kitbash": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "kitbash",
			Parts: []scenemodel.Part{
				{MeshID: 1, MaterialID: 1, Material: matStone, Mesh: makeHardCube(-4, 2, 0, 1)},
				{MeshID: 2, MaterialID: 1, Material: matStone, Mesh: makeHardCube(0, 2, 0, 1)},
				{MeshID: 3, MaterialID: 2, Material: matGold, Mesh: makeHardCube(4, 2, 0, 1)},
			},
		}},
		Meshes:    3,
		Materials: 2,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestSplitCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "kitbash.glb")
	writeSplitTestGLB(t, inPath)

	// 1. Default -by loose with -recenter and -json.
	outLoose := filepath.Join(dir, "loose-out")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"split", inPath, "-out-dir", outLoose, "-recenter", "bottom", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln split -by loose failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res struct {
		OK       bool   `json:"ok"`
		Command  string `json:"command"`
		OutDir   string `json:"outDir"`
		Manifest string `json:"manifest"`
		authormeshsplit.MeshSplitReport
	}
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\nraw: %s", err, stdout.String())
	}
	if !res.OK || res.Command != "split" {
		t.Fatalf("unexpected envelope: ok=%v command=%q", res.OK, res.Command)
	}
	if res.Mode != authormeshsplit.MeshSplitLoose || res.PartsCount != 3 {
		t.Fatalf("mode=%q partsCount=%d, want loose, 3", res.Mode, res.PartsCount)
	}
	if _, err := os.Stat(filepath.Join(outLoose, "manifest.json")); err != nil {
		t.Fatalf("manifest.json missing: %v", err)
	}
	for _, p := range res.Parts {
		raw, err := os.ReadFile(filepath.Join(outLoose, p.File))
		if err != nil {
			t.Fatalf("read emitted %s: %v", p.File, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load(%s): %v", p.File, err)
		}
	}

	// 2. -by material with custom -prefix and human-readable output.
	outMat := filepath.Join(dir, "mat-out")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"split", inPath, "-out-dir", outMat, "-by", "material", "-prefix", "prop"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln split -by material failed (code=%d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "split 2 part(s)") {
		t.Errorf("unexpected stdout: %s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(outMat, "prop_stone.glb")); err != nil {
		t.Errorf("prop_stone.glb missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outMat, "prop_gold.glb")); err != nil {
		t.Errorf("prop_gold.glb missing: %v", err)
	}

	// 3. Usage errors.
	cases := [][]string{
		{"split"},
		{"split", inPath, "-by", "bogus"},
		{"split", inPath, "-min-tris", "0"},
		{"split", "-recenter", inPath},
		{"split", inPath, "-by", "part", "-weld-tol", "0.1"},
		{"split", inPath, "-weld-tol", "0"},
		{"split", inPath, "-min-size", "-1"},
		{"split", inPath, "-o", "out.png"},
		{"split", inPath, "-o", "out.glb", "-recenter", "center"},
		{"split", inPath, "-dry-run", "-out-dir", outMat},
		{"parts", "split", inPath},
		{"parts", "split", inPath, "-by", "island"},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, got, clicore.ExitUsage, stderr.String())
		}
	}
}

// splitTestBoxes is three boxes and a stray triangle in two objects, two of the boxes 0.5 mm apart.
func splitTestBoxes() string {
	var sb strings.Builder
	n := 0
	for _, b := range []struct {
		object        string
		x, y, z, half float64
	}{{"body", 0, 1, 0, 1}, {"body", 2.0005, 1, 0, 1}, {"body", 4, 0.5, 0, 0.5}, {"knob", -3, 2, 1, 0.25}} {
		if n == 0 || b.object == "knob" {
			fmt.Fprintf(&sb, "o %s\n", b.object)
		}
		for i := range 8 {
			at := func(bit int) float64 { return float64(i>>bit&1)*2*b.half - b.half }
			fmt.Fprintf(&sb, "v %g %g %g\n", b.x+at(0), b.y+at(1), b.z+at(2))
		}
		for _, q := range [][4]int{{1, 3, 4, 2}, {5, 6, 8, 7}, {1, 2, 6, 5}, {3, 7, 8, 4}, {1, 5, 7, 3}, {2, 4, 8, 6}} {
			fmt.Fprintf(&sb, "f %d %d %d %d\n", q[0]+n, q[1]+n, q[2]+n, q[3]+n)
		}
		n += 8
	}
	fmt.Fprintf(&sb, "v 9 0 0\nv 9.1 0 0\nv 9 0.1 0\nf %d %d %d\n", n+1, n+2, n+3)
	return sb.String()
}

// TestSplitTakesOverIslands holds split to what islands and parts split gave for the same boxes: the shells at each -weld-tol, and the bounds and triangles of what they wrote.
func TestSplitTakesOverIslands(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "boxes.obj")
	if err := os.WriteFile(in, []byte(splitTestBoxes()), 0o644); err != nil {
		t.Fatal(err)
	}
	type want struct {
		tris   int
		bounds [6]float64
	}
	for _, tc := range []struct {
		old, now string
		tris     []int
		file     string
		want     want
	}{
		{"islands", "-dry-run", []int{12, 12, 12, 12, 1}, "", want{}},
		{"islands -weld-tol 1e-3", "-dry-run -weld-tol 1e-3", []int{24, 12, 12, 1}, "", want{}},
		{"islands -min-size 0.9 -o", "-min-size 0.9 -o OUT/one.glb", []int{12, 12, 12}, "one.glb", want{36, [6]float64{-1, 0, -1, 4.5, 2, 1}}},
		{"islands -weld-tol 1e-3 -largest-only -center-each -out-dir", "-weld-tol 1e-3 -largest-only -recenter bottom -out-dir OUT", []int{24}, "boxes_001.glb", want{24, [6]float64{-2.00025, 0, -1, 2.00025, 2, 1}}},
		{"parts split -by part", "-by part -out-dir OUT", []int{36, 13}, "boxes_body.glb", want{36, [6]float64{-1, 0, -1, 4.5, 2, 1}}},
		{"parts split -by material", "-by material -out-dir OUT", []int{49}, "boxes_material_0.glb", want{49, [6]float64{-3.25, 0, -1, 9.1, 2.25, 1.25}}},
		{"parts split -by island -center-pivot center", "-by loose -recenter center -out-dir OUT", []int{12, 12, 12, 12, 1}, "boxes_001.glb", want{12, [6]float64{-0.25, -0.25, -0.25, 0.25, 0.25, 0.25}}},
	} {
		t.Run(tc.old, func(t *testing.T) {
			out := t.TempDir()
			args := append([]string{"split", in, "-json"}, strings.Fields(strings.ReplaceAll(tc.now, "OUT", filepath.ToSlash(out)))...)
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("kiln %v: exit %d\n%s\n%s", args, code, &stdout, &stderr)
			}
			var res authormeshsplit.MeshSplitReport
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
			var tris []int
			for _, p := range res.Parts {
				tris = append(tris, p.Triangles)
			}
			if !slices.Equal(tris, tc.tris) {
				t.Errorf("split %s: parts of %v triangles, %s gave %v", tc.now, tris, tc.old, tc.tris)
			}
			if tc.file == "" {
				return
			}
			raw, err := os.ReadFile(filepath.Join(out, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatal(err)
			}
			inf := math.Inf(1)
			got := want{0, [6]float64{inf, inf, inf, -inf, -inf, -inf}}
			for _, m := range doc.Meshes {
				for _, pr := range m.Primitives {
					got.tris += len(pr.Indices) / 3
					for _, p := range pr.Positions {
						for k, v := range [3]float32{p.X, p.Y, p.Z} {
							got.bounds[k], got.bounds[3+k] = min(got.bounds[k], float64(v)), max(got.bounds[3+k], float64(v))
						}
					}
				}
			}
			near := got.tris == tc.want.tris
			for k := range got.bounds {
				near = near && math.Abs(got.bounds[k]-tc.want.bounds[k]) < 1e-4
			}
			if !near {
				t.Errorf("split %s: %s holds %v, %s gave %v", tc.now, tc.file, got, tc.old, tc.want)
			}
		})
	}
}
