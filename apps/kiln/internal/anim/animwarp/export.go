package animwarp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// ExtrasKey is the key of an animation's glTF extras that holds its warp windows, beside the "events" NSGo Game reads. NSGo Game takes a window as a ranged clip event instead, which EncodeEngine writes for EngineNSGo.
const ExtrasKey = "motion_warp"

// Version is the version of the extras and sidecar schema.
const Version = 1

// ClipWarp is the value of an animation's extras.motion_warp: the schema version, the root node the deltas measure, and the windows in start order.
type ClipWarp struct {
	Version int      `json:"version"`
	Root    string   `json:"root"`
	Windows []Window `json:"windows"`
}

// ParseExtras returns the warp windows an animation's extras carry, nil when it has none.
func ParseExtras(raw json.RawMessage) (*ClipWarp, error) {
	obj, _, err := animcore.CevxParseExtras(raw)
	if err != nil {
		return nil, err
	}
	v, ok := obj[ExtrasKey]
	if !ok {
		return nil, nil
	}
	var cw ClipWarp
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cw); err != nil {
		return nil, fmt.Errorf("extras.%s: %w", ExtrasKey, err)
	}
	if cw.Version != Version {
		return nil, fmt.Errorf("extras.%s: version %d, want %d", ExtrasKey, cw.Version, Version)
	}
	for i, w := range cw.Windows {
		if _, err := w.Mode(); err != nil {
			return nil, fmt.Errorf("extras.%s.windows[%d]: %w", ExtrasKey, i, err)
		}
	}
	return &cw, nil
}

// SetExtrasGLB stores cw as animation ai's extras.motion_warp, dropping the key for nil, and keeps its other extras, its keys and the rest of the file as they are.
func SetExtrasGLB(glb []byte, ai int, cw *ClipWarp) ([]byte, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, err
	}
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	raw := doc.Animations[ai].Extras
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] != '{' && !bytes.Equal(t, []byte("null")) {
		return nil, fmt.Errorf("clip %q has extras that are not a JSON object, so warp windows cannot be stored beside them", doc.Animations[ai].Name)
	}
	obj, _, err := animcore.CevxParseExtras(raw)
	if err != nil {
		return nil, err
	}
	delete(obj, ExtrasKey)
	if cw != nil {
		v, err := json.Marshal(cw)
		if err != nil {
			return nil, err
		}
		obj[ExtrasKey] = v
	}
	var extras json.RawMessage
	if len(obj) > 0 {
		if extras, err = json.Marshal(obj); err != nil {
			return nil, err
		}
	}
	out, err := animrootmotion.CevxSetAnimationExtras(glb, ai, extras)
	if err != nil {
		return nil, err
	}
	check, err := modelfile.Load(out, nil)
	if err == nil {
		_, err = anim3d.ClipFromGLTF(check, ai)
	}
	if err != nil {
		return nil, fmt.Errorf("verify output: %w", err)
	}
	return out, nil
}

// SidecarFormat names the sidecar's format.
const SidecarFormat = "kiln-motion-warp"

// Sidecar is the JSON file kiln warpwin -sidecar writes: every clip with windows, each as its extras hold it.
type Sidecar struct {
	Format  string        `json:"format"`
	Version int           `json:"version"`
	Model   string        `json:"model,omitempty"`
	Clips   []SidecarClip `json:"clips"`
}

// SidecarClip is one clip of a sidecar.
type SidecarClip struct {
	Name     string   `json:"name"`
	Duration float64  `json:"duration"`
	Root     string   `json:"root"`
	Windows  []Window `json:"windows"`
}

