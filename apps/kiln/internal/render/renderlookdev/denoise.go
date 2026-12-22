package renderlookdev

import (
	"image"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DenoiseCameraImage applies the deterministic denoise filter to linear HDR path-traced radiance ci on the CPU, guided by exact float32 world-position, world-normal and object-ID G-buffers.
func DenoiseCameraImage(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, ci *lightbake.CameraImage, filter DenoiseFilter) *lightbake.CameraImage {
	out, _ := DenoiseCameraImageOn(nil, b, cam, fullW, fullH, region, ci, filter)
	return out
}

// DenoiseCameraImageOn is DenoiseCameraImage on g, or on the CPU when g is nil, which never fails.
func DenoiseCameraImageOn(g *DenoiseGPU, b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, ci *lightbake.CameraImage, filter DenoiseFilter) (*lightbake.CameraImage, error) {
	if ci == nil || ci.Width <= 0 || ci.Height <= 0 || len(ci.Pix) != ci.Width*ci.Height {
		return ci, nil
	}
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := ci.Width, ci.Height
	posBuf, normBuf, objBuf := denoiseGBuffer(b, cam, fullW, fullH, region, w, h)

	// Copy input radiance, since the filters may overwrite it.
	src := make([]math3d.Vec3, w*h)
	copy(src, ci.Pix)
	filtered, err := FilterRadianceOn(g, filter, b, src, posBuf, normBuf, objBuf, w, h)
	if err != nil {
		return nil, err
	}
	return &lightbake.CameraImage{Width: w, Height: h, Pix: filtered}, nil
}

// denoiseGBuffer rasterizes the exact float32 world-position, world-normal and object-ID (drawable index + 1, 0 for background) buffers of the w x h region of a fullW x fullH view through cam.
func denoiseGBuffer(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, w, h int) (posBuf, normBuf []math3d.Vec3, objBuf []uint32) {
	nPix := w * h
	zbuf := make([]float32, nPix)
	posBuf = make([]math3d.Vec3, nPix)
	normBuf = make([]math3d.Vec3, nPix)
	objBuf = make([]uint32, nPix)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	if b != nil && cam != nil {
		vp := cam.ViewProj()
		fw, fh := float32(fullW), float32(fullH)
		offX, offY := float32(region.Min.X), float32(region.Min.Y)
		const nearEps = float32(1e-4)
		for objIdx, d := range b.Drawables {
			if d == nil || d.Node == nil || !NodeVisible(d.Node) {
				continue
			}
			oid := uint32(objIdx + 1)
			wm := d.Node.WorldMatrix()
			nMat := LookdevNormalMatrix(wm)
			mvp := vp.Mul(wm)
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				if len(m.Positions) < 3 {
					continue
				}
				hasNorm := len(m.Normals) == len(m.Positions)
				indexed := len(m.Indices) >= 3
				triCount := len(m.Positions) / 3
				if indexed {
					triCount = len(m.Indices) / 3
				}
				for ti := range triCount {
					var idx [3]int
					if indexed {
						idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
					} else {
						idx = [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
					}
					if idx[0] >= len(m.Positions) || idx[1] >= len(m.Positions) || idx[2] >= len(m.Positions) {
						continue
					}
					var tri [3]ClipVertex
					var wp [3]math3d.Vec3
					for k := range 3 {
						p := m.Positions[idx[k]]
						wp[k] = wm.TransformPoint(p)
						tri[k].Clip = mvp.MulVec4(p.Vec4(1))
						tri[k].Pos = wp[k]
					}
					faceN, ok := TriNormal(wp[0], wp[1], wp[2])
					if !ok {
						continue
					}
					faceN = faceN.Norm()
					for k := range 3 {
						if hasNorm {
							wn := MulNormMat(nMat, m.Normals[idx[k]])
							if wn.LenSq() > 1e-12 {
								tri[k].Norm = wn.Norm()
							} else {
								tri[k].Norm = faceN
							}
						} else {
							tri[k].Norm = faceN
						}
					}
					if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
						continue
					}
					poly := ClipNearPlaneVerts(tri, nearEps)
					if len(poly) < 3 {
						continue
					}
					for k := 1; k+1 < len(poly); k++ {
						rasterizeDenoiseGBuffer(zbuf, posBuf, normBuf, objBuf, oid, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1])
					}
				}
			}
		}
	}
	return posBuf, normBuf, objBuf
}

