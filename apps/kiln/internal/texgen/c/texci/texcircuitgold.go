package texci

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
	tcrglDefaultStyle  = "pcb"
	tcrglDefaultSize   = 512
	tcrglMinSize       = 16
	tcrglMaxSize       = 4096
	tcrglDefaultRepeat = 3
	tcrglMinRepeat     = 1
	tcrglMaxRepeat     = 32
	tcrglDefaultWear   = 0.15
	tcrglDefaultSeed   = int64(42)

	tcrglDirN uint8 = 1 << 0
	tcrglDirE uint8 = 1 << 1
	tcrglDirS uint8 = 1 << 2
	tcrglDirW uint8 = 1 << 3
)

var tcrglStyleNames = []string{"pcb", "server", "cyber"}

// tcrglBoardStyles maps the circuit board styles drawn by tcrcbSynthesize to their tcrcbLookupStyle names; its cyber is cyberboard here, beside the gold cyber.
var tcrglBoardStyles = map[string]string{"motherboard": "motherboard", "cyberboard": "cyber", "vintage": "vintage"}

// tcrglBoardStyleNames lists the board styles in the order -style's help gives them.
var tcrglBoardStyleNames = []string{"motherboard", "cyberboard", "vintage"}

var TexcircuitgoldCommand = &clikit.Command{
	Name:    "texcircuitgold",
	Summary: "Synthesize seamless procedural gold-trace emerald PCB, matte-black server motherboard, cyberpunk glowing microcircuit wafer, and solder-mask circuit board PBR textures",
	Define:  tcrglDefine,
}

type tcrglRGB struct {
	r, g, b float64
}

type tcrglOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tcrglRGB
	Wear    float64
	Seed    int64
}

type tcrglOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tcrglReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tcrglOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tcrglResult struct {
	clikit.Result
	*tcrglReport
	// Board is the report of a board style's maps, which takes the place of the gold report.
	Board *tcrcbReport `json:"board,omitempty"`
}

type tcrglMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tcrglReport
}

type tcrglPalette struct {
	substrateDark  tcrglRGB
	substrateLight tcrglRGB
	subTrace       tcrglRGB
	tracePrimary   tcrglRGB
	traceHighlight tcrglRGB
	traceSecondary tcrglRGB
	padGold        tcrglRGB
	drillHole      tcrglRGB
	chipBody       tcrglRGB
	chipLid        tcrglRGB
	chipPin        tcrglRGB
	smdBody        tcrglRGB
	smdCap         tcrglRGB
	silkscreen     tcrglRGB
	glowColor      tcrglRGB
	wearTint       tcrglRGB
	baseRough      float64
	traceRough     float64
	chipRough      float64
	lidRough       float64
	normalStrength float64
	aoStrength     float64
}

type tcrglPackage struct {
	x0, y0   int
	w, h     int
	kind     uint8
	pinSide  uint8
	hash     uint64
	hasLid   bool
	octCore  bool
	pinCount int
}

type tcrglCell struct {
	pkgIdx     int
	ports      uint8
	lanes      uint8
	traceKind  uint8
	subPorts   uint8
	hasVia     bool
	viaLarge   bool
	smdKind    uint8 // 0=none, 1=horiz single, 2=vert single, 3=horiz bank, 4=vert bank
	silkKind   uint8 // 0=none, 1=fiducial, 2=ticks, 3=corner bracket
	cellHash   uint64
	toneJitter float64
}

type tcrglBoard struct {
	style    string
	grid     int
	cells    []tcrglCell
	packages []tcrglPackage
	seed     int64
}

type tcrglRNG struct {
	state uint64
}

func tcrglNewRNG(seed uint64) *tcrglRNG {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &tcrglRNG{state: seed}
}

func (r *tcrglRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tcrglRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) * (1.0 / float64(uint64(1)<<53))
}

