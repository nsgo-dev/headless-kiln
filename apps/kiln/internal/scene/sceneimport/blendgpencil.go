package sceneimport

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgpmod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// tubeSides is how many sides the tube a Grease Pencil stroke is meshed as has.
const tubeSides = 8

// The parts of a Grease Pencil material, as blendMatKey.gp tells their scene materials apart.
const (
	gpStroke = 1
	gpFill   = 2
)

// gpKey is one key of a Grease Pencil layer as the import draws it: the node that draws its drawing, shown while the layer shows the key.
type gpKey struct {
	node *ixNode
	// li indexes layer in the object's Grease Pencil data.
	li    int
	layer *blend.GreasePencilLayer
	// frame is the key's frame.
	frame int
	// m is the node's matrix while the layer shows the key.
	m polymesh.Mat4
}

// gpLayerFrame returns the frame whose drawing layer li of Grease Pencil object o shows at frame, after its Time Offset modifiers, reporting what they leave out.
func (bi *blendImport) gpLayerFrame(o *blend.Object, li int, frame float64) float64 {
	f, notes := blendgpmod.Frame(o, li, frame, bi.sc.FrameStart, bi.sc.FrameEnd)
	for _, note := range notes {
		bi.bd.drop("modifier", o.Name, note+"; export glTF from Blender to keep it")
	}
	return f
}

// gpKeyAt returns the frame of the key layer l shows at frame, false when it shows none: before its first key, or from an end key on.
func gpKeyAt(l *blend.GreasePencilLayer, frame float64) (int, bool) {
	i := sort.Search(len(l.Frames), func(i int) bool { return float64(l.Frames[i].Frame) > frame })
	if i == 0 {
		return 0, false
	}
	k := l.Frames[i-1]
	return k.Frame, k.Drawing >= 0
}

// gpShows reports whether layer l shows its key at frame key at frame.
func gpShows(l *blend.GreasePencilLayer, key int, frame float64) bool {
	k, ok := gpKeyAt(l, frame)
	return ok && k == key
}

// greasePencil adds below n, the node of Grease Pencil object o, a node for each key of each visible layer, placed by the layer's transform (below the layer's parent instead for a parented layer, gpPlace), drawing its strokes after the object's Grease Pencil modifiers (blendgpmod) as tubes of each point's radius and its fills as triangulated polygons. Grease Pencil has no rest pose, so at the rest pose each layer shows the drawing of the scene's first frame, and at the current pose that of the frame posed, both after the object's Time Offset modifiers; a key's node is scaled to nothing while its layer does not show it.
func (bi *blendImport) greasePencil(o *blend.Object, n *ixNode) {
	gp := o.GreasePencil
	frame := float64(bi.sc.FrameStart)
	if bi.current {
		frame = bi.at.Frame
	}
	draws := map[int]ixDraw{}
	for li := range gp.Layers {
		l := &gp.Layers[li]
		if l.Hidden {
			continue
		}
		parent, m := bi.gpPlace(o, n, l)
		if len(l.Frames) == 0 {
			// A layer with no keys shows nothing, but a Line Art modifier draws on it all the same: Blender gives it a drawing at each frame evaluated.
			dr, notes := blendgpmod.Apply(o, li, &blend.Drawing{}, blendgpmod.Key{Shown: true, Frame: frame, Start: int(frame)})
			for _, note := range notes {
				bi.bd.drop("modifier", o.Name, note+"; export glTF from Blender to keep it")
			}
			if len(dr.Strokes) > 0 {
				if d := bi.gpDraw(o, dr, l); d.mesh != nil && len(d.mesh.pos) > 0 {
					parent.kids = append(parent.kids, &ixNode{name: l.Name, m: m, draws: []ixDraw{d}})
				}
			}
			continue
		}
		lf := bi.gpLayerFrame(o, li, frame)
		for ki, k := range l.Frames {
			if k.Drawing < 0 || gp.Drawings[k.Drawing] == nil {
				continue
			}
			key := blendgpmod.Key{Shown: gpShows(l, k.Frame, lf), Frame: frame, Start: k.Frame}
			if ki+1 < len(l.Frames) {
				key.End = l.Frames[ki+1].Frame
			}
			// A drawing is evaluated once per layer, and again for the key shown, which Build changes.
			id := k.Drawing<<17 | li<<1
			if key.Shown {
				id |= 1
			}
			d, ok := draws[id]
			if !ok {
				dr, notes := blendgpmod.Apply(o, li, gp.Drawings[k.Drawing], key)
				for _, note := range notes {
					bi.bd.drop("modifier", o.Name, note+"; export glTF from Blender to keep it")
				}
				if len(dr.Strokes) > 0 {
					d = bi.gpDraw(o, dr, l)
				}
				draws[id] = d
			}
			if d.mesh == nil {
				continue
			}
			name := l.Name
			if len(l.Frames) > 1 {
				name = fmt.Sprintf("%s frame %d", l.Name, k.Frame)
			}
			kn := &ixNode{name: name, m: gpShown(m, key.Shown)}
			if len(d.mesh.pos) > 0 {
				kn.draws = append(kn.draws, d)
			}
			parent.kids = append(parent.kids, kn)
			bi.gpKeys[o] = append(bi.gpKeys[o], gpKey{node: kn, li: li, layer: l, frame: k.Frame, m: m})
		}
	}
	bi.bd.drop("grease_pencil", o.Name, "the strokes are meshed as round tubes of each point's radius and the fills as flat polygons, lit as meshes; Blender draws strokes as flat ribbons facing the view")
}

