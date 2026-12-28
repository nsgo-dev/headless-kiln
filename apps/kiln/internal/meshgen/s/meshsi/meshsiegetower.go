package meshsi

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msgtDefaultStyle      = "belfry"
	msgtDefaultWidth      = 4.8
	msgtDefaultDepth      = 5.4
	msgtDefaultHeight     = 11.5
	msgtDefaultFloors     = 3
	msgtDefaultDrawbridge = 32.0
	msgtDefaultWheels     = 2
	msgtDefaultRawhide    = true
	msgtDefaultBanners    = true
	msgtDefaultSeed       = int64(1)
)

var MeshsiegetowerCommand = &clikit.Command{
	Name:    "meshsiegetower",
	Summary: "Generate procedural medieval siege tower GLBs (belfry, ironclad, helepolis)",
	Define:  msgtDefine,
}

type msgtOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Floors     int
	Drawbridge float64
	Wheels     int
	Rawhide    bool
	Banners    bool
	Seed       int64
}

type msgtReport struct {
	Output     string     `json:"output"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Floors     int        `json:"floors"`
	Drawbridge float64    `json:"drawbridge"`
	Wheels     int        `json:"wheels"`
	Rawhide    bool       `json:"rawhide"`
	Banners    bool       `json:"banners"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type msgtResult struct {
	clikit.Result
	msgtReport
}

func msgtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		floors     int
		drawbridge float64
		wheels     int
		rawhide    bool
		banners    bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msgtDefaultStyle, "siege tower `style`: belfry, ironclad, or helepolis")
	fs.Float64Var(&width, "width", msgtDefaultWidth, "base chassis `width` in meters [2.4, 14.0]")
	fs.Float64Var(&depth, "depth", msgtDefaultDepth, "base chassis `depth` in meters [2.8, 16.0]")
	fs.Float64Var(&height, "height", msgtDefaultHeight, "overall tower `height` in meters [5.0, 28.0]")
	fs.IntVar(&floors, "floors", msgtDefaultFloors, "number of interior assault `floors` [2, 6]")
	fs.Float64Var(&drawbridge, "drawbridge", msgtDefaultDrawbridge, "front drawbridge drop `degrees` [0, 95] (0=raised, 90=horizontal)")
	fs.IntVar(&wheels, "wheels", msgtDefaultWheels, "wheels per `side`: 2 or 3 (4 or 6 wheels total)")
	fs.BoolVar(&rawhide, "rawhide", msgtDefaultRawhide, "include wet rawhide fire-shield or defensive side plating")
	fs.BoolVar(&banners, "banners", msgtDefaultBanners, "include flanking war banners on the parapet")
	fs.Int64Var(&seed, "seed", msgtDefaultSeed, "deterministic PRNG `seed` for plank, rivet, and banner variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh siegetower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh siegetower needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "belfry", "ironclad", "helepolis":
		default:
			return clikit.Usagef("-style must be belfry, ironclad, or helepolis, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 2.4 || width > 14.0 {
			return clikit.Usagef("-width must be finite and in [2.4, 14.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 2.8 || depth > 16.0 {
			return clikit.Usagef("-depth must be finite and in [2.8, 16.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 5.0 || height > 28.0 {
			return clikit.Usagef("-height must be finite and in [5.0, 28.0], got %v", height)
		}
		if floors < 2 || floors > 6 {
			return clikit.Usagef("-floors must be in [2, 6], got %d", floors)
		}
		if math.IsNaN(drawbridge) || math.IsInf(drawbridge, 0) || drawbridge < 0 || drawbridge > 95 {
			return clikit.Usagef("-drawbridge must be finite and in [0, 95], got %v", drawbridge)
		}
		if wheels != 2 && wheels != 3 {
			return clikit.Usagef("-wheels must be 2 or 3, got %d", wheels)
		}

		opts := msgtOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Floors:     floors,
			Drawbridge: drawbridge,
			Wheels:     wheels,
			Rawhide:    rawhide,
			Banners:    banners,
			Seed:       seed,
		}

		built, rep, err := msgtBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh siegetower: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh siegetower: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh siegetower: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := msgtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsiegetower"},
			msgtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, floors=%d, wheels=%d, drawbridge=%.0fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Floors, rep.Wheels*2, rep.Drawbridge,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msgtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msgtMaterials struct {
	oak     *msgtSubmesh
	plank   *msgtSubmesh
	iron    *msgtSubmesh
	armor   *msgtSubmesh
	rawhide *msgtSubmesh
	rope    *msgtSubmesh
	banner  *msgtSubmesh
	stone   *msgtSubmesh
}

func msgtNewMaterials() *msgtMaterials {
	return &msgtMaterials{
		oak:     &msgtSubmesh{},
		plank:   &msgtSubmesh{},
		iron:    &msgtSubmesh{},
		armor:   &msgtSubmesh{},
		rawhide: &msgtSubmesh{},
		rope:    &msgtSubmesh{},
		banner:  &msgtSubmesh{},
		stone:   &msgtSubmesh{},
	}
}

func (m *msgtMaterials) all() []*msgtSubmesh {
	return []*msgtSubmesh{
		m.oak,
		m.plank,
		m.iron,
		m.armor,
		m.rawhide,
		m.rope,
		m.banner,
		m.stone,
	}
}

type msgtLayout struct {
	opts        msgtOptions
	wheelRadius float64
	wheelWidth  float64
	axleY       float64
	chassisY0   float64
	chassisY1   float64
	towerY0     float64
	towerY1     float64
	parapetH    float64
	baseHalfW   float64
	baseHalfD   float64
	topHalfW    float64
	topHalfD    float64
	postSize    float64
}

func msgtComputeLayout(opts msgtOptions) msgtLayout {
	wheelR := msgtClamp(opts.Width*0.18, 0.55, 1.35)
	if opts.Style == "helepolis" {
		wheelR = msgtClamp(opts.Width*0.15, 0.50, 1.15)
	}
	wheelW := msgtClamp(wheelR*0.36, 0.22, 0.48)
	axleY := wheelR
	chassisBeamH := msgtClamp(opts.Width*0.085, 0.26, 0.65)
	chassisY0 := axleY + wheelR*0.15
	chassisY1 := chassisY0 + chassisBeamH
	parapetH := msgtClamp(opts.Height*0.11, 0.95, 1.65)
	if opts.Style == "helepolis" {
		parapetH = msgtClamp(opts.Height*0.085, 0.80, 1.35)
	}
	towerY0 := chassisY1
	towerY1 := opts.Height - parapetH
	if towerY1 < towerY0+2.4 {
		towerY1 = towerY0 + 2.4
	}

	taperW := 0.78
	taperD := 0.78
	switch opts.Style {
	case "ironclad":
		taperW = 0.82
		taperD = 0.80
	case "helepolis":
		taperW = 0.62
		taperD = 0.62
	}

	baseHalfW := opts.Width * 0.45
	baseHalfD := opts.Depth * 0.45
	postSize := msgtClamp(opts.Width*0.055, 0.18, 0.42)

	return msgtLayout{
		opts:        opts,
		wheelRadius: wheelR,
		wheelWidth:  wheelW,
		axleY:       axleY,
		chassisY0:   chassisY0,
		chassisY1:   chassisY1,
		towerY0:     towerY0,
		towerY1:     towerY1,
		parapetH:    parapetH,
		baseHalfW:   baseHalfW,
		baseHalfD:   baseHalfD,
		topHalfW:    baseHalfW * taperW,
		topHalfD:    baseHalfD * taperD,
		postSize:    postSize,
	}
}

func (l msgtLayout) halfExtentsAt(y float64) (hw, hd float64) {
	t := 0.0
	if l.towerY1 > l.towerY0 {
		t = msgtClamp((y-l.towerY0)/(l.towerY1-l.towerY0), 0, 1)
	}
	hw = l.baseHalfW + (l.topHalfW-l.baseHalfW)*t
	hd = l.baseHalfD + (l.topHalfD-l.baseHalfD)*t
	return hw, hd
}

func (l msgtLayout) floorY(idx int) float64 {
	if idx <= 0 {
		return l.towerY0
	}
	if idx >= l.opts.Floors {
		return l.towerY1
	}
	return l.towerY0 + (l.towerY1-l.towerY0)*float64(idx)/float64(l.opts.Floors)
}

func msgtBuild(opts msgtOptions) (*scenemodel.Built, msgtReport, error) {
	mats := msgtNewMaterials()
	rng := rand.New(rand.NewSource(opts.Seed))
	lay := msgtComputeLayout(opts)

	// Shared foundational undercarriage, wheels, chassis, internal decks & ladders.
	msgtBuildChassisAndWheels(mats, lay, rng)
	msgtBuildTimberFrame(mats, lay, rng)
	msgtBuildInternalFloorsAndLadders(mats, lay, rng)

	switch opts.Style {
	case "belfry":
		msgtBuildBelfryDetails(mats, lay, rng)
	case "ironclad":
		msgtBuildIroncladDetails(mats, lay, rng)
	case "helepolis":
		msgtBuildHelepolisDetails(mats, lay, rng)
	default:
		return nil, msgtReport{}, fmt.Errorf("gen mesh siegetower: unsupported style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := float32(math.Inf(1))
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			if p.Y < minY {
				minY = p.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	defs := msgtMaterialDefs(opts.Style, mats)
	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 || len(d.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   authorwinding.FaceOutward(d.sub.positions, d.sub.normals, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("siege_tower")
	if err := root.AddChild(node); err != nil {
		return nil, msgtReport{}, fmt.Errorf("gen mesh siegetower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"siege_tower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "siege_tower",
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

	rep := msgtReport{
		Style:      opts.Style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		Floors:     opts.Floors,
		Drawbridge: opts.Drawbridge,
		Wheels:     opts.Wheels,
		Rawhide:    opts.Rawhide,
		Banners:    opts.Banners,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

type msgtMatDef struct {
	sub *msgtSubmesh
	mat scenemodel.Material
}

func msgtMaterialDefs(style string, m *msgtMaterials) []msgtMatDef {
	oakCol := math3d.Vec4{X: 0.34, Y: 0.23, Z: 0.14, W: 1.0}
	plankCol := math3d.Vec4{X: 0.45, Y: 0.32, Z: 0.20, W: 1.0}
	armorName := "siegetower_armor"
	armorCol := math3d.Vec4{X: 0.25, Y: 0.23, Z: 0.24, W: 1.0}
	armorRough := float32(0.52)
	armorMetal := float32(0.80)
	bannerCol := math3d.Vec4{X: 0.58, Y: 0.12, Z: 0.11, W: 1.0}

	switch style {
	case "ironclad":
		oakCol = math3d.Vec4{X: 0.22, Y: 0.16, Z: 0.12, W: 1.0}
		plankCol = math3d.Vec4{X: 0.30, Y: 0.22, Z: 0.16, W: 1.0}
		armorName = "siegetower_forged_armor"
		armorCol = math3d.Vec4{X: 0.22, Y: 0.21, Z: 0.23, W: 1.0}
		armorRough = 0.48
		armorMetal = 0.84
		bannerCol = math3d.Vec4{X: 0.48, Y: 0.08, Z: 0.09, W: 1.0}
	case "helepolis":
		oakCol = math3d.Vec4{X: 0.42, Y: 0.29, Z: 0.17, W: 1.0}
		plankCol = math3d.Vec4{X: 0.52, Y: 0.38, Z: 0.24, W: 1.0}
		armorName = "siegetower_bronze"
		armorCol = math3d.Vec4{X: 0.64, Y: 0.46, Z: 0.22, W: 1.0}
		armorRough = 0.36
		armorMetal = 0.85
		bannerCol = math3d.Vec4{X: 0.62, Y: 0.15, Z: 0.14, W: 1.0}
	}

	return []msgtMatDef{
		{
			sub: m.oak,
			mat: scenemodel.Material{
				Name:      "siegetower_oak",
				BaseColor: oakCol,
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: m.plank,
			mat: scenemodel.Material{
				Name:      "siegetower_plank",
				BaseColor: plankCol,
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
		{
			sub: m.iron,
			mat: scenemodel.Material{
				Name:      "siegetower_iron",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.86,
			},
		},
		{
			sub: m.armor,
			mat: scenemodel.Material{
				Name:      armorName,
				BaseColor: armorCol,
				Roughness: armorRough,
				Metallic:  armorMetal,
			},
		},
		{
			sub: m.rawhide,
			mat: scenemodel.Material{
				Name:      "siegetower_rawhide",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.35, Z: 0.24, W: 1.0},
				Roughness: 0.74,
				Metallic:  0.04,
			},
		},
		{
			sub: m.rope,
			mat: scenemodel.Material{
				Name:      "siegetower_rope",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.53, Z: 0.36, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.00,
			},
		},
		{
			sub: m.banner,
			mat: scenemodel.Material{
				Name:      "siegetower_banner",
				BaseColor: bannerCol,
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: m.stone,
			mat: scenemodel.Material{
				Name:      "siegetower_stone",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.45, Z: 0.43, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
	}
}

// --- Structural Builders ---

func msgtBuildChassisAndWheels(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	w := lay.opts.Width
	d := lay.opts.Depth
	beamH := lay.chassisY1 - lay.chassisY0
	beamW := msgtClamp(w*0.08, 0.24, 0.56)
	midY := 0.5 * (lay.chassisY0 + lay.chassisY1)

	// Main longitudinal chassis runner beams (left, right, and center spine).
	for _, sx := range []float64{-lay.baseHalfW, 0, lay.baseHalfW} {
		msgtAddBox(m.oak, sx, midY, 0, beamW, beamH, d)
		// End iron reinforcement caps on each runner beam.
		capMat := m.iron
		if lay.opts.Style == "helepolis" {
			capMat = m.armor
		}
		for _, endZ := range []float64{-d * 0.5, d * 0.5} {
			msgtAddBox(capMat, sx, midY, endZ, beamW*1.08, beamH*1.08, 0.14)
		}
	}

	// Transverse cross-beams binding the runners.
	crossCount := 4
	if lay.opts.Wheels == 3 {
		crossCount = 5
	}
	for i := 0; i < crossCount; i++ {
		frac := -0.46 + 0.92*float64(i)/float64(crossCount-1)
		z := frac * d
		msgtAddBox(m.oak, 0, midY, z, w*0.96, beamH*0.92, beamW*0.95)
	}

	// Heavy iron corner L-brackets at chassis corners.
	bracketMat := m.iron
	if lay.opts.Style == "helepolis" {
		bracketMat = m.armor
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (lay.baseHalfW + beamW*0.52)
			cz := sz * (d*0.5 - beamW*0.5)
			msgtAddBox(bracketMat, cx, midY, cz, 0.06, beamH*0.9, beamW*1.6)
		}
	}

	// Axle positions along Z.
	axleZs := make([]float64, lay.opts.Wheels)
	if lay.opts.Wheels == 2 {
		axleZs[0] = -d * 0.34
		axleZs[1] = d * 0.34
	} else {
		axleZs[0] = -d * 0.36
		axleZs[1] = 0
		axleZs[2] = d * 0.36
	}

	wheelCenterX := lay.baseHalfW + beamW*0.5 + lay.wheelWidth*0.62
	axleLen := wheelCenterX + lay.wheelWidth*0.72
	axleRad := msgtClamp(lay.wheelRadius*0.17, 0.10, 0.24)
	useBronze := lay.opts.Style == "helepolis"
	spikedHub := lay.opts.Style == "ironclad"

	for _, az := range axleZs {
		// Heavy timber axle beam spanning full width.
		msgtAddCylinder(m.oak,
			math3d.Vec3{X: float32(-axleLen), Y: float32(lay.axleY), Z: float32(az)},
			math3d.Vec3{X: float32(axleLen), Y: float32(lay.axleY), Z: float32(az)},
			axleRad, axleRad, 12, true, true)

		// Axle pillow-blocks bolting axle to chassis runners.
		for _, sx := range []float64{-lay.baseHalfW, lay.baseHalfW} {
			blockH := lay.chassisY0 - lay.axleY + axleRad*1.4
			blockY := lay.chassisY0 - blockH*0.5 + 0.04
			msgtAddBox(m.oak, sx, blockY, az, beamW*1.1, blockH, axleRad*2.6)
			// Iron U-strap securing axle.
			msgtAddBox(bracketMat, sx, lay.axleY-axleRad*0.95, az, beamW*1.16, 0.06, axleRad*2.1)
		}

		// Left and right massive wheels.
		for _, side := range []float64{-1, 1} {
			msgtAddWheel(m, side*wheelCenterX, lay.axleY, az, lay.wheelRadius, lay.wheelWidth, side, useBronze, spikedHub, rng)
		}
	}

	// Rear push-bar beams and tow hooks for moving the siege tower.
	pushZ := -d*0.5 - 0.55
	for _, sx := range []float64{-lay.baseHalfW * 0.55, lay.baseHalfW * 0.55} {
		msgtAddOrientedBox(m.oak,
			math3d.Vec3{X: float32(sx), Y: float32(midY), Z: float32(-d * 0.45)},
			math3d.Vec3{X: float32(sx), Y: float32(midY + 0.12), Z: float32(pushZ)},
			beamW*0.55, beamW*0.55)
	}
	msgtAddCylinder(m.oak,
		math3d.Vec3{X: float32(-lay.baseHalfW * 0.72), Y: float32(midY + 0.12), Z: float32(pushZ)},
		math3d.Vec3{X: float32(lay.baseHalfW * 0.72), Y: float32(midY + 0.12), Z: float32(pushZ)},
		0.075, 0.075, 10, true, true)
}

func msgtAddWheel(m *msgtMaterials, cx, cy, cz, radius, width, side float64, useBronze, spikedHub bool, rng *rand.Rand) {
	p0 := math3d.Vec3{X: float32(cx - width*0.5), Y: float32(cy), Z: float32(cz)}
	p1 := math3d.Vec3{X: float32(cx + width*0.5), Y: float32(cy), Z: float32(cz)}

	// Solid planked wooden wheel core.
	coreR := radius * 0.92
	msgtAddCylinder(m.plank, p0, p1, coreR, coreR, 20, true, true)

	// Heavy iron (or bronze) outer tire band.
	rimMat := m.iron
	if useBronze {
		rimMat = m.armor
	}
	tireP0 := math3d.Vec3{X: float32(cx - width*0.54), Y: float32(cy), Z: float32(cz)}
	tireP1 := math3d.Vec3{X: float32(cx + width*0.54), Y: float32(cy), Z: float32(cz)}
	msgtAddCylinder(rimMat, tireP0, tireP1, radius, radius, 20, false, false)

	// Outer and inner iron rim flanges (slightly proud on wheel faces).
	for _, fSide := range []float64{-1, 1} {
		fx := cx + fSide*width*0.51
		msgtAddRing(rimMat, fx, cy, cz, coreR*0.84, radius*1.005, 0.04, 20)
	}

	// Cross-straps & heavy timber spokes on outer wheel face.
	faceX := cx + side*(width*0.52)
	spokeCount := 4
	for i := 0; i < spokeCount; i++ {
		ang := float64(i)*math.Pi/float64(spokeCount) + (rng.Float64()-0.5)*0.04
		dy := math.Sin(ang) * (coreR * 0.88)
		dz := math.Cos(ang) * (coreR * 0.88)
		a := math3d.Vec3{X: float32(faceX), Y: float32(cy - dy), Z: float32(cz - dz)}
		b := math3d.Vec3{X: float32(faceX), Y: float32(cy + dy), Z: float32(cz + dz)}
		msgtAddOrientedBox(m.oak, a, b, width*0.26, 0.06)
	}

	// Studded rim rivets around the outer wheel tire.
	studCount := 12
	for i := 0; i < studCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(studCount)
		sy := cy + math.Sin(ang)*(radius*0.91)
		sz := cz + math.Cos(ang)*(radius*0.91)
		msgtAddBox(rimMat, faceX+side*0.025, sy, sz, 0.045, 0.065, 0.065)
	}

	// Central hub boss + axle linchpin.
	hubR := radius * 0.24
	hubP0 := math3d.Vec3{X: float32(cx - width*0.64), Y: float32(cy), Z: float32(cz)}
	hubP1 := math3d.Vec3{X: float32(cx + width*0.64), Y: float32(cy), Z: float32(cz)}
	msgtAddCylinder(rimMat, hubP0, hubP1, hubR, hubR, 12, true, true)

	if spikedHub {
		spikeStart := math3d.Vec3{X: float32(cx + side*width*0.64), Y: float32(cy), Z: float32(cz)}
		spikeTip := math3d.Vec3{X: float32(cx + side*(width*0.64+radius*0.36)), Y: float32(cy), Z: float32(cz)}
		msgtAddCylinder(m.iron, spikeStart, spikeTip, hubR*0.58, 0.02, 8, false, true)
	}
}

func msgtBuildTimberFrame(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	ps := lay.postSize
	nFloors := lay.opts.Floors

	// Four main canted corner posts running continuously from chassis top to parapet base.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := math3d.Vec3{X: float32(sx * lay.baseHalfW), Y: float32(lay.towerY0), Z: float32(sz * lay.baseHalfD)}
			p1 := math3d.Vec3{X: float32(sx * lay.topHalfW), Y: float32(lay.towerY1), Z: float32(sz * lay.topHalfD)}
			msgtAddOrientedBox(m.oak, p0, p1, ps, ps)

			// Base iron gusset strap at bottom of each corner post.
			strapMat := m.iron
			if lay.opts.Style == "helepolis" {
				strapMat = m.armor
			}
			msgtAddBox(strapMat, sx*lay.baseHalfW, lay.towerY0+ps*0.6, sz*lay.baseHalfD, ps*1.16, ps*0.55, ps*1.16)
		}
	}

	// Horizontal floor girts & diagonal X-bracing per bay on left, right, front, and rear walls.
	braceW := ps * 0.62
	for f := 0; f <= nFloors; f++ {
		y := lay.floorY(f)
		hw, hd := lay.halfExtentsAt(y)

		// Front and rear horizontal girts.
		for _, sz := range []float64{-1, 1} {
			a := math3d.Vec3{X: float32(-hw), Y: float32(y), Z: float32(sz * hd)}
			b := math3d.Vec3{X: float32(hw), Y: float32(y), Z: float32(sz * hd)}
			msgtAddOrientedBox(m.oak, a, b, ps*0.86, ps*0.86)
		}
		// Left and right horizontal girts.
		for _, sx := range []float64{-1, 1} {
			a := math3d.Vec3{X: float32(sx * hw), Y: float32(y), Z: float32(-hd)}
			b := math3d.Vec3{X: float32(sx * hw), Y: float32(y), Z: float32(hd)}
			msgtAddOrientedBox(m.oak, a, b, ps*0.86, ps*0.86)
		}

		if f < nFloors {
			yNext := lay.floorY(f + 1)
			hwN, hdN := lay.halfExtentsAt(yNext)

			// Diagonal X-bracing on left and right sides.
			for _, sx := range []float64{-1, 1} {
				jitter := (rng.Float64() - 0.5) * 0.015
				bl := math3d.Vec3{X: float32(sx * (hw + jitter)), Y: float32(y + ps*0.3), Z: float32(-hd + ps*0.3)}
				br := math3d.Vec3{X: float32(sx * (hw + jitter)), Y: float32(y + ps*0.3), Z: float32(hd - ps*0.3)}
				tl := math3d.Vec3{X: float32(sx * (hwN + jitter)), Y: float32(yNext - ps*0.3), Z: float32(-hdN + ps*0.3)}
				tr := math3d.Vec3{X: float32(sx * (hwN + jitter)), Y: float32(yNext - ps*0.3), Z: float32(hdN - ps*0.3)}
				msgtAddOrientedBox(m.oak, bl, tr, braceW, braceW*0.75)
				msgtAddOrientedBox(m.oak, br, tl, braceW, braceW*0.75)
			}

			// Front X-bracing (skip top floor on front so drawbridge doorway stays open).
			if f < nFloors-1 || lay.opts.Style == "helepolis" {
				bl := math3d.Vec3{X: float32(-hw + ps*0.3), Y: float32(y + ps*0.3), Z: float32(hd)}
				br := math3d.Vec3{X: float32(hw - ps*0.3), Y: float32(y + ps*0.3), Z: float32(hd)}
				tl := math3d.Vec3{X: float32(-hwN + ps*0.3), Y: float32(yNext - ps*0.3), Z: float32(hdN)}
				tr := math3d.Vec3{X: float32(hwN - ps*0.3), Y: float32(yNext - ps*0.3), Z: float32(hdN)}
				msgtAddOrientedBox(m.oak, bl, tr, braceW, braceW*0.75)
				msgtAddOrientedBox(m.oak, br, tl, braceW, braceW*0.75)
			}

			// Rear vertical center stanchion (leave ground bay open for rear entry).
			if f > 0 {
				p0 := math3d.Vec3{X: 0, Y: float32(y), Z: float32(-hd)}
				p1 := math3d.Vec3{X: 0, Y: float32(yNext), Z: float32(-hdN)}
				msgtAddOrientedBox(m.oak, p0, p1, ps*0.72, ps*0.72)
			}
		}
	}
}

func msgtBuildInternalFloorsAndLadders(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	plankThick := 0.08

	for f := 0; f <= nFloors; f++ {
		y := lay.floorY(f)
		hw, hd := lay.halfExtentsAt(y)
		inW := hw - lay.postSize*0.45
		inD := hd - lay.postSize*0.45

		// Planked timber deck (leave ladder stairwell opening on alternating sides for intermediate floors).
		nPlanks := 9
		plankDepth := (inD * 2) / float64(nPlanks)
		for p := 0; p < nPlanks; p++ {
			pz := -inD + (float64(p)+0.5)*plankDepth
			// Leave a clean hatch cutout on interior floors so ladders pass through naturally.
			isHatchRow := f > 0 && f < nFloors && p >= 1 && p <= 3
			gap := 0.015
			jit := (rng.Float64() - 0.5) * 0.008
			if isHatchRow {
				hatchSide := -1.0
				if f%2 == 1 {
					hatchSide = 1.0
				}
				// Place shortened plank covering the non-hatch side.
				remW := inW * 1.15
				cx := -hatchSide * (inW - remW*0.5)
				msgtAddBox(m.plank, cx, y+plankThick*0.5+jit, pz, remW, plankThick, plankDepth-gap)
			} else {
				msgtAddBox(m.plank, 0, y+plankThick*0.5+jit, pz, inW*2, plankThick, plankDepth-gap)
			}
		}

		// Under-deck floor joists.
		for _, jx := range []float64{-inW * 0.55, 0, inW * 0.55} {
			msgtAddBox(m.oak, jx, y-0.08, 0, 0.14, 0.16, inD*1.92)
		}

		// Angled wooden assault ladder climbing from floor f to floor f+1.
		if f < nFloors {
			y0 := y + plankThick
			y1 := lay.floorY(f+1) + plankThick
			hw1, hd1 := lay.halfExtentsAt(y1)
			side := -1.0
			if f%2 == 1 {
				side = 1.0
			}
			ladderW := msgtClamp(hw1*0.42, 0.55, 0.95)
			lx := side * (hw1 * 0.42)
			zBot := hd * 0.28
			zTop := -hd1 * 0.36
			msgtAddLadder(m, lx, y0, zBot, lx, y1, zTop, ladderW, lay.opts.Style == "ironclad")
		}
	}
}

func msgtAddLadder(m *msgtMaterials, x0, y0, z0, x1, y1, z1, width float64, ironRungs bool) {
	halfW := width * 0.5
	railThick := 0.07
	for _, dx := range []float64{-halfW, halfW} {
		a := math3d.Vec3{X: float32(x0 + dx), Y: float32(y0), Z: float32(z0)}
		b := math3d.Vec3{X: float32(x1 + dx), Y: float32(y1 + 0.18), Z: float32(z1)}
		msgtAddOrientedBox(m.oak, a, b, railThick, railThick*1.2)
	}

	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	rungs := int(math.Max(4, math.Round(length/0.34)))
	rungMat := m.plank
	if ironRungs {
		rungMat = m.iron
	}
	for i := 1; i < rungs; i++ {
		t := float64(i) / float64(rungs)
		rx := x0 + dx*t
		ry := y0 + dy*t
		rz := z0 + dz*t
		msgtAddCylinder(rungMat,
			math3d.Vec3{X: float32(rx - halfW), Y: float32(ry), Z: float32(rz)},
			math3d.Vec3{X: float32(rx + halfW), Y: float32(ry), Z: float32(rz)},
			0.028, 0.028, 8, false, false)
	}
}

// --- Style 1: Medieval Timber Belfry ---

func msgtBuildBelfryDetails(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	// Side and front wet rawhide fire-shield paneling with horizontal battens and rope lashings.
	if lay.opts.Rawhide {
		msgtAddRawhideCladding(m, lay, rng)
	} else {
		// Still add timber plank siding on lower bays so tower reads as enclosed.
		msgtAddTimberSiding(m, lay, m.plank, false, rng)
	}

	// Hinged front drop-drawbridge with iron chains, overhead pulley gallows, and stone counterweights.
	msgtAddDrawbridgeAssembly(m, lay, false, false, rng)

	// Crenellated archer parapet deck on top.
	msgtAddParapet(m, lay, "belfry", rng)

	// Rear ground-level wooden assault entry ramp.
	msgtAddRearEntryRamp(m, lay, false)

	// Flanking war banners on top parapet poles.
	if lay.opts.Banners {
		msgtAddParapetBanners(m, lay, false, rng)
	}
}

func msgtAddRawhideCladding(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	outOffset := lay.postSize*0.52 + 0.03
	panelThick := 0.045

	for f := 0; f < nFloors; f++ {
		y0 := lay.floorY(f) + 0.04
		y1 := lay.floorY(f+1) - 0.04
		hw0, hd0 := lay.halfExtentsAt(y0)
		hw1, hd1 := lay.halfExtentsAt(y1)

		// Left and right flank rawhide hides in 2 horizontal courses per floor.
		for _, sx := range []float64{-1, 1} {
			for seg := 0; seg < 2; seg++ {
				t0 := float64(seg) * 0.5
				t1 := float64(seg+1) * 0.5
				za0 := -hd0 + (2*hd0)*t0 + 0.04
				zb0 := -hd0 + (2*hd0)*t1 - 0.04
				za1 := -hd1 + (2*hd1)*t0 + 0.04
				zb1 := -hd1 + (2*hd1)*t1 - 0.04
				bulge := (rng.Float64() - 0.5) * 0.025
				x0 := sx * (hw0 + outOffset + bulge)
				x1 := sx * (hw1 + outOffset + bulge)

				var bl, br, tr, tl math3d.Vec3
				if sx > 0 {
					bl = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(zb0)}
					br = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(za0)}
					tr = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(za1)}
					tl = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(zb1)}
				} else {
					bl = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(za0)}
					br = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(zb0)}
					tr = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(zb1)}
					tl = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(za1)}
				}
				msgtAddTaperedQuadPanel(m.rawhide, bl, br, tr, tl, panelThick)

				// Horizontal hemp rope lashing across middle of rawhide hide.
				ym := 0.5 * (y0 + y1)
				hwM, hdM := lay.halfExtentsAt(ym)
				zm0 := -hdM + (2*hdM)*t0
				zm1 := -hdM + (2*hdM)*t1
				xm := sx * (hwM + outOffset + panelThick + 0.015)
				msgtAddCylinder(m.rope,
					math3d.Vec3{X: float32(xm), Y: float32(ym), Z: float32(zm0)},
					math3d.Vec3{X: float32(xm), Y: float32(ym), Z: float32(zm1)},
					0.024, 0.024, 6, false, false)
			}
		}

		// Front rawhide fire-shield panels (all lower floors; top floor has the drawbridge).
		if f < nFloors-1 {
			z0 := hd0 + outOffset
			z1 := hd1 + outOffset
			bl := math3d.Vec3{X: float32(-hw0 + 0.05), Y: float32(y0), Z: float32(z0)}
			br := math3d.Vec3{X: float32(hw0 - 0.05), Y: float32(y0), Z: float32(z0)}
			tr := math3d.Vec3{X: float32(hw1 - 0.05), Y: float32(y1), Z: float32(z1)}
			tl := math3d.Vec3{X: float32(-hw1 + 0.05), Y: float32(y1), Z: float32(z1)}
			msgtAddTaperedQuadPanel(m.rawhide, bl, br, tr, tl, panelThick)

			// Timber batten clamping the front hide.
			ym := 0.5 * (y0 + y1)
			hwM, hdM := lay.halfExtentsAt(ym)
			msgtAddBox(m.oak, 0, ym, hdM+outOffset+panelThick+0.02, hwM*1.92, 0.10, 0.06)
		}
	}
}

func msgtAddTimberSiding(m *msgtMaterials, lay msgtLayout, panelMat *msgtSubmesh, includeFrontTop bool, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	outOffset := lay.postSize*0.42 + 0.02
	thick := 0.055

	for f := 0; f < nFloors; f++ {
		y0 := lay.floorY(f) + 0.05
		y1 := lay.floorY(f+1) - 0.05
		hw0, hd0 := lay.halfExtentsAt(y0)
		hw1, hd1 := lay.halfExtentsAt(y1)
		_ = rng

		for _, sx := range []float64{-1, 1} {
			x0 := sx * (hw0 + outOffset)
			x1 := sx * (hw1 + outOffset)
			var bl, br, tr, tl math3d.Vec3
			if sx > 0 {
				bl = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(hd0 - 0.05)}
				br = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(-hd0 + 0.05)}
				tr = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(-hd1 + 0.05)}
				tl = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(hd1 - 0.05)}
			} else {
				bl = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(-hd0 + 0.05)}
				br = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(hd0 - 0.05)}
				tr = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(hd1 - 0.05)}
				tl = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(-hd1 + 0.05)}
			}
			msgtAddTaperedQuadPanel(panelMat, bl, br, tr, tl, thick)
		}

		if f < nFloors-1 || includeFrontTop {
			bl := math3d.Vec3{X: float32(-hw0 + 0.05), Y: float32(y0), Z: float32(hd0 + outOffset)}
			br := math3d.Vec3{X: float32(hw0 - 0.05), Y: float32(y0), Z: float32(hd0 + outOffset)}
			tr := math3d.Vec3{X: float32(hw1 - 0.05), Y: float32(y1), Z: float32(hd1 + outOffset)}
			tl := math3d.Vec3{X: float32(-hw1 + 0.05), Y: float32(y1), Z: float32(hd1 + outOffset)}
			msgtAddTaperedQuadPanel(panelMat, bl, br, tr, tl, thick)
		}
	}
}

