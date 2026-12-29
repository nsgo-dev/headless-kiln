package mediatexwear

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexWaveType names the Blender-inspired wave geometry.
type TexWaveType string

const (
	TexWaveBands TexWaveType = "bands"
	TexWaveRings TexWaveType = "rings"
)

// TexWaveDirection names the band or ring orientation axis.
type TexWaveDirection string

const (
	TexWaveDirX        TexWaveDirection = "x"
	TexWaveDirY        TexWaveDirection = "y"
	TexWaveDirDiagonal TexWaveDirection = "diagonal"
)

// TexWaveProfile names the periodic wave transfer profile.
type TexWaveProfile string

const (
	TexWaveProfileSin      TexWaveProfile = "sin"
	TexWaveProfileSaw      TexWaveProfile = "saw"
	TexWaveProfileTriangle TexWaveProfile = "triangle"
)

const (
	DefaultTexWaveType            = TexWaveBands
	DefaultTexWaveDirection       = TexWaveDirX
	DefaultTexWaveProfile         = TexWaveProfileSin
	DefaultTexWaveWidth           = 512
	DefaultTexWaveHeight          = 512
	MinTexWaveDim                 = 16
	MaxTexWaveDim                 = 2048
	DefaultTexWaveScale           = 6
	MinTexWaveScale               = 1
	MaxTexWaveScale               = 64
	DefaultTexWaveDistortion      = 4.0
	MinTexWaveDistortion          = 0.0
	MaxTexWaveDistortion          = 32.0
	DefaultTexWaveDetail          = 3
	MinTexWaveDetail              = 1
	MaxTexWaveDetail              = 8
	DefaultTexWaveDetailScale     = 2
	MinTexWaveDetailScale         = 1
	MaxTexWaveDetailScale         = 16
	DefaultTexWaveDetailRoughness = 0.5
	MinTexWaveDetailRoughness     = 0.0
	MaxTexWaveDetailRoughness     = 1.0
	DefaultTexWavePhase           = 0.0
	DefaultTexWaveSeed            = int64(1)
	DefaultTexWaveColorA          = "#000000"
	DefaultTexWaveColorB          = "#ffffff"
)

// ListTexWaveTypes returns all supported wave types in canonical order.
func ListTexWaveTypes() []string {
	return []string{
		string(TexWaveBands),
		string(TexWaveRings),
	}
}

// ParseTexWaveType validates and normalizes a wave type name.
func ParseTexWaveType(raw string) (TexWaveType, error) {
	t := TexWaveType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TexWaveBands, TexWaveRings:
		return t, nil
	default:
		return "", fmt.Errorf("unknown gen tex wave type %q (want %s)", raw, strings.Join(ListTexWaveTypes(), ", "))
	}
}

// ListTexWaveDirections returns all supported wave directions in canonical order.
func ListTexWaveDirections() []string {
	return []string{
		string(TexWaveDirX),
		string(TexWaveDirY),
		string(TexWaveDirDiagonal),
	}
}

// ParseTexWaveDirection validates and normalizes a wave direction name.
func ParseTexWaveDirection(raw string) (TexWaveDirection, error) {
	d := TexWaveDirection(strings.ToLower(strings.TrimSpace(raw)))
	switch d {
	case TexWaveDirX, TexWaveDirY, TexWaveDirDiagonal:
		return d, nil
	default:
		return "", fmt.Errorf("unknown gen tex wave direction %q (want %s)", raw, strings.Join(ListTexWaveDirections(), ", "))
	}
}

// ListTexWaveProfiles returns all supported wave profiles in canonical order.
func ListTexWaveProfiles() []string {
	return []string{
		string(TexWaveProfileSin),
		string(TexWaveProfileSaw),
		string(TexWaveProfileTriangle),
	}
}

// ParseTexWaveProfile validates and normalizes a wave profile name.
func ParseTexWaveProfile(raw string) (TexWaveProfile, error) {
	p := TexWaveProfile(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexWaveProfileSin, TexWaveProfileSaw, TexWaveProfileTriangle:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex wave profile %q (want %s)", raw, strings.Join(ListTexWaveProfiles(), ", "))
	}
}

