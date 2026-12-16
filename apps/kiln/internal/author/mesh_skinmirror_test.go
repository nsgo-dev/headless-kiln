package author

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

// mirrorTestJoints covers each side-marker convention MirrorJointPartners pairs, and Head and Hips on the centre line.
var mirrorTestJoints = []string{"Hips", "Spine", "UpperArm.L", "UpperArm.R", "Hand_l", "Hand_r", "LeftFoot", "RightFoot", "Head"}

type mirrorTestMesh struct {
	pos       [][3]float32
	idx       []uint16
	joints    [][4]uint16
	weights   [][4]float32
	weightsCT int // 0 is FLOAT
}

// mirrorTestCharacter is a symmetric procedural body sheet, 9 columns across x in [-1, 1] by 5 rows, with hand-painted weights that ignore the symmetry: the +x side on Spine, UpperArm.L, Hand_l and LeftFoot, the -x side on whatever, and an asymmetric centre column.
func mirrorTestCharacter() mirrorTestMesh {
	var m mirrorTestMesh
	const cols, rows = 9, 5
	hash := func(i int) float32 { return float32((i*7919)%97+3) / 100 }
	for r := range rows {
		for c := range cols {
			x := float32(c-4) * 0.25
			y := float32(r) * 0.25
			m.pos = append(m.pos, [3]float32{x, y, 0.1 * y * y})
			i := len(m.pos)
			switch {
			case x > 0:
				a, b, cc, d := hash(i), hash(i+1), hash(i+2), hash(i+3)
				s := a + b + cc + d
				m.joints = append(m.joints, [4]uint16{1, 2, 4, 6})
				m.weights = append(m.weights, [4]float32{a / s, b / s, cc / s, d / s})
			case x < 0:
				m.joints = append(m.joints, [4]uint16{0, 8, 2, 0})
				m.weights = append(m.weights, [4]float32{0.5, 0.3, 0.2, 0})
			case r%2 == 0:
				m.joints = append(m.joints, [4]uint16{1, 2, 0, 0})
				m.weights = append(m.weights, [4]float32{0.7, 0.3, 0, 0})
			default:
				m.joints = append(m.joints, [4]uint16{8, 0, 0, 0})
				m.weights = append(m.weights, [4]float32{0.6, 0.4, 0, 0})
			}
		}
	}
	for r := range rows - 1 {
		for c := range cols - 1 {
			a := uint16(r*cols + c)
			m.idx = append(m.idx, a, a+1, a+cols, a+1, a+cols+1, a+cols)
		}
	}
	return m
}

func mirrorTestGLB(t *testing.T, m mirrorTestMesh) []byte {
	t.Helper()
	var bin bytes.Buffer
	var views, accs []map[string]any
	add := func(data any, ct int, typ string, count int, normalized bool) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		if err := binary.Write(&bin, binary.LittleEndian, data); err != nil {
			t.Fatal(err)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": bin.Len() - off})
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": ct, "count": count, "type": typ}
		if normalized {
			acc["normalized"] = true
		}
		accs = append(accs, acc)
		return len(accs) - 1
	}
	n := len(m.pos)
	posAcc := add(m.pos, mskfCompFloat, "VEC3", n, false)
	idxAcc := add(m.idx, mskfCompUShort, "SCALAR", len(m.idx), false)
	jAcc := add(m.joints, mskfCompUShort, "VEC4", n, false)
	var wAcc int
	if m.weightsCT == mskfCompUByte {
		q := make([][4]uint8, n)
		for v, w := range m.weights {
			for k := range 4 {
				q[v][k] = uint8(math.Round(float64(w[k]) * 255))
			}
		}
		wAcc = add(q, mskfCompUByte, "VEC4", n, true)
	} else {
		wAcc = add(m.weights, mskfCompFloat, "VEC4", n, false)
	}
	nodes := []map[string]any{}
	joints := []int{}
	for i, name := range mirrorTestJoints {
		nodes = append(nodes, map[string]any{"name": name})
		joints = append(joints, i)
	}
	nodes = append(nodes, map[string]any{"name": "Body", "mesh": 0, "skin": 0})
	root := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{len(nodes) - 1}}},
		"nodes":  nodes,
		"skins":  []map[string]any{{"joints": joints}},
		"meshes": []map[string]any{{"primitives": []map[string]any{{
			"indices":    idxAcc,
			"attributes": map[string]any{"POSITION": posAcc, "JOINTS_0": jAcc, "WEIGHTS_0": wAcc},
		}}}},
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": views,
		"accessors":   accs,
	}
	jb, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	g := &mskfGLB{doc: map[string]json.RawMessage{}, bin: bin.Bytes(), hasBin: true}
	if err := json.Unmarshal(jb, &g.doc); err != nil {
		t.Fatal(err)
	}
	out, err := mskfPackGLB(g)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// mirrorTestSkin reads back the first primitive's skin as decoded values and as each vertex's raw JOINTS_0 and WEIGHTS_0 bytes.
