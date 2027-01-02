package animclipedit

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// lookFull is how far a look shape at full weight turns the eyes.
	lookFull = 22 * math.Pi / 180
	// squintShut and lidsDown are how far the lids come down at full effort and as the eyes look right down.
	squintShut, lidsDown = 0.42, 0.3
	// gazeShown widens the small turns a gait gives the joints of real eyes for the large ones of a drawn or sculpted face.
	gazeShown = 2
)

// FaceParts is what a model has to move its eyes with: the lid and look shapes of its meshes and the joints of its eyes.
type FaceParts struct {
	doc   *gltf.Document
	nodes []faceNode
	eyes  []int
}

// faceNode is a mesh with lid or look shapes: how much of each target shuts the lids and turns the eyes to their left, right, up and down.
type faceNode struct {
	node  int
	rest  []float32
	shut  []float64
	looks [4][]float64
}

// NewFaceParts finds what doc moves its eyes with on rig, but for the morph targets keyed, which an author moves; nil when it has nothing.
func NewFaceParts(doc *gltf.Document, rig *anim3d.Rig, keyed ...string) *FaceParts {
	f := &FaceParts{doc: doc}
	for _, name := range []string{"LeftEye", "RightEye"} {
		if j, ok := rig.BoneIndex(name); ok {
			f.eyes = append(f.eyes, j)
		}
	}
	for ni, n := range doc.Nodes {
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
			continue
		}
		names := doc.Meshes[n.Mesh].MorphTargetNames()
		// of is how much of each target makes the preset shape, by its own name or from the shapes a face without it has; nil when it cannot.
		of := func(preset string) []float64 {
			w := make([]float64, len(names))
			if i := slices.Index(names, preset); i >= 0 {
				if slices.Contains(keyed, preset) || still(&doc.Meshes[n.Mesh], i) {
					return nil
				}
				w[i] = 1
				return w
			}
			for _, b := range scenelod.VrmFallbacks[preset] {
				i := slices.Index(names, b.Shape)
				if i < 0 || slices.Contains(keyed, b.Shape) {
					return nil
				}
				w[i] = b.W
			}
			return w
		}
		shut := of("blink")
		if l, r := slices.Index(names, "blink_l"), slices.Index(names, "blink_r"); shut == nil && l >= 0 && r >= 0 && !slices.Contains(keyed, "blink_l") && !slices.Contains(keyed, "blink_r") && !slices.Contains(keyed, "blink") {
			// The facial pack of kiln morph.
			shut = make([]float64, len(names))
			shut[l], shut[r] = 1, 1
		}
		fn := faceNode{node: ni, shut: shut, looks: [4][]float64{of("lookLeft"), of("lookRight"), of("lookUp"), of("lookDown")}}
		if fn.shut == nil && fn.looks[0] == nil && fn.looks[1] == nil && fn.looks[2] == nil && fn.looks[3] == nil {
			continue
		}
		if fn.rest = gltf.ResolveWeights(doc, ni); len(fn.rest) == len(names) && len(names) > 0 {
			f.nodes = append(f.nodes, fn)
		}
	}
	if len(f.nodes) == 0 && len(f.eyes) == 0 {
		return nil
	}
	return f
}

// still reports whether the morph target i of m moves no vertex, as the blink of a snail's eyes does.
func still(m *gltf.Mesh, i int) bool {
	known := false
	for _, p := range m.Primitives {
		if i >= len(p.Targets) || len(p.Targets[i].Positions) == 0 {
			continue
		}
		known = true
		if slices.ContainsFunc(p.Targets[i].Positions, func(d math3d.Vec3) bool { return d != math3d.Vec3{} }) {
			return false
		}
	}
	return known
}

