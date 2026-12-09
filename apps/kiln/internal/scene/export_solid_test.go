package scene

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/hpinc/go3mf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
)

// solidPart is one object of a test scene: a CAD mesh placed at pos with a linear base colour.
type solidPart struct {
	name  string
	mesh  *cad.PolyMesh
	pos   math3d.Vec3
	color math3d.Vec4
}

// solidBuilt builds a scene with one drawable per part, each split by CAD's triangulation into vertices with per-face normals, so the encoders have to weld them.
func solidBuilt(t *testing.T, parts ...solidPart) *scenemodel.Built {
	t.Helper()
	layer := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Objects: map[string]*scene3d.Node{}}
	for i, p := range parts {
		n := scene3d.NewNode(p.name)
		n.SetPosition(p.pos)
		_ = layer.AddChild(n)
		b.Objects[p.name] = n
		d := &scenemodel.Drawable{Node: n, Object: p.name}
		for _, tp := range p.mesh.Triangulate("") {
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: tp.Mesh, MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Material: scenemodel.Material{BaseColor: p.color}})
		}
		b.Drawables = append(b.Drawables, d)
	}
	return b
}

func mustMesh(m *cad.PolyMesh, err error) *cad.PolyMesh {
	if err != nil {
		panic(err)
	}
	return m
}

// holedPlate is a 0.1 x 0.01 x 0.06 m plate, Y up, with one square 0.02 m through hole.
func holedPlate() *cad.PolyMesh {
	rect := func(hx, hy float64) []cad.Vec2 {
		return []cad.Vec2{{X: -hx, Y: -hy}, {X: hx, Y: -hy}, {X: hx, Y: hy}, {X: -hx, Y: hy}}
	}
	outer, hole := rect(0.05, 0.03), rect(0.01, 0.01)
	return mustMesh(cad.Extrude2D(outer, [][]cad.Vec2{hole}, 0.01))
}

