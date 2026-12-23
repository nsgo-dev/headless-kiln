package blendgen

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// DecimateModifierData.mode
const (
	decimateCollapse = 0
	decimateUnsubdiv = 1
	decimatePlanar   = 2
)

// DecimateModifierData.flag
const (
	decimateInvertGroup   = 1
	decimateTriangulate   = 2
	decimateAllBoundaries = 4
	decimateSymmetry      = 8
)

// DecimateModifierData.delimit
const (
	decimateDelimitNormal = 1
	decimateDelimitMat    = 2
	decimateDelimitSeam   = 4
	decimateDelimitSharp  = 8
	decimateDelimitUV     = 16
)

// decimateMinInputFaces is the fewest faces Blender decimates.
const decimateMinInputFaces = 4

// Decimate is the Decimate modifier. A mesh of fewer than four faces is left as it is, as Blender leaves it. Collapse merges edges by their quadric error (Garland and Heckbert 1997) until the triangles left are at most the ratio of the mesh's triangles, Un-Subdivide removes every other vertex of grids of quads for each iteration, and Planar dissolves the edges between faces bent less than the angle limit and then the vertices between edges bent less than it.
func Decimate(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	if m.Faces() < decimateMinInputFaces {
		return m, nil
	}
	flag := v.Int("flag")
	switch mode := v.Int("mode"); mode {
	case decimateCollapse:
		return decimateCollapseMesh(m, v.Float("percent"), flag, int(v.Int("symmetry_axis")), groupWeights(o, m, v.String("defgrp_name"), flag&decimateInvertGroup != 0), v.Float("defgrp_factor"))
	case decimateUnsubdiv:
		return unsubdivide(m, int(v.Int("iter"))), nil
	case decimatePlanar:
		if flag&decimateAllBoundaries != 0 {
			return nil, errors.New("its planar All Boundaries is not evaluated")
		}
		return planarDissolve(m, v.Float("angle"), int(v.Int("delimit"))), nil
	default:
		return nil, fmt.Errorf("its mode %d is not one kiln knows", mode)
	}
}
