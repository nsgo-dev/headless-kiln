package authormeshuvcopy

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func muvcpyMakeQuadMesh(uv0, uv1 []math3d.Vec2) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs:     uv0,
		UV2s:    uv1,
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func muvcpyExportTestGLB(t *testing.T, parts []scenemodel.Part) []byte {
	t.Helper()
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
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	return glb
}

func muvcpyExtractBIN(t *testing.T, glb []byte) []byte {
	t.Helper()
	if len(glb) < 20 {
		t.Fatalf("glb too short: %d", len(glb))
	}
	totalLen := int(binary.LittleEndian.Uint32(glb[8:12]))
	offset := 12
	for offset+8 <= totalLen {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		data := glb[offset : offset+chunkLen]
		offset += chunkLen
		if chunkType == muvcpyChunkBIN {
			return data
		}
	}
	t.Fatalf("GLB has no BIN chunk")
	return nil
}

func muvcpyPrimAttrs(t *testing.T, glb []byte, meshIdx, primIdx int) map[string]int {
	t.Helper()
	c, err := muvcpyUnpackGLB(glb)
	if err != nil {
		t.Fatalf("unpack glb: %v", err)
	}
	var meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
		} `json:"primitives"`
	}
	if err := json.Unmarshal(c.doc["meshes"], &meshes); err != nil {
		t.Fatalf("unmarshal meshes: %v", err)
	}
	return meshes[meshIdx].Primitives[primIdx].Attributes
}

func TestMeshUVCopyCopyUV0ToUV1(t *testing.T) {
	uv0 := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	inGLB := muvcpyExportTestGLB(t, []scenemodel.Part{
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, nil),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "Wall_Concrete", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.8},
		},
	})

	opts := DefaultMeshUVCopyOptions()
	outGLB, rep, err := CopyMeshUVGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("CopyMeshUVGLBBytes: %v", err)
	}
	if rep.Mode != "copy" || rep.From != 0 || rep.To != 1 ||
		rep.TotalPrimitives != 1 || rep.ModifiedPrimitives != 1 || rep.SkippedPrimitives != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// BIN chunk must be preserved byte-for-byte.
	if !bytes.Equal(muvcpyExtractBIN(t, inGLB), muvcpyExtractBIN(t, outGLB)) {
		t.Fatalf("BIN chunk was modified")
	}

	// TEXCOORD_1 must reference the same accessor as TEXCOORD_0.
	attrs := muvcpyPrimAttrs(t, outGLB, 0, 0)
	acc0, ok0 := attrs["TEXCOORD_0"]
	acc1, ok1 := attrs["TEXCOORD_1"]
	if !ok0 || !ok1 || acc0 != acc1 {
		t.Fatalf("expected TEXCOORD_1 == TEXCOORD_0, got attrs=%v", attrs)
	}

	// gltf.Load must load both UV channels identically.
	parsed, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	prim := parsed.Meshes[0].Primitives[0]
	if !slices.Equal(prim.TexCoords0, uv0) {
		t.Fatalf("TexCoords0 mismatch: got %v, want %v", prim.TexCoords0, uv0)
	}
	if !slices.Equal(prim.TexCoords1, uv0) {
		t.Fatalf("TexCoords1 mismatch: got %v, want %v", prim.TexCoords1, uv0)
	}
}

