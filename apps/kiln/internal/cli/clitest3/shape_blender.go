package clitest3

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// pulseClip is a clip that drives the first drawable's single morph target from 0 to 1.
func PulseClip(n *scene3d.Node) []scenemodel.GLBAnimation {
	return []scenemodel.GLBAnimation{{
		Name:     "pulse",
		Times:    []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {1}}}},
	}}
}

// clipWeights returns the keys of the weights channel of clip in the model at path.
func ClipWeights(t *testing.T, path, clip string) [][]float32 {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		if mc.Animation.Name != clip {
			continue
		}
		for _, ch := range mc.Animation.Channels {
			if ch.Path == scenemodel.GLBPathWeights {
				return ch.Weights
			}
		}
	}
	t.Fatalf("%s has no weights channel in clip %q", path, clip)
	return nil
}

func MorphByName(t *testing.T, d *scenemodel.Drawable, name string) scenemodel.MorphTarget {
	t.Helper()
	i := d.MorphTargetIndex(name)
	if i < 0 {
		t.Fatalf("no morph target %q in %v", name, d.MorphTargetNames())
	}
	return d.MorphTargets(0)[i]
}

// skinnedWorld returns the world positions of the first drawable of path, posed at clip time tSec when clip is set, with weights applied.
func SkinnedWorld(t *testing.T, path, clip string, tSec float64, weights map[string]float32) []math3d.Vec3 {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	if clip != "" {
		if _, err := scenecore5.PoseGLTFClip(sc.Built, clip, tSec); err != nil {
			t.Fatal(err)
		}
	}
	d := sc.Built.Drawables[0]
	w := make([]float32, len(d.MorphTargetNames()))
	for name, v := range weights {
		w[d.MorphTargetIndex(name)] = v
	}
	if err := d.SetMorphWeights(w); err != nil {
		t.Fatal(err)
	}
	mesh, mat := d.PosedMesh(0)
	out := make([]math3d.Vec3, len(mesh.Positions))
	for i, p := range mesh.Positions {
		out[i] = mat.TransformPoint(p)
	}
	return out
}
