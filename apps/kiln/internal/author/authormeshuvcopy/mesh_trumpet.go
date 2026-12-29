package authormeshuvcopy

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtrmDefaultPreset      = "jazz"
	mtrmDefaultScale       = 1.0
	mtrmDefaultLength      = 0.48
	mtrmDefaultBellRadius  = 0.062
	mtrmDefaultValves      = 3
	mtrmDefaultBanner      = true
	mtrmDefaultSegments    = 20
	mtrmDefaultSeed        = int64(1)
	mtrmDefaultBrassColor  = "#d8a638"
	mtrmDefaultSilverColor = "#d8dce2"
	mtrmDefaultPearlColor  = "#f2efe8"
	mtrmDefaultBannerColor = "#9e1b24"
	mtrmDefaultCordColor   = "#b2222c"

	mtrmMinSegments = 8
	mtrmMaxSegments = 64
	mtrmMinValves   = 0
	mtrmMaxValves   = 4
)

// MeshTrumpetOptions configures BuildMeshTrumpet and WriteMeshTrumpetGLB.
type MeshTrumpetOptions struct {
	Preset      string
	Scale       float64
	Length      float64
	BellRadius  float64
	Valves      int
	Banner      bool
	Segments    int
	Seed        int64
	BrassColor  string
	SilverColor string
	PearlColor  string
	BannerColor string
	CordColor   string
}

// DefaultMeshTrumpetOptions returns the default procedural brass trumpet generator options.
func DefaultMeshTrumpetOptions() MeshTrumpetOptions {
	return MeshTrumpetOptions{
		Preset:      mtrmDefaultPreset,
		Scale:       mtrmDefaultScale,
		Length:      mtrmDefaultLength,
		BellRadius:  mtrmDefaultBellRadius,
		Valves:      mtrmDefaultValves,
		Banner:      mtrmDefaultBanner,
		Segments:    mtrmDefaultSegments,
		Seed:        mtrmDefaultSeed,
		BrassColor:  mtrmDefaultBrassColor,
		SilverColor: mtrmDefaultSilverColor,
		PearlColor:  mtrmDefaultPearlColor,
		BannerColor: mtrmDefaultBannerColor,
		CordColor:   mtrmDefaultCordColor,
	}
}

