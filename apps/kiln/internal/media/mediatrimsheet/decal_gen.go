package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// DecalType names a procedural game PBR decal style.
type DecalType string

const (
	DecalCrack      DecalType = "crack"
	DecalBulletHole DecalType = "bullet-hole"
	DecalScorch     DecalType = "scorch"
	DecalVent       DecalType = "vent"
	DecalGrate      DecalType = "grate"
	DecalRivets     DecalType = "rivets"
	DecalWarning    DecalType = "warning"
	DecalRune       DecalType = "rune"
)

const (
	DefaultDecalCellSize       = 256
	DefaultDecalSeed           = int64(1)
	DefaultDecalNormalStrength = 3.0
	MinDecalCellSize           = 32
	MaxDecalCellSize           = 2048
	MaxDecalSheetEdge          = 8192
)

// DecalTypes returns all 8 supported procedural game PBR decal type names in stable order.
func DecalTypes() []string {
	return []string{
		string(DecalCrack),
		string(DecalBulletHole),
		string(DecalScorch),
		string(DecalVent),
		string(DecalGrate),
		string(DecalRivets),
		string(DecalWarning),
		string(DecalRune),
	}
}

// ParseDecalType validates and normalizes a single procedural decal type name.
func ParseDecalType(raw string) (DecalType, error) {
	t := DecalType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case DecalCrack, DecalBulletHole, DecalScorch, DecalVent,
		DecalGrate, DecalRivets, DecalWarning, DecalRune:
		return t, nil
	default:
		return "", fmt.Errorf("unknown decal type %q (want sheet or %s)", raw, strings.Join(DecalTypes(), ", "))
	}
}

// ParseDecalTypes parses a decal type specification: "sheet" (all 8 packed into a 4x2 atlas),
// a single decal type, or a comma-separated list of decal types (e.g. "crack,vent,rivets,warning").
func ParseDecalTypes(raw string) (types []DecalType, isSheet bool, err error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "sheet" {
		names := DecalTypes()
		out := make([]DecalType, len(names))
		for i, name := range names {
			out[i] = DecalType(name)
		}
		return out, true, nil
	}
	parts := strings.Split(s, ",")
	out := make([]DecalType, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) == "sheet" {
			return nil, false, fmt.Errorf("%q cannot be combined with other decal types", "sheet")
		}
		dt, perr := ParseDecalType(p)
		if perr != nil {
			return nil, false, perr
		}
		out = append(out, dt)
	}
	return out, len(out) > 1, nil
}

// DecalOptions configures procedural PBR decal or packed decal sheet synthesis.
type DecalOptions struct {
	Type           DecalType   // single decal type (used when Types is empty; empty defaults to all 8 as a sheet)
	Types          []DecalType // optional list of decal types to pack into a PBR decal atlas
	CellSize       int         // per-decal square resolution in pixels (0 defaults to DefaultDecalCellSize)
	Seed           int64       // deterministic integer seed
	Color          string      // optional hex tint "#rrggbb" or "#rgb" (empty uses decal default palette)
	NormalStrength float64     // tangent-space normal slope multiplier (<= 0 uses DefaultDecalNormalStrength)
}

// DecalAtlasEntry records one decal's cell placement and normalized UV rectangle in a decal atlas.
type DecalAtlasEntry struct {
	Type      DecalType  `json:"type"`
	Col       int        `json:"col"`
	Row       int        `json:"row"`
	PixelRect [4]int     `json:"pixelRect"` // [x, y, width, height]
	UV        [4]float64 `json:"uv"`        // [u0, v0, u1, v1]
}

// DecalResult holds the synthesized RGBA albedo, tangent-space normal map, ORM map (R=AO, G=Roughness, B=Metallic),
// and atlas UV metadata.
type DecalResult struct {
	Types    []DecalType
	Cols     int
	Rows     int
	CellSize int
	Width    int
	Height   int
	Seed     int64
	IsSheet  bool
	Albedo   *image.NRGBA
	Normal   *image.NRGBA
	ORM      *image.NRGBA
	Entries  []DecalAtlasEntry
}

