package meshtr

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

const (
	mtrpPresetBackyard  = "backyard"
	mtrpPresetOlympic   = "olympic"
	mtrpPresetPark      = "park"
	mtrpPresetRebounder = "rebounder"
	mtrpPresetWater     = "water"
	mtrpPresetOctagon   = "octagon"

	mtrpPadBlue   = "blue"
	mtrpPadGreen  = "green"
	mtrpPadRed    = "red"
	mtrpPadBlack  = "black"
	mtrpPadYellow = "yellow"

	mtrpDefaultPreset   = mtrpPresetBackyard
	mtrpDefaultPadColor = mtrpPadBlue
	mtrpDefaultSeed     = int64(1)

	mtrpMinRadius  = 0.35
	mtrpMaxRadius  = 8.0
	mtrpMinSprings = 8
	mtrpMaxSprings = 120
)

var MeshtrampolineCommand = &clikit.Command{
	Name:    "meshtrampoline",
	Summary: "Generate procedural backyard, Olympic, park, rebounder, water, and octagonal trampoline GLBs",
	Define:  mtrpDefine,
}

type mtrpOptions struct {
	Preset   string
	Radius   float64
	Net      bool
	Ladder   bool
	Springs  int
	PadColor string
	Seed     int64
}

type mtrpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Radius    float64    `json:"radius"`
	Net       bool       `json:"net"`
	Ladder    bool       `json:"ladder"`
	Springs   int        `json:"springs"`
	PadColor  string     `json:"padColor"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrpResult struct {
	clikit.Result
	mtrpReport
}

func mtrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		radius   float64
		net      bool
		ladder   bool
		springs  int
		padColor string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtrpDefaultPreset, "trampoline `style`: backyard, olympic, park, rebounder, water, or octagon")
	fs.Float64Var(&radius, "radius", 0, "mat/frame `radius` in meters (0 uses style default, valid range 0.35..8.0)")
	fs.BoolVar(&net, "net", true, "include safety enclosure net and poles")
	fs.BoolVar(&ladder, "ladder", true, "include access ladder or boarding step")
	fs.IntVar(&springs, "springs", 0, "visible radial `springs` count (0 uses style default, valid range 8..120)")
	fs.StringVar(&padColor, "pad-color", mtrpDefaultPadColor, "vinyl spring pad `color`: blue, green, red, black, or yellow")
	fs.Int64Var(&seed, "seed", mtrpDefaultSeed, "deterministic PRNG `seed` for spring phase and weave variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trampoline takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trampoline needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mtrpValidPreset(presetNorm) {
			return clikit.Usagef("-style must be backyard, olympic, park, rebounder, water, or octagon, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 || (radius > 0 && (radius < mtrpMinRadius || radius > mtrpMaxRadius)) {
			return clikit.Usagef("-radius must be 0 or in [%.2f, %.1f], got %v", mtrpMinRadius, mtrpMaxRadius, radius)
		}

		if springs < 0 || (springs > 0 && (springs < mtrpMinSprings || springs > mtrpMaxSprings)) {
			return clikit.Usagef("-springs must be 0 or in [%d, %d], got %d", mtrpMinSprings, mtrpMaxSprings, springs)
		}

		padNorm := strings.ToLower(strings.TrimSpace(padColor))
		if !mtrpValidPadColor(padNorm) {
			return clikit.Usagef("-pad-color must be blue, green, red, black, or yellow, got %q", padColor)
		}

		opts := mtrpOptions{
			Preset:   presetNorm,
			Radius:   radius,
			Net:      net,
			Ladder:   ladder,
			Springs:  springs,
			PadColor: padNorm,
			Seed:     seed,
		}

		rep, err := mtrpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtrampoline"},
			mtrpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, net=%t, ladder=%t, springs=%d, pad=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Net, rep.Ladder, rep.Springs, rep.PadColor, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrpValidPreset(p string) bool {
	switch p {
	case mtrpPresetBackyard, mtrpPresetOlympic, mtrpPresetPark, mtrpPresetRebounder, mtrpPresetWater, mtrpPresetOctagon:
		return true
	default:
		return false
	}
}

func mtrpValidPadColor(c string) bool {
	switch c {
	case mtrpPadBlue, mtrpPadGreen, mtrpPadRed, mtrpPadBlack, mtrpPadYellow:
		return true
	default:
		return false
	}
}

type mtrpPresetSpec struct {
	radius  float64
	springs int
}

func mtrpDefaultsForPreset(preset string) mtrpPresetSpec {
	switch preset {
	case mtrpPresetOlympic:
		return mtrpPresetSpec{radius: 2.15, springs: 48}
	case mtrpPresetPark:
		return mtrpPresetSpec{radius: 2.20, springs: 40}
	case mtrpPresetRebounder:
		return mtrpPresetSpec{radius: 0.55, springs: 24}
	case mtrpPresetWater:
		return mtrpPresetSpec{radius: 2.10, springs: 24}
	case mtrpPresetOctagon:
		return mtrpPresetSpec{radius: 2.00, springs: 40}
	default:
		return mtrpPresetSpec{radius: 1.85, springs: 36}
	}
}

func mtrpPadLinearRGB(name string) [3]float64 {
	var srgb [3]float64
	switch name {
	case mtrpPadGreen:
		srgb = [3]float64{0.12, 0.55, 0.27}
	case mtrpPadRed:
		srgb = [3]float64{0.80, 0.16, 0.16}
	case mtrpPadBlack:
		srgb = [3]float64{0.11, 0.12, 0.14}
	case mtrpPadYellow:
		srgb = [3]float64{0.90, 0.72, 0.09}
	default: // blue
		srgb = [3]float64{0.12, 0.37, 0.82}
	}
	return [3]float64{
		mtrpSRGBToLinear(srgb[0]),
		mtrpSRGBToLinear(srgb[1]),
		mtrpSRGBToLinear(srgb[2]),
	}
}

func mtrpAccentLinearRGB(padName string) [3]float64 {
	var srgb [3]float64
	switch padName {
	case mtrpPadRed, mtrpPadYellow:
		srgb = [3]float64{0.91, 0.93, 0.96}
	default:
		srgb = [3]float64{0.92, 0.42, 0.09}
	}
	return [3]float64{
		mtrpSRGBToLinear(srgb[0]),
		mtrpSRGBToLinear(srgb[1]),
		mtrpSRGBToLinear(srgb[2]),
	}
}

func mtrpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mtrpConfig struct {
	preset   string
	radius   float64
	net      bool
	ladder   bool
	springs  int
	padColor string
	seed     int64
}

func mtrpNormalizeOptions(opts mtrpOptions) (mtrpConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtrpDefaultPreset
	}
	if !mtrpValidPreset(preset) {
		return mtrpConfig{}, fmt.Errorf("gen mesh trampoline: unsupported style %q", opts.Preset)
	}

	def := mtrpDefaultsForPreset(preset)
	radius := opts.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
		return mtrpConfig{}, fmt.Errorf("gen mesh trampoline: radius must be finite and >= 0, got %v", opts.Radius)
	}
	if radius == 0 {
		radius = def.radius
	}
	if radius < mtrpMinRadius || radius > mtrpMaxRadius {
		return mtrpConfig{}, fmt.Errorf("gen mesh trampoline: radius must be in [%.2f, %.1f], got %v", mtrpMinRadius, mtrpMaxRadius, radius)
	}

	springs := opts.Springs
	if springs == 0 {
		springs = def.springs
	}
	if springs < mtrpMinSprings || springs > mtrpMaxSprings {
		return mtrpConfig{}, fmt.Errorf("gen mesh trampoline: springs must be in [%d, %d], got %d", mtrpMinSprings, mtrpMaxSprings, springs)
	}

	padColor := strings.ToLower(strings.TrimSpace(opts.PadColor))
	if padColor == "" {
		padColor = mtrpDefaultPadColor
	}
	if !mtrpValidPadColor(padColor) {
		return mtrpConfig{}, fmt.Errorf("gen mesh trampoline: unsupported pad-color %q", opts.PadColor)
	}

	return mtrpConfig{
		preset:   preset,
		radius:   radius,
		net:      opts.Net,
		ladder:   opts.Ladder,
		springs:  springs,
		padColor: padColor,
		seed:     opts.Seed,
	}, nil
}

type mtrpBuilder struct {
	frame  *mtrpSubmesh
	mat    *mtrpSubmesh
	pad    *mtrpSubmesh
	pole   *mtrpSubmesh
	net    *mtrpSubmesh
	accent *mtrpSubmesh
	rng    *mtrpRNG
}

func mtrpBuildScene(opts mtrpOptions) (*scenemodel.Built, mtrpReport, error) {
	cfg, err := mtrpNormalizeOptions(opts)
	if err != nil {
		return nil, mtrpReport{}, err
	}

	b := &mtrpBuilder{
		frame:  &mtrpSubmesh{},
		mat:    &mtrpSubmesh{},
		pad:    &mtrpSubmesh{},
		pole:   &mtrpSubmesh{},
		net:    &mtrpSubmesh{},
		accent: &mtrpSubmesh{},
		rng:    mtrpNewRNG(cfg.seed),
	}

	switch cfg.preset {
	case mtrpPresetBackyard:
		mtrpBuildBackyard(cfg, b)
	case mtrpPresetOlympic:
		mtrpBuildOlympic(cfg, b)
	case mtrpPresetPark:
		mtrpBuildPark(cfg, b)
	case mtrpPresetRebounder:
		mtrpBuildRebounder(cfg, b)
	case mtrpPresetWater:
		mtrpBuildWater(cfg, b)
	case mtrpPresetOctagon:
		mtrpBuildOctagon(cfg, b)
	}

	allSubs := []*mtrpSubmesh{b.frame, b.mat, b.pad, b.pole, b.net, b.accent}
	mtrpGroundSubmeshes(allSubs)

	padRGB := mtrpPadLinearRGB(cfg.padColor)
	accRGB := mtrpAccentLinearRGB(cfg.padColor)

	padRough := float32(0.36)
	padClearcoat := float32(0.24)
	if cfg.preset == mtrpPresetWater {
		padRough = 0.24
		padClearcoat = 0.42
	}

	matSpecs := []struct {
		sub *mtrpSubmesh
		mat scenemodel.Material
	}{
		{
			sub: b.frame,
			mat: scenemodel.Material{
				Name:      "trampoline_frame",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: b.mat,
			mat: scenemodel.Material{
				Name:      "trampoline_mat",
				BaseColor: math3d.Vec4{X: 0.035, Y: 0.038, Z: 0.044, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: b.pad,
			mat: scenemodel.Material{
				Name:               "trampoline_pad",
				DoubleSided:        true,
				BaseColor:          math3d.Vec4{X: float32(padRGB[0]), Y: float32(padRGB[1]), Z: float32(padRGB[2]), W: 1.0},
				Roughness:          padRough,
				Metallic:           0.02,
				Clearcoat:          padClearcoat,
				ClearcoatRoughness: 0.28,
			},
		},
		{
			sub: b.pole,
			mat: scenemodel.Material{
				Name:      "trampoline_pole",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.11, Z: 0.14, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.04,
			},
		},
		{
			sub: b.net,
			mat: scenemodel.Material{
				Name:      "trampoline_net",
				BaseColor: math3d.Vec4{X: 0.045, Y: 0.048, Z: 0.055, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "trampoline_accent",
				BaseColor: math3d.Vec4{X: float32(accRGB[0]), Y: float32(accRGB[1]), Z: float32(accRGB[2]), W: 1.0},
				Roughness: 0.42,
				Metallic:  0.08,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matSpecs))
	for _, spec := range matSpecs {
		if len(spec.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: spec.sub.positions,
				Normals:   spec.sub.normals,
				UVs:       spec.sub.uvs,
				Indices:   authorwinding.FaceOutward(spec.sub.positions, spec.sub.normals, spec.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   spec.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trampoline")
	if err := root.AddChild(node); err != nil {
		return nil, mtrpReport{}, fmt.Errorf("gen mesh trampoline: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trampoline": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trampoline",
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

	rep := mtrpReport{
		Preset:    cfg.preset,
		Radius:    cfg.radius,
		Net:       cfg.net,
		Ladder:    cfg.ladder,
		Springs:   cfg.springs,
		PadColor:  cfg.padColor,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtrpCleanVec3(bMin),
		BoundsMax: mtrpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrpWriteGLB(outPath string, opts mtrpOptions) (mtrpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrpReport{}, errors.New("gen mesh trampoline: output path is required")
	}

	built, rep, err := mtrpBuildScene(opts)
	if err != nil {
		return mtrpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrpReport{}, fmt.Errorf("gen mesh trampoline: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrpReport{}, fmt.Errorf("gen mesh trampoline: mkdir: %w", err)
	}
	if err := mtrpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrpReport{}, fmt.Errorf("gen mesh trampoline: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mtrpBuildBackyard constructs a round galvanized backyard trampoline with W-legs,
// radial tension springs, padded perimeter skirt, woven mat with center cross,
// curved foam-sleeved safety enclosure poles & mesh wall, and a 2-step ladder.
func mtrpBuildBackyard(cfg mtrpConfig, b *mtrpBuilder) {
	r := cfg.radius
	scale := r / 1.85
	frameH := mtrpClamp(0.88*scale, 0.45, 1.30)
	tubeR := mtrpClamp(0.024*scale, 0.014, 0.042)
	padW := mtrpClamp(0.29*scale, 0.12, 0.48)
	matR := r - padW*0.76
	ringSegs := 36

	// Circular galvanized steel top frame rail.
	topRing := mtrpCirclePoints(r, frameH, ringSegs, 0)
	b.frame.addPolylineTube(topRing, tubeR, 8, true)

	// 6 W-shaped steel legs around the perimeter.
	legCount := 6
	legTubeR := tubeR * 0.88
	halfSpan := (math.Pi / float64(legCount)) * 0.52
	for i := 0; i < legCount; i++ {
		ang := (float64(i)+0.5)*2.0*math.Pi/float64(legCount) + 0.0
		a0 := ang - halfSpan
		a1 := ang + halfSpan
		pTop0 := mtrpVec3{r * math.Sin(a0), frameH, r * math.Cos(a0)}
		pTop1 := mtrpVec3{r * math.Sin(a1), frameH, r * math.Cos(a1)}
		pMid0 := mtrpVec3{r * 0.99 * math.Sin(a0), frameH * 0.62, r * 0.99 * math.Cos(a0)}
		pMid1 := mtrpVec3{r * 0.99 * math.Sin(a1), frameH * 0.62, r * 0.99 * math.Cos(a1)}
		pBot0 := mtrpVec3{r * 1.03 * math.Sin(a0*0.86+ang*0.14), legTubeR, r * 1.03 * math.Cos(a0*0.86+ang*0.14)}
		pBot1 := mtrpVec3{r * 1.03 * math.Sin(a1*0.86+ang*0.14), legTubeR, r * 1.03 * math.Cos(a1*0.86+ang*0.14)}
		pMidBot := mtrpVec3{r * 1.05 * math.Sin(ang), legTubeR, r * 1.05 * math.Cos(ang)}

		b.frame.addPolylineTube([]mtrpVec3{pTop0, pMid0, pBot0, pMidBot, pBot1, pMid1, pTop1}, legTubeR, 6, false)
		// T-joint collars at the top rail.
		b.frame.addTube(pTop0.add(mtrpVec3{0, -0.05 * scale, 0}), pTop0.add(mtrpVec3{0, 0.02 * scale, 0}), tubeR*1.32, tubeR*1.32, 8, true, true)
		b.frame.addTube(pTop1.add(mtrpVec3{0, -0.05 * scale, 0}), pTop1.add(mtrpVec3{0, 0.02 * scale, 0}), tubeR*1.32, tubeR*1.32, 8, true, true)
	}

	// Woven black polypropylene jump mat with subtle dish and center cross.
	matY := frameH - 0.008*scale
	mtrpAddRoundMat(b.mat, b.accent, matR, matY, 0.014*scale, ringSegs)

	// Radial tension coil springs connecting mat V-rings to top steel frame.
	springY := frameH - 0.022*scale
	coilR := mtrpClamp(0.012*scale, 0.007, 0.022)
	wireR := coilR * 0.28
	for i := 0; i < cfg.springs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(cfg.springs)
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		p0 := dir.mul(matR - 0.005*scale).add(mtrpVec3{0, springY, 0})
		p1 := dir.mul(r - tubeR*1.1).add(mtrpVec3{0, springY, 0})
		phase := b.rng.float64() * 2.0 * math.Pi
		b.frame.addHelixSpring(p0, p1, coilR, wireR, 4, 4, phase)
	}

	// Padded perimeter vinyl skirt covering springs and outer frame.
	padInner := matR - 0.025*scale
	padOuter := r + 0.055*scale
	padBot := frameH - 0.012*scale
	padTop := frameH + 0.052*scale
	b.pad.addAnnularRing(padInner, padOuter, padBot, padTop, ringSegs, 0.018*scale, 0)
	// Outer hanging skirt flap.
	b.pad.addAnnularRing(padOuter-0.022*scale, padOuter+0.006*scale, frameH-0.11*scale, padBot+0.01*scale, ringSegs, 0.004*scale, 0)

	// Curved safety enclosure poles, top ring, mesh net wall, and zippered doorway.
	if cfg.net {
		poleH := mtrpClamp(1.85*scale, 1.0, 2.5)
		poleCount := 6
		mtrpAddCurvedEnclosure(b, r, matR, frameH, poleH, poleCount, ringSegs, true)
	}

	// 2-step hook-on access ladder on the +Z front side.
	if cfg.ladder {
		mtrpAddHookLadder(b, r, frameH, 0.0, 2, scale)
	}
}

// mtrpBuildOlympic constructs a long rectangular gymnastics competition trampoline
// with heavy folding steel frame, rectangular jump bed, dual end-deck safety mats,
// optional side spotter netting, and folding side ladder.
func mtrpBuildOlympic(cfg mtrpConfig, b *mtrpBuilder) {
	r := cfg.radius
	scale := r / 2.15
	halfL := r * 1.22 // along X
	halfW := r * 0.72 // along Z
	frameH := mtrpClamp(1.15*scale, 0.70, 1.45)
	tubeR := mtrpClamp(0.032*scale, 0.018, 0.050)
	padW := mtrpClamp(0.32*scale, 0.16, 0.48)

	// Heavy rectangular steel perimeter frame.
	corners := []mtrpVec3{
		{-halfL, frameH, -halfW},
		{halfL, frameH, -halfW},
		{halfL, frameH, halfW},
		{-halfL, frameH, halfW},
	}
	b.frame.addPolylineTube(corners, tubeR, 8, true)
	// Reinforced corner gusset blocks.
	for _, c := range corners {
		b.frame.addBox(c, mtrpVec3{tubeR * 3.0, tubeR * 2.6, tubeR * 3.0})
	}

	// Heavy folding leg frames with X-bracing and ground skids.
	legX := []float64{-halfL * 0.74, -halfL * 0.24, halfL * 0.24, halfL * 0.74}
	legR := tubeR * 0.85
	for _, x := range legX {
		topN := mtrpVec3{x, frameH, -halfW}
		topS := mtrpVec3{x, frameH, halfW}
		botN := mtrpVec3{x, legR, -halfW * 1.04}
		botS := mtrpVec3{x, legR, halfW * 1.04}
		b.frame.addTube(topN, botN, legR, legR, 6, true, true)
		b.frame.addTube(topS, botS, legR, legR, 6, true, true)
		// Cross-brace bar.
		b.frame.addTube(mtrpVec3{x, frameH * 0.36, -halfW * 1.02}, mtrpVec3{x, frameH * 0.36, halfW * 1.02}, legR*0.75, legR*0.75, 6, true, true)
		// Rubber foot pads.
		b.pole.addBox(mtrpVec3{x, 0.02 * scale, -halfW * 1.04}, mtrpVec3{0.10 * scale, 0.04 * scale, 0.12 * scale})
		b.pole.addBox(mtrpVec3{x, 0.02 * scale, halfW * 1.04}, mtrpVec3{0.10 * scale, 0.04 * scale, 0.12 * scale})
	}
	// Longitudinal ground skids connecting leg pairs.
	for _, sgn := range []float64{-1, 1} {
		z := sgn * halfW * 1.04
		b.frame.addTube(mtrpVec3{-halfL * 0.78, legR, z}, mtrpVec3{halfL * 0.78, legR, z}, legR*0.85, legR*0.85, 6, true, true)
		// Diagonal folding braces.
		b.frame.addTube(mtrpVec3{-halfL * 0.74, frameH * 0.55, z * 0.97}, mtrpVec3{-halfL * 0.24, legR * 2, z}, legR*0.65, legR*0.65, 6, true, true)
		b.frame.addTube(mtrpVec3{halfL * 0.74, frameH * 0.55, z * 0.97}, mtrpVec3{halfL * 0.24, legR * 2, z}, legR*0.65, legR*0.65, 6, true, true)
	}

	// Competition rectangular jump bed with center cross and landing zone box.
	matL := halfL - padW
	matW := halfW - padW
	matY := frameH - 0.008*scale
	b.mat.addBox(mtrpVec3{0, matY, 0}, mtrpVec3{matL * 2, 0.018 * scale, matW * 2})
	// Competition markings: center cross + inner landing box.
	markY := matY + 0.011*scale
	markH := 0.006 * scale
	markW := 0.045 * scale
	b.accent.addBox(mtrpVec3{0, markY, 0}, mtrpVec3{matL * 0.42, markH, markW})
	b.accent.addBox(mtrpVec3{0, markY, 0}, mtrpVec3{markW, markH, matW * 0.56})
	boxL := matL * 0.58
	boxW := matW * 0.58
	b.accent.addBox(mtrpVec3{0, markY, -boxW}, mtrpVec3{boxL * 2, markH, markW * 0.7})
	b.accent.addBox(mtrpVec3{0, markY, boxW}, mtrpVec3{boxL * 2, markH, markW * 0.7})
	b.accent.addBox(mtrpVec3{-boxL, markY, 0}, mtrpVec3{markW * 0.7, markH, boxW * 2})
	b.accent.addBox(mtrpVec3{boxL, markY, 0}, mtrpVec3{markW * 0.7, markH, boxW * 2})

	// Perimeter springs distributed proportionally along all four sides.
	perim := 4.0 * (matL + matW)
	nLong := int(math.Round(float64(cfg.springs) * (matL / (matL + matW)) * 0.5))
	if nLong < 2 {
		nLong = 2
	}
	nShort := (cfg.springs - 2*nLong) / 2
	if nShort < 2 {
		nShort = 2
	}
	_ = perim
	springY := frameH - 0.022*scale
	coilR := mtrpClamp(0.014*scale, 0.008, 0.024)
	wireR := coilR * 0.28
	for i := 0; i < nLong; i++ {
		t := (float64(i) + 0.5) / float64(nLong)
		x := -matL + t*2.0*matL
		for _, sgn := range []float64{-1, 1} {
			p0 := mtrpVec3{x, springY, sgn * matW}
			p1 := mtrpVec3{x, springY, sgn * (halfW - tubeR)}
			b.frame.addHelixSpring(p0, p1, coilR, wireR, 4, 4, b.rng.float64()*2*math.Pi)
		}
	}
	for i := 0; i < nShort; i++ {
		t := (float64(i) + 0.5) / float64(nShort)
		z := -matW + t*2.0*matW
		for _, sgn := range []float64{-1, 1} {
			p0 := mtrpVec3{sgn * matL, springY, z}
			p1 := mtrpVec3{sgn * (halfL - tubeR), springY, z}
			b.frame.addHelixSpring(p0, p1, coilR, wireR, 4, 4, b.rng.float64()*2*math.Pi)
		}
	}

	// Rectangular padded frame skirts.
	padH := 0.068 * scale
	padY := frameH + padH*0.35
	b.pad.addBox(mtrpVec3{0, padY, -(matW + padW*0.52)}, mtrpVec3{halfL*2 + padW*0.24, padH, padW * 1.12})
	b.pad.addBox(mtrpVec3{0, padY, matW + padW*0.52}, mtrpVec3{halfL*2 + padW*0.24, padH, padW * 1.12})
	b.pad.addBox(mtrpVec3{-(matL + padW*0.52), padY, 0}, mtrpVec3{padW * 1.12, padH, matW * 2.04})
	b.pad.addBox(mtrpVec3{matL + padW*0.52, padY, 0}, mtrpVec3{padW * 1.12, padH, matW * 2.04})

	// Dual end-deck competition safety mats at -X and +X.
	deckLen := 0.92 * scale
	deckThick := 0.22 * scale
	for _, sgn := range []float64{-1, 1} {
		deckX := sgn * (halfL + deckLen*0.52)
		// Steel support table under end deck.
		b.frame.addBox(mtrpVec3{deckX, frameH - 0.05*scale, 0}, mtrpVec3{deckLen * 0.94, 0.05 * scale, halfW * 1.92})
		for _, zs := range []float64{-0.88, 0.88} {
			legPos := mtrpVec3{sgn * (halfL + deckLen*0.86), 0, zs * halfW}
			b.frame.addTube(mtrpVec3{legPos.x, frameH - 0.05*scale, legPos.z}, mtrpVec3{legPos.x, legR, legPos.z}, legR*0.85, legR*0.85, 6, true, true)
			b.pole.addBox(mtrpVec3{legPos.x, 0.02 * scale, legPos.z}, mtrpVec3{0.10 * scale, 0.04 * scale, 0.10 * scale})
		}
		// Thick competition landing safety mat on top of end deck.
		b.pad.addBox(mtrpVec3{deckX, frameH + deckThick*0.48, 0}, mtrpVec3{deckLen, deckThick, halfW * 2.02})
		// Contrast edge handle stripe.
		b.accent.addBox(mtrpVec3{sgn * (halfL + deckLen*0.98), frameH + deckThick*0.48, 0}, mtrpVec3{0.03 * scale, deckThick * 0.35, halfW * 1.6})
	}

	// Optional side spotter safety net barriers along the long edges.
	if cfg.net {
		netH := 1.45 * scale
		postR := 0.026 * scale
		for _, sgn := range []float64{-1, 1} {
			z := sgn * (halfW + 0.06*scale)
			for _, x := range []float64{-halfL, 0, halfL} {
				b.pole.addTube(mtrpVec3{x, frameH, z}, mtrpVec3{x, frameH + netH, z}, postR, postR, 8, true, true)
			}
			b.pole.addTube(mtrpVec3{-halfL, frameH + netH, z}, mtrpVec3{halfL, frameH + netH, z}, postR*0.75, postR*0.75, 6, true, true)
			mtrpAddFlatNetPanel(b.net, mtrpVec3{-halfL, frameH + 0.06*scale, z}, mtrpVec3{halfL, frameH + netH, z}, 0, 12, 6, 0.008*scale)
		}
	}

	// Side access step ladder on +Z side.
	if cfg.ladder {
		mtrpAddHookLadder(b, halfW, frameH, 0.0, 2, scale)
	}
}

// mtrpBuildPark constructs an indoor trampoline-park modular 2x2 court bay with
// angled wall-jump bank, thick divider safety padding, perimeter containment net,
// and padded entry step deck.
func mtrpBuildPark(cfg mtrpConfig, b *mtrpBuilder) {
	r := cfg.radius
	scale := r / 2.20
	halfS := r
	deckH := mtrpClamp(0.95*scale, 0.55, 1.30)
	tubeR := mtrpClamp(0.032*scale, 0.018, 0.048)
	divW := 0.28 * scale

	// Industrial steel sub-frame grid (3x3 columns and perimeter/divider beams).
	xs := []float64{-halfS, 0, halfS}
	zs := []float64{-halfS, 0, halfS}
	for _, x := range xs {
		b.frame.addTube(mtrpVec3{x, deckH, -halfS}, mtrpVec3{x, deckH, halfS}, tubeR, tubeR, 6, true, true)
		for _, z := range zs {
			b.frame.addTube(mtrpVec3{x, deckH, z}, mtrpVec3{x, 0.02 * scale, z}, tubeR*0.95, tubeR*0.95, 6, true, true)
			b.pole.addBox(mtrpVec3{x, 0.02 * scale, z}, mtrpVec3{0.11 * scale, 0.04 * scale, 0.11 * scale})
		}
	}
	for _, z := range zs {
		b.frame.addTube(mtrpVec3{-halfS, deckH, z}, mtrpVec3{halfS, deckH, z}, tubeR, tubeR, 6, true, true)
	}
	// Cross-bracing under perimeter bays.
	b.frame.addTube(mtrpVec3{-halfS, deckH * 0.25, -halfS}, mtrpVec3{halfS, deckH * 0.25, -halfS}, tubeR*0.65, tubeR*0.65, 6, true, true)
	b.frame.addTube(mtrpVec3{-halfS, deckH * 0.25, halfS}, mtrpVec3{halfS, deckH * 0.25, halfS}, tubeR*0.65, tubeR*0.25+tubeR*0.40, 6, true, true)

	// 2x2 modular jump beds.
	cellSpan := halfS - divW*1.05
	springPerBed := cfg.springs / 4
	if springPerBed < 4 {
		springPerBed = 4
	}
	coilR := mtrpClamp(0.011*scale, 0.007, 0.020)
	wireR := coilR * 0.28
	for ix := 0; ix < 2; ix++ {
		for iz := 0; iz < 2; iz++ {
			cx := (float64(ix) - 0.5) * halfS
			cz := (float64(iz) - 0.5) * halfS
			bedHalf := cellSpan * 0.42
			b.mat.addBox(mtrpVec3{cx, deckH - 0.01*scale, cz}, mtrpVec3{bedHalf * 2, 0.018 * scale, bedHalf * 2})
			// Center cross marker on each bay.
			b.accent.addBox(mtrpVec3{cx, deckH + 0.002*scale, cz}, mtrpVec3{bedHalf * 0.45, 0.006 * scale, 0.04 * scale})
			b.accent.addBox(mtrpVec3{cx, deckH + 0.002*scale, cz}, mtrpVec3{0.04 * scale, 0.006 * scale, bedHalf * 0.45})

			// Radial perimeter springs inside each bay.
			perSide := springPerBed / 4
			if perSide < 2 {
				perSide = 2
			}
			gap := halfS*0.5 - bedHalf - divW*0.22
			for k := 0; k < perSide; k++ {
				t := (float64(k)+0.5)/float64(perSide)*2.0 - 1.0
				off := t * bedHalf * 0.84
				for _, sgn := range []float64{-1, 1} {
					b.frame.addHelixSpring(
						mtrpVec3{cx + off, deckH - 0.022*scale, cz + sgn*bedHalf},
						mtrpVec3{cx + off, deckH - 0.022*scale, cz + sgn*(bedHalf+gap)},
						coilR, wireR, 3, 4, b.rng.float64()*2*math.Pi,
					)
					b.frame.addHelixSpring(
						mtrpVec3{cx + sgn*bedHalf, deckH - 0.022*scale, cz + off},
						mtrpVec3{cx + sgn*(bedHalf+gap), deckH - 0.022*scale, cz + off},
						coilR, wireR, 3, 4, b.rng.float64()*2*math.Pi,
					)
				}
			}
		}
	}

	// Thick bright vinyl-padded divider walkways & outer bolsters.
	padH := 0.11 * scale
	padY := deckH + padH*0.38
	for _, x := range xs {
		b.pad.addBox(mtrpVec3{x, padY, 0}, mtrpVec3{divW, padH, halfS*2 + divW})
	}
	for _, z := range zs {
		b.pad.addBox(mtrpVec3{0, padY, z}, mtrpVec3{halfS*2 + divW, padH, divW})
	}
	// Outer side skirt panels enclosing the under-court pit.
	skirtH := deckH * 0.92
	b.pole.addBox(mtrpVec3{-halfS - divW*0.48, skirtH * 0.5, 0}, mtrpVec3{0.04 * scale, skirtH, halfS*2 + divW})
	b.pole.addBox(mtrpVec3{halfS + divW*0.48, skirtH * 0.5, 0}, mtrpVec3{0.04 * scale, skirtH, halfS*2 + divW})
	b.pole.addBox(mtrpVec3{0, skirtH * 0.5, -halfS - divW*0.48}, mtrpVec3{halfS*2 + divW, skirtH, 0.04 * scale})

	// Angled 45-degree wall-jump trampoline bank along the rear -Z edge.
	bankLen := 1.35 * scale
	ang := math.Pi / 4.0
	bankDirY := math.Sin(ang)
	bankDirZ := -math.Cos(ang)
	ux := mtrpVec3{1, 0, 0}
	uy := mtrpVec3{0, math.Cos(ang), math.Sin(ang)} // outward normal facing +Z/+Y
	uz := mtrpVec3{0, bankDirY, bankDirZ}           // along ramp up & back
	bankBase := mtrpVec3{0, deckH + 0.04*scale, -halfS - divW*0.25}
	bankCenter := bankBase.add(uz.mul(bankLen * 0.5))

	// Ramp jump mat & padded bolsters.
	b.mat.addOrientedBox(bankCenter, ux, uy, uz, mtrpVec3{halfS * 0.84, 0.018 * scale, bankLen * 0.42})
	b.pad.addOrientedBox(bankCenter.add(uz.mul(bankLen*0.46)), ux, uy, uz, mtrpVec3{halfS + divW*0.45, 0.06 * scale, 0.14 * scale})
	b.pad.addOrientedBox(bankCenter.add(ux.mul(-halfS*0.92)), ux, uy, uz, mtrpVec3{0.16 * scale, 0.06 * scale, bankLen * 0.50})
	b.pad.addOrientedBox(bankCenter.add(ux.mul(halfS*0.92)), ux, uy, uz, mtrpVec3{0.16 * scale, 0.06 * scale, bankLen * 0.50})
	b.accent.addOrientedBox(bankCenter.add(uy.mul(0.022*scale)), ux, uy, uz, mtrpVec3{halfS * 0.36, 0.006 * scale, 0.05 * scale})

	// Rear triangulated steel trusses supporting the angled bank.
	bankTopZ := bankBase.z + bankDirZ*bankLen
	bankTopY := bankBase.y + bankDirY*bankLen
	for _, x := range xs {
		pTop := mtrpVec3{x, bankTopY, bankTopZ}
		pFoot := mtrpVec3{x, 0.02 * scale, bankTopZ}
		pBase := mtrpVec3{x, deckH, -halfS}
		b.frame.addTube(pBase, pTop, tubeR*0.9, tubeR*0.9, 6, true, true)
		b.frame.addTube(pTop, pFoot, tubeR*0.9, tubeR*0.9, 6, true, true)
		b.frame.addTube(mtrpVec3{x, deckH * 0.4, -halfS}, mtrpVec3{x, deckH * 0.9, bankTopZ}, tubeR*0.7, tubeR*0.7, 6, true, true)
	}

	// Perimeter containment safety netting behind the wall-jump bank and sides.
	if cfg.net {
		netTopY := bankTopY + 1.35*scale
		postR := 0.028 * scale
		for _, x := range xs {
			b.pole.addTube(mtrpVec3{x, bankTopY, bankTopZ}, mtrpVec3{x, netTopY, bankTopZ}, postR, postR, 8, true, true)
		}
		b.pole.addTube(mtrpVec3{-halfS, netTopY, bankTopZ}, mtrpVec3{halfS, netTopY, bankTopZ}, postR*0.75, postR*0.75, 6, true, true)
		mtrpAddFlatNetPanel(b.net, mtrpVec3{-halfS, bankTopY + 0.05*scale, bankTopZ}, mtrpVec3{halfS, netTopY, bankTopZ}, 0, 14, 5, 0.008*scale)

		// Side safety walls along -X and +X.
		for _, sgn := range []float64{-1, 1} {
			sx := sgn * (halfS + divW*0.42)
			b.pole.addTube(mtrpVec3{sx, deckH, halfS}, mtrpVec3{sx, netTopY * 0.88, halfS}, postR, postR, 8, true, true)
			b.pole.addTube(mtrpVec3{sx, deckH, -halfS}, mtrpVec3{sx, netTopY * 0.88, -halfS}, postR, postR, 8, true, true)
			b.pole.addTube(mtrpVec3{sx, netTopY * 0.88, -halfS}, mtrpVec3{sx, netTopY * 0.88, halfS}, postR*0.75, postR*0.75, 6, true, true)
			mtrpAddFlatNetPanel(b.net, mtrpVec3{sx, deckH + 0.10*scale, -halfS}, mtrpVec3{sx, netTopY * 0.88, halfS}, 0, 12, 6, 0.008*scale)
		}
	}

	// Padded 2-tier entry step deck on +Z front edge.
	if cfg.ladder {
		stepW := halfS * 0.85
		stepD := 0.42 * scale
		h1 := deckH * 0.45
		h2 := deckH * 0.85
		b.pad.addBox(mtrpVec3{0, h2 * 0.5, halfS + divW*0.5 + stepD*0.5}, mtrpVec3{stepW, h2, stepD})
		b.pad.addBox(mtrpVec3{0, h1 * 0.5, halfS + divW*0.5 + stepD*1.5}, mtrpVec3{stepW, h1, stepD})
		b.accent.addBox(mtrpVec3{0, h2 + 0.008*scale, halfS + divW*0.5 + stepD*0.78}, mtrpVec3{stepW * 0.86, 0.014 * scale, 0.06 * scale})
		b.accent.addBox(mtrpVec3{0, h1 + 0.008*scale, halfS + divW*0.5 + stepD*1.78}, mtrpVec3{stepW * 0.86, 0.014 * scale, 0.06 * scale})
	}
}

// mtrpBuildRebounder constructs a compact octagonal indoor mini fitness trampoline
// with angled stability T-handlebar, rubber-tipped legs, and slim safety skirt.
func mtrpBuildRebounder(cfg mtrpConfig, b *mtrpBuilder) {
	r := cfg.radius
	scale := r / 0.55
	frameH := mtrpClamp(0.26*scale, 0.16, 0.55)
	tubeR := mtrpClamp(0.015*scale, 0.009, 0.032)
	padW := mtrpClamp(0.085*scale, 0.045, 0.18)
	matR := r - padW*0.78
	sides := 8
	angOff := math.Pi / 8.0

	// Compact octagonal tubular steel frame.
	ringPts := mtrpCirclePoints(r, frameH, sides, angOff)
	b.frame.addPolylineTube(ringPts, tubeR, 8, true)

	// 6 short slightly-splayed legs with rubber floor caps.
	legCount := 6
	legR := tubeR * 0.82
	for i := 0; i < legCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(legCount)
		top := mtrpVec3{r * 0.96 * math.Sin(ang), frameH, r * 0.96 * math.Cos(ang)}
		bot := mtrpVec3{r * 1.04 * math.Sin(ang), 0.025 * scale, r * 1.04 * math.Cos(ang)}
		b.frame.addTube(top, bot, legR, legR*0.92, 8, true, true)
		b.pole.addTube(bot, mtrpVec3{bot.x, 0, bot.z}, legR*1.28, legR*1.38, 8, true, true)
	}

	// Octagonal black fitness jump mat with center cross.
	mtrpAddRoundMat(b.mat, b.accent, matR, frameH-0.004*scale, 0.010*scale, sides)

	// Radial bungee/tension springs.
	springY := frameH - 0.010*scale
	coilR := mtrpClamp(0.007*scale, 0.004, 0.015)
	wireR := coilR * 0.30
	for i := 0; i < cfg.springs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(cfg.springs)
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		p0 := dir.mul(matR * 0.96).add(mtrpVec3{0, springY, 0})
		p1 := dir.mul(r * 0.94).add(mtrpVec3{0, springY, 0})
		b.frame.addHelixSpring(p0, p1, coilR, wireR, 3, 4, b.rng.float64()*2*math.Pi)
	}

	// Slim octagonal safety skirt pad.
	b.pad.addAnnularRing(matR-0.012*scale, r+0.022*scale, frameH-0.012*scale, frameH+0.024*scale, sides, 0.008*scale, angOff)

	// Angled stability T-handlebar mounted to rear frame legs (-Z side).
	barH := frameH + 0.88*scale
	barW := r * 0.82
	barR := tubeR * 0.88
	baseL := mtrpVec3{-r * 0.36, frameH, -r * 0.88}
	baseR := mtrpVec3{r * 0.36, frameH, -r * 0.88}
	midL := mtrpVec3{-r * 0.28, frameH + 0.25*scale, -r * 0.94}
	midR := mtrpVec3{r * 0.28, frameH + 0.25*scale, -r * 0.94}
	topC := mtrpVec3{0, barH, -r * 0.82}
	midC := mtrpVec3{0, frameH + 0.32*scale, -r * 0.92}

	b.frame.addPolylineTube([]mtrpVec3{baseL, midL, midC}, barR, 8, false)
	b.frame.addPolylineTube([]mtrpVec3{baseR, midR, midC}, barR, 8, false)
	b.frame.addTube(midC, topC, barR*1.05, barR*0.95, 8, true, true)
	// Height-adjustment collar on upright post.
	b.accent.addTube(midC.add(mtrpVec3{0, 0.22 * scale, 0.03 * scale}), midC.add(mtrpVec3{0, 0.28 * scale, 0.04 * scale}), barR*1.45, barR*1.45, 8, true, true)
	// Foam-padded horizontal handlebar grip.
	gripL := topC.add(mtrpVec3{-barW * 0.5, 0, 0})
	gripR := topC.add(mtrpVec3{barW * 0.5, 0, 0})
	b.frame.addTube(gripL, gripR, barR*0.90, barR*0.90, 8, true, true)
	b.pole.addTube(topC.add(mtrpVec3{-barW * 0.45, 0, 0}), topC.add(mtrpVec3{barW * 0.45, 0, 0}), barR*1.42, barR*1.42, 10, true, true)

	// Optional rear safety guard net skirt.
	if cfg.net {
		guardH := 0.48 * scale
		postAngs := []float64{-math.Pi * 0.72, -math.Pi * 0.5, math.Pi * 0.5, math.Pi * 0.72}
		prevTop := mtrpVec3{}
		for i, a := range postAngs {
			pBot := mtrpVec3{r * 1.02 * math.Sin(a), frameH, r * 1.02 * math.Cos(a)}
			pTop := mtrpVec3{r * 1.02 * math.Sin(a), frameH + guardH, r * 1.02 * math.Cos(a)}
			b.pole.addTube(pBot, pTop, tubeR*0.75, tubeR*0.75, 6, true, true)
			if i > 0 {
				b.pole.addTube(prevTop, pTop, tubeR*0.55, tubeR*0.55, 6, true, true)
				mtrpAddFlatNetPanel(b.net, mtrpVec3{prevTop.x, frameH + 0.02*scale, prevTop.z}, pTop, min(i-1, 1), 5, 3, 0.004*scale)
			}
			prevTop = pTop
		}
	}

	// Optional anti-slip entry footstep block at +Z.
	if cfg.ladder {
		stepH := frameH * 0.48
		b.pole.addBox(mtrpVec3{0, stepH * 0.5, r + 0.16*scale}, mtrpVec3{0.34 * scale, stepH, 0.22 * scale})
		b.accent.addBox(mtrpVec3{0, stepH + 0.005*scale, r + 0.16*scale}, mtrpVec3{0.28 * scale, 0.010 * scale, 0.16 * scale})
	}
}

// mtrpBuildWater constructs an inflatable floating lake/resort octagonal water
// trampoline with segmented PVC pontoon ring, laced jump mat, perimeter grab
// handles, optional splash net, and floating 3-rung boarding ladder.
func mtrpBuildWater(cfg mtrpConfig, b *mtrpBuilder) {
	r := cfg.radius
	scale := r / 2.10
	tubeR := mtrpClamp(0.32*scale, 0.16, 0.52)
	ringR := r - tubeR
	sides := 8
	angOff := math.Pi / 8.0

	// Large buoyant octagonal inflatable PVC pontoon tube resting on waterline y=0.
	pontoonPts := mtrpCirclePoints(ringR, tubeR, sides, angOff)
	b.pad.addPolylineTube(pontoonPts, tubeR, 14, true)

	// Dark welded rub-strake seam bands at each octagonal chamber joint.
	for i := 0; i < sides; i++ {
		p0 := pontoonPts[i]
		p1 := pontoonPts[(i+1)%sides]
		mid := p0.add(p1).mul(0.5)
		tangent := p1.sub(p0).norm()
		b.pole.addTube(mid.sub(tangent.mul(0.03*scale)), mid.add(tangent.mul(0.03*scale)), tubeR*1.03, tubeR*1.03, 12, false, false)
	}

	// Central octagonal jump mat suspended inside the pontoon.
	matR := ringR - tubeR*1.12
	matY := tubeR * 1.16
	mtrpAddRoundMat(b.mat, b.accent, matR, matY, 0.020*scale, sides)

	// Radial heavy-duty bungee anchor cords lacing mat to inner pontoon wall.
	cordR := mtrpClamp(0.009*scale, 0.005, 0.016)
	for i := 0; i < cfg.springs; i++ {
		ang := float64(i)*2.0*math.Pi/float64(cfg.springs) + (b.rng.float64()-0.5)*0.02
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		p0 := dir.mul(matR * 0.94).add(mtrpVec3{0, matY, 0})
		p1 := dir.mul(ringR - tubeR*0.86).add(mtrpVec3{0, tubeR * 1.24, 0})
		b.frame.addTube(p0, p1, cordR, cordR, 5, true, true)
	}

	// 8 molded PVC grab handles on top shoulders + 4 lower anchor D-rings.
	for i := 0; i < sides; i++ {
		ang := float64(i)*2.0*math.Pi/float64(sides) + angOff
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		tan := mtrpVec3{math.Cos(ang), 0, -math.Sin(ang)}
		hBase := dir.mul(ringR + tubeR*0.42).add(mtrpVec3{0, tubeR * 1.88, 0})
		pL := hBase.sub(tan.mul(0.14 * scale))
		pR := hBase.add(tan.mul(0.14 * scale))
		pMidL := pL.add(mtrpVec3{0, 0.06 * scale, 0})
		pMidR := pR.add(mtrpVec3{0, 0.06 * scale, 0})
		b.pole.addPolylineTube([]mtrpVec3{pL, pMidL, pMidR, pR}, 0.018*scale, 6, false)
		b.accent.addBox(hBase.add(mtrpVec3{0, -0.01 * scale, 0}), mtrpVec3{0.08 * scale, 0.025 * scale, 0.08 * scale})

		// Lower anchor tie-down D-rings on alternating vertices.
		if i%2 == 0 {
			aPos := dir.mul(ringR + tubeR*0.98).add(mtrpVec3{0, tubeR * 0.55, 0})
			b.frame.addBox(aPos, mtrpVec3{0.07 * scale, 0.07 * scale, 0.07 * scale})
		}
	}

	// Optional perimeter splash/safety net mounted on pontoon sleeves.
	if cfg.net {
		poleH := mtrpClamp(1.35*scale, 0.85, 1.90)
		mtrpAddPolygonEnclosure(b, ringR, matR, tubeR*1.92, poleH, sides, angOff)
	}

	// Floating 3-rung marine boarding ladder on +Z side.
	if cfg.ladder {
		ladW := 0.48 * scale
		railR := 0.016 * scale
		topZ := ringR + tubeR*0.68
		topY := tubeR * 1.72
		botZ := ringR + tubeR*1.45
		botY := 0.03 * scale
		for _, sx := range []float64{-0.5, 0.5} {
			x := sx * ladW
			b.frame.addPolylineTube([]mtrpVec3{
				{x, tubeR * 1.92, ringR},
				{x, topY, topZ},
				{x, botY, botZ},
			}, railR, 6, false)
		}
		for rIdx := 0; rIdx < 3; rIdx++ {
			t := float64(rIdx+1) / 4.0
			ry := topY + (botY-topY)*t
			rz := topZ + (botZ-topZ)*t
			b.accent.addTube(mtrpVec3{-ladW * 0.5, ry, rz}, mtrpVec3{ladW * 0.5, ry, rz}, 0.026*scale, 0.026*scale, 8, true, true)
		}
	}
}

// mtrpBuildOctagon constructs a heavy-duty octagonal backyard trampoline with
// 4 wide W-legs, octagonal jump bed, octagonal safety enclosure, 2-step ladder,
// and an inward-facing basketball hoop attachment.
func mtrpBuildOctagon(cfg mtrpConfig, b *mtrpBuilder) {
	r := cfg.radius
	scale := r / 2.00
	frameH := mtrpClamp(0.92*scale, 0.50, 1.35)
	tubeR := mtrpClamp(0.028*scale, 0.016, 0.046)
	padW := mtrpClamp(0.30*scale, 0.14, 0.48)
	matR := r - padW*0.78
	sides := 8
	angOff := math.Pi / 8.0

	// Heavy-duty octagonal tubular steel top rail.
	topRing := mtrpCirclePoints(r, frameH, sides, angOff)
	b.frame.addPolylineTube(topRing, tubeR, 8, true)

	// 4 heavy-duty W-legs anchored under alternating octagon faces.
	legR := tubeR * 0.90
	for i := 0; i < 4; i++ {
		idx0 := (i * 2) % sides
		idx1 := (i*2 + 1) % sides
		pTop0 := topRing[idx0]
		pTop1 := topRing[idx1]
		pMid0 := mtrpVec3{pTop0.x * 0.99, frameH * 0.58, pTop0.z * 0.99}
		pMid1 := mtrpVec3{pTop1.x * 0.99, frameH * 0.58, pTop1.z * 0.99}
		midTop := pTop0.add(pTop1).mul(0.5)
		pBot0 := mtrpVec3{pTop0.x*0.88 + midTop.x*0.14, legR, pTop0.z*0.88 + midTop.z*0.14}
		pBot1 := mtrpVec3{pTop1.x*0.88 + midTop.x*0.14, legR, pTop1.z*0.88 + midTop.z*0.14}
		pBotMid := mtrpVec3{midTop.x * 1.04, legR, midTop.z * 1.04}
		b.frame.addPolylineTube([]mtrpVec3{pTop0, pMid0, pBot0, pBotMid, pBot1, pMid1, pTop1}, legR, 6, false)
	}

	// Octagonal black jump mat with center cross.
	mtrpAddRoundMat(b.mat, b.accent, matR, frameH-0.008*scale, 0.016*scale, sides)

	// Radial coiled springs distributed around the 8 sides.
	springY := frameH - 0.022*scale
	coilR := mtrpClamp(0.013*scale, 0.008, 0.022)
	wireR := coilR * 0.28
	for i := 0; i < cfg.springs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(cfg.springs)
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		p0 := dir.mul(matR * 0.94).add(mtrpVec3{0, springY, 0})
		p1 := dir.mul(r * 0.93).add(mtrpVec3{0, springY, 0})
		b.frame.addHelixSpring(p0, p1, coilR, wireR, 4, 4, b.rng.float64()*2*math.Pi)
	}

	// Thick octagonal vinyl spring pad.
	b.pad.addAnnularRing(matR-0.025*scale, r+0.06*scale, frameH-0.014*scale, frameH+0.058*scale, sides, 0.018*scale, angOff)

	// Octagonal safety enclosure net & 8 foam-sleeved poles.
	poleH := mtrpClamp(1.90*scale, 1.05, 2.55)
	if cfg.net {
		mtrpAddPolygonEnclosure(b, r, matR, frameH, poleH, sides, angOff)
	}

	// Basketball hoop attachment mounted at the rear (-Z) side facing inward (+Z).
	mtrpAddBasketballHoop(b, r, frameH, poleH, scale, cfg.net)

	// 2-step steel access ladder on +Z front side.
	if cfg.ladder {
		mtrpAddHookLadder(b, r*math.Cos(angOff), frameH, 0.0, 2, scale)
	}
}

// -----------------------------------------------------------------------------
// Shared trampoline sub-assembly helpers
// -----------------------------------------------------------------------------

func mtrpAddRoundMat(matSub, accentSub *mtrpSubmesh, radius, y, thickness float64, segs int) {
	halfT := thickness * 0.5
	matSub.addDisk(radius, y+halfT, segs, true)
	matSub.addDisk(radius, y-halfT, segs, false)
	// Outer rim band of mat.
	matSub.addAnnularRing(radius*0.97, radius, y-halfT, y+halfT, segs, 0, 0)
	// Center cross target emblem on top of mat.
	crossLen := radius * 0.24
	crossW := mtrpClamp(radius*0.032, 0.016, 0.065)
	crossY := y + halfT + 0.003
	accentSub.addBox(mtrpVec3{0, crossY, 0}, mtrpVec3{crossLen * 2, 0.005, crossW})
	accentSub.addBox(mtrpVec3{0, crossY, 0}, mtrpVec3{crossW, 0.005, crossLen * 2})
}

func mtrpAddCurvedEnclosure(b *mtrpBuilder, frameR, matR, frameH, poleH float64, poleCount, ringSegs int, withDoor bool) {
	scale := frameR / 1.85
	poleR := mtrpClamp(0.022*scale, 0.013, 0.036)
	topR := matR + (frameR-matR)*0.22
	topY := frameH + poleH

	// Curved foam-sleeved enclosure poles.
	for i := 0; i < poleCount; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(poleCount)
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		pts := make([]mtrpVec3, 7)
		for k := 0; k < 7; k++ {
			t := float64(k) / 6.0
			bow := math.Sin(t*math.Pi) * 0.14 * scale
			rad := frameR*(1-t) + topR*t + bow
			y := frameH - 0.18*scale*(1-t) + (poleH+0.18*scale)*t
			pts[k] = dir.mul(rad).add(mtrpVec3{0, y, 0})
		}
		b.pole.addPolylineTube(pts, poleR, 8, false)
		// Top protective cap.
		b.accent.addTube(pts[len(pts)-1], pts[len(pts)-1].add(mtrpVec3{0, 0.04 * scale, 0}), poleR*1.15, poleR*0.65, 8, true, true)
	}

	// Top tension ring.
	topRing := mtrpCirclePoints(topR, topY, ringSegs, 0)
	b.pole.addPolylineTube(topRing, poleR*0.62, 6, true)

	// Mesh enclosure net wall: vertical ribs + horizontal bands.
	netBotR := matR + 0.03*scale
	netBotY := frameH + 0.04*scale
	ribR := mtrpClamp(0.005*scale, 0.003, 0.010)
	vertRibs := 24
	for i := 0; i < vertRibs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(vertRibs)
		dir := mtrpVec3{math.Sin(ang), 0, math.Cos(ang)}
		p0 := dir.mul(netBotR).add(mtrpVec3{0, netBotY, 0})
		pMid := dir.mul((netBotR+topR)*0.5 + 0.05*scale).add(mtrpVec3{0, (netBotY + topY) * 0.5, 0})
		p1 := dir.mul(topR).add(mtrpVec3{0, topY, 0})
		b.net.addPolylineTube([]mtrpVec3{p0, pMid, p1}, ribR, 4, false)
	}
	horizBands := 6
	for h := 1; h < horizBands; h++ {
		t := float64(h) / float64(horizBands)
		bow := math.Sin(t*math.Pi) * 0.05 * scale
		rad := netBotR*(1-t) + topR*t + bow
		y := netBotY*(1-t) + topY*t
		bandPts := mtrpCirclePoints(rad, y, ringSegs, 0)
		b.net.addPolylineTube(bandPts, ribR, 4, true)
	}

	// Arched zippered doorway highlight on +Z side (angle = 0).
	if withDoor {
		doorHalfAng := 0.24
		doorPts := make([]mtrpVec3, 9)
		for k := 0; k < 9; k++ {
			u := float64(k)/8.0*2.0 - 1.0 // -1..1
			ang := u * doorHalfAng
			hFrac := math.Sqrt(math.Max(0, 1.0-u*u)) * 0.72
			y := netBotY + (topY-netBotY)*hFrac
			rad := netBotR*(1-hFrac) + topR*hFrac + 0.015*scale
			doorPts[k] = mtrpVec3{rad * math.Sin(ang), y, rad * math.Cos(ang)}
		}
		b.accent.addPolylineTube(doorPts, ribR*2.1, 6, false)
	}
}

func mtrpAddPolygonEnclosure(b *mtrpBuilder, frameR, matR, baseY, poleH float64, sides int, angOff float64) {
	scale := frameR / 2.00
	poleR := mtrpClamp(0.022*scale, 0.013, 0.036)
	topY := baseY + poleH
	topR := frameR * 0.96
	botR := matR + (frameR-matR)*0.35

	topPts := mtrpCirclePoints(topR, topY, sides, angOff)
	botPts := mtrpCirclePoints(botR, baseY+0.04*scale, sides, angOff)
	framePts := mtrpCirclePoints(frameR, baseY, sides, angOff)

	for i := 0; i < sides; i++ {
		b.pole.addTube(framePts[i].add(mtrpVec3{0, -0.06 * scale, 0}), topPts[i], poleR, poleR*0.92, 8, true, true)
		b.accent.addTube(topPts[i], topPts[i].add(mtrpVec3{0, 0.035 * scale, 0}), poleR*1.12, poleR*0.65, 8, true, true)
		next := (i + 1) % sides
		mtrpAddFlatNetPanel(b.net, botPts[i], topPts[next], 0, 4, 5, mtrpClamp(0.005*scale, 0.003, 0.009))
	}
	b.pole.addPolylineTube(topPts, poleR*0.65, 6, true)
}

func mtrpAddFlatNetPanel(sub *mtrpSubmesh, pMin, pMax mtrpVec3, firstCol, cols, rows int, ribR float64) {
	// Vertical ribs spanning horizontally from (pMin.x, pMin.z) to (pMax.x, pMax.z), from firstCol on: a panel that carries on from another leaves the rib they share to it.
	for c := firstCol; c <= cols; c++ {
		t := float64(c) / float64(cols)
		x := pMin.x + (pMax.x-pMin.x)*t
		z := pMin.z + (pMax.z-pMin.z)*t
		sub.addTube(mtrpVec3{x, pMin.y, z}, mtrpVec3{x, pMax.y, z}, ribR, ribR, 4, false, false)
	}
	// Horizontal ribs spanning vertically from pMin.y to pMax.y.
	for r := 0; r <= rows; r++ {
		t := float64(r) / float64(rows)
		y := pMin.y + (pMax.y-pMin.y)*t
		sub.addTube(mtrpVec3{pMin.x, y, pMin.z}, mtrpVec3{pMax.x, y, pMax.z}, ribR, ribR, 4, false, false)
	}
}

func mtrpAddHookLadder(b *mtrpBuilder, edgeZ, frameH, xCenter float64, steps int, scale float64) {
	ladW := mtrpClamp(0.42*scale, 0.24, 0.62)
	railR := mtrpClamp(0.015*scale, 0.009, 0.025)
	leanZ := frameH * 0.42

	for _, sx := range []float64{-0.5, 0.5} {
		x := xCenter + sx*ladW
		pts := []mtrpVec3{
			{x, frameH - 0.02*scale, edgeZ - 0.08*scale},
			{x, frameH + 0.07*scale, edgeZ - 0.02*scale},
			{x, frameH + 0.06*scale, edgeZ + 0.08*scale},
			{x, railR, edgeZ + leanZ},
		}
		b.frame.addPolylineTube(pts, railR, 6, false)
	}

	for s := 1; s <= steps; s++ {
		t := float64(s) / float64(steps+1)
		sy := frameH * (1.0 - t)
		sz := edgeZ + 0.08*scale + (leanZ-0.08*scale)*t
		b.accent.addBox(mtrpVec3{xCenter, sy, sz}, mtrpVec3{ladW * 0.96, 0.026 * scale, 0.085 * scale})
	}
}

func mtrpAddBasketballHoop(b *mtrpBuilder, r, frameH, poleH, scale float64, hasNet bool) {
	postZ := -r * 0.94
	hoopY := frameH + poleH*0.86
	postR := 0.028 * scale

	// Dedicated rear support mast if enclosure net is disabled, or reinforcing clamp if enabled.
	if !hasNet {
		b.frame.addTube(mtrpVec3{0, frameH, postZ}, mtrpVec3{0, hoopY + 0.32*scale, postZ}, postR, postR*0.92, 8, true, true)
	} else {
		b.frame.addTube(mtrpVec3{0, hoopY - 0.18*scale, postZ}, mtrpVec3{0, hoopY + 0.34*scale, postZ}, postR*1.05, postR*0.95, 8, true, true)
	}

	// Horizontal support arm extending slightly inward (+Z) toward the jump mat.
	boardZ := postZ + 0.22*scale
	b.frame.addTube(mtrpVec3{0, hoopY + 0.12*scale, postZ}, mtrpVec3{0, hoopY + 0.12*scale, boardZ - 0.02*scale}, postR*0.8, postR*0.8, 6, true, true)

	// Rectangular backboard + shooter's square trim.
	boardW := 0.78 * scale
	boardH := 0.54 * scale
	b.pole.addBox(mtrpVec3{0, hoopY + 0.16*scale, boardZ}, mtrpVec3{boardW, boardH, 0.032 * scale})
	// Shooter's square outline in accent color.
	sqW := 0.28 * scale
	sqH := 0.22 * scale
	sqY := hoopY + 0.08*scale
	sqZ := boardZ + 0.019*scale
	trimT := 0.020 * scale
	b.accent.addBox(mtrpVec3{0, sqY + sqH*0.5, sqZ}, mtrpVec3{sqW, trimT, 0.008 * scale})
	b.accent.addBox(mtrpVec3{0, sqY - sqH*0.5, sqZ}, mtrpVec3{sqW, trimT, 0.008 * scale})
	b.accent.addBox(mtrpVec3{-sqW * 0.5, sqY, sqZ}, mtrpVec3{trimT, sqH, 0.008 * scale})
	b.accent.addBox(mtrpVec3{sqW * 0.5, sqY, sqZ}, mtrpVec3{trimT, sqH, 0.008 * scale})

	// Steel basketball rim facing inward (+Z).
	rimR := 0.19 * scale
	rimCenter := mtrpVec3{0, hoopY - 0.02*scale, boardZ + rimR + 0.05*scale}
	rimPts := make([]mtrpVec3, 16)
	for i := 0; i < 16; i++ {
		ang := float64(i) * 2.0 * math.Pi / 16.0
		rimPts[i] = rimCenter.add(mtrpVec3{rimR * math.Cos(ang), 0, rimR * math.Sin(ang)})
	}
	b.accent.addPolylineTube(rimPts, 0.012*scale, 6, true)
	b.accent.addBox(mtrpVec3{0, hoopY - 0.02*scale, boardZ + 0.035*scale}, mtrpVec3{0.09 * scale, 0.06 * scale, 0.06 * scale})

	// Tapered basketball net hanging below rim.
	netDrop := 0.34 * scale
	netSegs := 8
	for i := 0; i < netSegs; i++ {
		ang0 := float64(i) * 2.0 * math.Pi / float64(netSegs)
		ang1 := float64(i+1) * 2.0 * math.Pi / float64(netSegs)
		pTop := rimCenter.add(mtrpVec3{rimR * 0.96 * math.Cos(ang0), 0, rimR * 0.96 * math.Sin(ang0)})
		pBot := rimCenter.add(mtrpVec3{rimR * 0.62 * math.Cos((ang0+ang1)*0.5), -netDrop, rimR * 0.62 * math.Sin((ang0+ang1)*0.5)})
		pTopNext := rimCenter.add(mtrpVec3{rimR * 0.96 * math.Cos(ang1), 0, rimR * 0.96 * math.Sin(ang1)})
		b.net.addTube(pTop, pBot, 0.004*scale, 0.004*scale, 4, false, false)
		b.net.addTube(pTopNext, pBot, 0.004*scale, 0.004*scale, 4, false, false)
	}
}

// -----------------------------------------------------------------------------
// Geometry & math helpers (all prefixed with mtrp)
// -----------------------------------------------------------------------------

type mtrpVec3 struct {
	x, y, z float64
}

func (v mtrpVec3) add(o mtrpVec3) mtrpVec3 { return mtrpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mtrpVec3) sub(o mtrpVec3) mtrpVec3 { return mtrpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mtrpVec3) mul(s float64) mtrpVec3  { return mtrpVec3{v.x * s, v.y * s, v.z * s} }
func (v mtrpVec3) dot(o mtrpVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mtrpVec3) cross(o mtrpVec3) mtrpVec3 {
	return mtrpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mtrpVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mtrpVec3) norm() mtrpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mtrpVec3{0, 1, 0}
	}
	return mtrpVec3{v.x / l, v.y / l, v.z / l}
}

type mtrpRNG struct {
	state uint64
}

func mtrpNewRNG(seed int64) *mtrpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtrpRNG{state: s}
}

func (r *mtrpRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mtrpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtrpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mtrpCirclePoints(radius, y float64, segs int, angleOffset float64) []mtrpVec3 {
	pts := make([]mtrpVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i)*2.0*math.Pi/float64(segs) + angleOffset
		pts[i] = mtrpVec3{radius * math.Sin(ang), y, radius * math.Cos(ang)}
	}
	return pts
}

func mtrpBasisFromDir(dir mtrpVec3) (mtrpVec3, mtrpVec3) {
	up := mtrpVec3{0, 1, 0}
	if math.Abs(dir.dot(up)) > 0.92 {
		up = mtrpVec3{1, 0, 0}
	}
	u := up.cross(dir).norm()
	v := dir.cross(u).norm()
	return u, v
}

type mtrpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrpSubmesh) addVertex(p, n mtrpVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtrpSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mtrpSubmesh) addBox(center, size mtrpVec3) {
	m.addOrientedBox(center, mtrpVec3{1, 0, 0}, mtrpVec3{0, 1, 0}, mtrpVec3{0, 0, 1}, size.mul(0.5))
}

func (m *mtrpSubmesh) addOrientedBox(center, ux, uy, uz, half mtrpVec3) {
	if half.x <= 1e-6 || half.y <= 1e-6 || half.z <= 1e-6 {
		return
	}
	ux = ux.norm()
	uy = uy.norm()
	uz = uz.norm()

	faces := []struct {
		n      mtrpVec3
		du, dv mtrpVec3
		d      float64
	}{
		{ux, uz.mul(-half.z), uy.mul(half.y), half.x},
		{ux.mul(-1), uz.mul(half.z), uy.mul(half.y), half.x},
		{uy, ux.mul(half.x), uz.mul(-half.z), half.y},
		{uy.mul(-1), ux.mul(half.x), uz.mul(half.z), half.y},
		{uz, ux.mul(half.x), uy.mul(half.y), half.z},
		{uz.mul(-1), ux.mul(-half.x), uy.mul(half.y), half.z},
	}

	for _, f := range faces {
		fc := center.add(f.n.mul(f.d))
		v0 := m.addVertex(fc.sub(f.du).sub(f.dv), f.n, 0, 0)
		v1 := m.addVertex(fc.add(f.du).sub(f.dv), f.n, 1, 0)
		v2 := m.addVertex(fc.add(f.du).add(f.dv), f.n, 1, 1)
		v3 := m.addVertex(fc.sub(f.du).add(f.dv), f.n, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	}
}

func (m *mtrpSubmesh) addTube(p0, p1 mtrpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := diff.mul(1.0 / length)
	u, v := mtrpBasisFromDir(dir)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		pos0 := p0.add(radial.mul(r0))
		pos1 := p1.add(radial.mul(r1))
		m.addVertex(pos0, radial, frac, 0)
		m.addVertex(pos1, radial, frac, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addQuad(i0, i2, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.mul(-1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p0.add(u.mul(ca * r0)).add(v.mul(sa * r0))
			m.addVertex(pos, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p1.add(u.mul(ca * r1)).add(v.mul(sa * r1))
			m.addVertex(pos, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (m *mtrpSubmesh) addPolylineTube(pts []mtrpVec3, radius float64, segs int, closed bool) {
	n := len(pts)
	if n < 2 || radius <= 1e-6 || segs < 3 {
		return
	}
	count := n - 1
	if closed {
		count = n
	}
	for i := 0; i < count; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		capStart := !closed && i == 0
		capEnd := !closed && i == count-1
		m.addTube(p0, p1, radius, radius, segs, capStart, capEnd)
	}
}

func (m *mtrpSubmesh) addDisk(radius, y float64, segs int, up bool) {
	if radius <= 1e-6 || segs < 3 {
		return
	}
	normal := mtrpVec3{0, 1, 0}
	if !up {
		normal = mtrpVec3{0, -1, 0}
	}
	center := m.addVertex(mtrpVec3{0, y, 0}, normal, 0.5, 0.5)
	start := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		sx, cz := math.Sin(ang), math.Cos(ang)
		m.addVertex(mtrpVec3{radius * sx, y, radius * cz}, normal, 0.5+0.5*sx, 0.5+0.5*cz)
	}
	for i := 0; i < segs; i++ {
		a := start + uint32(i)
		b := start + uint32(i+1)
		if up {
			m.addTri(center, a, b)
		} else {
			m.addTri(center, b, a)
		}
	}
}

func (m *mtrpSubmesh) addAnnularRing(innerR, outerR, yBot, yTop float64, segs int, bevel, angleOffset float64) {
	if outerR <= innerR+1e-6 || yTop <= yBot+1e-6 || segs < 3 {
		return
	}
	b := mtrpClamp(bevel, 0, math.Min((outerR-innerR)*0.25, (yTop-yBot)*0.35))
	profile := [][2]float64{
		{innerR, yBot},
		{outerR, yBot},
		{outerR, yTop - b},
		{outerR - b, yTop},
		{innerR + b, yTop},
		{innerR, yTop - b},
	}
	pCount := len(profile)

	for i := 0; i < segs; i++ {
		a0 := float64(i)*2.0*math.Pi/float64(segs) + angleOffset
		a1 := float64(i+1)*2.0*math.Pi/float64(segs) + angleOffset
		s0, c0 := math.Sin(a0), math.Cos(a0)
		s1, c1 := math.Sin(a1), math.Cos(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		for p := 0; p < pCount; p++ {
			pn := (p + 1) % pCount
			rA, yA := profile[p][0], profile[p][1]
			rB, yB := profile[pn][0], profile[pn][1]
			if math.Abs(rB-rA) < 1e-6 && math.Abs(yB-yA) < 1e-6 {
				continue
			}
			v0 := mtrpVec3{rA * s0, yA, rA * c0}
			v1 := mtrpVec3{rA * s1, yA, rA * c1}
			v2 := mtrpVec3{rB * s1, yB, rB * c1}
			v3 := mtrpVec3{rB * s0, yB, rB * c0}
			n := v1.sub(v0).cross(v3.sub(v0)).norm()
			// Ensure outward orientation relative to ring centroid.
			mid := v0.add(v1).add(v2).add(v3).mul(0.25)
			ringMid := mtrpVec3{(innerR + outerR) * 0.5 * math.Sin((a0+a1)*0.5), (yBot + yTop) * 0.5, (innerR + outerR) * 0.5 * math.Cos((a0+a1)*0.5)}
			if n.dot(mid.sub(ringMid)) < 0 {
				n = n.mul(-1)
				idx0 := m.addVertex(v0, n, u0, float64(p)/float64(pCount))
				idx1 := m.addVertex(v3, n, u0, float64(p+1)/float64(pCount))
				idx2 := m.addVertex(v2, n, u1, float64(p+1)/float64(pCount))
				idx3 := m.addVertex(v1, n, u1, float64(p)/float64(pCount))
				m.addQuad(idx0, idx1, idx2, idx3)
			} else {
				idx0 := m.addVertex(v0, n, u0, float64(p)/float64(pCount))
				idx1 := m.addVertex(v1, n, u1, float64(p)/float64(pCount))
				idx2 := m.addVertex(v2, n, u1, float64(p+1)/float64(pCount))
				idx3 := m.addVertex(v3, n, u0, float64(p+1)/float64(pCount))
				m.addQuad(idx0, idx1, idx2, idx3)
			}
		}
	}
}

func (m *mtrpSubmesh) addHelixSpring(p0, p1 mtrpVec3, coilR, wireR float64, coils, segs int, phase float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-5 || coils < 1 {
		return
	}
	dir := diff.mul(1.0 / length)
	u, v := mtrpBasisFromDir(dir)

	steps := coils * 5
	pts := make([]mtrpVec3, 0, steps+3)
	pts = append(pts, p0)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		along := 0.10 + 0.80*t
		ang := phase + t*float64(coils)*2.0*math.Pi
		offset := u.mul(math.Cos(ang) * coilR).add(v.mul(math.Sin(ang) * coilR))
		pts = append(pts, p0.add(dir.mul(length*along)).add(offset))
	}
	pts = append(pts, p1)
	m.addPolylineTube(pts, wireR, segs, false)
}

func mtrpGroundSubmeshes(subs []*mtrpSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

func mtrpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mtrpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-trampoline-*.tmp")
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
