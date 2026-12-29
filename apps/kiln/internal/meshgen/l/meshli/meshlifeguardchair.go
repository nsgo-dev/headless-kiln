package meshli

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshlifeguardchairCommand = &clikit.Command{
	Name:    "meshlifeguardchair",
	Summary: "Generate procedural beachfront timber lifeguard chair, poolside stainless stand, and baywatch observation tower GLBs",
	Define:  mlfgcDefine,
}

const (
	mlfgcDefaultStyle    = "beach"
	mlfgcDefaultUmbrella = true
	mlfgcDefaultGear     = true
	mlfgcDefaultSeed     = int64(1)
)

type mlfgcOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Umbrella bool
	Gear     bool
	Seed     int64
}

type mlfgcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Umbrella  bool       `json:"umbrella"`
	Gear      bool       `json:"gear"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlfgcResult struct {
	clikit.Result
	mlfgcReport
}

func mlfgcStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "pool":
		return 0.85, 1.25, 1.85
	case "tower":
		return 2.10, 2.00, 2.45
	default: // "beach"
		return 1.10, 1.35, 2.05
	}
}

func mlfgcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		umbrella bool
		gear     bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlfgcDefaultStyle, "lifeguard chair `style`: beach, pool, or tower")
	fs.Float64Var(&width, "width", 0, "overall chair or deck `width` in meters (> 0; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (> 0; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "reference chair or tower `height` in meters (> 0; 0 uses style default)")
	fs.BoolVar(&umbrella, "umbrella", mlfgcDefaultUmbrella, "include sun umbrella or shade canopy")
	fs.BoolVar(&gear, "gear", mlfgcDefaultGear, "include hanging life-ring and rescue buoy or paddleboard")
	fs.Int64Var(&seed, "seed", mlfgcDefaultSeed, "deterministic PRNG `seed` for gear angle and flag wave variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lifeguardchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lifeguardchair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "beach", "pool", "tower":
		default:
			return clikit.Usagef("-style must be beach, pool, or tower, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		defW, defD, defH := mlfgcStyleDefaults(style)
		if visited["width"] {
			if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
				return clikit.Usagef("-width must be finite and > 0, got %v", width)
			}
		} else {
			width = defW
		}
		if visited["depth"] {
			if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
				return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
			}
		} else {
			depth = defD
		}
		if visited["height"] {
			if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
				return clikit.Usagef("-height must be finite and > 0, got %v", height)
			}
		} else {
			height = defH
		}

		opts := mlfgcOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Umbrella: umbrella,
			Gear:     gear,
			Seed:     seed,
		}

		rep, err := mlfgcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlfgcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlifeguardchair"},
			mlfgcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, umbrella=%t, gear=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Umbrella, rep.Gear, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mlfgcRNG struct {
	state uint64
}

func mlfgcNewRNG(seed int64) *mlfgcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mlfgcRNG{state: s}
}

func (r *mlfgcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlfgcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mlfgcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mlfgcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mlfgcParts struct {
	timberWhite  *mlfgcSubmesh
	cedar        *mlfgcSubmesh
	steel        *mlfgcSubmesh
	canopyRed    *mlfgcSubmesh
	canopyWhite  *mlfgcSubmesh
	rescueRed    *mlfgcSubmesh
	rescueYellow *mlfgcSubmesh
	rope         *mlfgcSubmesh
	rubber       *mlfgcSubmesh
}

type mlfgcMaterialSet struct {
	timberWhite  scenemodel.Material
	cedar        scenemodel.Material
	steel        scenemodel.Material
	canopyRed    scenemodel.Material
	canopyWhite  scenemodel.Material
	rescueRed    scenemodel.Material
	rescueYellow scenemodel.Material
	rope         scenemodel.Material
	rubber       scenemodel.Material
}

func mlfgcNormalizeOptions(opts mlfgcOptions) (mlfgcOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mlfgcDefaultStyle
	}
	switch style {
	case "beach", "pool", "tower":
	default:
		return mlfgcOptions{}, fmt.Errorf("gen mesh lifeguardchair: unknown style %q", opts.Style)
	}

	defW, defD, defH := mlfgcStyleDefaults(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return mlfgcOptions{}, fmt.Errorf("gen mesh lifeguardchair: width must be finite and > 0, got %v", opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return mlfgcOptions{}, fmt.Errorf("gen mesh lifeguardchair: depth must be finite and > 0, got %v", opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return mlfgcOptions{}, fmt.Errorf("gen mesh lifeguardchair: height must be finite and > 0, got %v", opts.Height)
	}

	return mlfgcOptions{
		Style:    style,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Umbrella: opts.Umbrella,
		Gear:     opts.Gear,
		Seed:     opts.Seed,
	}, nil
}

func mlfgcBuildMaterials(style string) mlfgcMaterialSet {
	timberColor := math3d.Vec4{X: 0.89, Y: 0.88, Z: 0.83, W: 1.0}
	timberRough := float32(0.58)
	if style == "pool" {
		// Molded white marine polymer for poolside bucket seat.
		timberColor = math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.94, W: 1.0}
		timberRough = 0.28
	}

	return mlfgcMaterialSet{
		timberWhite: scenemodel.Material{
			Name:      "lifeguard_timber_white",
			BaseColor: timberColor,
			Roughness: timberRough,
			Metallic:  0.0,
		},
		cedar: scenemodel.Material{
			Name:      "lifeguard_cedar_wood",
			BaseColor: math3d.Vec4{X: 0.50, Y: 0.34, Z: 0.20, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.0,
		},
		steel: scenemodel.Material{
			Name:      "lifeguard_stainless_steel",
			BaseColor: math3d.Vec4{X: 0.83, Y: 0.86, Z: 0.89, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.92,
		},
		canopyRed: scenemodel.Material{
			Name:        "lifeguard_canopy_red",
			BaseColor:   math3d.Vec4{X: 0.78, Y: 0.09, Z: 0.09, W: 1.0},
			Roughness:   0.80,
			Metallic:    0.0,
			DoubleSided: true,
		},
		canopyWhite: scenemodel.Material{
			Name:        "lifeguard_canopy_white",
			BaseColor:   math3d.Vec4{X: 0.94, Y: 0.93, Z: 0.89, W: 1.0},
			Roughness:   0.80,
			Metallic:    0.0,
			DoubleSided: true,
		},
		rescueRed: scenemodel.Material{
			Name:               "lifeguard_rescue_red",
			BaseColor:          math3d.Vec4{X: 0.84, Y: 0.07, Z: 0.06, W: 1.0},
			Roughness:          0.26,
			Metallic:           0.0,
			Clearcoat:          0.55,
			ClearcoatRoughness: 0.14,
		},
		rescueYellow: scenemodel.Material{
			Name:               "lifeguard_rescue_yellow",
			DoubleSided:        true,
			BaseColor:          math3d.Vec4{X: 0.93, Y: 0.75, Z: 0.07, W: 1.0},
			Roughness:          0.32,
			Metallic:           0.0,
			Clearcoat:          0.35,
			ClearcoatRoughness: 0.18,
		},
		rope: scenemodel.Material{
			Name:      "lifeguard_rope_white",
			BaseColor: math3d.Vec4{X: 0.89, Y: 0.88, Z: 0.82, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
		},
		rubber: scenemodel.Material{
			Name:      "lifeguard_rubber_grip",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.04,
		},
	}
}

func mlfgcBuild(opts mlfgcOptions) (*scenemodel.Built, mlfgcReport, error) {
	cfg, err := mlfgcNormalizeOptions(opts)
	if err != nil {
		return nil, mlfgcReport{}, err
	}

	rng := mlfgcNewRNG(cfg.Seed)
	mp := &mlfgcParts{
		timberWhite:  &mlfgcSubmesh{},
		cedar:        &mlfgcSubmesh{},
		steel:        &mlfgcSubmesh{},
		canopyRed:    &mlfgcSubmesh{},
		canopyWhite:  &mlfgcSubmesh{},
		rescueRed:    &mlfgcSubmesh{},
		rescueYellow: &mlfgcSubmesh{},
		rope:         &mlfgcSubmesh{},
		rubber:       &mlfgcSubmesh{},
	}

	switch cfg.Style {
	case "beach":
		mlfgcBuildBeach(cfg, rng, mp)
	case "pool":
		mlfgcBuildPool(cfg, rng, mp)
	case "tower":
		mlfgcBuildTower(cfg, rng, mp)
	}

	allSubs := []*mlfgcSubmesh{
		mp.timberWhite, mp.cedar, mp.steel, mp.canopyRed, mp.canopyWhite,
		mp.rescueRed, mp.rescueYellow, mp.rope, mp.rubber,
	}

	// Ground cleanly so the lowest vertex sits at Y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mlfgcBuildMaterials(cfg.Style)
	type mlfgcSubEntry struct {
		sub *mlfgcSubmesh
		mat scenemodel.Material
	}
	entries := []mlfgcSubEntry{
		{mp.timberWhite, mats.timberWhite},
		{mp.cedar, mats.cedar},
		{mp.steel, mats.steel},
		{mp.canopyRed, mats.canopyRed},
		{mp.canopyWhite, mats.canopyWhite},
		{mp.rescueRed, mats.rescueRed},
		{mp.rescueYellow, mats.rescueYellow},
		{mp.rope, mats.rope},
		{mp.rubber, mats.rubber},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lifeguardchair")
	if err := root.AddChild(node); err != nil {
		return nil, mlfgcReport{}, fmt.Errorf("gen mesh lifeguardchair: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lifeguardchair": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lifeguardchair",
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

	rep := mlfgcReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Umbrella:  cfg.Umbrella,
		Gear:      cfg.Gear,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mlfgcCleanVec3(bMin),
		BoundsMax: mlfgcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlfgcWriteGLB(outPath string, opts mlfgcOptions) (mlfgcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlfgcReport{}, errors.New("gen mesh lifeguardchair: output path is required")
	}
	built, rep, err := mlfgcBuild(opts)
	if err != nil {
		return mlfgcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlfgcReport{}, fmt.Errorf("gen mesh lifeguardchair: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlfgcReport{}, fmt.Errorf("gen mesh lifeguardchair: mkdir: %w", err)
	}
	if err := mlfgcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlfgcReport{}, fmt.Errorf("gen mesh lifeguardchair: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlfgcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlifeguardchair-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func mlfgcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Style 1: Beachfront Elevated Timber Lifeguard Chair
// ---------------------------------------------------------------------------

func mlfgcBuildBeach(cfg mlfgcOptions, rng *mlfgcRNG, mp *mlfgcParts) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height

	// Key elevations.
	skidH := 0.045
	seatY := h * 0.72
	armY := seatY + h*0.115
	backTopY := h
	footY := seatY - h*0.23

	// Footprint & seat widths (tapered inward toward top).
	baseHalfW := w * 0.48
	seatHalfW := w * 0.34
	frontBaseZ := d * 0.48
	rearBaseZ := -d * 0.48
	seatFrontZ := d * 0.16
	seatRearZ := -d * 0.24

	legThick := math.Max(0.055, w*0.055)
	braceThick := legThick * 0.72

	// Sand skids (cedar runners resting on ground) + rubber wear pads.
	for _, side := range []float64{-1, 1} {
		x := side * baseHalfW
		mlfgcAddBox(mp.cedar, x, skidH*0.5+0.012, 0, legThick*1.35, skidH, d*1.04)
		mlfgcAddBox(mp.rubber, x, 0.006, frontBaseZ*0.85, legThick*1.4, 0.012, 0.14)
		mlfgcAddBox(mp.rubber, x, 0.006, rearBaseZ*0.85, legThick*1.4, 0.012, 0.14)
	}

	// Four splayed A-frame legs (painted white timber).
	for _, side := range []float64{-1, 1} {
		// Front leg: rises from front skid to seat front, then continues to armrest.
		pFrontBot := mlfgcV3(side*baseHalfW, skidH+0.01, frontBaseZ)
		pFrontSeat := mlfgcV3(side*seatHalfW, seatY, seatFrontZ)
		mlfgcAddBeam(mp.timberWhite, pFrontBot, pFrontSeat, legThick, legThick*1.1)

		// Rear leg: rises from rear skid through seat rear up to backrest top.
		pRearBot := mlfgcV3(side*baseHalfW, skidH+0.01, rearBaseZ)
		pRearSeat := mlfgcV3(side*seatHalfW, seatY, seatRearZ)
		mlfgcAddBeam(mp.timberWhite, pRearBot, pRearSeat, legThick, legThick*1.1)

		// Backrest stile continuing above seat with slight recline.
		pBackTop := mlfgcV3(side*seatHalfW, backTopY, seatRearZ-d*0.07)
		mlfgcAddBeam(mp.timberWhite, pRearSeat, pBackTop, legThick*0.9, legThick*0.95)

		// Front armrest post.
		pArmFront := mlfgcV3(side*seatHalfW, armY, seatFrontZ)
		mlfgcAddBeam(mp.timberWhite, pFrontSeat, pArmFront, legThick*0.85, legThick*0.85)

		// Side horizontal cross-stretchers (lower, mid, seat-level).
		for _, frac := range []float64{0.26, 0.58, 0.96} {
			pf := mlfgcLerp3(pFrontBot, pFrontSeat, frac)
			pr := mlfgcLerp3(pRearBot, pRearSeat, frac)
			mlfgcAddBeam(mp.timberWhite, pf, pr, braceThick*0.75, braceThick*1.15)
		}

		// Side diagonal brace for shear rigidity.
		pfLow := mlfgcLerp3(pFrontBot, pFrontSeat, 0.26)
		prHigh := mlfgcLerp3(pRearBot, pRearSeat, 0.94)
		mlfgcAddBeam(mp.timberWhite, pfLow, prHigh, braceThick*0.65, braceThick*0.85)

		// Stainless carriage bolts at major joints.
		for _, pt := range []math3d.Vec3{pFrontSeat, pRearSeat, mlfgcLerp3(pFrontBot, pFrontSeat, 0.58), mlfgcLerp3(pRearBot, pRearSeat, 0.58)} {
			mlfgcAddCylinderX(mp.steel, float64(pt.X)+side*legThick*0.52, float64(pt.Y), float64(pt.Z), 0.011, 0.016, 10)
		}
	}

	// Rear X-bracing and horizontal tie-beams between left and right rear legs.
	pRL0 := mlfgcV3(-baseHalfW, skidH+0.01, rearBaseZ)
	pRR0 := mlfgcV3(baseHalfW, skidH+0.01, rearBaseZ)
	pRL1 := mlfgcV3(-seatHalfW, seatY, seatRearZ)
	pRR1 := mlfgcV3(seatHalfW, seatY, seatRearZ)
	mlfgcAddBeam(mp.timberWhite, mlfgcLerp3(pRL0, pRL1, 0.20), mlfgcLerp3(pRR0, pRR1, 0.20), braceThick*1.1, braceThick*0.75)
	mlfgcAddBeam(mp.timberWhite, mlfgcLerp3(pRL0, pRL1, 0.96), mlfgcLerp3(pRR0, pRR1, 0.96), braceThick*1.2, braceThick*0.8)
	mlfgcAddBeam(mp.timberWhite, mlfgcLerp3(pRL0, pRL1, 0.22), mlfgcLerp3(pRR0, pRR1, 0.92), braceThick*0.75, braceThick*0.65)
	mlfgcAddBeam(mp.timberWhite, mlfgcLerp3(pRR0, pRR1, 0.22), mlfgcLerp3(pRL0, pRL1, 0.92), braceThick*0.75, braceThick*0.65)

	// Front ladder rungs climbing between front legs up to footrest.
	pFL0 := mlfgcV3(-baseHalfW, skidH+0.01, frontBaseZ)
	pFR0 := mlfgcV3(baseHalfW, skidH+0.01, frontBaseZ)
	pFL1 := mlfgcV3(-seatHalfW, seatY, seatFrontZ)
	pFR1 := mlfgcV3(seatHalfW, seatY, seatFrontZ)

	numRungs := 4
	for i := 1; i <= numRungs; i++ {
		t := float64(i) / float64(numRungs+1) * 0.84
		lPt := mlfgcLerp3(pFL0, pFL1, t)
		rPt := mlfgcLerp3(pFR0, pFR1, t)
		rungW := float64(rPt.X - lPt.X)
		ry := float64(lPt.Y)
		rz := float64(lPt.Z) + legThick*0.35
		mlfgcAddBox(mp.cedar, 0, ry, rz, rungW+legThick*0.4, 0.032, 0.075)
		mlfgcAddBox(mp.rubber, 0, ry+0.018, rz, rungW*0.84, 0.006, 0.042)
	}

	// Cantilevered slatted cedar footrest.
	footFrac := (footY - (skidH + 0.01)) / (seatY - (skidH + 0.01))
	fL := mlfgcLerp3(pFL0, pFL1, footFrac)
	fR := mlfgcLerp3(pFR0, pFR1, footFrac)
	footW := float64(fR.X-fL.X) + legThick*1.6
	footZ := float64(fL.Z) + 0.14
	for _, side := range []float64{-1, 1} {
		bx := side * float64(fR.X)
		mlfgcAddBox(mp.timberWhite, bx, footY-0.025, float64(fL.Z)+0.11, 0.045, 0.05, 0.28)
	}
	for i := 0; i < 3; i++ {
		sz := footZ - 0.08 + float64(i)*0.075
		mlfgcAddBox(mp.cedar, 0, footY+0.012, sz, footW, 0.026, 0.062)
	}

	// Slatted seat deck (white timber slats with cedar front lip).
	seatD := seatFrontZ - seatRearZ
	seatFullW := seatHalfW*2 + legThick*0.8
	numSeatSlats := 6
	for i := 0; i < numSeatSlats; i++ {
		frac := (float64(i) + 0.5) / float64(numSeatSlats)
		sz := seatRearZ + frac*seatD
		sub := mp.timberWhite
		if i == numSeatSlats-1 {
			sub = mp.cedar
		}
		mlfgcAddBox(sub, 0, seatY+0.018, sz, seatFullW, 0.028, (seatD/float64(numSeatSlats))*0.82)
	}

	// Slatted inclined backrest.
	numBackSlats := 5
	for i := 0; i < numBackSlats; i++ {
		t := 0.18 + float64(i)/float64(numBackSlats-1)*0.76
		by := seatY + t*(backTopY-seatY)
		bz := seatRearZ - t*d*0.07 + 0.022
		mlfgcAddBox(mp.timberWhite, 0, by, bz, seatHalfW*2.05, 0.068, 0.024)
	}

	// Wide armrests + cupholder on right armrest.
	armLen := seatD + 0.18
	armCenterZ := (seatFrontZ+seatRearZ)*0.5 + 0.04
	for _, side := range []float64{-1, 1} {
		ax := side * (seatHalfW + 0.03)
		mlfgcAddBox(mp.timberWhite, ax, armY+0.016, armCenterZ, 0.125, 0.032, armLen)
		// Under-arm diagonal bracket.
		mlfgcAddBeam(mp.timberWhite,
			mlfgcV3(side*seatHalfW, seatY+0.02, seatFrontZ),
			mlfgcV3(ax, armY, seatFrontZ+0.08),
			0.032, 0.036)
	}
	// Recessed stainless cupholder on right armrest.
	cupX := seatHalfW + 0.03
	cupZ := seatFrontZ + 0.02
	mlfgcAddTorusY(mp.steel, cupX, armY+0.034, cupZ, 0.042, 0.007, 16, 8)
	mlfgcAddCylinderY(mp.steel, cupX, armY-0.015, cupZ, 0.039, 0.036, 0.075, 16)
	mlfgcAddCylinderY(mp.rubber, cupX, armY-0.052, cupZ, 0.038, 0.038, 0.008, 16)

	// Mounted striped sun umbrella.
	if cfg.Umbrella {
		poleX := -(seatHalfW + 0.055)
		poleZ := seatRearZ - 0.03
		poleBaseY := seatY - 0.12
		poleTopY := backTopY + h*0.48
		tiltX := rng.rangeF(-0.04, 0.04)
		tiltZ := rng.rangeF(0.02, 0.07)
		mlfgcAddUmbrellaSocket(mp, poleX, seatY+0.10, poleZ, 0.034, 0.24)
		mlfgcAddSunUmbrella(mp, poleX, poleBaseY, poleZ, poleTopY-poleBaseY, math.Max(0.85, w*0.86), tiltX, tiltZ)
	}

	// Rescue gear: hanging life-ring on right side + leaning torpedo buoy on front-left.
	if cfg.Gear {
		// Steel hook + life-ring on right side.
		ringX := seatHalfW + 0.11
		ringY := seatY - 0.28
		ringZ := seatRearZ + 0.10
		mlfgcAddCylinderX(mp.steel, ringX-0.05, ringY+0.26, ringZ, 0.010, 0.11, 10)
		mlfgcAddLifeRingX(mp, ringX+0.02, ringY, ringZ, 0.24, 0.058, rng.rangeF(-0.18, 0.18))

		// Torpedo rescue buoy leaning against front-left leg.
		buoyYaw := rng.rangeF(-0.15, 0.15)
		mlfgcAddTorpedoBuoy(mp, -baseHalfW-0.14, skidH+0.34, frontBaseZ-0.18, 0.66, 0.19, buoyYaw)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Poolside Brushed Stainless-Steel Tubular Lifeguard Stand
// ---------------------------------------------------------------------------

func mlfgcBuildPool(cfg mlfgcOptions, rng *mlfgcRNG, mp *mlfgcParts) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height

	tubeR := 0.024
	railR := 0.019
	footH := 0.026
	deckY := h * 0.68
	seatY := deckY + 0.36
	halfW := w * 0.44
	frontZ := d * 0.48
	rearZ := -d * 0.44
	deckFrontZ := d * 0.16
	deckRearZ := -d * 0.34

	// Four rubber deck-protector feet + stainless base flanges.
	for _, side := range []float64{-1, 1} {
		fx := side * halfW
		mlfgcAddCylinderY(mp.rubber, fx, footH*0.5, frontZ, 0.044, 0.048, footH, 16)
		mlfgcAddCylinderY(mp.steel, fx, footH+0.012, frontZ, 0.036, 0.038, 0.024, 16)
		mlfgcAddCylinderY(mp.rubber, fx, footH*0.5, rearZ, 0.044, 0.048, footH, 16)
		mlfgcAddCylinderY(mp.steel, fx, footH+0.012, rearZ, 0.036, 0.038, 0.024, 16)
	}

	// Main tubular stainless side frames (front ladder rails, rear legs, top platform rails).
	for _, side := range []float64{-1, 1} {
		fx := side * halfW
		pF0 := mlfgcV3(fx, footH+0.01, frontZ)
		pF1 := mlfgcV3(fx, deckY, deckFrontZ)
		pR0 := mlfgcV3(fx, footH+0.01, rearZ)
		pR1 := mlfgcV3(fx, deckY, deckRearZ)

		mlfgcAddTube(mp.steel, pF0, pF1, tubeR, 14)
		mlfgcAddTube(mp.steel, pR0, pR1, tubeR, 14)
		mlfgcAddTube(mp.steel, pF1, pR1, tubeR, 14)

		// Lower and mid side stabilizer bars.
		mlfgcAddTube(mp.steel, mlfgcLerp3(pF0, pF1, 0.14), mlfgcLerp3(pR0, pR1, 0.14), railR, 12)
		mlfgcAddTube(mp.steel, mlfgcLerp3(pF0, pF1, 0.54), mlfgcLerp3(pR0, pR1, 0.54), railR, 12)

		// Swept side safety handrails rising above the ladder and wrapping around the deck.
		hStart := mlfgcLerp3(pF0, pF1, 0.34)
		hStart.Y += 0.24
		hKnee := mlfgcV3(fx, deckY+0.42, deckFrontZ+0.04)
		hBack := mlfgcV3(fx, deckY+0.42, deckRearZ)
		mlfgcAddTube(mp.steel, mlfgcLerp3(pF0, pF1, 0.34), hStart, railR, 12)
		mlfgcAddTube(mp.steel, hStart, hKnee, railR, 12)
		mlfgcAddTube(mp.steel, hKnee, hBack, railR, 12)
		mlfgcAddTube(mp.steel, hBack, pR1, railR, 12)
		mlfgcAddSphere(mp.steel, float64(hKnee.X), float64(hKnee.Y), float64(hKnee.Z), railR, railR, railR, 8, 12)
		mlfgcAddSphere(mp.steel, float64(hBack.X), float64(hBack.Y), float64(hBack.Z), railR, railR, railR, 8, 12)
	}

	// Rear crossbars between left and right rear legs.
	for _, frac := range []float64{0.14, 0.54, 0.96} {
		y := footH + 0.01 + frac*(deckY-footH-0.01)
		z := rearZ + frac*(deckRearZ-rearZ)
		mlfgcAddTube(mp.steel, mlfgcV3(-halfW, y, z), mlfgcV3(halfW, y, z), railR, 12)
	}

	// Non-slip ladder treads with dark rubber pads and yellow safety edge strips.
	numSteps := 4
	for i := 1; i <= numSteps; i++ {
		t := float64(i) / float64(numSteps+1) * 0.92
		sy := footH + 0.01 + t*(deckY-footH-0.01)
		sz := frontZ + t*(deckFrontZ-frontZ)
		stepW := halfW*2 - tubeR*1.2
		mlfgcAddBox(mp.steel, 0, sy, sz, stepW, 0.026, 0.095)
		mlfgcAddBox(mp.rubber, 0, sy+0.016, sz-0.004, stepW*0.92, 0.008, 0.068)
		mlfgcAddBox(mp.rescueYellow, 0, sy+0.015, sz+0.042, stepW*0.94, 0.010, 0.012)
	}

	// Elevated stainless foot deck + non-slip mat.
	deckCenterZ := (deckFrontZ + deckRearZ) * 0.5
	deckD := deckFrontZ - deckRearZ
	mlfgcAddBox(mp.steel, 0, deckY+0.014, deckCenterZ, halfW*2+0.04, 0.030, deckD+0.04)
	mlfgcAddBox(mp.rubber, 0, deckY+0.032, deckCenterZ+0.04, halfW*1.82, 0.008, deckD*0.78)

	// Central stainless swivel pedestal & molded white ergonomic bucket seat.
	seatZ := deckRearZ + deckD*0.36
	mlfgcAddCylinderY(mp.steel, 0, deckY+0.18, seatZ, 0.036, 0.044, 0.34, 16)
	mlfgcAddCylinderY(mp.steel, 0, deckY+0.04, seatZ, 0.11, 0.12, 0.024, 16)

	seatW := math.Min(w*0.64, 0.52)
	seatD := 0.42
	// Seat pan + red cushion insert.
	mlfgcAddBox(mp.timberWhite, 0, seatY, seatZ, seatW, 0.045, seatD)
	mlfgcAddBox(mp.rescueRed, 0, seatY+0.026, seatZ+0.01, seatW*0.84, 0.016, seatD*0.80)
	// Contoured backrest shell + side bolsters.
	backH := h - seatY
	if backH < 0.34 {
		backH = 0.34
	}
	mlfgcAddBox(mp.timberWhite, 0, seatY+backH*0.5, seatZ-seatD*0.46, seatW*0.96, backH, 0.042)
	mlfgcAddBox(mp.rescueRed, 0, seatY+backH*0.48, seatZ-seatD*0.42, seatW*0.76, backH*0.68, 0.018)
	for _, side := range []float64{-1, 1} {
		mlfgcAddBox(mp.timberWhite, side*(seatW*0.49), seatY+0.11, seatZ-0.02, 0.038, 0.16, seatD*0.88)
	}

	// Side-mounted stainless umbrella socket (right) & rescue tube hook (left).
	sockX := halfW + 0.055
	sockZ := seatZ - 0.04
	mlfgcAddUmbrellaSocket(mp, sockX, deckY+0.26, sockZ, 0.032, 0.28)
	mlfgcAddTube(mp.steel, mlfgcV3(halfW, deckY+0.34, sockZ), mlfgcV3(sockX, deckY+0.34, sockZ), 0.014, 10)
	mlfgcAddTube(mp.steel, mlfgcV3(halfW, deckY+0.18, sockZ), mlfgcV3(sockX, deckY+0.18, sockZ), 0.014, 10)

	// Left rescue tube J-hook.
	hookX := -(halfW + 0.06)
	hookY := deckY + 0.32
	mlfgcAddTube(mp.steel, mlfgcV3(-halfW, hookY, seatZ), mlfgcV3(hookX, hookY, seatZ), 0.012, 10)
	mlfgcAddTube(mp.steel, mlfgcV3(hookX, hookY, seatZ), mlfgcV3(hookX, hookY+0.055, seatZ), 0.012, 10)

	// Sun umbrella in right socket.
	if cfg.Umbrella {
		poleBaseY := deckY + 0.12
		poleLen := h*0.62 + 0.55
		tiltX := rng.rangeF(-0.04, 0.04)
		tiltZ := rng.rangeF(0.01, 0.05)
		mlfgcAddSunUmbrella(mp, sockX, poleBaseY, sockZ, poleLen, math.Max(0.82, w*0.98), tiltX, tiltZ)
	}

	// Rescue gear: hanging foam rescue tube on left hook + rear-mounted life-ring.
	if cfg.Gear {
		// Vertical rescue tube hanging from left J-hook.
		tubeX := hookX - 0.02
		tubeTopY := hookY - 0.02
		tubeLen := 0.88
		mlfgcAddTube(mp.rope, mlfgcV3(hookX, hookY+0.02, seatZ), mlfgcV3(tubeX, tubeTopY-0.06, seatZ), 0.010, 8)
		mlfgcAddBox(mp.rescueRed, tubeX, tubeTopY-tubeLen*0.5-0.06, seatZ, 0.13, tubeLen, 0.085)
		mlfgcAddBox(mp.rope, tubeX, tubeTopY-tubeLen*0.32-0.06, seatZ, 0.138, 0.032, 0.092)
		mlfgcAddBox(mp.rope, tubeX, tubeTopY-tubeLen*0.68-0.06, seatZ, 0.138, 0.032, 0.092)

		// Rear life-ring hanging behind the seat.
		mlfgcAddLifeRingZ(mp, 0, deckY-0.22, deckRearZ-0.11, 0.23, 0.054, rng.rangeF(-0.15, 0.15))
	}
}

// ---------------------------------------------------------------------------
// Style 3: Compact Coastal Baywatch Wooden Observation Tower Chair
// ---------------------------------------------------------------------------

func mlfgcBuildTower(cfg mlfgcOptions, rng *mlfgcRNG, mp *mlfgcParts) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height

	deckY := h * 0.56
	railTopY := deckY + 0.84
	eaveY := deckY + math.Max(1.88, h*0.78)
	ridgeY := eaveY + 0.36

	halfW := w * 0.46
	halfD := d * 0.46
	postSize := 0.105

	// 4 heavy cedar corner stilts with dark rubber footing pads at y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * halfW
			pz := sz * halfD
			mlfgcAddBox(mp.rubber, px, 0.022, pz, postSize*1.45, 0.044, postSize*1.45)
			mlfgcAddBox(mp.cedar, px, deckY*0.5+0.02, pz, postSize, deckY, postSize)
			// Upper white-painted canopy/railing corner post.
			topY := railTopY
			if cfg.Umbrella {
				topY = eaveY
			}
			mlfgcAddBox(mp.timberWhite, px, (deckY+topY)*0.5, pz, postSize*0.86, topY-deckY, postSize*0.86)
		}
	}

	// Under-deck structural X-bracing on left, right, and front faces.
	braceT := 0.065
	for _, sx := range []float64{-1, 1} {
		px := sx * halfW
		mlfgcAddBeam(mp.cedar, mlfgcV3(px, 0.16, -halfD), mlfgcV3(px, deckY-0.08, halfD), braceT*0.7, braceT)
		mlfgcAddBeam(mp.cedar, mlfgcV3(px, 0.16, halfD), mlfgcV3(px, deckY-0.08, -halfD), braceT*0.7, braceT)
		mlfgcAddBox(mp.cedar, px, deckY-0.07, 0, postSize*0.9, 0.14, d*0.96)
	}
	// Front X-bracing.
	mlfgcAddBeam(mp.cedar, mlfgcV3(-halfW, 0.16, halfD), mlfgcV3(halfW, deckY-0.08, halfD), braceT, braceT*0.7)
	mlfgcAddBeam(mp.cedar, mlfgcV3(halfW, 0.16, halfD), mlfgcV3(-halfW, deckY-0.08, halfD), braceT, braceT*0.7)
	// Front and rear perimeter deck joists.
	mlfgcAddBox(mp.cedar, 0, deckY-0.07, halfD, w*0.96, 0.14, postSize*0.9)
	mlfgcAddBox(mp.cedar, 0, deckY-0.07, -halfD, w*0.96, 0.14, postSize*0.9)

	// Slatted cedar observation deck platform.
	numPlanks := 9
	plankD := (d * 0.98) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		pz := -halfD + (float64(i)+0.5)*plankD
		mlfgcAddBox(mp.cedar, 0, deckY+0.022, pz, w*1.02, 0.042, plankD*0.88)
	}

	// Perimeter safety railings (front, left, right; rear has central entry gap for ladder).
	midRailY := deckY + 0.44
	// Front railing + wide binoculars/radio ledge.
	mlfgcAddBox(mp.timberWhite, 0, railTopY, halfD, w*0.96, 0.055, 0.12)
	mlfgcAddBox(mp.timberWhite, 0, midRailY, halfD, w*0.92, 0.045, 0.055)
	for i := -3; i <= 3; i++ {
		bx := float64(i) * (w * 0.115)
		mlfgcAddBox(mp.timberWhite, bx, (deckY+railTopY)*0.5, halfD, 0.036, railTopY-deckY-0.04, 0.036)
	}
	// Side railings.
	for _, sx := range []float64{-1, 1} {
		px := sx * halfW
		mlfgcAddBox(mp.timberWhite, px, railTopY, 0, 0.075, 0.055, d*0.94)
		mlfgcAddBox(mp.timberWhite, px, midRailY, 0, 0.055, 0.045, d*0.92)
		for i := -2; i <= 2; i++ {
			bz := float64(i) * (d * 0.16)
			mlfgcAddBox(mp.timberWhite, px, (deckY+railTopY)*0.5, bz, 0.036, railTopY-deckY-0.04, 0.036)
		}
	}
	// Rear partial railings flanking ladder entry gap.
	gapHalfW := math.Min(0.32, w*0.18)
	sideSpan := halfW - gapHalfW
	if sideSpan > 0.12 {
		for _, sx := range []float64{-1, 1} {
			cx := sx * (gapHalfW + sideSpan*0.5)
			mlfgcAddBox(mp.timberWhite, cx, railTopY, -halfD, sideSpan, 0.055, 0.075)
			mlfgcAddBox(mp.timberWhite, cx, midRailY, -halfD, sideSpan, 0.045, 0.055)
			mlfgcAddBox(mp.timberWhite, sx*gapHalfW, (deckY+railTopY)*0.5, -halfD, 0.055, railTopY-deckY, 0.055)
		}
	}

	// Rear angled wooden ladder descending from rear entry gap to y = 0.
	ladHalfW := math.Max(0.20, gapHalfW*0.82)
	ladBotZ := -halfD - deckY*0.36
	ladTopZ := -halfD - 0.04
	for _, sx := range []float64{-1, 1} {
		lx := sx * ladHalfW
		mlfgcAddBeam(mp.cedar, mlfgcV3(lx, 0.02, ladBotZ), mlfgcV3(lx, deckY+0.08, ladTopZ), 0.048, 0.075)
		mlfgcAddBox(mp.rubber, lx, 0.012, ladBotZ, 0.06, 0.024, 0.09)
	}
	numLadRungs := 5
	for i := 1; i <= numLadRungs; i++ {
		t := float64(i) / float64(numLadRungs+1)
		ry := 0.04 + t*deckY
		rz := ladBotZ + t*(ladTopZ-ladBotZ)
		mlfgcAddBox(mp.cedar, 0, ry, rz, ladHalfW*2+0.04, 0.034, 0.078)
		mlfgcAddBox(mp.rubber, 0, ry+0.019, rz, ladHalfW*1.8, 0.006, 0.042)
	}

	// Built-in wooden observation bench chair on the deck facing forward (+Z).
	chairY := deckY + 0.46
	chairW := math.Min(w*0.54, 0.88)
	chairZ := 0.05
	for _, sx := range []float64{-1, 1} {
		mlfgcAddBox(mp.timberWhite, sx*(chairW*0.44), deckY+0.24, chairZ+0.14, 0.055, 0.44, 0.055)
		mlfgcAddBox(mp.timberWhite, sx*(chairW*0.44), deckY+0.44, chairZ-0.18, 0.055, 0.84, 0.055)
		// Armrest.
		mlfgcAddBox(mp.timberWhite, sx*(chairW*0.46), chairY+0.22, chairZ, 0.085, 0.032, 0.46)
	}
	for i := 0; i < 4; i++ {
		mlfgcAddBox(mp.cedar, 0, chairY, chairZ-0.14+float64(i)*0.095, chairW, 0.030, 0.078)
	}
	for i := 0; i < 3; i++ {
		mlfgcAddBox(mp.timberWhite, 0, chairY+0.18+float64(i)*0.12, chairZ-0.20, chairW*0.96, 0.078, 0.026)
	}

	// Pitched shade roof canopy with striped canvas panels and cedar rafters.
	if cfg.Umbrella {
		roofHalfW := halfW + 0.24
		roofHalfD := halfD + 0.24
		// Perimeter eave beams.
		mlfgcAddBox(mp.timberWhite, 0, eaveY, halfD, w*1.04, 0.09, 0.075)
		mlfgcAddBox(mp.timberWhite, 0, eaveY, -halfD, w*1.04, 0.09, 0.075)
		mlfgcAddBox(mp.timberWhite, -halfW, eaveY, 0, 0.075, 0.09, d*1.04)
		mlfgcAddBox(mp.timberWhite, halfW, eaveY, 0, 0.075, 0.09, d*1.04)

		// Ridge beam running along Z.
		mlfgcAddBox(mp.cedar, 0, ridgeY, 0, 0.08, 0.11, roofHalfD*2.02)

		// Cedar rafters on left and right roof slopes.
		for i := -2; i <= 2; i++ {
			rz := float64(i) * (roofHalfD * 0.46)
			mlfgcAddBeam(mp.cedar, mlfgcV3(0, ridgeY, rz), mlfgcV3(-roofHalfW, eaveY-0.02, rz), 0.048, 0.068)
			mlfgcAddBeam(mp.cedar, mlfgcV3(0, ridgeY, rz), mlfgcV3(roofHalfW, eaveY-0.02, rz), 0.048, 0.068)
		}

		// Striped red-and-white pitched canvas roof panels (6 stripes along Z).
		numStripes := 6
		stripeD := (roofHalfD * 2.04) / float64(numStripes)
		for i := 0; i < numStripes; i++ {
			z0 := -roofHalfD*1.02 + float64(i)*stripeD
			z1 := z0 + stripeD
			sub := mp.canopyRed
			if i%2 == 1 {
				sub = mp.canopyWhite
			}
			// Left slope quad.
			mlfgcAddQuad(sub,
				mlfgcV3(0, ridgeY+0.045, z0),
				mlfgcV3(0, ridgeY+0.045, z1),
				mlfgcV3(-roofHalfW-0.03, eaveY+0.015, z1),
				mlfgcV3(-roofHalfW-0.03, eaveY+0.015, z0),
			)
			// Right slope quad.
			mlfgcAddQuad(sub,
				mlfgcV3(0, ridgeY+0.045, z1),
				mlfgcV3(0, ridgeY+0.045, z0),
				mlfgcV3(roofHalfW+0.03, eaveY+0.015, z0),
				mlfgcV3(roofHalfW+0.03, eaveY+0.015, z1),
			)
		}
	}

	// Warning flag mast, side-mounted rescue paddleboard, and front life-ring.
	if cfg.Gear {
		// Stainless warning flag mast on front-right corner post.
		mastX := halfW + 0.06
		mastZ := halfD + 0.03
		mastBotY := railTopY - 0.15
		mastTopY := eaveY + 1.05
		mlfgcAddCylinderY(mp.steel, mastX, (mastBotY+mastTopY)*0.5, mastZ, 0.016, 0.013, mastTopY-mastBotY, 12)
		mlfgcAddSphere(mp.steel, mastX, mastTopY+0.018, mastZ, 0.028, 0.028, 0.028, 8, 12)
		mlfgcAddWarningFlag(mp, mastX, mastTopY-0.06, mastZ, 0.56, 0.30, rng.rangeF(0, 2*math.Pi))

		// Rescue paddleboard mounted on left exterior wall via twin stainless J-brackets.
		boardX := -(halfW + 0.12)
		boardCenterY := deckY + 0.38
		for _, by := range []float64{deckY - 0.15, deckY + 0.58} {
			mlfgcAddTube(mp.steel, mlfgcV3(-halfW, by, 0.12), mlfgcV3(boardX-0.05, by, 0.12), 0.014, 10)
			mlfgcAddTube(mp.steel, mlfgcV3(-halfW, by, -0.12), mlfgcV3(boardX-0.05, by, -0.12), 0.014, 10)
		}
		mlfgcAddRescueBoard(mp, boardX, boardCenterY, 0, 1.95, 0.44, 0.075)

		// Life-ring mounted on front railing.
		mlfgcAddLifeRingZ(mp, -halfW*0.42, midRailY+0.08, halfD+0.09, 0.24, 0.056, rng.rangeF(-0.12, 0.12))
	}
}

// ---------------------------------------------------------------------------
// Shared Lifeguard Prop Builders (Umbrella, Life-Ring, Buoy, Board, Flag)
// ---------------------------------------------------------------------------

func mlfgcAddUmbrellaSocket(mp *mlfgcParts, cx, cy, cz, r, h float64) {
	mlfgcAddCylinderY(mp.steel, cx, cy, cz, r, r, h, 14)
	mlfgcAddTorusY(mp.rubber, cx, cy+h*0.48, cz, r*1.04, 0.008, 14, 8)
	// Thumb screw tightening knob.
	mlfgcAddCylinderX(mp.steel, cx+r+0.022, cy+h*0.25, cz, 0.008, 0.044, 8)
	mlfgcAddSphere(mp.rubber, cx+r+0.046, cy+h*0.25, cz, 0.016, 0.016, 0.016, 6, 10)
}

func mlfgcAddSunUmbrella(mp *mlfgcParts, baseX, baseY, baseZ, poleLen, canopyR, tiltX, tiltZ float64) {
	dir := mlfgcNorm3(math3d.Vec3{X: float32(tiltX), Y: 1.0, Z: float32(tiltZ)})
	base := mlfgcV3(baseX, baseY, baseZ)
	top := mlfgcAdd3(base, mlfgcScale3(dir, float32(poleLen)))

	// Main stainless pole + top finial.
	mlfgcAddTube(mp.steel, base, top, 0.019, 14)
	finial := mlfgcAdd3(top, mlfgcScale3(dir, 0.055))
	mlfgcAddTube(mp.steel, top, finial, 0.012, 10)
	mlfgcAddSphere(mp.steel, float64(finial.X), float64(finial.Y), float64(finial.Z), 0.022, 0.022, 0.022, 8, 10)

	// Orthonormal basis around pole axis.
	uAxis, vAxis := mlfgcBasisFromAxis(dir)

	// Hub runner collar slightly below apex.
	hub := mlfgcAdd3(top, mlfgcScale3(dir, -float32(canopyR*0.28)))
	mlfgcAddSphere(mp.rubber, float64(hub.X), float64(hub.Y), float64(hub.Z), 0.032, 0.032, 0.032, 8, 12)

	// 8-gore octagonal domed canopy with alternating red and white stripes + ribs.
	gores := 8
	rings := 4
	domeDrop := canopyR * 0.28

	gorePt := func(gIdx int, rFrac float64) math3d.Vec3 {
		ang := float64(gIdx) * 2.0 * math.Pi / float64(gores)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mlfgcAdd3(mlfgcScale3(uAxis, float32(ca)), mlfgcScale3(vAxis, float32(sa)))
		radDist := canopyR * rFrac
		drop := domeDrop * rFrac * rFrac
		p := mlfgcAdd3(top, mlfgcScale3(radial, float32(radDist)))
		return mlfgcAdd3(p, mlfgcScale3(dir, -float32(drop)))
	}

	for g := 0; g < gores; g++ {
		sub := mp.canopyRed
		if g%2 == 1 {
			sub = mp.canopyWhite
		}
		// Steel rib + stretcher strut.
		rimPt := gorePt(g, 1.0)
		midPt := gorePt(g, 0.55)
		mlfgcAddTube(mp.steel, top, rimPt, 0.006, 6)
		mlfgcAddTube(mp.steel, hub, midPt, 0.005, 6)

		// Domed gore panels.
		for r := 0; r < rings; r++ {
			f0 := float64(r) / float64(rings)
			f1 := float64(r+1) / float64(rings)
			p00 := gorePt(g, f0)
			p10 := gorePt(g+1, f0)
			p01 := gorePt(g, f1)
			p11 := gorePt(g+1, f1)
			if r == 0 {
				mlfgcAddTri(sub, top, p11, p01)
			} else {
				mlfgcAddQuad(sub, p00, p10, p11, p01)
			}
		}

		// Hanging valance skirt around canopy rim.
		r0 := gorePt(g, 1.0)
		r1 := gorePt(g+1, 1.0)
		vDrop := mlfgcScale3(dir, -0.09)
		mlfgcAddQuad(sub, r0, r1, mlfgcAdd3(r1, vDrop), mlfgcAdd3(r0, vDrop))
	}
}

func mlfgcAddLifeRingX(mp *mlfgcParts, cx, cy, cz, majorR, minorR, spin float64) {
	mlfgcAddTorusX(mp.rescueRed, cx, cy, cz, majorR, minorR, 28, 12)
	// 4 reflective white bands and perimeter grab-rope loops.
	for i := 0; i < 4; i++ {
		ang := spin + float64(i)*math.Pi*0.5
		// White band collar around torus cross-section.
		by := cy + majorR*math.Cos(ang)
		bz := cz + majorR*math.Sin(ang)
		mlfgcAddSphere(mp.rope, cx, by, bz, minorR*1.06, minorR*1.08, minorR*1.08, 8, 12)

		// Looped grab rope between adjacent bands.
		angNext := ang + math.Pi*0.5
		p0 := mlfgcV3(cx, cy+(majorR+minorR*1.02)*math.Cos(ang), cz+(majorR+minorR*1.02)*math.Sin(ang))
		angMid := ang + math.Pi*0.25
		pMid := mlfgcV3(cx, cy+(majorR+minorR*1.55)*math.Cos(angMid), cz+(majorR+minorR*1.55)*math.Sin(angMid))
		p1 := mlfgcV3(cx, cy+(majorR+minorR*1.02)*math.Cos(angNext), cz+(majorR+minorR*1.02)*math.Sin(angNext))
		mlfgcAddTube(mp.rope, p0, pMid, 0.0085, 8)
		mlfgcAddTube(mp.rope, pMid, p1, 0.0085, 8)
	}
}

func mlfgcAddLifeRingZ(mp *mlfgcParts, cx, cy, cz, majorR, minorR, spin float64) {
	mlfgcAddTorusZ(mp.rescueRed, cx, cy, cz, majorR, minorR, 28, 12)
	for i := 0; i < 4; i++ {
		ang := spin + float64(i)*math.Pi*0.5
		bx := cx + majorR*math.Cos(ang)
		by := cy + majorR*math.Sin(ang)
		mlfgcAddSphere(mp.rope, bx, by, cz, minorR*1.08, minorR*1.08, minorR*1.06, 8, 12)

		angNext := ang + math.Pi*0.5
		p0 := mlfgcV3(cx+(majorR+minorR*1.02)*math.Cos(ang), cy+(majorR+minorR*1.02)*math.Sin(ang), cz)
		angMid := ang + math.Pi*0.25
		pMid := mlfgcV3(cx+(majorR+minorR*1.55)*math.Cos(angMid), cy+(majorR+minorR*1.55)*math.Sin(angMid), cz)
		p1 := mlfgcV3(cx+(majorR+minorR*1.02)*math.Cos(angNext), cy+(majorR+minorR*1.02)*math.Sin(angNext), cz)
		mlfgcAddTube(mp.rope, p0, pMid, 0.0085, 8)
		mlfgcAddTube(mp.rope, pMid, p1, 0.0085, 8)
	}
}

func mlfgcAddTorpedoBuoy(mp *mlfgcParts, cx, cy, cz, length, width, yaw float64) {
	// Elongated contoured red rescue can standing/leaning slightly on its tail.
	lean := 0.14
	axis := mlfgcNorm3(math3d.Vec3{X: float32(math.Sin(yaw) * lean), Y: 1.0, Z: float32(-math.Cos(yaw) * lean)})
	uAxis, vAxis := mlfgcBasisFromAxis(axis)
	center := mlfgcV3(cx, cy, cz)

	// Main contoured torpedo hull using stacked ellipsoidal rings.
	rings := 14
	segs := 16
	base := uint32(len(mp.rescueRed.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		t := v*2.0 - 1.0 // -1 (tail) to +1 (nose)
		// Tapered torpedo profile.
		profile := math.Sqrt(math.Max(0, 1.0-t*t))
		rx := width * 0.5 * profile
		rz := width * 0.34 * profile
		yOff := t * length * 0.5
		ringCenter := mlfgcAdd3(center, mlfgcScale3(axis, float32(yOff)))
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			th := u * 2.0 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			radial := mlfgcAdd3(mlfgcScale3(uAxis, float32(rx*ct)), mlfgcScale3(vAxis, float32(rz*st)))
			pos := mlfgcAdd3(ringCenter, radial)
			n := mlfgcNorm3(mlfgcAdd3(
				mlfgcAdd3(mlfgcScale3(uAxis, float32(ct)), mlfgcScale3(vAxis, float32(st*1.3))),
				mlfgcScale3(axis, float32(t*0.65)),
			))
			mp.rescueRed.positions = append(mp.rescueRed.positions, pos)
			mp.rescueRed.normals = append(mp.rescueRed.normals, n)
			mp.rescueRed.uvs = append(mp.rescueRed.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			mp.rescueRed.indices = append(mp.rescueRed.indices, a, a+1, b, a+1, b+1, b)
		}
	}

	// Molded side grab handles.
	for _, side := range []float64{-1, 1} {
		h0 := mlfgcAdd3(center, mlfgcAdd3(mlfgcScale3(uAxis, float32(side*width*0.48)), mlfgcScale3(axis, -float32(length*0.18))))
		h1 := mlfgcAdd3(center, mlfgcAdd3(mlfgcScale3(uAxis, float32(side*width*0.48)), mlfgcScale3(axis, float32(length*0.18))))
		mlfgcAddTube(mp.rescueRed, h0, h1, 0.015, 8)
	}

	// Tow strap attached at tail and coiled nearby.
	tail := mlfgcAdd3(center, mlfgcScale3(axis, -float32(length*0.48)))
	strapEnd := mlfgcAdd3(tail, mlfgcScale3(uAxis, 0.14))
	strapEnd.Y = 0.06
	mlfgcAddTube(mp.rope, tail, strapEnd, 0.009, 8)
	mlfgcAddTorusY(mp.rope, float64(strapEnd.X), 0.025, float64(strapEnd.Z), 0.075, 0.014, 16, 8)
}

func mlfgcAddRescueBoard(mp *mlfgcParts, cx, cy, cz, length, width, thick float64) {
	// Vertically mounted foam rescue paddleboard (yellow hull, red racing stripe, dark tail fin).
	rings := 16
	segs := 14
	base := uint32(len(mp.rescueYellow.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		t := v*2.0 - 1.0 // -1 (tail) to +1 (nose)
		// Classic surfboard/paddleboard planform: pointed nose, slightly squared tail.
		plan := math.Pow(math.Max(0, 1.0-math.Pow(math.Abs(t), 2.1)), 0.52)
		if t < -0.65 {
			plan = math.Max(plan, 0.42*(1.0-(-t-0.65)/0.35))
		}
		rz := width * 0.5 * plan
		rx := thick * 0.5 * math.Sqrt(math.Max(0, 1.0-t*t*0.88))
		py := cy + t*length*0.5
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			th := u * 2.0 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			px := cx + rx*ct
			pz := cz + rz*st
			n := mlfgcNorm3(math3d.Vec3{
				X: float32(ct / math.Max(rx, 0.01)),
				Y: float32(t * 0.25),
				Z: float32(st / math.Max(rz, 0.01)),
			})
			mp.rescueYellow.positions = append(mp.rescueYellow.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			mp.rescueYellow.normals = append(mp.rescueYellow.normals, n)
			mp.rescueYellow.uvs = append(mp.rescueYellow.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			mp.rescueYellow.indices = append(mp.rescueYellow.indices, a, b, a+1, a+1, b, b+1)
		}
	}

	// Red center racing stripe on outer face + dark rubber tail fin.
	mlfgcAddBox(mp.rescueRed, cx-thick*0.48, cy, cz, 0.012, length*0.80, width*0.24)
	mlfgcAddBox(mp.rubber, cx-thick*0.48-0.06, cy-length*0.36, cz, 0.12, 0.16, 0.014)
}

func mlfgcAddWarningFlag(mp *mlfgcParts, mastX, topY, mastZ, flagLen, flagH, phase float64) {
	cols := 8
	rows := 4
	// Upper half rescue red, lower half warning yellow.
	for c := 0; c < cols; c++ {
		u0 := float64(c) / float64(cols)
		u1 := float64(c+1) / float64(cols)
		x0 := mastX + u0*flagLen
		x1 := mastX + u1*flagLen
		z0 := mastZ + math.Sin(phase+u0*4.2)*0.045*u0
		z1 := mastZ + math.Sin(phase+u1*4.2)*0.045*u1

		for r := 0; r < rows; r++ {
			v0 := float64(r) / float64(rows)
			v1 := float64(r+1) / float64(rows)
			// Slight pennant taper toward tip.
			h0 := flagH * (1.0 - 0.35*u0)
			h1 := flagH * (1.0 - 0.35*u1)
			y00 := topY - v0*h0
			y01 := topY - v1*h0
			y10 := topY - v0*h1
			y11 := topY - v1*h1

			sub := mp.canopyRed
			if r >= rows/2 {
				sub = mp.rescueYellow
			}
			mlfgcAddQuad(sub,
				mlfgcV3(x0, y00, z0),
				mlfgcV3(x1, y10, z1),
				mlfgcV3(x1, y11, z1),
				mlfgcV3(x0, y01, z0),
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Primitive Geometry Builders
// ---------------------------------------------------------------------------

func mlfgcAddTri(sm *mlfgcSubmesh, a, b, c math3d.Vec3) {
	n := mlfgcNorm3(mlfgcCross3(mlfgcSub3(b, a), mlfgcSub3(c, a)))
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mlfgcAddQuad(sm *mlfgcSubmesh, p0, p1, p2, p3 math3d.Vec3) {
	n := mlfgcNorm3(mlfgcCross3(mlfgcSub3(p1, p0), mlfgcSub3(p2, p0)))
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2, p3)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mlfgcAddBox(sm *mlfgcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	mlfgcAddQuad(sm, mlfgcV3(x0, y0, z1), mlfgcV3(x1, y0, z1), mlfgcV3(x1, y1, z1), mlfgcV3(x0, y1, z1))
	// -Z back
	mlfgcAddQuad(sm, mlfgcV3(x1, y0, z0), mlfgcV3(x0, y0, z0), mlfgcV3(x0, y1, z0), mlfgcV3(x1, y1, z0))
	// +X right
	mlfgcAddQuad(sm, mlfgcV3(x1, y0, z1), mlfgcV3(x1, y0, z0), mlfgcV3(x1, y1, z0), mlfgcV3(x1, y1, z1))
	// -X left
	mlfgcAddQuad(sm, mlfgcV3(x0, y0, z0), mlfgcV3(x0, y0, z1), mlfgcV3(x0, y1, z1), mlfgcV3(x0, y1, z0))
	// +Y top
	mlfgcAddQuad(sm, mlfgcV3(x0, y1, z1), mlfgcV3(x1, y1, z1), mlfgcV3(x1, y1, z0), mlfgcV3(x0, y1, z0))
	// -Y bottom
	mlfgcAddQuad(sm, mlfgcV3(x0, y0, z0), mlfgcV3(x1, y0, z0), mlfgcV3(x1, y0, z1), mlfgcV3(x0, y0, z1))
}

func mlfgcAddBeam(sm *mlfgcSubmesh, a, b math3d.Vec3, wx, wy float64) {
	diff := mlfgcSub3(b, a)
	if mlfgcLen3(diff) < 1e-6 {
		return
	}
	axis := mlfgcNorm3(diff)
	u, v := mlfgcBasisFromAxis(axis)
	hu := mlfgcScale3(u, float32(wx*0.5))
	hv := mlfgcScale3(v, float32(wy*0.5))

	c00 := mlfgcSub3(mlfgcSub3(a, hu), hv)
	c10 := mlfgcSub3(mlfgcAdd3(a, hu), hv)
	c11 := mlfgcAdd3(mlfgcAdd3(a, hu), hv)
	c01 := mlfgcAdd3(mlfgcSub3(a, hu), hv)

	d00 := mlfgcSub3(mlfgcSub3(b, hu), hv)
	d10 := mlfgcSub3(mlfgcAdd3(b, hu), hv)
	d11 := mlfgcAdd3(mlfgcAdd3(b, hu), hv)
	d01 := mlfgcAdd3(mlfgcSub3(b, hu), hv)

	// 4 side faces + 2 end caps (CCW outward).
	mlfgcAddQuad(sm, c00, c10, d10, d00)
	mlfgcAddQuad(sm, c10, c11, d11, d10)
	mlfgcAddQuad(sm, c11, c01, d01, d11)
	mlfgcAddQuad(sm, c01, c00, d00, d01)
	mlfgcAddQuad(sm, c01, c11, c10, c00)
	mlfgcAddQuad(sm, d00, d10, d11, d01)
}

func mlfgcAddTube(sm *mlfgcSubmesh, a, b math3d.Vec3, r float64, segs int) {
	diff := mlfgcSub3(b, a)
	if mlfgcLen3(diff) < 1e-6 {
		return
	}
	axis := mlfgcNorm3(diff)
	uAxis, vAxis := mlfgcBasisFromAxis(axis)

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		th := u * 2.0 * math.Pi
		ct, st := math.Cos(th), math.Sin(th)
		n := mlfgcNorm3(mlfgcAdd3(mlfgcScale3(uAxis, float32(ct)), mlfgcScale3(vAxis, float32(st))))
		off := mlfgcScale3(n, float32(r))
		sm.positions = append(sm.positions, mlfgcAdd3(a, off), mlfgcAdd3(b, off))
		sm.normals = append(sm.normals, n, n)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i1, i1, i2, i3)
	}

	// End caps.
	mlfgcAddDiskCap(sm, a, mlfgcScale3(axis, -1), uAxis, vAxis, r, segs, true)
	mlfgcAddDiskCap(sm, b, axis, uAxis, vAxis, r, segs, false)
}

func mlfgcAddDiskCap(sm *mlfgcSubmesh, center, normal, uAxis, vAxis math3d.Vec3, r float64, segs int, flip bool) {
	cIdx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, center)
	sm.normals = append(sm.normals, normal)
	sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		th := float64(i) / float64(segs) * 2.0 * math.Pi
		ct, st := math.Cos(th), math.Sin(th)
		off := mlfgcAdd3(mlfgcScale3(uAxis, float32(r*ct)), mlfgcScale3(vAxis, float32(r*st)))
		sm.positions = append(sm.positions, mlfgcAdd3(center, off))
		sm.normals = append(sm.normals, normal)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ct), Y: float32(0.5 + 0.5*st)})
	}
	for i := 0; i < segs; i++ {
		v0 := cIdx + 1 + uint32(i)
		v1 := v0 + 1
		if flip {
			sm.indices = append(sm.indices, cIdx, v1, v0)
		} else {
			sm.indices = append(sm.indices, cIdx, v0, v1)
		}
	}
}

func mlfgcAddCylinderY(sm *mlfgcSubmesh, cx, cy, cz, rTop, rBot, h float64, segs int) {
	y0 := cy - h*0.5
	y1 := cy + h*0.5
	slope := (rBot - rTop) / math.Max(h, 1e-6)
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		th := u * 2.0 * math.Pi
		ct, st := math.Cos(th), math.Sin(th)
		n := mlfgcNorm3(math3d.Vec3{X: float32(ct), Y: float32(slope), Z: float32(st)})
		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(cx + rBot*ct), Y: float32(y0), Z: float32(cz + rBot*st)},
			math3d.Vec3{X: float32(cx + rTop*ct), Y: float32(y1), Z: float32(cz + rTop*st)},
		)
		sm.normals = append(sm.normals, n, n)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sm.indices = append(sm.indices, i0, i0+1, i0+2, i0+1, i0+3, i0+2)
	}
	uAxis := math3d.Vec3{X: 1, Y: 0, Z: 0}
	vAxis := math3d.Vec3{X: 0, Y: 0, Z: 1}
	mlfgcAddDiskCap(sm, mlfgcV3(cx, y1, cz), math3d.Vec3{X: 0, Y: 1, Z: 0}, uAxis, vAxis, rTop, segs, true)
	mlfgcAddDiskCap(sm, mlfgcV3(cx, y0, cz), math3d.Vec3{X: 0, Y: -1, Z: 0}, uAxis, vAxis, rBot, segs, false)
}

func mlfgcAddCylinderX(sm *mlfgcSubmesh, cx, cy, cz, r, length float64, segs int) {
	mlfgcAddTube(sm, mlfgcV3(cx-length*0.5, cy, cz), mlfgcV3(cx+length*0.5, cy, cz), r, segs)
}

func mlfgcAddTorusX(sm *mlfgcSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	mlfgcAddTorusAxis(sm, cx, cy, cz, majorR, minorR, majSegs, minSegs, 0)
}

func mlfgcAddTorusY(sm *mlfgcSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	mlfgcAddTorusAxis(sm, cx, cy, cz, majorR, minorR, majSegs, minSegs, 1)
}

func mlfgcAddTorusZ(sm *mlfgcSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	mlfgcAddTorusAxis(sm, cx, cy, cz, majorR, minorR, majSegs, minSegs, 2)
}

func mlfgcAddTorusAxis(sm *mlfgcSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs, axis int) {
	base := uint32(len(sm.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx, ly, lz := r*ct, r*st, minorR*sp
			nx, ny, nz := cp*ct, cp*st, sp

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0:
				px, py, pz = lz, lx, ly
				rnx, rny, rnz = nz, nx, ny
			case 1:
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default:
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + px),
				Y: float32(cy + py),
				Z: float32(cz + pz),
			})
			sm.normals = append(sm.normals, mlfgcNorm3(math3d.Vec3{
				X: float32(rnx),
				Y: float32(rny),
				Z: float32(rnz),
			}))
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			sm.indices = append(sm.indices, a, b, a+1, a+1, b, b+1)
		}
	}
}

func mlfgcAddSphere(sm *mlfgcSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	base := uint32(len(sm.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			})
			sm.normals = append(sm.normals, mlfgcNorm3(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-6)),
				Y: float32(ny / math.Max(ry, 1e-6)),
				Z: float32(nz / math.Max(rz, 1e-6)),
			}))
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			sm.indices = append(sm.indices, a, a+1, b, a+1, b+1, b)
		}
	}
}

// ---------------------------------------------------------------------------
// Vector Math Helpers
// ---------------------------------------------------------------------------

func mlfgcV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mlfgcAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mlfgcSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mlfgcScale3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mlfgcLerp3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	ft := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
	}
}

func mlfgcCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mlfgcLen3(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
}

func mlfgcNorm3(a math3d.Vec3) math3d.Vec3 {
	l := mlfgcLen3(a)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mlfgcBasisFromAxis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mlfgcNorm3(mlfgcCross3(ref, axis))
	v := mlfgcNorm3(mlfgcCross3(axis, u))
	return u, v
}