// GenerateDecal synthesizes a deterministic procedural PBR game decal (or packed multi-decal atlas)
// with RGBA albedo alpha mask, OpenGL (+Y up) tangent-space normal map, and ORM map (R=AO, G=Roughness, B=Metallic).
func GenerateDecal(opts DecalOptions) (*DecalResult, error) {
	var types []DecalType
	var isSheet bool

	if len(opts.Types) > 0 {
		types = make([]DecalType, len(opts.Types))
		for i, raw := range opts.Types {
			dt, err := ParseDecalType(string(raw))
			if err != nil {
				return nil, err
			}
			types[i] = dt
		}
		isSheet = len(types) > 1
	} else if strings.TrimSpace(string(opts.Type)) == "" {
		names := DecalTypes()
		types = make([]DecalType, len(names))
		for i, name := range names {
			types[i] = DecalType(name)
		}
		isSheet = true
	} else {
		var err error
		types, isSheet, err = ParseDecalTypes(string(opts.Type))
		if err != nil {
			return nil, err
		}
	}

	cellSize := opts.CellSize
	if cellSize == 0 {
		cellSize = DefaultDecalCellSize
	}
	if cellSize < MinDecalCellSize || cellSize > MaxDecalCellSize {
		return nil, fmt.Errorf("size must be between %d and %d, got %d", MinDecalCellSize, MaxDecalCellSize, cellSize)
	}

	normalStrength := opts.NormalStrength
	if normalStrength == 0 {
		normalStrength = DefaultDecalNormalStrength
	}
	if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength < 0 {
		return nil, fmt.Errorf("normal strength must be finite and > 0, got %v", opts.NormalStrength)
	}

	hasCustomTint := strings.TrimSpace(opts.Color) != ""
	var customTint rgb3
	if hasCustomTint {
		r, g, b, err := ParseHexColor(opts.Color)
		if err != nil {
			return nil, diag.Usagef("-color: %v", err)
		}
		customTint = rgb3{r: r, g: g, b: b}
	}

	cols, rows := decalGridDims(len(types))
	width := cols * cellSize
	height := rows * cellSize
	if width > MaxDecalSheetEdge || height > MaxDecalSheetEdge {
		return nil, fmt.Errorf("decal atlas %dx%d exceeds maximum edge %d", width, height, MaxDecalSheetEdge)
	}

	albedo := image.NewNRGBA(image.Rect(0, 0, width, height))
	normal := image.NewNRGBA(image.Rect(0, 0, width, height))
	orm := image.NewNRGBA(image.Rect(0, 0, width, height))

	// Fill neutral PBR defaults across the full sheet so unused cells in partial grids stay valid.
	for y := range height {
		nRow := y * normal.Stride
		oRow := y * orm.Stride
		for x := range width {
			off := x * 4
			normal.Pix[nRow+off+0] = 128
			normal.Pix[nRow+off+1] = 128
			normal.Pix[nRow+off+2] = 255
			normal.Pix[nRow+off+3] = 255

			orm.Pix[oRow+off+0] = 255 // AO = 1.0
			orm.Pix[oRow+off+1] = 128 // Roughness = 0.5
			orm.Pix[oRow+off+2] = 0   // Metallic = 0.0
			orm.Pix[oRow+off+3] = 255
		}
	}

	baseSeed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	cellHeight := make([]float64, cellSize*cellSize)
	entries := make([]DecalAtlasEntry, len(types))
	seen := make(map[DecalType]int, len(types))

	for i, dt := range types {
		col := i % cols
		row := i / cols
		x0 := col * cellSize
		y0 := row * cellSize

		occ := seen[dt]
		seen[dt] = occ + 1
		cellSeed := decalTypeSeed(baseSeed, dt, occ)

		tint := defaultDecalTint(dt)
		if hasCustomTint {
			tint = customTint
		}

		// Precompute discrete procedural geometry for types that use structured strokes/segments.
		var crackSegs []crackSegment
		if dt == DecalCrack {
			crackSegs = buildCrackSegments(cellSeed)
		}
		var bulletSpokes []bulletSpoke
		if dt == DecalBulletHole {
			bulletSpokes = buildBulletSpokes(cellSeed)
		}
		var runeSpec magicRingSpec
		if dt == DecalRune {
			runeSpec = buildMagicRingSpec(cellSeed)
		}

		invSize := 1.0 / float64(cellSize)
		for py := range cellSize {
			v := (float64(py) + 0.5) * invSize
			aRow := (y0 + py) * albedo.Stride
			oRow := (y0 + py) * orm.Stride
			hRow := py * cellSize
			for px := range cellSize {
				u := (float64(px) + 0.5) * invSize

				var cr, cg, cb, ca, ch, cao, crough, cmetal float64
				switch dt {
				case DecalCrack:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalCrackDecal(u, v, tint, cellSeed, crackSegs)
				case DecalBulletHole:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalBulletHoleDecal(u, v, tint, cellSeed, bulletSpokes)
				case DecalScorch:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalScorchDecal(u, v, tint, cellSeed)
				case DecalVent:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalVentDecal(u, v, tint, cellSeed)
				case DecalGrate:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalGrateDecal(u, v, tint, cellSeed)
				case DecalRivets:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalRivetsDecal(u, v, tint, cellSeed)
				case DecalWarning:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalWarningDecal(u, v, tint, cellSeed)
				case DecalRune:
					cr, cg, cb, ca, ch, cao, crough, cmetal = evalRuneDecal(u, v, tint, cellSeed, runeSpec)
				}

				off := (x0 + px) * 4
				albedo.Pix[aRow+off+0] = mediatexpack.QuantizeU8(cr)
				albedo.Pix[aRow+off+1] = mediatexpack.QuantizeU8(cg)
				albedo.Pix[aRow+off+2] = mediatexpack.QuantizeU8(cb)
				albedo.Pix[aRow+off+3] = mediatexpack.QuantizeU8(ca)

				orm.Pix[oRow+off+0] = mediatexpack.QuantizeU8(cao)
				orm.Pix[oRow+off+1] = mediatexpack.QuantizeU8(crough)
				orm.Pix[oRow+off+2] = mediatexpack.QuantizeU8(cmetal)
				orm.Pix[oRow+off+3] = 255

				cellHeight[hRow+px] = ch
			}
		}

		writeNormalCell(normal, x0, y0, cellSize, cellHeight, normalStrength, false)

		entries[i] = DecalAtlasEntry{
			Type:      dt,
			Col:       col,
			Row:       row,
			PixelRect: [4]int{x0, y0, cellSize, cellSize},
			UV: [4]float64{
				float64(col) / float64(cols),
				float64(row) / float64(rows),
				float64(col+1) / float64(cols),
				float64(row+1) / float64(rows),
			},
		}
	}

	return &DecalResult{
		Types:    types,
		Cols:     cols,
		Rows:     rows,
		CellSize: cellSize,
		Width:    width,
		Height:   height,
		Seed:     opts.Seed,
		IsSheet:  isSheet,
		Albedo:   albedo,
		Normal:   normal,
		ORM:      orm,
		Entries:  entries,
	}, nil
}

