package texl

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
	tlthqDefaultStyle  = tlthqStyleChesterfield
	tlthqDefaultSize   = 512
	tlthqMinSize       = 16
	tlthqMaxSize       = 4096
	tlthqDefaultRepeat = 3
	tlthqMinRepeat     = 1
	tlthqMaxRepeat     = 16
	tlthqDefaultWear   = 0.25
	tlthqDefaultSeed   = int64(42)
)

type tlthqStyle string

const (
	tlthqStyleChesterfield tlthqStyle = "chesterfield"
	tlthqStyleGambeson     tlthqStyle = "gambeson"
	tlthqStyleCockpit      tlthqStyle = "cockpit"
)

var tlthqStyles = []tlthqStyle{
	tlthqStyleChesterfield,
	tlthqStyleGambeson,
	tlthqStyleCockpit,
}

var TexleatherquiltCommand = &clikit.Command{
	Name:    "texleatherquilt",
	Summary: "Synthesize seamless procedural quilted leather PBR textures (chesterfield, gambeson, cockpit)",
	Define:  tlthqDefine,
}

type tlthqOptions struct {
	Style   tlthqStyle
	Size    int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tlthqRGB
	Wear    float64
	Seed    int64
}

type tlthqResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tlthqRGB struct {
	r, g, b float64
}

