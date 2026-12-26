package collada

import (
	"bytes"
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// writeScene is a scene of everything Write writes: centimetres with Z up, a root node turned and moved holding a two-group mesh with normals, texture coordinates and colours bound to a textured lambert and a translucent blinn, an armature of two joints skinning a morphed quad drawn with an unlit, double-sided material, and a clip keying the second joint and the morph's weight.
func writeScene() *Scene {
	sc := &Scene{Tool: "kiln test", Meter: 0.01, UpAxis: "Z"}
	wood := &Material{Name: "Wood grain", Shading: "lambert", BaseColor: [4]float64{1, 1, 1, 1}, BaseColorMap: &Texture{File: "tex/wood grain.png", UVSet: "UVMap"}, NormalMap: &Texture{File: "tex/bump.png", UVSet: "UVMap"}, Roughness: 1}
	glass := &Material{Name: "Glass", Shading: "blinn", BaseColor: [4]float64{0.2, 0.4, 0.8, 0.25}, Emissive: [3]float64{0.1, 0, 0}, Roughness: 0.35}
	skin := &Material{Name: "Skin", Shading: "constant", BaseColor: [4]float64{0.9, 0.6, 0.5, 1}, Unlit: true, DoubleSided: true, Roughness: 1}
	sc.Materials = []*Material{wood, glass, skin}
	box := &Mesh{
		Name:      "box",
		Positions: [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}},
		Normals:   [][3]float64{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, -1, 0}, {0, -1, 0}},
		UVs:       [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}, {0, 0}, {1, 0}},
		Colors:    [][4]float64{{1, 0, 0, 1}, {0, 1, 0, 1}, {0, 0, 1, 1}, {1, 1, 1, 0.5}, {1, 1, 0, 1}, {0, 1, 1, 1}},
		Points:    []int{0, 1, 2, 3, 4, 5},
		Groups:    []Group{{Symbol: "material-0", Indices: []uint32{0, 1, 2, 0, 2, 3}}, {Symbol: "material-1", Indices: []uint32{0, 4, 5, 0, 5, 1}}},
	}
	root := &Node{Name: "Root", Matrix: polymesh.Translate([3]float64{100, 0, 0}).Mul(polymesh.Rotate([3]float64{0, 0, 1}, 90)), Instances: []*Instance{{Mesh: box, Materials: []int{0, 1}}}}
	tip := &Node{Name: "Bone.001", Joint: true, Matrix: polymesh.Translate([3]float64{0, 0, 1})}
	bone := &Node{Name: "Bone", Joint: true, Matrix: polymesh.Identity(), Children: []*Node{tip}}
	armature := &Node{Name: "Armature", Matrix: polymesh.Identity(), Children: []*Node{bone}}
	morph := &Morph{Name: "Face", Method: "NORMALIZED", Targets: []string{"smile"}, Weights: []float64{0.25}}
	quad := &Mesh{
		Name:      "face",
		Positions: [][3]float64{{-0.5, 0, 0}, {0.5, 0, 0}, {0.5, 0, 2}, {-0.5, 0, 2}},
		Normals:   [][3]float64{{0, -1, 0}, {0, -1, 0}, {0, -1, 0}, {0, -1, 0}},
		Points:    []int{0, 1, 2, 3},
		Groups:    []Group{{Symbol: "material-0", Indices: []uint32{0, 1, 2, 0, 2, 3}}},
		Targets:   []Target{{Positions: [][3]float64{{0, 0, 0}, {0, 0, 0}, {0, 0, 0.5}, {0, 0, 0.5}}, Normals: [][3]float64{{0, 0, 0}, {0, 0, 0}, {0, 1, -1}, {0, 1, -1}}}},
	}
	sk := &Skin{
		Name:        "Armature",
		Joints:      []*Node{bone, tip},
		InverseBind: []polymesh.Mat4{polymesh.Identity(), polymesh.Translate([3]float64{0, 0, -1})},
		Weights:     [][]Influence{{{Joint: 0, Weight: 1}}, {{Joint: 0, Weight: 1}}, {{Joint: 1, Weight: 0.75}, {Joint: 0, Weight: 0.25}}, {{Joint: 1, Weight: 1}}},
	}
	body := &Node{Name: "Body", Matrix: polymesh.Identity(), Instances: []*Instance{{Mesh: quad, Materials: []int{2}, Skin: sk, Morph: morph}}}
	sc.Roots = []*Node{root, armature, body}
	sc.Clips = []*Clip{{
		Name:     "Wave",
		Times:    []float64{0, 0.5, 1},
		Channels: []Channel{{Node: tip, Matrices: []polymesh.Mat4{polymesh.Translate([3]float64{0, 0, 1}), polymesh.Translate([3]float64{0.5, 0, 1}), polymesh.Translate([3]float64{1, 0, 1})}}},
		Weights:  []WeightChannel{{Morph: morph, Values: [][]float64{{0}, {0.5}, {1}}}},
	}}
	return sc
}

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func approxRows[T ~[2]float64 | ~[3]float64 | ~[4]float64](t *testing.T, what string, got, want []T) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d values, want %d", what, len(got), len(want))
		return
	}
	for i := range want {
		for k := range len(want[i]) {
			if !approx(got[i][k], want[i][k], 1e-6) {
				t.Errorf("%s[%d] = %v, want %v", what, i, got[i], want[i])
				break
			}
		}
	}
}

