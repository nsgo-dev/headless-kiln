package renderpasses

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"math/bits"
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SH9 holds the 9 cosine-convolved L2 real spherical harmonic RGB coefficients
// representing diffuse irradiance E(n) = integral L(w) * max(n.w, 0) dw
// (Ramamoorthi & Hanrahan 2001). Basis ordering and normalization match
// NSGo Game's render3d.IrradianceSH:
//
//	[0]: Y0,0   = 0.5 * sqrt(1/pi)
//	[1]: Y1,-1  = 0.5 * sqrt(3/pi) * y
//	[2]: Y1,0   = 0.5 * sqrt(3/pi) * z
//	[3]: Y1,1   = 0.5 * sqrt(3/pi) * x
//	[4]: Y2,-2  = 0.5 * sqrt(15/pi) * x * y
//	[5]: Y2,-1  = 0.5 * sqrt(15/pi) * y * z
//	[6]: Y2,0   = 0.25 * sqrt(5/pi) * (3*z*z - 1)
//	[7]: Y2,1   = 0.5 * sqrt(15/pi) * x * z
//	[8]: Y2,2   = 0.25 * sqrt(15/pi) * (x*x - y*y)
type SH9 [9][3]float32

// Real spherical harmonic basis constants (L0, L1, L2).
var (
	shBasisC0 = 0.5 * math.Sqrt(1.0/math.Pi)
	shBasisC1 = 0.5 * math.Sqrt(3.0/math.Pi)
	shBasisC2 = 0.5 * math.Sqrt(15.0/math.Pi)
	shBasisC3 = 0.25 * math.Sqrt(5.0/math.Pi)
	shBasisC4 = 0.25 * math.Sqrt(15.0/math.Pi)
)

// Cosine-lobe convolution weights A_l for diffuse irradiance (Ramamoorthi & Hanrahan 2001).
var shCosineWeights = [9]float64{
	math.Pi,
	2.0 * math.Pi / 3.0,
	2.0 * math.Pi / 3.0,
	2.0 * math.Pi / 3.0,
	math.Pi / 4.0,
	math.Pi / 4.0,
	math.Pi / 4.0,
	math.Pi / 4.0,
	math.Pi / 4.0,
}

// IBLPrefilterOptions configures split-sum GGX specular environment prefiltering.
type IBLPrefilterOptions struct {
	Width   int // base mip 0 width (default 128)
	Height  int // base mip 0 height (default 64)
	Mips    int // number of roughness mip levels (default 5)
	Samples int // Hammersley GGX importance samples per texel (default 64)
}

// DefaultIBLPrefilterOptions returns the default GGX prefilter settings.
func DefaultIBLPrefilterOptions() IBLPrefilterOptions {
	return IBLPrefilterOptions{
		Width:   128,
		Height:  64,
		Mips:    5,
		Samples: 64,
	}
}

// PrefilteredMip holds one roughness mip level of a GGX prefiltered specular environment map.
type PrefilteredMip struct {
	Level     int
	Roughness float64
	Image     *LinearImage
}

// DecodeHDR decodes a Radiance RGBE (.hdr) or OpenEXR (.exr) stream into a linear RGBA *LinearImage.
func DecodeHDR(r io.Reader) (*LinearImage, error) {
	hdr, err := render3d.DecodeHDR(r)
	if err != nil {
		return nil, err
	}
	out := NewLinearImage(hdr.Width, hdr.Height)
	for i, rgb := range hdr.RGB {
		off := i * 4
		out.Pix[off+0] = max(float32(0), rendercore.SanitizeF32(rgb[0]))
		out.Pix[off+1] = max(float32(0), rendercore.SanitizeF32(rgb[1]))
		out.Pix[off+2] = max(float32(0), rendercore.SanitizeF32(rgb[2]))
		out.Pix[off+3] = 1.0
	}
	return out, nil
}