type tlthqSample struct {
	albedo    tlthqRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tlthqMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

func tlthqDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		size     int
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&styleStr, "style", string(tlthqDefaultStyle), "quilted leather `style` (chesterfield, gambeson, cockpit)")
	fs.IntVar(&size, "size", tlthqDefaultSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", tlthqMinSize, tlthqMaxSize))
	fs.IntVar(&repeat, "repeat", tlthqDefaultRepeat, fmt.Sprintf("diamond quilt `repeat` count per tile (%d..%d)", tlthqMinRepeat, tlthqMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional hex color `tint` override for base leather (e.g. #8B2635)")
	fs.Float64Var(&wear, "wear", tlthqDefaultWear, "surface `wear`, rub marks, and creasing intensity (0..1)")
	fs.Int64Var(&seed, "seed", tlthqDefaultSeed, "deterministic integer `seed` for grain, mottling, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex leatherquilt takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex leatherquilt requires -o <dir>")
		}

		style, err := tlthqParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if size < tlthqMinSize || size > tlthqMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tlthqMinSize, tlthqMaxSize, size)
		}
		if repeat < tlthqMinRepeat || repeat > tlthqMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tlthqMinRepeat, tlthqMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		var hasTint bool
		var tintRGB tlthqRGB
		var tintNorm string
		tintTrim := strings.TrimSpace(tintStr)
		if tintTrim != "" {
			rgb, norm, err := tlthqParseHexColor(tintTrim)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = rgb
			tintNorm = norm
		}

		opts := tlthqOptions{
			Style:   style,
			Size:    size,
			Repeat:  repeat,
			Tint:    tintNorm,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tlthqSynthesize(opts)

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{albedoPath, maps.Albedo},
			{normalPath, maps.Normal},
			{roughPath, maps.Roughness},
			{aoPath, maps.AO},
			{heightPath, maps.Height},
		}
		for _, item := range toWrite {
			if err := tlthqWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tlthqResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texleatherquilt"},
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Style:            string(opts.Style),
			Size:             opts.Size,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			MeanHeight:       maps.MeanHeight,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				outDir, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlthqParseStyle(s string) (tlthqStyle, error) {
	switch tlthqStyle(strings.ToLower(strings.TrimSpace(s))) {
	case tlthqStyleChesterfield:
		return tlthqStyleChesterfield, nil
	case tlthqStyleGambeson:
		return tlthqStyleGambeson, nil
	case tlthqStyleCockpit:
		return tlthqStyleCockpit, nil
	default:
		return "", fmt.Errorf("unknown style %q (want chesterfield, gambeson, or cockpit)", s)
	}
}

func tlthqParseHexColor(s string) (tlthqRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tlthqRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tlthqRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tlthqRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func tlthqWritePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tlthqSynthesize(opts tlthqOptions) tlthqMaps {
	n := opts.Size
	rect := image.Rect(0, 0, n, n)
	albedo := image.NewNRGBA(rect)
	normal := image.NewNRGBA(rect)
	roughness := image.NewNRGBA(rect)
	ao := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, n*n)
	creviceAO := make([]float64, n*n)

	var sumLuma, sumRough, sumHeight float64
	invN := 1.0 / float64(n)

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			s := tlthqEvalSample(u, v, opts)

			idx := y*n + x
			h := tlthqClamp01(s.height)
			r := tlthqClamp01(s.roughness)
			heights[idx] = h
			creviceAO[idx] = tlthqClamp01(s.creviceAO)

			ar := tlthqClamp01(s.albedo.r)
			ag := tlthqClamp01(s.albedo.g)
			ab := tlthqClamp01(s.albedo.b)

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: tlthqFloatToByte(ar),
				G: tlthqFloatToByte(ag),
				B: tlthqFloatToByte(ab),
				A: 255,
			})
			rb := tlthqFloatToByte(r)
			roughness.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			hb := tlthqFloatToByte(h)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			sumLuma += 0.2126*ar + 0.7152*ag + 0.0722*ab
			sumRough += r
			sumHeight += h
		}
	}

	normalStrength := tlthqNormalStrength(opts.Style)
	// Scale normal strength relative to resolution so slopes remain consistent across sizes.
	slopeScale := normalStrength * (float64(n) / 256.0)
	var sumAO float64

	aoRadius := n / 48
	if aoRadius < 2 {
		aoRadius = 2
	}
	if aoRadius > 10 {
		aoRadius = 10
	}

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n

			// 3x3 Sobel filter with periodic wrapping for seamless tangent-space normals.
			tl := heights[ym*n+xm]
			tc := heights[ym*n+x]
			tr := heights[ym*n+xp]
			ml := heights[y*n+xm]
			mr := heights[y*n+xp]
			bl := heights[yp*n+xm]
			bc := heights[yp*n+x]
			br := heights[yp*n+xp]

			dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.25 * slopeScale
			dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.25 * slopeScale

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normal.SetNRGBA(x, y, color.NRGBA{
				R: tlthqFloatToByte(nx*0.5 + 0.5),
				G: tlthqFloatToByte(ny*0.5 + 0.5),
				B: tlthqFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine analytical crevice AO with local heightfield cavity occlusion.
			hc := heights[y*n+x]
			var occ float64
			for _, off := range [][2]int{
				{aoRadius, 0}, {-aoRadius, 0}, {0, aoRadius}, {0, -aoRadius},
				{aoRadius, aoRadius}, {-aoRadius, aoRadius}, {aoRadius, -aoRadius}, {-aoRadius, -aoRadius},
			} {
				sx := (x + off[0] + n) % n
				sy := (y + off[1] + n) % n
				diff := heights[sy*n+sx] - hc
				if diff > 0 {
					occ += math.Min(diff*1.9, 1.0)
				}
			}
			cavityAO := tlthqClamp01(1.0 - (occ/8.0)*0.55)
			finalAO := tlthqClamp01(creviceAO[y*n+x] * (0.55 + 0.45*cavityAO))
			aob := tlthqFloatToByte(finalAO)
			ao.SetNRGBA(x, y, color.NRGBA{R: aob, G: aob, B: aob, A: 255})
			sumAO += finalAO
		}
	}

	totalPixels := float64(n * n)
	return tlthqMaps{
		Albedo:           albedo,
		Normal:           normal,
		Roughness:        roughness,
		AO:               ao,
		Height:           heightImg,
		MeanLuminance:    sumLuma / totalPixels,
		MeanRoughness:    sumRough / totalPixels,
		MeanAO:           sumAO / totalPixels,
		MeanHeight:       sumHeight / totalPixels,
		SeamlessEdgeDiff: tlthqSeamlessEdgeDiff(albedo),
	}
}

func tlthqNormalStrength(style tlthqStyle) float64 {
	switch style {
	case tlthqStyleChesterfield:
		return 4.2
	case tlthqStyleGambeson:
		return 3.6
	case tlthqStyleCockpit:
		return 3.4
	default:
		return 3.8
	}
}

func tlthqEvalSample(u, v float64, opts tlthqOptions) tlthqSample {
	u = tlthqFract(u)
	v = tlthqFract(v)
	switch opts.Style {
	case tlthqStyleChesterfield:
		return tlthqEvalChesterfield(u, v, opts)
	case tlthqStyleGambeson:
		return tlthqEvalGambeson(u, v, opts)
	case tlthqStyleCockpit:
		return tlthqEvalCockpit(u, v, opts)
	default:
		return tlthqEvalChesterfield(u, v, opts)
	}
}