// EncodeSidecar writes s as indented JSON with a trailing newline.
func EncodeSidecar(s Sidecar) ([]byte, error) {
	s.Format, s.Version = SidecarFormat, Version
	if s.Clips == nil {
		s.Clips = []SidecarClip{}
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// DecodeSidecar reads a sidecar strictly.
func DecodeSidecar(data []byte) (Sidecar, error) {
	var s Sidecar
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Sidecar{}, err
	}
	if s.Format != SidecarFormat || s.Version != Version {
		return Sidecar{}, fmt.Errorf("format %q version %d, want %q version %d", s.Format, s.Version, SidecarFormat, Version)
	}
	for _, c := range s.Clips {
		for i, w := range c.Windows {
			if _, err := w.Mode(); err != nil {
				return Sidecar{}, fmt.Errorf("clip %q window %d: %w", c.Name, i, err)
			}
		}
	}
	return s, nil
}

// Engines engine-shaped files are written for, as kiln rig events -engine names them.
const (
	EngineNSGo   = "nsgo"
	EngineUnity  = "unity"
	EngineUnreal = "unreal"
)

// Engines lists the engine names.
var Engines = []string{EngineNSGo, EngineUnity, EngineUnreal}

// NSGoEventName is the name of the ranged clip event each window becomes for NSGo Game; its payload is the warp target's name.
const NSGoEventName = "motion_warp"

// unityEvent is a UnityEngine.AnimationEvent, with time in seconds as AnimationClip.events holds it.
type unityEvent struct {
	Time            json.Number `json:"time"`
	FunctionName    string      `json:"functionName"`
	StringParameter string      `json:"stringParameter"`
	FloatParameter  json.Number `json:"floatParameter"`
	IntParameter    int         `json:"intParameter"`
}

// unityMatchTarget is the arguments of one Animator.MatchTarget call, apart from the world target the game supplies.
type unityMatchTarget struct {
	Target               string          `json:"target"`
	AvatarTarget         string          `json:"avatarTarget"`
	StartNormalizedTime  json.Number     `json:"startNormalizedTime"`
	TargetNormalizedTime json.Number     `json:"targetNormalizedTime"`
	WeightMask           unityWeightMask `json:"weightMask"`
	Offset               [3]json.Number  `json:"offset"`
}

type unityWeightMask struct {
	PositionXYZWeight [3]int `json:"positionXYZWeight"`
	RotationWeight    int    `json:"rotationWeight"`
}

type unityClip struct {
	Name         string             `json:"name"`
	Length       json.Number        `json:"length"`
	Events       []unityEvent       `json:"events"`
	MatchTargets []unityMatchTarget `json:"matchTargets"`
}

type unityDoc struct {
	Format  string      `json:"format"`
	Version int         `json:"version"`
	Model   string      `json:"model,omitempty"`
	Clips   []unityClip `json:"clips"`
}

// unrealNotifyState is an AnimNotifyState_MotionWarping on an AnimSequence and its root motion modifier's properties.
type unrealNotifyState struct {
	Class    string         `json:"class"`
	Track    string         `json:"track"`
	Start    json.Number    `json:"start"`
	Duration json.Number    `json:"duration"`
	Modifier unrealModifier `json:"root_motion_modifier"`
}

type unrealModifier struct {
	Class           string         `json:"class"`
	WarpTargetName  string         `json:"warp_target_name"`
	WarpTranslation bool           `json:"warp_translation"`
	IgnoreZAxis     bool           `json:"ignore_z_axis"`
	WarpRotation    bool           `json:"warp_rotation"`
	RotationType    string         `json:"rotation_type"`
	TargetOffset    [3]json.Number `json:"target_offset_cm"`
}

type unrealSequence struct {
	Name         string              `json:"name"`
	Length       json.Number         `json:"length"`
	NotifyStates []unrealNotifyState `json:"notify_states"`
}

type unrealDoc struct {
	Format    string           `json:"format"`
	Version   int              `json:"version"`
	Model     string           `json:"model,omitempty"`
	Sequences []unrealSequence `json:"sequences"`
}

func num(v float64) json.Number {
	v = r6(v)
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return json.Number(fmt.Sprintf("%d", int64(v)))
	}
	return json.Number(fmt.Sprintf("%g", v))
}

// unityVec turns a glTF vector, +x left of a character facing +z, into Unity's left-handed axes, where +x is the character's right: x flips.
func unityVec(v [3]float64) [3]json.Number { return [3]json.Number{num(-v[0]), num(v[1]), num(v[2])} }

// unrealVec turns a glTF vector in meters into Unreal's centimeters with +x forward, +y right and +z up.
func unrealVec(v [3]float64) [3]json.Number {
	return [3]json.Number{num(100 * v[2]), num(-100 * v[0]), num(100 * v[1])}
}

