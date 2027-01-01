package gnimport

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

// Import STL reads its file with NSGo Game's model importer (gltf.LoadModelFS), which gives triangles whose vertices split where their normals differ; kiln welds the corners back into vertices by their positions, numbered as the faces first use them. Import OBJ reads its file's own polygons, vertices and objects with gltf.LoadOBJTopologyFS.

// modelFS reads the files a model names beside it through gn.Env.Open, the model's own directory as its root.
type modelFS struct {
	open func(path string) ([]byte, error)
	dir  string
}

func (m modelFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}
	data, err := m.open(m.dir + name)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}
	return data, nil
}

func (m modelFS) Open(name string) (fs.File, error) {
	data, err := m.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return &memFile{Reader: bytes.NewReader(data), name: path.Base(name), size: int64(len(data))}, nil
}

// memFile is a file read whole.
type memFile struct {
	*bytes.Reader
	name string
	size int64
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f, nil }
func (f *memFile) Close() error               { return nil }
func (f *memFile) Name() string               { return f.name }
func (f *memFile) Size() int64                { return f.size }
func (f *memFile) Mode() fs.FileMode          { return 0o444 }
func (f *memFile) ModTime() time.Time         { return time.Time{} }
func (f *memFile) IsDir() bool                { return false }
func (f *memFile) Sys() any                   { return nil }

// modelFile is the file the node's Path names, split into the file system of its directory and its name; the name is empty for no path.
func modelFile(x *gn.Exec) (modelFS, string, error) {
	p, err := x.Single("Path", gn.TString)
	if err != nil {
		return modelFS{}, "", err
	}
	file := strings.ReplaceAll(p.Str(0), "\\", "/")
	if file == "" {
		return modelFS{}, "", nil
	}
	if x.Env.Open == nil {
		return modelFS{}, "", errNoFiles
	}
	cut := strings.LastIndex(file, "/") + 1
	return modelFS{open: x.Env.Open, dir: file[:cut]}, file[cut:], nil
}

// unreadable reports whether err is a file that cannot be read, of which Blender gives nothing with an error on the node.
func unreadable(err error) bool {
	var pe *fs.PathError
	return errors.As(err, &pe)
}

// loadModel reads the model the node's Path names, nil when it cannot be read.
func loadModel(x *gn.Exec) (*gltf.Document, error) {
	fsys, name, err := modelFile(x)
	if err != nil || name == "" {
		return nil, err
	}
	doc, err := modelfile.LoadModelFS(fsys, name)
	if err != nil {
		if unreadable(err) {
			return nil, nil
		}
		return nil, err
	}
	return doc, nil
}

// importSTL is the file's triangles as one mesh, corners at the same position one vertex, every face flat.
func importSTL(x *gn.Exec) error {
	doc, err := loadModel(x)
	if err != nil {
		return err
	}
	g := &gn.Geometry{}
	if doc != nil {
		for i := range doc.Meshes {
			if m := modelMesh(&doc.Meshes[i]); m != nil {
				g.Mesh = m
				break
			}
		}
	}
	x.Set(x.Node.Outputs[0].Identifier, gn.GeometryValue(g))
	return nil
}

// importOBJ is an instance of each object of the file, split at its o statements only, a mesh named after it, or after the file for faces before any, of the vertices its faces use, in the order the file lists them, and its faces as the file lists them, with its texture coordinates as UVMap and each face's material as material_index, numbered in the order the object's faces first use them. Normals the file gives are kept as custom normals on the corners, every face smooth, a corner without one taking its shading normal; without them a face is smooth in a smoothing group and flat otherwise. All this is as Blender 5.2 imports the fixtures.
func importOBJ(x *gn.Exec) error {
	fsys, name, err := modelFile(x)
	if err != nil {
		return err
	}
	in := &gn.Instances{}
	// The node reads no material library: Blender's gives its meshes no materials.
	var data []byte
	if name != "" {
		data, _ = fsys.ReadFile(name)
	}
	if data != nil {
		top, err := gltf.LoadOBJTopology(data)
		if err != nil {
			return err
		}
		stem := strings.TrimSuffix(name, path.Ext(name))
		for _, o := range top.Objects {
			if m := objMesh(top, &o); m != nil {
				in.Refs = append(in.Refs, int32(len(in.References)))
				in.References = append(in.References, &gn.Reference{Geometry: &gn.Geometry{Mesh: m, Name: cmp.Or(o.Name, stem)}})
			}
		}
		a := gn.NewArray(gn.TMatrix, len(in.Refs))
		for i := range in.Refs {
			a.SetMat(i, gn.Identity)
		}
		in.Set(&gn.Attribute{Name: "instance_transform", Domain: gn.Instance, DataType: gn.DFloat4x4, Data: a})
	}
	x.Set(x.Node.Outputs[0].Identifier, gn.GeometryValue(&gn.Geometry{Instances: in}))
	return nil
}

