package blend

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// golden is what testdata/gen/make_fixtures.py records from Blender itself for each fixture.
type golden struct {
	Blender   string           `json:"blender"`
	Objects   []goldenObject   `json:"objects"`
	Materials []goldenMaterial `json:"materials"`
	// Evaluated holds, for the modifier stack and attribute modifier fixtures, each mesh object's mesh as Blender evaluates it.
	Evaluated map[string]goldenEvaluated `json:"evaluated"`
	// QuadSplit holds, for the attribute modifier fixture, the corners of the triangles Blender draws the QuadSplit object's faces with.
	QuadSplit [][3]int32 `json:"quadSplit"`
	// Deformed holds, for the deform fixture alone, where Blender moves each mesh object's vertices; blendmod's tests read it.
	Deformed map[string]json.RawMessage `json:"deformed"`
}

type goldenObject struct {
	Name, Type, Parent, Mesh string
	Modifiers                []struct{ Name, Type string }
	World                    []float64
	Vertices, Faces, Corners int
	Triangles                int
	BoundsMin, BoundsMax     []float64
	UVMaps                   []string
	Colors                   []string
	Materials                []string
	MaterialIndex            []int32
	Smooth                   []bool
	CornerNormals            [][3]float64
	VertexGroups             []string
	Weights                  map[string]map[string]float64
	ShapeKeys                []struct {
		Name, RelativeKey string
		Value, MaxDelta   float64
	}
	Bones []struct {
		Name, Parent string
		Head, Tail   []float64
	}
}

type goldenMaterial struct {
	Name       string
	Viewport   []float64
	Principled *struct {
		BaseColor        []float64
		Metallic         float64
		Roughness        float64
		Alpha            float64
		Emission         []float64
		EmissionStrength float64
		BaseColorImage   *struct {
			Name   string
			Packed bool
		}
	}
}

func loadGolden(t *testing.T) map[string]golden {
	t.Helper()
	data, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]golden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func readFixture(t *testing.T, name string) *Scene {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return sc
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func nearAll(a, b []float64, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !near(a[i], b[i], tol) {
			return false
		}
	}
	return true
}

// yup turns a Blender Z-up point Y-up, as the fixtures' golden values are.
func yup(p [3]float64) []float64 { return []float64{p[0], p[2], -p[1]} }

// TestReadMatchesBlender reads every fixture, written by Blender 2.93, 4.2 and 5.2, and compares what it reads with what that Blender reported for the same scene.
func TestReadMatchesBlender(t *testing.T) {
	for name, want := range loadGolden(t) {
		if want.Evaluated != nil || want.Deformed != nil || strings.HasPrefix(name, "fcurve_") || strings.HasPrefix(name, "nla_") || strings.HasPrefix(name, "fmod_") || strings.HasPrefix(name, "driver_") {
			// The modifier stack, deform, F-curve and NLA fixtures have tests of their own.
			continue
		}
		t.Run(name, func(t *testing.T) {
			sc := readFixture(t, name)
			byName := map[string]*Object{}
			for _, o := range sc.Objects {
				byName[o.Name] = o
			}
			if len(sc.Objects) != len(want.Objects) {
				t.Errorf("objects: got %d, want %d", len(sc.Objects), len(want.Objects))
			}
			for _, w := range want.Objects {
				o := byName[w.Name]
				if o == nil {
					t.Errorf("object %s missing", w.Name)
					continue
				}
				checkObject(t, sc, o, w)
			}
			mats := map[string]*Material{}
			for _, o := range sc.Objects {
				for _, m := range o.Materials {
					if m != nil {
						mats[m.Name] = m
					}
				}
			}
			for _, w := range want.Materials {
				if m := mats[w.Name]; m != nil {
					checkMaterial(t, m, w)
				} else {
					t.Errorf("material %s not read", w.Name)
				}
			}
		})
	}
}

