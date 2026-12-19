package sceneface

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AddBodyShapes adds to b's skinned humanoid the character-creator body sliders, BodyShapeNames, each a morph target generated from the skeleton: bones maps humanoid slots (package anim's, such as upper_arm_l) to joint names. A vertex moves by its skin weights on the bones each slider reshapes, so hands, feet and the head stay as they are, and the left and right sides move alike on a symmetric rig. The girth sliders scale the cross-section about each bone's line, smoothly along it; the length sliders (height_torso, shoulders, arm_length, leg_length) lengthen bones and come with bone offsets, in the report, that an engine adds to the joints' rest translations at the slider's weight, the morph target holding only the stretch the offsets cannot give; leg_length lifts the hips by what the legs gain, so the feet stay on the floor.
func AddBodyShapes(b *scenemodel.Built, bones map[string]string) ([]scenecore3.AddedShape, *scenebodyshapes.BodyShapesReport, error) {
	r, err := scenebodyshapes.NewBodyRig(b, bones)
	if err != nil {
		return nil, nil, err
	}
	fields := r.Vertices(b)
	if len(fields) == 0 {
		return nil, nil, fmt.Errorf("the model has no visible skinned mesh")
	}
	rep := &scenebodyshapes.BodyShapesReport{Bones: r.Bones}
	zero := func([3]float64) [3]float64 { return [3]float64{} }
	mirror := r.MirrorPairs(fields)
	var shapes []ShapeDelta
	for i := range scenebodyshapes.BodySliders {
		spec := &scenebodyshapes.BodySliders[i]
		m := r.Motion(spec)
		var flat [][3]float64
		var in []bool
		for _, f := range fields {
			for v, p := range f.Pos {
				flat = append(flat, r.Displace(m, p, f.Js[v][:], f.Ws[v][:]))
				in = append(in, r.InRegion(spec, f.Js[v][:], f.Ws[v][:]))
			}
		}
		flat = r.Symmetric(flat, in, mirror)
		exact := map[*scenemodel.Part][][3]float64{}
		off := 0
		for _, f := range fields {
			exact[f.Part] = flat[off : off+len(f.Pos)]
			off += len(f.Pos)
		}
		offs, err := r.Offsets(m)
		if err != nil {
			return nil, nil, err
		}
		rep.Sliders = append(rep.Sliders, scenebodyshapes.BodySlider{Name: spec.Name, Region: spec.Region(), BoneOffsets: offs})
		shapes = append(shapes, ShapeDelta{Name: spec.Name, Delta: zero, Exact: exact, TurnExact: true})
	}
	added, err := AddShapeDeltas(b, shapes, false)
	if err != nil {
		return nil, nil, err
	}
	return added, rep, nil
}