func mirrorTestSkin(t *testing.T, glb []byte) (js [][4]uint32, ws [][4]float64, raw [][]byte) {
	t.Helper()
	g, rawJSON, err := mskfUnpackGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	var view mskfDocView
	if err := json.Unmarshal(rawJSON, &view); err != nil {
		t.Fatal(err)
	}
	prim := view.Meshes[0].Primitives[0]
	ja, wa := prim.Attributes["JOINTS_0"], prim.Attributes["WEIGHTS_0"]
	js, okJ := mskfReadJoints(&view, g.bin, ja)
	ws, okW := mskfReadWeights(&view, g.bin, wa)
	if !okJ || !okW {
		t.Fatal("unreadable JOINTS_0/WEIGHTS_0")
	}
	jSize := 4 * mskfCompSize(view.Accessors[ja].ComponentType)
	wSize := 4 * mskfCompSize(view.Accessors[wa].ComponentType)
	jb := mskfCopyElements(&view, g.bin, ja, jSize)
	wb := mskfCopyElements(&view, g.bin, wa, wSize)
	for v := range js {
		raw = append(raw, slices.Concat(jb[v*jSize:(v+1)*jSize], wb[v*wSize:(v+1)*wSize]))
	}
	return js, ws, raw
}

func mirrorTestInfluences(j [4]uint32, w [4]float64) map[string]float64 {
	m := map[string]float64{}
	for k := range 4 {
		if w[k] > 0 {
			m[mirrorTestJoints[j[k]]] += w[k]
		}
	}
	return m
}

var mirrorTestSwap = map[string]string{"UpperArm.L": "UpperArm.R", "UpperArm.R": "UpperArm.L", "Hand_l": "Hand_r", "Hand_r": "Hand_l", "LeftFoot": "RightFoot", "RightFoot": "LeftFoot"}

func mirrorTestSwapped(m map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for j, w := range m {
		if o, ok := mirrorTestSwap[j]; ok {
			j = o
		}
		out[j] += w
	}
	return out
}

func mirrorTestSame(a, b map[string]float64, eps float64) bool {
	for _, k := range slices.Concat(slices.Collect(maps.Keys(a)), slices.Collect(maps.Keys(b))) {
		if math.Abs(a[k]-b[k]) > eps {
			return false
		}
	}
	return true
}

