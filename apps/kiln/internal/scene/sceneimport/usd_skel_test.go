package sceneimport

import (
	"archive/zip"
	"bytes"
	"image/color"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// skinnedScene is a rig of three joints, hips at the origin with spine a metre above it and head a metre above that, skinning a square tube of three rings with blended weights and a bulge morph target; a crate beside it has a squash morph target of its own and no skin. Its clip turns the spine and moves the hips over three keys, keys both morphs' weights and slides the crate.
func skinnedScene() (*scenemodel.Built, *scenemodel.GLBAnimation) {
	layer := scene3d.NewNode("main")
	rig := scene3d.NewNode("rig")
	hips, spine, head := scene3d.NewNode("hips"), scene3d.NewNode("spine"), scene3d.NewNode("head")
	spine.SetPosition(math3d.Vec3{Y: 1})
	head.SetPosition(math3d.Vec3{Y: 1})
	_ = layer.AddChild(rig)
	_ = rig.AddChild(hips)
	_ = hips.AddChild(spine)
	_ = spine.AddChild(head)
	body := scene3d.NewNode("body")
	_ = layer.AddChild(body)
	inv := func(y float32) math3d.Mat4 {
		m := math3d.Mat4Identity()
		m[13] = -y
		return m
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{hips, spine, head}, InverseBind: []math3d.Mat4{inv(0), inv(1), inv(2)}}
	var mesh render3d.Mesh
	ps := &scenemodel.PartSkin{}
	var bulge []math3d.Vec3
	for ring := range 3 {
		for _, c := range [][2]float32{{-0.2, -0.2}, {0.2, -0.2}, {0.2, 0.2}, {-0.2, 0.2}} {
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: c[0], Y: float32(ring), Z: c[1]})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{X: c[0], Z: c[1]}.Norm())
			switch ring {
			case 0:
				ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{0, 1}), append(ps.Weights, math3d.Vec4{X: 0.8, Y: 0.2})
			case 1:
				ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{1, 0, 2}), append(ps.Weights, math3d.Vec4{X: 0.55, Y: 0.25, Z: 0.2})
			default:
				ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{2, 1}), append(ps.Weights, math3d.Vec4{X: 0.7, Y: 0.3})
			}
			bulge = append(bulge, math3d.Vec3{X: c[0] * float32(ring%2), Z: c[1] * float32(ring%2)})
		}
	}
	for ring := range 2 {
		for s := range 4 {
			a, b := uint32(ring*4+s), uint32(ring*4+(s+1)%4)
			mesh.Indices = append(mesh.Indices, a, b, b+4, a, b+4, a+4)
		}
	}
	mat := scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5, NormalScale: 1, OcclusionStrength: 1}
	d := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, Material: mat, MaterialID: 1, Skin: ps}}}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: bulge}}); err != nil {
		panic(err)
	}

	crate := scene3d.NewNode("crate")
	crate.SetPosition(math3d.Vec3{X: 2})
	_ = layer.AddChild(crate)
	box := render3d.Mesh{Positions: []math3d.Vec3{{X: -0.5}, {X: 0.5}, {X: 0.5, Y: 1}, {X: -0.5, Y: 1}}, Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}}
	cd := &scenemodel.Drawable{Node: crate, Object: "crate", Parts: []scenemodel.Part{{Mesh: box, MeshID: 2, Material: mat, MaterialID: 1}}}
	squash := []math3d.Vec3{{}, {}, {Y: -0.5}, {Y: -0.5}}
	if err := cd.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "squash", Positions: squash}}); err != nil {
		panic(err)
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d, cd},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"rig": rig, "body": body, "crate": crate},
	}
	turn := func(a float32) math3d.Quat { return math3d.QuatFromAxisAngle(math3d.Vec3{X: 0.3, Z: 1}.Norm(), a) }
	clip := &scenemodel.GLBAnimation{
		Name:  "sway",
		Times: []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{
			{Node: spine, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{turn(0), turn(0.4), turn(-0.3)}},
			{Node: hips, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {X: 0.25, Y: 0.1}, {X: -0.1}}},
			{Node: body, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {1}, {0.5}}},
			{Node: crate, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0.25}, {0}, {1}}},
			{Node: crate, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{X: 2}, {X: 2, Y: 0.5}, {X: 3}}},
		},
	}
	return b, clip
}

