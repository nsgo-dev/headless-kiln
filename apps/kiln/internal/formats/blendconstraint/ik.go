package blendconstraint

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// IK constraint flags (bKinematicConstraint.flag).
const (
	ikTail     = 1
	ikRotation = 2
	ikStretch  = 16
	ikLocation = 32
)

// ikSolverITaSC is bPose.iksolver for the iTaSC solver.
const ikSolverITaSC = 1

// Pose bone IK flags (bPoseChannel.ikflag): an axis locked, or limited, for IK.
const (
	ikLockX  = 1
	ikLockY  = 2
	ikLockZ  = 4
	ikLimitX = 8
	ikLimitY = 16
	ikLimitZ = 32
)

// ikBone is a pose bone's IK settings: its locked and limited axes, its limits in radians, each axis's stiffness and how much it stretches.
type ikBone struct {
	flag     int64
	min, max vec3
	stiff    vec3
	stretch  float64
}

func readIKBone(pc blend.Value) ikBone {
	b := ikBone{flag: pc.Int("ikflag"), stretch: pc.Float("ikstretch")}
	copy(b.min[:], pc.Floats("limitmin"))
	copy(b.max[:], pc.Floats("limitmax"))
	copy(b.stiff[:], pc.Floats("stiffness"))
	return b
}

// ikChain is the chain of bones the IK constraint c on bone b turns, root first: b and its parents (just its parents without Use Tail), as many as the chain count or all of them for 0.
func ikChain(b *blend.Bone, c *Constraint) []*blend.Bone {
	n := int(c.Data.Int("rootbone"))
	start := b
	if c.Data.Int("flag")&ikTail == 0 {
		start = b.Parent
	}
	var chain []*blend.Bone
	for p := start; p != nil; p = p.Parent {
		chain = append([]*blend.Bone{p}, chain...)
		if n > 0 && len(chain) == n {
			break
		}
	}
	return chain
}

// The ways a bone of an IK chain turns, by the axes it has locked.
const (
	jointBall   = iota // all three axes: a rotation vector applied to the current pose
	jointSwing         // Y locked: a turn about the current X and Z axes, its twist about Y taken out again
	jointEulerX        // Z locked: a turn about X then the twist about Y, accumulated from the start
	jointEulerZ        // X locked: a turn about Z then the twist about Y, accumulated from the start
	jointAxis          // one axis free
	jointFixed         // every axis locked
)

// ikJoint is one bone of a chain being solved: its rotation and head in the armature's space, how far it has stretched (1 at the start) and the settings it turns by.
type ikJoint struct {
	b       *blend.Bone
	set     ikBone
	rot     mat3
	head    vec3
	stretch float64
	scale   vec3    // the pose matrix's axis lengths at the start
	length  float64 // the bone's length at the start
	kind    int
	axis    int  // the free axis of a jointAxis, the swing axis of a jointEuler
	acc     vec3 // the swing and twist a jointSwing or jointEuler has turned since the start
	limited bool
	restRot mat3 // the bone's rest rotation in the armature's space, for its limits
	// swingHit and twistHit tell whether the last step's limits held the swing or the twist back.
	swingHit, twistHit bool
	// hold, when set, makes the next step keep the swing a limit held and turn the twist from where it was.
	hold *ikHold
}

func (j *ikJoint) tail() vec3 {
	return j.head.add(j.rot.col(1).scale(j.length * j.stretch))
}

func (j *ikJoint) matrix() blend.Mat4 {
	return compose(j.head, j.rot, j.scale.scale(j.stretch))
}

// ikDOF is one column of the Jacobian: a turn of joint j about axis 0 to 2, or its stretch (3), weighted by w.
type ikDOF struct {
	j, axis int
	w       float64
}

const (
	ikStep      = 0.8         // the share of each solved step the solver takes
	ikMaxAngle  = math.Pi / 4 // the largest turn of any joint in one step
	ikMinIters  = 12
	ikTolerance = 1e-3 // the largest turn, in radians, of a step that ends the solve
	ikStretchTo = 1e-5 // the largest stretch of a step that ends the solve
)

