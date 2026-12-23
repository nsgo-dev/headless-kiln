package blendtests

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// pointRecord is what testdata/gen/make_pointcloud_fixtures.py records from Blender's Python API for each point cloud object of testdata/pointcloud_b52.blend: its world matrix, column by column, and its points' positions, radii and attributes, byte colours as linear and as stored sRGB.
type pointRecord struct {
	Matrix     [16]float64 `json:"matrix"`
	Points     [][3]float64
	Radius     []float64
	Attributes map[string]struct {
		Type   string            `json:"type"`
		Values []json.RawMessage `json:"values"`
	} `json:"attributes"`
}

func readPointFixture(t *testing.T, opts sceneimport.BlendOptions) ([]byte, sceneimport.Report, map[string]pointRecord) {
	t.Helper()
	data, err := os.ReadFile("../testdata/pointcloud_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile("../testdata/pointcloud_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]pointRecord
	if err := json.Unmarshal(js, &rec); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", opts)
	if err != nil {
		t.Fatal(err)
	}
	return glb, rep, rec
}

// world returns point p of a record placed by its object's world matrix, in glTF's frame.
func (r pointRecord) world(p [3]float64) math3d.Vec3 {
	m := r.Matrix
	x := m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12]
	y := m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13]
	z := m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14]
	return math3d.Vec3{X: float32(x), Y: float32(z), Z: float32(-y)}
}

// values returns an attribute's values flattened, booleans as 0 or 1.
func (r pointRecord) values(t *testing.T, name string) []float32 {
	t.Helper()
	var out []float32
	for _, raw := range r.Attributes[name].Values {
		var b bool
		var x float64
		var xs []float64
		switch {
		case json.Unmarshal(raw, &b) == nil:
			out = append(out, map[bool]float32{false: 0, true: 1}[b])
		case json.Unmarshal(raw, &x) == nil:
			out = append(out, float32(x))
		case json.Unmarshal(raw, &xs) == nil:
			for _, v := range xs {
				out = append(out, float32(v))
			}
		default:
			t.Fatalf("attribute %s value %s", name, raw)
		}
	}
	return out
}

// nearAll reports whether a and b hold the same numbers to within tol.
func nearAll(a, b []float32, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > tol {
			return false
		}
	}
	return true
}