// jointParents maps each joint of d's skin to the name of its nearest ancestor that is a joint, "" for a root joint.
func jointParents(d *scenemodel.Drawable) map[string]string {
	out := map[string]string{}
	for _, j := range d.Skin.Joints {
		parent := ""
		for p := j.Parent(); p != nil && parent == ""; p = p.Parent() {
			if slices.Contains(d.Skin.Joints, p) {
				parent = p.Name
			}
		}
		out[j.Name] = parent
	}
	return out
}

// vertexWeights returns, per vertex position of d's first part, its joints' weights by joint name.
func vertexWeights(d *scenemodel.Drawable) map[math3d.Vec3]map[string]float32 {
	p := d.Parts[0]
	out := map[math3d.Vec3]map[string]float32{}
	for v, pos := range p.Mesh.Positions {
		w := map[string]float32{}
		ws := [4]float32{p.Skin.Weights[v].X, p.Skin.Weights[v].Y, p.Skin.Weights[v].Z, p.Skin.Weights[v].W}
		for k, j := range p.Skin.Joints[v] {
			if ws[k] != 0 {
				w[d.Skin.Joints[j].Name] += ws[k]
			}
		}
		out[pos] = w
	}
	return out
}

func drawableOf(b *scenemodel.Built, object string) *scenemodel.Drawable {
	for _, d := range b.Drawables {
		if d.Object == object {
			return d
		}
	}
	return nil
}

