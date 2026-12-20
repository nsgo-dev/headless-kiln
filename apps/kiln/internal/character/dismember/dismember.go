// Package dismember cuts a skinned character into severable limb pieces at chosen joints, as Unreal and Unity sever setups and Blender cut workflows prepare limb loss: each cut splits the skin along the loop where the limb's weights take over, caps both open boundaries with a domed stump in its own material, and keeps every piece skinned to the same skeleton on a node of its own, with hidden caps, so a game severs a limb by toggling visibility. It backs kiln dismember.
package dismember

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// ManifestVersion is the version of the manifest Apply writes.
	ManifestVersion = 1
	// DefaultCapMaterial names the stump caps' material.
	DefaultCapMaterial = "stump_flesh"
	// DefaultDome is the default height of a cap's dome as a share of its loop's mean radius.
	DefaultDome = 0.15
	// ExtrasKey is the key of the manifest in the glTF root's extras and of each node's role in its extras.
	ExtrasKey = "kiln:dismember"
)

// DefaultCapColor is the caps' flat sRGB flesh colour, a light salmon, #e3988f.
var DefaultCapColor = [3]float64{0.89, 0.596, 0.561}

// AutoSlots are the humanoid slots -cuts auto cuts at, as animcore.DetectRigBoneMap names them: the neck (the head when the rig has no neck), both upper arms and forearms and both thighs and shins.
var AutoSlots = []string{"neck", "upper_arm_l", "lower_arm_l", "upper_arm_r", "lower_arm_r", "upper_leg_l", "lower_leg_l", "upper_leg_r", "lower_leg_r"}

// Options configures Apply.
type Options struct {
	// Cuts are the joints to cut at, by name; Auto picks them instead.
	Cuts []string
	// Auto cuts at the standard humanoid set of AutoSlots found by the rig's humanoid mapping.
	Auto bool
	// Dome is the height of each cap's dome as a share of its loop's mean radius; negative indents the cap.
	Dome float64
	// CapMaterial names the caps' material, DefaultCapMaterial when empty.
	CapMaterial string
	// CapColor is the caps' sRGB base colour in [0, 1].
	CapColor [3]float64
	// Ragdoll, when set, is the character's fitted ragdoll, whose bodies give each cut's suggested physics.
	Ragdoll *collision.Ragdoll
	// File names the input in diagnostics.
	File string
}

// Manifest describes the cuts for a game: which nodes to hide and show to sever each limb, the bones that drive the severed piece and its suggested physics. It is written beside the output and into the glTF root's extras under ExtrasKey.
type Manifest struct {
	Version     int    `json:"version"`
	CapMaterial string `json:"capMaterial"`
	Cuts        []Cut  `json:"cuts"`
}

// Cut is one severable limb.
type Cut struct {
	// Joint is the joint the limb is cut at, and Parent the cut whose piece it hangs from, empty when it hangs from the body.
	Joint  string `json:"joint"`
	Parent string `json:"parent,omitempty"`
	// Piece is the node drawing the limb's skin, down to the next cut; Stump the hidden cap closing the side it was cut from and Cap the hidden cap closing the piece. Each is empty when the cut made none; a model with several skins gets a node per skin, the others listed in Hide and Show.
	Piece string `json:"piece,omitempty"`
	Stump string `json:"stump,omitempty"`
	Cap   string `json:"cap,omitempty"`
	// Hide are the nodes to hide to sever the limb: its piece and cap, and the pieces and caps of every cut under it, which go with it. Show is the stump to show.
	Hide []string `json:"hide"`
	Show []string `json:"show"`
	// Bones are the joint and every joint under it, the skeleton of the severed limb's ragdoll.
	Bones []string `json:"bones"`
	// Rest is the joint's rest transform in the model's space, where a standalone piece's root goes to replace the limb.
	Rest Transform `json:"rest"`
	// Triangles counts the piece's triangles, Loops the boundary loops capped and CapTriangles each cap's triangles.
	Triangles    int `json:"triangles"`
	Loops        int `json:"loops"`
	CapTriangles int `json:"capTriangles"`
	// File is the standalone piece's .glb, when one was written.
	File string `json:"file,omitempty"`
	// Physics is the suggested rigid body setup of the severed limb, from the fitted ragdoll.
	Physics *Physics `json:"physics,omitempty"`
}

// Transform is a translation, rotation quaternion (x, y, z, w) and scale.
type Transform struct {
	Translation [3]float64 `json:"translation"`
	Rotation    [4]float64 `json:"rotation"`
	Scale       [3]float64 `json:"scale"`
}

// Physics is a severed limb's suggested physics: its mass and share of the character's, and the ragdoll bodies of its bones, the first the cut joint's own.
type Physics struct {
	Mass      float64                 `json:"mass"`
	MassShare float64                 `json:"massShare"`
	Bodies    []collision.RagdollBody `json:"bodies"`
}

