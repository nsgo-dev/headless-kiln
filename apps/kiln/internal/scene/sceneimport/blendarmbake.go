package sceneimport

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendconstraint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendmod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// armatureBake is a mesh object whose deform modifiers come after the Armature modifier that skins it: pre is its mesh as the modifiers before the Armature modifier leave it, mods the modifiers after it, armature the Armature modifier's name and deform the deform modifiers' names.
type armatureBake struct {
	pre      *blend.Mesh
	mods     []blend.Modifier
	armature string
	deform   []string
}

// deformsAfterArmature says whether a modifier of kind moves the vertices of the mesh it is given, which Blender does to the posed mesh when it comes after the Armature modifier: the deform modifiers of blendmod.Modifiers and the Displace modifier.
func deformsAfterArmature(kind string) bool {
	_, ok := blendmod.Modifiers[kind]
	return ok || kind == "displace"
}

// skinningArmature is the index in mods of the first Armature modifier on in the viewport that names an armature with joints, which skins the mesh, or -1 for none.
func (bi *blendImport) skinningArmature(mods []blend.Modifier) int {
	for i, md := range mods {
		a := md.Objects["object"]
		if md.Viewport && md.Kind == "armature" && a != nil && a.Armature != nil && bi.joints[a] != nil {
			return i
		}
	}
	return -1
}

// afterArmature handles the deform modifiers that come after mesh object o's Armature modifier mods[0], pre being the mesh the modifiers before it leave: Blender deforms the posed mesh with them, where the skin kiln writes is the rest mesh deformed by them, as Blender's glTF exporter writes it. With -pose current bakeArmatures poses the mesh as Blender does; otherwise each is reported.
func (bi *blendImport) afterArmature(o *blend.Object, pre *blend.Mesh, mods []blend.Modifier) {
	b := armatureBake{pre: pre, mods: mods[1:], armature: mods[0].Name}
	for _, md := range b.mods {
		if md.Viewport && md.Kind != "armature" && deformsAfterArmature(md.Kind) && blendModifiers[md.Kind] != nil {
			b.deform = append(b.deform, md.Name)
		}
	}
	if len(b.deform) == 0 {
		return
	}
	if bi.current {
		bi.armatureBakes[o] = b
		return
	}
	for _, name := range b.deform {
		bi.bd.drop("modifier", o.Name, fmt.Sprintf("the modifier %q comes after the Armature modifier %q, so Blender deforms the posed mesh with it; the skin is the rest mesh deformed by it, as Blender's glTF exporter writes it, and -pose current bakes the posed mesh as Blender shows it", name, b.armature))
	}
}