type tlthqDiamondCoord struct {
	fa, fb       float64 // local cell coords in [0, 1)
	da, db       float64 // offset from nearest corner in [-0.5, 0.5]
	rCorner      float64 // isotropic distance to nearest diamond corner
	edgeA, edgeB float64 // distance to seam lines along a and b in [0, 0.5]
	seamDist     float64 // min(edgeA, edgeB)
	cellHash     float64 // periodic deterministic [0, 1) per diamond cell
	cornerHash   float64 // periodic deterministic [0, 1) per diamond corner
}

func tlthqDiamondGrid(u, v float64, repeat int, seed int64) tlthqDiamondCoord {
	rf := float64(repeat)
	a := (u + v) * rf
	b := (u - v) * rf

	ia := int(math.Floor(a))
	ib := int(math.Floor(b))
	fa := a - float64(ia)
	fb := b - float64(ib)

	na := int(math.Round(a))
	nb := int(math.Round(b))
	da := a - float64(na)
	db := b - float64(nb)

	edgeA := math.Min(fa, 1.0-fa)
	edgeB := math.Min(fb, 1.0-fb)

	period := 2 * repeat
	cellU := tlthqMod(ia+ib, period)
	cellV := tlthqMod(ia-ib, period)
	cornerU := tlthqMod(na+nb, period)
	cornerV := tlthqMod(na-nb, period)

	return tlthqDiamondCoord{
		fa:         fa,
		fb:         fb,
		da:         da,
		db:         db,
		rCorner:    math.Hypot(da, db),
		edgeA:      edgeA,
		edgeB:      edgeB,
		seamDist:   math.Min(edgeA, edgeB),
		cellHash:   tlthqHash2D(cellU, cellV, seed^0x2a19),
		cornerHash: tlthqHash2D(cornerU, cornerV, seed^0x7c31),
	}
}

