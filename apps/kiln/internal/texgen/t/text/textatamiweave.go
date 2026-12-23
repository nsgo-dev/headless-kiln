package text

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
	tttmwDefaultSize   = 512
	tttmwMinSize       = 16
	tttmwMaxSize       = 4096
	tttmwDefaultRepeat = 2
	tttmwMinRepeat     = 1
	tttmwMaxRepeat     = 16
	tttmwDefaultWear   = 0.2
	tttmwMinWear       = 0.0
	tttmwMaxWear       = 1.0
	tttmwDefaultSeed   = int64(42)
	tttmwDefaultStyle  = tttmwStyleFresh
)

type tttmwStyle string

const (
	tttmwStyleFresh  tttmwStyle = "fresh"
	tttmwStyleAged   tttmwStyle = "aged"
	tttmwStyleRyukyu tttmwStyle = "ryukyu"
)

var TextatamiweaveCommand = &clikit.Command{
	Name:    "textatamiweave",
	Summary: "Synthesize seamless procedural Japanese woven igusa rush tatami flooring PBR textures (fresh, aged, ryukyu)",
	Define:  tttmwDefine,
}

type tttmwRGB struct {
	r, g, b float64
}

type tttmwOptions struct {
	Size    int
	Style   tttmwStyle
	Repeat  int
	HasTint bool
	TintRGB tttmwRGB
	TintHex string
	Wear    float64
	Seed    int64
}

type tttmwSample struct {
	albedo    tttmwRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tttmwMaps struct {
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

type tttmwResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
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

func tttmwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", string(tttmwDefaultStyle), "tatami flooring `style` (fresh, aged, ryukyu)")
	fs.IntVar(&size, "size", tttmwDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tttmwMinSize, tttmwMaxSize))
	fs.IntVar(&repeat, "repeat", tttmwDefaultRepeat, fmt.Sprintf("tatami pattern `repeats` per tile (%d..%d)", tttmwMinRepeat, tttmwMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional hex color `override` (#RRGGBB) blended into the rush albedo")
	fs.Float64Var(&wear, "wear", tttmwDefaultWear, fmt.Sprintf("fiber fray, edge wear, and foot-traffic sheen `wear` intensity (%g..%g)", tttmwMinWear, tttmwMaxWear))
	fs.Int64Var(&seed, "seed", tttmwDefaultSeed, "deterministic integer `seed` for stalk, weave, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex tatamiweave takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex tatamiweave requires -o <directory>")
		}

		style, err := tttmwParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if size < tttmwMinSize || size > tttmwMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tttmwMinSize, tttmwMaxSize, size)
		}
		if repeat < tttmwMinRepeat || repeat > tttmwMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tttmwMinRepeat, tttmwMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tttmwMinWear || wear > tttmwMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tttmwMinWear, tttmwMaxWear, wear)
		}

		var hasTint bool
		var tintRGB tttmwRGB
		var tintHex string
		if strings.TrimSpace(tintStr) != "" {
			parsedRGB, normHex, err := tttmwParseHexColor(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsedRGB
			tintHex = normHex
		}

		opts := tttmwOptions{
			Size:    size,
			Style:   style,
			Repeat:  repeat,
			HasTint: hasTint,
			TintRGB: tintRGB,
			TintHex: tintHex,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tttmwSynthesize(opts)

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
			{albedoPath, maps.albedo},
			{normalPath, maps.normal},
			{roughPath, maps.roughness},
			{aoPath, maps.ao},
			{heightPath, maps.height},
		}
		for _, item := range toWrite {
			if err := tttmwWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tttmwResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "textatamiweave"},
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Size:             opts.Size,
			Style:            string(opts.Style),
			Repeat:           opts.Repeat,
			Tint:             opts.TintHex,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.meanLuminance,
			MeanRoughness:    maps.meanRoughness,
			MeanAO:           maps.meanAO,
			MeanHeight:       maps.meanHeight,
			SeamlessEdgeDiff: maps.seamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f)\n",
				outDir, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tttmwParseStyle(s string) (tttmwStyle, error) {
	switch tttmwStyle(strings.ToLower(strings.TrimSpace(s))) {
	case tttmwStyleFresh:
		return tttmwStyleFresh, nil
	case tttmwStyleAged:
		return tttmwStyleAged, nil
	case tttmwStyleRyukyu:
		return tttmwStyleRyukyu, nil
	default:
		return "", fmt.Errorf("unknown style %q (want fresh, aged, or ryukyu)", s)
	}
}

