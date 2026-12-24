package texma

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
	tmcrmDefaultStyle  = "diamond"
	tmcrmDefaultSize   = 512
	tmcrmMinSize       = 32
	tmcrmMaxSize       = 4096
	tmcrmDefaultRepeat = 4
	tmcrmMinRepeat     = 1
	tmcrmMaxRepeat     = 32
	tmcrmDefaultWear   = 0.25
	tmcrmMinWear       = 0.0
	tmcrmMaxWear       = 1.0
	tmcrmDefaultSeed   = int64(42)
)

var tmcrmStyles = []string{"diamond", "cargo", "braid"}

var tmcrmNamedTints = map[string]tmcrmRGB{
	"natural":    {r: 0.86, g: 0.81, b: 0.72},
	"ecru":       {r: 0.89, g: 0.84, b: 0.75},
	"hemp":       {r: 0.65, g: 0.54, b: 0.37},
	"terracotta": {r: 0.74, g: 0.43, b: 0.31},
	"indigo":     {r: 0.28, g: 0.36, b: 0.52},
	"olive":      {r: 0.44, g: 0.48, b: 0.32},
	"charcoal":   {r: 0.28, g: 0.27, b: 0.26},
}

var TexmacrameCommand = &clikit.Command{
	Name:    "texmacrame",
	Summary: "Synthesize seamless procedural knotted macrame, rope lattice, and cargo-netting PBR textures (diamond, cargo, braid)",
	Define:  tmcrmDefine,
}

type tmcrmResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmcrmOptions struct {
	Width      int
	Height     int
	Style      string
	Repeat     int
	Tint       string
	TintRGB    tmcrmRGB
	HasTintRGB bool
	Wear       float64
	Seed       int64
}