func tlthqEvalChesterfield(u, v float64, opts tlthqOptions) tlthqSample {
	g := tlthqDiamondGrid(u, v, opts.Repeat, opts.Seed)

	// Plump pillowed diamond dome profile.
	sinA := math.Sin(math.Pi * g.fa)
	sinB := math.Sin(math.Pi * g.fb)
	rawDome := math.Max(0, sinA*sinB)
	dome := math.Pow(rawDome, 0.56)

	// Deep pleated button dimple at each diamond intersection.
	dimpleRadius := 0.28
	dimpleT := tlthqSmoothstep(0.0, dimpleRadius, g.rCorner)
	dimpleDepth := (1.0 - dimpleT) * (1.0 - dimpleT)

	// Sharp tucked pleat creases radiating along the 4 diagonal seam axes.
	pleatWidth := 0.055 + 0.035*(1.0-dimpleT)
	pleatA := 1.0 - tlthqSmoothstep(0.0, pleatWidth, g.edgeA)
	pleatB := 1.0 - tlthqSmoothstep(0.0, pleatWidth, g.edgeB)
	pleatMask := math.Max(pleatA, pleatB)
	pleatFold := math.Pow(pleatMask, 1.45)

	// Secondary radial tension wrinkles emanating from the tufted button.
	angle := math.Atan2(g.db, g.da)
	wrinkleNoise := tlthqPeriodicNoise(u, v, opts.Repeat*6, opts.Seed^0x1145)
	radialFreq := 8.0*angle + (wrinkleNoise-0.5)*1.4 + g.cornerHash*6.2831853
	radialEnv := math.Exp(-g.rCorner*5.2) * tlthqSmoothstep(0.09, 0.16, g.rCorner)
	tensionCrease := (0.5 + 0.5*math.Cos(radialFreq)) * radialEnv

	// Tufted leather-covered button cap nestled inside the dimple.
	buttonRadius := 0.105
	buttonRingOuter := 0.132
	buttonMask := 1.0 - tlthqSmoothstep(buttonRadius-0.012, buttonRadius+0.008, g.rCorner)
	buttonDome := 0.0
	if g.rCorner < buttonRadius {
		t := g.rCorner / buttonRadius
		buttonDome = math.Sqrt(math.Max(0, 1.0-t*t))
	}
	buttonRimCrevice := tlthqSmoothstep(buttonRadius-0.015, buttonRadius+0.005, g.rCorner) *
		(1.0 - tlthqSmoothstep(buttonRadius+0.005, buttonRingOuter, g.rCorner))

	// Fine pebbled leather pore grain via periodic Voronoi + high-freq FBM.
	poreFreq := opts.Repeat * 26
	f1, f2 := tlthqPeriodicVoronoi(u, v, poreFreq, opts.Seed^0x3371)
	poreEdge := tlthqSmoothstep(0.0, 0.14, f2-f1)
	microGrain := tlthqPeriodicFBM(u, v, opts.Repeat*12, 3, opts.Seed^0x5523)
	// Tension on the dome crown slightly flattens pores compared to relaxed edges.
	grainAmp := 0.022 * (1.0 - 0.35*dome)
	grainHeight := (poreEdge*0.65 + microGrain*0.35 - 0.5) * grainAmp

	// Combine heightfield components.
	h := 0.18 + 0.68*dome - 0.30*dimpleDepth - 0.16*pleatFold - 0.045*tensionCrease - 0.12*buttonRimCrevice + grainHeight
	if buttonMask > 0 {
		btnH := 0.24 + 0.22*buttonDome + grainHeight*0.5
		h = tlthqLerp(h, btnH, buttonMask)
	}

	// Base oxblood-brown palette (or tinted override).
	baseCol := tlthqRGB{0.34, 0.105, 0.075}
	burnishCol := tlthqRGB{0.50, 0.185, 0.115}
	creviceCol := tlthqRGB{0.10, 0.028, 0.022}
	wearRubCol := tlthqRGB{0.58, 0.30, 0.16}
	if opts.HasTint {
		baseCol, burnishCol, creviceCol, wearRubCol = tlthqDeriveLeatherPalette(opts.TintRGB, 1.38, 0.28)
	}

	// Organic hide mottling and per-cell dye depth variation.
	mottle := tlthqPeriodicFBM(u, v, opts.Repeat*3, 3, opts.Seed^0x8819)
	cellTone := (g.cellHash - 0.5) * 0.06
	crownHighlight := math.Pow(dome, 1.8) * (0.65 + 0.35*mottle)

	col := tlthqLerpRGB(baseCol, burnishCol, tlthqClamp01(crownHighlight*0.85+cellTone))
	// Darken pore valleys subtly.
	col = tlthqScaleRGB(col, 0.90+0.14*poreEdge)
	// Darken deep pleats, button pocket, and tension creases.
	darkMask := tlthqClamp01(pleatFold*0.78 + dimpleDepth*0.65 + buttonRimCrevice*0.85 + tensionCrease*0.35)
	col = tlthqLerpRGB(col, creviceCol, darkMask*(1.0-buttonMask*0.85))
	// Button cap shading (burnished center, darker rim).
	if buttonMask > 0 {
		btnCol := tlthqLerpRGB(creviceCol, burnishCol, 0.35+0.55*buttonDome)
		col = tlthqLerpRGB(col, btnCol, buttonMask)
	}

	// Wear: burnished rub on high domes + fine dry crease lines in pleats.
	wearNoise := tlthqPeriodicFBM(u, v, opts.Repeat*5, 3, opts.Seed^0x9921)
	rubMask := tlthqClamp01((dome-0.42)*1.9) * tlthqSmoothstep(0.32, 0.78, wearNoise) * opts.Wear
	col = tlthqLerpRGB(col, wearRubCol, rubMask*0.62)
	dustMask := pleatFold * tlthqSmoothstep(0.40, 0.85, wearNoise) * opts.Wear * 0.22
	col = tlthqLerpRGB(col, tlthqRGB{0.24, 0.19, 0.16}, dustMask)

	// Roughness: glossy waxed burnished domes, rougher pores and deep pleats.
	rough := 0.39 - 0.14*crownHighlight + 0.07*(1.0-poreEdge) + 0.26*darkMask*(1.0-buttonMask)
	if buttonMask > 0 {
		rough = tlthqLerp(rough, 0.26+0.12*(1.0-buttonDome), buttonMask)
	}
	// Wear adds slight scuffed roughness in dry spots and sheen on rubbed crowns.
	rough += opts.Wear * (0.14*pleatFold + 0.08*(wearNoise-0.45) - 0.06*rubMask)

	// Analytical crevice AO.
	ao := 1.0 - 0.62*dimpleDepth*(1.0-buttonMask*0.65) - 0.48*pleatFold - 0.58*buttonRimCrevice - 0.18*tensionCrease - 0.06*(1.0-poreEdge)

	return tlthqSample{
		albedo:    col,
		height:    h,
		roughness: tlthqClamp(rough, 0.12, 0.94),
		creviceAO: tlthqClamp(ao, 0.12, 1.0),
	}
}

