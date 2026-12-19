package scenecore5

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// rayTriSlack is rayTri with the triangle grown by slack in barycentric terms, so a ray through a shared edge or corner meets one of the triangles there despite rounding.
func RayTriSlack(o, d [3]float64, t *[3][3]float64, slack float64) (float64, bool) {
	e1, e2 := scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0])
	p := scenecore3.Cross3(d, e2)
	det := scenecore3.Dot3(e1, p)
	if math.Abs(det) < 1e-18 {
		return 0, false
	}
	inv := 1 / det
	s := scenecore3.Sub3(o, t[0])
	u := scenecore3.Dot3(s, p) * inv
	if u < -slack || u > 1+slack {
		return 0, false
	}
	q := scenecore3.Cross3(s, e1)
	v := scenecore3.Dot3(d, q) * inv
	if v < -slack || u+v > 1+slack {
		return 0, false
	}
	return scenecore3.Dot3(e2, q) * inv, true
}
