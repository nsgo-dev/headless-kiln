package animbvh

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairguide"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Spring modes of SpringOptions.Mode.
const (
	// SpringsBake simulates the rig's spring chains over the clip and keys their swing into it.
	SpringsBake = "bake"
	// SpringsLive leaves the chains unkeyed, for an engine that simulates them from the VRMC_springBone setup.
	SpringsLive = "live"
	// SpringsOff does neither.
	SpringsOff = "off"
)

// SpringOptions configures BakeSprings.
type SpringOptions struct {
	// Loop simulates the clip as a cycle: it plays it over until the chains swing the same way each time, keeps the last time and closes what is left of the seam, so the clip still loops.
	Loop bool
	// Map maps the humanoid roles to the rig's bone names, which places the colliders; nil guesses one.
	Map *anim3d.BoneMap
	// Live only clears the chains' keys, for an engine that simulates them from the rig's setup.
	Live bool
}

// SpringReport is what BakeSprings simulated.
type SpringReport struct {
	Chains    int  `json:"chains"`
	Colliders int  `json:"colliders"`
	Loop      bool `json:"loop,omitempty"`
	// Warmup is the seconds simulated before the kept pass: the clip's cycles played over until the swing repeats, or the first pose held while the chains settle.
	Warmup float64 `json:"warmup"`
	// Seam is the largest turn in degrees of a chain joint between the kept cycle's last frame and its first, before the seam was closed; a cycle that settled leaves under a degree.
	Seam float64 `json:"seam,omitempty"`
	// Swing is the largest turn in degrees of a chain joint away from its keyed pose.
	Swing float64 `json:"swing"`
	// HairHits and SkirtHits are how many of the clip's keys pose a vertex swung by a hair or a skirt chain inside a collider its chain should clear, past hitTolerance.
	HairHits  int `json:"hairHits"`
	SkirtHits int `json:"skirtHits"`
	// Hair is how well the hair chains move, nil without any: they are simulated as strands that keep their length, hang by their weight, stream out behind a runner and stay out of the setup's colliders, not by the springs of the setup, which an engine swings them by when they are left live.
	Hair *hairguide.Report `json:"hair,omitempty"`
	// Outdated is set when the setup is on kiln rig's chains but older than SpringSetupVersion: a rig kiln rig -chains wrote before its springs were last tuned, whose chains and weights are older too.
	Outdated bool `json:"outdated,omitempty"`
}

// chainJoint matches the secondary chain joints kiln rig -chains adds: Hair<n>_<k> and Skirt<n>_<k>.
var chainJoint = regexp.MustCompile(`^(Hair|Skirt)(\d+)_(\d+)$`)

// springChain is one of a rig's secondary chains, root first.
type springChain struct {
	kind   string
	name   string
	Joints []int `json:"-" yaml:"-" xml:"-"`
}

// Chain is one of the chains RigChains finds.
type Chain = springChain

// Hair reports whether the chain is one of hair, not of a skirt.
func (c springChain) Hair() bool { return c.kind == "Hair" }

// rigChains returns the rig's Hair and Skirt chains, each a run of joints <kind><n>_0, _1, ... each the child of the one before, in kind then number order.
func RigChains(rig *anim3d.Rig) []springChain {
	type key struct {
		kind string
		n    int
	}
	byChain := map[key]map[int]int{}
	for j := range rig.JointCount() {
		m := chainJoint.FindStringSubmatch(rig.BoneName(j))
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		k, _ := strconv.Atoi(m[3])
		c := key{m[1], n}
		if byChain[c] == nil {
			byChain[c] = map[int]int{}
		}
		byChain[c][k] = j
	}
	var out []springChain
	for c, js := range byChain {
		ch := springChain{kind: c.kind, name: fmt.Sprintf("%s%d", c.kind, c.n)}
		for k := 0; ; k++ {
			j, ok := js[k]
			if !ok || (k > 0 && rig.Parent(j) != ch.Joints[k-1]) {
				break
			}
			ch.Joints = append(ch.Joints, j)
		}
		if len(ch.Joints) >= 2 {
			out = append(out, ch)
		}
	}
	slices.SortFunc(out, func(a, b springChain) int {
		if c := cmp.Compare(b.kind, a.kind); c != 0 {
			return c // Skirt before Hair, as kiln rig lists them
		}
		return cmp.Compare(len(a.name), len(b.name))*2 + cmp.Compare(a.name, b.name)
	})
	return out
}

// springParams are a chain kind's spring settings for a 1.6 m character, from its root joint to its last; BakeSprings scales the lengths and speeds to the rig's height.
type springParams struct {
	stiffRoot, stiffTip float64
	drag                float64
	gravity             float64
	hitRadius           float64
}

// Hair is stiffer than a skirt, as its locks lie close over the head and over one another, and a soft swing turns them through both, and damped more, so it settles sooner; neither has gravity, which would pull the chains off their rest pose into the body.
var chainParams = map[string]springParams{
	"Hair":  {stiffRoot: 14, stiffTip: 7, drag: 0.6, gravity: 0, hitRadius: 0.03},
	"Skirt": {stiffRoot: 9, stiffTip: 4, drag: 0.35, gravity: 0, hitRadius: 0.08},
}

// faceLockStiff and faceLockDrag set the locks beside the face, kiln rig's Hair1 and Hair7, apart from the rest of the hair: they hang an inch from the cheeks and the neck, so they swing stiffer and settle sooner, or a jump's landing throws them through the jaw.
const (
	faceLockStiff = 3
	faceLockDrag  = 0.6
)

// SpringSetupVersion is the version of the setup AutoSpringSetup writes, carried in the extension's extras as kilnSprings; it goes up whenever the setup changes, so BakeSprings can tell a rig written before (see SpringReport.Outdated) and kiln character rigs it again.
const SpringSetupVersion = 2

// referenceHeight is the character height chainParams are set for.
const referenceHeight = 1.6

// The VRMC_springBone 1.0 JSON kiln writes, which gltf.Document.SpringBone reads back.
type (
	vrmcSpringBone struct {
		SpecVersion    string              `json:"specVersion"`
		Colliders      []vrmcCollider      `json:"colliders,omitempty"`
		ColliderGroups []vrmcColliderGroup `json:"colliderGroups,omitempty"`
		Springs        []vrmcSpring        `json:"springs"`
		Extras         *springExtras       `json:"extras,omitempty"`
	}
	// springExtras marks a setup AutoSpringSetup wrote with the SpringSetupVersion it wrote.
	springExtras struct {
		KilnSprings int `json:"kilnSprings"`
	}
	vrmcCollider struct {
		Node  int       `json:"node"`
		Shape vrmcShape `json:"shape"`
	}
	vrmcShape struct {
		Sphere  *vrmcSphere  `json:"sphere,omitempty"`
		Capsule *vrmcCapsule `json:"capsule,omitempty"`
	}
	vrmcSphere struct {
		Offset [3]float32 `json:"offset"`
		Radius float32    `json:"radius"`
	}
	vrmcCapsule struct {
		Offset [3]float32 `json:"offset"`
		Radius float32    `json:"radius"`
		Tail   [3]float32 `json:"tail"`
	}
	vrmcColliderGroup struct {
		Name      string `json:"name"`
		Colliders []int  `json:"colliders"`
	}
	vrmcSpring struct {
		Name           string      `json:"name"`
		Joints         []vrmcJoint `json:"joints"`
		ColliderGroups []int       `json:"colliderGroups,omitempty"`
	}
	vrmcJoint struct {
		Node         int        `json:"node"`
		HitRadius    float32    `json:"hitRadius"`
		Stiffness    float32    `json:"stiffness"`
		GravityPower float32    `json:"gravityPower"`
		GravityDir   [3]float32 `json:"gravityDir"`
		DragForce    float32    `json:"dragForce"`
	}
)

// collider is one fitted collision volume: a capsule from a to b, or a sphere at a when b equals a, in rest model space, on joint.
type collider struct {
	joint  int
	a, b   math3d.Vec3
	radius float64
}

// distance is how far p is from the collider's axis.
func (c collider) Distance(p math3d.Vec3) float64 {
	return float64(p.Sub(ClosestOnSegment(c.a, c.b, p)).Len())
}

func ClosestOnSegment(a, b, p math3d.Vec3) math3d.Vec3 {
	d := b.Sub(a)
	l := d.LenSq()
	if l < 1e-12 {
		return a
	}
	t := math3d.Clamp(p.Sub(a).Dot(d)/l, 0, 1)
	return a.Add(d.Scale(t))
}

