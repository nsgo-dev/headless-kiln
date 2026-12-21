package alembic

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// assertSameArchive compares a decoded archive with the one encoded: the texture coordinates within the float32 rounding of the V flip written and read back, everything else exactly.
func assertSameArchive(t *testing.T, got, want *Archive) {
	t.Helper()
	if got.Application != want.Application || got.Frames != want.Frames || got.FPS != want.FPS {
		t.Fatalf("archive %q %d frames at %g fps, want %q %d at %g", got.Application, got.Frames, got.FPS, want.Application, want.Frames, want.FPS)
	}
	if err := sameXforms("", got.Xforms, want.Xforms); err != nil {
		t.Fatal(err)
	}
}

func sameXforms(path string, got, want []*Xform) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: %d xforms, want %d", path, len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		p := path + "/" + w.Name
		switch {
		case g.Name != w.Name:
			return fmt.Errorf("%s: xform named %q", p, g.Name)
		case !reflect.DeepEqual(g.Matrices, w.Matrices):
			return fmt.Errorf("%s: matrices %v, want %v", p, g.Matrices, w.Matrices)
		case !reflect.DeepEqual(g.Params, w.Params):
			return fmt.Errorf("%s: params %+v, want %+v", p, g.Params, w.Params)
		case !reflect.DeepEqual(g.Curves, w.Curves):
			return fmt.Errorf("%s: curves %+v, want %+v", p, g.Curves, w.Curves)
		case len(g.Meshes) != len(w.Meshes):
			return fmt.Errorf("%s: %d meshes, want %d", p, len(g.Meshes), len(w.Meshes))
		}
		for j, wm := range w.Meshes {
			gm := g.Meshes[j]
			mp := p + "/" + wm.Name
			switch {
			case gm.Name != wm.Name:
				return fmt.Errorf("%s: mesh named %q", mp, gm.Name)
			case !slices.Equal(gm.Triangles, wm.Triangles):
				return fmt.Errorf("%s: triangles %v, want %v", mp, gm.Triangles, wm.Triangles)
			case !reflect.DeepEqual(gm.P, wm.P):
				return fmt.Errorf("%s: P %v, want %v", mp, gm.P, wm.P)
			case !reflect.DeepEqual(gm.N, wm.N):
				return fmt.Errorf("%s: N %v, want %v", mp, gm.N, wm.N)
			case len(gm.UV) != len(wm.UV):
				return fmt.Errorf("%s: %d texture coordinates, want %d", mp, len(gm.UV), len(wm.UV))
			}
			for v := range wm.UV {
				for k := range 2 {
					if d := math.Abs(float64(gm.UV[v][k] - wm.UV[v][k])); d > 6e-8 {
						return fmt.Errorf("%s: uv %d = %v, want %v", mp, v, gm.UV[v], wm.UV[v])
					}
				}
			}
		}
		if err := sameXforms(p, g.Xforms, w.Xforms); err != nil {
			return err
		}
	}
	return nil
}

func decodeEncoded(t *testing.T, a *Archive) (*Archive, *DecodeReport) {
	t.Helper()
	data, err := Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	got, rep, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return got, rep
}

// TestDecodeRoundTrip decodes what Encode writes back to the Archive it was given: the animated quad with its held samples, the groom's curves and params, and a nested Xform.
func TestDecodeRoundTrip(t *testing.T) {
	want := testArchive()
	want.Xforms[1].Xforms = []*Xform{{
		Name:     "child",
		Matrices: [][16]float64{{2, 0, 0, 0, 0, 2, 0, 0, 0, 0, 2, 0, -1, 0.5, 3, 1}},
		Meshes: []*PolyMesh{{
			Name:      "tri",
			Triangles: []uint32{0, 1, 2},
			P:         [][][3]float32{{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}},
		}},
	}}
	got, rep := decodeEncoded(t, want)
	assertSameArchive(t, got, want)
	if len(rep.Skipped) != 0 || rep.Polygons != 3 {
		t.Fatalf("report %+v", rep)
	}
	if len(rep.Times) != 5 || rep.Times[0] != 0 || math.Abs(rep.Times[4]-4.0/24) > 1e-15 {
		t.Fatalf("times %v", rep.Times)
	}
}