func mirrorTestRun(t *testing.T, m mirrorTestMesh, opts MeshSkinFixOptions) ([]byte, []byte, MeshSkinFixReport) {
	t.Helper()
	in := mirrorTestGLB(t, m)
	out, rep, err := FixMeshSkinGLBBytes(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.MeshSkinMirrorReport == nil {
		t.Fatal("mirror run has no mirror report")
	}
	return in, out, rep
}

func TestMirrorJointPartnersNameConventions(t *testing.T) {
	partner, pairs := anim.MirrorJointPartners(mirrorTestJoints)
	want := []int{0, 1, 3, 2, 5, 4, 7, 6, 8}
	if !slices.Equal(partner, want) {
		t.Fatalf("partners %v, want %v", partner, want)
	}
	if len(pairs) != 3 {
		t.Fatalf("pairs %+v, want 3", pairs)
	}
}

func TestMeshSkinMirrorSymmetrizesCharacter(t *testing.T) {
	m := mirrorTestCharacter()
	opts := DefaultMeshSkinFixOptions()
	opts.Mirror = "+x"
	in, out, rep := mirrorTestRun(t, m, opts)
	mr := rep.MeshSkinMirrorReport

	js0, ws0, raw0 := mirrorTestSkin(t, in)
	js, ws, raw := mirrorTestSkin(t, out)
	if len(js) != len(m.pos) {
		t.Fatalf("output has %d skinned vertices, want %d", len(js), len(m.pos))
	}
	if mr.Source != 20 || mr.Exact != 20 || mr.Nearest != 0 || mr.Missing != 0 || len(mr.NoMirror) != 0 {
		t.Fatalf("report %+v, want 20 source and 20 exact mirrors", *mr)
	}
	if mr.Centre != 3 {
		t.Fatalf("rewrote %d centre-line vertices, want the 3 asymmetric ones", mr.Centre)
	}
	if len(mr.Pairs) != 3 {
		t.Fatalf("pairs %+v, want 3", mr.Pairs)
	}

	at := map[[3]float32]int{}
	for v, p := range m.pos {
		at[p] = v
	}
	for v, p := range m.pos {
		got := mirrorTestInfluences(js[v], ws[v])
		sum := ws[v][0] + ws[v][1] + ws[v][2] + ws[v][3]
		if math.Abs(sum-1) > 1e-6 {
			t.Errorf("vertex %d weights sum to %v", v, sum)
		}
		switch {
		case p[0] > 0:
			if !bytes.Equal(raw[v], raw0[v]) {
				t.Errorf("source vertex %d changed: % x -> % x", v, raw0[v], raw[v])
			}
		case p[0] < 0:
			s := at[[3]float32{-p[0], p[1], p[2]}]
			want := mirrorTestSwapped(mirrorTestInfluences(js0[s], ws0[s]))
			if !mirrorTestSame(got, want, 1e-6) {
				t.Errorf("target vertex %d = %v, want its mirror %d swapped %v", v, got, s, want)
			}
			if _, ok := got["Hand_r"]; !ok {
				t.Errorf("target vertex %d = %v has no Hand_r from its mirror's Hand_l", v, got)
			}
		default:
			if !mirrorTestSame(got, mirrorTestSwapped(got), 1e-6) {
				t.Errorf("centre vertex %d = %v is not symmetric", v, got)
			}
		}
	}
	if got := mirrorTestInfluences(js[4], ws[4]); !mirrorTestSame(got, map[string]float64{"Spine": 0.7, "UpperArm.L": 0.15, "UpperArm.R": 0.15}, 1e-6) {
		t.Errorf("centre vertex 4 = %v, want Spine 0.7 and both upper arms 0.15", got)
	}
	if !bytes.Equal(raw[13], raw0[13]) {
		t.Error("already symmetric centre vertex 13 was rewritten")
	}

	again, _, err := FixMeshSkinGLBBytes(in, opts)
	if err != nil || !bytes.Equal(again, out) {
		t.Fatalf("second run differs (err %v)", err)
	}
}

func TestMeshSkinMirrorNegativeSourceAndInfluenceLimit(t *testing.T) {
	m := mirrorTestCharacter()
	opts := DefaultMeshSkinFixOptions()
	opts.Mirror = "-x"
	opts.MaxInfluences = 2
	in, out, rep := mirrorTestRun(t, m, opts)
	_, _, raw0 := mirrorTestSkin(t, in)
	js, ws, raw := mirrorTestSkin(t, out)
	if rep.Exact != 20 {
		t.Fatalf("exact mirrors %d, want 20", rep.Exact)
	}
	for v, p := range m.pos {
		if p[0] < 0 {
			if !bytes.Equal(raw[v], raw0[v]) {
				t.Errorf("source vertex %d changed", v)
			}
			continue
		}
		n := 0
		for k := range 4 {
			if ws[v][k] > 0 {
				n++
			}
		}
		if n > 2 {
			t.Errorf("vertex %d keeps %d influences, want at most 2", v, n)
		}
		if p[0] > 0 {
			got := mirrorTestInfluences(js[v], ws[v])
			if !mirrorTestSame(got, map[string]float64{"Hips": 0.5 / 0.8, "Head": 0.3 / 0.8}, 1e-6) {
				t.Errorf("vertex %d = %v, want the -x side's Hips and Head renormalized", v, got)
			}
		}
	}
}

func TestMeshSkinMirrorNearestSurfaceFallback(t *testing.T) {
	m := mirrorTestCharacter()
	// Vertex 1 (x -0.75, y 0) moves to x -0.625: its mirror falls halfway between source vertices 6 (x 0.5) and 7 (x 0.75) of the bottom row.
	m.pos[1][0] = -0.625
	opts := DefaultMeshSkinFixOptions()
	opts.Mirror = "+x"
	in, out, rep := mirrorTestRun(t, m, opts)
	if rep.Nearest != 1 || rep.Exact != 19 || len(rep.NoMirror) != 1 {
		t.Fatalf("report %+v, want 1 nearest and 19 exact", *rep.MeshSkinMirrorReport)
	}
	if nm := rep.NoMirror[0]; nm.Vertex != 1 || nm.Distance > 1e-6 {
		t.Fatalf("no-mirror entry %+v, want vertex 1 on the surface", nm)
	}
	js0, ws0, _ := mirrorTestSkin(t, in)
	js, ws, _ := mirrorTestSkin(t, out)
	want := map[string]float64{}
	for _, s := range []int{6, 7} {
		for j, w := range mirrorTestSwapped(mirrorTestInfluences(js0[s], ws0[s])) {
			want[j] += w / 2
		}
	}
	if got := mirrorTestInfluences(js[1], ws[1]); !mirrorTestSame(got, want, 1e-6) {
		t.Fatalf("vertex 1 = %v, want the average of its neighbours' swapped weights %v", got, want)
	}
}

func TestMeshSkinMirrorNormalizedByteWeights(t *testing.T) {
	m := mirrorTestCharacter()
	m.weightsCT = mskfCompUByte
	opts := DefaultMeshSkinFixOptions()
	opts.Mirror = "+x"
	in, out, _ := mirrorTestRun(t, m, opts)
	_, _, raw0 := mirrorTestSkin(t, in)
	_, _, raw := mirrorTestSkin(t, out)
	for v, p := range m.pos {
		w := raw[v][8:12]
		if p[0] > 0 {
			if !bytes.Equal(raw[v], raw0[v]) {
				t.Errorf("source vertex %d changed", v)
			}
			continue
		}
		if p[0] < 0 || v/9%2 == 0 {
			if s := int(w[0]) + int(w[1]) + int(w[2]) + int(w[3]); s != 255 {
				t.Errorf("rewritten vertex %d byte weights %v sum to %d, want 255", v, w, s)
			}
		}
	}
}

func TestMeshSkinMirrorInvalidOptions(t *testing.T) {
	in := mirrorTestGLB(t, mirrorTestCharacter())
	for _, opts := range []MeshSkinFixOptions{
		{MaxInfluences: 4, Mirror: "y", MirrorTolerance: 1e-4},
		{MaxInfluences: 4, Mirror: "+x"},
		{MaxInfluences: 4, Mirror: "+x", MirrorTolerance: math.NaN()},
	} {
		if _, _, err := FixMeshSkinGLBBytes(in, opts); err == nil {
			t.Errorf("options %+v accepted", opts)
		}
	}
}
