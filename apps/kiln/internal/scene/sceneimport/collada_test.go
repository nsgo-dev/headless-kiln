package sceneimport

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// handDAE is a Collada 1.5 document in centimetres with Z up: a node turned, scaled and moved holding, through instance_node, a geometry of a quad (polylist) and a triangle with VERTEX, NORMAL and TEXCOORD at their own offsets, bound to a translucent phong and a textured lambert, plus a camera the import leaves out.
const handDAE = `<?xml version="1.0" encoding="utf-8"?>
<COLLADA xmlns="http://www.collada.org/2008/03/COLLADASchema" version="1.5.0">
  <asset>
    <contributor><authoring_tool>hand</authoring_tool></contributor>
    <unit name="centimeter" meter="0.01"/>
    <up_axis>Z_UP</up_axis>
  </asset>
  <library_images>
    <image id="wood-img"><init_from><ref>tex/wood%20grain.png</ref></init_from></image>
  </library_images>
  <library_effects>
    <effect id="red-fx">
      <profile_COMMON>
        <technique sid="common">
          <phong>
            <diffuse><color>1 0 0 1</color></diffuse>
            <specular><color>1 1 1 1</color></specular>
            <shininess><float>50</float></shininess>
            <transparent opaque="A_ONE"><color>1 1 1 0.5</color></transparent>
            <transparency><float>1</float></transparency>
          </phong>
        </technique>
      </profile_COMMON>
    </effect>
    <effect id="wood-fx">
      <profile_COMMON>
        <newparam sid="wood-sampler"><sampler2D><instance_image url="#wood-img"/></sampler2D></newparam>
        <technique sid="common">
          <lambert>
            <diffuse><texture texture="wood-sampler" texcoord="UV0"/></diffuse>
          </lambert>
        </technique>
      </profile_COMMON>
    </effect>
  </library_effects>
  <library_materials>
    <material id="red" name="Red"><instance_effect url="#red-fx"/></material>
    <material id="wood" name="Wood"><instance_effect url="#wood-fx"/></material>
  </library_materials>
  <library_geometries>
    <geometry id="shape" name="shape">
      <mesh>
        <source id="pos">
          <float_array id="pos-a" count="21">0 0 0 10 0 0 10 10 0 0 10 0 0 0 5 10 0 5 0 10 5</float_array>
          <technique_common><accessor source="#pos-a" count="7" stride="3"/></technique_common>
        </source>
        <source id="nrm">
          <float_array id="nrm-a" count="3">0 0 1</float_array>
          <technique_common><accessor source="#nrm-a" count="1" stride="3"/></technique_common>
        </source>
        <source id="uv">
          <float_array id="uv-a" count="8">0 0 1 0 1 1 0 1</float_array>
          <technique_common><accessor source="#uv-a" count="4" stride="2"/></technique_common>
        </source>
        <vertices id="verts"><input semantic="POSITION" source="#pos"/></vertices>
        <polylist material="matA" count="1">
          <input semantic="VERTEX" source="#verts" offset="0"/>
          <input semantic="NORMAL" source="#nrm" offset="1"/>
          <input semantic="TEXCOORD" source="#uv" offset="2" set="0"/>
          <vcount>4</vcount>
          <p>0 0 0 1 0 1 2 0 2 3 0 3</p>
        </polylist>
        <triangles material="matB" count="1">
          <input semantic="VERTEX" source="#verts" offset="0"/>
          <input semantic="NORMAL" source="#nrm" offset="1"/>
          <input semantic="TEXCOORD" source="#uv" offset="2" set="0"/>
          <p>4 0 0 5 0 1 6 0 3</p>
        </triangles>
      </mesh>
    </geometry>
  </library_geometries>
  <library_nodes>
    <node id="part-lib" name="part">
      <instance_geometry url="#shape">
        <bind_material><technique_common>
          <instance_material symbol="matA" target="#red"/>
          <instance_material symbol="matB" target="#wood"/>
        </technique_common></bind_material>
      </instance_geometry>
    </node>
  </library_nodes>
  <library_visual_scenes>
    <visual_scene id="scene">
      <node id="root" name="root">
        <translate>100 0 0</translate>
        <rotate>0 0 1 90</rotate>
        <scale>2 2 2</scale>
        <instance_node url="#part-lib"/>
        <instance_camera url="#cam"/>
      </node>
    </visual_scene>
  </library_visual_scenes>
  <scene><instance_visual_scene url="#scene"/></scene>
</COLLADA>
`