// sh9Basis evaluates the 9 real L2 spherical harmonic basis functions for unit direction (x, y, z).
func sh9Basis(x, y, z float64) [9]float64 {
	return [9]float64{
		shBasisC0,
		shBasisC1 * y,
		shBasisC1 * z,
		shBasisC1 * x,
		shBasisC2 * x * y,
		shBasisC2 * y * z,
		shBasisC3 * (3.0*z*z - 1.0),
		shBasisC2 * x * z,
		shBasisC4 * (x*x - y*y),
	}
}

// EvaluateSH9 evaluates the cosine-weighted diffuse irradiance E(dir) from sh.
// Negative lobes from high-contrast ringing are clamped to zero.
func EvaluateSH9(sh SH9, dir [3]float64) [3]float32 {
	lenSq := dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2]
	if lenSq < 1e-24 {
		return [3]float32{}
	}
	invLen := 1.0 / math.Sqrt(lenSq)
	basis := sh9Basis(dir[0]*invLen, dir[1]*invLen, dir[2]*invLen)
	var sum [3]float64
	for k := range 9 {
		bk := basis[k]
		sum[0] += float64(sh[k][0]) * bk
		sum[1] += float64(sh[k][1]) * bk
		sum[2] += float64(sh[k][2]) * bk
	}
	return [3]float32{
		float32(max(0.0, sum[0])),
		float32(max(0.0, sum[1])),
		float32(max(0.0, sum[2])),
	}
}

// ComputeSH9 projects an equirectangular linear HDR environment map into 9 cosine-convolved
// L2 Spherical Harmonics RGB coefficients ready for diffuse IBL shaders.
// The equirectangular mapping matches GenerateNishitaSky and render3d.CubemapFromHDREquirectangular:
// u = 0.5 + atan2(z, x)/(2*pi) and v = acos(y)/pi (+Y zenith at top row).
func ComputeSH9(env *LinearImage) (SH9, error) {
	if err := validateLinearImage(env); err != nil {
		return SH9{}, err
	}
	w, h := env.Width, env.Height

	cosPhi := make([]float64, w)
	sinPhi := make([]float64, w)
	for x := range w {
		u := (float64(x) + 0.5) / float64(w)
		phi := (u - 0.5) * 2.0 * math.Pi
		cosPhi[x] = math.Cos(phi)
		sinPhi[x] = math.Sin(phi)
	}

	dPhi := 2.0 * math.Pi / float64(w)

	var acc [9][3]float64
	var totalOmega float64
	for y := range h {
		theta0 := float64(y) * math.Pi / float64(h)
		theta1 := float64(y+1) * math.Pi / float64(h)
		theta := 0.5 * (theta0 + theta1)
		dy := math.Cos(theta)
		sinTheta := math.Sin(theta)
		// Exact spherical band solid angle integral: integral_{theta0}^{theta1} sin(t) dt * dPhi.
		dOmega := (math.Cos(theta0) - math.Cos(theta1)) * dPhi
		rowOff := y * w * 4
		for x := range w {
			dx := sinTheta * cosPhi[x]
			dz := sinTheta * sinPhi[x]
			off := rowOff + x*4
			r := float64(max(float32(0), rendercore.SanitizeF32(env.Pix[off+0])))
			g := float64(max(float32(0), rendercore.SanitizeF32(env.Pix[off+1])))
			b := float64(max(float32(0), rendercore.SanitizeF32(env.Pix[off+2])))

			basis := sh9Basis(dx, dy, dz)
			for k := range 9 {
				wBasis := basis[k] * dOmega
				acc[k][0] += r * wBasis
				acc[k][1] += g * wBasis
				acc[k][2] += b * wBasis
			}
			totalOmega += dOmega
		}
	}

	var out SH9
	if totalOmega <= 0 {
		return out, nil
	}
	// Normalize solid angle sum to exact 4*pi so a constant radiance C integrates
	// cleanly to E(n) = pi * C regardless of input equirectangular resolution.
	norm := (4.0 * math.Pi) / totalOmega
	for k := range 9 {
		scale := norm * shCosineWeights[k]
		out[k][0] = float32(acc[k][0] * scale)
		out[k][1] = float32(acc[k][1] * scale)
		out[k][2] = float32(acc[k][2] * scale)
	}
	return out, nil
}

