package sceneimport

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendconstraint"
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

// simTargets gives im, the drawable of mesh object o made from the modifiers' mesh at the scene's frame (whose positions before material displacement are base), a morph target for each frame the baked caches of its Cloth and Soft Body modifiers hold, and for each frame of the scene's range when its modifier stack changes over time (timeVarying): the offsets to the mesh its modifiers make at that frame, of positions and the normals of corners, one corner per vertex, and of the UV maps and colour dc picks (drawnCorners) where they change from drawn, those of the scene's frame. It returns morph with the targets added at weight 0, a new morph when morph is nil, and records the object for simClip. An object whose mesh changes vertex count between frames, or whose targets would exceed maxMorphDeltas, is reported and keeps its one frame; a stack that turns out the same at every frame adds nothing.
func (bi *blendImport) simTargets(o *blend.Object, base [][3]float32, corners []int32, im *ixMesh, dc drawnCorners, drawn drawnMesh, morph *ixMorph) *ixMorph {
	// A mesh baked in its posed shape (bakeArmatures) stays there.
	if bi.framed[o] || bi.tooLong[o] || bi.unskinned[o] {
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
		bi.reportDamaged(o.Name, fmt.Sprintf("the %s modifier %q", md.Kind, md.Name), c.Damaged())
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
	moves, unheld := false, false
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
		if at := dc.of(m); len(corners) == len(im.points) && at.matches(drawn) {
			t.uv, t.col = at.offsets(drawn, corners)
			if !unheld && !at.finite() {
				unheld = true
				bi.bd.drop("attribute", o.Name, fmt.Sprintf("UV maps or colours of the mesh hold values that are infinite or not a number from frame %d; they are written as 0", f))
			}
		}
		targets = append(targets, t)
	}
	// The UV maps and the colour take offsets in the targets of the frames they change at, which count toward maxMorphDeltas.
	changed := func(t ixTarget) bool {
		return t.col != nil || slices.ContainsFunc(t.uv, func(u [][2]float64) bool { return u != nil })
	}
	varies := slices.ContainsFunc(targets, changed)
	if varies {
		for k := range drawn.uvs {
			if slices.ContainsFunc(targets, func(t ixTarget) bool { return k < len(t.uv) && t.uv[k] != nil }) {
				per += len(im.points)
			}
		}
		if slices.ContainsFunc(targets, func(t ixTarget) bool { return t.col != nil }) {
			per += len(im.points)
		}
		if deltas := len(frames) * (per + len(frames)); deltas > maxMorphDeltas {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the UV maps and colours the mesh changes over %d frames would take more than the %d offsets and weights kiln turns into morph targets; they keep the scene's frame", len(frames), maxMorphDeltas))
			for i := range targets {
				targets[i].uv, targets[i].col = nil, nil
			}
			varies = false
		}
	}
	if !cached && !moves && !varies {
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

// reportDamaged reports the frames of what's cache on target that cannot be read, in runs such as 3, 10-16, with why the first cannot.
func (bi *blendImport) reportDamaged(target, what string, damaged []blendsim.BadFrame) {
	if len(damaged) == 0 {
		return
	}
	var runs []string
	for i := 0; i < len(damaged); {
		j := i
		for j+1 < len(damaged) && damaged[j+1].Frame == damaged[j].Frame+1 {
			j++
		}
		run := strconv.Itoa(damaged[i].Frame)
		if j > i {
			run += "-" + strconv.Itoa(damaged[j].Frame)
		}
		runs = append(runs, run)
		i = j + 1
	}
	const most = 20
	if n := len(runs) - most; n > 0 {
		runs = append(runs[:most], fmt.Sprintf("and %d more runs", n))
	}
	bi.bd.drop("simulation", target, fmt.Sprintf("the cache of %s holds %d frames that cannot be read, which are left out: %s (%v)", what, len(damaged), strings.Join(runs, ", "), damaged[0].Err))
}

// drawnCorners picks the corner data of a mesh that meshDraw writes besides positions and normals: the colour attribute col names, the render one when col is empty, when colored is set.
type drawnCorners struct {
	col     string
	colored bool
}

// drawnMesh is a mesh's corner data that meshDraw writes besides positions and normals: its UV maps, the render one (its first) and then the others that have data on every corner, none when the first has no data, and its colour attribute or nil.
type drawnMesh struct {
	m   *blend.Mesh
	uvs [][][2]float32
	col *blend.ColorAttribute
}

// of returns m's corner data that dc picks.
func (dc drawnCorners) of(m *blend.Mesh) drawnMesh {
	d := drawnMesh{m: m}
	if len(m.UVs) > 0 && m.UVs[0].Data != nil {
		d.uvs = append(d.uvs, m.UVs[0].Data)
		for _, u := range m.UVs[1:] {
			if len(u.Data) == len(m.CornerVerts) {
				d.uvs = append(d.uvs, u.Data)
			}
		}
	}
	if dc.colored {
		for i := range m.Colors {
			if c := &m.Colors[i]; dc.col == "" || c.Name == dc.col {
				d.col = c
				break
			}
		}
	}
	return d
}

// color returns d's colour at corner c, read at its vertex when the colour is a point attribute.
func (d drawnMesh) color(c int32) [4]float32 {
	if d.col.Corner {
		return d.col.Data[c]
	}
	return d.col.Data[d.m.CornerVerts[c]]
}

// matches reports whether d has the corners, UV maps and colour of b, each of the same size, so its values can stand for b's at another frame.
func (d drawnMesh) matches(b drawnMesh) bool {
	if len(d.m.CornerVerts) != len(b.m.CornerVerts) || len(d.uvs) != len(b.uvs) || (d.col == nil) != (b.col == nil) {
		return false
	}
	for k := range d.uvs {
		if len(d.uvs[k]) != len(b.uvs[k]) {
			return false
		}
	}
	return d.col == nil || d.col.Corner == b.col.Corner && len(d.col.Data) == len(b.col.Data)
}

// row appends to r d's values at corner c: two for each UV map and four for the colour.
func (d drawnMesh) row(r []float32, c int32) []float32 {
	for _, u := range d.uvs {
		r = append(r, u[c][0], u[c][1])
	}
	if d.col != nil {
		x := d.color(c)
		r = append(r, x[:]...)
	}
	return r
}

// differs reports whether d's UV maps or colour differ from base's, which d matches.
func (d drawnMesh) differs(base drawnMesh) bool {
	for k := range d.uvs {
		if !slices.Equal(d.uvs[k], base.uvs[k]) {
			return true
		}
	}
	return d.col != nil && !slices.Equal(d.col.Data, base.col.Data)
}

// finite reports whether every value of d is one glTF holds.
func (d drawnMesh) finite() bool {
	for _, u := range d.uvs {
		if slices.ContainsFunc(u, func(v [2]float32) bool { return !finite32(v[0]) || !finite32(v[1]) }) {
			return false
		}
	}
	return d.col == nil || !slices.ContainsFunc(d.col.Data, func(v [4]float32) bool {
		return !finite32(v[0]) || !finite32(v[1]) || !finite32(v[2]) || !finite32(v[3])
	})
}

// offsets returns, for each vertex i drawn from corner corners[i], the offsets of d's UV maps, v up, and colour from base's, which d matches: per map nil when the map does not change, and nil when the colour does not.
func (d drawnMesh) offsets(base drawnMesh, corners []int32) (uv [][][2]float64, col [][4]float64) {
	uv = make([][][2]float64, len(d.uvs))
	for k := range d.uvs {
		if slices.Equal(d.uvs[k], base.uvs[k]) {
			continue
		}
		uv[k] = make([][2]float64, len(corners))
		for i, c := range corners {
			a, b := d.uvs[k][c], base.uvs[k][c]
			uv[k][i] = [2]float64{offset32(a[0], b[0]), offset32(a[1], b[1])}
		}
	}
	if d.col != nil && !slices.Equal(d.col.Data, base.col.Data) {
		col = make([][4]float64, len(corners))
		for i, c := range corners {
			a, b := d.color(c), base.color(c)
			col[i] = [4]float64{offset32(a[0], b[0]), offset32(a[1], b[1]), offset32(a[2], b[2]), offset32(a[3], b[3])}
		}
	}
	return uv, col
}

// drawnFrames returns the corner data dc picks of the meshes frameNodes evaluated for mesh object o over the scene's frames (bi.timeMeshes), in frame order, when any differs from drawn, the data of mesh m at the scene's frame, so meshDraw splits m's vertices on their values at every frame and simTargets can offset each vertex's; it returns nil when none differs, and leaves out a mesh that does not match drawn.
func (bi *blendImport) drawnFrames(o *blend.Object, dc drawnCorners, drawn drawnMesh) []drawnMesh {
	if bi.framed[o] || len(drawn.uvs) == 0 && drawn.col == nil {
		return nil
	}
	var out []drawnMesh
	differs := false
	for _, f := range slices.Sorted(maps.Keys(bi.timeMeshes[o])) {
		d := dc.of(bi.timeMeshes[o][f])
		if !d.matches(drawn) {
			continue
		}
		out = append(out, d)
		differs = differs || d.differs(drawn)
	}
	if !differs {
		return nil
	}
	return out
}

// timeModifiers are the kinds of modifier whose result can change with the frame by itself; a Geometry Nodes modifier's does when its tree reads the frame (blendgeo.UsesTime).
var timeModifiers = map[string]bool{"wave": true, "meshcache": true, "meshseqcache": true, "build": true}

// bakedKind reports whether a time-varying stack bakes modifier md over the frames: kiln evaluates its kind, which is neither the Armature modifier, which a skin carries, nor a simulation, which its cache bakes.
func bakedKind(md blend.Modifier) bool {
	return md.Kind != "armature" && blendModifiers[md.Kind] != nil && blendsim.Modifiers[md.Kind] == nil
}

// evaluatesObjects are the kinds of modifier that read another mesh object as its own modifiers make it (blend.Modifier.Evaluate), of those that name it in their settings; a Geometry Nodes modifier's tree names its own.
var evaluatesObjects = map[string]bool{"boolean": true, "array": true, "shrinkwrap": true, "meshdeform": true, "surfacedeform": true, "datatransfer": true, "weightvgproximity": true}

// evaluates reports whether modifier md of o reads the mesh of the objects its settings name (evaluatesObjects): a Vertex Weight Proximity by Object Distance, unless its mode is animated, reads only where they are.
func evaluates(o *blend.Object, md blend.Modifier) bool {
	if md.Kind == "weightvgproximity" && md.Value.Int("proximity_mode") == proximityObject {
		return slices.ContainsFunc(animatedModifiers(o)[md.Name], func(path string) bool { return strings.HasSuffix(path, ".proximity_mode") })
	}
	return evaluatesObjects[md.Kind]
}

// proximityObject is the proximity_mode of a Vertex Weight Proximity modifier set to Object Distance.
const proximityObject = 1

// readsResting returns the armature that modifier md, after the Armature modifier that skins its mesh by arm, reads other objects with in rest pose (blendImport.resting): arm, whose skin moves what md puts where they are, but none for a Mesh Deform, which adds to each vertex how far its cage has moved from where it was bound.
func readsResting(md blend.Modifier, arm *blend.Object) *blend.Object {
	if md.Kind == "meshdeform" {
		return nil
	}
	return arm
}

// reads returns the objects modifier md of o reads itself, with what of each its result depends on: those a Geometry Nodes tree reads (blendgeo.Reads), or those md's settings name, a curve or lattice by its points as its own modifiers move them and an object an evaluatesObjects modifier reads, a Boolean's collection's included, as they make it.
func (bi *blendImport) reads(o *blend.Object, md blend.Modifier) []blendgeo.Read {
	if md.Kind == "nodes" {
		rs, ok := bi.nodeReads[o][md.Name]
		if !ok {
			rs = blendgeo.Reads(md, o, bi.at)
			if bi.nodeReads == nil {
				bi.nodeReads = map[*blend.Object]map[string][]blendgeo.Read{}
			}
			if bi.nodeReads[o] == nil {
				bi.nodeReads[o] = map[string][]blendgeo.Read{}
			}
			bi.nodeReads[o][md.Name] = rs
		}
		return rs
	}
	var out []blendgeo.Read
	for _, field := range slices.Sorted(maps.Keys(md.Objects)) {
		if c := md.Objects[field]; c != nil {
			// Blender evaluates a lattice parent's deformation again only when it evaluates the object's mesh for another reason, such as the lattice moving, not when the object alone moves, which carries the deformation it has along.
			out = append(out, blendgeo.Read{Object: c, Place: true, Reader: !md.FromLatticeParent(), Geometry: byPoints(c) || evaluates(o, md)})
		}
	}
	if md.Kind == "boolean" {
		for _, c := range md.Collections["collection"] {
			if c != o {
				out = append(out, blendgeo.Read{Object: c, Place: true, Reader: true, Geometry: true})
			}
		}
	}
	return out
}

// byPoints reports whether modifiers read object c by its points, as its own modifiers move them.
func byPoints(c *blend.Object) bool {
	return c.Type == "curve" || c.Type == "surface" || c.Type == "lattice"
}

// ownModifiers returns the modifiers that make what other objects read of c, on in the viewport or turned on and off by its actions or drivers, those of the curves it is made with after them (outlineReads).
func ownModifiers(c *blend.Object) []blend.Modifier {
	props := animatedModifiers(c)
	return slices.DeleteFunc(slices.Concat(c.Modifiers, outlineReads(c)), func(m blend.Modifier) bool {
		return !m.Viewport && len(props[m.Name]) == 0
	})
}

// readBy returns the objects modifier md of o reads and, after each that it reads as that object's own modifiers make it, the objects those modifiers read in turn, each once.
func (bi *blendImport) readBy(o *blend.Object, md blend.Modifier) []*blend.Object {
	var out []*blend.Object
	made := map[*blend.Object]bool{}
	var read func(on *blend.Object, md blend.Modifier)
	read = func(on *blend.Object, md blend.Modifier) {
		for _, r := range bi.reads(on, md) {
			if !slices.Contains(out, r.Object) {
				out = append(out, r.Object)
			}
			if !r.Geometry || made[r.Object] {
				continue
			}
			made[r.Object] = true
			for _, m := range ownModifiers(r.Object) {
				read(r.Object, m)
			}
		}
	}
	read(o, md)
	return out
}

// outlineReads returns, for each curve object o is made with that has modifiers (blend.Object.Outlines), a modifier named after it that reads it, for readBy to take it as one a modifier follows.
func outlineReads(o *blend.Object) []blend.Modifier {
	var out []blend.Modifier
	for _, field := range slices.Sorted(maps.Keys(o.Outlines)) {
		c := o.Outlines[field]
		out = append(out, blend.Modifier{Name: c.Name, Kind: "curve", Viewport: true, Objects: map[string]*blend.Object{"object": c}})
	}
	return out
}

// sources returns the objects the modifiers of o read, on in the viewport or turned on and off by its actions or drivers, and those its own mesh is made with, with what those read in turn (readBy).
func (bi *blendImport) sources(o *blend.Object) []*blend.Object {
	var out []*blend.Object
	props := animatedModifiers(o)
	for _, md := range slices.Concat(o.Modifiers, outlineReads(o)) {
		if !md.Viewport && len(props[md.Name]) == 0 {
			continue
		}
		for _, c := range bi.readBy(o, md) {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// timeVarying returns the name of mesh object o's mesh when its data's actions animate it (meshAnimated) and the names of its modifiers, on in the viewport or turned on and off by its actions or drivers, and evaluated by kiln, whose result can change over the scene's frames: a kind that changes with the frame by itself (timeModifiers), one whose properties o's actions animate or its drivers set (animatedModifiers), and one that reads an object, such as a Hook's or a Lattice's, one its node tree reads or the curve its mesh is made with, when what it reads of that object (reads) changes: its place, or o's where the two count together, by actions, drivers or constraints, their own or their parents', or what the object's own modifiers make of it or its data's actions and drivers of its mesh or its shape keys, where the modifier reads that. It also returns the objects whose world transforms, and poses for armatures, placeAt sets at each frame: o and the objects those modifiers read.
func (bi *blendImport) timeVarying(o *blend.Object) (names []string, placed []*blend.Object) {
	if bi.cons == nil {
		bi.cons = blendconstraint.Read(bi.sc)
	}
	moving := map[*blend.Object]bool{}
	var animated func(c *blend.Object) bool
	animated = func(c *blend.Object) bool {
		if v, ok := moving[c]; ok {
			return v
		}
		moving[c] = false
		v := len(c.Anim.Actions()) > 0 || (c.Anim != nil && slices.ContainsFunc(c.Anim.Drivers, drivesImported)) || len(bi.cons.Objects[c]) > 0 || len(bi.cons.Bones[c]) > 0 || (c.Parent != nil && animated(c.Parent))
		moving[c] = v
		return v
	}
	if meshAnimated(o) {
		names = append(names, o.Mesh.Name)
	}
	props := animatedModifiers(o)
	// follows reports whether what modifier md makes of on changes as the objects it reads do, or on itself where that matters; changes whether what c's own shape keys and modifiers make of it does, by themselves, by their settings or by what they read, both with the armature resting in rest pose (blendImport.resting), nil for none.
	var follows func(on *blend.Object, md blend.Modifier, resting *blend.Object) bool
	type restingRead struct{ object, resting *blend.Object }
	changing := map[restingRead]bool{}
	changes := func(c, resting *blend.Object) bool {
		k := restingRead{c, resting}
		if v, ok := changing[k]; ok {
			return v
		}
		changing[k] = false
		props := animatedModifiers(c)
		v := len(props) > 0 || keysAnimated(c) || slices.ContainsFunc(ownModifiers(c), func(md blend.Modifier) bool {
			return timeModifiers[md.Kind] || (md.Kind == "nodes" && blendgeo.UsesTime(md)) || follows(c, md, resting)
		})
		changing[k] = v
		return v
	}
	follows = func(on *blend.Object, md blend.Modifier, resting *blend.Object) bool {
		if md.Kind == "armature" && resting != nil && md.Objects["object"] == resting {
			return false
		}
		return slices.ContainsFunc(bi.reads(on, md), func(r blendgeo.Read) bool {
			return r.Place && animated(r.Object) || r.Reader && animated(on) || r.Geometry && (changes(r.Object, resting) || meshAnimated(r.Object))
		})
	}
	arm := -1
	if o.Type == "mesh" {
		arm = bi.skinningArmature(o.Modifiers)
	}
	var resting *blend.Object
	for i, md := range slices.Concat(o.Modifiers, outlineReads(o)) {
		if i == arm {
			resting = md.Objects["object"]
		}
		if !bakedKind(md) || (!md.Viewport && !slices.ContainsFunc(props[md.Name], func(p string) bool { return toggles(md, p) })) {
			continue
		}
		varies := timeModifiers[md.Kind] || len(props[md.Name]) > 0 || (md.Kind == "nodes" && blendgeo.UsesTime(md))
		if follows(o, md, readsResting(md, resting)) {
			varies = true
			for _, c := range bi.readBy(o, md) {
				if !slices.Contains(placed, c) {
					placed = append(placed, c)
				}
			}
		}
		if varies {
			names = append(names, md.Name)
		}
	}
	// The mesh evaluated again at each frame is deformed by its lattice parent where the object and the lattice are then.
	if len(names) > 0 {
		for _, md := range o.Modifiers {
			if c := md.Objects["object"]; md.FromLatticeParent() && c != nil && !slices.Contains(placed, c) {
				placed = append(placed, c)
			}
		}
	}
	if len(placed) > 0 && !slices.Contains(placed, o) {
		placed = append(placed, o)
	}
	return names, placed
}

// placeAt sets the world transform of each object of objs to the one pose gives it, and an armature's pose matrices to its, and returns what puts the saved ones back.
func placeAt(objs []*blend.Object, pose *blendconstraint.Pose) func() {
	if len(objs) == 0 {
		return func() {}
	}
	worlds := make([]blend.Mat4, len(objs))
	mats := make([]map[string]blend.Mat4, len(objs))
	for i, o := range objs {
		worlds[i], mats[i] = o.World, o.PoseMats
		if w, ok := pose.World[o]; ok {
			o.World = w
		}
		if bones, ok := pose.Bones[o]; ok && o.Armature != nil {
			o.PoseMats = bones
		}
	}
	return func() {
		for i, o := range objs {
			o.World, o.PoseMats = worlds[i], mats[i]
		}
	}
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
	frames, damaged := blendsim.FluidFrames(md)
	bi.reportDamaged(o.Name, fmt.Sprintf("the fluid modifier %q", md.Name), damaged)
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
			m := bi.sound(o, bi.modifiedAt(o, &at, reportNothing), frame, reportFailures)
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

// shownChannel is the channel of node n that holds the matrix on over the spans of times, each its first and last index, in order and apart, and off outside them. It is keyed only where the node appears and disappears, on each side of the change, so a node shown once has at most four keys however long the clip is.
func shownChannel(n *ixNode, times []float64, spans [][2]int, on, off polymesh.Mat4) ixChannel {
	// A node placed by the identity rests there too, so its translation and rotation need no keys.
	ch := ixChannel{node: n, optional: on == polymesh.Identity(), keyed: [3]bool{2: true}}
	last := -1
	key := func(i int, m polymesh.Mat4) {
		if i != last && i >= 0 && i < len(times) {
			ch.times, ch.matrices, last = append(ch.times, times[i]), append(ch.matrices, m), i
		}
	}
	for _, s := range spans {
		key(s[0]-1, off)
		key(s[0], on)
		key(s[1], on)
		key(s[1]+1, off)
	}
	if len(spans) == 0 {
		key(0, off)
	}
	return ch
}

// keyEnds keys the clip's first and last times on its first channel where no channel has a key at them, as when nothing is shown there, so that the clip plays over all its times.
func (c *ixClip) keyEnds() {
	if len(c.times) == 0 || len(c.channels) == 0 || len(c.weights) > 0 {
		return
	}
	first, last := c.times[0], c.times[len(c.times)-1]
	var starts, ends bool
	for _, ch := range c.channels {
		if ch.times == nil {
			return
		}
		starts, ends = starts || ch.times[0] == first, ends || ch.times[len(ch.times)-1] == last
	}
	ch := &c.channels[0]
	if !starts {
		ch.times, ch.matrices = slices.Insert(ch.times, 0, first), slices.Insert(ch.matrices, 0, ch.matrices[0])
	}
	if !ends {
		ch.times, ch.matrices = append(ch.times, last), append(ch.matrices, ch.matrices[len(ch.matrices)-1])
	}
}

// keepApart moves back each of a clip's times that a float32, which glTF stores times in, does not tell from the next: past 512 seconds a thousandth of a frame is too short.
func keepApart(times []float64) {
	for i := len(times) - 2; i >= 0; i-- {
		if next := float32(times[i+1]); float32(times[i]) >= next {
			times[i] = float64(math.Nextafter32(next, 0))
		}
	}
}

// simClip adds the clip "simulation", which plays the baked simulations simTargets, fluidNodes, emitter and readRigid found over the frames they cache together, each frame at its own time as an action's clip keys it. A point-cached object's morph weights are simWeights at each frame, the base mesh, the scene's frame, adding weight 1 minus the targets'. A liquid domain shows the child of the frame Blender shows and scales the others to nothing, switching just before the next frame, which a second key a thousandth of a frame before it holds. An emitter's point clouds show in turn as a liquid's frames do, and the copies on its particles take the transforms they have at each cached frame, held until the next, scaled to nothing outside the frames. A rigid body's node takes the transform the cache gives it at each frame.
func (bi *blendImport) simClip() {
	rlo, rhi, rigid := bi.rigidFrames()
	if len(bi.sims) == 0 && len(bi.fluids) == 0 && len(bi.particleAnims) == 0 && !rigid {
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
	for _, pa := range bi.particleAnims {
		lo, hi = min(lo, pa.frames[0]), max(hi, pa.frames[len(pa.frames)-1])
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
	keepApart(c.times)
	for _, s := range bi.sims {
		w := ixWeights{morph: s.morph}
		for _, x := range xs {
			w.values = append(w.values, simWeights(s, x))
		}
		c.weights = append(c.weights, w)
	}
	for _, fa := range bi.fluids {
		nodes := append(slices.Clone(fa.kids), fa.outside)
		spans := make([][][2]int, len(nodes))
		for i, last := 0, -1; i < len(xs); i++ {
			shown := fluidShown(fa.frames, xs[i])
			if shown < 0 {
				shown = len(fa.kids)
			}
			if shown != last {
				spans[shown] = append(spans[shown], [2]int{i, i})
			}
			spans[shown][len(spans[shown])-1][1] = i
			last = shown
		}
		for i, n := range nodes {
			c.channels = append(c.channels, shownChannel(n, c.times, spans[i], polymesh.Identity(), hiddenNode))
		}
	}
	for _, pa := range bi.particleAnims {
		for k, n := range pa.nodes {
			ch := ixChannel{node: n, step: [3]bool{true, true, true}}
			for _, x := range xs {
				m := hiddenNode
				if i := fluidShown(pa.frames, x); i >= 0 {
					m = pa.mats[k][i]
				}
				ch.matrices = append(ch.matrices, m)
			}
			c.channels = append(c.channels, ch)
		}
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
