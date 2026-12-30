package sceneexportstep

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hpinc/go3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexport3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// solidPart is one object of a test scene: a CAD mesh placed at pos with a linear base colour.
type solidPart struct {
	name  string
	mesh  *cadcore.PolyMesh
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

func mustMesh(m *cadcore.PolyMesh, err error) *cadcore.PolyMesh {
	if err != nil {
		panic(err)
	}
	return m
}

// holedPlate is a 0.1 x 0.01 x 0.06 m plate, Y up, with one square 0.02 m through hole.
func holedPlate() *cadcore.PolyMesh {
	rect := func(hx, hy float64) []cadcore.Vec2 {
		return []cadcore.Vec2{{X: -hx, Y: -hy}, {X: hx, Y: -hy}, {X: hx, Y: hy}, {X: -hx, Y: hy}}
	}
	outer, hole := rect(0.05, 0.03), rect(0.01, 0.01)
	return mustMesh(cadcore.Extrude2D(outer, [][]cadcore.Vec2{hole}, 0.01))
}

func TestEncode3MFRoundTrip(t *testing.T) {
	box := mustMesh(cadcore.Box(0.02, 0.01, 0.03))
	b := solidBuilt(t,
		solidPart{name: "box", mesh: box, pos: math3d.Vec3{X: 0.1}, color: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}},
		solidPart{name: "plate", mesh: holedPlate(), color: math3d.Vec4{X: 0.2159, Y: 0.2159, Z: 0.2159, W: 1}},
	)
	data, tris, issues, err := sceneexport3mf.Encode3MF(b, sceneexportsolid.SolidOptions{MaterialNames: map[uint32]string{1: "red"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("closed solids reported issues: %v", issues)
	}
	again, _, _, err := sceneexport3mf.Encode3MF(b, sceneexportsolid.SolidOptions{MaterialNames: map[uint32]string{1: "red"}})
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
	_, _, issues, err = sceneexport3mf.Encode3MF(open, sceneexportsolid.SolidOptions{Unit: "in"})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Object != "lid" || issues[0].BoundaryEdges != 4 || len(issues[0].Edges) != 4 {
		t.Errorf("issues = %+v, want lid with 4 boundary edges", issues)
	}
}

// openBox is a unit cube missing its -X face.
func openBox() *cadcore.PolyMesh {
	m := &cadcore.PolyMesh{}
	for _, v := range [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}} {
		m.Verts = append(m.Verts, cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	for _, f := range [][]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}} {
		m.Faces = append(m.Faces, cadcore.Face{Verts: f})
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
		mesh               *cadcore.PolyMesh
		unit, lengthUnit   string
		faces, holes, edge int
		genus              int
	}{
		{"box", mustMesh(cadcore.Box(0.02, 0.01, 0.03)), "", "SI_UNIT($,.METRE.)", 6, 0, 12, 0},
		{"plate", holedPlate(), "mm", "SI_UNIT(.MILLI.,.METRE.)", 10, 2, 24, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := solidBuilt(t, solidPart{name: tt.name, mesh: tt.mesh, color: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}})
			data, tris, err := EncodeSTEP(b, sceneexportsolid.SolidOptions{Unit: tt.unit, Name: "it's"})
			if err != nil {
				t.Fatal(err)
			}
			again, _, _ := EncodeSTEP(b, sceneexportsolid.SolidOptions{Unit: tt.unit, Name: "it's"})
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
		solidPart{name: "base", mesh: mustMesh(cadcore.Box(0.08, 0.008, 0.05)), color: math3d.Vec4{X: 1, W: 1}},
		solidPart{name: "lid", mesh: holedPlate(), pos: math3d.Vec3{Y: 0.05}, color: math3d.Vec4{Z: 1, W: 1}},
	)
	data, _, err := EncodeSTEP(b, sceneexportsolid.SolidOptions{Unit: "in"})
	if err != nil {
		t.Fatal(err)
	}
	es := parseStep(t, data)
	var products, solids, styled, usages, placed []string
	inch := false
	for _, en := range es {
		switch en.types[0] {
		case "PRODUCT":
			products = append(products, en.args)
		case "MANIFOLD_SOLID_BREP":
			solids = append(solids, en.args)
		case "STYLED_ITEM":
			styled = append(styled, en.args)
		case "NEXT_ASSEMBLY_USAGE_OCCURRENCE":
			usages = append(usages, en.args)
		case "CONTEXT_DEPENDENT_SHAPE_REPRESENTATION":
			placed = append(placed, en.args)
		case "CONVERSION_BASED_UNIT":
			inch = strings.HasPrefix(en.args, "'INCH'")
		}
	}
	if len(products) != 3 || len(solids) != 2 || len(styled) != 2 || len(usages) != 2 || len(placed) != 2 || !inch {
		t.Errorf("got %d products, %d solids, %d styled items, %d usages, %d placements, inch %v; want 3, 2, 2, 2, 2, true", len(products), len(solids), len(styled), len(usages), len(placed), inch)
	}
	// The parts are the components of one assembly, named after the file.
	if !slices.ContainsFunc(products, func(p string) bool { return strings.HasPrefix(p, "'kiln','kiln'") }) {
		t.Errorf("products = %v, want an assembly named kiln", products)
	}
	// The base, centred on the origin, has its top face Z-up at 0.004 m = 0.15748... in; the lid is written about its own origin and placed 0.05 m = 1.9685... in up.
	if !bytes.Contains(data, []byte(",0.15748031496063))")) {
		t.Errorf("no vertex at z = 0.004 m in inches")
	}
	if !bytes.Contains(data, []byte("CARTESIAN_POINT('',(0.,0.,1.96850393700787))")) || bytes.Contains(data, []byte(",2.15")) {
		t.Errorf("lid is not placed 0.05 m up with its geometry about its own origin")
	}
}

func TestEncodeSTEPRefusesOpenMesh(t *testing.T) {
	b := solidBuilt(t,
		solidPart{name: "ok", mesh: mustMesh(cadcore.Box(1, 1, 1)), color: math3d.Vec4{W: 1}},
		solidPart{name: "lid", mesh: openBox(), color: math3d.Vec4{W: 1}},
	)
	_, _, err := EncodeSTEP(b, sceneexportsolid.SolidOptions{})
	nse, ok := errors.AsType[*sceneexportsolid.NotSolidError](err)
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
	inv := mustMesh(cadcore.Box(1, 1, 1))
	for i := range inv.Faces {
		f := inv.Faces[i].Verts
		for a, z := 0, len(f)-1; a < z; a, z = a+1, z-1 {
			f[a], f[z] = f[z], f[a]
		}
	}
	_, _, err = EncodeSTEP(solidBuilt(t, solidPart{name: "inv", mesh: inv, color: math3d.Vec4{W: 1}}), sceneexportsolid.SolidOptions{})
	if nse, ok := errors.AsType[*sceneexportsolid.NotSolidError](err); !ok || nse.Issues[0].InvertedShells != 1 {
		t.Errorf("inside-out cube: err = %v, want one inverted shell", err)
	}
}

func TestEncodeSTEPMergesOnlyCoplanarTriangles(t *testing.T) {
	// A cylinder has flat caps, one face each, and a side whose quads each stay one face.
	cyl := mustMesh(cadcore.Cylinder(0.01, 0.02, 12))
	data, _, err := EncodeSTEP(solidBuilt(t, solidPart{name: "cyl", mesh: cyl, color: math3d.Vec4{W: 1}}), sceneexportsolid.SolidOptions{Unit: "mm"})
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
	data, _, err = EncodeSTEP(b, sceneexportsolid.SolidOptions{})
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

// surfacedBuilt is solidBuilt that also passes each part's curved CAD surfaces on, as kiln cad does.
func surfacedBuilt(t *testing.T, parts ...solidPart) (*scenemodel.Built, map[*scenemodel.Drawable]scenecore.DrawableSurfaces) {
	t.Helper()
	b := solidBuilt(t, parts...)
	hints := map[*scenemodel.Drawable]scenecore.DrawableSurfaces{}
	for i, p := range parts {
		var ds scenecore.DrawableSurfaces
		index := map[*cadcore.Surface]int32{}
		for _, tp := range p.mesh.Triangulate("") {
			ids := make([]int32, len(tp.Surfaces))
			for k, s := range tp.Surfaces {
				ids[k] = -1
				if s == nil {
					continue
				}
				id, ok := index[s]
				if !ok {
					id = int32(len(ds.Surfaces))
					index[s] = id
					v := func(p cadcore.Vec3) [3]float64 { return [3]float64{p.X, p.Y, p.Z} }
					ds.Surfaces = append(ds.Surfaces, scenecore.Surface{Kind: scenecore.SurfaceKind(s.Kind), Origin: v(s.Origin), Axis: v(s.Axis), Ref: v(s.Ref), Radius: s.Radius, Minor: s.Minor, Slope: s.Slope})
				}
				ids[k] = id
			}
			ds.Parts = append(ds.Parts, ids)
		}
		hints[b.Drawables[i]] = ds
	}
	return b, hints
}

// boredPlate is an 80 x 8 x 50 plate with four through holes of diameter 8 and 32 sides.
func boredPlate() *cadcore.PolyMesh {
	plate := mustMesh(cadcore.Box(80, 8, 50))
	for _, at := range [][2]float64{{-30, -15}, {30, -15}, {-30, 15}, {30, 15}} {
		h := mustMesh(cadcore.Cylinder(4, 20, 32))
		h.Translate(cadcore.Vec3{X: at[0], Z: at[1]})
		plate = mustMesh(cadcore.Boolean(plate, h, cadcore.BoolSubtract))
	}
	return plate
}

func TestEncodeSTEPAnalyticFaces(t *testing.T) {
	slanted := mustMesh(cadcore.Cylinder(0.004, 0.04, 32))
	slanted.Transform(cadcore.Mat4RotateX(math.Pi / 6))
	chamfered, _, err := cadcore.Bevel(mustMesh(cadcore.Cylinder(0.01, 0.02, 32)), cadcore.BevelOptions{Edges: cadcore.EdgeSelector{Kind: "top_rim"}, Width: 0.001})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		mesh  *cadcore.PolyMesh
		want  map[string]int
		genus int
	}{
		{"cylinder", mustMesh(cadcore.Cylinder(0.01, 0.02, 32)), map[string]int{"CYLINDRICAL_SURFACE": 1, "PLANE": 2, "CIRCLE": 2, "LINE": 1}, 0},
		{"plate", boredPlate(), map[string]int{"CYLINDRICAL_SURFACE": 4, "PLANE": 6, "CIRCLE": 8}, 4},
		{"frustum", mustMesh(cadcore.Cone(0.01, 0.004, 0.02, 32)), map[string]int{"CONICAL_SURFACE": 1, "PLANE": 2, "CIRCLE": 2}, 0},
		{"spike", mustMesh(cadcore.Cone(0.008, 0, 0.02, 32)), map[string]int{"CONICAL_SURFACE": 1, "PLANE": 1, "CIRCLE": 1}, 0},
		{"ball", mustMesh(cadcore.Sphere(0.01, 32, 16)), map[string]int{"SPHERICAL_SURFACE": 1, "PLANE": 0, "CIRCLE": 1}, 0},
		{"ring", mustMesh(cadcore.Torus(0.012, 0.003, 48, 24)), map[string]int{"TOROIDAL_SURFACE": 1, "CIRCLE": 2}, 1},
		{"tube", mustMesh(cadcore.Pipe(0.008, 0.005, 0.015, 32)), map[string]int{"CYLINDRICAL_SURFACE": 2, "PLANE": 2, "CIRCLE": 4}, 1},
		{"slanted", mustMesh(cadcore.Boolean(mustMesh(cadcore.Box(0.03, 0.01, 0.03)), slanted, cadcore.BoolSubtract)), map[string]int{"CYLINDRICAL_SURFACE": 1, "PLANE": 6, "ELLIPSE": 2}, 1},
		// A flat chamfer stays planar facets, which cut the exact cylinder in elliptic arcs.
		{"chamfer", chamfered, map[string]int{"CYLINDRICAL_SURFACE": 1, "PLANE": 34, "ELLIPSE": 32}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, hints := surfacedBuilt(t, solidPart{name: tt.name, mesh: tt.mesh, color: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}})
			opts := sceneexportsolid.SolidOptions{Unit: "mm", Surfaces: hints}
			data, _, err := EncodeSTEP(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			if again, _, _ := EncodeSTEP(b, opts); !bytes.Equal(data, again) {
				t.Fatal("EncodeSTEP is not deterministic")
			}
			es := parseStep(t, data)
			counts := map[string]int{}
			for _, en := range es {
				counts[en.types[0]]++
			}
			for k, n := range tt.want {
				if counts[k] != n {
					t.Errorf("%d %s, want %d", counts[k], k, n)
				}
			}
			v, e, f, holes, solids := stepTopology(t, es)
			if chi := v - e + f - holes; chi != 2*(1-tt.genus) || solids != 1 {
				t.Errorf("%d solids, V - E + F - H = %d - %d + %d - %d = %d, want 1 solid and %d", solids, v, e, f, holes, chi, 2*(1-tt.genus))
			}
			// The exact file is smaller than the faceted one.
			faceted, _, err := EncodeSTEP(b, sceneexportsolid.SolidOptions{Unit: "mm"})
			if err != nil {
				t.Fatal(err)
			}
			if len(data) >= len(faceted) {
				t.Errorf("analytic file has %d bytes, faceted %d", len(data), len(faceted))
			}
		})
	}
}

