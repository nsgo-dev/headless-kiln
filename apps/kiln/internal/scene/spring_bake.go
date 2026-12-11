package scene

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// SpringBakeFPS is the key rate of the clips BakeGLBSprings writes.
const SpringBakeFPS = 30

// springSettle is how long BakeGLBSprings lets the springs come to rest in a clip's first pose before a clip that does not loop, so it starts from hanging hair rather than from the rig's rest.
const springSettle = 2.0

// springWarmCycles is how many times BakeGLBSprings plays a looping clip before the cycle it keeps, so the springs have settled into the motion and the clip's end meets its start.
const springWarmCycles = 3

// SpringBakeReport says what BakeGLBSprings keyed.
type SpringBakeReport struct {
	// Clips are the animations rewritten with their springs' swing, Joints how many spring joints each keys.
	Clips  []string `json:"clips"`
	Joints int      `json:"joints"`
}

// BakeGLBSprings plays every animation of glb through NSGo Game's simulation of the file's VRMC_springBone springs, the one an engine runs on the model, and writes each back with the spring joints' swing keyed beside its own channels, so a player without spring bones, or a renderer of the clip, shows the hair and skirt moving. A clip that loops calls a cycle, such as a walk, run or idle, is played springWarmCycles times first, its root carried forward each cycle, and the next cycle kept, so the keyed swing loops too; any other clip starts from the springs settled in its first pose. A clip that keys morph weights is refused, since the rewritten clip could not keep them. A file with no springs or no animations comes back as it was.
func BakeGLBSprings(glb []byte, loops func(clip string) bool) ([]byte, SpringBakeReport, error) {
	var rep SpringBakeReport
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("bake springs: %w", err)
	}
	sb, err := doc.SpringBone()
	if err != nil {
		return nil, rep, fmt.Errorf("bake springs: %w", err)
	}
	if sb == nil || len(sb.Springs) == 0 || len(doc.Animations) == 0 {
		return glb, rep, nil
	}
	var joints []int
	seen := map[int]bool{}
	for _, s := range sb.Springs {
		for _, j := range s.Joints {
			if !seen[j.Node] {
				seen[j.Node] = true
				joints = append(joints, j.Node)
			}
		}
	}
	sim, err := anim3d.SpringBonesFromGLTF(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("bake springs: %w", err)
	}
	rig := sim.Rig()
	if rig == nil || rig.JointCount() != len(doc.Nodes) {
		return nil, rep, fmt.Errorf("bake springs: the spring rig does not cover the file's %d nodes", len(doc.Nodes))
	}
	var anims []GLBNodeAnimation
	for ai := range doc.Animations {
		a := &doc.Animations[ai]
		na, err := bakeAnimationSprings(a, sim, joints, loops != nil && loops(a.Name))
		if err != nil {
			return nil, rep, fmt.Errorf("bake springs: %q: %w", a.Name, err)
		}
		anims = append(anims, na)
		rep.Clips = append(rep.Clips, a.Name)
	}
	rep.Joints = len(joints)
	out, _, err := AppendGLBAnimations(glb, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("bake springs: %w", err)
	}
	return out, rep, nil
}

