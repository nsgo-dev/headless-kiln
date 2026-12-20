package mediastoreart

import (
	"math"
)

// DefaultMaxPixels bounds one key art render: a 4K frame.
const DefaultMaxPixels = 3840 * 2160

// Plan is one key art render: its camera view and aspect, its size, and the diameter in pixels of the subject's bounding sphere the camera frames, centred.
type Plan struct {
	View     int     `json:"view,omitempty"`
	Aspect   Aspect  `json:"aspect"`
	W        int     `json:"width"`
	H        int     `json:"height"`
	Diameter float64 `json:"diameter"`
}

// Key is the key art p renders.
func (p Plan) Key() ArtKey { return ArtKey{View: p.View, Aspect: p.Aspect} }

// ArtKey names one key art render: a camera view and an aspect.
type ArtKey struct {
	View   int
	Aspect Aspect
}

// PlanRenders sizes one render per view and aspect the specs use, by view and then in Aspects order, so every asset of that aspect can be cut from it with the subject filling its box: the subject is drawn as large as the largest box needs, times scale, and the frame reaches as far as the asset whose box leaves most room around the subject. A render over maxPixels shrinks, so assets upscale it.
func PlanRenders(specs []Spec, scale float64, maxPixels int) []Plan {
	var plans []Plan
	for view := range Views(specs) {
		for _, asp := range Aspects {
			if p, ok := planRender(specs, view, asp, scale, maxPixels); ok {
				plans = append(plans, p)
			}
		}
	}
	return plans
}

func planRender(specs []Spec, view int, asp Aspect, scale float64, maxPixels int) (Plan, bool) {
	var hw, hh, need float64
	for _, sp := range specs {
		if sp.Aspect != asp || sp.View != view {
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
		return Plan{}, false
	}
	d := max(need*scale, 8)
	w, h := 2*hw*d, 2*hh*d
	if maxPixels > 0 && w*h > float64(maxPixels) {
		k := math.Sqrt(float64(maxPixels) / (w * h))
		d, w, h = d*k, w*k, h*k
	}
	return Plan{View: view, Aspect: asp, W: max(1, int(math.Ceil(w))), H: max(1, int(math.Ceil(h))), Diameter: d}, true
}
