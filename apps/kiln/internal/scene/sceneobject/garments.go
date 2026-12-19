package sceneobject

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// replacedClothing marks, by part and triangle, the generated model's clothing and leftover skin the outfit replaces: all of it, or with keep, the clothing within generatedReach of a library piece. Hair centred below strayBelow and within strayReach of a piece goes too: it is clothing the generated model's segmentation took for hair, ribbons and shards lying on the blouse. It returns how many clothing triangles it kept.
func replacedClothing(parts []sceneassembly.MvPart, replaced [][]bool, pieces []garment.Piece, keep bool, strayBelow float64) int {
	var near *scenecore7.SurfaceBVH
	if tris := scenegarments.OutfitTris(pieces, false); len(tris) > 0 {
		near = scenecore8.NewSurfaceBVH(tris)
	}
	kept := 0
	for pi, mp := range parts {
		if mp.Kind == "hair" && near != nil {
			var out []bool
			any := false
			sceneassembly.ForTris(mp, func(a, b, c int) {
				var p [3]float64
				for _, v := range [3]int{a, b, c} {
					for i := range p {
						p[i] += mp.World[v][i] / 3
					}
				}
				hit := p[1] < strayBelow
				if hit {
					_, d := near.Closest(p, nil)
					hit = d < scenegarments.StrayReach
				}
				any = any || hit
				out = append(out, hit)
			})
			if any {
				replaced[pi] = out
			}
			continue
		}
		if mp.Kind != "cloth" && mp.Kind != "skin" {
			continue
		}
		var out []bool
		sceneassembly.ForTris(mp, func(a, b, c int) {
			hit := true
			if mp.Kind == "cloth" && keep {
				hit = false
				if near != nil {
					for _, v := range [3]int{a, b, c} {
						if _, d := near.Closest(mp.World[v], nil); d < scenegarments.GeneratedReach {
							hit = true
							break
						}
					}
				}
				if !hit {
					kept++
				}
			}
			out = append(out, hit)
		})
		replaced[pi] = out
	}
	return kept
}