type tmcrmMaps struct {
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

type tmcrmRGB struct {
	r, g, b float64
}

type tmcrmOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tmcrmSample struct {
	height    float64
	ao        float64
	roughness float64
	cordMask  float64
	knotMask  float64
	groove    float64
	fray      float64
	shade     float64
}

func tmcrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output `directory` or file prefix for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tmcrmDefaultStyle, "knotted-cord pattern `style` ("+strings.Join(tmcrmStyles, ", ")+")")
	size := clikit.SizeVar(fs, tmcrmDefaultSize, tmcrmMinSize, tmcrmMaxSize)
	fs.IntVar(&repeat, "repeat", tmcrmDefaultRepeat, fmt.Sprintf("lattice or column pattern `repeats` per tile (%d..%d)", tmcrmMinRepeat, tmcrmMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional cord `#RRGGBB` hex color or named tint (natural, ecru, hemp, terracotta, indigo, olive, charcoal)")
	fs.Float64Var(&wear, "wear", tmcrmDefaultWear, fmt.Sprintf("fiber fraying, fuzz, and weathering `intensity` (%g..%g)", tmcrmMinWear, tmcrmMaxWear))
	fs.Int64Var(&seed, "seed", tmcrmDefaultSeed, "deterministic integer `seed` for twist, fiber, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex macrame takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex macrame requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tmcrmIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tmcrmStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tmcrmMinRepeat || repeat > tmcrmMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tmcrmMinRepeat, tmcrmMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tmcrmMinWear || wear > tmcrmMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tmcrmMinWear, tmcrmMaxWear, wear)
		}

		tintNorm, tintRGB, hasTint, err := tmcrmParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tmcrmOptions{
			Width:      size.W,
			Height:     size.H,
			Style:      style,
			Repeat:     repeat,
			Tint:       tintNorm,
			TintRGB:    tintRGB,
			HasTintRGB: hasTint,
			Wear:       wear,
			Seed:       seed,
		}

		maps := tmcrmSynthesize(opts)
		paths := tmcrmResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tmcrmWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		resolvedTint := opts.Tint
		if resolvedTint == "" {
			resolvedTint = tmcrmStyleDefaultTintName(opts.Style)
		}

		doc := tmcrmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texmacrame"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             resolvedTint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			MeanHeight:       maps.MeanHeight,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, resolvedTint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmcrmIsValidStyle(s string) bool {
	for _, v := range tmcrmStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tmcrmStyleDefaultTintName(style string) string {
	switch style {
	case "cargo":
		return "hemp"
	case "braid":
		return "natural"
	default:
		return "ecru"
	}
}

func tmcrmParseTint(raw string) (string, tmcrmRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", tmcrmRGB{}, false, nil
	}
	if c, ok := tmcrmNamedTints[s]; ok {
		return s, c, true, nil
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) == 6 {
		rv, errR := strconv.ParseUint(hexStr[0:2], 16, 8)
		gv, errG := strconv.ParseUint(hexStr[2:4], 16, 8)
		bv, errB := strconv.ParseUint(hexStr[4:6], 16, 8)
		if errR == nil && errG == nil && errB == nil {
			return "#" + hexStr, tmcrmRGB{
				r: float64(rv) / 255.0,
				g: float64(gv) / 255.0,
				b: float64(bv) / 255.0,
			}, true, nil
		}
	}
	return "", tmcrmRGB{}, false, fmt.Errorf("expected #RRGGBB hex or named tint (natural, ecru, hemp, terracotta, indigo, olive, charcoal), got %q", raw)
}

func tmcrmResolvePaths(outPrefix string) tmcrmOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tmcrmOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tmcrmOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tmcrmWritePNG(path string, img *image.NRGBA) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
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

func tmcrmSynthesize(opts tmcrmOptions) tmcrmMaps {
	w, h := opts.Width, opts.Height
	seed := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95

	heightGrid := make([]float64, w*h)
	roughGrid := make([]float64, w*h)
	aoGrid := make([]float64, w*h)
	albedoGrid := make([]tmcrmRGB, w*h)

	baseCord, darkCord, knotAccent, voidColor := tmcrmStylePalette(opts)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			var s tmcrmSample
			switch opts.Style {
			case "cargo":
				s = tmcrmEvalCargo(u, v, opts.Repeat, opts.Wear, seed)
			case "braid":
				s = tmcrmEvalBraid(u, v, opts.Repeat, opts.Wear, seed)
			default:
				s = tmcrmEvalDiamond(u, v, opts.Repeat, opts.Wear, seed)
			}

			// Subtle macro dye/weathering mottling across the tile.
			mottle := tmcrmPeriodicFBM(u, v, opts.Repeat*2, 3, seed^0x3a91c2d7)
			fiberFine := tmcrmPeriodicFBM(u, v, opts.Repeat*16, 2, seed^0x7b29e4a1)

			cordCol := tmcrmMixRGB(darkCord, baseCord, tmcrmClamp01(0.45+0.55*s.shade+(mottle-0.5)*0.18))
			if s.knotMask > 0 {
				cordCol = tmcrmMixRGB(cordCol, knotAccent, s.knotMask*0.32)
			}

			// Crevice darkening inside ply grooves and between crossing strands.
			grooveDark := 1.0 - s.groove*0.34
			cordCol = tmcrmScaleRGB(cordCol, grooveDark)

			// Sun-bleaching on raised crests and grime in crevices scaled by wear.
			if opts.Wear > 0 {
				bleach := opts.Wear * tmcrmSmoothstep(0.55, 0.95, s.height) * (0.45 + 0.55*mottle) * 0.24
				bleached := tmcrmRGB{r: 0.92, g: 0.89, b: 0.83}
				cordCol = tmcrmMixRGB(cordCol, bleached, bleach)

				grime := opts.Wear * s.groove * (0.4 + 0.6*(1.0-mottle)) * 0.35
				grimeCol := tmcrmRGB{r: 0.16, g: 0.13, b: 0.10}
				cordCol = tmcrmMixRGB(cordCol, grimeCol, grime)
			}

			// Fine cotton/hemp micro-fiber brightness modulation.
			cordCol = tmcrmScaleRGB(cordCol, 0.93+0.14*fiberFine)

			// Frayed stray wisps blend softer into void.
			visMask := tmcrmClamp01(math.Max(s.cordMask, s.fray*0.85))
			voidMod := tmcrmScaleRGB(voidColor, 0.82+0.36*mottle)
			col := tmcrmMixRGB(voidMod, cordCol, visMask)

			// Roughness: matte textile/hemp fiber with fuzzier frayed edges and very matte deep voids.
			rough := s.roughness + (fiberFine-0.5)*0.07 + opts.Wear*0.09*s.fray - opts.Wear*0.04*tmcrmSmoothstep(0.75, 1.0, s.height)
			if visMask < 0.5 {
				rough = tmcrmLerp(0.95, rough, visMask*2.0)
			}

			idx := y*w + x
			heightGrid[idx] = tmcrmClamp01(s.height)
			roughGrid[idx] = tmcrmClamp01(rough)
			aoGrid[idx] = tmcrmClamp01(s.ao)
			albedoGrid[idx] = tmcrmClampRGB(col)
		}
	}

	// Refine AO with periodic multi-radius horizon/cavity occlusion from the heightfield.
	// The occlusion radii are isotropic in pixels, so they follow the shorter side.
	m := min(w, h)
	r1 := tmcrmMaxInt(1, m/64)
	r2 := tmcrmMaxInt(2, m/24)
	aoRefined := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightGrid[idx]
			occ := 0.0
			for _, rad := range []int{r1, r2} {
				weight := 0.55
				if rad == r2 {
					weight = 0.45
				}
				var sumPos float64
				for _, off := range [][2]int{
					{-rad, 0}, {rad, 0}, {0, -rad}, {0, rad},
					{-rad, -rad}, {rad, -rad}, {-rad, rad}, {rad, rad},
				} {
					nx := (x + off[0]%w + w) % w
					ny := (y + off[1]%h + h) % h
					diff := heightGrid[ny*w+nx] - hc
					if diff > 0 {
						sumPos += diff
					}
				}
				occ += weight * (sumPos / 8.0)
			}
			cavityAO := tmcrmClamp01(1.0 - occ*1.65)
			aoRefined[idx] = tmcrmClamp01(aoGrid[idx] * (0.35 + 0.65*cavityAO))
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	// Resolution-normalized Sobel strength for crisp tangent-space normals.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalScaleFor := func(side int) float64 {
		normalScale := 2.6 * (float64(side) / 128.0)
		switch opts.Style {
		case "cargo":
			normalScale *= 1.25
		case "braid":
			normalScale *= 1.15
		}
		if normalScale < 1.8 {
			normalScale = 1.8
		}
		if normalScale > 14.0 {
			normalScale = 14.0
		}
		return normalScale
	}
	normalScaleX := normalScaleFor(w)
	normalScaleY := normalScaleFor(h)

	var sumLuma, sumRough, sumAO, sumHeight float64
	total := float64(w * h)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			col := albedoGrid[idx]
			// Apply subtle baked contact shadow into albedo inside deep voids.
			shadowTint := 0.72 + 0.28*aoRefined[idx]
			ar := tmcrmClamp01(col.r * shadowTint)
			ag := tmcrmClamp01(col.g * shadowTint)
			ab := tmcrmClamp01(col.b * shadowTint)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmcrmToU8(ar),
				G: tmcrmToU8(ag),
				B: tmcrmToU8(ab),
				A: 255,
			})
			sumLuma += 0.2126*ar + 0.7152*ag + 0.0722*ab

			// Periodic 3x3 Sobel normal derivation (OpenGL +Y up convention).
			tl := heightGrid[ym*w+xm]
			tc := heightGrid[ym*w+x]
			tr := heightGrid[ym*w+xp]
			ml := heightGrid[y*w+xm]
			mr := heightGrid[y*w+xp]
			bl := heightGrid[yp*w+xm]
			bc := heightGrid[yp*w+x]
			br := heightGrid[yp*w+xp]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25

			nx := -dx * normalScaleX
			ny := dy * normalScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen
			if nz < 0.05 {
				nz = 0.05
			}
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tmcrmToU8(nx*0.5 + 0.5),
				G: tmcrmToU8(ny*0.5 + 0.5),
				B: tmcrmToU8(nz*0.5 + 0.5),
				A: 255,
			})

			rv := roughGrid[idx]
			ru8 := tmcrmToU8(rv)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ru8, G: ru8, B: ru8, A: 255})
			sumRough += rv

			av := aoRefined[idx]
			au8 := tmcrmToU8(av)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: au8, G: au8, B: au8, A: 255})
			sumAO += av

			hv := heightGrid[idx]
			hu8 := tmcrmToU8(hv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hu8, G: hu8, B: hu8, A: 255})
			sumHeight += hv
		}
	}

	return tmcrmMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma / total,
		MeanRoughness:    sumRough / total,
		MeanAO:           sumAO / total,
		MeanHeight:       sumHeight / total,
		SeamlessEdgeDiff: tmcrmSeamlessEdgeDiff(albedoImg),
	}
}

