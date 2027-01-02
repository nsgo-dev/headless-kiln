package renderlookdev

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// A ray parallel to a slab of a box and starting exactly on that face lies in the slab for every t, so the shadow catcher's box test must not reject it, and one beside the slab must still miss.
func TestShadowCatcherRayAABBOnAParallelFace(t *testing.T) {
	negZero := float32(math.Copysign(0, -1))
	lo, hi := math3d.Vec3{X: 1}, math3d.Vec3{X: 2, Y: 1, Z: 1}
	cases := []struct {
		name string
		o, d math3d.Vec3
		want bool
	}{
		{"on the high face", math3d.Vec3{Y: 1, Z: 0.5}, math3d.Vec3{X: 1}, true},
		{"on the low face, negative zero", math3d.Vec3{Z: 0.5}, math3d.Vec3{X: 1, Y: negZero}, true},
		{"beside the slab", math3d.Vec3{Y: 1.5, Z: 0.5}, math3d.Vec3{X: 1}, false},
	}
	for _, c := range cases {
		if got := rayHitsAABB(c.o, safeInvDir(c.d), lo, hi, 10); got != c.want {
			t.Errorf("%s: rayHitsAABB = %v, want %v", c.name, got, c.want)
		}
	}
}

// The shadow catcher's BVH finds a triangle whose edge lies on the face of its box that the ray starts on and runs parallel to.
func TestShadowCatcherBVHRayOnAParallelFace(t *testing.T) {
	v0, v1, v2 := math3d.Vec3{X: 1, Y: 1, Z: -1}, math3d.Vec3{X: 1, Y: 1, Z: 1}, math3d.Vec3{X: 1}
	tri := scTri{v0: v0, e1: v1.Sub(v0), e2: v2.Sub(v0), min: math3d.Vec3{X: 1, Z: -1}, max: math3d.Vec3{X: 1, Y: 1, Z: 1}, cx: 1, cy: 0.5}
	b := buildSCBVH([]scTri{tri})
	o, d := math3d.Vec3{Y: 1, Z: 0.5}, math3d.Vec3{X: 1}
	if got := lightAlong(b, o, d); got != 0 {
		t.Errorf("an opaque triangle let %v of the light through", got)
	}
	tri.pass = 0.75
	b = buildSCBVH([]scTri{tri})
	if got := lightAlong(b, o, d); got != 0.75 {
		t.Errorf("a clear triangle let %v of the light through, want 0.75", got)
	}
	if got := lightAlong(b, o, math3d.Vec3{X: -1}); got != 1 {
		t.Errorf("a triangle behind the ray let %v of the light through, want all", got)
	}
}
