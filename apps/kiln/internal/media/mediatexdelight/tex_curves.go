package mediatexdelight

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported tone-curve presets for ApplyTexCurves and ApplyTexCurvesFile.
const (
	TexCurvesPresetCustom       = "custom"
	TexCurvesPresetSCurve       = "s-curve"
	TexCurvesPresetFilmic       = "filmic"
	TexCurvesPresetFadedFilm    = "faded-film"
	TexCurvesPresetCrossProcess = "cross-process"
	TexCurvesPresetNoir         = "noir"
	TexCurvesPresetSolarize     = "solarize"
)

const (
	tcrvCurveDefaultMix = 1.0
)

// TexCurvesOptions configures ApplyTexCurves and ApplyTexCurvesFile.
// Use DefaultTexCurvesOptions when overriding Mix to 0; a bare zero-value
// TexCurvesOptions{} defaults Mix to 1.0 and Preset to "s-curve" (or "custom"
// when any control-point string is provided).
type TexCurvesOptions struct {
	Preset      string
	Points      string
	RedPoints   string
	GreenPoints string
	BluePoints  string
	Mix         float64
	MixSet      bool
}

// DefaultTexCurvesOptions returns tone-curve options with defaults explicitly set.
func DefaultTexCurvesOptions() TexCurvesOptions {
	return TexCurvesOptions{
		Preset: TexCurvesPresetSCurve,
		Mix:    tcrvCurveDefaultMix,
		MixSet: true,
	}
}

