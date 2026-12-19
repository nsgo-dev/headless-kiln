package meshtw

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

func mtwsWriteTestColumnGLB(t *testing.T, path string) {
	t.Helper()
	const steps = 6
	corners := [4][2]float32{
		{-0.5, -0.5},
		{0.5, -0.5},
		{0.5, 0.5},
		{-0.5, 0.5},
	}
	positions := make([]math3d.Vec3, 0, (steps+1)*4)
	for s := 0; s <= steps; s++ {
		y := float32(s) * 0.5
		for _, c := range corners {
			positions = append(positions, math3d.Vec3{X: c[0], Y: y, Z: c[1]})
		}
	}
	var indices []uint32
	for s := 0; s < steps; s++ {
		base := uint32(s * 4)
		next := uint32((s + 1) * 4)
		for c := range 4 {
			cNext := uint32((c + 1) % 4)
			indices = append(indices, base+uint32(c), base+cNext, next+cNext, base+uint32(c), next+cNext, next+uint32(c))
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("column")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"column": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "column",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "marble",
							BaseColor: math3d.Vec4{X: 0.85, Y: 0.85, Z: 0.82, W: 1},
							Roughness: 0.4,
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

func TestMeshTwistCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "column.glb")
	outPath := filepath.Join(dir, "column-twisted.glb")
	mtwsWriteTestColumnGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshtwist", inPath,
		"-axis", "y",
		"-angle", "180",
		"-limit-min", "0.1",
		"-limit-max", "0.9",
		"-curve", "smooth",
		"-center",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtwist exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtwsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshtwist" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed == 0 ||
		doc.Axis != "y" || math.Abs(doc.AngleDeg-180) > 1e-9 ||
		doc.Curve != "smooth" ||
		math.Abs(doc.LimitMin-0.1) > 1e-9 || math.Abs(doc.LimitMax-0.9) > 1e-9 ||
		!doc.Center || !doc.RecomputeNormals {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got %v", doc.MaxDisplacement)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 || math.Abs(doc.BoundsMax[1]-3.0) > 1e-5 {
		t.Fatalf("expected Y bounds [0, 3], got [%v, %v]", doc.BoundsMin[1], doc.BoundsMax[1])
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run along X with ease-in curve.
	outPlain := filepath.Join(dir, "column-x.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshtwist", inPath,
		"-axis", "x",
		"-angle", "90",
		"-curve", "ease-in",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtwist plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "axis=x") ||
		!strings.Contains(stdout.String(), "curve=ease-in") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTwistCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "column.glb")
	outPath := filepath.Join(dir, "out.glb")
	mtwsWriteTestColumnGLB(t, inPath)

	cases := [][]string{
		{"meshtwist"},
		{"meshtwist", inPath},
		{"meshtwist", inPath, "-axis", "w", "-o", outPath},
		{"meshtwist", inPath, "-angle", "5000", "-o", outPath},
		{"meshtwist", inPath, "-angle", "-5000", "-o", outPath},
		{"meshtwist", inPath, "-angle", "NaN", "-o", outPath},
		{"meshtwist", inPath, "-limit-min", "-0.1", "-o", outPath},
		{"meshtwist", inPath, "-limit-max", "1.2", "-o", outPath},
		{"meshtwist", inPath, "-limit-min", "0.6", "-limit-max", "0.4", "-o", outPath},
		{"meshtwist", inPath, "-limit-min", "0.5", "-limit-max", "0.5", "-o", outPath},
		{"meshtwist", inPath, "-curve", "bounce", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
