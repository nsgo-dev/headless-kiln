package animclipedit

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// paintedViews is how many of the directions all round a place has to be seen from to count as in sight, of the fourteen that are tried. An even surface is seen from half of them, the skin under a waistcoat from none.
const paintedViews = 3

// inSight returns what tells whether a place on meshes can be seen from outside, as player poses them now.
func inSight(meshes []paintedMesh, player *anim3d.Player, height float64) (func(math3d.Vec3) bool, error) {
	var tris [][3][3]float64
	var mats []math3d.Mat4
	var err error
	for m := range meshes {
		pm := &meshes[m]
		if mats, err = player.SkinMatricesForNodeInto(pm.node, mats); err != nil {
			return nil, err
		}
		all := make([]uint32, len(pm.prim.Positions))
		for i := range all {
			all[i] = uint32(i)
		}
		pos := pm.pose(all, mats)
		for t := range corners(pm.prim) / 3 {
			a, b, c := corner(pm.prim, 3*t), corner(pm.prim, 3*t+1), corner(pm.prim, 3*t+2)
			if max(a, b, c) < uint32(len(pos)) {
				tris = append(tris, [3][3]float64{vec64(pos[a]), vec64(pos[b]), vec64(pos[c])})
			}
		}
	}
	solid := scenecore8.NewSurfaceBVH(tris)
	var dirs [][3]float64
	for x := -1.0; x <= 1; x++ {
		for y := -1.0; y <= 1; y++ {
			for z := -1.0; z <= 1; z++ {
				// The six faces and the eight corners of a cube, turned a little so that no ray runs along an upright or level wall.
				if n := x*x + y*y + z*z; n == 1 || n == 3 {
					d := math.Sqrt(n)
					dirs = append(dirs, [3]float64{(x + 0.11*y) / d, (y + 0.13*z) / d, (z + 0.17*x) / d})
				}
			}
		}
	}
	return func(p math3d.Vec3) bool {
		free := 0
		for _, d := range dirs {
			if !solid.AnyHit(vec64(p), d, 1e-3*height, 4*height, -1) {
				free++
			}
		}
		return free >= paintedViews
	}, nil
}

// corners is how many corners the triangles of p have, and corner which vertex the one at k is.
func corners(p *gltf.Primitive) int {
	if len(p.Indices) == 0 {
		return len(p.Positions)
	}
	return len(p.Indices)
}

func corner(p *gltf.Primitive, k int) uint32 {
	if len(p.Indices) == 0 {
		return uint32(k)
	}
	return p.Indices[k]
}