// blenderDAE is laid out as Blender's Collada exporter writes a skinned, animated model: Z up in metres, a lambert with a texture through surface and sampler2D newparams and a bump map in an FCOLLADA extra, an armature of two JOINT nodes with matrix transforms, a mesh instanced through a skin controller, and a matrix animation of the second bone.
const blenderDAE = `<?xml version="1.0" encoding="utf-8"?>
<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <asset>
    <contributor><author>Blender User</author><authoring_tool>Blender 4.1.1</authoring_tool></contributor>
    <unit name="meter" meter="1"/>
    <up_axis>Z_UP</up_axis>
  </asset>
  <library_effects>
    <effect id="Material-effect">
      <profile_COMMON>
        <newparam sid="wood_png-surface"><surface type="2D"><init_from>wood_png</init_from></surface></newparam>
        <newparam sid="wood_png-sampler"><sampler2D><source>wood_png-surface</source></sampler2D></newparam>
        <newparam sid="bump_png-surface"><surface type="2D"><init_from>bump_png</init_from></surface></newparam>
        <newparam sid="bump_png-sampler"><sampler2D><source>bump_png-surface</source></sampler2D></newparam>
        <technique sid="common">
          <lambert>
            <emission><color sid="emission">0 0 0 1</color></emission>
            <diffuse><texture texture="wood_png-sampler" texcoord="UVMap"/></diffuse>
            <index_of_refraction><float sid="ior">1.45</float></index_of_refraction>
          </lambert>
          <extra><technique profile="FCOLLADA"><bump><texture texture="bump_png-sampler" texcoord="UVMap"/></bump></technique></extra>
        </technique>
      </profile_COMMON>
    </effect>
  </library_effects>
  <library_images>
    <image id="wood_png" name="wood_png"><init_from>wood.png</init_from></image>
    <image id="bump_png" name="bump_png"><init_from>textures/bump.png</init_from></image>
  </library_images>
  <library_materials>
    <material id="Material-material" name="Material"><instance_effect url="#Material-effect"/></material>
  </library_materials>
  <library_geometries>
    <geometry id="Cube-mesh" name="Cube">
      <mesh>
        <source id="Cube-mesh-positions">
          <float_array id="Cube-mesh-positions-array" count="12">-0.5 0 0 0.5 0 0 0.5 0 2 -0.5 0 2</float_array>
          <technique_common><accessor source="#Cube-mesh-positions-array" count="4" stride="3"><param name="X" type="float"/><param name="Y" type="float"/><param name="Z" type="float"/></accessor></technique_common>
        </source>
        <source id="Cube-mesh-normals">
          <float_array id="Cube-mesh-normals-array" count="3">0 -1 0</float_array>
          <technique_common><accessor source="#Cube-mesh-normals-array" count="1" stride="3"/></technique_common>
        </source>
        <source id="Cube-mesh-map-0">
          <float_array id="Cube-mesh-map-0-array" count="8">0 0 1 0 1 1 0 1</float_array>
          <technique_common><accessor source="#Cube-mesh-map-0-array" count="4" stride="2"/></technique_common>
        </source>
        <vertices id="Cube-mesh-vertices"><input semantic="POSITION" source="#Cube-mesh-positions"/></vertices>
        <triangles material="Material-material" count="2">
          <input semantic="VERTEX" source="#Cube-mesh-vertices" offset="0"/>
          <input semantic="NORMAL" source="#Cube-mesh-normals" offset="1"/>
          <input semantic="TEXCOORD" source="#Cube-mesh-map-0" offset="2" set="0"/>
          <p>0 0 0 1 0 1 2 0 2 0 0 0 2 0 2 3 0 3</p>
        </triangles>
      </mesh>
    </geometry>
  </library_geometries>
  <library_controllers>
    <controller id="Armature_Cube-skin" name="Armature">
      <skin source="#Cube-mesh">
        <bind_shape_matrix>1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1</bind_shape_matrix>
        <source id="Armature_Cube-skin-joints">
          <Name_array id="Armature_Cube-skin-joints-array" count="2">Bone Bone_001</Name_array>
          <technique_common><accessor source="#Armature_Cube-skin-joints-array" count="2" stride="1"><param name="JOINT" type="name"/></accessor></technique_common>
        </source>
        <source id="Armature_Cube-skin-bind_poses">
          <float_array id="Armature_Cube-skin-bind_poses-array" count="32">1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1 1 0 0 0 0 1 0 0 0 0 1 -1 0 0 0 1</float_array>
          <technique_common><accessor source="#Armature_Cube-skin-bind_poses-array" count="2" stride="16"><param name="TRANSFORM" type="float4x4"/></accessor></technique_common>
        </source>
        <source id="Armature_Cube-skin-weights">
          <float_array id="Armature_Cube-skin-weights-array" count="1">1</float_array>
          <technique_common><accessor source="#Armature_Cube-skin-weights-array" count="1" stride="1"><param name="WEIGHT" type="float"/></accessor></technique_common>
        </source>
        <joints>
          <input semantic="JOINT" source="#Armature_Cube-skin-joints"/>
          <input semantic="INV_BIND_MATRIX" source="#Armature_Cube-skin-bind_poses"/>
        </joints>
        <vertex_weights count="4">
          <input semantic="JOINT" source="#Armature_Cube-skin-joints" offset="0"/>
          <input semantic="WEIGHT" source="#Armature_Cube-skin-weights" offset="1"/>
          <vcount>1 1 1 1 </vcount>
          <v>0 0 0 0 1 0 1 0</v>
        </vertex_weights>
      </skin>
    </controller>
  </library_controllers>
  <library_animations>
    <animation id="action_container-Armature" name="Armature">
      <animation id="Armature_ArmatureAction_Bone_001_pose_matrix" name="Armature">
        <source id="t-input"><float_array id="t-input-array" count="2">0 1</float_array><technique_common><accessor source="#t-input-array" count="2" stride="1"><param name="TIME" type="float"/></accessor></technique_common></source>
        <source id="t-output"><float_array id="t-output-array" count="32">1 0 0 0 0 1 0 0 0 0 1 1 0 0 0 1 1 0 0 1 0 1 0 0 0 0 1 1 0 0 0 1</float_array><technique_common><accessor source="#t-output-array" count="2" stride="16"><param name="TRANSFORM" type="float4x4"/></accessor></technique_common></source>
        <source id="t-interp"><Name_array id="t-interp-array" count="2">LINEAR LINEAR</Name_array><technique_common><accessor source="#t-interp-array" count="2" stride="1"><param name="INTERPOLATION" type="name"/></accessor></technique_common></source>
        <sampler id="t-sampler">
          <input semantic="INPUT" source="#t-input"/>
          <input semantic="OUTPUT" source="#t-output"/>
          <input semantic="INTERPOLATION" source="#t-interp"/>
        </sampler>
        <channel source="#t-sampler" target="Armature_Bone_001/transform"/>
      </animation>
    </animation>
  </library_animations>
  <library_visual_scenes>
    <visual_scene id="Scene" name="Scene">
      <node id="Armature" name="Armature" type="NODE">
        <matrix sid="transform">1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1</matrix>
        <node id="Armature_Bone" name="Bone" sid="Bone" type="JOINT">
          <matrix sid="transform">1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1</matrix>
          <node id="Armature_Bone_001" name="Bone.001" sid="Bone_001" type="JOINT">
            <matrix sid="transform">1 0 0 0 0 1 0 0 0 0 1 1 0 0 0 1</matrix>
          </node>
        </node>
      </node>
      <node id="Cube" name="Cube" type="NODE">
        <matrix sid="transform">1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1</matrix>
        <instance_controller url="#Armature_Cube-skin">
          <skeleton>#Armature_Bone</skeleton>
          <bind_material><technique_common>
            <instance_material symbol="Material-material" target="#Material-material">
              <bind_vertex_input semantic="UVMap" input_semantic="TEXCOORD" input_set="0"/>
            </instance_material>
          </technique_common></bind_material>
        </instance_controller>
      </node>
    </visual_scene>
  </library_visual_scenes>
  <scene><instance_visual_scene url="#Scene"/></scene>
</COLLADA>
`

