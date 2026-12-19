package meshta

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

func mtprWriteTestPillarGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: -1, Y: 0, Z: -1},
		{X: 1, Y: 0, Z: -1},
		{X: 1, Y: 2, Z: -1},
		{X: -1, Y: 2, Z: -1},
		{X: -1, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 2, Z: 1},
		{X: -1, Y: 2, Z: 1},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pillar")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pillar": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "pillar",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.8,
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

func TestMeshTaperCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "pillar.glb")
	outPath := filepath.Join(dir, "pillar-tapered.glb")
	mtprWriteTestPillarGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshtaper", inPath,
		"-axis", "y",
		"-factor", "-0.5",
		"-limit-min", "0.1",
		"-limit-max", "0.9",
		"-curve", "smooth",
		"-lock-axis", "z",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtaper exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtprResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshtaper" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed == 0 ||
		doc.Axis != "y" || doc.Curve != "smooth" || doc.LockAxis != "z" ||
		math.Abs(doc.Factor-(-0.5)) > 1e-9 ||
		math.Abs(doc.LimitMin-0.1) > 1e-9 || math.Abs(doc.LimitMax-0.9) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement <= 0 {
		t.Fatalf("expected positive maxDisplacement, got %v", doc.MaxDisplacement)
	}
	// Z was locked so BoundsMin[2] and BoundsMax[2] remain -1 and 1.
	if math.Abs(doc.BoundsMin[2]-(-1)) > 1e-5 || math.Abs(doc.BoundsMax[2]-1) > 1e-5 {
		t.Fatalf("expected locked Z bounds [-1, 1], got [%v, %v]", doc.BoundsMin[2], doc.BoundsMax[2])
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with bulge curve.
	outBulge := filepath.Join(dir, "pillar-bulge.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshtaper", inPath,
		"-factor", "0.4",
		"-curve", "bulge",
		"-o", outBulge,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtaper plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBulge) || !strings.Contains(stdout.String(), "curve=bulge") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTaperCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "pillar.glb")
	outPath := filepath.Join(dir, "out.glb")
	mtprWriteTestPillarGLB(t, inPath)

	cases := [][]string{
		{"meshtaper"},
		{"meshtaper", inPath},
		{"meshtaper", inPath, "-axis", "w", "-o", outPath},
		{"meshtaper", inPath, "-factor", "NaN", "-o", outPath},
		{"meshtaper", inPath, "-factor", "Inf", "-o", outPath},
		{"meshtaper", inPath, "-curve", "cubic", "-o", outPath},
		{"meshtaper", inPath, "-limit-min", "-0.1", "-o", outPath},
		{"meshtaper", inPath, "-limit-max", "1.5", "-o", outPath},
		{"meshtaper", inPath, "-limit-min", "0.6", "-limit-max", "0.4", "-o", outPath},
		{"meshtaper", inPath, "-limit-min", "0.5", "-limit-max", "0.5", "-o", outPath},
		{"meshtaper", inPath, "-axis", "y", "-lock-axis", "y", "-o", outPath},
		{"meshtaper", inPath, "-lock-axis", "w", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