// bakeArmatures draws each mesh object of armatureBakes as Blender shows it at the frame read: the mesh the modifiers before its Armature modifier leave, skinned by the joints as the pose places them, then run through the modifiers after it in the object's space, written unskinned; this is reported, as clips no longer move it. A mesh with shape keys, which the bake does not mix in, or whose modifiers change over time, keeps its skin and is reported.
func (bi *blendImport) bakeArmatures() {
	if len(bi.armatureBakes) == 0 {
		return
	}
	worlds := ixWorlds(bi.ix.roots)
	for _, o := range bi.sc.Objects {
		b, ok := bi.armatureBakes[o]
		n, old := bi.nodes[o], bi.draws[o]
		if !ok || n == nil || old.skin == nil {
			continue
		}
		list := `"` + strings.Join(b.deform, `", "`) + `"`
		why := ""
		switch {
		case len(b.pre.ShapeKeys) > 1:
			why = "its shape keys, which the bake does not mix in"
		case slices.ContainsFunc(bi.sims, func(s simAnim) bool { return s.o == o }):
			why = "modifiers that change over time"
		}
		if why != "" {
			bi.bd.drop("modifier", o.Name, fmt.Sprintf("the modifiers %s come after the Armature modifier %q, so Blender deforms the posed mesh with them; the mesh has %s, so it is not baked posed, and its skin is the rest mesh deformed by them", list, b.armature, why))
			continue
		}
		sk := bi.skin(o, b.pre)
		if sk == nil {
			continue
		}
		at := slices.IndexFunc(n.draws, func(d ixDraw) bool { return d.mesh == old.mesh })
		if at < 0 {
			continue
		}
		toNode, ok := worlds[n].Inverse()
		if !ok {
			continue
		}
		posed := *b.pre
		posed.Positions = make([][3]float32, len(b.pre.Positions))
		for v, p := range b.pre.Positions {
			posed.Positions[v] = p
			if v >= len(sk.weights) || len(sk.weights[v]) == 0 {
				continue
			}
			q := sk.bind.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
			var acc [3]float64
			total := 0.0
			for _, x := range sk.weights[v] {
				r := worlds[sk.joints[x.joint]].Mul(sk.ibm[x.joint]).Point(q)
				for k := range 3 {
					acc[k] += x.weight * r[k]
				}
				total += x.weight
			}
			for k := range 3 {
				acc[k] /= total
			}
			l := toNode.Point(acc)
			posed.Positions[v] = [3]float32{float32(l[0]), float32(l[1]), float32(l[2])}
		}
		baked := bi.modifiedFrom(o, bi.at, reportNothing, false, &posed, b.mods)
		bi.unskinned[o] = true
		d := bi.meshDraw(o, baked)
		n.draws[at] = d
		bi.draws[o] = d
		bi.bd.drop("modifier", o.Name, fmt.Sprintf("the modifiers %s come after the Armature modifier %q, so Blender deforms the posed mesh with them; the mesh is baked as Blender shows it at the frame read and written unskinned, so clips do not move it", list, b.armature))
	}
}

// ixWorlds is the world matrix of every node below roots.
func ixWorlds(roots []*ixNode) map[*ixNode]polymesh.Mat4 {
	out := map[*ixNode]polymesh.Mat4{}
	var walk func(n *ixNode, parent polymesh.Mat4)
	walk = func(n *ixNode, parent polymesh.Mat4) {
		w := parent.Mul(n.m)
		out[n] = w
		for _, k := range n.kids {
			walk(k, w)
		}
	}
	for _, r := range roots {
		walk(r, polymesh.Identity())
	}
	return out
}

// readAs is an object another one reads at a frame: whole as Object Info reads it (geometryAt), else the mesh alone; playing while meshThen has the scene at the frame, rather than the objects where the file has them; with the armature resting in rest pose (blendImport.resting).
type readAs struct {
	object         *blend.Object
	frame          float64
	whole, playing bool
	resting        *blend.Object
}

// maxReadVertices bounds the vertices of the meshes readMesh keeps, which take from some tens to some hundreds of bytes each.
const maxReadVertices = 1 << 22

// readMesh returns the mesh, or with whole all the geometry, of object c after its modifiers with the scene at, as the modifiers of another object read it (asRead), or nil while it is being evaluated itself. The result is kept, up to maxReadVertices, for the other objects that read c at the frame, which must not change it.
func (bi *blendImport) readMesh(c *blend.Object, at *blend.Scene, whole bool) *blend.Mesh {
	if bi.evaluating[c] {
		bi.cutShort = true
		return nil
	}
	key := readAs{c, at.Frame, whole, bi.keep, bi.resting}
	if m, ok := bi.readMeshes[key]; ok {
		return m
	}
	bi.evaluating[c] = true
	defer delete(bi.evaluating, c)
	outer := bi.cutShort
	bi.cutShort = false
	var m *blend.Mesh
	if whole {
		m = bi.geometryAt(c, at)
	} else {
		m = bi.modifiedAt(c, at, asRead)
	}
	// What an object that reads itself in turn looks like depends on where the round is entered.
	if n := len(m.Positions); !bi.cutShort && bi.readVertices+n <= maxReadVertices {
		bi.readMeshes[key] = m
		bi.readVertices += n
	}
	bi.cutShort = bi.cutShort || outer
	return m
}

