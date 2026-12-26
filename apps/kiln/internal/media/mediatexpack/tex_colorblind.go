package mediatexpack

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Supported color vision deficiency types for TexColorBlind and TexColorBlindFile.
const (
	// TexColorBlindTypeProtanopia simulates L-cone (red-blind) dichromacy.
	TexColorBlindTypeProtanopia = "protanopia"
	// TexColorBlindTypeDeuteranopia simulates M-cone (green-blind) dichromacy.
	TexColorBlindTypeDeuteranopia = "deuteranopia"
	// TexColorBlindTypeTritanopia simulates S-cone (blue-blind) dichromacy.
	TexColorBlindTypeTritanopia = "tritanopia"
	// TexColorBlindTypeAchromatopsia simulates full rod monochromacy (Rec.709 linear luminance).
	TexColorBlindTypeAchromatopsia = "achromatopsia"
)

// Supported processing modes for TexColorBlind and TexColorBlindFile.
const (
	// TexColorBlindModeSimulate previews how an image appears under the selected CVD.
	TexColorBlindModeSimulate = "simulate"
	// TexColorBlindModeDaltonize redistributes lost color-channel error to improve separability.
	TexColorBlindModeDaltonize = "daltonize"
)

const tcbdDefaultSeverity = 1.0

// TexColorBlindOptions configures TexColorBlind and TexColorBlindFile.
// Use DefaultTexColorBlindOptions when overriding non-zero defaults to zero
// (such as Severity: 0); a zero-value TexColorBlindOptions{} applies all
// defaults (Type="deuteranopia", Mode="simulate", Severity=1.0).
type TexColorBlindOptions struct {
	Type        string
	Mode        string
	Severity    float64
	SeveritySet bool
}

// DefaultTexColorBlindOptions returns color-blindness options with all defaults explicitly set.
func DefaultTexColorBlindOptions() TexColorBlindOptions {
	return TexColorBlindOptions{
		Type:        TexColorBlindTypeDeuteranopia,
		Mode:        TexColorBlindModeSimulate,
		Severity:    tcbdDefaultSeverity,
		SeveritySet: true,
	}
}