// TestReadUSDSkelRoundTrip exports a skinned, morphed and animated scene to USD and reads it back: the same joint hierarchy, each vertex's weights within 1e-4, the clip's key times and values on the joints, the morph targets' deltas and weights, the unskinned crate's blend shape as a morph target of a rigid mesh, and its time-sampled translate as a node channel.
func TestReadUSDSkelRoundTrip(t *testing.T) {
	src, clip := skinnedScene()
	srcBody := drawableOf(src, "body")
	wantParents := jointParents(srcBody)
	wantWeights := vertexWeights(srcBody)
	wantBulge := map[math3d.Vec3]math3d.Vec3{}
	for i, p := range srcBody.Parts[0].Mesh.Positions {
		wantBulge[p] = srcBody.MorphTargets(0)[0].Positions[i]
	}
	layer, _, _, err := sceneexportcamera.EncodeUSDA(src, sceneexportsolid.SolidOptions{Animation: clip, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"rig.usda": {Data: layer}}
	got, anims, rep, err := ReadUSD(fsys, "rig.usda")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v from Kiln's own export", rep.Dropped)
	}
	if rep.Skins != 1 || rep.Joints != 3 || rep.MorphTargets != 2 || !slices.Equal(rep.Clips, []string{"animation"}) {
		t.Errorf("report %+v", rep)
	}
	var body *scenemodel.Drawable
	for _, d := range got.Drawables {
		if d.Skin != nil {
			body = d
		}
	}
	if body == nil {
		t.Fatalf("no skinned drawable in %v", got.Drawables)
	}
	if gp := jointParents(body); !mapsEqual(gp, wantParents) {
		t.Errorf("joint parents %v, want %v", gp, wantParents)
	}
	gotWeights := vertexWeights(body)
	matched := 0
	for pos, w := range gotWeights {
		for spos, sw := range wantWeights {
			if !near(pos, spos, 1e-5) {
				continue
			}
			matched++
			for name, x := range sw {
				if math.Abs(float64(w[name]-x)) > 1e-4 {
					t.Errorf("vertex %v weighs %v on %s, want %v", pos, w[name], name, x)
				}
			}
			if len(w) != len(sw) {
				t.Errorf("vertex %v weighs on %v, want %v", pos, w, sw)
			}
		}
	}
	if matched != len(wantWeights) {
		t.Errorf("%d of %d vertices found at their source positions", matched, len(wantWeights))
	}
	// Posed by the joints at rest, every vertex stays where it is.
	part := body.Parts[0]
	for v, pos := range part.Mesh.Positions {
		var posed math3d.Vec3
		ws := [4]float32{part.Skin.Weights[v].X, part.Skin.Weights[v].Y, part.Skin.Weights[v].Z, part.Skin.Weights[v].W}
		for k, j := range part.Skin.Joints[v] {
			posed = posed.Add(body.Skin.Joints[j].WorldMatrix().Mul(body.Skin.InverseBind[j]).TransformPoint(pos).Scale(ws[k]))
		}
		if !near(posed, pos, 1e-5) {
			t.Errorf("vertex %v rests at %v", pos, posed)
		}
	}
	if names := body.MorphTargetNames(); !slices.Equal(names, []string{"bulge"}) {
		t.Fatalf("body targets %v", names)
	}
	for i, p := range part.Mesh.Positions {
		if d := body.MorphTargets(0)[0].Positions[i]; !near(d, wantBulge[p], 1e-6) {
			t.Errorf("bulge at %v is %v, want %v", p, d, wantBulge[p])
		}
	}
	crate := drawableOf(got, "Mesh")
	if crate == nil || crate.Skin != nil || !slices.Equal(crate.MorphTargetNames(), []string{"squash"}) {
		t.Fatalf("crate drawable %+v, want a rigid mesh with the squash target", crate)
	}
	for i, p := range crate.Parts[0].Mesh.Positions {
		want := math3d.Vec3{}
		if p.Y > 0.5 {
			want.Y = -0.5
		}
		if d := crate.MorphTargets(0)[0].Positions[i]; !near(d, want, 1e-6) {
			t.Errorf("squash at %v is %v, want %v", p, d, want)
		}
	}
	if w := crate.Node.WorldMatrix(); math.Abs(float64(w[12]-2)) > 1e-6 {
		t.Errorf("crate mesh at %v, want 2 m along X", w)
	}

	if len(anims) != 1 {
		t.Fatalf("clips %+v", anims)
	}
	a := anims[0]
	if len(a.Times) != len(clip.Times) {
		t.Fatalf("times %v, want %v", a.Times, clip.Times)
	}
	for k := range a.Times {
		if math.Abs(float64(a.Times[k]-clip.Times[k])) > 1e-6 {
			t.Errorf("time %d = %v, want %v", k, a.Times[k], clip.Times[k])
		}
	}
	find := func(node string, path scenemodel.GLBPath) *scenemodel.GLBChannel {
		for i, ch := range a.Channels {
			if ch.Node != nil && ch.Node.Name == node && ch.Path == path {
				return &a.Channels[i]
			}
		}
		return nil
	}
	for _, want := range clip.Channels {
		name := want.Node.Name
		switch {
		case want.Path == scenemodel.GLBPathWeights && name == "body":
			name = body.Node.Name
		case want.Path == scenemodel.GLBPathWeights && name == "crate":
			name = crate.Node.Name
		}
		ch := find(name, want.Path)
		if ch == nil {
			t.Errorf("no %s channel on %s", want.Path, name)
			continue
		}
		for k := range clip.Times {
			switch want.Path {
			case scenemodel.GLBPathRotation:
				q, w := ch.Rotations[k], want.Rotations[k]
				if math.Abs(math.Abs(float64(q.Dot(w)))-1) > 1e-6 {
					t.Errorf("%s rotation %d = %v, want %v", name, k, q, w)
				}
			case scenemodel.GLBPathTranslation:
				if !near(ch.Translations[k], want.Translations[k], 1e-5) {
					t.Errorf("%s translation %d = %v, want %v", name, k, ch.Translations[k], want.Translations[k])
				}
			case scenemodel.GLBPathWeights:
				if !slices.Equal(ch.Weights[k], want.Weights[k]) {
					t.Errorf("%s weights %d = %v, want %v", name, k, ch.Weights[k], want.Weights[k])
				}
			}
		}
	}

	// The conversion is deterministic.
	g1, _, err := ConvertUSD(fsys, "rig.usda")
	if err != nil {
		t.Fatal(err)
	}
	g2, _, err := ConvertUSD(fsys, "rig.usda")
	if err != nil || !bytes.Equal(g1, g2) {
		t.Errorf("two conversions differ (%v)", err)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// skelStage is a UsdSkel stage written after Pixar's UsdSkel documentation rather than Kiln's export: centimetres with Z up, a SkelRoot whose binding the mesh inherits, the mesh's own skel:joints order, five influences per point at elementSize 5, a geomBindTransform that lifts the mesh, a sparse blend shape by pointIndices, a SkelAnimation naming one joint at time codes 0 and 12 of 24 per second, and a time-sampled rotateZ on a prop.
const skelStage = `#usda 1.0
(
    metersPerUnit = 0.01
    upAxis = "Z"
    timeCodesPerSecond = 24
    startTimeCode = 0
    endTimeCode = 12
)

def SkelRoot "Char" (
    prepend apiSchemas = ["SkelBindingAPI"]
)
{
    rel skel:skeleton = </Char/Skel>
    rel skel:animationSource = </Char/Anim>

    def Skeleton "Skel"
    {
        uniform token[] joints = ["Root", "Root/Arm", "Root/Arm/Hand", "Root/Leg", "Root/Head"]
        uniform matrix4d[] bindTransforms = [( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 0, 1) ), ( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 100, 1) ), ( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 150, 1) ), ( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, -50, 1) ), ( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 200, 1) )]
    }

    def SkelAnimation "Anim"
    {
        uniform token[] joints = ["Root/Arm"]
        float3[] translations = [(0, 0, 100)]
        quatf[] rotations.timeSamples = {
            0: [(1, 0, 0, 0)],
            12: [(0.70710677, 0.70710677, 0, 0)],
        }
        half3[] scales = [(1, 1, 1)]
        uniform token[] blendShapes = ["puff"]
        float[] blendShapeWeights.timeSamples = {
            0: [0.5],
            12: [1],
        }
    }

    def Mesh "Body" (
        prepend apiSchemas = ["SkelBindingAPI"]
    )
    {
        int[] faceVertexCounts = [4, 4]
        int[] faceVertexIndices = [0, 1, 2, 3, 3, 2, 4, 5]
        point3f[] points = [(-10, 0, 0), (10, 0, 0), (10, 0, 100), (-10, 0, 100), (10, 0, 200), (-10, 0, 200)]
        uniform token[] skel:joints = ["Root/Arm", "Root", "Root/Arm/Hand", "Root/Leg", "Root/Head"]
        int[] primvars:skel:jointIndices = [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 1, 2, 3, 4, 0, 1, 2, 3, 4, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0] (
            elementSize = 5
            interpolation = "vertex"
        )
        float[] primvars:skel:jointWeights = [0.6, 0.4, 0, 0, 0, 0.6, 0.4, 0, 0, 0, 0.3, 0.3, 0.2, 0.1, 0.1, 0.3, 0.3, 0.2, 0.1, 0.1, 0.5, 0.5, 0, 0, 0, 0.5, 0.5, 0, 0, 0] (
            elementSize = 5
            interpolation = "vertex"
        )
        matrix4d primvars:skel:geomBindTransform = ( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 0, 1) )
        uniform token[] skel:blendShapes = ["puff"]
        rel skel:blendShapeTargets = [</Char/Body/Puff>]

        def BlendShape "Puff"
        {
            uniform vector3f[] offsets = [(0, 20, 0), (0, 20, 0)]
            uniform int[] pointIndices = [4, 5]
        }
    }
}

def Xform "Prop"
{
    float xformOp:rotateZ.timeSamples = {
        0: 0,
        12: 90,
    }
    uniform token[] xformOpOrder = ["xformOp:rotateZ"]

    def Mesh "Tri"
    {
        int[] faceVertexCounts = [3]
        int[] faceVertexIndices = [0, 1, 2]
        point3f[] points = [(0, 0, 0), (10, 0, 0), (0, 10, 0)]
    }
}
`

// TestReadUSDSkelHandWritten reads a UsdSkel stage written as Pixar documents it: inherited bindings, the mesh's joint order, the four strongest of five influences, the sparse blend shape, keys at the stage's time codes per second in its units and up axis, and a time-sampled prim transform.
func TestReadUSDSkelHandWritten(t *testing.T) {
	got, anims, rep, err := ReadUSD(fstest.MapFS{"char.usda": {Data: []byte(skelStage)}}, "char.usda")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Skins != 1 || rep.Joints != 5 || rep.MorphTargets != 1 || !slices.Contains(dropKinds(rep), "skin_influences") {
		t.Errorf("report %+v", rep)
	}
	body := drawableOf(got, "Body")
	if body == nil || body.Skin == nil || body.Skin.Joints[0].Name != "Arm" || body.Skin.Joints[1].Name != "Root" || body.Skin.Joints[0].Parent() != body.Skin.Joints[1] {
		t.Fatalf("body %+v, want the mesh's joint order with Arm under Root", body)
	}
	part := body.Parts[0]
	for v, pos := range part.Mesh.Positions {
		w := part.Skin.Weights[v]
		if math.Abs(float64(w.X+w.Y+w.Z+w.W)-1) > 1e-6 {
			t.Errorf("vertex %v weights %v do not sum to 1", pos, w)
		}
		if pos.Y > 0.5 && pos.Y < 1.5 && (w.W == 0 || math.Abs(float64(w.X)-0.3/0.9) > 1e-6) {
			t.Errorf("middle vertex %v weights %v, want the four strongest of five renormalised", pos, w)
		}
		puff := body.MorphTargets(0)[0].Positions[v]
		// The file's +Y is glTF's -Z, in metres.
		if want := (math3d.Vec3{Z: -0.2}); pos.Y > 1.5 && !near(puff, want, 1e-6) || pos.Y < 1.5 && puff != (math3d.Vec3{}) {
			t.Errorf("puff at %v is %v", pos, puff)
		}
	}
	if w := body.MorphWeights(); !slices.Equal(w, []float32{0.5}) {
		t.Errorf("default weights %v, want the first sample", w)
	}
	if len(anims) != 1 || !slices.Equal(anims[0].Times, []float32{0, 0.5}) {
		t.Fatalf("clips %+v, want keys at 0 and 0.5 s", anims)
	}
	var armRot, propRot, weights *scenemodel.GLBChannel
	for i, ch := range anims[0].Channels {
		switch {
		case ch.Node.Name == "Arm" && ch.Path == scenemodel.GLBPathRotation:
			armRot = &anims[0].Channels[i]
		case ch.Node.Name == "Prop" && ch.Path == scenemodel.GLBPathRotation:
			propRot = &anims[0].Channels[i]
		case ch.Path == scenemodel.GLBPathWeights:
			weights = &anims[0].Channels[i]
		}
	}
	if armRot == nil || propRot == nil || weights == nil {
		t.Fatalf("channels %+v", anims[0].Channels)
	}
	// A quarter turn about the file's X is one about glTF's X; about the file's Z, one about glTF's Y.
	if q := armRot.Rotations[1]; math.Abs(math.Abs(float64(q.Dot(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, math.Pi/2))))-1) > 1e-6 {
		t.Errorf("arm at the last key %v", q)
	}
	if q := propRot.Rotations[1]; math.Abs(math.Abs(float64(q.Dot(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2))))-1) > 1e-6 {
		t.Errorf("prop at the last key %v", q)
	}
	if !slices.Equal(weights.Weights[1], []float32{1}) {
		t.Errorf("weights %v", weights.Weights)
	}
}