func decalGridDims(n int) (cols, rows int) {
	switch {
	case n <= 1:
		return 1, 1
	case n == 2:
		return 2, 1
	case n <= 4:
		return 2, 2
	case n <= 8:
		return 4, 2
	default:
		cols = 4
		rows = (n + cols - 1) / cols
		return cols, rows
	}
}

func decalTypeSeed(baseSeed uint64, dt DecalType, occurrence int) uint64 {
	var tag uint64
	switch dt {
	case DecalCrack:
		tag = 1
	case DecalBulletHole:
		tag = 2
	case DecalScorch:
		tag = 3
	case DecalVent:
		tag = 4
	case DecalGrate:
		tag = 5
	case DecalRivets:
		tag = 6
	case DecalWarning:
		tag = 7
	case DecalRune:
		tag = 8
	}
	return HashUint64(baseSeed, tag*1009+uint64(occurrence)*7919, 0x517cc1b727220a95)
}

func defaultDecalTint(dt DecalType) rgb3 {
	switch dt {
	case DecalCrack:
		return rgb3{r: 0.48, g: 0.46, b: 0.43} // concrete dust gray
	case DecalBulletHole:
		return rgb3{r: 0.44, g: 0.43, b: 0.41} // fractured stone/concrete spall
	case DecalScorch:
		return rgb3{r: 0.14, g: 0.12, b: 0.11} // carbon soot charcoal
	case DecalVent:
		return rgb3{r: 0.46, g: 0.49, b: 0.53} // brushed industrial steel
	case DecalGrate:
		return rgb3{r: 0.37, g: 0.40, b: 0.43} // cast iron / dark galvanized steel
	case DecalRivets:
		return rgb3{r: 0.55, g: 0.58, b: 0.62} // machined hull titanium/steel
	case DecalWarning:
		return rgb3{r: 0.92, g: 0.70, b: 0.05} // industrial hazard yellow
	case DecalRune:
		return rgb3{r: 0.33, g: 0.80, b: 1.00} // arcane cyan glow
	default:
		return rgb3{r: 0.5, g: 0.5, b: 0.5}
	}
}

// sdRoundedBox returns the signed distance from (px, py) to an axis-aligned rounded rectangle
// centered at the origin with half-extents (hx, hy) and corner radius r.
func sdRoundedBox(px, py, hx, hy, r float64) float64 {
	qx := math.Abs(px) - hx + r
	qy := math.Abs(py) - hy + r
	out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	in := math.Min(math.Max(qx, qy), 0)
	return out + in - r
}

// --- 1. Crack: branching fracture crack lines on stone/concrete ---

type crackSegment struct {
	ax, ay float64
	bx, by float64
	w0, w1 float64
	depth  float64
}

func buildCrackSegments(seed uint64) []crackSegment {
	var segs []crackSegment
	hubX := (HashFloat(1, 1, seed) - 0.5) * 0.14
	hubY := (HashFloat(1, 2, seed) - 0.5) * 0.14

	// 4 primary fracture arms radiating from the central stress hub.
	const numArms = 4
	baseRot := HashFloat(1, 3, seed) * 2 * math.Pi
	for arm := range numArms {
		ang := baseRot + float64(arm)*(2*math.Pi/float64(numArms)) + (HashFloat(uint64(arm), 10, seed)-0.5)*0.55
		curX, curY := hubX, hubY
		curW := 0.022 + HashFloat(uint64(arm), 11, seed)*0.008
		steps := 6
		for s := range steps {
			stepLen := 0.11 + HashFloat(uint64(arm*16+s), 12, seed)*0.05
			ang += (HashFloat(uint64(arm*16+s), 13, seed) - 0.5) * 0.58
			nxtX := curX + math.Cos(ang)*stepLen
			nxtY := curY + math.Sin(ang)*stepLen
			nxtW := curW * 0.76
			depth := 0.36 * (1.0 - 0.55*float64(s)/float64(steps))
			segs = append(segs, crackSegment{
				ax: curX, ay: curY, bx: nxtX, by: nxtY,
				w0: curW, w1: nxtW, depth: depth,
			})

			// Spawn a secondary branch at intermediate nodes.
			if s == 1 || s == 3 {
				sign := 1.0
				if (arm+s)%2 == 1 {
					sign = -1.0
				}
				bAng := ang + sign*(0.45+HashFloat(uint64(arm*16+s), 20, seed)*0.55)
				bx, by := nxtX, nxtY
				bw := nxtW * 0.78
				for bs := range 3 {
					bLen := 0.07 + HashFloat(uint64(arm*32+s*4+bs), 21, seed)*0.045
					bAng += (HashFloat(uint64(arm*32+s*4+bs), 22, seed) - 0.5) * 0.5
					bnx := bx + math.Cos(bAng)*bLen
					bny := by + math.Sin(bAng)*bLen
					bnw := bw * 0.70
					segs = append(segs, crackSegment{
						ax: bx, ay: by, bx: bnx, by: bny,
						w0: bw, w1: bnw, depth: depth * (0.72 - 0.16*float64(bs)),
					})
					bx, by, bw = bnx, bny, bnw
				}
			}
			curX, curY, curW = nxtX, nxtY, nxtW
		}
	}
	return segs
}

