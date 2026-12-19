package authorbuild

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// abndPeak is the attack clip's peak key, between two 30 fps frames.
const abndPeak = 0.517

// abndArmGLB is a 2 m arm strip up Y skinned to a shoulder and an elbow, with a morph target pushing it 0.3 m along +Z, and two clips: attack swings the shoulder 120 degrees about Z to a peak key between frames and back, jump lifts the shoulder 1.5 m and blends the morph in.
func abndArmGLB(t *testing.T) []byte {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	body := scene3d.NewNode("arm")
	body.SetParent(root, false)
	b.Objects["arm"] = body
	skin := &scenemodel.Skin{Name: "rig"}
	parent := root
	for i, name := range []string{"shoulder", "elbow"} {
		j := scene3d.NewNode(name)
		if i > 0 {
			j.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		}
		j.SetParent(parent, false)
		parent = j
		inv, _ := j.WorldMatrix().Inverse()
		skin.Joints = append(skin.Joints, j)
		skin.JointNodes = append(skin.JointNodes, i)
		skin.InverseBind = append(skin.InverseBind, inv.Mul(body.WorldMatrix()))
	}
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	var delta []math3d.Vec3
	for r := range 5 {
		for c := range 2 {
			m.Positions = append(m.Positions, math3d.Vec3{X: 0.2*float32(c) - 0.1, Y: 0.5 * float32(r)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			delta = append(delta, math3d.Vec3{Z: 0.3})
			jt := uint16(0)
			if r > 2 {
				jt = 1
			}
			ps.Joints = append(ps.Joints, [4]uint16{jt})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		}
	}
	for r := range 4 {
		v := uint32(2 * r)
		m.Indices = append(m.Indices, v, v+1, v+2, v+2, v+1, v+3)
	}
	d := &scenemodel.Drawable{Node: body, Object: "arm", Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, Skin: ps}}}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: delta}}); err != nil {
		t.Fatal(err)
	}
	b.Drawables = []*scenemodel.Drawable{d}
	shoulder := skin.Joints[0]
	rotZ := func(deg float64) math3d.Quat {
		return math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(deg*math.Pi/180))
	}
	anims := []scenemodel.GLBAnimation{
		{Name: "attack", Times: []float32{0, abndPeak, 1}, Channels: []scenemodel.GLBChannel{{Node: shoulder, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{rotZ(0), rotZ(120), rotZ(0)}}}},
		{Name: "jump", Times: []float32{0, 0.4, 0.8}, Channels: []scenemodel.GLBChannel{
			{Node: shoulder, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {Y: 1.5}, {}}},
			{Node: body, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {1}, {0}}},
		}},
	}
	glb, err := sceneexportglb.EncodeGLBFull(b, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	return glb
}

// abndPosedBox is the box around every vertex of b posed by clip at each of times, in model space.
func abndPosedBox(t *testing.T, b *scenemodel.Built, clip string, times []float64) animBoxAcc {
	t.Helper()
	p, err := sceneclothproxy.NewClipPoser(b, clip)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Restore()
	parts, _ := meshCacheParts(b)
	var acc animBoxAcc
	for _, tm := range times {
		p.Pose(tm)
		for _, pt := range parts {
			pos, _ := meshCachePosed(pt, true)
			for _, q := range pos {
				acc.Add(q)
			}
		}
	}
	return acc
}

func abndContains(outer, inner AnimBox, tol float64) bool {
	for k := range 3 {
		if inner.Min[k] < outer.Min[k]-tol || inner.Max[k] > outer.Max[k]+tol {
			return false
		}
	}
	return true
}

