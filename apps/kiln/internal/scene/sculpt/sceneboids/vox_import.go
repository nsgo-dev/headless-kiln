package sceneboids

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// VoxPivot places the voxels of a converted .vox file relative to the origin.
type VoxPivot string

const (
	// VoxPivotBottomCenter centres the voxels' bounding box on X and Z and stands it on Y = 0, as a game asset is placed.
	VoxPivotBottomCenter VoxPivot = "bottom-center"
	// VoxPivotCenter centres the voxels' bounding box on the origin.
	VoxPivotCenter VoxPivot = "center"
	// VoxPivotOrigin keeps MagicaVoxel's world origin.
	VoxPivotOrigin VoxPivot = "origin"
)

// VoxColors is how a converted .vox file carries its palette colours.
type VoxColors string

const (
	// VoxColorsVertex writes each voxel's colour as a vertex colour.
	VoxColorsVertex VoxColors = "vertex"
	// VoxColorsTexture writes the palette as a 16x16 nearest-sampled texture that each face's UVs point into, as voxel art is often packed for engines.
	VoxColorsTexture VoxColors = "texture"
)

// DefaultVoxelSize is the edge of one voxel in metres when VoxOptions leaves it unset.
const DefaultVoxelSize = 0.1

// VoxOptions control ReadVox; the zero value uses DefaultVoxelSize, VoxPivotBottomCenter and VoxColorsVertex.
type VoxOptions struct {
	// VoxelSize is the edge of one voxel in metres.
	VoxelSize float64
	Pivot     VoxPivot
	Colors    VoxColors
}

// Check reports an option ReadVox refuses.
func (o VoxOptions) Check() error {
	_, err := o.WithDefaults()
	return err
}

func (o VoxOptions) WithDefaults() (VoxOptions, error) {
	if o.VoxelSize == 0 {
		o.VoxelSize = DefaultVoxelSize
	}
	if math.IsNaN(o.VoxelSize) || math.IsInf(o.VoxelSize, 0) || o.VoxelSize <= 0 {
		return o, fmt.Errorf("scene: voxel size must be positive metres, got %v", o.VoxelSize)
	}
	switch o.Pivot {
	case "":
		o.Pivot = VoxPivotBottomCenter
	case VoxPivotBottomCenter, VoxPivotCenter, VoxPivotOrigin:
	default:
		return o, fmt.Errorf("scene: voxel pivot must be bottom-center, center or origin, got %q", o.Pivot)
	}
	switch o.Colors {
	case "":
		o.Colors = VoxColorsVertex
	case VoxColorsVertex, VoxColorsTexture:
	default:
		return o, fmt.Errorf("scene: voxel colours must be vertex or texture, got %q", o.Colors)
	}
	return o, nil
}

// VoxReport describes what ReadVox read from a .vox file and what it left out.
type VoxReport struct {
	// Version is the file's format version, such as 150 or 200.
	Version int `json:"version"`
	// Models counts the file's SIZE and XYZI pairs, Instances the shapes placed in the scene and Voxels the voxels they place.
	Models    int `json:"models"`
	Instances int `json:"instances"`
	Voxels    int `json:"voxels"`
	// Triangles counts the triangles left after hidden faces are culled and coplanar faces of one colour merged.
	Triangles int `json:"triangles"`
	Materials int `json:"materials"`
	// DefaultPalette reports a file without an RGBA chunk, drawn in MagicaVoxel's documented default palette.
	DefaultPalette bool `json:"defaultPalette,omitempty"`
	// Size is the extent of the placed voxels in metres along X, Y (up) and Z.
	Size [3]float64 `json:"size"`
	// Dropped lists what the file holds that the conversion left out, in the order found.
	Dropped []VoxDrop `json:"dropped,omitempty"`
}

// VoxDrop is one feature of a .vox file the conversion left out.
type VoxDrop struct {
	// Kind names the feature, such as hidden, animation or material.
	Kind string `json:"kind"`
	// Target names the node, layer or palette index it was found on.
	Target string `json:"target,omitempty"`
	// Detail says what was done instead.
	Detail string `json:"detail,omitempty"`
}

// ConvertVox converts a MagicaVoxel .vox file to a GLB, as ReadVox reads it.
func ConvertVox(data []byte, opts VoxOptions) ([]byte, VoxReport, error) {
	b, rep, err := ReadVox(data, opts)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the .vox as GLB: %w", err)
	}
	return glb, rep, nil
}