// Liven moves the eyes of a model through the clip an, whose poses on rp are c: they blink, lead the head's turns, narrow at effort and wander when nothing happens, and the lids follow them down. Shapes and joints the clip keys already keep their keys. m maps the rig's bones and may be nil, fwd is where the rig faces, +Z when zero, and states what a gait makes of the eyes, whose blinks and looks it keeps; nil has none. It reports what it did, nil when the model has nothing to move.
func (f *FaceParts) Liven(rp *RigPose, m *anim3d.BoneMap, fwd math3d.Vec3, c animcore.SampledClip, an *scenecore4.GLBNodeAnimation, states []animcore.DetailState) *animcore.FaceReport {
	n := len(c.Times)
	if f == nil || n < 2 || len(c.Frames) != n || len(an.Times) != n {
		return nil
	}
	if m == nil {
		m = animcore.InferredBoneMap(f.doc, rp.Rig)
	}
	h := rp.follow(m, fwd, c)
	yaw, pitch := animcore.GazeLead(c.Times, h.yaw, h.loop), animcore.GazeLead(c.Times, h.pitch, h.loop)
	squint := animcore.EffortSquint(c.Times, h.hands)
	blink := make([]float64, n)
	authored, looked := false, false
	for k := range states {
		blink[k] = min(1, max(0, states[k].Blink))
		authored = authored || blink[k] > 0.5
		looked = looked || math.Abs(states[k].Yaw)+math.Abs(states[k].Pitch) > 1e-3
	}
	rep := &animcore.FaceReport{}
	if authored {
		for k := 1; k < n; k++ {
			if blink[k] > 0.5 && blink[k-1] <= 0.5 {
				rep.Blinks = append(rep.Blinks, c.Times[k])
			}
		}
	} else {
		rep.Blinks = animcore.BlinkTimes(c.Times, h.speed, h.lying)
		for k, t := range c.Times {
			blink[k] = max(blink[k], animcore.BlinkAt(t, rep.Blinks))
		}
	}
	if states == nil {
		wy, wp := h.wander(c.Times, rep.Blinks, squint)
		for k := range yaw {
			yaw[k] += wy[k]
			pitch[k] += wp[k]
		}
	}
	// Joints the gait has not turned follow the head.
	if !looked {
		f.turnEyes(rp, c, an, yaw, pitch)
	}
	for k := range states {
		yaw[k] += gazeShown * states[k].Yaw
		pitch[k] += gazeShown * states[k].Pitch
	}
	shut := make([]float64, n)
	for k := range shut {
		down := min(1, max(0, -pitch[k]/lookFull))
		shut[k] = max(blink[k], squintShut*squint[k], lidsDown*down)
		rep.Squint = rep.Squint || squint[k] > 0.3
		rep.Gaze = rep.Gaze || math.Abs(yaw[k])+math.Abs(pitch[k]) > 0.05
	}
	lids, looks := false, len(f.eyes) > 0
	for _, fn := range f.nodes {
		lids = lids || fn.shut != nil
		looks = looks || fn.looks[0] != nil || fn.looks[1] != nil || fn.looks[2] != nil || fn.looks[3] != nil
		fn.write(an, shut, yaw, pitch)
	}
	if !lids {
		rep.Blinks, rep.Squint = nil, false
	}
	rep.Gaze = rep.Gaze && looks
	if len(rep.Blinks) == 0 && !rep.Gaze && !rep.Squint {
		return nil
	}
	for i, t := range rep.Blinks {
		rep.Blinks[i] = animcore.R6(t)
	}
	return rep
}

// write keys the shapes of fn's mesh that an leaves at rest.
func (fn *faceNode) write(an *scenecore4.GLBNodeAnimation, shut, yaw, pitch []float64) {
	n, width := len(an.Times), len(fn.rest)
	ci := slices.IndexFunc(an.Channels, func(ch scenecore2.GLBNodeChannel) bool { return ch.Path == "weights" && ch.Node == fn.node })
	var values []float32
	if ci >= 0 {
		if values = an.Channels[ci].Values; an.Channels[ci].Times != nil || len(values) != n*width {
			return
		}
	}
	add := make([]float64, n*width)
	put := func(shape []float64, at func(k int) float64) {
		// A shape an author keys any part of is the author's.
		for i, w := range shape {
			if w == 0 || values == nil {
				continue
			}
			for k := range n {
				if values[k*width+i] != fn.rest[i] {
					return
				}
			}
		}
		for i, w := range shape {
			if w == 0 {
				continue
			}
			for k := range n {
				add[k*width+i] = min(1, max(0, at(k))) * w
			}
		}
	}
	put(fn.shut, func(k int) float64 { return shut[k] })
	put(fn.looks[0], func(k int) float64 { return yaw[k] / lookFull })
	put(fn.looks[1], func(k int) float64 { return -yaw[k] / lookFull })
	put(fn.looks[2], func(k int) float64 { return pitch[k] / lookFull })
	put(fn.looks[3], func(k int) float64 { return -pitch[k] / lookFull })
	if !slices.ContainsFunc(add, func(w float64) bool { return w > 1e-4 }) {
		return
	}
	if values == nil {
		for range n {
			values = append(values, fn.rest...)
		}
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: fn.node, Path: "weights", Values: values})
	}
	for i, w := range add {
		if w > 1e-4 {
			values[i] = max(values[i], float32(w))
		}
	}
}

// turnEyes keys the eye joints an leaves at rest.
func (f *FaceParts) turnEyes(rp *RigPose, c animcore.SampledClip, an *scenecore4.GLBNodeAnimation, yaw, pitch []float64) {
	ahead := func(a []float64) bool {
		return !slices.ContainsFunc(a, func(x float64) bool { return math.Abs(x) > 1e-3 })
	}
	if ahead(yaw) && ahead(pitch) {
		return
	}
	d := &Detail{rp: rp}
	for _, e := range f.eyes {
		if slices.ContainsFunc(an.Channels, func(ch scenecore2.GLBNodeChannel) bool { return ch.Node == e && ch.Path == "rotation" }) {
			continue
		}
		ch := scenecore2.GLBNodeChannel{Node: e, Path: "rotation"}
		local := make([]math3d.Transform, len(rp.RestLocal))
		for k := range c.Times {
			d.Turn(local, e, animcore.RotY(yaw[k]).Mul(animcore.RotX(-pitch[k])))
			q := local[e].Rot
			ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
		}
		an.Channels = append(an.Channels, ch)
	}
}