// BakeIrradiance projects env to L2 SH9 and evaluates the resulting diffuse irradiance
// (stored as E(n) / pi diffuse radiance so a uniform environment C bakes to C) into a
// width x height linear HDR equirectangular map.
func BakeIrradiance(env *LinearImage, width, height int) (*LinearImage, SH9, error) {
	if width <= 0 || height <= 0 {
		return nil, SH9{}, errors.New("render: irradiance dimensions must be positive")
	}
	sh, err := ComputeSH9(env)
	if err != nil {
		return nil, SH9{}, err
	}
	out := NewLinearImage(width, height)
	cosPhi := make([]float64, width)
	sinPhi := make([]float64, width)
	for x := range width {
		u := (float64(x) + 0.5) / float64(width)
		phi := (u - 0.5) * 2.0 * math.Pi
		cosPhi[x] = math.Cos(phi)
		sinPhi[x] = math.Sin(phi)
	}
	const invPi = float32(1.0 / math.Pi)
	for y := range height {
		v := (float64(y) + 0.5) / float64(height)
		theta := v * math.Pi
		dy := math.Cos(theta)
		sinTheta := math.Sin(theta)
		rowOff := y * width * 4
		for x := range width {
			dx := sinTheta * cosPhi[x]
			dz := sinTheta * sinPhi[x]
			irr := EvaluateSH9(sh, [3]float64{dx, dy, dz})
			off := rowOff + x*4
			out.Pix[off+0] = irr[0] * invPi
			out.Pix[off+1] = irr[1] * invPi
			out.Pix[off+2] = irr[2] * invPi
			out.Pix[off+3] = 1.0
		}
	}
	return out, sh, nil
}

// BakePrefilteredEnv computes a deterministic split-sum GGX prefiltered specular mip chain
// from an equirectangular linear HDR environment map using Hammersley importance sampling.
// Roughness progresses linearly from 0 (mip 0) to 1 (mip Mips-1), halving resolution per level.
func BakePrefilteredEnv(env *LinearImage, opts IBLPrefilterOptions) ([]PrefilteredMip, error) {
	if err := validateLinearImage(env); err != nil {
		return nil, err
	}
	if opts.Width <= 0 {
		opts.Width = 128
	}
	if opts.Height <= 0 {
		opts.Height = 64
	}
	if opts.Mips <= 0 {
		opts.Mips = 5
	}
	if opts.Samples <= 0 {
		opts.Samples = 64
	}

	mips := make([]PrefilteredMip, opts.Mips)
	for level := range opts.Mips {
		var roughness float64
		if opts.Mips > 1 {
			roughness = float64(level) / float64(opts.Mips-1)
		}
		mw := max(1, opts.Width>>level)
		mh := max(1, opts.Height>>level)
		img := bakePrefilterLevel(env, mw, mh, roughness, opts.Samples)
		mips[level] = PrefilteredMip{
			Level:     level,
			Roughness: roughness,
			Image:     img,
		}
	}
	return mips, nil
}

