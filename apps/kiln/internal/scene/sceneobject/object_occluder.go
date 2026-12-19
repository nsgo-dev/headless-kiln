package sceneobject

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Object occluder modes: the geometry kiln occluder fits inside each object.
const (
	ObjectOccluderBox       = "box"
	ObjectOccluderInnerHull = "inner-hull"
	ObjectOccluderVoxel     = "voxel"
)

const (
	// DefaultObjectOccluderMinSize is the largest extent in metres below which an object gets no occluder.
	DefaultObjectOccluderMinSize = 2.0
	// boxAutoCells and voxelAutoCells are the number of cells along an object's largest side when the cell size is automatic: a box only starts from the cells and then grows to the surface, while a voxel mesh keeps them, so it uses fewer to stay small.
	BoxAutoCells   = 32
	VoxelAutoCells = 16
	// innerHullMaxCuts bounds how many times an inner hull is cut back by a surface plane before kiln gives up on it.
	InnerHullMaxCuts = 64
	// innerHullMaxCandidates bounds the distinct surface planes weighed for one cut.
	InnerHullMaxCandidates = 128
)

// ObjectOccluderOptions configures BuildObjectOccluders.
type ObjectOccluderOptions struct {
	// Mode is ObjectOccluderBox, ObjectOccluderInnerHull or ObjectOccluderVoxel.
	Mode string
	// Shrink is the clearance in metres kept between the occluder and the object's surface.
	Shrink float64
	// MinSize is the largest extent in metres below which an object gets no occluder.
	MinSize float64
	// CellSize is the voxel edge in metres for box and voxel modes; 0 picks 1/32 (box) or 1/16 (voxel) of the object's largest side.
	CellSize float64
	// Skip, when set, returns why an object is left alone, or "" to fit one.
	Skip func(object string) string
}

// ObjectOccluder is the occluder fitted inside one object, in the object's own space, or why it has none.
type ObjectOccluder struct {
	Object string `json:"object"`
	Mode   string `json:"mode"`
	// Skipped says why the object has no occluder; empty when it has one.
	Skipped string `json:"skipped,omitempty"`
	// Extent is the object's largest side in metres.
	Extent float64 `json:"extent"`
	// Center and Size are a box occluder's local-space box.
	Center *[3]float64 `json:"center,omitempty"`
	Size   *[3]float64 `json:"size,omitempty"`
	// Triangles counts the occluder mesh's triangles (12 for a box).
	Triangles int `json:"triangles,omitempty"`
	// Areas and volumes are measured in the object's space; the ratios compare the occluder with the object's surface.
	MeshArea       float64 `json:"meshArea"`
	MeshVolume     float64 `json:"meshVolume"`
	OccluderArea   float64 `json:"occluderArea"`
	OccluderVolume float64 `json:"occluderVolume"`
	AreaRatio      float64 `json:"areaRatio"`
	VolumeRatio    float64 `json:"volumeRatio"`
	// Mesh is the occluder's closed triangle mesh in the object's space; nil when Skipped is set.
	Mesh *OccluderMesh `json:"-"`
}

// NormalizeObjectOccluderOptions checks opts.
func NormalizeObjectOccluderOptions(opts ObjectOccluderOptions) error {
	switch opts.Mode {
	case ObjectOccluderBox, ObjectOccluderInnerHull, ObjectOccluderVoxel:
	default:
		return fmt.Errorf("occluder: mode must be %s, %s or %s, got %q", ObjectOccluderBox, ObjectOccluderInnerHull, ObjectOccluderVoxel, opts.Mode)
	}
	for _, f := range []struct {
		name string
		v    float64
	}{{"shrink", opts.Shrink}, {"min-size", opts.MinSize}, {"cell-size", opts.CellSize}} {
		if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < 0 {
			return fmt.Errorf("occluder: %s must be >= 0 and finite, got %v", f.name, f.v)
		}
	}
	return nil
}

