package cli

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// spriteFit is the framing kiln sprite -fit chose: one scale for every cell, and the pixel of the cell, from its top-left corner, that the ground anchor lands on in every direction and frame.
type spriteFit struct {
	pxPerMetre float64
	ax, ay     int
}

// fitSprite measures the posed vertices of target (every visible drawable when empty) in each of the framesPerDir frames of clip (the current pose when clip is nil) along the screen axes of each direction's orthographic camera, and returns the largest scale at which all of them fit inside a w x h cell less margin pixels on every side with the ground anchor at the same whole pixel in every cell. ok is false when the subject has no width and no height on screen or the margin leaves no room. It leaves the scene at clip's start pose.
func fitSprite(b *scenemodel.Built, target string, clip *anim.Clip, framesPerDir int, cams []*scene3d.Camera, anchor math3d.Vec3, w, h, margin int) (spriteFit, bool, error) {
	type axes struct{ right, up math3d.Vec3 }
	dirs := make([]axes, len(cams))
	for i, c := range cams {
		dirs[i] = axes{c.Right(), c.Up()}
	}
	// left, right, top and bottom are the farthest any vertex reaches from the anchor on screen, in metres, over every direction and frame.
	var left, right, top, bottom float64
	visit := func(p math3d.Vec3) {
		d := p.Sub(anchor)
		for _, ax := range dirs {
			u, v := float64(d.Dot(ax.right)), float64(d.Dot(ax.up))
			left, right = max(left, -u), max(right, u)
			top, bottom = max(top, v), max(bottom, -v)
		}
	}
	for f := 1; f <= framesPerDir; f++ {
		if clip != nil {
			clip.Pose(clip.Time(f))
		}
		if err := scene.VisitPositions(b, target, visit); err != nil {
			return spriteFit{}, false, err
		}
	}
	if clip != nil {
		clip.Reset()
	}
	availW, availH := float64(w-2*margin), float64(h-2*margin)
	spanX, spanY := left+right, top+bottom
	if availW <= 0 || availH <= 0 || (spanX <= 0 && spanY <= 0) {
		return spriteFit{}, false, nil
	}
	s := math.Inf(1)
	if spanX > 0 {
		s = availW / spanX
	}
	if spanY > 0 {
		s = min(s, availH/spanY)
	}
	// Centre the subject's box in the room the margin leaves, put the anchor on a whole pixel next to that, and shrink the scale just enough that nothing crosses the margin from there.
	ax, sx := snapAnchor(float64(margin)+left*s+(availW-spanX*s)/2, margin, w, left, right)
	ay, sy := snapAnchor(float64(margin)+top*s+(availH-spanY*s)/2, margin, h, top, bottom)
	s = min(s, sx, sy)
	if !(s > 0) || math.IsInf(s, 0) {
		return spriteFit{}, false, nil
	}
	return spriteFit{pxPerMetre: s, ax: ax, ay: ay}, true, nil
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

// place returns cam moved so that it draws the fit's scale with the anchor at the fit's pixel of a w x h cell.
func (fit spriteFit) place(cam *scene3d.Camera, anchor math3d.Vec3, w, h int) *scene3d.Camera {
	return scene.PlaceOrthoCamera(cam, anchor, fit.pxPerMetre, w, h, float64(fit.ax), float64(fit.ay))
}