// --- Style 2: Iron-Clad Assault Tower ---

func msgtBuildIroncladDetails(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	// Spiked iron bumper plow / ram-prow mounted on front of the chassis.
	msgtAddIronBumperPlow(m, lay)

	// Riveted forged steel frontal & flank armor courses.
	msgtAddRivetedArmorPlating(m, lay, rng)

	// Twin side arrow-slit shutters on each floor.
	msgtAddArrowSlitShutters(m, lay, rng)

	// Heavy iron-strapped drawbridge ramp with spiked front edge & forged counterweight drums.
	msgtAddDrawbridgeAssembly(m, lay, true, false, rng)

	// Spiked iron-crested parapet crenellations.
	msgtAddParapet(m, lay, "ironclad", rng)

	// Rear armored entry ramp.
	msgtAddRearEntryRamp(m, lay, true)

	// War banners.
	if lay.opts.Banners {
		msgtAddParapetBanners(m, lay, true, rng)
	}
}

func msgtAddIronBumperPlow(m *msgtMaterials, lay msgtLayout) {
	frontZ := lay.opts.Depth * 0.5
	plowW := lay.opts.Width * 0.52
	plowY0 := lay.axleY * 0.52
	plowY1 := lay.chassisY1 + 0.35
	noseZ := frontZ + msgtClamp(lay.opts.Depth*0.18, 0.70, 1.45)

	// Left and right angled wedge plow plates meeting at noseZ.
	for _, sx := range []float64{-1, 1} {
		var bl, br, tr, tl math3d.Vec3
		if sx > 0 {
			bl = math3d.Vec3{X: 0, Y: float32(plowY0), Z: float32(noseZ)}
			br = math3d.Vec3{X: float32(plowW), Y: float32(plowY0), Z: float32(frontZ)}
			tr = math3d.Vec3{X: float32(plowW * 0.94), Y: float32(plowY1), Z: float32(frontZ - 0.12)}
			tl = math3d.Vec3{X: 0, Y: float32(plowY1 * 0.94), Z: float32(noseZ - 0.16)}
		} else {
			bl = math3d.Vec3{X: float32(-plowW), Y: float32(plowY0), Z: float32(frontZ)}
			br = math3d.Vec3{X: 0, Y: float32(plowY0), Z: float32(noseZ)}
			tr = math3d.Vec3{X: 0, Y: float32(plowY1 * 0.94), Z: float32(noseZ - 0.16)}
			tl = math3d.Vec3{X: float32(-plowW * 0.94), Y: float32(plowY1), Z: float32(frontZ - 0.12)}
		}
		msgtAddTaperedQuadPanel(m.armor, bl, br, tr, tl, 0.10)
	}

	// Central vertical iron keel ridge.
	msgtAddOrientedBox(m.iron,
		math3d.Vec3{X: 0, Y: float32(plowY0), Z: float32(noseZ + 0.04)},
		math3d.Vec3{X: 0, Y: float32(plowY1 * 0.95), Z: float32(noseZ - 0.12)},
		0.14, 0.16)

	// Forward-pointing forged iron spikes along the plow face.
	nSpikes := 5
	for i := 0; i < nSpikes; i++ {
		frac := -1.0 + 2.0*float64(i)/float64(nSpikes-1)
		sx := frac * plowW * 0.78
		sz := noseZ - math.Abs(frac)*(noseZ-frontZ)*0.78
		sy := 0.5 * (plowY0 + plowY1)
		base := math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(sz)}
		tip := math3d.Vec3{X: float32(sx * 1.06), Y: float32(sy + 0.05), Z: float32(sz + 0.48)}
		msgtAddCylinder(m.iron, base, tip, 0.065, 0.012, 8, false, true)
	}
}