// gpPlace returns the node that layer l of Grease Pencil object o, whose node is n, hangs its keys from and their matrix there: n and the layer's transform, or for a layer parented to an object that object's node, and for one parented to a bone the bone's joint, with the parent inverse and the layer's transform below it, so the parent's animation carries the layer as Blender's does. A layer whose parent has no node stays at its place in rest pose below n, and is reported.
func (bi *blendImport) gpPlace(o *blend.Object, n *ixNode, l *blend.GreasePencilLayer) (*ixNode, polymesh.Mat4) {
	if l.Parent == nil {
		return n, l.Matrix
	}
	local := l.ParentInverse.Mul(l.Matrix)
	pn := bi.nodes[l.Parent]
	if pn == nil {
		bi.bd.drop("grease_pencil", o.Name, fmt.Sprintf("layer %s's parent %s is not in the scene; the layer stays at its place in rest pose and does not follow it", l.Name, l.Parent.Name))
		if inv, ok := o.World.Inverse(); ok {
			return n, inv.Mul(l.World(o))
		}
		return n, l.Matrix
	}
	if l.ParentBone != "" && l.Parent.Armature != nil {
		bones := l.Parent.Armature.Bones
		j := slices.IndexFunc(bones, func(b *blend.Bone) bool { return b.Name == l.ParentBone })
		if j >= 0 && j < len(bi.joints[l.Parent]) {
			// The joint is at the bone's head in rest pose, turned by boneAxes.
			if inv, ok := boneAxes.Inverse(); ok {
				return bi.joints[l.Parent][j], inv.Mul(local)
			}
		}
		if j >= 0 {
			return pn, bones[j].Rest.Mul(local)
		}
	}
	if bi.oriented[l.Parent] {
		// lens turned the parent's node and turns the nodes hanging from it back.
		local = blendYUp.Mul(local)
	}
	return pn, local
}

// gpShown is the matrix of a key's node whose layer places it at m: m while the layer shows the key, else m scaled to nothing.
func gpShown(m polymesh.Mat4, shown bool) polymesh.Mat4 {
	if !shown {
		for _, i := range []int{0, 1, 2, 4, 5, 6, 8, 9, 10} {
			m[i] = 0
		}
	}
	return m
}

