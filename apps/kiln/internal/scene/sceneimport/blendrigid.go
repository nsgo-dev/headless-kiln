package sceneimport

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// rigidAnim is an active body of a baked rigid body world at a root of the model, whose node the simulation clip moves as the cache does.
type rigidAnim struct {
	o *blend.Object
	n *ixNode
}

// readRigid reads the scene's rigid body world into bi.rigid. A world Blender mutes simulates nothing and is left out, as is one whose cache kiln cannot read. With a baked cache, the active bodies at the model's roots play it (bi.rigidAnims) and stageRigid gives no body physics.
func (bi *blendImport) readRigid() {
	w, err := blendsim.ReadRigidWorld(bi.sc, func(p string) ([]byte, error) { return bi.sc.ReadFile(bi.sc.Value, p) })
	if err != nil {
		bi.bd.drop("rigid_body", bi.sc.Name, fmt.Sprintf("%v; the bodies keep the places the file saves them at, and the scene gives them no physics", err))
		return
	}
	if w == nil || len(w.Bodies) == 0 {
		return
	}
	if !w.Enabled {
		bi.bd.drop("rigid_body", bi.sc.Name, "the rigid body world is muted, so Blender simulates none of its bodies and the scene gives them no physics")
		return
	}
	bi.rigid = w
	if w.Cache == nil {
		return
	}
	if w.Nested {
		bi.bd.drop("rigid_body", bi.sc.Name, "the rigid body world's collection holds collections of its own, whose bodies its cache numbers in an order kiln does not know; the bodies keep the places the file saves them at")
		return
	}
	for _, b := range w.Bodies {
		n := bi.nodes[b.Object]
		if n == nil || b.Passive || b.Kinematic || !b.Enabled {
			continue
		}
		if !slices.Contains(bi.ix.roots, n) {
			bi.bd.drop("rigid_body", b.Object.Name, "the body hangs below another object, and kiln moves only the bodies at the model's roots by the baked cache; it keeps its place below its parent")
			continue
		}
		bi.rigidAnims = append(bi.rigidAnims, rigidAnim{o: b.Object, n: n})
	}
}

// poseRigid places the active bodies of a baked rigid body world where its cache has them at frame.
func (bi *blendImport) poseRigid(frame float64) {
	for _, ra := range bi.rigidAnims {
		if m, ok := bi.rigidAt(ra, frame); ok {
			ra.n.m = m
		}
	}
}

// rigidAt returns the transform the baked cache gives body ra at frame, false when it does not move it there, reporting a cache that fails to read.
func (bi *blendImport) rigidAt(ra rigidAnim, frame float64) (polymesh.Mat4, bool) {
	m, ok, err := bi.rigid.BodyTransform(ra.o, frame)
	if err != nil {
		bi.bd.drop("rigid_body", ra.o.Name, fmt.Sprintf("the baked cache at frame %g: %v; the body keeps its place", frame, err))
		return m, false
	}
	return m, ok
}

// rigidFrames returns the first and last frame the baked rigid body cache holds, false when no body plays it.
func (bi *blendImport) rigidFrames() (lo, hi int, ok bool) {
	if len(bi.rigidAnims) == 0 {
		return 0, 0, false
	}
	fs := bi.rigid.Cache.Frames()
	if len(fs) == 0 {
		return 0, 0, false
	}
	return fs[0], fs[len(fs)-1], true
}

// defaultGravity is Blender's and NSGo Game's default gravity, in Blender's frame.
var defaultGravity = [3]float64{0, 0, -9.81}

