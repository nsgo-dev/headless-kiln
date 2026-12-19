package collada

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formats/polymesh"
)

// maxKeys bounds the keys of one clip after its channels' times are merged.
const maxKeys = 100000

// controllerInstance reads instance_controller k on node n: a skin binds its geometry to the joints its skeletons hold, a morph draws its base geometry.
func (r *reader) controllerInstance(n *Node, k *elem, label string) {
	ctrl := r.ids[urlID(k.attr("url"))]
	if ctrl == nil || ctrl.name != "controller" {
		r.warn("controller", label, fmt.Sprintf("instance_controller %s names no controller; left out", k.attr("url")))
		return
	}
	cname := ctrl.attr("name")
	if cname == "" {
		cname = ctrl.attr("id")
	}
	base := func(c *elem, depth int) string {
		for ; depth < 8 && c != nil; depth++ {
			var src string
			if s := c.child("skin"); s != nil {
				src = urlID(s.attr("source"))
			} else if m := c.child("morph"); m != nil {
				r.warn("morph", cname, "morph targets are not imported yet; the base geometry is drawn")
				src = urlID(m.attr("source"))
			}
			next := r.ids[src]
			if next == nil || next.name != "controller" {
				return src
			}
			if next.child("skin") != nil {
				r.warn("controller", cname, "a skin of a skin is read as one skin")
			}
			c = next
		}
		return ""
	}
	skin := ctrl.child("skin")
	if skin == nil {
		if in := r.geometryInstance(&elem{name: "instance_geometry", attrs: map[string]string{"url": "#" + base(ctrl, 0)}, kids: k.kids}, label); in != nil {
			n.Instances = append(n.Instances, in)
		}
		return
	}
	geo := urlID(skin.attr("source"))
	if c := r.ids[geo]; c != nil && c.name == "controller" {
		geo = base(c, 1)
	}
	src := r.geometry(geo, cname)
	if src == nil {
		return
	}
	bsm := polymesh.Identity()
	if v := skin.child("bind_shape_matrix").floats(); len(v) == 16 {
		bsm = polymesh.FromRows([16]float64(v))
	}
	// The bind shape matrix is baked into a copy of the mesh, so its points are in the skin's bind space.
	m := &Mesh{Name: src.Name, Positions: make([][3]float64, len(src.Positions)), Normals: nil, UVs: src.UVs, Colors: src.Colors, Points: src.Points, Groups: src.Groups}
	for i, p := range src.Positions {
		m.Positions[i] = bsm.Point(p)
	}
	if src.Normals != nil {
		m.Normals = make([][3]float64, len(src.Normals))
		for i, nv := range src.Normals {
			m.Normals[i] = bsm.Normal(nv)
		}
	}
	in := &Instance{Mesh: m, Materials: r.bindMaterials(k, m, label)}
	n.Instances = append(n.Instances, in)
	var roots []string
	for _, s := range k.all("skeleton") {
		roots = append(roots, urlID(s.text))
	}
	r.pending = append(r.pending, func() {
		if sk := r.readSkin(skin, cname, roots, len(src.Positions)); sk != nil {
			for _, p := range m.Points {
				if p >= len(sk.Weights) {
					r.warn("skin", cname, "the skin weighs fewer points than its geometry has; the skin is left out")
					return
				}
			}
			in.Skin = sk
		}
	})
}

