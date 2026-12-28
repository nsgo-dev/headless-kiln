package meshsn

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mswctDefaultStyle  = "groomer"
	mswctDefaultWidth  = 3.8
	mswctDefaultDepth  = 5.2
	mswctDefaultHeight = 2.9
	mswctDefaultBlade  = true
	mswctDefaultLit    = true
	mswctDefaultSeed   = int64(1)
)

var MeshsnowcatCommand = &clikit.Command{
	Name:    "meshsnowcat",
	Summary: "Generate procedural tracked snowcat GLBs (groomer, polar, quadtrack)",
	Define:  mswctDefine,
}

type mswctOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Blade  bool
	Lit    bool
	Seed   int64
}

type mswctReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Blade     bool       `json:"blade"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mswctResult struct {
	clikit.Result
	mswctReport
}

func mswctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		blade   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mswctDefaultStyle, "snowcat `style`: groomer, polar, or quadtrack")
	fs.Float64Var(&width, "width", mswctDefaultWidth, "overall track-to-track `width` in meters [2.0, 8.0]")
	fs.Float64Var(&depth, "depth", mswctDefaultDepth, "chassis `depth` (length) in meters [3.0, 12.0]")
	fs.Float64Var(&height, "height", mswctDefaultHeight, "overall vehicle `height` in meters [1.8, 6.0]")
	fs.BoolVar(&blade, "blade", mswctDefaultBlade, "include front hydraulic snow-grooming plow blade")
	fs.BoolVar(&lit, "lit", mswctDefaultLit, "emit glow on cab roof floodlights, headlights, and amber beacons")
	fs.Int64Var(&seed, "seed", mswctDefaultSeed, "deterministic PRNG `seed` for cargo and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh snowcat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh snowcat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "groomer", "polar", "quadtrack":
		default:
			return clikit.Usagef("-style must be groomer, polar, or quadtrack, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 2.0 || width > 8.0 {
			return clikit.Usagef("-width must be finite and in [2.0, 8.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 3.0 || depth > 12.0 {
			return clikit.Usagef("-depth must be finite and in [3.0, 12.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.8 || height > 6.0 {
			return clikit.Usagef("-height must be finite and in [1.8, 6.0], got %v", height)
		}

		opts := mswctOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Blade:  blade,
			Lit:    lit,
			Seed:   seed,
		}

		built, rep, err := mswctBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh snowcat: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh snowcat: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh snowcat: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mswctResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsnowcat"},
			mswctReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, blade=%v, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Blade, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mswctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mswctMaterials struct {
	body       *mswctSubmesh
	rubber     *mswctSubmesh
	aluminum   *mswctSubmesh
	steel      *mswctSubmesh
	accent     *mswctSubmesh
	glass      *mswctSubmesh
	floodlight *mswctSubmesh
	beacon     *mswctSubmesh
}

func mswctNewMaterials() *mswctMaterials {
	return &mswctMaterials{
		body:       &mswctSubmesh{},
		rubber:     &mswctSubmesh{},
		aluminum:   &mswctSubmesh{},
		steel:      &mswctSubmesh{},
		accent:     &mswctSubmesh{},
		glass:      &mswctSubmesh{},
		floodlight: &mswctSubmesh{},
		beacon:     &mswctSubmesh{},
	}
}

func (m *mswctMaterials) all() []*mswctSubmesh {
	return []*mswctSubmesh{
		m.body,
		m.rubber,
		m.aluminum,
		m.steel,
		m.accent,
		m.glass,
		m.floodlight,
		m.beacon,
	}
}

type mswctMatDef struct {
	sub *mswctSubmesh
	mat scenemodel.Material
}

func mswctMaterialDefs(opts mswctOptions, m *mswctMaterials) []mswctMatDef {
	bodyCol := math3d.Vec4{X: 0.76, Y: 0.10, Z: 0.10, W: 1.0}
	bodyRough := float32(0.36)
	bodyMetal := float32(0.22)
	accentCol := math3d.Vec4{X: 0.86, Y: 0.64, Z: 0.08, W: 1.0}

	switch opts.Style {
	case "polar":
		bodyCol = math3d.Vec4{X: 0.88, Y: 0.34, Z: 0.06, W: 1.0}
		bodyRough = 0.40
		bodyMetal = 0.18
		accentCol = math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0}
	case "quadtrack":
		bodyCol = math3d.Vec4{X: 0.80, Y: 0.16, Z: 0.08, W: 1.0}
		bodyRough = 0.38
		bodyMetal = 0.24
		accentCol = math3d.Vec4{X: 0.88, Y: 0.88, Z: 0.86, W: 1.0}
	}

	floodCol := math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.70, W: 1.0}
	floodRough := float32(0.22)
	floodMetal := float32(0.12)
	floodEmissive := math3d.Vec3{}

	beaconCol := math3d.Vec4{X: 0.58, Y: 0.30, Z: 0.06, W: 1.0}
	beaconRough := float32(0.28)
	beaconMetal := float32(0.08)
	beaconEmissive := math3d.Vec3{}

	if opts.Lit {
		floodCol = math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1.0}
		floodRough = 0.12
		floodMetal = 0.05
		floodEmissive = math3d.Vec3{X: 2.20, Y: 2.30, Z: 2.45}

		beaconCol = math3d.Vec4{X: 0.98, Y: 0.56, Z: 0.06, W: 1.0}
		beaconRough = 0.16
		beaconMetal = 0.05
		beaconEmissive = math3d.Vec3{X: 2.10, Y: 1.05, Z: 0.08}
	}

	return []mswctMatDef{
		{
			sub: m.body,
			mat: scenemodel.Material{
				Name:      "snowcat_body_paint",
				BaseColor: bodyCol,
				Roughness: bodyRough,
				Metallic:  bodyMetal,
			},
		},
		{
			sub: m.rubber,
			mat: scenemodel.Material{
				Name:      "snowcat_track_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			sub: m.aluminum,
			mat: scenemodel.Material{
				Name:      "snowcat_grouser_aluminum",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.88,
			},
		},
		{
			sub: m.steel,
			mat: scenemodel.Material{
				Name:      "snowcat_chassis_steel",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.50,
				Metallic:  0.78,
			},
		},
		{
			sub: m.accent,
			mat: scenemodel.Material{
				Name:      "snowcat_trim_accent",
				BaseColor: accentCol,
				Roughness: 0.44,
				Metallic:  0.14,
			},
		},
		{
			sub: m.glass,
			mat: scenemodel.Material{
				Name:      "snowcat_cab_glass",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.28, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			sub: m.floodlight,
			mat: scenemodel.Material{
				Name:      "snowcat_floodlight_led",
				BaseColor: floodCol,
				Roughness: floodRough,
				Metallic:  floodMetal,
				Emissive:  floodEmissive,
			},
		},
		{
			sub: m.beacon,
			mat: scenemodel.Material{
				Name:      "snowcat_warning_beacon",
				BaseColor: beaconCol,
				Roughness: beaconRough,
				Metallic:  beaconMetal,
				Emissive:  beaconEmissive,
			},
		},
	}
}

type mswctLayout struct {
	opts        mswctOptions
	trackH      float64
	trackW      float64
	trackCenter float64
	chassisY0   float64
	chassisY1   float64
	chassisW    float64
	deckY       float64
	cabTopY     float64
	halfD       float64
}

func mswctComputeLayout(opts mswctOptions) mswctLayout {
	trackH := mswctClamp(opts.Height*0.33, 0.68, 1.35)
	trackW := opts.Width * 0.31
	if opts.Style == "polar" {
		trackW = opts.Width * 0.25
	} else if opts.Style == "quadtrack" {
		trackH = mswctClamp(opts.Height*0.34, 0.72, 1.40)
		trackW = opts.Width * 0.23
	}
	trackCenter := opts.Width*0.5 - trackW*0.5
	chassisY0 := trackH * 0.48
	chassisY1 := trackH * 1.04
	chassisW := opts.Width - trackW*2.0 - opts.Width*0.04
	if chassisW < opts.Width*0.32 {
		chassisW = opts.Width * 0.32
	}
	deckY := chassisY1 + mswctClamp(opts.Height*0.04, 0.08, 0.22)
	cabTopY := opts.Height * 0.90
	if cabTopY < deckY+0.95 {
		cabTopY = deckY + 0.95
	}

	return mswctLayout{
		opts:        opts,
		trackH:      trackH,
		trackW:      trackW,
		trackCenter: trackCenter,
		chassisY0:   chassisY0,
		chassisY1:   chassisY1,
		chassisW:    chassisW,
		deckY:       deckY,
		cabTopY:     cabTopY,
		halfD:       opts.Depth * 0.5,
	}
}

func mswctBuild(opts mswctOptions) (*scenemodel.Built, mswctReport, error) {
	mats := mswctNewMaterials()
	rng := rand.New(rand.NewSource(opts.Seed))
	lay := mswctComputeLayout(opts)

	switch opts.Style {
	case "groomer":
		mswctBuildGroomer(mats, lay, rng)
	case "polar":
		mswctBuildPolar(mats, lay, rng)
	case "quadtrack":
		mswctBuildQuadTrack(mats, lay, rng)
	default:
		return nil, mswctReport{}, fmt.Errorf("gen mesh snowcat: unsupported style %q", opts.Style)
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

	defs := mswctMaterialDefs(opts, mats)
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
	node := scene3d.NewNode("snowcat")
	if err := root.AddChild(node); err != nil {
		return nil, mswctReport{}, fmt.Errorf("gen mesh snowcat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"snowcat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "snowcat",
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

	rep := mswctReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Blade:     opts.Blade,
		Lit:       opts.Lit,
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

// --- Style 1: Alpine Ski-Slope Piste Groomer ---

func mswctBuildGroomer(m *mswctMaterials, lay mswctLayout, rng *rand.Rand) {
	// Extra-wide twin aluminum-grouser rubber tracks.
	for _, side := range []float64{-1, 1} {
		mswctBuildWideTrack(m, side*lay.trackCenter, lay.trackW, lay.trackH, -lay.halfD*0.92, lay.halfD*0.92, 5, true)
	}

	// Central steel tub chassis & cross axles.
	mswctAddBox(m.steel, 0, (lay.chassisY0+lay.chassisY1)*0.5, 0, lay.chassisW, lay.chassisY1-lay.chassisY0, lay.opts.Depth*0.86)
	for i := 0; i < 4; i++ {
		z := -lay.halfD*0.66 + lay.opts.Depth*0.44*float64(i)
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(-lay.trackCenter), Y: float32(lay.trackH * 0.36), Z: float32(z)},
			math3d.Vec3{X: float32(lay.trackCenter), Y: float32(lay.trackH * 0.36), Z: float32(z)},
			lay.trackH*0.08, lay.trackH*0.08, 10, true, true)
	}

	// Fender deck apron over inner track edges.
	deckW := lay.chassisW + lay.trackW*0.46
	mswctAddBox(m.steel, 0, lay.deckY, -lay.halfD*0.06, deckW, lay.deckY-lay.chassisY1+0.08, lay.opts.Depth*0.82)

	// Forward panoramic crimson-red PistenBully-style cab.
	cabZ0 := -lay.halfD * 0.04
	cabZ1 := lay.halfD * 0.78
	cabWBot := mswctClamp(lay.opts.Width*0.52, 1.55, 3.2)
	cabWTop := cabWBot * 0.86
	cabY0 := lay.deckY
	cabY1 := lay.cabTopY
	cabH := cabY1 - cabY0
	beltY := cabY0 + cabH*0.36

	// Lower cab tub with sloped front nose.
	mswctAddSlopedPrism(m.body, 0, cabY0, beltY, cabZ0, cabZ1+lay.opts.Depth*0.04, cabZ0, cabZ1, cabWBot, cabWBot*0.98)
	// Upper glazed cab shell (painted frame pillars + roof).
	roofThick := mswctClamp(cabH*0.10, 0.10, 0.22)
	mswctAddSlopedPrism(m.body, 0, cabY1-roofThick, cabY1, cabZ0+0.04, cabZ1-cabH*0.26, cabZ0+0.08, cabZ1-cabH*0.30, cabWTop*1.02, cabWTop*0.96)
	// Front roof sun visor overhang.
	mswctAddSlopedPrism(m.body, 0, cabY1-roofThick*0.9, cabY1, cabZ1-cabH*0.30, cabZ1-cabH*0.12, cabZ1-cabH*0.30, cabZ1-cabH*0.15, cabWTop*0.98, cabWTop*0.94)

	// Tinted wrap-around cab glass core + dark corner mullions.
	mswctAddSlopedPrism(m.glass, 0, beltY, cabY1-roofThick+0.01, cabZ0+0.06, cabZ1-0.02, cabZ0+0.08, cabZ1-cabH*0.27, cabWBot*0.95, cabWTop*0.96)
	mswctAddCabPillars(m.steel, 0, beltY, cabY1-roofThick, cabZ0+0.05, cabZ1-0.01, cabZ0+0.07, cabZ1-cabH*0.27, cabWBot*0.97, cabWTop*0.99, 0.075)

	// Side cab doors, grab handles, and heated wing mirrors.
	for _, side := range []float64{-1, 1} {
		// Door seam accent stripe.
		mswctAddBox(m.accent, side*(cabWBot*0.495), cabY0+cabH*0.22, (cabZ0+cabZ1)*0.5, 0.03, cabH*0.06, (cabZ1-cabZ0)*0.72)
		// Boarding step stirrup.
		mswctAddBox(m.aluminum, side*(cabWBot*0.52), lay.chassisY1*0.92, (cabZ0+cabZ1)*0.48, 0.16, 0.04, 0.42)
		// Wing mirror arm & housing.
		armP0 := math3d.Vec3{X: float32(side * cabWBot * 0.48), Y: float32(beltY + cabH*0.36), Z: float32(cabZ1 - cabH*0.18)}
		armP1 := math3d.Vec3{X: float32(side * (cabWBot*0.48 + 0.28)), Y: float32(beltY + cabH*0.38), Z: float32(cabZ1 - cabH*0.10)}
		mswctAddOrientedBox(m.steel, armP0, armP1, 0.035, 0.035)
		mswctAddBox(m.steel, float64(armP1.X), float64(armP1.Y)-0.10, float64(armP1.Z), 0.08, 0.28, 0.12)
	}

	// Front cab headlights & lower bumper grill.
	mswctAddBox(m.steel, 0, cabY0+cabH*0.14, cabZ1+lay.opts.Depth*0.035, cabWBot*0.86, cabH*0.14, 0.08)
	for _, side := range []float64{-1, 1} {
		hx := side * cabWBot * 0.34
		hy := cabY0 + cabH*0.18
		hz := cabZ1 + lay.opts.Depth*0.04
		mswctAddBox(m.steel, hx, hy, hz, 0.26, 0.14, 0.07)
		mswctAddBox(m.floodlight, hx, hy, hz+0.03, 0.21, 0.095, 0.03)
	}

	// Rear engine deck, louvered cowling, exhaust stack, and safety rails.
	engZ0 := -lay.halfD * 0.82
	engZ1 := cabZ0 - 0.06
	engW := cabWBot * 0.92
	engH := cabH * 0.56
	mswctAddSlopedPrism(m.body, 0, lay.deckY, lay.deckY+engH, engZ0, engZ1, engZ0+0.12, engZ1, engW, engW*0.90)
	// Engine side ventilation louvers.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			lz := engZ0 + 0.22 + (engZ1-engZ0-0.44)*float64(i)/3.0
			mswctAddBox(m.aluminum, side*engW*0.48, lay.deckY+engH*0.54, lz, 0.04, engH*0.36, 0.14)
		}
	}
	// Top hydraulic oil cooler grille & exhaust stack.
	mswctAddBox(m.steel, 0, lay.deckY+engH+0.03, (engZ0+engZ1)*0.5, engW*0.66, 0.06, (engZ1-engZ0)*0.62)
	stackX := -engW * 0.34
	stackZ := engZ1 - 0.24
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(stackX), Y: float32(lay.deckY + engH*0.85), Z: float32(stackZ)},
		math3d.Vec3{X: float32(stackX), Y: float32(cabY1 - 0.08), Z: float32(stackZ)},
		0.065, 0.06, 10, true, true)
	mswctAddCylinder(m.aluminum,
		math3d.Vec3{X: float32(stackX), Y: float32(cabY1 - 0.12), Z: float32(stackZ)},
		math3d.Vec3{X: float32(stackX - 0.08), Y: float32(cabY1 + 0.02), Z: float32(stackZ - 0.06)},
		0.055, 0.05, 8, false, true)

	// Rear deck equipment basket & safety handrails.
	for _, side := range []float64{-1, 1} {
		rx := side * (engW * 0.46)
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(rx), Y: float32(lay.deckY + engH + 0.22), Z: float32(engZ0 + 0.16)},
			math3d.Vec3{X: float32(rx), Y: float32(lay.deckY + engH + 0.22), Z: float32(engZ1 - 0.12)},
			0.025, 0.025, 8, true, true)
		for _, pz := range []float64{engZ0 + 0.18, engZ1 - 0.14} {
			mswctAddCylinder(m.aluminum,
				math3d.Vec3{X: float32(rx), Y: float32(lay.deckY + engH), Z: float32(pz)},
				math3d.Vec3{X: float32(rx), Y: float32(lay.deckY + engH + 0.22), Z: float32(pz)},
				0.025, 0.025, 8, true, true)
		}
	}

	// Roof LED floodlight bar & twin amber rotating beacons.
	mswctBuildRoofLightBar(m, 0, cabY1, cabZ1-cabH*0.24, cabWTop*0.80, 6)
	for _, side := range []float64{-1, 1} {
		mswctBuildAmberBeacon(m, side*cabWTop*0.36, cabY1, cabZ0+0.26, 0.10)
	}
	// Rear work lights on cab back wall.
	for _, side := range []float64{-1, 1} {
		mswctAddBox(m.steel, side*cabWTop*0.34, cabY1-roofThick*0.5, cabZ0+0.02, 0.18, 0.10, 0.06)
		mswctAddBox(m.floodlight, side*cabWTop*0.34, cabY1-roofThick*0.5, cabZ0-0.01, 0.14, 0.07, 0.03)
	}
	// Rooftop comms whip antenna.
	antX := cabWTop * 0.40
	antZ := cabZ0 + 0.18
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(antX), Y: float32(cabY1), Z: float32(antZ)},
		math3d.Vec3{X: float32(antX + (rng.Float64()-0.5)*0.04), Y: float32(cabY1 + 0.65), Z: float32(antZ - 0.04)},
		0.016, 0.006, 6, true, true)

	// Rear snow-smoothing tiller bar (groomer signature).
	mswctBuildRearTiller(m, lay)

	// Optional front hydraulic snow-leveling plow blade.
	if lay.opts.Blade {
		mswctBuildPlowBlade(m, lay, lay.opts.Width*1.12, lay.halfD*0.92, true)
	}
}

// --- Style 2: Antarctic Polar Research Tracked Snowcat ---

func mswctBuildPolar(m *mswctMaterials, lay mswctLayout, rng *rand.Rand) {
	// Wide expedition twin tracks.
	for _, side := range []float64{-1, 1} {
		mswctBuildWideTrack(m, side*lay.trackCenter, lay.trackW, lay.trackH, -lay.halfD*0.90, lay.halfD*0.90, 5, false)
	}

	// Heavy insulated chassis & snow-deflector fenders.
	mswctAddBox(m.steel, 0, (lay.chassisY0+lay.chassisY1)*0.5, 0, lay.chassisW, lay.chassisY1-lay.chassisY0, lay.opts.Depth*0.86)
	for _, side := range []float64{-1, 1} {
		mswctAddBox(m.rubber, side*(lay.trackCenter), lay.trackH+0.07, 0, lay.trackW*1.04, 0.05, lay.opts.Depth*0.84)
	}

	// Extended polar-orange insulated passenger & research lab cabin.
	cabinW := mswctClamp(lay.opts.Width*0.64, 1.85, 3.9)
	cabinZ0 := -lay.halfD * 0.84
	cabinZ1 := lay.halfD * 0.72
	cabinY0 := lay.deckY
	cabinY1 := lay.cabTopY
	cabinH := cabinY1 - cabinY0

	// Main boxy insulated lab body.
	mswctAddBox(m.body, 0, (cabinY0+cabinY1)*0.5, (cabinZ0+cabinZ1)*0.5-0.12, cabinW, cabinH, (cabinZ1-cabinZ0)*0.86)
	// Forward sloped windshield nose section.
	noseZ0 := cabinZ1 - (cabinZ1-cabinZ0)*0.22
	noseZ1 := lay.halfD * 0.86
	mswctAddSlopedPrism(m.body, 0, cabinY0, cabinY0+cabinH*0.44, noseZ0, noseZ1, noseZ0, noseZ1-0.12, cabinW, cabinW*0.96)
	mswctAddSlopedPrism(m.body, 0, cabinY0+cabinH*0.44, cabinY1, noseZ0, noseZ1-0.12, noseZ0, noseZ1-0.38, cabinW*0.96, cabinW*0.92)

	// Polar white expedition stripe & corner bumpers.
	mswctAddBox(m.accent, 0, cabinY0+cabinH*0.26, (cabinZ0+noseZ1)*0.5-0.08, cabinW+0.03, cabinH*0.10, (noseZ1-cabinZ0)*0.86)

	// Split heated front windshield & insulated lab side windows.
	mswctAddSlopedPrism(m.glass, 0, cabinY0+cabinH*0.47, cabinY1-0.12, noseZ0+0.10, noseZ1-0.10, noseZ0+0.10, noseZ1-0.35, cabinW*0.86, cabinW*0.84)
	// Center windshield divider pillar.
	mswctAddOrientedBox(m.steel,
		math3d.Vec3{X: 0, Y: float32(cabinY0 + cabinH*0.46), Z: float32(noseZ1 - 0.11)},
		math3d.Vec3{X: 0, Y: float32(cabinY1 - 0.10), Z: float32(noseZ1 - 0.36)},
		0.07, 0.08)

	// Side double-pane research windows (3 per side).
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 3; i++ {
			wz := cabinZ0 + 0.55 + (noseZ0-cabinZ0-0.65)*float64(i)/2.0
			mswctAddBox(m.steel, side*(cabinW*0.5+0.01), cabinY0+cabinH*0.64, wz, 0.04, cabinH*0.30, 0.72)
			mswctAddBox(m.glass, side*(cabinW*0.5+0.025), cabinY0+cabinH*0.64, wz, 0.02, cabinH*0.25, 0.64)
		}
		// Side equipment storage locker below windows.
		mswctAddBox(m.steel, side*(cabinW*0.5+0.03), cabinY0+cabinH*0.14, (cabinZ0+noseZ0)*0.5, 0.06, cabinH*0.20, (noseZ0-cabinZ0)*0.55)
	}

	// Rear expedition hatch door + aluminum roof boarding ladder.
	mswctAddBox(m.steel, -cabinW*0.12, cabinY0+cabinH*0.46, cabinZ0-0.03, cabinW*0.36, cabinH*0.76, 0.06)
	mswctAddBox(m.glass, -cabinW*0.12, cabinY0+cabinH*0.64, cabinZ0-0.055, cabinW*0.24, cabinH*0.22, 0.02)
	ladderX := cabinW * 0.28
	for _, dx := range []float64{-0.16, 0.16} {
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(ladderX + dx), Y: float32(lay.chassisY1), Z: float32(cabinZ0 - 0.10)},
			math3d.Vec3{X: float32(ladderX + dx), Y: float32(cabinY1 + 0.18), Z: float32(cabinZ0 - 0.10)},
			0.022, 0.022, 8, true, true)
	}
	for r := 0; r < 6; r++ {
		ry := lay.chassisY1 + 0.12 + (cabinY1-lay.chassisY1)*float64(r)/5.5
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(ladderX - 0.16), Y: float32(ry), Z: float32(cabinZ0 - 0.10)},
			math3d.Vec3{X: float32(ladderX + 0.16), Y: float32(ry), Z: float32(cabinZ0 - 0.10)},
			0.016, 0.016, 6, true, true)
	}

	// Rooftop aluminum expedition cargo rack, jerry cans, crates & satellite radar mast.
	rackZ0 := cabinZ0 + 0.22
	rackZ1 := noseZ0 - 0.05
	rackW := cabinW * 0.86
	rackY := cabinY1 + 0.12
	mswctBuildRoofCargoRack(m, 0, cabinY1, rackY, rackZ0, rackZ1, rackW, rng)

	// Satellite / weather radar radome & comms mast on rear-left roof.
	domeX := -rackW * 0.26
	domeZ := rackZ0 + 0.45
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(domeX), Y: float32(cabinY1), Z: float32(domeZ)},
		math3d.Vec3{X: float32(domeX), Y: float32(rackY + 0.20), Z: float32(domeZ)},
		0.08, 0.06, 10, true, true)
	mswctAddSphere(m.accent, domeX, rackY+0.34, domeZ, 0.24, 0.18, 0.24, 12, 8)
	// Whip communications antenna.
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(rackW * 0.38), Y: float32(cabinY1), Z: float32(rackZ0 + 0.20)},
		math3d.Vec3{X: float32(rackW * 0.38), Y: float32(cabinY1 + 0.92), Z: float32(rackZ0 + 0.14)},
		0.018, 0.006, 6, true, true)

	// Front heavy tubular steel bull-bar & bumper fog lamps.
	bumperZ := noseZ1 + 0.12
	mswctAddBox(m.steel, 0, cabinY0+0.12, bumperZ, cabinW*0.96, 0.20, 0.16)
	for _, side := range []float64{-1, 1} {
		// Vertical bull-bar uprights.
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(side * cabinW * 0.34), Y: float32(cabinY0 + 0.14), Z: float32(bumperZ + 0.06)},
			math3d.Vec3{X: float32(side * cabinW * 0.32), Y: float32(cabinY0 + cabinH*0.42), Z: float32(bumperZ + 0.04)},
			0.038, 0.038, 8, true, true)
		// Headlights.
		mswctAddBox(m.steel, side*cabinW*0.36, cabinY0+cabinH*0.26, noseZ1+0.02, 0.24, 0.14, 0.06)
		mswctAddBox(m.floodlight, side*cabinW*0.36, cabinY0+cabinH*0.26, noseZ1+0.05, 0.19, 0.10, 0.03)
	}
	// Horizontal bull-bar guard rails.
	for _, frac := range []float64{0.28, 0.40} {
		ry := cabinY0 + cabinH*frac
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(-cabinW * 0.44), Y: float32(ry), Z: float32(bumperZ + 0.05)},
			math3d.Vec3{X: float32(cabinW * 0.44), Y: float32(ry), Z: float32(bumperZ + 0.05)},
			0.032, 0.032, 8, true, true)
	}

	// Roof floodlight bar & twin amber expedition beacons.
	mswctBuildRoofLightBar(m, 0, cabinY1, noseZ1-0.36, cabinW*0.76, 6)
	for _, side := range []float64{-1, 1} {
		mswctBuildAmberBeacon(m, side*cabinW*0.36, cabinY1, noseZ0+0.12, 0.10)
	}

	// Optional expedition front plow blade.
	if lay.opts.Blade {
		mswctBuildPlowBlade(m, lay, lay.opts.Width*1.04, noseZ1+0.14, false)
	}
}

// --- Style 3: Vintage Quad-Track Mountain Rescue Snowcat ---

func mswctBuildQuadTrack(m *mswctMaterials, lay mswctLayout, rng *rand.Rand) {
	// 4 independent articulated triangular rubber-track pontoons.
	pontoonLen := lay.opts.Depth * 0.39
	frontZ := lay.halfD * 0.54
	rearZ := -lay.halfD * 0.54
	for _, zc := range []float64{frontZ, rearZ} {
		// Heavy steel cross-axle & steering turntable yoke.
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(-lay.trackCenter), Y: float32(lay.trackH * 0.88), Z: float32(zc)},
			math3d.Vec3{X: float32(lay.trackCenter), Y: float32(lay.trackH * 0.88), Z: float32(zc)},
			lay.trackH*0.09, lay.trackH*0.09, 10, true, true)
		for _, side := range []float64{-1, 1} {
			mswctBuildPontoonTrack(m, side*lay.trackCenter, zc, lay.trackW, lay.trackH, pontoonLen)
		}
	}

	// Longitudinal ladder-frame chassis rails.
	frameY := lay.chassisY1 - 0.08
	for _, side := range []float64{-1, 1} {
		mswctAddBox(m.steel, side*lay.chassisW*0.36, frameY, 0, 0.16, 0.22, lay.opts.Depth*0.86)
	}
	mswctAddBox(m.steel, 0, lay.deckY-0.02, 0, lay.chassisW*1.08, 0.10, lay.opts.Depth*0.84)

	// Vintage sloped-nose engine hood.
	cabW := mswctClamp(lay.opts.Width*0.52, 1.55, 3.0)
	hoodW := cabW * 0.68
	hoodZ0 := lay.halfD * 0.24
	hoodZ1 := lay.halfD * 0.84
	cabY0 := lay.deckY
	cabY1 := lay.cabTopY
	cabH := cabY1 - cabY0
	hoodY1 := cabY0 + cabH*0.48
	mswctAddSlopedPrism(m.body, 0, cabY0, hoodY1, hoodZ0, hoodZ1, hoodZ0, hoodZ1-0.14, hoodW, hoodW*0.86)
	// Front radiator grille & classic round fender headlights.
	mswctAddBox(m.steel, 0, cabY0+(hoodY1-cabY0)*0.48, hoodZ1-0.05, hoodW*0.72, (hoodY1-cabY0)*0.68, 0.08)
	for i := 0; i < 5; i++ {
		gy := cabY0 + (hoodY1-cabY0)*(0.24+0.12*float64(i))
		mswctAddBox(m.aluminum, 0, gy, hoodZ1-0.01, hoodW*0.64, 0.025, 0.04)
	}
	for _, side := range []float64{-1, 1} {
		// Fender wing & round headlamp pod.
		mswctAddBox(m.body, side*(hoodW*0.52+0.12), cabY0+0.18, (hoodZ0+hoodZ1)*0.5, 0.26, 0.18, (hoodZ1-hoodZ0)*0.82)
		hx := side * (hoodW*0.52 + 0.12)
		hy := cabY0 + 0.34
		hz := hoodZ1 - 0.16
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(hx), Y: float32(hy), Z: float32(hz - 0.10)},
			math3d.Vec3{X: float32(hx), Y: float32(hy), Z: float32(hz + 0.06)},
			0.11, 0.11, 12, true, true)
		mswctAddSphere(m.floodlight, hx, hy, hz+0.06, 0.09, 0.09, 0.04, 10, 6)
	}

	// Mountain rescue crew cab (mid-body).
	cabZ0 := -lay.halfD * 0.24
	cabZ1 := hoodZ0 + 0.04
	beltY := cabY0 + cabH*0.44
	roofT := mswctClamp(cabH*0.10, 0.10, 0.20)
	mswctAddBox(m.body, 0, (cabY0+beltY)*0.5, (cabZ0+cabZ1)*0.5, cabW, beltY-cabY0, cabZ1-cabZ0)
	mswctAddSlopedPrism(m.glass, 0, beltY, cabY1-roofT, cabZ0+0.05, cabZ1-0.02, cabZ0+0.08, cabZ1-0.16, cabW*0.95, cabW*0.90)
	mswctAddCabPillars(m.body, 0, beltY, cabY1-roofT, cabZ0+0.04, cabZ1-0.01, cabZ0+0.07, cabZ1-0.16, cabW*0.98, cabW*0.93, 0.085)
	mswctAddSlopedPrism(m.accent, 0, cabY1-roofT, cabY1, cabZ0+0.04, cabZ1-0.15, cabZ0+0.08, cabZ1-0.19, cabW*0.96, cabW*0.92)
	// Rescue stripe along cab doors.
	mswctAddBox(m.accent, 0, cabY0+cabH*0.24, (cabZ0+cabZ1)*0.5, cabW+0.03, cabH*0.09, (cabZ1-cabZ0)*0.86)

	// Rear open rescue equipment flatbed with side stake rails & roll-bar arch.
	bedZ0 := -lay.halfD * 0.86
	bedZ1 := cabZ0 - 0.04
	bedW := cabW * 1.06
	mswctAddBox(m.steel, 0, lay.deckY+0.06, (bedZ0+bedZ1)*0.5, bedW, 0.12, bedZ1-bedZ0)
	// Side & rear stake rails.
	railH := cabH * 0.34
	for _, side := range []float64{-1, 1} {
		mswctAddBox(m.body, side*(bedW*0.48), lay.deckY+0.12+railH*0.5, (bedZ0+bedZ1)*0.5, 0.08, railH, bedZ1-bedZ0)
	}
	mswctAddBox(m.body, 0, lay.deckY+0.12+railH*0.45, bedZ0+0.04, bedW, railH*0.9, 0.08)

	// Equipment boxes & rescue stretcher/ski carrier on flatbed.
	boxZ := bedZ0 + (bedZ1-bedZ0)*0.36
	mswctAddBox(m.aluminum, -bedW*0.22, lay.deckY+0.12+0.24, boxZ, bedW*0.38, 0.44, (bedZ1-bedZ0)*0.48)
	mswctAddBox(m.accent, bedW*0.24, lay.deckY+0.12+0.20, boxZ+0.05*(rng.Float64()-0.5), bedW*0.32, 0.36, (bedZ1-bedZ0)*0.42)

	// Rear tubular rescue roll-bar arch with central amber beacon & floodlights.
	archZ := bedZ1 - 0.16
	archY := cabY1 + 0.04
	for _, side := range []float64{-1, 1} {
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(side * bedW * 0.44), Y: float32(lay.deckY + 0.12), Z: float32(archZ)},
			math3d.Vec3{X: float32(side * bedW * 0.40), Y: float32(archY), Z: float32(archZ)},
			0.04, 0.04, 8, true, true)
	}
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(-bedW * 0.40), Y: float32(archY), Z: float32(archZ)},
		math3d.Vec3{X: float32(bedW * 0.40), Y: float32(archY), Z: float32(archZ)},
		0.04, 0.04, 8, true, true)
	mswctBuildAmberBeacon(m, 0, archY+0.04, archZ, 0.12)
	mswctBuildRoofLightBar(m, 0, cabY1, cabZ1-0.22, cabW*0.72, 4)

	// Whip rescue radio antenna.
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(bedW * 0.42), Y: float32(lay.deckY + railH), Z: float32(bedZ0 + 0.14)},
		math3d.Vec3{X: float32(bedW * 0.42), Y: float32(cabY1 + 0.75), Z: float32(bedZ0 + 0.08)},
		0.015, 0.005, 6, true, true)

	// Optional front hydraulic snow blade.
	if lay.opts.Blade {
		mswctBuildPlowBlade(m, lay, lay.opts.Width*1.04, hoodZ1+0.10, false)
	}
}

// --- Shared Sub-Assemblies ---

// mswctBuildWideTrack builds one wide snowcat rubber conveyor track with brushed aluminum grouser cleats,
// bogie road wheels, rear drive sprocket, and raised front idler wheel.
func mswctBuildWideTrack(m *mswctMaterials, cx, trackW, trackH, zRear, zFront float64, bogies int, extraAggressive bool) {
	beltT := 0.055
	grouserH := 0.05
	if extraAggressive {
		grouserH = 0.068
	}
	rWheel := trackH * 0.34
	rFront := trackH * 0.30
	rearWheelZ := zRear + rWheel + 0.08
	frontWheelZ := zFront - rFront - 0.08
	wheelY := grouserH + beltT + rWheel
	frontWheelY := wheelY + trackH*0.14

	// Longitudinal inner steel bogie beam.
	beamLen := frontWheelZ - rearWheelZ
	mswctAddBox(m.steel, cx, wheelY+rWheel*0.20, (rearWheelZ+frontWheelZ)*0.5, trackW*0.26, rWheel*0.58, beamLen*0.92)

	// Rear drive sprocket & front tension idler.
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(cx - trackW*0.36), Y: float32(wheelY), Z: float32(rearWheelZ)},
		math3d.Vec3{X: float32(cx + trackW*0.36), Y: float32(wheelY), Z: float32(rearWheelZ)},
		rWheel*0.96, rWheel*0.96, 14, true, true)
	mswctAddCylinder(m.aluminum,
		math3d.Vec3{X: float32(cx - trackW*0.40), Y: float32(wheelY), Z: float32(rearWheelZ)},
		math3d.Vec3{X: float32(cx + trackW*0.40), Y: float32(wheelY), Z: float32(rearWheelZ)},
		rWheel*0.36, rWheel*0.36, 10, true, true)

	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(cx - trackW*0.34), Y: float32(frontWheelY), Z: float32(frontWheelZ)},
		math3d.Vec3{X: float32(cx + trackW*0.34), Y: float32(frontWheelY), Z: float32(frontWheelZ)},
		rFront*0.94, rFront*0.94, 14, true, true)

	// Bogie road wheels along the bottom ground run.
	for i := 0; i < bogies; i++ {
		frac := float64(i+1) / float64(bogies+1)
		bz := rearWheelZ + (frontWheelZ-rearWheelZ)*frac
		rBogie := rWheel * 0.88
		by := grouserH + beltT + rBogie
		mswctAddCylinder(m.steel,
			math3d.Vec3{X: float32(cx - trackW*0.32), Y: float32(by), Z: float32(bz)},
			math3d.Vec3{X: float32(cx + trackW*0.32), Y: float32(by), Z: float32(bz)},
			rBogie, rBogie, 12, true, true)
		mswctAddCylinder(m.rubber,
			math3d.Vec3{X: float32(cx - trackW*0.26), Y: float32(by), Z: float32(bz)},
			math3d.Vec3{X: float32(cx + trackW*0.26), Y: float32(by), Z: float32(bz)},
			rBogie*1.02, rBogie*1.02, 12, false, false)
	}

	// Build closed track loop waypoints (Y, Z) clockwise in YZ plane.
	yBot := grouserH + beltT*0.5
	yTopRear := wheelY + rWheel + beltT*0.5
	yTopFront := frontWheelY + rFront + beltT*0.5
	pts := [][2]float64{
		{yBot, rearWheelZ},
		{yBot, frontWheelZ - rFront*0.45},
		{frontWheelY - rFront*0.70, frontWheelZ + rFront*0.72},
		{frontWheelY + rFront*0.55, frontWheelZ + rFront*0.86},
		{yTopFront, frontWheelZ},
		{yTopRear, rearWheelZ},
		{wheelY + rWheel*0.62, rearWheelZ - rWheel*0.82},
		{wheelY - rWheel*0.62, rearWheelZ - rWheel*0.82},
	}

	mswctBuildTrackLoopAndGrousers(m, cx, trackW, beltT, grouserH, pts, 4, 0.24)
}

// mswctBuildPontoonTrack builds one Tucker-style triangular/trapezoidal rubber-track pontoon.
func mswctBuildPontoonTrack(m *mswctMaterials, cx, cz, trackW, trackH, length float64) {
	beltT := 0.045
	grouserH := 0.045
	halfL := length * 0.5
	yBot := grouserH + beltT*0.5
	yMid := trackH * 0.44
	yPeak := trackH * 0.94

	// Inner steel pontoon hull & vertical swivel post.
	mswctAddSlopedPrism(m.steel, cx, yBot+0.08, yPeak-0.08, cz-halfL*0.74, cz+halfL*0.74, cz-halfL*0.26, cz+halfL*0.26, trackW*0.56, trackW*0.48)
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(cx), Y: float32(yPeak - 0.14), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(trackH * 1.04), Z: float32(cz)},
		trackW*0.20, trackW*0.20, 10, true, true)

	// 3 lower rollers + 1 top peak sprocket.
	for i := -1; i <= 1; i++ {
		rz := cz + float64(i)*halfL*0.46
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(cx - trackW*0.36), Y: float32(yBot + 0.14), Z: float32(rz)},
			math3d.Vec3{X: float32(cx + trackW*0.36), Y: float32(yBot + 0.14), Z: float32(rz)},
			0.13, 0.13, 10, true, true)
	}
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(cx - trackW*0.38), Y: float32(yPeak - 0.16), Z: float32(cz)},
		math3d.Vec3{X: float32(cx + trackW*0.38), Y: float32(yPeak - 0.16), Z: float32(cz)},
		0.16, 0.16, 12, true, true)

	pts := [][2]float64{
		{yBot, cz - halfL*0.64},
		{yBot, cz + halfL*0.64},
		{yMid, cz + halfL},
		{yPeak, cz + halfL*0.18},
		{yPeak, cz - halfL*0.18},
		{yMid, cz - halfL},
	}

	mswctBuildTrackLoopAndGrousers(m, cx, trackW, beltT, grouserH, pts, 3, 0.22)
}

// mswctBuildTrackLoopAndGrousers sweeps parallel rubber belt bands around a closed YZ loop
// and places brushed-aluminum grouser snow cleats along every segment facing outward.
func mswctBuildTrackLoopAndGrousers(m *mswctMaterials, cx, trackW, beltT, grouserH float64, pts [][2]float64, beltBands int, cleatSpacing float64) {
	// Compute loop centroid in YZ so we can orient outward normals reliably.
	var cy, cz float64
	for _, p := range pts {
		cy += p[0]
		cz += p[1]
	}
	cy /= float64(len(pts))
	cz /= float64(len(pts))

	bandW := trackW * 0.13
	for i := 0; i < len(pts); i++ {
		a := pts[i]
		b := pts[(i+1)%len(pts)]
		dy := b[0] - a[0]
		dz := b[1] - a[1]
		segLen := math.Hypot(dy, dz)
		if segLen < 1e-4 {
			continue
		}

		// Outward unit normal in YZ plane.
		ny, nz := dz/segLen, -dy/segLen
		midY, midZ := (a[0]+b[0])*0.5, (a[1]+b[1])*0.5
		if (midY-cy)*ny+(midZ-cz)*nz < 0 {
			ny, nz = -ny, -nz
		}

		// Parallel rubber conveyor belt bands.
		for bi := 0; bi < beltBands; bi++ {
			frac := 0.5
			if beltBands > 1 {
				frac = float64(bi) / float64(beltBands-1)
			}
			bx := cx + (frac-0.5)*(trackW*0.78)
			p0 := math3d.Vec3{X: float32(bx), Y: float32(a[0]), Z: float32(a[1])}
			p1 := math3d.Vec3{X: float32(bx), Y: float32(b[0]), Z: float32(b[1])}
			mswctAddOrientedBox(m.rubber, p0, p1, bandW, beltT)
		}

		// Transverse brushed-aluminum grouser cleats spanning full trackW.
		cleats := int(math.Floor(segLen / cleatSpacing))
		if cleats < 1 {
			cleats = 1
		}
		for c := 0; c < cleats; c++ {
			t := (float64(c) + 0.5) / float64(cleats)
			py := a[0] + dy*t + ny*(beltT*0.5+grouserH*0.45)
			pz := a[1] + dz*t + nz*(beltT*0.5+grouserH*0.45)
			p0 := math3d.Vec3{X: float32(cx - trackW*0.5), Y: float32(py), Z: float32(pz)}
			p1 := math3d.Vec3{X: float32(cx + trackW*0.5), Y: float32(py), Z: float32(pz)}
			mswctAddOrientedBox(m.aluminum, p0, p1, grouserH, 0.042)
		}
	}
}

// mswctBuildPlowBlade constructs a front articulated hydraulic snow-leveling plow blade
// with curved concave moldboard, cutting edge, angled side wings, and hydraulic cylinders.
func mswctBuildPlowBlade(m *mswctMaterials, lay mswctLayout, bladeW, frontZ float64, withWings bool) {
	bladeH := mswctClamp(lay.opts.Height*0.30, 0.68, 1.35)
	bladeY0 := 0.08
	bladeZ := frontZ + lay.opts.Depth*0.18

	// Twin heavy steel push beams from front chassis to blade backing frame.
	frameAttachY := lay.chassisY0 + (lay.chassisY1-lay.chassisY0)*0.45
	for _, side := range []float64{-1, 1} {
		px := side * lay.chassisW * 0.34
		mswctAddOrientedBox(m.steel,
			math3d.Vec3{X: float32(px), Y: float32(frameAttachY), Z: float32(frontZ - 0.15)},
			math3d.Vec3{X: float32(px * 0.90), Y: float32(bladeY0 + bladeH*0.34), Z: float32(bladeZ - 0.06)},
			0.11, 0.12)
		// Angled hydraulic lift cylinder (steel barrel + chrome aluminum rod).
		cylP0 := math3d.Vec3{X: float32(px * 0.72), Y: float32(lay.deckY + 0.32), Z: float32(frontZ - 0.05)}
		cylMid := math3d.Vec3{X: float32(px * 0.80), Y: float32(bladeY0 + bladeH*0.64), Z: float32(frontZ + (bladeZ-frontZ)*0.54)}
		cylP1 := math3d.Vec3{X: float32(px * 0.88), Y: float32(bladeY0 + bladeH*0.42), Z: float32(bladeZ - 0.05)}
		mswctAddCylinder(m.steel, cylP0, cylMid, 0.055, 0.055, 10, true, true)
		mswctAddCylinder(m.aluminum, cylMid, cylP1, 0.032, 0.032, 8, false, true)
	}
	// Horizontal blade pivot cross-beam.
	mswctAddBox(m.steel, 0, bladeY0+bladeH*0.38, bladeZ-0.08, bladeW*0.76, 0.14, 0.14)

	// Concave curved steel moldboard (5 vertical curved strips).
	segs := 5
	curveDepth := bladeH * 0.24
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		y0 := bladeY0 + bladeH*t0
		y1 := bladeY0 + bladeH*t1
		// Concave curve: bottom & top lean forward (+Z), middle recesses (-Z).
		z0 := bladeZ + curveDepth*(4*(t0-0.5)*(t0-0.5))
		z1 := bladeZ + curveDepth*(4*(t1-0.5)*(t1-0.5))
		p0 := math3d.Vec3{X: 0, Y: float32(y0), Z: float32(z0)}
		p1 := math3d.Vec3{X: 0, Y: float32(y1), Z: float32(z1)}
		mswctAddOrientedBox(m.steel, p0, p1, bladeW, 0.055)
	}
	// Replaceable brushed-aluminum bottom cutting edge & top snow-spill lip.
	mswctAddBox(m.aluminum, 0, bladeY0+0.03, bladeZ+curveDepth+0.02, bladeW*1.01, 0.07, 0.06)
	mswctAddBox(m.accent, 0, bladeY0+bladeH+0.03, bladeZ+curveDepth, bladeW*0.98, 0.07, 0.06)

	// Articulated angled side snow-gathering wings.
	if withWings {
		wingLen := bladeW * 0.16
		for _, side := range []float64{-1, 1} {
			wx0 := side * bladeW * 0.5
			wx1 := side * (bladeW*0.5 + wingLen*0.78)
			wz0 := bladeZ + curveDepth*0.65
			wz1 := wz0 + wingLen*0.62
			mswctAddOrientedBox(m.steel,
				math3d.Vec3{X: float32(wx0), Y: float32(bladeY0 + bladeH*0.48), Z: float32(wz0)},
				math3d.Vec3{X: float32(wx1), Y: float32(bladeY0 + bladeH*0.48), Z: float32(wz1)},
				0.06, bladeH*0.92)
			// Yellow/white corner marker wand.
			mswctAddCylinder(m.accent,
				math3d.Vec3{X: float32(wx1), Y: float32(bladeY0 + bladeH*0.92), Z: float32(wz1)},
				math3d.Vec3{X: float32(wx1), Y: float32(bladeY0 + bladeH + 0.34), Z: float32(wz1)},
				0.02, 0.016, 6, true, true)
		}
	}
}

// mswctBuildRearTiller constructs a groomer rear rotary snow tiller & corduroy finisher apron.
func mswctBuildRearTiller(m *mswctMaterials, lay mswctLayout) {
	tillerW := lay.opts.Width * 1.08
	tillerZ := -lay.halfD - lay.opts.Depth*0.14
	drumY := 0.24

	// Twin hydraulic trailing lift arms from rear chassis to tiller housing.
	for _, side := range []float64{-1, 1} {
		ax := side * lay.chassisW * 0.38
		mswctAddOrientedBox(m.steel,
			math3d.Vec3{X: float32(ax), Y: float32(lay.chassisY1 - 0.10), Z: float32(-lay.halfD * 0.80)},
			math3d.Vec3{X: float32(ax * 1.15), Y: float32(drumY + 0.16), Z: float32(tillerZ + 0.08)},
			0.10, 0.10)
		// Hydraulic lift cylinder.
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(ax * 0.86), Y: float32(lay.deckY + 0.38), Z: float32(-lay.halfD * 0.82)},
			math3d.Vec3{X: float32(ax * 1.02), Y: float32(drumY + 0.26), Z: float32(tillerZ + 0.12)},
			0.036, 0.036, 8, true, true)
	}

	// Rotary cutting drum housing & side end-plates.
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(-tillerW * 0.5), Y: float32(drumY), Z: float32(tillerZ)},
		math3d.Vec3{X: float32(tillerW * 0.5), Y: float32(drumY), Z: float32(tillerZ)},
		0.20, 0.20, 12, true, true)
	mswctAddBox(m.body, 0, drumY+0.18, tillerZ, tillerW*0.98, 0.12, 0.36)
	for _, side := range []float64{-1, 1} {
		mswctAddBox(m.accent, side*tillerW*0.49, drumY+0.12, tillerZ-0.06, 0.05, 0.32, 0.48)
	}

	// Trailing flexible black rubber corduroy snow-finisher comb apron.
	mswctAddOrientedBox(m.rubber,
		math3d.Vec3{X: 0, Y: float32(drumY + 0.10), Z: float32(tillerZ - 0.18)},
		math3d.Vec3{X: 0, Y: float32(0.06), Z: float32(tillerZ - 0.58)},
		tillerW*1.02, 0.045)
}

func mswctBuildRoofLightBar(m *mswctMaterials, cx, yBase, zPos, barW float64, lamps int) {
	barY := yBase + 0.11
	// Mounting brackets & steel housing bar.
	for _, side := range []float64{-1, 1} {
		mswctAddBox(m.steel, cx+side*barW*0.42, yBase+0.05, zPos, 0.05, 0.10, 0.08)
	}
	mswctAddBox(m.steel, cx, barY, zPos, barW, 0.09, 0.11)
	if lamps < 2 {
		lamps = 2
	}
	lampW := (barW * 0.84) / float64(lamps) * 0.78
	for i := 0; i < lamps; i++ {
		frac := float64(i) / float64(lamps-1)
		lx := cx + (frac-0.5)*(barW*0.80)
		mswctAddBox(m.floodlight, lx, barY, zPos+0.055, lampW, 0.065, 0.025)
	}
}

func mswctBuildAmberBeacon(m *mswctMaterials, cx, yBase, cz, radius float64) {
	mswctAddCylinder(m.steel,
		math3d.Vec3{X: float32(cx), Y: float32(yBase), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(yBase + 0.06), Z: float32(cz)},
		radius*1.05, radius*0.95, 10, true, true)
	mswctAddCylinder(m.beacon,
		math3d.Vec3{X: float32(cx), Y: float32(yBase + 0.06), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(yBase + 0.17), Z: float32(cz)},
		radius*0.85, radius*0.78, 10, false, false)
	mswctAddSphere(m.beacon, cx, yBase+0.17, cz, radius*0.78, radius*0.58, radius*0.78, 10, 6)
}

func mswctBuildRoofCargoRack(m *mswctMaterials, cx, yRoof, yRail, z0, z1, rackW float64, rng *rand.Rand) {
	// Perimeter rails & corner posts.
	for _, side := range []float64{-1, 1} {
		rx := cx + side*rackW*0.5
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(rx), Y: float32(yRail), Z: float32(z0)},
			math3d.Vec3{X: float32(rx), Y: float32(yRail), Z: float32(z1)},
			0.024, 0.024, 8, true, true)
		for i := 0; i < 3; i++ {
			pz := z0 + (z1-z0)*float64(i)/2.0
			mswctAddCylinder(m.aluminum,
				math3d.Vec3{X: float32(rx), Y: float32(yRoof), Z: float32(pz)},
				math3d.Vec3{X: float32(rx), Y: float32(yRail), Z: float32(pz)},
				0.022, 0.022, 6, true, true)
		}
	}
	for _, pz := range []float64{z0, z1} {
		mswctAddCylinder(m.aluminum,
			math3d.Vec3{X: float32(cx - rackW*0.5), Y: float32(yRail), Z: float32(pz)},
			math3d.Vec3{X: float32(cx + rackW*0.5), Y: float32(yRail), Z: float32(pz)},
			0.024, 0.024, 8, true, true)
	}
	// Strapped expedition cargo crate & fuel jerry cans.
	crateZ := z0 + (z1-z0)*0.62
	mswctAddBox(m.steel, cx+rackW*0.16, yRoof+0.16, crateZ, rackW*0.42, 0.30, (z1-z0)*0.36)
	mswctAddBox(m.accent, cx+rackW*0.16, yRoof+0.315, crateZ, rackW*0.43, 0.03, 0.08)
	for i := 0; i < 3; i++ {
		jz := z0 + (z1-z0)*(0.44+0.14*float64(i)) + (rng.Float64()-0.5)*0.02
		mswctAddBox(m.body, cx-rackW*0.26, yRoof+0.18, jz, 0.16, 0.34, 0.24)
		mswctAddBox(m.aluminum, cx-rackW*0.26, yRoof+0.36, jz, 0.06, 0.05, 0.06)
	}
}

func mswctAddCabPillars(s *mswctSubmesh, cx, y0, y1, z0B, z1B, z0T, z1T, wB, wT, thick float64) {
	hxB, hxT := wB*0.5, wT*0.5
	corners := [][2]math3d.Vec3{
		{{X: float32(cx - hxB), Y: float32(y0), Z: float32(z1B)}, {X: float32(cx - hxT), Y: float32(y1), Z: float32(z1T)}},
		{{X: float32(cx + hxB), Y: float32(y0), Z: float32(z1B)}, {X: float32(cx + hxT), Y: float32(y1), Z: float32(z1T)}},
		{{X: float32(cx - hxB), Y: float32(y0), Z: float32(z0B)}, {X: float32(cx - hxT), Y: float32(y1), Z: float32(z0T)}},
		{{X: float32(cx + hxB), Y: float32(y0), Z: float32(z0B)}, {X: float32(cx + hxT), Y: float32(y1), Z: float32(z0T)}},
	}
	for _, c := range corners {
		mswctAddOrientedBox(s, c[0], c[1], thick, thick)
	}
}

// --- Geometry Primitives ---

func mswctAddBox(s *mswctSubmesh, cx, cy, cz, sx, sy, sz float64) {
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

	mswctAddQuad(s, p001, p101, p111, p011, sx, sy) // +Z
	mswctAddQuad(s, p100, p000, p010, p110, sx, sy) // -Z
	mswctAddQuad(s, p101, p100, p110, p111, sz, sy) // +X
	mswctAddQuad(s, p000, p001, p011, p010, sz, sy) // -X
	mswctAddQuad(s, p011, p111, p110, p010, sx, sz) // +Y
	mswctAddQuad(s, p000, p100, p101, p001, sx, sz) // -Y
}

func mswctAddSlopedPrism(s *mswctSubmesh, cx, y0, y1, z0Bot, z1Bot, z0Top, z1Top, wBot, wTop float64) {
	hxB, hxT := wBot*0.5, wTop*0.5
	b00 := math3d.Vec3{X: float32(cx - hxB), Y: float32(y0), Z: float32(z0Bot)}
	b10 := math3d.Vec3{X: float32(cx + hxB), Y: float32(y0), Z: float32(z0Bot)}
	b11 := math3d.Vec3{X: float32(cx + hxB), Y: float32(y0), Z: float32(z1Bot)}
	b01 := math3d.Vec3{X: float32(cx - hxB), Y: float32(y0), Z: float32(z1Bot)}

	t00 := math3d.Vec3{X: float32(cx - hxT), Y: float32(y1), Z: float32(z0Top)}
	t10 := math3d.Vec3{X: float32(cx + hxT), Y: float32(y1), Z: float32(z0Top)}
	t11 := math3d.Vec3{X: float32(cx + hxT), Y: float32(y1), Z: float32(z1Top)}
	t01 := math3d.Vec3{X: float32(cx - hxT), Y: float32(y1), Z: float32(z1Top)}

	h := math.Abs(y1 - y0)
	d := math.Abs(z1Bot - z0Bot)
	mswctAddQuad(s, b01, b11, t11, t01, wBot, h) // +Z front
	mswctAddQuad(s, b10, b00, t00, t10, wBot, h) // -Z rear
	mswctAddQuad(s, b11, b10, t10, t11, d, h)    // +X right
	mswctAddQuad(s, b00, b01, t01, t00, d, h)    // -X left
	mswctAddQuad(s, t01, t11, t10, t00, wTop, d) // +Y top
	mswctAddQuad(s, b00, b10, b11, b01, wBot, d) // -Y bottom
}

func mswctAddOrientedBox(s *mswctSubmesh, p0, p1 math3d.Vec3, width, thickness float64) {
	axis := mswctSub(p1, p0)
	length := float64(mswctLen(axis))
	if length < 1e-5 {
		return
	}
	dir := mswctScale(axis, float32(1.0/length))
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.94 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mswctNorm(mswctCross(dir, ref))
	up := mswctNorm(mswctCross(right, dir))

	hw := mswctScale(right, float32(width*0.5))
	ht := mswctScale(up, float32(thickness*0.5))

	a0 := mswctAdd(mswctSub(p0, hw), mswctNeg(ht))
	a1 := mswctAdd(mswctAdd(p0, hw), mswctNeg(ht))
	a2 := mswctAdd(mswctAdd(p0, hw), ht)
	a3 := mswctAdd(mswctSub(p0, hw), ht)

	b0 := mswctAdd(mswctSub(p1, hw), mswctNeg(ht))
	b1 := mswctAdd(mswctAdd(p1, hw), mswctNeg(ht))
	b2 := mswctAdd(mswctAdd(p1, hw), ht)
	b3 := mswctAdd(mswctSub(p1, hw), ht)

	mswctAddQuad(s, a0, a1, b1, b0, width, length)
	mswctAddQuad(s, a1, a2, b2, b1, thickness, length)
	mswctAddQuad(s, a2, a3, b3, b2, width, length)
	mswctAddQuad(s, a3, a0, b0, b3, thickness, length)
	mswctAddQuad(s, a3, a2, a1, a0, width, thickness)
	mswctAddQuad(s, b0, b1, b2, b3, width, thickness)
}

func mswctAddCylinder(s *mswctSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mswctSub(p1, p0)
	length := float64(mswctLen(axis))
	if length < 1e-5 || segs < 3 {
		return
	}
	dir := mswctScale(axis, float32(1.0/length))
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.94 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mswctNorm(mswctCross(dir, ref))
	v := mswctNorm(mswctCross(dir, u))

	slope := float32((r0 - r1) / length)
	base := uint32(len(s.positions))

	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := 2 * math.Pi * frac
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := mswctAdd(mswctScale(u, ca), mswctScale(v, sa))
		n := mswctNorm(mswctAdd(radial, mswctScale(dir, slope)))

		v0 := mswctAdd(p0, mswctScale(radial, float32(r0)))
		v1 := mswctAdd(p1, mswctScale(radial, float32(r1)))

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
		n0 := mswctNeg(dir)
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, p0)
		s.normals = append(s.normals, n0)
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := mswctAdd(mswctScale(u, ca), mswctScale(v, sa))
			s.positions = append(s.positions, mswctAdd(p0, mswctScale(radial, float32(r0))))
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
			radial := mswctAdd(mswctScale(u, ca), mswctScale(v, sa))
			s.positions = append(s.positions, mswctAdd(p1, mswctScale(radial, float32(r1))))
			s.normals = append(s.normals, n1)
			s.uvs = append(s.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mswctAddSphere(s *mswctSubmesh, cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 3 || segsV < 2 {
		return
	}
	base := uint32(len(s.positions))
	for v := 0; v <= segsV; v++ {
		vf := float64(v) / float64(segsV)
		phi := vf * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for u := 0; u <= segsU; u++ {
			uf := float64(u) / float64(segsU)
			theta := uf * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			n := mswctNorm(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-4)),
				Y: float32(ny / math.Max(ry, 1e-4)),
				Z: float32(nz / math.Max(rz, 1e-4)),
			})
			s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			s.normals = append(s.normals, n)
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(uf), Y: float32(vf)})
		}
	}
	stride := uint32(segsU + 1)
	for v := 0; v < segsV; v++ {
		for u := 0; u < segsU; u++ {
			i0 := base + uint32(v)*stride + uint32(u)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.indices = append(s.indices, i0, i1, i2, i1, i3, i2)
		}
	}
}

func mswctAddQuad(s *mswctSubmesh, p0, p1, p2, p3 math3d.Vec3, uScale, vScale float64) {
	e1 := mswctSub(p1, p0)
	e2 := mswctSub(p3, p0)
	n := mswctCross(e1, e2)
	nl := mswctLen(n)
	if nl < 1e-6 {
		n = mswctCross(mswctSub(p2, p1), mswctSub(p0, p1))
		nl = mswctLen(n)
		if nl < 1e-6 {
			return
		}
	}
	n = mswctScale(n, 1.0/nl)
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

func mswctAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mswctSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mswctScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mswctNeg(a math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: -a.X, Y: -a.Y, Z: -a.Z}
}

func mswctCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mswctLen(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func mswctNorm(a math3d.Vec3) math3d.Vec3 {
	l := mswctLen(a)
	if l < 1e-6 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return mswctScale(a, 1.0/l)
}

func mswctClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