// largestCellBox returns the inclusive cell corners of the axis-aligned box of set cells with the most cells, the first found on a tie.
func LargestCellBox(cells []bool, dims [3]int) (c0, c1 [3]int, ok bool) {
	nx, ny, nz := dims[0], dims[1], dims[2]
	best := 0
	mask := make([]bool, nx*nz)
	heights := make([]int, nx)
	stack := make([]int, 0, nx+1)
	for y0 := range ny {
		for i := range mask {
			mask[i] = true
		}
		for y1 := y0; y1 < ny; y1++ {
			some := false
			for z := range nz {
				for x := range nx {
					i := z*nx + x
					mask[i] = mask[i] && cells[(y1*nz+z)*nx+x]
					some = some || mask[i]
				}
			}
			if !some {
				break
			}
			layers := y1 - y0 + 1
			if nx*nz*layers <= best {
				continue
			}
			clear(heights)
			for z := range nz {
				for x := range nx {
					if mask[z*nx+x] {
						heights[x]++
					} else {
						heights[x] = 0
					}
				}
				// Largest rectangle in the histogram of heights ending at row z.
				stack = stack[:0]
				for x := 0; x <= nx; x++ {
					h := 0
					if x < nx {
						h = heights[x]
					}
					for len(stack) > 0 && heights[stack[len(stack)-1]] >= h {
						top := stack[len(stack)-1]
						stack = stack[:len(stack)-1]
						left := 0
						if len(stack) > 0 {
							left = stack[len(stack)-1] + 1
						}
						w := x - left
						if vol := heights[top] * w * layers; heights[top] > 0 && vol > best {
							best = vol
							c0 = [3]int{left, y0, z - heights[top] + 1}
							c1 = [3]int{x - 1, y1, z}
						}
					}
					if x < nx {
						stack = append(stack, x)
					}
				}
			}
		}
	}
	return c0, c1, best > 0
}

// plane is the half-space n·x <= d.
type Plane struct {
	N [3]float64 `json:"-" yaml:"-" xml:"-"`
	D float64
}

func Quantize(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Round(v / step)
}

func UnitNormal(a, b, c [3]float64) ([3]float64, bool) {
	cr := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
	l := scenesculpt.Norm3(cr)
	if l <= 1e-18 {
		return cr, false
	}
	return scenesculpt.Scale3(cr, 1/l), true
}

func AabbOverlap(alo, ahi, blo, bhi [3]float64) bool {
	for a := range 3 {
		if alo[a] > bhi[a] || blo[a] > ahi[a] {
			return false
		}
	}
	return true
}

// polytope is a convex polyhedron as its faces, each a convex polygon wound counterclockwise seen from outside on its plane.
type Polytope struct {
	faces []polyFace
}

type polyFace struct {
	Plane
	pts [][3]float64
}

func BoxPolytope(lo, hi [3]float64) Polytope {
	var p Polytope
	for a := range 3 {
		u, v := (a+1)%3, (a+2)%3
		for _, s := range [2]float64{-1, 1} {
			var n [3]float64
			n[a] = s
			at := hi[a]
			if s < 0 {
				at = lo[a]
			}
			corner := func(cu, cv float64) [3]float64 {
				var q [3]float64
				q[a], q[u], q[v] = at, cu, cv
				return q
			}
			pts := [][3]float64{corner(lo[u], lo[v]), corner(hi[u], lo[v]), corner(hi[u], hi[v]), corner(lo[u], hi[v])}
			if s < 0 {
				slices.Reverse(pts)
			}
			p.faces = append(p.faces, polyFace{Plane: Plane{N: n, D: scenecore3.Dot3(n, pts[0])}, pts: pts})
		}
	}
	return p
}

func (p Polytope) Empty() bool { return len(p.faces) < 4 }

