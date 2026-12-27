package texpe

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
	"slices"
	"strconv"
	"strings"
)

const (
	tpgbdDefaultSize   = 512
	tpgbdMinSize       = 16
	tpgbdMaxSize       = 4096
	tpgbdDefaultRepeat = 8
	tpgbdMinRepeat     = 2
	tpgbdMaxRepeat     = 64
	tpgbdDefaultWear   = 0.35
	tpgbdDefaultSeed   = int64(42)

	tpgbdSqrt3     = 1.7320508075688772
	tpgbdHalfSqrt3 = 0.8660254037844386
)

var tpgbdStyles = []string{"masonite"}

// tpgbdSheetVariant is the metal sheet and the hex grille kiln gen tex pegboard drew before they became styles of perforatedmetal, with the defaults and ranges they had.
var tpgbdSheetVariant = clikit.Variant{Values: tpgbdSheetStyles, Command: &clikit.Command{Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	return tpgbdDefineStyles(a, fs, "perforatedmetal", tpgbdSheetStyles)
}}}

var tpgbdSheetStyles = []string{"toolwall", "hex-grille"}

var TexpegboardCommand = &clikit.Command{
	Name:    "texpegboard",
	Summary: "Synthesize seamless procedural brown hardboard pegboard PBR textures, the garage tool wall with round holes; kiln gen tex perforatedmetal makes the metal ones",
	Define:  tpgbdDefine,
	Out:     clikit.OutMaps,
}

type tpgbdOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tpgbdRGB
	Wear    float64
	Seed    int64
}

type tpgbdOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tpgbdMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	OpenAreaRatio    float64
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tpgbdResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	OpenAreaRatio    float64 `json:"openAreaRatio"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tpgbdRGB struct {
	r, g, b float64
}

type tpgbdHexSample struct {
	cellX    int
	cellY    int
	localX   float64
	localY   float64
	hexDist  float64 // 0 at center, 1 at hex boundary
	edgeDist float64 // 0 at hex boundary, 1 at center
}

func tpgbdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	return tpgbdDefineStyles(a, fs, "pegboard", tpgbdStyles)
}

// tpgbdDefineStyles is the generator of these styles, the first the default, as kiln gen tex kind has it.
func tpgbdDefineStyles(a *clikit.IO, fs *flag.FlagSet, kind string, styles []string) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&style, "style", styles[0], "pegboard `style` ("+strings.Join(styles, ", ")+"); kiln gen tex perforatedmetal makes a metal tool wall and a hex grille")
	size := clikit.SizeVar(fs, tpgbdDefaultSize, tpgbdMinSize, tpgbdMaxSize)
	fs.IntVar(&repeat, "repeat", tpgbdDefaultRepeat, fmt.Sprintf("perforation grid `repeats` per tile (%d..%d)", tpgbdMinRepeat, tpgbdMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint override for the board surface")
	fs.Float64Var(&wear, "wear", tpgbdDefaultWear, "surface scuff, oil, and edge-chip `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tpgbdDefaultSeed, "deterministic integer `seed` for grain and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex %s takes no positional arguments, got %d", kind, len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex %s requires -o <folder or albedo.png>", kind)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !slices.Contains(styles, style) {
			return clikit.Usagef("-style must be one of %s, got %q; kiln gen tex perforatedmetal makes -style %s", strings.Join(styles, ", "), style, strings.Join(tpgbdSheetStyles, " and "))
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tpgbdMinRepeat || repeat > tpgbdMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tpgbdMinRepeat, tpgbdMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		var (
			hasTint bool
			tintRGB tpgbdRGB
			normHex string
		)
		tintTrim := strings.TrimSpace(tint)
		if tintTrim != "" {
			parsed, hexStr, err := tpgbdParseHexColor(tintTrim)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normHex = hexStr
		}

		opts := tpgbdOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tpgbdSynthesize(opts)
		paths := tpgbdResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tpgbdWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tpgbdResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "tex" + kind},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			OpenAreaRatio:    maps.OpenAreaRatio,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, open=%.3f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.OpenAreaRatio, maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpgbdParseHexColor(raw string) (tpgbdRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tpgbdRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tpgbdRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tpgbdRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tpgbdResolvePaths(outPrefix string) tpgbdOutputPaths {
	return tpgbdOutputPaths{
		albedo:    clikit.MapPath(outPrefix, "albedo"),
		normal:    clikit.MapPath(outPrefix, "normal"),
		roughness: clikit.MapPath(outPrefix, "roughness"),
		ao:        clikit.MapPath(outPrefix, "ao"),
		height:    clikit.MapPath(outPrefix, "height"),
	}
}

func tpgbdWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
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

func tpgbdSynthesize(opts tpgbdOptions) tpgbdMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heights := make([]float64, total)
	aoBias := make([]float64, total)

	var sumLuma, sumRough, sumOpen float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	hexCols := opts.Repeat
	hexRows := tpgbdPeriodicHexRows(hexCols)
	hexW := float64(hexCols)
	hexH := float64(hexRows) * tpgbdHalfSqrt3

	// Metal style alternates round holes and vertical slots; enforce even grid count so (ix+iy)%2 wraps seamlessly.
	metalGrid := opts.Repeat
	if metalGrid%2 != 0 {
		metalGrid++
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			var (
				col      tpgbdRGB
				hVal     float64
				roughVal float64
				aoVal    float64
				openMask float64
			)

			switch opts.Style {
			case "toolwall":
				col, hVal, roughVal, aoVal, openMask = tpgbdShadeMetal(opts, u, v, metalGrid)
			case "hex-grille":
				hs := tpgbdEvalHex(u*hexW, v*hexH, hexCols, hexRows)
				col, hVal, roughVal, aoVal, openMask = tpgbdShadeHex(opts, u, v, hs, hexCols, hexRows)
			default: // masonite
				col, hVal, roughVal, aoVal, openMask = tpgbdShadeMasonite(opts, u, v, opts.Repeat)
			}

			idx := y*w + x
			heights[idx] = hVal
			aoBias[idx] = aoVal

			rC := tpgbdClamp01(col.r)
			gC := tpgbdClamp01(col.g)
			bC := tpgbdClamp01(col.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tpgbdToByte(rC),
				G: tpgbdToByte(gC),
				B: tpgbdToByte(bC),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tpgbdToByte(tpgbdClamp01(roughVal))})
			heightImg.SetGray(x, y, color.Gray{Y: tpgbdToByte(tpgbdClamp01(hVal))})

			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
			sumRough += tpgbdClamp01(roughVal)
			sumOpen += openMask
		}
	}

	// Derive seamless tangent-space normal map and combined cavity AO from the periodic heightfield.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalStrengthX := tpgbdNormalStrength(opts.Style, w, opts.Repeat)
	normalStrengthY := tpgbdNormalStrength(opts.Style, h, opts.Repeat)
	var sumAO float64
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25

			nx := -dx * normalStrengthX
			ny := dy * normalStrengthY // OpenGL +Y up
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tpgbdToByte(nx*0.5 + 0.5),
				G: tpgbdToByte(ny*0.5 + 0.5),
				B: tpgbdToByte(nz*0.5 + 0.5),
				A: 255,
			})

			avgNbr := (hTL + hT + hTR + hL + hR + hBL + hB + hBR) / 8.0
			localOcc := tpgbdClamp((avgNbr-hC)*2.4, 0, 0.35)
			aoFinal := tpgbdClamp(aoBias[idx]*(1.0-localOcc), 0.04, 1.0)
			aoImg.SetGray(x, y, color.Gray{Y: tpgbdToByte(aoFinal)})
			sumAO += aoFinal
		}
	}

	invTotal := 1.0 / float64(total)
	return tpgbdMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		OpenAreaRatio:    sumOpen * invTotal,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: tpgbdSeamlessEdgeDiff(albedoImg),
	}
}