// readsShaped reports whether other objects read o in another shape than its own drawable has: with its shape keys mixed or its Armature modifiers applied.
func readsShaped(o *blend.Object) bool {
	return o.Mesh != nil && len(o.Mesh.ShapeKeys) > 1 || slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return md.Kind == "armature" })
}

// readsApart reports whether what is being evaluated of o for another object cannot stand for o's own drawable, nor be stepped with it: o reads in another shape (readsShaped), or an armature rests that may deform what o reads.
func (bi *blendImport) readsApart(o *blend.Object) bool { return readsShaped(o) || bi.resting != nil }

// memoOf returns the blend.Modifier.Memo of o's modifiers in the evaluation report names.
func (bi *blendImport) memoOf(o *blend.Object, report stackReport) map[any]any {
	if report == asRead && bi.readsApart(o) {
		if bi.readMemo[bi.resting] == nil {
			bi.readMemo[bi.resting] = map[any]any{}
		}
		return bi.readMemo[bi.resting]
	}
	return bi.memo
}

// keysAnimated reports whether the actions or drivers of object o's shape keys animate them.
func keysAnimated(o *blend.Object) bool {
	if o.Mesh == nil || o.Mesh.KeyAnim == nil || len(o.Mesh.ShapeKeys) < 2 {
		return false
	}
	return len(o.Mesh.KeyAnim.Drivers) > 0 || slices.ContainsFunc(o.Mesh.KeyAnim.Actions(), func(st blend.NLAStrip) bool {
		s := st.Action.SlotFor(st.SlotHandle, "KE")
		return s != nil && len(s.Curves) > 0
	})
}

// The shape key settings of an object (Object.shapeflag): only the active key shows (Object.show_only_shape_key).
const shapeKeyPinned = 1

