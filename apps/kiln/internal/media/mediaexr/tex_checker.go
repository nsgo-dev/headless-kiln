package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TexCheckerStyle names a geometric tiling pattern for the procedural checker synthesizer.
type TexCheckerStyle string

const (
	TexCheckerClassic   TexCheckerStyle = "classic"
	TexCheckerDiamond   TexCheckerStyle = "diamond"
	TexCheckerOctagonal TexCheckerStyle = "octagonal"
	TexCheckerNested    TexCheckerStyle = "nested"
)

// TexCheckerMode names an output channel mode for the procedural checker synthesizer.
type TexCheckerMode string

const (
	TexCheckerColor  TexCheckerMode = "color"
	TexCheckerMask   TexCheckerMode = "mask"
	TexCheckerHeight TexCheckerMode = "height"
)

const (
	DefaultTexCheckerStyle      = TexCheckerClassic
	DefaultTexCheckerMode       = TexCheckerColor
	DefaultTexCheckerSize       = 512
	DefaultTexCheckerWidth      = 512
	DefaultTexCheckerHeight     = 512
	MinTexCheckerDim            = 16
	MaxTexCheckerDim            = 2048
	DefaultTexCheckerCols       = 8
	DefaultTexCheckerRows       = 8
	MinTexCheckerCells          = 2
	MaxTexCheckerCells          = 256
	DefaultTexCheckerColor1     = "#e8e4dc"
	DefaultTexCheckerColor2     = "#2b2e33"
	DefaultTexCheckerGroutColor = "#555555"
	DefaultTexCheckerGrout      = 0.0
	MinTexCheckerGrout          = 0.0
	MaxTexCheckerGrout          = 0.25
	DefaultTexCheckerSoftness   = 0.01
	MinTexCheckerSoftness       = 0.0
	MaxTexCheckerSoftness       = 0.25
	DefaultTexCheckerWear       = 0.0
	MinTexCheckerWear           = 0.0
	MaxTexCheckerWear           = 1.0
	DefaultTexCheckerSeed       = int64(1)
)

// ListTexCheckerStyles returns all supported checker pattern styles in canonical order.
func ListTexCheckerStyles() []string {
	return []string{
		string(TexCheckerClassic),
		string(TexCheckerDiamond),
		string(TexCheckerOctagonal),
		string(TexCheckerNested),
	}
}

// ParseTexCheckerStyle validates and normalizes a checker pattern style name.
func ParseTexCheckerStyle(raw string) (TexCheckerStyle, error) {
	s := TexCheckerStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexCheckerClassic, TexCheckerDiamond, TexCheckerOctagonal, TexCheckerNested:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex checker style %q (want %s)", raw, strings.Join(ListTexCheckerStyles(), ", "))
	}
}

// ListTexCheckerModes returns all supported checker output modes in canonical order.
func ListTexCheckerModes() []string {
	return []string{
		string(TexCheckerColor),
		string(TexCheckerMask),
		string(TexCheckerHeight),
	}
}

// ParseTexCheckerMode validates and normalizes a checker output mode name.
func ParseTexCheckerMode(raw string) (TexCheckerMode, error) {
	m := TexCheckerMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCheckerColor, TexCheckerMask, TexCheckerHeight:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex checker mode %q (want %s)", raw, strings.Join(ListTexCheckerModes(), ", "))
	}
}

// TexCheckerOptions configures GenerateTexChecker and GenerateTexCheckerFile.
type TexCheckerOptions struct {
	Style      TexCheckerStyle
	Mode       TexCheckerMode
	Width      int
	Height     int
	Cols       int
	Rows       int
	Color1     string
	Color2     string
	GroutColor string
	Grout      float64
	Softness   float64
	Wear       float64
	Seed       int64
}

// DefaultTexCheckerOptions returns TexCheckerOptions populated with defaults.
func DefaultTexCheckerOptions() TexCheckerOptions {
	return TexCheckerOptions{
		Style:      DefaultTexCheckerStyle,
		Mode:       DefaultTexCheckerMode,
		Width:      DefaultTexCheckerWidth,
		Height:     DefaultTexCheckerHeight,
		Cols:       DefaultTexCheckerCols,
		Rows:       DefaultTexCheckerRows,
		Color1:     DefaultTexCheckerColor1,
		Color2:     DefaultTexCheckerColor2,
		GroutColor: DefaultTexCheckerGroutColor,
		Grout:      DefaultTexCheckerGrout,
		Softness:   DefaultTexCheckerSoftness,
		Wear:       DefaultTexCheckerWear,
		Seed:       DefaultTexCheckerSeed,
	}
}

