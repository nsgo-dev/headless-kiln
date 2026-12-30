package sceneexportcamera

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// readFBX parses a binary FBX 7.4 file back into its top-level records with decodeFBXRecords, checking the version, the footer after the top-level null record and its alignment.
func readFBX(t *testing.T, data []byte) []*scenefbx.FbxNode {
	t.Helper()
	roots, version, end, err := scenefbx.DecodeFBXRecords(data)
	if err != nil {
		t.Fatal(err)
	}
	if version != scenefbx.FbxVersion {
		t.Fatalf("version %d, want %d", version, scenefbx.FbxVersion)
	}
	rest := data[end:]
	if !bytes.HasPrefix(rest, scenefbx.FbxFootID) || !bytes.HasSuffix(rest, scenefbx.FbxFootMagic) {
		t.Fatalf("footer missing after the top-level null record")
	}
	// The footer pads to 16 bytes before its version word, 120 zero bytes and magic.
	if (len(data)-140)%16 != 0 {
		t.Errorf("footer version word at %d is not 16-byte aligned", len(data)-140)
	}
	return roots
}

func fbxChild(n *scenefbx.FbxNode, name string) *scenefbx.FbxNode {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func fbxAll(n *scenefbx.FbxNode, name string) []*scenefbx.FbxNode {
	var out []*scenefbx.FbxNode
	for _, c := range n.Children {
		if c.Name == name {
			out = append(out, c)
		}
	}
	return out
}

// fbxDoc is a parsed FBX file with its objects by id and connections.
type fbxDoc struct {
	roots   []*scenefbx.FbxNode
	objects map[int64]*scenefbx.FbxNode
	// parents maps a child id to its connections: parent id and, for OP links, the property.
	parents map[int64][]fbxLink
}

type fbxLink struct {
	parent int64
	prop   string
}

func parseFBXDoc(t *testing.T, data []byte) *fbxDoc {
	t.Helper()
	d := &fbxDoc{roots: readFBX(t, data), objects: map[int64]*scenefbx.FbxNode{}, parents: map[int64][]fbxLink{}}
	for _, o := range d.root(t, "Objects").Children {
		id := o.Props[0].(int64)
		if _, dup := d.objects[id]; dup {
			t.Fatalf("object id %d is used twice", id)
		}
		d.objects[id] = o
	}
	for _, c := range d.root(t, "Connections").Children {
		l := fbxLink{parent: c.Props[2].(int64)}
		if c.Props[0] == "OP" {
			l.prop = c.Props[3].(string)
		}
		child := c.Props[1].(int64)
		if _, ok := d.objects[child]; !ok {
			t.Errorf("connection from unknown object %d", child)
		}
		if _, ok := d.objects[l.parent]; !ok && l.parent != 0 {
			t.Errorf("connection to unknown object %d", l.parent)
		}
		d.parents[child] = append(d.parents[child], l)
	}
	return d
}

func (d *fbxDoc) root(t *testing.T, name string) *scenefbx.FbxNode {
	for _, r := range d.roots {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no top-level %s record", name)
	return nil
}

// of returns the objects of record kind and class (the third property), in file order.
func (d *fbxDoc) Of(kind, class string) []*scenefbx.FbxNode {
	var out []*scenefbx.FbxNode
	for _, r := range d.roots {
		if r.Name != "Objects" {
			continue
		}
		for _, o := range r.Children {
			if o.Name == kind && (class == "" || o.Props[2] == class) {
				out = append(out, o)
			}
		}
	}
	return out
}

// children returns the objects connected to id.
func (d *fbxDoc) children(id int64) []*scenefbx.FbxNode {
	var out []*scenefbx.FbxNode
	for _, r := range d.roots {
		if r.Name != "Objects" {
			continue
		}
		for _, o := range r.Children {
			for _, l := range d.parents[o.Props[0].(int64)] {
				if l.parent == id {
					out = append(out, o)
				}
			}
		}
	}
	return out
}

func fbxProp70(n *scenefbx.FbxNode, name string) []any {
	p := fbxChild(n, "Properties70")
	if p == nil {
		return nil
	}
	for _, c := range p.Children {
		if c.Props[0] == name {
			return c.Props[4:]
		}
	}
	return nil
}

func objName0(n *scenefbx.FbxNode) string {
	s := n.Props[1].(string)
	if i := bytes.IndexByte([]byte(s), 0); i >= 0 {
		return s[:i]
	}
	return s
}

// fbxCubeScene is a unit cube centred on the origin of node "cube" under layer "main", four vertices per face with outward normals and UVs, its triangles in quad pairs as author.QuadLayout writes them, with a base colour map.
func fbxCubeScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	n := scene3d.NewNode("cube")
	n.SetPosition(math3d.Vec3{X: 1, Y: 2, Z: 3})
	if err := root.AddChild(layer); err != nil {
		t.Fatal(err)
	}
	if err := layer.AddChild(n); err != nil {
		t.Fatal(err)
	}
	var m render3d.Mesh
	faces := []struct{ n, u, v math3d.Vec3 }{
		{math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{X: -1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}},
		{math3d.Vec3{Y: -1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Z: -1}, math3d.Vec3{X: -1}, math3d.Vec3{Y: 1}},
	}
	for _, f := range faces {
		b := uint32(len(m.Positions))
		for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := f.n.Scale(0.5).Add(f.u.Scale(c[0] / 2)).Add(f.v.Scale(c[1] / 2))
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: (c[0] + 1) / 2, Y: (1 - c[1]) / 2})
		}
		// The pair's shared diagonal 0-2 starts triangle 2k and runs backwards in 2k+1.
		m.Indices = append(m.Indices, b, b+2, b+3, b+2, b, b+1)
	}
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.5, Z: 0.2, W: 1}, Roughness: 0.5, BaseColorTexture: solidTexture("albedo")}
	d := &scenemodel.Drawable{Node: n, Object: "cube", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, Material: mat, MaterialID: 7}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Nodes3D:   nodes3D(layer, n),
	}
}

