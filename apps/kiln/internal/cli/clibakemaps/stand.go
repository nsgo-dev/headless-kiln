package clibakemaps

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// StandsOnGround reports whether asm agrees better with the views when it is lifted or lowered from bottom, its lowest height in metres, to stand at y = 0. A CAD part is often modelled about its own centre, while a reference is measured from the ground its subject stands on.
func StandsOnGround(asm *cadcompile.CompiledAssembly, bottom float64, views []ReferenceView) bool {
	if math.Abs(bottom) < 1e-6 || len(views) == 0 {
		return false
	}
	score := func(views []ReferenceView) (sum float64) {
		for _, rv := range views {
			cam, err := rv.FullCamera(asm.AABB())
			if err != nil {
				return 0
			}
			w, h := rv.Rect.Dx(), rv.Rect.Dy()
			bits, _, _ := asm.Silhouette(cam, w, h)
			sum += mediacore.CompareMasks(mediacore.Mask{W: w, H: h, Bits: bits}, rv.Mask, 0).IoU
		}
		return sum
	}
	// Views from above and below say nothing about the height, and rounding alone must not decide.
	return score(LowerViews(views, bottom)) > score(views)+1e-3
}

// LowerViews returns views whose ground, y = 0, is at height y of the model.
func LowerViews(views []ReferenceView, y float64) []ReferenceView {
	out := slices.Clone(views)
	for i := range out {
		if c := out[i].Spec.Camera; c != nil {
			cc := *c
			cc.Position = slices.Clone(c.Position)
			if len(cc.Position) == 3 {
				cc.Position[1] += y
			}
			out[i].Spec.Camera = &cc
			continue
		}
		p := out[i].Spec.Anchor.AnchorPoint()
		out[i].Spec.Anchor.Point = []float64{float64(p.X), float64(p.Y) + y, float64(p.Z)}
	}
	return out
}