func pngBytes(t testing.TB, c color.NRGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(c)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadColladaHandWritten(t *testing.T) {
	fsys := fstest.MapFS{"model/tex/wood grain.png": {Data: pngBytes(t, color.NRGBA{120, 80, 40, 255})}}
	b, _, rep, err := ReadCollada([]byte(handDAE), fsys, "model")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Version != "1.5.0" || rep.Creator != "hand" || rep.Up != "+z" || rep.UnitScale != 0.01 {
		t.Errorf("report %+v", rep)
	}
	if rep.Triangles != 3 || rep.Polygons != 2 || rep.Materials != 2 || rep.Textures != 1 {
		t.Errorf("%d triangles from %d polygons, %d materials, %d textures; want 3, 2, 2, 1", rep.Triangles, rep.Polygons, rep.Materials, rep.Textures)
	}
	if !slices.Contains(dropKinds(rep), "camera_light") {
		t.Errorf("dropped %v, want the camera reported", rep.Dropped)
	}
	// In the file, scale 2, turn 90° about Z and move by (100, 0, 0) cm: the quad's (10, 0, 0) lands at (100, 20, 0) cm, glTF's (1, 0, -0.2) m.
	tris := trianglesByMaterial(b)
	if !slices.ContainsFunc(tris["Red"], func(p math3d.Vec3) bool { return near(p, math3d.Vec3{X: 1, Z: -0.2}, 1e-6) }) {
		t.Errorf("Red corners %v, want one at (1, 0, -0.2)", tris["Red"])
	}
	for i := 0; i+2 < len(tris["Red"]); i += 3 {
		if n := tris["Red"][i+1].Sub(tris["Red"][i]).Cross(tris["Red"][i+2].Sub(tris["Red"][i])); n.Y <= 0 {
			t.Errorf("quad triangle faces %v, want the file's +Z, glTF's +Y", n)
		}
	}
	if n := findNode(b, "part"); n == nil || n.Parent() == nil || n.Parent().Name != "root" {
		t.Errorf("part %v, want it under root through instance_node", n)
	}
	red, wood := materialByName(b, "Red"), materialByName(b, "Wood")
	if red == nil || wood == nil {
		t.Fatalf("materials Red %v Wood %v", red, wood)
	}
	// Shininess 50 under a white specular: (2/52)^¼.
	if red.BaseColor != (math3d.Vec4{X: 1, W: 0.5}) || red.AlphaMode != render3d.AlphaBlend || math.Abs(float64(red.Roughness)-math.Pow(2.0/52, 0.25)) > 1e-6 || red.Metallic != 0 {
		t.Errorf("Red base %v alpha %v roughness %v metallic %v", red.BaseColor, red.AlphaMode, red.Roughness, red.Metallic)
	}
	if wood.BaseColorTexture == nil || wood.BaseColorTexture.Name != "model/tex/wood grain.png" || wood.Roughness != 1 || wood.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("Wood map %v roughness %v base %v", wood.BaseColorTexture, wood.Roughness, wood.BaseColor)
	}
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "Red" && (len(p.Mesh.UVs) != 4 || !slices.Contains(p.Mesh.UVs, math3d.Vec2{X: 1, Y: 0})) {
				t.Errorf("quad UVs %v, want Collada's flipped", p.Mesh.UVs)
			}
		}
	}
}