func TestEncodeFBXCubeRoundTrip(t *testing.T) {
	b := fbxCubeScene(t)
	part := &b.Drawables[0].Parts[0]
	for _, tc := range []struct {
		name  string
		quads int
		sides int
	}{{"triangles", 0, 3}, {"quads", 6, 4}} {
		t.Run(tc.name, func(t *testing.T) {
			opts := sceneexportsolid.SolidOptions{MaterialNames: map[uint32]string{7: "clay"}, MapPrefix: "cube", Quads: map[*scenemodel.Part]int{part: tc.quads}}
			data, files, tris, err := EncodeFBX(b, nil, opts)
			if err != nil {
				t.Fatal(err)
			}
			if tris != 12 {
				t.Errorf("triangles = %d, want 12", tris)
			}
			d := parseFBXDoc(t, data)
			gs := d.root(t, "GlobalSettings")
			if up := fbxProp70(gs, "UpAxis"); len(up) != 1 || up[0] != int32(1) {
				t.Errorf("UpAxis = %v, want 1 (Y)", up)
			}
			if us := fbxProp70(gs, "UnitScaleFactor"); len(us) != 1 || us[0] != 100.0 {
				t.Errorf("UnitScaleFactor = %v, want 100 (metres)", us)
			}
			models := d.Of("Model", "Mesh")
			if len(models) != 1 || objName0(models[0]) != "cube" {
				t.Fatalf("mesh models %v, want cube", models)
			}
			if tr := fbxProp70(models[0], "Lcl Translation"); fmt.Sprint(tr) != "[1 2 3]" {
				t.Errorf("Lcl Translation = %v, want [1 2 3]", tr)
			}
			geos := d.Of("Geometry", "Mesh")
			if len(geos) != 1 {
				t.Fatalf("%d mesh geometries, want 1", len(geos))
			}
			g := geos[0]
			verts := fbxChild(g, "Vertices").Props[0].([]float64)
			if len(verts) != 3*len(part.Mesh.Positions) {
				t.Fatalf("%d vertex coordinates, want %d", len(verts), 3*len(part.Mesh.Positions))
			}
			for i, p := range part.Mesh.Positions {
				if got := [3]float64{verts[3*i], verts[3*i+1], verts[3*i+2]}; got != [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} {
					t.Fatalf("vertex %d = %v, want %v", i, got, p)
				}
			}
			pvi := fbxChild(g, "PolygonVertexIndex").Props[0].([]int32)
			var polys [][]int
			var cur []int
			for _, v := range pvi {
				if v < 0 {
					polys = append(polys, append(cur, int(-v-1)))
					cur = nil
					continue
				}
				cur = append(cur, int(v))
			}
			if len(cur) != 0 || len(polys) != 12/(tc.sides-2) {
				t.Fatalf("%d polygons with %v left open, want %d", len(polys), cur, 12/(tc.sides-2))
			}
			for _, p := range polys {
				if len(p) != tc.sides {
					t.Fatalf("polygon %v has %d sides, want %d", p, len(p), tc.sides)
				}
				// Every polygon lies on one face: its corners share the face normal, and the winding agrees with it.
				nrm := part.Mesh.Normals[p[0]]
				a, b2, c := part.Mesh.Positions[p[0]], part.Mesh.Positions[p[1]], part.Mesh.Positions[p[2]]
				if b2.Sub(a).Cross(c.Sub(a)).Dot(nrm) <= 0 {
					t.Errorf("polygon %v winds against its normal %v", p, nrm)
				}
			}
			if tc.sides == 4 && fmt.Sprint(polys[0]) != "[0 1 2 3]" {
				t.Errorf("first quad %v, want [0 1 2 3]", polys[0])
			}
			normals := fbxChild(fbxChild(g, "LayerElementNormal"), "Normals").Props[0].([]float64)
			if len(normals) != 3*len(pvi) {
				t.Fatalf("%d normal components for %d polygon vertices", len(normals), len(pvi))
			}
			k := 0
			for _, p := range polys {
				for _, v := range p {
					n := part.Mesh.Normals[v]
					if got := [3]float64{normals[3*k], normals[3*k+1], normals[3*k+2]}; got != [3]float64{float64(n.X), float64(n.Y), float64(n.Z)} {
						t.Fatalf("normal of polygon vertex %d = %v, want %v", k, got, n)
					}
					k++
				}
			}
			uvl := fbxChild(g, "LayerElementUV")
			uv := fbxChild(uvl, "UV").Props[0].([]float64)
			uvIdx := fbxChild(uvl, "UVIndex").Props[0].([]int32)
			if len(uvIdx) != len(pvi) {
				t.Fatalf("%d UV indices for %d polygon vertices", len(uvIdx), len(pvi))
			}
			k = 0
			for _, p := range polys {
				for _, v := range p {
					want := part.Mesh.UVs[v]
					i := uvIdx[k]
					if uv[2*i] != float64(want.X) || uv[2*i+1] != 1-float64(want.Y) {
						t.Fatalf("UV of polygon vertex %d = (%v, %v), want (%v, 1-%v)", k, uv[2*i], uv[2*i+1], want.X, want.Y)
					}
					k++
				}
			}
			mats := fbxChild(fbxChild(g, "LayerElementMaterial"), "Materials").Props[0].([]int32)
			if len(mats) != len(polys) {
				t.Errorf("%d material indices for %d polygons", len(mats), len(polys))
			}
			ms := d.Of("Material", "")
			if len(ms) != 1 || objName0(ms[0]) != "clay" {
				t.Fatalf("materials %v, want clay", ms)
			}
			if dc := fbxProp70(ms[0], "DiffuseColor"); fmt.Sprintf("%.3f", dc) != "[0.800 0.500 0.200]" {
				t.Errorf("DiffuseColor = %v", dc)
			}
			texs := d.Of("Texture", "")
			if len(texs) != 1 || d.parents[texs[0].Props[0].(int64)][0].prop != "DiffuseColor" {
				t.Fatalf("textures %v, want one on DiffuseColor", texs)
			}
			if rel := fbxChild(texs[0], "RelativeFilename").Props[0]; rel != "cube_clay_basecolor.png" {
				t.Errorf("RelativeFilename = %v", rel)
			}
			if len(files) != 1 || files[0].Name != "cube_clay_basecolor.png" || !bytes.HasPrefix(files[0].Data, []byte("\x89PNG")) {
				t.Errorf("files %v, want the PNG cube_clay_basecolor.png", files)
			}
			vids := d.Of("Video", "Clip")
			if len(vids) != 1 || fbxChild(vids[0], "Content") != nil {
				t.Errorf("videos %v, want one referring to the file without embedding it", vids)
			}
		})
	}
}

