package sceneimport

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// simClipName names the clip that plays a .blend file's baked simulations.
const simClipName = "simulation"

// simAnim is a mesh object whose baked simulation moves its vertices: a morph target per cached frame, from first on in morph, keyed one at a time by the simulation clip.
type simAnim struct {
	o      *blend.Object
	morph  *ixMorph
	frames []int
	first  int
}

// simTargets gives im, the drawable of mesh object o made from the modifiers' mesh at the scene's frame (whose positions before material displacement are base), a morph target for each frame the baked caches of its Cloth and Soft Body modifiers hold, and for each frame of the scene's range when its modifier stack changes over time (timeVarying): the offsets to the mesh its modifiers make at that frame, positions and the normals of corners, one corner per vertex. It returns morph with the targets added at weight 0, a new morph when morph is nil, and records the object for simClip. An object whose mesh changes vertex count between frames, or whose targets would exceed maxMorphDeltas, is reported and keeps its one frame; a stack that turns out the same at every frame adds nothing.
func (bi *blendImport) simTargets(o *blend.Object, base [][3]float32, corners []int32, im *ixMesh, morph *ixMorph) *ixMorph {
	if bi.framed[o] {
		return morph
	}
	var frames []int
	var names []string
	cached := false
	for _, md := range o.Modifiers {
		if !md.Viewport || blendsim.Modifiers[md.Kind] == nil {
			continue
		}
		md.Scene = bi.at
		c, err := blendsim.ModifierCache(o, md)
		if err != nil {
			// The modifier's own evaluation reported it.
			continue
		}
		fs := c.Frames()
		if len(fs) < 2 {
			continue
		}
		names = append(names, md.Name)
		frames = append(frames, fs...)
		cached = true
		if c.Step > 1 {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the %s modifier %q caches every %d frames; the clip blends linearly between them", md.Kind, md.Name, c.Step))
		}
		if !c.Baked {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the %s modifier %q is not baked; the clip plays the frames it had simulated when the file was saved", md.Kind, md.Name))
		}
	}
	varying, placed := bi.timeVarying(o)
	if len(varying) > 0 {
		names = append(names, varying...)
		for f := bi.sc.FrameStart; f <= bi.sc.FrameEnd; f++ {
			frames = append(frames, f)
		}
	}
	if len(frames) == 0 {
		return morph
	}
	slices.Sort(frames)
	frames = slices.Compact(frames)
	per := len(im.points) * 2
	if deltas := len(frames) * (per + len(frames)); deltas > maxMorphDeltas {
		bi.bd.drop("simulation", o.Name, fmt.Sprintf("the baked simulation moves %d vertices over %d frames, more than the %d offsets and weights kiln turns into morph targets; the mesh keeps the scene's frame", len(base), len(frames), maxMorphDeltas))
		return morph
	}
	if cached && o.Anim != nil && len(o.Anim.Actions()) > 0 {
		bi.bd.drop("simulation", o.Name, "the object is animated, and its cache's world positions are taken into its space by its transform at the scene's frame")
	}
	targets := make([]ixTarget, 0, len(frames))
	moves := false
	for _, f := range frames {
		m := bi.timeMeshes[o][f]
		if m == nil {
			m = bi.meshAt(o, placed, float64(f))
		}
		if len(m.Positions) != len(base) {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the mesh has %d vertices at frame %d and %d at the scene's frame; the mesh keeps the scene's frame", len(m.Positions), f, len(base)))
			return morph
		}
		normals := bi.cornerNormals(m)
		t := ixTarget{pos: make([][3]float64, len(im.points)), nrm: make([][3]float64, len(im.points))}
		for i, v := range im.points {
			a, b := m.Positions[v], base[v]
			t.pos[i] = [3]float64{float64(a[0] - b[0]), float64(a[1] - b[1]), float64(a[2] - b[2])}
			if i < len(corners) && int(corners[i]) < len(normals) {
				n := roundNormal(normals[corners[i]])
				t.nrm[i] = [3]float64{float64(n[0]) - im.nrm[i][0], float64(n[1]) - im.nrm[i][1], float64(n[2]) - im.nrm[i][2]}
			}
			moves = moves || t.pos[i] != [3]float64{}
		}
		targets = append(targets, t)
	}
	if !cached && !moves {
		return morph
	}
	if morph == nil {
		morph = &ixMorph{}
	}
	first := len(morph.names)
	for i, f := range frames {
		im.targets = append(im.targets, targets[i])
		morph.names = append(morph.names, fmt.Sprintf("%s %d", names[0], f))
		morph.weights = append(morph.weights, 0)
	}
	bi.sims = append(bi.sims, simAnim{o: o, morph: morph, frames: frames, first: first})
	return morph
}