// bakeAnimationSprings samples a at SpringBakeFPS, steps sim through it and returns the animation again: a's own channels resampled at those times, the spring joints' rotations and a's events.
func bakeAnimationSprings(a *gltf.Animation, sim *anim3d.SpringBones, joints []int, loop bool) (GLBNodeAnimation, error) {
	dur := float64(animDuration(a))
	if dur <= 0 {
		return GLBNodeAnimation{}, fmt.Errorf("it has no length")
	}
	frames := max(int(math.Round(dur*SpringBakeFPS)), 1)
	dt := float32(dur / float64(frames))
	rest := sim.Rig().RestPose()
	pose := anim3d.Pose{Joints: make([]math3d.Transform, len(rest.Joints))}
	poseAt := func(t float32) {
		copy(pose.Joints, rest.Joints)
		for _, cs := range a.Sample(t) {
			j := &pose.Joints[cs.Node]
			switch cs.Path {
			case gltf.PathTranslation:
				j.Pos = cs.Translation
			case gltf.PathRotation:
				j.Rot = cs.Rotation
			case gltf.PathScale:
				j.Scale = cs.Scale
			}
		}
	}
	// The root's travel over one cycle, carried into the model's placement each warm-up cycle, so the springs see a walk go on rather than jump back.
	var travel math3d.Vec3
	if loop {
		start, end := rootTranslation(a, 0), rootTranslation(a, float32(dur))
		travel = math3d.Vec3{X: end.X - start.X, Z: end.Z - start.Z}
	}
	sim.Reset()
	world := math3d.Mat4Identity()
	if loop {
		for c := range springWarmCycles {
			world = math3d.Translate(travel.Scale(float32(c)))
			for f := 1; f <= frames; f++ {
				poseAt(float32(f) * dt)
				sim.Apply(pose, world, dt)
			}
		}
		world = math3d.Translate(travel.Scale(springWarmCycles))
	} else {
		poseAt(0)
		for range int(springSettle * SpringBakeFPS) {
			sim.Apply(pose, world, 1.0/SpringBakeFPS)
		}
	}
	na := GLBNodeAnimation{Name: a.Name, Times: make([]float32, frames+1)}
	type key struct {
		node int
		path gltf.TargetPath
	}
	var order []key
	index := map[key]int{}
	for _, ch := range a.Channels {
		if ch.Path == gltf.PathWeights {
			return GLBNodeAnimation{}, fmt.Errorf("it keys morph weights, which a baked clip would lose")
		}
		k := key{ch.TargetNode, ch.Path}
		if _, dup := index[k]; dup || ch.TargetNode < 0 || ch.TargetNode >= len(pose.Joints) || ch.Path == gltf.PathRotation && slices.Contains(joints, ch.TargetNode) {
			continue
		}
		index[k] = len(order)
		order = append(order, k)
	}
	for _, j := range joints {
		k := key{j, gltf.PathRotation}
		index[k] = len(order)
		order = append(order, k)
	}
	na.Channels = make([]GLBNodeChannel, len(order))
	for i, k := range order {
		na.Channels[i] = GLBNodeChannel{Node: k.node, Path: string(k.path)}
	}
	for f := 0; f <= frames; f++ {
		t := float32(f) * dt
		if f == frames {
			t = float32(dur)
		}
		na.Times[f] = t
		poseAt(t)
		step := dt
		if f == 0 {
			// The first key is the state the warm-up or settling left; stepping by zero only reads it.
			step = 0
		}
		out := sim.Apply(pose, world, step)
		for i, k := range order {
			tr := out.Joints[k.node]
			ch := &na.Channels[i]
			switch k.path {
			case gltf.PathTranslation:
				ch.Values = append(ch.Values, tr.Pos.X, tr.Pos.Y, tr.Pos.Z)
			case gltf.PathRotation:
				q := tr.Rot
				ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
			case gltf.PathScale:
				ch.Values = append(ch.Values, tr.Scale.X, tr.Scale.Y, tr.Scale.Z)
			}
		}
	}
	if len(a.Extras) > 0 {
		var ex struct {
			Events []GLBClipEvent `json:"events"`
		}
		if err := json.Unmarshal(a.Extras, &ex); err != nil {
			return GLBNodeAnimation{}, fmt.Errorf("events: %w", err)
		}
		na.Events = ex.Events
	}
	return na, nil
}

// animDuration is the last key time of a's channels.
func animDuration(a *gltf.Animation) float32 {
	d := a.Duration
	for _, ch := range a.Channels {
		if n := len(ch.Times); n > 0 && ch.Times[n-1] > d {
			d = ch.Times[n-1]
		}
	}
	return d
}

// rootTranslation is the translation a keys at t on the first node it moves, the hips of a kiln clip.
func rootTranslation(a *gltf.Animation, t float32) math3d.Vec3 {
	for _, cs := range a.Sample(t) {
		if cs.Path == gltf.PathTranslation {
			return cs.Translation
		}
	}
	return math3d.Vec3{}
}