func TestEncodeFBXEmbedsMapsAndScalesUnits(t *testing.T) {
	b := fbxCubeScene(t)
	data, files, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{Unit: "cm"})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("files %v, want the maps embedded", files)
	}
	d := parseFBXDoc(t, data)
	vids := d.Of("Video", "Clip")
	if len(vids) != 1 || fbxChild(vids[0], "Content") == nil || !bytes.HasPrefix(fbxChild(vids[0], "Content").Props[0].([]byte), []byte("\x89PNG")) {
		t.Fatalf("videos %v, want one embedding the PNG", vids)
	}
	if us := fbxProp70(d.root(t, "GlobalSettings"), "UnitScaleFactor"); us[0] != 1.0 {
		t.Errorf("UnitScaleFactor = %v, want 1 (centimetres)", us)
	}
	if tr := fbxProp70(d.Of("Model", "Mesh")[0], "Lcl Translation"); fmt.Sprint(tr) != "[100 200 300]" {
		t.Errorf("Lcl Translation = %v, want [100 200 300]", tr)
	}
	if v := fbxChild(d.Of("Geometry", "Mesh")[0], "Vertices").Props[0].([]float64); v[0] != 50 {
		t.Errorf("first vertex x = %v, want 50 cm", v[0])
	}
	if _, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{Up: "z"}); err == nil {
		t.Error("Up z: no error, want FBX to refuse anything but Y up")
	}
}

