// Package threemf reads 3D Manufacturing Format packages (.3mf) far enough to import what printing and CAD tools write: the build items with their transforms, the mesh objects they place directly or through components (across the model files of the Production extension too), and the base materials their triangles name, in the model's own unit with Z up, as go3mf decodes them. It reports what it leaves out as warnings.
package threemf

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"

	"github.com/hpinc/go3mf"
	"github.com/hpinc/go3mf/production"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Warning is one feature of a package the reader left out or approximated.
type Warning struct {
	// Kind names the feature, such as property, extension, component or item.
	Kind string `json:"kind"`
	// Target names the object or element it was found on.
	Target string `json:"target,omitempty"`
	// Detail says what was done instead.
	Detail string `json:"detail,omitempty"`
}

// Model is a package's build: the items it places and the base materials their triangles use.
type Model struct {
	// Unit is the model's unit attribute, such as millimeter, and Meter the metres per unit.
	Unit  string
	Meter float64
	Items []*Item
	// Materials are the base materials the placed objects' triangles name, in the order first named.
	Materials []Material
	Warnings  []Warning
	// Objects counts the objects placed, each once, and Triangles their meshes' triangles.
	Objects   int
	Triangles int
}

// Item is one build item: an object placed by a transform.
type Item struct {
	Object    *Object
	Transform polymesh.Mat4
	// PartNumber is the item's partnumber attribute.
	PartNumber string
}

// Object is a mesh object or a components object. Placing the same object twice shares it.
type Object struct {
	// Name is the object's name, else object_<id>.
	Name string
	// Type is model, support, solidsupport, surface or other.
	Type       string
	Mesh       *Mesh
	Components []Component
}

// Component places an object inside another by a transform.
type Component struct {
	Object    *Object
	Transform polymesh.Mat4
}

// Mesh is an object's triangle mesh.
type Mesh struct {
	Positions [][3]float64
	Triangles [][3]uint32
	// Materials gives each triangle's index into Model.Materials, -1 for a triangle without a base material.
	Materials []int
}

// Material is one base material: its name and display colour, sRGB with alpha.
type Material struct {
	Name  string
	Color [4]uint8
}

// unitMeters are the metres in each unit a model may declare.
var unitMeters = map[go3mf.Units]float64{
	go3mf.UnitMicrometer: 1e-6,
	go3mf.UnitMillimeter: 1e-3,
	go3mf.UnitCentimeter: 1e-2,
	go3mf.UnitInch:       0.0254,
	go3mf.UnitFoot:       0.3048,
	go3mf.UnitMeter:      1,
}

// maxDepth bounds how deeply components may nest.
const maxDepth = 64

// known are the extensions the reader understands, or whose content it may leave out without changing the shape: the Production extension's paths and UUIDs and the Materials extension's property groups, which it reports where triangles use them.
var known = map[string]bool{
	production.Namespace: true,
	"http://schemas.microsoft.com/3dmanufacturing/material/2015/02": true,
}

type objKey struct {
	path string
	id   uint32
}

type matKey struct {
	path      string
	group, at uint32
}

type reader struct {
	m      *go3mf.Model
	out    *Model
	objs   map[objKey]*Object
	busy   map[objKey]bool
	mats   map[matKey]int
	warned map[string]bool
}

func (r *reader) warn(kind, target, detail string) {
	key := kind + "\x00" + target + "\x00" + detail
	if r.warned[key] {
		return
	}
	r.warned[key] = true
	r.out.Warnings = append(r.out.Warnings, Warning{Kind: kind, Target: target, Detail: detail})
}

// Read reads the 3MF package in data.
func Read(data []byte) (*Model, error) {
	var m go3mf.Model
	if err := go3mf.NewDecoder(bytes.NewReader(data), int64(len(data))).Decode(&m); err != nil {
		return nil, fmt.Errorf("3mf: %w", err)
	}
	r := &reader{m: &m, out: &Model{Unit: m.Units.String(), Meter: unitMeters[m.Units]}, objs: map[objKey]*Object{}, busy: map[objKey]bool{}, mats: map[matKey]int{}, warned: map[string]bool{}}
	if r.out.Meter == 0 {
		r.out.Unit, r.out.Meter = go3mf.UnitMillimeter.String(), 1e-3
	}
	for _, ext := range m.Extensions {
		if ext.IsRequired && !known[ext.Namespace] {
			r.warn("extension", ext.Namespace, "the model requires an extension the reader does not read; what it adds is left out")
		}
	}
	for i, it := range m.Build.Items {
		path := it.ObjectPath()
		o := r.object(path, it.ObjectID, 0)
		if o == nil {
			r.warn("item", "item "+strconv.Itoa(i+1), fmt.Sprintf("places object %d, which the model does not define; left out", it.ObjectID))
			continue
		}
		r.out.Items = append(r.out.Items, &Item{Object: o, Transform: matrix(it.Transform), PartNumber: it.PartNumber})
	}
	if len(r.out.Items) == 0 {
		return r.out, errors.New("3mf: the build places no object")
	}
	if r.out.Triangles == 0 {
		return r.out, errors.New("3mf: the objects the build places have no triangles")
	}
	return r.out, nil
}

