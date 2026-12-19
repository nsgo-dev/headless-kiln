package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

// writeSkinnedHalfBoxGLB writes the half box x in [0, 1] skinned to spine (x == 0) and hand.L (x == 1), with an unused hand.R at the mirrored rest position.
func writeSkinnedHalfBoxGLB(t *testing.T, path string) {
	t.Helper()
	writeSkinnedHalfBoxGLBWith(t, path, "hand.L", "hand.R", [4]uint16{0}, math3d.Vec4{X: 1})
}

// writeSkinnedHalfBoxGLBWith writes the half box x in [0, 1] with joints spine, left at x = 1 and right at x = -1, binding the x == 1 vertices to left and the x == 0 seam vertices to seamJoints with seamWeights.
func writeSkinnedHalfBoxGLBWith(t *testing.T, path, left, right string, seamJoints [4]uint16, seamWeights math3d.Vec4) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("body")
	_ = layer.AddChild(root)
	spine := scene3d.NewNode("spine")
	_ = root.AddChild(spine)
	handL := scene3d.NewNode(left)
	handL.SetPosition(math3d.Vec3{X: 1})
	_ = spine.AddChild(handL)
	handR := scene3d.NewNode(right)
	handR.SetPosition(math3d.Vec3{X: -1})
	_ = spine.AddChild(handR)
	joints := []*scene3d.Node{spine, handL, handR}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "body", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("box")
	_ = root.AddChild(meshNode)
	m := makeCLIHalfBoxMesh()
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		if p.X == 0 {
			ps.Joints = append(ps.Joints, seamJoints)
			ps.Weights = append(ps.Weights, seamWeights)
		} else {
			ps.Joints = append(ps.Joints, [4]uint16{1})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		}
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"body": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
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

func TestMirrorCLIMirrorGroupsRebindsMirroredHalf(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "half.glb")
	writeSkinnedHalfBoxGLB(t, in)

	plainOut := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"mirror", in, "-mirror-groups=false", "-o", plainOut, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mirror exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var plain mirrorOpResult
	if err := json.Unmarshal(stdout.Bytes(), &plain); err != nil {
		t.Fatal(err)
	}
	if plain.SkinnedParts != 1 || plain.MirrorGroups || plain.BonePairs != 0 {
		t.Fatalf("-mirror-groups=false report = %+v", plain.MirrorReport)
	}

	out := filepath.Join(dir, "grouped.glb")
	stdout.Reset()
	if code := Run([]string{"mirror", in, "-mirror-groups", "-o", out, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mirror -mirror-groups exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mirrorOpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.MirrorGroups || doc.BonePairs != 1 || doc.RemappedVertices != 4 || doc.After.BoundaryEdges != 0 || doc.After.NonManifoldEdges != 0 {
		t.Fatalf("mirror-groups report = %+v, want 1 pair, 4 remapped, watertight", doc.MirrorReport)
	}

	// Reload the written GLB: each mirrored vertex follows hand.R, the kept side hand.L and the seam spine.
	sc, _, err := loadMeshInput(out)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload %s: %v", out, err)
	}
	var d *scenemodel.Drawable
	for _, cand := range sc.Built.Drawables {
		if cand != nil && cand.Skin != nil {
			d = cand
		}
	}
	if d == nil || len(d.Parts) != 1 || d.Parts[0].Skin == nil {
		t.Fatal("mirrored GLB lost its skin")
	}
	names := map[float32]string{0: "spine", 1: "hand.L", -1: "hand.R"}
	p := d.Parts[0]
	for i, pos := range p.Mesh.Positions {
		j, w := p.Skin.Joints[i], p.Skin.Weights[i]
		top := j[0]
		if w.Y > w.X {
			top = j[1]
		}
		if got := d.Skin.Joints[top].Name; got != names[pos.X] {
			t.Errorf("vertex %d at x=%v follows %s, want %s", i, pos.X, got, names[pos.X])
		}
	}
}

func TestMirrorCLISnapToSymmetry(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "nearly.glb")
	m := makeCLIAsymmetricBoxMesh()
	// Make the box nearly symmetric about x = 0.375: its -x face sits 2e-4 m off the mirror of the +x face.
	for i := range m.Positions {
		if m.Positions[i].X < 0 {
			m.Positions[i].X = -0.2498
		}
	}
	writeTransformedTestGLB(t, in, "nearly", m, math3d.TransformIdentity())

	out1, out2 := filepath.Join(dir, "snap1.glb"), filepath.Join(dir, "snap2.glb")
	var stdout, stderr bytes.Buffer
	args := []string{"mirror", in, "-snap", "-plane-offset", "0.375", "-tol", "0.001", "-o", out1, "-json"}
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mirror -snap exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mirrorOpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Mode != "snap" || doc.Snap == nil || doc.MirrorReport != nil {
		t.Fatalf("snap document = %s", stdout.String())
	}
	if doc.Snap.Snapped != 4 || doc.Snap.Unmatched != 0 || doc.Snap.Vertices != 8 {
		t.Fatalf("snap report = %+v, want 4 snapped of 8", *doc.Snap)
	}

	stdout.Reset()
	args[len(args)-2], args = out2, args[:len(args)-1]
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mirror -snap text exit=%d stderr=%s", code, stderr.String())
	}
	b1, _ := os.ReadFile(out1)
	b2, _ := os.ReadFile(out2)
	if len(b1) == 0 || !bytes.Equal(b1, b2) {
		t.Fatal("snap output is not deterministic")
	}

	stdout.Reset()
	if code := Run([]string{"mirror", out1, "-audit", "-plane-offset", "0.375", "-tol", "0", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("audit after snap exit=%d stdout=%s", code, stdout.String())
	}
}
