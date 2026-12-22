package mesho

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func moutWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		{n: math3d.Vec3{Z: 1}, verts: [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}}},
		{n: math3d.Vec3{Z: -1}, verts: [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}}},
		{n: math3d.Vec3{X: 1}, verts: [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: 0.5}}},
		{n: math3d.Vec3{X: -1}, verts: [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{n: math3d.Vec3{Y: 1}, verts: [4]math3d.Vec3{{X: -0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{n: math3d.Vec3{Y: -1}, verts: [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: -0.5, Z: 0.5}}},
	}
	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for k := range 4 {
			positions = append(positions, f.verts[k])
			normals = append(normals, f.n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "hero",
							BaseColor: math3d.Vec4{X: 0.3, Y: 0.5, Z: 0.8, W: 1},
							Roughness: 0.5,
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

func TestMeshOutlineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-outline.glb")
	moutWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshoutline", inPath,
		"-thickness", "0.04",
		"-color", "#141418",
		"-material", "cel_outline",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshoutline exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc moutResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshoutline" || doc.Output != outPath ||
		doc.InputTriangles != 12 || doc.OutlineTriangles != 12 || doc.OutputTriangles != 24 ||
		math.Abs(doc.Thickness-0.04) > 1e-9 || math.Abs(doc.EffectiveThickness-0.04) > 1e-9 ||
		doc.Color != "#141418" || doc.MaterialName != "cel_outline" || doc.ShellOnly {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	for axis := range 3 {
		if doc.BoundsAfterMax[axis] <= doc.BoundsBeforeMax[axis] {
			t.Fatalf("axis %d max did not expand: %v -> %v", axis, doc.BoundsBeforeMax[axis], doc.BoundsAfterMax[axis])
		}
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with -shell-only and -relative.
	outShell := filepath.Join(dir, "cube-shell.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshoutline", inPath,
		"-thickness", "0.02",
		"-relative",
		"-shell-only",
		"-o", outShell,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshoutline shell-only exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outShell) || !strings.Contains(stdout.String(), "12->12 tris") || !strings.Contains(stdout.String(), "shellOnly=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshOutlineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	moutWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshoutline"},
		{"meshoutline", inPath},
		{"meshoutline", inPath, "-thickness", "0", "-o", outPath},
		{"meshoutline", inPath, "-thickness", "-0.02", "-o", outPath},
		{"meshoutline", inPath, "-color", "badcolor", "-o", outPath},
		{"meshoutline", inPath, "extra.glb", "-o", outPath},
		{"meshoutline", inPath, "-weld-tol", "0", "-o", outPath},
		{"meshoutline", inPath, "-weld-tol", "-1e-5", "-o", outPath},
		{"meshoutline", inPath, "-color", "black", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshoutline", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input exit = %d, want ExitFailed; stderr=%s", code, stderr.String())
	}
	var fail clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &fail); err != nil || fail.OK || fail.Command != "meshoutline" || fail.Error == "" {
		t.Fatalf("unexpected failure json: err=%v doc=%+v raw=%s", err, fail, stdout.String())
	}
}

// TestMeshOutlineCLIOutline3DFlags runs meshoutline with the flags and defaults kiln outline3d had before it merged into meshoutline.
func TestMeshOutlineCLIOutline3DFlags(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-outline.glb")
	moutWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshoutline", inPath,
		"-thickness", "0.025",
		"-color", "1A1A24",
		"-material", "outline_hull",
		"-weld-tol", "1e-3",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshoutline exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc moutResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.InputTriangles != 12 || doc.OutlineTriangles != 12 || doc.OutputTriangles != 24 ||
		doc.Color != "#1a1a24" || doc.MaterialName != "outline_hull" || math.Abs(doc.EffectiveThickness-0.025) > 1e-9 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}
