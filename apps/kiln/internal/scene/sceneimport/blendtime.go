package sceneimport

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendconstraint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// modifierPath splits path, the path of a property of one of an object's modifiers such as modifiers["Wave"].height, or of an input of a Geometry Nodes modifier, modifiers["GeometryNodes"].properties.inputs.Socket_2.value as Blender 5.2 keys it or modifiers["GeometryNodes"]["Socket_2"] as earlier versions did, into the modifier's name and the property's, ["Socket_2"] for an input (nodeInput).
func modifierPath(path string) (name, prop string, ok bool) {
	rest, ok := strings.CutPrefix(path, `modifiers["`)
	if !ok {
		return "", "", false
	}
	if name, in, ok := strings.Cut(rest, `"]["`); ok && !strings.Contains(name, `"]`) {
		in, ok = strings.CutSuffix(in, `"]`)
		return name, `["` + in + `"]`, ok && in != "" && !strings.ContainsAny(in, `"[]`)
	}
	name, prop, ok = strings.Cut(rest, `"].`)
	if in, ok := strings.CutPrefix(prop, "properties.inputs."); ok {
		in, ok = strings.CutSuffix(in, ".value")
		return name, `["` + in + `"]`, ok && in != "" && !strings.ContainsAny(in, `."[]`)
	}
	return name, prop, ok && prop != "" && !strings.ContainsAny(prop, ".[")
}

// nodeInput returns the identifier of the Geometry Nodes input that prop, one modifierPath gives, names, such as Socket_2 for ["Socket_2"], and false for a property of the modifier's own.
func nodeInput(prop string) (string, bool) {
	in, ok := strings.CutPrefix(prop, `["`)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(in, `"]`)
}

// followsInput reports whether prop, one modifierPath gives, names an input of Geometry Nodes modifier md that its settings hold, which an action or driver sets at each frame as Blender's depsgraph does (blend.Modifier.Inputs).
func followsInput(md blend.Modifier, prop string) bool {
	in, ok := nodeInput(prop)
	return ok && md.Kind == "nodes" && gn.HasInput(md, in)
}

// isModifierPath reports whether path is a property of one of an object's modifiers (modifierPath).
func isModifierPath(path string) bool {
	_, _, ok := modifierPath(path)
	return ok
}

// modifierBit is where one boolean or enum property of a modifier, or one element of a boolean array, is saved: the bits mask covers of the integer field, which hold values[v] for the property's value v.
type modifierBit struct {
	field   string
	mask    uint64
	boolean bool
	values  map[int64]uint64
}

// modifierField returns the DNA field of a modifier of the kind that the property prop, by its Python name, is saved in, by modifierFields or modifierBits, or "" for one neither names.
func modifierField(kind, prop string) string {
	if f := modifierFields[kind][prop]; f != "" {
		return f
	}
	if b := modifierBits[kind][prop]; len(b) > 0 {
		return b[0].field
	}
	return ""
}

// withProperty returns md's settings with element i of its property prop, by its Python name, set to x, as an action or driver sets it at a frame, which Blender truncates toward zero for an integer, boolean or enum property: a number in the field modifierFields names, or the bits modifierBits gives for a boolean, on when x is 1 or more, or for the enum item whose value x truncates to. A value no enum item has keeps the saved one.
func withProperty(md *blend.Modifier, prop string, i int, x float64) blend.Value {
	if field := modifierFields[md.Kind][prop]; field != "" {
		return md.Value.WithNumber(field, i, x)
	}
	bits := modifierBits[md.Kind][prop]
	if i < 0 || i >= len(bits) {
		return md.Value
	}
	b, v := bits[i], int64(math.Trunc(x))
	if b.boolean {
		v = min(max(v, 0), 1)
	}
	set, ok := b.values[v]
	if !ok {
		return md.Value
	}
	return md.Value.WithBits(b.field, b.mask, set)
}

// showProp returns the property that turns md on and off where the scene is evaluated, show_viewport, or show_render when it is read as Blender renders it (blend.Modifier.Viewport), which Blender's depsgraph follows when it is animated as it follows the modifier's own properties.
func showProp(md blend.Modifier) string {
	if md.ForRender() {
		return "show_render"
	}
	return "show_viewport"
}

// toggles reports whether path, one of the paths animatedModifiers gives for md, turns md on and off (showProp).
func toggles(md blend.Modifier, path string) bool {
	_, prop, ok := modifierPath(path)
	return ok && prop == showProp(md)
}

