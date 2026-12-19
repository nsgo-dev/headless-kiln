package alembic

import (
	"bytes"
	"slices"
	"testing"
)

func testArchive() *Archive {
	still := [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}}
	moved := [][3]float32{{0, 0, 1}, {1, 0, 1}, {0, 1, 1}, {1, 1, 1}}
	ident := [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	shifted := ident
	shifted[13] = 2
	return &Archive{
		Application: "Kiln",
		Frames:      5,
		FPS:         24,
		Xforms: []*Xform{
			{
				Name:     "quad",
				Matrices: [][16]float64{ident, ident, shifted, shifted, shifted},
				Meshes: []*PolyMesh{{
					Name:      "quadShape",
					Triangles: []uint32{0, 1, 3, 0, 3, 2},
					// Unchanged for two frames, then moved and held: the writer stores sample 0, the change at 2 and nothing for 3 and 4.
					P:  [][][3]float32{still, still, moved, moved, moved},
					N:  [][][3]float32{{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}}},
					UV: [][2]float32{{0, 1}, {1, 1}, {0, 0}, {1, 0.25}},
				}},
			},
			{
				Name:     "groom",
				Matrices: [][16]float64{ident},
				Params:   []Param{{Name: "groom_version_major", Scope: ScopeConstant, Int16: []int16{1}}},
				Curves: []*Curves{{
					Name:   "strands",
					Counts: []int32{2, 3},
					P:      [][3]float32{{0, 0, 0}, {0, 1, 0}, {1, 0, 0}, {1, 1, 0}, {1, 2, 0}},
					Widths: []float32{0.1, 0.05, 0.1, 0.07, 0.01},
					Params: []Param{
						{Name: "groom_guide", Scope: ScopeConstant, Int32: []int32{0}},
						{Name: "groom_root_uv", Scope: ScopeUniform, V2f: [][2]float32{{0.25, 0.5}, {0.75, 0.5}}},
					},
				}},
			},
		},
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	data, err := Encode(testArchive())
	if err != nil {
		t.Fatal(err)
	}
	a, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Meta["_ai_Application"] != "Kiln" || len(a.TimeSamplings) != 2 {
		t.Fatalf("archive meta %v, %d time samplings", a.Meta, len(a.TimeSamplings))
	}
	if ts := a.TimeSamplings[1]; ts.TimePerCycle != 1.0/24 || !slices.Equal(ts.Times, []float64{0}) || ts.MaxSamples != 5 {
		t.Fatalf("time sampling %+v", ts)
	}
	quad := a.Top.Find("quad")
	if quad == nil || quad.Meta["schemaObjTitle"] != "AbcGeom_Xform_v3:.xform" {
		t.Fatalf("quad xform: %+v", quad)
	}
	x := quad.Prop(".xform")
	vals := x.Prop(".vals")
	if vals.NumSamples != 5 || vals.Extent != 16 || vals.TimeSampling != 1 {
		t.Fatalf(".vals %+v", vals)
	}
	if m, _ := vals.Float64s(4); m[13] != 2 {
		t.Fatalf(".vals sample 4 = %v", m)
	}
	if ch, _ := x.Prop(".animChans").Int32s(0); !slices.Equal(ch, []int32{13}) {
		t.Fatalf(".animChans = %v", ch)
	}
	if x.Prop("isNotConstantIdentity") == nil || !x.Prop(".ops").Constant() {
		t.Fatal("xform flags")
	}

	mesh := quad.Child("quadShape")
	if mesh == nil || mesh.Meta["schema"] != "AbcGeom_PolyMesh_v1" || mesh.Meta["schemaBaseType"] != "AbcGeom_GeomBase_v1" {
		t.Fatalf("mesh: %+v", mesh)
	}
	g := mesh.Prop(".geom")
	p := g.Prop("P")
	if p.NumSamples != 5 || p.FirstChanged != 2 || p.LastChanged != 2 || p.Meta["interpretation"] != "point" {
		t.Fatalf("P %+v", p)
	}
	for f, z := range []float32{0, 0, 1, 1, 1} {
		v, err := p.Float32s(f)
		if err != nil || len(v) != 12 || v[2] != z || v[11] != z {
			t.Fatalf("P sample %d = %v, %v", f, v, err)
		}
	}
	if idx, _ := g.Prop(".faceIndices").Int32s(0); !slices.Equal(idx, []int32{0, 3, 1, 0, 2, 3}) {
		t.Fatalf(".faceIndices = %v, want clockwise", idx)
	}
	if fc := g.Prop(".faceCounts"); !fc.Constant() || fc.NumSamples != 5 {
		t.Fatalf(".faceCounts %+v", fc)
	}
	uv := g.Prop("uv")
	if uv.Meta["geoScope"] != "fvr" || uv.Meta["interpretation"] != "vector" || uv.Meta["podName"] != "float32_t" {
		t.Fatalf("uv meta %v", uv.Meta)
	}
	// Corner order 0, 3, 1: the V of vertex 3 (0.25 in glTF) reads 0.75.
	if v, _ := uv.Float32s(0); !slices.Equal(v[:6], []float32{0, 0, 1, 0.75, 1, 0}) {
		t.Fatalf("uv = %v", v)
	}
	if n := g.Prop("N"); n.Meta["interpretation"] != "normal" || !n.Constant() {
		t.Fatalf("N %+v", n)
	}
	if b, _ := g.Prop(".selfBnds").Float64s(2); !slices.Equal(b, []float64{0, 0, 1, 1, 1, 1}) {
		t.Fatalf(".selfBnds = %v", b)
	}

	groom := a.Top.Child("groom")
	if groom.Prop(".xform").Prop("isNotConstantIdentity") != nil || groom.Prop(".xform").Prop(".animChans") != nil {
		t.Fatal("an identity xform carries non-identity flags")
	}
	if v, _ := groom.Prop(".xform").Prop(".arbGeomParams").Prop("groom_version_major").Sample(0); !bytes.Equal(v, []byte{1, 0}) {
		t.Fatalf("groom_version_major = %v", v)
	}
	cg := groom.Child("strands").Prop(".geom")
	if c, _ := cg.Prop("nVertices").Int32s(0); !slices.Equal(c, []int32{2, 3}) {
		t.Fatalf("nVertices = %v", c)
	}
	if bt, _ := cg.Prop("curveBasisAndType").Sample(0); !bytes.Equal(bt, []byte{1, 0, 0, 0}) {
		t.Fatalf("curveBasisAndType = %v", bt)
	}
	if w, _ := cg.Prop("width").Float32s(0); !slices.Equal(w, []float32{0.1, 0.05, 0.1, 0.07, 0.01}) {
		t.Fatalf("width = %v", w)
	}
	ruv := cg.Prop(".arbGeomParams").Prop("groom_root_uv")
	if ruv.Meta["geoScope"] != "uni" || ruv.Extent != 2 {
		t.Fatalf("groom_root_uv %+v", ruv)
	}
}

func TestEncodeDeterministic(t *testing.T) {
	a, err := Encode(testArchive())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(testArchive())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two encodes of one archive differ")
	}
}

func TestEncodeRejects(t *testing.T) {
	for name, edit := range map[string]func(*Archive){
		"slash name":   func(a *Archive) { a.Xforms[0].Name = "a/b" },
		"duplicate":    func(a *Archive) { a.Xforms[1].Name = "quad" },
		"sample count": func(a *Archive) { a.Xforms[0].Meshes[0].P = a.Xforms[0].Meshes[0].P[:2] },
		"index range":  func(a *Archive) { a.Xforms[0].Meshes[0].Triangles[0] = 9 },
		"curve widths": func(a *Archive) { a.Xforms[1].Curves[0].Widths = nil },
		"no frames":    func(a *Archive) { a.Frames = 0 },
	} {
		a := testArchive()
		edit(a)
		if _, err := Encode(a); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