// SpringSetupOptions are what SpringSetup takes from the caller rather than fitting itself.
type SpringSetupOptions struct {
	// HairColliders, when set, are the colliders the hair chains swing clear of in place of the ones fitted to the skin: exact sizes from the template the hair was built on.
	HairColliders []ExplicitCollider
	// FaceLocks name the hair chains that hang beside the face, which swing stiffer and settle sooner; nil takes kiln rig's Hair1 and Hair7.
	FaceLocks []string
	// Thick gives each hair chain, by name, how far the hair reaches from each of its joints toward the body, as hairguide.Layout.Thicken measures it: then HairColliders are taken at their full size, for the chains clear them as they lie.
	Thick map[string][]float64
}

// ExplicitCollider is a sphere, when A equals B, or a capsule from A to B, at rest in model space, on the joint of humanoid role Bone.
type ExplicitCollider struct {
	Bone   string
	A, B   [3]float64
	Radius float64
}

// AutoSpringSetup is SpringSetup with every collider fitted and kiln rig's face locks.
func AutoSpringSetup(doc *gltf.Document, m *anim3d.BoneMap) (json.RawMessage, error) {
	return SpringSetup(doc, m, SpringSetupOptions{})
}

// SpringSetup fits a VRMC_springBone setup to doc's Hair and Skirt chains, as kiln rig -chains names them, and returns it as the extension's JSON, nil when the rig has no chains. kiln rig -chains writes it into the rig, where kiln clip, kiln vrm and NSGo Game's spring bones all read it. Each chain gets its kind's stiffness, falling from root to tip, drag, gravity and hit radius, scaled to the rig's height. The skirt chains collide with capsules on the hips and the legs and the hair chains with a sphere on the head and capsules on the neck and chest, each as thick as the skin around its bone but never reaching a chain joint at rest, so the rest pose stays still.
func SpringSetup(doc *gltf.Document, m *anim3d.BoneMap, o SpringSetupOptions) (json.RawMessage, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, fmt.Errorf("springs: %w", err)
	}
	chains := RigChains(rig)
	if len(chains) == 0 {
		return nil, nil
	}
	if m == nil {
		m = animcore.InferredBoneMap(doc, rig)
	}
	rp := animclipedit.NewRigPose(rig)
	bone := func(role string) int {
		if b, ok := m.Bones[role]; ok {
			if j, ok := rig.BoneIndex(b); ok {
				return j
			}
		}
		return -1
	}
	// The rig's height scales the settings: its lowest and highest joints, at least the hips' height.
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, g := range rp.RestG {
		lo, hi = min(lo, float64(g.Pos.Y)), max(hi, float64(g.Pos.Y))
	}
	height := max(hi-min(lo, 0), 1e-3)
	if h := headTop(doc, rp, bone("Head")); h > hi {
		height = h - min(lo, 0)
	}
	scale := height / referenceHeight

	// Each bone's skin: the rest positions of the vertices weighted most to it.
	skin := map[int][]math3d.Vec3{}
	animclipedit.RestSkin(doc, rp, func(p math3d.Vec3, j int, w float32) {
		if w >= 0.6 {
			skin[j] = append(skin[j], p)
		}
	})
	// skinRadius is the median distance of a bone's skin from its axis a-b, 0 without skin.
	skinRadius := func(j int, a, b math3d.Vec3) float64 {
		var d []float64
		for _, p := range skin[j] {
			d = append(d, float64(p.Sub(ClosestOnSegment(a, b, p)).Len()))
		}
		if len(d) < 8 {
			return 0
		}
		slices.Sort(d)
		return d[len(d)/2]
	}
	capsule := func(j, to int) *collider {
		if j < 0 || to < 0 {
			return nil
		}
		a, b := rp.RestG[j].Pos, rp.RestG[to].Pos
		return &collider{joint: j, a: a, b: b, radius: skinRadius(j, a, b)}
	}
	groups := map[string][]*collider{}
	for _, side := range []string{"Left", "Right"} {
		groups["Skirt"] = append(groups["Skirt"], capsule(bone(side+"UpperLeg"), bone(side+"LowerLeg")), capsule(bone(side+"LowerLeg"), bone(side+"Foot")))
	}
	// The pelvis: a capsule across the hip joints as thick as the thighs, which the skirt's own weights to the hips do not inflate.
	if h, l, r := bone("Hips"), bone("LeftUpperLeg"), bone("RightUpperLeg"); h >= 0 && l >= 0 && r >= 0 {
		var thigh float64
		for _, c := range groups["Skirt"] {
			if c != nil && (c.joint == l || c.joint == r) {
				thigh = max(thigh, c.radius)
			}
		}
		groups["Skirt"] = append(groups["Skirt"], &collider{joint: h, a: rp.RestG[l].Pos, b: rp.RestG[r].Pos, radius: thigh})
	}
	if len(o.HairColliders) > 0 {
		for _, c := range o.HairColliders {
			if j := bone(c.Bone); j >= 0 {
				v := func(p [3]float64) math3d.Vec3 {
					return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
				}
				groups["Hair"] = append(groups["Hair"], &collider{joint: j, a: v(c.A), b: v(c.B), radius: c.Radius})
			}
		}
	} else {
		groups["Hair"] = append(groups["Hair"], capsule(bone("Neck"), bone("Head")), capsule(bone("Chest"), bone("Neck")))
	}
	if h := bone("Head"); h >= 0 && len(skin[h]) >= 8 && len(o.HairColliders) == 0 {
		// The skull: a sphere at the middle of the head's skin, as wide as its median reach.
		var c math3d.Vec3
		for _, p := range skin[h] {
			c = c.Add(p)
		}
		c = c.Scale(1 / float32(len(skin[h])))
		groups["Hair"] = append(groups["Hair"], &collider{joint: h, a: c, b: c, radius: skinRadius(h, c, c)})
	}

	// Each segment's tail is held off the colliders by its hit radius: half the gap to the neighbouring chains' tails, so the chains between them cover the cloth or hair, but never past a collider's skin at rest; a collider the rest pose reaches into shrinks to clear it, so the rest pose pushes nothing.
	margin := 0.004 * scale
	hits := make([][]float64, len(chains))
	for ci, ch := range chains {
		hits[ci] = make([]float64, len(ch.Joints))
		if thick := o.Thick[ch.name]; len(thick) == len(ch.Joints) {
			copy(hits[ci], thick[1:])
			continue
		}
		for k := range len(ch.Joints) - 1 {
			tail := rp.RestG[ch.Joints[k+1]].Pos
			gap := math.Inf(1)
			for _, nb := range chainNeighbours(chains, ci) {
				if k+1 < len(chains[nb].Joints) {
					gap = min(gap, float64(tail.Sub(rp.RestG[chains[nb].Joints[k+1]].Pos).Len()))
				}
			}
			hit := min(gap/2, chainParams[ch.kind].hitRadius*scale)
			for _, c := range groups[ch.kind] {
				if c != nil && c.radius > 0 {
					hit = min(hit, c.Distance(tail)-c.radius-margin)
				}
			}
			hits[ci][k] = max(0, hit)
		}
	}
	sb := vrmcSpringBone{SpecVersion: gltf.VRMCSpringBoneSpecVersion, Extras: &springExtras{KilnSprings: SpringSetupVersion}}
	groupIndex := map[string]int{}
	for _, kind := range []string{"Skirt", "Hair"} {
		var idx []int
		for _, c := range groups[kind] {
			if c == nil || c.radius <= 0 {
				continue
			}
			r := c.radius
			for ci, ch := range chains {
				if ch.kind != kind || o.Thick[ch.name] != nil {
					continue
				}
				for k := range len(ch.Joints) - 1 {
					r = min(r, c.Distance(rp.RestG[ch.Joints[k+1]].Pos)-hits[ci][k]-margin)
				}
			}
			if r < 0.25*c.radius {
				continue
			}
			inv := rp.RestG[c.joint].Inverse()
			a, b := inv.TransformPoint(c.a), inv.TransformPoint(c.b)
			shape := vrmcShape{Capsule: &vrmcCapsule{Offset: arr3(a), Radius: float32(r), Tail: arr3(b)}}
			if c.a == c.b {
				shape = vrmcShape{Sphere: &vrmcSphere{Offset: arr3(a), Radius: float32(r)}}
			}
			sb.Colliders = append(sb.Colliders, vrmcCollider{Node: c.joint, Shape: shape})
			idx = append(idx, len(sb.Colliders)-1)
		}
		if len(idx) > 0 {
			groupIndex[kind] = len(sb.ColliderGroups)
			sb.ColliderGroups = append(sb.ColliderGroups, vrmcColliderGroup{Name: kind, Colliders: idx})
		}
	}
	for ci, ch := range chains {
		p := chainParams[ch.kind]
		faceLock := chainNumber(ch.name) == 1 || chainNumber(ch.name) == 7
		if o.FaceLocks != nil {
			faceLock = slices.Contains(o.FaceLocks, ch.name)
		}
		if ch.kind == "Hair" && faceLock {
			p.stiffRoot, p.stiffTip, p.drag = p.stiffRoot*faceLockStiff, p.stiffTip*faceLockStiff, faceLockDrag
		}
		sp := vrmcSpring{Name: ch.name}
		if g, ok := groupIndex[ch.kind]; ok {
			sp.ColliderGroups = []int{g}
		}
		for k, j := range ch.Joints {
			f := min(1, float64(k)/float64(max(1, len(ch.Joints)-2)))
			sp.Joints = append(sp.Joints, vrmcJoint{
				Node:         j,
				HitRadius:    float32(hits[ci][k]),
				Stiffness:    float32((p.stiffRoot + (p.stiffTip-p.stiffRoot)*f) * scale),
				GravityPower: float32(p.gravity * scale),
				GravityDir:   [3]float32{0, -1, 0},
				DragForce:    float32(p.drag),
			})
		}
		sb.Springs = append(sb.Springs, sp)
	}
	return json.Marshal(sb)
}