func tmcrmStylePalette(opts tmcrmOptions) (base, dark, knot, voidCol tmcrmRGB) {
	switch opts.Style {
	case "cargo":
		base = tmcrmRGB{r: 0.67, g: 0.55, b: 0.37}
		dark = tmcrmRGB{r: 0.45, g: 0.35, b: 0.22}
		knot = tmcrmRGB{r: 0.58, g: 0.47, b: 0.31}
		voidCol = tmcrmRGB{r: 0.06, g: 0.055, b: 0.048}
	case "braid":
		base = tmcrmRGB{r: 0.84, g: 0.78, b: 0.69}
		dark = tmcrmRGB{r: 0.65, g: 0.58, b: 0.48}
		knot = tmcrmRGB{r: 0.88, g: 0.83, b: 0.74}
		voidCol = tmcrmRGB{r: 0.09, g: 0.08, b: 0.07}
	default: // diamond
		base = tmcrmRGB{r: 0.89, g: 0.84, b: 0.75}
		dark = tmcrmRGB{r: 0.71, g: 0.64, b: 0.54}
		knot = tmcrmRGB{r: 0.93, g: 0.88, b: 0.79}
		voidCol = tmcrmRGB{r: 0.08, g: 0.07, b: 0.06}
	}

	if opts.HasTintRGB {
		t := opts.TintRGB
		base = tmcrmMixRGB(base, t, 0.78)
		dark = tmcrmScaleRGB(base, 0.70)
		knot = tmcrmMixRGB(base, tmcrmRGB{r: 0.96, g: 0.94, b: 0.90}, 0.14)
		voidCol = tmcrmScaleRGB(base, 0.09)
	}
	return base, dark, knot, voidCol
}

