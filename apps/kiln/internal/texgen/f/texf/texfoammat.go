package texf

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var TexfoammatCommand = &clikit.Command{
	Name:    "texfoammat",
	Summary: "Synthesize seamless procedural interlocking EVA gym puzzle foam mat, martial-arts dojo vinyl tatami, and padded wrestling mat PBR textures",
	Define:  tfmmtDefine,
}

const (
	tfmmtDefaultStyle  = "puzzle"
	tfmmtDefaultSize   = 512
	tfmmtMinSize       = 32
	tfmmtMaxSize       = 4096
	tfmmtDefaultRepeat = 3
	tfmmtMinRepeat     = 1
	tfmmtMaxRepeat     = 16
	tfmmtDefaultWear   = 0.25
	tfmmtMinWear       = 0.0
	tfmmtMaxWear       = 1.0
	tfmmtDefaultSeed   = int64(42)
)

var tfmmtValidStyles = []string{"puzzle", "dojo", "wrestling"}

type tfmmtRGB struct {
	r, g, b float64
}

type tfmmtOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tfmmtMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.Gray
	ao               *image.Gray
	height           *image.Gray
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tfmmtOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tfmmtReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tfmmtOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tfmmtResult struct {
	clikit.Result
	tfmmtReport
}

func tfmmtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		styleStr string
		repeat   int
		tint     string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", tfmmtDefaultStyle, "mat surface `style` ("+strings.Join(tfmmtValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tfmmtDefaultSize, tfmmtMinSize, tfmmtMaxSize)
	fs.IntVar(&repeat, "repeat", tfmmtDefaultRepeat, fmt.Sprintf("pattern `repeat` count across the tile (%d..%d)", tfmmtMinRepeat, tfmmtMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color override for primary mat tint")
	fs.Float64Var(&wear, "wear", tfmmtDefaultWear, fmt.Sprintf("surface scuffs, traffic polish, and chalk `wear` intensity (%g..%g)", tfmmtMinWear, tfmmtMaxWear))
	fs.Int64Var(&seed, "seed", tfmmtDefaultSeed, "deterministic integer `seed` for surface variation and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex foammat takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex foammat requires -o <directory>")
		}
		style, err := tfmmtParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tfmmtCheckIntRange("repeat", repeat, tfmmtMinRepeat, tfmmtMaxRepeat); err != nil {
			return err
		}
		if err := tfmmtCheckFloatRange("wear", wear, tfmmtMinWear, tfmmtMaxWear); err != nil {
			return err
		}
		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := tfmmtParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tfmmtOptions{
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tfmmtGenerateFiles(out, opts)
		if err != nil {
			return err
		}

		doc := tfmmtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texfoammat"},
			tfmmtReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Out, opts.Width, opts.Height, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfmmtParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "puzzle", "dojo", "wrestling":
		return s, nil
	default:
		return "", fmt.Errorf("expected puzzle, dojo, or wrestling, got %q", raw)
	}
}

func tfmmtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfmmtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tfmmtParseHexColor(s string) (tfmmtRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tfmmtRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tfmmtRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tfmmtRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tfmmtGenerateFiles(outDir string, opts tfmmtOptions) (tfmmtReport, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return tfmmtReport{}, fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	maps, err := tfmmtSynthesize(opts)
	if err != nil {
		return tfmmtReport{}, err
	}

	outputs := tfmmtOutputs{
		Albedo:    filepath.Join(outDir, "albedo.png"),
		Normal:    filepath.Join(outDir, "normal.png"),
		Roughness: filepath.Join(outDir, "roughness.png"),
		AO:        filepath.Join(outDir, "ao.png"),
		Height:    filepath.Join(outDir, "height.png"),
	}

	if err := tfmmtWritePNG(outputs.Albedo, maps.albedo); err != nil {
		return tfmmtReport{}, err
	}
	if err := tfmmtWritePNG(outputs.Normal, maps.normal); err != nil {
		return tfmmtReport{}, err
	}
	if err := tfmmtWritePNG(outputs.Roughness, maps.roughness); err != nil {
		return tfmmtReport{}, err
	}
	if err := tfmmtWritePNG(outputs.AO, maps.ao); err != nil {
		return tfmmtReport{}, err
	}
	if err := tfmmtWritePNG(outputs.Height, maps.height); err != nil {
		return tfmmtReport{}, err
	}

	report := tfmmtReport{
		Out:              outDir,
		Style:            opts.Style,
		Resolution:       [2]int{opts.Width, opts.Height},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		Maps:             outputs,
		MeanLuminance:    tfmmtRound4(maps.meanLuminance),
		MeanRoughness:    tfmmtRound4(maps.meanRoughness),
		MeanAO:           tfmmtRound4(maps.meanAO),
		SeamlessEdgeDiff: tfmmtRound4(maps.seamlessEdgeDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tfmmtWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tfmmtSynthesize(opts tfmmtOptions) (*tfmmtMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tfmmtRGB
	if opts.Tint != "" {
		c, err := tfmmtParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	var (
		sumLuma  float64
		sumRough float64
		normalSt float64
		aoSt     float64
	)

	switch opts.Style {
	case "puzzle":
		normalSt = 3.2
		aoSt = 0.72
	case "dojo":
		normalSt = 2.6
		aoSt = 0.62
	case "wrestling":
		normalSt = 2.1
		aoSt = 0.48
	default:
		return nil, fmt.Errorf("unsupported style %q", opts.Style)
	}

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			idx := y*w + x

			var col tfmmtRGB
			var hVal, rough, crevice float64

			switch opts.Style {
			case "puzzle":
				col, hVal, rough, crevice = tfmmtSamplePuzzle(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedBase)
			case "dojo":
				col, hVal, rough, crevice = tfmmtSampleDojo(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedBase)
			case "wrestling":
				col, hVal, rough, crevice = tfmmtSampleWrestling(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedBase)
			}

			col = tfmmtClampRGB(col)
			hVal = tfmmtClamp(hVal, 0, 1)
			rough = tfmmtClamp(rough, 0.05, 0.99)
			crevice = tfmmtClamp(crevice, 0, 1)

			heightBuf[idx] = hVal
			creviceBuf[idx] = crevice

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tfmmtToByte(col.r),
				G: tfmmtToByte(col.g),
				B: tfmmtToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tfmmtToByte(rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tfmmtToByte(hVal)})

			sumLuma += tfmmtLuma(col)
			sumRough += rough
		}
	}

	normalImg := tfmmtHeightToNormal(heightBuf, w, h, normalSt)
	// The AO horizon radius is isotropic in pixels, so it follows the shorter side.
	aoRadius := tfmmtMaxInt(2, min(w, h)/64)
	if aoRadius > 6 {
		aoRadius = 6
	}
	aoImg, meanAO := tfmmtHeightToAO(heightBuf, creviceBuf, w, h, aoRadius, aoSt)

	return &tfmmtMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma / float64(total),
		meanRoughness:    sumRough / float64(total),
		meanAO:           meanAO,
		seamlessEdgeDiff: tfmmtSeamlessEdgeDiff(albedoImg),
	}, nil
}

// tfmmtSamplePuzzle evaluates interlocking EVA gym puzzle foam mats with
// dovetail teeth, alternating dark-slate and royal-blue tiles, embossed
// anti-slip diamond-tread lugs, and crisp recessed puzzle seams.
func tfmmtSamplePuzzle(u, v float64, repeat int, wear float64, hasTint bool, tint tfmmtRGB, seed uint64) (tfmmtRGB, float64, float64, float64) {
	// Use 2*repeat tiles per axis so alternating 2-color checkerboard wraps seamlessly for any repeat.
	gridN := repeat * 2
	gx := u * float64(gridN)
	gy := v * float64(gridN)

	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	ownerX := ix
	ownerY := iy
	minSeamDist := 1.0

	// Evaluate CSG dovetail-tooth boundaries on all 4 edges of the cell.
	// Left edge (x = 0) between (ix-1, iy) and (ix, iy).
	dLeft := tfmmtPuzzleEdgeSignedDist(fx, fy, tfmmtMod(ix, gridN), tfmmtMod(iy, gridN), 0)
	if dLeft < 0 {
		ownerX = ix - 1
	}
	minSeamDist = math.Min(minSeamDist, math.Abs(dLeft))

	// Right edge (x = 1) between (ix, iy) and (ix+1, iy).
	dRight := tfmmtPuzzleEdgeSignedDist(fx-1.0, fy, tfmmtMod(ix+1, gridN), tfmmtMod(iy, gridN), 0)
	if dRight > 0 {
		ownerX = ix + 1
	}
	minSeamDist = math.Min(minSeamDist, math.Abs(dRight))

	// Bottom edge (y = 0) between (ix, iy-1) and (ix, iy).
	dBottom := tfmmtPuzzleEdgeSignedDist(fy, fx, tfmmtMod(ix, gridN), tfmmtMod(iy, gridN), 1)
	if dBottom < 0 {
		ownerY = iy - 1
	}
	minSeamDist = math.Min(minSeamDist, math.Abs(dBottom))

	// Top edge (y = 1) between (ix, iy) and (ix, iy+1).
	dTop := tfmmtPuzzleEdgeSignedDist(fy-1.0, fx, tfmmtMod(ix, gridN), tfmmtMod(iy+1, gridN), 1)
	if dTop > 0 {
		ownerY = iy + 1
	}
	minSeamDist = math.Min(minSeamDist, math.Abs(dTop))

	wrapOwnerX := tfmmtMod(ownerX, gridN)
	wrapOwnerY := tfmmtMod(ownerY, gridN)
	isBlue := (wrapOwnerX+wrapOwnerY)%2 == 1

	// Alternating dark-slate and royal-blue EVA foam palette.
	slateCol := tfmmtRGB{0.17, 0.20, 0.24}
	blueCol := tfmmtRGB{0.12, 0.30, 0.62}
	if hasTint {
		blueCol = tint
		// Derive a contrasting dark slate-tinted secondary tile so interlocking teeth stay legible.
		slateCol = tfmmtRGB{
			r: tfmmtClamp(0.11+tint.r*0.22, 0.06, 0.36),
			g: tfmmtClamp(0.12+tint.g*0.22, 0.06, 0.36),
			b: tfmmtClamp(0.14+tint.b*0.22, 0.07, 0.38),
		}
	}

	baseCol := slateCol
	if isBlue {
		baseCol = blueCol
	}

	// Subtle per-tile manufacturing batch tone variation.
	tileHash := tfmmtHash2(wrapOwnerX, wrapOwnerY, seed^0x111)
	tileTone := (tileHash - 0.5) * 0.045
	baseCol = tfmmtRGB{
		r: baseCol.r + tileTone,
		g: baseCol.g + tileTone,
		b: baseCol.b + tileTone*1.1,
	}

	// Recessed puzzle seam groove and crisp beveled mat perimeter.
	const seamHalfW = 0.012
	const bevelW = 0.036
	seamMask := 1.0 - tfmmtSmoothstep(seamHalfW*0.55, seamHalfW*1.35, minSeamDist)
	bevelProfile := tfmmtSmoothstep(seamHalfW, bevelW, minSeamDist)

	// Embossed anti-slip diamond-tread pattern (alternating 45-deg raised lozenges).
	treadFreq := float64(gridN * 6)
	tu := u * treadFreq
	tv := v * treadFreq
	// 45-degree rotated coordinates in periodic integer frequency space.
	ru := tu + tv
	rv := tu - tv
	cellU := math.Floor(ru)
	cellV := math.Floor(rv)
	lu := ru - cellU - 0.5
	lv := rv - cellV - 0.5

	// Alternate orthogonal diamond pill orientation on every checkerboard tread cell.
	if (int(cellU)+int(cellV))&1 != 0 {
		lu, lv = lv, lu
	}
	// Elongated diamond/lozenge lug SDF inside each tread cell.
	diamondDist := math.Abs(lu)/0.34 + math.Abs(lv)/0.14
	treadLug := 1.0 - tfmmtSmoothstep(0.72, 1.02, diamondDist)
	// Suppress tread lugs smoothly near the recessed puzzle seam bevel.
	treadFade := tfmmtSmoothstep(bevelW*0.85, bevelW*1.8, minSeamDist)
	treadH := treadLug * treadFade

	// Micro closed-cell EVA foam grain (periodic multi-scale noise).
	foamMicro := tfmmtTileFBM(u, v, gridN*18, gridN*18, 3, seed^0x222)
	foamFine := tfmmtTileValueNoise(u, v, gridN*36, gridN*36, seed^0x333)
	macroVar := tfmmtTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x444)

	// Wear: foot-traffic sheen, scuff streaks, and chalky dust in seam crevices.
	scuffField := tfmmtTileFBM(u, v, repeat*4, repeat*4, 4, seed^0x555)
	scuffStreak := tfmmtTileFBM(u, v, repeat*10, repeat*3, 3, seed^0x666)
	scuffMask := tfmmtSmoothstep(0.58-0.25*wear, 0.84-0.18*wear, scuffField*0.65+scuffStreak*0.35) * wear
	darkRub := tfmmtSmoothstep(0.64-0.20*wear, 0.88-0.15*wear, tfmmtTileFBM(u, v, repeat*6, repeat*6, 3, seed^0x777)) * wear

	// Assemble albedo.
	col := tfmmtScaleRGB(baseCol, 0.94+0.12*macroVar)
	// Slight highlight on embossed diamond tread crests.
	col = tfmmtMixRGB(col, tfmmtScaleRGB(col, 1.11), treadH*0.55)
	// Micro foam cell shading.
	col = tfmmtScaleRGB(col, 0.96+0.08*foamMicro)
	// Dark rubber sole rubs and dusty scuffs.
	col = tfmmtMixRGB(col, tfmmtScaleRGB(col, 0.62), darkRub*0.48)
	col = tfmmtMixRGB(col, tfmmtRGB{0.68, 0.70, 0.72}, scuffMask*0.32*(0.35+0.65*treadH))
	// Recessed seam dark interior with subtle lint/chalk dust when worn.
	seamCol := tfmmtMixRGB(tfmmtRGB{0.03, 0.035, 0.045}, tfmmtRGB{0.18, 0.19, 0.20}, wear*0.35)
	col = tfmmtMixRGB(col, seamCol, seamMask)

	// Heightfield: flat mat body (0.64), beveled down into deep puzzle seam (0.08),
	// raised diamond tread lugs (+0.24), and subtle EVA cell texture.
	hVal := 0.08 + 0.56*bevelProfile + 0.24*treadH + (foamMicro-0.5)*0.035 + (foamFine-0.5)*0.015
	hVal *= (1.0 - 0.85*seamMask)

	// Roughness: matte EVA closed-cell foam (~0.74), slightly polished on worn tread crests,
	// rougher in recessed seam crevices.
	rough := 0.74 + (foamMicro-0.5)*0.08 - treadH*0.05
	rough -= wear * 0.12 * (0.4 + 0.6*treadH) * tfmmtSmoothstep(0.35, 0.75, macroVar)
	rough += scuffMask * 0.14
	rough = tfmmtLerp(rough, 0.92, seamMask)

	crevice := seamMask*0.95 + (1.0-bevelProfile)*0.35 + (1.0-treadH)*treadFade*0.08
	return col, hVal, rough, crevice
}

// tfmmtPuzzleEdgeSignedDist computes the exact 2D CSG signed distance to a
// dovetail-tooth puzzle edge at across=0 along [0, 1). Negative belongs to
// the low-side cell, positive belongs to the high-side cell.
func tfmmtPuzzleEdgeSignedDist(across, along float64, edgeIX, edgeIY, axis int) float64 {
	d := across
	// 3 interlocking dovetail teeth spaced safely away from tile corners.
	centers := [3]float64{0.24, 0.50, 0.76}
	const (
		depth  = 0.072
		neckHW = 0.036
		headHW = 0.060
		roundR = 0.010
	)

	for k, c := range centers {
		// Alternate tooth direction along the edge and across neighboring tiles.
		dir := 1.0
		if (edgeIX+edgeIY+axis+k)%2 == 1 {
			dir = -1.0
		}
		if dir > 0 {
			// Tooth protrudes from negative side into positive side.
			// Extend base slightly into negative side (-0.04) to prevent internal neck seams.
			tab := tfmmtSDFDovetailTab(across, along-c, -0.04, depth, neckHW, headHW, roundR)
			if tab < d {
				d = tab
			}
		} else {
			// Tooth protrudes from positive side into negative side.
			tab := tfmmtSDFDovetailTab(-across, along-c, -0.04, depth, neckHW, headHW, roundR)
			if -tab > d {
				d = -tab
			}
		}
	}
	return d
}

// tfmmtSDFDovetailTab returns the signed distance to a rounded isosceles
// trapezoid extending along x in [xMin, xMax], with half-width w0 at x=0
// flaring linearly to w1 at x=xMax, rounded by radius r.
func tfmmtSDFDovetailTab(x, y, xMin, xMax, w0, w1, r float64) float64 {
	ay := math.Abs(y)
	// Linear half-width profile along x, clamped at base.
	t := tfmmtClamp(x/xMax, 0, 1)
	wAtX := tfmmtLerp(w0, w1, t) - r
	if wAtX < 0.002 {
		wAtX = 0.002
	}

	// Distance to capped ends (xMin, xMax-r) and sloped side edges.
	dxLow := (xMin + r) - x
	dxHigh := x - (xMax - r)

	// Outward normal to the flared side line: y - (w0 + (w1-w0)*(x/xMax)) = 0.
	slope := (w1 - w0) / xMax
	invLen := 1.0 / math.Hypot(1.0, slope)
	dSide := (ay - wAtX) * invLen

	// Approximate exact rounded trapezoid SDF via max of half-spaces + corner fillet.
	dx := math.Max(dxLow, dxHigh)
	if dx > 0 && dSide > 0 {
		return math.Hypot(dx, dSide) - r
	}
	return math.Max(dx, dSide) - r
}

// tfmmtSampleDojo evaluates martial-arts judo/karate vinyl tatami floor mats
// arranged in a seamless traditional orthogonal basketweave layout, with fine
// embossed rice-straw weave texture, contrasting crimson/charcoal perimeter
// borders, and a semi-matte non-slip vinyl finish.
func tfmmtSampleDojo(u, v float64, repeat int, wear float64, hasTint bool, tint tfmmtRGB, seed uint64) (tfmmtRGB, float64, float64, float64) {
	// Each repeat unit is a 2x2 macro-block containing 4 pairs of 2:1 tatami mats
	// (2 horizontal pairs and 2 vertical pairs), tiling seamlessly for any repeat >= 1.
	macroN := repeat * 2
	mx := u * float64(macroN)
	my := v * float64(macroN)
	bx := int(math.Floor(mx))
	by := int(math.Floor(my))
	fx := mx - float64(bx)
	fy := my - float64(by)

	wrapBX := tfmmtMod(bx, macroN)
	wrapBY := tfmmtMod(by, macroN)
	isHorizontal := (wrapBX+wrapBY)%2 == 0

	// Local coordinates inside a 2:1 tatami mat:
	// longCoord in [0, 1) along the 2x axis, shortCoord in [0, 1) along the 1x axis.
	var longCoord, shortCoord float64
	var subIdx int
	if isHorizontal {
		longCoord = fx
		s2 := fy * 2.0
		subIdx = int(math.Floor(s2))
		shortCoord = s2 - float64(subIdx)
	} else {
		longCoord = fy
		s2 := fx * 2.0
		subIdx = int(math.Floor(s2))
		shortCoord = s2 - float64(subIdx)
	}

	// True aspect-corrected distance to the mat's perimeter (2:1 rectangle).
	dLong := math.Min(longCoord, 1.0-longCoord) * 2.0 // in [0, 1]
	dShort := math.Min(shortCoord, 1.0-shortCoord)    // in [0, 0.5]
	edgeDist := math.Min(dLong, dShort)

	// Tight mat-to-mat recessed seam + contrasting crimson/charcoal perimeter border.
	const seamW = 0.018
	const outerTrimW = 0.068
	const innerTrimW = 0.105

	seamMask := 1.0 - tfmmtSmoothstep(seamW*0.45, seamW*1.25, edgeDist)
	bevelProfile := tfmmtSmoothstep(seamW, seamW+0.022, edgeDist)
	outerBorderMask := (1.0 - seamMask) * (1.0 - tfmmtSmoothstep(outerTrimW-0.008, outerTrimW+0.008, edgeDist))
	innerAccentMask := (1.0 - seamMask) * tfmmtSmoothstep(outerTrimW-0.006, outerTrimW+0.006, edgeDist) *
		(1.0 - tfmmtSmoothstep(innerTrimW-0.008, innerTrimW+0.008, edgeDist))
	inFieldMask := tfmmtSmoothstep(innerTrimW-0.006, innerTrimW+0.010, edgeDist)

	// Fine embossed rice-straw (igusa) vinyl weave oriented across the short axis.
	// Straw ribs run along shortCoord; warp stitch threads run along longCoord.
	strawFreq := 28.0
	warpFreq := 6.0
	strawPhase := shortCoord * strawFreq * 2.0 * math.Pi
	warpPhase := longCoord * warpFreq * 2.0 * math.Pi
	// Alternating over-under woven rice-straw emboss.
	strawRib := 0.5 + 0.5*math.Sin(strawPhase)
	stagger := 0.5 + 0.5*math.Sin(strawPhase+math.Pi*math.Floor(longCoord*warpFreq))
	warpStitch := 0.5 + 0.5*math.Cos(warpPhase)
	weaveProfile := (0.68*strawRib + 0.32*stagger) * (0.78 + 0.22*warpStitch)
	// Crisp cross-rib stitch notches every warp interval.
	stitchNotch := math.Pow(0.5+0.5*math.Cos(warpPhase), 8.0)

	// Periodic noise for subtle vinyl mottling and barefoot traffic wear.
	microGrain := tfmmtTileValueNoise(u, v, macroN*28, macroN*28, seed^0x301)
	macroVar := tfmmtTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x302)
	scuffNoise := tfmmtTileFBM(u, v, repeat*6, repeat*6, 4, seed^0x303)

	// Per-mat deterministic hash for subtle mat-to-mat tonal shift.
	matHash := tfmmtHash2(wrapBX*2+subIdx, wrapBY*2+subIdx, seed^0x304)
	matTone := (matHash - 0.5) * 0.05

	// Classic martial-arts dojo vinyl tatami palette:
	// Warm olive/tatami-sage field with contrasting charcoal outer binding & crimson perimeter border.
	tatamiBase := tfmmtRGB{0.50, 0.53, 0.34}
	if hasTint {
		tatamiBase = tint
	}
	charcoalBorder := tfmmtRGB{0.15, 0.16, 0.19}
	crimsonBorder := tfmmtRGB{0.58, 0.13, 0.15}

	// Alternate whether crimson is the outer frame or inner accent strip per orientation
	// so the floor reads with crisp contrasting crimson and charcoal borders.
	outerCol := charcoalBorder
	innerCol := crimsonBorder
	if !isHorizontal {
		outerCol = crimsonBorder
		innerCol = charcoalBorder
	}

	// Directional sheen shift between horizontal and vertical mats.
	orientShift := 1.03
	if !isHorizontal {
		orientShift = 0.96
	}

	fieldCol := tfmmtScaleRGB(tatamiBase, orientShift*(0.94+0.12*macroVar)+matTone)
	// Darken straw weave troughs and brighten crests.
	fieldCol = tfmmtScaleRGB(fieldCol, 0.88+0.20*weaveProfile-0.06*stitchNotch)
	fieldCol = tfmmtScaleRGB(fieldCol, 0.97+0.06*microGrain)

	// Subtle woven hem texture on the perimeter borders.
	borderWeave := 0.93 + 0.12*(0.5+0.5*math.Sin((longCoord+shortCoord)*48.0*math.Pi))
	outerCol = tfmmtScaleRGB(outerCol, borderWeave)
	innerCol = tfmmtScaleRGB(innerCol, 0.95+0.10*microGrain)

	// Compose mat albedo.
	col := fieldCol
	col = tfmmtMixRGB(col, innerCol, innerAccentMask)
	col = tfmmtMixRGB(col, outerCol, outerBorderMask)

	// Wear: center-mat barefoot traffic polishing and light scuffs.
	centerDist := math.Hypot((longCoord-0.5)*1.4, shortCoord-0.5)
	trafficZone := 1.0 - tfmmtSmoothstep(0.15, 0.55, centerDist)
	scuffMask := tfmmtSmoothstep(0.60-0.22*wear, 0.86-0.16*wear, scuffNoise) * wear
	col = tfmmtMixRGB(col, tfmmtScaleRGB(col, 1.08), trafficZone*wear*0.22*inFieldMask)
	col = tfmmtMixRGB(col, tfmmtRGB{0.72, 0.71, 0.67}, scuffMask*0.20*inFieldMask)

	// Tight dark mat-to-mat seam.
	seamCol := tfmmtRGB{0.05, 0.05, 0.055}
	col = tfmmtMixRGB(col, seamCol, seamMask)

	// Heightfield: flat vinyl mat surface (0.62) with embossed rice-straw weave (+0.16),
	// slightly raised heat-sealed border trim, and crisp recessed seam (0.10).
	borderStep := outerBorderMask*0.04 + innerAccentMask*0.025
	weaveH := (weaveProfile*0.16 - stitchNotch*0.05) * inFieldMask
	hVal := 0.10 + 0.54*bevelProfile + weaveH + borderStep + (microGrain-0.5)*0.02
	hVal *= (1.0 - 0.80*seamMask)

	// Roughness: semi-matte non-slip vinyl (~0.50) with slightly smoother perimeter trim,
	// smoother center-mat wear polish, and rougher recessed seams.
	rough := 0.52 - weaveProfile*0.06 + stitchNotch*0.09
	rough = tfmmtLerp(rough, 0.40, outerBorderMask*0.85+innerAccentMask*0.65)
	rough -= trafficZone * wear * 0.12 * inFieldMask
	rough += scuffMask * 0.16
	rough = tfmmtLerp(rough, 0.86, seamMask)

	crevice := seamMask*0.92 + (1.0-bevelProfile)*0.30 + (1.0-weaveProfile)*inFieldMask*0.14
	return col, hVal, rough, crevice
}