func tpgbdNormalStrength(style string, size, repeat int) float64 {
	scale := float64(size) / float64(repeat*32)
	if scale < 1.2 {
		scale = 1.2
	}
	if scale > 5.5 {
		scale = 5.5
	}
	switch style {
	case "toolwall":
		return scale * 2.2
	case "hex-grille":
		return scale * 2.4
	default: // masonite
		return scale * 1.9
	}
}

// tpgbdShadeMasonite synthesizes classic warm-brown tempered hardboard garage pegboard
// with a uniform grid of drilled peg holes, chamfered hole rims, fibrous pressed-wood
// grain, and oil/scuff wear.
func tpgbdShadeMasonite(opts tpgbdOptions, u, v float64, grid int) (tpgbdRGB, float64, float64, float64, float64) {
	gf := float64(grid)
	gx := u * gf
	gy := v * gf
	ix := tpgbdMod(int(math.Floor(gx)), grid)
	iy := tpgbdMod(int(math.Floor(gy)), grid)
	fx := gx - math.Floor(gx) - 0.5
	fy := gy - math.Floor(gy) - 0.5

	cellRand := tpgbdHash2D(ix, iy, opts.Seed+17)
	dist := math.Hypot(fx, fy)

	// Drilled round peg hole + countersunk chamfer rim.
	holeR := 0.165
	chamferR := 0.228
	holeMask := 1.0 - tpgbdSmoothstep(holeR-0.020, holeR+0.015, dist)
	chamferMask := tpgbdSmoothstep(holeR-0.012, holeR+0.025, dist) * (1.0 - tpgbdSmoothstep(chamferR-0.018, chamferR+0.016, dist))
	chamferSlope := tpgbdSmoothstep(holeR, chamferR, dist)

	// Fibrous pressed-wood hardboard grain (periodic in both U and V).
	coarseFiber := tpgbdPeriodicFBM(u, v, grid*2, grid*2, 3, opts.Seed+101)
	fineSpeck := tpgbdPeriodicFBM(u, v, grid*8, grid*8, 2, opts.Seed+211)
	pressedStreak := tpgbdPeriodicFBM(u, v, grid*3, grid*9, 2, opts.Seed+307)
	grain := coarseFiber*0.48 + fineSpeck*0.32 + pressedStreak*0.20

	// Wear: periodic oil/grease smudges + vertical tool-hook scuff trail just below each hole.
	oilBlob := tpgbdPeriodicFBM(u, v, tpgbdMaxInt(2, grid/2), tpgbdMaxInt(2, grid/2), 3, opts.Seed+419)
	oilMask := tpgbdSmoothstep(0.56, 0.84, oilBlob) * opts.Wear

	// Tool hanger scuff mark below each peg hole (in +Y downward direction).
	scuffDist := math.Hypot(fx*1.7, (fy-0.25)*0.85)
	hookScuff := (1.0 - tpgbdSmoothstep(0.06, 0.22, scuffDist)) * (0.45 + 0.55*cellRand) * opts.Wear * (1.0 - holeMask)

	// Heightfield: flat pressed board, sloped chamfer, deep dark drilled hole.
	boardH := 0.90 + (grain-0.5)*0.042 - hookScuff*0.025
	holeFloor := 0.04 + 0.03*fineSpeck
	chamferH := tpgbdLerp(0.46, boardH, chamferSlope)
	height := tpgbdLerp(chamferH, holeFloor, holeMask)
	if dist > chamferR {
		height = boardH
	}
	height = tpgbdClamp01(height)

	// Warm tempered hardboard palette, optionally shifted by -tint.
	baseDark := tpgbdRGB{0.34, 0.22, 0.13}
	baseLight := tpgbdRGB{0.52, 0.36, 0.22}
	if opts.HasTint {
		baseDark = tpgbdScaleRGB(opts.TintRGB, 0.72)
		baseLight = tpgbdLerpRGB(opts.TintRGB, tpgbdRGB{1, 1, 1}, 0.14)
	}
	boardCol := tpgbdLerpRGB(baseDark, baseLight, grain)

	// Slightly raw/lighter exposed pressed fibers along the drilled chamfer rim.
	rimFiberCol := tpgbdLerpRGB(baseLight, tpgbdRGB{0.72, 0.56, 0.38}, 0.45)
	boardCol = tpgbdLerpRGB(boardCol, rimFiberCol, chamferMask*0.42)

	// Apply oil darkening and hook-rub scuffing.
	oilDark := tpgbdScaleRGB(baseDark, 0.55)
	boardCol = tpgbdLerpRGB(boardCol, oilDark, oilMask*0.55)
	boardCol = tpgbdLerpRGB(boardCol, tpgbdScaleRGB(baseDark, 0.68), hookScuff*0.45)

	// Dark recessed cavity inside peg hole.
	cavityCol := tpgbdLerpRGB(tpgbdRGB{0.055, 0.040, 0.028}, tpgbdRGB{0.022, 0.016, 0.012}, holeMask)
	albedo := tpgbdLerpRGB(boardCol, cavityCol, holeMask)

	// Matte fibrous hardboard roughness; oil spots slightly glossier, cavity fully matte.
	rough := 0.78 + (fineSpeck-0.5)*0.12 - oilMask*0.18 - hookScuff*0.08 + chamferMask*0.07
	rough = tpgbdLerp(rough, 0.96, holeMask)
	rough = tpgbdClamp(rough, 0.38, 0.98)

	// Analytical AO: full face = 1.0, chamfer transitions smoothly, hole cavity deeply occluded.
	ao := tpgbdLerp(tpgbdLerp(0.68, 1.0, chamferSlope), 0.08, holeMask)
	if dist > chamferR {
		ao = 1.0 - oilMask*0.08
	}

	return albedo, height, rough, tpgbdClamp(ao, 0.05, 1.0), holeMask
}