func checkObject(t *testing.T, sc *Scene, o *Object, w goldenObject) {
	t.Helper()
	if typ := strings.ToUpper(o.Type); typ != w.Type && !(w.Type == "FONT" && o.Type == "text") && !(w.Type == "META" && o.Type == "metaball") {
		t.Errorf("%s: type %s, want %s", w.Name, o.Type, w.Type)
	}
	parent := ""
	if o.Parent != nil {
		parent = o.Parent.Name
	}
	if parent != w.Parent {
		t.Errorf("%s: parent %q, want %q", w.Name, parent, w.Parent)
	}
	if !nearAll(o.World[:], w.World, 1e-5) {
		t.Errorf("%s: world %v, want %v", w.Name, o.World, w.World)
	}
	var mods []string
	for _, m := range o.Modifiers {
		mods = append(mods, m.Name)
	}
	var wantMods []string
	for _, m := range w.Modifiers {
		wantMods = append(wantMods, m.Name)
	}
	if !slices.Equal(mods, wantMods) {
		t.Errorf("%s: modifiers %v, want %v", w.Name, mods, wantMods)
	}
	if w.Bones != nil {
		checkBones(t, o, w)
	}
	if w.Type != "MESH" {
		return
	}
	m := o.Mesh
	if m == nil {
		t.Fatalf("%s: no mesh", w.Name)
	}
	tris := 0
	for f := range m.Faces() {
		a, b := m.Face(f)
		tris += b - a - 2
	}
	if len(m.Positions) != w.Vertices || m.Faces() != w.Faces || len(m.CornerVerts) != w.Corners || tris != w.Triangles {
		t.Errorf("%s: %d vertices, %d faces, %d corners, %d triangles; want %d, %d, %d, %d", w.Name, len(m.Positions), m.Faces(), len(m.CornerVerts), tris, w.Vertices, w.Faces, w.Corners, w.Triangles)
	}
	lo, hi := []float64{math.Inf(1), math.Inf(1), math.Inf(1)}, []float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.Positions {
		q := yup(o.World.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])}))
		for i := range 3 {
			lo[i], hi[i] = min(lo[i], q[i]), max(hi[i], q[i])
		}
	}
	if !nearAll(lo, w.BoundsMin, 1e-5) || !nearAll(hi, w.BoundsMax, 1e-5) {
		t.Errorf("%s: bounds %v..%v, want %v..%v", w.Name, lo, hi, w.BoundsMin, w.BoundsMax)
	}
	var uvs, cols, mats []string
	for _, u := range m.UVs {
		uvs = append(uvs, u.Name)
	}
	for _, c := range m.Colors {
		cols = append(cols, c.Name)
	}
	for _, mt := range o.Materials {
		if mt != nil {
			mats = append(mats, mt.Name)
		} else {
			mats = append(mats, "")
		}
	}
	if !slices.Equal(uvs, w.UVMaps) && len(uvs)+len(w.UVMaps) > 0 {
		t.Errorf("%s: UV maps %v, want %v", w.Name, uvs, w.UVMaps)
	}
	if !slices.Equal(cols, w.Colors) && len(cols)+len(w.Colors) > 0 {
		t.Errorf("%s: colours %v, want %v", w.Name, cols, w.Colors)
	}
	if !slices.Equal(mats, w.Materials) && len(mats)+len(w.Materials) > 0 {
		t.Errorf("%s: materials %v, want %v", w.Name, mats, w.Materials)
	}
	for f, want := range w.MaterialIndex {
		got := int32(0)
		if m.MaterialIndex != nil {
			got = m.MaterialIndex[f]
		}
		if got != want {
			t.Errorf("%s: face %d material index %d, want %d", w.Name, f, got, want)
			break
		}
	}
	for f, smooth := range w.Smooth {
		if sharp := m.SharpFaces != nil && m.SharpFaces[f]; sharp == smooth {
			t.Errorf("%s: face %d smooth %v, want %v", w.Name, f, !sharp, smooth)
			break
		}
	}
	if w.CornerNormals != nil {
		checkNormals(t, sc, o, w)
	}
	if w.VertexGroups != nil {
		if !slices.Equal(o.VertexGroups, w.VertexGroups) {
			t.Errorf("%s: vertex groups %v, want %v", w.Name, o.VertexGroups, w.VertexGroups)
		}
		for vs, groups := range w.Weights {
			v, _ := strconv.Atoi(vs)
			got := map[string]float64{}
			for _, wt := range m.Weights[v] {
				got[o.VertexGroups[wt.Group]] = float64(wt.Weight)
			}
			for g, want := range groups {
				if !near(got[g], want, 1e-5) {
					t.Errorf("%s: vertex %d weight %s %v, want %v", w.Name, v, g, got[g], want)
				}
			}
		}
	}
	if w.ShapeKeys != nil {
		checkShapeKeys(t, m, w)
	}
}

