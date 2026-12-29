package meshsh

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
	mshwDefaultPreset = "galleon"
	mshwDefaultScale  = 1.0
	mshwDefaultSpokes = 0
	mshwDefaultAngle  = 0.0
	mshwDefaultSeed   = int64(1)
)

var MeshshipwheelCommand = &clikit.Command{
	Name:    "meshshipwheel",
	Summary: "Generate procedural sailing-ship helm wheel, double warship station, brass yacht wheel, telegraph console, wall wheel, and airship helm GLBs",
	Define:  mshwWheelDefine,
}

type mshwOptions struct {
	preset   string
	scale    float64
	spokes   int
	angle    float64
	binnacle bool
	finish   string
	seed     int64
}

type mshwReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Spokes    int        `json:"spokes"`
	Angle     float64    `json:"angle"`
	Binnacle  bool       `json:"binnacle"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mshwWheelResult struct {
	clikit.Result
	mshwReport
}

func mshwWheelDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		spokes   int
		angle    float64
		binnacle bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mshwDefaultPreset, "ship wheel `style`: galleon, double, brass, telegraph, wall, or airship")
	fs.Float64Var(&scale, "scale", mshwDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&spokes, "spokes", mshwDefaultSpokes, "number of turned wheel `spokes`: 6, 8, or 10 (0 uses style default)")
	fs.Float64Var(&angle, "angle", mshwDefaultAngle, "wheel rotation `angle` in degrees (0..360)")
	fs.BoolVar(&binnacle, "binnacle", false, "include a brass compass binnacle pedestal ahead of the wheel")
	fs.StringVar(&finish, "finish", "", "material `finish`: mahogany, oak, weathered, brass, or steampunk (empty uses style default)")
	fs.Int64Var(&seed, "seed", mshwDefaultSeed, "deterministic PRNG `seed` for subtle detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shipwheel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shipwheel needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "galleon", "double", "brass", "telegraph", "wall", "airship":
		default:
			return clikit.Usagef("-style must be galleon, double, brass, telegraph, wall, or airship, got %q", preset)
		}

		if !mshwIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		if spokes != 0 && spokes != 6 && spokes != 8 && spokes != 10 {
			return clikit.Usagef("-spokes must be 6, 8, or 10 (or 0 for style default), got %d", spokes)
		}

		if !mshwIsFinite(angle) || angle < 0 || angle > 360 {
			return clikit.Usagef("-angle must be in [0, 360], got %v", angle)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "mahogany", "oak", "weathered", "brass", "steampunk":
			default:
				return clikit.Usagef("-finish must be mahogany, oak, weathered, brass, or steampunk, got %q", finish)
			}
		}

		opts := mshwOptions{
			preset:   preset,
			scale:    scale,
			spokes:   spokes,
			angle:    angle,
			binnacle: binnacle,
			finish:   finish,
			seed:     seed,
		}

		rep, err := mshwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshwWheelResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshshipwheel"},
			mshwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, spokes=%d, angle=%.1f, binnacle=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Spokes, rep.Angle, rep.Binnacle, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mshwPalette struct {
	woodColor   [3]float32
	woodRough   float32
	woodMetal   float32
	brassColor  [3]float32
	brassRough  float32
	brassMetal  float32
	timberColor [3]float32
	timberRough float32
	timberMetal float32
	ropeColor   [3]float32
	ropeRough   float32
	ironColor   [3]float32
	ironRough   float32
	ironMetal   float32
	glassColor  [3]float32
	glassRough  float32
	glassMetal  float32
}

func mshwDefaultFinishForPreset(preset string) string {
	switch preset {
	case "double":
		return "oak"
	case "brass":
		return "brass"
	case "airship":
		return "steampunk"
	default:
		return "mahogany"
	}
}

func mshwDefaultSpokesForPreset(preset string) int {
	if preset == "brass" {
		return 6
	}
	return 8
}

func mshwFinishPalette(finish string) mshwPalette {
	switch finish {
	case "oak":
		return mshwPalette{
			woodColor:   mshwSRGB(0x8e, 0x62, 0x35),
			woodRough:   0.52,
			woodMetal:   0.02,
			brassColor:  mshwSRGB(0xc8, 0x9b, 0x42),
			brassRough:  0.28,
			brassMetal:  0.90,
			timberColor: mshwSRGB(0x4a, 0x35, 0x20),
			timberRough: 0.78,
			timberMetal: 0.02,
			ropeColor:   mshwSRGB(0xb3, 0x99, 0x6d),
			ropeRough:   0.92,
			ironColor:   mshwSRGB(0x2d, 0x30, 0x34),
			ironRough:   0.54,
			ironMetal:   0.82,
			glassColor:  mshwSRGB(0xd8, 0xe8, 0xe4),
			glassRough:  0.10,
			glassMetal:  0.08,
		}
	case "weathered":
		return mshwPalette{
			woodColor:   mshwSRGB(0x7c, 0x77, 0x6c),
			woodRough:   0.86,
			woodMetal:   0.01,
			brassColor:  mshwSRGB(0x6d, 0x86, 0x6e),
			brassRough:  0.58,
			brassMetal:  0.62,
			timberColor: mshwSRGB(0x4c, 0x49, 0x42),
			timberRough: 0.90,
			timberMetal: 0.01,
			ropeColor:   mshwSRGB(0x98, 0x8e, 0x76),
			ropeRough:   0.95,
			ironColor:   mshwSRGB(0x42, 0x3a, 0x34),
			ironRough:   0.74,
			ironMetal:   0.64,
			glassColor:  mshwSRGB(0xb8, 0xc8, 0xc2),
			glassRough:  0.24,
			glassMetal:  0.05,
		}
	case "brass":
		return mshwPalette{
			woodColor:   mshwSRGB(0x4b, 0x26, 0x16),
			woodRough:   0.36,
			woodMetal:   0.02,
			brassColor:  mshwSRGB(0xe2, 0xb8, 0x4e),
			brassRough:  0.16,
			brassMetal:  0.96,
			timberColor: mshwSRGB(0x36, 0x20, 0x15),
			timberRough: 0.56,
			timberMetal: 0.03,
			ropeColor:   mshwSRGB(0xc4, 0xad, 0x82),
			ropeRough:   0.88,
			ironColor:   mshwSRGB(0x3a, 0x3e, 0x44),
			ironRough:   0.40,
			ironMetal:   0.88,
			glassColor:  mshwSRGB(0xe4, 0xf2, 0xf4),
			glassRough:  0.06,
			glassMetal:  0.10,
		}
	case "steampunk":
		return mshwPalette{
			woodColor:   mshwSRGB(0x48, 0x2c, 0x1c),
			woodRough:   0.48,
			woodMetal:   0.03,
			brassColor:  mshwSRGB(0xc9, 0x7f, 0x3a),
			brassRough:  0.26,
			brassMetal:  0.92,
			timberColor: mshwSRGB(0x2f, 0x21, 0x18),
			timberRough: 0.72,
			timberMetal: 0.04,
			ropeColor:   mshwSRGB(0x8d, 0x74, 0x52),
			ropeRough:   0.90,
			ironColor:   mshwSRGB(0x28, 0x2a, 0x30),
			ironRough:   0.48,
			ironMetal:   0.88,
			glassColor:  mshwSRGB(0xe8, 0xdc, 0xb4),
			glassRough:  0.10,
			glassMetal:  0.08,
		}
	default: // mahogany
		return mshwPalette{
			woodColor:   mshwSRGB(0x6e, 0x26, 0x18),
			woodRough:   0.34,
			woodMetal:   0.02,
			brassColor:  mshwSRGB(0xd8, 0xa9, 0x44),
			brassRough:  0.20,
			brassMetal:  0.94,
			timberColor: mshwSRGB(0x3c, 0x24, 0x17),
			timberRough: 0.72,
			timberMetal: 0.02,
			ropeColor:   mshwSRGB(0xba, 0x9e, 0x6c),
			ropeRough:   0.92,
			ironColor:   mshwSRGB(0x2b, 0x2d, 0x32),
			ironRough:   0.52,
			ironMetal:   0.84,
			glassColor:  mshwSRGB(0xd8, 0xeb, 0xe8),
			glassRough:  0.08,
			glassMetal:  0.08,
		}
	}
}

type mshwNormalizedOpts struct {
	preset   string
	finish   string
	scale    float64
	spokes   int
	angle    float64
	binnacle bool
	seed     int64
}

func mshwNormalizeOptions(opts mshwOptions) (mshwNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.preset))
	if preset == "" {
		preset = mshwDefaultPreset
	}
	switch preset {
	case "galleon", "double", "brass", "telegraph", "wall", "airship":
	default:
		return mshwNormalizedOpts{}, fmt.Errorf("gen mesh shipwheel: unsupported style %q", opts.preset)
	}

	if !mshwIsFinite(opts.scale) || opts.scale <= 0 {
		return mshwNormalizedOpts{}, fmt.Errorf("gen mesh shipwheel: scale must be finite and > 0, got %v", opts.scale)
	}

	spokes := opts.spokes
	if spokes == 0 {
		spokes = mshwDefaultSpokesForPreset(preset)
	}
	if spokes != 6 && spokes != 8 && spokes != 10 {
		return mshwNormalizedOpts{}, fmt.Errorf("gen mesh shipwheel: spokes must be 6, 8, or 10, got %d", opts.spokes)
	}

	if !mshwIsFinite(opts.angle) || opts.angle < 0 || opts.angle > 360 {
		return mshwNormalizedOpts{}, fmt.Errorf("gen mesh shipwheel: angle must be in [0, 360], got %v", opts.angle)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.finish))
	if finish == "" {
		finish = mshwDefaultFinishForPreset(preset)
	}
	switch finish {
	case "mahogany", "oak", "weathered", "brass", "steampunk":
	default:
		return mshwNormalizedOpts{}, fmt.Errorf("gen mesh shipwheel: unsupported finish %q", opts.finish)
	}

	includeBinnacle := opts.binnacle || preset == "double"

	return mshwNormalizedOpts{
		preset:   preset,
		finish:   finish,
		scale:    opts.scale,
		spokes:   spokes,
		angle:    opts.angle,
		binnacle: includeBinnacle,
		seed:     opts.seed,
	}, nil
}

type mshwSceneBuffers struct {
	wood   *mshwSubmesh
	brass  *mshwSubmesh
	timber *mshwSubmesh
	rope   *mshwSubmesh
	iron   *mshwSubmesh
	glass  *mshwSubmesh
}

func mshwBuildModel(opts mshwOptions) (*scenemodel.Built, mshwReport, error) {
	cfg, err := mshwNormalizeOptions(opts)
	if err != nil {
		return nil, mshwReport{}, err
	}

	bufs := &mshwSceneBuffers{
		wood:   &mshwSubmesh{},
		brass:  &mshwSubmesh{},
		timber: &mshwSubmesh{},
		rope:   &mshwSubmesh{},
		iron:   &mshwSubmesh{},
		glass:  &mshwSubmesh{},
	}
	rng := mshwNewRNG(cfg.seed)

	switch cfg.preset {
	case "galleon":
		mshwBuildGalleon(cfg, rng, bufs)
	case "double":
		mshwBuildDouble(cfg, rng, bufs)
	case "brass":
		mshwBuildBrass(cfg, rng, bufs)
	case "telegraph":
		mshwBuildTelegraph(cfg, rng, bufs)
	case "wall":
		mshwBuildWall(cfg, rng, bufs)
	case "airship":
		mshwBuildAirship(cfg, rng, bufs)
	}

	allSubs := []*mshwSubmesh{bufs.wood, bufs.brass, bufs.timber, bufs.rope, bufs.iron, bufs.glass}
	mshwGroundAndScale(allSubs, cfg.scale)

	pal := mshwFinishPalette(cfg.finish)
	type mshwSlot struct {
		sub *mshwSubmesh
		mat scenemodel.Material
	}
	slots := []mshwSlot{
		{
			sub: bufs.wood,
			mat: scenemodel.Material{
				Name:      "shipwheel_wood",
				BaseColor: math3d.Vec4{X: pal.woodColor[0], Y: pal.woodColor[1], Z: pal.woodColor[2], W: 1},
				Roughness: pal.woodRough,
				Metallic:  pal.woodMetal,
			},
		},
		{
			sub: bufs.brass,
			mat: scenemodel.Material{
				Name:      "shipwheel_brass",
				BaseColor: math3d.Vec4{X: pal.brassColor[0], Y: pal.brassColor[1], Z: pal.brassColor[2], W: 1},
				Roughness: pal.brassRough,
				Metallic:  pal.brassMetal,
			},
		},
		{
			sub: bufs.timber,
			mat: scenemodel.Material{
				Name:      "shipwheel_timber",
				BaseColor: math3d.Vec4{X: pal.timberColor[0], Y: pal.timberColor[1], Z: pal.timberColor[2], W: 1},
				Roughness: pal.timberRough,
				Metallic:  pal.timberMetal,
			},
		},
		{
			sub: bufs.rope,
			mat: scenemodel.Material{
				Name:      "shipwheel_rope",
				BaseColor: math3d.Vec4{X: pal.ropeColor[0], Y: pal.ropeColor[1], Z: pal.ropeColor[2], W: 1},
				Roughness: pal.ropeRough,
				Metallic:  0.0,
			},
		},
		{
			sub: bufs.iron,
			mat: scenemodel.Material{
				Name:      "shipwheel_iron",
				BaseColor: math3d.Vec4{X: pal.ironColor[0], Y: pal.ironColor[1], Z: pal.ironColor[2], W: 1},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			sub: bufs.glass,
			mat: scenemodel.Material{
				Name:      "shipwheel_glass",
				BaseColor: math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: 1},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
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
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shipwheel")
	if err := root.AddChild(node); err != nil {
		return nil, mshwReport{}, fmt.Errorf("gen mesh shipwheel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shipwheel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shipwheel",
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

	rep := mshwReport{
		Preset:    cfg.preset,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		Spokes:    cfg.spokes,
		Angle:     cfg.angle,
		Binnacle:  cfg.binnacle,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mshwCleanVec3(bMin),
		BoundsMax: mshwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mshwWriteGLB(outPath string, opts mshwOptions) (mshwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshwReport{}, errors.New("gen mesh shipwheel: output path is required")
	}

	built, rep, err := mshwBuildModel(opts)
	if err != nil {
		return mshwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshwReport{}, fmt.Errorf("gen mesh shipwheel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mshwReport{}, fmt.Errorf("gen mesh shipwheel: mkdir: %w", err)
	}
	if err := mshwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mshwReport{}, fmt.Errorf("gen mesh shipwheel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

func mshwBuildGalleon(cfg mshwNormalizedOpts, rng *mshwRNG, b *mshwSceneBuffers) {
	baseW, baseH, baseD := 1.04, 0.06, 0.96
	mshwAddDeckGrating(b, 0, 0, 0, baseW, baseH, baseD)

	axleY := 1.02
	aftZ := 0.24
	foreZ := -0.28

	// Twin timber A-frame stanchions supporting the rope drum axle.
	mshwAddAFrameStanchion(b, 0, baseH, aftZ, axleY-baseH, 0.44, 0.09)
	mshwAddAFrameStanchion(b, 0, baseH, foreZ, axleY-baseH, 0.44, 0.09)

	// Side horizontal timber tie-rails connecting the two A-frames.
	railY := baseH + (axleY-baseH)*0.38
	for _, side := range []float64{-1, 1} {
		rx := side * 0.28
		mshwAddBox(b.timber, rx, railY, (aftZ+foreZ)*0.5, 0.055, 0.065, math.Abs(aftZ-foreZ)+0.06)
	}

	// Horizontal iron axle + wooden tiller rope drum + coiled hemp wraps.
	mshwAddRopeDrumAssembly(b, rng, 0, axleY, foreZ+0.06, aftZ-0.06, baseH, 0.135, 10)
	mshwAddCylinder(b.iron, mshwV3(0, axleY, foreZ-0.07), mshwV3(0, axleY, aftZ+0.16), 0.032, 0.032, 16, true, true)

	// Main wooden ship's wheel mounted on the aft axle end.
	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(0, axleY, aftZ+0.12),
		rimRadius:  0.41,
		rimThick:   0.046,
		rimDepth:   0.052,
		spokeLen:   0.58,
		spokes:     cfg.spokes,
		angleRad:   cfg.angle * math.Pi / 180.0,
		brassWheel: false,
	})

	if cfg.binnacle {
		mshwAddBinnacle(b, rng, 0, 0, foreZ-0.46, 0.96)
	}
}

func mshwBuildDouble(cfg mshwNormalizedOpts, rng *mshwRNG, b *mshwSceneBuffers) {
	baseW, baseH, baseD := 1.16, 0.065, 1.56
	mshwAddDeckGrating(b, 0, 0, -0.14, baseW, baseH, baseD)

	axleY := 1.06
	aftZ := 0.36
	foreZ := -0.26

	// Heavy warship A-frame stanchions.
	mshwAddAFrameStanchion(b, 0, baseH, aftZ, axleY-baseH, 0.50, 0.105)
	mshwAddAFrameStanchion(b, 0, baseH, foreZ, axleY-baseH, 0.50, 0.105)

	// Lower tie beams between stanchions.
	railY := baseH + (axleY-baseH)*0.36
	for _, side := range []float64{-1, 1} {
		rx := side * 0.31
		mshwAddBox(b.timber, rx, railY, (aftZ+foreZ)*0.5, 0.065, 0.075, math.Abs(aftZ-foreZ)+0.08)
	}

	// Extended rope drum with double coil wraps and iron axle spanning both wheels.
	mshwAddRopeDrumAssembly(b, rng, 0, axleY, foreZ+0.07, aftZ-0.07, baseH, 0.15, 13)
	mshwAddCylinder(b.iron, mshwV3(0, axleY, foreZ-0.19), mshwV3(0, axleY, aftZ+0.19), 0.036, 0.036, 16, true, true)

	angleRad := cfg.angle * math.Pi / 180.0
	// Aft wheel and fore wheel mounted coaxially.
	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(0, axleY, aftZ+0.14),
		rimRadius:  0.44,
		rimThick:   0.048,
		rimDepth:   0.054,
		spokeLen:   0.62,
		spokes:     cfg.spokes,
		angleRad:   angleRad,
		brassWheel: false,
	})
	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(0, axleY, foreZ-0.14),
		rimRadius:  0.44,
		rimThick:   0.048,
		rimDepth:   0.054,
		spokeLen:   0.62,
		spokes:     cfg.spokes,
		angleRad:   angleRad,
		brassWheel: false,
	})

	// Brass compass binnacle positioned forward of the fore wheel.
	if cfg.binnacle {
		mshwAddBinnacle(b, rng, 0, baseH, foreZ-0.52, 0.98)
	}
}

func mshwBuildBrass(cfg mshwNormalizedOpts, rng *mshwRNG, b *mshwSceneBuffers) {
	colY := 0.96
	// Fluted/turned brass pedestal column with stepped deck flange.
	mshwAddFlutedBrassColumn(b, 0, 0, 0, colY, 0.19, 0.078)

	// Cylindrical steering gear housing at column crown.
	mshwAddCylinder(b.brass, mshwV3(0, colY, -0.11), mshwV3(0, colY, 0.12), 0.088, 0.082, 24, true, true)
	mshwAddTorus(b.brass, mshwV3(0, colY, 0.09), mshwV3(0, 0, 1), 0.084, 0.012, 24, 10)
	mshwAddCylinder(b.iron, mshwV3(0, colY, -0.13), mshwV3(0, colY, 0.21), 0.026, 0.026, 16, true, true)

	// Rudder-angle indicator quadrant mounted above the gear housing.
	quadY := colY + 0.11
	quadZ := -0.02
	mshwAddArc(b.brass, mshwV3(0, quadY, quadZ), mshwV3(0, 0, 1), 0.13, 0.012, math.Pi*0.20, math.Pi*0.80, 20, 10)
	mshwAddBox(b.brass, 0, quadY+0.02, quadZ, 0.04, 0.05, 0.03)
	// Degree tick studs along the quadrant arc.
	for i := 0; i <= 4; i++ {
		t := math.Pi*0.22 + (math.Pi*0.56)*float64(i)/4.0
		tx := math.Cos(t) * 0.13
		ty := quadY + math.Sin(t)*0.13
		mshwAddSphere(b.iron, mshwV3(tx, ty, quadZ+0.012), 0.009, 8, 6)
	}
	// Rudder pointer needle tied to wheel angle.
	rudderOffset := math.Sin(cfg.angle*math.Pi/180.0) * 0.55
	ptrAng := math.Pi*0.5 + rudderOffset
	mshwAddCylinder(b.iron,
		mshwV3(0, quadY, quadZ+0.015),
		mshwV3(math.Cos(ptrAng)*0.125, quadY+math.Sin(ptrAng)*0.125, quadZ+0.015),
		0.008, 0.003, 8, true, true)

	// Polished brass yacht steering wheel.
	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(0, colY, 0.18),
		rimRadius:  0.34,
		rimThick:   0.032,
		rimDepth:   0.034,
		spokeLen:   0.48,
		spokes:     cfg.spokes,
		angleRad:   cfg.angle * math.Pi / 180.0,
		brassWheel: true,
	})

	if cfg.binnacle {
		mshwAddBinnacle(b, rng, 0, 0, -0.48, 0.94)
	}
}

func mshwBuildTelegraph(cfg mshwNormalizedOpts, rng *mshwRNG, b *mshwSceneBuffers) {
	// Shared timber deck baseplate beneath helm and engine-order telegraph.
	baseH := 0.05
	mshwAddDeckGrating(b, 0, 0, 0, 1.44, baseH, 0.72)

	// Left side (-X): helm pedestal and ship's wheel.
	helmX := -0.34
	axleY := 0.98
	mshwAddFlutedBrassColumn(b, helmX, baseH, -0.02, axleY-baseH, 0.17, 0.072)
	mshwAddCylinder(b.brass, mshwV3(helmX, axleY, -0.10), mshwV3(helmX, axleY, 0.11), 0.082, 0.078, 22, true, true)
	mshwAddCylinder(b.iron, mshwV3(helmX, axleY, -0.12), mshwV3(helmX, axleY, 0.20), 0.026, 0.026, 16, true, true)

	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(helmX, axleY, 0.17),
		rimRadius:  0.36,
		rimThick:   0.040,
		rimDepth:   0.044,
		spokeLen:   0.52,
		spokes:     cfg.spokes,
		angleRad:   cfg.angle * math.Pi / 180.0,
		brassWheel: false,
	})

	// Right side (+X): Chadburn brass engine-order telegraph.
	telX := 0.42
	mshwAddChadburnTelegraph(b, rng, telX, baseH, -0.02, 1.06)

	if cfg.binnacle {
		mshwAddBinnacle(b, rng, helmX, 0, -0.56, 0.96)
	}
}

func mshwBuildWall(cfg mshwNormalizedOpts, rng *mshwRNG, b *mshwSceneBuffers) {
	// Low timber display cradle stand so the wheel sits stably on y = 0.
	mshwAddBox(b.timber, 0, 0.035, 0, 0.62, 0.07, 0.24)
	for _, side := range []float64{-1, 1} {
		// Cradle upright arms holding the lower rim.
		mshwAddCylinder(b.timber,
			mshwV3(side*0.24, 0.05, 0),
			mshwV3(side*0.30, 0.26, 0),
			0.032, 0.026, 10, true, true)
		// Brass bracket pads on cradle tips.
		mshwAddBox(b.brass, side*0.30, 0.26, 0, 0.055, 0.03, 0.08)
	}

	// Standalone hero wooden ship's wheel centered above the floor stand.
	wheelY := 0.64
	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(0, wheelY, 0),
		rimRadius:  0.44,
		rimThick:   0.048,
		rimDepth:   0.054,
		spokeLen:   0.62,
		spokes:     cfg.spokes,
		angleRad:   cfg.angle * math.Pi / 180.0,
		brassWheel: false,
	})

	if cfg.binnacle {
		mshwAddBinnacle(b, rng, 0, 0, -0.52, 0.92)
	}
}

func mshwBuildAirship(cfg mshwNormalizedOpts, rng *mshwRNG, b *mshwSceneBuffers) {
	// Heavy iron plinth base.
	mshwAddBox(b.iron, 0, 0.04, -0.06, 1.12, 0.08, 0.72)

	// Main oak console cabinet body.
	mshwAddBox(b.wood, 0, 0.48, -0.08, 0.98, 0.80, 0.56)
	// Dark timber recessed side panels.
	for _, side := range []float64{-1, 1} {
		mshwAddBox(b.timber, side*0.50, 0.48, -0.08, 0.03, 0.64, 0.44)
	}
	// Riveted brass corner angle trims around the console.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * 0.49
			cz := -0.08 + sz*0.28
			mshwAddBox(b.brass, cx, 0.48, cz, 0.045, 0.82, 0.045)
			for i := 0; i < 4; i++ {
				ry := 0.18 + float64(i)*0.20
				mshwAddSphere(b.iron, mshwV3(cx+sx*0.024, ry, cz), 0.010, 6, 4)
			}
		}
	}

	// Upper brass-rimmed instrument hood & desk top.
	mshwAddBox(b.timber, 0, 0.91, -0.08, 1.04, 0.07, 0.62)
	mshwAddBox(b.wood, 0, 1.06, -0.22, 0.86, 0.24, 0.28)
	mshwAddBox(b.brass, 0, 1.19, -0.22, 0.90, 0.035, 0.31)

	// Three brass pressure/altitude gauges across the upper instrument hood.
	for i := -1; i <= 1; i++ {
		gx := float64(i) * 0.24
		gy := 1.07
		gz := -0.07
		mshwAddCylinder(b.brass, mshwV3(gx, gy, gz-0.03), mshwV3(gx, gy, gz+0.025), 0.082, 0.082, 22, true, true)
		mshwAddTorus(b.brass, mshwV3(gx, gy, gz+0.026), mshwV3(0, 0, 1), 0.078, 0.011, 22, 8)
		mshwAddCylinder(b.glass, mshwV3(gx, gy, gz+0.020), mshwV3(gx, gy, gz+0.029), 0.068, 0.068, 20, true, true)
		needleAng := math.Pi*0.25 + rng.float64()*math.Pi*1.15
		mshwAddCylinder(b.iron,
			mshwV3(gx, gy, gz+0.032),
			mshwV3(gx+math.Cos(needleAng)*0.055, gy+math.Sin(needleAng)*0.055, gz+0.032),
			0.005, 0.002, 6, true, true)
	}

	// Twin brass throttle levers in arched quadrant tracks on left & right wings.
	for idx, side := range []float64{-1, 1} {
		qx := side * 0.39
		qy := 0.95
		qz := 0.04
		// Arched brass quadrant track oriented in the YZ plane.
		mshwAddArc(b.brass, mshwV3(qx, qy, qz), mshwV3(1, 0, 0), 0.14, 0.014, math.Pi*0.18, math.Pi*0.82, 18, 8)
		mshwAddBox(b.iron, qx, qy, qz, 0.04, 0.03, 0.28)
		// Throttle lever arm + wooden T-grip.
		levAng := math.Pi*0.36 + float64(idx)*0.22 + (rng.float64()-0.5)*0.12
		tipY := qy + math.Sin(levAng)*0.24
		tipZ := qz + math.Cos(levAng)*0.24
		mshwAddCylinder(b.brass, mshwV3(qx, qy, qz), mshwV3(qx, tipY, tipZ), 0.012, 0.009, 10, true, true)
		mshwAddCylinder(b.wood, mshwV3(qx-0.055, tipY, tipZ), mshwV3(qx+0.055, tipY, tipZ), 0.018, 0.018, 12, true, true)
		mshwAddSphere(b.brass, mshwV3(qx-0.055, tipY, tipZ), 0.020, 8, 6)
		mshwAddSphere(b.brass, mshwV3(qx+0.055, tipY, tipZ), 0.020, 8, 6)
	}

	// Exposed brass steam/pressure pipes wrapping the console sides.
	for _, side := range []float64{-1, 1} {
		px := side * 0.55
		mshwAddCylinder(b.brass, mshwV3(px, 0.10, -0.24), mshwV3(px, 0.88, -0.24), 0.022, 0.022, 12, true, true)
		mshwAddCylinder(b.brass, mshwV3(px, 0.88, -0.24), mshwV3(px*0.84, 0.88, -0.24), 0.022, 0.022, 12, true, true)
		mshwAddTorus(b.iron, mshwV3(px, 0.35, -0.24), mshwV3(0, 1, 0), 0.026, 0.008, 12, 6)
		mshwAddTorus(b.iron, mshwV3(px, 0.65, -0.24), mshwV3(0, 1, 0), 0.026, 0.008, 12, 6)
	}

	// Axle boss protruding from aft face of console + spoked wheel.
	axleY := 0.86
	mshwAddCylinder(b.brass, mshwV3(0, axleY, 0.18), mshwV3(0, axleY, 0.29), 0.09, 0.07, 20, true, true)
	mshwAddCylinder(b.iron, mshwV3(0, axleY, 0.25), mshwV3(0, axleY, 0.36), 0.028, 0.028, 16, true, true)
	mshwAddWheel(b, rng, mshwWheelSpec{
		center:     mshwV3(0, axleY, 0.33),
		rimRadius:  0.34,
		rimThick:   0.038,
		rimDepth:   0.042,
		spokeLen:   0.49,
		spokes:     cfg.spokes,
		angleRad:   cfg.angle * math.Pi / 180.0,
		brassWheel: false,
	})

	if cfg.binnacle {
		mshwAddBinnacle(b, rng, 0, 0, -0.68, 0.96)
	}
}

// --- Shared architectural assemblies ---

type mshwWheelSpec struct {
	center     mshwVec3
	rimRadius  float64
	rimThick   float64
	rimDepth   float64
	spokeLen   float64
	spokes     int
	angleRad   float64
	brassWheel bool
}

func mshwAddWheel(b *mshwSceneBuffers, rng *mshwRNG, spec mshwWheelSpec) {
	c := spec.center
	rimMesh := b.wood
	spokeMesh := b.wood
	if spec.brassWheel {
		rimMesh = b.brass
		spokeMesh = b.brass
	}

	// Turned hub core along +Z.
	hubR := spec.rimRadius * 0.25
	hubProfile := []mshwProfilePt{
		{t: -spec.rimDepth * 0.88, r: hubR * 0.72},
		{t: -spec.rimDepth * 0.72, r: hubR * 0.94},
		{t: -spec.rimDepth * 0.35, r: hubR * 1.02},
		{t: spec.rimDepth * 0.35, r: hubR * 1.02},
		{t: spec.rimDepth * 0.72, r: hubR * 0.94},
		{t: spec.rimDepth * 0.88, r: hubR * 0.72},
	}
	mshwAddLathe(rimMesh, c, mshwV3(0, 0, 1), hubProfile, 24, true, true)

	// Polished brass hub boss plates (fore & aft) + central nut cap.
	mshwAddCylinder(b.brass,
		mshwV3(c.x, c.y, c.z+spec.rimDepth*0.76),
		mshwV3(c.x, c.y, c.z+spec.rimDepth*1.06),
		hubR*0.86, hubR*0.70, 20, true, true)
	mshwAddCylinder(b.brass,
		mshwV3(c.x, c.y, c.z+spec.rimDepth*1.06),
		mshwV3(c.x, c.y, c.z+spec.rimDepth*1.32),
		hubR*0.42, hubR*0.32, 8, true, true)
	mshwAddCylinder(b.brass,
		mshwV3(c.x, c.y, c.z-spec.rimDepth*1.02),
		mshwV3(c.x, c.y, c.z-spec.rimDepth*0.76),
		hubR*0.74, hubR*0.86, 20, true, true)

	// Brass hub flange rivets.
	boltRingR := hubR * 0.62
	boltOffset := rng.float64() * math.Pi / float64(spec.spokes)
	for i := 0; i < spec.spokes; i++ {
		a := spec.angleRad + boltOffset + float64(i)*2*math.Pi/float64(spec.spokes)
		bx := c.x + math.Cos(a)*boltRingR
		by := c.y + math.Sin(a)*boltRingR
		mshwAddSphere(b.iron, mshwV3(bx, by, c.z+spec.rimDepth*1.05), hubR*0.085, 6, 4)
	}

	// Main felloe rim: chamfered ring built from an 8-point cross section swept around Z.
	mshwAddFelloeRim(rimMesh, c, spec.rimRadius, spec.rimThick, spec.rimDepth, 40)

	// Decorative brass inner & outer rim inlay rings.
	mshwAddTorus(b.brass, mshwV3(c.x, c.y, c.z+spec.rimDepth*0.50), mshwV3(0, 0, 1), spec.rimRadius, spec.rimThick*0.14, 36, 8)
	mshwAddTorus(b.brass, mshwV3(c.x, c.y, c.z-spec.rimDepth*0.50), mshwV3(0, 0, 1), spec.rimRadius, spec.rimThick*0.14, 36, 8)
	mshwAddTorus(b.brass, c, mshwV3(0, 0, 1), spec.rimRadius-spec.rimThick*0.52, spec.rimThick*0.16, 36, 8)

	// Brass rim joinery rivets between spokes.
	for i := 0; i < spec.spokes; i++ {
		a := spec.angleRad + (float64(i)+0.5)*2*math.Pi/float64(spec.spokes)
		rx := c.x + math.Cos(a)*spec.rimRadius
		ry := c.y + math.Sin(a)*spec.rimRadius
		mshwAddSphere(b.brass, mshwV3(rx, ry, c.z+spec.rimDepth*0.53), spec.rimThick*0.14, 6, 4)
		mshwAddSphere(b.brass, mshwV3(rx, ry, c.z-spec.rimDepth*0.53), spec.rimThick*0.14, 6, 4)
	}

	// Turned spokes radiating from hub through the felloe rim into ergonomic handles.
	baseR := spec.rimThick * 0.44
	spokeStart := hubR * 0.85
	rimInner := spec.rimRadius - spec.rimThick*0.45
	rimOuter := spec.rimRadius + spec.rimThick*0.45
	tipR := spec.spokeLen

	innerSpan := rimInner - spokeStart
	handleSpan := tipR - rimOuter

	// Spoke index 0 starts at top (+Y, pi/2) when angle == 0, serving as the king spoke.
	for i := 0; i < spec.spokes; i++ {
		a := math.Pi*0.5 - spec.angleRad - float64(i)*2*math.Pi/float64(spec.spokes)
		dir := mshwV3(math.Cos(a), math.Sin(a), 0)

		innerProfile := []mshwProfilePt{
			{t: spokeStart, r: baseR * 0.86},
			{t: spokeStart + innerSpan*0.14, r: baseR * 1.12},
			{t: spokeStart + innerSpan*0.26, r: baseR * 0.80},
			{t: spokeStart + innerSpan*0.55, r: baseR * 0.96},
			{t: spokeStart + innerSpan*0.84, r: baseR * 0.78},
			{t: rimInner + 0.005, r: baseR * 1.04},
		}
		mshwAddLathe(spokeMesh, c, dir, innerProfile, 12, false, false)

		// Handle grip outside the felloe rim (always wooden on brass yacht wheels for tactile contrast).
		handleMesh := b.wood
		if spec.brassWheel {
			handleMesh = b.wood
		}
		handleProfile := []mshwProfilePt{
			{t: rimOuter - 0.004, r: baseR * 0.98},
			{t: rimOuter + handleSpan*0.12, r: baseR * 0.72},
			{t: rimOuter + handleSpan*0.46, r: baseR * 1.16},
			{t: rimOuter + handleSpan*0.76, r: baseR * 0.88},
			{t: rimOuter + handleSpan*0.90, r: baseR * 1.02},
			{t: tipR, r: baseR * 0.42},
		}
		mshwAddLathe(handleMesh, c, dir, handleProfile, 12, false, true)

		// King spoke (index 0): brass collar band and turned brass pommel cap.
		if i == 0 {
			bandProfile := []mshwProfilePt{
				{t: rimOuter + handleSpan*0.04, r: baseR * 1.06},
				{t: rimOuter + handleSpan*0.10, r: baseR * 1.18},
				{t: rimOuter + handleSpan*0.16, r: baseR * 1.04},
			}
			mshwAddLathe(b.brass, c, dir, bandProfile, 12, true, true)
			capCenter := mshwV3(c.x+dir.x*(tipR+baseR*0.18), c.y+dir.y*(tipR+baseR*0.18), c.z)
			mshwAddSphere(b.brass, capCenter, baseR*0.88, 12, 8)
		}
	}
}

func mshwAddFelloeRim(s *mshwSubmesh, center mshwVec3, majorR, radialThick, axialDepth float64, segs int) {
	if segs < 12 {
		segs = 12
	}
	hr := radialThick * 0.5
	hd := axialDepth * 0.5
	ch := math.Min(hr, hd) * 0.28

	// 8-point chamfered rectangle cross section in (dr, dz).
	profile := [][2]float64{
		{hr, -hd + ch},
		{hr - ch, -hd},
		{-hr + ch, -hd},
		{-hr, -hd + ch},
		{-hr, hd - ch},
		{-hr + ch, hd},
		{hr - ch, hd},
		{hr, hd - ch},
	}
	pn := len(profile)

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs) * 4.0
		u1 := float64(i+1) / float64(segs) * 4.0

		for j := 0; j < pn; j++ {
			jn := (j + 1) % pn
			rA, zA := majorR+profile[j][0], profile[j][1]
			rB, zB := majorR+profile[jn][0], profile[jn][1]

			p00 := mshwV3(center.x+ca0*rA, center.y+sa0*rA, center.z+zA)
			p10 := mshwV3(center.x+ca1*rA, center.y+sa1*rA, center.z+zA)
			p11 := mshwV3(center.x+ca1*rB, center.y+sa1*rB, center.z+zB)
			p01 := mshwV3(center.x+ca0*rB, center.y+sa0*rB, center.z+zB)

			v0 := float64(j) / float64(pn)
			v1 := float64(jn) / float64(pn)
			// Outward winding around the chamfered rim.
			mshwAddQuadFlat(s, p00, p01, p11, p10, u0, v0, u1, v1)
		}
	}
}

func mshwAddDeckGrating(b *mshwSceneBuffers, cx, y0, cz, width, height, depth float64) {
	// Outer dark timber frame rails.
	rail := 0.08
	cy := y0 + height*0.5
	mshwAddBox(b.timber, cx, cy, cz-depth*0.5+rail*0.5, width, height, rail)
	mshwAddBox(b.timber, cx, cy, cz+depth*0.5-rail*0.5, width, height, rail)
	mshwAddBox(b.timber, cx-width*0.5+rail*0.5, cy, cz, rail, height, depth-rail*2)
	mshwAddBox(b.timber, cx+width*0.5-rail*0.5, cy, cz, rail, height, depth-rail*2)

	// Recessed lattice slats inside the grating.
	innerW := width - rail*2
	innerD := depth - rail*2
	slatCountX := 6
	for i := 0; i < slatCountX; i++ {
		sx := cx - innerW*0.5 + (float64(i)+0.5)*innerW/float64(slatCountX)
		mshwAddBox(b.wood, sx, y0+height*0.42, cz, innerW/float64(slatCountX)*0.55, height*0.60, innerD)
	}
	slatCountZ := 5
	for i := 0; i < slatCountZ; i++ {
		sz := cz - innerD*0.5 + (float64(i)+0.5)*innerD/float64(slatCountZ)
		mshwAddBox(b.timber, cx, y0+height*0.30, sz, innerW, height*0.44, innerD/float64(slatCountZ)*0.45)
	}

	// Iron corner brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mshwAddBox(b.iron, cx+sx*(width*0.5-0.03), y0+height+0.005, cz+sz*(depth*0.5-0.03), 0.07, 0.012, 0.07)
		}
	}
}

func mshwAddAFrameStanchion(b *mshwSceneBuffers, cx, y0, cz, height, footHalfSpan, thickness float64) {
	topY := y0 + height
	// Beveled timber sole plate.
	mshwAddBox(b.timber, cx, y0+0.03, cz, footHalfSpan*2+0.14, 0.06, thickness*1.45)

	// Left and right splayed timber legs.
	for _, side := range []float64{-1, 1} {
		p0 := mshwV3(cx+side*footHalfSpan, y0+0.05, cz)
		p1 := mshwV3(cx+side*0.095, topY-0.04, cz)
		mshwAddBeam(b.timber, p0, p1, thickness, thickness*1.08)
		// Iron deck hold-down bolt on each foot.
		mshwAddCylinder(b.iron,
			mshwV3(cx+side*(footHalfSpan+0.03), y0+0.055, cz),
			mshwV3(cx+side*(footHalfSpan+0.03), y0+0.085, cz),
			0.016, 0.014, 6, true, true)
	}

	// Mid cross-brace and top saddle block.
	midY := y0 + height*0.44
	mshwAddBox(b.timber, cx, midY, cz, footHalfSpan*1.28, thickness*0.85, thickness*0.92)
	mshwAddBox(b.timber, cx, topY-0.04, cz, 0.25, 0.09, thickness*1.16)

	// Iron pillow-block bearing cap & bolts on top of the saddle.
	mshwAddBox(b.iron, cx, topY+0.01, cz, 0.16, 0.055, thickness*0.95)
	mshwAddCylinder(b.iron, mshwV3(cx, topY, cz-thickness*0.60), mshwV3(cx, topY, cz+thickness*0.60), 0.052, 0.052, 16, true, true)
	for _, side := range []float64{-1, 1} {
		mshwAddCylinder(b.brass,
			mshwV3(cx+side*0.065, topY+0.03, cz),
			mshwV3(cx+side*0.065, topY+0.055, cz),
			0.012, 0.010, 6, true, true)
	}
}

func mshwAddRopeDrumAssembly(b *mshwSceneBuffers, rng *mshwRNG, cx, axleY, zStart, zEnd, deckY, drumR float64, coils int) {
	// Wooden drum barrel + brass end collars.
	mshwAddCylinder(b.wood, mshwV3(cx, axleY, zStart), mshwV3(cx, axleY, zEnd), drumR, drumR, 24, true, true)
	mshwAddCylinder(b.brass, mshwV3(cx, axleY, zStart), mshwV3(cx, axleY, zStart+0.025), drumR*1.06, drumR*1.06, 24, true, true)
	mshwAddCylinder(b.brass, mshwV3(cx, axleY, zEnd-0.025), mshwV3(cx, axleY, zEnd), drumR*1.06, drumR*1.06, 24, true, true)

	// Coiled hemp tiller rope wraps around the drum.
	span := (zEnd - zStart) - 0.06
	ropeR := math.Min(0.018, span/(float64(coils)*2.1))
	for i := 0; i < coils; i++ {
		t := (float64(i) + 0.5) / float64(coils)
		rz := zStart + 0.03 + t*span
		jitter := (rng.float64() - 0.5) * 0.0025
		mshwAddTorus(b.rope, mshwV3(cx, axleY, rz+jitter), mshwV3(0, 0, 1), drumR+ropeR*0.82, ropeR, 24, 8)
	}

	// Two taut tiller ropes descending from the drum down into brass deck hawseholes.
	midZ := (zStart + zEnd) * 0.5
	for _, side := range []float64{-1, 1} {
		topPt := mshwV3(cx+side*(drumR+ropeR*0.5), axleY-0.02, midZ+side*0.04)
		deckPt := mshwV3(cx+side*(drumR+0.12), deckY+0.01, midZ+side*0.04)
		mshwAddCylinder(b.rope, topPt, deckPt, ropeR*0.92, ropeR*0.92, 10, true, true)
		// Brass deck hawsehole ferrule.
		mshwAddTorus(b.brass, mshwV3(deckPt.x, deckY+0.012, deckPt.z), mshwV3(0, 1, 0), ropeR*1.85, 0.010, 14, 6)
	}
}

func mshwAddFlutedBrassColumn(b *mshwSceneBuffers, cx, y0, cz, height, baseR, shaftR float64) {
	// Turned stepped brass pedestal profile.
	profile := []mshwProfilePt{
		{t: 0.0, r: baseR},
		{t: height * 0.04, r: baseR},
		{t: height * 0.08, r: baseR * 0.82},
		{t: height * 0.14, r: shaftR * 1.45},
		{t: height * 0.22, r: shaftR * 1.12},
		{t: height * 0.50, r: shaftR * 0.96},
		{t: height * 0.78, r: shaftR * 0.88},
		{t: height * 0.86, r: shaftR * 1.24},
		{t: height * 0.92, r: shaftR * 1.05},
		{t: height, r: shaftR * 1.15},
	}
	mshwAddLathe(b.brass, mshwV3(cx, y0, cz), mshwV3(0, 1, 0), profile, 24, true, true)

	// Fluted vertical ribs around the column shaft.
	fluteCount := 10
	for i := 0; i < fluteCount; i++ {
		a := float64(i) * 2 * math.Pi / float64(fluteCount)
		fx := cx + math.Cos(a)*(shaftR*0.96)
		fz := cz + math.Sin(a)*(shaftR*0.96)
		mshwAddCylinder(b.brass,
			mshwV3(fx, y0+height*0.24, fz),
			mshwV3(fx, y0+height*0.76, fz),
			shaftR*0.14, shaftR*0.12, 6, true, true)
	}

	// Deck mounting bolts around the base flange.
	for i := 0; i < 6; i++ {
		a := float64(i) * 2 * math.Pi / 6.0
		bx := cx + math.Cos(a)*(baseR*0.86)
		bz := cz + math.Sin(a)*(baseR*0.86)
		mshwAddCylinder(b.iron, mshwV3(bx, y0+height*0.035, bz), mshwV3(bx, y0+height*0.06, bz), 0.012, 0.010, 6, true, true)
	}
}

func mshwAddBinnacle(b *mshwSceneBuffers, rng *mshwRNG, cx, y0, cz, height float64) {
	// Octagonal/turned mahogany pillar base.
	pillarTop := y0 + height*0.72
	profile := []mshwProfilePt{
		{t: 0.0, r: 0.17},
		{t: 0.05, r: 0.17},
		{t: 0.11, r: 0.13},
		{t: height * 0.36, r: 0.105},
		{t: height * 0.64, r: 0.115},
		{t: height * 0.72, r: 0.145},
	}
	mshwAddLathe(b.wood, mshwV3(cx, y0, cz), mshwV3(0, 1, 0), profile, 16, true, true)

	// Brass base ring and compass collar ring.
	mshwAddTorus(b.brass, mshwV3(cx, y0+0.05, cz), mshwV3(0, 1, 0), 0.155, 0.014, 20, 8)
	mshwAddTorus(b.brass, mshwV3(cx, pillarTop, cz), mshwV3(0, 1, 0), 0.145, 0.016, 24, 8)

	// Compass glass dome & interior brass gimbal dial.
	domeY := pillarTop + 0.02
	mshwAddCylinder(b.brass, mshwV3(cx, pillarTop-0.01, cz), mshwV3(cx, domeY+0.02, cz), 0.135, 0.135, 22, true, true)
	mshwAddSphere(b.glass, mshwV3(cx, domeY+0.03, cz), 0.118, 20, 12)

	// Brass hooded binnacle crown with aft viewing visor cutout feel (upper cap + finial).
	mshwAddCylinder(b.brass, mshwV3(cx, domeY+0.09, cz-0.015), mshwV3(cx, domeY+0.19, cz-0.015), 0.125, 0.075, 20, true, true)
	mshwAddSphere(b.brass, mshwV3(cx, domeY+0.21, cz-0.015), 0.032, 12, 8)

	// Port and starboard Kelvin compensating brass spheres on horizontal iron arms.
	armY := pillarTop - 0.04
	armJitter := (rng.float64() - 0.5) * 0.01
	for _, side := range []float64{-1, 1} {
		mshwAddCylinder(b.iron,
			mshwV3(cx+side*0.11, armY, cz),
			mshwV3(cx+side*0.24, armY+armJitter, cz),
			0.014, 0.012, 8, true, true)
		mshwAddSphere(b.brass, mshwV3(cx+side*0.265, armY+armJitter, cz), 0.058, 14, 10)
	}
}

func mshwAddChadburnTelegraph(b *mshwSceneBuffers, rng *mshwRNG, cx, y0, cz, height float64) {
	headY := y0 + height - 0.16
	mshwAddFlutedBrassColumn(b, cx, y0, cz, headY-y0-0.12, 0.15, 0.056)

	// Circular double-faced brass Chadburn dial drum.
	drumR := 0.165
	drumHalfD := 0.055
	mshwAddCylinder(b.brass, mshwV3(cx, headY, cz-drumHalfD), mshwV3(cx, headY, cz+drumHalfD), drumR, drumR, 28, true, true)
	mshwAddTorus(b.brass, mshwV3(cx, headY, cz+drumHalfD), mshwV3(0, 0, 1), drumR*0.95, 0.014, 28, 8)
	mshwAddTorus(b.brass, mshwV3(cx, headY, cz-drumHalfD), mshwV3(0, 0, 1), drumR*0.95, 0.014, 28, 8)

	// Glass dial faces on fore and aft sides.
	mshwAddCylinder(b.glass, mshwV3(cx, headY, cz+drumHalfD-0.002), mshwV3(cx, headY, cz+drumHalfD+0.008), drumR*0.84, drumR*0.84, 24, true, true)
	mshwAddCylinder(b.glass, mshwV3(cx, headY, cz-drumHalfD-0.008), mshwV3(cx, headY, cz-drumHalfD+0.002), drumR*0.84, drumR*0.84, 24, true, true)

	// Dial indicator pointer on aft face.
	levAng := math.Pi*0.32 + (rng.float64()-0.5)*0.40
	mshwAddCylinder(b.iron,
		mshwV3(cx, headY, cz+drumHalfD+0.012),
		mshwV3(cx+math.Cos(levAng)*drumR*0.72, headY+math.Sin(levAng)*drumR*0.72, cz+drumHalfD+0.012),
		0.008, 0.003, 6, true, true)

	// Top brass chime finial.
	mshwAddCylinder(b.brass, mshwV3(cx, headY+drumR-0.01, cz), mshwV3(cx, headY+drumR+0.05, cz), 0.022, 0.014, 12, true, true)
	mshwAddSphere(b.brass, mshwV3(cx, headY+drumR+0.065, cz), 0.024, 10, 8)

	// Side brass order lever arm + turned wooden grip handle.
	leverDirX := math.Cos(levAng)
	leverDirY := math.Sin(levAng)
	armLen := drumR + 0.16
	gripPt := mshwV3(cx+leverDirX*armLen, headY+leverDirY*armLen, cz)
	mshwAddCylinder(b.brass, mshwV3(cx+leverDirX*drumR*0.85, headY+leverDirY*drumR*0.85, cz), gripPt, 0.014, 0.012, 10, true, true)
	mshwAddCylinder(b.wood, mshwV3(gripPt.x, gripPt.y, gripPt.z-0.075), mshwV3(gripPt.x, gripPt.y, gripPt.z+0.075), 0.020, 0.020, 12, true, true)
	mshwAddSphere(b.brass, mshwV3(gripPt.x, gripPt.y, gripPt.z-0.078), 0.021, 8, 6)
	mshwAddSphere(b.brass, mshwV3(gripPt.x, gripPt.y, gripPt.z+0.078), 0.021, 8, 6)
}

// --- Low-level procedural geometry helpers ---

type mshwVec3 struct {
	x, y, z float64
}

func mshwV3(x, y, z float64) mshwVec3 {
	return mshwVec3{x: x, y: y, z: z}
}

func (v mshwVec3) add(o mshwVec3) mshwVec3 { return mshwVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mshwVec3) sub(o mshwVec3) mshwVec3 { return mshwVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mshwVec3) mul(s float64) mshwVec3  { return mshwVec3{v.x * s, v.y * s, v.z * s} }
func (v mshwVec3) len() float64            { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mshwVec3) norm() mshwVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mshwVec3{0, 1, 0}
	}
	return mshwVec3{v.x / l, v.y / l, v.z / l}
}

func mshwCross(a, b mshwVec3) mshwVec3 {
	return mshwVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mshwOrthoBasis(axis mshwVec3) (mshwVec3, mshwVec3, mshwVec3) {
	w := axis.norm()
	ref := mshwV3(0, 1, 0)
	if math.Abs(w.y) > 0.92 {
		ref = mshwV3(1, 0, 0)
	}
	u := mshwCross(ref, w).norm()
	v := mshwCross(w, u).norm()
	return u, v, w
}

type mshwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mshwSubmesh) addVert(p, n mshwVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mshwSubmesh) addTri(i0, i1, i2 uint32) {
	s.indices = append(s.indices, i0, i1, i2)
}

func mshwAddQuadFlat(s *mshwSubmesh, p0, p1, p2, p3 mshwVec3, u0, v0, u1, v1 float64) {
	n := mshwCross(p1.sub(p0), p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mshwAddBox(s *mshwSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	mshwAddQuadFlat(s, mshwV3(x0, y0, z1), mshwV3(x1, y0, z1), mshwV3(x1, y1, z1), mshwV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z
	mshwAddQuadFlat(s, mshwV3(x1, y0, z0), mshwV3(x0, y0, z0), mshwV3(x0, y1, z0), mshwV3(x1, y1, z0), 0, 0, sx, sy)
	// +X
	mshwAddQuadFlat(s, mshwV3(x1, y0, z1), mshwV3(x1, y0, z0), mshwV3(x1, y1, z0), mshwV3(x1, y1, z1), 0, 0, sz, sy)
	// -X
	mshwAddQuadFlat(s, mshwV3(x0, y0, z0), mshwV3(x0, y0, z1), mshwV3(x0, y1, z1), mshwV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y
	mshwAddQuadFlat(s, mshwV3(x0, y1, z1), mshwV3(x1, y1, z1), mshwV3(x1, y1, z0), mshwV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y
	mshwAddQuadFlat(s, mshwV3(x0, y0, z0), mshwV3(x1, y0, z0), mshwV3(x1, y0, z1), mshwV3(x0, y0, z1), 0, 0, sx, sz)
}

func mshwAddBeam(s *mshwSubmesh, p0, p1 mshwVec3, width, depth float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-9 {
		return
	}
	u, v, _ := mshwOrthoBasis(axis)
	hw, hd := width*0.5, depth*0.5

	c00 := u.mul(-hw).add(v.mul(-hd))
	c10 := u.mul(hw).add(v.mul(-hd))
	c11 := u.mul(hw).add(v.mul(hd))
	c01 := u.mul(-hw).add(v.mul(hd))

	a0, a1, a2, a3 := p0.add(c00), p0.add(c10), p0.add(c11), p0.add(c01)
	b0, b1, b2, b3 := p1.add(c00), p1.add(c10), p1.add(c11), p1.add(c01)

	mshwAddQuadFlat(s, a0, b0, b1, a1, 0, 0, length, width)
	mshwAddQuadFlat(s, a1, b1, b2, a2, 0, 0, length, depth)
	mshwAddQuadFlat(s, a2, b2, b3, a3, 0, 0, length, width)
	mshwAddQuadFlat(s, a3, b3, b0, a0, 0, 0, length, depth)
	mshwAddQuadFlat(s, a0, a1, a2, a3, 0, 0, width, depth)
	mshwAddQuadFlat(s, b3, b2, b1, b0, 0, 0, width, depth)
}

func mshwAddCylinder(s *mshwSubmesh, p0, p1 mshwVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-9 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	u, v, w := mshwOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		n := radial.add(w.mul(slope)).norm()
		uf := float64(i) / float64(segs)

		s.addVert(p0.add(radial.mul(r0)), n, uf, 0)
		s.addVert(p1.add(radial.mul(r1)), n, uf, length)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i2, i3)
		s.addTri(i0, i3, i1)
	}

	if cap0 && r0 > 1e-9 {
		negW := w.mul(-1)
		cIdx := s.addVert(p0, negW, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			s.addVert(p0.add(radial.mul(r0)), negW, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := s.addVert(p1, w, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			s.addVert(p1.add(radial.mul(r1)), w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

type mshwProfilePt struct {
	t float64
	r float64
}

func mshwAddLathe(s *mshwSubmesh, origin, axis mshwVec3, profile []mshwProfilePt, segs int, cap0, cap1 bool) {
	if len(profile) < 2 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	u, v, w := mshwOrthoBasis(axis)

	// Precompute per-profile-point smooth normals in (radial, axial) space.
	pn := len(profile)
	profNR := make([]float64, pn)
	profNT := make([]float64, pn)
	for j := 0; j < pn; j++ {
		jPrev := j - 1
		if jPrev < 0 {
			jPrev = 0
		}
		jNext := j + 1
		if jNext >= pn {
			jNext = pn - 1
		}
		dt := profile[jNext].t - profile[jPrev].t
		dr := profile[jNext].r - profile[jPrev].r
		l := math.Hypot(dt, dr)
		if l <= 1e-12 {
			profNR[j], profNT[j] = 1, 0
		} else {
			profNR[j] = dt / l
			profNT[j] = -dr / l
		}
	}

	baseIdx := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for j := 0; j < pn; j++ {
		pt := profile[j]
		center := origin.add(w.mul(pt.t))
		vf := float64(j) / float64(pn-1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			pos := center.add(radial.mul(pt.r))
			n := radial.mul(profNR[j]).add(w.mul(profNT[j])).norm()
			s.addVert(pos, n, float64(i)/float64(segs), vf)
		}
	}
	for j := 0; j < pn-1; j++ {
		row0 := baseIdx + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < segs; i++ {
			i0 := row0 + uint32(i)
			i1 := i0 + 1
			i2 := row1 + uint32(i)
			i3 := i2 + 1
			s.addTri(i0, i1, i3)
			s.addTri(i0, i3, i2)
		}
	}

	if cap0 && profile[0].r > 1e-9 {
		p0 := origin.add(w.mul(profile[0].t))
		negW := w.mul(-1)
		cIdx := s.addVert(p0, negW, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			s.addVert(p0.add(radial.mul(profile[0].r)), negW, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && profile[pn-1].r > 1e-9 {
		p1 := origin.add(w.mul(profile[pn-1].t))
		cIdx := s.addVert(p1, w, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.mul(ca).add(v.mul(sa))
			s.addVert(p1.add(radial.mul(profile[pn-1].r)), w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mshwAddTorus(s *mshwSubmesh, center, axis mshwVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	mshwAddArc(s, center, axis, majorR, minorR, 0, 2*math.Pi, majorSegs, minorSegs)
}

func mshwAddArc(s *mshwSubmesh, center, axis mshwVec3, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 4 {
		majorSegs = 4
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	u, v, w := mshwOrthoBasis(axis)
	baseIdx := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		t := float64(i) / float64(majorSegs)
		a := startAng + t*(endAng-startAng)
		radial := u.mul(math.Cos(a)).add(v.mul(math.Sin(a)))
		ringCenter := center.add(radial.mul(majorR))
		for j := 0; j <= minorSegs; j++ {
			b := 2 * math.Pi * float64(j) / float64(minorSegs)
			cb, sb := math.Cos(b), math.Sin(b)
			n := radial.mul(cb).add(w.mul(sb)).norm()
			pos := ringCenter.add(n.mul(minorR))
			s.addVert(pos, n, t*4.0, float64(j)/float64(minorSegs))
		}
	}
	for i := 0; i < majorSegs; i++ {
		row0 := baseIdx + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			i0 := row0 + uint32(j)
			i1 := i0 + 1
			i2 := row1 + uint32(j)
			i3 := i2 + 1
			s.addTri(i0, i2, i3)
			s.addTri(i0, i3, i1)
		}
	}
}

func mshwAddSphere(s *mshwSubmesh, center mshwVec3, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(slices + 1)

	for st := 0; st <= stacks; st++ {
		vf := float64(st) / float64(stacks)
		phi := math.Pi * vf
		sp, cp := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			uf := float64(sl) / float64(slices)
			theta := 2 * math.Pi * uf
			n := mshwV3(sp*math.Cos(theta), cp, sp*math.Sin(theta))
			pos := center.add(n.mul(radius))
			s.addVert(pos, n, uf, vf)
		}
	}
	for st := 0; st < stacks; st++ {
		row0 := baseIdx + uint32(st)*stride
		row1 := row0 + stride
		for sl := 0; sl < slices; sl++ {
			i0 := row0 + uint32(sl)
			i1 := i0 + 1
			i2 := row1 + uint32(sl)
			i3 := i2 + 1
			if st > 0 {
				s.addTri(i0, i1, i2)
			}
			if st < stacks-1 {
				s.addTri(i1, i3, i2)
			}
		}
	}
}

func mshwGroundAndScale(subs []*mshwSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sf := float32(scale)
	shiftY := float32(minY)
	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * sf,
				Y: (p.Y - shiftY) * sf,
				Z: p.Z * sf,
			}
		}
	}
}

// --- Deterministic PRNG and utilities ---

type mshwRNG struct {
	state uint64
}

func mshwNewRNG(seed int64) *mshwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshwRNG{state: s}
}

func (r *mshwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mshwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mshwSRGB(r, g, b uint8) [3]float32 {
	return [3]float32{
		float32(mshwSRGBToLinear(float64(r) / 255.0)),
		float32(mshwSRGBToLinear(float64(g) / 255.0)),
		float32(mshwSRGBToLinear(float64(b) / 255.0)),
	}
}

func mshwSRGBToLinear(c float64) float64 {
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

func mshwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mshwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mshwCleanZero(v[0]), mshwCleanZero(v[1]), mshwCleanZero(v[2])}
}

func mshwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshshipwheel-*.tmp")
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