// TexWaveOptions configures GenerateTexWave and GenerateTexWaveFile.
type TexWaveOptions struct {
	Type            TexWaveType
	Direction       TexWaveDirection
	Profile         TexWaveProfile
	Width           int
	Height          int
	Scale           int
	Distortion      float64
	Detail          int
	DetailScale     int
	DetailRoughness float64
	Phase           float64
	Seed            int64
	ColorA          string
	ColorB          string
	Invert          bool
}

// DefaultTexWaveOptions returns TexWaveOptions populated with defaults.
func DefaultTexWaveOptions() TexWaveOptions {
	return TexWaveOptions{
		Type:            DefaultTexWaveType,
		Direction:       DefaultTexWaveDirection,
		Profile:         DefaultTexWaveProfile,
		Width:           DefaultTexWaveWidth,
		Height:          DefaultTexWaveHeight,
		Scale:           DefaultTexWaveScale,
		Distortion:      DefaultTexWaveDistortion,
		Detail:          DefaultTexWaveDetail,
		DetailScale:     DefaultTexWaveDetailScale,
		DetailRoughness: DefaultTexWaveDetailRoughness,
		Phase:           DefaultTexWavePhase,
		Seed:            DefaultTexWaveSeed,
		ColorA:          DefaultTexWaveColorA,
		ColorB:          DefaultTexWaveColorB,
		Invert:          false,
	}
}

