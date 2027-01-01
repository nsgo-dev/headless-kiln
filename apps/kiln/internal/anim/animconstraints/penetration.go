package animconstraints

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Defaults of kiln check -anim-penetration and kiln clip depenetrate.
const (
	// PenetrationFPS is the rate kiln check -anim-penetration samples a clip at: kiln clip's default -fps, so both number frames alike.
	PenetrationFPS = 30
	// DefaultPenetrationMargin is the clearance in metres a forearm, hand or shin keeps from the body.
	DefaultPenetrationMargin = 0.01
	// DefaultDepenetrateBlend is how many frames a correction eases in and out over.
	DefaultDepenetrateBlend = 3
)

// penetrationBodyRoles are the humanoid roles whose skin gets a capsule a limb must stay out of.
var penetrationBodyRoles = []string{"Hips", "Spine", "Chest", "UpperChest", "Neck", "Head", "LeftUpperLeg", "RightUpperLeg"}

// PenetrationOptions configures ClipPenetration and Depenetrate.
type PenetrationOptions struct {
	// Clips names the clips to sweep; empty, or the one name all, takes every clip.
	Clips []string
	// Margin is the clearance in metres each limb segment keeps from each body capsule.
	Margin float64
	// Blend is how many frames Depenetrate eases a correction in before and out after the frames it fixes.
	Blend int
	// Map maps humanoid roles to the rig's bones; nil infers it from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the rate the clips are sampled, and Depenetrate's corrected curves keyed, at.
	FPS int
}

// PenetrationBody is a capsule fitted around the rest skin of one body bone, in rest model space.
type PenetrationBody struct {
	Bone   string     `json:"bone"`
	A      [3]float64 `json:"a"`
	B      [3]float64 `json:"b"`
	Radius float64    `json:"radius"`
}

// PenetrationHit is a limb segment that comes within the margin of a body capsule: the 1-based frames it does, the frame it goes deepest and the smallest gap between their surfaces, negative inside.
type PenetrationHit struct {
	Limb      string   `json:"limb"`
	Body      string   `json:"body"`
	Frames    [][2]int `json:"frames"`
	Deepest   int      `json:"deepestFrame"`
	Clearance float64  `json:"clearance"`
}

// PenetrationCorrection is one limb Depenetrate moved: the bone it moved out of the body (a hand, or a knee's lower leg), the 1-based frames it changed, the blend included, and how far, at most, that bone's joint moved.
type PenetrationCorrection struct {
	Limb   string   `json:"limb"`
	Frames [][2]int `json:"frames"`
	Offset float64  `json:"maxOffset"`
}

// PenetrationClip is what one clip's sweep found and, for Depenetrate, changed and left.
type PenetrationClip struct {
	Name        string                  `json:"name"`
	Frames      int                     `json:"frames"`
	Hits        []PenetrationHit        `json:"hits,omitempty"`
	Corrections []PenetrationCorrection `json:"corrections,omitempty"`
	// Remaining are the hits Depenetrate could not clear, as the limb cannot reach far enough.
	Remaining []PenetrationHit `json:"remaining,omitempty"`
}

// PenetrationReport is the body capsules and limb pairs a sweep measured, and each clip's findings.
type PenetrationReport struct {
	Margin float64           `json:"margin"`
	FPS    int               `json:"fps"`
	Blend  int               `json:"blend,omitempty"`
	Bodies []PenetrationBody `json:"bodies"`
	// Pairs are the limb segments and body capsules measured against each other, by bone; a pair that touches at rest is left out.
	Pairs [][2]string       `json:"pairs"`
	Clips []PenetrationClip `json:"clips"`
}

type penBody struct {
	joint  int
	a, b   math3d.Vec3
	radius float32
}

// penSeg is a limb segment: from joint from to joint to, or to tip in joint's frame when to is negative, as thick as radius. A prop the hand holds is a segment from start to tip, both in the hand's frame, named prop.
type penSeg struct {
	limb       int
	joint      int
	from, to   int
	start, tip math3d.Vec3
	radius     float32
	prop       string
}

// penLimb is a two-bone chain a correction solves: an arm moves its hand, a leg its knee.
type penLimb struct {
	leg               bool
	upper, lower, end int
	moved             int
	// holds says the hand has a prop, which a correction may turn too.
	holds bool
}

