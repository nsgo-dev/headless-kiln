// Package sceneimport converts USD (.usda, .usdc, .usdz) stages, Collada (.dae) documents, Alembic (.abc) caches, 3MF (.3mf) packages and Blender (.blend) files, as usdread, collada, alembic, threemf and blend read them, into built scenes and GLBs in glTF's frame: Y up, metres, right-handed.
package sceneimport

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Report describes what an import read from a USD stage, Collada document, Alembic cache, 3MF package or .blend file and what it left out or approximated.
type Report struct {
	// Format is usd, collada, alembic, 3mf or blend.
	Format string `json:"format"`
	// Version is the Collada version or the Blender version that saved a .blend file; empty for USD.
	Version string `json:"version,omitempty"`
	// Creator is the authoring tool a Collada document, an Alembic archive or a .blend file names.
	Creator string `json:"creator,omitempty"`
	// Up is the file's up axis, +x, +y or +z, turned to +Y.
	Up string `json:"up"`
	// UnitScale is metres per file unit, which positions were scaled by.
	UnitScale float64 `json:"unitScale"`
	// Layers lists the USD layers composed, the root layer first.
	Layers    []string `json:"layers,omitempty"`
	Nodes     int      `json:"nodes"`
	Meshes    int      `json:"meshes"`
	Polygons  int      `json:"polygons"`
	Triangles int      `json:"triangles"`
	// Points counts the points a .blend file's point clouds draw as glTF points.
	Points int `json:"points,omitempty"`
	// Curves counts the curves a .blend file's Curves objects and the hairs its hair particle systems draw as glTF lines.
	Curves    int `json:"curves,omitempty"`
	Materials int `json:"materials"`
	Textures  int `json:"textures"`
	Skins     int `json:"skins"`
	Joints    int `json:"joints"`
	// Cameras and Lights count the cameras and lights the scene carries.
	Cameras int `json:"cameras,omitempty"`
	Lights  int `json:"lights,omitempty"`
	// MorphTargets counts the morph targets of every mesh.
	MorphTargets int      `json:"morphTargets,omitempty"`
	Clips        []string `json:"clips,omitempty"`
	// ActiveClips names the clips of the actions a .blend file's objects and shape keys play as their active action, and the clip of its baked simulations, which Blender shows; Pose is "current" when the model is posed as Blender shows it at the scene's frame Frame.
	ActiveClips []ActiveClip `json:"activeClips,omitempty"`
	Pose        string       `json:"pose,omitempty"`
	Frame       *float64     `json:"frame,omitempty"`
	// Frames and FPS are the sample count and rate of an animated Alembic cache.
	Frames int     `json:"frames,omitempty"`
	FPS    float64 `json:"fps,omitempty"`
	// Dropped lists what the file holds that the import left out or approximated, in the order found.
	Dropped []Drop `json:"dropped,omitempty"`
	// EdgeMarks and Seams are a .blend file's edge creases, bevel weights and sharp marks and its UV seams, each edge named by its ends in the GLB's world space, which glTF has no place for: the importer's callers write them beside the GLB as its edge marks sidecar and an edges file for kiln uv -seams edges:<file>.
	EdgeMarks []edgemarks.Edge `json:"-"`
	Seams     [][2][3]float64  `json:"-"`
	// World is a .blend scene's world baked to an equirectangular image, which glTF has no place for: the importer's callers write it beside the GLB as a Radiance HDR file an hdr sky reads.
	World *WorldImage `json:"-"`
	// Render is what a .blend file sets for its renders, and Stage how kiln import stages its scene around the GLB.
	Render *BlendRender `json:"render,omitempty"`
	Stage  *BlendStage  `json:"-"`
	// Scenes names a .blend file's scenes when it has more than one, in the order the GLB writes them as glTF scenes; the rest of the report describes the active scene, the GLB's default, with what the others leave out and the clips they add.
	Scenes []string `json:"scenes,omitempty"`
	// anyDraws, which ConvertBlend sets, says whether any scene of the .blend file draws anything.
	anyDraws bool
}

// draws reports whether the import draws anything: triangles, points or curves.
func (r *Report) draws() bool { return r.Triangles > 0 || r.Points > 0 || r.Curves > 0 }

// Draws reports whether the converted file draws anything, triangles, points or curves, in any of its scenes; a .blend file of cameras, lights and empties alone draws nothing.
func (r *Report) Draws() bool { return r.anyDraws || r.draws() }

// WorldImage is a world baked to an equirectangular image of linear RGBA, top row first, laid out as NSGo Game's hdr sky reads it.
type WorldImage struct {
	Name          string
	Width, Height int
	Pix           []float32
}

// ActiveClip is a clip an ID plays as its active action, and how long the clip lasts in seconds.
type ActiveClip struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
}

// Drop is one feature of a file the import left out or approximated.
type Drop struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// ixNode, ixDraw, ixMesh and ixSkin are a file's scene in its own frame, as both readers give it.
type ixNode struct {
	name string
	// label names the node in reports when its name alone does not, such as armature:bone for a joint, whose bone names repeat across armatures.
	label string
	m     polymesh.Mat4
	draws []ixDraw
	kids  []*ixNode
	node  *scene3d.Node
	// camera and light are what the node carries besides geometry, looking down its -Z in glTF's frame.
	camera *sceneformat.Camera3DDoc
	light  *sceneformat.LightDoc
}

// reported is the name reports give n: its label, or its name without one.
func (n *ixNode) reported() string {
	if n.label != "" {
		return n.label
	}
	return n.name
}

type ixDraw struct {
	mesh *ixMesh
	// mats is the material index (into the scene's materials) of each group, -1 for none.
	mats []int
	skin *ixSkin
	// colorMats lists the materials that multiply the mesh's colours.
	colorMats map[int]bool
	// morph names the mesh's targets and their default weights; clips key its weights by it.
	morph *ixMorph
	// points, when set, is a point cloud, or curves, the drawable draws as glTF points, or lines, instead of a mesh.
	points *ixPoints
}

