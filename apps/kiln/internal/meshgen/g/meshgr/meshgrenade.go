package meshgr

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
	mgrnDefaultPreset = "pineapple"
	mgrnDefaultScale  = 1.0
	mgrnDefaultCount  = 1
	mgrnDefaultSeed   = int64(1)
	mgrnMinCount      = 1
	mgrnMaxCount      = 6
)

var MeshgrenadeCommand = &clikit.Command{
	Name:    "meshgrenade",
	Summary: "Generate procedural hand grenade, frag, smoke, flashbang, stick, and sci-fi EMP grenade prop GLBs (pineapple, frag, smoke, flashbang, stick, scifi)",
	Define:  mgrnDefine,
}

type mgrnOptions struct {
	Preset string
	Finish string
	Scale  float64
	Count  int
	Crate  bool
	Pin    bool
	Seed   int64
}

type mgrnReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Count     int        `json:"count"`
	Crate     bool       `json:"crate"`
	Pin       bool       `json:"pin"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrnResult struct {
	clikit.Result
	mgrnReport
}

func mgrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		count   int
		crate   bool
		pin     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgrnDefaultPreset, "grenade `style`: pineapple, frag, smoke, flashbang, stick, or scifi")
	fs.Float64Var(&scale, "scale", mgrnDefaultScale, "uniform prop `scale` multiplier (> 0)")
	fs.IntVar(&count, "count", mgrnDefaultCount, "number of grenades arranged in a cluster or tray (1..6)")
	fs.BoolVar(&crate, "crate", false, "include an open wooden/metal ordnance box holding the grenades")
	fs.BoolVar(&pin, "pin", true, "include safety pull ring and cotter pin assembly")
	fs.StringVar(&finish, "finish", "", "surface `finish`: olive, tan, black, smoke, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgrnDefaultSeed, "deterministic PRNG `seed` for cluster yaw and placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grenade takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grenade needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mgrnValidPreset(preset) {
			return clikit.Usagef("-style must be pineapple, frag, smoke, flashbang, stick, or scifi, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mgrnValidFinish(finish) {
			return clikit.Usagef("-finish must be olive, tan, black, smoke, or scifi, got %q", finish)
		}

		if !mgrnIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if count < mgrnMinCount || count > mgrnMaxCount {
			return clikit.Usagef("-count must be in [%d, %d], got %d", mgrnMinCount, mgrnMaxCount, count)
		}

		opts := mgrnOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Count:  count,
			Crate:  crate,
			Pin:    pin,
			Seed:   seed,
		}

		rep, err := mgrnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgrenade"},
			mgrnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, count=%d, crate=%t, pin=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Count, rep.Crate, rep.Pin, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgrnValidPreset(p string) bool {
	switch p {
	case "pineapple", "frag", "smoke", "flashbang", "stick", "scifi":
		return true
	default:
		return false
	}
}

func mgrnValidFinish(f string) bool {
	switch f {
	case "olive", "tan", "black", "smoke", "scifi":
		return true
	default:
		return false
	}
}

func mgrnDefaultFinishForPreset(preset string) string {
	switch preset {
	case "smoke":
		return "smoke"
	case "flashbang":
		return "black"
	case "scifi":
		return "scifi"
	default:
		return "olive"
	}
}

type mgrnPalette struct {
	bodyColor     [3]float64
	bodyRough     float32
	bodyMetal     float32
	bandColor     [3]float64
	fuseColor     [3]float64
	ringColor     [3]float64
	woodColor     [3]float64
	coreColor     [3]float64
	crateMetColor [3]float64
}

func mgrnResolvePalette(preset, finish string) mgrnPalette {
	p := mgrnPalette{
		bodyColor:     mgrnSRGB(0.24, 0.30, 0.18), // olive drab
		bodyRough:     0.58,
		bodyMetal:     0.32,
		bandColor:     mgrnSRGB(0.86, 0.72, 0.12), // ordnance yellow
		fuseColor:     mgrnSRGB(0.32, 0.34, 0.33), // anodized gunmetal
		ringColor:     mgrnSRGB(0.76, 0.78, 0.80), // brushed steel
		woodColor:     mgrnSRGB(0.46, 0.32, 0.19), // oiled hardwood
		coreColor:     mgrnSRGB(0.14, 0.82, 0.98), // plasma cyan
		crateMetColor: mgrnSRGB(0.22, 0.25, 0.21), // dark painted crate hardware
	}

	switch finish {
	case "tan":
		p.bodyColor = mgrnSRGB(0.62, 0.54, 0.38)
		p.bandColor = mgrnSRGB(0.84, 0.26, 0.16)
		p.fuseColor = mgrnSRGB(0.42, 0.38, 0.31)
		p.crateMetColor = mgrnSRGB(0.34, 0.30, 0.23)
	case "black":
		p.bodyColor = mgrnSRGB(0.14, 0.15, 0.16)
		p.bodyRough = 0.44
		p.bodyMetal = 0.55
		p.bandColor = mgrnSRGB(0.16, 0.52, 0.88)
		p.fuseColor = mgrnSRGB(0.26, 0.28, 0.30)
		p.crateMetColor = mgrnSRGB(0.12, 0.13, 0.15)
	case "smoke":
		p.bodyColor = mgrnSRGB(0.40, 0.44, 0.38)
		p.bodyRough = 0.50
		p.bodyMetal = 0.38
		p.bandColor = mgrnSRGB(0.82, 0.18, 0.16)
		p.fuseColor = mgrnSRGB(0.36, 0.38, 0.37)
	case "scifi":
		p.bodyColor = mgrnSRGB(0.16, 0.19, 0.24)
		p.bodyRough = 0.32
		p.bodyMetal = 0.78
		p.bandColor = mgrnSRGB(0.12, 0.74, 0.94)
		p.fuseColor = mgrnSRGB(0.30, 0.35, 0.42)
		p.coreColor = mgrnSRGB(0.14, 0.86, 1.00)
		p.crateMetColor = mgrnSRGB(0.20, 0.24, 0.30)
	}

	if preset == "stick" && finish == "olive" {
		p.bodyColor = mgrnSRGB(0.27, 0.31, 0.26) // feldgrau steel head
		p.bandColor = mgrnSRGB(0.76, 0.20, 0.16) // red stencil band
		p.woodColor = mgrnSRGB(0.54, 0.38, 0.22) // turned beechwood handle
	}

	return p
}

func mgrnSRGB(r, g, b float64) [3]float64 {
	return [3]float64{mgrnSRGBToLinear(r), mgrnSRGBToLinear(g), mgrnSRGBToLinear(b)}
}

func mgrnSRGBToLinear(c float64) float64 {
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

type mgrnMatBuckets struct {
	body       *mgrnSubmesh
	band       *mgrnSubmesh
	fuse       *mgrnSubmesh
	ring       *mgrnSubmesh
	wood       *mgrnSubmesh
	core       *mgrnSubmesh
	crateMetal *mgrnSubmesh
}

func mgrnNewMatBuckets() *mgrnMatBuckets {
	return &mgrnMatBuckets{
		body:       &mgrnSubmesh{},
		band:       &mgrnSubmesh{},
		fuse:       &mgrnSubmesh{},
		ring:       &mgrnSubmesh{},
		wood:       &mgrnSubmesh{},
		core:       &mgrnSubmesh{},
		crateMetal: &mgrnSubmesh{},
	}
}

func (b *mgrnMatBuckets) all() []*mgrnSubmesh {
	return []*mgrnSubmesh{b.body, b.band, b.fuse, b.ring, b.wood, b.core, b.crateMetal}
}

func mgrnPresetFootprint(preset string) (radius, height float64) {
	switch preset {
	case "frag":
		return 0.036, 0.095
	case "smoke":
		return 0.036, 0.148
	case "flashbang":
		return 0.032, 0.138
	case "stick":
		return 0.038, 0.355
	case "scifi":
		return 0.044, 0.118
	default: // pineapple
		return 0.036, 0.115
	}
}

func mgrnBuild(opts mgrnOptions) (*scenemodel.Built, mgrnReport, error) {
	if !mgrnValidPreset(opts.Preset) {
		return nil, mgrnReport{}, fmt.Errorf("gen mesh grenade: invalid style %q", opts.Preset)
	}
	if !mgrnIsFinite(opts.Scale) || opts.Scale <= 0 {
		return nil, mgrnReport{}, fmt.Errorf("gen mesh grenade: invalid scale %v", opts.Scale)
	}
	if opts.Count < mgrnMinCount || opts.Count > mgrnMaxCount {
		return nil, mgrnReport{}, fmt.Errorf("gen mesh grenade: count must be in [%d, %d], got %d", mgrnMinCount, mgrnMaxCount, opts.Count)
	}

	finish := opts.Finish
	if finish == "" {
		finish = mgrnDefaultFinishForPreset(opts.Preset)
	}
	if !mgrnValidFinish(finish) {
		return nil, mgrnReport{}, fmt.Errorf("gen mesh grenade: invalid finish %q", finish)
	}

	rng := mgrnNewRNG(opts.Seed)
	mats := mgrnNewMatBuckets()
	baseR, baseH := mgrnPresetFootprint(opts.Preset)

	type mgrnPlacement struct {
		x, y, z float64
		yaw     float64
	}

	placements := make([]mgrnPlacement, opts.Count)
	if opts.Crate {
		cols, rows := mgrnGridDims(opts.Count)
		cellStep := baseR*2.45 + 0.016
		floorY := 0.016
		idx := 0
		for r := 0; r < rows && idx < opts.Count; r++ {
			for c := 0; c < cols && idx < opts.Count; c++ {
				px := (float64(c) - float64(cols-1)*0.5) * cellStep
				pz := (float64(r) - float64(rows-1)*0.5) * cellStep
				yaw := (rng.float64() - 0.5) * 0.32
				placements[idx] = mgrnPlacement{x: px, y: floorY, z: pz, yaw: yaw}
				idx++
			}
		}
		mgrnBuildCrate(mats, opts.Scale, cols, rows, cellStep, baseH, floorY, opts.Preset == "scifi" || finish == "scifi")
	} else {
		spacing := baseR*2.35 + 0.014
		if opts.Count == 1 {
			placements[0] = mgrnPlacement{x: 0, y: 0, z: 0, yaw: 0}
		} else {
			cols, rows := mgrnGridDims(opts.Count)
			idx := 0
			for r := 0; r < rows && idx < opts.Count; r++ {
				rowCols := cols
				if r == rows-1 && opts.Count%cols != 0 {
					rowCols = opts.Count % cols
				}
				for c := 0; c < rowCols && idx < opts.Count; c++ {
					px := (float64(c) - float64(rowCols-1)*0.5) * spacing
					pz := (float64(r) - float64(rows-1)*0.5) * spacing
					px += (rng.float64() - 0.5) * spacing * 0.14
					pz += (rng.float64() - 0.5) * spacing * 0.14
					yaw := rng.float64() * 2 * math.Pi
					placements[idx] = mgrnPlacement{x: px, y: 0, z: pz, yaw: yaw}
					idx++
				}
			}
		}
	}

	for _, pl := range placements {
		xf := mgrnXform{
			tx:    pl.x * opts.Scale,
			ty:    pl.y * opts.Scale,
			tz:    pl.z * opts.Scale,
			yaw:   pl.yaw,
			scale: opts.Scale,
		}
		switch opts.Preset {
		case "pineapple":
			mgrnBuildPineapple(mats, xf, opts.Pin)
		case "frag":
			mgrnBuildFrag(mats, xf, opts.Pin)
		case "smoke":
			mgrnBuildSmoke(mats, xf, opts.Pin)
		case "flashbang":
			mgrnBuildFlashbang(mats, xf, opts.Pin)
		case "stick":
			mgrnBuildStick(mats, xf, opts.Pin)
		case "scifi":
			mgrnBuildSciFi(mats, xf, opts.Pin)
		}
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if mgrnIsFinite(minY) && minY != 0 {
		shift := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mgrnResolvePalette(opts.Preset, finish)
	matDefs := []struct {
		sub *mgrnSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "grenade_body",
				BaseColor: math3d.Vec4{X: float32(pal.bodyColor[0]), Y: float32(pal.bodyColor[1]), Z: float32(pal.bodyColor[2]), W: 1},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: mats.band,
			mat: scenemodel.Material{
				Name:        "grenade_band",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.bandColor[0]), Y: float32(pal.bandColor[1]), Z: float32(pal.bandColor[2]), W: 1},
				Roughness:   0.45,
				Metallic:    0.08,
			},
		},
		{
			sub: mats.fuse,
			mat: scenemodel.Material{
				Name:      "grenade_fuse",
				BaseColor: math3d.Vec4{X: float32(pal.fuseColor[0]), Y: float32(pal.fuseColor[1]), Z: float32(pal.fuseColor[2]), W: 1},
				Roughness: 0.34,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.ring,
			mat: scenemodel.Material{
				Name:      "grenade_ring",
				BaseColor: math3d.Vec4{X: float32(pal.ringColor[0]), Y: float32(pal.ringColor[1]), Z: float32(pal.ringColor[2]), W: 1},
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "grenade_wood",
				BaseColor: math3d.Vec4{X: float32(pal.woodColor[0]), Y: float32(pal.woodColor[1]), Z: float32(pal.woodColor[2]), W: 1},
				Roughness: 0.72,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.core,
			mat: scenemodel.Material{
				Name:      "grenade_core",
				BaseColor: math3d.Vec4{X: float32(pal.coreColor[0]), Y: float32(pal.coreColor[1]), Z: float32(pal.coreColor[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(pal.coreColor[0] * 1.8), Y: float32(pal.coreColor[1] * 1.8), Z: float32(pal.coreColor[2] * 1.8)},
				Roughness: 0.18,
				Metallic:  0.10,
			},
		},
		{
			sub: mats.crateMetal,
			mat: scenemodel.Material{
				Name:      "grenade_crate_metal",
				BaseColor: math3d.Vec4{X: float32(pal.crateMetColor[0]), Y: float32(pal.crateMetColor[1]), Z: float32(pal.crateMetColor[2]), W: 1},
				Roughness: 0.42,
				Metallic:  0.72,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("grenade")
	if err := root.AddChild(node); err != nil {
		return nil, mgrnReport{}, fmt.Errorf("gen mesh grenade: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grenade": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "grenade",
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

	rep := mgrnReport{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Count:     opts.Count,
		Crate:     opts.Crate,
		Pin:       opts.Pin,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mgrnCleanVec3(bMin),
		BoundsMax: mgrnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrnWriteGLB(outPath string, opts mgrnOptions) (mgrnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrnReport{}, errors.New("gen mesh grenade: output path is required")
	}
	built, rep, err := mgrnBuild(opts)
	if err != nil {
		return mgrnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrnReport{}, fmt.Errorf("gen mesh grenade: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrnReport{}, fmt.Errorf("gen mesh grenade: mkdir: %w", err)
	}
	if err := mgrnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrnReport{}, fmt.Errorf("gen mesh grenade: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgrnGridDims(count int) (cols, rows int) {
	switch count {
	case 1:
		return 1, 1
	case 2:
		return 2, 1
	case 3:
		return 3, 1
	case 4:
		return 2, 2
	default: // 5 or 6
		return 3, 2
	}
}

// mgrnBuildPineapple builds a classic cast-iron segmented Mk2 pineapple fragmentation grenade.
func mgrnBuildPineapple(mats *mgrnMatBuckets, xf mgrnXform, withPin bool) {
	// Recessed inner cast-iron ovoid core (so grooves have dark depth).
	coreProfile := [][2]float64{
		{0.015, 0.000},
		{0.022, 0.006},
		{0.027, 0.018},
		{0.029, 0.036},
		{0.028, 0.054},
		{0.024, 0.069},
		{0.018, 0.079},
		{0.013, 0.084},
	}
	mgrnAddLathe(mats.body, xf, coreProfile, 20, true, true)

	// Bottom filling plug.
	mgrnAddCylinder(mats.fuse, xf, 0, 0.000, 0, 0.009, 0.009, 0.003, 12, true, true)

	// Segmented cast-iron pineapple blocks (5 rows x 10 radial columns).
	rows := 5
	cols := 10
	yStart := 0.010
	yEnd := 0.074
	rowH := (yEnd - yStart) / float64(rows)
	for r := 0; r < rows; r++ {
		yc := yStart + (float64(r)+0.5)*rowH
		// Ovoid radius envelope for the raised pineapple bumps.
		t := (yc - 0.042) / 0.038
		envR := 0.0295 * math.Sqrt(math.Max(0.18, 1.0-0.58*t*t))
		blockW := 2 * math.Pi * envR / float64(cols) * 0.74
		blockH := rowH * 0.76
		blockD := 0.0075
		for c := 0; c < cols; c++ {
			ang := (float64(c) + 0.5) * 2 * math.Pi / float64(cols)
			bx := math.Cos(ang) * (envR + 0.0012)
			bz := math.Sin(ang) * (envR + 0.0012)
			// Tilt slightly to follow ovoid slope.
			pitch := t * 0.36
			mgrnAddRotatedBox(mats.body, xf, bx, yc, bz, blockD, blockH, blockW, 0, -ang, pitch)
		}
	}

	// Yellow ordnance identification band around upper shoulder.
	bandProfile := [][2]float64{
		{0.0228, 0.072},
		{0.0235, 0.074},
		{0.0205, 0.079},
		{0.0188, 0.081},
	}
	mgrnAddLathe(mats.band, xf, bandProfile, 20, false, false)

	// Threaded fuse neck, striker housing, curved safety spoon, and optional pull ring.
	mgrnAddFuseAssembly(mats, xf, 0.083, 0.011, 0.034, 0.040, withPin)
}

// mgrnBuildFrag builds a modern smooth spherical M67 baseball fragmentation grenade.
func mgrnBuildFrag(mats *mgrnMatBuckets, xf mgrnXform, withPin bool) {
	// Spherical body centered at y=0.036, radius 0.034, with flat bottom pad.
	const rings = 16
	const rSphere = 0.034
	const cy = 0.035
	profile := make([][2]float64, 0, rings+4)
	profile = append(profile, [2]float64{0.012, 0.000})
	for i := 1; i <= rings; i++ {
		phi := -math.Pi*0.44 + (float64(i)/float64(rings))*math.Pi*0.86
		r := rSphere * math.Cos(phi)
		y := cy + rSphere*math.Sin(phi)
		if y < 0.001 {
			y = 0.001
		}
		profile = append(profile, [2]float64{r, y})
	}
	profile = append(profile, [2]float64{0.012, 0.069})
	mgrnAddLathe(mats.body, xf, profile, 24, true, true)

	// Subtle equatorial weld seam ridge.
	seamProfile := [][2]float64{
		{rSphere + 0.0004, cy - 0.0015},
		{rSphere + 0.0011, cy},
		{rSphere + 0.0004, cy + 0.0015},
	}
	mgrnAddLathe(mats.body, xf, seamProfile, 24, false, false)

	// Yellow stencil identification band on upper hemisphere.
	bandProfile := [][2]float64{
		{0.0298, 0.052},
		{0.0306, 0.053},
		{0.0268, 0.059},
		{0.0258, 0.060},
	}
	mgrnAddLathe(mats.band, xf, bandProfile, 24, false, false)

	// Compact M213 fuse neck, striker housing, curved spoon, and optional pull ring.
	mgrnAddFuseAssembly(mats, xf, 0.068, 0.010, 0.036, 0.032, withPin)
}

// mgrnBuildSmoke builds a cylindrical sheet-metal smoke canister (M18 style).
func mgrnBuildSmoke(mats *mgrnMatBuckets, xf mgrnXform, withPin bool) {
	const rBody = 0.0315
	const hBody = 0.116

	// Cylindrical sheet-metal body with crimped top and bottom rim beads.
	bodyProfile := [][2]float64{
		{rBody - 0.001, 0.000},
		{rBody + 0.0018, 0.002},
		{rBody + 0.0018, 0.006},
		{rBody, 0.008},
		{rBody, hBody - 0.008},
		{rBody + 0.0018, hBody - 0.006},
		{rBody + 0.0018, hBody - 0.001},
		{rBody - 0.002, hBody},
	}
	mgrnAddLathe(mats.body, xf, bodyProfile, 24, true, true)

	// Wide painted color identification band around upper canister.
	bandProfile := [][2]float64{
		{rBody + 0.0008, hBody - 0.034},
		{rBody + 0.0008, hBody - 0.014},
	}
	mgrnAddLathe(mats.band, xf, bandProfile, 24, false, false)

	// Top emission vent holes (4 raised vent collars + dark recessed interiors).
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * math.Pi * 0.5
		vx := math.Cos(ang) * 0.020
		vz := math.Sin(ang) * 0.020
		mgrnAddCylinder(mats.fuse, xf, vx, hBody-0.001, vz, 0.0052, 0.0052, 0.0032, 12, false, true)
		mgrnAddCylinder(mats.crateMetal, xf, vx, hBody+0.0018, vz, 0.0036, 0.0036, 0.0012, 12, false, true)
	}

	// Central fuse head, spoon lever, and optional pull ring.
	mgrnAddFuseAssembly(mats, xf, hBody-0.001, 0.010, rBody+0.0035, 0.068, withPin)
}

// mgrnBuildFlashbang builds a tactical perforated-sleeve stun/flashbang grenade.
func mgrnBuildFlashbang(mats *mgrnMatBuckets, xf mgrnXform, withPin bool) {
	const rOuter = 0.026
	const rCore = 0.021
	const hBody = 0.110

	// Inner dark steel blast core visible through the perforated outer sleeve.
	mgrnAddCylinder(mats.crateMetal, xf, 0, 0.014, 0, rCore, rCore, hBody-0.028, 18, true, true)

	// Bottom and top tactical end caps with knurled-style stepped lips.
	botCap := [][2]float64{
		{rOuter - 0.002, 0.000},
		{rOuter + 0.001, 0.003},
		{rOuter + 0.001, 0.016},
		{rOuter - 0.001, 0.018},
	}
	mgrnAddLathe(mats.body, xf, botCap, 20, true, true)

	topCap := [][2]float64{
		{rOuter - 0.001, hBody - 0.018},
		{rOuter + 0.001, hBody - 0.016},
		{rOuter + 0.001, hBody - 0.003},
		{rOuter - 0.002, hBody},
	}
	mgrnAddLathe(mats.body, xf, topCap, 20, true, true)

	// Perforated hexagonal-port outer sleeve: 6 vertical ribs + 3 horizontal collar rings.
	const ribs = 6
	for i := 0; i < ribs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(ribs)
		rx := math.Cos(ang) * (rOuter - 0.0015)
		rz := math.Sin(ang) * (rOuter - 0.0015)
		mgrnAddRotatedBox(mats.body, xf, rx, hBody*0.5, rz, 0.005, hBody-0.032, 0.0085, 0, -ang, 0)
	}
	for _, yRing := range []float64{0.034, 0.055, 0.076} {
		ringProf := [][2]float64{
			{rOuter - 0.002, yRing - 0.004},
			{rOuter + 0.0006, yRing - 0.003},
			{rOuter + 0.0006, yRing + 0.003},
			{rOuter - 0.002, yRing + 0.004},
		}
		mgrnAddLatheFlat(mats.body, xf, ringProf, 6, false, false)
	}

	// Tactical blue/ordnance identification band around upper cap.
	bandProfile := [][2]float64{
		{rOuter + 0.0016, hBody - 0.015},
		{rOuter + 0.0016, hBody - 0.008},
	}
	mgrnAddLathe(mats.band, xf, bandProfile, 20, false, false)

	// Top fuse assembly, spoon lever, and optional pull ring.
	mgrnAddFuseAssembly(mats, xf, hBody-0.001, 0.0095, rOuter+0.004, 0.062, withPin)
}

// mgrnBuildStick builds a historical WW2 wooden-handled stick grenade (Stielhandgranate).
func mgrnBuildStick(mats *mgrnMatBuckets, xf mgrnXform, withPin bool) {
	// Threaded metal screw-cap base at y=0.
	capProfile := [][2]float64{
		{0.014, 0.000},
		{0.016, 0.003},
		{0.016, 0.022},
		{0.015, 0.025},
	}
	mgrnAddLathe(mats.fuse, xf, capProfile, 18, true, true)

	// Turned hardwood handle with ergonomic grip swell.
	handleProfile := [][2]float64{
		{0.0145, 0.024},
		{0.0155, 0.060},
		{0.0165, 0.115},
		{0.0150, 0.185},
		{0.0135, 0.245},
		{0.0150, 0.268},
	}
	mgrnAddLathe(mats.wood, xf, handleProfile, 18, true, true)

	// Metal collar joining handle to cylindrical warhead.
	mgrnAddCylinder(mats.fuse, xf, 0, 0.264, 0, 0.017, 0.022, 0.014, 18, true, true)

	// Cylindrical sheet-metal explosive warhead with rolled top and bottom rims.
	headProfile := [][2]float64{
		{0.032, 0.276},
		{0.0355, 0.278},
		{0.0355, 0.282},
		{0.034, 0.284},
		{0.034, 0.344},
		{0.0355, 0.346},
		{0.0355, 0.351},
		{0.032, 0.354},
	}
	mgrnAddLathe(mats.body, xf, headProfile, 22, true, true)

	// Identification band around warhead.
	bandProfile := [][2]float64{
		{0.0347, 0.326},
		{0.0347, 0.337},
	}
	mgrnAddLathe(mats.band, xf, bandProfile, 22, false, false)

	// Side-mounted metal belt clip on the warhead.
	mgrnAddBox(mats.ring, xf, 0.037, 0.312, 0, 0.004, 0.048, 0.011)
	mgrnAddBox(mats.ring, xf, 0.041, 0.292, 0, 0.004, 0.032, 0.010)
	mgrnAddBox(mats.ring, xf, 0.039, 0.334, 0, 0.007, 0.005, 0.011)

	// Optional safety pull ring at the screw-cap base.
	if withPin {
		mgrnAddCylinder(mats.ring, xf, 0, 0.004, 0.016, 0.0025, 0.0025, 0.008, 8, true, true)
		mgrnAddTorus(mats.ring, xf, [3]float64{0, 0.012, 0.026}, [3]float64{0, 1, 0}, 0.011, 0.0018, 16, 8)
	}
}

// mgrnBuildSciFi builds a futuristic faceted hexagonal EMP/plasma orb grenade.
func mgrnBuildSciFi(mats *mgrnMatBuckets, xf mgrnXform, withPin bool) {
	// Lower faceted hexagonal armor shell.
	lowerShell := [][2]float64{
		{0.018, 0.000},
		{0.032, 0.010},
		{0.040, 0.026},
		{0.040, 0.045},
		{0.034, 0.048},
	}
	mgrnAddLatheFlat(mats.body, xf, lowerShell, 6, true, true)

	// Upper faceted hexagonal armor shell.
	upperShell := [][2]float64{
		{0.034, 0.064},
		{0.040, 0.067},
		{0.040, 0.086},
		{0.032, 0.102},
		{0.018, 0.110},
	}
	mgrnAddLatheFlat(mats.body, xf, upperShell, 6, true, true)

	// Glowing emissive plasma/EMP core ring between shell halves.
	coreProfile := [][2]float64{
		{0.033, 0.047},
		{0.037, 0.051},
		{0.037, 0.061},
		{0.033, 0.065},
	}
	mgrnAddLathe(mats.core, xf, coreProfile, 24, true, true)

	// Top emitter ring & arming cap.
	mgrnAddCylinder(mats.fuse, xf, 0, 0.109, 0, 0.016, 0.013, 0.008, 6, true, true)
	mgrnAddTorus(mats.core, xf, [3]float64{0, 0.114, 0}, [3]float64{0, 1, 0}, 0.012, 0.0020, 18, 8)

	// 6 magnetic clamp ribs gripping the hexagonal body vertically.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		rx := math.Cos(ang) * 0.0405
		rz := math.Sin(ang) * 0.0405
		mgrnAddRotatedBox(mats.fuse, xf, rx, 0.056, rz, 0.006, 0.056, 0.0075, 0, -ang, 0)
		// Small glowing status indicator strip on alternating ribs.
		if i%2 == 0 {
			ix := math.Cos(ang) * 0.0436
			iz := math.Sin(ang) * 0.0436
			mgrnAddRotatedBox(mats.core, xf, ix, 0.056, iz, 0.0018, 0.018, 0.0032, 0, -ang, 0)
		}
	}

	// Accent identification collar around upper bevel.
	bandProfile := [][2]float64{
		{0.0345, 0.092},
		{0.0315, 0.098},
	}
	mgrnAddLatheFlat(mats.band, xf, bandProfile, 6, false, false)

	// Optional sci-fi arming pin and pull ring.
	if withPin {
		mgrnAddOrientedCylinder(mats.ring, xf, [3]float64{-0.015, 0.113, 0}, [3]float64{0.018, 0.113, 0}, 0.0016, 8, true)
		mgrnAddTorus(mats.ring, xf, [3]float64{0.028, 0.113, 0}, [3]float64{0, 0, 1}, 0.010, 0.0018, 16, 8)
	}
}

// mgrnAddFuseAssembly adds the shared threaded fuse neck, striker head, curved safety spoon lever, and optional pull ring.
func mgrnAddFuseAssembly(mats *mgrnMatBuckets, xf mgrnXform, baseY, neckR, bodyR, spoonLen float64, withPin bool) {
	// Threaded fuse neck.
	neckProfile := [][2]float64{
		{neckR * 1.15, baseY},
		{neckR * 1.15, baseY + 0.005},
		{neckR, baseY + 0.006},
		{neckR, baseY + 0.016},
		{neckR * 1.08, baseY + 0.017},
		{neckR * 1.08, baseY + 0.026},
		{neckR * 0.88, baseY + 0.029},
	}
	mgrnAddLathe(mats.fuse, xf, neckProfile, 16, true, true)

	// Side striker housing boss on +X side.
	headY := baseY + 0.022
	mgrnAddBox(mats.fuse, xf, neckR*0.95, headY, 0, neckR*1.2, 0.011, 0.012)

	// Curved safety spoon lever arching over fuse top and hugging the +X side of the body.
	topY := baseY + 0.031
	spoonPts := [][3]float64{
		{-neckR * 0.65, topY - 0.002, 0},
		{0.0, topY + 0.001, 0},
		{neckR * 1.15, topY - 0.001, 0},
		{bodyR + 0.005, baseY + 0.010, 0},
		{bodyR + 0.007, baseY - spoonLen*0.35, 0},
		{bodyR + 0.005, baseY - spoonLen*0.75, 0},
		{bodyR + 0.002, baseY - spoonLen, 0},
	}
	mgrnAddCurvedStrip(mats.fuse, xf, spoonPts, 0.012, 0.0026)

	// Optional cotter pin and brushed steel pull ring on -X side.
	if withPin {
		pinY := baseY + 0.021
		mgrnAddOrientedCylinder(mats.ring, xf, [3]float64{-neckR * 1.55, pinY, 0}, [3]float64{neckR * 1.55, pinY, 0}, 0.0015, 8, true)
		mgrnAddTorus(mats.ring, xf, [3]float64{-neckR*1.55 - 0.013, pinY - 0.003, 0}, [3]float64{0, 0.25, 1}, 0.013, 0.0018, 20, 8)
	}
}

// mgrnBuildCrate builds an open wooden/metal ordnance box holding the grenades.
func mgrnBuildCrate(mats *mgrnMatBuckets, scale float64, cols, rows int, cellStep, grenadeH, floorY float64, sciFi bool) {
	xf := mgrnXform{scale: scale}

	innerW := float64(cols)*cellStep + 0.016
	innerD := float64(rows)*cellStep + 0.016
	wallT := 0.014
	wallH := math.Min(grenadeH*0.78, 0.145)
	if wallH < 0.068 {
		wallH = 0.068
	}
	outerW := innerW + 2*wallT
	outerD := innerD + 2*wallT

	crateMat := mats.wood
	if sciFi {
		crateMat = mats.crateMetal
	}

	// Floor plank.
	mgrnAddBox(crateMat, xf, 0, floorY*0.5, 0, outerW, floorY, outerD)
	// Bottom skids.
	skidH := 0.010
	mgrnAddBox(crateMat, xf, -outerW*0.36, -skidH*0.5, 0, 0.024, skidH, outerD)
	mgrnAddBox(crateMat, xf, outerW*0.36, -skidH*0.5, 0, 0.024, skidH, outerD)

	// Four perimeter walls.
	wallMidY := floorY + wallH*0.5
	mgrnAddBox(crateMat, xf, 0, wallMidY, outerD*0.5-wallT*0.5, outerW, wallH, wallT)  // front (+Z)
	mgrnAddBox(crateMat, xf, 0, wallMidY, -outerD*0.5+wallT*0.5, outerW, wallH, wallT) // back (-Z)
	mgrnAddBox(crateMat, xf, -outerW*0.5+wallT*0.5, wallMidY, 0, wallT, wallH, innerD) // left (-X)
	mgrnAddBox(crateMat, xf, outerW*0.5-wallT*0.5, wallMidY, 0, wallT, wallH, innerD)  // right (+X)

	// Internal cell dividers.
	divH := wallH * 0.62
	divMidY := floorY + divH*0.5
	for c := 1; c < cols; c++ {
		dx := -innerW*0.5 + 0.008 + float64(c)*cellStep
		mgrnAddBox(mats.crateMetal, xf, dx, divMidY, 0, 0.005, divH, innerD-0.004)
	}
	for r := 1; r < rows; r++ {
		dz := -innerD*0.5 + 0.008 + float64(r)*cellStep
		mgrnAddBox(mats.crateMetal, xf, 0, divMidY, dz, innerW-0.004, divH, 0.005)
	}

	// Corner metal reinforcement brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (outerW*0.5 - 0.003)
			cz := sz * (outerD*0.5 - 0.003)
			mgrnAddBox(mats.crateMetal, xf, cx, wallMidY, cz, 0.012, wallH+0.004, 0.012)
		}
	}

	// Front metal latch hasp.
	mgrnAddBox(mats.ring, xf, 0, floorY+wallH*0.65, outerD*0.5+0.004, 0.022, 0.024, 0.006)

	// Open hinged lid angled backward at ~105 degrees from closed.
	lidThick := 0.012
	hingeY := floorY + wallH
	hingeZ := -outerD * 0.5
	lidTilt := -1.82 // radians around X
	lidHalfD := outerD * 0.5
	lidCY := hingeY + math.Sin(-lidTilt)*lidHalfD
	lidCZ := hingeZ - math.Cos(-lidTilt)*lidHalfD
	mgrnAddRotatedBox(crateMat, xf, 0, lidCY, lidCZ, outerW+0.004, lidThick, outerD, lidTilt, 0, 0)

	// Two metal hinges along back edge.
	for _, hx := range []float64{-outerW * 0.30, outerW * 0.30} {
		mgrnAddBox(mats.ring, xf, hx, hingeY, hingeZ-0.003, 0.018, 0.014, 0.008)
	}
}

// --- Geometry primitives & math helpers (all prefixed mgrn) ---

type mgrnXform struct {
	tx, ty, tz float64
	yaw        float64
	scale      float64
}

func (xf mgrnXform) applyPos(x, y, z float64) (float64, float64, float64) {
	s := xf.scale
	if s == 0 {
		s = 1
	}
	cy := math.Cos(xf.yaw)
	sy := math.Sin(xf.yaw)
	rx := x*cy + z*sy
	rz := -x*sy + z*cy
	return rx*s + xf.tx, y*s + xf.ty, rz*s + xf.tz
}

func (xf mgrnXform) applyDir(nx, ny, nz float64) (float64, float64, float64) {
	cy := math.Cos(xf.yaw)
	sy := math.Sin(xf.yaw)
	rx := nx*cy + nz*sy
	rz := -nx*sy + nz*cy
	return mgrnNormalize3(rx, ny, rz)
}

type mgrnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrnSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgrnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrnSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mgrnAddBox(sub *mgrnSubmesh, xf mgrnXform, cx, cy, cz, sx, sy, sz float64) {
	mgrnAddRotatedBox(sub, xf, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mgrnAddRotatedBox(sub *mgrnSubmesh, xf mgrnXform, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rnx, rny, rnz := mgrnRotateXYZ(f.n[0], f.n[1], f.n[2], rotX, rotY, rotZ)
		wnx, wny, wnz := xf.applyDir(rnx, rny, rnz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			rx, ry, rz := mgrnRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rotX, rotY, rotZ)
			wx, wy, wz := xf.applyPos(cx+rx, cy+ry, cz+rz)
			idx[i] = sub.addVertex(wx, wy, wz, wnx, wny, wnz, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mgrnAddCylinder(sub *mgrnSubmesh, xf mgrnXform, cx, cy, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	localXF := xf
	ox, oy, oz := xf.applyPos(cx, cy, cz)
	localXF.tx, localXF.ty, localXF.tz = ox, oy, oz
	profile := [][2]float64{
		{rBottom, 0},
		{rTop, height},
	}
	mgrnAddLathe(sub, localXF, profile, segs, capBottom, capTop)
}

func mgrnAddLathe(sub *mgrnSubmesh, xf mgrnXform, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nPts := len(profile)
	ringNorm := make([][2]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal in (r, y) plane for upward profile is (+dy, -dr).
		l := math.Hypot(dy, dr)
		if l <= 1e-12 {
			ringNorm[i] = [2]float64{1, 0}
		} else {
			ringNorm[i] = [2]float64{dy / l, -dr / l}
		}
	}

	cols := segs + 1
	grid := make([]uint32, nPts*cols)
	for i := 0; i < nPts; i++ {
		r := profile[i][0]
		y := profile[i][1]
		nr := ringNorm[i][0]
		ny := ringNorm[i][1]
		vCoord := float64(i) / float64(nPts-1)
		for j := 0; j < cols; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			wx, wy, wz := xf.applyPos(r*ca, y, r*sa)
			wnx, wny, wnz := xf.applyDir(nr*ca, ny, nr*sa)
			grid[i*cols+j] = sub.addVertex(wx, wy, wz, wnx, wny, wnz, uCoord, vCoord)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			v00 := grid[i*cols+j]
			v10 := grid[i*cols+j+1]
			v01 := grid[(i+1)*cols+j]
			v11 := grid[(i+1)*cols+j+1]
			sub.addTri(v00, v01, v11)
			sub.addTri(v00, v11, v10)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		mgrnAddCap(sub, xf, profile[0][0], profile[0][1], segs, false)
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		mgrnAddCap(sub, xf, profile[nPts-1][0], profile[nPts-1][1], segs, true)
	}
}

func mgrnAddLatheFlat(sub *mgrnSubmesh, xf mgrnXform, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nPts := len(profile)
	for i := 0; i < nPts-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		dr := r1 - r0
		dy := y1 - y0
		l := math.Hypot(dy, dr)
		nr, ny := 1.0, 0.0
		if l > 1e-12 {
			nr, ny = dy/l, -dr/l
		}
		v0 := float64(i) / float64(nPts-1)
		v1 := float64(i+1) / float64(nPts-1)
		for j := 0; j < segs; j++ {
			a0 := float64(j) * 2 * math.Pi / float64(segs)
			a1 := float64(j+1) * 2 * math.Pi / float64(segs)
			am := 0.5 * (a0 + a1)
			wnx, wny, wnz := xf.applyDir(nr*math.Cos(am), ny, nr*math.Sin(am))

			p00x, p00y, p00z := xf.applyPos(r0*math.Cos(a0), y0, r0*math.Sin(a0))
			p10x, p10y, p10z := xf.applyPos(r0*math.Cos(a1), y0, r0*math.Sin(a1))
			p01x, p01y, p01z := xf.applyPos(r1*math.Cos(a0), y1, r1*math.Sin(a0))
			p11x, p11y, p11z := xf.applyPos(r1*math.Cos(a1), y1, r1*math.Sin(a1))

			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			i00 := sub.addVertex(p00x, p00y, p00z, wnx, wny, wnz, u0, v0)
			i10 := sub.addVertex(p10x, p10y, p10z, wnx, wny, wnz, u1, v0)
			i01 := sub.addVertex(p01x, p01y, p01z, wnx, wny, wnz, u0, v1)
			i11 := sub.addVertex(p11x, p11y, p11z, wnx, wny, wnz, u1, v1)
			sub.addTri(i00, i01, i11)
			sub.addTri(i00, i11, i10)
		}
	}
	if capBottom && profile[0][0] > 1e-6 {
		mgrnAddCap(sub, xf, profile[0][0], profile[0][1], segs, false)
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		mgrnAddCap(sub, xf, profile[nPts-1][0], profile[nPts-1][1], segs, true)
	}
}

func mgrnAddCap(sub *mgrnSubmesh, xf mgrnXform, r, y float64, segs int, top bool) {
	ny := -1.0
	if top {
		ny = 1.0
	}
	wnx, wny, wnz := xf.applyDir(0, ny, 0)
	cx, cy, cz := xf.applyPos(0, y, 0)
	centerIdx := sub.addVertex(cx, cy, cz, wnx, wny, wnz, 0.5, 0.5)
	ring := make([]uint32, segs)
	for j := 0; j < segs; j++ {
		ang := float64(j) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		wx, wy, wz := xf.applyPos(r*ca, y, r*sa)
		ring[j] = sub.addVertex(wx, wy, wz, wnx, wny, wnz, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for j := 0; j < segs; j++ {
		next := (j + 1) % segs
		if top {
			sub.addTri(centerIdx, ring[next], ring[j])
		} else {
			sub.addTri(centerIdx, ring[j], ring[next])
		}
	}
}

func mgrnAddOrientedCylinder(sub *mgrnSubmesh, xf mgrnXform, p0, p1 [3]float64, r float64, segs int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 || r <= 0 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := mgrnOrthoBasis(ax, ay, az)

	cols := segs + 1
	bot := make([]uint32, cols)
	top := make([]uint32, cols)
	for j := 0; j < cols; j++ {
		uCoord := float64(j) / float64(segs)
		ang := uCoord * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		wnx, wny, wnz := xf.applyDir(rx, ry, rz)
		bpx, bpy, bpz := xf.applyPos(p0[0]+rx*r, p0[1]+ry*r, p0[2]+rz*r)
		tpx, tpy, tpz := xf.applyPos(p1[0]+rx*r, p1[1]+ry*r, p1[2]+rz*r)
		bot[j] = sub.addVertex(bpx, bpy, bpz, wnx, wny, wnz, uCoord, 0)
		top[j] = sub.addVertex(tpx, tpy, tpz, wnx, wny, wnz, uCoord, 1)
	}
	for j := 0; j < segs; j++ {
		sub.addTri(bot[j], bot[j+1], top[j+1])
		sub.addTri(bot[j], top[j+1], top[j])
	}

	if capEnds {
		// End cap at p0 (normal -axis)
		bnx, bny, bnz := xf.applyDir(-ax, -ay, -az)
		c0x, c0y, c0z := xf.applyPos(p0[0], p0[1], p0[2])
		c0 := sub.addVertex(c0x, c0y, c0z, bnx, bny, bnz, 0.5, 0.5)
		ring0 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			wx, wy, wz := xf.applyPos(p0[0]+rx*r, p0[1]+ry*r, p0[2]+rz*r)
			ring0[j] = sub.addVertex(wx, wy, wz, bnx, bny, bnz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sub.addTri(c0, ring0[(j+1)%segs], ring0[j])
		}

		// End cap at p1 (normal +axis)
		tnx, tny, tnz := xf.applyDir(ax, ay, az)
		c1x, c1y, c1z := xf.applyPos(p1[0], p1[1], p1[2])
		c1 := sub.addVertex(c1x, c1y, c1z, tnx, tny, tnz, 0.5, 0.5)
		ring1 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			wx, wy, wz := xf.applyPos(p1[0]+rx*r, p1[1]+ry*r, p1[2]+rz*r)
			ring1[j] = sub.addVertex(wx, wy, wz, tnx, tny, tnz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sub.addTri(c1, ring1[j], ring1[(j+1)%segs])
		}
	}
}

func mgrnAddTorus(sub *mgrnSubmesh, xf mgrnXform, center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax, ay, az := mgrnNormalize3(axis[0], axis[1], axis[2])
	u, v := mgrnOrthoBasis(ax, ay, az)

	uCols := majorSegs + 1
	vCols := minorSegs + 1
	grid := make([]uint32, uCols*vCols)
	for i := 0; i < uCols; i++ {
		uCoord := float64(i) / float64(majorSegs)
		theta := uCoord * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radX := u[0]*ct + v[0]*st
		radY := u[1]*ct + v[1]*st
		radZ := u[2]*ct + v[2]*st
		for j := 0; j < vCols; j++ {
			vCoord := float64(j) / float64(minorSegs)
			phi := vCoord * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := radX*cp + ax*sp
			ny := radY*cp + ay*sp
			nz := radZ*cp + az*sp
			px := center[0] + radX*majorR + nx*minorR
			py := center[1] + radY*majorR + ny*minorR
			pz := center[2] + radZ*majorR + nz*minorR
			wx, wy, wz := xf.applyPos(px, py, pz)
			wnx, wny, wnz := xf.applyDir(nx, ny, nz)
			grid[i*vCols+j] = sub.addVertex(wx, wy, wz, wnx, wny, wnz, uCoord, vCoord)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := grid[i*vCols+j]
			v10 := grid[(i+1)*vCols+j]
			v01 := grid[i*vCols+j+1]
			v11 := grid[(i+1)*vCols+j+1]
			sub.addTri(v00, v10, v11)
			sub.addTri(v00, v11, v01)
		}
	}
}

// mgrnAddCurvedStrip extrudes a rectangular metal strip along a 3D spine curve in the XY plane.
func mgrnAddCurvedStrip(sub *mgrnSubmesh, xf mgrnXform, pts [][3]float64, width, thickness float64) {
	if len(pts) < 2 {
		return
	}
	hw := width * 0.5
	ht := thickness * 0.5
	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if segLen <= 1e-9 {
			continue
		}
		cx := 0.5 * (p0[0] + p1[0])
		cy := 0.5 * (p0[1] + p1[1])
		cz := 0.5 * (p0[2] + p1[2])
		// Spine lies in XY plane; align local +X with segment direction.
		angleZ := math.Atan2(dy, dx)
		mgrnAddRotatedBox(sub, xf, cx, cy, cz, segLen+ht*0.6, thickness, hw*2, 0, 0, angleZ)
	}
}

func mgrnOrthoBasis(ax, ay, az float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mgrnNormalize3(
		ref[1]*az-ref[2]*ay,
		ref[2]*ax-ref[0]*az,
		ref[0]*ay-ref[1]*ax,
	)
	vx, vy, vz := mgrnNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func mgrnRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mgrnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgrnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgrnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgrnCleanZero(v[0]), mgrnCleanZero(v[1]), mgrnCleanZero(v[2])}
}

type mgrnRNG struct {
	state uint64
}

func mgrnNewRNG(seed int64) *mgrnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrnRNG{state: s}
}

func (r *mgrnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mgrnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgrenade-*.tmp")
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