// headPath is what the eyes of a figure go by through a clip: where the head faces to its left and up and how fast it turns, in radians, whether the figure lies, how fast its quicker hand moves about the hips in its own heights a second, and whether the head ends as it starts.
type headPath struct {
	yaw, pitch, speed, hands []float64
	lying                    []bool
	loop                     bool
}

// follow measures the head and hands of c's poses. A rig without a head faces as it stands.
func (p *RigPose) follow(m *anim3d.BoneMap, fwd math3d.Vec3, c animcore.SampledClip) headPath {
	n := len(c.Times)
	h := headPath{yaw: make([]float64, n), pitch: make([]float64, n), speed: make([]float64, n), hands: make([]float64, n), lying: make([]bool, n)}
	up := math3d.Vec3{Y: 1}
	if fwd == (math3d.Vec3{}) {
		fwd = math3d.Vec3{Z: 1}
	}
	left := up.Cross(fwd)
	head, ok := animcore.FindRigBone(p.Rig, m, "Head")
	if !ok {
		return h
	}
	hips, hipsOK := animcore.FindRigBone(p.Rig, m, "Hips")
	var hands []int
	for _, role := range []string{"LeftHand", "RightHand"} {
		if j, ok := animcore.FindRigBone(p.Rig, m, role); ok && hipsOK {
			hands = append(hands, j)
		}
	}
	bottom, top := math.Inf(1), math.Inf(-1)
	for _, g := range p.RestG {
		bottom, top = min(bottom, float64(g.Pos.Y)), max(top, float64(g.Pos.Y))
	}
	height := max(1e-6, top-bottom)
	rest := p.RestG[head].Rot.Inverse()
	var was []math3d.Vec3
	var turned math3d.Quat
	for k, f := range c.Frames {
		g := p.Globals(f)
		q := g[head].Rot.Mul(rest).Norm()
		face := q.RotateVec3(fwd)
		h.yaw[k] = math.Atan2(float64(face.Dot(left)), float64(face.Dot(fwd)))
		h.pitch[k] = math.Asin(min(1, max(-1, float64(face.Dot(up)))))
		h.lying[k] = q.RotateVec3(up).Dot(up) < 0.5
		var at []math3d.Vec3
		for _, j := range hands {
			at = append(at, g[j].Pos.Sub(g[hips].Pos))
		}
		if k > 0 {
			h.yaw[k] = h.yaw[k-1] + math.Remainder(h.yaw[k]-h.yaw[k-1], 2*math.Pi)
			dt := c.Times[k] - c.Times[k-1]
			h.speed[k] = angleOf(turned.Inverse().Mul(q)) / dt
			for i := range at {
				h.hands[k] = max(h.hands[k], float64(at[i].Sub(was[i]).Len())/height/dt)
			}
		} else {
			h.loop = angleOf(f[head].Rot.Inverse().Mul(c.Frames[n-1][head].Rot)) < 0.01
		}
		was, turned = at, q
	}
	return h
}

// angleOf is how far q turns, in radians.
func angleOf(q math3d.Quat) float64 {
	return 2 * math.Atan2(math.Sqrt(float64(q.X*q.X+q.Y*q.Y+q.Z*q.Z)), math.Abs(float64(q.W)))
}

// wander is where the eyes of a face at ease rest, glancing aside at each blink and back, in radians; a head that turns or a body at work holds them ahead.
func (h headPath) wander(times, blinks, squint []float64) (yaw, pitch []float64) {
	yaw, pitch = make([]float64, len(times)), make([]float64, len(times))
	if len(blinks) == 0 {
		return yaw, pitch
	}
	asides := [][2]float64{{-9, -3}, {8, 2}, {-6, 3}, {10, -2}}
	D := times[len(times)-1]
	fix := []animcore.Fixation{{}}
	for i, b := range blinks {
		next := D
		if i+1 < len(blinks) {
			next = blinks[i+1]
		}
		a := asides[i%len(asides)]
		fix = append(fix, animcore.Fixation{T: b + 0.05, Yaw: a[0], Pitch: a[1]}, animcore.Fixation{T: b + 0.55*(next-b), Yaw: 0.15 * a[0]}, animcore.Fixation{T: b + 0.9*(next-b)})
	}
	for k, t := range times {
		// A second of the clip around t is as busy as its fastest moment.
		busy := squint[k]
		for i, x := range times {
			if math.Abs(x-t) < 0.4 {
				busy = max(busy, min(1, max(0, h.speed[i]-0.4)))
			}
		}
		y, p := animcore.GazeAt(t, fix)
		yaw[k], pitch[k] = y*(1-busy), p*(1-busy)
	}
	return yaw, pitch
}