// ixMorph is the morph targets' names and default weights shared by the drawables a clip's weight channel keys.
type ixMorph struct {
	names   []string
	weights []float64
}

// ixTarget is one morph target: per vertex of its mesh, the offsets of the position and, or nil, the normal, the UV sets, v up, numbered uv then uvSets, and the colour, each set and the colour nil when the target leaves it.
type ixTarget struct {
	pos [][3]float64
	nrm [][3]float64
	uv  [][][2]float64
	col [][4]float64
}

type ixMesh struct {
	name   string
	pos    [][3]float64
	nrm    [][3]float64
	uv     [][2]float64 // v up, as both formats write it
	col    [][4]float64
	groups [][]uint32
	// faces holds, for each group that has them, the corner count of the polygons its triangles were split from, in order.
	faces  [][]uint32
	points []int
	// uvSets are the UV sets after uv, written as TEXCOORD_1 on, v up as uv.
	uvSets [][][2]float64
	// cols are the colour sets after col, written as COLOR_1 on, over a white COLOR_0 in a part whose material does not draw col.
	cols [][][4]float64
	// targets are the mesh's morph targets, which an ixDraw's morph names.
	targets []ixTarget
	// custom are the mesh's custom vertex attributes, written as glTF attributes of their names.
	custom []ixCustom
}

// ixCustom is one custom vertex attribute: comps values per vertex of its mesh, written in format.
type ixCustom struct {
	name   string
	format render3d.VertexAttributeFormat
	comps  int
	data   []float32
}

type ixSkin struct {
	name    string
	joints  []*ixNode
	ibm     []polymesh.Mat4
	weights [][]ixInfluence
	// bind, when set, moves the mesh's vertices into the frame the inverse bind matrices start from, so that meshes placed apart can share them.
	bind *polymesh.Mat4
	// key, when set, is shared by the skins of the drawables that share one glTF skin: their joints and inverse bind matrices are the same.
	key any
}

type ixInfluence struct {
	joint  int
	weight float64
}

// ownNode is the joint of an influence that leaves a vertex by so much with the mesh's own node.
const ownNode = math.MinInt

type ixClip struct {
	name     string
	times    []float64
	channels []ixChannel
	weights  []ixWeights
}

// ixWeights is one morph's weights at each of its clip's times.
type ixWeights struct {
	morph  *ixMorph
	values [][]float64
}

type ixChannel struct {
	node     *ixNode
	matrices []polymesh.Mat4
	// times, when set, holds the matrices' own times, which replace the clip's.
	times []float64
	// step marks the translation, rotation and scale whose values hold from one time to the next, which are written as STEP channels, and keyed those a curve of the file sets (optimizeChannels).
	step, keyed [3]bool
	// optional, for an object's channel, leaves out of the clip a path no curve keys while it holds, as Blender's glTF exporter does.
	optional bool
}

type ixScene struct {
	roots []*ixNode
	mats  []scenemodel.Material
	clips []ixClip
	// up is x, y or z; unit metres per unit.
	up   string
	unit float64
}

// maxInfluences is how many joints glTF lets weigh on a vertex.
const maxInfluences = 4

type builder struct {
	rep    *Report
	k      polymesh.Mat4 // file to glTF: scale times the axis change
	c      polymesh.Mat4 // the axis change alone
	kInv   polymesh.Mat4
	b      *scenemodel.Built
	nextID uint32
	matIDs []uint32
	// defaults holds the ids of the default materials of meshes without one, with and without vertex colours.
	defaults map[bool]uint32
	seen     map[string]bool
	// morphed holds the drawables of each morph, which its weight channels key.
	morphed map[*ixMorph][]*scenemodel.Drawable
	// skins holds the glTF skin of each ixSkin key.
	skins map[any]*scenemodel.Skin
	// points are the point clouds placed on nodes, which scenemodel.Built has no place for.
	points []builtPoints
	// chans records each node channel the clips write, for optimizeChannels.
	chans []glbChannel
	// skinsInPlace, which .blend import sets, keeps a skinned mesh on its object's own node rather than on a new root node, which ExportGLB writes in place (ExportOptions.KeepSkinnedInPlace).
	skinsInPlace bool
	// meshNames, which .blend import sets, names each glTF mesh after its data, as Blender's glTF exporter does, rather than after its node.
	meshNames bool
	// inPlace are the nodes skinsInPlace keeps a skinned mesh on.
	inPlace []*scene3d.Node
	// mayDrawNothing lets the scene draw nothing, as one scene of a .blend file of several may.
	mayDrawNothing bool
}

func (bd *builder) drop(kind, target, detail string) {
	key := kind + "\x00" + target + "\x00" + detail
	if bd.seen[key] {
		return
	}
	bd.seen[key] = true
	bd.rep.Dropped = append(bd.rep.Dropped, Drop{Kind: kind, Target: target, Detail: detail})
}

func (bd *builder) id() uint32 {
	bd.nextID++
	return bd.nextID
}