// stageRigid gives the model's root objects the rigid bodies Blender simulates them with, splitting the model into an object per root node as light links do, and adds a joint3d object for each constraint between two of them. Bodies below another object, but for the parts of a compound body, are left out and reported, as is a world whose baked cache the simulation clip plays instead. worlds holds each node's world transform in Blender's frame. The bodies and joints are scene components and objects, not part of the GLB, as scenemodel.ExportGLB does not write KHR_physics_rigid_bodies (https://github.com/nsgo-dev/nsgo-game/issues/4911).
func (bi *blendImport) stageRigid(s *BlendStage, worlds map[*ixNode]polymesh.Mat4) {
	w := bi.rigid
	if w == nil {
		return
	}
	if w.Cache != nil {
		s.drop("rigid_body", bi.sc.Name, "the rigid body world is baked, and the simulation clip plays its cache, so the scene gives its bodies no physics")
		return
	}
	if len(s.roots) == 0 {
		for _, root := range bi.ix.roots {
			if drawsBelow(root) {
				s.roots = append(s.roots, stagedRoot{node: root.name, ix: root, m: conj(root.m), layers: 1})
			}
		}
	}
	root := map[*blend.Object]int{}
	for i, r := range s.roots {
		for o, n := range bi.nodes {
			if n == r.ix {
				root[o] = i
			}
		}
	}
	parts := map[*blend.Object][]*blendsim.RigidBody{}
	for _, b := range w.Bodies {
		if p := b.Object.Parent; p != nil {
			parts[p] = append(parts[p], b)
		}
	}
	compound := func(o *blend.Object) bool {
		return slices.ContainsFunc(w.Bodies, func(b *blendsim.RigidBody) bool { return b.Object == o && b.Shape == "compound" })
	}
	staged := map[*blend.Object]bool{}
	for _, b := range w.Bodies {
		o := b.Object
		i, ok := root[o]
		if !ok {
			if o.Parent == nil || !compound(o.Parent) {
				s.drop("rigid_body", o.Name, "kiln gives rigid bodies to the model's root objects, and this one hangs below another object; the scene gives it no physics")
			}
			continue
		}
		s.roots[i].components = map[string]any{
			sceneformat.Body3DComponentName:     bi.bodyDoc(s, b),
			sceneformat.Collider3DComponentName: bi.colliderDoc(s, b, s.roots[i].ix, parts[o]),
		}
		staged[o] = !b.Passive && !b.Kinematic
	}
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	for _, rc := range w.Constraints {
		o := rc.Object
		n := bi.nodes[o]
		ia, okA := root[rc.Body1]
		ib, okB := root[rc.Body2]
		_, stagedA := staged[rc.Body1]
		_, stagedB := staged[rc.Body2]
		switch {
		case !rc.Enabled:
			s.drop("rigid_body_constraint", o.Name, "the constraint is disabled and left out")
			continue
		case rc.Body1 == nil || rc.Body2 == nil:
			s.drop("rigid_body_constraint", o.Name, "the constraint joins fewer than two bodies, which Blender leaves free, and is left out")
			continue
		case n == nil || !okA || !okB || !stagedA || !stagedB:
			s.drop("rigid_body_constraint", o.Name, "the constraint joins a body the scene gives no physics, and is left out")
			continue
		case !staged[rc.Body1] && !staged[rc.Body2]:
			s.drop("rigid_body_constraint", o.Name, "the constraint joins two bodies the simulation does not move, which NSGo Game's joints cannot, and is left out")
			continue
		}
		comp, ok := jointDoc(rc)
		if !ok {
			s.drop("rigid_body_constraint", o.Name, "the constraint of kind %s has no NSGo Game counterpart and is left out", rc.Kind)
			continue
		}
		comp["collideConnected"] = !rc.DisableCollisions
		// Blender breaks a constraint when the impulse it applies in one simulation step passes the threshold; a joint breaks on the force, that impulse over the step.
		dt := 1 / (fps * float64(max(1, w.Substeps)))
		if rc.Breaking {
			comp["breakForce"] = rc.BreakingThreshold / dt
			s.drop("rigid_body_constraint", o.Name, "the constraint breaks on an impulse of %.6g per step, which the joint takes as a force of %.6g, at Blender's %d steps per frame", rc.BreakingThreshold, rc.BreakingThreshold/dt, w.Substeps)
		}
		if rc.OverrideIterations {
			s.drop("rigid_body_constraint", o.Name, "the constraint's own %d solver iterations are left out, as NSGo Game's joints share the world's", rc.Iterations)
		}
		bi.jointDrops(s, rc, comp, dt)
		s.joints = append(s.joints, stagedJoint{name: o.Name, m: c(worlds[n]), comp: comp, a: ia, b: ib})
	}
	// NSGo Game has no per-scene 3D gravity (https://github.com/nsgo-dev/nsgo-game/issues/4909).
	g := w.Gravity
	if math.Abs(g[0]-defaultGravity[0])+math.Abs(g[1]-defaultGravity[1])+math.Abs(g[2]-defaultGravity[2]) > 1e-4 {
		s.drop("rigid_body", bi.sc.Name, "the scene's gravity (%.6g, %.6g, %.6g) is left out: NSGo Game takes gravity from the project's game.yaml (physics.gravity3D), which is (%.6g, %.6g, %.6g) in the scene's frame", g[0], g[1], g[2], g[0], g[2], -g[1])
	}
	if w.TimeScale != 1 {
		s.drop("rigid_body", bi.sc.Name, "the rigid body world's time scale %.6g is left out, as NSGo Game simulates in real time", w.TimeScale)
	}
	s.drop("rigid_body", bi.sc.Name, "Blender simulates the bodies with Bullet at %d steps per frame and %d solver iterations, NSGo Game with its own solver and fixed step, so they move only roughly as in Blender", w.Substeps, w.Iterations)
}

