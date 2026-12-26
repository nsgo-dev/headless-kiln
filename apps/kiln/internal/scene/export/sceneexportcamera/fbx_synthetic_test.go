package sceneexportcamera

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbximport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fbxTestDoc builds a small FBX document record by record, for files Kiln's exporter never writes: other axes and units, n-gons, indexed layers and pivots.
type fbxTestDoc struct {
	settings       *scenefbx.FbxNode
	objects, conns *scenefbx.FbxNode
	next           int64
}

// newFBXTestDoc starts a document whose GlobalSettings name up, front and coord axes with their signs, and unit centimetres per unit.
func newFBXTestDoc(up, upSign, front, frontSign, coord, coordSign int32, unit float64) *fbxTestDoc {
	d := &fbxTestDoc{settings: &scenefbx.FbxNode{Name: "GlobalSettings"}, objects: &scenefbx.FbxNode{Name: "Objects"}, conns: &scenefbx.FbxNode{Name: "Connections"}, next: 100}
	p := scenefbx.NewProps70(d.settings)
	p.Int("UpAxis", up)
	p.Int("UpAxisSign", upSign)
	p.Int("FrontAxis", front)
	p.Int("FrontAxisSign", frontSign)
	p.Int("CoordAxis", coord)
	p.Int("CoordAxisSign", coordSign)
	p.Double("UnitScaleFactor", unit)
	return d
}

func (d *fbxTestDoc) Id() int64 { d.next++; return d.next }

// model adds a Model under parent (0 for the root), set filling its Properties70.
func (d *fbxTestDoc) model(name string, parent int64, set func(p scenefbx.FbxProps70)) int64 {
	id := d.Id()
	m := d.objects.Add("Model", id, scenefbx.FbxName(name, "Model"), "Mesh")
	p := scenefbx.NewProps70(m)
	if set != nil {
		set(p)
	}
	d.conns.Add("C", "OO", id, parent)
	return id
}

// geometry adds a Mesh Geometry on model with control points verts and polygons pvi (the last corner of each negated and less one).
func (d *fbxTestDoc) geometry(model int64, verts []float64, pvi []int32) *scenefbx.FbxNode {
	id := d.Id()
	g := d.objects.Add("Geometry", id, scenefbx.FbxName("geo", "Geometry"), "Mesh")
	g.Add("Vertices", verts)
	g.Add("PolygonVertexIndex", pvi)
	d.conns.Add("C", "OO", id, model)
	return g
}

// layer adds a layer element of kind to geometry g.
func layer(g *scenefbx.FbxNode, kind, mapping, ref, dataName string, data any, indexName string, index []int32) {
	e := g.Add(kind, int32(len(g.All(kind))))
	e.Add("MappingInformationType", mapping)
	e.Add("ReferenceInformationType", ref)
	e.Add(dataName, data)
	if indexName != "" {
		e.Add(indexName, index)
	}
}

// material adds a Phong material with diffuse colour to model.
func (d *fbxTestDoc) Material(model int64, name string, diffuse [3]float64) {
	id := d.Id()
	m := d.objects.Add("Material", id, scenefbx.FbxName(name, "Material"), "")
	m.Add("ShadingModel", "phong")
	scenefbx.NewProps70(m).Color("DiffuseColor", diffuse)
	d.conns.Add("C", "OO", id, model)
}