// tfmmtSampleWrestling evaluates padded gymnasium wrestling/tumbling vinyl mats
// with heat-welded panel seams, fine pebbled leatherette grain, satin athletic
// vinyl roughness, and magnesium chalk scuff marks.
func tfmmtSampleWrestling(u, v float64, repeat int, wear float64, hasTint bool, tint tfmmtRGB, seed uint64) (tfmmtRGB, float64, float64, float64) {
	// Vertical heat-welded vinyl roll panels across U, with subtle cross-weld every panel.
	px := u * float64(repeat)
	panelIdx := int(math.Floor(px))
	localU := px - float64(panelIdx)

	// Distance to nearest vertical heat-welded seam.
	dSeamU := math.Min(localU, 1.0-localU)

	// Subtle gentle padded crown across each vinyl panel.
	crown := math.Pow(math.Sin(math.Pi*tfmmtClamp(localU, 0, 1)), 0.38)

	// Heat-welded seam profile: narrow center melt groove + flanking raised weld beads.
	const grooveW = 0.009
	const beadPos = 0.017
	const beadW = 0.008
	grooveMask := 1.0 - tfmmtSmoothstep(grooveW*0.4, grooveW*1.3, dSeamU)
	beadMask := math.Exp(-math.Pow((dSeamU-beadPos)/beadW, 2.0))
	weldZone := 1.0 - tfmmtSmoothstep(0.016, 0.040, dSeamU)

	// Fine pebbled leatherette vinyl grain via dual-scale periodic Voronoi cells.
	pebbleFreq := repeat * 26
	f1Fine, edgeFine, _ := tfmmtTileVoronoi(u, v, pebbleFreq, pebbleFreq, seed^0x801)
	f1Med, _, _ := tfmmtTileVoronoi(u, v, pebbleFreq/2, pebbleFreq/2, seed^0x802)
	// Rounded leatherette pebble domes: highest at cell center (f1=0), recessed in pore valleys.
	pebbleDome := 1.0 - tfmmtSmoothstep(0.08, 0.62, f1Fine)
	pebblePore := 1.0 - tfmmtSmoothstep(0.0, 0.14, edgeFine)
	pebbleMed := 1.0 - tfmmtSmoothstep(0.10, 0.68, f1Med)
	// Heat-welded seam flattens the leatherette grain slightly.
	grainFactor := 1.0 - 0.55*weldZone
	pebbleH := (0.68*pebbleDome + 0.32*pebbleMed - 0.25*pebblePore) * grainFactor

	// Subtle padded foam compression undulation (large-scale low-frequency pillowing).
	padWave := tfmmtTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x803)
	microVar := tfmmtTileValueNoise(u, v, repeat*16, repeat*16, seed^0x804)

	// Chalk scuff marks & athletic wear (magnesium carbonate chalk smudges + shoe scuffs).
	chalkMacro := tfmmtTileFBM(u, v, repeat*3, repeat*3, 4, seed^0x805)
	chalkStreak := tfmmtTileFBM(u, v, repeat*9, repeat*3, 4, seed^0x806)
	chalkDetail := tfmmtTileFBM(u, v, repeat*18, repeat*18, 3, seed^0x807)
	chalkRaw := chalkMacro*0.50 + chalkStreak*0.35 + chalkDetail*0.15
	// Chalk intensity scales smoothly with wear (0 wear = clean mat).
	chalkMask := tfmmtSmoothstep(0.68-0.30*wear, 0.88-0.22*wear, chalkRaw) * tfmmtSmoothstep(0.0, 0.12, wear)
	chalkMask *= (0.45 + 0.55*chalkDetail)

	// Subtle dark athletic shoe heel scuffs.
	shoeNoise := tfmmtTileFBM(u, v, repeat*5, repeat*11, 3, seed^0x808)
	shoeScuff := tfmmtSmoothstep(0.73-0.18*wear, 0.90-0.14*wear, shoeNoise) * wear * 0.55

	// Classic gymnasium wrestling vinyl color (deep athletic navy-blue), overridable via -tint.
	baseVinyl := tfmmtRGB{0.13, 0.23, 0.40}
	if hasTint {
		baseVinyl = tint
	}

	// Subtle per-roll panel tone difference.
	panelHash := tfmmtHash2(tfmmtMod(panelIdx, repeat), 0, seed^0x809)
	panelTone := (panelHash - 0.5) * 0.03
	col := tfmmtRGB{
		r: baseVinyl.r + panelTone,
		g: baseVinyl.g + panelTone,
		b: baseVinyl.b + panelTone*1.1,
	}

	// Subtle leatherette pore shading & padded crown tone.
	col = tfmmtScaleRGB(col, 0.93+0.09*padWave+0.06*pebbleDome*grainFactor-0.06*pebblePore*grainFactor)
	// Slightly darker/glossier melted seam groove.
	col = tfmmtMixRGB(col, tfmmtScaleRGB(col, 0.62), grooveMask*0.75)
	col = tfmmtMixRGB(col, tfmmtScaleRGB(col, 1.07), beadMask*0.35)
	// Shoe heel scuffs.
	col = tfmmtMixRGB(col, tfmmtRGB{0.07, 0.08, 0.10}, shoeScuff*0.42)
	// Dusty white gymnastic chalk scuffs (accumulate on pebble tops and streaks).
	chalkCol := tfmmtRGB{0.91, 0.92, 0.89}
	col = tfmmtMixRGB(col, chalkCol, chalkMask*0.78)

	// Heightfield: padded vinyl cushion crown + fine pebbled leatherette grain + heat-welded seam groove/beads.
	hVal := 0.48 + 0.16*crown + 0.06*(padWave-0.5) + 0.11*pebbleH + 0.045*beadMask - 0.22*grooveMask + (microVar-0.5)*0.015

	// Roughness: satin athletic vinyl (~0.36), glossier on heat-weld beads, matte/chalky on chalk scuffs (~0.88).
	rough := 0.36 + (1.0-pebbleDome)*0.08*grainFactor + (padWave-0.5)*0.05
	rough = tfmmtLerp(rough, 0.26, beadMask*0.70)
	rough = tfmmtLerp(rough, 0.52, grooveMask*0.80)
	rough = tfmmtLerp(rough, 0.58, shoeScuff*0.65)
	rough = tfmmtLerp(rough, 0.90, chalkMask*0.92)

	crevice := grooveMask*0.85 + pebblePore*0.18*grainFactor
	return col, hVal, rough, crevice
}

