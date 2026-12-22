package sceneimport

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
)

// simClipName names the clip that plays a .blend file's baked simulations.
const simClipName = "simulation"

// simAnim is a mesh object whose baked simulation moves its vertices: a morph target per cached frame, from first on in morph, keyed one at a time by the simulation clip.
type simAnim struct {
	o      *blend.Object
	morph  *ixMorph
	frames []int
	first  int
}

// simTargets gives im, the drawable of mesh object o made from the modifiers' mesh at the scene's frame (whose positions before material displacement are base), a morph target for each frame the baked caches of its Cloth and Soft Body modifiers hold: the offsets to the mesh its modifiers make at that frame, positions and the normals of corners, one corner per vertex. It returns morph with the targets added at weight 0, a new morph when morph is nil, and records the object for simClip. An object whose mesh changes vertex count between frames, or whose targets would exceed maxMorphDeltas, is reported and keeps its one frame.
func (bi *blendImport) simTargets(o *blend.Object, base [][3]float32, corners []int32, im *ixMesh, morph *ixMorph) *ixMorph {
	var frames []int
	var names []string
	for _, md := range o.Modifiers {
		if !md.Viewport || blendsim.Modifiers[md.Kind] == nil {
			continue
		}
		md.Scene = bi.at
		c, err := blendsim.ModifierCache(o, md)
		if err != nil {
			// The modifier's own evaluation reported it.
			continue
		}
		fs := c.Frames()
		if len(fs) < 2 {
			continue
		}
		names = append(names, md.Name)
		frames = append(frames, fs...)
		if c.Step > 1 {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the %s modifier %q caches every %d frames; the clip blends linearly between them", md.Kind, md.Name, c.Step))
		}
		if !c.Baked {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the %s modifier %q is not baked; the clip plays the frames it had simulated when the file was saved", md.Kind, md.Name))
		}
	}
	if len(frames) == 0 {
		return morph
	}
	slices.Sort(frames)
	frames = slices.Compact(frames)
	per := len(im.points) * 2
	if deltas := len(frames) * (per + len(frames)); deltas > maxMorphDeltas {
		bi.bd.drop("simulation", o.Name, fmt.Sprintf("the baked simulation moves %d vertices over %d frames, more than the %d offsets and weights kiln turns into morph targets; the mesh keeps the scene's frame", len(base), len(frames), maxMorphDeltas))
		return morph
	}
	if o.Anim != nil && len(o.Anim.Actions()) > 0 {
		bi.bd.drop("simulation", o.Name, "the object is animated, and its cache's world positions are taken into its space by its transform at the scene's frame")
	}
	targets := make([]ixTarget, 0, len(frames))
	for _, f := range frames {
		at := *bi.at
		at.Frame = float64(f)
		m := bi.modifiedAt(o, &at, false)
		if len(m.Positions) != len(base) {
			bi.bd.drop("simulation", o.Name, fmt.Sprintf("the mesh has %d vertices at frame %d and %d at the scene's frame; the mesh keeps the scene's frame", len(m.Positions), f, len(base)))
			return morph
		}
		normals := m.CornerNormals(bi.sc.Version)
		t := ixTarget{pos: make([][3]float64, len(im.points)), nrm: make([][3]float64, len(im.points))}
		for i, v := range im.points {
			a, b := m.Positions[v], base[v]
			t.pos[i] = [3]float64{float64(a[0] - b[0]), float64(a[1] - b[1]), float64(a[2] - b[2])}
			if i < len(corners) && int(corners[i]) < len(normals) {
				n := roundNormal(normals[corners[i]])
				t.nrm[i] = [3]float64{float64(n[0]) - im.nrm[i][0], float64(n[1]) - im.nrm[i][1], float64(n[2]) - im.nrm[i][2]}
			}
		}
		targets = append(targets, t)
	}
	if morph == nil {
		morph = &ixMorph{}
	}
	first := len(morph.names)
	for i, f := range frames {
		im.targets = append(im.targets, targets[i])
		morph.names = append(morph.names, fmt.Sprintf("%s %d", names[0], f))
		morph.weights = append(morph.weights, 0)
	}
	bi.sims = append(bi.sims, simAnim{o: o, morph: morph, frames: frames, first: first})
	return morph
}

// simClip adds the clip "simulation", which plays the baked simulations simTargets found over the frames they cache together, each frame at its own time as an action's clip keys it: at each frame an object's target for the frame it last cached at or before it weighs 1, blending linearly to the next cached frame's, and before its first and after its last cached frame the first or last target weighs 1. The base mesh, the scene's frame, adds weight 1 minus the targets'.
func (bi *blendImport) simClip() {
	if len(bi.sims) == 0 {
		return
	}
	lo, hi := math.MaxInt, math.MinInt
	for _, s := range bi.sims {
		lo, hi = min(lo, s.frames[0]), max(hi, s.frames[len(s.frames)-1])
	}
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	zero := float64(min(lo, 0))
	c := ixClip{name: simClipName}
	for f := lo; f <= hi; f++ {
		c.times = append(c.times, (float64(f)-zero)/fps)
	}
	for _, s := range bi.sims {
		w := ixWeights{morph: s.morph}
		for f := lo; f <= hi; f++ {
			vs := slices.Clone(s.morph.weights)
			i, exact := slices.BinarySearch(s.frames, f)
			switch {
			case exact:
				vs[s.first+i] = 1
			case i == 0:
				vs[s.first] = 1
			case i == len(s.frames):
				vs[s.first+i-1] = 1
			default:
				t := float64(f-s.frames[i-1]) / float64(s.frames[i]-s.frames[i-1])
				vs[s.first+i-1], vs[s.first+i] = 1-t, t
			}
			w.values = append(w.values, vs)
		}
		c.weights = append(c.weights, w)
	}
	bi.ix.clips = append(bi.ix.clips, c)
}
