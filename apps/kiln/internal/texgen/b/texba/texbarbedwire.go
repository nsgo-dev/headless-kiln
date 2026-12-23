package texba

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

const (
	tbrbwDefaultStyle  = "twisted"
	tbrbwDefaultSize   = 512
	tbrbwMinSize       = 16
	tbrbwMaxSize       = 4096
	tbrbwDefaultRepeat = 2
	tbrbwMinRepeat     = 1
	tbrbwMaxRepeat     = 16
	tbrbwDefaultWear   = 0.35
	tbrbwMinWear       = 0.0
	tbrbwMaxWear       = 1.0
	tbrbwDefaultSeed   = int64(1)
)

var tbrbwStyles = []string{"twisted", "razor", "rusted"}

var TexbarbedwireCommand = &clikit.Command{
	Name:    "texbarbedwire",
	Summary: "Synthesize seamless procedural barbed wire, razor concertina, and rusted perimeter wire PBR textures",
	Define:  tbrbwDefine,
}

type tbrbwOptions struct {
	OutDir string
	Style  string
	Size   int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrbwReport struct {
	Out              string  `json:"out"`
	Style            string  `json:"style"`
	Size             int     `json:"size"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrbwResult struct {
	clikit.Result
	tbrbwReport
}

type tbrbwRGB struct {
	r, g, b float64
}

type tbrbwMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type tbrbwGeomSample struct {
	covered    bool
	height     float64
	aoBias     float64
	crevice    float64
	bevelEdge  float64
	isBarb     bool
	isCoreWire bool
	strandDir  float64
}

func tbrbwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		size   int
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&style, "style", tbrbwDefaultStyle, "barbed wire `style` ("+strings.Join(tbrbwStyles, ", ")+")")
	fs.IntVar(&size, "size", tbrbwDefaultSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", tbrbwMinSize, tbrbwMaxSize))
	fs.IntVar(&repeat, "repeat", tbrbwDefaultRepeat, fmt.Sprintf("wire run `repeats` per tile (%d..%d)", tbrbwMinRepeat, tbrbwMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color override for wire tint")
	fs.Float64Var(&wear, "wear", tbrbwDefaultWear, fmt.Sprintf("corrosion, grime, and scratch `wear` intensity (%g..%g)", tbrbwMinWear, tbrbwMaxWear))
	fs.Int64Var(&seed, "seed", tbrbwDefaultSeed, "deterministic integer `seed` for weathering and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex barbedwire takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex barbedwire requires -o <directory>")
		}

		normStyle, err := tbrbwParseStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if size < tbrbwMinSize || size > tbrbwMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tbrbwMinSize, tbrbwMaxSize, size)
		}
		if repeat < tbrbwMinRepeat || repeat > tbrbwMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbrbwMinRepeat, tbrbwMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tbrbwMinWear || wear > tbrbwMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tbrbwMinWear, tbrbwMaxWear, wear)
		}

		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := tbrbwParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tbrbwOptions{
			OutDir: outDir,
			Style:  normStyle,
			Size:   size,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		rep, err := tbrbwGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tbrbwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbarbedwire"},
			tbrbwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				rep.Out, rep.Size, rep.Size, rep.Style, rep.Repeat, rep.Wear, rep.Seed,
				rep.MeanLuminance, rep.MeanRoughness, rep.MeanAO, rep.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrbwParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "twisted", "razor", "rusted":
		return v, nil
	default:
		return "", fmt.Errorf("expected twisted, razor, or rusted, got %q", s)
	}
}

func tbrbwParseHexColor(s string) (tbrbwRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tbrbwRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbrbwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tbrbwRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tbrbwGenerateFiles(opts tbrbwOptions) (tbrbwReport, error) {
	maps, err := tbrbwSynthesize(opts)
	if err != nil {
		return tbrbwReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tbrbwReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tbrbwWritePNG(f.path, f.img); err != nil {
			return tbrbwReport{}, err
		}
	}

	return tbrbwReport{
		Out:              opts.OutDir,
		Style:            opts.Style,
		Size:             opts.Size,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		MeanLuminance:    maps.meanLuminance,
		MeanRoughness:    maps.meanRoughness,
		MeanAO:           maps.meanAO,
		MeanHeight:       maps.meanHeight,
		SeamlessEdgeDiff: maps.seamlessEdgeDiff,
	}, nil
}

func tbrbwWritePNG(path string, img image.Image) error {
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

func tbrbwSynthesize(opts tbrbwOptions) (*tbrbwMaps, error) {
	size := opts.Size
	total := size * size

	hasTint := false
	var tintColor tbrbwRGB
	if opts.Tint != "" {
		c, err := tbrbwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xA0761D6478BD642F

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)

	albedoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	roughImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	heightImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	var sumLuma, sumRough, sumHeight float64
	invSize := 1.0 / float64(size)
	wear := opts.Wear
	rep := opts.Repeat

	for y := 0; y < size; y++ {
		v := float64(y) * invSize
		for x := 0; x < size; x++ {
			u := float64(x) * invSize
			idx := y*size + x

			var (
				col   tbrbwRGB
				hVal  float64
				rVal  float64
				aoVal float64
			)

			switch opts.Style {
			case "twisted":
				col, hVal, rVal, aoVal = tbrbwEvalTwisted(u, v, rep, wear, seedBase)
			case "razor":
				col, hVal, rVal, aoVal = tbrbwEvalRazor(u, v, rep, wear, seedBase)
			case "rusted":
				col, hVal, rVal, aoVal = tbrbwEvalRusted(u, v, rep, wear, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			if hasTint {
				// Apply hex tint while preserving luminance variation and dark crevice contrast.
				luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
				tinted := tbrbwRGB{
					r: tbrbwClamp01(tintColor.r * (0.28 + 1.15*luma)),
					g: tbrbwClamp01(tintColor.g * (0.28 + 1.15*luma)),
					b: tbrbwClamp01(tintColor.b * (0.28 + 1.15*luma)),
				}
				col = tbrbwLerpRGB(col, tinted, 0.72)
			}

			hVal = tbrbwClamp01(hVal)
			rVal = tbrbwClamp01(rVal)
			aoVal = tbrbwClamp01(aoVal)

			heightBuf[idx] = hVal
			roughBuf[idx] = rVal
			aoBiasBuf[idx] = aoVal

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrbwToByte(col.r),
				G: tbrbwToByte(col.g),
				B: tbrbwToByte(col.b),
				A: 255,
			})
			rb := tbrbwToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			hb := tbrbwToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += rVal
			sumHeight += hVal
		}
	}

	normalStrength := 3.2
	if opts.Style == "razor" {
		normalStrength = 3.8
	} else if opts.Style == "rusted" {
		normalStrength = 4.2
	}
	normalImg := tbrbwBuildNormalMap(heightBuf, size, normalStrength)
	aoImg, meanAO := tbrbwBuildAOMap(heightBuf, aoBiasBuf, size)

	seamDiff := tbrbwSeamlessEdgeDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return &tbrbwMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           meanAO,
		meanHeight:       sumHeight * invTotal,
		seamlessEdgeDiff: seamDiff,
	}, nil
}

// tbrbwSampleTwistedGeom evaluates the seamless double-strand helical barbed wire
// and periodic 4-point sharp barb clusters.
func tbrbwSampleTwistedGeom(u, v float64, repeat int, corrodeAmt float64, seed uint64) tbrbwGeomSample {
	rf := float64(repeat)
	vScaled := v * rf
	rowIdx := int(math.Floor(vScaled)) % repeat
	if rowIdx < 0 {
		rowIdx += repeat
	}
	vr := vScaled - math.Floor(vScaled) - 0.5 // [-0.5, 0.5)

	// Gentle periodic sag along each wire run.
	rowPhase := float64(rowIdx) * 1.93
	sag := 0.028 * math.Sin(2.0*math.Pi*rf*u+rowPhase)
	dy := vr - sag

	// Double-strand helical twist.
	twistCycles := float64(6 * repeat)
	twistAngle := 2.0*math.Pi*twistCycles*u + float64(rowIdx)*1.17
	amp := 0.056
	baseRadius := 0.050

	if corrodeAmt > 0 {
		pit := tbrbwFBM2D(u, v, 12*repeat, 12*repeat, 3, seed^0x4411)
		baseRadius *= 1.0 + corrodeAmt*0.24*(pit-0.42)
	}

	yA := amp * math.Sin(twistAngle)
	zA := math.Cos(twistAngle)
	yB := -yA
	zB := -zA

	dA := math.Abs(dy - yA)
	dB := math.Abs(dy - yB)

	var out tbrbwGeomSample
	out.height = 0.08
	out.aoBias = 1.0

	if dA < baseRadius {
		t := dA / baseRadius
		cyl := math.Sqrt(math.Max(0, 1.0-t*t))
		hA := 0.44 + 0.25*cyl + 0.09*zA
		out.covered = true
		out.height = hA
		out.crevice = tbrbwClamp01(0.45*(1.0-cyl) + 0.28*math.Max(0, -zA))
		out.strandDir = math.Cos(twistAngle)
	}
	if dB < baseRadius {
		t := dB / baseRadius
		cyl := math.Sqrt(math.Max(0, 1.0-t*t))
		hB := 0.44 + 0.25*cyl + 0.09*zB
		if !out.covered || hB > out.height {
			out.covered = true
			out.height = hB
			out.crevice = tbrbwClamp01(0.45*(1.0-cyl) + 0.28*math.Max(0, -zB))
			out.strandDir = -math.Cos(twistAngle)
		} else {
			// Overlap crease between front and back strands.
			out.crevice = math.Max(out.crevice, 0.55)
		}
	}

	// Soft AO drop shadow around the wire strands on the backing.
	minStrandDist := math.Min(dA, dB)
	if !out.covered && minStrandDist < baseRadius*2.4 {
		falloff := 1.0 - (minStrandDist-baseRadius)/(baseRadius*1.4)
		out.aoBias = math.Min(out.aoBias, 1.0-0.42*tbrbwSmoothstep(0, 1, falloff))
	}

	// Periodic 4-point sharp barb clusters (2 clusters per repeat along U, staggered per row).
	barbCount := 2 * repeat
	uStagger := tbrbwFract(u + float64(rowIdx)*0.5/float64(barbCount))
	cellPos := uStagger * float64(barbCount)
	bLocalU := cellPos - math.Floor(cellPos) - 0.5 // [-0.5, 0.5)
	// Convert to isotropic strip-height units (1 cell in U = repeat/barbCount = 0.5 strip-heights).
	lx := bLocalU * (rf / float64(barbCount))
	ly := dy

	// Central coiled wrap around the main strands.
	wrapHalfW := 0.072
	wrapHalfH := 0.105
	if math.Abs(lx) < wrapHalfW && math.Abs(ly) < wrapHalfH {
		tx := lx / wrapHalfW
		ty := ly / wrapHalfH
		ell := tx*tx*0.65 + ty*ty
		if ell < 1.0 {
			coilPhase := (lx*28.0 + ly*9.0) * 2.0 * math.Pi
			coilRidge := 0.5 + 0.5*math.Cos(coilPhase)
			cylWrap := math.Sqrt(math.Max(0, 1.0-ty*ty))
			hWrap := 0.58 + 0.20*cylWrap + 0.12*coilRidge
			if corrodeAmt > 0 {
				pit := tbrbwFBM2D(u, v, 16*repeat, 16*repeat, 2, seed^0x8833)
				hWrap += corrodeAmt * 0.06 * (pit - 0.5)
			}
			if !out.covered || hWrap > out.height {
				out.covered = true
				out.isBarb = true
				out.height = hWrap
				out.crevice = tbrbwClamp01(0.60 * (1.0 - coilRidge))
			}
		}
	}

	// 4 sharp pointed barbs radiating at diagonal angles from the collar.
	type tbrbwSpike struct {
		ox, dx, dy float64
	}
	const c54 = 0.5877852522924731 // cos(54 deg)
	const s54 = 0.8090169943749475 // sin(54 deg)
	spikes := [4]tbrbwSpike{
		{-0.026, -c54, s54},
		{-0.026, -c54, -s54},
		{0.026, c54, s54},
		{0.026, c54, -s54},
	}
	const spikeLen = 0.31
	for _, sp := range spikes {
		rx := lx - sp.ox
		ry := ly
		along := rx*sp.dx + ry*sp.dy
		if along < 0.02 || along > spikeLen {
			continue
		}
		perp := math.Abs(-rx*sp.dy + ry*sp.dx)
		uSpike := (along - 0.02) / (spikeLen - 0.02)
		rad := (0.032 * (1.0 - 0.88*uSpike))
		if corrodeAmt > 0 {
			rad *= 1.0 + corrodeAmt*0.18*(tbrbwValueNoise2D(u, v, 24*repeat, 24*repeat, seed^0x2299)-0.45)
		}
		if perp < rad {
			t := perp / math.Max(1e-5, rad)
			cyl := math.Sqrt(math.Max(0, 1.0-t*t))
			hSpike := 0.50 + 0.30*cyl*(1.0-0.28*uSpike)
			if !out.covered || hSpike > out.height {
				out.covered = true
				out.isBarb = true
				out.height = hSpike
				out.bevelEdge = tbrbwSmoothstep(0.55, 0.98, uSpike) * (1.0 - t*0.5)
				out.crevice = 0.25 * (1.0 - cyl)
			}
		} else if !out.covered && perp < rad*3.2 {
			falloff := 1.0 - (perp-rad)/(rad*2.2)
			out.aoBias = math.Min(out.aoBias, 1.0-0.32*tbrbwSmoothstep(0, 1, falloff))
		}
	}

	return out
}

// tbrbwEvalTwisted synthesizes galvanized double-strand helical barbed wire.
func tbrbwEvalTwisted(u, v float64, repeat int, wear float64, seed uint64) (tbrbwRGB, float64, float64, float64) {
	g := tbrbwSampleTwistedGeom(u, v, repeat, wear*0.15, seed)

	if !g.covered {
		// Dark weathered industrial backing with subtle micro-grain.
		bgN := tbrbwFBM2D(u, v, 8*repeat, 8*repeat, 3, seed^0x101)
		bgFine := tbrbwValueNoise2D(u, v, 32*repeat, 32*repeat, seed^0x202)
		base := 0.085 + 0.045*bgN + 0.015*bgFine
		col := tbrbwRGB{r: base * 0.96, g: base * 0.98, b: base * 1.03}
		h := 0.07 + 0.04*bgN
		r := 0.84 + 0.08*bgFine
		return col, h, r, g.aoBias
	}

	// Galvanized zinc crystalline spangle (tileable Worley cellular pattern).
	_, _, cellVal := tbrbwWorley2D(u, v, 24*repeat, 24*repeat, seed^0x303)
	// Longitudinal wire-drawing striations.
	streak := tbrbwFBM2D(u, v, 6*repeat, 42*repeat, 3, seed^0x404)
	grimeN := tbrbwFBM2D(u, v, 10*repeat, 10*repeat, 4, seed^0x505)
	rustN := tbrbwFBM2D(u, v, 8*repeat, 8*repeat, 4, seed^0x606)

	// Base galvanized steel tone (cool bright silver-grey with spangle facets).
	galvA := tbrbwRGB{r: 0.62, g: 0.65, b: 0.69}
	galvB := tbrbwRGB{r: 0.78, g: 0.81, b: 0.85}
	col := tbrbwLerpRGB(galvA, galvB, tbrbwClamp01(0.25+0.55*cellVal+0.20*streak))

	// Brighten sharp barb tips slightly like freshly cut steel.
	if g.isBarb {
		cutSteel := tbrbwRGB{r: 0.86, g: 0.88, b: 0.91}
		col = tbrbwLerpRGB(col, cutSteel, 0.25+0.45*g.bevelEdge)
	}

	// Crevice oil/grime darkening in helical twist grooves and barb collar.
	grimeMask := tbrbwClamp01(g.crevice*(0.55+0.45*wear) + grimeN*0.18*wear)
	grimeCol := tbrbwRGB{r: 0.16, g: 0.17, b: 0.18}
	col = tbrbwLerpRGB(col, grimeCol, grimeMask*0.72)

	// Wear-driven localized rust flecks in crevices and exposed scratches.
	rustThreshold := 0.82 - 0.42*wear
	rustMask := tbrbwSmoothstep(rustThreshold, rustThreshold+0.18, rustN+0.22*g.crevice) * wear
	rustCol := tbrbwRGB{r: 0.48, g: 0.23, b: 0.11}
	col = tbrbwLerpRGB(col, rustCol, rustMask*0.85)

	// Roughness: polished galvanized zinc (~0.24..0.38) roughened by spangle, grime, and rust.
	rough := 0.24 + 0.12*(1.0-cellVal) + 0.08*streak + 0.22*grimeMask + 0.42*rustMask + 0.10*wear
	if g.bevelEdge > 0 {
		rough -= 0.10 * g.bevelEdge
	}

	// Micro-height detail on the wire surface.
	h := g.height + 0.014*(streak-0.5) + 0.012*(cellVal-0.5) + 0.025*rustMask*(grimeN-0.5)
	ao := tbrbwClamp01(1.0 - 0.55*g.crevice - 0.12*grimeMask)

	return col, h, rough, ao
}

// tbrbwSampleRazorGeom evaluates stamped stainless-steel concertina razor ribbon
// with repeating symmetrical razor blades and a reinforced central core wire.
func tbrbwSampleRazorGeom(u, v float64, repeat int) tbrbwGeomSample {
	rf := float64(repeat)
	vScaled := v * rf
	rowIdx := int(math.Floor(vScaled)) % repeat
	if rowIdx < 0 {
		rowIdx += repeat
	}
	vr := vScaled - math.Floor(vScaled) - 0.5 // [-0.5, 0.5)

	// Subtle sinusoidal concertina ribbon curve.
	wave := 0.035 * math.Sin(2.0*math.Pi*rf*u+float64(rowIdx)*2.09)
	dy := vr - wave

	bladeCount := 2 * repeat
	uStagger := tbrbwFract(u + float64(rowIdx)*0.5/float64(bladeCount))
	cellPos := uStagger * float64(bladeCount)
	bLocalU := cellPos - math.Floor(cellPos) - 0.5
	lx := bLocalU * (rf / float64(bladeCount))
	ly := dy

	ax := math.Abs(lx)
	ay := math.Abs(ly)

	var out tbrbwGeomSample
	out.height = 0.08
	out.aoBias = 1.0

	// 1. Central reinforced core wire (continuous cylindrical spine).
	const coreR = 0.044
	if ay < coreR {
		t := ay / coreR
		cyl := math.Sqrt(math.Max(0, 1.0-t*t))
		out.covered = true
		out.isCoreWire = true
		out.height = 0.62 + 0.28*cyl
		out.crevice = 0.30 * (1.0 - cyl)
	}

	// 2. Stamped stainless steel concertina blade profile (symmetrical double-ended harpoon).
	// Determine half-width in Y for a given ax in [0, 0.25].
	var bladeHalfY float64
	if ax <= 0.195 {
		if ax < 0.055 {
			// Central waist crimp over the core wire.
			bladeHalfY = 0.095 + 0.025*tbrbwSmoothstep(0.02, 0.055, ax)
		} else if ax < 0.140 {
			// Swept outward razor shoulder.
			t := (ax - 0.055) / (0.140 - 0.055)
			bladeHalfY = 0.120 + 0.165*math.Pow(t, 0.78)
		} else {
			// Needle-sharp swept harpoon tip tapering back down.
			t := (ax - 0.140) / (0.195 - 0.140)
			bladeHalfY = 0.285 * (1.0 - t*t)
		}
	} else {
		// Continuous connecting steel tape between blade clusters.
		bladeHalfY = 0.068
	}

	// Concave razor hook cutout near the inner shoulder (creates authentic barbed hooks).
	cutoutDist := math.Hypot((ax-0.088)*1.35, ay-0.215)
	inCutout := cutoutDist < 0.052 && ax > 0.050 && ax < 0.132

	if ay < bladeHalfY && !inCutout {
		edgeDist := bladeHalfY - ay
		if ax <= 0.195 && ax > 0.135 {
			tipDist := (0.195 - ax) * 1.4
			if tipDist < edgeDist {
				edgeDist = tipDist
			}
		}
		if ax > 0.045 && ax < 0.138 {
			cDist := cutoutDist - 0.052
			if cDist >= 0 && cDist < edgeDist {
				edgeDist = cDist
			}
		}

		// Beveled razor cutting edge along the outer perimeter of the stamped blade.
		bevelWidth := 0.032
		bevelFactor := 1.0 - tbrbwSmoothstep(0.0, bevelWidth, edgeDist)
		hBlade := 0.54 - 0.16*bevelFactor

		// Subtle stamped rib groove along the blade flank.
		if ay > coreR && ay < coreR+0.022 {
			hBlade -= 0.05
			out.crevice = math.Max(out.crevice, 0.55)
		}

		if !out.covered || hBlade > out.height {
			out.covered = true
			out.isBarb = ax <= 0.195 && ay > 0.075
			out.height = hBlade
			out.bevelEdge = bevelFactor
		}
	} else if !out.covered {
		// Soft AO shadow halo around blade silhouette.
		dist := ay - bladeHalfY
		if inCutout {
			dist = 0.052 - cutoutDist
		}
		if dist > 0 && dist < 0.08 {
			falloff := 1.0 - dist/0.08
			out.aoBias = math.Min(out.aoBias, 1.0-0.38*tbrbwSmoothstep(0, 1, falloff))
		}
	}

	return out
}

// tbrbwEvalRazor synthesizes stamped stainless-steel concertina razor wire.
func tbrbwEvalRazor(u, v float64, repeat int, wear float64, seed uint64) (tbrbwRGB, float64, float64, float64) {
	g := tbrbwSampleRazorGeom(u, v, repeat)

	if !g.covered {
		bgN := tbrbwFBM2D(u, v, 8*repeat, 8*repeat, 3, seed^0x1101)
		base := 0.075 + 0.038*bgN
		col := tbrbwRGB{r: base * 0.95, g: base * 0.98, b: base * 1.04}
		return col, 0.07 + 0.03*bgN, 0.85 + 0.07*bgN, g.aoBias
	}

	// Fine anisotropic brushed stainless steel striations along the ribbon.
	brush := tbrbwFBM2D(u, v, 6*repeat, 48*repeat, 3, seed^0x1202)
	scratch := tbrbwValueNoise2D(u, v, 36*repeat, 12*repeat, seed^0x1303)
	tarnishN := tbrbwFBM2D(u, v, 10*repeat, 10*repeat, 4, seed^0x1404)

	// Bright cold stainless steel palette.
	steelDark := tbrbwRGB{r: 0.68, g: 0.72, b: 0.76}
	steelBright := tbrbwRGB{r: 0.87, g: 0.90, b: 0.94}
	col := tbrbwLerpRGB(steelDark, steelBright, tbrbwClamp01(0.35+0.45*brush+0.15*scratch))

	// Core wire is slightly warmer high-carbon steel.
	if g.isCoreWire {
		coreCol := tbrbwRGB{r: 0.64, g: 0.66, b: 0.69}
		col = tbrbwLerpRGB(col, coreCol, 0.40)
	}

	// Honed razor cutting bevel gleams bright silver.
	if g.bevelEdge > 0 {
		honed := tbrbwRGB{r: 0.95, g: 0.97, b: 0.99}
		col = tbrbwLerpRGB(col, honed, g.bevelEdge*0.65)
	}

	// Crevice grime where ribbon crimps onto the core wire.
	grimeMask := tbrbwClamp01(g.crevice * (0.45 + 0.45*wear))
	col = tbrbwLerpRGB(col, tbrbwRGB{r: 0.18, g: 0.19, b: 0.21}, grimeMask*0.70)

	// Wear-driven subtle tarnish and micro-rust spots.
	tarnishMask := tbrbwSmoothstep(0.76-0.36*wear, 0.92-0.30*wear, tarnishN) * wear
	tarnishCol := tbrbwRGB{r: 0.46, g: 0.34, b: 0.24}
	col = tbrbwLerpRGB(col, tarnishCol, tarnishMask*0.75)

	// Roughness: very sleek honed bevel (0.14), brushed stainless face (0.20..0.30), roughened by wear.
	rough := 0.20 + 0.09*brush + 0.22*grimeMask + 0.36*tarnishMask + 0.10*wear
	if g.bevelEdge > 0 {
		rough = tbrbwLerp(rough, 0.13, g.bevelEdge*0.75)
	}

	h := g.height + 0.008*(brush-0.5) + 0.010*tarnishMask*(tarnishN-0.5)
	ao := tbrbwClamp01(1.0 - 0.50*g.crevice - 0.10*grimeMask)

	return col, h, rough, ao
}

// tbrbwEvalRusted synthesizes corroded weathered barbed wire with flaky iron-oxide
// pitting, dark steel core exposure, and rough oxidized barbs.
func tbrbwEvalRusted(u, v float64, repeat int, wear float64, seed uint64) (tbrbwRGB, float64, float64, float64) {
	corrode := 0.55 + 0.45*wear
	g := tbrbwSampleTwistedGeom(u, v, repeat, corrode, seed)

	if !g.covered {
		bgN := tbrbwFBM2D(u, v, 8*repeat, 8*repeat, 3, seed^0x2101)
		base := 0.075 + 0.04*bgN
		col := tbrbwRGB{r: base * 1.12, g: base * 0.96, b: base * 0.86}
		return col, 0.07 + 0.04*bgN, 0.88 + 0.06*bgN, g.aoBias
	}

	// Flaky iron-oxide pitting via tileable Worley + multi-octave fBm.
	f1, f2, flakeCell := tbrbwWorley2D(u, v, 20*repeat, 20*repeat, seed^0x2202)
	flakeEdge := tbrbwClamp01(f2 - f1)
	oxideMacro := tbrbwFBM2D(u, v, 8*repeat, 8*repeat, 4, seed^0x2303)
	pitMicro := tbrbwFBM2D(u, v, 28*repeat, 28*repeat, 3, seed^0x2404)

	// Multi-tone iron oxide palette + dark corroded iron core.
	darkCore := tbrbwRGB{r: 0.20, g: 0.18, b: 0.17}
	deepUmber := tbrbwRGB{r: 0.30, g: 0.14, b: 0.07}
	rustRed := tbrbwRGB{r: 0.54, g: 0.22, b: 0.09}
	ochreFlake := tbrbwRGB{r: 0.68, g: 0.36, b: 0.14}

	// Heavy rust coverage scales from ~0.68 at wear=0 to ~0.96 at wear=1.
	rustCoverage := tbrbwClamp01(0.62 + 0.34*wear + 0.24*(oxideMacro-0.45) + 0.16*g.crevice)
	// Exposed dark steel core survives mostly on high ridges / barb tips when wear is lower.
	coreExpose := tbrbwSmoothstep(0.68, 0.95, g.height+0.20*g.bevelEdge-0.28*wear) * (1.0 - 0.55*rustCoverage)

	// Blend oxide layers.
	oxCol := tbrbwLerpRGB(deepUmber, rustRed, tbrbwClamp01(oxideMacro*1.25))
	oxCol = tbrbwLerpRGB(oxCol, ochreFlake, tbrbwSmoothstep(0.55, 0.88, flakeCell*0.6+pitMicro*0.5))
	col := tbrbwLerpRGB(darkCore, oxCol, tbrbwClamp01(rustCoverage-coreExpose))

	// Darken pits and twist crevices strongly.
	pitDark := tbrbwSmoothstep(0.18, 0.0, flakeEdge) * (0.35 + 0.35*wear)
	col = tbrbwLerpRGB(col, tbrbwRGB{r: 0.10, g: 0.06, b: 0.04}, tbrbwClamp01(g.crevice*0.65+pitDark*0.55))

	// High matte roughness on flaky oxide, slightly smoother on exposed dark iron core.
	rough := 0.72 + 0.16*pitMicro + 0.10*wear + 0.08*g.crevice - 0.26*coreExpose
	rough = tbrbwClamp01(rough)

	// Bumpy corroded height relief with flaky crust and pits.
	crustBump := 0.055*(pitMicro-0.5) + 0.038*(flakeCell-0.5) - 0.045*pitDark
	h := g.height + crustBump*(0.65+0.35*wear)
	ao := tbrbwClamp01(1.0 - 0.62*g.crevice - 0.25*pitDark)

	return col, h, rough, ao
}

// tbrbwBuildNormalMap computes a seamless tangent-space normal map from a periodic height buffer.
func tbrbwBuildNormalMap(height []float64, size int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		ym := (y - 1 + size) % size
		yp := (y + 1) % size
		for x := 0; x < size; x++ {
			xm := (x - 1 + size) % size
			xp := (x + 1) % size

			// Periodic 3x3 Sobel filter for smooth, seam-free gradients.
			tl := height[ym*size+xm]
			t := height[ym*size+x]
			tr := height[ym*size+xp]
			l := height[y*size+xm]
			r := height[y*size+xp]
			bl := height[yp*size+xm]
			b := height[yp*size+x]
			br := height[yp*size+xp]

			dx := (tr + 2.0*r + br) - (tl + 2.0*l + bl)
			dy := (bl + 2.0*b + br) - (tl + 2.0*t + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tbrbwToByte(nx*0.5 + 0.5),
				G: tbrbwToByte(ny*0.5 + 0.5),
				B: tbrbwToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

// tbrbwBuildAOMap combines geometric crevice/shadow bias with periodic multi-ring heightfield horizon occlusion.
func tbrbwBuildAOMap(height, aoBias []float64, size int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{2, 2}, {-2, 2}, {2, -2}, {-2, -2},
	}

	var sumAO float64
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			idx := y*size + x
			hc := height[idx]
			occ := 0.0
			for _, off := range offsets {
				nx := (x + off[0] + size) % size
				ny := (y + off[1] + size) % size
				diff := height[ny*size+nx] - hc
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := 1.0 - tbrbwClamp01(occ*0.32)
			ao := tbrbwClamp01(aoBias[idx] * (0.35 + 0.65*horizonAO))
			sumAO += ao
			b := tbrbwToByte(ao)
			img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return img, sumAO / float64(size*size)
}

func tbrbwSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func tbrbwHash2(ix, iy int, seed uint64) float64 {
	h := uint64(ix)*0x9E3779B185EBCA87 ^ uint64(iy)*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	h *= 0xC4CEB9FE1A85EC53
	h ^= h >> 33
	return float64(h&0xFFFFFFFF) / float64(0x100000000)
}

func tbrbwMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tbrbwValueNoise2D(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	tx = tx * tx * (3.0 - 2.0*tx)
	ty = ty * ty * (3.0 - 2.0*ty)

	ix0 := tbrbwMod(x0, periodX)
	ix1 := tbrbwMod(x0+1, periodX)
	iy0 := tbrbwMod(y0, periodY)
	iy1 := tbrbwMod(y0+1, periodY)

	v00 := tbrbwHash2(ix0, iy0, seed)
	v10 := tbrbwHash2(ix1, iy0, seed)
	v01 := tbrbwHash2(ix0, iy1, seed)
	v11 := tbrbwHash2(ix1, iy1, seed)

	a := v00 + (v10-v00)*tx
	b := v01 + (v11-v01)*tx
	return a + (b-a)*ty
}

func tbrbwFBM2D(u, v float64, basePeriodX, basePeriodY, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px, py := basePeriodX, basePeriodY
	for i := 0; i < octaves; i++ {
		sum += amp * tbrbwValueNoise2D(u, v, px, py, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tbrbwWorley2D(u, v float64, periodX, periodY int, seed uint64) (float64, float64, float64) {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	f1 := 1e9
	f2 := 1e9
	bestCell := 0.0

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			nx := cx + ox
			ny := cy + oy
			wx := tbrbwMod(nx, periodX)
			wy := tbrbwMod(ny, periodY)
			px := float64(nx) + tbrbwHash2(wx, wy, seed^0x12345)
			py := float64(ny) + tbrbwHash2(wx, wy, seed^0x6789A)
			d := math.Hypot(px-fx, py-fy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestCell = tbrbwHash2(wx, wy, seed^0xBCDEF)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestCell
}

func tbrbwFract(x float64) float64 {
	return x - math.Floor(x)
}

func tbrbwClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tbrbwLerp(a, b, t float64) float64 {
	return a + (b-a)*tbrbwClamp01(t)
}

func tbrbwLerpRGB(a, b tbrbwRGB, t float64) tbrbwRGB {
	t = tbrbwClamp01(t)
	return tbrbwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrbwSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrbwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbrbwToByte(v float64) uint8 {
	v = tbrbwClamp01(v)
	return uint8(math.Round(v * 255.0))
}
