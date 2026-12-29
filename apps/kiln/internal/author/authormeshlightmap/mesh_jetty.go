package authormeshlightmap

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
	mjtyDefaultPreset        = "breakwater"
	mjtyDefaultLength        = 18.0
	mjtyDefaultWidth         = 3.6
	mjtyDefaultHeight        = 2.2
	mjtyDefaultArmorCount    = 24
	mjtyDefaultLanterns      = 4
	mjtyDefaultSegments      = 12
	mjtyDefaultSeed          = int64(1)
	mjtyDefaultStoneColor    = "#7c7d78"
	mjtyDefaultWoodColor     = "#8b623f"
	mjtyDefaultConcreteColor = "#9e9b93"
	mjtyDefaultMetalColor    = "#4b5358"
	mjtyDefaultLightColor    = "#ffb95a"

	mjtyMinLength     = 4.0
	mjtyMaxLength     = 120.0
	mjtyMinWidth      = 1.0
	mjtyMaxWidth      = 24.0
	mjtyMinHeight     = 0.5
	mjtyMaxHeight     = 12.0
	mjtyMinArmorCount = 0
	mjtyMaxArmorCount = 200
	mjtyMinLanterns   = 0
	mjtyMaxLanterns   = 40
	mjtyMinSegments   = 6
	mjtyMaxSegments   = 32
)

// MeshJettyOptions configures BuildMeshJetty and WriteMeshJettyGLB.
type MeshJettyOptions struct {
	Preset        string
	Length        float64
	Width         float64
	Height        float64
	ArmorCount    int
	Lanterns      int
	Segments      int
	Seed          int64
	StoneColor    string
	WoodColor     string
	ConcreteColor string
	MetalColor    string
	LightColor    string
}

// DefaultMeshJettyOptions returns default procedural coastal jetty generator options.
func DefaultMeshJettyOptions() MeshJettyOptions {
	return MeshJettyOptions{
		Preset:        mjtyDefaultPreset,
		Length:        mjtyDefaultLength,
		Width:         mjtyDefaultWidth,
		Height:        mjtyDefaultHeight,
		ArmorCount:    mjtyDefaultArmorCount,
		Lanterns:      mjtyDefaultLanterns,
		Segments:      mjtyDefaultSegments,
		Seed:          mjtyDefaultSeed,
		StoneColor:    mjtyDefaultStoneColor,
		WoodColor:     mjtyDefaultWoodColor,
		ConcreteColor: mjtyDefaultConcreteColor,
		MetalColor:    mjtyDefaultMetalColor,
		LightColor:    mjtyDefaultLightColor,
	}
}

