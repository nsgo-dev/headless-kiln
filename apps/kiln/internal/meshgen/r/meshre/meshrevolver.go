package meshre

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
	mrvlDefaultPreset     = "western"
	mrvlDefaultFinish     = "blued"
	mrvlDefaultScale      = 1.0
	mrvlDefaultBarrelLen  = 1.0
	mrvlDefaultChambers   = 6
	mrvlDefaultCartridges = 0
	mrvlDefaultSeed       = int64(1)

	mrvlMinBarrelLen  = 0.5
	mrvlMaxBarrelLen  = 2.0
	mrvlMinCartridges = 0
	mrvlMaxCartridges = 12
)

var MeshrevolverCommand = &clikit.Command{
	Name:    "meshrevolver",
	Summary: "Generate procedural revolver prop GLBs (western, snubnose, magnum, topbreak, tactical, holster)",
	Define:  mrvlDefine,
}

type mrvlOptions struct {
	Preset     string
	Scale      float64
	BarrelLen  float64
	Chambers   int
	Cartridges int
	Finish     string
	Seed       int64
}

type mrvlReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Finish     string     `json:"finish"`
	Scale      float64    `json:"scale"`
	BarrelLen  float64    `json:"barrelLen"`
	Chambers   int        `json:"chambers"`
	Cartridges int        `json:"cartridges"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mrvlResult struct {
	clikit.Result
	mrvlReport
}

func mrvlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		barrelLen  float64
		chambers   int
		cartridges int
		finish     string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mrvlDefaultPreset, "revolver `style`: western, snubnose, magnum, topbreak, tactical, or holster")
	fs.Float64Var(&scale, "scale", mrvlDefaultScale, "uniform mesh `scale` multiplier (> 0)")
	fs.Float64Var(&barrelLen, "barrel-len", mrvlDefaultBarrelLen, "barrel length `multiplier` (0.5..2.0)")
	fs.IntVar(&chambers, "chambers", mrvlDefaultChambers, "cylinder `chambers` count: 5, 6, or 8")
	fs.IntVar(&cartridges, "cartridges", mrvlDefaultCartridges, "loose brass `cartridges` placed beside revolver (0..12)")
	fs.StringVar(&finish, "finish", mrvlDefaultFinish, "metal `finish`: blued, chrome, brass, tactical, or weathered")
	fs.Int64Var(&seed, "seed", mrvlDefaultSeed, "deterministic PRNG `seed` for cartridge layout and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh revolver takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh revolver needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "western", "snubnose", "magnum", "topbreak", "tactical", "holster":
		default:
			return clikit.Usagef("-style must be western, snubnose, magnum, topbreak, tactical, or holster, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "blued", "chrome", "brass", "tactical", "weathered":
		default:
			return clikit.Usagef("-finish must be blued, chrome, brass, tactical, or weathered, got %q", finish)
		}

		if !mrvlIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !mrvlIsFinite(barrelLen) || barrelLen < mrvlMinBarrelLen || barrelLen > mrvlMaxBarrelLen {
			return clikit.Usagef("-barrel-len must be in [%.1f, %.1f], got %v", mrvlMinBarrelLen, mrvlMaxBarrelLen, barrelLen)
		}
		if chambers != 5 && chambers != 6 && chambers != 8 {
			return clikit.Usagef("-chambers must be 5, 6, or 8, got %d", chambers)
		}
		if cartridges < mrvlMinCartridges || cartridges > mrvlMaxCartridges {
			return clikit.Usagef("-cartridges must be in [%d, %d], got %d", mrvlMinCartridges, mrvlMaxCartridges, cartridges)
		}

		opts := mrvlOptions{
			Preset:     preset,
			Scale:      scale,
			BarrelLen:  barrelLen,
			Chambers:   chambers,
			Cartridges: cartridges,
			Finish:     finish,
			Seed:       seed,
		}

		rep, err := mrvlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrvlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrevolver"},
			mrvlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, chambers=%d, cartridges=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Chambers, rep.Cartridges,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mrvlVec2 struct {
	x, y float64
}

type mrvlVec3 struct {
	x, y, z float64
}

type mrvlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrvlMaterials struct {
	frame    *mrvlSubmesh
	cylinder *mrvlSubmesh
	brass    *mrvlSubmesh
	grip     *mrvlSubmesh
	hardware *mrvlSubmesh
	holster  *mrvlSubmesh
	laser    *mrvlSubmesh
}

type mrvlMatSpec struct {
	name      string
	color     [3]float64
	emissive  [3]float64
	roughness float32
	metallic  float32
}

type mrvlPalette struct {
	frame    mrvlMatSpec
	cylinder mrvlMatSpec
	brass    mrvlMatSpec
	grip     mrvlMatSpec
	hardware mrvlMatSpec
	holster  mrvlMatSpec
	laser    mrvlMatSpec
}

type mrvlSpec struct {
	barrelBaseLen  float64
	barrelRadius   float64
	barrelOctagon  bool
	cylRadius      float64
	cylLength      float64
	frameHeight    float64
	frameThick     float64
	gripLen        float64
	gripRakeDeg    float64
	underlug       bool
	ventRib        bool
	ejectorRod     bool
	topBreak       bool
	tacticalRail   bool
	laserModule    bool
	compensator    bool
	bobbedHammer   bool
	rubberGrip     bool
	checkeredGrip  bool
	includeHolster bool
}

func mrvlSpecForPreset(preset string) mrvlSpec {
	switch preset {
	case "snubnose":
		return mrvlSpec{
			barrelBaseLen: 0.055,
			barrelRadius:  0.0085,
			cylRadius:     0.0175,
			cylLength:     0.036,
			frameHeight:   0.044,
			frameThick:    0.015,
			gripLen:       0.072,
			gripRakeDeg:   22,
			ejectorRod:    true,
			bobbedHammer:  true,
			checkeredGrip: true,
		}
	case "magnum":
		return mrvlSpec{
			barrelBaseLen: 0.165,
			barrelRadius:  0.0105,
			cylRadius:     0.0225,
			cylLength:     0.046,
			frameHeight:   0.054,
			frameThick:    0.019,
			gripLen:       0.095,
			gripRakeDeg:   24,
			underlug:      true,
			ventRib:       true,
			rubberGrip:    true,
		}
	case "topbreak":
		return mrvlSpec{
			barrelBaseLen: 0.135,
			barrelRadius:  0.0095,
			barrelOctagon: true,
			cylRadius:     0.020,
			cylLength:     0.040,
			frameHeight:   0.048,
			frameThick:    0.016,
			gripLen:       0.088,
			gripRakeDeg:   30,
			topBreak:      true,
		}
	case "tactical":
		return mrvlSpec{
			barrelBaseLen: 0.140,
			barrelRadius:  0.0110,
			cylRadius:     0.0220,
			cylLength:     0.044,
			frameHeight:   0.052,
			frameThick:    0.020,
			gripLen:       0.092,
			gripRakeDeg:   20,
			underlug:      true,
			tacticalRail:  true,
			laserModule:   true,
			compensator:   true,
			rubberGrip:    true,
		}
	case "holster":
		return mrvlSpec{
			barrelBaseLen:  0.140,
			barrelRadius:   0.0090,
			cylRadius:      0.0205,
			cylLength:      0.042,
			frameHeight:    0.048,
			frameThick:     0.016,
			gripLen:        0.090,
			gripRakeDeg:    28,
			ejectorRod:     true,
			includeHolster: true,
		}
	default: // western
		return mrvlSpec{
			barrelBaseLen: 0.145,
			barrelRadius:  0.0090,
			cylRadius:     0.0205,
			cylLength:     0.042,
			frameHeight:   0.048,
			frameThick:    0.016,
			gripLen:       0.090,
			gripRakeDeg:   28,
			ejectorRod:    true,
		}
	}
}

func mrvlPaletteFor(preset, finish string) mrvlPalette {
	var frameCol, cylCol, hwCol [3]float64
	var frameRough, frameMetal, cylRough, cylMetal, hwRough, hwMetal float32

	switch finish {
	case "chrome":
		frameCol = mrvlSRGB(0.84, 0.86, 0.89)
		cylCol = mrvlSRGB(0.78, 0.81, 0.85)
		hwCol = mrvlSRGB(0.70, 0.73, 0.77)
		frameRough, frameMetal = 0.16, 0.96
		cylRough, cylMetal = 0.20, 0.95
		hwRough, hwMetal = 0.24, 0.92
	case "brass":
		frameCol = mrvlSRGB(0.76, 0.58, 0.25)
		cylCol = mrvlSRGB(0.28, 0.30, 0.35)
		hwCol = mrvlSRGB(0.42, 0.44, 0.48)
		frameRough, frameMetal = 0.30, 0.90
		cylRough, cylMetal = 0.36, 0.86
		hwRough, hwMetal = 0.34, 0.88
	case "tactical":
		frameCol = mrvlSRGB(0.11, 0.12, 0.14)
		cylCol = mrvlSRGB(0.16, 0.17, 0.20)
		hwCol = mrvlSRGB(0.24, 0.26, 0.30)
		frameRough, frameMetal = 0.52, 0.72
		cylRough, cylMetal = 0.44, 0.80
		hwRough, hwMetal = 0.38, 0.84
	case "weathered":
		frameCol = mrvlSRGB(0.26, 0.25, 0.24)
		cylCol = mrvlSRGB(0.32, 0.30, 0.28)
		hwCol = mrvlSRGB(0.38, 0.35, 0.31)
		frameRough, frameMetal = 0.62, 0.74
		cylRough, cylMetal = 0.58, 0.76
		hwRough, hwMetal = 0.54, 0.78
	default: // blued
		frameCol = mrvlSRGB(0.16, 0.19, 0.24)
		cylCol = mrvlSRGB(0.20, 0.23, 0.29)
		hwCol = mrvlSRGB(0.46, 0.49, 0.53)
		frameRough, frameMetal = 0.28, 0.90
		cylRough, cylMetal = 0.32, 0.88
		hwRough, hwMetal = 0.26, 0.92
	}

	gripCol := mrvlSRGB(0.36, 0.21, 0.11) // walnut wood
	gripRough, gripMetal := float32(0.56), float32(0.02)
	switch preset {
	case "magnum":
		gripCol = mrvlSRGB(0.10, 0.10, 0.11) // ergonomic black rubber
		gripRough, gripMetal = 0.82, 0.02
	case "tactical":
		gripCol = mrvlSRGB(0.13, 0.14, 0.15) // matte tactical polymer
		gripRough, gripMetal = 0.74, 0.05
	case "snubnose":
		gripCol = mrvlSRGB(0.24, 0.14, 0.08) // dark checkered walnut
		gripRough, gripMetal = 0.64, 0.02
	case "topbreak":
		gripCol = mrvlSRGB(0.84, 0.80, 0.70) // Victorian ivory grip
		gripRough, gripMetal = 0.38, 0.02
	}

	return mrvlPalette{
		frame: mrvlMatSpec{
			name:      "revolver_frame",
			color:     frameCol,
			roughness: frameRough,
			metallic:  frameMetal,
		},
		cylinder: mrvlMatSpec{
			name:      "revolver_cylinder",
			color:     cylCol,
			roughness: cylRough,
			metallic:  cylMetal,
		},
		brass: mrvlMatSpec{
			name:      "revolver_brass",
			color:     mrvlSRGB(0.83, 0.66, 0.27),
			roughness: 0.26,
			metallic:  0.94,
		},
		grip: mrvlMatSpec{
			name:      "revolver_grip",
			color:     gripCol,
			roughness: gripRough,
			metallic:  gripMetal,
		},
		hardware: mrvlMatSpec{
			name:      "revolver_hardware",
			color:     hwCol,
			roughness: hwRough,
			metallic:  hwMetal,
		},
		holster: mrvlMatSpec{
			name:      "revolver_holster",
			color:     mrvlSRGB(0.32, 0.17, 0.09),
			roughness: 0.76,
			metallic:  0.03,
		},
		laser: mrvlMatSpec{
			name:      "revolver_laser",
			color:     mrvlSRGB(0.95, 0.15, 0.12),
			emissive:  [3]float64{1.6, 0.15, 0.10},
			roughness: 0.18,
			metallic:  0.05,
		},
	}
}

func mrvlBuild(opts mrvlOptions) (*scenemodel.Built, mrvlReport, error) {
	spec := mrvlSpecForPreset(opts.Preset)
	pal := mrvlPaletteFor(opts.Preset, opts.Finish)
	rng := mrvlNewRNG(opts.Seed)

	mats := &mrvlMaterials{
		frame:    &mrvlSubmesh{},
		cylinder: &mrvlSubmesh{},
		brass:    &mrvlSubmesh{},
		grip:     &mrvlSubmesh{},
		hardware: &mrvlSubmesh{},
		holster:  &mrvlSubmesh{},
		laser:    &mrvlSubmesh{},
	}

	// Build the revolver assembly centered around the cylinder axis at (0, 0, 0).
	mrvlBuildRevolver(mats, spec, opts)

	// Ground the revolver cleanly so its lowest vertex rests at y = 0.
	minY := mrvlMinY(mats.frame, mats.cylinder, mats.brass, mats.grip, mats.hardware, mats.laser)
	if mrvlIsFinite(minY) {
		mrvlTranslateAll(-0.0, -minY, 0.0, mats.frame, mats.cylinder, mats.brass, mats.grip, mats.hardware, mats.laser)
	}

	// Optional leather holster beside the revolver, resting directly on y = 0.
	if spec.includeHolster {
		mrvlBuildHolster(mats, spec)
	}

	// Optional loose brass cartridges resting on y = 0 beside the revolver.
	if opts.Cartridges > 0 {
		mrvlBuildLooseCartridges(mats, spec, opts.Cartridges, rng)
	}

	// Apply uniform scale around origin (keeps y = 0 ground contact exact).
	if opts.Scale != 1.0 {
		mrvlScaleAll(opts.Scale, mats.frame, mats.cylinder, mats.brass, mats.grip, mats.hardware, mats.holster, mats.laser)
	}

	matDefs := []struct {
		sub  *mrvlSubmesh
		spec mrvlMatSpec
	}{
		{sub: mats.frame, spec: pal.frame},
		{sub: mats.cylinder, spec: pal.cylinder},
		{sub: mats.brass, spec: pal.brass},
		{sub: mats.grip, spec: pal.grip},
		{sub: mats.hardware, spec: pal.hardware},
		{sub: mats.holster, spec: pal.holster},
		{sub: mats.laser, spec: pal.laser},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: def.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(def.spec.color[0]),
				Y: float32(def.spec.color[1]),
				Z: float32(def.spec.color[2]),
				W: 1.0,
			},
			Emissive: math3d.Vec3{
				X: float32(def.spec.emissive[0]),
				Y: float32(def.spec.emissive[1]),
				Z: float32(def.spec.emissive[2]),
			},
			Roughness: def.spec.roughness,
			Metallic:  def.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, def.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("revolver")
	if err := root.AddChild(node); err != nil {
		return nil, mrvlReport{}, fmt.Errorf("gen mesh revolver: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"revolver": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "revolver",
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

	rep := mrvlReport{
		Preset:     opts.Preset,
		Finish:     opts.Finish,
		Scale:      opts.Scale,
		BarrelLen:  opts.BarrelLen,
		Chambers:   opts.Chambers,
		Cartridges: opts.Cartridges,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mrvlCleanVec3(bMin),
		BoundsMax:  mrvlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrvlWriteGLB(outPath string, opts mrvlOptions) (mrvlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrvlReport{}, errors.New("gen mesh revolver: output path is required")
	}

	built, rep, err := mrvlBuild(opts)
	if err != nil {
		return mrvlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrvlReport{}, fmt.Errorf("gen mesh revolver: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrvlReport{}, fmt.Errorf("gen mesh revolver: mkdir: %w", err)
	}
	if err := mrvlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrvlReport{}, fmt.Errorf("gen mesh revolver: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mrvlBuildRevolver(mats *mrvlMaterials, spec mrvlSpec, opts mrvlOptions) {
	cylHalfL := spec.cylLength * 0.5
	cylR := spec.cylRadius
	barrelLen := spec.barrelBaseLen * opts.BarrelLen
	barrelR := spec.barrelRadius
	frameT := spec.frameThick

	// Bore centerline sits near the top of the cylinder so the top chamber aligns with the barrel.
	boreY := cylR * 0.54
	barrelStartX := cylHalfL + 0.008
	barrelEndX := barrelStartX + barrelLen

	// 1. Fluted cylinder with chamber bores and seated brass cartridge rims.
	mrvlBuildCylinder(mats, cylHalfL, cylR, opts.Chambers)

	// 2. Main receiver frame (window around cylinder, top strap, recoil shield, bottom frame).
	mrvlBuildFrame(mats, spec, cylHalfL, cylR, boreY, frameT)

	// 3. Barrel assembly (round/octagonal barrel, muzzle crown, underlug/ejector, top rib, sights, rail/laser).
	mrvlBuildBarrel(mats, spec, barrelStartX, barrelEndX, boreY, barrelR, cylR, frameT)

	// 4. Hammer, trigger, trigger guard, cylinder release latch, and screws.
	mrvlBuildControls(mats, spec, cylHalfL, cylR, boreY, frameT)

	// 5. Ergonomic grip frame and left/right grip panels.
	mrvlBuildGrip(mats, spec, cylHalfL, cylR, frameT)
}

func mrvlBuildCylinder(mats *mrvlMaterials, cylHalfL, cylR float64, chambers int) {
	// Fluted outer cylinder body centered at origin along X.
	mrvlAddFlutedCylinder(mats.cylinder, -cylHalfL, cylHalfL, cylR, chambers)

	// Center crane / arbor pin running through cylinder.
	mrvlAddCylinder(mats.hardware, mrvlVec3{-cylHalfL - 0.004, 0, 0}, mrvlVec3{cylHalfL + 0.008, 0, 0}, cylR*0.18, cylR*0.18, 12, true, true)

	// Ratchet extractor star at rear of cylinder.
	mrvlAddCylinder(mats.hardware, mrvlVec3{-cylHalfL - 0.002, 0, 0}, mrvlVec3{-cylHalfL + 0.001, 0, 0}, cylR*0.32, cylR*0.32, chambers*2, true, true)

	// Seated brass cartridge rims in the rear face and dark recessed chamber rings at the front.
	pitchR := cylR * 0.54
	rimR := cylR * 0.24
	if chambers == 8 {
		rimR = cylR * 0.19
	} else if chambers == 5 {
		rimR = cylR * 0.27
	}
	for i := 0; i < chambers; i++ {
		ang := math.Pi*0.5 + 2.0*math.Pi*float64(i)/float64(chambers)
		cy := pitchR * math.Sin(ang)
		cz := pitchR * math.Cos(ang)
		// Brass cartridge rim + primer at rear face.
		mrvlAddCylinder(mats.brass, mrvlVec3{-cylHalfL - 0.0018, cy, cz}, mrvlVec3{-cylHalfL + 0.0005, cy, cz}, rimR, rimR, 12, true, true)
		mrvlAddCylinder(mats.hardware, mrvlVec3{-cylHalfL - 0.0021, cy, cz}, mrvlVec3{-cylHalfL - 0.0014, cy, cz}, rimR*0.38, rimR*0.38, 8, true, true)
		// Subtle bullet tip glimpse near front face of each chamber.
		mrvlAddCylinder(mats.brass, mrvlVec3{cylHalfL - 0.003, cy, cz}, mrvlVec3{cylHalfL - 0.0005, cy, cz}, rimR*0.80, rimR*0.62, 10, true, true)
	}
}

func mrvlBuildFrame(mats *mrvlMaterials, spec mrvlSpec, cylHalfL, cylR, boreY, frameT float64) {
	halfT := frameT * 0.5
	topY := cylR + 0.0085
	botY := -cylR - 0.008

	// Top strap bridging rear recoil shield to front barrel lug.
	mrvlAddBox(mats.frame, -cylHalfL-0.016, cylHalfL+0.010, cylR+0.002, topY, -halfT*0.72, halfT*0.72)

	// Front barrel-mount lug (forcing cone housing).
	mrvlAddBox(mats.frame, cylHalfL+0.0015, cylHalfL+0.013, -cylR*0.75, topY, -halfT*0.92, halfT*0.92)

	// Bottom frame bridge under the cylinder.
	mrvlAddBox(mats.frame, -cylHalfL-0.014, cylHalfL+0.012, botY, -cylR-0.0015, -halfT*0.86, halfT*0.86)

	// Rear recoil shield & lockwork housing (extruded 2D profile).
	rearPoly := []mrvlVec2{
		{-cylHalfL - 0.0015, topY},
		{-cylHalfL - 0.022, topY - 0.002},
		{-cylHalfL - 0.044, boreY - 0.004},
		{-cylHalfL - 0.048, -cylR * 0.55},
		{-cylHalfL - 0.030, botY - 0.012},
		{-cylHalfL - 0.0015, botY},
	}
	mrvlAddPolyExtrudeZ(mats.frame, rearPoly, -halfT, halfT)

	// Rounded recoil shield boss behind cylinder.
	mrvlAddCylinder(mats.frame, mrvlVec3{-cylHalfL - 0.012, 0, 0}, mrvlVec3{-cylHalfL - 0.0015, 0, 0}, cylR*1.04, cylR*1.04, 20, true, true)

	// Loading gate on right side (+Z) for western/holster presets.
	if spec.ejectorRod && !spec.bobbedHammer {
		mrvlAddCylinder(mats.hardware, mrvlVec3{-cylHalfL - 0.009, -cylR * 0.15, halfT * 0.72}, mrvlVec3{-cylHalfL - 0.001, -cylR * 0.15, halfT * 0.72}, cylR*0.42, cylR*0.42, 12, true, true)
	}

	// Victorian top-break hinge knuckle at front-bottom and top latch stirrup at rear-top.
	if spec.topBreak {
		mrvlAddCylinder(mats.hardware, mrvlVec3{cylHalfL + 0.010, botY + 0.001, -halfT * 1.15}, mrvlVec3{cylHalfL + 0.010, botY + 0.001, halfT * 1.15}, 0.0065, 0.0065, 14, true, true)
		// Top break release latch stirrup over the rear strap.
		mrvlAddBox(mats.hardware, -cylHalfL-0.022, -cylHalfL-0.004, topY-0.002, topY+0.0065, -halfT*0.95, halfT*0.95)
		mrvlAddCylinder(mats.hardware, mrvlVec3{-cylHalfL - 0.014, topY + 0.003, -halfT * 1.18}, mrvlVec3{-cylHalfL - 0.014, topY + 0.003, halfT * 1.18}, 0.0035, 0.0035, 10, true, true)
	}
}

func mrvlBuildBarrel(mats *mrvlMaterials, spec mrvlSpec, startX, endX, boreY, barrelR, cylR, frameT float64) {
	bLen := endX - startX
	segs := 20
	if spec.barrelOctagon {
		segs = 8
	}

	// Main barrel tube.
	muzzleR := barrelR * 0.90
	if spec.underlug || spec.tacticalRail {
		muzzleR = barrelR * 0.98
	}
	mrvlAddCylinder(mats.frame, mrvlVec3{startX, boreY, 0}, mrvlVec3{endX, boreY, 0}, barrelR, muzzleR, segs, true, true)

	// Recessed dark bore muzzle opening ring (hardware).
	mrvlAddCylinder(mats.hardware, mrvlVec3{endX - 0.002, boreY, 0}, mrvlVec3{endX + 0.0006, boreY, 0}, muzzleR*0.58, muzzleR*0.58, 14, true, true)

	// Under-barrel full underlug shroud (magnum / tactical).
	if spec.underlug {
		lugBot := boreY - barrelR*2.15
		lugTop := boreY - barrelR*0.25
		lugHalfZ := barrelR * 0.72
		if spec.tacticalRail {
			// Slab-sided tactical barrel shroud enclosing the barrel.
			mrvlAddBox(mats.frame, startX, endX-0.004, lugBot, boreY+barrelR*1.05, -barrelR*1.02, barrelR*1.02)
		} else {
			mrvlAddBox(mats.frame, startX, endX-0.003, lugBot, lugTop, -lugHalfZ, lugHalfZ)
			// Beveled front nose of underlug.
			mrvlAddCylinder(mats.frame, mrvlVec3{startX, lugBot + barrelR*0.35, 0}, mrvlVec3{endX - 0.004, lugBot + barrelR*0.35, 0}, barrelR*0.55, barrelR*0.52, 12, true, true)
		}
	}

	// Under-barrel ejector rod & housing (western / snubnose / holster).
	if spec.ejectorRod {
		rodLen := math.Min(bLen*0.72, 0.105)
		rodY := boreY - barrelR*1.22
		if spec.bobbedHammer {
			// Snubnose unshrouded compact ejector rod with knurled tip.
			mrvlAddCylinder(mats.hardware, mrvlVec3{startX - 0.004, rodY, 0}, mrvlVec3{startX + rodLen, rodY, 0}, barrelR*0.28, barrelR*0.28, 10, true, true)
			mrvlAddCylinder(mats.hardware, mrvlVec3{startX + rodLen - 0.004, rodY, 0}, mrvlVec3{startX + rodLen + 0.002, rodY, 0}, barrelR*0.38, barrelR*0.38, 10, true, true)
		} else {
			// Western side-mounted tubular ejector housing & spring rod.
			rodZ := barrelR * 0.58
			mrvlAddCylinder(mats.frame, mrvlVec3{startX, rodY, rodZ}, mrvlVec3{startX + rodLen, rodY, rodZ}, barrelR*0.42, barrelR*0.38, 12, true, true)
			mrvlAddCylinder(mats.hardware, mrvlVec3{startX + rodLen - 0.004, rodY - 0.001, rodZ}, mrvlVec3{startX + rodLen + 0.006, rodY - 0.001, rodZ}, barrelR*0.30, barrelR*0.26, 10, true, true)
		}
	}

	// Top sighting rib (topbreak) or ventilated rib (magnum).
	if spec.ventRib {
		ribBaseY := boreY + barrelR*0.85
		ribTopY := boreY + barrelR*1.48
		ribHalfZ := barrelR * 0.42
		// Top continuous bar.
		mrvlAddBox(mats.frame, startX, endX-0.004, ribTopY-0.0028, ribTopY, -ribHalfZ, ribHalfZ)
		// Ventilated struts.
		posts := mrvlClampInt(int(bLen/0.028)+2, 3, 7)
		for i := 0; i < posts; i++ {
			t := float64(i) / float64(posts-1)
			px := startX + 0.005 + t*(bLen-0.014)
			mrvlAddBox(mats.frame, px-0.0035, px+0.0035, ribBaseY, ribTopY-0.002, -ribHalfZ*0.9, ribHalfZ*0.9)
		}
	} else if spec.topBreak {
		ribTopY := boreY + barrelR*1.22
		mrvlAddBox(mats.frame, startX, endX-0.003, boreY+barrelR*0.75, ribTopY, -barrelR*0.36, barrelR*0.36)
	}

	// Tactical Picatinny top & bottom rails, compensator ports, and under-barrel laser module.
	if spec.tacticalRail {
		railY0 := boreY + barrelR*1.05
		railY1 := railY0 + 0.0045
		railHalfZ := barrelR * 0.68
		mrvlAddBox(mats.hardware, startX-0.042, endX-0.012, railY0, railY0+0.002, -railHalfZ*0.8, railHalfZ*0.8)
		slots := mrvlClampInt(int((bLen+0.030)/0.011), 6, 18)
		for i := 0; i < slots; i++ {
			tx := startX - 0.038 + float64(i)*((bLen+0.022)/float64(slots))
			mrvlAddBox(mats.hardware, tx, tx+0.0055, railY0+0.0015, railY1, -railHalfZ, railHalfZ)
		}
	}

	if spec.compensator {
		// Angled muzzle brake vents on top-sides near muzzle.
		for i := 0; i < 3; i++ {
			px := endX - 0.026 + float64(i)*0.0075
			mrvlAddBox(mats.hardware, px, px+0.0035, boreY+barrelR*0.70, boreY+barrelR*1.12, -barrelR*1.06, barrelR*1.06)
		}
	}

	if spec.laserModule {
		lasLen := math.Min(bLen*0.48, 0.056)
		lasX0 := startX + bLen*0.18
		lasX1 := lasX0 + lasLen
		lasY := boreY - barrelR*2.85
		mrvlAddBox(mats.hardware, lasX0, lasX1, lasY-0.007, boreY-barrelR*2.05, -0.009, 0.009)
		mrvlAddCylinder(mats.hardware, mrvlVec3{lasX0 + 0.004, lasY, 0}, mrvlVec3{lasX1 + 0.003, lasY, 0}, 0.0068, 0.0068, 12, true, true)
		// Emissive laser emitter lens.
		mrvlAddCylinder(mats.laser, mrvlVec3{lasX1 + 0.002, lasY, 0}, mrvlVec3{lasX1 + 0.0045, lasY, 0}, 0.0042, 0.0042, 12, true, true)
	}

	// Front sight blade / ramp.
	sightBaseY := boreY + barrelR*0.88
	if spec.ventRib {
		sightBaseY = boreY + barrelR*1.46
	} else if spec.topBreak {
		sightBaseY = boreY + barrelR*1.20
	} else if spec.tacticalRail {
		sightBaseY = boreY + barrelR*1.05 + 0.004
	}
	sightPoly := []mrvlVec2{
		{endX - 0.020, sightBaseY},
		{endX - 0.004, sightBaseY},
		{endX - 0.005, sightBaseY + 0.0085},
		{endX - 0.011, sightBaseY + 0.0070},
	}
	mrvlAddPolyExtrudeZ(mats.hardware, sightPoly, -0.0018, 0.0018)

	// Rear sight notch ears on rear top strap.
	rearX := -spec.cylLength*0.5 - 0.016
	rearTopY := cylR + 0.0085
	mrvlAddBox(mats.hardware, rearX-0.006, rearX+0.002, rearTopY, rearTopY+0.0035, -frameT*0.36, -0.0016)
	mrvlAddBox(mats.hardware, rearX-0.006, rearX+0.002, rearTopY, rearTopY+0.0035, 0.0016, frameT*0.36)
}

func mrvlBuildControls(mats *mrvlMaterials, spec mrvlSpec, cylHalfL, cylR, boreY, frameT float64) {
	halfT := frameT * 0.5
	botY := -cylR - 0.008

	// 1. Hammer (curved spur or compact bobbed).
	hx := -cylHalfL - 0.022
	hy := cylR + 0.004
	if spec.bobbedHammer {
		hamPoly := []mrvlVec2{
			{hx + 0.006, hy - 0.006},
			{hx - 0.008, hy + 0.006},
			{hx - 0.016, hy + 0.002},
			{hx - 0.010, hy - 0.012},
		}
		mrvlAddPolyExtrudeZ(mats.hardware, hamPoly, -0.0035, 0.0035)
	} else {
		hamPoly := []mrvlVec2{
			{hx + 0.006, hy - 0.008},
			{hx - 0.004, hy + 0.012},
			{hx - 0.022, hy + 0.018},
			{hx - 0.025, hy + 0.012},
			{hx - 0.012, hy + 0.004},
			{hx - 0.012, hy - 0.010},
		}
		mrvlAddPolyExtrudeZ(mats.hardware, hamPoly, -0.0036, 0.0036)
	}

	// 2. Trigger guard (oval loop or angular tactical guard).
	tgX0 := -cylHalfL - 0.032
	tgX1 := cylHalfL * 0.35
	tgTop := botY + 0.002
	tgBot := botY - 0.026
	tgHalfZ := halfT * 0.45

	if spec.tacticalRail {
		// Angular tactical trigger guard.
		mrvlAddBox(mats.frame, tgX0, tgX1+0.004, tgBot, tgBot+0.0045, -tgHalfZ, tgHalfZ)
		mrvlAddBox(mats.frame, tgX1, tgX1+0.0045, tgBot, tgTop, -tgHalfZ, tgHalfZ)
		mrvlAddBox(mats.frame, tgX0, tgX0+0.0045, tgBot, tgTop-0.004, -tgHalfZ, tgHalfZ)
	} else {
		// Curved oval trigger guard built from segments.
		cx := (tgX0 + tgX1) * 0.5
		rx := (tgX1 - tgX0) * 0.5
		ry := tgTop - tgBot
		steps := 14
		for i := 0; i < steps; i++ {
			a0 := math.Pi + math.Pi*float64(i)/float64(steps)
			a1 := math.Pi + math.Pi*float64(i+1)/float64(steps)
			p0 := mrvlVec3{cx + rx*math.Cos(a0), tgTop + ry*math.Sin(a0), 0}
			p1 := mrvlVec3{cx + rx*math.Cos(a1), tgTop + ry*math.Sin(a1), 0}
			mrvlAddCylinder(mats.frame, p0, p1, tgHalfZ*0.65, tgHalfZ*0.65, 8, true, true)
		}
	}

	// 3. Curved trigger blade inside trigger guard.
	trigX := (tgX0+tgX1)*0.5 - 0.003
	trigPoly := []mrvlVec2{
		{trigX + 0.004, tgTop + 0.001},
		{trigX - 0.002, tgTop + 0.001},
		{trigX - 0.005, tgBot + 0.011},
		{trigX + 0.003, tgBot + 0.005},
		{trigX + 0.006, tgBot + 0.008},
		{trigX + 0.001, tgBot + 0.013},
	}
	mrvlAddPolyExtrudeZ(mats.hardware, trigPoly, -0.0024, 0.0024)

	// 4. Cylinder release thumb latch on left side (-Z).
	mrvlAddBox(mats.hardware, -cylHalfL-0.024, -cylHalfL-0.008, -0.004, 0.006, -halfT-0.0035, -halfT+0.001)

	// 5. Sideplate screws on both sides of receiver.
	screwPos := [][2]float64{
		{-cylHalfL - 0.014, -cylR * 0.35},
		{-cylHalfL - 0.028, boreY * 0.25},
		{-cylHalfL - 0.010, botY + 0.003},
	}
	for _, sp := range screwPos {
		mrvlAddCylinder(mats.hardware, mrvlVec3{sp[0], sp[1], -halfT - 0.0008}, mrvlVec3{sp[0], sp[1], halfT + 0.0008}, 0.0022, 0.0022, 8, true, true)
	}
}

func mrvlBuildGrip(mats *mrvlMaterials, spec mrvlSpec, cylHalfL, cylR, frameT float64) {
	halfT := frameT * 0.5
	rake := spec.gripRakeDeg * math.Pi / 180.0
	dx := -math.Sin(rake) * spec.gripLen
	dy := -math.Cos(rake) * spec.gripLen

	// Anchor at rear-bottom of receiver.
	ax := -cylHalfL - 0.036
	ay := -cylR * 0.15

	// Metal grip tang/strap spine (slightly thinner than grip panels).
	backTop := mrvlVec2{ax - 0.006, ay + 0.014}
	frontTop := mrvlVec2{ax + 0.018, ay - 0.008}
	backMid := mrvlVec2{ax + dx*0.52 - 0.014, ay + dy*0.52 + 0.002}
	frontMid := mrvlVec2{ax + dx*0.48 + 0.013, ay + dy*0.48 - 0.006}
	backBot := mrvlVec2{ax + dx - 0.018, ay + dy + 0.006}
	frontBot := mrvlVec2{ax + dx + 0.018, ay + dy - 0.005}

	tangPoly := []mrvlVec2{backTop, frontTop, frontMid, frontBot, backBot, backMid}
	mrvlAddPolyExtrudeZ(mats.frame, tangPoly, -halfT*0.72, halfT*0.72)

	// Left and right contoured grip panels (flared slightly wider toward the butt).
	panelThick := halfT * 1.28
	if spec.rubberGrip {
		panelThick = halfT * 1.42
	}
	// Outer grip silhouette slightly inset from top/bottom tang edges.
	pBackTop := mrvlVec2{backTop.x + 0.002, backTop.y - 0.003}
	pFrontTop := mrvlVec2{frontTop.x - 0.002, frontTop.y - 0.002}
	pFrontMid := mrvlVec2{frontMid.x + 0.001, frontMid.y}
	pFrontBot := mrvlVec2{frontBot.x - 0.002, frontBot.y + 0.002}
	pBackBot := mrvlVec2{backBot.x + 0.002, backBot.y + 0.002}
	pBackMid := mrvlVec2{backMid.x - 0.001, backMid.y}

	panelPoly := []mrvlVec2{pBackTop, pFrontTop, pFrontMid, pFrontBot, pBackBot, pBackMid}
	mrvlAddPolyExtrudeZ(mats.grip, panelPoly, halfT*0.55, panelThick)
	mrvlAddPolyExtrudeZ(mats.grip, panelPoly, -panelThick, -halfT*0.55)

	// Ergonomic finger-groove ridges on front strap for magnum/tactical rubber grips.
	if spec.rubberGrip {
		for i := 0; i < 3; i++ {
			t := 0.24 + float64(i)*0.24
			gx := frontTop.x + (frontBot.x-frontTop.x)*t
			gy := frontTop.y + (frontBot.y-frontTop.y)*t
			mrvlAddCylinder(mats.grip, mrvlVec3{gx, gy, -panelThick * 0.90}, mrvlVec3{gx, gy, panelThick * 0.90}, 0.0042, 0.0042, 10, true, true)
		}
	}

	// Checkering ribs on snubnose grip panels.
	if spec.checkeredGrip {
		for i := 0; i < 4; i++ {
			t := 0.25 + float64(i)*0.16
			cx := (pBackTop.x+pFrontTop.x)*0.5 + dx*t
			cy := (pBackTop.y+pFrontTop.y)*0.5 + dy*t
			mrvlAddBox(mats.grip, cx-0.007, cx+0.007, cy-0.0014, cy+0.0014, panelThick-0.0005, panelThick+0.0012)
			mrvlAddBox(mats.grip, cx-0.007, cx+0.007, cy-0.0014, cy+0.0014, -panelThick-0.0012, -panelThick+0.0005)
		}
	}

	// Grip medallion / screw brass accent on both panels.
	midX := (pBackMid.x + pFrontMid.x) * 0.5
	midY := (pBackMid.y + pFrontMid.y) * 0.5
	mrvlAddCylinder(mats.brass, mrvlVec3{midX, midY, -panelThick - 0.0008}, mrvlVec3{midX, midY, panelThick + 0.0008}, 0.0034, 0.0034, 12, true, true)

	// Lanyard ring at butt for Victorian topbreak.
	if spec.topBreak {
		buttX := (backBot.x + frontBot.x) * 0.5
		buttY := (backBot.y + frontBot.y) * 0.5
		mrvlAddCylinder(mats.hardware, mrvlVec3{buttX, buttY - 0.005, -0.004}, mrvlVec3{buttX, buttY - 0.005, 0.004}, 0.0055, 0.0055, 12, true, true)
	}
}

func mrvlBuildHolster(mats *mrvlMaterials, spec mrvlSpec) {
	// Leather western holster resting flat on y = 0 beside the revolver at Z = -0.105.
	hz := -0.105
	hBaseY := 0.0
	hThick := 0.036

	// Tapered holster scabbard body along X.
	scabPoly := []mrvlVec2{
		{-0.065, hBaseY + 0.004},
		{0.115, hBaseY + 0.002},
		{0.125, hBaseY + 0.016},
		{0.095, hBaseY + 0.034},
		{-0.055, hBaseY + 0.044},
		{-0.075, hBaseY + 0.024},
	}
	mrvlAddPolyExtrudeZ(mats.holster, scabPoly, hz-hThick*0.5, hz+hThick*0.5)

	// Leather backing skirt & belt loop strap.
	mrvlAddBox(mats.holster, -0.085, 0.055, hBaseY, hBaseY+0.008, hz-0.048, hz+0.046)
	// Gunbelt segment curving alongside the holster.
	mrvlAddBox(mats.holster, -0.135, 0.145, hBaseY, hBaseY+0.010, hz-0.064, hz-0.030)

	// Brass belt buckle at front of belt segment.
	mrvlAddBox(mats.brass, 0.125, 0.152, hBaseY+0.001, hBaseY+0.014, hz-0.067, hz-0.027)
	mrvlAddBox(mats.hardware, 0.132, 0.146, hBaseY+0.005, hBaseY+0.015, hz-0.050, hz-0.044)

	// Brass rivets along holster seam.
	for i := 0; i < 4; i++ {
		rx := -0.050 + float64(i)*0.045
		mrvlAddCylinder(mats.brass, mrvlVec3{rx, hBaseY + 0.006, hz + hThick*0.5 + 0.002}, mrvlVec3{rx, hBaseY + 0.012, hz + hThick*0.5 + 0.002}, 0.0032, 0.0032, 10, true, true)
	}

	// Four brass cartridges tucked into gunbelt loops.
	for i := 0; i < 4; i++ {
		cx := -0.095 + float64(i)*0.018
		mrvlAddCartridgeVertical(mats, cx, hBaseY+0.010, hz-0.047)
	}
	_ = spec
}

func mrvlBuildLooseCartridges(mats *mrvlMaterials, spec mrvlSpec, count int, rng *mrvlRNG) {
	// Place loose brass cartridges resting cleanly on y = 0 along +Z beside the revolver.
	caseR := 0.0052
	baseZ := 0.058
	startX := -0.045
	stepX := 0.024
	if spec.barrelBaseLen < 0.08 {
		stepX = 0.020
	}

	for i := 0; i < count; i++ {
		row := i / 6
		col := i % 6
		cx := startX + float64(col)*stepX + (rng.float64()-0.5)*0.008
		cz := baseZ + float64(row)*0.036 + (rng.float64()-0.5)*0.008
		yaw := (rng.float64()*2.0 - 1.0) * 0.65
		mrvlAddCartridgeLying(mats, cx, cz, caseR, yaw)
	}
}

func mrvlAddCartridgeLying(mats *mrvlMaterials, cx, cz, r, yaw float64) {
	// Cartridge lies horizontally with its lowest point resting cleanly on y = 0.
	rimR := r * 1.14
	y := rimR
	dx := math.Cos(yaw)
	dz := math.Sin(yaw)

	caseLen := 0.026
	noseLen := 0.011

	p0 := mrvlVec3{cx - dx*(caseLen*0.5+0.002), y, cz - dz*(caseLen*0.5+0.002)}
	p1 := mrvlVec3{cx - dx*(caseLen*0.5), y, cz - dz*(caseLen*0.5)}
	p2 := mrvlVec3{cx + dx*(caseLen*0.5), y, cz + dz*(caseLen*0.5)}
	p3 := mrvlVec3{cx + dx*(caseLen*0.5+noseLen*0.65), y, cz + dz*(caseLen*0.5+noseLen*0.65)}
	p4 := mrvlVec3{cx + dx*(caseLen*0.5+noseLen), y, cz + dz*(caseLen*0.5+noseLen)}

	// Rim, casing, and tapered ogive bullet tip.
	mrvlAddCylinder(mats.brass, p0, p1, rimR, rimR, 12, true, true)
	mrvlAddCylinder(mats.brass, p1, p2, r, r*0.98, 12, true, true)
	mrvlAddCylinder(mats.hardware, p2, p3, r*0.92, r*0.68, 12, true, true)
	mrvlAddCylinder(mats.hardware, p3, p4, r*0.68, r*0.18, 12, true, true)
}

func mrvlAddCartridgeVertical(mats *mrvlMaterials, x, baseY, z float64) {
	r := 0.0048
	rimR := r * 1.14
	mrvlAddCylinder(mats.brass, mrvlVec3{x, baseY, z}, mrvlVec3{x, baseY + 0.002, z}, rimR, rimR, 10, true, true)
	mrvlAddCylinder(mats.brass, mrvlVec3{x, baseY + 0.002, z}, mrvlVec3{x, baseY + 0.026, z}, r, r*0.97, 10, true, true)
	mrvlAddCylinder(mats.hardware, mrvlVec3{x, baseY + 0.026, z}, mrvlVec3{x, baseY + 0.036, z}, r*0.90, r*0.20, 10, true, true)
}

// mrvlAddFlutedCylinder builds a cylinder along X from x0 to x1 with concave flutes between chambers.
func mrvlAddFlutedCylinder(m *mrvlSubmesh, x0, x1, radius float64, chambers int) {
	segs := chambers * 8
	length := x1 - x0
	if length <= 1e-9 || radius <= 1e-9 {
		return
	}

	// Build 4 axial rings: rear bevel, flute start, flute end, front bevel.
	bevel := math.Min(length*0.08, 0.0025)
	fluteStart := x0 + length*0.16
	fluteEnd := x1 - length*0.10
	xs := []float64{x0, x0 + bevel, fluteStart, fluteEnd, x1 - bevel, x1}
	rScale := []float64{0.93, 1.0, 1.0, 1.0, 1.0, 0.93}
	fluteWeight := []float64{0.0, 0.0, 1.0, 1.0, 0.0, 0.0}

	ringVerts := make([][]uint32, len(xs))
	for ri, x := range xs {
		ringVerts[ri] = make([]uint32, segs+1)
		u := (x - x0) / length
		for s := 0; s <= segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			// Place flutes centered midway between adjacent chamber angles.
			// Chambers sit at pi/2 + k*2pi/chambers; flutes sit halfway between them.
			phase := (a - math.Pi*0.5) * float64(chambers)
			// cos(phase) is +1 at chambers, -1 midway between chambers.
			fluteFactor := 0.0
			if c := -math.Cos(phase); c > 0.15 {
				t := (c - 0.15) / 0.85
				fluteFactor = t * t
			}
			r := radius * rScale[ri] * (1.0 - 0.14*fluteWeight[ri]*fluteFactor)
			py := r * math.Sin(a)
			pz := r * math.Cos(a)
			ny := math.Sin(a)
			nz := math.Cos(a)
			ringVerts[ri][s] = m.addVertex(x, py, pz, 0, ny, nz, u, float64(s)/float64(segs))
		}
	}

	for ri := 0; ri < len(xs)-1; ri++ {
		for s := 0; s < segs; s++ {
			v00 := ringVerts[ri][s]
			v01 := ringVerts[ri][s+1]
			v10 := ringVerts[ri+1][s]
			v11 := ringVerts[ri+1][s+1]
			m.addTri(v00, v10, v11)
			m.addTri(v00, v11, v01)
		}
	}

	// Rear cap (-X normal) and front cap (+X normal).
	rearCenter := m.addVertex(x0, 0, 0, -1, 0, 0, 0.5, 0.5)
	frontCenter := m.addVertex(x1, 0, 0, 1, 0, 0, 0.5, 0.5)
	rearRing := make([]uint32, segs+1)
	frontRing := make([]uint32, segs+1)
	rCap := radius * rScale[0]
	for s := 0; s <= segs; s++ {
		a := 2.0 * math.Pi * float64(s) / float64(segs)
		py := rCap * math.Sin(a)
		pz := rCap * math.Cos(a)
		u := 0.5 + 0.5*math.Cos(a)
		v := 0.5 + 0.5*math.Sin(a)
		rearRing[s] = m.addVertex(x0, py, pz, -1, 0, 0, u, v)
		frontRing[s] = m.addVertex(x1, py, pz, 1, 0, 0, u, v)
	}
	for s := 0; s < segs; s++ {
		m.addTri(rearCenter, rearRing[s], rearRing[s+1])
		m.addTri(frontCenter, frontRing[s+1], frontRing[s])
	}
}

func (m *mrvlSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrvlNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrvlSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mrvlAddQuad(m *mrvlSubmesh, p0, p1, p2, p3 mrvlVec3, nx, ny, nz float64) {
	v0 := m.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
	v1 := m.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
	v2 := m.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
	v3 := m.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func mrvlAddBox(m *mrvlSubmesh, x0, x1, y0, y1, z0, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// +Z front
	mrvlAddQuad(m, mrvlVec3{x0, y0, z1}, mrvlVec3{x1, y0, z1}, mrvlVec3{x1, y1, z1}, mrvlVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	mrvlAddQuad(m, mrvlVec3{x1, y0, z0}, mrvlVec3{x0, y0, z0}, mrvlVec3{x0, y1, z0}, mrvlVec3{x1, y1, z0}, 0, 0, -1)
	// +X right
	mrvlAddQuad(m, mrvlVec3{x1, y0, z1}, mrvlVec3{x1, y0, z0}, mrvlVec3{x1, y1, z0}, mrvlVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	mrvlAddQuad(m, mrvlVec3{x0, y0, z0}, mrvlVec3{x0, y0, z1}, mrvlVec3{x0, y1, z1}, mrvlVec3{x0, y1, z0}, -1, 0, 0)
	// +Y top
	mrvlAddQuad(m, mrvlVec3{x0, y1, z1}, mrvlVec3{x1, y1, z1}, mrvlVec3{x1, y1, z0}, mrvlVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	mrvlAddQuad(m, mrvlVec3{x0, y0, z0}, mrvlVec3{x1, y0, z0}, mrvlVec3{x1, y0, z1}, mrvlVec3{x0, y0, z1}, 0, -1, 0)
}

func mrvlAddCylinder(m *mrvlSubmesh, p0, p1 mrvlVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v) perpendicular to axis a.
	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		ux, uy, uz = mrvlCross(0, 1, 0, ax, ay, az)
	} else {
		ux, uy, uz = mrvlCross(1, 0, 0, ax, ay, az)
	}
	ux, uy, uz = mrvlNormalize3(ux, uy, uz)
	vx, vy, vz := mrvlCross(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mrvlNormalize3(vx, vy, vz)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		ang := 2.0 * math.Pi * float64(s) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		nx, ny, nz := mrvlNormalize3(rx+slope*ax, ry+slope*ay, rz+slope*az)
		uCoord := float64(s) / float64(segs)
		ring0[s] = m.addVertex(p0.x+r0*rx, p0.y+r0*ry, p0.z+r0*rz, nx, ny, nz, uCoord, 0)
		ring1[s] = m.addVertex(p1.x+r1*rx, p1.y+r1*ry, p1.z+r1*rz, nx, ny, nz, uCoord, 1)
	}
	for s := 0; s < segs; s++ {
		m.addTri(ring0[s], ring1[s+1], ring1[s])
		m.addTri(ring0[s], ring0[s+1], ring1[s+1])
	}

	if cap0 && r0 > 1e-9 {
		cIdx := m.addVertex(p0.x, p0.y, p0.z, -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			capRing[s] = m.addVertex(p0.x+r0*rx, p0.y+r0*ry, p0.z+r0*rz, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capRing[s+1], capRing[s])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			capRing[s] = m.addVertex(p1.x+r1*rx, p1.y+r1*ry, p1.z+r1*rz, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.addTri(cIdx, capRing[s], capRing[s+1])
		}
	}
}

// mrvlAddPolyExtrudeZ extrudes a simple 2D XY polygon along Z from z0 to z1 with clean caps and side walls.
func mrvlAddPolyExtrudeZ(m *mrvlSubmesh, poly []mrvlVec2, z0, z1 float64) {
	if len(poly) < 3 {
		return
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}

	// Ensure CCW winding in XY so front (+Z) and back (-Z) faces have outward normals.
	pts := make([]mrvlVec2, len(poly))
	copy(pts, poly)
	if mrvlSignedArea2D(pts) < 0 {
		for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	// Compute XY bounds for normalized UVs.
	minX, minY := pts[0].x, pts[0].y
	maxX, maxY := pts[0].x, pts[0].y
	for _, p := range pts {
		if p.x < minX {
			minX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	spanX := math.Max(maxX-minX, 1e-6)
	spanY := math.Max(maxY-minY, 1e-6)

	tris := mrvlTriangulate2D(pts)
	frontVerts := make([]uint32, len(pts))
	backVerts := make([]uint32, len(pts))
	for i, p := range pts {
		u := (p.x - minX) / spanX
		v := (p.y - minY) / spanY
		frontVerts[i] = m.addVertex(p.x, p.y, z1, 0, 0, 1, u, v)
		backVerts[i] = m.addVertex(p.x, p.y, z0, 0, 0, -1, u, v)
	}
	for i := 0; i+2 < len(tris); i += 3 {
		a, b, c := tris[i], tris[i+1], tris[i+2]
		m.addTri(frontVerts[a], frontVerts[b], frontVerts[c])
		m.addTri(backVerts[a], backVerts[c], backVerts[b])
	}

	// Side walls around the perimeter.
	n := len(pts)
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		ex, ey := p1.x-p0.x, p1.y-p0.y
		// Outward normal for CCW polygon is (ey, -ex).
		nx, ny, nz := mrvlNormalize3(ey, -ex, 0)
		mrvlAddQuad(
			m,
			mrvlVec3{p0.x, p0.y, z0},
			mrvlVec3{p1.x, p1.y, z0},
			mrvlVec3{p1.x, p1.y, z1},
			mrvlVec3{p0.x, p0.y, z1},
			nx, ny, nz,
		)
	}
}

func mrvlSignedArea2D(pts []mrvlVec2) float64 {
	area := 0.0
	n := len(pts)
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		area += p0.x*p1.y - p1.x*p0.y
	}
	return 0.5 * area
}

func mrvlTriangulate2D(pts []mrvlVec2) []int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := 0; i < n; i++ {
		idx[i] = i
	}
	tris := make([]int, 0, (n-2)*3)
	guard := n * n
	for len(idx) > 3 && guard > 0 {
		guard--
		earFound := false
		m := len(idx)
		for i := 0; i < m; i++ {
			ia := idx[(i+m-1)%m]
			ib := idx[i]
			ic := idx[(i+1)%m]
			a, b, c := pts[ia], pts[ib], pts[ic]
			if mrvlCross2D(a, b, c) <= 1e-12 {
				continue
			}
			contains := false
			for j := 0; j < m; j++ {
				ip := idx[j]
				if ip == ia || ip == ib || ip == ic {
					continue
				}
				if mrvlPointInTri2D(pts[ip], a, b, c) {
					contains = true
					break
				}
			}
			if contains {
				continue
			}
			tris = append(tris, ia, ib, ic)
			idx = append(idx[:i], idx[i+1:]...)
			earFound = true
			break
		}
		if !earFound {
			break
		}
	}
	if len(idx) == 3 {
		tris = append(tris, idx[0], idx[1], idx[2])
	} else if len(idx) > 3 {
		// Fan fallback for degenerate polygons.
		for i := 1; i+1 < len(idx); i++ {
			tris = append(tris, idx[0], idx[i], idx[i+1])
		}
	}
	return tris
}

func mrvlCross2D(a, b, c mrvlVec2) float64 {
	return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
}

func mrvlPointInTri2D(p, a, b, c mrvlVec2) bool {
	c1 := mrvlCross2D(a, b, p)
	c2 := mrvlCross2D(b, c, p)
	c3 := mrvlCross2D(c, a, p)
	return c1 >= -1e-12 && c2 >= -1e-12 && c3 >= -1e-12
}

func mrvlMinY(subs ...*mrvlSubmesh) float64 {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	return minY
}

func mrvlTranslateAll(dx, dy, dz float64, subs ...*mrvlSubmesh) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X += fx
			s.positions[i].Y += fy
			s.positions[i].Z += fz
		}
	}
}

func mrvlScaleAll(factor float64, subs ...*mrvlSubmesh) {
	ff := float32(factor)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X *= ff
			s.positions[i].Y *= ff
			s.positions[i].Z *= ff
		}
	}
}

func mrvlCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mrvlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mrvlClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrvlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrvlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrvlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrvlCleanZero(v[0]), mrvlCleanZero(v[1]), mrvlCleanZero(v[2])}
}

func mrvlSRGB(r, g, b float64) [3]float64 {
	return [3]float64{mrvlSRGBToLinear(r), mrvlSRGBToLinear(g), mrvlSRGBToLinear(b)}
}

func mrvlSRGBToLinear(c float64) float64 {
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

type mrvlRNG struct {
	state uint64
}

func mrvlNewRNG(seed int64) *mrvlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrvlRNG{state: s}
}

func (r *mrvlRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrvlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mrvlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshrevolver-*.tmp")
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
