package texse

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
	tsqnxDefaultSize   = 512
	tsqnxMinSize       = 16
	tsqnxMaxSize       = 4096
	tsqnxDefaultRepeat = 12
	tsqnxMinRepeat     = 2
	tsqnxMaxRepeat     = 64
	tsqnxDefaultWear   = 0.12
	tsqnxDefaultSeed   = int64(42)
)

var tsqnxStyles = []string{"round", "diamond", "mermaid"}
var tsqnxTints = []string{"gold", "silver", "rose", "emerald", "sapphire", "obsidian", "holo"}

var TexsequinCommand = &clikit.Command{
	Name:    "texsequin",
	Summary: "Synthesize seamless procedural overlapping metallic sequin, iridescent disc, and spangle fabric PBR textures (round, diamond, mermaid)",
	Define:  tsqnxDefine,
}

type tsqnxResult struct {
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsqnxOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsqnxMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tsqnxOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tsqnxRGB struct {
	r, g, b float64
}

type tsqnxPalette struct {
	primary     tsqnxRGB
	highlight   tsqnxRGB
	shadow      tsqnxRGB
	flipPrimary tsqnxRGB
	flipHigh    tsqnxRGB
	backing     tsqnxRGB
	tarnish     tsqnxRGB
	holo        bool
}

type tsqnxDisc struct {
	cx, cy     float64
	tiltX      float64
	tiltY      float64
	rotCos     float64
	rotSin     float64
	zBias      float64
	hueShift   float64
	toneJitter float64
	sparkle    float64
	flipped    bool
	flipAmt    float64
	wearBias   float64
	facetPhase float64
}

func tsqnxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", "round", "sequin geometry `style` ("+strings.Join(tsqnxStyles, ", ")+")")
	size := clikit.SizeVar(fs, tsqnxDefaultSize, tsqnxMinSize, tsqnxMaxSize)
	fs.IntVar(&repeat, "repeat", tsqnxDefaultRepeat, fmt.Sprintf("sequin column `repeats` per tile (%d..%d)", tsqnxMinRepeat, tsqnxMaxRepeat))
	fs.StringVar(&tint, "tint", "gold", "metallic or iridescent `tint` ("+strings.Join(tsqnxTints, ", ")+", or #RRGGBB; defaults by style when omitted)")
	fs.Float64Var(&wear, "wear", tsqnxDefaultWear, "surface scuffing, micro-scratches, and edge tarnish `amount` (0..1)")
	fs.Int64Var(&seed, "seed", tsqnxDefaultSeed, "deterministic integer `seed` for disc tilt, shimmer, and flip variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex sequin takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex sequin requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tsqnxIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tsqnxStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tsqnxMinRepeat || repeat > tsqnxMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tsqnxMinRepeat, tsqnxMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tintExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "tint" {
				tintExplicit = true
			}
		})
		if !tintExplicit {
			tint = tsqnxDefaultTintForStyle(style)
		} else {
			tint = strings.ToLower(strings.TrimSpace(tint))
		}
		if _, err := tsqnxResolvePalette(tint); err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tsqnxOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tsqnxSynthesize(opts)
		paths := tsqnxResolvePaths(outPrefix)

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
			if err := tsqnxWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tsqnxResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texsequin"},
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
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsqnxIsValidStyle(s string) bool {
	for _, v := range tsqnxStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tsqnxDefaultTintForStyle(style string) string {
	switch style {
	case "diamond":
		return "silver"
	case "mermaid":
		return "emerald"
	default:
		return "gold"
	}
}

func tsqnxResolvePaths(outPrefix string) tsqnxOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tsqnxOutputPaths{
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
	return tsqnxOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tsqnxResolvePalette(tint string) (tsqnxPalette, error) {
	switch tint {
	case "gold":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.83, 0.64, 0.22},
			highlight:   tsqnxRGB{1.00, 0.90, 0.56},
			shadow:      tsqnxRGB{0.34, 0.22, 0.05},
			flipPrimary: tsqnxRGB{0.78, 0.36, 0.28},
			flipHigh:    tsqnxRGB{0.98, 0.68, 0.56},
			backing:     tsqnxRGB{0.05, 0.04, 0.03},
			tarnish:     tsqnxRGB{0.38, 0.31, 0.19},
		}, nil
	case "silver":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.76, 0.79, 0.84},
			highlight:   tsqnxRGB{0.97, 0.98, 1.00},
			shadow:      tsqnxRGB{0.28, 0.31, 0.37},
			flipPrimary: tsqnxRGB{0.34, 0.52, 0.78},
			flipHigh:    tsqnxRGB{0.70, 0.85, 0.99},
			backing:     tsqnxRGB{0.04, 0.04, 0.05},
			tarnish:     tsqnxRGB{0.42, 0.43, 0.46},
		}, nil
	case "rose":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.85, 0.49, 0.54},
			highlight:   tsqnxRGB{1.00, 0.80, 0.83},
			shadow:      tsqnxRGB{0.36, 0.15, 0.20},
			flipPrimary: tsqnxRGB{0.84, 0.78, 0.70},
			flipHigh:    tsqnxRGB{0.99, 0.95, 0.89},
			backing:     tsqnxRGB{0.06, 0.03, 0.04},
			tarnish:     tsqnxRGB{0.44, 0.29, 0.31},
		}, nil
	case "emerald":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.09, 0.64, 0.46},
			highlight:   tsqnxRGB{0.45, 0.95, 0.76},
			shadow:      tsqnxRGB{0.03, 0.22, 0.17},
			flipPrimary: tsqnxRGB{0.58, 0.18, 0.66},
			flipHigh:    tsqnxRGB{0.90, 0.52, 0.96},
			backing:     tsqnxRGB{0.03, 0.05, 0.05},
			tarnish:     tsqnxRGB{0.18, 0.34, 0.29},
		}, nil
	case "sapphire":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.14, 0.38, 0.84},
			highlight:   tsqnxRGB{0.54, 0.78, 1.00},
			shadow:      tsqnxRGB{0.04, 0.12, 0.34},
			flipPrimary: tsqnxRGB{0.14, 0.74, 0.76},
			flipHigh:    tsqnxRGB{0.58, 0.97, 0.96},
			backing:     tsqnxRGB{0.03, 0.04, 0.07},
			tarnish:     tsqnxRGB{0.20, 0.27, 0.40},
		}, nil
	case "obsidian":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.19, 0.21, 0.26},
			highlight:   tsqnxRGB{0.54, 0.59, 0.68},
			shadow:      tsqnxRGB{0.05, 0.06, 0.08},
			flipPrimary: tsqnxRGB{0.34, 0.20, 0.48},
			flipHigh:    tsqnxRGB{0.68, 0.50, 0.86},
			backing:     tsqnxRGB{0.02, 0.02, 0.03},
			tarnish:     tsqnxRGB{0.15, 0.16, 0.18},
		}, nil
	case "holo":
		return tsqnxPalette{
			primary:     tsqnxRGB{0.76, 0.82, 0.88},
			highlight:   tsqnxRGB{0.98, 0.99, 1.00},
			shadow:      tsqnxRGB{0.24, 0.28, 0.36},
			flipPrimary: tsqnxRGB{0.82, 0.54, 0.88},
			flipHigh:    tsqnxRGB{0.98, 0.84, 1.00},
			backing:     tsqnxRGB{0.04, 0.04, 0.06},
			tarnish:     tsqnxRGB{0.44, 0.44, 0.48},
			holo:        true,
		}, nil
	}

	if strings.HasPrefix(tint, "#") && len(tint) == 7 {
		v, err := strconv.ParseUint(tint[1:], 16, 32)
		if err == nil {
			base := tsqnxRGB{
				r: float64((v>>16)&0xff) / 255.0,
				g: float64((v>>8)&0xff) / 255.0,
				b: float64(v&0xff) / 255.0,
			}
			hi := tsqnxLerpRGB(base, tsqnxRGB{1, 1, 1}, 0.52)
			sh := tsqnxRGB{base.r * 0.32, base.g * 0.32, base.b * 0.32}
			flip := tsqnxHueShiftRGB(base, 0.42)
			flipHi := tsqnxLerpRGB(flip, tsqnxRGB{1, 1, 1}, 0.48)
			back := tsqnxRGB{0.03 + base.r*0.03, 0.03 + base.g*0.03, 0.03 + base.b*0.03}
			tarn := tsqnxLerpRGB(base, tsqnxRGB{0.34, 0.32, 0.30}, 0.62)
			return tsqnxPalette{
				primary:     base,
				highlight:   hi,
				shadow:      sh,
				flipPrimary: flip,
				flipHigh:    flipHi,
				backing:     back,
				tarnish:     tarn,
			}, nil
		}
	}

	return tsqnxPalette{}, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(tsqnxTints, ", "), tint)
}