func msgtAddRivetedArmorPlating(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	outOffset := lay.postSize*0.52 + 0.025
	thick := 0.065

	for f := 0; f < nFloors; f++ {
		yA := lay.floorY(f)
		yB := lay.floorY(f + 1)

		// Split each floor into 2 overlapping horizontal steel courses.
		for c := 0; c < 2; c++ {
			y0 := yA + (yB-yA)*float64(c)*0.5 + 0.02
			y1 := yA + (yB-yA)*float64(c+1)*0.5 + 0.04
			hw0, hd0 := lay.halfExtentsAt(y0)
			hw1, hd1 := lay.halfExtentsAt(y1)
			stepOut := float64(c) * 0.018

			// Frontal heavy armor plates (below top drawbridge doorway).
			if f < nFloors-1 {
				z0 := hd0 + outOffset + stepOut
				z1 := hd1 + outOffset + stepOut
				bl := math3d.Vec3{X: float32(-hw0 - 0.04), Y: float32(y0), Z: float32(z0)}
				br := math3d.Vec3{X: float32(hw0 + 0.04), Y: float32(y0), Z: float32(z0)}
				tr := math3d.Vec3{X: float32(hw1 + 0.04), Y: float32(y1), Z: float32(z1)}
				tl := math3d.Vec3{X: float32(-hw1 - 0.04), Y: float32(y1), Z: float32(z1)}
				msgtAddTaperedQuadPanel(m.armor, bl, br, tr, tl, thick)

				// Row of iron rivets along each frontal plate course.
				rivetCount := 6
				ry := 0.5 * (y0 + y1)
				hwR, hdR := lay.halfExtentsAt(ry)
				for r := 0; r < rivetCount; r++ {
					rx := -hwR*0.86 + (2*hwR*0.86)*float64(r)/float64(rivetCount-1)
					msgtAddBox(m.iron, rx, ry, hdR+outOffset+stepOut+thick+0.015, 0.055, 0.055, 0.035)
				}
			}

			// Flank armor plates (when rawhide/cladding flag is enabled, add steel cladding on sides too).
			if lay.opts.Rawhide {
				for _, sx := range []float64{-1, 1} {
					x0 := sx * (hw0 + outOffset + stepOut)
					x1 := sx * (hw1 + outOffset + stepOut)
					var bl, br, tr, tl math3d.Vec3
					if sx > 0 {
						bl = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(hd0 - 0.04)}
						br = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(-hd0 + 0.04)}
						tr = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(-hd1 + 0.04)}
						tl = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(hd1 - 0.04)}
					} else {
						bl = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(-hd0 + 0.04)}
						br = math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(hd0 - 0.04)}
						tr = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(hd1 - 0.04)}
						tl = math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(-hd1 + 0.04)}
					}
					msgtAddTaperedQuadPanel(m.armor, bl, br, tr, tl, thick*0.85)
				}
			}
		}
		_ = rng
	}
}