// axisChange returns the rotation that turns up axis up (x, y or z) to +Y: Z up is turned as Blender's and USD's tools turn it, (x, y, z) to (x, z, -y), and X up (y, x... ) as (-y, x, z).
func axisChange(up string) polymesh.Mat4 {
	switch up {
	case "z":
		return polymesh.Mat4{1, 0, 0, 0, 0, 0, -1, 0, 0, 1, 0, 0, 0, 0, 0, 1}
	case "x":
		return polymesh.Mat4{0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	}
	return polymesh.Identity()
}

// build turns sc into a built scene and its clips; newBuilder starts one for rep, whose drops so far it keeps.
func newBuilder(rep *Report) *builder {
	bd := &builder{rep: rep, seen: map[string]bool{}, defaults: map[bool]uint32{}, morphed: map[*ixMorph][]*scenemodel.Drawable{}, skins: map[any]*scenemodel.Skin{}}
	for _, d := range rep.Dropped {
		bd.seen[d.Kind+"\x00"+d.Target+"\x00"+d.Detail] = true
	}
	return bd
}

func (bd *builder) build(sc *ixScene) (*scenemodel.Built, []scenemodel.GLBAnimation, error) {
	rep := bd.rep
	bd.c = axisChange(sc.up)
	bd.k = polymesh.Scale([3]float64{sc.unit, sc.unit, sc.unit}).Mul(bd.c)
	bd.kInv, _ = bd.k.Inverse()
	rep.Up = "+" + sc.up
	rep.UnitScale = sc.unit
	root := scene3d.NewNode("main")
	bd.b = &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	for range sc.mats {
		bd.matIDs = append(bd.matIDs, bd.id())
	}
	var place func(n *ixNode, parent *scene3d.Node)
	place = func(n *ixNode, parent *scene3d.Node) {
		n.node = scene3d.NewNode(n.name)
		n.node.SetLocal(bd.transform(n.m, n.reported()))
		if err := parent.AddChild(n.node); err != nil {
			bd.drop("hierarchy", n.reported(), err.Error())
		}
		if parent == root {
			if _, dup := bd.b.Objects[n.name]; !dup {
				bd.b.Objects[n.name] = n.node
			}
		}
		rep.Nodes++
		if n.camera != nil {
			bd.b.Cameras = append(bd.b.Cameras, &scenemodel.Camera{Node: n.node, Object: n.name, Doc: *n.camera})
			rep.Cameras++
		}
		if n.light != nil {
			bd.b.Lights = append(bd.b.Lights, &scenemodel.Light{Node: n.node, Object: n.name, Doc: *n.light})
			rep.Lights++
		}
		for _, k := range n.kids {
			place(k, n.node)
		}
	}
	for _, n := range sc.roots {
		place(n, root)
	}
	var walk func(n *ixNode) error
	walk = func(n *ixNode) error {
		for _, d := range n.draws {
			if err := bd.drawable(n, d, sc.mats); err != nil {
				return err
			}
		}
		for _, k := range n.kids {
			if err := walk(k); err != nil {
				return err
			}
		}
		return nil
	}
	for _, n := range sc.roots {
		if err := walk(n); err != nil {
			return nil, nil, err
		}
	}
	if !bd.mayDrawNothing && !rep.draws() {
		return nil, nil, fmt.Errorf("scene: the %s file draws no triangles", map[string]string{"usd": "USD", "collada": "Collada", "alembic": "Alembic", "3mf": "3MF", "blend": ".blend"}[rep.Format])
	}
	used := map[int]bool{}
	for _, d := range bd.b.Drawables {
		for _, p := range d.Parts {
			used[int(p.MaterialID)] = true
		}
		bd.b.Meshes += len(d.Parts)
	}
	rep.Materials = len(used)
	bd.b.Materials = len(used)
	var anims []scenemodel.GLBAnimation
	for _, c := range sc.clips {
		if a, ok := bd.clip(c); ok {
			anims = append(anims, a)
			rep.Clips = append(rep.Clips, a.Name)
		}
	}
	return bd.b, anims, nil
}

// glMatrix turns a file matrix into glTF's frame: K·M·K⁻¹.
func (bd *builder) glMatrix(m polymesh.Mat4) math3d.Mat4 {
	g := bd.k.Mul(m).Mul(bd.kInv)
	var out math3d.Mat4
	for i, v := range g {
		out[i] = float32(v)
	}
	return out
}

// transform decomposes a file matrix, in glTF's frame, into translation, rotation and scale, reporting a shear it cannot keep.
func (bd *builder) transform(m polymesh.Mat4, name string) math3d.Transform {
	g := bd.glMatrix(m)
	pos, rot, scale, ok := g.Decompose()
	if !ok && !projective(g) && scale.Len() < 1e-9 {
		// A node scaled to nothing, as an object hidden by a zero scale is, keeps its zero scale; its rotation shows nowhere.
		return math3d.Transform{Pos: pos, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{}}
	}
	if !ok {
		if t, ok := collapsedTRS(g); ok {
			return t
		}
		if why := whyNotTRS(g); why != "" {
			bd.drop("transform", name, "the transform "+why+"; read as its translation")
			return math3d.Transform{Pos: math3d.Vec3{X: g[12], Y: g[13], Z: g[14]}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
		}
		// Decompose refuses a shear; the polar decomposition of the file matrix gives its nearest rotation and scale.
		pos, rot, scale = nearestTRS(bd.k.Mul(m).Mul(bd.kInv))
	}
	t := math3d.Transform{Pos: pos, Rot: rot, Scale: scale}
	if !t.ToMat4().ApproxEqual(g, 1e-4*max(1, maxAbs(g))) {
		bd.drop("shear", name, "the transform shears; the nearest translation, rotation and scale are kept")
	}
	return t
}

// collapsedTRS factors an affine g that scales one or two of its axes to nothing, as Blender lets an object's or bone's scale be 0 on an axis, into a translation, a rotation and a scale with 0 on those axes, as Blender's glTF exporter writes them: the axes that keep a length give the rotation and their lengths the scale, a single collapsed axis is the cross product of the other two, and with two collapsed the rotation is the smallest that turns the kept axis into place. It is false when g keeps all three axes or none, or when its kept axes are not perpendicular (a shear).
func collapsedTRS(g math3d.Mat4) (math3d.Transform, bool) {
	if projective(g) {
		return math3d.Transform{}, false
	}
	var c [3]math3d.Vec3
	longest := float32(0)
	for i := range c {
		c[i] = math3d.Vec3{X: g[4*i], Y: g[4*i+1], Z: g[4*i+2]}
		longest = max(longest, c[i].Len())
	}
	if longest == 0 {
		return math3d.Transform{}, false
	}
	var u [3]math3d.Vec3
	var scale [3]float32
	var kept []int
	for i := range c {
		if l := c[i].Len(); l > 1e-6*longest {
			u[i], scale[i] = c[i].Scale(1/l), l
			kept = append(kept, i)
		}
	}
	switch len(kept) {
	case 2:
		i, j := kept[0], kept[1]
		if math.Abs(float64(u[i].Dot(u[j]))) > 1e-4 {
			return math3d.Transform{}, false
		}
		// The collapsed axis k completes i and j in the order k, k+1, k+2, so that the frame does not reflect.
		k := 3 - i - j
		u[k] = u[(k+1)%3].Cross(u[(k+2)%3]).Norm()
	case 1:
		i := kept[0]
		e := [3]math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}}
		r := math3d.QuatIdentity()
		if axis := e[i].Cross(u[i]); axis.Len() > 1e-9 {
			r = math3d.QuatFromAxisAngle(axis.Norm(), float32(math.Acos(max(-1, min(1, float64(e[i].Dot(u[i])))))))
		} else if e[i].Dot(u[i]) < 0 {
			r = math3d.QuatFromAxisAngle(e[(i+1)%3], math.Pi)
		}
		for k := range u {
			if k != i {
				u[k] = r.RotateVec3(e[k])
			}
		}
	default:
		return math3d.Transform{}, false
	}
	rot := math3d.Mat4{u[0].X, u[0].Y, u[0].Z, 0, u[1].X, u[1].Y, u[1].Z, 0, u[2].X, u[2].Y, u[2].Z, 0, 0, 0, 0, 1}
	return math3d.Transform{Pos: math3d.Vec3{X: g[12], Y: g[13], Z: g[14]}, Rot: math3d.QuatFromMat4(rot), Scale: math3d.Vec3{X: scale[0], Y: scale[1], Z: scale[2]}}, true
}

