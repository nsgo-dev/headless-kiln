package authormeshislands

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Viewmodel node names, which engines look up.
const (
	ViewmodelCameraBone = "ViewmodelCamera"
	ViewmodelSocket     = "socket_weapon"
	ViewmodelSight      = "socket_sight"
	ViewmodelLeftIK     = "ik_hand_l"
	ViewmodelWeaponNode = "Weapon"
	ViewmodelArmsNode   = "ViewmodelArms"
	// ViewmodelWeaponGrip is the node of a weapon model that the right hand's socket holds.
	ViewmodelWeaponGrip = "socket_grip"
)

// Viewmodel defaults: a typical shooter's first-person framing, in metres and degrees.
var (
	DefaultViewmodelHip   = [3]float64{0.12, -0.11, -0.28}
	DefaultViewmodelSight = [3]float64{0, 0.07, 0.04}
	DefaultViewmodelGrip  = [3]float64{0, -0.03, 0.14}
)

const (
	DefaultViewmodelCut         = 0.35
	DefaultViewmodelFOV         = 54
	DefaultViewmodelADSDistance = 0.25
	DefaultViewmodelForegrip    = "socket_foregrip"
	DefaultViewmodelFPS         = 30
	viewmodelNear               = 0.01
)

// ViewmodelOptions configures BuildViewmodel. Zero values take the defaults above.
type ViewmodelOptions struct {
	// Shoulders keeps the clavicles and cuts across them instead of across the upper arms.
	Shoulders bool
	// Cut is how far along the first kept bone, from 0 to 1, the arms are cut off.
	Cut float64
	// Eye overrides the eye position in the model's frame.
	Eye *[3]float64
	// FOV is the vertical field of view hint in degrees.
	FOV float64
	// Hip is where the weapon socket sits in camera space when the weapon is held at the hip.
	Hip *[3]float64
	// Sight is the sight point in socket space (+Z along the barrel, +Y up); a weapon's socket_sight node overrides it.
	Sight *[3]float64
	// ADSDistance is how far in front of the eye the sight sits when aiming down it.
	ADSDistance float64
	// Weapon is an optional weapon .glb whose socket_grip node goes to the right hand's socket.
	Weapon []byte
	// Grip names the weapon node the left hand holds (default socket_foregrip).
	Grip string
	// Reload adds a placeholder reload clip.
	Reload bool
	// FPS is the clips' sample rate.
	FPS int
}

// ViewmodelClip reports one generated clip and how closely the hands kept to their targets.
type ViewmodelClip struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	Loop     bool    `json:"loop"`
	// RightError and LeftError are the largest distances in metres between each hand and its target over the clip.
	RightError float64 `json:"rightError"`
	LeftError  float64 `json:"leftError"`
}

// ViewmodelWeapon reports the weapon attached at the socket.
type ViewmodelWeapon struct {
	Triangles int    `json:"triangles"`
	GripNode  string `json:"gripNode,omitempty"`
	LeftGrip  string `json:"leftGripNode,omitempty"`
	SightNode string `json:"sightNode,omitempty"`
}