func msgtAddArrowSlitShutters(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	outOffset := lay.postSize*0.52 + 0.11

	for f := 0; f < nFloors; f++ {
		ym := 0.5 * (lay.floorY(f) + lay.floorY(f+1))
		hw, hd := lay.halfExtentsAt(ym)
		shutterH := msgtClamp((lay.floorY(f+1)-lay.floorY(f))*0.42, 0.55, 1.05)
		shutterW := msgtClamp(hd*0.36, 0.42, 0.85)

		for _, sx := range []float64{-1, 1} {
			for _, zFrac := range []float64{-0.42, 0.42} {
				cz := zFrac * hd
				cx := sx * (hw + outOffset)

				// Recessed iron embrasure frame.
				msgtAddBox(m.iron, cx, ym+shutterH*0.5, cz, 0.08, 0.07, shutterW+0.12)
				msgtAddBox(m.iron, cx, ym-shutterH*0.5, cz, 0.08, 0.07, shutterW+0.12)
				msgtAddBox(m.iron, cx, ym, cz-shutterW*0.5, 0.08, shutterH, 0.07)
				msgtAddBox(m.iron, cx, ym, cz+shutterW*0.5, 0.08, shutterH, 0.07)

				// Top-hinged armored shutter propped slightly outward.
				propAngle := 0.34 + rng.Float64()*0.18
				topX := cx + sx*0.04
				topY := ym + shutterH*0.46
				botX := topX + sx*math.Sin(propAngle)*shutterH*0.92
				botY := topY - math.Cos(propAngle)*shutterH*0.92

				var bl, br, tr, tl math3d.Vec3
				if sx > 0 {
					bl = math3d.Vec3{X: float32(botX), Y: float32(botY), Z: float32(cz + shutterW*0.46)}
					br = math3d.Vec3{X: float32(botX), Y: float32(botY), Z: float32(cz - shutterW*0.46)}
					tr = math3d.Vec3{X: float32(topX), Y: float32(topY), Z: float32(cz - shutterW*0.46)}
					tl = math3d.Vec3{X: float32(topX), Y: float32(topY), Z: float32(cz + shutterW*0.46)}
				} else {
					bl = math3d.Vec3{X: float32(botX), Y: float32(botY), Z: float32(cz - shutterW*0.46)}
					br = math3d.Vec3{X: float32(botX), Y: float32(botY), Z: float32(cz + shutterW*0.46)}
					tr = math3d.Vec3{X: float32(topX), Y: float32(topY), Z: float32(cz + shutterW*0.46)}
					tl = math3d.Vec3{X: float32(topX), Y: float32(topY), Z: float32(cz - shutterW*0.46)}
				}
				msgtAddTaperedQuadPanel(m.iron, bl, br, tr, tl, 0.045)
			}
		}
	}
}