// whyNotTRS says why math3d.Mat4.Decompose could not factor g into translation, rotation and scale when no nearest translation, rotation and scale stand for it: g has projective terms or collapses an axis to nothing. It returns empty for a shear, which nearestTRS reads.
func whyNotTRS(g math3d.Mat4) string {
	if projective(g) {
		return "is projective"
	}
	var c [3]math3d.Vec3
	for i := range c {
		c[i] = math3d.Vec3{X: g[4*i], Y: g[4*i+1], Z: g[4*i+2]}
		if c[i].Len() < 1e-18 {
			return "collapses an axis to nothing"
		}
	}
	if det := float64(c[0].Dot(c[1].Cross(c[2]))); math.Abs(det) <= 1e-6*float64(c[0].Len()*c[1].Len()*c[2].Len()) {
		return "collapses an axis to nothing"
	}
	return ""
}

// nearestTRS returns the translation, rotation and scale nearest affine matrix g, which may shear: the polar decomposition A = R·S of g's linear part gives the rotation R, and S's diagonal, which minimises |A - R·D| over diagonal D, the scale. A reflection (negative determinant) flips the X axis into the scale, as math3d.Mat4.Decompose does. A must not be singular.
func nearestTRS(g polymesh.Mat4) (math3d.Vec3, math3d.Quat, math3d.Vec3) {
	// a[r][c] is row r, column c of the linear part; a reflection negates column 0.
	var a [3][3]float64
	flip := 1.0
	if g[0]*(g[5]*g[10]-g[9]*g[6])-g[4]*(g[1]*g[10]-g[9]*g[2])+g[8]*(g[1]*g[6]-g[5]*g[2]) < 0 {
		flip = -1
	}
	for c := range 3 {
		for r := range 3 {
			a[r][c] = g[4*c+r]
		}
	}
	for r := range 3 {
		a[r][0] *= flip
	}
	// Newton's iteration R ← (R + R⁻ᵀ)/2 converges quadratically to the polar factor of a non-singular matrix.
	rm := a
	for range 100 {
		next, delta := rm, 0.0
		inv, ok := inverse3(rm)
		if !ok {
			break
		}
		for r := range 3 {
			for c := range 3 {
				next[r][c] = (rm[r][c] + inv[c][r]) / 2
				delta = max(delta, math.Abs(next[r][c]-rm[r][c]))
			}
		}
		rm = next
		if delta < 1e-15 {
			break
		}
	}
	// S = Rᵀ·A; its diagonal is the scale.
	var scale [3]float64
	for i := range 3 {
		for k := range 3 {
			scale[i] += rm[k][i] * a[k][i]
		}
	}
	scale[0] *= flip
	rot := math3d.Mat4{
		float32(rm[0][0]), float32(rm[1][0]), float32(rm[2][0]), 0,
		float32(rm[0][1]), float32(rm[1][1]), float32(rm[2][1]), 0,
		float32(rm[0][2]), float32(rm[1][2]), float32(rm[2][2]), 0,
		0, 0, 0, 1,
	}
	return math3d.Vec3{X: float32(g[12]), Y: float32(g[13]), Z: float32(g[14])}, math3d.QuatFromMat4(rot), math3d.Vec3{X: float32(scale[0]), Y: float32(scale[1]), Z: float32(scale[2])}
}

// inverse3 inverts the 3×3 matrix m, false when it is singular.
func inverse3(m [3][3]float64) ([3][3]float64, bool) {
	c00 := m[1][1]*m[2][2] - m[1][2]*m[2][1]
	c01 := m[1][2]*m[2][0] - m[1][0]*m[2][2]
	c02 := m[1][0]*m[2][1] - m[1][1]*m[2][0]
	det := m[0][0]*c00 + m[0][1]*c01 + m[0][2]*c02
	if det == 0 || math.IsNaN(det) {
		return m, false
	}
	return [3][3]float64{
		{c00 / det, (m[0][2]*m[2][1] - m[0][1]*m[2][2]) / det, (m[0][1]*m[1][2] - m[0][2]*m[1][1]) / det},
		{c01 / det, (m[0][0]*m[2][2] - m[0][2]*m[2][0]) / det, (m[0][2]*m[1][0] - m[0][0]*m[1][2]) / det},
		{c02 / det, (m[0][1]*m[2][0] - m[0][0]*m[2][1]) / det, (m[0][0]*m[1][1] - m[0][1]*m[1][0]) / det},
	}, true
}

// projective reports whether g has projective terms, which math3d.Mat4.Decompose refuses before it measures any scale.
func projective(g math3d.Mat4) bool {
	return math.Abs(float64(g[3])) > 1e-5 || math.Abs(float64(g[7])) > 1e-5 || math.Abs(float64(g[11])) > 1e-5 || math.Abs(float64(g[15]-1)) > 1e-5
}