func (r *tcrglRNG) nextIntn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func tcrglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output `directory` (writes albedo.png, normal.png, roughness.png, ao.png, height.png) or .png file prefix (required)")
	fs.StringVar(&style, "style", tcrglDefaultStyle, "circuit board `style` ("+strings.Join(slices.Concat(tcrglStyleNames, tcrglBoardStyleNames), ", ")+"); the solder-mask board styles "+strings.Join(tcrglBoardStyleNames, ", ")+" default to -repeat 2 (1..16) and a per-style -wear, and a non-directory -o is a prefix for <prefix>_albedo.png and the other maps")
	size := clikit.SizeVar(fs, tcrglDefaultSize, tcrglMinSize, tcrglMaxSize)
	fs.IntVar(&repeat, "repeat", tcrglDefaultRepeat, fmt.Sprintf("circuit pattern `repeats` across the tile (%d..%d)", tcrglMinRepeat, tcrglMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color override for substrate or conduit palette, or a board style's solder mask")
	fs.Float64Var(&wear, "wear", tcrglDefaultWear, "surface scuffing, flux patina, tarnish, and dust `amount` (0..1)")
	fs.Int64Var(&seed, "seed", tcrglDefaultSeed, "deterministic integer `seed` for trace routing, IC layout, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex circuitgold takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex circuitgold requires -o <directory>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if board, ok := tcrglBoardStyles[style]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			if !set["repeat"] {
				repeat = tcrcbDefaultRepeat
			}
			return tcrcbRun(a, set, out, style, board, size, repeat, tint, wear, seed, asJSON)
		}
		if !tcrglIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(slices.Concat(tcrglStyleNames, tcrglBoardStyleNames), ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcrglMinRepeat || repeat > tcrglMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrglMinRepeat, tcrglMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcrglOptions{
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Wear:   wear,
			Seed:   seed,
		}
		if strings.TrimSpace(tint) != "" {
			rgb, canonical, err := tcrglParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			opts.Tint = canonical
			opts.HasTint = true
			opts.TintRGB = rgb
		}

		maps := tcrglSynthesize(opts)
		paths := tcrglResolveOutputs(out)
		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.Albedo, maps.albedo},
			{paths.Normal, maps.normal},
			{paths.Roughness, maps.roughness},
			{paths.AO, maps.ao},
			{paths.Height, maps.height},
		}
		for _, item := range toWrite {
			if err := tcrglWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		maps.report.Out = out
		maps.report.Maps = paths

		doc := tcrglResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcircuitgold"},
			tcrglReport: &maps.report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.Albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.report.MeanLuminance, maps.report.MeanRoughness, maps.report.MeanAO, maps.report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrglIsValidStyle(s string) bool {
	for _, v := range tcrglStyleNames {
		if s == v {
			return true
		}
	}
	return false
}

func tcrglParseHexColor(s string) (tcrglRGB, string, error) {
	clean := strings.TrimSpace(s)
	clean = strings.TrimPrefix(clean, "#")
	if len(clean) != 6 {
		return tcrglRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	val, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return tcrglRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return tcrglRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func tcrglResolveOutputs(out string) tcrglOutputs {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return tcrglOutputs{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}
	}
	return tcrglOutputs{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}
}

func tcrglWritePNG(path string, img image.Image) error {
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

func tcrglStylePalette(style string, hasTint bool, tint tcrglRGB) tcrglPalette {
	var p tcrglPalette
	switch style {
	case "server":
		p = tcrglPalette{
			substrateDark:  tcrglRGB{0.065, 0.072, 0.085},
			substrateLight: tcrglRGB{0.115, 0.125, 0.145},
			subTrace:       tcrglRGB{0.145, 0.158, 0.180},
			tracePrimary:   tcrglRGB{0.680, 0.720, 0.770}, // silver bus
			traceHighlight: tcrglRGB{0.890, 0.920, 0.960},
			traceSecondary: tcrglRGB{0.810, 0.650, 0.270}, // gold bus accent
			padGold:        tcrglRGB{0.840, 0.680, 0.290},
			drillHole:      tcrglRGB{0.025, 0.028, 0.032},
			chipBody:       tcrglRGB{0.105, 0.118, 0.138},
			chipLid:        tcrglRGB{0.580, 0.620, 0.670}, // brushed IHS nickel/aluminum
			chipPin:        tcrglRGB{0.780, 0.810, 0.850},
			smdBody:        tcrglRGB{0.560, 0.390, 0.220}, // MLCC tan ceramic
			smdCap:         tcrglRGB{0.800, 0.830, 0.870},
			silkscreen:     tcrglRGB{0.680, 0.710, 0.750},
			glowColor:      tcrglRGB{0.780, 0.840, 0.900},
			wearTint:       tcrglRGB{0.260, 0.265, 0.275},
			baseRough:      0.66,
			traceRough:     0.21,
			chipRough:      0.56,
			lidRough:       0.26,
			normalStrength: 2.35,
			aoStrength:     0.58,
		}
		if hasTint {
			p.substrateDark = tcrglLerpRGB(p.substrateDark, tcrglScaleRGB(tint, 0.35), 0.65)
			p.substrateLight = tcrglLerpRGB(p.substrateLight, tcrglScaleRGB(tint, 0.55), 0.65)
			p.subTrace = tcrglLerpRGB(p.subTrace, tcrglScaleRGB(tint, 0.65), 0.50)
			p.chipLid = tcrglLerpRGB(p.chipLid, tcrglLerpRGB(tint, tcrglRGB{0.85, 0.87, 0.90}, 0.55), 0.45)
		}
	case "cyber":
		p = tcrglPalette{
			substrateDark:  tcrglRGB{0.030, 0.042, 0.068}, // dark obsidian silicon
			substrateLight: tcrglRGB{0.065, 0.090, 0.135},
			subTrace:       tcrglRGB{0.085, 0.165, 0.245},
			tracePrimary:   tcrglRGB{0.100, 0.880, 0.980}, // luminous cyan conduit
			traceHighlight: tcrglRGB{0.620, 0.980, 1.000},
			traceSecondary: tcrglRGB{0.910, 0.710, 0.260}, // brushed nanotech gold
			padGold:        tcrglRGB{0.930, 0.740, 0.300},
			drillHole:      tcrglRGB{0.020, 0.030, 0.050},
			chipBody:       tcrglRGB{0.075, 0.095, 0.130}, // dark titanium octagon
			chipLid:        tcrglRGB{0.160, 0.210, 0.280},
			chipPin:        tcrglRGB{0.920, 0.730, 0.280},
			smdBody:        tcrglRGB{0.110, 0.145, 0.200},
			smdCap:         tcrglRGB{0.880, 0.700, 0.280},
			silkscreen:     tcrglRGB{0.250, 0.780, 0.900},
			glowColor:      tcrglRGB{0.080, 0.860, 1.000},
			wearTint:       tcrglRGB{0.220, 0.270, 0.340},
			baseRough:      0.16, // glossy glass passivation coat
			traceRough:     0.10,
			chipRough:      0.24,
			lidRough:       0.14,
			normalStrength: 2.20,
			aoStrength:     0.52,
		}
		if hasTint {
			p.tracePrimary = tcrglLerpRGB(p.tracePrimary, tint, 0.80)
			p.traceHighlight = tcrglLerpRGB(tint, tcrglRGB{1.0, 1.0, 1.0}, 0.45)
			p.glowColor = tcrglLerpRGB(p.glowColor, tint, 0.82)
			p.silkscreen = tcrglLerpRGB(p.silkscreen, tint, 0.60)
			p.subTrace = tcrglLerpRGB(p.subTrace, tcrglScaleRGB(tint, 0.40), 0.55)
		}
	default: // "pcb"
		p = tcrglPalette{
			substrateDark:  tcrglRGB{0.032, 0.255, 0.135}, // classic emerald solder mask
			substrateLight: tcrglRGB{0.068, 0.385, 0.215},
			subTrace:       tcrglRGB{0.115, 0.465, 0.255}, // tented copper under mask
			tracePrimary:   tcrglRGB{0.845, 0.655, 0.220}, // gold-plated copper trace
			traceHighlight: tcrglRGB{0.975, 0.855, 0.445},
			traceSecondary: tcrglRGB{0.780, 0.585, 0.195},
			padGold:        tcrglRGB{0.910, 0.730, 0.275},
			drillHole:      tcrglRGB{0.028, 0.038, 0.030},
			chipBody:       tcrglRGB{0.082, 0.090, 0.102}, // matte-black epoxy IC
			chipLid:        tcrglRGB{0.125, 0.135, 0.150},
			chipPin:        tcrglRGB{0.830, 0.845, 0.865}, // tinned/gold gull-wing leads
			smdBody:        tcrglRGB{0.140, 0.145, 0.160},
			smdCap:         tcrglRGB{0.860, 0.720, 0.320},
			silkscreen:     tcrglRGB{0.910, 0.925, 0.895}, // crisp white silkscreen
			glowColor:      tcrglRGB{0.845, 0.655, 0.220},
			wearTint:       tcrglRGB{0.340, 0.335, 0.255}, // rosin flux / dust patina
			baseRough:      0.32,
			traceRough:     0.17,
			chipRough:      0.62,
			lidRough:       0.54,
			normalStrength: 2.30,
			aoStrength:     0.56,
		}
		if hasTint {
			p.substrateDark = tcrglScaleRGB(tint, 0.58)
			p.substrateLight = tcrglClampRGB(tcrglLerpRGB(tint, tcrglRGB{0.95, 0.95, 0.95}, 0.12))
			p.subTrace = tcrglClampRGB(tcrglLerpRGB(p.substrateLight, p.tracePrimary, 0.28))
		}
	}
	return p
}

func tcrglBuildBoard(style string, repeat int, seed int64) *tcrglBoard {
	cellsPerRepeat := 8
	if style == "server" {
		cellsPerRepeat = 10
	}
	g := repeat * cellsPerRepeat
	if g < 8 {
		g = 8
	}

	styleSalt := uint64(0x1111111111111111)
	if style == "server" {
		styleSalt = 0x2222222222222222
	} else if style == "cyber" {
		styleSalt = 0x3333333333333333
	}
	rng := tcrglNewRNG(uint64(seed)*0x9e3779b97f4a7c15 ^ styleSalt ^ uint64(g)*0x517cc1b727220a95)

	board := &tcrglBoard{
		style: style,
		grid:  g,
		cells: make([]tcrglCell, g*g),
		seed:  seed,
	}
	for i := range board.cells {
		h := rng.nextU64()
		board.cells[i] = tcrglCell{
			pkgIdx:     -1,
			cellHash:   h,
			toneJitter: float64(h&0xFFFF)/65535.0 - 0.5,
		}
	}

	// 1. Place IC / BGA / Octagonal Hub packages on the periodic torus.
	targetPkgs := (g * g) / 28
	if style == "server" {
		targetPkgs = (g * g) / 34
	}
	if targetPkgs < 2 {
		targetPkgs = 2
	}
	attempts := targetPkgs * 14
	for a := 0; a < attempts && len(board.packages) < targetPkgs; a++ {
		var w, h int
		switch style {
		case "server":
			pick := rng.nextIntn(4)
			switch pick {
			case 0:
				w, h = 3, 3
			case 1:
				w, h = 4, 3
			case 2:
				w, h = 3, 4
			default:
				w, h = 2, 2
			}
		case "cyber":
			if rng.nextIntn(3) == 0 {
				w, h = 3, 3
			} else {
				w, h = 2, 2
			}
		default: // pcb
			pick := rng.nextIntn(4)
			switch pick {
			case 0:
				w, h = 3, 2
			case 1:
				w, h = 2, 3
			case 2:
				w, h = 2, 2
			default:
				w, h = 3, 3
			}
		}
		if w >= g-2 || h >= g-2 {
			w, h = 2, 2
		}
		x0 := rng.nextIntn(g)
		y0 := rng.nextIntn(g)

		// Ensure 1-cell routing margin around every package on the torus.
		blocked := false
		for dy := -1; dy <= h && !blocked; dy++ {
			for dx := -1; dx <= w; dx++ {
				cx := tcrglWrapIdx(x0+dx, g)
				cy := tcrglWrapIdx(y0+dy, g)
				if board.cells[cy*g+cx].pkgIdx >= 0 {
					blocked = true
					break
				}
			}
		}
		if blocked {
			continue
		}

		idx := len(board.packages)
		pkg := tcrglPackage{
			x0:       x0,
			y0:       y0,
			w:        w,
			h:        h,
			kind:     uint8(rng.nextIntn(3)),
			pinSide:  uint8(rng.nextIntn(4)),
			hash:     rng.nextU64(),
			hasLid:   style == "server" && (w >= 3 || h >= 3),
			octCore:  style == "cyber",
			pinCount: 4 + rng.nextIntn(3),
		}
		board.packages = append(board.packages, pkg)
		for dy := 0; dy < h; dy++ {
			for dx := 0; dx < w; dx++ {
				cx := tcrglWrapIdx(x0+dx, g)
				cy := tcrglWrapIdx(y0+dy, g)
				board.cells[cy*g+cx].pkgIdx = idx
			}
		}
	}

	// 2. Route deterministic 45-degree chamfered traces & multi-lane buses.
	dirs := [4][3]int{
		{0, -1, int(tcrglDirN)},
		{1, 0, int(tcrglDirE)},
		{0, 1, int(tcrglDirS)},
		{-1, 0, int(tcrglDirW)},
	}
	opp := [4]uint8{tcrglDirS, tcrglDirW, tcrglDirN, tcrglDirE}

	numTraces := (g * g) / 4
	if style == "server" {
		numTraces = (g * g) / 3
	}
	for t := 0; t < numTraces; t++ {
		sx := rng.nextIntn(g)
		sy := rng.nextIntn(g)
		if board.cells[sy*g+sx].pkgIdx >= 0 {
			continue
		}
		dir := rng.nextIntn(4)
		lanes := uint8(1)
		traceKind := uint8(0)
		switch style {
		case "server":
			if rng.nextFloat() < 0.55 {
				lanes = 3
			} else if rng.nextFloat() < 0.85 {
				lanes = 2
			}
			if rng.nextFloat() < 0.30 {
				traceKind = 1 // gold accent bus
			}
		case "cyber":
			if rng.nextFloat() < 0.35 {
				lanes = 2
			}
			if rng.nextFloat() < 0.42 {
				traceKind = 1 // gold conduit
			}
		default: // pcb
			if rng.nextFloat() < 0.38 {
				lanes = 2
			} else if rng.nextFloat() < 0.50 {
				lanes = 3
			}
			if rng.nextFloat() < 0.25 {
				traceKind = 1
			}
		}

		steps := 3 + rng.nextIntn(g/2+3)
		cx, cy := sx, sy
		board.cells[cy*g+cx].hasVia = true
		if rng.nextFloat() < 0.25 {
			board.cells[cy*g+cx].viaLarge = true
		}
		if board.cells[cy*g+cx].lanes < lanes {
			board.cells[cy*g+cx].lanes = lanes
			board.cells[cy*g+cx].traceKind = traceKind
		}

		straightRun := 0
		for s := 0; s < steps; s++ {
			// Bias toward straight runs with crisp 90-degree turns (rendered with 45-deg chamfers).
			if straightRun >= 2 && rng.nextFloat() < 0.35 {
				if rng.nextIntn(2) == 0 {
					dir = (dir + 1) & 3
				} else {
					dir = (dir + 3) & 3
				}
				straightRun = 0
			}
			nx := tcrglWrapIdx(cx+dirs[dir][0], g)
			ny := tcrglWrapIdx(cy+dirs[dir][1], g)
			nextCell := &board.cells[ny*g+nx]
			if nextCell.pkgIdx >= 0 || tcrglPopcount4(nextCell.ports) >= 2 {
				// Try turning once before terminating.
				turned := false
				for _, turn := range [2]int{1, 3} {
					td := (dir + turn) & 3
					tx := tcrglWrapIdx(cx+dirs[td][0], g)
					ty := tcrglWrapIdx(cy+dirs[td][1], g)
					tc := &board.cells[ty*g+tx]
					if tc.pkgIdx < 0 && tcrglPopcount4(tc.ports) < 2 {
						dir = td
						nx, ny = tx, ty
						nextCell = tc
						turned = true
						straightRun = 0
						break
					}
				}
				if !turned {
					board.cells[cy*g+cx].hasVia = true
					break
				}
			}

			curCell := &board.cells[cy*g+cx]
			curCell.ports |= uint8(dirs[dir][2])
			nextCell.ports |= opp[dir]
			if curCell.lanes < lanes {
				curCell.lanes = lanes
				curCell.traceKind = traceKind
			}
			if nextCell.lanes < lanes {
				nextCell.lanes = lanes
				nextCell.traceKind = traceKind
			}
			cx, cy = nx, ny
			straightRun++
		}
		board.cells[cy*g+cx].hasVia = true
	}

	// 3. Add secondary subsurface copper / etched wafer traces, SMD banks, and silkscreen markings.
	for y := 0; y < g; y++ {
		for x := 0; x < g; x++ {
			c := &board.cells[y*g+x]
			if c.pkgIdx >= 0 {
				continue
			}
			// Ensure dead-end or single-port traces always end on a solder pad/via.
			pc := tcrglPopcount4(c.ports)
			if pc == 1 || pc >= 3 {
				c.hasVia = true
			}
			// Subtle subsurface/under-mask routing on empty or lightly routed cells.
			if pc == 0 && rng.nextFloat() < 0.36 {
				if rng.nextIntn(2) == 0 {
					c.subPorts = tcrglDirN | tcrglDirS
				} else {
					c.subPorts = tcrglDirE | tcrglDirW
				}
			}
			// Check if adjacent to a package (great spot for SMD decoupling capacitors).
			adjPkg := false
			for d := 0; d < 4; d++ {
				nx := tcrglWrapIdx(x+dirs[d][0], g)
				ny := tcrglWrapIdx(y+dirs[d][1], g)
				if board.cells[ny*g+nx].pkgIdx >= 0 {
					adjPkg = true
					break
				}
			}
			if pc == 0 && !c.hasVia {
				smdProb := 0.24
				if style == "server" {
					smdProb = 0.42
					if adjPkg {
						smdProb = 0.72
					}
				} else if style == "cyber" {
					smdProb = 0.22
				}
				if rng.nextFloat() < smdProb {
					if style == "server" && rng.nextFloat() < 0.65 {
						c.smdKind = uint8(3 + rng.nextIntn(2)) // dense capacitor bank
					} else {
						c.smdKind = uint8(1 + rng.nextIntn(2)) // single SMD
					}
				} else if rng.nextFloat() < 0.35 {
					c.silkKind = uint8(1 + rng.nextIntn(3))
				} else if rng.nextFloat() < 0.30 {
					c.hasVia = true
					c.viaLarge = rng.nextFloat() < 0.20
				}
			}
		}
	}

	return board
}

func tcrglSynthesize(opts tcrglOptions) tcrglMaps {
	width, height := opts.Width, opts.Height
	pal := tcrglStylePalette(opts.Style, opts.HasTint, opts.TintRGB)
	board := tcrglBuildBoard(opts.Style, opts.Repeat, opts.Seed)

	nPix := width * height
	albedoBuf := make([]tcrglRGB, nPix)
	heightBuf := make([]float64, nPix)
	roughBuf := make([]float64, nPix)
	baseAOBuf := make([]float64, nPix)

	g := float64(board.grid)
	pxCell := g / float64(min(width, height)) // size of 1 pixel in grid-cell units for crisp anti-aliasing

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)
			idx := y*width + x
			col, h, r, ao := tcrglEvalPixel(board, pal, opts, u, v, pxCell)
			albedoBuf[idx] = col
			heightBuf[idx] = h
			roughBuf[idx] = r
			baseAOBuf[idx] = ao
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	normalImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	aoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	heightImg := image.NewNRGBA(image.Rect(0, 0, width, height))

	// Normalize height scaling relative to resolution so normal strength stays consistent across sizes.
	normScaleX := pal.normalStrength * (float64(width) / 256.0)
	if normScaleX < 0.9 {
		normScaleX = 0.9
	}
	if normScaleX > 6.5 {
		normScaleX = 6.5
	}
	normScaleY := pal.normalStrength * (float64(height) / 256.0)
	if normScaleY < 0.9 {
		normScaleY = 0.9
	}
	if normScaleY > 6.5 {
		normScaleY = 6.5
	}

	aoRadius1 := 1
	aoRadius2 := int(math.Max(2, math.Round(float64(min(width, height))/128.0)))
	aoDirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < height; y++ {
		ym := tcrglWrapIdx(y-1, height)
		yp := tcrglWrapIdx(y+1, height)
		for x := 0; x < width; x++ {
			xm := tcrglWrapIdx(x-1, width)
			xp := tcrglWrapIdx(x+1, width)
			idx := y*width + x

			// Periodic 3x3 Sobel gradient for tangent-space normal map.
			hTL := heightBuf[ym*width+xm]
			hT := heightBuf[ym*width+x]
			hTR := heightBuf[ym*width+xp]
			hL := heightBuf[y*width+xm]
			hC := heightBuf[idx]
			hR := heightBuf[y*width+xp]
			hBL := heightBuf[yp*width+xm]
			hB := heightBuf[yp*width+x]
			hBR := heightBuf[yp*width+xp]

			gx := (hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)
			gy := (hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)

			nx := -gx * normScaleX
			ny := -gy * normScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Periodic multi-radius height-cavity AO.
			var occ float64
			for _, d := range aoDirs {
				x1 := tcrglWrapIdx(x+d[0]*aoRadius1, width)
				y1 := tcrglWrapIdx(y+d[1]*aoRadius1, height)
				dh1 := heightBuf[y1*width+x1] - hC
				if dh1 > 0 {
					occ += math.Min(dh1*2.4, 0.35)
				}
				x2 := tcrglWrapIdx(x+d[0]*aoRadius2, width)
				y2 := tcrglWrapIdx(y+d[1]*aoRadius2, height)
				dh2 := heightBuf[y2*width+x2] - hC
				if dh2 > 0 {
					occ += math.Min(dh2*1.6, 0.25)
				}
			}
			cavityAO := tcrglClamp01(1.0 - (occ/16.0)*pal.aoStrength*2.2)
			aoVal := tcrglClamp01(baseAOBuf[idx] * (0.45 + 0.55*cavityAO))
			if aoVal < 0.10 {
				aoVal = 0.10
			}

			col := tcrglClampRGB(albedoBuf[idx])
			rVal := tcrglClamp01(roughBuf[idx])
			hVal := tcrglClamp01(hC)

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += rVal
			sumAO += aoVal

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrglToByte(col.r),
				G: tcrglToByte(col.g),
				B: tcrglToByte(col.b),
				A: 255,
			})
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrglToByte(nx*0.5 + 0.5),
				G: tcrglToByte(-ny*0.5 + 0.5),
				B: tcrglToByte(nz*0.5 + 0.5),
				A: 255,
			})
			rb := tcrglToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			ab := tcrglToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			hb := tcrglToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
		}
	}

	invN := 1.0 / float64(nPix)
	seamDiff := tcrglSeamlessEdgeDiff(albedoImg)

	maps := tcrglMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report: tcrglReport{
			Style:            opts.Style,
			Resolution:       [2]int{width, height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    sumLuma * invN,
			MeanRoughness:    sumRough * invN,
			MeanAO:           sumAO * invN,
			SeamlessEdgeDiff: seamDiff,
		},
	}
	if width == height {
		maps.report.Size = width
	}
	return maps
}

