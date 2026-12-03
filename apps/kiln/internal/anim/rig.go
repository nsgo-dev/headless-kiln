package anim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Props are the properties a Track may key, in channel order: position offsets, rotation offsets in degrees, scale factors.
var Props = [...]string{"pos.x", "pos.y", "pos.z", "rot.x", "rot.y", "rot.z", "scale.x", "scale.y", "scale.z"}

var propList = strings.Join(Props[:], ", ")

// What animates a node, as AnimatedBy reports it.
const (
	BySpin = "spin"
	ByKeys = "keys"
	ByIK   = "ik"
)

// Rig poses a built scene from a Spec. It owns the nodes it animates: Pose rewrites their local transforms from the rest pose every time, so a pose depends only on t.
type Rig struct {
	spec  *Spec
	nodes []animNode // every node a spin, a track or an IK chain writes, in scene document order
	index map[string]int
	ik    []ikChain // in file order
}

// animNode is one animated node and the channels that write it.
type animNode struct {
	id     string
	node   *scene3d.Node
	rest   math3d.Transform
	spin   *Spin
	tracks [len(Props)]*Track // indexed like Props; at most one per prop
	by     []string
}

// IKResult is what one IK chain did in one pose.
type IKResult struct {
	Name    string
	Dist    float32 // distance from the upper joint to the target
	Reach   float32 // upper bone length plus lower bone length
	Error   float32 // distance from the end to where the solve aimed it: the target, or the nearest point the chain can reach when Clamped
	Clamped bool    // the target is farther than Reach, or nearer than the difference of the bone lengths
	// Bend is the sine of the knee angle, signed by the side the knee bends to relative to the chain's rest-pose hinge axis (carried by the upper joint's parent). A sign change between frames is a flip; near 0 the leg is straight.
	Bend float32
}

// Compile binds spec to the built scene sc, which must not have been posed yet: each animated node's current local transform becomes its rest pose. It reports every problem as a diagnostic located in the animation file (anim-node-missing, anim-bad-prop, anim-duplicate-channel, keys-invalid, ik-chain-broken, ik-target-in-chain, scaled-joint) and leaves the channel or chain at fault out of the Rig, so the rest still poses. The Rig is nil only when sc has nothing built.
func Compile(s *Spec, sc *scene.Scene) (*Rig, []diag.Diagnostic) {
	if sc == nil || sc.Built == nil {
		return nil, nil
	}
	c := &compiler{spec: s, sc: sc, objects: sc.Built.Objects, nodes: map[string]*animNode{}}
	c.spins()
	c.tracks()
	c.chains()

	r := &Rig{spec: s, index: map[string]int{}, ik: c.ik}
	order := map[string]int{}
	for i, id := range sc.Order {
		if _, dup := order[id]; !dup {
			order[id] = i
		}
	}
	for _, n := range c.nodes {
		r.nodes = append(r.nodes, *n)
	}
	slices.SortFunc(r.nodes, func(a, b animNode) int { return order[a.id] - order[b.id] })
	for i, n := range r.nodes {
		r.index[n.id] = i
	}
	for i := range r.ik {
		r.ik[i].bindRest()
	}
	diag.Sort(c.ds)
	return r, c.ds
}

type compiler struct {
	spec    *Spec
	sc      *scene.Scene
	objects map[string]*scene3d.Node
	nodes   map[string]*animNode
	ik      []ikChain
	ds      []diag.Diagnostic
}

func (c *compiler) report(code, field, object, msg, fix string) {
	line, col := loaderr.FindField(c.spec.Data, field)
	c.ds = append(c.ds, diag.Diagnostic{
		Severity: diag.Error,
		Code:     code,
		Stage:    diag.StageAnim,
		File:     c.spec.File,
		Line:     line,
		Column:   col,
		Field:    field,
		Object:   object,
		Message:  msg,
		Fix:      fix,
	})
}