// gpDraw makes the drawable of drawing d on layer l of Grease Pencil object o: one group per material part, strokes then fills, coloured per vertex with the material's colour mixed with the point's vertex colour or the stroke's fill colour, and the alpha its opacity and the layer's.
func (bi *blendImport) gpDraw(o *blend.Object, d *blend.Drawing, l *blend.GreasePencilLayer) ixDraw {
	im := &ixMesh{name: o.DataName}
	type part struct {
		slot, kind int
	}
	groups := map[part]int{}
	var parts []part
	group := func(p part) int {
		g, ok := groups[p]
		if !ok {
			g = len(im.groups)
			groups[p] = g
			im.groups = append(im.groups, nil)
			parts = append(parts, p)
		}
		return g
	}
	for _, s := range d.Strokes {
		slot := max(0, min(s.Material, len(o.Materials)-1))
		st := gpStyle(o, slot)
		if st.Hidden || len(s.Positions) == 0 {
			continue
		}
		if s.Type != blend.CurvePoly {
			bi.bd.drop("grease_pencil", o.Name, "a stroke of curve type "+gpCurveTypes[s.Type]+" is drawn through its control points")
		}
		if st.Fill && st.FillHoldout {
			bi.bd.drop("grease_pencil", o.Name, "the fills of material "+gpMaterialName(o, slot)+" are holdouts, which cut through the strokes below them, and are left out")
		}
		if st.Stroke && st.StrokeHoldout {
			bi.bd.drop("grease_pencil", o.Name, "the strokes of material "+gpMaterialName(o, slot)+" are holdouts, which cut through the strokes below them, and are left out")
		}
		if st.Fill && !st.FillHoldout && len(s.Positions) >= 3 {
			if st.FillStyle != blend.GPSolid {
				bi.bd.drop("grease_pencil", o.Name, "a gradient or texture fill is drawn in the material's fill colour")
			}
			c := mixColor(st.FillColor, s.FillColor, s.FillOpacity*l.Opacity)
			gpFillMesh(im, group(part{slot, gpFill}), s.Positions, c)
		}
		if st.Stroke && !st.StrokeHoldout {
			if st.StrokeStyle != blend.GPSolid {
				bi.bd.drop("grease_pencil", o.Name, "a texture stroke is drawn in the material's stroke colour")
			}
			if st.Mode != blend.GPLine {
				bi.bd.drop("grease_pencil", o.Name, "dot and square strokes are drawn as lines")
			}
			cols := make([][4]float64, len(s.Positions))
			for i := range cols {
				var vc [4]float32
				if s.Colors != nil {
					vc = s.Colors[i]
				}
				cols[i] = mixColor(st.Color, vc, s.Opacity[i]*l.Opacity)
			}
			gpTube(im, group(part{slot, gpStroke}), s.Positions, s.Radius, cols, s.Cyclic)
		}
	}
	colorMats := map[int]bool{}
	out := ixDraw{mesh: im, colorMats: colorMats}
	for gi, p := range parts {
		mi := bi.gpMaterial(o, p.slot, p.kind, im, gi)
		colorMats[mi] = true
		out.mats = append(out.mats, mi)
	}
	return out
}

// gpMaterialName names the material in slot of object o for reports.
func gpMaterialName(o *blend.Object, slot int) string {
	if slot < len(o.Materials) && o.Materials[slot] != nil {
		return o.Materials[slot].Name
	}
	return fmt.Sprintf("slot %d", slot+1)
}

// gpCurveTypes names the curve types for reports.
var gpCurveTypes = map[int]string{blend.CurveCatmullRom: "Catmull-Rom", blend.CurvePoly: "poly", blend.CurveBezier: "Bézier", blend.CurveNURBS: "NURBS"}