func TestEncodeSTEPAnalyticFallsBackToFacets(t *testing.T) {
	// Two crossing cylinders meet in a curve that is no line, circle or ellipse, so both stay faceted.
	cross := mustMesh(cadcore.Cylinder(0.004, 0.03, 32))
	cross.Transform(cadcore.Mat4RotateZ(math.Pi / 2))
	tee := mustMesh(cadcore.Boolean(mustMesh(cadcore.Cylinder(0.006, 0.04, 32)), cross, cadcore.BoolUnion))
	// A non-uniform scale makes an ellipsoid of a sphere, which drops its surface.
	squashed := mustMesh(cadcore.Sphere(0.01, 16, 8))
	squashed.Transform(cadcore.Mat4Scale(cadcore.Vec3{X: 1, Y: 0.5, Z: 1}))
	for name, m := range map[string]*cadcore.PolyMesh{"tee": tee, "squashed": squashed} {
		t.Run(name, func(t *testing.T) {
			b, hints := surfacedBuilt(t, solidPart{name: name, mesh: m, color: math3d.Vec4{W: 1}})
			data, _, err := EncodeSTEP(b, sceneexportsolid.SolidOptions{Surfaces: hints})
			if err != nil {
				t.Fatal(err)
			}
			es := parseStep(t, data)
			for _, en := range es {
				if strings.HasSuffix(en.types[0], "_SURFACE") || en.types[0] == "CIRCLE" || en.types[0] == "ELLIPSE" {
					t.Errorf("faceted fallback has %s", en.types[0])
				}
			}
			if _, _, _, _, solids := stepTopology(t, es); solids != 1 {
				t.Errorf("%d solids, want 1", solids)
			}
		})
	}
}