// --- Style 3: Classical Greco-Roman Helepolis ---

func msgtBuildHelepolisDetails(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	// Tapered timber siding with projecting classical story cornices and bronze-rimmed defensive plating.
	msgtAddHelepolisTiers(m, lay, rng)

	// Shuttered ballista ports on every floor (front and flanks) with subtle ballista bow-arm silhouettes.
	msgtAddBallistaPorts(m, lay, rng)

	// Hinged top assault bridge with bronze-sheaved rigging.
	msgtAddDrawbridgeAssembly(m, lay, false, true, rng)

	// Classical bronze-trimmed rooftop parapet deck.
	msgtAddParapet(m, lay, "helepolis", rng)

	// Broad rear entry ramp.
	msgtAddRearEntryRamp(m, lay, false)

	// Classical vexillum banners.
	if lay.opts.Banners {
		msgtAddParapetBanners(m, lay, false, rng)
	}
}

func msgtAddHelepolisTiers(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	outOffset := lay.postSize*0.50 + 0.02

	// Timber enclosure panels on all 4 sides (leaving rear ground floor open for entry ramp).
	msgtAddTimberSiding(m, lay, m.plank, true, rng)

	for f := 0; f <= nFloors; f++ {
		y := lay.floorY(f)
		hw, hd := lay.halfExtentsAt(y)

		// Projecting classical timber cornice / eaves molding between tiers.
		eaveOver := 0.22
		eaveH := 0.14
		msgtAddBox(m.oak, 0, y, hd+outOffset+eaveOver*0.35, (hw+eaveOver)*2, eaveH, eaveOver)
		msgtAddBox(m.oak, 0, y, -(hd + outOffset + eaveOver*0.35), (hw+eaveOver)*2, eaveH, eaveOver)
		msgtAddBox(m.oak, hw+outOffset+eaveOver*0.35, y, 0, eaveOver, eaveH, (hd+eaveOver)*2)
		msgtAddBox(m.oak, -(hw + outOffset + eaveOver*0.35), y, 0, eaveOver, eaveH, (hd+eaveOver)*2)

		// Bronze trim band wrapping each cornice edge.
		msgtAddBox(m.armor, 0, y, hd+outOffset+eaveOver*0.86, (hw+eaveOver)*2+0.04, 0.06, 0.04)
		msgtAddBox(m.armor, 0, y, -(hd + outOffset + eaveOver*0.86), (hw+eaveOver)*2+0.04, 0.06, 0.04)
		msgtAddBox(m.armor, hw+outOffset+eaveOver*0.86, y, 0, 0.04, 0.06, (hd+eaveOver)*2+0.04)
		msgtAddBox(m.armor, -(hw + outOffset + eaveOver*0.86), y, 0, 0.04, 0.06, (hd+eaveOver)*2+0.04)

		// Bronze-rimmed defensive plating / rawhide shield aprons on each tier if -rawhide is enabled.
		if f < nFloors && lay.opts.Rawhide {
			y0 := y + 0.12
			y1 := lay.floorY(f+1) - 0.12
			hw0, hd0 := lay.halfExtentsAt(y0)
			hw1, hd1 := lay.halfExtentsAt(y1)
			apronZ0 := hd0 + outOffset + 0.06
			apronZ1 := hd1 + outOffset + 0.06

			// Flanking front defensive rawhide/bronze plates framing the central ballista port.
			for _, sx := range []float64{-1, 1} {
				xa0, xb0 := sx*hw0*0.32, sx*hw0*0.92
				xa1, xb1 := sx*hw1*0.32, sx*hw1*0.92
				if xa0 > xb0 {
					xa0, xb0 = xb0, xa0
					xa1, xb1 = xb1, xa1
				}
				bl := math3d.Vec3{X: float32(xa0), Y: float32(y0), Z: float32(apronZ0)}
				br := math3d.Vec3{X: float32(xb0), Y: float32(y0), Z: float32(apronZ0)}
				tr := math3d.Vec3{X: float32(xb1), Y: float32(y1), Z: float32(apronZ1)}
				tl := math3d.Vec3{X: float32(xa1), Y: float32(y1), Z: float32(apronZ1)}
				msgtAddTaperedQuadPanel(m.rawhide, bl, br, tr, tl, 0.04)

				// Bronze boss stud in center of each front defensive plate.
				ym := 0.5 * (y0 + y1)
				xm := 0.25 * (xa0 + xb0 + xa1 + xb1)
				zm := 0.5*(apronZ0+apronZ1) + 0.055
				msgtAddCylinder(m.armor,
					math3d.Vec3{X: float32(xm), Y: float32(ym), Z: float32(zm - 0.02)},
					math3d.Vec3{X: float32(xm), Y: float32(ym), Z: float32(zm + 0.04)},
					0.12, 0.04, 10, false, true)
			}
		}
	}
}