// TestConvertBlendPointClouds converts testdata/pointcloud_b52.blend, which Blender's glTF exporter writes as empty nodes, and holds each point cloud's POINTS primitive to what Blender's Python API gives: the points where Blender puts them in the world, the radii as _RADIUS, the first colour attribute as COLOR_0 and every other attribute under its underscored upper-case name, byte colours as normalized shorts of their linear values. The string attribute and the material are reported as left out.
func TestConvertBlendPointClouds(t *testing.T) {
	glb, rep, rec := readPointFixture(t, sceneimport.BlendOptions{})
	if rep.Points != 10 || rep.Triangles != 0 {
		t.Errorf("report counts %d points and %d triangles, want 10 and 0", rep.Points, rep.Triangles)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, n := range doc.Nodes {
		r, ok := rec[n.Name]
		if !ok {
			continue
		}
		seen[n.Name] = true
		if n.Mesh < 0 || len(doc.Meshes[n.Mesh].Primitives) != 1 {
			t.Fatalf("%s: mesh %d, want one primitive", n.Name, n.Mesh)
		}
		p := doc.Meshes[n.Mesh].Primitives[0]
		if p.Mode != gltf.ModePoints || len(p.Positions) != len(r.Points) {
			t.Fatalf("%s: mode %d with %d points, want points with %d", n.Name, p.Mode, len(p.Positions), len(r.Points))
		}
		for i, q := range p.Positions {
			if got, want := n.WorldMatrix.TransformPoint(q), r.world(r.Points[i]); got.Sub(want).Len() > 1e-4 {
				t.Errorf("%s point %d at %v, want %v", n.Name, i, got, want)
			}
		}
		want := map[string][]float32{"_RADIUS": nil}
		for _, x := range r.Radius {
			want["_RADIUS"] = append(want["_RADIUS"], float32(x))
		}
		for name := range r.Attributes {
			gl := strings.ToUpper(name)
			if !strings.HasPrefix(gl, "_") {
				gl = "_" + gl
			}
			want[gl] = r.values(t, name)
		}
		for name, w := range want {
			a, ok := p.Custom[name]
			if !ok || !nearAll(a.Data, w, 1e-4) {
				t.Errorf("%s %s = %v, want %v", n.Name, name, a.Data, w)
			}
		}
		if len(p.Custom) != len(want) {
			t.Errorf("%s has attributes %v, want %d", n.Name, p.Attributes, len(want))
		}
		var cols []float32
		for _, c := range p.Colors0 {
			cols = append(cols, c.X, c.Y, c.Z, c.W)
		}
		if n.Name == "Cloud" {
			if !nearAll(cols, r.values(t, "color"), 1e-5) {
				t.Errorf("Cloud COLOR_0 = %v, want its colour attribute", cols)
			}
			if a := p.Custom["_TINT"]; !a.Normalized || a.ComponentType != gltf.ComponentUnsignedShort {
				t.Errorf("_TINT is %d normalized %t, want normalized unsigned shorts", a.ComponentType, a.Normalized)
			}
		} else if cols != nil {
			t.Errorf("%s has colours %v, want none", n.Name, cols)
		}
	}
	if !seen["Cloud"] || !seen["Bare"] {
		t.Fatalf("nodes %v, want Cloud and Bare", seen)
	}
	for _, d := range []sceneimport.Drop{
		{Kind: "attribute", Target: "Cloud", Detail: "the string attribute name is left out: glTF has no type for it"},
		{Kind: "material", Target: "Cloud", Detail: "the point cloud's material is left out of its glTF points; -point-cloud spheres draws the points as spheres with it"},
	} {
		if !slices.Contains(rep.Dropped, d) {
			t.Errorf("report does not drop %+v: %+v", d, rep.Dropped)
		}
	}
}

// TestConvertBlendPointCloudSizes builds the converted fixture as an NSGo Game scene and holds each point it draws to its world-space diameter, twice the radius Blender gives it, which NSGo Game reads from _RADIUS.
func TestConvertBlendPointCloudSizes(t *testing.T) {
	glb, _, rec := readPointFixture(t, sceneimport.BlendOptions{})
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	sd := &sceneformat.SceneDoc{Version: 2, Name: "points", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: "points", Model: "points.glb"}}}}}
	b, err := scenemodel.Build(sd, scene3d.NewNode("root"), pointModels{"points.glb": doc})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, pc := range b.PointClouds {
		r, ok := rec[pc.Node.Name]
		if !ok {
			continue
		}
		seen++
		if !pc.SizeAttenuation || pc.Size != 1 || len(pc.Cloud.Sizes) != len(r.Radius) {
			t.Fatalf("%s: size %v, attenuated %t, %d sizes; want world sizes for %d points", pc.Node.Name, pc.Size, pc.SizeAttenuation, len(pc.Cloud.Sizes), len(r.Radius))
		}
		for i, s := range pc.Cloud.Sizes {
			if w := 2 * r.Radius[i]; math.Abs(float64(s)-w) > 1e-5 {
				t.Errorf("%s point %d is %v across, want %v", pc.Node.Name, i, s, w)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("the scene draws %d of the fixture's 2 point clouds", seen)
	}
}

type pointModels map[string]*gltf.Document

func (m pointModels) Model(path string) (*gltf.Document, error) { return m[path], nil }

// TestConvertBlendPointCloudSpheres draws the fixture's points as spheres: 80 triangles each, every vertex at its point's radius from the point in the world, carrying the point's attributes.
func TestConvertBlendPointCloudSpheres(t *testing.T) {
	glb, rep, rec := readPointFixture(t, sceneimport.BlendOptions{PointCloud: sceneimport.PointCloudSpheres})
	if rep.Points != 0 || rep.Triangles != 10*80 {
		t.Errorf("report counts %d points and %d triangles, want 0 and 800", rep.Points, rep.Triangles)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := rec["Cloud"]
	scale := float32(2)
	found := false
	for _, n := range doc.Nodes {
		if n.Name != "Cloud" || n.Mesh < 0 {
			continue
		}
		found = true
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			ids, radii := p.Custom["_ID"], p.Custom["_RADIUS"]
			if len(ids.Data) != len(p.Positions) || len(radii.Data) != len(p.Positions) {
				t.Fatalf("_ID and _RADIUS hold %d and %d values for %d vertices", len(ids.Data), len(radii.Data), len(p.Positions))
			}
			for v, q := range p.Positions {
				i := int(ids.Data[v]) - 100
				if i < 0 || i >= len(r.Points) {
					t.Fatalf("vertex %d has _ID %v", v, ids.Data[v])
				}
				d := n.WorldMatrix.TransformPoint(q).Sub(r.world(r.Points[i])).Len()
				if want := scale * float32(r.Radius[i]); math.Abs(float64(d-want)) > 1e-4 || math.Abs(float64(radii.Data[v])-r.Radius[i]) > 1e-6 {
					t.Errorf("vertex %d of point %d lies %v from it with _RADIUS %v, want %v and %v", v, i, d, radii.Data[v], want, r.Radius[i])
				}
			}
		}
	}
	if !found {
		t.Fatal("no Cloud mesh")
	}
}

// TestConvertBlendPointCloudMatrixAttribute converts the merge fixture (blendgeo testdata/gen/mesh/make_merge_fixtures.py), whose point clouds carry a 4x4 matrix attribute p6, and checks that each writes it as a MAT4 _P6 on its glTF points, every value as Blender evaluates it (merge_b52.json); addPointPrimitives knew no glTF type for 16 components and panicked.
func TestConvertBlendPointCloudMatrixAttribute(t *testing.T) {
	const dir = "../../../formats/blendgeo/testdata/mesh/"
	data, err := os.ReadFile(dir + "merge_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(dir + "merge_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Objects map[string]struct {
			PointCloud *struct {
				Attributes map[string]struct{ Data []byte } `json:"attributes"`
			} `json:"pointcloud"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(js, &rec); err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		Accessors []struct{ Type string }
		Meshes    []struct {
			Primitives []struct{ Attributes map[string]int }
		}
	}
	n := binary.LittleEndian.Uint32(glb[12:16])
	if err := json.Unmarshal(glb[20:20+n], &head); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for name, o := range rec.Objects {
		if o.PointCloud == nil {
			continue
		}
		raw := o.PointCloud.Attributes["p6"].Data
		want := make([]float32, len(raw)/4)
		for i := range want {
			want[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
		}
		i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name && n.Mesh >= 0 })
		if i < 0 {
			t.Errorf("%s: no node with a mesh", name)
			continue
		}
		var found bool
		for k, p := range doc.Meshes[doc.Nodes[i].Mesh].Primitives {
			a, ok := p.Custom["_P6"]
			if p.Mode != gltf.ModePoints || !ok {
				continue
			}
			found = true
			if typ := head.Accessors[head.Meshes[doc.Nodes[i].Mesh].Primitives[k].Attributes["_P6"]].Type; typ != "MAT4" || len(a.Data) != 16*len(p.Positions) {
				t.Errorf("%s: _P6 is a %s of %d values for %d points, want a MAT4", name, typ, len(a.Data), len(p.Positions))
			}
			if !nearAll(a.Data, want, 1e-6) {
				t.Errorf("%s: _P6 = %v, want %v", name, a.Data, want)
			}
		}
		if !found {
			t.Errorf("%s: no glTF points with _P6", name)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("the fixture records no point clouds")
	}
}
