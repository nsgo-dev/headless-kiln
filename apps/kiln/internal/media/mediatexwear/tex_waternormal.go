package mediatexwear

import (
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	twnmDefaultSize      = 256
	twnmMinSize          = 32
	twnmMaxSize          = 2048
	twnmDefaultPreset    = "ocean"
	twnmDefaultWaves     = 12
	twnmMinWaves         = 2
	twnmMaxWaves         = 48
	twnmDefaultStrength  = 1.0
	twnmDefaultWindAngle = 30.0
	twnmDefaultPhase     = 0.0
	twnmDefaultSeed      = int64(1)
	twnmTwoPi            = 2.0 * math.Pi
)

// TexWaterNormalOptions configures TexWaterNormal and TexWaterNormalFile.
type TexWaterNormalOptions struct {
	Size      int
	Preset    string
	Waves     int
	Strength  float64
	WindAngle float64
	Phase     float64
	FlipY     bool
	Seed      int64
}

// DefaultTexWaterNormalOptions returns TexWaterNormalOptions populated with defaults.
func DefaultTexWaterNormalOptions() TexWaterNormalOptions {
	return TexWaterNormalOptions{
		Size:      twnmDefaultSize,
		Preset:    twnmDefaultPreset,
		Waves:     twnmDefaultWaves,
		Strength:  twnmDefaultStrength,
		WindAngle: twnmDefaultWindAngle,
		Phase:     twnmDefaultPhase,
		FlipY:     false,
		Seed:      twnmDefaultSeed,
	}
}

// TexWaterNormalReport summarizes a synthesized seamless water normal map.
type TexWaterNormalReport struct {
	Output    string  `json:"output,omitempty"`
	Size      int     `json:"size"`
	Preset    string  `json:"preset"`
	Waves     int     `json:"waves"`
	Strength  float64 `json:"strength"`
	Phase     float64 `json:"phase"`
	FlipY     bool    `json:"flipY"`
	Seed      int64   `json:"seed"`
	AvgZ      float64 `json:"avgZ"`
	MaxSlope  float64 `json:"maxSlope"`
	SeamError float64 `json:"seamError"`
}

type twnmWave struct {
	kx        float64
	ky        float64
	dirX      float64
	dirY      float64
	freq      float64
	phi       float64
	slopeAmp  float64
	sharpness float64
}

type twnmDrop struct {
	cx       float64
	cy       float64
	t0       float64
	rMax     float64
	ringFreq float64
	amp      float64
}

type twnmRNG struct {
	state uint64
}

func twnmNewRNG(seed int64, salt uint64) *twnmRNG {
	s := uint64(seed) ^ salt
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &twnmRNG{state: s}
}