// tmcrmEvalDiamond synthesizes classic bohemian diamond-lattice macrame with
// twin-strand twisted cotton cords, thick square knots at every intersection,
// and deep recessed voids.
func tmcrmEvalDiamond(u, v float64, repeat int, wear float64, seed uint64) tmcrmSample {
	rep := float64(repeat)
	twoPi := 2.0 * math.Pi

	// Subtle periodic hand-tied tension wobble.
	wobU := 0.011*math.Sin(twoPi*rep*v+0.4) + (tmcrmPeriodicFBM(u, v, repeat*2, 2, seed^0x11)-0.5)*0.022
	wobV := 0.011*math.Sin(twoPi*rep*u-0.7) + (tmcrmPeriodicFBM(u, v, repeat*2, 2, seed^0x22)-0.5)*0.022
	uw := u + wobU
	vw := v + wobV

	// Diagonal lattice coordinates shifted by 0.5 so tile borders pass through
	// calm diamond centers rather than high-slope knot crests.
	p := (uw+vw)*rep + 0.5
	q := (uw-vw)*rep + 0.5
	dp := tmcrmWrapSigned(p)
	dq := tmcrmWrapSigned(q)

	// Twin-strand cotton cords along p and q.
	const cordR = 0.118
	hP, mP, gP, fP := tmcrmTwistedCord(dp, q, cordR, 2, 5.0, wear, u, v, repeat*12, seed^0x101)
	hQ, mQ, gQ, fQ := tmcrmTwistedCord(dq, p, cordR, 2, 5.0, wear, u, v, repeat*12, seed^0x202)

	// Over/under weave lift so crossing diagonals interlock cleanly.
	overP := 0.5 + 0.5*math.Cos(twoPi*q)
	hP *= 0.62 + 0.12*overP
	hQ *= 0.62 + 0.12*(1.0-overP)

	// Combine diagonal cords.
	h := 0.03
	mask := 0.0
	groove := 0.0
	fray := math.Max(fP, fQ)
	shade := 0.5

	if hP >= hQ {
		h = math.Max(h, hP)
		mask = mP
		groove = gP
		shade = 0.62 + 0.35*hP
	} else {
		h = math.Max(h, hQ)
		mask = mQ
		groove = gQ
		shade = 0.58 + 0.35*hQ
	}
	// Contact crease where both diagonal cords meet.
	if mP > 0.1 && mQ > 0.1 {
		groove = math.Max(groove, 0.35*(1.0-math.Abs(hP-hQ)))
	}

	// Thick square knot collar at every diamond intersection (dp ≈ 0, dq ≈ 0).
	lx := (dp + dq) * 0.5 // local horizontal offset around knot center
	ly := (dp - dq) * 0.5 // local vertical offset around knot center
	knotH, knotM, knotG := tmcrmSquareKnot(lx, ly, 0.22, 0.18, seed^0x303)

	if knotM > 0 {
		h = tmcrmLerp(h, math.Max(h, knotH), knotM)
		mask = math.Max(mask, knotM)
		groove = tmcrmLerp(groove, knotG, knotM)
		shade = tmcrmLerp(shade, 0.72+0.28*knotH, knotM)
	}

	// Ambient occlusion: deep dark voids, crevice shadows around knot collars.
	ao := tmcrmLerp(0.12, 0.94, mask)
	ao *= 1.0 - groove*0.28
	if mask > 0.05 && knotM < 0.2 {
		// Soft shadow cast immediately outside the raised square knot.
		distKnot := math.Hypot(lx/0.26, ly/0.22)
		if distKnot < 1.35 {
			ao *= 0.72 + 0.28*tmcrmSmoothstep(0.85, 1.35, distKnot)
		}
	}

	rough := tmcrmLerp(0.92, 0.80, mask) + groove*0.08 - knotM*0.03
	return tmcrmSample{
		height:    h,
		ao:        tmcrmClamp01(ao),
		roughness: tmcrmClamp01(rough),
		cordMask:  mask,
		knotMask:  knotM,
		groove:    groove,
		fray:      fray,
		shade:     shade,
	}
}