// ik turns the chain of bones ending at its owner so the owner's tail (with Use Tail) or the tail of its parent (without) reaches the target, matching Blender's standard IK solver as observed through bpy. The solver follows Buss and Kim's selectively damped least squares ("Selectively Damped Least Squares for Inverse Kinematics", 2005): each iteration solves the Jacobian of the end point by every free axis of every bone, turning about its own axes through its head, for the error to the target clamped to a quarter of the chain's mean bone length (less with stretching bones), each singular component clamped by its own limit, then takes 0.8 of the step. It runs for at least 12 iterations and stops once no bone turns more than 1e-3 radians (stretches more than 1e-5), or after the constraint's iteration count. A bone's stiffness weighs its axis's column by the square root of 1 minus it and its turn by 1 minus it; its stretch adds a column along its axis, weighted alike by the stretch (at least 0.1) squared; its locked axes change how it turns. With Rotation, the end bone's rotation still to turn (its axis times the sine of its angle) is a second block of the error, each bone axis's column turning it by that axis, the position block measured in spans of the chain and each block weighed by the square root of its weight; selectively damped least squares then sums each block's norms as Buss and Kim do for several end effectors. A bone's IK limits hold its swing or its twist where it reaches them, and the other joints take up what they hold back (ikLimitHold). A pole target first turns the chain so its end points at the target and its root's X axis, turned by the pole angle about its Y axis, faces the pole. Influence moves the target toward where the end point starts and its rotation toward the end bone's; with a pole, the chain is solved in full and each bone's transform from its parent blended by the influence instead.
func ik(x *solveCtx) (blend.Mat4, bool) {
	o, b := x.owner.o, x.owner.b
	d := x.c.Data
	flag := d.Int("flag")
	locOn, rotOn := flag&ikLocation != 0, flag&ikRotation != 0
	if b == nil || len(x.tars) == 0 || !x.valid[0] || !locOn && !rotOn {
		return x.own, false
	}
	chain := ikChain(b, x.c)
	if len(chain) == 0 {
		return x.own, false
	}
	tail := flag&ikTail != 0
	aw := x.sv.world(o)
	awi := invert(aw)
	ownStart := awi.Mul(x.world)
	// Blender solves each IK chain as it reaches the chain's root, so a chain rooted higher up that runs through this one's root is solved first, and this one starts where it left the bones; the bones that chain solved below this one keep their poses.
	if b.Parent != nil {
		oldParent := x.sv.bone(o, b.Parent)
		if x.sv.ikSolveAbove(o, chain[0], x.c) {
			if m, ok := x.sv.pose.Bones[o][b.Name]; ok && tail {
				ownStart = m
			} else {
				ownStart = x.sv.bone(o, b.Parent).Mul(invert(oldParent)).Mul(ownStart)
			}
		}
	}
	settings := x.sv.s.ikBones[o]
	stretchOn := flag&ikStretch != 0
	joints := make([]*ikJoint, len(chain))
	// starts holds each bone's pose before the solve.
	starts := make([]blend.Mat4, len(chain))
	for i, c := range chain {
		m := ownStart
		if !tail || i < len(chain)-1 {
			m = x.sv.bone(o, c)
		}
		starts[i] = m
		j := &ikJoint{b: c, set: settings[c.Name], rot: normalized3(m), head: translation(m), stretch: 1, scale: axisLengths(m)}
		j.length = c.Length * j.scale[1]
		if !stretchOn {
			j.set.stretch = 0
		}
		j.kind, j.axis = jointKind(j.set.flag)
		j.limited = j.set.flag&(ikLimitX|ikLimitY|ikLimitZ) != 0
		if j.limited && i == 0 {
			r := c.Rest
			if c.Parent != nil {
				r = x.sv.bone(o, c.Parent).Mul(restLocal(c))
			}
			j.restRot = normalized3(r)
		}
		joints[i] = j
	}
	last := joints[len(joints)-1]
	lastStart := last.matrix()
	// A bone with a locked axis turns from its rest: its locked turns are dropped and its free ones kept, read as a swing and a twist from the rest. A bone locked on all three axes but stretching keeps its pose.
	for i, j := range joints {
		if j.set.flag&(ikLockX|ikLockY|ikLockZ) == 0 || j.kind == jointFixed && j.set.stretch > 0 {
			continue
		}
		var rest mat3
		if i == 0 {
			r := j.b.Rest
			if j.b.Parent != nil {
				r = x.sv.bone(o, j.b.Parent).Mul(restLocal(j.b))
			}
			rest = normalized3(r)
		} else {
			p := joints[i-1]
			rest = p.rot.mul(normalized3(p.b.Rest).transpose()).mul(normalized3(j.b.Rest))
		}
		rot := rest.mul(j.fromRest(rest.transpose().mul(j.rot)))
		turn := rot.mul(j.rot.transpose())
		for _, c := range joints[i+1:] {
			c.rot = turn.mul(c.rot)
			c.head = j.head.add(turn.apply(c.head.sub(j.head)))
		}
		j.rot = rot
	}
	effector := func() vec3 { return last.tail() }

	// The chain's length with the gaps between its unconnected bones, which scales the stretch columns and the step. A bone that stretches adds to the bones the step is shared by, unless it only stretches, locked on all three axes.
	span := 0.0
	stretching := 0
	for i, j := range joints {
		span += j.length
		if i > 0 {
			span += j.head.sub(joints[i-1].tail()).length()
		}
		if j.set.stretch > 0 && j.kind != jointFixed {
			stretching++
		}
	}
	maxStep := span / float64(2*(len(joints)+stretching))

	goal := translation(awi.Mul(x.tarWorld[0]))
	pole, hasPole := x.sv.ikPole(x.c)
	// Without a pole, influence moves the target toward where the end point starts, and turns its rotation toward the end bone's; with one, the chain is solved in full and each bone's transform from its parent blended from where it started by the influence.
	blendLocal := hasPole && x.inf < 1
	if x.inf < 1 && !blendLocal {
		goal = effector().lerp(goal, x.inf)
	}
	if hasPole {
		ikPoleAlign(joints, effector(), goal, transformPoint(awi, pole), d.Float("poleangle"))
	}

	goalRot := normalized3(awi.Mul(x.tarWorld[0]))
	if x.inf < 1 && !blendLocal {
		goalRot = quatMat(slerp(matQuat(last.rot), matQuat(goalRot), x.inf))
	}
	// The position and the rotation are each a block of the error and the Jacobian, the position measured in spans of the chain, each block weighed by the square root of its weight.
	var blocks []int
	var wPos, wRot float64
	if locOn {
		blocks = append(blocks, 0)
		wPos = math.Sqrt(max(d.Float("weight"), 0.01))
	}
	if rotOn {
		blocks = append(blocks, 1)
		wRot = math.Sqrt(max(d.Float("orientweight"), 0.01))
	}
	iters := int(d.Int("iterations"))
	if iters <= 0 {
		iters = 500
	}
	var dofs []ikDOF
	var cols []vec6
	var weights []float64
	for it := 1; it <= iters; it++ {
		e := effector()
		var err vec6
		if locOn {
			p := goal.sub(e)
			if l := p.length(); l > maxStep {
				p = p.scale(maxStep / l)
			}
			err.set(0, p.scale(wPos/span))
		}
		if rotOn {
			// The rotation still to turn, as its axis times the sine of its angle.
			r := last.rot.transpose().mul(goalRot)
			err.set(1, last.rot.apply(vec3{r[5] - r[7], r[6] - r[2], r[1] - r[3]}.scale(wRot/2)))
		}
		dofs, cols, weights = dofs[:0], cols[:0], weights[:0]
		for ji, j := range joints {
			for a := range 3 {
				if j.set.flag&(ikLockX<<a) != 0 {
					continue
				}
				w := 1 - j.set.stiff[a]
				if w <= 0 {
					continue
				}
				ax := j.turnAxis(a, it == 1)
				var c vec6
				c.set(0, ax.cross(e.sub(j.head)).scale(wPos/span))
				c.set(1, ax.scale(wRot))
				dofs = append(dofs, ikDOF{j: ji, axis: a, w: w})
				cols = append(cols, c.scale(math.Sqrt(w)))
				weights = append(weights, w)
			}
			if j.set.stretch > 0 && locOn {
				w := math.Pow(max(j.set.stretch, 0.1), 2)
				var c vec6
				c.set(0, j.rot.col(1).scale(wPos*math.Sqrt(w)))
				dofs = append(dofs, ikDOF{j: ji, axis: 3, w: w})
				cols = append(cols, c)
				weights = append(weights, w)
			}
		}
		if len(dofs) == 0 {
			break
		}
		step := sdls(cols, err, weights, blocks)
		for k := range step {
			step[k] *= ikStep
		}
		ikStretchFloor(joints, dofs, cols, weights, step, err, span, wPos, blocks)
		ikLimitHold(joints, dofs, cols, weights, step, err, span, blocks)
		turns := make([]vec3, len(joints))
		stretches := make([]float64, len(joints))
		maxTurn, maxStretch := 0.0, 0.0
		for k, dof := range dofs {
			v := step[k]
			if dof.axis == 3 {
				stretches[dof.j] = v
				maxStretch = max(maxStretch, math.Abs(v))
			} else {
				turns[dof.j][dof.axis] = v
				maxTurn = max(maxTurn, math.Abs(v))
			}
		}
		ikApply(joints, turns, stretches, span)
		if it >= ikMinIters && maxTurn < ikTolerance && maxStretch < ikStretchTo {
			break
		}
	}

	solved := make([]blend.Mat4, len(joints))
	for i, j := range joints {
		solved[i] = j.matrix()
	}
	if blendLocal {
		parent := identity()
		if chain[0].Parent != nil {
			parent = x.sv.bone(o, chain[0].Parent)
		}
		start, end := parent, parent
		for i := range solved {
			local := interpolate(invert(start).Mul(starts[i]), invert(end).Mul(solved[i]), x.inf)
			start, end = starts[i], solved[i]
			solved[i] = parent.Mul(local)
			parent = solved[i]
		}
	}
	// Every bone of the chain but the owner takes its solved pose; the owner returns as the result, following the chain's last bone without Use Tail.
	for i, c := range chain {
		if tail && i == len(chain)-1 {
			break
		}
		x.sv.setBone(o, c, solved[i])
	}
	own := solved[len(solved)-1]
	if !tail {
		own = own.Mul(invert(lastStart)).Mul(ownStart)
	}
	return x.toOwn(aw.Mul(own)), true
}

