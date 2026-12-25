package gn

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Simulation zones and Bake nodes, as files saved from Blender 5.2 evaluate them. A simulation zone keeps its items from one frame to the next: at the start frame its zone runs once on the Simulation Input node's items with a Delta Time of zero, at each later frame once more on the items the last frame left, Delta Time the seconds between them, and before the start frame the input items pass through unchanged; Skip passes the items on without running the zone. A field item is stored on the first geometry item, on the item's domain, and read back from there. Without a bake, the modifier is evaluated at every frame from the scene's start frame (or the bake's own start) to the frame asked for, so each step sees the scene at its own frame: an importer evaluates it at the frames NextStep names, with the inputs, objects and geometry of each, and the state it keeps there (blend.Modifier.Keep) carries over. Evaluated on its own, the steps take all but the frame from the frame asked for. A zone whose bake holds frames reads the last baked frame at or before the one asked for, and passes its inputs through before the bake's first frame; a Bake node reads its bake at every frame, the nearest baked frame outside its range, and passes its items through when it has no bake.

// simRun is what one evaluation of a modifier shares across the frames it steps: each simulation zone's state after the last frame it ran, by its output node's path, and the modifier's bakes.
type simRun struct {
	states map[string]*simState
	bakes  map[int32]*Bake
	mats   []*blend.Material
	// frame is the frame the run went up to and before the states it had before that frame, for one kept in blend.Modifier.Memo.
	frame  float64
	before map[string]*simState
}

// simKey is the key in blend.Modifier.Memo of the run of object's modifier.
type simKey struct {
	object   *blend.Object
	modifier string
}

// simStart is the key in blend.Modifier.Memo of the frame the simulations of object's modifier step from.
type simStart simKey

// stepsFrom returns the frame the simulation zones of md, modifier of o whose tree is t, step from when one has no baked frames (simulationSteps), and false when none steps.
func stepsFrom(t *Tree, bakes map[int32]*Bake, start int) (int, bool) {
	if !simulationSteps(t, bakes, start) {
		return 0, false
	}
	for _, b := range bakes {
		if b.Custom {
			start = min(start, b.Start)
		}
	}
	return start, true
}

// NextStep returns the first frame modifier md of o must be evaluated at, each frame after it in turn, for its simulation zones to reach the scene's frame: the one after the last frame it kept its state at, or the first. It is false for a modifier that does not step, whose zones have bakes or that has none.
func NextStep(o *blend.Object, md blend.Modifier) (int, bool) {
	group := md.Value.Get("node_group")
	if md.Memo == nil || md.Scene == nil || !group.Valid() {
		return 0, false
	}
	key := simStart{o, md.Name}
	from, seen := md.Memo[key].(*int)
	if !seen {
		if t, err := ReadTree(group); err == nil {
			if f, ok := stepsFrom(t, readBakes(o, md), md.Scene.FrameStart); ok {
				from = &f
			}
		}
		md.Memo[key] = from
	}
	if from == nil {
		return 0, false
	}
	if run, ok := md.Memo[simKey{o, md.Name}].(*simRun); ok && run.frame <= md.Scene.Frame {
		return int(run.frame) + 1, true
	}
	return *from, true
}

// simState is a simulation zone's items after frame.
type simState struct {
	frame float64
	items map[string]Value
}

// simStep is one run of a simulation zone: the seconds since the last and the items it starts from, by identifier.
type simStep struct {
	dt    float32
	items map[string]Value
}

// simRange is the scene's frame range and frame rate, the frame alone for no scene.
func (e *Env) simRange() (start, end int, fps float64) {
	if e.Scene == nil {
		f := int(math.Floor(e.Frame))
		return f, f, 24
	}
	fps = e.Scene.FPS
	if fps <= 0 {
		fps = 24
	}
	return e.Scene.FrameStart, e.Scene.FrameEnd, fps
}

// zoneItems returns the values of the item inputs of node n in frame f, by identifier, without Skip.
func zoneItems(f *frame, n *Node) (map[string]Value, error) {
	out := map[string]Value{}
	for _, s := range ItemSockets(n.Inputs) {
		if s.Identifier == "Skip" {
			continue
		}
		v, err := f.input(s)
		if err != nil {
			return nil, err
		}
		out[s.Identifier] = v
	}
	return out, nil
}

// setItems sets each item output of the node to the value of its identifier.
func (x *Exec) setItems(items map[string]Value) {
	for _, o := range ItemSockets(x.Node.Outputs) {
		if v, ok := items[o.Identifier]; ok {
			if c, ok := v.Convert(o.Type); ok {
				x.outs[o] = c
			}
		}
	}
}

