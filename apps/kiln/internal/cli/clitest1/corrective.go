package clitest1

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeCorrectiveTubeGLB writes an open tube along +Y skinned to j0 and j1 (y=1) blending over y in [0.5, 1.5], with a clip "twist" turning j1 180 degrees about Y over one second; skinned false drops the skin.
func WriteCorrectiveTubeGLB(t *testing.T, path string, skinned bool) {
	t.Helper()
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("tube")
	j0 := scene3d.NewNode("j0")
	j1 := scene3d.NewNode("j1")
	j1.SetPosition(math3d.Vec3{Y: 1})
	for _, c := range [][2]*scene3d.Node{{root, meshNode}, {root, j0}, {j0, j1}} {
		if err := c[0].AddChild(c[1]); err != nil {
			t.Fatal(err)
		}
	}
	const rings, segs = 12, 12
	var mesh render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := 0; r <= rings; r++ {
		y := 2 * float64(r) / rings
		w := min(max(y-0.5, 0), 1)
		for s := 0; s <= segs; s++ {
			a := 2 * math.Pi * float64(s) / segs
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(0.5 * math.Cos(a)), Y: float32(y), Z: float32(0.5 * math.Sin(a))})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{X: float32(math.Cos(a)), Z: float32(math.Sin(a))})
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(s) / segs, Y: float32(r) / rings})
			ps.Joints = append(ps.Joints, [4]uint16{0, 1})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(1 - w), Y: float32(w)})
		}
	}
	row := uint32(segs + 1)
	for r := range uint32(rings) {
		for s := range uint32(segs) {
			a, b := r*row+s, r*row+s+1
			mesh.Indices = append(mesh.Indices, a, a+row, b, b, a+row, b+row)
		}
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1})}}
	d := &scenemodel.Drawable{Node: meshNode, Object: "tube", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}}
	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"tube": meshNode},
		Drawables: []*scenemodel.Drawable{d}, Meshes: 1, Materials: 1,
	}
	if skinned {
		d.Skin, d.Parts[0].Skin = skin, ps
		built.Skins = []*scenemodel.Skin{skin}
	}
	turn := func(deg float64) math3d.Quat {
		return math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(deg*math.Pi/180))
	}
	anims := []scenemodel.GLBAnimation{{
		Name:     "twist",
		Times:    []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{Node: j1, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{turn(0), turn(90), turn(180)}}},
	}}
	data, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func CorrectivePositions(t *testing.T, path string) (*scenemodel.Drawable, []math3d.Vec3) {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("load %s: %v", path, err)
	}
	d := sc.Built.Drawables[0]
	w := d.Node.WorldMatrix()
	var out []math3d.Vec3
	for _, p := range d.Parts[0].Mesh.Positions {
		out = append(out, w.TransformPoint(p))
	}
	return d, out
}
