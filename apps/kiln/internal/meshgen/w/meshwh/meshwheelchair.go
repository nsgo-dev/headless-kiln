package meshwh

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
	mwchDefaultPreset    = "hospital"
	mwchDefaultScale     = 1.0
	mwchDefaultSpokes    = 12
	mwchDefaultFootrests = true
	mwchDefaultSeed      = int64(1)

	mwchMinSpokes = 8
	mwchMaxSpokes = 20
)

var MeshwheelchairCommand = &clikit.Command{
	Name:    "meshwheelchair",
	Summary: "Generate procedural hospital, vintage, electric, sports, abandoned, and sci-fi wheelchair GLBs",
	Define:  mwchDefine,
}

type mwchOptions struct {
	Preset    string
	Scale     float64
	Spokes    int
	Footrests bool
	Finish    string
	Seed      int64
}

type mwchReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Spokes    int        `json:"spokes"`
	Footrests bool       `json:"footrests"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwchResult struct {
	clikit.Result
	mwchReport
}

func mwchDefaultOptions() mwchOptions {
	return mwchOptions{
		Preset:    mwchDefaultPreset,
		Scale:     mwchDefaultScale,
		Spokes:    mwchDefaultSpokes,
		Footrests: mwchDefaultFootrests,
		Seed:      mwchDefaultSeed,
	}
}

func mwchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mwchDefaultOptions()
	var (
		outPath   string
		preset    string
		scale     float64
		spokes    int
		footrests bool
		finish    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "wheelchair `style`: hospital, vintage, electric, sports, abandoned, or scifi")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall uniform `scale` multiplier (> 0)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "number of radial wheel `spokes` (8..20)")
	fs.BoolVar(&footrests, "footrests", defaults.Footrests, "include hinged front footrest plates")
	fs.StringVar(&finish, "finish", "", "frame material `finish`: chrome, black, wood, rusted, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wheelchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wheelchair needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "hospital", "vintage", "electric", "sports", "abandoned", "scifi":
		default:
			return clikit.Usagef("-style must be hospital, vintage, electric, sports, abandoned, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if spokes < mwchMinSpokes || spokes > mwchMaxSpokes {
			return clikit.Usagef("-spokes must be in [%d, %d], got %d", mwchMinSpokes, mwchMaxSpokes, spokes)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "chrome", "black", "wood", "rusted", "scifi":
			default:
				return clikit.Usagef("-finish must be chrome, black, wood, rusted, or scifi, got %q", finish)
			}
		}

		opts := mwchOptions{
			Preset:    preset,
			Scale:     scale,
			Spokes:    spokes,
			Footrests: footrests,
			Finish:    finish,
			Seed:      seed,
		}

		rep, err := mwchWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwchResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwheelchair"},
			mwchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, spokes=%d, footrests=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Spokes, rep.Footrests, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwchDefaultFinishForPreset(preset string) string {
	switch preset {
	case "vintage":
		return "wood"
	case "electric", "sports":
		return "black"
	case "abandoned":
		return "rusted"
	case "scifi":
		return "scifi"
	default:
		return "chrome"
	}
}

type mwchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwchMaterials struct {
	frame      *mwchSubmesh
	upholstery *mwchSubmesh
	metal      *mwchSubmesh
	rubber     *mwchSubmesh
	footrest   *mwchSubmesh
	accent     *mwchSubmesh
}

func mwchNewMaterials() *mwchMaterials {
	return &mwchMaterials{
		frame:      &mwchSubmesh{},
		upholstery: &mwchSubmesh{},
		metal:      &mwchSubmesh{},
		rubber:     &mwchSubmesh{},
		footrest:   &mwchSubmesh{},
		accent:     &mwchSubmesh{},
	}
}

func (m *mwchMaterials) all() []*mwchSubmesh {
	return []*mwchSubmesh{m.frame, m.upholstery, m.metal, m.rubber, m.footrest, m.accent}
}

type mwchRNG struct {
	state uint64
}

func mwchNewRNG(seed int64) *mwchRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwchRNG{state: s}
}

func (r *mwchRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwchRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mwchRNG) signed(mag float64) float64 {
	return (r.float64()*2.0 - 1.0) * mag
}

func mwchBuildWheelchair(opts mwchOptions) (*scenemodel.Built, mwchReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwchDefaultPreset
	}
	switch preset {
	case "hospital", "vintage", "electric", "sports", "abandoned", "scifi":
	default:
		return nil, mwchReport{}, fmt.Errorf("gen mesh wheelchair: unknown style %q", preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mwchDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, mwchReport{}, fmt.Errorf("gen mesh wheelchair: scale must be finite and > 0, got %v", scale)
	}

	spokes := opts.Spokes
	if spokes == 0 {
		spokes = mwchDefaultSpokes
	}
	if spokes < mwchMinSpokes || spokes > mwchMaxSpokes {
		return nil, mwchReport{}, fmt.Errorf("gen mesh wheelchair: spokes must be in [%d, %d], got %d", mwchMinSpokes, mwchMaxSpokes, spokes)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mwchDefaultFinishForPreset(preset)
	}
	switch finish {
	case "chrome", "black", "wood", "rusted", "scifi":
	default:
		return nil, mwchReport{}, fmt.Errorf("gen mesh wheelchair: unknown finish %q", finish)
	}

	normOpts := mwchOptions{
		Preset:    preset,
		Scale:     scale,
		Spokes:    spokes,
		Footrests: opts.Footrests,
		Finish:    finish,
		Seed:      opts.Seed,
	}

	meshes := mwchNewMaterials()
	rng := mwchNewRNG(normOpts.Seed)

	switch normOpts.Preset {
	case "hospital":
		mwchBuildHospital(normOpts, rng, meshes)
	case "vintage":
		mwchBuildVintage(normOpts, rng, meshes)
	case "electric":
		mwchBuildElectric(normOpts, rng, meshes)
	case "sports":
		mwchBuildSports(normOpts, rng, meshes)
	case "abandoned":
		mwchBuildAbandoned(normOpts, rng, meshes)
	case "scifi":
		mwchBuildSciFi(normOpts, rng, meshes)
	}

	mwchScaleAll(scale, meshes.all()...)
	mwchGroundAll(meshes.all()...)

	specs := mwchBuildMaterialSpecs(normOpts, meshes)
	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.WithArea(s.mesh.positions, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("wheelchair")
	if err := root.AddChild(node); err != nil {
		return nil, mwchReport{}, fmt.Errorf("gen mesh wheelchair: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wheelchair": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "wheelchair",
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

	rep := mwchReport{
		Preset:    normOpts.Preset,
		Finish:    normOpts.Finish,
		Scale:     normOpts.Scale,
		Spokes:    normOpts.Spokes,
		Footrests: normOpts.Footrests,
		Seed:      normOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwchCleanVec3(bMin),
		BoundsMax: mwchCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwchWriteGLB(outPath string, opts mwchOptions) (mwchReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwchReport{}, errors.New("gen mesh wheelchair: output path is required")
	}

	built, rep, err := mwchBuildWheelchair(opts)
	if err != nil {
		return mwchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwchReport{}, fmt.Errorf("gen mesh wheelchair: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwchReport{}, fmt.Errorf("gen mesh wheelchair: mkdir: %w", err)
	}
	if err := mwchWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwchReport{}, fmt.Errorf("gen mesh wheelchair: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mwchMatSpec struct {
	name string
	mesh *mwchSubmesh
	mat  scenemodel.Material
}

func mwchBuildMaterialSpecs(opts mwchOptions, meshes *mwchMaterials) []mwchMatSpec {
	// Frame finish palette
	var frameRGB [3]float64
	var frameRough, frameMetal float32
	switch opts.Finish {
	case "chrome":
		frameRGB = mwchSRGB(0.84, 0.86, 0.89)
		frameRough, frameMetal = 0.16, 0.92
	case "black":
		frameRGB = mwchSRGB(0.13, 0.14, 0.16)
		frameRough, frameMetal = 0.44, 0.55
	case "wood":
		frameRGB = mwchSRGB(0.46, 0.30, 0.17)
		frameRough, frameMetal = 0.64, 0.04
	case "rusted":
		frameRGB = mwchSRGB(0.42, 0.22, 0.14)
		frameRough, frameMetal = 0.84, 0.38
	case "scifi":
		frameRGB = mwchSRGB(0.92, 0.94, 0.97)
		frameRough, frameMetal = 0.22, 0.20
	}

	// Upholstery, metal wheel, rubber tire, footrest, accent defaults per style
	upholRGB := mwchSRGB(0.14, 0.24, 0.36)
	upholRough, upholMetal := float32(0.58), float32(0.02)

	metalRGB := mwchSRGB(0.78, 0.80, 0.84)
	metalRough, metalMetal := float32(0.24), float32(0.88)

	rubberRGB := mwchSRGB(0.10, 0.11, 0.12)
	rubberRough, rubberMetal := float32(0.82), float32(0.02)

	footRGB := mwchSRGB(0.32, 0.35, 0.39)
	footRough, footMetal := float32(0.52), float32(0.60)

	accentRGB := mwchSRGB(0.18, 0.55, 0.78)
	accentRough, accentMetal := float32(0.32), float32(0.35)
	var accentEmissive math3d.Vec3

	switch opts.Preset {
	case "vintage":
		upholRGB = mwchSRGB(0.72, 0.58, 0.36) // woven cane wicker
		upholRough = 0.78
		metalRGB = mwchSRGB(0.28, 0.27, 0.26) // aged wrought iron rims & spokes
		metalRough, metalMetal = 0.52, 0.78
		footRGB = mwchSRGB(0.42, 0.28, 0.16) // timber leg-rest board
		footRough, footMetal = 0.68, 0.04
		accentRGB = mwchSRGB(0.74, 0.58, 0.24) // antique brass rivets & hub caps
		accentRough, accentMetal = 0.30, 0.85
	case "electric":
		upholRGB = mwchSRGB(0.16, 0.17, 0.20) // contoured charcoal leatherette
		upholRough = 0.48
		metalRGB = mwchSRGB(0.68, 0.71, 0.75) // alloy rims
		footRGB = mwchSRGB(0.20, 0.22, 0.25)
		accentRGB = mwchSRGB(0.12, 0.78, 0.42) // joystick power LED & trim
		accentRough, accentMetal = 0.20, 0.20
		accentEmissive = math3d.Vec3{
			X: float32(accentRGB[0] * 1.3),
			Y: float32(accentRGB[1] * 1.3),
			Z: float32(accentRGB[2] * 1.3),
		}
	case "sports":
		upholRGB = mwchSRGB(0.12, 0.13, 0.15) // ballistic nylon tension sling
		upholRough = 0.72
		metalRGB = mwchSRGB(0.82, 0.84, 0.88) // lightweight aluminum
		metalRough, metalMetal = 0.20, 0.90
		accentRGB = mwchSRGB(0.86, 0.20, 0.16) // anodized racing red hubs/clamps
		accentRough, accentMetal = 0.26, 0.82
	case "abandoned":
		upholRGB = mwchSRGB(0.28, 0.26, 0.22) // faded stained asylum vinyl
		upholRough = 0.86
		metalRGB = mwchSRGB(0.44, 0.32, 0.24) // corroded steel spokes
		metalRough, metalMetal = 0.78, 0.48
		rubberRGB = mwchSRGB(0.18, 0.17, 0.16) // dusty perished rubber
		rubberRough = 0.92
		footRGB = mwchSRGB(0.38, 0.24, 0.17)
		footRough, footMetal = 0.84, 0.42
		accentRGB = mwchSRGB(0.55, 0.48, 0.34) // yellowed patient tag
		accentRough, accentMetal = 0.76, 0.05
	case "scifi":
		upholRGB = mwchSRGB(0.18, 0.22, 0.28) // ergonomic dark med-foam
		upholRough = 0.42
		metalRGB = mwchSRGB(0.70, 0.76, 0.82) // brushed titanium
		metalRough, metalMetal = 0.22, 0.86
		footRGB = mwchSRGB(0.24, 0.28, 0.34)
		footRough, footMetal = 0.36, 0.68
		accentRGB = mwchSRGB(0.14, 0.86, 0.98) // cyan repulsor & telemetry glow
		accentRough, accentMetal = 0.14, 0.10
		accentEmissive = math3d.Vec3{
			X: float32(accentRGB[0] * 1.8),
			Y: float32(accentRGB[1] * 1.8),
			Z: float32(accentRGB[2] * 1.8),
		}
	}

	return []mwchMatSpec{
		{
			name: "wheelchair_frame",
			mesh: meshes.frame,
			mat: scenemodel.Material{
				Name:      "wheelchair_frame",
				BaseColor: mwchVec4(frameRGB),
				Roughness: frameRough,
				Metallic:  frameMetal,
			},
		},
		{
			name: "wheelchair_upholstery",
			mesh: meshes.upholstery,
			mat: scenemodel.Material{
				Name:      "wheelchair_upholstery",
				BaseColor: mwchVec4(upholRGB),
				Roughness: upholRough,
				Metallic:  upholMetal,
			},
		},
		{
			name: "wheelchair_metal",
			mesh: meshes.metal,
			mat: scenemodel.Material{
				Name:      "wheelchair_metal",
				BaseColor: mwchVec4(metalRGB),
				Roughness: metalRough,
				Metallic:  metalMetal,
			},
		},
		{
			name: "wheelchair_rubber",
			mesh: meshes.rubber,
			mat: scenemodel.Material{
				Name:      "wheelchair_rubber",
				BaseColor: mwchVec4(rubberRGB),
				Roughness: rubberRough,
				Metallic:  rubberMetal,
			},
		},
		{
			name: "wheelchair_footrest",
			mesh: meshes.footrest,
			mat: scenemodel.Material{
				Name:      "wheelchair_footrest",
				BaseColor: mwchVec4(footRGB),
				Roughness: footRough,
				Metallic:  footMetal,
			},
		},
		{
			name: "wheelchair_accent",
			mesh: meshes.accent,
			mat: scenemodel.Material{
				Name:      "wheelchair_accent",
				BaseColor: mwchVec4(accentRGB),
				Roughness: accentRough,
				Metallic:  accentMetal,
				Emissive:  accentEmissive,
			},
		},
	}
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

func mwchBuildHospital(opts mwchOptions, rng *mwchRNG, m *mwchMaterials) {
	const (
		halfSeatW = 0.23
		seatY     = 0.48
		seatBackZ = -0.18
		seatFrtZ  = 0.24
		backTopY  = 0.92
		armY      = 0.72
		tubeR     = 0.012
		rearR     = 0.30
		rearZ     = -0.14
		rearX     = 0.295
		casterR   = 0.09
		casterZ   = 0.26
		casterX   = 0.235
	)

	// Side frames, push canes, armrests, and wheel-lock brakes
	for _, side := range []float64{-1, 1} {
		x := side * halfSeatW
		// Lower horizontal rail
		mwchAddTube(m.frame, mwchV3(x, 0.22, seatBackZ-0.02), mwchV3(x, 0.22, seatFrtZ+0.02), tubeR, tubeR, 10, true)
		// Seat horizontal rail
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ), mwchV3(x, seatY, seatFrtZ), tubeR, tubeR, 10, true)
		// Front vertical downtube to caster housing
		mwchAddTube(m.frame, mwchV3(x, seatY, seatFrtZ), mwchV3(x, 0.22, seatFrtZ+0.02), tubeR, tubeR, 10, true)
		// Rear upright post & backrest cane
		mwchAddTube(m.frame, mwchV3(x, 0.22, seatBackZ-0.02), mwchV3(x, seatY, seatBackZ), tubeR, tubeR, 10, true)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ), mwchV3(x, backTopY, seatBackZ-0.05), tubeR, tubeR, 10, true)
		// Rearward push handle curve + rubber grip
		handleStart := mwchV3(x, backTopY, seatBackZ-0.05)
		handleMid := mwchV3(x, backTopY+0.01, seatBackZ-0.13)
		handleEnd := mwchV3(x, backTopY, seatBackZ-0.23)
		mwchAddTube(m.frame, handleStart, handleMid, tubeR, tubeR, 10, true)
		mwchAddTube(m.rubber, handleMid, handleEnd, tubeR*1.38, tubeR*1.32, 12, true)
		// Rear tipping lever stub
		mwchAddTube(m.frame, mwchV3(x, 0.22, seatBackZ-0.02), mwchV3(x, 0.14, seatBackZ-0.15), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.rubber, mwchV3(x, 0.14, seatBackZ-0.15), mwchV3(x, 0.13, seatBackZ-0.20), tubeR*1.05, tubeR*1.05, 8, true)

		// Armrest support loop + side skirt guard + padded arm pad
		armX := side * (halfSeatW + 0.022)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ+0.02), mwchV3(armX, armY, seatBackZ+0.02), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatFrtZ-0.02), mwchV3(armX, armY, seatFrtZ-0.03), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.frame, mwchV3(armX, armY, seatBackZ+0.02), mwchV3(armX, armY, seatFrtZ-0.03), tubeR*0.9, tubeR*0.9, 8, true)
		mwchAddBox(m.rubber, mwchV3(armX, armY+0.018, 0.02), mwchV3(0.052, 0.026, 0.34), 0, 0, 0)
		// Stainless side clothing guard panel
		mwchAddBox(m.metal, mwchV3(side*(halfSeatW+0.016), seatY+0.095, -0.02), mwchV3(0.006, 0.16, 0.30), 0, 0, 0)

		// Wheel lock brake lever near front of rear wheel
		mwchAddTube(m.metal, mwchV3(x, seatY-0.05, 0.10), mwchV3(side*(halfSeatW+0.045), seatY+0.04, 0.14), 0.007, 0.007, 8, true)
		mwchAddSphere(m.rubber, mwchV3(side*(halfSeatW+0.048), seatY+0.05, 0.145), 0.012, 0.016, 0.012, 8, 6)

		// Axle boss and large spoked rear wheel
		mwchAddTube(m.metal, mwchV3(x, rearR, rearZ), mwchV3(side*rearX, rearR, rearZ), 0.014, 0.014, 10, true)
		mwchAddWheel(m, mwchWheelParams{
			center:     mwchV3(side*rearX, rearR, rearZ),
			side:       side,
			radius:     rearR,
			tireMinor:  0.016,
			rimMinor:   0.009,
			spokes:     opts.Spokes,
			pushRim:    true,
			pushRimOff: 0.022,
			camberRad:  0,
			wobbleRad:  0,
			rng:        rng,
		})

		// Front swivel caster
		mwchAddCaster(m, mwchV3(side*casterX, casterR, casterZ), casterR, 0.018, 0.22-casterR, 0)
	}

	// Folding X-brace cross-frame beneath seat
	for _, zOff := range []float64{-0.06, 0.12} {
		mwchAddTube(m.frame, mwchV3(-halfSeatW, 0.23, zOff), mwchV3(halfSeatW, seatY-0.02, zOff), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.frame, mwchV3(halfSeatW, 0.23, zOff), mwchV3(-halfSeatW, seatY-0.02, zOff), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddSphere(m.metal, mwchV3(0, (0.23+seatY-0.02)*0.5, zOff), 0.016, 0.016, 0.016, 8, 6)
	}
	// Cross-brace tie bar
	mwchAddTube(m.metal, mwchV3(0, (0.23+seatY-0.02)*0.5, -0.08), mwchV3(0, (0.23+seatY-0.02)*0.5, 0.14), 0.008, 0.008, 8, true)

	// Padded vinyl seat & backrest sling
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.014, 0.03), mwchV3(halfSeatW*2.0-0.02, 0.032, 0.41), 0.02, 0, 0)
	mwchAddBox(m.upholstery, mwchV3(0, (seatY+backTopY)*0.5+0.02, seatBackZ-0.026), mwchV3(halfSeatW*2.0-0.02, backTopY-seatY-0.04, 0.030), -0.11, 0, 0)
	// Rear chart pocket / hospital ID tag accent
	mwchAddBox(m.accent, mwchV3(0, seatY+0.22, seatBackZ-0.048), mwchV3(0.24, 0.15, 0.010), -0.11, 0, 0)

	if opts.Footrests {
		mwchAddFoldingFootrests(m, halfSeatW, seatY, seatFrtZ, tubeR, 0)
	}
}

func mwchBuildVintage(opts mwchOptions, rng *mwchRNG, m *mwchMaterials) {
	const (
		halfSeatW = 0.235
		seatY     = 0.50
		seatBackZ = -0.18
		seatFrtZ  = 0.25
		backTopY  = 1.08
		armY      = 0.75
		woodR     = 0.016
		rearR     = 0.34
		rearZ     = -0.10
		rearX     = 0.305
		casterR   = 0.105
		casterZ   = 0.29
		casterX   = 0.21
	)

	// Bentwood side rails, turned armrests, and high arched backrest posts
	for _, side := range []float64{-1, 1} {
		x := side * halfSeatW
		// Lower timber stretcher
		mwchAddTube(m.frame, mwchV3(x, 0.24, seatBackZ-0.04), mwchV3(x, 0.24, seatFrtZ+0.04), woodR*0.85, woodR*0.85, 10, true)
		// Seat timber rail
		mwchAddBox(m.frame, mwchV3(x, seatY-0.015, 0.03), mwchV3(0.034, 0.042, 0.48), 0, 0, 0)
		// Front & rear legs
		mwchAddTube(m.frame, mwchV3(x, seatY, seatFrtZ), mwchV3(x, 0.23, seatFrtZ+0.03), woodR, woodR*0.9, 10, true)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ), mwchV3(x, 0.24, seatBackZ-0.03), woodR, woodR*0.9, 10, true)
		// Tall slightly reclined backrest post
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ), mwchV3(x, backTopY, seatBackZ-0.11), woodR, woodR*0.88, 10, true)
		// Brass finial cap at top of backrest
		mwchAddSphere(m.accent, mwchV3(x, backTopY+0.016, seatBackZ-0.114), 0.018, 0.022, 0.018, 10, 8)
		// Scrolled wooden push handle
		mwchAddTube(m.frame, mwchV3(x, backTopY-0.10, seatBackZ-0.095), mwchV3(x, backTopY-0.12, seatBackZ-0.23), woodR*0.8, woodR*0.72, 10, true)
		mwchAddSphere(m.accent, mwchV3(x, backTopY-0.12, seatBackZ-0.235), 0.014, 0.014, 0.014, 8, 6)

		// Curved wooden armrest + 3 vertical turned spindles
		armX := side * (halfSeatW + 0.025)
		mwchAddBox(m.frame, mwchV3(armX, armY, 0.03), mwchV3(0.048, 0.028, 0.44), 0, 0, 0)
		for _, sz := range []float64{-0.08, 0.04, 0.16} {
			mwchAddTube(m.frame, mwchV3(x, seatY, sz), mwchV3(armX, armY-0.01, sz), 0.009, 0.008, 8, true)
		}

		// Tall spoked iron-rimmed wheel
		mwchAddTube(m.metal, mwchV3(x, rearR, rearZ), mwchV3(side*rearX, rearR, rearZ), 0.015, 0.015, 10, true)
		mwchAddWheel(m, mwchWheelParams{
			center:     mwchV3(side*rearX, rearR, rearZ),
			side:       side,
			radius:     rearR,
			tireMinor:  0.013,
			rimMinor:   0.011,
			spokes:     opts.Spokes,
			pushRim:    true,
			pushRimOff: 0.024,
			camberRad:  0,
			wobbleRad:  0,
			rng:        rng,
		})
		// Brass hub cap
		mwchAddSphere(m.accent, mwchV3(side*(rearX+0.022), rearR, rearZ), 0.018, 0.022, 0.022, 10, 8)

		// Front antique iron caster
		mwchAddCaster(m, mwchV3(side*casterX, casterR, casterZ), casterR, 0.015, 0.24-casterR, 0)
	}

	// Cross stretchers & arched top wooden crest rail
	mwchAddTube(m.frame, mwchV3(-halfSeatW, 0.24, -0.05), mwchV3(halfSeatW, 0.24, -0.05), woodR*0.85, woodR*0.85, 10, true)
	mwchAddTube(m.frame, mwchV3(-halfSeatW, 0.24, 0.18), mwchV3(halfSeatW, 0.24, 0.18), woodR*0.85, woodR*0.85, 10, true)
	mwchAddBox(m.frame, mwchV3(0, backTopY-0.02, seatBackZ-0.106), mwchV3(halfSeatW*2.0+0.02, 0.055, 0.032), -0.18, 0, 0)

	// Woven cane-wicker seat & high backrest panels with subtle horizontal weave ribs
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.008, 0.035), mwchV3(halfSeatW*2.0-0.03, 0.026, 0.42), 0.02, 0, 0)
	mwchAddBox(m.upholstery, mwchV3(0, (seatY+backTopY)*0.5, seatBackZ-0.055), mwchV3(halfSeatW*2.0-0.035, backTopY-seatY-0.06, 0.024), -0.18, 0, 0)
	for i := 0; i < 5; i++ {
		t := float64(i+1) / 6.0
		ry := seatY + t*(backTopY-seatY-0.08)
		rz := seatBackZ - t*0.105
		mwchAddTube(m.frame, mwchV3(-halfSeatW+0.01, ry, rz), mwchV3(halfSeatW-0.01, ry, rz), 0.005, 0.005, 6, true)
	}

	// Reclining wooden leg-rest and footrest board
	if opts.Footrests {
		for _, side := range []float64{-1, 1} {
			x := side * (halfSeatW - 0.03)
			mwchAddTube(m.frame, mwchV3(x, seatY-0.02, seatFrtZ), mwchV3(x, 0.18, seatFrtZ+0.24), woodR*0.75, woodR*0.75, 8, true)
		}
		mwchAddBox(m.footrest, mwchV3(0, 0.34, seatFrtZ+0.12), mwchV3(halfSeatW*2.0-0.06, 0.022, 0.28), 0.92, 0, 0)
		mwchAddBox(m.footrest, mwchV3(0, 0.16, seatFrtZ+0.28), mwchV3(halfSeatW*2.0-0.05, 0.024, 0.14), 0.08, 0, 0)
	}
}

func mwchBuildElectric(opts mwchOptions, rng *mwchRNG, m *mwchMaterials) {
	const (
		baseW   = 0.46
		baseH   = 0.22
		baseLen = 0.56
		baseY   = 0.23
		seatY   = 0.52
		driveR  = 0.185
		driveX  = 0.29
		driveZ  = -0.04
		casterR = 0.095
	)

	// Heavy motorized battery box chassis + shroud trim + pedestal column
	mwchAddBox(m.frame, mwchV3(0, baseY, 0.02), mwchV3(baseW, baseH, baseLen), 0, 0, 0)
	mwchAddBox(m.footrest, mwchV3(0, baseY-0.06, 0.02), mwchV3(baseW+0.03, 0.06, baseLen+0.03), 0, 0, 0)
	mwchAddTube(m.metal, mwchV3(0, baseY+baseH*0.5, -0.02), mwchV3(0, seatY-0.02, -0.02), 0.048, 0.044, 14, true)
	// Rear motor housing cylinders
	for _, side := range []float64{-1, 1} {
		mwchAddTube(m.metal, mwchV3(side*0.16, driveR, driveZ), mwchV3(side*driveX, driveR, driveZ), 0.045, 0.036, 12, true)
		// Thick pneumatic drive wheel (no push-rim)
		mwchAddWheel(m, mwchWheelParams{
			center:     mwchV3(side*driveX, driveR, driveZ),
			side:       side,
			radius:     driveR,
			tireMinor:  0.042,
			rimMinor:   0.016,
			spokes:     opts.Spokes,
			pushRim:    false,
			pushRimOff: 0,
			camberRad:  0,
			wobbleRad:  0,
			rng:        rng,
		})
		// Front swivel casters
		mwchAddCaster(m, mwchV3(side*0.21, casterR, 0.30), casterR, 0.026, baseY-0.05-casterR, 0)
		// Rear anti-tip rollers
		mwchAddCaster(m, mwchV3(side*0.18, 0.06, -0.32), 0.06, 0.020, baseY-0.08-0.06, 0)
	}

	// Contoured captain's seat: base cushion, side bolsters, high back, headrest
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.045, 0.04), mwchV3(0.46, 0.095, 0.44), 0.03, 0, 0)
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.30, -0.17), mwchV3(0.44, 0.46, 0.095), -0.14, 0, 0)
	// Side lumbar bolsters
	for _, side := range []float64{-1, 1} {
		mwchAddBox(m.upholstery, mwchV3(side*0.225, seatY+0.28, -0.125), mwchV3(0.065, 0.38, 0.09), -0.14, side*0.25, 0)
	}
	// Headrest stem + cushion
	mwchAddTube(m.metal, mwchV3(0, seatY+0.50, -0.20), mwchV3(0, seatY+0.60, -0.21), 0.014, 0.014, 10, true)
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.63, -0.205), mwchV3(0.24, 0.13, 0.075), -0.10, 0, 0)

	// Padded armrests + right-side joystick controller pod
	for _, side := range []float64{-1, 1} {
		armX := side * 0.275
		mwchAddTube(m.frame, mwchV3(side*0.21, seatY+0.02, -0.10), mwchV3(armX, seatY+0.22, -0.10), 0.014, 0.014, 10, true)
		mwchAddTube(m.frame, mwchV3(armX, seatY+0.22, -0.14), mwchV3(armX, seatY+0.22, 0.20), 0.014, 0.014, 10, true)
		mwchAddBox(m.rubber, mwchV3(armX, seatY+0.245, 0.03), mwchV3(0.072, 0.038, 0.36), 0, 0, 0)
	}
	// Right-side joystick controller module (+X)
	joyX := 0.275
	joyY := seatY + 0.24
	joyZ := 0.27
	mwchAddBox(m.frame, mwchV3(joyX, joyY, joyZ), mwchV3(0.082, 0.048, 0.14), 0, 0, 0)
	mwchAddTube(m.rubber, mwchV3(joyX, joyY+0.024, joyZ+0.02), mwchV3(joyX, joyY+0.082, joyZ+0.02), 0.012, 0.008, 10, true)
	mwchAddSphere(m.rubber, mwchV3(joyX, joyY+0.095, joyZ+0.02), 0.022, 0.022, 0.022, 10, 8)
	// Illuminated battery gauge / power indicator LED
	mwchAddBox(m.accent, mwchV3(joyX, joyY+0.028, joyZ-0.035), mwchV3(0.042, 0.008, 0.028), 0, 0, 0)

	// Center-mounted flip-up footplate
	if opts.Footrests {
		mwchAddTube(m.frame, mwchV3(0, baseY+0.02, baseLen*0.5), mwchV3(0, 0.13, 0.44), 0.018, 0.016, 10, true)
		mwchAddBox(m.footrest, mwchV3(0, 0.115, 0.48), mwchV3(0.32, 0.022, 0.18), 0.06, 0, 0)
	}
}

func mwchBuildSports(opts mwchOptions, rng *mwchRNG, m *mwchMaterials) {
	const (
		halfSeatW = 0.205
		seatY     = 0.44
		seatBackZ = -0.16
		seatFrtZ  = 0.22
		backTopY  = 0.76
		tubeR     = 0.013
		rearR     = 0.31
		rearZ     = -0.10
		rearX     = 0.295
		camberRad = 0.21 // ~12 deg inward top tilt
		casterR   = 0.062
		casterZ   = 0.29
		casterX   = 0.17
	)

	// Rigid tapered athletic frame (no armrests, low rigid back)
	for _, side := range []float64{-1, 1} {
		x := side * halfSeatW
		fx := side * casterX
		// Sloped seat rail (bucket dump)
		mwchAddTube(m.frame, mwchV3(x, seatY-0.03, seatBackZ), mwchV3(x, seatY+0.02, seatFrtZ), tubeR, tubeR, 10, true)
		// Tapered front frame strut down to compact caster
		mwchAddTube(m.frame, mwchV3(x, seatY+0.02, seatFrtZ), mwchV3(fx, 0.14, casterZ), tubeR, tubeR, 10, true)
		// Rigid diagonal frame brace to axle tube
		mwchAddTube(m.frame, mwchV3(fx, 0.14, casterZ), mwchV3(x, rearR-0.02, rearZ), tubeR*0.9, tubeR*0.9, 10, true)
		// Low rigid backrest upright
		mwchAddTube(m.frame, mwchV3(x, seatY-0.03, seatBackZ), mwchV3(x, backTopY, seatBackZ-0.03), tubeR, tubeR*0.9, 10, true)
		// Anodized clamp accent at axle & front bend
		mwchAddSphere(m.accent, mwchV3(x, seatY+0.02, seatFrtZ), 0.019, 0.019, 0.019, 10, 8)

		// Cambered rear athletic wheel
		mwchAddWheel(m, mwchWheelParams{
			center:     mwchV3(side*rearX, rearR, rearZ),
			side:       side,
			radius:     rearR,
			tireMinor:  0.015,
			rimMinor:   0.009,
			spokes:     opts.Spokes,
			pushRim:    true,
			pushRimOff: 0.020,
			camberRad:  camberRad,
			wobbleRad:  0,
			rng:        rng,
		})
		// Anodized racing hub cap
		mwchAddSphere(m.accent, mwchV3(side*(rearX+0.018), rearR, rearZ), 0.016, 0.020, 0.020, 10, 8)

		// Small fast front caster
		mwchAddCaster(m, mwchV3(fx, casterR, casterZ), casterR, 0.014, 0.14-casterR, 0)
	}

	// Rigid camber axle bar across rear wheels
	mwchAddTube(m.metal, mwchV3(-rearX, rearR-0.02, rearZ), mwchV3(rearX, rearR-0.02, rearZ), 0.016, 0.016, 12, true)
	// Front bumper / court guard hoop
	mwchAddTube(m.frame, mwchV3(-casterX, 0.14, casterZ), mwchV3(-casterX*0.65, 0.14, casterZ+0.13), tubeR*0.85, tubeR*0.85, 8, true)
	mwchAddTube(m.frame, mwchV3(casterX, 0.14, casterZ), mwchV3(casterX*0.65, 0.14, casterZ+0.13), tubeR*0.85, tubeR*0.85, 8, true)
	mwchAddTube(m.frame, mwchV3(-casterX*0.65, 0.14, casterZ+0.13), mwchV3(casterX*0.65, 0.14, casterZ+0.13), tubeR*0.85, tubeR*0.85, 8, true)
	// Rear central anti-tip wheel strut + mini caster
	mwchAddTube(m.frame, mwchV3(0, rearR-0.02, rearZ), mwchV3(0, 0.09, rearZ-0.25), tubeR*0.8, tubeR*0.8, 8, true)
	mwchAddCaster(m, mwchV3(0, 0.042, rearZ-0.26), 0.042, 0.012, 0.048, 0)

	// Tensioned seat & low rigid backrest
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.005, 0.03), mwchV3(halfSeatW*2.0-0.01, 0.028, 0.37), -0.10, 0, 0)
	mwchAddBox(m.upholstery, mwchV3(0, (seatY+backTopY)*0.5, seatBackZ-0.018), mwchV3(halfSeatW*2.0-0.01, backTopY-seatY-0.02, 0.026), -0.09, 0, 0)
	mwchAddBox(m.accent, mwchV3(0, backTopY-0.04, seatBackZ-0.035), mwchV3(halfSeatW*1.6, 0.03, 0.008), -0.09, 0, 0)

	if opts.Footrests {
		mwchAddBox(m.footrest, mwchV3(0, 0.13, casterZ+0.07), mwchV3(casterX*1.7, 0.016, 0.13), 0.04, 0, 0)
	}
}

func mwchBuildAbandoned(opts mwchOptions, rng *mwchRNG, m *mwchMaterials) {
	const (
		halfSeatW = 0.23
		seatY     = 0.48
		seatBackZ = -0.18
		seatFrtZ  = 0.24
		backTopY  = 0.91
		armY      = 0.71
		tubeR     = 0.012
		rearR     = 0.30
		rearZ     = -0.14
		rearX     = 0.295
		casterR   = 0.09
		casterZ   = 0.26
		casterX   = 0.235
	)

	// Deterministic horror weathering offsets
	handleBend := 0.045 + rng.float64()*0.03
	casterSkew := 0.62 + rng.signed(0.28)
	wheelWobble := 0.065 + rng.float64()*0.035

	for _, side := range []float64{-1, 1} {
		x := side * halfSeatW
		mwchAddTube(m.frame, mwchV3(x, 0.22, seatBackZ-0.02), mwchV3(x, 0.22, seatFrtZ+0.02), tubeR, tubeR, 10, true)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ), mwchV3(x, seatY, seatFrtZ), tubeR, tubeR, 10, true)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatFrtZ), mwchV3(x, 0.22, seatFrtZ+0.02), tubeR, tubeR, 10, true)
		mwchAddTube(m.frame, mwchV3(x, 0.22, seatBackZ-0.02), mwchV3(x, seatY, seatBackZ), tubeR, tubeR, 10, true)

		topBendX := 0.0
		topBendY := 0.0
		if side > 0 {
			topBendX = handleBend
			topBendY = -0.025
		}
		topPt := mwchV3(x+topBendX, backTopY+topBendY, seatBackZ-0.055)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ), topPt, tubeR, tubeR, 10, true)
		handleEnd := mwchV3(x+topBendX*1.3, backTopY+topBendY-0.015, seatBackZ-0.21)
		mwchAddTube(m.frame, topPt, mwchV3(x+topBendX*1.15, backTopY+topBendY-0.005, seatBackZ-0.13), tubeR, tubeR, 8, true)
		// Missing grip on one side or worn grip
		if side < 0 {
			mwchAddTube(m.rubber, mwchV3(x, backTopY, seatBackZ-0.13), handleEnd, tubeR*1.3, tubeR*1.2, 10, true)
		} else {
			mwchAddTube(m.frame, mwchV3(x+topBendX*1.15, backTopY+topBendY-0.005, seatBackZ-0.13), handleEnd, tubeR*0.95, tubeR*0.92, 8, true)
		}

		// Worn armrests
		armX := side * (halfSeatW + 0.022)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatBackZ+0.02), mwchV3(armX, armY, seatBackZ+0.02), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.frame, mwchV3(x, seatY, seatFrtZ-0.02), mwchV3(armX, armY, seatFrtZ-0.03), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.frame, mwchV3(armX, armY, seatBackZ+0.02), mwchV3(armX, armY, seatFrtZ-0.03), tubeR*0.9, tubeR*0.9, 8, true)
		mwchAddBox(m.rubber, mwchV3(armX, armY+0.016, 0.01), mwchV3(0.048, 0.022, 0.30), 0, 0, side*0.04)

		// Rear spoked wheel (one slightly buckled/wobbled)
		mwchAddTube(m.metal, mwchV3(x, rearR, rearZ), mwchV3(side*rearX, rearR, rearZ), 0.014, 0.014, 10, true)
		wob := 0.0
		if side < 0 {
			wob = wheelWobble
		}
		mwchAddWheel(m, mwchWheelParams{
			center:     mwchV3(side*rearX, rearR, rearZ),
			side:       side,
			radius:     rearR,
			tireMinor:  0.016,
			rimMinor:   0.009,
			spokes:     opts.Spokes,
			pushRim:    true,
			pushRimOff: 0.022,
			camberRad:  0,
			wobbleRad:  wob,
			rng:        rng,
		})

		// Skewed front swivel caster on one side
		yaw := 0.0
		if side > 0 {
			yaw = casterSkew
		} else {
			yaw = -0.22 + rng.signed(0.1)
		}
		mwchAddCaster(m, mwchV3(side*casterX, casterR, casterZ), casterR, 0.018, 0.22-casterR, yaw)
	}

	// Folding X-brace
	for _, zOff := range []float64{-0.06, 0.12} {
		mwchAddTube(m.frame, mwchV3(-halfSeatW, 0.23, zOff), mwchV3(halfSeatW, seatY-0.02, zOff), tubeR*0.85, tubeR*0.85, 8, true)
		mwchAddTube(m.frame, mwchV3(halfSeatW, 0.23, zOff), mwchV3(-halfSeatW, seatY-0.02, zOff), tubeR*0.85, tubeR*0.85, 8, true)
	}

	// Torn/sagging split vinyl seat & slumped backrest
	mwchAddBox(m.upholstery, mwchV3(-0.09, seatY+0.006, 0.02), mwchV3(0.24, 0.026, 0.39), 0.06, 0.02, -0.08)
	mwchAddBox(m.upholstery, mwchV3(0.10, seatY+0.012, 0.04), mwchV3(0.20, 0.026, 0.36), -0.03, -0.04, 0.06)
	mwchAddBox(m.upholstery, mwchV3(0.01, (seatY+backTopY)*0.5+0.01, seatBackZ-0.028), mwchV3(halfSeatW*2.0-0.04, backTopY-seatY-0.06, 0.026), -0.14, 0, -0.05)
	// Faded crooked ward tag on backrest
	mwchAddBox(m.accent, mwchV3(-0.03, seatY+0.24, seatBackZ-0.048), mwchV3(0.16, 0.10, 0.008), -0.14, 0, 0.12)

	if opts.Footrests {
		mwchAddFoldingFootrests(m, halfSeatW, seatY, seatFrtZ, tubeR, 0.18)
	}
}

func mwchBuildSciFi(opts mwchOptions, _ *mwchRNG, m *mwchMaterials) {
	const (
		podY     = 0.18
		seatY    = 0.50
		backTopY = 1.04
	)

	// Sculpted hover/repulsor base pod with landing skids so grounded cleanly at Y=0
	mwchAddBox(m.frame, mwchV3(0, podY, 0.02), mwchV3(0.56, 0.13, 0.66), 0, 0, 0)
	mwchAddBox(m.metal, mwchV3(0, podY-0.05, 0.02), mwchV3(0.48, 0.06, 0.58), 0, 0, 0)
	// Twin sleek landing/hover skids
	for _, side := range []float64{-1, 1} {
		mwchAddBox(m.rubber, mwchV3(side*0.24, 0.03, 0.02), mwchV3(0.05, 0.04, 0.54), 0, 0, 0)
		// Side glowing cyan trim strips on pod
		mwchAddBox(m.accent, mwchV3(side*0.285, podY+0.01, 0.02), mwchV3(0.014, 0.022, 0.54), 0, 0, 0)
	}
	// Twin glowing cyan under-chassis repulsor rings
	mwchAddTorus(m.accent, mwchV3(0, 0.095, -0.14), mwchV3(0, 1, 0), 0.15, 0.018, 24, 10)
	mwchAddTorus(m.accent, mwchV3(0, 0.095, 0.18), mwchV3(0, 1, 0), 0.13, 0.016, 24, 10)
	// Central glowing repulsor core
	mwchAddDisc(m.accent, mwchV3(0, 0.09, 0.02), mwchV3(0, 1, 0), 0.075, 0.018, 18)

	// Swept central spine pedestal connecting pod to seat shell
	mwchAddTube(m.metal, mwchV3(0, podY+0.05, -0.14), mwchV3(0, seatY-0.02, -0.06), 0.058, 0.048, 16, true)
	mwchAddTube(m.frame, mwchV3(0, seatY-0.02, -0.18), mwchV3(0, backTopY-0.06, -0.25), 0.044, 0.032, 14, true)
	// Glowing cyan spine channel
	mwchAddBox(m.accent, mwchV3(0, (seatY+backTopY)*0.5, -0.26), mwchV3(0.024, 0.42, 0.016), -0.14, 0, 0)

	// White composite outer seat & backrest shell
	mwchAddBox(m.frame, mwchV3(0, seatY-0.015, 0.03), mwchV3(0.50, 0.055, 0.46), 0.04, 0, 0)
	mwchAddBox(m.frame, mwchV3(0, seatY+0.26, -0.205), mwchV3(0.48, 0.48, 0.048), -0.16, 0, 0)
	mwchAddBox(m.frame, mwchV3(0, backTopY-0.04, -0.24), mwchV3(0.28, 0.15, 0.045), -0.10, 0, 0)

	// Dark ergonomic med-bay cushions
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.032, 0.04), mwchV3(0.44, 0.056, 0.42), 0.04, 0, 0)
	mwchAddBox(m.upholstery, mwchV3(0, seatY+0.25, -0.165), mwchV3(0.42, 0.42, 0.046), -0.16, 0, 0)
	mwchAddBox(m.upholstery, mwchV3(0, backTopY-0.04, -0.205), mwchV3(0.23, 0.11, 0.040), -0.10, 0, 0)

	// Cantilevered armrests + holographic touch console on right arm
	for _, side := range []float64{-1, 1} {
		armX := side * 0.275
		mwchAddTube(m.metal, mwchV3(side*0.22, seatY+0.02, -0.12), mwchV3(armX, seatY+0.20, -0.08), 0.018, 0.016, 12, true)
		mwchAddBox(m.frame, mwchV3(armX, seatY+0.215, 0.06), mwchV3(0.068, 0.034, 0.38), 0, 0, 0)
		mwchAddBox(m.upholstery, mwchV3(armX, seatY+0.236, 0.04), mwchV3(0.056, 0.016, 0.30), 0, 0, 0)
	}
	// Right-arm illuminated touch control pad
	mwchAddBox(m.accent, mwchV3(0.275, seatY+0.238, 0.21), mwchV3(0.048, 0.010, 0.085), -0.12, 0, 0)

	// Retractable futuristic footrest deck
	if opts.Footrests {
		for _, side := range []float64{-1, 1} {
			mwchAddTube(m.metal, mwchV3(side*0.14, podY+0.02, 0.32), mwchV3(side*0.14, 0.14, 0.46), 0.014, 0.012, 10, true)
		}
		mwchAddBox(m.footrest, mwchV3(0, 0.125, 0.48), mwchV3(0.36, 0.022, 0.18), 0.12, 0, 0)
		mwchAddBox(m.accent, mwchV3(0, 0.132, 0.565), mwchV3(0.32, 0.010, 0.012), 0.12, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Reusable wheelchair sub-assemblies
// -----------------------------------------------------------------------------

type mwchWheelParams struct {
	center     math3d.Vec3
	side       float64 // -1 left, +1 right
	radius     float64
	tireMinor  float64
	rimMinor   float64
	spokes     int
	pushRim    bool
	pushRimOff float64
	camberRad  float64 // inward tilt at top
	wobbleRad  float64 // horror bend/skew around Y
	rng        *mwchRNG
}

func mwchAddWheel(m *mwchMaterials, p mwchWheelParams) {
	// Axle normal points outward along side * +X, tilted by camber and optional wobble
	nx := p.side * math.Cos(p.camberRad) * math.Cos(p.wobbleRad)
	ny := math.Sin(p.camberRad)
	nz := math.Sin(p.wobbleRad)
	normal := mwchNormalize(mwchV3(nx, ny, nz))

	// Rubber tire & metal rim
	tireMajor := p.radius - p.tireMinor
	rimMajor := tireMajor - p.tireMinor*0.65 - p.rimMinor*0.4
	mwchAddTorus(m.rubber, p.center, normal, tireMajor, p.tireMinor, 28, 10)
	mwchAddTorus(m.metal, p.center, normal, rimMajor, p.rimMinor, 24, 8)

	// Hub cylinder along axle normal
	hubHalf := 0.022
	p0 := mwchAddV3(p.center, mwchScaleV3(normal, -hubHalf))
	p1 := mwchAddV3(p.center, mwchScaleV3(normal, hubHalf))
	mwchAddTube(m.metal, p0, p1, 0.024, 0.024, 12, true)

	// Orthonormal basis in the wheel plane
	u, v := mwchOrthoBasis(normal)
	spokeR := 0.0032
	if p.radius < 0.22 {
		spokeR = 0.0075 // thicker alloy spokes on electric drive wheels
	}
	for i := 0; i < p.spokes; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(p.spokes)
		dir := mwchAddV3(mwchScaleV3(u, math.Cos(ang)), mwchScaleV3(v, math.Sin(ang)))
		dish := hubHalf * 0.65
		if i%2 == 1 {
			dish = -dish
		}
		hubPt := mwchAddV3(p.center, mwchScaleV3(normal, dish))
		rimPt := mwchAddV3(p.center, mwchScaleV3(dir, rimMajor))
		if p.wobbleRad > 0 && p.rng != nil && i%5 == 0 {
			// Slight bent spoke on abandoned style
			rimPt = mwchAddV3(rimPt, mwchScaleV3(normal, p.rng.signed(0.012)))
		}
		mwchAddTube(m.metal, hubPt, rimPt, spokeR, spokeR, 6, false)
	}

	// Outer hand push-rim + 4 mounting standoffs
	if p.pushRim {
		pushR := rimMajor * 0.87
		pushCenter := mwchAddV3(p.center, mwchScaleV3(normal, p.pushRimOff))
		mwchAddTorus(m.metal, pushCenter, normal, pushR, 0.0075, 24, 8)
		for i := 0; i < 4; i++ {
			ang := (math.Pi * 0.5) * float64(i)
			dir := mwchAddV3(mwchScaleV3(u, math.Cos(ang)), mwchScaleV3(v, math.Sin(ang)))
			a := mwchAddV3(p.center, mwchScaleV3(dir, rimMajor))
			b := mwchAddV3(pushCenter, mwchScaleV3(dir, pushR))
			mwchAddTube(m.metal, a, b, 0.0045, 0.0045, 6, true)
		}
	}
}

func mwchAddCaster(m *mwchMaterials, wheelCenter math3d.Vec3, radius, halfWidth, stemHeight, yawRad float64) {
	// Swivel stem top above wheelCenter (offset slightly forward along +Z before yaw)
	cosY, sinY := math.Cos(yawRad), math.Sin(yawRad)
	axleNormal := mwchV3(cosY, 0, -sinY)
	trailDir := mwchV3(sinY, 0, cosY)

	// Caster tire & hub
	tireMinor := math.Min(halfWidth, radius*0.26)
	mwchAddTorus(m.rubber, wheelCenter, axleNormal, radius-tireMinor, tireMinor, 18, 8)
	mwchAddDisc(m.metal, wheelCenter, axleNormal, radius-tireMinor*1.4, halfWidth*1.2, 14)

	// Fork crown above & slightly forward of axle
	crown := mwchAddV3(wheelCenter, mwchAddV3(mwchV3(0, radius+0.025, 0), mwchScaleV3(trailDir, radius*0.28)))
	stemTop := mwchAddV3(crown, mwchV3(0, math.Max(0.03, stemHeight-0.025), 0))
	mwchAddTube(m.metal, crown, stemTop, 0.011, 0.011, 8, true)

	// Twin fork legs embracing caster hub
	for _, s := range []float64{-1, 1} {
		axleSide := mwchAddV3(wheelCenter, mwchScaleV3(axleNormal, s*(halfWidth+0.008)))
		crownSide := mwchAddV3(crown, mwchScaleV3(axleNormal, s*(halfWidth+0.008)))
		mwchAddTube(m.metal, crownSide, axleSide, 0.006, 0.006, 6, true)
	}
	mwchAddTube(m.metal,
		mwchAddV3(wheelCenter, mwchScaleV3(axleNormal, -(halfWidth+0.012))),
		mwchAddV3(wheelCenter, mwchScaleV3(axleNormal, halfWidth+0.012)),
		0.005, 0.005, 6, true)
}

func mwchAddFoldingFootrests(m *mwchMaterials, halfSeatW, seatY, seatFrtZ, tubeR, skew float64) {
	for _, side := range []float64{-1, 1} {
		x := side * halfSeatW
		top := mwchV3(x, seatY-0.04, seatFrtZ)
		knee := mwchV3(x, 0.30, seatFrtZ+0.13)
		foot := mwchV3(x, 0.11, seatFrtZ+0.17)
		mwchAddTube(m.frame, top, knee, tubeR*0.8, tubeR*0.8, 8, true)
		mwchAddTube(m.frame, knee, foot, tubeR*0.8, tubeR*0.8, 8, true)

		// Flip-down footrest plate extending inward
		plateX := side * (halfSeatW - 0.095)
		plateRoll := 0.0
		if skew != 0 && side > 0 {
			plateRoll = skew
		}
		mwchAddBox(m.footrest, mwchV3(plateX, 0.11, seatFrtZ+0.19), mwchV3(0.17, 0.016, 0.15), 0.05, 0, plateRoll)
		// Heel loop strap behind plate
		mwchAddBox(m.rubber, mwchV3(plateX, 0.145, seatFrtZ+0.115), mwchV3(0.15, 0.045, 0.008), 0, 0, plateRoll)
	}
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh primitives
// -----------------------------------------------------------------------------

func mwchV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mwchAddV3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mwchSubV3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mwchScaleV3(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mwchCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mwchLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mwchNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mwchLen(v)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mwchOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(n.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mwchNormalize(mwchCross(ref, n))
	v := mwchNormalize(mwchCross(n, u))
	return u, v
}

func mwchRotateEuler(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return mwchV3(x, y, z)
}

func (sm *mwchSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3) {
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

func mwchAddBox(sm *mwchSubmesh, center, size math3d.Vec3, rx, ry, rz float64) {
	hx, hy, hz := float64(size.X)*0.5, float64(size.Y)*0.5, float64(size.Z)*0.5
	xf := func(x, y, z float64) math3d.Vec3 {
		return mwchAddV3(center, mwchRotateEuler(mwchV3(x, y, z), rx, ry, rz))
	}
	nf := func(x, y, z float64) math3d.Vec3 {
		return mwchNormalize(mwchRotateEuler(mwchV3(x, y, z), rx, ry, rz))
	}

	// +Z
	sm.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1))
	// -Z
	sm.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1))
	// +X
	sm.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0))
	// -X
	sm.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0))
	// +Y
	sm.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0))
	// -Y
	sm.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0))
}

func mwchAddTube(sm *mwchSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, capped bool) {
	axis := mwchSubV3(p1, p0)
	if mwchLen(axis) < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := mwchNormalize(axis)
	u, v := mwchOrthoBasis(dir)

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		radDir := mwchAddV3(mwchScaleV3(u, c), mwchScaleV3(v, s))
		v0 := mwchAddV3(p0, mwchScaleV3(radDir, r0))
		v1 := mwchAddV3(p1, mwchScaleV3(radDir, r1))
		sm.positions = append(sm.positions, v0, v1)
		sm.normals = append(sm.normals, radDir, radDir)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(t), Y: 0}, math3d.Vec2{X: float32(t), Y: 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, c, d, a, d, b)
	}

	if capped {
		mwchAddCap(sm, p0, mwchScaleV3(dir, -1), u, v, r0, segs, true)
		mwchAddCap(sm, p1, dir, u, v, r1, segs, false)
	}
}

func mwchAddCap(sm *mwchSubmesh, center, normal, u, v math3d.Vec3, r float64, segs int, flip bool) {
	if r <= 1e-7 {
		return
	}
	cIdx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, center)
	sm.normals = append(sm.normals, normal)
	sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	ringStart := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(segs)
		c, s := math.Cos(ang), math.Sin(ang)
		radDir := mwchAddV3(mwchScaleV3(u, c), mwchScaleV3(v, s))
		sm.positions = append(sm.positions, mwchAddV3(center, mwchScaleV3(radDir, r)))
		sm.normals = append(sm.normals, normal)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < segs; i++ {
		i0 := ringStart + uint32(i)
		i1 := ringStart + uint32(i+1)
		if flip {
			sm.indices = append(sm.indices, cIdx, i1, i0)
		} else {
			sm.indices = append(sm.indices, cIdx, i0, i1)
		}
	}
}

func mwchAddDisc(sm *mwchSubmesh, center, normal math3d.Vec3, radius, thickness float64, segs int) {
	n := mwchNormalize(normal)
	half := thickness * 0.5
	p0 := mwchAddV3(center, mwchScaleV3(n, -half))
	p1 := mwchAddV3(center, mwchScaleV3(n, half))
	mwchAddTube(sm, p0, p1, radius, radius, segs, true)
}

func mwchAddTorus(sm *mwchSubmesh, center, normal math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	n := mwchNormalize(normal)
	u, v := mwchOrthoBasis(n)

	base := uint32(len(sm.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		phi := tu * 2.0 * math.Pi
		cPhi, sPhi := math.Cos(phi), math.Sin(phi)
		radDir := mwchAddV3(mwchScaleV3(u, cPhi), mwchScaleV3(v, sPhi))
		ringCenter := mwchAddV3(center, mwchScaleV3(radDir, majorR))

		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := tv * 2.0 * math.Pi
			cTh, sTh := math.Cos(theta), math.Sin(theta)
			surfNormal := mwchNormalize(mwchAddV3(mwchScaleV3(radDir, cTh), mwchScaleV3(n, sTh)))
			pos := mwchAddV3(ringCenter, mwchScaleV3(surfNormal, minorR))
			sm.positions = append(sm.positions, pos)
			sm.normals = append(sm.normals, surfNormal)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(tu), Y: float32(tv)})
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
}

func mwchAddSphere(sm *mwchSubmesh, center math3d.Vec3, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		tv := float64(r) / float64(rings)
		phi := tv * math.Pi
		sPhi, cPhi := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			tu := float64(s) / float64(segs)
			theta := tu * 2.0 * math.Pi
			nx := sPhi * math.Cos(theta)
			ny := cPhi
			nz := sPhi * math.Sin(theta)
			pos := mwchAddV3(center, mwchV3(nx*rx, ny*ry, nz*rz))
			n := mwchNormalize(mwchV3(nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6)))
			sm.positions = append(sm.positions, pos)
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(tu), Y: float32(tv)})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, d, c, a, c, b)
		}
	}
}

func mwchScaleAll(scale float64, meshes ...*mwchSubmesh) {
	if math.Abs(scale-1.0) < 1e-9 {
		return
	}
	f := float32(scale)
	for _, sm := range meshes {
		for i := range sm.positions {
			sm.positions[i].X *= f
			sm.positions[i].Y *= f
			sm.positions[i].Z *= f
		}
	}
}

func mwchGroundAll(meshes ...*mwchSubmesh) {
	minY := math.Inf(1)
	for _, sm := range meshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, sm := range meshes {
		for i := range sm.positions {
			sm.positions[i].Y += dy
		}
	}
}

func mwchSRGB(r, g, b float64) [3]float64 {
	return [3]float64{
		mwchSRGBToLinear(r),
		mwchSRGBToLinear(g),
		mwchSRGBToLinear(b),
	}
}

func mwchSRGBToLinear(c float64) float64 {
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

func mwchVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1}
}

func mwchCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwchCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwchCleanZero(v[0]), mwchCleanZero(v[1]), mwchCleanZero(v[2])}
}

func mwchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwheelchair-*.tmp")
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