func evalCrackDecal(u, v float64, tint rgb3, seed uint64, segs []crackSegment) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	radial := math.Hypot(px, py)
	if radial > 0.98 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Micro-jagged fracture warp via FBM.
	wx := (EvalFBM2D(u, v, 8, 3, seed^0x111) - 0.5) * 0.055
	wy := (EvalFBM2D(u+0.31, v+0.17, 8, 3, seed^0x222) - 0.5) * 0.055
	qpx := px + wx
	qpy := py + wy

	bestNorm := 1e9
	bestDepth := 0.0
	for _, s := range segs {
		d, proj := pointToSegmentDistParam(qpx, qpy, s.ax, s.ay, s.bx, s.by)
		w := Lerp(s.w0, s.w1, proj)
		nd := d / math.Max(w, 1e-4)
		if nd < bestNorm {
			bestNorm = nd
			bestDepth = s.depth
		}
	}

	edgeFade := 1.0 - Smoothstep(0.76, 0.96, radial)
	if bestNorm > 3.2 || edgeFade <= 0.001 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	grit := EvalFBM2D(u, v, 14, 3, seed^0x333)
	// Core crack groove (bestNorm < 1.0) + chipped stone collar (1.0..2.8).
	crackCore := 1.0 - Smoothstep(0.15, 1.05, bestNorm)
	chipLip := (1.0 - Smoothstep(0.95, 2.75, bestNorm)) * (0.65 + 0.35*grit)

	a = mediatexpack.Clamp01(math.Max(crackCore, chipLip*0.72) * edgeFade)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Deep V-groove in the crack core, slight raised/chipped stone lip beside it.
	recess := crackCore * bestDepth * (0.82 + 0.36*grit)
	lipBump := chipLip * (1.0 - crackCore) * 0.05 * (grit - 0.35)
	h = mediatexpack.Clamp01(0.5 - recess + lipBump)

	// Dark crevice core blending out to dusty stone/concrete lip.
	lipShade := 0.72 + 0.32*grit
	coreShade := 0.08 + 0.08*grit
	shade := Lerp(lipShade, coreShade, crackCore)
	r = mediatexpack.Clamp01(tint.r * shade)
	g = mediatexpack.Clamp01(tint.g * shade)
	b = mediatexpack.Clamp01(tint.b * shade)

	ao = mediatexpack.Clamp01(Lerp(1.0-0.25*chipLip, 0.14, crackCore))
	rough = mediatexpack.Clamp01(Lerp(0.80+0.12*grit, 0.95, crackCore))
	metal = 0.0
	return r, g, b, a, h, ao, rough, metal
}

// --- 2. Bullet Hole: circular impact crater with radial fracture spokes, scorch rim & deep cavity ---

type bulletSpoke struct {
	ang    float64
	length float64
	width  float64
}

func buildBulletSpokes(seed uint64) []bulletSpoke {
	const count = 8
	spokes := make([]bulletSpoke, count)
	rot := HashFloat(2, 1, seed) * 2 * math.Pi
	for i := range count {
		spokes[i] = bulletSpoke{
			ang:    rot + float64(i)*(2*math.Pi/float64(count)) + (HashFloat(uint64(i), 2, seed)-0.5)*0.42,
			length: 0.44 + HashFloat(uint64(i), 3, seed)*0.36,
			width:  0.014 + HashFloat(uint64(i), 4, seed)*0.010,
		}
	}
	return spokes
}

func evalBulletHoleDecal(u, v float64, tint rgb3, seed uint64, spokes []bulletSpoke) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	dist := math.Hypot(px, py)
	if dist > 0.96 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	fbm := EvalFBM2D(u, v, 8, 4, seed^0x444)
	fine := EvalFBM2D(u, v, 18, 3, seed^0x555)
	ang := math.Atan2(py, px)

	// Jagged crater radius perturbation.
	perturb := (fbm-0.5)*0.11 + 0.025*math.Sin(5*ang+float64(seed%13))
	rad := math.Max(0, dist+perturb)

	// 1) Deep central cavity (rad < 0.22)
	cavity := 1.0 - Smoothstep(0.14, 0.24, rad)
	// 2) Raised fractured spall rim (0.20..0.44)
	rim := math.Exp(-math.Pow((rad-0.29)/0.085, 2.0))
	spall := (1.0 - Smoothstep(0.24, 0.46, rad)) * (1.0 - cavity)

	// 3) Radial fracture spokes radiating out from the crater rim.
	spokeCrack := 0.0
	for _, sp := range spokes {
		ax := math.Cos(sp.ang) * 0.18
		ay := math.Sin(sp.ang) * 0.18
		bx := math.Cos(sp.ang) * sp.length
		by := math.Sin(sp.ang) * sp.length
		d, proj := pointToSegmentDistParam(px+(fbm-0.5)*0.035, py+(fine-0.5)*0.035, ax, ay, bx, by)
		w := sp.width * (1.15 - 0.75*proj)
		c := 1.0 - Smoothstep(w*0.2, w*1.4, d)
		if c > spokeCrack {
			spokeCrack = c
		}
	}

	// 4) Soft gunpowder scorch halo around the impact.
	scorch := (1.0 - Smoothstep(0.22, 0.78, dist+(fbm-0.5)*0.22)) * (0.45 + 0.55*fbm)
	edgeFade := 1.0 - Smoothstep(0.78, 0.95, dist)

	a = mediatexpack.Clamp01(math.Max(math.Max(cavity, math.Max(spall*0.92, spokeCrack*0.88)), scorch*0.72) * edgeFade)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Height: deep pit in center, raised fractured lip, recessed fracture spokes.
	h = 0.5 - cavity*0.46 + rim*0.18*(0.65+0.7*fine) - spokeCrack*0.22*(1.0-cavity)
	h = mediatexpack.Clamp01(h)

	// Albedo: pitch-black hole, dusty fractured spall rim, dark soot halo & cracks.
	spallCol := rgb3{
		r: tint.r * (0.78 + 0.35*fine),
		g: tint.g * (0.78 + 0.35*fine),
		b: tint.b * (0.78 + 0.35*fine),
	}
	sootCol := rgb3{r: 0.07 + 0.06*fbm, g: 0.06 + 0.05*fbm, b: 0.06 + 0.05*fbm}

	spallW := mediatexpack.Clamp01(spall*1.1 + rim*0.6)
	r = Lerp(sootCol.r, spallCol.r, spallW)
	g = Lerp(sootCol.g, spallCol.g, spallW)
	b = Lerp(sootCol.b, spallCol.b, spallW)

	// Darken cracks and central cavity.
	dark := mediatexpack.Clamp01(cavity*0.92 + spokeCrack*0.72)
	r = Lerp(r, 0.03, dark)
	g = Lerp(g, 0.03, dark)
	b = Lerp(b, 0.03, dark)

	ao = mediatexpack.Clamp01(Lerp(1.0-scorch*0.35, 0.08, mediatexpack.Clamp01(cavity+spokeCrack*0.65)))
	rough = mediatexpack.Clamp01(Lerp(0.78+0.12*fine, 0.96, mediatexpack.Clamp01(cavity+scorch*0.5)))
	metal = 0.0
	return r, g, b, a, h, ao, rough, metal
}