// timeModifiers are the kinds of modifier whose result can change with the frame by itself; a Geometry Nodes modifier's does when its tree reads the frame (blendgeo.UsesTime).
var timeModifiers = map[string]bool{"wave": true, "meshcache": true, "meshseqcache": true, "build": true}

// timeVarying returns the names of mesh object o's modifiers, on in the viewport and evaluated by kiln, whose result can change over the scene's frames: a kind that changes with the frame by itself (timeModifiers), one whose properties o's actions animate (animatedModifiers), and one that reads an object, such as a Hook's or a Lattice's, when that object or o is animated. It also returns the objects whose world transforms placeAt moves to each frame: o and the objects those modifiers read. What the bake leaves out is reported: a control object's constraints and the pose of a bone a modifier reads, both held as the file has them.
func (bi *blendImport) timeVarying(o *blend.Object) (names []string, placed []*blend.Object) {
	moving := map[*blend.Object]bool{}
	var animated func(c *blend.Object) bool
	animated = func(c *blend.Object) bool {
		if v, ok := moving[c]; ok {
			return v
		}
		moving[c] = false
		v := len(c.Anim.Actions()) > 0 || (c.Parent != nil && animated(c.Parent))
		moving[c] = v
		return v
	}
	props := animatedModifiers(o)
	for _, md := range o.Modifiers {
		if !md.Viewport || md.Kind == "armature" || blendModifiers[md.Kind] == nil || blendsim.Modifiers[md.Kind] != nil {
			continue
		}
		varies := timeModifiers[md.Kind] || len(props[md.Name]) > 0 || (md.Kind == "nodes" && blendgeo.UsesTime(md))
		for _, field := range slices.Sorted(maps.Keys(md.Objects)) {
			c := md.Objects[field]
			if c == nil || (!animated(c) && !animated(o)) {
				continue
			}
			varies = true
			if !slices.Contains(placed, c) {
				placed = append(placed, c)
			}
			if len(c.Value.List("constraints")) > 0 {
				bi.bd.drop("simulation", o.Name, fmt.Sprintf("the %s modifier %q reads %s, whose constraints its clip leaves out; it follows the object's actions alone", md.Kind, md.Name, c.Name))
			}
			if c.Armature != nil && md.Value.String("subtarget") != "" {
				bi.bd.drop("simulation", o.Name, fmt.Sprintf("the %s modifier %q follows a bone of %s, which its clip holds in the pose the file was saved in", md.Kind, md.Name, c.Name))
			}
		}
		if varies {
			names = append(names, md.Name)
		}
	}
	if len(placed) > 0 {
		placed = append(placed, o)
	}
	return names, placed
}

// placeAt moves the world transform of each object of objs to where its actions, and its parents', put it at frame, and returns what puts them back. What lies between an object and its parent, a parent bone or vertices, holds as the file has it.
func (bi *blendImport) placeAt(objs []*blend.Object, frame float64) func() {
	if len(objs) == 0 {
		return func() {}
	}
	saved := make([]blend.Mat4, len(objs))
	worlds := map[*blend.Object]blend.Mat4{}
	for i, o := range objs {
		saved[i] = o.World
	}
	at := make([]blend.Mat4, len(objs))
	for i, o := range objs {
		at[i] = worldAt(o, frame, worlds)
	}
	for i, o := range objs {
		o.World = at[i]
	}
	return func() {
		for i, o := range objs {
			o.World = saved[i]
		}
	}
}