func checkNormals(t *testing.T, sc *Scene, o *Object, w goldenObject) {
	t.Helper()
	got := o.Mesh.CornerNormals(sc.Version)
	if len(got) != len(w.CornerNormals) {
		t.Fatalf("%s: %d corner normals, want %d", w.Name, len(got), len(w.CornerNormals))
	}
	for c, want := range w.CornerNormals {
		g := [3]float64{float64(got[c][0]), float64(got[c][1]), float64(got[c][2])}
		if !nearAll(g[:], want[:], 2e-3) {
			t.Errorf("%s: corner %d normal %.4f, want %v", w.Name, c, g, want)
			return
		}
	}
}

// TestCornerNormalsAroundZeroAreaFaces reads the mesh of testdata/gen/make_degennormals_fixtures.py, whose custom normals sit in fans holding zero-area faces, inside a fan, on its open boundary and between three points in a line, and holds every corner's normal to Blender 5.2's corner_normals, the shorter-than-unit ones of a fan whose first edge has no length among them.
func TestCornerNormalsAroundZeroAreaFaces(t *testing.T) {
	data, err := os.ReadFile("testdata/attrs/degennormals_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/attrs/degennormals_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		ZeroAreaFaces []int        `json:"zeroAreaFaces"`
		CornerNormals [][3]float64 `json:"cornerNormals"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.ZeroAreaFaces) != 3 {
		t.Fatalf("Blender reports zero-area faces %v, want 3", golden.ZeroAreaFaces)
	}
	i := slices.IndexFunc(sc.Objects, func(o *Object) bool { return o.Name == "Degen" })
	if i < 0 || sc.Objects[i].Mesh == nil {
		t.Fatal("no mesh object Degen")
	}
	got := sc.Objects[i].Mesh.CornerNormals(sc.Version)
	if len(got) != len(golden.CornerNormals) {
		t.Fatalf("%d corner normals, Blender %d", len(got), len(golden.CornerNormals))
	}
	for c, want := range golden.CornerNormals {
		g := [3]float64{float64(got[c][0]), float64(got[c][1]), float64(got[c][2])}
		if !nearAll(g[:], want[:], 1e-4) {
			t.Errorf("corner %d normal %.5f, Blender %v", c, g, want)
		}
	}
}

// TestCustomNormalFans reads the fans of testdata/gen/make_degennormals_fixtures.py, with a single sharp edge ending at the vertex, different pairs in one fan, first and last edges that all but align, and random pairs, sharp edges and flat faces, and holds every corner's normal to Blender 5.2's corner_normals. Where Blender has no frame for a fan and shades it with zero or short normals, kiln's are unit ones, which glTF requires.
func TestCustomNormalFans(t *testing.T) {
	data, err := os.ReadFile("testdata/attrs/fannormals_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/attrs/fannormals_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]struct {
		Pairs         [][2]int16   `json:"pairs"`
		CornerNormals [][3]float64 `json:"cornerNormals"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	// The corners Blender gives no unit normal.
	frameless := map[string]int{"Pole": 4, "Cancel": 6}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := golden[o.Name]
		if !ok || o.Mesh == nil {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			if !slices.Equal(o.Mesh.CustomNormalData, want.Pairs) {
				t.Fatal("the stored pairs differ from Blender's")
			}
			got := o.Mesh.CornerNormals(sc.Version)
			if len(got) != len(want.CornerNormals) {
				t.Fatalf("%d corner normals, Blender %d", len(got), len(want.CornerNormals))
			}
			short := 0
			for c, w := range want.CornerNormals {
				g := [3]float64{float64(got[c][0]), float64(got[c][1]), float64(got[c][2])}
				if dot3(w, w) < 0.99 {
					short++
					if l := math.Sqrt(dot3(g, g)); !near(l, 1, 1e-5) {
						t.Errorf("corner %d normal %.5f has length %g, want a unit normal", c, g, l)
					}
				} else if !nearAll(g[:], w[:], 1e-5) {
					t.Errorf("corner %d normal %.5f, Blender %v", c, g, w)
				}
			}
			if short != frameless[o.Name] {
				t.Errorf("Blender leaves %d corners without a unit normal, want %d", short, frameless[o.Name])
			}
		})
	}
	if seen != len(golden) || seen != 8 {
		t.Errorf("checked %d of %d objects, want 8", seen, len(golden))
	}
}