// clip returns the part of p on the side n·x <= d, with points within eps of the plane counted on it.
func (p Polytope) Clip(n [3]float64, d, eps float64) Polytope {
	outside, inside := false, false
	for _, f := range p.faces {
		for _, q := range f.pts {
			if s := scenecore3.Dot3(n, q) - d; s > eps {
				outside = true
			} else if s < -eps {
				inside = true
			}
		}
	}
	if !outside {
		return p
	}
	if !inside {
		return Polytope{}
	}
	var out Polytope
	var cap [][3]float64
	for _, f := range p.faces {
		var poly [][3]float64
		k := len(f.pts)
		for i := range k {
			a, b := f.pts[i], f.pts[(i+1)%k]
			da, db := scenecore3.Dot3(n, a)-d, scenecore3.Dot3(n, b)-d
			if math.Abs(da) <= eps {
				da = 0
			}
			if math.Abs(db) <= eps {
				db = 0
			}
			if da <= 0 {
				poly = append(poly, a)
			}
			if da == 0 {
				cap = append(cap, a)
			}
			if (da < 0 && db > 0) || (da > 0 && db < 0) {
				t := da / (da - db)
				x := scenecore1.Add3(a, scenesculpt.Scale3(scenecore3.Sub3(b, a), t))
				poly = append(poly, x)
				cap = append(cap, x)
			}
		}
		poly = dedupLoop(poly, eps)
		if len(poly) >= 3 {
			out.faces = append(out.faces, polyFace{Plane: f.Plane, pts: poly})
		}
	}
	cap = orderOnPlane(cap, n, eps)
	if len(cap) >= 3 {
		out.faces = append(out.faces, polyFace{Plane: Plane{N: n, D: d}, pts: cap})
	}
	if out.Empty() || out.Volume() <= eps*eps*eps {
		return Polytope{}
	}
	return out
}

// dedupLoop drops consecutive points of a closed loop that lie within eps of each other.
func dedupLoop(pts [][3]float64, eps float64) [][3]float64 {
	out := pts[:0:0]
	for _, q := range pts {
		if len(out) > 0 && scenesculpt.Norm3(scenecore3.Sub3(q, out[len(out)-1])) <= eps {
			continue
		}
		out = append(out, q)
	}
	for len(out) > 1 && scenesculpt.Norm3(scenecore3.Sub3(out[0], out[len(out)-1])) <= eps {
		out = out[:len(out)-1]
	}
	return out
}

// orderOnPlane removes duplicate points and orders the rest counterclockwise about n around their centroid.
func orderOnPlane(pts [][3]float64, n [3]float64, eps float64) [][3]float64 {
	var uniq [][3]float64
	for _, q := range pts {
		dup := false
		for _, u := range uniq {
			if scenesculpt.Norm3(scenecore3.Sub3(q, u)) <= eps {
				dup = true
				break
			}
		}
		if !dup {
			uniq = append(uniq, q)
		}
	}
	if len(uniq) < 3 {
		return uniq
	}
	var c [3]float64
	for _, q := range uniq {
		c = scenecore1.Add3(c, q)
	}
	c = scenesculpt.Scale3(c, 1/float64(len(uniq)))
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	u := scenecore3.Cross3(n, ref)
	u = scenesculpt.Scale3(u, 1/scenesculpt.Norm3(u))
	v := scenecore3.Cross3(n, u)
	angle := func(q [3]float64) float64 {
		d := scenecore3.Sub3(q, c)
		return math.Atan2(scenecore3.Dot3(d, v), scenecore3.Dot3(d, u))
	}
	slices.SortStableFunc(uniq, func(a, b [3]float64) int {
		aa, ab := angle(a), angle(b)
		switch {
		case aa < ab:
			return -1
		case aa > ab:
			return 1
		}
		return 0
	})
	return uniq
}

func (p Polytope) Bounds() (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, f := range p.faces {
		for _, q := range f.pts {
			for a := range 3 {
				lo[a] = math.Min(lo[a], q[a])
				hi[a] = math.Max(hi[a], q[a])
			}
		}
	}
	return lo, hi
}

func (p Polytope) Volume() float64 {
	v := 0.0
	for _, f := range p.faces {
		for i := 1; i+1 < len(f.pts); i++ {
			v += scenecore3.Dot3(f.pts[0], scenecore3.Cross3(f.pts[i], f.pts[i+1]))
		}
	}
	return v / 6
}

// separatesBox reports whether one face plane of p has the whole box [lo, hi] beyond it.
func (p Polytope) SeparatesBox(lo, hi [3]float64, eps float64) bool {
	for _, f := range p.faces {
		// The box corner least far along the face normal.
		var q [3]float64
		for a := range 3 {
			q[a] = hi[a]
			if f.N[a] > 0 {
				q[a] = lo[a]
			}
		}
		if scenecore3.Dot3(f.N, q)-f.D > eps {
			return true
		}
	}
	return false
}