func approxMat(a, b polymesh.Mat4) bool {
	for i := range a {
		if !approx(a[i], b[i], 1e-9) {
			return false
		}
	}
	return true
}

// TestWriteRoundTrip writes a scene of every feature Write writes, reads it back with Read and finds the same scene, and writes the read scene to the same bytes.
func TestWriteRoundTrip(t *testing.T) {
	src := writeScene()
	data, err := Write(src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Read(data, ".")
	if err != nil {
		t.Fatalf("Read: %v\n%s", err, data)
	}
	if len(got.Warnings) > 0 {
		t.Errorf("warnings %+v", got.Warnings)
	}
	if got.Version != "1.4.1" || got.Tool != "kiln test" || got.Meter != 0.01 || got.UpAxis != "Z" {
		t.Errorf("asset %q %q %v %q", got.Version, got.Tool, got.Meter, got.UpAxis)
	}
	if len(got.Materials) != 3 {
		t.Fatalf("%d materials, want 3", len(got.Materials))
	}
	for i, want := range src.Materials {
		m := got.Materials[i]
		if m.Name != want.Name || m.Shading != want.Shading || m.Unlit != want.Unlit || m.DoubleSided != want.DoubleSided || m.Metallic != 0 || !approx(m.Roughness, want.Roughness, 1e-9) {
			t.Errorf("material %d = %+v, want %+v", i, m, want)
		}
		for k := range 4 {
			if !approx(m.BaseColor[k], want.BaseColor[k], 1e-9) {
				t.Errorf("material %s base colour %v, want %v", m.Name, m.BaseColor, want.BaseColor)
				break
			}
		}
		if m.Emissive != want.Emissive {
			t.Errorf("material %s emissive %v, want %v", m.Name, m.Emissive, want.Emissive)
		}
		for _, p := range [][2]*Texture{{m.BaseColorMap, want.BaseColorMap}, {m.NormalMap, want.NormalMap}, {m.EmissiveMap, want.EmissiveMap}} {
			if (p[0] == nil) != (p[1] == nil) || p[0] != nil && *p[0] != *p[1] {
				t.Errorf("material %s map %+v, want %+v", m.Name, p[0], p[1])
			}
		}
	}
	if len(got.Roots) != 3 {
		t.Fatalf("%d roots, want 3", len(got.Roots))
	}
	root, armature, body := got.Roots[0], got.Roots[1], got.Roots[2]
	if root.Name != "Root" || !approxMat(root.Matrix, src.Roots[0].Matrix) || len(root.Instances) != 1 {
		t.Fatalf("root %+v", root)
	}
	box, want := root.Instances[0].Mesh, src.Roots[0].Instances[0].Mesh
	approxRows(t, "box positions", box.Positions, want.Positions)
	approxRows(t, "box normals", box.Normals, want.Normals)
	approxRows(t, "box uvs", box.UVs, want.UVs)
	approxRows(t, "box colours", box.Colors, want.Colors)
	if len(box.Groups) != 2 || !equalU32(box.Groups[0].Indices, want.Groups[0].Indices) || !equalU32(box.Groups[1].Indices, want.Groups[1].Indices) {
		t.Errorf("box groups %+v", box.Groups)
	}
	if m := root.Instances[0].Materials; len(m) != 2 || m[0] != 0 || m[1] != 1 {
		t.Errorf("box materials %v", m)
	}
	if len(armature.Children) != 1 || armature.Children[0].Name != "Bone" || len(armature.Children[0].Children) != 1 {
		t.Fatalf("armature %+v", armature)
	}
	bone, tip := armature.Children[0], armature.Children[0].Children[0]
	if !bone.Joint || !tip.Joint || tip.Name != "Bone.001" || !approxMat(tip.Matrix, polymesh.Translate([3]float64{0, 0, 1})) {
		t.Errorf("joints %+v %+v", bone, tip)
	}
	if len(body.Instances) != 1 {
		t.Fatalf("body %+v", body)
	}
	in := body.Instances[0]
	if in.Skin == nil || in.Morph == nil {
		t.Fatalf("body instance skin %v morph %v", in.Skin, in.Morph)
	}
	if in.Skin.Name != "Armature" || len(in.Skin.Joints) != 2 || in.Skin.Joints[0] != bone || in.Skin.Joints[1] != tip {
		t.Errorf("skin %+v", in.Skin)
	}
	for i, ibm := range in.Skin.InverseBind {
		if !approxMat(ibm, src.Roots[2].Instances[0].Skin.InverseBind[i]) {
			t.Errorf("inverse bind %d %v", i, ibm)
		}
	}
	for p, ws := range src.Roots[2].Instances[0].Skin.Weights {
		if len(in.Skin.Weights[p]) != len(ws) {
			t.Errorf("weights of point %d %v, want %v", p, in.Skin.Weights[p], ws)
			continue
		}
		for k := range ws {
			if in.Skin.Weights[p][k] != ws[k] {
				t.Errorf("weights of point %d %v, want %v", p, in.Skin.Weights[p], ws)
			}
		}
	}
	if in.Morph.Name != "Face" || len(in.Morph.Targets) != 1 || in.Morph.Targets[0] != "smile" || in.Morph.Weights[0] != 0.25 {
		t.Errorf("morph %+v", in.Morph)
	}
	quad, wq := in.Mesh, src.Roots[2].Instances[0].Mesh
	approxRows(t, "quad positions", quad.Positions, wq.Positions)
	if len(quad.Targets) != 1 {
		t.Fatalf("quad targets %+v", quad.Targets)
	}
	approxRows(t, "smile positions", quad.Targets[0].Positions, wq.Targets[0].Positions)
	// The raised edge's normals turn from (0, -1, 0) to the unit (0, 0, -1), so its offsets survive the reader normalising them.
	approxRows(t, "smile normals", quad.Targets[0].Normals, wq.Targets[0].Normals)
	if len(got.Clips) != 1 {
		t.Fatalf("%d clips, want 1", len(got.Clips))
	}
	c := got.Clips[0]
	if c.Name != "Wave" || len(c.Times) != 3 || len(c.Channels) != 1 || c.Channels[0].Node != tip || len(c.Weights) != 1 || c.Weights[0].Morph != in.Morph {
		t.Fatalf("clip %+v", c)
	}
	for i, m := range c.Channels[0].Matrices {
		if !approxMat(m, src.Clips[0].Channels[0].Matrices[i]) {
			t.Errorf("key %d matrix %v", i, m)
		}
	}
	for i, v := range c.Weights[0].Values {
		if len(v) != 1 || v[0] != src.Clips[0].Weights[0].Values[i][0] {
			t.Errorf("key %d weights %v", i, v)
		}
	}
	again, err := Write(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, data) {
		t.Errorf("writing the read scene gives other bytes:\n%s\nfirst:\n%s", again, data)
	}
	if !strings.Contains(string(data), `<init_from>tex/wood%20grain.png</init_from>`) {
		t.Errorf("the image path is not escaped as a URI")
	}
}

func equalU32(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestWriteDeterministic writes one scene twice to the same bytes.
func TestWriteDeterministic(t *testing.T) {
	a, err := Write(writeScene())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Write(writeScene())
	if err != nil || !bytes.Equal(a, b) {
		t.Errorf("two writes differ (%v)", err)
	}
}

// TestWriteRefuses refuses scenes Write cannot name: a skin joint outside the scene and a binding past the materials.
func TestWriteRefuses(t *testing.T) {
	sc := writeScene()
	sc.Roots[2].Instances[0].Skin.Joints[1] = &Node{Name: "stray"}
	if _, err := Write(sc); err == nil || !strings.Contains(err.Error(), "not a node of the scene") {
		t.Errorf("stray joint: %v", err)
	}
	sc = writeScene()
	sc.Roots[0].Instances[0].Materials = []int{0, 7}
	if _, err := Write(sc); err == nil || !strings.Contains(err.Error(), "binds material 7") {
		t.Errorf("unbound material: %v", err)
	}
}

// TestWriteUVSets writes a mesh of two UV sets whose maps read one each, the second repeated, turned and moved, and reads the sets, their numbers and the placement back.
func TestWriteUVSets(t *testing.T) {
	src := writeScene()
	want := src.Roots[0].Instances[0]
	want.Mesh.MoreUVs = []UVSet{{Set: 1, UVs: [][2]float64{{0.5, 0.5}, {0.75, 0.5}, {0.75, 0.75}, {0.5, 0.75}, {0.1, 0.2}, {0.3, 0.4}}}}
	want.UVSets = []map[string]int{{"UVMap": 0, "Lightmap": 1}, {"UVMap": 0}}
	place := &Placement{Scale: [2]float64{2, 3}, Rotation: 30, Offset: [2]float64{0.25, -0.5}}
	src.Materials[0].NormalMap = &Texture{File: "tex/bump.png", UVSet: "Lightmap", Placement: place}
	data, err := Write(src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Read(data, ".")
	if err != nil {
		t.Fatalf("Read: %v\n%s", err, data)
	}
	if len(got.Warnings) > 0 {
		t.Errorf("warnings %+v", got.Warnings)
	}
	in := got.Roots[0].Instances[0]
	approxRows(t, "first set", in.Mesh.UVs, want.Mesh.UVs)
	if in.Mesh.UVSet != 0 || len(in.Mesh.MoreUVs) != 1 || in.Mesh.MoreUVs[0].Set != 1 {
		t.Fatalf("sets %d and %+v, want 0 and 1", in.Mesh.UVSet, in.Mesh.MoreUVs)
	}
	approxRows(t, "second set", in.Mesh.MoreUVs[0].UVs, want.Mesh.MoreUVs[0].UVs)
	if len(in.UVSets) != 2 || !maps.Equal(in.UVSets[0], want.UVSets[0]) || !maps.Equal(in.UVSets[1], want.UVSets[1]) {
		t.Errorf("bound sets %v, want %v", in.UVSets, want.UVSets)
	}
	base, normal := got.Materials[0].BaseColorMap, got.Materials[0].NormalMap
	if base == nil || base.UVSet != "UVMap" || base.Placement != nil {
		t.Errorf("base colour map %+v", base)
	}
	if normal == nil || normal.UVSet != "Lightmap" || normal.Placement == nil {
		t.Fatalf("normal map %+v", normal)
	}
	p := normal.Placement
	if p.Scale != place.Scale || p.Rotation != place.Rotation || !approx(p.Offset[0], place.Offset[0], 1e-5) || !approx(p.Offset[1], place.Offset[1], 1e-5) {
		t.Errorf("placement %+v, want %+v", *p, *place)
	}
}