func TestReadColladaBlenderSkin(t *testing.T) {
	fsys := fstest.MapFS{"wood.png": {Data: pngBytes(t, color.NRGBA{120, 80, 40, 255})}, "textures/bump.png": {Data: pngBytes(t, color.NRGBA{128, 128, 255, 255})}}
	b, anims, rep, err := ReadCollada([]byte(blenderDAE), fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Creator != "Blender 4.1.1" || rep.Up != "+z" || rep.UnitScale != 1 || rep.Skins != 1 || rep.Joints != 2 || rep.Triangles != 2 {
		t.Errorf("report %+v", rep)
	}
	m := materialByName(b, "Material")
	if m == nil || m.BaseColorTexture == nil || m.BaseColorTexture.Name != "wood.png" || m.NormalTexture == nil || m.NormalTexture.Name != "textures/bump.png" {
		t.Fatalf("material %+v, want the wood map and the FCOLLADA bump as its normal map", m)
	}
	if len(anims) != 1 || anims[0].Name != "animation" || len(anims[0].Times) != 2 || len(anims[0].Channels) != 3 {
		t.Fatalf("clips %+v, want one of two keys moving one bone", anims)
	}
	var d *scenemodel.Drawable
	for _, x := range b.Drawables {
		if x.Skin != nil {
			d = x
		}
	}
	if d == nil || len(d.Skin.Joints) != 2 || d.Skin.Joints[1].Name != "Bone.001" {
		t.Fatalf("skinned drawable %v", d)
	}
	// Pose the clip's last key: Bone.001 moves 1 m along the file's X, which carries the top two vertices with it.
	for _, ch := range anims[0].Channels {
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			ch.Node.SetPosition(ch.Translations[1])
		case scenemodel.GLBPathRotation:
			ch.Node.SetRotation(ch.Rotations[1])
		case scenemodel.GLBPathScale:
			ch.Node.SetScale(ch.Scales[1])
		}
	}
	if p := d.Skin.Joints[1].Local.Pos; !near(p, math3d.Vec3{X: 1, Y: 1}, 1e-6) {
		t.Errorf("Bone.001 at %v at the last key, want (1, 1, 0)", p)
	}
	part := d.Parts[0]
	for v, pos := range part.Mesh.Positions {
		j := part.Skin.Joints[v][0]
		if part.Skin.Weights[v].X != 1 {
			t.Fatalf("vertex %d weights %v, want one joint", v, part.Skin.Weights[v])
		}
		posed := d.Skin.Joints[j].WorldMatrix().Mul(d.Skin.InverseBind[j]).TransformPoint(pos)
		want := pos
		if pos.Y > 1 {
			want = pos.Add(math3d.Vec3{X: 1})
		}
		if !near(posed, want, 1e-5) {
			t.Errorf("vertex %v posed at %v, want %v", pos, posed, want)
		}
	}
}