func bakePrefilterLevel(env *LinearImage, width, height int, roughness float64, samples int) *LinearImage {
	out := NewLinearImage(width, height)
	cosPhi := make([]float64, width)
	sinPhi := make([]float64, width)
	for x := range width {
		u := (float64(x) + 0.5) / float64(width)
		phi := (u - 0.5) * 2.0 * math.Pi
		cosPhi[x] = math.Cos(phi)
		sinPhi[x] = math.Sin(phi)
	}

	// Precompute tangent-space GGX half-vectors for this roughness level so every texel
	// shares the exact same deterministic Hammersley sample set without redundant trig calls.
	var halfVecs [][3]float64
	if roughness > 0 {
		a := roughness * roughness
		a2 := a * a
		halfVecs = make([][3]float64, samples)
		for i := range samples {
			xi1, xi2 := hammersley(uint32(i), uint32(samples))
			halfVecs[i] = importanceSampleGGXTangent(xi1, xi2, a2)
		}
	}

	parallelRows(height, func(yStart, yEnd int) {
		for y := yStart; y < yEnd; y++ {
			v := (float64(y) + 0.5) / float64(height)
			theta := v * math.Pi
			ny := math.Cos(theta)
			sinTheta := math.Sin(theta)
			rowOff := y * width * 4
			for x := range width {
				nx := sinTheta * cosPhi[x]
				nz := sinTheta * sinPhi[x]
				off := rowOff + x*4

				if roughness <= 0 {
					c := sampleEquirectBilinear(env, nx, ny, nz)
					out.Pix[off+0] = c[0]
					out.Pix[off+1] = c[1]
					out.Pix[off+2] = c[2]
					out.Pix[off+3] = 1.0
					continue
				}

				tx, ty, tz, bx, by, bz := tangentBasis(nx, ny, nz)
				var sumR, sumG, sumB, totalW float64
				for _, ht := range halfVecs {
					hx := tx*ht[0] + bx*ht[1] + nx*ht[2]
					hy := ty*ht[0] + by*ht[1] + ny*ht[2]
					hz := tz*ht[0] + bz*ht[1] + nz*ht[2]
					// V = N, so VdotH = NdotH = dot(N, H) and L = 2*NdotH*H - N.
					ndoth := nx*hx + ny*hy + nz*hz
					lx := 2.0*ndoth*hx - nx
					ly := 2.0*ndoth*hy - ny
					lz := 2.0*ndoth*hz - nz
					ndotl := nx*lx + ny*ly + nz*lz
					if ndotl > 0 {
						c := sampleEquirectBilinear(env, lx, ly, lz)
						sumR += float64(c[0]) * ndotl
						sumG += float64(c[1]) * ndotl
						sumB += float64(c[2]) * ndotl
						totalW += ndotl
					}
				}
				if totalW > 0 {
					invW := 1.0 / totalW
					out.Pix[off+0] = float32(sumR * invW)
					out.Pix[off+1] = float32(sumG * invW)
					out.Pix[off+2] = float32(sumB * invW)
				} else {
					c := sampleEquirectBilinear(env, nx, ny, nz)
					out.Pix[off+0] = c[0]
					out.Pix[off+1] = c[1]
					out.Pix[off+2] = c[2]
				}
				out.Pix[off+3] = 1.0
			}
		}
	})
	return out
}

