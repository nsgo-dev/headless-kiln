package meshmi

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mminDefaultPreset = "naval"
	mminDefaultScale  = 1.0
	mminDefaultHorns  = 10
	mminDefaultArmed  = true
	mminDefaultChain  = true
	mminDefaultSeed   = int64(1)

	mminMinHorns = 6
	mminMaxHorns = 18
)

var MeshmineCommand = &clikit.Command{
	Name:    "meshmine",
	Summary: "Generate procedural tactical, naval, and sci-fi hazard mine prop GLBs (naval, antitank, claymore, bouncing, proximity, space)",
	Define:  mminDefine,
}

type mminOptions struct {
	Preset string
	Scale  float64
	Horns  int
	Armed  bool
	Chain  bool
	Finish string
	Seed   int64
}

type mminReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Horns     int        `json:"horns"`
	Armed     bool       `json:"armed"`
	Chain     bool       `json:"chain"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mminResult struct {
	clikit.Result
	mminReport
}

func mminDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		horns   int
		armed   bool
		chain   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mminDefaultPreset, "mine `style`: naval, antitank, claymore, bouncing, proximity, or space")
	fs.Float64Var(&scale, "scale", mminDefaultScale, "uniform `scale` factor (> 0)")
	fs.IntVar(&horns, "horns", mminDefaultHorns, "number of contact `horns` for naval and space mines (6..18)")
	fs.BoolVar(&armed, "armed", mminDefaultArmed, "include emissive armed sensor LED, dome, laser, or energy core bands")
	fs.BoolVar(&chain, "chain", mminDefaultChain, "include mooring chain and seabed anchor weight for naval mine")
	fs.StringVar(&finish, "finish", "", "surface `finish`: olive, rusted, naval, tactical, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mminDefaultSeed, "deterministic PRNG `seed` for subtle geometry variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mminValidPreset(preset) {
			return clikit.Usagef("-style must be naval, antitank, claymore, bouncing, proximity, or space, got %q", preset)
		}
		if !mminIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if horns < mminMinHorns || horns > mminMaxHorns {
			return clikit.Usagef("-horns must be in [%d, %d], got %d", mminMinHorns, mminMaxHorns, horns)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mminValidFinish(finish) {
			return clikit.Usagef("-finish must be olive, rusted, naval, tactical, or scifi, got %q", finish)
		}

		opts := mminOptions{
			Preset: preset,
			Scale:  scale,
			Horns:  horns,
			Armed:  armed,
			Chain:  chain,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mminWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mminResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmine"},
			mminReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, horns=%d, armed=%t, chain=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Horns, rep.Armed, rep.Chain, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mminValidPreset(p string) bool {
	switch p {
	case "naval", "antitank", "claymore", "bouncing", "proximity", "space":
		return true
	default:
		return false
	}
}

func mminValidFinish(f string) bool {
	switch f {
	case "olive", "rusted", "naval", "tactical", "scifi":
		return true
	default:
		return false
	}
}

func mminDefaultFinishForPreset(preset string) string {
	switch preset {
	case "naval":
		return "naval"
	case "antitank", "claymore":
		return "olive"
	case "bouncing":
		return "tactical"
	case "proximity", "space":
		return "scifi"
	default:
		return "naval"
	}
}

type mminPalette struct {
	casingHex     string
	metalHex      string
	hardwareHex   string
	hazardHex     string
	emissiveHex   string
	casingRough   float32
	casingMetal   float32
	metalRough    float32
	metalMetal    float32
	hardwareRough float32
	hardwareMetal float32
	hazardRough   float32
	hazardMetal   float32
	emissiveScale float32
}

func mminFinishPalette(finish, preset string) mminPalette {
	var pal mminPalette
	switch finish {
	case "olive":
		pal = mminPalette{
			casingHex:     "#4b563c",
			metalHex:      "#b3984d",
			hardwareHex:   "#2b302a",
			hazardHex:     "#d4a826",
			emissiveHex:   "#ff3020",
			casingRough:   0.68,
			casingMetal:   0.18,
			metalRough:    0.36,
			metalMetal:    0.84,
			hardwareRough: 0.72,
			hardwareMetal: 0.35,
			hazardRough:   0.52,
			hazardMetal:   0.10,
			emissiveScale: 2.2,
		}
	case "rusted":
		pal = mminPalette{
			casingHex:     "#5e3d2c",
			metalHex:      "#8e784c",
			hardwareHex:   "#3c312b",
			hazardHex:     "#a83c28",
			emissiveHex:   "#ff5a1f",
			casingRough:   0.86,
			casingMetal:   0.42,
			metalRough:    0.58,
			metalMetal:    0.72,
			hardwareRough: 0.84,
			hardwareMetal: 0.56,
			hazardRough:   0.76,
			hazardMetal:   0.14,
			emissiveScale: 2.0,
		}
	case "tactical":
		pal = mminPalette{
			casingHex:     "#2e3338",
			metalHex:      "#8c7a48",
			hardwareHex:   "#1c1f24",
			hazardHex:     "#d99b1e",
			emissiveHex:   "#ff2828",
			casingRough:   0.58,
			casingMetal:   0.32,
			metalRough:    0.38,
			metalMetal:    0.82,
			hardwareRough: 0.74,
			hardwareMetal: 0.25,
			hazardRough:   0.46,
			hazardMetal:   0.12,
			emissiveScale: 2.4,
		}
	case "scifi":
		pal = mminPalette{
			casingHex:     "#262d38",
			metalHex:      "#8ca0b5",
			hardwareHex:   "#171b22",
			hazardHex:     "#e85d24",
			emissiveHex:   "#ff3624",
			casingRough:   0.38,
			casingMetal:   0.64,
			metalRough:    0.26,
			metalMetal:    0.90,
			hardwareRough: 0.62,
			hardwareMetal: 0.42,
			hazardRough:   0.40,
			hazardMetal:   0.22,
			emissiveScale: 2.6,
		}
		if preset == "space" {
			pal.emissiveHex = "#24d8ff"
		}
	default: // naval
		pal = mminPalette{
			casingHex:     "#3a434d",
			metalHex:      "#a68e4f",
			hardwareHex:   "#262b31",
			hazardHex:     "#c4342b",
			emissiveHex:   "#ff4522",
			casingRough:   0.62,
			casingMetal:   0.54,
			metalRough:    0.42,
			metalMetal:    0.82,
			hardwareRough: 0.68,
			hardwareMetal: 0.76,
			hazardRough:   0.54,
			hazardMetal:   0.18,
			emissiveScale: 2.2,
		}
	}
	return pal
}

type mminNormalizedOpts struct {
	preset  string
	finish  string
	scale   float64
	horns   int
	armed   bool
	chain   bool
	seed    int64
	palette mminPalette
}

func mminNormalizeOptions(opts mminOptions) (mminNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mminDefaultPreset
	}
	if !mminValidPreset(preset) {
		return mminNormalizedOpts{}, fmt.Errorf("gen mesh mine: unsupported style %q", opts.Preset)
	}
	if !mminIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mminNormalizedOpts{}, fmt.Errorf("gen mesh mine: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Horns < mminMinHorns || opts.Horns > mminMaxHorns {
		return mminNormalizedOpts{}, fmt.Errorf("gen mesh mine: horns must be in [%d, %d], got %d", mminMinHorns, mminMaxHorns, opts.Horns)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mminDefaultFinishForPreset(preset)
	}
	if !mminValidFinish(finish) {
		return mminNormalizedOpts{}, fmt.Errorf("gen mesh mine: unsupported finish %q", opts.Finish)
	}

	return mminNormalizedOpts{
		preset:  preset,
		finish:  finish,
		scale:   opts.Scale,
		horns:   opts.Horns,
		armed:   opts.Armed,
		chain:   opts.Chain,
		seed:    opts.Seed,
		palette: mminFinishPalette(finish, preset),
	}, nil
}

type mminSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mminSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mminNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mminSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mminSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	nx, ny, nz := mminTriNormal(p0[0], p0[1], p0[2], p1[0], p1[1], p1[2], p2[0], p2[1], p2[2])
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

type mminBuckets struct {
	casing   *mminSubmesh
	metal    *mminSubmesh
	hardware *mminSubmesh
	hazard   *mminSubmesh
	emissive *mminSubmesh
}

func mminNewBuckets() *mminBuckets {
	return &mminBuckets{
		casing:   &mminSubmesh{},
		metal:    &mminSubmesh{},
		hardware: &mminSubmesh{},
		hazard:   &mminSubmesh{},
		emissive: &mminSubmesh{},
	}
}

func (b *mminBuckets) all() []*mminSubmesh {
	return []*mminSubmesh{b.casing, b.metal, b.hardware, b.hazard, b.emissive}
}

func mminGroundAndScale(b *mminBuckets, scale float64) {
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	s := float32(scale)
	shiftY := float32(minY)
	for _, sm := range b.all() {
		for i := range sm.positions {
			sm.positions[i].X = sm.positions[i].X * s
			sm.positions[i].Y = (sm.positions[i].Y - shiftY) * s
			sm.positions[i].Z = sm.positions[i].Z * s
		}
	}
}

func mminBuild(opts mminOptions) (*scenemodel.Built, mminReport, error) {
	cfg, err := mminNormalizeOptions(opts)
	if err != nil {
		return nil, mminReport{}, err
	}

	b := mminNewBuckets()
	rng := mminNewRNG(cfg.seed)

	switch cfg.preset {
	case "naval":
		mminBuildNaval(cfg, rng, b)
	case "antitank":
		mminBuildAntiTank(cfg, rng, b)
	case "claymore":
		mminBuildClaymore(cfg, rng, b)
	case "bouncing":
		mminBuildBouncing(cfg, rng, b)
	case "proximity":
		mminBuildProximity(cfg, rng, b)
	case "space":
		mminBuildSpace(cfg, rng, b)
	}

	mminGroundAndScale(b, cfg.scale)

	pal := cfg.palette
	casingRGB := mminMustHexLinear(pal.casingHex)
	metalRGB := mminMustHexLinear(pal.metalHex)
	hardwareRGB := mminMustHexLinear(pal.hardwareHex)
	hazardRGB := mminMustHexLinear(pal.hazardHex)
	emissiveRGB := mminMustHexLinear(pal.emissiveHex)

	specs := []struct {
		mesh *mminSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.casing,
			mat: scenemodel.Material{
				Name:      "mine_casing",
				BaseColor: math3d.Vec4{X: float32(casingRGB[0]), Y: float32(casingRGB[1]), Z: float32(casingRGB[2]), W: 1.0},
				Roughness: pal.casingRough,
				Metallic:  pal.casingMetal,
			},
		},
		{
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:      "mine_metal",
				BaseColor: math3d.Vec4{X: float32(metalRGB[0]), Y: float32(metalRGB[1]), Z: float32(metalRGB[2]), W: 1.0},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			mesh: b.hardware,
			mat: scenemodel.Material{
				Name:      "mine_hardware",
				BaseColor: math3d.Vec4{X: float32(hardwareRGB[0]), Y: float32(hardwareRGB[1]), Z: float32(hardwareRGB[2]), W: 1.0},
				Roughness: pal.hardwareRough,
				Metallic:  pal.hardwareMetal,
			},
		},
		{
			mesh: b.hazard,
			mat: scenemodel.Material{
				Name:        "mine_hazard",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(hazardRGB[0]), Y: float32(hazardRGB[1]), Z: float32(hazardRGB[2]), W: 1.0},
				Roughness:   pal.hazardRough,
				Metallic:    pal.hazardMetal,
			},
		},
		{
			mesh: b.emissive,
			mat: scenemodel.Material{
				Name:        "mine_emissive",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(emissiveRGB[0]), Y: float32(emissiveRGB[1]), Z: float32(emissiveRGB[2]), W: 1.0},
				Roughness:   0.18,
				Metallic:    0.10,
				Emissive: math3d.Vec3{
					X: float32(emissiveRGB[0]) * pal.emissiveScale,
					Y: float32(emissiveRGB[1]) * pal.emissiveScale,
					Z: float32(emissiveRGB[2]) * pal.emissiveScale,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mine")
	if err := root.AddChild(node); err != nil {
		return nil, mminReport{}, fmt.Errorf("gen mesh mine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mine",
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

	rep := mminReport{
		Preset:    cfg.preset,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		Horns:     cfg.horns,
		Armed:     cfg.armed,
		Chain:     cfg.chain,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mminCleanVec3(bMin),
		BoundsMax: mminCleanVec3(bMax),
	}
	return built, rep, nil
}

func mminWriteGLB(outPath string, opts mminOptions) (mminReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mminReport{}, errors.New("gen mesh mine: output path is required")
	}
	built, rep, err := mminBuild(opts)
	if err != nil {
		return mminReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mminReport{}, fmt.Errorf("gen mesh mine: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mminReport{}, fmt.Errorf("gen mesh mine: mkdir: %w", err)
	}
	if err := mminWriteFileAtomic(outPath, glbBytes); err != nil {
		return mminReport{}, fmt.Errorf("gen mesh mine: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mminBuildNaval builds a classic riveted spherical Hertz-horn naval sea mine
// with equatorial weld flange, contact horns, lifting lug, and optional mooring chain & seabed anchor.
func mminBuildNaval(cfg mminNormalizedOpts, rng *mminRNG, b *mminBuckets) {
	sphereR := 0.48
	cy := 0.56
	if cfg.chain {
		cy = 1.48
	}

	// Main riveted steel sphere casing.
	mminAddSphere(b.casing, 0, cy, 0, sphereR, 28, 18)

	// Equatorial weld flange and bolt/rivet rings.
	flangeR := sphereR + 0.042
	flangeH := 0.046
	mminAddCylinder(b.casing, 0, cy-flangeH*0.5, 0, flangeR, flangeR, flangeH, 28, true)

	rivetCount := 24
	for i := 0; i < rivetCount; i++ {
		ang := float64(i) / float64(rivetCount) * 2.0 * math.Pi
		rx := math.Cos(ang) * (sphereR + 0.024)
		rz := math.Sin(ang) * (sphereR + 0.024)
		mminAddCylinder(b.metal, rx, cy+flangeH*0.5, rz, 0.011, 0.008, 0.014, 8, true)
		mminAddCylinder(b.metal, rx, cy-flangeH*0.5-0.014, rz, 0.008, 0.011, 0.014, 8, true)
	}

	// Upper painted hazard band slightly proud of the sphere.
	bandY0 := cy + 0.15
	bandY1 := cy + 0.22
	r0 := math.Sqrt(math.Max(0.01, sphereR*sphereR-0.15*0.15)) + 0.006
	r1 := math.Sqrt(math.Max(0.01, sphereR*sphereR-0.22*0.22)) + 0.006
	mminAddCylinder(b.hazard, 0, bandY0, 0, r0, r1, bandY1-bandY0, 28, false)

	// Top inspection hatch & lifting shackle.
	mminAddCylinder(b.casing, 0, cy+sphereR-0.02, 0, 0.12, 0.105, 0.045, 16, true)
	mminAddCylinder(b.hazard, 0, cy+sphereR+0.024, 0, 0.095, 0.09, 0.01, 16, true)
	mminAddTorusXY(b.hardware, 0, cy+sphereR+0.068, 0, 0.042, 0.012, 16, 8)

	// Optional armed status beacon on the top hatch.
	if cfg.armed {
		mminAddCylinder(b.emissive, 0, cy+sphereR+0.032, 0, 0.032, 0.026, 0.024, 12, true)
	}

	// Distribute Hertz contact horns over the sphere using a Fibonacci lattice
	// avoiding the bottom mooring pole and the very top shackle.
	golden := math.Pi * (3.0 - math.Sqrt(5.0))
	yawOffset := rng.float64() * 2.0 * math.Pi
	for i := 0; i < cfg.horns; i++ {
		t := (float64(i) + 0.5) / float64(cfg.horns)
		// Map t to latitude y in [-0.55, 0.80] so horns stay clear of top lug and bottom chain.
		ny := 0.80 - t*1.35
		rad := math.Sqrt(math.Max(0.0, 1.0-ny*ny))
		theta := yawOffset + float64(i)*golden + (rng.float64()-0.5)*0.08
		nx := math.Cos(theta) * rad
		nz := math.Sin(theta) * rad
		nx, ny, nz = mminNormalize3(nx, ny, nz)

		// Base mounting boss on sphere surface.
		baseStart := sphereR - 0.03
		collarEnd := sphereR + 0.035
		mminAddOrientedFrustum(b.casing,
			nx*baseStart, cy+ny*baseStart, nz*baseStart,
			nx*collarEnd, cy+ny*collarEnd, nz*collarEnd,
			0.056, 0.042, 10, true)

		// Lead/brass Hertz horn shaft.
		shaftEnd := sphereR + 0.195 + (rng.float64()-0.5)*0.012
		mminAddOrientedFrustum(b.metal,
			nx*collarEnd, cy+ny*collarEnd, nz*collarEnd,
			nx*shaftEnd, cy+ny*shaftEnd, nz*shaftEnd,
			0.028, 0.017, 10, true)

		// Rounded tip cap.
		mminAddSphere(b.metal, nx*shaftEnd, cy+ny*shaftEnd, nz*shaftEnd, 0.019, 10, 6)

		if cfg.armed {
			ringA := sphereR + 0.036
			ringB := sphereR + 0.052
			mminAddOrientedFrustum(b.emissive,
				nx*ringA, cy+ny*ringA, nz*ringA,
				nx*ringB, cy+ny*ringB, nz*ringB,
				0.033, 0.031, 10, false)
		}
	}

	// Bottom mooring boss & clevis.
	mminAddCylinder(b.casing, 0, cy-sphereR-0.025, 0, 0.10, 0.12, 0.045, 16, true)
	mminAddTorusXY(b.hardware, 0, cy-sphereR-0.068, 0, 0.044, 0.013, 16, 8)

	if cfg.chain {
		// Interlocked steel chain links descending from the clevis to the seabed anchor.
		anchorTopY := 0.24
		chainTopY := cy - sphereR - 0.11
		linkPitch := 0.072
		linkCount := int(math.Floor((chainTopY - anchorTopY) / linkPitch))
		if linkCount < 3 {
			linkCount = 3
		}
		for i := 0; i < linkCount; i++ {
			ly := chainTopY - float64(i)*linkPitch
			swayX := math.Sin(float64(i)*0.7+rng.float64()*0.2) * 0.008
			swayZ := math.Cos(float64(i)*0.6+rng.float64()*0.2) * 0.008
			yaw := 0.0
			if i%2 == 1 {
				yaw = math.Pi * 0.5
			}
			mminAddChainLink(b.hardware, swayX, ly, swayZ, 0.036, 0.054, 0.012, yaw, 14, 8)
		}

		// Heavy cast-iron seabed anchor sinker block resting on y = 0.
		mminAddBox(b.hardware, 0, 0.03, 0, 0.52, 0.06, 0.52)
		mminAddTruncatedPyramid(b.hardware, 0, 0.06, 0, 0.46, 0.26, 0.16)
		// 4 corner anchor feet.
		for _, sx := range []float64{-0.22, 0.22} {
			for _, sz := range []float64{-0.22, 0.22} {
				mminAddBox(b.hardware, sx, 0.02, sz, 0.10, 0.04, 0.10)
			}
		}
		// Anchor mooring ring on top of sinker.
		mminAddTorusXY(b.hardware, 0, 0.245, 0, 0.046, 0.014, 16, 8)
	}
}

// mminBuildAntiTank builds a low ribbed circular anti-tank pressure landmine
// with raised central fuze plate, arming dial, hazard band, and hinged carry handle.
func mminBuildAntiTank(cfg mminNormalizedOpts, rng *mminRNG, b *mminBuckets) {
	outerR := 0.175

	// Lower beveled tub and main body.
	mminAddCylinder(b.casing, 0, 0.0, 0, outerR*0.92, outerR, 0.022, 32, true)
	mminAddCylinder(b.casing, 0, 0.022, 0, outerR, outerR, 0.044, 32, true)
	// Equatorial crimp lip.
	mminAddCylinder(b.casing, 0, 0.058, 0, outerR+0.008, outerR+0.008, 0.012, 32, true)
	// Sloped upper deck.
	mminAddCylinder(b.casing, 0, 0.066, 0, outerR, outerR*0.76, 0.024, 32, true)

	// 12 radial stiffening ribs on the upper casing deck.
	ribCount := 12
	ribYaw := rng.float64() * (2.0 * math.Pi / float64(ribCount))
	for i := 0; i < ribCount; i++ {
		ang := ribYaw + float64(i)/float64(ribCount)*2.0*math.Pi
		cx := math.Cos(ang)
		cz := math.Sin(ang)
		ax, ay, az := cx*0.095, 0.088, cz*0.095
		bx, by, bz := cx*(outerR-0.012), 0.072, cz*(outerR-0.012)
		mminAddOrientedFrustum(b.casing, ax, ay, az, bx, by, bz, 0.008, 0.006, 6, true)
	}

	// Painted hazard band around the upper rim shoulder.
	mminAddCylinder(b.hazard, 0, 0.036, 0, outerR+0.003, outerR+0.003, 0.016, 32, false)

	// Raised central pressure plate.
	mminAddCylinder(b.casing, 0, 0.088, 0, 0.088, 0.082, 0.022, 24, true)
	mminAddCylinder(b.hazard, 0, 0.104, 0, 0.084, 0.083, 0.007, 24, false)

	// Central metallic fuze well and slotted arming dial.
	mminAddCylinder(b.metal, 0, 0.110, 0, 0.036, 0.034, 0.014, 18, true)
	mminAddBox(b.metal, 0, 0.126, 0, 0.044, 0.008, 0.010)
	// Secondary side fuze plug.
	mminAddOrientedFrustum(b.metal, outerR-0.01, 0.044, 0, outerR+0.022, 0.044, 0, 0.015, 0.013, 10, true)

	// Hinged side carry handle on -Z side.
	handleZ := -outerR - 0.006
	for _, sx := range []float64{-0.045, 0.045} {
		mminAddBox(b.hardware, sx, 0.042, handleZ-0.008, 0.016, 0.022, 0.020)
		mminAddOrientedFrustum(b.hardware, sx, 0.042, handleZ-0.016, sx*1.12, 0.018, handleZ-0.056, 0.006, 0.006, 8, true)
	}
	mminAddOrientedFrustum(b.hardware, -0.0504, 0.018, handleZ-0.056, 0.0504, 0.018, handleZ-0.056, 0.007, 0.007, 8, true)

	// Optional armed LED and collar glow.
	if cfg.armed {
		mminAddCylinder(b.emissive, 0.052, 0.110, 0, 0.008, 0.007, 0.008, 10, true)
		mminAddCylinder(b.emissive, 0, 0.089, 0, 0.091, 0.091, 0.005, 24, false)
	}
}

// mminBuildClaymore builds a curved rectangular directional Claymore mine
// on splayed scissor legs with top peep sight and twin angled detonator wells.
func mminBuildClaymore(cfg mminNormalizedOpts, rng *mminRNG, b *mminBuckets) {
	bodyY := 0.135
	arcSpan := 0.215
	bodyH := 0.088
	bodyT := 0.036
	curveDepth := 0.024

	// Curved rectangular main casing (convex front facing +Z).
	mminAddCurvedSlab(b.casing, bodyY, arcSpan, bodyH, bodyT, curveDepth, 12)
	// Slightly protruding front hazard stripe across the convex face.
	mminAddCurvedSlab(b.hazard, bodyY+0.012, arcSpan*0.84, 0.016, 0.006, curveDepth*0.88, 10)
	// Top and bottom reinforced bevel ribs.
	mminAddCurvedSlab(b.hardware, bodyY+bodyH*0.5-0.0055, arcSpan*1.01, 0.012, bodyT+0.006, curveDepth, 12)
	mminAddCurvedSlab(b.hardware, bodyY-bodyH*0.5+0.0055, arcSpan*1.01, 0.012, bodyT+0.006, curveDepth, 12)

	// Top central peep sight (two raised sight ears with a viewing notch between them).
	topY := bodyY + bodyH*0.5
	mminAddBox(b.metal, 0, topY+0.006, curveDepth*0.5, 0.036, 0.012, 0.018)
	mminAddBox(b.metal, -0.012, topY+0.018, curveDepth*0.5, 0.008, 0.018, 0.014)
	mminAddBox(b.metal, 0.012, topY+0.018, curveDepth*0.5, 0.008, 0.018, 0.014)

	// Twin angled detonator wells flanking the peep sight.
	for _, sign := range []float64{-1.0, 1.0} {
		bx := sign * 0.058
		bz := curveDepth * 0.35
		tx := sign * 0.072
		ty := topY + 0.032
		mminAddOrientedFrustum(b.metal, bx, topY-0.004, bz, tx, ty, bz, 0.014, 0.012, 12, true)
		// Knurled screw cap on detonator well.
		mminAddOrientedFrustum(b.hardware, tx, ty, bz, tx+sign*0.004, ty+0.010, bz, 0.015, 0.013, 12, true)
	}

	// Two pairs of splayed folding scissor legs resting on y = 0.
	legAttachY := bodyY - bodyH*0.5
	jitter := (rng.float64() - 0.5) * 0.006
	for _, side := range []float64{-1.0, 1.0} {
		hx := side * 0.068
		hz := curveDepth * 0.25
		// Mounting hinge bracket.
		mminAddBox(b.hardware, hx, legAttachY-0.008, hz, 0.022, 0.018, 0.024)
		// Front splayed leg (+Z) and rear splayed leg (-Z).
		mminAddOrientedFrustum(b.hardware, hx, legAttachY-0.012, hz, hx+side*0.034, 0.0, hz+0.072+jitter, 0.0055, 0.0045, 8, true)
		mminAddOrientedFrustum(b.hardware, hx, legAttachY-0.012, hz, hx+side*0.034, 0.0, hz-0.072-jitter, 0.0055, 0.0045, 8, true)
		// Small ground foot pads.
		mminAddBox(b.hardware, hx+side*0.034, 0.004, hz+0.072+jitter, 0.016, 0.008, 0.016)
		mminAddBox(b.hardware, hx+side*0.034, 0.004, hz-0.072-jitter, 0.016, 0.008, 0.016)
	}

	// Optional armed laser emitter & status LEDs.
	if cfg.armed {
		frontZ := curveDepth + bodyT*0.5 + 0.004
		mminAddCylinder(b.emissive, 0, bodyY-0.014, frontZ, 0.008, 0.008, 0.008, 10, true)
		// Short directional trip-laser emitter stub on front face.
		mminAddOrientedFrustum(b.emissive, 0, bodyY-0.014, frontZ, 0, bodyY-0.014, frontZ+0.045, 0.003, 0.0015, 8, true)
		for _, sign := range []float64{-1.0, 1.0} {
			mminAddSphere(b.emissive, sign*0.038, topY+0.008, curveDepth*0.45, 0.005, 8, 6)
		}
	}
}

// mminBuildBouncing builds a cylindrical bounding antipersonnel mine
// with riveted steel body, central fuze neck, and 3-prong pressure tripod fuze.
func mminBuildBouncing(cfg mminNormalizedOpts, rng *mminRNG, b *mminBuckets) {
	bodyR := 0.056
	bodyH := 0.138

	// Base flange rim and main steel cylinder.
	mminAddCylinder(b.hardware, 0, 0.0, 0, bodyR+0.005, bodyR+0.005, 0.012, 24, true)
	mminAddCylinder(b.casing, 0, 0.012, 0, bodyR, bodyR, bodyH-0.024, 24, true)
	// Upper crimped shoulder and recessed top lid.
	mminAddCylinder(b.hardware, 0, bodyH-0.012, 0, bodyR+0.004, bodyR+0.002, 0.012, 24, true)
	mminAddCylinder(b.casing, 0, bodyH, 0, bodyR*0.86, bodyR*0.82, 0.008, 24, true)

	// Painted hazard band wrapping the upper barrel.
	mminAddCylinder(b.hazard, 0, bodyH-0.044, 0, bodyR+0.0025, bodyR+0.0025, 0.018, 24, false)

	// Offset filling plug on the top lid.
	mminAddCylinder(b.metal, 0.028, bodyH+0.006, 0.010, 0.009, 0.008, 0.010, 10, true)

	// Central threaded fuze neck.
	fuzeBaseY := bodyH + 0.008
	mminAddCylinder(b.metal, 0, fuzeBaseY, 0, 0.018, 0.016, 0.018, 14, true)
	mminAddCylinder(b.metal, 0, fuzeBaseY+0.018, 0, 0.012, 0.011, 0.028, 14, true)
	// Safety pull-pin ring on the fuze neck.
	mminAddTorusXY(b.hardware, -0.024, fuzeBaseY+0.026, 0, 0.014, 0.0028, 14, 6)

	// 3-prong pressure tripod fuze radiating at 120-degree intervals.
	headY := fuzeBaseY + 0.044
	mminAddCylinder(b.metal, 0, headY, 0, 0.014, 0.012, 0.012, 12, true)
	prongYaw := rng.float64() * (2.0 * math.Pi / 3.0)
	for i := 0; i < 3; i++ {
		ang := prongYaw + float64(i)*2.0*math.Pi/3.0
		dx := math.Cos(ang)
		dz := math.Sin(ang)
		tx := dx * 0.036
		ty := headY + 0.048
		tz := dz * 0.036
		mminAddOrientedFrustum(b.metal, dx*0.008, headY+0.006, dz*0.008, tx, ty, tz, 0.0038, 0.0024, 8, true)
		mminAddSphere(b.metal, tx, ty, tz, 0.0042, 8, 6)
	}
	// Central trigger needle.
	mminAddCylinder(b.metal, 0, headY+0.010, 0, 0.003, 0.002, 0.032, 8, true)

	// Optional armed collar glow and trigger indicator.
	if cfg.armed {
		mminAddCylinder(b.emissive, 0, fuzeBaseY+0.015, 0, 0.019, 0.019, 0.006, 16, false)
		mminAddSphere(b.emissive, 0, headY+0.042, 0, 0.0045, 8, 6)
	}
}

// mminBuildProximity builds a sci-fi beveled hexagonal floor/wall proximity mine
// with radial warning rings, corner clamps, and a central sensor dome.
func mminBuildProximity(cfg mminNormalizedOpts, rng *mminRNG, b *mminBuckets) {
	hexR := 0.18

	// Multi-tier chamfered hexagonal armor shell.
	mminAddCylinder(b.hardware, 0, 0.0, 0, hexR*0.95, hexR, 0.016, 6, true)
	mminAddCylinder(b.casing, 0, 0.016, 0, hexR, hexR*0.92, 0.030, 6, true)
	mminAddCylinder(b.casing, 0, 0.046, 0, hexR*0.92, hexR*0.64, 0.028, 6, true)

	// 6 corner magnetic clamp lugs gripping the ground plane.
	clampYaw := rng.float64() * 0.02
	for i := 0; i < 6; i++ {
		ang := clampYaw + float64(i)*math.Pi/3.0
		cx := math.Cos(ang) * (hexR - 0.005)
		cz := math.Sin(ang) * (hexR - 0.005)
		mminAddOrientedFrustum(b.hardware,
			math.Cos(ang)*(hexR*0.76), 0.042, math.Sin(ang)*(hexR*0.76),
			cx*1.06, 0.006, cz*1.06,
			0.020, 0.018, 6, true)

		// Recessed hazard chevron strips along the 6 upper faces.
		midAng := ang + math.Pi/6.0
		hx0 := math.Cos(midAng) * (hexR * 0.62)
		hz0 := math.Sin(midAng) * (hexR * 0.62)
		hx1 := math.Cos(midAng) * (hexR * 0.84)
		hz1 := math.Sin(midAng) * (hexR * 0.84)
		mminAddOrientedFrustum(b.hazard, hx0, 0.068, hz0, hx1, 0.047, hz1, 0.018, 0.014, 6, true)

		if cfg.armed {
			mminAddOrientedFrustum(b.emissive,
				math.Cos(ang)*(hexR*0.50), 0.075, math.Sin(ang)*(hexR*0.50),
				math.Cos(ang)*(hexR*0.68), 0.062, math.Sin(ang)*(hexR*0.68),
				0.005, 0.004, 6, true)
		}
	}

	// Machined metallic sensor bezel & 6 hex retaining bolts.
	mminAddCylinder(b.metal, 0, 0.072, 0, 0.086, 0.078, 0.016, 18, true)
	mminAddCylinder(b.hazard, 0, 0.070, 0, 0.098, 0.092, 0.006, 18, false)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		mminAddCylinder(b.metal, math.Cos(ang)*0.076, 0.086, math.Sin(ang)*0.076, 0.007, 0.006, 0.007, 6, true)
	}

	// Central sensor dome (emissive when armed, dark hardware when disarmed).
	if cfg.armed {
		mminAddDome(b.emissive, 0, 0.086, 0, 0.056, 0.044, 0.056, 20, 10)
		// Thin floating holo-warning ring just above the sensor dome.
		mminAddTorusXZ(b.emissive, 0, 0.145, 0, 0.072, 0.0045, 24, 6)
	} else {
		mminAddDome(b.hardware, 0, 0.086, 0, 0.056, 0.044, 0.056, 20, 10)
	}
}

// mminBuildSpace builds a zero-G orbital spiked energy sea-mine
// with armored core, equatorial thruster pods, contact/energy horns, and pulsing core bands.
func mminBuildSpace(cfg mminNormalizedOpts, rng *mminRNG, b *mminBuckets) {
	coreR := 0.40
	cy := 0.56

	// Armored faceted core sphere.
	mminAddSphere(b.casing, 0, cy, 0, coreR, 20, 14)

	// Orthogonal protective cage bands around the armored core.
	mminAddTorusXZ(b.hardware, 0, cy, 0, coreR+0.022, 0.020, 24, 8)
	mminAddTorusXY(b.hardware, 0, cy, 0, coreR+0.022, 0.018, 24, 8)

	// Polar containment caps.
	mminAddCylinder(b.metal, 0, cy+coreR-0.02, 0, 0.14, 0.10, 0.055, 8, true)
	mminAddCylinder(b.metal, 0, cy-coreR-0.035, 0, 0.10, 0.14, 0.055, 8, true)

	// 4 equatorial attitude-control micro-thruster pods.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx, dz := math.Cos(ang), math.Sin(ang)
		// Armored thruster housing.
		mminAddOrientedFrustum(b.hardware,
			dx*(coreR-0.02), cy, dz*(coreR-0.02),
			dx*(coreR+0.11), cy, dz*(coreR+0.11),
			0.078, 0.064, 8, true)
		// Warning stripe band on thruster cowling.
		mminAddOrientedFrustum(b.hazard,
			dx*(coreR+0.04), cy, dz*(coreR+0.04),
			dx*(coreR+0.08), cy, dz*(coreR+0.08),
			0.074, 0.070, 8, false)
		// Flared metallic thruster bell nozzle.
		mminAddOrientedFrustum(b.metal,
			dx*(coreR+0.105), cy, dz*(coreR+0.105),
			dx*(coreR+0.165), cy, dz*(coreR+0.165),
			0.036, 0.054, 12, true)
		if cfg.armed {
			mminAddSphere(b.emissive, dx*(coreR+0.135), cy, dz*(coreR+0.135), 0.024, 10, 6)
		}
	}

	// Pulsing core energy bands when armed (or recessed dark conduit when disarmed).
	bandTarget := b.hardware
	if cfg.armed {
		bandTarget = b.emissive
	}
	for _, yOff := range []float64{-0.16, 0.16} {
		rBand := math.Sqrt(math.Max(0.01, coreR*coreR-yOff*yOff)) + 0.010
		mminAddTorusXZ(bandTarget, 0, cy+yOff, 0, rBand, 0.014, 24, 6)
	}

	// Spiked energy/contact horns distributed across upper and lower hemispheres.
	golden := math.Pi * (3.0 - math.Sqrt(5.0))
	yawOffset := rng.float64() * 2.0 * math.Pi
	for i := 0; i < cfg.horns; i++ {
		t := (float64(i) + 0.5) / float64(cfg.horns)
		ny := 0.86 - t*1.72
		// Nudge away from exact equator (y=0) so spikes stay clear of the 4 thruster pods.
		if math.Abs(ny) < 0.22 {
			if ny >= 0 {
				ny = 0.24
			} else {
				ny = -0.24
			}
		}
		rad := math.Sqrt(math.Max(0.0, 1.0-ny*ny))
		theta := yawOffset + float64(i)*golden
		nx, nz := math.Cos(theta)*rad, math.Sin(theta)*rad
		nx, ny, nz = mminNormalize3(nx, ny, nz)

		baseStart := coreR - 0.02
		collarEnd := coreR + 0.045
		mminAddOrientedFrustum(b.casing,
			nx*baseStart, cy+ny*baseStart, nz*baseStart,
			nx*collarEnd, cy+ny*collarEnd, nz*collarEnd,
			0.052, 0.036, 6, true)

		tipEnd := coreR + 0.22
		mminAddOrientedFrustum(b.metal,
			nx*collarEnd, cy+ny*collarEnd, nz*collarEnd,
			nx*tipEnd, cy+ny*tipEnd, nz*tipEnd,
			0.024, 0.010, 8, true)

		if cfg.armed {
			mminAddSphere(b.emissive, nx*(tipEnd+0.012), cy+ny*(tipEnd+0.012), nz*(tipEnd+0.012), 0.016, 10, 6)
		} else {
			mminAddSphere(b.metal, nx*tipEnd, cy+ny*tipEnd, nz*tipEnd, 0.014, 8, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural geometry primitives
// -----------------------------------------------------------------------------

func mminAddBox(m *mminSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addFlatQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, sx, sy)
	// -Z back
	m.addFlatQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, sx, sy)
	// +X right
	m.addFlatQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, sz, sy)
	// -X left
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, sz, sy)
	// +Y top
	m.addFlatQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, sx, sz)
	// -Y bottom
	m.addFlatQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, sx, sz)
}

func mminAddTruncatedPyramid(m *mminSubmesh, cx, y0, cz, bottomW, topW, h float64) {
	hb := bottomW * 0.5
	ht := topW * 0.5
	y1 := y0 + h

	b0 := [3]float64{cx - hb, y0, cz + hb}
	b1 := [3]float64{cx + hb, y0, cz + hb}
	b2 := [3]float64{cx + hb, y0, cz - hb}
	b3 := [3]float64{cx - hb, y0, cz - hb}

	t0 := [3]float64{cx - ht, y1, cz + ht}
	t1 := [3]float64{cx + ht, y1, cz + ht}
	t2 := [3]float64{cx + ht, y1, cz - ht}
	t3 := [3]float64{cx - ht, y1, cz - ht}

	m.addFlatQuad(b0, b1, t1, t0, bottomW, h)
	m.addFlatQuad(b1, b2, t2, t1, bottomW, h)
	m.addFlatQuad(b2, b3, t3, t2, bottomW, h)
	m.addFlatQuad(b3, b0, t0, t3, bottomW, h)
	m.addFlatQuad(t0, t1, t2, t3, topW, topW)
	m.addFlatQuad(b3, b2, b1, b0, bottomW, bottomW)
}

func mminAddCylinder(m *mminSubmesh, cx, y0, cz, rBottom, rTop, h float64, segs int, capped bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	slope := (rBottom - rTop) / h
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i0 := m.addVertex(cx+c0*rBottom, y0, cz+s0*rBottom, c0, slope, s0, t0, 0)
		i1 := m.addVertex(cx+c1*rBottom, y0, cz+s1*rBottom, c1, slope, s1, t1, 0)
		i2 := m.addVertex(cx+c1*rTop, y1, cz+s1*rTop, c1, slope, s1, t1, 1)
		i3 := m.addVertex(cx+c0*rTop, y1, cz+s0*rTop, c0, slope, s0, t0, 1)
		m.addTri(i0, i3, i2)
		m.addTri(i0, i2, i1)
	}
	if !capped {
		return
	}
	if rTop > 1e-6 {
		topCenter := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2.0 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.addVertex(cx+c0*rTop, y1, cz+s0*rTop, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVertex(cx+c1*rTop, y1, cz+s1*rTop, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(topCenter, v1, v0)
		}
	}
	if rBottom > 1e-6 {
		botCenter := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2.0 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.addVertex(cx+c0*rBottom, y0, cz+s0*rBottom, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVertex(cx+c1*rBottom, y0, cz+s1*rBottom, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(botCenter, v0, v1)
		}
	}
}

func mminAddSphere(m *mminSubmesh, cx, cy, cz, r float64, segs, rings int) {
	if segs < 4 || rings < 3 || r <= 0 {
		return
	}
	for ri := 0; ri < rings; ri++ {
		v0f := float64(ri) / float64(rings)
		v1f := float64(ri+1) / float64(rings)
		phi0 := -math.Pi*0.5 + v0f*math.Pi
		phi1 := -math.Pi*0.5 + v1f*math.Pi
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for si := 0; si < segs; si++ {
			u0f := float64(si) / float64(segs)
			u1f := float64(si+1) / float64(segs)
			a0 := u0f * 2.0 * math.Pi
			a1 := u1f * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			n00x, n00y, n00z := c0*cp0, sp0, s0*cp0
			n10x, n10y, n10z := c1*cp0, sp0, s1*cp0
			n11x, n11y, n11z := c1*cp1, sp1, s1*cp1
			n01x, n01y, n01z := c0*cp1, sp1, s0*cp1

			i0 := m.addVertex(cx+n00x*r, cy+n00y*r, cz+n00z*r, n00x, n00y, n00z, u0f, v0f)
			i1 := m.addVertex(cx+n10x*r, cy+n10y*r, cz+n10z*r, n10x, n10y, n10z, u1f, v0f)
			i2 := m.addVertex(cx+n11x*r, cy+n11y*r, cz+n11z*r, n11x, n11y, n11z, u1f, v1f)
			i3 := m.addVertex(cx+n01x*r, cy+n01y*r, cz+n01z*r, n01x, n01y, n01z, u0f, v1f)

			if ri > 0 {
				m.addTri(i0, i2, i1)
			}
			if ri < rings-1 {
				m.addTri(i0, i3, i2)
			}
		}
	}
}

func mminAddDome(m *mminSubmesh, cx, y0, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := float64(r) / float64(rings) * (math.Pi * 0.5)
		phi1 := float64(r+1) / float64(rings) * (math.Pi * 0.5)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			a0 := t0 * 2.0 * math.Pi
			a1 := t1 * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			v0 := m.addVertex(cx+c0*cp0*rx, y0+sp0*ry, cz+s0*cp0*rz, c0*cp0/rx, sp0/ry, s0*cp0/rz, t0, float64(r)/float64(rings))
			v1 := m.addVertex(cx+c1*cp0*rx, y0+sp0*ry, cz+s1*cp0*rz, c1*cp0/rx, sp0/ry, s1*cp0/rz, t1, float64(r)/float64(rings))
			v2 := m.addVertex(cx+c1*cp1*rx, y0+sp1*ry, cz+s1*cp1*rz, c1*cp1/rx, sp1/ry, s1*cp1/rz, t1, float64(r+1)/float64(rings))
			v3 := m.addVertex(cx+c0*cp1*rx, y0+sp1*ry, cz+s0*cp1*rz, c0*cp1/rx, sp1/ry, s0*cp1/rz, t0, float64(r+1)/float64(rings))
			m.addTri(v0, v3, v2)
			if r < rings-1 {
				m.addTri(v0, v2, v1)
			}
		}
	}
}

func mminAddOrientedFrustum(m *mminSubmesh, ax, ay, az, bx, by, bz, rA, rB float64, segs int, capped bool) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	rx, ry, rz := mminCross3(upX, upY, upZ, ux, uy, uz)
	rx, ry, rz = mminNormalize3(rx, ry, rz)
	fx, fy, fz := mminCross3(ux, uy, uz, rx, ry, rz)

	slope := (rA - rB) / length
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0x, d0y, d0z := rx*c0+fx*s0, ry*c0+fy*s0, rz*c0+fz*s0
		d1x, d1y, d1z := rx*c1+fx*s1, ry*c1+fy*s1, rz*c1+fz*s1

		n0x, n0y, n0z := mminNormalize3(d0x+ux*slope, d0y+uy*slope, d0z+uz*slope)
		n1x, n1y, n1z := mminNormalize3(d1x+ux*slope, d1y+uy*slope, d1z+uz*slope)

		i0 := m.addVertex(ax+d0x*rA, ay+d0y*rA, az+d0z*rA, n0x, n0y, n0z, t0, 0)
		i1 := m.addVertex(ax+d1x*rA, ay+d1y*rA, az+d1z*rA, n1x, n1y, n1z, t1, 0)
		i2 := m.addVertex(bx+d1x*rB, by+d1y*rB, bz+d1z*rB, n1x, n1y, n1z, t1, 1)
		i3 := m.addVertex(bx+d0x*rB, by+d0y*rB, bz+d0z*rB, n0x, n0y, n0z, t0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	if !capped {
		return
	}
	if rB > 1e-6 {
		capB := m.addVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2.0 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			d0x, d0y, d0z := rx*c0+fx*s0, ry*c0+fy*s0, rz*c0+fz*s0
			d1x, d1y, d1z := rx*c1+fx*s1, ry*c1+fy*s1, rz*c1+fz*s1
			v0 := m.addVertex(bx+d0x*rB, by+d0y*rB, bz+d0z*rB, ux, uy, uz, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVertex(bx+d1x*rB, by+d1y*rB, bz+d1z*rB, ux, uy, uz, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(capB, v0, v1)
		}
	}
	if rA > 1e-6 {
		capA := m.addVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2.0 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			d0x, d0y, d0z := rx*c0+fx*s0, ry*c0+fy*s0, rz*c0+fz*s0
			d1x, d1y, d1z := rx*c1+fx*s1, ry*c1+fy*s1, rz*c1+fz*s1
			v0 := m.addVertex(ax+d0x*rA, ay+d0y*rA, az+d0z*rA, -ux, -uy, -uz, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVertex(ax+d1x*rA, ay+d1y*rA, az+d1z*rA, -ux, -uy, -uz, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(capA, v1, v0)
		}
	}
}

func mminAddTorusXY(m *mminSubmesh, cx, cy, cz, majorR, tubeR float64, segs, tubeSegs int) {
	if segs < 6 || tubeSegs < 4 {
		return
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0, a1 := u0*2.0*math.Pi, u1*2.0*math.Pi
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < tubeSegs; j++ {
			v0f := float64(j) / float64(tubeSegs)
			v1f := float64(j+1) / float64(tubeSegs)
			b0, b1 := v0f*2.0*math.Pi, v1f*2.0*math.Pi
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			pt := func(ca, sa, cb, sb float64) (float64, float64, float64, float64, float64, float64) {
				rad := majorR + cb*tubeR
				return cx + ca*rad, cy + sa*rad, cz + sb*tubeR, ca * cb, sa * cb, sb
			}

			px0, py0, pz0, nx0, ny0, nz0 := pt(ca0, sa0, cb0, sb0)
			px1, py1, pz1, nx1, ny1, nz1 := pt(ca1, sa1, cb0, sb0)
			px2, py2, pz2, nx2, ny2, nz2 := pt(ca1, sa1, cb1, sb1)
			px3, py3, pz3, nx3, ny3, nz3 := pt(ca0, sa0, cb1, sb1)

			i0 := m.addVertex(px0, py0, pz0, nx0, ny0, nz0, u0, v0f)
			i1 := m.addVertex(px1, py1, pz1, nx1, ny1, nz1, u1, v0f)
			i2 := m.addVertex(px2, py2, pz2, nx2, ny2, nz2, u1, v1f)
			i3 := m.addVertex(px3, py3, pz3, nx3, ny3, nz3, u0, v1f)
			m.addTri(i0, i1, i2)
			m.addTri(i0, i2, i3)
		}
	}
}

func mminAddTorusXZ(m *mminSubmesh, cx, cy, cz, majorR, tubeR float64, segs, tubeSegs int) {
	if segs < 6 || tubeSegs < 4 {
		return
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0, a1 := u0*2.0*math.Pi, u1*2.0*math.Pi
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < tubeSegs; j++ {
			v0f := float64(j) / float64(tubeSegs)
			v1f := float64(j+1) / float64(tubeSegs)
			b0, b1 := v0f*2.0*math.Pi, v1f*2.0*math.Pi
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			pt := func(ca, sa, cb, sb float64) (float64, float64, float64, float64, float64, float64) {
				rad := majorR + cb*tubeR
				return cx + ca*rad, cy + sb*tubeR, cz + sa*rad, ca * cb, sb, sa * cb
			}

			px0, py0, pz0, nx0, ny0, nz0 := pt(ca0, sa0, cb0, sb0)
			px1, py1, pz1, nx1, ny1, nz1 := pt(ca1, sa1, cb0, sb0)
			px2, py2, pz2, nx2, ny2, nz2 := pt(ca1, sa1, cb1, sb1)
			px3, py3, pz3, nx3, ny3, nz3 := pt(ca0, sa0, cb1, sb1)

			i0 := m.addVertex(px0, py0, pz0, nx0, ny0, nz0, u0, v0f)
			i1 := m.addVertex(px1, py1, pz1, nx1, ny1, nz1, u1, v0f)
			i2 := m.addVertex(px2, py2, pz2, nx2, ny2, nz2, u1, v1f)
			i3 := m.addVertex(px3, py3, pz3, nx3, ny3, nz3, u0, v1f)
			m.addTri(i0, i3, i2)
			m.addTri(i0, i2, i1)
		}
	}
}

// mminAddChainLink builds an elongated vertical oval chain link rotated by yaw around Y.
func mminAddChainLink(m *mminSubmesh, cx, cy, cz, rx, ry, tubeR, yaw float64, segs, tubeSegs int) {
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0, a1 := u0*2.0*math.Pi, u1*2.0*math.Pi

		for j := 0; j < tubeSegs; j++ {
			v0f := float64(j) / float64(tubeSegs)
			v1f := float64(j+1) / float64(tubeSegs)
			b0, b1 := v0f*2.0*math.Pi, v1f*2.0*math.Pi

			pt := func(a, b float64) (float64, float64, float64, float64, float64, float64) {
				ca, sa := math.Cos(a), math.Sin(a)
				cb, sb := math.Cos(b), math.Sin(b)
				// Outward normal of the ellipse in the local XY plane.
				ex, ey, _ := mminNormalize3(ca/rx, sa/ry, 0)
				lx := ca*rx + ex*cb*tubeR
				ly := sa*ry + ey*cb*tubeR
				lz := sb * tubeR
				lnx, lny, lnz := ex*cb, ey*cb, sb
				// Rotate around Y by yaw.
				wx := cx + lx*cyaw + lz*syaw
				wy := cy + ly
				wz := cz - lx*syaw + lz*cyaw
				wnx := lnx*cyaw + lnz*syaw
				wny := lny
				wnz := -lnx*syaw + lnz*cyaw
				return wx, wy, wz, wnx, wny, wnz
			}

			px0, py0, pz0, nx0, ny0, nz0 := pt(a0, b0)
			px1, py1, pz1, nx1, ny1, nz1 := pt(a1, b0)
			px2, py2, pz2, nx2, ny2, nz2 := pt(a1, b1)
			px3, py3, pz3, nx3, ny3, nz3 := pt(a0, b1)

			i0 := m.addVertex(px0, py0, pz0, nx0, ny0, nz0, u0, v0f)
			i1 := m.addVertex(px1, py1, pz1, nx1, ny1, nz1, u1, v0f)
			i2 := m.addVertex(px2, py2, pz2, nx2, ny2, nz2, u1, v1f)
			i3 := m.addVertex(px3, py3, pz3, nx3, ny3, nz3, u0, v1f)
			m.addTri(i0, i1, i2)
			m.addTri(i0, i2, i3)
		}
	}
}

// mminAddCurvedSlab builds a horizontally curved rectangular slab (convex front facing +Z).
func mminAddCurvedSlab(m *mminSubmesh, cy, width, height, thickness, curveDepth float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	y0 := cy - height*0.5
	y1 := cy + height*0.5
	ht := thickness * 0.5

	zCenter := func(t float64) float64 {
		// Parabolic convex bow: peak at t=0.5 (x=0), zero at edges (t=0,1).
		u := 2.0*t - 1.0
		return curveDepth * (1.0 - u*u)
	}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		x0 := (t0 - 0.5) * width
		x1 := (t1 - 0.5) * width
		zc0 := zCenter(t0)
		zc1 := zCenter(t1)

		f00 := [3]float64{x0, y0, zc0 + ht}
		f10 := [3]float64{x1, y0, zc1 + ht}
		f11 := [3]float64{x1, y1, zc1 + ht}
		f01 := [3]float64{x0, y1, zc0 + ht}

		b00 := [3]float64{x0, y0, zc0 - ht}
		b10 := [3]float64{x1, y0, zc1 - ht}
		b11 := [3]float64{x1, y1, zc1 - ht}
		b01 := [3]float64{x0, y1, zc0 - ht}

		segW := width / float64(segs)
		// Front (+Z), back (-Z), top (+Y), bottom (-Y).
		m.addFlatQuad(f00, f10, f11, f01, segW, height)
		m.addFlatQuad(b10, b00, b01, b11, segW, height)
		m.addFlatQuad(f01, f11, b11, b01, segW, thickness)
		m.addFlatQuad(b00, b10, f10, f00, segW, thickness)

		if i == 0 {
			m.addFlatQuad(b00, f00, f01, b01, thickness, height)
		}
		if i == segs-1 {
			m.addFlatQuad(f10, b10, b11, f11, thickness, height)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func mminCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mminTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	nx, ny, nz := mminCross3(bx-ax, by-ay, bz-az, cx-ax, cy-ay, cz-az)
	return mminNormalize3(nx, ny, nz)
}

func mminNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mminRNG struct {
	state uint64
}

func mminNewRNG(seed int64) *mminRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mminRNG{state: s}
}

func (r *mminRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mminRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mminCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mminCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mminCleanZero(v[0]), mminCleanZero(v[1]), mminCleanZero(v[2])}
}

func mminIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mminMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mminSRGBToLinear(float64(r) / 255.0),
		mminSRGBToLinear(float64(g) / 255.0),
		mminSRGBToLinear(float64(b) / 255.0),
	}
}

func mminSRGBToLinear(c float64) float64 {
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

func mminWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmine-*.tmp")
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