// tmcrmEvalCargo synthesizes heavy maritime/military hemp rope cargo-netting
// with thick 3-ply diagonal twist ridges, lashed cross-knots, and weathered fraying.
func tmcrmEvalCargo(u, v float64, repeat int, wear float64, seed uint64) tmcrmSample {
	rep := float64(repeat)
	twoPi := 2.0 * math.Pi

	// Subtle heavy-rope sag and organic displacement.
	sagU := 0.016*math.Sin(twoPi*rep*v+0.8) + (tmcrmPeriodicFBM(u, v, repeat*2, 2, seed^0x41)-0.5)*0.025
	sagV := 0.016*math.Sin(twoPi*rep*u-0.5) + (tmcrmPeriodicFBM(u, v, repeat*2, 2, seed^0x42)-0.5)*0.025

	gu := (u+sagU)*rep + 0.5
	gv := (v+sagV)*rep + 0.5
	du := tmcrmWrapSigned(gu)
	dv := tmcrmWrapSigned(gv)

	const ropeR = 0.155
	// Vertical rope (along v, centered at du=0) and horizontal rope (along u, centered at dv=0).
	hV, mV, gV, fV := tmcrmTwistedCord(du, gv, ropeR, 3, 4.0, wear*1.35, u, v, repeat*14, seed^0x401)
	hH, mH, gH, fH := tmcrmTwistedCord(dv, gu, ropeR, 3, 4.0, wear*1.35, u, v, repeat*14, seed^0x402)

	// Strictly periodic over/under crossing beneath the lashing for any integer repeat.
	overH := 0.5 + 0.5*math.Cos(twoPi*(gu-gv))
	hH *= 0.64 + 0.10*overH
	hV *= 0.64 + 0.10*(1.0-overH)

	h := 0.02
	mask := 0.0
	groove := 0.0
	fray := math.Max(fV, fH)
	shade := 0.5

	if hH >= hV {
		h = math.Max(h, hH)
		mask = mH
		groove = gH
		shade = 0.58 + 0.36*hH
	} else {
		h = math.Max(h, hV)
		mask = mV
		groove = gV
		shade = 0.54 + 0.36*hV
	}

	// Heavy lashed cross-knot at every rope intersection (du ≈ 0, dv ≈ 0).
	lashH, lashM, lashG := tmcrmLashedCrossKnot(du, dv, 0.24, seed^0x403)
	if lashM > 0 {
		h = tmcrmLerp(h, math.Max(h, lashH), lashM)
		mask = math.Max(mask, lashM)
		groove = tmcrmLerp(groove, lashG, lashM)
		shade = tmcrmLerp(shade, 0.64+0.34*lashH, lashM)
	}

	// Coarse hemp bristle micro-texture across ropes.
	bristle := tmcrmPeriodicFBM(u, v, repeat*24, 2, seed^0x404)
	if mask > 0.1 {
		h = tmcrmClamp01(h + (bristle-0.5)*0.045*mask)
	}

	ao := tmcrmLerp(0.09, 0.92, mask)
	ao *= 1.0 - groove*0.36
	if mask > 0.05 && lashM < 0.2 {
		dKnot := math.Hypot(du, dv) / 0.28
		if dKnot < 1.4 {
			ao *= 0.68 + 0.32*tmcrmSmoothstep(0.85, 1.4, dKnot)
		}
	}

	rough := tmcrmLerp(0.95, 0.84, mask) + groove*0.07 + wear*0.04
	return tmcrmSample{
		height:    h,
		ao:        tmcrmClamp01(ao),
		roughness: tmcrmClamp01(rough),
		cordMask:  mask,
		knotMask:  lashM,
		groove:    groove,
		fray:      fray,
		shade:     shade,
	}
}