// gpStyle returns the Grease Pencil settings of object o's material slot: a black stroke without fill for an empty slot or a material without them, as Blender draws a stroke without a material.
func gpStyle(o *blend.Object, slot int) blend.GreasePencilStyle {
	if slot < len(o.Materials) && o.Materials[slot] != nil && o.Materials[slot].GreasePencil != nil {
		return *o.Materials[slot].GreasePencil
	}
	return blend.GreasePencilStyle{Stroke: true, Color: [4]float32{0, 0, 0, 1}}
}

// mixColor is a Grease Pencil colour: base mixed toward the RGB of over by over's alpha, with base's alpha times opacity.
func mixColor(base, over [4]float32, opacity float32) [4]float64 {
	var c [4]float64
	for i := range 3 {
		c[i] = float64(base[i]) + float64(over[3])*float64(over[i]-base[i])
	}
	c[3] = float64(base[3]) * float64(opacity)
	return c
}

// gpMaterial returns the scene material that draws part kind of object o's material slot, white so the vertex colours give the colour, and blended when group g of im has a vertex less than opaque.
func (bi *blendImport) gpMaterial(o *blend.Object, slot, kind int, im *ixMesh, g int) int {
	var mt *blend.Material
	if slot < len(o.Materials) {
		mt = o.Materials[slot]
	}
	key := blendMatKey{m: mt, gp: kind}
	if mt == nil {
		key.o = o
	}
	blended := false
	for _, v := range im.groups[g] {
		if im.col[v][3] < 1 {
			blended = true
			break
		}
	}
	if i, ok := bi.mats[key]; ok {
		if blended {
			bi.ix.mats[i].AlphaMode = render3d.AlphaBlend
		}
		return i
	}
	name := "Grease Pencil"
	if mt != nil {
		name = mt.Name
	}
	if st := gpStyle(o, slot); kind == gpFill && st.Stroke {
		name += " fill"
	}
	out := scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1, NormalScale: 1, OcclusionStrength: 1, DoubleSided: true}
	if blended {
		out.AlphaMode = render3d.AlphaBlend
	}
	return bi.addMaterial(key, out)
}

// gpFillMesh adds to group g of im the fill of a stroke through points, triangulated as Blender triangulates a face through them, in colour c on both sides.
func gpFillMesh(im *ixMesh, g int, points [][3]float32, c [4]float64) {
	n := len(points)
	m := &blend.Mesh{Positions: points, FaceOffsets: []int32{0, int32(n)}, CornerVerts: make([]int32, n)}
	for i := range m.CornerVerts {
		m.CornerVerts[i] = int32(i)
	}
	normal := m.FaceNormals()[0]
	base := uint32(len(im.pos))
	for _, p := range points {
		im.pos = append(im.pos, vec64(p))
		im.nrm = append(im.nrm, vec64(normal))
		im.col = append(im.col, c)
	}
	for _, t := range m.Triangles(0) {
		im.groups[g] = append(im.groups[g], base+uint32(t[0]), base+uint32(t[1]), base+uint32(t[2]))
	}
}

