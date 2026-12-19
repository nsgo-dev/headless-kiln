package sceneperf

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makePartitionQuadMesh(size float32) render3d.Mesh {
	h := size * 0.5
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -h, Y: 0, Z: -h},
			{X: h, Y: 0, Z: -h},
			{X: h, Y: 0, Z: h},
			{X: -h, Y: 0, Z: h},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		UV2s: []math3d.Vec2{
			{X: 0.1, Y: 0.2}, {X: 0.9, Y: 0.2}, {X: 0.9, Y: 0.8}, {X: 0.1, Y: 0.8},
		},
		Indices: []uint32{0, 2, 1, 0, 3, 2},
	}
}

func addQuadDrawable(root *scene3d.Node, b *scenemodel.Built, name string, pos math3d.Vec3, scale math3d.Vec3, matID uint32, mat scenemodel.Material, vc []math3d.Vec4) {
	n := scene3d.NewNode(name)
	n.SetLocal(math3d.Transform{
		Pos:   pos,
		Rot:   math3d.QuatIdentity(),
		Scale: scale,
	})
	_ = root.AddChild(n)
	b.Objects[name] = n

	mesh := makePartitionQuadMesh(2)
	if len(vc) == len(mesh.Positions) {
		mesh.LinearColors = slices.Clone(vc)
	}
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts: []scenemodel.Part{{
			MeshID:       uint32(len(b.Drawables) + 1),
			MaterialID:   matID,
			Mesh:         mesh,
			Material:     mat,
			VertexColors: slices.Clone(vc),
		}},
	})
}

func TestPartition2DGridAndNeighbors(t *testing.T) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	mat := scenemodel.Material{Name: "ground", BaseColor: math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.3, W: 1}, Roughness: 0.8}
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}

	// Place quads in cells (-1,-1), (0,0), (1,0), (0,1), and isolated (3,0) with chunkSize = 10.
	addQuadDrawable(root, b, "neg", math3d.Vec3{X: -5, Y: 0, Z: -5}, one, 1, mat, nil)
	addQuadDrawable(root, b, "origin", math3d.Vec3{X: 5, Y: 0, Z: 5}, one, 1, mat, nil)
	addQuadDrawable(root, b, "east", math3d.Vec3{X: 15, Y: 0, Z: 5}, one, 1, mat, nil)
	addQuadDrawable(root, b, "south", math3d.Vec3{X: 5, Y: 0, Z: 15}, one, 1, mat, nil)
	addQuadDrawable(root, b, "far", math3d.Vec3{X: 35, Y: 0, Z: 5}, math3d.Vec3{X: -1, Y: 1, Z: 1}, 1, mat, nil)

	chunks, manifest, err := PartitionBuilt(b, PartitionOptions{
		ChunkSize: 10,
		Mode:      PartitionMode2D,
	})
	if err != nil {
		t.Fatalf("PartitionBuilt: %v", err)
	}

	if manifest.Mode != "2d" || manifest.ChunkSize != 10 {
		t.Fatalf("manifest header = (%q, %v), want (2d, 10)", manifest.Mode, manifest.ChunkSize)
	}
	if manifest.ChunkCount != 5 || len(chunks) != 5 {
		t.Fatalf("chunk count = %d (chunks=%d), want 5", manifest.ChunkCount, len(chunks))
	}
	if manifest.TotalTriangles != 10 {
		t.Fatalf("totalTriangles = %d, want 10", manifest.TotalTriangles)
	}
	if manifest.TotalBounds == nil {
		t.Fatalf("totalBounds is nil")
	}
	if math.Abs(manifest.TotalBounds.Min[0]-(-6)) > 1e-4 || math.Abs(manifest.TotalBounds.Max[0]-36) > 1e-4 {
		t.Fatalf("totalBounds X = [%v, %v], want [-6, 36]", manifest.TotalBounds.Min[0], manifest.TotalBounds.Max[0])
	}

	wantOrder := []string{"chunk_-1_-1", "chunk_0_0", "chunk_0_1", "chunk_1_0", "chunk_3_0"}
	byID := map[string]PartitionChunkInfo{}
	for i, ch := range manifest.Chunks {
		if ch.ID != wantOrder[i] {
			t.Fatalf("chunk[%d].ID = %q, want %q", i, ch.ID, wantOrder[i])
		}
		if ch.File != ch.ID+".glb" {
			t.Fatalf("chunk %s file = %q, want %q", ch.ID, ch.File, ch.ID+".glb")
		}
		if ch.Triangles != 2 || ch.Vertices != 4 || ch.DrawCalls != 1 {
			t.Fatalf("chunk %s stats = (tris=%d, verts=%d, dc=%d), want (2, 4, 1)", ch.ID, ch.Triangles, ch.Vertices, ch.DrawCalls)
		}
		byID[ch.ID] = ch
	}

	wantOriginNeighbors := []string{"chunk_-1_-1", "chunk_0_1", "chunk_1_0"}
	if !slices.Equal(byID["chunk_0_0"].Neighbors, wantOriginNeighbors) {
		t.Fatalf("chunk_0_0 neighbors = %v, want %v", byID["chunk_0_0"].Neighbors, wantOriginNeighbors)
	}
	if len(byID["chunk_3_0"].Neighbors) != 0 {
		t.Fatalf("chunk_3_0 neighbors = %v, want empty", byID["chunk_3_0"].Neighbors)
	}

	// Verify negative-scale mirrored quad in chunk_3_0 had winding flipped so normal stays +Y.
	farChunk := chunks[4].Built
	m := farChunk.Drawables[0].Parts[0].Mesh
	p0, p1, p2 := m.Positions[m.Indices[0]], m.Positions[m.Indices[1]], m.Positions[m.Indices[2]]
	cross := p1.Sub(p0).Cross(p2.Sub(p0))
	if cross.Y <= 0 {
		t.Fatalf("mirrored chunk_3_0 triangle winding cross.Y = %v, want > 0", cross.Y)
	}
}