// --- 3. Scorch: radial blast burn mark with soot turbulence and soft alpha falloff ---

func evalScorchDecal(u, v float64, tint rgb3, seed uint64) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	dist := math.Hypot(px, py)
	if dist > 0.98 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	ang := math.Atan2(py, px)
	// Radial blast rays modulated by smooth periodic angular waves + FBM turbulence.
	rays := 0.5 + 0.5*(0.55*math.Sin(7*ang+float64(seed%19))+0.30*math.Cos(13*ang-float64(seed%29))+0.15*math.Sin(23*ang))
	fbm := EvalFBM2D(u, v, 6, 4, seed^0x666)
	fine := EvalFBM2D(u, v, 16, 3, seed^0x777)

	// Warp effective radial distance with blast rays and billowing soot clouds.
	warpedR := dist - (rays-0.5)*0.16*Smoothstep(0.10, 0.60, dist) - (fbm-0.5)*0.24
	core := 1.0 - Smoothstep(0.05, 0.52, warpedR)
	plume := 1.0 - Smoothstep(0.28, 0.92, warpedR)
	edgeFade := 1.0 - Smoothstep(0.74, 0.97, dist)

	density := mediatexpack.Clamp01((core*0.72 + plume*0.58*(0.45+0.75*fbm)) * edgeFade)
	a = Smoothstep(0.03, 0.85, density)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Pitted/charred blast surface relief in height map.
	h = mediatexpack.Clamp01(0.5 - core*0.18*(0.45+0.55*fine) + (fine-0.5)*0.12*a)

	// Deep charcoal core fading to warm ash/soot halo.
	shade := Lerp(1.35, 0.35, core) * (0.78 + 0.44*fine)
	r = mediatexpack.Clamp01(tint.r * shade)
	g = mediatexpack.Clamp01(tint.g * shade * 0.95)
	b = mediatexpack.Clamp01(tint.b * shade * 0.90)

	ao = mediatexpack.Clamp01(Lerp(1.0, 0.42, core) - 0.15*plume*fbm)
	rough = mediatexpack.Clamp01(0.88 + 0.10*fine)
	metal = 0.0
	return r, g, b, a, h, ao, rough, metal
}

// --- 4. Vent: recessed metallic industrial louver/slat vent panel with beveled frame ---