func checkShapeKeys(t *testing.T, m *Mesh, w goldenObject) {
	t.Helper()
	if len(m.ShapeKeys) != len(w.ShapeKeys) {
		t.Fatalf("%s: %d shape keys, want %d", w.Name, len(m.ShapeKeys), len(w.ShapeKeys))
	}
	for i, want := range w.ShapeKeys {
		k := m.ShapeKeys[i]
		rel := ""
		if k.Relative >= 0 && k.Relative < len(m.ShapeKeys) {
			rel = m.ShapeKeys[k.Relative].Name
		}
		maxDelta := 0.0
		for v, p := range k.Positions {
			b := m.ShapeKeys[0].Positions[v]
			maxDelta = max(maxDelta, math.Sqrt(float64((p[0]-b[0])*(p[0]-b[0])+(p[1]-b[1])*(p[1]-b[1])+(p[2]-b[2])*(p[2]-b[2]))))
		}
		if k.Name != want.Name || rel != want.RelativeKey || !near(float64(k.Value), want.Value, 1e-6) || !near(maxDelta, want.MaxDelta, 1e-5) {
			t.Errorf("%s: shape key %d is %s (relative to %s, value %v, max delta %v); want %s (%s, %v, %v)", w.Name, i, k.Name, rel, k.Value, maxDelta, want.Name, want.RelativeKey, want.Value, want.MaxDelta)
		}
	}
}

func checkBones(t *testing.T, o *Object, w goldenObject) {
	t.Helper()
	if o.Armature == nil || len(o.Armature.Bones) != len(w.Bones) {
		t.Fatalf("%s: bones %v, want %d", w.Name, o.Armature, len(w.Bones))
	}
	for i, want := range w.Bones {
		b := o.Armature.Bones[i]
		parent := ""
		if b.Parent != nil {
			parent = b.Parent.Name
		}
		head, tail := yup(o.World.Point(b.Head)), yup(o.World.Point(b.Tail))
		if b.Name != want.Name || parent != want.Parent || !nearAll(head, want.Head, 1e-5) || !nearAll(tail, want.Tail, 1e-5) {
			t.Errorf("%s: bone %d %s (parent %q) %v-%v, want %s (%q) %v-%v", w.Name, i, b.Name, parent, head, tail, want.Name, want.Parent, want.Head, want.Tail)
		}
		// The rest matrix's Y axis runs from head to tail, its translation is the head.
		y, dir := [3]float64{b.Rest[4], b.Rest[5], b.Rest[6]}, [3]float64{}
		dir = norm3([3]float64{b.Tail[0] - b.Head[0], b.Tail[1] - b.Head[1], b.Tail[2] - b.Head[2]})
		if !nearAll([]float64{b.Rest[12], b.Rest[13], b.Rest[14]}, b.Head[:], 1e-5) || !nearAll(y[:], dir[:], 1e-5) {
			t.Errorf("%s: bone %s rest %v does not run from %v to %v", w.Name, b.Name, b.Rest, b.Head, b.Tail)
		}
	}
}