// AtrousFilterRadiance applies single-pixel firefly clamping and a 5-level À-Trous edge-stopping wavelet filter to src using the provided world-position, world-normal and object-ID G-buffers. It overwrites src.
func AtrousFilterRadiance(b *scenemodel.Built, src, posBuf, normBuf []math3d.Vec3, objBuf []uint32, w, h int) []math3d.Vec3 {
	dst := src
	src = clampFireflies(src, objBuf, w, h)

	// Scale position tolerance with scene bounds so small and large scenes both preserve crisp geometry edges.
	posScale := denoisePosScale(b)

	// 5-level À-Trous wavelet filter with 5x5 separable B3-spline kernel weights [1/16, 1/4, 3/8, 1/4, 1/16].
	k1d := [5]float64{1.0 / 16.0, 1.0 / 4.0, 3.0 / 8.0, 1.0 / 4.0, 1.0 / 16.0}
	var kernel [5][5]float64
	for j := range 5 {
		for i := range 5 {
			kernel[j][i] = k1d[j] * k1d[i]
		}
	}

	// The colour term compares log luminance, so a shadow edge (a brightness ratio) stops the filter however bright the scene is. Its width follows the image's own noise: at low samples per pixel it stays wide enough to smooth, at high samples it narrows and keeps shadow and texture edges that the G-buffer cannot see.
	sigmaColor := logLumaNoise(src, objBuf, normBuf, w, h) * 3
	sigmaColor = math.Min(math.Max(sigmaColor, 0.08), 1.5)
	for level := range 5 {
		step := 1 << level
		// The first level compares 3x3 medians, so a lone extreme sample still blends with its surface; later levels read the already smoothed image.
		guide := logLumaGuide(src, objBuf, normBuf, w, h, level == 0)
		invTwoSigP := 1.0 / (2.0 * posScale * posScale * float64(step))
		invTwoSigPlane := 1.0 / (2.0 * (posScale * 0.15) * (posScale * 0.15))

		// Each pixel reads only src and writes only its own dst entry, so the rows filter in parallel with the same result.
		parallelRows(h, func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				for x := range w {
					idx := y*w + x
					oid := objBuf[idx]
					c0 := src[idx]
					if oid == 0 {
						// Keep sky/background crisp and unblurred.
						dst[idx] = c0
						continue
					}
					p0 := posBuf[idx]
					n0 := normBuf[idx]
					l0 := guide[idx]
					invTwoSigC := 1.0 / (2.0 * sigmaColor * sigmaColor)

					var sumR, sumG, sumB, wSum float64
					for ky := -2; ky <= 2; ky++ {
						ny := y + ky*step
						if ny < 0 || ny >= h {
							continue
						}
						for kx := -2; kx <= 2; kx++ {
							nx := x + kx*step
							if nx < 0 || nx >= w {
								continue
							}
							nIdx := ny*w + nx
							if objBuf[nIdx] != oid {
								continue
							}
							nDot := float64(n0.Dot(normBuf[nIdx]))
							if nDot <= 0.1 {
								continue
							}
							wN := math.Pow(nDot, 32)
							dp := posBuf[nIdx].Sub(p0)
							distSq := float64(dp.LenSq())
							planeDist := float64(dp.Dot(n0))
							wP := math.Exp(-distSq*invTwoSigP - planeDist*planeDist*invTwoSigPlane)

							cq := src[nIdx]
							dl := guide[nIdx] - l0
							wC := math.Exp(-(dl * dl) * invTwoSigC)

							wt := kernel[ky+2][kx+2] * wN * wP * wC
							sumR += float64(cq.X) * wt
							sumG += float64(cq.Y) * wt
							sumB += float64(cq.Z) * wt
							wSum += wt
						}
					}
					if wSum > 1e-12 {
						inv := 1.0 / wSum
						dst[idx] = math3d.Vec3{
							X: float32(sumR * inv),
							Y: float32(sumG * inv),
							Z: float32(sumB * inv),
						}
					} else {
						dst[idx] = c0
					}
				}
			}
		})
		src, dst = dst, src
		sigmaColor *= 0.72
	}

	return src
}

