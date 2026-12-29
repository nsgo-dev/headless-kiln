package meshro

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrndhStyleBrick      = "brick"
	mrndhStyleTimber     = "timber"
	mrndhStyleIndustrial = "industrial"

	mrndhDefaultStyle  = mrndhStyleBrick
	mrndhDefaultBays   = 3
	mrndhMinBays       = 1
	mrndhMaxBays       = 5
	mrndhDefaultWidth  = 5.4
	mrndhMinWidth      = 3.0
	mrndhMaxWidth      = 12.0
	mrndhDefaultDepth  = 14.0
	mrndhMinDepth      = 6.0
	mrndhMaxDepth      = 40.0
	mrndhDefaultHeight = 7.2
	mrndhMinHeight     = 4.0
	mrndhMaxHeight     = 20.0
	mrndhDefaultLit    = true
	mrndhDefaultSeed   = int64(1)
)

var MeshroundhouseCommand = &clikit.Command{
	Name:    "meshroundhouse",
	Summary: "Generate procedural steam railway brick roundhouse, frontier timber engine house, and industrial diesel locomotive shed GLBs",
	Define:  mrndhDefine,
}

type mrndhOptions struct {
	Style  string
	Bays   int
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mrndhReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Bays      int        `json:"bays"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrndhResult struct {
	clikit.Result
	mrndhReport
}

func mrndhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		bays    int
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrndhDefaultStyle, "roundhouse `style`: brick, timber, or industrial")
	fs.IntVar(&bays, "bays", mrndhDefaultBays, "number of locomotive stall `bays` (1 to 5)")
	fs.Float64Var(&width, "width", mrndhDefaultWidth, "single stall bay front `width` in meters (3 to 12)")
	fs.Float64Var(&depth, "depth", mrndhDefaultDepth, "stall bay radial `depth` in meters (6 to 40)")
	fs.Float64Var(&height, "height", mrndhDefaultHeight, "main eave wall `height` in meters (4 to 20)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: swing or roll stall doors open")
	fs.BoolVar(&lit, "lit", mrndhDefaultLit, "enable warm doorway lantern and clerestory illumination")
	fs.Int64Var(&seed, "seed", mrndhDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh roundhouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh roundhouse needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mrndhValidStyle(style) {
			return clikit.Usagef("-style must be brick, timber, or industrial, got %q", style)
		}
		if bays < mrndhMinBays || bays > mrndhMaxBays {
			return clikit.Usagef("-bays must be in [%d, %d], got %d", mrndhMinBays, mrndhMaxBays, bays)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mrndhMinWidth || width > mrndhMaxWidth {
			return clikit.Usagef("-width must be finite in [%.0f, %.0f], got %v", mrndhMinWidth, mrndhMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrndhMinDepth || depth > mrndhMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.0f, %.0f], got %v", mrndhMinDepth, mrndhMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mrndhMinHeight || height > mrndhMaxHeight {
			return clikit.Usagef("-height must be finite in [%.0f, %.0f], got %v", mrndhMinHeight, mrndhMaxHeight, height)
		}

		opts := mrndhOptions{
			Style:  style,
			Bays:   bays,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mrndhWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrndhResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshroundhouse"},
			mrndhReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, bays=%d, width=%.2f, depth=%.2f, height=%.2f, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Bays, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrndhValidStyle(s string) bool {
	switch s {
	case mrndhStyleBrick, mrndhStyleTimber, mrndhStyleIndustrial:
		return true
	default:
		return false
	}
}

// mrndhRNG is a deterministic xorshift64* PRNG for repeatable detail offsets.
type mrndhRNG struct {
	state uint64
}

func mrndhNewRNG(seed int64) *mrndhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrndhRNG{state: s}
}

func (r *mrndhRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mrndhRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mrndhRNG) rangeF64(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

type mrndhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrndhBuckets struct {
	masonry *mrndhSubmesh
	trim    *mrndhSubmesh
	door    *mrndhSubmesh
	roof    *mrndhSubmesh
	iron    *mrndhSubmesh
	rail    *mrndhSubmesh
	floor   *mrndhSubmesh
	glass   *mrndhSubmesh
	light   *mrndhSubmesh
}

func mrndhNewBuckets() *mrndhBuckets {
	return &mrndhBuckets{
		masonry: &mrndhSubmesh{},
		trim:    &mrndhSubmesh{},
		door:    &mrndhSubmesh{},
		roof:    &mrndhSubmesh{},
		iron:    &mrndhSubmesh{},
		rail:    &mrndhSubmesh{},
		floor:   &mrndhSubmesh{},
		glass:   &mrndhSubmesh{},
		light:   &mrndhSubmesh{},
	}
}

func (b *mrndhBuckets) all() []*mrndhSubmesh {
	return []*mrndhSubmesh{b.masonry, b.trim, b.door, b.roof, b.iron, b.rail, b.floor, b.glass, b.light}
}

type mrndhPalette struct {
	masonryColor     [3]float64
	masonryRoughness float32
	trimColor        [3]float64
	trimRoughness    float32
	trimMetallic     float32
	doorColor        [3]float64
	doorRoughness    float32
	doorMetallic     float32
	roofColor        [3]float64
	roofRoughness    float32
	roofMetallic     float32
	ironColor        [3]float64
	railColor        [3]float64
	floorColor       [3]float64
	glassColor       [3]float64
	glassEmissive    [3]float32
	lightColor       [3]float64
	lightEmissive    [3]float32
}

func mrndhPaletteFor(style string, lit bool) mrndhPalette {
	pal := mrndhPalette{
		// Classic Victorian weathered red brick & warm limestone trim.
		masonryColor:     [3]float64{0.52, 0.21, 0.16},
		masonryRoughness: 0.86,
		trimColor:        [3]float64{0.76, 0.72, 0.64},
		trimRoughness:    0.78,
		trimMetallic:     0.0,
		doorColor:        [3]float64{0.24, 0.16, 0.11},
		doorRoughness:    0.74,
		doorMetallic:     0.0,
		roofColor:        [3]float64{0.22, 0.24, 0.27},
		roofRoughness:    0.76,
		roofMetallic:     0.06,
		ironColor:        [3]float64{0.17, 0.18, 0.20},
		railColor:        [3]float64{0.62, 0.64, 0.67},
		floorColor:       [3]float64{0.34, 0.33, 0.31},
		glassColor:       [3]float64{0.26, 0.34, 0.40},
		lightColor:       [3]float64{0.94, 0.84, 0.62},
	}

	switch style {
	case mrndhStyleTimber:
		// Frontier western board-and-batten timber & corrugated metal roof.
		pal.masonryColor = [3]float64{0.44, 0.29, 0.18}
		pal.masonryRoughness = 0.84
		pal.trimColor = [3]float64{0.25, 0.17, 0.11}
		pal.trimRoughness = 0.82
		pal.doorColor = [3]float64{0.48, 0.16, 0.13}
		pal.doorRoughness = 0.72
		pal.roofColor = [3]float64{0.44, 0.46, 0.48}
		pal.roofRoughness = 0.48
		pal.roofMetallic = 0.72
		pal.floorColor = [3]float64{0.32, 0.26, 0.20}
	case mrndhStyleIndustrial:
		// Early-20th-century poured concrete, structural steel & rolling doors.
		pal.masonryColor = [3]float64{0.58, 0.59, 0.57}
		pal.masonryRoughness = 0.84
		pal.trimColor = [3]float64{0.26, 0.30, 0.34}
		pal.trimRoughness = 0.46
		pal.trimMetallic = 0.68
		pal.doorColor = [3]float64{0.36, 0.39, 0.42}
		pal.doorRoughness = 0.44
		pal.doorMetallic = 0.74
		pal.roofColor = [3]float64{0.24, 0.26, 0.29}
		pal.roofRoughness = 0.52
		pal.roofMetallic = 0.56
		pal.floorColor = [3]float64{0.38, 0.39, 0.38}
		pal.lightColor = [3]float64{0.92, 0.94, 0.96}
	}

	if lit {
		if style == mrndhStyleIndustrial {
			pal.lightEmissive = [3]float32{2.1, 2.2, 2.35}
			pal.glassEmissive = [3]float32{0.36, 0.40, 0.44}
		} else {
			pal.lightEmissive = [3]float32{2.45, 1.80, 0.85}
			pal.glassEmissive = [3]float32{0.48, 0.34, 0.16}
		}
	} else {
		pal.lightColor = [3]float64{0.42, 0.40, 0.36}
	}

	return pal
}

// mrndhBay describes the local coordinate frame for one radial or straight stall bay.
// Local coordinates:
//   - u: lateral offset across the bay (+u is right along tangent dirT)
//   - y: vertical height above ground (y = 0)
//   - d: radial depth from front wall (d = 0) toward rear wall (d = depth)
type mrndhBay struct {
	index     int
	bays      int
	curved    bool
	centerAng float64
	halfAng   float64
	innerR    float64
	bayWidth  float64
	depth     float64
	height    float64
	originX   float64
	originZ   float64
	tx, tz    float64 // tangent (+u)
	rx, rz    float64 // depth (+d, away from turntable)
}

func mrndhMakeBays(opts mrndhOptions) []mrndhBay {
	bayAng := 0.0
	switch opts.Style {
	case mrndhStyleBrick:
		bayAng = 12.0 * math.Pi / 180.0
	case mrndhStyleTimber:
		bayAng = 10.0 * math.Pi / 180.0
	case mrndhStyleIndustrial:
		bayAng = 0.0
	}

	curved := bayAng > 1e-6
	innerR := 0.0
	if curved {
		innerR = opts.Width / (2.0 * math.Tan(bayAng*0.5))
	}

	res := make([]mrndhBay, opts.Bays)
	for i := 0; i < opts.Bays; i++ {
		offset := float64(i) - float64(opts.Bays-1)*0.5
		if curved {
			ang := offset * bayAng
			s, c := math.Sin(ang), math.Cos(ang)
			res[i] = mrndhBay{
				index:     i,
				bays:      opts.Bays,
				curved:    true,
				centerAng: ang,
				halfAng:   bayAng * 0.5,
				innerR:    innerR,
				bayWidth:  opts.Width,
				depth:     opts.Depth,
				height:    opts.Height,
				originX:   innerR * s,
				originZ:   innerR * (1.0 - c),
				tx:        c,
				tz:        s,
				rx:        s,
				rz:        -c,
			}
		} else {
			res[i] = mrndhBay{
				index:     i,
				bays:      opts.Bays,
				curved:    false,
				centerAng: 0,
				halfAng:   0,
				innerR:    0,
				bayWidth:  opts.Width,
				depth:     opts.Depth,
				height:    opts.Height,
				originX:   offset * opts.Width,
				originZ:   0,
				tx:        1,
				tz:        0,
				rx:        0,
				rz:        -1,
			}
		}
	}
	return res
}

func (bay mrndhBay) halfWidthAt(d float64) float64 {
	if !bay.curved {
		return bay.bayWidth * 0.5
	}
	return (bay.innerR + d) * math.Tan(bay.halfAng)
}

func (bay mrndhBay) pt(u, y, d float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(bay.originX + u*bay.tx + d*bay.rx),
		Y: float32(y),
		Z: float32(bay.originZ + u*bay.tz + d*bay.rz),
	}
}

func (bay mrndhBay) ptXZ(u, d float64) [2]float64 {
	return [2]float64{
		bay.originX + u*bay.tx + d*bay.rx,
		bay.originZ + u*bay.tz + d*bay.rz,
	}
}

// addBox places an axis-aligned box in the bay's local (u, y, d) coordinate frame.
func (bay mrndhBay) addBox(sm *mrndhSubmesh, u, y, d, sizeU, sizeY, sizeD float64) {
	p := bay.pt(u, y, d)
	mrndhAddRotBox(sm, float64(p.X), float64(p.Y), float64(p.Z), sizeU, sizeY, sizeD, 0, -bay.centerAng, 0)
}

// addRotBox places a locally rotated box (pitch around local U, yaw around Y, roll around local D) in the bay frame.
func (bay mrndhBay) addRotBox(sm *mrndhSubmesh, u, y, d, sizeU, sizeY, sizeD, pitch, localYaw, roll float64) {
	p := bay.pt(u, y, d)
	mrndhAddRotBox(sm, float64(p.X), float64(p.Y), float64(p.Z), sizeU, sizeY, sizeD, pitch, -bay.centerAng+localYaw, roll)
}

// addCylinderY places a vertical cylinder/frustum at bay-local (u, yBot, d).
func (bay mrndhBay) addCylinderY(sm *mrndhSubmesh, u, yBot, d, rBot, rTop, h float64, segs int) {
	p := bay.pt(u, yBot, d)
	mrndhAddCylinderY(sm, float64(p.X), float64(p.Y), float64(p.Z), rBot, rTop, h, segs)
}

// addWedgeSlab adds a trapezoidal prism spanning [u0L..u0R] at d0 and [u1L..u1R] at d1,
// with flat or sloped top/bottom heights.
func (bay mrndhBay) addWedgeSlab(sm *mrndhSubmesh, d0, d1, u0L, u0R, u1L, u1R, y0Bot, y0Top, y1Bot, y1Top float64) {
	fl := bay.ptXZ(u0L, d0)
	fr := bay.ptXZ(u0R, d0)
	br := bay.ptXZ(u1R, d1)
	bl := bay.ptXZ(u1L, d1)
	mrndhAddQuadPrism(sm, fl, fr, br, bl, y0Bot, y0Top, y1Bot, y1Top)
}

// addFullBayWedge spans the full lateral extent of the bay from d0 to d1 (with optional lateral margin).
func (bay mrndhBay) addFullBayWedge(sm *mrndhSubmesh, d0, d1, marginL, marginR, y0Bot, y0Top, y1Bot, y1Top float64) {
	hw0 := bay.halfWidthAt(d0)
	hw1 := bay.halfWidthAt(d1)
	bay.addWedgeSlab(sm, d0, d1, -hw0+marginL, hw0-marginR, -hw1+marginL, hw1-marginR, y0Bot, y0Top, y1Bot, y1Top)
}

func mrndhBuild(opts mrndhOptions) (*scenemodel.Built, mrndhReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrndhDefaultStyle
	}
	if !mrndhValidStyle(style) {
		return nil, mrndhReport{}, fmt.Errorf("gen mesh roundhouse: unsupported style %q", opts.Style)
	}
	baysCount := opts.Bays
	if baysCount == 0 {
		baysCount = mrndhDefaultBays
	}
	if baysCount < mrndhMinBays || baysCount > mrndhMaxBays {
		return nil, mrndhReport{}, fmt.Errorf("gen mesh roundhouse: invalid bays %d", opts.Bays)
	}
	width := opts.Width
	if width == 0 {
		width = mrndhDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mrndhMinWidth || width > mrndhMaxWidth {
		return nil, mrndhReport{}, fmt.Errorf("gen mesh roundhouse: invalid width %v", opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = mrndhDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mrndhMinDepth || depth > mrndhMaxDepth {
		return nil, mrndhReport{}, fmt.Errorf("gen mesh roundhouse: invalid depth %v", opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = mrndhDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mrndhMinHeight || height > mrndhMaxHeight {
		return nil, mrndhReport{}, fmt.Errorf("gen mesh roundhouse: invalid height %v", opts.Height)
	}

	normOpts := mrndhOptions{
		Style:  style,
		Bays:   baysCount,
		Width:  width,
		Depth:  depth,
		Height: height,
		Open:   opts.Open,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}

	rng := mrndhNewRNG(normOpts.Seed)
	b := mrndhNewBuckets()
	bays := mrndhMakeBays(normOpts)

	for i, bay := range bays {
		isLeftEnd := i == 0
		isRightEnd := i == len(bays)-1
		mrndhBuildFloorAndTrack(b, bay, normOpts, rng)
		mrndhBuildFrontFacadeAndDoor(b, bay, normOpts, rng, isLeftEnd, isRightEnd)
		mrndhBuildRearWallAndWindows(b, bay, normOpts, rng)
		mrndhBuildInteriorStructure(b, bay, normOpts, rng, isLeftEnd, isRightEnd)
		mrndhBuildRoofAndStacks(b, bay, normOpts, rng, isLeftEnd, isRightEnd)
		mrndhBuildLightingFixtures(b, bay, normOpts)
	}

	// Build outer closing end walls on left of bay 0 and right of last bay.
	mrndhBuildEndWall(b, bays[0], -1, normOpts, rng)
	mrndhBuildEndWall(b, bays[len(bays)-1], +1, normOpts, rng)

	// Style-specific exterior utilities (timber water standpipe, industrial overhead crane).
	if normOpts.Style == mrndhStyleTimber {
		mrndhBuildTimberWaterPipe(b, bays[len(bays)-1], normOpts)
	} else if normOpts.Style == mrndhStyleIndustrial {
		mrndhBuildIndustrialCrane(b, bays, normOpts)
	}

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mrndhPaletteFor(normOpts.Style, normOpts.Lit)
	type mrndhSlot struct {
		name      string
		sub       *mrndhSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  [3]float32
	}
	slots := []mrndhSlot{
		{name: "roundhouse_masonry", sub: b.masonry, color: pal.masonryColor, roughness: pal.masonryRoughness, metallic: 0.0},
		{name: "roundhouse_trim", sub: b.trim, color: pal.trimColor, roughness: pal.trimRoughness, metallic: pal.trimMetallic},
		{name: "roundhouse_door", sub: b.door, color: pal.doorColor, roughness: pal.doorRoughness, metallic: pal.doorMetallic},
		{name: "roundhouse_roof", sub: b.roof, color: pal.roofColor, roughness: pal.roofRoughness, metallic: pal.roofMetallic},
		{name: "roundhouse_iron", sub: b.iron, color: pal.ironColor, roughness: 0.42, metallic: 0.82},
		{name: "roundhouse_rail", sub: b.rail, color: pal.railColor, roughness: 0.28, metallic: 0.90},
		{name: "roundhouse_floor", sub: b.floor, color: pal.floorColor, roughness: 0.88, metallic: 0.0},
		{name: "roundhouse_glass", sub: b.glass, color: pal.glassColor, roughness: 0.14, metallic: 0.12, emissive: pal.glassEmissive},
		{name: "roundhouse_light", sub: b.light, color: pal.lightColor, roughness: 0.24, metallic: 0.0, emissive: pal.lightEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive: math3d.Vec3{
					X: sl.emissive[0],
					Y: sl.emissive[1],
					Z: sl.emissive[2],
				},
			},
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("roundhouse")
	if err := root.AddChild(node); err != nil {
		return nil, mrndhReport{}, fmt.Errorf("gen mesh roundhouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"roundhouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "roundhouse",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mrndhReport{
		Style:     normOpts.Style,
		Bays:      normOpts.Bays,
		Width:     normOpts.Width,
		Depth:     normOpts.Depth,
		Height:    normOpts.Height,
		Open:      normOpts.Open,
		Lit:       normOpts.Lit,
		Seed:      normOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrndhCleanVec3(bMin),
		BoundsMax: mrndhCleanVec3(bMax),
	}
	return built, rep, nil
}

// mrndhBuildFloorAndTrack builds the grounded apron, recessed inspection pit, steel rails, sleepers, and rear buffer stop.
func mrndhBuildFloorAndTrack(b *mrndhBuckets, bay mrndhBay, opts mrndhOptions, rng *mrndhRNG) {
	apronStart := -2.0
	slabTop := 0.24
	pitFloorTop := 0.04
	pitHalfW := 0.64
	pitStart := 1.6
	pitEnd := bay.depth - 2.0
	if pitEnd <= pitStart+1.0 {
		pitStart = bay.depth * 0.20
		pitEnd = bay.depth * 0.80
	}

	// Front approach apron + threshold slab up to pitStart.
	bay.addFullBayWedge(b.floor, apronStart, pitStart, 0, 0, 0, slabTop, 0, slabTop)
	// Rear floor slab behind pitEnd.
	bay.addFullBayWedge(b.floor, pitEnd, bay.depth+0.20, 0, 0, 0, slabTop, 0, slabTop)

	// Recessed inspection pit floor & flanking side decks.
	bay.addWedgeSlab(b.floor, pitStart, pitEnd, -pitHalfW, pitHalfW, -pitHalfW, pitHalfW, 0, pitFloorTop, 0, pitFloorTop)
	hwStart := bay.halfWidthAt(pitStart)
	hwEnd := bay.halfWidthAt(pitEnd)
	bay.addWedgeSlab(b.floor, pitStart, pitEnd, -hwStart, -pitHalfW, -hwEnd, -pitHalfW, 0, slabTop, 0, slabTop)
	bay.addWedgeSlab(b.floor, pitStart, pitEnd, pitHalfW, hwStart, pitHalfW, hwEnd, 0, slabTop, 0, slabTop)

	// Pit entry steps at the rear of the inspection pit.
	for s := 0; s < 3; s++ {
		stepH := pitFloorTop + float64(s+1)*(slabTop-pitFloorTop)/4.0
		stepD := pitEnd - 0.16 - float64(2-s)*0.22
		bay.addBox(b.trim, 0, stepH*0.5, stepD, pitHalfW*1.85, stepH, 0.22)
	}

	// Pit safety curb rails along both edges of the pit.
	for _, side := range []float64{-1, 1} {
		bay.addBox(b.iron, side*(pitHalfW+0.04), slabTop+0.015, (pitStart+pitEnd)*0.5, 0.08, 0.03, pitEnd-pitStart)
	}

	// Standard-gauge steel rails (1.435m gauge => half-gauge 0.7175m).
	halfGauge := math.Min(0.7175, bay.bayWidth*0.24)
	railStart := apronStart + 0.08
	railEnd := bay.depth - 1.15
	railLen := railEnd - railStart
	railMidD := (railStart + railEnd) * 0.5

	for _, side := range []float64{-1, 1} {
		u := side * halfGauge
		// Rail base flange, web, and polished rail head.
		bay.addBox(b.iron, u, slabTop+0.015, railMidD, 0.12, 0.03, railLen)
		bay.addBox(b.iron, u, slabTop+0.065, railMidD, 0.035, 0.08, railLen)
		bay.addBox(b.rail, u, slabTop+0.12, railMidD, 0.072, 0.045, railLen)
	}

	// Timber crossties / sleepers on the front apron and rear threshold.
	tieW := halfGauge*2.0 + 0.75
	for d := apronStart + 0.22; d < 0.0; d += 0.42 {
		jitter := rng.rangeF64(-0.015, 0.015)
		bay.addBox(b.door, jitter, slabTop+0.012, d, tieW, 0.028, 0.16)
	}
	for d := pitEnd + 0.25; d < railEnd-0.25; d += 0.48 {
		jitter := rng.rangeF64(-0.012, 0.012)
		bay.addBox(b.door, jitter, slabTop+0.012, d, tieW, 0.028, 0.16)
	}

	// Heavy steel wheel buffer stop at the rear of each stall.
	bufD := railEnd - 0.12
	bay.addBox(b.iron, 0, slabTop+0.68, bufD, halfGauge*2.0+0.36, 0.22, 0.18)
	for _, side := range []float64{-1, 1} {
		u := side * halfGauge
		// Front angled brace and rear anchor strut.
		bay.addRotBox(b.iron, u, slabTop+0.38, bufD-0.28, 0.09, 0.09, 0.85, -0.78, 0, 0)
		bay.addRotBox(b.iron, u, slabTop+0.38, bufD+0.24, 0.09, 0.09, 0.78, 0.72, 0, 0)
		// Twin spring buffer heads.
		bay.addBox(b.rail, u, slabTop+0.68, bufD-0.15, 0.24, 0.20, 0.10)
	}
}

// mrndhBuildFrontFacadeAndDoor builds the front piers, doorway header/arch, cornice, and open/closed stall doors.
func mrndhBuildFrontFacadeAndDoor(b *mrndhBuckets, bay mrndhBay, opts mrndhOptions, rng *mrndhRNG, isLeftEnd, isRightEnd bool) {
	hw := bay.halfWidthAt(0)
	wallT := 0.46
	slabTop := 0.24
	doorW := bay.bayWidth * 0.72
	if doorW > bay.bayWidth-0.85 {
		doorW = bay.bayWidth - 0.85
	}
	doorH := bay.height * 0.72
	if doorH > bay.height-1.15 {
		doorH = bay.height - 1.15
	}
	pierW := hw - doorW*0.5

	// Left and right front piers flanking the locomotive doorway.
	for _, side := range []float64{-1, 1} {
		u := side * (doorW*0.5 + pierW*0.5)
		bay.addBox(b.masonry, u, bay.height*0.5, wallT*0.5, pierW+0.04, bay.height, wallT)
		// Plinth base & decorative pilaster capital.
		bay.addBox(b.trim, u, slabTop+0.32, wallT*0.42, pierW+0.12, 0.64, wallT+0.14)
		bay.addBox(b.trim, u, bay.height-0.18, wallT*0.40, pierW+0.14, 0.28, wallT+0.18)
	}

	switch opts.Style {
	case mrndhStyleBrick:
		mrndhBuildBrickArchHeader(b, bay, doorW, doorH, wallT, hw)
		mrndhBuildSwingingStallDoors(b, bay, doorW, doorH, slabTop, opts.Open, true, rng)
	case mrndhStyleTimber:
		mrndhBuildTimberHeader(b, bay, doorW, doorH, wallT, hw)
		mrndhBuildSwingingStallDoors(b, bay, doorW, doorH, slabTop, opts.Open, false, rng)
	case mrndhStyleIndustrial:
		mrndhBuildIndustrialHeader(b, bay, doorW, doorH, wallT, hw)
		mrndhBuildRollingDoor(b, bay, doorW, doorH, slabTop, opts.Open)
	}

	// Front eave cornice / parapet fascia.
	corniceH := 0.34
	if opts.Style == mrndhStyleIndustrial {
		corniceH = 0.48
	}
	bay.addBox(b.trim, 0, bay.height+corniceH*0.42, wallT*0.35, hw*2.0+0.12, corniceH, wallT+0.26)
	if opts.Style == mrndhStyleBrick {
		// Corbelled brick dentil blocks beneath the limestone cornice.
		dentils := 7
		for k := 0; k < dentils; k++ {
			u := -hw*0.86 + float64(k)*(hw*1.72)/float64(dentils-1)
			bay.addBox(b.masonry, u, bay.height-0.10, -0.04, 0.16, 0.16, 0.14)
		}
	}

	// Extra corner stone/timber quoins on outer end piers.
	if isLeftEnd || isRightEnd {
		var endSides []float64
		if isLeftEnd {
			endSides = append(endSides, -1)
		}
		if isRightEnd {
			endSides = append(endSides, 1)
		}
		for _, s := range endSides {
			for y := 0.65; y < bay.height-0.4; y += 0.68 {
				bay.addBox(b.trim, s*(hw+0.03), y, wallT*0.46, 0.24, 0.30, wallT+0.16)
			}
		}
	}
}

func mrndhBuildBrickArchHeader(b *mrndhBuckets, bay mrndhBay, doorW, doorH, wallT, hw float64) {
	archRise := math.Min(doorW*0.26, (bay.height-doorH)*0.72)
	springY := doorH - archRise
	spandrelBot := doorH + 0.04
	spandrelH := bay.height - spandrelBot
	if spandrelH > 0.1 {
		bay.addBox(b.masonry, 0, spandrelBot+spandrelH*0.5, wallT*0.5, doorW+0.12, spandrelH, wallT)
	}

	// Stepped voussoir arch blocks + spandrel infill corners.
	segs := 11
	archThick := 0.30
	rx := doorW * 0.5
	ry := archRise
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		tm := (t0 + t1) * 0.5
		ang := math.Pi * (1.0 - tm) // pi (left) -> 0 (right)
		cx := (rx + archThick*0.42) * math.Cos(ang)
		cy := springY + (ry+archThick*0.42)*math.Sin(ang)
		segLen := math.Pi * (rx + ry) * 0.5 / float64(segs)
		roll := ang - math.Pi*0.5

		// Alternate brick and limestone voussoirs; center block is a protruding limestone keystone.
		if i == segs/2 {
			bay.addRotBox(b.trim, cx, cy+0.04, wallT*0.44, segLen*1.22, archThick*1.32, wallT+0.16, 0, 0, roll)
		} else if i%2 == 0 {
			bay.addRotBox(b.trim, cx, cy, wallT*0.46, segLen*1.04, archThick, wallT+0.08, 0, 0, roll)
		} else {
			bay.addRotBox(b.masonry, cx, cy, wallT*0.47, segLen*1.04, archThick, wallT+0.06, 0, 0, roll)
		}

		// Spandrel brick fill between arch extrados and spandrelBot.
		topY := springY + (ry+archThick*0.6)*math.Sin(ang)
		if topY < spandrelBot {
			fillH := spandrelBot - topY + 0.08
			bay.addBox(b.masonry, cx, topY+fillH*0.5, wallT*0.5, segLen*1.12, fillH, wallT*0.92)
		}
	}

	// Limestone impost blocks at arch springlines.
	for _, side := range []float64{-1, 1} {
		bay.addBox(b.trim, side*(doorW*0.5+0.12), springY, wallT*0.45, 0.34, 0.22, wallT+0.12)
	}
	_ = hw
}

func mrndhBuildTimberHeader(b *mrndhBuckets, bay mrndhBay, doorW, doorH, wallT, hw float64) {
	// Heavy timber header lintel beam + upper board-and-batten fascia wall.
	headerH := bay.height - doorH
	if headerH > 0.1 {
		bay.addBox(b.masonry, 0, doorH+headerH*0.5, wallT*0.5, doorW+0.12, headerH, wallT*0.78)
		// Vertical batten strips on upper header.
		for u := -doorW * 0.45; u <= doorW*0.46; u += 0.38 {
			bay.addBox(b.trim, u, doorH+headerH*0.5, 0.04, 0.07, headerH, 0.06)
		}
	}
	// Heavy horizontal timber beam across full bay above the doorway.
	bay.addBox(b.trim, 0, doorH+0.16, wallT*0.44, hw*2.0, 0.32, wallT+0.12)
	// Diagonal timber knee braces inside the doorway corners.
	for _, side := range []float64{-1, 1} {
		bay.addRotBox(b.trim, side*(doorW*0.5-0.30), doorH-0.30, wallT*0.45, 0.18, 0.85, 0.18, 0, 0, side*0.78)
	}
}

func mrndhBuildIndustrialHeader(b *mrndhBuckets, bay mrndhBay, doorW, doorH, wallT, hw float64) {
	// Steel I-beam lintel & concrete upper spandrel wall.
	bay.addBox(b.trim, 0, doorH+0.18, wallT*0.46, doorW+0.40, 0.36, wallT+0.10)
	spandrelBot := doorH + 0.36
	spandrelH := bay.height - spandrelBot
	if spandrelH > 0.1 {
		bay.addBox(b.masonry, 0, spandrelBot+spandrelH*0.5, wallT*0.5, doorW+0.12, spandrelH, wallT)
	}
	// Horizontal concrete belt course across the facade.
	bay.addBox(b.trim, 0, doorH+0.42, 0.02, hw*2.0, 0.12, 0.10)
}

// mrndhBuildSwingingStallDoors builds heavy double timber stall doors with upper transom panes and iron strap hinges.
func mrndhBuildSwingingStallDoors(b *mrndhBuckets, bay mrndhBay, doorW, doorH, slabTop float64, open, arched bool, rng *mrndhRNG) {
	leafW := doorW*0.5 - 0.03
	leafH := doorH - slabTop - 0.14
	if arched {
		// Fit cleanly below the arch springline with a slight arched crown shoulder.
		leafH = doorH - slabTop - math.Min(doorW*0.18, 0.85)
	}
	leafT := 0.12
	baseY := slabTop + 0.14

	for _, side := range []float64{-1, 1} {
		hingeU := side * (doorW * 0.5)
		hingeD := 0.14

		// When closed, leaf extends inward toward u=0; when open, swings outward ~105 deg toward apron.
		swingAng := 0.0
		if open {
			swingAng = side * (102.0 + rng.rangeF64(-4.0, 4.0)) * math.Pi / 180.0
		}

		// Local center of leaf relative to hinge: (-side * leafW/2, 0) when swingAng=0.
		localX := -side * leafW * 0.5
		cosA, sinA := math.Cos(swingAng), math.Sin(swingAng)
		// Rotate around hinge in bay (u, d) plane (positive swingAng swings frontward toward -d).
		cu := hingeU + localX*cosA
		cd := hingeD - math.Abs(localX*sinA)
		yaw := side * math.Abs(swingAng)
		if !open {
			yaw = 0
		}

		// Main timber door leaf.
		bay.addRotBox(b.door, cu, baseY+leafH*0.5, cd, leafW, leafH, leafT, 0, yaw, 0)

		// Recessed upper multi-pane glass transom window on each leaf.
		winH := leafH * 0.24
		winY := baseY + leafH*0.76
		bay.addRotBox(b.glass, cu, winY, cd, leafW*0.72, winH, leafT+0.02, 0, yaw, 0)
		// Vertical mullion & horizontal transom bar over the door glass.
		bay.addRotBox(b.trim, cu, winY, cd, 0.06, winH+0.04, leafT+0.04, 0, yaw, 0)
		bay.addRotBox(b.trim, cu, winY, cd, leafW*0.76, 0.06, leafT+0.04, 0, yaw, 0)

		// Lower X-bracing rails & framing stiles.
		bay.addRotBox(b.trim, cu, baseY+leafH*0.32, cd, leafW*0.92, 0.12, leafT+0.03, 0, yaw, 0)
		bay.addRotBox(b.trim, cu, baseY+leafH*0.56, cd, leafW*0.92, 0.12, leafT+0.03, 0, yaw, 0)
		bay.addRotBox(b.trim, cu, baseY+0.10, cd, leafW*0.96, 0.14, leafT+0.03, 0, yaw, 0)

		// Three wrought-iron strap hinges per door leaf.
		for _, frac := range []float64{0.16, 0.50, 0.84} {
			hy := baseY + leafH*frac
			// Strap spans 55% of leaf width from the hinge edge.
			strapLocalX := -side * leafW * 0.28
			su := hingeU + strapLocalX*cosA
			sd := hingeD - math.Abs(strapLocalX*sinA)
			bay.addRotBox(b.iron, su, hy, sd, leafW*0.56, 0.08, leafT+0.05, 0, yaw, 0)
			// Hinge pintle barrel.
			bay.addCylinderY(b.iron, hingeU, hy-0.08, hingeD-0.04, 0.045, 0.045, 0.16, 8)
		}
	}
}

// mrndhBuildRollingDoor builds an industrial corrugated steel rolling shutter door with overhead barrel housing.
func mrndhBuildRollingDoor(b *mrndhBuckets, bay mrndhBay, doorW, doorH, slabTop float64, open bool) {
	// Overhead steel roller barrel hood.
	bay.addBox(b.iron, 0, doorH-0.22, 0.26, doorW+0.24, 0.44, 0.44)
	// Vertical steel side guide channels.
	for _, side := range []float64{-1, 1} {
		bay.addBox(b.iron, side*(doorW*0.5-0.05), slabTop+(doorH-slabTop)*0.5, 0.20, 0.10, doorH-slabTop, 0.14)
	}

	// Shutter curtain height depends on -open.
	curtainBot := slabTop + 0.16
	if open {
		curtainBot = doorH - 0.72
	}
	curtainTop := doorH - 0.40
	curtainH := curtainTop - curtainBot
	if curtainH > 0.08 {
		bay.addBox(b.door, 0, curtainBot+curtainH*0.5, 0.20, doorW-0.12, curtainH, 0.08)
		// Horizontal corrugated shutter ribs.
		for y := curtainBot + 0.16; y < curtainTop-0.08; y += 0.26 {
			bay.addBox(b.trim, 0, y, 0.16, doorW-0.14, 0.05, 0.04)
		}
		// Bottom rubber/steel weather bar & pull handles.
		bay.addBox(b.iron, 0, curtainBot+0.05, 0.19, doorW-0.10, 0.10, 0.12)
	}
}

// mrndhBuildRearWallAndWindows builds the curved/straight outer rear wall with two tall industrial multi-pane windows per bay.
func mrndhBuildRearWallAndWindows(b *mrndhBuckets, bay mrndhBay, opts mrndhOptions, rng *mrndhRNG) {
	rearD := bay.depth
	wallT := 0.44
	hw := bay.halfWidthAt(rearD)
	slabTop := 0.24
	sillY := slabTop + 1.25
	winTopY := bay.height - 1.10
	winH := winTopY - sillY
	if winH < 1.2 {
		winH = 1.2
		winTopY = sillY + winH
	}

	// Lower dado wall from ground to window sill across full outer bay width.
	bay.addBox(b.masonry, 0, sillY*0.5, rearD-wallT*0.5, hw*2.0+0.08, sillY, wallT)
	// Upper spandrel wall above windows to eave.
	upperH := bay.height - winTopY
	bay.addBox(b.masonry, 0, winTopY+upperH*0.5, rearD-wallT*0.5, hw*2.0+0.08, upperH, wallT)
	// Continuous sill ledge & rear eave cornice.
	bay.addBox(b.trim, 0, sillY+0.06, rearD-wallT*0.5, hw*2.0+0.12, 0.16, wallT+0.14)
	bay.addBox(b.trim, 0, bay.height+0.14, rearD-wallT*0.45, hw*2.0+0.16, 0.30, wallT+0.24)

	// Two large multi-pane industrial windows separated by a center masonry pier and flanked by corner piers.
	winW := hw * 0.62
	centerPierW := hw*2.0 - 2.0*winW - 0.90
	if centerPierW < 0.45 {
		centerPierW = 0.45
		winW = (hw*2.0 - centerPierW - 0.80) * 0.5
	}
	sidePierW := (hw*2.0 - 2.0*winW - centerPierW) * 0.5

	// Center pier and outer flanking piers between sillY and winTopY.
	bay.addBox(b.masonry, 0, sillY+winH*0.5, rearD-wallT*0.5, centerPierW, winH, wallT)
	for _, side := range []float64{-1, 1} {
		bay.addBox(b.masonry, side*(hw-sidePierW*0.5), sillY+winH*0.5, rearD-wallT*0.5, sidePierW+0.08, winH, wallT)
		// Exterior buttress pilaster at bay seam.
		bay.addBox(b.trim, side*(hw-0.12), bay.height*0.5, rearD+0.06, 0.36, bay.height, 0.22)
	}

	// Build both multi-pane windows.
	for _, side := range []float64{-1, 1} {
		wu := side * (centerPierW*0.5 + winW*0.5)
		mrndhAddIndustrialWindow(b, bay, wu, sillY, rearD-wallT*0.5, winW, winH, wallT, 3, 4)
		// Header lintel over window.
		bay.addBox(b.trim, wu, winTopY+0.12, rearD-wallT*0.5, winW+0.28, 0.24, wallT+0.10)
	}
	_ = rng
}

func mrndhAddIndustrialWindow(b *mrndhBuckets, bay mrndhBay, u, sillY, d, w, h, wallT float64, cols, rows int) {
	// Glazing plane.
	bay.addBox(b.glass, u, sillY+h*0.5, d, w-0.06, h-0.06, 0.05)
	// Outer steel/wood sash frame.
	frameT := 0.09
	bay.addBox(b.iron, u-w*0.5+frameT*0.5, sillY+h*0.5, d, frameT, h, wallT*0.42)
	bay.addBox(b.iron, u+w*0.5-frameT*0.5, sillY+h*0.5, d, frameT, h, wallT*0.42)
	bay.addBox(b.iron, u, sillY+frameT*0.5, d, w, frameT, wallT*0.42)
	bay.addBox(b.iron, u, sillY+h-frameT*0.5, d, w, frameT, wallT*0.42)
	// Interior mullions.
	for c := 1; c < cols; c++ {
		mu := u - w*0.5 + w*float64(c)/float64(cols)
		bay.addBox(b.iron, mu, sillY+h*0.5, d, 0.045, h-0.08, 0.09)
	}
	for r := 1; r < rows; r++ {
		my := sillY + h*float64(r)/float64(rows)
		bay.addBox(b.iron, u, my, d, w-0.08, 0.045, 0.09)
	}
}

// mrndhBuildInteriorStructure builds interior dividing columns between stalls and overhead roof trusses.
func mrndhBuildInteriorStructure(b *mrndhBuckets, bay mrndhBay, opts mrndhOptions, rng *mrndhRNG, isLeftEnd, isRightEnd bool) {
	slabTop := 0.24
	colMat := b.trim
	if opts.Style == mrndhStyleIndustrial {
		colMat = b.iron
	}

	// Interior structural columns along the right dividing line between adjacent bays (skip outer end wall).
	if !isRightEnd {
		colDepths := []float64{bay.depth * 0.30, bay.depth * 0.65}
		for _, cd := range colDepths {
			hw := bay.halfWidthAt(cd)
			colH := bay.height - slabTop + 0.15
			bay.addBox(colMat, hw, slabTop+colH*0.5, cd, 0.32, colH, 0.32)
			// Concrete pedestal foot.
			bay.addBox(b.floor, hw, slabTop+0.20, cd, 0.48, 0.40, 0.48)
		}
		// Longitudinal radial girder connecting front pier, interior columns, and rear wall.
		hwFront := bay.halfWidthAt(0.3)
		hwRear := bay.halfWidthAt(bay.depth - 0.3)
		bay.addWedgeSlab(colMat, 0.3, bay.depth-0.3, hwFront-0.16, hwFront+0.16, hwRear-0.16, hwRear+0.16,
			bay.height-0.42, bay.height-0.04, bay.height-0.42, bay.height-0.04)
	}

	// Overhead transverse tie beams across the stall bay.
	for _, frac := range []float64{0.30, 0.65} {
		d := bay.depth * frac
		hw := bay.halfWidthAt(d)
		bay.addBox(b.iron, 0, bay.height-0.24, d, hw*2.0-0.20, 0.24, 0.20)
	}
	_ = isLeftEnd
	_ = rng
}

// mrndhBuildRoofAndStacks builds the pitched/sawtooth roof, clerestory monitor skylight, and locomotive smoke jacks.
func mrndhBuildRoofAndStacks(b *mrndhBuckets, bay mrndhBay, opts mrndhOptions, rng *mrndhRNG, isLeftEnd, isRightEnd bool) {
	eaveY := bay.height + 0.08
	deckT := 0.24
	overhangF := -0.45
	overhangR := bay.depth + 0.45

	switch opts.Style {
	case mrndhStyleBrick:
		mrndhBuildBrickClerestoryRoof(b, bay, eaveY, deckT, overhangF, overhangR, isLeftEnd, isRightEnd)
		mrndhBuildCastIronSmokeJack(b, bay, eaveY+0.68, bay.depth*0.20, 0.42, 2.55+rng.rangeF64(-0.10, 0.10))
	case mrndhStyleTimber:
		mrndhBuildTimberCorrugatedRoof(b, bay, eaveY, deckT, overhangF, overhangR, isLeftEnd, isRightEnd)
		mrndhBuildTimberSmokeHood(b, bay, eaveY+0.78, bay.depth*0.24, 2.25+rng.rangeF64(-0.10, 0.10))
	case mrndhStyleIndustrial:
		mrndhBuildIndustrialSawtoothRoof(b, bay, eaveY, deckT, overhangF, overhangR)
		mrndhBuildIndustrialVentStack(b, bay, eaveY+1.55, bay.depth*0.22)
	}
}

func mrndhBuildBrickClerestoryRoof(b *mrndhBuckets, bay mrndhBay, eaveY, deckT, dFront, dRear float64, isLeftEnd, isRightEnd bool) {
	monStart := bay.depth * 0.32
	monEnd := bay.depth * 0.66
	monMid := (monStart + monEnd) * 0.5
	roofMidY := eaveY + 0.85
	monWallH := 1.35
	monTopY := roofMidY + monWallH
	monPeakY := monTopY + 0.65

	// Front lower pitched slate roof deck.
	bay.addFullBayWedge(b.roof, dFront, monStart+0.08, 0, 0, eaveY-deckT, eaveY, roofMidY-deckT, roofMidY)
	// Rear lower pitched slate roof deck.
	bay.addFullBayWedge(b.roof, monEnd-0.08, dRear, 0, 0, roofMidY-deckT, roofMidY, eaveY-deckT, eaveY)

	// Clerestory monitor front & back glazed skylight bands.
	for _, md := range []float64{monStart, monEnd} {
		hw := bay.halfWidthAt(md)
		// Base curb & top sill.
		bay.addBox(b.trim, 0, roofMidY+0.12, md, hw*2.0+0.04, 0.24, 0.26)
		bay.addBox(b.trim, 0, monTopY-0.08, md, hw*2.0+0.04, 0.18, 0.26)
		// Continuous clerestory window panes & mullions.
		winH := monWallH - 0.36
		bay.addBox(b.glass, 0, roofMidY+0.24+winH*0.5, md, hw*2.0-0.16, winH, 0.08)
		mullions := 5
		for m := 0; m <= mullions; m++ {
			mu := -hw + 0.08 + (hw*2.0-0.16)*float64(m)/float64(mullions)
			bay.addBox(b.iron, mu, roofMidY+0.24+winH*0.5, md, 0.09, winH+0.04, 0.14)
		}
	}

	// Clerestory pitched cap roof (front and back slopes meeting at monMid ridge).
	bay.addFullBayWedge(b.roof, monStart-0.30, monMid, 0, 0, monTopY-0.14, monTopY+0.06, monPeakY-0.16, monPeakY+0.04)
	bay.addFullBayWedge(b.roof, monMid, monEnd+0.30, 0, 0, monPeakY-0.16, monPeakY+0.04, monTopY-0.14, monTopY+0.06)
	// Ridge cap flashing along monitor peak.
	hwPeak := bay.halfWidthAt(monMid)
	bay.addBox(b.iron, 0, monPeakY+0.08, monMid, hwPeak*2.0+0.08, 0.14, 0.26)

	// Close the monitor end gables on the first and last bays.
	if isLeftEnd {
		hwS, hwE := bay.halfWidthAt(monStart), bay.halfWidthAt(monEnd)
		bay.addWedgeSlab(b.masonry, monStart, monEnd, -hwS, -hwS+0.26, -hwE, -hwE+0.26, roofMidY, monTopY+0.35, roofMidY, monTopY+0.35)
	}
	if isRightEnd {
		hwS, hwE := bay.halfWidthAt(monStart), bay.halfWidthAt(monEnd)
		bay.addWedgeSlab(b.masonry, monStart, monEnd, hwS-0.26, hwS, hwE-0.26, hwE, roofMidY, monTopY+0.35, roofMidY, monTopY+0.35)
	}
}

func mrndhBuildTimberCorrugatedRoof(b *mrndhBuckets, bay mrndhBay, eaveY, deckT, dFront, dRear float64, isLeftEnd, isRightEnd bool) {
	ridgeD := bay.depth * 0.44
	peakY := eaveY + 1.55

	// Main pitched corrugated metal roof decks.
	bay.addFullBayWedge(b.roof, dFront, ridgeD, 0, 0, eaveY-deckT, eaveY, peakY-deckT, peakY)
	bay.addFullBayWedge(b.roof, ridgeD, dRear, 0, 0, peakY-deckT, peakY, eaveY-deckT, eaveY)

	// Corrugated metal standing-seam ribs along the roof slope.
	ribs := 6
	for r := 0; r < ribs; r++ {
		frac := -0.44 + 0.88*float64(r)/float64(ribs-1)
		uF := frac * bay.halfWidthAt(dFront) * 2.0
		uM := frac * bay.halfWidthAt(ridgeD) * 2.0
		uR := frac * bay.halfWidthAt(dRear) * 2.0
		bay.addWedgeSlab(b.iron, dFront, ridgeD, uF-0.04, uF+0.04, uM-0.04, uM+0.04, eaveY, eaveY+0.07, peakY, peakY+0.07)
		bay.addWedgeSlab(b.iron, ridgeD, dRear, uM-0.04, uM+0.04, uR-0.04, uR+0.04, peakY, peakY+0.07, eaveY, eaveY+0.07)
	}

	// Raised wooden ridge ventilation monitor along the crest.
	ventStart := ridgeD - 0.95
	ventEnd := ridgeD + 0.95
	ventTop := peakY + 0.85
	for _, vd := range []float64{ventStart, ventEnd} {
		hw := bay.halfWidthAt(vd)
		bay.addBox(b.trim, 0, peakY+0.35, vd, hw*2.0, 0.72, 0.16)
		bay.addBox(b.glass, 0, peakY+0.36, vd, hw*2.0-0.24, 0.34, 0.20)
	}
	bay.addFullBayWedge(b.roof, ventStart-0.25, ventEnd+0.25, 0, 0, ventTop-0.10, ventTop+0.08, ventTop-0.10, ventTop+0.08)

	// Exposed timber rafter tails under the front eave.
	for r := 0; r < 5; r++ {
		u := -bay.halfWidthAt(0)*0.82 + bay.halfWidthAt(0)*1.64*float64(r)/4.0
		bay.addBox(b.trim, u, eaveY-0.28, -0.18, 0.12, 0.18, 0.52)
	}

	if isLeftEnd {
		hwS, hwE := bay.halfWidthAt(ventStart), bay.halfWidthAt(ventEnd)
		bay.addWedgeSlab(b.masonry, ventStart, ventEnd, -hwS, -hwS+0.18, -hwE, -hwE+0.18, peakY-0.1, ventTop, peakY-0.1, ventTop)
	}
	if isRightEnd {
		hwS, hwE := bay.halfWidthAt(ventStart), bay.halfWidthAt(ventEnd)
		bay.addWedgeSlab(b.masonry, ventStart, ventEnd, hwS-0.18, hwS, hwE-0.18, hwE, peakY-0.1, ventTop, peakY-0.1, ventTop)
	}
}

func mrndhBuildIndustrialSawtoothRoof(b *mrndhBuckets, bay mrndhBay, eaveY, deckT, dFront, dRear float64) {
	// Three sawtooth north-light skylight bays running across the locomotive shed.
	teeth := 3
	span := dRear - dFront
	toothLen := span / float64(teeth)
	toothRise := 1.65

	for t := 0; t < teeth; t++ {
		d0 := dFront + float64(t)*toothLen
		dPeak := d0 + toothLen*0.26
		d1 := d0 + toothLen

		// Steep glazed skylight face (d0 -> dPeak).
		bay.addFullBayWedge(b.glass, d0+0.04, dPeak-0.04, 0.08, 0.08, eaveY, eaveY+0.12, eaveY+toothRise-0.12, eaveY+toothRise)
		// Steel skylight mullions along the steep glazed slope.
		hw0 := bay.halfWidthAt(d0)
		for m := 0; m <= 4; m++ {
			u := -hw0 + 0.06 + (hw0*2.0-0.12)*float64(m)/4.0
			bay.addWedgeSlab(b.iron, d0, dPeak, u-0.05, u+0.05, u-0.05, u+0.05, eaveY-0.02, eaveY+0.16, eaveY+toothRise-0.16, eaveY+toothRise+0.04)
		}
		// Sloped steel roof deck (dPeak -> d1).
		bay.addFullBayWedge(b.roof, dPeak-0.06, d1+0.04, 0, 0, eaveY+toothRise-deckT, eaveY+toothRise+0.04, eaveY-deckT, eaveY+0.04)
		// Sawtooth steel ridge flashing.
		bay.addBox(b.iron, 0, eaveY+toothRise+0.08, dPeak, hw0*2.0+0.06, 0.12, 0.22)
	}
}

// mrndhBuildCastIronSmokeJack builds a classic tapered cast-iron roundhouse chimney with collar and rain cap.
func mrndhBuildCastIronSmokeJack(b *mrndhBuckets, bay mrndhBay, baseY, d, radius, height float64) {
	// Square flashing curb at roof penetration.
	bay.addBox(b.iron, 0, baseY+0.16, d, radius*2.7, 0.36, radius*2.7)
	// Tapered flue hood rising from roof.
	bay.addCylinderY(b.iron, 0, baseY+0.30, d, radius*1.25, radius*0.78, 0.72, 12)
	// Tall cylindrical cast-iron stack.
	stackBase := baseY + 1.00
	stackH := height - 1.00
	if stackH < 0.8 {
		stackH = 0.8
	}
	bay.addCylinderY(b.iron, 0, stackBase, d, radius*0.78, radius*0.74, stackH, 12)
	// Reinforcement collar band & guy-wire ring.
	bay.addCylinderY(b.iron, 0, stackBase+stackH*0.58, d, radius*0.92, radius*0.92, 0.14, 12)
	// Four rain-cap support struts + flared conical hood.
	capY := stackBase + stackH + 0.24
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		su := math.Cos(ang) * radius * 0.62
		sd := d + math.Sin(ang)*radius*0.62
		bay.addBox(b.iron, su, stackBase+stackH+0.12, sd, 0.05, 0.26, 0.05)
	}
	bay.addCylinderY(b.iron, 0, capY, d, radius*1.32, radius*0.18, 0.36, 12)
}

// mrndhBuildTimberSmokeHood builds a frontier flared rectangular sheet-metal smoke hood with stovepipe chimney.
func mrndhBuildTimberSmokeHood(b *mrndhBuckets, bay mrndhBay, baseY, d, height float64) {
	// Wide rectangular sheet-metal base box.
	bay.addBox(b.iron, 0, baseY+0.25, d, 1.15, 0.55, 1.35)
	bay.addBox(b.iron, 0, baseY+0.68, d, 0.76, 0.38, 0.88)
	// Tall cylindrical stovepipe & conical rain cap.
	bay.addCylinderY(b.iron, 0, baseY+0.84, d, 0.28, 0.26, height-0.80, 10)
	bay.addCylinderY(b.iron, 0, baseY+height+0.16, d, 0.52, 0.08, 0.30, 10)
}

// mrndhBuildIndustrialVentStack builds a compact diesel-era turbine exhaust ventilator stack.
func mrndhBuildIndustrialVentStack(b *mrndhBuckets, bay mrndhBay, baseY, d float64) {
	bay.addBox(b.iron, 0, baseY+0.18, d, 0.96, 0.40, 0.96)
	bay.addCylinderY(b.iron, 0, baseY+0.36, d, 0.38, 0.38, 0.82, 12)
	bay.addCylinderY(b.trim, 0, baseY+1.16, d, 0.54, 0.44, 0.26, 12)
}

// mrndhBuildLightingFixtures mounts exterior doorway lamps and interior overhead bay pendant lights.
func mrndhBuildLightingFixtures(b *mrndhBuckets, bay mrndhBay, opts mrndhOptions) {
	doorH := bay.height * 0.72
	if doorH > bay.height-1.15 {
		doorH = bay.height - 1.15
	}
	lampY := math.Min(bay.height-0.48, doorH+0.42)

	// Exterior doorway fixture centered above each stall door.
	if opts.Style == mrndhStyleIndustrial {
		// Angled floodlight housing on steel bracket.
		bay.addBox(b.iron, 0, lampY+0.12, -0.22, 0.12, 0.12, 0.48)
		bay.addRotBox(b.iron, 0, lampY, -0.44, 0.56, 0.22, 0.24, 0.42, 0, 0)
		bay.addRotBox(b.light, 0, lampY-0.06, -0.46, 0.48, 0.08, 0.18, 0.42, 0, 0)
	} else {
		// Classic gooseneck wall bracket + dome shade + glowing lantern globe.
		bay.addBox(b.iron, 0, lampY+0.16, -0.22, 0.08, 0.08, 0.48)
		bay.addBox(b.iron, 0, lampY+0.08, -0.44, 0.08, 0.22, 0.08)
		bay.addCylinderY(b.iron, 0, lampY-0.04, -0.44, 0.26, 0.09, 0.14, 10)
		bay.addCylinderY(b.light, 0, lampY-0.22, -0.44, 0.11, 0.13, 0.20, 10)
	}

	// Two interior overhead pendant lamps hanging down the centerline of each stall bay.
	for _, frac := range []float64{0.34, 0.70} {
		ld := bay.depth * frac
		rodTop := bay.height - 0.18
		lampPos := bay.height - 1.05
		bay.addCylinderY(b.iron, 0, lampPos+0.14, ld, 0.03, 0.03, rodTop-lampPos-0.14, 6)
		bay.addCylinderY(b.iron, 0, lampPos+0.04, ld, 0.30, 0.10, 0.14, 10)
		bay.addCylinderY(b.light, 0, lampPos-0.12, ld, 0.12, 0.14, 0.18, 10)
	}
}

// mrndhBuildEndWall closes the left (side=-1) or right (side=+1) radial side of the roundhouse sector.
func mrndhBuildEndWall(b *mrndhBuckets, bay mrndhBay, side float64, opts mrndhOptions, rng *mrndhRNG) {
	wallT := 0.44
	hw0 := bay.halfWidthAt(0)
	hw1 := bay.halfWidthAt(bay.depth)

	var u0L, u0R, u1L, u1R float64
	if side < 0 {
		u0L, u0R = -hw0-wallT*0.5, -hw0+wallT*0.5
		u1L, u1R = -hw1-wallT*0.5, -hw1+wallT*0.5
	} else {
		u0L, u0R = hw0-wallT*0.5, hw0+wallT*0.5
		u1L, u1R = hw1-wallT*0.5, hw1+wallT*0.5
	}

	// Main end wall body from ground to eave height.
	bay.addWedgeSlab(b.masonry, 0, bay.depth, u0L, u0R, u1L, u1R, 0, bay.height, 0, bay.height)
	// End wall coping / roof gable fascia cap.
	bay.addWedgeSlab(b.trim, -0.10, bay.depth+0.10, u0L-0.06, u0R+0.06, u1L-0.06, u1R+0.06, bay.height, bay.height+0.32, bay.height, bay.height+0.32)

	// Exterior pilasters & side industrial windows along the end wall.
	pilasters := 4
	for p := 0; p <= pilasters; p++ {
		d := bay.depth * float64(p) / float64(pilasters)
		hw := bay.halfWidthAt(d)
		pu := side * (hw + wallT*0.5 + 0.08)
		bay.addBox(b.trim, pu, bay.height*0.5, d, 0.24, bay.height, 0.36)
	}

	// Recessed side windows between pilasters.
	winSill := 1.85
	winH := math.Min(2.6, bay.height-2.9)
	if winH > 0.9 {
		for p := 0; p < pilasters; p++ {
			dMid := bay.depth * (float64(p) + 0.5) / float64(pilasters)
			hw := bay.halfWidthAt(dMid)
			wu := side * (hw + wallT*0.5 + 0.02)
			winLen := (bay.depth / float64(pilasters)) * 0.58
			bay.addBox(b.glass, wu, winSill+winH*0.5, dMid, 0.06, winH, winLen)
			bay.addBox(b.trim, wu, winSill-0.06, dMid, 0.18, 0.14, winLen+0.20)
			bay.addBox(b.trim, wu, winSill+winH+0.08, dMid, 0.16, 0.18, winLen+0.20)
			// Vertical window mullions.
			bay.addBox(b.iron, wu, winSill+winH*0.5, dMid, 0.09, winH, 0.05)
			bay.addBox(b.iron, wu, winSill+winH*0.5, dMid, 0.09, 0.05, winLen)
		}
	}
	_ = opts
	_ = rng
}

// mrndhBuildTimberWaterPipe adds a frontier wooden water-supply standpipe & valve along the right end wall.
func mrndhBuildTimberWaterPipe(b *mrndhBuckets, rightBay mrndhBay, opts mrndhOptions) {
	d := rightBay.depth * 0.28
	hw := rightBay.halfWidthAt(d)
	u := hw + 0.72
	// Vertical wooden stave standpipe + iron hoops.
	pipeH := rightBay.height * 0.78
	rightBay.addCylinderY(b.door, u, 0.0, d, 0.20, 0.20, pipeH, 10)
	for y := 0.6; y < pipeH-0.3; y += 0.95 {
		rightBay.addCylinderY(b.iron, u, y, d, 0.22, 0.22, 0.07, 10)
	}
	// Horizontal iron feeder pipe connecting into the engine house wall + valve wheel.
	rightBay.addBox(b.iron, u-0.36, pipeH*0.65, d, 0.72, 0.14, 0.14)
	rightBay.addBox(b.iron, u, pipeH*0.65, d-0.22, 0.34, 0.34, 0.06)
	_ = opts
}

// mrndhBuildIndustrialCrane adds an overhead bridge crane girder & hoist trolley spanning all industrial bays.
func mrndhBuildIndustrialCrane(b *mrndhBuckets, bays []mrndhBay, opts mrndhOptions) {
	if len(bays) == 0 {
		return
	}
	craneY := opts.Height - 0.95
	craneD := opts.Depth * 0.48
	totalW := float64(len(bays))*opts.Width - 0.55

	// Twin overhead bridge girders spanning all bays in straight industrial layout.
	centerBay := bays[len(bays)/2]
	var centerU float64
	if len(bays)%2 == 0 {
		centerU = -opts.Width * 0.5
	}
	centerBay.addBox(b.rail, centerU, craneY, craneD-0.26, totalW, 0.34, 0.16)
	centerBay.addBox(b.rail, centerU, craneY, craneD+0.26, totalW, 0.34, 0.16)
	// Hoist trolley carriage & hook block suspended over the center bay.
	centerBay.addBox(b.iron, centerU, craneY+0.26, craneD, 0.95, 0.32, 0.82)
	centerBay.addCylinderY(b.iron, centerU, craneY-0.95, craneD, 0.04, 0.04, 1.05, 8)
	centerBay.addBox(b.rail, centerU, craneY-1.08, craneD, 0.26, 0.30, 0.22)
}

func mrndhWriteGLB(outPath string, opts mrndhOptions) (mrndhReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrndhReport{}, errors.New("gen mesh roundhouse: output path is required")
	}
	built, rep, err := mrndhBuild(opts)
	if err != nil {
		return mrndhReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrndhReport{}, fmt.Errorf("gen mesh roundhouse: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrndhReport{}, fmt.Errorf("gen mesh roundhouse: mkdir: %w", err)
	}
	if err := mrndhWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrndhReport{}, fmt.Errorf("gen mesh roundhouse: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrndhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-roundhouse-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func mrndhCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

// Geometry primitives (all unit-normal, CCW outward winding).

func mrndhAddTri(sm *mrndhSubmesh, a, b, c math3d.Vec3, uvA, uvB, uvC math3d.Vec2) {
	e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-8 || math.IsNaN(nl) {
		return
	}
	n := math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs, uvA, uvB, uvC)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mrndhAddQuad(sm *mrndhSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, u1, u2, u3 math3d.Vec2) {
	mrndhAddTri(sm, p0, p1, p2, u0, u1, u2)
	mrndhAddTri(sm, p0, p2, p3, u0, u2, u3)
}

func mrndhAddRotBox(sm *mrndhSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	sxr, cxr := math.Sin(rx), math.Cos(rx)
	syr, cyr := math.Sin(ry), math.Cos(ry)
	szr, czr := math.Sin(rz), math.Cos(rz)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Roll around Z
		x1 := lx*czr - ly*szr
		y1 := lx*szr + ly*czr
		z1 := lz
		// Pitch around X
		x2 := x1
		y2 := y1*cxr - z1*sxr
		z2 := y1*sxr + z1*cxr
		// Yaw around Y
		x3 := x2*cyr + z2*syr
		y3 := y2
		z3 := -x2*syr + z2*cyr
		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z3)}
	}

	p000 := xform(-hx, -hy, -hz)
	p100 := xform(+hx, -hy, -hz)
	p110 := xform(+hx, +hy, -hz)
	p010 := xform(-hx, +hy, -hz)
	p001 := xform(-hx, -hy, +hz)
	p101 := xform(+hx, -hy, +hz)
	p111 := xform(+hx, +hy, +hz)
	p011 := xform(-hx, +hy, +hz)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mrndhAddQuad(sm, p001, p101, p111, p011, u00, u10, u11, u01) // +Z
	mrndhAddQuad(sm, p100, p000, p010, p110, u00, u10, u11, u01) // -Z
	mrndhAddQuad(sm, p101, p100, p110, p111, u00, u10, u11, u01) // +X
	mrndhAddQuad(sm, p000, p001, p011, p010, u00, u10, u11, u01) // -X
	mrndhAddQuad(sm, p011, p111, p110, p010, u00, u10, u11, u01) // +Y
	mrndhAddQuad(sm, p000, p100, p101, p001, u00, u10, u11, u01) // -Y
}

// mrndhAddQuadPrism builds a closed 6-face prism over 4 XZ plan corners (fl, fr, br, bl)
// with front bottom/top heights (y0Bot, y0Top) and back bottom/top heights (y1Bot, y1Top).
func mrndhAddQuadPrism(sm *mrndhSubmesh, fl, fr, br, bl [2]float64, y0Bot, y0Top, y1Bot, y1Top float64) {
	v := func(xz [2]float64, y float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(xz[0]), Y: float32(y), Z: float32(xz[1])}
	}
	flB, flT := v(fl, y0Bot), v(fl, y0Top)
	frB, frT := v(fr, y0Bot), v(fr, y0Top)
	brB, brT := v(br, y1Bot), v(br, y1Top)
	blB, blT := v(bl, y1Bot), v(bl, y1Top)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mrndhAddQuad(sm, flT, frT, brT, blT, u00, u10, u11, u01) // top
	mrndhAddQuad(sm, blB, brB, frB, flB, u00, u10, u11, u01) // bottom
	mrndhAddQuad(sm, flB, frB, frT, flT, u00, u10, u11, u01) // front
	mrndhAddQuad(sm, brB, blB, blT, brT, u00, u10, u11, u01) // back
	mrndhAddQuad(sm, frB, brB, brT, frT, u00, u10, u11, u01) // right
	mrndhAddQuad(sm, blB, flB, flT, blT, u00, u10, u11, u01) // left
}

// mrndhAddCylinderY builds a closed vertical cylinder or frustum from yBot to yBot+height.
func mrndhAddCylinderY(sm *mrndhSubmesh, cx, yBot, cz, rBot, rTop, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	if height <= 1e-6 {
		return
	}
	cBot := math3d.Vec3{X: float32(cx), Y: float32(yBot), Z: float32(cz)}
	cTop := math3d.Vec3{X: float32(cx), Y: float32(yBot + height), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0 := math3d.Vec3{X: float32(cx + rBot*math.Cos(a0)), Y: float32(yBot), Z: float32(cz + rBot*math.Sin(a0))}
		b1 := math3d.Vec3{X: float32(cx + rBot*math.Cos(a1)), Y: float32(yBot), Z: float32(cz + rBot*math.Sin(a1))}
		t0 := math3d.Vec3{X: float32(cx + rTop*math.Cos(a0)), Y: float32(yBot + height), Z: float32(cz + rTop*math.Sin(a0))}
		t1 := math3d.Vec3{X: float32(cx + rTop*math.Cos(a1)), Y: float32(yBot + height), Z: float32(cz + rTop*math.Sin(a1))}

		mrndhAddQuad(sm, b1, b0, t0, t1,
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		if rBot > 1e-5 {
			mrndhAddTri(sm, cBot, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0})
		}
		if rTop > 1e-5 {
			mrndhAddTri(sm, cTop, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		}
	}
}