func tcrglEvalPixel(board *tcrglBoard, pal tcrglPalette, opts tcrglOptions, u, v, px float64) (tcrglRGB, float64, float64, float64) {
	g := board.grid
	gf := float64(g)
	gx := u * gf
	gy := v * gf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)
	cx := tcrglWrapIdx(ix, g)
	cy := tcrglWrapIdx(iy, g)
	cell := &board.cells[cy*g+cx]

	seedU := uint64(opts.Seed) * 0x9e3779b97f4a7c15
	aa := math.Max(px*0.85, 0.008)

	// 1. Base substrate (woven FR-4 fiberglass for PCB, matte ground plane for server, etched obsidian silicon for cyber).
	nMacro := tcrglPeriodicFBM(u, v, opts.Repeat*2, 3, seedU^0x101)
	nMicro := tcrglPeriodicFBM(u, v, opts.Repeat*12, 2, seedU^0x202)
	weaveFreq := float64(g * 4)
	weaveX := 0.5 + 0.5*math.Sin(u*2*math.Pi*weaveFreq)
	weaveY := 0.5 + 0.5*math.Sin(v*2*math.Pi*weaveFreq)
	weave := 0.5 * (weaveX*0.6 + weaveY*0.4 + math.Sin((u+v)*2*math.Pi*weaveFreq*0.5)*0.25)

	col := tcrglLerpRGB(pal.substrateDark, pal.substrateLight, tcrglClamp01(0.28+0.42*nMacro+0.18*weave))
	height := 0.24 + 0.015*weave + 0.012*(nMacro-0.5)
	rough := pal.baseRough + 0.05*(nMicro-0.5) + 0.025*(1.0-weave)
	ao := 0.96 - 0.04*(1.0-weave)

	if opts.Style == "cyber" {
		// Subtle etched diagonal/hexagonal silicon wafer die-grid beneath glass passivation coat.
		dieX := math.Abs(math.Mod(gx*2.0+0.5, 1.0) - 0.5)
		dieY := math.Abs(math.Mod(gy*2.0+0.5, 1.0) - 0.5)
		dieLine := 1.0 - tcrglSmoothstep(0.015, 0.015+aa*1.5, math.Min(dieX, dieY))
		col = tcrglLerpRGB(col, pal.subTrace, dieLine*0.30)
		height -= dieLine * 0.012
		rough += dieLine * 0.04
	}

	// 2. Subsurface tented copper / etched sub-traces.
	if cell.subPorts != 0 {
		dSub := tcrglEvalTraceDist(fx, fy, cell.subPorts, 1)
		subMask := 1.0 - tcrglSmoothstep(0.08, 0.08+aa*1.4, dSub)
		if subMask > 0.001 {
			col = tcrglLerpRGB(col, pal.subTrace, subMask*0.72)
			height += subMask * 0.024
			rough = tcrglLerp(rough, pal.baseRough*0.88, subMask*0.5)
		}
	}

	// 3. Silkscreen markings (white on PCB, technical gray on server, cyan micro-etched on cyber).
	if cell.silkKind != 0 && cell.pkgIdx < 0 {
		dSilk := tcrglEvalSilkDist(fx, fy, cell.silkKind)
		silkMask := 1.0 - tcrglSmoothstep(0.026, 0.026+aa*1.1, dSilk)
		if silkMask > 0.001 {
			col = tcrglLerpRGB(col, pal.silkscreen, silkMask*0.92)
			height = tcrglLerp(height, 0.285, silkMask*0.85)
			rough = tcrglLerp(rough, 0.46, silkMask*0.85)
		}
	}

	// 4. Primary 45-degree chamfered traces & multi-lane parallel buses.
	if cell.ports != 0 {
		dTrace := tcrglEvalTraceDist(fx, fy, cell.ports, cell.lanes)
		halfW := 0.082
		if cell.lanes == 2 {
			halfW = 0.052
		} else if cell.lanes >= 3 {
			halfW = 0.036
		}
		if opts.Style == "server" {
			halfW *= 0.88
		}
		traceMask := 1.0 - tcrglSmoothstep(halfW-aa*0.6, halfW+aa*0.9, dTrace)
		bevel := 1.0 - tcrglSmoothstep(0.0, halfW, dTrace)

		// Subtle optical bloom for cyber conduits; subtle solder-mask halo AO for PCB/server.
		if opts.Style == "cyber" {
			glow := math.Exp(-dTrace * 6.8)
			glowCol := pal.glowColor
			if cell.traceKind == 1 {
				glowCol = pal.traceSecondary
			}
			col = tcrglClampRGB(tcrglAddRGB(col, tcrglScaleRGB(glowCol, glow*0.42)))
		} else {
			halo := (1.0 - tcrglSmoothstep(halfW, halfW+0.055, dTrace)) * (1.0 - traceMask)
			ao -= halo * 0.14
		}

		if traceMask > 0.001 {
			baseTraceCol := pal.tracePrimary
			if cell.traceKind == 1 {
				baseTraceCol = pal.traceSecondary
			}
			// Brushed metallic micro-shimmer along the trace.
			brush := 0.5 + 0.5*math.Sin((u*31.0+v*17.0)*2*math.Pi+nMicro*3.0)
			tCol := tcrglLerpRGB(baseTraceCol, pal.traceHighlight, 0.22*bevel+0.18*brush+0.08*cell.toneJitter)
			col = tcrglLerpRGB(col, tCol, traceMask)
			height = tcrglLerp(height, 0.34+0.065*bevel, traceMask)
			rough = tcrglLerp(rough, pal.traceRough+0.04*(1.0-bevel)+0.03*(nMicro-0.5), traceMask)
			ao = tcrglLerp(ao, 0.99, traceMask*0.7)
		}
	}

	// 5. Circular gold solder pads and recessed drilled vias.
	if cell.hasVia && cell.pkgIdx < 0 {
		dx := fx - 0.5
		dy := fy - 0.5
		dist := math.Hypot(dx, dy)
		outerR := 0.205
		innerR := 0.088
		if cell.viaLarge {
			outerR = 0.275
			innerR = 0.120
		}
		if opts.Style == "server" {
			outerR *= 0.84
			innerR *= 0.84
		}
		padMask := 1.0 - tcrglSmoothstep(outerR-aa, outerR+aa, dist)
		holeMask := 1.0 - tcrglSmoothstep(innerR-aa, innerR+aa, dist)
		ringBevel := 1.0 - math.Abs((dist-(outerR+innerR)*0.5)/((outerR-innerR)*0.55))
		ringBevel = tcrglClamp01(ringBevel)

		if padMask > 0.001 {
			padCol := tcrglLerpRGB(pal.padGold, pal.traceHighlight, 0.32*ringBevel)
			if opts.Style == "cyber" && cell.traceKind == 0 {
				padCol = tcrglLerpRGB(pal.padGold, pal.glowColor, 0.28*(1.0-ringBevel))
			}
			col = tcrglLerpRGB(col, padCol, padMask)
			height = tcrglLerp(height, 0.38+0.07*ringBevel, padMask)
			rough = tcrglLerp(rough, pal.traceRough*0.92, padMask)
			ao = tcrglLerp(ao, 0.96, padMask)
		}
		if holeMask > 0.001 {
			col = tcrglLerpRGB(col, pal.drillHole, holeMask)
			height = tcrglLerp(height, 0.05, holeMask)
			rough = tcrglLerp(rough, 0.85, holeMask)
			ao = tcrglLerp(ao, 0.18, holeMask)
		}
	}

	// 6. SMD Capacitor / Resistor components and banks.
	if cell.smdKind != 0 && cell.pkgIdx < 0 {
		smdCol, smdH, smdR, smdAO, smdMask := tcrglEvalSMD(fx, fy, cell.smdKind, pal, aa)
		if smdMask > 0.001 {
			col = tcrglLerpRGB(col, smdCol, smdMask)
			height = tcrglLerp(height, smdH, smdMask)
			rough = tcrglLerp(rough, smdR, smdMask)
			ao = tcrglLerp(ao, smdAO, smdMask)
		}
	}

	// 7. IC chip packages (PCB), BGA processors with IHS lids (server), or Octagonal Nanotech Cores (cyber).
	// Check current cell or nearby package pin apron.
	pkgIdx := cell.pkgIdx
	if pkgIdx >= 0 {
		pkg := &board.packages[pkgIdx]
		// Compute local package coordinates (lx in [0, w], ly in [0, h]) with torus wrap.
		lx := float64(tcrglWrapDelta(cx-pkg.x0, g)) + fx
		ly := float64(tcrglWrapDelta(cy-pkg.y0, g)) + fy
		pCol, pH, pR, pAO, pMask := tcrglEvalPackage(pkg, opts.Style, pal, lx, ly, aa, nMicro)
		if pMask > 0.001 {
			col = tcrglLerpRGB(col, pCol, pMask)
			height = tcrglLerp(height, pH, pMask)
			rough = tcrglLerp(rough, pR, pMask)
			ao = tcrglLerp(ao, pAO, pMask)
		}
	}

	// 8. Surface wear: flux patina, micro-scratches, tarnish, dust/haze.
	if opts.Wear > 0 {
		w := opts.Wear
		patina := tcrglPeriodicFBM(u+0.13, v+0.29, opts.Repeat*3, 3, seedU^0x777)
		scratch1 := math.Abs(tcrglPeriodicNoise(u*1.0+v*0.35, v*1.0-u*0.35, opts.Repeat*14, opts.Repeat*3, seedU^0x888) - 0.5)
		scratchMask := (1.0 - tcrglSmoothstep(0.0, 0.032, scratch1)) * tcrglSmoothstep(0.45, 0.85, patina)
		smudge := tcrglSmoothstep(0.48, 0.84, patina) * w

		col = tcrglLerpRGB(col, pal.wearTint, smudge*0.30+scratchMask*w*0.22)
		rough = tcrglClamp01(rough + smudge*0.28 + scratchMask*w*0.32)
		height = tcrglClamp01(height - scratchMask*w*0.025)
		ao = tcrglClamp01(ao - smudge*0.08)
	}

	return col, height, rough, ao
}

