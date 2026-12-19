package sceneclothedit2

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Frames reports every frame in file order with its world transform, pose applied.
func (f *SculptField) Frames() []scenesculpt.SculptFrameInfo {
	out := make([]scenesculpt.SculptFrameInfo, len(f.frames))
	for i, fr := range f.frames {
		out[i].Name = fr.Name
		if fr.Parent >= 0 {
			out[i].Parent = f.frames[fr.Parent].Name
		}
		w := &fr.World
		r := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		if w.Rotated {
			r = w.R
		}
		s := 1.0
		var t [3]float64
		if w.Geom {
			s, t = w.S, w.Point([3]float64{})
		}
		for c := range 3 {
			for row := range 3 {
				out[i].World[c*4+row] = s * r[row][c]
			}
			out[i].World[12+c] = t[c]
		}
		out[i].World[15] = 1
	}
	return out
}
