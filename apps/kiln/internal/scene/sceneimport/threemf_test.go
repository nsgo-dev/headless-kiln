package sceneimport

import (
	"archive/zip"
	"bytes"
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/threemf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexport3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// package3MF zips model files (path to XML) into a 3MF package whose root model is 3D/3dmodel.model; rels gives each model file's relationships to other model files.
func package3MF(t *testing.T, models map[string]string, rels map[string][]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	add("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/>
</Types>`)
	relsXML := func(targets ...string) string {
		var sb strings.Builder
		sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
		for i, tg := range targets {
			sb.WriteString(`<Relationship Target="` + tg + `" Id="rel` + string(rune('0'+i)) + `" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/>`)
		}
		sb.WriteString(`</Relationships>`)
		return sb.String()
	}
	add("_rels/.rels", relsXML("/3D/3dmodel.model"))
	names := make([]string, 0, len(models))
	for n := range models {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		add(n, models[n])
		if r := rels[n]; len(r) > 0 {
			dir, base := n[:strings.LastIndexByte(n, '/')+1], n[strings.LastIndexByte(n, '/')+1:]
			add(dir+"_rels/"+base+".rels", relsXML(r...))
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// buildModel is a centimetre model requiring an extension the reader does not know: a triangle mesh object Tri of the base materials Red (its default) and Glass (one triangle's own), one triangle in a colour group; Pair, two components placing Tri, one moved 10 cm along X; and a build of Pair turned 90° about Z and raised 5 cm, and Tri twice.
const buildModel = `<?xml version="1.0" encoding="UTF-8"?>
<model unit="centimeter" xml:lang="en-US" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02" xmlns:m="http://schemas.microsoft.com/3dmanufacturing/material/2015/02" xmlns:x="http://example.com/unknown" requiredextensions="x">
  <resources>
    <basematerials id="1">
      <base name="Red" displaycolor="#FF0000"/>
      <base name="Glass" displaycolor="#0000FF80"/>
    </basematerials>
    <m:colorgroup id="5"><m:color color="#00FF00"/></m:colorgroup>
    <object id="2" name="Tri" type="model" pid="1" pindex="0">
      <mesh>
        <vertices>
          <vertex x="0" y="0" z="0"/>
          <vertex x="1" y="0" z="0"/>
          <vertex x="0" y="1" z="0"/>
          <vertex x="0" y="0" z="1"/>
        </vertices>
        <triangles>
          <triangle v1="0" v2="2" v3="1"/>
          <triangle v1="0" v2="1" v3="3" p1="1"/>
          <triangle v1="0" v2="3" v3="2" pid="5" p1="0"/>
          <triangle v1="1" v2="2" v3="3"/>
        </triangles>
      </mesh>
    </object>
    <object id="3" name="Pair" type="model">
      <components>
        <component objectid="2" transform="1 0 0 0 1 0 0 0 1 10 0 0"/>
        <component objectid="2"/>
      </components>
    </object>
  </resources>
  <build>
    <item objectid="3" transform="0 1 0 -1 0 0 0 0 1 0 0 5"/>
    <item objectid="2"/>
    <item objectid="2" transform="1 0 0 0 1 0 0 0 1 0 0 -3"/>
  </build>
</model>`

// TestRead3MFBuild reads build items at their transforms, components inside them, objects placed twice, base materials by a triangle's own property and its object's default, and reports what it leaves out.
func TestRead3MFBuild(t *testing.T) {
	data := package3MF(t, map[string]string{"3D/3dmodel.model": buildModel}, nil)
	b, rep, err := Read3MF(data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format != "3mf" || rep.Up != "+z" || rep.UnitScale != 0.01 || rep.Triangles != 16 || rep.Materials != 3 {
		t.Errorf("report %+v", rep)
	}
	kinds := dropKinds(rep)
	if !slices.Contains(kinds, "extension") || !slices.Contains(kinds, "property") {
		t.Errorf("dropped %+v, want the unknown required extension and the colour group reported", rep.Dropped)
	}
	for _, name := range []string{"Pair", "Tri", "Tri_2"} {
		if n := b.Objects[name]; n == nil {
			t.Errorf("object %s missing from %v", name, b.Objects)
		}
	}
	pair := b.Objects["Pair"]
	if pair == nil || len(pair.Children()) != 2 || pair.Children()[0].Name != "Tri" {
		t.Fatalf("Pair %v, want two Tri components", pair)
	}
	// Tri's (1, 0, 0) cm in the moved component, turned 90° about Z and raised 5 cm, is the file's (0, 11, 5) cm, glTF's (0, 0.05, -0.11) m.
	tris := trianglesByMaterial(b)
	if !slices.ContainsFunc(tris["Red"], func(p math3d.Vec3) bool { return near(p, math3d.Vec3{Y: 0.05, Z: -0.11}, 1e-6) }) {
		t.Errorf("Red corners %v, want one at (0, 0.05, -0.11)", tris["Red"])
	}
	// The third item lowers Tri 3 cm: its apex (0, 0, 1) cm is at glTF (0, -0.02, 0).
	if !slices.ContainsFunc(tris["Glass"], func(p math3d.Vec3) bool { return near(p, math3d.Vec3{Y: -0.02}, 1e-6) }) {
		t.Errorf("Glass corners %v, want one at (0, -0.02, 0)", tris["Glass"])
	}
	if n := len(tris["Red"]) / 3; n != 8 {
		t.Errorf("%d Red triangles, want 2 in each of 4 placements", n)
	}
	red, glass, grey := materialByName(b, "Red"), materialByName(b, "Glass"), materialByName(b, "default")
	if red == nil || glass == nil || grey == nil {
		t.Fatalf("materials Red %v Glass %v default %v", red, glass, grey)
	}
	if red.BaseColor != (math3d.Vec4{X: 1, W: 1}) || red.AlphaMode != render3d.AlphaOpaque {
		t.Errorf("Red %v %v", red.BaseColor, red.AlphaMode)
	}
	if glass.BaseColor.Z != 1 || math.Abs(float64(glass.BaseColor.W)-128.0/255) > 1e-6 || glass.AlphaMode != render3d.AlphaBlend {
		t.Errorf("Glass %v %v", glass.BaseColor, glass.AlphaMode)
	}
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
				t.Errorf("%s part %s has no normals", d.Object, p.Material.Name)
			}
		}
	}
}

// TestRead3MFProductionPaths resolves components and items through the Production extension's paths to objects of another model file whose ids the root model's reuse.
func TestRead3MFProductionPaths(t *testing.T) {
	root := `<?xml version="1.0" encoding="UTF-8"?>
<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02" xmlns:p="http://schemas.microsoft.com/3dmanufacturing/production/2015/06" requiredextensions="p">
  <resources>
    <object id="1" name="Assembly" type="model">
      <components><component p:path="/3D/Objects/part.model" objectid="1" transform="1 0 0 0 1 0 0 0 1 0 0 20"/></components>
    </object>
  </resources>
  <build><item objectid="1"/></build>
</model>`
	part := `<?xml version="1.0" encoding="UTF-8"?>
<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02">
  <resources>
    <basematerials id="7"><base name="Steel" displaycolor="#808080FF"/></basematerials>
    <object id="1" name="Part" type="model" pid="7" pindex="0">
      <mesh>
        <vertices><vertex x="0" y="0" z="0"/><vertex x="10" y="0" z="0"/><vertex x="0" y="10" z="0"/><vertex x="0" y="0" z="10"/></vertices>
        <triangles><triangle v1="0" v2="2" v3="1"/><triangle v1="0" v2="1" v3="3"/><triangle v1="0" v2="3" v3="2"/><triangle v1="1" v2="2" v3="3"/></triangles>
      </mesh>
    </object>
  </resources>
  <build/>
</model>`
	data := package3MF(t, map[string]string{"3D/3dmodel.model": root, "3D/Objects/part.model": part}, map[string][]string{"3D/3dmodel.model": {"/3D/Objects/part.model"}})
	b, rep, err := Read3MF(data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Triangles != 4 || len(rep.Dropped) != 0 {
		t.Errorf("report %+v", rep)
	}
	asm := b.Objects["Assembly"]
	if asm == nil || len(asm.Children()) != 1 || asm.Children()[0].Name != "Part" {
		t.Fatalf("Assembly %v, want the other file's Part inside it", asm)
	}
	// The part's apex (0, 0, 10) mm, raised 20 mm, is glTF's (0, 0.03, 0).
	if tris := trianglesByMaterial(b); !slices.ContainsFunc(tris["Steel"], func(p math3d.Vec3) bool { return near(p, math3d.Vec3{Y: 0.03}, 1e-6) }) {
		t.Errorf("Steel corners %v, want one at (0, 0.03, 0)", tris["Steel"])
	}
}

// TestRead3MFRefuses refuses packages that place nothing it can draw.
func TestRead3MFRefuses(t *testing.T) {
	for name, model := range map[string]string{
		"empty build": `<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources/><build/></model>`,
		"missing":     `<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources/><build><item objectid="9"/></build></model>`,
	} {
		if _, _, err := Read3MF(package3MF(t, map[string]string{"3D/3dmodel.model": model}, nil)); err == nil || !strings.Contains(err.Error(), "places no object") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := Read3MF([]byte("not a zip")); err == nil {
		t.Error("a file that is not a package was read")
	}
}

// doubling3MF is a package of levels+1 objects: object 1 a triangle, and each object above it two components placing the one below, the build placing the top one, so the full scene holds 2^levels triangles.
func doubling3MF(t *testing.T, levels int) []byte {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(`<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources>`)
	sb.WriteString(`<object id="1" type="model"><mesh><vertices><vertex x="0" y="0" z="0"/><vertex x="1" y="0" z="0"/><vertex x="0" y="1" z="0"/></vertices><triangles><triangle v1="0" v2="1" v3="2"/></triangles></mesh></object>`)
	for k := 1; k <= levels; k++ {
		id, below := strconv.Itoa(k+1), strconv.Itoa(k)
		sb.WriteString(`<object id="` + id + `" type="model"><components><component objectid="` + below + `"/><component objectid="` + below + `" transform="1 0 0 0 1 0 0 0 1 1 0 0"/></components></object>`)
	}
	sb.WriteString(`</resources><build><item objectid="` + strconv.Itoa(levels+1) + `"/></build></model>`)
	return package3MF(t, map[string]string{"3D/3dmodel.model": sb.String()}, nil)
}

// TestRead3MFBoundsPlacements stops expanding components that double at every level once they place too many objects or triangles, and reports it.
func TestRead3MFBoundsPlacements(t *testing.T) {
	defer func(p, tr int) { max3MFPlacements, max3MFTriangles = p, tr }(max3MFPlacements, max3MFTriangles)
	data := doubling3MF(t, 40)
	for _, tc := range []struct {
		name             string
		placements, tris int
		nodes, triangles int
	}{
		// Uncapped, 40 levels would place 2^41-1 objects.
		{"placements", 100, 1 << 24, 100, 0},
		{"triangles", 1 << 16, 10, 0, 10},
	} {
		max3MFPlacements, max3MFTriangles = tc.placements, tc.tris
		_, rep, err := Read3MF(data)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.nodes > 0 && rep.Nodes != tc.nodes {
			t.Errorf("%s: %d nodes, want %d", tc.name, rep.Nodes, tc.nodes)
		}
		if rep.Triangles > tc.placements || (tc.triangles > 0 && rep.Triangles != tc.triangles) {
			t.Errorf("%s: %d triangles", tc.name, rep.Triangles)
		}
		n := 0
		for _, d := range rep.Dropped {
			if d.Kind == "component" && strings.Contains(d.Detail, "the rest is left out") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: dropped %+v, want one component drop", tc.name, rep.Dropped)
		}
	}
	max3MFPlacements, max3MFTriangles = 1<<16, 1<<24
	if _, rep, err := Read3MF(doubling3MF(t, 4)); err != nil || rep.Triangles != 16 || len(rep.Dropped) != 0 {
		t.Errorf("a small doubling package: %+v, %v", rep, err)
	}
}

// tetra is a closed tetrahedron of edge s at o, in its node's space.
func tetra(o math3d.Vec3, s float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{o, o.Add(math3d.Vec3{X: s}), o.Add(math3d.Vec3{Z: -s}), o.Add(math3d.Vec3{Y: s})},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices:   []uint32{0, 2, 1, 0, 1, 3, 0, 3, 2, 1, 2, 3},
	}
}

// sortedTriangles lists each material's world triangles, each turned to start at its least corner and all sorted, so the order a writer welds and lists them in does not matter.
func sortedTriangles(b *scenemodel.Built) map[string][][3]math3d.Vec3 {
	less := func(a, c math3d.Vec3) int {
		return cmp.Or(cmp.Compare(math.Round(float64(a.X)*1e5), math.Round(float64(c.X)*1e5)), cmp.Compare(math.Round(float64(a.Y)*1e5), math.Round(float64(c.Y)*1e5)), cmp.Compare(math.Round(float64(a.Z)*1e5), math.Round(float64(c.Z)*1e5)))
	}
	out := map[string][][3]math3d.Vec3{}
	for name, cs := range trianglesByMaterial(b) {
		var ts [][3]math3d.Vec3
		for i := 0; i+2 < len(cs); i += 3 {
			tr := [3]math3d.Vec3{cs[i], cs[i+1], cs[i+2]}
			for less(tr[1], tr[0]) < 0 || less(tr[2], tr[0]) < 0 {
				tr = [3]math3d.Vec3{tr[1], tr[2], tr[0]}
			}
			ts = append(ts, tr)
		}
		slices.SortFunc(ts, func(a, c [3]math3d.Vec3) int { return cmp.Or(less(a[0], c[0]), less(a[1], c[1]), less(a[2], c[2])) })
		out[name] = ts
	}
	return out
}

// TestRead3MFRoundTrip reads what sceneexport3mf.Encode3MF writes back to the same triangles in world space, wound the same way, with the same base colours, and writes what it read to the same package.
func TestRead3MFRoundTrip(t *testing.T) {
	layer := scene3d.NewNode("main")
	a, c := scene3d.NewNode("redPart"), scene3d.NewNode("bluePart")
	a.SetPosition(math3d.Vec3{X: 0.05, Y: 0.01})
	c.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/3))
	_ = layer.AddChild(a)
	_ = layer.AddChild(c)
	red := scenemodel.Material{Name: "red", BaseColor: math3d.Vec4{X: 1, W: 1}}
	blue := scenemodel.Material{Name: "blue", BaseColor: math3d.Vec4{X: 0.2, Y: 0.4, Z: 1, W: 1}}
	src := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"redPart": a, "bluePart": c},
		Drawables: []*scenemodel.Drawable{
			{Node: a, Object: "redPart", Parts: []scenemodel.Part{{Mesh: tetra(math3d.Vec3{}, 0.02), Material: red, MaterialID: 1}}},
			{Node: c, Object: "bluePart", Parts: []scenemodel.Part{{Mesh: tetra(math3d.Vec3{X: 0.1}, 0.03), Material: blue, MaterialID: 2}}},
		},
	}
	names := map[uint32]string{1: "red", 2: "blue"}
	pkg, _, issues, err := sceneexport3mf.Encode3MF(src, sceneexportsolid.SolidOptions{MaterialNames: names})
	if err != nil || len(issues) > 0 {
		t.Fatalf("encode: %v %v", err, issues)
	}
	got, rep, err := Read3MF(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) > 0 || rep.UnitScale != 0.001 || rep.Triangles != 8 {
		t.Errorf("report %+v", rep)
	}
	if got.Objects["redPart"] == nil || got.Objects["bluePart"] == nil {
		t.Errorf("objects %v", got.Objects)
	}
	want, have := sortedTriangles(src), sortedTriangles(got)
	for name, ws := range want {
		hs := have[name]
		if len(hs) != len(ws) {
			t.Errorf("%s: %d triangles, want %d", name, len(hs), len(ws))
			continue
		}
		for i := range ws {
			for k := range 3 {
				if !near(hs[i][k], ws[i][k], 1e-6) {
					t.Errorf("%s triangle %d = %v, want %v", name, i, hs[i], ws[i])
					break
				}
			}
		}
	}
	for _, m := range []scenemodel.Material{red, blue} {
		g := materialByName(got, m.Name)
		if g == nil || !near(g.BaseColor.XYZ(), m.BaseColor.XYZ(), 0.005) || g.BaseColor.W != 1 {
			t.Errorf("material %s = %v, want %v", m.Name, g, m.BaseColor)
		}
	}
	gotNames := map[uint32]string{}
	for _, d := range got.Drawables {
		for _, p := range d.Parts {
			gotNames[p.MaterialID] = p.Material.Name
		}
	}
	again, _, _, err := sceneexport3mf.Encode3MF(got, sceneexportsolid.SolidOptions{MaterialNames: gotNames})
	if err != nil || !bytes.Equal(again, pkg) {
		t.Errorf("writing the package read back gives other bytes (%v)", err)
	}
	if _, rep2, err := Read3MF(pkg); err != nil || rep2.Triangles != rep.Triangles {
		t.Errorf("a second read differs: %v %+v", err, rep2)
	}
}

// TestThreeMFDrawGroupOrder checks that triangles group by base material in the order each is first named, the triangles without one moved last without reordering the others.
func TestThreeMFDrawGroupOrder(t *testing.T) {
	mesh := &threemf.Mesh{
		Positions: [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
		Triangles: [][3]uint32{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}},
		Materials: []int{-1, 3, 1, 3},
	}
	d := threeMFDraw(mesh, "m")
	if want := []int{3, 1, -1}; !slices.Equal(d.mats, want) {
		t.Fatalf("group materials = %v, want %v", d.mats, want)
	}
	want := [][]uint32{{0, 2, 1, 1, 2, 0}, {1, 0, 2}, {0, 1, 2}}
	if !slices.EqualFunc(d.mesh.groups, want, slices.Equal) {
		t.Errorf("groups = %v, want %v", d.mesh.groups, want)
	}
}

// TestRead3MFSocketName reads an object named like a socket, below which NSGo Game would draw nothing.
func TestRead3MFSocketName(t *testing.T) {
	data := package3MF(t, map[string]string{"3D/3dmodel.model": strings.ReplaceAll(strings.ReplaceAll(buildModel, `"Pair"`, `"socket_pair"`), `"Tri"`, `"tri-socket"`)}, nil)
	b, _, err := Read3MF(data)
	if err != nil {
		t.Fatal(err)
	}
	pair := b.Objects["socket-pair"]
	if pair == nil || len(pair.Children()) != 2 || pair.Children()[0].Name != "tri_socket" {
		t.Errorf("objects %v, want socket-pair over two tri_socket", b.Objects)
	}
}