// TexColorBlindReport summarizes a completed color-blindness simulation or Daltonization pass.
type TexColorBlindReport struct {
	Input        string  `json:"input,omitempty"`
	Output       string  `json:"output,omitempty"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Type         string  `json:"type"`
	Mode         string  `json:"mode"`
	Severity     float64 `json:"severity"`
	MeanRGBDelta float64 `json:"meanRGBDelta"`
	MaxRGBDelta  float64 `json:"maxRGBDelta"`
}

type tcbdMat3 [3][3]float64

type tcbdResolved struct {
	cvdType  string
	mode     string
	severity float64
}

// Linear-RGB 3x3 simulation matrices (IEC 61966-2-1 linear sRGB).
// Every row sums to 1.0 so neutral grays remain neutral.
var (
	// Viénot, Brettel & Mollon (1999) linear sRGB protanopia matrix.
	tcbdMatProtanopia = tcbdMat3{
		{0.152286, 1.052583, -0.204869},
		{0.114503, 0.786281, 0.099216},
		{-0.003882, -0.048116, 1.051998},
	}

	// Viénot, Brettel & Mollon (1999) linear sRGB deuteranopia matrix.
	tcbdMatDeuteranopia = tcbdMat3{
		{0.367322, 0.860646, -0.227968},
		{0.280085, 0.672501, 0.047414},
		{-0.011820, 0.042940, 0.968880},
	}

	// Machado, Oliveira & Fernandes (2009) / Brettel linear sRGB tritanopia matrix.
	tcbdMatTritanopia = tcbdMat3{
		{1.255528, -0.076749, -0.178779},
		{-0.078411, 0.930809, 0.147602},
		{0.004733, 0.691367, 0.303900},
	}

	// Rec.709 linear luminance for rod monochromacy (achromatopsia).
	tcbdMatAchromatopsia = tcbdMat3{
		{0.2126, 0.7152, 0.0722},
		{0.2126, 0.7152, 0.0722},
		{0.2126, 0.7152, 0.0722},
	}

	// Daltonize error-redistribution matrices: out = orig + corr * (orig - sim) * severity.
	// Red-green deficiencies redistribute lost red/green error into green and blue channels.
	tcbdCorrRedGreen = tcbdMat3{
		{0.0, 0.0, 0.0},
		{0.7, 1.0, 0.0},
		{0.7, 0.0, 1.0},
	}

	// Tritanopia redistributes lost blue error into red and green channels.
	tcbdCorrTritanopia = tcbdMat3{
		{1.0, 0.0, 0.7},
		{0.0, 1.0, 0.7},
		{0.0, 0.0, 0.0},
	}

	// Achromatopsia cross-shifts chromatic error across channels to separate luminance.
	tcbdCorrAchromatopsia = tcbdMat3{
		{0.0, 0.7, 0.0},
		{0.0, 0.0, 0.7},
		{0.7, 0.0, 0.0},
	}
)

// ParseTexColorBlindType validates and normalizes a -type value.
func ParseTexColorBlindType(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		return TexColorBlindTypeDeuteranopia, nil
	}
	switch t {
	case TexColorBlindTypeProtanopia,
		TexColorBlindTypeDeuteranopia,
		TexColorBlindTypeTritanopia,
		TexColorBlindTypeAchromatopsia:
		return t, nil
	default:
		return "", fmt.Errorf("media: type must be %q, %q, %q, or %q, got %q",
			TexColorBlindTypeProtanopia, TexColorBlindTypeDeuteranopia,
			TexColorBlindTypeTritanopia, TexColorBlindTypeAchromatopsia, raw)
	}
}

// ParseTexColorBlindMode validates and normalizes a -mode value.
func ParseTexColorBlindMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexColorBlindModeSimulate, nil
	}
	switch m {
	case TexColorBlindModeSimulate, TexColorBlindModeDaltonize:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q or %q, got %q",
			TexColorBlindModeSimulate, TexColorBlindModeDaltonize, raw)
	}
}

// TexColorBlind simulates color vision deficiency or applies Daltonize correction
// in IEC 61966-2-1 linear RGB while preserving the alpha channel untouched.
func TexColorBlind(img image.Image, opts TexColorBlindOptions) (*image.NRGBA, TexColorBlindReport, error) {
	if img == nil {
		return nil, TexColorBlindReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tcbdResolveOptions(opts)
	if err != nil {
		return nil, TexColorBlindReport{}, err
	}

	in := InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexColorBlindReport{}, fmt.Errorf("media: input image is empty (%dx%d)", w, h)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if cfg.severity == 0 {
		copy(out.Pix, in.Pix)
		return out, TexColorBlindReport{
			Width:        w,
			Height:       h,
			Type:         cfg.cvdType,
			Mode:         cfg.mode,
			Severity:     0,
			MeanRGBDelta: 0,
			MaxRGBDelta:  0,
		}, nil
	}

	simMat := tcbdSimMatrix(cfg.cvdType)
	sevMat := tcbdLerpIdentity(simMat, cfg.severity)
	corrMat := tcbdCorrMatrix(cfg.cvdType)
	daltonize := cfg.mode == TexColorBlindModeDaltonize

	var srgbLUT [256]float64
	for i := range 256 {
		srgbLUT[i] = tcbdSRGBToLinear(float64(i) / 255.0)
	}

	var sumDelta, maxDelta float64
	for y := range h {
		inRow := y * in.Stride
		outRow := y * out.Stride
		for x := range w {
			sOff := inRow + x*4
			dOff := outRow + x*4

			inR := in.Pix[sOff+0]
			inG := in.Pix[sOff+1]
			inB := in.Pix[sOff+2]
			inA := in.Pix[sOff+3]

			lr := srgbLUT[inR]
			lg := srgbLUT[inG]
			lb := srgbLUT[inB]

			var or, og, ob float64
			if daltonize {
				sr, sg, sb := tcbdMulMat3(simMat, lr, lg, lb)
				sr = tcbdClamp01(sr)
				sg = tcbdClamp01(sg)
				sb = tcbdClamp01(sb)

				er := lr - sr
				eg := lg - sg
				eb := lb - sb

				cr, cg, cb := tcbdMulMat3(corrMat, er, eg, eb)
				or = tcbdClamp01(lr + cr*cfg.severity)
				og = tcbdClamp01(lg + cg*cfg.severity)
				ob = tcbdClamp01(lb + cb*cfg.severity)
			} else {
				sr, sg, sb := tcbdMulMat3(sevMat, lr, lg, lb)
				or = tcbdClamp01(sr)
				og = tcbdClamp01(sg)
				ob = tcbdClamp01(sb)
			}

			outR := tcbdLinearToU8(or)
			outG := tcbdLinearToU8(og)
			outB := tcbdLinearToU8(ob)

			out.Pix[dOff+0] = outR
			out.Pix[dOff+1] = outG
			out.Pix[dOff+2] = outB
			out.Pix[dOff+3] = inA

			dr := (float64(outR) - float64(inR)) / 255.0
			dg := (float64(outG) - float64(inG)) / 255.0
			db := (float64(outB) - float64(inB)) / 255.0
			delta := math.Sqrt((dr*dr + dg*dg + db*db) / 3.0)
			sumDelta += delta
			if delta > maxDelta {
				maxDelta = delta
			}
		}
	}

	pixels := float64(w * h)
	report := TexColorBlindReport{
		Width:        w,
		Height:       h,
		Type:         cfg.cvdType,
		Mode:         cfg.mode,
		Severity:     tcbdRound6(cfg.severity),
		MeanRGBDelta: tcbdRound6(sumDelta / pixels),
		MaxRGBDelta:  tcbdRound6(maxDelta),
	}
	return out, report, nil
}

// TexColorBlindFile reads an input image from inPath, applies TexColorBlind,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func TexColorBlindFile(inPath, outPath string, opts TexColorBlindOptions) (TexColorBlindReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexColorBlindReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexColorBlindReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcbdResolveOptions(opts); err != nil {
		return TexColorBlindReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexColorBlindReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexColorBlindReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexColorBlindReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexColorBlind(src, opts)
	if err != nil {
		return TexColorBlindReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexColorBlindReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexColorBlindReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcbdResolveOptions(opts TexColorBlindOptions) (tcbdResolved, error) {
	cvdType, err := ParseTexColorBlindType(opts.Type)
	if err != nil {
		return tcbdResolved{}, err
	}
	mode, err := ParseTexColorBlindMode(opts.Mode)
	if err != nil {
		return tcbdResolved{}, err
	}
	severity := opts.Severity
	if !opts.SeveritySet && severity == 0 {
		severity = tcbdDefaultSeverity
	}
	if math.IsNaN(severity) || math.IsInf(severity, 0) || severity < 0 || severity > 1 {
		return tcbdResolved{}, fmt.Errorf("media: severity must be between 0 and 1, got %v", severity)
	}
	return tcbdResolved{
		cvdType:  cvdType,
		mode:     mode,
		severity: severity,
	}, nil
}

func tcbdSimMatrix(cvdType string) tcbdMat3 {
	switch cvdType {
	case TexColorBlindTypeProtanopia:
		return tcbdMatProtanopia
	case TexColorBlindTypeTritanopia:
		return tcbdMatTritanopia
	case TexColorBlindTypeAchromatopsia:
		return tcbdMatAchromatopsia
	default:
		return tcbdMatDeuteranopia
	}
}

func tcbdCorrMatrix(cvdType string) tcbdMat3 {
	switch cvdType {
	case TexColorBlindTypeTritanopia:
		return tcbdCorrTritanopia
	case TexColorBlindTypeAchromatopsia:
		return tcbdCorrAchromatopsia
	default:
		return tcbdCorrRedGreen
	}
}

func tcbdLerpIdentity(m tcbdMat3, severity float64) tcbdMat3 {
	inv := 1.0 - severity
	var out tcbdMat3
	for r := range 3 {
		for c := range 3 {
			id := 0.0
			if r == c {
				id = 1.0
			}
			out[r][c] = inv*id + severity*m[r][c]
		}
	}
	return out
}

func tcbdMulMat3(m tcbdMat3, r, g, b float64) (float64, float64, float64) {
	return m[0][0]*r + m[0][1]*g + m[0][2]*b,
		m[1][0]*r + m[1][1]*g + m[1][2]*b,
		m[2][0]*r + m[2][1]*g + m[2][2]*b
}

func tcbdSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tcbdLinearToSRGB(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tcbdLinearToU8(c float64) uint8 {
	v := math.Round(tcbdLinearToSRGB(c) * 255.0)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func tcbdClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcbdRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