func tlthqEvalGambeson(u, v float64, opts tlthqOptions) tlthqSample {
	g := tlthqDiamondGrid(u, v, opts.Repeat, opts.Seed)

	// Firmer padded medieval diamond cushion with slight organic batting lumpiness.
	sinA := math.Sin(math.Pi * g.fa)
	sinB := math.Sin(math.Pi * g.fb)
	lump := tlthqPeriodicFBM(u, v, opts.Repeat*2, 3, opts.Seed^0x4121)
	dome := math.Pow(math.Max(0, sinA*sinB), 0.44) * (0.90 + 0.18*lump)

	// Recessed seam valley along diamond borders.
	seamTrenchA := 1.0 - tlthqSmoothstep(0.0, 0.068, g.edgeA)
	seamTrenchB := 1.0 - tlthqSmoothstep(0.0, 0.068, g.edgeB)
	seamTrench := math.Max(seamTrenchA, seamTrenchB)

	// Heavy double-stitched diamond seams (two parallel stitch rows flanking each seam line).
	stitchPerEdge := 7.0
	stitchOffset := 0.036
	stitchHalfW := 0.012
	stitchA, holeA := tlthqDoubleStitch(g.edgeA, g.fb, stitchOffset, stitchHalfW, stitchPerEdge)
	stitchB, holeB := tlthqDoubleStitch(g.edgeB, g.fa, stitchOffset, stitchHalfW, stitchPerEdge)
	// Suppress stitches directly underneath the brass eyelet stud.
	eyeletClear := tlthqSmoothstep(0.095, 0.135, g.rCorner)
	stitchMask := math.Max(stitchA, stitchB) * eyeletClear
	holeMask := math.Max(holeA, holeB) * eyeletClear

	// Brass eyelet stud at every diamond intersection.
	eyeletOuter := 0.102
	eyeletInner := 0.050
	brassRingMask := tlthqSmoothstep(eyeletInner-0.008, eyeletInner+0.008, g.rCorner) *
		(1.0 - tlthqSmoothstep(eyeletOuter-0.008, eyeletOuter+0.008, g.rCorner))
	eyeletHoleMask := 1.0 - tlthqSmoothstep(eyeletInner-0.008, eyeletInner+0.006, g.rCorner)
	brassRimGroove := tlthqSmoothstep(eyeletOuter-0.006, eyeletOuter+0.010, g.rCorner) *
		(1.0 - tlthqSmoothstep(eyeletOuter+0.010, eyeletOuter+0.032, g.rCorner))
	ringProfile := 0.0
	if g.rCorner > eyeletInner && g.rCorner < eyeletOuter {
		t := (g.rCorner - eyeletInner) / (eyeletOuter - eyeletInner)
		ringProfile = math.Sin(math.Pi * t)
	}

	// Matte weathered hide grain & directional rub scratches.
	poreF1, poreF2 := tlthqPeriodicVoronoi(u, v, opts.Repeat*18, opts.Seed^0x6117)
	hideGrain := tlthqSmoothstep(0.0, 0.22, poreF2-poreF1)
	wrinkle := tlthqPeriodicFBM(u, v, opts.Repeat*8, 4, opts.Seed^0x7239)
	scuff := tlthqPeriodicFBM(u*1.0, v*1.0, opts.Repeat*4, 3, opts.Seed^0x9455)

	h := 0.26 + 0.56*dome - 0.22*seamTrench - 0.10*holeMask + 0.08*stitchMask - 0.08*brassRimGroove +
		(hideGrain*0.5+wrinkle*0.5-0.5)*0.035
	if brassRingMask > 0 {
		brassH := 0.58 + 0.18*ringProfile + (wrinkle-0.5)*0.015
		h = tlthqLerp(h, brassH, brassRingMask)
	}
	if eyeletHoleMask > 0 {
		h = tlthqLerp(h, 0.06, eyeletHoleMask)
	}

	// Medieval tanned-hide palette (or tinted override).
	baseCol := tlthqRGB{0.43, 0.27, 0.15}
	rubCol := tlthqRGB{0.58, 0.41, 0.25}
	seamCol := tlthqRGB{0.19, 0.11, 0.065}
	wornCol := tlthqRGB{0.64, 0.49, 0.33}
	if opts.HasTint {
		baseCol, rubCol, seamCol, wornCol = tlthqDeriveLeatherPalette(opts.TintRGB, 1.30, 0.42)
	}

	cellTone := (g.cellHash - 0.5) * 0.09
	col := tlthqLerpRGB(baseCol, rubCol, tlthqClamp01(dome*0.55+cellTone+(wrinkle-0.5)*0.25))
	col = tlthqScaleRGB(col, 0.88+0.18*hideGrain)
	col = tlthqLerpRGB(col, seamCol, tlthqClamp01(seamTrench*0.72+brassRimGroove*0.65+holeMask*0.85))

	// Worn rub marks on raised armor padding.
	rubMask := tlthqClamp01((dome-0.38)*1.8) * tlthqSmoothstep(0.30, 0.76, scuff) * opts.Wear
	col = tlthqLerpRGB(col, wornCol, rubMask*0.68)

	// Heavy waxed-linen thread color.
	threadCol := tlthqRGB{0.74, 0.66, 0.50}
	threadCol = tlthqLerpRGB(threadCol, tlthqRGB{0.46, 0.39, 0.29}, opts.Wear*0.45)
	col = tlthqLerpRGB(col, threadCol, stitchMask*0.92)

	// Brass eyelet stud & dark hole.
	if brassRingMask > 0 {
		brassBright := tlthqRGB{0.76, 0.60, 0.26}
		brassTarnish := tlthqRGB{0.34, 0.27, 0.14}
		tarnishAmt := tlthqClamp01(opts.Wear*0.55*(0.4+0.6*scuff) + (1.0-ringProfile)*0.35)
		brassCol := tlthqLerpRGB(brassBright, brassTarnish, tarnishAmt)
		col = tlthqLerpRGB(col, brassCol, brassRingMask)
	}
	if eyeletHoleMask > 0 {
		col = tlthqLerpRGB(col, tlthqRGB{0.07, 0.05, 0.035}, eyeletHoleMask)
	}

	// Roughness: matte weathered hide (~0.70..0.85), linen stitches matte, brass studs low roughness.
	rough := 0.74 - 0.08*dome + 0.12*seamTrench + 0.06*(1.0-hideGrain) - 0.10*rubMask + opts.Wear*0.08*(wrinkle-0.4)
	rough = tlthqLerp(rough, 0.86, stitchMask*0.85)
	if brassRingMask > 0 {
		brassRough := 0.26 + 0.24*opts.Wear*scuff + 0.10*(1.0-ringProfile)
		rough = tlthqLerp(rough, brassRough, brassRingMask)
	}
	if eyeletHoleMask > 0 {
		rough = tlthqLerp(rough, 0.92, eyeletHoleMask)
	}

	ao := 1.0 - 0.42*seamTrench - 0.50*holeMask - 0.45*brassRimGroove - 0.80*eyeletHoleMask - 0.05*(1.0-hideGrain)
	ao = tlthqLerp(ao, 0.95, stitchMask*0.5)

	return tlthqSample{
		albedo:    col,
		height:    h,
		roughness: tlthqClamp(rough, 0.18, 0.96),
		creviceAO: tlthqClamp(ao, 0.10, 1.0),
	}
}