// drawsBelow reports whether node n or a node below it draws anything.
func drawsBelow(n *ixNode) bool {
	return len(n.draws) > 0 || slices.ContainsFunc(n.kids, drawsBelow)
}

// bodyDoc returns the body3d component of rigid body b. Blender's damping takes that fraction of a body's speed each second, which NSGo Game's damping coefficient c does as 1 / (1 + c·dt) each step, so c is -ln(1 - damping).
func (bi *blendImport) bodyDoc(s *BlendStage, b *blendsim.RigidBody) map[string]any {
	name := b.Object.Name
	kind := "dynamic"
	switch {
	case b.Kinematic:
		kind = "kinematic"
	case b.Passive:
		kind = "static"
	case !b.Enabled:
		kind = "kinematic"
		s.drop("rigid_body", name, "the body's Dynamic setting is off, so Blender moves it by its animation until it turns on; the scene keeps it kinematic")
	}
	doc := map[string]any{"kind": kind, "friction": b.Friction, "restitution": min(1, b.Restitution)}
	if kind != "dynamic" {
		return doc
	}
	damping := func(d float64) float64 {
		if d >= 1 {
			s.drop("rigid_body", name, "the body's damping %.6g stops it at once, which the scene approximates with a damping coefficient of 1000", d)
			return 1000
		}
		return -math.Log1p(-max(0, d))
	}
	doc["mass"] = b.Mass
	doc["linearDamping"] = damping(b.LinearDamping)
	doc["angularDamping"] = damping(b.AngularDamping)
	doc["allowSleep"] = b.Deactivation
	if b.StartDeactivated {
		s.drop("rigid_body", name, "the body starts awake, as NSGo Game's bodies start; Blender holds it asleep until something hits it")
	}
	if b.Restitution > 1 {
		s.drop("rigid_body", name, "the body's bounciness %.6g is held to 1, the most NSGo Game takes", b.Restitution)
	}
	return doc
}