// ReadVox reads a MagicaVoxel .vox file into a built scene in glTF's frame: MagicaVoxel's Z-up axes turned Y up, one voxel opts.VoxelSize metres.
//
// Each model is meshed once: faces against a filled neighbour are culled (except against glass of another colour), and coplanar faces of one palette index are merged into rectangles. Each transform node of the scene graph becomes a node with its first frame's rotation and translation, and each shape a drawable on its transform's node; a model is centred on floor(size/2) of its grid, as MagicaVoxel places it. A rotation that mirrors is folded into the meshes below it, since a glTF node rotation cannot mirror. Hidden nodes and layers are left out. A file without a scene graph places each model at the origin.
//
// Palette indices without a MATL chunk, or with _type _diffuse, share one rough material that takes its colours from vertex colours or the palette texture (opts.Colors); every other index gets its own material from MATL: _metal sets metallic, _rough roughness, glass transmission (_trans) and the index of refraction (1 + _ior), and _emit an emissive colour of the voxel's colour times _emit × (1 + _flux).
func ReadVox(data []byte, opts VoxOptions) (*scenemodel.Built, VoxReport, error) {
	return readVox(data, opts, nil)
}

func readVox(data []byte, opts VoxOptions, onPlace func(f *voxFile, m *voxModel, world VoxAffine)) (*scenemodel.Built, VoxReport, error) {
	var rep VoxReport
	opts, err := opts.WithDefaults()
	if err != nil {
		return nil, rep, err
	}
	f, err := decodeVox(data)
	if err != nil {
		return nil, rep, err
	}
	rep.Version, rep.Models, rep.DefaultPalette = f.version, len(f.models), f.defaultPalette
	v := newVoxBuilder(f, opts, &rep)
	if onPlace != nil {
		v.onPlace = func(m *voxModel, world VoxAffine) { onPlace(f, m, world) }
	}
	if len(f.nodes) == 0 {
		for i := range f.models {
			v.Place(v.root, fmt.Sprintf("model_%d", i), int32(i), voxIdentity(), false)
		}
	} else {
		if f.nodes[0] == nil {
			return nil, rep, errors.New("scene: the .vox scene graph has no root node 0")
		}
		if err := v.Walk(0, v.root, voxIdentity(), false, 0); err != nil {
			return nil, rep, err
		}
	}
	if rep.Triangles == 0 {
		return nil, rep, errors.New("scene: the .vox file places no visible voxel")
	}
	v.applyPivot()
	v.b.Materials = len(v.materials)
	for _, d := range v.b.Drawables {
		v.b.Meshes += len(d.Parts)
	}
	rep.Materials = len(v.materials)
	return v.b, rep, nil
}

// VoxModelFS returns fsys with the .vox file name converted, with the default VoxOptions, to a GLB served beside it under the returned name (name with .glb appended), so the scene loader reads it as any .glb; for any other file it returns fsys and name unchanged.
func VoxModelFS(fsys fs.FS, name string) (fs.FS, string, *VoxReport, error) {
	if !strings.EqualFold(path.Ext(name), ".vox") {
		return fsys, name, nil, nil
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, "", nil, err
	}
	glb, rep, err := ConvertVox(data, VoxOptions{})
	if err != nil {
		return nil, "", &rep, fmt.Errorf("%s: %w", name, err)
	}
	out := name + ".glb"
	return scenelod.ReplaceFS(fsys, map[string][]byte{out: glb}), out, &rep, nil
}

// voxAffine is an integer rotation (possibly mirroring) and translation in MagicaVoxel's axes: p' = r·p + t.
type VoxAffine struct {
	R [3][3]int `json:"-" yaml:"-" xml:"-"`
	t [3]int
}

func voxIdentity() VoxAffine { return VoxAffine{R: [3][3]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}} }

func (a VoxAffine) Mul(b VoxAffine) VoxAffine {
	var c VoxAffine
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				c.R[i][j] += a.R[i][k] * b.R[k][j]
			}
			c.t[i] += a.R[i][j] * b.t[j]
		}
		c.t[i] += a.t[i]
	}
	return c
}

