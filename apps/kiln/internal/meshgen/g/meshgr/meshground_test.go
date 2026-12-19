package meshgr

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

func mgndCLIWriteGLB(t *testing.T, path, name string, m render3d.Mesh) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: name,
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.6,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func mgndCLICubeMesh(minX, maxX, minY, maxY, minZ, maxZ float32) render3d.Mesh {
	pos := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ},
		{X: maxX, Y: minY, Z: minZ},
		{X: maxX, Y: maxY, Z: minZ},
		{X: minX, Y: maxY, Z: minZ},
		{X: minX, Y: minY, Z: maxZ},
		{X: maxX, Y: minY, Z: maxZ},
		{X: maxX, Y: maxY, Z: maxZ},
		{X: minX, Y: maxY, Z: maxZ},
	}
	idx := []uint32{
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Y: 1}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func mgndCLISlopedTerrainMesh(minX, maxX, minZ, maxZ, slopeX float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: slopeX * minX, Z: minZ},
			{X: maxX, Y: slopeX * maxX, Z: minZ},
			{X: maxX, Y: slopeX * maxX, Z: maxZ},
			{X: minX, Y: slopeX * minX, Z: maxZ},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
}

func TestMeshGroundCLIOperations(t *testing.T) {
	dir := t.TempDir()
	propPath := filepath.Join(dir, "prop.glb")
	terrainPath := filepath.Join(dir, "terrain.glb")
	outFlat := filepath.Join(dir, "flat.glb")
	outTerrain := filepath.Join(dir, "terrain-drop.glb")
	outConform := filepath.Join(dir, "terrain-conform.glb")

	mgndCLIWriteGLB(t, propPath, "cube", mgndCLICubeMesh(1.5, 2.5, 3.0, 4.0, -0.5, 0.5))
	mgndCLIWriteGLB(t, terrainPath, "slope", mgndCLISlopedTerrainMesh(-10, 10, -10, 10, 0.5))

	// 1. Flat ground drop with -sink, -center-xz, -json.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"meshground", propPath, "-o", outFlat, "-y", "0", "-sink", "-0.1", "-center-xz", "-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("flat drop failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc struct {
		OK                 bool       `json:"ok"`
		Command            string     `json:"command"`
		Mode               string     `json:"mode"`
		UsedTerrain        bool       `json:"usedTerrain"`
		ComponentsGrounded int        `json:"componentsGrounded"`
		Vertices           int        `json:"vertices"`
		Triangles          int        `json:"triangles"`
		MinDeltaY          float64    `json:"minDeltaY"`
		BoundsBeforeMin    [3]float64 `json:"boundsBeforeMin"`
		BoundsAfterMin     [3]float64 `json:"boundsAfterMin"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshground" || doc.Mode != "drop" || doc.UsedTerrain || doc.ComponentsGrounded != 1 {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if math.Abs(doc.MinDeltaY-(-3.1)) > 1e-4 || math.Abs(doc.BoundsAfterMin[1]-(-0.1)) > 1e-4 {
		t.Fatalf("unexpected delta/bounds: %+v", doc)
	}
	// Verify output GLB parses cleanly.
	raw, err := os.ReadFile(outFlat)
	if err != nil {
		t.Fatalf("read outFlat: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load outFlat: %v", err)
	}

	// 2. Terrain drop with -align-slope 1 (non-JSON text output).
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"meshground", propPath, "-o", outTerrain, "-terrain", terrainPath, "-align-slope", "1",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("terrain drop failed (code=%d): stderr=%s", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected non-empty stdout summary")
	}

	// 3. Terrain conform with -json.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"meshground", propPath, "-o", outConform, "-terrain", terrainPath, "-mode", "conform", "-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("terrain conform failed (code=%d): stderr=%s", code, stderr.String())
	}
	var confDoc struct {
		OK          bool   `json:"ok"`
		Mode        string `json:"mode"`
		UsedTerrain bool   `json:"usedTerrain"`
		TerrainHits int    `json:"terrainHits"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &confDoc); err != nil {
		t.Fatalf("unmarshal conform json: %v", err)
	}
	if !confDoc.OK || confDoc.Mode != "conform" || !confDoc.UsedTerrain || confDoc.TerrainHits != 8 {
		t.Fatalf("unexpected conform report: %+v", confDoc)
	}
}

func TestMeshGroundCLIErrors(t *testing.T) {
	dir := t.TempDir()
	propPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	mgndCLIWriteGLB(t, propPath, "cube", mgndCLICubeMesh(-0.5, 0.5, 1, 2, -0.5, 0.5))

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_input", []string{"meshground", "-o", outPath}, ExitUsage},
		{"missing_output", []string{"meshground", propPath}, ExitUsage},
		{"bad_mode", []string{"meshground", propPath, "-o", outPath, "-mode", "float"}, ExitUsage},
		{"bad_align_slope", []string{"meshground", propPath, "-o", outPath, "-align-slope", "2"}, ExitUsage},
		{"missing_file", []string{"meshground", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("args=%v: got exit code %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