// TestDecodeStatic reads a one-frame archive with FPS 0, and an archive whose samples never change as one entry per property over its frames.
func TestDecodeStatic(t *testing.T) {
	quad := func() *PolyMesh {
		return &PolyMesh{
			Name:      "quadShape",
			Triangles: []uint32{0, 1, 3, 0, 3, 2},
			P:         [][][3]float32{{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}}},
			N:         [][][3]float32{{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}}},
			UV:        [][2]float32{{0, 1}, {1, 1}, {0, 0}, {1, 0}},
		}
	}
	for _, frames := range []int{1, 6} {
		want := &Archive{Application: "Kiln", Frames: frames, FPS: 30, Xforms: []*Xform{{Name: "quad", Matrices: [][16]float64{identity16()}, Meshes: []*PolyMesh{quad()}}}}
		got, rep := decodeEncoded(t, want)
		if frames == 1 {
			want.FPS = 0
		}
		assertSameArchive(t, got, want)
		if len(rep.Times) != max(frames, 1) && !(frames == 1 && rep.Times == nil) {
			t.Fatalf("%d frames: times %v", frames, rep.Times)
		}
	}
}

// rawArchive builds an archive as another tool's writer might, from raw objects, on a uniform sampling of 24 fps starting at 1/24.
func rawArchive(top ...*object) []byte {
	return encodeArchive(metaData{"_ai_Application": "Other"}, []timeSampling{{timePerCycle: 1, times: []float64{0}}, {timePerCycle: 1.0 / 24, times: []float64{1.0 / 24}}}, top)
}

func f64Bytes(vs ...float64) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
	}
	return b
}

func i32Bytes(vs ...int32) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return b
}

// opXform is an Xform object of the ops (encodings) with one channel sample per frame.
func opXform(name string, ops []byte, inherits bool, vals ...[]float64) *object {
	inh := byte(0)
	if inherits {
		inh = 1
	}
	v := &property{name: ".vals", kind: kindScalar, pod: podFloat64, extent: len(vals[0]), ts: 1}
	for _, s := range vals {
		v.samples = append(v.samples, f64Bytes(s...))
	}
	if len(vals) == 1 {
		v.ts = 0
	}
	return &object{
		name: name,
		meta: metaData{"schema": xformSchema},
		props: []*property{{name: ".xform", meta: metaData{"schema": xformSchema}, props: []*property{
			{name: ".inherits", kind: kindScalar, pod: podBool, extent: 1, samples: [][]byte{{inh}}},
			{name: ".ops", kind: kindScalar, pod: podUint8, extent: len(ops), samples: [][]byte{ops}},
			v,
		}}},
	}
}

func meshObject(schema, name string, props ...*property) *object {
	return &object{name: name, meta: metaData{"schema": schema}, props: []*property{{name: ".geom", meta: metaData{"schema": schema}, props: props}}}
}

func near(a, b [16]float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-12 {
			return false
		}
	}
	return true
}