// worldAt returns o's world transform at frame: its own transform as its actions set it there, under its parent's at frame, memoised in worlds.
func worldAt(o *blend.Object, frame float64, worlds map[*blend.Object]blend.Mat4) blend.Mat4 {
	if w, ok := worlds[o]; ok {
		return w
	}
	worlds[o] = o.World
	local := o.Local
	if len(o.Anim.Actions()) > 0 {
		t := o.Transform
		blend.SetTransforms(o.Blended(frame), &t, nil)
		local = o.ParentInverse.Mul(t.Matrix())
	}
	w := local
	if o.Parent != nil {
		pinv, ok1 := o.Parent.World.Inverse()
		linv, ok2 := o.Local.Inverse()
		if ok1 && ok2 {
			w = worldAt(o.Parent, frame, worlds).Mul(pinv.Mul(o.World).Mul(linv)).Mul(local)
		} else {
			w = o.World
		}
	}
	worlds[o] = w
	return w
}

// fluidAnim is a liquid domain whose cached meshes hang below its node, a child per cached frame and one for the domain's own mesh, which Blender shows at the frames the cache does not hold; the simulation clip shows one at a time.
type fluidAnim struct {
	frames  []int
	kids    []*ixNode
	outside *ixNode
}

// fluidNodes hangs the liquid meshes the cache of liquid domain o holds below its node n, a child named after the object and frame for each cached frame and one, "<object> domain", for the domain's own mesh, each scaled to nothing but the one Blender shows at the scene's frame, and records them for simClip. It returns false, leaving o to be drawn as any mesh, when o's last Fluid modifier is not a liquid domain whose mesh cache holds two frames or more, or when the meshes would hold more than maxMorphDeltas vertices, which is reported.
func (bi *blendImport) fluidNodes(o *blend.Object, n *ixNode) bool {
	var md blend.Modifier
	for _, m := range o.Modifiers {
		if m.Viewport && m.Kind == "fluid" {
			md = m
		}
	}
	if md.Kind == "" {
		return false
	}
	md.Scene = bi.at
	frames := blendsim.FluidFrames(md)
	if len(frames) < 2 {
		return false
	}
	// The scene's frame draws as any mesh, reporting what the modifiers leave out.
	posed, ok := bi.draw(o)
	if !ok {
		return false
	}
	shown := fluidShown(frames, bi.at.Frame)
	fa := fluidAnim{frames: frames}
	total := 0
	draw := func(frame float64, reuse bool) (ixDraw, bool) {
		d := posed
		if !reuse {
			at := *bi.at
			at.Frame = frame
			m := bi.modifiedAt(o, &at, false)
			if len(m.Positions) == 0 {
				return ixDraw{}, false
			}
			d = bi.meshDraw(o, m)
		}
		if total += len(d.mesh.pos); total > maxMorphDeltas {
			return ixDraw{}, false
		}
		return d, true
	}
	tooMany := fmt.Sprintf("the liquid's cached meshes hold more than the %d vertices kiln keeps; the domain keeps the scene's frame", maxMorphDeltas)
	node := func(name string, d ixDraw, visible bool) *ixNode {
		k := &ixNode{name: name, m: hiddenNode, draws: []ixDraw{d}}
		if visible {
			k.m = polymesh.Identity()
		}
		return k
	}
	for i, f := range frames {
		d, ok := draw(float64(f), i == shown)
		if !ok {
			bi.bd.drop("simulation", o.Name, tooMany)
			return false
		}
		fa.kids = append(fa.kids, node(fmt.Sprintf("%s %d", o.Name, f), d, i == shown))
	}
	d, ok := draw(float64(frames[0]-1), shown < 0)
	if !ok {
		bi.bd.drop("simulation", o.Name, tooMany)
		return false
	}
	fa.outside = node(o.Name+" domain", d, shown < 0)
	n.kids = append(n.kids, fa.kids...)
	n.kids = append(n.kids, fa.outside)
	bi.fluids = append(bi.fluids, fa)
	return true
}

