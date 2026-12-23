package meshar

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	martgDefaultStyle = "howitzer"
	martgDefaultElev  = 15.0
	martgDefaultSeed  = int64(1)
	martgEmissiveMul  = 2.6
)

var MeshartillerygunCommand = &clikit.Command{
	Name:    "meshartillerygun",
	Summary: "Generate procedural field artillery howitzer, WWII anti-tank gun with sloped shield, and sci-fi railgun siege cannon GLBs",
	Define:  martgDefine,
}

type martgOptions struct {
	Style    string
	Width    float64
	Length   float64
	Height   float64
	Elev     float64
	Material string
	Seed     int64
}

type martgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Length    float64    `json:"length"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type martgResult struct {
	clikit.Result
	martgReport
}

func martgDefaultOptions() martgOptions {
	return martgOptions{
		Style:    martgDefaultStyle,
		Width:    0,
		Length:   0,
		Height:   0,
		Elev:     martgDefaultElev,
		Material: "",
		Seed:     martgDefaultSeed,
	}
}

func martgDefaultMaterialForStyle(style string) string {
	switch style {
	case "wwii":
		return "german_gray"
	case "railgun":
		return "scifi_dark"
	default:
		return "olive"
	}
}

func martgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := martgDefaultOptions()
	var (
		outPath  string
		style    string
		width    float64
		length   float64
		height   float64
		elev     float64
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "artillery `style`: howitzer, wwii, or railgun")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` in meters (0 uses style default; 1.2..8.0)")
	fs.Float64Var(&length, "length", defaults.Length, "target overall `length` in meters (0 uses style default; 2.5..16.0)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 1.0..6.0)")
	fs.Float64Var(&elev, "elev", defaults.Elev, "barrel elevation `angle` in degrees (-5..70)")
	fs.StringVar(&material, "material", defaults.Material, "material `preset`: olive, desert, german_gray, winter, scifi_dark, or scifi_white (default: style preset)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh artillerygun takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh artillerygun needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "howitzer", "wwii", "railgun":
		default:
			return clikit.Usagef("-style must be howitzer, wwii, or railgun, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 1.2 || width > 8.0)) {
			return clikit.Usagef("-width must be 0 or in [1.2, 8.0], got %v", width)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 2.5 || length > 16.0)) {
			return clikit.Usagef("-length must be 0 or in [2.5, 16.0], got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 1.0 || height > 6.0)) {
			return clikit.Usagef("-height must be 0 or in [1.0, 6.0], got %v", height)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < -5.0 || elev > 70.0 {
			return clikit.Usagef("-elev must be in [-5, 70], got %v", elev)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" {
			switch material {
			case "olive", "desert", "german_gray", "winter", "scifi_dark", "scifi_white":
			default:
				return clikit.Usagef("-material must be olive, desert, german_gray, winter, scifi_dark, or scifi_white, got %q", material)
			}
		}

		opts := martgOptions{
			Style:    style,
			Width:    width,
			Length:   length,
			Height:   height,
			Elev:     elev,
			Material: material,
			Seed:     seed,
		}

		rep, err := martgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := martgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshartillerygun"},
			martgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, elev=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Height, rep.Length, rep.Elev, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & palette presets ---

type martgMaterials struct {
	hull     *martgSubmesh
	hullDark *martgSubmesh
	gunmetal *martgSubmesh
	chrome   *martgSubmesh
	rubber   *martgSubmesh
	brass    *martgSubmesh
	optics   *martgSubmesh
	emissive *martgSubmesh
}

func martgNewMaterials() *martgMaterials {
	return &martgMaterials{
		hull:     &martgSubmesh{},
		hullDark: &martgSubmesh{},
		gunmetal: &martgSubmesh{},
		chrome:   &martgSubmesh{},
		rubber:   &martgSubmesh{},
		brass:    &martgSubmesh{},
		optics:   &martgSubmesh{},
		emissive: &martgSubmesh{},
	}
}

func (m *martgMaterials) allSubmeshes() []*martgSubmesh {
	return []*martgSubmesh{
		m.hull,
		m.hullDark,
		m.gunmetal,
		m.chrome,
		m.rubber,
		m.brass,
		m.optics,
		m.emissive,
	}
}

type martgPalette struct {
	hullColor     math3d.Vec4
	hullRough     float32
	hullMetal     float32
	hullDarkColor math3d.Vec4
	hullDarkRough float32
	hullDarkMetal float32
	gunmetalColor math3d.Vec4
	emissiveColor math3d.Vec3
}

func martgPaletteForMaterial(preset string) martgPalette {
	switch preset {
	case "desert":
		return martgPalette{
			hullColor:     math3d.Vec4{X: 0.68, Y: 0.59, Z: 0.43, W: 1.0},
			hullRough:     0.64,
			hullMetal:     0.22,
			hullDarkColor: math3d.Vec4{X: 0.45, Y: 0.39, Z: 0.28, W: 1.0},
			hullDarkRough: 0.68,
			hullDarkMetal: 0.30,
			gunmetalColor: math3d.Vec4{X: 0.22, Y: 0.22, Z: 0.23, W: 1.0},
			emissiveColor: math3d.Vec3{X: 1.0, Y: 0.56, Z: 0.14},
		}
	case "german_gray":
		return martgPalette{
			hullColor:     math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.30, W: 1.0},
			hullRough:     0.58,
			hullMetal:     0.32,
			hullDarkColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
			hullDarkRough: 0.62,
			hullDarkMetal: 0.40,
			gunmetalColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
			emissiveColor: math3d.Vec3{X: 0.95, Y: 0.32, Z: 0.12},
		}
	case "winter":
		return martgPalette{
			hullColor:     math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.84, W: 1.0},
			hullRough:     0.68,
			hullMetal:     0.15,
			hullDarkColor: math3d.Vec4{X: 0.48, Y: 0.51, Z: 0.54, W: 1.0},
			hullDarkRough: 0.62,
			hullDarkMetal: 0.28,
			gunmetalColor: math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.22, W: 1.0},
			emissiveColor: math3d.Vec3{X: 0.22, Y: 0.78, Z: 1.0},
		}
	case "scifi_dark":
		return martgPalette{
			hullColor:     math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.26, W: 1.0},
			hullRough:     0.38,
			hullMetal:     0.72,
			hullDarkColor: math3d.Vec4{X: 0.10, Y: 0.12, Z: 0.15, W: 1.0},
			hullDarkRough: 0.44,
			hullDarkMetal: 0.80,
			gunmetalColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.20, W: 1.0},
			emissiveColor: math3d.Vec3{X: 0.12, Y: 0.82, Z: 1.0},
		}
	case "scifi_white":
		return martgPalette{
			hullColor:     math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
			hullRough:     0.32,
			hullMetal:     0.35,
			hullDarkColor: math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.32, W: 1.0},
			hullDarkRough: 0.42,
			hullDarkMetal: 0.65,
			gunmetalColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0},
			emissiveColor: math3d.Vec3{X: 0.18, Y: 0.68, Z: 1.0},
		}
	default: // olive
		return martgPalette{
			hullColor:     math3d.Vec4{X: 0.27, Y: 0.33, Z: 0.21, W: 1.0},
			hullRough:     0.60,
			hullMetal:     0.26,
			hullDarkColor: math3d.Vec4{X: 0.17, Y: 0.21, Z: 0.14, W: 1.0},
			hullDarkRough: 0.64,
			hullDarkMetal: 0.34,
			gunmetalColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.18, W: 1.0},
			emissiveColor: math3d.Vec3{X: 0.15, Y: 0.88, Z: 0.62},
		}
	}
}