// A reader that takes metallic and opacity from the shader alone, as Blender 5's does, finds them through the material's Implementation and its BindingTable.
func TestEncodeFBXStandardSurface(t *testing.T) {
	b := fbxCubeScene(t)
	mat := &b.Drawables[0].Parts[0].Material
	mat.Metallic, mat.Roughness, mat.BaseColor.W, mat.RoughnessTexture = 0.4, 0.35, 0.6, solidTexture("rough")
	data, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	m, impl, table := d.Of("Material", "")[0], d.Of("Implementation", "")[0], d.Of("BindingTable", "")[0]
	id := impl.Props[0].(int64)
	for _, child := range []*scenefbx.FbxNode{m, table} {
		if !slices.Contains(d.parents[child.Props[0].(int64)], fbxLink{parent: id}) {
			t.Errorf("%s is not connected to the Implementation", child.Name)
		}
	}
	bound := map[string]string{}
	for _, e := range table.Children {
		if e.Name == "Entry" {
			bound[e.Props[2].(string)] = e.Props[0].(string)
		}
	}
	for param, want := range map[string]float64{"metalness": 0.4, "specular_roughness": 0.35, "opacity": 0.6} {
		if got := fbxProp70(m, bound[param]); len(got) != 1 || math.Abs(got[0].(float64)-want) > 1e-6 {
			t.Errorf("%s is bound to %q, which holds %v, want %v", param, bound[param], got, want)
		}
	}
	slots := map[string]bool{}
	for _, x := range d.Of("Texture", "") {
		for _, l := range d.parents[x.Props[0].(int64)] {
			slots[l.prop] = true
		}
	}
	if !slots["ShininessExponent"] || !slots["Roughness"] {
		t.Errorf("the roughness map is on %v, want ShininessExponent and Roughness", slots)
	}
	_, _, rep, err := scenefbx.ReadFBX(data, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range rep.Dropped {
		t.Errorf("reading it back leaves out %+v", x)
	}
}

// FBX has no slot for a metallic-roughness map, so it goes in as a grey map per channel, multiplied by the factors, and reads back as one; a channel of one value is written as that value.
func TestEncodeFBXSplitsMetallicRoughness(t *testing.T) {
	packed := func(px ...color.NRGBA) *scenemodel.Texture {
		tex := solidTexture("mr")
		img := image.NewNRGBA(image.Rect(0, 0, len(px), 1))
		for i, c := range px {
			img.SetNRGBA(i, 0, c)
		}
		tex.Image = img
		return tex
	}
	for name, tc := range map[string]struct {
		tex                 *scenemodel.Texture
		metallic, roughness float32
		slots               string
		// What reads back: the factors, and the two pixels where a map is left.
		backM, backR float32
		px           []color.NRGBA
	}{
		"both":           {packed(color.NRGBA{R: 9, G: 100, B: 200, A: 255}, color.NRGBA{G: 50, B: 0, A: 255}), 0.5, 1, "Metallic ReflectionFactor Roughness ShininessExponent", 1, 1, []color.NRGBA{{R: 255, G: 100, B: 100, A: 255}, {R: 255, G: 50, B: 0, A: 255}}},
		"plain metallic": {packed(color.NRGBA{G: 100, B: 51, A: 255}, color.NRGBA{G: 50, B: 51, A: 255}), 1, 0.5, "Roughness ShininessExponent", 0.2, 1, nil},
		"plain":          {packed(color.NRGBA{G: 51, B: 0, A: 255}, color.NRGBA{G: 51, B: 0, A: 255}), 1, 1, "", 0, 0.2, nil},
		"not metal":      {packed(color.NRGBA{G: 100, B: 10, A: 255}, color.NRGBA{G: 100, B: 20, A: 255}), 0, 1, "", 0, 100.0 / 255, nil},
	} {
		t.Run(name, func(t *testing.T) {
			b := fbxCubeScene(t)
			mat := &b.Drawables[0].Parts[0].Material
			mat.BaseColorTexture, mat.MetallicRoughnessTexture, mat.Metallic, mat.Roughness = nil, tc.tex, tc.metallic, tc.roughness
			data, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{})
			if err != nil {
				t.Fatal(err)
			}
			d := parseFBXDoc(t, data)
			var slots []string
			for _, x := range d.Of("Texture", "") {
				for _, l := range d.parents[x.Props[0].(int64)] {
					slots = append(slots, l.prop)
				}
			}
			slices.Sort(slots)
			if got := strings.Join(slots, " "); got != tc.slots {
				t.Errorf("maps on %q, want %q", got, tc.slots)
			}
			back, _, rep, err := scenefbx.ReadFBX(data, nil, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Dropped) > 0 {
				t.Errorf("reading it back leaves out %+v", rep.Dropped)
			}
			m := back.Drawables[0].Parts[0].Material
			if math.Abs(float64(m.Metallic-tc.backM)) > 1e-5 || math.Abs(float64(m.Roughness-tc.backR)) > 1e-5 {
				t.Errorf("metallic %v and roughness %v read back, want %v and %v", m.Metallic, m.Roughness, tc.backM, tc.backR)
			}
			if (m.MetallicRoughnessTexture != nil) != (tc.px != nil) {
				t.Fatalf("a packed map reads back: %v", m.MetallicRoughnessTexture != nil)
			}
			for i, want := range tc.px {
				if got := m.MetallicRoughnessTexture.Image.At(i, 0); got != color.Color(want) {
					t.Errorf("pixel %d = %v, want %v", i, got, want)
				}
			}
		})
	}
}

