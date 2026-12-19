// Package impostorshader writes the runtime shaders that draw the octahedral impostor atlases kiln billboard -mode octahedral bakes, for Unity, Unreal, Godot and NSGo-style WGSL renderers.
//
// This file is the reference of the frame mapping every generated shader implements: which three atlas frames a view direction blends and with what weights, each frame's camera basis, where a view ray lands in a frame, how a depth texel becomes a height, and how a ray marches through a frame's depth. The templates spell the same steps in each language, and the tests hold this reference to the baker.
package impostorshader

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"math"
)

// Frame is one atlas frame a view blends: its column and row in the octahedral grid and its barycentric weight.
type Frame struct {
	Col, Row int
	Weight   float64
}

// minFacing bounds how close to parallel a view ray may come to a frame's image plane when it is intersected with it, so a frame seen edge-on from a coarse grid shifts its lookup by at most ten radii instead of dividing by zero.
const minFacing = 0.1

// Blend returns the three frames of a grid x grid octahedral atlas (hemisphere or full sphere, as baked) that the unit view direction view, pointing from the impostor's center toward the viewer in Kiln's Y-up bake space, blends, with barycentric weights summing to 1. The grid cell under the view's octahedral coordinates is split along its anti-diagonal and the triangle holding the view gives the frames.
func Blend(view [3]float64, grid int, hemi bool) [3]Frame {
	u, v := mediatexdelight.OctahedralEncode(view, hemi)
	n := float64(grid - 1)
	gx := clamp(u*n, 0, n)
	gy := clamp(v*n, 0, n)
	bx := math.Min(math.Floor(gx), n-1)
	by := math.Min(math.Floor(gy), n-1)
	fx, fy := gx-bx, gy-by
	c, r := int(bx), int(by)
	if fx+fy < 1 {
		return [3]Frame{{c, r, 1 - fx - fy}, {c + 1, r, fx}, {c, r + 1, fy}}
	}
	return [3]Frame{{c + 1, r + 1, fx + fy - 1}, {c + 1, r, 1 - fy}, {c, r + 1, 1 - fx}}
}

// FrameDirection returns the unit direction from the impostor's center toward the camera that baked frame (col, row).
func FrameDirection(col, row, grid int, hemi bool) [3]float64 {
	n := float64(grid - 1)
	return mediatexdelight.OctahedralDecode(float64(col)/n, float64(row)/n, hemi)
}

// FrameBasis returns the right and up axes of the orthographic camera that baked the frame looking along -dir, as the baker's look-at builds them: world up is +Y, or -Z/+Z within 0.995 of the poles.
func FrameBasis(dir [3]float64) (right, up [3]float64) {
	hint := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.995 {
		if dir[1] > 0 {
			hint = [3]float64{0, 0, -1}
		} else {
			hint = [3]float64{0, 0, 1}
		}
	}
	fwd := scale(dir, -1)
	right = normalize(cross(fwd, hint))
	up = cross(right, fwd)
	return right, up
}

// FrameUV returns where the ray p + t*ray (p relative to the impostor's center, ray unit and pointing away from the viewer) crosses the plane height above the center along dir, in the frame's [0, 1]^2 image coordinates with v growing downward, for a frame baked inside a sphere of the given radius.
func FrameUV(dir, p, ray [3]float64, radius, height float64) (u, v float64) {
	right, up := FrameBasis(dir)
	facing := math.Min(dot(ray, dir), -minFacing)
	t := (height - dot(p, dir)) / facing
	x := add(p, scale(ray, t))
	return dot(x, right)/(2*radius) + 0.5, 0.5 - dot(x, up)/(2*radius)
}

// Height returns how far above the impostor's center, along the frame direction, a surface with normalized linear depth d (0 at depthNear, 1 at depthFar from the frame's camera) lies.
func Height(d, depthNear, depthFar float64) float64 {
	return 0.5*(depthNear+depthFar) - (depthNear + d*(depthFar-depthNear))
}

// QuadScale returns how much a camera-facing quad of half-size radius through the center must grow so it covers the sphere's silhouette seen from dist away, capped at 20 for a camera inside or at the sphere.
func QuadScale(radius, dist float64) float64 {
	k := radius / math.Max(dist, 1e-5)
	return 1 / math.Sqrt(math.Max(1-k*k, 0.0025))
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func normalize(a [3]float64) [3]float64 {
	l := math.Sqrt(dot(a, a))
	if l < 1e-12 {
		return a
	}
	return scale(a, 1/l)
}

// Beside is what a march's behind function returns where the ray meets the frame beside its silhouette.
const Beside = -1e4

// March is the depth ray-march every generated shader runs through each blended frame, for a ray whose height above the impostor's center along the frame's direction falls from top to -top: steps even steps, refine halvings of each step that passes behind the frame's surface, and a crossing into the surface more than shell behind it taken as the side of a surface the frame cannot see behind. behind returns how far behind the surface the ray lies at a height, negative in front of it, or Beside. March returns the height of the first hit and state 1; or state 0 when the ray meets no surface, and -1 when it passes behind one without a hit.
func March(top float64, steps, refine int, shell float64, behind func(h float64) float64) (float64, int) {
	step := 2 * top / float64(steps)
	above, wasBehind, state := top, false, 0
	for i := 0; i <= steps; i++ {
		h := top - step*float64(i)
		in := behind(h) >= 0
		if in && !wasBehind {
			lo, hi := above, h
			for range refine {
				mid := 0.5 * (lo + hi)
				if behind(mid) >= 0 {
					hi = mid
				} else {
					lo = mid
				}
			}
			if behind(hi) <= shell {
				return hi, 1
			}
			state = -1
		}
		if !in {
			above = h
		}
		wasBehind = in
	}
	return 0, state
}
