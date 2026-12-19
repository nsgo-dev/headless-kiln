package sceneimport

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// morphDAE is a Collada 1.4.1 document in metres with Y up: a face quad morphed by a NORMALIZED controller with two targets, smile (its top edge raised, with normals of its own) and frown (its bottom edge lowered), the second keyed through its MORPH_WEIGHT source's id and the first through the controller's id; and a lid quad morphed by a RELATIVE controller whose target lifts its top edge, skinned through the morph with a bind shape that doubles it.
const morphDAE = `<?xml version="1.0" encoding="utf-8"?>
<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1">
  <asset><unit name="meter" meter="1"/><up_axis>Y_UP</up_axis></asset>
  <library_geometries>
    <geometry id="face" name="face"><mesh>
      <source id="face-p"><float_array id="face-p-a" count="12">-0.5 -0.5 0 0.5 -0.5 0 0.5 0.5 0 -0.5 0.5 0</float_array><technique_common><accessor source="#face-p-a" count="4" stride="3"/></technique_common></source>
      <source id="face-n"><float_array id="face-n-a" count="3">0 0 1</float_array><technique_common><accessor source="#face-n-a" count="1" stride="3"/></technique_common></source>
      <vertices id="face-v"><input semantic="POSITION" source="#face-p"/></vertices>
      <triangles count="2"><input semantic="VERTEX" source="#face-v" offset="0"/><input semantic="NORMAL" source="#face-n" offset="1"/><p>0 0 1 0 2 0 0 0 2 0 3 0</p></triangles>
    </mesh></geometry>
    <geometry id="smile" name="smile"><mesh>
      <source id="smile-p"><float_array id="smile-p-a" count="12">-0.5 -0.5 0 0.5 -0.5 0 0.5 0.75 0 -0.5 0.75 0</float_array><technique_common><accessor source="#smile-p-a" count="4" stride="3"/></technique_common></source>
      <source id="smile-n"><float_array id="smile-n-a" count="3">0 0.6 0.8</float_array><technique_common><accessor source="#smile-n-a" count="1" stride="3"/></technique_common></source>
      <vertices id="smile-v"><input semantic="POSITION" source="#smile-p"/></vertices>
      <triangles count="2"><input semantic="VERTEX" source="#smile-v" offset="0"/><input semantic="NORMAL" source="#smile-n" offset="1"/><p>0 0 1 0 2 0 0 0 2 0 3 0</p></triangles>
    </mesh></geometry>
    <geometry id="frown" name="frown"><mesh>
      <source id="frown-p"><float_array id="frown-p-a" count="12">-0.5 -0.75 0 0.5 -0.75 0 0.5 0.5 0 -0.5 0.5 0</float_array><technique_common><accessor source="#frown-p-a" count="4" stride="3"/></technique_common></source>
      <vertices id="frown-v"><input semantic="POSITION" source="#frown-p"/></vertices>
      <triangles count="2"><input semantic="VERTEX" source="#frown-v" offset="0"/><p>0 1 2 0 2 3</p></triangles>
    </mesh></geometry>
    <geometry id="lid" name="lid"><mesh>
      <source id="lid-p"><float_array id="lid-p-a" count="12">-0.5 -0.5 0 0.5 -0.5 0 0.5 0.5 0 -0.5 0.5 0</float_array><technique_common><accessor source="#lid-p-a" count="4" stride="3"/></technique_common></source>
      <vertices id="lid-v"><input semantic="POSITION" source="#lid-p"/></vertices>
      <triangles count="2"><input semantic="VERTEX" source="#lid-v" offset="0"/><p>0 1 2 0 2 3</p></triangles>
    </mesh></geometry>
    <geometry id="lift" name="lift"><mesh>
      <source id="lift-p"><float_array id="lift-p-a" count="12">0 0 0 0 0 0 0 0 0.3 0 0 0.3</float_array><technique_common><accessor source="#lift-p-a" count="4" stride="3"/></technique_common></source>
      <vertices id="lift-v"><input semantic="POSITION" source="#lift-p"/></vertices>
      <triangles count="2"><input semantic="VERTEX" source="#lift-v" offset="0"/><p>0 1 2 0 2 3</p></triangles>
    </mesh></geometry>
  </library_geometries>
  <library_controllers>
    <controller id="faceMorph" name="faceMorph"><morph source="#face" method="NORMALIZED">
      <source id="faceMorph-targets"><IDREF_array id="faceMorph-targets-a" count="2">smile frown</IDREF_array><technique_common><accessor source="#faceMorph-targets-a" count="2"/></technique_common></source>
      <source id="faceMorph-weights"><float_array id="faceMorph-weights-a" count="2">0.25 0</float_array><technique_common><accessor source="#faceMorph-weights-a" count="2"/></technique_common></source>
      <targets><input semantic="MORPH_TARGET" source="#faceMorph-targets"/><input semantic="MORPH_WEIGHT" source="#faceMorph-weights"/></targets>
    </morph></controller>
    <controller id="lidMorph" name="lidMorph"><morph source="#lid" method="RELATIVE">
      <source id="lidMorph-targets"><IDREF_array id="lidMorph-targets-a" count="1">lift</IDREF_array><technique_common><accessor source="#lidMorph-targets-a" count="1"/></technique_common></source>
      <source id="lidMorph-weights"><float_array id="lidMorph-weights-a" count="1">1</float_array><technique_common><accessor source="#lidMorph-weights-a" count="1"/></technique_common></source>
      <targets><input semantic="MORPH_TARGET" source="#lidMorph-targets"/><input semantic="MORPH_WEIGHT" source="#lidMorph-weights"/></targets>
    </morph></controller>
    <controller id="lidSkin" name="lidSkin"><skin source="#lidMorph">
      <bind_shape_matrix>2 0 0 0 0 2 0 0 0 0 2 0 0 0 0 1</bind_shape_matrix>
      <source id="lidSkin-j"><Name_array id="lidSkin-j-a" count="1">J</Name_array><technique_common><accessor source="#lidSkin-j-a" count="1"/></technique_common></source>
      <source id="lidSkin-ibm"><float_array id="lidSkin-ibm-a" count="16">1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1</float_array><technique_common><accessor source="#lidSkin-ibm-a" count="1" stride="16"/></technique_common></source>
      <source id="lidSkin-w"><float_array id="lidSkin-w-a" count="1">1</float_array><technique_common><accessor source="#lidSkin-w-a" count="1"/></technique_common></source>
      <joints><input semantic="JOINT" source="#lidSkin-j"/><input semantic="INV_BIND_MATRIX" source="#lidSkin-ibm"/></joints>
      <vertex_weights count="4"><input semantic="JOINT" source="#lidSkin-j" offset="0"/><input semantic="WEIGHT" source="#lidSkin-w" offset="1"/><vcount>1 1 1 1</vcount><v>0 0 0 0 0 0 0 0</v></vertex_weights>
    </skin></controller>
  </library_controllers>
  <library_animations>
    <animation id="frownKeys">
      <source id="fk-t"><float_array id="fk-t-a" count="2">0 1</float_array><technique_common><accessor source="#fk-t-a" count="2"/></technique_common></source>
      <source id="fk-v"><float_array id="fk-v-a" count="2">0 1</float_array><technique_common><accessor source="#fk-v-a" count="2"/></technique_common></source>
      <sampler id="fk-s"><input semantic="INPUT" source="#fk-t"/><input semantic="OUTPUT" source="#fk-v"/></sampler>
      <channel source="#fk-s" target="faceMorph-weights(1)"/>
    </animation>
    <animation id="smileKeys">
      <source id="sk-t"><float_array id="sk-t-a" count="2">0 0.5</float_array><technique_common><accessor source="#sk-t-a" count="2"/></technique_common></source>
      <source id="sk-v"><float_array id="sk-v-a" count="2">0.25 0.75</float_array><technique_common><accessor source="#sk-v-a" count="2"/></technique_common></source>
      <sampler id="sk-s"><input semantic="INPUT" source="#sk-t"/><input semantic="OUTPUT" source="#sk-v"/></sampler>
      <channel source="#sk-s" target="faceMorph/MORPH_WEIGHT_ARRAY(0)"/>
    </animation>
  </library_animations>
  <library_visual_scenes><visual_scene id="s">
    <node id="faceNode" name="faceNode"><instance_controller url="#faceMorph"/></node>
    <node id="J" name="J" sid="J" type="JOINT"/>
    <node id="lidNode" name="lidNode"><instance_controller url="#lidSkin"><skeleton>#J</skeleton></instance_controller></node>
  </visual_scene></library_visual_scenes>
  <scene><instance_visual_scene url="#s"/></scene>
</COLLADA>
`

