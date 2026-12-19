package clicore

import (
	"bytes"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"go.yaml.in/yaml/v3"
)

type RagdollResult struct {
	JSONResult
	Input string `json:"input"`
	// Rig is the -rig file, empty when the ragdoll was fitted to the model.
	Rig      string                            `json:"rig,omitempty"`
	File     string                            `json:"file,omitempty"`
	Bytes    int                               `json:"bytes,omitempty"`
	Impulses []animrootmotion.RagdollImpulse   `json:"impulses,omitempty"`
	Bake     *animrootmotion.RagdollBakeReport `json:"bake,omitempty"`
}

// parseRagdollRig decodes a *.ragdoll.yaml strictly.
func ParseRagdollRig(data []byte) (*collision.Ragdoll, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var r collision.Ragdoll
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	if r.Version != collision.RagdollVersion {
		return nil, fmt.Errorf("version must be %d, got %d", collision.RagdollVersion, r.Version)
	}
	if len(r.Bodies) == 0 {
		return nil, fmt.Errorf("no bodies")
	}
	return &r, nil
}

// ragdollAnimRig is r as anim.BakeRagdoll takes it.
func RagdollAnimRig(r *collision.Ragdoll) animrootmotion.RagdollRig {
	var out animrootmotion.RagdollRig
	for _, b := range r.Bodies {
		ab := animrootmotion.RagdollBody{Bone: b.Bone, Shape: string(b.Shape), Center: b.Center, Rotation: b.Rotation, Radius: b.Radius, Height: b.Height, Mass: b.Mass}
		if b.HalfExtents != nil {
			ab.HalfExtents = *b.HalfExtents
		}
		out.Bodies = append(out.Bodies, ab)
	}
	for _, j := range r.Joints {
		out.Joints = append(out.Joints, animrootmotion.RagdollJoint{
			Parent: j.Parent, Child: j.Child, Type: j.Type, Anchor: j.Anchor, Axis: j.Axis,
			Swing1Deg: j.Swing1Deg, Swing2Deg: j.Swing2Deg, TwistMinDeg: j.TwistMinDeg, TwistMaxDeg: j.TwistMaxDeg,
		})
		if j.Bend != nil {
			out.Joints[len(out.Joints)-1].Bend = &animrootmotion.RagdollBend{MinDeg: j.Bend.MinDeg, MaxDeg: j.Bend.MaxDeg}
		}
	}
	out.IgnorePairs = r.IgnorePairs
	return out
}