// path names node n in frame f by the identifiers of the group nodes it is inside, so a group used twice keeps two states.
func (f *frame) path(n *Node) string {
	var b strings.Builder
	for g := f; g != nil; g = g.parent {
		if g.group != nil {
			fmt.Fprintf(&b, "%d/", g.group.V.Int("identifier"))
		}
	}
	fmt.Fprintf(&b, "%d", n.V.Int("identifier"))
	return b.String()
}

// nestedRef returns the id tree t gives the node of identifier node, and for a group node the id inner names inside its group (inner < 0 for any), as its nested node references list them.
func nestedRef(t *Tree, node int64, inner int64) (int64, bool) {
	for _, r := range t.V.Elems("nested_node_refs") {
		p := r.Sub("path")
		if p.Int("node_id") == node && (inner < 0 || p.Int("id_in_node") == inner) {
			return r.Int("id"), true
		}
	}
	return 0, false
}

// bake returns the modifier's bake of node n in frame f, through the group nodes it is inside; nil for none.
func (f *frame) bake(n *Node) *Bake {
	run := f.env.sim
	if run == nil || len(run.bakes) == 0 {
		return nil
	}
	id, ok := nestedRef(f.tree, n.V.Int("identifier"), -1)
	for g := f; ok; g = g.parent {
		if g.parent == nil {
			return run.bakes[int32(id)]
		}
		if g.group != nil {
			id, ok = nestedRef(g.parent.tree, g.group.V.Int("identifier"), id)
		}
	}
	return nil
}

// bakeRange is the frames a bake on disk is searched over.
func (e *Env) bakeRange(b *Bake) (lo, hi int) {
	lo, hi, _ = e.simRange()
	if b.Custom {
		lo, hi = b.Start, b.End
	}
	return lo, hi
}

// simulationOutput runs the node's simulation zone for the frame being evaluated, or reads its bake.
func simulationOutput(x *Exec) error {
	z := x.Node.Zone
	if z == nil {
		return nil
	}
	f := x.f
	start, _, fps := x.Env.simRange()
	if b := f.bake(x.Node); b != nil {
		lo, hi := x.Env.bakeRange(b)
		m, ok, missing, err := b.State(x.Env.Frame, false, lo, hi)
		if err != nil {
			return err
		}
		if !missing {
			if !ok {
				items, err := zoneItems(f, z.In)
				if err != nil {
					return err
				}
				x.setItems(items)
				return nil
			}
			var mats []*blend.Material
			if x.Env.sim != nil {
				mats = x.Env.sim.mats
			}
			items, err := b.Values(m, ItemSockets(x.Node.Outputs), mats)
			if err != nil {
				return err
			}
			x.setItems(items)
			return nil
		}
		if b.Custom {
			start = b.Start
		}
	}
	frame := x.Env.Frame
	if frame < float64(start) {
		items, err := zoneItems(f, z.In)
		if err != nil {
			return err
		}
		x.setItems(items)
		return nil
	}
	key := f.path(x.Node)
	var prev *simState
	if x.Env.sim != nil {
		prev = x.Env.sim.states[key]
	}
	if prev != nil && prev.frame == frame {
		x.setItems(prev.items)
		return nil
	}
	step := &simStep{}
	if prev == nil || prev.frame > frame || frame == float64(start) {
		items, err := zoneItems(f, z.In)
		if err != nil {
			return err
		}
		step.items = items
	} else {
		step.items, step.dt = prev.items, float32((frame-prev.frame)/fps)
	}
	sf := newFrame(f.env, f.tree, f, nil)
	sf.zone, sf.sim = z, step
	skip := false
	if s := x.Node.In("Skip"); s != nil {
		v, err := sf.input(s)
		if err != nil {
			return err
		}
		if v.Field != nil && v.Field.IsSingle() {
			skip = v.Field.Value().Bool(0)
		}
	}
	next := step.items
	if !skip {
		var err error
		if next, err = zoneItems(sf, x.Node); err != nil {
			return err
		}
	}
	next, err := storeFieldItems(x.Node, next)
	if err != nil {
		return err
	}
	if x.Env.sim != nil {
		x.Env.sim.states[key] = &simState{frame: frame, items: next}
	}
	x.setItems(next)
	return nil
}

