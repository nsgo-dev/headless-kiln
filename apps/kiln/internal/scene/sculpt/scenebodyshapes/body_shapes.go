package scenebodyshapes

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BodyShapeSet is the -add-shapes preset of character-creator body sliders AddBodyShapes generates.
const BodyShapeSet = "body"

// BodyShapeNames are the body sliders, in the order AddBodyShapes adds them. Each is the slider's far end at weight 1; weight -1 is its near end.
var BodyShapeNames = []string{
	"body_weight", "body_muscle", "body_height_torso", "body_chest", "body_hips",
	"body_waist", "body_shoulders", "body_arm_length", "body_leg_length", "body_belly",
}

// BodyBoneOffset is a translation an engine adds to a joint's rest local translation, in its parent's space and scaled by the slider's weight, while the morph target plays at the same weight; the skin's inverse bind matrices stay as they are.
type BodyBoneOffset struct {
	Joint       string     `json:"joint"`
	Translation [3]float64 `json:"translation"`
}

// BodySlider is one body slider: the humanoid bones whose skin it reshapes, and, for a slider that changes a bone's length, the bone offsets that go with its morph target.
type BodySlider struct {
	Name        string           `json:"name"`
	Region      []string         `json:"region"`
	BoneOffsets []BodyBoneOffset `json:"boneOffsets,omitempty"`
}

// BodyShapesReport is what AddBodyShapes built on: the humanoid joints it read, by slot, and its sliders.
type BodyShapesReport struct {
	Bones   map[string]string `json:"bones"`
	Sliders []BodySlider      `json:"sliders"`
}

// bodyRequiredSlots are the humanoid slots the body sliders read.
var bodyRequiredSlots = []string{
	"hips", "spine", "chest", "neck", "head",
	"shoulder_l", "upper_arm_l", "lower_arm_l", "hand_l", "upper_leg_l", "lower_leg_l", "foot_l",
	"shoulder_r", "upper_arm_r", "lower_arm_r", "hand_r", "upper_leg_r", "lower_leg_r", "foot_r",
}

// bodySlotOrder is the order a slider's region is reported in.
var bodySlotOrder = []string{"hips", "spine", "chest", "upper_chest", "neck", "shoulder", "upper_arm", "lower_arm", "upper_leg", "lower_leg"}

// bodySegmentEnds lists, per base slot, the slots whose joint can end its bone, the first the rig has winning.
var bodySegmentEnds = map[string][]string{
	"hips":        {"spine"},
	"spine":       {"chest", "upper_chest", "neck"},
	"chest":       {"upper_chest", "neck"},
	"upper_chest": {"neck"},
	"neck":        {"head"},
	"shoulder":    {"upper_arm"},
	"upper_arm":   {"lower_arm"},
	"lower_arm":   {"hand"},
	"upper_leg":   {"lower_leg"},
	"lower_leg":   {"foot"},
	"foot":        {"toe"},
}

// bodyJoint is one joint of the rig: its nearest ancestor joint, rest world position, own humanoid slot and the slot joint whose bone it rides on (itself, or its nearest mapped ancestor).
type bodyJoint struct {
	node   *scene3d.Node
	parent int
	pos    [3]float64
	slot   string
	eff    int
}

// bodySeg is a slot joint's bone at rest: from its joint toward the joint that ends it.
type bodySeg struct {
	head, dir [3]float64
	length    float64
}

type bodyRig struct {
	joints    []bodyJoint
	index     map[*scene3d.Node]int
	slotJoint map[string]int
	seg       map[int]bodySeg
	up, left  [3]float64
	fwd       [3]float64
	Bones     map[string]string `json:"-" yaml:"-" xml:"-"`
}

// bodyCtx is where a vertex lies on the bone of the slot joint it is weighted to: t along it from 0 at its joint to 1 at its end, clamped, its offset from the bone's line and that offset's direction, and the bone's side, +1 left, -1 right, 0 on the centre line.
type bodyCtx struct {
	t    float64
	perp [3]float64
	dir  [3]float64
	side float64
	rig  *bodyRig
}

func (c bodyCtx) front() float64 { return max(0, scenecore3.Dot3(c.dir, c.rig.fwd)) }