// hiddenNode is the transform of a node scaled to nothing, which glTF draws nowhere.
var hiddenNode = polymesh.Mat4{15: 1}

// fluidShown returns the index in frames of the cached frame Blender shows at scene frame x, -1 when it shows the domain's own mesh.
func fluidShown(frames []int, x float64) int {
	i, ok := slices.BinarySearch(frames, int(math.Floor(x+1e-6)))
	if !ok {
		return -1
	}
	return i
}

// simWeights returns the weights of s's morph at scene frame x: its target for the cached frame at or before x weighs 1, blending linearly to the next cached frame's, the first target before its first cached frame and the last after its last.
func simWeights(s simAnim, x float64) []float64 {
	vs := slices.Clone(s.morph.weights)
	i, _ := slices.BinarySearchFunc(s.frames, x, func(f int, x float64) int { return cmp.Compare(float64(f), x) })
	switch {
	case i == len(s.frames):
		vs[s.first+i-1] = 1
	case i == 0 || float64(s.frames[i]) == x:
		vs[s.first+i] = 1
	default:
		t := (x - float64(s.frames[i-1])) / float64(s.frames[i]-s.frames[i-1])
		vs[s.first+i-1], vs[s.first+i] = 1-t, t
	}
	return vs
}

// simClip adds the clip "simulation", which plays the baked simulations simTargets, fluidNodes and readRigid found over the frames they cache together, each frame at its own time as an action's clip keys it. A point-cached object's morph weights are simWeights at each frame, the base mesh, the scene's frame, adding weight 1 minus the targets'. A liquid domain shows the child of the frame Blender shows and scales the others to nothing, switching just before the next frame, which a second key a thousandth of a frame before it holds. A rigid body's node takes the transform the cache gives it at each frame.
func (bi *blendImport) simClip() {
	rlo, rhi, rigid := bi.rigidFrames()
	if len(bi.sims) == 0 && len(bi.fluids) == 0 && !rigid {
		return
	}
	lo, hi := math.MaxInt, math.MinInt
	if rigid {
		lo, hi = rlo, rhi
	}
	for _, s := range bi.sims {
		lo, hi = min(lo, s.frames[0]), max(hi, s.frames[len(s.frames)-1])
	}
	for _, fa := range bi.fluids {
		lo, hi = min(lo, fa.frames[0]), max(hi, fa.frames[len(fa.frames)-1])
	}
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	var xs []float64
	for f := lo; f <= hi; f++ {
		xs = append(xs, float64(f))
		if len(bi.fluids) > 0 && f < hi {
			xs = append(xs, float64(f+1)-1e-3)
		}
	}
	zero := float64(min(lo, 0))
	c := ixClip{name: simClipName}
	for _, x := range xs {
		c.times = append(c.times, (x-zero)/fps)
	}
	for _, s := range bi.sims {
		w := ixWeights{morph: s.morph}
		for _, x := range xs {
			w.values = append(w.values, simWeights(s, x))
		}
		c.weights = append(c.weights, w)
	}
	for _, fa := range bi.fluids {
		chans := make([]ixChannel, len(fa.kids)+1)
		for i, k := range fa.kids {
			chans[i].node = k
		}
		chans[len(fa.kids)].node = fa.outside
		for _, x := range xs {
			shown := fluidShown(fa.frames, x)
			if shown < 0 {
				shown = len(fa.kids)
			}
			for i := range chans {
				m := hiddenNode
				if i == shown {
					m = polymesh.Identity()
				}
				chans[i].matrices = append(chans[i].matrices, m)
			}
		}
		c.channels = append(c.channels, chans...)
	}
	for _, ra := range bi.rigidAnims {
		ch := ixChannel{node: ra.n}
		for _, x := range xs {
			m, ok := bi.rigidAt(ra, x)
			if !ok {
				m = ra.n.m
			}
			ch.matrices = append(ch.matrices, m)
		}
		c.channels = append(c.channels, ch)
	}
	bi.ix.clips = append(bi.ix.clips, c)
}
