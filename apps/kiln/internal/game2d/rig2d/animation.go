package rig2d

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"
)

// Animation is a clip baked to keys: every bone's Offset at each of Times, seconds from 0 to Duration, Keys[k][b] being bone b's at Times[k]. A looping clip's last key equals its first.
type Animation struct {
	Name     string
	Duration float64
	Loop     bool
	Times    []float64
	Keys     [][]Offset
	Events   []Event
}

// Event is a moment a clip marks for the game, such as a footstep, an attack's hit or a landing; Payload says more, such as which foot.
type Event struct {
	Time    float64 `json:"time"`
	Name    string  `json:"name"`
	Payload string  `json:"payload,omitempty"`
}

// Channels reports which of bone b's translation, rotation and scale ever leave the setup pose.
func (a *Animation) Channels(b int) (move, turn, scale bool) {
	for _, k := range a.Keys {
		o := k[b]
		move = move || o.X != 0 || o.Y != 0
		turn = turn || o.Rotation != 0
		scale = scale || o.ScaleX != 1 || o.ScaleY != 1
	}
	return move, turn, scale
}

// World poses the bones at each key of a.
func (r *Rig) World(a *Animation) [][]Affine {
	out := make([][]Affine, len(a.Keys))
	for k, offs := range a.Keys {
		out[k] = Pose(r.Bones, offs)
	}
	return out
}

// nsgoAnimations returns the rig's clips as NSGo Game's skeletal animations, in its screen convention like the setup pose. NSGo Game's events carry only a name, so an event's payload is left out (https://github.com/nsgo-dev/nsgo-game/issues/4129).
func (r *Rig) nsgoAnimations() map[string]*skeletal.Animation {
	if len(r.Animations) == 0 {
		return nil
	}
	secs := func(s float64) time.Duration { return time.Duration(math.Round(s * float64(time.Second))) }
	out := map[string]*skeletal.Animation{}
	for ai := range r.Animations {
		a := &r.Animations[ai]
		an := &skeletal.Animation{Name: a.Name, Duration: secs(a.Duration), Loop: a.Loop, Bones: map[string]skeletal.BoneTimeline{}}
		for b, bone := range r.Bones {
			move, turn, scale := a.Channels(b)
			if !move && !turn && !scale {
				continue
			}
			var tl skeletal.BoneTimeline
			for k, t := range a.Times {
				o := a.Keys[k][b]
				if move {
					tl.Translate = append(tl.Translate, skeletal.Vec2Keyframe{Time: secs(t), X: float32(round4(o.X)), Y: float32(round4(o.Y))})
				}
				if turn {
					tl.Rotate = append(tl.Rotate, skeletal.FloatKeyframe{Time: secs(t), Value: float32(o.Rotation)})
				}
				if scale {
					tl.Scale = append(tl.Scale, skeletal.Vec2Keyframe{Time: secs(t), X: float32(round4(o.ScaleX)), Y: float32(round4(o.ScaleY))})
				}
			}
			an.Bones[bone.Name] = tl
		}
		for _, e := range a.Events {
			an.Events = append(an.Events, skeletal.AnimationEvent{Time: secs(e.Time), Name: e.Name})
		}
		out[a.Name] = an
	}
	return out
}

// spineKey is one key of a Spine 4 bone timeline: rotate keys use Value (degrees counter-clockwise), translate and scale keys X and Y.
type spineKey struct {
	Time  float64  `json:"time"`
	Value *float64 `json:"value,omitempty"`
	X     *float64 `json:"x,omitempty"`
	Y     *float64 `json:"y,omitempty"`
}

type spineBoneTimeline struct {
	Rotate    []spineKey `json:"rotate,omitempty"`
	Translate []spineKey `json:"translate,omitempty"`
	Scale     []spineKey `json:"scale,omitempty"`
}

type spineEvent struct {
	Time   float64 `json:"time"`
	Name   string  `json:"name"`
	String string  `json:"string,omitempty"`
}

type spineAnimation struct {
	Bones  map[string]spineBoneTimeline `json:"bones,omitempty"`
	Events []spineEvent                 `json:"events,omitempty"`
}

// spineAnimations returns the rig's clips as Spine 4 animations, y up and degrees counter-clockwise like its setup pose, and the events they mark, which Spine declares once at the top of the file.
func (r *Rig) spineAnimations() (map[string]spineAnimation, map[string]struct{}) {
	if len(r.Animations) == 0 {
		return nil, nil
	}
	f := func(v float64) *float64 { v = round4(v); return &v }
	anims, events := map[string]spineAnimation{}, map[string]struct{}{}
	for ai := range r.Animations {
		a := &r.Animations[ai]
		an := spineAnimation{Bones: map[string]spineBoneTimeline{}}
		for b, bone := range r.Bones {
			move, turn, scale := a.Channels(b)
			if !move && !turn && !scale {
				continue
			}
			var tl spineBoneTimeline
			for k, t := range a.Times {
				o, t := a.Keys[k][b], round4(t)
				if turn {
					tl.Rotate = append(tl.Rotate, spineKey{Time: t, Value: f(-o.Rotation * 180 / math.Pi)})
				}
				if move {
					tl.Translate = append(tl.Translate, spineKey{Time: t, X: f(o.X), Y: f(-o.Y)})
				}
				if scale {
					tl.Scale = append(tl.Scale, spineKey{Time: t, X: f(o.ScaleX), Y: f(o.ScaleY)})
				}
			}
			an.Bones[bone.Name] = tl
		}
		for _, e := range a.Events {
			an.Events = append(an.Events, spineEvent{Time: round4(e.Time), Name: e.Name, String: e.Payload})
			events[e.Name] = struct{}{}
		}
		anims[a.Name] = an
	}
	return anims, events
}
