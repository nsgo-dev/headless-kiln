package mediastoreart

import (
	"math"
)

// DefaultMaxPixels bounds one key art render: a 4K frame.
const DefaultMaxPixels = 3840 * 2160

// Plan is one key art render: its size, and the diameter in pixels of the subject's bounding sphere the camera frames, centred.
type Plan struct {
	Aspect   Aspect  `json:"aspect"`
	W        int     `json:"width"`
	H        int     `json:"height"`
	Diameter float64 `json:"diameter"`
}

// PlanRenders sizes one render per aspect the specs use, in Aspects order, so every asset of that aspect can be cut from it with the subject filling its box: the subject is drawn as large as the largest box needs, times scale, and the frame reaches as far as the asset whose box leaves most room around the subject. A render over maxPixels shrinks, so assets upscale it.
func PlanRenders(specs []Spec, scale float64, maxPixels int) []Plan {
	var plans []Plan
	for _, asp := range Aspects {
		var hw, hh, need float64
		for _, sp := range specs {
			if sp.Aspect != asp {
				continue
			}
			box := sp.Subject.Px(sp.W, sp.H)
			m := float64(min(box.Dx(), box.Dy()))
			if m <= 0 {
				continue
			}
			cx := float64(box.Min.X+box.Max.X) / 2
			cy := float64(box.Min.Y+box.Max.Y) / 2
			hw = max(hw, max(cx, float64(sp.W)-cx)/m)
			hh = max(hh, max(cy, float64(sp.H)-cy)/m)
			need = max(need, m)
		}
		if need == 0 {
			continue
		}
		d := max(need*scale, 8)
		w, h := 2*hw*d, 2*hh*d
		if maxPixels > 0 && w*h > float64(maxPixels) {
			k := math.Sqrt(float64(maxPixels) / (w * h))
			d, w, h = d*k, w*k, h*k
		}
		plans = append(plans, Plan{Aspect: asp, W: max(1, int(math.Ceil(w))), H: max(1, int(math.Ceil(h))), Diameter: d})
	}
	return plans
}