// EncodeEngine writes s's windows in engine's shape: for NSGo Game, an events sidecar (anim3d.LoadEventsSidecar) holding each window as a ranged NSGoEventName event over its span, whose payload is the target and whose data lists the warped components ("warp") and the target offset, so the game builds an anim3d.MotionWarp from the event's Span for anim3d.WarpRootMotion; for Unity, each window as a MotionWarpBegin and a MotionWarpEnd AnimationEvent carrying the target name, with the Animator.MatchTarget arguments that do the same warp; for Unreal, each window as an AnimNotifyState_MotionWarping with a skew-warp root motion modifier. The output depends only on its inputs.
func EncodeEngine(engine string, s Sidecar) ([]byte, error) {
	var doc any
	switch engine {
	case EngineNSGo:
		clips := map[string][]anim3d.ClipEvent{}
		for _, c := range s.Clips {
			evs := []anim3d.ClipEvent{}
			for _, w := range c.Windows {
				if _, err := w.Mode(); err != nil {
					return nil, err
				}
				off := w.TargetOffset
				evs = append(evs, anim3d.ClipEvent{Time: float32(w.Start), Duration: float32(w.End - w.Start), Name: NSGoEventName, Payload: w.Target, Data: map[string]any{"warp": slices.Clone(w.Warp), "target_offset": []float64{off[0], off[1], off[2]}}})
			}
			clips[c.Name] = evs
		}
		return anim3d.MarshalEventsSidecar(clips)
	case EngineUnity:
		u := unityDoc{Format: "kiln-unity-motion-warp", Version: Version, Model: s.Model, Clips: []unityClip{}}
		for _, c := range s.Clips {
			uc := unityClip{Name: c.Name, Length: num(c.Duration), Events: []unityEvent{}, MatchTargets: []unityMatchTarget{}}
			for _, w := range c.Windows {
				m, err := w.Mode()
				if err != nil {
					return nil, err
				}
				uc.Events = append(uc.Events,
					unityEvent{Time: num(w.Start), FunctionName: "MotionWarpBegin", StringParameter: w.Target, FloatParameter: num(w.End)},
					unityEvent{Time: num(w.End), FunctionName: "MotionWarpEnd", StringParameter: w.Target, FloatParameter: num(w.Start)})
				var mask unityWeightMask
				if m.XY {
					mask.PositionXYZWeight[0], mask.PositionXYZWeight[2] = 1, 1
				}
				if m.Z {
					mask.PositionXYZWeight[1] = 1
				}
				if m.Yaw {
					mask.RotationWeight = 1
				}
				uc.MatchTargets = append(uc.MatchTargets, unityMatchTarget{
					Target: w.Target, AvatarTarget: "Root",
					StartNormalizedTime: num(w.Start / c.Duration), TargetNormalizedTime: num(w.End / c.Duration),
					WeightMask: mask, Offset: unityVec(w.TargetOffset),
				})
			}
			u.Clips = append(u.Clips, uc)
		}
		doc = u
	case EngineUnreal:
		u := unrealDoc{Format: "kiln-unreal-motion-warp", Version: Version, Model: s.Model, Sequences: []unrealSequence{}}
		for _, c := range s.Clips {
			us := unrealSequence{Name: c.Name, Length: num(c.Duration), NotifyStates: []unrealNotifyState{}}
			for _, w := range c.Windows {
				m, err := w.Mode()
				if err != nil {
					return nil, err
				}
				us.NotifyStates = append(us.NotifyStates, unrealNotifyState{
					Class: "AnimNotifyState_MotionWarping", Track: "MotionWarping",
					Start: num(w.Start), Duration: num(w.End - w.Start),
					Modifier: unrealModifier{
						Class: "RootMotionModifier_SkewWarp", WarpTargetName: w.Target,
						WarpTranslation: m.Translation(), IgnoreZAxis: !m.Z, WarpRotation: m.Yaw, RotationType: "Default",
						TargetOffset: unrealVec(w.TargetOffset),
					},
				})
			}
			u.Sequences = append(u.Sequences, us)
		}
		doc = u
	default:
		return nil, errors.New("unknown engine " + engine)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