func tsqnxSynthesize(opts tsqnxOptions) tsqnxMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	pal, _ := tsqnxResolvePalette(opts.Tint)

	cols := opts.Repeat
	// Even row count guarantees staggered brick/scale rows wrap seamlessly at v=0 and v=1.
	rows := cols * 2
	colF := float64(cols)
	rowF := float64(rows)
	cellW := 1.0 / colF
	cellH := 1.0 / rowF

	seedU := uint64(opts.Seed) ^ 0x517cc1b727220a95
	discs := tsqnxBuildDiscGrid(cols, rows, opts.Style, opts.Wear, seedU)

	heights := make([]float64, total)
	tiltXBuf := make([]float64, total)
	tiltYBuf := make([]float64, total)
	albedoBuf := make([]tsqnxRGB, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	// Per-style disc radii in UV units relative to cell dimensions.
	var rx, ry float64
	var lipShadowW float64
	switch opts.Style {
	case "diamond":
		rx = cellW * 0.56
		ry = cellH * 1.18
		lipShadowW = cellH * 0.24
	case "mermaid":
		rx = cellW * 0.58
		ry = cellH * 1.06
		lipShadowW = cellH * 0.34
	default: // round
		rx = cellW * 0.55
		ry = cellW * 0.55
		lipShadowW = cellH * 0.28
	}

	weavePeriod := cols * 8
	wearPeriod := cols * 3
	if wearPeriod < 4 {
		wearPeriod = 4
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		r0 := int(math.Floor(v*rowF)) % rows
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			c0 := int(math.Floor(u*colF)) % cols

			found := false
			bestOrder := -1e9
			var bestDisc tsqnxDisc
			var bestLU, bestLV, bestSDF float64

			// First pass: find the topmost overlapping sequin covering (u, v).
			for dr := -2; dr <= 2; dr++ {
				rr := (r0 + dr + rows) % rows
				for dc := -1; dc <= 1; dc++ {
					cc := (c0 + dc + cols) % cols
					d := discs[rr*cols+cc]

					du := tsqnxWrapDelta(u - d.cx)
					dv := tsqnxWrapDelta(v - d.cy)

					// Rotate into disc local coordinates.
					lu := du*d.rotCos + dv*d.rotSin
					lv := -du*d.rotSin + dv*d.rotCos

					sdf := tsqnxEvalSDF(opts.Style, lu, lv, rx, ry)
					if sdf <= 0 {
						// Periodic shingle ordering: upper row (larger dv = v - cy) overlaps lower row.
						order := dv + d.zBias
						if !found || order > bestOrder {
							found = true
							bestOrder = order
							bestDisc = d
							bestLU = lu
							bestLV = lv
							bestSDF = sdf
						}
					}
				}
			}

			// Second pass: compute crisp overlap shadow lip cast by any upper sequin onto this pixel.
			lipShadow := 0.0
			for dr := -2; dr <= 2; dr++ {
				rr := (r0 + dr + rows) % rows
				for dc := -1; dc <= 1; dc++ {
					cc := (c0 + dc + cols) % cols
					d := discs[rr*cols+cc]

					du := tsqnxWrapDelta(u - d.cx)
					dv := tsqnxWrapDelta(v - d.cy)
					order := dv + d.zBias
					if found && order <= bestOrder+1e-9 {
						continue
					}
					// Shift shadow slightly downward along +V to emulate overhanging lower lip.
					sdu := du
					sdv := dv - cellH*0.14
					lu := sdu*d.rotCos + sdv*d.rotSin
					lv := -sdu*d.rotSin + sdv*d.rotCos
					sdf := tsqnxEvalSDF(opts.Style, lu, lv, rx, ry)
					if sdf < lipShadowW {
						s := 1.0 - tsqnxSmoothstep(-lipShadowW*0.15, lipShadowW, sdf)
						if s > lipShadow {
							lipShadow = s
						}
					}
				}
			}

			idx := y*w + x
			if !found {
				// Dark woven velvet backing fabric visible in inter-sequin gaps.
				warp := 0.5 + 0.5*math.Sin(u*float64(weavePeriod)*2.0*math.Pi)
				weft := 0.5 + 0.5*math.Sin(v*float64(weavePeriod)*2.0*math.Pi)
				pile := tsqnxPeriodicNoise(u, v, weavePeriod, seedU^0x4a21)
				weave := 0.55*warp*weft + 0.45*pile

				backCol := tsqnxScaleRGB(pal.backing, 0.72+0.55*weave)
				backCol = tsqnxScaleRGB(backCol, 1.0-0.45*lipShadow)
				heights[idx] = tsqnxClamp01(0.05 + 0.05*weave)
				tiltXBuf[idx] = (warp - 0.5) * 0.08
				tiltYBuf[idx] = (weft - 0.5) * 0.08
				albedoBuf[idx] = backCol
				roughBuf[idx] = tsqnxClamp01(0.88 + 0.08*pile)
				aoBuf[idx] = tsqnxClamp01(0.34 - 0.16*lipShadow + 0.06*weave)
				continue
			}

			// Evaluate disc-local surface properties: bevel, facets, pinhole, iridescence, wear.
			nx := bestLU / rx
			ny := bestLV / ry
			edgeDist := -bestSDF / math.Min(rx, ry) // 0 at outer edge, grows inward.

			var discHeight, facetNX, facetNY, roughBase, pinholeMask, specBoost float64
			var rimBevel float64

			switch opts.Style {
			case "diamond":
				// Crisp 4-quadrant jewel-cut diamond paillette with flat central table and angled bevel facets.
				manh := math.Abs(nx) + math.Abs(ny)
				tableEdge := 0.56
				if manh < tableEdge {
					// Flat glossy center table with subtle crown.
					discHeight = 0.74 + 0.08*(1.0-manh/tableEdge)
					facetNX = nx * 0.12
					facetNY = ny * 0.12
					specBoost = 0.35 + 0.35*bestDisc.sparkle
				} else {
					t := tsqnxClamp01((manh - tableEdge) / (1.0 - tableEdge))
					discHeight = tsqnxLerp(0.74, 0.24, t)
					sx := 1.0
					if nx < 0 {
						sx = -1.0
					}
					sy := 1.0
					if ny < 0 {
						sy = -1.0
					}
					facetNX = sx * 0.58 * (0.55 + 0.45*t)
					facetNY = sy * 0.44 * (0.55 + 0.45*t)
					rimBevel = t
					// Facet directional shimmer: opposing quadrants flash bright vs deep metallic.
					facetDot := facetNX*0.72 + facetNY*0.69
					specBoost = tsqnxClamp01(0.5 + 0.65*facetDot)
				}
				// Shingle ramp: lower tip rises slightly above upper attached tip.
				discHeight += 0.12 * tsqnxClamp01((ny+1.0)*0.5)
				// Small top thread pinhole near upper vertex.
				phDist := math.Hypot(nx/0.14, (ny+0.56)/0.11)
				pinholeMask = 1.0 - tsqnxSmoothstep(0.65, 1.15, phDist)
				roughBase = 0.12 + 0.08*rimBevel

			case "mermaid":
				// Smooth domed fish-scale with raised lower lip and glossy lacquered finish.
				rNorm := math.Hypot(nx, ny*0.88)
				bevel := tsqnxSmoothstep(0.0, 0.22, edgeDist)
				dome := math.Sqrt(math.Max(0, 1.0-tsqnxClamp01(rNorm*rNorm*0.72)))
				// Crisp raised lip along the lower arc of the scale.
				lipArc := tsqnxSmoothstep(0.15, 0.85, ny) * (1.0 - tsqnxSmoothstep(0.04, 0.28, edgeDist))
				discHeight = 0.26 + 0.44*bevel + 0.14*dome + 0.08*lipArc + 0.10*tsqnxClamp01((ny+1.0)*0.5)
				facetNX = nx * 0.28
				facetNY = ny*0.24 + lipArc*0.32
				rimBevel = 1.0 - bevel
				// Smooth glossy highlight sweeps across the curved scale.
				specBoost = tsqnxClamp01(0.32 + 0.52*dome*(0.55+0.45*bestDisc.sparkle) + 0.22*lipArc)
				// Subtle top stitch pinhole tucked under upper row (rarely exposed).
				phDist := math.Hypot(nx/0.12, (ny+0.62)/0.10)
				pinholeMask = 1.0 - tsqnxSmoothstep(0.65, 1.15, phDist)
				roughBase = 0.09 + 0.07*rimBevel

			default: // round
				// Classic circular faceted cup sequin with dished center, polygonal bevel ring, and central pinhole.
				rNorm := math.Hypot(nx, ny)
				angle := math.Atan2(ny, nx)
				const numFacets = 10.0
				facetIdx := math.Floor((angle+math.Pi)/(2.0*math.Pi)*numFacets + bestDisc.facetPhase)
				facetAngle := (facetIdx+0.5)*(2.0*math.Pi/numFacets) - math.Pi
				cupInner := 0.56
				if rNorm < cupInner {
					// Gently dished central cup.
					dish := (rNorm / cupInner) * (rNorm / cupInner)
					discHeight = 0.52 + 0.18*dish
					facetNX = -nx * 0.26
					facetNY = -ny * 0.26
					specBoost = 0.38 + 0.34*bestDisc.sparkle + 0.16*dish
				} else {
					// Faceted outer bevel rim sloping down to crisp edge.
					t := tsqnxClamp01((rNorm - cupInner) / (1.0 - cupInner))
					discHeight = tsqnxLerp(0.70, 0.28, t)
					facetNX = math.Cos(facetAngle) * 0.46 * (0.4 + 0.6*t)
					facetNY = math.Sin(facetAngle) * 0.46 * (0.4 + 0.6*t)
					rimBevel = t
					facetDot := math.Cos(facetAngle-0.75) * 0.55
					specBoost = tsqnxClamp01(0.46 + facetDot + 0.20*bestDisc.sparkle)
				}
				// Shingle ramp so lower edge sits proudly above the next row.
				discHeight += 0.11 * tsqnxClamp01((ny+1.0)*0.5)
				// Central thread pinhole with tiny horizontal thread stitch.
				phDist := math.Hypot(nx/0.15, (ny+0.08)/0.15)
				pinholeMask = 1.0 - tsqnxSmoothstep(0.65, 1.15, phDist)
				roughBase = 0.14 + 0.10*rimBevel
			}

			// Compute base metallic / iridescent color.
			baseCol := pal.primary
			highCol := pal.highlight
			if opts.Style == "mermaid" && bestDisc.flipped {
				baseCol = tsqnxLerpRGB(pal.primary, pal.flipPrimary, bestDisc.flipAmt)
				highCol = tsqnxLerpRGB(pal.highlight, pal.flipHigh, bestDisc.flipAmt)
			}

			// Iridescent / holographic hue shift modulated by disc ID, angle, and curvature.
			hueDelta := bestDisc.hueShift
			if pal.holo {
				hueDelta += (nx*0.32 + ny*0.24) + bestDisc.sparkle*0.45
			} else if opts.Style == "mermaid" {
				hueDelta += (nx*0.09 - ny*0.08) + bestDisc.tiltX*0.18
			} else if opts.Style == "diamond" {
				hueDelta += (facetNX*0.06 + facetNY*0.05)
			}
			baseCol = tsqnxHueShiftRGB(baseCol, hueDelta)
			highCol = tsqnxHueShiftRGB(highCol, hueDelta*0.65)

			// Shade metallic sheen from shadow -> base -> highlight based on facet/tilt/sparkle.
			lightDot := (bestDisc.tiltX+facetNX)*0.55 + (bestDisc.tiltY+facetNY)*0.65
			shimmer := tsqnxClamp01(specBoost + lightDot*0.35 + (bestDisc.toneJitter-0.5)*0.18)
			var col tsqnxRGB
			if shimmer < 0.45 {
				col = tsqnxLerpRGB(pal.shadow, baseCol, shimmer/0.45)
			} else {
				col = tsqnxLerpRGB(baseCol, highCol, (shimmer-0.45)/0.55)
			}

			// Periodic micro-scratches and edge wear.
			rough := roughBase + (bestDisc.wearBias-0.5)*0.04
			if opts.Wear > 0.001 {
				scratchNoise := tsqnxPeriodicFBM(u*1.7+bestDisc.facetPhase*0.05, v*1.7, wearPeriod*2, 3, seedU^0x8b4d)
				scuffNoise := tsqnxPeriodicFBM(u, v, wearPeriod, 3, seedU^0x3c91)
				scratchMask := tsqnxSmoothstep(0.72-opts.Wear*0.24, 0.90-opts.Wear*0.12, scratchNoise) * opts.Wear
				edgeWear := rimBevel * opts.Wear * (0.45 + 0.55*scuffNoise)
				wearAmt := tsqnxClamp01(scratchMask*0.75 + edgeWear*0.85 + bestDisc.wearBias*opts.Wear*0.25)

				col = tsqnxLerpRGB(col, pal.tarnish, wearAmt*0.62)
				rough = tsqnxClamp01(rough + wearAmt*0.46)
				discHeight -= scratchMask * 0.05
			}

			// Crisp overlap shadow cast by upper row's lower lip.
			lipAO := 1.0 - lipShadow*0.58
			if opts.Style == "mermaid" {
				lipAO = 1.0 - lipShadow*0.68
			}
			col = tsqnxScaleRGB(col, 0.52+0.48*lipAO)

			// Thread pinhole recess (darkens albedo & AO, raises roughness, depresses height).
			if pinholeMask > 0.001 {
				col = tsqnxLerpRGB(col, pal.backing, pinholeMask*0.86)
				rough = tsqnxLerp(rough, 0.88, pinholeMask)
				discHeight = tsqnxLerp(discHeight, 0.10, pinholeMask)
			}

			// Edge anti-aliasing seam darkening right at the disc perimeter.
			edgeAA := tsqnxSmoothstep(0.0, 0.06, edgeDist)
			ao := tsqnxClamp01(lipAO*(0.76+0.24*edgeAA)*(1.0-pinholeMask*0.72) - rimBevel*0.08)

			heights[idx] = tsqnxClamp01(discHeight)
			tiltXBuf[idx] = bestDisc.tiltX + facetNX
			tiltYBuf[idx] = bestDisc.tiltY + facetNY
			albedoBuf[idx] = col
			roughBuf[idx] = tsqnxClamp01(rough)
			aoBuf[idx] = ao
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	if opts.Style == "diamond" {
		normalStrength = 3.1
	} else if opts.Style == "mermaid" {
		normalStrength = 2.4
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := min(max(normalStrength*(float64(w)/512.0), 0.75), 5.0)
	gradScaleY := min(max(normalStrength*(float64(h)/512.0), 0.75), 5.0)

	var sumLuma, sumRough float64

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

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			// Combine height-derived Sobel gradient with explicit per-disc tilt and facet normal.
			nx := -dx + tiltXBuf[idx]*0.34
			ny := -dy + tiltYBuf[idx]*0.34
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tsqnxToByte(nx*0.5 + 0.5),
				G: tsqnxToByte(ny*0.5 + 0.5),
				B: tsqnxToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Refine AO with periodic local height depression.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tsqnxClamp01((localMean - hC) * 2.0)
			ao := tsqnxClamp01(aoBuf[idx] - crevice*0.22)
			aoByte := tsqnxToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tsqnxToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tsqnxClamp01(roughBuf[idx])
			rByte := tsqnxToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tsqnxClamp01(c.r)
			gC := tsqnxClamp01(c.g)
			bC := tsqnxClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tsqnxToByte(rC),
				G: tsqnxToByte(gC),
				B: tsqnxToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tsqnxSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tsqnxMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

func tsqnxBuildDiscGrid(cols, rows int, style string, wear float64, seed uint64) []tsqnxDisc {
	discs := make([]tsqnxDisc, cols*rows)
	colF := float64(cols)
	rowF := float64(rows)

	// Coherent periodic flip field for mermaid reversible two-tone patches.
	flipPeriod := 2
	if cols >= 16 {
		flipPeriod = 3
	}

	for r := 0; r < rows; r++ {
		stagger := 0.0
		if r%2 == 1 {
			stagger = 0.5
		}
		for c := 0; c < cols; c++ {
			id := uint64(r*cols + c)
			h1 := tsqnxHash1(id, seed^0x13579bdf)
			h2 := tsqnxHash1(id, seed^0x2468ace0)
			h3 := tsqnxHash1(id, seed^0x9e3779b9)
			h4 := tsqnxHash1(id, seed^0xbf58476d)
			h5 := tsqnxHash1(id, seed^0x94d049bb)
			h6 := tsqnxHash1(id, seed^0x31415926)
			h7 := tsqnxHash1(id, seed^0x27182818)
			h8 := tsqnxHash1(id, seed^0xabcdef01)

			// Subtle organic stitch placement jitter while preserving tight shingle coverage.
			jitterAmp := 0.06 + 0.04*wear
			if style == "diamond" {
				jitterAmp = 0.04 + 0.03*wear
			}
			cx := tsqnxWrap01((float64(c) + stagger + 0.5 + (h1-0.5)*jitterAmp) / colF)
			cy := tsqnxWrap01((float64(r) + 0.5 + (h2-0.5)*jitterAmp) / rowF)

			// Per-disc tilt normal variation (amplified slightly by wear).
			tiltAmp := 0.34 + 0.16*wear
			if style == "mermaid" {
				tiltAmp = 0.22 + 0.12*wear
			}
			tiltX := (h3 - 0.5) * 2.0 * tiltAmp
			tiltY := (h4 - 0.5) * 2.0 * tiltAmp

			// Small in-plane rotation jitter.
			rotAmp := 0.12
			if style == "diamond" {
				rotAmp = 0.05
			}
			rot := (h5 - 0.5) * 2.0 * rotAmp

			// Reversible two-tone flip decision for mermaid style using periodic FBM wave.
			flipped := false
			flipAmt := 0.0
			if style == "mermaid" {
				wave := tsqnxPeriodicFBM(cx, cy, flipPeriod, 3, seed^0xfeedface)
				// Smooth brush stroke band + occasional stray flipped scale.
				if wave > 0.53 || (wave > 0.44 && h6 > 0.80) {
					flipped = true
					flipAmt = tsqnxClamp01(0.76 + 0.24*h7)
				}
			}

			hueSpread := 0.045
			if style == "diamond" {
				hueSpread = 0.075
			} else if style == "mermaid" {
				hueSpread = 0.065
			}

			discs[r*cols+c] = tsqnxDisc{
				cx:         cx,
				cy:         cy,
				tiltX:      tiltX,
				tiltY:      tiltY,
				rotCos:     math.Cos(rot),
				rotSin:     math.Sin(rot),
				zBias:      (h6 - 0.5) * 0.002,
				hueShift:   (h7 - 0.5) * 2.0 * hueSpread,
				toneJitter: h8,
				sparkle:    h3*0.5 + h4*0.5,
				flipped:    flipped,
				flipAmt:    flipAmt,
				wearBias:   h5,
				facetPhase: h8 * 10.0,
			}
		}
	}
	return discs
}

// tsqnxEvalSDF returns signed distance in UV units (<= 0 inside the sequin).
func tsqnxEvalSDF(style string, lu, lv, rx, ry float64) float64 {
	nx := lu / rx
	ny := lv / ry
	scale := math.Min(rx, ry)

	switch style {
	case "diamond":
		// Elongated lozenge / diamond with subtle rounded tips.
		d := math.Abs(nx) + math.Abs(ny) - 1.0
		// Slight corner rounding.
		return (d * 0.70710678) * scale
	case "mermaid":
		// Fish-scale / shield shape: rounded semicircular bottom (ny >= 0), gently tapered top (ny < 0).
		if ny >= 0 {
			return (math.Hypot(nx, ny) - 1.0) * scale
		}
		// Tapered upper half that tucks beneath the row above.
		taper := 1.0 + ny*0.24
		if taper < 0.55 {
			taper = 0.55
		}
		return (math.Hypot(nx/taper, ny*0.92) - 1.0) * scale
	default: // round
		return (math.Hypot(nx, ny) - 1.0) * scale
	}
}

func tsqnxPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 1.0
	period := basePeriod
	if period < 1 {
		period = 1
	}
	for i := 0; i < octaves; i++ {
		sum += amp * tsqnxPeriodicNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	return sum / ampSum
}

func tsqnxPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := tsqnxWrap01(u) * pf
	y := tsqnxWrap01(v) * pf
	x0 := int(math.Floor(x)) % period
	y0 := int(math.Floor(y)) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tsqnxHash2(uint64(x0), uint64(y0), seed)
	n10 := tsqnxHash2(uint64(x1), uint64(y0), seed)
	n01 := tsqnxHash2(uint64(x0), uint64(y1), seed)
	n11 := tsqnxHash2(uint64(x1), uint64(y1), seed)

	nx0 := tsqnxLerp(n00, n10, sx)
	nx1 := tsqnxLerp(n01, n11, sx)
	return tsqnxLerp(nx0, nx1, sy)
}

func tsqnxHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tsqnxHash2(x, y, seed uint64) float64 {
	return tsqnxHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

// tsqnxHueShiftRGB rotates an RGB color's hue by shift (in turns, 0..1) using Rodrigues rotation around (1,1,1).
func tsqnxHueShiftRGB(c tsqnxRGB, shift float64) tsqnxRGB {
	if math.Abs(shift) < 1e-6 {
		return c
	}
	angle := shift * 2.0 * math.Pi
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)
	k := 1.0 / 3.0
	sqrtK := math.Sqrt(k)

	// Matrix for rotation around (1,1,1)/sqrt(3).
	oneMinusC := 1.0 - cosA
	r := c.r*(cosA+oneMinusC*k) + c.g*(oneMinusC*k-sqrtK*sinA) + c.b*(oneMinusC*k+sqrtK*sinA)
	g := c.r*(oneMinusC*k+sqrtK*sinA) + c.g*(cosA+oneMinusC*k) + c.b*(oneMinusC*k-sqrtK*sinA)
	b := c.r*(oneMinusC*k-sqrtK*sinA) + c.g*(oneMinusC*k+sqrtK*sinA) + c.b*(cosA+oneMinusC*k)
	return tsqnxRGB{
		r: tsqnxClamp01(r),
		g: tsqnxClamp01(g),
		b: tsqnxClamp01(b),
	}
}

func tsqnxSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += tsqnxRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tsqnxRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tsqnxRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tsqnxWritePNG(path string, img image.Image) error {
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

func tsqnxWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tsqnxWrapDelta(d float64) float64 {
	for d > 0.5 {
		d -= 1.0
	}
	for d < -0.5 {
		d += 1.0
	}
	return d
}

func tsqnxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsqnxLerpRGB(a, b tsqnxRGB, t float64) tsqnxRGB {
	return tsqnxRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsqnxScaleRGB(c tsqnxRGB, s float64) tsqnxRGB {
	return tsqnxRGB{
		r: tsqnxClamp01(c.r * s),
		g: tsqnxClamp01(c.g * s),
		b: tsqnxClamp01(c.b * s),
	}
}

func tsqnxSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsqnxClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tsqnxClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsqnxToByte(v float64) uint8 {
	v = tsqnxClamp01(v)
	return uint8(math.Round(v * 255.0))
}