// TestDecodeOtherWriters reads what other tools write: a translate, rotate and scale op stack, an animated op, an xform that does not inherit, a quad and a pentagon with indexed face-varying UVs and vertex normals, a mesh outside any Xform, a SubD, a camera and cubic curves.
func TestDecodeOtherWriters(t *testing.T) {
	// Translate (1, 2, 3), rotate 90 degrees about Y, scale 2: M = T·R·S.
	stack := opXform("stack", []byte{1 << 4, 2 << 4, 0 << 4}, true, []float64{1, 2, 3, 0, 1, 0, 90, 2, 2, 2})
	// A rotateZ op keyed over three frames.
	spin := opXform("spin", []byte{6 << 4}, true, []float64{0}, []float64{45}, []float64{90})
	// Translate (0, 5, 0) that ignores stack's transform.
	free := opXform("free", []byte{1 << 4}, false, []float64{0, 5, 0})

	// A quad 0 1 2 3 and a pentagon 1 4 5 6 2, both stored clockwise.
	var pos []byte
	for _, p := range [][3]float32{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {2, 0, 0}, {2.5, 1, 0}, {2, 2, 0}} {
		pos = f32s(pos, p[:]...)
	}
	moved := slices.Clone(pos)
	binary.LittleEndian.PutUint32(moved[32:], math.Float32bits(1))
	faceIdx := i32Bytes(3, 2, 1, 0, 2, 6, 5, 4, 1)
	counts := i32Bytes(4, 5)
	// Two UVs per face side of the shared edge 1-2 differ, so vertices 1 and 2 split.
	uvVals := f32s(nil, 0, 0, 1, 0, 1, 1, 0, 1, 0.5, 0.5)
	uvIdx := i32Bytes(3, 2, 1, 0, 4, 4, 4, 4, 4)
	normals := f32s(nil, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1)
	quads := meshObject(polyMeshSchema, "panelShape",
		&property{name: "P", kind: kindArray, pod: podFloat32, extent: 3, ts: 1, samples: [][]byte{pos, moved, moved}},
		&property{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{faceIdx}},
		&property{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{counts}},
		&property{name: "uv", meta: metaData{"geoScope": "fvr", "isGeomParam": "true"}, props: []*property{
			{name: ".vals", kind: kindArray, pod: podFloat32, extent: 2, samples: [][]byte{uvVals}},
			{name: ".indices", kind: kindArray, pod: podUint32, extent: 1, samples: [][]byte{uvIdx}},
		}},
		&property{name: "N", meta: metaData{"geoScope": "vtx"}, kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{normals}},
		&property{name: ".arbGeomParams", props: []*property{{name: "Cd", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{f32s(nil, 1, 0, 0)}}}},
	)
	tri := f32s(nil, 0, 0, 0, 0, 0, 1, 1, 0, 0)
	loose := meshObject(polyMeshSchema, "loose",
		&property{name: "P", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{tri}},
		&property{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(0, 1, 2)}},
		&property{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(3)}},
	)
	subd := meshObject(subDSchema, "cage",
		&property{name: "P", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{tri}},
		&property{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(0, 1, 2)}},
		&property{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(3)}},
	)
	camera := &object{name: "cam", meta: metaData{"schema": "AbcGeom_Camera_v1"}}
	hair := meshObject(curvesSchema, "hair",
		&property{name: "P", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{tri}},
		&property{name: "nVertices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(3)}},
		&property{name: "curveBasisAndType", kind: kindScalar, pod: podUint8, extent: 4, samples: [][]byte{{0, 0, 1, 3}}},
	)
	stack.children = []*object{quads, free}
	spin.children = []*object{subd, camera}
	camera.children = []*object{hair}
	data := rawArchive(stack, spin, loose)

	a, rep, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Application != "Other" || a.Frames != 3 || a.FPS != 24 {
		t.Fatalf("archive %q, %d frames at %g fps", a.Application, a.Frames, a.FPS)
	}
	if want := []float64{1.0 / 24, 2.0 / 24, 3.0 / 24}; len(rep.Times) != 3 || math.Abs(rep.Times[0]-want[0]) > 1e-15 || math.Abs(rep.Times[2]-want[2]) > 1e-15 {
		t.Fatalf("times %v, want %v", rep.Times, want)
	}
	if len(a.Xforms) != 3 || a.Xforms[0].Name != "stack" || a.Xforms[1].Name != "spin" || a.Xforms[2].Name != "loose" {
		t.Fatalf("top xforms %+v", a.Xforms)
	}
	// R(Y, 90) maps x to -z and z to x; with scale 2 and translation (1, 2, 3) the columns are (0, 0, -2), (0, 2, 0), (2, 0, 0).
	if m := a.Xforms[0].Matrices; len(m) != 1 || !near(m[0], [16]float64{0, 0, -2, 0, 0, 2, 0, 0, 2, 0, 0, 0, 1, 2, 3, 1}) {
		t.Fatalf("stack matrix %v", m)
	}
	if m := a.Xforms[1].Matrices; len(m) != 3 || !near(m[0], identity16()) || !near(m[2], [16]float64{0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}) {
		t.Fatalf("spin matrices %v", m)
	}
	// free's world translation is (0, 5, 0), so its local one undoes stack's.
	fr := a.Xforms[0].Xforms
	if len(fr) != 1 || fr[0].Name != "free" {
		t.Fatalf("stack children %+v", fr)
	}
	world := [16]float64(polymesh.Mat4(a.Xforms[0].Matrices[0]).Mul(polymesh.Mat4(fr[0].Matrices[0])))
	if want := [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 5, 0, 1}; !near(world, want) {
		t.Fatalf("free world %v", world)
	}
	if m := a.Xforms[2].Matrices; len(m) != 1 || m[0] != identity16() || len(a.Xforms[2].Meshes) != 1 {
		t.Fatalf("loose xform %+v", a.Xforms[2])
	}

	panel := a.Xforms[0].Meshes[0]
	// Vertices 2 and 1 split for the pentagon's UV, as vertices 7 and 8, and move with them.
	if len(panel.P) != 3 || len(panel.P[0]) != 9 || panel.P[1][2] != [3]float32{1, 1, 1} || panel.P[1][7] != panel.P[1][2] || panel.P[0][8] != panel.P[0][1] {
		t.Fatalf("panel P %v", panel.P)
	}
	// The quad 3 2 1 0 is counter-clockwise as 0 1 2 3: two triangles; the pentagon three, from its split corners.
	if len(panel.Triangles) != 15 || rep.Polygons != 4 {
		t.Fatalf("panel triangles %v, %d polygons", panel.Triangles, rep.Polygons)
	}
	for i := 0; i < 6; i += 3 {
		a, b, c := panel.P[0][panel.Triangles[i]], panel.P[0][panel.Triangles[i+1]], panel.P[0][panel.Triangles[i+2]]
		if cz := (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]); cz <= 0 {
			t.Fatalf("triangle %d winds clockwise seen from +Z", i/3)
		}
	}
	for _, v := range panel.Triangles[6:] {
		if v == 1 || v == 2 {
			t.Fatalf("the pentagon uses unsplit vertex %d: %v", v, panel.Triangles)
		}
	}
	// glTF V is down: the quad's corner 3 at (0, 1) reads (0, 0), and the pentagon's corners (0.5, 0.5).
	if panel.UV[3] != [2]float32{0, 0} || panel.UV[0] != [2]float32{0, 1} || panel.UV[7] != [2]float32{0.5, 0.5} || panel.UV[4] != [2]float32{0.5, 0.5} {
		t.Fatalf("panel uv %v", panel.UV)
	}
	if len(panel.N) != 1 || panel.N[0][8] != [3]float32{0, 0, 1} {
		t.Fatalf("panel N %v", panel.N)
	}
	if spinX := a.Xforms[1]; len(spinX.Meshes) != 1 || spinX.Meshes[0].Name != "cage" || len(spinX.Curves) != 0 {
		t.Fatalf("spin %+v", spinX)
	}
	kinds := map[string]bool{}
	for _, s := range rep.Skipped {
		kinds[s.Kind+" "+s.Target] = true
	}
	for _, k := range []string{"param /stack/panelShape Cd", "split /stack/panelShape", "inherits /stack/free", "subd /spin/cage", "object /spin/cam", "curves /spin/cam/hair", "xform /loose"} {
		if !kinds[k] {
			t.Errorf("report lacks %q: %+v", k, rep.Skipped)
		}
	}
}