// gpTube adds to group g of im a tube along points, of radius radius and colour cols at each, closed into a ring when cyclic and capped at its ends otherwise; a stroke of one point is a ball. Each ring is turned from the one before by the least rotation that follows the stroke, so the tube does not twist.
func gpTube(im *ixMesh, g int, points [][3]float32, radius []float32, cols [][4]float64, cyclic bool) {
	var ps [][3]float64
	var rs []float64
	var cs [][4]float64
	for i, p := range points {
		q := vec64(p)
		if len(ps) > 0 && dist3(q, ps[len(ps)-1]) < 1e-7 {
			continue
		}
		ps, rs, cs = append(ps, q), append(rs, float64(radius[i])), append(cs, cols[i])
	}
	if cyclic && len(ps) > 2 && dist3(ps[0], ps[len(ps)-1]) < 1e-7 {
		ps, rs, cs = ps[:len(ps)-1], rs[:len(rs)-1], cs[:len(cs)-1]
	}
	n := len(ps)
	if n == 1 {
		gpBall(im, g, ps[0], rs[0], cs[0])
		return
	}
	cyclic = cyclic && n > 2
	tangent := func(i int) [3]float64 {
		a, b := i-1, i+1
		if cyclic {
			a, b = (i+n-1)%n, (i+1)%n
		}
		a, b = max(a, 0), min(b, n-1)
		return norm3(sub3(ps[b], ps[a]))
	}
	t := tangent(0)
	nrm := norm3(cross3(t, perpendicular(t)))
	base := uint32(len(im.pos))
	for i := range n {
		ti := tangent(i)
		if i > 0 {
			// Turn the normal by the rotation that takes the last tangent to this one.
			nrm = norm3(sub3(nrm, scale3(ti, dot3(nrm, ti))))
		}
		t = ti
		bin := cross3(t, nrm)
		for k := range tubeSides {
			a := 2 * math.Pi * float64(k) / tubeSides
			dir := add3(scale3(nrm, math.Cos(a)), scale3(bin, math.Sin(a)))
			im.pos = append(im.pos, add3(ps[i], scale3(dir, rs[i])))
			im.nrm = append(im.nrm, dir)
			im.col = append(im.col, cs[i])
		}
	}
	rings := n - 1
	if cyclic {
		rings = n
	}
	for i := range rings {
		r0, r1 := base+uint32(i*tubeSides), base+uint32((i+1)%n*tubeSides)
		for k := range uint32(tubeSides) {
			k1 := (k + 1) % tubeSides
			im.groups[g] = append(im.groups[g], r0+k, r0+k1, r1+k1, r0+k, r1+k1, r1+k)
		}
	}
	if cyclic {
		return
	}
	for _, end := range []int{0, n - 1} {
		out := tangent(end)
		if end == 0 {
			out = scale3(out, -1)
		}
		c := uint32(len(im.pos))
		im.pos = append(im.pos, ps[end])
		im.nrm = append(im.nrm, out)
		im.col = append(im.col, cs[end])
		ring := base + uint32(end*tubeSides)
		for k := range uint32(tubeSides) {
			k1 := (k + 1) % tubeSides
			if end == 0 {
				im.groups[g] = append(im.groups[g], c, ring+k1, ring+k)
			} else {
				im.groups[g] = append(im.groups[g], c, ring+k, ring+k1)
			}
		}
	}
}

// gpBall adds to group g of im a ball of radius r at p in colour c, a stroke of one point.
func gpBall(im *ixMesh, g int, p [3]float64, r float64, c [4]float64) {
	const rings = tubeSides / 2
	base := uint32(len(im.pos))
	for j := 0; j <= rings; j++ {
		phi := math.Pi * float64(j) / rings
		for k := range tubeSides {
			th := 2 * math.Pi * float64(k) / tubeSides
			dir := [3]float64{math.Sin(phi) * math.Cos(th), math.Sin(phi) * math.Sin(th), math.Cos(phi)}
			im.pos = append(im.pos, add3(p, scale3(dir, r)))
			im.nrm = append(im.nrm, dir)
			im.col = append(im.col, c)
		}
	}
	for j := range uint32(rings) {
		for k := range uint32(tubeSides) {
			k1 := (k + 1) % tubeSides
			a, b := base+j*tubeSides, base+(j+1)*tubeSides
			im.groups[g] = append(im.groups[g], a+k, b+k, b+k1, a+k, b+k1, a+k1)
		}
	}
}

func vec64(v [3]float32) [3]float64 { return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])} }

