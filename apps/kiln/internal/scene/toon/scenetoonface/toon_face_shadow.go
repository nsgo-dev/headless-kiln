package scenetoonface

import (
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// faceShadowFromFace returns the threshold map, w by h texels, of a mesh lying on the face, such as the face decals: triangles idx, at rest world points pos, whose UVs uvs lie in the map's left half, each texel taking the thresholds of the face's map faceMap at the closest point of the face's surfaces faces, for a light on the right from there and for a light on the left from its mirror. So the mesh's shadow lies exactly where the face's beneath it does.
func FaceShadowFromFace(w, h int, idx []uint32, uvs []math3d.Vec2, pos [][3]float64, faces []scenefbx.FaceShadowSurface, faceMap *image.Gray) *image.Gray {
	var tris [][3][3]float64
	var src [][2]int
	for si, f := range faces {
		for t := 0; t+2 < len(f.Idx); t += 3 {
			tris = append(tris, [3][3]float64{f.World[f.Idx[t]], f.World[f.Idx[t+1]], f.World[f.Idx[t+2]]})
			src = append(src, [2]int{si, t})
		}
	}
	mp := image.NewGray(image.Rect(0, 0, w, h))
	set := make([]bool, w*h)
	if len(tris) == 0 {
		scenefbx.GrowFaceShadow(mp, set)
		return mp
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	sample := func(u, v float32) uint8 {
		fw, fh := faceMap.Rect.Dx(), faceMap.Rect.Dy()
		x, y := float64(u)*float64(fw)-0.5, float64(v)*float64(fh)-0.5
		x0, y0 := int(math.Floor(x)), int(math.Floor(y))
		fx, fy := x-float64(x0), y-float64(y0)
		at := func(i, j int) float64 {
			i, j = min(max(i, 0), fw-1), min(max(j, 0), fh-1)
			return float64(faceMap.Pix[j*faceMap.Stride+i])
		}
		c := (at(x0, y0)*(1-fx)+at(x0+1, y0)*fx)*(1-fy) + (at(x0, y0+1)*(1-fx)+at(x0+1, y0+1)*fx)*fy
		return uint8(min(max(math.Round(c), 0), 255))
	}
	for t := 0; t+2 < len(idx); t += 3 {
		v := [3]uint32{idx[t], idx[t+1], idx[t+2]}
		scenefbx.InternalRasterUVTriangle([3]math3d.Vec2{uvs[v[0]], uvs[v[1]], uvs[v[2]]}, w, h, func(x, y int, bary [3]float32) {
			o, mo := y*w+x, y*w+w-1-x
			if x >= w/2 || set[o] {
				return
			}
			var q [3]float64
			for k := range 3 {
				q = scenecore1.Add3(q, scenesculpt.Scale3(pos[v[k]], float64(bary[k])))
			}
			ti, _ := bvh.Closest(q, nil)
			if ti < 0 {
				return
			}
			tr := tris[ti]
			_, bu, bv := scenecore4.ClosestPointOnTri(q, tr[0], tr[1], tr[2])
			f := faces[src[ti][0]]
			ft := src[ti][1]
			var uv math3d.Vec2
			for k, b := range [3]float64{1 - bu - bv, bu, bv} {
				uv = uv.Add(f.Uvs[f.Idx[ft+k]].Scale(float32(b)))
			}
			mp.Pix[o], mp.Pix[mo] = sample(uv.X, uv.Y), sample(1-uv.X, uv.Y)
			set[o], set[mo] = true, true
		})
	}
	scenefbx.GrowFaceShadow(mp, set)
	return mp
}