func TestEncode3MFRoundTrip(t *testing.T) {
	box := mustMesh(cad.Box(0.02, 0.01, 0.03))
	b := solidBuilt(t,
		solidPart{name: "box", mesh: box, pos: math3d.Vec3{X: 0.1}, color: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}},
		solidPart{name: "plate", mesh: holedPlate(), color: math3d.Vec4{X: 0.2159, Y: 0.2159, Z: 0.2159, W: 1}},
	)
	data, tris, issues, err := Encode3MF(b, SolidOptions{MaterialNames: map[uint32]string{1: "red"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("closed solids reported issues: %v", issues)
	}
	again, _, _, err := Encode3MF(b, SolidOptions{MaterialNames: map[uint32]string{1: "red"}})
	if err != nil || !bytes.Equal(data, again) {
		t.Fatalf("Encode3MF is not deterministic (err %v)", err)
	}

	var m go3mf.Model
	r := go3mf.NewDecoder(bytes.NewReader(data), int64(len(data)))
	if err := r.Decode(&m); err != nil {
		t.Fatalf("go3mf cannot read the package: %v", err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("go3mf validation: %v", err)
	}
	if m.Units != go3mf.UnitMillimeter {
		t.Errorf("units = %v, want millimeter", m.Units)
	}
	if len(m.Resources.Objects) != 2 || len(m.Build.Items) != 2 {
		t.Fatalf("got %d objects and %d build items, want 2 and 2", len(m.Resources.Objects), len(m.Build.Items))
	}
	var mats *go3mf.BaseMaterials
	for _, a := range m.Resources.Assets {
		if bm, ok := a.(*go3mf.BaseMaterials); ok {
			mats = bm
		}
	}
	if mats == nil || len(mats.Materials) != 2 {
		t.Fatalf("base materials = %+v, want two", mats)
	}
	if got := mats.Materials[0]; got.Name != "red" || got.Color.R != 255 || got.Color.G != 0 || got.Color.A != 255 {
		t.Errorf("first material = %+v, want red #ff0000ff", got)
	}
	// Linear 0.2159 is sRGB 0x80, named after its colour.
	if got := mats.Materials[1]; got.Name != "#808080" || got.Color.R != 0x80 {
		t.Errorf("second material = %+v, want #808080", got)
	}
	gotTris := 0
	for i, o := range m.Resources.Objects {
		if o.Name != []string{"box", "plate"}[i] || o.Mesh == nil {
			t.Fatalf("object %d = %q, want box then plate with a mesh", i, o.Name)
		}
		if m.Build.Items[i].ObjectID != o.ID || o.PIndex != uint32(i) {
			t.Errorf("object %q: build item %d, material %d", o.Name, m.Build.Items[i].ObjectID, o.PIndex)
		}
		gotTris += len(o.Mesh.Triangles.Triangle)
		bb := o.Mesh.BoundingBox()
		size := [3]float32{bb.Max[0] - bb.Min[0], bb.Max[1] - bb.Min[1], bb.Max[2] - bb.Min[2]}
		// Kiln's Y-up (x, y, z) is written Z-up as (x, -z, y), in millimetres.
		want := [][3]float32{{20, 30, 10}, {100, 60, 10}}[i]
		for c := range 3 {
			if math.Abs(float64(size[c]-want[c])) > 1e-3 {
				t.Errorf("object %q size = %v mm, want %v", o.Name, size, want)
				break
			}
		}
		if i == 0 && math.Abs(float64(bb.Min[0]-90)) > 1e-3 {
			t.Errorf("box min x = %v mm, want 90 (placed by its node)", bb.Min[0])
		}
	}
	if gotTris != tris {
		t.Errorf("file has %d triangles, Encode3MF reported %d", gotTris, tris)
	}

	// An open mesh is still written, with its open edges reported.
	open := solidBuilt(t, solidPart{name: "lid", mesh: openBox(), color: math3d.Vec4{W: 1}})
	_, _, issues, err = Encode3MF(open, SolidOptions{Unit: "in"})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Object != "lid" || issues[0].BoundaryEdges != 4 || len(issues[0].Edges) != 4 {
		t.Errorf("issues = %+v, want lid with 4 boundary edges", issues)
	}
}

// openBox is a unit cube missing its -X face.
func openBox() *cad.PolyMesh {
	m := &cad.PolyMesh{}
	for _, v := range [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}} {
		m.Verts = append(m.Verts, cad.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	for _, f := range [][]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}} {
		m.Faces = append(m.Faces, cad.Face{Verts: f})
	}
	return m
}

// stepEntity is one parsed DATA entity: its type names (several for a complex entity) and raw argument text.
type stepEntity struct {
	types []string
	args  string
}

var stepEntityLine = regexp.MustCompile(`^#(\d+)=(.*);$`)
var stepRef = regexp.MustCompile(`#(\d+)`)
var stepStringLit = regexp.MustCompile(`'(?:[^']|'')*'`)

// parseStep is a test-only tokenizer for the subset of ISO 10303-21 EncodeSTEP writes: one entity per line in the DATA section.
func parseStep(t *testing.T, data []byte) map[int]stepEntity {
	t.Helper()
	text := string(data)
	if !strings.HasPrefix(text, "ISO-10303-21;\nHEADER;\n") || !strings.HasSuffix(text, "ENDSEC;\nEND-ISO-10303-21;\n") {
		t.Fatalf("not an ISO 10303-21 file:\n%.200s", text)
	}
	if !strings.Contains(text, "FILE_SCHEMA(('AUTOMOTIVE_DESIGN { 1 0 10303 214 1 1 1 1 }'));") {
		t.Fatal("missing AP214 AUTOMOTIVE_DESIGN schema")
	}
	_, body, _ := strings.Cut(text, "\nDATA;\n")
	body, _, _ = strings.Cut(body, "ENDSEC;\nEND-ISO-10303-21;\n")
	out := map[int]stepEntity{}
	prev := 0
	for line := range strings.SplitSeq(strings.TrimSuffix(body, "\n"), "\n") {
		m := stepEntityLine.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("bad entity line %q", line)
		}
		id, _ := strconv.Atoi(m[1])
		if id != prev+1 {
			t.Fatalf("entity #%d follows #%d; numbering must be sequential", id, prev)
		}
		prev = id
		var e stepEntity
		rest := m[2]
		if strings.HasPrefix(rest, "(") {
			// A complex entity: (A(..)B(..)...).
			inner := rest[1 : len(rest)-1]
			for inner != "" {
				open := strings.IndexByte(inner, '(')
				e.types = append(e.types, inner[:open])
				depth, k := 0, open
				for ; k < len(inner); k++ {
					if inner[k] == '(' {
						depth++
					} else if inner[k] == ')' {
						depth--
						if depth == 0 {
							break
						}
					}
				}
				e.args += inner[open+1:k] + ","
				inner = inner[k+1:]
			}
		} else {
			open := strings.IndexByte(rest, '(')
			e.types = []string{rest[:open]}
			e.args = rest[open+1 : len(rest)-1]
		}
		out[id] = e
	}
	for id, e := range out {
		for _, r := range stepRef.FindAllStringSubmatch(stepStringLit.ReplaceAllString(e.args, "''"), -1) {
			n, _ := strconv.Atoi(r[1])
			if _, ok := out[n]; !ok {
				t.Fatalf("#%d %s refers to missing #%d", id, e.types[0], n)
			}
		}
	}
	return out
}