func msgtAddBallistaPorts(m *msgtMaterials, lay msgtLayout, rng *rand.Rand) {
	nFloors := lay.opts.Floors
	outOffset := lay.postSize*0.50 + 0.08

	for f := 0; f < nFloors; f++ {
		ym := 0.5 * (lay.floorY(f) + lay.floorY(f+1))
		hw, hd := lay.halfExtentsAt(ym)
		bayH := lay.floorY(f+1) - lay.floorY(f)
		portH := msgtClamp(bayH*0.44, 0.60, 1.15)
		portW := msgtClamp(hw*0.52, 0.65, 1.35)

		// Front ballista port frame + raised bronze-banded wooden shutter + protruding ballista bow arms.
		fz := hd + outOffset
		msgtAddBox(m.armor, 0, ym+portH*0.5, fz, portW+0.14, 0.08, 0.10)
		msgtAddBox(m.armor, 0, ym-portH*0.5, fz, portW+0.14, 0.08, 0.10)
		msgtAddBox(m.armor, -portW*0.5, ym, fz, 0.08, portH, 0.10)
		msgtAddBox(m.armor, portW*0.5, ym, fz, 0.08, portH, 0.10)

		// Top-hinged shutter raised outward at 55-75 deg.
		openAng := 1.05 + rng.Float64()*0.25
		topY := ym + portH*0.48
		topZ := fz + 0.04
		botY := topY - math.Cos(openAng)*portH*0.92
		botZ := topZ + math.Sin(openAng)*portH*0.92
		bl := math3d.Vec3{X: float32(-portW * 0.46), Y: float32(botY), Z: float32(botZ)}
		br := math3d.Vec3{X: float32(portW * 0.46), Y: float32(botY), Z: float32(botZ)}
		tr := math3d.Vec3{X: float32(portW * 0.46), Y: float32(topY), Z: float32(topZ)}
		tl := math3d.Vec3{X: float32(-portW * 0.46), Y: float32(topY), Z: float32(topZ)}
		msgtAddTaperedQuadPanel(m.oak, bl, br, tr, tl, 0.05)

		// Protruding classical ballista/scorpion stock & twin torsion bow arms.
		msgtAddBox(m.oak, 0, ym-portH*0.12, fz+0.22, 0.10, 0.09, 0.68)
		msgtAddCylinder(m.armor,
			math3d.Vec3{X: 0, Y: float32(ym - portH*0.12), Z: float32(fz + 0.56)},
			math3d.Vec3{X: 0, Y: float32(ym - portH*0.12), Z: float32(fz + 0.72)},
			0.032, 0.008, 6, false, true)
		for _, sx := range []float64{-1, 1} {
			a := math3d.Vec3{X: float32(sx * 0.08), Y: float32(ym - portH*0.12), Z: float32(fz + 0.28)}
			b := math3d.Vec3{X: float32(sx * portW * 0.44), Y: float32(ym - portH*0.10), Z: float32(fz + 0.14)}
			msgtAddOrientedBox(m.oak, a, b, 0.055, 0.055)
		}

		// Side shuttered artillery ports (1 centered per flank per floor).
		sPortW := msgtClamp(hd*0.42, 0.55, 1.10)
		for _, sx := range []float64{-1, 1} {
			cx := sx * (hw + outOffset)
			msgtAddBox(m.armor, cx, ym+portH*0.48, 0, 0.09, 0.07, sPortW+0.12)
			msgtAddBox(m.armor, cx, ym-portH*0.48, 0, 0.09, 0.07, sPortW+0.12)
			msgtAddBox(m.armor, cx, ym, -sPortW*0.5, 0.09, portH*0.96, 0.07)
			msgtAddBox(m.armor, cx, ym, sPortW*0.5, 0.09, portH*0.96, 0.07)

			ang := 0.55 + rng.Float64()*0.22
			tX := cx + sx*0.04
			tY := ym + portH*0.45
			bX := tX + sx*math.Sin(ang)*portH*0.88
			bY := tY - math.Cos(ang)*portH*0.88
			var sbl, sbr, str, stl math3d.Vec3
			if sx > 0 {
				sbl = math3d.Vec3{X: float32(bX), Y: float32(bY), Z: float32(sPortW * 0.46)}
				sbr = math3d.Vec3{X: float32(bX), Y: float32(bY), Z: float32(-sPortW * 0.46)}
				str = math3d.Vec3{X: float32(tX), Y: float32(tY), Z: float32(-sPortW * 0.46)}
				stl = math3d.Vec3{X: float32(tX), Y: float32(tY), Z: float32(sPortW * 0.46)}
			} else {
				sbl = math3d.Vec3{X: float32(bX), Y: float32(bY), Z: float32(-sPortW * 0.46)}
				sbr = math3d.Vec3{X: float32(bX), Y: float32(bY), Z: float32(sPortW * 0.46)}
				str = math3d.Vec3{X: float32(tX), Y: float32(tY), Z: float32(sPortW * 0.46)}
				stl = math3d.Vec3{X: float32(tX), Y: float32(tY), Z: float32(-sPortW * 0.46)}
			}
			msgtAddTaperedQuadPanel(m.oak, sbl, sbr, str, stl, 0.045)
		}
	}
}

// --- Shared Top Assemblies: Drawbridge, Parapet, Rear Ramp, Banners ---

func msgtAddDrawbridgeAssembly(m *msgtMaterials, lay msgtLayout, spikedEdge, useBronze bool, rng *rand.Rand) {
	hwTop, hdTop := lay.halfExtentsAt(lay.towerY1)
	hingeY := lay.towerY1 + 0.06
	hingeZ := hdTop + lay.postSize*0.52
	bridgeW := hwTop * 1.48
	bridgeLen := msgtClamp(lay.opts.Height*0.26, 2.0, 4.8)
	bridgeThick := 0.11

	// Angle: 0 deg = raised upright (+Y), 90 deg = horizontal forward (+Z).
	rad := lay.opts.Drawbridge * math.Pi / 180.0
	dirY := math.Cos(rad)
	dirZ := math.Sin(rad)
	// Outward normal of bridge top/outer face.
	normY := -math.Sin(rad)
	normZ := math.Cos(rad)

	tipY := hingeY + dirY*bridgeLen
	tipZ := hingeZ + dirZ*bridgeLen

	// Planked drawbridge slab.
	nPlanks := 7
	for i := 0; i < nPlanks; i++ {
		t0 := float64(i) / float64(nPlanks)
		t1 := float64(i+1) / float64(nPlanks)
		y0, z0 := hingeY+dirY*bridgeLen*t0, hingeZ+dirZ*bridgeLen*t0
		y1, z1 := hingeY+dirY*bridgeLen*t1, hingeZ+dirZ*bridgeLen*t1
		bl := math3d.Vec3{X: float32(-bridgeW * 0.5), Y: float32(y0), Z: float32(z0)}
		br := math3d.Vec3{X: float32(bridgeW * 0.5), Y: float32(y0), Z: float32(z0)}
		tr := math3d.Vec3{X: float32(bridgeW * 0.5), Y: float32(y1), Z: float32(z1)}
		tl := math3d.Vec3{X: float32(-bridgeW * 0.5), Y: float32(y1), Z: float32(z1)}
		msgtAddTaperedQuadPanel(m.plank, bl, br, tr, tl, bridgeThick)
	}

	// Longitudinal oak side rails & iron/bronze cross-straps.
	hwMat := m.iron
	if useBronze {
		hwMat = m.armor
	}
	for _, sx := range []float64{-bridgeW * 0.48, bridgeW * 0.48} {
		a := math3d.Vec3{X: float32(sx), Y: float32(hingeY), Z: float32(hingeZ)}
		b := math3d.Vec3{X: float32(sx), Y: float32(tipY), Z: float32(tipZ)}
		msgtAddOrientedBox(m.oak, a, b, 0.14, bridgeThick*1.35)
	}
	for _, frac := range []float64{0.18, 0.52, 0.86} {
		sy := hingeY + dirY*bridgeLen*frac + normY*(bridgeThick+0.02)
		sz := hingeZ + dirZ*bridgeLen*frac + normZ*(bridgeThick+0.02)
		msgtAddBox(hwMat, 0, sy, sz, bridgeW*1.02, 0.08, 0.08)
	}

	// Heavy hinge axle rod & knuckles at the base of the drawbridge.
	msgtAddCylinder(hwMat,
		math3d.Vec3{X: float32(-bridgeW * 0.56), Y: float32(hingeY), Z: float32(hingeZ)},
		math3d.Vec3{X: float32(bridgeW * 0.56), Y: float32(hingeY), Z: float32(hingeZ)},
		0.065, 0.065, 10, true, true)

	// Spiked boarding teeth along tip edge for ironclad style.
	if spikedEdge {
		for i := 0; i < 6; i++ {
			fx := -bridgeW*0.42 + (bridgeW*0.84)*float64(i)/5.0
			base := math3d.Vec3{X: float32(fx), Y: float32(tipY), Z: float32(tipZ)}
			tip := math3d.Vec3{X: float32(fx), Y: float32(tipY + dirY*0.36), Z: float32(tipZ + dirZ*0.36)}
			msgtAddCylinder(m.iron, base, tip, 0.045, 0.008, 6, false, true)
		}
	}

	// Overhead twin timber gallows/pulley outriggers + iron sheaves + chains + counterweights.
	gallowsTopY := lay.towerY1 + lay.parapetH + msgtClamp(lay.opts.Height*0.12, 0.95, 1.85)
	outZ := hingeZ + 0.55
	backZ := hdTop - 0.85

	for _, sx := range []float64{-bridgeW * 0.48, bridgeW * 0.48} {
		// Vertical gallows post rising from top deck.
		msgtAddOrientedBox(m.oak,
			math3d.Vec3{X: float32(sx), Y: float32(lay.towerY1), Z: float32(hdTop)},
			math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY), Z: float32(hdTop)},
			lay.postSize*0.75, lay.postSize*0.75)

		// Cantilevered outrigger arm projecting over front edge.
		msgtAddOrientedBox(m.oak,
			math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY), Z: float32(backZ)},
			math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY), Z: float32(outZ)},
			lay.postSize*0.65, lay.postSize*0.65)

		// Diagonal knee brace supporting the gallows post.
		msgtAddOrientedBox(m.oak,
			math3d.Vec3{X: float32(sx), Y: float32(lay.towerY1 + lay.parapetH*0.65), Z: float32(hdTop - 0.72)},
			math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY - 0.08), Z: float32(hdTop)},
			lay.postSize*0.52, lay.postSize*0.52)

		// Pulley sheave wheel at front tip of outrigger.
		msgtAddCylinder(hwMat,
			math3d.Vec3{X: float32(sx - 0.08), Y: float32(gallowsTopY - 0.14), Z: float32(outZ - 0.08)},
			math3d.Vec3{X: float32(sx + 0.08), Y: float32(gallowsTopY - 0.14), Z: float32(outZ - 0.08)},
			0.16, 0.16, 12, true, true)

		// Iron chain running from pulley to drawbridge upper attachment ring.
		attachY := hingeY + dirY*(bridgeLen*0.84)
		attachZ := hingeZ + dirZ*(bridgeLen*0.84)
		chainStart := math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY - 0.18), Z: float32(outZ - 0.06)}
		chainEnd := math3d.Vec3{X: float32(sx), Y: float32(attachY), Z: float32(attachZ)}
		msgtAddChain(m.iron, chainStart, chainEnd, 0.14, 0.032, 0.04)

		// Counterweight chain & hanging stone/iron weight block inside the rear of the outrigger.
		cwDrop := 0.55 + (1.0-lay.opts.Drawbridge/95.0)*0.75
		cwTop := math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY - 0.06), Z: float32(backZ + 0.12)}
		cwBot := math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY - cwDrop), Z: float32(backZ + 0.12)}
		msgtAddChain(m.iron, cwTop, cwBot, 0.12, 0.026, 0.0)

		if spikedEdge {
			// Forged iron counterweight drum.
			msgtAddCylinder(m.iron,
				math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY - cwDrop - 0.42), Z: float32(backZ + 0.12)},
				math3d.Vec3{X: float32(sx), Y: float32(gallowsTopY - cwDrop), Z: float32(backZ + 0.12)},
				0.20, 0.20, 10, true, true)
		} else {
			// Dressed stone counterweight block bound with an iron strap.
			msgtAddBox(m.stone, sx, gallowsTopY-cwDrop-0.24, backZ+0.12, 0.36, 0.44, 0.36)
			msgtAddBox(m.iron, sx, gallowsTopY-cwDrop-0.24, backZ+0.12, 0.39, 0.08, 0.39)
		}
	}

	// Crossbar tying the two gallows posts together.
	msgtAddOrientedBox(m.oak,
		math3d.Vec3{X: float32(-bridgeW * 0.52), Y: float32(gallowsTopY), Z: float32(hdTop)},
		math3d.Vec3{X: float32(bridgeW * 0.52), Y: float32(gallowsTopY), Z: float32(hdTop)},
		lay.postSize*0.65, lay.postSize*0.65)
	_ = rng
}

