// Package gnimport evaluates the import nodes of Blender's geometry nodes that read a file the node's Path names, through gn.Env.Open: Import PLY with kiln's PLY reader, Import OBJ and Import STL with NSGo Game's model importer, Import CSV with the standard library's and Import Text. A file that cannot be read gives an empty result, as Blender gives with an error on the node.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_import_fixtures.py and make_import_mesh_fixtures.py, without reference to Blender's source code.
package gnimport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ply"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeImportPLY":  {Exec: importPLY},
		"GeometryNodeImportCSV":  {Exec: importCSV},
		"GeometryNodeImportText": {Exec: importText},
		"GeometryNodeImportOBJ":  {Exec: importOBJ},
		"GeometryNodeImportSTL":  {Exec: importSTL},
	}
}

// errNoFiles is returned where the evaluation cannot read files at all, so a result Blender reads from a file is not silently empty.
var errNoFiles = errors.New("files the node names cannot be read here")

// read returns the file the node's Path names, false when it cannot be read.
func read(x *gn.Exec) ([]byte, bool, error) {
	p, err := x.Single("Path", gn.TString)
	if err != nil {
		return nil, false, err
	}
	path := p.Str(0)
	if path == "" {
		return nil, false, nil
	}
	if x.Env.Open == nil {
		return nil, false, errNoFiles
	}
	data, err := x.Env.Open(path)
	return data, err == nil, nil
}

// importText is the file's text, whole.
func importText(x *gn.Exec) error {
	data, ok, err := read(x)
	if err != nil {
		return err
	}
	s := ""
	if ok && utf8.Valid(data) {
		s = string(data)
	}
	x.SetField("String", gn.Single(gn.StringValue(s)))
	return nil
}

// importCSV is a point cloud of one point per row after the header, each column whose every row holds a number an attribute named by the header: an integer one when every value is an integer, else a float one. Positions are zero; a column with any other value, or a row without it, is left out.
func importCSV(x *gn.Exec) error {
	data, ok, err := read(x)
	if err != nil {
		return err
	}
	delim, err := x.Single("Delimiter", gn.TString)
	if err != nil {
		return err
	}
	pc := &gn.PointCloud{}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, 0)})
	if ok {
		r := csv.NewReader(bytes.NewReader(data))
		if d, _ := utf8.DecodeRuneInString(delim.Str(0)); d != utf8.RuneError {
			r.Comma = d
		}
		r.FieldsPerRecord = -1
		var rows [][]string
		for {
			rec, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				rows = nil
				break
			}
			rows = append(rows, rec)
		}
		if len(rows) > 0 {
			pc = csvPoints(rows[0], rows[1:])
		}
	}
	x.Set("Point Cloud", gn.GeometryValue(&gn.Geometry{Points: pc}))
	return nil
}

func csvPoints(header []string, rows [][]string) *gn.PointCloud {
	pc := &gn.PointCloud{}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, len(rows))})
	for c, name := range header {
		// A column without rows has no type to take.
		ints, floats := len(rows) > 0, len(rows) > 0
		for _, row := range rows {
			if c >= len(row) {
				ints, floats = false, false
				break
			}
			if _, err := strconv.ParseInt(row[c], 10, 32); err != nil {
				ints = false
			}
			if _, err := strconv.ParseFloat(row[c], 32); err != nil {
				floats = false
			}
		}
		switch {
		case ints:
			a := gn.NewArray(gn.TInt, len(rows))
			for i, row := range rows {
				v, _ := strconv.ParseInt(row[c], 10, 32)
				a.I[i] = int32(v)
			}
			pc.Set(&gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DInt, Data: a})
		case floats:
			a := gn.NewArray(gn.TFloat, len(rows))
			for i, row := range rows {
				v, _ := strconv.ParseFloat(row[c], 32)
				a.F[i] = float32(v)
			}
			pc.Set(&gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DFloat, Data: a})
		}
	}
	return pc
}

// importPLY is the file's mesh: its vertices' positions, colours (Col, read as sRGB), texture coordinates (UVMap, from s and t or u and v) and other scalar properties as float point attributes, and its faces, every face flat-shaded when the file has no normals. Normals the file gives are not kept as custom normals.
func importPLY(x *gn.Exec) error {
	data, ok, err := read(x)
	if err != nil {
		return err
	}
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, 0)})
	if ok {
		if pm, err := readPLY(data); err == nil {
			m = pm
		}
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: m}))
	return nil
}

