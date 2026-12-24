package texsc

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tsclaDefaultSize   = 512
	tsclaMinSize       = 16
	tsclaMaxSize       = 4096
	tsclaDefaultRepeat = 4
	tsclaMinRepeat     = 1
	tsclaMaxRepeat     = 32
	tsclaDefaultStyle  = "steel"
	tsclaDefaultWear   = 0.35
	tsclaMinWear       = 0.0
	tsclaMaxWear       = 1.0
	tsclaDefaultSeed   = int64(42)
)

var TexscalesarmorCommand = &clikit.Command{
	Name:    "texscalesarmor",
	Summary: "Synthesize seamless procedural medieval steel scale mail, gilded dragon-scale cuirass, and oxidized bronze lamellar armor PBR maps",
	Define:  tsclaDefine,
}

type tsclaOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsclaReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsclaResult struct {
	clikit.Result
	tsclaReport
}

type tsclaRGB struct {
	r, g, b float64
}

type tsclaMaps struct {
	sizeW     int
	sizeH     int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tsclaReport
}

type tsclaScaleHit struct {
	hit        bool
	col        int
	row        int
	lx         float64 // horizontal offset from scale center, roughly [-0.5, 0.5]
	ly         float64 // vertical distance from scale top, roughly [0, scaleLen]
	normX      float64 // lx / halfWidth at current ly, roughly [-1, 1]
	normY      float64 // ly / scaleLen, [0, 1]
	edgeDist   float64 // positive distance inward from scale boundary
	overlapAO  float64 // analytical shadow cast by overlapping upper scales [0, 1] (0 = fully shadowed, 1 = unoccluded)
	layerDepth int     // relative row depth (0 = topmost hit)
}

func tsclaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", tsclaDefaultStyle, "scale armor `style` (steel, dragon, bronze)")
	size := clikit.SizeVar(fs, tsclaDefaultSize, tsclaMinSize, tsclaMaxSize)
	fs.IntVar(&repeat, "repeat", tsclaDefaultRepeat, fmt.Sprintf("seamless scale grid `repeat` factor (%d..%d)", tsclaMinRepeat, tsclaMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex base metal or lacquer tint override")
	fs.Float64Var(&wear, "wear", tsclaDefaultWear, fmt.Sprintf("surface wear, scratches, polish, and patina `intensity` (%g..%g)", tsclaMinWear, tsclaMaxWear))
	fs.Int64Var(&seed, "seed", tsclaDefaultSeed, "deterministic integer `seed` for forging, scratches, and patina")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex scalesarmor takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex scalesarmor requires -o <directory>")
		}

		style, err := tsclaParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tsclaCheckIntRange("repeat", repeat, tsclaMinRepeat, tsclaMaxRepeat); err != nil {
			return err
		}
		if err := tsclaCheckFloatRange("wear", wear, tsclaMinWear, tsclaMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tsclaParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tsclaOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tsclaGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tsclaResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texscalesarmor"},
			tsclaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsclaParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "steel", "dragon", "bronze":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected steel, dragon, or bronze, got %q", s)
	}
}

func tsclaCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsclaCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsclaParseHexColor(s string) (tsclaRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tsclaRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tsclaRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tsclaRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tsclaGenerateFiles(opts tsclaOptions) (tsclaReport, error) {
	maps, err := tsclaSynthesize(opts)
	if err != nil {
		return tsclaReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tsclaReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	outputs := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, out := range outputs {
		if err := tsclaWritePNG(out.path, out.img); err != nil {
			return tsclaReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tsclaWritePNG(path string, img image.Image) error {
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

func tsclaSynthesize(opts tsclaOptions) (*tsclaMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tsclaRGB
	if opts.Tint != "" {
		c, err := tsclaParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	// Always use even row and column counts so half-staggered scale rows wrap seamlessly.
	cols := opts.Repeat * 2
	rows := opts.Repeat * 2
	if opts.Style == "bronze" {
		// Lamellar plates are slightly taller/narrower than wide teardrop scales.
		cols = opts.Repeat * 2
		rows = opts.Repeat * 2
	}

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoAnalytical := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	wear := opts.Wear
	freqScale := opts.Repeat

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			hit := tsclaEvalScaleGrid(u, v, cols, rows, opts.Style, seedBase)

			// Multi-scale strictly periodic noise fields.
			macroNoise := tsclaTileFBM(u, v, 2*freqScale, 2*freqScale, 4, seedBase^0x101)
			detailNoise := tsclaTileFBM(u, v, 6*freqScale, 6*freqScale, 4, seedBase^0x202)
			microNoise := tsclaTileFBM(u, v, 16*freqScale, 16*freqScale, 3, seedBase^0x303)
			scratchNoise := tsclaTileFBM(u, v, 20*freqScale, 4*freqScale, 3, seedBase^0x404)

			var (
				col   tsclaRGB
				hVal  float64
				rough float64
				aoVal float64
			)

			switch opts.Style {
			case "steel":
				col, hVal, rough, aoVal = tsclaShadeSteel(
					u, v, hit, freqScale, wear, hasTint, tintColor,
					macroNoise, detailNoise, microNoise, scratchNoise, seedBase,
				)
			case "dragon":
				col, hVal, rough, aoVal = tsclaShadeDragon(
					u, v, hit, freqScale, wear, hasTint, tintColor,
					macroNoise, detailNoise, microNoise, scratchNoise, seedBase,
				)
			case "bronze":
				col, hVal, rough, aoVal = tsclaShadeBronze(
					u, v, hit, freqScale, wear, hasTint, tintColor,
					macroNoise, detailNoise, microNoise, scratchNoise, seedBase,
				)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = tsclaClamp(hVal, 0, 1)
			rough = tsclaClamp(rough, 0.04, 0.98)
			aoVal = tsclaClamp(aoVal, 0.05, 1.0)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoAnalytical[idx] = aoVal

			r8 := tsclaToByte(col.r)
			g8 := tsclaToByte(col.g)
			b8 := tsclaToByte(col.b)
			off := idx * 4
			albedoImg.Pix[off+0] = r8
			albedoImg.Pix[off+1] = g8
			albedoImg.Pix[off+2] = b8
			albedoImg.Pix[off+3] = 255

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
		}
	}

	normalStrength := 3.6
	switch opts.Style {
	case "dragon":
		normalStrength = 4.2
	case "bronze":
		normalStrength = 3.8
	}

	normalImg := tsclaBuildNormalMap(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tsclaBuildAOMap(heightBuf, aoAnalytical, w, h)
	roughImg := tsclaGrayImage(roughBuf, w, h)
	heightImg := tsclaGrayImage(heightBuf, w, h)

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tsclaComputeSeamlessDiff(albedoImg, heightImg)

	rep := tsclaReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             wear,
		Seed:             opts.Seed,
		MeanLuminance:    meanLuma,
		ContrastStdDev:   math.Sqrt(variance),
		MeanHeight:       sumHeight * invN,
		MeanRoughness:    sumRough * invN,
		MeanAO:           meanAO,
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		rep.Size = w
	}

	return &tsclaMaps{
		sizeW:     w,
		sizeH:     h,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tsclaEvalScaleGrid evaluates overlapping staggered scale plates in seamless tile space.
// Upper rows (smaller dr) overlap lower rows, casting an analytical occlusion shadow onto the
// exposed portion of the scale underneath.
func tsclaEvalScaleGrid(u, v float64, cols, rows int, style string, seed uint64) tsclaScaleHit {
	gx := u * float64(cols)
	gy := v * float64(rows)
	r0 := int(math.Floor(gy))

	scaleLen := 1.64
	shadowReach := 0.24
	if style == "dragon" {
		scaleLen = 1.72
		shadowReach = 0.26
	} else if style == "bronze" {
		scaleLen = 1.46
		shadowReach = 0.22
	}

	best := tsclaScaleHit{overlapAO: 1.0}
	minUpperDist := 1e9

	// Iterate from upper rows (dr = -2) to lower rows (dr = +1).
	// The first hit is the topmost overlapping plate; any upper plate that misses
	// still contributes a cast AO shadow near its bottom contour.
	for dr := -2; dr <= 1; dr++ {
		r := r0 + dr
		rw := tsclaMod(r, rows)
		stagger := 0.0
		if rw%2 == 1 {
			stagger = 0.5
		}

		cx := gx - stagger
		c0 := int(math.Floor(cx))

		for dc := -1; dc <= 1; dc++ {
			c := c0 + dc
			cw := tsclaMod(c, cols)

			// Subtle deterministic per-scale jitter so armor feels hand-assembled.
			jHash := tsclaHash2D(cw, rw, seed^0x55AA)
			jx := (jHash - 0.5) * 0.022
			jy := (tsclaHash2D(cw, rw, seed^0xAA55) - 0.5) * 0.018

			lx := cx - (float64(c) + 0.5) + jx
			ly := gy - float64(r) + jy

			if ly < -0.15 || ly > scaleLen+shadowReach {
				continue
			}

			signedDist, halfW := tsclaScaleSDF(lx, ly, scaleLen, style)

			if !best.hit {
				if signedDist <= 0 {
					normX := 0.0
					if halfW > 1e-4 {
						normX = tsclaClamp(lx/halfW, -1, 1)
					}
					best = tsclaScaleHit{
						hit:        true,
						col:        cw,
						row:        rw,
						lx:         lx,
						ly:         ly,
						normX:      normX,
						normY:      tsclaClamp(ly/scaleLen, 0, 1),
						edgeDist:   -signedDist,
						overlapAO:  1.0,
						layerDepth: dr,
					}
				} else if ly > 0.25 && signedDist < minUpperDist {
					// Track distance outside an upper scale's lower contour for cast shadow.
					minUpperDist = signedDist
				}
			}
		}
	}

	if best.hit && minUpperDist < shadowReach {
		// Smooth deep crevice shadow immediately beneath the overlapping upper scale edge.
		t := tsclaClamp(minUpperDist/shadowReach, 0, 1)
		best.overlapAO = 0.28 + 0.72*tsclaSmoothstep(0, 1, t)
	}
	return best
}

// tsclaScaleSDF returns an approximate signed distance to a single scale plate boundary
// (negative inside, positive outside) along with the plate's half-width at height ly.
func tsclaScaleSDF(lx, ly, scaleLen float64, style string) (float64, float64) {
	ax := math.Abs(lx)

	switch style {
	case "steel":
		// Overlapping medieval teardrop scale plate: rounded shoulders tapering to a pointed-round tip.
		t := ly / scaleLen
		if t < 0 {
			return -ly, 0.44
		}
		if t > 1 {
			return math.Hypot(ax, ly-scaleLen), 0.01
		}
		// Width profile: gentle shoulder bulge around t=0.28, then teardrop taper to tip.
		var halfW float64
		if t < 0.30 {
			u := (0.30 - t) / 0.30
			halfW = 0.475 - 0.045*u*u
		} else {
			u := (t - 0.30) / 0.70
			halfW = 0.475 * math.Pow(math.Max(0, 1.0-u*u), 0.72)
		}
		dx := ax - halfW
		dyBottom := ly - scaleLen
		dyTop := -ly
		if dx <= 0 && dyBottom <= 0 && dyTop <= 0 {
			// Inside: distance to nearest boundary.
			tipDist := (scaleLen - ly) * 0.65
			sideDist := halfW - ax
			return -math.Min(sideDist, tipDist), halfW
		}
		return math.Hypot(math.Max(dx, 0), math.Max(dyBottom, 0)), halfW

	case "dragon":
		// Ornate flared dragon-scale leaf plate with swept S-curve sides and pointed crest tip.
		t := ly / scaleLen
		if t < 0 {
			return -ly, 0.46
		}
		if t > 1 {
			return math.Hypot(ax, ly-scaleLen), 0.01
		}
		// Flared upper shoulders, slight waist, then crisp leaf-point taper.
		var halfW float64
		if t < 0.34 {
			u := (0.34 - t) / 0.34
			halfW = 0.495 - 0.04*u*u
		} else {
			u := (t - 0.34) / 0.66
			// Slight ogee/leaf sweep toward tip.
			halfW = 0.495 * math.Pow(math.Max(0, 1.0-u), 0.82) * (1.0 + 0.14*math.Sin(u*math.Pi))
		}
		dx := ax - halfW
		dyBottom := ly - scaleLen
		if dx <= 0 && dyBottom <= 0 {
			tipDist := (scaleLen - ly) * 0.58
			sideDist := halfW - ax
			return -math.Min(sideDist, tipDist), halfW
		}
		return math.Hypot(math.Max(dx, 0), math.Max(dyBottom, 0)), halfW

	default:
		// "bronze": rectangular Roman/Eastern lamellar plate with rounded bottom corners.
		halfW := 0.465
		cornerR := 0.16
		// Rounded-box SDF centered at (0, scaleLen*0.5), half-extents (halfW, scaleLen*0.5).
		hy := scaleLen * 0.5
		cy := ly - hy
		// Keep top corners sharper and bottom corners more generously rounded.
		r := cornerR
		if cy < 0 {
			r = 0.05
		}
		qx := ax - (halfW - r)
		qy := math.Abs(cy) - (hy - r)
		outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
		inside := math.Min(math.Max(qx, qy), 0)
		return outside + inside - r, halfW
	}
}

func tsclaShadeSteel(
	u, v float64,
	hit tsclaScaleHit,
	freqScale int,
	wear float64,
	hasTint bool,
	tint tsclaRGB,
	macroN, detailN, microN, scratchN float64,
	seed uint64,
) (tsclaRGB, float64, float64, float64) {
	// Dark leather/chain backing visible in tiny gaps between scales.
	if !hit.hit {
		backCol := tsclaRGB{0.09 + 0.03*detailN, 0.08 + 0.025*detailN, 0.085 + 0.025*detailN}
		return backCol, 0.06 + 0.03*microN, 0.84, 0.16
	}

	scaleRand := tsclaHash2D(hit.col, hit.row, seed^0x1111)
	scaleTone := (scaleRand - 0.5) * 0.10

	// Convex plate dome + raised vertical center ridge + beveled perimeter.
	dome := math.Max(0, 1.0-hit.normX*hit.normX*0.72)
	bevel := tsclaSmoothstep(0.0, 0.085, hit.edgeDist)
	ridgeWidth := 0.22 * (1.0 - 0.35*hit.normY)
	ridge := math.Exp(-(hit.lx*hit.lx)/(ridgeWidth*ridgeWidth*0.28)) * tsclaSmoothstep(0.10, 0.35, hit.normY) * (1.0 - 0.22*hit.normY)

	// Hammer-forged peen dimples (periodic Voronoi cells).
	peenCell, peenEdge := tsclaTileVoronoi(u, v, 10*freqScale, 10*freqScale, seed^0x3311)
	peenDimple := (peenEdge - 0.35) * 0.045 * (0.55 + 0.45*wear)

	// Twin brass rivets near the upper shoulders of each scale.
	rivetR := 0.068
	rivetY := 0.54
	rivetX := 0.20
	dLeft := math.Hypot(hit.lx+rivetX, hit.ly-rivetY)
	dRight := math.Hypot(hit.lx-rivetX, hit.ly-rivetY)
	dRivet := math.Min(dLeft, dRight)
	rivetMask := 1.0 - tsclaSmoothstep(rivetR*0.72, rivetR, dRivet)
	rivetDome := 0.0
	if dRivet < rivetR {
		rn := dRivet / rivetR
		rivetDome = math.Sqrt(math.Max(0, 1.0-rn*rn))
	}
	rivetHalo := tsclaSmoothstep(rivetR*0.85, rivetR*1.45, dRivet)
	rivetAO := 0.62 + 0.38*rivetHalo

	// Combine heightfield.
	hVal := 0.22 + 0.36*bevel + 0.14*dome + 0.16*ridge + peenDimple + (microN-0.5)*0.025
	hVal += rivetDome * 0.16
	// Slight downward slope along scale length for realistic shingle overlap step.
	hVal += (hit.normY - 0.45) * 0.08
	hVal = tsclaClamp(hVal, 0.05, 0.99)

	// Base forged steel albedo.
	steelBase := tsclaRGB{0.50, 0.53, 0.58}
	if hasTint {
		steelBase = tint
	}
	steelCol := tsclaRGB{
		r: tsclaClamp(steelBase.r+scaleTone+(macroN-0.5)*0.07+(peenCell-0.5)*0.04, 0.05, 0.98),
		g: tsclaClamp(steelBase.g+scaleTone+(macroN-0.5)*0.07+(peenCell-0.5)*0.04, 0.05, 0.98),
		b: tsclaClamp(steelBase.b+scaleTone*1.05+(macroN-0.5)*0.06+(peenCell-0.5)*0.04, 0.05, 0.98),
	}

	// Raised ridge and beveled edges catch brighter burnished steel highlights.
	edgeHighlight := (1.0 - tsclaSmoothstep(0.02, 0.11, hit.edgeDist)) * bevel
	polishMask := tsclaClamp(ridge*0.65+edgeHighlight*0.55, 0, 1) * (0.45 + 0.55*wear)
	burnishCol := tsclaRGB{
		r: tsclaClamp(steelBase.r*1.28+0.10, 0, 1),
		g: tsclaClamp(steelBase.g*1.28+0.11, 0, 1),
		b: tsclaClamp(steelBase.b*1.30+0.12, 0, 1),
	}
	steelCol = tsclaLerpRGB(steelCol, burnishCol, polishMask*0.55)

	// Fine metallic battle scratches modulated by wear.
	scratch := tsclaSmoothstep(0.68, 0.88, scratchN) * wear * 0.45
	steelCol = tsclaLerpRGB(steelCol, burnishCol, scratch)

	// Crevice grime & oil tarnish in shadowed overlap pockets.
	grimeMask := tsclaClamp((1.0-hit.overlapAO)*0.85+(1.0-rivetHalo)*0.35+(detailN-0.45)*0.35*wear, 0, 1) * (0.35 + 0.65*wear)
	grimeCol := tsclaRGB{0.15, 0.14, 0.13}
	steelCol = tsclaLerpRGB(steelCol, grimeCol, grimeMask*0.55)

	// Twin brass rivets.
	brassBase := tsclaRGB{0.78, 0.61, 0.30}
	brassTarnish := tsclaRGB{0.34, 0.25, 0.13}
	brassCol := tsclaLerpRGB(brassBase, brassTarnish, (1.0-rivetDome)*0.55+wear*0.25)
	brassCol = tsclaRGB{
		r: tsclaClamp(brassCol.r+(microN-0.5)*0.05, 0, 1),
		g: tsclaClamp(brassCol.g+(microN-0.5)*0.05, 0, 1),
		b: tsclaClamp(brassCol.b+(microN-0.5)*0.04, 0, 1),
	}

	col := tsclaLerpRGB(steelCol, brassCol, rivetMask)

	// Roughness: forged satin steel, lower on burnished ridges/rivet tops, rougher in grime.
	steelRough := 0.31 + (detailN-0.5)*0.12 + wear*0.10 - polishMask*0.14 - scratch*0.10 + grimeMask*0.32
	rivetRough := 0.20 + (1.0-rivetDome)*0.16 + wear*0.08
	rough := tsclaLerp(steelRough, rivetRough, rivetMask)

	// Inter-scale AO combined with bevel edge darkening and rivet contact shadow.
	aoVal := hit.overlapAO * rivetAO * (0.72 + 0.28*bevel)
	return col, hVal, rough, aoVal
}

func tsclaShadeDragon(
	u, v float64,
	hit tsclaScaleHit,
	freqScale int,
	wear float64,
	hasTint bool,
	tint tsclaRGB,
	macroN, detailN, microN, scratchN float64,
	seed uint64,
) (tsclaRGB, float64, float64, float64) {
	if !hit.hit {
		backCol := tsclaRGB{0.10, 0.05, 0.04}
		return backCol, 0.05 + 0.02*microN, 0.86, 0.14
	}

	scaleRand := tsclaHash2D(hit.col, hit.row, seed^0x2222)
	scaleTone := (scaleRand - 0.5) * 0.08

	bevel := tsclaSmoothstep(0.0, 0.065, hit.edgeDist)
	dome := math.Max(0, 1.0-hit.normX*hit.normX*0.65)

	// Central dragon-scale spine crest.
	spineW := 0.15 * (1.0 - 0.35*hit.normY)
	spine := math.Exp(-(hit.lx*hit.lx)/(spineW*spineW*0.30)) * tsclaSmoothstep(0.06, 0.25, hit.normY)

	// Fluted leaf-ridge bevels radiating diagonally downward from the central spine.
	flutePhase := (math.Abs(hit.lx)*5.5 - hit.ly*2.2) * math.Pi * 2.0
	fluteWave := 0.5 + 0.5*math.Cos(flutePhase)
	fluteFade := tsclaSmoothstep(0.05, 0.18, math.Abs(hit.lx)) * tsclaSmoothstep(0.06, 0.16, hit.edgeDist)
	flutes := fluteWave * fluteFade

	// Embossed gold edge filigree band + inner scalloped gold trim + crest filigree.
	outerRim := (1.0 - tsclaSmoothstep(0.055, 0.095, hit.edgeDist)) * tsclaSmoothstep(0.0, 0.022, hit.edgeDist)
	scallopMod := 0.012 * math.Sin(hit.ly*18.0+math.Abs(hit.lx)*14.0)
	innerFiligree := math.Exp(-math.Pow((hit.edgeDist-(0.125+scallopMod))/0.018, 2.0))
	crestGold := tsclaSmoothstep(0.55, 0.85, spine)
	goldMask := tsclaClamp(math.Max(math.Max(outerRim, innerFiligree*0.88), crestGold*0.92), 0, 1)

	// Subtle ornamental beading along the gold rim.
	beadWave := 0.5 + 0.5*math.Sin((hit.ly*26.0+hit.lx*18.0)*math.Pi)
	goldRelief := outerRim*(0.11+0.03*beadWave) + innerFiligree*0.06 + crestGold*0.12

	// Heightfield.
	hVal := 0.20 + 0.32*bevel + 0.12*dome + 0.14*spine + 0.07*flutes + goldRelief + (microN-0.5)*0.02
	hVal += (hit.normY - 0.42) * 0.07
	hVal = tsclaClamp(hVal, 0.05, 0.99)

	// Deep crimson-lacquered dragon-scale body (or tint override).
	crimsonBase := tsclaRGB{0.54, 0.08, 0.10}
	if hasTint {
		crimsonBase = tint
	}
	crimsonDark := tsclaRGB{crimsonBase.r * 0.45, crimsonBase.g * 0.42, crimsonBase.b * 0.45}
	crimsonBright := tsclaRGB{
		r: tsclaClamp(crimsonBase.r*1.32+0.06, 0, 1),
		g: tsclaClamp(crimsonBase.g*1.25+0.03, 0, 1),
		b: tsclaClamp(crimsonBase.b*1.22+0.03, 0, 1),
	}
	bodyCol := tsclaLerpRGB(crimsonDark, crimsonBright, tsclaClamp(0.45+0.35*flutes+0.25*dome+scaleTone+(macroN-0.5)*0.12, 0, 1))

	// Rich burnished royal gold filigree and crest.
	goldBase := tsclaRGB{0.89, 0.71, 0.28}
	goldHighlight := tsclaRGB{0.97, 0.86, 0.48}
	goldTarnish := tsclaRGB{0.46, 0.33, 0.12}
	goldCol := tsclaLerpRGB(goldBase, goldHighlight, tsclaClamp(spine*0.6+beadWave*0.3+(macroN-0.5)*0.15, 0, 1))
	goldCol = tsclaLerpRGB(goldCol, goldTarnish, (1.0-hit.overlapAO)*0.65+wear*detailN*0.30)

	// Wear adds subtle lacquer edge scratches revealing dark metallic undercoat.
	scratch := tsclaSmoothstep(0.72, 0.90, scratchN) * wear * 0.40 * (1.0 - goldMask*0.5)
	underMetal := tsclaRGB{0.34, 0.30, 0.28}
	bodyCol = tsclaLerpRGB(bodyCol, underMetal, scratch)

	col := tsclaLerpRGB(bodyCol, goldCol, goldMask)
	// Darken deep inter-scale overlap shadow.
	col = tsclaLerpRGB(tsclaRGB{0.10, 0.04, 0.04}, col, 0.35+0.65*hit.overlapAO)

	// Low-roughness burnished crests & gold filigree, glossy crimson enamel body.
	bodyRough := 0.29 + (detailN-0.5)*0.08 + wear*0.14 - flutes*0.05 + (1.0-hit.overlapAO)*0.30
	goldRough := 0.16 + (microN-0.5)*0.05 + wear*0.09 - crestGold*0.04 + (1.0-hit.overlapAO)*0.22
	rough := tsclaLerp(bodyRough, goldRough, goldMask)

	// Suppress unused warning if freqScale is only needed for noise consistency.
	_ = freqScale

	aoVal := hit.overlapAO * (0.70 + 0.30*bevel) * (0.86 + 0.14*(1.0-innerFiligree*0.5))
	return col, hVal, rough, aoVal
}

func tsclaShadeBronze(
	u, v float64,
	hit tsclaScaleHit,
	freqScale int,
	wear float64,
	hasTint bool,
	tint tsclaRGB,
	macroN, detailN, microN, scratchN float64,
	seed uint64,
) (tsclaRGB, float64, float64, float64) {
	if !hit.hit {
		// Dark oiled backing leather between lamellar plates.
		backCol := tsclaRGB{0.13 + 0.03*detailN, 0.09 + 0.02*detailN, 0.06 + 0.015*detailN}
		return backCol, 0.07 + 0.03*microN, 0.84, 0.18
	}

	scaleRand := tsclaHash2D(hit.col, hit.row, seed^0x3333)
	scaleTone := (scaleRand - 0.5) * 0.10

	// Crisp chamfered rectangular-rounded lamellar plate with subtle inner recessed panel.
	bevel := tsclaSmoothstep(0.0, 0.065, hit.edgeDist)
	innerGroove := math.Exp(-math.Pow((hit.edgeDist-0.115)/0.016, 2.0))
	dome := math.Max(0, 1.0-hit.normX*hit.normX*0.35)

	// Leather lacing thongs: horizontal cord band + twin vertical stitches on each lame.
	laceBandY := 0.56
	laceHalfH := 0.052
	dHorizLace := math.Abs(hit.ly-laceBandY) / laceHalfH
	horizLace := (1.0 - tsclaSmoothstep(0.65, 1.05, dHorizLace)) * tsclaSmoothstep(0.04, 0.10, hit.edgeDist)

	// Twin vertical lacing stitches crossing the horizontal band.
	stitchX := 0.25
	dVertX := math.Min(math.Abs(hit.lx+stitchX), math.Abs(hit.lx-stitchX))
	dVertY := math.Abs(hit.ly - laceBandY)
	vertLace := (1.0 - tsclaSmoothstep(0.035, 0.062, dVertX)) * (1.0 - tsclaSmoothstep(0.16, 0.21, dVertY))

	laceMask := tsclaClamp(math.Max(horizLace, vertLace), 0, 1)
	laceProfile := 0.0
	if horizLace > 0 {
		t := tsclaClamp(dHorizLace, 0, 1)
		laceProfile = math.Max(laceProfile, math.Sqrt(math.Max(0, 1.0-t*t))*0.10)
	}
	if vertLace > 0 {
		t := tsclaClamp(dVertX/0.062, 0, 1)
		laceProfile = math.Max(laceProfile, math.Sqrt(math.Max(0, 1.0-t*t))*0.13)
	}

	// Dark lacing holes just beside the vertical stitches.
	dHole := math.Min(
		math.Hypot(hit.lx+stitchX, hit.ly-(laceBandY+0.19)),
		math.Hypot(hit.lx-stitchX, hit.ly-(laceBandY+0.19)),
	)
	holeMask := 1.0 - tsclaSmoothstep(0.025, 0.048, dHole)

	// Subtle hammered bronze texture.
	hammerCell, _ := tsclaTileVoronoi(u, v, 8*freqScale, 8*freqScale, seed^0x4433)

	// Heightfield.
	hVal := 0.24 + 0.34*bevel + 0.09*dome - 0.045*innerGroove + (hammerCell-0.5)*0.025 + (microN-0.5)*0.02
	hVal += laceProfile - holeMask*0.14
	hVal += (hit.normY - 0.45) * 0.06
	hVal = tsclaClamp(hVal, 0.05, 0.99)

	// Base antique bronze albedo.
	bronzeBase := tsclaRGB{0.62, 0.45, 0.25}
	if hasTint {
		bronzeBase = tint
	}
	bronzeCol := tsclaRGB{
		r: tsclaClamp(bronzeBase.r+scaleTone+(macroN-0.5)*0.08+(hammerCell-0.5)*0.04, 0.05, 0.98),
		g: tsclaClamp(bronzeBase.g+scaleTone*0.9+(macroN-0.5)*0.07+(hammerCell-0.5)*0.04, 0.05, 0.98),
		b: tsclaClamp(bronzeBase.b+scaleTone*0.75+(macroN-0.5)*0.06+(hammerCell-0.5)*0.03, 0.05, 0.98),
	}

	// Worn polished golden-bronze high edges & outer corners.
	edgeWearMask := (1.0 - tsclaSmoothstep(0.015, 0.095, hit.edgeDist)) * bevel * (0.45 + 0.55*wear)
	polishedBronze := tsclaRGB{
		r: tsclaClamp(bronzeBase.r*1.32+0.08, 0, 1),
		g: tsclaClamp(bronzeBase.g*1.36+0.07, 0, 1),
		b: tsclaClamp(bronzeBase.b*1.38+0.06, 0, 1),
	}
	bronzeCol = tsclaLerpRGB(bronzeCol, polishedBronze, edgeWearMask*0.65)
	bronzeCol = tsclaLerpRGB(bronzeCol, polishedBronze, tsclaSmoothstep(0.72, 0.90, scratchN)*wear*0.30)

	// Verdigris copper-carbonate patina settling in crevices, grooves, overlap ledges, and lace borders.
	creviceFactor := tsclaClamp((1.0-hit.overlapAO)*0.95+innerGroove*0.70+holeMask*0.55+(1.0-bevel)*0.30, 0, 1)
	patinaNoise := 0.55*detailN + 0.45*macroN
	patinaMask := tsclaSmoothstep(0.32-0.20*wear, 0.78-0.18*wear, creviceFactor*0.75+patinaNoise*0.55) * (0.30 + 0.70*wear)
	patinaMask *= (1.0 - edgeWearMask*0.75) * (1.0 - laceMask)
	patinaMask = tsclaClamp(patinaMask, 0, 1)

	verdigrisLight := tsclaRGB{0.31, 0.62, 0.54}
	verdigrisDark := tsclaRGB{0.18, 0.42, 0.37}
	verdigrisCol := tsclaLerpRGB(verdigrisDark, verdigrisLight, tsclaClamp(detailN*0.7+microN*0.3, 0, 1))
	metalCol := tsclaLerpRGB(bronzeCol, verdigrisCol, patinaMask)

	// Darken lacing holes.
	metalCol = tsclaLerpRGB(metalCol, tsclaRGB{0.08, 0.06, 0.04}, holeMask*0.85)

	// Oiled rawhide leather lacing thongs.
	leatherBase := tsclaRGB{0.28, 0.17, 0.10}
	leatherHighlight := tsclaRGB{0.42, 0.27, 0.16}
	leatherCol := tsclaLerpRGB(leatherBase, leatherHighlight, tsclaClamp(laceProfile*6.0+(microN-0.5)*0.25, 0, 1))
	col := tsclaLerpRGB(metalCol, leatherCol, laceMask)

	// Roughness: satin antique bronze, polished low-roughness high edges, matte verdigris & leather.
	bronzeRough := 0.38 + (detailN-0.5)*0.10 - edgeWearMask*0.18
	metalRough := tsclaLerp(bronzeRough, 0.80+(microN-0.5)*0.08, patinaMask)
	leatherRough := 0.74 + (microN-0.5)*0.10
	rough := tsclaLerp(metalRough, leatherRough, laceMask)

	// AO: inter-scale overlap shadow, lace contact shadow, groove, and hole depth.
	laceContactAO := 1.0 - 0.25*(1.0-tsclaSmoothstep(0.05, 0.11, math.Abs(hit.ly-laceBandY)))*(1.0-laceMask)
	aoVal := hit.overlapAO * laceContactAO * (0.74 + 0.26*bevel) * (1.0 - holeMask*0.55) * (1.0 - innerGroove*0.15)
	return col, hVal, rough, aoVal
}

func tsclaBuildNormalMap(height []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*float64(w)/256.0, 1.2)
	scaleY := max(strength*float64(h)/256.0, 1.2)
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// Periodic 3x3 Sobel kernel for clean, tileable tangent-space gradients.
			tl := height[ym*w+xm]
			tc := height[ym*w+x]
			tr := height[ym*w+xp]
			ml := height[y*w+xm]
			mr := height[y*w+xp]
			bl := height[yp*w+xm]
			bc := height[yp*w+x]
			br := height[yp*w+xp]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25 * scaleX
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25 * scaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := (y*w + x) * 4
			img.Pix[off+0] = tsclaToByte(nx*0.5 + 0.5)
			img.Pix[off+1] = tsclaToByte(ny*0.5 + 0.5)
			img.Pix[off+2] = tsclaToByte(nz*0.5 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func tsclaBuildAOMap(height, analytical []float64, w, h int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// The occlusion taps are isotropic in pixels, so their radii follow the shorter side.
	rSmall := max(1, min(w, h)/128)
	rMed := max(2, min(w, h)/48)

	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := height[idx]

			var occ float64
			for _, o := range offsets {
				xs := (x + o[0]*rSmall + w) % w
				ys := (y + o[1]*rSmall + h) % h
				ds := height[ys*w+xs] - h0
				if ds > 0 {
					occ += ds
				}
				xm := (x + o[0]*rMed + w) % w
				ym := (y + o[1]*rMed + h) % h
				dm := height[ym*w+xm] - h0
				if dm > 0 {
					occ += dm * 0.75
				}
			}
			// Combine multi-tap horizon occlusion with analytical inter-scale overlap AO.
			heightAO := tsclaClamp(1.0-occ*0.42, 0.25, 1.0)
			ao := tsclaClamp(analytical[idx]*heightAO, 0.05, 1.0)
			sumAO += ao

			v8 := tsclaToByte(ao)
			off := idx * 4
			img.Pix[off+0] = v8
			img.Pix[off+1] = v8
			img.Pix[off+2] = v8
			img.Pix[off+3] = 255
		}
	}
	return img, sumAO / float64(w*h)
}

func tsclaGrayImage(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, v := range buf {
		b := tsclaToByte(v)
		off := i * 4
		img.Pix[off+0] = b
		img.Pix[off+1] = b
		img.Pix[off+2] = b
		img.Pix[off+3] = 255
	}
	return img
}

func tsclaComputeSeamlessDiff(albedo, heightImg *image.NRGBA) float64 {
	b := albedo.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		lOff := y * albedo.Stride
		rOff := y*albedo.Stride + (w-1)*4
		sum += math.Abs(float64(albedo.Pix[lOff])-float64(albedo.Pix[rOff])) / 255.0
		sum += math.Abs(float64(heightImg.Pix[lOff])-float64(heightImg.Pix[rOff])) / 255.0
	}
	for x := 0; x < w; x++ {
		tOff := x * 4
		bOff := (h-1)*albedo.Stride + x*4
		sum += math.Abs(float64(albedo.Pix[tOff])-float64(albedo.Pix[bOff])) / 255.0
		sum += math.Abs(float64(heightImg.Pix[tOff])-float64(heightImg.Pix[bOff])) / 255.0
	}
	return sum / float64(2*(w+h))
}

func tsclaTileFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := periodX, periodY
	for i := 0; i < octaves; i++ {
		sum += amp * tsclaTileValueNoise(u, v, px, py, seed+uint64(i)*0x9E3779B9)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tsclaTileValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)
	sx := tx * tx * (3 - 2*tx)
	sy := ty * ty * (3 - 2*ty)

	x0 := tsclaMod(ix, periodX)
	x1 := tsclaMod(ix+1, periodX)
	y0 := tsclaMod(iy, periodY)
	y1 := tsclaMod(iy+1, periodY)

	n00 := tsclaHash2D(x0, y0, seed)
	n10 := tsclaHash2D(x1, y0, seed)
	n01 := tsclaHash2D(x0, y1, seed)
	n11 := tsclaHash2D(x1, y1, seed)

	nx0 := tsclaLerp(n00, n10, sx)
	nx1 := tsclaLerp(n01, n11, sx)
	return tsclaLerp(nx0, nx1, sy)
}

func tsclaTileVoronoi(u, v float64, periodX, periodY int, seed uint64) (float64, float64) {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	bestD1 := 1e9
	bestD2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tsclaMod(ix+dx, periodX)
			cy := tsclaMod(iy+dy, periodY)
			px := float64(ix+dx) + 0.15 + 0.70*tsclaHash2D(cx, cy, seed^0x1357)
			py := float64(iy+dy) + 0.15 + 0.70*tsclaHash2D(cx, cy, seed^0x2468)
			d := math.Hypot(fx-px, fy-py)
			if d < bestD1 {
				bestD2 = bestD1
				bestD1 = d
				bestID = tsclaHash2D(cx, cy, seed^0x9753)
			} else if d < bestD2 {
				bestD2 = d
			}
		}
	}
	edge := 1.0 - tsclaSmoothstep(0.0, 0.25, bestD2-bestD1)
	return bestID, edge
}

func tsclaHash2D(x, y int, seed uint64) float64 {
	h := uint64(uint32(x))*0x9E3779B185EBCA87 ^ uint64(uint32(y))*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsclaMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tsclaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsclaLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsclaLerpRGB(a, b tsclaRGB, t float64) tsclaRGB {
	t = tsclaClamp(t, 0, 1)
	return tsclaRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsclaSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsclaClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func tsclaToByte(v float64) uint8 {
	v = tsclaClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}