// tcrglEvalTraceDist computes the exact distance to 45-degree chamfered traces and parallel multi-lane bus bundles inside a unit cell [0,1]^2.
func tcrglEvalTraceDist(fx, fy float64, ports, lanes uint8) float64 {
	if lanes < 1 {
		lanes = 1
	}
	if lanes > 3 {
		lanes = 3
	}

	// Lane perpendicular offsets in cell coordinates.
	var offsets [3]float64
	nLanes := int(lanes)
	switch nLanes {
	case 1:
		offsets[0] = 0.0
	case 2:
		offsets[0] = -0.115
		offsets[1] = 0.115
	default:
		offsets[0] = -0.175
		offsets[1] = 0.0
		offsets[2] = 0.175
	}

	best := 10.0

	hasN := (ports & tcrglDirN) != 0
	hasE := (ports & tcrglDirE) != 0
	hasS := (ports & tcrglDirS) != 0
	hasW := (ports & tcrglDirW) != 0
	count := tcrglPopcount4(ports)

	// Pure straight N-S or E-W bus.
	if count == 2 && hasN && hasS {
		for i := 0; i < nLanes; i++ {
			d := math.Abs(fx - (0.5 + offsets[i]))
			if d < best {
				best = d
			}
		}
		return best
	}
	if count == 2 && hasE && hasW {
		for i := 0; i < nLanes; i++ {
			d := math.Abs(fy - (0.5 + offsets[i]))
			if d < best {
				best = d
			}
		}
		return best
	}

	// Crisp 45-degree chamfered corner for 2-port L-bends (N-E, E-S, S-W, W-N).
	if count == 2 {
		// Transform (fx, fy) into canonical N-E corner where entry is top (x=0.5, y=0) and exit is right (x=1, y=0.5).
		lx, ly := fx, fy
		switch {
		case hasN && hasE:
			// already canonical
		case hasE && hasS:
			// rotate 90 CCW: (x, y) -> (y, 1-x)
			lx, ly = fy, 1.0-fx
		case hasS && hasW:
			// rotate 180
			lx, ly = 1.0-fx, 1.0-fy
		case hasW && hasN:
			// rotate 90 CW: (x, y) -> (1-y, x)
			lx, ly = 1.0-fy, fx
		}
		for i := 0; i < nLanes; i++ {
			off := offsets[i]
			// Entry vertical segment along x = 0.5 + off, from y = 0 to y = yBend
			// Exit horizontal segment along y = 0.5 - off, from x = xBend to x = 1
			// 45-degree chamfer connecting (0.5+off, yBend) to (xBend, 0.5-off)
			chamfer := 0.22 - off*0.45
			if chamfer < 0.08 {
				chamfer = 0.08
			}
			ex := 0.5 + off
			ey := 0.5 - off
			yBend := math.Max(0.04, ey-chamfer)
			xBend := math.Min(0.96, ex+chamfer)

			d1 := tcrglDistToSegment(lx, ly, ex, 0.0, ex, yBend)
			d2 := tcrglDistToSegment(lx, ly, ex, yBend, xBend, ey)
			d3 := tcrglDistToSegment(lx, ly, xBend, ey, 1.0, ey)
			d := math.Min(d1, math.Min(d2, d3))
			if d < best {
				best = d
			}
		}
		return best
	}

	// Single-port stubs or 3/4-way junctions: route lanes to center.
	for i := 0; i < nLanes; i++ {
		off := offsets[i]
		if hasN {
			d := tcrglDistToSegment(fx, fy, 0.5+off, 0.0, 0.5+off*0.35, 0.5)
			if d < best {
				best = d
			}
		}
		if hasS {
			d := tcrglDistToSegment(fx, fy, 0.5+off, 1.0, 0.5+off*0.35, 0.5)
			if d < best {
				best = d
			}
		}
		if hasW {
			d := tcrglDistToSegment(fx, fy, 0.0, 0.5+off, 0.5, 0.5+off*0.35)
			if d < best {
				best = d
			}
		}
		if hasE {
			d := tcrglDistToSegment(fx, fy, 1.0, 0.5+off, 0.5, 0.5+off*0.35)
			if d < best {
				best = d
			}
		}
	}
	return best
}