// readSkin reads a skin's joints, inverse bind matrices and weights; nil (warned) when they do not fit.
func (r *reader) readSkin(skin *elem, name string, roots []string, points int) *Skin {
	var jointSrc, ibmSrc *source
	for _, in := range skin.path("joints").all("input") {
		s := r.readSource(r.ids[urlID(in.attr("source"))], name)
		switch in.attr("semantic") {
		case "JOINT":
			jointSrc = s
		case "INV_BIND_MATRIX":
			ibmSrc = s
		}
	}
	if jointSrc == nil || jointSrc.names == nil {
		r.warn("skin", name, "the skin names no joints; left out")
		return nil
	}
	byID := r.ids[jointSrc.id].child("IDREF_array") != nil
	sk := &Skin{Name: name}
	for i := range jointSrc.count {
		j := r.findJoint(jointSrc.names[jointSrc.offset+i*jointSrc.stride], roots, byID)
		if j == nil {
			r.warn("skin", name, fmt.Sprintf("joint %s is not a node of the scene; the skin is left out", jointSrc.names[jointSrc.offset+i*jointSrc.stride]))
			return nil
		}
		j.Joint = true
		sk.Joints = append(sk.Joints, j)
		ibm := polymesh.Identity()
		if v := ibmSrc.at(i); len(v) == 16 {
			ibm = polymesh.FromRows([16]float64(v))
		} else {
			r.warn("skin", name, "a joint has no inverse bind matrix; the identity is used")
		}
		sk.InverseBind = append(sk.InverseBind, ibm)
	}
	vw := skin.child("vertex_weights")
	var jOff, wOff = -1, -1
	var weights *source
	stride := 0
	for _, in := range vw.all("input") {
		off := in.intAttr("offset", 0)
		if off < 0 || off > 8 {
			r.warn("skin", name, "a vertex_weights input offset is out of range; the skin is left out")
			return nil
		}
		stride = max(stride, off+1)
		switch in.attr("semantic") {
		case "JOINT":
			jOff = off
		case "WEIGHT":
			wOff = off
			weights = r.readSource(r.ids[urlID(in.attr("source"))], name)
		}
	}
	vc, ok1 := vw.child("vcount").ints()
	v, ok2 := vw.child("v").ints()
	if jOff < 0 || wOff < 0 || weights == nil || !ok1 || !ok2 || len(vc) < points {
		r.warn("skin", name, "the skin's vertex_weights do not weigh every point of its geometry; the skin is left out")
		return nil
	}
	sk.Weights = make([][]Influence, len(vc))
	at := 0
	for p, c := range vc {
		if c < 0 || (at+c)*stride > len(v) {
			r.warn("skin", name, "the skin's vertex_weights run past their indices; the skin is left out")
			return nil
		}
		for k := range c {
			base := (at + k) * stride
			j, wi := v[base+jOff], v[base+wOff]
			w := weights.at(wi)
			if len(w) == 0 || j >= len(sk.Joints) || j < -1 {
				r.warn("skin", name, "a vertex weight names a joint or weight past its source; the skin is left out")
				return nil
			}
			sk.Weights[p] = append(sk.Weights[p], Influence{Joint: j, Weight: w[0]})
		}
		at += c
	}
	return sk
}

// findJoint finds the node a skin's joint name names: by id for an IDREF_array, else by sid under the instance's skeleton roots, then by sid, id or name anywhere.
func (r *reader) findJoint(name string, roots []string, byID bool) *Node {
	if byID {
		for _, n := range r.nodes {
			if n.ID == name {
				return n
			}
		}
		return nil
	}
	var under func(n *Node) *Node
	under = func(n *Node) *Node {
		if n.SID == name {
			return n
		}
		for _, c := range n.Children {
			if f := under(c); f != nil {
				return f
			}
		}
		return nil
	}
	for _, root := range roots {
		for _, n := range r.nodes {
			if n.ID == root {
				if f := under(n); f != nil {
					return f
				}
				break
			}
		}
	}
	for _, match := range []func(n *Node) bool{
		func(n *Node) bool { return n.SID == name },
		func(n *Node) bool { return n.ID == name },
		func(n *Node) bool { return n.Name == name },
	} {
		for _, n := range r.nodes {
			if match(n) {
				return n
			}
		}
	}
	return nil
}

// channel is one animation channel: the values it sets on elements of a node's transform element over its keys.
type channel struct {
	node    *Node
	xf      int
	members []int
	times   []float64
	values  [][]float64
	step    []bool
}

