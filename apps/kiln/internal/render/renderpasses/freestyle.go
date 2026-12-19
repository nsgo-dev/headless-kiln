package renderpasses

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultFreestyleColor is the default ink colour for -freestyle contour lines (#12141a).
var DefaultFreestyleColor = color.RGBA{R: 18, G: 20, B: 26, A: 255}

// DefaultFreestyleWidth is the default anti-aliased ink line width in pixels.
const DefaultFreestyleWidth = float32(1.5)

// DefaultFreestyleCreaseAngle is the default dihedral crease angle threshold in degrees.
const DefaultFreestyleCreaseAngle = float32(35.0)

// FreestyleOptions configures Blender Freestyle-style edge-detected ink rendering.
type FreestyleOptions struct {
	Color          color.RGBA
	Width          float32
	CreaseAngleDeg float32
	FullW, FullH   int
	Region         image.Rectangle
}

// DrawFreestyle renders Blender Freestyle-style silhouette, object/material boundary, and surface crease ink lines from exact float32 G-buffers and composites them over dst.
func DrawFreestyle(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, opts FreestyleOptions) {
	if dst == nil || b == nil || cam == nil {
		return
	}
	gb := RenderGBuffer(b, cam, opts.FullW, opts.FullH, opts.Region)
	DrawFreestyleFromGBuffer(dst, gb, opts)
}

// DrawFreestyleFromGBuffer detects edges in gb and composites anti-aliased ink lines over dst.
func DrawFreestyleFromGBuffer(dst image.Image, gb *GBuffer, opts FreestyleOptions) {
	if dst == nil || gb == nil || gb.W <= 0 || gb.H <= 0 {
		return
	}
	ink := opts.Color
	if ink.A == 0 {
		ink = DefaultFreestyleColor
	}
	width := opts.Width
	if width <= 0 {
		width = DefaultFreestyleWidth
	}
	creaseDeg := opts.CreaseAngleDeg
	if creaseDeg <= 0 {
		creaseDeg = DefaultFreestyleCreaseAngle
	}
	cosCrease := float32(math.Cos(float64(creaseDeg) * math.Pi / 180.0))

	w, h := gb.W, gb.H
	nPix := w * h
	edge := make([]float32, nPix)

	// 4-connected neighbors for crisp 1px edge seeds (expanded smoothly to Width below).
	dx4 := [4]int{1, -1, 0, 0}
	dy4 := [4]int{0, 0, 1, -1}

	for y := range h {
		for x := range w {
			idx := y*w + x
			if !gb.Hit[idx] {
				continue
			}
			vz := gb.ViewZ[idx]
			pos := gb.Pos[idx]
			norm := gb.Normal[idx]
			oid := gb.ObjID[idx]
			mid := gb.MatID[idx]

			var strength float32
			for k := range 4 {
				nx, ny := x+dx4[k], y+dy4[k]
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				nIdx := ny*w + nx

				// 1. Silhouette against background.
				if !gb.Hit[nIdx] {
					strength = 1.0
					break
				}

				nvz := gb.ViewZ[nIdx]

				// 2. Object or material boundary (draw on the nearer side to keep 1px clean seams).
				if gb.ObjID[nIdx] != oid || gb.MatID[nIdx] != mid {
					if vz < nvz || (vz == nvz && (oid < gb.ObjID[nIdx] || (oid == gb.ObjID[nIdx] && mid < gb.MatID[nIdx]))) {
						strength = 1.0
						break
					}
					continue
				}

				// 3. Internal silhouette / depth discontinuity on the same object.
				// Require both a relative depth jump and out-of-plane separation so grazing flat surfaces do not false-trigger.
				minZ := min(vz, nvz)
				if minZ < 1e-4 {
					minZ = 1e-4
				}
				relDepth := float32(math.Abs(float64(nvz-vz))) / minZ
				if relDepth > 0.08 && vz < nvz {
					planeDist := float32(math.Abs(float64(gb.Pos[nIdx].Sub(pos).Dot(norm))))
					if planeDist > minZ*0.03 {
						s := min(float32(1.0), (relDepth-0.08)/0.12)
						if s > strength {
							strength = s
						}
					}
				}

				// 4. Surface crease (normal dot-product discontinuity).
				nDot := norm.Dot(gb.Normal[nIdx])
				if nDot < cosCrease {
					denom := max(float32(0.15), cosCrease-0.15)
					s := min(float32(1.0), (cosCrease-nDot)/denom)
					if s > strength {
						strength = s
					}
				}
			}
			edge[idx] = strength
		}
	}

	// Anti-aliased line width expansion around detected edge pixels.
	coverage := make([]float32, nPix)
	radius := float64(width) * 0.5
	radInt := int(math.Ceil(radius + 0.5))
	for y := range h {
		for x := range w {
			e := edge[y*w+x]
			if e <= 0 {
				continue
			}
			minY := max(0, y-radInt)
			maxY := min(h-1, y+radInt)
			minX := max(0, x-radInt)
			maxX := min(w-1, x+radInt)
			for ny := minY; ny <= maxY; ny++ {
				dy := float64(ny - y)
				for nx := minX; nx <= maxX; nx++ {
					dx := float64(nx - x)
					dist := math.Hypot(dx, dy)
					cov := radius + 0.5 - dist
					if cov <= 0 {
						continue
					}
					if cov > 1 {
						cov = 1
					}
					a := e * float32(cov)
					nIdx := ny*w + nx
					if a > coverage[nIdx] {
						coverage[nIdx] = a
					}
				}
			}
		}
	}

	inkA := float64(ink.A) / 255.0
	switch im := dst.(type) {
	case *image.RGBA:
		bnd := im.Bounds()
		mw, mh := min(w, bnd.Dx()), min(h, bnd.Dy())
		for y := range mh {
			for x := range mw {
				cov := float64(coverage[y*w+x]) * inkA
				if cov <= 0 {
					continue
				}
				off := im.PixOffset(bnd.Min.X+x, bnd.Min.Y+y)
				inv := 1.0 - cov
				im.Pix[off+0] = renderlookdev.ClampByte(float64(ink.R)*cov + float64(im.Pix[off+0])*inv)
				im.Pix[off+1] = renderlookdev.ClampByte(float64(ink.G)*cov + float64(im.Pix[off+1])*inv)
				im.Pix[off+2] = renderlookdev.ClampByte(float64(ink.B)*cov + float64(im.Pix[off+2])*inv)
				dstA := float64(im.Pix[off+3]) / 255.0
				outA := cov + dstA*inv
				im.Pix[off+3] = renderlookdev.ClampByte(outA * 255.0)
			}
		}
	case *image.RGBA64:
		bnd := im.Bounds()
		mw, mh := min(w, bnd.Dx()), min(h, bnd.Dy())
		inkR16 := float64(uint16(ink.R) * 257)
		inkG16 := float64(uint16(ink.G) * 257)
		inkB16 := float64(uint16(ink.B) * 257)
		for y := range mh {
			for x := range mw {
				cov := float64(coverage[y*w+x]) * inkA
				if cov <= 0 {
					continue
				}
				off := im.PixOffset(bnd.Min.X+x, bnd.Min.Y+y)
				inv := 1.0 - cov
				dstR := float64(uint16(im.Pix[off+0])<<8 | uint16(im.Pix[off+1]))
				dstG := float64(uint16(im.Pix[off+2])<<8 | uint16(im.Pix[off+3]))
				dstB := float64(uint16(im.Pix[off+4])<<8 | uint16(im.Pix[off+5]))
				dstA := float64(uint16(im.Pix[off+6])<<8|uint16(im.Pix[off+7])) / 65535.0

				r16 := clampU16(inkR16*cov + dstR*inv)
				g16 := clampU16(inkG16*cov + dstG*inv)
				b16 := clampU16(inkB16*cov + dstB*inv)
				a16 := clampU16((cov + dstA*inv) * 65535.0)

				im.Pix[off+0], im.Pix[off+1] = uint8(r16>>8), uint8(r16)
				im.Pix[off+2], im.Pix[off+3] = uint8(g16>>8), uint8(g16)
				im.Pix[off+4], im.Pix[off+5] = uint8(b16>>8), uint8(b16)
				im.Pix[off+6], im.Pix[off+7] = uint8(a16>>8), uint8(a16)
			}
		}
	}
}

func clampU16(v float64) uint16 {
	if v <= 0 {
		return 0
	}
	if v >= 65535 {
		return 65535
	}
	return uint16(math.Round(v))
}
