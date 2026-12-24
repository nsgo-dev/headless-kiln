package texv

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
	tvntlDefaultSize   = 512
	tvntlMinSize       = 16
	tvntlMaxSize       = 4096
	tvntlDefaultRepeat = 3
	tvntlMinRepeat     = 1
	tvntlMaxRepeat     = 32
	tvntlDefaultWear   = 0.30
	tvntlMinWear       = 0.0
	tvntlMaxWear       = 1.0
	tvntlDefaultSeed   = int64(42)
)

var tvntlStyles = []string{"hvac", "factory", "scifi"}

var TexventlouverCommand = &clikit.Command{
	Name:    "texventlouver",
	Summary: "Synthesize seamless procedural industrial HVAC, factory storm-shutter, and sci-fi bulkhead exhaust louver PBR textures",
	Define:  tvntlDefine,
}

type tvntlResult struct {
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

type tvntlOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tvntlMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

type tvntlRGB struct {
	r, g, b float64
}

type tvntlPalette struct {
	frame      tvntlRGB
	blade      tvntlRGB
	highlight  tvntlRGB
	shadowGap  tvntlRGB
	dust       tvntlRGB
	rust       tvntlRGB
	bareMetal  tvntlRGB
	soot       tvntlRGB
	amberGlow  tvntlRGB
	cyanGlow   tvntlRGB
	roughFrame float64
	roughBlade float64
	roughGap   float64
}

type tvntlOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tvntlRivetPos struct {
	u, v float64
}

func tvntlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory or file `prefix` for 5-map PBR PNG output (required)")
	fs.StringVar(&style, "style", "hvac", "louver vent architectural `style` ("+strings.Join(tvntlStyles, ", ")+")")
	size := clikit.SizeVar(fs, tvntlDefaultSize, tvntlMinSize, tvntlMaxSize)
	fs.IntVar(&repeat, "repeat", tvntlDefaultRepeat, fmt.Sprintf("periodic louver bay `repeats` per tile (%d..%d)", tvntlMinRepeat, tvntlMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional #RRGGBB hex color `tint` override for frame and louver blades")
	fs.Float64Var(&wear, "wear", tvntlDefaultWear, fmt.Sprintf("dust, rust streaks, paint chipping, soot, and edge-wear `intensity` (%g..%g)", tvntlMinWear, tvntlMaxWear))
	fs.Int64Var(&seed, "seed", tvntlDefaultSeed, "deterministic integer `seed` for metal grain, spangle, rust, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ventlouver takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex ventlouver requires -o <dir-or-prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tvntlIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tvntlStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tvntlMinRepeat || repeat > tvntlMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tvntlMinRepeat, tvntlMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tvntlMinWear || wear > tvntlMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tvntlMinWear, tvntlMaxWear, wear)
		}

		normTint, _, err := tvntlResolvePalette(style, tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tvntlOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   normTint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tvntlSynthesize(opts)
		paths := tvntlResolvePaths(outPrefix)

		if err := tvntlWritePNG(paths.albedo, maps.Albedo); err != nil {
			return err
		}
		if err := tvntlWritePNG(paths.normal, maps.Normal); err != nil {
			return err
		}
		if err := tvntlWritePNG(paths.roughness, maps.Roughness); err != nil {
			return err
		}
		if err := tvntlWritePNG(paths.ao, maps.AO); err != nil {
			return err
		}
		if err := tvntlWritePNG(paths.height, maps.Height); err != nil {
			return err
		}

		doc := tvntlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texventlouver"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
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
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			tintLabel := opts.Tint
			if tintLabel == "" {
				tintLabel = "default"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, tintLabel, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tvntlIsValidStyle(s string) bool {
	for _, v := range tvntlStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tvntlDefaultPalette(style string) tvntlPalette {
	switch style {
	case "factory":
		return tvntlPalette{
			frame:      tvntlRGB{0.28, 0.32, 0.26},
			blade:      tvntlRGB{0.33, 0.37, 0.30},
			highlight:  tvntlRGB{0.50, 0.54, 0.46},
			shadowGap:  tvntlRGB{0.035, 0.04, 0.035},
			dust:       tvntlRGB{0.52, 0.49, 0.43},
			rust:       tvntlRGB{0.44, 0.18, 0.08},
			bareMetal:  tvntlRGB{0.66, 0.68, 0.70},
			soot:       tvntlRGB{0.07, 0.07, 0.065},
			amberGlow:  tvntlRGB{1.0, 0.66, 0.14},
			cyanGlow:   tvntlRGB{0.16, 0.88, 0.98},
			roughFrame: 0.58,
			roughBlade: 0.54,
			roughGap:   0.92,
		}
	case "scifi":
		return tvntlPalette{
			frame:      tvntlRGB{0.16, 0.18, 0.21},
			blade:      tvntlRGB{0.21, 0.23, 0.27},
			highlight:  tvntlRGB{0.46, 0.50, 0.56},
			shadowGap:  tvntlRGB{0.02, 0.024, 0.03},
			dust:       tvntlRGB{0.24, 0.26, 0.29},
			rust:       tvntlRGB{0.28, 0.15, 0.09},
			bareMetal:  tvntlRGB{0.62, 0.66, 0.72},
			soot:       tvntlRGB{0.04, 0.042, 0.046},
			amberGlow:  tvntlRGB{1.0, 0.66, 0.14},
			cyanGlow:   tvntlRGB{0.16, 0.88, 0.98},
			roughFrame: 0.48,
			roughBlade: 0.42,
			roughGap:   0.90,
		}
	default: // hvac
		return tvntlPalette{
			frame:      tvntlRGB{0.58, 0.60, 0.63},
			blade:      tvntlRGB{0.63, 0.66, 0.69},
			highlight:  tvntlRGB{0.84, 0.87, 0.90},
			shadowGap:  tvntlRGB{0.04, 0.045, 0.05},
			dust:       tvntlRGB{0.34, 0.34, 0.32},
			rust:       tvntlRGB{0.38, 0.20, 0.11},
			bareMetal:  tvntlRGB{0.86, 0.88, 0.91},
			soot:       tvntlRGB{0.10, 0.10, 0.11},
			amberGlow:  tvntlRGB{1.0, 0.66, 0.14},
			cyanGlow:   tvntlRGB{0.16, 0.88, 0.98},
			roughFrame: 0.34,
			roughBlade: 0.30,
			roughGap:   0.88,
		}
	}
}

func tvntlResolvePalette(style, rawTint string) (string, tvntlPalette, error) {
	pal := tvntlDefaultPalette(style)
	s := strings.TrimSpace(rawTint)
	if s == "" {
		return "", pal, nil
	}
	rgb, ok := tvntlParseHex(s)
	if !ok {
		return "", tvntlPalette{}, fmt.Errorf("must be #RRGGBB hex color, got %q", rawTint)
	}
	normHex := fmt.Sprintf("#%02x%02x%02x", tvntlToByte(rgb.r), tvntlToByte(rgb.g), tvntlToByte(rgb.b))
	pal.frame = tvntlScaleRGB(rgb, 0.92)
	pal.blade = rgb
	pal.highlight = tvntlLerpRGB(rgb, tvntlRGB{0.96, 0.97, 0.99}, 0.42)
	pal.shadowGap = tvntlLerpRGB(tvntlScaleRGB(rgb, 0.08), tvntlRGB{0.025, 0.028, 0.032}, 0.55)
	return normHex, pal, nil
}

func tvntlParseHex(s string) (tvntlRGB, bool) {
	hex := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "#")
	if len(hex) != 6 {
		return tvntlRGB{}, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tvntlRGB{}, false
	}
	return tvntlRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, true
}

func tvntlResolvePaths(outPrefix string) tvntlOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tvntlOutputPaths{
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
	return tvntlOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tvntlSynthesize(opts tvntlOptions) tvntlMaps {
	nw, nh := opts.Width, opts.Height
	total := nw * nh

	_, pal, err := tvntlResolvePalette(opts.Style, opts.Tint)
	if err != nil {
		pal = tvntlDefaultPalette(opts.Style)
	}

	heights := make([]float64, total)
	albedoBuf := make([]tvntlRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "factory":
		tvntlSynthesizeFactory(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	case "scifi":
		tvntlSynthesizeSciFi(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tvntlSynthesizeHVAC(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	normalImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	roughImg := image.NewGray(image.Rect(0, 0, nw, nh))
	aoImg := image.NewGray(image.Rect(0, 0, nw, nh))
	heightImg := image.NewGray(image.Rect(0, 0, nw, nh))

	normalStrength := 3.8
	switch opts.Style {
	case "factory":
		normalStrength = 4.2
	case "scifi":
		normalStrength = 4.6
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/512.0), 0.90)
	gradScaleY := max(normalStrength*(float64(nh)/512.0), 0.90)

	var sumLuma, sumRough, sumAO, sumHeight float64

	for y := 0; y < nh; y++ {
		ym := (y - 1 + nh) % nh
		yp := (y + 1) % nh
		for x := 0; x < nw; x++ {
			xm := (x - 1 + nw) % nw
			xp := (x + 1) % nw
			idx := y*nw + x

			// Periodic 3x3 Sobel finite differences for strictly seamless tangent-space normals.
			hTL := heights[ym*nw+xm]
			hT := heights[ym*nw+x]
			hTR := heights[ym*nw+xp]
			hL := heights[y*nw+xm]
			hC := heights[idx]
			hR := heights[y*nw+xp]
			hBL := heights[yp*nw+xm]
			hB := heights[yp*nw+x]
			hBR := heights[yp*nw+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tvntlToByte(nx*0.5 + 0.5),
				G: tvntlToByte(ny*0.5 + 0.5),
				B: tvntlToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tvntlClamp01((localMean - hC) * 2.6)
			aoVal := tvntlClamp01(1.0 - cavityBuf[idx]*0.74 - crevice*0.20)
			aoImg.SetGray(x, y, color.Gray{Y: tvntlToByte(aoVal)})
			sumAO += aoVal

			hVal := tvntlClamp01(hC)
			heightImg.SetGray(x, y, color.Gray{Y: tvntlToByte(hVal)})
			sumHeight += hVal

			rVal := tvntlClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tvntlToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tvntlClamp01(c.r)
			gC := tvntlClamp01(c.g)
			bC := tvntlClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tvntlToByte(rC),
				G: tvntlToByte(gC),
				B: tvntlToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tvntlSeamlessEdgeDiff(albedoImg)

	return tvntlMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tvntlSynthesizeHVAC builds a brushed galvanized steel HVAC intake louver bank
// with angled horizontal sheet-metal blades, crisp vertical divider mullions,
// a riveted perimeter frame, and deep dark recessed shadow gaps between blades.
func tvntlSynthesizeHVAC(
	opts tvntlOptions,
	pal tvntlPalette,
	heights []float64,
	albedoBuf []tvntlRGB,
	roughBuf, cavityBuf []float64,
) {
	nw, nh := opts.Width, opts.Height
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)
	rep := float64(opts.Repeat)
	wear := opts.Wear
	seed := opts.Seed

	const (
		frameU     = 0.082
		frameV     = 0.072
		bezelW     = 0.022
		bladeCount = 6.0
		rivetRad   = 0.017
	)

	rivets := []tvntlRivetPos{
		{0.042, 0.036}, {0.958, 0.036},
		{0.042, 0.964}, {0.958, 0.964},
		{0.27, 0.036}, {0.50, 0.036}, {0.73, 0.036},
		{0.27, 0.964}, {0.50, 0.964}, {0.73, 0.964},
		{0.042, 0.28}, {0.042, 0.50}, {0.042, 0.72},
		{0.958, 0.28}, {0.958, 0.50}, {0.958, 0.72},
	}

	brushFreqY := opts.Repeat * 38
	if brushFreqY < 48 {
		brushFreqY = 48
	}
	spangleFreq := opts.Repeat * 10
	if spangleFreq < 18 {
		spangleFreq = 18
	}

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		vScaled := v * rep
		vCell := vScaled - math.Floor(vScaled)
		distV := math.Min(vCell, 1.0-vCell)

		// Fine horizontal sheet-metal brushing along u.
		brushLine := tvntlPeriodicNoise1D(v, brushFreqY, seed^0x1123)

		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			uScaled := u * rep
			uCell := uScaled - math.Floor(uScaled)
			distU := math.Min(uCell, 1.0-uCell)
			idx := y*nw + x

			// Galvanized zinc crystal spangle and subtle directional steel grain.
			spangle := tvntlPeriodicVoronoi(u, v, spangleFreq, spangleFreq, seed^0x3347)
			grain := tvntlPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*20, 3, seed^0x5571)
			microWear := tvntlPeriodicFBM(u, v, opts.Repeat*6, opts.Repeat*6, 3, seed^0x7793)

			// Perimeter frame & vertical divider mullion mask.
			inFrameU := distU < frameU
			inFrameV := distV < frameV
			inFrame := inFrameU || inFrameV

			// Crisp center vertical divider mullion splitting wide intake bays.
			distCenterMullion := math.Abs(uCell - 0.5)
			inCenterMullion := !inFrame && distCenterMullion < 0.024

			var h, cavity, rough float64
			var col tvntlRGB

			if inFrame {
				// Raised stamped sheet-metal perimeter frame with crisp inner bezel drop.
				innerEdge := math.Min(frameU-distU, frameV-distV)
				if !inFrameU {
					innerEdge = frameV - distV
				} else if !inFrameV {
					innerEdge = frameU - distU
				}
				bevel := tvntlSmoothstep(0.0, bezelW, innerEdge)
				h = 0.83 + 0.08*bevel

				// Subtle miter/butt seam right along the periodic tile centerline (distU==0 or distV==0).
				seamDist := math.Min(distU, distV)
				seamGroove := 1.0 - tvntlSmoothstep(0.0, 0.009, seamDist)
				h -= seamGroove * 0.05

				// Domed sheet-metal rivets along the perimeter frame.
				rivetH, rivetRing := tvntlEvalRivets(uCell, vCell, rivets, rivetRad)
				h = math.Max(h, 0.90+rivetH*0.09)

				cavity = seamGroove*0.35 + (1.0-bevel)*0.22 + rivetRing*0.38
				col = tvntlScaleRGB(pal.frame, 0.89+0.13*spangle+0.07*(grain-0.5)+0.04*(brushLine-0.5))

				// Highlight on frame inner bezel lip and rivet crowns.
				lipMask := tvntlSmoothstep(0.0, 0.012, innerEdge) * (1.0 - tvntlSmoothstep(0.012, bezelW+0.008, innerEdge))
				col = tvntlLerpRGB(col, pal.highlight, tvntlClamp01(lipMask*(0.30+0.35*wear)+rivetH*0.42))
				// Dust settling along frame seams and rivet collars.
				dustAmt := tvntlClamp01((seamGroove*0.65 + rivetRing*0.75 + (1.0-bevel)*0.40) * (0.25 + 0.65*wear) * (0.65 + 0.70*microWear))
				col = tvntlLerpRGB(col, pal.dust, dustAmt*0.58)

				rough = pal.roughFrame + (spangle-0.5)*0.12 + (brushLine-0.5)*0.04 - rivetH*0.08 + dustAmt*0.34
			} else if inCenterMullion {
				// Crisp vertical divider mullion supporting the horizontal louver blades.
				mEdge := 1.0 - distCenterMullion/0.024
				bevel := tvntlSmoothstep(0.0, 0.35, mEdge)
				h = 0.78 + 0.09*bevel
				cavity = (1.0 - bevel) * 0.28
				col = tvntlScaleRGB(pal.frame, 0.90+0.12*spangle+0.06*(grain-0.5))
				col = tvntlLerpRGB(col, pal.highlight, (1.0-mEdge)*0.25*(0.4+0.6*wear))
				rough = pal.roughFrame + (spangle-0.5)*0.10 + (1.0-bevel)*0.12
			} else {
				// Interior louver bay: angled horizontal sheet-metal blades separated by deep dark shadow gaps.
				innerV := (vCell - frameV) / (1.0 - 2.0*frameV)
				bPos := innerV * bladeCount
				bFrac := bPos - math.Floor(bPos)

				// Distance from the nearest frame/mullion wall for bay-edge contact AO.
				bayWallDist := math.Min(distU-frameU, math.Min(distV-frameV, distCenterMullion-0.024))
				wallAO := 1.0 - tvntlSmoothstep(0.0, 0.055, bayWallDist)

				// Blade cross-section along bFrac in [0, 1):
				// [0.00, 0.24): deep recessed shadow intake gap between blades.
				// [0.24, 0.86): angled downward-sloping galvanized sheet-metal blade ramp.
				// [0.86, 0.95): crisp rolled drip-edge lip at highest protrusion.
				// [0.95, 1.00): sharp vertical drop-off into the next shadow gap.
				const gapEnd = 0.24
				const lipStart = 0.86
				const lipEnd = 0.95

				if bFrac < gapEnd {
					// Deep dark recessed intake shadow gap.
					gapT := bFrac / gapEnd
					h = 0.05 + 0.06*tvntlSmoothstep(0.55, 1.0, gapT)
					cavity = 0.92 + 0.06*(1.0-gapT)
					col = tvntlLerpRGB(pal.shadowGap, tvntlScaleRGB(pal.blade, 0.14), gapT*0.35)
					rough = pal.roughGap
				} else if bFrac < lipStart {
					// Angled sheet-metal louver blade face sloping outward downward.
					rampT := (bFrac - gapEnd) / (lipStart - gapEnd)
					h = 0.24 + 0.54*math.Pow(rampT, 0.86)
					// Slight darkening near the recessed upper root of the blade.
					rootShadow := 1.0 - tvntlSmoothstep(0.0, 0.34, rampT)
					cavity = rootShadow*0.58 + wallAO*0.36

					shade := 0.72 + 0.30*rampT
					col = tvntlScaleRGB(pal.blade, shade*(0.88+0.14*spangle+0.06*(brushLine-0.5)+0.05*(grain-0.5)))
					col = tvntlLerpRGB(col, pal.shadowGap, rootShadow*0.38)

					// Dust settling in the recessed upper blade trough.
					dustAmt := tvntlClamp01(rootShadow * (0.25 + 0.75*wear) * (0.60 + 0.75*microWear))
					col = tvntlLerpRGB(col, pal.dust, dustAmt*0.52)

					rough = pal.roughBlade + (spangle-0.5)*0.11 + (brushLine-0.5)*0.04 + rootShadow*0.18 + dustAmt*0.32
				} else if bFrac < lipEnd {
					// Protruding rolled drip-edge of the galvanized blade.
					lipT := (bFrac - lipStart) / (lipEnd - lipStart)
					arch := math.Sin(lipT * math.Pi)
					h = 0.78 + 0.045*arch
					cavity = wallAO * 0.25

					col = tvntlScaleRGB(pal.blade, 1.02+0.08*spangle)
					edgeShine := tvntlClamp01(arch*(0.35+0.45*wear) + (1.0-microWear)*0.15*wear)
					col = tvntlLerpRGB(col, pal.highlight, edgeShine)
					rough = pal.roughBlade - 0.08*arch - 0.06*wear + (spangle-0.5)*0.08
				} else {
					// Steep underside drop from drip-edge into the shadow slot below.
					dropT := (bFrac - lipEnd) / (1.0 - lipEnd)
					h = tvntlLerp(0.76, 0.07, tvntlSmoothstep(0.0, 1.0, dropT))
					cavity = tvntlLerp(0.32, 0.94, dropT)
					col = tvntlLerpRGB(tvntlScaleRGB(pal.blade, 0.45), pal.shadowGap, tvntlSmoothstep(0.0, 0.85, dropT))
					rough = tvntlLerp(pal.roughBlade+0.15, pal.roughGap, dropT)
				}
			}

			// Fine micro-scratches on exposed galvanized surfaces scaled by wear.
			if h > 0.40 && wear > 0.0 {
				scratchN := tvntlPeriodicFBM(u, v, opts.Repeat*14, opts.Repeat*4, 2, seed^0x9e37)
				scratch := tvntlSmoothstep(0.79, 0.94, scratchN) * wear
				h -= scratch * 0.015
				col = tvntlLerpRGB(col, pal.bareMetal, scratch*0.45)
				rough -= scratch * 0.10
			}

			heights[idx] = tvntlClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = tvntlClamp(rough, 0.10, 0.96)
			cavityBuf[idx] = tvntlClamp01(cavity)
		}
	}
}

// tvntlSynthesizeFactory builds weathered painted industrial olive/grey exterior
// storm-shutter louvers with dust accumulation along blade ledges, subtle rust
// streaks dripping below rivets, and chipped paint edges revealing bare metal.
func tvntlSynthesizeFactory(
	opts tvntlOptions,
	pal tvntlPalette,
	heights []float64,
	albedoBuf []tvntlRGB,
	roughBuf, cavityBuf []float64,
) {
	nw, nh := opts.Width, opts.Height
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)
	rep := float64(opts.Repeat)
	wear := opts.Wear
	seed := opts.Seed

	const (
		frameU     = 0.105
		frameV     = 0.090
		bezelW     = 0.026
		bladeCount = 5.0
		rivetRad   = 0.021
	)

	rivets := []tvntlRivetPos{
		{0.052, 0.045}, {0.948, 0.045},
		{0.052, 0.955}, {0.948, 0.955},
		{0.30, 0.045}, {0.50, 0.045}, {0.70, 0.045},
		{0.30, 0.955}, {0.50, 0.955}, {0.70, 0.955},
		{0.052, 0.30}, {0.052, 0.50}, {0.052, 0.70},
		{0.948, 0.30}, {0.948, 0.50}, {0.948, 0.70},
	}

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		vScaled := v * rep
		vCell := vScaled - math.Floor(vScaled)
		distV := math.Min(vCell, 1.0-vCell)

		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			uScaled := u * rep
			uCell := uScaled - math.Floor(uScaled)
			distU := math.Min(uCell, 1.0-uCell)
			idx := y*nw + x

			// Industrial painted enamel orange-peel, weathering blotches, and vertical streak noise.
			paintPeel := tvntlPeriodicFBM(u, v, opts.Repeat*14, opts.Repeat*14, 3, seed^0x2311)
			weatherMap := tvntlPeriodicFBM(u, v, opts.Repeat*3, opts.Repeat*3, 4, seed^0x4129)
			chipNoise := tvntlPeriodicFBM(u, v, opts.Repeat*11, opts.Repeat*11, 3, seed^0x6543)
			streakNoise := tvntlPeriodicFBM(u, v, opts.Repeat*16, opts.Repeat*3, 3, seed^0x8765)

			inFrameU := distU < frameU
			inFrameV := distV < frameV
			inFrame := inFrameU || inFrameV

			// Evaluate vertical rust streaks dripping downward (+v) below every rivet.
			rustStreak := tvntlEvalRustStreaks(uCell, vCell, rivets, rivetRad, streakNoise) * (0.20 + 0.80*wear)

			var h, cavity, rough float64
			var edgeChipMask, dustMask float64
			var col tvntlRGB

			if inFrame {
				innerEdge := math.Min(frameU-distU, frameV-distV)
				if !inFrameU {
					innerEdge = frameV - distV
				} else if !inFrameV {
					innerEdge = frameU - distU
				}
				bevel := tvntlSmoothstep(0.0, bezelW, innerEdge)
				h = 0.84 + 0.08*bevel + (paintPeel-0.5)*0.012

				seamDist := math.Min(distU, distV)
				seamGroove := 1.0 - tvntlSmoothstep(0.0, 0.010, seamDist)
				h -= seamGroove * 0.055

				rivetH, rivetRing := tvntlEvalRivets(uCell, vCell, rivets, rivetRad)
				h = math.Max(h, 0.90+rivetH*0.095)

				cavity = seamGroove*0.42 + (1.0-bevel)*0.25 + rivetRing*0.42
				col = tvntlScaleRGB(pal.frame, 0.88+0.18*weatherMap+0.05*(paintPeel-0.5))

				// Chipped paint along the inner stamped frame edge and rivet rims.
				edgeBand := tvntlSmoothstep(0.0, 0.010, innerEdge) * (1.0 - tvntlSmoothstep(0.010, bezelW+0.015, innerEdge))
				edgeChipMask = tvntlClamp01(edgeBand*0.95 + rivetRing*0.70)

				// Dust settles on the upward-facing top ledge of the lower frame sill.
				if vCell > 1.0-frameV && vCell < 1.0-frameV+0.036 && !inFrameU {
					sillT := 1.0 - (vCell-(1.0-frameV))/0.036
					dustMask = tvntlClamp01(sillT * (0.45 + 0.55*weatherMap))
				}
				dustMask = math.Max(dustMask, seamGroove*0.55)

				rough = pal.roughFrame + (paintPeel-0.5)*0.08 + (weatherMap-0.5)*0.10
			} else {
				// Heavy overlapping exterior storm-shutter louver blades.
				innerV := (vCell - frameV) / (1.0 - 2.0*frameV)
				bPos := innerV * bladeCount
				bFrac := bPos - math.Floor(bPos)

				bayWallDist := math.Min(distU-frameU, distV-frameV)
				wallAO := 1.0 - tvntlSmoothstep(0.0, 0.065, bayWallDist)

				const gapEnd = 0.22
				const ledgeEnd = 0.34
				const lipStart = 0.83
				const lipEnd = 0.94

				if bFrac < gapEnd {
					gapT := bFrac / gapEnd
					h = 0.04 + 0.06*tvntlSmoothstep(0.55, 1.0, gapT)
					cavity = 0.94
					col = tvntlLerpRGB(pal.shadowGap, tvntlScaleRGB(pal.blade, 0.12), gapT*0.30)
					rough = pal.roughGap
				} else if bFrac < lipStart {
					rampT := (bFrac - gapEnd) / (lipStart - gapEnd)
					// Slight bowed storm-shutter profile.
					h = 0.22 + 0.58*math.Pow(rampT, 0.82) + (paintPeel-0.5)*0.012
					rootShadow := 1.0 - tvntlSmoothstep(0.0, 0.30, rampT)
					cavity = rootShadow*0.55 + wallAO*0.38

					shade := 0.74 + 0.28*rampT
					col = tvntlScaleRGB(pal.blade, shade*(0.88+0.18*weatherMap+0.05*(paintPeel-0.5)))
					col = tvntlLerpRGB(col, pal.shadowGap, rootShadow*0.35)

					// Dust accumulation along the upper upward-facing blade ledge.
					if bFrac < ledgeEnd+0.18 {
						ledgeT := 1.0 - tvntlSmoothstep(gapEnd, ledgeEnd+0.18, bFrac)
						dustMask = tvntlClamp01(ledgeT * (0.55 + 0.65*weatherMap))
					}

					rough = pal.roughBlade + (paintPeel-0.5)*0.07 + rootShadow*0.16
				} else if bFrac < lipEnd {
					// Thick rolled storm-hood drip lip at bottom of each blade.
					lipT := (bFrac - lipStart) / (lipEnd - lipStart)
					arch := math.Sin(lipT * math.Pi)
					h = 0.80 + 0.055*arch
					cavity = wallAO * 0.26

					col = tvntlScaleRGB(pal.blade, 1.02+0.10*weatherMap)
					col = tvntlLerpRGB(col, pal.highlight, arch*0.24)
					edgeChipMask = tvntlClamp01(0.45 + 0.55*arch)
					rough = pal.roughBlade - 0.05*arch
				} else {
					dropT := (bFrac - lipEnd) / (1.0 - lipEnd)
					h = tvntlLerp(0.79, 0.06, tvntlSmoothstep(0.0, 1.0, dropT))
					cavity = tvntlLerp(0.30, 0.95, dropT)
					col = tvntlLerpRGB(tvntlScaleRGB(pal.blade, 0.40), pal.shadowGap, tvntlSmoothstep(0.0, 0.85, dropT))
					rough = tvntlLerp(pal.roughBlade+0.18, pal.roughGap, dropT)
				}
			}

			// Apply chipped paint edges revealing bare steel/primer underneath.
			if edgeChipMask > 0 && wear > 0 {
				chipThreshold := 0.80 - wear*0.42
				chip := tvntlSmoothstep(chipThreshold, chipThreshold+0.10, chipNoise*edgeChipMask)
				if chip > 0 {
					h -= chip * 0.025
					// Subtle rust halo right around paint chip perimeter.
					chipRust := tvntlSmoothstep(chipThreshold-0.08, chipThreshold+0.02, chipNoise*edgeChipMask) * (1.0 - chip)
					col = tvntlLerpRGB(col, pal.rust, chipRust*0.65*wear)
					col = tvntlLerpRGB(col, pal.bareMetal, chip*0.88)
					rough = tvntlLerp(rough, 0.28, chip*0.82)
					rough = tvntlLerp(rough, 0.82, chipRust*0.50)
				}
			}

			// Apply vertical rust streaks dripping below rivets (on frame and top of blades).
			if rustStreak > 0.01 && h > 0.16 {
				rs := tvntlClamp01(rustStreak)
				col = tvntlLerpRGB(col, pal.rust, rs*0.76)
				rough = tvntlLerp(rough, 0.84, rs*0.68)
				h += rs * 0.006
			}

			// Apply dust accumulation along blade ledges and frame sills.
			if dustMask > 0.01 {
				da := tvntlClamp01(dustMask * (0.28 + 0.72*wear))
				col = tvntlLerpRGB(col, pal.dust, da*0.64)
				rough = tvntlLerp(rough, 0.89, da*0.74)
			}

			heights[idx] = tvntlClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = tvntlClamp(rough, 0.14, 0.97)
			cavityBuf[idx] = tvntlClamp01(cavity)
		}
	}
}

// tvntlSynthesizeSciFi builds heavy matte-gunmetal starship bulkhead exhaust
// louvers with beveled chamfered armored vents, subtle heat-soot darkening
// inside intake slots, and glowing amber/cyan indicator micro-slits.
func tvntlSynthesizeSciFi(
	opts tvntlOptions,
	pal tvntlPalette,
	heights []float64,
	albedoBuf []tvntlRGB,
	roughBuf, cavityBuf []float64,
) {
	nw, nh := opts.Width, opts.Height
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)
	rep := float64(opts.Repeat)
	wear := opts.Wear
	seed := opts.Seed

	const (
		frameU     = 0.115
		frameV     = 0.095
		chamferCut = 0.075
		bevelW     = 0.032
		bladeCount = 4.0
		boltRad    = 0.019
	)

	// Countersunk hex/circular armored bulkhead fasteners in corner gussets.
	bolts := []tvntlRivetPos{
		{0.056, 0.048}, {0.944, 0.048},
		{0.056, 0.952}, {0.944, 0.952},
		{0.50, 0.048}, {0.50, 0.952},
	}

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		vScaled := v * rep
		vCell := vScaled - math.Floor(vScaled)
		bayY := int(math.Floor(vScaled))
		distV := math.Min(vCell, 1.0-vCell)

		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			uScaled := u * rep
			uCell := uScaled - math.Floor(uScaled)
			bayX := int(math.Floor(uScaled))
			distU := math.Min(uCell, 1.0-uCell)
			idx := y*nw + x

			// Fine bead-blasted matte alloy micro-grain and exhaust heat-soot plume noise.
			bead := tvntlPeriodicFBM(u, v, opts.Repeat*18, opts.Repeat*18, 3, seed^0x3141)
			panelTone := tvntlPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seed^0x2718)
			sootNoise := tvntlPeriodicFBM(u, v, opts.Repeat*6, opts.Repeat*10, 3, seed^0x5772)
			edgeWearN := tvntlPeriodicFBM(u, v, opts.Repeat*10, opts.Repeat*10, 3, seed^0x1618)

			// Signed distance to the chamfered octagonal bulkhead aperture.
			// Positive inside the frame armor, negative inside the recessed vent bay.
			duOpen := (uCell - 0.5)
			dvOpen := (vCell - 0.5)
			halfW := 0.5 - frameU
			halfH := 0.5 - frameV
			ax := math.Abs(duOpen) - halfW
			ay := math.Abs(dvOpen) - halfH
			boxSDF := math.Max(ax, ay)
			diagSDF := (math.Abs(duOpen) + math.Abs(dvOpen)) - (halfW + halfH - chamferCut)
			apertureSDF := math.Max(boxSDF, diagSDF) // < 0 inside opening, >= 0 on armored frame

			var h, cavity, rough float64
			var col tvntlRGB

			if apertureSDF >= 0 {
				// Heavy matte-gunmetal armored bulkhead surround with crisp 45-deg beveled aperture lip.
				bevelT := tvntlSmoothstep(0.0, bevelW, apertureSDF)
				h = 0.72 + 0.22*bevelT + (bead-0.5)*0.012

				// Machined hull panel seam grooves along periodic tile boundaries.
				seamDist := math.Min(distU, distV)
				seamGroove := 1.0 - tvntlSmoothstep(0.0, 0.011, seamDist)
				h -= seamGroove * 0.075

				// Countersunk recessed armor bolts in gussets.
				boltDepth, boltCap := tvntlEvalRecessedBolts(uCell, vCell, bolts, boltRad)
				h = h - boltDepth*0.11 + boltCap*0.045

				cavity = seamGroove*0.48 + (1.0-bevelT)*0.30 + boltDepth*0.45

				col = tvntlScaleRGB(pal.frame, 0.90+0.14*panelTone+0.06*(bead-0.5))
				// Metallic chamfer edge-wear highlight along the armored aperture bevel.
				bevelRim := tvntlSmoothstep(0.002, 0.014, apertureSDF) * (1.0 - tvntlSmoothstep(0.014, bevelW+0.010, apertureSDF))
				wearAmt := tvntlClamp01(bevelRim * (0.25 + 0.75*wear) * (0.55 + 0.85*edgeWearN))
				col = tvntlLerpRGB(col, pal.bareMetal, wearAmt*0.62)
				col = tvntlLerpRGB(col, pal.shadowGap, seamGroove*0.45)

				rough = pal.roughFrame + (bead-0.5)*0.09 + seamGroove*0.22
				rough = tvntlLerp(rough, 0.22, wearAmt*0.72)

				// Glowing amber/cyan indicator micro-slits recessed into the left and right bulkhead rails.
				slitCore, slitHalo, slitBezel, isCyan := tvntlEvalSciFiSlits(uCell, vCell, bayX, bayY, opts.Repeat, seed)
				if slitBezel > 0 || slitHalo > 0 || slitCore > 0 {
					glowCol := pal.amberGlow
					if isCyan {
						glowCol = pal.cyanGlow
					}
					h -= slitBezel * 0.09
					col = tvntlLerpRGB(col, pal.shadowGap, slitBezel*0.65)
					col = tvntlLerpRGB(col, glowCol, tvntlClamp01(slitHalo*0.42+slitCore*0.98))
					rough = tvntlLerp(rough, 0.12, tvntlClamp01(slitCore*0.92+slitHalo*0.35))
					cavity = tvntlLerp(cavity, 0.02, tvntlClamp01(slitCore*0.95+slitHalo*0.45))
				}
			} else {
				// Recessed beveled armored exhaust louver blades inside the chamfered aperture.
				innerV := (vCell - frameV) / (1.0 - 2.0*frameV)
				bPos := innerV * bladeCount
				bFrac := bPos - math.Floor(bPos)

				// Wall occlusion near the chamfered bulkhead frame perimeter.
				wallAO := 1.0 - tvntlSmoothstep(0.0, 0.065, -apertureSDF)

				// Thick chamfered armored blade profile:
				// [0.00, 0.28): deep dark exhaust intake slot with heat-soot scorching.
				// [0.28, 0.42): upper armored bevel chamfer rising sharply.
				// [0.42, 0.80): flat matte-gunmetal armored exhaust vane face.
				// [0.80, 0.92): crisp lower bevel chamfer dropping toward slot.
				// [0.92, 1.00): steep recessed drop into next exhaust slot.
				const (
					slotEnd     = 0.28
					topChamfEnd = 0.42
					faceEnd     = 0.80
					botChamfEnd = 0.92
				)

				var sootMask, chamferWear float64

				if bFrac < slotEnd {
					slotT := bFrac / slotEnd
					h = 0.03 + 0.05*tvntlSmoothstep(0.60, 1.0, slotT)
					cavity = 0.95
					col = pal.shadowGap
					sootMask = 0.90
					rough = pal.roughGap
				} else if bFrac < topChamfEnd {
					// Upper armored bevel chamfer rising from intake slot.
					t := (bFrac - slotEnd) / (topChamfEnd - slotEnd)
					h = tvntlLerp(0.10, 0.78, tvntlSmoothstep(0.0, 1.0, t))
					cavity = tvntlLerp(0.84, 0.18, t) + wallAO*0.30
					col = tvntlScaleRGB(pal.blade, 0.68+0.30*t)
					sootMask = (1.0 - t) * 0.85
					chamferWear = tvntlSmoothstep(0.55, 1.0, t) * 0.70
					rough = tvntlLerp(pal.roughGap-0.10, pal.roughBlade, t)
				} else if bFrac < faceEnd {
					// Flat heavy armored gunmetal exhaust vane face.
					t := (bFrac - topChamfEnd) / (faceEnd - topChamfEnd)
					h = 0.78 + 0.05*t + (bead-0.5)*0.014
					// Subtle center panel rib groove along each armored blade.
					ribDist := math.Abs(t - 0.5)
					rib := 1.0 - tvntlSmoothstep(0.0, 0.08, ribDist)
					h -= rib * 0.025
					cavity = wallAO*0.34 + rib*0.22
					col = tvntlScaleRGB(pal.blade, (0.94+0.12*t)*(0.90+0.14*panelTone+0.06*(bead-0.5)))
					// Subtle heat-soot feathering onto the upper and lower edges of the armor face.
					sootMask = (1.0-tvntlSmoothstep(0.0, 0.35, t))*0.35 + tvntlSmoothstep(0.75, 1.0, t)*0.22
					rough = pal.roughBlade + (bead-0.5)*0.08 + rib*0.14
				} else if bFrac < botChamfEnd {
					// Crisp lower beveled exhaust lip catching metallic edge wear.
					t := (bFrac - faceEnd) / (botChamfEnd - faceEnd)
					h = tvntlLerp(0.83, 0.44, tvntlSmoothstep(0.0, 1.0, t))
					cavity = tvntlLerp(0.18, 0.62, t) + wallAO*0.26
					col = tvntlScaleRGB(pal.blade, 0.98-0.38*t)
					chamferWear = (1.0 - t) * 0.95
					sootMask = t * 0.55
					rough = tvntlLerp(pal.roughBlade, pal.roughBlade+0.24, t)
				} else {
					t := (bFrac - botChamfEnd) / (1.0 - botChamfEnd)
					h = tvntlLerp(0.44, 0.04, tvntlSmoothstep(0.0, 1.0, t))
					cavity = tvntlLerp(0.62, 0.95, t)
					col = tvntlLerpRGB(tvntlScaleRGB(pal.blade, 0.36), pal.shadowGap, tvntlSmoothstep(0.0, 0.85, t))
					sootMask = 0.85
					rough = tvntlLerp(pal.roughBlade+0.24, pal.roughGap, t)
				}

				// Apply metallic chamfer edge wear along armored blade edges.
				if chamferWear > 0 && wear > 0 {
					wAmt := tvntlClamp01(chamferWear * wear * (0.55 + 0.80*edgeWearN))
					col = tvntlLerpRGB(col, pal.bareMetal, wAmt*0.58)
					rough = tvntlLerp(rough, 0.22, wAmt*0.65)
				}

				// Apply subtle carbon exhaust heat-soot darkening around and inside intake slots.
				if sootMask > 0.01 {
					sootAmt := tvntlClamp01(sootMask * (0.35 + 0.65*wear) * (0.55 + 0.80*sootNoise))
					col = tvntlLerpRGB(col, pal.soot, sootAmt*0.72)
					rough = tvntlLerp(rough, 0.88, sootAmt*0.55)
				}
			}

			heights[idx] = tvntlClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = tvntlClamp(rough, 0.10, 0.97)
			cavityBuf[idx] = tvntlClamp01(cavity)
		}
	}
}

func tvntlEvalRivets(uCell, vCell float64, rivets []tvntlRivetPos, radius float64) (domeH, ringAO float64) {
	for _, rv := range rivets {
		du := tvntlWrapDist(uCell, rv.u)
		dv := tvntlWrapDist(vCell, rv.v)
		d := math.Hypot(du, dv)
		if d < radius {
			t := d / radius
			h := math.Sqrt(math.Max(0, 1.0-t*t))
			if h > domeH {
				domeH = h
			}
		}
		if d >= radius*0.85 && d < radius*1.85 {
			r := 1.0 - math.Abs(d-radius*1.20)/(radius*0.65)
			if r > ringAO {
				ringAO = tvntlClamp01(r)
			}
		}
	}
	return domeH, ringAO
}

func tvntlEvalRecessedBolts(uCell, vCell float64, bolts []tvntlRivetPos, radius float64) (socketDepth, capH float64) {
	for _, b := range bolts {
		du := tvntlWrapDist(uCell, b.u)
		dv := tvntlWrapDist(vCell, b.v)
		d := math.Hypot(du, dv)
		if d < radius*1.35 {
			sock := 1.0 - tvntlSmoothstep(radius*0.85, radius*1.35, d)
			if sock > socketDepth {
				socketDepth = sock
			}
		}
		if d < radius*0.72 {
			capV := 1.0 - tvntlSmoothstep(radius*0.48, radius*0.72, d)
			if capV > capH {
				capH = capV
			}
		}
	}
	return socketDepth, capH
}

func tvntlEvalRustStreaks(uCell, vCell float64, rivets []tvntlRivetPos, radius, noise float64) float64 {
	var best float64
	for _, rv := range rivets {
		// Vertical distance downward (+v) below the rivet, wrapped periodically.
		dv := vCell - rv.v
		if dv < 0 {
			dv += 1.0
		}
		// Only trail downward a realistic distance below the rivet head.
		if dv < radius*0.4 || dv > 0.22 {
			continue
		}
		du := tvntlWrapDist(uCell, rv.u)
		// Slight organic horizontal taper and wander with streak noise.
		halfW := radius * (0.95 - 0.55*(dv/0.22)) * (0.75 + 0.55*noise)
		if du > halfW*1.6 {
			continue
		}
		lat := 1.0 - tvntlSmoothstep(0.0, halfW*1.4, du)
		vert := tvntlSmoothstep(radius*0.4, radius*1.2, dv) * math.Exp(-dv*11.5)
		val := lat * vert * (0.55 + 0.75*noise)
		if val > best {
			best = val
		}
	}
	return tvntlClamp01(best)
}

func tvntlEvalSciFiSlits(uCell, vCell float64, bayX, bayY, rep int, seed int64) (core, halo, bezel float64, isCyan bool) {
	// Two compact recessed telemetry micro-slits mounted on the vertical bulkhead rails.
	type slitDef struct {
		cx, cy float64
		hw, hh float64
		idx    int
	}
	slits := []slitDef{
		{cx: 0.056, cy: 0.34, hw: 0.012, hh: 0.042, idx: 0},
		{cx: 0.056, cy: 0.45, hw: 0.012, hh: 0.022, idx: 1},
		{cx: 0.944, cy: 0.55, hw: 0.012, hh: 0.022, idx: 2},
		{cx: 0.944, cy: 0.66, hw: 0.012, hh: 0.042, idx: 3},
	}

	px := ((bayX % rep) + rep) % rep
	py := ((bayY % rep) + rep) % rep

	for _, sl := range slits {
		dx := math.Abs(uCell - sl.cx)
		dy := math.Abs(vCell - sl.cy)
		// Box SDF to the micro-slit.
		qX := dx - sl.hw
		qY := dy - sl.hh
		d := math.Hypot(math.Max(qX, 0), math.Max(qY, 0)) + math.Min(math.Max(qX, qY), 0)
		if d > 0.030 {
			continue
		}
		c := 1.0 - tvntlSmoothstep(-0.004, 0.004, d)
		hl := 1.0 - tvntlSmoothstep(0.0, 0.026, math.Max(d, 0))
		bz := tvntlSmoothstep(-0.002, 0.003, d) * (1.0 - tvntlSmoothstep(0.008, 0.016, d))

		if c > core || hl > halo || bz > bezel {
			if c > core {
				core = c
			}
			if hl > halo {
				halo = hl
			}
			if bz > bezel {
				bezel = bz
			}
			// Deterministic mix of amber and cyan telemetry slits across bays.
			h := tvntlHash2D(px*7+sl.idx, py*13+sl.idx, seed^0xa5a5)
			isCyan = h > 0.48
		}
	}
	return core, halo, bezel, isCyan
}

func tvntlWrapDist(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 0.5 {
		d = 1.0 - d
	}
	return d
}

func tvntlSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tvntlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tvntlQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tvntlHashU64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tvntlHash2D(ix, iy int, seed int64) float64 {
	h := tvntlHashU64(uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed))
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tvntlPeriodicNoise1D(u float64, period int, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	fx := u * float64(period)
	ix := int(math.Floor(fx))
	tx := tvntlQuintic(fx - math.Floor(fx))
	i0 := ((ix % period) + period) % period
	i1 := (i0 + 1) % period
	v0 := tvntlHash2D(i0, 0, seed)
	v1 := tvntlHash2D(i1, 0, seed)
	return tvntlLerp(v0, v1, tx)
}

func tvntlPeriodicNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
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
	tx := tvntlQuintic(fx - math.Floor(fx))
	ty := tvntlQuintic(fy - math.Floor(fy))

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	n00 := tvntlHash2D(x0, y0, seed)
	n10 := tvntlHash2D(x1, y0, seed)
	n01 := tvntlHash2D(x0, y1, seed)
	n11 := tvntlHash2D(x1, y1, seed)

	nx0 := tvntlLerp(n00, n10, tx)
	nx1 := tvntlLerp(n01, n11, tx)
	return tvntlLerp(nx0, nx1, ty)
}

func tvntlPeriodicFBM(u, v float64, baseX, baseY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px := baseX
	py := baseY
	for i := 0; i < octaves; i++ {
		sum += amp * tvntlPeriodicNoise2D(u, v, px, py, seed+int64(i)*1013)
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

// tvntlPeriodicVoronoi returns a deterministic periodic cell ID value in [0, 1)
// used to simulate galvanized zinc crystal spangle facets.
func tvntlPeriodicVoronoi(u, v float64, periodX, periodY int, seed int64) float64 {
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

	bestDist := 1e9
	bestVal := 0.5
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			cy := iy + oy
			wx := ((cx % periodX) + periodX) % periodX
			wy := ((cy % periodY) + periodY) % periodY
			px := float64(cx) + tvntlHash2D(wx, wy, seed^0x1337)
			py := float64(cy) + tvntlHash2D(wx, wy, seed^0x7331)
			dx := fx - px
			dy := fy - py
			d2 := dx*dx + dy*dy
			if d2 < bestDist {
				bestDist = d2
				bestVal = tvntlHash2D(wx, wy, seed^0x4242)
			}
		}
	}
	return bestVal
}

func tvntlLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tvntlLerpRGB(a, b tvntlRGB, t float64) tvntlRGB {
	return tvntlRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tvntlScaleRGB(c tvntlRGB, s float64) tvntlRGB {
	return tvntlRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tvntlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tvntlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tvntlToByte(v float64) uint8 {
	v = tvntlClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tvntlSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func tvntlGraySeamlessEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.GrayAt(0, y).Y
		cR := img.GrayAt(w-1, y).Y
		sum += math.Abs(float64(cL)-float64(cR)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.GrayAt(x, 0).Y
		cB := img.GrayAt(x, h-1).Y
		sum += math.Abs(float64(cT)-float64(cB)) / 255.0
		count++
	}
	return sum / float64(count)
}

func tvntlWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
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
