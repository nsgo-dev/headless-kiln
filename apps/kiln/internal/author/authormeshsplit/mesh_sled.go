package authormeshsplit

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
	msledDefaultPreset      = "flyer"
	msledDefaultLength      = 1.35
	msledDefaultWidth       = 0.54
	msledDefaultHeight      = 0.24
	msledDefaultSlats       = 5
	msledDefaultCurlRadius  = 0.12
	msledDefaultCargo       = true
	msledDefaultSegments    = 16
	msledDefaultSeed        = int64(1)
	msledDefaultWoodColor   = "#c68b4a"
	msledDefaultSteelColor  = "#c8cfd6"
	msledDefaultRopeColor   = "#b89c6f"
	msledDefaultAccentColor = "#b82924"

	msledMinSlats    = 3
	msledMaxSlats    = 12
	msledMinSegments = 6
	msledMaxSegments = 48
)

// MeshSledOptions configures BuildMeshSled and WriteMeshSledGLB.
type MeshSledOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	Slats       int
	CurlRadius  float64
	Cargo       bool
	Segments    int
	Seed        int64
	WoodColor   string
	SteelColor  string
	RopeColor   string
	AccentColor string
}

// DefaultMeshSledOptions returns the default procedural snow sled generator options.
func DefaultMeshSledOptions() MeshSledOptions {
	return MeshSledOptions{
		Preset:      msledDefaultPreset,
		Length:      msledDefaultLength,
		Width:       msledDefaultWidth,
		Height:      msledDefaultHeight,
		Slats:       msledDefaultSlats,
		CurlRadius:  msledDefaultCurlRadius,
		Cargo:       msledDefaultCargo,
		Segments:    msledDefaultSegments,
		Seed:        msledDefaultSeed,
		WoodColor:   msledDefaultWoodColor,
		SteelColor:  msledDefaultSteelColor,
		RopeColor:   msledDefaultRopeColor,
		AccentColor: msledDefaultAccentColor,
	}
}