// node returns the scene node for id, reporting anim-node-missing on field when the scene has none.
func (c *compiler) node(id, field string) (*scene3d.Node, bool) {
	if n, ok := c.objects[id]; ok && n != nil {
		return n, true
	}
	msg := fmt.Sprintf("no object %q in the scene", id)
	if slices.Contains(c.sc.Skipped, id) {
		msg = fmt.Sprintf("object %q was left out of the build because it failed", id)
	}
	fix := "name an object id from the scene file"
	if near := nearest(id, c.sc.Order); near != "" {
		fix = fmt.Sprintf("the nearest id is %q", near)
	}
	c.report(diag.CodeAnimNodeMissing, field, id, msg, fix)
	return nil, false
}

// animated returns the animNode for id, creating it with the node's current local transform as its rest pose.
func (c *compiler) animated(id string, n *scene3d.Node, by string) *animNode {
	a, ok := c.nodes[id]
	if !ok {
		a = &animNode{id: id, node: n, rest: n.Local}
		c.nodes[id] = a
	}
	if !slices.Contains(a.by, by) {
		a.by = append(a.by, by)
	}
	return a
}

func (c *compiler) spins() {
	first := map[string]int{}
	for i := range c.spec.Spin {
		sp := &c.spec.Spin[i]
		field := loaderr.Path("spin", i)
		n, ok := c.node(sp.Node, loaderr.Join(field, "node"))
		if !ok {
			continue
		}
		if j, dup := first[sp.Node]; dup {
			c.report(diag.CodeAnimDuplicate, loaderr.Join(field, "node"), sp.Node, fmt.Sprintf("%q already spins (spin[%d]); a node may have one spin", sp.Node, j), "merge the two spins into one, or spin an empty parent object for the second motion")
			continue
		}
		first[sp.Node] = i
		c.animated(sp.Node, n, BySpin).spin = sp
	}
}

func (c *compiler) tracks() {
	type key struct{ node, prop string }
	first := map[key]int{}
	for i := range c.spec.Keys {
		tr := &c.spec.Keys[i]
		field := loaderr.Path("keys", i)
		prop := slices.Index(Props[:], tr.Prop)
		if prop < 0 {
			c.report(diag.CodeAnimBadProp, loaderr.Join(field, "prop"), tr.Node, fmt.Sprintf("unknown prop %q", tr.Prop), "set prop to one of "+propList)
		}
		curve := resource.Curve{Header: resource.NewHeader(resource.KindCurve), Keys: tr.Keys}
		keysOK := true
		if err := curve.Validate(); err != nil {
			keysOK = false
			e, _ := loaderr.As(err)
			f, msg, fix := loaderr.Join(field, "keys"), err.Error(), ""
			if e != nil {
				f, msg, fix = rebase(field, e.Field), e.Problem, e.Fix
			}
			c.report(diag.CodeKeysInvalid, f, tr.Node, msg, fix)
		}
		n, ok := c.node(tr.Node, loaderr.Join(field, "node"))
		if !ok || prop < 0 || !keysOK {
			continue
		}
		k := key{tr.Node, tr.Prop}
		if j, dup := first[k]; dup {
			c.report(diag.CodeAnimDuplicate, loaderr.Join(field, "prop"), tr.Node, fmt.Sprintf("%q %s is already keyed (keys[%d]); a property may have one curve", tr.Node, tr.Prop, j), "merge the keys into one curve")
			continue
		}
		first[k] = i
		c.animated(tr.Node, n, ByKeys).tracks[prop] = tr
	}
}

// rebase turns the field of a resource.Curve validation error ("keys[1].time") into a path in the animation file ("keys[3].keys[1].time").
func rebase(track, field string) string {
	if field == "" {
		return loaderr.Join(track, "keys")
	}
	if strings.HasPrefix(field, "keys") {
		return track + "." + field
	}
	return loaderr.Join(track, "keys")
}