type penPair struct {
	seg, body int
	radius    float32
}

type penRig struct {
	rp     *animclipedit.RigPose
	bodies []penBody
	segs   []penSeg
	limbs  []penLimb
	pairs  []penPair
	margin float32
}

// newPenRig fits a capsule to the rest skin of each body bone with the ragdoll's capsule fit, sizes the forearms, hands and shins from their skin, and pairs each arm segment with every body capsule and each shin with the other thigh. A pair that is within the margin at rest has its capsule shrunk to clear it, and is left out when that halves it.
func newPenRig(doc *gltf.Document, bm *anim3d.BoneMap, margin float64) (*penRig, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, err
	}
	rp := animclipedit.NewRigPose(rig)
	if bm == nil {
		bm = animcore.InferredBoneMap(doc, rig)
	}
	bone := func(role string) int {
		if b, ok := bm.Bones[role]; ok {
			if j, ok := rig.BoneIndex(b); ok {
				return j
			}
		}
		return -1
	}
	skin := map[int][]math3d.Vec3{}
	animclipedit.RestSkin(doc, rp, func(p math3d.Vec3, j int, _ float32) { skin[j] = append(skin[j], p) })
	if len(skin) == 0 {
		return nil, errors.New("the model has no skin to fit body capsules to; rig it with kiln rig")
	}
	r := &penRig{rp: rp, margin: float32(margin)}
	bodyOf := map[string]int{}
	for _, role := range penetrationBodyRoles {
		j := bone(role)
		if j < 0 || len(skin[j]) < 4 {
			continue
		}
		pts := make([]cadcore.Vec3, len(skin[j]))
		for i, p := range skin[j] {
			pts[i] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		s, err := collision.FitPoints(pts, collision.Capsule)
		if err != nil {
			continue
		}
		half := s.Axes[1].Scale(s.HalfHeight)
		a, b := vec32(s.Center.Sub(half)), vec32(s.Center.Add(half))
		// The fit encloses every vertex, so a boxy pelvis or chest gets a capsule fat at its corners; the radius takes the skin's bulk instead, the reach of all but its farthest fifth.
		d := make([]float32, len(skin[j]))
		for i, v := range skin[j] {
			d[i] = v.Sub(animbvh.ClosestOnSegment(a, b, v)).Len()
		}
		slices.Sort(d)
		bodyOf[role] = len(r.bodies)
		r.bodies = append(r.bodies, penBody{joint: j, a: a, b: b, radius: min(float32(s.Radius), d[(len(d)-1)*8/10])})
	}
	if len(r.bodies) == 0 {
		return nil, errors.New("no body bone (hips, spine, chest, neck, head or thighs) is mapped with skin to fit a capsule to")
	}
	// skinRadius is the median distance of a bone's skin from the segment p-q, 0 with too little skin.
	skinRadius := func(j int, p, q math3d.Vec3) float32 {
		var d []float32
		for _, v := range skin[j] {
			d = append(d, v.Sub(animbvh.ClosestOnSegment(p, q, v)).Len())
		}
		if len(d) < 8 {
			return 0
		}
		slices.Sort(d)
		return d[len(d)/2]
	}
	g := rp.RestG
	for _, side := range []string{"Left", "Right"} {
		for _, leg := range []bool{true, false} {
			roles := [3]string{side + "UpperArm", side + "LowerArm", side + "Hand"}
			if leg {
				roles = [3]string{side + "UpperLeg", side + "LowerLeg", side + "Foot"}
			}
			u, l, e := bone(roles[0]), bone(roles[1]), bone(roles[2])
			if u < 0 || l < 0 || e < 0 {
				continue
			}
			li := len(r.limbs)
			if leg {
				r.limbs = append(r.limbs, penLimb{leg: true, upper: u, lower: l, end: e, moved: l})
				r.segs = append(r.segs, penSeg{limb: li, joint: l, from: l, to: e, radius: skinRadius(l, g[l].Pos, g[e].Pos)})
				continue
			}
			r.limbs = append(r.limbs, penLimb{upper: u, lower: l, end: e, moved: e})
			r.segs = append(r.segs, penSeg{limb: li, joint: l, from: l, to: e, radius: skinRadius(l, g[l].Pos, g[e].Pos)})
			// The hand reaches along the forearm as far as its skin does, else half the forearm's length.
			dir := g[e].Pos.Sub(g[l].Pos)
			reach := 0.5 * dir.Len()
			if dir.LenSq() > 1e-12 {
				dir = dir.Norm()
				var far float32
				for _, v := range skin[e] {
					far = max(far, v.Sub(g[e].Pos).Dot(dir))
				}
				if far > 0 {
					reach = far
				}
			}
			tip := g[e].Pos.Add(dir.Scale(reach))
			r.segs = append(r.segs, penSeg{limb: li, joint: e, from: e, to: -1, tip: g[e].Inverse().TransformPoint(tip), radius: skinRadius(e, g[e].Pos, tip)})
			for _, h := range animbvh.HeldLines(doc, rp, u, l, e) {
				r.limbs[li].holds = true
				r.segs = append(r.segs, penSeg{limb: li, joint: e, from: e, to: -1, start: h.A, tip: h.B, radius: float32(h.Radius), prop: h.Name})
			}
		}
	}
	bodies := len(r.bodies)
	if slices.ContainsFunc(r.segs, func(s penSeg) bool { return s.prop != "" }) {
		// A blade may cut into a shin, which no arm reaches.
		for _, side := range []string{"Left", "Right"} {
			if l, e := bone(side+"LowerLeg"), bone(side+"Foot"); l >= 0 && e >= 0 {
				if rad := skinRadius(l, g[l].Pos, g[e].Pos); rad > 0 {
					r.bodies = append(r.bodies, penBody{joint: l, a: g[l].Pos, b: g[e].Pos, radius: rad})
				}
			}
		}
	}
	for si, s := range r.segs {
		lm := r.limbs[s.limb]
		for bi, b := range r.bodies {
			if s.prop != "" {
				r.pairs = append(r.pairs, penPair{seg: si, body: bi, radius: b.radius})
				continue
			}
			if bi >= bodies {
				continue
			}
			if lm.leg {
				// A shin is measured against the other thigh only.
				other := "LeftUpperLeg"
				if bone("LeftUpperLeg") == lm.upper {
					other = "RightUpperLeg"
				}
				if ob, ok := bodyOf[other]; !ok || bi != ob {
					continue
				}
			}
			p := penPair{seg: si, body: bi, radius: b.radius}
			if c := r.gap(g, p).clearance; c < r.margin {
				p.radius += c - r.margin
			}
			if p.radius < 0.5*b.radius {
				continue
			}
			r.pairs = append(r.pairs, p)
		}
	}
	return r, nil
}