// ikSolveAbove poses the owners of the IK constraints on o other than c whose chains run through root from a bone above it, solving those chains, and tells whether there were any.
func (sv *solver) ikSolveAbove(o *blend.Object, root *blend.Bone, c *Constraint) bool {
	names := make([]string, 0, len(sv.s.Bones[o]))
	for name := range sv.s.Bones[o] {
		names = append(names, name)
	}
	sort.Strings(names)
	found := false
	for _, name := range names {
		ob := boneNamed(o, name)
		if ob == nil || sv.bbusy[ref{o: o, b: ob}] {
			continue
		}
		for _, d := range sv.s.Bones[o][name] {
			if d == c || d.Kind != "ik" || d.Off {
				continue
			}
			chain := ikChain(ob, d)
			if len(chain) == 0 || chain[0] == root || !slices.Contains(chain, root) {
				continue
			}
			sv.bone(o, ob)
			found = true
			break
		}
	}
	return found
}

// ikMinLength is the shortest a stretching bone gets, as a share of the chain's span.
const ikMinLength = 1e-3

// ikStretchFloor holds each stretching bone that the step would shrink below ikMinLength of the span at that length, and solves the step of the other joints again for the error that leaves.
func ikStretchFloor(joints []*ikJoint, dofs []ikDOF, cols []vec6, weights, step []float64, err vec6, span, wPos float64, blocks []int) {
	held := make([]bool, len(dofs))
	heldAny := false
	for k, dof := range dofs {
		if dof.axis != 3 {
			continue
		}
		j := joints[dof.j]
		floor := ikMinLength * span / j.length
		if j.stretch+step[k]*span/j.length < floor {
			held[k], heldAny = true, true
			step[k] = (floor - j.stretch) * j.length / span
			err.set(0, err.get(0).sub(j.rot.col(1).scale(wPos*step[k])))
		}
	}
	if !heldAny {
		return
	}
	var keep []int
	var kc []vec6
	var kw []float64
	for k := range dofs {
		if !held[k] {
			keep = append(keep, k)
			kc = append(kc, cols[k])
			kw = append(kw, weights[k])
		}
	}
	if len(keep) == 0 {
		return
	}
	again := sdls(kc, err, kw, blocks)
	for i, k := range keep {
		step[k] = ikStep * again[i]
	}
}