func (c *compiler) chains() {
	for i := range c.spec.IK {
		ik := &c.spec.IK[i]
		field := loaderr.Path("ik", i)
		upper, okU := c.node(ik.Upper, loaderr.Join(field, "upper"))
		lower, okL := c.node(ik.Lower, loaderr.Join(field, "lower"))
		end, okE := c.node(ik.End, loaderr.Join(field, "end"))
		var target *scene3d.Node
		okT := true
		if ik.Target.Node != "" {
			target, okT = c.node(ik.Target.Node, loaderr.Join(field, "target"))
		}
		if !okU || !okL || !okE || !okT {
			continue
		}
		ok := true
		if lower.Parent() != upper {
			ok = false
			c.report(diag.CodeIKChainBroken, loaderr.Join(field, "lower"), ik.Lower, fmt.Sprintf("ik %q: lower %q is not a child of upper %q", ik.Name, ik.Lower, ik.Upper), "make the knee object a direct child of the hip object in the scene, or name the right objects")
		}
		if end.Parent() != lower {
			ok = false
			c.report(diag.CodeIKChainBroken, loaderr.Join(field, "end"), ik.End, fmt.Sprintf("ik %q: end %q is not a child of lower %q", ik.Name, ik.End, ik.Lower), "make the ankle object a direct child of the knee object in the scene, or name the right objects")
		}
		if ok {
			if l1 := lower.Local.Pos.Len(); l1 < minBone {
				ok = false
				c.report(diag.CodeIKChainBroken, loaderr.Join(field, "lower"), ik.Lower, fmt.Sprintf("ik %q: lower %q sits on upper %q, so the upper bone has no length", ik.Name, ik.Lower, ik.Upper), "offset the knee object from the hip object")
			}
			if l2 := end.Local.Pos.Len(); l2 < minBone {
				ok = false
				c.report(diag.CodeIKChainBroken, loaderr.Join(field, "end"), ik.End, fmt.Sprintf("ik %q: end %q sits on lower %q, so the lower bone has no length", ik.Name, ik.End, ik.Lower), "offset the ankle object from the knee object")
			}
		}
		if target != nil && (target == upper || target.IsDescendantOf(upper)) {
			ok = false
			c.report(diag.CodeIKTargetInChain, loaderr.Join(field, "target"), ik.Target.Node, fmt.Sprintf("ik %q: target %q moves with the chain it drives", ik.Name, ik.Target.Node), "target an object outside the chain's subtree, such as a foot marker on the pedal")
		}
		// The upper joint and every ancestor place the chain; the lower joint bends it. A non-uniform scale on any of them makes the bones non-rigid.
		type joint struct {
			n   *scene3d.Node
			key string // the spec field the finding is placed on
		}
		joints := []joint{{lower, "lower"}}
		for a := upper; a != nil; a = a.Parent() {
			joints = append(joints, joint{a, "upper"})
		}
		for _, j := range joints {
			if uniform(j.n.Local.Scale) {
				continue
			}
			ok = false
			what := fmt.Sprintf("joint %q", j.n.Name)
			if j.n != upper && j.n != lower {
				what = fmt.Sprintf("%q, an ancestor of joint %q,", j.n.Name, ik.Upper)
			}
			sc := j.n.Local.Scale
			c.report(diag.CodeScaledJoint, loaderr.Join(field, j.key), j.n.Name, fmt.Sprintf("ik %q: %s has non-uniform scale [%g, %g, %g]; IK needs rigid joints", ik.Name, what, sc.X, sc.Y, sc.Z), "keep joints and their ancestors unscaled (or uniformly scaled) and put the scale on a leaf child that holds the geometry")
		}
		if !ok {
			continue
		}
		c.animated(ik.Upper, upper, ByIK)
		c.animated(ik.Lower, lower, ByIK)
		c.ik = append(c.ik, ikChain{spec: ik, upper: upper, lower: lower, end: end, target: target})
	}
}

