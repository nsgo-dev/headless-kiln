package scenescatter

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// fullTurn is the largest rotation in radians a scene plausibly means; a larger value was most likely written in degrees.
const FullTurn = 2*math.Pi + 0.01

// touchGap is how far apart, in metres along some axis, two CSG parts' bounds must be before csg-disjoint-union calls them separate.
const touchGap = 1e-4

func ShadowLightLimit(kind sceneformat.LightKind) int {
	if kind == sceneformat.LightSpot {
		return render3d.MaxShadowedSpotLights
	}
	return 1
}

// blend3D reports whether scenemodel draws a material blend mode as itself in 3D: it draws lighter, multiply and screen, and every other mode as alpha blending (resource.Material.Blend).
func Blend3D(mode string) bool {
	switch mode {
	case "", "sourceOver", "lighter", "multiply", "screen":
		return true
	}
	return false
}

// has3DPayload reports whether o draws, lights or looks at a 3D scene.
func Has3DPayload(o *sceneformat.ObjectDoc) bool {
	return o.Mesh != "" || o.Model != "" || o.CSG != nil || o.Light != nil || o.Camera != nil || o.GridMap != "" || o.Terrain != ""
}

// subtreeIs3D reports whether o or any of its descendants has a 3D payload, so o is a 3D object or a 3D pivot.
func SubtreeIs3D(o *sceneformat.ObjectDoc) bool {
	if Has3DPayload(o) {
		return true
	}
	for i := range o.Children {
		if SubtreeIs3D(&o.Children[i]) {
			return true
		}
	}
	return false
}

// isCombiner reports whether o is a CSG combiner: a csg block with no shape.
func IsCombiner(o *sceneformat.ObjectDoc) bool {
	return o != nil && o.CSG != nil && o.CSG.Shape == ""
}

// csgBounds returns the local bounds of the CSG node o before its own transform, following world3d/csg's shape conventions (centred on the origin, round shapes about Y, depth polygons centred on Z, spins about Y). It reports false for shapes whose bounds it cannot tell without building them.
func CsgBounds(o *sceneformat.ObjectDoc) (math3d.AABB, bool) {
	c := o.CSG
	box := func(x, y, z float32) (math3d.AABB, bool) {
		return math3d.AABB{Min: math3d.Vec3{X: -x, Y: -y, Z: -z}, Max: math3d.Vec3{X: x, Y: y, Z: z}}, true
	}
	switch c.Shape {
	case "":
		out := math3d.AABBEmpty()
		any := false
		for i := range o.Children {
			ch := &o.Children[i]
			if ch.CSG == nil {
				continue
			}
			b, ok := CsgBounds(ch)
			if !ok {
				return math3d.AABB{}, false
			}
			out = out.Union(b.Transform(sceneformat.ObjectLocalTransform3D(ch).ToMat4()))
			any = true
		}
		return out, any
	case "box", "plane":
		return box(c.Size[0]/2, c.Size[1]/2, c.Size[2]/2)
	case "sphere":
		return box(c.Radius, c.Radius, c.Radius)
	case "cylinder", "cone":
		r := max(c.Radius, c.TopRadius) // a frustum's widest ring
		return box(r, c.Height/2, r)
	case "capsule":
		return box(c.Radius, max(c.Height/2, c.Radius), c.Radius)
	case "torus":
		return box(c.Radius+c.TubeRadius, c.TubeRadius, c.Radius+c.TubeRadius)
	case "polygon":
		if len(c.Points) == 0 {
			return math3d.AABB{}, false
		}
		minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
		maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
		for _, p := range c.Points {
			minX, maxX = min(minX, p[0]), max(maxX, p[0])
			minY, maxY = min(minY, p[1]), max(maxY, p[1])
		}
		switch c.Mode {
		case "", "depth":
			return math3d.AABB{Min: math3d.Vec3{X: minX, Y: minY, Z: -c.Depth / 2}, Max: math3d.Vec3{X: maxX, Y: maxY, Z: c.Depth / 2}}, true
		case "spin":
			r := max(maxX, -minX)
			return math3d.AABB{Min: math3d.Vec3{X: -r, Y: minY, Z: -r}, Max: math3d.Vec3{X: r, Y: maxY, Z: r}}, true
		}
	}
	return math3d.AABB{}, false
}

// apart reports whether a and b are separated by more than touchGap along some axis.
func Apart(a, b math3d.AABB) bool {
	return a.Min.X-b.Max.X > touchGap || b.Min.X-a.Max.X > touchGap ||
		a.Min.Y-b.Max.Y > touchGap || b.Min.Y-a.Max.Y > touchGap ||
		a.Min.Z-b.Max.Z > touchGap || b.Min.Z-a.Max.Z > touchGap
}

// signedArea is the shoelace area of the polygon pts, positive when they run counter-clockwise.
func SignedArea(pts [][2]float32) float64 {
	var a float64
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		a += float64(p[0])*float64(q[1]) - float64(q[0])*float64(p[1])
	}
	return a / 2
}

// num formats v rounded to 4 decimals, without trailing zeros.
func Num(v float64) string {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		r = 0 // drop the sign of -0
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}