// colliderDoc returns the collider3d component of rigid body b at root node n, in the node's frame, whose Y is Blender's Z: a box, sphere, capsule, cylinder or cone sized by the bounding box of the node's own mesh around the object's origin, a convex hull of what the node draws, the triangles of a static mesh, or the shapes of a compound's parts.
func (bi *blendImport) colliderDoc(s *BlendStage, b *blendsim.RigidBody, n *ixNode, parts []*blendsim.RigidBody) map[string]any {
	name := b.Object.Name
	if b.UseMargin {
		s.drop("rigid_body", name, "the body's collision margin %.6g is left out, as NSGo Game's shapes have none", b.Margin)
	}
	if b.Collections != 1 {
		s.drop("rigid_body", name, "the body's collision collections (0x%x) are left out, as NSGo Game's collision layers are named in the project's game.yaml; it collides with every body", b.Collections)
	}
	if b.MeshSource != 0 && (b.Shape == "mesh" || b.Shape == "convex_hull") {
		s.drop("rigid_body", name, "the body's shape takes the mesh as the GLB draws it, after its modifiers, where Blender takes it before them or after deformation alone")
	}
	switch b.Shape {
	case "convex_hull":
		if lo, hi := bounds(n); min(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]) < 1e-6 {
			// Bullet hulls a flat mesh, such as a ground plane, as thick as its margin both ways; NSGo Game's hulls need a volume.
			th := 2 * b.Margin
			if th <= 0 {
				th = 0.01
			}
			s.drop("rigid_body", name, "the body's mesh is flat, and NSGo Game hulls only meshes with a volume, so its convex hull is a box %.6g thick", th)
			x, y, z := max(hi[0]-lo[0], th), max(hi[1]-lo[1], th), max(hi[2]-lo[2], th)
			return map[string]any{"shape": "box", "width": x, "height": z, "depth": y, "offsetX": (lo[0] + hi[0]) / 2, "offsetY": (lo[2] + hi[2]) / 2, "offsetZ": -(lo[1] + hi[1]) / 2}
		}
		if len(n.kids) > 0 && slices.ContainsFunc(n.kids, drawsBelow) {
			s.drop("rigid_body", name, "the body's convex hull takes in the objects below it too, as the scene hulls the whole object")
		}
		return map[string]any{"shape": "convex"}
	case "mesh":
		// NSGo Game's trimesh colliders are static only (https://github.com/nsgo-dev/nsgo-game/issues/4910).
		if !b.Passive || b.Kinematic {
			s.drop("rigid_body", name, "NSGo Game's triangle mesh colliders are static, so the moving body's mesh shape is split into convex hulls")
			return map[string]any{"shape": "convex", "decompose": true}
		}
		return map[string]any{"shape": "trimesh"}
	case "compound":
		var shapes []map[string]any
		for _, p := range parts {
			pn := bi.nodes[p.Object]
			if pn == nil || !slices.Contains(n.kids, pn) {
				s.drop("rigid_body", p.Object.Name, "the part of the compound body does not hang right below it in the model and is left out of its shape")
				continue
			}
			var sh map[string]any
			switch p.Shape {
			case "convex_hull", "mesh":
				// A convex shape of a node hulls its mesh where the model places it.
				sh = map[string]any{"shape": "convex", "node": pn.name}
				if p.Shape == "mesh" {
					s.drop("rigid_body", p.Object.Name, "the part's mesh shape is drawn into the compound as its convex hull")
				}
			default:
				sh = primitiveDoc(p.Shape, pn, pn.m)
				if sh == nil {
					s.drop("rigid_body", p.Object.Name, "the part's %s shape is left out of the compound", p.Shape)
					continue
				}
			}
			shapes = append(shapes, sh)
		}
		if len(shapes) == 0 {
			s.drop("rigid_body", name, "the compound body has no parts below it, and the scene hulls its own mesh instead")
			return map[string]any{"shape": "convex"}
		}
		return map[string]any{"shape": "box", "shapes": shapes}
	}
	if doc := primitiveDoc(b.Shape, n, polymesh.Identity()); doc != nil {
		return doc
	}
	s.drop("rigid_body", name, "the body's %s shape has no NSGo Game counterpart, and the scene hulls its mesh instead", b.Shape)
	return map[string]any{"shape": "convex"}
}

// primitiveDoc returns a box, sphere, capsule, cylinder or cone sized by the bounding box of node n's own mesh around its origin, in the frame of its parent's node when n is a part placed by m there and in n's own when m is the identity; nil for another shape. Blender sizes the shape by that box along the object's axes, a capsule's, cylinder's and cone's height along its Z, which is the node's Y.
func primitiveDoc(shape string, n *ixNode, m polymesh.Mat4) map[string]any {
	lo, hi := bounds(n)
	t, _, sc := decompose(conj(m))
	// In the node's frame Blender's X, Y and Z are X, -Z and Y.
	x, y, z := (hi[0]-lo[0])*math.Abs(sc[0]), (hi[1]-lo[1])*math.Abs(sc[2]), (hi[2]-lo[2])*math.Abs(sc[1])
	var doc map[string]any
	switch shape {
	case "box":
		doc = map[string]any{"shape": "box", "width": x, "height": z, "depth": y}
	case "sphere":
		doc = map[string]any{"shape": "sphere", "radius": max(x, y, z) / 2}
	case "capsule", "cylinder", "cone":
		doc = map[string]any{"shape": shape, "radius": max(x, y) / 2, "height": z}
	default:
		return nil
	}
	if m != polymesh.Identity() {
		_, r, _ := decompose(conj(m))
		doc["offsetX"], doc["offsetY"], doc["offsetZ"] = t[0], t[1], t[2]
		doc["rotX"], doc["rotY"], doc["rotZ"] = r[0], r[1], r[2]
	}
	return doc
}

