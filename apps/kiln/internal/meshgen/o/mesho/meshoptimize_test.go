package mesho

import (
	"bytes"
	"encoding/json"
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

func moptWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	const n = 12
	cols := n + 1
	vCount := cols * cols
	pos := make([]math3d.Vec3, vCount)
	nrm := make([]math3d.Vec3, vCount)
	uv := make([]math3d.Vec2, vCount)
	for y := range cols {
		for x := range cols {
			i := y*cols + x
			fx := float32(x) / float32(n)
			fy := float32(y) / float32(n)
			pos[i] = math3d.Vec3{X: fx * 2, Y: 0, Z: fy * 2}
			nrm[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
			uv[i] = math3d.Vec2{X: fx, Y: fy}
		}
	}

	tris := make([][3]uint32, 0, n*n*2)
	for y := range n {
		for x := range n {
			a := uint32(y*cols + x)
			b := uint32(y*cols + x + 1)
			c := uint32((y+1)*cols + x)
			d := uint32((y+1)*cols + x + 1)
			tris = append(tris, [3]uint32{a, c, b}, [3]uint32{b, c, d})
		}
	}

	var state uint64 = 2025
	for i := len(tris) - 1; i > 0; i-- {
		state = state*6364136223846793005 + 1442695040888963407
		j := int((state >> 33) % uint64(i+1))
		tris[i], tris[j] = tris[j], tris[i]
	}

	indices := make([]uint32, 0, len(tris)*3)
	for _, tri := range tris {
		indices = append(indices, tri[0], tri[1], tri[2])
	}

	m := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uv,
		Indices:   indices,
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("grid")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "grid",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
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

func TestMeshOptimizeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	outPath := filepath.Join(dir, "optimized.glb")
	moptWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshoptimize", inPath,
		"-cache=true",
		"-cache-size", "32",
		"-fetch=true",
		"-dedup=true",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshoptimize exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc moptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshoptimize" || doc.Output != outPath ||
		doc.Submeshes != 1 || doc.Triangles != 12*12*2 || doc.CacheSize != 32 ||
		!(doc.ACMRAfter < doc.ACMRBefore) || !(doc.ATVRAfter < doc.ATVRBefore) {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives[0].Positions) != 13*13 ||
		len(gdoc.Meshes[0].Primitives[0].Indices) != 12*12*2*3 {
		t.Fatalf("unexpected output glb primitive: pos=%d idx=%d",
			len(gdoc.Meshes[0].Primitives[0].Positions), len(gdoc.Meshes[0].Primitives[0].Indices))
	}

	// Plain text run.
	outPlain := filepath.Join(dir, "optimized_plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshoptimize", inPath,
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshoptimize plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "ACMR") || !strings.Contains(stdout.String(), "ATVR") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshOptimizeCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	outPath := filepath.Join(dir, "out.glb")
	moptWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"meshoptimize"},
		{"meshoptimize", inPath},
		{"meshoptimize", inPath, inPath, "-o", outPath},
		{"meshoptimize", inPath, "-cache-size", "4", "-o", outPath},
		{"meshoptimize", inPath, "-cache-size", "128", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should fail with ExitFailed and valid JSON when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshoptimize", filepath.Join(dir, "missing.glb"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing file exit %d, want %d", code, ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("expected failure JSON document, got %+v", failDoc)
	}
}
