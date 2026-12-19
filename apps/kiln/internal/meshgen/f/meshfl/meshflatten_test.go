package meshfl

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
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

func mfltWriteTestRockGLB(t *testing.T, path string) {
	t.Helper()
	// Segmented box spanning x in [-1, 1], y in [0.5, 2.5], z in [-1, 1].
	var positions []math3d.Vec3
	var indices []uint32
	ring := [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	const segs = 4
	for s := range segs + 1 {
		y := float32(0.5) + float32(s)/float32(segs)*2.0
		for _, xz := range ring {
			positions = append(positions, math3d.Vec3{X: xz[0], Y: y, Z: xz[1]})
		}
	}
	for s := range segs {
		r0 := uint32(s * 4)
		r1 := uint32((s + 1) * 4)
		for i := range uint32(4) {
			next := (i + 1) % 4
			indices = append(indices, r0+i, r0+next, r1+next, r0+i, r1+next, r1+i)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("rock")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rock": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "rock",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "granite",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Roughness: 0.85,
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
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshFlattenCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rock.glb")
	outPath := filepath.Join(dir, "rock-flat.glb")
	mfltWriteTestRockGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshflatten", inPath,
		"-axis", "y",
		"-side", "min",
		"-fraction", "0.25",
		"-strength", "1.0",
		"-falloff", "0.25",
		"-ground",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflatten exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshflatten" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed == 0 || doc.VerticesFlattened == 0 ||
		doc.Axis != "y" || doc.Side != "min" || !doc.Ground ||
		math.Abs(doc.PlaneCoord-1.0) > 1e-6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded minY == 0, got %v", doc.BoundsMin[1])
	}
	if doc.MaxDisplacement <= 0 {
		t.Fatalf("expected positive maxDisplacement, got %v", doc.MaxDisplacement)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with explicit -plane and -side both.
	outPlane := filepath.Join(dir, "rock-coplanar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshflatten", inPath,
		"-axis", "z",
		"-side", "both",
		"-plane", "0",
		"-o", outPlane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflatten plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlane) || !strings.Contains(stdout.String(), "side=both") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFlattenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rock.glb")
	outPath := filepath.Join(dir, "out.glb")
	mfltWriteTestRockGLB(t, inPath)

	cases := [][]string{
		{"meshflatten"},
		{"meshflatten", inPath},
		{"meshflatten", inPath, "-axis", "w", "-o", outPath},
		{"meshflatten", inPath, "-side", "top", "-o", outPath},
		{"meshflatten", inPath, "-plane", "NaN", "-o", outPath},
		{"meshflatten", inPath, "-plane", "Inf", "-o", outPath},
		{"meshflatten", inPath, "-fraction", "-0.1", "-o", outPath},
		{"meshflatten", inPath, "-fraction", "1.5", "-o", outPath},
		{"meshflatten", inPath, "-strength", "-0.1", "-o", outPath},
		{"meshflatten", inPath, "-strength", "1.2", "-o", outPath},
		{"meshflatten", inPath, "-falloff", "-0.2", "-o", outPath},
		{"meshflatten", inPath, "-falloff", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
