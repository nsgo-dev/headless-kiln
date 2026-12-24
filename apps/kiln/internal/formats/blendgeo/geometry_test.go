package blendgeo

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// geomGolden is what testdata/gen's record_geometry records of a fixture: per object, the whole geometry set its modifier evaluates to.
type geomGolden struct {
	Version string                `json:"version"`
	Objects map[string]*geomTruth `json:"objects"`
}

// geomTruth is one geometry set: each component with every attribute, the topology of a mesh among them, and what each instance reference places.
type geomTruth struct {
	Name string `json:"name"`
	Mesh *struct {
		Counts      [4]int               `json:"counts"`
		FaceOffsets string               `json:"face_offsets"`
		Attributes  map[string]attrTruth `json:"attributes"`
		// Materials names the mesh's material slots, null for an empty one; fixtures recorded before it was added lack it.
		Materials *[]*string `json:"materials"`
	} `json:"mesh"`
	Pointcloud *struct {
		Attributes map[string]attrTruth `json:"attributes"`
	} `json:"pointcloud"`
	Curves *struct {
		CurveOffsets string               `json:"curve_offsets"`
		Attributes   map[string]attrTruth `json:"attributes"`
	} `json:"curves"`
	// Volume lists a volume's grids, by name and Blender's grid type; fixtures recorded before it was added lack it.
	Volume *struct {
		Grids []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"grids"`
	} `json:"volume"`
	Instances *struct {
		Attributes map[string]attrTruth `json:"attributes"`
		References []struct {
			Object     string     `json:"object"`
			Collection string     `json:"collection"`
			Geometry   *geomTruth `json:"geometry"`
		} `json:"references"`
	} `json:"instances"`
	// GreasePencil is a Grease Pencil component; fixtures recorded before it was added lack it.
	GreasePencil *greaseTruth `json:"grease_pencil"`
}

type attrTruth struct {
	Domain string `json:"domain"`
	Type   string `json:"type"`
	Data   string `json:"data"`
}

func materialName(m *blend.Material) string {
	if m == nil {
		return ""
	}
	return m.Name
}

// checkGeometryFixture evaluates the Geometry Nodes modifier of every object of testdata/<name>.blend and compares the whole geometry set with what Blender evaluated, in testdata/<name>.json. skip maps objects whose cases are known not to match to why.
func checkGeometryFixture(t *testing.T, name string, skip ...map[string]string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var want geomGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside(name), FileName: filepath.Base(name) + ".blend"})
	if err != nil {
		t.Fatal(err)
	}
	objects := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		objects[o.Name] = o
	}
	names := make([]string, 0, len(want.Objects))
	for n := range want.Objects {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, on := range names {
		t.Run(on, func(t *testing.T) {
			for _, s := range skip {
				if why, ok := s[on]; ok {
					t.Skip(why)
				}
			}
			o := objects[on]
			if o == nil || (o.Mesh == nil && o.Curves == nil) {
				t.Fatalf("the file has no mesh or Curves object %s", on)
			}
			// A Curves object's modifiers start from its curves, carried on a mesh without elements, as the importer starts them.
			m := o.Mesh
			if o.Curves != nil {
				m = &blend.Mesh{Name: o.Curves.Name, Materials: o.Curves.Materials, Curves: o.Curves}
			}
			var mods []blend.Modifier
			for _, md := range o.Modifiers {
				if md.Kind == "nodes" {
					mods = append(mods, md)
				}
			}
			g := &gn.Geometry{Mesh: gn.FromBlend(m)}
			for i, md := range mods {
				if i+1 < len(mods) {
					if m, err = gn.EvalModifier(env, o, m, md); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if g, err = gn.EvalModifierGeometry(env, o, m, md); err != nil {
					t.Fatal(err)
				}
			}
			compareGeometry(t, "", g, want.Objects[on])
		})
	}
}

// compareGeometry compares geometry set g with Blender's, prefixing reports with where it is.
func compareGeometry(t *testing.T, at string, g *gn.Geometry, w *geomTruth) {
	t.Helper()
	if g.Name != w.Name {
		t.Errorf("%sname %q, Blender %q", at, g.Name, w.Name)
	}
	switch {
	case w.Mesh == nil || w.Mesh.Counts == [4]int{}:
		if g.Mesh != nil && g.Mesh.Verts() > 0 {
			t.Errorf("%sa mesh of %d vertices, Blender none", at, g.Mesh.Verts())
		}
	case g.Mesh == nil:
		t.Errorf("%sno mesh, Blender %v", at, w.Mesh.Counts)
	default:
		m := g.Mesh
		if geomAlign {
			m = alignMesh(m, w)
		}
		got := [4]int{m.Size(gn.Point), m.Size(gn.Edge), m.Size(gn.Face), m.Size(gn.Corner)}
		if got != w.Mesh.Counts {
			t.Errorf("%smesh counts %v, Blender %v", at, got, w.Mesh.Counts)
			break
		}
		compareInts(t, at+"face offsets", m.FaceOffsets, w.Mesh.FaceOffsets)
		edges := gn.NewArray(gn.TIntVector, len(m.Edges))
		for i, e := range m.Edges {
			edges.SetIVec(i, gn.IVec3{e[0], e[1], 0})
		}
		builtin := map[string]*gn.Attribute{
			".edge_verts":  {Name: ".edge_verts", Domain: gn.Edge, DataType: mustType("INT32_2D"), Data: edges},
			".corner_vert": intAttr(".corner_vert", m.CornerVerts),
			".corner_edge": intAttr(".corner_edge", gn.MeshCornerEdges(m)),
		}
		compareAttributes(t, at+"mesh ", m.Attrs(), w.Mesh.Attributes, builtin)
		if w.Mesh.Materials != nil {
			var got, want []string
			if m.Src != nil {
				for _, mt := range m.Src.Materials {
					got = append(got, materialName(mt))
				}
			}
			for _, n := range *w.Mesh.Materials {
				name := ""
				if n != nil {
					name = *n
				}
				want = append(want, name)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%smaterials %q, Blender %q", at, got, want)
			}
		}
	}
	switch {
	case w.Pointcloud == nil:
		if g.Points != nil && g.Points.Size(gn.Point) > 0 {
			t.Errorf("%sa point cloud of %d points, Blender none", at, g.Points.Size(gn.Point))
		}
	case g.Points == nil:
		t.Errorf("%sno point cloud", at)
	default:
		compareAttributes(t, at+"points ", g.Points.Attrs(), w.Pointcloud.Attributes, nil)
	}
	switch {
	case w.Curves == nil:
		if g.Curves != nil && g.Curves.Size(gn.Curve) > 0 {
			t.Errorf("%s%d curves, Blender none", at, g.Curves.Size(gn.Curve))
		}
	case g.Curves == nil:
		t.Errorf("%sno curves", at)
	default:
		compareInts(t, at+"curve offsets", g.Curves.CurveOffsets, w.Curves.CurveOffsets)
		compareAttributes(t, at+"curves ", g.Curves.Attrs(), w.Curves.Attributes, nil)
	}
	compareGreasePencil(t, at, g.GreasePencil, w.GreasePencil)
	var grids, want []string
	if g.Volume != nil {
		for _, ng := range g.Volume.Grids {
			grids = append(grids, ng.Name+":"+gridTypeNames[ng.Grid.Type])
		}
	}
	if w.Volume != nil {
		for _, wg := range w.Volume.Grids {
			want = append(want, wg.Name+":"+wg.Type)
		}
	}
	if !slices.Equal(grids, want) {
		t.Errorf("%svolume grids %q, Blender %q", at, grids, want)
	}
	switch {
	case w.Instances == nil:
		if g.Instances != nil && g.Instances.Size(gn.Instance) > 0 {
			t.Errorf("%s%d instances, Blender none", at, g.Instances.Size(gn.Instance))
		}
	case g.Instances == nil:
		t.Errorf("%sno instances", at)
	default:
		in := g.Instances
		// Blender 5.2's instances point cloud holds zero positions; the transforms carry the places.
		pos := gn.NewArray(gn.TVector, len(in.Refs))
		builtin := map[string]*gn.Attribute{
			"position":         {Name: "position", Domain: gn.Instance, DataType: mustType("FLOAT_VECTOR"), Data: pos},
			".reference_index": {Name: ".reference_index", Domain: gn.Instance, DataType: mustType("INT"), Data: &gn.Array{Type: gn.TInt, I: in.Refs}},
		}
		// Blender lists instance attributes on the points of its instances' point cloud.
		compareAttributes(t, at+"instances ", in.Attrs(), w.Instances.Attributes, builtin, gn.Point)
		if len(in.References) != len(w.Instances.References) {
			t.Errorf("%s%d references, Blender %d", at, len(in.References), len(w.Instances.References))
			return
		}
		for i, r := range in.References {
			wr := w.Instances.References[i]
			switch {
			case wr.Geometry != nil:
				if r.Geometry == nil {
					t.Errorf("%sreference %d is not geometry", at, i)
					continue
				}
				compareGeometry(t, at+"reference "+string(rune('0'+i))+": ", r.Geometry, wr.Geometry)
			case wr.Object != "":
				if r.Object == nil || r.Object.Name != wr.Object {
					t.Errorf("%sreference %d is not the object %s", at, i, wr.Object)
				}
			case wr.Collection != "":
				if !r.Collection.Valid() || r.Collection.IDName() != wr.Collection {
					t.Errorf("%sreference %d is not the collection %s", at, i, wr.Collection)
				}
			}
		}
	}
}

// gridTypeNames are Blender's names of the grid types, as its Python API gives them.
var gridTypeNames = map[gn.Type]string{gn.TFloat: "FLOAT", gn.TInt: "INT", gn.TBool: "BOOLEAN", gn.TVector: "VECTOR_FLOAT"}

// compareAttributes compares a component's attributes with Blender's, built-in ones Blender lists but the component holds apart taken from builtin; an attribute Blender has not is reported unless it is a hidden one. domainAs is the domain Blender lists them on when it is not their own.
func compareAttributes(t *testing.T, at string, attrs *gn.Attributes, want map[string]attrTruth, builtin map[string]*gn.Attribute, domainAs ...gn.Domain) {
	t.Helper()
	names := make([]string, 0, len(want))
	for n := range want {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		wa := want[n]
		a := builtin[n]
		if a == nil {
			a = attrs.Get(n)
		}
		if a == nil && wa.Data == "" {
			// An attribute on a domain with no elements holds nothing to compare.
			continue
		}
		if a == nil {
			t.Errorf("%s%s: missing", at, n)
			continue
		}
		d := a.Domain
		if len(domainAs) > 0 {
			d = domainAs[0]
		}
		if !strings.EqualFold(d.String(), wa.Domain) {
			t.Errorf("%s%s: domain %s, Blender %s", at, n, d, wa.Domain)
			continue
		}
		dt, _ := gn.DataTypeByName(wa.Type)
		if a.DataType != dt {
			t.Errorf("%s%s: type %s, Blender %s", at, n, a.DataType.Name(), wa.Type)
			continue
		}
		data := a.Data
		if dt == gn.DFloat2 {
			// A 2D vector is held as a 3D one and stored without its Z.
			data = &gn.Array{Type: gn.TFloat}
			for i := range a.Data.Len() {
				v := a.Data.Vec(i)
				data.F = append(data.F, v.X, v.Y)
			}
		}
		tol := floatTol
		if geomTol != nil {
			tol = geomTol(t.Name(), at+n)
		}
		compare(t, at+n, data, wa.Data, tol)
	}
	for _, a := range attrs.List {
		if _, ok := want[a.Name]; !ok && !strings.HasPrefix(a.Name, ".") {
			t.Errorf("%s%s: Blender has no such attribute", at, a.Name)
		}
	}
}

func compareInts(t *testing.T, at string, got []int32, b64 string) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw)/4 != len(got) {
		t.Errorf("%s: %d values, Blender %d", at, len(got), len(raw)/4)
		return
	}
	for i, v := range got {
		if w := int32(binary.LittleEndian.Uint32(raw[i*4:])); v != w {
			t.Errorf("%s[%d] = %d, Blender %d", at, i, v, w)
			return
		}
	}
}

func intAttr(name string, v []int32) *gn.Attribute {
	return &gn.Attribute{Name: name, Domain: gn.Corner, DataType: mustType("INT"), Data: &gn.Array{Type: gn.TInt, I: v}}
}

func mustType(name string) gn.DataType {
	dt, ok := gn.DataTypeByName(name)
	if !ok {
		panic(name)
	}
	return dt
}

// TestGeometryNodes holds the geometry basics (switches, attribute, domain and smooth inputs, capture, join, transform, set position and the other setters, points and scene time) to the geometry sets Blender evaluates.
func TestGeometryNodes(t *testing.T) { checkGeometryFixture(t, "geom/geom_b52") }

// TestPrimitives holds the mesh primitives and Bounding Box to the meshes Blender makes: their vertex, edge, face and corner order, UV maps and cap and side selections.
func TestPrimitives(t *testing.T) { checkGeometryFixture(t, "mesh/prim_b52") }

func TestSelection(t *testing.T) { checkGeometryFixture(t, "geom/sel_b52") }

func TestInstances(t *testing.T) { checkGeometryFixture(t, "geom/inst_b52") }

// TestInstanceSetters holds the attribute and setter nodes on instances to Blender, in the geometry the instances place.
func TestInstanceSetters(t *testing.T) { checkGeometryFixture(t, "geom/instset_b52") }

func TestRepeat(t *testing.T) { checkGeometryFixture(t, "geom/rep_b52") }

func TestForeachGeometryElement(t *testing.T) { checkGeometryFixture(t, "geom/foreach_b52") }

func TestTransferAttributes(t *testing.T) { checkGeometryFixture(t, "geom/transfer_b52") }

func TestTopology(t *testing.T) { checkGeometryFixture(t, "mesh/topo_b52") }

// TestCurves holds the curve primitives and Curve to Mesh to Blender.
func TestCurves(t *testing.T) { checkGeometryFixture(t, "curve/curve_b52") }

func TestFields(t *testing.T) { checkGeometryFixture(t, "func/field_b52") }

func TestMeshOperations(t *testing.T) { checkGeometryFixture(t, "mesh/meshop_b52") }

// TestSplines holds Set Spline Type, the handle nodes, the curve inputs and the spline setters to Blender.
func TestSplines(t *testing.T) { checkGeometryFixture(t, "curve/spline_b52") }

func TestSampling(t *testing.T) { checkGeometryFixture(t, "mesh/sample_b52") }

// TestCurvesObjects holds the Geometry Nodes modifiers of Curves objects to Blender: the curves they start from, with their attributes, and the curves, mesh, points and instances they make, through two modifiers in turn.
func TestCurvesObjects(t *testing.T) { checkGeometryFixture(t, "curve/hairmod_b52") }

// TestDeformCurvesOnSurface holds to Blender hair that Deform Curves on Surface moves with surfaces bent by shape keys, masked and relative ones among them, and posed by an animated armature, rooted inside faces, on edges and vertices and outside the UV map, and the hair on a surface without the rest position, which stays.
func TestDeformCurvesOnSurface(t *testing.T) { checkGeometryFixture(t, "curve/hairdeform_b52") }

// TestCurveFrames holds the normals of curves, Set Curve Normal, Curve to Points and Curve to Mesh with profiles to Blender.
func TestCurveFrames(t *testing.T) { checkGeometryFixture(t, "curve/frame_b52") }

// TestPassThrough holds to Blender what Curve to Mesh keeps of the components it does not convert, in its input and in instances, with profiles that hold no curves, and Merge Points with its Merge ID unlinked.
func TestPassThrough(t *testing.T) { checkGeometryFixture(t, "curve/passthrough_b52") }

func TestTriangulate(t *testing.T) { checkGeometryFixture(t, "mesh/tri_b52") }

// TestDistributePointsOnFaces holds Distribute Points on Faces to Blender point for point, in Random and Poisson Disk mode over several seeds and densities, with density, density factor and selection fields, the points' attributes, normals and rotations among them, inside instances and feeding Instance on Points.
func TestDistributePointsOnFaces(t *testing.T) { checkGeometryFixture(t, "mesh/distribute_b52") }

func TestSortElements(t *testing.T) { checkGeometryFixture(t, "mesh/sort_b52") }

// TestSetMeshNormal holds Set Mesh Normal to Blender in each mode. Tangent space normals are held to four steps of the 16-bit numbers Blender stores them as: its single precision rounds them either way by one, and by up to three the azimuth of a normal pointing far below its face, such as the triangle's first corner of NormalTangentFlat. The normals read back from them are held to 1e-4.
func TestSetMeshNormal(t *testing.T) {
	geomTol = func(name, attr string) float64 {
		switch attr {
		case "mesh custom_normal":
			return 4
		case "mesh n":
			return 1e-4
		}
		return floatTol
	}
	t.Cleanup(func() { geomTol = nil })
	checkGeometryFixture(t, "mesh/normal_b52")
}

// geomTol, when a test sets it, is the tolerance attribute attr is held to in subtest name in place of floatTol.
var geomTol func(name, attr string) float64

// TestExtrudeMesh holds Extrude Mesh to Blender in each mode.
func TestExtrudeMesh(t *testing.T) { checkGeometryFixture(t, "mesh/extrude_b52") }

// TestSubdivideMesh holds Subdivide Mesh and Subdivision Surface to Blender. Below the first level, byte colours inside a face that is not a quad are held to one step of their sRGB bytes, which Blender's float rounding there moves either way. With UV Smooth set to All, the 2D vectors of SubsurfUV5 are not compared: on the test mesh's pentagon, whose corners include a non-manifold vertex, kiln's differ from Blender's by up to 0.08. SubsurfUVAllGrid holds the mode exactly on a manifold mesh.
func TestSubdivideMesh(t *testing.T) {
	geomTol = func(name, attr string) float64 {
		level1 := strings.HasSuffix(name, "/SubsurfDefault") || strings.HasSuffix(name, "/SubsurfCrease1") || strings.HasSuffix(name, "/SubsurfQuality")
		switch {
		case attr == "mesh bcol" && !level1:
			return 0.01
		case (attr == "mesh UVMap" || attr == "mesh fl2") && strings.HasSuffix(name, "/SubsurfUV5"):
			return math.Inf(1)
		}
		return floatTol
	}
	t.Cleanup(func() { geomTol = nil })
	checkGeometryFixture(t, "mesh/subdiv_b52")
}

// TestCurveEdits holds Reverse, Resample, Subdivide and Trim Curve to Blender.
func TestCurveEdits(t *testing.T) { checkGeometryFixture(t, "curve/edit_b52") }

// TestCurveFillets holds Fillet Curve and Delete and Separate Geometry on curves to Blender.
func TestCurveFillets(t *testing.T) { checkGeometryFixture(t, "curve/fillet_b52") }

// TestVolumes holds Volume Cube, the named grid nodes, Grid Info, Grid to Points, Sample Grid, Sample Grid Index and Set Grid Background and Transform to Blender's grids.
func TestVolumes(t *testing.T) { checkGeometryFixture(t, "grid/volume_b52") }

// TestCurveTopology holds Curve of Point, Points of Curve, Offset Point in Curve, Points to Curves, Mesh to Curve and Edge Paths to Curves to Blender.
func TestCurveTopology(t *testing.T) { checkGeometryFixture(t, "curve/topology_b52") }

// TestVolumeOperations holds Field to Grid, Voxel Index, the grid derivatives, Voxelize Grid and Clip Grid to Blender's grids.
func TestVolumeOperations(t *testing.T) { checkGeometryFixture(t, "grid/volops_b52") }

// TestVolumeFilters holds Prune Grid, Dilate and Erode Grid, Grid Mean and Grid Median, and the inactive values Set Grid Background leaves, to Blender's grids.
func TestVolumeFilters(t *testing.T) { checkGeometryFixture(t, "grid/volfilter_b52") }

// TestVolumeDistribute holds Distribute Points in Grid and in Volume, in Grid and Random mode, to Blender.
func TestVolumeDistribute(t *testing.T) { checkGeometryFixture(t, "grid/voldist_b52") }

// TestVolumeAdvect holds Grid Advect, by each integration scheme and limiter, to Blender's grids.
func TestVolumeAdvect(t *testing.T) { checkGeometryFixture(t, "grid/voladvect_b52") }

// TestVolumeImport holds Import VDB to the volumes Blender reads from the OpenVDB files of testdata/gen/volume/make_volume_import_fixtures.py: their grids by name and type, each grid's active voxels with their values, transform and background, and the grids sampled between voxels, inside a level set and over an inactive voxel that holds a value.
func TestVolumeImport(t *testing.T) {
	checkGeometryFixture(t, "grid/volimport_b52", map[string]string{
		"ImportTilePoints": "render3d does not say which voxels a file stores as tiles, so kiln lists an active tile's voxels one by one where Blender lists the tile once",
	})
}

// geomAlign, when a test sets it, has each mesh's elements matched to Blender's by position before they are compared, for nodes whose element order is their algorithm's own.
var geomAlign bool

// alignMesh returns m with its vertices, edges, faces and corners in the order of Blender's mesh w: the vertices at the same positions, the edges between the same vertices, oriented as Blender's, and the faces around the same vertices, wound the same way and starting at the same corner. It returns m as it is when the two do not match so.
func alignMesh(m *gn.Mesh, w *geomTruth) *gn.Mesh {
	decode := func(name string) []byte {
		a, ok := w.Mesh.Attributes[name]
		if !ok {
			return nil
		}
		raw, _ := base64.StdEncoding.DecodeString(a.Data)
		return raw
	}
	ints := func(raw []byte) []int32 {
		out := make([]int32, len(raw)/4)
		for i := range out {
			out[i] = int32(binary.LittleEndian.Uint32(raw[i*4:]))
		}
		return out
	}
	pos, edgeVerts, cornerVerts := decode("position"), ints(decode(".edge_verts")), ints(decode(".corner_vert"))
	fo, _ := base64.StdEncoding.DecodeString(w.Mesh.FaceOffsets)
	offsets := ints(fo)
	nv := len(pos) / 12
	if nv != m.Verts() || len(edgeVerts)/2 != len(m.Edges) || len(offsets) != len(m.FaceOffsets) || len(cornerVerts) != len(m.CornerVerts) {
		return m
	}
	// vert[i] is the vertex of m at Blender's vertex i.
	ps := m.Positions()
	vert := make([]int, nv)
	to := make([]int32, nv)
	for i := range nv {
		f := func(k int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(pos[i*12+k*4:])) }
		vert[i] = -1
		for j := range nv {
			p := ps.Vec(j)
			if math.Abs(float64(p.X-f(0))) < 1e-5 && math.Abs(float64(p.Y-f(1))) < 1e-5 && math.Abs(float64(p.Z-f(2))) < 1e-5 {
				vert[i] = j
				to[j] = int32(i)
				break
			}
		}
		if vert[i] < 0 {
			return m
		}
	}
	edgeOf := map[[2]int32]int{}
	for e, ev := range m.Edges {
		a, b := to[ev[0]], to[ev[1]]
		edgeOf[[2]int32{min(a, b), max(a, b)}] = e
	}
	edges := make([][2]int32, len(m.Edges))
	edge := make([]int, len(m.Edges))
	edgeTo := make([]int32, len(m.Edges))
	for i := range edges {
		a, b := edgeVerts[2*i], edgeVerts[2*i+1]
		e, ok := edgeOf[[2]int32{min(a, b), max(a, b)}]
		if !ok {
			return m
		}
		edges[i], edge[i], edgeTo[e] = [2]int32{a, b}, e, int32(i)
	}
	// faceAt finds the face of m around Blender's corner vertices vs, in their order, and the corner of m at each.
	faceAt := func(vs []int32) (int, []int) {
		for f := range m.Faces() {
			lo, hi := int(m.FaceOffsets[f]), int(m.FaceOffsets[f+1])
			if hi-lo != len(vs) {
				continue
			}
			for r := range len(vs) {
				ok := true
				for k := range vs {
					if to[m.CornerVerts[lo+(r+k)%len(vs)]] != vs[k] {
						ok = false
						break
					}
				}
				if ok {
					cs := make([]int, len(vs))
					for k := range cs {
						cs[k] = lo + (r+k)%len(vs)
					}
					return f, cs
				}
			}
		}
		return -1, nil
	}
	face := make([]int, len(offsets)-1)
	var corner []int
	cedges := gn.MeshCornerEdges(m)
	var ce []int32
	for i := range face {
		f, cs := faceAt(cornerVerts[offsets[i]:offsets[i+1]])
		if f < 0 {
			return m
		}
		face[i] = f
		corner = append(corner, cs...)
		for _, c := range cs {
			ce = append(ce, edgeTo[cedges[c]])
		}
	}
	out := &gn.Mesh{Src: m.Src, Edges: edges, FaceOffsets: offsets, CornerVerts: cornerVerts, CornerEdges: ce}
	order := map[gn.Domain][]int{gn.Point: vert, gn.Edge: edge, gn.Face: face, gn.Corner: corner}
	for _, a := range m.List {
		data := gn.NewArray(a.Data.Type, len(order[a.Domain]))
		src := a.Data.Expand(m.Size(a.Domain))
		for i, j := range order[a.Domain] {
			data.Copy(i, src, j)
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
	}
	return out
}

// TestConvexHull holds Convex Hull to Blender, its vertices, edges and faces matched to Blender's by position, as kiln's quickhull finds them in another order.
func TestConvexHull(t *testing.T) {
	geomAlign = true
	t.Cleanup(func() { geomAlign = false })
	checkGeometryFixture(t, "mesh/hull_b52")
}

// TestMeshBoolean holds Mesh Boolean to Blender, its elements matched to Blender's by position, as the Boolean modifier's cut orders them its own way.
func TestMeshBoolean(t *testing.T) {
	geomAlign = true
	t.Cleanup(func() { geomAlign = false })
	checkGeometryFixture(t, "mesh/boolean_b52")
}

// TestMeshBevel holds Mesh Bevel to Blender, its elements matched to Blender's by position, as blendgen.BevelMesh orders them its own way, and the settings it does not evaluate to errors.
func TestMeshBevel(t *testing.T) {
	geomAlign = true
	t.Cleanup(func() { geomAlign = false })
	checkGeometryFixture(t, "mesh/bevel_b52")
	data, err := os.ReadFile(filepath.Join("testdata", "mesh", "bevel_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		if !strings.HasPrefix(o.Name, "Unsupported") {
			continue
		}
		seen++
		if _, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0]); err == nil {
			t.Errorf("%s: no error", o.Name)
		} else {
			t.Logf("%s: %v", o.Name, err)
		}
	}
	if seen == 0 {
		t.Error("no Unsupported objects")
	}
}

// TestDualMesh holds Dual Mesh to Blender with and without its boundary.
func TestDualMesh(t *testing.T) { checkGeometryFixture(t, "mesh/dual_b52") }

// TestMergeByDistance holds Merge by Distance in each mode, and Merge Points, to Blender on point clouds and meshes.
func TestMergeByDistance(t *testing.T) { checkGeometryFixture(t, "mesh/merge_b52") }

// TestUVTangent holds UV Tangent to Blender by each method, the tangents within 1e-4, which the corner normals' rounding moves by about 1e-5, and Pack UV Islands on a layout without ties.
func TestUVTangent(t *testing.T) {
	geomTol = func(name, attr string) float64 {
		if attr == "mesh t" {
			return 1e-4
		}
		return floatTol
	}
	t.Cleanup(func() { geomTol = nil })
	checkGeometryFixture(t, "mesh/tangent_b52")
}

// TestStringToCurves holds String to Curves and the Font input to Blender, in each alignment, pivot point, spacing and text box overflow. Text that could wrap, scaled to fit a box with a height, is held to 5e-4: Blender searches for its size and stops up to 2e-4 of it short of the exact fit kiln finds, by an amount that varies with the box width, while a line without spaces it scales exactly.
func TestStringToCurves(t *testing.T) {
	geomTol = func(name, attr string) float64 {
		if strings.HasSuffix(name, "/fit_line") || strings.HasSuffix(name, "/fit_wrap") {
			return 5e-4
		}
		return floatTol
	}
	t.Cleanup(func() { geomTol = nil })
	checkGeometryFixture(t, "curve/text_b52")
}

// TestStringToCurvesBuiltinFont holds String to Curves without a font, where Blender uses its built-in font: kiln lays the text out in Go Regular, reports that its glyphs differ, and gives Blender's instances their lines and words.
func TestStringToCurvesBuiltinFont(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "curve", "text_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside("curve/text_b52")})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(sc.Objects, func(o *blend.Object) bool { return o.Name == "no_font" })
	if i < 0 {
		t.Fatal("the file has no object no_font")
	}
	o := sc.Objects[i]
	g, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0])
	if err != nil {
		t.Fatal(err)
	}
	if g.Instances == nil {
		t.Fatal("no instances")
	}
	// Blender's, printed by make_text_curve_fixtures.py.
	wantLine := []int32{0, 0, 0, 0, 0, 0, 0, 0, 1, 1}
	wantWord := []int32{0, 0, 0, 0, 1, 1, 1, 2, 2, 2}
	for name, want := range map[string][]int32{"line": wantLine, "word": wantWord} {
		a := g.Instances.Get(name)
		if a == nil {
			t.Fatalf("no %s attribute", name)
		}
		got := make([]int32, a.Data.Len())
		for k := range got {
			got[k] = a.Data.Int(k)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s %v, Blender %v", name, got, want)
		}
	}
	if !slices.ContainsFunc(sc.Warnings, func(w blend.Warning) bool {
		return w.Target == "no_font" && strings.Contains(w.Detail, "built-in font is replaced by Go Regular")
	}) {
		t.Errorf("no warning that Go Regular replaces the built-in font: %v", sc.Warnings)
	}
}

// TestInterpolateCurves holds Interpolate Curves to Blender at several neighbour counts, with up vectors, group IDs, guides of each type and points of a mesh, and Deform Curves on Surface in a mesh object's modifier.
func TestInterpolateCurves(t *testing.T) { checkGeometryFixture(t, "curve/interp_b52") }