func (a VoxAffine) Det() int {
	r := a.R
	return r[0][0]*(r[1][1]*r[2][2]-r[1][2]*r[2][1]) - r[0][1]*(r[1][0]*r[2][2]-r[1][2]*r[2][0]) + r[0][2]*(r[1][0]*r[2][1]-r[1][1]*r[2][0])
}

// voxMirror is the reflection across MagicaVoxel's X axis that mirroring rotations are split into.
var voxMirror = VoxAffine{R: [3][3]int{{-1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}

type voxMeshKey struct {
	model  int32
	mirror bool
}

type voxBuilder struct {
	f    *voxFile
	opts VoxOptions
	rep  *VoxReport
	b    *scenemodel.Built
	root *scene3d.Node
	// top lists the nodes directly under the layer root, which the pivot moves.
	top       []*scene3d.Node
	names     map[string]int
	meshes    map[voxMeshKey][]scenemodel.Part
	materials map[uint32]bool
	palette   *scenemodel.Texture
	nextMesh  uint32
	// lo and hi bound the placed voxels in MagicaVoxel's world axes, in voxels.
	lo, hi [3]float64
	placed bool
	// onPlace, when set, receives each placed model with its true world transform, for ReadVoxGrid.
	onPlace func(m *voxModel, world VoxAffine)
}

func newVoxBuilder(f *voxFile, opts VoxOptions, rep *VoxReport) *voxBuilder {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{}
	return &voxBuilder{f: f, opts: opts, rep: rep, b: b, root: root, names: map[string]int{}, meshes: map[voxMeshKey][]scenemodel.Part{}, materials: map[uint32]bool{}}
}

func (v *voxBuilder) Drop(kind, target, detail string) {
	v.rep.Dropped = append(v.rep.Dropped, VoxDrop{Kind: kind, Target: target, Detail: detail})
}

// voxMaxDepth bounds the scene graph's nesting, which a malformed file could make cyclic.
const voxMaxDepth = 64

// walk adds the scene node id under parent. world is the true world transform of parent's space, and mirror reports that parent's node leaves out a reflection (voxMirror) its descendants must apply.
func (v *voxBuilder) Walk(id int32, parent *scene3d.Node, world VoxAffine, mirror bool, depth int) error {
	if depth > voxMaxDepth {
		return fmt.Errorf("scene: the .vox scene graph nests deeper than %d nodes, or loops", voxMaxDepth)
	}
	n := v.f.nodes[id]
	if n == nil {
		return fmt.Errorf("scene: the .vox scene graph names node %d, which the file does not hold", id)
	}
	switch n.kind {
	case voxGroup:
		if n.attrs["_hidden"] == "1" {
			v.Drop("hidden", fmt.Sprintf("group %d", id), "a hidden group is left out")
			return nil
		}
		for _, c := range n.children {
			if err := v.Walk(c, parent, world, mirror, depth+1); err != nil {
				return err
			}
		}
		return nil
	case voxShape:
		// A shape directly under a group has no transform of its own; it is placed as the identity.
		return v.shape(n, parent, fmt.Sprintf("shape_%d", id), world, mirror)
	}
	name := n.attrs["_name"]
	if name == "" {
		name = fmt.Sprintf("node_%d", id)
		if id == 0 {
			name = "voxels"
		}
	}
	if n.attrs["_hidden"] == "1" {
		v.Drop("hidden", name, "a hidden node is left out")
		return nil
	}
	if l, ok := v.f.layers[n.layer]; ok && l["_hidden"] == "1" {
		v.Drop("hidden", name, fmt.Sprintf("its layer %d is hidden and left out", n.layer))
		return nil
	}
	if len(n.frames) > 1 {
		v.Drop("animation", name, fmt.Sprintf("%d transform frames; the first is kept", len(n.frames)))
	}
	r, t, err := voxFrame(n.frames[0])
	if err != nil {
		return fmt.Errorf("%w (node %d)", err, id)
	}
	local := VoxAffine{R: r, t: t}
	eff := local
	if mirror {
		eff = voxMirror.Mul(local)
	}
	childMirror := eff.Det() < 0
	if childMirror {
		eff = eff.Mul(voxMirror)
	}
	node := v.Node(name, parent, eff)
	world = world.Mul(local)
	child := v.f.nodes[n.child]
	if child != nil && child.kind == voxShape {
		return v.shape(child, node, name, world, childMirror)
	}
	return v.Walk(n.child, node, world, childMirror, depth+1)
}

// node adds a node with the proper rotation and translation a (in voxels, MagicaVoxel's axes) under parent; MagicaVoxel has no sockets, so its name never makes it one.
func (v *voxBuilder) Node(name string, parent *scene3d.Node, a VoxAffine) *scene3d.Node {
	name = scenecore8.PartNodeName(name)
	if k := v.names[name]; k > 0 {
		v.names[name] = k + 1
		name = fmt.Sprintf("%s.%03d", name, k)
	} else {
		v.names[name] = 1
	}
	node := scene3d.NewNode(name)
	g := voxToGLTF(a.R)
	cols := [3]math3d.Vec3{}
	for j := range 3 {
		cols[j] = math3d.Vec3{X: float32(g[0][j]), Y: float32(g[1][j]), Z: float32(g[2][j])}
	}
	node.SetLocal(math3d.Transform{Pos: v.Position(a.t), Rot: math3d.QuatFromMat3(math3d.Mat3FromCols(cols[0], cols[1], cols[2])), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = parent.AddChild(node)
	if parent == v.root {
		v.top = append(v.top, node)
		v.b.Objects[name] = node
	}
	return node
}

// voxToGLTF turns a rotation in MagicaVoxel's axes into glTF's: C·r·Cᵀ with C taking (x, y, z) to (x, z, −y).
func voxToGLTF(r [3][3]int) [3][3]int {
	c := [3][3]int{{1, 0, 0}, {0, 0, 1}, {0, -1, 0}}
	var cr, out [3][3]int
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				cr[i][j] += c[i][k] * r[k][j]
			}
		}
	}
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				out[i][j] += cr[i][k] * c[j][k]
			}
		}
	}
	return out
}