func tttmwParseHexColor(s string) (tttmwRGB, string, error) {
	clean := strings.TrimSpace(s)
	clean = strings.TrimPrefix(clean, "#")
	if len(clean) != 6 {
		return tttmwRGB{}, "", fmt.Errorf("expected 6-digit hex color like #aabbcc, got %q", s)
	}
	v, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return tttmwRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tttmwRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func tttmwWritePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode png %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tttmwSynthesize(opts tttmwOptions) tttmwMaps {
	size := opts.Size
	n := size * size

	albedos := make([]tttmwRGB, n)
	heights := make([]float64, n)
	roughs := make([]float64, n)
	creviceAOs := make([]float64, n)

	invSize := 1.0 / float64(size)
	for y := 0; y < size; y++ {
		v := float64(y) * invSize
		row := y * size
		for x := 0; x < size; x++ {
			u := float64(x) * invSize
			s := tttmwEvalSample(u, v, opts)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = tttmwClamp01(s.height)
			roughs[idx] = tttmwClamp01(s.roughness)
			creviceAOs[idx] = tttmwClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, size, size)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Resolution-compensated gradient scale for consistent tangent-space normal relief.
	gradScale := 2.8 * float64(size) * 0.015
	if gradScale < 1.8 {
		gradScale = 1.8
	}

	aoRad := max(1, size/64)
	aoOffsets := [8][2]int{
		{aoRad, 0}, {-aoRad, 0}, {0, aoRad}, {0, -aoRad},
		{aoRad, aoRad}, {-aoRad, aoRad}, {aoRad, -aoRad}, {-aoRad, -aoRad},
	}

	var sumLum, sumRough, sumAO, sumH float64

	for y := 0; y < size; y++ {
		ym1 := (y - 1 + size) % size
		yp1 := (y + 1) % size
		row := y * size
		for x := 0; x < size; x++ {
			xm1 := (x - 1 + size) % size
			xp1 := (x + 1) % size
			idx := row + x

			c := albedos[idx]
			r8 := tttmwToByte(tttmwClamp01(c.r))
			g8 := tttmwToByte(tttmwClamp01(c.g))
			b8 := tttmwToByte(tttmwClamp01(c.b))
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			sumLum += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b

			hv := heights[idx]
			rv := roughs[idx]
			sumH += hv
			sumRough += rv

			hb := tttmwToByte(hv)
			rb := tttmwToByte(rv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			// Toroidal Sobel normal map (OpenGL +Y up, +Z out).
			hTL := heights[ym1*size+xm1]
			hT := heights[ym1*size+x]
			hTR := heights[ym1*size+xp1]
			hL := heights[row+xm1]
			hR := heights[row+xp1]
			hBL := heights[yp1*size+xm1]
			hB := heights[yp1*size+x]
			hBR := heights[yp1*size+xp1]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			nx := -dx * gradScale
			ny := dy * gradScale
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tttmwToByte(nx*0.5 + 0.5),
				G: tttmwToByte(ny*0.5 + 0.5),
				B: tttmwToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine analytical seam/weave crevice AO with toroidal height-horizon occlusion.
			occ := 0.0
			for _, off := range aoOffsets {
				ox := (x + off[0] + size) % size
				oy := (y + off[1] + size) % size
				diff := heights[oy*size+ox] - hv
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := tttmwClamp01(1.0 - (occ/8.0)*2.4)
			ao := tttmwClamp01(creviceAOs[idx]*0.72 + horizonAO*0.28)
			sumAO += ao
			aob := tttmwToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aob, G: aob, B: aob, A: 255})
		}
	}

	invN := 1.0 / float64(n)
	return tttmwMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLum * invN,
		meanRoughness:    sumRough * invN,
		meanAO:           sumAO * invN,
		meanHeight:       sumH * invN,
		seamlessEdgeDiff: tttmwComputeSeamMAE(albedos, size),
	}
}

func tttmwEvalSample(u, v float64, opts tttmwOptions) tttmwSample {
	switch opts.Style {
	case tttmwStyleAged:
		return tttmwEvalTraditional(u, v, opts, true)
	case tttmwStyleRyukyu:
		return tttmwEvalRyukyu(u, v, opts)
	default:
		return tttmwEvalTraditional(u, v, opts, false)
	}
}

// tttmwTraditionalMat maps periodic (u,v) in [0,1)^2 onto a 4x4 sub-cell basketweave
// of 2:1 rectangular tatami mats (8 mats per repeat: 4 horizontal, 4 vertical).
// Returns local along in [0, 2), across in [0, 1), isHorizontal, and periodic matID.
func tttmwTraditionalMat(u, v float64, repeat int) (along, across float64, isHoriz bool, matID uint64) {
	gridN := 4 * repeat
	gx := u * float64(gridN)
	gy := v * float64(gridN)

	ix, fx := tttmwFloorFrac(gx)
	iy, fy := tttmwFloorFrac(gy)

	wx := tttmwWrapInt(ix, gridN)
	wy := tttmwWrapInt(iy, gridN)

	// 2x2 block index determines alternating horizontal/vertical 2:1 mat pairs.
	bx := wx >> 1
	by := wy >> 1
	sx := wx & 1
	sy := wy & 1

	isHoriz = ((bx + by) & 1) == 0
	if isHoriz {
		// Horizontal 2x1 mat spanning sx in {0,1} at row wy.
		along = float64(sx) + fx
		across = fy
		matID = uint64(wy*gridN + bx*2)
	} else {
		// Vertical 1x2 mat spanning sy in {0,1} at column wx.
		along = float64(sy) + fy
		across = fx
		matID = uint64((by*2)*gridN+wx) + uint64(gridN*gridN)
	}
	return along, across, isHoriz, matID
}

// tttmwEvalTraditional synthesizes traditional bordered 2:1 tatami mats for fresh and aged styles.
func tttmwEvalTraditional(u, v float64, opts tttmwOptions, aged bool) tttmwSample {
	seed := uint64(opts.Seed) ^ 0x7a7a11e500001337
	if aged {
		seed ^= 0x00a9ed57a1004242
	}

	along, across, isHoriz, matID := tttmwTraditionalMat(u, v, opts.Repeat)

	// Per-mat deterministic tonal variation.
	matTone := tttmwHash1D(matID, seed+19)

	// Distances to mat boundaries:
	// Long edges (across = 0 and across = 1) carry the woven brocade heri border.
	// Short butt edges (along = 0 and along = 2) have a crisp folded rush seam.
	distLong := math.Min(across, 1.0-across)
	distShort := math.Min(along, 2.0-along)

	const (
		seamHalfW = 0.014
		heriW     = 0.072
		stitchW   = 0.009
	)

	// Outer mat perimeter seam groove.
	outerDist := math.Min(distLong, distShort)
	seamMask := tttmwSmoothstep(0.004, seamHalfW, outerDist)

	// Large-scale periodic foot-traffic and aging variation (strictly periodic on [0,1)^2).
	trafficFreq := max(2, opts.Repeat*2)
	trafficField := tttmwPeriodicFBM(u, v, trafficFreq, trafficFreq, 3, seed+71)
	microWear := tttmwPeriodicFBM(u, v, opts.Repeat*12, opts.Repeat*12, 3, seed+113)

	// Evaluate heri brocade border vs woven igusa rush interior.
	inHeri := distLong < heriW
	if inHeri {
		return tttmwEvalHeriBorder(u, v, along, across, distLong, distShort, seamMask, heriW, stitchW, microWear, opts, aged, seed)
	}

	// Rush interior: remap across into [0, 1] between the two heri borders.
	rushAcross := (across - heriW) / (1.0 - 2.0*heriW)
	distToHeri := distLong - heriW
	heriStitchDip := 1.0 - 0.35*(1.0-tttmwSmoothstep(0.0, stitchW*1.6, distToHeri))

	// Igusa rush stalks run across the width (perpendicular to the long heri edges).
	// Stalks are tightly packed along the length of the mat.
	const stalksPerUnit = 26.0 // 52 stalks along a 2:1 mat length
	stalkPos := along * stalksPerUnit
	stalkIdx, stalkFrac := tttmwFloorFrac(stalkPos)
	stalkLocal := stalkFrac - 0.5 // [-0.5, 0.5)

	// Periodic per-stalk hash (wraps cleanly at mat ends).
	stalkWrap := tttmwWrapInt(stalkIdx, int(stalksPerUnit*2))
	stalkHash := tttmwHash1D(matID*131+uint64(stalkWrap), seed+157)
	stalkShade := tttmwHash1D(matID*197+uint64(stalkWrap), seed+211)

	// Rounded cylindrical igusa stalk profile.
	stalkProfile := math.Sqrt(tttmwClamp01(1.0 - 3.6*stalkLocal*stalkLocal))
	stalkCrevice := tttmwSmoothstep(0.08, 0.58, stalkProfile)

	// Fine woven warp-thread binding ribs (tatami-me) running perpendicular to the stalks.
	const warpRibs = 14.0
	warpPhase := rushAcross*warpRibs + float64(stalkWrap&1)*0.5
	warpWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*warpPhase)
	warpDimple := 0.88 + 0.12*warpWave

	// Fine cellular vascular grain along each rush stalk (periodic in tile space).
	var fiberGrain float64
	if isHoriz {
		fiberGrain = tttmwPeriodicFBM(u, v, opts.Repeat*48, opts.Repeat*12, 2, seed+251)
	} else {
		fiberGrain = tttmwPeriodicFBM(u, v, opts.Repeat*12, opts.Repeat*48, 2, seed+257)
	}

	// Subtle directional light-sheen contrast between horizontal and vertical mats.
	dirSheen := 1.0
	if !isHoriz {
		dirSheen = 0.94
	}

	// Edge & traffic wear calculations.
	edgeProximity := 1.0 - tttmwSmoothstep(0.0, 0.14, math.Min(distToHeri, distShort))
	frayNoise := tttmwPeriodicValueNoise(u, v, opts.Repeat*36, opts.Repeat*36, seed+311)
	frayMask := tttmwClamp01(opts.Wear * (0.28 + 0.72*edgeProximity) * tttmwSmoothstep(0.42, 0.82, microWear*0.6+frayNoise*0.4))

	// Foot-traffic polish zone (stronger in aged style, present gently in fresh).
	trafficPolished := tttmwSmoothstep(0.38, 0.78, trafficField) * (0.35 + 0.65*opts.Wear)

	// Height synthesis: raised rounded stalks, warp weave dimples, frayed micro-splinters, seam & heri-stitch dips.
	rushH := 0.42 + 0.34*stalkProfile*warpDimple + (fiberGrain-0.5)*0.045 + (stalkHash-0.5)*0.03
	if aged {
		// Subtle worn depression in heavy foot-traffic zones and frayed edge splinters.
		rushH -= trafficPolished * 0.045
		rushH += frayMask * (frayNoise - 0.5) * 0.09
	} else {
		rushH += frayMask * (frayNoise - 0.5) * 0.05
	}
	height := tttmwClamp01(rushH * heriStitchDip * (0.14 + 0.86*seamMask))

	// Albedo palette per style.
	var colDark, colMid, colLight, colFray, colSeam tttmwRGB
	if aged {
		// Sun-mellowed warm golden-straw traditional tatami.
		colSeam = tttmwRGB{0.14, 0.10, 0.05}
		colDark = tttmwRGB{0.44, 0.34, 0.17}
		colMid = tttmwRGB{0.66, 0.54, 0.29}
		colLight = tttmwRGB{0.78, 0.67, 0.40}
		colFray = tttmwRGB{0.83, 0.76, 0.56}
	} else {
		// Fresh tightly woven pale sage-green igusa rush.
		colSeam = tttmwRGB{0.15, 0.17, 0.10}
		colDark = tttmwRGB{0.39, 0.44, 0.27}
		colMid = tttmwRGB{0.58, 0.63, 0.42}
		colLight = tttmwRGB{0.70, 0.74, 0.53}
		colFray = tttmwRGB{0.78, 0.77, 0.60}
	}

	stalkMix := tttmwClamp01(0.38*stalkHash + 0.30*warpWave + 0.20*fiberGrain + 0.12*matTone)
	rushCol := tttmwLerpRGB(colMid, colLight, stalkMix)
	// Subtle stalk-to-stalk natural botanical variation (some stalks slightly more straw/olive).
	rushCol.r += (stalkShade - 0.5) * 0.055
	rushCol.g += (stalkShade - 0.5) * 0.045
	rushCol.b += (stalkShade - 0.5) * 0.025

	// Foot-traffic mellowing warms and slightly polishes/darkens aged straw.
	if aged {
		amberTraffic := tttmwRGB{0.73, 0.58, 0.30}
		rushCol = tttmwLerpRGB(rushCol, amberTraffic, trafficPolished*0.32)
	} else {
		sunMellow := tttmwRGB{0.66, 0.66, 0.43}
		rushCol = tttmwLerpRGB(rushCol, sunMellow, trafficPolished*0.24)
	}

	// Frayed dry straw splinters along edges and high-wear patches.
	rushCol = tttmwLerpRGB(rushCol, colFray, frayMask*0.48)

	// Apply directional sheen & stalk crevice darkening.
	rushCol = tttmwScaleRGB(rushCol, dirSheen)
	rushCol = tttmwLerpRGB(colDark, rushCol, 0.30+0.70*stalkCrevice)

	// Optional user hex tint override blended into rush albedo while preserving weave contrast.
	if opts.HasTint {
		rushCol = tttmwApplyTint(rushCol, opts.TintRGB, 0.65)
	}

	// Darken recessed mat seam and heri tuck line.
	seamShade := tttmwClamp01(seamMask * heriStitchDip)
	albedo := tttmwLerpRGB(colSeam, rushCol, tttmwSmoothstep(0.05, 0.92, seamShade))

	// Roughness: organic igusa rush is matte-satin, smoother in foot-traffic paths, rougher in crevices & fray.
	baseRough := 0.72
	if aged {
		baseRough = 0.68
	}
	roughness := baseRough - 0.10*stalkProfile*warpDimple - 0.13*trafficPolished + 0.18*frayMask + (fiberGrain-0.5)*0.06
	if !isHoriz {
		roughness += 0.03
	}
	roughness = tttmwLerp(0.93, roughness, seamMask)

	creviceAO := tttmwClamp01((0.18 + 0.82*seamShade) * (0.64 + 0.36*stalkCrevice))

	return tttmwSample{
		albedo:    albedo,
		height:    height,
		roughness: tttmwClamp01(roughness),
		creviceAO: creviceAO,
	}
}

