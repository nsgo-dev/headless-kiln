package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenespline"
)

func writeTestInstancerPropGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("prop")
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "prop",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{
						{X: -0.5, Y: 0, Z: -0.5},
						{X: 0.5, Y: 0, Z: -0.5},
						{X: 0.5, Y: 0, Z: 0.5},
						{X: 0, Y: 1.5, Z: 0},
					},
					Indices: []uint32{0, 1, 2, 0, 1, 3, 1, 2, 3, 2, 0, 3},
				},
				Material: scenemodel.Material{
					Name:      "foliage",
					BaseColor: math3d.Vec4{X: 0.25, Y: 0.65, Z: 0.25, W: 1},
					Roughness: 0.7,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestInstancerCLISceneBatching(t *testing.T) {
	dir := t.TempDir()
	writeTestInstancerPropGLB(t, filepath.Join(dir, "models", "pine.glb"))

	scenePath := filepath.Join(dir, "woods.scene.yaml")
	sceneYAML := `version: 4
name: woods
layers:
  - name: main
    objects:
      - id: pine_a
        model: models/pine.glb
        x: 1
        posZ: 2
      - id: pine_b
        model: models/pine.glb
        x: 5
        posZ: 3
        rotY: 1.2
      - id: pine_c
        model: models/pine.glb
        x: 18
        posZ: 14
      - id: post_a
        mesh: box
        x: -2
        posZ: -2
      - id: post_b
        mesh: box
        x: -4
        posZ: -2
`
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatalf("write scene: %v", err)
	}

	outDir := filepath.Join(dir, "instanced")
	gltfOut := filepath.Join(dir, "woods_instanced.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"instancer", scenePath,
		"-out-dir", outDir,
		"-cell-size", "10",
		"-bin",
		"-layout", "trs",
		"-gltf", gltfOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln instancer exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc instancerResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode -json output: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "instancer" {
		t.Fatalf("unexpected envelope: ok=%v command=%q", doc.OK, doc.Command)
	}
	if doc.TotalInstances != 5 || doc.PrototypeCount != 2 {
		t.Fatalf("instances=%d prototypes=%d, want 5, 2", doc.TotalInstances, doc.PrototypeCount)
	}
	if doc.BeforeDrawCalls != 5 || doc.AfterDrawCalls != 2 {
		t.Fatalf("drawCalls %d -> %d, want 5 -> 2", doc.BeforeDrawCalls, doc.AfterDrawCalls)
	}
	if doc.BinBytes != 5*40 {
		t.Fatalf("BinBytes = %d, want %d", doc.BinBytes, 5*40)
	}

	rawManifest, err := os.ReadFile(filepath.Join(outDir, "instances.json"))
	if err != nil {
		t.Fatalf("read instances.json: %v", err)
	}
	var manifest scenespline.InstancerManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode instances.json: %v", err)
	}
	if manifest.Buffer == nil || manifest.Buffer.File != "instances.bin" || manifest.Buffer.StrideBytes != 40 {
		t.Fatalf("unexpected buffer metadata: %+v", manifest.Buffer)
	}

	binData, err := os.ReadFile(filepath.Join(outDir, "instances.bin"))
	if err != nil {
		t.Fatalf("read instances.bin: %v", err)
	}
	if len(binData) != 5*40 {
		t.Fatalf("instances.bin size = %d, want %d", len(binData), 5*40)
	}

	glbData, err := os.ReadFile(gltfOut)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	if len(glbData) < 20 || binary.LittleEndian.Uint32(glbData[0:4]) != 0x46546C67 {
		t.Fatalf("invalid GLB header")
	}
	if !strings.Contains(string(glbData), "EXT_mesh_gpu_instancing") {
		t.Fatal("exported GLB missing EXT_mesh_gpu_instancing")
	}
}

func TestInstancerCLIProcedural(t *testing.T) {
	dir := t.TempDir()
	protoPath := filepath.Join(dir, "bush.glb")
	writeTestInstancerPropGLB(t, protoPath)

	manifestPath := filepath.Join(dir, "out", "custom.json")
	gltfPath := filepath.Join(dir, "out", "bush_instanced.glb")

	runOnce := func() ([]byte, []byte, []byte) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"instancer",
			"-prototype", protoPath,
			"-count", "25",
			"-area", "24,18",
			"-min-dist", "1.0",
			"-scale-range", "0.8,1.5",
			"-yaw-random",
			"-seed", "7",
			"-cluster", "3",
			"-cell-size", "8",
			"-o", manifestPath,
			"-bin",
			"-layout", "mat4",
			"-gltf", gltfPath,
			"-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln instancer procedural exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc instancerResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode -json: %v", err)
		}
		if !doc.OK || doc.TotalInstances != 25 || doc.Layout != "mat4" || doc.BinBytes != 25*64 {
			t.Fatalf("unexpected procedural result: ok=%v total=%d layout=%q binBytes=%d", doc.OK, doc.TotalInstances, doc.Layout, doc.BinBytes)
		}
		mBytes, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatalf("read manifest: %v", err)
		}
		bBytes, err := os.ReadFile(filepath.Join(filepath.Dir(manifestPath), "instances.bin"))
		if err != nil {
			t.Fatalf("read bin: %v", err)
		}
		gBytes, err := os.ReadFile(gltfPath)
		if err != nil {
			t.Fatalf("read glb: %v", err)
		}
		return mBytes, bBytes, gBytes
	}

	m1, b1, g1 := runOnce()
	m2, b2, g2 := runOnce()
	if !bytes.Equal(m1, m2) || !bytes.Equal(b1, b2) || !bytes.Equal(g1, g2) {
		t.Fatal("procedural CLI output is not deterministic across runs")
	}
}

func TestInstancerCLIValidationErrors(t *testing.T) {
	cases := [][]string{
		{"instancer"},
		{"instancer", "a.scene.yaml", "-prototype", "b.glb"},
		{"instancer", "-prototype", "b.glb", "-layout", "bad"},
		{"instancer", "-prototype", "b.glb", "-area", "-5,10"},
		{"instancer", "-prototype", "b.glb", "-gltf", "out.obj"},
		{"instancer", "-prototype", "b.glb", "-out-dir", "a", "-o", "b.json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