func maxAbs(m math3d.Mat4) float32 {
	var out float32
	for _, v := range m {
		out = max(out, float32(math.Abs(float64(v))))
	}
	return out
}

// transpose3 is the transpose of m's linear part, which for an inverse turns normals and their offsets.
func transpose3(m polymesh.Mat4) polymesh.Mat4 {
	return polymesh.Mat4{m[0], m[4], m[8], 0, m[1], m[5], m[9], 0, m[2], m[6], m[10], 0, 0, 0, 0, 1}
}

func (bd *builder) point(p [3]float64) math3d.Vec3 {
	r := bd.k.Point(p)
	return math3d.Vec3{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2])}
}

func (bd *builder) normal(n [3]float64) math3d.Vec3 {
	r := bd.c.Vector(n)
	return math3d.Vec3{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2])}
}

// drawable adds the drawable of d on node n: one part per material group, each with its own vertices.
func (bd *builder) drawable(n *ixNode, d ixDraw, mats []scenemodel.Material) error {
	if d.points != nil {
		bd.points = append(bd.points, builtPoints{node: n.node, name: n.name, pts: d.points})
		if d.points.lines != nil {
			bd.rep.Curves += d.points.curves
		} else {
			bd.rep.Points += len(d.points.pos)
		}
		return nil
	}
	m := d.mesh
	dr := &scenemodel.Drawable{Node: n.node, Object: n.name}
	if bd.meshNames {
		dr.MeshName = m.name
	}
	var cps [][]int
	for gi, g := range m.groups {
		if len(g) < 3 {
			continue
		}
		mi := -1
		if gi < len(d.mats) {
			mi = d.mats[gi]
		}
		remap := map[uint32]uint32{}
		var used []int
		var mesh render3d.Mesh
		for _, v := range g {
			if int(v) >= len(m.pos) {
				return fmt.Errorf("scene: mesh %s names vertex %d of %d", m.name, v, len(m.pos))
			}
			nv, ok := remap[v]
			if !ok {
				nv = uint32(len(used))
				remap[v] = nv
				used = append(used, int(v))
			}
			mesh.Indices = append(mesh.Indices, nv)
		}
		if gi < len(m.faces) {
			mesh.Faces = m.faces[gi]
		}
		if mesh.Faces == nil {
			// The exporter would look for quads in triangles a generator wrote; these are the file's.
			mesh.Faces = slices.Repeat([]uint32{3}, len(mesh.Indices)/3)
		}
		var colors []math3d.Vec4
		var bind *polymesh.Mat4
		if d.skin != nil {
			bind = d.skin.bind
		}
		for _, v := range used {
			p, nm := m.pos[v], [3]float64{}
			if m.nrm != nil {
				nm = m.nrm[v]
			}
			if bind != nil {
				p, nm = bind.Point(p), bind.Normal(nm)
			}
			mesh.Positions = append(mesh.Positions, bd.point(p))
			if m.nrm != nil {
				mesh.Normals = append(mesh.Normals, bd.normal(nm).Norm())
			}
			if m.uv != nil {
				mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(m.uv[v][0]), Y: float32(1 - m.uv[v][1])})
			}
			for i, set := range m.uvSets {
				t := math3d.Vec2{X: float32(set[v][0]), Y: float32(1 - set[v][1])}
				if i == 0 {
					mesh.UV2s = append(mesh.UV2s, t)
					continue
				}
				for len(mesh.ExtraUVs) < i {
					mesh.ExtraUVs = append(mesh.ExtraUVs, nil)
				}
				mesh.ExtraUVs[i-1] = append(mesh.ExtraUVs[i-1], t)
			}
			if m.col != nil {
				c := m.col[v]
				colors = append(colors, math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(c[3])})
			}
			for i, set := range m.cols {
				if i == len(mesh.ExtraColors) {
					mesh.ExtraColors = append(mesh.ExtraColors, make([]math3d.Vec4, 0, len(used)))
				}
				c := set[v]
				mesh.ExtraColors[i] = append(mesh.ExtraColors[i], math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(c[3])})
			}
		}
		for _, c := range m.custom {
			a := render3d.VertexAttribute{Format: c.format, Components: c.comps, Data: make([]float32, 0, len(used)*c.comps)}
			for _, v := range used {
				a.Data = append(a.Data, c.data[v*c.comps:(v+1)*c.comps]...)
			}
			if mesh.Custom == nil {
				mesh.Custom = map[string]render3d.VertexAttribute{}
			}
			mesh.Custom[c.name] = a
		}
		if m.nrm != nil && slices.ContainsFunc(mesh.Normals, func(v math3d.Vec3) bool { return v.Len() < 0.5 }) {
			bd.drop("normals", m.name, "some normals are zero; the mesh's normals are generated instead")
			mesh.Normals = nil
		}
		useColor := colors != nil && (mi < 0 || d.colorMats[mi])
		if useColor {
			mesh.LinearColors = colors
		} else if mesh.ExtraColors != nil {
			// glTF numbers colour sets from COLOR_0; a white one leaves the material drawing as it does without colours.
			mesh.LinearColors = slices.Repeat([]math3d.Vec4{{X: 1, Y: 1, Z: 1, W: 1}}, len(mesh.Positions))
		}
		if mesh.Normals == nil {
			if d.skin != nil || d.morph != nil {
				// A skinned or morphed mesh keeps one vertex per corner the skin weighs and the targets move, so its normals are smoothed over the vertices as they are rather than split at creases.
				mesh.Normals = smoothNormals(mesh)
			} else if err := mesh.GenerateNormals(true, math.Pi/3); err != nil {
				// GenerateNormals splits vertices at creases and carries LinearColors and the UV sets with them.
				return fmt.Errorf("scene: mesh %s normals: %w", m.name, err)
			}
		}
		var mat scenemodel.Material
		var matID uint32
		if mi >= 0 && mi < len(mats) {
			mat, matID = mats[mi], bd.matIDs[mi]
		} else {
			mat = scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.8, NormalScale: 1, OcclusionStrength: 1}
			if useColor {
				// The colours alone colour a mesh without a material.
				mat.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			}
			if bd.defaults[useColor] == 0 {
				bd.defaults[useColor] = bd.id()
			}
			matID = bd.defaults[useColor]
		}
		p := scenemodel.Part{Mesh: mesh, MeshID: bd.id(), Material: mat, MaterialID: matID}
		if useColor {
			p.VertexColors = mesh.LinearColors
		}
		dr.Parts = append(dr.Parts, p)
		if d.morph != nil {
			if err := bd.morphTargets(dr, len(dr.Parts)-1, m, d.morph, used, bind); err != nil {
				return err
			}
		}
		bd.rep.Triangles += len(mesh.Indices) / 3
		if len(mesh.Positions) == len(used) {
			pts := make([]int, len(used))
			for i, v := range used {
				pts[i] = -1
				if m.points != nil {
					pts[i] = m.points[v]
				}
			}
			cps = append(cps, pts)
		} else {
			cps = append(cps, nil)
		}
	}
	if len(dr.Parts) == 0 {
		return nil
	}
	bd.rep.Meshes++
	if d.skin != nil {
		bd.bindSkin(n, dr, d.skin, cps)
	}
	if d.morph != nil {
		w := make([]float32, len(d.morph.weights))
		for i, x := range d.morph.weights {
			w[i] = float32(x)
		}
		if err := dr.SetMorphWeights(w); err != nil {
			return fmt.Errorf("scene: mesh %s: %w", m.name, err)
		}
		bd.morphed[d.morph] = append(bd.morphed[d.morph], dr)
		bd.rep.MorphTargets += len(d.morph.names)
	}
	bd.b.Drawables = append(bd.b.Drawables, dr)
	return nil
}