// TestReadColladaMorph reads both morph methods as glTF morph targets at their default weights, a skin of a morph with its bind shape applied to the offsets, and the weight keys of both addressing forms as one clip's weight channels, through to the GLB.
func TestReadColladaMorph(t *testing.T) {
	b, anims, rep, err := ReadCollada([]byte(morphDAE), nil, ".")
	if err != nil {
		t.Fatal(err)
	}
	if rep.MorphTargets != 3 || rep.Skins != 1 || slices.Contains(dropKinds(rep), "morph") {
		t.Fatalf("report %+v", rep)
	}
	var face, lid *scenemodel.Drawable
	for _, d := range b.Drawables {
		switch d.Object {
		case "faceNode":
			face = d
		case "lidNode":
			lid = d
		}
	}
	if face == nil || lid == nil || lid.Skin == nil {
		t.Fatalf("drawables %v", b.Drawables)
	}
	if got := face.MorphTargetNames(); !slices.Equal(got, []string{"smile", "frown"}) {
		t.Fatalf("face targets %v", got)
	}
	if got := face.MorphWeights(); !slices.Equal(got, []float32{0.25, 0}) {
		t.Errorf("face weights %v, want the controller's 0.25 and 0", got)
	}
	ft := face.MorphTargets(0)
	mesh := face.Parts[0].Mesh
	for i, p := range mesh.Positions {
		smile, frown := math3d.Vec3{}, math3d.Vec3{}
		if p.Y > 0 {
			smile.Y = 0.25
		} else {
			frown.Y = -0.25
		}
		if !near(ft[0].Positions[i], smile, 1e-6) || !near(ft[1].Positions[i], frown, 1e-6) {
			t.Errorf("vertex %v offsets %v and %v, want %v and %v", p, ft[0].Positions[i], ft[1].Positions[i], smile, frown)
		}
		if ft[0].Normals == nil || !near(ft[0].Normals[i], math3d.Vec3{Y: 0.6, Z: -0.2}, 1e-6) {
			t.Errorf("smile normal offsets %v, want (0, 0.6, -0.2)", ft[0].Normals)
		}
	}
	if ft[1].Normals != nil {
		t.Errorf("frown has normal offsets %v, but its geometry has no normals", ft[1].Normals)
	}
	if got := lid.MorphWeights(); !slices.Equal(got, []float32{1}) {
		t.Errorf("lid weights %v", got)
	}
	lt := lid.MorphTargets(0)
	for i, p := range lid.Parts[0].Mesh.Positions {
		want := math3d.Vec3{}
		if p.Y > 0 {
			want.Z = 0.6
		}
		if !near(lt[0].Positions[i], want, 1e-6) || !near(p, math3d.Vec3{X: p.X, Y: p.Y}, 1e-6) || p.Y != 1 && p.Y != -1 {
			t.Errorf("lid vertex %v offset %v, want the bind shape's doubled quad lifted by %v", p, lt[0].Positions[i], want)
		}
	}

	if len(anims) != 1 || !slices.Equal(anims[0].Times, []float32{0, 0.5, 1}) {
		t.Fatalf("clips %+v, want one clip at the keys' union", anims)
	}
	var weights *scenemodel.GLBChannel
	for i, ch := range anims[0].Channels {
		if ch.Path == scenemodel.GLBPathWeights && ch.Node == face.Node {
			weights = &anims[0].Channels[i]
		}
	}
	if weights == nil || len(anims[0].Channels) != 1 {
		t.Fatalf("channels %+v, want the face's weights alone", anims[0].Channels)
	}
	for k, want := range [][]float32{{0.25, 0}, {0.75, 0.5}, {0.75, 1}} {
		if !slices.Equal(weights.Weights[k], want) {
			t.Errorf("key %d weights %v, want %v", k, weights.Weights[k], want)
		}
	}

	glb, _, err := ConvertCollada([]byte(morphDAE), nil, ".")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	targets, defaults := 0, 0
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			targets += len(p.Targets)
		}
		for _, w := range m.Weights {
			if w != 0 {
				defaults++
			}
		}
	}
	if targets != 3 || defaults != 2 || len(doc.Animations) != 1 || doc.Animations[0].Channels[0].Path != "weights" {
		t.Errorf("GLB: %d targets, %d non-zero default weights, clips %+v", targets, defaults, doc.Animations)
	}
	again, _, err := ConvertCollada([]byte(morphDAE), nil, ".")
	if err != nil || !bytes.Equal(glb, again) {
		t.Errorf("two conversions differ (%v)", err)
	}

	// Malformed morphs warn and draw the base geometry, never fail or panic.
	data := []byte(morphDAE)
	rng := rand.New(rand.NewPCG(9, 10))
	for range 300 {
		bad := bytes.Clone(data)
		for range 1 + rng.IntN(4) {
			const junk = "0123456789 -.<>/\"#e()"
			bad[rng.IntN(len(bad))] = junk[rng.IntN(len(junk))]
		}
		_, _, _ = ConvertCollada(bad, nil, ".")
	}
	for n := 0; n < len(data); n += 61 {
		_, _, _, _ = ReadCollada(data[:n], nil, ".")
	}
}