func TestMeshUVCopySwapAndRequireBoth(t *testing.T) {
	uv0 := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	uv1 := []math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.5, Y: 0.2}, {X: 0.5, Y: 0.8}, {X: 0.1, Y: 0.8}}
	inGLB := muvcpyExportTestGLB(t, []scenemodel.Part{
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, uv1),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "BothUVs", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		},
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, nil),
			MeshID:     1,
			MaterialID: 1,
			Material:   scenemodel.Material{Name: "OnlyUV0", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		},
	})

	// Swap with RequireBoth=false: both primitives modified (second moves UV0 -> UV1).
	swapOpts := MeshUVCopyOptions{Mode: "swap", From: 0, To: 1}
	outGLB, rep, err := CopyMeshUVGLBBytes(inGLB, swapOpts)
	if err != nil {
		t.Fatalf("swap: %v", err)
	}
	if rep.TotalPrimitives != 2 || rep.ModifiedPrimitives != 2 || rep.SkippedPrimitives != 0 {
		t.Fatalf("unexpected swap report: %+v", rep)
	}
	if !bytes.Equal(muvcpyExtractBIN(t, inGLB), muvcpyExtractBIN(t, outGLB)) {
		t.Fatalf("BIN chunk modified on swap")
	}

	parsed, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load swapped: %v", err)
	}
	m0 := parsed.Meshes[0].Primitives[0]
	if !slices.Equal(m0.TexCoords0, uv1) || !slices.Equal(m0.TexCoords1, uv0) {
		t.Fatalf("mesh 0 UVs not swapped: TexCoords0=%v TexCoords1=%v", m0.TexCoords0, m0.TexCoords1)
	}
	attrs1 := muvcpyPrimAttrs(t, outGLB, 0, 1)
	if _, has0 := attrs1["TEXCOORD_0"]; has0 {
		t.Fatalf("mesh 1 should have moved TEXCOORD_0 away, attrs=%v", attrs1)
	}
	if _, has1 := attrs1["TEXCOORD_1"]; !has1 {
		t.Fatalf("mesh 1 should now have TEXCOORD_1, attrs=%v", attrs1)
	}

	// Swap with RequireBoth=true: only primitive 0 swapped, primitive 1 skipped.
	swapReqOpts := MeshUVCopyOptions{Mode: "swap", From: 0, To: 1, RequireBoth: true}
	outReqGLB, repReq, err := CopyMeshUVGLBBytes(inGLB, swapReqOpts)
	if err != nil {
		t.Fatalf("swap require-both: %v", err)
	}
	if repReq.TotalPrimitives != 2 || repReq.ModifiedPrimitives != 1 || repReq.SkippedPrimitives != 1 {
		t.Fatalf("unexpected swap require-both report: %+v", repReq)
	}
	attrs1Req := muvcpyPrimAttrs(t, outReqGLB, 0, 1)
	if _, has0 := attrs1Req["TEXCOORD_0"]; !has0 {
		t.Fatalf("mesh 1 should remain untouched when RequireBoth=true, attrs=%v", attrs1Req)
	}
}