// TexCheckerReport summarizes a generated 2D-periodic procedural checker texture.
type TexCheckerReport struct {
	Output        string  `json:"output,omitempty"`
	Style         string  `json:"style"`
	Mode          string  `json:"mode"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Cols          int     `json:"cols"`
	Rows          int     `json:"rows"`
	Grout         float64 `json:"grout"`
	Softness      float64 `json:"softness"`
	Wear          float64 `json:"wear"`
	Seed          int64   `json:"seed"`
	GroutFraction float64 `json:"groutFraction"`
	MeanLuma      float64 `json:"meanLuma"`
	HorizSeamMAE  float64 `json:"horizSeamMAE"`
	VertSeamMAE   float64 `json:"vertSeamMAE"`
	SeamMAE       float64 `json:"seamMAE"`
}

type tchkParams struct {
	style      TexCheckerStyle
	mode       TexCheckerMode
	cols       int
	rows       int
	color1     [3]float64
	color2     [3]float64
	groutColor [3]float64
	grout      float64
	softness   float64
	wear       float64
	seed       int64
}

type tchkSample struct {
	rgb      [3]float64
	fac      float64
	groutFac float64
	idX      int
	idY      int
}

// GenerateTexChecker synthesizes a strictly 2D-periodic procedural checkerboard,
// diamond-tile, octagonal floor, or nested UV-test texture modeled after Blender's
// ShaderNodeTexChecker.
func GenerateTexChecker(opts TexCheckerOptions) (*image.NRGBA, TexCheckerReport, error) {
	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexCheckerStyle
	}
	style, err := ParseTexCheckerStyle(string(style))
	if err != nil {
		return nil, TexCheckerReport{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCheckerMode
	}
	mode, err = ParseTexCheckerMode(string(mode))
	if err != nil {
		return nil, TexCheckerReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexCheckerWidth
	}
	if w < MinTexCheckerDim || w > MaxTexCheckerDim {
		return nil, TexCheckerReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCheckerDim, MaxTexCheckerDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCheckerHeight
	}
	if h < MinTexCheckerDim || h > MaxTexCheckerDim {
		return nil, TexCheckerReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCheckerDim, MaxTexCheckerDim, h)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexCheckerCols
	}
	if cols < MinTexCheckerCells || cols > MaxTexCheckerCells || cols%2 != 0 {
		return nil, TexCheckerReport{}, fmt.Errorf("media: cols must be an even integer between %d and %d, got %d", MinTexCheckerCells, MaxTexCheckerCells, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexCheckerRows
	}
	if rows < MinTexCheckerCells || rows > MaxTexCheckerCells || rows%2 != 0 {
		return nil, TexCheckerReport{}, fmt.Errorf("media: rows must be an even integer between %d and %d, got %d", MinTexCheckerCells, MaxTexCheckerCells, rows)
	}

	grout := opts.Grout
	if math.IsNaN(grout) || math.IsInf(grout, 0) || grout < MinTexCheckerGrout || grout > MaxTexCheckerGrout {
		return nil, TexCheckerReport{}, fmt.Errorf("media: grout must be between %g and %g, got %v", MinTexCheckerGrout, MaxTexCheckerGrout, grout)
	}

	softness := opts.Softness
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < MinTexCheckerSoftness || softness > MaxTexCheckerSoftness {
		return nil, TexCheckerReport{}, fmt.Errorf("media: softness must be between %g and %g, got %v", MinTexCheckerSoftness, MaxTexCheckerSoftness, softness)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexCheckerWear || wear > MaxTexCheckerWear {
		return nil, TexCheckerReport{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexCheckerWear, MaxTexCheckerWear, wear)
	}

	col1Str := strings.TrimSpace(opts.Color1)
	if col1Str == "" {
		col1Str = DefaultTexCheckerColor1
	}
	col1, err := tchkParseHexRGB(col1Str)
	if err != nil {
		return nil, TexCheckerReport{}, diag.Usagef("-color1: %v", err)
	}

	col2Str := strings.TrimSpace(opts.Color2)
	if col2Str == "" {
		col2Str = DefaultTexCheckerColor2
	}
	col2, err := tchkParseHexRGB(col2Str)
	if err != nil {
		return nil, TexCheckerReport{}, diag.Usagef("-color2: %v", err)
	}

	gColStr := strings.TrimSpace(opts.GroutColor)
	if gColStr == "" {
		gColStr = DefaultTexCheckerGroutColor
	}
	gCol, err := tchkParseHexRGB(gColStr)
	if err != nil {
		return nil, TexCheckerReport{}, diag.Usagef("-grout-color: %v", err)
	}

	params := tchkParams{
		style:      style,
		mode:       mode,
		cols:       cols,
		rows:       rows,
		color1:     col1,
		color2:     col2,
		groutColor: gCol,
		grout:      grout,
		softness:   softness,
		wear:       wear,
		seed:       opts.Seed,
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	lumaSum := 0.0
	groutSum := 0.0
	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := tchkEval(params, u, v)

			r8 := tchkQuantizeU8(s.rgb[0])
			g8 := tchkQuantizeU8(s.rgb[1])
			b8 := tchkQuantizeU8(s.rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			groutSum += s.groutFac
			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hSeam, vSeam := tchkSeamMAE(img)
	totalPx := float64(w * h)
	report := TexCheckerReport{
		Style:         string(style),
		Mode:          string(mode),
		Width:         w,
		Height:        h,
		Cols:          cols,
		Rows:          rows,
		Grout:         grout,
		Softness:      softness,
		Wear:          wear,
		Seed:          opts.Seed,
		GroutFraction: groutSum / totalPx,
		MeanLuma:      lumaSum / totalPx,
		HorizSeamMAE:  hSeam,
		VertSeamMAE:   vSeam,
		SeamMAE:       0.5 * (hSeam + vSeam),
	}
	return img, report, nil
}

// GenerateTexCheckerFile generates a 2D-periodic checker texture and writes it atomically as PNG.
func GenerateTexCheckerFile(outPath string, opts TexCheckerOptions) (TexCheckerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCheckerReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexChecker(opts)
	if err != nil {
		return TexCheckerReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCheckerReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCheckerReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tchkEval evaluates the strictly 2D-periodic checker shader at normalized UV coordinates (u, v).
func tchkEval(p tchkParams, u, v float64) tchkSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	cx := u * float64(p.cols)
	cy := v * float64(p.rows)

	var (
		fac       float64
		groutDist float64
		idX, idY  int
	)

	switch p.style {
	case TexCheckerDiamond:
		a := cx + cy
		b := cx - cy
		ia := int(math.Floor(a))
		ib := int(math.Floor(b))
		fa := a - float64(ia)
		fb := b - float64(ib)
		da := math.Min(fa, 1.0-fa)
		db := math.Min(fb, 1.0-fb)
		edgeDist := math.Min(da, db)
		parity := tchkMod(ia+ib, 2)
		fac = tchkParityFac(parity, edgeDist, p.softness)
		groutDist = edgeDist
		idX = tchkMod(ia+ib+1, 2*p.cols)
		idY = tchkMod(ia-ib, 2*p.rows)

	case TexCheckerOctagonal:
		ix := int(math.Floor(cx))
		iy := int(math.Floor(cy))
		fx := cx - float64(ix)
		fy := cy - float64(iy)
		qx := math.Abs(fx - 0.5)
		qy := math.Abs(fy - 0.5)

		// Regular octagon inscribed in [0, 1]^2 has chamfer line qx + qy = 1/sqrt(2).
		const octCutoff = math.Sqrt2 * 0.5
		diagSigned := ((qx + qy) - octCutoff) * (math.Sqrt2 * 0.5)
		axisDist := 0.5 - math.Max(qx, qy)

		if p.softness <= 1e-6 {
			if diagSigned < 0 {
				fac = 0.0
			} else {
				fac = 1.0
			}
		} else {
			fac = tchkSmoothstep(-p.softness, p.softness, diagSigned)
		}

		if diagSigned < 0 {
			groutDist = math.Min(axisDist, -diagSigned)
			idX = tchkMod(ix, p.cols) * 2
			idY = tchkMod(iy, p.rows) * 2
		} else {
			groutDist = diagSigned
			vx := ix
			if fx >= 0.5 {
				vx++
			}
			vy := iy
			if fy >= 0.5 {
				vy++
			}
			idX = tchkMod(vx, p.cols)*2 + 1
			idY = tchkMod(vy, p.rows)*2 + 1
		}

	case TexCheckerNested:
		ix := int(math.Floor(cx))
		iy := int(math.Floor(cy))
		fx := cx - float64(ix)
		fy := cy - float64(iy)
		tx := tchkMod(ix, p.cols)
		ty := tchkMod(iy, p.rows)

		major := (tx + ty) & 1
		macroEdge := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
		macroFac := tchkParityFac(major, macroEdge, p.softness)

		subX := int(math.Floor(fx * 2.0))
		subY := int(math.Floor(fy * 2.0))
		if subX > 1 {
			subX = 1
		}
		if subY > 1 {
			subY = 1
		}
		sfx := fx*2.0 - float64(subX)
		sfy := fy*2.0 - float64(subY)
		minor := (subX + subY) & 1
		subEdge := 0.5 * math.Min(math.Min(sfx, 1.0-sfx), math.Min(sfy, 1.0-sfy))
		minorFac := tchkParityFac(minor, subEdge, p.softness)

		lightFac := 0.22 * minorFac
		darkFac := 0.78 + 0.22*minorFac
		fac = tchkLerp(lightFac, darkFac, macroFac)
		groutDist = macroEdge
		idX = tx*2 + subX
		idY = ty*2 + subY

	default: // TexCheckerClassic
		ix := int(math.Floor(cx))
		iy := int(math.Floor(cy))
		fx := cx - float64(ix)
		fy := cy - float64(iy)
		tx := tchkMod(ix, p.cols)
		ty := tchkMod(iy, p.rows)
		edgeDist := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
		parity := (tx + ty) & 1
		fac = tchkParityFac(parity, edgeDist, p.softness)
		groutDist = edgeDist
		idX = tx
		idY = ty
	}

	groutHalf := p.grout * 0.5
	groutFac := 0.0
	if groutHalf > 0 {
		if p.softness <= 1e-6 {
			if groutDist < groutHalf {
				groutFac = 1.0
			}
		} else {
			edgeLo := math.Max(0.0, groutHalf-p.softness*0.5)
			edgeHi := groutHalf + p.softness*0.5
			groutFac = 1.0 - tchkSmoothstep(edgeLo, edgeHi, groutDist)
		}
	}

	tileJitter := 0.0
	grain := 0.0
	if p.wear > 0 {
		tileRand := tchkHash2F(idX, idY, p.seed+17)
		tileJitter = (tileRand - 0.5) * p.wear
		freqX := tchkClampInt(p.cols*8, 8, 128)
		freqY := tchkClampInt(p.rows*8, 8, 128)
		gNoise := 0.65*tchkPeriodicNoise(u, v, freqX, freqY, p.seed+911) +
			0.35*tchkPeriodicNoise(u, v, tchkClampInt(freqX*2, 16, 256), tchkClampInt(freqY*2, 16, 256), p.seed+2741)
		grain = (gNoise - 0.5) * p.wear
	}

	var rgb [3]float64
	switch p.mode {
	case TexCheckerMask:
		rgb = [3]float64{fac, fac, fac}

	case TexCheckerHeight:
		bevelWidth := math.Max(p.softness*2.0, 0.06)
		inset := math.Max(0.0, groutDist-groutHalf)
		bevel := tchkSmoothstep(0.0, bevelWidth, inset)
		tileBaseH := 0.82 + 0.08*fac + tileJitter*0.14 + grain*0.14
		tileH := tchkClamp01(tchkLerp(0.42, tileBaseH, bevel))
		groutH := tchkClamp01(0.10 + grain*0.08)
		hVal := tchkClamp01(tchkLerp(tileH, groutH, groutFac))
		rgb = [3]float64{hVal, hVal, hVal}

	default: // TexCheckerColor
		delta := tileJitter*0.24 + grain*0.22
		tileRGB := [3]float64{
			tchkClamp01(tchkLerp(p.color1[0], p.color2[0], fac) + delta),
			tchkClamp01(tchkLerp(p.color1[1], p.color2[1], fac) + delta),
			tchkClamp01(tchkLerp(p.color1[2], p.color2[2], fac) + delta),
		}
		groutRGB := [3]float64{
			tchkClamp01(p.groutColor[0] + grain*0.12),
			tchkClamp01(p.groutColor[1] + grain*0.12),
			tchkClamp01(p.groutColor[2] + grain*0.12),
		}
		rgb = [3]float64{
			tchkLerp(tileRGB[0], groutRGB[0], groutFac),
			tchkLerp(tileRGB[1], groutRGB[1], groutFac),
			tchkLerp(tileRGB[2], groutRGB[2], groutFac),
		}
	}

	return tchkSample{
		rgb:      rgb,
		fac:      fac,
		groutFac: groutFac,
		idX:      idX,
		idY:      idY,
	}
}

func tchkParityFac(parity int, edgeDist, softness float64) float64 {
	if softness <= 1e-6 {
		return float64(parity)
	}
	s := tchkSmoothstep(0.0, softness, edgeDist)
	if parity == 0 {
		return 0.5 * (1.0 - s)
	}
	return 0.5 * (1.0 + s)
}

// tchkPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2 with integer frequencies.
func tchkPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tchkMod(ix0, freqX)
	x1 := tchkMod(ix0+1, freqX)
	y0 := tchkMod(iy0, freqY)
	y1 := tchkMod(iy0+1, freqY)

	v00 := tchkHash2F(x0, y0, seed)
	v10 := tchkHash2F(x1, y0, seed)
	v01 := tchkHash2F(x0, y1, seed)
	v11 := tchkHash2F(x1, y1, seed)

	nx0 := tchkLerp(v00, v10, sx)
	nx1 := tchkLerp(v01, v11, sx)
	return tchkLerp(nx0, nx1, sy)
}

// tchkSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tchkSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tchkParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tchkParseHexRGB(s string) ([3]float64, error) {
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

// tchkHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tchkHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tchkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tchkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tchkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tchkClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tchkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tchkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tchkClamp01(v) * 255.0))
}