// stepTopology counts the B-rep entities of a parsed file and checks that every edge curve is used by exactly two oriented edges of opposite sense.
func stepTopology(t *testing.T, es map[int]stepEntity) (v, e, f, holes, solids int) {
	t.Helper()
	uses := map[string][]string{}
	for _, en := range es {
		switch en.types[0] {
		case "VERTEX_POINT":
			v++
		case "EDGE_CURVE":
			e++
		case "ADVANCED_FACE":
			f++
		case "FACE_BOUND":
			holes++
		case "MANIFOLD_SOLID_BREP":
			solids++
		case "ORIENTED_EDGE":
			// ORIENTED_EDGE('',*,*,#edge,.T.)
			parts := strings.Split(en.args, ",")
			uses[parts[3]] = append(uses[parts[3]], parts[4])
		}
	}
	for id, en := range es {
		if en.types[0] != "EDGE_CURVE" {
			continue
		}
		key := "#" + strconv.Itoa(id)
		u := uses[key]
		if len(u) != 2 || u[0] == u[1] {
			t.Errorf("edge %s is used by oriented edges %v, want one .T. and one .F.", key, u)
		}
	}
	return v, e, f, holes, solids
}

func TestEncodeSTEPStructure(t *testing.T) {
	tests := []struct {
		name               string
		mesh               *cad.PolyMesh
		unit, lengthUnit   string
		faces, holes, edge int
		genus              int
	}{
		{"box", mustMesh(cad.Box(0.02, 0.01, 0.03)), "", "SI_UNIT($,.METRE.)", 6, 0, 12, 0},
		{"plate", holedPlate(), "mm", "SI_UNIT(.MILLI.,.METRE.)", 10, 2, 24, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := solidBuilt(t, solidPart{name: tt.name, mesh: tt.mesh, color: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}})
			data, tris, err := EncodeSTEP(b, SolidOptions{Unit: tt.unit, Name: "it's"})
			if err != nil {
				t.Fatal(err)
			}
			again, _, _ := EncodeSTEP(b, SolidOptions{Unit: tt.unit, Name: "it's"})
			if !bytes.Equal(data, again) {
				t.Fatal("EncodeSTEP is not deterministic")
			}
			if !bytes.Contains(data, []byte("FILE_NAME('it''s',")) || !bytes.Contains(data, []byte(tt.lengthUnit)) {
				t.Errorf("header or unit missing: want FILE_NAME('it''s' and %s", tt.lengthUnit)
			}
			if tris != len(tt.mesh.Faces)*2 && tris < tt.faces {
				t.Errorf("triangles = %d", tris)
			}
			es := parseStep(t, data)
			v, e, f, holes, solids := stepTopology(t, es)
			if f != tt.faces || holes != tt.holes || e != tt.edge || solids != 1 {
				t.Errorf("got %d faces, %d holes, %d edges, %d solids; want %d, %d, %d, 1", f, holes, e, solids, tt.faces, tt.holes, tt.edge)
			}
			// Euler-Poincare for a solid with holed faces: V - E + F - H = 2 (S - G).
			if chi := v - e + f - holes; chi != 2*(1-tt.genus) {
				t.Errorf("V - E + F - H = %d - %d + %d - %d = %d, want %d", v, e, f, holes, chi, 2*(1-tt.genus))
			}
			var products []string
			for _, en := range es {
				if en.types[0] == "PRODUCT" {
					products = append(products, en.args)
				}
			}
			if len(products) != 1 || !strings.HasPrefix(products[0], fmt.Sprintf("'%s','%s'", tt.name, tt.name)) {
				t.Errorf("products = %v, want one named %q", products, tt.name)
			}
		})
	}
}

func TestEncodeSTEPAssemblyAndUnits(t *testing.T) {
	b := solidBuilt(t,
		solidPart{name: "base", mesh: mustMesh(cad.Box(0.08, 0.008, 0.05)), color: math3d.Vec4{X: 1, W: 1}},
		solidPart{name: "lid", mesh: holedPlate(), pos: math3d.Vec3{Y: 0.05}, color: math3d.Vec4{Z: 1, W: 1}},
	)
	data, _, err := EncodeSTEP(b, SolidOptions{Unit: "in"})
	if err != nil {
		t.Fatal(err)
	}
	es := parseStep(t, data)
	var products, solids, styled int
	inch := false
	for _, en := range es {
		switch en.types[0] {
		case "PRODUCT":
			products++
		case "MANIFOLD_SOLID_BREP":
			solids++
		case "STYLED_ITEM":
			styled++
		case "CONVERSION_BASED_UNIT":
			inch = strings.HasPrefix(en.args, "'INCH'")
		}
	}
	if products != 2 || solids != 2 || styled != 2 || !inch {
		t.Errorf("got %d products, %d solids, %d styled items, inch %v; want 2, 2, 2, true", products, solids, styled, inch)
	}
	// The base, centred on the origin, has its top face Z-up at 0.004 m = 0.15748... in.
	if !bytes.Contains(data, []byte(",0.15748031496063))")) {
		t.Errorf("no vertex at z = 0.004 m in inches")
	}
}

