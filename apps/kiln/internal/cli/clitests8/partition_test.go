package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTestPartitionLevelGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	mat := scenemodel.Material{
		Name:      "level_ground",
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.4, W: 1},
		Roughness: 0.7,
	}
	positions := []math3d.Vec3{
		{X: -1, Y: 0, Z: -1},
		{X: 1, Y: 0, Z: -1},
		{X: 1, Y: 0, Z: 1},
		{X: -1, Y: 0, Z: 1},
	}
	normals := []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}}
	uvs := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	indices := []uint32{0, 2, 1, 0, 3, 2}

	offsets := []struct {
		name string
		pos  math3d.Vec3
	}{
		{"tile_a", math3d.Vec3{X: 4, Y: 0, Z: 4}},
		{"tile_b", math3d.Vec3{X: 14, Y: 0, Z: 4}},
		{"tile_c", math3d.Vec3{X: 4, Y: 12, Z: 14}},
	}
	for i, o := range offsets {
		n := scene3d.NewNode(o.name)
		n.SetLocal(math3d.Transform{
			Pos:   o.pos,
			Rot:   math3d.QuatIdentity(),
			Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
		})
		_ = root.AddChild(n)
		b.Objects[o.name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   n,
			Object: o.name,
			Parts: []scenemodel.Part{{
				MeshID:     uint32(i + 1),
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				Material: mat,
			}},
		})
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB test level: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test level GLB: %v", err)
	}
}

func TestPartitionCLIGLB(t *testing.T) {
	dir := t.TempDir()
	levelPath := filepath.Join(dir, "level.glb")
	writeTestPartitionLevelGLB(t, levelPath)

	outDir := filepath.Join(dir, "chunks")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"partition", levelPath, "-out-dir", outDir, "-chunk-size", "10", "-mode", "2d", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln partition exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.PartitionResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode -json output: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "partition" {
		t.Fatalf("unexpected envelope: ok=%v command=%q", doc.OK, doc.Command)
	}
	if doc.Mode != "2d" || doc.ChunkSize != 10 || doc.ChunkCount != 3 || doc.TotalTriangles != 6 {
		t.Fatalf("unexpected manifest stats: mode=%q size=%v chunks=%d tris=%d", doc.Mode, doc.ChunkSize, doc.ChunkCount, doc.TotalTriangles)
	}

	manifestPath := filepath.Join(outDir, "chunks.json")
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read chunks.json: %v", err)
	}
	var manifest sceneperf.PartitionManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode chunks.json: %v", err)
	}
	if manifest.ChunkCount != 3 || len(manifest.Chunks) != 3 {
		t.Fatalf("chunks.json count = %d (len=%d), want 3", manifest.ChunkCount, len(manifest.Chunks))
	}

	for _, ch := range manifest.Chunks {
		glbPath := filepath.Join(outDir, ch.File)
		st, err := os.Stat(glbPath)
		if err != nil {
			t.Fatalf("missing chunk file %s: %v", glbPath, err)
		}
		if st.Size() == 0 || int(st.Size()) != ch.Bytes {
			t.Fatalf("chunk %s size = %d, manifest bytes = %d", ch.File, st.Size(), ch.Bytes)
		}
		// Verify every chunk GLB loads cleanly back through loadMeshInput.
		loaded, _, err := climesh.LoadMeshInput(glbPath)
		if err != nil || loaded == nil || loaded.Built == nil {
			t.Fatalf("reload chunk %s: err=%v", glbPath, err)
		}
	}
}

func TestPartitionCLISceneYAML3D(t *testing.T) {
	dir := t.TempDir()
	tilePath := filepath.Join(dir, "tile.glb")
	writeTestPartitionLevelGLB(t, tilePath)

	scenePath := filepath.Join(dir, "world.scene.yaml")
	if err := os.WriteFile(scenePath, scenecore8.WrapModelYAML("world", "level_root", "tile.glb"), 0o644); err != nil {
		t.Fatalf("write scene.yaml: %v", err)
	}

	outDir := filepath.Join(dir, "chunks3d")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"partition", scenePath, "-out-dir", outDir, "-chunk-size", "10", "-mode", "3d", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln partition 3d exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.PartitionResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode -json output: %v", err)
	}
	if !doc.OK || doc.Mode != "3d" || doc.ChunkCount != 3 {
		t.Fatalf("unexpected 3D result: ok=%v mode=%q chunks=%d", doc.OK, doc.Mode, doc.ChunkCount)
	}
	for _, ch := range doc.Chunks {
		if len(ch.Cell) != 3 {
			t.Fatalf("chunk %s cell = %v, want 3 coords", ch.ID, ch.Cell)
		}
		if !strings.HasSuffix(ch.File, ".glb") || strings.Count(ch.ID, "_") != 3 {
			t.Fatalf("unexpected 3D chunk id/file: %q / %q", ch.ID, ch.File)
		}
	}
}

func TestPartitionCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"partition"},
		{"partition", "a.glb", "-chunk-size", "0", "-json"},
		{"partition", "a.glb", "-mode", "hex", "-json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: exit = %d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