// TestDecodeSampleTimes reads cyclic and acyclic samplings and refuses times that do not increase.
func TestDecodeSampleTimes(t *testing.T) {
	cyc, err := sampleTimes(TimeSampling{TimePerCycle: 1, Times: []float64{0, 0.25}}, 5)
	if err != nil || !slices.Equal(cyc, []float64{0, 0.25, 1, 1.25, 2}) {
		t.Fatalf("cyclic %v, %v", cyc, err)
	}
	acy, err := sampleTimes(TimeSampling{TimePerCycle: acyclicTimePerCycle, Times: []float64{0, 0.1, 0.5}}, 3)
	if err != nil || !slices.Equal(acy, []float64{0, 0.1, 0.5}) {
		t.Fatalf("acyclic %v, %v", acy, err)
	}
	for name, ts := range map[string]TimeSampling{
		"short acyclic": {TimePerCycle: acyclicTimePerCycle, Times: []float64{0, 1}},
		"zero cycle":    {TimePerCycle: 0, Times: []float64{0}},
		"decreasing":    {TimePerCycle: acyclicTimePerCycle, Times: []float64{0, 1, 0.5}},
		"no times":      {TimePerCycle: 1},
		"nan":           {TimePerCycle: math.NaN(), Times: []float64{0}},
	} {
		if _, err := sampleTimes(ts, 3); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestDecodeRejects fails cleanly on files Kiln cannot read: HDF5, changing topology, mismatched samplings, bad indices and unknown operations.
func TestDecodeRejects(t *testing.T) {
	tri := f32s(nil, 0, 0, 0, 0, 0, 1, 1, 0, 0)
	triMesh := func(edit func(ps []*property) []*property) *object {
		ps := []*property{
			{name: "P", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{tri}},
			{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(0, 1, 2)}},
			{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(3)}},
		}
		return meshObject(polyMeshSchema, "m", edit(ps)...)
	}
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"hdf5":      {[]byte("\x89HDF\r\n\x1a\n rest of the superblock"), "HDF5"},
		"not ogawa": {[]byte("not an alembic file at all"), "not an Ogawa"},
		"topology": {rawArchive(triMesh(func(ps []*property) []*property {
			ps[1].ts, ps[1].samples = 1, [][]byte{i32Bytes(0, 1, 2), i32Bytes(0, 2, 1)}
			ps[2].ts, ps[2].samples = 1, [][]byte{i32Bytes(3), i32Bytes(3)}
			return ps
		})), "topology"},
		"vertex count": {rawArchive(triMesh(func(ps []*property) []*property {
			ps[0].ts, ps[0].samples = 1, [][]byte{tri, tri[:24]}
			return ps
		})), "vertex count"},
		"index range": {rawArchive(triMesh(func(ps []*property) []*property {
			ps[1].samples = [][]byte{i32Bytes(0, 1, 7)}
			return ps
		})), "indexes vertex 7"},
		"counts": {rawArchive(triMesh(func(ps []*property) []*property {
			ps[2].samples = [][]byte{i32Bytes(4)}
			return ps
		})), "face counts"},
		"P type": {rawArchive(triMesh(func(ps []*property) []*property {
			ps[0].pod = podFloat64
			return ps
		})), "P is not"},
		"no P": {rawArchive(triMesh(func(ps []*property) []*property { return ps[1:] })), "has no P"},
		"samplings": {rawArchive(func() *object {
			x := opXform("x", []byte{1 << 4}, true, []float64{0, 0, 0}, []float64{1, 0, 0}, []float64{2, 0, 0})
			x.children = []*object{triMesh(func(ps []*property) []*property {
				ps[0].ts, ps[0].samples = 1, [][]byte{tri, f32s(nil, 0, 0, 0, 0, 0, 2, 1, 0, 0)}
				return ps
			})}
			return x
		}()), "share one sampling"},
		"operation": {rawArchive(opXform("x", []byte{9 << 4}, true, []float64{0})), "operation type 9"},
		"channels":  {rawArchive(opXform("x", []byte{1 << 4}, true, []float64{0, 0})), "channels"},
	} {
		_, _, err := Decode(tc.data)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want one about %q", name, err, tc.want)
		}
	}
}