func martgBuild(opts martgOptions) (*scenemodel.Built, martgReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	switch style {
	case "howitzer", "wwii", "railgun":
	default:
		return nil, martgReport{}, fmt.Errorf("gen mesh artillerygun: unknown style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, martgReport{}, errors.New("gen mesh artillerygun: width must be finite and >= 0")
	}
	if math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) || opts.Length < 0 {
		return nil, martgReport{}, errors.New("gen mesh artillerygun: length must be finite and >= 0")
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, martgReport{}, errors.New("gen mesh artillerygun: height must be finite and >= 0")
	}
	if math.IsNaN(opts.Elev) || math.IsInf(opts.Elev, 0) || opts.Elev < -5.0 || opts.Elev > 70.0 {
		return nil, martgReport{}, fmt.Errorf("gen mesh artillerygun: elev must be in [-5, 70], got %v", opts.Elev)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = martgDefaultMaterialForStyle(style)
	}
	switch matPreset {
	case "olive", "desert", "german_gray", "winter", "scifi_dark", "scifi_white":
	default:
		return nil, martgReport{}, fmt.Errorf("gen mesh artillerygun: unknown material preset %q", opts.Material)
	}

	rng := martgNewRNG(opts.Seed)
	staticMats := martgNewMaterials()
	elevMats := martgNewMaterials()

	var pivotY, pivotZ float64
	switch style {
	case "howitzer":
		pivotY, pivotZ = martgBuildHowitzer(staticMats, elevMats, rng)
	case "wwii":
		pivotY, pivotZ = martgBuildWWII(staticMats, elevMats, rng)
	case "railgun":
		pivotY, pivotZ = martgBuildRailgun(staticMats, elevMats, rng)
	}

	// Pitch the elevating mass (barrel, cradle, breech, recoil cylinders) around the trunnion axis.
	if math.Abs(opts.Elev) > 1e-6 {
		elevRad := opts.Elev * math.Pi / 180.0
		for _, sub := range elevMats.allSubmeshes() {
			sub.rotateXPivot(pivotY, pivotZ, elevRad)
		}
	}

	baseList := staticMats.allSubmeshes()
	elevList := elevMats.allSubmeshes()
	for i := range baseList {
		baseList[i].appendSubmesh(elevList[i])
	}

	// Apply optional target overall dimension scaling.
	rawMin, rawMax := martgComputeBounds(baseList)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawL := rawMax[2] - rawMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Length > 0 && rawL > 1e-6 {
		sz = opts.Length / rawL
	}
	if math.Abs(sx-1.0) > 1e-6 || math.Abs(sy-1.0) > 1e-6 || math.Abs(sz-1.0) > 1e-6 {
		for _, sub := range baseList {
			sub.scaleNonUniform(sx, sy, sz)
		}
	}

	// Ground cleanly onto Y=0.
	curMin, _ := martgComputeBounds(baseList)
	if !math.IsInf(curMin[1], 0) && curMin[1] != 0 {
		shift := float32(-curMin[1])
		for _, sub := range baseList {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := martgPaletteForMaterial(matPreset)
	type matEntry struct {
		sub *martgSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: staticMats.hull,
			mat: scenemodel.Material{
				Name:      "artillery_hull_" + matPreset,
				BaseColor: pal.hullColor,
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			sub: staticMats.hullDark,
			mat: scenemodel.Material{
				Name:      "artillery_trim_" + matPreset,
				BaseColor: pal.hullDarkColor,
				Roughness: pal.hullDarkRough,
				Metallic:  pal.hullDarkMetal,
			},
		},
		{
			sub: staticMats.gunmetal,
			mat: scenemodel.Material{
				Name:      "artillery_gunmetal",
				BaseColor: pal.gunmetalColor,
				Roughness: 0.36,
				Metallic:  0.86,
			},
		},
		{
			sub: staticMats.chrome,
			mat: scenemodel.Material{
				Name:      "artillery_chrome",
				BaseColor: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.85, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.94,
			},
		},
		{
			sub: staticMats.rubber,
			mat: scenemodel.Material{
				Name:      "artillery_rubber",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: staticMats.brass,
			mat: scenemodel.Material{
				Name:      "artillery_brass",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.24, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: staticMats.optics,
			mat: scenemodel.Material{
				Name:      "artillery_optics",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.26, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			sub: staticMats.emissive,
			mat: scenemodel.Material{
				Name:      "artillery_rail_glow",
				BaseColor: math3d.Vec4{X: pal.emissiveColor.X, Y: pal.emissiveColor.Y, Z: pal.emissiveColor.Z, W: 1.0},
				Roughness: 0.15,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: pal.emissiveColor.X * martgEmissiveMul,
					Y: pal.emissiveColor.Y * martgEmissiveMul,
					Z: pal.emissiveColor.Z * martgEmissiveMul,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "artillery_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, martgReport{}, fmt.Errorf("gen mesh artillerygun: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := martgComputeBounds(baseList)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = martgCleanVec3(bMin)
	bMax = martgCleanVec3(bMax)

	rep := martgReport{
		Style:     style,
		Material:  matPreset,
		Width:     martgRound4(bMax[0] - bMin[0]),
		Length:    martgRound4(bMax[2] - bMin[2]),
		Height:    martgRound4(bMax[1] - bMin[1]),
		Elev:      martgRound4(opts.Elev),
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func martgWriteGLB(outPath string, opts martgOptions) (martgReport, error) {
	built, rep, err := martgBuild(opts)
	if err != nil {
		return martgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return martgReport{}, fmt.Errorf("gen mesh artillerygun: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return martgReport{}, fmt.Errorf("gen mesh artillerygun: mkdir: %w", err)
	}
	if err := martgWriteFileAtomic(outPath, glbBytes); err != nil {
		return martgReport{}, fmt.Errorf("gen mesh artillerygun: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func martgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshartillerygun-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

// =============================================================================
// Style 1: Modern Towed 155mm Split-Trail Field Howitzer
// =============================================================================

func martgBuildHowitzer(st, el *martgMaterials, rng *martgRNG) (float64, float64) {
	const (
		wheelR    = 0.48
		wheelW    = 0.27
		wheelX    = 1.06
		axleY     = wheelR
		axleZ     = 0.04
		trunnionY = 1.14
		trunnionZ = -0.04
	)

	// --- Lower Carriage, Axle & Twin Rubber Tires ---
	martgAddCylinder(st.hullDark, martgVec3{-wheelX, axleY, axleZ}, martgVec3{wheelX, axleY, axleZ}, 0.095, 0.095, 16, true)
	martgAddBox(st.hull, 0, axleY+0.04, axleZ, 1.48, 0.24, 0.46)
	martgAddBox(st.hullDark, 0, axleY-0.08, axleZ, 1.10, 0.12, 0.52)

	// Central firing baseplate / recoil jack under carriage.
	martgAddCylinder(st.hullDark, martgVec3{0, 0.0, axleZ}, martgVec3{0, 0.07, axleZ}, 0.42, 0.38, 16, true)
	martgAddCylinder(st.chrome, martgVec3{0, 0.07, axleZ}, martgVec3{0, axleY - 0.12, axleZ}, 0.09, 0.09, 12, false)

	// Twin carriage wheels with lug treads and brake drums.
	for _, side := range []float64{-1, 1} {
		martgAddWheel(st, side*wheelX, axleY, axleZ, wheelR, wheelW, 18, 8)
		// Hydraulic suspension swing-arm & brake housing.
		martgAddCylinder(st.gunmetal, martgVec3{side * (wheelX - 0.22), axleY, axleZ}, martgVec3{side * (wheelX - 0.12), axleY, axleZ}, 0.22, 0.22, 16, true)
		martgAddOrientedBox(st.hull, martgVec3{side * (wheelX - 0.26), axleY + 0.14, axleZ - 0.06},
			martgVec3{1, 0, 0}, martgVec3{0, 1, 0}, martgVec3{0, 0, 1}, 0.07, 0.18, 0.14)
	}

	// --- Forward Stabilizer Outriggers ---
	for _, side := range []float64{-1, 1} {
		pStart := martgVec3{side * 0.48, axleY + 0.04, axleZ + 0.20}
		pKnee := martgVec3{side * 0.88, 0.36, 1.05}
		pPad := martgVec3{side * 0.96, 0.06, 1.18}
		martgAddBeamBetween(st.hull, pStart, pKnee, 0.11, 0.13)
		martgAddBeamBetween(st.hullDark, pKnee, pPad, 0.10, 0.10)
		// Hydraulic leveling cylinder on stabilizer.
		martgAddCylinder(st.hullDark, martgVec3{side * 0.96, 0.22, 1.18}, martgVec3{side * 0.96, 0.46, 1.18}, 0.055, 0.055, 12, true)
		martgAddCylinder(st.chrome, martgVec3{side * 0.96, 0.06, 1.18}, martgVec3{side * 0.96, 0.24, 1.18}, 0.036, 0.036, 12, false)
		// Heavy circular ground footpad resting on Y=0.
		martgAddCylinder(st.gunmetal, martgVec3{side * 0.96, 0.0, 1.18}, martgVec3{side * 0.96, 0.065, 1.18}, 0.24, 0.21, 14, true)
		// Cross-brace back to axle housing.
		martgAddCylinder(st.hullDark, martgVec3{side * 0.38, axleY - 0.06, axleZ + 0.16}, pKnee, 0.038, 0.038, 10, true)
	}

	// --- Splayed Split Trails & Digging Spades ---
	for _, side := range []float64{-1, 1} {
		hinge := martgVec3{side * 0.36, axleY + 0.06, -0.22}
		mid := martgVec3{side * 0.86, 0.36, -1.85}
		tail := martgVec3{side * 1.24, 0.20, -3.45}

		// Main box-section trail beams.
		martgAddBeamBetween(st.hull, hinge, mid, 0.15, 0.19)
		martgAddBeamBetween(st.hull, mid, tail, 0.13, 0.16)

		// Top reinforcing flange strip & hinge pin.
		martgAddCylinder(st.gunmetal, martgVec3{side * 0.36, axleY - 0.08, -0.22}, martgVec3{side * 0.36, axleY + 0.20, -0.22}, 0.055, 0.055, 12, true)
		martgAddBeamBetween(st.hullDark, martgAdd(hinge, martgVec3{0, 0.10, 0}), martgAdd(mid, martgVec3{0, 0.08, 0}), 0.09, 0.035)

		// Trail carrying handles & equipment brackets.
		hBase := martgLerp(mid, tail, 0.55)
		martgAddCylinder(st.gunmetal, martgAdd(hBase, martgVec3{side * 0.09, 0.02, 0.18}), martgAdd(hBase, martgVec3{side * 0.09, 0.02, -0.18}), 0.018, 0.018, 8, true)

		// Forged digging spade anchored to Y=0.
		martgAddSpade(st, tail, side, 0.56, 0.38)

		// Towing lunette ring at the trail tip.
		lunetteCenter := martgAdd(tail, martgVec3{side * 0.06, 0.04, -0.22})
		martgAddTorusOriented(st.gunmetal, lunetteCenter, martgVec3{0, 1, 0}, 0.09, 0.024, 14, 8)
	}

	// --- Upper Carriage, Trunnion Saddle & Gunner Controls ---
	// Turntable azimuth ring.
	martgAddCylinder(st.gunmetal, martgVec3{0, axleY + 0.15, trunnionZ}, martgVec3{0, axleY + 0.25, trunnionZ}, 0.44, 0.44, 20, true)

	// Left and right trunnion cheeks rising to trunnionY.
	for _, side := range []float64{-1, 1} {
		martgAddBox(st.hull, side*0.42, 0.88, trunnionZ, 0.14, 0.56, 0.54)
		// Trunnion bearing cap.
		martgAddCylinder(st.gunmetal, martgVec3{side * 0.51, trunnionY, trunnionZ}, martgVec3{side * 0.34, trunnionY, trunnionZ}, 0.12, 0.12, 16, true)
		// Equilibrator hydro-pneumatic cylinders angled up to cradle.
		martgAddCylinder(st.hullDark, martgVec3{side * 0.48, axleY + 0.22, trunnionZ + 0.22}, martgVec3{side * 0.44, trunnionY - 0.05, trunnionZ + 0.36}, 0.062, 0.062, 12, true)
		martgAddCylinder(st.chrome, martgVec3{side * 0.44, trunnionY - 0.05, trunnionZ + 0.36}, martgVec3{side * 0.42, trunnionY + 0.14, trunnionZ + 0.42}, 0.036, 0.036, 12, false)
	}

	// Left-side gunner station: brass elevation & traverse handwheels + panoramic dial sight.
	martgAddHandwheel(st, martgVec3{-0.60, trunnionY - 0.12, trunnionZ - 0.10}, martgVec3{1, 0, 0}, 0.14, 0.016)
	martgAddHandwheel(st, martgVec3{-0.58, trunnionY - 0.28, trunnionZ + 0.14}, martgVec3{0, 0, 1}, 0.13, 0.016)

	// Panoramic optical dial sight on articulated mast.
	sightBase := martgVec3{-0.52, trunnionY + 0.06, trunnionZ - 0.02}
	sightHead := martgVec3{-0.56, trunnionY + 0.36, trunnionZ - 0.02}
	martgAddCylinder(st.hullDark, sightBase, sightHead, 0.036, 0.032, 12, true)
	martgAddBox(st.gunmetal, sightHead.x, sightHead.y+0.05, sightHead.z, 0.12, 0.14, 0.13)
	martgAddCylinder(st.optics, martgVec3{sightHead.x, sightHead.y + 0.06, sightHead.z + 0.065}, martgVec3{sightHead.x, sightHead.y + 0.06, sightHead.z + 0.085}, 0.038, 0.038, 14, true)
	martgAddCylinder(st.rubber, martgVec3{sightHead.x, sightHead.y + 0.04, sightHead.z - 0.065}, martgVec3{sightHead.x, sightHead.y + 0.04, sightHead.z - 0.11}, 0.028, 0.034, 12, true)

	// --- Elevating Mass (pivoted around trunnionY, trunnionZ) ---
	// Heavy armored cradle trough & slide rails.
	martgAddBox(el.hull, 0, trunnionY-0.02, trunnionZ+0.55, 0.56, 0.30, 2.05)
	martgAddBox(el.hullDark, 0, trunnionY-0.18, trunnionZ+0.45, 0.44, 0.10, 1.80)
	// Elevation gear sector arc under cradle.
	martgAddBox(el.chrome, -0.26, trunnionY-0.28, trunnionZ+0.12, 0.05, 0.24, 0.38)

	// Twin hydro-pneumatic recoil & recuperator cylinders mounted above and below barrel.
	for _, side := range []float64{-1, 1} {
		// Upper recuperator cylinders.
		martgAddCylinder(el.hullDark, martgVec3{side * 0.18, trunnionY + 0.18, trunnionZ - 0.45}, martgVec3{side * 0.18, trunnionY + 0.18, trunnionZ + 1.55}, 0.072, 0.072, 14, true)
		martgAddCylinder(el.chrome, martgVec3{side * 0.18, trunnionY + 0.18, trunnionZ + 1.55}, martgVec3{side * 0.18, trunnionY + 0.18, trunnionZ + 1.98}, 0.042, 0.042, 12, true)
		// Lower recoil buffer cylinders.
		martgAddCylinder(el.gunmetal, martgVec3{side * 0.16, trunnionY - 0.14, trunnionZ - 0.42}, martgVec3{side * 0.16, trunnionY - 0.14, trunnionZ + 1.48}, 0.068, 0.068, 14, true)
		martgAddCylinder(el.chrome, martgVec3{side * 0.16, trunnionY - 0.14, trunnionZ + 1.48}, martgVec3{side * 0.16, trunnionY - 0.14, trunnionZ + 1.85}, 0.040, 0.040, 12, true)
	}
	// Front recoil yoke collar tying piston rods to barrel.
	martgAddBox(el.hullDark, 0, trunnionY+0.02, trunnionZ+1.94, 0.50, 0.46, 0.10)

	// Long 155mm tapered rifled barrel with bore evacuator and hollow muzzle bore.
	barrelY := trunnionY + 0.02
	martgAddCylinder(el.gunmetal, martgVec3{0, barrelY, trunnionZ - 0.35}, martgVec3{0, barrelY, trunnionZ + 1.65}, 0.145, 0.125, 20, true)
	martgAddCylinder(el.gunmetal, martgVec3{0, barrelY, trunnionZ + 1.65}, martgVec3{0, barrelY, trunnionZ + 4.35}, 0.122, 0.102, 20, false)
	// Bore evacuator / fume extractor drum.
	evacZ0 := trunnionZ + 2.35 + rng.rangeFloat(-0.08, 0.08)
	martgAddCylinder(el.hull, martgVec3{0, barrelY, evacZ0}, martgVec3{0, barrelY, evacZ0 + 0.10}, 0.118, 0.165, 18, false)
	martgAddCylinder(el.hull, martgVec3{0, barrelY, evacZ0 + 0.10}, martgVec3{0, barrelY, evacZ0 + 0.62}, 0.165, 0.165, 18, false)
	martgAddCylinder(el.hull, martgVec3{0, barrelY, evacZ0 + 0.62}, martgVec3{0, barrelY, evacZ0 + 0.72}, 0.165, 0.114, 18, false)
	// Hollow muzzle tip section.
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, trunnionZ + 4.25}, martgVec3{0, barrelY, trunnionZ + 4.46}, 0.108, 0.076, 18)

	// Heavy multi-baffle slotted 155mm muzzle brake.
	mbZ := trunnionZ + 4.46
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, mbZ}, martgVec3{0, barrelY, mbZ + 0.12}, 0.155, 0.078, 18)
	// Top and bottom tie bars of muzzle brake.
	martgAddBox(el.gunmetal, 0, barrelY+0.13, mbZ+0.34, 0.24, 0.055, 0.52)
	martgAddBox(el.gunmetal, 0, barrelY-0.13, mbZ+0.34, 0.24, 0.055, 0.52)
	// Two angled side-deflecting baffle plates + front blast ring.
	for _, dz := range []float64{0.24, 0.44} {
		martgAddBox(el.gunmetal, 0, barrelY, mbZ+dz, 0.44, 0.29, 0.055)
		// Central bore collar through baffle.
		martgAddHollowCylinder(el.chrome, martgVec3{0, barrelY, mbZ + dz - 0.032}, martgVec3{0, barrelY, mbZ + dz + 0.032}, 0.10, 0.078, 16)
	}
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, mbZ + 0.56}, martgVec3{0, barrelY, mbZ + 0.66}, 0.165, 0.080, 18)

	// Heavy interrupted-screw breech block, breech ring & operating lever.
	breechZ := trunnionZ - 0.55
	martgAddBox(el.gunmetal, 0, barrelY, breechZ, 0.42, 0.42, 0.42)
	martgAddCylinder(el.chrome, martgVec3{0, barrelY, breechZ - 0.21}, martgVec3{0, barrelY, breechZ - 0.30}, 0.12, 0.11, 16, true)
	// Hinged breech carrier arm & brass operating handle.
	martgAddBox(el.hullDark, 0.23, barrelY-0.02, breechZ-0.18, 0.08, 0.28, 0.12)
	martgAddCylinder(el.brass, martgVec3{0.25, barrelY - 0.14, breechZ - 0.22}, martgVec3{0.42, barrelY - 0.26, breechZ - 0.28}, 0.022, 0.022, 10, true)
	// Loading tray behind breech.
	martgAddBox(el.hullDark, 0, barrelY-0.22, breechZ-0.46, 0.24, 0.04, 0.44)

	return trunnionY, trunnionZ
}

// =============================================================================
// Style 2: WWII Anti-Tank Field Gun with Sloped Gun Shield
// =============================================================================

func martgBuildWWII(st, el *martgMaterials, rng *martgRNG) (float64, float64) {
	const (
		wheelR    = 0.44
		wheelW    = 0.18
		wheelX    = 0.88
		axleY     = wheelR
		axleZ     = 0.06
		trunnionY = 0.86
		trunnionZ = 0.06
	)

	// --- Torsion-Bar Axle & Stamped-Steel Road Wheels ---
	martgAddCylinder(st.hullDark, martgVec3{-wheelX, axleY, axleZ}, martgVec3{wheelX, axleY, axleZ}, 0.075, 0.075, 16, true)
	martgAddBox(st.hull, 0, axleY+0.02, axleZ, 1.24, 0.18, 0.26)

	for _, side := range []float64{-1, 1} {
		martgAddWheel(st, side*wheelX, axleY, axleZ, wheelR, wheelW, 14, 6)
		// Brake drum & stamped fender lip.
		martgAddCylinder(st.gunmetal, martgVec3{side * (wheelX - 0.14), axleY, axleZ}, martgVec3{side * (wheelX - 0.08), axleY, axleZ}, 0.18, 0.18, 14, true)
	}

	// --- Splayed Split Tubular/Riveted Trails & Hinged Spades ---
	for _, side := range []float64{-1, 1} {
		hinge := martgVec3{side * 0.28, axleY, -0.14}
		mid := martgVec3{side * 0.72, 0.28, -1.55}
		tail := martgVec3{side * 1.04, 0.16, -2.92}

		// Tapered riveted box trails.
		martgAddBeamBetween(st.hull, hinge, mid, 0.11, 0.14)
		martgAddBeamBetween(st.hull, mid, tail, 0.095, 0.12)
		// Trail hinge pivot pin.
		martgAddCylinder(st.gunmetal, martgVec3{side * 0.28, axleY - 0.10, -0.14}, martgVec3{side * 0.28, axleY + 0.14, -0.14}, 0.045, 0.045, 12, true)
		// Lifting handles near rear of trail.
		hPos := martgLerp(mid, tail, 0.65)
		martgAddCylinder(st.gunmetal, martgAdd(hPos, martgVec3{side * 0.075, 0.03, 0.16}), martgAdd(hPos, martgVec3{side * 0.075, 0.03, -0.16}), 0.016, 0.016, 8, true)

		// Hinged digging spades grounded on Y=0.
		martgAddSpade(st, tail, side, 0.44, 0.30)

		// Towing lunette ring.
		lunette := martgAdd(tail, martgVec3{side * 0.04, 0.03, -0.18})
		martgAddTorusOriented(st.gunmetal, lunette, martgVec3{0, 1, 0}, 0.075, 0.020, 12, 8)
	}

	// Ammunition/tool stowage box mounted on the right trail leg.
	martgAddOrientedBox(st.hullDark, martgVec3{0.62, 0.40, -1.20},
		martgUnit(martgVec3{0.94, 0, -0.34}), martgVec3{0, 1, 0}, martgUnit(martgVec3{0.34, 0, 0.94}),
		0.11, 0.10, 0.24)

	// --- Upper Carriage & Prominent Sloped Multi-Plate Armored Gun Shield ---
	for _, side := range []float64{-1, 1} {
		martgAddBox(st.hull, side*0.26, 0.68, trunnionZ, 0.10, 0.42, 0.38)
		martgAddCylinder(st.gunmetal, martgVec3{side * 0.33, trunnionY, trunnionZ}, martgVec3{side * 0.19, trunnionY, trunnionZ}, 0.09, 0.09, 14, true)
	}

	// Sloped front gun shield (PaK 40 style: twin spaced armor look, angled back ~28 deg).
	shieldTilt := 28.0 * math.Pi / 180.0
	shieldUp := martgVec3{0, math.Cos(shieldTilt), -math.Sin(shieldTilt)}
	shieldFwd := martgVec3{0, math.Sin(shieldTilt), math.Cos(shieldTilt)}
	shieldRight := martgVec3{1, 0, 0}

	// Left and right main shield plates leaving a clean central slot for the barrel & sleigh.
	for _, side := range []float64{-1, 1} {
		plateCenter := martgVec3{side * 0.52, 0.88, axleZ + 0.34}
		martgAddOrientedBox(st.hull, plateCenter, shieldRight, shieldUp, shieldFwd, 0.34, 0.48, 0.028)

		// Angled outer cheek wing folded backward for flank protection.
		wingAng := side * 34.0 * math.Pi / 180.0
		wingRight := martgVec3{math.Cos(wingAng), 0, -math.Sin(wingAng)}
		wingFwd := martgVec3{math.Sin(wingAng), 0, math.Cos(wingAng)}
		wingUp := martgUnit(martgCross(wingFwd, wingRight))
		wingCenter := martgVec3{side * 0.94, 0.86, axleZ + 0.22}
		martgAddOrientedBox(st.hull, wingCenter, wingRight, wingUp, wingFwd, 0.16, 0.44, 0.024)

		// Rivet row along the front shield edge.
		rivets := 4 + rng.intn(2)
		for r := 0; r < rivets; r++ {
			t := -0.34 + 0.68*float64(r)/float64(rivets-1)
			rp := martgAdd(plateCenter, martgAdd(martgScale(shieldUp, t), martgScale(shieldFwd, 0.032)))
			rp.x += side * 0.26
			martgAddCylinder(st.gunmetal, rp, martgAdd(rp, martgScale(shieldFwd, 0.015)), 0.016, 0.014, 8, true)
		}
	}
	// Upper center bridge plate above the barrel cutout.
	martgAddOrientedBox(st.hull, martgVec3{0, 1.24, axleZ + 0.16}, shieldRight, shieldUp, shieldFwd, 0.24, 0.12, 0.028)
	// Armored lower apron hanging beneath the axle.
	martgAddOrientedBox(st.hullDark, martgVec3{0, 0.28, axleZ + 0.34},
		martgVec3{1, 0, 0}, martgUnit(martgVec3{0, 0.96, 0.28}), martgUnit(martgVec3{0, -0.28, 0.96}),
		0.66, 0.14, 0.022)
	// Gun sight aperture visor flap on left shield plate.
	martgAddOrientedBox(st.hullDark, martgVec3{-0.42, 1.02, axleZ + 0.31}, shieldRight, shieldUp, shieldFwd, 0.10, 0.11, 0.036)

	// Gunner controls (left side): twin brass handwheels, curved shoulder brace, telescopic sight.
	martgAddHandwheel(st, martgVec3{-0.42, trunnionY - 0.14, trunnionZ - 0.24}, martgVec3{1, 0, 0}, 0.12, 0.015)
	martgAddHandwheel(st, martgVec3{-0.38, trunnionY - 0.26, trunnionZ - 0.40}, martgVec3{0, 0, 1}, 0.11, 0.014)
	martgAddCylinder(st.gunmetal, martgVec3{-0.36, trunnionY + 0.06, trunnionZ - 0.42}, martgVec3{-0.36, trunnionY + 0.06, trunnionZ + 0.20}, 0.030, 0.034, 12, true)
	martgAddCylinder(st.optics, martgVec3{-0.36, trunnionY + 0.06, trunnionZ + 0.20}, martgVec3{-0.36, trunnionY + 0.06, trunnionZ + 0.22}, 0.028, 0.028, 12, true)
	martgAddCylinder(st.rubber, martgVec3{-0.36, trunnionY + 0.06, trunnionZ - 0.42}, martgVec3{-0.36, trunnionY + 0.06, trunnionZ - 0.48}, 0.024, 0.030, 10, true)

	// --- Elevating Mass (pivoted around trunnionY, trunnionZ) ---
	barrelY := trunnionY + 0.08
	// Armored recoil sleigh housing under the barrel.
	martgAddBox(el.hullDark, 0, barrelY-0.14, trunnionZ+0.42, 0.28, 0.18, 1.72)
	// Twin internal recoil & recuperator cylinders protruding front/rear of sleigh.
	for _, side := range []float64{-1, 1} {
		martgAddCylinder(el.gunmetal, martgVec3{side * 0.08, barrelY - 0.14, trunnionZ - 0.48}, martgVec3{side * 0.08, barrelY - 0.14, trunnionZ + 1.38}, 0.048, 0.048, 12, true)
		martgAddCylinder(el.chrome, martgVec3{side * 0.08, barrelY - 0.14, trunnionZ + 1.38}, martgVec3{side * 0.08, barrelY - 0.14, trunnionZ + 1.54}, 0.030, 0.030, 10, true)
	}
	// Sliding armored mantlet plate tied to cradle.
	martgAddBox(el.hull, 0, barrelY-0.02, trunnionZ+0.36, 0.38, 0.34, 0.06)

	// Long high-velocity tapered 75mm anti-tank barrel with hollow bore.
	martgAddCylinder(el.gunmetal, martgVec3{0, barrelY, trunnionZ - 0.35}, martgVec3{0, barrelY, trunnionZ + 0.95}, 0.105, 0.086, 18, true)
	martgAddCylinder(el.gunmetal, martgVec3{0, barrelY, trunnionZ + 0.95}, martgVec3{0, barrelY, trunnionZ + 3.02}, 0.084, 0.064, 18, false)
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, trunnionZ + 2.94}, martgVec3{0, barrelY, trunnionZ + 3.12}, 0.068, 0.046, 16)

	// Classic WWII double-baffle cylindrical muzzle brake.
	mbZ := trunnionZ + 3.12
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, mbZ}, martgVec3{0, barrelY, mbZ + 0.10}, 0.115, 0.048, 16)
	martgAddBox(el.gunmetal, 0, barrelY+0.095, mbZ+0.24, 0.16, 0.038, 0.34)
	martgAddBox(el.gunmetal, 0, barrelY-0.095, mbZ+0.24, 0.16, 0.038, 0.34)
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, mbZ + 0.21}, martgVec3{0, barrelY, mbZ + 0.27}, 0.115, 0.048, 16)
	martgAddHollowCylinder(el.gunmetal, martgVec3{0, barrelY, mbZ + 0.38}, martgVec3{0, barrelY, mbZ + 0.45}, 0.118, 0.050, 16)

	// Vertical sliding-wedge breech block, recoil guard rails & brass operating handle.
	breechZ := trunnionZ - 0.56
	martgAddBox(el.gunmetal, 0, barrelY, breechZ, 0.28, 0.30, 0.36)
	martgAddBox(el.chrome, 0, barrelY-0.02, breechZ-0.19, 0.15, 0.18, 0.04)
	martgAddCylinder(el.brass, martgVec3{0.16, barrelY + 0.06, breechZ - 0.06}, martgVec3{0.34, barrelY + 0.14, breechZ - 0.12}, 0.018, 0.018, 10, true)
	// Twin curved breech recoil guard rails behind breech.
	for _, side := range []float64{-1, 1} {
		martgAddBeamBetween(el.hullDark,
			martgVec3{side * 0.16, barrelY - 0.10, breechZ - 0.14},
			martgVec3{side * 0.16, barrelY - 0.18, breechZ - 0.72},
			0.030, 0.055)
	}

	return trunnionY, trunnionZ
}

// =============================================================================
// Style 3: Sci-Fi Railgun Heavy Siege Artillery
// =============================================================================

func martgBuildRailgun(st, el *martgMaterials, rng *martgRNG) (float64, float64) {
	const (
		wheelR    = 0.50
		wheelW    = 0.34
		wheelX    = 1.28
		axleY     = wheelR
		axleZ     = 0.10
		trunnionY = 1.42
		trunnionZ = -0.10
	)

	// --- Armored Hex-Frame Siege Chassis & Heavy Carriage Wheels ---
	martgAddBox(st.hull, 0, axleY+0.12, axleZ-0.10, 1.92, 0.34, 1.56)
	martgAddBox(st.hullDark, 0, axleY-0.08, axleZ-0.10, 1.56, 0.18, 1.32)
	martgAddCylinder(st.gunmetal, martgVec3{-wheelX, axleY, axleZ}, martgVec3{wheelX, axleY, axleZ}, 0.11, 0.11, 16, true)

	// Heavy armored carriage tires with armored wheel shrouds.
	for _, side := range []float64{-1, 1} {
		martgAddWheel(st, side*wheelX, axleY, axleZ, wheelR, wheelW, 20, 8)
		// Angular armored wheel fender shroud.
		martgAddBox(st.hull, side*(wheelX-0.02), axleY+wheelR+0.10, axleZ, wheelW+0.08, 0.08, 0.88)
		martgAddOrientedBox(st.hullDark, martgVec3{side * (wheelX - 0.02), axleY + wheelR - 0.06, axleZ + 0.52},
			martgVec3{1, 0, 0}, martgUnit(martgVec3{0, 0.75, 0.66}), martgUnit(martgVec3{0, -0.66, 0.75}),
			(wheelW+0.08)*0.5, 0.18, 0.04)
	}

	// --- Four-Point Deployable Hydraulic Outriggers & Split Rear Recoil Anchors ---
	for _, side := range []float64{-1, 1} {
		// Forward hydraulic outrigger legs.
		fStart := martgVec3{side * 0.78, axleY + 0.14, axleZ + 0.56}
		fKnee := martgVec3{side * 1.34, 0.48, 1.48}
		fPad := martgVec3{side * 1.46, 0.08, 1.62}
		martgAddBeamBetween(st.hull, fStart, fKnee, 0.16, 0.18)
		martgAddBeamBetween(st.hullDark, fKnee, fPad, 0.14, 0.14)
		martgAddCylinder(st.chrome, martgVec3{side * 1.46, 0.08, 1.62}, martgVec3{side * 1.46, 0.36, 1.62}, 0.055, 0.055, 12, false)
		martgAddCylinder(st.hullDark, martgVec3{side * 1.46, 0.34, 1.62}, martgVec3{side * 1.46, 0.62, 1.62}, 0.085, 0.085, 12, true)
		// Heavy octagonal footpad grounded on Y=0.
		martgAddCylinder(st.gunmetal, martgVec3{side * 1.46, 0.0, 1.62}, martgVec3{side * 1.46, 0.09, 1.62}, 0.30, 0.25, 8, true)

		// Rear split recoil anchor trails with massive hydraulic ground spades.
		rStart := martgVec3{side * 0.62, axleY + 0.12, -0.74}
		rMid := martgVec3{side * 1.12, 0.44, -2.05}
		rTail := martgVec3{side * 1.48, 0.24, -3.25}
		martgAddBeamBetween(st.hull, rStart, rMid, 0.18, 0.22)
		martgAddBeamBetween(st.hull, rMid, rTail, 0.16, 0.19)
		// Glowing power status strip on each rear trail.
		martgAddBeamBetween(st.emissive, martgAdd(rStart, martgVec3{side * 0.09, 0.02, -0.25}), martgAdd(rMid, martgVec3{side * 0.09, 0.02, 0.15}), 0.024, 0.032)
		// Heavy recoil spade anchored to Y=0.
		martgAddSpade(st, rTail, side, 0.68, 0.44)
	}

	// --- Armored Turntable Pedestal, Trunnion Pylons & Sensor Cowling ---
	martgAddCylinder(st.gunmetal, martgVec3{0, axleY + 0.28, trunnionZ}, martgVec3{0, axleY + 0.46, trunnionZ}, 0.72, 0.66, 16, true)

	for _, side := range []float64{-1, 1} {
		// Sloped armored trunnion pylons.
		martgAddBox(st.hull, side*0.58, 1.12, trunnionZ, 0.20, 0.72, 0.86)
		martgAddCylinder(st.gunmetal, martgVec3{side * 0.72, trunnionY, trunnionZ}, martgVec3{side * 0.44, trunnionY, trunnionZ}, 0.16, 0.16, 16, true)
		// Angular forward gun-shield cheek plates flanking the breech.
		martgAddOrientedBox(st.hull, martgVec3{side * 0.76, 1.24, trunnionZ + 0.56},
			martgUnit(martgVec3{0.92, 0, -side * 0.39}), martgVec3{0, 1, 0}, martgUnit(martgVec3{side * 0.39, 0, 0.92}),
			0.22, 0.36, 0.055)
	}

	// Right-side targeting sensor & lidar array pod.
	podPos := martgVec3{0.82, trunnionY + 0.26, trunnionZ + 0.18}
	martgAddBox(st.hullDark, podPos.x, podPos.y, podPos.z, 0.24, 0.22, 0.36)
	martgAddCylinder(st.optics, martgVec3{podPos.x, podPos.y + 0.02, podPos.z + 0.18}, martgVec3{podPos.x, podPos.y + 0.02, podPos.z + 0.22}, 0.065, 0.065, 14, true)
	martgAddBox(st.emissive, podPos.x, podPos.y-0.06, podPos.z+0.19, 0.14, 0.025, 0.02)

	// --- Elevating Mass: Heavy Twin-Rail Electromagnetic Siege Cannon ---
	// Massive armored breech & capacitor core.
	martgAddBox(el.hull, 0, trunnionY+0.02, trunnionZ-0.55, 0.88, 0.64, 2.05)
	martgAddBox(el.hullDark, 0, trunnionY+0.36, trunnionZ-0.65, 0.66, 0.14, 1.65)
	// Rear electromagnetic breech block & cooling vents.
	martgAddBox(el.gunmetal, 0, trunnionY+0.02, trunnionZ-1.66, 0.68, 0.52, 0.28)
	for i := 0; i < 5; i++ {
		fz := trunnionZ - 1.35 + float64(i)*0.18
		martgAddBox(el.gunmetal, 0, trunnionY+0.44, fz, 0.54, 0.08, 0.06)
	}

	// Twin side-mounted high-voltage capacitor banks & recoil damper pistons.
	for _, side := range []float64{-1, 1} {
		martgAddBox(el.hullDark, side*0.56, trunnionY+0.04, trunnionZ-0.55, 0.22, 0.44, 1.50)
		// Glowing charge status bar along each capacitor bank.
		martgAddBox(el.emissive, side*0.68, trunnionY+0.08, trunnionZ-0.55, 0.025, 0.055, 1.18)
		// Heavy hydraulic recoil dampers under the rail cradle.
		martgAddCylinder(el.gunmetal, martgVec3{side * 0.26, trunnionY - 0.34, trunnionZ - 0.65}, martgVec3{side * 0.26, trunnionY - 0.34, trunnionZ + 1.25}, 0.085, 0.085, 14, true)
		martgAddCylinder(el.chrome, martgVec3{side * 0.26, trunnionY - 0.34, trunnionZ + 1.25}, martgVec3{side * 0.26, trunnionY - 0.34, trunnionZ + 1.85}, 0.052, 0.052, 12, true)
	}

	// Twin parallel upper and lower electromagnetic accelerator rails (Z = +0.45..+5.55).
	railStart := trunnionZ + 0.45
	railEnd := trunnionZ + 5.55
	railLen := railEnd - railStart
	railMid := 0.5 * (railStart + railEnd)

	for _, vy := range []float64{-1, 1} {
		// Outer armored rail spine.
		martgAddBox(el.gunmetal, 0, trunnionY+vy*0.17, railMid, 0.28, 0.12, railLen)
		// Side chamfered rail jackets.
		martgAddBox(el.hull, 0, trunnionY+vy*0.24, railMid-0.25, 0.22, 0.06, railLen-0.50)
		// Copper/brass busbar strips along sides.
		for _, side := range []float64{-1, 1} {
			martgAddBox(el.brass, side*0.15, trunnionY+vy*0.16, railMid, 0.03, 0.06, railLen-0.20)
		}
		// Inner glowing plasma accelerator track facing the firing channel.
		martgAddBox(el.emissive, 0, trunnionY+vy*0.095, railMid+0.05, 0.14, 0.032, railLen-0.10)
	}

	// Segmented induction coil collars wrapping the twin rails.
	coilCount := 6 + rng.intn(2)
	for i := 0; i < coilCount; i++ {
		t := float64(i) / float64(coilCount-1)
		cz := railStart + 0.45 + t*(railLen-1.10)
		// Top/bottom/side collar frame leaving open central bore channel.
		martgAddBox(el.hullDark, 0, trunnionY+0.28, cz, 0.42, 0.07, 0.16)
		martgAddBox(el.hullDark, 0, trunnionY-0.28, cz, 0.42, 0.07, 0.16)
		for _, side := range []float64{-1, 1} {
			martgAddBox(el.hull, side*0.19, trunnionY, cz, 0.07, 0.50, 0.16)
			martgAddBox(el.brass, side*0.23, trunnionY, cz, 0.025, 0.34, 0.08)
		}
	}

	// Split-fork magnetic muzzle accelerator shroud at the rail tip.
	tipZ := railEnd + 0.16
	for _, vy := range []float64{-1, 1} {
		martgAddBox(el.gunmetal, 0, trunnionY+vy*0.20, tipZ, 0.36, 0.10, 0.38)
		martgAddBox(el.emissive, 0, trunnionY+vy*0.12, tipZ+0.04, 0.22, 0.028, 0.28)
	}

	return trunnionY, trunnionZ
}

// =============================================================================
// Shared Artillery Mechanical Sub-Assemblies
// =============================================================================

func martgAddWheel(mats *martgMaterials, cx, cy, cz, radius, width float64, lugs, bolts int) {
	rimR := radius * 0.58
	tireMinor := (radius - rimR) * 0.54
	tireMajor := radius - tireMinor

	// Vulcanized rubber tire torus + sidewall band.
	martgAddTorusOriented(mats.rubber, martgVec3{cx, cy, cz}, martgVec3{1, 0, 0}, tireMajor, tireMinor, 24, 10)
	martgAddHollowCylinder(mats.rubber, martgVec3{cx - width*0.42, cy, cz}, martgVec3{cx + width*0.42, cy, cz}, radius*0.97, rimR*0.98, 24)

	// Circumferential rubber lug treads.
	for i := 0; i < lugs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lugs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martgVec3{0, ca, sa}
		tan := martgVec3{0, -sa, ca}
		pos := martgVec3{cx, cy + ca*(radius-0.015), cz + sa*(radius-0.015)}
		martgAddOrientedBox(mats.rubber, pos, martgVec3{1, 0, 0}, rad, tan, width*0.46, 0.024, 0.036)
	}

	// Steel wheel rim & recessed dish.
	martgAddCylinder(mats.hull, martgVec3{cx - width*0.34, cy, cz}, martgVec3{cx + width*0.34, cy, cz}, rimR, rimR, 20, true)
	martgAddCylinder(mats.hullDark, martgVec3{cx - width*0.40, cy, cz}, martgVec3{cx + width*0.40, cy, cz}, rimR*0.42, rimR*0.42, 16, true)

	// Lug bolts around hub.
	boltRing := rimR * 0.64
	for i := 0; i < bolts; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(bolts)
		by := cy + math.Cos(ang)*boltRing
		bz := cz + math.Sin(ang)*boltRing
		martgAddCylinder(mats.gunmetal, martgVec3{cx - width*0.38, by, bz}, martgVec3{cx + width*0.38, by, bz}, 0.020, 0.020, 8, true)
	}
}

