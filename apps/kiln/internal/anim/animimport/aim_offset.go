package animimport

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// AimOffsetRest is the -ref value that measures an aim offset from the rig's rest pose, for a rig such as a turret with no idle clip.
const AimOffsetRest = "rest"

// AimOffsetRefClip is the clip holding the reference pose, which Unreal measures the whole aim poses against.
const AimOffsetRefClip = "aim_ref"

// AimOffsetUnityFrame is the time in seconds of a Unity aim clip's aim pose, one frame at 30 fps after the reference pose Unity's additive layer subtracts, which it keys at 0.
const AimOffsetUnityFrame = 1.0 / 30

// AimOffsetOptions describes an aim offset grid: a pose for each yaw and pitch, turning a bone chain in the reference pose.
type AimOffsetOptions struct {
	// Yaw and Pitch are the grid's angles in degrees: yaw turns left for positive values, pitch looks up.
	Yaw, Pitch []float64
	// Chain names the bones that turn, from the torso up to the aim bone, then any followers.
	Chain []string
	// Weights are the shares of the turn each aim bone takes, normalised; there is one per aim bone, and the bones after them in Chain are followers. Empty gives every bone an equal share, taking as aim bones the leading bones each of which descends from the one before.
	Weights []float64
	// Ref is the clip the reference pose is taken from at RefTime seconds, or AimOffsetRest.
	Ref     string
	RefTime float64
	// Engine is the engine whose additive blending the clips are written for. NSGo Game (the default) applies each as the delta from the reference that animadd -mode extract encodes. Unreal subtracts a reference sequence itself, so each is the aim pose whole, after the reference as AimOffsetRefClip. Unity subtracts a clip's first frame, so each keys the reference at 0 and the aim pose at AimOffsetUnityFrame. Godot adds each bone's rotation away from its rest after the pose below, so each is the rest turned by the aim's local turn from the reference.
	Engine string
}

// AimOffsetSample is one grid pose.
type AimOffsetSample struct {
	Clip  string  `json:"clip"`
	Yaw   float64 `json:"yaw"`
	Pitch float64 `json:"pitch"`
	// ErrorDeg is how far the aim bone's forward ends from the target direction, the reference forward turned by Yaw and Pitch.
	ErrorDeg float64 `json:"errorDeg"`
}

// AimOffsetReport is what AimOffsetClips solved.
type AimOffsetReport struct {
	Ref     string  `json:"ref"`
	RefTime float64 `json:"refTime"`
	// Aim are the bones that share the turn, by Weights, and Followers the bones that take all of it.
	Aim         []string          `json:"aim"`
	Weights     []float64         `json:"weights"`
	Followers   []string          `json:"followers,omitempty"`
	Samples     []AimOffsetSample `json:"samples"`
	MaxErrorDeg float64           `json:"maxErrorDeg"`
}

// ParseAimOffsetRange parses a grid axis, min:max:step degrees or a single angle, into its angles from min to max.
func ParseAimOffsetRange(s string, limit float64) ([]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	var v []float64
	for _, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%q is not a number", p)
		}
		v = append(v, f)
	}
	switch len(v) {
	case 1:
		v = []float64{v[0], v[0], 1}
	case 3:
	default:
		return nil, fmt.Errorf("want min:max:step degrees or one angle, got %q", s)
	}
	lo, hi, step := v[0], v[1], v[2]
	if lo > hi || step <= 0 {
		return nil, fmt.Errorf("want min <= max and a positive step, got %q", s)
	}
	if lo < -limit || hi > limit {
		return nil, fmt.Errorf("angles must be within ±%g degrees, got %q", limit, s)
	}
	n := int(math.Floor((hi-lo)/step+1e-9)) + 1
	if n > 25 {
		return nil, fmt.Errorf("%q has %d angles, at most 25", s, n)
	}
	out := make([]float64, 0, n+1)
	for k := range n {
		out = append(out, lo+float64(k)*step)
	}
	if last := out[len(out)-1]; hi-last > 1e-9 {
		// A step that does not land on max still ends the axis there, so the grid spans the whole range.
		out = append(out, hi)
	}
	return out, nil
}

// AimOffsetClipName is the name of the grid pose at yaw and pitch degrees.
func AimOffsetClipName(yaw, pitch float64) string {
	f := func(v float64) string { return strconv.FormatFloat(v+0, 'f', -1, 64) }
	return "aim_y" + f(yaw) + "_p" + f(pitch)
}