// TexWaveReport summarizes a generated 2D-periodic wave texture.
type TexWaveReport struct {
	Output          string  `json:"output,omitempty"`
	Type            string  `json:"type"`
	Direction       string  `json:"direction"`
	Profile         string  `json:"profile"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Scale           int     `json:"scale"`
	Distortion      float64 `json:"distortion"`
	Detail          int     `json:"detail"`
	DetailScale     int     `json:"detailScale"`
	DetailRoughness float64 `json:"detailRoughness"`
	Phase           float64 `json:"phase"`
	Seed            int64   `json:"seed"`
	MeanLuma        float64 `json:"meanLuma"`
	HorizSeamMAE    float64 `json:"horizSeamMAE"`
	VertSeamMAE     float64 `json:"vertSeamMAE"`
	SeamMAE         float64 `json:"seamMAE"`
}

// GenerateTexWave synthesizes a strictly 2D-periodic wave texture inspired by Blender's ShaderNodeTexWave.
func GenerateTexWave(opts TexWaveOptions) (*image.NRGBA, TexWaveReport, error) {
	waveType := opts.Type
	if strings.TrimSpace(string(waveType)) == "" {
		waveType = DefaultTexWaveType
	}
	waveType, err := ParseTexWaveType(string(waveType))
	if err != nil {
		return nil, TexWaveReport{}, fmt.Errorf("media: %w", err)
	}

	dir := opts.Direction
	if strings.TrimSpace(string(dir)) == "" {
		dir = DefaultTexWaveDirection
	}
	dir, err = ParseTexWaveDirection(string(dir))
	if err != nil {
		return nil, TexWaveReport{}, fmt.Errorf("media: %w", err)
	}

	profile := opts.Profile
	if strings.TrimSpace(string(profile)) == "" {
		profile = DefaultTexWaveProfile
	}
	profile, err = ParseTexWaveProfile(string(profile))
	if err != nil {
		return nil, TexWaveReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexWaveWidth
	}
	if w < MinTexWaveDim || w > MaxTexWaveDim {
		return nil, TexWaveReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexWaveDim, MaxTexWaveDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexWaveHeight
	}
	if h < MinTexWaveDim || h > MaxTexWaveDim {
		return nil, TexWaveReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexWaveDim, MaxTexWaveDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexWaveScale
	}
	if scale < MinTexWaveScale || scale > MaxTexWaveScale {
		return nil, TexWaveReport{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexWaveScale, MaxTexWaveScale, scale)
	}

	distortion := opts.Distortion
	if math.IsNaN(distortion) || math.IsInf(distortion, 0) || distortion < MinTexWaveDistortion || distortion > MaxTexWaveDistortion {
		return nil, TexWaveReport{}, fmt.Errorf("media: distortion must be between %g and %g, got %v", MinTexWaveDistortion, MaxTexWaveDistortion, distortion)
	}

	detail := opts.Detail
	if detail == 0 {
		detail = DefaultTexWaveDetail
	}
	if detail < MinTexWaveDetail || detail > MaxTexWaveDetail {
		return nil, TexWaveReport{}, fmt.Errorf("media: detail must be between %d and %d, got %d", MinTexWaveDetail, MaxTexWaveDetail, detail)
	}

	detailScale := opts.DetailScale
	if detailScale == 0 {
		detailScale = DefaultTexWaveDetailScale
	}
	if detailScale < MinTexWaveDetailScale || detailScale > MaxTexWaveDetailScale {
		return nil, TexWaveReport{}, fmt.Errorf("media: detail-scale must be between %d and %d, got %d", MinTexWaveDetailScale, MaxTexWaveDetailScale, detailScale)
	}

	detailRoughness := opts.DetailRoughness
	if math.IsNaN(detailRoughness) || math.IsInf(detailRoughness, 0) || detailRoughness < MinTexWaveDetailRoughness || detailRoughness > MaxTexWaveDetailRoughness {
		return nil, TexWaveReport{}, fmt.Errorf("media: detail-roughness must be between %g and %g, got %v", MinTexWaveDetailRoughness, MaxTexWaveDetailRoughness, detailRoughness)
	}

	phase := opts.Phase
	if math.IsNaN(phase) || math.IsInf(phase, 0) {
		return nil, TexWaveReport{}, fmt.Errorf("media: phase must be finite, got %v", phase)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexWaveSeed
	}

	colAStr := strings.TrimSpace(opts.ColorA)
	if colAStr == "" {
		colAStr = DefaultTexWaveColorA
	}
	colA, err := twavParseHexRGB(colAStr)
	if err != nil {
		return nil, TexWaveReport{}, diag.Usagef("-color1: %v", err)
	}

	colBStr := strings.TrimSpace(opts.ColorB)
	if colBStr == "" {
		colBStr = DefaultTexWaveColorB
	}
	colB, err := twavParseHexRGB(colBStr)
	if err != nil {
		return nil, TexWaveReport{}, diag.Usagef("-color2: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	lumaSum := 0.0
	for y := range h {
		v := float64(y) * invH
		rowOff := y * img.Stride
		for x := range w {
			u := float64(x) * invW
			val := twavEval(waveType, dir, profile, u, v, scale, distortion, detail, detailScale, detailRoughness, phase, seed)
			if opts.Invert {
				val = 1.0 - val
			}

			r8 := twavQuantizeU8(twavLerp(colA[0], colB[0], val))
			g8 := twavQuantizeU8(twavLerp(colA[1], colB[1], val))
			b8 := twavQuantizeU8(twavLerp(colA[2], colB[2], val))

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hSeam, vSeam := twavSeamMAE(img)
	report := TexWaveReport{
		Type:            string(waveType),
		Direction:       string(dir),
		Profile:         string(profile),
		Width:           w,
		Height:          h,
		Scale:           scale,
		Distortion:      distortion,
		Detail:          detail,
		DetailScale:     detailScale,
		DetailRoughness: detailRoughness,
		Phase:           phase,
		Seed:            seed,
		MeanLuma:        lumaSum / float64(w*h),
		HorizSeamMAE:    hSeam,
		VertSeamMAE:     vSeam,
		SeamMAE:         0.5 * (hSeam + vSeam),
	}
	return img, report, nil
}

// GenerateTexWaveFile generates a 2D-periodic wave texture and writes it atomically as PNG.
func GenerateTexWaveFile(outPath string, opts TexWaveOptions) (TexWaveReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWaveReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexWave(opts)
	if err != nil {
		return TexWaveReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexWaveReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexWaveReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// twavEval evaluates the strictly 2D-periodic wave height in [0, 1] at normalized torus coordinates (u, v).
func twavEval(
	waveType TexWaveType,
	dir TexWaveDirection,
	profile TexWaveProfile,
	u, v float64,
	scale int,
	distortion float64,
	detail, detailScale int,
	detailRoughness, phase float64,
	seed int64,
) float64 {
	var coord float64
	switch waveType {
	case TexWaveRings:
		// C-infinity periodic radial distance on the [0,1)^2 torus, centered at (0.5, 0.5).
		cx := 0.5 * (1.0 + math.Cos(2.0*math.Pi*u))
		cy := 0.5 * (1.0 + math.Cos(2.0*math.Pi*v))
		switch dir {
		case TexWaveDirX:
			coord = math.Sqrt(0.35*cx + cy)
		case TexWaveDirY:
			coord = math.Sqrt(cx + 0.35*cy)
		default: // TexWaveDirDiagonal (isotropic rings)
			coord = math.Sqrt(cx + cy)
		}
	default: // TexWaveBands
		switch dir {
		case TexWaveDirY:
			coord = v
		case TexWaveDirDiagonal:
			coord = u + v
		default: // TexWaveDirX
			coord = u
		}
	}

	n := coord*float64(scale)*2.0*math.Pi + phase
	if distortion > 0 {
		baseFreq := scale * detailScale
		if baseFreq < 1 {
			baseFreq = 1
		}
		turb := twavFBM2D(u, v, baseFreq, detail, detailRoughness, seed)
		n += distortion * (turb*2.0 - 1.0)
	}

	return twavProfile(profile, n)
}

func twavProfile(profile TexWaveProfile, p float64) float64 {
	switch profile {
	case TexWaveProfileSaw:
		// Shift by half a cycle so phase=0 keeps the sawtooth ramp continuous across tile borders.
		t := p/(2.0*math.Pi) + 0.5
		return twavClamp01(t - math.Floor(t))
	case TexWaveProfileTriangle:
		t := p / (2.0 * math.Pi)
		f := t - math.Floor(t)
		return twavClamp01(1.0 - math.Abs(2.0*f-1.0))
	default: // TexWaveProfileSin
		return twavClamp01(0.5 + 0.5*math.Sin(p))
	}
}

// twavPerlin2D evaluates strictly 2D-periodic gradient Perlin noise with integer periods (px, py).
func twavPerlin2D(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := twavMod(ix, px)
	x1 := twavMod(ix+1, px)
	y0 := twavMod(iy, py)
	y1 := twavMod(iy+1, py)

	n00 := twavGradDot(x0, y0, tx, ty, seed)
	n10 := twavGradDot(x1, y0, tx-1.0, ty, seed)
	n01 := twavGradDot(x0, y1, tx, ty-1.0, seed)
	n11 := twavGradDot(x1, y1, tx-1.0, ty-1.0, seed)

	top := n00 + (n10-n00)*sx
	bot := n01 + (n11-n01)*sx
	val := top + (bot-top)*sy
	return twavClamp01(0.5 + val*0.7071067811865476)
}

func twavGradDot(cx, cy int, dx, dy float64, seed int64) float64 {
	angle := twavHash2F(cx, cy, seed) * 2.0 * math.Pi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// twavFBM2D computes strictly 2D-periodic multi-octave fBM noise using integer frequency doubling.
func twavFBM2D(u, v float64, baseFreq, octaves int, roughness float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := baseFreq
	for o := range octaves {
		sum += amp * twavPerlin2D(u, v, freq, freq, seed+int64(o)*1009)
		norm += amp
		freq *= 2
		amp *= roughness
	}
	if norm == 0 {
		return 0.5
	}
	return twavClamp01(sum / norm)
}

// twavSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func twavSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// twavParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func twavParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

// twavHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func twavHash2F(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twavMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twavClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twavLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twavQuantizeU8(v float64) uint8 {
	return uint8(math.Round(twavClamp01(v) * 255.0))
}