// chainNeighbours returns the chains beside chains[ci] of its kind: a skirt's chains go all round by number, so the first and last are neighbours too; a hair chain's neighbours are the chains numbered one either side of it, as kiln rig numbers them by their eighth of the way round the head, so chains across a sector without hair, the face's among them, or a lock numbered apart, have none there.
func chainNeighbours(chains []springChain, ci int) []int {
	var same []int
	for i, ch := range chains {
		if ch.kind == chains[ci].kind {
			same = append(same, i)
		}
	}
	at := slices.Index(same, ci)
	var out []int
	switch {
	case len(same) < 2:
	case chains[ci].kind == "Skirt" && len(same) > 2:
		out = []int{same[(at+len(same)-1)%len(same)], same[(at+1)%len(same)]}
	case chains[ci].kind == "Hair":
		n := chainNumber(chains[ci].name)
		for _, i := range same {
			if m := chainNumber(chains[i].name); m == n-1 || m == n+1 {
				out = append(out, i)
			}
		}
	default:
		if at > 0 {
			out = append(out, same[at-1])
		}
		if at+1 < len(same) {
			out = append(out, same[at+1])
		}
	}
	return out
}

// chainNumber is the number of a chain named <kind><n>, -10 without one.
func chainNumber(name string) int {
	i := strings.IndexFunc(name, func(r rune) bool { return r >= '0' && r <= '9' })
	if i < 0 {
		return -10
	}
	n, err := strconv.Atoi(name[i:])
	if err != nil {
		return -10
	}
	return n
}

func arr3(v math3d.Vec3) [3]float32 { return [3]float32{v.X, v.Y, v.Z} }

// headTop is the height of the highest vertex weighted most to the head joint, -Inf without one.
func headTop(doc *gltf.Document, rp *animclipedit.RigPose, head int) float64 {
	top := math.Inf(-1)
	if head < 0 {
		return top
	}
	animclipedit.RestSkin(doc, rp, func(p math3d.Vec3, j int, w float32) {
		if j == head || rp.Rig.IsDescendant(head, j) {
			top = max(top, float64(p.Y))
		}
	})
	return top
}

// springStep is the simulation step BakeSprings feeds the springs: anim3d.SpringBones integrates at 60 Hz, so each step is one of its own.
const springStep = 1.0 / 60

// maxWarmupCycles bounds how many times BakeSprings plays a looping clip before keeping a pass, and settleSeconds is how long it holds a one-shot clip's first pose.
const (
	maxWarmupCycles = 12
	settleSeconds   = 1.5
)

// ErrNoSpringSetup is BakeSprings' error for a rig with hair or skirt chains but no VRMC_springBone setup, as kiln rig wrote before it carried one.
var ErrNoSpringSetup = errors.New("the rig has hair or skirt chains but no VRMC_springBone setup; rig it again with kiln rig -chains")

// BakeSprings simulates the spring chains of doc's VRMC_springBone setup over an and returns it with the chains' swing keyed in, at an's key times. A rig without a setup returns an unchanged and a nil report, and ErrNoSpringSetup when it has chains. The chains' keys in an are replaced: the springs pull each chain toward its rest pose carried by the body, as an engine's springs do on an unkeyed chain. A Loop clip is simulated in the frame travelling with its hips' mean speed, so it loops in place.
func BakeSprings(doc *gltf.Document, an scenecore4.GLBNodeAnimation, o SpringOptions) (scenecore4.GLBNodeAnimation, *SpringReport, error) {
	rep := &SpringReport{Loop: o.Loop}
	if doc.Extensions[gltf.ExtVRMCSpringBone] == nil {
		if rig, err := anim3d.NewRigAllSkins(doc); err == nil && len(RigChains(rig)) > 0 {
			return an, nil, ErrNoSpringSetup
		}
		return an, nil, nil
	}
	sb, err := doc.SpringBone()
	if err != nil || sb == nil {
		return an, nil, fmt.Errorf("springs: %v", err)
	}
	// The hair swings as strands (see swingHair), everything else by the springs an engine has.
	chains := springChainsOf(sb)
	cloth, clothSwings := withoutHair(doc, chains)
	sim, err := anim3d.SpringBonesFromGLTF(cloth)
	if err != nil {
		return an, nil, fmt.Errorf("springs: %w", err)
	}
	rep.Chains, rep.Colliders = len(sb.Springs), len(sb.Colliders)
	rep.Outdated = OutdatedSetup(doc)
	rig := sim.Rig()
	if rig == nil || len(an.Times) == 0 {
		return an, nil, errors.New("springs: the model has no skeleton or the clip no keys")
	}
	rp := animclipedit.NewRigPose(rig)
	n := rig.JointCount()
	// The joints the springs turn, moved, and those the strands do, hair: every joint of a spring but its last, whose own turn nothing drives.
	var moved, hair []int
	for ci, sp := range sb.Springs {
		for k := 0; k+1 < len(sp.Joints); k++ {
			j := sp.Joints[k].Node
			switch {
			case j < 0 || j >= n || slices.Contains(moved, j) || slices.Contains(hair, j):
			case clothSwings && cloth == doc || chains[ci].kind != "Hair":
				moved = append(moved, j)
			default:
				hair = append(hair, j)
			}
		}
	}
	frames, err := ClipFrames(rp, an)
	if err != nil {
		return an, nil, err
	}
	for _, f := range frames {
		for _, j := range append(slices.Clone(moved), hair...) {
			f[j].Rot = rp.RestLocal[j].Rot
		}
	}
	m := o.Map
	if m == nil {
		m = animcore.InferredBoneMap(doc, rig)
	}
	follow := legFollow
	if scenegarments.HasOutfitSkirt(doc) {
		// The fitted tiers share their chains down to the hem. Lift them together to clear the leading thigh.
		follow = .75
	}
	followLegs(rp, frames, chains, m, follow, colliderRadii(sb))
	if o.Live {
		rep.Loop = false
		return finishSprings(rp, an, frames, rep)
	}
	times := an.Times
	// travel is how far a cycle carries the hips, which a looping clip's next cycle starts from.
	var travel math3d.Vec3
	if o.Loop {
		if b, ok := m.Bones["Hips"]; ok {
			if h, ok := rig.BoneIndex(b); ok {
				first, last := rp.Globals(frames[0])[h].Pos, rp.Globals(frames[len(frames)-1])[h].Pos
				travel = last.Sub(first)
				travel.Y = 0
			}
		}
	}

	pose := anim3d.Pose{Joints: make([]math3d.Transform, n)}
	at := func(k int, s float32) []math3d.Transform {
		if s <= 0 || k+1 >= len(frames) {
			return frames[k]
		}
		for j := range n {
			pose.Joints[j] = frames[k][j].Lerp(frames[k+1][j], s)
		}
		return pose.Joints
	}
	step := func(local []math3d.Transform, world math3d.Mat4, dt float32) []math3d.Transform {
		if &local[0] != &pose.Joints[0] {
			copy(pose.Joints, local)
		}
		return sim.Apply(pose, world, dt).Joints
	}
	// pass plays the clip once from origin, returning each key's spring-turned local rotations of the moved joints.
	total := float64(times[len(times)-1] - times[0])
	// pass plays the clip once, returning each key's spring-turned local rotations of the moved joints. A cycle is played in the frame that travels with it, so its steady speed drags nothing behind and only its bounce, sway and turns swing the chains, as springs simulated about a character's root do; each pass then starts where the last ended.
	pass := func() [][]math3d.Quat {
		out := make([][]math3d.Quat, len(frames))
		world := func(t float64) math3d.Mat4 {
			if total <= 0 {
				return math3d.Mat4Identity()
			}
			return math3d.Translate(travel.Scale(float32(-(t - float64(times[0])) / total)))
		}
		res := step(frames[0], world(float64(times[0])), 0)
		out[0] = pick(res, moved)
		for k := 0; k+1 < len(frames); k++ {
			dt := float64(times[k+1] - times[k])
			sub := max(1, int(math.Round(dt/springStep)))
			for s := 1; s <= sub; s++ {
				f := float64(s) / float64(sub)
				res = step(at(k, float32(f)), world(float64(times[k])+f*dt), float32(dt/float64(sub)))
			}
			out[k+1] = pick(res, moved)
		}
		return out
	}
	var kept [][]math3d.Quat
	if len(moved) == 0 {
		kept = make([][]math3d.Quat, len(frames))
	} else if o.Loop && total > 0 {
		var prev [][]math3d.Quat
		for i := range maxWarmupCycles {
			kept = pass()
			// Every pass before the kept one is warm-up.
			rep.Warmup = float64(i) * total
			if prev != nil && maxTurn(prev, kept) < 0.25 {
				break
			}
			prev = kept
		}
	} else {
		world := math3d.Mat4Identity()
		step(frames[0], world, 0)
		for range int(settleSeconds / springStep) {
			step(frames[0], world, springStep)
		}
		rep.Warmup = settleSeconds
		kept = pass()
	}
	if o.Loop && len(kept) > 1 {
		// Close the seam: each key turns by its share of the difference between the last key and the first, so the last equals the first.
		last := len(kept) - 1
		for i := range moved {
			d := kept[last][i].Inverse().Mul(kept[0][i]).Norm()
			if d.W < 0 {
				d = math3d.Quat{X: -d.X, Y: -d.Y, Z: -d.Z, W: -d.W}
			}
			rep.Seam = max(rep.Seam, QuatAngle(d))
			for k := range kept {
				kept[k][i] = kept[k][i].Mul(math3d.QuatIdentity().Slerp(d, float32(k)/float32(last))).Norm()
			}
		}
	}
	smoothSprings(rp, frames, kept, moved, chains)
	for k, f := range frames {
		for i, j := range moved {
			rep.Swing = max(rep.Swing, QuatAngle(f[j].Rot.Inverse().Mul(kept[k][i])))
			f[j].Rot = kept[k][i]
		}
	}
	if len(hair) > 0 {
		if rep.Hair = swingHair(doc, rp, frames, times, sb, chains, m, o.Loop, travel); rep.Hair != nil {
			rep.Warmup = max(rep.Warmup, rep.Hair.Warmup)
			for _, f := range frames {
				for _, j := range hair {
					rep.Swing = max(rep.Swing, QuatAngle(rp.RestLocal[j].Rot.Inverse().Mul(f[j].Rot)))
				}
			}
			for _, v := range []*float64{&rep.Hair.Seam, &rep.Hair.Step, &rep.Hair.Inside, &rep.Hair.Stretch, &rep.Hair.Warmup} {
				*v = animcore.R6(*v)
			}
		}
	}
	rep.Warmup, rep.Seam, rep.Swing = animcore.R6(rep.Warmup), animcore.R6(rep.Seam), animcore.R6(rep.Swing)
	rep.HairHits, rep.SkirtHits = chainHits(doc, rp, frames, sb)
	return finishSprings(rp, an, frames, rep)
}