// bounds returns the bounding box of node n's own mesh in its object's frame, zero when it draws nothing.
func bounds(n *ixNode) (lo, hi [3]float64) {
	lo, hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range n.draws {
		for _, p := range d.mesh.pos {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
	}
	if lo[0] > hi[0] {
		return [3]float64{}, [3]float64{}
	}
	return lo, hi
}

// jointDoc returns the joint3d component of constraint c, without its bodies, in the frame of its object, whose axes the joint object keeps: a hinge turns about Blender's Z, a slider and piston move along its X. false when NSGo Game has no such joint.
func jointDoc(c *blendsim.RigidConstraint) (map[string]any, bool) {
	switch c.Kind {
	case "fixed":
		return map[string]any{"kind": "fixed"}, true
	case "point":
		return map[string]any{"kind": "ball"}, true
	case "hinge":
		doc := map[string]any{"kind": "hinge", "axisX": 0.0, "axisY": 0.0, "axisZ": 1.0}
		if c.LimitAng[2] {
			doc["limits"], doc["min"], doc["max"] = true, c.AngLower[2], c.AngUpper[2]
		}
		return doc, true
	case "slider":
		doc := map[string]any{"kind": "slider"}
		if c.LimitLin[0] {
			doc["limits"], doc["min"], doc["max"] = true, c.LinLower[0], c.LinUpper[0]
		}
		return doc, true
	case "piston", "generic", "generic_spring", "motor":
		lin, ang := make([]sceneformat.JointAxisDoc, 3), make([]sceneformat.JointAxisDoc, 3)
		axis := func(limit bool, lo, hi float64, locked bool) sceneformat.JointAxisDoc {
			switch {
			case locked || limit && lo == hi:
				return sceneformat.JointAxisDoc{Mode: "locked"}
			case limit:
				return sceneformat.JointAxisDoc{Mode: "limited", Min: lo, Max: hi}
			}
			return sceneformat.JointAxisDoc{Mode: "free"}
		}
		for i := range 3 {
			// A piston slides along and turns about its X alone.
			locked := c.Kind == "piston" && i > 0
			lin[i] = axis(c.Kind != "motor" && c.LimitLin[i], c.LinLower[i], c.LinUpper[i], locked)
			ang[i] = axis(c.Kind != "motor" && c.LimitAng[i], c.AngLower[i], c.AngUpper[i], locked)
			if c.Kind == "generic_spring" {
				if c.SpringLin[i] {
					lin[i].Drive, lin[i].Stiffness, lin[i].Damping = "position", c.StiffnessLin[i], c.DampingLin[i]
				}
				if c.SpringAng[i] {
					ang[i].Drive, ang[i].Stiffness, ang[i].Damping = "position", c.StiffnessAng[i], c.DampingAng[i]
				}
			}
		}
		return map[string]any{"kind": "sixDof", "linear": lin, "angular": ang}, true
	}
	return nil, false
}

// jointDrops reports what joint comp of constraint c approximates, and sets a motor's drives, whose most impulse per simulation step of dt seconds becomes a force.
func (bi *blendImport) jointDrops(s *BlendStage, c *blendsim.RigidConstraint, comp map[string]any, dt float64) {
	name := c.Object.Name
	if c.Kind == "generic_spring" && (slices.Contains(c.SpringLin[:], true) || slices.Contains(c.SpringAng[:], true)) {
		s.drop("rigid_body_constraint", name, "the constraint's springs pull toward where the bodies start as position drives of the same stiffness, their damping taken as a coefficient, which Blender's spring models scale differently")
	}
	if c.Kind != "motor" {
		return
	}
	lin, ang := comp["linear"].([]sceneformat.JointAxisDoc), comp["angular"].([]sceneformat.JointAxisDoc)
	if c.MotorLin {
		lin[0].Drive, lin[0].TargetVel, lin[0].MaxForce = "velocity", c.MotorLinVelocity, c.MotorLinMaxImpulse/dt
	}
	if c.MotorAng {
		ang[0].Drive, ang[0].TargetVel, ang[0].MaxForce = "velocity", c.MotorAngVelocity, c.MotorAngMaxImpulse/dt
	}
	if c.MotorLin || c.MotorAng {
		s.drop("rigid_body_constraint", name, "the motor's most impulse per step drives the joint as a force, that impulse over Blender's step")
	}
}