// fbxSkinnedScene is a skinned strip of six vertices on joints root_joint and tip_joint (a child one metre up) and an unused joint spare: the bottom pair on root_joint, the middle pair split between both with weights summing to 2, the top pair on tip_joint.
func fbxSkinnedScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	layer := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("strip")
	j0 := scene3d.NewNode("root_joint")
	j1 := scene3d.NewNode("tip_joint")
	spare := scene3d.NewNode("spare")
	j1.SetPosition(math3d.Vec3{Y: 1})
	for _, c := range [][2]*scene3d.Node{{layer, meshNode}, {layer, j0}, {j0, j1}, {j0, spare}} {
		if err := c[0].AddChild(c[1]); err != nil {
			t.Fatal(err)
		}
	}
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.5}, {X: 0.5}, {X: -0.5, Y: 1}, {X: 0.5, Y: 1}, {X: -0.5, Y: 2}, {X: 0.5, Y: 2}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 1, 3, 2, 2, 3, 4, 3, 5, 4},
	}
	skin := &scenemodel.Skin{
		Name:        "strip_skin",
		Joints:      []*scene3d.Node{j0, j1, spare},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1}), math3d.Mat4Identity()},
	}
	ps := &scenemodel.PartSkin{
		Joints:  [][4]uint16{{0}, {0}, {0, 1}, {1, 0}, {1}, {1}},
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1, Y: 1}, {X: 1.5, Y: 0.5}, {X: 1}, {X: 1}},
	}
	d := &scenemodel.Drawable{Node: meshNode, Object: "strip", Skin: skin, Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Skin: ps}}}
	skin.Drawable, skin.Node, skin.Object = d, meshNode, "strip"
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Skins: []*scenemodel.Skin{skin}, Nodes3D: nodes3D(layer, meshNode)}
}

func nodes3D(layer *scene3d.Node, objs ...*scene3d.Node) sceneformat.Nodes3D {
	n := sceneformat.Nodes3D{Layers: map[string]*scene3d.Node{layer.Name: layer}, Objects: map[string]*scene3d.Node{}}
	for _, o := range objs {
		n.Objects[o.Name] = o
	}
	return n
}