// MeshTrumpetReport summarizes a BuildMeshTrumpet or WriteMeshTrumpetGLB run.
type MeshTrumpetReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Scale      float64    `json:"scale"`
	Length     float64    `json:"length"`
	BellRadius float64    `json:"bellRadius"`
	Valves     int        `json:"valves"`
	Banner     bool       `json:"banner"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mtrmNormalizedOpts struct {
	preset      string
	scale       float64
	length      float64
	bellRadius  float64
	valves      int
	banner      bool
	segments    int
	seed        int64
	brassColor  [3]float64
	silverColor [3]float64
	pearlColor  [3]float64
	bannerColor [3]float64
	cordColor   [3]float64
}

func mtrmNormalizeOptions(opts MeshTrumpetOptions) (mtrmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtrmDefaultPreset
	}
	switch preset {
	case "jazz", "herald", "bugle", "frenchhorn", "flugelhorn":
	default:
		return mtrmNormalizedOpts{}, fmt.Errorf("gen mesh trumpet: unsupported preset %q (want jazz, herald, bugle, frenchhorn, or flugelhorn)", opts.Preset)
	}

	if !mtrmIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mtrmNormalizedOpts{}, fmt.Errorf("gen mesh trumpet: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !mtrmIsFinite(opts.Length) || opts.Length <= 0 {
		return mtrmNormalizedOpts{}, fmt.Errorf("gen mesh trumpet: length must be finite and > 0, got %v", opts.Length)
	}
	if !mtrmIsFinite(opts.BellRadius) || opts.BellRadius <= 0 {
		return mtrmNormalizedOpts{}, fmt.Errorf("gen mesh trumpet: bell-radius must be finite and > 0, got %v", opts.BellRadius)
	}
	if opts.Valves < mtrmMinValves || opts.Valves > mtrmMaxValves {
		return mtrmNormalizedOpts{}, fmt.Errorf("gen mesh trumpet: valves must be in [%d, %d], got %d", mtrmMinValves, mtrmMaxValves, opts.Valves)
	}
	if opts.Segments < mtrmMinSegments || opts.Segments > mtrmMaxSegments {
		return mtrmNormalizedOpts{}, fmt.Errorf("gen mesh trumpet: segments must be in [%d, %d], got %d", mtrmMinSegments, mtrmMaxSegments, opts.Segments)
	}

	brassColor, err := mtrmParseOptionalHex(opts.BrassColor, mtrmDefaultBrassColor, "brass-color")
	if err != nil {
		return mtrmNormalizedOpts{}, err
	}
	silverColor, err := mtrmParseOptionalHex(opts.SilverColor, mtrmDefaultSilverColor, "silver-color")
	if err != nil {
		return mtrmNormalizedOpts{}, err
	}
	pearlColor, err := mtrmParseOptionalHex(opts.PearlColor, mtrmDefaultPearlColor, "pearl-color")
	if err != nil {
		return mtrmNormalizedOpts{}, err
	}
	bannerColor, err := mtrmParseOptionalHex(opts.BannerColor, mtrmDefaultBannerColor, "banner-color")
	if err != nil {
		return mtrmNormalizedOpts{}, err
	}
	cordColor, err := mtrmParseOptionalHex(opts.CordColor, mtrmDefaultCordColor, "cord-color")
	if err != nil {
		return mtrmNormalizedOpts{}, err
	}

	return mtrmNormalizedOpts{
		preset:      preset,
		scale:       opts.Scale,
		length:      opts.Length,
		bellRadius:  opts.BellRadius,
		valves:      opts.Valves,
		banner:      opts.Banner,
		segments:    opts.Segments,
		seed:        opts.Seed,
		brassColor:  brassColor,
		silverColor: silverColor,
		pearlColor:  pearlColor,
		bannerColor: bannerColor,
		cordColor:   cordColor,
	}, nil
}

func mtrmParseOptionalHex(raw, fallback, label string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	rgb, err := mtrmParseHexRGBLinear(s)
	if err != nil {
		return [3]float64{}, diag.Usagef("-%s: %v", label, err)
	}
	return rgb, nil
}

type mtrmBuckets struct {
	brass  *mtrmSubmesh
	silver *mtrmSubmesh
	pearl  *mtrmSubmesh
	banner *mtrmSubmesh
	cord   *mtrmSubmesh
}

// BuildMeshTrumpet constructs a deterministic procedural brass instrument or herald trumpet prop model.
func BuildMeshTrumpet(opts MeshTrumpetOptions) (*scenemodel.Built, MeshTrumpetReport, error) {
	cfg, err := mtrmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTrumpetReport{}, err
	}

	b := &mtrmBuckets{
		brass:  &mtrmSubmesh{},
		silver: &mtrmSubmesh{},
		pearl:  &mtrmSubmesh{},
		banner: &mtrmSubmesh{},
		cord:   &mtrmSubmesh{},
	}
	rng := mtrmNewRNG(cfg.seed)

	switch cfg.preset {
	case "jazz":
		mtrmBuildJazz(cfg, rng, b)
	case "herald":
		mtrmBuildHerald(cfg, rng, b)
	case "bugle":
		mtrmBuildBugle(cfg, rng, b)
	case "frenchhorn":
		mtrmBuildFrenchHorn(cfg, rng, b)
	case "flugelhorn":
		mtrmBuildFlugelhorn(cfg, rng, b)
	}

	// Ground the completed instrument so its lowest vertex rests on Y = 0.
	mtrmGroundBuckets(b)

	type matSpec struct {
		sub       *mtrmSubmesh
		name      string
		color     [3]float64
		roughness float32
		metallic  float32
	}
	specs := []matSpec{
		{sub: b.brass, name: "trumpet_brass", color: cfg.brassColor, roughness: 0.18, metallic: 0.92},
		{sub: b.silver, name: "trumpet_silver", color: cfg.silverColor, roughness: 0.14, metallic: 0.95},
		{sub: b.pearl, name: "trumpet_pearl", color: cfg.pearlColor, roughness: 0.22, metallic: 0.15},
		{sub: b.banner, name: "trumpet_banner", color: cfg.bannerColor, roughness: 0.78, metallic: 0.04},
		{sub: b.cord, name: "trumpet_cord", color: cfg.cordColor, roughness: 0.72, metallic: 0.06},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.WithArea(sp.sub.positions, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: sp.name,
				BaseColor: math3d.Vec4{
					X: float32(sp.color[0]),
					Y: float32(sp.color[1]),
					Z: float32(sp.color[2]),
					W: 1.0,
				},
				Roughness: sp.roughness,
				Metallic:  sp.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trumpet")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTrumpetReport{}, fmt.Errorf("gen mesh trumpet: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trumpet": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trumpet",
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

	rep := MeshTrumpetReport{
		Preset:     cfg.preset,
		Scale:      cfg.scale,
		Length:     cfg.length,
		BellRadius: cfg.bellRadius,
		Valves:     cfg.valves,
		Banner:     cfg.banner,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mtrmCleanVec3(bMin),
		BoundsMax:  mtrmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTrumpetGLB generates a procedural trumpet prop and writes it atomically to outPath.
func WriteMeshTrumpetGLB(outPath string, opts MeshTrumpetOptions) (MeshTrumpetReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTrumpetReport{}, errors.New("gen mesh trumpet: output path is required")
	}

	built, rep, err := BuildMeshTrumpet(opts)
	if err != nil {
		return MeshTrumpetReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTrumpetReport{}, fmt.Errorf("gen mesh trumpet: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTrumpetReport{}, fmt.Errorf("gen mesh trumpet: mkdir: %w", err)
	}
	if err := mtrmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTrumpetReport{}, fmt.Errorf("gen mesh trumpet: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtrmGroundBuckets(b *mtrmBuckets) {
	subs := []*mtrmSubmesh{b.brass, b.silver, b.pearl, b.banner, b.cord}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += dy
		}
	}
}

// mtrmBuildJazz builds a classic lacquered golden-brass B-flat piston trumpet oriented along +X.
func mtrmBuildJazz(cfg mtrmNormalizedOpts, rng *mtrmRNG, b *mtrmBuckets) {
	L := cfg.length * cfg.scale
	bellR := cfg.bellRadius * cfg.scale
	segs := cfg.segments
	smallSegs := mtrmMaxInt(8, segs*3/4)

	boreR := 0.0125 * L
	leadY := -0.055 * L
	bellY := 0.048 * L
	bowX := 0.72 * L
	backX := 0.24 * L
	mpX := 0.0

	// 1. Cupped silver mouthpiece at the rear (-X end) pointing into +X leadpipe receiver.
	mtrmAddMouthpiece(b.silver, mtrmVec3{mpX, leadY, 0}, mtrmVec3{1, 0, 0}, 0.145*L, 0.028*L, boreR*0.92, segs)

	// Leadpipe receiver collar (brass).
	mtrmAddCylinder(b.brass, mtrmVec3{0.115 * L, leadY, 0}, mtrmVec3{0.155 * L, leadY, 0}, boreR*1.28, boreR*1.12, smallSegs, true, true)

	// 2. Leadpipe from receiver forward to main tuning slide upper crook.
	leadPts := []mtrmVec3{
		{0.150 * L, leadY, 0},
		{0.340 * L, leadY, 0},
		{0.560 * L, leadY, 0},
		{0.640 * L, leadY, 0},
	}
	leadRad := []float64{boreR * 0.94, boreR * 1.00, boreR * 1.05, boreR * 1.08}
	mtrmAddTube(b.brass, leadPts, leadRad, segs, false, false, false)

	// Chrome inner tuning slide tubes (visible slip sleeves).
	mtrmAddCylinder(b.silver, mtrmVec3{0.635 * L, leadY, 0}, mtrmVec3{0.680 * L, leadY, 0}, boreR*0.96, boreR*0.96, smallSegs, false, false)
	mtrmAddCylinder(b.silver, mtrmVec3{0.635 * L, leadY + 0.064*L, 0}, mtrmVec3{0.680 * L, leadY + 0.064*L, 0}, boreR*0.96, boreR*0.96, smallSegs, false, false)

	// Looped main tuning slide bow (U-bend at the front).
	slideMidY := leadY + 0.032*L
	slideHalfH := 0.032 * L
	bowPts, bowRad := mtrmBuildUBend(0.675*L, bowX, slideMidY, 0, slideHalfH, boreR*1.09, 14)
	mtrmAddTube(b.brass, bowPts, bowRad, segs, false, false, false)

	// Water key (spit valve) lever on bottom of tuning slide bow.
	wkBase := mtrmVec3{bowX - 0.015*L, leadY - boreR*1.15, 0}
	mtrmAddCylinder(b.silver, wkBase, mtrmVec3{bowX - 0.075*L, leadY - boreR*1.75, 0}, boreR*0.24, boreR*0.18, 8, true, true)
	mtrmAddCylinder(b.silver, mtrmVec3{bowX - 0.015*L, leadY - boreR*0.85, 0}, mtrmVec3{bowX - 0.015*L, leadY - boreR*1.55, 0}, boreR*0.42, boreR*0.36, 10, true, true)

	// Return tubing from tuning slide upper arm back into the valve block.
	retPts := []mtrmVec3{
		{0.640 * L, leadY + 0.064*L, 0},
		{0.520 * L, leadY + 0.064*L, 0},
		{0.340 * L, leadY + 0.064*L, 0},
	}
	retRad := []float64{boreR * 1.06, boreR * 1.06, boreR * 1.06}
	mtrmAddTube(b.brass, retPts, retRad, segs, true, true, false)

	// 3. Piston valve cluster (vertical cylinders along Y).
	valveCount := cfg.valves
	if valveCount > 0 {
		vSpacing := 0.048 * L
		vStartX := 0.44*L - 0.5*float64(valveCount-1)*vSpacing
		vBotY := leadY - 0.052*L
		vTopY := bellY + 0.060*L
		casingR := boreR * 1.72

		for i := 0; i < valveCount; i++ {
			vx := vStartX + float64(i)*vSpacing
			// Slight deterministic button depression variation per valve.
			press := (rng.Float64() * 0.008) * L

			// Brass cylindrical valve casing.
			mtrmAddCylinder(b.brass, mtrmVec3{vx, vBotY, 0}, mtrmVec3{vx, vTopY, 0}, casingR, casingR, segs, true, true)
			// Knurled bottom cap (chrome/silver).
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vBotY - 0.016*L, 0}, mtrmVec3{vx, vBotY + 0.004*L, 0}, casingR*1.12, casingR*1.12, segs, true, true)
			// Top valve cap (chrome/silver).
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vTopY - 0.004*L, 0}, mtrmVec3{vx, vTopY + 0.014*L, 0}, casingR*1.14, casingR*1.04, segs, true, true)
			// Piston stem (chrome).
			stemTop := vTopY + 0.046*L - press
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vTopY + 0.012*L, 0}, mtrmVec3{vx, stemTop, 0}, boreR*0.42, boreR*0.42, smallSegs, true, true)
			// Button bezel (brass).
			mtrmAddCylinder(b.brass, mtrmVec3{vx, stemTop - 0.004*L, 0}, mtrmVec3{vx, stemTop + 0.006*L, 0}, casingR*0.86, casingR*0.92, segs, true, true)
			// Mother-of-pearl inlaid finger button.
			mtrmAddCylinder(b.pearl, mtrmVec3{vx, stemTop + 0.004*L, 0}, mtrmVec3{vx, stemTop + 0.011*L, 0}, casingR*0.76, casingR*0.72, segs, true, true)

			// Valve tuning slides (crooks) protruding to the side/front/back.
			switch i {
			case 0: // 1st valve slide with thumb saddle toward -X.
				sPts, sRad := mtrmBuildSideSlide(vx, vBotY+0.070*L, -casingR*0.9, -0.075*L, 0.024*L, boreR*0.88, -1)
				mtrmAddTube(b.brass, sPts, sRad, smallSegs, true, true, false)
				// Thumb ring on 1st slide.
				mtrmAddTorus(b.brass, mtrmVec3{vx - 0.052*L, vBotY + 0.105*L, -casingR * 0.9}, mtrmVec3{0, 0, 1}, 0.020*L, 0.0038*L, smallSegs, 10)
			case 1: // 2nd valve short side crook (+Z).
				cPts := []mtrmVec3{
					{vx, vBotY + 0.062*L, casingR * 0.7},
					{vx, vBotY + 0.062*L, casingR*0.7 + 0.032*L},
					{vx, vBotY + 0.092*L, casingR*0.7 + 0.032*L},
					{vx, vBotY + 0.092*L, casingR * 0.7},
				}
				cRad := []float64{boreR * 0.86, boreR * 0.86, boreR * 0.86, boreR * 0.86}
				mtrmAddTube(b.brass, cPts, cRad, smallSegs, true, true, false)
			case 2: // 3rd valve long forward slide (+X) with finger ring.
				sPts, sRad := mtrmBuildSideSlide(vx, vBotY+0.044*L, casingR*0.85, 0.145*L, 0.024*L, boreR*0.88, 1)
				mtrmAddTube(b.brass, sPts, sRad, smallSegs, true, true, false)
				// Chrome inner slide tip.
				mtrmAddCylinder(b.silver, mtrmVec3{vx + 0.03*L, vBotY + 0.032*L, casingR * 0.85}, mtrmVec3{vx + 0.07*L, vBotY + 0.032*L, casingR * 0.85}, boreR*0.80, boreR*0.80, 10, false, false)
				// 3rd valve finger ring.
				mtrmAddTorus(b.brass, mtrmVec3{vx + 0.088*L, vBotY + 0.012*L, casingR * 0.85}, mtrmVec3{0, 0, 1}, 0.021*L, 0.0038*L, smallSegs, 10)
			default: // Optional 4th valve crook.
				sPts, sRad := mtrmBuildSideSlide(vx, vBotY+0.055*L, -casingR*0.85, 0.095*L, 0.022*L, boreR*0.84, 1)
				mtrmAddTube(b.brass, sPts, sRad, smallSegs, true, true, false)
			}
		}
	}

	// 4. Rear bell bow (U-bend from valve exit back to bell tail) and long bell stem.
	rearMidY := (leadY + 0.064*L + bellY) * 0.5
	rearHalfH := math.Abs(bellY-(leadY+0.064*L)) * 0.5
	if rearHalfH < 0.015*L {
		rearHalfH = 0.020 * L
	}
	rearPts, rearRad := mtrmBuildUBend(0.350*L, backX, rearMidY, 0, rearHalfH, boreR*1.06, 12)
	mtrmAddTube(b.brass, rearPts, rearRad, segs, false, false, false)

	// Bell stem running along +X above the valve block up to the flared bell start.
	bellStartX := 0.66 * L
	stemPts := []mtrmVec3{
		{0.345 * L, bellY, 0},
		{0.480 * L, bellY, 0},
		{bellStartX, bellY, 0},
	}
	stemRad := []float64{boreR * 1.08, boreR * 1.24, boreR * 1.56}
	mtrmAddTube(b.brass, stemPts, stemRad, segs, false, false, false)

	// 5. Wide flared exponential acoustic bell with rolled rim and hollow interior throat.
	bellLen := L - bellStartX
	mtrmAddBell(b.brass, mtrmVec3{bellStartX, bellY, 0}, mtrmVec3{1, 0, 0}, bellLen, boreR*1.56, bellR, 3.6, segs, 18)

	// 6. Structural braces and pinky hook.
	mtrmAddCylinder(b.brass, mtrmVec3{0.58 * L, leadY, 0}, mtrmVec3{0.58 * L, bellY, 0}, boreR*0.36, boreR*0.36, 10, true, true)
	mtrmAddCylinder(b.brass, mtrmVec3{0.30 * L, leadY, 0}, mtrmVec3{0.30 * L, bellY, 0}, boreR*0.34, boreR*0.34, 10, true, true)
	// Pinky ring on top of leadpipe near front of valves.
	mtrmAddTorus(b.brass, mtrmVec3{0.555 * L, bellY + 0.024*L, 0}, mtrmVec3{0, 0, 1}, 0.018*L, 0.0035*L, smallSegs, 10)
}

// mtrmBuildHerald builds a long straight medieval royal fanfare brass trumpet with ornamental pommel rings
// and an optional hanging embroidered crimson-and-gold heraldic banner.
func mtrmBuildHerald(cfg mtrmNormalizedOpts, rng *mtrmRNG, b *mtrmBuckets) {
	// Herald trumpets are long and stately (~1.65x nominal trumpet length).
	L := cfg.length * cfg.scale * 1.65
	bellR := cfg.bellRadius * cfg.scale * 1.12
	segs := cfg.segments
	smallSegs := mtrmMaxInt(8, segs*3/4)
	boreR := 0.0085 * L

	// 1. Turned silver/chrome mouthpiece at X = 0 pointing along +X.
	mtrmAddMouthpiece(b.silver, mtrmVec3{0, 0, 0}, mtrmVec3{1, 0, 0}, 0.088*L, 0.019*L, boreR*0.92, segs)

	// 2. Long straight slender tapered brass barrel.
	bellStartX := 0.72 * L
	barrelPts := make([]mtrmVec3, 10)
	barrelRad := make([]float64, 10)
	for i := 0; i < 10; i++ {
		t := float64(i) / 9.0
		x := 0.075*L + t*(bellStartX-0.075*L)
		r := boreR * (0.95 + 0.95*math.Pow(t, 1.35))
		barrelPts[i] = mtrmVec3{x, 0, 0}
		barrelRad[i] = r
	}
	mtrmAddTube(b.brass, barrelPts, barrelRad, segs, false, false, false)

	// 3. Ornamental turned pommel bosses and beaded rings along the barrel.
	pommelFracs := []float64{0.18, 0.42, 0.64}
	for _, f := range pommelFracs {
		px := f * L
		localR := boreR * (0.95 + 0.95*math.Pow((px-0.075*L)/(bellStartX-0.075*L), 1.35))
		// Central spherical boss.
		mtrmAddSphere(b.brass, mtrmVec3{px, 0, 0}, localR*2.05, smallSegs, smallSegs/2+2)
		// Flanking collar rings.
		mtrmAddTorus(b.brass, mtrmVec3{px - localR*1.6, 0, 0}, mtrmVec3{1, 0, 0}, localR*1.35, localR*0.36, smallSegs, 8)
		mtrmAddTorus(b.brass, mtrmVec3{px + localR*1.6, 0, 0}, mtrmVec3{1, 0, 0}, localR*1.35, localR*0.36, smallSegs, 8)
		// Silver accent ring.
		mtrmAddTorus(b.silver, mtrmVec3{px, 0, 0}, mtrmVec3{1, 0, 0}, localR*2.12, localR*0.20, smallSegs, 8)
	}

	// 4. Wide flared royal exponential bell.
	mtrmAddBell(b.brass, mtrmVec3{bellStartX, 0, 0}, mtrmVec3{1, 0, 0}, L-bellStartX, barrelRad[len(barrelRad)-1], bellR, 3.8, segs, 18)

	// 5. Hanging embroidered crimson-and-gold heraldic banner suspended beneath the barrel.
	if cfg.banner {
		mtrmAddHeraldBanner(b, rng, 0.28*L, 0.60*L, -0.028*L, 0.30*L, boreR, smallSegs)
	}
}

// mtrmBuildBugle builds a compact valveless military cavalry brass bugle wrapped with braided crimson cord & tassels.
func mtrmBuildBugle(cfg mtrmNormalizedOpts, rng *mtrmRNG, b *mtrmBuckets) {
	L := cfg.length * cfg.scale * 0.78
	bellR := cfg.bellRadius * cfg.scale * 0.96
	segs := cfg.segments
	smallSegs := mtrmMaxInt(8, segs*3/4)
	boreR := 0.0155 * L

	lowY := -0.068 * L
	highY := 0.068 * L
	frontX := 0.62 * L
	rearX := 0.20 * L

	// 1. Cupped silver mouthpiece at X = 0.
	mtrmAddMouthpiece(b.silver, mtrmVec3{0, lowY, 0}, mtrmVec3{1, 0, 0}, 0.16*L, 0.032*L, boreR*0.88, segs)
	// Silver mouthpiece receiver ferrule.
	mtrmAddCylinder(b.silver, mtrmVec3{0.125 * L, lowY, 0}, mtrmVec3{0.175 * L, lowY, 0}, boreR*1.18, boreR*1.12, smallSegs, true, true)

	// 2. Single continuous conical loop: lower leadpipe -> front U-bend -> upper back pipe -> rear U-bend -> bell throat.
	var pts []mtrmVec3
	var rads []float64

	// Lower straight run.
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		pts = append(pts, mtrmVec3{0.17*L + t*(frontX-0.17*L), lowY, 0})
		rads = append(rads, boreR*(0.92+0.25*t))
	}
	// Front U-bend curving up to mid-upper return.
	midY := 0.0
	frontHalfH := (midY - lowY) * 0.5
	frontCenterY := (lowY + midY) * 0.5
	for i := 1; i <= 10; i++ {
		ang := -math.Pi/2 + math.Pi*float64(i)/10.0
		pts = append(pts, mtrmVec3{frontX + math.Cos(ang)*frontHalfH*1.15, frontCenterY + math.Sin(ang)*frontHalfH, 0.008 * L * math.Sin(ang)})
		rads = append(rads, boreR*(1.17+0.15*float64(i)/10.0))
	}
	// Mid return pipe heading back toward rearX.
	for i := 1; i <= 6; i++ {
		t := float64(i) / 6.0
		pts = append(pts, mtrmVec3{frontX - t*(frontX-rearX), midY, 0.008 * L * (1.0 - t)})
		rads = append(rads, boreR*(1.32+0.18*t))
	}
	// Rear U-bend curving up to bell axis highY.
	rearHalfH := (highY - midY) * 0.5
	rearCenterY := (midY + highY) * 0.5
	for i := 1; i <= 10; i++ {
		ang := -math.Pi/2 - math.Pi*float64(i)/10.0
		pts = append(pts, mtrmVec3{rearX + math.Cos(ang)*rearHalfH*1.15, rearCenterY + math.Sin(ang)*rearHalfH, 0})
		rads = append(rads, boreR*(1.50+0.20*float64(i)/10.0))
	}
	// Upper bell stem leading into flared bell.
	bellStartX := 0.56 * L
	for i := 1; i <= 5; i++ {
		t := float64(i) / 5.0
		pts = append(pts, mtrmVec3{rearX + t*(bellStartX-rearX), highY, 0})
		rads = append(rads, boreR*(1.70+0.42*t))
	}
	mtrmAddTube(b.brass, pts, rads, segs, false, false, false)

	// 3. Flared conical military bugle bell.
	mtrmAddBell(b.brass, mtrmVec3{bellStartX, highY, 0}, mtrmVec3{1, 0, 0}, L-bellStartX, rads[len(rads)-1], bellR, 3.2, segs, 18)

	// Silver tuning ferrules and loop rings for cord attachment.
	mtrmAddTorus(b.silver, mtrmVec3{0.26 * L, lowY - boreR*1.1, 0}, mtrmVec3{0, 0, 1}, boreR*0.65, boreR*0.22, 12, 8)
	mtrmAddTorus(b.silver, mtrmVec3{0.52 * L, lowY - boreR*1.2, 0}, mtrmVec3{0, 0, 1}, boreR*0.65, boreR*0.22, 12, 8)

	// 4. Braided crimson cavalry cord wrapped around the body + twin hanging tassels.
	phase := rng.Float64() * 2 * math.Pi
	mtrmAddBraidedBugleCord(b.cord, b.brass, 0.25*L, 0.53*L, lowY, highY, boreR, phase, smallSegs)
}

// mtrmBuildFrenchHorn builds a circular coiled orchestral brass French horn with rotary valves and wide sweeping hand-bell.
func mtrmBuildFrenchHorn(cfg mtrmNormalizedOpts, rng *mtrmRNG, b *mtrmBuckets) {
	// Circular hoop radius scaled from length and scale.
	R := cfg.length * cfg.scale * 0.36
	bellR := cfg.bellRadius * cfg.scale * 2.15
	segs := cfg.segments
	smallSegs := mtrmMaxInt(8, segs*3/4)
	boreR := 0.036 * R

	// 1. Main circular coiled brass hoop (1.15 turns in the XY plane with subtle helical Z offset).
	hoopSteps := mtrmMaxInt(36, segs*2)
	hoopPts := make([]mtrmVec3, hoopSteps+1)
	hoopRad := make([]float64, hoopSteps+1)
	startAng := 0.65 * math.Pi
	totalSweep := 2.08 * math.Pi
	for i := 0; i <= hoopSteps; i++ {
		t := float64(i) / float64(hoopSteps)
		ang := startAng - t*totalSweep
		z := -0.04*R + 0.08*R*t
		hoopPts[i] = mtrmVec3{R * math.Cos(ang), R * math.Sin(ang), z}
		hoopRad[i] = boreR * (0.90 + 0.95*math.Pow(t, 1.8))
	}
	mtrmAddTube(b.brass, hoopPts, hoopRad, segs, false, false, false)

	// 2. Inner auxiliary coil loop (classic double-horn tubing inside the main hoop).
	innerR := R * 0.78
	innerSteps := mtrmMaxInt(28, segs*3/2)
	innerPts := make([]mtrmVec3, innerSteps+1)
	innerRad := make([]float64, innerSteps+1)
	for i := 0; i <= innerSteps; i++ {
		t := float64(i) / float64(innerSteps)
		ang := 0.35*math.Pi - t*1.65*math.Pi
		z := 0.05 * R * math.Sin(t*math.Pi)
		innerPts[i] = mtrmVec3{innerR * math.Cos(ang), innerR * math.Sin(ang), z}
		innerRad[i] = boreR * 0.86
	}
	mtrmAddTube(b.brass, innerPts, innerRad, smallSegs, true, true, false)

	// 3. Slender leadpipe tangentially exiting upper-left with conical horn mouthpiece.
	lpStart := hoopPts[0]
	lpDir := mtrmNorm(mtrmVec3{-math.Sin(startAng), math.Cos(startAng), -0.06})
	lpEnd := mtrmAdd(lpStart, mtrmScale(lpDir, 0.55*R))
	mtrmAddTube(b.brass, []mtrmVec3{lpStart, lpEnd}, []float64{boreR * 0.90, boreR * 0.68}, smallSegs, false, false, false)
	mtrmAddMouthpiece(b.silver, mtrmAdd(lpEnd, mtrmScale(lpDir, 0.22*R)), mtrmScale(lpDir, -1), 0.24*R, 0.055*R, boreR*0.66, smallSegs)

	// 4. Sweeping hand-bell flaring outward and downward-right from the end of the main hoop.
	bellTailStart := hoopPts[len(hoopPts)-1]
	endAng := startAng - totalSweep
	// Tangent along the clockwise coil.
	bellDir := mtrmNorm(mtrmVec3{math.Sin(endAng) + 0.35, -math.Cos(endAng) - 0.55, 0.12})
	bellStartR := hoopRad[len(hoopRad)-1]
	mtrmAddBell(b.brass, bellTailStart, bellDir, 1.05*R, bellStartR, bellR, 3.1, segs, 20)

	// 5. Rotary valve cluster in the center of the hoop with chrome linkages and curved finger levers.
	valveCount := cfg.valves
	if valveCount > 0 {
		vSpacing := 0.21 * R
		vStartX := -0.5 * float64(valveCount-1) * vSpacing
		vY := 0.06 * R
		drumR := 0.095 * R
		drumDepth := 0.14 * R

		// Support bar spanning rotary casings.
		mtrmAddCylinder(b.silver,
			mtrmVec3{vStartX - 0.12*R, vY - 0.14*R, drumDepth * 0.65},
			mtrmVec3{vStartX + float64(valveCount-1)*vSpacing + 0.12*R, vY - 0.14*R, drumDepth * 0.65},
			boreR*0.32, boreR*0.32, 10, true, true)

		for i := 0; i < valveCount; i++ {
			vx := vStartX + float64(i)*vSpacing
			press := rng.Float64() * 0.025 * R

			// Brass rotary valve drum (axis along Z).
			mtrmAddCylinder(b.brass, mtrmVec3{vx, vY, -drumDepth * 0.5}, mtrmVec3{vx, vY, drumDepth * 0.5}, drumR, drumR, segs, true, true)
			// Chrome rotor cap on back and front.
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vY, drumDepth * 0.48}, mtrmVec3{vx, vY, drumDepth * 0.62}, drumR*0.72, drumR*0.64, smallSegs, true, true)
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vY, -drumDepth * 0.62}, mtrmVec3{vx, vY, -drumDepth * 0.48}, drumR*0.72, drumR*0.72, smallSegs, true, true)

			// Valve slide loop extending upward/downward from each rotor.
			slideLen := (0.28 + 0.08*float64(i)) * R
			sPts := []mtrmVec3{
				{vx - 0.04*R, vY + drumR*0.8, 0},
				{vx - 0.04*R, vY + drumR*0.8 + slideLen, 0},
				{vx + 0.04*R, vY + drumR*0.8 + slideLen, 0},
				{vx + 0.04*R, vY + drumR*0.8, 0},
			}
			sRad := []float64{boreR * 0.76, boreR * 0.76, boreR * 0.76, boreR * 0.76}
			mtrmAddTube(b.brass, sPts, sRad, smallSegs, true, true, false)

			// Curved chrome finger lever (spatula) with pearl inlay pad.
			leverTip := mtrmVec3{vx, vY - 0.34*R + press, drumDepth * 0.82}
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vY - 0.14*R, drumDepth * 0.65}, leverTip, boreR*0.30, boreR*0.48, 10, true, true)
			mtrmAddSphere(b.pearl, mtrmAdd(leverTip, mtrmVec3{0, 0, boreR * 0.35}), boreR*0.56, 10, 6)
		}
	}

	// Radial braces connecting inner coil to main hoop.
	for _, ang := range []float64{0.15 * math.Pi, -0.45 * math.Pi, -1.05 * math.Pi} {
		p0 := mtrmVec3{innerR * math.Cos(ang), innerR * math.Sin(ang), 0}
		p1 := mtrmVec3{R * math.Cos(ang), R * math.Sin(ang), 0}
		mtrmAddCylinder(b.brass, p0, p1, boreR*0.32, boreR*0.32, 8, true, true)
	}
}

// mtrmBuildFlugelhorn builds a silver-plated wide-conical-bore mellow jazz flugelhorn with deep bell.
func mtrmBuildFlugelhorn(cfg mtrmNormalizedOpts, rng *mtrmRNG, b *mtrmBuckets) {
	// Flugelhorn is slightly shorter and noticeably deeper/wider-conical than a B-flat trumpet.
	L := cfg.length * cfg.scale * 0.90
	bellR := cfg.bellRadius * cfg.scale * 1.32
	segs := cfg.segments
	smallSegs := mtrmMaxInt(8, segs*3/4)
	boreR := 0.0155 * L

	leadY := -0.050 * L
	bellY := 0.056 * L
	backX := 0.20 * L

	// 1. Deep cupped silver mouthpiece entering straight into the valve cluster leadpipe.
	mtrmAddMouthpiece(b.silver, mtrmVec3{0, leadY, 0}, mtrmVec3{1, 0, 0}, 0.15*L, 0.032*L, boreR*0.95, segs)
	// Warm brass accent ferrule at mouthpiece receiver.
	mtrmAddCylinder(b.brass, mtrmVec3{0.115 * L, leadY, 0}, mtrmVec3{0.155 * L, leadY, 0}, boreR*1.26, boreR*1.16, smallSegs, true, true)

	// 2. Wide conical leadpipe feeding directly into the front of the 3rd/1st valve cluster (flugelhorn signature).
	leadPts := []mtrmVec3{
		{0.15 * L, leadY, 0},
		{0.34 * L, leadY, 0},
		{0.50 * L, leadY, 0},
	}
	leadRad := []float64{boreR * 0.98, boreR * 1.12, boreR * 1.24}
	mtrmAddTube(b.silver, leadPts, leadRad, segs, false, true, false)

	// 3. Silver-plated piston valve cluster with brass trim rings and mother-of-pearl buttons.
	valveCount := cfg.valves
	if valveCount > 0 {
		vSpacing := 0.054 * L
		vStartX := 0.44*L - 0.5*float64(valveCount-1)*vSpacing
		vBotY := leadY - 0.058*L
		vTopY := bellY + 0.062*L
		casingR := boreR * 1.65

		for i := 0; i < valveCount; i++ {
			vx := vStartX + float64(i)*vSpacing
			press := rng.Float64() * 0.008 * L

			// Silver-plated casing.
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vBotY, 0}, mtrmVec3{vx, vTopY, 0}, casingR, casingR, segs, true, true)
			// Brass bottom and top trim caps.
			mtrmAddCylinder(b.brass, mtrmVec3{vx, vBotY - 0.016*L, 0}, mtrmVec3{vx, vBotY + 0.004*L, 0}, casingR*1.12, casingR*1.12, segs, true, true)
			mtrmAddCylinder(b.brass, mtrmVec3{vx, vTopY - 0.004*L, 0}, mtrmVec3{vx, vTopY + 0.014*L, 0}, casingR*1.14, casingR*1.04, segs, true, true)
			// Piston stem.
			stemTop := vTopY + 0.048*L - press
			mtrmAddCylinder(b.silver, mtrmVec3{vx, vTopY + 0.012*L, 0}, mtrmVec3{vx, stemTop, 0}, boreR*0.40, boreR*0.40, smallSegs, true, true)
			// Brass bezel & pearl button.
			mtrmAddCylinder(b.brass, mtrmVec3{vx, stemTop - 0.004*L, 0}, mtrmVec3{vx, stemTop + 0.006*L, 0}, casingR*0.86, casingR*0.92, segs, true, true)
			mtrmAddCylinder(b.pearl, mtrmVec3{vx, stemTop + 0.004*L, 0}, mtrmVec3{vx, stemTop + 0.012*L, 0}, casingR*0.76, casingR*0.72, segs, true, true)

			// Downward-looping valve slides (characteristic vertical flugelhorn slides).
			slideDrop := (0.075 + 0.028*float64(i)) * L
			zOff := casingR * 0.78
			if i%2 == 1 {
				zOff = -zOff
			}
			sPts := []mtrmVec3{
				{vx - 0.012*L, vBotY + 0.030*L, zOff},
				{vx - 0.012*L, vBotY - slideDrop, zOff},
				{vx + 0.012*L, vBotY - slideDrop, zOff},
				{vx + 0.012*L, vBotY + 0.030*L, zOff},
			}
			sRad := []float64{boreR * 0.82, boreR * 0.82, boreR * 0.82, boreR * 0.82}
			mtrmAddTube(b.silver, sPts, sRad, smallSegs, true, true, false)
		}
	}

	// 4. Broad conical wrap from valves rearward and up into the deep bell throat.
	rearMidY := (leadY + bellY) * 0.5
	rearHalfH := (bellY - leadY) * 0.5
	rearPts, rearRad := mtrmBuildUBend(0.36*L, backX, rearMidY, 0, rearHalfH, boreR*1.32, 14)
	mtrmAddTube(b.silver, rearPts, rearRad, segs, false, false, false)

	// Conical bell stem (faster taper than jazz trumpet).
	bellStartX := 0.56 * L
	stemPts := []mtrmVec3{
		{0.35 * L, bellY, 0},
		{0.46 * L, bellY, 0},
		{bellStartX, bellY, 0},
	}
	stemRad := []float64{boreR * 1.35, boreR * 1.65, boreR * 2.08}
	mtrmAddTube(b.silver, stemPts, stemRad, segs, false, false, false)

	// 5. Deep, wide-conical mellow flugelhorn bell (silver-plated).
	mtrmAddBell(b.silver, mtrmVec3{bellStartX, bellY, 0}, mtrmVec3{1, 0, 0}, L-bellStartX, boreR*2.08, bellR, 2.8, segs, 18)

	// 6. Braces and brass 3rd-valve trigger lever.
	mtrmAddCylinder(b.silver, mtrmVec3{0.28 * L, leadY, 0}, mtrmVec3{0.28 * L, bellY, 0}, boreR*0.34, boreR*0.34, 10, true, true)
	mtrmAddCylinder(b.brass, mtrmVec3{0.48 * L, leadY - 0.03*L, boreR * 1.4}, mtrmVec3{0.58 * L, leadY - 0.07*L, boreR * 1.4}, boreR*0.26, boreR*0.22, 8, true, true)
}

// mtrmBuildUBend creates a smooth 180-degree U-bend in the XY plane from (xStart, midY-halfH) around xApex to (xStart, midY+halfH).
func mtrmBuildUBend(xStart, xApex, midY, z, halfH, radius float64, steps int) ([]mtrmVec3, []float64) {
	pts := make([]mtrmVec3, 0, steps+3)
	rads := make([]float64, 0, steps+3)
	dir := 1.0
	if xApex < xStart {
		dir = -1.0
	}
	bendR := math.Abs(xApex - xStart)
	if bendR < halfH {
		bendR = halfH
	}
	centerX := xApex - dir*halfH

	pts = append(pts, mtrmVec3{xStart, midY - halfH, z})
	rads = append(rads, radius)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := -math.Pi/2 + math.Pi*t
		x := centerX + dir*math.Cos(ang)*halfH
		y := midY + math.Sin(ang)*halfH
		pts = append(pts, mtrmVec3{x, y, z})
		rads = append(rads, radius)
	}
	pts = append(pts, mtrmVec3{xStart, midY + halfH, z})
	rads = append(rads, radius)
	return pts, rads
}

// mtrmBuildSideSlide builds a U-shaped valve tuning slide extending along dir*X from (vx, y, z).
func mtrmBuildSideSlide(vx, y, z, length, spread, radius, dir float64) ([]mtrmVec3, []float64) {
	halfH := spread * 0.5
	return mtrmBuildUBend(vx, vx+dir*length, y, z, halfH, radius, 10)
}

// mtrmAddMouthpiece builds a turned brass-instrument mouthpiece along axis from origin (cup rim) to origin + length*axis (shank end).
func mtrmAddMouthpiece(sub *mtrmSubmesh, origin, axis mtrmVec3, length, rimR, shankR float64, segs int) {
	dir := mtrmNorm(axis)
	u, v := mtrmPerpFrame(dir)

	// Profile (t in [0,1], radius): rim -> cup -> throat -> tapered backbore shank.
	type profPt struct {
		t float64
		r float64
	}
	profile := []profPt{
		{0.00, rimR * 0.72},
		{0.02, rimR * 0.96},
		{0.06, rimR * 1.00},
		{0.11, rimR * 0.94},
		{0.18, rimR * 0.74},
		{0.28, rimR * 0.50},
		{0.40, shankR * 0.78},
		{0.58, shankR * 0.92},
		{0.82, shankR * 1.02},
		{1.00, shankR * 0.96},
	}

	pts := make([]mtrmVec3, len(profile))
	rads := make([]float64, len(profile))
	for i, p := range profile {
		pts[i] = mtrmAdd(origin, mtrmScale(dir, p.t*length))
		rads[i] = p.r
	}
	mtrmAddTube(sub, pts, rads, segs, false, true, false)

	// Shallow concave cup interior so the mouthpiece opening looks recessed.
	cupDepth := 0.20 * length
	cupR := rimR * 0.72
	throatR := shankR * 0.42
	centerRim := origin
	centerBottom := mtrmAdd(origin, mtrmScale(dir, cupDepth))

	ringStart := make([]uint32, segs+1)
	ringBot := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		ang := 2 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrmAdd(mtrmScale(u, ca), mtrmScale(v, sa))
		pRim := mtrmAdd(centerRim, mtrmScale(radial, cupR))
		pBot := mtrmAdd(centerBottom, mtrmScale(radial, throatR))
		// Inward-facing normal for concave cup wall.
		inNorm := mtrmNorm(mtrmSub(mtrmScale(dir, -0.35), radial))
		uf := float64(j) / float64(segs)
		ringStart[j] = sub.AddVertex(pRim.x, pRim.y, pRim.z, inNorm.x, inNorm.y, inNorm.z, uf, 0)
		ringBot[j] = sub.AddVertex(pBot.x, pBot.y, pBot.z, inNorm.x, inNorm.y, inNorm.z, uf, 1)
	}
	for j := 0; j < segs; j++ {
		sub.AddTri(ringStart[j], ringBot[j+1], ringStart[j+1])
		sub.AddTri(ringStart[j], ringBot[j], ringBot[j+1])
	}
	// Recessed cup bottom cap facing -dir.
	negDir := mtrmScale(dir, -1)
	cIdx := sub.AddVertex(centerBottom.x, centerBottom.y, centerBottom.z, negDir.x, negDir.y, negDir.z, 0.5, 0.5)
	capRing := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		ang := 2 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrmAdd(mtrmScale(u, ca), mtrmScale(v, sa))
		p := mtrmAdd(centerBottom, mtrmScale(radial, throatR))
		capRing[j] = sub.AddVertex(p.x, p.y, p.z, negDir.x, negDir.y, negDir.z, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for j := 0; j < segs; j++ {
		sub.AddTri(cIdx, capRing[j+1], capRing[j])
	}
}

// mtrmAddBell builds a realistic hollow flared exponential acoustic bell with rolled rim bead and interior throat.
func mtrmAddBell(sub *mtrmSubmesh, origin, axis mtrmVec3, length, startR, bellR, flareK float64, segs, rings int) {
	dir := mtrmNorm(axis)
	u, v := mtrmPerpFrame(dir)
	expDenom := math.Exp(flareK) - 1.0
	rimThick := math.Max(0.0025*length, 0.045*bellR)

	// Build full closed outer -> rolled rim -> inner throat profile.
	type bellRing struct {
		s  float64
		r  float64
		ns float64 // normal component along dir
		nr float64 // normal component along radial
	}
	outerRings := make([]bellRing, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		s := t * length
		expVal := math.Exp(flareK * t)
		r := startR + (bellR-startR)*(expVal-1.0)/expDenom
		drds := ((bellR - startR) * flareK * expVal / expDenom) / length
		nl := math.Hypot(1.0, drds)
		outerRings[i] = bellRing{s: s, r: r, ns: -drds / nl, nr: 1.0 / nl}
	}

	// Rolled rim bead (4 steps wrapping 180 degrees around the outer lip).
	rimRings := make([]bellRing, 4)
	for k := 1; k <= 4; k++ {
		ang := math.Pi * float64(k) / 4.0
		// At ang=0: (length, bellR); at ang=pi/2: (length+rimThick, bellR-rimThick); at ang=pi: (length, bellR-2*rimThick).
		s := length + math.Sin(ang)*rimThick
		r := bellR - rimThick + math.Cos(ang)*rimThick
		if r < startR*0.6 {
			r = startR * 0.6
		}
		rimRings[k-1] = bellRing{s: s, r: r, ns: math.Sin(ang), nr: math.Cos(ang)}
	}

	// Interior throat sweeping back inside the bell.
	innerCount := 8
	innerRings := make([]bellRing, innerCount)
	innerLipR := math.Max(startR*0.7, bellR-2.0*rimThick)
	for i := 0; i < innerCount; i++ {
		t := float64(i+1) / float64(innerCount)
		// Reverse parameter from tip toward throat.
		uFrac := 1.0 - t*0.78
		s := uFrac * length
		expVal := math.Exp(flareK * uFrac)
		r := startR*0.78 + (innerLipR-startR*0.78)*(expVal-1.0)/expDenom
		drds := ((innerLipR - startR*0.78) * flareK * expVal / expDenom) / length
		nl := math.Hypot(1.0, drds)
		innerRings[i] = bellRing{s: s, r: r, ns: drds / nl, nr: -1.0 / nl}
	}

	all := make([]bellRing, 0, len(outerRings)+len(rimRings)+len(innerRings))
	all = append(all, outerRings...)
	all = append(all, rimRings...)
	all = append(all, innerRings...)

	ringIndices := make([][]uint32, len(all))
	for i, br := range all {
		vf := float64(i) / float64(len(all)-1)
		center := mtrmAdd(origin, mtrmScale(dir, br.s))
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrmAdd(mtrmScale(u, ca), mtrmScale(v, sa))
			pos := mtrmAdd(center, mtrmScale(radial, br.r))
			nrm := mtrmNorm(mtrmAdd(mtrmScale(dir, br.ns), mtrmScale(radial, br.nr)))
			row[j] = sub.AddVertex(pos.x, pos.y, pos.z, nrm.x, nrm.y, nrm.z, float64(j)/float64(segs), vf)
		}
		ringIndices[i] = row
	}

	for i := 0; i < len(all)-1; i++ {
		r0 := ringIndices[i]
		r1 := ringIndices[i+1]
		for j := 0; j < segs; j++ {
			sub.AddTri(r0[j], r0[j+1], r1[j+1])
			sub.AddTri(r0[j], r1[j+1], r1[j])
		}
	}

	// Cap the deep interior throat facing +dir.
	deep := all[len(all)-1]
	deepCenter := mtrmAdd(origin, mtrmScale(dir, deep.s))
	cIdx := sub.AddVertex(deepCenter.x, deepCenter.y, deepCenter.z, dir.x, dir.y, dir.z, 0.5, 0.5)
	capRow := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		ang := 2 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrmAdd(mtrmScale(u, ca), mtrmScale(v, sa))
		p := mtrmAdd(deepCenter, mtrmScale(radial, deep.r))
		capRow[j] = sub.AddVertex(p.x, p.y, p.z, dir.x, dir.y, dir.z, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for j := 0; j < segs; j++ {
		sub.AddTri(cIdx, capRow[j], capRow[j+1])
	}
}

// mtrmAddHeraldBanner builds a gently waving crimson cloth banner with gold border trim, central diamond emblem,
// suspension rod/rings, and bottom gold fringe tassels beneath a herald trumpet barrel.
func mtrmAddHeraldBanner(b *mtrmBuckets, rng *mtrmRNG, x0, x1, topY, dropH, boreR float64, segs int) {
	width := x1 - x0
	halfThick := 0.0022 * width
	cols := 14
	rows := 10
	wavePhase := rng.Float64() * 2 * math.Pi
	waveAmp := 0.045 * width

	// Suspension rings around the barrel and horizontal brass crossbar.
	ringPositions := []float64{x0 + 0.12*width, x0 + 0.50*width, x1 - 0.12*width}
	for _, rx := range ringPositions {
		mtrmAddTorus(b.silver, mtrmVec3{rx, 0, 0}, mtrmVec3{1, 0, 0}, boreR*1.65, boreR*0.26, 12, 8)
		mtrmAddCylinder(b.brass, mtrmVec3{rx, -boreR * 1.5, 0}, mtrmVec3{rx, topY, 0}, boreR*0.24, boreR*0.24, 8, true, true)
	}
	mtrmAddCylinder(b.brass, mtrmVec3{x0 - 0.05*width, topY, 0}, mtrmVec3{x1 + 0.05*width, topY, 0}, boreR*0.48, boreR*0.48, segs, true, true)
	mtrmAddSphere(b.brass, mtrmVec3{x0 - 0.055*width, topY, 0}, boreR*0.78, 10, 6)
	mtrmAddSphere(b.brass, mtrmVec3{x1 + 0.055*width, topY, 0}, boreR*0.78, 10, 6)

	// Evaluate banner surface point (u in [0,1] across X, v in [0,1] downward).
	// Swallowtail / pointed heraldic hem along the bottom.
	clothPt := func(u, v float64) mtrmVec3 {
		x := x0 + u*width
		// Center point hangs slightly lower for a classic medieval heraldic pennant profile.
		hemFactor := 1.0 + 0.16*(1.0-math.Abs(2.0*u-1.0))
		y := topY - v*dropH*hemFactor
		z := waveAmp * math.Pow(v, 1.35) * math.Sin(u*math.Pi*2.0+wavePhase)
		return mtrmVec3{x, y, z}
	}

	// Front (+Z) and back (-Z) cloth faces for solid double-sided geometry.
	front := make([][]uint32, rows+1)
	back := make([][]uint32, rows+1)
	for r := 0; r <= rows; r++ {
		vf := float64(r) / float64(rows)
		front[r] = make([]uint32, cols+1)
		back[r] = make([]uint32, cols+1)
		for c := 0; c <= cols; c++ {
			uf := float64(c) / float64(cols)
			p := clothPt(uf, vf)
			pu := clothPt(math.Min(1, uf+0.01), vf)
			pv := clothPt(uf, math.Min(1, vf+0.01))
			du := mtrmSub(pu, p)
			dv := mtrmSub(pv, p)
			// du is +X, dv is -Y -> du × dv points toward -Z, so dv × du points toward +Z.
			nFront := mtrmNorm(mtrmCross(dv, du))
			nBack := mtrmScale(nFront, -1)
			pf := mtrmAdd(p, mtrmScale(nFront, halfThick))
			pb := mtrmAdd(p, mtrmScale(nBack, halfThick))
			front[r][c] = b.banner.AddVertex(pf.x, pf.y, pf.z, nFront.x, nFront.y, nFront.z, uf, vf)
			back[r][c] = b.banner.AddVertex(pb.x, pb.y, pb.z, nBack.x, nBack.y, nBack.z, uf, vf)
		}
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			// Front face (+Z).
			b.banner.AddTri(front[r][c], front[r+1][c], front[r+1][c+1])
			b.banner.AddTri(front[r][c], front[r+1][c+1], front[r][c+1])
			// Back face (-Z).
			b.banner.AddTri(back[r][c], back[r+1][c+1], back[r+1][c])
			b.banner.AddTri(back[r][c], back[r][c+1], back[r+1][c+1])
		}
	}

	// Gold embroidered border piping along left, right, and bottom edges.
	borderR := halfThick * 2.2
	leftPts := make([]mtrmVec3, rows+1)
	rightPts := make([]mtrmVec3, rows+1)
	edgeRad := make([]float64, rows+1)
	for r := 0; r <= rows; r++ {
		vf := float64(r) / float64(rows)
		leftPts[r] = clothPt(0, vf)
		rightPts[r] = clothPt(1, vf)
		edgeRad[r] = borderR
	}
	mtrmAddTube(b.brass, leftPts, edgeRad, 8, true, true, false)
	mtrmAddTube(b.brass, rightPts, edgeRad, 8, true, true, false)

	botPts := make([]mtrmVec3, cols+1)
	botRad := make([]float64, cols+1)
	for c := 0; c <= cols; c++ {
		uf := float64(c) / float64(cols)
		botPts[c] = clothPt(uf, 1.0)
		botRad[c] = borderR * 1.15
	}
	mtrmAddTube(b.brass, botPts, botRad, 8, true, true, false)

	// Central embroidered gold diamond emblem on both sides of the banner.
	emblemC := clothPt(0.5, 0.45)
	emblemW := 0.18 * width
	emblemH := 0.20 * dropH
	for _, zSign := range []float64{-1, 1} {
		zOff := zSign * (halfThick + borderR*0.65)
		dPts := []mtrmVec3{
			{emblemC.x, emblemC.y + emblemH, emblemC.z + zOff},
			{emblemC.x + emblemW, emblemC.y, emblemC.z + zOff},
			{emblemC.x, emblemC.y - emblemH, emblemC.z + zOff},
			{emblemC.x - emblemW, emblemC.y, emblemC.z + zOff},
			{emblemC.x, emblemC.y + emblemH, emblemC.z + zOff},
		}
		dRad := []float64{borderR * 0.9, borderR * 0.9, borderR * 0.9, borderR * 0.9, borderR * 0.9}
		mtrmAddTube(b.brass, dPts, dRad, 8, true, true, false)
	}

	// Bottom gold fringe tassels along the hem.
	fringeCount := 11
	fringeLen := 0.14 * dropH
	for i := 0; i < fringeCount; i++ {
		uf := float64(i) / float64(fringeCount-1)
		top := clothPt(uf, 1.0)
		bot := mtrmVec3{top.x, top.y - fringeLen, top.z}
		mtrmAddCylinder(b.brass, top, bot, borderR*0.75, borderR*0.35, 8, true, true)
	}
}

// mtrmAddBraidedBugleCord wraps a braided crimson cord around the bugle tubing with two hanging tassels.
func mtrmAddBraidedBugleCord(cordSub, brassSub *mtrmSubmesh, x0, x1, lowY, highY, boreR, phase float64, segs int) {
	cordR := boreR * 0.34
	turns := 7.0
	steps := 84
	centerY := (lowY + highY) * 0.5
	radY := (highY-lowY)*0.5 + boreR*1.35
	radZ := boreR * 2.1

	// Two intertwined helical strands wrapping around the bugle coil.
	for strand := 0; strand < 2; strand++ {
		strandPhase := phase + float64(strand)*math.Pi
		pts := make([]mtrmVec3, steps+1)
		rads := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			ang := t*turns*2*math.Pi + strandPhase
			x := x0 + t*(x1-x0)
			y := centerY + math.Sin(ang)*radY
			z := math.Cos(ang) * radZ
			pts[i] = mtrmVec3{x, y, z}
			rads[i] = cordR
		}
		mtrmAddTube(cordSub, pts, rads, 8, true, true, false)
	}

	// Hanging draped cord loop beneath the bugle.
	drapeSteps := 16
	drapePts := make([]mtrmVec3, drapeSteps+1)
	drapeRad := make([]float64, drapeSteps+1)
	for i := 0; i <= drapeSteps; i++ {
		t := float64(i) / float64(drapeSteps)
		x := x0 + t*(x1-x0)
		sag := math.Sin(t*math.Pi) * (highY - lowY) * 0.85
		drapePts[i] = mtrmVec3{x, lowY - boreR*1.2 - sag, 0}
		drapeRad[i] = cordR * 1.15
	}
	mtrmAddTube(cordSub, drapePts, drapeRad, 8, true, true, false)

	// Twin hanging tassels suspended from the front and rear cord knots.
	tasselXs := []float64{x0 + 0.22*(x1-x0), x1 - 0.22*(x1-x0)}
	tasselDrop := (highY - lowY) * 0.65
	for i, tx := range tasselXs {
		top := mtrmVec3{tx, lowY - boreR*1.3 - 0.45*tasselDrop, 0}
		knotY := top.y - 0.35*tasselDrop - float64(i)*0.12*tasselDrop
		knot := mtrmVec3{tx, knotY, 0}
		mtrmAddCylinder(cordSub, top, knot, cordR*0.85, cordR*0.85, 8, true, true)
		// Decorative braided knot & brass collar.
		mtrmAddSphere(cordSub, knot, cordR*2.1, 10, 6)
		mtrmAddCylinder(brassSub, mtrmVec3{tx, knotY - cordR*1.8, 0}, mtrmVec3{tx, knotY - cordR*2.8, 0}, cordR*1.8, cordR*1.8, 10, true, true)
		// Flared conical tassel skirt.
		mtrmAddCylinder(cordSub, mtrmVec3{tx, knotY - cordR*2.6, 0}, mtrmVec3{tx, knotY - cordR*9.0, 0}, cordR*1.5, cordR*2.9, segs, true, true)
	}
}

// mtrmAddTube sweeps a circular cross-section along pts with per-point radii using parallel transport frames.
func mtrmAddTube(sub *mtrmSubmesh, pts []mtrmVec3, radii []float64, segs int, capStart, capEnd, closedLoop bool) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}

	tangents := make([]mtrmVec3, n)
	arcLen := make([]float64, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			arcLen[i] = arcLen[i-1] + mtrmLen(mtrmSub(pts[i], pts[i-1]))
		}
		var d mtrmVec3
		switch {
		case i == 0:
			if closedLoop {
				d = mtrmSub(pts[1], pts[n-2])
			} else {
				d = mtrmSub(pts[1], pts[0])
			}
		case i == n-1:
			if closedLoop {
				d = mtrmSub(pts[1], pts[n-2])
			} else {
				d = mtrmSub(pts[n-1], pts[n-2])
			}
		default:
			d = mtrmSub(pts[i+1], pts[i-1])
		}
		if mtrmLen(d) < 1e-12 {
			d = mtrmVec3{1, 0, 0}
		}
		tangents[i] = mtrmNorm(d)
	}
	totalArc := arcLen[n-1]
	if totalArc < 1e-12 {
		totalArc = 1.0
	}

	// Parallel transport frame (Bishop frame) to avoid twist or gimbal flip.
	us := make([]mtrmVec3, n)
	vs := make([]mtrmVec3, n)
	us[0], vs[0] = mtrmPerpFrame(tangents[0])
	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		dot := mtrmDot(tPrev, tCur)
		if dot > 0.999999 {
			us[i] = us[i-1]
			vs[i] = vs[i-1]
		} else if dot < -0.999999 {
			us[i] = mtrmScale(us[i-1], -1)
			vs[i] = vs[i-1]
		} else {
			rotAxis := mtrmNorm(mtrmCross(tPrev, tCur))
			angle := math.Acos(mtrmClamp(dot, -1, 1))
			us[i] = mtrmNorm(mtrmRotateAroundAxis(us[i-1], rotAxis, angle))
			vs[i] = mtrmNorm(mtrmCross(tCur, us[i]))
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		vf := arcLen[i] / totalArc
		// Estimate dr/ds for analytical smooth normal on tapered tubes.
		drds := 0.0
		if i == 0 {
			ds := arcLen[1] - arcLen[0]
			if ds > 1e-9 {
				drds = (radii[1] - radii[0]) / ds
			}
		} else if i == n-1 {
			ds := arcLen[n-1] - arcLen[n-2]
			if ds > 1e-9 {
				drds = (radii[n-1] - radii[n-2]) / ds
			}
		} else {
			ds := arcLen[i+1] - arcLen[i-1]
			if ds > 1e-9 {
				drds = (radii[i+1] - radii[i-1]) / ds
			}
		}

		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrmAdd(mtrmScale(us[i], ca), mtrmScale(vs[i], sa))
			pos := mtrmAdd(pts[i], mtrmScale(radial, radii[i]))
			nrm := mtrmNorm(mtrmSub(radial, mtrmScale(tangents[i], drds)))
			row[j] = sub.AddVertex(pos.x, pos.y, pos.z, nrm.x, nrm.y, nrm.z, float64(j)/float64(segs), vf)
		}
		rings[i] = row
	}

	for i := 0; i < n-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for j := 0; j < segs; j++ {
			sub.AddTri(r0[j], r0[j+1], r1[j+1])
			sub.AddTri(r0[j], r1[j+1], r1[j])
		}
	}

	if capStart && radii[0] > 1e-9 {
		nrm := mtrmScale(tangents[0], -1)
		cIdx := sub.AddVertex(pts[0].x, pts[0].y, pts[0].z, nrm.x, nrm.y, nrm.z, 0.5, 0.5)
		capRow := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrmAdd(mtrmScale(us[0], ca), mtrmScale(vs[0], sa))
			p := mtrmAdd(pts[0], mtrmScale(radial, radii[0]))
			capRow[j] = sub.AddVertex(p.x, p.y, p.z, nrm.x, nrm.y, nrm.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sub.AddTri(cIdx, capRow[j+1], capRow[j])
		}
	}

	if capEnd && radii[n-1] > 1e-9 {
		nrm := tangents[n-1]
		cIdx := sub.AddVertex(pts[n-1].x, pts[n-1].y, pts[n-1].z, nrm.x, nrm.y, nrm.z, 0.5, 0.5)
		capRow := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mtrmAdd(mtrmScale(us[n-1], ca), mtrmScale(vs[n-1], sa))
			p := mtrmAdd(pts[n-1], mtrmScale(radial, radii[n-1]))
			capRow[j] = sub.AddVertex(p.x, p.y, p.z, nrm.x, nrm.y, nrm.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sub.AddTri(cIdx, capRow[j], capRow[j+1])
		}
	}
}

func mtrmAddCylinder(sub *mtrmSubmesh, p0, p1 mtrmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	mtrmAddTube(sub, []mtrmVec3{p0, p1}, []float64{r0, r1}, segs, cap0, cap1, false)
}

func mtrmAddTorus(sub *mtrmSubmesh, center, axis mtrmVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	dir := mtrmNorm(axis)
	u, v := mtrmPerpFrame(dir)

	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		phi := 2 * math.Pi * float64(i) / float64(majorSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mtrmAdd(mtrmScale(u, cp), mtrmScale(v, sp))
		ringCenter := mtrmAdd(center, mtrmScale(radDir, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(minorSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			nrm := mtrmNorm(mtrmAdd(mtrmScale(radDir, ct), mtrmScale(dir, st)))
			pos := mtrmAdd(ringCenter, mtrmScale(nrm, minorR))
			row[j] = sub.AddVertex(pos.x, pos.y, pos.z, nrm.x, nrm.y, nrm.z, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
		rings[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.AddTri(rings[i][j], rings[i+1][j], rings[i+1][j+1])
			sub.AddTri(rings[i][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

func mtrmAddSphere(sub *mtrmSubmesh, center mtrmVec3, radius float64, lonSegs, latSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	rings := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		vf := float64(i) / float64(latSegs)
		phi := math.Pi * vf // 0 at +Y pole, pi at -Y pole
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			uf := float64(j) / float64(lonSegs)
			theta := 2 * math.Pi * uf
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			row[j] = sub.AddVertex(center.x+radius*nx, center.y+radius*ny, center.z+radius*nz, nx, ny, nz, uf, vf)
		}
		rings[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			sub.AddTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			sub.AddTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

// mtrmSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mtrmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtrmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrmSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mtrmVec3 struct {
	x, y, z float64
}

func mtrmAdd(a, b mtrmVec3) mtrmVec3 { return mtrmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mtrmSub(a, b mtrmVec3) mtrmVec3 { return mtrmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mtrmScale(a mtrmVec3, s float64) mtrmVec3 { return mtrmVec3{a.x * s, a.y * s, a.z * s} }

func mtrmDot(a, b mtrmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mtrmCross(a, b mtrmVec3) mtrmVec3 {
	return mtrmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtrmLen(a mtrmVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mtrmNorm(a mtrmVec3) mtrmVec3 {
	l := mtrmLen(a)
	if l <= 1e-12 {
		return mtrmVec3{0, 1, 0}
	}
	return mtrmVec3{a.x / l, a.y / l, a.z / l}
}

func mtrmPerpFrame(t mtrmVec3) (mtrmVec3, mtrmVec3) {
	ref := mtrmVec3{0, 1, 0}
	if math.Abs(mtrmDot(t, ref)) > 0.92 {
		ref = mtrmVec3{0, 0, 1}
	}
	u := mtrmNorm(mtrmCross(ref, t))
	v := mtrmNorm(mtrmCross(t, u))
	return u, v
}

func mtrmRotateAroundAxis(v, axis mtrmVec3, angle float64) mtrmVec3 {
	ca, sa := math.Cos(angle), math.Sin(angle)
	term1 := mtrmScale(v, ca)
	term2 := mtrmScale(mtrmCross(axis, v), sa)
	term3 := mtrmScale(axis, mtrmDot(axis, v)*(1-ca))
	return mtrmAdd(mtrmAdd(term1, term2), term3)
}

func mtrmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mtrmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type mtrmRNG struct {
	state uint64
}

func mtrmNewRNG(seed int64) *mtrmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrmRNG{state: s}
}

func (r *mtrmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtrmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrmCleanZero(v[0]), mtrmCleanZero(v[1]), mtrmCleanZero(v[2])}
}

func mtrmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrmParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mtrmSRGBToLinear(float64(r) / 255.0),
		mtrmSRGBToLinear(float64(g) / 255.0),
		mtrmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtrmSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrumpet-*.tmp")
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
