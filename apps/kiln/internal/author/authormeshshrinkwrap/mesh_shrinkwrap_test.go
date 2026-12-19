package authormeshshrinkwrap

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mshwBuildQuadScene(minX, maxX, minZ, maxZ, y float32) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: minX, Y: y, Z: minZ},
		{X: maxX, Y: y, Z: minZ},
		{X: maxX, Y: y, Z: maxZ},
		{X: minX, Y: y, Z: maxZ},
	}
	normals := []math3d.Vec3{
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
	}
	indices := []uint32{0, 3, 2, 0, 2, 1}
	return mshwWrapMeshInScene("quad", render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	})
}

func mshwBuildBoxScene(minX, maxX, minY, maxY, minZ, maxZ float32) *scenemodel.Built {
	// 6 faces with outward CCW winding (24 vertices, 12 triangles).
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		// +Y top
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{
			{X: minX, Y: maxY, Z: minZ}, {X: minX, Y: maxY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: minZ},
		}},
		// -Y bottom
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{
			{X: minX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: minY, Z: maxZ}, {X: minX, Y: minY, Z: maxZ},
		}},
		// +Z front
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{
			{X: minX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ},
		}},
		// -Z back
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{
			{X: maxX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: minZ},
			{X: minX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ},
		}},
		// +X right
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{
			{X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: maxZ},
		}},
		// -X left
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{
			{X: minX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: maxZ},
			{X: minX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: minZ},
		}},
	}
	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for _, p := range f.v {
			positions = append(positions, p)
			normals = append(normals, f.n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	return mshwWrapMeshInScene("box", render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	})
}

func mshwWrapMeshInScene(name string, m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	root.AddChild(node)
	return &scenemodel.Built{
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
}

func mshwWriteBuiltGLB(t *testing.T, path string, b *scenemodel.Built) {
	t.Helper()
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export glb %s: %v", path, err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write glb %s: %v", path, err)
	}
}

func mshwWritePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png %s: %v", path, err)
	}
}

func TestMeshShrinkwrapNearestGLBWithOffset(t *testing.T) {
	src := mshwBuildQuadScene(-0.5, 0.5, -0.5, 0.5, 2.0)
	tgt := mshwBuildBoxScene(-1, 1, -1, 0, -1, 1)

	opts := DefaultMeshShrinkwrapOptions()
	opts.Method = "nearest"
	opts.Offset = 0.05

	rep, err := ShrinkwrapMeshBuilt(src, tgt, nil, opts)
	if err != nil {
		t.Fatalf("ShrinkwrapMeshBuilt nearest: %v", err)
	}
	if rep.Method != "nearest" || rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 4 || rep.VerticesWrapped != 4 || rep.VerticesMissed != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	for i, p := range src.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y)-0.05) > 1e-5 {
			t.Fatalf("vert %d Y = %v, want 0.05", i, p.Y)
		}
	}
	if math.Abs(rep.MaxDisplacement-1.95) > 1e-5 || math.Abs(rep.MeanDisplacement-1.95) > 1e-5 {
		t.Fatalf("expected displacement 1.95, got max=%v mean=%v", rep.MaxDisplacement, rep.MeanDisplacement)
	}
	if math.Abs(rep.BoundsMin[1]-0.05) > 1e-5 || math.Abs(rep.BoundsMax[1]-0.05) > 1e-5 {
		t.Fatalf("unexpected Y bounds: [%v, %v]", rep.BoundsMin[1], rep.BoundsMax[1])
	}
}

func TestMeshShrinkwrapProjectGLB(t *testing.T) {
	// Quad extends from X=-0.5 to X=2.0; target box covers X in [-1, 1], so 2 verts hit and 2 miss.
	src := mshwBuildQuadScene(-0.5, 2.0, -0.5, 0.5, 1.5)
	tgt := mshwBuildBoxScene(-1, 1, -1, 0, -1, 1)

	opts := DefaultMeshShrinkwrapOptions()
	opts.Method = "project"
	opts.Axis = "y"
	opts.Offset = 0.02

	rep, err := ShrinkwrapMeshBuilt(src, tgt, nil, opts)
	if err != nil {
		t.Fatalf("ShrinkwrapMeshBuilt project: %v", err)
	}
	if rep.Method != "project" || rep.VerticesWrapped != 2 || rep.VerticesMissed != 2 {
		t.Fatalf("expected 2 wrapped and 2 missed, got %+v", rep)
	}
	for _, p := range src.Drawables[0].Parts[0].Mesh.Positions {
		if p.X < 0 {
			if math.Abs(float64(p.Y)-0.02) > 1e-5 {
				t.Fatalf("hit vertex at X=%v has Y=%v, want 0.02", p.X, p.Y)
			}
		} else {
			if math.Abs(float64(p.Y)-1.5) > 1e-5 {
				t.Fatalf("missed vertex at X=%v has Y=%v, want 1.5", p.X, p.Y)
			}
		}
	}
}