func add3(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func dist3(a, b [3]float64) float64 { return math.Sqrt(dot3(sub3(a, b), sub3(a, b))) }

// norm3 is a scaled to unit length, or +Z for a zero vector.
func norm3(a [3]float64) [3]float64 {
	l := math.Sqrt(dot3(a, a))
	if l == 0 {
		return [3]float64{0, 0, 1}
	}
	return scale3(a, 1/l)
}

// perpendicular is a vector not parallel to unit vector t.
func perpendicular(t [3]float64) [3]float64 {
	if math.Abs(t[2]) < 0.9 {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{1, 0, 0}
}

// gpClipSuffix ends the name of the clip that plays a Grease Pencil object's keys.
const gpClipSuffix = " drawings"

// gpClips adds for each Grease Pencil object whose layers change drawing within the scene's frame range a clip, named after the object with gpClipSuffix, that shows each key's node while its layer shows the key, after the object's Time Offset modifiers, and scales it to nothing otherwise, over the frame range at the scene's frame rate. Each frame's state holds until just before the next, so a drawing swaps at once as Blender swaps it, not over a frame. Animation of the Grease Pencil data itself, such as a layer's opacity, is reported.
func (bi *blendImport) gpClips() {
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	start, end := bi.sc.FrameStart, max(bi.sc.FrameEnd, bi.sc.FrameStart)
	zero := min(float64(start), 0)
	// hold is how long before the next frame a frame's state is keyed again.
	hold := 1e-3 / fps
	for _, o := range bi.sc.Objects {
		gp := o.GreasePencil
		if gp == nil {
			continue
		}
		if gp.Anim != nil {
			for _, st := range gp.Anim.Actions() {
				if st.Action == nil {
					continue
				}
				if slot := st.Action.SlotFor(st.SlotHandle, "GP"); slot != nil {
					for _, c := range slot.Curves {
						bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates the Grease Pencil data's %s[%d], which kiln does not import", st.Action.Name, c.Path, c.Index))
					}
				}
			}
		}
		keys := bi.gpKeys[o]
		layers := map[int]bool{}
		for _, k := range keys {
			layers[k.li] = true
		}
		// Each layer shows one key at a time, so the clip's keys grow with its layers and not with their keys.
		if !bi.clipFits(o.Name+gpClipSuffix, 2*(end-start)+1, len(layers)) {
			continue
		}
		c := ixClip{name: o.Name + gpClipSuffix}
		var frames []float64
		for f := start; f <= end; f++ {
			frames = append(frames, float64(f))
			c.times = append(c.times, (float64(f)-zero)/fps)
			if f < end {
				frames = append(frames, float64(f))
				c.times = append(c.times, (float64(f+1)-zero)/fps-hold)
			}
		}
		keepApart(c.times)
		// spans holds when each layer shows its key at each frame.
		type layerKey struct{ li, frame int }
		spans := map[layerKey][][2]int{}
		for _, k := range keys {
			if !layers[k.li] {
				continue
			}
			delete(layers, k.li)
			last, shown := layerKey{}, false
			for i, f := range frames {
				frame, ok := gpKeyAt(k.layer, bi.gpLayerFrame(o, k.li, f))
				at := layerKey{k.li, frame}
				switch ss := spans[at]; {
				case !ok:
				case shown && at == last:
					ss[len(ss)-1][1] = i
				default:
					spans[at] = append(ss, [2]int{i, i})
				}
				last, shown = at, ok
			}
		}
		// A key shown at every frame or at none changes nothing.
		if !slices.ContainsFunc(keys, func(k gpKey) bool {
			ss := spans[layerKey{k.li, k.frame}]
			return len(ss) > 0 && ss[0] != [2]int{0, len(frames) - 1}
		}) {
			continue
		}
		for _, k := range keys {
			c.channels = append(c.channels, shownChannel(k.node, c.times, spans[layerKey{k.li, k.frame}], gpShown(k.m, true), gpShown(k.m, false)))
		}
		c.keyEnds()
		bi.ix.clips = append(bi.ix.clips, c)
		bi.gpClipNames = append(bi.gpClipNames, c.name)
	}
}
