package authorcore

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func BlendSkinWeights(skin *scenemodel.PartSkin, src []uint32) ([4]uint16, math3d.Vec4) {
	type jw struct {
		joint  uint16
		weight float64
	}
	acc := make(map[uint16]float64, 8)
	for _, idx := range src {
		js := skin.Joints[idx]
		ws := [4]float32{skin.Weights[idx].X, skin.Weights[idx].Y, skin.Weights[idx].Z, skin.Weights[idx].W}
		for k := range 4 {
			if ws[k] > 0 {
				acc[js[k]] += float64(ws[k])
			}
		}
	}
	if len(acc) == 0 {
		return skin.Joints[src[0]], skin.Weights[src[0]]
	}
	items := make([]jw, 0, len(acc))
	for j, w := range acc {
		items = append(items, jw{joint: j, weight: w})
	}
	slices.SortFunc(items, func(a, b jw) int {
		if a.weight != b.weight {
			if a.weight > b.weight {
				return -1
			}
			return 1
		}
		if a.joint < b.joint {
			return -1
		}
		if a.joint > b.joint {
			return 1
		}
		return 0
	})
	if len(items) > 4 {
		items = items[:4]
	}
	var sum float64
	for _, it := range items {
		sum += it.weight
	}
	var outJ [4]uint16
	var outW [4]float32
	if sum > 0 {
		for i, it := range items {
			outJ[i] = it.joint
			outW[i] = float32(it.weight / sum)
		}
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}
