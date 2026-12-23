package meshsh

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func mshdwWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type faceSpec struct {
		verts  [4]math3d.Vec3
		normal math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []faceSpec{
		{verts: [4]math3d.Vec3{v3(-1, -1, 1), v3(1, -1, 1), v3(1, 1, 1), v3(-1, 1, 1)}, normal: v3(0, 0, 1)},
		{verts: [4]math3d.Vec3{v3(1, -1, -1), v3(-1, -1, -1), v3(-1, 1, -1), v3(1, 1, -1)}, normal: v3(0, 0, -1)},
		{verts: [4]math3d.Vec3{v3(1, -1, 1), v3(1, -1, -1), v3(1, 1, -1), v3(1, 1, 1)}, normal: v3(1, 0, 0)},
		{verts: [4]math3d.Vec3{v3(-1, -1, -1), v3(-1, -1, 1), v3(-1, 1, 1), v3(-1, 1, -1)}, normal: v3(-1, 0, 0)},
		{verts: [4]math3d.Vec3{v3(-1, 1, 1), v3(1, 1, 1), v3(1, 1, -1), v3(-1, 1, -1)}, normal: v3(0, 1, 0)},
		{verts: [4]math3d.Vec3{v3(-1, -1, -1), v3(1, -1, -1), v3(1, -1, 1), v3(-1, -1, 1)}, normal: v3(0, -1, 0)},
	}
	makePart := func(subset []faceSpec, matName string, id uint32) scenemodel.Part {
		var pos, nrm []math3d.Vec3
		var uvs []math3d.Vec2
		var idx []uint32
		for _, f := range subset {
			base := uint32(len(pos))
			for k := range 4 {
				pos = append(pos, f.verts[k])
				nrm = append(nrm, f.normal)
				uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
			}
			idx = append(idx, base, base+1, base+2, base, base+2, base+3)
		}
		return scenemodel.Part{
			Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			MeshID:     id,
			MaterialID: id,
			Material:   scenemodel.Material{Name: matName},
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "prop",
			Parts: []scenemodel.Part{
				makePart(faces[:3], "steel", 0),
				makePart(faces[3:], "paint", 1),
			},
		}},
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

func TestMeshShadowCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outJSON := filepath.Join(dir, "prop-shadow.glb")
	mshdwWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshshadow", inPath,
		"-ratio", "1.0",
		"-bias", "0.02",
		"-material", "caster_mat",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshadow exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshdwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshshadow" || doc.Output != outJSON ||
		doc.InputSubmeshes != 2 || doc.OutputSubmeshes != 1 ||
		doc.InputVertices != 24 || doc.OutputVertices != 8 ||
		doc.InputTriangles != 12 || doc.OutputTriangles != 12 ||
		doc.VertexReductionPct <= 60.0 ||
		math.Abs(doc.Bias-0.02) > 1e-9 ||
		doc.InputBytes <= 0 || doc.OutputBytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) != 1 || len(g.Meshes[0].Primitives) != 1 {
		t.Fatalf("expected 1 mesh and 1 primitive, got %d meshes", len(g.Meshes))
	}
	if len(g.Materials) != 1 || g.Materials[0].Name != "caster_mat" {
		t.Fatalf("expected 1 material named caster_mat, got %+v", g.Materials)
	}

	// Plain-text invocation.
	outPlain := filepath.Join(dir, "prop-shadow-plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshshadow", inPath,
		"-ratio", "1.0",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshadow plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "submeshes 2->1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShadowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	mshdwWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshshadow"},
		{"meshshadow", inPath},
		{"meshshadow", inPath, "-ratio", "0", "-o", outPath},
		{"meshshadow", inPath, "-ratio", "1.5", "-o", outPath},
		{"meshshadow", inPath, "-target-tris", "-1", "-o", outPath},
		{"meshshadow", inPath, "-min-tris", "0", "-o", outPath},
		{"meshshadow", inPath, "-weld-tol", "-0.1", "-o", outPath},
		{"meshshadow", inPath, "-bias", "0.9", "-o", outPath},
		{"meshshadow", inPath, "-min-part-tris", "-5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file with -json returns ExitFailed and valid JSON envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshshadow", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input exit %d, want %d", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "meshshadow" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