func tlthqEvalCockpit(u, v float64, opts tlthqOptions) tlthqSample {
	g := tlthqDiamondGrid(u, v, opts.Repeat, opts.Seed)

	// Crisp padded vehicle bolster with subtle internal horizontal ribbing.
	sinA := math.Sin(math.Pi * g.fa)
	sinB := math.Sin(math.Pi * g.fb)
	bolster := math.Pow(math.Max(0, sinA*sinB), 0.36)

	// Subtle ribbed bolster modulation (periodic in v with integer frequency 4*repeat).
	ribWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*v*float64(opts.Repeat*4))
	ribMask := tlthqSmoothstep(0.06, 0.18, g.seamDist)
	ribHeight := (ribWave - 0.5) * 0.045 * ribMask

	// Crisp V-grooved stitch channel along diamond seams.
	seamA := 1.0 - tlthqSmoothstep(0.0, 0.042, g.edgeA)
	seamB := 1.0 - tlthqSmoothstep(0.0, 0.042, g.edgeB)
	seamGroove := math.Max(seamA, seamB)

	// Precision single-line contrast thread stitching along the seam centerlines.
	stitchPerEdge := 10.0
	stA, hlA := tlthqSingleStitch(g.edgeA, g.fb, 0.011, stitchPerEdge)
	stB, hlB := tlthqSingleStitch(g.edgeB, g.fa, 0.011, stitchPerEdge)
	stitchMask := math.Max(stA, stB)
	holeMask := math.Max(hlA, hlB)

	// Perforated breathable micro-dimples inside the bolster interior (masked away from seams).
	perfFreq := float64(opts.Repeat * 14)
	pu := tlthqFract(u*perfFreq) - 0.5
	pv := tlthqFract(v*perfFreq) - 0.5
	perfDist := math.Hypot(pu, pv)
	perfInterior := tlthqSmoothstep(0.075, 0.135, g.seamDist)
	perfHole := (1.0 - tlthqSmoothstep(0.14, 0.24, perfDist)) * perfInterior

	// Tight fine synthetic Nappa micro-grain.
	pf1, pf2 := tlthqPeriodicVoronoi(u, v, opts.Repeat*32, opts.Seed^0x51a9)
	microPore := tlthqSmoothstep(0.0, 0.16, pf2-pf1)
	microNoise := tlthqPeriodicFBM(u, v, opts.Repeat*8, 3, opts.Seed^0x62b7)

	h := 0.28 + 0.54*bolster + ribHeight - 0.19*seamGroove - 0.15*perfHole - 0.08*holeMask + 0.065*stitchMask +
		(microPore*0.6+microNoise*0.4-0.5)*0.014

	// Charcoal-black aviation upholstery palette (or tinted override).
	baseCol := tlthqRGB{0.125, 0.135, 0.15}
	sheenCol := tlthqRGB{0.20, 0.215, 0.235}
	creviceCol := tlthqRGB{0.04, 0.045, 0.052}
	scuffCol := tlthqRGB{0.27, 0.28, 0.30}
	if opts.HasTint {
		baseCol, sheenCol, creviceCol, scuffCol = tlthqDeriveLeatherPalette(opts.TintRGB, 1.35, 0.32)
	}

	cellTone := (g.cellHash - 0.5) * 0.025
	col := tlthqLerpRGB(baseCol, sheenCol, tlthqClamp01(bolster*0.65+ribWave*0.18+cellTone))
	col = tlthqScaleRGB(col, 0.94+0.09*microPore)
	col = tlthqLerpRGB(col, creviceCol, tlthqClamp01(seamGroove*0.78+perfHole*0.88+holeMask*0.82))

	// Subtle wear: light sheen/scuffing on raised bolster ridges.
	wearNoise := tlthqPeriodicFBM(u, v, opts.Repeat*5, 3, opts.Seed^0x7743)
	scuffMask := tlthqClamp01((bolster-0.45)*2.0) * tlthqSmoothstep(0.38, 0.80, wearNoise) * opts.Wear
	col = tlthqLerpRGB(col, scuffCol, scuffMask*0.50)

	// Crisp contrast thread stitching (aviation amber-orange on charcoal, or crisp silver-white when tinted).
	threadCol := tlthqRGB{0.82, 0.46, 0.17}
	if opts.HasTint {
		threadCol = tlthqRGB{0.84, 0.85, 0.87}
	}
	threadCol = tlthqScaleRGB(threadCol, 1.0-opts.Wear*0.22*wearNoise)
	col = tlthqLerpRGB(col, threadCol, stitchMask*0.95)

	// Roughness: satin synthetic sheen (~0.36..0.48), matte inside perforations and seams.
	rough := 0.46 - 0.10*bolster - 0.03*ribWave + 0.04*(1.0-microPore) + 0.26*seamGroove + 0.34*perfHole
	rough += opts.Wear * (0.10*(wearNoise-0.4) - 0.07*scuffMask)
	rough = tlthqLerp(rough, 0.62, stitchMask*0.85)

	ao := 1.0 - 0.46*seamGroove - 0.64*perfHole - 0.42*holeMask
	ao = tlthqLerp(ao, 0.96, stitchMask*0.55)

	return tlthqSample{
		albedo:    col,
		height:    h,
		roughness: tlthqClamp(rough, 0.16, 0.95),
		creviceAO: tlthqClamp(ao, 0.12, 1.0),
	}
}

