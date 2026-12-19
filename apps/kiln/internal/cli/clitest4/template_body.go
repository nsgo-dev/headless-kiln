package clitest4

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WriteTemplateBodyGLB writes Kiln's template body on its standard skeleton, bound with its standard weights, as a skinned GLB whose bind space is world space, the joints placed without rotation.
func WriteTemplateBodyGLB(t testing.TB, path string) {
	t.Helper()
	vec := func(p basebody.V3) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	sk, err := basebody.NewSkeleton(basebody.StandardLandmarks)
	if err != nil {
		t.Fatal(err)
	}
	body, err := basebody.Build(basebody.Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	infl, err := basebody.Weights(body, sk)
	if err != nil {
		t.Fatal(err)
	}
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("Armature")
	_ = layer.AddChild(root)
	joints := make([]*scene3d.Node, len(sk.Joints))
	ibms := make([]math3d.Mat4, len(sk.Joints))
	for i, j := range sk.Joints {
		n := scene3d.NewNode(j.Name)
		parent, local := root, j.Pos
		if j.Parent >= 0 {
			parent = joints[j.Parent]
			pp := sk.Joints[j.Parent].Pos
			local = basebody.V3{j.Pos[0] - pp[0], j.Pos[1] - pp[1], j.Pos[2] - pp[2]}
		}
		n.SetPosition(vec(local))
		_ = parent.AddChild(n)
		joints[i] = n
		ibms[i] = math3d.Translate(vec(basebody.V3{-j.Pos[0], -j.Pos[1], -j.Pos[2]}))
	}
	skin := &scenemodel.Skin{Name: "Armature", Joints: joints, InverseBind: ibms}
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for v := range body.Pos {
		m.Positions = append(m.Positions, vec(body.Pos[v]))
		m.Normals = append(m.Normals, vec(body.Nrm[v]))
		in := infl[v]
		var js [4]uint16
		for k := range 4 {
			js[k] = uint16(in.Joints[k])
		}
		ps.Joints = append(ps.Joints, js)
		ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(in.Weights[0]), Y: float32(in.Weights[1]), Z: float32(in.Weights[2]), W: float32(in.Weights[3])})
	}
	for _, tri := range body.Triangles() {
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	meshNode := scene3d.NewNode("Body")
	_ = root.AddChild(meshNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"Armature": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "Armature", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.85, Y: 0.68, Z: 0.58, W: 1}, Roughness: 0.7},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
