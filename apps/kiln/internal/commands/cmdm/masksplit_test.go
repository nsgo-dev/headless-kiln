package cmdm

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mskpCLIWriteBoxGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		// Top (+Y)
		{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
		// Bottom (-Y)
		{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
		// Front (+Z)
		{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1},
		// Back (-Z)
		{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0},
		// Right (+X)
		{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1},
		// Left (-X)
		{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0},
	}
	var indices []uint32
	for f := uint32(0); f < 6; f++ {
		b := f * 4
		indices = append(indices, b, b+1, b+2, b, b+2, b+3)
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh:       render3d.Mesh{Positions: positions, Indices: indices},
				Material:   scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
}

func TestMaskSplitCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	mskpCLIWriteBoxGLB(t, inPath)

	t.Run("json output and glb roundtrip", func(t *testing.T) {
		outPath := filepath.Join(dir, "split_alpine.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"masksplit", inPath,
			"-preset", "alpine",
			"-steep-angle", "35",
			"-low-pct", "0.2",
			"-high-pct", "0.72",
			"-overhang-angle", "105",
			"-o", outPath,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc mskpResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "masksplit" {
			t.Fatalf("unexpected header: ok=%v cmd=%q", doc.OK, doc.Command)
		}
		if doc.TotalTriangles != 12 || doc.MaterialCount != 3 || doc.Bytes <= 0 {
			t.Errorf("unexpected report: %+v", doc.MaskSplitReport)
		}

		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read output glb: %v", err)
		}
		gdoc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load: %v", err)
		}
		if len(gdoc.Materials) != 3 {
			t.Errorf("expected 3 materials, got %d", len(gdoc.Materials))
		}
	})

	t.Run("text output mossy-ruin", func(t *testing.T) {
		outPath := filepath.Join(dir, "split_ruin.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"masksplit", inPath,
			"-preset", "mossy-ruin",
			"-o", outPath,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "mossy-ruin") || !strings.Contains(stdout.String(), "weathered_stone") {
			t.Errorf("unexpected stdout: %s", stdout.String())
		}
	})

	t.Run("usage errors", func(t *testing.T) {
		cases := [][]string{
			{"masksplit"},
			{"masksplit", inPath},
			{"masksplit", inPath, "-o", filepath.Join(dir, "bad.obj")},
			{"masksplit", inPath, "-preset", "bogus", "-o", filepath.Join(dir, "x.glb")},
			{"masksplit", inPath, "-low-pct", "0.8", "-high-pct", "0.2", "-o", filepath.Join(dir, "x.glb")},
			{"masksplit", inPath, "-steep-angle", "120", "-overhang-angle", "90", "-o", filepath.Join(dir, "x.glb")},
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
				t.Errorf("Run(%v) = %d, want ExitUsage (%d)", args, code, ExitUsage)
			}
		}
	})
}