// finishSprings writes frames as an's replacement, with its name and events.
func finishSprings(rp *animclipedit.RigPose, an scenecore4.GLBNodeAnimation, frames [][]math3d.Transform, rep *SpringReport) (scenecore4.GLBNodeAnimation, *SpringReport, error) {
	c := animcore.SampledClip{Frames: frames}
	for _, t := range an.Times {
		c.Times = append(c.Times, float64(t))
	}
	out := rp.Animation(an.Name, c)
	out.Events = an.Events
	// The springs move joints only; the clip's morph weights pass through.
	for _, ch := range an.Channels {
		if ch.Path == "weights" {
			out.Channels = append(out.Channels, ch)
		}
	}
	return out, rep, nil
}

// legFollow is the share of the thighs' mean forward or backward swing that the skirt chain straight in front of or behind the hips takes before its spring, as a game rig's skirt helper bones do. It is half, not all of it, because the layers of cloth resting on the body keep the body's weights: the farther the chains turn from them, the more a layered skirt's frills fan apart, which shows more than a knee pressing into the skirt's inside.
const legFollow = 0.5

// legSide is how much more of a thigh's swing the chain at the thigh's side of the skirt takes than the one at the other side: each takes (1 ± legSide)/2 of it, so a single raised knee lifts its own side more, yet neighbouring chains turn within a few degrees of each other.
const legSide = 0.5

// legStep is the most, in radians, a skirt chain's thigh-following turn may differ from either neighbour's: cloth skinned across two chains folds and its layers fan apart once the chains turn much further apart than this.
const legStep = 0.35

// skirtHelper names the helper joint kiln rig puts between Hips and a skirt chain's root.
func skirtHelper(chain string) string { return chain + "_root" }

