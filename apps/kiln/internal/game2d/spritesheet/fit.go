package spritesheet

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fitPlace is where -fit puts a subject: one scale for every cell, and the pixel of the cell, from its top-left corner, that the ground anchor lands on in every direction and frame.
type fitPlace struct {
	pxPerMetre float64
	ax, ay     int
}

// extents are the farthest any posed vertex of a subject reaches from its ground anchor on screen, in metres, over every direction and frame: to the left, right, top and bottom.
type extents struct{ left, right, top, bottom float64 }

// measure adds to e the posed vertices of target (every visible drawable when empty) at the current pose along the screen axes of each direction's orthographic camera.
func (e *extents) measure(b *scenemodel.Built, target string, cams []*scene3d.Camera, anchor math3d.Vec3) error {
	type axes struct{ right, up math3d.Vec3 }
	dirs := make([]axes, len(cams))
	for i, c := range cams {
		dirs[i] = axes{c.Right(), c.Up()}
	}
	return scenecore7.VisitPositions(b, target, func(p math3d.Vec3) {
		d := p.Sub(anchor)
		for _, ax := range dirs {
			u, v := float64(d.Dot(ax.right)), float64(d.Dot(ax.up))
			e.left, e.right = max(e.left, -u), max(e.right, u)
			e.top, e.bottom = max(e.top, v), max(e.bottom, -v)
		}
	})
}

// scale returns the largest scale at which the extents fit a w x h cell less margin pixels on every side, before the anchor is snapped to a whole pixel; ok is false when the subject has no width and no height on screen or the margin leaves no room.
func (e extents) scale(w, h, margin int) (float64, bool) {
	availW, availH := float64(w-2*margin), float64(h-2*margin)
	spanX, spanY := e.left+e.right, e.top+e.bottom
	if availW <= 0 || availH <= 0 || (spanX <= 0 && spanY <= 0) {
		return 0, false
	}
	s := math.Inf(1)
	if spanX > 0 {
		s = availW / spanX
	}
	if spanY > 0 {
		s = min(s, availH/spanY)
	}
	return s, s > 0 && !math.IsInf(s, 0)
}

// place centres the extents, drawn at scale s, in the room the margin leaves, puts the anchor on a whole pixel next to that, and returns that place with the largest scale at which nothing crosses the margin from there (which may be below s).
func (e extents) place(s float64, w, h, margin int) (fitPlace, float64) {
	availW, availH := float64(w-2*margin), float64(h-2*margin)
	spanX, spanY := e.left+e.right, e.top+e.bottom
	ax, sx := snapAnchor(float64(margin)+e.left*s+(availW-spanX*s)/2, margin, w, e.left, e.right)
	ay, sy := snapAnchor(float64(margin)+e.top*s+(availH-spanY*s)/2, margin, h, e.top, e.bottom)
	return fitPlace{pxPerMetre: s, ax: ax, ay: ay}, min(sx, sy)
}

// fit returns the largest scale at which the extents fit a w x h cell less margin pixels on every side with the anchor at a whole pixel, and that place. ok is false as for scale.
func (e extents) fit(w, h, margin int) (fitPlace, bool) {
	s, ok := e.scale(w, h, margin)
	if !ok {
		return fitPlace{}, false
	}
	p, most := e.place(s, w, h, margin)
	p.pxPerMetre = min(s, most)
	if !(p.pxPerMetre > 0) || math.IsInf(p.pxPerMetre, 0) {
		return fitPlace{}, false
	}
	return p, true
}

// snapAnchor returns the whole pixel, of the two around ideal, at which extents of before and after metres on either side of the anchor fit at the larger scale between margin and size - margin, with that scale (+Inf when both extents are zero).
func snapAnchor(ideal float64, margin, size int, before, after float64) (int, float64) {
	scale := func(p float64) float64 {
		s := math.Inf(1)
		if before > 0 {
			s = min(s, max(0, p-float64(margin))/before)
		}
		if after > 0 {
			s = min(s, max(0, float64(size-margin)-p)/after)
		}
		return s
	}
	lo, hi := math.Floor(ideal), math.Ceil(ideal)
	if scale(hi) > scale(lo) {
		return int(hi), scale(hi)
	}
	return int(lo), scale(lo)
}

// camera returns cam moved so that it draws the place's scale with the anchor at its pixel of a w x h cell.
func (p fitPlace) camera(cam *scene3d.Camera, anchor math3d.Vec3, w, h int) *scene3d.Camera {
	return scenecore4.PlaceOrthoCamera(cam, anchor, p.pxPerMetre, w, h, float64(p.ax), float64(p.ay))
}