func tlthqSingleStitch(edgeDist, along, halfWidth, count float64) (stitch, hole float64) {
	across := 1.0 - tlthqSmoothstep(halfWidth*0.45, halfWidth, edgeDist)
	if across <= 0 {
		return 0, 0
	}
	phase := tlthqFract(along * count)
	// Dash occupies [0.16, 0.84], needle holes at 0.12 and 0.88.
	dash := tlthqSmoothstep(0.14, 0.24, phase) * (1.0 - tlthqSmoothstep(0.76, 0.86, phase))
	h1 := 1.0 - tlthqSmoothstep(0.0, 0.09, math.Abs(phase-0.12))
	h2 := 1.0 - tlthqSmoothstep(0.0, 0.09, math.Abs(phase-0.88))
	return across * dash, across * math.Max(h1, h2)
}

func tlthqDoubleStitch(edgeDist, along, offset, halfWidth, count float64) (stitch, hole float64) {
	dRow := math.Abs(edgeDist - offset)
	across := 1.0 - tlthqSmoothstep(halfWidth*0.4, halfWidth, dRow)
	if across <= 0 {
		return 0, 0
	}
	phase := tlthqFract(along * count)
	dash := tlthqSmoothstep(0.12, 0.22, phase) * (1.0 - tlthqSmoothstep(0.78, 0.88, phase))
	h1 := 1.0 - tlthqSmoothstep(0.0, 0.10, math.Abs(phase-0.10))
	h2 := 1.0 - tlthqSmoothstep(0.0, 0.10, math.Abs(phase-0.90))
	return across * dash, across * math.Max(h1, h2)
}