// morphTargets gives part pi of dr the targets of m that morph names, each vertex's offsets those of the mesh vertex used[i] it was made from, moved by bind when set as the vertices are, turned into glTF's frame.
func (bd *builder) morphTargets(dr *scenemodel.Drawable, pi int, m *ixMesh, morph *ixMorph, used []int, bind *polymesh.Mat4) error {
	normals := polymesh.Identity()
	if bind != nil {
		if inv, ok := bind.Inverse(); ok {
			normals = transpose3(inv)
		}
	}
	targets := make([]scenemodel.MorphTarget, len(morph.names))
	for ti, name := range morph.names {
		t := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, len(used))}
		var src ixTarget
		if ti < len(m.targets) {
			src = m.targets[ti]
		}
		for i, v := range used {
			if v < len(src.pos) {
				d := src.pos[v]
				if bind != nil {
					d = bind.Vector(d)
				}
				r := bd.k.Vector(d)
				t.Positions[i] = math3d.Vec3{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2])}
			}
		}
		if src.nrm != nil && dr.Parts[pi].Mesh.Normals != nil && m.nrm != nil {
			t.Normals = make([]math3d.Vec3, len(used))
			for i, v := range used {
				if v < len(src.nrm) {
					t.Normals[i] = bd.normal(normals.Vector(src.nrm[v]))
				}
			}
		}
		targets[ti] = t
	}
	// A UV set or the colour one target offsets the others offset too, by nothing where they leave it, and the part's own sets bound which are written.
	sets := []bool{m.uv != nil}
	for range m.uvSets {
		sets = append(sets, true)
	}
	for k, has := range sets {
		if !has || !slices.ContainsFunc(m.targets, func(t ixTarget) bool { return k < len(t.uv) && t.uv[k] != nil }) {
			continue
		}
		for ti := range targets {
			t := &targets[ti]
			if t.TexCoords == nil {
				t.TexCoords = make([][]math3d.Vec2, len(sets))
			}
			t.TexCoords[k] = make([]math3d.Vec2, len(used))
			if ti >= len(m.targets) || k >= len(m.targets[ti].uv) || m.targets[ti].uv[k] == nil {
				continue
			}
			set := m.targets[ti].uv[k]
			for i, v := range used {
				if v < len(set) {
					// The mesh's UVs are v down.
					t.TexCoords[k][i] = math3d.Vec2{X: float32(set[v][0]), Y: float32(-set[v][1])}
				}
			}
		}
	}
	if dr.Parts[pi].VertexColors != nil && slices.ContainsFunc(m.targets, func(t ixTarget) bool { return t.col != nil }) {
		for ti := range targets {
			d := make([]math3d.Vec4, len(used))
			if ti < len(m.targets) && m.targets[ti].col != nil {
				for i, v := range used {
					if c := m.targets[ti].col; v < len(c) {
						d[i] = math3d.Vec4{X: float32(c[v][0]), Y: float32(c[v][1]), Z: float32(c[v][2]), W: float32(c[v][3])}
					}
				}
			}
			targets[ti].Colors = [][]math3d.Vec4{d}
		}
	}
	if err := dr.SetMorphTargets(pi, targets); err != nil {
		return fmt.Errorf("scene: mesh %s: %w", m.name, err)
	}
	return nil
}

