package renderlookdev

import (
	"math"
	"runtime"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// regressionRadius is the half-width in pixels of the window each first-order regression fits.
const regressionRadius = 7

// regressionSpatialSigma is the standard deviation of the Gaussian spatial weight of a window pixel, as a fraction of regressionRadius.
const regressionSpatialSigma = 0.5

// regressionColorSigmaFloor is the smallest width, in natural log luminance, of the colour weight that stops a fit at a shadow or texture edge: a pixel about 13% brighter or darker in the guide than the window's centre keeps 60% of its weight.
const regressionColorSigmaFloor = 0.12

// regressionRidge is the ridge added to each slope term relative to its own weighted second moment.
const regressionRidge = 0.05

// regressionFeatures is the number of regression coefficients: an intercept, the world position offset (3) and the world normal offset (3).
const regressionFeatures = 7

// RegressionFilterRadiance denoises linear radiance src by collaborative first-order regression (after Bitterli et al. 2016, "Nonlinearly Weighted First-order Regression for Denoising Monte Carlo Renderings"): every pixel fits radiance as a linear function of world position and world normal over a 15x15 window of the same object, weighted by how close the pixels' colours are in a low-noise guide, and every fit predicts all of its window's pixels, whose predictions are averaged. A linear fit follows lighting gradients across a surface that a smoothing filter flattens, so the result keeps soft shadows, contact darkening and falloff that the À-Trous filter blurs. The guide is the À-Trous result of the same input, whose log-luminance differences stop the fits at shadow and texture edges the G-buffer cannot see. Background pixels (object ID 0) pass through. Every fit and every average is a function of its own pixels alone, computed in a fixed order, so the output does not depend on how the rows are split over GOMAXPROCS goroutines; the image is filtered in strips of rows so the fits held at once stay small whatever the image size.
func RegressionFilterRadiance(b *scenemodel.Built, src, posBuf, normBuf []math3d.Vec3, objBuf []uint32, w, h int) []math3d.Vec3 {
	nPix := w * h
	noisy := clampFireflies(src, objBuf, w, h)
	guideIn := make([]math3d.Vec3, nPix)
	copy(guideIn, src)
	guide := AtrousFilterRadiance(b, guideIn, posBuf, normBuf, objBuf, w, h)
	guideLog := make([]float64, nPix)
	parallelRows(h, func(y0, y1 int) {
		for i := y0 * w; i < y1*w; i++ {
			guideLog[i] = logLuma(guide[i])
		}
	})
	// The colour weight's width follows the noise left in the guide, measured the way the À-Trous filter measures its input's, with a floor so a clean guide still lets a fit span gentle gradients.
	sigma := math.Max(logLumaNoise(guide, objBuf, normBuf, w, h)*4, regressionColorSigmaFloor)
	invTwoSigC := 1 / (2 * sigma * sigma)

	invPos := 1 / denoisePosScale(b)

	const r = regressionRadius
	var spatial [2*r + 1][2*r + 1]float64
	sigS := float64(r) * regressionSpatialSigma
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			spatial[dy+r][dx+r] = math.Exp(-float64(dx*dx+dy*dy) / (2 * sigS * sigS))
		}
	}

	// The window's pairs and their weights are the same in both passes, so each fit predicts exactly the pixels it was fitted to.
	pairWeight := func(i, j, dx, dy int) float64 {
		if objBuf[j] != objBuf[i] || normBuf[i].Dot(normBuf[j]) <= 0.1 {
			return 0
		}
		dl := guideLog[j] - guideLog[i]
		wt := spatial[dy+r][dx+r] * math.Exp(-dl*dl*invTwoSigC)
		if wt < 1e-6 {
			return 0
		}
		return wt
	}
	features := func(i, j int) [regressionFeatures]float64 {
		dp := posBuf[j].Sub(posBuf[i])
		dn := normBuf[j].Sub(normBuf[i])
		return [regressionFeatures]float64{1, float64(dp.X) * invPos, float64(dp.Y) * invPos, float64(dp.Z) * invPos, float64(dn.X), float64(dn.Y), float64(dn.Z)}
	}

	// Each strip of rows fits the windows of its own rows and of the r rows on either side, whose fits predict its pixels too, then averages the predictions.
	const strip = 64
	betas := make([][regressionFeatures][3]float32, (strip+2*r)*w)
	fitted := make([]bool, (strip+2*r)*w)
	dst := make([]math3d.Vec3, nPix)
	for s0 := 0; s0 < h; s0 += strip {
		s1 := min(s0+strip, h)
		f0, f1 := max(s0-r, 0), min(s1+r, h)
		parallelRows(f1-f0, func(y0, y1 int) {
			for y := f0 + y0; y < f0+y1; y++ {
				for x := range w {
					i, bi := y*w+x, (y-f0)*w+x
					fitted[bi] = false
					if objBuf[i] == 0 {
						continue
					}
					var a [regressionFeatures][regressionFeatures]float64
					var rhs [regressionFeatures][3]float64
					for dy := max(-r, -y); dy <= min(r, h-1-y); dy++ {
						for dx := max(-r, -x); dx <= min(r, w-1-x); dx++ {
							j := i + dy*w + dx
							wt := pairWeight(i, j, dx, dy)
							if wt == 0 {
								continue
							}
							f := features(i, j)
							c := noisy[j]
							for k := range regressionFeatures {
								wf := wt * f[k]
								for l := k; l < regressionFeatures; l++ {
									a[k][l] += wf * f[l]
								}
								rhs[k][0] += wf * float64(c.X)
								rhs[k][1] += wf * float64(c.Y)
								rhs[k][2] += wf * float64(c.Z)
							}
						}
					}
					beta, ok := solveRidge(&a, &rhs)
					if !ok {
						continue
					}
					for k := range regressionFeatures {
						for c := range 3 {
							betas[bi][k][c] = float32(beta[k][c])
						}
					}
					fitted[bi] = true
				}
			}
		})

		// Every pixel averages the predictions of the fits whose windows hold it, each weighted as the pixel was in that fit. Gathering instead of scattering keeps every pixel's sum in one fixed order.
		parallelRows(s1-s0, func(y0, y1 int) {
			for y := s0 + y0; y < s0+y1; y++ {
				for x := range w {
					j := y*w + x
					if objBuf[j] == 0 {
						dst[j] = src[j]
						continue
					}
					var sr, sg, sb, sw float64
					for dy := max(-r, -y); dy <= min(r, h-1-y); dy++ {
						for dx := max(-r, -x); dx <= min(r, w-1-x); dx++ {
							i, bi := j+dy*w+dx, (y+dy-f0)*w+x+dx
							if !fitted[bi] {
								continue
							}
							wt := pairWeight(i, j, -dx, -dy)
							if wt == 0 {
								continue
							}
							f := features(i, j)
							bt := &betas[bi]
							var pr, pg, pb float64
							for k := range regressionFeatures {
								pr += float64(bt[k][0]) * f[k]
								pg += float64(bt[k][1]) * f[k]
								pb += float64(bt[k][2]) * f[k]
							}
							sr += wt * pr
							sg += wt * pg
							sb += wt * pb
							sw += wt
						}
					}
					if sw <= 1e-12 {
						dst[j] = guide[j]
						continue
					}
					inv := 1 / sw
					dst[j] = math3d.Vec3{X: float32(max(sr*inv, 0)), Y: float32(max(sg*inv, 0)), Z: float32(max(sb*inv, 0))}
				}
			}
		})
	}
	return dst
}