func (r *twnmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *twnmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *twnmRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

// TexWaterNormal synthesizes a mathematically seamless, loop-animatable
// tangent-space RGB water normal map (A=255) using exact analytical wave
// derivatives.
func TexWaterNormal(opts TexWaterNormalOptions) (*image.NRGBA, TexWaterNormalReport, error) {
	preset, phase, err := twnmValidateOptions(opts)
	if err != nil {
		return nil, TexWaterNormalReport{}, err
	}

	size := opts.Size
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	var waves []twnmWave
	var drops []twnmDrop
	if preset == "rain" {
		drops = twnmBuildDrops(opts.Waves, opts.Seed)
	} else {
		waves = twnmBuildWaves(preset, opts.Waves, opts.WindAngle, opts.Seed)
	}

	invSize := 1.0 / float64(size)
	var sumZ float64
	var maxSlope float64

	for y := range size {
		v := float64(y) * invSize
		rowOff := y * img.Stride
		for x := range size {
			u := float64(x) * invSize

			var gx, gy float64
			if preset == "rain" {
				gx, gy = twnmEvalDropsGrad(drops, u, v, phase)
			} else {
				gx, gy = twnmEvalWavesGrad(waves, u, v, phase)
			}

			sx := gx * opts.Strength
			sy := gy * opts.Strength
			slope := math.Hypot(sx, sy)
			if slope > maxSlope {
				maxSlope = slope
			}

			nx := -sx
			ny := -sy
			if opts.FlipY {
				ny = -ny
			}
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			sumZ += nz

			off := rowOff + x*4
			img.Pix[off+0] = twnmEncodeChannel(nx)
			img.Pix[off+1] = twnmEncodeChannel(ny)
			img.Pix[off+2] = twnmEncodeChannel(nz)
			img.Pix[off+3] = 255
		}
	}

	totalPixels := float64(size * size)
	seamErr := twnmComputeSeamError(img)

	report := TexWaterNormalReport{
		Size:      size,
		Preset:    preset,
		Waves:     opts.Waves,
		Strength:  opts.Strength,
		Phase:     twnmRound6(phase),
		FlipY:     opts.FlipY,
		Seed:      opts.Seed,
		AvgZ:      twnmRound6(sumZ / totalPixels),
		MaxSlope:  twnmRound6(maxSlope),
		SeamError: twnmRound6(seamErr),
	}
	return img, report, nil
}

// TexWaterNormalFile synthesizes a seamless water normal map with
// TexWaterNormal and writes the opaque RGB result to outPath.
func TexWaterNormalFile(outPath string, opts TexWaterNormalOptions) (TexWaterNormalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWaterNormalReport{}, fmt.Errorf("media: output path is empty")
	}
	if err := twnmCheckOutputExt(outPath); err != nil {
		return TexWaterNormalReport{}, err
	}

	img, report, err := TexWaterNormal(opts)
	if err != nil {
		return TexWaterNormalReport{}, err
	}
	if err := twnmWriteImage(outPath, img); err != nil {
		return TexWaterNormalReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func twnmValidateOptions(opts TexWaterNormalOptions) (string, float64, error) {
	if opts.Size < twnmMinSize || opts.Size > twnmMaxSize {
		return "", 0, fmt.Errorf("media: size must be between %d and %d, got %d", twnmMinSize, twnmMaxSize, opts.Size)
	}
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	switch preset {
	case "ocean", "pond", "rain", "river":
	default:
		return "", 0, fmt.Errorf("media: unknown water normal preset %q (want ocean, pond, rain, river)", opts.Preset)
	}
	if opts.Waves < twnmMinWaves || opts.Waves > twnmMaxWaves {
		return "", 0, fmt.Errorf("media: waves must be between %d and %d, got %d", twnmMinWaves, twnmMaxWaves, opts.Waves)
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength <= 0.0 {
		return "", 0, fmt.Errorf("media: strength must be finite and > 0, got %v", opts.Strength)
	}
	if math.IsNaN(opts.WindAngle) || math.IsInf(opts.WindAngle, 0) {
		return "", 0, fmt.Errorf("media: wind-angle must be finite, got %v", opts.WindAngle)
	}
	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return "", 0, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}
	phase := twnmWrapUnit(opts.Phase)
	return preset, phase, nil
}

func twnmWrapUnit(v float64) float64 {
	w := v - math.Floor(v)
	if w >= 1.0 || w <= 0.0 {
		return 0.0
	}
	return w
}

func twnmBuildWaves(preset string, count int, windAngleDeg float64, seed int64) []twnmWave {
	var salt uint64
	switch preset {
	case "ocean":
		salt = 0x517cc1b727220a95
	case "pond":
		salt = 0x2545f4914f6cdd1d
	case "river":
		salt = 0x94d049bb133111eb
	}
	rng := twnmNewRNG(seed, salt)
	windRad := windAngleDeg * math.Pi / 180.0
	windX := math.Cos(windRad)
	windY := math.Sin(windRad)
	perpX := -windY
	perpY := windX

	waves := make([]twnmWave, 0, count)
	normScale := 1.0 / math.Sqrt(float64(count))

	for i := range count {
		t := float64(i) / float64(count)
		var kx, ky int
		var slopeAmp float64
		var sharpness float64
		var freq int

		switch preset {
		case "ocean":
			if t < 0.65 {
				// Primary wind-aligned Gerstner swells with sharp trochoidal crests.
				spread := rng.rangeFloat(-0.62, 0.62)
				ang := windRad + spread
				mag := rng.rangeFloat(1.4, 5.5)
				kx, ky = twnmRoundNonZeroWaveVec(math.Cos(ang)*mag, math.Sin(ang)*mag, windX, windY)
				k := math.Hypot(float64(kx), float64(ky))
				slopeAmp = 0.72 * normScale * (1.25 / math.Pow(k, 0.35))
				sharpness = rng.rangeFloat(1.8, 2.5)
				freq = max(1, int(math.Round(math.Sqrt(k))))
			} else {
				// Secondary high-frequency capillary ripples.
				spread := rng.rangeFloat(-1.35, 1.35)
				ang := windRad + spread
				mag := rng.rangeFloat(4.5, 9.5)
				kx, ky = twnmRoundNonZeroWaveVec(math.Cos(ang)*mag, math.Sin(ang)*mag, windX, windY)
				k := math.Hypot(float64(kx), float64(ky))
				slopeAmp = 0.34 * normScale * (1.2 / math.Pow(k, 0.45))
				sharpness = 1.2
				freq = max(1, int(math.Round(math.Sqrt(k)*1.3)))
			}

		case "pond":
			// Soft omnidirectional isotropic capillary ripples.
			ang := twnmTwoPi*(float64(i)+rng.Float64()*0.8)/float64(count) + windRad*0.1
			mag := rng.rangeFloat(2.0, 8.0)
			kx, ky = twnmRoundNonZeroWaveVec(math.Cos(ang)*mag, math.Sin(ang)*mag, math.Cos(ang), math.Sin(ang))
			k := math.Hypot(float64(kx), float64(ky))
			slopeAmp = 0.46 * normScale * (1.3 / math.Pow(k, 0.4))
			sharpness = 1.0
			freq = max(1, int(math.Round(math.Sqrt(k))))

		case "river":
			// Strongly anisotropic current ripples stretched along WindAngle.
			if t < 0.70 {
				along := rng.rangeFloat(1.0, 3.5)
				across := rng.rangeFloat(3.5, 9.5)
				if rng.Float64() < 0.5 {
					across = -across
				}
				fx := windX*along + perpX*across
				fy := windY*along + perpY*across
				kx, ky = twnmRoundNonZeroWaveVec(fx, fy, windX, windY)
				k := math.Hypot(float64(kx), float64(ky))
				slopeAmp = 0.65 * normScale * (1.3 / math.Pow(k, 0.38))
				sharpness = 1.35
				freq = max(1, int(math.Round(along)))
			} else {
				along := rng.rangeFloat(3.0, 7.5)
				across := rng.rangeFloat(-2.5, 2.5)
				fx := windX*along + perpX*across
				fy := windY*along + perpY*across
				kx, ky = twnmRoundNonZeroWaveVec(fx, fy, windX, windY)
				k := math.Hypot(float64(kx), float64(ky))
				slopeAmp = 0.48 * normScale * (1.2 / math.Pow(k, 0.4))
				sharpness = 1.5
				freq = max(1, int(math.Round(along*0.8)))
			}
		}

		k := math.Hypot(float64(kx), float64(ky))
		waves = append(waves, twnmWave{
			kx:        float64(kx),
			ky:        float64(ky),
			dirX:      float64(kx) / k,
			dirY:      float64(ky) / k,
			freq:      float64(freq),
			phi:       rng.rangeFloat(0, twnmTwoPi),
			slopeAmp:  slopeAmp,
			sharpness: sharpness,
		})
	}
	return waves
}

func twnmRoundNonZeroWaveVec(fx, fy, fallbackX, fallbackY float64) (int, int) {
	kx := int(math.Round(fx))
	ky := int(math.Round(fy))
	if kx == 0 && ky == 0 {
		if math.Abs(fallbackX) >= math.Abs(fallbackY) {
			if fallbackX >= 0 {
				kx = 1
			} else {
				kx = -1
			}
		} else {
			if fallbackY >= 0 {
				ky = 1
			} else {
				ky = -1
			}
		}
	}
	return kx, ky
}

func twnmEvalWavesGrad(waves []twnmWave, u, v, phase float64) (float64, float64) {
	var gx, gy float64
	for i := range waves {
		w := &waves[i]
		theta := twnmTwoPi*(w.kx*u+w.ky*v-w.freq*phase) + w.phi
		var deriv float64
		if w.sharpness <= 1.0 {
			deriv = math.Cos(theta)
		} else {
			s := 0.5 * (math.Sin(theta) + 1.0)
			if s > 0.0 {
				deriv = w.sharpness * math.Pow(s, w.sharpness-1.0) * math.Cos(theta)
			}
		}
		mag := w.slopeAmp * deriv
		gx += mag * w.dirX
		gy += mag * w.dirY
	}
	return gx, gy
}

func twnmBuildDrops(count int, seed int64) []twnmDrop {
	rng := twnmNewRNG(seed, 0xd6e8feb86659fd93)
	drops := make([]twnmDrop, 0, count)
	normScale := 1.0 / math.Sqrt(float64(count))

	for i := range count {
		// Stratified start phase so ripples are active throughout the entire [0, 1) loop.
		t0 := twnmWrapUnit((float64(i) + rng.Float64()*0.75) / float64(count))
		rMax := rng.rangeFloat(0.18, 0.34)
		ringFreq := rng.rangeFloat(2.2, 3.8)
		// Scale height amplitude so dh/dr is independent of rMax and balanced across drop counts.
		amp := 0.045 * rMax * normScale * rng.rangeFloat(0.85, 1.15)
		drops = append(drops, twnmDrop{
			cx:       rng.Float64(),
			cy:       rng.Float64(),
			t0:       t0,
			rMax:     rMax,
			ringFreq: ringFreq,
			amp:      amp,
		})
	}
	return drops
}

func twnmEvalDropsGrad(drops []twnmDrop, u, v, phase float64) (float64, float64) {
	var gx, gy float64
	for i := range drops {
		d := &drops[i]
		age := twnmWrapUnit(phase - d.t0)
		env := math.Sin(math.Pi * age)
		if env <= 1e-6 {
			continue
		}

		du := u - d.cx
		if du > 0.5 {
			du -= 1.0
		} else if du < -0.5 {
			du += 1.0
		}
		dv := v - d.cy
		if dv > 0.5 {
			dv -= 1.0
		} else if dv < -0.5 {
			dv += 1.0
		}

		r2 := du*du + dv*dv
		if r2 >= d.rMax*d.rMax {
			continue
		}
		r := math.Sqrt(r2)
		q := r / d.rMax

		// Smooth cosine taper with zero value and zero derivative at r = rMax.
		taper := 0.5 * (1.0 + math.Cos(math.Pi*q))
		dTaper := -0.5 * (math.Pi / d.rMax) * math.Sin(math.Pi*q)

		// Expanding Gaussian wave packet centered at front = age * rMax.
		front := age * d.rMax
		width := 0.24 * d.rMax
		delta := r - front
		normDelta := delta / width
		gauss := math.Exp(-0.5 * normDelta * normDelta)
		dGauss := gauss * (-normDelta / width)

		omega := twnmTwoPi * d.ringFreq / d.rMax
		arg := omega * delta
		osc := math.Cos(arg)
		dOsc := -omega * math.Sin(arg)

		dhdr := d.amp * env * (dTaper*gauss*osc + taper*dGauss*osc + taper*gauss*dOsc)
		rSafe := math.Sqrt(r2 + 1e-5)
		gx += dhdr * (du / rSafe)
		gy += dhdr * (dv / rSafe)
	}
	return gx, gy
}

func twnmComputeSeamError(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0.0
	}

	var hDiff float64
	for y := range h {
		oL := y * img.Stride
		oR := oL + (w-1)*4
		hDiff += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hDiff += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hDiff += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	hMean := hDiff / (3.0 * 255.0 * float64(h))

	var vDiff float64
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vDiff += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vDiff += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vDiff += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vMean := vDiff / (3.0 * 255.0 * float64(w))

	return 0.5 * (hMean + vMean)
}

func twnmEncodeChannel(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v*0.5+0.5) * 255.0))
}

func twnmCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func twnmWriteImage(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	default:
		return mediaexr.WritePNG(path, img)
	}
}

func twnmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
