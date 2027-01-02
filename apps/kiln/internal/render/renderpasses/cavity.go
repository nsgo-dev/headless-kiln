package renderpasses

import (
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultCavityStrength is the default intensity multiplier for Blender Workbench screen-space cavity shading.
const DefaultCavityStrength = float32(1.0)

// ApplyCavity applies Blender Workbench-style screen-space cavity shading (convex ridge brightening and concave valley darkening) onto dst using an exact float32 G-buffer.
// Background pixels are left untouched.
func ApplyCavity(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, strength float32) {
	if dst == nil || b == nil || cam == nil {
		return
	}
	if strength <= 0 {
		strength = DefaultCavityStrength
	}
	gb := renderShape(b, cam, fullW, fullH, region)
	ApplyCavityFromGBuffer(dst, gb, cam, strength)
}

// seenNormal is the surface normal n as a viewer in the direction toCam sees it. The back of a face is seen with its normal turned round, but at the outline of a smooth shape the interpolated normal leans just past the outline while the face still faces the viewer: turning it round there would make the rim of a ball a hollow, and dot its outline with dark pixels, so it is only laid square to the view.
func seenNormal(n, toCam math3d.Vec3) math3d.Vec3 {
	// The cosine of 114 degrees: a shape of a dozen sides leans up to 15 degrees past its outline.
	const back = -0.4
	toCam = toCam.Norm()
	c := n.Dot(toCam)
	switch {
	case c >= 0:
		return n
	case c < back*n.Len():
		return n.Scale(-1)
	}
	return n.Sub(toCam.Scale(c)).Norm()
}

// ApplyCavityFromGBuffer computes screen-space curvature ridges and local concave valleys from gb and modulates dst in place.
func ApplyCavityFromGBuffer(dst image.Image, gb *GBuffer, cam *scene3d.Camera, strength float32) {
	if dst == nil || gb == nil || cam == nil || gb.W <= 0 || gb.H <= 0 {
		return
	}
	if strength <= 0 {
		strength = DefaultCavityStrength
	}
	w, h := gb.W, gb.H
	nPix := w * h

	camRight := cam.Right().Norm()
	camUp := cam.Up().Norm()
	camBack := unit(cam.Forward().Scale(-1))

	// Precompute view-space normals facing the camera.
	viewNorm := make([]math3d.Vec3, nPix)
	eachRange(nPix, 16*w, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if !gb.Hit[i] {
				continue
			}
			n := seenNormal(gb.Normal[i], cam.Pos.Sub(gb.Pos[i]))
			vn := math3d.Vec3{
				X: n.Dot(camRight),
				Y: n.Dot(camUp),
				Z: n.Dot(camBack),
			}
			if lenSq(vn) > 1e-12 {
				vn = unit(vn)
			}
			viewNorm[i] = vn
		}
	})

	// Derive a small local world-space valley radius from scene depth scale.
	var minZ, maxZ float32 = float32(math.Inf(1)), 0
	for i := range nPix {
		if !gb.Hit[i] {
			continue
		}
		if gb.ViewZ[i] < minZ {
			minZ = gb.ViewZ[i]
		}
		if gb.ViewZ[i] > maxZ {
			maxZ = gb.ViewZ[i]
		}
	}
	if math.IsInf(float64(minZ), 1) {
		return
	}
	sceneSpan := max(float32(0.1), maxZ-minZ)
	valleyRadius := max(float32(0.05), min(float32(1.2), sceneSpan*0.10))

	// 8 deterministic ring taps at 1..3 px for local concave crevice detection.
	const numTaps = 8
	var tapDX = [numTaps]int{1, -1, 0, 0, 2, -2, 2, -2}
	var tapDY = [numTaps]int{0, 0, 1, -1, 2, 2, -2, -2}

	factors := make([]float64, nPix)
	eachRange(h, 16, func(lo, hi int) {
		for y := lo; y < hi; y++ {
			for x := range w {
				idx := y*w + x
				if !gb.Hit[idx] {
					factors[idx] = 1.0
					continue
				}
				vz0 := gb.ViewZ[idx]
				depthThresh := max(float32(0.02), vz0*0.04)
				vn0 := viewNorm[idx]

				// 1. Screen-space curvature from view-normal finite differences (skipping depth discontinuities).
				var dxCurv, dyCurv float64
				if x > 0 && x+1 < w {
					li, ri := idx-1, idx+1
					if gb.Hit[li] && gb.Hit[ri] &&
						float32(math.Abs(float64(gb.ViewZ[li]-vz0))) < depthThresh &&
						float32(math.Abs(float64(gb.ViewZ[ri]-vz0))) < depthThresh {
						dxCurv = float64(viewNorm[ri].X - viewNorm[li].X)
					} else if gb.Hit[ri] && float32(math.Abs(float64(gb.ViewZ[ri]-vz0))) < depthThresh {
						dxCurv = float64(viewNorm[ri].X-vn0.X) * 2.0
					} else if gb.Hit[li] && float32(math.Abs(float64(gb.ViewZ[li]-vz0))) < depthThresh {
						dxCurv = float64(vn0.X-viewNorm[li].X) * 2.0
					}
				}
				if y > 0 && y+1 < h {
					ui, di := idx-w, idx+w
					if gb.Hit[ui] && gb.Hit[di] &&
						float32(math.Abs(float64(gb.ViewZ[ui]-vz0))) < depthThresh &&
						float32(math.Abs(float64(gb.ViewZ[di]-vz0))) < depthThresh {
						dyCurv = float64(viewNorm[ui].Y - viewNorm[di].Y)
					} else if gb.Hit[ui] && float32(math.Abs(float64(gb.ViewZ[ui]-vz0))) < depthThresh {
						dyCurv = float64(viewNorm[ui].Y-vn0.Y) * 2.0
					} else if gb.Hit[di] && float32(math.Abs(float64(gb.ViewZ[di]-vz0))) < depthThresh {
						dyCurv = float64(vn0.Y-viewNorm[di].Y) * 2.0
					}
				}
				curv := (dxCurv + dyCurv) * 0.5

				// 2. Local world-space concave valley occlusion.
				p0 := gb.Pos[idx]
				n0 := seenNormal(gb.Normal[idx], cam.Pos.Sub(p0))
				var valley float64
				for t := range numTaps {
					nx, ny := x+tapDX[t], y+tapDY[t]
					if nx < 0 || nx >= w || ny < 0 || ny >= h {
						continue
					}
					nIdx := ny*w + nx
					if !gb.Hit[nIdx] {
						continue
					}
					v := gb.Pos[nIdx].Sub(p0)
					d2 := v.LenSq()
					if d2 < 1e-8 {
						continue
					}
					d := float32(math.Sqrt(float64(d2)))
					if d > valleyRadius {
						continue
					}
					nd := n0.Dot(v.Scale(1/d)) - 0.05
					if nd > 0 {
						falloff := float64(1 - d/valleyRadius)
						valley += float64(nd) * falloff
					}
				}
				valley /= float64(numTaps)

				var ridge, dark float64
				if curv > 0 {
					ridge = math.Min(1.0, curv*1.6)
				} else {
					dark = math.Min(1.0, -curv*1.6)
				}
				dark = math.Min(1.0, dark+valley*2.2)

				f := 1.0 + float64(strength)*(ridge*0.35-dark*0.45)
				if f < 0.30 {
					f = 0.30
				} else if f > 1.60 {
					f = 1.60
				}
				factors[idx] = f
			}
		}
	})

	switch im := dst.(type) {
	case *image.RGBA:
		bnd := im.Bounds()
		mw, mh := min(w, bnd.Dx()), min(h, bnd.Dy())
		for y := range mh {
			for x := range mw {
				idx := y*w + x
				if !gb.Hit[idx] {
					continue
				}
				f := factors[idx]
				off := im.PixOffset(bnd.Min.X+x, bnd.Min.Y+y)
				im.Pix[off+0] = renderlookdev.ClampByte(float64(im.Pix[off+0]) * f)
				im.Pix[off+1] = renderlookdev.ClampByte(float64(im.Pix[off+1]) * f)
				im.Pix[off+2] = renderlookdev.ClampByte(float64(im.Pix[off+2]) * f)
			}
		}
	case *image.RGBA64:
		bnd := im.Bounds()
		mw, mh := min(w, bnd.Dx()), min(h, bnd.Dy())
		for y := range mh {
			for x := range mw {
				idx := y*w + x
				if !gb.Hit[idx] {
					continue
				}
				f := factors[idx]
				off := im.PixOffset(bnd.Min.X+x, bnd.Min.Y+y)
				for c := range 3 {
					val := uint16(im.Pix[off+c*2])<<8 | uint16(im.Pix[off+c*2+1])
					scaled := math.Round(float64(val) * f)
					if scaled < 0 {
						scaled = 0
					} else if scaled > 65535 {
						scaled = 65535
					}
					u := uint16(scaled)
					im.Pix[off+c*2] = uint8(u >> 8)
					im.Pix[off+c*2+1] = uint8(u)
				}
			}
		}
	}
}
