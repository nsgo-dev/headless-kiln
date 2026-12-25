package blendgeo

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Read is an object a modifier reads, with what of it the modifier's result depends on.
type Read struct {
	Object *blend.Object
	// Place says that the result changes when Object moves, Reader when the modifier's own object does, and Geometry with what Object's own modifiers make of it.
	Place, Reader, Geometry bool
}

// spaceRelative is the transform space of an Object, Collection or Bone Info node that reads in the evaluated object's space.
const spaceRelative = 1

// Reads returns the objects of scene sc that Geometry Nodes modifier md of object o reads through the nodes its output depends on, each once, in the order the nodes are met: those of Object Info, Collection Info and Bone Info nodes, in the space and by the outputs in use, as Blender's results at different frames show them to matter. An Original space Object Info of which only the geometry is used, for one, does not depend on where its object is, while a collection's objects always count where they stand. An object input that nodes compute, such as an item of a bundle, may be any object the tree names.
func Reads(md blend.Modifier, o *blend.Object, sc *blend.Scene) []Read {
	group := md.Value.Get("node_group")
	if !group.Valid() || sc == nil {
		return nil
	}
	t, err := gn.ReadTree(group)
	if err != nil || t.Out == nil {
		return nil
	}
	r := &treeReads{root: t, self: o, sc: sc, inputs: gn.ModifierInputs(t, md, &gn.Geometry{}), callers: map[*gn.Tree][]*gn.Node{}, seen: map[*gn.Node]bool{}, used: map[*gn.Socket]bool{}}
	r.visit(t.Out)
	var out []Read
	at := map[*blend.Object]int{}
	add := func(c *blend.Object, place, reader, geometry bool) {
		if c == nil || !place && !geometry {
			return
		}
		i, ok := at[c]
		if !ok {
			i = len(out)
			at[c] = i
			out = append(out, Read{Object: c})
		}
		out[i].Place, out[i].Reader, out[i].Geometry = out[i].Place || place, out[i].Reader || reader, out[i].Geometry || geometry
	}
	for _, n := range r.nodes {
		relative := n.V.Get("storage").Int("transform_space") == spaceRelative
		switch n.Idname {
		case "GeometryNodeObjectInfo":
			geometry, place := false, false
			for _, s := range n.Outputs {
				if r.used[s] {
					geometry = geometry || s.Type == gn.TGeometry
					place = place || s.Type != gn.TGeometry || relative
				}
			}
			for _, c := range r.objects(n, "Object") {
				// Blender reads no geometry of the evaluated object itself.
				add(c, place && !(c == o && relative), place && relative, geometry && c != o)
			}
		case "GeometryNodeCollectionInfo":
			reset := false
			if s := n.In("Reset Children"); s != nil && len(s.Links) == 0 && s.Default != nil {
				sep := n.In("Separate Children")
				reset = s.Default.Bool(0) && sep != nil && len(sep.Links) == 0 && sep.Default != nil && sep.Default.Bool(0)
			}
			for _, c := range r.objects(n, "Collection") {
				// Separate children that are reset stand at the origin, but a child collection still places its objects.
				place := !reset || r.nested[c]
				add(c, place, relative && place, c != o)
			}
		case "GeometryNodeBoneInfo":
			for _, s := range n.Inputs {
				if s.Type != gn.TObject {
					continue
				}
				for _, c := range r.objects(n, s.Identifier) {
					// An armature poses its bones as it moves, so its place stands for its pose too.
					add(c, true, n.V.Int("custom1") == spaceRelative, false)
				}
			}
		}
	}
	return out
}

// treeReads finds what the ID inputs of a tree's nodes may hold.
type treeReads struct {
	root   *gn.Tree
	self   *blend.Object
	sc     *blend.Scene
	inputs map[string]gn.Value
	// nodes are the nodes the output depends on, in the order they are met, used the outputs it depends on of them, and callers the group nodes among them that run each tree.
	nodes   []*gn.Node
	seen    map[*gn.Node]bool
	used    map[*gn.Socket]bool
	callers map[*gn.Tree][]*gn.Node
	// nested holds the objects in the child collections of those the last call of objects met.
	nested map[*blend.Object]bool
}

// links returns the links into s that carry a value.
func links(s *gn.Socket) []*gn.Link {
	var out []*gn.Link
	for _, l := range s.Links {
		if !l.Muted && l.From.Available {
			out = append(out, l)
		}
	}
	return out
}

// visit notes n and every node its inputs depend on; a group node depends on the group's output, and either end of a zone on the other.
func (r *treeReads) visit(n *gn.Node) {
	todo := []*gn.Node{n}
	for len(todo) > 0 {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if n == nil || r.seen[n] {
			continue
		}
		r.seen[n] = true
		if !n.Muted {
			r.nodes = append(r.nodes, n)
			if n.Group != nil {
				r.callers[n.Group] = append(r.callers[n.Group], n)
				todo = append(todo, n.Group.Out)
			}
			if n.Zone != nil {
				todo = append(todo, n.Zone.In, n.Zone.Out)
			}
		}
		for _, s := range n.Inputs {
			for _, l := range links(s) {
				r.used[l.From] = true
				todo = append(todo, l.From.Node)
			}
		}
	}
}