// tttmwEvalHeriBorder synthesizes the dark woven brocade cloth border (heri) with geometric trim.
func tttmwEvalHeriBorder(u, v, along, across, distLong, distShort, seamMask, heriW, stitchW, microWear float64, opts tttmwOptions, aged bool, seed uint64) tttmwSample {
	// Normalized coordinate across the heri strip width in [0, 1] (0 at outer seam, 1 at inner rush stitch).
	hAcross := tttmwClamp01(distLong / heriW)
	innerStitch := tttmwSmoothstep(0.0, stitchW, heriW-distLong)

	// Fine woven textile warp/weft thread structure.
	const (
		threadAlong  = 48.0
		threadAcross = 10.0
	)
	warpThread := 0.5 + 0.5*math.Sin(2.0*math.Pi*along*threadAlong)
	weftThread := 0.5 + 0.5*math.Sin(2.0*math.Pi*hAcross*threadAcross)
	clothWeave := 0.5*(warpThread+weftThread) + 0.25*math.Sin(2.0*math.Pi*(along*threadAlong+hAcross*threadAcross))

	// Traditional geometric hishi (nested diamond) brocade motif along the heri strip.
	// Uses integer repeat along the length [0,2) so it tiles seamlessly at mat ends.
	const motifRepeats = 16.0
	_, mfU := tttmwFloorFrac(along * motifRepeats)
	dx := math.Abs(mfU-0.5) * 2.0     // [0, 1]
	dy := math.Abs(hAcross-0.5) * 2.0 // [0, 1]
	diamondDist := dx + dy            // 0 at center, 1 at diamond edge
	outerDiamond := 1.0 - tttmwSmoothstep(0.06, 0.14, math.Abs(diamondDist-0.78))
	innerDiamond := 1.0 - tttmwSmoothstep(0.05, 0.12, math.Abs(diamondDist-0.36))
	edgePiping := (1.0 - tttmwSmoothstep(0.04, 0.11, math.Abs(hAcross-0.16))) +
		(1.0 - tttmwSmoothstep(0.04, 0.11, math.Abs(hAcross-0.84)))
	brocadeMotif := tttmwClamp01(math.Max(math.Max(outerDiamond, innerDiamond*0.85), edgePiping*0.65))

	// Subtle fabric sheen & wear scuffing along folded cloth edge.
	fabricNoise := tttmwPeriodicFBM(u, v, opts.Repeat*24, opts.Repeat*24, 2, seed+401)
	edgeFade := tttmwClamp01(opts.Wear * (0.35 + 0.65*(1.0-tttmwSmoothstep(0.0, 0.35, hAcross))) * (0.4 + 0.6*microWear))

	// Heri sits slightly proud of the rush seam with a crisp rolled profile.
	stripCrown := math.Sin(math.Pi * tttmwClamp01(hAcross))
	heriH := 0.66 + 0.14*stripCrown + 0.045*brocadeMotif + (clothWeave-0.5)*0.035
	height := tttmwClamp01(heriH * (0.14 + 0.86*seamMask) * (0.72 + 0.28*innerStitch))

	var baseCol, motifCol, goldAccent, wornCol, seamCol tttmwRGB
	if aged {
		// Dark charcoal-green woven cloth border with muted sage-bronze geometric trim.
		seamCol = tttmwRGB{0.05, 0.06, 0.05}
		baseCol = tttmwRGB{0.10, 0.14, 0.11}
		motifCol = tttmwRGB{0.20, 0.25, 0.19}
		goldAccent = tttmwRGB{0.34, 0.33, 0.22}
		wornCol = tttmwRGB{0.27, 0.29, 0.24}
	} else {
		// Dark indigo-brocade woven fabric border with royal-indigo and muted gold geometric trim.
		seamCol = tttmwRGB{0.04, 0.05, 0.09}
		baseCol = tttmwRGB{0.08, 0.11, 0.21}
		motifCol = tttmwRGB{0.17, 0.23, 0.38}
		goldAccent = tttmwRGB{0.42, 0.37, 0.23}
		wornCol = tttmwRGB{0.20, 0.23, 0.31}
	}

	clothCol := tttmwLerpRGB(baseCol, motifCol, brocadeMotif*0.78)
	clothCol = tttmwLerpRGB(clothCol, goldAccent, innerDiamond*0.32)
	clothCol = tttmwScaleRGB(clothCol, 0.90+0.16*clothWeave+(fabricNoise-0.5)*0.08)
	clothCol = tttmwLerpRGB(clothCol, wornCol, edgeFade*0.42)

	// Preserve crisp dark borders even when -tint is active; only apply a subtle tint harmonization.
	if opts.HasTint {
		clothCol = tttmwApplyTint(clothCol, opts.TintRGB, 0.18)
	}

	borderMask := tttmwClamp01(seamMask * (0.45 + 0.55*innerStitch))
	albedo := tttmwLerpRGB(seamCol, clothCol, tttmwSmoothstep(0.05, 0.90, borderMask))

	// Satin-matte woven brocade roughness: slightly glossier on geometric silk threads, matte in crevices.
	roughness := 0.62 - 0.12*brocadeMotif + (0.5-clothWeave)*0.06 + edgeFade*0.16
	if aged {
		roughness += 0.05
	}
	roughness = tttmwLerp(0.92, roughness, seamMask)

	creviceAO := tttmwClamp01((0.20 + 0.80*seamMask) * (0.70 + 0.30*innerStitch))

	return tttmwSample{
		albedo:    albedo,
		height:    height,
		roughness: tttmwClamp01(roughness),
		creviceAO: creviceAO,
	}
}