// animatedModifiers returns, by modifier name, the paths of the properties of o's modifiers that the actions o plays animate or its drivers set and whose fields modifierFields or modifierBits name (modifierField), of the property that turns a modifier on and off (showProp), and of the Geometry Nodes inputs its settings hold (followsInput).
func animatedModifiers(o *blend.Object) map[string][]string {
	var out map[string][]string
	note := func(c *blend.FCurve) {
		name, prop, ok := modifierPath(c.Path)
		if !ok {
			return
		}
		for _, md := range o.Modifiers {
			if md.Name == name && (prop == showProp(md) || modifierField(md.Kind, prop) != "" || followsInput(md, prop)) && !slices.Contains(out[name], c.Path) {
				if out == nil {
					out = map[string][]string{}
				}
				out[name] = append(out[name], c.Path)
			}
		}
	}
	for _, st := range o.Anim.Actions() {
		if s := st.Action.SlotFor(st.SlotHandle, "OB"); s != nil {
			for _, c := range s.Curves {
				note(c)
			}
		}
	}
	if o.Anim != nil {
		for _, c := range o.Anim.Drivers {
			note(c)
		}
	}
	return out
}

// animateModifiers sets the properties of o's modifiers that its actions animate or its drivers set, as st evaluates them at its frame, and whose fields modifierFields or modifierBits name, or which are inputs of a Geometry Nodes modifier (blend.Modifier.Inputs), to their values there (withProperty), a driver's over an action's, and returns what puts the saved values back. Those modifiers record the fields their evaluation reads in bi.modReads (bakesProperty).
func (bi *blendImport) animateModifiers(o *blend.Object, st *blend.State) func() {
	animated := animatedModifiers(o)
	if animated == nil {
		return func() {}
	}
	saved := slices.Clone(o.Modifiers)
	for i := range o.Modifiers {
		o.Modifiers[i].Inputs = maps.Clone(o.Modifiers[i].Inputs)
	}
	if bi.modReads[o] == nil {
		bi.modReads[o] = map[string]map[string]bool{}
	}
	vals := o.Blended(st.Frame)
	if os := st.Objects[o]; os != nil {
		maps.Copy(vals, os.Modifiers)
	}
	for ch, v := range vals {
		name, prop, ok := modifierPath(ch.Path)
		if !ok {
			continue
		}
		for i := range o.Modifiers {
			md := &o.Modifiers[i]
			switch {
			case md.Name != name:
			case prop == showProp(*md):
				md.Viewport = v >= 1
			case followsInput(*md, prop):
				in, _ := nodeInput(prop)
				if md.Inputs == nil {
					md.Inputs = map[blend.Channel]float64{}
				}
				md.Inputs[blend.Channel{Path: in, Index: ch.Index}] = v
			default:
				md.Value = withProperty(md, prop, ch.Index, v)
			}
		}
	}
	for i := range o.Modifiers {
		md := &o.Modifiers[i]
		if animated[md.Name] == nil {
			continue
		}
		reads := bi.modReads[o][md.Name]
		if reads == nil {
			reads = map[string]bool{}
			bi.modReads[o][md.Name] = reads
		}
		md.Value = md.Value.Recording(reads)
	}
	return func() {
		for i := range o.Modifiers {
			o.Modifiers[i].Value, o.Modifiers[i].Viewport, o.Modifiers[i].Inputs = saved[i].Value, saved[i].Viewport, saved[i].Inputs
		}
	}
}

// solvedFrame is the scene evaluated at one frame: its animation and drivers, and from them every object's world matrix and every armature's pose matrices with parents and constraints applied.
type solvedFrame struct {
	st   *blend.State
	pose *blendconstraint.Pose
}

// maxSolved is how many frames solvedAt keeps.
const maxSolved = 1 << 13

// solvedAt returns the scene evaluated at frame, memoised: its animation and drivers (blend.Scene.Evaluate), then its parents and constraints (blendconstraint.Stacks.Solve).
func (bi *blendImport) solvedAt(frame float64) solvedFrame {
	f := int(frame)
	if s, ok := bi.solved[f]; ok {
		return s
	}
	if bi.cons == nil {
		bi.cons = blendconstraint.Read(bi.sc)
	}
	st := bi.sc.Evaluate(frame)
	s := solvedFrame{st: st, pose: bi.cons.Solve(st)}
	// The oldest frames are of no use to an object whose range is longer than this, and each holds a matrix for every object and bone.
	if bi.solved == nil || len(bi.solved) >= maxSolved {
		bi.solved = map[int]solvedFrame{}
	}
	bi.solved[f] = s
	return s
}