// tmcrmEvalBraid synthesizes dense vertical square-knot sennit columns interleaved
// with diagonal clove-hitch ribs, fine cotton roughness, and rich inter-cord AO.
func tmcrmEvalBraid(u, v float64, repeat int, wear float64, seed uint64) tmcrmSample {
	rep := float64(repeat)
	twoPi := 2.0 * math.Pi

	// Slight organic textile weave drift.
	driftU := (tmcrmPeriodicFBM(u, v, repeat*2, 2, seed^0x51) - 0.5) * 0.014
	driftV := (tmcrmPeriodicFBM(u, v, repeat*2, 2, seed^0x52) - 0.5) * 0.014
	uw := u + driftU
	vw := v + driftV

	cu := tmcrmWrapSigned(uw*rep + 0.5)   // [-0.5, 0.5) across one sennit+rib column
	courses := vw*rep + 0.5               // square-knot & clove-hitch courses per tile repeat
	cv := tmcrmWrapSigned(courses)        // [-0.5, 0.5) within one knot course
	altSign := math.Sin(twoPi * vw * rep) // smooth left/right picot alternation

	h := 0.04
	mask := 0.0
	groove := 0.0
	knotMask := 0.0
	fray := 0.0
	shade := 0.5

	// 1. Diagonal clove-hitch ribs bridging between adjacent sennit columns.
	// Symmetric chevron slanting away from the sennit centerline (|cu| in [0.16..0.5]).
	absCU := math.Abs(cu)
	ribPhase := courses + absCU*1.0
	dRib := tmcrmWrapSigned(ribPhase)
	ribR := 0.40
	if math.Abs(dRib) < ribR*1.15 && absCU > 0.14 {
		// Individual clove-hitch beads along each diagonal rib (integer at |cu|=0.5).
		beadCoord := absCU * 4.0
		bead := 0.5 + 0.5*math.Cos(twoPi*beadCoord)
		normD := math.Abs(dRib) / ribR
		if normD < 1.0 {
			prof := math.Sqrt(math.Max(0, 1.0-normD*normD))
			twist := 0.5 + 0.5*math.Cos(twoPi*(beadCoord*2.0+dRib*1.0))
			ribH := 0.62 * prof * (0.78 + 0.14*bead + 0.08*twist)
			// Fade smoothly where rib tucks beneath the sennit column edge.
			edgeFade := tmcrmSmoothstep(0.14, 0.25, absCU)
			ribH *= 0.68 + 0.32*edgeFade
			ribM := tmcrmSmoothstep(1.0, 0.68, normD) * tmcrmSmoothstep(0.14, 0.22, absCU)
			ribG := (1.0 - bead) * 0.42 * ribM
			if ribH > h {
				h = ribH
				mask = math.Max(mask, ribM)
				groove = math.Max(groove, ribG)
				shade = 0.55 + 0.38*ribH
			}
		}
	}

	// 2. Vertical core cords running inside the sennit column.
	for _, coreOff := range []float64{-0.055, 0.055} {
		dc := cu - coreOff
		hc, mc, gc, fc := tmcrmTwistedCord(dc, courses, 0.06, 2, 3.0, wear*0.7, u, v, repeat*12, seed^0x505)
		hc *= 0.56
		if hc > h {
			h = hc
			mask = math.Max(mask, mc)
			groove = math.Max(groove, gc)
			fray = math.Max(fray, fc)
			shade = 0.52 + 0.35*hc
		}
	}

	// 3. Raised vertical square-knot sennit collars along cu ≈ 0.
	// Horizontal wrap bar + alternating side picot loop.
	if absCU < 0.27 {
		normU := absCU / 0.24
		normV := math.Abs(cv) / 0.42
		if normU < 1.15 && normV < 1.0 {
			// Pill-shaped sennit bar with slight central cinch.
			cinch := 1.0 - 0.12*math.Exp(-cu*cu/(0.05*0.05))
			uProf := math.Sqrt(math.Max(0, 1.0-math.Min(1.0, normU*normU)))
			vProf := math.Sqrt(math.Max(0, 1.0-normV*normV))
			// Cord wrap ridges running horizontally across the sennit bar.
			wrapTwist := 0.5 + 0.5*math.Cos(twoPi*(cu*6.0+cv*1.2))
			sennitH := (0.78 + 0.19*uProf*vProf) * cinch * (0.87 + 0.13*wrapTwist)
			// Raised side picot lobe alternating left/right each course.
			picotSide := 0.18
			if altSign < 0 {
				picotSide = -0.18
			}
			dp := math.Hypot((cu-picotSide)/0.09, cv/0.26)
			if dp < 1.0 {
				picotH := 0.91 * math.Sqrt(1.0-dp*dp)
				if picotH > sennitH {
					sennitH = picotH
				}
			}
			sennitM := tmcrmSmoothstep(1.0, 0.68, math.Max(normU, normV))
			if sennitM > 0 {
				h = tmcrmLerp(h, math.Max(h, sennitH), sennitM)
				mask = math.Max(mask, sennitM)
				knotMask = math.Max(knotMask, sennitM)
				sennitG := (1.0-wrapTwist)*0.30 + tmcrmSmoothstep(0.68, 0.98, normV)*0.52
				groove = tmcrmLerp(groove, sennitG, sennitM)
				shade = tmcrmLerp(shade, 0.66+0.34*sennitH, sennitM)
			}
		}
	}

	// Fine cotton fiber fuzz.
	if wear > 0 {
		fuzz := tmcrmPeriodicFBM(u, v, repeat*24, 2, seed^0x509)
		fray = math.Max(fray, wear*(1.0-mask)*tmcrmSmoothstep(0.62, 0.92, fuzz)*0.55)
	}

	// Rich inter-cord AO: deep channel crevices between sennit columns and ribs.
	ao := tmcrmLerp(0.10, 0.95, mask)
	ao *= 1.0 - groove*0.34
	// Crevice darkening along the seam where ribs meet the sennit column (|cu| ≈ 0.22).
	seamDist := math.Abs(absCU - 0.225)
	if seamDist < 0.06 {
		ao *= 0.66 + 0.34*(seamDist/0.06)
	}

	rough := tmcrmLerp(0.93, 0.77, mask) + groove*0.09
	return tmcrmSample{
		height:    h,
		ao:        tmcrmClamp01(ao),
		roughness: tmcrmClamp01(rough),
		cordMask:  mask,
		knotMask:  knotMask,
		groove:    groove,
		fray:      fray,
		shade:     shade,
	}
}