// TestDecodeLoopingGroups refuses an archive whose object group names itself as its child rather than recursing forever.
func TestDecodeLoopingGroups(t *testing.T) {
	data, err := Encode(testArchive())
	if err != nil {
		t.Fatal(err)
	}
	// The root group's third child is the top object's group, whose second child is its first child object.
	rootPos := binary.LittleEndian.Uint64(data[8:])
	top := binary.LittleEndian.Uint64(data[rootPos+8+16:])
	loop := slices.Clone(data)
	binary.LittleEndian.PutUint64(loop[top+8+8:], top)
	if _, _, err := Decode(loop); err == nil || !strings.Contains(err.Error(), "more than the file holds") {
		t.Fatalf("a looping archive: error %v", err)
	}
}

// TestDecodeRates reads back the rates Encode writes as times per cycle exactly, those that are not whole numbers included.
func TestDecodeRates(t *testing.T) {
	for _, fps := range []float64{23.976, 29.97, 59.94, 119.88, 12.5, 24} {
		want := testArchive()
		want.FPS = fps
		got, _ := decodeEncoded(t, want)
		assertSameArchive(t, got, want)
	}
}

// TestDecodeBounded refuses a small file whose normals, few values over many corners and many samples, would expand past maxValues, lowered for the test, rather than allocating them.
func TestDecodeBounded(t *testing.T) {
	const tris, samples = 100, 50
	var idx []int32
	var counts []int32
	for range tris {
		idx = append(idx, 0, 1, 2)
		counts = append(counts, 3)
	}
	n := &property{name: "N", meta: metaData{"geoScope": string(ScopeVertex)}, kind: kindArray, pod: podFloat32, extent: 3, ts: 1}
	for s := range samples {
		n.samples = append(n.samples, f32s(nil, 0, 0, 1, 0, float32(s), 1, 1, 0, 1))
	}
	data := rawArchive(meshObject(polyMeshSchema, "m",
		&property{name: "P", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{f32s(nil, 0, 0, 0, 0, 0, 1, 1, 0, 0)}},
		&property{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(idx...)}},
		&property{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(counts...)}},
		n,
	))
	if _, _, err := Decode(data); err != nil {
		t.Fatal(err)
	}
	// The positions, then each sample's normal for each of 300 corners and per vertex.
	need := 9 + samples*(3*3*tris+9)
	defer func(n int) { maxValues = n }(maxValues)
	maxValues = need - 1
	if _, _, err := Decode(data); err == nil || !strings.Contains(err.Error(), "expands to more than") {
		t.Fatalf("%d values over a limit of %d: error %v", need, maxValues, err)
	}
	maxValues = need
	if _, _, err := Decode(data); err != nil {
		t.Fatalf("%d values within a limit of %d: %v", need, maxValues, err)
	}
}

