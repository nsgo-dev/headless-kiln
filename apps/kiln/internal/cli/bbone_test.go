package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

// writeBBoneChainGLB writes a Root > Bone > Child chain along +Y skinning a strip, with a clip turning Child.
func writeBBoneChainGLB(t *testing.T, path string) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("char")
	_ = layer.AddChild(root)
	var joints []*scene3d.Node
	parent := root
	for i, name := range []string{"Root", "Bone", "Child"} {
		n := scene3d.NewNode(name)
		if i > 0 {
			n.SetPosition(math3d.Vec3{Y: 1})
		}
		_ = parent.AddChild(n)
		joints = append(joints, n)
		parent = n
	}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("body")
	_ = root.AddChild(meshNode)
	var (
		positions, normals []math3d.Vec3
		sj                 [][4]uint16
		sw                 []math3d.Vec4
		indices            []uint32
	)
	for r := range 9 {
		y := float32(r) * 0.25
		for _, x := range []float32{-0.1, 0.1} {
			positions = append(positions, math3d.Vec3{X: x, Y: y})
			normals = append(normals, math3d.Vec3{Z: 1})
			sj = append(sj, [4]uint16{uint16(min(r/4, 2))})
			sw = append(sw, math3d.Vec4{X: 1})
		}
		if r > 0 {
			a := uint32(2 * (r - 1))
			indices = append(indices, a, a+1, a+3, a, a+3, a+2)
		}
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "char",
			Node:   meshNode,
			Skin:   skin,
			Parts: []scenemodel.Part{{
				MeshID: 1, MaterialID: 1,
				Mesh: render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				Skin: &scenemodel.PartSkin{Joints: sj, Weights: sw},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"char": root},
	}
	glb, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Nodes are written in hierarchy order after the layer and object roots; find Child by name.
	var doc struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	}
	jLen := int(uint32(glb[12]) | uint32(glb[13])<<8 | uint32(glb[14])<<16 | uint32(glb[15])<<24)
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	child := -1
	for i, n := range doc.Nodes {
		if n.Name == "Child" {
			child = i
		}
	}
	q := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 1)
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:     "bend",
		Times:    []float32{0, 1},
		Channels: []scenecore2.GLBNodeChannel{{Node: child, Path: "rotation", Values: []float32{0, 0, 0, 1, q.X, q.Y, q.Z, q.W}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBBoneCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	out := filepath.Join(dir, "chain-bbone.glb")
	writeBBoneChainGLB(t, in)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"bbone", in, "-bones", "Bone", "-segments", "3", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("bbone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc bboneResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Output != out || doc.BBoneReport == nil || doc.JointsAdded != 4 || doc.ClipsRetargeted != 1 || doc.VerticesReweighted != 8 {
		t.Fatalf("unexpected doc: %s", stdout.String())
	}
	if got := doc.Bones[0].Joints; len(got) != 4 || got[0] != "Bone.bbone.00" || got[3] != "Bone.bbone.03" {
		t.Fatalf("joints %v", got)
	}
	if info, err := os.Stat(out); err != nil || info.Size() == 0 {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestBBoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	out := filepath.Join(dir, "out.glb")
	writeBBoneChainGLB(t, in)
	for _, args := range [][]string{
		{"bbone"},
		{"bbone", in, in},
		{"bbone", in, "-o", out},
		{"bbone", in, "-bones", "Nope", "-o", out},
		{"bbone", in, "-bones", "Bone", "-segments", "1", "-o", out},
		{"bbone", in, "-bones", "Bone", "-handle", "free", "-o", out},
		{"bbone", in, "-bones", "Bone", "-o", filepath.Join(dir, "out.gltf")},
		{"bbone", filepath.Join(dir, "chain.obj"), "-bones", "Bone", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
}