func tlthqDeriveLeatherPalette(tint tlthqRGB, highlightScale, creviceScale float64) (base, highlight, crevice, wear tlthqRGB) {
	base = tint
	highlight = tlthqRGB{
		r: tlthqClamp01(tint.r*highlightScale + 0.04),
		g: tlthqClamp01(tint.g*highlightScale + 0.03),
		b: tlthqClamp01(tint.b*highlightScale + 0.02),
	}
	crevice = tlthqRGB{
		r: tlthqClamp01(tint.r * creviceScale),
		g: tlthqClamp01(tint.g * creviceScale),
		b: tlthqClamp01(tint.b * creviceScale),
	}
	wear = tlthqRGB{
		r: tlthqClamp01(tint.r*0.75 + 0.26),
		g: tlthqClamp01(tint.g*0.75 + 0.22),
		b: tlthqClamp01(tint.b*0.75 + 0.17),
	}
	return base, highlight, crevice, wear
}

func tlthqPeriodicFBM(u, v float64, baseFreq, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	freq := baseFreq
	for i := 0; i < octaves; i++ {
		sum += amp * tlthqPeriodicNoise(u, v, freq, seed+int64(i)*131)
		ampSum += amp
		amp *= 0.5
		freq *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tlthqPeriodicNoise(u, v float64, freq int, seed int64) float64 {
	if freq < 1 {
		freq = 1
	}
	x := u * float64(freq)
	y := v * float64(freq)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tlthqMod(x0, freq)
	iy0 := tlthqMod(y0, freq)
	ix1 := (ix0 + 1) % freq
	iy1 := (iy0 + 1) % freq

	n00 := tlthqHash2D(ix0, iy0, seed)
	n10 := tlthqHash2D(ix1, iy0, seed)
	n01 := tlthqHash2D(ix0, iy1, seed)
	n11 := tlthqHash2D(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tlthqPeriodicVoronoi(u, v float64, cells int, seed int64) (f1, f2 float64) {
	if cells < 1 {
		cells = 1
	}
	x := u * float64(cells)
	y := v * float64(cells)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := tlthqMod(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := tlthqMod(ix+dx, cells)
			px := float64(dx) + 0.15 + 0.70*tlthqHash2D(cx, cy, seed)
			py := float64(dy) + 0.15 + 0.70*tlthqHash2D(cx, cy, seed^0x5a5a)
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < f1 {
				f2 = f1
				f1 = d
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2
}

func tlthqHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tlthqSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		iL := img.PixOffset(0, y)
		iR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, 0)
		iB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iT+c])-float64(img.Pix[iB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tlthqMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tlthqFract(x float64) float64 {
	return x - math.Floor(x)
}

func tlthqClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlthqClamp01(v float64) float64 {
	return tlthqClamp(v, 0, 1)
}

func tlthqLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlthqLerpRGB(a, b tlthqRGB, t float64) tlthqRGB {
	return tlthqRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tlthqScaleRGB(c tlthqRGB, s float64) tlthqRGB {
	return tlthqRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tlthqSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlthqClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tlthqFloatToByte(v float64) uint8 {
	v = tlthqClamp01(v)
	return uint8(math.Round(v * 255.0))
}
