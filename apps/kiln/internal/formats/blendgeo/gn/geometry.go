package gn

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Geometry is a geometry set as geometry nodes pass it: at most one component of each kind, any of them nil. Nodes treat a Geometry as immutable and return a changed copy (Copy) rather than changing their input.
type Geometry struct {
	Mesh      *Mesh
	Points    *PointCloud
	Curves    *Curves
	Instances *Instances
	// Volume is a volume component, its grids by name.
	Volume *Volume
	// GreasePencil is a Grease Pencil component, its layers each a drawing of curves.
	GreasePencil *GreasePencil
	// Name is the geometry's name, as Set Geometry Name gives it.
	Name string
	// Bundle is the bundle Set Geometry Bundle gives the geometry, nil for none.
	Bundle *Bundle
}

// Copy returns a shallow copy of g whose components can be replaced; a component itself is changed through its own Copy.
func (g *Geometry) Copy() *Geometry {
	if g == nil {
		return &Geometry{}
	}
	out := *g
	return &out
}

// Components returns g's components in Blender's order: mesh, point cloud, instances, volume, curves, Grease Pencil.
func (g *Geometry) Components() []Component {
	if g == nil {
		return nil
	}
	var out []Component
	if g.Mesh != nil {
		out = append(out, g.Mesh)
	}
	if g.Points != nil {
		out = append(out, g.Points)
	}
	if g.Instances != nil {
		out = append(out, g.Instances)
	}
	if g.Volume != nil {
		out = append(out, g.Volume)
	}
	if g.Curves != nil {
		out = append(out, g.Curves)
	}
	if g.GreasePencil != nil {
		out = append(out, g.GreasePencil)
	}
	return out
}

// Component is one component of a geometry set: a mesh, point cloud, curves, instances, volume or Grease Pencil, with its attributes on the domains it has.
type Component interface {
	// Size is the element count of domain d, 0 for a domain the component does not have.
	Size(d Domain) int
	// Attrs are the component's attributes.
	Attrs() *Attributes
	// Adapt returns the values a of domain from interpolated to domain to, as Blender interpolates attributes between domains.
	Adapt(a *Array, from, to Domain) (*Array, error)
}

// Attribute is one named attribute: a value of its data type per element of its domain, held as the field type the data type evaluates as.
type Attribute struct {
	Name     string
	Domain   Domain
	DataType DataType
	Data     *Array
}

// Attributes are a component's attributes in the order they were added.
type Attributes struct {
	List []*Attribute
}