// bindSkin gives dr's parts the skin's influences, each vertex's four strongest renormalised; vertices no joint weighs on follow the mesh's own node. The drawable moves to a node at the root without a transform, as glTF ignores a skinned mesh node's transform.
func (bd *builder) bindSkin(n *ixNode, dr *scenemodel.Drawable, sk *ixSkin, cps [][]int) {
	skin := bd.skins[sk.key]
	shared := sk.key != nil && skin != nil
	if !shared {
		skin = &scenemodel.Skin{Name: sk.name}
		for i, j := range sk.joints {
			skin.Joints = append(skin.Joints, j.node)
			skin.InverseBind = append(skin.InverseBind, bd.glMatrix(sk.ibm[i]))
		}
		if sk.key != nil {
			bd.skins[sk.key] = skin
		}
	}
	// Vertices no joint weighs on follow the mesh's own node, from where bind put them.
	selfBind := math3d.Mat4Identity()
	if sk.bind != nil {
		if inv, ok := sk.bind.Inverse(); ok {
			selfBind = bd.glMatrix(inv)
		}
	}
	self := -1
	own := func() int {
		if self < 0 {
			self = len(skin.Joints)
			skin.Joints = append(skin.Joints, n.node)
			skin.InverseBind = append(skin.InverseBind, selfBind)
		}
		return self
	}
	over, unweighted := 0, 0
	for pi := range dr.Parts {
		pts := cps[pi]
		nv := len(dr.Parts[pi].Mesh.Positions)
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, nv), Weights: make([]math3d.Vec4, nv)}
		for v := range nv {
			var inf []ixInfluence
			if pts != nil && pts[v] >= 0 && pts[v] < len(sk.weights) {
				for _, x := range sk.weights[pts[v]] {
					if x.joint == ownNode {
						inf = append(inf, ixInfluence{joint: own(), weight: x.weight})
						continue
					}
					if x.joint >= 0 && x.joint < len(sk.joints) && x.weight > 0 && !math.IsInf(x.weight, 0) {
						inf = append(inf, x)
					}
				}
			}
			slices.SortStableFunc(inf, func(a, b ixInfluence) int { return cmp.Compare(a.joint, b.joint) })
			merged := inf[:0]
			for _, x := range inf {
				if k := len(merged); k > 0 && merged[k-1].joint == x.joint {
					merged[k-1].weight += x.weight
					continue
				}
				merged = append(merged, x)
			}
			slices.SortStableFunc(merged, func(a, b ixInfluence) int { return cmp.Compare(b.weight, a.weight) })
			if len(merged) > maxInfluences {
				over++
				merged = merged[:maxInfluences]
			}
			total := 0.0
			for _, x := range merged {
				total += x.weight
			}
			if total <= 0 {
				unweighted++
				merged, total = []ixInfluence{{joint: own(), weight: 1}}, 1
			}
			var w [4]float32
			for k, x := range merged {
				ps.Joints[v][k] = uint16(x.joint)
				w[k] = float32(x.weight / total)
			}
			ps.Weights[v] = math3d.Vec4{X: w[0], Y: w[1], Z: w[2], W: w[3]}
		}
		dr.Parts[pi].Skin = ps
	}
	if over > 0 {
		bd.drop("skin_influences", sk.name, fmt.Sprintf("%d vertices weigh on more than %d joints; the %d strongest are kept, renormalised", over, maxInfluences, maxInfluences))
	}
	if unweighted > 0 {
		bd.drop("skin_unweighted", sk.name, fmt.Sprintf("%d vertices no joint weighs on follow the mesh's own node", unweighted))
	}
	dr.Skin = skin
	// With skinsInPlace the mesh stays on its object's node, which glTF's skinning ignores the transform of, so ExportGLB writes it under the object's name and parent.
	if bd.skinsInPlace && len(n.draws) == 1 {
		bd.inPlace = append(bd.inPlace, n.node)
	} else {
		node := scene3d.NewNode(n.name + "_skin")
		_ = bd.b.Layers["main"].AddChild(node)
		dr.Node = node
	}
	if !shared {
		bd.rep.Skins++
		bd.rep.Joints += len(sk.joints)
	}
}

// clip turns a clip of local matrices into translation, rotation and scale channels at its times.
func (bd *builder) clip(c ixClip) (scenemodel.GLBAnimation, bool) {
	a := scenemodel.GLBAnimation{Name: c.name}
	for _, t := range c.times {
		a.Times = append(a.Times, float32(t))
	}
	for _, ch := range c.channels {
		times := c.times
		if ch.times != nil {
			times = ch.times
		}
		if ch.node == nil || ch.node.node == nil || len(ch.matrices) != len(times) {
			continue
		}
		var own []float32
		for _, t := range ch.times {
			own = append(own, float32(t))
		}
		tr := scenemodel.GLBChannel{Node: ch.node.node, NodeName: ch.node.name, Path: scenemodel.GLBPathTranslation}
		ro := scenemodel.GLBChannel{Node: ch.node.node, NodeName: ch.node.name, Path: scenemodel.GLBPathRotation}
		sc := scenemodel.GLBChannel{Node: ch.node.node, NodeName: ch.node.name, Path: scenemodel.GLBPathScale}
		for i, m := range ch.matrices {
			t := bd.transform(m, ch.node.reported())
			if i > 0 && ro.Rotations[i-1].Dot(t.Rot) < 0 {
				t.Rot = math3d.Quat{X: -t.Rot.X, Y: -t.Rot.Y, Z: -t.Rot.Z, W: -t.Rot.W}
			}
			tr.Translations = append(tr.Translations, t.Pos)
			ro.Rotations = append(ro.Rotations, t.Rot)
			sc.Scales = append(sc.Scales, t.Scale)
		}
		held := [3]bool{holds(vec3Floats(tr.Translations), 3), holds(quatFloats(ro.Rotations), 4), holds(vec3Floats(sc.Scales), 3)}
		for k, out := range []scenemodel.GLBChannel{tr, ro, sc} {
			if ch.optional && !ch.keyed[k] && held[k] {
				continue
			}
			out.Times = own
			a.Channels = append(a.Channels, out)
			bd.chans = append(bd.chans, glbChannel{anim: c.name, node: ch.node.node.Name, path: string(out.Path), step: ch.step[k], keyed: ch.keyed[k]})
		}
	}
	for _, w := range c.weights {
		if len(w.values) != len(c.times) {
			continue
		}
		for _, dr := range bd.morphed[w.morph] {
			ch := scenemodel.GLBChannel{Node: dr.Node, NodeName: dr.Node.Name, Path: scenemodel.GLBPathWeights}
			for _, vs := range w.values {
				key := make([]float32, len(w.morph.names))
				for i := range key {
					if i < len(vs) {
						key[i] = float32(vs[i])
					}
				}
				ch.Weights = append(ch.Weights, key)
			}
			a.Channels = append(a.Channels, ch)
			bd.chans = append(bd.chans, glbChannel{anim: c.name, node: dr.Node.Name, path: string(scenemodel.GLBPathWeights), keyed: true})
		}
	}
	return a, len(a.Channels) > 0 && len(a.Times) > 0
}