// AimOffsetClips solves an aim pose for every yaw and pitch of the grid, turning the chain in the reference pose about the character's up and right axes, and returns them as clips named by AimOffsetClipName, yaw outermost, written for o.Engine.
func AimOffsetClips(doc *gltf.Document, o AimOffsetOptions) ([]scenecore4.GLBNodeAnimation, AimOffsetReport, error) {
	rep := AimOffsetReport{Ref: o.Ref, RefTime: o.RefTime}
	if len(o.Yaw) == 0 || len(o.Pitch) == 0 {
		return nil, rep, errors.New("aimoffset: the grid needs at least one yaw and one pitch")
	}
	if len(o.Chain) == 0 {
		return nil, rep, errors.New("aimoffset: the chain needs at least one bone")
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("aimoffset: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	bones := make([]int, len(o.Chain))
	for i, name := range o.Chain {
		j, ok := rig.BoneIndex(name)
		if !ok {
			return nil, rep, fmt.Errorf("aimoffset: the rig has no bone %q", name)
		}
		if slices.Contains(bones[:i], j) {
			return nil, rep, fmt.Errorf("aimoffset: the chain names %q twice", name)
		}
		bones[i] = j
	}

	nAim := len(o.Weights)
	if nAim == 0 {
		nAim = 1
		for nAim < len(bones) && rig.IsDescendant(bones[nAim-1], bones[nAim]) {
			nAim++
		}
	}
	if nAim > len(bones) {
		return nil, rep, fmt.Errorf("aimoffset: %d weights for a chain of %d bones", nAim, len(bones))
	}
	for i := 1; i < nAim; i++ {
		if !rig.IsDescendant(bones[i-1], bones[i]) {
			return nil, rep, fmt.Errorf("aimoffset: aim bone %q does not descend from %q", o.Chain[i], o.Chain[i-1])
		}
	}
	weights := slices.Clone(o.Weights)
	if len(weights) == 0 {
		for range nAim {
			weights = append(weights, 1)
		}
	}
	var sum float64
	for _, w := range weights {
		if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			return nil, rep, fmt.Errorf("aimoffset: weights must be finite and nonnegative, got %v", o.Weights)
		}
		sum += w
	}
	if sum <= 0 {
		return nil, rep, errors.New("aimoffset: the weights must not all be 0")
	}
	chain := make([]animbvh.RigIKAimBone, nAim)
	for i := range chain {
		chain[i] = animbvh.RigIKAimBone{Joint: bones[i], Share: weights[i] / sum}
		rep.Aim = append(rep.Aim, o.Chain[i])
		rep.Weights = append(rep.Weights, animcore.R6(weights[i]/sum))
	}
	followers := bones[nAim:]
	rep.Followers = o.Chain[nAim:]
	for i, f := range followers {
		if slices.ContainsFunc(bones[:nAim], func(a int) bool { return rig.IsDescendant(f, a) }) {
			return nil, rep, fmt.Errorf("aimoffset: follower %q is above the aim bones, which it would turn twice", rep.Followers[i])
		}
	}

	ref, err := aimOffsetReference(doc, rp, o.Ref, o.RefTime)
	if err != nil {
		return nil, rep, err
	}
	gl := rp.Globals(ref)
	base := animbvh.AimChainBase(rp, gl, chain)
	aimBone := chain[len(chain)-1].Joint
	forward := func(g []math3d.Transform) math3d.Vec3 {
		return g[aimBone].Rot.Mul(rp.RestG[aimBone].Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1}).Norm()
	}
	refForward := forward(gl)
	keyed := append(slices.Clone(bones[:nAim]), followers...)
	slices.Sort(keyed)

	var out []scenecore4.GLBNodeAnimation
	switch o.Engine {
	case "", EngineNSGo, EngineUnity, EngineGodot:
	case EngineUnreal:
		out = append(out, aimOffsetClip(AimOffsetRefClip, keyed, ref))
	default:
		return nil, rep, fmt.Errorf("aimoffset: unknown engine %q: want %s", o.Engine, strings.Join(ImportEngines, ", "))
	}
	const deg = math.Pi / 180
	for _, yaw := range o.Yaw {
		for _, pitch := range o.Pitch {
			local := slices.Clone(ref)
			animbvh.TurnAimChain(rp, local, chain, followers, func(share float64) math3d.Quat {
				return aimOffsetTurn(base, refForward, yaw*deg*share, pitch*deg*share)
			})
			target := aimOffsetTurn(base, refForward, yaw*deg, pitch*deg).RotateVec3(refForward)
			got := forward(rp.Globals(local))
			errDeg := math.Acos(math.Max(-1, math.Min(1, float64(got.Dot(target))))) / deg
			name := AimOffsetClipName(yaw, pitch)
			rep.Samples = append(rep.Samples, AimOffsetSample{Clip: name, Yaw: yaw, Pitch: pitch, ErrorDeg: animcore.R6(errDeg)})
			rep.MaxErrorDeg = math.Max(rep.MaxErrorDeg, animcore.R6(errDeg))
			out = append(out, aimOffsetEngineClip(o.Engine, name, keyed, rp, local, ref))
		}
	}
	return out, rep, nil
}

