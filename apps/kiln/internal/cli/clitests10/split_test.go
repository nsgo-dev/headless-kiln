package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	code := cliassetgraph.Run([]string{"split", inPath, "-out-dir", outLoose, "-recenter", "-json"}, strings.NewReader(""), &stdout, &stderr)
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
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, got, clicore.ExitUsage, stderr.String())
		}
	}
}