// Result is what Apply made: the manifest, its diagnostics, and what Annotate, PieceGLB and Preview need.
type Result struct {
	Manifest    Manifest
	Diagnostics []diag.Diagnostic
	// Triangles is the body's triangle count after the cut.
	Triangles int

	roles   map[string]nodeRole
	pieces  map[string]*scenemodel.Built
	stumps  map[string][]*scenemodel.Drawable
	moved   map[string][]*scenemodel.Drawable
	normals map[string]math3d.Vec3
	order   []string
	parent  map[string]string
}

type nodeRole struct {
	Role   string `json:"role"`
	Cut    string `json:"cut"`
	Hidden bool   `json:"hidden,omitempty"`
}

// cutSet is the cuts resolved against the skins: their names in order and, per cut, the cut it hangs from (-1 for the body).
type cutSet struct {
	names  []string
	index  map[string]int
	parent []int
}

func (c *cutSet) depth(k int) int {
	d := 0
	for ; k >= 0; k = c.parent[k] {
		d++
	}
	return d
}

// under reports whether cut k is j or hangs from it, directly or not.
func (c *cutSet) under(k, j int) bool {
	for ; k >= 0; k = c.parent[k] {
		if k == j {
			return true
		}
	}
	return false
}

// Apply dismembers the visible skinned drawables of b at the cuts opts names: each cut's limb moves onto a new node beside its drawable, skinned to the same skeleton, and its two caps onto hidden-by-default nodes. The triangles are split whole, each going to the region whose joints weigh most on its corners, so the body and the pieces hold every original triangle once; caps close each boundary loop with a dome in the cap material. b is changed in place, so export it afterwards.
func Apply(b *scenemodel.Built, opts Options) (*Result, error) {
	if b == nil {
		return nil, errors.New("dismember: scene is not built")
	}
	if !opts.Auto && len(opts.Cuts) == 0 {
		return nil, errors.New("dismember: name the joints to cut at, or auto")
	}
	if opts.CapMaterial == "" {
		opts.CapMaterial = DefaultCapMaterial
	}
	groups := skinGroups(b)
	if len(groups) == 0 {
		return nil, errors.New("dismember: the model has no skinned mesh; rig it with kiln rig first")
	}
	names := opts.Cuts
	if opts.Auto {
		var err error
		if names, err = autoCuts(b, groups); err != nil {
			return nil, err
		}
	}
	cs, err := resolveCuts(groups, names)
	if err != nil {
		return nil, err
	}

	res := &Result{
		Manifest: Manifest{Version: ManifestVersion, CapMaterial: opts.CapMaterial},
		roles:    map[string]nodeRole{},
		pieces:   map[string]*scenemodel.Built{},
		stumps:   map[string][]*scenemodel.Drawable{},
		moved:    map[string][]*scenemodel.Drawable{},
		normals:  map[string]math3d.Vec3{},
		parent:   map[string]string{},
	}
	mm := &scenemesh.MeshMutator{Next: 1}
	var matID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.Next = max(mm.Next, d.Parts[pi].MeshID+1)
			matID = max(matID, d.Parts[pi].MaterialID)
		}
	}
	capMat := scenemodel.Material{
		Name:      opts.CapMaterial,
		BaseColor: math3d.Vec4{X: float32(scenecore1.SrgbToLinear(opts.CapColor[0])), Y: float32(scenecore1.SrgbToLinear(opts.CapColor[1])), Z: float32(scenecore1.SrgbToLinear(opts.CapColor[2])), W: 1},
		Roughness: 0.75,
	}
	capMatID := matID + 1
	taken := nodeNames(b)

	// Label and seam every source first, while the meshes are whole, so the standalone pieces read the original geometry.
	stats := make([]cutStats, len(cs.names))
	for _, g := range groups {
		g.labelJoints(cs)
		for _, s := range g.srcs {
			s.label(g, cs)
			s.seams(cs, opts, &stats)
		}
	}

	// Each cut's nodes by role, one per skin that has the geometry, the first named <joint>_<role>.
	created := make([]map[string][]string, len(cs.names))
	for k := range created {
		created[k] = map[string][]string{}
	}
	nameOf := func(k int, role string) string {
		base := cs.names[k] + "_" + role
		name := base
		for i := 1; taken[name]; i++ {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		taken[name] = true
		created[k][role] = append(created[k][role], name)
		return name
	}

	for k, name := range cs.names {
		res.pieces[name] = buildStandalone(groups, cs, k, capMat, capMatID)
	}

	// Pieces and caps, one node each per cut and skin, beside the skin's first drawable.
	for _, g := range groups {
		host := g.srcs[0].d
		parent := host.Node.Parent()
		if parent == nil {
			parent = host.Node
		}
		for k := range cs.names {
			piece := &scenemodel.Drawable{Object: host.Object, Skin: g.skin}
			for _, s := range g.srcs {
				if err := s.appendPiece(piece, k+1, mm); err != nil {
					return nil, err
				}
			}
			stump := &scenemodel.Drawable{Object: host.Object, Skin: g.skin}
			capD := &scenemodel.Drawable{Object: host.Object, Skin: g.skin}
			for _, s := range g.srcs {
				for _, c := range s.caps {
					if c.cut != k {
						continue
					}
					if c.outer {
						appendCap(stump, c.mesh, c.skin, capMat, capMatID, mm)
					} else {
						appendCap(capD, c.mesh, c.skin, capMat, capMatID, mm)
					}
				}
			}
			for _, dd := range []struct {
				d    *scenemodel.Drawable
				role string
			}{{piece, "piece"}, {stump, "stump"}, {capD, "cap"}} {
				if len(dd.d.Parts) == 0 {
					continue
				}
				name := nameOf(k, dd.role)
				n := scene3d.NewNode(name)
				n.SetLocal(host.Node.Local)
				if err := parent.AddChild(n); err != nil {
					return nil, err
				}
				bounds := math3d.AABBEmpty()
				for _, p := range dd.d.Parts {
					for _, pos := range p.Mesh.Positions {
						bounds = bounds.ExpandPoint(pos)
					}
				}
				n.SetLocalBounds(bounds)
				dd.d.Node = n
				b.Drawables = append(b.Drawables, dd.d)
				res.roles[name] = nodeRole{Role: dd.role, Cut: cs.names[k], Hidden: dd.role != "piece"}
				switch dd.role {
				case "stump":
					res.stumps[cs.names[k]] = append(res.stumps[cs.names[k]], dd.d)
					outer := "body"
					if cs.parent[k] >= 0 {
						outer = cs.names[cs.parent[k]]
					}
					res.moved[outer] = append(res.moved[outer], dd.d)
				default:
					res.moved[cs.names[k]] = append(res.moved[cs.names[k]], dd.d)
				}
			}
		}
	}

	// The body keeps the triangles no cut took.
	for _, g := range groups {
		for _, s := range g.srcs {
			n, err := s.keepBody(mm)
			if err != nil {
				return nil, err
			}
			res.Triangles += n
		}
	}
	b.Meshes = int(mm.Next)
	b.Materials = int(capMatID) + 1

	for k, name := range cs.names {
		st := stats[k]
		first := func(role string) string {
			if ns := created[k][role]; len(ns) > 0 {
				return ns[0]
			}
			return ""
		}
		c := Cut{Joint: name, Piece: first("piece"), Stump: first("stump"), Cap: first("cap"), Triangles: st.tris, Loops: st.loops, CapTriangles: st.capTris}
		if cs.parent[k] >= 0 {
			c.Parent = cs.names[cs.parent[k]]
		}
		res.parent[name] = c.Parent
		for j := range cs.names {
			if cs.under(j, k) {
				c.Hide = append(c.Hide, created[j]["piece"]...)
				c.Hide = append(c.Hide, created[j]["cap"]...)
				if j != k {
					c.Hide = append(c.Hide, created[j]["stump"]...)
				}
			}
		}
		c.Show = append([]string{}, created[k]["stump"]...)
		joint := groups.joint(name)
		c.Bones = subtreeNames(joint, groups)
		wt := joint.WorldTransform()
		c.Rest = Transform{
			Translation: [3]float64{r6(wt.Pos.X), r6(wt.Pos.Y), r6(wt.Pos.Z)},
			Rotation:    [4]float64{r6(wt.Rot.X), r6(wt.Rot.Y), r6(wt.Rot.Z), r6(wt.Rot.W)},
			Scale:       [3]float64{r6(wt.Scale.X), r6(wt.Scale.Y), r6(wt.Scale.Z)},
		}
		if st.normalW > 0 {
			res.normals[name] = st.normal.Scale(1 / st.normalW).Norm()
		}
		c.Physics = physicsFor(opts.Ragdoll, c.Bones)
		res.Manifest.Cuts = append(res.Manifest.Cuts, c)
		res.order = append(res.order, name)
		res.Diagnostics = append(res.Diagnostics, st.diagnostics(name, opts.File)...)
	}
	return res, nil
}

