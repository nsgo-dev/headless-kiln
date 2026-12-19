package clitests11

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeUnwrapTestCylinderGLB(t *testing.T, path string) {
	t.Helper()
	segs := 16
	var m render3d.Mesh
	for ring := range 2 {
		y := -1.0
		if ring == 1 {
			y = 1.0
		}
		for s := range segs {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			x := math.Sin(ang)
			z := math.Cos(ang)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(x), Y: 0, Z: float32(z)})
		}
	}
	for s := range segs {
		next := (s + 1) % segs
		b0, b1 := uint32(s), uint32(next)
		t0, t1 := uint32(segs+s), uint32(segs+next)
		m.Indices = append(m.Indices, b0, b1, t1, b0, t1, t0)
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("cyl")
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cyl": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "cyl",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "metal", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}},
				Mesh:       m,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestUnwrapCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cyl.glb")
	writeUnwrapTestCylinderGLB(t, inPath)

	// 1. Cylinder mode (default) + -json.
	outCyl := filepath.Join(dir, "cyl-unwrap.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"unwrap", inPath, "-o", outCyl, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln unwrap cylinder failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.UnwrapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "unwrap" {
		t.Fatalf("unexpected JSON envelope: ok=%v command=%q", doc.OK, doc.Command)
	}
	if doc.Mode != "cylinder" || doc.Axis != "y" || doc.Channel != 0 || doc.Triangles != 32 {
		t.Fatalf("unexpected cylinder report: %+v", doc.UVUnwrapReport)
	}
	if doc.SeamTrianglesFixed == 0 || doc.VerticesAfter <= doc.VerticesBefore {
		t.Fatalf("expected seam fix and vertex split: %+v", doc.UVUnwrapReport)
	}
	raw, err := os.ReadFile(outCyl)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives) == 0 || len(gdoc.Meshes[0].Primitives[0].TexCoords0) != doc.VerticesAfter {
		t.Fatalf("output GLB missing expected %d TEXCOORD_0 UVs", doc.VerticesAfter)
	}

	// 2. Sphere mode with -seam-angle and -tile.
	outSph := filepath.Join(dir, "cyl-sphere.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"unwrap", inPath,
		"-mode", "sphere",
		"-axis", "y",
		"-seam-angle", "45",
		"-tile", "2,1",
		"-o", outSph,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln unwrap sphere failed (code=%d): stderr=%s", code, stderr.String())
	}
	var docSph clirestored.UnwrapResult
	if err := json.Unmarshal(stdout.Bytes(), &docSph); err != nil {
		t.Fatalf("unmarshal sphere JSON: %v", err)
	}
	if docSph.Mode != "sphere" || docSph.SeamTrianglesFixed == 0 {
		t.Fatalf("unexpected sphere report: %+v", docSph.UVUnwrapReport)
	}

	// 3. Planar mode with -channel 1 and plain text output.
	outPlanar := filepath.Join(dir, "cyl-planar.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"unwrap", inPath,
		"-mode", "planar",
		"-axis", "z",
		"-tile", "2,3",
		"-channel", "1",
		"-o", outPlanar,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln unwrap planar failed (code=%d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=planar") {
		t.Fatalf("expected plain text summary with mode=planar, got %q", stdout.String())
	}

	// 4. Invalid flag errors return ExitUsage.
	invalidCases := [][]string{
		{"unwrap"},
		{"unwrap", inPath}, // missing required -o
		{"unwrap", inPath, "-mode", "cube", "-o", outCyl},
		{"unwrap", inPath, "-axis", "w", "-o", outCyl},
		{"unwrap", inPath, "-tile", "0", "-o", outCyl},
		{"unwrap", inPath, "-tile", "bad", "-o", outCyl},
		{"unwrap", inPath, "-tile-size", "-1", "-o", outCyl},
		{"unwrap", inPath, "-channel", "2", "-o", outCyl},
		{"unwrap", inPath, "-o", filepath.Join(dir, "out.txt")},
	}
	for _, args := range invalidCases {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, got, clicore.ExitUsage)
		}
	}
}