func (c *channel) eval(t float64) []float64 {
	i := sort.SearchFloat64s(c.times, t)
	switch {
	case i == 0:
		return c.values[0]
	case i >= len(c.times):
		return c.values[len(c.values)-1]
	case c.times[i] == t:
		return c.values[i]
	}
	a, b := c.times[i-1], c.times[i]
	if c.step[i-1] || b <= a {
		return c.values[i-1]
	}
	u := (t - a) / (b - a)
	out := make([]float64, len(c.values[i]))
	for k := range out {
		out[k] = c.values[i-1][k] + (c.values[i][k]-c.values[i-1][k])*u
	}
	return out
}

// animations reads library_animations into clips: one per animation_clip, or one named animation holding every channel when the document defines no clips.
func (r *reader) animations() {
	lib := r.root.child("library_animations")
	if lib == nil {
		return
	}
	nodeByID := map[string]*Node{}
	for _, n := range r.nodes {
		if _, ok := nodeByID[n.ID]; !ok && n.ID != "" {
			nodeByID[n.ID] = n
		}
	}
	chans := map[*elem][]*channel{}
	var all []*channel
	var walk func(a, top *elem)
	walk = func(a, top *elem) {
		for _, ce := range a.all("channel") {
			if c := r.readChannel(ce, nodeByID); c != nil {
				chans[top] = append(chans[top], c)
				all = append(all, c)
			}
		}
		for _, sub := range a.all("animation") {
			walk(sub, top)
		}
	}
	for _, a := range lib.all("animation") {
		walk(a, a)
	}
	clips := r.root.child("library_animation_clips").all("animation_clip")
	if len(clips) == 0 {
		if len(all) > 0 {
			r.sc.Clips = append(r.sc.Clips, r.sample("animation", all))
		}
		return
	}
	for _, ce := range clips {
		var cs []*channel
		for _, ia := range ce.all("instance_animation") {
			a := r.ids[urlID(ia.attr("url"))]
			cs = append(cs, chans[a]...)
		}
		name := ce.attr("name")
		if name == "" {
			name = ce.attr("id")
		}
		if len(cs) == 0 {
			r.warn("animation", name, "the clip animates nothing the reader reads; left out")
			continue
		}
		r.sc.Clips = append(r.sc.Clips, r.sample(name, cs))
	}
}

// readChannel reads channel element ce: its sampler's keys and the transform element it targets.
func (r *reader) readChannel(ce *elem, nodes map[string]*Node) *channel {
	target := ce.attr("target")
	slash := strings.IndexByte(target, '/')
	if slash < 0 {
		r.warn("animation", target, "the channel targets no node transform; left out")
		return nil
	}
	node := nodes[target[:slash]]
	if node == nil {
		r.warn("animation", target, "the channel's node is not in the visual scene; left out")
		return nil
	}
	rest := target[slash+1:]
	sid, member := rest, ""
	if i := strings.IndexAny(rest, ".("); i >= 0 {
		sid, member = rest[:i], rest[i:]
	}
	xi := -1
	for i, x := range node.xforms {
		if x.sid == sid {
			xi = i
		}
	}
	if xi < 0 {
		r.warn("animation", target, "the channel targets no transform element of its node; left out")
		return nil
	}
	x := node.xforms[xi]
	members, ok := memberIndices(x, member)
	if !ok {
		r.warn("animation", target, fmt.Sprintf("member %q of <%s> is not one the reader sets; left out", member, x.kind))
		return nil
	}
	smp := r.ids[urlID(ce.attr("source"))]
	if smp == nil || smp.name != "sampler" {
		r.warn("animation", target, "the channel names no sampler; left out")
		return nil
	}
	var in, out, interp *source
	for _, i := range smp.all("input") {
		s := r.readSource(r.ids[urlID(i.attr("source"))], target)
		switch i.attr("semantic") {
		case "INPUT":
			in = s
		case "OUTPUT":
			out = s
		case "INTERPOLATION":
			interp = s
		}
	}
	if in == nil || out == nil || in.count == 0 || out.count != in.count || out.stride != len(members) {
		r.warn("animation", target, "the sampler's INPUT and OUTPUT keys do not match the target; left out")
		return nil
	}
	c := &channel{node: node, xf: xi, members: members}
	for k := range in.count {
		t := in.at(k)[0]
		if math.IsNaN(t) || math.IsInf(t, 0) || k > 0 && t < c.times[k-1] {
			r.warn("animation", target, "the keys' times are not finite and increasing; left out")
			return nil
		}
		c.times = append(c.times, t)
		c.values = append(c.values, out.at(k))
		step := false
		if interp != nil && k < interp.count && interp.names != nil {
			switch mode := interp.names[interp.offset+k*interp.stride]; mode {
			case "STEP":
				step = true
			case "LINEAR":
			default:
				r.warn("interpolation", target, mode+" keys are interpolated linearly")
			}
		}
		c.step = append(c.step, step)
	}
	return c
}