// TestEncodeSTEPNeedleTriangles writes boxes with a triangle about as high as float32 rounds along one edge, as a bevel of one segment leaves. It lies on the top and must not become a face, or a panic.
func TestEncodeSTEPNeedleTriangles(t *testing.T) {
	for i := range 60 {
		o := math3d.Vec3{X: float32(i%7) * 0.37, Y: float32(i%5) * 0.71, Z: float32(i%3) * 1.3}
		at := func(x, y, z float32) math3d.Vec3 {
			// Turned about Y so that the edge runs along no axis.
			return math3d.Vec3{X: o.X + 0.8*x + 0.6*z, Y: o.Y + y, Z: o.Z - 0.6*x + 0.8*z}
		}
		c := [8]math3d.Vec3{at(0, 0, 0), at(1, 0, 0), at(1, 0, 1), at(0, 0, 1), at(0, 1, 0), at(1, 1, 0), at(1, 1, 1), at(0, 1, 1)}
		m := at(0.1+float32(i)*0.013, 1, 0)
		m.Y -= float32(i%4) * 5e-8
		tris := [][3]math3d.Vec3{
			{c[0], c[1], c[2]}, {c[0], c[2], c[3]}, // bottom
			{c[4], c[7], c[6]}, {c[4], c[6], c[5]}, {c[4], c[5], m}, // top, with the needle
			{c[0], c[4], m}, {c[0], m, c[1]}, {c[1], m, c[5]}, // back, split at m
			{c[1], c[5], c[6]}, {c[1], c[6], c[2]},
			{c[2], c[6], c[7]}, {c[2], c[7], c[3]},
			{c[3], c[7], c[4]}, {c[3], c[4], c[0]},
		}
		var pos []math3d.Vec3
		for _, tr := range tris {
			pos = append(pos, tr[:]...)
		}
		layer, n := scene3d.NewNode("main"), scene3d.NewNode("box")
		_ = layer.AddChild(n)
		b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Drawables: []*scenemodel.Drawable{{Node: n, Object: "box", Parts: []scenemodel.Part{{Mesh: render3d.Mesh{Positions: pos}, Material: scenemodel.Material{BaseColor: math3d.Vec4{W: 1}}}}}}}
		data, _, err := EncodeSTEP(b, sceneexportsolid.SolidOptions{Unit: "mm"})
		if err != nil {
			t.Fatalf("box %d: %v", i, err)
		}
		if _, _, f, holes, solids := stepTopology(t, parseStep(t, data)); f != 6 || holes != 0 || solids != 1 {
			t.Errorf("box %d: %d faces with %d holes in %d solids, want 6, 0 and 1", i, f, holes, solids)
		}
	}
}