// textures loads image files once each, by path in the file system, else by base name in the file's own directory.
type textures struct {
	fsys  fs.FS
	dir   string
	cache map[string]*scenemodel.Texture
	// keepEncoded keeps the bytes of each PNG or JPEG image decoded on its texture (scenemodel.Texture.Encoded), which ExportGLB writes unchanged, so a JPEG stays the same JPEG.
	keepEncoded bool
	report      *Report
	drop        func(kind, target, detail string)
}

func (t *textures) load(file, user string) *scenemodel.Texture {
	return t.loadFile(file, user, false)
}

// loadFile is load for a file a model links. above lets the path lead above the file system's root where it reads there (BlendDir), as a relative // path of a .blend file may.
func (t *textures) loadFile(file, user string, above bool) *scenemodel.Texture {
	key := file
	if above && strings.HasPrefix(path.Clean(file), "../") {
		// The same path that is not a // path is not read above the root.
		key = "//" + file
	}
	if tex, ok := t.cache[key]; ok {
		return tex
	}
	t.cache[key] = nil
	if t.fsys == nil {
		t.drop("texture_file", user, file+" cannot be read: no directory was given to read it from")
		return nil
	}
	data, name, tried, err := findFile(t.fsys, t.dir, file, above)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		t.drop("texture_file", user, fmt.Sprintf("%s was not found (tried %s)", file, strings.Join(tried, ", ")))
		return nil
	case err != nil:
		t.drop("texture_file", user, fmt.Sprintf("%s could not be read: %v", file, err))
		return nil
	}
	return t.decode(key, name, data, user)
}

// findFile reads the file a model links as file, a path in fsys, or else the file of its base name in dir, the model's directory in fsys. It returns the name it was read by, and the names it tried; the error is fs.ErrNotExist when neither exists. above lets file lead above fsys's root with "../" where fsys reads there (BlendDir).
func findFile(fsys fs.FS, dir, file string, above bool) (data []byte, name string, tried []string, err error) {
	if fsys == nil {
		return nil, "", nil, errors.New("no directory was given to read it from")
	}
	for _, p := range []string{path.Clean(file), path.Join(dir, path.Base(file))} {
		if p == "." || slices.Contains(tried, p) {
			continue
		}
		var d []byte
		var e error
		if fs.ValidPath(p) {
			d, e = fs.ReadFile(fsys, p)
		} else if bd, ok := fsys.(blendDir); ok && above && strings.HasPrefix(p, "../") {
			d, e = bd.read(p)
		} else {
			continue
		}
		if e == nil {
			return d, p, tried, nil
		}
		tried = append(tried, p)
		// A file that is there but cannot be read says more than one that is not.
		if err == nil || (errors.Is(err, fs.ErrNotExist) && !errors.Is(e, fs.ErrNotExist)) {
			err = e
		}
	}
	if err == nil {
		err = fs.ErrNotExist
	}
	return nil, "", tried, err
}

// BlendDir returns dir, the directory of a .blend file, as the file system ConvertBlend and ModelFS read the files it links from: like os.DirFS, but only regular files, and the file's relative // paths also reach files above dir, as Blender follows them. A .blend file may come from anyone, so what it links there is used only as the kind of data it is linked as, such as an image that decodes, and no other path leads out of dir.
func BlendDir(dir string) fs.FS {
	// An absolute path keeps ".." meaning the parent of the directory as it is named, not of what "." is.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return blendDir{FS: os.DirFS(dir), dir: dir}
}

type blendDir struct {
	fs.FS
	dir string
}

func (d blendDir) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return d.read(name)
}

// read reads the regular file at name, a slash-separated path from d's directory that may start with any number of "../".
func (d blendDir) read(name string) ([]byte, error) {
	up, rest := d.dir, path.Clean(name)
	for {
		r, ok := strings.CutPrefix(rest, "../")
		if !ok {
			break
		}
		up, rest = filepath.Dir(up), r
	}
	// Localize refuses what is not a plain relative path here, such as a drive or a device name on Windows.
	local, err := filepath.Localize(rest)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	file := filepath.Join(up, local)
	// The file is looked at before it is opened, since opening a named pipe waits for a writer.
	fi, err := os.Stat(file)
	if err == nil && !fi.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("not a regular file")}
	}
	var data []byte
	if err == nil {
		data, err = os.ReadFile(file)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		// Reports name the file as the .blend file does, without the local directory.
		return nil, &fs.PathError{Op: pe.Op, Path: name, Err: pe.Err}
	}
	return data, err
}

// decode decodes image data named name as the texture cached under key, reporting data it cannot decode.
func (t *textures) decode(key, name string, data []byte, user string) *scenemodel.Texture {
	img, err := blend.DecodeImage(data)
	if err != nil {
		t.drop("texture_format", user, fmt.Sprintf("%s: %v", name, err))
		return nil
	}
	tex := &scenemodel.Texture{Name: name, Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	t.cache[key] = tex
	if t.keepEncoded {
		if mime := imageMime(data); mime != "" {
			tex.Encoded = &scenemodel.EncodedImage{Bytes: data, MimeType: mime}
		}
	}
	t.report.Textures++
	return tex
}

// smoothNormals returns m's area-weighted vertex normals, +Y for a vertex no face with area touches.
func smoothNormals(m render3d.Mesh) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(m.Positions))
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		n := m.Positions[b].Sub(m.Positions[a]).Cross(m.Positions[c].Sub(m.Positions[a]))
		out[a], out[b], out[c] = out[a].Add(n), out[b].Add(n), out[c].Add(n)
	}
	for i, n := range out {
		if n.Len() == 0 {
			out[i] = math3d.Vec3{Y: 1}
			continue
		}
		out[i] = n.Norm()
	}
	return out
}

// imageMime is the glTF mime type of an encoded PNG or JPEG image, "" for any other format, which glTF's core does not carry.
func imageMime(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	}
	return ""
}
