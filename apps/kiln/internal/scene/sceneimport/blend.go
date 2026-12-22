package sceneimport

import (
	"bytes"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IsBlend reports whether name is a Blender .blend file.
func IsBlend(name string) bool { return strings.EqualFold(path.Ext(name), ".blend") }

// blendModifiers evaluate Blender modifiers on an object's mesh in stack order, by blend.Modifier.Kind (the modifier's SDNA struct name without ModifierData, lower case: subsurf, mirror, array...), each given the mesh the modifiers before it made and returning the mesh it makes. A modifier on in the viewport whose kind has no entry is reported for its object and skipped, the mesh going on as it was; the armature modifier skins the mesh instead (blendImport.skin), and a geometry nodes modifier is reported as such. A follow-up that evaluates another modifier adds its entry here, with a test against Blender's evaluated mesh.
var blendModifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){}

// BlendOptions are how ReadBlend and ConvertBlend read a .blend file.
type BlendOptions struct {
	// Pose is the pose the model is left in: PoseRest (or empty), the objects and shape keys as Blender shows them at frame 0 and the armatures in rest pose, as Blender's glTF exporter writes them by default; or PoseCurrent, the objects, shape keys and bones as Blender shows them at the frame the file was saved on. Each ID's unmuted NLA strips and active action are evaluated at the frame.
	Pose string
}

// The poses BlendOptions.Pose takes.
const (
	PoseRest    = "rest"
	PoseCurrent = "current"
)

// ReadBlend reads a Blender .blend file into a built scene in glTF's frame, as Blender's glTF exporter turns it (Z up to Y up, metres): the active scene's objects with their hierarchy and transforms, each mesh triangulated with one part per material slot, its vertices split where Blender's corner normals, the render UV map or a colour attribute a material reads differ; Principled BSDF materials (blend.Material); armature modifiers as skins on the armature's bones in rest pose, with each vertex's four strongest deforming vertex groups; shape keys as morph targets at their values. Images are read from the file when packed, else from fsys relative to dir (the file's directory in fsys) as Blender's // paths are.
func ReadBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, error) {
	b, anims, rep, _, err := readBlend(data, fsys, dir, opts)
	return b, anims, rep, err
}

// readBlend is ReadBlend that also returns the bytes of each PNG or JPEG image it read, by texture name.
func readBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, map[string][]byte, error) {
	rep := Report{Format: "blend"}
	switch opts.Pose {
	case "", PoseRest, PoseCurrent:
	default:
		return nil, nil, rep, nil, fmt.Errorf("scene: pose %q is not %s or %s", opts.Pose, PoseRest, PoseCurrent)
	}
	if dir == "" || !fs.ValidPath(dir) {
		dir = "."
	}
	sc, err := blend.Read(data)
	if err != nil {
		return nil, nil, rep, nil, fmt.Errorf("scene: %w", err)
	}
	rep.Version = fmt.Sprintf("%d.%d", sc.Version/100, sc.Version%100)
	rep.Creator = "Blender " + rep.Version
	for _, w := range sc.Warnings {
		rep.Dropped = append(rep.Dropped, Drop{Kind: w.Kind, Target: w.Target, Detail: w.Detail})
	}
	bd := newBuilder(&rep)
	bi := &blendImport{
		sc: sc, bd: bd, ix: &ixScene{up: "z", unit: 1},
		tex:      &textures{fsys: fsys, dir: dir, cache: map[string]*scenemodel.Texture{}, sources: map[string][]byte{}, report: &rep, drop: bd.drop},
		mats:     map[*blend.Material]int{},
		nodes:    map[*blend.Object]*ixNode{},
		joints:   map[*blend.Object][]*ixNode{},
		morphs:   map[*blend.Object]*ixMorph{},
		oriented: map[*blend.Object]bool{},
		draws:    map[*blend.Object]ixDraw{},
		shown:    map[*blend.Object]blend.Transform{},
	}
	if err := bi.read(); err != nil {
		return nil, nil, rep, nil, err
	}
	// Blender's glTF exporter writes the scene as it is at frame 0, its armatures in rest pose; -pose current takes the frame the file was saved on, bones posed.
	frame := 0.0
	if opts.Pose == PoseCurrent {
		frame = sc.Frame
		rep.Pose, rep.Frame = PoseCurrent, &sc.Frame
	}
	bi.pose(frame, opts.Pose == PoseCurrent)
	bi.clips()
	rep.ActiveClips = bi.activeClips()
	b, anims, err := bd.build(bi.ix)
	return b, anims, rep, bi.tex.sources, err
}