func TestEncodeSTEPRefusesOpenMesh(t *testing.T) {
	b := solidBuilt(t,
		solidPart{name: "ok", mesh: mustMesh(cad.Box(1, 1, 1)), color: math3d.Vec4{W: 1}},
		solidPart{name: "lid", mesh: openBox(), color: math3d.Vec4{W: 1}},
	)
	_, _, err := EncodeSTEP(b, SolidOptions{})
	nse, ok := errors.AsType[*NotSolidError](err)
	if !ok {
		t.Fatalf("err = %v, want *NotSolidError", err)
	}
	if len(nse.Issues) != 1 || nse.Issues[0].Object != "lid" || nse.Issues[0].BoundaryEdges != 4 {
		t.Fatalf("issues = %+v, want lid with 4 boundary edges", nse.Issues)
	}
	if msg := nse.Error(); !strings.Contains(msg, `object "lid"`) || !strings.Contains(msg, "4 open (boundary) edges; first at (0, 0, 0)-(0, 1, 0)") {
		t.Errorf("message = %q", msg)
	}

	// An inside-out cube is closed but not a solid.
	inv := mustMesh(cad.Box(1, 1, 1))
	for i := range inv.Faces {
		f := inv.Faces[i].Verts
		for a, z := 0, len(f)-1; a < z; a, z = a+1, z-1 {
			f[a], f[z] = f[z], f[a]
		}
	}
	_, _, err = EncodeSTEP(solidBuilt(t, solidPart{name: "inv", mesh: inv, color: math3d.Vec4{W: 1}}), SolidOptions{})
	if nse, ok := errors.AsType[*NotSolidError](err); !ok || nse.Issues[0].InvertedShells != 1 {
		t.Errorf("inside-out cube: err = %v, want one inverted shell", err)
	}
}

func TestEncodeSTEPMergesOnlyCoplanarTriangles(t *testing.T) {
	// A cylinder has flat caps, one face each, and a side whose quads each stay one face.
	cyl := mustMesh(cad.Cylinder(0.01, 0.02, 12))
	data, _, err := EncodeSTEP(solidBuilt(t, solidPart{name: "cyl", mesh: cyl, color: math3d.Vec4{W: 1}}), SolidOptions{Unit: "mm"})
	if err != nil {
		t.Fatal(err)
	}
	_, e, f, holes, _ := stepTopology(t, parseStep(t, data))
	if f != 14 || e != 36 || holes != 0 {
		t.Errorf("cylinder: %d faces, %d edges, %d holes; want 14, 36, 0", f, e, holes)
	}

	// No two faces of a tetrahedron are coplanar, so each triangle stays its own face.
	o, x, y, z := math3d.Vec3{}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}
	pos := []math3d.Vec3{o, y, x, o, x, z, o, z, y, x, y, z}
	layer := scene3d.NewNode("main")
	n := scene3d.NewNode("tet")
	_ = layer.AddChild(n)
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Drawables: []*scenemodel.Drawable{{Node: n, Object: "tet", Parts: []scenemodel.Part{{Mesh: render3d.Mesh{Positions: pos}, Material: scenemodel.Material{BaseColor: math3d.Vec4{W: 1}}}}}}}
	data, _, err = EncodeSTEP(b, SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	v, e, f, _, _ := stepTopology(t, parseStep(t, data))
	if v != 4 || e != 6 || f != 4 {
		t.Errorf("tetrahedron: V %d, E %d, F %d; want 4, 6, 4", v, e, f)
	}
}

func TestStepRealAndString(t *testing.T) {
	for v, want := range map[float64]string{0: "0.", 80: "80.", -0.5: "-0.5", 1e-7: "1.E-07", 25.4: "25.4", 1.5e20: "1.5E+20"} {
		if got := stepReal(v); got != want {
			t.Errorf("stepReal(%v) = %q, want %q", v, got, want)
		}
	}
	for s, want := range map[string]string{"plate": "'plate'", "it's": "'it''s'", `a\b`: `'a\\b'`, "café": `'caf\X2\00E9\X0\'`, "螺丝": `'\X2\87BA4E1D\X0\'`} {
		if got := stepString(s); got != want {
			t.Errorf("stepString(%q) = %s, want %s", s, got, want)
		}
	}
}