// followLegs turns every skirt chain in frames about the hips' left-right axis by a share of the thighs' forward or backward swing relative to the hips, so a raised knee lifts the skirt in front of it instead of passing through it, and the springs swing the skirt about that. It turns the chain's helper joint, <chain>_root, which no spring simulates, so every engine plays it; on a rig without helpers it turns the chain's root. The share varies smoothly all round the skirt: a chain takes each thigh's swing more the farther it hangs to that thigh's side, by legSide, and a forward swing most in front of the hips, half as much at the sides and none behind, a backward one the other way round, and no chain turns more than legStep from its neighbours, so the layers of cloth between them do not shear; a thigh's twist and sideways swing, which push the skirt along itself, are left to the springs and colliders. Where that share is not enough to keep a knee or a shin, thick as the collider radius holds for its joint says, inside a long robe, the chain turns as far as it takes to clear it (see legClear).
func followLegs(rp *animclipedit.RigPose, frames [][]math3d.Transform, chains []springChain, m *anim3d.BoneMap, followShare float64, radius map[int]float64) {
	bone := func(role string) int {
		if j, ok := rp.Rig.BoneIndex(m.Bones[role]); ok && m.Bones[role] != "" {
			return j
		}
		return -1
	}
	hips, legs := bone("Hips"), [2]int{bone("LeftUpperLeg"), bone("RightUpperLeg")}
	if hips < 0 || legs[0] < 0 || legs[1] < 0 {
		return
	}
	// down is each thigh's rest direction toward its knee.
	var down [2]math3d.Vec3
	for i, l := range legs {
		kids := rp.Children(l)
		if len(kids) == 0 {
			return
		}
		down[i] = rp.RestG[kids[0]].Pos.Sub(rp.RestG[l].Pos)
	}
	type follow struct {
		joint int
		// share is the chain's share of each thigh's swing; front the cosine of its angle from the front of the hips, 1 in front and -1 behind.
		share [2]float64
		front float64
		cloth legClear
		tip   math3d.Vec3
		// rest is cloth's turn for each of legPoints at rest.
		rest [2][]float64
	}
	// knees and feet are the joints whose places say where each leg pushes into the cloth, and thick how thick the leg is there.
	var knees, feet [2]int
	var thick [2]float64
	for i, l := range legs {
		knees[i], feet[i] = rp.Children(l)[0], -1
		thick[i] = radius[l]
		if kids := rp.Children(knees[i]); len(kids) > 0 {
			feet[i] = kids[0]
		}
	}
	// legPoints are places down the middle of leg i from the hips in pose g, close enough together for one to lie by the hem of the shortest skirt: down the thigh to the knee and down the shin to the ankle.
	legPoints := func(g []math3d.Transform, i int) []math3d.Vec3 {
		hip, knee := g[legs[i]].Pos.Sub(g[hips].Pos), g[knees[i]].Pos.Sub(g[hips].Pos)
		var out []math3d.Vec3
		for t := float32(0.1); t < 1.05; t += 0.1 {
			out = append(out, hip.Lerp(knee, t))
		}
		if feet[i] >= 0 {
			foot := g[feet[i]].Pos.Sub(g[hips].Pos)
			for _, t := range []float32{0.25, 0.5, 0.75, 1} {
				out = append(out, knee.Lerp(foot, t))
			}
		}
		return out
	}
	var fs []follow
	centre := rp.RestG[hips].Pos
	at := map[int]int{}
	for ci, ch := range chains {
		if ch.kind != "Skirt" || len(ch.Joints) < 2 || rp.Parents[ch.Joints[0]] < 0 {
			continue
		}
		joint := ch.Joints[0]
		if h := rp.Parents[joint]; rp.Rig.BoneName(h) == skirtHelper(ch.name) {
			joint = h
		}
		tip := rp.RestG[ch.Joints[len(ch.Joints)-1]].Pos
		a := math.Atan2(float64(tip.X-centre.X), float64(tip.Z-centre.Z))
		f := follow{joint: joint, front: math.Cos(a)}
		for i, l := range legs {
			side := 1.0
			if rp.RestG[l].Pos.X < centre.X {
				side = -1
			}
			f.share[i] = (1 + legSide*side*math.Sin(a)) / 2
		}
		f.cloth = newLegClear(rp, ch, centre, a)
		beside := math.Pi / 2
		for _, n := range chainNeighbours(chains, ci) {
			q := rp.RestG[chains[n].Joints[len(chains[n].Joints)-1]].Pos.Sub(centre)
			beside = min(beside, math.Abs(math.Remainder(math.Atan2(float64(q.X), float64(q.Z))-a, 2*math.Pi)))
		}
		f.cloth.room = clearRoom * beside
		for i := range legs {
			for _, p := range legPoints(rp.RestG, i) {
				f.rest[i] = append(f.rest[i], f.cloth.turn(p, thick[i]))
			}
		}
		at[ci] = len(fs)
		fs = append(fs, f)
	}
	if len(fs) == 0 {
		return
	}
	// The two diagonal chains share each centre fold on a compact skirt. Restore the forward projection lost when interpolating between them.
	if len(fs) == 4 {
		diagonal := true
		for ci := range at {
			if chainNumber(chains[ci].name)%2 != 1 {
				diagonal = false
				break
			}
		}
		if diagonal {
			for i := range fs {
				fs[i].front = max(-1, min(1, math.Sqrt2*fs[i].front))
			}
		}
	}
	// far[i][j] is how far the turns of fs[i] and fs[j] may differ: the steps between the chains from one to the other, the shorter way round.
	far := make([][]float64, len(fs))
	for i := range far {
		far[i] = make([]float64, len(fs))
		for j := range far[i] {
			if i != j {
				far[i][j] = math.Inf(1)
			}
		}
	}
	for ci, i := range at {
		fs[i].tip = rp.RestG[chains[ci].Joints[len(chains[ci].Joints)-1]].Pos
	}
	for ci, i := range at {
		for _, n := range chainNeighbours(chains, ci) {
			if j, ok := at[n]; ok {
				long := max(fs[i].tip.Sub(rp.RestG[fs[i].joint].Pos).Len(), fs[j].tip.Sub(rp.RestG[fs[j].joint].Pos).Len(), 1e-9)
				// Moved apart by the gap between their hems, the cloth between the two would stretch to twice its width, and the springs add to what this allows.
				step := min(legStep, float64(0.45*float64(fs[i].tip.Sub(fs[j].tip).Len()/long)))
				far[i][j], far[j][i] = min(far[i][j], step), min(far[j][i], step)
			}
		}
	}
	for k := range fs {
		for i := range fs {
			for j := range fs {
				far[i][j] = min(far[i][j], far[i][k]+far[k][j])
			}
		}
	}
	turns := make([]float64, len(fs))
	for _, f := range frames {
		// The turn is the helper's alone: whatever the clip keyed on it before is replaced, so baking a clip twice does not add the thighs' swing twice.
		for _, fl := range fs {
			f[fl.joint].Rot = rp.RestLocal[fl.joint].Rot
		}
		g := rp.Globals(f)
		hipTurn := g[hips].Rot.Mul(rp.RestG[hips].Rot.Inverse())
		// pitch is each thigh's swing about the hips' left-right axis, negative forward.
		var pitch [2]float64
		for i, l := range legs {
			swing := hipTurn.Inverse().Mul(g[l].Rot.Mul(rp.RestG[l].Rot.Inverse())).Norm()
			d0, d1 := down[i], swing.RotateVec3(down[i])
			pitch[i] = math.Atan2(float64(d0.Y*d1.Z-d0.Z*d1.Y), float64(d0.Y*d1.Y+d0.Z*d1.Z))
		}
		for n, fl := range fs {
			// A thigh pushes the chains on the side it swings toward and draws the rest of the skirt after them, less the farther round they hang.
			turns[n] = 0
			for i := range legs {
				push := fl.front
				if pitch[i] > 0 {
					push = -push
				}
				turns[n] += followShare * fl.share[i] * (1 + push) / 2 * pitch[i]
			}
			for i := range legs {
				for k, p := range legPoints(g, i) {
					p = hipTurn.Inverse().RotateVec3(p)
					// A leg as thick as the tight skirt round it at rest needs no turn there.
					if need := fl.cloth.turn(p, thick[i]) - fl.rest[i][k]; need*fl.front < 0 {
						if fl.front > 0 {
							turns[n] = min(turns[n], need)
						} else {
							turns[n] = max(turns[n], need)
						}
					}
				}
			}
		}
		boundTurns(turns, far)
		for n, fl := range fs {
			q := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(turns[n]))
			parent := g[rp.Parents[fl.joint]].Rot
			world := hipTurn.Mul(q).Mul(hipTurn.Inverse()).Mul(g[fl.joint].Rot)
			f[fl.joint].Rot = parent.Inverse().Mul(world).Norm()
		}
	}
}

// legClear is where a skirt chain's cloth hangs at rest, for turn to tell how far the chain must turn for a leg not to push through it.
type legClear struct {
	// angle is the chain's angle round the hips, 0 in front and positive to the left; pivot the distance of its helper out from the hips' axis and its height over the hips, and cloth the same of its joints below.
	angle float64
	pivot [2]float64
	cloth [][2]float64
	// room is how much farther the chain turns, in radians, see clearRoom.
	room float64
}

// clearStep is how many radians round the skirt from a leg a chain still turns as far as the leg needs; from there to twice that it turns less and less.
const clearStep = math.Pi / 4

// clearRoom is how much more than its own cloth needs a chain in front or behind turns, as a share of the angle round the hips to the chain beside it: the cloth drawn between two chains lies nearer the leg than either, and the springs swing it back a little.
const clearRoom = 0.3

// clearMost is the most, in radians, a chain turns to clear a leg.
const clearMost = 1.2

func newLegClear(rp *animclipedit.RigPose, ch springChain, centre math3d.Vec3, angle float64) legClear {
	at := func(j int) [2]float64 {
		p := rp.RestG[j].Pos.Sub(centre)
		return [2]float64{math.Hypot(float64(p.X), float64(p.Z)), float64(p.Y)}
	}
	c := legClear{angle: angle, pivot: at(ch.Joints[0])}
	for _, j := range ch.Joints[1:] {
		c.cloth = append(c.cloth, at(j))
	}
	return c
}

// turn is how far about the hips' left-right axis, negative forward, the chain must turn for a part of a leg at p from the hips, as thick as radius, to stay under the cloth: 0 when the leg is under it already, on the far side of the skirt or clear of the hem.
func (c legClear) turn(p math3d.Vec3, radius float64) float64 {
	dir := 1.0
	if math.Cos(c.angle) < 0 {
		dir = -1
	}
	// Seen from the side, in front or behind: out is how far the cloth and the leg stand from the hips' axis on the chain's side, at the leg's distance to the left or right.
	aside := math.Abs(float64(p.X))
	flat := func(q [2]float64) [2]float64 {
		return [2]float64{math.Sqrt(max(float64(q[0]*q[0])-float64(aside*aside), float64(0.25*q[0]*q[0]))), q[1]}
	}
	pivot := flat(c.pivot)
	leg := [2]float64{dir*float64(p.Z) - pivot[0], pivot[1] - float64(p.Y)}
	mid := math.Hypot(leg[0], leg[1])
	if mid < 1.2*radius {
		// The leg starts here, where the skirt hangs from the hips.
		return 0
	}
	// The cloth touches the leg where the line from the pivot just grazes it.
	far, tilt := math.Sqrt(float64(mid*mid)-float64(radius*radius)), math.Atan2(leg[0], leg[1])+math.Asin(radius/mid)
	// clear is the turn that brings cloth hanging at angle a clear, falling off round the skirt from the leg.
	clear := func(a float64) float64 {
		side := math.Atan2(float64(p.X), dir*max(float64(p.Z)*dir, float64(0.5*c.pivot[0])))
		off := math.Abs(math.Remainder(c.angle-side, 2*math.Pi))
		w := max(0, min(1, 2-off/clearStep))
		return -dir * w * max(0, min(clearMost, tilt-a+math.Abs(float64(c.room*math.Cos(c.angle)))))
	}
	near, was := 0.0, math.NaN()
	for _, q := range c.cloth {
		f := flat(q)
		x, y := f[0]-pivot[0], pivot[1]-f[1]
		d, a := math.Hypot(x, y), math.Atan2(x, y)
		if far <= d {
			if math.IsNaN(was) {
				was = a
			}
			return clear(was + float64((a-was)*(far-near)/max(d-near, 1e-9)))
		}
		near, was = d, a
	}
	if near == 0 || mid-radius >= near {
		return 0
	}
	// The leg touches the cloth past the hem, whose edge still lies in it: the hem turns until it is out.
	tilt = math.Atan2(leg[0], leg[1]) + math.Acos(min(1, (float64(mid*mid)+float64(near*near)-float64(radius*radius))/float64(2*mid*near)))
	return clear(was)
}