func tfmmtHeightToNormal(height []float64, w, h int, strength float64) *image.NRGBA {
	normal := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := strength * float64(w) / 256.0
	scaleY := strength * float64(h) / 256.0

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// 3x3 toroidal Sobel gradient for crisp, noise-resilient tangent-space normals.
			tl := height[ym*w+xm]
			t := height[ym*w+x]
			tr := height[ym*w+xp]
			l := height[y*w+xm]
			r := height[y*w+xp]
			bl := height[yp*w+xm]
			b := height[yp*w+x]
			br := height[yp*w+xp]

			dx := ((tr + 2.0*r + br) - (tl + 2.0*l + bl)) * 0.125
			dy := ((bl + 2.0*b + br) - (tl + 2.0*t + tr)) * 0.125

			nx := -dx * scaleX
			ny := -dy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normal.SetNRGBA(x, y, color.NRGBA{
				R: tfmmtToByte(nx*0.5 + 0.5),
				G: tfmmtToByte(ny*0.5 + 0.5),
				B: tfmmtToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return normal
}

func tfmmtHeightToAO(height, crevice []float64, w, h, radius int, strength float64) (*image.Gray, float64) {
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	// 8 compass directions for fast, isotropic toroidal horizon occlusion.
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := height[idx]
			occ := 0.0
			for _, d := range dirs {
				maxRise := 0.0
				for step := 1; step <= radius; step++ {
					sx := (x + d[0]*step + w*radius) % w
					sy := (y + d[1]*step + h*radius) % h
					dh := height[sy*w+sx] - h0
					if dh > 0 {
						dist := float64(step)
						if d[0] != 0 && d[1] != 0 {
							dist *= 1.41421356237
						}
						rise := dh / (dist*0.18 + 0.25)
						if rise > maxRise {
							maxRise = rise
						}
					}
				}
				occ += tfmmtClamp(maxRise, 0, 1)
			}
			occ /= float64(len(dirs))
			combined := tfmmtClamp(occ*strength*0.65+crevice[idx]*strength*0.55, 0, 0.88)
			ao := tfmmtClamp(1.0-combined, 0.12, 1.0)
			aoImg.SetGray(x, y, color.Gray{Y: tfmmtToByte(ao)})
			sumAO += ao
		}
	}
	return aoImg, sumAO / float64(w*h)
}

func tfmmtSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += tfmmtPixelDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += tfmmtPixelDiff(c0, c1)
		count++
	}
	return sum / float64(count)
}

func tfmmtPixelDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tfmmtTileVoronoi(u, v float64, freqX, freqY int, seed uint64) (float64, float64, float64) {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	px := u * float64(freqX)
	py := v * float64(freqY)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestID float64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tfmmtMod(ix+dx, freqX)
			cy := tfmmtMod(iy+dy, freqY)
			rx := tfmmtHash2(cx, cy, seed^0x51A3)
			ry := tfmmtHash2(cx, cy, seed^0x9C71)
			vx := float64(dx) + 0.15 + 0.70*rx - fx
			vy := float64(dy) + 0.15 + 0.70*ry - fy
			dist := math.Hypot(vx, vy)
			if dist < f1 {
				f2 = f1
				f1 = dist
				bestID = tfmmtHash2(cx, cy, seed^0xD4E9)
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2 - f1, bestID
}

func tfmmtTileFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		sum += amp * tfmmtTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tfmmtTileValueNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	px := u * float64(freqX)
	py := v * float64(freqY)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tfmmtMod(ix, freqX)
	x1 := tfmmtMod(ix+1, freqX)
	y0 := tfmmtMod(iy, freqY)
	y1 := tfmmtMod(iy+1, freqY)

	n00 := tfmmtHash2(x0, y0, seed)
	n10 := tfmmtHash2(x1, y0, seed)
	n01 := tfmmtHash2(x0, y1, seed)
	n11 := tfmmtHash2(x1, y1, seed)

	nx0 := tfmmtLerp(n00, n10, sx)
	nx1 := tfmmtLerp(n01, n11, sx)
	return tfmmtLerp(nx0, nx1, sy)
}