// vec6 is a column of the Jacobian or the error: the position block, then the rotation block.
type vec6 [6]float64

func (v *vec6) set(block int, b vec3) { copy(v[3*block:], b[:]) }
func (v vec6) get(block int) vec3     { return vec3{v[3*block], v[3*block+1], v[3*block+2]} }
func (v vec6) scale(s float64) vec6 {
	for i := range v {
		v[i] *= s
	}
	return v
}

func jointKind(flag int64) (int, int) {
	lx, ly, lz := flag&ikLockX != 0, flag&ikLockY != 0, flag&ikLockZ != 0
	switch {
	case !lx && !ly && !lz:
		return jointBall, 0
	case ly && !lx && !lz:
		return jointSwing, 0
	case lz && !lx && !ly:
		return jointEulerX, 0
	case lx && !ly && !lz:
		return jointEulerZ, 2
	case lx && ly && lz:
		return jointFixed, 0
	}
	for a := range 3 {
		if flag&(ikLockX<<a) == 0 {
			return jointAxis, a
		}
	}
	return jointFixed, 0
}

// turnAxis is the axis, in the armature's space, whose Jacobian column stands for turning joint j by its axis a: its current axis, but for the swing axis of a jointEuler after the first iteration, which turns before the twist accumulated since the start. In the first iteration Blender takes a jointEuler's current swing axis too, though the step still turns it before its twist, as bpy probes of posed bones show.
func (j *ikJoint) turnAxis(a int, first bool) vec3 {
	if (j.kind == jointEulerX || j.kind == jointEulerZ) && a != 1 && !first {
		return j.rot.mul(axisRot(1, -j.acc[1])).mul(axisRot(a, -j.acc[a])).col(a)
	}
	return j.rot.col(a)
}

// fromRest is the rotation from its rest that joint j starts the solve with, given the rotation r it is posed with: r's swing and twist with its locked parts dropped, which also sets the swing and twist it accumulates from.
func (j *ikJoint) fromRest(r mat3) mat3 {
	sw := swingOf(r.col(1))
	tw := rotVecMat(sw).transpose().mul(r)
	twist := math.Atan2(tw[6], tw[0])
	// A free X or Z keeps its angle of r read as turns about X, then Y, then Z (r = X·Y·Z), and a free Y the twist.
	ex, ez := math.Atan2(-r[7], r[8]), math.Atan2(-r[3], r[0])
	switch j.kind {
	case jointSwing:
		j.acc = vec3{sw[0], 0, sw[2]}
		return rotVecMat(j.acc)
	case jointEulerX:
		j.acc = vec3{ex, twist, 0}
		return axisRot(0, ex).mul(axisRot(1, twist))
	case jointEulerZ:
		j.acc = vec3{0, twist, ez}
		return axisRot(2, ez).mul(axisRot(1, twist))
	case jointAxis:
		return axisRot(j.axis, [3]float64{ex, twist, ez}[j.axis])
	}
	return ident3()
}