// tmcrmTwistedCord evaluates a cylindrical multi-ply twisted cord at signed
// distance d from its centerline and periodic arc coordinate s.
func tmcrmTwistedCord(d, s, radius float64, plies int, twistPerCell, wear, u, v float64, fuzzPeriod int, seed uint64) (height, mask, groove, fray float64) {
	absD := math.Abs(d)
	normD := absD / radius

	// Fraying wisps just outside the cord silhouette.
	if wear > 0 && normD >= 0.72 && normD < 1.0+0.42*wear {
		fn := tmcrmPeriodicFBM(u, v, fuzzPeriod, 2, seed^0x999)
		falloff := 1.0 - tmcrmSmoothstep(0.75, 1.0+0.42*wear, normD)
		fray = tmcrmClamp01((fn - 0.42) * 2.2 * wear * falloff)
	}

	if normD >= 1.0 {
		return 0, 0, 0, fray
	}

	cyl := math.Sqrt(math.Max(0, 1.0-normD*normD))
	twoPi := 2.0 * math.Pi

	// Helical ply ridge modulation: periodic because twistPerCell is an integer per cell.
	plySlope := 0.55
	if plies >= 3 {
		plySlope = 0.80
	}
	phase := twoPi * (s*twistPerCell + (d/radius)*plySlope)
	plyWave := 0.5 + 0.5*math.Cos(phase)
	plyRidge := math.Pow(plyWave, 0.72)

	// Twin-strand split groove for 2-ply macrame cords; 3-ply deep valleys for cargo rope.
	plyDepth := 0.22
	if plies >= 3 {
		plyDepth = 0.34
	}
	height = cyl * (1.0 - plyDepth + plyDepth*plyRidge)

	// Subtle micro-filament striations along the strand.
	micro := 0.5 + 0.5*math.Cos(twoPi*(s*twistPerCell*3.0+(d/radius)*2.4))
	height += 0.025 * cyl * (micro - 0.5)

	mask = tmcrmSmoothstep(1.0, 0.80, normD)
	groove = (1.0 - plyRidge) * mask
	if plies == 2 {
		// Subtle center twin-cord parting crease.
		centerCrease := math.Exp(-normD * normD / (0.14 * 0.14))
		height *= 1.0 - 0.10*centerCrease
		groove = math.Max(groove, 0.35*centerCrease*mask)
	}
	return tmcrmClamp01(height), mask, tmcrmClamp01(groove), fray
}