// physicsFor sums the ragdoll bodies of bones, the first bone's body first.
func physicsFor(rag *collision.Ragdoll, bones []string) *Physics {
	if rag == nil || len(bones) == 0 {
		return nil
	}
	ph := &Physics{}
	for _, name := range bones {
		for _, body := range rag.Bodies {
			if body.Bone == name {
				ph.Bodies = append(ph.Bodies, body)
				ph.Mass += body.Mass
			}
		}
	}
	if len(ph.Bodies) == 0 {
		return nil
	}
	ph.Mass = r6(ph.Mass)
	if rag.TotalMass > 0 {
		ph.MassShare = r6(ph.Mass / rag.TotalMass)
	}
	return ph
}

// skinGroup is the visible skinned drawables sharing one skin.
type skinGroup struct {
	skin *scenemodel.Skin
	srcs []*source
	// jointLabel is each skin joint's region: 0 for the body, k+1 for cut k.
	jointLabel []int
}

type groupList []*skinGroup

func (gs groupList) joint(name string) *scene3d.Node {
	for _, g := range gs {
		for _, j := range g.skin.Joints {
			if j != nil && j.Name == name {
				return j
			}
		}
	}
	return nil
}

func skinGroups(b *scenemodel.Built) groupList {
	var out groupList
	by := map[*scenemodel.Skin]*skinGroup{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		skinned := false
		for pi := range d.Parts {
			if scenecore2.PartSkinned(d, &d.Parts[pi]) && scenecore2.SkinLengthsMatch(&d.Parts[pi]) {
				skinned = true
			}
		}
		if !skinned {
			continue
		}
		g := by[d.Skin]
		if g == nil {
			g = &skinGroup{skin: d.Skin}
			by[d.Skin] = g
			out = append(out, g)
		}
		g.srcs = append(g.srcs, &source{d: d})
	}
	return out
}

