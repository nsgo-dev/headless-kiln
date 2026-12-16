package scene

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// readFBX parses a binary FBX 7.4 file back into its top-level records, checking the header, that every record ends where its end offset says, the null record after the top level and the footer.
func readFBX(t *testing.T, data []byte) []*fbxNode {
	t.Helper()
	if !bytes.HasPrefix(data, fbxHeadMagic) {
		t.Fatalf("header magic %q", data[:min(len(data), 23)])
	}
	if v := binary.LittleEndian.Uint32(data[23:]); v != fbxVersion {
		t.Fatalf("version %d, want %d", v, fbxVersion)
	}
	r := &fbxReader{t: t, data: data, pos: 27}
	var roots []*fbxNode
	for {
		n := r.node()
		if n == nil {
			break
		}
		roots = append(roots, n)
	}
	rest := data[r.pos:]
	if !bytes.HasPrefix(rest, fbxFootID) || !bytes.HasSuffix(rest, fbxFootMagic) {
		t.Fatalf("footer missing after the top-level null record")
	}
	// The footer pads to 16 bytes before its version word, 120 zero bytes and magic.
	if (len(data)-140)%16 != 0 {
		t.Errorf("footer version word at %d is not 16-byte aligned", len(data)-140)
	}
	return roots
}

type fbxReader struct {
	t    *testing.T
	data []byte
	pos  int
}

func (r *fbxReader) u32() uint32 {
	v := binary.LittleEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return v
}

// node reads one record, nil for a null record.
func (r *fbxReader) node() *fbxNode {
	start := r.pos
	end, nprops, plen := r.u32(), r.u32(), r.u32()
	nameLen := int(r.data[r.pos])
	r.pos++
	if end == 0 && nprops == 0 && plen == 0 && nameLen == 0 {
		return nil
	}
	n := &fbxNode{name: string(r.data[r.pos : r.pos+nameLen])}
	r.pos += nameLen
	propStart := r.pos
	for range nprops {
		n.props = append(n.props, r.prop())
	}
	if r.pos-propStart != int(plen) {
		r.t.Fatalf("%s at %d: property list is %d bytes, header says %d", n.name, start, r.pos-propStart, plen)
	}
	for r.pos < int(end) {
		c := r.node()
		if c == nil {
			break
		}
		n.children = append(n.children, c)
	}
	if r.pos != int(end) {
		r.t.Fatalf("%s at %d ends at %d, header says %d", n.name, start, r.pos, end)
	}
	return n
}

func (r *fbxReader) prop() any {
	le := binary.LittleEndian
	code := r.data[r.pos]
	r.pos++
	take := func(n int) []byte {
		b := r.data[r.pos : r.pos+n]
		r.pos += n
		return b
	}
	switch code {
	case 'C':
		return take(1)[0] != 0
	case 'Y':
		return int16(le.Uint16(take(2)))
	case 'I':
		return int32(le.Uint32(take(4)))
	case 'L':
		return int64(le.Uint64(take(8)))
	case 'F':
		return math.Float32frombits(le.Uint32(take(4)))
	case 'D':
		return math.Float64frombits(le.Uint64(take(8)))
	case 'S':
		return string(take(int(r.u32())))
	case 'R':
		return bytes.Clone(take(int(r.u32())))
	case 'b', 'i', 'l', 'f', 'd':
		n, enc, clen := int(r.u32()), r.u32(), int(r.u32())
		raw := take(clen)
		if enc == 1 {
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				r.t.Fatal(err)
			}
			if raw, err = io.ReadAll(zr); err != nil {
				r.t.Fatal(err)
			}
		} else if enc != 0 {
			r.t.Fatalf("array encoding %d", enc)
		}
		size := map[byte]int{'b': 1, 'i': 4, 'l': 8, 'f': 4, 'd': 8}[code]
		if len(raw) != n*size {
			r.t.Fatalf("array %c: %d bytes for %d elements", code, len(raw), n)
		}
		switch code {
		case 'b':
			out := make([]bool, n)
			for i := range out {
				out[i] = raw[i] != 0
			}
			return out
		case 'i':
			out := make([]int32, n)
			for i := range out {
				out[i] = int32(le.Uint32(raw[4*i:]))
			}
			return out
		case 'l':
			out := make([]int64, n)
			for i := range out {
				out[i] = int64(le.Uint64(raw[8*i:]))
			}
			return out
		case 'f':
			out := make([]float32, n)
			for i := range out {
				out[i] = math.Float32frombits(le.Uint32(raw[4*i:]))
			}
			return out
		default:
			out := make([]float64, n)
			for i := range out {
				out[i] = math.Float64frombits(le.Uint64(raw[8*i:]))
			}
			return out
		}
	}
	r.t.Fatalf("unknown property type %q at %d", code, r.pos-1)
	return nil
}