func TestReadColladaRefuses(t *testing.T) {
	for name, doc := range map[string]string{
		"not xml":     "hello",
		"not collada": "<x/>",
		"no scene":    `<COLLADA version="1.4.1"></COLLADA>`,
		"bad index":   strings.Replace(handDAE, "<p>4 0 0 5 0 1 6 0 3</p>", "<p>4 0 0 5 0 1 60 0 3</p>", 1),
		"truncated":   handDAE[:len(handDAE)/2],
	} {
		if _, _, _, err := ReadCollada([]byte(doc), nil, "."); err == nil {
			if name != "bad index" {
				t.Errorf("%s: no error", name)
			}
		}
	}
	// A corner past its source leaves the primitive out with a warning, and the rest of the geometry is drawn.
	_, _, rep, err := ReadCollada([]byte(strings.Replace(handDAE, "<p>4 0 0 5 0 1 6 0 3</p>", "<p>4 0 0 5 0 1 60 0 3</p>", 1)), nil, ".")
	if err != nil || rep.Triangles != 2 || !slices.Contains(dropKinds(rep), "geometry") {
		t.Errorf("bad index: %v, %d triangles, dropped %v", err, rep.Triangles, rep.Dropped)
	}
	data := []byte(blenderDAE)
	for n := 0; n < len(data); n += 53 {
		_, _, _, _ = ReadCollada(data[:n], nil, ".")
	}
	rng := rand.New(rand.NewPCG(7, 8))
	for range 300 {
		bad := bytes.Clone(data)
		for range 1 + rng.IntN(4) {
			const junk = "0123456789 -.<>/\"#e"
			bad[rng.IntN(len(bad))] = junk[rng.IntN(len(junk))]
		}
		_, _, _, _ = ReadCollada(bad, nil, ".")
	}
}

func TestConvertColladaDeterministic(t *testing.T) {
	fsys := fstest.MapFS{"wood.png": {Data: pngBytes(t, color.NRGBA{120, 80, 40, 255})}}
	a, _, err := ConvertCollada([]byte(blenderDAE), fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := ConvertCollada([]byte(blenderDAE), fsys, ".")
	if err != nil || !bytes.Equal(a, b) {
		t.Errorf("two conversions differ (%v)", err)
	}
}

func FuzzReadCollada(f *testing.F) {
	f.Add([]byte(handDAE))
	f.Add([]byte(blenderDAE))
	f.Add([]byte(morphDAE))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _, _ = ReadCollada(data, nil, ".")
	})
}