func evalVentDecal(u, v float64, tint rgb3, seed uint64) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0

	const (
		outerHX = 0.84
		outerHY = 0.78
		outerR  = 0.09
		innerHX = 0.68
		innerHY = 0.62
		innerR  = 0.04
	)

	dOuter := sdRoundedBox(px, py, outerHX, outerHY, outerR)
	if dOuter > 0.025 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	a = 1.0 - Smoothstep(-0.010, 0.015, dOuter)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Horizontal brushed metal grain.
	brush := EvalFBM2D(u*0.4, v*2.5, 10, 3, seed^0x888)
	dInner := sdRoundedBox(px, py, innerHX, innerHY, innerR)

	if dInner >= 0 {
		// Outer beveled flange frame.
		outerBevel := Smoothstep(0.015, -0.055, dOuter)
		innerBevel := Smoothstep(-0.005, 0.055, dInner)
		h = 0.50 + 0.24*outerBevel*innerBevel + (brush-0.5)*0.012

		// 4 corner recessed screw fasteners on the frame.
		cornerX := 0.76
		cornerY := 0.70
		fx := math.Abs(px) - cornerX
		fy := math.Abs(py) - cornerY
		fd := math.Hypot(fx, fy)
		screwAO := 1.0
		if fd < 0.052 {
			ring := Smoothstep(0.052, 0.036, fd)
			dome := math.Sqrt(math.Max(0, 1.0-math.Pow(fd/0.038, 2.0)))
			slot := 1.0 - Smoothstep(0.006, 0.012, math.Abs(fy))
			h = Lerp(h, 0.66+0.12*dome-0.08*slot*Smoothstep(0.032, 0.018, fd), ring)
			screwAO = Lerp(1.0, 0.55, Smoothstep(0.052, 0.038, fd)*(1.0-Smoothstep(0.038, 0.028, fd)))
		}

		// Subtle edge highlight wear on frame bevels.
		edgeWear := (1.0 - outerBevel*innerBevel) * 0.16
		shade := (0.88 + 0.20*brush) + edgeWear
		r = mediatexpack.Clamp01(tint.r * shade)
		g = mediatexpack.Clamp01(tint.g * shade)
		b = mediatexpack.Clamp01(tint.b * shade)
		ao = mediatexpack.Clamp01((0.75 + 0.25*innerBevel) * screwAO)
		rough = mediatexpack.Clamp01(0.36 + 0.12*(1.0-brush) - edgeWear*0.5)
		metal = 0.86
		return r, g, b, a, h, ao, rough, metal
	}

	// Inside recessed louver cavity: 6 angled horizontal slats.
	const slatCount = 6.0
	localV := (py + innerHY) / (2.0 * innerHY) // [0, 1] top to bottom
	slatPos := localV * slatCount
	slatFrac := slatPos - math.Floor(slatPos) // [0, 1) within one slat period

	// Cavity wall bevel transition near inner edge.
	wallFactor := Smoothstep(0.0, -0.04, dInner)

	if slatFrac < 0.26 {
		// Dark recessed air gap between slats.
		h = Lerp(0.50, 0.08, wallFactor)
		r = tint.r * 0.14
		g = tint.g * 0.14
		b = tint.b * 0.15
		ao = 0.12
		rough = 0.88
		metal = 0.20
		return r, g, b, a, h, ao, rough, metal
	}

	// Angled metallic louver blade: height ramps smoothly downward across the slat.
	bladeT := (slatFrac - 0.26) / 0.74
	bladeBevel := Smoothstep(0.0, 0.10, bladeT) * Smoothstep(1.0, 0.90, bladeT)
	bladeH := Lerp(0.24, 0.60, bladeT) * (0.85 + 0.15*bladeBevel)
	h = Lerp(0.50, bladeH, wallFactor) + (brush-0.5)*0.01

	// Slight top-to-bottom shading across each angled louver slat.
	slatShade := (0.52 + 0.56*bladeT) * (0.90 + 0.18*brush)
	r = mediatexpack.Clamp01(tint.r * slatShade)
	g = mediatexpack.Clamp01(tint.g * slatShade)
	b = mediatexpack.Clamp01(tint.b * slatShade)
	ao = mediatexpack.Clamp01(Lerp(0.28, 0.92, bladeT) * (0.65 + 0.35*wallFactor))
	rough = mediatexpack.Clamp01(0.38 + 0.14*(1.0-brush))
	metal = 0.84
	return r, g, b, a, h, ao, rough, metal
}

// --- 5. Grate: industrial perforated/grid drain grate with dark recess and metallic bars ---

func evalGrateDecal(u, v float64, tint rgb3, seed uint64) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0

	const (
		outerH = 0.86
		outerR = 0.10
		innerH = 0.72
		innerR = 0.05
	)

	dOuter := sdRoundedBox(px, py, outerH, outerH, outerR)
	if dOuter > 0.025 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	a = 1.0 - Smoothstep(-0.010, 0.015, dOuter)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	grime := EvalFBM2D(u, v, 10, 3, seed^0x999)
	dInner := sdRoundedBox(px, py, innerH, innerH, innerR)

	// Outer heavy cast-iron bezel.
	if dInner >= 0 {
		outerBevel := Smoothstep(0.015, -0.050, dOuter)
		innerBevel := Smoothstep(-0.005, 0.045, dInner)
		h = 0.50 + 0.22*outerBevel*innerBevel + (grime-0.5)*0.018
		shade := 0.82 + 0.28*grime
		r = mediatexpack.Clamp01(tint.r * shade)
		g = mediatexpack.Clamp01(tint.g * shade)
		b = mediatexpack.Clamp01(tint.b * shade)
		ao = mediatexpack.Clamp01(0.72 + 0.28*innerBevel)
		rough = mediatexpack.Clamp01(0.42 + 0.20*(1.0-grime))
		metal = 0.82
		return r, g, b, a, h, ao, rough, metal
	}

	// Interior grid of intersecting steel bars over a deep dark drain recess.
	const gridCells = 5.0
	gx := (px + innerH) / (2.0 * innerH) * gridCells
	gy := (py + innerH) / (2.0 * innerH) * gridCells
	dx := math.Abs(gx - math.Round(gx))
	dy := math.Abs(gy - math.Round(gy))

	const barHalfW = 0.155
	barMaskX := 1.0 - Smoothstep(barHalfW*0.55, barHalfW, dx)
	barMaskY := 1.0 - Smoothstep(barHalfW*0.55, barHalfW, dy)
	barProfile := math.Max(barMaskX, barMaskY)

	if barProfile > 0.02 {
		// Raised beveled metallic grid bar with subtle knurled grip bump.
		knurl := 0.5 + 0.5*math.Sin(gx*math.Pi*6.0)*math.Sin(gy*math.Pi*6.0)
		h = Lerp(0.10, 0.66+0.03*knurl, barProfile)
		shade := (0.76 + 0.28*grime + 0.08*knurl) * (0.65 + 0.35*barProfile)
		r = mediatexpack.Clamp01(tint.r * shade)
		g = mediatexpack.Clamp01(tint.g * shade)
		b = mediatexpack.Clamp01(tint.b * shade)
		// Slightly darker AO where bars join the outer rim or recess walls.
		cornerAO := Smoothstep(0.0, -0.08, dInner)
		ao = mediatexpack.Clamp01(Lerp(0.24, 0.92, barProfile) * (0.72 + 0.28*cornerAO))
		rough = mediatexpack.Clamp01(0.40 + 0.22*(1.0-grime))
		metal = Lerp(0.25, 0.84, barProfile)
		return r, g, b, a, h, ao, rough, metal
	}

	// Deep recessed drain cavity.
	h = 0.06
	r = tint.r * 0.09
	g = tint.g * 0.09
	b = tint.b * 0.10
	ao = 0.10
	rough = 0.92
	metal = 0.12
	return r, g, b, a, h, ao, rough, metal
}

