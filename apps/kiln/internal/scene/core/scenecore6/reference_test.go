package scenecore6

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestReferenceCameraAnchor holds the anchor point to the anchor pixel in every orthographic view, and the image axes to the documented table.
func TestReferenceCameraAnchor(t *testing.T) {
	axes := map[string][2]math3d.Vec3{
		scenecore4.ViewFront:  {{X: 1}, {Y: 1}},
		scenecore4.ViewBack:   {{X: -1}, {Y: 1}},
		scenecore4.ViewRight:  {{Z: -1}, {Y: 1}},
		scenecore4.ViewLeft:   {{Z: 1}, {Y: 1}},
		scenecore4.ViewTop:    {{X: 1}, {Z: -1}},
		scenecore4.ViewBottom: {{X: 1}, {Z: 1}},
	}
	bounds := math3d.AABB{Min: math3d.Vec3{X: -1, Y: -0.5, Z: -2}, Max: math3d.Vec3{X: 2, Y: 3, Z: 1}}
	point := math3d.Vec3{X: 0.3, Y: 0.7, Z: -0.4}
	anchor := [2]float64{123.25, 40.5}
	const w, h, mpp = 300, 200, 0.0125
	for _, v := range []string{scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom} {
		cam, err := ReferenceCamera(v, w, h, mpp, anchor, point, bounds)
		if err != nil {
			t.Fatal(err)
		}
		want := axes[v]
		if cam.Right().Sub(want[0]).Len() > 1e-6 || cam.Up().Sub(want[1]).Len() > 1e-6 {
			t.Errorf("%s: right %v up %v, want %v %v", v, cam.Right(), cam.Up(), want[0], want[1])
		}
		s, _, vis := cam.WorldToScreen(point, w, h)
		if !vis || math.Abs(float64(s.X)-anchor[0]) > 1e-3 || math.Abs(float64(s.Y)-anchor[1]) > 1e-3 {
			t.Errorf("%s: point projects to %v (visible %v), want %v", v, s, vis, anchor)
		}
		// One rect pixel is mpp metres: a point mpp*10 along the image's right lands 10 px right of the anchor.
		s2, _, _ := cam.WorldToScreen(point.Add(want[0].Scale(mpp*10)), w, h)
		if math.Abs(float64(s2.X-s.X)-10) > 1e-3 {
			t.Errorf("%s: 10 px step is %v px", v, s2.X-s.X)
		}
		// Every corner of the bounds is between the near and far planes.
		for i := range 8 {
			c := bounds.Min
			if i&1 != 0 {
				c.X = bounds.Max.X
			}
			if i&2 != 0 {
				c.Y = bounds.Max.Y
			}
			if i&4 != 0 {
				c.Z = bounds.Max.Z
			}
			if _, d, _ := cam.WorldToScreen(c, w, h); d < 0 || d > 1 {
				t.Errorf("%s: corner %v has depth %v", v, c, d)
			}
		}
		o, d := scenecore5.OrthoPixelRay(cam, w, h, anchor[0], anchor[1])
		// The ray through the anchor pixel passes through the anchor point.
		pq := scenecore3.Vec3Sub(scenecore3.V64(point), o)
		along := scenecore3.Vec3Dot(pq, d)
		off := scenecore3.Vec3Sub(pq, scenecore3.Vec3Scale(d, along))
		if math.Sqrt(scenecore3.Vec3Dot(off, off)) > 1e-5 {
			t.Errorf("%s: the anchor pixel's ray misses the point by %v", v, math.Sqrt(scenecore3.Vec3Dot(off, off)))
		}
	}
	if _, err := ReferenceCamera(scenecore4.ViewIso, w, h, mpp, anchor, point, bounds); err == nil {
		t.Error("iso reference camera: no error")
	}
}