func msgtAddParapet(m *msgtMaterials, lay msgtLayout, style string, rng *rand.Rand) {
	hw, hd := lay.halfExtentsAt(lay.towerY1)
	y0 := lay.towerY1 + 0.06
	wallH := lay.parapetH * 0.62
	merlonH := lay.parapetH * 0.42
	wallT := 0.16

	wallMat := m.oak
	trimMat := m.iron
	switch style {
	case "ironclad":
		wallMat = m.armor
		trimMat = m.iron
	case "helepolis":
		wallMat = m.plank
		trimMat = m.armor
	}

	// Continuous breastwork walls on left, right, and rear (front stays open for drawbridge egress).
	msgtAddBox(wallMat, -hw, y0+wallH*0.5, 0, wallT, wallH, hd*2+wallT)
	msgtAddBox(wallMat, hw, y0+wallH*0.5, 0, wallT, wallH, hd*2+wallT)
	msgtAddBox(wallMat, 0, y0+wallH*0.5, -hd, hw*2+wallT, wallH, wallT)

	// Short front flank return walls beside the drawbridge opening.
	returnW := hw * 0.24
	for _, sx := range []float64{-1, 1} {
		msgtAddBox(wallMat, sx*(hw-returnW*0.5), y0+wallH*0.5, hd, returnW, wallH, wallT)
	}

	// Corner parapet posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			msgtAddBox(m.oak, sx*hw, y0+(wallH+merlonH)*0.5, sz*hd, lay.postSize*0.95, wallH+merlonH, lay.postSize*0.95)
			if style == "ironclad" {
				base := math3d.Vec3{X: float32(sx * hw), Y: float32(y0 + wallH + merlonH), Z: float32(sz * hd)}
				tip := math3d.Vec3{X: float32(sx * hw), Y: float32(y0 + wallH + merlonH + 0.42), Z: float32(sz * hd)}
				msgtAddCylinder(m.iron, base, tip, 0.08, 0.012, 8, false, true)
			} else if style == "helepolis" {
				// Bronze corner finial cap.
				msgtAddBox(m.armor, sx*hw, y0+wallH+merlonH+0.06, sz*hd, lay.postSize*1.15, 0.12, lay.postSize*1.15)
			}
		}
	}

	// Crenellated merlons along left, right, and rear parapets (for belfry & ironclad)
	// or bronze-trimmed classical rail & shields (for helepolis).
	if style == "helepolis" {
		// Top bronze coping rail.
		msgtAddBox(trimMat, -hw, y0+wallH+0.06, 0, wallT*1.3, 0.10, hd*2+wallT)
		msgtAddBox(trimMat, hw, y0+wallH+0.06, 0, wallT*1.3, 0.10, hd*2+wallT)
		msgtAddBox(trimMat, 0, y0+wallH+0.06, -hd, hw*2+wallT, 0.10, wallT*1.3)
		// Round bronze hoplite shields hung along the outer parapet sides.
		nShields := 3
		shieldR := msgtClamp(wallH*0.44, 0.28, 0.46)
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < nShields; i++ {
				sz := -hd*0.62 + (hd*1.24)*float64(i)/float64(nShields-1)
				p0 := math3d.Vec3{X: float32(sx * (hw + wallT*0.5)), Y: float32(y0 + wallH*0.54), Z: float32(sz)}
				p1 := math3d.Vec3{X: float32(sx * (hw + wallT*0.5 + 0.07)), Y: float32(y0 + wallH*0.54), Z: float32(sz)}
				msgtAddCylinder(m.armor, p0, p1, shieldR, shieldR*0.86, 14, true, true)
			}
		}
	} else {
		// Crenellated merlons along sides.
		nMerlons := 4
		merlonLen := (hd * 1.65) / float64(nMerlons*2-1)
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < nMerlons; i++ {
				mz := -hd*0.76 + (hd*1.52)*float64(i)/float64(nMerlons-1)
				jit := (rng.Float64() - 0.5) * 0.02
				msgtAddBox(wallMat, sx*hw, y0+wallH+merlonH*0.5+jit, mz, wallT*1.05, merlonH, merlonLen)
				msgtAddBox(trimMat, sx*hw, y0+wallH+merlonH+0.03+jit, mz, wallT*1.22, 0.06, merlonLen*1.04)
				if style == "ironclad" {
					base := math3d.Vec3{X: float32(sx * hw), Y: float32(y0 + wallH + merlonH + 0.06), Z: float32(mz)}
					tip := math3d.Vec3{X: float32(sx * hw), Y: float32(y0 + wallH + merlonH + 0.30), Z: float32(mz)}
					msgtAddCylinder(m.iron, base, tip, 0.04, 0.008, 6, false, true)
				}
			}
		}
		// Rear merlons.
		nRear := 3
		rearMerlonW := (hw * 1.50) / float64(nRear*2-1)
		for i := 0; i < nRear; i++ {
			mx := -hw*0.64 + (hw*1.28)*float64(i)/float64(nRear-1)
			msgtAddBox(wallMat, mx, y0+wallH+merlonH*0.5, -hd, rearMerlonW, merlonH, wallT*1.05)
			msgtAddBox(trimMat, mx, y0+wallH+merlonH+0.03, -hd, rearMerlonW*1.04, 0.06, wallT*1.22)
		}
	}
}

func msgtAddRearEntryRamp(m *msgtMaterials, lay msgtLayout, armored bool) {
	rampW := lay.baseHalfW * 1.15
	topY := lay.towerY0 + 0.04
	topZ := -lay.baseHalfD
	botY := 0.04
	botZ := -lay.opts.Depth*0.5 - msgtClamp(lay.towerY0*1.15, 1.2, 2.8)

	bl := math3d.Vec3{X: float32(-rampW * 0.5), Y: float32(botY), Z: float32(botZ)}
	br := math3d.Vec3{X: float32(rampW * 0.5), Y: float32(botY), Z: float32(botZ)}
	tr := math3d.Vec3{X: float32(rampW * 0.5), Y: float32(topY), Z: float32(topZ)}
	tl := math3d.Vec3{X: float32(-rampW * 0.5), Y: float32(topY), Z: float32(topZ)}
	// Swap order so outward normal faces up & back (-Z, +Y).
	msgtAddTaperedQuadPanel(m.plank, br, bl, tl, tr, 0.10)

	// Side stringer beams.
	for _, sx := range []float64{-rampW * 0.5, rampW * 0.5} {
		msgtAddOrientedBox(m.oak,
			math3d.Vec3{X: float32(sx), Y: float32(botY), Z: float32(botZ)},
			math3d.Vec3{X: float32(sx), Y: float32(topY), Z: float32(topZ)},
			0.12, 0.16)
	}

	// Traction cleats across the ramp.
	cleatMat := m.oak
	if armored {
		cleatMat = m.iron
	}
	nCleats := 6
	for i := 1; i < nCleats; i++ {
		t := float64(i) / float64(nCleats)
		cy := botY + (topY-botY)*t + 0.04
		cz := botZ + (topZ-botZ)*t
		msgtAddBox(cleatMat, 0, cy, cz, rampW*0.92, 0.05, 0.07)
	}
}

func msgtAddParapetBanners(m *msgtMaterials, lay msgtLayout, ironclad bool, rng *rand.Rand) {
	hw, hd := lay.halfExtentsAt(lay.towerY1)
	poleBaseY := lay.towerY1 + lay.parapetH*0.55
	poleH := msgtClamp(lay.opts.Height*0.24, 1.8, 3.4)
	poleTopY := poleBaseY + poleH

	finialMat := m.iron
	if lay.opts.Style == "helepolis" {
		finialMat = m.armor
	}

	bannerW := msgtClamp(lay.opts.Width*0.16, 0.55, 1.15)
	bannerLen := msgtClamp(poleH*0.72, 1.2, 2.4)

	for _, sx := range []float64{-1, 1} {
		px := sx * (hw + 0.06)
		pz := -hd * 0.85
		if ironclad {
			pz = hd * 0.82
		}
		// Flagpole.
		msgtAddCylinder(m.oak,
			math3d.Vec3{X: float32(px), Y: float32(poleBaseY), Z: float32(pz)},
			math3d.Vec3{X: float32(px), Y: float32(poleTopY), Z: float32(pz)},
			0.042, 0.032, 8, true, true)
		// Spearhead finial.
		msgtAddCylinder(finialMat,
			math3d.Vec3{X: float32(px), Y: float32(poleTopY), Z: float32(pz)},
			math3d.Vec3{X: float32(px), Y: float32(poleTopY + 0.34), Z: float32(pz)},
			0.055, 0.008, 6, false, true)
		// Horizontal banner crossbar.
		crossY := poleTopY - 0.14
		msgtAddCylinder(finialMat,
			math3d.Vec3{X: float32(px - bannerW*0.55), Y: float32(crossY), Z: float32(pz)},
			math3d.Vec3{X: float32(px + bannerW*0.55), Y: float32(crossY), Z: float32(pz)},
			0.025, 0.025, 6, true, true)

		msgtAddBannerCloth(m.banner, px, crossY-0.02, pz, bannerW, bannerLen, rng)
	}
}

