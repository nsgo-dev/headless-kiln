package meshta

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

func mtanModWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type faceDef struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceDef{
		{n: math3d.Vec3{Z: 1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{n: math3d.Vec3{Z: -1}, p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		{n: math3d.Vec3{X: 1}, p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		{n: math3d.Vec3{X: -1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{n: math3d.Vec3{Y: 1}, p: [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		{n: math3d.Vec3{Y: -1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}} // glTF layout: V runs down the image, against +Y
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.p[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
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
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "pbr",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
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

func TestMeshTangentCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-tangents.glb")
	mtanModWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshtangent", inPath,
		"-weight", "angle",
		"-uv-channel", "0",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangent exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtanModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshtangent" || doc.Output != outPath ||
		doc.Submeshes != 1 || doc.Vertices != 24 || doc.Triangles != 12 ||
		doc.WeightMode != "angle" || doc.UVChannel != 0 ||
		doc.RightHandedCount != 24 || doc.LeftHandedCount != 0 ||
		doc.DegenerateUVCount != 0 || doc.AvgOrthogonalityError >= 1e-5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Meshes[0].Primitives) == 0 || len(parsed.Meshes[0].Primitives[0].Tangents) != 24 {
		t.Fatalf("expected 24 TANGENT entries in output GLB")
	}

	// Plain-text mode with -flip-handedness and -weight area.
	outFlipped := filepath.Join(dir, "cube-flipped.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshtangent", inPath,
		"-weight", "area",
		"-flip-handedness",
		"-recompute-normals",
		"-o", outFlipped,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangent plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFlipped) || !strings.Contains(stdout.String(), "-w=24") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	flippedBytes, err := os.ReadFile(outFlipped)
	if err != nil {
		t.Fatalf("read flipped glb: %v", err)
	}
	parsedFlip, err := gltf.Load(flippedBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load flipped: %v", err)
	}
	for i, tg := range parsedFlip.Meshes[0].Primitives[0].Tangents {
		l := math.Sqrt(float64(tg.X*tg.X + tg.Y*tg.Y + tg.Z*tg.Z))
		if math.Abs(l-1.0) > 1e-4 || tg.W != -1 {
			t.Fatalf("flipped tangent[%d] invalid: %+v", i, tg)
		}
	}
}

// TestMeshTangentCLIKeepsTangents checks -overwrite=false, which kiln meshtangents had before it was merged into meshtangent: a GLB whose submeshes already carry tangents keeps them byte for byte, and the report counts them as kept.
func TestMeshTangentCLIKeepsTangents(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	tangentized := filepath.Join(dir, "cube-flipped.glb")
	mtanModWriteTestCubeGLB(t, inPath)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshtangent", inPath, "-flip-handedness", "-o", tangentized}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangent exit %d, stderr=%s", code, stderr.String())
	}

	kept := filepath.Join(dir, "cube-kept.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshtangent", tangentized, "-overwrite=false", "-json", "-o", kept}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangent -overwrite=false exit %d, stderr=%s", code, stderr.String())
	}
	var doc mtanModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if doc.Submeshes != 1 || doc.KeptSubmeshes != 1 || doc.RightHandedCount != 0 || doc.LeftHandedCount != 0 {
		t.Fatalf("-overwrite=false report = %+v, want the one submesh kept and none computed", doc)
	}
	tangents := func(path string) []math3d.Vec4 {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		return parsed.Meshes[0].Primitives[0].Tangents
	}
	before, after := tangents(tangentized), tangents(kept)
	if len(after) != 24 || !slices.Equal(before, after) {
		t.Fatalf("-overwrite=false changed the tangents: %v -> %v", before, after)
	}
	for i, tg := range after {
		if tg.W != -1 {
			t.Fatalf("kept tangent[%d] = %+v, want the flipped handedness the input had", i, tg)
		}
	}

	// The default recomputes them, back to +1 handedness.
	recomputed := filepath.Join(dir, "cube-recomputed.glb")
	if code := Run([]string{"meshtangent", tangentized, "-o", recomputed}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangent exit %d, stderr=%s", code, stderr.String())
	}
	for i, tg := range tangents(recomputed) {
		if tg.W != 1 {
			t.Fatalf("recomputed tangent[%d] = %+v, want +1 handedness", i, tg)
		}
	}
}

func TestMeshTangentCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mtanModWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshtangent"},
		{"meshtangent", inPath},
		{"meshtangent", inPath, inPath, "-o", outPath},
		{"meshtangent", inPath, "-weight", "bogus", "-o", outPath},
		{"meshtangent", inPath, "-uv-channel", "3", "-o", outPath},
		{"meshtangent", filepath.Join(dir, "missing.glb"), "-o", outPath},
	}
	for _, argv := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(argv, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected non-zero exit for %v", argv)
		}
	}
}