// tpgbdShadeMetal synthesizes industrial powder-coated galvanized steel tool-wall pegboard
// with alternating round peg holes and vertical hanger slots, crisp stamped dimple bevels,
// and metallic edge chips.
func tpgbdShadeMetal(opts tpgbdOptions, u, v float64, grid int) (tpgbdRGB, float64, float64, float64, float64) {
	gf := float64(grid)
	gx := u * gf
	gy := v * gf
	ix := tpgbdMod(int(math.Floor(gx)), grid)
	iy := tpgbdMod(int(math.Floor(gy)), grid)
	fx := gx - math.Floor(gx) - 0.5
	fy := gy - math.Floor(gy) - 0.5

	cellRand := tpgbdHash2D(ix, iy, opts.Seed+53)
	isSlot := (ix+iy)%2 == 1

	var dist float64
	if isSlot {
		// Vertical rounded-capsule hanger slot centered in the cell.
		slotHalfLen := 0.145
		slotR := 0.095
		py := tpgbdClamp(fy, -slotHalfLen, slotHalfLen)
		dist = math.Hypot(fx, fy-py) - slotR
	} else {
		// Standard round peg hole.
		holeR := 0.145
		dist = math.Hypot(fx, fy) - holeR
	}

	// dist < 0 inside opening, 0..bevelW on stamped dimple bevel.
	bevelW := 0.068
	holeMask := 1.0 - tpgbdSmoothstep(-0.015, 0.014, dist)
	bevelSlope := tpgbdSmoothstep(0.0, bevelW, dist)
	bevelRim := tpgbdBell(dist, bevelW*0.42, bevelW*0.36)

	// Powder-coat micro-orange-peel texture + subtle panel tonal variation.
	peel := tpgbdPeriodicFBM(u, v, grid*10, grid*10, 2, opts.Seed+521)
	panelVar := tpgbdPeriodicFBM(u, v, tpgbdMaxInt(2, grid/2), tpgbdMaxInt(2, grid/2), 2, opts.Seed+613)
	scratchNoise := tpgbdPeriodicFBM(u, v, grid*12, grid*3, 2, opts.Seed+709)

	// Stamped dimple height profile: slight outward lip before curving down into the perforation.
	lipBump := tpgbdBell(dist, bevelW*1.12, bevelW*0.35) * 0.032
	panelH := 0.91 + lipBump + (peel-0.5)*0.020
	bevelH := tpgbdLerp(0.38, panelH, bevelSlope)
	holeFloor := 0.03 + 0.02*peel
	height := tpgbdLerp(bevelH, holeFloor, holeMask)
	if dist > bevelW*1.8 {
		height = panelH
	}
	height = tpgbdClamp01(height)

	// Powder-coated industrial slate-steel default palette, or -tint override.
	coatDark := tpgbdRGB{0.19, 0.23, 0.28}
	coatLight := tpgbdRGB{0.27, 0.32, 0.39}
	if opts.HasTint {
		coatDark = tpgbdScaleRGB(opts.TintRGB, 0.80)
		coatLight = tpgbdLerpRGB(opts.TintRGB, tpgbdRGB{1, 1, 1}, 0.12)
	}
	coatCol := tpgbdLerpRGB(coatDark, coatLight, 0.35+0.45*peel+0.20*panelVar)

	// Metallic edge chips where metal tool hooks scrape the powder coat off the rim.
	chipNoise := tpgbdPeriodicFBM(u, v, grid*7, grid*7, 3, opts.Seed+827)
	chipMask := bevelRim * tpgbdSmoothstep(0.42-0.25*opts.Wear, 0.72-0.20*opts.Wear, chipNoise*(0.65+0.35*cellRand)) * opts.Wear
	fineScratch := tpgbdSmoothstep(0.76, 0.90, scratchNoise) * opts.Wear * 0.45 * (1.0 - holeMask)
	bareMetal := tpgbdClamp01(chipMask + fineScratch)

	// Exposed galvanized steel color.
	steelCol := tpgbdRGB{0.68, 0.71, 0.75}
	surfaceCol := tpgbdLerpRGB(coatCol, steelCol, bareMetal*0.85)

	// Subtle workshop dust/grime darkening when wear is high.
	grime := tpgbdSmoothstep(0.58, 0.88, panelVar) * opts.Wear * 0.25
	surfaceCol = tpgbdLerpRGB(surfaceCol, tpgbdRGB{0.10, 0.11, 0.12}, grime)

	// Deep shadowed cavity behind steel tool wall.
	cavityCol := tpgbdRGB{0.025, 0.028, 0.034}
	albedo := tpgbdLerpRGB(surfaceCol, cavityCol, holeMask)

	// Satin powder coat (~0.42) vs bare chipped steel (~0.20) vs dark cavity (~0.94).
	rough := 0.42 + (peel-0.5)*0.08 + grime*0.25
	rough = tpgbdLerp(rough, 0.20, bareMetal)
	rough = tpgbdLerp(rough, 0.94, holeMask)
	rough = tpgbdClamp(rough, 0.15, 0.96)

	ao := tpgbdLerp(tpgbdLerp(0.62, 1.0, bevelSlope), 0.07, holeMask)
	if dist > bevelW {
		ao = 1.0 - grime*0.12
	}

	return albedo, height, rough, tpgbdClamp(ao, 0.05, 1.0), holeMask
}

