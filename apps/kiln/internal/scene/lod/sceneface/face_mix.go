package sceneface

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FaceShapeMix is a shape made of ARKit shapes, each at a weight.
type FaceShapeMix struct {
	Name string
	Of   []FaceShapeWeight
}

// FaceShapeWeight is one ARKit shape of a mix, by its name in scenecore1.ARKitShapeNames.
type FaceShapeWeight struct {
	Shape string
	W     float64
}

// MixFaceShapes returns the displacement of each mix on the face AddFaceShapes finds in b, scaled by strength, and where that face is. Eyes and a mouth painted on the face place it as they do there.
func MixFaceShapes(b *scenemodel.Built, mixes []FaceShapeMix, strength float64) ([]ShapeDelta, *FaceLandmarks, error) {
	hb := findHeadBone(b)
	front := 0.0
	if hb != nil {
		front = hb.front
	}
	f, err := sliceFace(b, front, nil)
	if f == nil && hb == nil {
		return nil, nil, err
	}
	pf, perr := FindPaintedFace(b)
	if perr != nil {
		pf = nil
	}
	if f, err = settleFace(b, hb, f, err, front, pf); err != nil {
		return nil, nil, err
	}
	out := make([]ShapeDelta, len(mixes))
	for i, m := range mixes {
		var moves []faceMove
		for _, c := range m.Of {
			ms := arkitMoves(f, c.Shape)
			if ms == nil {
				return nil, nil, fmt.Errorf("shape %q mixes %q, which is no ARKit shape", m.Name, c.Shape)
			}
			for _, mv := range ms {
				moves = append(moves, mv.Scaled(c.W*strength))
			}
		}
		out[i] = ShapeDelta{Name: m.Name, Delta: f.delta(moves), Share: f.share}
	}
	lm := f.Landmarks()
	if pf != nil {
		lm.Painted = &pf.report
	}
	return out, lm, nil
}