// bakesProperty reports whether path is a property of one of o's modifiers that o's baked meshes, or those of an object that reads o as its modifiers make it (sources), follow over time, in morph targets or in a child per frame, rather than one its clips leave out: modifierFields or modifierBits names its field, and the modifier's evaluation read it while baking (animateModifiers).
func (bi *blendImport) bakesProperty(o *blend.Object, path string) bool {
	name, prop, ok := modifierPath(path)
	if !ok {
		return false
	}
	follows := func(c *blend.Object) bool { return c == o || slices.Contains(bi.sources(c), o) }
	baked := slices.ContainsFunc(bi.sims, func(s simAnim) bool { return follows(s.o) })
	for c := range bi.framed {
		baked = baked || follows(c)
	}
	if !baked {
		return false
	}
	return slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool {
		if prop == showProp(md) {
			return md.Name == name && bakedKind(md)
		}
		if _, ok := nodeInput(prop); ok {
			return md.Name == name && followsInput(md, prop)
		}
		field := modifierField(md.Kind, prop)
		return md.Name == name && field != "" && bi.modReads[o][name][field]
	})
}

// reportModifierDrivers reports each driver on a property of an object's modifier that the baked meshes do not follow (bakesProperty), which keeps its saved value.
func (bi *blendImport) reportModifierDrivers() {
	for _, o := range bi.sc.Objects {
		if o.Anim == nil {
			continue
		}
		for _, c := range o.Anim.Drivers {
			if isModifierPath(c.Path) && !bi.bakesProperty(o, c.Path) {
				bi.bd.drop("driver", o.Name, fmt.Sprintf("the driven modifier property %s[%d] is not baked; it keeps its saved value", c.Path, c.Index))
			}
		}
	}
}

// meshAt returns mesh object o's mesh as its modifiers make it at frame: the objects of placed where the scene's animation, drivers, parents and constraints put them there, armatures posed (placeAt), and the modifier properties and mesh data the actions of o and those objects animate and their drivers set at their values there (animateModifiers, animateMesh). A modifier it cannot evaluate there is reported, as one at the posed frame is (reportFailures).
func (bi *blendImport) meshAt(o *blend.Object, placed []*blend.Object, frame float64) *blend.Mesh {
	return bi.meshThen(o, placed, frame, reportFailures)
}

// meshThen is meshAt that reports what report says.
func (bi *blendImport) meshThen(o *blend.Object, placed []*blend.Object, frame float64, report stackReport) *blend.Mesh {
	defer func(keep bool) { bi.keep = keep }(bi.keep)
	bi.keep = true
	at := *bi.at
	at.Frame = frame
	s := bi.solvedAt(frame)
	unplace := placeAt(placed, s.pose)
	defer unplace()
	defer bi.animateModifiers(o, s.st)()
	defer bi.animateMesh(o, s.st)()
	for _, c := range placed {
		if c != o {
			defer bi.animateModifiers(c, s.st)()
			defer bi.animateMesh(c, s.st)()
		}
	}
	return bi.sound(o, bi.modifiedAt(o, &at, report), frame, report)
}

// animateMesh gives object o its mesh as its data's actions and drivers make it at st's frame (meshValues) and returns the function that gives back the one it had. That one may be of another frame (stepTo), whose values st's replace, as they are of the same channels at every frame.
func (bi *blendImport) animateMesh(o *blend.Object, st *blend.State) func() {
	had := o.Mesh
	if vals := bi.meshValues(o, st); len(vals) > 0 {
		o.Mesh, _ = had.Animated(vals)
	}
	return func() { o.Mesh = had }
}

// meshValues returns the values the actions and drivers of mesh object o's data give its mesh's own properties at st's frame, by channel, the drivers' last as Blender evaluates them; a driver kiln cannot evaluate is reported and leaves its property to the actions or its saved value.
func (bi *blendImport) meshValues(o *blend.Object, st *blend.State) map[blend.Channel]float64 {
	vals := o.MeshBlended(st.Frame)
	if o.Mesh == nil || o.DataAnim == nil {
		return vals
	}
	for _, c := range o.DataAnim.Drivers {
		v, err := st.DriverValue(c)
		if err != nil {
			bi.bd.drop("driver", o.Name, fmt.Sprintf("the driver of the mesh's %s[%d] is not evaluated: %v", c.Path, c.Index, err))
			continue
		}
		if vals == nil {
			vals = map[blend.Channel]float64{}
		}
		vals[blend.Channel{Path: c.Path, Index: c.Index}] = v
	}
	return vals
}