// ViewmodelReport describes a built viewmodel.
type ViewmodelReport struct {
	Source string `json:"source"`
	// Eye is the camera bone's position in the source model's frame.
	Eye       [3]float64 `json:"eye"`
	Joints    []string   `json:"joints"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	// SeamLoops counts the capped cuts; OpenEdges the boundary edges left open because the source had them.
	SeamLoops int `json:"seamLoops"`
	OpenEdges int `json:"openEdges"`
	// Sight and Grip are the sight point and the left hand's grip in socket space.
	Sight  [3]float64       `json:"sight"`
	Grip   [3]float64       `json:"grip"`
	Weapon *ViewmodelWeapon `json:"weapon,omitempty"`
	Clips  []ViewmodelClip  `json:"clips"`
	// ADSSightError is how far the sight sits off the camera's forward axis when aiming, in metres.
	ADSSightError float64  `json:"adsSightError"`
	FOV           float64  `json:"fovHint"`
	Near          float64  `json:"near"`
	EngineNotes   []string `json:"engineNotes"`
	Notes         []string `json:"notes,omitempty"`
}

// viewmodelEngineNotes are how an engine should draw the viewmodel, in the report since glTF has no place for them.
var viewmodelEngineNotes = []string{
	"render the arms and weapon in their own pass or layer with a camera at the FOV hint, after the world, clearing depth first so they never clip into walls",
	"turn shadow casting off on the viewmodel meshes; let them receive light and shadow from the world",
	"parent ViewmodelCamera to the player camera at zero offset; its -Z is forward",
	"drive the left hand with two-bone IK to ik_hand_l when the weapon changes; the clips already bake it",
}

// vmArm is one side's chain in the output skeleton and its hand's hold.
type vmArm struct {
	upper, lower, hand int
	pole               vmV
	// palm is the palm centre in the hand's frame.
	palm vmV
	// hold is the hand's world rotation in the hip pose.
	hold vmQ
}

// vmRig is the output skeleton: joint 0 is the camera bone, the rest in parent-first order.
type vmRig struct {
	names  []string
	parent []int
	// handR is the right hand's joint, which carries the weapon socket.
	handR int
	bind  []vmXf
	local []vmXf
	world []vmXf
}

func (r *vmRig) fk() {
	for j := range r.local {
		if r.parent[j] < 0 {
			r.world[j] = r.local[j]
		} else {
			r.world[j] = r.world[r.parent[j]].Mul(r.local[j])
		}
	}
}

func (r *vmRig) Reset() {
	for j := range r.bind {
		if r.parent[j] < 0 {
			r.local[j] = r.bind[j]
		} else {
			r.local[j] = r.bind[r.parent[j]].inv().Mul(r.bind[j])
		}
	}
	r.fk()
}

func (r *vmRig) setWorldRot(j int, q vmQ) {
	pq := vmIdentity.q
	if r.parent[j] >= 0 {
		pq = r.world[r.parent[j]].q
	}
	r.local[j].q = QuatNormalize(vmQMul(vmQConj(pq), q))
	r.fk()
}

// solve turns the arm's upper and lower bones so the hand joint reaches target, bending the elbow toward the pole, then sets the hand's rotation; it returns how far the hand ends from the target.
func (r *vmRig) Solve(a vmArm, target vmXf) float64 {
	A, B, C := r.world[a.upper].t, r.world[a.lower].t, r.world[a.hand].t
	l1, l2 := vmLen(vmSub(B, A)), vmLen(vmSub(C, B))
	toT := vmSub(target.t, A)
	d := math.Max(math.Abs(l1-l2)+1e-6, math.Min(vmLen(toT), l1+l2-1e-6))
	dir := vmNorm(toT)
	if dir == (vmV{}) {
		dir = vmNorm(vmSub(C, A))
	}
	cosA := math.Max(-1, math.Min(1, (l1*l1+d*d-l2*l2)/(2*l1*d)))
	elbow := vmAdd(A, vmAdd(vmScale(dir, l1*cosA), vmScale(vmOrtho(a.pole, dir, vmV{0, -1, 0}), l1*math.Sqrt(1-cosA*cosA))))
	r.setWorldRot(a.upper, QuatNormalize(vmQMul(vmQFromTo(vmSub(B, A), vmSub(elbow, A)), r.world[a.upper].q)))
	B, C = r.world[a.lower].t, r.world[a.hand].t
	r.setWorldRot(a.lower, QuatNormalize(vmQMul(vmQFromTo(vmSub(C, B), vmSub(target.t, B)), r.world[a.lower].q)))
	r.setWorldRot(a.hand, target.q)
	return vmLen(vmSub(r.world[a.hand].t, target.t))
}

// BuildViewmodel turns a rigged humanoid .glb facing +Z (or, when glb is nil, template arms) into a first-person viewmodel: the arms cut off and capped, the skeleton re-rooted under a camera bone at the eye, a weapon socket on the right hand with the sight and the left hand's IK target under it, and idle, walk, ads_in, ads and optionally reload clips.
func BuildViewmodel(glb []byte, o ViewmodelOptions) ([]byte, ViewmodelReport, error) {
	var rep ViewmodelReport
	if o.Cut == 0 {
		o.Cut = DefaultViewmodelCut
	}
	if o.FOV == 0 {
		o.FOV = DefaultViewmodelFOV
	}
	if o.ADSDistance == 0 {
		o.ADSDistance = DefaultViewmodelADSDistance
	}
	if o.FPS == 0 {
		o.FPS = DefaultViewmodelFPS
	}
	if o.Grip == "" {
		o.Grip = DefaultViewmodelForegrip
	}
	switch {
	case o.Cut <= 0 || o.Cut >= 1:
		return nil, rep, fmt.Errorf("cut must lie between 0 and 1, got %g", o.Cut)
	case o.FOV <= 0 || o.FOV >= 180:
		return nil, rep, fmt.Errorf("fov must lie between 0 and 180 degrees, got %g", o.FOV)
	case o.ADSDistance <= 0:
		return nil, rep, fmt.Errorf("ads distance must be positive, got %g", o.ADSDistance)
	case o.FPS < 1 || o.FPS > 240:
		return nil, rep, fmt.Errorf("fps must be 1 to 240, got %d", o.FPS)
	}
	var src *vmSource
	if glb == nil {
		src = vmTemplateSource()
		rep.Source = "template"
	} else {
		var err error
		if src, err = vmLoadSource(glb); err != nil {
			return nil, rep, err
		}
		rep.Source = "model"
	}
	for _, d := range src.dropped {
		rep.Notes = append(rep.Notes, "dropped the model's "+d)
	}

	// The eye: given, between the eyes, or ahead of and above the head joint.
	var eye vmV
	el, okL := src.slots["eye_l"]
	er, okR := src.slots["eye_r"]
	switch {
	case o.Eye != nil:
		eye = *o.Eye
	case okL && okR:
		eye = vmScale(vmAdd(src.joints[el].bind.t, src.joints[er].bind.t), 0.5)
	default:
		h, err := src.slot("head")
		if err != nil {
			return nil, rep, fmt.Errorf("%w; give the eye with -eye", err)
		}
		eye = vmAdd(src.joints[h].bind.t, vmV{0, 0.08, 0.09})
	}
	rep.Eye = RoundVec3(eye)
	// Camera space: the eye at the origin looking down -Z, the character's right toward +X.
	toCam := vmXf{t: eye, q: vmQAxis(vmV{0, 1, 0}, math.Pi)}.inv()

	// Each side's chain starts at its clavicle or upper arm and keeps every joint below.
	children := make([][]int, len(src.joints))
	for j, jt := range src.joints {
		if jt.parent >= 0 {
			children[jt.parent] = append(children[jt.parent], j)
		}
	}
	sideOf := slices.Repeat([]int{-1}, len(src.joints))
	var planes [2]struct{ p, n vmV }
	var slotJoint [2]map[string]int
	for side, sfx := range []string{"_r", "_l"} {
		slotJoint[side] = map[string]int{}
		for _, s := range []string{"upper_arm", "lower_arm", "hand"} {
			j, err := src.slot(s + sfx)
			if err != nil {
				return nil, rep, err
			}
			slotJoint[side][s] = j
		}
		root, next := slotJoint[side]["upper_arm"], slotJoint[side]["lower_arm"]
		if o.Shoulders {
			if sh, ok := src.slots["shoulder"+sfx]; ok {
				root, next = sh, slotJoint[side]["upper_arm"]
			} else if side == 0 {
				rep.Notes = append(rep.Notes, "the rig has no shoulder bones, so the arms are cut at the upper arms")
			}
		}
		var mark func(j int)
		mark = func(j int) {
			sideOf[j] = side
			for _, c := range children[j] {
				mark(c)
			}
		}
		mark(root)
		a, b := toCam.Point(src.joints[root].bind.t), toCam.Point(src.joints[next].bind.t)
		planes[side].n = vmNorm(vmSub(b, a))
		planes[side].p = vmLerp(a, b, o.Cut)
	}
	if sideOf[slotJoint[0]["hand"]] != 0 || sideOf[slotJoint[1]["hand"]] != 1 {
		return nil, rep, errors.New("the rig's hands are not below its upper arms")
	}

	// Move the mesh to camera space and cut it.
	prims := make([]vmPrim, len(src.prims))
	for i, p := range src.prims {
		q := p
		q.pos, q.nrm = make([]vmV, len(p.pos)), make([]vmV, len(p.nrm))
		for v := range p.pos {
			q.pos[v], q.nrm[v] = toCam.Point(p.pos[v]), vmQRot(toCam.q, p.nrm[v])
		}
		prims[i] = q
	}
	cut := vmCutArms(prims, sideOf, planes)
	if len(cut.prims) == 0 {
		return nil, rep, errors.New("no triangles are weighted to the arms")
	}
	rep.SeamLoops, rep.OpenEdges = cut.seamLoops, cut.openEdges

	// The output skeleton: the camera bone, then the kept joints parents first.
	kept := []int{}
	for j := range src.joints {
		if sideOf[j] >= 0 {
			kept = append(kept, j)
		}
	}
	depth := func(j int) int {
		d := 0
		for p := src.joints[j].parent; p >= 0 && sideOf[p] >= 0; p = src.joints[p].parent {
			d++
		}
		return d
	}
	slices.SortStableFunc(kept, func(a, b int) int { return depth(a) - depth(b) })
	out := map[int]int{}
	rig := &vmRig{names: []string{ViewmodelCameraBone}, parent: []int{-1}, bind: []vmXf{vmIdentity}}
	for _, j := range kept {
		out[j] = len(rig.names)
		parent := 0
		if p := src.joints[j].parent; p >= 0 && sideOf[p] >= 0 {
			parent = out[p]
		}
		rig.names = append(rig.names, src.joints[j].name)
		rig.parent = append(rig.parent, parent)
		rig.bind = append(rig.bind, toCam.Mul(src.joints[j].bind))
	}
	rig.local, rig.world = make([]vmXf, len(rig.bind)), make([]vmXf, len(rig.bind))
	rig.Reset()
	rep.Joints = slices.Clone(rig.names)

	// Remap the weights to the kept joints; a vertex left with none follows its side's first bone.
	var outPrims []vmOutPrim
	for _, p := range cut.prims {
		op := vmOutPrim{mat: p.mat, pos: p.pos, nrm: p.nrm, uv: p.uv, col: p.col, idx: p.idx}
		for v := range p.pos {
			type inf struct {
				j int
				w float64
			}
			var infs []inf
			for k, j := range p.jnt[v] {
				if w := p.wt[v][k]; w > 0 && j >= 0 && sideOf[j] >= 0 {
					if i := slices.IndexFunc(infs, func(x inf) bool { return x.j == out[j] }); i >= 0 {
						infs[i].w += w
					} else {
						infs = append(infs, inf{out[j], w})
					}
				}
			}
			if len(infs) == 0 {
				side := 0
				if p.pos[v][0] < 0 {
					side = 1
				}
				infs = []inf{{out[slotJoint[side]["upper_arm"]], 1}}
			}
			slices.SortStableFunc(infs, func(a, b inf) int {
				if a.w != b.w {
					if a.w > b.w {
						return -1
					}
					return 1
				}
				return a.j - b.j
			})
			var jw [4]uint16
			var ww [4]float64
			sum := 0.0
			for k := range min(4, len(infs)) {
				jw[k], ww[k] = uint16(infs[k].j), infs[k].w
				sum += infs[k].w
			}
			for k := range ww {
				ww[k] /= sum
			}
			op.jnt = append(op.jnt, jw)
			op.wt = append(op.wt, ww)
		}
		outPrims = append(outPrims, op)
		rep.Vertices += len(p.pos)
		rep.Triangles += len(p.idx) / 3
	}

	// The hands' holds: the right hand's fingers forward and in, palm to the grip; the left's under the foregrip, palm up and in.
	var arms [2]vmArm
	holdDir := [2][2]vmV{{vmNorm(vmV{-0.35, 0.15, -1}), vmV{-1, 0, 0}}, {vmNorm(vmV{0.45, 0.1, -1}), vmNorm(vmV{0.3, 1, 0})}}
	for side := range 2 {
		a := vmArm{upper: out[slotJoint[side]["upper_arm"]], lower: out[slotJoint[side]["lower_arm"]], hand: out[slotJoint[side]["hand"]]}
		a.pole = vmV{0.6, -1, 0.1}
		inward := vmV{-1, 0, 0}
		if side == 1 {
			a.pole[0], inward[0] = -0.6, 1
		}
		hb := rig.bind[a.hand]
		var tip vmV
		n := 0
		for j := range rig.parent {
			if rig.parent[j] == a.hand {
				tip = vmAdd(tip, rig.bind[j].t)
				n++
			}
		}
		forearm := vmSub(hb.t, rig.bind[a.lower].t)
		var d0 vmV
		var palmDist float64
		if n > 0 {
			tip = vmScale(tip, 1/float64(n))
			d0, palmDist = vmNorm(vmSub(tip, hb.t)), 0.9*vmLen(vmSub(tip, hb.t))
		} else {
			d0, palmDist = vmNorm(forearm), 0.3*vmLen(forearm)
		}
		p0 := vmOrtho(vmV{0, -1, 0}, d0, inward)
		a.palm = vmQRot(vmQConj(hb.q), vmAdd(vmScale(d0, palmDist), vmScale(p0, 0.02)))
		rot := vmQMul(vmQFrame(holdDir[side][0], holdDir[side][1]), vmQConj(vmQFrame(d0, p0)))
		a.hold = QuatNormalize(vmQMul(rot, hb.q))
		arms[side] = a
	}
	rig.handR = arms[0].hand
	qFwd := vmQAxis(vmV{0, 1, 0}, math.Pi)
	socketLocal := vmXf{t: arms[0].palm, q: QuatNormalize(vmQMul(vmQConj(arms[0].hold), qFwd))}

	// The weapon: its socket_grip to the socket, its sight and foregrip from its nodes.
	sight := DefaultViewmodelSight
	if o.Sight != nil {
		sight = *o.Sight
	}
	grip := DefaultViewmodelGrip
	var weapon *vmOutPrimSet
	if o.Weapon != nil {
		w, wrep, err := vmLoadWeapon(o.Weapon, o.Grip)
		if err != nil {
			return nil, rep, fmt.Errorf("weapon: %w", err)
		}
		weapon = w
		rep.Weapon = &wrep.ViewmodelWeapon
		if wrep.sight != nil && o.Sight == nil {
			sight = *wrep.sight
		}
		if wrep.grip != nil {
			grip = *wrep.grip
		}
		rep.Notes = append(rep.Notes, wrep.notes...)
	}
	rep.Sight, rep.Grip = RoundVec3(sight), RoundVec3(grip)
	hip := DefaultViewmodelHip
	if o.Hip != nil {
		hip = *o.Hip
	}
	sHip := vmXf{t: hip, q: qFwd}
	sADS := vmXf{t: vmSub(vmV{0, 0, -o.ADSDistance}, vmQRot(qFwd, sight)), q: qFwd}
	gripW := sHip.Point(grip)
	leftHold := vmXf{t: vmSub(gripW, vmQRot(arms[1].hold, arms[1].palm)), q: arms[1].hold}
	ikLocal := sHip.inv().Mul(leftHold)
	magLocal := vmXf{t: vmAdd(ikLocal.t, vmV{0, -0.12, -0.06}), q: ikLocal.q}
	sightOff := sADS.Point(sight)
	rep.ADSSightError = cleanZero(math.Hypot(sightOff[0], sightOff[1]))

	// pose puts the rig in the frame where the socket is at s and the left hand at left.
	pose := func(s, left vmXf) (float64, float64) {
		rig.Reset()
		er := rig.Solve(arms[0], s.Mul(socketLocal.inv()))
		el := rig.Solve(arms[1], left)
		return er, el
	}
	clips := vmClips(sHip, sADS, o.Reload)
	var anims []scenecore4.GLBNodeAnimation
	for _, c := range clips {
		frames := int(math.Round(c.duration*float64(o.FPS))) + 1
		an := scenecore4.GLBNodeAnimation{Name: c.name, Events: c.events}
		joints := []int{arms[0].upper, arms[0].lower, arms[0].hand, arms[1].upper, arms[1].lower, arms[1].hand}
		vals := make([][]float32, len(joints))
		cr := ViewmodelClip{Name: c.name, Duration: c.duration, Frames: frames, Loop: c.loop}
		for f := range frames {
			t := c.duration * float64(f) / float64(frames-1)
			if c.loop && f == frames-1 {
				t = 0
			}
			s, mag := c.at(t)
			left := s.Mul(ikLocal)
			if mag > 0 {
				m := s.Mul(magLocal)
				left = vmXf{t: vmLerp(left.t, m.t, mag), q: left.q}
			}
			er, el := pose(s, left)
			if mag == 0 {
				cr.LeftError = math.Max(cr.LeftError, el)
			}
			cr.RightError = math.Max(cr.RightError, er)
			an.Times = append(an.Times, float32(c.duration*float64(f)/float64(frames-1)))
			for i, j := range joints {
				q := rig.local[j].q
				vals[i] = append(vals[i], float32(q[0]), float32(q[1]), float32(q[2]), float32(q[3]))
			}
		}
		cr.RightError, cr.LeftError = cleanZero(cr.RightError), cleanZero(cr.LeftError)
		for i, j := range joints {
			an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: j, Path: "rotation", Values: vals[i]})
		}
		anims = append(anims, an)
		rep.Clips = append(rep.Clips, cr)
	}
	// The rest pose is the hip hold.
	pose(sHip, sHip.Mul(ikLocal))

	rep.FOV, rep.Near = o.FOV, viewmodelNear
	rep.EngineNotes = viewmodelEngineNotes
	data, err := vmEncode(rig, outPrims, src.mats, socketLocal, vmXf{t: sight, q: vmIdentity.q}, ikLocal, weapon, o.FOV)
	if err != nil {
		return nil, rep, err
	}
	// The animations target joints by node index, which vmEncode keeps equal to the joint index.
	data, _, err = scenecore6.AppendGLBAnimations(data, anims)
	if err != nil {
		return nil, rep, err
	}
	return data, rep, nil
}

// vmClip is one generated clip: at gives the socket's pose and how far the left hand has moved to the magazine at time t.
type vmClip struct {
	name     string
	duration float64
	loop     bool
	events   []scenecore2.GLBClipEvent
	at       func(t float64) (vmXf, float64)
}

// vmClips are the viewmodel's clips around the hip and aimed socket poses.
func vmClips(hip, ads vmXf, reload bool) []vmClip {
	const deg = math.Pi / 180
	sway := func(base vmXf, off vmV, pitch, yaw, roll float64) vmXf {
		return vmXf{t: vmAdd(base.t, off), q: QuatNormalize(vmQMul(base.q, vmEuler(pitch, yaw, roll)))}
	}
	clips := []vmClip{
		{name: "idle", duration: 4, loop: true, at: func(t float64) (vmXf, float64) {
			b := math.Sin(2 * math.Pi * t / 4)
			off := vmV{0.0015 * math.Sin(2*math.Pi*t/2), 0.004 * b, 0.002 * math.Sin(2*math.Pi*t/4+1)}
			return sway(hip, off, 0.6*deg*math.Sin(2*math.Pi*t/4+0.5), 0.4*deg*math.Sin(2*math.Pi*t/2), 0.3*deg*b), 0
		}},
		{name: "walk", duration: 1, loop: true, events: []scenecore2.GLBClipEvent{{Time: 0, Name: "footstep_l"}, {Time: 0.5, Name: "footstep_r"}},
			at: func(t float64) (vmXf, float64) {
				ph := 2 * math.Pi * t
				off := vmV{0.008 * math.Sin(ph), -0.006 * math.Cos(2*ph), 0.003 * math.Cos(2*ph)}
				return sway(hip, off, 0.8*deg*math.Cos(2*ph), 0.8*deg*math.Sin(ph), 1.5*deg*math.Sin(ph)), 0
			}},
		{name: "ads_in", duration: 0.25, at: func(t float64) (vmXf, float64) {
			u := vmSmoothstep(t / 0.25)
			return vmXf{t: vmLerp(hip.t, ads.t, u), q: hip.q}, 0
		}},
		{name: "ads", duration: 2, loop: true, at: func(t float64) (vmXf, float64) {
			return vmXf{t: vmAdd(ads.t, vmV{0, 0, 0.002 * math.Sin(math.Pi*t)}), q: ads.q}, 0
		}},
	}
	if reload {
		clips = append(clips, vmClip{name: "reload", duration: 2,
			events: []scenecore2.GLBClipEvent{{Time: 0.5, Name: "mag_out"}, {Time: 1.35, Name: "mag_in"}},
			at: func(t float64) (vmXf, float64) {
				e := math.Pow(math.Sin(math.Pi*t/2), 2)
				mag := vmSmoothstep((t-0.3)/0.3) * (1 - vmSmoothstep((t-1.3)/0.35))
				return sway(hip, vmV{-0.03 * e, -0.07 * e, 0.04 * e}, -10*deg*e, 0, 30*deg*e), mag
			}})
	}
	return clips
}

// vmWeaponReport is what vmLoadWeapon found, with the sight and left grip in socket space when the weapon has them.
type vmWeaponReport struct {
	ViewmodelWeapon
	sight, grip *[3]float64
	notes       []string
}

// vmLoadWeapon reads a weapon .glb's meshes into the frame of its socket_grip node (+Z along the barrel), and its sight and left-hand grip nodes.
func vmLoadWeapon(glb []byte, gripName string) (*vmOutPrimSet, vmWeaponReport, error) {
	var rep vmWeaponReport
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, err
	}
	find := func(names ...string) int {
		for _, name := range names {
			for i, n := range doc.Nodes {
				if strings.EqualFold(n.Name, name) {
					return i
				}
			}
		}
		return -1
	}
	toGrip := vmIdentity
	if g := find(ViewmodelWeaponGrip); g >= 0 {
		toGrip = vmXfFromMat(vmMat4(doc.Nodes[g].WorldMatrix)).inv()
		rep.GripNode = doc.Nodes[g].Name
	} else {
		rep.notes = append(rep.notes, "the weapon has no socket_grip node, so its origin sits in the right hand")
	}
	if s := find(ViewmodelSight); s >= 0 {
		p := toGrip.Point(vmXfFromMat(vmMat4(doc.Nodes[s].WorldMatrix)).t)
		rep.sight, rep.SightNode = &p, doc.Nodes[s].Name
	}
	if g := find(gripName); g >= 0 {
		p := toGrip.Point(vmXfFromMat(vmMat4(doc.Nodes[g].WorldMatrix)).t)
		rep.grip, rep.LeftGrip = &p, doc.Nodes[g].Name
	} else {
		rep.notes = append(rep.notes, fmt.Sprintf("the weapon has no %s node, so the left hand holds the default grip", gripName))
	}
	set := &vmOutPrimSet{}
	dropped := map[string]bool{}
	matOf := map[int]int{}
	for ni, node := range doc.Nodes {
		if node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
			continue
		}
		m := toGrip.mat()
		m = Mat4Mul(m, vmMat4(doc.Nodes[ni].WorldMatrix))
		for _, gp := range doc.Meshes[node.Mesh].Primitives {
			if gp.Mode != gltf.ModeTriangles || len(gp.Positions) == 0 {
				continue
			}
			mi, ok := matOf[gp.Material]
			if !ok {
				mi = len(set.mats)
				matOf[gp.Material] = mi
				set.mats = append(set.mats, vmLoadMaterial(doc, gp.Material, dropped))
			}
			p := vmPrim{mat: mi, col: vmColors(&gp)}
			hasUV := len(gp.TexCoords0) == len(gp.Positions) && set.mats[mi].image != nil
			for v, pos := range gp.Positions {
				p.pos = append(p.pos, Mat4TransformPoint(m, vmV{float64(pos.X), float64(pos.Y), float64(pos.Z)}))
				var n vmV
				if len(gp.Normals) == len(gp.Positions) {
					n = vmNorm(vmMatDir(m, vmV{float64(gp.Normals[v].X), float64(gp.Normals[v].Y), float64(gp.Normals[v].Z)}))
				}
				p.nrm = append(p.nrm, n)
				if hasUV {
					p.uv = append(p.uv, [2]float64{float64(gp.TexCoords0[v].X), float64(gp.TexCoords0[v].Y)})
				}
			}
			if gp.Indices != nil {
				p.idx = slices.Clone(gp.Indices[:len(gp.Indices)/3*3])
			} else {
				for v := range len(gp.Positions) / 3 * 3 {
					p.idx = append(p.idx, uint32(v))
				}
			}
			if len(gp.Normals) != len(gp.Positions) {
				vmFlatNormals(&p)
			}
			set.prims = append(set.prims, vmOutPrim{mat: p.mat, pos: p.pos, nrm: p.nrm, uv: p.uv, col: p.col, idx: p.idx})
			rep.Triangles += len(p.idx) / 3
		}
	}
	if len(set.prims) == 0 {
		return nil, rep, errors.New("no triangle meshes")
	}
	for d := range dropped {
		rep.notes = append(rep.notes, "dropped the weapon's "+d)
	}
	slices.Sort(rep.notes)
	return set, rep, nil
}