func tcrglEvalSilkDist(fx, fy float64, kind uint8) float64 {
	dx := fx - 0.5
	dy := fy - 0.5
	switch kind {
	case 1: // Fiducial crosshair + circle
		r := math.Hypot(dx, dy)
		ring := math.Abs(r - 0.22)
		crossX := math.Max(math.Abs(dy), math.Abs(dx)-0.30)
		crossY := math.Max(math.Abs(dx), math.Abs(dy)-0.30)
		return math.Min(ring, math.Min(crossX, crossY))
	case 2: // Reference tick bars
		d1 := tcrglDistToSegment(fx, fy, 0.16, 0.22, 0.84, 0.22)
		d2 := tcrglDistToSegment(fx, fy, 0.16, 0.42, 0.56, 0.42)
		d3 := tcrglDistToSegment(fx, fy, 0.16, 0.62, 0.72, 0.62)
		return math.Min(d1, math.Min(d2, d3))
	default: // Corner courtyard brackets
		d1 := tcrglDistToSegment(fx, fy, 0.14, 0.14, 0.36, 0.14)
		d2 := tcrglDistToSegment(fx, fy, 0.14, 0.14, 0.14, 0.36)
		d3 := tcrglDistToSegment(fx, fy, 0.86, 0.86, 0.64, 0.86)
		d4 := tcrglDistToSegment(fx, fy, 0.86, 0.86, 0.86, 0.64)
		return math.Min(math.Min(d1, d2), math.Min(d3, d4))
	}
}