func (d *fbxTestDoc) Encode(t *testing.T, version uint32) []byte {
	t.Helper()
	data, err := scenefbx.EncodeFBXBinaryVersion([]*scenefbx.FbxNode{d.settings, d.objects, d.conns}, version)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readTestFBX(t *testing.T, data []byte) (*scenemodel.Built, []scenemodel.GLBAnimation, scenefbx.FBXReport) {
	t.Helper()
	b, anims, rep, err := scenefbx.ReadFBX(data, nil, "")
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
	m := d.model("box", 0, func(p scenefbx.FbxProps70) {
		p.Lcl("Lcl Translation", [3]float64{10, 20, 30})
		p.Lcl("Lcl Rotation", [3]float64{0, 0, 90})
	})
	d.geometry(m, []float64{0, 0, 0, 100, 0, 0, 0, 0, 100}, []int32{0, 1, ^2})
	b, _, rep := readTestFBX(t, d.Encode(t, 7400))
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
	b, _, rep := readTestFBX(t, d.Encode(t, 7400))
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
	b, _, rep := readTestFBX(t, d.Encode(t, 7400))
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
	d.Material(m, "red", [3]float64{1, 0, 0})
	d.Material(m, "blue", [3]float64{0, 0, 1})
	return d
}

func TestReadFBXIndexedLayers(t *testing.T) {
	read := func(indexed bool) *scenemodel.Built {
		b, _, _ := readTestFBX(t, quadDoc(indexed).Encode(t, 7400))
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
		defer func(v int) { scenefbx.FbxCompressAbove = v }(scenefbx.FbxCompressAbove)
		scenefbx.FbxCompressAbove = above
		data, _, _, err := EncodeFBX(b, []scenemodel.GLBAnimation{clip}, sceneexportsolid.SolidOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	plain := encode(1 << 30)
	packed := encode(0)
	// The same records with 7.5's 64-bit headers.
	roots, _, err := scenefbx.DecodeFBXBinary(packed)
	if err != nil {
		t.Fatal(err)
	}
	wide, err := scenefbx.EncodeFBXBinaryVersion(roots, 7500)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(plain, packed) || len(packed) >= len(plain) {
		t.Fatalf("compressed file of %d bytes, uncompressed %d: want the arrays compressed", len(packed), len(plain))
	}
	ref, _, err := scenefbximport.ConvertFBX(plain, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"compressed": packed, "7.5": wide} {
		got, rep, err := scenefbximport.ConvertFBX(data, nil, "")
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

func (a fbxMat4) Mul(b fbxMat4) fbxMat4 {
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
	parent := d.model("parent", 0, func(p scenefbx.FbxProps70) {
		p.Lcl("Lcl Translation", tr)
		p.Lcl("Lcl Rotation", rot)
		p.Lcl("Lcl Scaling", scl)
		p.Bool("RotationActive", true)
		p.Enum("RotationOrder", 4) // ZXY: Z turns first.
		p.Vector3("PreRotation", pre)
		p.Vector3("PostRotation", post)
		p.Vector3("RotationOffset", roff)
		p.Vector3("RotationPivot", rpiv)
		p.Vector3("ScalingOffset", soff)
		p.Vector3("ScalingPivot", spiv)
	})
	child := d.model("child", parent, func(p scenefbx.FbxProps70) { p.Lcl("Lcl Translation", [3]float64{0, 1, 0}) })
	d.geometry(child, []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	b, _, _ := readTestFBX(t, d.Encode(t, 7400))
	xyz := func(e [3]float64) fbxMat4 {
		return fbxAxisRot(2, e[2]).Mul(fbxAxisRot(1, e[1])).Mul(fbxAxisRot(0, e[0]))
	}
	inv := func(e [3]float64) fbxMat4 {
		return fbxAxisRot(0, -e[0]).Mul(fbxAxisRot(1, -e[1])).Mul(fbxAxisRot(2, -e[2]))
	}
	neg := func(v [3]float64) [3]float64 { return [3]float64{-v[0], -v[1], -v[2]} }
	r := fbxAxisRot(1, rot[1]).Mul(fbxAxisRot(0, rot[0])).Mul(fbxAxisRot(2, rot[2]))
	want := fbxTranslate(tr).Mul(fbxTranslate(roff)).Mul(fbxTranslate(rpiv)).Mul(xyz(pre)).Mul(r).Mul(inv(post)).Mul(fbxTranslate(neg(rpiv))).
		Mul(fbxTranslate(soff)).Mul(fbxTranslate(spiv)).Mul(fbxScaling(scl)).Mul(fbxTranslate(neg(spiv))).Mul(fbxTranslate([3]float64{0, 1, 0}))
	got := findNode(b, "child").WorldMatrix()
	for row := range 3 {
		for col := range 4 {
			if math.Abs(float64(got.At(row, col))-want[row*4+col]) > 1e-5 {
				t.Fatalf("child world matrix\n%v\nwant (row-major)\n%v", got, want)
			}
		}
	}
}

func TestReadFBXSteppedClip(t *testing.T) {
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	m := d.model("hop", 0, nil)
	d.geometry(m, []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	stack := d.Id()
	d.objects.Add("AnimationStack", stack, scenefbx.FbxName("hop", "AnimStack"), "")
	lay := d.Id()
	d.objects.Add("AnimationLayer", lay, scenefbx.FbxName("Base", "AnimLayer"), "")
	d.conns.Add("C", "OO", lay, stack)
	cn := d.Id()
	d.objects.Add("AnimationCurveNode", cn, scenefbx.FbxName("T", "AnimCurveNode"), "")
	d.conns.Add("C", "OO", cn, lay)
	d.conns.Add("C", "OP", cn, m, "Lcl Translation")
	cv := d.Id()
	curve := d.objects.Add("AnimationCurve", cv, scenefbx.FbxName("", "AnimCurve"), "")
	curve.Add("KeyTime", []int64{0, scenefbx.FbxKTime})
	curve.Add("KeyValueFloat", []float32{0, 1})
	curve.Add("KeyAttrFlags", []int32{scenefbx.FbxInterpConstant})
	curve.Add("KeyAttrDataFloat", []float32{0, 0, 0, 0})
	curve.Add("KeyAttrRefCount", []int32{2})
	d.conns.Add("C", "OP", cv, cn, "d|Y")
	_, anims, _ := readTestFBX(t, d.Encode(t, 7400))
	if len(anims) != 1 || anims[0].Name != "hop" || len(anims[0].Channels) != 1 {
		t.Fatalf("clips %+v, want hop with a translation channel", anims)
	}
	a := anims[0]
	ys := map[float32]float32{}
	for i, tm := range a.Times {
		ys[tm] = a.Channels[0].Translations[i].Y
	}
	if ys[0] != 0 || ys[float32(1-scenefbx.StepLead)] != 0 || ys[0.5] != 0 || ys[1] != 1 {
		t.Errorf("heights by time %v, want 0 until the key at 1 s, then 1 m", ys)
	}
}

func TestReadFBXRefusesMalformedFiles(t *testing.T) {
	data, _, _, err := EncodeFBX(fbxSkinnedScene(t), nil, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Every truncation fails cleanly, as does any single corrupted byte; none may panic.
	for n := 0; n < len(data)-200; n += 11 {
		if _, _, _, err := scenefbx.ReadFBX(data[:n], nil, ""); err == nil && n < len(data)/2 {
			t.Errorf("truncated to %d bytes: no error", n)
		}
	}
	rng := rand.New(rand.NewPCG(3, 4))
	for range 300 {
		bad := bytes.Clone(data)
		for range 1 + rng.IntN(4) {
			bad[27+rng.IntN(len(bad)-27)] = byte(rng.Uint32())
		}
		_, _, _, _ = scenefbx.ReadFBX(bad, nil, "")
	}
	ascii := []byte("; FBX 7.4.0 project file\nFBXHeaderExtension:  {\n}\n")
	if _, _, _, err := scenefbx.ReadFBX(ascii, nil, ""); !errors.Is(err, scenefbx.ErrFBXASCII) {
		t.Errorf("ASCII file: %v, want errFBXASCII", err)
	}
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	d.geometry(d.model("bad", 0, nil), []float64{0, 0, 0, 1, 0, 0}, []int32{0, 1, ^2})
	if _, _, _, err := scenefbx.ReadFBX(d.Encode(t, 7400), nil, ""); err == nil || !strings.Contains(err.Error(), "control point 2") {
		t.Errorf("polygon past the control points: %v, want an error naming it", err)
	}
}

func FuzzDecodeFBXBinary(f *testing.F) {
	d := newFBXTestDoc(2, 1, 1, -1, 0, 1, 1)
	d.geometry(d.model("m", 0, nil), []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int32{0, 1, ^2})
	for _, v := range []uint32{7400, 7500} {
		data, err := scenefbx.EncodeFBXBinaryVersion([]*scenefbx.FbxNode{d.settings, d.objects, d.conns}, v)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add(append(bytes.Clone(scenefbx.FbxHeadMagic), 0x1c, 0x1d, 0, 0))
	f.Fuzz(func(t *testing.T, data []byte) {
		if _, _, err := scenefbx.DecodeFBXBinary(data); err != nil {
			return
		}
		_, _, _, _ = scenefbx.ReadFBX(data, nil, "")
	})
}

// Of three UV sets a mesh keeps the two its material's maps name, each read through its texture's transform.
func TestReadFBXTextureUVSets(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	d := newFBXTestDoc(1, 1, 2, 1, 0, 1, 100)
	m := d.model("quad", 0, nil)
	g := d.geometry(m, []float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0}, []int32{0, 1, 2, ^3})
	for i, name := range []string{"a", "b", "c"} {
		k := float64(i + 1)
		layer(g, "LayerElementUV", "ByPolygonVertex", "Direct", "UV", []float64{0, 0, k, 0, k, k, 0, k}, "", nil)
		g.All("LayerElementUV")[i].Add("Name", name)
	}
	d.Material(m, "skin", [3]float64{1, 1, 1})
	mat := d.next
	for slot, set := range map[string]string{"DiffuseColor": "c", "NormalMap": "b"} {
		tex, vid := d.Id(), d.Id()
		p := scenefbx.NewProps70(d.objects.Add("Texture", tex, scenefbx.FbxName(slot, "Texture"), ""))
		p.Str("UVSet", set)
		if set == "c" {
			p.Set("Translation", "Vector", "", "A", 0.5, 0.25, 0.0)
			p.Set("Rotation", "Vector", "", "A", 0.0, 0.0, 90.0)
			p.Set("Scaling", "Vector", "", "A", 2.0, 3.0, 1.0)
		}
		d.objects.Add("Video", vid, scenefbx.FbxName(slot, "Video"), "Clip").Add("Content", img.Bytes())
		d.conns.Add("C", "OO", vid, tex)
		d.conns.Add("C", "OP", tex, mat, slot)
	}
	b, _, rep := readTestFBX(t, d.Encode(t, 7400))
	if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "uv_set" || !strings.Contains(rep.Dropped[0].Detail, `"b" and "c" are kept`) {
		t.Errorf("reported %+v", rep.Dropped)
	}
	p := &b.Drawables[0].Parts[0]
	if base, norm := sceneuvsets.Resolve(&p.Material, sceneuvsets.BaseColor), sceneuvsets.Resolve(&p.Material, sceneuvsets.Normal); base.UVSet != 1 || norm.UVSet != 0 || !norm.Transform.IsIdentity() {
		t.Errorf("base colour at %+v, normal map at %+v", base, norm)
	}
	for v, pos := range p.Mesh.Positions {
		// Scaled, turned a quarter counter-clockwise and moved, with V up.
		want := math3d.Vec2{X: -9*pos.Y + 0.5, Y: 1 - (6*pos.X + 0.25)}
		if got := sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.BaseColor)[v]; got.Sub(want).Len() > 1e-5 {
			t.Errorf("vertex %v reads the base colour at %v, want %v", pos, got, want)
		}
		if got, want := sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.Normal)[v], (math3d.Vec2{X: 2 * pos.X, Y: 1 - 2*pos.Y}); got.Sub(want).Len() > 1e-5 {
			t.Errorf("vertex %v reads the normal map at %v, want %v", pos, got, want)
		}
	}
}