// meetsTriangle reports whether triangle t touches p: what is left of it after clipping by every face plane, grown by eps, is not empty.
func (p Polytope) MeetsTriangle(t [3][3]float64, eps float64) bool {
	poly := [][3]float64{t[0], t[1], t[2]}
	for _, f := range p.faces {
		var next [][3]float64
		k := len(poly)
		for i := range k {
			a, b := poly[i], poly[(i+1)%k]
			da, db := scenecore3.Dot3(f.N, a)-f.D-eps, scenecore3.Dot3(f.N, b)-f.D-eps
			if da <= 0 {
				next = append(next, a)
			}
			if (da < 0 && db > 0) || (da > 0 && db < 0) {
				next = append(next, scenecore1.Add3(a, scenesculpt.Scale3(scenecore3.Sub3(b, a), da/(da-db))))
			}
		}
		if len(next) == 0 {
			return false
		}
		poly = next
	}
	return true
}

// mesh triangulates p's faces as fans with flat normals.
func (p Polytope) Mesh() *OccluderMesh {
	m := &OccluderMesh{}
	for _, f := range p.faces {
		base := uint32(len(m.Positions))
		for _, q := range f.pts {
			m.Positions = append(m.Positions, q)
			m.Normals = append(m.Normals, f.N)
		}
		for i := 1; i+1 < len(f.pts); i++ {
			m.Indices = append(m.Indices, base, base+uint32(i), base+uint32(i+1))
		}
	}
	return m
}

// boxOccluderMesh is the closed box [lo, hi] as 6 quads with outward normals.
func BoxOccluderMesh(lo, hi [3]float64) *OccluderMesh {
	return BoxPolytope(lo, hi).Mesh()
}

// triangles returns m's triangles.
func (m *OccluderMesh) Triangles() [][3][3]float64 {
	out := make([][3][3]float64, 0, len(m.Indices)/3)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		out = append(out, [3][3]float64{m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]})
	}
	return out
}

// surfaceAreaVolume returns the area of tris and the volume they enclose, by the divergence theorem, unsigned.
func SurfaceAreaVolume(tris [][3][3]float64) (area, volume float64) {
	for _, t := range tris {
		area += scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))) / 2
		volume += scenecore3.Dot3(t[0], scenecore3.Cross3(t[1], t[2])) / 6
	}
	return area, math.Abs(volume)
}

// OccluderPart is m as a part with a flat grey material, for a glTF node that a model-mode occluder draws.
func OccluderPart(m *OccluderMesh, meshID, materialID uint32) scenemodel.Part {
	pos := make([]math3d.Vec3, len(m.Positions))
	nrm := make([]math3d.Vec3, len(m.Normals))
	for i, p := range m.Positions {
		pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	for i, n := range m.Normals {
		nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
	return scenemodel.Part{
		Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, Indices: slices.Clone(m.Indices)},
		MeshID:     meshID,
		MaterialID: materialID,
		Material: scenemodel.Material{
			Name:      "occluder",
			BaseColor: math3d.Vec4{X: 0.45, Y: 0.48, Z: 0.55, W: 1},
			Roughness: 0.9,
		},
	}
}

// EncodeObjectOccluderGLB encodes m alone as a binary glTF whose one node, name, holds it at the origin.
func EncodeObjectOccluderGLB(name string, m *OccluderMesh) ([]byte, error) {
	if m == nil || len(m.Indices) == 0 {
		return nil, errors.New("occluder: empty occluder mesh")
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	if err := root.AddChild(n); err != nil {
		return nil, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: name, Parts: []scenemodel.Part{OccluderPart(m, 1, 1)}}},
		Meshes:    1,
		Materials: 1,
	}
	return sceneexportglb.EncodeGLBFull(b, nil)
}

