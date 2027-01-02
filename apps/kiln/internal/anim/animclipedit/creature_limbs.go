package animclipedit

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Total degrees a limb bends from its first joint to its last, out of its rest shape to one side, and how far around it swings against that, as a share of it.
const (
	swayBend  = 42
	idleBend  = 11
	limbSwing = 0.55
)

// creatureLimb is a chain of joints without branches that ends in the skeleton's tip.
type creatureLimb struct {
	joints []int
	// lift turns the limb up, across the vertical plane it lies in, and swing sideways; share is each joint's part of the bend.
	lift, swing math3d.Vec3
	share       []float64
	// phase is when in the cycle the limb rises, by where it stands round the body, and gain how far it goes next to the others.
	phase, gain float64
	// raise is the bend in radians that keeps the limb's joints from sinking below floor, where the lowest joint of all limbs rests.
	raise, floor float64
	length       float64
}

// limbsClip makes the sway or idle of a body of any bone chains: every limb bends and circles, the bend travelling out along it, the limbs round the body rising one after another in two waves, and a limb that rests on the ground rising from it instead of sinking in.
func limbsClip(doc *gltf.Document, rig *anim3d.Rig, o CreatureOptions) (scenecore4.GLBNodeAnimation, CreatureReport, error) {
	var none scenecore4.GLBNodeAnimation
	gait := o.Gait
	if gait == "" {
		gait = CreatureSway
	}
	rep := CreatureReport{Body: CreatureLimbs, Gait: gait, InPlace: o.InPlace}
	if gait != CreatureSway && gait != CreatureIdle {
		return none, rep, fmt.Errorf("clip creature: the rig has none of the bones kiln rig -template bird, serpent, hexapod or spider names, so it can sway or idle, not %s; pass the bone map kiln rig -map-out wrote with -map for its other gaits", gait)
	}
	rp := NewRigPose(rig)
	limbs, root := creatureLimbs(rp)
	if len(limbs) == 0 {
		return none, rep, errors.New("clip creature: the rig has no chain of bones to move")
	}
	for _, l := range limbs {
		rep.Size += l.length / float64(len(limbs))
	}
	if rep.Size <= 1e-6 {
		return none, rep, errors.New("clip creature: the rig's bone chains have no length")
	}
	// A limb swings about as fast as one hanging freely and slowed by the water or air round it.
	seconds := 4.5 * math.Sqrt(rep.Size)
	bend := swayBend * math.Pi / 180
	if gait == CreatureIdle {
		seconds, bend = 4, idleBend*math.Pi/180
	}
	seconds = min(max(seconds, 1), 6)
	if o.Duration > 0 {
		seconds = o.Duration
	}
	cycle := float64(max(4, int(math.Round(seconds*float64(o.FPS))))) / float64(o.FPS)
	bob := 0.02 * rep.Size
	if o.Bounce > 0 {
		bob = o.Bounce
	}
	pose := func(t float64) []math3d.Transform {
		u := t / cycle
		set := map[int]quadDelta{}
		place := math3d.Vec3{}
		if root >= 0 {
			place = rp.RestG[root].Pos.Add(math3d.Vec3{Y: float32(bob * math.Sin(4*math.Pi*u) / 2)})
			tilt := 0.05 * bend
			set[root] = quadDelta{math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(tilt*math.Sin(2*math.Pi*u))).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(tilt*math.Cos(2*math.Pi*u)))), true}
		}
		for _, l := range limbs {
			for i, j := range l.joints {
				// The bend reaches the tip almost half a cycle after the root.
				at := 2 * math.Pi * (u - l.phase - 0.42*float64(i)/float64(len(l.joints)))
				up := l.raise*l.share[0] + bend*l.gain*l.share[i]*math.Sin(at)
				if i > 0 {
					up = l.raise*l.share[i]*0.25 + bend*l.gain*l.share[i]*math.Sin(at)
				}
				side := limbSwing * bend * l.gain * l.share[i] * math.Cos(at)
				set[j] = quadDelta{q: math3d.QuatFromAxisAngle(l.swing, float32(side)).Mul(math3d.QuatFromAxisAngle(l.lift, float32(up)))}
			}
		}
		return applyDeltas(rp, set, root, place)
	}
	times := animcore.FrameTimes(cycle*float64(o.Cycles), o.FPS)
	// Each limb is raised just enough that no moment of the cycle takes it below where it rests.
	for range 40 {
		done := true
		for _, t := range times {
			gl := rp.Globals(pose(t))
			for i := range limbs {
				l := &limbs[i]
				for _, j := range l.joints[1:] {
					if float64(gl[j].Pos.Y) < l.floor-0.005*l.length {
						l.raise += 0.05 * bend
						done = false
						break
					}
				}
			}
		}
		if done {
			break
		}
	}
	clip := animcore.SampledClip{Times: times}
	for _, t := range times {
		clip.Frames = append(clip.Frames, pose(t))
	}
	for _, l := range limbs {
		rep.Bones = append(rep.Bones, animcore.GaitBone{Role: "limb", Bone: rig.BoneName(l.joints[0])})
	}
	rep.Limbs, rep.Size, rep.Bounce = len(limbs), animcore.R6(rep.Size), animcore.R6(bob)
	rep.Cycle = animcore.R6(cycle)
	rep.Duration, rep.Frames = animcore.R6(cycle*float64(o.Cycles)), len(times)
	an := rp.Animation("", clip)
	rep.Face = NewFaceParts(doc, rig).Liven(rp, o.Map, math3d.Vec3{}, clip, &an, nil)
	return an, rep, nil
}