// TestReadUSDSkelRefuses holds malformed skeletons, bindings, blend shapes and animations to warnings: the mesh is read at its rest points, never an error or a panic.
func TestReadUSDSkelRefuses(t *testing.T) {
	for name, edit := range map[string][2]string{
		"short bind":     {`, ( (1, 0, 0, 0), (0, 1, 0, 0), (0, 0, 1, 0), (0, 0, 200, 1) )]`, `]`},
		"no skeleton":    {`rel skel:skeleton = </Char/Skel>`, `rel skel:skeleton = </Char/Nope>`},
		"weights short":  {`0.5, 0.5, 0, 0, 0] (`, `0.5] (`},
		"element size":   {`elementSize = 5`, `elementSize = 500`},
		"bad offsets":    {`(0, 20, 0), (0, 20, 0)]`, `(0, 20, 0)]`},
		"bad points":     {`pointIndices = [4, 5]`, `pointIndices = [4, 50]`},
		"anim joints":    {`uniform token[] joints = ["Root/Arm"]`, `uniform token[] joints = ["Leg"]`},
		"short rotation": {`12: [(0.70710677, 0.70710677, 0, 0)],`, `12: [],`},
	} {
		stage := strings.Replace(skelStage, edit[0], edit[1], 1)
		if stage == skelStage {
			t.Fatalf("%s: the edit does not apply", name)
		}
		_, _, rep, err := ReadUSD(fstest.MapFS{"char.usda": {Data: []byte(stage)}}, "char.usda")
		if err != nil || len(rep.Dropped) == 0 {
			t.Errorf("%s: %v, dropped %v", name, err, rep.Dropped)
		}
	}
	data := []byte(skelStage)
	rng := rand.New(rand.NewPCG(11, 12))
	for range 300 {
		bad := bytes.Clone(data)
		for range 1 + rng.IntN(4) {
			const junk = "0123456789 -.()[]{}<>/\"#e,:="
			bad[rng.IntN(len(bad))] = junk[rng.IntN(len(junk))]
		}
		_, _, _, _ = ReadUSD(fstest.MapFS{"char.usda": {Data: bad}}, "char.usda")
	}
}