func (c bodyCtx) lateral() float64 { return math.Abs(scenecore3.Dot3(c.dir, c.rig.left)) }

func (c bodyCtx) outward() float64 { return max(0, c.side*scenecore3.Dot3(c.dir, c.rig.left)) }

// radial scales the bone's cross-section by k about its line.
func (c bodyCtx) Radial(k float64) [3]float64 { return scenesculpt.Scale3(c.perp, k) }

// bodyBump is 0 at the bone's ends and 1 at peak, smooth at all three.
func bodyBump(t, peak float64) float64 {
	var s float64
	if t < peak {
		s = math.Sin(math.Pi / 2 * t / peak)
	} else {
		s = math.Sin(math.Pi / 2 * (1 - t) / (1 - peak))
	}
	return s * s
}

// bodyField is a slider's displacement of a vertex weighted wholly to one slot joint.
type bodyField func(c bodyCtx) [3]float64

// bodySliderSpec is one slider: displacement fields by base slot, and the bones it lengthens by a share of their length. rise lifts the hips by what the legs gain, so the feet stay where they are.
type bodySliderSpec struct {
	Name    string `json:"-" yaml:"-" xml:"-"`
	inflate map[string]bodyField
	stretch map[string]float64
	rise    bool
}

func radialField(k float64) bodyField { return func(c bodyCtx) [3]float64 { return c.Radial(k) } }

// bodySliders are the sliders, by BodyShapeNames.
var BodySliders = []bodySliderSpec{
	{Name: "body_weight", inflate: map[string]bodyField{
		"hips": radialField(0.25), "spine": radialField(0.3), "chest": radialField(0.25), "upper_chest": radialField(0.18),
		"neck": radialField(0.08), "shoulder": radialField(0.15), "upper_arm": radialField(0.35), "upper_leg": radialField(0.3),
		"lower_arm": func(c bodyCtx) [3]float64 { return c.Radial(0.22 * (1 - 0.5*c.t)) },
		"lower_leg": func(c bodyCtx) [3]float64 { return c.Radial(0.22 * (1 - 0.5*c.t)) },
	}},
	{Name: "body_muscle", inflate: map[string]bodyField{
		"chest":       func(c bodyCtx) [3]float64 { f := c.front(); return c.Radial(0.15 * f * f) },
		"upper_chest": func(c bodyCtx) [3]float64 { f := c.front(); return c.Radial(0.06 + 0.18*f*f) },
		"shoulder":    radialField(0.15),
		"upper_arm":   func(c bodyCtx) [3]float64 { return c.Radial(0.3*bodyBump(c.t, 0.5) + 0.12*(1-c.t)*(1-c.t)) },
		"lower_arm":   func(c bodyCtx) [3]float64 { return c.Radial(0.2 * bodyBump(c.t, 0.3)) },
		"upper_leg":   func(c bodyCtx) [3]float64 { return c.Radial(0.2 * bodyBump(c.t, 0.45)) },
		"lower_leg":   func(c bodyCtx) [3]float64 { return c.Radial(0.25 * bodyBump(c.t, 0.3)) },
	}},
	{Name: "body_height_torso", stretch: map[string]float64{"hips": 0.12, "spine": 0.12, "chest": 0.12, "upper_chest": 0.12}},
	{Name: "body_chest", inflate: map[string]bodyField{
		"chest":       func(c bodyCtx) [3]float64 { f := c.front(); return c.Radial(0.08 + 0.25*f*f) },
		"upper_chest": func(c bodyCtx) [3]float64 { f := c.front(); return c.Radial(0.08 + 0.4*f*f) },
	}},
	{Name: "body_hips", inflate: map[string]bodyField{
		"hips": func(c bodyCtx) [3]float64 { l := c.lateral(); return c.Radial(0.3 * (0.4 + 0.6*l*l)) },
		"upper_leg": func(c bodyCtx) [3]float64 {
			o := c.outward()
			return c.Radial(0.25 * o * o * (1 - sceneproctex.Smoothstep(0, 0.5, c.t)))
		},
	}},
	{Name: "body_waist", inflate: map[string]bodyField{"spine": radialField(0.3)}},
	{Name: "body_shoulders", stretch: map[string]float64{"shoulder": 0.35}},
	{Name: "body_arm_length", stretch: map[string]float64{"upper_arm": 0.15, "lower_arm": 0.15}},
	{Name: "body_leg_length", stretch: map[string]float64{"upper_leg": 0.15, "lower_leg": 0.15}, rise: true},
	{Name: "body_belly", inflate: map[string]bodyField{
		"spine": func(c bodyCtx) [3]float64 {
			f := c.front()
			return scenesculpt.Scale3(c.rig.fwd, 0.6*f*f*scenesculpt.Norm3(c.perp))
		},
		"hips": func(c bodyCtx) [3]float64 {
			f := c.front()
			return scenesculpt.Scale3(c.rig.fwd, 0.25*f*f*scenesculpt.Norm3(c.perp))
		},
	}},
}