func tcrglEvalSMD(fx, fy float64, kind uint8, pal tcrglPalette, aa float64) (tcrglRGB, float64, float64, float64, float64) {
	// Horizontal or vertical single SMD or 3-unit capacitor bank.
	lx, ly := fx, fy
	if kind == 2 || kind == 4 {
		lx, ly = fy, fx
	}

	var bestMask float64
	var outCol tcrglRGB
	outH := 0.24
	outR := pal.baseRough
	outAO := 1.0

	if kind == 1 || kind == 2 {
		// Single SMD resistor/capacitor centered at (0.5, 0.5).
		dx := math.Abs(lx - 0.5)
		dy := math.Abs(ly - 0.5)
		dBox := tcrglDistBox(dx, dy, 0.28, 0.15)
		mask := 1.0 - tcrglSmoothstep(-aa, aa, dBox)
		if mask > 0.001 {
			isCap := dx > 0.165
			if isCap {
				outCol = pal.smdCap
				outH = 0.44
				outR = 0.20
			} else {
				outCol = pal.smdBody
				outH = 0.48
				outR = 0.42
			}
			outAO = 0.86
			bestMask = mask
		}
	} else {
		// Dense 3-capacitor MLCC bank.
		centers := [3]float64{0.24, 0.50, 0.76}
		for _, cy := range centers {
			dx := math.Abs(lx - 0.5)
			dy := math.Abs(ly - cy)
			dBox := tcrglDistBox(dx, dy, 0.26, 0.085)
			mask := 1.0 - tcrglSmoothstep(-aa, aa, dBox)
			if mask > bestMask {
				bestMask = mask
				if dx > 0.155 {
					outCol = pal.smdCap
					outH = 0.44
					outR = 0.19
				} else {
					outCol = pal.smdBody
					outH = 0.49
					outR = 0.36
				}
				outAO = 0.82
			}
		}
	}
	return outCol, outH, outR, outAO, bestMask
}

