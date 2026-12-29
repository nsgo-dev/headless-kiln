package meshla

import (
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

var MeshlasercannonCommand = &clikit.Command{
	Name:    "meshlasercannon",
	Summary: "Generate procedural sci-fi quad turbolaser battery, orbital anti-ship beam turret, and heavy tripod laser cannon GLBs",
	Define:  mlcnDefine,
}

const (
	mlcnStyleQuad    = "quad"
	mlcnStyleOrbital = "orbital"
	mlcnStyleTripod  = "tripod"

	mlcnDefaultStyle = mlcnStyleQuad
	mlcnDefaultYaw   = 0.0
	mlcnDefaultPitch = 12.0
	mlcnDefaultGlow  = true
	mlcnDefaultSeed  = int64(1)

	mlcnMinDim   = 0.4
	mlcnMaxWidth = 25.0
	mlcnMaxDepth = 30.0
	mlcnMaxHgt   = 20.0
	mlcnMinYaw   = -180.0
	mlcnMaxYaw   = 180.0
	mlcnMinPitch = -20.0
	mlcnMaxPitch = 75.0
)

type mlcnOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Yaw       float64
	Pitch     float64
	Glow      bool
	LensColor string
	Seed      int64
}

type mlcnReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Yaw         float64    `json:"yaw"`
	Pitch       float64    `json:"pitch"`
	Glow        bool       `json:"glow"`
	HasEmissive bool       `json:"hasEmissive"`
	LensColor   string     `json:"lensColor"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlcnResult struct {
	clikit.Result
	mlcnReport
}

func mlcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		yaw       float64
		pitch     float64
		glow      bool
		lensColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlcnDefaultStyle, "laser cannon `style`: quad, orbital, or tripod")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0.40..25; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0.40..30; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0.40..20; 0 uses style default)")
	fs.Float64Var(&yaw, "yaw", mlcnDefaultYaw, "turret azimuth `degrees` (-180..180)")
	fs.Float64Var(&pitch, "elev", mlcnDefaultPitch, "barrel elevation `degrees` (-20..75)")
	fs.BoolVar(&glow, "lit", mlcnDefaultGlow, "illuminate emissive focusing lenses, muzzle cores, and power indicators")
	fs.StringVar(&lensColor, "lens-color", "", "emissive lens `color`: red, green, or cyan (default: style preset)")
	fs.Int64Var(&seed, "seed", mlcnDefaultSeed, "deterministic PRNG `seed` for hull greeble and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lasercannon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lasercannon needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mlcnStyleQuad, mlcnStyleOrbital, mlcnStyleTripod:
		default:
			return clikit.Usagef("-style must be quad, orbital, or tripod, got %q", style)
		}

		widthSet, depthSet, heightSet := false, false, false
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

		if widthSet {
			if math.IsNaN(width) || math.IsInf(width, 0) || width < mlcnMinDim || width > mlcnMaxWidth {
				return clikit.Usagef("-width must be in [%.2f, %.2f], got %v", mlcnMinDim, mlcnMaxWidth, width)
			}
		}
		if depthSet {
			if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mlcnMinDim || depth > mlcnMaxDepth {
				return clikit.Usagef("-depth must be in [%.2f, %.2f], got %v", mlcnMinDim, mlcnMaxDepth, depth)
			}
		}
		if heightSet {
			if math.IsNaN(height) || math.IsInf(height, 0) || height < mlcnMinDim || height > mlcnMaxHgt {
				return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", mlcnMinDim, mlcnMaxHgt, height)
			}
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < mlcnMinYaw || yaw > mlcnMaxYaw {
			return clikit.Usagef("-yaw must be in [%.0f, %.0f], got %v", mlcnMinYaw, mlcnMaxYaw, yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < mlcnMinPitch || pitch > mlcnMaxPitch {
			return clikit.Usagef("-elev must be in [%.0f, %.0f], got %v", mlcnMinPitch, mlcnMaxPitch, pitch)
		}

		lensColor = strings.ToLower(strings.TrimSpace(lensColor))
		if lensColor == "" {
			lensColor = mlcnDefaultLensForStyle(style)
		}
		switch lensColor {
		case "red", "green", "cyan":
		default:
			return clikit.Usagef("-lens-color must be red, green, or cyan, got %q", lensColor)
		}

		opts := mlcnOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Yaw:       yaw,
			Pitch:     pitch,
			Glow:      glow,
			LensColor: lensColor,
			Seed:      seed,
		}

		rep, err := mlcnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlcnResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlasercannon"},
			mlcnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, yaw=%.1f, pitch=%.1f, lens=%s, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Yaw, rep.Pitch,
				rep.LensColor, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlcnDefaultLensForStyle(style string) string {
	switch style {
	case mlcnStyleOrbital:
		return "cyan"
	case mlcnStyleTripod:
		return "red"
	default:
		return "green"
	}
}

func mlcnLensRGB(name string) [3]float64 {
	switch name {
	case "red":
		return mlcnHexRGB(0xff, 0x30, 0x28)
	case "cyan":
		return mlcnHexRGB(0x28, 0xe8, 0xff)
	default: // green
		return mlcnHexRGB(0x30, 0xff, 0x68)
	}
}

type mlcnMatSet struct {
	armor    *mlcnSubmesh
	steel    *mlcnSubmesh
	titanium *mlcnSubmesh
	copper   *mlcnSubmesh
	dark     *mlcnSubmesh
	emitter  *mlcnSubmesh
}

func mlcnNewMatSet() *mlcnMatSet {
	return &mlcnMatSet{
		armor:    &mlcnSubmesh{},
		steel:    &mlcnSubmesh{},
		titanium: &mlcnSubmesh{},
		copper:   &mlcnSubmesh{},
		dark:     &mlcnSubmesh{},
		emitter:  &mlcnSubmesh{},
	}
}

func (m *mlcnMatSet) all() []*mlcnSubmesh {
	return []*mlcnSubmesh{m.armor, m.steel, m.titanium, m.copper, m.dark, m.emitter}
}

func mlcnBuild(opts mlcnOptions) (*scenemodel.Built, mlcnReport, error) {
	if opts.LensColor == "" {
		opts.LensColor = mlcnDefaultLensForStyle(opts.Style)
	}
	rng := mlcnNewRNG(opts.Seed)
	mats := mlcnNewMatSet()

	yawRad := opts.Yaw * math.Pi / 180.0
	pitchRad := opts.Pitch * math.Pi / 180.0

	switch opts.Style {
	case mlcnStyleOrbital:
		mlcnBuildOrbital(mats, yawRad, pitchRad, rng)
	case mlcnStyleTripod:
		mlcnBuildTripod(mats, yawRad, pitchRad, rng)
	default:
		mlcnBuildQuad(mats, yawRad, pitchRad, rng)
	}

	// Ground mesh at y = 0 first.
	bMin, bMax := mlcnComputeBounds(mats.all())
	if !math.IsInf(bMin[1], 1) {
		shiftY := float32(-bMin[1])
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
		bMax[1] -= bMin[1]
		bMin[1] = 0
	}

	// Apply explicit dimension overrides cleanly, preserving unit normals via inverse-transpose.
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && curW > 1e-6 {
		sx = opts.Width / curW
	}
	if opts.Height > 0 && curH > 1e-6 {
		sy = opts.Height / curH
	}
	if opts.Depth > 0 && curD > 1e-6 {
		sz = opts.Depth / curD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].X *= float32(sx)
				sub.positions[i].Y *= float32(sy)
				sub.positions[i].Z *= float32(sz)
			}
			for i := range sub.normals {
				n := mlcnNorm3([3]float64{
					float64(sub.normals[i].X) / sx,
					float64(sub.normals[i].Y) / sy,
					float64(sub.normals[i].Z) / sz,
				})
				sub.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
			}
		}
		bMin, bMax = mlcnComputeBounds(mats.all())
	}

	lensRGB := mlcnLensRGB(opts.LensColor)
	emitterBase := lensRGB
	emitterEmissive := math3d.Vec3{}
	if opts.Glow {
		const gain = 3.2
		emitterEmissive = math3d.Vec3{
			X: float32(lensRGB[0] * gain),
			Y: float32(lensRGB[1] * gain),
			Z: float32(lensRGB[2] * gain),
		}
	} else {
		emitterBase = [3]float64{lensRGB[0] * 0.28, lensRGB[1] * 0.28, lensRGB[2] * 0.28}
	}

	armorRGB := mlcnHexRGB(0x58, 0x60, 0x6b)
	if opts.Style == mlcnStyleTripod {
		// Field infantry tripod uses slightly warmer olive-slate armor plating.
		armorRGB = mlcnHexRGB(0x4f, 0x58, 0x52)
	} else if opts.Style == mlcnStyleOrbital {
		// Capital-ship orbital turret uses cooler gunship slate gray.
		armorRGB = mlcnHexRGB(0x4b, 0x54, 0x62)
	}

	type matDef struct {
		sub *mlcnSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.armor,
			mat: scenemodel.Material{
				Name:               "lasercannon_armor",
				BaseColor:          mlcnVec4(armorRGB, 1.0),
				Roughness:          0.46,
				Metallic:           0.54,
				Clearcoat:          0.16,
				ClearcoatRoughness: 0.35,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "lasercannon_steel",
				BaseColor: mlcnVec4(mlcnHexRGB(0x26, 0x2b, 0x33), 1.0),
				Roughness: 0.32,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.titanium,
			mat: scenemodel.Material{
				Name:      "lasercannon_titanium",
				BaseColor: mlcnVec4(mlcnHexRGB(0x9b, 0xa5, 0xb0), 1.0),
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.copper,
			mat: scenemodel.Material{
				Name:      "lasercannon_copper",
				BaseColor: mlcnVec4(mlcnHexRGB(0xb8, 0x68, 0x3a), 1.0),
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.dark,
			mat: scenemodel.Material{
				Name:      "lasercannon_dark",
				BaseColor: mlcnVec4(mlcnHexRGB(0x1a, 0x1d, 0x22), 1.0),
				Roughness: 0.82,
				Metallic:  0.15,
			},
		},
		{
			sub: mats.emitter,
			mat: scenemodel.Material{
				Name:      "lasercannon_emitter",
				BaseColor: mlcnVec4(emitterBase, 1.0),
				Emissive:  emitterEmissive,
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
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
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lasercannon")
	if err := root.AddChild(node); err != nil {
		return nil, mlcnReport{}, fmt.Errorf("gen mesh lasercannon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lasercannon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lasercannon",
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

	cleanMin := mlcnCleanVec3(bMin)
	cleanMax := mlcnCleanVec3(bMax)
	rep := mlcnReport{
		Style:       opts.Style,
		Width:       mlcnCleanZero(cleanMax[0] - cleanMin[0]),
		Depth:       mlcnCleanZero(cleanMax[2] - cleanMin[2]),
		Height:      mlcnCleanZero(cleanMax[1] - cleanMin[1]),
		Yaw:         opts.Yaw,
		Pitch:       opts.Pitch,
		Glow:        opts.Glow,
		HasEmissive: hasEmissive,
		LensColor:   opts.LensColor,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   cleanMin,
		BoundsMax:   cleanMax,
	}
	return built, rep, nil
}

func mlcnWriteGLB(outPath string, opts mlcnOptions) (mlcnReport, error) {
	built, rep, err := mlcnBuild(opts)
	if err != nil {
		return mlcnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlcnReport{}, fmt.Errorf("gen mesh lasercannon: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlcnReport{}, fmt.Errorf("gen mesh lasercannon: mkdir: %w", err)
	}
	if err := mlcnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlcnReport{}, fmt.Errorf("gen mesh lasercannon: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Quad-Barrel Turbolaser Defense Battery ---

func mlcnBuildQuad(mats *mlcnMatSet, yawRad, pitchRad float64, rng *mlcnRNG) {
	id := mlcnIdentity()

	// 1. Armored circular deck-mounting base.
	mlcnAddPolygonPrism(mats.armor, id, 0.0, 0.20, 1.62, 1.56, 16, math.Pi/16)
	mlcnAddPolygonPrism(mats.steel, id, 0.20, 0.14, 1.46, 1.40, 24, 0)
	mlcnAddPolygonPrism(mats.armor, id, 0.34, 0.32, 1.36, 1.24, 16, math.Pi/16)
	// Slewing bearing ring.
	mlcnAddPolygonPrism(mats.titanium, id, 0.66, 0.09, 1.18, 1.18, 24, 0)
	mlcnAddPolygonPrism(mats.dark, id, 0.75, 0.08, 1.10, 1.10, 24, 0)

	// 12 deck anchor bolts around the base flange.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		bx := math.Cos(ang) * 1.48
		bz := math.Sin(ang) * 1.48
		mlcnAddPolygonPrism(mats.titanium, mlcnTranslate(bx, 0.20, bz), 0, 0.07, 0.065, 0.055, 6, ang)
	}
	// 4 armored access hatches / cable Junctions on base skirt.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		xf := mlcnRotY(ang).mul(mlcnTranslate(0, 0.48, 1.28))
		mlcnAddBox(mats.titanium, xf, 0, 0, 0, 0.34, 0.22, 0.08)
		mlcnAddBox(mats.dark, xf, 0, 0, 0.045, 0.24, 0.12, 0.03)
	}

	// 2. Rotating turret cupola (rotates around Y by yawRad).
	turretXf := mlcnTranslate(0, 0.83, 0).mul(mlcnRotY(yawRad))

	// Lower turret ring skirt & sloped main armored cupola.
	mlcnAddPolygonPrism(mats.steel, turretXf, 0.0, 0.14, 1.16, 1.12, 12, math.Pi/12)
	mlcnAddTaperedBox(mats.armor, turretXf, 0, 0.14, -0.05, 2.04, 2.36, 1.56, 1.82, 0.92)
	// Upper turret roof deck plate.
	mlcnAddTaperedBox(mats.armor, turretXf, 0, 1.06, -0.10, 1.50, 1.72, 1.28, 1.42, 0.18)

	// Sloped front glacis armor & cheek plates.
	glacisXf := turretXf.mul(mlcnTranslate(0, 0.48, 1.04)).mul(mlcnRotX(0.32))
	mlcnAddBox(mats.armor, glacisXf, 0, 0, 0, 1.52, 0.62, 0.16)
	for _, side := range []float64{-1, 1} {
		cheekXf := turretXf.mul(mlcnTranslate(side*0.96, 0.56, 0.15)).mul(mlcnRotZ(-side * 0.22))
		mlcnAddBox(mats.armor, cheekXf, 0, 0, 0, 0.18, 0.72, 1.48)
		// Titanium side trim rail and reactive armor blocks.
		mlcnAddBox(mats.titanium, cheekXf, side*0.10, 0.12, -0.10, 0.06, 0.14, 1.16)
		for k := 0; k < 3; k++ {
			gz := -0.42 + float64(k)*0.40 + (rng.float64()-0.5)*0.03
			mlcnAddBox(mats.steel, cheekXf, side*0.10, -0.14, gz, 0.07, 0.20, 0.28)
		}
	}

	// Rear counterweight bustle with copper heat exchangers & exhaust louvers.
	mlcnAddTaperedBox(mats.armor, turretXf, 0, 0.24, -1.32, 1.62, 0.74, 1.34, 0.58, 0.72)
	mlcnAddBox(mats.dark, turretXf, 0, 0.60, -1.66, 1.10, 0.42, 0.08)
	for i := 0; i < 5; i++ {
		ly := 0.44 + float64(i)*0.08
		mlcnAddBox(mats.copper, turretXf, 0, ly, -1.70, 0.98, 0.035, 0.06)
	}

	// Top commander/gunner cupola hatch + twin comms whip antennas.
	hatchXf := turretXf.mul(mlcnTranslate(-0.22, 1.24, -0.22))
	mlcnAddPolygonPrism(mats.titanium, hatchXf, 0, 0.10, 0.40, 0.36, 12, 0)
	mlcnAddPolygonPrism(mats.armor, hatchXf, 0.10, 0.07, 0.34, 0.30, 12, 0)
	// Periscope hood on hatch.
	mlcnAddBox(mats.steel, hatchXf, 0.0, 0.21, 0.14, 0.18, 0.12, 0.16)
	mlcnAddBox(mats.emitter, hatchXf, 0.0, 0.21, 0.225, 0.12, 0.05, 0.02)

	// Twin comms antennas on rear-left roof.
	for i := 0; i < 2; i++ {
		ax := -0.52 + float64(i)*0.16
		az := -0.82 - float64(i)*0.08
		antH := 0.68 + float64(i)*0.22 + rng.float64()*0.10
		mlcnAddCylinder(mats.steel, turretXf, [3]float64{ax, 1.18, az}, [3]float64{ax, 1.18 + antH, az - 0.06}, 0.024, 0.008, 8, true, true)
		mlcnAddPolygonPrism(mats.titanium, turretXf.mul(mlcnTranslate(ax, 1.16, az)), 0, 0.07, 0.055, 0.045, 8, 0)
	}

	// Right-side targeting optic pod with glowing sensor lenses.
	opticXf := turretXf.mul(mlcnTranslate(0.86, 0.92, 0.42))
	mlcnAddBox(mats.armor, opticXf, 0, 0, 0, 0.38, 0.36, 0.54)
	mlcnAddBox(mats.titanium, opticXf, 0, 0.02, 0.28, 0.30, 0.26, 0.06)
	// Primary and secondary targeting lenses.
	mlcnAddCylinder(mats.steel, opticXf, [3]float64{-0.05, 0.02, 0.28}, [3]float64{-0.05, 0.02, 0.35}, 0.095, 0.09, 14, false, true)
	mlcnAddCylinder(mats.emitter, opticXf, [3]float64{-0.05, 0.02, 0.34}, [3]float64{-0.05, 0.02, 0.365}, 0.075, 0.065, 14, false, true)
	mlcnAddCylinder(mats.emitter, opticXf, [3]float64{0.085, 0.06, 0.30}, [3]float64{0.085, 0.06, 0.335}, 0.036, 0.032, 10, false, true)

	// 3. Elevating Quad-Barrel Mantlet & 4 Stepped Turbolaser Barrels.
	// Positive pitch elevates the +Z barrels upward (rotation around -X).
	gunXf := turretXf.mul(mlcnTranslate(0, 0.62, 0.88)).mul(mlcnRotX(-pitchRad))

	// Armored mantlet cradle and trunnion drums.
	mlcnAddBox(mats.steel, gunXf, 0, 0, 0.0, 1.24, 0.72, 0.56)
	mlcnAddBox(mats.armor, gunXf, 0, 0.06, 0.24, 1.08, 0.58, 0.16)
	mlcnAddCylinder(mats.titanium, gunXf, [3]float64{-0.76, 0, -0.04}, [3]float64{0.76, 0, -0.04}, 0.20, 0.20, 14, true, true)

	// 4 barrel offsets in 2x2 quad array.
	barrelOffsets := [][2]float64{
		{-0.36, 0.22},
		{0.36, 0.22},
		{-0.36, -0.22},
		{0.36, -0.22},
	}
	for _, bo := range barrelOffsets {
		bx, by := bo[0], bo[1]
		// Heavy breech collar.
		mlcnAddCylinder(mats.steel, gunXf, [3]float64{bx, by, 0.26}, [3]float64{bx, by, 0.78}, 0.145, 0.135, 14, true, true)
		// Recoil sleeve with titanium lock ring.
		mlcnAddCylinder(mats.titanium, gunXf, [3]float64{bx, by, 0.78}, [3]float64{bx, by, 0.92}, 0.155, 0.155, 14, true, true)
		// Main stepped barrel tube.
		mlcnAddCylinder(mats.steel, gunXf, [3]float64{bx, by, 0.92}, [3]float64{bx, by, 2.35}, 0.105, 0.088, 14, false, true)
		// 7 copper cooling fins along the mid-barrel.
		for f := 0; f < 7; f++ {
			fz := 1.02 + float64(f)*0.13
			mlcnAddCylinder(mats.copper, gunXf, [3]float64{bx, by, fz}, [3]float64{bx, by, fz + 0.055}, 0.145, 0.145, 14, true, true)
		}
		// Forward tapered barrel extension & emitter shroud.
		mlcnAddCylinder(mats.steel, gunXf, [3]float64{bx, by, 2.35}, [3]float64{bx, by, 3.12}, 0.080, 0.068, 12, false, true)
		mlcnAddCylinder(mats.titanium, gunXf, [3]float64{bx, by, 2.96}, [3]float64{bx, by, 3.24}, 0.098, 0.086, 12, true, true)
		// Glowing emissive muzzle core & side charge strips.
		mlcnAddCylinder(mats.emitter, gunXf, [3]float64{bx, by, 3.22}, [3]float64{bx, by, 3.28}, 0.060, 0.048, 12, false, true)
		mlcnAddBox(mats.emitter, gunXf, bx, by+0.095, 2.66, 0.032, 0.025, 0.36)
	}

	// Vertical titanium barrel brace clamps binding upper & lower pairs.
	for _, side := range []float64{-0.36, 0.36} {
		mlcnAddBox(mats.titanium, gunXf, side, 0, 2.08, 0.10, 0.44, 0.14)
	}
	// Horizontal crossbar clamp tying all 4 barrels.
	mlcnAddBox(mats.steel, gunXf, 0, 0, 2.08, 0.78, 0.09, 0.10)
}

// --- Style 2: Orbital Anti-Ship Twin-Emitter Thermal Beam Turret ---

func mlcnBuildOrbital(mats *mlcnMatSet, yawRad, pitchRad float64, rng *mlcnRNG) {
	id := mlcnIdentity()

	// 1. Massive octagonal armored pedestal.
	mlcnAddPolygonPrism(mats.armor, id, 0.0, 0.32, 2.28, 2.16, 8, math.Pi/8)
	mlcnAddPolygonPrism(mats.steel, id, 0.32, 0.22, 1.98, 1.92, 8, math.Pi/8)
	mlcnAddPolygonPrism(mats.armor, id, 0.54, 0.76, 1.88, 1.62, 8, math.Pi/8)

	// 8 radial buttress ribs around the octagonal pedestal.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		rXf := mlcnRotY(ang).mul(mlcnTranslate(0, 0.32, 1.82))
		mlcnAddTaperedBox(mats.armor, rXf, 0, 0, 0, 0.28, 0.56, 0.20, 0.26, 0.88)
		mlcnAddBox(mats.titanium, rXf, 0, 0.44, 0.18, 0.14, 0.72, 0.08)
	}

	// Heavy geared azimuth slewing ring.
	mlcnAddPolygonPrism(mats.steel, id, 1.30, 0.18, 1.56, 1.56, 24, 0)
	for i := 0; i < 16; i++ {
		ang := float64(i) * 2.0 * math.Pi / 16.0
		gXf := mlcnRotY(ang).mul(mlcnTranslate(0, 1.39, 1.57))
		mlcnAddBox(mats.titanium, gXf, 0, 0, 0, 0.14, 0.12, 0.08)
	}

	// 2. Main Dreadnought Turret Superstructure (rotates with yaw).
	turretXf := mlcnTranslate(0, 1.48, 0).mul(mlcnRotY(yawRad))

	// Lower chassis & twin heavy trunnion cheek towers flanking the central weapon well.
	mlcnAddPolygonPrism(mats.armor, turretXf, 0.0, 0.36, 1.66, 1.58, 8, math.Pi/8)
	mlcnAddTaperedBox(mats.armor, turretXf, 0, 0.36, -0.35, 2.74, 3.10, 2.32, 2.58, 1.10)

	// Twin forward armored trunnion cheek towers.
	for _, side := range []float64{-1, 1} {
		mlcnAddTaperedBox(mats.armor, turretXf, side*1.04, 0.36, 0.92, 0.72, 1.62, 0.56, 1.24, 1.28)
		// Titanium side armor fascia & glowing sensor slit.
		mlcnAddBox(mats.titanium, turretXf, side*1.36, 1.02, 0.84, 0.08, 0.54, 0.94)
		mlcnAddBox(mats.emitter, turretXf, side*1.41, 1.12, 1.02, 0.03, 0.10, 0.42)
		// Hull greeble blocks along flanks.
		for k := 0; k < 2; k++ {
			gz := -0.45 + float64(k)*0.65 + (rng.float64()-0.5)*0.05
			mlcnAddBox(mats.steel, turretXf, side*1.28, 0.78, gz, 0.14, 0.28, 0.38)
		}
	}

	// Elevated fire-control bridge cupola on top-rear deck.
	mlcnAddTaperedBox(mats.armor, turretXf, 0, 1.46, -0.58, 1.48, 1.38, 1.06, 0.98, 0.58)
	mlcnAddBox(mats.titanium, turretXf, 0, 1.76, 0.02, 0.88, 0.18, 0.12)
	mlcnAddBox(mats.emitter, turretXf, 0, 1.76, 0.09, 0.72, 0.08, 0.03)
	// Targeting radar/sensor spire.
	mlcnAddCylinder(mats.steel, turretXf, [3]float64{0.34, 2.04, -0.68}, [3]float64{0.34, 2.66, -0.68}, 0.06, 0.025, 10, true, true)
	mlcnAddBox(mats.titanium, turretXf, 0.34, 2.48, -0.62, 0.44, 0.16, 0.08)

	// 3. Large Rear Fusion Capacitor Drums (twin horizontal drums + copper induction rings).
	for _, side := range []float64{-1, 1} {
		cx := side * 0.72
		// Drum body.
		mlcnAddCylinder(mats.steel, turretXf, [3]float64{cx, 0.98, -1.48}, [3]float64{cx, 0.98, -2.98}, 0.48, 0.46, 18, true, true)
		// Titanium retention bands & copper induction coils.
		for k := 0; k < 4; k++ {
			kz := -1.68 - float64(k)*0.34
			mlcnAddCylinder(mats.copper, turretXf, [3]float64{cx, 0.98, kz}, [3]float64{cx, 0.98, kz - 0.10}, 0.525, 0.525, 18, true, true)
		}
		mlcnAddCylinder(mats.titanium, turretXf, [3]float64{cx, 0.98, -2.96}, [3]float64{cx, 0.98, -3.08}, 0.44, 0.34, 18, true, true)
		// Glowing plasma charge endcap core.
		mlcnAddCylinder(mats.emitter, turretXf, [3]float64{cx, 0.98, -3.06}, [3]float64{cx, 0.98, -3.12}, 0.24, 0.18, 16, false, true)
		// Heavy dark power conduit curving from capacitor drum into turret breech.
		mlcnAddTube(mats.dark, turretXf, [][3]float64{
			{cx, 0.62, -2.40},
			{cx * 1.15, 0.48, -1.90},
			{cx * 1.10, 0.56, -1.20},
			{cx * 0.80, 0.84, -0.60},
		}, 0.095, 10)
	}
	// Rear drum cradle frame.
	mlcnAddBox(mats.armor, turretXf, 0, 0.54, -2.18, 1.98, 0.24, 1.32)

	// 4. Swept-Back Lateral Radiator Wings.
	for _, side := range []float64{-1, 1} {
		wingXf := turretXf.mul(mlcnTranslate(side*1.28, 1.12, -1.18)).mul(mlcnRotY(-side * 0.36)).mul(mlcnRotZ(side * 0.18))
		// Titanium structural spars (upper and lower).
		mlcnAddBox(mats.titanium, wingXf, side*0.72, 0.32, 0, 1.44, 0.10, 0.22)
		mlcnAddBox(mats.titanium, wingXf, side*0.72, -0.32, 0, 1.44, 0.10, 0.22)
		mlcnAddBox(mats.armor, wingXf, side*1.44, 0, 0, 0.14, 0.78, 0.28)
		// Stacked copper radiator louver fins.
		for f := 0; f < 6; f++ {
			fx := side * (0.22 + float64(f)*0.20)
			mlcnAddBox(mats.copper, wingXf, fx, 0, 0, 0.055, 0.58, 0.44)
		}
	}

	// 5. Prismatic Twin-Emitter Thermal Beam Barrel (elevates with pitch).
	gunXf := turretXf.mul(mlcnTranslate(0, 1.10, 0.96)).mul(mlcnRotX(-pitchRad))

	// Breech housing & heavy trunnion axle.
	mlcnAddBox(mats.steel, gunXf, 0, 0, -0.10, 1.18, 0.96, 1.18)
	mlcnAddCylinder(mats.titanium, gunXf, [3]float64{-1.12, 0, 0}, [3]float64{1.12, 0, 0}, 0.26, 0.26, 16, true, true)

	// Twin parallel heavy beam rails (left & right).
	for _, side := range []float64{-1, 1} {
		rx := side * 0.34
		mlcnAddBox(mats.armor, gunXf, rx, 0, 1.85, 0.32, 0.62, 3.20)
		mlcnAddBox(mats.titanium, gunXf, rx, 0.34, 1.65, 0.20, 0.10, 2.75)
		mlcnAddBox(mats.titanium, gunXf, rx, -0.34, 1.65, 0.20, 0.10, 2.75)
		// Twin emitter sub-barrels embedded along the rail faces.
		mlcnAddCylinder(mats.steel, gunXf, [3]float64{rx, 0, 0.48}, [3]float64{rx, 0, 3.72}, 0.14, 0.11, 14, true, true)
		mlcnAddCylinder(mats.emitter, gunXf, [3]float64{rx, 0, 3.70}, [3]float64{rx, 0, 3.82}, 0.088, 0.068, 14, false, true)
	}

	// Central glowing thermal plasma channel + 6 copper magnetic accelerator coils.
	mlcnAddCylinder(mats.emitter, gunXf, [3]float64{0, 0, 0.45}, [3]float64{0, 0, 3.55}, 0.135, 0.115, 16, true, true)
	for c := 0; c < 6; c++ {
		cz := 0.80 + float64(c)*0.48
		mlcnAddBox(mats.copper, gunXf, 0, 0.38, cz, 0.92, 0.10, 0.14)
		mlcnAddBox(mats.copper, gunXf, 0, -0.38, cz, 0.92, 0.10, 0.14)
		mlcnAddBox(mats.copper, gunXf, -0.52, 0, cz, 0.10, 0.72, 0.14)
		mlcnAddBox(mats.copper, gunXf, 0.52, 0, cz, 0.10, 0.72, 0.14)
	}

	// Prismatic octagonal focusing muzzle ring & 4 converging focusing prongs.
	muzzleXf := gunXf.mul(mlcnTranslate(0, 0, 3.58)).mul(mlcnRotX(math.Pi / 2))
	mlcnAddPolygonPrism(mats.titanium, muzzleXf, 0, 0.34, 0.56, 0.48, 8, math.Pi/8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		pXf := gunXf.mul(mlcnTranslate(0, 0, 3.85)).mul(mlcnRotZ(ang))
		mlcnAddBox(mats.titanium, pXf, 0, 0.34, 0.24, 0.12, 0.14, 0.62)
		mlcnAddBox(mats.copper, pXf, 0, 0.24, 0.38, 0.08, 0.08, 0.28)
	}
	// Central faceted emissive focusing crystal lens.
	mlcnAddSphere(mats.emitter, gunXf, 0, 0, 3.92, 0.22, 10, 14)
}

// --- Style 3: Heavy Infantry Tripod Laser Cannon ---

func mlcnBuildTripod(mats *mlcnMatSet, yawRad, pitchRad float64, rng *mlcnRNG) {
	id := mlcnIdentity()

	// 1. Tripod Central Hub & 3 Braced Spiked Legs.
	const hubY = 0.96
	mlcnAddPolygonPrism(mats.steel, id, hubY-0.12, 0.22, 0.16, 0.14, 12, 0)
	mlcnAddPolygonPrism(mats.titanium, id, hubY+0.10, 0.08, 0.13, 0.13, 12, 0)
	// Lower stabilizer spider collar.
	const spiderY = 0.44
	mlcnAddPolygonPrism(mats.steel, id, spiderY-0.04, 0.08, 0.09, 0.09, 10, 0)
	mlcnAddCylinder(mats.steel, id, [3]float64{0, spiderY, 0}, [3]float64{0, hubY - 0.10, 0}, 0.042, 0.042, 10, true, true)

	// 3 splayed legs: 1 forward (+Z), 2 rear-lateral (-Z, +/-X).
	legAngles := []float64{0.0, 2.0 * math.Pi / 3.0, 4.0 * math.Pi / 3.0}
	const footR = 0.86
	for _, ang := range legAngles {
		sx, sz := math.Sin(ang), math.Cos(ang)
		topPt := [3]float64{sx * 0.13, hubY - 0.04, sz * 0.13}
		midPt := [3]float64{sx * 0.48, 0.50, sz * 0.48}
		botPt := [3]float64{sx * footR, 0.05, sz * footR}

		// Upper telescoping leg sleeve + lower leg strut.
		mlcnAddCylinder(mats.steel, id, topPt, midPt, 0.046, 0.042, 10, true, true)
		mlcnAddCylinder(mats.titanium, id, midPt, botPt, 0.032, 0.028, 10, true, true)
		// Diagonal cross-brace from spider collar to mid-leg.
		mlcnAddCylinder(mats.steel, id, [3]float64{sx * 0.08, spiderY, sz * 0.08}, midPt, 0.022, 0.022, 8, true, true)
		// Foot anchor pad + ground spike + rubber shock collar.
		footXf := mlcnTranslate(botPt[0], 0, botPt[2]).mul(mlcnRotY(ang))
		mlcnAddPolygonPrism(mats.dark, footXf, 0.0, 0.055, 0.11, 0.09, 8, 0)
		mlcnAddBox(mats.steel, footXf, 0, 0.055, 0.07, 0.08, 0.06, 0.12)
		mlcnAddCylinder(mats.titanium, footXf, [3]float64{0, 0.08, 0.12}, [3]float64{0, 0.0, 0.15}, 0.024, 0.005, 8, true, true)
	}

	// 2. Traversing Pintle Yoke (rotates with yaw).
	turretXf := mlcnTranslate(0, hubY+0.18, 0).mul(mlcnRotY(yawRad))
	mlcnAddBox(mats.steel, turretXf, 0, 0.04, 0, 0.34, 0.08, 0.18)
	for _, side := range []float64{-1, 1} {
		mlcnAddBox(mats.steel, turretXf, side*0.15, 0.18, 0, 0.06, 0.24, 0.14)
	}
	// Elevation handwheel on right pintle arm.
	mlcnAddCylinder(mats.titanium, turretXf, [3]float64{0.18, 0.24, 0}, [3]float64{0.25, 0.24, 0}, 0.03, 0.03, 10, true, true)
	mlcnAddCylinder(mats.dark, turretXf, [3]float64{0.25, 0.24, 0}, [3]float64{0.28, 0.24, 0}, 0.085, 0.085, 14, true, true)

	// 3. Cannon Receiver, Gun Shield, Cooling Shroud Barrel & Sights (elevates with pitch).
	gunXf := turretXf.mul(mlcnTranslate(0, 0.26, 0)).mul(mlcnRotX(-pitchRad))

	// Heavy armored receiver body.
	mlcnAddBox(mats.armor, gunXf, 0, 0.02, -0.10, 0.24, 0.26, 0.86)
	mlcnAddBox(mats.steel, gunXf, 0, -0.06, -0.04, 0.28, 0.14, 0.62)
	// Side power-feed socket (left side of receiver).
	mlcnAddCylinder(mats.copper, gunXf, [3]float64{-0.12, -0.04, -0.22}, [3]float64{-0.22, -0.04, -0.22}, 0.055, 0.048, 10, true, true)

	// Rear twin spade-grip gunner handles + trigger crossbar + ready LED.
	mlcnAddBox(mats.steel, gunXf, 0, 0.0, -0.58, 0.30, 0.07, 0.10)
	for _, side := range []float64{-1, 1} {
		mlcnAddCylinder(mats.dark, gunXf, [3]float64{side * 0.13, -0.10, -0.60}, [3]float64{side * 0.13, 0.12, -0.60}, 0.024, 0.024, 10, true, true)
		mlcnAddBox(mats.titanium, gunXf, side*0.13, 0.12, -0.56, 0.04, 0.035, 0.09)
	}
	mlcnAddBox(mats.emitter, gunXf, 0, 0.11, -0.54, 0.05, 0.03, 0.02)

	// Top optical/holo sight rail & hooded scope.
	mlcnAddBox(mats.steel, gunXf, 0, 0.18, -0.12, 0.08, 0.05, 0.56)
	mlcnAddCylinder(mats.titanium, gunXf, [3]float64{0, 0.26, -0.34}, [3]float64{0, 0.26, 0.14}, 0.045, 0.052, 12, true, true)
	mlcnAddCylinder(mats.emitter, gunXf, [3]float64{0, 0.26, 0.13}, [3]float64{0, 0.26, 0.16}, 0.038, 0.036, 12, false, true)

	// Angled V-bent armored gun shield plate (left & right wings with sight gap).
	for _, side := range []float64{-1, 1} {
		sXf := gunXf.mul(mlcnTranslate(side*0.24, 0.04, 0.36)).mul(mlcnRotY(-side * 0.28)).mul(mlcnRotX(0.12))
		mlcnAddBox(mats.armor, sXf, 0, 0, 0, 0.44, 0.58, 0.045)
		mlcnAddBox(mats.titanium, sXf, 0, 0.27, 0.025, 0.42, 0.05, 0.03)
		mlcnAddBox(mats.titanium, sXf, 0, -0.27, 0.025, 0.42, 0.05, 0.03)
	}
	// Lower center shield apron bridging below the barrel.
	mlcnAddBox(mats.armor, gunXf.mul(mlcnTranslate(0, -0.16, 0.38)).mul(mlcnRotX(0.12)), 0, 0, 0, 0.32, 0.24, 0.045)

	// Cooling shroud barrel with 9 copper fins & 4 longitudinal titanium cooling rods.
	mlcnAddCylinder(mats.steel, gunXf, [3]float64{0, 0.02, 0.32}, [3]float64{0, 0.02, 1.54}, 0.068, 0.054, 14, true, true)
	for f := 0; f < 9; f++ {
		fz := 0.46 + float64(f)*0.095
		mlcnAddCylinder(mats.copper, gunXf, [3]float64{0, 0.02, fz}, [3]float64{0, 0.02, fz + 0.038}, 0.108, 0.108, 14, true, true)
	}
	// 4 longitudinal titanium stabilizer rods surrounding the cooling fins.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := math.Cos(ang) * 0.118
		ry := 0.02 + math.Sin(ang)*0.118
		mlcnAddCylinder(mats.titanium, gunXf, [3]float64{rx, ry, 0.40}, [3]float64{rx, ry, 1.44}, 0.014, 0.014, 8, true, true)
	}
	// Flared emitter muzzle cone + glowing emitter lens core.
	mlcnAddCylinder(mats.titanium, gunXf, [3]float64{0, 0.02, 1.44}, [3]float64{0, 0.02, 1.68}, 0.072, 0.096, 14, true, true)
	mlcnAddCylinder(mats.emitter, gunXf, [3]float64{0, 0.02, 1.66}, [3]float64{0, 0.02, 1.72}, 0.068, 0.052, 14, false, true)

	// 4. Ground-Mounted Umbilical Power Generator Box & Curved Power Cable.
	genX := -0.72 + (rng.float64()-0.5)*0.10
	genZ := -0.58 + (rng.float64()-0.5)*0.10
	genYaw := 0.24 + (rng.float64()-0.5)*0.20
	genXf := mlcnTranslate(genX, 0, genZ).mul(mlcnRotY(genYaw))

	// Generator box chassis, ribbed armor, titanium carry handles, copper radiator grille & LED.
	mlcnAddBox(mats.dark, genXf, 0, 0.03, 0, 0.48, 0.06, 0.62)
	mlcnAddBox(mats.armor, genXf, 0, 0.24, 0, 0.44, 0.36, 0.56)
	mlcnAddBox(mats.titanium, genXf, 0, 0.44, 0, 0.36, 0.05, 0.46)
	// Copper cooling radiator fins on generator flank.
	for i := 0; i < 4; i++ {
		gz := -0.16 + float64(i)*0.11
		mlcnAddBox(mats.copper, genXf, 0.23, 0.24, gz, 0.04, 0.24, 0.04)
	}
	// Titanium carry handles front & back.
	for _, gz := range []float64{-0.26, 0.26} {
		mlcnAddCylinder(mats.titanium, genXf, [3]float64{-0.14, 0.47, gz}, [3]float64{0.14, 0.47, gz}, 0.014, 0.014, 8, true, true)
	}
	// Power status LED on top panel.
	mlcnAddBox(mats.emitter, genXf, 0.08, 0.47, 0.14, 0.08, 0.02, 0.04)

	// Umbilical power cable from generator outlet to cannon receiver port (in world space).
	genOutWorld := genXf.applyPoint([3]float64{0.14, 0.36, 0.24})
	gunPortWorld := gunXf.applyPoint([3]float64{-0.20, -0.04, -0.22})
	mid1 := [3]float64{
		genOutWorld[0]*0.65 + gunPortWorld[0]*0.35,
		0.14,
		genOutWorld[2]*0.65 + gunPortWorld[2]*0.35,
	}
	mid2 := [3]float64{
		genOutWorld[0]*0.25 + gunPortWorld[0]*0.75 - 0.10,
		(0.14 + gunPortWorld[1]) * 0.48,
		genOutWorld[2]*0.25 + gunPortWorld[2]*0.75,
	}
	mlcnAddTube(mats.dark, id, [][3]float64{genOutWorld, mid1, mid2, gunPortWorld}, 0.032, 10)
}

// --- Submesh & Geometry Primitives ---

type mlcnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mlcnSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	n := mlcnNorm3([3]float64{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mlcnSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || c == a {
		return
	}
	s.indices = append(s.indices, a, b, c)
}

func mlcnAddTriFlat(sub *mlcnSubmesh, xf mlcnXform, a, b, c [3]float64, ua, ub, uc [2]float64) {
	wa, wb, wc := xf.applyPoint(a), xf.applyPoint(b), xf.applyPoint(c)
	cross := mlcnCross3(mlcnSub3(wb, wa), mlcnSub3(wc, wa))
	if mlcnLen3(cross) < 1e-11 {
		return
	}
	n := mlcnNorm3(cross)
	ia := sub.addVertex(wa[0], wa[1], wa[2], n[0], n[1], n[2], ua[0], ua[1])
	ib := sub.addVertex(wb[0], wb[1], wb[2], n[0], n[1], n[2], ub[0], ub[1])
	ic := sub.addVertex(wc[0], wc[1], wc[2], n[0], n[1], n[2], uc[0], uc[1])
	sub.addTri(ia, ib, ic)
}

func mlcnAddQuadFlat(sub *mlcnSubmesh, xf mlcnXform, p0, p1, p2, p3 [3]float64) {
	w0, w1, w2, w3 := xf.applyPoint(p0), xf.applyPoint(p1), xf.applyPoint(p2), xf.applyPoint(p3)
	cross := mlcnCross3(mlcnSub3(w1, w0), mlcnSub3(w2, w0))
	if mlcnLen3(cross) < 1e-11 {
		cross = mlcnCross3(mlcnSub3(w2, w0), mlcnSub3(w3, w0))
		if mlcnLen3(cross) < 1e-11 {
			return
		}
	}
	n := mlcnNorm3(cross)
	i0 := sub.addVertex(w0[0], w0[1], w0[2], n[0], n[1], n[2], 0, 0)
	i1 := sub.addVertex(w1[0], w1[1], w1[2], n[0], n[1], n[2], 1, 0)
	i2 := sub.addVertex(w2[0], w2[1], w2[2], n[0], n[1], n[2], 1, 1)
	i3 := sub.addVertex(w3[0], w3[1], w3[2], n[0], n[1], n[2], 0, 1)
	if !mlcnDegenerateTri(w0, w1, w2) {
		sub.addTri(i0, i1, i2)
	}
	if !mlcnDegenerateTri(w0, w2, w3) {
		sub.addTri(i0, i2, i3)
	}
}

func mlcnAddBox(sub *mlcnSubmesh, xf mlcnXform, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	mlcnAddQuadFlat(sub, xf, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	mlcnAddQuadFlat(sub, xf, [3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X right
	mlcnAddQuadFlat(sub, xf, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	mlcnAddQuadFlat(sub, xf, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Y top
	mlcnAddQuadFlat(sub, xf, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	mlcnAddQuadFlat(sub, xf, [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
}

func mlcnAddTaperedBox(sub *mlcnSubmesh, xf mlcnXform, cx, yBot, cz, botW, botD, topW, topD, h float64) {
	y0, y1 := yBot, yBot+h
	bx0, bx1 := cx-botW*0.5, cx+botW*0.5
	bz0, bz1 := cz-botD*0.5, cz+botD*0.5
	tx0, tx1 := cx-topW*0.5, cx+topW*0.5
	tz0, tz1 := cz-topD*0.5, cz+topD*0.5

	// +Z front
	mlcnAddQuadFlat(sub, xf, [3]float64{bx0, y0, bz1}, [3]float64{bx1, y0, bz1}, [3]float64{tx1, y1, tz1}, [3]float64{tx0, y1, tz1})
	// -Z back
	mlcnAddQuadFlat(sub, xf, [3]float64{bx1, y0, bz0}, [3]float64{bx0, y0, bz0}, [3]float64{tx0, y1, tz0}, [3]float64{tx1, y1, tz0})
	// +X right
	mlcnAddQuadFlat(sub, xf, [3]float64{bx1, y0, bz1}, [3]float64{bx1, y0, bz0}, [3]float64{tx1, y1, tz0}, [3]float64{tx1, y1, tz1})
	// -X left
	mlcnAddQuadFlat(sub, xf, [3]float64{bx0, y0, bz0}, [3]float64{bx0, y0, bz1}, [3]float64{tx0, y1, tz1}, [3]float64{tx0, y1, tz0})
	// +Y top
	mlcnAddQuadFlat(sub, xf, [3]float64{tx0, y1, tz1}, [3]float64{tx1, y1, tz1}, [3]float64{tx1, y1, tz0}, [3]float64{tx0, y1, tz0})
	// -Y bottom
	mlcnAddQuadFlat(sub, xf, [3]float64{bx0, y0, bz0}, [3]float64{bx1, y0, bz0}, [3]float64{bx1, y0, bz1}, [3]float64{bx0, y0, bz1})
}

func mlcnAddPolygonPrism(sub *mlcnSubmesh, xf mlcnXform, yBot, h, rBot, rTop float64, sides int, angleOffset float64) {
	if sides < 3 || h <= 1e-7 {
		return
	}
	y0, y1 := yBot, yBot+h
	botRing := make([][3]float64, sides)
	topRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := angleOffset + float64(i)*2.0*math.Pi/float64(sides)
		c, s := math.Cos(ang), math.Sin(ang)
		botRing[i] = [3]float64{c * rBot, y0, s * rBot}
		topRing[i] = [3]float64{c * rTop, y1, s * rTop}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		// Outward winding around +Y axis: (bot[in], bot[i], top[i], top[in])
		mlcnAddQuadFlat(sub, xf, botRing[in], botRing[i], topRing[i], topRing[in])
	}
	// Top and bottom caps.
	cBot := [3]float64{0, y0, 0}
	cTop := [3]float64{0, y1, 0}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		mlcnAddTriFlat(sub, xf, cTop, topRing[in], topRing[i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		mlcnAddTriFlat(sub, xf, cBot, botRing[i], botRing[in], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	}
}

func mlcnAddCylinder(sub *mlcnSubmesh, xf mlcnXform, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	axis := mlcnSub3(p1, p0)
	length := mlcnLen3(axis)
	if length < 1e-7 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlcnNorm3(mlcnCross3(ref, dir))
	vAxis := mlcnCross3(dir, uAxis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		c, s := math.Cos(ang), math.Sin(ang)
		radial := [3]float64{
			uAxis[0]*c + vAxis[0]*s,
			uAxis[1]*c + vAxis[1]*s,
			uAxis[2]*c + vAxis[2]*s,
		}
		norms[i] = mlcnNorm3([3]float64{
			radial[0] + dir[0]*slope,
			radial[1] + dir[1]*slope,
			radial[2] + dir[2]*slope,
		})
		ring0[i] = [3]float64{p0[0] + radial[0]*r0, p0[1] + radial[1]*r0, p0[2] + radial[2]*r0}
		ring1[i] = [3]float64{p1[0] + radial[0]*r1, p1[1] + radial[1]*r1, p1[2] + radial[2]*r1}
	}

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ii := i % segs
		u := float64(i) / float64(segs)
		w0 := xf.applyPoint(ring0[ii])
		w1 := xf.applyPoint(ring1[ii])
		wn := xf.applyDir(norms[ii])
		sub.addVertex(w0[0], w0[1], w0[2], wn[0], wn[1], wn[2], u, 0)
		sub.addVertex(w1[0], w1[1], w1[2], wn[0], wn[1], wn[2], u, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := baseIdx + uint32((i+1)*2)
		d := c + 1
		sub.addTri(a, c, d)
		sub.addTri(a, d, b)
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			mlcnAddTriFlat(sub, xf, p0, ring0[in], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			mlcnAddTriFlat(sub, xf, p1, ring1[i], ring1[in], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
}

func mlcnAddTube(sub *mlcnSubmesh, xf mlcnXform, pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mlcnAddCylinder(sub, xf, pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			mlcnAddSphere(sub, xf, pts[i][0], pts[i][1], pts[i][2], radius*1.02, 6, segs)
		}
	}
}

func mlcnAddSphere(sub *mlcnSubmesh, xf mlcnXform, cx, cy, cz, r float64, latSegs, lonSegs int) {
	if latSegs < 3 || lonSegs < 4 || r <= 1e-6 {
		return
	}
	baseIdx := uint32(len(sub.positions))
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := xf.applyPoint([3]float64{cx + nx*r, cy + ny*r, cz + nz*r})
			wn := xf.applyDir([3]float64{nx, ny, nz})
			sub.addVertex(p[0], p[1], p[2], wn[0], wn[1], wn[2], u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := baseIdx + uint32(lat)*stride + uint32(lon)
			b := a + stride
			c := b + 1
			d := a + 1
			if lat > 0 {
				sub.addTri(a, d, b)
			}
			if lat < latSegs-1 {
				sub.addTri(d, c, b)
			}
		}
	}
}

// --- Rigid Transform & Math Helpers ---

type mlcnXform struct {
	rot [3][3]float64
	pos [3]float64
}

func mlcnIdentity() mlcnXform {
	return mlcnXform{
		rot: [3][3]float64{
			{1, 0, 0},
			{0, 1, 0},
			{0, 0, 1},
		},
	}
}

func mlcnTranslate(x, y, z float64) mlcnXform {
	xf := mlcnIdentity()
	xf.pos = [3]float64{x, y, z}
	return xf
}

func mlcnRotX(rad float64) mlcnXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlcnXform{
		rot: [3][3]float64{
			{1, 0, 0},
			{0, c, -s},
			{0, s, c},
		},
	}
}

func mlcnRotY(rad float64) mlcnXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlcnXform{
		rot: [3][3]float64{
			{c, 0, s},
			{0, 1, 0},
			{-s, 0, c},
		},
	}
}

func mlcnRotZ(rad float64) mlcnXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mlcnXform{
		rot: [3][3]float64{
			{c, -s, 0},
			{s, c, 0},
			{0, 0, 1},
		},
	}
}

func (a mlcnXform) mul(b mlcnXform) mlcnXform {
	var out mlcnXform
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			out.rot[r][c] = a.rot[r][0]*b.rot[0][c] + a.rot[r][1]*b.rot[1][c] + a.rot[r][2]*b.rot[2][c]
		}
		out.pos[r] = a.rot[r][0]*b.pos[0] + a.rot[r][1]*b.pos[1] + a.rot[r][2]*b.pos[2] + a.pos[r]
	}
	return out
}

func (t mlcnXform) applyDir(v [3]float64) [3]float64 {
	return [3]float64{
		t.rot[0][0]*v[0] + t.rot[0][1]*v[1] + t.rot[0][2]*v[2],
		t.rot[1][0]*v[0] + t.rot[1][1]*v[1] + t.rot[1][2]*v[2],
		t.rot[2][0]*v[0] + t.rot[2][1]*v[1] + t.rot[2][2]*v[2],
	}
}

func (t mlcnXform) applyPoint(p [3]float64) [3]float64 {
	v := t.applyDir(p)
	return [3]float64{v[0] + t.pos[0], v[1] + t.pos[1], v[2] + t.pos[2]}
}

func mlcnComputeBounds(subs []*mlcnSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sub := range subs {
		for _, v := range sub.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mlcnHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mlcnSRGBToLinear(float64(r) / 255.0),
		mlcnSRGBToLinear(float64(g) / 255.0),
		mlcnSRGBToLinear(float64(b) / 255.0),
	}
}

func mlcnSRGBToLinear(c float64) float64 {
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

func mlcnVec4(rgb [3]float64, a float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: float32(a)}
}

func mlcnSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlcnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlcnLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mlcnNorm3(v [3]float64) [3]float64 {
	l := mlcnLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mlcnDegenerateTri(a, b, c [3]float64) bool {
	return mlcnLen3(mlcnCross3(mlcnSub3(b, a), mlcnSub3(c, a))) < 1e-11
}

func mlcnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mlcnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlcnCleanZero(v[0]), mlcnCleanZero(v[1]), mlcnCleanZero(v[2])}
}

type mlcnRNG struct {
	state uint64
}

func mlcnNewRNG(seed int64) *mlcnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mlcnRNG{state: s}
}

func (r *mlcnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlcnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mlcnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlasercannon-*.tmp")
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