// position turns a point in voxels and MagicaVoxel's axes into metres in glTF's.
func (v *voxBuilder) Position(p [3]int) math3d.Vec3 {
	return v.positionF([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
}

func (v *voxBuilder) positionF(p [3]float64) math3d.Vec3 {
	s := v.opts.VoxelSize
	return math3d.Vec3{X: float32(p[0] * s), Y: float32(p[2] * s), Z: float32(-p[1] * s)}
}

// shape draws the first model of shape n on node, creating a node under the layer root when node is the root.
func (v *voxBuilder) shape(n *voxNode, node *scene3d.Node, name string, world VoxAffine, mirror bool) error {
	if n.attrs["_hidden"] == "1" {
		v.Drop("hidden", name, "a hidden shape is left out")
		return nil
	}
	if len(n.models) > 1 {
		v.Drop("animation", name, fmt.Sprintf("%d model frames; the first is kept", len(n.models)))
	}
	mid := n.models[0]
	if mid < 0 || int(mid) >= len(v.f.models) {
		return fmt.Errorf("scene: .vox shape %d names model %d of %d", n.id, mid, len(v.f.models))
	}
	v.Place(node, name, mid, world, mirror)
	return nil
}

// place draws model mid on node (a new node named name when node is the layer root), its true world transform world.
func (v *voxBuilder) Place(node *scene3d.Node, name string, mid int32, world VoxAffine, mirror bool) {
	if node == v.root {
		node = v.Node(name, v.root, voxIdentity())
	}
	m := &v.f.models[mid]
	if m.voxels == 0 {
		return
	}
	if v.onPlace != nil {
		v.onPlace(m, world)
	}
	key := voxMeshKey{mid, mirror}
	parts, ok := v.meshes[key]
	if !ok {
		parts = v.BuildParts(m, mirror)
		v.meshes[key] = parts
	}
	if len(parts) == 0 {
		return
	}
	d := &scenemodel.Drawable{Node: node, Object: node.Name, Parts: append([]scenemodel.Part(nil), parts...)}
	v.b.Drawables = append(v.b.Drawables, d)
	v.rep.Instances++
	v.rep.Voxels += m.voxels
	for _, p := range parts {
		v.rep.Triangles += len(p.Mesh.Indices) / 3
	}
	// Bound the model's filled cells, relative to its pivot, in world space.
	lo, hi := m.occupied()
	piv := [3]int{m.size[0] / 2, m.size[1] / 2, m.size[2] / 2}
	for c := range 8 {
		var p [3]int
		for i := range 3 {
			if c>>i&1 == 0 {
				p[i] = lo[i] - piv[i]
			} else {
				p[i] = hi[i] - piv[i]
			}
		}
		w := world.Mul(VoxAffine{R: [3][3]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, t: p}).t
		for i := range 3 {
			f := float64(w[i])
			if !v.placed || f < v.lo[i] {
				v.lo[i] = f
			}
			if !v.placed || f > v.hi[i] {
				v.hi[i] = f
			}
		}
		v.placed = true
	}
}

// occupied returns the lowest and highest cell corners of m's filled voxels.
func (m *voxModel) occupied() (lo, hi [3]int) {
	lo = m.size
	for z := range m.size[2] {
		for y := range m.size[1] {
			for x := range m.size[0] {
				if m.At(x, y, z) == 0 {
					continue
				}
				p := [3]int{x, y, z}
				for i := range 3 {
					lo[i] = min(lo[i], p[i])
					hi[i] = max(hi[i], p[i]+1)
				}
			}
		}
	}
	return lo, hi
}

// applyPivot moves the top-level nodes so the placed voxels sit as opts.Pivot asks, and records their size.
func (v *voxBuilder) applyPivot() {
	lo, hi := v.positionF(v.lo), v.positionF(v.hi)
	// The axis turn swaps Y and Z and negates Z, so re-sort each axis.
	mn := math3d.Vec3{X: min(lo.X, hi.X), Y: min(lo.Y, hi.Y), Z: min(lo.Z, hi.Z)}
	mx := math3d.Vec3{X: max(lo.X, hi.X), Y: max(lo.Y, hi.Y), Z: max(lo.Z, hi.Z)}
	v.rep.Size = [3]float64{float64(mx.X - mn.X), float64(mx.Y - mn.Y), float64(mx.Z - mn.Z)}
	var shift math3d.Vec3
	switch v.opts.Pivot {
	case VoxPivotCenter:
		shift = math3d.Vec3{X: -(mn.X + mx.X) / 2, Y: -(mn.Y + mx.Y) / 2, Z: -(mn.Z + mx.Z) / 2}
	case VoxPivotBottomCenter:
		shift = math3d.Vec3{X: -(mn.X + mx.X) / 2, Y: -mn.Y, Z: -(mn.Z + mx.Z) / 2}
	default:
		return
	}
	for _, n := range v.top {
		l := n.Local
		l.Pos = math3d.Vec3{X: l.Pos.X + shift.X, Y: l.Pos.Y + shift.Y, Z: l.Pos.Z + shift.Z}
		n.SetLocal(l)
	}
}

// voxMaterialKind classifies a palette index by its MATL _type.
type voxMaterialKind uint8

const (
	voxPlain voxMaterialKind = iota
	voxMetal
	voxGlass
	voxEmit
)

func (v *voxBuilder) Kind(idx uint8) voxMaterialKind {
	switch v.f.matl[idx]["_type"] {
	case "_metal":
		return voxMetal
	case "_glass", "_blend":
		return voxGlass
	case "_emit":
		return voxEmit
	}
	return voxPlain
}

// transparent reports whether voxels of palette index idx let the faces behind them show.
func (v *voxBuilder) transparent(idx uint8) bool { return v.Kind(idx) == voxGlass }

// voxPlainMaterialID is the material all plain palette indices share; index i of another kind is material voxPlainMaterialID+1+i.
const voxPlainMaterialID = 1

// buildParts meshes model m (reflected by voxMirror when mirror is set) into one part for the plain palette indices and one per other index, in index order.
func (v *voxBuilder) BuildParts(m *voxModel, mirror bool) []scenemodel.Part {
	quads := voxGreedyMesh(m, v.transparent)
	piv := [3]int{m.size[0] / 2, m.size[1] / 2, m.size[2] / 2}
	var plain *voxPartBuilder
	var special [256]*voxPartBuilder
	for idx := 1; idx < 256; idx++ {
		qs := quads[idx]
		if len(qs) == 0 {
			continue
		}
		pb := plain
		if v.Kind(uint8(idx)) != voxPlain {
			pb = special[idx]
			if pb == nil {
				pb = &voxPartBuilder{}
				special[idx] = pb
			}
		} else if pb == nil {
			plain = &voxPartBuilder{}
			pb = plain
		}
		for _, q := range qs {
			v.emitQuad(pb, q, uint8(idx), piv, mirror)
		}
	}
	var parts []scenemodel.Part
	if plain != nil {
		parts = append(parts, v.part(plain, v.plainMaterial(), voxPlainMaterialID))
	}
	for idx, pb := range special {
		if pb != nil {
			parts = append(parts, v.part(pb, v.indexMaterial(uint8(idx)), uint32(voxPlainMaterialID+1+idx)))
		}
	}
	return parts
}

type voxPartBuilder struct {
	mesh   render3d.Mesh
	colors []math3d.Vec4
}

func (v *voxBuilder) part(pb *voxPartBuilder, mat scenemodel.Material, matID uint32) scenemodel.Part {
	v.nextMesh++
	v.materials[matID] = true
	p := scenemodel.Part{Mesh: pb.mesh, MeshID: v.nextMesh, Material: mat, MaterialID: matID}
	if len(pb.colors) > 0 {
		p.VertexColors = pb.colors
		p.Mesh.LinearColors = pb.colors
	}
	return p
}

// emitQuad adds quad q of palette index idx, in cells relative to the model's pivot piv, to pb.
func (v *voxBuilder) emitQuad(pb *voxPartBuilder, q voxQuad, idx uint8, piv [3]int, mirror bool) {
	d := voxFaceDirs[q.dir]
	corner := func(du, dv int) math3d.Vec3 {
		var p [3]int
		p[d.axis] = q.plane - piv[d.axis]
		p[d.u] = q.u + du - piv[d.u]
		p[d.v] = q.v + dv - piv[d.v]
		if mirror {
			p[0] = -p[0]
		}
		return v.Position(p)
	}
	var n [3]int
	n[d.axis] = d.sign
	if mirror {
		n[0] = -n[0]
	}
	np := v.positionF([3]float64{float64(n[0]), float64(n[1]), float64(n[2])})
	inv := float32(1 / v.opts.VoxelSize)
	normal := math3d.Vec3{X: np.X * inv, Y: np.Y * inv, Z: np.Z * inv}
	base := uint32(len(pb.mesh.Positions))
	pb.mesh.Positions = append(pb.mesh.Positions, corner(0, 0), corner(q.w, 0), corner(q.w, q.h), corner(0, q.h))
	pb.mesh.Normals = append(pb.mesh.Normals, normal, normal, normal, normal)
	if mirror {
		// A reflection turns the quad's winding inside out.
		pb.mesh.Indices = append(pb.mesh.Indices, base, base+2, base+1, base, base+3, base+2)
	} else {
		pb.mesh.Indices = append(pb.mesh.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	if v.Kind(idx) != voxPlain {
		return
	}
	if v.opts.Colors == VoxColorsTexture {
		uv := math3d.Vec2{X: (float32(idx%16) + 0.5) / 16, Y: (float32(idx/16) + 0.5) / 16}
		pb.mesh.UVs = append(pb.mesh.UVs, uv, uv, uv, uv)
		return
	}
	c := v.Linear(idx)
	pb.colors = append(pb.colors, c, c, c, c)
}

// linear returns palette index idx as an opaque linear colour.
func (v *voxBuilder) Linear(idx uint8) math3d.Vec4 {
	c := v.f.palette[idx]
	return math3d.Vec4{X: scenesculpt.SrgbByteToLinear(c[0]), Y: scenesculpt.SrgbByteToLinear(c[1]), Z: scenesculpt.SrgbByteToLinear(c[2]), W: 1}
}

func (v *voxBuilder) plainMaterial() scenemodel.Material {
	m := scenemodel.Material{Name: "vox_palette", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1, NormalScale: 1, OcclusionStrength: 1}
	if v.opts.Colors == VoxColorsTexture {
		if v.palette == nil {
			img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
			for i := range 256 {
				c := v.f.palette[i]
				img.SetNRGBA(i%16, i/16, color.NRGBA{R: c[0], G: c[1], B: c[2], A: 255})
			}
			// Mipmaps would blend neighbouring palette entries, so the texture keeps one level and samples the nearest texel.
			v.palette = &scenemodel.Texture{Name: "vox_palette", Image: img, Sampler: render3d.SamplerNearestClamp()}
		}
		m.BaseColorTexture = v.palette
	}
	return m
}

// indexMaterial maps the MATL properties of palette index idx onto PBR.
func (v *voxBuilder) indexMaterial(idx uint8) scenemodel.Material {
	p := v.f.matl[idx]
	num := func(key string, def float64) float64 {
		s, ok := p[key]
		if !ok {
			return def
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			v.Drop("material", fmt.Sprintf("palette index %d", idx), fmt.Sprintf("%s %q is not a number; %g is used", key, s, def))
			return def
		}
		return f
	}
	kind := v.Kind(idx)
	m := scenemodel.Material{BaseColor: v.Linear(idx), NormalScale: 1, OcclusionStrength: 1}
	m.Roughness = float32(scenecore1.Clamp01(num("_rough", 0.5)))
	switch kind {
	case voxMetal:
		m.Name = fmt.Sprintf("vox_metal_%d", idx)
		m.Metallic = float32(scenecore1.Clamp01(num("_metal", num("_weight", 1))))
	case voxGlass:
		m.Name = fmt.Sprintf("vox_glass_%d", idx)
		m.Transmission = float32(scenecore1.Clamp01(num("_trans", num("_weight", 1))))
		m.IOR = float32(1 + max(0, num("_ior", 0.5)))
		if p["_type"] == "_blend" {
			m.Metallic = float32(scenecore1.Clamp01(num("_metal", 0)))
		}
	case voxEmit:
		m.Name = fmt.Sprintf("vox_emit_%d", idx)
		s := float32(max(0, num("_emit", num("_weight", 1))) * (1 + max(0, num("_flux", 0))))
		m.Emissive = math3d.Vec3{X: m.BaseColor.X * s, Y: m.BaseColor.Y * s, Z: m.BaseColor.Z * s}
	}
	return m
}

// voxQuad is a merged rectangle of faces of one palette index: its face direction (an index into voxFaceDirs), the plane it lies in and its cell extent along the direction's u and v axes.
type voxQuad struct {
	dir         int
	plane, u, v int
	w, h        int
}

// voxFaceDirs are the six face directions, with u and v ordered so u × v points out of the face.
var voxFaceDirs = [6]struct{ axis, sign, u, v int }{
	{0, 1, 1, 2}, {0, -1, 2, 1},
	{1, 1, 2, 0}, {1, -1, 0, 2},
	{2, 1, 0, 1}, {2, -1, 1, 0},
}

// voxGreedyMesh returns, per palette index, the faces of m's voxels that are not hidden, merged into rectangles. A face is hidden by the neighbouring voxel unless that voxel is transparent and of another index.
func voxGreedyMesh(m *voxModel, transparent func(uint8) bool) [256][]voxQuad {
	var out [256][]voxQuad
	for di, d := range voxFaceDirs {
		nD, nU, nV := m.size[d.axis], m.size[d.u], m.size[d.v]
		mask := make([]uint8, nU*nV)
		for s := range nD {
			for v := range nV {
				for u := range nU {
					var p [3]int
					p[d.axis], p[d.u], p[d.v] = s, u, v
					c := m.At(p[0], p[1], p[2])
					mask[u+nU*v] = 0
					if c == 0 {
						continue
					}
					p[d.axis] += d.sign
					if nb := m.At(p[0], p[1], p[2]); nb != 0 && (nb == c || !transparent(nb)) {
						continue
					}
					mask[u+nU*v] = c
				}
			}
			plane := s
			if d.sign > 0 {
				plane = s + 1
			}
			for v := range nV {
				for u := 0; u < nU; {
					c := mask[u+nU*v]
					if c == 0 {
						u++
						continue
					}
					w := 1
					for u+w < nU && mask[u+w+nU*v] == c {
						w++
					}
					h := 1
				grow:
					for v+h < nV {
						for k := range w {
							if mask[u+k+nU*(v+h)] != c {
								break grow
							}
						}
						h++
					}
					for dv := range h {
						for k := range w {
							mask[u+k+nU*(v+dv)] = 0
						}
					}
					out[c] = append(out[c], voxQuad{dir: di, plane: plane, u: u, v: v, w: w, h: h})
					u += w
				}
			}
		}
	}
	return out
}