// TestDecodeHugeFace fans a face of more than maxEarClip corners from its first corner, turned as Alembic winds it, rather than ear-clipping it in time cubic in its corners, so a small file with one huge face decodes at once.
func TestDecodeHugeFace(t *testing.T) {
	const n = 40000
	var p []byte
	idx := make([]int32, n)
	for i := range n {
		a := 2 * math.Pi * float64(i) / n
		p = f32s(p, float32(math.Cos(a)), float32(math.Sin(a)), 0)
		idx[i] = int32(i)
	}
	data := rawArchive(meshObject(polyMeshSchema, "m",
		&property{name: "P", kind: kindArray, pod: podFloat32, extent: 3, samples: [][]byte{p}},
		&property{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(idx...)}},
		&property{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, samples: [][]byte{i32Bytes(n)}},
	))
	a, _, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	var m *PolyMesh
	for _, x := range a.Xforms {
		if len(x.Meshes) == 1 {
			m = x.Meshes[0]
		}
	}
	if m == nil {
		t.Fatalf("no mesh in %+v", a.Xforms)
	}
	if len(m.Triangles) != 3*(n-2) {
		t.Fatalf("%d triangle corners, want %d", len(m.Triangles), 3*(n-2))
	}
	for k := 1; k+1 < n; k++ {
		got := m.Triangles[3*(k-1) : 3*k]
		if got[0] != 0 || got[1] != uint32(k+1) || got[2] != uint32(k) {
			t.Fatalf("triangle %d is %v, want 0 %d %d", k-1, got, k+1, k)
		}
	}
}

// TestDecodeCorrupted decodes every truncation of a written archive and of Blender's, and each with every byte changed, which must fail with an error or decode, never panic.
func TestDecodeCorrupted(t *testing.T) {
	kiln, err := Encode(testArchive())
	if err != nil {
		t.Fatal(err)
	}
	blender, err := os.ReadFile(filepath.Join("testdata", "blender.abc"))
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{kiln, blender} {
		for n := range len(data) {
			if _, _, err := Decode(data[:n]); err == nil {
				t.Fatalf("a truncation to %d of %d bytes decoded", n, len(data))
			}
		}
		for i := range data {
			for _, x := range []byte{0x01, 0x80, 0xff} {
				bad := slices.Clone(data)
				bad[i] ^= x
				_, _, _ = Decode(bad)
			}
		}
	}
}