// autoCuts finds the AutoSlots in the rig's humanoid mapping, from the glTF model of the first skinned drawable.
func autoCuts(b *scenemodel.Built, groups groupList) ([]string, error) {
	var bones map[string]string
	for _, g := range groups {
		m := b.Models[g.srcs[0].d.Object]
		if m == nil || m.Doc == nil {
			continue
		}
		bm, err := animcore.DetectRigBoneMap(m.Doc)
		if err != nil {
			continue
		}
		bones = bm.Bones
		break
	}
	var out []string
	for _, slot := range AutoSlots {
		name := bones[slot]
		if slot == "neck" && name == "" {
			name = bones["head"]
		}
		if name != "" && groups.joint(name) != nil && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("dismember: auto found no humanoid neck, arm or leg joints; name the joints to cut at")
	}
	return out, nil
}

func resolveCuts(groups groupList, names []string) (*cutSet, error) {
	cs := &cutSet{index: map[string]int{}}
	var missing []string
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, errors.New("dismember: a cut names no joint")
		}
		if _, dup := cs.index[name]; dup {
			return nil, fmt.Errorf("dismember: the joint %s is cut twice", name)
		}
		if groups.joint(name) == nil {
			missing = append(missing, name)
			continue
		}
		cs.index[name] = len(cs.names)
		cs.names = append(cs.names, name)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("dismember: no skin has a joint named %s", strings.Join(missing, ", "))
	}
	cs.parent = make([]int, len(cs.names))
	for k, name := range cs.names {
		cs.parent[k] = -1
		for n := groups.joint(name).Parent(); n != nil; n = n.Parent() {
			if j, ok := cs.index[n.Name]; ok {
				cs.parent[k] = j
				break
			}
		}
	}
	return cs, nil
}

func (g *skinGroup) labelJoints(cs *cutSet) {
	g.jointLabel = make([]int, len(g.skin.Joints))
	for i, j := range g.skin.Joints {
		for n := j; n != nil; n = n.Parent() {
			if k, ok := cs.index[n.Name]; ok {
				g.jointLabel[i] = k + 1
				break
			}
		}
	}
}

// subtreeNames lists joint and the skin joints under it, in the first skin's joint order with joint first.
func subtreeNames(joint *scene3d.Node, groups groupList) []string {
	out := []string{joint.Name}
	for _, g := range groups {
		for _, j := range g.skin.Joints {
			if j == nil || j == joint || slices.Contains(out, j.Name) {
				continue
			}
			if isUnder(j, joint) {
				out = append(out, j.Name)
			}
		}
	}
	return out
}

// isUnder reports whether n is a descendant of the node named like root, so skins with joints of the same names agree.
func isUnder(n, root *scene3d.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p == root || p.Name == root.Name {
			return true
		}
	}
	return false
}

func nodeNames(b *scenemodel.Built) map[string]bool {
	out := map[string]bool{}
	var walk func(n *scene3d.Node)
	walk = func(n *scene3d.Node) {
		out[n.Name] = true
		for _, c := range n.Children() {
			walk(c)
		}
	}
	seen := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		root := d.Node
		for root.Parent() != nil {
			root = root.Parent()
		}
		if !seen[root] {
			seen[root] = true
			walk(root)
		}
	}
	return out
}

// r6 rounds x to six decimals, so the manifest reads the same on every architecture.
func r6[T float32 | float64](x T) float64 { return math.Round(float64(x)*1e6) / 1e6 }