// slotBase splits a humanoid slot such as upper_arm_l into its base name and side.
func slotBase(slot string) (string, float64) {
	if b, ok := strings.CutSuffix(slot, "_l"); ok {
		return b, 1
	}
	if b, ok := strings.CutSuffix(slot, "_r"); ok {
		return b, -1
	}
	return slot, 0
}

func worldPos(m math3d.Mat4) [3]float64 {
	return [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
}

// newBodyRig reads the joints of b's skins and places bones, a humanoid slot to joint name map such as package anim's DetectRigBoneMap gives, on them.
func NewBodyRig(b *scenemodel.Built, bones map[string]string) (*bodyRig, error) {
	r := &bodyRig{index: map[*scene3d.Node]int{}, slotJoint: map[string]int{}, seg: map[int]bodySeg{}, Bones: map[string]string{}}
	addSkin := func(sk *scenemodel.Skin) {
		if sk == nil {
			return
		}
		for _, j := range sk.Joints {
			if j == nil {
				continue
			}
			if _, ok := r.index[j]; !ok {
				r.index[j] = len(r.joints)
				r.joints = append(r.joints, bodyJoint{node: j, parent: -1, pos: worldPos(j.WorldMatrix()), eff: -1})
			}
		}
	}
	for _, sk := range b.Skins {
		addSkin(sk)
	}
	for _, d := range b.Drawables {
		if d != nil {
			addSkin(d.Skin)
		}
	}
	if len(r.joints) == 0 {
		return nil, fmt.Errorf("the model has no skin: body sliders need a skinned humanoid")
	}
	for i := range r.joints {
		for p := r.joints[i].node.Parent(); p != nil; p = p.Parent() {
			if k, ok := r.index[p]; ok {
				r.joints[i].parent = k
				break
			}
		}
	}
	byName := map[string]int{}
	for i, j := range r.joints {
		if _, ok := byName[j.node.Name]; !ok {
			byName[j.node.Name] = i
		}
	}
	slots := make([]string, 0, len(bones))
	for s := range bones {
		slots = append(slots, s)
	}
	slices.Sort(slots)
	for _, s := range slots {
		if k, ok := byName[bones[s]]; ok && r.joints[k].slot == "" {
			r.joints[k].slot = s
			r.slotJoint[s] = k
			r.Bones[s] = bones[s]
		}
	}
	var missing []string
	for _, s := range bodyRequiredSlots {
		if _, ok := r.slotJoint[s]; !ok {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("the skeleton has no %s bone, which body sliders need", strings.Join(missing, ", "))
	}
	var eff func(i int) int
	seen := make([]bool, len(r.joints))
	eff = func(i int) int {
		if seen[i] {
			return r.joints[i].eff
		}
		seen[i] = true
		switch {
		case r.joints[i].slot != "":
			r.joints[i].eff = i
		case r.joints[i].parent >= 0:
			r.joints[i].eff = eff(r.joints[i].parent)
		}
		return r.joints[i].eff
	}
	for i := range r.joints {
		eff(i)
	}
	for s, k := range r.slotJoint {
		base, side := slotBase(s)
		suffix := ""
		if side > 0 {
			suffix = "_l"
		} else if side < 0 {
			suffix = "_r"
		}
		for _, end := range bodySegmentEnds[base] {
			e, ok := r.slotJoint[end+suffix]
			if !ok {
				e, ok = r.slotJoint[end]
			}
			if !ok {
				continue
			}
			d := scenecore3.Sub3(r.joints[e].pos, r.joints[k].pos)
			if l := scenesculpt.Norm3(d); l > 1e-9 {
				r.seg[k] = bodySeg{head: r.joints[k].pos, dir: scenesculpt.Scale3(d, 1/l), length: l}
			}
			break
		}
	}
	pos := func(s string) [3]float64 { return r.joints[r.slotJoint[s]].pos }
	up, ok := scenesurfacedeform.SdefNormalize(scenecore3.Sub3(pos("head"), pos("hips")))
	if !ok {
		return nil, fmt.Errorf("the head joint sits on the hips joint")
	}
	left := scenecore3.Sub3(pos("upper_leg_l"), pos("upper_leg_r"))
	left, ok = scenesurfacedeform.SdefNormalize(scenecore3.Sub3(left, scenesculpt.Scale3(up, scenecore3.Dot3(left, up))))
	if !ok {
		return nil, fmt.Errorf("the left and right legs share a place")
	}
	r.up, r.left, r.fwd = up, left, scenecore3.Cross3(left, up)
	return r, nil
}

// ctx is where p lies on the bone of slot joint k, and false when k has no bone.
func (r *bodyRig) ctx(k int, p [3]float64) (bodyCtx, bool) {
	sg, ok := r.seg[k]
	if !ok {
		return bodyCtx{}, false
	}
	d := scenecore3.Sub3(p, sg.head)
	along := scenecore3.Dot3(d, sg.dir)
	c := bodyCtx{t: scenecore1.Clamp01(along / sg.length), perp: scenecore3.Sub3(d, scenesculpt.Scale3(sg.dir, along)), rig: r}
	c.dir, _ = scenesurfacedeform.SdefNormalize(c.perp)
	if scenesculpt.Norm3(c.perp) <= 1e-12 {
		c.dir = [3]float64{}
	}
	_, c.side = slotBase(r.joints[k].slot)
	return c, true
}

// bodyMotion is one slider evaluated on the rig: each joint's world translation at weight 1 and the length each slot joint's bone gains.
type bodyMotion struct {
	spec  *bodySliderSpec
	delta [][3]float64
	gain  map[int]float64
}

// stretched is how far slot joint k's lengthening carries a point at p along its bone.
func (r *bodyRig) stretched(m *bodyMotion, k int, p [3]float64) [3]float64 {
	e := m.gain[k]
	if k < 0 || e == 0 {
		return [3]float64{}
	}
	c, ok := r.ctx(k, p)
	if !ok {
		return [3]float64{}
	}
	return scenesculpt.Scale3(r.seg[k].dir, e*c.t)
}

func (r *bodyRig) Motion(spec *bodySliderSpec) *bodyMotion {
	m := &bodyMotion{spec: spec, delta: make([][3]float64, len(r.joints)), gain: map[int]float64{}}
	for k, j := range r.joints {
		if j.slot == "" {
			continue
		}
		base, _ := slotBase(j.slot)
		if f, ok := spec.stretch[base]; ok {
			if sg, ok := r.seg[k]; ok {
				m.gain[k] = f * sg.length
			}
		}
	}
	var rise float64
	if spec.rise {
		// Each leg lengthens so its foot drops by the legs' mean drop, which the hips rise by.
		var drops [2]float64
		for i, sfx := range []string{"_l", "_r"} {
			for _, s := range []string{"upper_leg", "lower_leg"} {
				k := r.slotJoint[s+sfx]
				drops[i] -= m.gain[k] * scenecore3.Dot3(r.seg[k].dir, r.up)
			}
		}
		rise = (drops[0] + drops[1]) / 2
		for i, sfx := range []string{"_l", "_r"} {
			if drops[i] <= 1e-12 {
				continue
			}
			for _, s := range []string{"upper_leg", "lower_leg"} {
				k := r.slotJoint[s+sfx]
				m.gain[k] *= rise / drops[i]
			}
		}
	}
	hips := r.slotJoint["hips"]
	done := make([]bool, len(r.joints))
	var walk func(i int)
	walk = func(i int) {
		if done[i] {
			return
		}
		done[i] = true
		j := r.joints[i]
		if j.parent >= 0 {
			walk(j.parent)
			pa := r.joints[j.parent]
			m.delta[i] = scenecore1.Add3(m.delta[j.parent], scenecore3.Sub3(r.stretched(m, pa.eff, j.pos), r.stretched(m, pa.eff, pa.pos)))
		}
		if i == hips && rise != 0 {
			m.delta[i] = scenecore1.Add3(m.delta[i], scenesculpt.Scale3(r.up, rise))
		}
	}
	for i := range r.joints {
		walk(i)
	}
	return m
}

// displace is the morph target's world displacement of a vertex at rest world position p weighted to the rig's joints js by ws: the slider's whole motion of it less what the bone offsets already carry it.
func (r *bodyRig) Displace(m *bodyMotion, p [3]float64, js []int, ws []float64) [3]float64 {
	var out [3]float64
	for n, g := range js {
		w := ws[n]
		if w == 0 || g < 0 {
			continue
		}
		k := r.joints[g].eff
		if k < 0 {
			continue
		}
		d := scenecore1.Add3(scenecore3.Sub3(m.delta[k], m.delta[g]), r.stretched(m, k, p))
		base, _ := slotBase(r.joints[k].slot)
		if f, ok := m.spec.inflate[base]; ok {
			if c, ok := r.ctx(k, p); ok {
				d = scenecore1.Add3(d, f(c))
			}
		}
		out = scenecore1.Add3(out, scenesculpt.Scale3(d, w))
	}
	return out
}

// offsets lists the bone offsets of m in joint order: each joint's translation relative to its nearest ancestor joint, carried into its parent node's space.
func (r *bodyRig) Offsets(m *bodyMotion) ([]BodyBoneOffset, error) {
	var out []BodyBoneOffset
	for i, j := range r.joints {
		d := m.delta[i]
		if j.parent >= 0 {
			d = scenecore3.Sub3(d, m.delta[j.parent])
		}
		if scenesculpt.Norm3(d) <= 1e-9 {
			continue
		}
		local := d
		if p := j.node.Parent(); p != nil {
			inv, ok := scenesurfacedeform.SdefInverse(scenesurfacedeform.SdefMat3(p.WorldMatrix()))
			if !ok {
				return nil, fmt.Errorf("joint %s has a singular parent transform", j.node.Name)
			}
			local = scenesurfacedeform.SdefMulVec(inv, d)
		}
		out = append(out, BodyBoneOffset{Joint: j.node.Name, Translation: [3]float64{scenesurfacedeform.SdefRound(local[0]), scenesurfacedeform.SdefRound(local[1]), scenesurfacedeform.SdefRound(local[2])}})
	}
	return out, nil
}

// region is the base slots spec reshapes, in bodySlotOrder.
func (s *bodySliderSpec) Region() []string {
	var out []string
	for _, base := range bodySlotOrder {
		_, a := s.inflate[base]
		_, b := s.stretch[base]
		if a || b {
			out = append(out, base)
		}
	}
	return out
}

// bodyVertexField is every visible skinned vertex of b mapped to the rig: its rest world position and its joints, by rig index, and normalised weights.
type bodyVertexField struct {
	Part *scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	Pos  [][3]float64     `json:"-" yaml:"-" xml:"-"`
	Js   [][4]int
	Ws   [][4]float64
}

func (r *bodyRig) Vertices(b *scenemodel.Built) []bodyVertexField {
	var out []bodyVertexField
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		p := &dp.D.Parts[dp.Pi]
		if !scenecore2.PartSkinned(dp.D, p) || !scenecore2.SkinLengthsMatch(p) {
			continue
		}
		at := scenecore5.RestVertexMatrices(dp.D, p, jms)
		n := len(p.Mesh.Positions)
		f := bodyVertexField{Part: p, Pos: make([][3]float64, n), Js: make([][4]int, n), Ws: make([][4]float64, n)}
		for v := range n {
			f.Pos[v] = scenesurfacedeform.SdefVec(at(v).TransformPoint(p.Mesh.Positions[v]))
			w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
			ws := [4]float32{w.X, w.Y, w.Z, w.W}
			for k := range 4 {
				f.Js[v][k] = -1
				if ws[k] == 0 {
					continue
				}
				if idx := int(p.Skin.Joints[v][k]); idx < len(dp.D.Skin.Joints) {
					if g, ok := r.index[dp.D.Skin.Joints[idx]]; ok {
						f.Js[v][k], f.Ws[v][k] = g, float64(ws[k])
					}
				}
			}
		}
		out = append(out, f)
	}
	return out
}

// inRegion reports whether a vertex weighted to joints js by ws has weight on a bone spec reshapes.
func (r *bodyRig) InRegion(spec *bodySliderSpec, js []int, ws []float64) bool {
	for n, g := range js {
		if g < 0 || ws[n] == 0 || r.joints[g].eff < 0 {
			continue
		}
		base, _ := slotBase(r.joints[r.joints[g].eff].slot)
		_, a := spec.inflate[base]
		_, b := spec.stretch[base]
		if a || b {
			return true
		}
	}
	return false
}

// reflect mirrors a displacement across the rig's centre plane.
func (r *bodyRig) reflect(d [3]float64) [3]float64 {
	return scenecore3.Sub3(d, scenesculpt.Scale3(r.left, 2*scenecore3.Dot3(d, r.left)))
}

// mirrorPairs pairs every vertex of fields, in their order, with the vertex at its mirror image across the rig's centre plane through the hips, within a hundred-thousandth of the model's size, or -1.
func (r *bodyRig) MirrorPairs(fields []bodyVertexField) []int {
	var pos [][3]float64
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, f := range fields {
		for _, p := range f.Pos {
			pos = append(pos, p)
			for c := range 3 {
				lo[c], hi[c] = min(lo[c], p[c]), max(hi[c], p[c])
			}
		}
	}
	tol := max(1e-5*scenesculpt.Dist3(lo, hi), 1e-7)
	key := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	grid := map[[3]int64][]int{}
	for i, p := range pos {
		k := key(p)
		grid[k] = append(grid[k], i)
	}
	origin := r.joints[r.slotJoint["hips"]].pos
	out := make([]int, len(pos))
	for i, p := range pos {
		out[i] = -1
		q := scenecore3.Sub3(p, scenesculpt.Scale3(r.left, 2*scenecore3.Dot3(scenecore3.Sub3(p, origin), r.left)))
		k := key(q)
		best := tol
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, j := range grid[[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}] {
						if d := scenesculpt.Dist3(pos[j], q); d <= best {
							best, out[i] = d, j
						}
					}
				}
			}
		}
	}
	return out
}