func tcrglEvalPackage(pkg *tcrglPackage, style string, pal tcrglPalette, lx, ly, aa, nMicro float64) (tcrglRGB, float64, float64, float64, float64) {
	wf := float64(pkg.w)
	hf := float64(pkg.h)
	cx := wf * 0.5
	cy := hf * 0.5
	dx := lx - cx
	dy := ly - cy
	adx := math.Abs(dx)
	ady := math.Abs(dy)

	if style == "cyber" && pkg.octCore {
		// Octagonal nanotech node junction with dark-obsidian housing, gold trim ring, and glowing cyan core.
		rad := math.Min(wf, hf)*0.5 - 0.14
		dOct := tcrglDistOctagon(adx, ady, rad)
		housingMask := 1.0 - tcrglSmoothstep(-aa, aa, dOct)

		// Optical glow aura bleeding out around the octagon.
		glowAura := math.Exp(-math.Max(dOct, 0.0) * 5.2)

		// Pin/conduit stubs along cardinal axes.
		pinDist := math.Min(
			tcrglDistBox(adx, math.Abs(math.Mod(ly, 0.5)-0.25), rad+0.12, 0.055),
			tcrglDistBox(math.Abs(math.Mod(lx, 0.5)-0.25), ady, 0.055, rad+0.12),
		)
		pinMask := (1.0 - tcrglSmoothstep(-aa, aa, pinDist)) * (1.0 - housingMask)

		if housingMask <= 0.001 && pinMask <= 0.001 && glowAura < 0.02 {
			return tcrglRGB{}, 0, 0, 1, 0
		}

		col := pal.chipBody
		h := 0.26
		r := pal.chipRough
		ao := 0.90
		mask := 0.0

		if glowAura >= 0.02 {
			col = tcrglLerpRGB(pal.substrateDark, pal.glowColor, glowAura*0.48)
			mask = math.Min(glowAura*0.65, 0.65)
		}
		if pinMask > 0.001 {
			col = tcrglLerpRGB(col, pal.chipPin, pinMask)
			h = tcrglLerp(h, 0.42, pinMask)
			r = tcrglLerp(r, 0.18, pinMask)
			mask = math.Max(mask, pinMask)
		}
		if housingMask > 0.001 {
			bevel := tcrglClamp01(-dOct / 0.14)
			bodyCol := tcrglLerpRGB(pal.chipBody, pal.chipLid, 0.35*bevel+0.15*nMicro)
			bodyH := 0.52 + 0.24*bevel
			bodyR := pal.chipRough + 0.04*(nMicro-0.5)
			bodyAO := 0.72 + 0.25*bevel

			// Concentric gold trim octagon ring.
			dGoldRing := math.Abs(tcrglDistOctagon(adx, ady, rad*0.68))
			goldMask := 1.0 - tcrglSmoothstep(0.035, 0.035+aa, dGoldRing)
			if goldMask > 0.001 {
				bodyCol = tcrglLerpRGB(bodyCol, pal.padGold, goldMask)
				bodyH = tcrglLerp(bodyH, 0.80, goldMask)
				bodyR = tcrglLerp(bodyR, 0.14, goldMask)
			}

			// Glowing inner octagonal energy core.
			dCore := tcrglDistOctagon(adx, ady, rad*0.42)
			coreMask := 1.0 - tcrglSmoothstep(-aa, aa, dCore)
			coreRing := 1.0 - tcrglSmoothstep(0.03, 0.06, math.Abs(dCore))
			if coreMask > 0.001 {
				innerGlow := tcrglClamp01(1.0 - math.Hypot(dx, dy)/(rad*0.45))
				coreCol := tcrglLerpRGB(pal.glowColor, pal.traceHighlight, 0.35+0.45*innerGlow)
				bodyCol = tcrglLerpRGB(bodyCol, coreCol, coreMask*0.92)
				bodyH = tcrglLerp(bodyH, 0.66+0.10*innerGlow, coreMask)
				bodyR = tcrglLerp(bodyR, 0.09, coreMask)
				bodyAO = tcrglLerp(bodyAO, 1.0, coreMask)
			}
			if coreRing > 0.001 {
				bodyCol = tcrglClampRGB(tcrglAddRGB(bodyCol, tcrglScaleRGB(pal.traceHighlight, coreRing*0.30)))
			}

			col = tcrglLerpRGB(col, bodyCol, housingMask)
			h = tcrglLerp(h, bodyH, housingMask)
			r = tcrglLerp(r, bodyR, housingMask)
			ao = tcrglLerp(ao, bodyAO, housingMask)
			mask = math.Max(mask, housingMask)
		}
		return col, h, r, ao, mask
	}

	// Rectangular IC package (PCB) or BGA processor with IHS lid (server).
	bodyHalfW := cx - 0.20
	bodyHalfH := cy - 0.20
	if style == "server" {
		bodyHalfW = cx - 0.14
		bodyHalfH = cy - 0.14
	}

	dBody := tcrglDistBox(adx, ady, bodyHalfW, bodyHalfH)
	bodyMask := 1.0 - tcrglSmoothstep(-aa, aa, dBody)

	// White/gray silkscreen courtyard outline outside the chip body.
	dCourt := math.Abs(tcrglDistBox(adx, ady, cx-0.06, cy-0.06))
	courtMask := (1.0 - tcrglSmoothstep(0.018, 0.018+aa, dCourt)) * (1.0 - bodyMask)

	// Metallic gull-wing lead pins around perimeter (PCB) or solder pads (server).
	pinPitch := 0.333
	pinDistH := tcrglDistBox(adx, math.Abs(math.Mod(ly+0.16, pinPitch)-pinPitch*0.5), cx-0.07, 0.052)
	pinDistV := tcrglDistBox(math.Abs(math.Mod(lx+0.16, pinPitch)-pinPitch*0.5), ady, 0.052, cy-0.07)
	// Restrict pins to within the body span along the parallel axis.
	if ady > bodyHalfH-0.08 {
		pinDistH = 10.0
	}
	if adx > bodyHalfW-0.08 {
		pinDistV = 10.0
	}
	dPin := math.Min(pinDistH, pinDistV)
	pinMask := (1.0 - tcrglSmoothstep(-aa, aa, dPin)) * (1.0 - bodyMask)

	if bodyMask <= 0.001 && pinMask <= 0.001 && courtMask <= 0.001 {
		return tcrglRGB{}, 0, 0, 1, 0
	}

	col := pal.substrateDark
	h := 0.25
	r := pal.baseRough
	ao := 0.90
	mask := 0.0

	if courtMask > 0.001 {
		col = pal.silkscreen
		h = 0.285
		r = 0.48
		ao = 0.94
		mask = courtMask * 0.88
	}
	if pinMask > 0.001 {
		col = tcrglLerpRGB(col, pal.chipPin, pinMask)
		h = tcrglLerp(h, 0.44, pinMask)
		r = tcrglLerp(r, 0.19, pinMask)
		ao = tcrglLerp(ao, 0.82, pinMask)
		mask = math.Max(mask, pinMask)
	}
	if bodyMask > 0.001 {
		bevel := tcrglClamp01(-dBody / 0.12)
		bodyCol := tcrglLerpRGB(pal.chipBody, pal.chipLid, 0.20*bevel+0.12*(nMicro-0.5))
		bodyH := 0.56 + 0.22*bevel
		bodyR := pal.chipRough + 0.05*(nMicro-0.5)
		bodyAO := 0.68 + 0.30*bevel

		if style == "server" && pkg.hasLid {
			// Brushed metallic Integrated Heat Spreader (IHS) lid in center of BGA package.
			lidHalfW := bodyHalfW * 0.72
			lidHalfH := bodyHalfH * 0.72
			dLid := tcrglDistBox(adx, ady, lidHalfW, lidHalfH)
			lidMask := 1.0 - tcrglSmoothstep(-aa, aa, dLid)
			if lidMask > 0.001 {
				lidBevel := tcrglClamp01(-dLid / 0.10)
				brushed := 0.5 + 0.5*math.Sin(ly*48.0+nMicro*4.0)
				lidCol := tcrglLerpRGB(pal.chipLid, pal.traceHighlight, 0.16*lidBevel+0.10*brushed)
				bodyCol = tcrglLerpRGB(bodyCol, lidCol, lidMask)
				bodyH = tcrglLerp(bodyH, 0.78+0.14*lidBevel, lidMask)
				bodyR = tcrglLerp(bodyR, pal.lidRough+0.04*(1.0-brushed), lidMask)
				bodyAO = tcrglLerp(bodyAO, 0.92+0.08*lidBevel, lidMask)
			}
		} else {
			// Laser-etched IC top marking stripes.
			if adx < bodyHalfW*0.62 && ady < bodyHalfH*0.28 {
				bar := math.Abs(math.Mod(dy+0.18, 0.16) - 0.08)
				if bar < 0.024 && adx < bodyHalfW*0.52 {
					bodyCol = tcrglLerpRGB(bodyCol, pal.silkscreen, 0.32)
					bodyR = tcrglLerp(bodyR, 0.45, 0.5)
				}
			}
		}

		// Pin-1 recessed circular orientation dimple in top-left corner.
		dimpleDist := math.Hypot(dx+(bodyHalfW-0.22), dy+(bodyHalfH-0.22))
		dimpleMask := 1.0 - tcrglSmoothstep(0.085-aa, 0.085+aa, dimpleDist)
		if dimpleMask > 0.001 {
			if style == "server" {
				bodyCol = tcrglLerpRGB(bodyCol, pal.padGold, dimpleMask*0.75)
			} else {
				bodyCol = tcrglLerpRGB(bodyCol, pal.drillHole, dimpleMask*0.65)
			}
			bodyH -= dimpleMask * 0.10
			bodyAO -= dimpleMask * 0.25
		}

		col = tcrglLerpRGB(col, bodyCol, bodyMask)
		h = tcrglLerp(h, bodyH, bodyMask)
		r = tcrglLerp(r, bodyR, bodyMask)
		ao = tcrglLerp(ao, bodyAO, bodyMask)
		mask = math.Max(mask, bodyMask)
	}

	return col, h, r, ao, mask
}