// tttmwEvalRyukyu synthesizes modern borderless half-mat square tatami laid in an
// alternating 90-degree checkerboard grain pattern with directional light-sheen contrast.
func tttmwEvalRyukyu(u, v float64, opts tttmwOptions) tttmwSample {
	seed := uint64(opts.Seed) ^ 0x5279756b79750099

	// 2x2 square half-mats per repeat so checkerboard parity wraps seamlessly on [0,1)^2.
	gridN := 2 * opts.Repeat
	gx := u * float64(gridN)
	gy := v * float64(gridN)

	ix, fx := tttmwFloorFrac(gx)
	iy, fy := tttmwFloorFrac(gy)

	wx := tttmwWrapInt(ix, gridN)
	wy := tttmwWrapInt(iy, gridN)
	matID := uint64(wy*gridN + wx)

	// Alternating 90-degree grain orientation per square mat.
	isHoriz := ((wx + wy) & 1) == 0

	var along, across float64
	if isHoriz {
		along = fx
		across = fy
	} else {
		along = fy
		across = fx
	}

	// Crisp borderless mat seam with gentle folded-rush bevel.
	distEdge := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
	const (
		seamHalfW = 0.016
		bevelW    = 0.048
	)
	seamMask := tttmwSmoothstep(0.004, seamHalfW, distEdge)
	bevelProfile := tttmwSmoothstep(seamHalfW*0.6, bevelW, distEdge)

	// Tightly woven fine Ryukyu igusa stalks (slightly finer weave density than traditional).
	const stalksPerMat = 34.0
	stalkPos := along * stalksPerMat
	stalkIdx, stalkFrac := tttmwFloorFrac(stalkPos)
	stalkLocal := stalkFrac - 0.5

	stalkWrap := tttmwWrapInt(stalkIdx, int(stalksPerMat))
	stalkHash := tttmwHash1D(matID*149+uint64(stalkWrap), seed+173)
	stalkShade := tttmwHash1D(matID*223+uint64(stalkWrap), seed+227)
	matTone := tttmwHash1D(matID, seed+37)

	stalkProfile := math.Sqrt(tttmwClamp01(1.0 - 3.6*stalkLocal*stalkLocal))
	stalkCrevice := tttmwSmoothstep(0.08, 0.58, stalkProfile)

	// Fine perpendicular binding warp ribs (me-tsumi weave).
	const warpRibs = 16.0
	warpPhase := across*warpRibs + float64(stalkWrap&1)*0.5
	warpWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*warpPhase)
	warpDimple := 0.89 + 0.11*warpWave

	var fiberGrain float64
	if isHoriz {
		fiberGrain = tttmwPeriodicFBM(u, v, opts.Repeat*36, opts.Repeat*10, 2, seed+271)
	} else {
		fiberGrain = tttmwPeriodicFBM(u, v, opts.Repeat*10, opts.Repeat*36, 2, seed+277)
	}

	trafficField := tttmwPeriodicFBM(u, v, max(2, opts.Repeat*2), max(2, opts.Repeat*2), 3, seed+89)
	microWear := tttmwPeriodicFBM(u, v, opts.Repeat*10, opts.Repeat*10, 3, seed+131)
	frayNoise := tttmwPeriodicValueNoise(u, v, opts.Repeat*32, opts.Repeat*32, seed+337)

	edgeProx := 1.0 - bevelProfile
	frayMask := tttmwClamp01(opts.Wear * (0.20 + 0.80*edgeProx) * tttmwSmoothstep(0.46, 0.84, microWear*0.6+frayNoise*0.4))
	trafficPolished := tttmwSmoothstep(0.40, 0.80, trafficField) * (0.25 + 0.75*opts.Wear)

	// Height: smooth flat-topped square mat with folded-edge bevel, crisp seam, and stalk ridges.
	rushH := 0.46 + 0.30*stalkProfile*warpDimple + (fiberGrain-0.5)*0.04 + (stalkHash-0.5)*0.025
	rushH = rushH*(0.84+0.16*bevelProfile) + frayMask*(frayNoise-0.5)*0.06
	height := tttmwClamp01(rushH * (0.12 + 0.88*seamMask))

	// Modern Ryukyu tatami palette: refined natural celadon-oat rush with strong directional light-sheen contrast.
	colSeam := tttmwRGB{0.16, 0.17, 0.11}
	colDark := tttmwRGB{0.42, 0.45, 0.31}
	colMidA := tttmwRGB{0.64, 0.67, 0.50} // Brighter warmer reflection orientation
	colLightA := tttmwRGB{0.75, 0.77, 0.60}
	colMidB := tttmwRGB{0.55, 0.59, 0.43} // Cooler slightly deeper reflection orientation (90 deg rotated)
	colLightB := tttmwRGB{0.65, 0.68, 0.52}
	colFray := tttmwRGB{0.80, 0.79, 0.65}

	var colMid, colLight tttmwRGB
	if isHoriz {
		colMid, colLight = colMidA, colLightA
	} else {
		colMid, colLight = colMidB, colLightB
	}

	stalkMix := tttmwClamp01(0.38*stalkHash + 0.30*warpWave + 0.20*fiberGrain + 0.12*matTone)
	rushCol := tttmwLerpRGB(colMid, colLight, stalkMix)
	rushCol.r += (stalkShade - 0.5) * 0.045
	rushCol.g += (stalkShade - 0.5) * 0.040
	rushCol.b += (stalkShade - 0.5) * 0.025

	// Subtle traffic sheen & edge fray.
	warmSheen := tttmwRGB{0.72, 0.71, 0.52}
	rushCol = tttmwLerpRGB(rushCol, warmSheen, trafficPolished*0.20)
	rushCol = tttmwLerpRGB(rushCol, colFray, frayMask*0.42)

	// Stalk crevice darkening & subtle folded edge compression.
	rushCol = tttmwLerpRGB(colDark, rushCol, 0.32+0.68*stalkCrevice)
	rushCol = tttmwScaleRGB(rushCol, 0.90+0.10*bevelProfile)

	if opts.HasTint {
		rushCol = tttmwApplyTint(rushCol, opts.TintRGB, 0.65)
	}

	albedo := tttmwLerpRGB(colSeam, rushCol, tttmwSmoothstep(0.05, 0.92, seamMask))

	// Anisotropic roughness contrast between perpendicular Ryukyu squares.
	baseRough := 0.64
	if !isHoriz {
		baseRough = 0.71
	}
	roughness := baseRough - 0.09*stalkProfile*warpDimple - 0.11*trafficPolished + 0.16*frayMask + (fiberGrain-0.5)*0.05
	roughness = tttmwLerp(0.94, roughness, seamMask)

	creviceAO := tttmwClamp01((0.15 + 0.85*seamMask) * (0.88 + 0.12*bevelProfile) * (0.68 + 0.32*stalkCrevice))

	return tttmwSample{
		albedo:    albedo,
		height:    height,
		roughness: tttmwClamp01(roughness),
		creviceAO: creviceAO,
	}
}