func fbxChild(n *fbxNode, name string) *fbxNode {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

func fbxAll(n *fbxNode, name string) []*fbxNode {
	var out []*fbxNode
	for _, c := range n.children {
		if c.name == name {
			out = append(out, c)
		}
	}
	return out
}

// fbxDoc is a parsed FBX file with its objects by id and connections.
type fbxDoc struct {
	roots   []*fbxNode
	objects map[int64]*fbxNode
	// parents maps a child id to its connections: parent id and, for OP links, the property.
	parents map[int64][]fbxLink
}

type fbxLink struct {
	parent int64
	prop   string
}

func parseFBXDoc(t *testing.T, data []byte) *fbxDoc {
	t.Helper()
	d := &fbxDoc{roots: readFBX(t, data), objects: map[int64]*fbxNode{}, parents: map[int64][]fbxLink{}}
	for _, o := range d.root(t, "Objects").children {
		id := o.props[0].(int64)
		if _, dup := d.objects[id]; dup {
			t.Fatalf("object id %d is used twice", id)
		}
		d.objects[id] = o
	}
	for _, c := range d.root(t, "Connections").children {
		l := fbxLink{parent: c.props[2].(int64)}
		if c.props[0] == "OP" {
			l.prop = c.props[3].(string)
		}
		child := c.props[1].(int64)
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

func (d *fbxDoc) root(t *testing.T, name string) *fbxNode {
	for _, r := range d.roots {
		if r.name == name {
			return r
		}
	}
	t.Fatalf("no top-level %s record", name)
	return nil
}

// of returns the objects of record kind and class (the third property), in file order.
func (d *fbxDoc) of(kind, class string) []*fbxNode {
	var out []*fbxNode
	for _, r := range d.roots {
		if r.name != "Objects" {
			continue
		}
		for _, o := range r.children {
			if o.name == kind && (class == "" || o.props[2] == class) {
				out = append(out, o)
			}
		}
	}
	return out
}

// children returns the objects connected to id.
func (d *fbxDoc) children(id int64) []*fbxNode {
	var out []*fbxNode
	for _, r := range d.roots {
		if r.name != "Objects" {
			continue
		}
		for _, o := range r.children {
			for _, l := range d.parents[o.props[0].(int64)] {
				if l.parent == id {
					out = append(out, o)
				}
			}
		}
	}
	return out
}

func fbxProp70(n *fbxNode, name string) []any {
	p := fbxChild(n, "Properties70")
	if p == nil {
		return nil
	}
	for _, c := range p.children {
		if c.props[0] == name {
			return c.props[4:]
		}
	}
	return nil
}

func objName0(n *fbxNode) string {
	s := n.props[1].(string)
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
			opts := SolidOptions{MaterialNames: map[uint32]string{7: "clay"}, MapPrefix: "cube", Quads: map[*scenemodel.Part]int{part: tc.quads}}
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
			models := d.of("Model", "Mesh")
			if len(models) != 1 || objName0(models[0]) != "cube" {
				t.Fatalf("mesh models %v, want cube", models)
			}
			if tr := fbxProp70(models[0], "Lcl Translation"); fmt.Sprint(tr) != "[1 2 3]" {
				t.Errorf("Lcl Translation = %v, want [1 2 3]", tr)
			}
			geos := d.of("Geometry", "Mesh")
			if len(geos) != 1 {
				t.Fatalf("%d mesh geometries, want 1", len(geos))
			}
			g := geos[0]
			verts := fbxChild(g, "Vertices").props[0].([]float64)
			if len(verts) != 3*len(part.Mesh.Positions) {
				t.Fatalf("%d vertex coordinates, want %d", len(verts), 3*len(part.Mesh.Positions))
			}
			for i, p := range part.Mesh.Positions {
				if got := [3]float64{verts[3*i], verts[3*i+1], verts[3*i+2]}; got != [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} {
					t.Fatalf("vertex %d = %v, want %v", i, got, p)
				}
			}
			pvi := fbxChild(g, "PolygonVertexIndex").props[0].([]int32)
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
			normals := fbxChild(fbxChild(g, "LayerElementNormal"), "Normals").props[0].([]float64)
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
			uv := fbxChild(uvl, "UV").props[0].([]float64)
			uvIdx := fbxChild(uvl, "UVIndex").props[0].([]int32)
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
			mats := fbxChild(fbxChild(g, "LayerElementMaterial"), "Materials").props[0].([]int32)
			if len(mats) != len(polys) {
				t.Errorf("%d material indices for %d polygons", len(mats), len(polys))
			}
			ms := d.of("Material", "")
			if len(ms) != 1 || objName0(ms[0]) != "clay" {
				t.Fatalf("materials %v, want clay", ms)
			}
			if dc := fbxProp70(ms[0], "DiffuseColor"); fmt.Sprintf("%.3f", dc) != "[0.800 0.500 0.200]" {
				t.Errorf("DiffuseColor = %v", dc)
			}
			texs := d.of("Texture", "")
			if len(texs) != 1 || d.parents[texs[0].props[0].(int64)][0].prop != "DiffuseColor" {
				t.Fatalf("textures %v, want one on DiffuseColor", texs)
			}
			if rel := fbxChild(texs[0], "RelativeFilename").props[0]; rel != "cube_clay_basecolor.png" {
				t.Errorf("RelativeFilename = %v", rel)
			}
			if len(files) != 1 || files[0].Name != "cube_clay_basecolor.png" || !bytes.HasPrefix(files[0].Data, []byte("\x89PNG")) {
				t.Errorf("files %v, want the PNG cube_clay_basecolor.png", files)
			}
			vids := d.of("Video", "Clip")
			if len(vids) != 1 || fbxChild(vids[0], "Content") != nil {
				t.Errorf("videos %v, want one referring to the file without embedding it", vids)
			}
		})
	}
}