func vec32(v cadcore.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
}

func arr64(v math3d.Vec3) [3]float64 {
	return [3]float64{animcore.R6(float64(v.X)), animcore.R6(float64(v.Y)), animcore.R6(float64(v.Z))}
}

// segment returns the ends of s posed by the model-space transforms g.
func (r *penRig) Segment(g []math3d.Transform, s penSeg) (math3d.Vec3, math3d.Vec3) {
	if s.prop != "" {
		return g[s.joint].TransformPoint(s.start), g[s.joint].TransformPoint(s.tip)
	}
	if s.to < 0 {
		return g[s.from].Pos, g[s.joint].TransformPoint(s.tip)
	}
	return g[s.from].Pos, g[s.to].Pos
}

// body returns the axis of b carried from the rest pose by its bone posed by g.
func (r *penRig) Body(g []math3d.Transform, b penBody) (math3d.Vec3, math3d.Vec3) {
	m := g[b.joint].Mul(r.rp.RestG[b.joint].Inverse())
	return m.TransformPoint(b.a), m.TransformPoint(b.b)
}

// penGap is how far a limb segment's surface is from a body capsule's, negative inside, and the direction n that pushes the segment out. at is where on the segment that is, and prop whether the segment is a held prop's.
type penGap struct {
	clearance float32
	n, at     math3d.Vec3
	prop      bool
}