// objMesh is the mesh of object o of OBJ file top, as importOBJ gives it; nil for an object without faces.
func objMesh(top *gltf.OBJTopology, o *gltf.OBJObject) *gn.Mesh {
	if len(o.Faces) == 0 {
		return nil
	}
	used := map[int]bool{}
	for _, f := range o.Faces {
		for _, c := range f.Corners {
			used[c.Position] = true
		}
	}
	order := slices.Sorted(maps.Keys(used))
	vert := make(map[int]int32, len(order))
	pa := gn.NewArray(gn.TVector, len(order))
	for i, v := range order {
		vert[v] = int32(i)
		p := top.Positions[v]
		pa.SetVec(i, gn.Vec3{X: p.X, Y: p.Y, Z: p.Z})
	}
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	edges := map[[2]int32]int32{}
	slot := map[int]int32{}
	var uvs, cn []gn.Vec3
	mats := make([]int32, 0, len(o.Faces))
	sharp := make([]bool, 0, len(o.Faces))
	normals := len(top.Normals) > 0
	for _, f := range o.Faces {
		vs := make([]int32, len(f.Corners))
		for k, c := range f.Corners {
			vs[k] = vert[c.Position]
			var uv gn.Vec3
			if c.TexCoord >= 0 {
				t := top.TexCoords[c.TexCoord]
				uv = gn.Vec3{X: t.X, Y: t.Y}
			}
			uvs = append(uvs, uv)
			// A zero normal is the corner's shading normal.
			var n gn.Vec3
			if c.Normal >= 0 {
				t := top.Normals[c.Normal]
				n = gn.Vec3{X: t.X, Y: t.Y, Z: t.Z}
			}
			cn = append(cn, n)
		}
		addFace(m, edges, vs)
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
		if f.Material >= 0 {
			if _, ok := slot[f.Material]; !ok {
				slot[f.Material] = int32(len(slot))
			}
		}
		mats = append(mats, slot[f.Material])
		sharp = append(sharp, !normals && f.SmoothingGroup == 0)
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pa})
	sa := gn.NewArray(gn.TBool, len(sharp))
	copy(sa.B, sharp)
	m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sa})
	ma := gn.NewArray(gn.TInt, len(mats))
	copy(ma.I, mats)
	m.Set(&gn.Attribute{Name: "material_index", Domain: gn.Face, DataType: gn.DInt, Data: ma})
	if len(top.TexCoords) > 0 {
		a := gn.NewArray(gn.TVector, len(uvs))
		for i, v := range uvs {
			a.SetVec(i, v)
		}
		m.Set(&gn.Attribute{Name: "UVMap", Domain: gn.Corner, DataType: gn.DFloat2, Data: a})
	}
	if normals {
		ns := make([][3]float32, len(cn))
		for i, v := range cn {
			ns[i] = [3]float32{v.X, v.Y, v.Z}
		}
		codes, sharpEdges := m.ToBlend().TangentSpaceNormals(ns)
		data := gn.NewArray(gn.TIntVector, len(codes))
		for i, c := range codes {
			data.I[i*3], data.I[i*3+1] = int32(c[0]), int32(c[1])
		}
		m.Set(&gn.Attribute{Name: "sharp_edge", Domain: gn.Edge, DataType: gn.DBool, Data: &gn.Array{Type: gn.TBool, B: sharpEdges}})
		m.Set(&gn.Attribute{Name: "custom_normal", Domain: gn.Corner, DataType: gn.DInt16x2, Data: data})
	}
	return m
}

// modelMesh builds a mesh of the triangles of mesh's primitives. A face whose corners all have its own flat normal is sharp. It is nil for a mesh without triangles.
func modelMesh(mesh *gltf.Mesh) *gn.Mesh {
	type key [3]uint32
	verts := map[key]int32{}
	var pos []gn.Vec3
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	edges := map[[2]int32]int32{}
	var sharp []bool
	for _, p := range mesh.Primitives {
		if p.Mode != gltf.ModeTriangles {
			continue
		}
		for t := 0; t+2 < len(p.Indices); t += 3 {
			var f [3]int32
			var c [3]gn.Vec3
			for k := range 3 {
				v := p.Positions[p.Indices[t+k]]
				c[k] = gn.Vec3{X: v.X, Y: v.Y, Z: v.Z}
				kk := key{posBits(v.X), posBits(v.Y), posBits(v.Z)}
				id, ok := verts[kk]
				if !ok {
					id = int32(len(pos))
					verts[kk] = id
					pos = append(pos, c[k])
				}
				f[k] = id
			}
			m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)+3))
			addFace(m, edges, f[:])
			flat := faceNormal(c)
			isSharp := true
			for k := range 3 {
				if p.Normals != nil {
					nv := p.Normals[p.Indices[t+k]]
					if !near(gn.Vec3{X: nv.X, Y: nv.Y, Z: nv.Z}, flat) {
						isSharp = false
					}
				}
			}
			sharp = append(sharp, isSharp)
		}
	}
	if len(pos) == 0 {
		return nil
	}
	pa := gn.NewArray(gn.TVector, len(pos))
	for i, p := range pos {
		pa.SetVec(i, p)
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pa})
	sa := gn.NewArray(gn.TBool, len(sharp))
	copy(sa.B, sharp)
	m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sa})
	return m
}

// posBits keys a coordinate by its bits, both zeros alike.
func posBits(v float32) uint32 {
	if v == 0 {
		return 0
	}
	return math.Float32bits(v)
}

// faceNormal is the unit normal of triangle c by its winding.
func faceNormal(c [3]gn.Vec3) gn.Vec3 {
	ux, uy, uz := float64(c[1].X-c[0].X), float64(c[1].Y-c[0].Y), float64(c[1].Z-c[0].Z)
	vx, vy, vz := float64(c[2].X-c[0].X), float64(c[2].Y-c[0].Y), float64(c[2].Z-c[0].Z)
	x, y, z := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	l := math.Sqrt(x*x + y*y + z*z)
	if l == 0 {
		return gn.Vec3{}
	}
	return gn.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func near(a, b gn.Vec3) bool {
	const eps = 1e-5
	return math.Abs(float64(a.X-b.X)) < eps && math.Abs(float64(a.Y-b.Y)) < eps && math.Abs(float64(a.Z-b.Z)) < eps
}
