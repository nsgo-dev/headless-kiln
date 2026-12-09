package anim

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/gltf"
)

// GLTFDrop is one thing a cutscene animates that SampleGLTFAnimation cannot carry into a glTF clip, which keeps node translation, rotation and scale only.
type GLTFDrop struct {
	Object string // the object it animates
	What   string
}

// GLTFDrops lists, in track order, the morph target weights of glTF model clips that c's animation tracks play. cutscene.SampleGLTFAnimation reports every other dropped track in GLBAnimation.Skipped, but at the pinned NSGo Game it only inspects animation files, so a gltfClip keying morph weights goes unreported; drop this once the pin includes nsgo-dev/nsgo-game#3762.
func (c *Clip) GLTFDrops() []GLTFDrop {
	if c == nil {
		return nil
	}
	var out []GLTFDrop
	seen := map[GLTFDrop]bool{}
	for ti := range c.Cutscene.Tracks {
		tr := &c.Cutscene.Tracks[ti]
		if tr.Kind != cutscene.TrackAnimation {
			continue
		}
		for _, cl := range tr.Clips {
			if cl.GLTFClip == "" || !c.gltfClipMorphs(tr.Target, cl.GLTFClip) {
				continue
			}
			d := GLTFDrop{Object: tr.Target, What: fmt.Sprintf("morph target weights of glTF clip %q", cl.GLTFClip)}
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

// gltfClipMorphs reports whether the glTF animation clip of the model object target animates morph target weights.
func (c *Clip) gltfClipMorphs(target, clip string) bool {
	if c.sc == nil || c.sc.Built == nil {
		return false
	}
	m := c.sc.Built.Models[target]
	if m == nil || m.Doc == nil {
		return false
	}
	for _, a := range m.Doc.Animations {
		if a.Name != clip {
			continue
		}
		return slices.ContainsFunc(a.Channels, func(ch gltf.AnimationChannel) bool { return ch.Path == gltf.PathWeights })
	}
	return false
}