// tpgbdShadeHex synthesizes a modern sci-fi / amplifier staggered hexagonal perforated
// sheet-metal grille with high open-area ratio, dark interior backing AO, and brushed satin sheen.
func tpgbdShadeHex(opts tpgbdOptions, u, v float64, hs tpgbdHexSample, nx, ny int) (tpgbdRGB, float64, float64, float64, float64) {
	// Thin metallic web (high open-area ratio ~58-62%) with crisp beveled aperture edges.
	webWidth := 0.21
	holeMask := tpgbdSmoothstep(webWidth*0.72, webWidth*1.28, hs.edgeDist)
	chamfer := tpgbdBell(hs.edgeDist, webWidth, webWidth*0.30)

	// Periodic horizontal brushed satin metal streaks + fine micro-grit.
	brush := tpgbdPeriodicFBM(u, v, nx*2, ny*14, 2, opts.Seed+919)
	microGrit := tpgbdPeriodicFBM(u, v, nx*6, ny*6, 2, opts.Seed+1031)
	backingFoam := tpgbdPeriodicFBM(u, v, nx*12, ny*12, 2, opts.Seed+1109)
	cellVar := tpgbdHash2D(hs.cellX, hs.cellY, opts.Seed+1217)

	// Height: crisp flat brushed metal web dropping steeply into recessed acoustic cavity.
	webH := 0.94 + (brush-0.5)*0.022
	cavityH := 0.05 + 0.03*backingFoam
	height := tpgbdLerp(webH, cavityH, holeMask)
	height = tpgbdClamp01(height)

	// Brushed anodized gunmetal / satin aluminum palette, or -tint override.
	metalDark := tpgbdRGB{0.25, 0.27, 0.31}
	metalLight := tpgbdRGB{0.44, 0.47, 0.52}
	if opts.HasTint {
		metalDark = tpgbdScaleRGB(opts.TintRGB, 0.68)
		metalLight = tpgbdLerpRGB(opts.TintRGB, tpgbdRGB{0.92, 0.94, 0.97}, 0.28)
	}
	webCol := tpgbdLerpRGB(metalDark, metalLight, brush*0.62+microGrit*0.23+0.15*cellVar)
	// Machined bevel rim highlight.
	rimHi := tpgbdLerpRGB(metalLight, tpgbdRGB{0.78, 0.81, 0.86}, 0.55)
	webCol = tpgbdLerpRGB(webCol, rimHi, chamfer*0.42)

	// Wear: subtle brushed scuffing and darkened dust patina along webs.
	patina := tpgbdPeriodicFBM(u, v, tpgbdMaxInt(2, nx/2), tpgbdMaxInt(2, ny/2), 3, opts.Seed+1307)
	wearDust := tpgbdSmoothstep(0.52, 0.86, patina) * opts.Wear
	webCol = tpgbdLerpRGB(webCol, tpgbdScaleRGB(metalDark, 0.62), wearDust*0.45)

	// Deep dark acoustic backing cloth/foam visible behind the hexagonal grille.
	backingCol := tpgbdLerpRGB(tpgbdRGB{0.032, 0.035, 0.042}, tpgbdRGB{0.058, 0.062, 0.072}, backingFoam)
	albedo := tpgbdLerpRGB(webCol, backingCol, holeMask)

	// Brushed satin metal (~0.28-0.38) vs matte acoustic backing (~0.94).
	rough := 0.31 + (brush-0.5)*0.09 - chamfer*0.07 + wearDust*0.18
	rough = tpgbdLerp(rough, 0.94, holeMask)
	rough = tpgbdClamp(rough, 0.14, 0.97)

	// Strong interior backing AO inside hex perforations.
	ao := tpgbdLerp(1.0-wearDust*0.10, 0.08+0.06*(1.0-tpgbdClamp01(hs.edgeDist)), holeMask)

	return albedo, height, rough, tpgbdClamp(ao, 0.05, 1.0), holeMask
}