// parallelRows calls fn over contiguous row ranges covering [0, rows) on up to GOMAXPROCS goroutines and waits for them. fn must only write the rows it is given, so the result does not depend on how the rows are split.
func parallelRows(rows int, fn func(y0, y1 int)) {
	workers := min(runtime.GOMAXPROCS(0), rows)
	if workers <= 1 {
		fn(0, rows)
		return
	}
	var wg sync.WaitGroup
	for wk := range workers {
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			fn(y0, y1)
		}(wk*rows/workers, (wk+1)*rows/workers)
	}
	wg.Wait()
}

// solveRidge solves the normal equations a·beta = rhs of one weighted regression, with a's upper triangle filled, after adding a small ridge to the slope terms relative to their own scale so that a window whose features barely vary (a flat, evenly lit patch) falls back toward its weighted mean instead of fitting noise. It reports false when a is not positive definite.
func solveRidge(a *[regressionFeatures][regressionFeatures]float64, rhs *[regressionFeatures][3]float64) ([regressionFeatures][3]float64, bool) {
	var beta [regressionFeatures][3]float64
	if a[0][0] <= 1e-12 {
		return beta, false
	}
	var m [regressionFeatures][regressionFeatures]float64
	for k := range regressionFeatures {
		for l := k; l < regressionFeatures; l++ {
			m[k][l] = a[k][l]
			m[l][k] = a[k][l]
		}
	}
	for k := 1; k < regressionFeatures; k++ {
		m[k][k] += m[k][k]*regressionRidge + a[0][0]*1e-4
	}
	// Cholesky factorisation m = L·Lᵀ, stored in the lower triangle.
	for k := range regressionFeatures {
		s := m[k][k]
		for p := range k {
			s -= m[k][p] * m[k][p]
		}
		if s <= 1e-14 {
			return beta, false
		}
		d := math.Sqrt(s)
		m[k][k] = d
		for l := k + 1; l < regressionFeatures; l++ {
			t := m[l][k]
			for p := range k {
				t -= m[l][p] * m[k][p]
			}
			m[l][k] = t / d
		}
	}
	for c := range 3 {
		var z [regressionFeatures]float64
		for k := range regressionFeatures {
			t := rhs[k][c]
			for p := range k {
				t -= m[k][p] * z[p]
			}
			z[k] = t / m[k][k]
		}
		for k := regressionFeatures - 1; k >= 0; k-- {
			t := z[k]
			for p := k + 1; p < regressionFeatures; p++ {
				t -= m[p][k] * beta[p][c]
			}
			beta[k][c] = t / m[k][k]
		}
	}
	return beta, true
}