// AddOccluderNode adds m as a child node named name of the node of object in b, in that object's space, and returns the function that removes it again.
func AddOccluderNode(b *scenemodel.Built, object, name string, m *OccluderMesh) (func(), error) {
	if b == nil {
		return nil, errors.New("scene: nil built scene")
	}
	parent := b.Objects[object]
	if parent == nil {
		return nil, fmt.Errorf("occluder: no object %q", object)
	}
	var taken bool
	var walk func(n *scene3d.Node)
	walk = func(n *scene3d.Node) {
		if n.Name == name {
			taken = true
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	walk(parent)
	if taken {
		return nil, fmt.Errorf("occluder: a node is already named %q", name)
	}
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			nextMesh = max(nextMesh, p.MeshID+1)
			nextMat = max(nextMat, p.MaterialID+1)
		}
	}
	node := scene3d.NewNode(name)
	node.Layer = parent.Layer
	if err := parent.AddChild(node); err != nil {
		return nil, err
	}
	d := &scenemodel.Drawable{Node: node, Object: object, Parts: []scenemodel.Part{OccluderPart(m, nextMesh, nextMat)}}
	b.Drawables = append(b.Drawables, d)
	return func() {
		parent.RemoveChild(node)
		if i := slices.Index(b.Drawables, d); i >= 0 {
			b.Drawables = slices.Delete(b.Drawables, i, i+1)
		}
	}, nil
}

// OccluderNodeName names the glTF node that holds an occluder mesh in the models kiln occluder writes.
const OccluderNodeName = "occluder"

// OccluderChildSuffix ends the ID of the child object kiln occluder adds to draw a model-mode occluder.
const OccluderChildSuffix = "_occluder"

// findObjectDoc returns the object of doc with id, searching children too.
func FindObjectDoc(doc *sceneformat.SceneDoc, id string) *sceneformat.ObjectDoc {
	var walk func(objs []sceneformat.ObjectDoc) *sceneformat.ObjectDoc
	walk = func(objs []sceneformat.ObjectDoc) *sceneformat.ObjectDoc {
		for i := range objs {
			if objs[i].ID == id {
				return &objs[i]
			}
			if o := walk(objs[i].Children); o != nil {
				return o
			}
		}
		return nil
	}
	for li := range doc.Layers {
		if o := walk(doc.Layers[li].Objects); o != nil {
			return o
		}
	}
	return nil
}

// ExistingOccluder returns, for ObjectOccluderOptions.Skip, why an object of doc keeps the occluder it has: it declares one, or has the child a previous run added.
func ExistingOccluder(doc *sceneformat.SceneDoc) func(object string) string {
	return func(object string) string {
		if doc == nil {
			return ""
		}
		o := FindObjectDoc(doc, object)
		if o == nil {
			return ""
		}
		if o.Occluder != nil {
			return "already has an occluder"
		}
		for _, c := range o.Children {
			if c.ID == object+OccluderChildSuffix {
				return "already has an occluder"
			}
		}
		return ""
	}
}

// ApplyObjectOccluders declares the occluders of occs in doc and returns the objects it wrote: a box as the object's own occluder {mode: box, center, size}, and a mesh as a child object <id>_occluder drawing the model modelRef names for it with occluder {mode: model}. Objects without an occluder, or that doc does not hold (such as those of an instanced scene), are left out.
func ApplyObjectOccluders(doc *sceneformat.SceneDoc, occs []ObjectOccluder, modelRef func(object string) string) ([]string, error) {
	if doc == nil {
		return nil, errors.New("scene: nil document")
	}
	if doc.Version < 2 {
		return nil, fmt.Errorf("occluder: an occluder needs scene version 2 or later, the scene is version %d", doc.Version)
	}
	var written []string
	for _, oc := range occs {
		if oc.Skipped != "" || oc.Mesh == nil {
			continue
		}
		o := FindObjectDoc(doc, oc.Object)
		if o == nil {
			continue
		}
		if oc.Mode == ObjectOccluderBox {
			c := [3]float32{float32(oc.Center[0]), float32(oc.Center[1]), float32(oc.Center[2])}
			sz := [3]float32{float32(oc.Size[0]), float32(oc.Size[1]), float32(oc.Size[2])}
			o.Occluder = &sceneformat.OccluderDoc{Mode: sceneformat.OccluderBox, Center: &c, Size: &sz}
		} else {
			o.Children = append(o.Children, sceneformat.ObjectDoc{
				ID:       oc.Object + OccluderChildSuffix,
				Model:    modelRef(oc.Object),
				Occluder: &sceneformat.OccluderDoc{Mode: sceneformat.OccluderModel},
			})
		}
		written = append(written, oc.Object)
	}
	return written, nil
}