func TestEncodeFBXSkin(t *testing.T) {
	b := fbxSkinnedScene(t)
	data, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	limbs := map[string]int64{}
	for _, m := range d.Of("Model", "LimbNode") {
		limbs[objName0(m)] = m.Props[0].(int64)
	}
	if len(limbs) != 3 || limbs["root_joint"] == 0 || limbs["tip_joint"] == 0 || limbs["spare"] == 0 {
		t.Fatalf("limb nodes %v, want root_joint, tip_joint and spare", limbs)
	}
	if p := d.parents[limbs["tip_joint"]]; len(p) == 0 || p[0].parent != limbs["root_joint"] {
		t.Errorf("tip_joint parent %v, want root_joint", p)
	}
	skins := d.Of("Deformer", "Skin")
	if len(skins) != 1 {
		t.Fatalf("%d skin deformers, want 1", len(skins))
	}
	clusters := d.children(skins[0].Props[0].(int64))
	if len(clusters) != 2 {
		t.Fatalf("%d clusters, want one for each of the 2 joints that weigh on the strip", len(clusters))
	}
	sum := make([]float64, 6)
	for _, c := range clusters {
		links := d.children(c.Props[0].(int64))
		if len(links) != 1 || links[0].Props[2] != "LimbNode" || objName0(links[0]) != objName0(c) {
			t.Errorf("cluster %s links %v, want its joint", objName0(c), links)
		}
		idx := fbxChild(c, "Indexes").Props[0].([]int32)
		wts := fbxChild(c, "Weights").Props[0].([]float64)
		for i, v := range idx {
			sum[v] += wts[i]
		}
		link := fbxChild(c, "TransformLink").Props[0].([]float64)
		tr := fbxChild(c, "Transform").Props[0].([]float64)
		wantY := map[string]float64{"root_joint": 0, "tip_joint": 1}[objName0(c)]
		if link[13] != wantY || tr[13] != -wantY {
			t.Errorf("cluster %s TransformLink y %v and Transform y %v, want %v and %v", objName0(c), link[13], tr[13], wantY, -wantY)
		}
	}
	for v, s := range sum {
		if math.Abs(s-1) > 1e-6 {
			t.Errorf("vertex %d weights sum to %v, want 1", v, s)
		}
	}
	geo := d.Of("Geometry", "Mesh")[0]
	if p := d.parents[skins[0].Props[0].(int64)]; len(p) != 1 || p[0].parent != geo.Props[0].(int64) {
		t.Errorf("skin connects to %v, want the strip geometry", p)
	}
	poses := d.Of("Pose", "BindPose")
	if len(poses) != 1 {
		t.Fatalf("%d bind poses, want 1", len(poses))
	}
	if n := fbxChild(poses[0], "NbPoseNodes").Props[0]; n != int32(4) || len(fbxAll(poses[0], "PoseNode")) != 4 {
		t.Errorf("NbPoseNodes %v, want the mesh and its 3 joints", n)
	}
}

func TestEncodeFBXMorphTargets(t *testing.T) {
	b := makeMorphVATTestScene(t)
	data, _, _, err := EncodeFBX(b, []scenemodel.GLBAnimation{{
		Name:     "lift",
		Times:    []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{Node: b.Drawables[0].Node, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {0.5}, {1}}}},
	}}, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	bs := d.Of("Deformer", "BlendShape")
	ch := d.Of("Deformer", "BlendShapeChannel")
	shapes := d.Of("Geometry", "Shape")
	if len(bs) != 1 || len(ch) != 1 || len(shapes) != 1 || objName0(ch[0]) != "lift" {
		t.Fatalf("blend shapes %d, channels %v, shapes %d; want one lift channel", len(bs), ch, len(shapes))
	}
	if idx := fbxChild(shapes[0], "Indexes").Props[0].([]int32); fmt.Sprint(idx) != "[2]" {
		t.Errorf("shape indexes %v, want only the moved vertex 2", idx)
	}
	if v := fbxChild(shapes[0], "Vertices").Props[0].([]float64); fmt.Sprint(v) != "[0 2 1]" {
		t.Errorf("shape deltas %v, want [0 2 1]", v)
	}
	var keys []float32
	for _, cn := range d.Of("AnimationCurveNode", "") {
		if objName0(cn) == "DeformPercent" {
			if p := d.parents[cn.Props[0].(int64)]; p[1].parent != ch[0].Props[0].(int64) || p[1].prop != "DeformPercent" {
				t.Errorf("DeformPercent curve node connects to %v", p)
			}
			keys = fbxChild(d.children(cn.Props[0].(int64))[0], "KeyValueFloat").Props[0].([]float32)
		}
	}
	if fmt.Sprint(keys) != "[0 50 100]" {
		t.Errorf("DeformPercent keys %v, want [0 50 100]", keys)
	}
}

