// Package sdfmesh hands kiln sculpt's mesher to the CAD kernel. cad and scene may not import each other, so scene registers its mesher here when it is linked in and cad's remesh calls it, the way database/sql reaches its drivers.
package sdfmesh

import (
	"errors"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Func meshes the solid whose signed distance is sdf (negative inside, changing by at most 1 per unit of distance) and which lies within lo..hi, at res voxels along the box's longest side.
type Func func(lo, hi [3]float64, res int, sdf func(x, y, z float64) float64) (render3d.Mesh, error)

var mesher Func

// Register installs the mesher; scene calls it from init.
func Register(f Func) { mesher = f }

// Polygonize meshes sdf with the registered mesher.
func Polygonize(lo, hi [3]float64, res int, sdf func(x, y, z float64) float64) (render3d.Mesh, error) {
	if mesher == nil {
		return render3d.Mesh{}, errors.New("no SDF mesher is linked in: import internal/scene")
	}
	return mesher(lo, hi, res, sdf)
}