// meshAnimated reports whether the actions or drivers of mesh object o's data animate the mesh's own properties (blend.Mesh.Animated), whose stack then changes over time.
func meshAnimated(o *blend.Object) bool {
	if o.Mesh == nil || o.Type != "mesh" || o.DataAnim == nil {
		return false
	}
	return len(o.DataAnim.Drivers) > 0 || slices.ContainsFunc(o.DataAnim.Actions(), func(st blend.NLAStrip) bool {
		s := st.Action.SlotFor(st.SlotHandle, "ME")
		return s != nil && len(s.Curves) > 0
	})
}

// reportDataAnim reports the animation of the scene's objects' data that kiln does not follow, each property keeping its saved value: of a mesh, the properties its actions key or its drivers set that blend.Mesh.Animated leaves out; of a curve, every property but its path time (eval_time), which Follow Path reads, and its drivers; of an armature, a driver on its Pose Position or Rest Position switch (pose_position), whose keys blend.Object.RestPositionAt follows, its other properties only drawing it in the viewport.
func (bi *blendImport) reportDataAnim() {
	for _, o := range bi.sc.Objects {
		if o.DataAnim == nil || bi.nodes[o] == nil {
			continue
		}
		id := map[string]string{"mesh": "ME", "curve": "CU", "armature": "AR"}[o.Type]
		for _, st := range o.DataAnim.Actions() {
			s := st.Action.SlotFor(st.SlotHandle, id)
			if s == nil {
				continue
			}
			for _, p := range unfollowedData(o, s.Curves) {
				bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates the %s data's %s, which kiln does not import; it keeps its saved value", st.Action.Name, o.Type, p))
			}
		}
		for _, p := range unfollowedData(o, o.DataAnim.Drivers) {
			bi.bd.drop("driver", o.Name, fmt.Sprintf("the %s data's driven %s is not imported; it keeps its saved value", o.Type, p))
		}
	}
}

// unfollowedData returns the paths of the curves cs of object o's data that kiln does not follow (reportDataAnim), each once.
func unfollowedData(o *blend.Object, cs []*blend.FCurve) []string {
	var left []string
	// A curve object's mesh is made from the curve, so its data's curves are the curve's.
	if o.Mesh != nil && o.Type == "mesh" {
		vals := map[blend.Channel]float64{}
		for _, c := range cs {
			vals[blend.Channel{Path: c.Path, Index: c.Index}] = 0
		}
		_, left = o.Mesh.Animated(vals)
		return left
	}
	for _, c := range cs {
		if (o.Type == "curve" && (c.Path != "eval_time" || c.Driver != nil) || o.Type == "armature" && c.Path == "pose_position" && c.Driver != nil) && !slices.Contains(left, c.Path) {
			left = append(left, c.Path)
		}
	}
	return left
}

// maxFrameNodes is how many frames of a mesh that changes its vertex count kiln keeps, each as a node: over 45 minutes at 24 frames a second.
const maxFrameNodes = 1 << 16

// movers are the kinds of modifier that move vertices and neither add nor remove any.
var movers = map[string]bool{"cast": true, "correctivesmooth": true, "curve": true, "displace": true, "hook": true, "laplaciandeform": true, "laplaciansmooth": true, "lattice": true, "meshcache": true, "meshdeform": true, "shrinkwrap": true, "simpledeform": true, "smooth": true, "surfacedeform": true, "warp": true, "wave": true}

// onlyMoves reports whether every modifier kiln evaluates in o's stack is one of movers.
func onlyMoves(o *blend.Object) bool {
	return len(o.Outlines) == 0 && !slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return bakedKind(md) && !movers[md.Kind] })
}

// usedVertices is the number of vertices m's faces use.
func usedVertices(m *blend.Mesh) int {
	used := make([]bool, len(m.Positions))
	n := 0
	for _, v := range m.CornerVerts {
		if !used[v] {
			used[v] = true
			n++
		}
	}
	return n
}