// ConvertBlend converts a .blend file to a GLB, as ReadBlend reads it, with its PNG and JPEG images as they were in the file or beside it, as Blender's glTF exporter keeps them; images of other formats are written as PNG.
func ConvertBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) ([]byte, Report, error) {
	b, anims, rep, sources, err := readBlend(data, fsys, dir, opts)
	if err != nil {
		return nil, rep, err
	}
	// The scene's lights go into the GLB in glTF's units, as lightDoc converts them.
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{Animations: anims, Cameras: true, Lights: true}); err != nil {
		return nil, rep, fmt.Errorf("scene: write the .blend scene as GLB: %w", err)
	}
	glb, err := keepSourceImages(buf.Bytes(), sources)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: keep the .blend scene's images: %w", err)
	}
	return glb, rep, nil
}

type blendImport struct {
	sc     *blend.Scene
	bd     *builder
	ix     *ixScene
	tex    *textures
	mats   map[*blend.Material]int
	nodes  map[*blend.Object]*ixNode
	joints map[*blend.Object][]*ixNode
	// morphs holds each mesh object's morph targets, which its shape key actions key.
	morphs map[*blend.Object]*ixMorph
	// draws holds each mesh object's drawable, which the copies of a collection it is in share.
	draws map[*blend.Object]ixDraw
	// oriented holds the camera and light objects whose own node is turned to aim as glTF does.
	oriented map[*blend.Object]bool
	// shown holds each animated object's transform at the frame the scene is read at (blendImport.pose), which a clip's unkeyed channels keep.
	shown map[*blend.Object]blend.Transform
}

func (bi *blendImport) read() error {
	var boneParented []*blend.Object
	for _, o := range bi.sc.Objects {
		n := &ixNode{name: o.Name, m: o.Local}
		bi.nodes[o] = n
		parent := bi.nodes[o.Parent]
		if parent == nil {
			if o.Parent != nil {
				n.m = o.World
			}
			bi.ix.roots = append(bi.ix.roots, n)
			continue
		}
		if o.ParentBone != "" {
			// A bone-parented object hangs from its bone's joint, placed once the joints exist.
			boneParented = append(boneParented, o)
			continue
		}
		parent.kids = append(parent.kids, n)
	}
	for _, o := range bi.sc.Objects {
		if o.Armature != nil {
			bi.addJoints(o, bi.nodes[o])
		}
	}
	for _, o := range boneParented {
		// The joint is at the bone's head in rest pose, the object at its world place below it, so the bone's animation carries it.
		n, parent := bi.nodes[o], bi.nodes[o.Parent]
		j := -1
		if o.Parent.Armature != nil {
			j = slices.IndexFunc(o.Parent.Armature.Bones, func(b *blend.Bone) bool { return b.Name == o.ParentBone })
		}
		if j >= 0 && j < len(bi.joints[o.Parent]) {
			parent = bi.joints[o.Parent][j]
			if inv, ok := o.Parent.World.Mul(o.Parent.Armature.Bones[j].Rest).Mul(boneAxes).Inverse(); ok {
				n.m = inv.Mul(o.World)
			}
		} else if inv, ok := o.Parent.World.Inverse(); ok {
			n.m = inv.Mul(o.World)
		}
		parent.kids = append(parent.kids, n)
	}
	for _, o := range bi.sc.Objects {
		if o.Instance != nil {
			if err := bi.instance(o, bi.nodes[o], nil); err != nil {
				return err
			}
		}
	}
	for _, o := range bi.sc.Objects {
		if bi.lens(o, bi.nodes[o]) {
			bi.oriented[o] = true
		}
	}
	for _, o := range bi.sc.Objects {
		d, ok, err := bi.draw(o)
		if err != nil {
			return err
		}
		if ok {
			bi.nodes[o].draws = append(bi.nodes[o].draws, d)
		}
	}
	return nil
}

// instance adds the objects of the collection empty o instances below its node n, as Blender's glTF exporter does: each object the collection does not parent at its world transform moved by the collection's offset, the others below their parents, and the collections they instance in turn. busy holds the collections being added, so a collection that instances itself is reported instead of added without end. A copy draws its mesh unskinned and is not animated.
func (bi *blendImport) instance(o *blend.Object, n *ixNode, busy []*blend.Collection) error {
	c := o.Instance
	if slices.Contains(busy, c) {
		bi.bd.drop("collection_instance", o.Name, fmt.Sprintf("the collection %s instances itself; the copy inside itself is left out", c.Name))
		return nil
	}
	busy = append(busy, c)
	off := polymesh.Translate([3]float64{-c.Offset[0], -c.Offset[1], -c.Offset[2]})
	nodes := map[*blend.Object]*ixNode{}
	for _, io := range c.Objects {
		in := &ixNode{name: io.Name, m: off.Mul(io.World)}
		parent := n
		if pn := nodes[io.Parent]; pn != nil {
			parent = pn
			in.m = io.Local
			if io.ParentBone != "" {
				// The copy has no joints, so an object a bone parents hangs from the armature at its rest place.
				if inv, ok := io.Parent.World.Inverse(); ok {
					in.m = inv.Mul(io.World)
				}
			}
		}
		nodes[io] = in
		parent.kids = append(parent.kids, in)
		if io.Anim.Actions() != nil {
			bi.bd.drop("animation", io.Name, fmt.Sprintf("the copy of the object that %s instances is not animated", o.Name))
		}
		if io.Instance != nil {
			if err := bi.instance(io, in, busy); err != nil {
				return err
			}
		}
	}
	for _, io := range c.Objects {
		in := nodes[io]
		bi.lens(io, in)
		d, ok, err := bi.draw(io)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if d.skin != nil {
			d.skin = nil
			bi.bd.drop("skin", io.Name, fmt.Sprintf("the copy of the mesh that %s instances is left in its rest pose, unskinned", o.Name))
		}
		in.draws = append(in.draws, d)
	}
	return nil
}