// colliderRadii is the thickness of the colliders on each joint of sb, the thickest where a joint has several.
func colliderRadii(sb *gltf.VRMCSpringBone) map[int]float64 {
	out := map[int]float64{}
	for _, c := range sb.Colliders {
		out[c.Node] = max(out[c.Node], float64(c.Shape.Radius))
	}
	return out
}

// boundTurns brings every turn within reach of every other's, far[i][j] saying how far turns i and j may differ, by drawing the smaller of two turns too far apart toward the larger, so a chain the thighs push far keeps its turn and draws the chains around it after it, as cloth would.
func boundTurns(turns []float64, far [][]float64) {
	order := make([]int, len(turns))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(math.Abs(turns[b]), math.Abs(turns[a])) })
	for n, i := range order {
		least, most := math.Inf(-1), math.Inf(1)
		for _, j := range order[:n] {
			least, most = max(least, turns[j]-far[i][j]), min(most, turns[j]+far[i][j])
		}
		turns[i] = max(least, min(most, turns[i]))
	}
}

// robeStride is the longest stride a figure takes in the skirt of rp, as a person in a robe takes shorter steps than one in trousers, or +Inf where no skirt goes all the way round below the knees: with a longer one the cloth between the leg in front and the one behind would stretch to twice its width or the legs come out through it.
func robeStride(rp *animclipedit.RigPose, centre math3d.Vec3, knee float64) float64 {
	var angles []float64
	var reach, hem float64
	for _, ch := range RigChains(rp.Rig) {
		if ch.kind != "Skirt" {
			continue
		}
		tip := rp.RestG[ch.Joints[len(ch.Joints)-1]].Pos
		x, z := float64(tip.X-centre.X), float64(tip.Z-centre.Z)
		angles = append(angles, math.Atan2(x, z))
		reach, hem = reach+math.Hypot(x, z), hem+float64(tip.Y)
	}
	n := float64(len(angles))
	if n < 4 || hem/n > knee {
		return math.Inf(1)
	}
	slices.Sort(angles)
	gap := angles[0] + 2*math.Pi - angles[len(angles)-1]
	for i := 1; i < len(angles); i++ {
		gap = max(gap, angles[i]-angles[i-1])
	}
	if gap > 1.8 {
		// Open on a side, as a coat is in front.
		return math.Inf(1)
	}
	return robeSteps * reach / n
}

// robeSteps is robeStride's stride as a multiple of the hem's distance from the middle.
const robeSteps = 3.2

// springChainsOf returns the setup's springs as chains, their kind Hair or Skirt from their names as AutoSpringSetup gives them, else none.
func springChainsOf(sb *gltf.VRMCSpringBone) []springChain {
	var out []springChain
	for _, sp := range sb.Springs {
		ch := springChain{name: sp.Name}
		if m := regexp.MustCompile(`^(Hair|Skirt)\d+$`).FindStringSubmatch(sp.Name); m != nil {
			ch.kind = m[1]
		}
		for _, j := range sp.Joints {
			ch.Joints = append(ch.Joints, j.Node)
		}
		out = append(out, ch)
	}
	return out
}

// neighbourShare is the share of a chain joint's swing smoothSprings takes from the chains beside it.
const neighbourShare = 0.5

// smoothSprings blends each chain joint's swing, its model-space turn away from where the body carries it, with the mean of the same joint's swing on the chains beside it, which takes neighbourShare of the blend, so a skirt's or a fringe's chains move together as one piece of cloth or hair instead of scissoring through each other. kept holds the simulated local rotations of the joints moved at each of frames' keys, and is updated in place.
func smoothSprings(rp *animclipedit.RigPose, frames [][]math3d.Transform, kept [][]math3d.Quat, moved []int, chains []springChain) {
	slot := map[int]int{}
	for i, j := range moved {
		slot[j] = i
	}
	type link struct{ ci, d int }
	var order []link
	for ci, ch := range chains {
		if ch.kind == "" {
			continue
		}
		for d, j := range ch.Joints {
			if _, ok := slot[j]; ok {
				order = append(order, link{ci, d})
			}
		}
	}
	if len(order) == 0 {
		return
	}
	// Roots first, so each joint's parent has its new turn when the joint's local rotation is taken.
	slices.SortStableFunc(order, func(a, b link) int { return cmp.Compare(a.d, b.d) })
	sim := make([]math3d.Transform, len(rp.RestLocal))
	for k, f := range frames {
		animG := rp.Globals(f)
		copy(sim, f)
		for i, j := range moved {
			sim[j].Rot = kept[k][i]
		}
		simG := rp.Globals(sim)
		swing := func(j int) math3d.Quat { return simG[j].Rot.Mul(animG[j].Rot.Inverse()).Norm() }
		world := map[int]math3d.Quat{}
		for _, l := range order {
			j := chains[l.ci].Joints[l.d]
			own := swing(j)
			sum := qscale(own, 1-neighbourShare)
			var nb []math3d.Quat
			for _, n := range chainNeighbours(chains, l.ci) {
				if l.d < len(chains[n].Joints) {
					if _, ok := slot[chains[n].Joints[l.d]]; ok {
						nb = append(nb, swing(chains[n].Joints[l.d]))
					}
				}
			}
			if len(nb) == 0 {
				sum = own
			}
			for _, q := range nb {
				w := neighbourShare / float32(len(nb))
				if q.Dot(own) < 0 {
					w = -w
				}
				sq := qscale(q, w)
				sum = math3d.Quat{X: sum.X + sq.X, Y: sum.Y + sq.Y, Z: sum.Z + sq.Z, W: sum.W + sq.W}
			}
			world[j] = sum.Norm().Mul(animG[j].Rot).Norm()
			parent := math3d.QuatIdentity()
			if q := rp.Parents[j]; q >= 0 {
				parent = simG[q].Rot
			}
			if w, ok := world[rp.Parents[j]]; ok {
				parent = w
			}
			kept[k][slot[j]] = parent.Inverse().Mul(world[j]).Norm()
		}
	}
}

func qscale(q math3d.Quat, s float32) math3d.Quat {
	return math3d.Quat{X: q.X * s, Y: q.Y * s, Z: q.Z * s, W: q.W * s}
}

// pick returns the rotations of joints js in local.
func pick(local []math3d.Transform, js []int) []math3d.Quat {
	out := make([]math3d.Quat, len(js))
	for i, j := range js {
		out[i] = local[j].Rot
	}
	return out
}

// maxTurn is the largest turn in degrees between the same rotations of two passes.
func maxTurn(a, b [][]math3d.Quat) float64 {
	var d float64
	for k := range a {
		for i := range a[k] {
			d = max(d, QuatAngle(a[k][i].Inverse().Mul(b[k][i])))
		}
	}
	return d
}

// quatAngle is the turn of q in degrees, in [0, 180].
func QuatAngle(q math3d.Quat) float64 {
	w := math.Min(1, math.Abs(float64(q.Norm().W)))
	return 2 * math.Acos(w) * 180 / math.Pi
}

// clipFrames returns every joint's local transform at each of an's keys: the rest transform where no channel keys it.
func ClipFrames(rp *animclipedit.RigPose, an scenecore4.GLBNodeAnimation) ([][]math3d.Transform, error) {
	frames := make([][]math3d.Transform, len(an.Times))
	for k := range frames {
		frames[k] = slices.Clone(rp.RestLocal)
	}
	for _, ch := range an.Channels {
		if ch.Path == "weights" {
			continue
		}
		if ch.Node < 0 || ch.Node >= len(rp.RestLocal) {
			return nil, fmt.Errorf("springs: channel node %d is not a joint of the rig", ch.Node)
		}
		comps := 3
		if ch.Path == "rotation" {
			comps = 4
		}
		if len(ch.Values) != comps*len(an.Times) {
			return nil, fmt.Errorf("springs: node %d %s has %d values for %d keys", ch.Node, ch.Path, len(ch.Values), len(an.Times))
		}
		for k := range frames {
			v := ch.Values[k*comps:]
			switch ch.Path {
			case "rotation":
				frames[k][ch.Node].Rot = math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}
			case "translation":
				frames[k][ch.Node].Pos = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
			case "scale":
				frames[k][ch.Node].Scale = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
			}
		}
	}
	return frames, nil
}