// tmcrmSquareKnot builds a raised macrame square-knot collar centered at (0, 0).
func tmcrmSquareKnot(lx, ly, rx, ry float64, seed uint64) (height, mask, groove float64) {
	nx := lx / rx
	ny := ly / ry
	r2 := nx*nx + ny*ny
	if r2 >= 1.35 {
		return 0, 0, 0
	}

	twoPi := 2.0 * math.Pi
	// Two horizontal wrapping bars (top and bottom of square knot) + side shoulders.
	barY := math.Abs(ny)
	barRidge := math.Exp(-math.Pow((barY-0.36)/0.34, 2.0))
	centerPinch := 1.0 - 0.14*math.Exp(-nx*nx/(0.18*0.18))
	dome := math.Sqrt(math.Max(0, 1.0-math.Min(1.0, r2/1.15)))

	// Transverse cord twist ridges along the wrapping bar.
	wrapTwist := 0.5 + 0.5*math.Cos(twoPi*(nx*2.5+ny*0.7+float64(seed%7)*0.1))

	height = (0.74 + 0.24*dome*(0.55+0.45*barRidge)) * centerPinch * (0.88 + 0.12*wrapTwist)
	mask = tmcrmSmoothstep(1.15, 0.72, r2)
	groove = (1.0-wrapTwist)*0.26 + (1.0-barRidge)*0.22
	return tmcrmClamp01(height), mask, tmcrmClamp01(groove)
}

// tmcrmLashedCrossKnot builds a heavy maritime diagonal-lashed cross-knot at (0, 0).
func tmcrmLashedCrossKnot(du, dv, radius float64, seed uint64) (height, mask, groove float64) {
	dist := math.Hypot(du, dv) / radius
	if dist >= 1.25 {
		return 0, 0, 0
	}

	twoPi := 2.0 * math.Pi
	// Rotated diagonal coordinates for the two cross-lashing bands.
	d1 := (du + dv) * 0.70710678 / radius
	d2 := (du - dv) * 0.70710678 / radius

	band1 := math.Exp(-d1 * d1 / (0.42 * 0.42))
	band2 := math.Exp(-d2 * d2 / (0.42 * 0.42))
	// Seizing cord turns across each lashing band.
	turns1 := 0.5 + 0.5*math.Cos(twoPi*(d1*3.0+0.15))
	turns2 := 0.5 + 0.5*math.Cos(twoPi*(d2*3.0+float64(seed%5)*0.1))

	dome := math.Sqrt(math.Max(0, 1.0-math.Min(1.0, dist*dist/1.12)))
	h1 := band1 * (0.82 + 0.18*turns1)
	h2 := band2 * (0.82 + 0.18*turns2)

	var lashing, grov float64
	if h1 >= h2 {
		lashing = h1
		grov = (1.0 - turns1) * 0.42
	} else {
		lashing = h2
		grov = (1.0 - turns2) * 0.42
	}

	height = 0.68 + 0.30*dome*(0.50+0.50*lashing)
	mask = tmcrmSmoothstep(1.12, 0.68, dist)
	groove = tmcrmClamp01(grov + (1.0-dome)*0.25)
	return tmcrmClamp01(height), mask, groove
}

func tmcrmPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, ampSum float64
	amp := 0.5
	p := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * tmcrmPeriodicNoise(u, v, p, p, seed+uint64(o)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		p *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tmcrmPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := tmcrmWrap01(u) * float64(px)
	fy := tmcrmWrap01(v) * float64(py)
	x0 := int(math.Floor(fx)) % px
	y0 := int(math.Floor(fy)) % py
	if x0 < 0 {
		x0 += px
	}
	if y0 < 0 {
		y0 += py
	}
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	tx := fx - math.Floor(fx)
	ty := fy - math.Floor(fy)
	sx := tmcrmFade(tx)
	sy := tmcrmFade(ty)

	n00 := tmcrmHash01(x0, y0, seed)
	n10 := tmcrmHash01(x1, y0, seed)
	n01 := tmcrmHash01(x0, y1, seed)
	n11 := tmcrmHash01(x1, y1, seed)

	nx0 := tmcrmLerp(n00, n10, sx)
	nx1 := tmcrmLerp(n01, n11, sx)
	return tmcrmLerp(nx0, nx1, sy)
}

func tmcrmHash01(x, y int, seed uint64) float64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmcrmFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tmcrmWrap01(x float64) float64 {
	return x - math.Floor(x)
}

func tmcrmWrapSigned(x float64) float64 {
	return tmcrmWrap01(x+0.5) - 0.5
}

func tmcrmSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tmcrmClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tmcrmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmcrmClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tmcrmMixRGB(a, b tmcrmRGB, t float64) tmcrmRGB {
	t = tmcrmClamp01(t)
	return tmcrmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmcrmScaleRGB(c tmcrmRGB, s float64) tmcrmRGB {
	return tmcrmRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tmcrmClampRGB(c tmcrmRGB) tmcrmRGB {
	return tmcrmRGB{r: tmcrmClamp01(c.r), g: tmcrmClamp01(c.g), b: tmcrmClamp01(c.b)}
}

func tmcrmToU8(v float64) uint8 {
	v = tmcrmClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmcrmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tmcrmSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}
