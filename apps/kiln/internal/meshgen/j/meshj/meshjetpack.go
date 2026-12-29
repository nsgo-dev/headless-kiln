package meshj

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

var MeshjetpackCommand = &clikit.Command{
	Name:    "meshjetpack",
	Summary: "Generate procedural jetpack, rocket-belt, flight-pack, and hangar rack GLBs (scifi, retro, bounty, winged, steampunk, rack)",
	Define:  mjtpDefine,
}

const (
	mjtpDefaultPreset = "scifi"
	mjtpDefaultScale  = 1.0
	mjtpDefaultWings  = false
	mjtpDefaultGlow   = true
	mjtpDefaultSeed   = int64(1)
	mjtpSegsMain      = 20
	mjtpSegsDetail    = 14
	mjtpSegsTube      = 10
)

type mjtpOptions struct {
	preset string
	finish string
	scale  float64
	wings  bool
	glow   bool
	seed   int64
}

type mjtpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Wings     bool       `json:"wings"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mjtpResult struct {
	clikit.Result
	mjtpReport
}

func mjtpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		wings   bool
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mjtpDefaultPreset, "jetpack `style`: scifi, retro, bounty, winged, steampunk, or rack")
	fs.Float64Var(&scale, "scale", mjtpDefaultScale, "uniform `scale` factor (> 0)")
	fs.BoolVar(&wings, "wings", mjtpDefaultWings, "include deployable stabilizer wings")
	fs.BoolVar(&glow, "lit", mjtpDefaultGlow, "include emissive thruster core and status strips")
	fs.StringVar(&finish, "finish", "", "surface `finish`: chrome, tactical, bounty, brass, or arctic (empty uses style default)")
	fs.Int64Var(&seed, "seed", mjtpDefaultSeed, "deterministic PRNG `seed` for surface detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh jetpack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh jetpack needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "scifi", "retro", "bounty", "winged", "steampunk", "rack":
		default:
			return clikit.Usagef("-style must be scifi, retro, bounty, winged, steampunk, or rack, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mjtpDefaultFinishForPreset(preset)
		} else {
			switch finish {
			case "chrome", "tactical", "bounty", "brass", "arctic":
			default:
				return clikit.Usagef("-finish must be chrome, tactical, bounty, brass, or arctic, got %q", finish)
			}
		}

		opts := mjtpOptions{
			preset: preset,
			finish: finish,
			scale:  scale,
			wings:  wings,
			glow:   glow,
			seed:   seed,
		}

		rep, err := mjtpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mjtpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshjetpack"},
			mjtpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, wings=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Wings, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mjtpDefaultFinishForPreset(preset string) string {
	switch preset {
	case "retro":
		return "chrome"
	case "bounty":
		return "bounty"
	case "winged":
		return "arctic"
	case "steampunk":
		return "brass"
	default:
		return "tactical"
	}
}

type mjtpPalette struct {
	hullColor     [3]float64
	hullRough     float32
	hullMetal     float32
	thrusterColor [3]float64
	thrusterRough float32
	thrusterMetal float32
	harnessColor  [3]float64
	harnessRough  float32
	harnessMetal  float32
	accentColor   [3]float64
	accentRough   float32
	accentMetal   float32
	glowColor     [3]float64
	glowEmissive  float64
	rackColor     [3]float64
	rackRough     float32
	rackMetal     float32
}

func mjtpPaletteForFinish(finish string) mjtpPalette {
	p := mjtpPalette{
		thrusterColor: mjtpHex(0x23, 0x26, 0x2c),
		thrusterRough: 0.44,
		thrusterMetal: 0.86,
		harnessColor:  mjtpHex(0x1f, 0x22, 0x27),
		harnessRough:  0.82,
		harnessMetal:  0.08,
		rackColor:     mjtpHex(0x3a, 0x42, 0x4c),
		rackRough:     0.52,
		rackMetal:     0.74,
	}

	switch finish {
	case "chrome":
		p.hullColor = mjtpHex(0xd6, 0xdc, 0xe4)
		p.hullRough = 0.14
		p.hullMetal = 0.96
		p.accentColor = mjtpHex(0xc8, 0x24, 0x24)
		p.accentRough = 0.28
		p.accentMetal = 0.22
		p.glowColor = mjtpHex(0xff, 0x7b, 0x24)
		p.glowEmissive = 2.6
	case "bounty":
		p.hullColor = mjtpHex(0x4b, 0x5d, 0x52)
		p.hullRough = 0.56
		p.hullMetal = 0.62
		p.harnessColor = mjtpHex(0x38, 0x2b, 0x22)
		p.accentColor = mjtpHex(0xd4, 0x9b, 0x2a)
		p.accentRough = 0.48
		p.accentMetal = 0.28
		p.glowColor = mjtpHex(0xff, 0x5a, 0x1f)
		p.glowEmissive = 2.4
	case "brass":
		p.hullColor = mjtpHex(0xb8, 0x7a, 0x3d)
		p.hullRough = 0.34
		p.hullMetal = 0.88
		p.thrusterColor = mjtpHex(0x3a, 0x2d, 0x24)
		p.thrusterRough = 0.48
		p.thrusterMetal = 0.82
		p.harnessColor = mjtpHex(0x46, 0x2b, 0x1a)
		p.harnessRough = 0.78
		p.harnessMetal = 0.05
		p.accentColor = mjtpHex(0xcf, 0xa3, 0x4e)
		p.accentRough = 0.26
		p.accentMetal = 0.90
		p.glowColor = mjtpHex(0xff, 0x8c, 0x28)
		p.glowEmissive = 2.2
	case "arctic":
		p.hullColor = mjtpHex(0xdc, 0xe4, 0xec)
		p.hullRough = 0.30
		p.hullMetal = 0.42
		p.accentColor = mjtpHex(0xe8, 0x5d, 0x1e)
		p.accentRough = 0.34
		p.accentMetal = 0.18
		p.glowColor = mjtpHex(0x28, 0xd8, 0xff)
		p.glowEmissive = 2.6
	default: // tactical
		p.hullColor = mjtpHex(0x4a, 0x55, 0x64)
		p.hullRough = 0.36
		p.hullMetal = 0.78
		p.accentColor = mjtpHex(0xe6, 0xa8, 0x1e)
		p.accentRough = 0.38
		p.accentMetal = 0.24
		p.glowColor = mjtpHex(0x2a, 0xb8, 0xff)
		p.glowEmissive = 2.5
	}
	return p
}

type mjtpMeshSet struct {
	hull     *mjtpSubmesh
	thruster *mjtpSubmesh
	harness  *mjtpSubmesh
	accent   *mjtpSubmesh
	glow     *mjtpSubmesh
	rack     *mjtpSubmesh
}

func mjtpNewMeshSet() *mjtpMeshSet {
	return &mjtpMeshSet{
		hull:     &mjtpSubmesh{},
		thruster: &mjtpSubmesh{},
		harness:  &mjtpSubmesh{},
		accent:   &mjtpSubmesh{},
		glow:     &mjtpSubmesh{},
		rack:     &mjtpSubmesh{},
	}
}

func (ms *mjtpMeshSet) all() []*mjtpSubmesh {
	return []*mjtpSubmesh{ms.hull, ms.thruster, ms.harness, ms.accent, ms.glow, ms.rack}
}

func mjtpBuild(opts mjtpOptions) (*scenemodel.Built, mjtpReport, error) {
	if math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) || opts.scale <= 0 {
		return nil, mjtpReport{}, fmt.Errorf("gen mesh jetpack: scale must be finite and > 0, got %v", opts.scale)
	}
	ms := mjtpNewMeshSet()
	rng := mjtpNewRNG(opts.seed)

	switch opts.preset {
	case "scifi":
		mjtpBuildSciFi(ms, rng, opts.glow, 0)
		if opts.wings {
			mjtpAddDeployableWings(ms, opts.glow, 0.34, 0.04, 0.24, 0.42)
		}
	case "retro":
		mjtpBuildRetro(ms, rng, opts.glow)
		if opts.wings {
			mjtpAddDeployableWings(ms, opts.glow, 0.34, 0.06, 0.26, 0.38)
		}
	case "bounty":
		mjtpBuildBounty(ms, rng, opts.glow)
		if opts.wings {
			mjtpAddDeployableWings(ms, opts.glow, 0.32, 0.05, 0.25, 0.40)
		}
	case "winged":
		mjtpBuildWinged(ms, rng, opts.glow)
	case "steampunk":
		mjtpBuildSteampunk(ms, rng, opts.glow)
		if opts.wings {
			mjtpAddDeployableWings(ms, opts.glow, 0.34, 0.06, 0.24, 0.40)
		}
	case "rack":
		mjtpBuildRack(ms, rng, opts.glow, opts.wings)
	default:
		return nil, mjtpReport{}, fmt.Errorf("gen mesh jetpack: unsupported style %q", opts.preset)
	}

	// Ground cleanly on Y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mjtpReport{}, errors.New("gen mesh jetpack: generated empty mesh")
	}
	scale := float32(opts.scale)
	shiftY := float32(-minY)
	for _, sm := range ms.all() {
		for i := range sm.positions {
			sm.positions[i].X *= scale
			sm.positions[i].Y = (sm.positions[i].Y + shiftY) * scale
			sm.positions[i].Z *= scale
		}
	}

	pal := mjtpPaletteForFinish(opts.finish)
	type mjtpGroup struct {
		mesh *mjtpSubmesh
		mat  scenemodel.Material
	}
	groups := []mjtpGroup{
		{
			mesh: ms.hull,
			mat: scenemodel.Material{
				Name:      "jetpack_hull",
				BaseColor: mjtpVec4(pal.hullColor, 1),
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			mesh: ms.thruster,
			mat: scenemodel.Material{
				Name:      "jetpack_thruster",
				BaseColor: mjtpVec4(pal.thrusterColor, 1),
				Roughness: pal.thrusterRough,
				Metallic:  pal.thrusterMetal,
			},
		},
		{
			mesh: ms.harness,
			mat: scenemodel.Material{
				Name:      "jetpack_harness",
				BaseColor: mjtpVec4(pal.harnessColor, 1),
				Roughness: pal.harnessRough,
				Metallic:  pal.harnessMetal,
			},
		},
		{
			mesh: ms.accent,
			mat: scenemodel.Material{
				Name:      "jetpack_accent",
				BaseColor: mjtpVec4(pal.accentColor, 1),
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			mesh: ms.glow,
			mat: scenemodel.Material{
				Name:      "jetpack_glow",
				BaseColor: mjtpVec4(pal.glowColor, 1),
				Roughness: 0.16,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: float32(pal.glowColor[0] * pal.glowEmissive),
					Y: float32(pal.glowColor[1] * pal.glowEmissive),
					Z: float32(pal.glowColor[2] * pal.glowEmissive),
				},
			},
		},
		{
			mesh: ms.rack,
			mat: scenemodel.Material{
				Name:      "jetpack_rack",
				BaseColor: mjtpVec4(pal.rackColor, 1),
				Roughness: pal.rackRough,
				Metallic:  pal.rackMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jetpack")
	if err := root.AddChild(node); err != nil {
		return nil, mjtpReport{}, fmt.Errorf("gen mesh jetpack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jetpack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jetpack",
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

	effectiveWings := opts.wings || opts.preset == "winged"
	rep := mjtpReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Wings:     effectiveWings,
		Glow:      opts.glow,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mjtpCleanVec3(bMin),
		BoundsMax: mjtpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mjtpWriteGLB(outPath string, opts mjtpOptions) (mjtpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mjtpReport{}, errors.New("gen mesh jetpack: output path is required")
	}
	built, rep, err := mjtpBuild(opts)
	if err != nil {
		return mjtpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mjtpReport{}, fmt.Errorf("gen mesh jetpack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mjtpReport{}, fmt.Errorf("gen mesh jetpack: mkdir: %w", err)
	}
	if err := mjtpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mjtpReport{}, fmt.Errorf("gen mesh jetpack: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Preset Builders ---

// mjtpBuildSciFi builds a sleek armored sci-fi jump-pack with central fuel core,
// twin gimbaled vector thruster nozzles, cooling vents, harness straps, and glowing ion strips.
func mjtpBuildSciFi(ms *mjtpMeshSet, rng *mjtpRNG, glow bool, yOff float64) {
	// Contoured ergonomic backplate and armored spine.
	mjtpAddBox(ms.hull, 0, yOff+0.36, -0.04, 0.36, 0.44, 0.05)
	mjtpAddBox(ms.hull, 0, yOff+0.55, 0.00, 0.32, 0.14, 0.12)
	mjtpAddBox(ms.hull, 0, yOff+0.18, 0.00, 0.28, 0.10, 0.10)

	// Upper shoulder armor cowls and central intake hood.
	mjtpAddBox(ms.hull, 0, yOff+0.64, 0.05, 0.24, 0.08, 0.14)
	mjtpAddBox(ms.thruster, 0, yOff+0.65, 0.125, 0.16, 0.045, 0.025)
	mjtpAddBox(ms.accent, 0, yOff+0.60, 0.125, 0.22, 0.022, 0.015)

	// Central cylindrical ion fuel core with ribbed armor rings.
	coreBot := [3]float64{0, yOff + 0.18, 0.09}
	coreTop := [3]float64{0, yOff + 0.56, 0.09}
	mjtpAddCylinder(ms.hull, coreBot, coreTop, 0.078, 0.072, mjtpSegsMain, true, true)
	for i := 0; i < 4; i++ {
		ry := yOff + 0.23 + float64(i)*0.095
		mjtpAddCylinder(ms.thruster, [3]float64{0, ry - 0.012, 0.09}, [3]float64{0, ry + 0.012, 0.09}, 0.085, 0.085, mjtpSegsMain, true, true)
	}
	// Caution stripe collar on core.
	mjtpAddCylinder(ms.accent, [3]float64{0, yOff + 0.47, 0.09}, [3]float64{0, yOff + 0.505, 0.09}, 0.081, 0.081, mjtpSegsMain, false, false)

	// Twin armored side thruster pods + gimbaled vector nozzles.
	jitter := (rng.float64() - 0.5) * 0.012
	for _, side := range []float64{-1, 1} {
		px := side * 0.195
		// Side pod housing.
		mjtpAddBox(ms.hull, px, yOff+0.39, 0.06, 0.11, 0.30, 0.14)
		mjtpAddBox(ms.hull, px+side*0.02, yOff+0.52, 0.04, 0.09, 0.08, 0.12)
		mjtpAddBox(ms.accent, px, yOff+0.50, 0.132, 0.08, 0.03, 0.012)

		// Cooling vent louvers on outer flank.
		for v := 0; v < 5; v++ {
			vy := yOff + 0.28 + float64(v)*0.042
			mjtpAddBox(ms.thruster, px+side*0.058, vy, 0.06, 0.016, 0.018, 0.09)
		}

		// Gimbal ball collar and flared vector thruster bell.
		gimbal := [3]float64{px, yOff + 0.22, 0.065}
		mjtpAddLathe(ms.thruster, gimbal, [3]float64{side * 0.16, -1, 0.10}, []mjtpProfilePt{
			{r: 0.052, y: 0.00},
			{r: 0.058, y: 0.03},
			{r: 0.044, y: 0.06},
			{r: 0.062, y: 0.13},
			{r: 0.074, y: 0.20},
			{r: 0.064, y: 0.20},
			{r: 0.038, y: 0.07},
		}, mjtpSegsMain, true, false)

		// Vectoring thrust vanes around nozzle rim.
		for k := 0; k < 4; k++ {
			ang := float64(k) * math.Pi * 0.5
			vx := px + side*0.032 + math.Cos(ang)*0.070
			vz := 0.085 + math.Sin(ang)*0.070
			mjtpAddBox(ms.hull, vx, yOff+0.055, vz, 0.014, 0.055, 0.022)
		}

		// Braided fuel hose from central core to side pod.
		mjtpAddTube(ms.harness, [][3]float64{
			{side * 0.065, yOff + 0.44 + jitter, 0.10},
			{side * 0.115, yOff + 0.42, 0.145},
			{side * 0.155, yOff + 0.35, 0.135},
			{side * 0.165, yOff + 0.28, 0.095},
		}, 0.013, mjtpSegsTube, true)

		// Emissive thruster core & vertical ion strip.
		if glow {
			mjtpAddCylinder(ms.glow,
				[3]float64{px + side*0.022, yOff + 0.09, 0.078},
				[3]float64{px + side*0.014, yOff + 0.14, 0.072},
				0.042, 0.034, mjtpSegsDetail, true, true)
			mjtpAddBox(ms.glow, px, yOff+0.36, 0.134, 0.018, 0.18, 0.010)
		}
	}

	if glow {
		// Central ion reactor core strips.
		mjtpAddBox(ms.glow, 0, yOff+0.36, 0.168, 0.026, 0.24, 0.012)
		mjtpAddBox(ms.glow, 0, yOff+0.60, 0.134, 0.12, 0.014, 0.008)
	}

	mjtpAddHarnessStraps(ms.harness, ms.accent, yOff, 0.36, -0.065, 0.15)
}

// mjtpBuildRetro builds a classic 1950s polished chrome twin-cylinder Bell rocket-belt
// with red racing stripes, pressure gauges, and curved thruster bells.
func mjtpBuildRetro(ms *mjtpMeshSet, rng *mjtpRNG, glow bool) {
	// Contoured waist-hugging backplate.
	mjtpAddBox(ms.harness, 0, 0.34, -0.03, 0.38, 0.36, 0.035)
	mjtpAddBox(ms.hull, 0, 0.35, 0.00, 0.34, 0.32, 0.035)

	// Twin tall vertical polished chrome propellant tanks with domed hemispherical caps.
	tankProfile := []mjtpProfilePt{
		{r: 0.000, y: 0.00},
		{r: 0.048, y: 0.016},
		{r: 0.076, y: 0.044},
		{r: 0.088, y: 0.080},
		{r: 0.088, y: 0.500},
		{r: 0.076, y: 0.536},
		{r: 0.048, y: 0.564},
		{r: 0.000, y: 0.580},
	}
	for _, side := range []float64{-1, 1} {
		tx := side * 0.135
		mjtpAddLathe(ms.hull, [3]float64{tx, 0.12, 0.095}, [3]float64{0, 1, 0}, tankProfile, mjtpSegsMain, false, false)

		// Red racing stripes wrapping each tank.
		mjtpAddCylinder(ms.accent, [3]float64{tx, 0.50, 0.095}, [3]float64{tx, 0.545, 0.095}, 0.0905, 0.0905, mjtpSegsMain, false, false)
		mjtpAddCylinder(ms.accent, [3]float64{tx, 0.25, 0.095}, [3]float64{tx, 0.285, 0.095}, 0.0905, 0.0905, mjtpSegsMain, false, false)

		// Steel mounting clamp bands.
		for _, cy := range []float64{0.21, 0.44} {
			mjtpAddCylinder(ms.thruster, [3]float64{tx, cy, 0.095}, [3]float64{tx, cy + 0.022, 0.095}, 0.093, 0.093, mjtpSegsMain, true, true)
		}

		// Sweeping curved gooseneck thruster pipe arching over shoulder to hip thruster bell.
		mjtpAddTube(ms.hull, [][3]float64{
			{tx, 0.69, 0.095},
			{tx * 1.15, 0.74, 0.075},
			{side * 0.245, 0.72, 0.04},
			{side * 0.265, 0.60, 0.04},
			{side * 0.255, 0.38, 0.05},
			{side * 0.245, 0.22, 0.06},
		}, 0.022, mjtpSegsTube, true)

		// Flared retro rocket bell at bottom of gooseneck.
		mjtpAddLathe(ms.thruster, [3]float64{side * 0.245, 0.22, 0.06}, [3]float64{side * 0.12, -1, 0.08}, []mjtpProfilePt{
			{r: 0.028, y: 0.00},
			{r: 0.024, y: 0.03},
			{r: 0.048, y: 0.10},
			{r: 0.068, y: 0.18},
			{r: 0.060, y: 0.18},
			{r: 0.020, y: 0.04},
		}, mjtpSegsMain, true, false)

		if glow {
			mjtpAddCylinder(ms.glow,
				[3]float64{side * 0.258, 0.08, 0.072},
				[3]float64{side * 0.252, 0.14, 0.066},
				0.038, 0.022, mjtpSegsDetail, true, true)
		}

		// Forward throttle control arm and handgrip.
		mjtpAddTube(ms.thruster, [][3]float64{
			{side * 0.19, 0.26, -0.02},
			{side * 0.21, 0.24, -0.14},
			{side * 0.18, 0.23, -0.25},
		}, 0.011, mjtpSegsTube, true)
		mjtpAddCylinder(ms.harness, [3]float64{side * 0.18, 0.22, -0.24}, [3]float64{side * 0.18, 0.24, -0.31}, 0.017, 0.017, mjtpSegsTube, true, true)
	}

	// Central nitrogen pressure bottle.
	mjtpAddLathe(ms.hull, [3]float64{0, 0.19, 0.085}, [3]float64{0, 1, 0}, []mjtpProfilePt{
		{r: 0.000, y: 0.00},
		{r: 0.046, y: 0.03},
		{r: 0.052, y: 0.07},
		{r: 0.052, y: 0.36},
		{r: 0.040, y: 0.40},
		{r: 0.000, y: 0.42},
	}, mjtpSegsDetail, false, false)

	// Top manifold bridge + pressure gauges + regulator wheel.
	mjtpAddBox(ms.thruster, 0, 0.68, 0.095, 0.30, 0.045, 0.06)
	gaugeAngle := (rng.float64() - 0.5) * 0.6
	for _, gx := range []float64{-0.055, 0.055} {
		mjtpAddCylinder(ms.thruster, [3]float64{gx, 0.69, 0.12}, [3]float64{gx, 0.69, 0.145}, 0.032, 0.032, mjtpSegsDetail, true, true)
		mjtpAddCylinder(ms.accent, [3]float64{gx, 0.69, 0.144}, [3]float64{gx, 0.69, 0.150}, 0.025, 0.025, mjtpSegsDetail, true, true)
		// Gauge needle bar.
		nx := gx + math.Cos(gaugeAngle)*0.008
		ny := 0.69 + math.Sin(gaugeAngle)*0.008
		mjtpAddBox(ms.thruster, nx, ny, 0.153, 0.020, 0.004, 0.004)
	}
	// Top regulator valve wheel.
	mjtpAddCylinder(ms.accent, [3]float64{0, 0.72, 0.095}, [3]float64{0, 0.74, 0.095}, 0.036, 0.036, mjtpSegsDetail, true, true)
	mjtpAddCylinder(ms.thruster, [3]float64{0, 0.70, 0.095}, [3]float64{0, 0.725, 0.095}, 0.010, 0.010, mjtpSegsTube, true, true)

	mjtpAddHarnessStraps(ms.harness, ms.accent, 0, 0.34, -0.055, 0.14)
}

// mjtpBuildBounty builds a rugged space bounty-hunter jetpack with central top-mounted
// micro-missile cone, twin side fuel tanks, and twin lower gimbaled thrusters.
func mjtpBuildBounty(ms *mjtpMeshSet, rng *mjtpRNG, glow bool) {
	// Heavy trapezoidal armored core body + backplate.
	mjtpAddBox(ms.hull, 0, 0.34, -0.035, 0.36, 0.42, 0.045)
	mjtpAddBox(ms.hull, 0, 0.35, 0.055, 0.30, 0.38, 0.14)
	mjtpAddBox(ms.hull, 0, 0.52, 0.045, 0.36, 0.10, 0.12)
	mjtpAddBox(ms.hull, 0, 0.16, 0.055, 0.26, 0.08, 0.13)

	// Painted faction/caution accent bands and central armor chestplate.
	mjtpAddBox(ms.accent, 0, 0.44, 0.132, 0.28, 0.055, 0.015)
	mjtpAddBox(ms.accent, 0, 0.25, 0.132, 0.16, 0.09, 0.015)

	// Central top-mounted micro-missile cone + launch tube + stabilizing fins.
	mjtpAddCylinder(ms.thruster, [3]float64{0, 0.54, 0.06}, [3]float64{0, 0.62, 0.06}, 0.052, 0.050, mjtpSegsMain, true, true)
	mjtpAddLathe(ms.accent, [3]float64{0, 0.61, 0.06}, [3]float64{0, 1, 0}, []mjtpProfilePt{
		{r: 0.040, y: 0.00},
		{r: 0.042, y: 0.11},
		{r: 0.046, y: 0.125},
		{r: 0.034, y: 0.19},
		{r: 0.014, y: 0.24},
		{r: 0.000, y: 0.265},
	}, mjtpSegsMain, true, false)
	// Four micro-missile stabilizer fins.
	for k := 0; k < 4; k++ {
		ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
		fx := math.Cos(ang) * 0.048
		fz := 0.06 + math.Sin(ang)*0.048
		mjtpAddBox(ms.thruster, fx, 0.655, fz, 0.012, 0.065, 0.022)
	}

	// Twin side cylindrical fuel pods + directional lower thruster bells.
	for _, side := range []float64{-1, 1} {
		tx := side * 0.205
		mjtpAddLathe(ms.hull, [3]float64{tx, 0.17, 0.06}, [3]float64{0, 1, 0}, []mjtpProfilePt{
			{r: 0.055, y: 0.00},
			{r: 0.068, y: 0.03},
			{r: 0.070, y: 0.36},
			{r: 0.058, y: 0.40},
			{r: 0.032, y: 0.43},
			{r: 0.000, y: 0.44},
		}, mjtpSegsMain, true, false)

		// Ribbed clamp bands around side tanks.
		for _, cy := range []float64{0.25, 0.46} {
			mjtpAddCylinder(ms.thruster, [3]float64{tx, cy, 0.06}, [3]float64{tx, cy + 0.022, 0.06}, 0.075, 0.075, mjtpSegsMain, true, true)
		}
		mjtpAddCylinder(ms.accent, [3]float64{tx, 0.36, 0.06}, [3]float64{tx, 0.39, 0.06}, 0.073, 0.073, mjtpSegsMain, false, false)

		// Ball-joint gimbal thruster nozzle at bottom of each tank.
		mjtpAddLathe(ms.thruster, [3]float64{tx, 0.17, 0.06}, [3]float64{side * 0.18, -1, 0.14}, []mjtpProfilePt{
			{r: 0.046, y: 0.00},
			{r: 0.052, y: 0.025},
			{r: 0.038, y: 0.055},
			{r: 0.058, y: 0.12},
			{r: 0.070, y: 0.17},
			{r: 0.060, y: 0.17},
			{r: 0.032, y: 0.06},
		}, mjtpSegsMain, true, false)

		if glow {
			mjtpAddCylinder(ms.glow,
				[3]float64{tx + side*0.022, 0.045, 0.078},
				[3]float64{tx + side*0.012, 0.105, 0.069},
				0.040, 0.028, mjtpSegsDetail, true, true)
		}

		// Braided fuel hose between tank and central core.
		mjtpAddTube(ms.harness, [][3]float64{
			{side * 0.135, 0.22, 0.09},
			{side * 0.11, 0.18, 0.135},
			{side * 0.055, 0.18, 0.125},
		}, 0.012, mjtpSegsTube, true)
	}

	// Asymmetric rangefinder antenna mast on right shoulder.
	antSide := 1.0
	if rng.float64() < 0.5 {
		antSide = -1.0
	}
	mjtpAddCylinder(ms.thruster, [3]float64{antSide * 0.16, 0.56, 0.02}, [3]float64{antSide * 0.16, 0.77, 0.02}, 0.008, 0.006, mjtpSegsTube, true, true)
	mjtpAddBox(ms.accent, antSide*0.16, 0.775, 0.03, 0.028, 0.022, 0.042)

	// Center vent grille and glowing status LEDs.
	for i := 0; i < 4; i++ {
		vy := 0.20 + float64(i)*0.024
		mjtpAddBox(ms.thruster, 0, vy, 0.142, 0.11, 0.010, 0.012)
	}
	if glow {
		mjtpAddBox(ms.glow, -0.055, 0.515, 0.130, 0.024, 0.014, 0.010)
		mjtpAddBox(ms.glow, 0.055, 0.515, 0.130, 0.024, 0.014, 0.010)
	}

	mjtpAddHarnessStraps(ms.harness, ms.accent, 0, 0.34, -0.06, 0.15)
}

// mjtpBuildWinged builds a tactical exo-suit flight jetpack with swept folding delta wings
// and dual turbofan pods.
func mjtpBuildWinged(ms *mjtpMeshSet, rng *mjtpRNG, glow bool) {
	// Aerodynamic central fuselage spine + backplate.
	mjtpAddBox(ms.hull, 0, 0.38, -0.035, 0.30, 0.44, 0.045)
	mjtpAddBox(ms.hull, 0, 0.40, 0.045, 0.22, 0.48, 0.13)
	// Nose fairing and dorsal intake.
	mjtpAddLathe(ms.hull, [3]float64{0, 0.64, 0.05}, [3]float64{0, 1, 0}, []mjtpProfilePt{
		{r: 0.085, y: 0.00},
		{r: 0.065, y: 0.06},
		{r: 0.030, y: 0.12},
		{r: 0.000, y: 0.15},
	}, mjtpSegsMain, true, false)
	// Dorsal vertical tail stabilizer fin.
	mjtpAddWingBlade(ms.hull,
		[3]float64{0, 0.26, 0.11},
		[3]float64{0, 0.16, 0.22},
		0.14, 0.06, 0.018, 0.008)
	mjtpAddBox(ms.accent, 0, 0.52, 0.118, 0.055, 0.16, 0.012)

	// Swept folding delta wings + hinge knuckles + wingtip winglets + dual turbofan pods.
	wingSweep := 0.015 * (rng.float64() - 0.5)
	for _, side := range []float64{-1, 1} {
		// Wing root hinge pod.
		mjtpAddCylinder(ms.thruster,
			[3]float64{side * 0.13, 0.44, 0.06},
			[3]float64{side * 0.21, 0.44, 0.06},
			0.048, 0.042, mjtpSegsDetail, true, true)

		// Inner swept wing panel.
		rootPt := [3]float64{side * 0.17, 0.44, 0.06}
		midPt := [3]float64{side * 0.52, 0.38, 0.12 + wingSweep}
		tipPt := [3]float64{side * 0.92, 0.30, 0.20 + wingSweep}
		mjtpAddWingBlade(ms.hull, rootPt, midPt, 0.24, 0.17, 0.028, 0.020)
		mjtpAddWingBlade(ms.hull, midPt, tipPt, 0.17, 0.08, 0.020, 0.010)

		// Folding hinge knuckle at mid-span.
		mjtpAddCylinder(ms.thruster,
			[3]float64{side * 0.52, 0.38, 0.04},
			[3]float64{side * 0.52, 0.38, 0.18},
			0.018, 0.018, mjtpSegsTube, true, true)

		// Wingtip vertical winglet.
		mjtpAddWingBlade(ms.accent,
			tipPt,
			[3]float64{side * 0.97, 0.44, 0.23 + wingSweep},
			0.08, 0.04, 0.012, 0.006)

		// Accent leading-edge stripe.
		mjtpAddBox(ms.accent, side*0.36, 0.44, 0.09, 0.24, 0.018, 0.026)

		// Under-wing turbofan nacelle pod (intake ring, fan spinner, exhaust nozzle).
		nx := side * 0.24
		mjtpAddLathe(ms.hull, [3]float64{nx, 0.10, 0.08}, [3]float64{0, 1, 0}, []mjtpProfilePt{
			{r: 0.046, y: 0.00},
			{r: 0.068, y: 0.06},
			{r: 0.074, y: 0.18},
			{r: 0.072, y: 0.30},
			{r: 0.062, y: 0.34},
		}, mjtpSegsMain, true, true)
		// Intake shroud & spinner cone.
		mjtpAddCylinder(ms.thruster, [3]float64{nx, 0.42, 0.08}, [3]float64{nx, 0.45, 0.08}, 0.066, 0.062, mjtpSegsMain, true, true)
		mjtpAddCylinder(ms.accent, [3]float64{nx, 0.43, 0.08}, [3]float64{nx, 0.48, 0.08}, 0.024, 0.002, mjtpSegsDetail, true, false)
		// Exhaust nozzle cone.
		mjtpAddLathe(ms.thruster, [3]float64{nx, 0.10, 0.08}, [3]float64{0, -1, 0}, []mjtpProfilePt{
			{r: 0.048, y: 0.00},
			{r: 0.056, y: 0.05},
			{r: 0.044, y: 0.10},
			{r: 0.036, y: 0.10},
			{r: 0.032, y: 0.02},
		}, mjtpSegsMain, true, false)

		// Power conduit from spine to nacelle.
		mjtpAddTube(ms.harness, [][3]float64{
			{side * 0.09, 0.26, 0.08},
			{side * 0.16, 0.24, 0.11},
			{side * 0.20, 0.26, 0.09},
		}, 0.011, mjtpSegsTube, true)

		if glow {
			// Afterburner glow core + wingtip navigation strip.
			mjtpAddCylinder(ms.glow, [3]float64{nx, 0.02, 0.08}, [3]float64{nx, 0.08, 0.08}, 0.034, 0.038, mjtpSegsDetail, true, true)
			mjtpAddBox(ms.glow, side*0.95, 0.37, 0.22+wingSweep, 0.012, 0.10, 0.014)
		}
	}

	if glow {
		mjtpAddBox(ms.glow, 0, 0.40, 0.118, 0.022, 0.22, 0.012)
	}

	mjtpAddHarnessStraps(ms.harness, ms.accent, 0, 0.38, -0.06, 0.14)
}

// mjtpBuildSteampunk builds a riveted copper-and-brass twin boiler jetpack with
// pressure dials, copper pipes, and flared exhaust funnels.
func mjtpBuildSteampunk(ms *mjtpMeshSet, rng *mjtpRNG, glow bool) {
	// Leather-backed iron frame.
	mjtpAddBox(ms.harness, 0, 0.36, -0.03, 0.38, 0.40, 0.035)
	mjtpAddBox(ms.thruster, 0, 0.36, 0.00, 0.34, 0.36, 0.03)

	boilerProfile := []mjtpProfilePt{
		{r: 0.000, y: 0.00},
		{r: 0.056, y: 0.02},
		{r: 0.086, y: 0.055},
		{r: 0.092, y: 0.09},
		{r: 0.092, y: 0.44},
		{r: 0.086, y: 0.475},
		{r: 0.056, y: 0.51},
		{r: 0.000, y: 0.53},
	}
	for _, side := range []float64{-1, 1} {
		bx := side * 0.145
		// Riveted copper boiler cylinder.
		mjtpAddLathe(ms.hull, [3]float64{bx, 0.16, 0.095}, [3]float64{0, 1, 0}, boilerProfile, mjtpSegsMain, false, false)

		// Brass circumferential flange bands + rivets.
		for _, fy := range []float64{0.26, 0.42, 0.56} {
			mjtpAddCylinder(ms.accent, [3]float64{bx, fy, 0.095}, [3]float64{bx, fy + 0.024, 0.095}, 0.098, 0.098, mjtpSegsMain, true, true)
			for r := 0; r < 8; r++ {
				ang := float64(r) * (2 * math.Pi / 8)
				rx := bx + math.Cos(ang)*0.100
				rz := 0.095 + math.Sin(ang)*0.100
				mjtpAddBox(ms.thruster, rx, fy+0.012, rz, 0.010, 0.010, 0.010)
			}
		}

		// Pressure relief whistle cap on top of boiler.
		mjtpAddCylinder(ms.accent, [3]float64{bx, 0.68, 0.095}, [3]float64{bx, 0.74, 0.095}, 0.022, 0.016, mjtpSegsDetail, true, true)

		// Curved copper steam pipe wrapping around outer flank into exhaust funnel.
		mjtpAddTube(ms.accent, [][3]float64{
			{bx, 0.66, 0.095},
			{side * 0.255, 0.62, 0.095},
			{side * 0.275, 0.46, 0.085},
			{side * 0.265, 0.28, 0.085},
			{bx + side*0.04, 0.18, 0.095},
		}, 0.017, mjtpSegsTube, true)

		// Flared brass-and-iron exhaust funnel.
		mjtpAddLathe(ms.thruster, [3]float64{bx + side*0.015, 0.17, 0.095}, [3]float64{side * 0.12, -1, 0.06}, []mjtpProfilePt{
			{r: 0.046, y: 0.00},
			{r: 0.036, y: 0.04},
			{r: 0.060, y: 0.11},
			{r: 0.084, y: 0.17},
			{r: 0.074, y: 0.17},
			{r: 0.030, y: 0.05},
		}, mjtpSegsMain, true, false)

		if glow {
			// Furnace sight-glass port and exhaust ember glow.
			mjtpAddCylinder(ms.glow, [3]float64{bx, 0.35, 0.184}, [3]float64{bx, 0.35, 0.194}, 0.028, 0.028, mjtpSegsDetail, true, true)
			mjtpAddCylinder(ms.glow,
				[3]float64{bx + side*0.032, 0.035, 0.104},
				[3]float64{bx + side*0.024, 0.105, 0.099},
				0.044, 0.028, mjtpSegsDetail, true, true)
		}
	}

	// Central steam manifold chest + dual brass pressure dials + spoked valve wheel.
	mjtpAddBox(ms.hull, 0, 0.46, 0.11, 0.14, 0.20, 0.09)
	needle := (rng.float64() - 0.5) * 1.1
	for _, dy := range []float64{0.40, 0.51} {
		mjtpAddCylinder(ms.accent, [3]float64{0, dy, 0.15}, [3]float64{0, dy, 0.176}, 0.038, 0.038, mjtpSegsDetail, true, true)
		mjtpAddCylinder(ms.thruster, [3]float64{0, dy, 0.175}, [3]float64{0, dy, 0.180}, 0.030, 0.030, mjtpSegsDetail, true, true)
		mjtpAddBox(ms.accent, math.Cos(needle)*0.008, dy+math.Sin(needle)*0.008, 0.183, 0.022, 0.005, 0.004)
	}
	// Spoked brass valve wheel on top manifold.
	mjtpAddCylinder(ms.thruster, [3]float64{0, 0.56, 0.11}, [3]float64{0, 0.62, 0.11}, 0.012, 0.012, mjtpSegsTube, true, true)
	mjtpAddTorus(ms.accent, [3]float64{0, 0.62, 0.11}, [3]float64{0, 1, 0}, 0.048, 0.009, mjtpSegsMain, mjtpSegsTube)
	mjtpAddBox(ms.accent, 0, 0.62, 0.11, 0.092, 0.008, 0.008)
	mjtpAddBox(ms.accent, 0, 0.62, 0.11, 0.008, 0.008, 0.092)

	mjtpAddHarnessStraps(ms.harness, ms.accent, 0, 0.36, -0.055, 0.15)
}

// mjtpBuildRack builds a hangar recharging dock stand holding a sci-fi jetpack upright
// with a power umbilical cable and charging status pylon.
func mjtpBuildRack(ms *mjtpMeshSet, rng *mjtpRNG, glow bool, wings bool) {
	// Heavy chamfered industrial baseplate grounded at y = 0.
	mjtpAddBox(ms.rack, 0, 0.035, 0.02, 0.76, 0.07, 0.54)
	mjtpAddBox(ms.rack, 0, 0.085, 0.00, 0.62, 0.03, 0.42)
	// Caution edge trim on baseplate.
	mjtpAddBox(ms.accent, 0, 0.045, 0.295, 0.72, 0.03, 0.012)
	mjtpAddBox(ms.accent, 0, 0.045, -0.255, 0.72, 0.03, 0.012)

	// Corner anchor bolts.
	for _, sx := range []float64{-0.33, 0.33} {
		for _, sz := range []float64{-0.22, 0.24} {
			mjtpAddCylinder(ms.thruster, [3]float64{sx, 0.07, sz}, [3]float64{sx, 0.095, sz}, 0.018, 0.018, 8, true, true)
		}
	}

	// Twin vertical support stanchions and cradle yoke holding jetpack upright.
	for _, side := range []float64{-1, 1} {
		mjtpAddBox(ms.rack, side*0.18, 0.44, -0.10, 0.055, 0.70, 0.065)
		mjtpAddBox(ms.rack, side*0.18, 0.18, -0.02, 0.055, 0.08, 0.16)
		// Upper cradle bracket engaging jetpack backplate.
		mjtpAddBox(ms.rack, side*0.16, 0.64, -0.05, 0.06, 0.06, 0.09)
	}
	// Crossbar + drip/exhaust blast deflector plate beneath thrusters.
	mjtpAddBox(ms.rack, 0, 0.64, -0.10, 0.40, 0.055, 0.055)
	mjtpAddBox(ms.thruster, 0, 0.115, 0.07, 0.50, 0.025, 0.22)

	// Side power charging pylon with status screen.
	mjtpAddBox(ms.rack, 0.31, 0.40, -0.04, 0.12, 0.66, 0.16)
	mjtpAddBox(ms.thruster, 0.31, 0.62, 0.045, 0.09, 0.14, 0.018)
	if glow {
		for i := 0; i < 4; i++ {
			mjtpAddBox(ms.glow, 0.31, 0.57+float64(i)*0.028, 0.058, 0.062, 0.014, 0.008)
		}
	}

	// Sci-fi jetpack mounted upright in the dock cradle (elevated by 0.24m).
	packY := 0.24
	mjtpBuildSciFi(ms, rng, glow, packY)
	if wings {
		mjtpAddDeployableWings(ms, glow, packY+0.34, 0.04, 0.24, 0.42)
	}

	// Power umbilical cable curving from charging pylon into jetpack core.
	mjtpAddTube(ms.harness, [][3]float64{
		{0.25, 0.46, 0.02},
		{0.23, 0.36, 0.16},
		{0.15, 0.34, 0.22},
		{0.05, 0.48, 0.21},
		{0.00, packY + 0.32, 0.16},
	}, 0.018, mjtpSegsTube, true)
	// Umbilical plug collar.
	mjtpAddCylinder(ms.thruster, [3]float64{0, packY + 0.32, 0.145}, [3]float64{0, packY + 0.32, 0.185}, 0.028, 0.024, mjtpSegsDetail, true, true)
}

// --- Shared Structural Helpers ---

func mjtpAddDeployableWings(ms *mjtpMeshSet, glow bool, yCenter, zRoot, xStart, span float64) {
	for _, side := range []float64{-1, 1} {
		root := [3]float64{side * xStart, yCenter, zRoot}
		tip := [3]float64{side * (xStart + span), yCenter - 0.06, zRoot + 0.14}
		// Hinge knuckle.
		mjtpAddCylinder(ms.thruster,
			[3]float64{side * (xStart - 0.02), yCenter, zRoot},
			[3]float64{side * (xStart + 0.03), yCenter, zRoot},
			0.030, 0.028, mjtpSegsDetail, true, true)
		mjtpAddWingBlade(ms.hull, root, tip, 0.18, 0.075, 0.022, 0.008)
		mjtpAddBox(ms.accent, side*(xStart+span*0.45), yCenter-0.025, zRoot+0.065, span*0.55, 0.016, 0.020)
		if glow {
			mjtpAddBox(ms.glow, side*(xStart+span), yCenter-0.06, zRoot+0.14, 0.012, 0.055, 0.012)
		}
	}
}

func mjtpAddHarnessStraps(harness, buckle *mjtpSubmesh, yOff, yMid, zBack, xSpan float64) {
	for _, side := range []float64{-1, 1} {
		sx := side * xSpan
		// Shoulder strap loop curving forward from top of backplate down to lower frame.
		mjtpAddTube(harness, [][3]float64{
			{sx, yOff + yMid + 0.16, zBack},
			{sx, yOff + yMid + 0.19, zBack - 0.09},
			{sx, yOff + yMid + 0.10, zBack - 0.14},
			{sx, yOff + yMid - 0.08, zBack - 0.13},
			{sx, yOff + yMid - 0.15, zBack - 0.06},
			{sx, yOff + yMid - 0.16, zBack},
		}, 0.016, mjtpSegsTube, true)
		// Chest buckle hardware.
		mjtpAddBox(buckle, sx, yOff+yMid+0.01, zBack-0.145, 0.036, 0.044, 0.016)
	}
	// Horizontal chest cross-strap + center clasp.
	mjtpAddBox(harness, 0, yOff+yMid+0.01, zBack-0.142, xSpan*2.0, 0.032, 0.012)
	mjtpAddBox(buckle, 0, yOff+yMid+0.01, zBack-0.148, 0.052, 0.048, 0.018)
}

// --- Geometry Primitives ---

type mjtpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mjtpProfilePt struct {
	r float64
	y float64
}

func (m *mjtpSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mjtpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mjtpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mjtpAddBox(m *mjtpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n   [3]float64
		pts [4][3]float64
	}{
		{[3]float64{1, 0, 0}, [4][3]float64{{cx + hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz - hz}, {cx + hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz + hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{cx - hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz + hz}, {cx - hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz - hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{cx - hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz - hz}, {cx - hx, cy + hy, cz - hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{cx - hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz + hz}, {cx - hx, cy - hy, cz + hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{cx - hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz + hz}, {cx + hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz + hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{cx + hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz - hz}, {cx - hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz - hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var id [4]uint32
		for i := 0; i < 4; i++ {
			id[i] = m.addVertex(f.pts[i][0], f.pts[i][1], f.pts[i][2], f.n[0], f.n[1], f.n[2], uvs[i][0], uvs[i][1])
		}
		m.addTri(id[0], id[1], id[2])
		m.addTri(id[0], id[2], id[3])
	}
}

func mjtpAddWingBlade(m *mjtpSubmesh, p0, p1 [3]float64, chord0, chord1, thick0, thick1 float64) {
	// Swept tapered 6-sided wing panel between root center p0 and tip center p1.
	// Chord runs along Y (vertical leading-to-trailing edge) and thickness along Z.
	hc0, hc1 := chord0*0.5, chord1*0.5
	ht0, ht1 := thick0*0.5, thick1*0.5

	r0 := [4][3]float64{
		{p0[0], p0[1] + hc0, p0[2] - ht0},
		{p0[0], p0[1] - hc0, p0[2] - ht0},
		{p0[0], p0[1] - hc0, p0[2] + ht0},
		{p0[0], p0[1] + hc0, p0[2] + ht0},
	}
	r1 := [4][3]float64{
		{p1[0], p1[1] + hc1, p1[2] - ht1},
		{p1[0], p1[1] - hc1, p1[2] - ht1},
		{p1[0], p1[1] - hc1, p1[2] + ht1},
		{p1[0], p1[1] + hc1, p1[2] + ht1},
	}
	// Ensure consistent outward orientation regardless of left (-X) vs right (+X) span.
	if p1[0] < p0[0] {
		r0, r1 = r1, r0
	}
	// 4 side quads around span.
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mjtpAddFlatQuad(m, r0[i], r0[ni], r1[ni], r1[i])
	}
	// Root and tip caps.
	mjtpAddFlatQuad(m, r0[3], r0[2], r0[1], r0[0])
	mjtpAddFlatQuad(m, r1[0], r1[1], r1[2], r1[3])
}

func mjtpAddFlatQuad(m *mjtpSubmesh, a, b, c, d [3]float64) {
	e1 := mjtpSub3(b, a)
	e2 := mjtpSub3(c, a)
	n := mjtpCross3(e1, e2)
	if mjtpLen3(n) < 1e-12 {
		return
	}
	nx, ny, nz := mjtpNormalize3(n[0], n[1], n[2])
	ia := m.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
	ib := m.addVertex(b[0], b[1], b[2], nx, ny, nz, 1, 0)
	ic := m.addVertex(c[0], c[1], c[2], nx, ny, nz, 1, 1)
	id := m.addVertex(d[0], d[1], d[2], nx, ny, nz, 0, 1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func mjtpAddCylinder(m *mjtpSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := mjtpSub3(p1, p0)
	h := mjtpLen3(diff)
	if h < 1e-9 || segs < 3 {
		return
	}
	axis := [3]float64{diff[0] / h, diff[1] / h, diff[2] / h}
	u, v := mjtpBasis(axis)

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		d0 := mjtpAdd3(mjtpScale3(u, math.Cos(a0)), mjtpScale3(v, math.Sin(a0)))
		d1 := mjtpAdd3(mjtpScale3(u, math.Cos(a1)), mjtpScale3(v, math.Sin(a1)))

		n0 := mjtpAdd3(mjtpScale3(d0, h), mjtpScale3(axis, r0-r1))
		n1 := mjtpAdd3(mjtpScale3(d1, h), mjtpScale3(axis, r0-r1))

		b0 := mjtpAdd3(p0, mjtpScale3(d0, r0))
		b1 := mjtpAdd3(p0, mjtpScale3(d1, r0))
		t0 := mjtpAdd3(p1, mjtpScale3(d0, r1))
		t1 := mjtpAdd3(p1, mjtpScale3(d1, r1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ib0 := m.addVertex(b0[0], b0[1], b0[2], n0[0], n0[1], n0[2], u0, 0)
		ib1 := m.addVertex(b1[0], b1[1], b1[2], n1[0], n1[1], n1[2], u1, 0)
		it1 := m.addVertex(t1[0], t1[1], t1[2], n1[0], n1[1], n1[2], u1, 1)
		it0 := m.addVertex(t0[0], t0[1], t0[2], n0[0], n0[1], n0[2], u0, 1)
		m.addTri(ib0, ib1, it1)
		m.addTri(ib0, it1, it0)
	}

	if cap0 && r0 > 1e-9 {
		neg := mjtpScale3(axis, -1)
		cIdx := m.addVertex(p0[0], p0[1], p0[2], neg[0], neg[1], neg[2], 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			d := mjtpAdd3(mjtpScale3(u, math.Cos(ang)), mjtpScale3(v, math.Sin(ang)))
			pt := mjtpAdd3(p0, mjtpScale3(d, r0))
			ring[i] = m.addVertex(pt[0], pt[1], pt[2], neg[0], neg[1], neg[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], axis[0], axis[1], axis[2], 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			d := mjtpAdd3(mjtpScale3(u, math.Cos(ang)), mjtpScale3(v, math.Sin(ang)))
			pt := mjtpAdd3(p1, mjtpScale3(d, r1))
			ring[i] = m.addVertex(pt[0], pt[1], pt[2], axis[0], axis[1], axis[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

func mjtpAddLathe(m *mjtpSubmesh, origin, axisDir [3]float64, profile []mjtpProfilePt, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	ax, ay, az := mjtpNormalize3(axisDir[0], axisDir[1], axisDir[2])
	axis := [3]float64{ax, ay, az}
	u, v := mjtpBasis(axis)

	for s := 0; s < len(profile)-1; s++ {
		pA := profile[s]
		pB := profile[s+1]
		dy := pB.y - pA.y
		dr := pA.r - pB.r
		if math.Abs(dy) < 1e-9 && math.Abs(dr) < 1e-9 {
			continue
		}
		cA := mjtpAdd3(origin, mjtpScale3(axis, pA.y))
		cB := mjtpAdd3(origin, mjtpScale3(axis, pB.y))
		v0 := float64(s) / float64(len(profile)-1)
		v1 := float64(s+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			d0 := mjtpAdd3(mjtpScale3(u, math.Cos(a0)), mjtpScale3(v, math.Sin(a0)))
			d1 := mjtpAdd3(mjtpScale3(u, math.Cos(a1)), mjtpScale3(v, math.Sin(a1)))
			n0 := mjtpAdd3(mjtpScale3(d0, dy), mjtpScale3(axis, dr))
			n1 := mjtpAdd3(mjtpScale3(d1, dy), mjtpScale3(axis, dr))

			b0 := mjtpAdd3(cA, mjtpScale3(d0, pA.r))
			b1 := mjtpAdd3(cA, mjtpScale3(d1, pA.r))
			t0 := mjtpAdd3(cB, mjtpScale3(d0, pB.r))
			t1 := mjtpAdd3(cB, mjtpScale3(d1, pB.r))
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			if pA.r < 1e-9 && pB.r > 1e-9 {
				ib := m.addVertex(cA[0], cA[1], cA[2], n0[0], n0[1], n0[2], (u0+u1)*0.5, v0)
				it1 := m.addVertex(t1[0], t1[1], t1[2], n1[0], n1[1], n1[2], u1, v1)
				it0 := m.addVertex(t0[0], t0[1], t0[2], n0[0], n0[1], n0[2], u0, v1)
				m.addTri(ib, it1, it0)
			} else if pB.r < 1e-9 && pA.r > 1e-9 {
				ib0 := m.addVertex(b0[0], b0[1], b0[2], n0[0], n0[1], n0[2], u0, v0)
				ib1 := m.addVertex(b1[0], b1[1], b1[2], n1[0], n1[1], n1[2], u1, v0)
				it := m.addVertex(cB[0], cB[1], cB[2], n0[0], n0[1], n0[2], (u0+u1)*0.5, v1)
				m.addTri(ib0, ib1, it)
			} else if pA.r >= 1e-9 && pB.r >= 1e-9 {
				ib0 := m.addVertex(b0[0], b0[1], b0[2], n0[0], n0[1], n0[2], u0, v0)
				ib1 := m.addVertex(b1[0], b1[1], b1[2], n1[0], n1[1], n1[2], u1, v0)
				it1 := m.addVertex(t1[0], t1[1], t1[2], n1[0], n1[1], n1[2], u1, v1)
				it0 := m.addVertex(t0[0], t0[1], t0[2], n0[0], n0[1], n0[2], u0, v1)
				m.addTri(ib0, ib1, it1)
				m.addTri(ib0, it1, it0)
			}
		}
	}

	if capBot && profile[0].r > 1e-9 {
		p0 := mjtpAdd3(origin, mjtpScale3(axis, profile[0].y))
		neg := mjtpScale3(axis, -1)
		cIdx := m.addVertex(p0[0], p0[1], p0[2], neg[0], neg[1], neg[2], 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			d := mjtpAdd3(mjtpScale3(u, math.Cos(ang)), mjtpScale3(v, math.Sin(ang)))
			pt := mjtpAdd3(p0, mjtpScale3(d, profile[0].r))
			ring[i] = m.addVertex(pt[0], pt[1], pt[2], neg[0], neg[1], neg[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}
	last := profile[len(profile)-1]
	if capTop && last.r > 1e-9 {
		p1 := mjtpAdd3(origin, mjtpScale3(axis, last.y))
		cIdx := m.addVertex(p1[0], p1[1], p1[2], axis[0], axis[1], axis[2], 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			d := mjtpAdd3(mjtpScale3(u, math.Cos(ang)), mjtpScale3(v, math.Sin(ang)))
			pt := mjtpAdd3(p1, mjtpScale3(d, last.r))
			ring[i] = m.addVertex(pt[0], pt[1], pt[2], axis[0], axis[1], axis[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

func mjtpAddTube(m *mjtpSubmesh, pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	n := len(pts)
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		switch {
		case i == 0:
			d = mjtpSub3(pts[1], pts[0])
		case i == n-1:
			d = mjtpSub3(pts[n-1], pts[n-2])
		default:
			d = mjtpSub3(pts[i+1], pts[i-1])
		}
		tx, ty, tz := mjtpNormalize3(d[0], d[1], d[2])
		tangents[i] = [3]float64{tx, ty, tz}
	}

	us := make([][3]float64, n)
	vs := make([][3]float64, n)
	us[0], vs[0] = mjtpBasis(tangents[0])
	for i := 1; i < n; i++ {
		t := tangents[i]
		// Parallel transport previous U onto plane perpendicular to t.
		dot := mjtpDot3(us[i-1], t)
		proj := mjtpSub3(us[i-1], mjtpScale3(t, dot))
		if mjtpLen3(proj) < 1e-6 {
			us[i], vs[i] = mjtpBasis(t)
		} else {
			ux, uy, uz := mjtpNormalize3(proj[0], proj[1], proj[2])
			us[i] = [3]float64{ux, uy, uz}
			c := mjtpCross3(t, us[i])
			vx, vy, vz := mjtpNormalize3(c[0], c[1], c[2])
			vs[i] = [3]float64{vx, vy, vz}
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		rings[i] = make([]uint32, segs)
		vf := float64(i) / float64(n-1)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			d := mjtpAdd3(mjtpScale3(us[i], math.Cos(ang)), mjtpScale3(vs[i], math.Sin(ang)))
			pt := mjtpAdd3(pts[i], mjtpScale3(d, radius))
			rings[i][j] = m.addVertex(pt[0], pt[1], pt[2], d[0], d[1], d[2], float64(j)/float64(segs), vf)
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(rings[i][j], rings[i][nj], rings[i+1][nj])
			m.addTri(rings[i][j], rings[i+1][nj], rings[i+1][j])
		}
	}

	if capEnds {
		neg := mjtpScale3(tangents[0], -1)
		c0 := m.addVertex(pts[0][0], pts[0][1], pts[0][2], neg[0], neg[1], neg[2], 0.5, 0.5)
		r0 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			d := mjtpAdd3(mjtpScale3(us[0], math.Cos(ang)), mjtpScale3(vs[0], math.Sin(ang)))
			pt := mjtpAdd3(pts[0], mjtpScale3(d, radius))
			r0[j] = m.addVertex(pt[0], pt[1], pt[2], neg[0], neg[1], neg[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, r0[(j+1)%segs], r0[j])
		}

		tEnd := tangents[n-1]
		c1 := m.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], tEnd[0], tEnd[1], tEnd[2], 0.5, 0.5)
		r1 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			d := mjtpAdd3(mjtpScale3(us[n-1], math.Cos(ang)), mjtpScale3(vs[n-1], math.Sin(ang)))
			pt := mjtpAdd3(pts[n-1], mjtpScale3(d, radius))
			r1[j] = m.addVertex(pt[0], pt[1], pt[2], tEnd[0], tEnd[1], tEnd[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, r1[j], r1[(j+1)%segs])
		}
	}
}

func mjtpAddTorus(m *mjtpSubmesh, center, axisDir [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax, ay, az := mjtpNormalize3(axisDir[0], axisDir[1], axisDir[2])
	axis := [3]float64{ax, ay, az}
	u, v := mjtpBasis(axis)

	rings := make([][]uint32, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majSegs)
		radDir := mjtpAdd3(mjtpScale3(u, math.Cos(theta)), mjtpScale3(v, math.Sin(theta)))
		ringCenter := mjtpAdd3(center, mjtpScale3(radDir, majorR))
		rings[i] = make([]uint32, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minSegs)
			nDir := mjtpAdd3(mjtpScale3(radDir, math.Cos(phi)), mjtpScale3(axis, math.Sin(phi)))
			pt := mjtpAdd3(ringCenter, mjtpScale3(nDir, minorR))
			rings[i][j] = m.addVertex(pt[0], pt[1], pt[2], nDir[0], nDir[1], nDir[2], float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			m.addTri(rings[i][j], rings[ni][j], rings[ni][nj])
			m.addTri(rings[i][j], rings[ni][nj], rings[i][nj])
		}
	}
}

// --- Math, Color, RNG, and File Helpers ---

func mjtpBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mjtpDot3(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	c1 := mjtpCross3(ref, axis)
	ux, uy, uz := mjtpNormalize3(c1[0], c1[1], c1[2])
	u := [3]float64{ux, uy, uz}
	c2 := mjtpCross3(axis, u)
	vx, vy, vz := mjtpNormalize3(c2[0], c2[1], c2[2])
	return u, [3]float64{vx, vy, vz}
}

func mjtpAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mjtpSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mjtpScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mjtpDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mjtpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mjtpLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mjtpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mjtpHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mjtpSRGBToLinear(float64(r) / 255.0),
		mjtpSRGBToLinear(float64(g) / 255.0),
		mjtpSRGBToLinear(float64(b) / 255.0),
	}
}

func mjtpSRGBToLinear(c float64) float64 {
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

func mjtpVec4(c [3]float64, w float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: w}
}

func mjtpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mjtpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mjtpCleanZero(v[0]), mjtpCleanZero(v[1]), mjtpCleanZero(v[2])}
}

type mjtpRNG struct {
	state uint64
}

func mjtpNewRNG(seed int64) *mjtpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mjtpRNG{state: s}
}

func (r *mjtpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mjtpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mjtpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshjetpack-*.tmp")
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