// objects returns the objects input key of node n may hold, or that are in a collection it may hold.
func (r *treeReads) objects(n *gn.Node, key string) []*blend.Object {
	var out []*blend.Object
	r.nested = map[*blend.Object]bool{}
	s := n.In(key)
	if s == nil {
		return nil
	}
	q := idQuery{r: r, seen: map[*gn.Socket]bool{}, met: map[*blend.Block]bool{}, found: func(t gn.Type, v blend.Value) {
		if t == gn.TObject {
			out = append(out, r.sc.Object(v))
			return
		}
		if c := r.sc.Collection(v); c != nil {
			out = append(out, c.Objects...)
			for _, cc := range v.List("children") {
				if in := r.sc.Collection(cc.Get("collection")); in != nil {
					for _, o := range in.Objects {
						r.nested[o] = true
					}
				}
			}
		}
	}}
	q.input(s)
	return out
}

// idQuery follows the links into one ID input back to the data-blocks it may hold, giving each to found once.
type idQuery struct {
	r     *treeReads
	seen  map[*gn.Socket]bool
	met   map[*blend.Block]bool
	named bool
	found func(t gn.Type, v blend.Value)
}

func (q *idQuery) value(t gn.Type, v blend.Value) {
	if (t == gn.TObject || t == gn.TCollection) && v.Valid() && !q.met[v.Block()] {
		q.met[v.Block()] = true
		q.found(t, v)
	}
}

// input follows input socket s.
func (q *idQuery) input(s *gn.Socket) {
	if q.seen[s] {
		return
	}
	q.seen[s] = true
	ls := links(s)
	if len(ls) == 0 {
		q.value(s.Type, s.ID)
	}
	for _, l := range ls {
		q.output(l.From)
	}
}

// carriers are the nodes whose ID outputs hold what one of their ID inputs does, or an object or collection in it.
var carriers = map[string]bool{"NodeReroute": true, "GeometryNodeSwitch": true, "GeometryNodeIndexSwitch": true, "GeometryNodeMenuSwitch": true, "GeometryNodeListGetItem": true, "GeometryNodeCollectionChildren": true, "GeometryNodeRepeatInput": true, "GeometryNodeRepeatOutput": true, "GeometryNodeSimulationInput": true, "GeometryNodeSimulationOutput": true, "GeometryNodeForeachGeometryElementInput": true, "GeometryNodeForeachGeometryElementOutput": true}

// output follows output socket s into its node.
func (q *idQuery) output(s *gn.Socket) {
	if q.seen[s] {
		return
	}
	q.seen[s] = true
	n, r := s.Node, q.r
	switch {
	case n.Muted || carriers[n.Idname]:
		ends := []*gn.Node{n}
		if n.Zone != nil && !n.Muted {
			ends = []*gn.Node{n.Zone.In, n.Zone.Out}
		}
		for _, e := range ends {
			for _, in := range e.Inputs {
				if in.Type == gn.TObject || in.Type == gn.TCollection {
					q.input(in)
				}
			}
		}
	case n.Idname == "NodeGroupInput":
		if n.Tree == r.root {
			v := r.inputs[s.Identifier]
			q.value(v.Type, v.ID)
			return
		}
		for _, c := range r.callers[n.Tree] {
			if in := c.In(s.Identifier); in != nil {
				q.input(in)
			}
		}
	case n.Group != nil:
		if n.Group.Out != nil {
			if in := n.Group.Out.In(s.Identifier); in != nil {
				q.input(in)
			}
		}
	default:
		if !q.names(n) {
			q.any()
		}
	}
}

// names gives the data-block node n names itself, and reports whether n is such a node.
func (q *idQuery) names(n *gn.Node) bool {
	switch n.Idname {
	case "GeometryNodeInputObject":
		q.value(gn.TObject, n.V.Get("id"))
	case "GeometryNodeInputCollection":
		q.value(gn.TCollection, n.V.Get("id"))
	case "GeometryNodeSelfObject":
		if q.r.self != nil {
			q.value(gn.TObject, q.r.self.Value)
		}
	case "GeometryNodeInputActiveCamera":
		if q.r.sc.Camera != nil {
			q.value(gn.TObject, q.r.sc.Camera.Value)
		}
	default:
		return false
	}
	return true
}

// any gives every object and collection the nodes the output depends on name, and those of the modifier's inputs.
func (q *idQuery) any() {
	if q.named {
		return
	}
	q.named = true
	for _, is := range q.r.root.Inputs {
		v := q.r.inputs[is.Identifier]
		q.value(v.Type, v.ID)
	}
	for _, n := range q.r.nodes {
		q.names(n)
		for _, s := range n.Inputs {
			if len(links(s)) == 0 {
				q.value(s.Type, s.ID)
			}
		}
	}
}