// denoisePosScale is the world distance the denoise filters measure position differences in: 4% of the scene's bounding diagonal, at least 0.05, or 0.25 without bounds.
func denoisePosScale(b *scenemodel.Built) float64 {
	if b != nil {
		if wb, ok := b.WorldBounds(); ok {
			if diag := float64(wb.Size().Len()); diag > 0 {
				return math.Max(0.05, diag*0.04)
			}
		}
	}
	return 0.25
}

// clampFireflies returns a copy of src in which every object pixel more than 3x brighter (in luminance) than the average of its same-object 3x3 neighbours, of which it needs at least 4, is scaled down to that bound.
func clampFireflies(src []math3d.Vec3, objBuf []uint32, w, h int) []math3d.Vec3 {
	dst := make([]math3d.Vec3, w*h)
	parallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			clampFireflyRow(src, dst, objBuf, w, h, y)
		}
	})
	return dst
}

// clampFireflyRow clamps the pixels of row y of src into dst.
func clampFireflyRow(src, dst []math3d.Vec3, objBuf []uint32, w, h, y int) {
	for x := range w {
		idx := y*w + x
		c := src[idx]
		if objBuf[idx] == 0 {
			dst[idx] = c
			continue
		}
		// Clamp extreme single-pixel spikes > 3x neighborhood average of same-object pixels.
		var sumL float64
		var cnt int
		for dy := -1; dy <= 1; dy++ {
			ny := y + dy
			if ny < 0 || ny >= h {
				continue
			}
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				nx := x + dx
				if nx < 0 || nx >= w {
					continue
				}
				nIdx := ny*w + nx
				if objBuf[nIdx] != objBuf[idx] {
					continue
				}
				sumL += Vec3Luma(src[nIdx])
				cnt++
			}
		}
		l := Vec3Luma(c)
		if cnt >= 4 {
			avg := sumL / float64(cnt)
			capL := math.Max(avg*3.0, 0.25)
			if l > capL && l > 1e-6 {
				scale := float32(capL / l)
				c = c.Scale(scale)
			}
		}
		dst[idx] = c
	}
}

// logLuma is the natural log of c's luminance, floored so black pixels compare as a finite, very dark value.
func logLuma(c math3d.Vec3) float64 {
	return math.Log(math.Max(Vec3Luma(c), 1e-4))
}

// logLumaNoise estimates the per-pixel noise of img as a standard deviation of log luminance: the median absolute difference between horizontally and vertically adjacent pixels on the same object facing the same way, scaled to a Gaussian sigma. Real edges inside a surface, such as shadow boundaries, are a small fraction of those pairs, so the median measures the sampling noise rather than the edges.
func logLumaNoise(img []math3d.Vec3, objBuf []uint32, normBuf []math3d.Vec3, w, h int) float64 {
	// Each band of rows collects its own pairs; only their median matters, which does not depend on their order.
	var mu sync.Mutex
	var bands [][]float64
	parallelRows(h, func(y0, y1 int) {
		var diffs []float64
		pair := func(a, b int) {
			if objBuf[a] == 0 || objBuf[a] != objBuf[b] || normBuf[a].Dot(normBuf[b]) < 0.99 {
				return
			}
			diffs = append(diffs, math.Abs(logLuma(img[a])-logLuma(img[b])))
		}
		for y := y0; y < y1; y++ {
			for x := range w {
				i := y*w + x
				if x+1 < w {
					pair(i, i+1)
				}
				if y+1 < h {
					pair(i, i+w)
				}
			}
		}
		mu.Lock()
		bands = append(bands, diffs)
		mu.Unlock()
	})
	diffs := slices.Concat(bands...)
	if len(diffs) == 0 {
		return 0
	}
	// The difference of two independent Gaussian samples has sigma*sqrt(2), and its median absolute value is 0.6745 times that.
	return selectNth(diffs, len(diffs)/2) / (0.6745 * math.Sqrt2)
}