func TestComputeAnimBoundsHoldsEveryPose(t *testing.T) {
	glb := abndArmGLB(t)
	b := mcacheLoadBytes(t, glb)
	rep, err := ComputeAnimBounds(b, AnimBoundsOptions{FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Clips) != 2 || rep.Clips[0].Name != "attack" || rep.Clips[1].Name != "jump" {
		t.Fatalf("clips %+v", rep.Clips)
	}
	// 31 frames, the end and the peak key between frames.
	if rep.Clips[0].Samples != 32 {
		t.Fatalf("attack samples = %d, want 32 (frames, end and the peak key)", rep.Clips[0].Samples)
	}
	mcacheNear(t, "bind min", rep.Bind.Min, [3]float64{-0.1, 0, 0}, 1e-6)
	mcacheNear(t, "bind max", rep.Bind.Max, [3]float64{0.1, 2, 0}, 1e-6)

	for _, c := range rep.Clips {
		p, err := sceneclothproxy.NewClipPoser(b, c.Name)
		if err != nil {
			t.Fatal(err)
		}
		dur, keys := p.Duration, p.KeyTimes()
		// Every sampled vertex lies in the clip's box, which lies in the combined box.
		sampled := abndPosedBox(t, b, c.Name, animSampleTimes(dur, 30, keys))
		if !abndContains(c.Bounds, sampled.box, 1e-6) {
			t.Fatalf("%s: sampled box %+v outside %+v", c.Name, sampled.box, c.Bounds)
		}
		if !abndContains(rep.Combined, c.Bounds, 0) {
			t.Fatalf("%s: clip box %+v outside combined %+v", c.Name, c.Bounds, rep.Combined)
		}
		// Against a 40x finer sampling the box is tight: within 1 cm of the true reach on every side.
		fine := abndPosedBox(t, b, c.Name, animSampleTimes(dur, 1200, keys)).out(0)
		for k := range 3 {
			if math.Abs(fine.Min[k]-c.Bounds.Min[k]) > 0.01 || math.Abs(fine.Max[k]-c.Bounds.Max[k]) > 0.01 {
				t.Fatalf("%s: box %+v not within 1 cm of the fine sampling %+v", c.Name, c.Bounds, fine)
			}
		}
	}
	// The attack swings the 2 m arm past horizontal: its outer corner reaches the full radius along -x.
	if got, want := rep.Clips[0].Bounds.Min[0], -math.Hypot(2, 0.1); math.Abs(got-want) > 2e-3 {
		t.Fatalf("attack min x = %v, want %v", got, want)
	}
	// The jump lifts the arm 1.5 m and the morph pushes it 0.3 m along +Z.
	if e := rep.Clips[1].Exceed; math.Abs(e.Pos[1]-1.5) > 1e-5 || math.Abs(e.Pos[2]-0.3) > 1e-5 {
		t.Fatalf("jump exceed %+v, want +1.5 y and +0.3 z", e)
	}
	if len(rep.Meshes) != 1 || rep.Meshes[0].Name != "arm" || rep.Meshes[0].Node < 0 || len(rep.Meshes[0].Clips) != 2 {
		t.Fatalf("meshes %+v", rep.Meshes)
	}

	// Determinism and a rest pose left as it was.
	again, err := ComputeAnimBounds(b, AnimBoundsOptions{FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal(rep)
	j2, _ := json.Marshal(again)
	if !bytes.Equal(j1, j2) {
		t.Fatalf("not deterministic:\n%s\n%s", j1, j2)
	}

	// Pad grows the animated boxes only.
	padded, err := ComputeAnimBounds(b, AnimBoundsOptions{Clips: []string{"jump"}, FPS: 30, Pad: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	if padded.Bind != rep.Bind || math.Abs(padded.Combined.Max[1]-(rep.Clips[1].Bounds.Max[1]+0.25)) > 1e-5 {
		t.Fatalf("padded %+v from %+v", padded.Combined, rep.Clips[1].Bounds)
	}
	if _, err := ComputeAnimBounds(b, AnimBoundsOptions{Clips: []string{"nope"}, FPS: 30}); err == nil {
		t.Fatal("unknown clip should fail")
	}
}

func TestAnimBoundsGLBAndEngines(t *testing.T) {
	glb := abndArmGLB(t)
	fixed, _, err := FixMeshBoundsGLBBytes(glb, DefaultMeshBoundsFixOptions())
	if err != nil {
		t.Fatal(err)
	}
	rep, err := ComputeAnimBounds(mcacheLoadBytes(t, glb), AnimBoundsOptions{FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	out, err := WriteAnimBoundsGLB(fixed, rep)
	if err != nil {
		t.Fatal(err)
	}
	cIn, _ := mbfxUnpackGLB(fixed)
	cOut, err := mbfxUnpackGLB(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cIn.binChunk, cOut.binChunk) || !bytes.Equal(cIn.doc["accessors"], cOut.doc["accessors"]) {
		t.Fatal("writing extras changed the accessors or the BIN chunk")
	}
	var doc struct {
		Scenes []struct {
			Extras map[string]animBoundsExtras `json:"extras"`
		} `json:"scenes"`
		Nodes []struct {
			Extras map[string]animBoundsExtras `json:"extras"`
		} `json:"nodes"`
	}
	raw, _ := json.Marshal(cOut.doc)
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	se := doc.Scenes[0].Extras[AnimBoundsExtrasKey]
	if se.Space != "model" || se.Combined != rep.Combined || se.Clips["attack"] != rep.Clips[0].Bounds {
		t.Fatalf("scene extras %+v", se)
	}
	ne := doc.Nodes[rep.Meshes[0].Node].Extras[AnimBoundsExtrasKey]
	if ne.Space != "node" || ne.Combined != rep.Meshes[0].Combined || ne.Bind != rep.Meshes[0].Bind {
		t.Fatalf("node extras %+v", ne)
	}

	files, err := AnimBoundsEngineFiles(rep, "arm.glb", AnimBoundsEngines)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]byte{}
	for _, f := range files {
		byName[f.Name] = f.Data
	}
	// Unity mirrors X: the model's -2 m reach becomes +2 m.
	var u animBoundsUnitySidecar
	if err := json.Unmarshal(byName["arm.bounds.unity.json"], &u); err != nil {
		t.Fatal(err)
	}
	if u.Combined.Max[0] != -rep.Combined.Min[0] || u.Combined.Min[0] != -rep.Combined.Max[0] || u.Combined.Max[1] != rep.Combined.Max[1] || len(u.Meshes) != 1 || u.Meshes[0].Name != "arm" {
		t.Fatalf("unity sidecar %+v from %+v", u, rep.Combined)
	}
	if len(byName["KilnAnimBounds.cs"]) == 0 || len(byName["arm.bounds.gd"]) == 0 || len(byName["arm.bounds.unreal.py"]) == 0 {
		t.Fatalf("files %v", len(files))
	}
}