func checkMaterial(t *testing.T, m *Material, w goldenMaterial) {
	t.Helper()
	// A material with nodes is evaluated by package blendshader, whose tests check its Principled BSDF against the same golden file.
	if m.Nodes != (w.Principled != nil) {
		t.Errorf("%s: nodes %v, want %v", w.Name, m.Nodes, w.Principled != nil)
	}
	if w.Principled == nil && !nearAll(f32s(m.BaseColor[:]), w.Viewport, 1e-5) {
		t.Errorf("%s: base colour %v, want the viewport colour %v", w.Name, m.BaseColor, w.Viewport)
	}
}

func f32s(v []float32) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = float64(x)
	}
	return out
}

// TestCompressed reads the gzip (2.93) and zstd (4.2, 5.2) files Blender writes and finds the same scene as in the uncompressed file.
func TestCompressed(t *testing.T) {
	for name, comp := range map[string]string{"basic_b293": "gzip", "basic_b42": "zstd", "basic_b52": "zstd"} {
		data, err := os.ReadFile(filepath.Join("testdata", name+"_compressed.blend"))
		if err != nil {
			t.Fatal(err)
		}
		f, err := Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if f.Compression != comp {
			t.Errorf("%s: compression %q, want %q", name, f.Compression, comp)
		}
		sc, err := f.Scene()
		if err != nil {
			t.Fatal(err)
		}
		plain := readFixture(t, name)
		names := func(s *Scene) (out []string) {
			for _, o := range s.Objects {
				out = append(out, o.Name)
				if o.Mesh != nil {
					out = append(out, strconv.Itoa(len(o.Mesh.CornerVerts)))
				}
			}
			return out
		}
		if !slices.Equal(names(sc), names(plain)) {
			t.Errorf("%s: compressed file reads %v, uncompressed %v", name, names(sc), names(plain))
		}
	}
}

