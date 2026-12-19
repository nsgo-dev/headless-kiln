package clitests5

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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func fscaTestWriteGLB(t *testing.T, path string, minP, maxP [3]float32) {
	t.Helper()
	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]
	positions := []math3d.Vec3{
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	normals := []math3d.Vec3{
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		4, 5, 6, 4, 6, 7,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				Material:   scenemodel.Material{Roughness: 0.5},
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestFitScaleCLIJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	fscaTestWriteGLB(t, inPath, [3]float32{2, 4, -3}, [3]float32{6, 12, 1}) // 4 x 8 x 4

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"fitscale", "-height", "1.8", "-yaw", "90", "-o", outPath, "-json", inPath}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("fitscale exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.FscaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "fitscale" {
		t.Fatalf("unexpected result header: %+v", doc.JSONResult)
	}
	if math.Abs(doc.BoundsAfter.Size[1]-1.8) > 1e-4 {
		t.Fatalf("expected height 1.8, got %v", doc.BoundsAfter.Size[1])
	}
	if math.Abs(doc.BoundsAfter.Min[1]) > 1e-4 {
		t.Fatalf("expected grounded minY 0, got %v", doc.BoundsAfter.Min[1])
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output GLB at %s: %v", outPath, err)
	}
}

func TestFitScaleCLIFitBoxStretchAndCenterY(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	fscaTestWriteGLB(t, inPath, [3]float32{0, 2, 0}, [3]float32{1, 4, 2})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"fitscale", "-fit-box", "2,3,4", "-stretch", "-center-y", "-o", outPath, "-json", inPath}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("fitscale exit %d, stderr=%s", code, stderr.String())
	}

	var doc clirestored.FscaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if math.Abs(doc.BoundsAfter.Size[0]-2.0) > 1e-4 ||
		math.Abs(doc.BoundsAfter.Size[1]-3.0) > 1e-4 ||
		math.Abs(doc.BoundsAfter.Size[2]-4.0) > 1e-4 {
		t.Fatalf("unexpected stretched size: %v", doc.BoundsAfter.Size)
	}
	centerY := 0.5 * (doc.BoundsAfter.Min[1] + doc.BoundsAfter.Max[1])
	if math.Abs(centerY) > 1e-4 {
		t.Fatalf("expected centerY=0, got %v", centerY)
	}
}

func TestFitScaleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	fscaTestWriteGLB(t, inPath, [3]float32{0, 0, 0}, [3]float32{1, 1, 1})

	cases := []struct {
		name string
		args []string
	}{
		{"missing input", []string{"fitscale", "-o", outPath}},
		{"missing -o", []string{"fitscale", inPath}},
		{"stretch without fit-box", []string{"fitscale", "-stretch", "-o", outPath, inPath}},
		{"explicit ground and center-y", []string{"fitscale", "-ground=true", "-center-y", "-o", outPath, inPath}},
		{"conflicting height and fit", []string{"fitscale", "-height", "2", "-fit", "1", "-o", outPath, inPath}},
		{"bad fit-box", []string{"fitscale", "-fit-box", "2,3", "-o", outPath, inPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", clicore.ExitUsage, code, stderr.String())
			}
		})
	}
}