// aimOffsetReference is every joint's local transform in the reference pose: the rest pose, or clip ref sampled at t seconds.
func aimOffsetReference(doc *gltf.Document, rp *animclipedit.RigPose, ref string, t float64) ([]math3d.Transform, error) {
	if ref == AimOffsetRest {
		return slices.Clone(rp.RestLocal), nil
	}
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
		return nil, fmt.Errorf("aimoffset: the reference time must be finite and nonnegative, got %g", t)
	}
	ai := animcore.FindClipIndex(doc, ref)
	if ai < 0 {
		return nil, diag.Usagef("aimoffset: the rig has no clip %q for the reference pose (it has %v; or use %s)", ref, animcore.AvailableClipNames(doc), AimOffsetRest)
	}
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return nil, fmt.Errorf("aimoffset: %w", err)
	}
	player.SetLoop(false)
	if d := player.Duration().Seconds(); t > d+1e-6 {
		return nil, fmt.Errorf("aimoffset: the reference time %g s is past the end of %s, %g s long", t, ref, d)
	}
	player.Seek(time.Duration(math.Round(t * float64(time.Second))))
	return slices.Clone(player.LocalTransforms()), nil
}

// aimOffsetEngineClip is the aim pose local, solved from the reference ref, as engine's additive blending takes it: see AimOffsetOptions.Engine.
func aimOffsetEngineClip(engine, name string, joints []int, rp *animclipedit.RigPose, local, ref []math3d.Transform) scenecore4.GLBNodeAnimation {
	switch engine {
	case EngineUnreal:
		return aimOffsetClip(name, joints, local)
	case EngineUnity:
		an := aimOffsetClip(name, joints, ref)
		an.Times = append(an.Times, AimOffsetUnityFrame)
		for i, j := range joints {
			q, r := local[j].Rot.Norm(), ref[j].Rot.Norm()
			if q.Dot(r) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			an.Channels[i].Values = append(an.Channels[i].Values, q.X, q.Y, q.Z, q.W)
		}
		return an
	case EngineGodot:
		// Godot sets a bone to base * rest⁻¹ * key; with the reference below, rest * ref⁻¹ * aim lands it on the aim pose.
		godot := slices.Clone(local)
		for _, j := range joints {
			godot[j].Rot = rp.RestLocal[j].Rot.Mul(ref[j].Rot.Inverse()).Mul(local[j].Rot).Norm()
		}
		return aimOffsetClip(name, joints, godot)
	}
	an := aimOffsetClip(name, joints, local)
	for i, j := range joints {
		r := ref[j].Rot.Norm()
		an.Channels[i].Values = aaddExtractDelta(gltf.PathRotation, 4, an.Channels[i].Values, []float32{r.X, r.Y, r.Z, r.W})
	}
	return an
}

// aimOffsetClip is a one-frame clip keying the rotation of each of joints in pose.
func aimOffsetClip(name string, joints []int, pose []math3d.Transform) scenecore4.GLBNodeAnimation {
	an := scenecore4.GLBNodeAnimation{Name: name, Times: []float32{0}}
	for _, j := range joints {
		q := pose[j].Rot.Norm()
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: j, Path: "rotation", Values: []float32{q.X, q.Y, q.Z, q.W}})
	}
	return an
}

// DefaultAimOffsetChain is a humanoid's spine, chest, upper chest, neck and head, those of them bm (or, nil, the bone map guessed from the rig's bone names) maps, for an aim offset turning the upper body up to the head.
func DefaultAimOffsetChain(doc *gltf.Document, bm *anim3d.BoneMap) ([]string, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, fmt.Errorf("aimoffset: %w", err)
	}
	if bm == nil {
		bm = animcore.InferredBoneMap(doc, rig)
	}
	var chain []string
	for _, role := range []string{"Spine", "Chest", "UpperChest", "Neck", "Head"} {
		if name := bm.Bones[role]; name != "" {
			if _, ok := rig.BoneIndex(name); ok {
				chain = append(chain, name)
			}
		}
	}
	if len(chain) == 0 || chain[len(chain)-1] != bm.Bones["Head"] {
		return nil, errors.New("aimoffset: no humanoid head found to aim; name the bones with -chain")
	}
	return chain, nil
}

// aimOffsetTurn is the model-space rotation that turns forward, the reference aim, yaw radians further about base's up axis and pitch radians further up about its right axis, adding to the reference's own heading and elevation in base rather than tilting about a fixed axis, so the aim lands on that heading and elevation exactly.
func aimOffsetTurn(base math3d.Quat, forward math3d.Vec3, yaw, pitch float64) math3d.Quat {
	f := base.Inverse().RotateVec3(forward)
	refYaw := math.Atan2(float64(f.X), float64(f.Z))
	refPitch := math.Asin(math.Max(-1, math.Min(1, float64(f.Y))))
	from := animcore.RotY(refYaw).Mul(animcore.RotX(-refPitch))
	to := animcore.RotY(refYaw + yaw).Mul(animcore.RotX(-(refPitch + pitch)))
	return base.Mul(to).Mul(from.Inverse()).Mul(base.Inverse()).Norm()
}