// TestHeaders checks both header layouts the fixtures carry: the legacy 12-byte header before 5.0 and the large one after.
func TestHeaders(t *testing.T) {
	for name, want := range map[string][2]int{"basic_b293": {293, 0}, "basic_b42": {402, 0}, "basic_b52": {502, 1}} {
		data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
		if err != nil {
			t.Fatal(err)
		}
		f, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		if f.Version != want[0] || f.FormatVersion != want[1] || f.PointerSize != 8 {
			t.Errorf("%s: version %d, format %d, pointers %d; want %d, %d, 8", name, f.Version, f.FormatVersion, f.PointerSize, want[0], want[1])
		}
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Parse([]byte("glTF not a blend file")); !errors.Is(err, ErrNotBlend) {
		t.Errorf("non-blend data: %v, want ErrNotBlend", err)
	}
	data, err := os.ReadFile("testdata/basic_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{20, len(data) / 2, len(data) - 3} {
		if _, err := Parse(data[:n]); err == nil {
			t.Errorf("truncated to %d bytes: no error", n)
		}
	}
	zst, err := os.ReadFile("testdata/basic_b52_compressed.blend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(zst[:len(zst)/2]); err == nil {
		t.Error("truncated zstd file: no error")
	}
}

// TestWarnings checks that what the reader does not convert is reported, named, and never dropped silently.
func TestWarnings(t *testing.T) {
	for _, v := range []string{"b293", "b42", "b52"} {
		sc := readFixture(t, "modifier_"+v)
		var got []string
		for _, w := range sc.Warnings {
			got = append(got, w.Kind+" "+w.Target)
			if w.Kind == "object_type" && !strings.HasSuffix(w.Detail, "export glTF from Blender to keep it") {
				t.Errorf("%s: warning %q does not say how to keep the object", v, w.Detail)
			}
		}
		slices.Sort(got)
		// The text object Label uses Blender's built-in font, which is replaced and reported; the metaball Blob is polygonized.
		want := []string{"text Label"}
		if !slices.Equal(got, want) {
			t.Errorf("%s: warnings %v, want %v", v, got, want)
		}
		for _, o := range sc.Objects {
			if o.Name == "Smooth" && (len(o.Modifiers) != 2 || o.Modifiers[0].Kind != "subsurf" || o.Modifiers[1].Kind != "bevel" || !o.Modifiers[0].Viewport) {
				t.Errorf("%s: Smooth modifiers %+v", v, o.Modifiers)
			}
			if o.Name == "GN" && (len(o.Modifiers) != 1 || o.Modifiers[0].Kind != "nodes") {
				t.Errorf("%s: GN modifiers %+v", v, o.Modifiers)
			}
		}
	}
}

// localPath returns where data first holds a path that would leak the home directory, user name or temporary directory of the machine that wrote a fixture, or -1; testdata/gen/blendscrub.py rewrites such paths to /home/kiln, C:\kiln and /tmp/.
func localPath(data []byte) int {
	at := -1
	for _, needle := range []string{"/Users/", `:\Users\`, `:\users\`, "/var/folders/"} {
		if i := bytes.Index(data, []byte(needle)); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	for off := 0; ; {
		i := bytes.Index(data[off:], []byte("/home/"))
		if i < 0 {
			break
		}
		i += off
		rest := data[i+len("/home/"):]
		if !bytes.HasPrefix(rest, []byte("kiln")) || len(rest) > 4 && rest[4] != '/' && rest[4] != 0 {
			if at < 0 || i < at {
				at = i
			}
			break
		}
		off = i + 1
	}
	return at
}

// TestFixturesCarryNoLocalPaths fails when a committed binary fixture anywhere under apps/kiln holds a local path: .blend files decompressed, the other binary formats Kiln reads as they are.
func TestFixturesCarryNoLocalPaths(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root not found: %v", err)
	}
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".blend", ".blend1", ".glb", ".fbx", ".abc", ".vdb", ".bphys":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(ext, ".blend") {
			if data, err = decompressFixture(data); err != nil {
				t.Errorf("%s: %v", path, err)
				return nil
			}
		}
		checked++
		if at := localPath(data); at >= 0 {
			t.Errorf("%s holds a local path at byte %d: %q; run testdata/gen/blendscrub.py on it", path, at, data[at:min(at+48, len(data))])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 100 {
		t.Fatalf("checked only %d fixtures; the walk missed testdata", checked)
	}
}

// decompressFixture returns a .blend file's bytes decompressed as Parse would.
func decompressFixture(data []byte) ([]byte, error) {
	switch {
	case len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b:
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(zr)
	case len(data) >= 4 && binary.LittleEndian.Uint32(data) == zstdMagic:
		return DecompressZstd(data, 1<<30)
	}
	return data, nil
}

// TestInflateLimit checks that a compressed file is refused when its first bytes are not a .blend's, however many follow, and when it decompresses to far more than its size.
func TestInflateLimit(t *testing.T) {
	pack := func(head string, zeros int) []byte {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		if _, err := w.Write([]byte(head)); err != nil {
			t.Fatal(err)
		}
		block := make([]byte, 1<<20)
		for range zeros {
			if _, err := w.Write(block); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	if _, err := Parse(pack("PK", 1)); !errors.Is(err, ErrNotBlend) {
		t.Errorf("a file that is no .blend: %v", err)
	}
	if _, err := Parse(pack("BLENDER-v300", 257)); err == nil || !strings.Contains(err.Error(), "decompress to more than 268435456") {
		t.Errorf("a file of 257 MB of zeros: %v", err)
	}
}