func TestMeshUVCopyOnlyMissingAndMoveAndMatch(t *testing.T) {
	uv0 := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	uv1 := []math3d.Vec2{{X: 0.25, Y: 0.25}, {X: 0.75, Y: 0.25}, {X: 0.75, Y: 0.75}, {X: 0.25, Y: 0.75}}
	inGLB := muvcpyExportTestGLB(t, []scenemodel.Part{
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, uv1),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "Wall_Brick", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		},
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, nil),
			MeshID:     1,
			MaterialID: 1,
			Material:   scenemodel.Material{Name: "Floor_Tile", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		},
	})

	// OnlyMissing=true skips Wall_Brick (already has TEXCOORD_1) and populates Floor_Tile.
	omOpts := MeshUVCopyOptions{Mode: "copy", From: 0, To: 1, OnlyMissing: true}
	outOM, repOM, err := CopyMeshUVGLBBytes(inGLB, omOpts)
	if err != nil {
		t.Fatalf("copy only-missing: %v", err)
	}
	if repOM.TotalPrimitives != 2 || repOM.ModifiedPrimitives != 1 || repOM.SkippedPrimitives != 1 {
		t.Fatalf("unexpected only-missing report: %+v", repOM)
	}
	parsedOM, err := gltf.Load(outOM, nil)
	if err != nil {
		t.Fatalf("gltf.Load only-missing: %v", err)
	}
	if !slices.Equal(parsedOM.Meshes[0].Primitives[0].TexCoords1, uv1) {
		t.Fatalf("Wall_Brick TexCoords1 should be preserved")
	}
	if !slices.Equal(parsedOM.Meshes[0].Primitives[1].TexCoords1, uv0) {
		t.Fatalf("Floor_Tile TexCoords1 should be populated from UV0")
	}

	// Move 1 -> 0 promotes TEXCOORD_1 to TEXCOORD_0 and removes TEXCOORD_1 on Wall_Brick; skips Floor_Tile (no TEXCOORD_1).
	moveOpts := MeshUVCopyOptions{Mode: "move", From: 1, To: 0}
	outMove, repMove, err := CopyMeshUVGLBBytes(inGLB, moveOpts)
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if repMove.TotalPrimitives != 2 || repMove.ModifiedPrimitives != 1 || repMove.SkippedPrimitives != 1 {
		t.Fatalf("unexpected move report: %+v", repMove)
	}
	attrs0 := muvcpyPrimAttrs(t, outMove, 0, 0)
	if _, has1 := attrs0["TEXCOORD_1"]; has1 {
		t.Fatalf("Wall_Brick TEXCOORD_1 should be removed after move, attrs=%v", attrs0)
	}
	parsedMove, err := gltf.Load(outMove, nil)
	if err != nil {
		t.Fatalf("gltf.Load move: %v", err)
	}
	if !slices.Equal(parsedMove.Meshes[0].Primitives[0].TexCoords0, uv1) {
		t.Fatalf("Wall_Brick UV0 should now hold former UV1")
	}

	// Match filter ("brick", case-insensitive) only touches Wall_Brick.
	matchOpts := MeshUVCopyOptions{Mode: "copy", From: 0, To: 1, Match: "brick"}
	outMatch, repMatch, err := CopyMeshUVGLBBytes(inGLB, matchOpts)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if repMatch.TotalPrimitives != 2 || repMatch.ModifiedPrimitives != 1 || repMatch.SkippedPrimitives != 1 {
		t.Fatalf("unexpected match report: %+v", repMatch)
	}
	attrsFloor := muvcpyPrimAttrs(t, outMatch, 0, 1)
	if _, has1 := attrsFloor["TEXCOORD_1"]; has1 {
		t.Fatalf("Floor_Tile should be untouched when -match=brick, attrs=%v", attrsFloor)
	}
	parsedMatch, err := gltf.Load(outMatch, nil)
	if err != nil {
		t.Fatalf("gltf.Load match: %v", err)
	}
	if !slices.Equal(parsedMatch.Meshes[0].Primitives[0].TexCoords1, uv0) {
		t.Fatalf("Wall_Brick TexCoords1 should be overwritten with UV0")
	}
}

func TestMeshUVCopyDeterminismAndFileIO(t *testing.T) {
	uv0 := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	inGLB := muvcpyExportTestGLB(t, []scenemodel.Part{
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, nil),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "Mat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		},
	})

	opts := DefaultMeshUVCopyOptions()
	a, _, err := CopyMeshUVGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, _, err := CopyMeshUVGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("non-deterministic output bytes")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	rep, err := CopyMeshUVGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("CopyMeshUVGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.ModifiedPrimitives != 1 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
	diskOut, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !bytes.Equal(diskOut, a) {
		t.Fatalf("file output differs from in-memory bytes")
	}
}

func TestMeshUVCopyInvalidOptions(t *testing.T) {
	uv0 := []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	inGLB := muvcpyExportTestGLB(t, []scenemodel.Part{
		{
			Mesh:       muvcpyMakeQuadMesh(uv0, nil),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "Mat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		},
	})

	badOpts := []MeshUVCopyOptions{
		{Mode: "copy", From: 0, To: 0},
		{Mode: "copy", From: -1, To: 1},
		{Mode: "copy", From: 0, To: 4},
		{Mode: "copy", From: 4, To: 0},
		{Mode: "unknown", From: 0, To: 1},
	}
	for _, opts := range badOpts {
		if _, _, err := CopyMeshUVGLBBytes(inGLB, opts); err == nil {
			t.Fatalf("expected error for opts %+v", opts)
		}
	}

	if _, _, err := CopyMeshUVGLBBytes([]byte("not-a-glb"), DefaultMeshUVCopyOptions()); err == nil {
		t.Fatalf("expected error for invalid GLB bytes")
	}
	if _, err := CopyMeshUVGLB("", "out.glb", DefaultMeshUVCopyOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := CopyMeshUVGLB("in.glb", "", DefaultMeshUVCopyOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