func readPLY(data []byte) (*gn.Mesh, error) {
	var pos []float32
	var uv [][2]float32
	var cols []float32
	extra := map[string][]float32{}
	var order []string
	var faces [][]int32
	normals := false
	_, err := ply.Read(bytes.NewReader(data), func(e *ply.Element, i int, row *ply.Row) error {
		switch e.Name {
		case "vertex":
			get := func(name string) (float64, ply.Type, bool) {
				k := e.Prop(name)
				if k < 0 || e.Props[k].List() {
					return 0, ply.None, false
				}
				return row.Values[k], e.Props[k].Type, true
			}
			for _, c := range "xyz" {
				v, _, _ := get(string(c))
				pos = append(pos, float32(v))
			}
			if _, _, ok := get("nx"); ok {
				normals = true
			}
			if s, _, ok := get("s"); ok {
				t, _, _ := get("t")
				uv = append(uv, [2]float32{float32(s), float32(t)})
			} else if u, _, ok := get("u"); ok {
				v, _, _ := get("v")
				uv = append(uv, [2]float32{float32(u), float32(v)})
			}
			if _, _, ok := get("red"); ok {
				for _, ch := range []string{"red", "green", "blue"} {
					v, t, _ := get(ch)
					if !t.Float() {
						v /= 255
					}
					cols = append(cols, srgbToLinear(v))
				}
				a := 1.0
				if v, t, ok := get("alpha"); ok {
					a = v
					if !t.Float() {
						a /= 255
					}
				}
				cols = append(cols, float32(a))
			}
			for k, p := range e.Props {
				switch p.Name {
				case "x", "y", "z", "nx", "ny", "nz", "s", "t", "u", "v", "red", "green", "blue", "alpha":
					continue
				}
				if p.List() {
					continue
				}
				if _, ok := extra[p.Name]; !ok {
					order = append(order, p.Name)
				}
				extra[p.Name] = append(extra[p.Name], float32(row.Values[k]))
			}
		case "face":
			k := e.Prop("vertex_indices")
			if k < 0 {
				k = e.Prop("vertex_index")
			}
			if k < 0 || !e.Props[k].List() {
				return nil
			}
			f := make([]int32, len(row.Lists[k]))
			for j, v := range row.Lists[k] {
				f[j] = int32(v)
			}
			faces = append(faces, f)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	n := len(pos) / 3
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	p := gn.NewArray(gn.TVector, n)
	copy(p.F, pos)
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: p})
	edges := map[[2]int32]int32{}
	for _, f := range faces {
		ok := len(f) >= 3
		for _, v := range f {
			ok = ok && v >= 0 && int(v) < n
		}
		if !ok {
			continue
		}
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)+len(f)))
		addFace(m, edges, f)
	}
	if len(cols) == 4*n {
		a := gn.NewArray(gn.TColor, n)
		copy(a.F, cols)
		m.Set(&gn.Attribute{Name: "Col", Domain: gn.Point, DataType: gn.DFloatCol, Data: a})
	}
	if len(uv) == n {
		a := gn.NewArray(gn.TVector, len(m.CornerVerts))
		for c, v := range m.CornerVerts {
			a.SetVec(c, gn.Vec3{X: uv[v][0], Y: uv[v][1]})
		}
		m.Set(&gn.Attribute{Name: "UVMap", Domain: gn.Corner, DataType: gn.DFloat2, Data: a})
	}
	for _, name := range order {
		if vals := extra[name]; len(vals) == n {
			a := gn.NewArray(gn.TFloat, n)
			copy(a.F, vals)
			m.Set(&gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DFloat, Data: a})
		}
	}
	if !normals {
		a := gn.NewArray(gn.TBool, m.Faces())
		for i := range a.B {
			a.B[i] = true
		}
		m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: a})
	}
	return m, nil
}

// addFace adds face f's corners to m and the edges it brings, numbered as Blender numbers the edges of a mesh it builds from faces: for each corner in turn the edge from the corner before it, the lower vertex first.
func addFace(m *gn.Mesh, edges map[[2]int32]int32, f []int32) {
	n := len(f)
	for j, v := range f {
		u := f[(j+n-1)%n]
		key := [2]int32{min(u, v), max(u, v)}
		if _, ok := edges[key]; !ok {
			edges[key] = int32(len(m.Edges))
			m.Edges = append(m.Edges, key)
		}
	}
	for j, v := range f {
		w := f[(j+1)%n]
		m.CornerVerts = append(m.CornerVerts, v)
		m.CornerEdges = append(m.CornerEdges, edges[[2]int32{min(v, w), max(v, w)}])
	}
}

// srgbToLinear converts an sRGB colour channel from 0 to 1 to linear.
func srgbToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}