// MeshJettyReport summarizes a BuildMeshJetty or WriteMeshJettyGLB run.
type MeshJettyReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	ArmorCount int        `json:"armorCount"`
	Lanterns   int        `json:"lanterns"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mjtyNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	armorCount    int
	lanterns      int
	segments      int
	seed          int64
	stoneColor    [3]float64
	woodColor     [3]float64
	concreteColor [3]float64
	metalColor    [3]float64
	lightColor    [3]float64
}

func mjtyNormalizeOptions(opts MeshJettyOptions) (mjtyNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mjtyDefaultPreset
	}
	switch preset {
	case "breakwater", "marsh", "tetrapod", "tropical", "pontoon":
	default:
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: unsupported preset %q (want breakwater, marsh, tetrapod, tropical, or pontoon)", opts.Preset)
	}

	if !mjtyIsFinite(opts.Length) || opts.Length < mjtyMinLength || opts.Length > mjtyMaxLength {
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: length must be in [%.1f, %.1f], got %v", mjtyMinLength, mjtyMaxLength, opts.Length)
	}
	if !mjtyIsFinite(opts.Width) || opts.Width < mjtyMinWidth || opts.Width > mjtyMaxWidth {
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: width must be in [%.1f, %.1f], got %v", mjtyMinWidth, mjtyMaxWidth, opts.Width)
	}
	if !mjtyIsFinite(opts.Height) || opts.Height < mjtyMinHeight || opts.Height > mjtyMaxHeight {
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: height must be in [%.1f, %.1f], got %v", mjtyMinHeight, mjtyMaxHeight, opts.Height)
	}
	if opts.ArmorCount < mjtyMinArmorCount || opts.ArmorCount > mjtyMaxArmorCount {
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: armor-count must be in [%d, %d], got %d", mjtyMinArmorCount, mjtyMaxArmorCount, opts.ArmorCount)
	}
	if opts.Lanterns < mjtyMinLanterns || opts.Lanterns > mjtyMaxLanterns {
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: lanterns must be in [%d, %d], got %d", mjtyMinLanterns, mjtyMaxLanterns, opts.Lanterns)
	}
	if opts.Segments < mjtyMinSegments || opts.Segments > mjtyMaxSegments {
		return mjtyNormalizedOpts{}, fmt.Errorf("gen mesh jetty: segments must be in [%d, %d], got %d", mjtyMinSegments, mjtyMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mjtyParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	stoneColor, err := parseColor("stone-color", opts.StoneColor, mjtyDefaultStoneColor)
	if err != nil {
		return mjtyNormalizedOpts{}, err
	}
	woodColor, err := parseColor("wood-color", opts.WoodColor, mjtyDefaultWoodColor)
	if err != nil {
		return mjtyNormalizedOpts{}, err
	}
	concreteColor, err := parseColor("concrete-color", opts.ConcreteColor, mjtyDefaultConcreteColor)
	if err != nil {
		return mjtyNormalizedOpts{}, err
	}
	metalColor, err := parseColor("metal-color", opts.MetalColor, mjtyDefaultMetalColor)
	if err != nil {
		return mjtyNormalizedOpts{}, err
	}
	lightColor, err := parseColor("light-color", opts.LightColor, mjtyDefaultLightColor)
	if err != nil {
		return mjtyNormalizedOpts{}, err
	}

	return mjtyNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		width:         opts.Width,
		height:        opts.Height,
		armorCount:    opts.ArmorCount,
		lanterns:      opts.Lanterns,
		segments:      opts.Segments,
		seed:          opts.Seed,
		stoneColor:    stoneColor,
		woodColor:     woodColor,
		concreteColor: concreteColor,
		metalColor:    metalColor,
		lightColor:    lightColor,
	}, nil
}

type mjtyRig struct {
	stone    *mjtySubmesh
	concrete *mjtySubmesh
	wood     *mjtySubmesh
	metal    *mjtySubmesh
	light    *mjtySubmesh
	fender   *mjtySubmesh
}

// BuildMeshJetty constructs a deterministic procedural coastal jetty GLB model.
func BuildMeshJetty(opts MeshJettyOptions) (*scenemodel.Built, MeshJettyReport, error) {
	cfg, err := mjtyNormalizeOptions(opts)
	if err != nil {
		return nil, MeshJettyReport{}, err
	}

	rig := &mjtyRig{
		stone:    &mjtySubmesh{},
		concrete: &mjtySubmesh{},
		wood:     &mjtySubmesh{},
		metal:    &mjtySubmesh{},
		light:    &mjtySubmesh{},
		fender:   &mjtySubmesh{},
	}
	rng := mjtyNewRNG(cfg.seed)

	switch cfg.preset {
	case "breakwater":
		mjtyBuildBreakwater(cfg, rng, rig)
	case "marsh":
		mjtyBuildMarsh(cfg, rng, rig)
	case "tetrapod":
		mjtyBuildTetrapod(cfg, rng, rig)
	case "tropical":
		mjtyBuildTropical(cfg, rng, rig)
	case "pontoon":
		mjtyBuildPontoon(cfg, rng, rig)
	}

	// Ground geometry at Y = 0 if any displaced boulder/footing dipped slightly below 0.
	allSubs := []*mjtySubmesh{rig.stone, rig.concrete, rig.wood, rig.metal, rig.light, rig.fender}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].Y += shift
			}
		}
	}

	stoneMat := scenemodel.Material{
		Name: "jetty_stone",
		BaseColor: math3d.Vec4{
			X: float32(cfg.stoneColor[0]),
			Y: float32(cfg.stoneColor[1]),
			Z: float32(cfg.stoneColor[2]),
			W: 1.0,
		},
		Roughness: 0.90,
		Metallic:  0.0,
	}
	concreteMat := scenemodel.Material{
		Name: "jetty_concrete",
		BaseColor: math3d.Vec4{
			X: float32(cfg.concreteColor[0]),
			Y: float32(cfg.concreteColor[1]),
			Z: float32(cfg.concreteColor[2]),
			W: 1.0,
		},
		Roughness: 0.82,
		Metallic:  0.0,
	}
	woodMat := scenemodel.Material{
		Name: "jetty_wood",
		BaseColor: math3d.Vec4{
			X: float32(cfg.woodColor[0]),
			Y: float32(cfg.woodColor[1]),
			Z: float32(cfg.woodColor[2]),
			W: 1.0,
		},
		Roughness: 0.76,
		Metallic:  0.0,
	}
	metalMat := scenemodel.Material{
		Name: "jetty_metal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1.0,
		},
		Roughness: 0.44,
		Metallic:  0.78,
	}
	lightMat := scenemodel.Material{
		Name: "jetty_light",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.lightColor[0] * 1.8),
			Y: float32(cfg.lightColor[1] * 1.8),
			Z: float32(cfg.lightColor[2] * 1.8),
		},
		Roughness: 0.18,
		Metallic:  0.05,
	}
	fenderMat := scenemodel.Material{
		Name:      "jetty_fender",
		BaseColor: math3d.Vec4{X: 0.035, Y: 0.038, Z: 0.042, W: 1.0},
		Roughness: 0.78,
		Metallic:  0.02,
	}

	type matPair struct {
		sub *mjtySubmesh
		mat scenemodel.Material
	}
	ordered := []matPair{
		{rig.stone, stoneMat},
		{rig.concrete, concreteMat},
		{rig.wood, woodMat},
		{rig.metal, metalMat},
		{rig.light, lightMat},
		{rig.fender, fenderMat},
	}

	parts := make([]scenemodel.Part, 0, len(ordered))
	for _, mp := range ordered {
		if len(mp.sub.positions) == 0 || len(mp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: mp.sub.positions,
				Normals:   mp.sub.normals,
				UVs:       mp.sub.uvs,
				Indices:   authorwinding.FaceOutward(mp.sub.positions, mp.sub.normals, mp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jetty")
	if err := root.AddChild(node); err != nil {
		return nil, MeshJettyReport{}, fmt.Errorf("gen mesh jetty: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jetty": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jetty",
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

	rep := MeshJettyReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		ArmorCount: cfg.armorCount,
		Lanterns:   cfg.lanterns,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mjtyCleanVec3(bMin),
		BoundsMax:  mjtyCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshJettyGLB generates a procedural coastal jetty and writes it atomically to outPath.
func WriteMeshJettyGLB(outPath string, opts MeshJettyOptions) (MeshJettyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshJettyReport{}, errors.New("gen mesh jetty: output path is required")
	}

	built, rep, err := BuildMeshJetty(opts)
	if err != nil {
		return MeshJettyReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshJettyReport{}, fmt.Errorf("gen mesh jetty: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshJettyReport{}, fmt.Errorf("gen mesh jetty: mkdir: %w", err)
	}
	if err := mjtyWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshJettyReport{}, fmt.Errorf("gen mesh jetty: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: breakwater
// Tapered coastal riprap boulder mound topped by a flat concrete service
// promenade, concrete wave-return parapet wall, iron mooring rings, and end
// navigation beacon tower.
// -----------------------------------------------------------------------------

func mjtyBuildBreakwater(cfg mjtyNormalizedOpts, rng *mjtyRNG, rig *mjtyRig) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	moundH := H * 0.84
	deckThick := H - moundH
	if deckThick < 0.22 {
		deckThick = 0.22
		moundH = math.Max(0.25, H-deckThick)
	}
	baseW := W + H*1.75
	crownW := W + 0.55

	// Core tapered rubble-mound embankment.
	mjtyAddTaperedBox(rig.stone, 0, 0, moundH, L*0.5, baseW, L, crownW, L*0.97, 0)

	// Rounded stone head at seaward tip (z = L).
	mjtyAddCylinder(rig.stone, mjtyVec3{0, 0, L}, mjtyVec3{0, moundH, L}, baseW*0.5, crownW*0.5, segs, true, true)

	// Riprap armor boulders along both slopes and seaward nose.
	boulderSegs := mjtyClampInt(segs/2, 5, 10)
	if cfg.armorCount > 0 {
		for i := 0; i < cfg.armorCount; i++ {
			t := (float64(i) + 0.5) / float64(cfg.armorCount)
			tier := i % 3
			tierFrac := 0.22 + 0.30*float64(tier)
			halfSlopeX := mjtyLerp(baseW*0.5, crownW*0.5, tierFrac)

			var bx, by, bz float64
			if i%5 == 0 && t > 0.72 {
				// Cluster around the rounded seaward nose.
				ang := -math.Pi*0.45 + rng.NextFloat()*math.Pi*0.90
				rad := halfSlopeX * (0.90 + 0.16*rng.NextFloat())
				bx = math.Sin(ang) * rad
				bz = L + math.Cos(ang)*rad
			} else {
				side := 1.0
				if i%2 == 1 {
					side = -1.0
				}
				bx = side * (halfSlopeX + (rng.NextFloat()-0.45)*0.45)
				bz = 0.6 + t*(L-1.0) + (rng.NextFloat()-0.5)*0.6
			}

			rx := 0.38 + rng.NextFloat()*0.44
			ry := 0.30 + rng.NextFloat()*0.34
			rz := 0.40 + rng.NextFloat()*0.48
			by = math.Max(ry*0.75, tierFrac*moundH+(rng.NextFloat()-0.5)*0.22)
			mjtyAddBoulder(rig.stone, bx, by, bz, rx, ry, rz, boulderSegs, rng)
		}
	}

	// Concrete service promenade slabs with expansion joints.
	slabCount := mjtyMaxInt(3, int(math.Round(L/3.0)))
	slabLen := L / float64(slabCount)
	for i := 0; i < slabCount; i++ {
		zMid := (float64(i) + 0.5) * slabLen
		mjtyAddBox(rig.concrete, 0, moundH+deckThick*0.5, zMid, W, deckThick, slabLen-0.05, 0)
	}
	// Semicircular concrete turnaround pad at seaward tip.
	mjtyAddCylinder(rig.concrete, mjtyVec3{0, moundH, L}, mjtyVec3{0, H, L}, W*0.52, W*0.50, segs, true, true)

	// Concrete wave-return parapet wall along exposed +X edge.
	parapetW := math.Min(0.46, W*0.16)
	parapetH := math.Min(1.05, math.Max(0.65, H*0.42))
	parapetX := W*0.5 - parapetW*0.5
	mjtyAddBox(rig.concrete, parapetX, H+parapetH*0.5, L*0.5, parapetW, parapetH, L, 0)
	// Angled wave-deflector coping lip on top of parapet.
	mjtyAddTaperedBox(rig.concrete, parapetX+parapetW*0.18, H+parapetH, H+parapetH+0.18, L*0.5,
		parapetW, L, parapetW*1.45, L, 0)

	// Stepped concrete buttresses on inner face of parapet wall.
	buttressCount := mjtyMaxInt(3, int(math.Round(L/3.5)))
	for i := 0; i < buttressCount; i++ {
		bz := 1.2 + (float64(i)+0.5)*(L-2.4)/float64(buttressCount)
		mjtyAddTaperedBox(rig.concrete, parapetX-parapetW*0.55, H, H+parapetH*0.72, bz,
			0.34, 0.24, 0.14, 0.18, 0)
	}

	// Harbor-side concrete curb along -X edge.
	curbW := 0.24
	mjtyAddBox(rig.concrete, -W*0.5+curbW*0.5, H+0.09, L*0.5, curbW, 0.18, L, 0)

	// Iron mooring bollards and hanging mooring rings along sheltered -X side.
	bollardCount := mjtyMaxInt(3, int(math.Round(L/4.2)))
	ringSegs := mjtyClampInt(segs, 8, 16)
	for i := 0; i < bollardCount; i++ {
		bz := 1.6 + (float64(i)+0.5)*(L-3.2)/float64(bollardCount)
		bx := -W*0.5 + 0.34
		// Bollard base plate, barrel, and mushroom cap.
		mjtyAddCylinder(rig.metal, mjtyVec3{bx, H, bz}, mjtyVec3{bx, H + 0.05, bz}, 0.18, 0.17, segs, true, true)
		mjtyAddCylinder(rig.metal, mjtyVec3{bx, H + 0.05, bz}, mjtyVec3{bx, H + 0.42, bz}, 0.11, 0.10, segs, false, true)
		mjtyAddCylinder(rig.metal, mjtyVec3{bx, H + 0.40, bz}, mjtyVec3{bx, H + 0.48, bz}, 0.15, 0.14, segs, true, true)

		// Iron mooring ring mounted on outer harbor curb face.
		ringCenter := mjtyVec3{-W*0.5 - 0.03, H - 0.06, bz}
		mjtyAddBox(rig.metal, -W*0.5, H-0.02, bz, 0.10, 0.12, 0.12, 0)
		mjtyAddTorus(rig.metal, ringCenter, mjtyVec3{1, 0, 0}, 0.13, 0.024, ringSegs, 6)
	}

	// End navigation beacon tower at seaward tip.
	beaconZ := L + W*0.05
	plinthH := 0.65
	plinthR := math.Min(0.92, W*0.28)
	mjtyAddCylinder(rig.concrete, mjtyVec3{0, H, beaconZ}, mjtyVec3{0, H + plinthH, beaconZ}, plinthR, plinthR*0.86, 8, true, true)

	towerBaseY := H + plinthH
	towerH := math.Min(4.2, math.Max(2.6, H*1.35))
	towerTopY := towerBaseY + towerH
	mjtyAddCylinder(rig.metal, mjtyVec3{0, towerBaseY, beaconZ}, mjtyVec3{0, towerTopY, beaconZ}, plinthR*0.52, plinthR*0.34, segs, true, true)

	// Gallery platform & guard railing ring at top of beacon tower.
	galR := plinthR * 0.64
	mjtyAddCylinder(rig.metal, mjtyVec3{0, towerTopY - 0.12, beaconZ}, mjtyVec3{0, towerTopY, beaconZ}, galR, galR, segs, true, true)
	mjtyAddTorus(rig.metal, mjtyVec3{0, towerTopY + 0.45, beaconZ}, mjtyVec3{0, 1, 0}, galR*0.92, 0.024, segs, 6)
	for k := 0; k < 6; k++ {
		ang := float64(k) * 2 * math.Pi / 6.0
		px := math.Cos(ang) * galR * 0.92
		pz := beaconZ + math.Sin(ang)*galR*0.92
		mjtyAddCylinder(rig.metal, mjtyVec3{px, towerTopY, pz}, mjtyVec3{px, towerTopY + 0.45, pz}, 0.02, 0.02, 6, false, true)
	}

	// Beacon lantern room & conical dome roof.
	lanternH := 0.56
	lanternR := plinthR * 0.30
	if cfg.lanterns > 0 {
		mjtyAddCylinder(rig.light, mjtyVec3{0, towerTopY + 0.02, beaconZ}, mjtyVec3{0, towerTopY + lanternH, beaconZ}, lanternR, lanternR, segs, true, true)
	} else {
		mjtyAddCylinder(rig.metal, mjtyVec3{0, towerTopY + 0.02, beaconZ}, mjtyVec3{0, towerTopY + lanternH, beaconZ}, lanternR, lanternR, segs, true, true)
	}
	mjtyAddCylinder(rig.metal, mjtyVec3{0, towerTopY + lanternH, beaconZ}, mjtyVec3{0, towerTopY + lanternH + 0.34, beaconZ}, lanternR*1.25, 0.02, segs, true, true)

	// Optional pathway bollard lamps along promenade when lanterns > 1.
	extraLamps := cfg.lanterns - 1
	if extraLamps > 0 {
		for i := 0; i < extraLamps; i++ {
			lz := 1.4 + (float64(i)+0.5)*(L-2.8)/float64(extraLamps)
			lx := parapetX - parapetW*0.5 - 0.16
			mjtyAddCylinder(rig.metal, mjtyVec3{lx, H, lz}, mjtyVec3{lx, H + 0.55, lz}, 0.065, 0.055, 8, true, true)
			mjtyAddCylinder(rig.light, mjtyVec3{lx, H + 0.55, lz}, mjtyVec3{lx, H + 0.72, lz}, 0.052, 0.052, 8, true, true)
			mjtyAddCylinder(rig.metal, mjtyVec3{lx, H + 0.72, lz}, mjtyVec3{lx, H + 0.80, lz}, 0.075, 0.02, 8, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: marsh
// Narrow weathered timber plank boardwalk winding on low wooden posts with
// rope-strung bollards and fishing bench.
// -----------------------------------------------------------------------------

func mjtyBuildMarsh(cfg mjtyNormalizedOpts, rng *mjtyRNG, rig *mjtyRig) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	// Subtle winding S-curve centerline along +Z.
	amp := math.Min(W*0.55, 1.35)
	phase := rng.NextFloat() * 0.8
	centerX := func(z float64) float64 {
		t := z / L
		// Taper curve smoothly to 0 at shore (z=0).
		env := math.Sin(math.Pi * t * 0.85)
		return amp * env * math.Sin(2.0*math.Pi*t+phase)
	}
	tangentAngle := func(z float64) float64 {
		dz := 0.05
		x0 := centerX(math.Max(0, z-dz))
		x1 := centerX(math.Min(L, z+dz))
		return math.Atan2(x1-x0, 2*dz)
	}

	// Shore stone abutment rocks around z = 0.
	boulderSegs := mjtyClampInt(segs/2, 5, 8)
	for i := 0; i < 4; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		rx := 0.34 + rng.NextFloat()*0.25
		ry := 0.24 + rng.NextFloat()*0.20
		rz := 0.36 + rng.NextFloat()*0.26
		mjtyAddBoulder(rig.stone, side*(W*0.45+0.25*rng.NextFloat()), ry*0.75, 0.25+0.4*float64(i/2), rx, ry, rz, boulderSegs, rng)
	}

	// Timber support bents (low wooden posts + cross-bearers + bollards).
	bentCount := mjtyClampInt(mjtyMaxInt(5, cfg.armorCount/2), 5, 36)
	postR := math.Min(0.11, W*0.05)
	deckThick := 0.065
	stringerH := 0.14
	joistY := H - deckThick - stringerH*0.5

	leftBollards := make([]mjtyVec3, 0, bentCount)
	rightBollards := make([]mjtyVec3, 0, bentCount)

	for i := 0; i < bentCount; i++ {
		t := float64(i) / float64(bentCount-1)
		z := t * L
		cx := centerX(z)
		ang := tangentAngle(z)
		cosA, sinA := math.Cos(ang), math.Sin(ang)

		// Extra width on the final bay for the fishing bench platform.
		bayW := W
		if t > 0.78 {
			bayW = W * 1.45
		}

		// Two outer posts (extending up as rope bollards on alternating/all bents).
		for _, side := range []float64{-1.0, 1.0} {
			off := side * (bayW*0.5 - postR*1.1)
			px := cx + cosA*off
			pz := z - sinA*off
			topY := H + 0.68 + (rng.NextFloat()-0.5)*0.06
			mjtyAddCylinder(rig.wood, mjtyVec3{px, 0, pz}, mjtyVec3{px, topY, pz}, postR*1.08, postR*0.92, segs, true, true)
			// Iron bollard collar ring near top.
			mjtyAddCylinder(rig.metal, mjtyVec3{px, topY - 0.12, pz}, mjtyVec3{px, topY - 0.06, pz}, postR*1.04, postR*1.04, segs, true, true)
			if side < 0 {
				leftBollards = append(leftBollards, mjtyVec3{px, topY - 0.09, pz})
			} else {
				rightBollards = append(rightBollards, mjtyVec3{px, topY - 0.09, pz})
			}
		}

		// Cross-bearer beam under deck.
		mjtyAddBox(rig.wood, cx, joistY-stringerH*0.65, z, bayW+0.12, 0.12, 0.14, -ang)
	}

	// Longitudinal stringers connecting consecutive bents.
	for i := 0; i < bentCount-1; i++ {
		z0 := float64(i) / float64(bentCount-1) * L
		z1 := float64(i+1) / float64(bentCount-1) * L
		x0, x1 := centerX(z0), centerX(z1)
		for _, frac := range []float64{-0.32, 0.32} {
			p0 := mjtyVec3{x0 + frac*W, joistY, z0}
			p1 := mjtyVec3{x1 + frac*W, joistY, z1}
			mjtyAddCylinder(rig.wood, p0, p1, 0.07, 0.07, 6, true, true)
		}
	}

	// Weathered timber planks along the winding path.
	plankPitch := 0.24
	plankCount := mjtyMaxInt(12, int(math.Round(L/plankPitch)))
	for i := 0; i < plankCount; i++ {
		t := (float64(i) + 0.5) / float64(plankCount)
		z := t * L
		cx := centerX(z)
		ang := tangentAngle(z)
		plankW := W
		if t > 0.78 {
			plankW = W * 1.45
		}
		jitterW := (rng.NextFloat() - 0.5) * 0.06
		jitterY := (rng.NextFloat() - 0.5) * 0.014
		jitterYaw := (rng.NextFloat() - 0.5) * 0.025
		mjtyAddBox(rig.wood, cx, H-deckThick*0.5+jitterY, z, plankW+jitterW, deckThick, plankPitch*0.84, -ang+jitterYaw)
	}

	// Rope-strung catenary lines between consecutive bollards.
	for i := 0; i < len(leftBollards)-1; i++ {
		mjtyAddRopeCat(rig.wood, leftBollards[i], leftBollards[i+1], 0.18, 0.022, 6, 6)
		mjtyAddRopeCat(rig.wood, rightBollards[i], rightBollards[i+1], 0.18, 0.022, 6, 6)
	}

	// Fishing bench on the widened seaward platform.
	benchZ := L * 0.88
	benchCX := centerX(benchZ)
	benchAng := tangentAngle(benchZ)
	benchOff := W * 0.44
	bx := benchCX + math.Cos(benchAng)*benchOff
	bz := benchZ - math.Sin(benchAng)*benchOff
	benchLen := math.Min(1.65, L*0.16)
	// Bench seat planks & backrest.
	mjtyAddBox(rig.wood, bx, H+0.44, bz, 0.42, 0.05, benchLen, -benchAng)
	mjtyAddBox(rig.wood, bx+0.18*math.Cos(benchAng), H+0.78, bz-0.18*math.Sin(benchAng), 0.05, 0.28, benchLen, -benchAng)
	// Iron bench legs.
	for _, end := range []float64{-0.38, 0.38} {
		lx := bx + math.Sin(benchAng)*(end*benchLen)
		lz := bz + math.Cos(benchAng)*(end*benchLen)
		mjtyAddBox(rig.metal, lx, H+0.22, lz, 0.36, 0.44, 0.05, -benchAng)
	}

	// Marsh storm-lantern posts.
	if cfg.lanterns > 0 {
		for i := 0; i < cfg.lanterns; i++ {
			t := (float64(i) + 0.5) / float64(cfg.lanterns)
			lz := t * L
			cx := centerX(lz)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			px := cx + side*(W*0.5-0.10)
			postTop := H + 1.55
			mjtyAddCylinder(rig.metal, mjtyVec3{px, H, lz}, mjtyVec3{px, postTop, lz}, 0.032, 0.026, 8, true, true)
			armX := px - side*0.24
			mjtyAddCylinder(rig.metal, mjtyVec3{px, postTop - 0.04, lz}, mjtyVec3{armX, postTop - 0.04, lz}, 0.02, 0.018, 6, true, true)
			// Hanging storm lantern housing and warm emissive core.
			mjtyAddCylinder(rig.metal, mjtyVec3{armX, postTop - 0.14, lz}, mjtyVec3{armX, postTop - 0.04, lz}, 0.09, 0.02, 8, true, true)
			mjtyAddCylinder(rig.light, mjtyVec3{armX, postTop - 0.34, lz}, mjtyVec3{armX, postTop - 0.14, lz}, 0.068, 0.068, 8, true, true)
			mjtyAddCylinder(rig.metal, mjtyVec3{armX, postTop - 0.38, lz}, mjtyVec3{armX, postTop - 0.34, lz}, 0.08, 0.08, 8, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: tetrapod
// Modern harbor concrete mole armored on both slopes with interlocking concrete
// tetrapod wave-breakers and steel safety handrail.
// -----------------------------------------------------------------------------

func mjtyBuildTetrapod(cfg mjtyNormalizedOpts, rng *mjtyRNG, rig *mjtyRig) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	// Stone rubble bedding toe under the concrete mole.
	toeH := math.Min(0.45, H*0.20)
	baseW := W + H*1.6
	mjtyAddTaperedBox(rig.stone, 0, 0, toeH, L*0.5, baseW+0.9, L+0.8, baseW+0.2, L+0.2, 0)
	mjtyAddCylinder(rig.stone, mjtyVec3{0, 0, L}, mjtyVec3{0, toeH, L}, (baseW+0.9)*0.5, (baseW+0.2)*0.5, segs, true, true)

	// Main modern concrete harbor mole caisson & sloped flanks.
	mjtyAddTaperedBox(rig.concrete, 0, toeH, H, L*0.5, baseW*0.86, L, W+0.3, L*0.98, 0)
	mjtyAddCylinder(rig.concrete, mjtyVec3{0, toeH, L}, mjtyVec3{0, H, L}, baseW*0.43, (W+0.3)*0.5, segs, true, true)

	// Flat concrete service deck & side safety curbs.
	mjtyAddBox(rig.concrete, 0, H-0.08, L*0.5, W, 0.16, L, 0)
	for _, side := range []float64{-1.0, 1.0} {
		mjtyAddBox(rig.concrete, side*(W*0.5-0.14), H+0.12, L*0.5, 0.24, 0.24, L, 0)
	}

	// Interlocking concrete tetrapods lining both slopes and the seaward nose.
	tetSegs := mjtyClampInt(segs/2, 6, 12)
	if cfg.armorCount > 0 {
		tetScale := math.Min(0.78, math.Max(0.42, H*0.28))
		for i := 0; i < cfg.armorCount; i++ {
			t := (float64(i) + 0.5) / float64(cfg.armorCount)
			tier := i % 2
			tierY := toeH + tetScale*0.52 + float64(tier)*(H-toeH)*0.40
			slopeX := mjtyLerp(baseW*0.46, W*0.52, float64(tier)*0.55)

			var tx, tz float64
			if i%5 == 0 && t > 0.70 {
				ang := -math.Pi*0.48 + rng.NextFloat()*math.Pi*0.96
				rad := slopeX + tetScale*0.28
				tx = math.Sin(ang) * rad
				tz = L + math.Cos(ang)*rad
			} else {
				side := 1.0
				if i%2 == 1 {
					side = -1.0
				}
				tx = side * (slopeX + tetScale*0.26 + (rng.NextFloat()-0.5)*0.18)
				tz = 0.7 + t*(L-1.2) + (rng.NextFloat()-0.5)*0.35
			}
			rotY := rng.NextFloat() * 2 * math.Pi
			rotX := (rng.NextFloat() - 0.5) * 0.45
			mjtyAddTetrapod(rig.concrete, mjtyVec3{tx, tierY, tz}, tetScale*(0.90+0.20*rng.NextFloat()), rotY, rotX, tetSegs)
		}
	}

	// Galvanized steel safety handrail along both edges of the deck.
	railH := 1.05
	stanchionCount := mjtyMaxInt(4, int(math.Round(L/2.2))+1)
	for _, side := range []float64{-1.0, 1.0} {
		rx := side * (W*0.5 - 0.14)
		for i := 0; i < stanchionCount; i++ {
			z := float64(i) / float64(stanchionCount-1) * L
			mjtyAddCylinder(rig.metal, mjtyVec3{rx, H + 0.24, z}, mjtyVec3{rx, H + 0.24 + railH, z}, 0.028, 0.028, 6, true, true)
		}
		// Top rail, mid rail, and toe rail.
		mjtyAddCylinder(rig.metal, mjtyVec3{rx, H + 0.24 + railH, 0}, mjtyVec3{rx, H + 0.24 + railH, L}, 0.032, 0.032, 8, true, true)
		mjtyAddCylinder(rig.metal, mjtyVec3{rx, H + 0.24 + railH*0.52, 0}, mjtyVec3{rx, H + 0.24 + railH*0.52, L}, 0.024, 0.024, 8, true, true)
	}
	// End safety rail across seaward tip.
	mjtyAddCylinder(rig.metal, mjtyVec3{-W*0.5 + 0.14, H + 0.24 + railH, L}, mjtyVec3{W*0.5 - 0.14, H + 0.24 + railH, L}, 0.032, 0.032, 8, true, true)
	mjtyAddCylinder(rig.metal, mjtyVec3{-W*0.5 + 0.14, H + 0.24 + railH*0.52, L}, mjtyVec3{W*0.5 - 0.14, H + 0.24 + railH*0.52, L}, 0.024, 0.024, 8, true, true)

	// Marine steel harbor light poles & emissive heads.
	if cfg.lanterns > 0 {
		poleH := math.Min(3.6, math.Max(2.2, H*1.15))
		for i := 0; i < cfg.lanterns; i++ {
			t := (float64(i) + 0.5) / float64(cfg.lanterns)
			lz := 1.0 + t*(L-1.6)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			px := side * (W*0.5 - 0.24)
			mjtyAddCylinder(rig.metal, mjtyVec3{px, H + 0.24, lz}, mjtyVec3{px, H + 0.24 + poleH, lz}, 0.065, 0.042, 8, true, true)
			armX := px - side*0.42
			mjtyAddCylinder(rig.metal, mjtyVec3{px, H + 0.24 + poleH, lz}, mjtyVec3{armX, H + 0.24 + poleH + 0.08, lz}, 0.028, 0.024, 6, true, true)
			mjtyAddBox(rig.metal, armX, H+0.24+poleH+0.06, lz, 0.34, 0.08, 0.20, 0)
			mjtyAddBox(rig.light, armX, H+0.24+poleH+0.01, lz, 0.28, 0.03, 0.14, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: tropical
// Warm teak-wood resort overwater jetty with thatched shade pergolas, warm
// lantern posts, and swim ladder.
// -----------------------------------------------------------------------------

func mjtyBuildTropical(cfg mjtyNormalizedOpts, rng *mjtyRNG, rig *mjtyRig) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	deckThick := 0.075
	bayCount := mjtyClampInt(mjtyMaxInt(4, cfg.armorCount/3), 4, 28)
	pilingR := math.Min(0.13, W*0.045)

	// Driven timber pilings, coral-stone footings, cross-beams, and X-bracing.
	for i := 0; i <= bayCount; i++ {
		z := float64(i) / float64(bayCount) * L
		bayW := W
		if i >= bayCount-1 {
			bayW = W * 1.65
		}
		for _, side := range []float64{-1.0, 1.0} {
			px := side * (bayW*0.5 - pilingR*1.4)
			// Stone footing collar at seabed.
			mjtyAddCylinder(rig.stone, mjtyVec3{px, 0, z}, mjtyVec3{px, 0.22, z}, pilingR*1.65, pilingR*1.30, 8, true, true)
			// Driven teak piling.
			mjtyAddCylinder(rig.wood, mjtyVec3{px, 0, z}, mjtyVec3{px, H - deckThick, z}, pilingR*1.05, pilingR, segs, true, true)
		}
		// Transverse beam beneath deck.
		mjtyAddBox(rig.wood, 0, H-deckThick-0.11, z, bayW+0.18, 0.16, 0.16, 0)

		// Diagonal sway bracing on alternating bents.
		if i%2 == 0 && H > 1.1 {
			halfX := bayW*0.5 - pilingR*1.4
			mjtyAddCylinder(rig.wood, mjtyVec3{-halfX, 0.28, z}, mjtyVec3{halfX, H - deckThick - 0.16, z}, 0.045, 0.045, 6, true, true)
			mjtyAddCylinder(rig.wood, mjtyVec3{halfX, 0.28, z}, mjtyVec3{-halfX, H - deckThick - 0.16, z}, 0.045, 0.045, 6, true, true)
		}
	}

	// Longitudinal teak stringers.
	for _, frac := range []float64{-0.38, 0.0, 0.38} {
		mjtyAddBox(rig.wood, frac*W, H-deckThick-0.06, L*0.5, 0.11, 0.12, L, 0)
	}

	// Teak-wood boardwalk planks + wider seaward sun-deck pavilion.
	plankPitch := 0.22
	plankCount := mjtyMaxInt(14, int(math.Round(L/plankPitch)))
	endDeckStart := L * (1.0 - 1.0/float64(bayCount))
	for i := 0; i < plankCount; i++ {
		z := (float64(i) + 0.5) / float64(plankCount) * L
		pw := W
		if z >= endDeckStart {
			pw = W * 1.65
		}
		mjtyAddBox(rig.wood, 0, H-deckThick*0.5+(rng.NextFloat()-0.5)*0.005, z, pw, deckThick, plankPitch*0.86, 0)
	}

	// Thatched shade pergolas (at seaward pavilion + intermediate along long jetties).
	pergolaZs := []float64{endDeckStart + (L-endDeckStart)*0.52}
	if L >= 14.0 {
		pergolaZs = append(pergolaZs, L*0.42)
	}
	if L >= 28.0 {
		pergolaZs = append(pergolaZs, L*0.18)
	}

	for idx, pz := range pergolaZs {
		pw := W * 0.94
		pl := math.Min(3.4, L*0.24)
		if idx == 0 {
			pw = W * 1.48
			pl = math.Max(2.6, (L-endDeckStart)*0.86)
		}
		postH := 2.45
		postR := 0.095
		// Four corner posts.
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sz := range []float64{-1.0, 1.0} {
				px := sx * (pw*0.5 - 0.16)
				qz := pz + sz*(pl*0.5-0.16)
				mjtyAddCylinder(rig.wood, mjtyVec3{px, H, qz}, mjtyVec3{px, H + postH, qz}, postR, postR*0.92, 8, true, true)
				// Bronze post base shoe.
				mjtyAddBox(rig.metal, px, H+0.05, qz, postR*2.4, 0.10, postR*2.4, 0)
			}
		}
		// Perimeter eaves beams.
		mjtyAddBox(rig.wood, 0, H+postH, pz-pl*0.5+0.16, pw, 0.14, 0.14, 0)
		mjtyAddBox(rig.wood, 0, H+postH, pz+pl*0.5-0.16, pw, 0.14, 0.14, 0)
		mjtyAddBox(rig.wood, -pw*0.5+0.16, H+postH, pz, 0.14, 0.14, pl, 0)
		mjtyAddBox(rig.wood, pw*0.5-0.16, H+postH, pz, 0.14, 0.14, pl, 0)

		// Layered hipped thatch roof (3 overlapping tapered tiers for natural thatch silhouette).
		roofBase := H + postH + 0.04
		mjtyAddTaperedBox(rig.wood, 0, roofBase, roofBase+0.42, pz, pw+0.65, pl+0.65, pw*0.64, pl*0.64, 0)
		mjtyAddTaperedBox(rig.wood, 0, roofBase+0.36, roofBase+0.78, pz, pw*0.72, pl*0.72, pw*0.28, pl*0.28, 0)
		mjtyAddTaperedBox(rig.wood, 0, roofBase+0.72, roofBase+1.04, pz, pw*0.34, pl*0.34, 0.14, 0.24, 0)
	}

	// Warm resort lantern posts along both sides of the walkway.
	if cfg.lanterns > 0 {
		for i := 0; i < cfg.lanterns; i++ {
			t := (float64(i) + 0.5) / float64(cfg.lanterns)
			lz := 0.8 + t*(endDeckStart-1.2)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			lx := side * (W*0.5 - 0.14)
			postTop := H + 1.08
			mjtyAddBox(rig.wood, lx, H+0.54, lz, 0.13, 1.08, 0.13, 0)
			// Glowing warm resort lantern box.
			mjtyAddBox(rig.light, lx, postTop+0.11, lz, 0.15, 0.20, 0.15, 0)
			// Bronze pagoda roof cap.
			mjtyAddTaperedBox(rig.metal, lx, postTop+0.21, postTop+0.33, lz, 0.26, 0.26, 0.05, 0.05, 0)
		}
	}

	// Stainless-steel swim ladder descending from the seaward sun deck into the water.
	ladderX := 0.0
	ladderZ := L + 0.06
	railSpan := 0.52
	for _, side := range []float64{-1.0, 1.0} {
		rx := ladderX + side*(railSpan*0.5)
		// Vertical rail down to near waterline.
		mjtyAddCylinder(rig.metal, mjtyVec3{rx, 0.10, ladderZ}, mjtyVec3{rx, H + 0.62, ladderZ}, 0.024, 0.024, 8, true, true)
		// Top grab handle returning onto deck.
		mjtyAddCylinder(rig.metal, mjtyVec3{rx, H + 0.62, ladderZ}, mjtyVec3{rx, H + 0.62, L - 0.32}, 0.024, 0.024, 8, true, true)
		mjtyAddCylinder(rig.metal, mjtyVec3{rx, H, L - 0.32}, mjtyVec3{rx, H + 0.62, L - 0.32}, 0.024, 0.024, 8, true, true)
	}
	rungCount := mjtyMaxInt(3, int(math.Round((H-0.20)/0.30)))
	for r := 0; r < rungCount; r++ {
		ry := 0.24 + float64(r)*(H-0.36)/float64(mjtyMaxInt(1, rungCount-1))
		mjtyAddBox(rig.metal, ladderX, ry, ladderZ, railSpan, 0.032, 0.075, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: pontoon
// Modular floating steel-drum & composite-deck marina finger jetty with hinged
// shore gangway, power pedestals, and rubber bumper fenders.
// -----------------------------------------------------------------------------

func mjtyBuildPontoon(cfg mjtyNormalizedOpts, rng *mjtyRNG, rig *mjtyRig) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	// Concrete shore abutment block at z = 0..1.4.
	abutLen := math.Min(1.5, L*0.12)
	abutH := H + 0.45
	mjtyAddBox(rig.concrete, 0, abutH*0.5, abutLen*0.5, W+0.5, abutH, abutLen, 0)

	// Hinged shore gangway connecting abutment to floating pontoon deck.
	gangLen := math.Min(3.4, L*0.22)
	gangStartZ := abutLen
	gangEndZ := abutLen + gangLen
	gangW := math.Min(W*0.72, 2.2)

	// Hinge knuckles on concrete abutment.
	for _, side := range []float64{-0.42, 0.42} {
		mjtyAddCylinder(rig.metal,
			mjtyVec3{side*gangW - 0.14, abutH - 0.06, gangStartZ},
			mjtyVec3{side*gangW + 0.14, abutH - 0.06, gangStartZ},
			0.07, 0.07, 8, true, true)
	}

	// Sloped gangway deck planks and side steel truss rails.
	gangSteps := 10
	for i := 0; i < gangSteps; i++ {
		t := (float64(i) + 0.5) / float64(gangSteps)
		gz := mjtyLerp(gangStartZ, gangEndZ, t)
		gy := mjtyLerp(abutH-0.05, H, t)
		mjtyAddBox(rig.wood, 0, gy, gz, gangW, 0.06, gangLen/float64(gangSteps)*0.90, 0)
	}
	for _, side := range []float64{-1.0, 1.0} {
		gx := side * (gangW*0.5 + 0.04)
		mjtyAddCylinder(rig.metal, mjtyVec3{gx, abutH - 0.04, gangStartZ}, mjtyVec3{gx, H, gangEndZ}, 0.045, 0.045, 8, true, true)
		mjtyAddCylinder(rig.metal, mjtyVec3{gx, abutH + 0.92, gangStartZ}, mjtyVec3{gx, H + 0.96, gangEndZ}, 0.032, 0.032, 8, true, true)
		for k := 0; k <= 4; k++ {
			t := float64(k) / 4.0
			pz := mjtyLerp(gangStartZ, gangEndZ, t)
			py := mjtyLerp(abutH-0.04, H, t)
			mjtyAddCylinder(rig.metal, mjtyVec3{gx, py, pz}, mjtyVec3{gx, py + 0.96, pz}, 0.025, 0.025, 6, true, true)
		}
	}

	// Floating pontoon main spine from gangEndZ to L.
	floatLen := math.Max(2.0, L-gangEndZ)
	floatMidZ := gangEndZ + floatLen*0.5
	deckThick := 0.10
	frameH := 0.18
	drumR := math.Max(0.22, (H-deckThick-frameH)*0.5)
	drumY := drumR // Bottom of flotation drums rests at y = 0.

	// Galvanized steel modular perimeter frame.
	frameY := H - deckThick - frameH*0.5
	for _, side := range []float64{-1.0, 1.0} {
		mjtyAddBox(rig.metal, side*(W*0.5-0.06), frameY, floatMidZ, 0.12, frameH, floatLen, 0)
	}
	modCount := mjtyMaxInt(2, int(math.Round(floatLen/3.0)))
	for i := 0; i <= modCount; i++ {
		z := gangEndZ + float64(i)/float64(modCount)*floatLen
		mjtyAddBox(rig.metal, 0, frameY, z, W, frameH, 0.12, 0)
	}

	// Composite deck panels along the main pontoon spine.
	plankPitch := 0.24
	plankCount := mjtyMaxInt(8, int(math.Round(floatLen/plankPitch)))
	for i := 0; i < plankCount; i++ {
		z := gangEndZ + (float64(i)+0.5)/float64(plankCount)*floatLen
		mjtyAddBox(rig.wood, 0, H-deckThick*0.5, z, W-0.16, deckThick, plankPitch*0.88, 0)
	}

	// Floating steel flotation drums beneath both sides of the spine.
	drumPairs := mjtyClampInt(mjtyMaxInt(2, cfg.armorCount/2), 2, 40)
	drumLen := math.Min(1.25, (floatLen/float64(drumPairs))*0.78)
	for i := 0; i < drumPairs; i++ {
		z := gangEndZ + (float64(i)+0.5)/float64(drumPairs)*floatLen
		for _, side := range []float64{-1.0, 1.0} {
			dx := side * (W*0.5 - drumR*0.85)
			mjtyAddCylinder(rig.metal,
				mjtyVec3{dx, drumY, z - drumLen*0.5},
				mjtyVec3{dx, drumY, z + drumLen*0.5},
				drumR, drumR, segs, true, true)
			// Steel strap brackets tying drum to frame.
			mjtyAddBox(rig.metal, dx, (drumY+frameY)*0.5, z, drumR*0.35, frameY-drumY, 0.08, 0)
		}
	}

	// Perpendicular marina finger piers for boat slips.
	fingerLen := math.Min(4.2, math.Max(2.2, W*1.05))
	fingerW := math.Min(1.35, W*0.44)
	fingerCount := 1
	if floatLen >= 10.0 {
		fingerCount = 2
	}
	for f := 0; f < fingerCount; f++ {
		fz := gangEndZ + (float64(f)+0.65)/(float64(fingerCount)+0.35)*floatLen
		side := 1.0
		if f%2 == 1 {
			side = -1.0
		}
		fxMid := side * (W*0.5 + fingerLen*0.5)
		mjtyAddBox(rig.metal, fxMid, frameY, fz, fingerLen, frameH, fingerW, 0)
		mjtyAddBox(rig.wood, fxMid, H-deckThick*0.5, fz, fingerLen-0.10, deckThick, fingerW-0.12, 0)
		// Support drums under finger pier.
		for k := 0; k < 2; k++ {
			fx := side * (W*0.5 + (float64(k)+0.5)*fingerLen*0.5)
			mjtyAddCylinder(rig.metal,
				mjtyVec3{fx, drumY, fz - fingerW*0.42},
				mjtyVec3{fx, drumY, fz + fingerW*0.42},
				drumR*0.88, drumR*0.88, segs, true, true)
		}
		// Rubber bumper fender wrapping the finger pier edges.
		mjtyAddBox(rig.fender, fxMid, H-0.06, fz-fingerW*0.5-0.05, fingerLen, 0.14, 0.10, 0)
		mjtyAddBox(rig.fender, fxMid, H-0.06, fz+fingerW*0.5+0.05, fingerLen, 0.14, 0.10, 0)
		mjtyAddBox(rig.fender, side*(W*0.5+fingerLen+0.05), H-0.06, fz, 0.10, 0.14, fingerW+0.20, 0)
	}

	// Continuous black rubber bumper fenders along both edges and seaward tip of main spine.
	for _, side := range []float64{-1.0, 1.0} {
		mjtyAddBox(rig.fender, side*(W*0.5+0.055), H-0.06, floatMidZ, 0.11, 0.16, floatLen, 0)
	}
	mjtyAddBox(rig.fender, 0, H-0.06, L+0.055, W+0.22, 0.16, 0.11, 0)

	// Mooring guide pilings anchoring the floating pontoon.
	guideCount := mjtyMaxInt(2, modCount)
	for i := 0; i < guideCount; i++ {
		z := gangEndZ + (float64(i)+0.5)/float64(guideCount)*floatLen
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		px := side * (W*0.5 + 0.22)
		mjtyAddCylinder(rig.metal, mjtyVec3{px, 0, z}, mjtyVec3{px, H + 1.35 + (rng.NextFloat()-0.5)*0.12, z}, 0.11, 0.10, segs, true, true)
		mjtyAddTorus(rig.metal, mjtyVec3{px, H - 0.05, z}, mjtyVec3{0, 1, 0}, 0.15, 0.025, segs, 6)
	}

	// Marina shore-power pedestals with emissive top indicator beacons.
	if cfg.lanterns > 0 {
		for i := 0; i < cfg.lanterns; i++ {
			t := (float64(i) + 0.5) / float64(cfg.lanterns)
			pz := gangEndZ + 0.6 + t*(floatLen-1.2)
			side := 1.0
			if i%2 == 1 {
				side = -1.0
			}
			px := side * (W*0.5 - 0.28)
			mjtyAddBox(rig.metal, px, H+0.44, pz, 0.24, 0.88, 0.22, 0)
			mjtyAddBox(rig.light, px, H+0.93, pz, 0.20, 0.11, 0.18, 0)
			mjtyAddBox(rig.metal, px, H+1.01, pz, 0.26, 0.05, 0.24, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives (outward normals, clean UVs)
// -----------------------------------------------------------------------------

type mjtySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mjtySubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mjtyNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mjtySubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mjtySubmesh) AddFlatQuad(p0, p1, p2, p3 mjtyVec3, uScale, vScale float64) {
	nx, ny, nz := mjtyTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	i0 := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
	i1 := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, uScale, 0)
	i2 := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, uScale, vScale)
	i3 := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, vScale)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

type mjtyVec3 struct {
	x, y, z float64
}

func mjtyAdd(a, b mjtyVec3) mjtyVec3 { return mjtyVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mjtySub(a, b mjtyVec3) mjtyVec3 { return mjtyVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mjtyScale(a mjtyVec3, s float64) mjtyVec3 { return mjtyVec3{a.x * s, a.y * s, a.z * s} }

func mjtyCross(a, b mjtyVec3) mjtyVec3 {
	return mjtyVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mjtyUnit(a mjtyVec3) mjtyVec3 {
	nx, ny, nz := mjtyNormalize3(a.x, a.y, a.z)
	return mjtyVec3{nx, ny, nz}
}

func mjtyOrthoBasis(axis mjtyVec3) (mjtyVec3, mjtyVec3, mjtyVec3) {
	w := mjtyUnit(axis)
	ref := mjtyVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mjtyVec3{1, 0, 0}
	}
	u := mjtyUnit(mjtyCross(ref, w))
	v := mjtyUnit(mjtyCross(w, u))
	return u, v, w
}

func mjtyRotY(v mjtyVec3, ang float64) mjtyVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mjtyVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

func mjtyRotX(v mjtyVec3, ang float64) mjtyVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mjtyVec3{
		x: v.x,
		y: v.y*c - v.z*s,
		z: v.y*s + v.z*c,
	}
}

// mjtyAddBox adds an oriented rectangular box centered at (cx, cy, cz) with size (sx, sy, sz).
func mjtyAddBox(m *mjtySubmesh, cx, cy, cz, sx, sy, sz, rotY float64) {
	mjtyAddTaperedBox(m, cx, cy-sy*0.5, cy+sy*0.5, cz, sx, sz, sx, sz, rotY)
}

// mjtyAddTaperedBox adds a trapezoidal frustum from y0 to y1 with bottom size (sx0, sz0) and top size (sx1, sz1).
func mjtyAddTaperedBox(m *mjtySubmesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1, rotY float64) {
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	local := [8]mjtyVec3{
		{-hx0, y0, -hz0}, // 0: bbl
		{hx0, y0, -hz0},  // 1: bbr
		{hx0, y0, hz0},   // 2: bfr
		{-hx0, y0, hz0},  // 3: bfl
		{-hx1, y1, -hz1}, // 4: tbl
		{hx1, y1, -hz1},  // 5: tbr
		{hx1, y1, hz1},   // 6: tfr
		{-hx1, y1, hz1},  // 7: tfl
	}

	var pts [8]mjtyVec3
	for i, p := range local {
		r := mjtyRotY(mjtyVec3{p.x, 0, p.z}, rotY)
		pts[i] = mjtyVec3{cx + r.x, p.y, cz + r.z}
	}

	h := math.Abs(y1 - y0)
	avgX := (sx0 + sx1) * 0.5
	avgZ := (sz0 + sz1) * 0.5

	// CCW winding viewed from outside for outward normals.
	m.AddFlatQuad(pts[3], pts[2], pts[6], pts[7], avgX, h)  // +Z front
	m.AddFlatQuad(pts[1], pts[0], pts[4], pts[5], avgX, h)  // -Z back
	m.AddFlatQuad(pts[2], pts[1], pts[5], pts[6], avgZ, h)  // +X right
	m.AddFlatQuad(pts[0], pts[3], pts[7], pts[4], avgZ, h)  // -X left
	m.AddFlatQuad(pts[7], pts[6], pts[5], pts[4], sx1, sz1) // +Y top
	m.AddFlatQuad(pts[0], pts[1], pts[2], pts[3], sx0, sz0) // -Y bottom
}

// mjtyAddCylinder adds a tapered cylinder/frustum between p0 and p1 with outward normals and UVs.
func mjtyAddCylinder(m *mjtySubmesh, p0, p1 mjtyVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	axis := mjtySub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-7 || segs < 3 {
		return
	}
	u, v, w := mjtyOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		theta := frac * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mjtyAdd(mjtyScale(u, ct), mjtyScale(v, st))
		norm := mjtyUnit(mjtyAdd(radial, mjtyScale(w, slope)))

		v0 := mjtyAdd(p0, mjtyScale(radial, r0))
		v1 := mjtyAdd(p1, mjtyScale(radial, r1))
		ring0[i] = m.AddVertex(v0.x, v0.y, v0.z, norm.x, norm.y, norm.z, frac, 0)
		ring1[i] = m.AddVertex(v1.x, v1.y, v1.z, norm.x, norm.y, norm.z, frac, length)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-6 {
		n := mjtyScale(w, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radial := mjtyAdd(mjtyScale(u, ct), mjtyScale(v, st))
			vp := mjtyAdd(p0, mjtyScale(radial, r0))
			rim[i] = m.AddVertex(vp.x, vp.y, vp.z, n.x, n.y, n.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, rim[i+1], rim[i])
		}
	}
	if capTop && r1 > 1e-6 {
		n := w
		center := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radial := mjtyAdd(mjtyScale(u, ct), mjtyScale(v, st))
			vp := mjtyAdd(p1, mjtyScale(radial, r1))
			rim[i] = m.AddVertex(vp.x, vp.y, vp.z, n.x, n.y, n.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, rim[i], rim[i+1])
		}
	}
}

// mjtyAddTorus adds a torus centered at center whose axis is normal.
func mjtyAddTorus(m *mjtySubmesh, center, normal mjtyVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 4 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, w := mjtyOrthoBasis(normal)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		uf := float64(i) / float64(majSegs)
		phi := uf * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mjtyAdd(mjtyScale(u, cp), mjtyScale(v, sp))
		ringCenter := mjtyAdd(center, mjtyScale(radDir, majorR))

		row := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			vf := float64(j) / float64(minSegs)
			theta := vf * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nDir := mjtyUnit(mjtyAdd(mjtyScale(radDir, ct), mjtyScale(w, st)))
			vp := mjtyAdd(ringCenter, mjtyScale(nDir, minorR))
			row[j] = m.AddVertex(vp.x, vp.y, vp.z, nDir.x, nDir.y, nDir.z, uf, vf)
		}
		grid[i] = row
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// mjtyAddBoulder adds a deterministically faceted coastal granite boulder with flat outward normals.
func mjtyAddBoulder(m *mjtySubmesh, cx, cy, cz, rx, ry, rz float64, segs int, rng *mjtyRNG) {
	rings := mjtyClampInt(segs, 4, 10)
	slices := mjtyClampInt(segs+2, 6, 14)

	// Random angular harmonics for craggy granite silhouette.
	f1 := 2.0 + rng.NextFloat()*1.5
	f2 := 3.0 + rng.NextFloat()*1.5
	p1 := rng.NextFloat() * 2 * math.Pi
	p2 := rng.NextFloat() * 2 * math.Pi

	evalPt := func(lat, lon float64) mjtyVec3 {
		sl, cl := math.Sin(lat), math.Cos(lat)
		so, co := math.Sin(lon), math.Cos(lon)
		dx := cl * co
		dy := sl
		dz := cl * so
		noise := 1.0 + 0.16*math.Sin(f1*lon+p1)*math.Cos(f2*lat+p2) + 0.10*math.Cos(f2*lon-p2)
		// Slightly flatten underside so boulder beds naturally.
		yScale := ry
		if dy < 0 {
			yScale *= 0.80
		}
		return mjtyVec3{
			x: cx + dx*rx*noise,
			y: cy + dy*yScale*noise,
			z: cz + dz*rz*noise,
		}
	}

	pts := make([][]mjtyVec3, rings+1)
	for i := 0; i <= rings; i++ {
		lat := -math.Pi*0.5 + float64(i)/float64(rings)*math.Pi
		row := make([]mjtyVec3, slices+1)
		for j := 0; j <= slices; j++ {
			lon := float64(j) / float64(slices) * 2 * math.Pi
			row[j] = evalPt(lat, lon)
		}
		row[slices] = row[0] // the noise does not repeat after a full turn
		if i == 0 || i == rings {
			for j := range row {
				row[j] = row[0] // one point at each pole
			}
		}
		pts[i] = row
	}

	for i := 0; i < rings; i++ {
		for j := 0; j < slices; j++ {
			a := pts[i][j]
			b := pts[i][j+1]
			c := pts[i+1][j+1]
			d := pts[i+1][j]
			if i > 0 {
				nx, ny, nz := mjtyTriNormal(a.x, a.y, a.z, c.x, c.y, c.z, b.x, b.y, b.z)
				ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, float64(j)/float64(slices), float64(i)/float64(rings))
				ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, float64(j+1)/float64(slices), float64(i)/float64(rings))
				ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, float64(j+1)/float64(slices), float64(i+1)/float64(rings))
				m.AddTri(ia, ic, ib)
			}
			if i < rings-1 {
				nx, ny, nz := mjtyTriNormal(a.x, a.y, a.z, d.x, d.y, d.z, c.x, c.y, c.z)
				ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, float64(j)/float64(slices), float64(i)/float64(rings))
				ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, float64(j+1)/float64(slices), float64(i+1)/float64(rings))
				id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, float64(j)/float64(slices), float64(i+1)/float64(rings))
				m.AddTri(ia, id, ic)
			}
		}
	}
}

// mjtyAddTetrapod builds a 4-legged interlocking concrete coastal wave-breaker tetrapod.
func mjtyAddTetrapod(m *mjtySubmesh, center mjtyVec3, scale, rotY, rotX float64, segs int) {
	// Regular tetrahedron unit directions.
	dirs := [4]mjtyVec3{
		{0, 1, 0},
		{math.Sqrt(8.0 / 9.0), -1.0 / 3.0, 0},
		{-math.Sqrt(2.0 / 9.0), -1.0 / 3.0, math.Sqrt(2.0 / 3.0)},
		{-math.Sqrt(2.0 / 9.0), -1.0 / 3.0, -math.Sqrt(2.0 / 3.0)},
	}
	legLen := scale
	rBase := scale * 0.34
	rTip := scale * 0.19

	for _, d := range dirs {
		rd := mjtyUnit(mjtyRotY(mjtyRotX(d, rotX), rotY))
		p0 := mjtySub(center, mjtyScale(rd, scale*0.12))
		p1 := mjtyAdd(center, mjtyScale(rd, legLen))
		mjtyAddCylinder(m, p0, p1, rBase, rTip, segs, false, true)
	}
}

// mjtyAddRopeCat adds a sagging catenary rope between p0 and p1.
func mjtyAddRopeCat(m *mjtySubmesh, p0, p1 mjtyVec3, sag, radius float64, steps, segs int) {
	if steps < 2 {
		steps = 2
	}
	prev := p0
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		cur := mjtyVec3{
			x: mjtyLerp(p0.x, p1.x, t),
			y: mjtyLerp(p0.y, p1.y, t) - 4.0*sag*t*(1.0-t),
			z: mjtyLerp(p0.z, p1.z, t),
		}
		mjtyAddCylinder(m, prev, cur, radius, radius, segs, i == 1, i == steps)
		prev = cur
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

type mjtyRNG struct {
	state uint64
}

func mjtyNewRNG(seed int64) *mjtyRNG {
	s := uint64(seed) ^ 0x6a09e667f3bcc908
	if s == 0 {
		s = 0xbb67ae8584caa73b
	}
	return &mjtyRNG{state: s}
}

func (r *mjtyRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mjtyRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mjtyIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mjtyLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mjtyClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mjtyMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mjtyNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mjtyTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mjtyNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mjtyCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mjtyParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("want #RRGGBB hex color, got %q", raw)
	}
	val, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := mjtySRGBToLinear(float64((val>>16)&0xff) / 255.0)
	g := mjtySRGBToLinear(float64((val>>8)&0xff) / 255.0)
	b := mjtySRGBToLinear(float64(val&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mjtySRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mjtyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshjetty-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