func (r *penRig) gap(g []math3d.Transform, p penPair) penGap {
	s := r.segs[p.seg]
	p0, p1 := r.Segment(g, s)
	a, b := r.Body(g, r.bodies[p.body])
	t, u := closestSegmentParams(p0, p1, a, b)
	c1, c2 := p0.Lerp(p1, t), a.Lerp(b, u)
	d := c1.Sub(c2)
	dist := d.Len()
	n := d
	if dist < 1e-6 {
		// The segment crosses the axis: push its middle away from the axis, else off the axis's side the limb hangs from.
		axis := b.Sub(a)
		for _, from := range []math3d.Vec3{p0.Lerp(p1, 0.5), p0, g[r.limbs[s.limb].upper].Pos} {
			n = from.Sub(a.Lerp(b, 0.5))
			if axis.LenSq() > 1e-12 {
				ax := axis.Norm()
				n = n.Sub(ax.Scale(n.Dot(ax)))
			}
			if n.LenSq() > 1e-12 {
				break
			}
		}
		if n.LenSq() <= 1e-12 {
			n = math3d.Vec3{Z: 1}
		}
	}
	return penGap{clearance: dist - s.radius - p.radius, n: n.Norm(), at: c1, prop: s.prop != ""}
}

// closestSegmentParams returns where along p0-p1 and a-b the two segments come closest, each 0 to 1 (Ericson, Real-Time Collision Detection, 5.1.9).
func closestSegmentParams(p0, p1, a, b math3d.Vec3) (float32, float32) {
	type v3 = [3]float64
	f := func(v math3d.Vec3) v3 { return v3{float64(v.X), float64(v.Y), float64(v.Z)} }
	sub := func(x, y v3) v3 { return v3{x[0] - y[0], x[1] - y[1], x[2] - y[2]} }
	dot := func(x, y v3) float64 { return x[0]*y[0] + x[1]*y[1] + x[2]*y[2] }
	clamp := func(x float64) float64 { return min(1, max(0, x)) }
	d1, d2 := sub(f(p1), f(p0)), sub(f(b), f(a))
	rr := sub(f(p0), f(a))
	aa, e, ff := dot(d1, d1), dot(d2, d2), dot(d2, rr)
	const eps = 1e-14
	var s, t float64
	switch {
	case aa <= eps && e <= eps:
	case aa <= eps:
		t = clamp(ff / e)
	default:
		c := dot(d1, rr)
		if e <= eps {
			s = clamp(-c / aa)
		} else {
			bb := dot(d1, d2)
			den := aa*e - bb*bb
			if den > eps {
				s = clamp((bb*ff - c*e) / den)
			}
			t = (bb*s + ff) / e
			if t < 0 {
				t, s = 0, clamp(-c/aa)
			} else if t > 1 {
				t, s = 1, clamp((bb-c)/aa)
			}
		}
	}
	return float32(s), float32(t)
}

// worst returns the smallest gap between a segment of limb li and the body, false when the limb has no pair.
func (r *penRig) worst(g []math3d.Transform, li int) (penGap, bool) {
	var w penGap
	found := false
	for _, p := range r.pairs {
		if r.segs[p.seg].limb != li {
			continue
		}
		gp := r.gap(g, p)
		if !found || gp.clearance < w.clearance {
			w, found = gp, true
		}
	}
	return w, found
}

// sampleClip samples the clip ai at fps, returning its key times and every joint's local transform at each.
func (r *penRig) sampleClip(player *anim3d.Player, ai, fps int) ([]float64, [][]math3d.Transform, error) {
	if err := player.Play(ai); err != nil {
		return nil, nil, err
	}
	player.SetLoop(false)
	dur := player.Duration().Seconds()
	if dur <= 0 {
		return nil, nil, fmt.Errorf("it has no length")
	}
	times := animcore.FrameTimes(dur, fps)
	frames := make([][]math3d.Transform, len(times))
	for k, t := range times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		frames[k] = slices.Clone(player.LocalTransforms())
	}
	return times, frames, nil
}