// BakeBRDFLUT computes the deterministic 2D split-sum GGX Smith-geometry BRDF integration LUT
// (Karis 2013 / Unreal / glTF) over X = NdotV in (0, 1] and Y = roughness in (0, 1],
// storing (scale, bias, 0, 1) in [0, 1] per pixel.
func BakeBRDFLUT(size, samples int) (*LinearImage, error) {
	if size <= 0 {
		return nil, errors.New("render: BRDF LUT size must be positive")
	}
	if samples <= 0 {
		samples = 64
	}
	out := NewLinearImage(size, size)

	// Precompute Hammersley sequence once.
	xi := make([][2]float64, samples)
	for i := range samples {
		xi[i][0], xi[i][1] = hammersley(uint32(i), uint32(samples))
	}

	invSamples := 1.0 / float64(samples)
	parallelRows(size, func(yStart, yEnd int) {
		for y := yStart; y < yEnd; y++ {
			roughness := (float64(y) + 0.5) / float64(size)
			a := roughness * roughness
			a2 := a * a
			k := a / 2.0 // Karis IBL Smith-GGX geometry k = (roughness^2) / 2
			rowOff := y * size * 4

			for x := range size {
				ndotv := max(1e-4, (float64(x)+0.5)/float64(size))
				vx := math.Sqrt(max(0.0, 1.0-ndotv*ndotv))
				vz := ndotv

				var scaleSum, biasSum float64
				for i := range samples {
					ht := importanceSampleGGXTangent(xi[i][0], xi[i][1], a2)
					hx, hz := ht[0], ht[2]
					vdoth := vx*hx + vz*hz
					// L = 2*VdotH*H - V, N = (0, 0, 1) -> NdotL = L.z.
					lz := 2.0*vdoth*hz - vz
					if lz > 0 {
						ndotl := lz
						ndoth := max(hz, 1e-7)
						vdothClamped := max(vdoth, 0.0)
						g := geometrySmithIBL(ndotv, ndotl, k)
						gVis := (g * vdothClamped) / (ndoth * ndotv)
						oneMinusVdotH := 1.0 - vdothClamped
						fc := oneMinusVdotH * oneMinusVdotH
						fc = fc * fc * oneMinusVdotH // (1 - VdotH)^5
						scaleSum += (1.0 - fc) * gVis
						biasSum += fc * gVis
					}
				}

				off := rowOff + x*4
				out.Pix[off+0] = float32(clampF64(scaleSum*invSamples, 0.0, 1.0))
				out.Pix[off+1] = float32(clampF64(biasSum*invSamples, 0.0, 1.0))
				out.Pix[off+2] = 0.0
				out.Pix[off+3] = 1.0
			}
		}
	})
	return out, nil
}

// LinearDataToRGBA converts a linear [0, 1] data texture (such as a BRDF integration LUT)
// directly to 8-bit *image.RGBA without tone mapping or gamma encoding.
func LinearDataToRGBA(lin *LinearImage) (*image.RGBA, error) {
	if err := validateLinearImage(lin); err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, lin.Width, lin.Height))
	for y := range lin.Height {
		for x := range lin.Width {
			off := (y*lin.Width + x) * 4
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(math.Round(float64(rendercore.Clamp01f32(lin.Pix[off+0])) * 255.0)),
				G: uint8(math.Round(float64(rendercore.Clamp01f32(lin.Pix[off+1])) * 255.0)),
				B: uint8(math.Round(float64(rendercore.Clamp01f32(lin.Pix[off+2])) * 255.0)),
				A: uint8(math.Round(float64(rendercore.Clamp01f32(lin.Pix[off+3])) * 255.0)),
			})
		}
	}
	return out, nil
}

func validateLinearImage(img *LinearImage) error {
	if img == nil || img.Width <= 0 || img.Height <= 0 || len(img.Pix) != img.Width*img.Height*4 {
		return errors.New("render: invalid LinearImage")
	}
	return nil
}

// hammersley returns the i-th 2D point in the deterministic Hammersley low-discrepancy sequence of size n.
func hammersley(i, n uint32) (float64, float64) {
	return float64(i) / float64(n), float64(bits.Reverse32(i)) * 2.3283064365386963e-10
}

// importanceSampleGGXTangent importance-samples a GGX microfacet half-vector in tangent space (N = +Z).
func importanceSampleGGXTangent(xi1, xi2, a2 float64) [3]float64 {
	phi := 2.0 * math.Pi * xi1
	denom := 1.0 + (a2-1.0)*xi2
	cosTheta := math.Sqrt(max(0.0, (1.0-xi2)/max(denom, 1e-12)))
	sinTheta := math.Sqrt(max(0.0, 1.0-cosTheta*cosTheta))
	return [3]float64{
		math.Cos(phi) * sinTheta,
		math.Sin(phi) * sinTheta,
		cosTheta,
	}
}

func geometrySchlickGGXIBL(ndotx, k float64) float64 {
	return ndotx / max(ndotx*(1.0-k)+k, 1e-12)
}