// ikApply turns and stretches the chain's joints by one step, root first, each carrying the bones below it.
func ikApply(joints []*ikJoint, turns []vec3, stretches []float64, span float64) {
	var prevOld mat3
	var prevHead vec3
	var prevStretch float64
	for i, j := range joints {
		oldRot, oldHead, oldStretch := j.rot, j.head, j.stretch
		if i > 0 {
			p := joints[i-1]
			// The parent's turn, by the inverse of its old rotation rather than the transpose since a rotation read from Blender's single-precision matrices is not quite orthonormal, with the child's axes made unit length again so that drift does not build up over the iterations.
			carry := p.rot.mul(inverse3(prevOld))
			j.rot = carry.mul(j.rot)
			for c := range 3 {
				j.rot.setCol(c, j.rot.col(c).normalized())
			}
			j.head = p.head.add(carry.apply(j.head.sub(prevHead)).scale(p.stretch / prevStretch))
		}
		if stretches[i] != 0 {
			j.stretch += stretches[i] * span / j.length
		}
		if !j.limited {
			j.rot = j.rot.mul(j.turn(turns[i]))
		} else {
			rest := j.restRot
			if i > 0 {
				p := joints[i-1]
				rest = p.rot.mul(normalized3(p.b.Rest).transpose()).mul(normalized3(j.b.Rest))
			}
			if h := j.hold; h != nil {
				// A held swing keeps the swing the limit left and turns the twist on from where it was; a held twist keeps the twist and turns the swing by the step's X and Z.
				swing, twist := h.swing, h.twist
				if !h.swingHeld {
					swing, _ = swingTwist(rest.transpose().mul(j.rot).mul(rotVecMat(vec3{turns[i][0], 0, turns[i][2]})))
				}
				if !h.twistHeld {
					twist += turns[i][1]
				}
				j.rot = rest.mul(rotVecMat(swing)).mul(axisRot(1, twist))
				j.hold = nil
			} else {
				j.rot = j.rot.mul(j.turn(turns[i]))
			}
			var r mat3
			r, j.swingHit, j.twistHit = j.set.limit(rest.transpose().mul(j.rot))
			j.rot = rest.mul(r)
		}
		prevOld, prevHead, prevStretch = oldRot, oldHead, oldStretch
	}
}

// turn is the rotation, in the joint's own axes, of one step's turn t by each axis, and keeps its accumulated swing and twist.
func (j *ikJoint) turn(t vec3) mat3 {
	switch j.kind {
	case jointSwing:
		old := rotVecMat(j.acc)
		y := old.mul(rotVecMat(vec3{t[0], 0, t[2]})).col(1)
		j.acc = swingOf(y)
		return old.transpose().mul(rotVecMat(j.acc))
	case jointEulerX, jointEulerZ:
		a := j.axis
		if j.kind == jointEulerX {
			a = 0
		}
		old := axisRot(a, j.acc[a]).mul(axisRot(1, j.acc[1]))
		j.acc[a] += t[a]
		j.acc[1] += t[1]
		return old.transpose().mul(axisRot(a, j.acc[a])).mul(axisRot(1, j.acc[1]))
	case jointAxis:
		return axisRot(j.axis, t[j.axis])
	case jointFixed:
		return ident3()
	}
	return rotVecMat(t)
}

// rotVecMat is the rotation by rotation vector v.
func rotVecMat(v vec3) mat3 {
	l := v.length()
	if l < 1e-15 {
		return ident3()
	}
	return axisAngle(v.scale(1/l), l)
}

// swingOf is the rotation vector, about an axis in the XZ plane, that turns the Y axis onto y without twisting it.
func swingOf(y vec3) vec3 {
	ax := vec3{y[2], 0, -y[0]}
	s := ax.length()
	if s < 1e-12 {
		return vec3{}
	}
	return ax.scale(math.Atan2(s, y[1]) / s)
}

// limit clamps the rotation r of a bone from its rest to its IK limits: its twist about Y, and its swing (the rotation turning Y without twist) by the X and Z parts of the swing's quaternion, sin(angle/2) times its axis, against the sines of the half limits, within the ellipse of both when both are limited. What a limit holds back, Blender's solver spreads over the other joints, as ikLimitHold does.
func (s ikBone) limit(r mat3) (mat3, bool, bool) {
	sw := swingOf(r.col(1))
	tw := rotVecMat(sw).transpose().mul(r)
	twist := math.Atan2(tw[6], tw[0])
	twistHit := false
	if s.flag&ikLimitY != 0 {
		t := min(max(twist, s.min[1]), s.max[1])
		twistHit = t != twist
		twist = t
	}
	angle := sw.length()
	half := 0.5
	if angle > 1e-15 {
		half = math.Sin(angle/2) / angle
	}
	q := sw.scale(half)
	q0 := q
	lo := func(a int) float64 { return math.Sin(s.min[a] / 2) }
	hi := func(a int) float64 { return math.Sin(s.max[a] / 2) }
	lx, lz := s.flag&ikLimitX != 0, s.flag&ikLimitZ != 0
	switch {
	case lx && lz:
		ax, az := hi(0), hi(2)
		if q[0] < 0 {
			ax = -lo(0)
		}
		if q[2] < 0 {
			az = -lo(2)
		}
		if ax <= 0 || az <= 0 {
			if ax <= 0 {
				q[0] = 0
			}
			if az <= 0 {
				q[2] = 0
			}
		} else if e := (q[0]/ax)*(q[0]/ax) + (q[2]/az)*(q[2]/az); e > 1 {
			q = q.scale(1 / math.Sqrt(e))
		}
	case lx:
		q[0] = min(max(q[0], lo(0)), hi(0))
	case lz:
		q[2] = min(max(q[2], lo(2)), hi(2))
	}
	sw = vec3{}
	if l := q.length(); l > 1e-15 {
		sw = q.scale(2 * math.Asin(min(l, 1)) / l)
	}
	return rotVecMat(sw).mul(axisRot(1, twist)), q != q0, twistHit
}