// matrix turns a 3MF transform, zero when the attribute is absent, into a matrix: both are column-major for column vectors.
func matrix(t go3mf.Matrix) polymesh.Mat4 {
	if t == (go3mf.Matrix{}) {
		return polymesh.Identity()
	}
	var out polymesh.Mat4
	for i, v := range t {
		out[i] = float64(v)
	}
	return out
}

// object returns object id of the model file at path ("" for the root), read the first time; nil (warned) when it is missing or a component cycle reaches it.
func (r *reader) object(path string, id uint32, depth int) *Object {
	if path == r.m.Path {
		path = ""
	}
	key := objKey{path, id}
	if o, ok := r.objs[key]; ok {
		return o
	}
	if r.busy[key] || depth > maxDepth {
		r.warn("component", "object "+strconv.FormatUint(uint64(id), 10), "components nest too deeply or place an object inside itself; left out")
		return nil
	}
	src, ok := r.m.FindObject(path, id)
	if !ok {
		return nil
	}
	r.busy[key] = true
	defer delete(r.busy, key)
	o := &Object{Name: src.Name, Type: src.Type.String()}
	if o.Name == "" {
		o.Name = "object_" + strconv.FormatUint(uint64(id), 10)
	}
	switch {
	case src.Mesh != nil:
		o.Mesh = r.mesh(path, src, o.Name)
		r.out.Triangles += len(o.Mesh.Triangles)
		if len(o.Mesh.Triangles) == 0 {
			r.warn("mesh", o.Name, "the mesh has no triangles (a beam lattice or slice stack is not read)")
		}
	case src.Components != nil:
		for _, c := range src.Components.Component {
			cpath := c.ObjectPath(path)
			co := r.object(cpath, c.ObjectID, depth+1)
			if co == nil {
				if _, found := r.m.FindObject(cpath, c.ObjectID); !found {
					r.warn("component", o.Name, fmt.Sprintf("places object %d, which the model does not define; left out", c.ObjectID))
				}
				continue
			}
			o.Components = append(o.Components, Component{Object: co, Transform: matrix(c.Transform)})
		}
	}
	r.objs[key] = o
	r.out.Objects++
	return o
}

// mesh reads src's mesh: its vertices, its triangles that name vertices it has, and each triangle's base material, its own property or else the object's.
func (r *reader) mesh(path string, src *go3mf.Object, name string) *Mesh {
	sm := src.Mesh
	m := &Mesh{Positions: make([][3]float64, len(sm.Vertices.Vertex))}
	for i, v := range sm.Vertices.Vertex {
		m.Positions[i] = [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
	}
	n := uint32(len(m.Positions))
	bad := 0
	for _, t := range sm.Triangles.Triangle {
		if t.V1 >= n || t.V2 >= n || t.V3 >= n {
			bad++
			continue
		}
		m.Triangles = append(m.Triangles, [3]uint32{t.V1, t.V2, t.V3})
		m.Materials = append(m.Materials, r.material(path, t.PID, t.P1, name))
	}
	if bad > 0 {
		r.warn("mesh", name, fmt.Sprintf("%d triangles name vertices past the mesh's %d; left out", bad, n))
	}
	return m
}

// material returns the index of entry at of property group pid in the model file at path as a base material, -1 (warned) when pid names no base materials or at is past them; a pid of 0 is no property.
func (r *reader) material(path string, pid, at uint32, object string) int {
	if pid == 0 {
		return -1
	}
	key := matKey{path, pid, at}
	if i, ok := r.mats[key]; ok {
		return i
	}
	a, ok := r.m.FindAsset(path, pid)
	if !ok {
		r.warn("property", object, fmt.Sprintf("triangles name property group %d, which the model does not define; drawn without a material", pid))
		r.mats[key] = -1
		return -1
	}
	bm, ok := a.(*go3mf.BaseMaterials)
	if !ok {
		r.warn("property", object, fmt.Sprintf("triangles use property group %d, which is not base materials (a colour group, texture or composite); drawn without a material", pid))
		r.mats[key] = -1
		return -1
	}
	if int(at) >= len(bm.Materials) {
		r.warn("property", object, fmt.Sprintf("triangles name base material %d of %d in group %d; drawn without a material", at, len(bm.Materials), pid))
		r.mats[key] = -1
		return -1
	}
	b := bm.Materials[at]
	r.mats[key] = len(r.out.Materials)
	r.out.Materials = append(r.out.Materials, Material{Name: b.Name, Color: [4]uint8{b.Color.R, b.Color.G, b.Color.B, b.Color.A}})
	return r.mats[key]
}