// --- 6. Rivets: hard-surface panel seam + raised dome rivet/bolt heads ---

func evalRivetsDecal(u, v float64, tint rgb3, seed uint64) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0

	const (
		stripHX = 0.88
		stripHY = 0.56
		stripR  = 0.08
	)

	dStrip := sdRoundedBox(px, py, stripHX, stripHY, stripR)
	if dStrip > 0.025 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	a = 1.0 - Smoothstep(-0.012, 0.015, dStrip)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	brush := EvalFBM2D(u*0.6, v*2.0, 12, 3, seed^0xaaa)
	outerBevel := Smoothstep(0.015, -0.055, dStrip)
	h = 0.50 + 0.10*outerBevel + (brush-0.5)*0.008
	ao = 0.82 + 0.18*outerBevel
	rough = 0.34 + 0.12*(1.0-brush)
	metal = 0.86
	shade := 0.88 + 0.18*brush

	// Central recessed V-groove panel seam along py = 0.
	absY := math.Abs(py)
	if absY < 0.065 {
		groove := 1.0 - Smoothstep(0.012, 0.055, absY)
		h -= groove * 0.34
		ao = Lerp(ao, 0.16, groove)
		shade = Lerp(shade, 0.22, groove)
		rough = Lerp(rough, 0.72, groove)
		metal = Lerp(metal, 0.45, groove)
	}

	// Two rows of 5 raised hemispherical dome rivets flanking the panel seam.
	const (
		rivetCount = 5
		rowY       = 0.28
		rivetR     = 0.105
		seatR      = 0.135
	)
	for rowSign := -1.0; rowSign <= 1.0; rowSign += 2.0 {
		cy := rowSign * rowY
		for i := range rivetCount {
			cx := Lerp(-0.66, 0.66, float64(i)/float64(rivetCount-1))
			dx := px - cx
			dy := py - cy
			d := math.Hypot(dx, dy)
			if d < seatR {
				// Recessed machined washer seat ring around the dome base.
				seat := Smoothstep(seatR, rivetR*1.05, d)
				if d >= rivetR {
					h = Lerp(h, 0.44, seat*0.75)
					ao = Lerp(ao, 0.42, seat*0.75)
					shade = Lerp(shade, 0.58, seat*0.6)
					rough = Lerp(rough, 0.58, seat*0.7)
				} else {
					// Smooth hemispherical dome head.
					rn := d / rivetR
					dome := math.Sqrt(math.Max(0, 1.0-rn*rn))
					// Subtle machined screw slot across the top crown.
					slot := (1.0 - Smoothstep(0.012, 0.022, math.Abs(dy))) * Smoothstep(0.072, 0.048, math.Abs(dx))
					h = 0.56 + 0.36*dome - 0.11*slot
					ao = Lerp(0.55, 1.0, dome) * (1.0 - 0.48*slot)
					shade = (0.96 + 0.18*dome) * (1.0 - 0.45*slot)
					rough = mediatexpack.Clamp01(0.24 + 0.12*(1.0-dome) + 0.32*slot)
					metal = 0.92
				}
			}
		}
	}

	r = mediatexpack.Clamp01(tint.r * shade)
	g = mediatexpack.Clamp01(tint.g * shade)
	b = mediatexpack.Clamp01(tint.b * shade)
	return r, g, b, a, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), mediatexpack.Clamp01(rough), mediatexpack.Clamp01(metal)
}

// --- 7. Warning: diagonal yellow/black hazard caution stripe band with edge wear ---

func evalWarningDecal(u, v float64, tint rgb3, seed uint64) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0

	const (
		bandHX = 0.88
		bandHY = 0.46
		bandR  = 0.04
	)

	dBand := sdRoundedBox(px, py, bandHX, bandHY, bandR)
	if dBand > 0.025 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	wear := EvalFBM2D(u, v, 10, 4, seed^0xbbb)
	scratches := EvalRidged2D(u, v, 14, 3, seed^0xccc)

	// Base band silhouette with chipped paint erosion near edges.
	edgeDist := -dBand // > 0 inside the band
	edgeChipMask := Smoothstep(0.0, 0.10, edgeDist)
	chipThreshold := Lerp(0.56, 0.20, edgeChipMask)
	paintIntact := Smoothstep(chipThreshold-0.06, chipThreshold+0.06, wear)
	// Micro-scratches remove small specks of paint.
	scratchWear := Smoothstep(0.76, 0.90, scratches) * 0.45
	paintMask := mediatexpack.Clamp01(paintIntact - scratchWear)

	baseAlpha := 1.0 - Smoothstep(-0.010, 0.014, dBand)
	a = mediatexpack.Clamp01(baseAlpha * paintMask)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Thin black safety border along top & bottom of the caution strip.
	inBorder := math.Abs(py) > (bandHY - 0.055)

	// Crisp 45-degree alternating hazard stripes.
	stripePhase := (u + v) * 7.0
	stripeFrac := stripePhase - math.Floor(stripePhase)
	// Anti-aliased stripe transition.
	isBlackStripe := Smoothstep(0.47, 0.53, stripeFrac) - Smoothstep(0.97, 1.0, stripeFrac)
	if stripeFrac < 0.03 {
		isBlackStripe = Smoothstep(0.03, 0.0, stripeFrac)
	}
	blackW := mediatexpack.Clamp01(isBlackStripe)
	if inBorder {
		blackW = 1.0
	}

	// Subtle grime variation over painted enamel.
	grime := 0.88 + 0.18*wear
	yellowR := tint.r * grime
	yellowG := tint.g * grime
	yellowB := tint.b * grime
	darkR, darkG, darkB := 0.10*grime, 0.105*grime, 0.115*grime

	r = mediatexpack.Clamp01(Lerp(yellowR, darkR, blackW))
	g = mediatexpack.Clamp01(Lerp(yellowG, darkG, blackW))
	b = mediatexpack.Clamp01(Lerp(yellowB, darkB, blackW))

	// Subtle paint thickness relief: intact paint sits slightly raised over chipped areas.
	h = mediatexpack.Clamp01(0.50 + 0.07*paintMask + (wear-0.5)*0.015)
	ao = mediatexpack.Clamp01(0.86 + 0.14*paintMask)
	rough = mediatexpack.Clamp01(Lerp(0.38, 0.50, blackW) + 0.24*(1.0-paintMask) + 0.12*scratchWear)
	metal = 0.06
	return r, g, b, a, h, ao, rough, metal
}