// ikPoleAlign turns the chain about its root so the end point e points at the goal, then about the line from the root to the goal until the root bone's X axis, turned by the pole angle about its Y axis, faces the pole.
func ikPoleAlign(joints []*ikJoint, e, goal, pole vec3, angle float64) {
	root := joints[0].head
	toGoal := goal.sub(root)
	if toGoal.length() < 1e-12 || e.sub(root).length() < 1e-12 {
		return
	}
	axis := toGoal.normalized()
	turnAll := func(r mat3) {
		for _, j := range joints {
			j.rot = r.mul(j.rot)
			j.head = root.add(r.apply(j.head.sub(root)))
		}
	}
	turnAll(rotationBetween(e.sub(root).normalized(), axis))
	flat := func(v vec3) vec3 { return v.sub(axis.scale(v.dot(axis))).normalized() }
	r0 := joints[0].rot
	have := flat(axisAngle(r0.col(1), -angle).apply(r0.col(0)))
	want := flat(pole.sub(root))
	turnAll(axisAngle(axis, math.Atan2(have.cross(want).dot(axis), have.dot(want))))
}

// sdls is one step of selectively damped least squares (Buss and Kim, 2005) for the Jacobian whose columns are cols, each already scaled by the square root of its weight, and the error e, both of the blocks given (0 the position, 1 the rotation): each singular component of the pseudo-inverse solution is scaled by each column's weight, or by the component's limit over its largest entry times the square root of that entry's weight where that is smaller, the limit taking the sum of the component's lengths in each block over its spread through the columns' lengths in each block, and the whole step is clamped to the largest turn.
func sdls(cols []vec6, e vec6, weights []float64, blocks []int) []float64 {
	n := len(cols)
	m := 3 * len(blocks)
	row := func(k int) int { return 3*blocks[k/3] + k%3 }
	// The singular value decomposition of the Jacobian by one-sided Jacobi rotations of its transpose's columns, one for each row of the blocks.
	a := make([][]float64, m)
	for k := range m {
		a[k] = make([]float64, n)
		for j, c := range cols {
			a[k][j] = c[row(k)]
		}
	}
	u := make([][]float64, m) // u[k] is the k-th left singular vector, by row
	for k := range m {
		u[k] = make([]float64, m)
		u[k][k] = 1
	}
	for range 60 {
		rotated := false
		for p := range m - 1 {
			for q := p + 1; q < m; q++ {
				var alpha, beta, gamma float64
				for j := range n {
					alpha += a[p][j] * a[p][j]
					beta += a[q][j] * a[q][j]
					gamma += a[p][j] * a[q][j]
				}
				if math.Abs(gamma) <= 1e-15*math.Sqrt(alpha*beta) || gamma == 0 {
					continue
				}
				rotated = true
				zeta := (beta - alpha) / (2 * gamma)
				t := 1 / (math.Abs(zeta) + math.Sqrt(1+zeta*zeta))
				if zeta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(1+t*t)
				s := c * t
				for j := range n {
					ap, aq := a[p][j], a[q][j]
					a[p][j], a[q][j] = c*ap-s*aq, s*ap+c*aq
				}
				for r := range m {
					up, uq := u[p][r], u[q][r]
					u[p][r], u[q][r] = c*up-s*uq, s*up+c*uq
				}
			}
		}
		if !rotated {
			break
		}
	}
	blockLen := func(v func(r int) float64, b int) float64 {
		s := 0.0
		for r := 3 * b; r < 3*b+3; r++ {
			s += v(r) * v(r)
		}
		return math.Sqrt(s)
	}
	rho := make([]float64, n)
	for j, c := range cols {
		for b := range len(blocks) {
			rho[j] += blockLen(func(r int) float64 { return c[row(r)] }, b)
		}
	}
	out := make([]float64, n)
	phi := make([]float64, n)
	for k := range m {
		sigma := 0.0
		for j := range n {
			sigma += a[k][j] * a[k][j]
		}
		sigma = math.Sqrt(sigma)
		// A column left at rounding noise, such as the end bone's twist once every other axis is held, moves nothing in Blender.
		if sigma < 1e-6 {
			continue
		}
		spread := 0.0
		for j := range n {
			spread += math.Abs(a[k][j]/sigma) * rho[j]
		}
		spread /= sigma
		size := 0.0
		for b := range len(blocks) {
			size += blockLen(func(r int) float64 { return u[k][r] }, b)
		}
		limit := min(1, size/spread) * ikMaxAngle
		coef := 0.0
		for r := range m {
			coef += u[k][r] * e[row(r)]
		}
		coef /= sigma
		largest := 0.0
		for j := range n {
			phi[j] = coef * a[k][j] / sigma
			largest = max(largest, math.Abs(phi[j])*math.Sqrt(weights[j]))
		}
		for j := range n {
			f := weights[j]
			if largest > 0 {
				f = min(f, limit/largest)
			}
			out[j] += phi[j] * f
		}
	}
	largest := 0.0
	for _, v := range out {
		largest = max(largest, math.Abs(v))
	}
	if largest > ikMaxAngle {
		for j := range out {
			out[j] *= ikMaxAngle / largest
		}
	}
	return out
}

