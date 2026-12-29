package meshfl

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
	mflkcDefaultStyle    = "wwii"
	mflkcDefaultElev     = 35.0
	mflkcDefaultYaw      = 0.0
	mflkcDefaultMaterial = "auto"
	mflkcDefaultSeed     = int64(1)

	mflkcMinElev = -10.0
	mflkcMaxElev = 85.0
	mflkcMinYaw  = -360.0
	mflkcMaxYaw  = 360.0
)

var MeshflakcannonCommand = &clikit.Command{
	Name:    "meshflakcannon",
	Summary: "Generate procedural anti-aircraft flak cannon and point-defense turret GLBs (wwii, naval, scifi)",
	Define:  mflkcDefine,
}

type mflkcOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Elev     float64
	Yaw      float64
	Material string
	Seed     int64
}

type mflkcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Elev        float64    `json:"elev"`
	Yaw         float64    `json:"yaw"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mflkcResult struct {
	clikit.Result
	mflkcReport
}

func mflkcDefaultOptions() mflkcOptions {
	return mflkcOptions{
		Style:    mflkcDefaultStyle,
		Width:    0,
		Depth:    0,
		Height:   0,
		Elev:     mflkcDefaultElev,
		Yaw:      mflkcDefaultYaw,
		Material: mflkcDefaultMaterial,
		Seed:     mflkcDefaultSeed,
	}
}

func mflkcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mflkcDefaultOptions()
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		elev     float64
		yaw      float64
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "flak cannon `style`: wwii, naval, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "target overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default)")
	fs.Float64Var(&elev, "elev", defaults.Elev, "barrel elevation `angle` in degrees (-10..85)")
	fs.Float64Var(&yaw, "yaw", defaults.Yaw, "turret traverse `yaw` in degrees (-360..360)")
	fs.StringVar(&material, "material", defaults.Material, "surface `material` preset: auto, feldgrau, olive, navalgray, desert, arctic, stealth, or orbital")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for bolt, conduit, and ammo-detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flakcannon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flakcannon needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wwii", "naval", "scifi":
		default:
			return clikit.Usagef("-style must be wwii, naval, or scifi, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "feldgrau", "olive", "navalgray", "desert", "arctic", "stealth", "orbital":
		default:
			return clikit.Usagef("-material must be auto, feldgrau, olive, navalgray, desert, arctic, stealth, or orbital, got %q", material)
		}

		var widthSet, depthSet, heightSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		if !mflkcIsFinite(width) || (widthSet && width <= 0) || (!widthSet && width < 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mflkcIsFinite(depth) || (depthSet && depth <= 0) || (!depthSet && depth < 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mflkcIsFinite(height) || (heightSet && height <= 0) || (!heightSet && height < 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mflkcIsFinite(elev) || elev < mflkcMinElev || elev > mflkcMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mflkcMinElev, mflkcMaxElev, elev)
		}
		if !mflkcIsFinite(yaw) || yaw < mflkcMinYaw || yaw > mflkcMaxYaw {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mflkcMinYaw, mflkcMaxYaw, yaw)
		}

		opts := mflkcOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Elev:     elev,
			Yaw:      yaw,
			Material: material,
			Seed:     seed,
		}

		rep, err := mflkcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflkcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshflakcannon"},
			mflkcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, mat=%s, w=%.2f, d=%.2f, h=%.2f, elev=%.1fdeg, yaw=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Elev, rep.Yaw,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & palettes ---

type mflkcMaterials struct {
	armor     *mflkcSubmesh
	armorDark *mflkcSubmesh
	gunmetal  *mflkcSubmesh
	chrome    *mflkcSubmesh
	brass     *mflkcSubmesh
	rubber    *mflkcSubmesh
	radome    *mflkcSubmesh
	optics    *mflkcSubmesh
	emissive  *mflkcSubmesh
}

func mflkcNewMaterials() *mflkcMaterials {
	return &mflkcMaterials{
		armor:     &mflkcSubmesh{},
		armorDark: &mflkcSubmesh{},
		gunmetal:  &mflkcSubmesh{},
		chrome:    &mflkcSubmesh{},
		brass:     &mflkcSubmesh{},
		rubber:    &mflkcSubmesh{},
		radome:    &mflkcSubmesh{},
		optics:    &mflkcSubmesh{},
		emissive:  &mflkcSubmesh{},
	}
}

func (m *mflkcMaterials) allSubmeshes() []*mflkcSubmesh {
	return []*mflkcSubmesh{
		m.armor,
		m.armorDark,
		m.gunmetal,
		m.chrome,
		m.brass,
		m.rubber,
		m.radome,
		m.optics,
		m.emissive,
	}
}

type mflkcPalette struct {
	armor     math3d.Vec4
	armorDark math3d.Vec4
	gunmetal  math3d.Vec4
	chrome    math3d.Vec4
	brass     math3d.Vec4
	rubber    math3d.Vec4
	radome    math3d.Vec4
	optics    math3d.Vec4
	emissive  math3d.Vec3
	emissBase math3d.Vec4
	armorRgh  float32
	armorMet  float32
}

func mflkcResolveMaterialPreset(style, preset string) string {
	p := strings.ToLower(strings.TrimSpace(preset))
	if p == "" || p == "auto" {
		switch style {
		case "naval":
			return "navalgray"
		case "scifi":
			return "orbital"
		default:
			return "feldgrau"
		}
	}
	return p
}

func mflkcPaletteFor(preset string) mflkcPalette {
	pal := mflkcPalette{
		armor:     math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.25, W: 1.0},
		armorDark: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.16, W: 1.0},
		gunmetal:  math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
		chrome:    math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.84, W: 1.0},
		brass:     math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.22, W: 1.0},
		rubber:    math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
		radome:    math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.88, W: 1.0},
		optics:    math3d.Vec4{X: 0.06, Y: 0.14, Z: 0.20, W: 1.0},
		emissive:  math3d.Vec3{X: 0.15, Y: 0.95, Z: 0.45},
		emissBase: math3d.Vec4{X: 0.12, Y: 0.72, Z: 0.36, W: 1.0},
		armorRgh:  0.54,
		armorMet:  0.42,
	}

	switch preset {
	case "olive":
		pal.armor = math3d.Vec4{X: 0.25, Y: 0.29, Z: 0.18, W: 1.0}
		pal.armorDark = math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.12, W: 1.0}
	case "navalgray":
		pal.armor = math3d.Vec4{X: 0.45, Y: 0.48, Z: 0.52, W: 1.0}
		pal.armorDark = math3d.Vec4{X: 0.25, Y: 0.28, Z: 0.31, W: 1.0}
		pal.armorRgh = 0.44
		pal.armorMet = 0.36
		pal.radome = math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.92, W: 1.0}
		pal.emissive = math3d.Vec3{X: 0.20, Y: 1.10, Z: 0.42}
		pal.emissBase = math3d.Vec4{X: 0.14, Y: 0.78, Z: 0.32, W: 1.0}
	case "desert":
		pal.armor = math3d.Vec4{X: 0.62, Y: 0.53, Z: 0.38, W: 1.0}
		pal.armorDark = math3d.Vec4{X: 0.34, Y: 0.30, Z: 0.24, W: 1.0}
		pal.armorRgh = 0.64
		pal.armorMet = 0.24
		pal.radome = math3d.Vec4{X: 0.78, Y: 0.72, Z: 0.60, W: 1.0}
	case "arctic":
		pal.armor = math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0}
		pal.armorDark = math3d.Vec4{X: 0.32, Y: 0.37, Z: 0.42, W: 1.0}
		pal.armorRgh = 0.48
		pal.armorMet = 0.28
		pal.radome = math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1.0}
	case "stealth":
		pal.armor = math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0}
		pal.armorDark = math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.10, W: 1.0}
		pal.gunmetal = math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0}
		pal.armorRgh = 0.62
		pal.armorMet = 0.48
		pal.radome = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.22, W: 1.0}
		pal.emissive = math3d.Vec3{X: 1.45, Y: 0.35, Z: 0.12}
		pal.emissBase = math3d.Vec4{X: 0.92, Y: 0.24, Z: 0.10, W: 1.0}
	case "orbital":
		pal.armor = math3d.Vec4{X: 0.28, Y: 0.33, Z: 0.40, W: 1.0}
		pal.armorDark = math3d.Vec4{X: 0.12, Y: 0.15, Z: 0.20, W: 1.0}
		pal.gunmetal = math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.26, W: 1.0}
		pal.brass = math3d.Vec4{X: 0.82, Y: 0.50, Z: 0.22, W: 1.0}
		pal.armorRgh = 0.36
		pal.armorMet = 0.68
		pal.radome = math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.82, W: 1.0}
		pal.emissive = math3d.Vec3{X: 0.18, Y: 1.15, Z: 1.65}
		pal.emissBase = math3d.Vec4{X: 0.14, Y: 0.76, Z: 0.98, W: 1.0}
	}
	return pal
}

// --- Top-level scene build & export ---

func mflkcBuild(opts mflkcOptions) (*scenemodel.Built, mflkcReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	switch style {
	case "wwii", "naval", "scifi":
	default:
		return nil, mflkcReport{}, fmt.Errorf("gen mesh flakcannon: unknown style %q", opts.Style)
	}

	rawMat := strings.ToLower(strings.TrimSpace(opts.Material))
	if rawMat == "" {
		rawMat = "auto"
	}
	switch rawMat {
	case "auto", "feldgrau", "olive", "navalgray", "desert", "arctic", "stealth", "orbital":
	default:
		return nil, mflkcReport{}, fmt.Errorf("gen mesh flakcannon: unknown material preset %q", opts.Material)
	}
	resolvedMat := mflkcResolveMaterialPreset(style, rawMat)

	if !mflkcIsFinite(opts.Width) || opts.Width < 0 {
		return nil, mflkcReport{}, errors.New("gen mesh flakcannon: width must be finite and >= 0")
	}
	if !mflkcIsFinite(opts.Depth) || opts.Depth < 0 {
		return nil, mflkcReport{}, errors.New("gen mesh flakcannon: depth must be finite and >= 0")
	}
	if !mflkcIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mflkcReport{}, errors.New("gen mesh flakcannon: height must be finite and >= 0")
	}
	if !mflkcIsFinite(opts.Elev) || opts.Elev < mflkcMinElev || opts.Elev > mflkcMaxElev {
		return nil, mflkcReport{}, fmt.Errorf("gen mesh flakcannon: elev must be in [%.0f, %.0f], got %v", mflkcMinElev, mflkcMaxElev, opts.Elev)
	}
	if !mflkcIsFinite(opts.Yaw) || opts.Yaw < mflkcMinYaw || opts.Yaw > mflkcMaxYaw {
		return nil, mflkcReport{}, fmt.Errorf("gen mesh flakcannon: yaw must be in [%.0f, %.0f], got %v", mflkcMinYaw, mflkcMaxYaw, opts.Yaw)
	}

	rng := mflkcNewRNG(opts.Seed)
	baseMats := mflkcNewMaterials()
	turretMats := mflkcNewMaterials()
	gunMats := mflkcNewMaterials()

	var trunnionY, trunnionZ float64
	switch style {
	case "wwii":
		trunnionY, trunnionZ = mflkcBuildWWII(baseMats, turretMats, gunMats, rng)
	case "naval":
		trunnionY, trunnionZ = mflkcBuildNaval(baseMats, turretMats, gunMats, rng)
	case "scifi":
		trunnionY, trunnionZ = mflkcBuildSciFi(baseMats, turretMats, gunMats, rng)
	}

	// Elevate the barrel & cradle assembly around the horizontal trunnion axis.
	if math.Abs(opts.Elev) > 1e-6 {
		elevRad := opts.Elev * math.Pi / 180.0
		for _, sub := range gunMats.allSubmeshes() {
			sub.rotateXAround(trunnionY, trunnionZ, elevRad)
		}
	}

	// Merge gun cradle into turret before applying turret yaw around Y.
	turretList := turretMats.allSubmeshes()
	gunList := gunMats.allSubmeshes()
	for i := range turretList {
		turretList[i].appendSubmesh(gunList[i])
	}

	if math.Abs(opts.Yaw) > 1e-6 {
		yawRad := opts.Yaw * math.Pi / 180.0
		for _, sub := range turretList {
			sub.rotateY(yawRad)
		}
	}

	// Merge turret into stationary base.
	baseList := baseMats.allSubmeshes()
	for i := range baseList {
		baseList[i].appendSubmesh(turretList[i])
	}

	// Apply optional explicit target width / height / depth scaling.
	rawMin, rawMax := mflkcComputeBounds(baseList)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}
	if math.Abs(sx-1.0) > 1e-6 || math.Abs(sy-1.0) > 1e-6 || math.Abs(sz-1.0) > 1e-6 {
		for _, sub := range baseList {
			sub.scaleNonUniform(sx, sy, sz)
		}
	}

	// Ground cleanly onto Y=0.
	curMin, _ := mflkcComputeBounds(baseList)
	if !math.IsInf(curMin[1], 0) && math.Abs(curMin[1]) > 1e-9 {
		shift := float32(-curMin[1])
		for _, sub := range baseList {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mflkcPaletteFor(resolvedMat)
	type mflkcMatEntry struct {
		sub *mflkcSubmesh
		mat scenemodel.Material
	}
	entries := []mflkcMatEntry{
		{
			sub: baseMats.armor,
			mat: scenemodel.Material{
				Name:      "flakcannon_armor",
				BaseColor: pal.armor,
				Roughness: pal.armorRgh,
				Metallic:  pal.armorMet,
			},
		},
		{
			sub: baseMats.armorDark,
			mat: scenemodel.Material{
				Name:      "flakcannon_armor_dark",
				BaseColor: pal.armorDark,
				Roughness: 0.56,
				Metallic:  0.62,
			},
		},
		{
			sub: baseMats.gunmetal,
			mat: scenemodel.Material{
				Name:      "flakcannon_gunmetal",
				BaseColor: pal.gunmetal,
				Roughness: 0.36,
				Metallic:  0.86,
			},
		},
		{
			sub: baseMats.chrome,
			mat: scenemodel.Material{
				Name:      "flakcannon_chrome",
				BaseColor: pal.chrome,
				Roughness: 0.22,
				Metallic:  0.94,
			},
		},
		{
			sub: baseMats.brass,
			mat: scenemodel.Material{
				Name:      "flakcannon_brass",
				BaseColor: pal.brass,
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: baseMats.rubber,
			mat: scenemodel.Material{
				Name:      "flakcannon_rubber",
				BaseColor: pal.rubber,
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: baseMats.radome,
			mat: scenemodel.Material{
				Name:      "flakcannon_radome",
				BaseColor: pal.radome,
				Roughness: 0.42,
				Metallic:  0.08,
			},
		},
		{
			sub: baseMats.optics,
			mat: scenemodel.Material{
				Name:      "flakcannon_optics",
				BaseColor: pal.optics,
				Roughness: 0.12,
				Metallic:  0.22,
			},
		},
		{
			sub: baseMats.emissive,
			mat: scenemodel.Material{
				Name:      "flakcannon_emissive",
				BaseColor: pal.emissBase,
				Roughness: 0.24,
				Metallic:  0.10,
				Emissive:  pal.emissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
		if e.mat.Emissive.X > 0 || e.mat.Emissive.Y > 0 || e.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	nodeName := "flakcannon_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mflkcReport{}, fmt.Errorf("gen mesh flakcannon: build scene graph: %w", err)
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
	bMin, bMax := mflkcComputeBounds(baseList)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mflkcCleanVec3(bMin)
	bMax = mflkcCleanVec3(bMax)

	rep := mflkcReport{
		Style:       style,
		Material:    resolvedMat,
		Width:       mflkcRound4(bMax[0] - bMin[0]),
		Depth:       mflkcRound4(bMax[2] - bMin[2]),
		Height:      mflkcRound4(bMax[1] - bMin[1]),
		Elev:        mflkcRound4(opts.Elev),
		Yaw:         mflkcRound4(opts.Yaw),
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mflkcWriteGLB(outPath string, opts mflkcOptions) (mflkcReport, error) {
	built, rep, err := mflkcBuild(opts)
	if err != nil {
		return mflkcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflkcReport{}, fmt.Errorf("gen mesh flakcannon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflkcReport{}, fmt.Errorf("gen mesh flakcannon: mkdir: %w", err)
	}
	if err := mflkcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mflkcReport{}, fmt.Errorf("gen mesh flakcannon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mflkcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshflakcannon-*.tmp")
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

// --- Style 1: WWII Quad-Barrel Flak Emplacement ---

func mflkcBuildWWII(base, turret, gun *mflkcMaterials, rng *mflkcRNG) (trunnionY, trunnionZ float64) {
	trunnionY = 1.24
	trunnionZ = 0.06

	// 1. Stationary cruciform outrigger pedestal (grounded at Y = 0).
	baseCenter := mflkcVec3{0, 0.08, 0}
	mflkcAddCylinder(base.armorDark, mflkcVec3{0, 0.06, 0}, mflkcVec3{0, 0.24, 0}, 0.54, 0.48, 16, true, true)
	mflkcAddCylinder(base.gunmetal, mflkcVec3{0, 0.24, 0}, mflkcVec3{0, 0.34, 0}, 0.50, 0.50, 24, true, true)
	// Azimuth gear ring teeth around turntable base.
	for i := 0; i < 16; i++ {
		ang := 2 * math.Pi * float64(i) / 16.0
		bx := math.Cos(ang) * 0.51
		bz := math.Sin(ang) * 0.51
		mflkcAddCylinder(base.brass, mflkcVec3{bx, 0.25, bz}, mflkcVec3{bx, 0.33, bz}, 0.022, 0.022, 6, true, true)
	}

	// 4 cruciform outrigger legs at 45, 135, 225, 315 degrees with leveling jacks & pads.
	outLen := 1.32
	for i := 0; i < 4; i++ {
		ang := (float64(i)*90.0 + 45.0) * math.Pi / 180.0
		dir := mflkcVec3{math.Cos(ang), 0, math.Sin(ang)}
		perp := mflkcVec3{-dir.z, 0, dir.x}

		p0 := mflkcAdd(baseCenter, mflkcScale(dir, 0.40))
		p1 := mflkcAdd(baseCenter, mflkcScale(dir, outLen))

		// Main box-section outrigger beam.
		mflkcAddBeam(base.armor, mflkcVec3{p0.x, 0.14, p0.z}, mflkcVec3{p1.x, 0.11, p1.z}, 0.14, 0.12)
		// Top & bottom stiffening flanges.
		mflkcAddBeam(base.armorDark, mflkcVec3{p0.x, 0.20, p0.z}, mflkcVec3{p1.x, 0.17, p1.z}, 0.18, 0.026)
		mflkcAddBeam(base.armorDark, mflkcVec3{p0.x, 0.08, p0.z}, mflkcVec3{p1.x, 0.055, p1.z}, 0.18, 0.026)
		// Diagonal gusset brace from hub down to leg.
		mflkcAddBeam(base.armorDark, mflkcAdd(mflkcVec3{0, 0.25, 0}, mflkcScale(dir, 0.44)), mflkcAdd(mflkcVec3{0, 0.15, 0}, mflkcScale(dir, 0.88)), 0.08, 0.04)

		// Leveling jack collar, rubber footpad at Y=0, threaded chrome screw & T-handle.
		tip := mflkcAdd(mflkcVec3{0, 0, 0}, mflkcScale(dir, outLen))
		mflkcAddCylinder(base.rubber, mflkcVec3{tip.x, 0.0, tip.z}, mflkcVec3{tip.x, 0.032, tip.z}, 0.15, 0.14, 16, true, true)
		mflkcAddCylinder(base.armorDark, mflkcVec3{tip.x, 0.032, tip.z}, mflkcVec3{tip.x, 0.065, tip.z}, 0.11, 0.09, 12, true, true)
		mflkcAddCylinder(base.armor, mflkcVec3{tip.x, 0.065, tip.z}, mflkcVec3{tip.x, 0.24, tip.z}, 0.075, 0.075, 12, true, true)
		mflkcAddCylinder(base.chrome, mflkcVec3{tip.x, 0.24, tip.z}, mflkcVec3{tip.x, 0.42, tip.z}, 0.028, 0.028, 10, true, true)
		// T-bar crank on top of leveling spindle (slight deterministic angle per leg).
		crankAng := ang + (rng.nextFloat()-0.5)*0.9
		cDir := mflkcVec3{math.Cos(crankAng), 0, math.Sin(crankAng)}
		mflkcAddCylinder(base.gunmetal,
			mflkcAdd(mflkcVec3{tip.x, 0.40, tip.z}, mflkcScale(cDir, -0.11)),
			mflkcAdd(mflkcVec3{tip.x, 0.40, tip.z}, mflkcScale(cDir, 0.11)),
			0.015, 0.015, 8, true, true)

		// Side tie-down rings on outrigger beams.
		mid := mflkcAdd(mflkcVec3{0, 0.12, 0}, mflkcScale(dir, 0.85))
		for _, side := range []float64{-1, 1} {
			boltPos := mflkcAdd(mid, mflkcScale(perp, side*0.09))
			mflkcAddCylinder(base.chrome, boltPos, mflkcAdd(boltPos, mflkcScale(perp, side*0.022)), 0.016, 0.016, 6, true, true)
		}
	}

	// 2. Rotating carriage, armored gun shield, gunner seat, and elevation/traverse handwheels.
	mflkcAddCylinder(turret.armorDark, mflkcVec3{0, 0.34, 0}, mflkcVec3{0, 0.44, 0}, 0.56, 0.58, 24, true, true)
	mflkcAddBox(turret.armor, mflkcVec3{0, 0.48, -0.10}, mflkcVec3{0.94, 0.08, 1.08})

	// Twin side trunnion cheeks rising to trunnion pivot.
	for _, side := range []float64{-1, 1} {
		x := side * 0.44
		// Lower cheek base & upright trunnion pedestal.
		mflkcAddBox(turret.armor, mflkcVec3{x, 0.86, 0.04}, mflkcVec3{0.09, 0.72, 0.42})
		mflkcAddBeam(turret.armorDark, mflkcVec3{x, 0.52, -0.34}, mflkcVec3{x, 1.16, -0.02}, 0.07, 0.10)
		// Circular trunnion bearing cap.
		mflkcAddCylinder(turret.gunmetal,
			mflkcVec3{x - side*0.06, trunnionY, trunnionZ},
			mflkcVec3{x + side*0.07, trunnionY, trunnionZ},
			0.11, 0.11, 16, true, true)
		mflkcAddCylinder(turret.chrome,
			mflkcVec3{x - side*0.07, trunnionY, trunnionZ},
			mflkcVec3{x + side*0.08, trunnionY, trunnionZ},
			0.045, 0.045, 12, true, true)
	}

	// Front armored gun shield plates (left & right sloped plates with barrel embrasure & upper brow).
	shieldZ := 0.54
	for _, side := range []float64{-1, 1} {
		// Main frontal shield wing.
		mflkcAddSlopedPlate(turret.armor,
			mflkcVec3{side * 0.64, 0.54, shieldZ + 0.08},
			mflkcVec3{side * 0.64, 1.68, shieldZ - 0.10},
			0.56, 0.036)
		// Angled outer cheek flap.
		mflkcAddBeam(turret.armor,
			mflkcVec3{side * 0.90, 1.12, shieldZ - 0.02},
			mflkcVec3{side * 0.96, 1.12, shieldZ - 0.36},
			0.032, 1.04)
		// Lower apron plate beneath barrels.
		mflkcAddSlopedPlate(turret.armorDark,
			mflkcVec3{side * 0.20, 0.54, shieldZ + 0.08},
			mflkcVec3{side * 0.20, 0.92, shieldZ + 0.02},
			0.38, 0.032)
		// Shield reinforcement ribs & rivets.
		for r := 0; r < 4; r++ {
			ry := 0.68 + float64(r)*0.28
			rz := shieldZ + 0.06 - float64(r)*0.045
			mflkcAddCylinder(turret.chrome,
				mflkcVec3{side * 0.86, ry, rz},
				mflkcVec3{side * 0.86, ry, rz + 0.028},
				0.012, 0.012, 6, true, true)
		}
		// Sighting port armored brow on shield.
		mflkcAddBox(turret.armorDark, mflkcVec3{side * 0.62, 1.46, shieldZ - 0.01}, mflkcVec3{0.24, 0.045, 0.09})
	}
	// Upper cross-shield bridge above barrels.
	mflkcAddBox(turret.armor, mflkcVec3{0, 1.66, shieldZ - 0.10}, mflkcVec3{0.76, 0.14, 0.036})

	// Optical reflex AA sight mounted on left trunnion cheek.
	mflkcAddBeam(turret.gunmetal, mflkcVec3{-0.46, 1.24, 0.14}, mflkcVec3{-0.62, 1.46, 0.24}, 0.026, 0.026)
	mflkcAddCylinder(turret.gunmetal, mflkcVec3{-0.62, 1.48, 0.12}, mflkcVec3{-0.62, 1.48, 0.36}, 0.046, 0.042, 14, true, true)
	mflkcAddCylinder(turret.optics, mflkcVec3{-0.62, 1.48, 0.35}, mflkcVec3{-0.62, 1.48, 0.37}, 0.036, 0.036, 14, true, true)
	mflkcAddTorus(turret.brass, mflkcVec3{-0.62, 1.48, 0.42}, mflkcVec3{0, 0, 1}, 0.065, 0.008, 16, 8)

	// Rear gunner seat on cantilevered steel frame + foot firing pedals.
	mflkcAddBeam(turret.armorDark, mflkcVec3{0, 0.50, -0.44}, mflkcVec3{0, 0.68, -0.88}, 0.08, 0.06)
	mflkcAddBeam(turret.armorDark, mflkcVec3{0, 0.68, -0.88}, mflkcVec3{0, 0.92, -0.94}, 0.06, 0.06)
	// Seat pan & rubber cushion.
	mflkcAddBox(turret.armor, mflkcVec3{0, 0.94, -0.92}, mflkcVec3{0.38, 0.035, 0.34})
	mflkcAddBox(turret.rubber, mflkcVec3{0, 0.975, -0.92}, mflkcVec3{0.34, 0.04, 0.30})
	// Backrest bracket & curved pad.
	mflkcAddBeam(turret.armorDark, mflkcVec3{0, 0.95, -1.07}, mflkcVec3{0, 1.24, -1.12}, 0.045, 0.03)
	mflkcAddBox(turret.rubber, mflkcVec3{0, 1.22, -1.09}, mflkcVec3{0.32, 0.14, 0.045})
	// Twin foot pedals.
	for _, side := range []float64{-1, 1} {
		mflkcAddBeam(turret.armorDark, mflkcVec3{side * 0.18, 0.50, -0.52}, mflkcVec3{side * 0.24, 0.54, -0.74}, 0.03, 0.03)
		mflkcAddBox(turret.gunmetal, mflkcVec3{side * 0.24, 0.56, -0.74}, mflkcVec3{0.10, 0.025, 0.16})
	}

	// Twin spoked elevation (left) & traverse (right) handwheels with crank grips.
	for _, side := range []float64{-1, 1} {
		hx := side * 0.52
		hy := 0.98
		hz := -0.34
		// Gearbox housing on cheek.
		mflkcAddBox(turret.armorDark, mflkcVec3{side * 0.47, hy, hz}, mflkcVec3{0.08, 0.16, 0.16})
		// Shaft protruding outward.
		mflkcAddCylinder(turret.chrome, mflkcVec3{hx, hy, hz}, mflkcVec3{hx + side*0.14, hy, hz}, 0.022, 0.022, 10, true, true)
		wx := hx + side*0.14
		// Handwheel rim (torus in YZ plane).
		mflkcAddTorus(turret.chrome, mflkcVec3{wx, hy, hz}, mflkcVec3{1, 0, 0}, 0.14, 0.015, 20, 8)
		// 4 spokes.
		for sp := 0; sp < 4; sp++ {
			sa := float64(sp)*math.Pi/2.0 + 0.3
			sy := math.Cos(sa) * 0.135
			sz := math.Sin(sa) * 0.135
			mflkcAddCylinder(turret.gunmetal, mflkcVec3{wx, hy, hz}, mflkcVec3{wx, hy + sy, hz + sz}, 0.01, 0.01, 6, true, true)
		}
		// Rubber crank handle.
		mflkcAddCylinder(turret.rubber,
			mflkcVec3{wx, hy + 0.135, hz},
			mflkcVec3{wx + side*0.09, hy + 0.135, hz},
			0.018, 0.016, 8, true, true)
	}

	// 3. Elevating quad-barrel autocannon cradle, cooling jackets, muzzle brakes & drum ammo feeds.
	// Central cradle frame & twin brass elevation gear quadrant arcs.
	mflkcAddBox(gun.armorDark, mflkcVec3{0, trunnionY, trunnionZ}, mflkcVec3{0.78, 0.32, 0.52})
	for _, side := range []float64{-1, 1} {
		mflkcAddBox(gun.brass, mflkcVec3{side * 0.36, trunnionY - 0.20, trunnionZ - 0.06}, mflkcVec3{0.032, 0.24, 0.34})
	}

	// 4 staggered quad barrels: upper pair narrower, lower pair slightly wider.
	barrelOffsets := [4][2]float64{
		{-0.19, trunnionY + 0.14},
		{0.19, trunnionY + 0.14},
		{-0.25, trunnionY - 0.12},
		{0.25, trunnionY - 0.12},
	}
	for idx, bo := range barrelOffsets {
		bx, by := bo[0], bo[1]
		side := 1.0
		if bx < 0 {
			side = -1.0
		}

		// Armored breech & receiver block.
		mflkcAddBox(gun.gunmetal, mflkcVec3{bx, by, trunnionZ - 0.08}, mflkcVec3{0.13, 0.14, 0.68})
		// Top receiver cover latch.
		mflkcAddBox(gun.armorDark, mflkcVec3{bx, by + 0.08, trunnionZ - 0.12}, mflkcVec3{0.10, 0.03, 0.42})

		// Underslung recoil recuperator cylinder + chrome piston rod.
		mflkcAddCylinder(gun.armorDark,
			mflkcVec3{bx, by - 0.095, trunnionZ - 0.24},
			mflkcVec3{bx, by - 0.095, trunnionZ + 0.42},
			0.034, 0.034, 10, true, true)
		mflkcAddCylinder(gun.chrome,
			mflkcVec3{bx, by - 0.095, trunnionZ + 0.42},
			mflkcVec3{bx, by - 0.095, trunnionZ + 0.68},
			0.018, 0.018, 8, true, true)

		// Ribbed/perforated cooling jacket shroud.
		jacketStart := trunnionZ + 0.26
		jacketEnd := trunnionZ + 0.92
		mflkcAddCylinder(gun.armorDark,
			mflkcVec3{bx, by, jacketStart},
			mflkcVec3{bx, by, jacketEnd},
			0.056, 0.052, 14, true, true)
		for r := 0; r < 6; r++ {
			rz := jacketStart + 0.07 + float64(r)*0.10
			mflkcAddCylinder(gun.gunmetal,
				mflkcVec3{bx, by, rz - 0.016},
				mflkcVec3{bx, by, rz + 0.016},
				0.064, 0.064, 14, true, true)
		}

		// Tapered steel autocannon barrel.
		barrelEnd := trunnionZ + 2.04
		mflkcAddCylinder(gun.gunmetal,
			mflkcVec3{bx, by, jacketEnd},
			mflkcVec3{bx, by, barrelEnd},
			0.040, 0.028, 14, true, true)

		// Conical flared flash hider / muzzle brake.
		mflkcAddCylinder(gun.gunmetal,
			mflkcVec3{bx, by, barrelEnd},
			mflkcVec3{bx, by, barrelEnd + 0.06},
			0.036, 0.036, 12, true, true)
		mflkcAddCylinder(gun.gunmetal,
			mflkcVec3{bx, by, barrelEnd + 0.06},
			mflkcVec3{bx, by, barrelEnd + 0.24},
			0.032, 0.054, 14, true, true)
		// Muzzle brake collar ring.
		mflkcAddTorus(gun.armorDark, mflkcVec3{bx, by, barrelEnd + 0.22}, mflkcVec3{0, 0, 1}, 0.052, 0.008, 14, 8)

		// Side-mounted cylindrical drum ammo magazine & feed chute.
		drumX := bx + side*0.21
		drumZ := trunnionZ + 0.02 + float64(idx%2)*0.02
		mflkcAddBox(gun.armorDark, mflkcVec3{bx + side*0.11, by, drumZ}, mflkcVec3{0.12, 0.09, 0.14})
		mflkcAddCylinder(gun.armor,
			mflkcVec3{drumX - side*0.075, by + 0.02, drumZ},
			mflkcVec3{drumX + side*0.075, by + 0.02, drumZ},
			0.16, 0.16, 18, true, true)
		// Drum hub cap & brass ammo indicator window.
		mflkcAddCylinder(gun.chrome,
			mflkcVec3{drumX + side*0.075, by + 0.02, drumZ},
			mflkcVec3{drumX + side*0.092, by + 0.02, drumZ},
			0.045, 0.040, 10, true, true)
		mflkcAddCylinder(gun.brass,
			mflkcVec3{drumX - side*0.03, by + 0.15, drumZ},
			mflkcVec3{drumX + side*0.03, by + 0.15, drumZ},
			0.022, 0.022, 8, true, true)
	}

	return trunnionY, trunnionZ
}

// --- Style 2: Modern Naval Twin-Autocannon CIWS Turret ---

func mflkcBuildNaval(base, turret, gun *mflkcMaterials, rng *mflkcRNG) (trunnionY, trunnionZ float64) {
	trunnionY = 1.28
	trunnionZ = 0.22

	// 1. Armored deck mounting ring & cylindrical barbette base (grounded at Y = 0).
	mflkcAddCylinder(base.armorDark, mflkcVec3{0, 0.0, 0}, mflkcVec3{0, 0.11, 0}, 1.18, 1.15, 32, true, true)
	mflkcAddCylinder(base.armor, mflkcVec3{0, 0.11, 0}, mflkcVec3{0, 0.50, 0}, 0.96, 0.92, 32, true, true)
	mflkcAddCylinder(base.gunmetal, mflkcVec3{0, 0.50, 0}, mflkcVec3{0, 0.58, 0}, 0.94, 0.94, 32, true, true)

	// 16 hex deck anchor bolts around base flange + 8 vertical stiffener gussets.
	for i := 0; i < 16; i++ {
		ang := 2 * math.Pi * float64(i) / 16.0
		bx := math.Cos(ang) * 1.07
		bz := math.Sin(ang) * 1.07
		mflkcAddCylinder(base.chrome, mflkcVec3{bx, 0.11, bz}, mflkcVec3{bx, 0.155, bz}, 0.026, 0.026, 6, true, true)
		if i%2 == 0 {
			gx := math.Cos(ang) * 0.97
			gz := math.Sin(ang) * 0.97
			mflkcAddBeam(base.armorDark, mflkcVec3{gx, 0.11, gz}, mflkcVec3{math.Cos(ang) * 0.91, 0.48, math.Sin(ang) * 0.91}, 0.05, 0.08)
		}
	}
	// Deck hydraulic junction box & power conduits.
	mflkcAddBox(base.armorDark, mflkcVec3{-0.96, 0.24, -0.35}, mflkcVec3{0.22, 0.26, 0.28})
	for c := 0; c < 2; c++ {
		offZ := -0.40 + float64(c)*0.10
		mflkcAddTube(base.rubber, []mflkcVec3{
			{-1.04, 0.04, offZ},
			{-1.08, 0.14, offZ},
			{-1.04, 0.24, offZ},
		}, 0.022, 8, false)
	}

	// 2. Faceted stealth-angled armored turret housing, tall radome, and FLIR optical pod.
	// Lower turret ring skirt & main faceted armored hull.
	mflkcAddCylinder(turret.armorDark, mflkcVec3{0, 0.58, 0}, mflkcVec3{0, 0.68, 0}, 0.92, 0.90, 24, true, true)
	// Main armored turret hull blocks (faceted stealth silhouette).
	mflkcAddBox(turret.armor, mflkcVec3{0, 1.14, -0.14}, mflkcVec3{1.46, 0.92, 1.48})
	// Sloped front glacis cheeks left & right of central gun bay.
	for _, side := range []float64{-1, 1} {
		mflkcAddSlopedPlate(turret.armor,
			mflkcVec3{side * 0.56, 0.68, 0.72},
			mflkcVec3{side * 0.52, 1.56, 0.42},
			0.38, 0.14)
		// Angled upper side bevel plates.
		mflkcAddSlopedPlate(turret.armor,
			mflkcVec3{side * 0.76, 1.24, -0.14},
			mflkcVec3{side * 0.60, 1.66, -0.14},
			1.42, 0.08)
		// Side cooling louver grilles.
		for lv := 0; lv < 4; lv++ {
			ly := 0.86 + float64(lv)*0.11
			mflkcAddBox(turret.armorDark, mflkcVec3{side * 0.74, ly, -0.44}, mflkcVec3{0.04, 0.04, 0.46})
		}
		// Trunnion cheek bearing bosses.
		mflkcAddCylinder(turret.gunmetal,
			mflkcVec3{side * 0.34, trunnionY, trunnionZ},
			mflkcVec3{side * 0.46, trunnionY, trunnionZ},
			0.14, 0.14, 16, true, true)
	}
	// Roof deck plate & rear bustle overhang with armored access hatch.
	mflkcAddBox(turret.armor, mflkcVec3{0, 1.64, -0.18}, mflkcVec3{1.22, 0.10, 1.38})
	mflkcAddBox(turret.armorDark, mflkcVec3{0, 1.12, -0.90}, mflkcVec3{0.68, 0.64, 0.08})
	mflkcAddCylinder(turret.chrome, mflkcVec3{0.22, 1.12, -0.95}, mflkcVec3{0.22, 1.22, -0.95}, 0.016, 0.016, 8, true, true)

	// Iconic naval search-and-track radome on turret roof (lathed composite cylinder + dome).
	radomeBaseY := 1.69
	radomeZ := -0.18
	mflkcAddCylinder(turret.armorDark, mflkcVec3{0, radomeBaseY, radomeZ}, mflkcVec3{0, radomeBaseY + 0.08, radomeZ}, 0.46, 0.44, 24, true, true)
	// Base flange bolts.
	for i := 0; i < 12; i++ {
		ang := 2 * math.Pi * float64(i) / 12.0
		mflkcAddCylinder(turret.chrome,
			mflkcVec3{math.Cos(ang) * 0.44, radomeBaseY + 0.08, radomeZ + math.Sin(ang)*0.44},
			mflkcVec3{math.Cos(ang) * 0.44, radomeBaseY + 0.11, radomeZ + math.Sin(ang)*0.44},
			0.014, 0.014, 6, true, true)
	}
	// Smooth composite radome body + hemispherical cap.
	mflkcAddCylinder(turret.radome, mflkcVec3{0, radomeBaseY + 0.08, radomeZ}, mflkcVec3{0, radomeBaseY + 0.72, radomeZ}, 0.41, 0.40, 28, true, false)
	mflkcAddSphere(turret.radome, mflkcVec3{0, radomeBaseY + 0.72, radomeZ}, 0.40, 28, 14, radomeBaseY+0.72)
	// Top lightning-arrestor finial.
	mflkcAddCylinder(turret.chrome, mflkcVec3{0, radomeBaseY + 1.10, radomeZ}, mflkcVec3{0, radomeBaseY + 1.22, radomeZ}, 0.014, 0.005, 8, true, true)

	// Starboard electro-optic / FLIR tracking turret pod.
	eoX, eoY, eoZ := 0.56, 1.88, 0.24
	mflkcAddCylinder(turret.armorDark, mflkcVec3{eoX, 1.68, eoZ}, mflkcVec3{eoX, 1.78, eoZ}, 0.11, 0.10, 12, true, true)
	mflkcAddBox(turret.armorDark, mflkcVec3{eoX - 0.11, eoY - 0.02, eoZ}, mflkcVec3{0.04, 0.20, 0.14})
	mflkcAddBox(turret.armorDark, mflkcVec3{eoX + 0.11, eoY - 0.02, eoZ}, mflkcVec3{0.04, 0.20, 0.14})
	mflkcAddSphere(turret.armor, mflkcVec3{eoX, eoY, eoZ}, 0.12, 16, 10, -10)
	mflkcAddCylinder(turret.gunmetal, mflkcVec3{eoX, eoY, eoZ + 0.07}, mflkcVec3{eoX, eoY, eoZ + 0.14}, 0.068, 0.062, 14, true, true)
	mflkcAddCylinder(turret.optics, mflkcVec3{eoX, eoY, eoZ + 0.13}, mflkcVec3{eoX, eoY, eoZ + 0.15}, 0.054, 0.054, 14, true, true)
	// Status indicator LED on FLIR pod.
	mflkcAddSphere(turret.emissive, mflkcVec3{eoX + 0.07, eoY + 0.07, eoZ + 0.08}, 0.016, 8, 6, -10)

	// Port-side whip comms antenna.
	antJitter := (rng.nextFloat() - 0.5) * 0.04
	mflkcAddCylinder(turret.armorDark, mflkcVec3{-0.52, 1.68, -0.64}, mflkcVec3{-0.52, 1.76, -0.64}, 0.032, 0.024, 8, true, true)
	mflkcAddCylinder(turret.gunmetal, mflkcVec3{-0.52, 1.76, -0.64}, mflkcVec3{-0.52 + antJitter, 2.52, -0.68}, 0.010, 0.004, 6, true, true)

	// 3. Elevating twin-autocannon CIWS gun assembly, thermal jackets, muzzle brakes & underslung ammo drums.
	// Armored mantlet cradle housing.
	mflkcAddBox(gun.armor, mflkcVec3{0, trunnionY, trunnionZ + 0.08}, mflkcVec3{0.62, 0.44, 0.72})
	mflkcAddBox(gun.armorDark, mflkcVec3{0, trunnionY + 0.06, trunnionZ + 0.42}, mflkcVec3{0.54, 0.30, 0.16})

	// Twin 35mm autocannons.
	for _, side := range []float64{-1, 1} {
		bx := side * 0.18
		by := trunnionY + 0.04

		// Heavy breech & recoil cylinder.
		mflkcAddBox(gun.gunmetal, mflkcVec3{bx, by, trunnionZ + 0.12}, mflkcVec3{0.16, 0.18, 0.64})
		mflkcAddCylinder(gun.chrome,
			mflkcVec3{bx, by - 0.13, trunnionZ + 0.30},
			mflkcVec3{bx, by - 0.13, trunnionZ + 0.92},
			0.026, 0.026, 10, true, true)

		// Finned thermal cooling jacket shroud.
		j0 := trunnionZ + 0.46
		j1 := trunnionZ + 1.24
		mflkcAddCylinder(gun.armorDark, mflkcVec3{bx, by, j0}, mflkcVec3{bx, by, j1}, 0.072, 0.066, 16, true, true)
		for f := 0; f < 8; f++ {
			fz := j0 + 0.06 + float64(f)*0.095
			mflkcAddCylinder(gun.gunmetal, mflkcVec3{bx, by, fz - 0.018}, mflkcVec3{bx, by, fz + 0.018}, 0.082, 0.082, 16, true, true)
		}

		// Heavy tapered autocannon barrel.
		bEnd := trunnionZ + 2.34
		mflkcAddCylinder(gun.gunmetal, mflkcVec3{bx, by, j1}, mflkcVec3{bx, by, bEnd}, 0.052, 0.038, 16, true, true)

		// Multi-baffle slotted muzzle brake.
		mflkcAddCylinder(gun.armorDark, mflkcVec3{bx, by, bEnd}, mflkcVec3{bx, by, bEnd + 0.28}, 0.046, 0.046, 14, true, true)
		for bf := 0; bf < 3; bf++ {
			bz := bEnd + 0.05 + float64(bf)*0.085
			mflkcAddCylinder(gun.gunmetal, mflkcVec3{bx, by, bz - 0.018}, mflkcVec3{bx, by, bz + 0.018}, 0.066, 0.066, 14, true, true)
		}

		// Underslung high-capacity drum ammo magazine & armored link feed chute.
		mflkcAddCylinder(gun.armorDark,
			mflkcVec3{bx, trunnionY - 0.30, trunnionZ - 0.14},
			mflkcVec3{bx, trunnionY - 0.30, trunnionZ + 0.34},
			0.15, 0.15, 18, true, true)
		mflkcAddCylinder(gun.brass,
			mflkcVec3{bx, trunnionY - 0.30, trunnionZ + 0.34},
			mflkcVec3{bx, trunnionY - 0.30, trunnionZ + 0.37},
			0.11, 0.10, 14, true, true)
		mflkcAddBox(gun.armor, mflkcVec3{bx, trunnionY - 0.14, trunnionZ + 0.12}, mflkcVec3{0.10, 0.20, 0.22})
	}

	// Mid-barrel structural tie-bar brace linking the twin barrels.
	mflkcAddBox(gun.armor, mflkcVec3{0, trunnionY + 0.04, trunnionZ + 1.66}, mflkcVec3{0.44, 0.09, 0.10})
	// Radar boresight calibration bar under tie-bar.
	mflkcAddCylinder(gun.chrome, mflkcVec3{0, trunnionY - 0.03, trunnionZ + 1.56}, mflkcVec3{0, trunnionY - 0.03, trunnionZ + 1.76}, 0.016, 0.016, 8, true, true)

	return trunnionY, trunnionZ
}

// --- Style 3: Sci-Fi Rail-Flak Orbital Defense Turret ---

func mflkcBuildSciFi(base, turret, gun *mflkcMaterials, rng *mflkcRNG) (trunnionY, trunnionZ float64) {
	trunnionY = 1.36
	trunnionZ = 0.08

	// 1. Heavy octagonal armored turret ring & 4 hydraulic stabilizer outrigger clamps (grounded at Y = 0).
	mflkcAddCylinder(base.armorDark, mflkcVec3{0, 0.0, 0}, mflkcVec3{0, 0.18, 0}, 1.34, 1.24, 8, true, true)
	mflkcAddCylinder(base.armor, mflkcVec3{0, 0.18, 0}, mflkcVec3{0, 0.44, 0}, 1.08, 1.02, 16, true, true)
	// Glowing azimuth energy transfer collar.
	mflkcAddCylinder(base.emissive, mflkcVec3{0, 0.44, 0}, mflkcVec3{0, 0.485, 0}, 1.00, 1.00, 24, true, true)
	mflkcAddCylinder(base.gunmetal, mflkcVec3{0, 0.485, 0}, mflkcVec3{0, 0.56, 0}, 1.04, 1.04, 24, true, true)

	// 4 hydraulic stabilizer outrigger legs at 0, 90, 180, 270 degrees.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		dir := mflkcVec3{math.Cos(ang), 0, math.Sin(ang)}
		pIn := mflkcScale(dir, 1.05)
		pOut := mflkcScale(dir, 1.62)

		// Sloped armored outrigger strut.
		mflkcAddBeam(base.armor, mflkcVec3{pIn.x, 0.34, pIn.z}, mflkcVec3{pOut.x, 0.10, pOut.z}, 0.24, 0.16)
		// Hydraulic chrome piston actuator above strut.
		mflkcAddCylinder(base.chrome,
			mflkcVec3{pIn.x * 0.96, 0.42, pIn.z * 0.96},
			mflkcVec3{pOut.x * 0.90, 0.18, pOut.z * 0.90},
			0.036, 0.036, 10, true, true)
		// Rubber stabilizer foot pad grounded at Y=0.
		mflkcAddCylinder(base.rubber, mflkcVec3{pOut.x, 0.0, pOut.z}, mflkcVec3{pOut.x, 0.05, pOut.z}, 0.20, 0.18, 8, true, true)
		mflkcAddCylinder(base.armorDark, mflkcVec3{pOut.x, 0.05, pOut.z}, mflkcVec3{pOut.x, 0.13, pOut.z}, 0.16, 0.14, 8, true, true)
		// Emissive lock status bar on outrigger side.
		mMid := mflkcScale(dir, 1.34)
		mflkcAddBox(base.emissive, mflkcVec3{mMid.x, 0.24, mMid.z}, mflkcVec3{0.08, 0.03, 0.08})
	}

	// 2. Angular faceted sci-fi turret hull, capacitor sponsons, rear heat-sink fins & dorsal sensor array.
	mflkcAddCylinder(turret.armorDark, mflkcVec3{0, 0.56, 0}, mflkcVec3{0, 0.68, 0}, 1.00, 0.98, 16, true, true)
	// Core armored turret hull.
	mflkcAddBox(turret.armor, mflkcVec3{0, 1.14, -0.14}, mflkcVec3{1.42, 0.90, 1.56})
	// Sloped armored prow & side capacitor sponsons.
	for _, side := range []float64{-1, 1} {
		// Armored capacitor sponson pod.
		mflkcAddBox(turret.armorDark, mflkcVec3{side * 0.86, 1.08, -0.12}, mflkcVec3{0.34, 0.62, 1.24})
		mflkcAddSlopedPlate(turret.armor,
			mflkcVec3{side * 0.94, 0.78, 0.56},
			mflkcVec3{side * 0.88, 1.40, 0.34},
			0.30, 0.09)
		// Glowing plasma capacitor conduit strip along outer sponson.
		mflkcAddBox(turret.emissive, mflkcVec3{side * 1.04, 1.10, -0.10}, mflkcVec3{0.025, 0.06, 0.96})
		// Elevated armored trunnion cheek walls.
		mflkcAddBox(turret.armor, mflkcVec3{side * 0.50, 1.30, 0.06}, mflkcVec3{0.14, 0.56, 0.66})
		mflkcAddCylinder(turret.brass,
			mflkcVec3{side * 0.44, trunnionY, trunnionZ},
			mflkcVec3{side * 0.60, trunnionY, trunnionZ},
			0.15, 0.15, 16, true, true)
	}

	// Rear radiator heat-sink fin array with glowing thermal core behind.
	mflkcAddBox(turret.emissive, mflkcVec3{0, 1.12, -0.92}, mflkcVec3{1.10, 0.52, 0.06})
	for f := -5; f <= 5; f++ {
		fx := float64(f) * 0.10
		mflkcAddBox(turret.armorDark, mflkcVec3{fx, 1.12, -1.00}, mflkcVec3{0.032, 0.62, 0.20})
	}

	// Dorsal orbital target-acquisition sensor mast & faceted radar array.
	mastX := 0.0
	mastZ := -0.44
	mflkcAddBox(turret.armorDark, mflkcVec3{mastX, 1.66, mastZ}, mflkcVec3{0.68, 0.16, 0.56})
	mflkcAddCylinder(turret.gunmetal, mflkcVec3{mastX, 1.74, mastZ}, mflkcVec3{mastX, 1.98, mastZ}, 0.14, 0.11, 12, true, true)
	// Angled phased-array radar panel + radome backing.
	mflkcAddSlopedPlate(turret.radome,
		mflkcVec3{mastX, 1.96, mastZ + 0.10},
		mflkcVec3{mastX, 2.38, mastZ - 0.10},
		0.76, 0.10)
	mflkcAddBox(turret.armorDark, mflkcVec3{mastX, 2.17, mastZ - 0.06}, mflkcVec3{0.82, 0.44, 0.08})
	// Central targeting optic & emissive orbital lock core.
	mflkcAddCylinder(turret.optics, mflkcVec3{mastX, 2.18, mastZ + 0.04}, mflkcVec3{mastX, 2.18, mastZ + 0.10}, 0.11, 0.09, 14, true, true)
	mflkcAddTorus(turret.emissive, mflkcVec3{mastX, 2.18, mastZ + 0.09}, mflkcVec3{0, 0, 1}, 0.125, 0.014, 16, 8)

	// 3. Elevating quad electromagnetic rail-flak accelerator assembly & rear power/ammo capacitor drums.
	mflkcAddBox(gun.armorDark, mflkcVec3{0, trunnionY, trunnionZ + 0.04}, mflkcVec3{0.86, 0.52, 0.88})
	mflkcAddBox(gun.armor, mflkcVec3{0, trunnionY + 0.02, trunnionZ + 0.44}, mflkcVec3{0.82, 0.46, 0.18})

	// Twin rear high-voltage capacitor / flechette drum pods on elevating cradle.
	for _, side := range []float64{-1, 1} {
		dx := side * 0.44
		mflkcAddCylinder(gun.armor,
			mflkcVec3{dx, trunnionY, trunnionZ - 0.72},
			mflkcVec3{dx, trunnionY, trunnionZ - 0.18},
			0.18, 0.18, 16, true, true)
		// Copper/brass induction rings on drum.
		for r := 0; r < 3; r++ {
			rz := trunnionZ - 0.62 + float64(r)*0.16
			mflkcAddCylinder(gun.brass, mflkcVec3{dx, trunnionY, rz - 0.018}, mflkcVec3{dx, trunnionY, rz + 0.018}, 0.195, 0.195, 16, true, true)
		}
		mflkcAddCylinder(gun.emissive,
			mflkcVec3{dx, trunnionY, trunnionZ - 0.75},
			mflkcVec3{dx, trunnionY, trunnionZ - 0.72},
			0.11, 0.11, 12, true, true)
	}

	// Quad electromagnetic rail-flak barrels (2x2 cluster).
	railOffsets := [4][2]float64{
		{-0.22, trunnionY + 0.15},
		{0.22, trunnionY + 0.15},
		{-0.22, trunnionY - 0.15},
		{0.22, trunnionY - 0.15},
	}
	coilPhase := int(rng.nextU64() % 2)
	for _, ro := range railOffsets {
		rx, ry := ro[0], ro[1]
		zStart := trunnionZ + 0.48
		zEnd := trunnionZ + 2.38

		// Upper & lower split conductive rail beams.
		mflkcAddBox(gun.gunmetal, mflkcVec3{rx, ry + 0.044, 0.5 * (zStart + zEnd)}, mflkcVec3{0.068, 0.030, zEnd - zStart})
		mflkcAddBox(gun.gunmetal, mflkcVec3{rx, ry - 0.044, 0.5 * (zStart + zEnd)}, mflkcVec3{0.068, 0.030, zEnd - zStart})

		// Glowing plasma accelerator strip running down the inner rail gap.
		mflkcAddBox(gun.emissive, mflkcVec3{rx, ry, 0.5 * (zStart + zEnd - 0.08)}, mflkcVec3{0.028, 0.022, zEnd - zStart - 0.12})

		// Armored breech shroud & periodic copper/brass magnetic induction coils.
		mflkcAddBox(gun.armor, mflkcVec3{rx, ry, zStart + 0.34}, mflkcVec3{0.12, 0.13, 0.68})
		for c := 0; c < 5; c++ {
			cz := zStart + 0.76 + float64(c)*0.29 + float64(coilPhase)*0.02
			mflkcAddBox(gun.brass, mflkcVec3{rx, ry, cz}, mflkcVec3{0.105, 0.125, 0.055})
		}

		// Open magnetic muzzle accelerator brake rings.
		for m := 0; m < 2; m++ {
			mz := zEnd + 0.08 + float64(m)*0.11
			mflkcAddTorus(gun.armorDark, mflkcVec3{rx, ry, mz}, mflkcVec3{0, 0, 1}, 0.062, 0.013, 14, 8)
		}
		mflkcAddTorus(gun.emissive, mflkcVec3{rx, ry, zEnd + 0.135}, mflkcVec3{0, 0, 1}, 0.052, 0.008, 14, 8)
	}

	// Heavy armored central barrel stabilizer bridge.
	mflkcAddBox(gun.armor, mflkcVec3{0, trunnionY, trunnionZ + 1.48}, mflkcVec3{0.62, 0.44, 0.16})

	return trunnionY, trunnionZ
}

// --- Submesh & vector math primitives ---

type mflkcVec3 struct {
	x, y, z float64
}

func mflkcAdd(a, b mflkcVec3) mflkcVec3           { return mflkcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mflkcSub(a, b mflkcVec3) mflkcVec3           { return mflkcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mflkcScale(a mflkcVec3, s float64) mflkcVec3 { return mflkcVec3{a.x * s, a.y * s, a.z * s} }
func mflkcDot(a, b mflkcVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }
func mflkcLen(a mflkcVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mflkcCross(a, b mflkcVec3) mflkcVec3 {
	return mflkcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mflkcUnit(a mflkcVec3) mflkcVec3 {
	l := mflkcLen(a)
	if l < 1e-12 {
		return mflkcVec3{0, 1, 0}
	}
	return mflkcVec3{a.x / l, a.y / l, a.z / l}
}

func mflkcOrthoBasis(axis mflkcVec3) (mflkcVec3, mflkcVec3) {
	ref := mflkcVec3{0, 1, 0}
	if math.Abs(mflkcDot(axis, ref)) > 0.92 {
		ref = mflkcVec3{1, 0, 0}
	}
	u := mflkcUnit(mflkcCross(ref, axis))
	v := mflkcUnit(mflkcCross(axis, u))
	return u, v
}

type mflkcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mflkcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mflkcUnit(mflkcVec3{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mflkcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mflkcSubmesh) appendSubmesh(other *mflkcSubmesh) {
	if other == nil || len(other.positions) == 0 {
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

// rotateXAround tilts +Z upward toward +Y by rad around the horizontal pivot line (y=py, z=pz).
func (s *mflkcSubmesh) rotateXAround(py, pz, rad float64) {
	c := math.Cos(rad)
	sn := math.Sin(rad)
	for i := range s.positions {
		dy := float64(s.positions[i].Y) - py
		dz := float64(s.positions[i].Z) - pz
		s.positions[i].Y = float32(py + dy*c + dz*sn)
		s.positions[i].Z = float32(pz - dy*sn + dz*c)

		ny := float64(s.normals[i].Y)
		nz := float64(s.normals[i].Z)
		n := mflkcUnit(mflkcVec3{float64(s.normals[i].X), ny*c + nz*sn, -ny*sn + nz*c})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

// rotateY rotates around the vertical Y axis by rad (yaw).
func (s *mflkcSubmesh) rotateY(rad float64) {
	c := math.Cos(rad)
	sn := math.Sin(rad)
	for i := range s.positions {
		x := float64(s.positions[i].X)
		z := float64(s.positions[i].Z)
		s.positions[i].X = float32(x*c + z*sn)
		s.positions[i].Z = float32(-x*sn + z*c)

		nx := float64(s.normals[i].X)
		nz := float64(s.normals[i].Z)
		n := mflkcUnit(mflkcVec3{nx*c + nz*sn, float64(s.normals[i].Y), -nx*sn + nz*c})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

func (s *mflkcSubmesh) scaleNonUniform(sx, sy, sz float64) {
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

		n := mflkcUnit(mflkcVec3{
			float64(s.normals[i].X) / sx,
			float64(s.normals[i].Y) / sy,
			float64(s.normals[i].Z) / sz,
		})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

func mflkcAddQuad(sub *mflkcSubmesh, p0, p1, p2, p3, n mflkcVec3, u0, v0, u1, v1 float64) {
	i0 := sub.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	i1 := sub.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	i2 := sub.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	i3 := sub.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	sub.addTri(i0, i1, i2)
	sub.addTri(i0, i2, i3)
}

func mflkcAddOrientedBox(sub *mflkcSubmesh, center, axisX, axisY, axisZ mflkcVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ex := mflkcScale(axisX, hx)
	ey := mflkcScale(axisY, hy)
	ez := mflkcScale(axisZ, hz)

	c000 := mflkcSub(mflkcSub(mflkcSub(center, ex), ey), ez)
	c100 := mflkcSub(mflkcSub(mflkcAdd(center, ex), ey), ez)
	c110 := mflkcSub(mflkcAdd(mflkcAdd(center, ex), ey), ez)
	c010 := mflkcSub(mflkcAdd(mflkcSub(center, ex), ey), ez)
	c001 := mflkcAdd(mflkcSub(mflkcSub(center, ex), ey), ez)
	c101 := mflkcAdd(mflkcSub(mflkcAdd(center, ex), ey), ez)
	c111 := mflkcAdd(mflkcAdd(mflkcAdd(center, ex), ey), ez)
	c011 := mflkcAdd(mflkcAdd(mflkcSub(center, ex), ey), ez)

	// +Z
	mflkcAddQuad(sub, c001, c101, c111, c011, axisZ, 0, 0, 1, 1)
	// -Z
	mflkcAddQuad(sub, c100, c000, c010, c110, mflkcScale(axisZ, -1), 0, 0, 1, 1)
	// +X
	mflkcAddQuad(sub, c101, c100, c110, c111, axisX, 0, 0, 1, 1)
	// -X
	mflkcAddQuad(sub, c000, c001, c011, c010, mflkcScale(axisX, -1), 0, 0, 1, 1)
	// +Y
	mflkcAddQuad(sub, c011, c111, c110, c010, axisY, 0, 0, 1, 1)
	// -Y
	mflkcAddQuad(sub, c000, c100, c101, c001, mflkcScale(axisY, -1), 0, 0, 1, 1)
}

func mflkcAddBox(sub *mflkcSubmesh, center, size mflkcVec3) {
	mflkcAddOrientedBox(sub, center,
		mflkcVec3{1, 0, 0}, mflkcVec3{0, 1, 0}, mflkcVec3{0, 0, 1},
		size.x*0.5, size.y*0.5, size.z*0.5)
}

// mflkcAddBeam builds a rectangular structural beam from a to b with width w and height h.
func mflkcAddBeam(sub *mflkcSubmesh, a, b mflkcVec3, w, h float64) {
	diff := mflkcSub(b, a)
	length := mflkcLen(diff)
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	axisZ := mflkcScale(diff, 1.0/length)
	up := mflkcVec3{0, 1, 0}
	if math.Abs(mflkcDot(axisZ, up)) > 0.96 {
		up = mflkcVec3{0, 0, 1}
	}
	axisX := mflkcUnit(mflkcCross(up, axisZ))
	axisY := mflkcUnit(mflkcCross(axisZ, axisX))
	center := mflkcScale(mflkcAdd(a, b), 0.5)
	mflkcAddOrientedBox(sub, center, axisX, axisY, axisZ, w*0.5, h*0.5, length*0.5)
}

// mflkcAddSlopedPlate builds an angled armor plate spanning from bot to top with width w and thickness t.
func mflkcAddSlopedPlate(sub *mflkcSubmesh, bot, top mflkcVec3, w, t float64) {
	diff := mflkcSub(top, bot)
	length := mflkcLen(diff)
	if length < 1e-6 || w <= 0 || t <= 0 {
		return
	}
	axisY := mflkcScale(diff, 1.0/length)
	refX := mflkcVec3{1, 0, 0}
	if math.Abs(mflkcDot(axisY, refX)) > 0.96 {
		refX = mflkcVec3{0, 0, 1}
	}
	axisZ := mflkcUnit(mflkcCross(refX, axisY))
	axisX := mflkcUnit(mflkcCross(axisY, axisZ))
	center := mflkcScale(mflkcAdd(bot, top), 0.5)
	mflkcAddOrientedBox(sub, center, axisX, axisY, axisZ, w*0.5, length*0.5, t*0.5)
}

func mflkcAddCylinder(sub *mflkcSubmesh, a, b mflkcVec3, rA, rB float64, segs int, capA, capB bool) {
	diff := mflkcSub(b, a)
	length := mflkcLen(diff)
	if length < 1e-7 || segs < 3 || (rA <= 0 && rB <= 0) {
		return
	}
	axis := mflkcScale(diff, 1.0/length)
	u, v := mflkcOrthoBasis(axis)

	slope := (rA - rB) / length
	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mflkcAdd(mflkcScale(u, ca), mflkcScale(v, sa))
		n := mflkcUnit(mflkcAdd(rad, mflkcScale(axis, slope)))

		pa := mflkcAdd(a, mflkcScale(rad, rA))
		pb := mflkcAdd(b, mflkcScale(rad, rB))
		ringA[i] = sub.addVertex(pa.x, pa.y, pa.z, n.x, n.y, n.z, t, 0)
		ringB[i] = sub.addVertex(pb.x, pb.y, pb.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ringA[i], ringA[i+1], ringB[i+1])
		sub.addTri(ringA[i], ringB[i+1], ringB[i])
	}

	if capA && rA > 1e-7 {
		na := mflkcScale(axis, -1)
		cIdx := sub.addVertex(a.x, a.y, a.z, na.x, na.y, na.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mflkcAdd(mflkcScale(u, ca), mflkcScale(v, sa))
			p := mflkcAdd(a, mflkcScale(rad, rA))
			capRing[i] = sub.addVertex(p.x, p.y, p.z, na.x, na.y, na.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capB && rB > 1e-7 {
		cIdx := sub.addVertex(b.x, b.y, b.z, axis.x, axis.y, axis.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mflkcAdd(mflkcScale(u, ca), mflkcScale(v, sa))
			p := mflkcAdd(b, mflkcScale(rad, rB))
			capRing[i] = sub.addVertex(p.x, p.y, p.z, axis.x, axis.y, axis.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func mflkcAddSphere(sub *mflkcSubmesh, center mflkcVec3, radius float64, segs, rings int, flatBottomY float64) {
	if segs < 6 || rings < 4 || radius <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			px := center.x + radius*nx
			py := center.y + radius*ny
			pz := center.z + radius*nz
			if py < flatBottomY {
				py = flatBottomY
				nx, ny, nz = 0, -1, 0
			}
			grid[r][s] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				sub.addTri(a, c, b)
			}
			if r < rings-1 {
				sub.addTri(a, d, c)
			}
		}
	}
}

func mflkcAddTorus(sub *mflkcSubmesh, center, axis mflkcVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := mflkcUnit(axis)
	u, v := mflkcOrthoBasis(ax)

	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		theta := 2 * math.Pi * tu
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mflkcAdd(mflkcScale(u, ct), mflkcScale(v, st))
		ringCenter := mflkcAdd(center, mflkcScale(radDir, majorR))
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			phi := 2 * math.Pi * tv
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mflkcUnit(mflkcAdd(mflkcScale(radDir, cp), mflkcScale(ax, sp)))
			p := mflkcAdd(ringCenter, mflkcScale(n, minorR))
			grid[i][j] = sub.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			sub.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			sub.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mflkcAddTube(sub *mflkcSubmesh, points []mflkcVec3, radius float64, segs int, closed bool) {
	n := len(points)
	if n < 2 || segs < 4 || radius <= 0 {
		return
	}
	ringCount := n
	if closed {
		ringCount = n + 1
	}

	tangents := make([]mflkcVec3, ringCount)
	for i := 0; i < ringCount; i++ {
		idx := i % n
		var prev, next mflkcVec3
		if closed {
			prev = points[(idx-1+n)%n]
			next = points[(idx+1)%n]
		} else {
			if idx == 0 {
				prev = points[0]
				next = points[1]
			} else if idx == n-1 {
				prev = points[n-2]
				next = points[n-1]
			} else {
				prev = points[idx-1]
				next = points[idx+1]
			}
		}
		tangents[i] = mflkcUnit(mflkcSub(next, prev))
	}

	us := make([]mflkcVec3, ringCount)
	vs := make([]mflkcVec3, ringCount)
	us[0], vs[0] = mflkcOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uProj := mflkcSub(us[i-1], mflkcScale(tCur, mflkcDot(us[i-1], tCur)))
		if mflkcLen(uProj) < 1e-6 {
			us[i], vs[i] = mflkcOrthoBasis(tCur)
		} else {
			us[i] = mflkcUnit(uProj)
			vs[i] = mflkcUnit(mflkcCross(tCur, us[i]))
			if mflkcDot(mflkcCross(us[i], vs[i]), tPrev) < -0.99 {
				vs[i] = mflkcScale(vs[i], -1)
			}
		}
	}

	rings := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		p := points[i%n]
		vCoord := float64(i) / float64(ringCount-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mflkcAdd(mflkcScale(us[i], ca), mflkcScale(vs[i], sa))
			q := mflkcAdd(p, mflkcScale(rad, radius))
			rings[i][s] = sub.addVertex(q.x, q.y, q.z, rad.x, rad.y, rad.z, uCoord, vCoord)
		}
	}

	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

func mflkcComputeBounds(subs []*mflkcSubmesh) ([3]float64, [3]float64) {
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

// --- Deterministic PRNG & numeric helpers ---

type mflkcRNG struct {
	state uint64
}

func mflkcNewRNG(seed int64) *mflkcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mflkcRNG{state: s}
}

func (r *mflkcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mflkcRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func mflkcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mflkcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mflkcRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}