func geometrySmithIBL(ndotv, ndotl, k float64) float64 {
	return geometrySchlickGGXIBL(ndotv, k) * geometrySchlickGGXIBL(ndotl, k)
}

// tangentBasis builds a right-handed orthonormal basis (T, B) around unit normal N.
func tangentBasis(nx, ny, nz float64) (tx, ty, tz, bx, by, bz float64) {
	var ux, uy, uz float64
	if math.Abs(ny) < 0.999 {
		uy = 1.0
	} else {
		ux = 1.0
	}
	// T = normalize(cross(up, N))
	tx = uy*nz - uz*ny
	ty = uz*nx - ux*nz
	tz = ux*ny - uy*nx
	tLen := math.Sqrt(tx*tx + ty*ty + tz*tz)
	if tLen > 1e-12 {
		inv := 1.0 / tLen
		tx *= inv
		ty *= inv
		tz *= inv
	}
	// B = cross(N, T)
	bx = ny*tz - nz*ty
	by = nz*tx - nx*tz
	bz = nx*ty - ny*tx
	return tx, ty, tz, bx, by, bz
}

// sampleEquirectBilinear bilinearly samples an equirectangular LinearImage at world direction (dx, dy, dz),
// wrapping horizontally across longitude and clamping vertically at the poles.
func sampleEquirectBilinear(env *LinearImage, dx, dy, dz float64) [3]float32 {
	w, h := env.Width, env.Height
	phi := math.Atan2(dz, dx)
	u := 0.5 + phi/(2.0*math.Pi)
	v := math.Acos(clampF64(dy, -1.0, 1.0)) / math.Pi

	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5

	x0 := int(math.Floor(fx))
	tx := fx - float64(x0)
	x0 = ((x0 % w) + w) % w
	x1 := (x0 + 1) % w

	y0 := int(math.Floor(fy))
	ty := fy - float64(y0)
	if y0 < 0 {
		y0 = 0
		ty = 0
	} else if y0 >= h-1 {
		y0 = h - 1
		ty = 0
	}
	y1 := min(y0+1, h-1)

	i00 := (y0*w + x0) * 4
	i10 := (y0*w + x1) * 4
	i01 := (y1*w + x0) * 4
	i11 := (y1*w + x1) * 4

	w00 := float32((1.0 - tx) * (1.0 - ty))
	w10 := float32(tx * (1.0 - ty))
	w01 := float32((1.0 - tx) * ty)
	w11 := float32(tx * ty)

	return [3]float32{
		env.Pix[i00+0]*w00 + env.Pix[i10+0]*w10 + env.Pix[i01+0]*w01 + env.Pix[i11+0]*w11,
		env.Pix[i00+1]*w00 + env.Pix[i10+1]*w10 + env.Pix[i01+1]*w01 + env.Pix[i11+1]*w11,
		env.Pix[i00+2]*w00 + env.Pix[i10+2]*w10 + env.Pix[i01+2]*w01 + env.Pix[i11+2]*w11,
	}
}

// parallelRows splits [0, rows) into contiguous deterministic chunks across available CPUs.
func parallelRows(rows int, fn func(yStart, yEnd int)) {
	workers := runtime.GOMAXPROCS(0)
	if workers <= 1 || rows < 8 {
		fn(0, rows)
		return
	}
	if workers > rows {
		workers = rows
	}
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := range workers {
		y0 := (w * rows) / workers
		y1 := ((w + 1) * rows) / workers
		go func(start, end int) {
			defer wg.Done()
			fn(start, end)
		}(y0, y1)
	}
	wg.Wait()
}

// FormatSH9Summary returns a concise diagnostic string summarizing band-0 (DC) irradiance.
func FormatSH9Summary(sh SH9) string {
	return fmt.Sprintf("SH9 DC=(%.3f,%.3f,%.3f)", sh[0][0], sh[0][1], sh[0][2])
}