func msgtAddBannerCloth(s *msgtSubmesh, cx, topY, cz, width, length float64, rng *rand.Rand) {
	rows := 8
	cols := 4
	phase := rng.Float64() * math.Pi * 2
	halfW := width * 0.5

	grid := make([][]math3d.Vec3, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows)
		grid[r] = make([]math3d.Vec3, cols+1)
		// Gently taper banner toward bottom tip.
		rowHalfW := halfW * (1.0 - 0.22*v)
		for c := 0; c <= cols; c++ {
			u := float64(c)/float64(cols)*2.0 - 1.0
			x := cx + u*rowHalfW
			// Swallowtail notch at the bottom center.
			notch := 0.0
			if r == rows {
				notch = (1.0 - math.Abs(u)) * length * 0.16
			}
			y := topY - v*length + notch
			// Gentle wind billow along -Z.
			wave := math.Sin(v*math.Pi*2.2+phase)*0.11*v - 0.12*v*v
			z := cz + wave
			grid[r][c] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
	}

	// Emit both front and back faces so cloth is visible from any camera angle.
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			p00 := grid[r][c]
			p10 := grid[r][c+1]
			p11 := grid[r+1][c+1]
			p01 := grid[r+1][c]
			msgtAddQuad(s, p01, p11, p10, p00, 1.0, 1.0)
			msgtAddQuad(s, p11, p01, p00, p10, 1.0, 1.0)
		}
	}
}

// --- Low-Level Geometry Primitives ---

func msgtAddChain(s *msgtSubmesh, p0, p1 math3d.Vec3, linkLen, linkRad, sag float64) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-4 {
		return
	}
	nLinks := int(math.Max(2, math.Round(dist/linkLen)))
	prev := p0
	for i := 1; i <= nLinks; i++ {
		t := float64(i) / float64(nLinks)
		cur := math3d.Vec3{
			X: float32(float64(p0.X) + dx*t),
			Y: float32(float64(p0.Y) + dy*t - sag*4.0*t*(1.0-t)),
			Z: float32(float64(p0.Z) + dz*t),
		}
		w, h := linkRad*2.1, linkRad*1.3
		if i%2 == 1 {
			w, h = h, w
		}
		msgtAddOrientedBox(s, prev, cur, w, h)
		prev = cur
	}
}

func msgtAddRing(s *msgtSubmesh, cx, cy, cz, rIn, rOut, thick float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hx := float32(thick * 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		s0, c0 := math.Sin(a0), math.Cos(a0)
		s1, c1 := math.Sin(a1), math.Cos(a1)

		in0L := math3d.Vec3{X: float32(cx) - hx, Y: float32(cy + s0*rIn), Z: float32(cz + c0*rIn)}
		in1L := math3d.Vec3{X: float32(cx) - hx, Y: float32(cy + s1*rIn), Z: float32(cz + c1*rIn)}
		out0L := math3d.Vec3{X: float32(cx) - hx, Y: float32(cy + s0*rOut), Z: float32(cz + c0*rOut)}
		out1L := math3d.Vec3{X: float32(cx) - hx, Y: float32(cy + s1*rOut), Z: float32(cz + c1*rOut)}

		in0R := math3d.Vec3{X: float32(cx) + hx, Y: float32(cy + s0*rIn), Z: float32(cz + c0*rIn)}
		in1R := math3d.Vec3{X: float32(cx) + hx, Y: float32(cy + s1*rIn), Z: float32(cz + c1*rIn)}
		out0R := math3d.Vec3{X: float32(cx) + hx, Y: float32(cy + s0*rOut), Z: float32(cz + c0*rOut)}
		out1R := math3d.Vec3{X: float32(cx) + hx, Y: float32(cy + s1*rOut), Z: float32(cz + c1*rOut)}

		// Left (-X) and right (+X) annular faces.
		msgtAddQuad(s, in0L, out0L, out1L, in1L, 1, 1)
		msgtAddQuad(s, out0R, in0R, in1R, out1R, 1, 1)
		// Outer and inner rims.
		msgtAddQuad(s, out0L, out0R, out1R, out1L, 1, 1)
		msgtAddQuad(s, in0R, in0L, in1L, in1R, 1, 1)
	}
}

func msgtAddTaperedQuadPanel(s *msgtSubmesh, bl, br, tr, tl math3d.Vec3, thickness float64) {
	u := msgtSub(br, bl)
	v := msgtSub(tl, bl)
	n := msgtNorm(msgtCross(u, v))
	if msgtLen(n) < 1e-5 {
		return
	}
	off := msgtScale(n, float32(thickness))
	bl2 := msgtAdd(bl, off)
	br2 := msgtAdd(br, off)
	tr2 := msgtAdd(tr, off)
	tl2 := msgtAdd(tl, off)

	// Outer face (+n), inner face (-n), and 4 perimeter edges.
	msgtAddQuad(s, bl2, br2, tr2, tl2, 1, 1)
	msgtAddQuad(s, br, bl, tl, tr, 1, 1)
	msgtAddQuad(s, bl, br, br2, bl2, 1, 1)
	msgtAddQuad(s, br, tr, tr2, br2, 1, 1)
	msgtAddQuad(s, tr, tl, tl2, tr2, 1, 1)
	msgtAddQuad(s, tl, bl, bl2, tl2, 1, 1)
}

func msgtAddBox(s *msgtSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	msgtAddQuad(s, p001, p101, p111, p011, sx, sy) // +Z
	msgtAddQuad(s, p100, p000, p010, p110, sx, sy) // -Z
	msgtAddQuad(s, p101, p100, p110, p111, sz, sy) // +X
	msgtAddQuad(s, p000, p001, p011, p010, sz, sy) // -X
	msgtAddQuad(s, p011, p111, p110, p010, sx, sz) // +Y
	msgtAddQuad(s, p000, p100, p101, p001, sx, sz) // -Y
}

func msgtAddOrientedBox(s *msgtSubmesh, p0, p1 math3d.Vec3, width, thickness float64) {
	axis := msgtSub(p1, p0)
	length := float64(msgtLen(axis))
	if length < 1e-5 {
		return
	}
	dir := msgtScale(axis, float32(1.0/length))
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.94 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := msgtNorm(msgtCross(dir, ref))
	up := msgtNorm(msgtCross(right, dir))

	hw := msgtScale(right, float32(width*0.5))
	ht := msgtScale(up, float32(thickness*0.5))

	a0 := msgtAdd(msgtSub(p0, hw), msgtNeg(ht))
	a1 := msgtAdd(msgtAdd(p0, hw), msgtNeg(ht))
	a2 := msgtAdd(msgtAdd(p0, hw), ht)
	a3 := msgtAdd(msgtSub(p0, hw), ht)

	b0 := msgtAdd(msgtSub(p1, hw), msgtNeg(ht))
	b1 := msgtAdd(msgtAdd(p1, hw), msgtNeg(ht))
	b2 := msgtAdd(msgtAdd(p1, hw), ht)
	b3 := msgtAdd(msgtSub(p1, hw), ht)

	msgtAddQuad(s, a0, a1, b1, b0, width, length)
	msgtAddQuad(s, a1, a2, b2, b1, thickness, length)
	msgtAddQuad(s, a2, a3, b3, b2, width, length)
	msgtAddQuad(s, a3, a0, b0, b3, thickness, length)
	msgtAddQuad(s, a3, a2, a1, a0, width, thickness)
	msgtAddQuad(s, b0, b1, b2, b3, width, thickness)
}

func msgtAddCylinder(s *msgtSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := msgtSub(p1, p0)
	length := float64(msgtLen(axis))
	if length < 1e-5 || segs < 3 {
		return
	}
	dir := msgtScale(axis, float32(1.0/length))
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.94 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := msgtNorm(msgtCross(dir, ref))
	v := msgtNorm(msgtCross(dir, u))

	slope := float32((r0 - r1) / length)
	base := uint32(len(s.positions))

	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := 2 * math.Pi * frac
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := msgtAdd(msgtScale(u, ca), msgtScale(v, sa))
		n := msgtNorm(msgtAdd(radial, msgtScale(dir, slope)))

		v0 := msgtAdd(p0, msgtScale(radial, float32(r0)))
		v1 := msgtAdd(p1, msgtScale(radial, float32(r1)))

		s.positions = append(s.positions, v0, v1)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: float32(frac), Y: 0},
			math3d.Vec2{X: float32(frac), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-5 {
		n0 := msgtNeg(dir)
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, p0)
		s.normals = append(s.normals, n0)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := msgtAdd(msgtScale(u, ca), msgtScale(v, sa))
			s.positions = append(s.positions, msgtAdd(p0, msgtScale(radial, float32(r0))))
			s.normals = append(s.normals, n0)
			s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-5 {
		n1 := dir
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, p1)
		s.normals = append(s.normals, n1)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := msgtAdd(msgtScale(u, ca), msgtScale(v, sa))
			s.positions = append(s.positions, msgtAdd(p1, msgtScale(radial, float32(r1))))
			s.normals = append(s.normals, n1)
			s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func msgtAddQuad(s *msgtSubmesh, p0, p1, p2, p3 math3d.Vec3, uScale, vScale float64) {
	e1 := msgtSub(p1, p0)
	e2 := msgtSub(p3, p0)
	n := msgtCross(e1, e2)
	nl := msgtLen(n)
	if nl < 1e-6 {
		// Fallback to opposite corner in case one edge collapsed.
		n = msgtCross(msgtSub(p2, p1), msgtSub(p0, p1))
		nl = msgtLen(n)
		if nl < 1e-6 {
			return
		}
	}
	n = msgtScale(n, 1.0/nl)
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	u, v := float32(uScale), float32(vScale)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: u, Y: 0},
		math3d.Vec2{X: u, Y: v},
		math3d.Vec2{X: 0, Y: v},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func msgtAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func msgtSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msgtScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func msgtNeg(a math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: -a.X, Y: -a.Y, Z: -a.Z}
}

func msgtCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msgtLen(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func msgtNorm(a math3d.Vec3) math3d.Vec3 {
	l := msgtLen(a)
	if l < 1e-6 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return msgtScale(a, 1.0/l)
}

func msgtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
