package meshdr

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
	mdlpDefaultPreset = "floor"
	mdlpDefaultScale  = 1.0
	mdlpDefaultVise   = true
	mdlpDefaultGuard  = true
	mdlpDefaultSeed   = int64(1)
	mdlpMinScale      = 0.1
	mdlpMaxScale      = 10.0
)

var MeshdrillpressCommand = &clikit.Command{
	Name:    "meshdrillpress",
	Summary: "Generate procedural drill press and milling machine GLB props (floor, bench, radial, mill, vintage, scifi)",
	Define:  mdlpDefine,
}

type mdlpOptions struct {
	Preset string
	Scale  float64
	Vise   bool
	Guard  bool
	Color  string
	Seed   int64
}

type mdlpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Vise      bool       `json:"vise"`
	Guard     bool       `json:"guard"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdlpResult struct {
	clikit.Result
	mdlpReport
}

func mdlpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		vise    bool
		guard   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdlpDefaultPreset, "drill press `style`: floor, bench, radial, mill, vintage, or scifi; kiln gen mesh millmachine is the full version of mill")
	fs.Float64Var(&scale, "scale", mdlpDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&vise, "vise", mdlpDefaultVise, "include drill press vise and metal workpiece block on the worktable")
	fs.BoolVar(&guard, "guard", mdlpDefaultGuard, "include flip-down transparent acrylic chuck safety shield")
	fs.StringVar(&color, "color", "", "body paint `color`: gray, green, blue, red, rusted, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mdlpDefaultSeed, "deterministic PRNG `seed` for handle angle and workshop detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh drillpress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh drillpress needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "floor", "bench", "radial", "mill", "vintage", "scifi":
		default:
			return clikit.Usagef("-style must be floor, bench, radial, mill, vintage, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mdlpMinScale || scale > mdlpMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mdlpMinScale, mdlpMaxScale, scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "gray", "green", "blue", "red", "rusted", "scifi":
			default:
				return clikit.Usagef("-color must be gray, green, blue, red, rusted, or scifi, got %q", color)
			}
		}

		opts := mdlpOptions{
			Preset: preset,
			Scale:  scale,
			Vise:   vise,
			Guard:  guard,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mdlpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdlpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdrillpress"},
			mdlpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, vise=%t, guard=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Vise, rep.Guard, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Palette & Material Resolution
// ---------------------------------------------------------------------------

type mdlpPalette struct {
	bodyRGB  [3]float32
	bodyRou  float32
	bodyMet  float32
	emisRGB  [3]float32
	emisMult float32
	shieldA  float32
}

func mdlpDefaultColorForPreset(preset string) string {
	switch preset {
	case "bench":
		return "blue"
	case "mill":
		return "green"
	case "vintage":
		return "rusted"
	case "scifi":
		return "scifi"
	default:
		return "gray"
	}
}

func mdlpResolvePalette(colorName string) mdlpPalette {
	switch colorName {
	case "green":
		return mdlpPalette{
			bodyRGB:  [3]float32{0.22, 0.36, 0.28},
			bodyRou:  0.46,
			bodyMet:  0.28,
			emisRGB:  [3]float32{0.15, 0.95, 0.72},
			emisMult: 2.2,
			shieldA:  0.30,
		}
	case "blue":
		return mdlpPalette{
			bodyRGB:  [3]float32{0.16, 0.29, 0.44},
			bodyRou:  0.42,
			bodyMet:  0.30,
			emisRGB:  [3]float32{0.20, 0.78, 1.00},
			emisMult: 2.2,
			shieldA:  0.30,
		}
	case "red":
		return mdlpPalette{
			bodyRGB:  [3]float32{0.56, 0.14, 0.13},
			bodyRou:  0.40,
			bodyMet:  0.28,
			emisRGB:  [3]float32{1.00, 0.32, 0.22},
			emisMult: 2.2,
			shieldA:  0.30,
		}
	case "rusted":
		return mdlpPalette{
			bodyRGB:  [3]float32{0.34, 0.21, 0.14},
			bodyRou:  0.78,
			bodyMet:  0.20,
			emisRGB:  [3]float32{0.98, 0.62, 0.20},
			emisMult: 1.8,
			shieldA:  0.34,
		}
	case "scifi":
		return mdlpPalette{
			bodyRGB:  [3]float32{0.20, 0.23, 0.28},
			bodyRou:  0.30,
			bodyMet:  0.58,
			emisRGB:  [3]float32{0.12, 0.88, 1.00},
			emisMult: 3.0,
			shieldA:  0.28,
		}
	default: // gray
		return mdlpPalette{
			bodyRGB:  [3]float32{0.34, 0.37, 0.39},
			bodyRou:  0.48,
			bodyMet:  0.30,
			emisRGB:  [3]float32{0.18, 0.86, 0.96},
			emisMult: 2.2,
			shieldA:  0.30,
		}
	}
}

// ---------------------------------------------------------------------------
// Build & Export Pipeline
// ---------------------------------------------------------------------------

type mdlpMats struct {
	body        *mdlpSubmesh
	chrome      *mdlpSubmesh
	steel       *mdlpSubmesh
	grip        *mdlpSubmesh
	switchRed   *mdlpSubmesh
	switchGreen *mdlpSubmesh
	shield      *mdlpSubmesh
	emissive    *mdlpSubmesh
}

func mdlpNewMats() *mdlpMats {
	return &mdlpMats{
		body:        &mdlpSubmesh{},
		chrome:      &mdlpSubmesh{},
		steel:       &mdlpSubmesh{},
		grip:        &mdlpSubmesh{},
		switchRed:   &mdlpSubmesh{},
		switchGreen: &mdlpSubmesh{},
		shield:      &mdlpSubmesh{},
		emissive:    &mdlpSubmesh{},
	}
}

func (m *mdlpMats) all() []*mdlpSubmesh {
	return []*mdlpSubmesh{
		m.body, m.chrome, m.steel, m.grip,
		m.switchRed, m.switchGreen, m.shield, m.emissive,
	}
}

func mdlpBuild(opts mdlpOptions) (*scenemodel.Built, mdlpReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdlpDefaultPreset
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mdlpDefaultScale
	}
	colorName := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorName == "" {
		colorName = mdlpDefaultColorForPreset(preset)
	}

	rng := mdlpNewRNG(opts.Seed)
	mats := mdlpNewMats()

	switch preset {
	case "floor":
		mdlpBuildFloor(mats, opts, rng)
	case "bench":
		mdlpBuildBench(mats, opts, rng)
	case "radial":
		mdlpBuildRadial(mats, opts, rng)
	case "mill":
		mdlpBuildMill(mats, opts, rng)
	case "vintage":
		mdlpBuildVintage(mats, opts, rng)
	case "scifi":
		mdlpBuildSciFi(mats, opts, rng)
	default:
		return nil, mdlpReport{}, fmt.Errorf("gen mesh drillpress: unsupported style %q", preset)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		shiftY := float32(-minY)
		s := float32(scale)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				p := sub.positions[i]
				sub.positions[i] = math3d.Vec3{
					X: p.X * s,
					Y: (p.Y + shiftY) * s,
					Z: p.Z * s,
				}
			}
		}
	}

	pal := mdlpResolvePalette(colorName)
	matDefs := []struct {
		sub *mdlpSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "drillpress_body",
				BaseColor: math3d.Vec4{X: pal.bodyRGB[0], Y: pal.bodyRGB[1], Z: pal.bodyRGB[2], W: 1.0},
				Roughness: pal.bodyRou,
				Metallic:  pal.bodyMet,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "drillpress_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.92,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:        "drillpress_steel",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1.0},
				Roughness:   0.34,
				Metallic:    0.82,
				AlphaMode:   render3d.AlphaOpaque,
			},
		},
		{
			sub: mats.grip,
			mat: scenemodel.Material{
				Name:      "drillpress_grip",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.05,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: mats.switchRed,
			mat: scenemodel.Material{
				Name:      "drillpress_switch_red",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.11, Z: 0.10, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.08,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: mats.switchGreen,
			mat: scenemodel.Material{
				Name:      "drillpress_switch_green",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.66, Z: 0.24, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.08,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: mats.shield,
			mat: scenemodel.Material{
				Name:        "drillpress_shield",
				BaseColor:   math3d.Vec4{X: 0.84, Y: 0.93, Z: 0.98, W: pal.shieldA},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "drillpress_emissive",
				BaseColor: math3d.Vec4{X: pal.emisRGB[0], Y: pal.emisRGB[1], Z: pal.emisRGB[2], W: 1.0},
				Roughness: 0.18,
				Metallic:  0.05,
				AlphaMode: render3d.AlphaOpaque,
				Emissive: math3d.Vec3{
					X: pal.emisRGB[0] * pal.emisMult,
					Y: pal.emisRGB[1] * pal.emisMult,
					Z: pal.emisRGB[2] * pal.emisMult,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   md.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("drill_press")
	if err := root.AddChild(node); err != nil {
		return nil, mdlpReport{}, fmt.Errorf("gen mesh drillpress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"drill_press": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "drill_press",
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

	rep := mdlpReport{
		Preset:    preset,
		Color:     colorName,
		Scale:     scale,
		Vise:      opts.Vise,
		Guard:     opts.Guard,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdlpCleanVec3(bMin),
		BoundsMax: mdlpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdlpWriteGLB(outPath string, opts mdlpOptions) (mdlpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdlpReport{}, errors.New("gen mesh drillpress: output path is required")
	}

	built, rep, err := mdlpBuild(opts)
	if err != nil {
		return mdlpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdlpReport{}, fmt.Errorf("gen mesh drillpress: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdlpReport{}, fmt.Errorf("gen mesh drillpress: mkdir: %w", err)
	}
	if err := mdlpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdlpReport{}, fmt.Errorf("gen mesh drillpress: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdlpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mdlp-*.tmp")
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

// ---------------------------------------------------------------------------
// Preset 1: floor — Tall Floor-Standing Industrial Pillar Drill Press
// ---------------------------------------------------------------------------

func mdlpBuildFloor(m *mdlpMats, opts mdlpOptions, rng *mdlpRNG) {
	colZ := -0.14
	spindleZ := 0.08
	colR := 0.044
	colTopY := 1.44
	tableY := 0.88
	handlePhase := rng.rangeF(-0.35, 0.35)

	// Heavy slotted rectangular cast-iron base with corner bolt flanges.
	m.body.addBoxRange(-0.22, 0.0, -0.30, 0.22, 0.055, 0.28)
	mdlpAddSlottedPlate(m.steel, 0, 0.055, 0.02, 0.34, 0.012, 0.36, 2, false)
	for _, sx := range []float64{-0.23, 0.23} {
		for _, sz := range []float64{-0.26, 0.24} {
			m.body.addBox(sx, 0.016, sz, 0.05, 0.032, 0.055)
			m.steel.addCylinder(mdlpVec3{sx, 0.032, sz}, mdlpVec3{sx, 0.046, sz}, 0.011, 0.011, 6, false, true)
		}
	}

	// Column flange pedestal & tall polished vertical steel column.
	m.body.addCylinder(mdlpVec3{0, 0.055, colZ}, mdlpVec3{0, 0.145, colZ}, 0.095, 0.068, 18, false, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := 0.078 * math.Cos(ang)
		bz := colZ + 0.078*math.Sin(ang)
		m.steel.addCylinder(mdlpVec3{bx, 0.055, bz}, mdlpVec3{bx, 0.092, bz}, 0.009, 0.009, 6, false, true)
	}
	m.chrome.addCylinder(mdlpVec3{0, 0.145, colZ}, mdlpVec3{0, colTopY, colZ}, colR, colR, 20, false, true)

	// Vertical gear rack along the column side for table elevation.
	rackX := colR + 0.008
	m.steel.addBoxRange(rackX-0.007, 0.24, colZ-0.010, rackX+0.007, 1.18, colZ+0.010)
	for y := 0.26; y < 1.16; y += 0.022 {
		m.steel.addBox(rackX+0.009, y, colZ, 0.008, 0.009, 0.018)
	}
	m.body.addCylinder(mdlpVec3{0, 1.18, colZ}, mdlpVec3{0, 1.21, colZ}, colR+0.012, colR+0.012, 16, true, true)

	// Table support collar, crank elevation handle, and rectangular slotted worktable.
	m.body.addCylinder(mdlpVec3{0, tableY - 0.11, colZ}, mdlpVec3{0, tableY - 0.01, colZ}, colR+0.026, colR+0.024, 18, true, true)
	m.body.addBoxRange(-0.055, tableY-0.085, colZ+0.02, 0.055, tableY-0.025, spindleZ-0.02)
	// Elevation crank on right side of collar.
	m.chrome.addCylinder(mdlpVec3{colR + 0.02, tableY - 0.06, colZ}, mdlpVec3{colR + 0.09, tableY - 0.06, colZ}, 0.008, 0.008, 8, false, true)
	m.chrome.addCylinder(mdlpVec3{colR + 0.085, tableY - 0.06, colZ}, mdlpVec3{colR + 0.085, tableY - 0.14, colZ + 0.03}, 0.007, 0.007, 8, true, true)
	m.grip.addCylinder(mdlpVec3{colR + 0.085, tableY - 0.14, colZ + 0.03}, mdlpVec3{colR + 0.14, tableY - 0.14, colZ + 0.03}, 0.011, 0.011, 10, true, true)
	// Lock lever on left side of collar.
	m.chrome.addCylinder(mdlpVec3{-colR - 0.02, tableY - 0.06, colZ}, mdlpVec3{-colR - 0.10, tableY - 0.08, colZ + 0.02}, 0.007, 0.007, 8, false, true)
	m.grip.addSphere(mdlpVec3{-colR - 0.10, tableY - 0.08, colZ + 0.02}, 0.014, 6, 10)

	// Slotted rectangular worktable.
	m.body.addBoxRange(-0.18, tableY-0.032, spindleZ-0.17, 0.18, tableY-0.008, spindleZ+0.17)
	mdlpAddSlottedPlate(m.steel, 0, tableY-0.008, spindleZ, 0.34, 0.008, 0.32, 3, true)

	// Cast-iron drill head casting.
	m.body.addBoxRange(-0.085, 1.32, colZ-0.07, 0.085, 1.50, spindleZ+0.09)
	m.body.addCylinder(mdlpVec3{0, 1.30, colZ}, mdlpVec3{0, 1.50, colZ}, colR+0.030, colR+0.030, 18, true, true)
	// Tapered spindle nose boss.
	m.body.addCylinder(mdlpVec3{0, 1.25, spindleZ}, mdlpVec3{0, 1.34, spindleZ}, 0.048, 0.062, 16, true, true)

	// Top belt housing hood (rounded front/rear pulley lobes + connecting cover + latch).
	m.body.addCylinder(mdlpVec3{0, 1.50, spindleZ}, mdlpVec3{0, 1.66, spindleZ}, 0.115, 0.105, 20, true, true)
	m.body.addCylinder(mdlpVec3{0, 1.50, colZ - 0.14}, mdlpVec3{0, 1.66, colZ - 0.14}, 0.110, 0.100, 20, true, true)
	m.body.addBoxRange(-0.108, 1.50, colZ-0.14, 0.108, 1.655, spindleZ)
	m.body.addBoxRange(-0.095, 1.655, colZ-0.12, 0.095, 1.675, spindleZ-0.01)
	m.chrome.addBox(0.112, 1.58, -0.02, 0.012, 0.042, 0.022)

	// Rear electric motor mounted behind the column.
	mdlpAddElectricMotor(m, mdlpVec3{0, 1.36, colZ - 0.21}, 0.085, 0.22, true)
	m.body.addBoxRange(-0.055, 1.38, colZ-0.14, 0.055, 1.44, colZ-0.04)

	// Front-left power switch box (red stop + green start buttons).
	mdlpAddSwitchBox(m, mdlpVec3{-0.068, 1.39, spindleZ + 0.095}, mdlpVec3{0.064, 0.088, 0.042})

	// Depth stop threaded rod on front-right of head.
	m.chrome.addCylinder(mdlpVec3{0.068, 1.24, spindleZ + 0.035}, mdlpVec3{0.068, 1.45, spindleZ + 0.035}, 0.007, 0.007, 8, true, true)
	m.steel.addCylinder(mdlpVec3{0.068, 1.32, spindleZ + 0.035}, mdlpVec3{0.068, 1.345, spindleZ + 0.035}, 0.015, 0.015, 10, true, true)

	// 3-spoke chrome quill feed handle with black grip knobs.
	mdlpAddThreeSpokeHandle(m, mdlpVec3{0.095, 1.39, spindleZ}, 1.0, 0.20, handlePhase)

	// Quill, 3-jaw Jacobs chuck, and fluted twist drill bit.
	mdlpAddChuckAndBit(m, 1.25, 0.028, 0.085, 0.14, 0.011, 0, spindleZ, rng.rangeF(0, 2*math.Pi))

	// Optional drill press vise + metal workpiece block.
	if opts.Vise {
		mdlpAddVise(m, tableY, 0, spindleZ, 1.0, rng)
	}
	// Optional flip-down transparent acrylic chuck shield.
	if opts.Guard {
		mdlpAddChuckGuard(m, 1.26, 0, spindleZ, 0.072, 0.16)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: bench — Compact Benchtop Garage Drill Press
// ---------------------------------------------------------------------------

func mdlpBuildBench(m *mdlpMats, opts mdlpOptions, rng *mdlpRNG) {
	colZ := -0.095
	spindleZ := 0.055
	colR := 0.028
	colTopY := 0.72
	tableY := 0.34
	handlePhase := rng.rangeF(-0.35, 0.35)

	// Compact cast-iron rectangular base with front bolt ears.
	m.body.addBoxRange(-0.13, 0.0, -0.20, 0.13, 0.036, 0.18)
	mdlpAddSlottedPlate(m.steel, 0, 0.036, 0.01, 0.20, 0.008, 0.22, 2, false)
	for _, sx := range []float64{-0.145, 0.145} {
		for _, sz := range []float64{-0.16, 0.15} {
			m.body.addBox(sx, 0.012, sz, 0.034, 0.024, 0.036)
		}
	}

	// Column flange & shorter polished steel column.
	m.body.addCylinder(mdlpVec3{0, 0.036, colZ}, mdlpVec3{0, 0.095, colZ}, 0.062, 0.044, 16, false, true)
	m.chrome.addCylinder(mdlpVec3{0, 0.095, colZ}, mdlpVec3{0, colTopY, colZ}, colR, colR, 18, false, true)

	// Round worktable with radial slots and clamp collar.
	m.body.addCylinder(mdlpVec3{0, tableY - 0.075, colZ}, mdlpVec3{0, tableY - 0.012, colZ}, colR+0.018, colR+0.016, 16, true, true)
	m.body.addBoxRange(-0.036, tableY-0.06, colZ+0.015, 0.036, tableY-0.018, spindleZ)
	m.chrome.addCylinder(mdlpVec3{-colR - 0.015, tableY - 0.045, colZ}, mdlpVec3{-colR - 0.075, tableY - 0.055, colZ + 0.01}, 0.006, 0.006, 8, false, true)
	m.grip.addSphere(mdlpVec3{-colR - 0.075, tableY - 0.055, colZ + 0.01}, 0.011, 6, 10)

	// Circular worktable disc + machined top ring.
	m.body.addCylinder(mdlpVec3{0, tableY - 0.024, spindleZ}, mdlpVec3{0, tableY - 0.006, spindleZ}, 0.115, 0.115, 24, true, true)
	m.steel.addCylinder(mdlpVec3{0, tableY - 0.006, spindleZ}, mdlpVec3{0, tableY, spindleZ}, 0.105, 0.105, 24, false, true)

	// Compact head casting & belt housing hood.
	m.body.addBoxRange(-0.062, 0.62, colZ-0.05, 0.062, 0.76, spindleZ+0.065)
	m.body.addCylinder(mdlpVec3{0, 0.58, spindleZ}, mdlpVec3{0, 0.64, spindleZ}, 0.034, 0.044, 14, true, true)

	m.body.addCylinder(mdlpVec3{0, 0.76, spindleZ}, mdlpVec3{0, 0.87, spindleZ}, 0.082, 0.075, 18, true, true)
	m.body.addCylinder(mdlpVec3{0, 0.76, colZ - 0.10}, mdlpVec3{0, 0.87, colZ - 0.10}, 0.078, 0.072, 18, true, true)
	m.body.addBoxRange(-0.078, 0.76, colZ-0.10, 0.078, 0.868, spindleZ)

	// Compact rear electric motor.
	mdlpAddElectricMotor(m, mdlpVec3{0, 0.65, colZ - 0.15}, 0.062, 0.16, true)

	// Switch box, 3-spoke feed handle, chuck & bit.
	mdlpAddSwitchBox(m, mdlpVec3{-0.048, 0.68, spindleZ + 0.070}, mdlpVec3{0.052, 0.070, 0.034})
	mdlpAddThreeSpokeHandle(m, mdlpVec3{0.072, 0.68, spindleZ}, 1.0, 0.14, handlePhase)
	mdlpAddChuckAndBit(m, 0.58, 0.020, 0.062, 0.10, 0.008, 0, spindleZ, rng.rangeF(0, 2*math.Pi))

	if opts.Vise {
		mdlpAddVise(m, tableY, 0, spindleZ, 0.72, rng)
	}
	if opts.Guard {
		mdlpAddChuckGuard(m, 0.59, 0, spindleZ, 0.054, 0.12)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: radial — Heavy Industrial Radial-Arm Factory Drill Press
// ---------------------------------------------------------------------------

func mdlpBuildRadial(m *mdlpMats, opts mdlpOptions, rng *mdlpRNG) {
	colX := -0.46
	colR := 0.115
	colTopY := 2.08
	boomY := 1.48
	headX := 0.22
	tableY := 0.54
	handlePhase := rng.rangeF(-0.3, 0.3)

	// Massive T-slot floor plate & box worktable base.
	m.body.addBoxRange(-0.68, 0.0, -0.42, 0.68, 0.12, 0.42)
	mdlpAddSlottedPlate(m.steel, 0.14, 0.12, 0, 0.96, 0.018, 0.72, 4, true)

	// Box worktable bolted onto the floor plate under the drill head.
	m.body.addBoxRange(-0.08, 0.138, -0.26, 0.52, tableY-0.016, 0.26)
	mdlpAddSlottedPlate(m.steel, headX, tableY-0.016, 0, 0.56, 0.016, 0.48, 3, true)

	// Gusseted column pedestal & massive vertical chrome column.
	m.body.addCylinder(mdlpVec3{colX, 0.12, 0}, mdlpVec3{colX, 0.34, 0}, 0.21, 0.155, 22, false, true)
	m.chrome.addCylinder(mdlpVec3{colX, 0.34, 0}, mdlpVec3{colX, colTopY, 0}, colR, colR, 24, false, true)
	// Column top elevation motor & cap.
	m.body.addCylinder(mdlpVec3{colX, colTopY, 0}, mdlpVec3{colX, colTopY + 0.10, 0}, colR+0.03, colR+0.02, 20, true, true)
	mdlpAddElectricMotor(m, mdlpVec3{colX, colTopY + 0.22, 0}, 0.075, 0.20, true)
	// Vertical elevation lead screw behind column.
	m.steel.addCylinder(mdlpVec3{colX - colR - 0.035, 0.30, 0}, mdlpVec3{colX - colR - 0.035, colTopY, 0}, 0.018, 0.018, 10, true, true)

	// Massive swinging radial boom arm sleeve + cantilevered beam with guideways.
	m.body.addCylinder(mdlpVec3{colX, boomY - 0.22, 0}, mdlpVec3{colX, boomY + 0.22, 0}, colR+0.055, colR+0.055, 22, true, true)
	m.body.addBoxRange(colX+0.04, boomY-0.15, -0.11, 0.64, boomY+0.15, 0.11)
	// Stiffening horizontal ribs & chrome slide ways on front face of boom.
	m.body.addBoxRange(colX+0.08, boomY+0.15, -0.07, 0.58, boomY+0.20, 0.07)
	m.chrome.addBoxRange(colX+0.12, boomY+0.09, 0.108, 0.62, boomY+0.135, 0.135)
	m.chrome.addBoxRange(colX+0.12, boomY-0.135, 0.108, 0.62, boomY-0.09, 0.135)

	// Sliding drill head carriage mounted on the radial boom.
	m.body.addBoxRange(headX-0.14, boomY-0.24, -0.02, headX+0.14, boomY+0.24, 0.26)
	m.body.addCylinder(mdlpVec3{headX, boomY - 0.34, 0.14}, mdlpVec3{headX, boomY - 0.22, 0.14}, 0.068, 0.088, 18, true, true)
	// Top spindle drive motor on the sliding head.
	mdlpAddElectricMotor(m, mdlpVec3{headX, boomY + 0.38, 0.14}, 0.095, 0.26, true)

	// Traverse handwheel on front-left of head, industrial switch box, heavy 3-spoke feed star wheel.
	mdlpAddHandwheel(m, mdlpVec3{headX - 0.155, boomY - 0.06, 0.16}, mdlpVec3{-1, 0, 0}, 0.085, 0.011, 4, rng.rangeF(0, 2*math.Pi))
	mdlpAddSwitchBox(m, mdlpVec3{headX - 0.06, boomY + 0.06, 0.275}, mdlpVec3{0.11, 0.13, 0.048})
	mdlpAddThreeSpokeHandle(m, mdlpVec3{headX + 0.155, boomY - 0.06, 0.14}, 1.0, 0.24, handlePhase)

	// Heavy quill, chuck, and large drill bit.
	mdlpAddChuckAndBit(m, boomY-0.34, 0.042, 0.12, 0.22, 0.018, headX, 0.14, rng.rangeF(0, 2*math.Pi))

	if opts.Vise {
		mdlpAddVise(m, tableY, headX, 0.14, 1.25, rng)
	}
	if opts.Guard {
		mdlpAddChuckGuard(m, boomY-0.33, headX, 0.14, 0.095, 0.22)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: mill — Vertical Knee-Type Bridgeport Milling & Drilling Machine
// ---------------------------------------------------------------------------

func mdlpBuildMill(m *mdlpMats, opts mdlpOptions, rng *mdlpRNG) {
	spindleZ := 0.18
	colZ := -0.22
	tableY := 0.96
	handlePhase := rng.rangeF(-0.35, 0.35)

	// Heavy cast-iron base foot & rear dovetail column casting.
	m.body.addBoxRange(-0.28, 0.0, -0.44, 0.28, 0.085, 0.30)
	m.body.addBoxRange(-0.18, 0.085, colZ-0.18, 0.18, 1.48, colZ+0.12)
	// Front dovetail ways on column.
	m.chrome.addBoxRange(-0.11, 0.16, colZ+0.115, 0.11, 1.34, colZ+0.145)

	// Vertical elevating jack screw under knee.
	m.steel.addCylinder(mdlpVec3{0, 0.085, spindleZ - 0.06}, mdlpVec3{0, 0.56, spindleZ - 0.06}, 0.042, 0.042, 16, false, false)
	m.body.addCylinder(mdlpVec3{0, 0.085, spindleZ - 0.06}, mdlpVec3{0, 0.22, spindleZ - 0.06}, 0.072, 0.056, 16, false, true)

	// Elevating knee casting & knee elevation crank on left.
	m.body.addBoxRange(-0.16, 0.56, colZ+0.12, 0.16, 0.84, spindleZ+0.14)
	mdlpAddHandwheel(m, mdlpVec3{-0.185, 0.72, spindleZ - 0.04}, mdlpVec3{-1, 0, 0}, 0.085, 0.010, 3, rng.rangeF(0, 2*math.Pi))

	// Saddle & wide X-Y cross-slide T-slot worktable.
	m.body.addBoxRange(-0.22, 0.84, spindleZ-0.14, 0.22, 0.90, spindleZ+0.14)
	m.body.addBoxRange(-0.46, 0.90, spindleZ-0.12, 0.46, tableY-0.014, spindleZ+0.12)
	mdlpAddSlottedPlate(m.steel, 0, tableY-0.014, spindleZ, 0.90, 0.014, 0.22, 3, true)

	// X-axis left/right handwheels and Y-axis front handwheel.
	mdlpAddHandwheel(m, mdlpVec3{-0.49, tableY - 0.035, spindleZ}, mdlpVec3{-1, 0, 0}, 0.075, 0.009, 3, rng.rangeF(0, 2*math.Pi))
	mdlpAddHandwheel(m, mdlpVec3{0.49, tableY - 0.035, spindleZ}, mdlpVec3{1, 0, 0}, 0.075, 0.009, 3, rng.rangeF(0, 2*math.Pi))
	mdlpAddHandwheel(m, mdlpVec3{0, 0.82, spindleZ + 0.19}, mdlpVec3{0, 0, 1}, 0.075, 0.009, 3, rng.rangeF(0, 2*math.Pi))

	// Turret ring & sliding ram overarm projecting forward.
	m.body.addCylinder(mdlpVec3{0, 1.48, colZ - 0.02}, mdlpVec3{0, 1.56, colZ - 0.02}, 0.19, 0.19, 22, true, true)
	m.body.addBoxRange(-0.11, 1.56, colZ-0.28, 0.11, 1.69, spindleZ+0.02)

	// Tilting J-head vertical milling head + stepped belt housing + top vertical motor.
	m.body.addCylinder(mdlpVec3{0, 1.62, spindleZ - 0.04}, mdlpVec3{0, 1.62, spindleZ + 0.04}, 0.095, 0.095, 18, true, true)
	m.body.addBoxRange(-0.095, 1.38, spindleZ-0.08, 0.095, 1.64, spindleZ+0.11)
	m.body.addCylinder(mdlpVec3{0, 1.64, spindleZ + 0.01}, mdlpVec3{0, 1.78, spindleZ + 0.01}, 0.115, 0.105, 18, true, true)
	m.body.addBoxRange(-0.10, 1.64, spindleZ-0.12, 0.10, 1.77, spindleZ+0.04)
	mdlpAddElectricMotor(m, mdlpVec3{0, 1.88, spindleZ - 0.07}, 0.082, 0.22, true)
	// Drawbar cap on top of spindle.
	m.chrome.addCylinder(mdlpVec3{0, 1.78, spindleZ + 0.01}, mdlpVec3{0, 1.86, spindleZ + 0.01}, 0.020, 0.020, 12, false, true)

	// Switch box, 3-spoke quill feed handle, collet chuck & milling/drilling cutter.
	mdlpAddSwitchBox(m, mdlpVec3{-0.115, 1.50, spindleZ + 0.05}, mdlpVec3{0.056, 0.092, 0.048})
	mdlpAddThreeSpokeHandle(m, mdlpVec3{0.108, 1.48, spindleZ + 0.01}, 1.0, 0.19, handlePhase)
	mdlpAddChuckAndBit(m, 1.38, 0.032, 0.082, 0.125, 0.013, 0, spindleZ+0.01, rng.rangeF(0, 2*math.Pi))

	if opts.Vise {
		mdlpAddVise(m, tableY, 0, spindleZ+0.01, 1.05, rng)
	}
	if opts.Guard {
		mdlpAddChuckGuard(m, 1.39, 0, spindleZ+0.01, 0.076, 0.15)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: vintage — Antique 1900s Cast-Iron Factory Drill with Bevel Gears & Flywheel
// ---------------------------------------------------------------------------

func mdlpBuildVintage(m *mdlpMats, opts mdlpOptions, rng *mdlpRNG) {
	colZ := -0.14
	spindleZ := 0.09
	tableY := 0.84

	// Ornate stepped cast-iron base with 4 corner feet.
	m.body.addBoxRange(-0.22, 0.028, -0.28, 0.22, 0.068, 0.24)
	m.body.addBoxRange(-0.17, 0.068, -0.23, 0.17, 0.10, 0.19)
	for _, sx := range []float64{-0.19, 0.19} {
		for _, sz := range []float64{-0.25, 0.21} {
			m.grip.addCylinder(mdlpVec3{sx, 0.0, sz}, mdlpVec3{sx, 0.030, sz}, 0.038, 0.030, 12, true, true)
		}
	}

	// Fluted/stepped cast-iron main column with decorative collars.
	m.body.addCylinder(mdlpVec3{0, 0.10, colZ}, mdlpVec3{0, 0.24, colZ}, 0.092, 0.064, 18, false, true)
	m.body.addCylinder(mdlpVec3{0, 0.24, colZ}, mdlpVec3{0, 1.32, colZ}, 0.056, 0.048, 18, false, true)
	for _, ry := range []float64{0.34, 0.72, 1.18} {
		m.body.addTorus(mdlpVec3{0, ry, colZ}, mdlpVec3{0, 1, 0}, 0.058, 0.012, 18, 8)
	}

	// Curved gooseneck upper arm arching forward to spindle bearings.
	m.body.addCylinder(mdlpVec3{0, 1.24, colZ}, mdlpVec3{0, 1.38, -0.02}, 0.046, 0.040, 14, true, true)
	m.body.addCylinder(mdlpVec3{0, 1.38, -0.02}, mdlpVec3{0, 1.38, spindleZ}, 0.040, 0.038, 14, true, true)
	m.body.addCylinder(mdlpVec3{0, 1.22, colZ + 0.02}, mdlpVec3{0, 1.22, spindleZ}, 0.034, 0.034, 14, true, true)
	// Upper and lower spindle bearing journals.
	m.body.addCylinder(mdlpVec3{0, 1.18, spindleZ}, mdlpVec3{0, 1.27, spindleZ}, 0.042, 0.042, 16, true, true)
	m.body.addCylinder(mdlpVec3{0, 1.35, spindleZ}, mdlpVec3{0, 1.44, spindleZ}, 0.042, 0.042, 16, true, true)

	// Round swiveling worktable on curved cast bracket.
	m.body.addCylinder(mdlpVec3{0, tableY - 0.12, colZ}, mdlpVec3{0, tableY - 0.02, colZ}, 0.072, 0.068, 16, true, true)
	m.body.addCylinder(mdlpVec3{0, tableY - 0.09, colZ}, mdlpVec3{0, tableY - 0.03, spindleZ}, 0.034, 0.030, 12, true, true)
	m.body.addCylinder(mdlpVec3{0, tableY - 0.032, spindleZ}, mdlpVec3{0, tableY - 0.008, spindleZ}, 0.165, 0.165, 24, true, true)
	m.steel.addCylinder(mdlpVec3{0, tableY - 0.008, spindleZ}, mdlpVec3{0, tableY, spindleZ}, 0.152, 0.152, 24, false, true)

	// Exposed meshing bevel gears at the top spindle drive!
	// Vertical spindle crown bevel gear.
	mdlpAddGear(m.steel, mdlpVec3{0, 1.46, spindleZ}, mdlpVec3{0, 1, 0}, 0.064, 0.024, 16, 0.018)
	// Horizontal drive shaft & meshing pinion bevel gear.
	m.chrome.addCylinder(mdlpVec3{-0.22, 1.49, spindleZ}, mdlpVec3{0.24, 1.49, spindleZ}, 0.016, 0.016, 12, true, true)
	mdlpAddGear(m.steel, mdlpVec3{0.055, 1.49, spindleZ}, mdlpVec3{1, 0, 0}, 0.048, 0.022, 12, 0.016)

	// Large spoked cast-iron flywheel on the right side with wooden/dark grip crank.
	fwCenter := mdlpVec3{0.23, 1.49, spindleZ}
	m.body.addTorus(fwCenter, mdlpVec3{1, 0, 0}, 0.20, 0.022, 28, 10)
	m.body.addCylinder(mdlpVec3{0.20, 1.49, spindleZ}, mdlpVec3{0.26, 1.49, spindleZ}, 0.036, 0.036, 14, true, true)
	fwPhase := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < 6; i++ {
		ang := fwPhase + float64(i)*math.Pi/3.0
		spokeEnd := mdlpVec3{0.23, 1.49 + 0.195*math.Cos(ang), spindleZ + 0.195*math.Sin(ang)}
		m.body.addCylinder(fwCenter, spokeEnd, 0.013, 0.010, 8, false, false)
	}
	// Hand-crank grip on flywheel rim.
	crankY := 1.49 + 0.165*math.Cos(fwPhase)
	crankZ := spindleZ + 0.165*math.Sin(fwPhase)
	m.grip.addCylinder(mdlpVec3{0.24, crankY, crankZ}, mdlpVec3{0.33, crankY, crankZ}, 0.014, 0.012, 10, true, true)

	// Stepped flat-belt cone pulley on the left side.
	m.steel.addCylinder(mdlpVec3{-0.11, 1.49, spindleZ}, mdlpVec3{-0.15, 1.49, spindleZ}, 0.088, 0.088, 18, true, true)
	m.steel.addCylinder(mdlpVec3{-0.15, 1.49, spindleZ}, mdlpVec3{-0.19, 1.49, spindleZ}, 0.070, 0.070, 18, true, true)
	m.steel.addCylinder(mdlpVec3{-0.19, 1.49, spindleZ}, mdlpVec3{-0.23, 1.49, spindleZ}, 0.052, 0.052, 18, true, true)

	// Top feed handwheel above spindle & vertical spindle shaft.
	m.chrome.addCylinder(mdlpVec3{0, 1.18, spindleZ}, mdlpVec3{0, 1.62, spindleZ}, 0.017, 0.017, 14, false, true)
	mdlpAddHandwheel(m, mdlpVec3{0, 1.62, spindleZ}, mdlpVec3{0, 1, 0}, 0.095, 0.011, 4, rng.rangeF(0, 2*math.Pi))

	// Vintage switch box mounted on column side.
	mdlpAddSwitchBox(m, mdlpVec3{-0.075, 1.10, colZ + 0.04}, mdlpVec3{0.052, 0.078, 0.036})

	// Chuck & twist drill bit.
	mdlpAddChuckAndBit(m, 1.18, 0.022, 0.078, 0.135, 0.010, 0, spindleZ, rng.rangeF(0, 2*math.Pi))

	if opts.Vise {
		mdlpAddVise(m, tableY, 0, spindleZ, 0.92, rng)
	}
	if opts.Guard {
		mdlpAddChuckGuard(m, 1.19, 0, spindleZ, 0.068, 0.15)
	}
}

// ---------------------------------------------------------------------------
// Preset 6: scifi — Automated Precision Laser/Plasma CNC Drill Pillar
// ---------------------------------------------------------------------------

func mdlpBuildSciFi(m *mdlpMats, opts mdlpOptions, rng *mdlpRNG) {
	colZ := -0.16
	spindleZ := 0.08
	tableY := 0.90
	handlePhase := rng.rangeF(-0.3, 0.3)

	// Chamfered armored plinth base with anchor pads and glowing accent strips.
	m.body.addBoxRange(-0.28, 0.0, -0.34, 0.28, 0.075, 0.30)
	m.body.addBoxRange(-0.24, 0.075, -0.30, 0.24, 0.125, 0.26)
	m.emissive.addBoxRange(-0.25, 0.055, 0.295, 0.25, 0.070, 0.308)
	m.emissive.addBoxRange(-0.288, 0.055, -0.26, -0.275, 0.070, 0.22)
	m.emissive.addBoxRange(0.275, 0.055, -0.26, 0.288, 0.070, 0.22)
	for _, sx := range []float64{-0.26, 0.26} {
		for _, sz := range []float64{-0.30, 0.26} {
			m.grip.addBox(sx, 0.018, sz, 0.07, 0.036, 0.07)
		}
	}

	// Twin vertical chrome linear guide rails + central ball-screw + armored spine.
	m.body.addBoxRange(-0.14, 0.125, colZ-0.08, 0.14, 1.78, colZ-0.01)
	m.chrome.addCylinder(mdlpVec3{-0.095, 0.125, colZ + 0.02}, mdlpVec3{-0.095, 1.76, colZ + 0.02}, 0.022, 0.022, 14, false, true)
	m.chrome.addCylinder(mdlpVec3{0.095, 0.125, colZ + 0.02}, mdlpVec3{0.095, 1.76, colZ + 0.02}, 0.022, 0.022, 14, false, true)
	m.steel.addCylinder(mdlpVec3{0, 0.125, colZ + 0.015}, mdlpVec3{0, 1.76, colZ + 0.015}, 0.016, 0.016, 12, false, true)
	// Top gantry servo cap.
	m.body.addBoxRange(-0.16, 1.76, colZ-0.10, 0.16, 1.85, colZ+0.06)

	// Precision motorized CNC worktable with alignment frame.
	m.body.addBoxRange(-0.13, tableY-0.10, colZ+0.02, 0.13, tableY-0.025, spindleZ+0.04)
	m.body.addBoxRange(-0.22, tableY-0.035, spindleZ-0.19, 0.22, tableY-0.010, spindleZ+0.19)
	mdlpAddSlottedPlate(m.steel, 0, tableY-0.010, spindleZ, 0.40, 0.010, 0.34, 4, true)
	m.emissive.addBoxRange(-0.21, tableY-0.026, spindleZ+0.185, 0.21, tableY-0.016, spindleZ+0.196)

	// Angular armored CNC head carriage with heat-sink fins and servo pods.
	m.body.addBoxRange(-0.15, 1.34, colZ+0.01, 0.15, 1.66, spindleZ+0.12)
	m.body.addBoxRange(-0.12, 1.66, colZ-0.02, 0.12, 1.74, spindleZ+0.09)
	// Side heat-sink fins.
	for i := 0; i < 5; i++ {
		fy := 1.40 + float64(i)*0.048
		m.steel.addBox(-0.162, fy, spindleZ-0.04, 0.024, 0.012, 0.18)
		m.steel.addBox(0.162, fy, spindleZ-0.04, 0.024, 0.012, 0.18)
	}

	// Digital telemetry panel on front of head (recessed bezel + glowing screen + status buttons).
	m.grip.addBoxRange(-0.105, 1.45, spindleZ+0.115, 0.105, 1.61, spindleZ+0.135)
	m.emissive.addBoxRange(-0.088, 1.47, spindleZ+0.132, 0.088, 1.59, spindleZ+0.142)
	// Physical emergency stop + cycle start buttons beside telemetry panel.
	mdlpAddSwitchBox(m, mdlpVec3{-0.11, 1.38, spindleZ + 0.128}, mdlpVec3{0.060, 0.056, 0.030})

	// Compact manual override 3-spoke jog wheel on right side.
	mdlpAddThreeSpokeHandle(m, mdlpVec3{0.168, 1.48, spindleZ + 0.02}, 1.0, 0.14, handlePhase)

	// Precision plasma/laser emitter nozzle + glowing focused energy beam core.
	m.steel.addCylinder(mdlpVec3{0, 1.24, spindleZ}, mdlpVec3{0, 1.34, spindleZ}, 0.048, 0.068, 18, true, true)
	m.chrome.addCylinder(mdlpVec3{0, 1.18, spindleZ}, mdlpVec3{0, 1.24, spindleZ}, 0.032, 0.044, 18, true, true)
	m.steel.addCylinder(mdlpVec3{0, 1.13, spindleZ}, mdlpVec3{0, 1.18, spindleZ}, 0.018, 0.028, 16, true, true)
	// Glowing emitter ring & focused laser/plasma beam extending toward the workpiece.
	m.emissive.addTorus(mdlpVec3{0, 1.19, spindleZ}, mdlpVec3{0, 1, 0}, 0.042, 0.006, 20, 8)
	beamBottomY := tableY + 0.02
	if opts.Vise {
		beamBottomY = tableY + 0.075
	}
	m.emissive.addCylinder(mdlpVec3{0, beamBottomY, spindleZ}, mdlpVec3{0, 1.135, spindleZ}, 0.0055, 0.008, 12, true, true)

	if opts.Vise {
		mdlpAddVise(m, tableY, 0, spindleZ, 1.0, rng)
	}
	if opts.Guard {
		mdlpAddChuckGuard(m, 1.25, 0, spindleZ, 0.082, 0.18)
	}
}

// ---------------------------------------------------------------------------
// Shared Sub-Assemblies
// ---------------------------------------------------------------------------

func mdlpAddChuckAndBit(m *mdlpMats, topY, quillR, chuckLen, bitLen, bitR, cx, cz, phase float64) {
	quillLen := chuckLen * 0.55
	quillBot := topY - quillLen
	m.chrome.addCylinder(mdlpVec3{cx, quillBot, cz}, mdlpVec3{cx, topY, cz}, quillR, quillR, 16, true, true)

	// Keyed/keyless 3-jaw Jacobs chuck body + knurled ring + tapered nose.
	chuckMid := quillBot - chuckLen*0.65
	chuckBot := quillBot - chuckLen
	m.steel.addCylinder(mdlpVec3{cx, chuckMid, cz}, mdlpVec3{cx, quillBot, cz}, quillR*1.12, quillR*1.08, 18, true, true)
	m.grip.addCylinder(mdlpVec3{cx, chuckMid + chuckLen*0.12, cz}, mdlpVec3{cx, quillBot - chuckLen*0.12, cz}, quillR*1.18, quillR*1.18, 18, true, true)
	m.steel.addCylinder(mdlpVec3{cx, chuckBot, cz}, mdlpVec3{cx, chuckMid, cz}, quillR*0.62, quillR*1.08, 18, true, true)

	// Three hardened chuck jaws protruding slightly at the nose.
	for i := 0; i < 3; i++ {
		ang := phase + float64(i)*2*math.Pi/3.0
		jx := cx + math.Cos(ang)*(bitR+quillR*0.18)
		jz := cz + math.Sin(ang)*(bitR+quillR*0.18)
		m.steel.addCylinder(mdlpVec3{jx, chuckBot - chuckLen*0.12, jz}, mdlpVec3{jx, chuckBot + chuckLen*0.04, jz}, quillR*0.16, quillR*0.18, 6, true, true)
	}

	// Spiral-fluted twist drill bit tapering to a cutting point.
	m.steel.addTwistBit(mdlpVec3{cx, chuckBot, cz}, bitLen, bitR, 2, 12)
}

func mdlpAddThreeSpokeHandle(m *mdlpMats, hubCenter mdlpVec3, sideSign, spokeLen, angleOffset float64) {
	// Hub boss protruding from head side.
	hubOuter := mdlpVec3{hubCenter.x + sideSign*0.032, hubCenter.y, hubCenter.z}
	m.chrome.addCylinder(hubCenter, hubOuter, 0.024, 0.020, 14, true, true)
	m.steel.addCylinder(hubOuter, mdlpVec3{hubOuter.x + sideSign*0.010, hubOuter.y, hubOuter.z}, 0.012, 0.012, 10, false, true)

	for i := 0; i < 3; i++ {
		ang := angleOffset + float64(i)*2*math.Pi/3.0
		dy := math.Cos(ang) * spokeLen
		dz := math.Sin(ang) * spokeLen
		tip := mdlpVec3{
			hubOuter.x + sideSign*spokeLen*0.14,
			hubOuter.y + dy,
			hubOuter.z + dz,
		}
		m.chrome.addCylinder(hubOuter, tip, 0.0075, 0.0065, 8, false, false)
		m.grip.addSphere(tip, 0.016, 7, 10)
	}
}

func mdlpAddSwitchBox(m *mdlpMats, center, size mdlpVec3) {
	m.grip.addBox(center.x, center.y, center.z, size.x, size.y, size.z)
	// Green start button (top) & red stop button (bottom) on +Z face.
	frontZ := center.z + size.z*0.5
	btnR := math.Min(size.x, size.y) * 0.21
	m.switchGreen.addBox(center.x, center.y+size.y*0.20, frontZ+0.006, btnR*1.6, btnR*1.3, 0.012)
	m.switchRed.addBox(center.x, center.y-size.y*0.20, frontZ+0.008, btnR*1.7, btnR*1.4, 0.016)
}

func mdlpAddElectricMotor(m *mdlpMats, center mdlpVec3, radius, length float64, vertical bool) {
	if vertical {
		y0 := center.y - length*0.5
		y1 := center.y + length*0.5
		m.body.addCylinder(mdlpVec3{center.x, y0, center.z}, mdlpVec3{center.x, y1, center.z}, radius, radius, 18, true, true)
		// Rear/bottom fan shroud & top endbell.
		m.grip.addCylinder(mdlpVec3{center.x, y0 - length*0.14, center.z}, mdlpVec3{center.x, y0, center.z}, radius*0.92, radius*1.02, 18, true, true)
		m.body.addCylinder(mdlpVec3{center.x, y1, center.z}, mdlpVec3{center.x, y1 + length*0.08, center.z}, radius*0.96, radius*0.72, 18, false, true)
		// Axial cooling fins around stator.
		for i := 0; i < 12; i++ {
			ang := float64(i) * 2 * math.Pi / 12.0
			ux := mdlpVec3{math.Cos(ang), 0, math.Sin(ang)}
			uz := mdlpVec3{-math.Sin(ang), 0, math.Cos(ang)}
			finC := mdlpVec3{center.x + ux.x*(radius+0.005), center.y, center.z + ux.z*(radius+0.005)}
			m.body.addOrientedBox(finC, ux, mdlpVec3{0, 1, 0}, uz, 0.010, length*0.86, 0.004)
		}
		// Side electrical junction box.
		m.grip.addBox(center.x+radius+0.018, center.y+length*0.08, center.z, 0.036, 0.056, 0.048)
		return
	}
	z0 := center.z - length*0.5
	z1 := center.z + length*0.5
	m.body.addCylinder(mdlpVec3{center.x, center.y, z0}, mdlpVec3{center.x, center.y, z1}, radius, radius, 18, true, true)
	m.grip.addCylinder(mdlpVec3{center.x, center.y, z0 - length*0.14}, mdlpVec3{center.x, center.y, z0}, radius*0.92, radius*1.02, 18, true, true)
}

func mdlpAddVise(m *mdlpMats, tableTopY, cx, cz, sc float64, rng *mdlpRNG) {
	// Cast-iron vise base & guide rails.
	baseH := 0.022 * sc
	viseW := 0.13 * sc
	viseL := 0.19 * sc
	m.body.addBoxRange(cx-viseW*0.5, tableTopY, cz-viseL*0.5, cx+viseW*0.5, tableTopY+baseH, cz+viseL*0.5)
	// Mounting ears on left/right sides.
	m.body.addBoxRange(cx-viseW*0.64, tableTopY, cz-viseL*0.25, cx+viseW*0.64, tableTopY+baseH*0.65, cz+viseL*0.25)

	// Clamped metal workpiece block centered under the drill bit.
	blockW := 0.078 * sc
	blockH := 0.038 * sc
	blockD := (0.044 + rng.rangeF(-0.004, 0.006)) * sc
	m.steel.addBoxRange(cx-blockW*0.5, tableTopY+baseH, cz-blockD*0.5, cx+blockW*0.5, tableTopY+baseH+blockH, cz+blockD*0.5)

	// Fixed rear jaw & sliding front jaw clamping the workpiece.
	jawH := 0.044 * sc
	jawT := 0.022 * sc
	jawW := viseW * 0.92
	m.body.addBoxRange(cx-jawW*0.5, tableTopY+baseH, cz-blockD*0.5-jawT, cx+jawW*0.5, tableTopY+baseH+jawH, cz-blockD*0.5)
	m.body.addBoxRange(cx-jawW*0.5, tableTopY+baseH, cz+blockD*0.5, cx+jawW*0.5, tableTopY+baseH+jawH, cz+blockD*0.5+jawT)
	// Hardened steel jaw face plates.
	m.steel.addBoxRange(cx-jawW*0.48, tableTopY+baseH+0.004*sc, cz-blockD*0.5-0.005*sc, cx+jawW*0.48, tableTopY+baseH+jawH-0.002*sc, cz-blockD*0.5)
	m.steel.addBoxRange(cx-jawW*0.48, tableTopY+baseH+0.004*sc, cz+blockD*0.5, cx+jawW*0.48, tableTopY+baseH+jawH-0.002*sc, cz+blockD*0.5+0.005*sc)

	// Lead screw & chrome T-bar handle protruding forward (+Z).
	screwY := tableTopY + baseH + jawH*0.45
	screwEndZ := cz + viseL*0.5 + 0.055*sc
	m.chrome.addCylinder(mdlpVec3{cx, screwY, cz + blockD*0.5 + jawT}, mdlpVec3{cx, screwY, screwEndZ}, 0.008*sc, 0.008*sc, 10, false, true)
	m.chrome.addCylinder(mdlpVec3{cx - 0.055*sc, screwY, screwEndZ - 0.008*sc}, mdlpVec3{cx + 0.055*sc, screwY, screwEndZ - 0.008*sc}, 0.0055*sc, 0.0055*sc, 8, true, true)
	m.grip.addSphere(mdlpVec3{cx - 0.055*sc, screwY, screwEndZ - 0.008*sc}, 0.009*sc, 6, 8)
	m.grip.addSphere(mdlpVec3{cx + 0.055*sc, screwY, screwEndZ - 0.008*sc}, 0.009*sc, 6, 8)
}

func mdlpAddChuckGuard(m *mdlpMats, mountY, cx, cz, radius, height float64) {
	// Flip-down mounting hinge arm from spindle housing front.
	m.grip.addBox(cx, mountY, cz+radius*0.65, 0.024, 0.020, radius*0.75)
	m.chrome.addCylinder(mdlpVec3{cx - 0.020, mountY, cz + radius*0.95}, mdlpVec3{cx + 0.020, mountY, cz + radius*0.95}, 0.005, 0.005, 8, true, true)
	// Curved transparent acrylic chuck shield wrapping the front 200 degrees around +Z.
	startAng := -0.10 * math.Pi // right-rear
	endAng := 1.10 * math.Pi    // left-rear (centered at +pi/2 = +Z)
	m.shield.addArcShield(mdlpVec3{cx, mountY - height*0.52, cz}, radius, height, startAng, endAng, 16)
}

func mdlpAddHandwheel(m *mdlpMats, center, axis mdlpVec3, radius, rimR float64, spokes int, crankPhase float64) {
	ax := axis.norm()
	m.chrome.addTorus(center, ax, radius, rimR, 20, 8)
	m.steel.addCylinder(center.sub(ax.mul(rimR*1.4)), center.add(ax.mul(rimR*1.4)), rimR*2.1, rimR*2.1, 12, true, true)

	u, v := mdlpBasisFromAxis(ax)
	for i := 0; i < spokes; i++ {
		ang := crankPhase + float64(i)*2*math.Pi/float64(spokes)
		dir := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		m.chrome.addCylinder(center, center.add(dir.mul(radius)), rimR*0.68, rimR*0.62, 8, false, false)
	}
	// Revolving black crank handle on outer rim.
	crankDir := u.mul(math.Cos(crankPhase)).add(v.mul(math.Sin(crankPhase)))
	crankBase := center.add(crankDir.mul(radius * 0.88))
	m.grip.addCylinder(crankBase, crankBase.add(ax.mul(radius*0.65)), rimR*0.95, rimR*0.85, 8, true, true)
}

func mdlpAddGear(sub *mdlpSubmesh, center, axis mdlpVec3, pitchR, thickness float64, teeth int, boreR float64) {
	ax := axis.norm()
	halfT := thickness * 0.5
	p0 := center.sub(ax.mul(halfT))
	p1 := center.add(ax.mul(halfT))
	sub.addCylinder(p0, p1, pitchR*0.88, pitchR*0.88, teeth*2, true, true)
	if boreR > 0 {
		sub.addCylinder(center.sub(ax.mul(halfT*1.25)), center.add(ax.mul(halfT*1.25)), boreR*1.35, boreR*1.35, 12, true, true)
	}
	u, v := mdlpBasisFromAxis(ax)
	toothH := pitchR * 0.22
	toothW := (2 * math.Pi * pitchR / float64(teeth)) * 0.44
	for i := 0; i < teeth; i++ {
		ang := float64(i) * 2 * math.Pi / float64(teeth)
		rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		tan := u.mul(-math.Sin(ang)).add(v.mul(math.Cos(ang)))
		tc := center.add(rad.mul(pitchR * 0.94))
		sub.addOrientedBox(tc, rad, ax, tan, toothH, thickness*0.92, toothW)
	}
}

func mdlpAddSlottedPlate(sub *mdlpSubmesh, cx, bottomY, cz, sx, sy, sz float64, slots int, alongX bool) {
	if slots <= 0 {
		sub.addBoxRange(cx-sx*0.5, bottomY, cz-sz*0.5, cx+sx*0.5, bottomY+sy, cz+sz*0.5)
		return
	}
	// Split plate into raised machined ribs separated by T-slot channels.
	ribs := slots + 1
	slotGap := 0.014
	if alongX {
		totalGap := slotGap * float64(slots)
		ribD := (sz - totalGap) / float64(ribs)
		if ribD <= 0.005 {
			sub.addBoxRange(cx-sx*0.5, bottomY, cz-sz*0.5, cx+sx*0.5, bottomY+sy, cz+sz*0.5)
			return
		}
		zCur := cz - sz*0.5
		for i := 0; i < ribs; i++ {
			sub.addBoxRange(cx-sx*0.5, bottomY, zCur, cx+sx*0.5, bottomY+sy, zCur+ribD)
			zCur += ribD + slotGap
		}
		return
	}
	totalGap := slotGap * float64(slots)
	ribW := (sx - totalGap) / float64(ribs)
	if ribW <= 0.005 {
		sub.addBoxRange(cx-sx*0.5, bottomY, cz-sz*0.5, cx+sx*0.5, bottomY+sy, cz+sz*0.5)
		return
	}
	xCur := cx - sx*0.5
	for i := 0; i < ribs; i++ {
		sub.addBoxRange(xCur, bottomY, cz-sz*0.5, xCur+ribW, bottomY+sy, cz+sz*0.5)
		xCur += ribW + slotGap
	}
}

// ---------------------------------------------------------------------------
// Geometry Builder Primitives & Deterministic RNG
// ---------------------------------------------------------------------------

type mdlpVec3 struct {
	x, y, z float64
}

func (v mdlpVec3) add(o mdlpVec3) mdlpVec3 { return mdlpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mdlpVec3) sub(o mdlpVec3) mdlpVec3 { return mdlpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mdlpVec3) mul(s float64) mdlpVec3  { return mdlpVec3{v.x * s, v.y * s, v.z * s} }
func (v mdlpVec3) dot(o mdlpVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mdlpVec3) cross(o mdlpVec3) mdlpVec3 {
	return mdlpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mdlpVec3) len() float64 { return math.Sqrt(v.dot(v)) }
func (v mdlpVec3) norm() mdlpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mdlpVec3{0, 1, 0}
	}
	return v.mul(1.0 / l)
}
func (v mdlpVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mdlpBasisFromAxis(axis mdlpVec3) (mdlpVec3, mdlpVec3) {
	ax := axis.norm()
	ref := mdlpVec3{0, 1, 0}
	if math.Abs(ax.dot(ref)) > 0.92 {
		ref = mdlpVec3{1, 0, 0}
	}
	u := ref.cross(ax).norm()
	v := ax.cross(u).norm()
	return u, v
}

func mdlpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

type mdlpRNG struct {
	state uint64
}

func mdlpNewRNG(seed int64) *mdlpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mdlpRNG{state: s}
}

func (r *mdlpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdlpRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / float64(uint64(1)<<53))
}

func (r *mdlpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mdlpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdlpSubmesh) addVert(p, n mdlpVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, n.norm().to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mdlpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mdlpSubmesh) addQuad(p0, p1, p2, p3 mdlpVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mdlpSubmesh) addBoxRange(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	s.addBox(0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1), x1-x0, y1-y0, z1-z0)
}

func (s *mdlpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(mdlpVec3{cx, cy, cz}, mdlpVec3{1, 0, 0}, mdlpVec3{0, 1, 0}, mdlpVec3{0, 0, 1}, sx, sy, sz)
}

func (s *mdlpSubmesh) addOrientedBox(c, ux, uy, uz mdlpVec3, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx := ux.mul(sx * 0.5)
	hy := uy.mul(sy * 0.5)
	hz := uz.mul(sz * 0.5)

	p := func(dx, dy, dz float64) mdlpVec3 {
		return c.add(hx.mul(dx)).add(hy.mul(dy)).add(hz.mul(dz))
	}

	// +Z front
	s.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, 1, 1)
	// -Z back
	s.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, 1, 1)
	// +X right
	s.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, 1, 1)
	// -X left
	s.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, 1, 1)
	// +Y top
	s.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, 1, 1)
	// -Y bottom
	s.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, 1, 1)
}

func (s *mdlpSubmesh) addCylinder(p0, p1 mdlpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-7 {
		return
	}
	ax := axis.mul(1.0 / h)
	u, v := mdlpBasisFromAxis(ax)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := f * 2 * math.Pi
		rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		n := rad.add(ax.mul(slope)).norm()
		ring0[i] = s.addVert(p0.add(rad.mul(r0)), n, f, 0)
		ring1[i] = s.addVert(p1.add(rad.mul(r1)), n, f, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := ax.mul(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			capRing[i] = s.addVert(p0.add(rad.mul(r0)), n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := s.addVert(p1, ax, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			capRing[i] = s.addVert(p1.add(rad.mul(r1)), ax, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (s *mdlpSubmesh) addSphere(center mdlpVec3, r float64, rings, segs int) {
	if r <= 1e-7 {
		return
	}
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for ir := 0; ir <= rings; ir++ {
		vf := float64(ir) / float64(rings)
		phi := vf * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		row := make([]uint32, segs+1)
		for is := 0; is <= segs; is++ {
			uf := float64(is) / float64(segs)
			theta := uf * 2 * math.Pi
			n := mdlpVec3{sinP * math.Cos(theta), cosP, sinP * math.Sin(theta)}
			row[is] = s.addVert(center.add(n.mul(r)), n, uf, vf)
		}
		grid[ir] = row
	}
	for ir := 0; ir < rings; ir++ {
		for is := 0; is < segs; is++ {
			a := grid[ir][is]
			b := grid[ir+1][is]
			c := grid[ir+1][is+1]
			d := grid[ir][is+1]
			if ir > 0 {
				s.addTri(a, d, b)
			}
			if ir < rings-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

func (s *mdlpSubmesh) addTorus(center, axis mdlpVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 4 {
		minSegs = 4
	}
	ax := axis.norm()
	u, v := mdlpBasisFromAxis(ax)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		uf := float64(i) / float64(majSegs)
		aMaj := uf * 2 * math.Pi
		rad := u.mul(math.Cos(aMaj)).add(v.mul(math.Sin(aMaj)))
		ringCenter := center.add(rad.mul(majorR))
		row := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			vf := float64(j) / float64(minSegs)
			aMin := vf * 2 * math.Pi
			n := rad.mul(math.Cos(aMin)).add(ax.mul(math.Sin(aMin))).norm()
			row[j] = s.addVert(ringCenter.add(n.mul(minorR)), n, uf, vf)
		}
		grid[i] = row
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *mdlpSubmesh) addArcShield(center mdlpVec3, radius, height, startAng, endAng float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	y0 := center.y - height*0.5
	y1 := center.y + height*0.5
	bot := make([]uint32, segs+1)
	top := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		f := float64(i) / float64(segs)
		ang := startAng + (endAng-startAng)*f
		nx := math.Cos(ang)
		nz := math.Sin(ang)
		n := mdlpVec3{nx, 0, nz}
		bot[i] = s.addVert(mdlpVec3{center.x + nx*radius, y0, center.z + nz*radius}, n, f, 0)
		top[i] = s.addVert(mdlpVec3{center.x + nx*radius, y1, center.z + nz*radius}, n, f, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(bot[i], top[i+1], bot[i+1])
		s.addTri(bot[i], top[i], top[i+1])
	}
}

func (s *mdlpSubmesh) addTwistBit(topCenter mdlpVec3, length, radius float64, flutes, segs int) {
	if segs < 8 {
		segs = 8
	}
	if flutes < 2 {
		flutes = 2
	}
	shankLen := length * 0.25
	fluteLen := length * 0.65
	tipLen := length * 0.10

	// Smooth upper shank inside chuck.
	shankBot := mdlpVec3{topCenter.x, topCenter.y - shankLen, topCenter.z}
	s.addCylinder(shankBot, topCenter, radius, radius, segs, false, true)

	// Helically fluted section.
	rings := 10
	grid := make([][]uint32, rings+1)
	for ir := 0; ir <= rings; ir++ {
		t := float64(ir) / float64(rings)
		y := shankBot.y - t*fluteLen
		twist := t * 2.5 * math.Pi
		row := make([]uint32, segs+1)
		for is := 0; is <= segs; is++ {
			uf := float64(is) / float64(segs)
			ang := uf * 2 * math.Pi
			groove := 0.5 + 0.5*math.Cos(float64(flutes)*(ang+twist))
			r := radius * (0.72 + 0.28*groove)
			nx := math.Cos(ang)
			nz := math.Sin(ang)
			row[is] = s.addVert(mdlpVec3{topCenter.x + nx*r, y, topCenter.z + nz*r}, mdlpVec3{nx, 0, nz}, uf, t)
		}
		grid[ir] = row
	}
	for ir := 0; ir < rings; ir++ {
		for is := 0; is < segs; is++ {
			a := grid[ir][is]
			b := grid[ir+1][is]
			c := grid[ir+1][is+1]
			d := grid[ir][is+1]
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}

	// Conical cutting tip.
	fluteBot := mdlpVec3{topCenter.x, shankBot.y - fluteLen, topCenter.z}
	tipPt := mdlpVec3{topCenter.x, fluteBot.y - tipLen, topCenter.z}
	s.addCylinder(tipPt, fluteBot, radius*0.08, radius*0.85, segs, true, false)
}