func TestEncodeFBXAnimation(t *testing.T) {
	b := fbxCubeScene(t)
	n := b.Drawables[0].Node
	const frames = 31
	times := make([]float32, frames)
	rots := make([]math3d.Quat, frames)
	trans := make([]math3d.Vec3, frames)
	for i := range frames {
		times[i] = float32(i) / 30
		// From 150 to 210 degrees about Z, crossing the ±180 seam where a naive Euler conversion jumps.
		rots[i] = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32((150+2*float64(i))*math.Pi/180))
		trans[i] = math3d.Vec3{X: float32(i) / 10}
	}
	anims := []scenemodel.GLBAnimation{
		{Name: "spin", Times: times, Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathRotation, Rotations: rots}, {Node: n, Path: scenemodel.GLBPathTranslation, Translations: trans}}},
		{Name: "slide", Times: times[:11], Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathTranslation, Translations: trans[:11]}, {NodeName: "cutscene_camera", Path: scenemodel.GLBPathTranslation, Translations: trans[:11]}}},
	}
	data, _, _, err := EncodeFBX(b, anims, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	stacks := d.Of("AnimationStack", "")
	if len(stacks) != 2 || objName0(stacks[0]) != "spin" || objName0(stacks[1]) != "slide" {
		t.Fatalf("stacks %v, want spin and slide", stacks)
	}
	if mode := fbxProp70(d.root(t, "GlobalSettings"), "TimeMode"); mode[0] != int32(6) {
		t.Errorf("TimeMode = %v, want 6 (30 fps)", mode)
	}
	curveNodes := map[string][]*scenefbx.FbxNode{}
	for _, st := range stacks {
		layers := d.children(st.Props[0].(int64))
		if len(layers) != 1 {
			t.Fatalf("stack %s has %d layers", objName0(st), len(layers))
		}
		curveNodes[objName0(st)] = d.children(layers[0].Props[0].(int64))
	}
	if len(curveNodes["spin"]) != 2 || len(curveNodes["slide"]) != 1 {
		t.Fatalf("curve nodes spin %d, slide %d; want 2 and 1, the camera track left out", len(curveNodes["spin"]), len(curveNodes["slide"]))
	}
	for _, cn := range curveNodes["spin"] {
		curves := d.children(cn.Props[0].(int64))
		if len(curves) != 3 {
			t.Fatalf("%s has %d curves, want X, Y and Z", objName0(cn), len(curves))
		}
		for _, c := range curves {
			kt := fbxChild(c, "KeyTime").Props[0].([]int64)
			if len(kt) != frames {
				t.Fatalf("%d keys, want %d", len(kt), frames)
			}
			for i := 1; i < len(kt); i++ {
				if kt[i]-kt[i-1] != scenefbx.FbxKTime/30 {
					t.Fatalf("key %d is %d after the last, want %d", i, kt[i]-kt[i-1], scenefbx.FbxKTime/30)
				}
			}
		}
		if objName0(cn) != "R" {
			continue
		}
		if p := d.parents[cn.Props[0].(int64)]; p[1].prop != "Lcl Rotation" {
			t.Errorf("R connects to %v, want Lcl Rotation", p)
		}
		for _, c := range curves {
			if d.parents[c.Props[0].(int64)][0].prop != "d|Z" {
				continue
			}
			z := fbxChild(c, "KeyValueFloat").Props[0].([]float32)
			for i := 1; i < len(z); i++ {
				if math.Abs(float64(z[i]-z[i-1])-2) > 1e-3 {
					t.Fatalf("Z rotation jumps from %v to %v at key %d, want 2 degrees a key", z[i-1], z[i], i)
				}
			}
		}
	}
}

func TestEncodeFBXDeterministic(t *testing.T) {
	enc := func() []byte {
		b := fbxSkinnedScene(t)
		data, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if a, b := enc(), enc(); !bytes.Equal(a, b) {
		t.Error("two encodes of the same scene differ")
	}
}