// Get returns the attribute named name, nil for none.
func (as *Attributes) Get(name string) *Attribute {
	for _, a := range as.List {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// Set adds attribute a or replaces the one of its name in place.
func (as *Attributes) Set(a *Attribute) {
	for i, b := range as.List {
		if b.Name == a.Name {
			as.List[i] = a
			return
		}
	}
	as.List = append(as.List, a)
}

// Remove removes the attribute named name.
func (as *Attributes) Remove(name string) {
	as.List = slices.DeleteFunc(as.List, func(a *Attribute) bool { return a.Name == name })
}

// Clone returns a copy of the list; the attributes themselves are shared, and replaced rather than changed.
func (as *Attributes) Clone() Attributes {
	return Attributes{List: slices.Clone(as.List)}
}

// Read returns attribute name of component comp on domain d, interpolated from its own domain, and false when comp has no such attribute; instances' position is their transforms' translation.
func Read(comp Component, name string, d Domain) (*Array, bool, error) {
	if in, ok := comp.(*Instances); ok && name == "position" && d == Instance {
		// An instance's position is the translation of its transform.
		out := NewArray(TVector, len(in.Refs))
		for i := range in.Refs {
			m := in.Transform(i)
			out.SetVec(i, Vec3{X: m[12], Y: m[13], Z: m[14]})
		}
		return out, true, nil
	}
	a := comp.Attrs().Get(name)
	if a == nil {
		return nil, false, nil
	}
	if a.Domain == d {
		return a.Data, true, nil
	}
	out, err := comp.Adapt(a.Data, a.Domain, d)
	return out, true, err
}

// Mesh is a mesh component: positions as the point attribute position, edges as vertex pairs, faces as runs of corners, and attributes on its points, edges, faces and corners.
type Mesh struct {
	Edges [][2]int32
	// FaceOffsets holds the first corner of each face and, last, the corner count.
	FaceOffsets []int32
	CornerVerts []int32
	CornerEdges []int32
	Attributes
	// Src is the .blend mesh the component was read from, which carries what nodes do not change, such as its materials, shape keys and vertex group weights, back to the importer; nil for a mesh nodes made.
	Src *blend.Mesh
	// topo is the adjacency the domain interpolation needs, built once.
	topo *meshTopo
	// groups names the attributes that are Src's vertex groups, and read holds the attributes as FromBlend read them, so ToBlend knows what changed.
	groups []string
	read   map[string]*Array
	// made holds the edges FromBlend made from the faces of a mesh that stores none.
	made [][2]int32
}

func (m *Mesh) Attrs() *Attributes { return &m.Attributes }

// Faces is the face count.
func (m *Mesh) Faces() int { return max(0, len(m.FaceOffsets)-1) }

// Verts is the vertex count.
func (m *Mesh) Verts() int {
	if a := m.Get("position"); a != nil {
		return a.Data.Len()
	}
	return 0
}

func (m *Mesh) Size(d Domain) int {
	switch d {
	case Point:
		return m.Verts()
	case Edge:
		return len(m.Edges)
	case Face:
		return m.Faces()
	case Corner:
		return len(m.CornerVerts)
	}
	return 0
}

// Positions returns the vertex positions.
func (m *Mesh) Positions() *Array {
	if a := m.Get("position"); a != nil {
		return a.Data
	}
	return NewArray(TVector, 0)
}

// Copy returns a copy of m whose attribute list can be changed; its arrays are shared.
func (m *Mesh) Copy() *Mesh {
	out := *m
	out.Attributes = m.Attributes.Clone()
	return &out
}

// PointCloud is a point cloud component: attributes on its points, position and radius among them.
type PointCloud struct {
	Attributes
}

func (p *PointCloud) Attrs() *Attributes { return &p.Attributes }

func (p *PointCloud) Size(d Domain) int {
	if d != Point {
		return 0
	}
	if a := p.Get("position"); a != nil {
		return a.Data.Len()
	}
	return 0
}

func (p *PointCloud) Adapt(a *Array, from, to Domain) (*Array, error) {
	if from == to {
		return a, nil
	}
	return nil, fmt.Errorf("a point cloud has no %s domain", to)
}

// Copy returns a copy of p whose attribute list can be changed.
func (p *PointCloud) Copy() *PointCloud { return &PointCloud{Attributes: p.Attributes.Clone()} }

// Curves is a curves component as Blender's CurvesGeometry keeps it: its points in runs, one per curve (CurveOffsets, the first point of each curve and, last, the point count), and attributes on its points and curves.
type Curves struct {
	CurveOffsets []int32
	Attributes
	// Layer is the Grease Pencil layer the curves are the drawing of while a node evaluates fields on them, nil otherwise.
	Layer *LayerOf
	// Materials are the material slots material_index indexes, as Grease Pencil to Curves carries a Grease Pencil's; nil for curves made otherwise.
	Materials []*blend.Material
}

func (c *Curves) Attrs() *Attributes { return &c.Attributes }

func (c *Curves) Size(d Domain) int {
	switch d {
	case Point:
		if len(c.CurveOffsets) == 0 {
			return 0
		}
		return int(c.CurveOffsets[len(c.CurveOffsets)-1])
	case Curve:
		return max(0, len(c.CurveOffsets)-1)
	}
	return 0
}

// Adapt gives each point its curve's value, and each curve the mean of its points'.
func (c *Curves) Adapt(a *Array, from, to Domain) (*Array, error) {
	switch {
	case from == to:
		return a, nil
	case from == Curve && to == Point:
		out := NewArray(a.Type, c.Size(Point))
		for k := range c.Size(Curve) {
			for p := c.CurveOffsets[k]; p < c.CurveOffsets[k+1]; p++ {
				out.Copy(int(p), a, k)
			}
		}
		return out, nil
	case from == Point && to == Curve:
		n := c.Size(Curve)
		groups := make([][]int32, n)
		for k := range n {
			for p := c.CurveOffsets[k]; p < c.CurveOffsets[k+1]; p++ {
				groups[k] = append(groups[k], p)
			}
		}
		return MixGroups(a, groups, true), nil
	}
	return nil, fmt.Errorf("curves have no %s domain", to)
}

// Copy returns a copy of c whose attribute list can be changed.
func (c *Curves) Copy() *Curves {
	out := *c
	out.Attributes = c.Attributes.Clone()
	return &out
}

// Instances is an instances component: each instance a reference to geometry placed by its transform, the instance attribute instance_transform, with attributes on its instances.
type Instances struct {
	// References are what the instances place; Refs gives each instance's index into them.
	References []*Reference
	Refs       []int32
	Attributes
}

// Reference is what an instance places: geometry, or an object or collection of the file.
type Reference struct {
	Geometry   *Geometry
	Object     *blend.Object
	Collection blend.Value
}

func (in *Instances) Attrs() *Attributes { return &in.Attributes }

func (in *Instances) Size(d Domain) int {
	if d != Instance {
		return 0
	}
	return len(in.Refs)
}

func (in *Instances) Adapt(a *Array, from, to Domain) (*Array, error) {
	if from == to {
		return a, nil
	}
	return nil, fmt.Errorf("instances have no %s domain", to)
}

// Copy returns a copy of in whose attribute list can be changed.
func (in *Instances) Copy() *Instances {
	out := *in
	out.Attributes = in.Attributes.Clone()
	return &out
}