func tcrglDistBox(adx, ady, hx, hy float64) float64 {
	qx := adx - hx
	qy := ady - hy
	out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	in := math.Min(math.Max(qx, qy), 0)
	return out + in
}

func tcrglDistOctagon(adx, ady, r float64) float64 {
	const invSqrt2 = 0.7071067811865476
	dAxis := math.Max(adx, ady) - r
	dDiag := (adx+ady)*invSqrt2 - r*1.08
	return math.Max(dAxis, dDiag)
}

func tcrglDistToSegment(px, py, ax, ay, bx, by float64) float64 {
	vx := bx - ax
	vy := by - ay
	wx := px - ax
	wy := py - ay
	denom := vx*vx + vy*vy
	if denom <= 1e-12 {
		return math.Hypot(wx, wy)
	}
	t := (wx*vx + wy*vy) / denom
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	dx := wx - t*vx
	dy := wy - t*vy
	return math.Hypot(dx, dy)
}

func tcrglPeriodicFBM(u, v float64, baseFreq, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	freq := baseFreq
	if freq < 1 {
		freq = 1
	}
	for i := 0; i < octaves; i++ {
		sum += amp * tcrglPeriodicNoise(u, v, freq, freq, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		freq *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tcrglPeriodicNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tcrglWrapIdx(ix, freqX)
	x1 := tcrglWrapIdx(ix+1, freqX)
	y0 := tcrglWrapIdx(iy, freqY)
	y1 := tcrglWrapIdx(iy+1, freqY)

	n00 := tcrglHash2D(x0, y0, seed)
	n10 := tcrglHash2D(x1, y0, seed)
	n01 := tcrglHash2D(x0, y1, seed)
	n11 := tcrglHash2D(x1, y1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcrglHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcrglSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count float64
	for y := 0; y < h; y++ {
		iL := img.PixOffset(0, y)
		iR := img.PixOffset(w-1, y)
		sum += math.Abs(float64(img.Pix[iL])-float64(img.Pix[iR])) +
			math.Abs(float64(img.Pix[iL+1])-float64(img.Pix[iR+1])) +
			math.Abs(float64(img.Pix[iL+2])-float64(img.Pix[iR+2]))
		count += 3.0
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, 0)
		iB := img.PixOffset(x, h-1)
		sum += math.Abs(float64(img.Pix[iT])-float64(img.Pix[iB])) +
			math.Abs(float64(img.Pix[iT+1])-float64(img.Pix[iB+1])) +
			math.Abs(float64(img.Pix[iT+2])-float64(img.Pix[iB+2]))
		count += 3.0
	}
	return (sum / count) / 255.0
}

func tcrglWrapIdx(v, mod int) int {
	m := v % mod
	if m < 0 {
		m += mod
	}
	return m
}

func tcrglWrapDelta(d, mod int) int {
	m := d % mod
	if m < 0 {
		m += mod
	}
	return m
}

func tcrglPopcount4(mask uint8) int {
	c := 0
	for i := uint(0); i < 4; i++ {
		if (mask & (1 << i)) != 0 {
			c++
		}
	}
	return c
}

func tcrglSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func tcrglLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrglClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrglToByte(v float64) uint8 {
	v = tcrglClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcrglLerpRGB(a, b tcrglRGB, t float64) tcrglRGB {
	return tcrglRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrglScaleRGB(c tcrglRGB, s float64) tcrglRGB {
	return tcrglRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcrglAddRGB(a, b tcrglRGB) tcrglRGB {
	return tcrglRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func tcrglClampRGB(c tcrglRGB) tcrglRGB {
	return tcrglRGB{
		r: tcrglClamp01(c.r),
		g: tcrglClamp01(c.g),
		b: tcrglClamp01(c.b),
	}
}