// logLumaGuide returns each pixel's log luminance, or with median set the median over its 3x3 neighbours on the same object facing the same way.
func logLumaGuide(img []math3d.Vec3, objBuf []uint32, normBuf []math3d.Vec3, w, h int, median bool) []float64 {
	out := make([]float64, w*h)
	parallelRows(h, func(y0, y1 int) {
		var win [9]float64
		for y := y0; y < y1; y++ {
			for x := range w {
				i := y*w + x
				if !median || objBuf[i] == 0 {
					out[i] = logLuma(img[i])
					continue
				}
				n := 0
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || ny < 0 || nx >= w || ny >= h {
							continue
						}
						j := ny*w + nx
						if objBuf[j] != objBuf[i] || normBuf[j].Dot(normBuf[i]) < 0.99 {
							continue
						}
						win[n] = logLuma(img[j])
						n++
					}
				}
				slices.Sort(win[:n])
				out[i] = win[n/2]
			}
		}
	})
	return out
}

// selectNth returns the value a sorted copy of v would hold at index k, reordering v in place: a quickselect with median-of-three pivots, linear on average.
func selectNth(v []float64, k int) float64 {
	lo, hi := 0, len(v)-1
	for lo < hi {
		mid := lo + (hi-lo)/2
		if v[mid] < v[lo] {
			v[mid], v[lo] = v[lo], v[mid]
		}
		if v[hi] < v[lo] {
			v[hi], v[lo] = v[lo], v[hi]
		}
		if v[hi] < v[mid] {
			v[hi], v[mid] = v[mid], v[hi]
		}
		pivot := v[mid]
		i, j := lo, hi
		for i <= j {
			for v[i] < pivot {
				i++
			}
			for pivot < v[j] {
				j--
			}
			if i <= j {
				v[i], v[j] = v[j], v[i]
				i++
				j--
			}
		}
		switch {
		case k <= j:
			hi = j
		case k >= i:
			lo = i
		default:
			return v[k]
		}
	}
	return v[k]
}

func Vec3Luma(c math3d.Vec3) float64 {
	return 0.2126*float64(c.X) + 0.7152*float64(c.Y) + 0.0722*float64(c.Z)
}

func rasterizeDenoiseGBuffer(
	zbuf []float32,
	posBuf, normBuf []math3d.Vec3,
	objBuf []uint32,
	oid uint32,
	w, h int,
	fw, fh, offX, offY float32,
	v0, v1, v2 ClipVertex,
) {
	invW0, invW1, invW2 := 1/v0.Clip.W, 1/v1.Clip.W, 1/v2.Clip.W
	x0, y0, z0 := (v0.Clip.X*invW0+1)*0.5*fw-offX, (1-v0.Clip.Y*invW0)*0.5*fh-offY, v0.Clip.Z*invW0
	x1, y1, z1 := (v1.Clip.X*invW1+1)*0.5*fw-offX, (1-v1.Clip.Y*invW1)*0.5*fh-offY, v1.Clip.Z*invW1
	x2, y2, z2 := (v2.Clip.X*invW2+1)*0.5*fw-offX, (1-v2.Clip.Y*invW2)*0.5*fh-offY, v2.Clip.Z*invW2

	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(float64(area)) < 1e-4 {
		return
	}
	invArea := 1 / area
	minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
	maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
	minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
	maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
	if minX > maxX || minY > maxY {
		return
	}
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
			w1 := ((x2-px)*(y0-py) - (y2-py)*(x0-px)) * invArea
			w2 := 1 - w0 - w1
			if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
				continue
			}
			z := w0*z0 + w1*z1 + w2*z2
			if z < 0 || z > 1 {
				continue
			}
			idx := y*w + x
			if z >= zbuf[idx] {
				continue
			}
			zbuf[idx] = z
			p0, p1, p2 := w0*invW0, w1*invW1, w2*invW2
			denom := p0 + p1 + p2
			if denom <= 1e-12 {
				continue
			}
			invD := 1 / denom
			a0, a1, a2 := p0*invD, p1*invD, p2*invD
			posBuf[idx] = v0.Pos.Scale(a0).Add(v1.Pos.Scale(a1)).Add(v2.Pos.Scale(a2))
			norm := v0.Norm.Scale(a0).Add(v1.Norm.Scale(a1)).Add(v2.Norm.Scale(a2))
			if norm.LenSq() > 1e-12 {
				norm = norm.Norm()
			}
			normBuf[idx] = norm
			objBuf[idx] = oid
		}
	}
}
