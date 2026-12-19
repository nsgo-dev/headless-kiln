package meshma

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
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

func mmasWriteTestMultiMatGLB(t *testing.T, path string) {
	t.Helper()
	triA := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	triB := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 2, Y: 0, Z: 0}, {X: 3, Y: 0, Z: 0}, {X: 2, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh:       triA,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "Body_Metal",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Metallic:  0.9,
							Roughness: 0.2,
						},
					},
					{
						Mesh:       triB,
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:        "Leaf_Foliage",
							BaseColor:   math3d.Vec4{X: 0.1, Y: 0.6, Z: 0.1, W: 1},
							Metallic:    0.0,
							Roughness:   0.8,
							DoubleSided: false,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshMatAssignCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-foliage.glb")
	mmasWriteTestMultiMatGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshmatassign", inPath,
		"-match", "foliage",
		"-rename", "Leaf_TwoSided",
		"-color", "#22aa44",
		"-alpha-mode", "mask",
		"-alpha-cutoff", "0.4",
		"-double-sided",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmatassign exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmasResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshmatassign" || doc.Output != outPath ||
		doc.MaterialsTotal != 2 || doc.MaterialsModified != 1 || doc.MaterialsCreated != 0 ||
		!slices.Equal(doc.ModifiedNames, []string{"Leaf_TwoSided"}) {
		t.Fatalf("unexpected json report: %+v", doc)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("parse output glb: %v", err)
	}
	if len(parsed.Materials) != 2 {
		t.Fatalf("expected 2 materials, got %d", len(parsed.Materials))
	}
	// Body_Metal untouched.
	if parsed.Materials[0].Name != "Body_Metal" || parsed.Materials[0].DoubleSided {
		t.Fatalf("Body_Metal unexpectedly modified: %+v", parsed.Materials[0])
	}
	// Leaf_Foliage updated.
	leaf := parsed.Materials[1]
	if leaf.Name != "Leaf_TwoSided" || leaf.AlphaMode != gltf.AlphaMask || !leaf.DoubleSided ||
		math.Abs(float64(leaf.AlphaCutoff-0.4)) > 1e-5 {
		t.Fatalf("Leaf_Foliage not updated as expected: %+v", leaf)
	}
}

func TestMeshMatAssignCLIHumanOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-gold.glb")
	mmasWriteTestMultiMatGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshmatassign", inPath,
		"-color", "#d9a441",
		"-metallic", "0.95",
		"-roughness", "0.22",
		"-emissive", "#442200",
		"-emissive-strength", "1.5",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmatassign exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "2/2 materials modified") {
		t.Fatalf("unexpected human output: %s", stdout.String())
	}
}

func TestMeshMatAssignCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	mmasWriteTestMultiMatGLB(t, inPath)

	usageCases := [][]string{
		{"meshmatassign"},
		{"meshmatassign", inPath, "-color", "#ffffff"},
		{"meshmatassign", inPath, "-o", outPath},
		{"meshmatassign", inPath, "-metallic", "1.5", "-o", outPath},
		{"meshmatassign", inPath, "-roughness", "-0.2", "-o", outPath},
		{"meshmatassign", inPath, "-alpha", "2.0", "-o", outPath},
		{"meshmatassign", inPath, "-alpha-cutoff", "-0.1", "-o", outPath},
		{"meshmatassign", inPath, "-emissive-strength", "-1", "-o", outPath},
		{"meshmatassign", inPath, "-alpha-mode", "invalid", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	failCases := [][]string{
		{"meshmatassign", inPath, "-color", "not-hex", "-o", outPath},
		{"meshmatassign", inPath, "-match", "does-not-exist", "-color", "#ffffff", "-o", outPath},
		{"meshmatassign", filepath.Join(dir, "missing.glb"), "-color", "#ffffff", "-o", outPath},
	}
	for _, args := range failCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", args, code, ExitFailed, stderr.String())
		}
	}
}