// --- 8. Rune: glowing geometric arcane magic circle/sigil decal ---

func evalRuneDecal(u, v float64, tint rgb3, seed uint64, spec magicRingSpec) (r, g, b, a, h, ao, rough, metal float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	rad := math.Hypot(px, py)
	if rad > 0.98 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	ang := math.Atan2(py, px)

	// Concentric arcane circle rings.
	outerRing := math.Exp(-math.Pow((rad-0.80)/0.022, 2.0))
	midRing := math.Exp(-math.Pow((rad-0.71)/0.016, 2.0)) * 0.85
	innerRing := math.Exp(-math.Pow((rad-0.50)/0.020, 2.0)) * 0.95
	coreRing := math.Exp(-math.Pow((rad-0.18)/0.018, 2.0)) * 0.85

	// Inscribed hexagram / octagram star (two rotated regular polygons).
	rot := HashFloat(8, 1, seed) * math.Pi / float64(spec.starPoints/2)
	dPoly1 := regularPolygonEdgeDist(px, py, 0.48, spec.starPoints/2, rot)
	dPoly2 := regularPolygonEdgeDist(px, py, 0.48, spec.starPoints/2, rot+math.Pi/float64(spec.starPoints/2))
	star := math.Max(
		math.Exp(-math.Pow(dPoly1/0.018, 2.0)),
		math.Exp(-math.Pow(dPoly2/0.018, 2.0)),
	) * 0.96

	// Cardinal arcane vertex nodes around the outer ring.
	nodes := 0.0
	step := 2 * math.Pi / float64(spec.starPoints)
	for i := range spec.starPoints {
		na := rot + float64(i)*step
		nx := math.Cos(na) * 0.80
		ny := math.Sin(na) * 0.80
		nd := math.Hypot(px-nx, py-ny)
		nodes = math.Max(nodes, math.Exp(-math.Pow(nd/0.036, 2.0))*0.95)
	}

	// Ring of 16 procedural arcane rune glyphs between r=0.53 and r=0.68.
	runeGlyph := 0.0
	if rad >= 0.51 && rad <= 0.70 {
		wrapped := wrapAngle(ang - rot)
		sector := wrapped / (2 * math.Pi) * float64(spec.runeCount)
		idx := int(math.Floor(sector)) % spec.runeCount
		if idx < 0 {
			idx += spec.runeCount
		}
		localA := sector - math.Floor(sector)
		localR := (rad - 0.53) / 0.15
		if localR >= 0 && localR <= 1 {
			dGlyph := evalRuneGlyph(localA, localR, spec.runeBits[idx])
			runeGlyph = math.Exp(-math.Pow(dGlyph/0.085, 2.0)) * 0.90
		}
	}

	// Soft ambient arcane energy halo.
	halo := math.Exp(-math.Pow((rad-0.62)/0.24, 2.0)) * 0.14

	sigil := math.Max(math.Max(outerRing, midRing), math.Max(innerRing, math.Max(coreRing, math.Max(star, math.Max(nodes, runeGlyph)))))
	total := sigil + halo
	edgeMask := 1.0 - Smoothstep(0.88, 0.98, rad)
	total *= edgeMask

	a = mediatexpack.Clamp01(Smoothstep(0.02, 0.88, total))
	if a <= 0.002 {
		return 0, 0, 0, 0, 0.5, 1.0, 0.5, 0.0
	}

	// Embossed relief height so the rune sigil catches specular highlights via normal map.
	h = mediatexpack.Clamp01(0.50 + 0.34*mediatexpack.Clamp01(sigil*edgeMask))

	// Luminous arcane core brightening toward incandescent white at peak sigil intensity.
	hot := mediatexpack.Clamp01((sigil - 0.58) * 1.45)
	r = mediatexpack.Clamp01(Lerp(tint.r, 1.0, hot))
	g = mediatexpack.Clamp01(Lerp(tint.g, 1.0, hot))
	b = mediatexpack.Clamp01(Lerp(tint.b, 1.0, hot))

	ao = mediatexpack.Clamp01(0.88 + 0.12*sigil)
	rough = mediatexpack.Clamp01(Lerp(0.62, 0.18, sigil))
	metal = mediatexpack.Clamp01(0.18 * sigil)
	return r, g, b, a, h, ao, rough, metal
}