// TestReadUSDBinary reads a stage Blender wrote as a binary layer and as a package with its texture, a skinned box with two materials and a shape key, and holds them to each other.
func TestReadUSDBinary(t *testing.T) {
	read := func(name string) (*scenemodel.Built, []byte) {
		data, err := os.ReadFile("../../formats/usdread/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		fsys := fstest.MapFS{name: {Data: data}, "textures/tiles.png": {Data: pngBytes(t, color.NRGBA{200, 100, 50, 255})}}
		if name == "blender.usdz" {
			delete(fsys, "textures/tiles.png")
		}
		got, anims, rep, err := ReadUSD(fsys, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if rep.Triangles != 12 || rep.Materials != 2 || rep.Textures != 1 || rep.Skins != 1 || rep.Joints != 2 || rep.MorphTargets != 1 || rep.Up != "+z" {
			t.Errorf("%s: report %+v", name, rep)
		}
		paint, brass := materialByName(got, "Paint"), materialByName(got, "Brass")
		if paint == nil || brass == nil || paint.BaseColorTexture == nil || paint.BaseColorTexture.Image == nil || math.Abs(float64(paint.Roughness-0.3)) > 1e-6 || brass.Metallic != 1 || math.Abs(float64(brass.BaseColor.X-0.8)) > 1e-6 {
			t.Errorf("%s: paint %+v, brass %+v", name, paint, brass)
		}
		box := drawableOf(got, "Cube")
		if box == nil || box.Skin == nil || len(box.Skin.Joints) != 2 {
			t.Fatalf("%s: box %+v", name, box)
		}
		if len(anims) != 1 || len(anims[0].Times) != 3 {
			t.Fatalf("%s: clips %+v, want one of three keys", name, anims)
		}
		tip := false
		for _, ch := range anims[0].Channels {
			if ch.Node.Name == "tip" && ch.Path == scenemodel.GLBPathRotation {
				q := ch.Rotations[2]
				tip = math.Abs(math.Abs(float64(q.W))-math.Cos(0.5)) < 1e-5
			}
			if ch.Path == scenemodel.GLBPathWeights && !slices.Equal(ch.Weights[2], []float32{1}) {
				t.Errorf("%s: weights %v", name, ch.Weights)
			}
		}
		if !tip {
			t.Errorf("%s: the tip does not turn a radian: %+v", name, anims[0].Channels)
		}
		glb, _, err := ConvertUSD(fsys, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return got, glb
	}
	crate, _ := read("blender.usdc")
	pkg, first := read("blender.usdz")
	if _, again := read("blender.usdz"); !bytes.Equal(first, again) {
		t.Error("two conversions differ")
	}
	a, b := trianglesByMaterial(crate), trianglesByMaterial(pkg)
	for _, m := range []string{"Paint", "Brass"} {
		if len(a[m]) == 0 || !slices.Equal(a[m], b[m]) {
			t.Errorf("%s: corners %v in the layer, %v in the package", m, a[m], b[m])
		}
	}
	// The faces of the box do not share normals, so each of its 6 faces has 4 vertices and none more.
	n := 0
	for _, p := range drawableOf(crate, "Cube").Parts {
		n += len(p.Mesh.Positions)
	}
	if n != 24 {
		t.Errorf("the box has %d vertices, want 24", n)
	}
}

// TestReadUSDNestedPackages reads a package that a layer refers to, beside it and inside a package of its own, as Apple's tools nest them, with the textures it holds.
func TestReadUSDNestedPackages(t *testing.T) {
	inner, err := os.ReadFile("../../formats/usdread/testdata/blender.usdz")
	if err != nil {
		t.Fatal(err)
	}
	layer := []byte("#usda 1.0\n(\n metersPerUnit = 1\n upAxis = \"Z\"\n)\ndef \"A\" (\n references = @0/post.usdz@\n)\n{\n}\n")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []struct {
		name string
		data []byte
	}{{"root.usda", layer}, {"0/post.usdz", inner}} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	for name, fsys := range map[string]fstest.MapFS{
		"beside.usda": {"beside.usda": {Data: layer}, "0/post.usdz": {Data: inner}},
		"outer.usdz":  {"outer.usdz": {Data: buf.Bytes()}},
		"twice.usda":  {"twice.usda": {Data: bytes.Replace(layer, []byte("@0/post.usdz@"), []byte("@./in/outer.usdz[0/post.usdz]@"), 1)}, "in/outer.usdz": {Data: buf.Bytes()}},
	} {
		got, _, rep, err := ReadUSD(fsys, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		p := materialByName(got, "Paint")
		if rep.Triangles != 12 || rep.Skins != 1 || rep.Textures != 1 || p == nil || p.BaseColorTexture == nil {
			t.Errorf("%s: report %+v, paint %+v", name, rep, p)
		}
	}
	// A package that is not there is left out as another layer is, and one that is damaged is an error.
	for _, c := range []struct {
		fsys fstest.MapFS
		want string
	}{
		{fstest.MapFS{"a.usda": {Data: layer}}, "no triangles"},
		{fstest.MapFS{"a.usda": {Data: layer}, "0/post.usdz": {Data: inner[:300]}}, "not a valid zip file"},
		{fstest.MapFS{"a.usda": {Data: layer}, "0/post.usdz/x": {Data: inner}}, "not a USD layer"},
	} {
		if _, _, _, err := ReadUSD(c.fsys, "a.usda"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v, want an error with %q", err, c.want)
		}
	}
}

// TestReadUSDColourRange reads colours a rounding error over 1, which Apple's icons have, as ones glTF takes.
func TestReadUSDColourRange(t *testing.T) {
	layer := "#usda 1.0\ndef Mesh \"A\"\n{\n int[] faceVertexCounts = [3]\n int[] faceVertexIndices = [0, 1, 2]\n point3f[] points = [(0, 0, 0), (1, 0, 0), (0, 1, 0)]\n rel material:binding = </M>\n}\ndef Material \"M\"\n{\n token outputs:surface.connect = </M/S.outputs:surface>\n def Shader \"S\"\n {\n  uniform token info:id = \"UsdPreviewSurface\"\n  color3f inputs:diffuseColor = (1.0000241, -0.25, 0.5)\n  token outputs:surface\n }\n}\n"
	fsys := fstest.MapFS{"a.usda": {Data: []byte(layer)}}
	got, _, _, err := ReadUSD(fsys, "a.usda")
	if err != nil {
		t.Fatal(err)
	}
	if c := materialByName(got, "M").BaseColor; c != (math3d.Vec4{X: 1, Z: 0.5, W: 1}) {
		t.Errorf("base colour %v", c)
	}
	if _, _, err := ConvertUSD(fsys, "a.usda"); err != nil {
		t.Error(err)
	}
}