// creatureLimbs returns the bone chains of rp in joint order and the joint most of them leave, which moves the whole body, or -1 when the only chain is the whole skeleton.
func creatureLimbs(rp *RigPose) ([]creatureLimb, int) {
	n := len(rp.Parents)
	children := make([]int, n)
	for _, p := range rp.Parents {
		if p >= 0 {
			children[p]++
		}
	}
	var limbs []creatureLimb
	leaves := make([]int, n)
	for _, tip := range rp.Order {
		if children[tip] > 0 {
			continue
		}
		var up []int
		j := tip
		for {
			up = append(up, j)
			p := rp.Parents[j]
			if p < 0 || children[p] > 1 {
				break
			}
			j = p
		}
		l := creatureLimb{}
		for i := len(up) - 1; i >= 0; i-- {
			l.joints = append(l.joints, up[i])
		}
		if p := rp.Parents[l.joints[0]]; p >= 0 {
			leaves[p]++
		} else {
			// The foot of a stalk stands still.
			if len(l.joints) == 1 {
				continue
			}
			l.joints = l.joints[1:]
		}
		limbs = append(limbs, l)
	}
	root := -1
	for _, j := range rp.Order {
		if leaves[j] > 0 && (root < 0 || leaves[j] > leaves[root]) {
			root = j
		}
	}
	middle := math3d.Vec3{}
	if root >= 0 {
		middle = rp.RestG[root].Pos
	}
	ground := math.Inf(1)
	for _, l := range limbs {
		for _, j := range l.joints {
			ground = min(ground, float64(rp.RestG[j].Pos.Y))
		}
	}
	up := math3d.Vec3{Y: 1}
	for i := range limbs {
		l := &limbs[i]
		l.floor = ground
		first, last := rp.RestG[l.joints[0]].Pos, rp.RestG[l.joints[len(l.joints)-1]].Pos
		for k, j := range l.joints {
			if k > 0 {
				l.length += float64(rp.RestG[j].Pos.Sub(rp.RestG[l.joints[k-1]].Pos).Len())
			}
		}
		// The last joint's bone is taken as long as the one before it, or as far as it stands from the middle.
		if m := len(l.joints); m > 1 {
			l.length += float64(last.Sub(rp.RestG[l.joints[m-2]].Pos).Len())
		} else {
			l.length = float64(last.Sub(middle).Len())
		}
		out := last.Sub(first)
		if len(l.joints) == 1 {
			out = last.Sub(middle)
		}
		out.Y = 0
		if float64(out.Len()) < 0.25*l.length {
			// A limb standing or hanging straight: it leans away from the middle, or along X in the middle.
			if out = first.Sub(middle); math.Hypot(float64(out.X), float64(out.Z)) < 0.05*l.length {
				out = math3d.Vec3{X: 1}
			}
			out.Y = 0
		}
		out = out.Norm()
		l.lift, l.swing = out.Cross(up), up
		// A limb along Y swings about the way it leans, since a turn about Y would only twist it.
		if d := last.Sub(first); len(l.joints) > 1 && math.Abs(float64(d.Norm().Y)) > 0.7 {
			l.swing = out
			if d.Y < 0 {
				l.swing = out.Scale(-1)
			}
		}
		if around := math.Hypot(float64(last.X-middle.X), float64(last.Z-middle.Z)); around > 0.2*l.length {
			l.phase = math.Atan2(float64(last.X-middle.X), float64(last.Z-middle.Z)) / math.Pi
		}
		l.gain = min(1, float64(len(l.joints))/3) * (1 + 0.15*math.Sin(2.4*float64(i)))
		total := 0.0
		for k := range l.joints {
			w := 0.6 + 0.8*float64(k)/float64(len(l.joints))
			l.share = append(l.share, w)
			total += w
		}
		for k := range l.share {
			l.share[k] /= total
		}
	}
	return limbs, root
}

// CreatureBody is the body plan a clip of rig is made for by its bones' names, CreatureLimbs when they are none kiln rig gives.
func CreatureBody(rig *anim3d.Rig) string {
	has := func(role string) bool { _, ok := rig.BoneIndex(role); return ok }
	switch {
	case has("Left4UpperLeg"):
		return CreatureSpider
	case has("Left3UpperLeg"):
		return CreatureHexapod
	case has("LeftWingUpper") || has("LeftWingHand"):
		return CreatureBird
	case has("Spine1") && has("Spine2"):
		return CreatureSerpent
	}
	return CreatureLimbs
}

// IsQuadruped reports whether rig has the bones a quadruped gait needs, by their names, and stands on all four: a humanoid's arms and fingers can pass for front legs by name alone.
func IsQuadruped(rig *anim3d.Rig) bool {
	q, err := newQuadPose(rig, nil, &QuadrupedReport{})
	if err != nil {
		return false
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, l := range q.legs {
		y := float64(q.rp.RestG[l.foot].Pos.Y)
		low, high = min(low, y), max(high, y)
	}
	return high-low < 0.35*(float64(q.rp.RestG[q.hips].Pos.Y)-low)
}