// memberIndices returns the value indices a target's member selects in transform x: all of them, a named component (.X, .Y, .Z, .ANGLE) or array elements, (i) or, of a matrix, (row)(column).
func memberIndices(x xform, member string) ([]int, bool) {
	if member == "" {
		out := make([]int, len(x.v))
		for i := range out {
			out[i] = i
		}
		return out, true
	}
	if strings.HasPrefix(member, ".") {
		switch strings.ToUpper(member[1:]) {
		case "X":
			return []int{0}, true
		case "Y":
			return []int{1}, true
		case "Z":
			return []int{2}, true
		case "ANGLE":
			if x.kind == "rotate" {
				return []int{3}, true
			}
		}
		return nil, false
	}
	var idx []int
	for s := member; s != ""; {
		if s[0] != '(' {
			return nil, false
		}
		end := strings.IndexByte(s, ')')
		if end < 0 {
			return nil, false
		}
		v, err := strconv.Atoi(s[1:end])
		if err != nil || v < 0 {
			return nil, false
		}
		idx = append(idx, v)
		s = s[end+1:]
	}
	i := 0
	switch len(idx) {
	case 1:
		i = idx[0]
	case 2:
		i = idx[0]*4 + idx[1]
	default:
		return nil, false
	}
	if i >= len(x.v) {
		return nil, false
	}
	return []int{i}, true
}

// sample poses every node the channels move at the union of their keys, returning the clip of their local matrices.
func (r *reader) sample(name string, cs []*channel) *Clip {
	var times []float64
	for _, c := range cs {
		times = append(times, c.times...)
	}
	sort.Float64s(times)
	uniq := times[:0]
	for _, t := range times {
		if len(uniq) == 0 || t-uniq[len(uniq)-1] > 1e-9 {
			uniq = append(uniq, t)
		}
	}
	if len(uniq) > maxKeys {
		r.warn("animation", name, fmt.Sprintf("%d keys; the first %d are kept", len(uniq), maxKeys))
		uniq = uniq[:maxKeys]
	}
	clip := &Clip{Name: name, Times: uniq}
	byNode := map[*Node][]*channel{}
	var order []*Node
	for _, c := range cs {
		if _, ok := byNode[c.node]; !ok {
			order = append(order, c.node)
		}
		byNode[c.node] = append(byNode[c.node], c)
	}
	for _, n := range order {
		ch := Channel{Node: n}
		for _, t := range uniq {
			xs := make([]xform, len(n.xforms))
			for i, x := range n.xforms {
				xs[i] = xform{kind: x.kind, sid: x.sid, v: append([]float64(nil), x.v...)}
			}
			for _, c := range byNode[n] {
				v := c.eval(t)
				for k, mi := range c.members {
					xs[c.xf].v[mi] = v[k]
				}
			}
			m := composeXforms(xs)
			if !m.Finite() {
				m = n.Matrix
			}
			ch.Matrices = append(ch.Matrices, m)
		}
		clip.Channels = append(clip.Channels, ch)
	}
	return clip
}