// frameNodes hangs below n, the node of mesh object o whose modifier stack changes over time (timeVarying) and makes meshes of different vertex counts over the scene's frame range, as a Build modifier does, a child named after the object and frame for each frame of the range and one, "<object> posed", for the mesh at the frame the scene is posed at, each scaled to nothing but the one the posed frame shows, and records them for simClip, which shows each frame's child in turn as it does a liquid's (fluidAnim). It returns false, leaving o to be drawn as any mesh, when its stack does not change or keeps its vertex count, and when the meshes would hold more than maxMorphDeltas vertices or change without having a face at any frame, which are reported.
func (bi *blendImport) frameNodes(o *blend.Object, n *ixNode) bool {
	if o.Mesh == nil || o.Curves != nil || bi.framed[o] {
		return false
	}
	varying, placed := bi.timeVarying(o)
	if len(varying) == 0 {
		return false
	}
	count := max(bi.sc.FrameEnd-bi.sc.FrameStart+1, 0)
	left := func(why string) bool {
		bi.bd.drop("simulation", o.Name, fmt.Sprintf("the mesh changes with %q over the scene's %d frames, %s", varying[0], count, why))
		bi.tooLong[o] = true
		return false
	}
	tooLong := func(why string) bool { return left(why + "; the mesh keeps the posed frame") }
	posed := bi.posedMesh(o, reportFailures)
	// Morph targets take a weight per frame at each frame and the offsets of each drawn vertex, and a stack that only moves vertices gets nothing else.
	morphs := count*(2*usedVertices(posed)+count) <= maxMorphDeltas
	if !morphs && count > maxFrameNodes {
		return tooLong(fmt.Sprintf("more than the %d kiln keeps a mesh for", maxFrameNodes))
	}
	if !morphs && onlyMoves(o) {
		return tooLong(fmt.Sprintf("which take more than the %d offsets and weights kiln turns into morph targets", maxMorphDeltas))
	}
	var frames []int
	var meshes []*blend.Mesh
	reshaped, held := false, 0
	faces, moves := posed.Faces() > 0, false
	for f := bi.sc.FrameStart; f <= bi.sc.FrameEnd; f++ {
		m := bi.meshAt(o, placed, float64(f))
		if held += len(m.Positions); held > maxMorphDeltas && !morphs {
			return tooLong(fmt.Sprintf("whose meshes hold more than the %d vertices kiln keeps", maxMorphDeltas))
		}
		frames, meshes = append(frames, f), append(meshes, m)
		reshaped = reshaped || len(m.Positions) != len(posed.Positions) || len(m.FaceOffsets) != len(posed.FaceOffsets)
		faces, moves = faces || m.Faces() > 0, moves || !slices.Equal(m.Positions, posed.Positions)
	}
	if o.Type == "mesh" && !faces && moves {
		// Blender's exporter writes no loose edges or vertices either, unless it is told to, so there is nothing to give targets or a node per frame.
		return left("but it has no faces, and kiln leaves out loose edges and vertices")
	}
	if !reshaped {
		// simTargets bakes the same meshes into morph targets.
		bi.timeMeshes[o] = map[int]*blend.Mesh{}
		for i, f := range frames {
			bi.timeMeshes[o][f] = meshes[i]
		}
		return false
	}
	// The frames are drawn once each, without the morph targets a stack that keeps its vertex count would get.
	bi.framed[o] = true
	total := 0
	draw := func(m *blend.Mesh) (ixDraw, bool, bool) {
		if len(m.Positions) == 0 {
			return ixDraw{}, false, true
		}
		if total += len(m.Positions); total > maxMorphDeltas {
			return ixDraw{}, false, false
		}
		return bi.meshDraw(o, m), true, true
	}
	shown := fluidShown(frames, bi.at.Frame)
	node := func(name string, d ixDraw, drawn, visible bool) *ixNode {
		k := &ixNode{name: name, m: hiddenNode}
		if drawn {
			k.draws = []ixDraw{d}
		}
		if visible {
			k.m = polymesh.Identity()
		}
		return k
	}
	tooMany := fmt.Sprintf("the meshes the stack makes over the scene's frames as %q changes hold more than the %d vertices kiln keeps; the mesh keeps the posed frame", varying[0], maxMorphDeltas)
	fa := fluidAnim{frames: frames}
	for i, f := range frames {
		d, drawn, ok := draw(meshes[i])
		if !ok {
			bi.bd.drop("simulation", o.Name, tooMany)
			return false
		}
		fa.kids = append(fa.kids, node(fmt.Sprintf("%s %d", o.Name, f), d, drawn, i == shown))
	}
	d, drawn, ok := draw(posed)
	if !ok {
		bi.bd.drop("simulation", o.Name, tooMany)
		return false
	}
	fa.outside = node(o.Name+" posed", d, drawn, shown < 0)
	n.kids = append(n.kids, fa.kids...)
	n.kids = append(n.kids, fa.outside)
	bi.fluids = append(bi.fluids, fa)
	return true
}