func TestPartition3DMode(t *testing.T) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	mat := scenemodel.Material{Name: "floor", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5}
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}

	addQuadDrawable(root, b, "lower", math3d.Vec3{X: 2, Y: 2, Z: 2}, one, 1, mat, nil)
	addQuadDrawable(root, b, "upper", math3d.Vec3{X: 2, Y: 12, Z: 2}, one, 1, mat, nil)

	chunks, manifest, err := PartitionBuilt(b, PartitionOptions{
		ChunkSize: 10,
		Mode:      PartitionMode3D,
	})
	if err != nil {
		t.Fatalf("PartitionBuilt 3D: %v", err)
	}
	if manifest.Mode != "3d" || len(chunks) != 2 {
		t.Fatalf("3D manifest = (mode=%q, chunks=%d), want (3d, 2)", manifest.Mode, len(chunks))
	}
	if manifest.Chunks[0].ID != "chunk_0_0_0" || manifest.Chunks[1].ID != "chunk_0_1_0" {
		t.Fatalf("3D IDs = %q, %q, want chunk_0_0_0, chunk_0_1_0", manifest.Chunks[0].ID, manifest.Chunks[1].ID)
	}
	if !slices.Equal(manifest.Chunks[0].Cell, []int{0, 0, 0}) || !slices.Equal(manifest.Chunks[1].Cell, []int{0, 1, 0}) {
		t.Fatalf("3D cells = %v, %v", manifest.Chunks[0].Cell, manifest.Chunks[1].Cell)
	}
	if !slices.Equal(manifest.Chunks[0].Neighbors, []string{"chunk_0_1_0"}) {
		t.Fatalf("chunk_0_0_0 neighbors = %v, want [chunk_0_1_0]", manifest.Chunks[0].Neighbors)
	}
	if !slices.Equal(manifest.Chunks[1].Neighbors, []string{"chunk_0_0_0"}) {
		t.Fatalf("chunk_0_1_0 neighbors = %v, want [chunk_0_0_0]", manifest.Chunks[1].Neighbors)
	}
}