// keyShaped returns mesh m of object o in the shape its shape keys give it with the scene at, without them: the reference key's positions, each key's offset from the key it is relative to added at its value there, scaled by its vertex group, muted ones aside, or absolute keys mixed by their weights at the evaluation time; the active key alone when it is pinned.
func (bi *blendImport) keyShaped(o *blend.Object, m *blend.Mesh, at *blend.Scene) *blend.Mesh {
	if len(m.ShapeKeys) < 2 {
		return m
	}
	out := *m
	out.ShapeKeys, out.KeyAnim = nil, nil
	keys := m.ShapeKeys
	if slices.ContainsFunc(keys, func(k blend.ShapeKey) bool { return len(k.Positions) != len(m.Positions) }) {
		return &out
	}
	if active := int(o.Value.Int("shapenr")) - 1; o.Value.Int("shapeflag")&shapeKeyPinned != 0 && active >= 0 && active < len(keys) {
		if keys[active].Mute {
			active = 0
		}
		out.Positions = keys[active].Positions
		return &out
	}
	var os *blend.ObjectState
	if m.KeyAnim != nil {
		os = bi.solvedAt(at.Frame).st.Objects[o]
	}
	weights := make([]float64, len(keys)-1)
	if m.AbsoluteKeys {
		copy(weights, m.AbsoluteWeights(m.EvalTime))
	}
	for i, k := range keys[1:] {
		if !m.AbsoluteKeys {
			weights[i] = float64(k.Value)
		}
		if os != nil && os.KeysMoved {
			if v, ok := os.Keys[k.Name]; ok {
				if weights[i] = v; !m.AbsoluteKeys {
					weights[i] = slid(k, v)
				}
			}
		}
		if k.Mute && !m.AbsoluteKeys {
			weights[i] = 0
		}
	}
	sums := make([][3]float64, len(m.Positions))
	for v, p := range keys[0].Positions {
		sums[v] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	for i, k := range keys[1:] {
		if weights[i] == 0 {
			continue
		}
		rel := keys[0]
		if k.Relative >= 0 && k.Relative < len(keys) && !m.AbsoluteKeys {
			rel = keys[k.Relative]
		}
		mask := keyMask(o, m, k.VertexGroup)
		for v := range sums {
			w := weights[i]
			if mask != nil {
				w *= mask[v]
			}
			for a := range 3 {
				sums[v][a] += w * (float64(k.Positions[v][a]) - float64(rel.Positions[v][a]))
			}
		}
	}
	out.Positions = make([][3]float32, len(sums))
	for v, p := range sums {
		out.Positions[v] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
	}
	return &out
}

// readArmature is Armature modifier md on mesh m of object o as other objects read it, where no skin stands for it: blendmod.ArmatureDeform with the bones as they are posed with the scene at, B-Bones bent, the settings it does not follow reported; m itself when the armature rests (blendImport.resting).
func (bi *blendImport) readArmature(o *blend.Object, m *blend.Mesh, md blend.Modifier, at *blend.Scene) *blend.Mesh {
	arm := md.Objects["object"]
	if arm == nil || arm.Armature == nil || arm == bi.resting {
		return m
	}
	differs := func(why string) {
		bi.bd.drop("modifier", o.Name, fmt.Sprintf("the armature modifier %q, applied to the mesh rather than as a skin, %s", md.Name, why))
	}
	flag := md.Value.Int("deformflag")
	if flag&armaturePreserveVolume != 0 {
		differs("preserves volume, which kiln leaves out there; the mesh is deformed linearly")
		md.Value = withProperty(&md, "use_deform_preserve_volume", 0, 0)
	}
	if md.Value.Int("multi") != 0 {
		differs("is a multi-modifier, which kiln deforms from the positions the modifiers before it leave")
	}
	solved := bi.solvedAt(at.Frame)
	defer placeAt([]*blend.Object{arm}, solved.pose)()
	out, err := blendmod.ArmatureDeform(o, m, md, func(b *blend.Bone) blend.Transform {
		if os := solved.st.Objects[arm]; os != nil {
			if t, ok := os.Pose[b.Name]; ok {
				return t
			}
		}
		return bonePose(arm, b)
	})
	if err != nil {
		differs(fmt.Sprintf("is left out: %v", err))
		return m
	}
	return out
}

// rest has modifiers read other objects with armature arm in rest pose (blendImport.resting), nil for posed, and those parented to a bone of arm, by themselves or by a parent, where the bone at rest puts them, the scene standing at frame. It returns what puts both back.
func (bi *blendImport) rest(arm *blend.Object, frame float64) func() {
	was := bi.resting
	bi.resting = arm
	if arm == nil {
		return func() { bi.resting = was }
	}
	pose := bi.solvedAt(frame).pose
	world, ok := pose.World[arm]
	if !ok {
		world = arm.World
	}
	inverse, ok := world.Inverse()
	worlds := map[*blend.Object]blend.Mat4{}
	for _, c := range bi.sc.Objects {
		b := boneAbove(c, arm)
		if b == nil || !ok {
			continue
		}
		posed, has := pose.Bones[arm][b.Name]
		if !has {
			if posed, has = arm.PoseMat(b.Name); !has {
				continue
			}
		}
		if unposed, ok := posed.Inverse(); ok {
			worlds[c] = c.World
			c.World = world.Mul(b.Rest).Mul(unposed).Mul(inverse).Mul(c.World)
		}
	}
	return func() {
		bi.resting = was
		for c, w := range worlds {
			c.World = w
		}
	}
}

// carrierGroup begins the names of the vertex groups by which what a mesh takes from the objects its modifiers read with an armature at rest is weighed besides by their own groups: with a bone's name after it, the vertices of the objects the bone carries (boneAbove), which move with that bone, and alone, those of objects the armature leaves where they are though they have groups named after its bones. No group of a file is named so.
const carrierGroup = blend.SkinGroup

// carriers returns mesh m of object o, whose modifiers read others with armature arm at rest, with the carrierGroup of each bone of arm that carries an object named after its vertex groups, so the modifiers keep the weights in them.
func (bi *blendImport) carriers(o *blend.Object, m *blend.Mesh, arm *blend.Object) *blend.Mesh {
	names := groupsOf(o, m)
	n := len(names)
	for _, c := range bi.sc.Objects {
		if b := boneAbove(c, arm); b != nil && !slices.Contains(names[n:], carrierGroup+b.Name) {
			names = append(slices.Clip(names), carrierGroup+b.Name)
		}
	}
	if len(names) == n {
		return m
	}
	out := *m
	out.VertexGroups = names
	return &out
}

// carry returns mesh m of object o, which another object reads with armature arm at rest, before o's modifiers, all of it in the carrierGroup o's own vertices belong in (ownCarrier).
func (bi *blendImport) carry(o *blend.Object, m *blend.Mesh, arm *blend.Object) *blend.Mesh {
	m = bi.carriers(o, m, arm)
	own := ownCarrier(o, m, arm)
	if own == "" {
		return m
	}
	names := groupsOf(o, m)
	g := slices.Index(names, own)
	if g < 0 {
		g = len(names)
		names = append(slices.Clip(names), own)
	}
	out := *m
	out.VertexGroups = names
	out.Weights = make([][]blend.Weight, len(m.Positions))
	for v := range out.Weights {
		if v < len(m.Weights) {
			out.Weights[v] = slices.Clip(m.Weights[v])
		}
		out.Weights[v] = append(out.Weights[v], blend.Weight{Group: g, Weight: 1})
	}
	return &out
}

// carried returns mesh m that o's modifiers made of what carry gave: its own vertices, which armature arm does not deform, without weights in the groups named after arm's bones, and those the modifiers made without any weight for arm in o's carrierGroup.
func (bi *blendImport) carried(o *blend.Object, m *blend.Mesh, arm *blend.Object) *blend.Mesh {
	own := ownCarrier(o, m, arm)
	if own == "" || len(m.Positions) == 0 {
		return m
	}
	names := slices.Clip(groupsOf(o, m))
	g := slices.Index(names, own)
	if g < 0 {
		g = len(names)
		names = append(names, own)
	}
	bone := make([]bool, len(names))
	for i, name := range names {
		bone[i] = !strings.HasPrefix(name, carrierGroup) && slices.ContainsFunc(arm.Armature.Bones, func(b *blend.Bone) bool { return b.Name == name })
	}
	out := *m
	out.VertexGroups = names
	out.Weights = make([][]blend.Weight, len(m.Positions))
	for v := range out.Weights {
		var ws []blend.Weight
		if v < len(m.Weights) {
			ws = m.Weights[v]
		}
		switch {
		case slices.ContainsFunc(ws, func(w blend.Weight) bool { return w.Group == g && w.Weight > 0 }):
			for _, w := range ws {
				if w.Group >= len(bone) || w.Group < 0 || !bone[w.Group] {
					out.Weights[v] = append(out.Weights[v], w)
				}
			}
		case slices.ContainsFunc(ws, func(w blend.Weight) bool {
			return w.Weight > 0 && w.Group >= 0 && w.Group < len(names) && (bone[w.Group] || strings.HasPrefix(names[w.Group], carrierGroup))
		}):
			out.Weights[v] = ws
		default:
			out.Weights[v] = append(slices.Clip(ws), blend.Weight{Group: g, Weight: 1})
		}
	}
	return &out
}

// ownCarrier returns the carrierGroup the vertices of object o, whose mesh is m, belong in for a mesh armature arm skins: that of the bone that carries o, or the one that is no bone's when o has groups named after bones of arm; "" when it has none, or when o's Armature modifier deforms it by them.
func ownCarrier(o *blend.Object, m *blend.Mesh, arm *blend.Object) string {
	if deformedBy(o, arm) {
		return ""
	}
	if b := boneAbove(o, arm); b != nil {
		return carrierGroup + b.Name
	}
	if slices.ContainsFunc(groupsOf(o, m), func(name string) bool {
		return slices.ContainsFunc(arm.Armature.Bones, func(b *blend.Bone) bool { return b.Name == name })
	}) {
		return carrierGroup
	}
	return ""
}

// uncarried returns m, the mesh of object c that a modifier reads for its shape alone, wherever c is, without the weights that have it follow the bone of armature arm that carries c.
func uncarried(c *blend.Object, m *blend.Mesh, arm *blend.Object) *blend.Mesh {
	if m == nil || arm == nil || deformedBy(c, arm) || boneAbove(c, arm) == nil {
		return m
	}
	g := slices.Index(m.VertexGroups, carrierGroup+boneAbove(c, arm).Name)
	out := *m
	out.Weights = make([][]blend.Weight, len(m.Weights))
	for v, ws := range m.Weights {
		out.Weights[v] = slices.DeleteFunc(slices.Clone(ws), func(w blend.Weight) bool { return w.Group == g })
	}
	return &out
}

// groupsOf names the vertex groups the weights of m, a mesh of object o, index.
func groupsOf(o *blend.Object, m *blend.Mesh) []string {
	if len(m.VertexGroups) > 0 {
		return m.VertexGroups
	}
	return o.VertexGroups
}

// deformedBy reports whether an Armature modifier of o deforms it by armature arm.
func deformedBy(o, arm *blend.Object) bool {
	return slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool {
		return md.Kind == "armature" && md.Viewport && md.Objects["object"] == arm
	})
}