// ClipLoops reports whether an's last key poses doc's rig as its first does, but for the chains BakeSprings keys and the hips' and root joints' horizontal travel: within half a degree for every turn and a millimetre for every other move, so it plays as a cycle.
func ClipLoops(doc *gltf.Document, an scenecore4.GLBNodeAnimation) bool {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil || len(an.Times) < 2 {
		return false
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := ClipFrames(rp, an)
	if err != nil {
		return false
	}
	chain := map[int]bool{}
	for _, ch := range RigChains(rig) {
		for _, j := range ch.Joints {
			chain[j] = true
		}
	}
	hips := -1
	if g := animcore.InferredBoneMap(doc, rig); g.Bones["Hips"] != "" {
		hips, _ = rig.BoneIndex(g.Bones["Hips"])
	}
	first, last := frames[0], frames[len(frames)-1]
	for j := range first {
		if chain[j] {
			continue
		}
		if QuatAngle(first[j].Rot.Inverse().Mul(last[j].Rot)) > 0.5 {
			return false
		}
		d := last[j].Pos.Sub(first[j].Pos)
		if rp.Parents[j] < 0 || j == hips {
			d.X, d.Z = 0, 0
		}
		if d.Len() > 1e-3 {
			return false
		}
	}
	return true
}

// IsChainJoint reports whether name is one of the joints of the secondary chains kiln rig -chains adds.
func IsChainJoint(name string) bool { return chainJoint.MatchString(name) }

// OutdatedSetup reports whether doc's VRMC_springBone setup swings kiln rig's chains but carries an older kilnSprings version than SpringSetupVersion, or none, as the setups kiln rig wrote before the version was kept did.
func OutdatedSetup(doc *gltf.Document) bool {
	var sb struct {
		Springs []struct {
			Joints []struct {
				Node int `json:"node"`
			} `json:"joints"`
		} `json:"springs"`
		Extras springExtras `json:"extras"`
	}
	if json.Unmarshal(doc.Extensions[gltf.ExtVRMCSpringBone], &sb) != nil || sb.Extras.KilnSprings >= SpringSetupVersion {
		return false
	}
	for _, sp := range sb.Springs {
		for _, j := range sp.Joints {
			if j.Node >= 0 && j.Node < len(doc.Nodes) && chainJoint.MatchString(doc.Nodes[j.Node].Name) {
				return true
			}
		}
	}
	return false
}

// hitTolerance is how deep inside a collider a vertex may sit before chainHits counts it: the colliders are fitted inside the skin, so a millimetre in still clears the skin.
const hitTolerance = 0.001

// chainHits counts the frames that pose a vertex weighted mostly to a hair chain, or to a skirt chain, inside one of the colliders of its chain's groups.
func chainHits(doc *gltf.Document, rp *animclipedit.RigPose, frames [][]math3d.Transform, sb *gltf.VRMCSpringBone) (hair, skirt int) {
	rig := rp.Rig
	node := func(n int) int {
		if n < 0 || n >= len(doc.Nodes) {
			return -1
		}
		j, ok := rig.BoneIndex(doc.Nodes[n].Name)
		if !ok {
			return -1
		}
		return j
	}
	// Each chain's joints and colliders, by rig joint.
	type chainCols struct {
		hair bool
		cols []gltf.VRMCCollider
	}
	byJoint := map[int]int{}
	var chains []chainCols
	for _, sp := range sb.Springs {
		cc := chainCols{}
		for _, g := range sp.ColliderGroups {
			if g >= 0 && g < len(sb.ColliderGroups) {
				for _, c := range sb.ColliderGroups[g].Colliders {
					if c >= 0 && c < len(sb.Colliders) {
						cc.cols = append(cc.cols, sb.Colliders[c])
					}
				}
			}
		}
		for _, j := range sp.Joints {
			if rj := node(j.Node); rj >= 0 {
				if m := chainJoint.FindStringSubmatch(rig.BoneName(rj)); m != nil {
					cc.hair = m[1] == "Hair"
				}
				byJoint[rj] = len(chains)
			}
		}
		chains = append(chains, cc)
	}
	type vert struct {
		pos   math3d.Vec3
		js    [4]int
		ws    [4]float32
		chain int
	}
	var verts []vert
	for si := range doc.Skins {
		skin := &doc.Skins[si]
		if len(skin.InverseBindMatrices) != len(skin.Joints) {
			continue
		}
		rigJ := make([]int, len(skin.Joints))
		bind := make([]math3d.Mat4, len(skin.Joints))
		ok := true
		for k, n := range skin.Joints {
			if rigJ[k] = node(n); rigJ[k] < 0 {
				ok = false
				break
			}
			bind[k] = rp.RestG[rigJ[k]].ToMat4().Mul(skin.InverseBindMatrices[k])
		}
		if !ok {
			continue
		}
		seen := map[int]bool{}
		for ni := range doc.Nodes {
			nd := &doc.Nodes[ni]
			if nd.Skin != si || nd.Mesh < 0 || nd.Mesh >= len(doc.Meshes) || seen[nd.Mesh] {
				continue
			}
			seen[nd.Mesh] = true
			for pi := range doc.Meshes[nd.Mesh].Primitives {
				prim := &doc.Meshes[nd.Mesh].Primitives[pi]
				if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
					continue
				}
				for v, pos := range prim.Positions {
					js, ws := prim.Joints0[v], prim.Weights0[v]
					w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
					var vt vert
					var on float32
					vt.chain = -1
					for c := range 4 {
						vt.js[c] = -1
						if w[c] <= 0 || int(js[c]) >= len(rigJ) {
							continue
						}
						vt.js[c], vt.ws[c] = rigJ[js[c]], w[c]
						vt.pos = vt.pos.Add(bind[js[c]].TransformPoint(pos).Scale(w[c]))
						if ch, ok := byJoint[vt.js[c]]; ok {
							on += w[c]
							vt.chain = ch
						}
					}
					if on >= 0.5 && vt.chain >= 0 {
						verts = append(verts, vt)
					}
				}
			}
		}
	}
	if len(verts) == 0 {
		return 0, 0
	}
	inv := make([]math3d.Mat4, len(rp.RestG))
	for j, g := range rp.RestG {
		inv[j] = g.Inverse().ToMat4()
	}
	skinM := make([]math3d.Mat4, len(rp.RestG))
	for _, f := range frames {
		g := rp.Globals(f)
		for j := range g {
			skinM[j] = g[j].ToMat4().Mul(inv[j])
		}
		var hitHair, hitSkirt bool
		for _, vt := range verts {
			cc := chains[vt.chain]
			if (cc.hair && hitHair) || (!cc.hair && hitSkirt) || len(cc.cols) == 0 {
				continue
			}
			var p math3d.Vec3
			for c := range 4 {
				if vt.js[c] >= 0 {
					p = p.Add(skinM[vt.js[c]].TransformPoint(vt.pos).Scale(vt.ws[c]))
				}
			}
			for _, col := range cc.cols {
				cj := node(col.Node)
				if cj < 0 {
					continue
				}
				a := g[cj].TransformPoint(col.Shape.Offset)
				b := a
				if col.Shape.Kind == gltf.VRMCColliderCapsule {
					b = g[cj].TransformPoint(col.Shape.Tail)
				} else if col.Shape.Kind != gltf.VRMCColliderSphere {
					continue
				}
				if float64(p.Sub(ClosestOnSegment(a, b, p)).Len()) < float64(col.Shape.Radius)-hitTolerance {
					if cc.hair {
						hitHair = true
					} else {
						hitSkirt = true
					}
					break
				}
			}
		}
		if hitHair {
			hair++
		}
		if hitSkirt {
			skirt++
		}
	}
	return hair, skirt
}

func hairVec(v math3d.Vec3) hairguide.Vec {
	return hairguide.Vec{float64(v.X), float64(v.Y), float64(v.Z)}
}