// uniform reports whether s scales all three axes alike, to a relative 1e-6.
func uniform(s math3d.Vec3) bool {
	m := max(abs32(s.X), abs32(s.Y), abs32(s.Z))
	tol := 1e-6 * m
	return abs32(s.X-s.Y) <= tol && abs32(s.Y-s.Z) <= tol
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

// Spec returns the spec the rig was compiled from.
func (r *Rig) Spec() *Spec { return r.spec }

// Animated returns the ids of the nodes the rig writes, in scene document order.
func (r *Rig) Animated() []string {
	ids := make([]string, len(r.nodes))
	for i, n := range r.nodes {
		ids[i] = n.id
	}
	return ids
}

// AnimatedBy returns what animates the node id, in the order BySpin, ByKeys, ByIK, or nil when the rig does not write it.
func (r *Rig) AnimatedBy(id string) []string {
	i, ok := r.index[id]
	if !ok {
		return nil
	}
	return slices.Clone(r.nodes[i].by)
}

// Rest returns the rest pose of the animated node id, its local transform when Compile ran.
func (r *Rig) Rest(id string) (math3d.Transform, bool) {
	i, ok := r.index[id]
	if !ok {
		return math3d.Transform{}, false
	}
	return r.nodes[i].rest, true
}

// Reset puts every animated node back in its rest pose.
func (r *Rig) Reset() {
	for i := range r.nodes {
		r.nodes[i].node.SetLocal(r.nodes[i].rest)
	}
}

// Pose sets the scene to its pose at time t and returns one IKResult per IK chain, in file order. It is pure in t: every animated node is rebuilt from its rest pose, so the result never depends on earlier calls. Per node, Pos = rest.Pos + position offsets, Rot = rest.Rot · R_keys · R_spin with R_keys = Rz·Ry·Rx of the keyed degree offsets (math3d.Quat.Mul applies its argument first, so the spin turns about the node's local rest axis), and Scale = rest.Scale ⊙ factors; then the IK chains are solved in file order.
func (r *Rig) Pose(t float64) []IKResult {
	return r.pose(t, nil)
}

// pose is Pose with the spin angles optionally overridden: spinDeg, when not nil, gives each spin's angle in degrees in place of Spin.DegreesAt(t). The loop-seam check uses it to compare the end of a clip with its start modulo each spin's symmetry.
func (r *Rig) pose(t float64, spinDeg func(*Spin) float64) []IKResult {
	for i := range r.nodes {
		n := &r.nodes[i]
		deg := 0.0
		if n.spin != nil {
			if spinDeg != nil {
				deg = spinDeg(n.spin)
			} else {
				deg = n.spin.DegreesAt(t)
			}
		}
		n.node.SetLocal(n.at(t, deg))
	}
	res := make([]IKResult, len(r.ik))
	for i := range r.ik {
		res[i] = r.ik[i].solve()
	}
	return res
}

// at returns the node's local transform at time t, with its spin (if any) at spinDeg degrees.
func (n *animNode) at(t, spinDeg float64) math3d.Transform {
	l := n.rest
	var v [len(Props)]float32
	var has [len(Props)]bool
	for p, tr := range n.tracks {
		if tr != nil {
			v[p], has[p] = tr.Eval(t), true
		}
	}
	if has[0] || has[1] || has[2] {
		l.Pos = l.Pos.Add(math3d.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	if has[3] || has[4] || has[5] {
		rx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, radians(float64(v[3])))
		ry := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, radians(float64(v[4])))
		rz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, radians(float64(v[5])))
		l.Rot = l.Rot.Mul(rz.Mul(ry).Mul(rx))
	}
	if n.spin != nil {
		l.Rot = l.Rot.Mul(spinQuat(*n.spin, spinDeg))
	}
	if has[6] || has[7] || has[8] {
		f := math3d.Vec3{X: 1, Y: 1, Z: 1}
		if has[6] {
			f.X = v[6]
		}
		if has[7] {
			f.Y = v[7]
		}
		if has[8] {
			f.Z = v[8]
		}
		l.Scale = l.Scale.Mul(f)
	}
	return l
}

// spinQuat returns the rotation by deg degrees about the spin's local axis.
func spinQuat(s Spin, deg float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{X: s.Axis[0], Y: s.Axis[1], Z: s.Axis[2]}, radians(deg))
}

// radians converts degrees to float32 radians, multiplying in float64.
func radians(deg float64) float32 { return float32(deg * math.Pi / 180) }

// nearest returns the candidate closest to s by edit distance, or "" when there is none.
func nearest(s string, candidates []string) string {
	best, bestD := "", 0
	for _, c := range candidates {
		if d := editDistance(strings.ToLower(s), strings.ToLower(c)); best == "" || d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b, in bytes.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