// TexCurvesReport summarizes a completed RGB tone-curve pass.
type TexCurvesReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Preset         string  `json:"preset"`
	MasterPoints   int     `json:"masterPoints"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
	ContrastBefore float64 `json:"contrastBefore"`
	ContrastAfter  float64 `json:"contrastAfter"`
}

type tcrvCurvePoint struct {
	x float64
	y float64
}

type tcrvCurveSpline struct {
	pts []tcrvCurvePoint
	m   []float64
}

type tcrvCurvePresetSpec struct {
	master []tcrvCurvePoint
	red    []tcrvCurvePoint
	green  []tcrvCurvePoint
	blue   []tcrvCurvePoint
}

type tcrvCurveResolved struct {
	preset string
	master *tcrvCurveSpline
	red    *tcrvCurveSpline
	green  *tcrvCurveSpline
	blue   *tcrvCurveSpline
	mix    float64
}

var tcrvCurveIdentityPoints = []tcrvCurvePoint{
	{x: 0.0, y: 0.0},
	{x: 1.0, y: 1.0},
}

var tcrvCurvePresets = map[string]tcrvCurvePresetSpec{
	TexCurvesPresetCustom: {
		master: tcrvCurveIdentityPoints,
	},
	TexCurvesPresetSCurve: {
		master: []tcrvCurvePoint{
			{x: 0.0, y: 0.0},
			{x: 0.25, y: 0.18},
			{x: 0.75, y: 0.84},
			{x: 1.0, y: 1.0},
		},
	},
	TexCurvesPresetFilmic: {
		master: []tcrvCurvePoint{
			{x: 0.0, y: 0.02},
			{x: 0.20, y: 0.17},
			{x: 0.50, y: 0.52},
			{x: 0.80, y: 0.82},
			{x: 1.0, y: 0.96},
		},
	},
	TexCurvesPresetFadedFilm: {
		master: []tcrvCurvePoint{
			{x: 0.0, y: 0.08},
			{x: 0.25, y: 0.25},
			{x: 0.75, y: 0.77},
			{x: 1.0, y: 0.94},
		},
		red: []tcrvCurvePoint{
			{x: 0.0, y: 0.02},
			{x: 0.50, y: 0.52},
			{x: 1.0, y: 0.98},
		},
		green: []tcrvCurvePoint{
			{x: 0.0, y: 0.01},
			{x: 0.50, y: 0.50},
			{x: 1.0, y: 0.95},
		},
		blue: []tcrvCurvePoint{
			{x: 0.0, y: 0.04},
			{x: 0.50, y: 0.46},
			{x: 1.0, y: 0.88},
		},
	},
	TexCurvesPresetCrossProcess: {
		master: []tcrvCurvePoint{
			{x: 0.0, y: 0.0},
			{x: 0.25, y: 0.20},
			{x: 0.75, y: 0.82},
			{x: 1.0, y: 1.0},
		},
		red: []tcrvCurvePoint{
			{x: 0.0, y: 0.0},
			{x: 0.25, y: 0.16},
			{x: 0.75, y: 0.88},
			{x: 1.0, y: 1.0},
		},
		green: []tcrvCurvePoint{
			{x: 0.0, y: 0.02},
			{x: 0.25, y: 0.27},
			{x: 0.75, y: 0.78},
			{x: 1.0, y: 0.98},
		},
		blue: []tcrvCurvePoint{
			{x: 0.0, y: 0.10},
			{x: 0.25, y: 0.34},
			{x: 0.75, y: 0.66},
			{x: 1.0, y: 0.86},
		},
	},
	TexCurvesPresetNoir: {
		master: []tcrvCurvePoint{
			{x: 0.0, y: 0.0},
			{x: 0.18, y: 0.04},
			{x: 0.45, y: 0.32},
			{x: 0.75, y: 0.86},
			{x: 1.0, y: 1.0},
		},
	},
	TexCurvesPresetSolarize: {
		master: []tcrvCurvePoint{
			{x: 0.0, y: 0.0},
			{x: 0.50, y: 1.0},
			{x: 1.0, y: 0.0},
		},
	},
}

// ValidateTexCurvesOptions checks opts without processing an image.
func ValidateTexCurvesOptions(opts TexCurvesOptions) error {
	_, err := tcrvCurveResolveOptions(opts)
	return err
}

// ApplyTexCurves applies master and per-channel RGB tone curves to src using
// precomputed 256-entry LUTs evaluated with Fritsch-Carlson monotonic cubic
// Hermite splines, preserving the alpha channel.
func ApplyTexCurves(src image.Image, opts TexCurvesOptions) (*image.NRGBA, TexCurvesReport, error) {
	if src == nil {
		return nil, TexCurvesReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexCurvesReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcrvCurveResolveOptions(opts)
	if err != nil {
		return nil, TexCurvesReport{}, err
	}

	lutR, lutG, lutB := tcrvCurveBuildLUTs(cfg)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	const inv255 = 1.0 / 255.0
	var (
		count      float64
		meanBefore float64
		m2Before   float64
		meanAfter  float64
		m2After    float64
	)

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			sr := in.Pix[sOff+0]
			sg := in.Pix[sOff+1]
			sb := in.Pix[sOff+2]
			sa := in.Pix[sOff+3]

			dr := lutR[sr]
			dg := lutG[sg]
			db := lutB[sb]

			out.Pix[dOff+0] = dr
			out.Pix[dOff+1] = dg
			out.Pix[dOff+2] = db
			out.Pix[dOff+3] = sa

			lBefore := (0.2126*float64(sr) + 0.7152*float64(sg) + 0.0722*float64(sb)) * inv255
			lAfter := (0.2126*float64(dr) + 0.7152*float64(dg) + 0.0722*float64(db)) * inv255

			count++
			dB := lBefore - meanBefore
			meanBefore += dB / count
			m2Before += dB * (lBefore - meanBefore)

			dA := lAfter - meanAfter
			meanAfter += dA / count
			m2After += dA * (lAfter - meanAfter)
		}
	}

	contrastBefore := math.Sqrt(m2Before / count)
	contrastAfter := math.Sqrt(m2After / count)

	report := TexCurvesReport{
		Width:          w,
		Height:         h,
		Preset:         cfg.preset,
		MasterPoints:   len(cfg.master.pts),
		MeanLumaBefore: tcrvCurveRound6(meanBefore),
		MeanLumaAfter:  tcrvCurveRound6(meanAfter),
		ContrastBefore: tcrvCurveRound6(contrastBefore),
		ContrastAfter:  tcrvCurveRound6(contrastAfter),
	}
	return out, report, nil
}

// ApplyTexCurvesFile reads an input image from inPath, applies ApplyTexCurves,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexCurvesFile(inPath, outPath string, opts TexCurvesOptions) (TexCurvesReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCurvesReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexCurvesReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcrvCurveResolveOptions(opts); err != nil {
		return TexCurvesReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexCurvesReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexCurvesReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexCurvesReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexCurves(src, opts)
	if err != nil {
		return TexCurvesReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexCurvesReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexCurvesReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcrvCurveResolveOptions(opts TexCurvesOptions) (tcrvCurveResolved, error) {
	hasCustomPoints := strings.TrimSpace(opts.Points) != "" ||
		strings.TrimSpace(opts.RedPoints) != "" ||
		strings.TrimSpace(opts.GreenPoints) != "" ||
		strings.TrimSpace(opts.BluePoints) != ""

	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		if hasCustomPoints {
			preset = TexCurvesPresetCustom
		} else {
			preset = TexCurvesPresetSCurve
		}
	}
	spec, ok := tcrvCurvePresets[preset]
	if !ok {
		return tcrvCurveResolved{}, fmt.Errorf("media: preset must be %q, %q, %q, %q, %q, %q, or %q, got %q",
			TexCurvesPresetCustom, TexCurvesPresetSCurve, TexCurvesPresetFilmic,
			TexCurvesPresetFadedFilm, TexCurvesPresetCrossProcess, TexCurvesPresetNoir,
			TexCurvesPresetSolarize, opts.Preset)
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = tcrvCurveDefaultMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return tcrvCurveResolved{}, fmt.Errorf("media: mix must be between 0 and 1, got %v", mix)
	}

	masterPts := spec.master
	if strings.TrimSpace(opts.Points) != "" {
		var err error
		masterPts, err = tcrvCurveParsePoints(opts.Points)
		if err != nil {
			return tcrvCurveResolved{}, fmt.Errorf("media: invalid master points: %w", err)
		}
	}

	redPts := spec.red
	if strings.TrimSpace(opts.RedPoints) != "" {
		var err error
		redPts, err = tcrvCurveParsePoints(opts.RedPoints)
		if err != nil {
			return tcrvCurveResolved{}, fmt.Errorf("media: invalid red points: %w", err)
		}
	}

	greenPts := spec.green
	if strings.TrimSpace(opts.GreenPoints) != "" {
		var err error
		greenPts, err = tcrvCurveParsePoints(opts.GreenPoints)
		if err != nil {
			return tcrvCurveResolved{}, fmt.Errorf("media: invalid green points: %w", err)
		}
	}

	bluePts := spec.blue
	if strings.TrimSpace(opts.BluePoints) != "" {
		var err error
		bluePts, err = tcrvCurveParsePoints(opts.BluePoints)
		if err != nil {
			return tcrvCurveResolved{}, fmt.Errorf("media: invalid blue points: %w", err)
		}
	}

	cfg := tcrvCurveResolved{
		preset: preset,
		master: tcrvCurveNewSpline(masterPts),
		mix:    mix,
	}
	if len(redPts) > 0 {
		cfg.red = tcrvCurveNewSpline(redPts)
	}
	if len(greenPts) > 0 {
		cfg.green = tcrvCurveNewSpline(greenPts)
	}
	if len(bluePts) > 0 {
		cfg.blue = tcrvCurveNewSpline(bluePts)
	}
	return cfg, nil
}

func tcrvCurveParsePoints(spec string) ([]tcrvCurvePoint, error) {
	raw := strings.Split(strings.TrimSpace(spec), ",")
	pts := make([]tcrvCurvePoint, 0, len(raw))
	for i, token := range raw {
		token = strings.TrimSpace(token)
		if token == "" {
			return nil, fmt.Errorf("empty point at index %d", i)
		}
		parts := strings.Split(token, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("point %q must be formatted as x:y", token)
		}
		x, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("invalid x coordinate in %q", token)
		}
		y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || math.IsNaN(y) || math.IsInf(y, 0) {
			return nil, fmt.Errorf("invalid y coordinate in %q", token)
		}
		if x < 0 || x > 1 {
			return nil, fmt.Errorf("x coordinate %g out of [0,1] in %q", x, token)
		}
		if y < 0 || y > 1 {
			return nil, fmt.Errorf("y coordinate %g out of [0,1] in %q", y, token)
		}
		if len(pts) > 0 && x <= pts[len(pts)-1].x {
			return nil, fmt.Errorf("x coordinates must be strictly increasing (%g <= %g)", x, pts[len(pts)-1].x)
		}
		pts = append(pts, tcrvCurvePoint{x: x, y: y})
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 control points, got %d", len(pts))
	}
	return pts, nil
}

// tcrvCurveNewSpline builds a Fritsch-Carlson monotonic cubic Hermite spline from
// validated control points with strictly increasing x coordinates.
func tcrvCurveNewSpline(pts []tcrvCurvePoint) *tcrvCurveSpline {
	n := len(pts)
	cp := make([]tcrvCurvePoint, n)
	copy(cp, pts)

	m := make([]float64, n)
	delta := make([]float64, n-1)
	for k := range n - 1 {
		delta[k] = (cp[k+1].y - cp[k].y) / (cp[k+1].x - cp[k].x)
	}

	if n == 2 {
		m[0] = delta[0]
		m[1] = delta[0]
		return &tcrvCurveSpline{pts: cp, m: m}
	}

	m[0] = delta[0]
	m[n-1] = delta[n-2]
	for k := 1; k < n-1; k++ {
		if delta[k-1]*delta[k] <= 0 {
			m[k] = 0
		} else {
			m[k] = 0.5 * (delta[k-1] + delta[k])
		}
	}

	// Fritsch-Carlson monotonicity clamp prevents overshoot between control points.
	for k := range n - 1 {
		if delta[k] == 0 {
			m[k] = 0
			m[k+1] = 0
			continue
		}
		alpha := m[k] / delta[k]
		beta := m[k+1] / delta[k]
		if alpha < 0 {
			alpha = 0
			m[k] = 0
		}
		if beta < 0 {
			beta = 0
			m[k+1] = 0
		}
		sq := alpha*alpha + beta*beta
		if sq > 9.0 {
			tau := 3.0 / math.Sqrt(sq)
			m[k] = tau * alpha * delta[k]
			m[k+1] = tau * beta * delta[k]
		}
	}

	return &tcrvCurveSpline{pts: cp, m: m}
}

func tcrvCurveEvalSpline(s *tcrvCurveSpline, x float64) float64 {
	if s == nil || len(s.pts) == 0 {
		return mediatexpack.Clamp01(x)
	}
	n := len(s.pts)
	if x <= s.pts[0].x {
		return mediatexpack.Clamp01(s.pts[0].y)
	}
	if x >= s.pts[n-1].x {
		return mediatexpack.Clamp01(s.pts[n-1].y)
	}

	// Binary search for segment [k, k+1] containing x.
	lo, hi := 0, n-2
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if s.pts[mid].x <= x {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	k := lo
	h := s.pts[k+1].x - s.pts[k].x
	t := (x - s.pts[k].x) / h
	t2 := t * t
	t3 := t2 * t

	h00 := 2.0*t3 - 3.0*t2 + 1.0
	h10 := t3 - 2.0*t2 + t
	h01 := -2.0*t3 + 3.0*t2
	h11 := t3 - t2

	y := h00*s.pts[k].y + h10*h*s.m[k] + h01*s.pts[k+1].y + h11*h*s.m[k+1]
	return mediatexpack.Clamp01(y)
}

func tcrvCurveBuildLUTs(cfg tcrvCurveResolved) (lutR, lutG, lutB [256]uint8) {
	if cfg.mix == 0 {
		for i := range 256 {
			u := uint8(i)
			lutR[i] = u
			lutG[i] = u
			lutB[i] = u
		}
		return lutR, lutG, lutB
	}

	const inv255 = 1.0 / 255.0
	invMix := 1.0 - cfg.mix
	for i := range 256 {
		x := float64(i) * inv255
		m := tcrvCurveEvalSpline(cfg.master, x)

		r := m
		if cfg.red != nil {
			r = tcrvCurveEvalSpline(cfg.red, m)
		}
		g := m
		if cfg.green != nil {
			g = tcrvCurveEvalSpline(cfg.green, m)
		}
		b := m
		if cfg.blue != nil {
			b = tcrvCurveEvalSpline(cfg.blue, m)
		}

		lutR[i] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(x*invMix + r*cfg.mix))
		lutG[i] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(x*invMix + g*cfg.mix))
		lutB[i] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(x*invMix + b*cfg.mix))
	}
	return lutR, lutG, lutB
}

func tcrvCurveRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// ToneCurve is a curve through control points in [0, 1] x [0, 1], evaluated by the monotone cubic Hermite spline that kiln texcurves applies, for callers that map a scalar rather than an image channel.
type ToneCurve struct {
	s *tcrvCurveSpline
}

// ParseToneCurve parses control points written as kiln texcurves takes them, x:y pairs separated by commas with strictly increasing x, such as "0:0,0.5:0.8,1:1".
func ParseToneCurve(spec string) (ToneCurve, error) {
	pts, err := tcrvCurveParsePoints(spec)
	if err != nil {
		return ToneCurve{}, err
	}
	return ToneCurve{s: tcrvCurveNewSpline(pts)}, nil
}

// Eval returns the curve at x, holding the end values outside the first and last control points; the zero ToneCurve is the identity clamped to [0, 1].
func (c ToneCurve) Eval(x float64) float64 {
	return tcrvCurveEvalSpline(c.s, x)
}