func martgAddSpade(mats *martgMaterials, tail martgVec3, side, width, height float64) {
	// Angled digging plate firmly grounded at Y=0.
	spadeZ := tail.z - 0.06
	spadeX := tail.x
	// Ground shoe / horizontal sole resting on Y=0.
	martgAddBox(mats.hullDark, spadeX, 0.03, spadeZ, width, 0.06, 0.28)
	// Angled vertical recoil digging fluke.
	martgAddOrientedBox(mats.hull, martgVec3{spadeX, height * 0.45, spadeZ - 0.08},
		martgVec3{1, 0, 0}, martgUnit(martgVec3{0, 0.90, 0.44}), martgUnit(martgVec3{0, -0.44, 0.90}),
		width*0.48, height*0.50, 0.032)
	// Twin triangular/rectangular reinforcing gussets on spade face.
	for _, gx := range []float64{-0.32, 0.32} {
		martgAddBox(mats.gunmetal, spadeX+gx*width, height*0.32, spadeZ+0.02, 0.04, height*0.55, 0.16)
	}
	// Spade hinge bracket connecting trail tip to spade.
	martgAddBox(mats.gunmetal, spadeX-side*0.02, tail.y, tail.z, 0.16, 0.16, 0.18)
}

func martgAddHandwheel(mats *martgMaterials, center, axis martgVec3, radius, tubeR float64) {
	ax := martgUnit(axis)
	u, v := martgOrthoBasis(ax)
	martgAddTorusOriented(mats.brass, center, ax, radius, tubeR, 18, 8)
	// Central hub.
	martgAddCylinder(mats.gunmetal, martgSub(center, martgScale(ax, 0.03)), martgAdd(center, martgScale(ax, 0.03)), radius*0.22, radius*0.22, 10, true)
	// 4 radial spokes.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dir := martgAdd(martgScale(u, math.Cos(ang)), martgScale(v, math.Sin(ang)))
		martgAddCylinder(mats.brass, center, martgAdd(center, martgScale(dir, radius)), tubeR*0.75, tubeR*0.75, 8, false)
	}
	// Crank grip handle protruding outward.
	gripBase := martgAdd(center, martgScale(u, radius))
	martgAddCylinder(mats.rubber, gripBase, martgAdd(gripBase, martgScale(ax, -0.075)), tubeR*1.15, tubeR*1.15, 8, true)
}

