package sceneobject

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// clothReference is the generated model's clothing in world space, which garment.Reference answers ray queries on: its triangles and each one's base colour.
type clothReference struct {
	bvh   *scenecore7.SurfaceBVH
	color [][3]float64
}

// newClothReference gathers the parts kiln mesh -toon calls cloth, and the skin the body does not replace, which lies on the clothing, such as a peach brooch taken for skin; replaced marks the skin's triangles by part. It is nil when there is no clothing.
func newClothReference(parts []sceneassembly.MvPart, replaced [][]bool) *clothReference {
	var tris [][3][3]float64
	var cols [][3]float64
	for pi, mp := range parts {
		if mp.Kind != "cloth" && mp.Kind != "skin" {
			continue
		}
		t := -1
		sceneassembly.ForTris(mp, func(a, b, c int) {
			t++
			if mp.Kind == "skin" && (replaced[pi] == nil || replaced[pi][t]) {
				return
			}
			tris = append(tris, [3][3]float64{mp.World[a], mp.World[b], mp.World[c]})
			col, ok := sceneassembly.TexelAt(mp, a, b, c)
			if !ok {
				bc := mp.D.Parts[mp.Pi].Material.BaseColor
				col = [3]float64{scenecore1.InternalLinearToSRGB(float64(bc.X)), scenecore1.InternalLinearToSRGB(float64(bc.Y)), scenecore1.InternalLinearToSRGB(float64(bc.Z))}
			}
			cols = append(cols, col)
		})
	}
	if len(cols) == 0 {
		return nil
	}
	return &clothReference{bvh: scenecore8.NewSurfaceBVH(tris), color: cols}
}

// Hits implements garment.Reference.
func (r *clothReference) Hits(o, d garment.V3, maxT float64) []garment.Hit {
	var out []garment.Hit
	r.bvh.Walk(o, d, 0, maxT, func(ti int32) bool {
		t := &r.bvh.Tris[ti]
		if s, ok := scenecore6.RayTri(o, d, t); ok && s > 0 && s <= maxT {
			n := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
			if l := scenecore4.Vec3Len(n); l > 0 {
				n = scenesculpt.Scale3(n, 1/l)
			}
			out = append(out, garment.Hit{T: s, N: n, Color: r.color[ti]})
		}
		return true
	})
	slices.SortFunc(out, func(a, b garment.Hit) int {
		if a.T < b.T {
			return -1
		}
		if a.T > b.T {
			return 1
		}
		return 0
	})
	return out
}