// boneAbove returns the bone of armature arm that object c, or the nearest of its parents that is parented to a bone of arm, is parented to; nil for none.
func boneAbove(c, arm *blend.Object) *blend.Bone {
	for ; c != nil && c != arm; c = c.Parent {
		if c.Parent != arm || c.ParentBone == "" {
			continue
		}
		if i := slices.IndexFunc(arm.Armature.Bones, func(b *blend.Bone) bool { return b.Name == c.ParentBone }); i >= 0 {
			return arm.Armature.Bones[i]
		}
	}
	return nil
}

// weighedElsewhere reports whether a vertex of m, a mesh of object o, has a weight in a group named after a bone of armature arm other than b.
func weighedElsewhere(o *blend.Object, m *blend.Mesh, arm *blend.Object, b *blend.Bone) bool {
	names := groupsOf(o, m)
	other := make([]bool, len(names))
	for i, name := range names {
		other[i] = name != b.Name && slices.ContainsFunc(arm.Armature.Bones, func(x *blend.Bone) bool { return x.Name == name })
	}
	return slices.ContainsFunc(m.Weights, func(ws []blend.Weight) bool {
		return slices.ContainsFunc(ws, func(w blend.Weight) bool {
			return w.Group >= 0 && w.Group < len(other) && other[w.Group] && w.Weight > 0
		})
	})
}

// movesTwice says why the skin of armature arm moves what a modifier takes from object c, read with arm at rest, otherwise than Blender does: c or one of its parents has a constraint that follows a bone of arm, or arm both carries c by a bone and deforms it; "" when neither holds.
func (bi *blendImport) movesTwice(c, arm *blend.Object) string {
	if boneAbove(c, arm) != nil && deformedBy(c, arm) {
		return "which is parented to a bone of the armature and deformed by it as well; the skin moves what the modifier takes from it by its weights alone"
	}
	for ; c != nil && c != arm; c = c.Parent {
		for _, con := range bi.cons.Objects[c] {
			if !con.Off && con.Influence != 0 && slices.ContainsFunc(con.Targets, func(t blendconstraint.Target) bool { return t.Object == arm && t.Bone != "" }) {
				return fmt.Sprintf("whose constraint %q follows a bone of the armature; it is read where the posed bone puts it, and the skin may move what the modifier takes from it once more", con.Name)
			}
		}
	}
	return ""
}