func TestPartitionPreservesAttributesAndMaterials(t *testing.T) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	tex := &scenemodel.Texture{
		Name:  "stone_albedo",
		Image: img,
	}
	matA := scenemodel.Material{
		Name:             "stone",
		BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:        0.7,
		BaseColorTexture: tex,
	}
	matB := scenemodel.Material{
		Name:      "metal",
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.9, W: 1},
		Metallic:  0.9,
		Roughness: 0.2,
	}
	vc := []math3d.Vec4{
		{X: 1, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 1, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 1, W: 1},
		{X: 1, Y: 1, Z: 0, W: 1},
	}
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}

	// Two drawables with matA and one with matB all inside cell (0,0).
	addQuadDrawable(root, b, "stone_1", math3d.Vec3{X: 2, Y: 0, Z: 2}, one, 1, matA, vc)
	addQuadDrawable(root, b, "stone_2", math3d.Vec3{X: 6, Y: 0, Z: 2}, one, 1, matA, vc)
	addQuadDrawable(root, b, "metal_1", math3d.Vec3{X: 4, Y: 1, Z: 6}, one, 2, matB, nil)

	chunks, manifest, err := PartitionBuilt(b, PartitionOptions{ChunkSize: 16, Mode: PartitionMode2D})
	if err != nil {
		t.Fatalf("PartitionBuilt: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("len(chunks) = %d, want 1", len(chunks))
	}
	if manifest.Chunks[0].DrawCalls != 2 {
		t.Fatalf("drawCalls = %d, want 2 (stone merged + metal)", manifest.Chunks[0].DrawCalls)
	}
	parts := chunks[0].Built.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("len(parts) = %d, want 2", len(parts))
	}

	stonePart := parts[0]
	if stonePart.Material.Name != "stone" || stonePart.Material.BaseColorTexture == nil {
		t.Fatalf("stone material/texture lost: name=%q tex=%v", stonePart.Material.Name, stonePart.Material.BaseColorTexture != nil)
	}
	n := len(stonePart.Mesh.Positions)
	if n != 8 {
		t.Fatalf("stone verts = %d, want 8", n)
	}
	if len(stonePart.Mesh.Normals) != n || len(stonePart.Mesh.Tangents) != n ||
		len(stonePart.Mesh.UVs) != n || len(stonePart.Mesh.UV2s) != n ||
		len(stonePart.VertexColors) != n {
		t.Fatalf("stone attribute lengths mismatch n=%d: N=%d T=%d UV=%d UV2=%d VC=%d",
			n, len(stonePart.Mesh.Normals), len(stonePart.Mesh.Tangents),
			len(stonePart.Mesh.UVs), len(stonePart.Mesh.UV2s), len(stonePart.VertexColors))
	}

	// Verify chunk exports to a valid GLB.
	glb, _, err := sceneexportglb.ExportGLB(chunks[0].Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB chunk: %v", err)
	}
	if len(glb) < 32 {
		t.Fatalf("GLB unexpectedly small: %d bytes", len(glb))
	}
}

func TestPartitionDeterminism(t *testing.T) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	mat := scenemodel.Material{Name: "tile", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.6}
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz++ {
			addQuadDrawable(root, b, "q_"+string(rune('a'+ix+1))+string(rune('a'+iz+1)),
				math3d.Vec3{X: float32(ix*10 + 3), Y: 0, Z: float32(iz*10 + 3)}, one, 1, mat, nil)
		}
	}

	c1, m1, err := PartitionBuilt(b, PartitionOptions{ChunkSize: 10, Mode: PartitionMode2D})
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	c2, m2, err := PartitionBuilt(b, PartitionOptions{ChunkSize: 10, Mode: PartitionMode2D})
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if len(c1) != len(c2) || m1.ChunkCount != m2.ChunkCount {
		t.Fatalf("chunk count mismatch: %d vs %d", len(c1), len(c2))
	}
	for i := range c1 {
		b1, _, err := sceneexportglb.ExportGLB(c1[i].Built, nil)
		if err != nil {
			t.Fatalf("export 1[%d]: %v", i, err)
		}
		b2, _, err := sceneexportglb.ExportGLB(c2[i].Built, nil)
		if err != nil {
			t.Fatalf("export 2[%d]: %v", i, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("chunk %s GLB output is non-deterministic", c1[i].Info.ID)
		}
	}
}

func TestPartitionErrors(t *testing.T) {
	if _, _, err := PartitionBuilt(nil, PartitionOptions{}); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	empty := &scenemodel.Built{}
	if _, _, err := PartitionBuilt(empty, PartitionOptions{ChunkSize: -1}); err == nil {
		t.Fatalf("expected error for negative chunk size")
	}
	if _, _, err := PartitionBuilt(empty, PartitionOptions{ChunkSize: math.NaN()}); err == nil {
		t.Fatalf("expected error for NaN chunk size")
	}
	if _, _, err := PartitionBuilt(empty, PartitionOptions{Mode: "4d"}); err == nil {
		t.Fatalf("expected error for invalid mode")
	}
	if _, _, err := PartitionBuilt(empty, PartitionOptions{}); err == nil {
		t.Fatalf("expected error for empty scene")
	}
}
