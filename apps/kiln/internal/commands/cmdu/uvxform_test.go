package cmdu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func uvxfWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	makeQuad := func(z float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -0.5, Y: -0.5, Z: z},
				{X: 0.5, Y: -0.5, Z: z},
				{X: 0.5, Y: 0.5, Z: z},
				{X: -0.5, Y: 0.5, Z: z},
			},
			Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
			UV2s:    []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		}
	}
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("mesh")
	root.AddChild(n)
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "quads",
				Node:   n,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeQuad(0.5),
						Material:   scenemodel.Material{Name: "mat0", BaseColor: math3d.Vec4{X: 1, Y: 0.2, Z: 0.2, W: 1}},
						MaterialID: 0,
					},
					{
						Mesh:       makeQuad(-0.5),
						Material:   scenemodel.Material{Name: "mat1", BaseColor: math3d.Vec4{X: 0.2, Y: 0.2, Z: 1, W: 1}},
						MaterialID: 1,
					},
				},
			},
		},
	}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"quads": n}
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func TestUVXformCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	uvxfWriteTestGLB(t, inPath)

	// 1. Scale 2,3 around default pivot (0.5,0.5) -> [-0.5,1.5] x [-1.0,2.0] with -json.
	outScale := filepath.Join(dir, "scaled.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"uvxform", inPath, "-scale", "2,3", "-o", outScale, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("uvxform -scale exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc uvxfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "uvxform" || doc.PrimitivesTransformed != 2 || doc.VerticesTransformed != 8 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.BoundsAfter.MinU-(-0.5)) > 1e-5 || math.Abs(doc.BoundsAfter.MaxU-1.5) > 1e-5 ||
		math.Abs(doc.BoundsAfter.MinV-(-1.0)) > 1e-5 || math.Abs(doc.BoundsAfter.MaxV-2.0) > 1e-5 {
		t.Fatalf("unexpected boundsAfter: %+v", doc.BoundsAfter)
	}

	// Verify GLB round-trip with gltf.Load.
	raw, err := os.ReadFile(outScale)
	if err != nil {
		t.Fatalf("read outScale: %v", err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(gd.Meshes) == 0 || len(gd.Meshes[0].Primitives) != 2 {
		t.Fatalf("expected 2 primitives in output GLB")
	}

	// 2. Material filter + channel 1 + uniform scale + text output.
	outMat := filepath.Join(dir, "mat0_ch1.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"uvxform", inPath, "-channel", "1", "-material", "0", "-scale", "4", "-pivot", "0,0", "-o", outMat}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("uvxform -material 0 exited %d: stderr=%s", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected non-empty text summary")
	}
	rawMat, err := os.ReadFile(outMat)
	if err != nil {
		t.Fatalf("read outMat: %v", err)
	}
	gdMat, err := gltf.Load(rawMat, nil)
	if err != nil {
		t.Fatalf("gltf.Load outMat: %v", err)
	}
	// Primitive 0 UV1 scaled to [0,4]; primitive 1 UV1 stays [0,1].
	maxU0, maxU1 := float32(-1e9), float32(-1e9)
	for _, uv := range gdMat.Meshes[0].Primitives[0].TexCoords1 {
		if uv.X > maxU0 {
			maxU0 = uv.X
		}
	}
	for _, uv := range gdMat.Meshes[0].Primitives[1].TexCoords1 {
		if uv.X > maxU1 {
			maxU1 = uv.X
		}
	}
	if math.Abs(float64(maxU0)-4.0) > 1e-5 || math.Abs(float64(maxU1)-1.0) > 1e-5 {
		t.Fatalf("material filter failed: prim0 maxU1=%v (want 4), prim1 maxU1=%v (want 1)", maxU0, maxU1)
	}

	// 3. Usage errors.
	badCases := []struct {
		name string
		args []string
	}{
		{"missing input", []string{"uvxform", "-o", outScale}},
		{"missing -o", []string{"uvxform", inPath}},
		{"bad ext", []string{"uvxform", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"bad channel", []string{"uvxform", inPath, "-channel", "2", "-o", outScale}},
		{"bad material", []string{"uvxform", inPath, "-material", "-2", "-o", outScale}},
		{"bad scale", []string{"uvxform", inPath, "-scale", "0", "-o", outScale}},
		{"bad offset", []string{"uvxform", inPath, "-offset", "1", "-o", outScale}},
		{"bad pivot", []string{"uvxform", inPath, "-pivot", "abc", "-o", outScale}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			got := Run(tc.args, nil, &outBuf, &errBuf)
			if got != ExitUsage {
				t.Fatalf("args %v exited %d, want ExitUsage (%d); stderr=%s", tc.args, got, ExitUsage, errBuf.String())
			}
		})
	}
}
