package gnimport

import (
	"bytes"
	"errors"
	"io/fs"
	"math"
	"path"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Import OBJ and Import STL read their files with NSGo Game's model importer (gltf.LoadModelFS), which gives triangles: an OBJ file's n-gons come triangulated as a fan, and its vertices split where their texture coordinates or normals differ. kiln welds the corners of each object back into vertices by their positions, numbered as the faces first use them, which is Blender's numbering when the file's faces use its vertices in the order it lists them. Where the importer's OBJ files differ from Blender's (n-gons, groups, vertex order, face order and normals) is https://github.com/nsgo-dev/nsgo-game/issues/4925.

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

// loadModel reads the model the node's Path names, nil when it cannot be read, as Blender gives nothing with an error on the node.
func loadModel(x *gn.Exec) (*gltf.Document, []byte, error) {
	p, err := x.Single("Path", gn.TString)
	if err != nil {
		return nil, nil, err
	}
	file := strings.ReplaceAll(p.Str(0), "\\", "/")
	if file == "" {
		return nil, nil, nil
	}
	if x.Env.Open == nil {
		return nil, nil, errNoFiles
	}
	cut := strings.LastIndex(file, "/") + 1
	fsys := modelFS{open: x.Env.Open, dir: file[:cut]}
	data, err := fsys.ReadFile(file[cut:])
	if err != nil {
		return nil, nil, nil
	}
	doc, err := gltf.LoadModelFS(fsys, file[cut:])
	if err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return doc, data, nil
}

// importSTL is the file's triangles as one mesh, corners at the same position one vertex, every face flat.
func importSTL(x *gn.Exec) error {
	doc, _, err := loadModel(x)
	if err != nil {
		return err
	}
	g := &gn.Geometry{}
	if doc != nil {
		for i := range doc.Meshes {
			if m := modelMesh(&doc.Meshes[i], false, false); m != nil {
				g.Mesh = m
				break
			}
		}
	}
	x.Set(x.Node.Outputs[0].Identifier, gn.GeometryValue(g))
	return nil
}

// importOBJ is an instance of each object of the file, a mesh named after it with its texture coordinates as UVMap and each face's material as material_index, in the order the object's faces use them. Normals the file gives are kept as custom normals on the corners, every face smooth; without them a face is flat unless the importer smoothed it, a smoothing group.
func importOBJ(x *gn.Exec) error {
	doc, data, err := loadModel(x)
	if err != nil {
		return err
	}
	in := &gn.Instances{}
	if doc != nil {
		normals := hasOBJNormals(data)
		var xf []gn.Mat4
		for i := range doc.Meshes {
			m := modelMesh(&doc.Meshes[i], true, normals)
			if m == nil {
				continue
			}
			in.Refs = append(in.Refs, int32(len(in.References)))
			in.References = append(in.References, &gn.Reference{Geometry: &gn.Geometry{Mesh: m, Name: doc.Meshes[i].Name}})
			xf = append(xf, gn.Identity)
		}
		a := gn.NewArray(gn.TMatrix, len(xf))
		for i, m := range xf {
			a.SetMat(i, m)
		}
		in.Set(&gn.Attribute{Name: "instance_transform", Domain: gn.Instance, DataType: gn.DFloat4x4, Data: a})
	}
	x.Set(x.Node.Outputs[0].Identifier, gn.GeometryValue(&gn.Geometry{Instances: in}))
	return nil
}

// hasOBJNormals reports whether the OBJ file lists vertex normals (vn statements), which the importer's normals then are rather than ones it works out.
func hasOBJNormals(data []byte) bool {
	for line := range bytes.Lines(data) {
		if f := bytes.Fields(line); len(f) > 0 && string(f[0]) == "vn" {
			return true
		}
	}
	return false
}

// modelMesh builds a mesh of the triangles of mesh's primitives, the material index of each its primitive's place in the mesh; obj adds UVMap and material_index, and normals the importer's normals as custom normals. Without normals, a face whose corners all have its own flat normal is sharp. It is nil for a mesh without triangles.
func modelMesh(mesh *gltf.Mesh, obj, normals bool) *gn.Mesh {
	type key [3]uint32
	verts := map[key]int32{}
	var pos []gn.Vec3
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	edges := map[[2]int32]int32{}
	var uvs, cn []gn.Vec3
	var mats []int32
	var sharp []bool
	hasUV := false
	for pi, p := range mesh.Primitives {
		if p.Mode != gltf.ModeTriangles {
			continue
		}
		hasUV = hasUV || p.TexCoords0 != nil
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
			mats = append(mats, int32(pi))
			flat := faceNormal(c)
			isSharp := !normals
			for k := range 3 {
				i := p.Indices[t+k]
				if p.TexCoords0 != nil {
					uv := p.TexCoords0[i]
					// The importer flips V to glTF's top-left origin; Blender keeps OBJ's.
					uvs = append(uvs, gn.Vec3{X: uv.X, Y: 1 - uv.Y})
				} else {
					uvs = append(uvs, gn.Vec3{})
				}
				var n gn.Vec3
				if p.Normals != nil {
					nv := p.Normals[i]
					n = gn.Vec3{X: nv.X, Y: nv.Y, Z: nv.Z}
				}
				cn = append(cn, n)
				if !normals && p.Normals != nil && !near(n, flat) {
					isSharp = false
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
	if obj && hasUV {
		a := gn.NewArray(gn.TVector, len(uvs))
		for i, v := range uvs {
			a.SetVec(i, v)
		}
		m.Set(&gn.Attribute{Name: "UVMap", Domain: gn.Corner, DataType: gn.DFloat2, Data: a})
	}
	if obj && normals {
		a := gn.NewArray(gn.TVector, len(cn))
		for i, v := range cn {
			a.SetVec(i, v)
		}
		m.Set(&gn.Attribute{Name: "custom_normal", Domain: gn.Corner, DataType: gn.DFloat3, Data: a})
	}
	sa := gn.NewArray(gn.TBool, len(sharp))
	copy(sa.B, sharp)
	m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sa})
	if obj {
		ma := gn.NewArray(gn.TInt, len(mats))
		copy(ma.I, mats)
		m.Set(&gn.Attribute{Name: "material_index", Domain: gn.Face, DataType: gn.DInt, Data: ma})
	}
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