// MeshSledReport summarizes a BuildMeshSled or WriteMeshSledGLB run.
type MeshSledReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	Slats      int        `json:"slats"`
	CurlRadius float64    `json:"curlRadius"`
	Cargo      bool       `json:"cargo"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type msledNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	slats       int
	curlRadius  float64
	cargo       bool
	segments    int
	seed        int64
	woodColor   [3]float64
	steelColor  [3]float64
	ropeColor   [3]float64
	accentColor [3]float64
}

func msledNormalizeOptions(opts MeshSledOptions) (msledNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msledDefaultPreset
	}
	switch preset {
	case "flyer", "toboggan", "skeleton", "snowracer", "pulk":
	default:
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: unsupported preset %q (want flyer, toboggan, skeleton, snowracer, or pulk)", opts.Preset)
	}

	if !msledIsFinite(opts.Length) || opts.Length <= 0 {
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: length must be finite and > 0, got %v", opts.Length)
	}
	if !msledIsFinite(opts.Width) || opts.Width <= 0 {
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: width must be finite and > 0, got %v", opts.Width)
	}
	if !msledIsFinite(opts.Height) || opts.Height <= 0 {
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Slats < msledMinSlats || opts.Slats > msledMaxSlats {
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: slats must be in [%d, %d], got %d", msledMinSlats, msledMaxSlats, opts.Slats)
	}
	if !msledIsFinite(opts.CurlRadius) || opts.CurlRadius <= 0 {
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: curl-radius must be finite and > 0, got %v", opts.CurlRadius)
	}
	if opts.Segments < msledMinSegments || opts.Segments > msledMaxSegments {
		return msledNormalizedOpts{}, fmt.Errorf("gen mesh sled: segments must be in [%d, %d], got %d", msledMinSegments, msledMaxSegments, opts.Segments)
	}

	woodColor, err := msledParseColorOrDefault(opts.WoodColor, msledDefaultWoodColor, "wood-color")
	if err != nil {
		return msledNormalizedOpts{}, err
	}
	steelColor, err := msledParseColorOrDefault(opts.SteelColor, msledDefaultSteelColor, "steel-color")
	if err != nil {
		return msledNormalizedOpts{}, err
	}
	ropeColor, err := msledParseColorOrDefault(opts.RopeColor, msledDefaultRopeColor, "rope-color")
	if err != nil {
		return msledNormalizedOpts{}, err
	}
	accentColor, err := msledParseColorOrDefault(opts.AccentColor, msledDefaultAccentColor, "accent-color")
	if err != nil {
		return msledNormalizedOpts{}, err
	}

	return msledNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		slats:       opts.Slats,
		curlRadius:  opts.CurlRadius,
		cargo:       opts.Cargo,
		segments:    opts.Segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		steelColor:  steelColor,
		ropeColor:   ropeColor,
		accentColor: accentColor,
	}, nil
}

func msledParseColorOrDefault(raw, def, label string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = def
	}
	c, err := msledParseHexRGBLinear(s)
	if err != nil {
		return [3]float64{}, diag.Usagef("-%s: %v", label, err)
	}
	return c, nil
}

// BuildMeshSled constructs a deterministic procedural winter snow sled GLB model.
func BuildMeshSled(opts MeshSledOptions) (*scenemodel.Built, MeshSledReport, error) {
	cfg, err := msledNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSledReport{}, err
	}

	body := &msledSubmesh{}
	steel := &msledSubmesh{}
	rope := &msledSubmesh{}
	accent := &msledSubmesh{}
	rng := msledNewRNG(cfg.seed)

	switch cfg.preset {
	case "flyer":
		msledBuildFlyer(cfg, rng, body, steel, rope, accent)
	case "toboggan":
		msledBuildToboggan(cfg, rng, body, steel, rope, accent)
	case "skeleton":
		msledBuildSkeleton(cfg, rng, body, steel, rope, accent)
	case "snowracer":
		msledBuildSnowracer(cfg, rng, body, steel, rope, accent)
	case "pulk":
		msledBuildPulk(cfg, rng, body, steel, rope, accent)
	}

	// Ground all submeshes so the lowest contact point rests cleanly at Y = 0.
	msledGroundSubmeshes(body, steel, rope, accent)

	bodyRough, bodyMetal := float32(0.42), float32(0.04)
	steelRough, steelMetal := float32(0.24), float32(0.88)
	ropeRough, ropeMetal := float32(0.86), float32(0.0)
	accentRough, accentMetal := float32(0.38), float32(0.32)

	switch cfg.preset {
	case "toboggan":
		bodyRough, bodyMetal = 0.46, 0.02
		accentRough, accentMetal = 0.78, 0.0
	case "skeleton":
		bodyRough, bodyMetal = 0.28, 0.18
		steelRough, steelMetal = 0.16, 0.94
		accentRough, accentMetal = 0.55, 0.05
	case "snowracer":
		bodyRough, bodyMetal = 0.32, 0.06
		accentRough, accentMetal = 0.34, 0.08
	case "pulk":
		bodyRough, bodyMetal = 0.36, 0.05
		accentRough, accentMetal = 0.44, 0.08
	}

	type matSpec struct {
		name  string
		sub   *msledSubmesh
		color [3]float64
		rough float32
		metal float32
	}
	specs := []matSpec{
		{"sled_body", body, cfg.woodColor, bodyRough, bodyMetal},
		{"sled_steel", steel, cfg.steelColor, steelRough, steelMetal},
		{"sled_rope", rope, cfg.ropeColor, ropeRough, ropeMetal},
		{"sled_accent", accent, cfg.accentColor, accentRough, accentMetal},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sp.name,
				BaseColor: math3d.Vec4{
					X: float32(sp.color[0]),
					Y: float32(sp.color[1]),
					Z: float32(sp.color[2]),
					W: 1.0,
				},
				Roughness: sp.rough,
				Metallic:  sp.metal,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sled")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSledReport{}, fmt.Errorf("gen mesh sled: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sled": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sled",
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

	rep := MeshSledReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		Slats:      cfg.slats,
		CurlRadius: cfg.curlRadius,
		Cargo:      cfg.cargo,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  msledCleanVec3(bMin),
		BoundsMax:  msledCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSledGLB generates a procedural snow sled and writes it atomically to outPath.
func WriteMeshSledGLB(outPath string, opts MeshSledOptions) (MeshSledReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSledReport{}, errors.New("gen mesh sled: output path is required")
	}

	built, rep, err := BuildMeshSled(opts)
	if err != nil {
		return MeshSledReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSledReport{}, fmt.Errorf("gen mesh sled: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSledReport{}, fmt.Errorf("gen mesh sled: mkdir: %w", err)
	}
	if err := msledWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSledReport{}, fmt.Errorf("gen mesh sled: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// msledBuildFlyer builds a classic Flexible-Flyer steerable wooden snow sled.
func msledBuildFlyer(cfg msledNormalizedOpts, rng *msledRNG, body, steel, rope, accent *msledSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	curlR := msledClamp(cfg.curlRadius, 0.04, math.Min(H*0.58, L*0.20))

	runnerX := W * 0.41
	runnerThick := math.Max(0.012, W*0.026)
	runnerHeight := math.Max(0.016, H*0.085)
	deckY := H * 0.74
	slatThick := math.Max(0.014, H*0.068)

	// 1. Twin curved steel runners with upturned front tips.
	zRear := -0.47 * L
	zFlatFront := 0.25 * L
	arcSteps := msledMaxInt(8, segs)
	for _, side := range []float64{-1, 1} {
		rx := side * runnerX
		pts := make([]msledVec3, 0, arcSteps+4)
		pts = append(pts,
			msledVec3{rx, runnerHeight * 0.5, zRear},
			msledVec3{rx, runnerHeight * 0.5, 0},
			msledVec3{rx, runnerHeight * 0.5, zFlatFront},
		)
		// Smooth upward curl at the front nose, angling slightly inward near the steering tip.
		for i := 1; i <= arcSteps; i++ {
			t := float64(i) / float64(arcSteps)
			ang := t * (math.Pi * 0.62)
			py := runnerHeight*0.5 + curlR*(1-math.Cos(ang))
			pz := zFlatFront + curlR*math.Sin(ang)
			px := rx * (1.0 - 0.14*t*t)
			pts = append(pts, msledVec3{px, py, pz})
		}
		// Steel T-runner blade and bottom keel strip.
		msledAddStrip(steel, pts, runnerThick, runnerHeight, msledVec3{0, 1, 0})
		msledAddTube(steel, pts, runnerThick*0.42, msledMaxInt(6, segs/2), true)
	}

	// 2. Red-painted arched steel knees & cross-braces connecting runners to deck.
	kneeZ := []float64{-0.33 * L, -0.04 * L, 0.23 * L}
	kneeTubeR := math.Max(0.009, W*0.018)
	for _, kz := range kneeZ {
		// Left and right arched knees rising from runner to deck cross-bar.
		archPts := make([]msledVec3, 0, 9)
		archPts = append(archPts,
			msledVec3{-runnerX, runnerHeight * 0.8, kz},
			msledVec3{-runnerX * 0.94, deckY * 0.55, kz},
			msledVec3{-runnerX * 0.78, deckY - slatThick*0.8, kz},
			msledVec3{-runnerX * 0.38, deckY - slatThick*0.65, kz},
			msledVec3{0, deckY - slatThick*0.60, kz},
			msledVec3{runnerX * 0.38, deckY - slatThick*0.65, kz},
			msledVec3{runnerX * 0.78, deckY - slatThick*0.8, kz},
			msledVec3{runnerX * 0.94, deckY * 0.55, kz},
			msledVec3{runnerX, runnerHeight * 0.8, kz},
		)
		msledAddTube(accent, archPts, kneeTubeR, msledMaxInt(6, segs/2), true)

		// Foot mounting brackets on runners.
		for _, side := range []float64{-1, 1} {
			msledAddBox(accent, side*runnerX, runnerHeight*1.05, kz, runnerThick*1.8, runnerHeight*0.7, 0.04*L)
			msledAddCylinder(steel,
				msledVec3{side * runnerX, runnerHeight * 1.4, kz},
				msledVec3{side * runnerX, runnerHeight * 1.65, kz},
				kneeTubeR*0.65, kneeTubeR*0.65, 8, true, true)
		}
	}

	// Longitudinal red steel stiffening rails beneath the outer deck slats.
	for _, side := range []float64{-1, 1} {
		msledAddCylinder(accent,
			msledVec3{side * runnerX * 0.78, deckY - slatThick*0.85, kneeZ[0] - 0.05*L},
			msledVec3{side * runnerX * 0.78, deckY - slatThick*0.85, kneeZ[2] + 0.08*L},
			kneeTubeR*0.75, kneeTubeR*0.75, msledMaxInt(6, segs/2), true, true)
	}

	// 3. Varnished ash deck slats & transverse cleats.
	deckW := W * 0.86
	gap := deckW * 0.035
	slatW := (deckW - gap*float64(cfg.slats-1)) / float64(cfg.slats)
	slatLen := 0.78 * L
	slatCenterZ := -0.06 * L
	for i := 0; i < cfg.slats; i++ {
		sx := -deckW*0.5 + slatW*0.5 + float64(i)*(slatW+gap)
		// Subtle deterministic wood slat length/height variation from seed.
		dz := (rng.Float64() - 0.5) * 0.004 * L
		dy := (rng.Float64() - 0.5) * 0.002 * H
		// Taper outer slats slightly shorter at the front.
		edgeRatio := math.Abs(sx) / (deckW * 0.5)
		curLen := slatLen * (1.0 - 0.05*edgeRatio*edgeRatio)
		msledAddBox(body, sx, deckY+dy, slatCenterZ+dz-0.02*L*edgeRatio, slatW, slatThick, curLen)

		// Small steel carriage bolt heads at each knee intersection.
		for _, kz := range kneeZ {
			msledAddCylinder(steel,
				msledVec3{sx, deckY + slatThick*0.48 + dy, kz},
				msledVec3{sx, deckY + slatThick*0.72 + dy, kz},
				slatW*0.10, slatW*0.07, 8, false, true)
		}
	}

	// Curved wooden front nose-guard bumper joining the forward deck.
	bumperZ := slatCenterZ + slatLen*0.5
	bumperPts := make([]msledVec3, 0, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i)/float64(segs)*2.0 - 1.0 // -1..1
		bx := t * deckW * 0.52
		bz := bumperZ + 0.06*L*(1.0-t*t)
		bumperPts = append(bumperPts, msledVec3{bx, deckY, bz})
	}
	msledAddStrip(body, bumperPts, slatThick*1.2, slatThick*1.1, msledVec3{0, 1, 0})

	// 4. Front pivoted wooden steering crossbar + steel linkage.
	steerZ := bumperZ + 0.03*L
	steerY := deckY + slatThick*1.05
	steerW := W * 1.12
	// Tapered wooden handle bar.
	msledAddBox(body, 0, steerY, steerZ, steerW*0.78, slatThick*1.2, 0.042*L)
	for _, side := range []float64{-1, 1} {
		msledAddCylinder(body,
			msledVec3{side * steerW * 0.39, steerY, steerZ},
			msledVec3{side * steerW * 0.50, steerY, steerZ},
			slatThick*0.62, slatThick*0.48, msledMaxInt(8, segs/2), true, true)
	}
	// Central red pivot plate & steel kingpin bolt.
	msledAddCylinder(accent,
		msledVec3{0, deckY - slatThick*0.5, steerZ},
		msledVec3{0, steerY + slatThick*0.7, steerZ},
		0.032*W, 0.032*W, msledMaxInt(8, segs/2), true, true)
	msledAddCylinder(steel,
		msledVec3{0, steerY + slatThick*0.65, steerZ},
		msledVec3{0, steerY + slatThick*1.05, steerZ},
		0.018*W, 0.018*W, 6, true, true)

	// Steering linkage rods from crossbar to front upturned runner tips.
	tipAng := math.Pi * 0.62
	tipY := runnerHeight*0.5 + curlR*(1-math.Cos(tipAng))
	tipZ := zFlatFront + curlR*math.Sin(tipAng)
	for _, side := range []float64{-1, 1} {
		msledAddCylinder(accent,
			msledVec3{side * steerW * 0.34, steerY - slatThick*0.4, steerZ},
			msledVec3{side * runnerX * 0.86, tipY, tipZ},
			kneeTubeR*0.72, kneeTubeR*0.72, msledMaxInt(6, segs/2), true, true)
	}

	// 5. Hemp pull rope draped forward from the steering crossbar ends.
	if cfg.cargo {
		ropeR := math.Max(0.006, W*0.013)
		ropeSteps := msledMaxInt(12, segs)
		ropePts := make([]msledVec3, 0, ropeSteps+1)
		wavePhase := rng.Float64() * math.Pi * 2.0
		for i := 0; i <= ropeSteps; i++ {
			t := float64(i) / float64(ropeSteps) // 0..1 from left handle to right handle
			u := t*2.0 - 1.0                     // -1..1
			px := u * steerW * 0.44
			forward := (1.0 - u*u) * (0.28 * L)
			pz := steerZ + forward
			sag := (1.0 - u*u) * (deckY * 0.42)
			ripple := math.Sin(t*math.Pi*3.0+wavePhase) * 0.006 * W * (1.0 - u*u)
			py := math.Max(ropeR*1.2, steerY-sag+ripple)
			ropePts = append(ropePts, msledVec3{px, py, pz})
		}
		msledAddTube(rope, ropePts, ropeR, msledMaxInt(6, segs/2), true)
		// Wooden pull toggle handle at the front apex of the rope loop.
		apex := ropePts[len(ropePts)/2]
		msledAddCylinder(body,
			msledVec3{apex.x - 0.08*W, apex.y, apex.z},
			msledVec3{apex.x + 0.08*W, apex.y, apex.z},
			ropeR*1.85, ropeR*1.85, msledMaxInt(8, segs/2), true, true)
	}
}

// msledBuildToboggan builds a traditional curled-front bentwood Canadian toboggan.
func msledBuildToboggan(cfg msledNormalizedOpts, rng *msledRNG, body, steel, rope, accent *msledSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	slatThick := math.Max(0.011, H*0.052)

	// Curl radius defines the classic steam-bent circular front hood.
	maxCurl := math.Min((H-slatThick)*0.48, L*0.24)
	curlR := msledClamp(cfg.curlRadius, 0.04, maxCurl)

	zRear := -0.48 * L
	zFlatEnd := 0.30 * L
	flatSteps := 6
	curlSteps := msledMaxInt(12, segs)

	// Build a reusable centerline profile for each bentwood slat.
	makeSlatCurve := func(x, yJitter float64) []msledVec3 {
		pts := make([]msledVec3, 0, flatSteps+curlSteps+1)
		for i := 0; i <= flatSteps; i++ {
			t := float64(i) / float64(flatSteps)
			pz := zRear + t*(zFlatEnd-zRear)
			pts = append(pts, msledVec3{x, slatThick*0.5 + yJitter, pz})
		}
		// Steam-bent 215-degree front curl hood.
		maxAng := math.Pi * 1.18
		for i := 1; i <= curlSteps; i++ {
			t := float64(i) / float64(curlSteps)
			ang := t * maxAng
			py := slatThick*0.5 + curlR*(1.0-math.Cos(ang)) + yJitter
			pz := zFlatEnd + curlR*math.Sin(ang)
			pts = append(pts, msledVec3{x, py, pz})
		}
		return pts
	}

	// 1. Bentwood slats across the full width.
	gap := W * 0.016
	slatW := (W - gap*float64(cfg.slats-1)) / float64(cfg.slats)
	for i := 0; i < cfg.slats; i++ {
		sx := -W*0.5 + slatW*0.5 + float64(i)*(slatW+gap)
		yj := (rng.Float64() - 0.5) * 0.0015 * H
		curve := makeSlatCurve(sx, yj)
		msledAddStrip(body, curve, slatW, slatThick, msledVec3{0, 1, 0})
	}

	// 2. Transverse hardwood cleats across the flat bed and inside the curl hood.
	cleatH := slatThick * 1.45
	cleatD := math.Max(0.024, L*0.025)
	cleatZ := []float64{-0.40 * L, -0.20 * L, 0.00 * L, 0.20 * L}
	for _, cz := range cleatZ {
		msledAddBox(body, 0, slatThick+cleatH*0.5, cz, W*0.98, cleatH, cleatD)
		// Steel rivets at each slat.
		for i := 0; i < cfg.slats; i++ {
			sx := -W*0.5 + slatW*0.5 + float64(i)*(slatW+gap)
			msledAddCylinder(steel,
				msledVec3{sx, slatThick + cleatH, cz},
				msledVec3{sx, slatThick + cleatH + 0.004, cz},
				cleatD*0.18, cleatD*0.14, 8, false, true)
		}
	}

	// Top hood lip crossbar inside the curled tip.
	hoodAng := math.Pi * 1.12
	hoodY := slatThick*0.5 + curlR*(1.0-math.Cos(hoodAng)) - slatThick*0.9
	hoodZ := zFlatEnd + curlR*math.Sin(hoodAng)
	msledAddBox(body, 0, hoodY, hoodZ, W*0.96, cleatH*0.85, cleatD*0.9)

	// 3. Side grab-rope rails threaded through cleat loops + curl tension tie-backs.
	ropeR := math.Max(0.007, W*0.015)
	railY := slatThick + cleatH + ropeR*1.6
	for _, side := range []float64{-1, 1} {
		rx := side * W * 0.45
		// Stanchion posts on each cleat.
		for _, cz := range cleatZ {
			msledAddCylinder(steel,
				msledVec3{rx, slatThick + cleatH*0.8, cz},
				msledVec3{rx, railY + ropeR*0.6, cz},
				ropeR*0.85, ropeR*0.85, 8, true, true)
		}
		// Side rope rail with slight natural sag between cleats.
		railPts := make([]msledVec3, 0, 16)
		for i := 0; i < len(cleatZ)-1; i++ {
			z0, z1 := cleatZ[i], cleatZ[i+1]
			for s := 0; s < 4; s++ {
				t := float64(s) / 4.0
				sag := math.Sin(t*math.Pi) * ropeR * 0.9
				railPts = append(railPts, msledVec3{rx, railY - sag, z0 + t*(z1-z0)})
			}
		}
		railPts = append(railPts, msledVec3{rx, railY, cleatZ[len(cleatZ)-1]})
		msledAddTube(rope, railPts, ropeR, msledMaxInt(6, segs/2), true)

		// Tension tie-back rope anchoring curled hood back to the front cleat.
		tiePts := []msledVec3{
			{rx, hoodY, hoodZ},
			{rx, (hoodY + railY) * 0.52, (hoodZ + cleatZ[len(cleatZ)-1]) * 0.5},
			{rx, railY, cleatZ[len(cleatZ)-1]},
		}
		msledAddTube(rope, tiePts, ropeR*0.9, msledMaxInt(6, segs/2), true)
	}

	// 4. Tufted padded cushion pad tied down between the side rails.
	if cfg.cargo {
		padW := W * 0.78
		padH := math.Max(0.032, H*0.17)
		padZ0 := -0.41 * L
		padZ1 := 0.16 * L
		tufts := 4
		tuftLen := (padZ1 - padZ0) / float64(tufts)
		for i := 0; i < tufts; i++ {
			cz := padZ0 + (float64(i)+0.5)*tuftLen
			jitter := (rng.Float64() - 0.5) * 0.003 * H
			msledAddEllipsoid(accent, 0, slatThick+cleatH*0.6+padH*0.5+jitter, cz,
				padW*0.50, padH*0.52, tuftLen*0.54, msledMaxInt(10, segs), msledMaxInt(6, segs/2))
		}
		// Tie-down straps over cushion seams.
		for i := 1; i < tufts; i++ {
			sz := padZ0 + float64(i)*tuftLen
			strapPts := []msledVec3{
				{-W * 0.45, railY, sz},
				{-padW * 0.46, slatThick + cleatH*0.6 + padH*0.95, sz},
				{0, slatThick + cleatH*0.6 + padH*1.02, sz},
				{padW * 0.46, slatThick + cleatH*0.6 + padH*0.95, sz},
				{W * 0.45, railY, sz},
			}
			msledAddTube(rope, strapPts, ropeR*0.65, 6, true)
		}
	}
}

// msledBuildSkeleton builds an aerodynamic Olympic skeleton racing sled.
func msledBuildSkeleton(cfg msledNormalizedOpts, rng *msledRNG, body, steel, rope, accent *msledSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	curlR := msledClamp(cfg.curlRadius, 0.03, math.Min(H*0.45, L*0.14))

	runnerR := math.Max(0.008, H*0.042)
	runnerX := W * 0.34
	deckY := H * 0.46
	deckThick := math.Max(0.018, H*0.10)

	// 1. Twin grooved stainless-steel runners resting on Y = 0.
	zRear := -0.47 * L
	zFront := 0.34 * L
	tipSteps := msledMaxInt(6, segs/2)
	for _, side := range []float64{-1, 1} {
		rx := side * runnerX
		pts := make([]msledVec3, 0, tipSteps*2+4)
		// Slight rear upturn.
		for i := tipSteps; i >= 1; i-- {
			t := float64(i) / float64(tipSteps)
			pts = append(pts, msledVec3{rx, runnerR + curlR*0.25*t*t, zRear - 0.03*L*t})
		}
		pts = append(pts,
			msledVec3{rx, runnerR, zRear},
			msledVec3{rx, runnerR, 0},
			msledVec3{rx, runnerR, zFront},
		)
		// Swept aerodynamic front upturn.
		for i := 1; i <= tipSteps; i++ {
			t := float64(i) / float64(tipSteps)
			ang := t * (math.Pi * 0.38)
			py := runnerR + curlR*0.85*(1.0-math.Cos(ang))
			pz := zFront + curlR*0.95*math.Sin(ang)
			pts = append(pts, msledVec3{rx * (1.0 - 0.10*t*t), py, pz})
		}
		msledAddTube(steel, pts, runnerR, msledMaxInt(8, segs/2), true)
		// Twin grooved edge flanges along the straight contact section.
		msledAddBox(steel, rx, runnerR*1.65, (zRear+zFront)*0.5, runnerR*1.7, runnerR*0.9, zFront-zRear)
	}

	// 2. Heavy steel bridge crossbars & runner-to-deck stanchions.
	bridgeZ := []float64{-0.28 * L, 0.22 * L}
	for _, bz := range bridgeZ {
		msledAddBox(steel, 0, deckY-deckThick*0.75, bz, runnerX*2.15, deckThick*0.65, 0.045*L)
		for _, side := range []float64{-1, 1} {
			msledAddCylinder(steel,
				msledVec3{side * runnerX, runnerR * 1.4, bz},
				msledVec3{side * runnerX, deckY - deckThick*0.5, bz},
				runnerR*1.15, runnerR*1.35, msledMaxInt(8, segs/2), true, true)
		}
	}

	// Front and rear steel impact bumper hoops.
	for _, cfgBumper := range []struct {
		z, w, y float64
	}{
		{0.46 * L, W * 0.62, deckY * 0.95},
		{-0.46 * L, W * 0.66, deckY * 0.90},
	} {
		hoopPts := make([]msledVec3, 0, 9)
		for i := 0; i <= 8; i++ {
			u := float64(i)/4.0 - 1.0
			dir := 1.0
			if cfgBumper.z < 0 {
				dir = -1.0
			}
			hoopPts = append(hoopPts, msledVec3{
				u * cfgBumper.w * 0.5,
				cfgBumper.y,
				cfgBumper.z + dir*0.03*L*(1.0-u*u),
			})
		}
		msledAddTube(steel, hoopPts, runnerR*0.95, msledMaxInt(6, segs/2), true)
	}

	// 3. Low-profile aerodynamic carbon/composite deck with longitudinal aero ribs.
	deckPts := []msledVec3{
		{0, deckY, -0.44 * L},
		{0, deckY + 0.005*H, -0.20 * L},
		{0, deckY + 0.008*H, 0.15 * L},
		{0, deckY + 0.002*H, 0.43 * L},
	}
	msledAddStrip(body, deckPts, W*0.78, deckThick, msledVec3{0, 1, 0})

	// Tapered nose & tail aero caps.
	msledAddEllipsoid(body, 0, deckY, 0.42*L, W*0.36, deckThick*0.55, 0.07*L, msledMaxInt(10, segs), 6)
	msledAddEllipsoid(body, 0, deckY, -0.43*L, W*0.36, deckThick*0.52, 0.06*L, msledMaxInt(10, segs), 6)

	// Longitudinal aero stiffening ribs (count controlled by cfg.slats).
	ribSpan := W * 0.64
	for i := 0; i < cfg.slats; i++ {
		t := 0.5
		if cfg.slats > 1 {
			t = float64(i) / float64(cfg.slats-1)
		}
		rx := (t - 0.5) * ribSpan
		jitter := (rng.Float64() - 0.5) * 0.002 * H
		msledAddBox(body, rx, deckY+deckThick*0.58+jitter, -0.02*L, ribSpan*0.045, deckThick*0.26, 0.72*L)
	}

	// 4. Side push-start grip handles wrapped in grip tape.
	handleR := math.Max(0.009, H*0.045)
	for _, side := range []float64{-1, 1} {
		hx := side * W * 0.46
		hPts := []msledVec3{
			{side * W * 0.36, deckY + deckThick*0.2, 0.04 * L},
			{hx, deckY + H*0.24, 0.08 * L},
			{hx, deckY + H*0.26, 0.24 * L},
			{side * W * 0.36, deckY + deckThick*0.2, 0.28 * L},
		}
		msledAddTube(steel, hPts, handleR*0.85, msledMaxInt(6, segs/2), true)
		// Wrapped grip sleeve along the straight handle top.
		msledAddCylinder(rope,
			msledVec3{hx, deckY + H*0.25, 0.09 * L},
			msledVec3{hx, deckY + H*0.26, 0.23 * L},
			handleR*1.12, handleR*1.12, msledMaxInt(8, segs/2), true, true)
	}

	// 5. Sculpted side saddle bumpers & front chin-rest pad.
	if cfg.cargo {
		bumperH := H * 0.42
		for _, side := range []float64{-1, 1} {
			bx := side * W * 0.44
			msledAddEllipsoid(accent, bx, deckY+bumperH*0.42, -0.04*L,
				W*0.085, bumperH*0.50, 0.22*L, msledMaxInt(10, segs), msledMaxInt(6, segs/2))
			// Secondary hip guard bolster.
			msledAddEllipsoid(accent, bx*0.97, deckY+bumperH*0.32, -0.26*L,
				W*0.075, bumperH*0.38, 0.11*L, msledMaxInt(8, segs/2), 6)
		}
		// Padded chin-rest & torso mat on top of deck.
		msledAddEllipsoid(accent, 0, deckY+deckThick*0.75, 0.28*L,
			W*0.24, H*0.09, 0.08*L, msledMaxInt(10, segs), 6)
		msledAddBox(accent, 0, deckY+deckThick*0.62, -0.06*L, W*0.54, H*0.055, 0.48*L)
	}
}

// msledBuildSnowracer builds a modern molded winter snow-racer sled with steering wheel & skis.
func msledBuildSnowracer(cfg msledNormalizedOpts, rng *msledRNG, body, steel, rope, accent *msledSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	curlR := msledClamp(cfg.curlRadius, 0.04, math.Min(H*0.35, L*0.16))

	skiThick := math.Max(0.014, H*0.045)
	skiW := W * 0.19
	rearSkiX := W * 0.39
	frameR := math.Max(0.011, W*0.022)
	seatY := H * 0.48

	buildSki := func(cx, zStart, zEnd, width float64) {
		pts := make([]msledVec3, 0, 12)
		pts = append(pts,
			msledVec3{cx, skiThick * 0.5, zStart},
			msledVec3{cx, skiThick * 0.5, (zStart + zEnd) * 0.5},
			msledVec3{cx, skiThick * 0.5, zEnd - curlR*0.65},
		)
		tipSteps := msledMaxInt(6, segs/2)
		for i := 1; i <= tipSteps; i++ {
			t := float64(i) / float64(tipSteps)
			ang := t * (math.Pi * 0.44)
			py := skiThick*0.5 + curlR*0.75*(1.0-math.Cos(ang))
			pz := (zEnd - curlR*0.65) + curlR*0.85*math.Sin(ang)
			pts = append(pts, msledVec3{cx, py, pz})
		}
		msledAddStrip(body, pts, width, skiThick, msledVec3{0, 1, 0})
		// Metallic carving edge rails on each ski.
		for _, s := range []float64{-1, 1} {
			msledAddBox(steel, cx+s*width*0.48, skiThick*0.45, (zStart+zEnd-curlR*0.65)*0.5,
				width*0.07, skiThick*0.85, (zEnd-curlR*0.65)-zStart)
		}
	}

	// 1. Twin rear skis + center front carving ski.
	for _, side := range []float64{-1, 1} {
		buildSki(side*rearSkiX, -0.48*L, 0.14*L, skiW)
	}
	buildSki(0, 0.08*L, 0.48*L, skiW*1.12)

	// 2. Tubular steel A-frame chassis connecting rear skis to front steering headtube.
	headZ := 0.25 * L
	headY := H * 0.62
	for _, side := range []float64{-1, 1} {
		rx := side * rearSkiX
		// Rear ski uprights.
		msledAddCylinder(steel,
			msledVec3{rx, skiThick, -0.34 * L},
			msledVec3{rx * 0.72, seatY - 0.02*H, -0.30 * L},
			frameR, frameR, msledMaxInt(6, segs/2), true, true)
		msledAddCylinder(steel,
			msledVec3{rx, skiThick, 0.02 * L},
			msledVec3{rx * 0.68, seatY - 0.02*H, 0.04 * L},
			frameR, frameR, msledMaxInt(6, segs/2), true, true)

		// Longitudinal main chassis rail converging to steering headtube.
		railPts := []msledVec3{
			{rx * 0.72, seatY - 0.02*H, -0.34 * L},
			{rx * 0.68, seatY - 0.02*H, 0.04 * L},
			{side * W * 0.12, headY - 0.06*H, headZ},
		}
		msledAddTube(steel, railPts, frameR, msledMaxInt(6, segs/2), true)
	}
	// Crossbars & steering headtube collar.
	msledAddCylinder(steel,
		msledVec3{-rearSkiX * 0.72, seatY - 0.02*H, -0.30 * L},
		msledVec3{rearSkiX * 0.72, seatY - 0.02*H, -0.30 * L},
		frameR*0.95, frameR*0.95, msledMaxInt(6, segs/2), true, true)
	msledAddCylinder(steel,
		msledVec3{-rearSkiX * 0.68, seatY - 0.02*H, 0.04 * L},
		msledVec3{rearSkiX * 0.68, seatY - 0.02*H, 0.04 * L},
		frameR*0.95, frameR*0.95, msledMaxInt(6, segs/2), true, true)

	// 3. Molded contoured seat with traction ribs + sporty front cowl fairing.
	seatW := W * 0.60
	seatLen := 0.44 * L
	seatZ := -0.14 * L
	seatThick := math.Max(0.022, H*0.095)
	msledAddBox(accent, 0, seatY+seatThick*0.5, seatZ, seatW, seatThick, seatLen)
	// Raised rear tail kick of the seat.
	msledAddOrientedBox(accent,
		msledVec3{0, seatY + seatThick*1.25, seatZ - seatLen*0.48},
		msledVec3{1, 0, 0},
		msledVec3{0, 0.88, -0.47},
		msledVec3{0, 0.47, 0.88},
		seatW*0.92, seatThick*0.85, seatLen*0.22)
	// Molded traction ribs across the seat (controlled by cfg.slats).
	for i := 0; i < cfg.slats; i++ {
		t := 0.5
		if cfg.slats > 1 {
			t = float64(i) / float64(cfg.slats-1)
		}
		rz := (seatZ - seatLen*0.36) + t*(seatLen*0.72)
		msledAddBox(body, 0, seatY+seatThick*1.04, rz, seatW*0.82, seatThick*0.18, seatLen*0.05)
	}

	// Front aerodynamic nose fairing cowl.
	msledAddOrientedBox(accent,
		msledVec3{0, headY - 0.08*H, headZ + 0.04*L},
		msledVec3{1, 0, 0},
		msledVec3{0, 0.78, 0.62},
		msledVec3{0, -0.62, 0.78},
		W*0.30, H*0.16, L*0.16)

	// 4. Angled steering column & sports steering wheel.
	colBottom := msledVec3{0, skiThick * 1.1, headZ + 0.04*L}
	colTop := msledVec3{0, H * 0.90, headZ - 0.07*L}
	msledAddCylinder(steel, colBottom, colTop, frameR*1.15, frameR*1.0, msledMaxInt(8, segs/2), true, true)
	// Fork collar clamping front ski.
	msledAddBox(steel, 0, skiThick*2.1, headZ+0.04*L, skiW*0.65, skiThick*2.2, 0.06*L)

	// Steering wheel rim tilted toward the rider.
	wheelR := math.Min(W*0.24, H*0.26)
	wheelSegs := msledMaxInt(12, segs)
	colDir := msledSub(colTop, colBottom).Norm()
	rightAx := msledVec3{1, 0, 0}
	upWheel := msledCross(colDir, rightAx).Norm()
	rimPts := make([]msledVec3, 0, wheelSegs+1)
	wheelSpin := (rng.Float64() - 0.5) * 0.25
	for i := 0; i <= wheelSegs; i++ {
		ang := float64(i)/float64(wheelSegs)*math.Pi*2.0 + wheelSpin
		p := msledAdd(colTop, msledAdd(msledScale(rightAx, math.Cos(ang)*wheelR), msledScale(upWheel, math.Sin(ang)*wheelR)))
		rimPts = append(rimPts, p)
	}
	msledAddTube(rope, rimPts, frameR*1.10, msledMaxInt(6, segs/2), false)
	// 3 steering wheel spokes + center hub cap.
	for k := 0; k < 3; k++ {
		ang := float64(k)*(math.Pi*2.0/3.0) - math.Pi*0.5 + wheelSpin
		edge := msledAdd(colTop, msledAdd(msledScale(rightAx, math.Cos(ang)*wheelR*0.95), msledScale(upWheel, math.Sin(ang)*wheelR*0.95)))
		msledAddCylinder(steel, colTop, edge, frameR*0.65, frameR*0.55, 6, true, true)
	}
	msledAddEllipsoid(accent, colTop.x, colTop.y, colTop.z, frameR*2.2, frameR*2.2, frameR*1.6, 10, 6)

	// 5. Foot brake pedal & retractable front tow cord.
	if cfg.cargo {
		brakeZ := 0.09 * L
		// Brake crossbar axle.
		msledAddCylinder(steel,
			msledVec3{-W * 0.24, H * 0.22, brakeZ},
			msledVec3{W * 0.24, H * 0.22, brakeZ},
			frameR*0.75, frameR*0.75, 8, true, true)
		// Twin foot brake paddles with snow-claw teeth.
		for _, side := range []float64{-1, 1} {
			bx := side * W * 0.16
			msledAddOrientedBox(accent,
				msledVec3{bx, H * 0.26, brakeZ + 0.02*L},
				msledVec3{1, 0, 0},
				msledVec3{0, 0.85, 0.52},
				msledVec3{0, -0.52, 0.85},
				W*0.11, H*0.04, L*0.07)
			msledAddBox(steel, bx, H*0.13, brakeZ-0.01*L, W*0.07, H*0.14, L*0.018)
		}
		// Front pull cord & T-handle.
		cordR := math.Max(0.005, W*0.011)
		cordPts := []msledVec3{
			{0, skiThick * 2.4, 0.40 * L},
			{0, skiThick * 3.0, 0.50 * L},
			{0, skiThick * 2.2, 0.60 * L},
		}
		msledAddTube(rope, cordPts, cordR, 6, true)
		msledAddCylinder(accent,
			msledVec3{-W * 0.10, skiThick * 2.2, 0.60 * L},
			msledVec3{W * 0.10, skiThick * 2.2, 0.60 * L},
			cordR*2.2, cordR*2.2, 8, true, true)
	}
}

// msledBuildPulk builds a rugged expedition fiberglass cargo pulk sled with crates & tow poles.
func msledBuildPulk(cfg msledNormalizedOpts, rng *msledRNG, body, steel, rope, accent *msledSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	curlR := msledClamp(cfg.curlRadius, 0.04, math.Min(H*0.85, L*0.22))

	wallT := math.Max(0.016, W*0.032)
	hullH := H * 0.62
	runnerH := math.Max(0.010, H*0.045)

	// 1. Twin steel wear runners bolted under the fiberglass hull bottom.
	for _, side := range []float64{-1, 1} {
		msledAddBox(steel, side*W*0.30, runnerH*0.5, -0.04*L, W*0.045, runnerH, 0.72*L)
	}

	// 2. Molded fiberglass expedition tub hull (flat bottom, flared sidewalls, upturned prow).
	zStern := -0.47 * L
	zBowFlat := 0.24 * L
	zBowTip := 0.48 * L

	// Flat reinforced hull floor.
	msledAddBox(body, 0, runnerH+wallT*0.5, (zStern+zBowFlat)*0.5, W*0.82, wallT, zBowFlat-zStern)

	// Upturned curved prow ramp from zBowFlat to zBowTip.
	prowSteps := msledMaxInt(6, segs/2)
	prowPts := make([]msledVec3, 0, prowSteps+1)
	for i := 0; i <= prowSteps; i++ {
		t := float64(i) / float64(prowSteps)
		pz := zBowFlat + t*(zBowTip-zBowFlat)
		rise := math.Pow(t, 1.65) * math.Min(hullH*0.92, curlR*1.8+hullH*0.35)
		prowPts = append(prowPts, msledVec3{0, runnerH + wallT*0.5 + rise, pz})
	}
	msledAddStrip(body, prowPts, W*0.74, wallT, msledVec3{0, 1, 0})

	// Left and right flared hull sidewalls.
	for _, side := range []float64{-1, 1} {
		sidePts := make([]msledVec3, 0, 8)
		for i := 0; i <= 7; i++ {
			t := float64(i) / 7.0
			pz := zStern + t*(zBowTip-zStern)
			// Taper width gently toward the bow.
			taper := 1.0
			if t > 0.72 {
				u := (t - 0.72) / 0.28
				taper = 1.0 - 0.28*u*u
			}
			px := side * W * 0.44 * taper
			py := runnerH + hullH*0.52
			sidePts = append(sidePts, msledVec3{px, py, pz})
		}
		msledAddStrip(body, sidePts, wallT, hullH*0.92, msledVec3{0, 1, 0})
	}
	// Stern transom wall.
	msledAddBox(body, 0, runnerH+hullH*0.52, zStern, W*0.88, hullH*0.92, wallT)

	// Thick rolled fiberglass gunwale rim all around the tub perimeter.
	rimY := runnerH + hullH
	rimR := wallT * 0.85
	rimPts := []msledVec3{
		{-W * 0.45, rimY, zStern},
		{-W * 0.45, rimY, zBowFlat},
		{-W * 0.34, rimY + 0.02*H, zBowTip},
		{0, rimY + 0.03*H, zBowTip + 0.03*L},
		{W * 0.34, rimY + 0.02*H, zBowTip},
		{W * 0.45, rimY, zBowFlat},
		{W * 0.45, rimY, zStern},
		{-W * 0.45, rimY, zStern},
	}
	msledAddTube(body, rimPts, rimR, msledMaxInt(6, segs/2), false)

	// Interior floor stiffening ribs (controlled by cfg.slats).
	for i := 0; i < cfg.slats; i++ {
		t := 0.5
		if cfg.slats > 1 {
			t = float64(i) / float64(cfg.slats-1)
		}
		rz := (zStern + 0.06*L) + t*(zBowFlat-zStern-0.12*L)
		msledAddBox(body, 0, runnerH+wallT*1.15, rz, W*0.76, wallT*0.45, wallT*0.9)
	}

	// Stainless steel tie-down D-rings along both gunwales & bow hitch brackets.
	ringZ := []float64{-0.34 * L, -0.10 * L, 0.14 * L}
	for _, side := range []float64{-1, 1} {
		for _, rz := range ringZ {
			msledAddCylinder(steel,
				msledVec3{side * W * 0.47, rimY, rz - 0.015*L},
				msledVec3{side * W * 0.47, rimY, rz + 0.015*L},
				rimR*0.65, rimR*0.65, 8, true, true)
		}
		// Bow tow-pole hitch clevis brackets.
		msledAddBox(steel, side*W*0.26, rimY*0.92, zBowTip+0.01*L, W*0.07, hullH*0.28, 0.05*L)
	}

	// 3. Strapped expedition cargo (supply crates, fuel canister, straps) & rigid tow poles.
	if cfg.cargo {
		floorY := runnerH + wallT*1.35
		crateH := H * 0.56
		crateW := W * 0.68

		// Rear large expedition supply crate.
		yaw1 := (rng.Float64() - 0.5) * 0.08
		c1x, c1z := math.Cos(yaw1), math.Sin(yaw1)
		msledAddOrientedBox(accent,
			msledVec3{0, floorY + crateH*0.5, -0.24 * L},
			msledVec3{c1x, 0, c1z},
			msledVec3{0, 1, 0},
			msledVec3{-c1z, 0, c1x},
			crateW, crateH, 0.28*L)
		// Crate lid overhang & metal corner latches.
		msledAddOrientedBox(accent,
			msledVec3{0, floorY + crateH*0.96, -0.24 * L},
			msledVec3{c1x, 0, c1z},
			msledVec3{0, 1, 0},
			msledVec3{-c1z, 0, c1x},
			crateW*1.04, crateH*0.14, 0.295*L)
		for _, side := range []float64{-1, 1} {
			msledAddBox(steel, side*crateW*0.32, floorY+crateH*0.86, -0.24*L+0.145*L, W*0.05, crateH*0.16, 0.015*L)
		}

		// Forward medium crate.
		crate2H := H * 0.46
		yaw2 := (rng.Float64() - 0.5) * 0.10
		c2x, c2z := math.Cos(yaw2), math.Sin(yaw2)
		msledAddOrientedBox(accent,
			msledVec3{-W * 0.06, floorY + crate2H*0.5, 0.05 * L},
			msledVec3{c2x, 0, c2z},
			msledVec3{0, 1, 0},
			msledVec3{-c2z, 0, c2x},
			crateW*0.72, crate2H, 0.22*L)

		// Expedition cylindrical fuel canister tucked beside the forward crate.
		canR := W * 0.115
		canH := H * 0.48
		canX := W * 0.24
		canZ := 0.12 * L
		msledAddCylinder(accent,
			msledVec3{canX, floorY, canZ},
			msledVec3{canX, floorY + canH*0.85, canZ},
			canR, canR, msledMaxInt(10, segs/2), true, true)
		msledAddEllipsoid(accent, canX, floorY+canH*0.85, canZ, canR, canH*0.15, canR, msledMaxInt(10, segs/2), 6)
		// Steel pour cap on top of fuel canister.
		msledAddCylinder(steel,
			msledVec3{canX, floorY + canH*0.95, canZ},
			msledVec3{canX, floorY + canH*1.12, canZ},
			canR*0.34, canR*0.30, 8, true, true)

		// Criss-cross lashing cargo straps anchored to gunwale D-rings.
		strapR := math.Max(0.007, W*0.014)
		for _, sz := range []float64{-0.24 * L, 0.05 * L} {
			topY := floorY + crateH + strapR*1.4
			if sz > 0 {
				topY = floorY + crate2H + strapR*1.4
			}
			strapPts := []msledVec3{
				{-W * 0.46, rimY, sz},
				{-crateW * 0.52, topY, sz},
				{0, topY + strapR*0.5, sz},
				{crateW * 0.52, topY, sz},
				{W * 0.46, rimY, sz},
			}
			msledAddTube(rope, strapPts, strapR, 6, true)
		}

		// Rigid twin aluminum/fiberglass tow poles extending forward from the bow hitch.
		poleLen := L * 0.44
		poleR := math.Max(0.008, W*0.016)
		poleEndZ := zBowTip + poleLen
		poleEndY := rimY + H*0.26
		for _, side := range []float64{-1, 1} {
			msledAddCylinder(steel,
				msledVec3{side * W * 0.26, rimY * 0.94, zBowTip + 0.01*L},
				msledVec3{side * W * 0.30, poleEndY, poleEndZ},
				poleR, poleR*0.92, msledMaxInt(6, segs/2), true, true)
		}
		// Front padded waist-harness crossbar connecting the tow poles.
		msledAddCylinder(rope,
			msledVec3{-W * 0.30, poleEndY, poleEndZ},
			msledVec3{W * 0.30, poleEndY, poleEndZ},
			poleR*1.45, poleR*1.45, msledMaxInt(8, segs/2), true, true)
	}
}

// ---------------------------------------------------------------------------
// Submesh & procedural geometry primitives
// ---------------------------------------------------------------------------

type msledSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msledSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msledNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msledSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msledSubmesh) AddQuad(a, b, c, d msledVec3, ua, va, ub, vb, uc, vc, ud, vd float64) {
	nx, ny, nz := msledTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uc, vc)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, ud, vd)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func msledGroundSubmeshes(subs ...*msledSubmesh) {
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
	dy := float32(minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y -= dy
		}
	}
}

func msledAddBox(m *msledSubmesh, cx, cy, cz, sx, sy, sz float64) {
	msledAddOrientedBox(m,
		msledVec3{cx, cy, cz},
		msledVec3{1, 0, 0},
		msledVec3{0, 1, 0},
		msledVec3{0, 0, 1},
		sx, sy, sz)
}

func msledAddOrientedBox(m *msledSubmesh, c, ax, ay, az msledVec3, sx, sy, sz float64) {
	ax = ax.Norm()
	ay = ay.Norm()
	az = msledCross(ax, ay).Norm()
	ay = msledCross(az, ax).Norm()

	hx := msledScale(ax, sx*0.5)
	hy := msledScale(ay, sy*0.5)
	hz := msledScale(az, sz*0.5)

	p := func(sxSign, sySign, szSign float64) msledVec3 {
		return msledAdd(c, msledAdd(msledScale(hx, sxSign), msledAdd(msledScale(hy, sySign), msledScale(hz, szSign))))
	}

	// +Z front
	m.AddQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, sx, 0, sx, sy, 0, sy)
	// -Z back
	m.AddQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, sx, 0, sx, sy, 0, sy)
	// +X right
	m.AddQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, sz, 0, sz, sy, 0, sy)
	// -X left
	m.AddQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, sz, 0, sz, sy, 0, sy)
	// +Y top
	m.AddQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, sx, 0, sx, sz, 0, sz)
	// -Y bottom
	m.AddQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, sx, 0, sx, sz, 0, sz)
}

func msledAddCylinder(m *msledSubmesh, p0, p1 msledVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := msledSub(p1, p0)
	length := axis.Len()
	if length <= 1e-9 || segs < 3 {
		return
	}
	dir := msledScale(axis, 1.0/length)
	uAx, vAx := msledOrthonormalBasis(dir)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * math.Pi * 2.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msledAdd(msledScale(uAx, ca), msledScale(vAx, sa))
		n := msledAdd(radial, msledScale(dir, slope)).Norm()

		v0 := msledAdd(p0, msledScale(radial, r0))
		v1 := msledAdd(p1, msledScale(radial, r1))
		ring0[i] = m.AddVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, u, 0)
		ring1[i] = m.AddVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, u, length)
	}

	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		n0 := msledScale(dir, -1)
		cIdx := m.AddVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msledAdd(msledScale(uAx, ca), msledScale(vAx, sa))
			v := msledAdd(p0, msledScale(radial, r0))
			capVerts[i] = m.AddVertex(v.x, v.y, v.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-9 {
		n1 := dir
		cIdx := m.AddVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msledAdd(msledScale(uAx, ca), msledScale(vAx, sa))
			v := msledAdd(p1, msledScale(radial, r1))
			capVerts[i] = m.AddVertex(v.x, v.y, v.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// msledAddTube sweeps a circular cross-section along a 3D polyline using parallel-transport frames.
func msledAddTube(m *msledSubmesh, pts []msledVec3, radius float64, radialSegs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-9 || radialSegs < 3 {
		return
	}

	nPts := len(pts)
	tangents := make([]msledVec3, nPts)
	for i := 0; i < nPts; i++ {
		var d msledVec3
		switch {
		case i == 0:
			d = msledSub(pts[1], pts[0])
		case i == nPts-1:
			d = msledSub(pts[nPts-1], pts[nPts-2])
		default:
			d = msledSub(pts[i+1], pts[i-1])
		}
		if d.Len() <= 1e-9 {
			if i > 0 {
				tangents[i] = tangents[i-1]
			} else {
				tangents[i] = msledVec3{0, 0, 1}
			}
		} else {
			tangents[i] = d.Norm()
		}
	}

	uFrames := make([]msledVec3, nPts)
	vFrames := make([]msledVec3, nPts)
	uFrames[0], vFrames[0] = msledOrthonormalBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		// Parallel transport uFrames[i-1] onto plane perpendicular to tangents[i].
		proj := msledSub(uFrames[i-1], msledScale(tangents[i], msledDot(uFrames[i-1], tangents[i])))
		if proj.Len() <= 1e-7 {
			uFrames[i], vFrames[i] = msledOrthonormalBasis(tangents[i])
		} else {
			uFrames[i] = proj.Norm()
			vFrames[i] = msledCross(tangents[i], uFrames[i]).Norm()
		}
	}

	rings := make([][]uint32, nPts)
	arcLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arcLen += msledSub(pts[i], pts[i-1]).Len()
		}
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			u := float64(j) / float64(radialSegs)
			ang := u * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := msledAdd(msledScale(uFrames[i], ca), msledScale(vFrames[i], sa)).Norm()
			pos := msledAdd(pts[i], msledScale(n, radius))
			ring[j] = m.AddVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, u, arcLen)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		for j := 0; j < radialSegs; j++ {
			m.AddTri(r0[j], r0[j+1], r1[j+1])
			m.AddTri(r0[j], r1[j+1], r1[j])
		}
	}

	if capEnds {
		// Start cap.
		n0 := msledScale(tangents[0], -1)
		c0 := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, n0.x, n0.y, n0.z, 0.5, 0.5)
		cap0 := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msledAdd(msledScale(uFrames[0], ca), msledScale(vFrames[0], sa))
			p := msledAdd(pts[0], msledScale(radial, radius))
			cap0[j] = m.AddVertex(p.x, p.y, p.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			m.AddTri(c0, cap0[j+1], cap0[j])
		}

		// End cap.
		last := nPts - 1
		n1 := tangents[last]
		c1 := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, n1.x, n1.y, n1.z, 0.5, 0.5)
		cap1 := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msledAdd(msledScale(uFrames[last], ca), msledScale(vFrames[last], sa))
			p := msledAdd(pts[last], msledScale(radial, radius))
			cap1[j] = m.AddVertex(p.x, p.y, p.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			m.AddTri(c1, cap1[j], cap1[j+1])
		}
	}
}

// msledAddStrip sweeps a rectangular ribbon/slat along a 3D curve with crisp flat faces and endcaps.
func msledAddStrip(m *msledSubmesh, pts []msledVec3, width, thickness float64, upHint msledVec3) {
	if len(pts) < 2 || width <= 1e-9 || thickness <= 1e-9 {
		return
	}
	nPts := len(pts)
	hw := width * 0.5
	ht := thickness * 0.5

	// Compute ribbon frame (right, up) at each point using parallel transport to handle curls > 180 deg.
	tangents := make([]msledVec3, nPts)
	for i := 0; i < nPts; i++ {
		var d msledVec3
		switch {
		case i == 0:
			d = msledSub(pts[1], pts[0])
		case i == nPts-1:
			d = msledSub(pts[nPts-1], pts[nPts-2])
		default:
			d = msledSub(pts[i+1], pts[i-1])
		}
		if d.Len() <= 1e-9 {
			if i > 0 {
				tangents[i] = tangents[i-1]
			} else {
				tangents[i] = msledVec3{0, 0, 1}
			}
		} else {
			tangents[i] = d.Norm()
		}
	}

	rights := make([]msledVec3, nPts)
	ups := make([]msledVec3, nPts)

	// Initial frame from upHint.
	r0 := msledCross(upHint, tangents[0])
	if r0.Len() <= 1e-7 {
		r0 = msledVec3{1, 0, 0}
	} else {
		r0 = r0.Norm()
	}
	rights[0] = r0
	ups[0] = msledCross(tangents[0], rights[0]).Norm()

	for i := 1; i < nPts; i++ {
		projR := msledSub(rights[i-1], msledScale(tangents[i], msledDot(rights[i-1], tangents[i])))
		if projR.Len() <= 1e-7 {
			rights[i] = rights[i-1]
		} else {
			rights[i] = projR.Norm()
		}
		ups[i] = msledCross(tangents[i], rights[i]).Norm()
	}

	// Four corner profiles: BL, BR, TR, TL.
	bl := make([]msledVec3, nPts)
	br := make([]msledVec3, nPts)
	tr := make([]msledVec3, nPts)
	tl := make([]msledVec3, nPts)
	arc := make([]float64, nPts)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arc[i] = arc[i-1] + msledSub(pts[i], pts[i-1]).Len()
		}
		rVec := msledScale(rights[i], hw)
		uVec := msledScale(ups[i], ht)
		bl[i] = msledSub(msledSub(pts[i], rVec), uVec)
		br[i] = msledSub(msledAdd(pts[i], rVec), uVec)
		tr[i] = msledAdd(msledAdd(pts[i], rVec), uVec)
		tl[i] = msledAdd(msledSub(pts[i], rVec), uVec)
	}

	for i := 0; i < nPts-1; i++ {
		v0, v1 := arc[i], arc[i+1]
		// Top (+up)
		m.AddQuad(tl[i], tl[i+1], tr[i+1], tr[i], 0, v0, 0, v1, width, v1, width, v0)
		// Bottom (-up)
		m.AddQuad(br[i], bl[i], bl[i+1], br[i+1], 0, v0, width, v0, width, v1, 0, v1)
		// Right (+right)
		m.AddQuad(tr[i], tr[i+1], br[i+1], br[i], 0, v0, 0, v1, thickness, v1, thickness, v0)
		// Left (-right)
		m.AddQuad(bl[i], bl[i+1], tl[i+1], tl[i], 0, v0, 0, v1, thickness, v1, thickness, v0)
	}

	// Start and end caps.
	m.AddQuad(bl[0], br[0], tr[0], tl[0], 0, 0, width, 0, width, thickness, 0, thickness)
	last := nPts - 1
	m.AddQuad(br[last], bl[last], tl[last], tr[last], 0, 0, width, 0, width, thickness, 0, thickness)
}

func msledAddEllipsoid(m *msledSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 || vSegs < 3 || rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 {
		return
	}
	rings := make([][]uint32, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([]uint32, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * math.Pi * 2.0
			st, ct := math.Sin(theta), math.Cos(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := (sp * ct) / rx
			ny := cp / ry
			nz := (sp * st) / rz
			ring[i] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			a := rings[j][i]
			b := rings[j+1][i]
			c := rings[j+1][i+1]
			d := rings[j][i+1]
			if j > 0 {
				m.AddTri(a, d, b)
			}
			if j < vSegs-1 {
				m.AddTri(d, c, b)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic I/O helpers
// ---------------------------------------------------------------------------

type msledVec3 struct {
	x, y, z float64
}

func (v msledVec3) Len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v msledVec3) Norm() msledVec3 {
	nx, ny, nz := msledNormalize3(v.x, v.y, v.z)
	return msledVec3{nx, ny, nz}
}

func msledAdd(a, b msledVec3) msledVec3 {
	return msledVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func msledSub(a, b msledVec3) msledVec3 {
	return msledVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func msledScale(a msledVec3, s float64) msledVec3 {
	return msledVec3{a.x * s, a.y * s, a.z * s}
}

func msledDot(a, b msledVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func msledCross(a, b msledVec3) msledVec3 {
	return msledVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func msledOrthonormalBasis(dir msledVec3) (msledVec3, msledVec3) {
	ref := msledVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.9 {
		ref = msledVec3{1, 0, 0}
	}
	u := msledCross(ref, dir).Norm()
	v := msledCross(dir, u).Norm()
	return u, v
}

func msledTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msledNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func msledNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msledClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msledMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type msledRNG struct {
	state uint64
}

func msledNewRNG(seed int64) *msledRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msledRNG{state: s}
}

func (r *msledRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msledRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msledCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msledCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msledCleanZero(v[0]), msledCleanZero(v[1]), msledCleanZero(v[2])}
}

func msledIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msledParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msledSRGBToLinear(float64(r) / 255.0),
		msledSRGBToLinear(float64(g) / 255.0),
		msledSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msledSRGBToLinear(c float64) float64 {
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

func msledWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsled-*.tmp")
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