// ikPole is the world location of c's pole target, if it has one.
func (sv *solver) ikPole(c *Constraint) (vec3, bool) {
	d := c.Data
	ob := sv.s.object(d.Deref("poletar"))
	if ob == nil {
		return vec3{}, false
	}
	r := ref{o: ob}
	if name := d.String("polesubtarget"); name != "" {
		if r.b = boneNamed(ob, name); r.b == nil {
			return vec3{}, false
		}
	}
	return translation(sv.refWorld(r, 0)), true
}

// ikWarnings reports the settings of the IK constraint c on bone of o that kiln approximates.
func (s *Stacks) ikWarnings(o *blend.Object, bone, owner string, c *Constraint) {
	flag := c.Data.Int("flag")
	if s.itasc[o] {
		s.warn(owner, fmt.Sprintf("the ik constraint %q is solved by iTaSC, which kiln approximates with the standard solver", c.Name))
	}
	b := boneNamed(o, bone)
	if b == nil {
		return
	}
	var limited, locked, partial []string
	limits := 0
	chain := ikChain(b, c)
	for i, cb := range chain {
		set := s.ikBones[o][cb.Name]
		if i > 0 && (!cb.InheritsFully() || cb.NoLocalLocation) {
			partial = append(partial, cb.Name)
		}
		// A bone's swing (its X and Z) and its twist (its Y) are each one limit a step can reach.
		if set.flag&(ikLimitX|ikLimitZ) != 0 {
			limits++
		}
		if set.flag&ikLimitY != 0 {
			limits++
		}
		if set.flag&(ikLimitX|ikLimitY|ikLimitZ) != 0 {
			limited = append(limited, cb.Name)
		}
		// Kiln follows Blender's first iterations of a bone locked on all three axes that stretches, but drifts from it over the later ones.
		if set.flag&(ikLockX|ikLockY|ikLockZ) == ikLockX|ikLockY|ikLockZ && flag&ikStretch != 0 && set.stretch > 0 {
			locked = append(locked, cb.Name)
		}
	}
	if len(partial) > 0 {
		s.warn(owner, fmt.Sprintf("the ik constraint %q turns bones that do not inherit their parent's rotation and scale fully or read their location in their parent's axes (%s), which kiln solves as if they inherited fully", c.Name, strings.Join(partial, ", ")))
	}
	if len(locked) > 0 {
		s.warn(owner, fmt.Sprintf("the ik constraint %q stretches bones locked on all three axes (%s), which kiln approximates", c.Name, strings.Join(locked, ", ")))
	}
	if limits > 1 {
		s.warn(owner, fmt.Sprintf("the ik constraint %q turns bones with several IK limits (%s), which kiln follows exactly while each step reaches one of them and approximates when a step reaches more", c.Name, strings.Join(limited, ", ")))
	}
}

// ikShareWarnings reports IK constraints whose chains branch apart from a shared root, which Blender does not solve one after the other as kiln does. Chains one inside the other, such as an IK constraint on a bone and one on its parent, Blender solves as kiln does, the parent's first and the child's from where it left the bones.
func (s *Stacks) ikShareWarnings() {
	for _, o := range s.sc.Objects {
		bones := s.Bones[o]
		type ikRef struct {
			c     *Constraint
			owner string
			chain map[string]bool
			root  string
		}
		var refs []ikRef
		names := make([]string, 0, len(bones))
		for name := range bones {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			b := boneNamed(o, name)
			for _, c := range bones[name] {
				if c.Kind != "ik" || c.Off || b == nil {
					continue
				}
				chain := ikChain(b, c)
				if len(chain) == 0 {
					continue
				}
				set := map[string]bool{}
				for _, cb := range chain {
					set[cb.Name] = true
				}
				refs = append(refs, ikRef{c: c, owner: o.Name + ":" + name, chain: set, root: chain[0].Name})
			}
		}
		for i := range refs {
			for k := i + 1; k < len(refs); k++ {
				// Chains rooted apart are solved one after the other from the higher root down, as Blender solves them, and so are chains one inside the other.
				if refs[k].root != refs[i].root || within(refs[i].chain, refs[k].chain) || within(refs[k].chain, refs[i].chain) {
					continue
				}
				for name := range refs[i].chain {
					if refs[k].chain[name] {
						s.warn(refs[k].owner, fmt.Sprintf("the ik constraint %q branches apart from %q after sharing bones with it, which kiln solves one after the other and Blender otherwise, so it is approximated", refs[k].c.Name, refs[i].c.Name))
						break
					}
				}
			}
		}
	}
}

