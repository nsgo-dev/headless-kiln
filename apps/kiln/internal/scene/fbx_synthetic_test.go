package scene

import (
	"bytes"
	"errors"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// fbxTestDoc builds a small FBX document record by record, for files Kiln's exporter never writes: other axes and units, n-gons, indexed layers and pivots.
type fbxTestDoc struct {
	settings       *fbxNode
	objects, conns *fbxNode
	next           int64
}

// newFBXTestDoc starts a document whose GlobalSettings name up, front and coord axes with their signs, and unit centimetres per unit.
func newFBXTestDoc(up, upSign, front, frontSign, coord, coordSign int32, unit float64) *fbxTestDoc {
	d := &fbxTestDoc{settings: &fbxNode{name: "GlobalSettings"}, objects: &fbxNode{name: "Objects"}, conns: &fbxNode{name: "Connections"}, next: 100}
	p := newProps70(d.settings)
	p.int("UpAxis", up)
	p.int("UpAxisSign", upSign)
	p.int("FrontAxis", front)
	p.int("FrontAxisSign", frontSign)
	p.int("CoordAxis", coord)
	p.int("CoordAxisSign", coordSign)
	p.double("UnitScaleFactor", unit)
	return d
}

func (d *fbxTestDoc) id() int64 { d.next++; return d.next }

// model adds a Model under parent (0 for the root), set filling its Properties70.
func (d *fbxTestDoc) model(name string, parent int64, set func(p fbxProps70)) int64 {
	id := d.id()
	m := d.objects.add("Model", id, fbxName(name, "Model"), "Mesh")
	p := newProps70(m)
	if set != nil {
		set(p)
	}
	d.conns.add("C", "OO", id, parent)
	return id
}

// geometry adds a Mesh Geometry on model with control points verts and polygons pvi (the last corner of each negated and less one).
func (d *fbxTestDoc) geometry(model int64, verts []float64, pvi []int32) *fbxNode {
	id := d.id()
	g := d.objects.add("Geometry", id, fbxName("geo", "Geometry"), "Mesh")
	g.add("Vertices", verts)
	g.add("PolygonVertexIndex", pvi)
	d.conns.add("C", "OO", id, model)
	return g
}

// layer adds a layer element of kind to geometry g.
func layer(g *fbxNode, kind, mapping, ref, dataName string, data any, indexName string, index []int32) {
	e := g.add(kind, int32(len(g.all(kind))))
	e.add("MappingInformationType", mapping)
	e.add("ReferenceInformationType", ref)
	e.add(dataName, data)
	if indexName != "" {
		e.add(indexName, index)
	}
}

// material adds a Phong material with diffuse colour to model.
func (d *fbxTestDoc) material(model int64, name string, diffuse [3]float64) {
	id := d.id()
	m := d.objects.add("Material", id, fbxName(name, "Material"), "")
	m.add("ShadingModel", "phong")
	newProps70(m).color("DiffuseColor", diffuse)
	d.conns.add("C", "OO", id, model)
}

func (d *fbxTestDoc) encode(t *testing.T, version uint32) []byte {
	t.Helper()
	data, err := encodeFBXBinaryVersion([]*fbxNode{d.settings, d.objects, d.conns}, version)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readTestFBX(t *testing.T, data []byte) (*scenemodel.Built, []scenemodel.GLBAnimation, FBXReport) {
	t.Helper()
	b, anims, rep, err := ReadFBX(data, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return b, anims, rep
}

func nearVec(a math3d.Vec3, b [3]float64, tol float64) bool {
	return math.Abs(float64(a.X)-b[0]) <= tol && math.Abs(float64(a.Y)-b[1]) <= tol && math.Abs(float64(a.Z)-b[2]) <= tol
}

// worldTriangles returns the world corners of every triangle b draws.
func worldTriangles(b *scenemodel.Built) [][3]math3d.Vec3 {
	var out [][3]math3d.Vec3
	for _, d := range b.Drawables {
		m := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
				var tri [3]math3d.Vec3
				for k := range 3 {
					tri[k] = m.TransformPoint(p.Mesh.Positions[p.Mesh.Indices[i+k]])
				}
				out = append(out, tri)
			}
		}
	}
	return out
}

func TestReadFBXZUpCentimetres(t *testing.T) {
	// 3ds Max's frame: Z up, -Y towards the viewer, X right, in centimetres.
	d := newFBXTestDoc(2, 1, 1, -1, 0, 1, 1)
	m := d.model("box", 0, func(p fbxProps70) {
		p.lcl("Lcl Translation", [3]float64{10, 20, 30})
		p.lcl("Lcl Rotation", [3]float64{0, 0, 90})
	})
	d.geometry(m, []float64{0, 0, 0, 100, 0, 0, 0, 0, 100}, []int32{0, 1, ^2})
	b, _, rep := readTestFBX(t, d.encode(t, 7400))
	if rep.Up != "+z" || rep.UnitScale != 0.01 || rep.LeftHanded {
		t.Errorf("report up %q, unit %v, left-handed %v; want +z, 0.01, right-handed", rep.Up, rep.UnitScale, rep.LeftHanded)
	}
	// In the file, Rz(90) takes (100, 0, 0) to (0, 100, 0) and (0, 0, 100) stays; plus (10, 20, 30). glTF's (x, y, z) is the file's (x, z, -y) in metres.
	want := [][3]float64{{0.1, 0.3, -0.2}, {0.1, 0.3, -1.2}, {0.1, 1.3, -0.2}}
	tris := worldTriangles(b)
	if len(tris) != 1 {
		t.Fatalf("%d triangles, want 1", len(tris))
	}
	for k, w := range want {
		if !nearVec(tris[0][k], w, 1e-6) {
			t.Errorf("corner %d at %v, want %v", k, tris[0][k], w)
		}
	}
	n := findNode(b, "box")
	if n == nil || !nearVec(n.Local.Pos, [3]float64{0.1, 0.3, -0.2}, 1e-6) {
		t.Fatalf("box node %v, want it at (0.1, 0.3, -0.2)", n)
	}
	if r := n.Local.Rot; math.Abs(float64(r.Y))-math.Sqrt(0.5) > 1e-6 || math.Abs(float64(r.X)) > 1e-6 || math.Abs(float64(r.Z)) > 1e-6 {
		t.Errorf("rotation %v, want 90 degrees about +Y, the file's up", r)
	}
}

func TestReadFBXLeftHandedRewinds(t *testing.T) {
	// Y up with X pointing left mirrors the file; the triangle must keep facing the way it faced.
	d := newFBXTestDoc(1, 1, 2, 1, 0, -1, 100)
	m := d.model("tri", 0, nil)
	d.geometry(m, []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	b, _, rep := readTestFBX(t, d.encode(t, 7400))
	if !rep.LeftHanded {
		t.Error("report does not flag the mirrored frame")
	}
	tri := worldTriangles(b)[0]
	nrm := tri[1].Sub(tri[0]).Cross(tri[2].Sub(tri[0]))
	// The file's face points to +Z, which stays +Z when only X mirrors.
	if nrm.Z <= 0 || !nearVec(tri[1], [3]float64{-1, 0, 0}, 1e-6) && !nearVec(tri[2], [3]float64{-1, 0, 0}, 1e-6) {
		t.Errorf("triangle %v faces %v, want X mirrored and +Z kept", tri, nrm)
	}
}

func TestReadFBXTriangulatesNGons(t *testing.T) {
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	m := d.model("ngon", 0, nil)
	// A concave L-shaped hexagon (area 3), then a convex pentagon (area 1 + 0.25), both facing +Z.
	verts := []float64{0, 0, 0, 2, 0, 0, 2, 1, 0, 1, 1, 0, 1, 2, 0, 0, 2, 0, 5, 0, 0, 6, 0, 0, 6, 1, 0, 5.5, 1.5, 0, 5, 1, 0}
	d.geometry(m, verts, []int32{0, 1, 2, 3, 4, ^5, 6, 7, 8, 9, ^10})
	b, _, rep := readTestFBX(t, d.encode(t, 7400))
	tris := worldTriangles(b)
	if rep.Triangles != 4+3 || len(tris) != 7 {
		t.Fatalf("%d triangles (report %d), want 7", len(tris), rep.Triangles)
	}
	area := 0.0
	for _, tri := range tris {
		c := tri[1].Sub(tri[0]).Cross(tri[2].Sub(tri[0]))
		if c.Z <= 0 {
			t.Errorf("triangle %v is degenerate or faces away", tri)
		}
		area += float64(c.Len()) / 2
	}
	if math.Abs(area-4.25) > 1e-5 {
		t.Errorf("triangles cover %v, want the polygons' 4.25", area)
	}
}

// quadDoc is two quads sharing an edge, with normals and UVs given by the layer mappings asked for, and two materials by polygon.
func quadDoc(indexed bool) *fbxTestDoc {
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	m := d.model("quads", 0, nil)
	g := d.geometry(m, []float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0, 2, 0, 0, 2, 1, 0}, []int32{0, 1, 2, ^3, 1, 4, 5, ^2})
	uvs := []float64{0, 0, 0.5, 0, 0.5, 1, 0, 1, 0.5, 0, 1, 0, 1, 1, 0.5, 1}
	if indexed {
		// Shared corners share a UV: six UVs indexed by the eight corners, and one normal for every corner.
		layer(g, "LayerElementNormal", "ByPolygonVertex", "IndexToDirect", "Normals", []float64{0, 0, 1}, "NormalsIndex", make([]int32, 8))
		layer(g, "LayerElementUV", "ByPolygonVertex", "IndexToDirect", "UV", []float64{0, 0, 0.5, 0, 0.5, 1, 0, 1, 1, 0, 1, 1}, "UVIndex", []int32{0, 1, 2, 3, 1, 4, 5, 2})
	} else {
		layer(g, "LayerElementNormal", "ByVertice", "Direct", "Normals", []float64{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1}, "", nil)
		layer(g, "LayerElementUV", "ByPolygonVertex", "Direct", "UV", uvs, "", nil)
	}
	layer(g, "LayerElementMaterial", "ByPolygon", "IndexToDirect", "Materials", []int32{0, 1}, "", nil)
	d.material(m, "red", [3]float64{1, 0, 0})
	d.material(m, "blue", [3]float64{0, 0, 1})
	return d
}

func TestReadFBXIndexedLayers(t *testing.T) {
	read := func(indexed bool) *scenemodel.Built {
		b, _, _ := readTestFBX(t, quadDoc(indexed).encode(t, 7400))
		return b
	}
	for _, b := range []*scenemodel.Built{read(true), read(false)} {
		parts := b.Drawables[0].Parts
		if len(parts) != 2 || parts[0].Material.Name != "red" || parts[1].Material.Name != "blue" {
			t.Fatalf("parts %d, want red and blue", len(parts))
		}
		for _, p := range parts {
			if len(p.Mesh.Indices) != 6 || len(p.Mesh.Positions) != 4 {
				t.Errorf("part %s: %d indices over %d vertices, want one quad", p.Material.Name, len(p.Mesh.Indices), len(p.Mesh.Positions))
			}
			for v, pos := range p.Mesh.Positions {
				// Both layouts give each corner u = x / 2 and v = y, which glTF flips.
				want := math3d.Vec2{X: pos.X / 2, Y: 1 - pos.Y}
				if p.Mesh.UVs[v].Sub(want).Len() > 1e-6 || p.Mesh.Normals[v] != (math3d.Vec3{Z: 1}) {
					t.Errorf("vertex %v: UV %v normal %v, want %v and +Z", pos, p.Mesh.UVs[v], p.Mesh.Normals[v], want)
				}
			}
		}
	}
}

func TestReadFBXCompressionAndHeaderWidth(t *testing.T) {
	b := fbxSkinnedScene(t)
	clip := fbxWalkClip(b)
	encode := func(above int) []byte {
		defer func(v int) { fbxCompressAbove = v }(fbxCompressAbove)
		fbxCompressAbove = above
		data, _, _, err := EncodeFBX(b, []scenemodel.GLBAnimation{clip}, SolidOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	plain := encode(1 << 30)
	packed := encode(0)
	// The same records with 7.5's 64-bit headers.
	roots, _, err := decodeFBXBinary(packed)
	if err != nil {
		t.Fatal(err)
	}
	wide, err := encodeFBXBinaryVersion(roots, 7500)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(plain, packed) || len(packed) >= len(plain) {
		t.Fatalf("compressed file of %d bytes, uncompressed %d: want the arrays compressed", len(packed), len(plain))
	}
	ref, _, err := ConvertFBX(plain, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"compressed": packed, "7.5": wide} {
		got, rep, err := ConvertFBX(data, nil, "")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, ref) {
			t.Errorf("%s: the GLB differs from the uncompressed 7.4 file's", name)
		}
		if name == "7.5" && rep.Version != 7500 {
			t.Errorf("version %d, want 7500", rep.Version)
		}
	}
}

// fbxMat4 is a row-major 4x4 matrix the pivot test composes FBX's transform chain with, independently of the reader.
type fbxMat4 [16]float64

func (a fbxMat4) mul(b fbxMat4) fbxMat4 {
	var out fbxMat4
	for r := range 4 {
		for c := range 4 {
			for k := range 4 {
				out[r*4+c] += a[r*4+k] * b[k*4+c]
			}
		}
	}
	return out
}

func fbxTranslate(v [3]float64) fbxMat4 {
	return fbxMat4{1, 0, 0, v[0], 0, 1, 0, v[1], 0, 0, 1, v[2], 0, 0, 0, 1}
}

func fbxScaling(v [3]float64) fbxMat4 {
	return fbxMat4{v[0], 0, 0, 0, 0, v[1], 0, 0, 0, 0, v[2], 0, 0, 0, 0, 1}
}

func fbxAxisRot(axis int, deg float64) fbxMat4 {
	c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
	switch axis {
	case 0:
		return fbxMat4{1, 0, 0, 0, 0, c, -s, 0, 0, s, c, 0, 0, 0, 0, 1}
	case 1:
		return fbxMat4{c, 0, s, 0, 0, 1, 0, 0, -s, 0, c, 0, 0, 0, 0, 1}
	}
	return fbxMat4{c, -s, 0, 0, s, c, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
}

func TestReadFBXPivotsAndRotationOrder(t *testing.T) {
	tr, rot, scl := [3]float64{1, 0.5, -2}, [3]float64{10, 40, -25}, [3]float64{2, 1, 0.5}
	pre, post := [3]float64{30, 0, 15}, [3]float64{0, 20, 0}
	roff, rpiv, soff, spiv := [3]float64{0.2, 0, 0}, [3]float64{1, 2, 3}, [3]float64{0, 0.1, 0}, [3]float64{0.5, 0, 0}
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	parent := d.model("parent", 0, func(p fbxProps70) {
		p.lcl("Lcl Translation", tr)
		p.lcl("Lcl Rotation", rot)
		p.lcl("Lcl Scaling", scl)
		p.bool("RotationActive", true)
		p.enum("RotationOrder", 4) // ZXY: Z turns first.
		p.vector3("PreRotation", pre)
		p.vector3("PostRotation", post)
		p.vector3("RotationOffset", roff)
		p.vector3("RotationPivot", rpiv)
		p.vector3("ScalingOffset", soff)
		p.vector3("ScalingPivot", spiv)
	})
	child := d.model("child", parent, func(p fbxProps70) { p.lcl("Lcl Translation", [3]float64{0, 1, 0}) })
	d.geometry(child, []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	b, _, _ := readTestFBX(t, d.encode(t, 7400))
	xyz := func(e [3]float64) fbxMat4 {
		return fbxAxisRot(2, e[2]).mul(fbxAxisRot(1, e[1])).mul(fbxAxisRot(0, e[0]))
	}
	inv := func(e [3]float64) fbxMat4 {
		return fbxAxisRot(0, -e[0]).mul(fbxAxisRot(1, -e[1])).mul(fbxAxisRot(2, -e[2]))
	}
	neg := func(v [3]float64) [3]float64 { return [3]float64{-v[0], -v[1], -v[2]} }
	r := fbxAxisRot(1, rot[1]).mul(fbxAxisRot(0, rot[0])).mul(fbxAxisRot(2, rot[2]))
	want := fbxTranslate(tr).mul(fbxTranslate(roff)).mul(fbxTranslate(rpiv)).mul(xyz(pre)).mul(r).mul(inv(post)).mul(fbxTranslate(neg(rpiv))).
		mul(fbxTranslate(soff)).mul(fbxTranslate(spiv)).mul(fbxScaling(scl)).mul(fbxTranslate(neg(spiv))).mul(fbxTranslate([3]float64{0, 1, 0}))
	got := findNode(b, "child").WorldMatrix()
	for row := range 3 {
		for col := range 4 {
			if math.Abs(float64(got.At(row, col))-want[row*4+col]) > 1e-5 {
				t.Fatalf("child world matrix\n%v\nwant (row-major)\n%v", got, want)
			}
		}
	}
}

func TestFBXCurveInterpolation(t *testing.T) {
	c := &fbxCurve{times: []float64{0, 1, 2, 3}, values: []float64{0, 10, 20, 0}, interp: []byte{'l', 'c', 'h', 'l'}, right: []float64{0, 0, 0, 0}, nextLeft: []float64{0, 0, 0, 0}}
	for _, tc := range []struct{ t, want float64 }{{-1, 0}, {0.5, 5}, {1.5, 10}, {2, 20}, {2.5, 10}, {9, 0}} {
		if got := c.eval(tc.t); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("eval(%v) = %v, want %v", tc.t, got, tc.want)
		}
	}
	times := fbxSampleTimes([]*fbxCurve{c}, 4)
	// Every key, every quarter second for the stepped and cubic keys, and one sample just before the stepped key's end.
	if len(times) != 14 || math.Abs(times[8]-(2-stepLead)) > 1e-12 {
		t.Errorf("sample times %v", times)
	}
}

func TestReadFBXSteppedClip(t *testing.T) {
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	m := d.model("hop", 0, nil)
	d.geometry(m, []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	stack := d.id()
	d.objects.add("AnimationStack", stack, fbxName("hop", "AnimStack"), "")
	lay := d.id()
	d.objects.add("AnimationLayer", lay, fbxName("Base", "AnimLayer"), "")
	d.conns.add("C", "OO", lay, stack)
	cn := d.id()
	d.objects.add("AnimationCurveNode", cn, fbxName("T", "AnimCurveNode"), "")
	d.conns.add("C", "OO", cn, lay)
	d.conns.add("C", "OP", cn, m, "Lcl Translation")
	cv := d.id()
	curve := d.objects.add("AnimationCurve", cv, fbxName("", "AnimCurve"), "")
	curve.add("KeyTime", []int64{0, fbxKTime})
	curve.add("KeyValueFloat", []float32{0, 1})
	curve.add("KeyAttrFlags", []int32{fbxInterpConstant})
	curve.add("KeyAttrDataFloat", []float32{0, 0, 0, 0})
	curve.add("KeyAttrRefCount", []int32{2})
	d.conns.add("C", "OP", cv, cn, "d|Y")
	_, anims, _ := readTestFBX(t, d.encode(t, 7400))
	if len(anims) != 1 || anims[0].Name != "hop" || len(anims[0].Channels) != 1 {
		t.Fatalf("clips %+v, want hop with a translation channel", anims)
	}
	a := anims[0]
	ys := map[float32]float32{}
	for i, tm := range a.Times {
		ys[tm] = a.Channels[0].Translations[i].Y
	}
	if ys[0] != 0 || ys[float32(1-stepLead)] != 0 || ys[0.5] != 0 || ys[1] != 1 {
		t.Errorf("heights by time %v, want 0 until the key at 1 s, then 1 m", ys)
	}
}

func TestReadFBXRefusesMalformedFiles(t *testing.T) {
	data, _, _, err := EncodeFBX(fbxSkinnedScene(t), nil, SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Every truncation fails cleanly, as does any single corrupted byte; none may panic.
	for n := 0; n < len(data)-200; n += 11 {
		if _, _, _, err := ReadFBX(data[:n], nil, ""); err == nil && n < len(data)/2 {
			t.Errorf("truncated to %d bytes: no error", n)
		}
	}
	rng := rand.New(rand.NewPCG(3, 4))
	for range 300 {
		bad := bytes.Clone(data)
		for range 1 + rng.IntN(4) {
			bad[27+rng.IntN(len(bad)-27)] = byte(rng.Uint32())
		}
		_, _, _, _ = ReadFBX(bad, nil, "")
	}
	ascii := []byte("; FBX 7.4.0 project file\nFBXHeaderExtension:  {\n}\n")
	if _, _, _, err := ReadFBX(ascii, nil, ""); !errors.Is(err, errFBXASCII) {
		t.Errorf("ASCII file: %v, want errFBXASCII", err)
	}
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	d.geometry(d.model("bad", 0, nil), []float64{0, 0, 0, 1, 0, 0}, []int32{0, 1, ^2})
	if _, _, _, err := ReadFBX(d.encode(t, 7400), nil, ""); err == nil || !strings.Contains(err.Error(), "control point 2") {
		t.Errorf("polygon past the control points: %v, want an error naming it", err)
	}
}

func FuzzDecodeFBXBinary(f *testing.F) {
	d := newFBXTestDoc(2, 1, 1, -1, 0, 1, 1)
	d.geometry(d.model("m", 0, nil), []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	for _, v := range []uint32{7400, 7500} {
		data, err := encodeFBXBinaryVersion([]*fbxNode{d.settings, d.objects, d.conns}, v)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add(append(bytes.Clone(fbxHeadMagic), 0x1c, 0x1d, 0, 0))
	f.Fuzz(func(t *testing.T, data []byte) {
		if _, _, err := decodeFBXBinary(data); err != nil {
			return
		}
		_, _, _, _ = ReadFBX(data, nil, "")
	})
}