func martgAddBeamBetween(sub *martgSubmesh, p0, p1 martgVec3, width, height float64) {
	delta := martgSub(p1, p0)
	length := martgLen(delta)
	if length < 1e-6 {
		return
	}
	w := martgScale(delta, 1.0/length)
	upHint := martgVec3{0, 1, 0}
	if math.Abs(martgDot(w, upHint)) > 0.96 {
		upHint = martgVec3{1, 0, 0}
	}
	u := martgUnit(martgCross(upHint, w))
	v := martgUnit(martgCross(w, u))
	center := martgScale(martgAdd(p0, p1), 0.5)
	martgAddOrientedBox(sub, center, u, v, w, width*0.5, height*0.5, length*0.5)
}

// =============================================================================
// Submesh & Math Primitives
// =============================================================================

type martgVec3 struct {
	x, y, z float64
}

func martgAdd(a, b martgVec3) martgVec3           { return martgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func martgSub(a, b martgVec3) martgVec3           { return martgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func martgScale(a martgVec3, s float64) martgVec3 { return martgVec3{a.x * s, a.y * s, a.z * s} }
func martgDot(a, b martgVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }
func martgLen(a martgVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func martgLerp(a, b martgVec3, t float64) martgVec3 {
	return martgVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func martgCross(a, b martgVec3) martgVec3 {
	return martgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func martgUnit(a martgVec3) martgVec3 {
	l := martgLen(a)
	if l < 1e-12 {
		return martgVec3{0, 1, 0}
	}
	return martgScale(a, 1.0/l)
}

func martgOrthoBasis(n martgVec3) (martgVec3, martgVec3) {
	axis := martgUnit(n)
	ref := martgVec3{0, 1, 0}
	if math.Abs(martgDot(axis, ref)) > 0.9 {
		ref = martgVec3{1, 0, 0}
	}
	u := martgUnit(martgCross(ref, axis))
	v := martgUnit(martgCross(axis, u))
	return u, v
}

type martgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *martgSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := martgUnit(martgVec3{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *martgSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *martgSubmesh) appendSubmesh(other *martgSubmesh) {
	if len(other.positions) == 0 {
		return
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, other.positions...)
	s.normals = append(s.normals, other.normals...)
	s.uvs = append(s.uvs, other.uvs...)
	for _, idx := range other.indices {
		s.indices = append(s.indices, base+idx)
	}
}

// rotateXPivot pitches vertices around the horizontal X axis passing through (0, py, pz).
// Positive rad tilts +Z (muzzle) upward toward +Y.
func (s *martgSubmesh) rotateXPivot(py, pz, rad float64) {
	c, sn := math.Cos(rad), math.Sin(rad)
	for i := range s.positions {
		dy := float64(s.positions[i].Y) - py
		dz := float64(s.positions[i].Z) - pz
		s.positions[i].Y = float32(py + dz*sn + dy*c)
		s.positions[i].Z = float32(pz + dz*c - dy*sn)

		ny := float64(s.normals[i].Y)
		nz := float64(s.normals[i].Z)
		n := martgUnit(martgVec3{float64(s.normals[i].X), nz*sn + ny*c, nz*c - ny*sn})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

func (s *martgSubmesh) scaleNonUniform(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

		n := martgUnit(martgVec3{
			float64(s.normals[i].X) * invX,
			float64(s.normals[i].Y) * invY,
			float64(s.normals[i].Z) * invZ,
		})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

func martgAddQuad(sub *martgSubmesh, p0, p1, p2, p3, n martgVec3, u0, v0, u1, v1 float64) {
	i0 := sub.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	i1 := sub.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	i2 := sub.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	i3 := sub.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	sub.addTri(i0, i1, i2)
	sub.addTri(i0, i2, i3)
}

func martgAddBox(sub *martgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	martgAddOrientedBox(sub, martgVec3{cx, cy, cz},
		martgVec3{1, 0, 0}, martgVec3{0, 1, 0}, martgVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5)
}

func martgAddOrientedBox(sub *martgSubmesh, c, u, v, w martgVec3, hu, hv, hw float64) {
	if hu <= 0 || hv <= 0 || hw <= 0 {
		return
	}
	u = martgUnit(u)
	v = martgUnit(v)
	w = martgUnit(w)
	// Ensure right-handed frame so outward face windings are consistent.
	if martgDot(martgCross(u, v), w) < 0 {
		w = martgScale(w, -1)
	}
	eu := martgScale(u, hu)
	ev := martgScale(v, hv)
	ew := martgScale(w, hw)

	pt := func(su, sv, sw float64) martgVec3 {
		return martgAdd(c, martgAdd(martgScale(eu, su), martgAdd(martgScale(ev, sv), martgScale(ew, sw))))
	}

	// +w face
	martgAddQuad(sub, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w, 0, 0, 1, 1)
	// -w face
	martgAddQuad(sub, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), martgScale(w, -1), 0, 0, 1, 1)
	// +u face
	martgAddQuad(sub, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u, 0, 0, 1, 1)
	// -u face
	martgAddQuad(sub, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), martgScale(u, -1), 0, 0, 1, 1)
	// +v face
	martgAddQuad(sub, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v, 0, 0, 1, 1)
	// -v face
	martgAddQuad(sub, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), martgScale(v, -1), 0, 0, 1, 1)
}

func martgAddCylinder(sub *martgSubmesh, p0, p1 martgVec3, r0, r1 float64, segs int, capped bool) {
	delta := martgSub(p1, p0)
	length := martgLen(delta)
	if length < 1e-6 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	axis := martgScale(delta, 1.0/length)
	u, v := martgOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martgAdd(martgScale(u, ca), martgScale(v, sa))
		n := martgUnit(martgAdd(rad, martgScale(axis, slope)))
		q0 := martgAdd(p0, martgScale(rad, r0))
		q1 := martgAdd(p1, martgScale(rad, r1))
		ring0[i] = sub.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = sub.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capped {
		if r0 > 1e-6 {
			n0 := martgScale(axis, -1)
			c0 := sub.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
			cap0 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := martgAdd(martgScale(u, ca), martgScale(v, sa))
				q := martgAdd(p0, martgScale(rad, r0))
				cap0[i] = sub.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sub.addTri(c0, cap0[i+1], cap0[i])
			}
		}
		if r1 > 1e-6 {
			c1 := sub.addVertex(p1.x, p1.y, p1.z, axis.x, axis.y, axis.z, 0.5, 0.5)
			cap1 := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := martgAdd(martgScale(u, ca), martgScale(v, sa))
				q := martgAdd(p1, martgScale(rad, r1))
				cap1[i] = sub.addVertex(q.x, q.y, q.z, axis.x, axis.y, axis.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sub.addTri(c1, cap1[i], cap1[i+1])
			}
		}
	}
}

func martgAddHollowCylinder(sub *martgSubmesh, p0, p1 martgVec3, rOut, rIn float64, segs int) {
	delta := martgSub(p1, p0)
	length := martgLen(delta)
	if length < 1e-6 || segs < 3 || rOut <= rIn || rIn <= 0 {
		return
	}
	axis := martgScale(delta, 1.0/length)
	u, v := martgOrthoBasis(axis)
	negAxis := martgScale(axis, -1)

	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := martgAdd(martgScale(u, ca), martgScale(v, sa))
		negRad := martgScale(rad, -1)
		qo0 := martgAdd(p0, martgScale(rad, rOut))
		qo1 := martgAdd(p1, martgScale(rad, rOut))
		qi0 := martgAdd(p0, martgScale(rad, rIn))
		qi1 := martgAdd(p1, martgScale(rad, rIn))
		out0[i] = sub.addVertex(qo0.x, qo0.y, qo0.z, rad.x, rad.y, rad.z, t, 0)
		out1[i] = sub.addVertex(qo1.x, qo1.y, qo1.z, rad.x, rad.y, rad.z, t, 1)
		in0[i] = sub.addVertex(qi0.x, qi0.y, qi0.z, negRad.x, negRad.y, negRad.z, t, 0)
		in1[i] = sub.addVertex(qi1.x, qi1.y, qi1.z, negRad.x, negRad.y, negRad.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(out0[i], out0[i+1], out1[i+1])
		sub.addTri(out0[i], out1[i+1], out1[i])
		sub.addTri(in0[i], in1[i+1], in0[i+1])
		sub.addTri(in0[i], in1[i], in1[i+1])
	}

	// Annular end caps.
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0, a1 := 2.0*math.Pi*t0, 2.0*math.Pi*t1
		rDir0 := martgAdd(martgScale(u, math.Cos(a0)), martgScale(v, math.Sin(a0)))
		rDir1 := martgAdd(martgScale(u, math.Cos(a1)), martgScale(v, math.Sin(a1)))
		// p0 cap
		martgAddQuad(sub,
			martgAdd(p0, martgScale(rDir0, rIn)),
			martgAdd(p0, martgScale(rDir1, rIn)),
			martgAdd(p0, martgScale(rDir1, rOut)),
			martgAdd(p0, martgScale(rDir0, rOut)),
			negAxis, t0, 0, t1, 1)
		// p1 cap
		martgAddQuad(sub,
			martgAdd(p1, martgScale(rDir0, rIn)),
			martgAdd(p1, martgScale(rDir0, rOut)),
			martgAdd(p1, martgScale(rDir1, rOut)),
			martgAdd(p1, martgScale(rDir1, rIn)),
			axis, t0, 0, t1, 1)
	}
}

func martgAddTorusOriented(sub *martgSubmesh, center, axis martgVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 0 || minorR <= 0 || majSegs < 6 || minSegs < 4 {
		return
	}
	ax := martgUnit(axis)
	u, v := martgOrthoBasis(ax)

	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		theta := 2.0 * math.Pi * tu
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := martgAdd(martgScale(u, ct), martgScale(v, st))
		ringCenter := martgAdd(center, martgScale(rad, majorR))

		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			phi := 2.0 * math.Pi * tv
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := martgUnit(martgAdd(martgScale(rad, cp), martgScale(ax, sp)))
			p := martgAdd(ringCenter, martgScale(n, minorR))
			grid[i][j] = sub.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
}

func martgComputeBounds(subs []*martgSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

// =============================================================================
// Deterministic PRNG & Rounding Helpers
// =============================================================================

type martgRNG struct {
	state uint64
}

func martgNewRNG(seed int64) *martgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &martgRNG{state: s}
}

func (r *martgRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *martgRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *martgRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *martgRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func martgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func martgRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}