func tttmwApplyTint(base, tint tttmwRGB, strength float64) tttmwRGB {
	baseLum := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLum := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLum > 1e-4 {
		scale = tttmwClamp(baseLum/tintLum, 0.35, 1.45)
	}
	// Blend between luminance-matched tint and direct tint so dark/saturated tints remain faithful.
	tinted := tttmwRGB{
		r: tttmwClamp01(tttmwLerp(tint.r*scale, tint.r, 0.40)),
		g: tttmwClamp01(tttmwLerp(tint.g*scale, tint.g, 0.40)),
		b: tttmwClamp01(tttmwLerp(tint.b*scale, tint.b, 0.40)),
	}
	return tttmwLerpRGB(base, tinted, tttmwClamp01(strength))
}

func tttmwComputeSeamMAE(albedos []tttmwRGB, size int) float64 {
	if size <= 1 {
		return 0
	}
	var sum float64
	for y := 0; y < size; y++ {
		a := albedos[y*size]
		b := albedos[y*size+(size-1)]
		sum += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
	}
	for x := 0; x < size; x++ {
		a := albedos[x]
		b := albedos[(size-1)*size+x]
		sum += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
	}
	return sum / float64(6*size)
}

func tttmwPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	var total, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		total += amp * tttmwPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*1013)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return total / ampSum
}

func tttmwPeriodicValueNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)

	ix, fx := tttmwFloorFrac(x)
	iy, fy := tttmwFloorFrac(y)

	x0 := tttmwWrapInt(ix, freqX)
	y0 := tttmwWrapInt(iy, freqY)
	x1 := (x0 + 1) % freqX
	y1 := (y0 + 1) % freqY

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tttmwHash2D(x0, y0, seed)
	n10 := tttmwHash2D(x1, y0, seed)
	n01 := tttmwHash2D(x0, y1, seed)
	n11 := tttmwHash2D(x1, y1, seed)

	nx0 := n00 + sx*(n10-n00)
	nx1 := n01 + sx*(n11-n01)
	return nx0 + sy*(nx1-nx0)
}

func tttmwHash1D(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tttmwHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0x517cc1b727220a95 ^ seed*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tttmwFloorFrac(x float64) (int, float64) {
	fl := math.Floor(x)
	return int(fl), x - fl
}

func tttmwWrapInt(v, period int) int {
	if period <= 0 {
		return 0
	}
	r := v % period
	if r < 0 {
		r += period
	}
	return r
}

func tttmwSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tttmwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tttmwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tttmwLerpRGB(a, b tttmwRGB, t float64) tttmwRGB {
	return tttmwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tttmwScaleRGB(c tttmwRGB, s float64) tttmwRGB {
	return tttmwRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tttmwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tttmwClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tttmwToByte(v float64) uint8 {
	c := tttmwClamp01(v)
	return uint8(math.Round(c * 255.0))
}