// TestTransformReportsWhyNotTRS holds the report of a transform that no translation, rotation and scale stand for to its cause, a collapsed axis or projective terms, each read as its translation; a transform that flattens one of its perpendicular axes keeps a scale of 0 on it, unreported, and a projective transform is not mistaken for a node scaled to nothing, which keeps its zero scale unreported.
func TestTransformReportsWhyNotTRS(t *testing.T) {
	for _, tc := range []struct {
		name string
		m    polymesh.Mat4
		want string
	}{
		{"coplanar", polymesh.Mat4{0: 1, 5: 1, 8: 1, 9: 1, 12: 2, 15: 1}, "the transform collapses an axis to nothing; read as its translation"},
		{"flat", polymesh.Mat4{0: 1, 5: 1, 12: 2, 15: 1}, ""},
		{"projective", polymesh.Mat4{0: 1, 3: 0.25, 5: 1, 10: 1, 12: 2, 15: 1}, "the transform is projective; read as its translation"},
		{"hidden", polymesh.Mat4{12: 2, 15: 1}, ""},
	} {
		rep := &Report{}
		bd := newBuilder(rep)
		bd.k, bd.kInv = polymesh.Identity(), polymesh.Identity()
		got := bd.transform(tc.m, tc.name)
		if got.Pos != (math3d.Vec3{X: 2}) {
			t.Errorf("%s: position %v, want (2, 0, 0)", tc.name, got.Pos)
		}
		// A transform that flattens one axis of perpendicular others keeps it, with a scale of 0 on that axis.
		if tc.name == "flat" && (got.Scale != math3d.Vec3{X: 1, Y: 1} || !got.ToMat4().ApproxEqual(math3d.Mat4{0: 1, 5: 1, 12: 2, 15: 1}, 1e-6)) {
			t.Errorf("flat: %+v, want a scale of (1, 1, 0)", got)
		}
		if tc.want == "" {
			if len(rep.Dropped) != 0 {
				t.Errorf("%s: dropped %+v, want nothing", tc.name, rep.Dropped)
			}
			continue
		}
		if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "transform" || rep.Dropped[0].Detail != tc.want {
			t.Errorf("%s: dropped %+v, want %q", tc.name, rep.Dropped, tc.want)
		}
	}
}

// TestTransformKeepsNearestTRSOfShear reads a sheared transform A = R·S, S symmetric and positive definite but not diagonal, as its polar decomposition's rotation R and the diagonal of S, within 1e-6, and reports the shear; a reflected one flips its X scale.
func TestTransformKeepsNearestTRSOfShear(t *testing.T) {
	const ang = math.Pi / 6
	r := [3][3]float64{{math.Cos(ang), -math.Sin(ang), 0}, {math.Sin(ang), math.Cos(ang), 0}, {0, 0, 1}}
	sym := [3][3]float64{{1.5, 0.2, 0}, {0.2, 0.8, 0.1}, {0, 0.1, 1.2}}
	wantRot := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, ang)
	for _, tc := range []struct {
		name string
		flip float64
		want math3d.Vec3
	}{
		{"sheared", 1, math3d.Vec3{X: 1.5, Y: 0.8, Z: 1.2}},
		{"reflected", -1, math3d.Vec3{X: -1.5, Y: 0.8, Z: 1.2}},
	} {
		m := polymesh.Mat4{12: 2, 13: -1, 14: 3, 15: 1}
		for row := range 3 {
			for col := range 3 {
				var v float64
				for k := range 3 {
					v += r[row][k] * sym[k][col]
				}
				if col == 0 {
					v *= tc.flip
				}
				m[4*col+row] = v
			}
		}
		rep := &Report{}
		bd := newBuilder(rep)
		bd.k, bd.kInv = polymesh.Identity(), polymesh.Identity()
		got := bd.transform(m, tc.name)
		if got.Pos != (math3d.Vec3{X: 2, Y: -1, Z: 3}) {
			t.Errorf("%s: position %v", tc.name, got.Pos)
		}
		sign := float32(1)
		if got.Rot.W*wantRot.W+got.Rot.X*wantRot.X+got.Rot.Y*wantRot.Y+got.Rot.Z*wantRot.Z < 0 {
			sign = -1
		}
		for _, d := range []float32{got.Rot.W - sign*wantRot.W, got.Rot.X - sign*wantRot.X, got.Rot.Y - sign*wantRot.Y, got.Rot.Z - sign*wantRot.Z, got.Scale.X - tc.want.X, got.Scale.Y - tc.want.Y, got.Scale.Z - tc.want.Z} {
			if math.Abs(float64(d)) > 1e-6 {
				t.Errorf("%s: rotation %v, scale %v, want %v and %v", tc.name, got.Rot, got.Scale, wantRot, tc.want)
				break
			}
		}
		if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "shear" || rep.Dropped[0].Detail != "the transform shears; the nearest translation, rotation and scale are kept" {
			t.Errorf("%s: dropped %+v", tc.name, rep.Dropped)
		}
	}
}