// blendZUp turns Blender's Z-up frame into glTF's Y-up one, and blendYUp back.
var (
	blendZUp = axisChange("z")
	blendYUp = polymesh.Mat4{1, 0, 0, 0, 0, 0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1}
)

// lens puts camera or light object o's camera or light on its node n and turns n as Blender's glTF exporter does: Blender aims both down their local -Z with +Y up, which the change to Y up turns into -Y, so the node is turned by the axis change and the objects hanging from it turned back. An area light, which glTF has no light for, turns its node all the same. It reports whether it turned n, which the animation of o and its children must then turn too.
func (bi *blendImport) lens(o *blend.Object, n *ixNode) bool {
	switch {
	case o.Camera != nil:
		n.camera = bi.cameraDoc(o.Camera)
	case o.Light != nil:
		n.light = bi.lightDoc(o)
	default:
		return false
	}
	n.m = n.m.Mul(blendZUp)
	for _, k := range n.kids {
		k.m = blendYUp.Mul(k.m)
	}
	return true
}

// cameraDoc is c as Blender's glTF exporter writes it: the vertical field of view of the scene's render size and the clipping distances, or an orthographic camera's height.
func (bi *blendImport) cameraDoc(c *blend.Camera) *sceneformat.Camera3DDoc {
	f32 := func(v float64) *float32 { x := float32(v); return &x }
	doc := &sceneformat.Camera3DDoc{Near: f32(c.ClipStart), Far: f32(c.ClipEnd)}
	if bi.sc.Camera != nil && bi.sc.Camera.Camera == c {
		doc.Current = true
	}
	w, h := bi.sc.Width, bi.sc.Height
	if c.Ortho {
		doc.Projection = sceneformat.ProjectionOrthographic
		doc.OrthoHeight = f32(c.OrthoScale * h / max(w, h))
		return doc
	}
	doc.Projection = sceneformat.ProjectionPerspective
	doc.FOV = f32(c.YFov(w, h) * 180 / math.Pi)
	return doc
}

// lightDoc is o's light as Blender's glTF exporter writes it in its default standard lighting mode: a sun's strength as lux (W/m² × 683 lm/W), a point or spot light's watts as candela (W / 4π × 683 lm/W), both scaled by the exposure, and a spot's cone. Its colour is the light's linear colour as 8-bit sRGB, all a scene light holds, so it reaches the GLB within 0.005 of Blender's (https://github.com/nsgo-dev/nsgo-game/issues/4842). An area light, which glTF has no light for, is reported and left out.
func (bi *blendImport) lightDoc(o *blend.Object) *sceneformat.LightDoc {
	l := o.Light
	intensity := l.Energy * math.Exp2(l.Exposure)
	doc := &sceneformat.LightDoc{Color: linearHex(l.Color)}
	switch l.Type {
	case "sun":
		doc.Kind = sceneformat.LightDirectional
		intensity *= 683
	case "point":
		doc.Kind = sceneformat.LightPoint
		intensity = intensity / (4 * math.Pi) * 683
	case "spot":
		doc.Kind = sceneformat.LightSpot
		intensity = intensity / (4 * math.Pi) * 683
		outer := l.SpotSize / 2
		doc.OuterCone = new(float32)
		*doc.OuterCone = float32(outer * 180 / math.Pi)
		doc.InnerCone = float32((outer - outer*l.SpotBlend) * 180 / math.Pi)
	default:
		bi.bd.drop("light", o.Name, "an area light has no glTF light and is left out; export glTF from Blender to keep it as Blender approximates it")
		return nil
	}
	v := float32(intensity)
	doc.Intensity = &v
	return doc
}