func tfmmtHash2(ix, iy int, seed uint64) float64 {
	h := uint64(int64(ix))*0x9E3779B185EBCA87 ^ uint64(int64(iy))*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfmmtMod(a, n int) int {
	if n <= 0 {
		return 0
	}
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tfmmtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tfmmtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tfmmtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfmmtSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := tfmmtClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tfmmtMixRGB(a, b tfmmtRGB, t float64) tfmmtRGB {
	return tfmmtRGB{
		r: tfmmtLerp(a.r, b.r, t),
		g: tfmmtLerp(a.g, b.g, t),
		b: tfmmtLerp(a.b, b.b, t),
	}
}

func tfmmtScaleRGB(c tfmmtRGB, s float64) tfmmtRGB {
	return tfmmtRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tfmmtClampRGB(c tfmmtRGB) tfmmtRGB {
	return tfmmtRGB{
		r: tfmmtClamp(c.r, 0, 1),
		g: tfmmtClamp(c.g, 0, 1),
		b: tfmmtClamp(c.b, 0, 1),
	}
}

func tfmmtLuma(c tfmmtRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tfmmtToByte(v float64) uint8 {
	clamped := tfmmtClamp(v, 0, 1)
	return uint8(math.Round(clamped * 255.0))
}

func tfmmtRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