// hits measures every pair at every frame and returns those within the margin, in pair order.
func (r *penRig) hits(frames [][]math3d.Transform) []PenetrationHit {
	type acc struct {
		frames  []int
		deepest int
		min     float32
	}
	accs := make([]acc, len(r.pairs))
	for k, local := range frames {
		g := r.rp.Globals(local)
		for i, p := range r.pairs {
			c := r.gap(g, p).clearance
			if c >= r.margin {
				continue
			}
			a := &accs[i]
			if len(a.frames) == 0 || c < a.min {
				a.min, a.deepest = c, k+1
			}
			a.frames = append(a.frames, k+1)
		}
	}
	var out []PenetrationHit
	for i, a := range accs {
		if len(a.frames) == 0 {
			continue
		}
		out = append(out, PenetrationHit{Limb: r.segName(r.pairs[i].seg), Body: r.rp.Rig.BoneName(r.bodies[r.pairs[i].body].joint), Frames: diag.Ranges(a.frames), Deepest: a.deepest, Clearance: animcore.R6(float64(a.min))})
	}
	return out
}

func (r *penRig) segName(si int) string {
	if r.segs[si].prop != "" {
		return r.segs[si].prop
	}
	return r.rp.Rig.BoneName(r.segs[si].joint)
}

func (r *penRig) Report(o PenetrationOptions) PenetrationReport {
	rep := PenetrationReport{Margin: o.Margin, FPS: o.FPS, Bodies: []PenetrationBody{}, Pairs: [][2]string{}, Clips: []PenetrationClip{}}
	for _, b := range r.bodies {
		rep.Bodies = append(rep.Bodies, PenetrationBody{Bone: r.rp.Rig.BoneName(b.joint), A: arr64(b.a), B: arr64(b.b), Radius: animcore.R6(float64(b.radius))})
	}
	for _, p := range r.pairs {
		rep.Pairs = append(rep.Pairs, [2]string{r.segName(p.seg), r.rp.Rig.BoneName(r.bodies[p.body].joint)})
	}
	return rep
}

// penetrationClips resolves o.Clips to animation indices.
func penetrationClips(doc *gltf.Document, names []string) ([]int, error) {
	if len(names) == 0 || len(names) == 1 && names[0] == "all" {
		var out []int
		for i, a := range doc.Animations {
			if a.Name != "" && animcore.FindAnimationIndex(doc, a.Name) == i {
				out = append(out, i)
			}
		}
		if len(out) == 0 {
			return nil, errors.New("the model has no named clips")
		}
		return out, nil
	}
	var out []int
	for _, n := range names {
		ai := animcore.FindClipIndex(doc, n)
		if ai < 0 {
			return nil, diag.Usagef("the model has no clip %q (it has %v)", n, animcore.AvailableClipNames(doc))
		}
		if !slices.Contains(out, ai) {
			out = append(out, ai)
		}
	}
	return out, nil
}

func (o *PenetrationOptions) Validate() error {
	if o.FPS <= 0 {
		return errors.New("fps must be positive")
	}
	if !(o.Margin >= 0) || math.IsInf(o.Margin, 0) {
		return errors.New("margin must be finite and nonnegative")
	}
	if o.Blend < 0 {
		return errors.New("blend must not be negative")
	}
	return nil
}

// ClipPenetration sweeps o.Clips of doc at o.FPS and reports the frames where a forearm or hand comes within o.Margin of a capsule fitted around the rest skin of the hips, spine, chest, neck, head or a thigh, or a shin of the other thigh's.
func ClipPenetration(doc *gltf.Document, o PenetrationOptions) (PenetrationReport, error) {
	if err := o.Validate(); err != nil {
		return PenetrationReport{}, fmt.Errorf("anim penetration: %w", err)
	}
	r, err := newPenRig(doc, o.Map, o.Margin)
	if err != nil {
		return PenetrationReport{}, fmt.Errorf("anim penetration: %w", err)
	}
	clips, err := penetrationClips(doc, o.Clips)
	if err != nil {
		return PenetrationReport{}, fmt.Errorf("anim penetration: %w", err)
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		return PenetrationReport{}, fmt.Errorf("anim penetration: %w", err)
	}
	rep := r.Report(o)
	for _, ai := range clips {
		name := doc.Animations[ai].Name
		_, frames, err := r.sampleClip(player, ai, o.FPS)
		if err != nil {
			return rep, fmt.Errorf("anim penetration: clip %q: %w", name, err)
		}
		rep.Clips = append(rep.Clips, PenetrationClip{Name: name, Frames: len(frames), Hits: r.hits(frames)})
	}
	return rep, nil
}