func FuzzDecode(f *testing.F) {
	data, err := Encode(testArchive())
	if err != nil {
		f.Fatal(err)
	}
	blender, err := os.ReadFile(filepath.Join("testdata", "blender.abc"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add(data[:len(data)/2])
	f.Add(blender)
	f.Fuzz(func(t *testing.T, b []byte) {
		a, _, err := Decode(b)
		if err == nil && a == nil {
			t.Fatal("no archive and no error")
		}
	})
}

// TestDecodeBlender reads testdata/blender.abc, written by Blender 5.2's exporter (Alembic 1.8.3): an empty "rig" turned 0.5 rad and rising from 0 to 2 m over frames 1 to 3 at 24 fps, and under it a unit cube 1 m along X whose shape key doubles its height, with quads, indexed face-varying UVs and face-varying normals.
func TestDecodeBlender(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "blender.abc"))
	if err != nil {
		t.Fatal(err)
	}
	a, rep, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Application != "Blender" || a.Frames != 3 || a.FPS != 24 || len(rep.Times) != 3 || math.Abs(rep.Times[0]-1.0/24) > 1e-15 || rep.Polygons != 6 {
		t.Fatalf("archive %q, %d frames at %g fps, times %v, %d polygons", a.Application, a.Frames, a.FPS, rep.Times, rep.Polygons)
	}
	if len(a.Xforms) != 1 || a.Xforms[0].Name != "rig" || len(a.Xforms[0].Xforms) != 1 {
		t.Fatalf("xforms %+v", a.Xforms)
	}
	rig := a.Xforms[0]
	for f, y := range []float64{0, 1, 2} {
		if m := rig.Matrices[f]; math.Abs(m[13]-y) > 1e-6 || math.Abs(m[0]-math.Cos(0.5)) > 1e-6 {
			t.Fatalf("rig frame %d matrix %v, want turned 0.5 rad about Y at height %g", f, m, y)
		}
	}
	box := rig.Xforms[0]
	if box.Name != "box" || len(box.Matrices) != 1 || box.Matrices[0][12] != 1 || len(box.Meshes) != 1 {
		t.Fatalf("box %+v", box)
	}
	cube := box.Meshes[0]
	// Six quads in twelve triangles; flat normals split each corner into a vertex of its own.
	if cube.Name != "Cube" || len(cube.Triangles) != 36 || len(cube.P) != 3 || len(cube.P[0]) != 24 || len(cube.N) != 1 || len(cube.UV) != 24 {
		t.Fatalf("cube: %d triangle indices, %d frames of %d points, %d normal sets, %d UVs", len(cube.Triangles), len(cube.P), len(cube.P[0]), len(cube.N), len(cube.UV))
	}
	for f, h := range []float32{1, 2} {
		lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
		for _, p := range cube.P[2*f] {
			lo, hi = min(lo, p[1]), max(hi, p[1])
		}
		if hi-lo != h {
			t.Fatalf("frame %d: cube %g high, want %g", 2*f, hi-lo, h)
		}
	}
	// Every triangle winds counter-clockwise seen from outside, along its corners' normals.
	for i := 0; i < len(cube.Triangles); i += 3 {
		p := [3][3]float32{cube.P[0][cube.Triangles[i]], cube.P[0][cube.Triangles[i+1]], cube.P[0][cube.Triangles[i+2]]}
		u := [3]float32{p[1][0] - p[0][0], p[1][1] - p[0][1], p[1][2] - p[0][2]}
		v := [3]float32{p[2][0] - p[0][0], p[2][1] - p[0][1], p[2][2] - p[0][2]}
		n := [3]float32{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		center := [3]float32{(p[0][0] + p[1][0] + p[2][0]) / 3, (p[0][1] + p[1][1] + p[2][1]) / 3, (p[0][2] + p[1][2] + p[2][2]) / 3}
		vn := cube.N[0][cube.Triangles[i]]
		if n[0]*center[0]+n[1]*center[1]+n[2]*center[2] <= 0 || n[0]*vn[0]+n[1]*vn[1]+n[2]*vn[2] <= 0 {
			t.Fatalf("triangle %d winds inwards: %v, normal %v", i/3, p, vn)
		}
	}
	for _, uv := range cube.UV {
		if uv[0] < 0 || uv[0] > 1 || uv[1] < 0 || uv[1] > 1 {
			t.Fatalf("uv %v outside the unit square", uv)
		}
	}
}
