package scenecore6

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// FitCamera is cam moved, without turning it, so that the points visit yields fill the frame: they lie centred across the view and their longer side, measured against the frame's, takes 1/margin of it. A perspective camera also moves along its view direction and an orthographic one changes its height. Unlike PerspectiveFramingCamera, which fits the sphere around the bounds and leaves a flat or tall model small, it fits what the camera sees. It returns cam itself when visit yields no point.
func FitCamera(cam *scene3d.Camera, aspect, margin float32, visit func(fn func(math3d.Vec3))) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	right, up, back := cam.Right(), cam.Up(), cam.Forward().Scale(-1)
	perspective := cam.Projection.Kind == scene3d.ProjectionPerspective
	// The tangents of the half angles that hold the points, narrower than the frame's by the margin. An orthographic camera is one whose sides are parallel.
	var tanV, tanH float64
	if perspective {
		tanV = math.Tan(float64(cam.Projection.FOVY)*0.5) / float64(margin)
		tanH = tanV * float64(aspect)
	}
	inf := math.Inf(1)
	maxR, maxL, maxT, maxB, minZ, maxZ := -inf, -inf, -inf, -inf, inf, -inf
	visit(func(p math3d.Vec3) {
		p = p.Sub(cam.Pos)
		x, y, z := float64(p.Dot(right)), float64(p.Dot(up)), float64(p.Dot(back))
		// Each side of the frame is a plane; the point farthest beyond it says where it has to stand.
		maxR, maxL = max(maxR, x+tanH*z), max(maxL, -x+tanH*z)
		maxT, maxB = max(maxT, y+tanV*z), max(maxB, -y+tanV*z)
		minZ, maxZ = min(minZ, z), max(maxZ, z)
	})
	if minZ > maxZ {
		return cam
	}
	out := *cam
	out.Projection.Aspect = aspect
	dx, dy := (maxR-maxL)/2, (maxT-maxB)/2
	depth := maxZ - minZ
	var dz float64
	if perspective {
		dz = max((maxR+maxL)/(2*tanH), (maxT+maxB)/(2*tanV), maxZ+scenecore4.MinFrameRadius)
		out.Projection.Near = scenecore4.NearPlane(float32(max(dz-maxZ, dz*0.05)))
		out.Projection.Far = float32((dz-minZ)*2 + 20)
	} else {
		height := max(maxT+maxB, (maxR+maxL)/float64(aspect), 2*scenecore4.MinFrameRadius)
		out.Projection.OrthoHeight = float32(height * float64(margin))
		// Stand clear of the nearest point.
		dz = maxZ + depth*0.5 + 1
		out.Projection.Near, out.Projection.Far = 0.05, float32(depth*2+20)
	}
	if perspective {
		// That centres the points between the planes, which leaves a shape much nearer at one end off the middle along its shorter side: slide until its picture is centred.
		for range 3 {
			lx, hx, ly, hy := [2]float64{inf, 1}, [2]float64{-inf, 1}, [2]float64{inf, 1}, [2]float64{-inf, 1}
			visit(func(p math3d.Vec3) {
				p = p.Sub(cam.Pos)
				far := dz - float64(p.Dot(back))
				x, y := (float64(p.Dot(right))-dx)/far, (float64(p.Dot(up))-dy)/far
				if x < lx[0] {
					lx = [2]float64{x, far}
				}
				if x > hx[0] {
					hx = [2]float64{x, far}
				}
				if y < ly[0] {
					ly = [2]float64{y, far}
				}
				if y > hy[0] {
					hy = [2]float64{y, far}
				}
			})
			slide := func(lo, hi [2]float64) float64 {
				if hi[0] < lo[0] {
					return 0
				}
				return (lo[0] + hi[0]) / (1/lo[1] + 1/hi[1])
			}
			dx += slide(lx, hx)
			dy += slide(ly, hy)
		}
	}
	out.Pos = cam.Pos.Add(right.Scale(float32(dx))).Add(up.Scale(float32(dy))).Add(back.Scale(float32(dz)))
	return &out
}