// linearHex writes a linear colour as the sRGB CSS colour scene light colours take, rounded to 8 bits, as LightDoc holds no finer colour (https://github.com/nsgo-dev/nsgo-game/issues/4842).
func linearHex(c [3]float64) string {
	var b [3]uint8
	for i, v := range c {
		v = max(0, min(1, v))
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		b[i] = uint8(math.Round(v * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2])
}

// blendUse is one ID an action animates through one of its slots: an object's transform (its bones' too for an armature), or, with keys set, the shape keys of the object's mesh.
type blendUse struct {
	o    *blend.Object
	slot *blend.Slot
	keys bool
}

// clips makes a clip of each action the scene's objects and shape keys play, actively or in the NLA, as Blender's glTF exporter does in its Actions mode: named after the action, sampled at every whole frame of its range at the frame's own time, and keying every ID the action animates through the slot it is played with, so an action with an armature slot and a shape key slot is one clip of bones and morph weights. An armature's clip keys every bone, at its pose where the action leaves it alone.
func (bi *blendImport) clips() {
	byAction := map[*blend.Action][]blendUse{}
	var order []*blend.Action
	add := func(st blend.NLAStrip, u blendUse, idType string) {
		if st.Action == nil {
			return
		}
		if u.slot = st.Action.SlotFor(st.SlotHandle, idType); u.slot == nil {
			return
		}
		if _, ok := byAction[st.Action]; !ok {
			order = append(order, st.Action)
		}
		byAction[st.Action] = append(byAction[st.Action], u)
	}
	for _, o := range bi.sc.Objects {
		for _, st := range o.Anim.Actions() {
			add(st, blendUse{o: o}, "OB")
		}
		if o.Mesh != nil && bi.morphs[o] != nil {
			for _, st := range o.Mesh.KeyAnim.Actions() {
				add(st, blendUse{o: o, keys: true}, "KE")
			}
		}
	}
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	for _, a := range order {
		start, end := a.Range()
		c := ixClip{name: a.Name}
		// The exporter keys frame f at f / fps, not sliding the clip to start at zero; a range before frame 0 is slid to it.
		zero := min(start, 0)
		var frames []float64
		for f := start; f <= end+1e-6; f++ {
			frames = append(frames, f)
			c.times = append(c.times, (f-zero)/fps)
		}
		if len(frames) == 1 {
			frames = append(frames, start+1)
			c.times = append(c.times, (start+1-zero)/fps)
		}
		for _, u := range byAction[a] {
			ch := u.slot.Channels()
			for _, fc := range ch.Other {
				bi.bd.drop("animation", u.o.Name, fmt.Sprintf("the action %q animates %s[%d], which kiln does not import", a.Name, fc.Path, fc.Index))
			}
			if u.keys {
				bi.keyWeights(&c, u.o, ch, frames)
				continue
			}
			if len(ch.Object) > 0 {
				bi.objectChannel(&c, u.o, ch, frames)
			}
			if u.o.Armature != nil && (len(ch.Bones) > 0 || len(ch.Object) == 0) {
				bi.boneChannels(&c, u.o, ch, frames)
			}
		}
		bi.ix.clips = append(bi.ix.clips, c)
	}
}

// objectChannel keys o's node by its animated transform, under its parent inverse as Read places it.
func (bi *blendImport) objectChannel(c *ixClip, o *blend.Object, ch blend.Channels, frames []float64) {
	n := bi.nodes[o]
	if n == nil {
		return
	}
	if o.ParentBone != "" || (o.Parent != nil && bi.nodes[o.Parent] == nil) {
		bi.bd.drop("animation", o.Name, "the object's own animation is left out: it hangs from a bone or a parent that is not imported")
		return
	}
	out := ixChannel{node: n}
	base, ok := bi.shown[o]
	if !ok {
		base = o.Transform
	}
	for _, f := range frames {
		t := base
		blend.Apply(ch.Object, f, &t)
		out.matrices = append(out.matrices, bi.objectLocal(o, t))
	}
	c.channels = append(c.channels, out)
}

// objectLocal is o's node's matrix for o's own transform t: under its parent inverse, and turned as its node and its parent's are when they are a camera or light.
func (bi *blendImport) objectLocal(o *blend.Object, t blend.Transform) polymesh.Mat4 {
	m := t.Matrix()
	if o.Parent != nil {
		m = o.ParentInverse.Mul(m)
		if bi.oriented[o.Parent] {
			m = blendYUp.Mul(m)
		}
	}
	if bi.oriented[o] {
		m = m.Mul(blendZUp)
	}
	return m
}

// boneChannels keys every bone of armature object o: its rest transform relative to its parent bone times its pose basis, the action's curves set over the rest pose, as Blender's exporter resets every bone's basis before it plays an action, so a bone the action does not key stays in rest pose.
func (bi *blendImport) boneChannels(c *ixClip, o *blend.Object, ch blend.Channels, frames []float64) {
	joints := bi.joints[o]
	for j, b := range o.Armature.Bones {
		if j >= len(joints) {
			break
		}
		out := ixChannel{node: joints[j]}
		curves := ch.Bones[b.Name]
		// Resetting the basis matrix keeps the bone's rotation mode.
		base := restPose
		base.RotMode = bonePose(o, b).RotMode
		for _, f := range frames {
			t := base
			blend.Apply(curves, f, &t)
			out.matrices = append(out.matrices, boneLocal(b, t))
		}
		c.channels = append(c.channels, out)
	}
}

// bonePose is bone b's pose transform in armature object o, the one its actions animate from.
func bonePose(o *blend.Object, b *blend.Bone) blend.Transform {
	if t, ok := o.Pose[b.Name]; ok {
		return t
	}
	return restPose
}

// restPose is a bone's pose transform in rest pose.
var restPose = blend.Transform{Scale: [3]float64{1, 1, 1}, DScale: [3]float64{1, 1, 1}, Quat: [4]float64{1}, DQuat: [4]float64{1}}

// boneLocal is b's joint's matrix for its pose transform t: its rest transform relative to its parent bone times the pose, in the bone's own axes.
func boneLocal(b *blend.Bone, t blend.Transform) polymesh.Mat4 {
	rest := b.Rest
	if b.Parent != nil {
		if inv, ok := b.Parent.Rest.Mul(boneAxes).Inverse(); ok {
			rest = inv.Mul(b.Rest)
		}
	}
	return rest.Mul(t.Matrix()).Mul(boneAxes)
}

// activeClips lists the clips of the actions the scene's objects and shape keys play as their active action, each once, in object order.
func (bi *blendImport) activeClips() []ActiveClip {
	made := map[string]float64{}
	for _, c := range bi.ix.clips {
		if n := len(c.times); n > 0 {
			made[c.name] = c.times[n-1]
		}
	}
	var out []ActiveClip
	add := func(d *blend.AnimData) {
		if d == nil || d.Action == nil {
			return
		}
		dur, ok := made[d.Action.Name]
		if ok && !slices.ContainsFunc(out, func(c ActiveClip) bool { return c.Name == d.Action.Name }) {
			out = append(out, ActiveClip{Name: d.Action.Name, Duration: dur})
		}
	}
	for _, o := range bi.sc.Objects {
		add(o.Anim)
		if o.Mesh != nil && bi.morphs[o] != nil {
			add(o.Mesh.KeyAnim)
		}
	}
	return out
}

// pose leaves every object and shape key, and its bones when bones is set, as Blender shows them at a scene frame: each ID's layers (blend.AnimData.Layers) set over its own values bottom first, each layer replacing what it keys. A layer that adds, subtracts or multiplies, or plays at a partial influence, is set in full, which is reported.
func (bi *blendImport) pose(frame float64, bones bool) {
	type layer struct {
		ch    blend.Channels
		frame float64
	}
	layers := func(o *blend.Object, d *blend.AnimData, idType string) []layer {
		var out []layer
		for _, l := range d.Layers(frame) {
			s := l.Action.SlotFor(l.SlotHandle, idType)
			if s == nil {
				continue
			}
			// Replace and combine (0 and 4) give the action's own values over the rest pose.
			if (l.Blend != 0 && l.Blend != 4) || math.Abs(l.Influence-1) > 1e-6 {
				bi.bd.drop("pose", o.Name, fmt.Sprintf("the action %q blends in mode %d at influence %g; the scene at frame %g takes it in full", l.Action.Name, l.Blend, l.Influence, frame))
			}
			out = append(out, layer{s.Channels(), l.Frame})
		}
		return out
	}
	for _, o := range bi.sc.Objects {
		if n := bi.nodes[o]; n != nil && o.Anim != nil {
			ls := layers(o, o.Anim, "OB")
			t := o.Transform
			poses := map[string]blend.Transform{}
			for _, l := range ls {
				blend.Apply(l.ch.Object, l.frame, &t)
				if o.Armature == nil || !bones {
					continue
				}
				for _, b := range o.Armature.Bones {
					if cs := l.ch.Bones[b.Name]; cs != nil {
						p, ok := poses[b.Name]
						if !ok {
							p = bonePose(o, b)
						}
						blend.Apply(cs, l.frame, &p)
						poses[b.Name] = p
					}
				}
			}
			// An object hanging from a bone or from a parent left out keeps its place, as its clips do.
			if len(ls) > 0 && o.ParentBone == "" && (o.Parent == nil || bi.nodes[o.Parent] != nil) {
				n.m = bi.objectLocal(o, t)
				bi.shown[o] = t
			}
			if o.Armature != nil {
				for j, b := range o.Armature.Bones {
					if p, ok := poses[b.Name]; ok && j < len(bi.joints[o]) {
						bi.joints[o][j].m = boneLocal(b, p)
					}
				}
			}
		}
		morph := bi.morphs[o]
		if morph == nil || o.Mesh.KeyAnim == nil {
			continue
		}
		keys := o.Mesh.ShapeKeys[1:]
		for _, l := range layers(o, o.Mesh.KeyAnim, "KE") {
			for k, kb := range keys {
				if fc := l.ch.Keys[kb.Name]; fc != nil && !kb.Mute && k < len(morph.weights) {
					morph.weights[k] = fc.Eval(l.frame)
				}
			}
		}
	}
}

// keyWeights keys the morph weights of o's mesh by its shape keys' value curves, each key without one at its value.
func (bi *blendImport) keyWeights(c *ixClip, o *blend.Object, ch blend.Channels, frames []float64) {
	morph := bi.morphs[o]
	keys := o.Mesh.ShapeKeys[1:]
	w := ixWeights{morph: morph}
	for _, f := range frames {
		vs := slices.Clone(morph.weights)
		for i, k := range keys {
			if fc := ch.Keys[k.Name]; fc != nil && !k.Mute && i < len(vs) {
				vs[i] = fc.Eval(f)
			}
		}
		w.values = append(w.values, vs)
	}
	c.weights = append(c.weights, w)
}

// boneAxes turns a bone's rest frame, which Blender points along its local +Y, into its joint's frame in the file: the builder's change to Y up conjugates every node by the axis change, so a joint keeps the bone's own axes once it is turned back here, as Blender's glTF exporter keeps them.
var boneAxes = axisChange("z")

// addJoints adds a node per bone of armature object o below its node, each at its rest pose relative to its parent bone (or the armature), in the bone's own axes.
func (bi *blendImport) addJoints(o *blend.Object, n *ixNode) {
	byBone := map[*blend.Bone]*ixNode{}
	var out []*ixNode
	for _, b := range o.Armature.Bones {
		m := b.Rest.Mul(boneAxes)
		parent := n
		if b.Parent != nil {
			if pn := byBone[b.Parent]; pn != nil {
				parent = pn
				if inv, ok := b.Parent.Rest.Mul(boneAxes).Inverse(); ok {
					m = inv.Mul(m)
				}
			}
		}
		jn := &ixNode{name: b.Name, m: m}
		byBone[b] = jn
		parent.kids = append(parent.kids, jn)
		out = append(out, jn)
	}
	bi.joints[o] = out
}

// draw returns the drawable of mesh object o, made once however many nodes draw it, and false for an object without a mesh to draw.
func (bi *blendImport) draw(o *blend.Object) (ixDraw, bool, error) {
	if d, ok := bi.draws[o]; ok {
		return d, true, nil
	}
	if o.Mesh == nil || len(o.Mesh.Positions) == 0 {
		return ixDraw{}, false, nil
	}
	d, err := bi.meshObject(o)
	if err != nil {
		return ixDraw{}, false, err
	}
	bi.draws[o] = d
	return d, true, nil
}

// meshObject makes the drawable of mesh object o: its mesh after the modifiers kiln evaluates, split into vertices and grouped by material slot, with its skin and shape keys.
func (bi *blendImport) meshObject(o *blend.Object) (ixDraw, error) {
	m := o.Mesh
	topology := true
	for _, md := range o.Modifiers {
		if !md.Viewport {
			continue
		}
		switch md.Kind {
		case "armature":
			continue
		case "nodes":
			bi.bd.drop("geometry_nodes", o.Name, fmt.Sprintf("the geometry nodes modifier %q is not evaluated; the mesh is read without it; export glTF from Blender to keep it", md.Name))
			continue
		}
		eval := blendModifiers[md.Kind]
		if eval == nil {
			bi.bd.drop("modifier", o.Name, fmt.Sprintf("the %s modifier %q is not evaluated; the mesh is read without it; export glTF from Blender to keep it", md.Kind, md.Name))
			continue
		}
		out, err := eval(o, m, md)
		if err != nil {
			return ixDraw{}, fmt.Errorf("scene: object %s, %s modifier %q: %w", o.Name, md.Kind, md.Name, err)
		}
		if len(out.Positions) != len(m.Positions) {
			topology = false
		}
		m = out
	}
	normals := m.CornerNormals(bi.sc.Version)
	var uv [][2]float32
	if len(m.UVs) > 0 {
		uv = m.UVs[0].Data
	}
	slots := o.Materials
	// The colour attribute a material reads as its base colour, the render one when it names none.
	var col *blend.ColorAttribute
	colorMats := map[int]bool{}
	for _, mt := range slots {
		if mt == nil || !mt.VertexColor {
			continue
		}
		for i := range m.Colors {
			if c := &m.Colors[i]; mt.VertexColorName == "" || c.Name == mt.VertexColorName {
				if col == nil {
					col = c
				}
				break
			}
		}
	}
	type key struct {
		v   int32
		n   [3]float32
		uv  [2]float32
		col [4]float32
	}
	var w polymesh.Welder[key]
	nSlots := max(1, len(slots))
	groups := make([][]uint32, nSlots)
	pts := make([][3]float64, 0, 8)
	for f := range m.Faces() {
		a, b := m.Face(f)
		if b-a < 3 {
			continue
		}
		slot := 0
		if m.MaterialIndex != nil {
			slot = int(max(0, min(m.MaterialIndex[f], int32(nSlots-1))))
		}
		pts = pts[:0]
		for c := a; c < b; c++ {
			p := m.Positions[m.CornerVerts[c]]
			pts = append(pts, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		}
		for _, t := range polymesh.Triangulate(pts) {
			for _, k := range t {
				c := a + k
				// Blender's exporter splits vertices on normals rounded to four decimals and on its own flipped UVs, so the same corners share a vertex.
				kv := key{v: m.CornerVerts[c], n: roundNormal(normals[c])}
				if uv != nil {
					kv.uv = [2]float32{uv[c][0], 1 - uv[c][1]}
				}
				if col != nil {
					if col.Corner {
						kv.col = col.Data[c]
					} else {
						kv.col = col.Data[kv.v]
					}
				}
				groups[slot] = append(groups[slot], w.Vertex(kv))
			}
		}
	}
	im := &ixMesh{name: m.Name, groups: groups}
	for _, k := range w.Keys {
		p := m.Positions[k.v]
		im.pos = append(im.pos, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		im.nrm = append(im.nrm, [3]float64{float64(k.n[0]), float64(k.n[1]), float64(k.n[2])})
		if uv != nil {
			im.uv = append(im.uv, [2]float64{float64(k.uv[0]), 1 - float64(k.uv[1])})
		}
		if col != nil {
			im.col = append(im.col, [4]float64{float64(k.col[0]), float64(k.col[1]), float64(k.col[2]), float64(k.col[3])})
		}
		im.points = append(im.points, int(k.v))
	}
	d := ixDraw{mesh: im, colorMats: colorMats}
	for i := range nSlots {
		mi := -1
		if i < len(slots) && slots[i] != nil {
			mi = bi.material(slots[i])
			if slots[i].VertexColor && col != nil {
				colorMats[mi] = true
			}
		}
		d.mats = append(d.mats, mi)
	}
	if topology {
		d.morph = bi.shapeKeys(o, m, im)
		bi.morphs[o] = d.morph
		d.skin = bi.skin(o, m)
	} else if len(m.ShapeKeys) > 0 || o.Skeleton != nil {
		bi.bd.drop("modifier", o.Name, "a modifier kiln evaluated changed the vertices, so the shape keys and skin are left out")
	}
	return d, nil
}

// shapeKeys gives im the mesh's shape keys but the reference key as morph targets, each the offset from the key it is relative to, at its value (0 when muted).
func (bi *blendImport) shapeKeys(o *blend.Object, m *blend.Mesh, im *ixMesh) *ixMorph {
	if len(m.ShapeKeys) < 2 {
		return nil
	}
	morph := &ixMorph{}
	for _, k := range m.ShapeKeys[1:] {
		rel := m.ShapeKeys[0]
		if k.Relative >= 0 && k.Relative < len(m.ShapeKeys) {
			rel = m.ShapeKeys[k.Relative]
		}
		t := ixTarget{pos: make([][3]float64, len(im.points))}
		for i, v := range im.points {
			a, b := k.Positions[v], rel.Positions[v]
			t.pos[i] = [3]float64{float64(a[0] - b[0]), float64(a[1] - b[1]), float64(a[2] - b[2])}
		}
		im.targets = append(im.targets, t)
		morph.names = append(morph.names, k.Name)
		w := float64(k.Value)
		if k.Mute {
			w = 0
		}
		morph.weights = append(morph.weights, w)
	}
	return morph
}

// roundNormal rounds each component of n to four decimals in float32, as numpy's round does in Blender's glTF exporter (ROUNDING_DIGIT).
func roundNormal(n [3]float32) [3]float32 {
	for i, x := range n {
		n[i] = float32(math.RoundToEven(float64(x*10000))) / 10000
	}
	return n
}

// skin binds the mesh to the bones of the armature its armature modifier names: each deforming bone's vertex group weighs on the vertices, the inverse bind matrix taking world space to the bone's rest frame.
func (bi *blendImport) skin(o *blend.Object, m *blend.Mesh) *ixSkin {
	sk := o.Skeleton
	if sk == nil || sk.Armature == nil || bi.joints[sk] == nil {
		return nil
	}
	if m.Weights == nil {
		bi.bd.drop("skin", o.Name, "the armature modifier has no vertex groups to weigh the mesh by; the mesh follows its object")
		return nil
	}
	// As Blender's glTF exporter does, every mesh the armature deforms is written in world space, so they share one skin whose inverse bind matrices are the joints' inverse rest world matrices.
	world := o.World
	out := &ixSkin{name: sk.Name, joints: bi.joints[sk], bind: &world, key: sk}
	for _, b := range sk.Armature.Bones {
		bw := sk.World.Mul(b.Rest).Mul(boneAxes)
		inv, ok := bw.Inverse()
		if !ok {
			inv = polymesh.Identity()
		}
		out.ibm = append(out.ibm, inv)
	}
	group := make([]int, len(o.VertexGroups))
	for g, name := range o.VertexGroups {
		group[g] = -1
		for j, b := range sk.Armature.Bones {
			if b.Name == name && b.Deform {
				group[g] = j
				break
			}
		}
	}
	out.weights = make([][]ixInfluence, len(m.Positions))
	for v, ws := range m.Weights {
		for _, x := range ws {
			if x.Group >= 0 && x.Group < len(group) && group[x.Group] >= 0 && x.Weight > 0 {
				out.weights[v] = append(out.weights[v], ixInfluence{joint: group[x.Group], weight: float64(x.Weight)})
			}
		}
	}
	return out
}

// material returns the scene material index of m, converting it the first time.
func (bi *blendImport) material(m *blend.Material) int {
	if i, ok := bi.mats[m]; ok {
		return i
	}
	i := len(bi.ix.mats)
	bi.mats[m] = i
	bi.ix.mats = append(bi.ix.mats, bi.blendMaterial(m))
	return i
}

func (bi *blendImport) blendMaterial(m *blend.Material) scenemodel.Material {
	out := scenemodel.Material{Name: m.Name, NormalScale: 1, OcclusionStrength: 1, DoubleSided: m.DoubleSided}
	c := m.BaseColor
	out.BaseColor = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
	out.Metallic, out.Roughness = clamp32(m.Metallic), clamp32(m.Roughness)
	out.Emissive = math3d.Vec3{X: m.Emission[0], Y: m.Emission[1], Z: m.Emission[2]}
	out.BaseColorTexture = bi.texture(m.BaseColorMap, m.Name)
	out.EmissiveTexture = bi.texture(m.EmissionMap, m.Name)
	out.MetallicRoughnessTexture = bi.texture(m.MetallicRoughnessMap, m.Name)
	out.RoughnessTexture = bi.texture(m.RoughnessMap, m.Name)
	if out.NormalTexture = bi.texture(m.NormalMap, m.Name); out.NormalTexture != nil {
		out.NormalScale = m.NormalStrength
	}
	switch m.AlphaMode {
	case "blend":
		out.AlphaMode = render3d.AlphaBlend
	case "mask":
		out.AlphaMode, out.AlphaCutoff = render3d.AlphaMask, m.AlphaCutoff
	}
	return out
}

func clamp32(v float32) float32 { return float32(clamp01(float64(v))) }

// texture loads the image of a texture node, packed in the file or beside it, with its sampling.
func (bi *blendImport) texture(ref *blend.TextureRef, user string) *scenemodel.Texture {
	if ref == nil {
		return nil
	}
	img := ref.Image
	var tex *scenemodel.Texture
	key := "blend-image:" + img.Name
	if cached, ok := bi.tex.cache[key]; ok {
		tex = cached
	} else if img.Packed != nil {
		bi.tex.cache[key] = nil
		tex = bi.tex.decode(key, img.Name, img.Packed, user)
	} else {
		file := strings.ReplaceAll(img.Path, "\\", "/")
		if rel, ok := strings.CutPrefix(file, "//"); ok {
			file = path.Join(bi.tex.dir, rel)
		}
		tex = bi.tex.load(file, user)
		bi.tex.cache[key] = tex
	}
	if tex == nil {
		return nil
	}
	s := render3d.SamplerLinearRepeat()
	switch {
	case ref.Closest && (ref.Extension == "extend" || ref.Extension == "clip"):
		s = render3d.SamplerNearestClamp()
	case ref.Closest:
		s = render3d.SamplerNearestRepeat()
	case ref.Extension == "extend" || ref.Extension == "clip":
		s = render3d.SamplerLinearClamp()
	case ref.Extension == "mirror":
		s = render3d.SamplerLinearMirror()
	}
	if s != tex.Sampler {
		cp := *tex
		cp.Sampler = s
		return &cp
	}
	return tex
}
