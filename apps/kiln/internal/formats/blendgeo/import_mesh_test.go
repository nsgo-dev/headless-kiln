package blendgeo

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// TestImportMeshNodes holds Import STL, and Import OBJ of a file of triangles without normals, to the geometry sets Blender evaluates.
func TestImportMeshNodes(t *testing.T) { checkGeometryFixture(t, "import/import_mesh_b52") }

// TestImportOBJ holds Import OBJ of a file of quads and a pentagon with normals, texture coordinates and materials to what Blender evaluates, Blender's faces split into triangles as NSGo Game's importer gives them: a fan from the first corner, the first triangle (0, 1, 2) and then (i, i+1, 0). The vertices are compared by their positions, which kiln numbers as the faces first use them and Blender as the file lists them, and Blender's custom normals, held in its own encoding, not at all.
func TestImportOBJ(t *testing.T) {
	const name = "import/obj_b52"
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
	var o *blend.Object
	for _, so := range sc.Objects {
		if so.Name == "OBJShapes" {
			o = so
		}
	}
	if o == nil {
		t.Fatal("the file has no object OBJShapes")
	}
	g := &gn.Geometry{}
	for _, md := range o.Modifiers {
		if md.Kind == "nodes" {
			if g, err = gn.EvalModifierGeometry(env, o, o.Mesh, md); err != nil {
				t.Fatal(err)
			}
		}
	}
	w := want.Objects["OBJShapes"].Instances
	in := g.Instances
	if in == nil || len(in.References) != len(w.References) || len(in.Refs) != len(w.References) {
		t.Fatalf("instances %+v, Blender %d references", in, len(w.References))
	}
	compareAttributes(t, "instances ", in.Attrs(), map[string]attrTruth{"instance_transform": w.Attributes["instance_transform"]}, nil, gn.Point)
	for i, r := range in.References {
		wg := w.References[i].Geometry
		t.Run(wg.Name, func(t *testing.T) {
			if r.Geometry == nil || r.Geometry.Name != wg.Name || r.Geometry.Mesh == nil {
				t.Fatalf("reference %d is not a mesh named %s", i, wg.Name)
			}
			m := r.Geometry.Mesh
			wm := wg.Mesh
			attrs := wm.Attributes
			offsets := decodeInts(t, wm.FaceOffsets)
			corners := decodeInts(t, attrs[".corner_vert"].Data)
			wpos := decodeFloats(t, attrs["position"].Data)
			wuv := decodeFloats(t, attrs["UVMap"].Data)
			wmat := decodeInts(t, attrs["material_index"].Data)
			// The corners of Blender's faces, triangulated.
			var tri []int32
			var triFace []int
			for f := 0; f+1 < len(offsets); f++ {
				c := offsets[f]
				n := offsets[f+1] - c
				tri = append(tri, c, c+1, c+2)
				triFace = append(triFace, f)
				for k := int32(2); k+1 < n; k++ {
					tri = append(tri, c+k, c+k+1, c)
					triFace = append(triFace, f)
				}
			}
			if m.Verts() != wm.Counts[0] || m.Faces() != len(triFace) || len(m.CornerVerts) != len(tri) {
				t.Fatalf("%d vertices, %d faces, %d corners; Blender %d vertices and %d corners in %d triangles", m.Verts(), m.Faces(), len(m.CornerVerts), wm.Counts[0], len(tri), len(triFace))
			}
			pos := m.Attrs().Get("position").Data
			uv := m.Attrs().Get("UVMap")
			mat := m.Attrs().Get("material_index")
			sharp := m.Attrs().Get("sharp_face")
			if uv == nil || mat == nil || sharp == nil || m.Attrs().Get("custom_normal") == nil {
				t.Fatal("UVMap, material_index, sharp_face or custom_normal missing")
			}
			for f := range triFace {
				if int(m.FaceOffsets[f]) != f*3 {
					t.Fatalf("face %d starts at corner %d", f, m.FaceOffsets[f])
				}
				if got, w := mat.Data.I[f], wmat[triFace[f]]; got != w {
					t.Errorf("triangle %d: material_index %d, Blender %d", f, got, w)
				}
				if sharp.Data.B[f] {
					t.Errorf("triangle %d is sharp; Blender's faces with normals are smooth", f)
				}
			}
			for c, wc := range tri {
				p := pos.Vec(int(m.CornerVerts[c]))
				wv := corners[wc]
				if !near3(p, wpos[wv*3:wv*3+3]) {
					t.Errorf("corner %d at %v, Blender %v", c, p, wpos[wv*3:wv*3+3])
				}
				u := uv.Data.Vec(c)
				if !near3(gn.Vec3{X: u.X, Y: u.Y}, []float32{wuv[wc*2], wuv[wc*2+1], 0}) {
					t.Errorf("corner %d: UV %v, Blender %v", c, u, wuv[wc*2:wc*2+2])
				}
			}
		})
	}
}

func decodeFloats(t *testing.T, b64 string) []float32 {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	v := make([]float32, len(raw)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return v
}

func decodeInts(t *testing.T, b64 string) []int32 {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	v := make([]int32, len(raw)/4)
	for i := range v {
		v[i] = int32(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return v
}

func near3(a gn.Vec3, b []float32) bool {
	return closeTo(float64(a.X), float64(b[0]), floatTol) && closeTo(float64(a.Y), float64(b[1]), floatTol) && closeTo(float64(a.Z), float64(b[2]), floatTol)
}