// storeFieldItems stores each item of the simulation output node n that is a field that varies on the first geometry item, on the item's domain, and replaces it with the field that reads it back, as a simulation keeps fields from one frame to the next.
func storeFieldItems(n *Node, items map[string]Value) (map[string]Value, error) {
	var geo *Socket
	for _, s := range ItemSockets(n.Inputs) {
		if s.Type == TGeometry {
			geo = s
			break
		}
	}
	domains := map[string]Domain{}
	for _, it := range n.V.Get("storage").Elems("items") {
		domains[fmt.Sprintf("Item_%d", it.Int("identifier"))] = Domain(it.Int("attribute_domain"))
	}
	out := map[string]Value{}
	var g *Geometry
	for id, v := range items {
		out[id] = v
		if v.Field == nil || v.Field.IsSingle() || geo == nil {
			continue
		}
		if g == nil {
			g = items[geo.Identifier].Geometry
			if g == nil {
				g = &Geometry{}
			}
		}
		d := domains[id]
		name := NewAnonymous("simulation")
		ng := g.Copy()
		for _, c := range g.Components() {
			if c.Size(d) == 0 {
				continue
			}
			a, err := NewContext(c, d).EvalFull(v.Field)
			if err != nil {
				return nil, err
			}
			nc := CopyComponent(c)
			nc.Attrs().Set(&Attribute{Name: name, Domain: d, DataType: DataTypeOf(v.Type), Data: a})
			ng = ng.Replace(nc)
		}
		g = ng
		out[id] = FieldValue(FromInput(v.Type, NamedInput{Name: name, Type: v.Type}))
	}
	if g != nil {
		out[geo.Identifier] = GeometryValue(g)
	}
	return out, nil
}

// simulationInput is the value output s of the zone's Simulation Input node gives in a run of the zone: Delta Time or the item of s's identifier, zero outside a run.
func (f *frame) simulationInput(s *Socket) (Value, error) {
	if f.sim == nil || f.zone == nil || s.Node != f.zone.In {
		return ZeroValue(s.Type), nil
	}
	if s.Identifier == "Delta Time" {
		return FieldValue(Single(FloatValue(f.sim.dt))), nil
	}
	if v, ok := f.sim.items[s.Identifier]; ok {
		if c, ok := v.Convert(s.Type); ok {
			return c, nil
		}
	}
	return ZeroValue(s.Type), nil
}

// bakeNode passes its items through, or reads them from its bake when it has one.
func bakeNode(x *Exec) error {
	if b := x.f.bake(x.Node); b != nil {
		lo, hi := x.Env.bakeRange(b)
		m, ok, _, err := b.State(x.Env.Frame, true, lo, hi)
		if err != nil {
			return err
		}
		if ok {
			var mats []*blend.Material
			if x.Env.sim != nil {
				mats = x.Env.sim.mats
			}
			items, err := b.Values(m, ItemSockets(x.Node.Outputs), mats)
			if err != nil {
				return err
			}
			x.setItems(items)
			return nil
		}
	}
	items, err := zoneItems(x.f, x.Node)
	if err != nil {
		return err
	}
	x.setItems(items)
	return nil
}

// simulationSteps reports whether tree t, or a group it runs, has a simulation zone whose bake holds no frames, so the modifier must be evaluated at every frame up to the one asked for.
func simulationSteps(t *Tree, bakes map[int32]*Bake, lo int) bool {
	var walk func(t *Tree, wrap func(int64) (int64, bool), seen map[*Tree]bool) bool
	walk = func(t *Tree, wrap func(int64) (int64, bool), seen map[*Tree]bool) bool {
		if seen[t] {
			return false
		}
		seen[t] = true
		defer delete(seen, t)
		for _, n := range t.Nodes {
			switch {
			case n.Idname == "GeometryNodeSimulationOutput":
				id, ok := nestedRef(t, n.V.Int("identifier"), -1)
				if ok {
					id, ok = wrap(id)
				}
				if !ok || !bakes[int32(id)].hasFrames(lo) {
					return true
				}
			case n.Group != nil:
				gid := n.V.Int("identifier")
				inner := func(id int64) (int64, bool) {
					outer, ok := nestedRef(t, gid, id)
					if !ok {
						return 0, false
					}
					return wrap(outer)
				}
				if walk(n.Group, inner, seen) {
					return true
				}
			}
		}
		return false
	}
	return walk(t, func(id int64) (int64, bool) { return id, true }, map[*Tree]bool{})
}

// hasFrames reports whether the bake holds frames it can read: packed ones, or on disk the frame a simulation starts at, lo or the bake's own start.
func (b *Bake) hasFrames(lo int) bool {
	if b == nil {
		return false
	}
	if _, ok := b.frames(); ok {
		return true
	}
	if b.Custom {
		lo = b.Start
	}
	return b.has(lo)
}