func TestMeshShrinkwrapHeightmapPreserveHeight(t *testing.T) {
	// Linear ramp along X: x=0 -> black (0.0), x=3 -> white (1.0).
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			v := uint8(math.Round(float64(x) / 3.0 * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	// 3D box with base at y=0, top at y=0.5, X in [-1, 1], Z in [-1, 1].
	src := mshwBuildBoxScene(-1, 1, 0, 0.5, -1, 1)
	opts := DefaultMeshShrinkwrapOptions()
	opts.PreserveHeight = true
	opts.TerrainHeight = 2.0
	opts.Offset = 0.1

	rep, err := ShrinkwrapMeshBuilt(src, nil, img, opts)
	if err != nil {
		t.Fatalf("ShrinkwrapMeshBuilt heightmap preserve-height: %v", err)
	}
	if rep.Method != "project" || rep.VerticesWrapped != 24 || rep.VerticesMissed != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// At X=-1 (u=0, h=0): base should be at 0.1, top at 0.6.
	// At X=+1 (u=1, h=1): base should be at 2.1, top at 2.6.
	var minLeft, maxLeft, minRight, maxRight float64
	minLeft, minRight = math.Inf(1), math.Inf(1)
	maxLeft, maxRight = math.Inf(-1), math.Inf(-1)
	for _, p := range src.Drawables[0].Parts[0].Mesh.Positions {
		if p.X < 0 {
			minLeft = min(minLeft, float64(p.Y))
			maxLeft = max(maxLeft, float64(p.Y))
		} else {
			minRight = min(minRight, float64(p.Y))
			maxRight = max(maxRight, float64(p.Y))
		}
	}
	if math.Abs(minLeft-0.1) > 1e-4 || math.Abs(maxLeft-0.6) > 1e-4 {
		t.Fatalf("left side Y = [%v, %v], want [0.1, 0.6]", minLeft, maxLeft)
	}
	if math.Abs(minRight-2.1) > 1e-4 || math.Abs(maxRight-2.6) > 1e-4 {
		t.Fatalf("right side Y = [%v, %v], want [2.1, 2.6]", minRight, maxRight)
	}
}

func TestMeshShrinkwrapStrengthBlend(t *testing.T) {
	src := mshwBuildQuadScene(-0.5, 0.5, -0.5, 0.5, 2.0)
	tgt := mshwBuildBoxScene(-1, 1, -1, 0, -1, 1)

	opts := DefaultMeshShrinkwrapOptions()
	opts.Strength = 0.5

	rep, err := ShrinkwrapMeshBuilt(src, tgt, nil, opts)
	if err != nil {
		t.Fatalf("ShrinkwrapMeshBuilt strength=0.5: %v", err)
	}
	for i, p := range src.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y)-1.0) > 1e-5 {
			t.Fatalf("vert %d Y = %v, want 1.0", i, p.Y)
		}
	}
	if math.Abs(rep.MaxDisplacement-1.0) > 1e-5 {
		t.Fatalf("expected max displacement 1.0, got %v", rep.MaxDisplacement)
	}
}

func TestMeshShrinkwrapDeterminismAndInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	tgtPath := filepath.Join(dir, "box.glb")
	hmPath := filepath.Join(dir, "hm.png")
	outA := filepath.Join(dir, "outA.glb")
	outB := filepath.Join(dir, "outB.glb")

	mshwWriteBuiltGLB(t, inPath, mshwBuildQuadScene(-0.5, 0.5, -0.5, 0.5, 1.5))
	mshwWriteBuiltGLB(t, tgtPath, mshwBuildBoxScene(-1, 1, -1, 0, -1, 1))
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	mshwWritePNG(t, hmPath, img)

	opts := DefaultMeshShrinkwrapOptions()
	opts.TargetPath = tgtPath
	opts.Offset = 0.05

	if _, err := ShrinkwrapMeshGLB(inPath, outA, opts); err != nil {
		t.Fatalf("run A: %v", err)
	}
	if _, err := ShrinkwrapMeshGLB(inPath, outB, opts); err != nil {
		t.Fatalf("run B: %v", err)
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("ShrinkwrapMeshGLB output is not deterministic")
	}

	// Invalid options: neither target nor heightmap.
	badNone := DefaultMeshShrinkwrapOptions()
	if _, err := ShrinkwrapMeshGLB(inPath, outA, badNone); err == nil {
		t.Fatalf("expected error when neither target nor heightmap is set")
	}

	// Invalid options: both target and heightmap.
	badBoth := DefaultMeshShrinkwrapOptions()
	badBoth.TargetPath = tgtPath
	badBoth.HeightmapPath = hmPath
	if _, err := ShrinkwrapMeshGLB(inPath, outA, badBoth); err == nil {
		t.Fatalf("expected error when both target and heightmap are set")
	}

	// Invalid strength.
	badStrength := DefaultMeshShrinkwrapOptions()
	badStrength.TargetPath = tgtPath
	badStrength.Strength = 1.5
	if _, err := ShrinkwrapMeshGLB(inPath, outA, badStrength); err == nil {
		t.Fatalf("expected error for strength > 1")
	}
}