// symmetric averages each vertex's displacement with its mirror image's reflected, so a symmetric mesh moves symmetrically even where its skin weights do not quite mirror; a pair with one vertex outside the slider's region stays still.
func (r *bodyRig) Symmetric(d [][3]float64, in []bool, mirror []int) [][3]float64 {
	out := make([][3]float64, len(d))
	for i, j := range mirror {
		switch {
		case j < 0:
			out[i] = d[i]
		case in[i] && in[j]:
			out[i] = scenesculpt.Scale3(scenecore1.Add3(d[i], r.reflect(d[j])), 0.5)
		}
	}
	return out
}

// BodyShapeOffsets returns the bone offsets AddBodyShapes reports for b's skinned humanoid, by slider name, for the sliders that have them, so a tool carrying the sliders elsewhere can follow their whole motion.
func BodyShapeOffsets(b *scenemodel.Built, bones map[string]string) (map[string][]BodyBoneOffset, error) {
	r, err := NewBodyRig(b, bones)
	if err != nil {
		return nil, err
	}
	out := map[string][]BodyBoneOffset{}
	for i := range BodySliders {
		offs, err := r.Offsets(r.Motion(&BodySliders[i]))
		if err != nil {
			return nil, err
		}
		if len(offs) > 0 {
			out[BodySliders[i].Name] = offs
		}
	}
	return out, nil
}
