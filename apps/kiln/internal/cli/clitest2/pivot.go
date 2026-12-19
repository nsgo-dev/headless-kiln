package clitest2

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func MakeCLIBoxMesh(lo, hi math3d.Vec3) render3d.Mesh {
	x0, y0, z0 := lo.X, lo.Y, lo.Z
	x1, y1, z1 := hi.X, hi.Y, hi.Z
	pos := []math3d.Vec3{
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	nrm := []math3d.Vec3{
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	var idx []uint32
	for f := range 6 {
		base := uint32(f * 4)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func WriteTransformedTestGLB(t *testing.T, path, name string, m render3d.Mesh, xform math3d.Transform) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	n.SetLocal(xform)
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull(%s): %v", name, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}
