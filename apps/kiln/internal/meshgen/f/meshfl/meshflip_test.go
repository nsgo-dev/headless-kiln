package meshfl

import (
	"bytes"
	"encoding/json"
	"math"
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

func mflpWriteTestInvertedBoxGLB(t *testing.T, path string) {
	t.Helper()
	half := float32(0.5)
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		// Inverted winding (CW from outside).
		m.Indices = append(m.Indices, base, base+2, base+1, base, base+3, base+2)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "box",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "clay",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1},
							Roughness: 0.7,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test inverted box glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test inverted box glb: %v", err)
	}
}

func TestMeshFlipCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "inverted.glb")
	outPath := filepath.Join(dir, "outward.glb")
	mflpWriteTestInvertedBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshflip", inPath,
		"-mode", "outward",
		"-weld-tol", "1e-5",
		"-recompute-normals",
		"-crease-deg", "60",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflip exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshflip" || doc.Output != outPath ||
		doc.TotalShells != 1 || doc.ShellsFlipped != 1 || doc.TrianglesFlipped != 12 ||
		!doc.RecomputeNormals || math.Abs(doc.SignedVolumeBefore+1.0) > 1e-4 || math.Abs(doc.SignedVolumeAfter-1.0) > 1e-4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with -mode flip.
	outFlipped := filepath.Join(dir, "flipped.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshflip", outPath,
		"-mode", "flip",
		"-o", outFlipped,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflip flip exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFlipped) || !strings.Contains(stdout.String(), "mode=flip") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFlipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "out.glb")
	mflpWriteTestInvertedBoxGLB(t, inPath)

	cases := [][]string{
		{"meshflip"},
		{"meshflip", inPath},
		{"meshflip", inPath, "-mode", "invalid", "-o", outPath},
		{"meshflip", inPath, "-weld-tol", "0", "-o", outPath},
		{"meshflip", inPath, "-weld-tol", "-1", "-o", outPath},
		{"meshflip", inPath, "-crease-deg", "-5", "-o", outPath},
		{"meshflip", inPath, "-crease-deg", "181", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
