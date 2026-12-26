package scenecore5

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SnapshotNodeLocals records the Local transform of every node reachable in b and returns a function that restores them.
func SnapshotNodeLocals(b *scenemodel.Built) func() {
	if b == nil {
		return func() {}
	}
	type saved struct {
		n *scene3d.Node
		t math3d.Transform
	}
	nodes := scenecore3.CollectAllNodes(b)
	all := make([]saved, len(nodes))
	for i, n := range nodes {
		all[i] = saved{n: n, t: n.Local}
	}
	return func() {
		for _, s := range all {
			s.n.SetLocal(s.t)
		}
	}
}

// GLTFClipDuration returns the duration in seconds of the named embedded glTF animation clip in b, if present.
func GLTFClipDuration(b *scenemodel.Built, clipName string) (float64, bool) {
	_, a, ok := scenecore3.FindModelClip(b, clipName)
	if !ok {
		return 0, false
	}
	var end float32
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if t > end {
				end = t
			}
		}
	}
	return float64(end), true
}

// PoseGLTFClip applies an embedded glTF animation clip named clipName to b's nodes at time tSec (seconds).
func PoseGLTFClip(b *scenemodel.Built, clipName string, tSec float64) (float64, error) {
	m, a, ok := scenecore3.FindModelClip(b, clipName)
	if !ok {
		return 0, diag.Usagef("embedded glTF animation clip %q not found", clipName)
	}
	var end float32
	for ci := range a.Channels {
		for _, t := range a.Channels[ci].Times {
			if t > end {
				end = t
			}
		}
	}
	if tSec < 0 || tSec > float64(end)+1e-6 {
		return float64(end), fmt.Errorf("time %g s is outside clip %q (0..%g s)", tSec, clipName, end)
	}
	t := float32(tSec)
	for ci := range a.Channels {
		ch := &a.Channels[ci]
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil || len(ch.Times) == 0 {
			continue
		}
		node := m.Nodes[ch.TargetNode]
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			node.SetPosition(s.Translation)
		case gltf.PathRotation:
			node.SetRotation(s.Rotation.Norm())
		case gltf.PathScale:
			node.SetScale(s.Scale)
		}
	}
	return float64(end), nil
}