func hairQuat(q math3d.Quat) hairguide.Quat {
	return hairguide.Quat{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
}

func hairFrame(t math3d.Transform) hairguide.Frame {
	return hairguide.Frame{Pos: hairVec(t.Pos), Rot: hairQuat(t.Rot)}
}

// withoutHair returns doc with only the springs of its setup that swing no hair chain, for the spring simulation that swings the skirt, and whether any are left.
func withoutHair(doc *gltf.Document, chains []springChain) (*gltf.Document, bool) {
	if !slices.ContainsFunc(chains, func(ch springChain) bool { return ch.kind == "Hair" }) {
		return doc, len(chains) > 0
	}
	var ext map[string]json.RawMessage
	var springs []json.RawMessage
	if json.Unmarshal(doc.Extensions[gltf.ExtVRMCSpringBone], &ext) != nil || json.Unmarshal(ext["springs"], &springs) != nil || len(springs) != len(chains) {
		return doc, true
	}
	var kept []json.RawMessage
	for i, sp := range springs {
		if chains[i].kind != "Hair" {
			kept = append(kept, sp)
		}
	}
	if len(kept) == 0 {
		return doc, false
	}
	var err error
	if ext["springs"], err = json.Marshal(kept); err != nil {
		return doc, true
	}
	raw, err := json.Marshal(ext)
	if err != nil {
		return doc, true
	}
	out := *doc
	out.Extensions = map[string]json.RawMessage{}
	for k, v := range doc.Extensions {
		out.Extensions[k] = v
	}
	out.Extensions[gltf.ExtVRMCSpringBone] = raw
	return &out, true
}

// swingHair simulates the hair chains of the setup sb over frames as strands (see hairguide.Simulate) and turns their joints in frames the way they swing, nil when there are none. travel is how far a cycle carries the hips.
func swingHair(doc *gltf.Document, rp *animclipedit.RigPose, frames [][]math3d.Transform, times []float32, sb *gltf.VRMCSpringBone, chains []springChain, m *anim3d.BoneMap, loop bool, travel math3d.Vec3) *hairguide.Report {
	role := map[int]string{}
	bone := func(name string) int {
		if b := m.Bones[name]; b != "" {
			if j, ok := rp.Rig.BoneIndex(b); ok {
				return j
			}
		}
		return -1
	}
	for _, r := range []string{"Head", "Neck", "LeftUpperArm", "LeftLowerArm", "RightUpperArm", "RightLowerArm"} {
		if j := bone(r); j >= 0 {
			role[j] = r
		}
	}
	// The chains by the joint they hang off, the head but for a rig put together by hand.
	byRoot := map[int][]int{}
	var roots []int
	for ci, ch := range chains {
		if ch.kind != "Hair" || len(ch.Joints) < 2 || slices.ContainsFunc(ch.Joints, func(j int) bool { return j < 0 || j >= len(rp.Parents) }) {
			continue
		}
		r := rp.Parents[ch.Joints[0]]
		if r < 0 {
			continue
		}
		if byRoot[r] == nil {
			roots = append(roots, r)
		}
		byRoot[r] = append(byRoot[r], ci)
	}
	if len(roots) == 0 || len(frames) == 0 {
		return nil
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, g := range rp.RestG {
		lo, hi = min(lo, float64(g.Pos.Y)), max(hi, float64(g.Pos.Y))
	}
	hi = max(hi, headTop(doc, rp, bone("Head")))
	height := max(hi-min(lo, 0), 1e-3)

	globals := make([][]math3d.Transform, len(frames))
	for k, f := range frames {
		globals[k] = rp.Globals(f)
	}
	motion := hairguide.Motion{Loop: loop, Travel: hairVec(travel)}
	for _, t := range times {
		motion.Times = append(motion.Times, float64(t))
	}
	motion.Air, motion.Ground = footing(rp, globals, motion.Times, bone("LeftFoot"), bone("RightFoot"), height)
	out := &hairguide.Report{}
	for _, r := range roots {
		var strands []hairguide.Strand
		var cols []hairguide.Collider
		var shapes []gltf.VRMCCollider
		used := map[int]bool{}
		at := map[int]int{}
		for i, ci := range byRoot[r] {
			at[ci] = i
		}
		centre := rp.RestG[r].Pos
		for _, ci := range byRoot[r] {
			ch, sp := chains[ci], sb.Springs[ci]
			st := hairguide.Strand{}
			for k, j := range ch.Joints {
				st.Rest = append(st.Rest, hairVec(rp.RestG[j].Pos))
				// A spring joint's hit radius is its segment's tail's.
				st.Thick = append(st.Thick, float64(sp.Joints[max(k-1, 0)].HitRadius))
			}
			mid := rp.RestG[ch.Joints[len(ch.Joints)/2]].Pos.Sub(centre)
			side := math.Abs(math.Atan2(float64(mid.X), float64(mid.Z))) * 180 / math.Pi
			st.Face = easeBetween(95, 60, side)
			for _, n := range chainNeighbours(chains, ci) {
				if i, ok := at[n]; ok {
					st.Beside = append(st.Beside, i)
				}
			}
			strands = append(strands, st)
			for _, g := range sp.ColliderGroups {
				if g < 0 || g >= len(sb.ColliderGroups) {
					continue
				}
				for _, c := range sb.ColliderGroups[g].Colliders {
					if c < 0 || c >= len(sb.Colliders) || used[c] {
						continue
					}
					used[c] = true
					col := sb.Colliders[c]
					if col.Node < 0 || col.Node >= len(rp.RestG) || col.Shape.Kind != gltf.VRMCColliderCapsule && col.Shape.Kind != gltf.VRMCColliderSphere {
						continue
					}
					ends := colliderEnds(rp.RestG, col)
					name := role[col.Node]
					cols = append(cols, hairguide.Collider{A: ends[0], B: ends[1], Radius: float64(col.Shape.Radius), Head: name == "Head" || name == "Neck", Limb: name != "" && name != "Head" && name != "Neck"})
					shapes = append(shapes, col)
				}
			}
		}
		motion.Head, motion.Ends = nil, nil
		for _, g := range globals {
			motion.Head = append(motion.Head, hairFrame(g[r]))
			var ends [][2]hairguide.Vec
			for _, c := range shapes {
				ends = append(ends, colliderEnds(g, c))
			}
			motion.Ends = append(motion.Ends, ends)
		}
		res := hairguide.Simulate(strands, hairFrame(rp.RestG[r]), cols, motion, height/referenceHeight)
		for k := range frames {
			for i, ci := range byRoot[r] {
				parent := globals[k][r].Rot
				for s, t := range res.Turns[k][i] {
					j := chains[ci].Joints[s]
					if loop && k == len(frames)-1 {
						// A cycle ends as it starts, to the bit.
						frames[k][j].Rot = frames[0][j].Rot
						continue
					}
					world := math3d.Quat{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: float32(t[3])}.Mul(rp.RestG[j].Rot).Norm()
					frames[k][j].Rot = parent.Inverse().Mul(world).Norm()
					parent = world
				}
			}
		}
		out.Seam, out.Step, out.Inside = max(out.Seam, res.Seam), max(out.Step, res.Step), max(out.Inside, res.Inside)
		out.Stretch, out.Warmup = max(out.Stretch, res.Stretch), max(out.Warmup, res.Warmup)
	}
	return out
}

// easeBetween is the smooth step from 0 at a to 1 at b, whichever of them is larger.
func easeBetween(a, b, x float64) float64 {
	t := min(max((x-a)/(b-a), 0), 1)
	return float64(t*t) * (3 - float64(2*t))
}

// colliderEnds are the ends of collider c with the joints at g, both its centre for a ball.
func colliderEnds(g []math3d.Transform, c gltf.VRMCCollider) [2]hairguide.Vec {
	a := g[c.Node].TransformPoint(c.Shape.Offset)
	b := a
	if c.Shape.Kind == gltf.VRMCColliderCapsule {
		b = g[c.Node].TransformPoint(c.Shape.Tail)
	}
	return [2]hairguide.Vec{hairVec(a), hairVec(b)}
}

// footing is how the ground under the figure moves and how high it is: a foot near its lowest is on it, so a clip that walks on the spot has the ground, and the air with it, pass under it at the speed of that foot, and one that travels has it still.
func footing(rp *animclipedit.RigPose, globals [][]math3d.Transform, times []float64, left, right int, height float64) (hairguide.Vec, float64) {
	if left < 0 || right < 0 {
		return hairguide.Vec{}, math.Inf(-1)
	}
	low := math.Inf(1)
	for _, g := range globals {
		low = min(low, float64(g[left].Pos.Y), float64(g[right].Pos.Y))
	}
	var x, z []float64
	for k := 0; k+1 < len(globals); k++ {
		f := left
		if globals[k][right].Pos.Y < globals[k][left].Pos.Y {
			f = right
		}
		a, b := globals[k][f].Pos, globals[k+1][f].Pos
		if dt := times[k+1] - times[k]; dt > 0 && float64(max(a.Y, b.Y)) < low+0.02*height {
			x, z = append(x, float64(b.X-a.X)/dt), append(z, float64(b.Z-a.Z)/dt)
		}
	}
	sole := min(float64(rp.RestG[left].Pos.Y), float64(rp.RestG[right].Pos.Y))
	if len(x) == 0 {
		return hairguide.Vec{}, low - sole
	}
	slices.Sort(x)
	slices.Sort(z)
	return hairguide.Vec{x[len(x)/2], 0, z[len(z)/2]}, low - sole
}