// tpgbdPeriodicHexRows returns the nearest even row count >= 2 so pointy-top
// hexagons remain near-regular and wrap seamlessly across the tile's Y seam.
func tpgbdPeriodicHexRows(cols int) int {
	pairs := int(math.Round(float64(cols) / tpgbdSqrt3))
	if pairs < 1 {
		pairs = 1
	}
	return pairs * 2
}

// tpgbdEvalHex evaluates a strictly periodic pointy-top hexagonal lattice of nx columns
// by ny (even) rows and returns wrapped cell coordinates and exact hex distances.
func tpgbdEvalHex(px, py float64, nx, ny int) tpgbdHexSample {
	j0 := int(math.Floor(py/tpgbdHalfSqrt3 + 0.5))

	bestDist2 := math.MaxFloat64
	var bestI, bestJ int
	var bestLX, bestLY float64

	for dj := -1; dj <= 1; dj++ {
		j := j0 + dj
		jWrap := tpgbdMod(j, ny)
		cy := float64(j) * tpgbdHalfSqrt3
		xOff := 0.5 * float64(jWrap&1)
		i0 := int(math.Floor(px - xOff + 0.5))
		for di := -1; di <= 1; di++ {
			i := i0 + di
			cx := float64(i) + xOff
			lx := px - cx
			ly := py - cy
			d2 := lx*lx + ly*ly
			if d2 < bestDist2 {
				bestDist2 = d2
				bestI = i
				bestJ = j
				bestLX = lx
				bestLY = ly
			}
		}
	}

	ax := math.Abs(bestLX)
	ay := math.Abs(bestLY)
	hexDist := math.Max(ax, 0.5*ax+tpgbdHalfSqrt3*ay) * 2.0
	if hexDist > 1.0 {
		hexDist = 1.0
	}

	return tpgbdHexSample{
		cellX:    tpgbdMod(bestI, nx),
		cellY:    tpgbdMod(bestJ, ny),
		localX:   bestLX,
		localY:   bestLY,
		hexDist:  hexDist,
		edgeDist: 1.0 - hexDist,
	}
}

func tpgbdPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	x0 := tpgbdMod(int(math.Floor(x)), freqX)
	y0 := tpgbdMod(int(math.Floor(y)), freqY)
	x1 := (x0 + 1) % freqX
	y1 := (y0 + 1) % freqY

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tpgbdHash2D(x0, y0, seed)
	n10 := tpgbdHash2D(x1, y0, seed)
	n01 := tpgbdHash2D(x0, y1, seed)
	n11 := tpgbdHash2D(x1, y1, seed)

	nx0 := tpgbdLerp(n00, n10, sx)
	nx1 := tpgbdLerp(n01, n11, sx)
	return tpgbdLerp(nx0, nx1, sy)
}

func tpgbdPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		sum += amp * tpgbdPeriodicNoise(u, v, fx, fy, seed+int64(i)*7919)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tpgbdHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tpgbdSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var lrSum, tbSum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		lrSum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		tbSum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return 0.5 * (lrSum/float64(h) + tbSum/float64(w))
}

func tpgbdMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpgbdMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tpgbdLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpgbdLerpRGB(a, b tpgbdRGB, t float64) tpgbdRGB {
	return tpgbdRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tpgbdScaleRGB(c tpgbdRGB, s float64) tpgbdRGB {
	return tpgbdRGB{
		r: tpgbdClamp01(c.r * s),
		g: tpgbdClamp01(c.g * s),
		b: tpgbdClamp01(c.b * s),
	}
}

func tpgbdClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpgbdClamp01(v float64) float64 {
	return tpgbdClamp(v, 0, 1)
}

func tpgbdSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpgbdClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tpgbdBell(x, center, width float64) float64 {
	if width <= 0 {
		return 0
	}
	d := (x - center) / width
	if math.Abs(d) >= 1 {
		return 0
	}
	v := 1.0 - d*d
	return v * v
}

func tpgbdToByte(v float64) uint8 {
	v = tpgbdClamp01(v)
	return uint8(math.Round(v * 255.0))
}