// within tells whether every bone of chain a is in chain b.
func within(a, b map[string]bool) bool {
	for name := range a {
		if !b[name] {
			return false
		}
	}
	return true
}

// ikLimitHold spreads what the limits hold back over the other joints, as Blender's solver does: a step that takes a joint past a limit leaves its swing (its X and Z) or its twist (its Y) where the limit holds it, and the step of the joints and parts still free is solved again for the error that leaves, until no other limit is reached. It sets the holds the step is then applied with. This matches Blender exactly while a step reaches one limit; when it reaches several, which Blender holds first depends on more than kiln has found, and kiln holds them root first, a twist before a swing.
func ikLimitHold(joints []*ikJoint, dofs []ikDOF, cols []vec6, weights, step []float64, err vec6, span float64, blocks []int) {
	holds := make([]*ikHold, len(joints))
	held := make([]bool, len(dofs))
	for range 2*len(joints) + 1 {
		turns := make([]vec3, len(joints))
		stretches := make([]float64, len(joints))
		for k, dof := range dofs {
			if dof.axis == 3 {
				stretches[dof.j] = step[k]
			} else {
				turns[dof.j][dof.axis] = step[k]
			}
		}
		trial := make([]*ikJoint, len(joints))
		for i, j := range joints {
			c := *j
			c.hold = holds[i]
			trial[i] = &c
		}
		ikApply(trial, turns, stretches, span)
		more := false
		for i, j := range joints {
			t := trial[i]
			if !j.limited || j.kind != jointBall {
				continue
			}
			h := holds[i]
			swingNew := t.swingHit && (h == nil || !h.swingHeld)
			twistNew := t.twistHit && (h == nil || !h.twistHeld)
			if !swingNew && !twistNew {
				continue
			}
			// One part is held at a time, the root's first and a twist before a swing, and the step solved again before the next.
			if more {
				continue
			}
			swingNew = swingNew && !twistNew
			more = true
			rest0, restT := j.restRot, j.restRot
			carry := ident3()
			if i > 0 {
				rest0 = joints[i-1].rot.mul(normalized3(joints[i-1].b.Rest).transpose()).mul(normalized3(j.b.Rest))
				restT = trial[i-1].rot.mul(normalized3(trial[i-1].b.Rest).transpose()).mul(normalized3(j.b.Rest))
				carry = trial[i-1].rot.mul(inverse3(joints[i-1].rot))
			}
			swT, twT := swingTwist(restT.transpose().mul(t.rot))
			sw0, tw0 := swingTwist(rest0.transpose().mul(j.rot))
			if h == nil {
				h = &ikHold{swing: sw0, twist: tw0}
				holds[i] = h
			}
			if swingNew {
				h.swing, h.swingHeld = swT, true
			}
			if twistNew {
				h.twist, h.twistHeld = twT, true
			}
			// The held parts' turns, as the step's turn of each axis, take their share of the error out.
			actual := rotVecOf(carry.mul(j.rot).transpose().mul(t.rot))
			for k, dof := range dofs {
				if dof.j != i || dof.axis == 3 || held[k] {
					continue
				}
				if dof.axis == 1 && !twistNew || dof.axis != 1 && !swingNew {
					continue
				}
				held[k] = true
				step[k] = actual[dof.axis]
				c := cols[k].scale(1 / math.Sqrt(dof.w))
				for r := range err {
					err[r] -= c[r] * step[k]
				}
			}
		}
		if !more {
			break
		}
		var keep []int
		var kc []vec6
		var kw []float64
		for k := range dofs {
			if !held[k] {
				keep = append(keep, k)
				kc = append(kc, cols[k])
				kw = append(kw, weights[k])
			}
		}
		if len(keep) == 0 {
			break
		}
		again := sdls(kc, err, kw, blocks)
		for i, k := range keep {
			step[k] = ikStep * again[i]
		}
	}
	for i, j := range joints {
		j.hold = holds[i]
	}
}

// ikHold is a joint's swing, as a rotation vector from its rest, and its twist: those a limit held it at, or those it had before the step for a part still free.
type ikHold struct {
	swing                vec3
	twist                float64
	swingHeld, twistHeld bool
}

// swingTwist splits rotation r from a bone's rest into its swing, as a rotation vector, and its twist about Y.
func swingTwist(r mat3) (vec3, float64) {
	sw := swingOf(r.col(1))
	tw := rotVecMat(sw).transpose().mul(r)
	return sw, math.Atan2(tw[6], tw[0])
}

// rotVecOf is the rotation vector of rotation r.
func rotVecOf(r mat3) vec3 {
	q := matQuat(r) // w first, never negative
	v := vec3{q[1], q[2], q[3]}
	s := v.length()
	if s < 1e-15 {
		return vec3{}
	}
	return v.scale(2 * math.Atan2(s, q[0]) / s)
}
