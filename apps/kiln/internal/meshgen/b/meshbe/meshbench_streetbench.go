package meshbe

import (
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
	mstrbStylePark    = "park"
	mstrbStylePlaza   = "plaza"
	mstrbStyleTransit = "transit"

	mstrbFinishClassic   = "classic"
	mstrbFinishWeathered = "weathered"
	mstrbFinishModern    = "modern"
	mstrbFinishMunicipal = "municipal"

	mstrbDefaultStyle    = mstrbStylePark
	mstrbDefaultLength   = 1.85
	mstrbDefaultDepth    = 0.68
	mstrbDefaultHeight   = 0.86
	mstrbDefaultSlats    = 5
	mstrbDefaultArmrests = true
	mstrbDefaultFinish   = mstrbFinishClassic
	mstrbDefaultSeed     = int64(1)

	mstrbMinLength = 1.00
	mstrbMaxLength = 4.00
	mstrbMinDepth  = 0.40
	mstrbMaxDepth  = 1.20
	mstrbMinHeight = 0.42
	mstrbMaxHeight = 1.30
	mstrbMinSlats  = 3
	mstrbMaxSlats  = 9
)

// mstrbCommand builds the park-street, plaza and transit styles of kiln gen mesh bench, the models kiln gen mesh streetbench made before it was merged into bench.
var mstrbCommand = &clikit.Command{
	Name:   "meshbench",
	Define: mstrbDefine,
}

type mstrbOptions struct {
	Style    string
	Length   float64
	Depth    float64
	Height   float64
	Slats    int
	Armrests bool
	Finish   string
	Seed     int64
}

type mstrbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Slats     int        `json:"slats"`
	Armrests  bool       `json:"armrests"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mstrbResult struct {
	clikit.Result
	mstrbReport
}

func mstrbStyleDefaults(style string) (length, depth, height float64) {
	switch style {
	case mstrbStylePlaza:
		return 2.10, 0.62, 0.80
	case mstrbStyleTransit:
		return 1.95, 0.64, 0.84
	default: // park
		return mstrbDefaultLength, mstrbDefaultDepth, mstrbDefaultHeight
	}
}

func mstrbValidStyle(s string) bool {
	switch s {
	case mstrbStylePark, mstrbStylePlaza, mstrbStyleTransit:
		return true
	default:
		return false
	}
}

func mstrbValidFinish(s string) bool {
	switch s {
	case mstrbFinishClassic, mstrbFinishWeathered, mstrbFinishModern, mstrbFinishMunicipal:
		return true
	default:
		return false
	}
}

func mstrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		depth    float64
		height   float64
		slats    int
		armrests bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstrbDefaultStyle, "street bench `style`: park, plaza, or transit")
	fs.Float64Var(&length, "length", mstrbDefaultLength, "overall bench `length` along X in meters (1.0..4.0; auto-adjusted per style when unset)")
	fs.Float64Var(&depth, "depth", mstrbDefaultDepth, "overall bench `depth` along Z in meters (0.40..1.20; auto-adjusted per style when unset)")
	fs.Float64Var(&height, "height", mstrbDefaultHeight, "overall bench `height` along Y in meters (0.42..1.30; auto-adjusted per style when unset)")
	fs.IntVar(&slats, "slats", mstrbDefaultSlats, "number of contoured seat and backrest `slats` per zone (3..9)")
	fs.BoolVar(&armrests, "armrests", mstrbDefaultArmrests, "include end armrests and center anti-vandalism armrest divider")
	fs.StringVar(&finish, "finish", mstrbDefaultFinish, "material `finish` preset: classic, weathered, modern, or municipal")
	fs.Int64Var(&seed, "seed", mstrbDefaultSeed, "deterministic PRNG `seed` for subtle slat and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bench needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mstrbValidStyle(style) {
			return clikit.Usagef("-style must be park, plaza, or transit, got %q", style)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mstrbValidFinish(finish) {
			return clikit.Usagef("-finish must be classic, weathered, modern, or municipal, got %q", finish)
		}

		lengthSet := false
		depthSet := false
		heightSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "length":
				lengthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		defL, defD, defH := mstrbStyleDefaults(style)
		if !lengthSet {
			length = defL
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
		}

		if !mstrbIsFinite(length) || length < mstrbMinLength || length > mstrbMaxLength {
			return clikit.Usagef("-length must be finite in [%.2f, %.2f], got %v", mstrbMinLength, mstrbMaxLength, length)
		}
		if !mstrbIsFinite(depth) || depth < mstrbMinDepth || depth > mstrbMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.2f, %.2f], got %v", mstrbMinDepth, mstrbMaxDepth, depth)
		}
		if !mstrbIsFinite(height) || height < mstrbMinHeight || height > mstrbMaxHeight {
			return clikit.Usagef("-height must be finite in [%.2f, %.2f], got %v", mstrbMinHeight, mstrbMaxHeight, height)
		}
		if slats < mstrbMinSlats || slats > mstrbMaxSlats {
			return clikit.Usagef("-slats must be in [%d, %d], got %d", mstrbMinSlats, mstrbMaxSlats, slats)
		}

		opts := mstrbOptions{
			Style:    style,
			Length:   length,
			Depth:    depth,
			Height:   height,
			Slats:    slats,
			Armrests: armrests,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mstrbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstrbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbench"},
			mstrbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, depth=%.2fm, height=%.2fm, slats=%d, armrests=%t, finish=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Depth, rep.Height, rep.Slats, rep.Armrests, rep.Finish, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

type mstrbMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
}

type mstrbBuckets struct {
	woodPrimary   *mstrbSubmesh
	woodAccent    *mstrbSubmesh
	castIron      *mstrbSubmesh
	concrete      *mstrbSubmesh
	transitSteel  *mstrbSubmesh
	perfRecess    *mstrbSubmesh
	hardwareSteel *mstrbSubmesh
	accentTrim    *mstrbSubmesh
}

func mstrbNewBuckets() *mstrbBuckets {
	return &mstrbBuckets{
		woodPrimary:   &mstrbSubmesh{},
		woodAccent:    &mstrbSubmesh{},
		castIron:      &mstrbSubmesh{},
		concrete:      &mstrbSubmesh{},
		transitSteel:  &mstrbSubmesh{},
		perfRecess:    &mstrbSubmesh{},
		hardwareSteel: &mstrbSubmesh{},
		accentTrim:    &mstrbSubmesh{},
	}
}

func mstrbMaterialsForFinish(finish string) []mstrbMatSpec {
	switch finish {
	case mstrbFinishWeathered:
		return []mstrbMatSpec{
			{name: "bench_wood_weathered", color: mstrbSRGBHex(0x8a, 0x80, 0x72), roughness: 0.82, metallic: 0.02},
			{name: "bench_wood_trim_weathered", color: mstrbSRGBHex(0x6e, 0x64, 0x58), roughness: 0.86, metallic: 0.02},
			{name: "bench_cast_iron_oxidized", color: mstrbSRGBHex(0x2c, 0x33, 0x30), roughness: 0.64, metallic: 0.68},
			{name: "bench_concrete_aged", color: mstrbSRGBHex(0x9a, 0x98, 0x92), roughness: 0.90, metallic: 0.02},
			{name: "bench_steel_weathered", color: mstrbSRGBHex(0x4b, 0x52, 0x58), roughness: 0.56, metallic: 0.74},
			{name: "bench_perf_cavity", color: mstrbSRGBHex(0x16, 0x19, 0x1c), roughness: 0.92, metallic: 0.15},
			{name: "bench_hardware_galvanized", color: mstrbSRGBHex(0x8e, 0x94, 0x99), roughness: 0.46, metallic: 0.82},
			{name: "bench_accent_aged_brass", color: mstrbSRGBHex(0x96, 0x7b, 0x42), roughness: 0.44, metallic: 0.78},
		}
	case mstrbFinishModern:
		return []mstrbMatSpec{
			{name: "bench_wood_walnut", color: mstrbSRGBHex(0x5a, 0x3a, 0x24), roughness: 0.48, metallic: 0.02},
			{name: "bench_wood_ash_accent", color: mstrbSRGBHex(0x76, 0x4e, 0x32), roughness: 0.52, metallic: 0.02},
			{name: "bench_steel_matte_black", color: mstrbSRGBHex(0x1b, 0x1d, 0x20), roughness: 0.42, metallic: 0.78},
			{name: "bench_concrete_architectural", color: mstrbSRGBHex(0xc4, 0xc6, 0xc8), roughness: 0.78, metallic: 0.02},
			{name: "bench_steel_brushed_titanium", color: mstrbSRGBHex(0x7c, 0x84, 0x8d), roughness: 0.32, metallic: 0.88},
			{name: "bench_perf_cavity", color: mstrbSRGBHex(0x12, 0x14, 0x17), roughness: 0.90, metallic: 0.18},
			{name: "bench_hardware_stainless", color: mstrbSRGBHex(0xc8, 0xce, 0xd4), roughness: 0.22, metallic: 0.94},
			{name: "bench_accent_graphite", color: mstrbSRGBHex(0x36, 0x3b, 0x42), roughness: 0.36, metallic: 0.68},
		}
	case mstrbFinishMunicipal:
		return []mstrbMatSpec{
			{name: "bench_wood_redwood", color: mstrbSRGBHex(0x9b, 0x4c, 0x28), roughness: 0.46, metallic: 0.02},
			{name: "bench_wood_cedar_edge", color: mstrbSRGBHex(0x82, 0x3e, 0x20), roughness: 0.50, metallic: 0.02},
			{name: "bench_cast_iron_park_green", color: mstrbSRGBHex(0x1b, 0x3f, 0x2c), roughness: 0.42, metallic: 0.72},
			{name: "bench_concrete_municipal", color: mstrbSRGBHex(0xa8, 0xab, 0xae), roughness: 0.86, metallic: 0.02},
			{name: "bench_steel_transit_blue", color: mstrbSRGBHex(0x1e, 0x4e, 0x86), roughness: 0.36, metallic: 0.66},
			{name: "bench_perf_cavity", color: mstrbSRGBHex(0x10, 0x15, 0x1d), roughness: 0.92, metallic: 0.14},
			{name: "bench_hardware_zinc", color: mstrbSRGBHex(0xb4, 0xbc, 0xc4), roughness: 0.30, metallic: 0.88},
			{name: "bench_accent_safety_yellow", color: mstrbSRGBHex(0xe8, 0xb8, 0x1c), roughness: 0.34, metallic: 0.20},
		}
	default: // classic
		return []mstrbMatSpec{
			{name: "bench_wood_oiled_oak", color: mstrbSRGBHex(0x8f, 0x5c, 0x32), roughness: 0.54, metallic: 0.02},
			{name: "bench_wood_cedar_grain", color: mstrbSRGBHex(0x78, 0x4a, 0x26), roughness: 0.58, metallic: 0.02},
			{name: "bench_cast_iron_charcoal", color: mstrbSRGBHex(0x21, 0x24, 0x27), roughness: 0.46, metallic: 0.78},
			{name: "bench_concrete_cast", color: mstrbSRGBHex(0xb4, 0xb4, 0xb0), roughness: 0.84, metallic: 0.02},
			{name: "bench_steel_powder_slate", color: mstrbSRGBHex(0x3a, 0x44, 0x4f), roughness: 0.38, metallic: 0.76},
			{name: "bench_perf_cavity", color: mstrbSRGBHex(0x14, 0x17, 0x1b), roughness: 0.92, metallic: 0.16},
			{name: "bench_hardware_stainless", color: mstrbSRGBHex(0xc2, 0xc8, 0xce), roughness: 0.24, metallic: 0.92},
			{name: "bench_accent_bronze", color: mstrbSRGBHex(0x9c, 0x74, 0x36), roughness: 0.34, metallic: 0.82},
		}
	}
}

func mstrbBuildScene(opts mstrbOptions) (*scenemodel.Built, mstrbReport, error) {
	b := mstrbNewBuckets()
	rng := mstrbNewRNG(opts.Seed)

	switch opts.Style {
	case mstrbStylePark:
		mstrbBuildPark(opts, rng, b)
	case mstrbStylePlaza:
		mstrbBuildPlaza(opts, rng, b)
	case mstrbStyleTransit:
		mstrbBuildTransit(opts, rng, b)
	default:
		return nil, mstrbReport{}, fmt.Errorf("gen mesh bench: unsupported style %q", opts.Style)
	}

	allBuckets := []*mstrbSubmesh{
		b.woodPrimary,
		b.woodAccent,
		b.castIron,
		b.concrete,
		b.transitSteel,
		b.perfRecess,
		b.hardwareSteel,
		b.accentTrim,
	}

	mstrbFitAndGround(allBuckets, opts.Length, opts.Depth, opts.Height)

	matSpecs := mstrbMaterialsForFinish(opts.Finish)
	parts := make([]scenemodel.Part, 0, len(allBuckets))
	matNames := make([]string, 0, len(allBuckets))
	for i, m := range allBuckets {
		if len(m.positions) == 0 || len(m.indices) == 0 {
			continue
		}
		spec := matSpecs[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: spec.name,
			BaseColor: math3d.Vec4{
				X: float32(spec.color[0]),
				Y: float32(spec.color[1]),
				Z: float32(spec.color[2]),
				W: 1.0,
			},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: m.positions,
				Normals:   m.normals,
				UVs:       m.uvs,
				Indices:   m.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("street_bench")
	if err := root.AddChild(node); err != nil {
		return nil, mstrbReport{}, fmt.Errorf("gen mesh bench: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"street_bench": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "street_bench",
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

	rep := mstrbReport{
		Style:     opts.Style,
		Length:    opts.Length,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Slats:     opts.Slats,
		Armrests:  opts.Armrests,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mstrbCleanVec3(bMin),
		BoundsMax: mstrbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstrbWriteGLB(outPath string, opts mstrbOptions) (mstrbReport, error) {
	built, rep, err := mstrbBuildScene(opts)
	if err != nil {
		return mstrbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstrbReport{}, fmt.Errorf("gen mesh bench: export glb: %w", err)
	}
	if err := mstrbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstrbReport{}, fmt.Errorf("gen mesh bench: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Ergonomic contour evaluation helpers
// -----------------------------------------------------------------------------

type mstrbContourPt struct {
	z     float64
	y     float64
	pitch float64 // angle in radians in YZ plane (0 = horizontal along Z, >0 tilts front up)
}

// mstrbSeatPoint evaluates an ergonomic contoured bench seat profile for t in [0, 1]
// where t=0 is the front bullnose edge (+Z) and t=1 is the rear seat tuck (-Z).
func mstrbSeatPoint(t, seatY, seatFrontZ, seatBackZ, scoop float64) mstrbContourPt {
	z := seatFrontZ + (seatBackZ-seatFrontZ)*t
	// Front waterfall roll down, gentle ergonomic thigh support rise, slight lumbar dip at rear.
	roll := -0.022 * math.Pow(1.0-t, 3.0)
	dip := -scoop * math.Sin(math.Pi*t)
	slope := -0.028 * t
	y := seatY + roll + dip + slope

	// Numerical tangent for clean plank alignment.
	dt := 0.01
	t0 := math.Max(0.0, t-dt)
	t1 := math.Min(1.0, t+dt)
	z0 := seatFrontZ + (seatBackZ-seatFrontZ)*t0
	z1 := seatFrontZ + (seatBackZ-seatFrontZ)*t1
	y0 := seatY - 0.022*math.Pow(1.0-t0, 3.0) - scoop*math.Sin(math.Pi*t0) - 0.028*t0
	y1 := seatY - 0.022*math.Pow(1.0-t1, 3.0) - scoop*math.Sin(math.Pi*t1) - 0.028*t1
	// Tangent points from rear (-Z) to front (+Z) so normal points +Y.
	dz := z0 - z1
	dy := y0 - y1
	pitch := math.Atan2(dy, dz)
	return mstrbContourPt{z: z, y: y, pitch: pitch}
}

// mstrbBackPoint evaluates an ergonomic contoured backrest profile for t in [0, 1]
// where t=0 is the lower lumbar slat and t=1 is the top shoulder/crest slat.
func mstrbBackPoint(t, backBotY, backTopY, backBotZ, backRecline, lumbarCurve float64) mstrbContourPt {
	y := backBotY + (backTopY-backBotY)*t
	z := backBotZ - backRecline*t + lumbarCurve*math.Sin(math.Pi*t)

	dt := 0.01
	t0 := math.Max(0.0, t-dt)
	t1 := math.Min(1.0, t+dt)
	y0 := backBotY + (backTopY-backBotY)*t0
	y1 := backBotY + (backTopY-backBotY)*t1
	z0 := backBotZ - backRecline*t0 + lumbarCurve*math.Sin(math.Pi*t0)
	z1 := backBotZ - backRecline*t1 + lumbarCurve*math.Sin(math.Pi*t1)
	// Tangent points upward (+Y, slightly -Z).
	dz := z1 - z0
	dy := y1 - y0
	pitch := math.Atan2(dy, dz)
	return mstrbContourPt{z: z, y: y, pitch: pitch}
}

// mstrbSupportPositions returns symmetric X coordinates for leg frames/piers.
func mstrbSupportPositions(length, inset, threeThreshold float64) []float64 {
	half := length*0.5 - inset
	if length >= threeThreshold {
		return []float64{-half, 0.0, half}
	}
	return []float64{-half, half}
}

// -----------------------------------------------------------------------------
// Style 1: Classic Cast-Iron & Wood-Slat Park Bench
// -----------------------------------------------------------------------------

func mstrbBuildPark(opts mstrbOptions, rng *mstrbRNG, b *mstrbBuckets) {
	L := opts.Length
	D := opts.Depth
	H := opts.Height

	seatY := H * 0.50
	seatFrontZ := D * 0.44
	seatBackZ := -D * 0.14
	backBotY := seatY + H*0.07
	backTopY := H - 0.025
	backBotZ := seatBackZ - 0.03
	backRecline := D * 0.24

	frameXs := mstrbSupportPositions(L, 0.16, 2.45)

	// 1. Contoured wood seat slats + carriage bolt heads.
	seatCount := opts.Slats
	seatDepthSpan := seatFrontZ - seatBackZ
	seatSlatW := (seatDepthSpan / float64(seatCount)) * 0.78
	if seatSlatW > 0.095 {
		seatSlatW = 0.095
	}
	slatThick := 0.028

	for i := 0; i < seatCount; i++ {
		t := 0.5
		if seatCount > 1 {
			t = float64(i) / float64(seatCount-1)
		}
		pt := mstrbSeatPoint(t, seatY, seatFrontZ, seatBackZ, 0.024)
		jitterY := (rng.float64()*2.0 - 1.0) * 0.0012
		target := b.woodPrimary
		if i == 0 || i == seatCount-1 {
			target = b.woodAccent
		}
		mstrbAddBeveledPlankX(target, -L*0.5, L*0.5, pt.y+jitterY, pt.z, seatSlatW, slatThick, pt.pitch, 0.005)

		// Domed carriage bolts on each frame rib.
		ny := math.Cos(pt.pitch)
		nz := -math.Sin(pt.pitch)
		for _, fx := range frameXs {
			mstrbAddCarriageBolt(b.hardwareSteel, fx, pt.y+jitterY+ny*(slatThick*0.5), pt.z+nz*(slatThick*0.5), ny, nz, 0.0075, 0.005)
			// Underside nut + washer.
			mstrbAddCarriageBolt(b.hardwareSteel, fx, pt.y+jitterY-ny*(slatThick*0.5+0.012), pt.z-nz*(slatThick*0.5+0.012), -ny, -nz, 0.0065, 0.007)
		}
	}

	// 2. Contoured wood backrest slats + carriage bolt heads.
	backCount := opts.Slats
	backSpanY := backTopY - backBotY
	backSlatW := (backSpanY / float64(backCount)) * 0.76
	if backSlatW > 0.092 {
		backSlatW = 0.092
	}
	for i := 0; i < backCount; i++ {
		t := 0.5
		if backCount > 1 {
			t = float64(i) / float64(backCount-1)
		}
		pt := mstrbBackPoint(t, backBotY, backTopY, backBotZ, backRecline, 0.028)
		jitterZ := (rng.float64()*2.0 - 1.0) * 0.0012
		target := b.woodPrimary
		if i == backCount-1 {
			target = b.woodAccent
		}
		mstrbAddBeveledPlankX(target, -L*0.5, L*0.5, pt.y, pt.z+jitterZ, backSlatW, slatThick*0.92, pt.pitch, 0.005)

		// Outward normal facing +Z / slightly +Y.
		ny := -math.Cos(pt.pitch)
		nz := math.Sin(pt.pitch)
		if nz < 0 {
			ny = -ny
			nz = -nz
		}
		for _, fx := range frameXs {
			mstrbAddCarriageBolt(b.hardwareSteel, fx, pt.y+ny*(slatThick*0.46), pt.z+jitterZ+nz*(slatThick*0.46), ny, nz, 0.007, 0.005)
		}
	}

	// 3. Scrolled cast-iron side/support frames, spiral volutes, and anchor baseplates.
	for idx, fx := range frameXs {
		isEnd := idx == 0 || idx == len(frameXs)-1
		mstrbAddParkCastIronFrame(b, fx, seatY, seatFrontZ, seatBackZ, backBotY, backTopY, backBotZ, backRecline, isEnd && opts.Armrests)
	}

	// 4. Under-seat wrought-iron stretcher bar and diagonal X-brace tie rods.
	xLeft := frameXs[0]
	xRight := frameXs[len(frameXs)-1]
	stretcherY := seatY * 0.48
	stretcherZ := (seatFrontZ + seatBackZ) * 0.42
	mstrbAddCylinder(b.castIron, math3d.Vec3{X: float32(xLeft), Y: float32(stretcherY), Z: float32(stretcherZ)},
		math3d.Vec3{X: float32(xRight), Y: float32(stretcherY), Z: float32(stretcherZ)}, 0.014, 10, true)

	// Under-seat rear brace bar + diagonal X-straps from rear stretcher to center slat rib.
	rearBraceY := seatY - 0.06
	rearBraceZ := seatBackZ - 0.01
	mstrbAddCylinder(b.castIron, math3d.Vec3{X: float32(xLeft), Y: float32(rearBraceY), Z: float32(rearBraceZ)},
		math3d.Vec3{X: float32(xRight), Y: float32(rearBraceY), Z: float32(rearBraceZ)}, 0.011, 10, true)

	midX := 0.0
	midTopY := backBotY + (backTopY-backBotY)*0.55
	midTopZ := backBotZ - backRecline*0.55 + 0.018
	mstrbAddCylinder(b.castIron, math3d.Vec3{X: float32(xLeft * 0.72), Y: float32(seatY - 0.045), Z: float32(seatBackZ)},
		math3d.Vec3{X: float32(midX), Y: float32(midTopY), Z: float32(midTopZ - 0.016)}, 0.009, 8, true)
	mstrbAddCylinder(b.castIron, math3d.Vec3{X: float32(xRight * 0.72), Y: float32(seatY - 0.045), Z: float32(seatBackZ)},
		math3d.Vec3{X: float32(midX), Y: float32(midTopY), Z: float32(midTopZ - 0.016)}, 0.009, 8, true)

	// Center vertical back-strap & decorative bronze crest medallion.
	strapPts := make([]math3d.Vec3, 0, 7)
	for s := 0; s <= 6; s++ {
		t := float64(s) / 6.0
		pt := mstrbBackPoint(t, backBotY-0.02, backTopY-0.02, backBotZ, backRecline, 0.028)
		strapPts = append(strapPts, math3d.Vec3{X: 0, Y: float32(pt.y), Z: float32(pt.z - 0.022)})
	}
	mstrbAddTubePath(b.castIron, strapPts, 0.011, 8, true)
	medPt := mstrbBackPoint(0.72, backBotY, backTopY, backBotZ, backRecline, 0.028)
	mstrbAddCylinder(b.accentTrim,
		math3d.Vec3{X: 0, Y: float32(medPt.y), Z: float32(medPt.z + 0.005)},
		math3d.Vec3{X: 0, Y: float32(medPt.y), Z: float32(medPt.z + 0.022)},
		0.036, 14, true)

	// 5. Center anti-vandalism armrest divider when -armrests=true.
	if opts.Armrests {
		divXs := []float64{0.0}
		if L >= 2.55 {
			divXs = []float64{-L * 0.16, L * 0.16}
		}
		for _, dx := range divXs {
			mstrbAddAntiVandalArmrest(b.castIron, b.hardwareSteel, dx, seatY, seatFrontZ-0.04, seatBackZ+0.02, backBotY+0.13, backBotZ-backRecline*0.25, 0.016)
		}
	}
}

func mstrbAddParkCastIronFrame(b *mstrbBuckets, x, seatY, seatFrontZ, seatBackZ, backBotY, backTopY, backBotZ, backRecline float64, withEndArm bool) {
	// Main contoured S-cradle rib supporting seat and backrest slats.
	cradle := make([]math3d.Vec3, 0, 14)
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		pt := mstrbSeatPoint(t, seatY-0.024, seatFrontZ+0.01, seatBackZ-0.02, 0.024)
		cradle = append(cradle, math3d.Vec3{X: float32(x), Y: float32(pt.y), Z: float32(pt.z)})
	}
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		pt := mstrbBackPoint(t, backBotY-0.04, backTopY+0.01, backBotZ-0.024, backRecline, 0.028)
		cradle = append(cradle, math3d.Vec3{X: float32(x), Y: float32(pt.y), Z: float32(pt.z)})
	}
	mstrbAddTubePath(b.castIron, cradle, 0.018, 10, true)

	// Front cabriole curved leg from front seat lip down to y=0.018 baseplate.
	frontFootZ := seatFrontZ + 0.04
	frontLeg := []math3d.Vec3{
		{X: float32(x), Y: float32(seatY - 0.045), Z: float32(seatFrontZ - 0.03)},
		{X: float32(x), Y: float32(seatY * 0.72), Z: float32(seatFrontZ + 0.035)},
		{X: float32(x), Y: float32(seatY * 0.38), Z: float32(seatFrontZ + 0.015)},
		{X: float32(x), Y: float32(0.020), Z: float32(frontFootZ)},
	}
	mstrbAddTubePath(b.castIron, frontLeg, 0.020, 10, true)

	// Rear swept leg from lower backrest curve down to y=0.018 baseplate.
	rearFootZ := backBotZ - backRecline*0.85
	rearLeg := []math3d.Vec3{
		{X: float32(x), Y: float32(seatY - 0.04), Z: float32(seatBackZ - 0.02)},
		{X: float32(x), Y: float32(seatY * 0.68), Z: float32(seatBackZ - 0.09)},
		{X: float32(x), Y: float32(seatY * 0.34), Z: float32(rearFootZ + 0.03)},
		{X: float32(x), Y: float32(0.020), Z: float32(rearFootZ)},
	}
	mstrbAddTubePath(b.castIron, rearLeg, 0.020, 10, true)

	// Horizontal tie bar between front and rear legs.
	mstrbAddCylinder(b.castIron,
		math3d.Vec3{X: float32(x), Y: float32(seatY * 0.48), Z: float32(seatFrontZ + 0.01)},
		math3d.Vec3{X: float32(x), Y: float32(seatY * 0.48), Z: float32(seatBackZ - 0.11)},
		0.014, 8, true)

	// Decorative cast-iron spiral scroll volute inside the leg frame.
	scrollCenterZ := (seatFrontZ + seatBackZ) * 0.44
	scrollCenterY := seatY * 0.68
	scrollR := math.Min(seatY*0.18, (seatFrontZ-seatBackZ)*0.24)
	scrollPts := make([]math3d.Vec3, 0, 16)
	for s := 0; s <= 14; s++ {
		ang := float64(s) * (2.25 * math.Pi / 14.0)
		rad := scrollR * (1.0 - 0.48*(float64(s)/14.0))
		sy := scrollCenterY + rad*math.Sin(ang)
		sz := scrollCenterZ + rad*math.Cos(ang)
		scrollPts = append(scrollPts, math3d.Vec3{X: float32(x), Y: float32(sy), Z: float32(sz)})
	}
	mstrbAddTubePath(b.castIron, scrollPts, 0.010, 8, true)

	// Secondary lower S-scroll brace.
	lowerScroll := []math3d.Vec3{
		{X: float32(x), Y: float32(seatY * 0.48), Z: float32(seatFrontZ - 0.05)},
		{X: float32(x), Y: float32(seatY * 0.34), Z: float32(scrollCenterZ + 0.05)},
		{X: float32(x), Y: float32(seatY * 0.46), Z: float32(scrollCenterZ - 0.06)},
		{X: float32(x), Y: float32(seatY * 0.64), Z: float32(seatBackZ - 0.05)},
	}
	mstrbAddTubePath(b.castIron, lowerScroll, 0.010, 8, true)

	// Anchor baseplates + 4 anchor bolts per leg footing resting on y=0.
	mstrbAddAnchorBaseplate(b.castIron, b.hardwareSteel, x, frontFootZ, 0.078, 0.095, 0.016)
	mstrbAddAnchorBaseplate(b.castIron, b.hardwareSteel, x, rearFootZ, 0.078, 0.095, 0.016)

	// Scrolled cast-iron end armrest loop.
	if withEndArm {
		armY := seatY + 0.195
		armPts := []math3d.Vec3{
			{X: float32(x), Y: float32(seatY - 0.01), Z: float32(seatFrontZ - 0.04)},
			{X: float32(x), Y: float32(armY - 0.025), Z: float32(seatFrontZ - 0.02)},
			{X: float32(x), Y: float32(armY + 0.008), Z: float32(seatFrontZ - 0.06)},
			{X: float32(x), Y: float32(armY + 0.010), Z: float32((seatFrontZ + seatBackZ) * 0.45)},
			{X: float32(x), Y: float32(armY - 0.005), Z: float32(backBotZ - backRecline*0.26)},
		}
		mstrbAddTubePath(b.castIron, armPts, 0.017, 10, true)

		// Top curled finial scroll at front of armrest.
		finialPts := make([]math3d.Vec3, 0, 9)
		for s := 0; s <= 8; s++ {
			ang := -0.3 + float64(s)*(1.7*math.Pi/8.0)
			r := 0.032 * (1.0 - 0.45*float64(s)/8.0)
			finialPts = append(finialPts, math3d.Vec3{
				X: float32(x),
				Y: float32(armY - 0.025 + r*math.Sin(ang)),
				Z: float32(seatFrontZ - 0.01 + r*math.Cos(ang)),
			})
		}
		mstrbAddTubePath(b.castIron, finialPts, 0.010, 8, true)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Modern Architectural Concrete & Cedar Plaza Bench
// -----------------------------------------------------------------------------

func mstrbBuildPlaza(opts mstrbOptions, rng *mstrbRNG, b *mstrbBuckets) {
	L := opts.Length
	D := opts.Depth
	H := opts.Height

	seatY := H * 0.56
	if seatY > 0.47 {
		seatY = 0.47
	}
	seatFrontZ := D * 0.46
	seatBackZ := -D * 0.16
	backBotY := seatY + 0.08
	backTopY := H - 0.02
	backBotZ := seatBackZ - 0.04
	backRecline := D * 0.18

	pierThick := 0.145
	pierXs := mstrbSupportPositions(L, pierThick*0.5+0.08, 2.75)

	// 1. Monolithic architectural concrete end piers with chamfered trapezoidal profile,
	//    shadow-reveal grooves, tie-rod recesses, and recessed leveling anchor baseplates.
	pierFrontZ := seatFrontZ + 0.025
	pierBackZ := backBotZ - backRecline*0.35 - 0.05
	pierTopY := seatY - 0.032

	for _, px := range pierXs {
		// Recessed steel anchor baseplate pad at y=0..0.018.
		mstrbAddAnchorBaseplate(b.castIron, b.hardwareSteel, px, (pierFrontZ+pierBackZ)*0.5, pierThick+0.03, (pierFrontZ-pierBackZ)*0.82, 0.016)

		// Lower concrete plinth block (y=0.016..0.072) slightly inset for architectural shadow reveal.
		mstrbAddBox(b.concrete, px, 0.044, (pierFrontZ+pierBackZ)*0.5, pierThick-0.026, 0.056, (pierFrontZ-pierBackZ)*0.84)

		// Main monolithic tapered concrete pier body (y=0.072..pierTopY).
		profile := [][2]float64{
			{pierBackZ + 0.025, 0.072},
			{pierFrontZ - 0.025, 0.072},
			{pierFrontZ, 0.102},
			{pierFrontZ - 0.012, pierTopY - 0.018},
			{pierFrontZ - 0.030, pierTopY},
			{pierBackZ + 0.028, pierTopY},
			{pierBackZ + 0.010, pierTopY - 0.018},
			{pierBackZ, 0.102},
		}
		mstrbAddExtrudedProfileX(b.concrete, px-pierThick*0.5, px+pierThick*0.5, profile)

		// Chamfered top cap collar plate on concrete pier.
		mstrbAddBox(b.castIron, px, pierTopY+0.008, (pierFrontZ+pierBackZ)*0.5, pierThick-0.018, 0.016, (pierFrontZ-pierBackZ)*0.88)

		// Subtle architectural formwork tie-hole recesses on outer pier faces.
		for _, hz := range []float64{pierBackZ + 0.14, pierFrontZ - 0.14} {
			for _, side := range []float64{-1, 1} {
				mstrbAddCylinder(b.perfRecess,
					math3d.Vec3{X: float32(px + side*(pierThick*0.5-0.002)), Y: float32(pierTopY * 0.54), Z: float32(hz)},
					math3d.Vec3{X: float32(px + side*(pierThick*0.5+0.004)), Y: float32(pierTopY * 0.54), Z: float32(hz)},
					0.013, 10, true)
			}
		}

		// Angled blackened steel backrest stanchion bolted to rear of concrete pier.
		stanchionPts := []math3d.Vec3{
			{X: float32(px), Y: float32(pierTopY - 0.04), Z: float32(pierBackZ + 0.03)},
			{X: float32(px), Y: float32(backBotY - 0.02), Z: float32(backBotZ - 0.022)},
			{X: float32(px), Y: float32(backTopY - 0.02), Z: float32(backBotZ - backRecline - 0.022)},
		}
		mstrbAddTubePath(b.castIron, stanchionPts, 0.018, 8, true)
		// Stanchion mounting flange & bolts on concrete rear face.
		mstrbAddBox(b.castIron, px, pierTopY-0.055, pierBackZ+0.018, 0.068, 0.090, 0.016)
		for _, by := range []float64{-0.026, 0.026} {
			mstrbAddCarriageBolt(b.hardwareSteel, px-0.018, pierTopY-0.055+by, pierBackZ+0.008, 0, -1, 0.006, 0.006)
			mstrbAddCarriageBolt(b.hardwareSteel, px+0.018, pierTopY-0.055+by, pierBackZ+0.008, 0, -1, 0.006, 0.006)
		}
	}

	// 2. Twin longitudinal galvanized steel sub-frame stringers spanning between concrete piers.
	spanLeft := pierXs[0]
	spanRight := pierXs[len(pierXs)-1]
	for _, rz := range []float64{seatFrontZ - 0.09, seatBackZ + 0.09} {
		mstrbAddBox(b.castIron, 0, pierTopY-0.018, rz, spanRight-spanLeft, 0.038, 0.042)
	}

	// Transverse slat support cleats along the bench.
	cleatXs := mstrbSupportPositions(L, 0.22, 2.2)
	for _, cx := range cleatXs {
		mstrbAddBox(b.castIron, cx, seatY-0.026, (seatFrontZ+seatBackZ)*0.5, 0.034, 0.018, seatFrontZ-seatBackZ-0.03)
	}

	// 3. Architectural wide cedar seat slats with chamfered edges and countersunk bolts.
	seatCount := opts.Slats
	seatSpan := seatFrontZ - seatBackZ
	seatSlatW := (seatSpan / float64(seatCount)) * 0.84
	if seatSlatW > 0.115 {
		seatSlatW = 0.115
	}
	slatThick := 0.036

	for i := 0; i < seatCount; i++ {
		t := 0.5
		if seatCount > 1 {
			t = float64(i) / float64(seatCount-1)
		}
		pt := mstrbSeatPoint(t, seatY, seatFrontZ, seatBackZ, 0.010)
		jitterY := (rng.float64()*2.0 - 1.0) * 0.001
		target := b.woodPrimary
		if i%2 == 1 {
			target = b.woodAccent
		}
		mstrbAddBeveledPlankX(target, -L*0.5, L*0.5, pt.y+jitterY, pt.z, seatSlatW, slatThick, pt.pitch, 0.006)

		ny := math.Cos(pt.pitch)
		nz := -math.Sin(pt.pitch)
		for _, cx := range cleatXs {
			mstrbAddCarriageBolt(b.hardwareSteel, cx, pt.y+jitterY+ny*(slatThick*0.5), pt.z+nz*(slatThick*0.5), ny, nz, 0.007, 0.0035)
		}
	}

	// 4. Architectural cedar backrest slats (slightly fewer/wider for clean modern rhythm).
	backCount := opts.Slats - 1
	if backCount < 2 {
		backCount = 2
	}
	backSpanY := backTopY - backBotY
	backSlatW := (backSpanY / float64(backCount)) * 0.80
	if backSlatW > 0.105 {
		backSlatW = 0.105
	}
	for i := 0; i < backCount; i++ {
		t := 0.5
		if backCount > 1 {
			t = float64(i) / float64(backCount-1)
		}
		pt := mstrbBackPoint(t, backBotY, backTopY, backBotZ, backRecline, 0.012)
		jitterZ := (rng.float64()*2.0 - 1.0) * 0.001
		target := b.woodPrimary
		if i == backCount-1 {
			target = b.woodAccent
		}
		mstrbAddBeveledPlankX(target, -L*0.48, L*0.48, pt.y, pt.z+jitterZ, backSlatW, slatThick*0.84, pt.pitch, 0.005)

		ny := -math.Cos(pt.pitch)
		nz := math.Sin(pt.pitch)
		if nz < 0 {
			ny = -ny
			nz = -nz
		}
		for _, px := range pierXs {
			mstrbAddCarriageBolt(b.hardwareSteel, px, pt.y+ny*(slatThick*0.42), pt.z+jitterZ+nz*(slatThick*0.42), ny, nz, 0.0065, 0.0035)
		}
	}

	// 5. Sleek flat-bar architectural end armrests and center anti-vandalism divider.
	if opts.Armrests {
		armXs := []float64{-L*0.5 + 0.045, 0.0, L*0.5 - 0.045}
		if L >= 2.75 {
			armXs = []float64{-L*0.5 + 0.045, -L * 0.17, L * 0.17, L*0.5 - 0.045}
		}
		for _, ax := range armXs {
			mstrbAddFlatBarArmrest(b.castIron, b.hardwareSteel, ax, seatY, seatFrontZ-0.05, seatBackZ+0.03)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Subway / Bus-Stop Perforated Steel Transit Bench
// -----------------------------------------------------------------------------

func mstrbBuildTransit(opts mstrbOptions, rng *mstrbRNG, b *mstrbBuckets) {
	L := opts.Length
	D := opts.Depth
	H := opts.Height

	seatY := H * 0.51
	seatFrontZ := D * 0.45
	seatBackZ := -D * 0.15
	backBotY := seatY + 0.055
	backTopY := H - 0.025
	backBotZ := seatBackZ - 0.025
	backRecline := D * 0.22

	legXs := mstrbSupportPositions(L, 0.24, 2.55)

	// 1. Heavy-duty horizontal torque-tube beam spanning under the seat.
	beamY := seatY - 0.085
	beamZ := (seatFrontZ + seatBackZ) * 0.35
	mstrbAddCylinder(b.transitSteel,
		math3d.Vec3{X: float32(legXs[0] - 0.04), Y: float32(beamY), Z: float32(beamZ)},
		math3d.Vec3{X: float32(legXs[len(legXs)-1] + 0.04), Y: float32(beamY), Z: float32(beamZ)},
		0.032, 14, true)

	// 2. Tubular steel transit legs with welded saddle brackets, gusset ribs, and anchor baseplates.
	for _, lx := range legXs {
		// Inverted-U tubular steel leg arch bolted to floor.
		frontFootZ := seatFrontZ - 0.02
		rearFootZ := backBotZ - backRecline*0.70
		legPath := []math3d.Vec3{
			{X: float32(lx), Y: 0.018, Z: float32(frontFootZ)},
			{X: float32(lx), Y: float32(beamY - 0.03), Z: float32(frontFootZ - 0.06)},
			{X: float32(lx), Y: float32(beamY), Z: float32(beamZ)},
			{X: float32(lx), Y: float32(beamY - 0.03), Z: float32(rearFootZ + 0.06)},
			{X: float32(lx), Y: 0.018, Z: float32(rearFootZ)},
		}
		mstrbAddTubePath(b.transitSteel, legPath, 0.026, 12, true)

		// Lower horizontal cross-tie between front and rear leg posts.
		mstrbAddCylinder(b.transitSteel,
			math3d.Vec3{X: float32(lx), Y: float32(beamY * 0.42), Z: float32(frontFootZ - 0.03)},
			math3d.Vec3{X: float32(lx), Y: float32(beamY * 0.42), Z: float32(rearFootZ + 0.03)},
			0.016, 10, true)

		// Heavy flanged circular/rectangular anchor baseplates + 4 anchor bolts per leg post.
		mstrbAddAnchorBaseplate(b.transitSteel, b.hardwareSteel, lx, frontFootZ, 0.105, 0.105, 0.018)
		mstrbAddAnchorBaseplate(b.transitSteel, b.hardwareSteel, lx, rearFootZ, 0.105, 0.105, 0.018)

		// Contoured welded steel spine cradle supporting seat & backrest shell.
		spine := make([]math3d.Vec3, 0, 14)
		for i := 0; i <= 6; i++ {
			t := float64(i) / 6.0
			pt := mstrbSeatPoint(t, seatY-0.022, seatFrontZ-0.01, seatBackZ-0.02, 0.022)
			spine = append(spine, math3d.Vec3{X: float32(lx), Y: float32(pt.y), Z: float32(pt.z)})
		}
		for i := 0; i <= 6; i++ {
			t := float64(i) / 6.0
			pt := mstrbBackPoint(t, backBotY-0.03, backTopY-0.01, backBotZ-0.022, backRecline, 0.024)
			spine = append(spine, math3d.Vec3{X: float32(lx), Y: float32(pt.y), Z: float32(pt.z)})
		}
		mstrbAddTubePath(b.transitSteel, spine, 0.018, 10, true)
	}

	// 3. Rolled tubular front bullnose lip & top headrest rail + municipal accent stripe.
	frontLipPt := mstrbSeatPoint(0.0, seatY, seatFrontZ, seatBackZ, 0.022)
	mstrbAddCylinder(b.transitSteel,
		math3d.Vec3{X: float32(-L * 0.5), Y: float32(frontLipPt.y - 0.005), Z: float32(frontLipPt.z + 0.018)},
		math3d.Vec3{X: float32(L * 0.5), Y: float32(frontLipPt.y - 0.005), Z: float32(frontLipPt.z + 0.018)},
		0.020, 12, true)

	topRailPt := mstrbBackPoint(1.0, backBotY, backTopY, backBotZ, backRecline, 0.024)
	mstrbAddCylinder(b.transitSteel,
		math3d.Vec3{X: float32(-L * 0.5), Y: float32(topRailPt.y + 0.010), Z: float32(topRailPt.z - 0.004)},
		math3d.Vec3{X: float32(L * 0.5), Y: float32(topRailPt.y + 0.010), Z: float32(topRailPt.z - 0.004)},
		0.020, 12, true)

	// High-visibility transit trim collar rings near ends of top rail.
	for _, side := range []float64{-1, 1} {
		rx0 := side * (L*0.5 - 0.09)
		rx1 := side * (L*0.5 - 0.02)
		mstrbAddCylinder(b.accentTrim,
			math3d.Vec3{X: float32(rx0), Y: float32(topRailPt.y + 0.010), Z: float32(topRailPt.z - 0.004)},
			math3d.Vec3{X: float32(rx1), Y: float32(topRailPt.y + 0.010), Z: float32(topRailPt.z - 0.004)},
			0.022, 12, true)
	}

	// End perimeter frame tubes closing left & right edges of seat+backrest shell.
	for _, side := range []float64{-1, 1} {
		ex := side * (L*0.5 - 0.012)
		edgePts := make([]math3d.Vec3, 0, 14)
		for i := 0; i <= 6; i++ {
			t := float64(i) / 6.0
			pt := mstrbSeatPoint(t, seatY, seatFrontZ, seatBackZ, 0.022)
			edgePts = append(edgePts, math3d.Vec3{X: float32(ex), Y: float32(pt.y), Z: float32(pt.z)})
		}
		for i := 0; i <= 6; i++ {
			t := float64(i) / 6.0
			pt := mstrbBackPoint(t, backBotY, backTopY, backBotZ, backRecline, 0.024)
			edgePts = append(edgePts, math3d.Vec3{X: float32(ex), Y: float32(pt.y), Z: float32(pt.z)})
		}
		mstrbAddTubePath(b.transitSteel, edgePts, 0.015, 10, true)
	}

	// 4. Contoured perforated steel seat slats & perforation dimple/slot arrays.
	seatCount := opts.Slats
	seatSpan := seatFrontZ - seatBackZ
	seatSlatW := (seatSpan / float64(seatCount)) * 0.84
	if seatSlatW > 0.095 {
		seatSlatW = 0.095
	}
	steelThick := 0.016

	perfCols := int(math.Round(L * 11.0))
	if perfCols < 10 {
		perfCols = 10
	}
	if perfCols > 32 {
		perfCols = 32
	}

	for i := 0; i < seatCount; i++ {
		t := 0.5
		if seatCount > 1 {
			t = float64(i) / float64(seatCount-1)
		}
		pt := mstrbSeatPoint(t, seatY, seatFrontZ, seatBackZ, 0.022)
		mstrbAddBeveledPlankX(b.transitSteel, -L*0.5+0.01, L*0.5-0.01, pt.y, pt.z, seatSlatW, steelThick, pt.pitch, 0.003)

		// Perforation recess dots along each steel slat (dark cavity discs flush on top/bottom).
		ny := math.Cos(pt.pitch)
		nz := -math.Sin(pt.pitch)
		for c := 0; c < perfCols; c++ {
			u := (float64(c) + 0.5) / float64(perfCols)
			px := (-L*0.5 + 0.07) + u*(L-0.14)
			jitter := (rng.float64()*2.0 - 1.0) * 0.0005
			mstrbAddPerforationDot(b.perfRecess, px+jitter, pt.y+ny*(steelThick*0.5+0.0012), pt.z+nz*(steelThick*0.5+0.0012), ny, nz, 0.0085)
		}

		// Tamper-resistant stainless button-head bolts at each leg spine.
		for _, lx := range legXs {
			mstrbAddCarriageBolt(b.hardwareSteel, lx, pt.y+ny*(steelThick*0.5), pt.z+nz*(steelThick*0.5), ny, nz, 0.0065, 0.004)
		}
	}

	// 5. Contoured perforated steel backrest slats & perforation dimple arrays.
	backCount := opts.Slats
	backSpanY := backTopY - backBotY
	backSlatW := (backSpanY / float64(backCount)) * 0.82
	if backSlatW > 0.090 {
		backSlatW = 0.090
	}
	for i := 0; i < backCount; i++ {
		t := 0.5
		if backCount > 1 {
			t = float64(i) / float64(backCount-1)
		}
		pt := mstrbBackPoint(t, backBotY, backTopY, backBotZ, backRecline, 0.024)
		mstrbAddBeveledPlankX(b.transitSteel, -L*0.5+0.01, L*0.5-0.01, pt.y, pt.z, backSlatW, steelThick, pt.pitch, 0.003)

		ny := -math.Cos(pt.pitch)
		nz := math.Sin(pt.pitch)
		if nz < 0 {
			ny = -ny
			nz = -nz
		}
		for c := 0; c < perfCols; c++ {
			u := (float64(c) + 0.5) / float64(perfCols)
			px := (-L*0.5 + 0.07) + u*(L-0.14)
			mstrbAddPerforationDot(b.perfRecess, px, pt.y+ny*(steelThick*0.5+0.0012), pt.z+nz*(steelThick*0.5+0.0012), ny, nz, 0.008)
		}
		for _, lx := range legXs {
			mstrbAddCarriageBolt(b.hardwareSteel, lx, pt.y+ny*(steelThick*0.5), pt.z+nz*(steelThick*0.5), ny, nz, 0.0065, 0.004)
		}
	}

	// 6. Tubular bent-steel end armrests and anti-vandalism center divider loops.
	if opts.Armrests {
		armXs := []float64{-L*0.5 + 0.018, 0.0, L*0.5 - 0.018}
		if L >= 2.25 {
			armXs = []float64{-L*0.5 + 0.018, -L * 0.165, L * 0.165, L*0.5 - 0.018}
		}
		for _, ax := range armXs {
			mstrbAddAntiVandalArmrest(b.transitSteel, b.hardwareSteel, ax, seatY, seatFrontZ-0.02, seatBackZ+0.01, backBotY+0.14, backBotZ-backRecline*0.28, 0.017)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared structural detail helpers (baseplates, armrests, bolts, perforations)
// -----------------------------------------------------------------------------

func mstrbAddAnchorBaseplate(plate, bolts *mstrbSubmesh, x, z, w, d, thick float64) {
	mstrbAddBox(plate, x, thick*0.5, z, w, thick, d)
	// Slightly raised weld collar centered on the plate.
	mstrbAddBox(plate, x, thick+0.005, z, w*0.56, 0.010, d*0.56)

	// 4 corner hex anchor bolts with washers.
	ox := w * 0.34
	oz := d * 0.34
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := x + sx*ox
			bz := z + sz*oz
			// Washer
			mstrbAddCylinder(bolts,
				math3d.Vec3{X: float32(bx), Y: float32(thick), Z: float32(bz)},
				math3d.Vec3{X: float32(bx), Y: float32(thick + 0.003), Z: float32(bz)},
				0.009, 8, true)
			// Hex bolt head
			mstrbAddCylinder(bolts,
				math3d.Vec3{X: float32(bx), Y: float32(thick + 0.003), Z: float32(bz)},
				math3d.Vec3{X: float32(bx), Y: float32(thick + 0.012), Z: float32(bz)},
				0.0065, 6, true)
		}
	}
}

func mstrbAddAntiVandalArmrest(frame, bolts *mstrbSubmesh, x, seatY, frontZ, backZ, backAttachY, backAttachZ, radius float64) {
	armY := seatY + 0.185
	pts := []math3d.Vec3{
		{X: float32(x), Y: float32(seatY - 0.025), Z: float32(frontZ - 0.03)},
		{X: float32(x), Y: float32(seatY + 0.045), Z: float32(frontZ - 0.02)},
		{X: float32(x), Y: float32(armY - 0.02), Z: float32(frontZ - 0.035)},
		{X: float32(x), Y: float32(armY), Z: float32(frontZ - 0.08)},
		{X: float32(x), Y: float32(armY), Z: float32(backZ + 0.04)},
		{X: float32(x), Y: float32(backAttachY), Z: float32(backAttachZ)},
	}
	mstrbAddTubePath(frame, pts, radius, 10, true)

	// Mounting bracket flange + bolt under front of armrest.
	mstrbAddBox(frame, x, seatY-0.028, frontZ-0.03, 0.048, 0.014, 0.056)
	mstrbAddCarriageBolt(bolts, x, seatY-0.036, frontZ-0.03, 0, -1, 0.006, 0.006)
}

func mstrbAddFlatBarArmrest(frame, bolts *mstrbSubmesh, x, seatY, frontZ, backZ float64) {
	armY := seatY + 0.175
	barT := 0.014
	barW := 0.042
	// Front upright flat bar.
	mstrbAddBox(frame, x, (seatY+armY)*0.5-0.01, frontZ-0.01, barT, armY-seatY+0.02, barW)
	// Rear upright flat bar.
	mstrbAddBox(frame, x, (seatY+armY)*0.5-0.01, backZ+0.02, barT, armY-seatY+0.02, barW)
	// Horizontal top armrest flat bar.
	mstrbAddBox(frame, x, armY, (frontZ+backZ)*0.5+0.005, barW*0.92, barT, (frontZ-backZ)+0.01)
	// Mounting bolts on side of flat-bar feet.
	mstrbAddCarriageBolt(bolts, x, seatY-0.022, frontZ-0.01, 0, -1, 0.006, 0.005)
	mstrbAddCarriageBolt(bolts, x, seatY-0.022, backZ+0.02, 0, -1, 0.006, 0.005)
}

func mstrbAddCarriageBolt(m *mstrbSubmesh, x, y, z, ny, nz, radius, height float64) {
	nLen := math.Hypot(ny, nz)
	if nLen < 1e-6 {
		ny, nz = 1, 0
	} else {
		ny /= nLen
		nz /= nLen
	}
	a := math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	b := math3d.Vec3{
		X: float32(x),
		Y: float32(y + ny*height),
		Z: float32(z + nz*height),
	}
	mstrbAddCylinder(m, a, b, radius, 8, true)
}

func mstrbAddPerforationDot(m *mstrbSubmesh, x, y, z, ny, nz, radius float64) {
	nLen := math.Hypot(ny, nz)
	if nLen < 1e-6 {
		ny, nz = 1, 0
	} else {
		ny /= nLen
		nz /= nLen
	}
	// Thin dark circular disc sitting flush on the slat face to represent a clean recessed perforation hole.
	a := math3d.Vec3{X: float32(x), Y: float32(y - ny*0.001), Z: float32(z - nz*0.001)}
	b := math3d.Vec3{X: float32(x), Y: float32(y + ny*0.0012), Z: float32(z + nz*0.0012)}
	mstrbAddCylinder(m, a, b, radius, 6, true)
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh builder primitives
// -----------------------------------------------------------------------------

type mstrbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mstrbAddQuad(m *mstrbSubmesh, a, b, c, d math3d.Vec3, n math3d.Vec3, uScale, vScale float32) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c, d)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uScale, Y: 0},
		math3d.Vec2{X: uScale, Y: vScale},
		math3d.Vec2{X: 0, Y: vScale},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mstrbAddBox(m *mstrbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx := sx * 0.5
	hy := sy * 0.5
	hz := sz * 0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)
	ux, uy, uz := float32(sx), float32(sy), float32(sz)

	// +Z
	mstrbAddQuad(m,
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: 0, Y: 0, Z: 1}, ux, uy)
	// -Z
	mstrbAddQuad(m,
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: 0, Y: 0, Z: -1}, ux, uy)
	// +X
	mstrbAddQuad(m,
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: 1, Y: 0, Z: 0}, uz, uy)
	// -X
	mstrbAddQuad(m,
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: -1, Y: 0, Z: 0}, uz, uy)
	// +Y
	mstrbAddQuad(m,
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: 0, Y: 1, Z: 0}, ux, uz)
	// -Y
	mstrbAddQuad(m,
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: 0, Y: -1, Z: 0}, ux, uz)
}

// mstrbAddBeveledPlankX extrudes an 8-point chamfered plank cross-section along X from x0 to x1,
// centered at (cy, cz) and pitched by `pitch` radians in the YZ plane.
func mstrbAddBeveledPlankX(m *mstrbSubmesh, x0, x1, cy, cz, width, thick, pitch, bevel float64) {
	hw := width * 0.5
	ht := thick * 0.5
	bv := math.Min(bevel, math.Min(hw*0.4, ht*0.4))

	// Local 2D contour (u along plank width, v along plank thickness), CCW in (u, v).
	local := [][2]float64{
		{-hw + bv, -ht},
		{hw - bv, -ht},
		{hw, -ht + bv},
		{hw, ht - bv},
		{hw - bv, ht},
		{-hw + bv, ht},
		{-hw, ht - bv},
		{-hw, -ht + bv},
	}

	cp := math.Cos(pitch)
	sp := math.Sin(pitch)
	profile := make([][2]float64, len(local))
	for i, p := range local {
		u, v := p[0], p[1]
		// u maps along (cp*Z + sp*Y), v maps along (-sp*Z + cp*Y)
		z := cz + u*cp - v*sp
		y := cy + u*sp + v*cp
		profile[i] = [2]float64{z, y}
	}
	mstrbAddExtrudedProfileX(m, x0, x1, profile)
}

// mstrbAddExtrudedProfileX extrudes a convex or star-convex 2D (z, y) polygon along X from x0 to x1.
// Profile points are ordered CCW in the (Z, Y) plane so outward normals point cleanly away from the solid.
func mstrbAddExtrudedProfileX(m *mstrbSubmesh, x0, x1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 || x1 <= x0 {
		return
	}

	// Ensure CCW winding in (Z, Y) using signed area.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += profile[i][0]*profile[j][1] - profile[j][0]*profile[i][1]
	}
	pts := profile
	if area < 0 {
		pts = make([][2]float64, n)
		for i := 0; i < n; i++ {
			pts[i] = profile[n-1-i]
		}
	}

	lenX := float32(x1 - x0)
	fx0, fx1 := float32(x0), float32(x1)

	// Side faces.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		dz := z1 - z0
		dy := y1 - y0
		edgeLen := math.Hypot(dz, dy)
		if edgeLen < 1e-7 {
			continue
		}
		// For CCW in (Z, Y), outward normal is (0, -dz, dy) normalized.
		// Verify cross product: (a->b) x (a->d) where a=(x0,y0,z0), b=(x0,y1,z1), c=(x1,y1,z1), d=(x1,y0,z0).
		// (0, dy, dz) x (dx, 0, 0) = (0, dz*dx, -dy*dx). Wait: let's compute exact cross product to be 100% consistent.
		a := math3d.Vec3{X: fx0, Y: float32(y0), Z: float32(z0)}
		b := math3d.Vec3{X: fx1, Y: float32(y0), Z: float32(z0)}
		c := math3d.Vec3{X: fx1, Y: float32(y1), Z: float32(z1)}
		d := math3d.Vec3{X: fx0, Y: float32(y1), Z: float32(z1)}
		// (b-a) = (+dx, 0, 0); (d-a) = (0, dy, dz); cross = (0, -dx*dz, dx*dy) -> unit = (0, -dz/L, dy/L).
		// Since CCW in (Z,Y) has right-hand outward normal (dz_out = dy, dy_out = -dz), that matches!
		nrm := math3d.Vec3{X: 0, Y: float32(-dz / edgeLen), Z: float32(dy / edgeLen)}
		mstrbAddQuad(m, a, b, c, d, nrm, lenX, float32(edgeLen))
	}

	// Compute centroid for end caps.
	cz, cy := 0.0, 0.0
	for _, p := range pts {
		cz += p[0]
		cy += p[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	// +X end cap (normal = +X).
	capCenterPos := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: fx1, Y: float32(cy), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(cz), Y: float32(cy)})
	for i := 0; i < n; i++ {
		m.positions = append(m.positions, math3d.Vec3{X: fx1, Y: float32(pts[i][1]), Z: float32(pts[i][0])})
		m.normals = append(m.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(pts[i][0]), Y: float32(pts[i][1])})
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// In (Y, Z) viewed from +X, (z,y) CCW means (center, j, i) gives +X normal.
		m.indices = append(m.indices, capCenterPos, capCenterPos+1+uint32(j), capCenterPos+1+uint32(i))
	}

	// -X end cap (normal = -X).
	capCenterNeg := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: fx0, Y: float32(cy), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(cz), Y: float32(cy)})
	for i := 0; i < n; i++ {
		m.positions = append(m.positions, math3d.Vec3{X: fx0, Y: float32(pts[i][1]), Z: float32(pts[i][0])})
		m.normals = append(m.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(pts[i][0]), Y: float32(pts[i][1])})
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.indices = append(m.indices, capCenterNeg, capCenterNeg+1+uint32(i), capCenterNeg+1+uint32(j))
	}
}

func mstrbAddCylinder(m *mstrbSubmesh, a, b math3d.Vec3, radius float64, segs int, capped bool) {
	if segs < 3 || radius <= 0 {
		return
	}
	axis := mstrbSub3(b, a)
	length := mstrbLen3(axis)
	if length < 1e-6 {
		return
	}
	w := mstrbScale3(axis, 1.0/length)
	u, v := mstrbBasisFromDir(w)

	ringA := make([]math3d.Vec3, segs)
	ringB := make([]math3d.Vec3, segs)
	nrms := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mstrbAdd3(mstrbScale3(u, ca), mstrbScale3(v, sa))
		nrms[i] = dir
		off := mstrbScale3(dir, radius)
		ringA[i] = mstrbAdd3(a, off)
		ringB[i] = mstrbAdd3(b, off)
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		idx := i % segs
		uCoord := float32(i) / float32(segs)
		m.positions = append(m.positions, ringA[idx], ringB[idx])
		m.normals = append(m.normals, nrms[idx], nrms[idx])
		m.uvs = append(m.uvs,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		p0 := base + uint32(i*2)
		p1 := p0 + 1
		p2 := p0 + 2
		p3 := p0 + 3
		m.indices = append(m.indices, p0, p2, p3, p0, p3, p1)
	}

	if capped {
		// Start cap (normal = -w).
		nw := mstrbScale3(w, -1.0)
		cA := uint32(len(m.positions))
		m.positions = append(m.positions, a)
		m.normals = append(m.normals, nw)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			m.positions = append(m.positions, ringA[i])
			m.normals = append(m.normals, nw)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cA, cA+1+uint32(j), cA+1+uint32(i))
		}

		// End cap (normal = +w).
		cB := uint32(len(m.positions))
		m.positions = append(m.positions, b)
		m.normals = append(m.normals, w)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			m.positions = append(m.positions, ringB[i])
			m.normals = append(m.normals, w)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cB, cB+1+uint32(i), cB+1+uint32(j))
		}
	}
}

func mstrbAddTubePath(m *mstrbSubmesh, pts []math3d.Vec3, radius float64, segs int, capped bool) {
	if len(pts) < 2 || segs < 3 || radius <= 0 {
		return
	}
	// Deduplicate adjacent identical points.
	clean := make([]math3d.Vec3, 0, len(pts))
	clean = append(clean, pts[0])
	for i := 1; i < len(pts); i++ {
		if mstrbLen3(mstrbSub3(pts[i], clean[len(clean)-1])) > 1e-5 {
			clean = append(clean, pts[i])
		}
	}
	if len(clean) < 2 {
		return
	}

	// Parallel-transport frame along polyline for twist-free circular rings.
	nPts := len(clean)
	tangents := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		var t math3d.Vec3
		switch i {
		case 0:
			t = mstrbNorm3(mstrbSub3(clean[1], clean[0]))
		case nPts - 1:
			t = mstrbNorm3(mstrbSub3(clean[nPts-1], clean[nPts-2]))
		default:
			t1 := mstrbNorm3(mstrbSub3(clean[i], clean[i-1]))
			t2 := mstrbNorm3(mstrbSub3(clean[i+1], clean[i]))
			sum := mstrbAdd3(t1, t2)
			if mstrbLen3(sum) < 1e-5 {
				t = t2
			} else {
				t = mstrbNorm3(sum)
			}
		}
		tangents[i] = t
	}

	us := make([]math3d.Vec3, nPts)
	vs := make([]math3d.Vec3, nPts)
	us[0], vs[0] = mstrbBasisFromDir(tangents[0])
	for i := 1; i < nPts; i++ {
		// Project previous U orthogonal to new tangent.
		dot := mstrbDot3(us[i-1], tangents[i])
		proj := mstrbSub3(us[i-1], mstrbScale3(tangents[i], dot))
		if mstrbLen3(proj) < 1e-5 {
			us[i], vs[i] = mstrbBasisFromDir(tangents[i])
		} else {
			us[i] = mstrbNorm3(proj)
			vs[i] = mstrbNorm3(mstrbCross3(tangents[i], us[i]))
		}
	}

	ringStride := segs + 1
	base := uint32(len(m.positions))
	accumLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			accumLen += mstrbLen3(mstrbSub3(clean[i], clean[i-1]))
		}
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s%segs) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := mstrbNorm3(mstrbAdd3(mstrbScale3(us[i], ca), mstrbScale3(vs[i], sa)))
			pos := mstrbAdd3(clean[i], mstrbScale3(nrm, radius))
			m.positions = append(m.positions, pos)
			m.normals = append(m.normals, nrm)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(s) / float32(segs), Y: float32(accumLen)})
		}
	}

	for i := 0; i < nPts-1; i++ {
		r0 := base + uint32(i*ringStride)
		r1 := base + uint32((i+1)*ringStride)
		for s := 0; s < segs; s++ {
			p00 := r0 + uint32(s)
			p01 := r0 + uint32(s+1)
			p10 := r1 + uint32(s)
			p11 := r1 + uint32(s+1)
			m.indices = append(m.indices, p00, p01, p11, p00, p11, p10)
		}
	}

	if capped {
		// Start cap
		nw := mstrbScale3(tangents[0], -1.0)
		c0 := uint32(len(m.positions))
		m.positions = append(m.positions, clean[0])
		m.normals = append(m.normals, nw)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			dir := mstrbAdd3(mstrbScale3(us[0], math.Cos(ang)), mstrbScale3(vs[0], math.Sin(ang)))
			m.positions = append(m.positions, mstrbAdd3(clean[0], mstrbScale3(dir, radius)))
			m.normals = append(m.normals, nw)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for s := 0; s < segs; s++ {
			j := (s + 1) % segs
			m.indices = append(m.indices, c0, c0+1+uint32(j), c0+1+uint32(s))
		}

		// End cap
		last := nPts - 1
		c1 := uint32(len(m.positions))
		m.positions = append(m.positions, clean[last])
		m.normals = append(m.normals, tangents[last])
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			dir := mstrbAdd3(mstrbScale3(us[last], math.Cos(ang)), mstrbScale3(vs[last], math.Sin(ang)))
			m.positions = append(m.positions, mstrbAdd3(clean[last], mstrbScale3(dir, radius)))
			m.normals = append(m.normals, tangents[last])
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for s := 0; s < segs; s++ {
			j := (s + 1) % segs
			m.indices = append(m.indices, c1, c1+1+uint32(s), c1+1+uint32(j))
		}
	}
}

// mstrbFitAndGround scales the generated geometry so its exact bounding box matches
// (targetLength, targetHeight, targetDepth), centers X and Z around 0, and grounds minY at 0.
func mstrbFitAndGround(buckets []*mstrbSubmesh, targetLength, targetDepth, targetHeight float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, m := range buckets {
		for _, v := range m.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
			count++
		}
	}
	if count == 0 {
		return
	}

	curX := maxX - minX
	curY := maxY - minY
	curZ := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curX > 1e-6 {
		sx = targetLength / curX
	}
	if curY > 1e-6 {
		sy = targetHeight / curY
	}
	if curZ > 1e-6 {
		sz = targetDepth / curZ
	}
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	for _, m := range buckets {
		for i, v := range m.positions {
			nx := (float64(v.X) - cx) * sx
			ny := (float64(v.Y) - minY) * sy
			nz := (float64(v.Z) - cz) * sz
			m.positions[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
		for i, n := range m.normals {
			// Inverse-transpose scaling for normals under non-uniform scale.
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-7 {
				m.normals[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

type mstrbRNG struct {
	state uint64
}

func mstrbNewRNG(seed int64) *mstrbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mstrbRNG{state: s}
}

func (r *mstrbRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mstrbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mstrbSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mstrbSRGBToLinear(float64(r) / 255.0),
		mstrbSRGBToLinear(float64(g) / 255.0),
		mstrbSRGBToLinear(float64(b) / 255.0),
	}
}

func mstrbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mstrbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstrbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*10000.0) / 10000.0
		}
	}
	return v
}

func mstrbAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mstrbSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mstrbScale3(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mstrbDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mstrbCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mstrbLen3(v math3d.Vec3) float64 {
	return math.Sqrt(mstrbDot3(v, v))
}

func mstrbNorm3(v math3d.Vec3) math3d.Vec3 {
	l := mstrbLen3(v)
	if l < 1e-7 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return mstrbScale3(v, 1.0/l)
}

func mstrbBasisFromDir(w math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(w.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mstrbNorm3(mstrbCross3(ref, w))
	v := mstrbNorm3(mstrbCross3(w, u))
	return u, v
}

func mstrbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-streetbench-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