func TestEncodeFBXEmbedsMapsAndScalesUnits(t *testing.T) {
	b := fbxCubeScene(t)
	data, files, _, err := EncodeFBX(b, nil, SolidOptions{Unit: "cm"})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("files %v, want the maps embedded", files)
	}
	d := parseFBXDoc(t, data)
	vids := d.of("Video", "Clip")
	if len(vids) != 1 || fbxChild(vids[0], "Content") == nil || !bytes.HasPrefix(fbxChild(vids[0], "Content").props[0].([]byte), []byte("\x89PNG")) {
		t.Fatalf("videos %v, want one embedding the PNG", vids)
	}
	if us := fbxProp70(d.root(t, "GlobalSettings"), "UnitScaleFactor"); us[0] != 1.0 {
		t.Errorf("UnitScaleFactor = %v, want 1 (centimetres)", us)
	}
	if tr := fbxProp70(d.of("Model", "Mesh")[0], "Lcl Translation"); fmt.Sprint(tr) != "[100 200 300]" {
		t.Errorf("Lcl Translation = %v, want [100 200 300]", tr)
	}
	if v := fbxChild(d.of("Geometry", "Mesh")[0], "Vertices").props[0].([]float64); v[0] != 50 {
		t.Errorf("first vertex x = %v, want 50 cm", v[0])
	}
	if _, _, _, err := EncodeFBX(b, nil, SolidOptions{Up: "z"}); err == nil {
		t.Error("Up z: no error, want FBX to refuse anything but Y up")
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
	data, _, _, err := EncodeFBX(b, nil, SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	limbs := map[string]int64{}
	for _, m := range d.of("Model", "LimbNode") {
		limbs[objName0(m)] = m.props[0].(int64)
	}
	if len(limbs) != 3 || limbs["root_joint"] == 0 || limbs["tip_joint"] == 0 || limbs["spare"] == 0 {
		t.Fatalf("limb nodes %v, want root_joint, tip_joint and spare", limbs)
	}
	if p := d.parents[limbs["tip_joint"]]; len(p) == 0 || p[0].parent != limbs["root_joint"] {
		t.Errorf("tip_joint parent %v, want root_joint", p)
	}
	skins := d.of("Deformer", "Skin")
	if len(skins) != 1 {
		t.Fatalf("%d skin deformers, want 1", len(skins))
	}
	clusters := d.children(skins[0].props[0].(int64))
	if len(clusters) != 2 {
		t.Fatalf("%d clusters, want one for each of the 2 joints that weigh on the strip", len(clusters))
	}
	sum := make([]float64, 6)
	for _, c := range clusters {
		links := d.children(c.props[0].(int64))
		if len(links) != 1 || links[0].props[2] != "LimbNode" || objName0(links[0]) != objName0(c) {
			t.Errorf("cluster %s links %v, want its joint", objName0(c), links)
		}
		idx := fbxChild(c, "Indexes").props[0].([]int32)
		wts := fbxChild(c, "Weights").props[0].([]float64)
		for i, v := range idx {
			sum[v] += wts[i]
		}
		link := fbxChild(c, "TransformLink").props[0].([]float64)
		tr := fbxChild(c, "Transform").props[0].([]float64)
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
	geo := d.of("Geometry", "Mesh")[0]
	if p := d.parents[skins[0].props[0].(int64)]; len(p) != 1 || p[0].parent != geo.props[0].(int64) {
		t.Errorf("skin connects to %v, want the strip geometry", p)
	}
	poses := d.of("Pose", "BindPose")
	if len(poses) != 1 {
		t.Fatalf("%d bind poses, want 1", len(poses))
	}
	if n := fbxChild(poses[0], "NbPoseNodes").props[0]; n != int32(4) || len(fbxAll(poses[0], "PoseNode")) != 4 {
		t.Errorf("NbPoseNodes %v, want the mesh and its 3 joints", n)
	}
}

func TestEncodeFBXMorphTargets(t *testing.T) {
	b := makeMorphVATTestScene(t)
	data, _, _, err := EncodeFBX(b, []scenemodel.GLBAnimation{{
		Name:     "lift",
		Times:    []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{Node: b.Drawables[0].Node, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {0.5}, {1}}}},
	}}, SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	bs := d.of("Deformer", "BlendShape")
	ch := d.of("Deformer", "BlendShapeChannel")
	shapes := d.of("Geometry", "Shape")
	if len(bs) != 1 || len(ch) != 1 || len(shapes) != 1 || objName0(ch[0]) != "lift" {
		t.Fatalf("blend shapes %d, channels %v, shapes %d; want one lift channel", len(bs), ch, len(shapes))
	}
	if idx := fbxChild(shapes[0], "Indexes").props[0].([]int32); fmt.Sprint(idx) != "[2]" {
		t.Errorf("shape indexes %v, want only the moved vertex 2", idx)
	}
	if v := fbxChild(shapes[0], "Vertices").props[0].([]float64); fmt.Sprint(v) != "[0 2 1]" {
		t.Errorf("shape deltas %v, want [0 2 1]", v)
	}
	var keys []float32
	for _, cn := range d.of("AnimationCurveNode", "") {
		if objName0(cn) == "DeformPercent" {
			if p := d.parents[cn.props[0].(int64)]; p[1].parent != ch[0].props[0].(int64) || p[1].prop != "DeformPercent" {
				t.Errorf("DeformPercent curve node connects to %v", p)
			}
			keys = fbxChild(d.children(cn.props[0].(int64))[0], "KeyValueFloat").props[0].([]float32)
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
	data, _, _, err := EncodeFBX(b, anims, SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	stacks := d.of("AnimationStack", "")
	if len(stacks) != 2 || objName0(stacks[0]) != "spin" || objName0(stacks[1]) != "slide" {
		t.Fatalf("stacks %v, want spin and slide", stacks)
	}
	if mode := fbxProp70(d.root(t, "GlobalSettings"), "TimeMode"); mode[0] != int32(6) {
		t.Errorf("TimeMode = %v, want 6 (30 fps)", mode)
	}
	curveNodes := map[string][]*fbxNode{}
	for _, st := range stacks {
		layers := d.children(st.props[0].(int64))
		if len(layers) != 1 {
			t.Fatalf("stack %s has %d layers", objName0(st), len(layers))
		}
		curveNodes[objName0(st)] = d.children(layers[0].props[0].(int64))
	}
	if len(curveNodes["spin"]) != 2 || len(curveNodes["slide"]) != 1 {
		t.Fatalf("curve nodes spin %d, slide %d; want 2 and 1, the camera track left out", len(curveNodes["spin"]), len(curveNodes["slide"]))
	}
	for _, cn := range curveNodes["spin"] {
		curves := d.children(cn.props[0].(int64))
		if len(curves) != 3 {
			t.Fatalf("%s has %d curves, want X, Y and Z", objName0(cn), len(curves))
		}
		for _, c := range curves {
			kt := fbxChild(c, "KeyTime").props[0].([]int64)
			if len(kt) != frames {
				t.Fatalf("%d keys, want %d", len(kt), frames)
			}
			for i := 1; i < len(kt); i++ {
				if kt[i]-kt[i-1] != fbxKTime/30 {
					t.Fatalf("key %d is %d after the last, want %d", i, kt[i]-kt[i-1], fbxKTime/30)
				}
			}
		}
		if objName0(cn) != "R" {
			continue
		}
		if p := d.parents[cn.props[0].(int64)]; p[1].prop != "Lcl Rotation" {
			t.Errorf("R connects to %v, want Lcl Rotation", p)
		}
		for _, c := range curves {
			if d.parents[c.props[0].(int64)][0].prop != "d|Z" {
				continue
			}
			z := fbxChild(c, "KeyValueFloat").props[0].([]float32)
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
		data, _, _, err := EncodeFBX(b, nil, SolidOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if a, b := enc(), enc(); !bytes.Equal(a, b) {
		t.Error("two encodes of the same scene differ")
	}
}

func TestFBXEulerRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	rad := math.Pi / 180
	for range 200 {
		q := math3d.Quat{X: float32(rng.NormFloat64()), Y: float32(rng.NormFloat64()), Z: float32(rng.NormFloat64()), W: float32(rng.NormFloat64())}.Norm()
		e := fbxEuler(q)
		qx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(e[0]*rad))
		qy := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(e[1]*rad))
		qz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(e[2]*rad))
		// FBX's XYZ order turns about X first: R = Rz·Ry·Rx.
		got := qz.Mul(qy).Mul(qx)
		if math.Abs(float64(got.Dot(q))) < 1-1e-5 {
			t.Fatalf("Euler %v of %v rebuilds %v", e, q, got)
		}
		flipped := fbxEulerCompatible(e, [3]float64{e[0] + 170, 180 - e[1], e[2] + 190})
		f := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(flipped[2]*rad)).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(flipped[1]*rad))).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(flipped[0]*rad)))
		if math.Abs(float64(f.Dot(q))) < 1-1e-5 {
			t.Fatalf("compatible Euler %v of %v names another rotation", flipped, e)
		}
	}
}
