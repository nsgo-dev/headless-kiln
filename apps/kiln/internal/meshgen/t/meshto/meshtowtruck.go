package meshto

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtwtkDefaultStyle  = "rollback"
	mtwtkDefaultDeploy = 0.0
	mtwtkDefaultLit    = true
	mtwtkDefaultSeed   = int64(1)
)

var MeshtowtruckCommand = &clikit.Command{
	Name:    "meshtowtruck",
	Summary: "Generate procedural flatbed rollback car-carrier, hook-and-chain A-frame wrecker, and wheel-lift repo tow truck GLBs (rollback, wrecker, wheellift)",
	Define:  mtwtkDefine,
}

type mtwtkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Deploy float64
	Lit    bool
	Seed   int64
}

type mtwtkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Deploy    float64    `json:"deploy"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtwtkResult struct {
	clikit.Result
	mtwtkReport
}

func mtwtkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		deploy  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtwtkDefaultStyle, "tow truck `style`: rollback, wrecker, or wheellift")
	fs.Float64Var(&width, "width", 0, "overall X-axis `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall Z-axis `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall Y-axis `height` in meters (0 uses style default)")
	fs.Float64Var(&deploy, "deploy", mtwtkDefaultDeploy, "bed tilt, boom lift, or wheel-lift stinger `deployment` fraction in [0, 1]")
	fs.BoolVar(&lit, "lit", mtwtkDefaultLit, "enable emissive headlights, taillights, and rooftop amber LED lightbar")
	fs.Int64Var(&seed, "seed", mtwtkDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh towtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh towtruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mtwtkValidStyle(style) {
			return clikit.Usagef("-style must be rollback, wrecker, or wheellift, got %q", style)
		}
		if !mtwtkIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mtwtkIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mtwtkIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mtwtkIsFinite(deploy) || deploy < 0 || deploy > 1 {
			return clikit.Usagef("-deploy must be finite and in [0, 1], got %v", deploy)
		}

		opts := mtwtkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Deploy: deploy,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mtwtkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtwtkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtowtruck"},
			mtwtkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, deploy=%.2f, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Deploy, rep.Lit, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtwtkValidStyle(s string) bool {
	switch s {
	case "rollback", "wrecker", "wheellift":
		return true
	default:
		return false
	}
}

type mtwtkNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	deploy float64
	lit    bool
	seed   int64
}

func mtwtkNormalizeOptions(opts mtwtkOptions) (mtwtkNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtwtkDefaultStyle
	}
	if !mtwtkValidStyle(style) {
		return mtwtkNormalizedOpts{}, fmt.Errorf("gen mesh towtruck: unsupported style %q", opts.Style)
	}
	if !mtwtkIsFinite(opts.Width) || opts.Width < 0 {
		return mtwtkNormalizedOpts{}, fmt.Errorf("gen mesh towtruck: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mtwtkIsFinite(opts.Depth) || opts.Depth < 0 {
		return mtwtkNormalizedOpts{}, fmt.Errorf("gen mesh towtruck: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mtwtkIsFinite(opts.Height) || opts.Height < 0 {
		return mtwtkNormalizedOpts{}, fmt.Errorf("gen mesh towtruck: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mtwtkIsFinite(opts.Deploy) || opts.Deploy < 0 || opts.Deploy > 1 {
		return mtwtkNormalizedOpts{}, fmt.Errorf("gen mesh towtruck: deploy must be finite and in [0, 1], got %v", opts.Deploy)
	}

	return mtwtkNormalizedOpts{
		style:  style,
		width:  opts.Width,
		depth:  opts.Depth,
		height: opts.Height,
		deploy: opts.Deploy,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Mesh builder & material buckets
// -----------------------------------------------------------------------------

type mtwtkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtwtkSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtwtkNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtwtkSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtwtkSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	nx, ny, nz := mtwtkTriNormal(p0[0], p0[1], p0[2], p1[0], p1[1], p1[2], p2[0], p2[1], p2[2])
	i0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	i3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

type mtwtkBuckets struct {
	body      *mtwtkSubmesh
	deck      *mtwtkSubmesh
	chassis   *mtwtkSubmesh
	chrome    *mtwtkSubmesh
	rubber    *mtwtkSubmesh
	glass     *mtwtkSubmesh
	accent    *mtwtkSubmesh
	headlight *mtwtkSubmesh
	taillight *mtwtkSubmesh
	amber     *mtwtkSubmesh
}

func mtwtkNewBuckets() *mtwtkBuckets {
	return &mtwtkBuckets{
		body:      &mtwtkSubmesh{},
		deck:      &mtwtkSubmesh{},
		chassis:   &mtwtkSubmesh{},
		chrome:    &mtwtkSubmesh{},
		rubber:    &mtwtkSubmesh{},
		glass:     &mtwtkSubmesh{},
		accent:    &mtwtkSubmesh{},
		headlight: &mtwtkSubmesh{},
		taillight: &mtwtkSubmesh{},
		amber:     &mtwtkSubmesh{},
	}
}

func (b *mtwtkBuckets) all() []*mtwtkSubmesh {
	return []*mtwtkSubmesh{
		b.body, b.deck, b.chassis, b.chrome, b.rubber,
		b.glass, b.accent, b.headlight, b.taillight, b.amber,
	}
}

func mtwtkGroundAndFit(b *mtwtkBuckets, targetW, targetD, targetH float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if math.IsInf(bMin[1], 1) {
		return
	}

	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-6 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-6 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-6 {
		sz = targetD / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sm := range b.all() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sm.normals[i]
				nx, ny, nz := mtwtkNormalize3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
				sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}
}

func mtwtkStylePalette(style string, rng *mtwtkRNG) (bodyHex, accentHex string) {
	// Subtle deterministic paint variant per seed within each style's signature palette.
	pick := int(rng.nextUint64() % 3)
	switch style {
	case "wrecker":
		switch pick {
		case 1:
			return "#e89812", "#1e2228"
		case 2:
			return "#d6a81c", "#b8281c"
		default:
			return "#e0a214", "#22262c"
		}
	case "wheellift":
		switch pick {
		case 1:
			return "#d4dae0", "#d4321c"
		case 2:
			return "#2b4668", "#e8a818"
		default:
			return "#dce0e4", "#e49e16"
		}
	default: // rollback
		switch pick {
		case 1:
			return "#b81e1a", "#e8b41c"
		case 2:
			return "#d02c1e", "#e8eaec"
		default:
			return "#c6221e", "#e6b018"
		}
	}
}

func mtwtkBuild(opts mtwtkOptions) (*scenemodel.Built, mtwtkReport, error) {
	cfg, err := mtwtkNormalizeOptions(opts)
	if err != nil {
		return nil, mtwtkReport{}, err
	}

	b := mtwtkNewBuckets()
	rng := mtwtkNewRNG(cfg.seed)
	bodyHex, accentHex := mtwtkStylePalette(cfg.style, rng)

	switch cfg.style {
	case "rollback":
		mtwtkBuildRollback(cfg, rng, b)
	case "wrecker":
		mtwtkBuildWrecker(cfg, rng, b)
	case "wheellift":
		mtwtkBuildWheelLift(cfg, rng, b)
	}

	mtwtkGroundAndFit(b, cfg.width, cfg.depth, cfg.height)

	bodyRGB := mtwtkMustHexLinear(bodyHex)
	accentRGB := mtwtkMustHexLinear(accentHex)
	deckRGB := mtwtkMustHexLinear("#6d757e")
	chassisRGB := mtwtkMustHexLinear("#22262c")
	chromeRGB := mtwtkMustHexLinear("#cfd6de")
	rubberRGB := mtwtkMustHexLinear("#17191c")
	glassRGB := mtwtkMustHexLinear("#162330")

	headBase := mtwtkMustHexLinear("#d8e0e8")
	tailBase := mtwtkMustHexLinear("#7c1414")
	amberBase := mtwtkMustHexLinear("#c4720c")
	var headEmissive, tailEmissive, amberEmissive math3d.Vec3
	if cfg.lit {
		headEmissive = math3d.Vec3{X: 2.4, Y: 2.3, Z: 2.0}
		tailEmissive = math3d.Vec3{X: 2.1, Y: 0.16, Z: 0.12}
		amberEmissive = math3d.Vec3{X: 2.8, Y: 1.45, Z: 0.08}
	}

	specs := []struct {
		mesh *mtwtkSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.body,
			mat: scenemodel.Material{
				Name:               "towtruck_paint_body",
				BaseColor:          math3d.Vec4{X: float32(bodyRGB[0]), Y: float32(bodyRGB[1]), Z: float32(bodyRGB[2]), W: 1.0},
				Metallic:           0.28,
				Roughness:          0.26,
				Clearcoat:          0.85,
				ClearcoatRoughness: 0.12,
			},
		},
		{
			mesh: b.deck,
			mat: scenemodel.Material{
				Name:      "towtruck_steel_deck",
				BaseColor: math3d.Vec4{X: float32(deckRGB[0]), Y: float32(deckRGB[1]), Z: float32(deckRGB[2]), W: 1.0},
				Metallic:  0.82,
				Roughness: 0.42,
			},
		},
		{
			mesh: b.chassis,
			mat: scenemodel.Material{
				Name:      "towtruck_gunmetal_chassis",
				BaseColor: math3d.Vec4{X: float32(chassisRGB[0]), Y: float32(chassisRGB[1]), Z: float32(chassisRGB[2]), W: 1.0},
				Metallic:  0.74,
				Roughness: 0.48,
			},
		},
		{
			mesh: b.chrome,
			mat: scenemodel.Material{
				Name:      "towtruck_chrome_trim",
				BaseColor: math3d.Vec4{X: float32(chromeRGB[0]), Y: float32(chromeRGB[1]), Z: float32(chromeRGB[2]), W: 1.0},
				Metallic:  0.96,
				Roughness: 0.14,
			},
		},
		{
			mesh: b.rubber,
			mat: scenemodel.Material{
				Name:      "towtruck_rubber_tire",
				BaseColor: math3d.Vec4{X: float32(rubberRGB[0]), Y: float32(rubberRGB[1]), Z: float32(rubberRGB[2]), W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name:               "towtruck_tinted_glass",
				BaseColor:          math3d.Vec4{X: float32(glassRGB[0]), Y: float32(glassRGB[1]), Z: float32(glassRGB[2]), W: 1.0},
				Metallic:           0.12,
				Roughness:          0.08,
				Clearcoat:          1.0,
				ClearcoatRoughness: 0.04,
			},
		},
		{
			mesh: b.accent,
			mat: scenemodel.Material{
				Name:      "towtruck_safety_accent",
				BaseColor: math3d.Vec4{X: float32(accentRGB[0]), Y: float32(accentRGB[1]), Z: float32(accentRGB[2]), W: 1.0},
				Metallic:  0.14,
				Roughness: 0.36,
			},
		},
		{
			mesh: b.headlight,
			mat: scenemodel.Material{
				Name:      "towtruck_headlight",
				BaseColor: math3d.Vec4{X: float32(headBase[0]), Y: float32(headBase[1]), Z: float32(headBase[2]), W: 1.0},
				Metallic:  0.05,
				Roughness: 0.14,
				Emissive:  headEmissive,
			},
		},
		{
			mesh: b.taillight,
			mat: scenemodel.Material{
				Name:      "towtruck_taillight",
				BaseColor: math3d.Vec4{X: float32(tailBase[0]), Y: float32(tailBase[1]), Z: float32(tailBase[2]), W: 1.0},
				Metallic:  0.05,
				Roughness: 0.18,
				Emissive:  tailEmissive,
			},
		},
		{
			mesh: b.amber,
			mat: scenemodel.Material{
				Name:      "towtruck_amber_lightbar",
				BaseColor: math3d.Vec4{X: float32(amberBase[0]), Y: float32(amberBase[1]), Z: float32(amberBase[2]), W: 1.0},
				Metallic:  0.06,
				Roughness: 0.16,
				Emissive:  amberEmissive,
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
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("towtruck")
	if err := root.AddChild(node); err != nil {
		return nil, mtwtkReport{}, fmt.Errorf("gen mesh towtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"towtruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "towtruck",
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

	cleanMin := mtwtkCleanVec3(bMin)
	cleanMax := mtwtkCleanVec3(bMax)
	rep := mtwtkReport{
		Style:     cfg.style,
		Width:     mtwtkRound4(cleanMax[0] - cleanMin[0]),
		Depth:     mtwtkRound4(cleanMax[2] - cleanMin[2]),
		Height:    mtwtkRound4(cleanMax[1] - cleanMin[1]),
		Deploy:    cfg.deploy,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mtwtkWriteGLB(outPath string, opts mtwtkOptions) (mtwtkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtwtkReport{}, errors.New("gen mesh towtruck: output path is required")
	}
	built, rep, err := mtwtkBuild(opts)
	if err != nil {
		return mtwtkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtwtkReport{}, fmt.Errorf("gen mesh towtruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtwtkReport{}, fmt.Errorf("gen mesh towtruck: mkdir: %w", err)
	}
	if err := mtwtkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtwtkReport{}, fmt.Errorf("gen mesh towtruck: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Shared truck cab, chassis, wheel, and lightbar builders
// -----------------------------------------------------------------------------

type mtwtkCabSpec struct {
	cabWidth       float64
	cabLen         float64
	hoodLen        float64
	cabBaseY       float64
	cabHeight      float64
	cabRearZ       float64
	frameRearZ     float64
	frameFrontZ    float64
	frameY         float64
	wheelRadius    float64
	wheelWidth     float64
	frontAxleZ     float64
	rearAxleZ      float64
	trackHalfX     float64
	duallyRear     bool
	exhaustStacks  bool
	heavyPushGuard bool
	lowProfileBar  bool
}

func mtwtkAddChassisAndWheels(b *mtwtkBuckets, sp mtwtkCabSpec, rng *mtwtkRNG) {
	frameLen := sp.frameFrontZ - sp.frameRearZ
	frameMidZ := 0.5 * (sp.frameFrontZ + sp.frameRearZ)
	railX := sp.cabWidth * 0.24

	// Twin steel C-channel ladder frame rails.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.chassis, sign*railX, sp.frameY, frameMidZ, 0.12, 0.22, frameLen)
	}
	// Crossmembers along chassis.
	crossCount := 5
	for i := 0; i < crossCount; i++ {
		t := float64(i) / float64(crossCount-1)
		z := sp.frameRearZ + 0.18 + t*(frameLen-0.36)
		mtwtkAddBox(b.chassis, 0, sp.frameY, z, railX*2.0, 0.14, 0.12)
	}

	// Front and rear solid axles + differential housings + driveshaft.
	axleY := sp.wheelRadius
	mtwtkAddCylinder(b.chassis, [3]float64{-sp.trackHalfX, axleY, sp.frontAxleZ}, [3]float64{sp.trackHalfX, axleY, sp.frontAxleZ}, 0.065, 0.065, 10, true, true)
	mtwtkAddCylinder(b.chassis, [3]float64{-sp.trackHalfX, axleY, sp.rearAxleZ}, [3]float64{sp.trackHalfX, axleY, sp.rearAxleZ}, 0.075, 0.075, 10, true, true)
	mtwtkAddBox(b.chassis, 0, axleY, sp.rearAxleZ, 0.28, 0.24, 0.26)
	mtwtkAddCylinder(b.chassis, [3]float64{0, axleY + 0.04, sp.rearAxleZ + 0.12}, [3]float64{0, sp.frameY - 0.08, sp.cabRearZ + 0.35}, 0.045, 0.045, 8, true, true)

	// Leaf spring packs at rear axle.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.chassis, sign*railX, axleY+0.10, sp.rearAxleZ, 0.08, 0.07, 1.05)
	}

	// Front single wheels.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddWheel(b, sign*sp.trackHalfX, sp.wheelRadius, sp.frontAxleZ, sp.wheelRadius, sp.wheelWidth, false, sign < 0, 18)
	}
	// Rear wheels (dually or heavy single).
	rearTrack := sp.trackHalfX
	if sp.duallyRear {
		rearTrack = sp.trackHalfX - sp.wheelWidth*0.28
	}
	for _, sign := range []float64{-1, 1} {
		mtwtkAddWheel(b, sign*rearTrack, sp.wheelRadius, sp.rearAxleZ, sp.wheelRadius, sp.wheelWidth, sp.duallyRear, sign < 0, 18)
	}

	// Saddle fuel tanks & under-cab battery box.
	tankLen := 0.85 + 0.08*(rng.float64()-0.5)
	tankZ := sp.cabRearZ + sp.cabLen*0.35
	for _, sign := range []float64{-1, 1} {
		tx := sign * (sp.cabWidth*0.44 - 0.10)
		mtwtkAddCylinder(b.chrome, [3]float64{tx, sp.frameY - 0.08, tankZ - tankLen*0.5}, [3]float64{tx, sp.frameY - 0.08, tankZ + tankLen*0.5}, 0.18, 0.18, 12, true, true)
		// Tank mounting straps.
		for _, dz := range []float64{-tankLen * 0.28, tankLen * 0.28} {
			mtwtkAddCylinder(b.chassis, [3]float64{tx, sp.frameY - 0.08, tankZ + dz - 0.03}, [3]float64{tx, sp.frameY - 0.08, tankZ + dz + 0.03}, 0.19, 0.19, 12, false, false)
		}
	}

	// Rear rubber mudflaps behind rear tires.
	flapZ := sp.rearAxleZ - sp.wheelRadius - 0.12
	flapW := sp.wheelWidth * 1.15
	if sp.duallyRear {
		flapW = sp.wheelWidth * 2.15
	}
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.rubber, sign*sp.trackHalfX, sp.wheelRadius*0.55, flapZ, flapW, sp.wheelRadius*0.75, 0.03)
	}
}

func mtwtkAddCab(b *mtwtkBuckets, sp mtwtkCabSpec, rng *mtwtkRNG) {
	w := sp.cabWidth
	halfW := w * 0.5
	cabFrontZ := sp.cabRearZ + sp.cabLen
	hoodFrontZ := cabFrontZ + sp.hoodLen
	lowerH := sp.cabHeight * 0.50
	upperH := sp.cabHeight * 0.50
	lowerMidY := sp.cabBaseY + lowerH*0.5
	roofY := sp.cabBaseY + sp.cabHeight

	// Lower cab tub.
	mtwtkAddBox(b.body, 0, lowerMidY, sp.cabRearZ+sp.cabLen*0.5, w, lowerH, sp.cabLen)

	// Upper greenhouse cabin (slightly tapered width).
	upperW := w * 0.90
	upperLen := sp.cabLen * 0.86
	upperMidZ := sp.cabRearZ + upperLen*0.5 + 0.04
	upperMidY := sp.cabBaseY + lowerH + upperH*0.5
	mtwtkAddBox(b.body, 0, upperMidY, upperMidZ, upperW, upperH, upperLen)

	// Crowned roof cap.
	mtwtkAddBox(b.body, 0, roofY+0.035, upperMidZ, upperW*0.92, 0.07, upperLen*0.92)

	// Sloped windshield (glass panel + A-pillar frame).
	wsPitch := -0.26
	wsCenterZ := sp.cabRearZ + upperLen + 0.08
	wsCenterY := sp.cabBaseY + lowerH + upperH*0.48
	mtwtkAddOrientedBox(b.glass, [3]float64{0, wsCenterY, wsCenterZ}, mtwtkRotX(wsPitch), upperW*0.86, upperH*0.78, 0.05)
	// Windshield sun visor strip.
	mtwtkAddOrientedBox(b.body, [3]float64{0, roofY - 0.03, wsCenterZ + 0.06}, mtwtkRotX(-0.35), upperW*0.92, 0.10, 0.16)

	// Side door windows (left & right).
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.glass, sign*(upperW*0.5+0.008), upperMidY+0.02, upperMidZ+0.04, 0.03, upperH*0.64, upperLen*0.66)
		// Door handle.
		mtwtkAddBox(b.chrome, sign*(halfW+0.015), sp.cabBaseY+lowerH*0.76, sp.cabRearZ+sp.cabLen*0.32, 0.035, 0.045, 0.14)
		// Cab entry step stirrup.
		mtwtkAddBox(b.deck, sign*(halfW-0.02), sp.cabBaseY-0.14, sp.cabRearZ+sp.cabLen*0.52, 0.14, 0.05, 0.52)
		// High-visibility safety stripe along lower cab door.
		mtwtkAddBox(b.accent, sign*(halfW+0.006), sp.cabBaseY+lowerH*0.36, sp.cabRearZ+sp.cabLen*0.50, 0.016, 0.09, sp.cabLen*0.92)
	}

	// Rear cab window.
	mtwtkAddBox(b.glass, 0, upperMidY+0.03, sp.cabRearZ+0.02, upperW*0.68, upperH*0.54, 0.04)

	// Sculpted engine hood & front fenders.
	hoodH := lowerH * 0.86
	hoodY := sp.cabBaseY + hoodH*0.5
	hoodMidZ := cabFrontZ + sp.hoodLen*0.5
	mtwtkAddBox(b.body, 0, hoodY, hoodMidZ, w*0.76, hoodH, sp.hoodLen)
	// Sloped hood crown top.
	mtwtkAddOrientedBox(b.body, [3]float64{0, sp.cabBaseY + hoodH + 0.01, hoodMidZ - 0.02}, mtwtkRotX(0.08), w*0.72, 0.08, sp.hoodLen*0.96)

	// Front fender flares over front wheels.
	fenderTopY := sp.wheelRadius*2.0 + 0.12
	for _, sign := range []float64{-1, 1} {
		fx := sign * (halfW - 0.14)
		mtwtkAddBox(b.body, fx, fenderTopY, sp.frontAxleZ, 0.30, 0.12, sp.wheelRadius*2.15)
		mtwtkAddOrientedBox(b.body, [3]float64{fx, fenderTopY - 0.18, sp.frontAxleZ + sp.wheelRadius*1.02}, mtwtkRotX(0.62), 0.30, 0.36, 0.10)
		mtwtkAddOrientedBox(b.body, [3]float64{fx, fenderTopY - 0.18, sp.frontAxleZ - sp.wheelRadius*1.02}, mtwtkRotX(-0.62), 0.30, 0.36, 0.10)
		// Fender accent trim.
		mtwtkAddBox(b.accent, sign*(halfW+0.005), fenderTopY+0.02, sp.frontAxleZ, 0.02, 0.05, sp.wheelRadius*1.65)
	}

	// Front chrome grille surround, dark radiator recess, and chrome bars.
	grilleZ := hoodFrontZ + 0.02
	grilleW := w * 0.56
	grilleH := hoodH * 0.72
	grilleY := hoodY + 0.02
	mtwtkAddBox(b.chrome, 0, grilleY, grilleZ, grilleW+0.08, grilleH+0.08, 0.06)
	mtwtkAddBox(b.chassis, 0, grilleY, grilleZ+0.01, grilleW, grilleH, 0.05)
	barCount := 5
	for i := 0; i < barCount; i++ {
		t := float64(i)/float64(barCount-1) - 0.5
		mtwtkAddBox(b.chrome, 0, grilleY+t*(grilleH*0.78), grilleZ+0.035, grilleW*0.94, 0.035, 0.03)
	}
	// Center vertical grille bar.
	mtwtkAddBox(b.chrome, 0, grilleY, grilleZ+0.038, 0.045, grilleH*0.92, 0.03)

	// Headlights & amber turn signals on front fascia.
	for _, sign := range []float64{-1, 1} {
		hlX := sign * (w * 0.38)
		mtwtkAddBox(b.chrome, hlX, grilleY-0.02, grilleZ-0.01, 0.28, 0.19, 0.05)
		mtwtkAddBox(b.headlight, hlX, grilleY-0.02, grilleZ+0.015, 0.23, 0.14, 0.04)
		mtwtkAddBox(b.amber, sign*(w*0.44), grilleY-0.14, grilleZ+0.01, 0.12, 0.07, 0.04)
	}

	// Front bumper & push-guard.
	bumperZ := hoodFrontZ + 0.18
	bumperY := sp.frameY + 0.04
	mtwtkAddBox(b.chrome, 0, bumperY, bumperZ, w*1.04, 0.24, 0.18)
	// Tow shackles on front bumper.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.chassis, sign*(w*0.24), bumperY-0.04, bumperZ+0.11, 0.07, 0.09, 0.09)
	}
	if sp.heavyPushGuard {
		// Heavy vertical rubber-padded push-bumper uprights + twin chrome crossbars.
		for _, sign := range []float64{-1, 1} {
			ux := sign * (w * 0.24)
			mtwtkAddBox(b.chassis, ux, bumperY+0.26, bumperZ+0.09, 0.10, 0.56, 0.12)
			mtwtkAddBox(b.rubber, ux, bumperY+0.28, bumperZ+0.16, 0.08, 0.50, 0.06)
		}
		mtwtkAddCylinder(b.chrome, [3]float64{-w * 0.26, bumperY + 0.44, bumperZ + 0.10}, [3]float64{w * 0.26, bumperY + 0.44, bumperZ + 0.10}, 0.032, 0.032, 10, true, true)
		mtwtkAddCylinder(b.chrome, [3]float64{-w * 0.26, bumperY + 0.22, bumperZ + 0.10}, [3]float64{w * 0.26, bumperY + 0.22, bumperZ + 0.10}, 0.032, 0.032, 10, true, true)
	} else {
		// Compact push-bar loop.
		for _, sign := range []float64{-1, 1} {
			ux := sign * (w * 0.20)
			mtwtkAddBox(b.rubber, ux, bumperY+0.12, bumperZ+0.11, 0.07, 0.28, 0.07)
		}
		mtwtkAddCylinder(b.chrome, [3]float64{-w * 0.21, bumperY + 0.24, bumperZ + 0.09}, [3]float64{w * 0.21, bumperY + 0.24, bumperZ + 0.09}, 0.025, 0.025, 10, true, true)
	}

	// Side West-Coast chrome mirrors on tubular arms.
	mirrorZ := cabFrontZ - 0.10
	mirrorY := sp.cabBaseY + lowerH + upperH*0.42
	for _, sign := range []float64{-1, 1} {
		mx := sign * (halfW + 0.16)
		mtwtkAddCylinder(b.chrome, [3]float64{sign * (upperW * 0.48), mirrorY + 0.16, mirrorZ}, [3]float64{mx, mirrorY + 0.14, mirrorZ}, 0.016, 0.016, 8, true, true)
		mtwtkAddCylinder(b.chrome, [3]float64{sign * (halfW - 0.02), mirrorY - 0.16, mirrorZ}, [3]float64{mx, mirrorY - 0.14, mirrorZ}, 0.016, 0.016, 8, true, true)
		mtwtkAddBox(b.chrome, mx, mirrorY, mirrorZ, 0.05, 0.34, 0.16)
		mtwtkAddBox(b.glass, mx-sign*0.02, mirrorY, mirrorZ-0.01, 0.02, 0.30, 0.13)
	}

	// Twin vertical chrome exhaust stacks behind cab (rollback & wrecker).
	if sp.exhaustStacks {
		stackZ := sp.cabRearZ - 0.10
		stackTopY := roofY + 0.36 + 0.08*(rng.float64()-0.5)
		for _, sign := range []float64{-1, 1} {
			sx := sign * (halfW - 0.12)
			mtwtkAddCylinder(b.chrome, [3]float64{sx, sp.frameY + 0.05, stackZ}, [3]float64{sx, stackTopY, stackZ}, 0.055, 0.055, 12, true, true)
			// Perforated heat shield sleeve.
			mtwtkAddCylinder(b.deck, [3]float64{sx, sp.cabBaseY + 0.15, stackZ}, [3]float64{sx, roofY - 0.10, stackZ}, 0.074, 0.074, 12, true, true)
			// Curved exhaust tip.
			mtwtkAddCylinder(b.chrome, [3]float64{sx, stackTopY - 0.02, stackZ}, [3]float64{sx + sign*0.08, stackTopY + 0.10, stackZ - 0.05}, 0.052, 0.048, 10, true, true)
		}
	}

	// Rooftop amber LED emergency lightbar.
	barW := upperW * (0.76 + 0.04*(rng.float64()-0.5))
	barH := 0.14
	barD := 0.26
	if sp.lowProfileBar {
		barH = 0.095
		barD = 0.22
	}
	barY := roofY + 0.07 + barH*0.5 + 0.05
	barZ := upperMidZ + 0.06
	// Chrome mounting feet.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.chrome, sign*(barW*0.36), roofY+0.09, barZ, 0.08, 0.08, 0.14)
	}
	// Lightbar base plate & central aluminum housing.
	mtwtkAddBox(b.chassis, 0, barY-barH*0.35, barZ, barW*1.02, 0.035, barD*0.95)
	mtwtkAddBox(b.chrome, 0, barY, barZ, barW*0.24, barH, barD)
	// Left & right amber LED lenses.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.amber, sign*(barW*0.31), barY, barZ, barW*0.36, barH*0.92, barD*0.96)
		// Forward-facing white takedown alley light insert.
		mtwtkAddBox(b.headlight, sign*(barW*0.18), barY, barZ+barD*0.49, 0.11, barH*0.62, 0.025)
	}
	// Cab roof amber clearance marker lights.
	for _, xFrac := range []float64{-0.32, -0.14, 0.0, 0.14, 0.32} {
		mtwtkAddBox(b.amber, xFrac*upperW, roofY+0.065, upperMidZ+upperLen*0.45, 0.065, 0.04, 0.08)
	}
}

func mtwtkAddWheel(b *mtwtkBuckets, cx, cy, cz, radius, width float64, dual, leftSide bool, segs int) {
	offsets := []float64{0}
	if dual {
		gap := width * 0.56
		offsets = []float64{-gap, gap}
	}
	sideSign := 1.0
	if leftSide {
		sideSign = -1.0
	}

	for idx, dx := range offsets {
		wx := cx + dx
		halfW := width * 0.5
		// Main tire tread cylinder.
		mtwtkAddCylinder(b.rubber, [3]float64{wx - halfW*0.86, cy, cz}, [3]float64{wx + halfW*0.86, cy, cz}, radius, radius, segs, false, false)
		// Chamfered tire sidewalls.
		mtwtkAddCylinder(b.rubber, [3]float64{wx - halfW, cy, cz}, [3]float64{wx - halfW*0.86, cy, cz}, radius*0.86, radius, segs, true, false)
		mtwtkAddCylinder(b.rubber, [3]float64{wx + halfW*0.86, cy, cz}, [3]float64{wx + halfW, cy, cz}, radius, radius*0.86, segs, false, true)

		// Tire tread lugs around circumference (purely radial bumps, never exceeding radius + 0.008).
		lugCount := 12
		for i := 0; i < lugCount; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(lugCount)
			ly := cy + math.Cos(ang)*(radius-0.015)
			lz := cz + math.Sin(ang)*(radius-0.015)
			mtwtkAddOrientedBox(b.rubber, [3]float64{wx, ly, lz}, mtwtkRotX(ang), width*0.76, 0.035, 0.075)
		}

		// Recessed steel wheel rim barrel.
		rimR := radius * 0.58
		mtwtkAddCylinder(b.chassis, [3]float64{wx - halfW*0.92, cy, cz}, [3]float64{wx + halfW*0.92, cy, cz}, rimR, rimR, segs, true, true)

		// Outer chrome rim lip & lug hub on the outward-facing tire.
		isOuter := !dual || (leftSide && idx == 0) || (!leftSide && idx == len(offsets)-1)
		if isOuter {
			outerX := wx + sideSign*(halfW*0.95)
			mtwtkAddCylinder(b.chrome, [3]float64{outerX - sideSign*0.03, cy, cz}, [3]float64{outerX + sideSign*0.02, cy, cz}, rimR*0.96, rimR*0.84, segs, true, true)
			mtwtkAddCylinder(b.chrome, [3]float64{outerX, cy, cz}, [3]float64{outerX + sideSign*0.07, cy, cz}, rimR*0.36, rimR*0.28, 12, true, true)
			// Lug nut ring.
			for j := 0; j < 6; j++ {
				ang := float64(j) * math.Pi / 3.0
				ny := cy + math.Cos(ang)*rimR*0.54
				nz := cz + math.Sin(ang)*rimR*0.54
				mtwtkAddBox(b.chrome, outerX+sideSign*0.03, ny, nz, 0.04, 0.032, 0.032)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Flatbed Hydraulic Rollback Car-Carrier Tow Truck
// -----------------------------------------------------------------------------

func mtwtkBuildRollback(cfg mtwtkNormalizedOpts, rng *mtwtkRNG, b *mtwtkBuckets) {
	sp := mtwtkCabSpec{
		cabWidth:       2.26,
		cabLen:         1.68,
		hoodLen:        1.12,
		cabBaseY:       0.98,
		cabHeight:      1.36,
		cabRearZ:       1.05,
		frameRearZ:     -3.55,
		frameFrontZ:    3.92,
		frameY:         0.80,
		wheelRadius:    0.50,
		wheelWidth:     0.28,
		frontAxleZ:     2.98,
		rearAxleZ:      -1.85,
		trackHalfX:     0.98,
		duallyRear:     true,
		exhaustStacks:  true,
		heavyPushGuard: true,
		lowProfileBar:  false,
	}

	mtwtkAddChassisAndWheels(b, sp, rng)
	mtwtkAddCab(b, sp, rng)

	// Under-bed side toolbox lockers (left & right between cab and rear wheels).
	lockerZ := -0.15
	lockerLen := 1.48
	for _, sign := range []float64{-1, 1} {
		lx := sign * (sp.cabWidth*0.5 - 0.18)
		mtwtkAddBox(b.body, lx, 0.72, lockerZ, 0.42, 0.50, lockerLen)
		// Recessed chrome locker door panel & T-latch.
		mtwtkAddBox(b.chrome, sign*(sp.cabWidth*0.5+0.035), 0.72, lockerZ, 0.03, 0.38, lockerLen*0.86)
		mtwtkAddBox(b.chassis, sign*(sp.cabWidth*0.5+0.055), 0.74, lockerZ, 0.025, 0.07, 0.14)
	}

	// Rear stationary under-bed taillight apron & tow hitch crossbeam.
	apronZ := -3.52
	mtwtkAddBox(b.chassis, 0, 0.78, apronZ, 2.24, 0.24, 0.16)
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.taillight, sign*0.86, 0.78, apronZ-0.09, 0.34, 0.11, 0.04)
		mtwtkAddBox(b.amber, sign*0.56, 0.78, apronZ-0.09, 0.14, 0.11, 0.04)
		mtwtkAddBox(b.headlight, sign*0.36, 0.78, apronZ-0.09, 0.12, 0.10, 0.04)
	}

	// Tilting & sliding flatbed car-carrier deck controlled by cfg.deploy [0, 1].
	deckW := 2.38
	deckLen := 4.78
	deckThick := 0.14
	pivotY := 1.04
	pivotZ := -3.10
	// Tilt angle in radians (positive RotX tilts rear -Z downward, front +Z upward).
	// Clamped so rear deck bevel stays safely above y = 0.04 at full deploy.
	tiltRad := cfg.deploy * 0.245
	slideBack := cfg.deploy * 0.92
	deckRot := mtwtkRotX(tiltRad)

	// Helper to map deck-local coordinates (lx, ly, lz) into world space.
	// Deck local: lz=0 at rear edge, lz=deckLen at front headache-rack edge, ly=0 at deck top surface.
	deckStartLocalZ := -0.45 - slideBack
	toWorld := func(lx, ly, lz float64) [3]float64 {
		rel := [3]float64{lx, ly, deckStartLocalZ + lz}
		r := mtwtkMat3Vec(deckRot, rel)
		return [3]float64{r[0], pivotY + r[1], pivotZ + r[2]}
	}

	// Main diamond-plate steel deck slab.
	mtwtkAddOrientedBox(b.deck, toWorld(0, -deckThick*0.5, deckLen*0.5), deckRot, deckW, deckThick, deckLen)

	// Under-deck longitudinal sub-frame beams.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddOrientedBox(b.chassis, toWorld(sign*0.52, -deckThick-0.07, deckLen*0.52), deckRot, 0.12, 0.14, deckLen*0.92)
	}

	// Raised side tie-down rub rails & stake pockets + safety accent stripe.
	for _, sign := range []float64{-1, 1} {
		rx := sign * (deckW*0.5 - 0.05)
		mtwtkAddOrientedBox(b.deck, toWorld(rx, 0.06, deckLen*0.52), deckRot, 0.10, 0.12, deckLen*0.94)
		mtwtkAddOrientedBox(b.accent, toWorld(sign*(deckW*0.5+0.008), -0.02, deckLen*0.52), deckRot, 0.02, 0.08, deckLen*0.90)
		// Tie-down stake pockets along rail.
		for k := 0; k < 6; k++ {
			tz := 0.55 + float64(k)*(deckLen-1.10)/5.0
			mtwtkAddOrientedBox(b.chassis, toWorld(sign*(deckW*0.5+0.015), 0.03, tz), deckRot, 0.04, 0.09, 0.12)
		}
		// Side amber marker LEDs along bed rail.
		for _, mz := range []float64{0.65, deckLen * 0.5, deckLen - 0.65} {
			mtwtkAddOrientedBox(b.amber, toWorld(sign*(deckW*0.5+0.018), -0.04, mz), deckRot, 0.025, 0.04, 0.10)
		}
	}

	// Deck surface longitudinal traction ribs.
	for _, rx := range []float64{-0.76, -0.38, 0.0, 0.38, 0.76} {
		mtwtkAddOrientedBox(b.chassis, toWorld(rx, 0.012, deckLen*0.48), deckRot, 0.04, 0.024, deckLen*0.86)
	}

	// Rear tapered approach ramp bevel.
	rampRot := mtwtkMat3Mul(deckRot, mtwtkRotX(0.22))
	mtwtkAddOrientedBox(b.deck, toWorld(0, -0.09, -0.16), rampRot, deckW*0.98, 0.08, 0.38)

	// Deck-mounted tubular steel headache rack / pylon at front of bed.
	rackZ := deckLen - 0.18
	rackH := 1.18
	for _, sign := range []float64{-1, 1} {
		// Outer upright posts.
		mtwtkAddCylinder(b.deck, toWorld(sign*0.96, 0.0, rackZ), toWorld(sign*0.84, rackH, rackZ), 0.055, 0.055, 10, true, true)
		// Rearward diagonal gusset braces.
		mtwtkAddCylinder(b.deck, toWorld(sign*0.96, 0.0, rackZ-0.55), toWorld(sign*0.87, rackH*0.76, rackZ), 0.042, 0.042, 10, true, true)
		// Work floodlights on headache rack shoulders.
		mtwtkAddOrientedBox(b.chassis, toWorld(sign*0.66, rackH+0.06, rackZ-0.02), deckRot, 0.18, 0.12, 0.10)
		mtwtkAddOrientedBox(b.headlight, toWorld(sign*0.66, rackH+0.06, rackZ-0.075), deckRot, 0.14, 0.08, 0.03)
	}
	// Top chrome crossbar & mid protective grate rails.
	mtwtkAddCylinder(b.chrome, toWorld(-0.88, rackH, rackZ), toWorld(0.88, rackH, rackZ), 0.052, 0.052, 10, true, true)
	mtwtkAddOrientedBox(b.deck, toWorld(0, rackH*0.58, rackZ), deckRot, 1.72, 0.08, 0.08)
	mtwtkAddOrientedBox(b.accent, toWorld(0, rackH*0.58, rackZ-0.045), deckRot, 1.44, 0.055, 0.02)
	// Rear-facing amber strobe pods on headache rack.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddOrientedBox(b.amber, toWorld(sign*0.30, rackH+0.05, rackZ-0.04), deckRot, 0.16, 0.07, 0.06)
	}

	// Deck-mounted hydraulic cable winch + coiled steel cable + tow hook.
	winchZ := rackZ - 0.36
	winchY := 0.22
	// Winch side stanchions & gearbox.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddOrientedBox(b.chassis, toWorld(sign*0.36, 0.14, winchZ), deckRot, 0.09, 0.28, 0.30)
	}
	mtwtkAddCylinder(b.chassis, toWorld(-0.32, winchY, winchZ), toWorld(0.32, winchY, winchZ), 0.13, 0.13, 14, true, true)
	// Coiled wire rope ribs on drum.
	for k := -2; k <= 2; k++ {
		mtwtkAddCylinder(b.deck, toWorld(float64(k)*0.09-0.03, winchY, winchZ), toWorld(float64(k)*0.09+0.03, winchY, winchZ), 0.142, 0.142, 12, false, false)
	}
	// Cable extending down the deck to a chrome tow hook.
	cableLen := 1.25 + cfg.deploy*1.55 + 0.15*rng.float64()
	hookStart := toWorld(0, 0.09, winchZ-0.12)
	hookEnd := toWorld(0, 0.05, winchZ-0.12-cableLen)
	mtwtkAddCylinder(b.chassis, hookStart, hookEnd, 0.016, 0.016, 8, true, true)
	mtwtkAddOrientedBox(b.chrome, hookEnd, deckRot, 0.11, 0.06, 0.18)

	// Twin under-bed hydraulic tilt cylinders connecting frame to tilting deck.
	for _, sign := range []float64{-1, 1} {
		basePt := [3]float64{sign * 0.40, sp.frameY + 0.04, -1.05}
		topPt := toWorld(sign*0.40, -deckThick-0.06, deckLen*0.58)
		midPt := mtwtkLerp3(basePt, topPt, 0.54)
		mtwtkAddCylinder(b.chassis, basePt, midPt, 0.065, 0.065, 10, true, true)
		mtwtkAddCylinder(b.chrome, midPt, topPt, 0.042, 0.042, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Classic Hook-and-Chain A-Frame Boom Breakdown Wrecker
// -----------------------------------------------------------------------------

func mtwtkBuildWrecker(cfg mtwtkNormalizedOpts, rng *mtwtkRNG, b *mtwtkBuckets) {
	sp := mtwtkCabSpec{
		cabWidth:       2.24,
		cabLen:         1.62,
		hoodLen:        1.18,
		cabBaseY:       0.96,
		cabHeight:      1.34,
		cabRearZ:       0.45,
		frameRearZ:     -2.85,
		frameFrontZ:    3.32,
		frameY:         0.78,
		wheelRadius:    0.50,
		wheelWidth:     0.28,
		frontAxleZ:     2.38,
		rearAxleZ:      -1.52,
		trackHalfX:     0.98,
		duallyRear:     true,
		exhaustStacks:  true,
		heavyPushGuard: true,
		lowProfileBar:  false,
	}

	mtwtkAddChassisAndWheels(b, sp, rng)
	mtwtkAddCab(b, sp, rng)

	// Rear wrecker utility body: twin tall side tool compartments + center floor bed.
	bodyFrontZ := 0.25
	bodyRearZ := -2.80
	bodyLen := bodyFrontZ - bodyRearZ
	bodyMidZ := 0.5 * (bodyFrontZ + bodyRearZ)
	bedW := 2.34

	// Diamond-plate center bed deck floor.
	mtwtkAddBox(b.deck, 0, 0.96, bodyMidZ, 1.38, 0.12, bodyLen)

	// Left & right side equipment locker bodies with fender steps.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (bedW*0.5 - 0.28)
		// Main lower/upper side compartment.
		mtwtkAddBox(b.body, sx, 1.24, bodyMidZ, 0.54, 0.86, bodyLen)
		// Top diamond-plate tread cap on toolboxes.
		mtwtkAddBox(b.deck, sx, 1.69, bodyMidZ, 0.56, 0.05, bodyLen*0.98)
		// Three recessed chrome locker doors along each side.
		for k := 0; k < 3; k++ {
			dz := bodyRearZ + 0.52 + float64(k)*(bodyLen-1.04)/2.0
			mtwtkAddBox(b.chrome, sign*(bedW*0.5+0.015), 1.24, dz, 0.03, 0.58, 0.72)
			mtwtkAddBox(b.chassis, sign*(bedW*0.5+0.035), 1.26, dz, 0.025, 0.07, 0.12)
		}
		// Side safety stripe.
		mtwtkAddBox(b.accent, sign*(bedW*0.5+0.01), 0.90, bodyMidZ, 0.02, 0.09, bodyLen*0.94)
		// Rear side fender step plate.
		mtwtkAddBox(b.deck, sign*(bedW*0.5+0.08), 0.74, bodyRearZ+0.35, 0.18, 0.06, 0.55)
	}

	// Heavy rear steel bumper apron with recessed taillights & recovery D-rings.
	mtwtkAddBox(b.chassis, 0, 0.86, bodyRearZ-0.12, bedW*1.02, 0.34, 0.22)
	mtwtkAddBox(b.accent, 0, 0.74, bodyRearZ-0.235, bedW*0.90, 0.07, 0.02)
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.taillight, sign*0.86, 0.92, bodyRearZ-0.235, 0.30, 0.12, 0.035)
		mtwtkAddBox(b.amber, sign*0.58, 0.92, bodyRearZ-0.235, 0.14, 0.12, 0.035)
		mtwtkAddBox(b.chrome, sign*0.34, 0.84, bodyRearZ-0.26, 0.09, 0.11, 0.09)
	}

	// Heavy welded A-frame pylon / gantry mast behind cab.
	mastZ := bodyFrontZ - 0.38
	mastTopY := 2.48
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.body, sign*0.62, 1.72, mastZ, 0.18, 1.48, 0.26)
		mtwtkAddBox(b.accent, sign*0.62, 2.05, mastZ-0.14, 0.16, 0.38, 0.02)
	}
	mtwtkAddBox(b.deck, 0, mastTopY, mastZ, 1.50, 0.16, 0.28)
	// Rear-facing work floodlights & amber strobes atop gantry.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.chassis, sign*0.54, mastTopY+0.14, mastZ-0.04, 0.18, 0.14, 0.12)
		mtwtkAddBox(b.headlight, sign*0.54, mastTopY+0.14, mastZ-0.11, 0.14, 0.10, 0.03)
		mtwtkAddCylinder(b.amber, [3]float64{sign * 0.22, mastTopY + 0.08, mastZ}, [3]float64{sign * 0.22, mastTopY + 0.22, mastZ}, 0.065, 0.055, 12, true, true)
	}

	// Dual hydraulic winch drums at base of gantry.
	winchY := 1.24
	winchZ := mastZ - 0.34
	mtwtkAddCylinder(b.chassis, [3]float64{-0.48, winchY, winchZ}, [3]float64{0.48, winchY, winchZ}, 0.15, 0.15, 14, true, true)
	for _, wx := range []float64{-0.26, 0.26} {
		mtwtkAddCylinder(b.deck, [3]float64{wx - 0.14, winchY, winchZ}, [3]float64{wx + 0.14, winchY, winchZ}, 0.165, 0.165, 14, true, true)
	}

	// Twin diagonal A-frame boom spars extending upward & rearward.
	// Deploy [0, 1] elevates boom angle & lowers the hanging tow hook/sling.
	boomTipY := 2.66 + cfg.deploy*0.44
	boomTipZ := bodyRearZ - 0.56 - cfg.deploy*0.28
	for _, sign := range []float64{-1, 1} {
		basePt := [3]float64{sign * 0.54, 1.12, mastZ - 0.20}
		tipPt := [3]float64{sign * 0.14, boomTipY, boomTipZ}
		mtwtkAddCylinder(b.body, basePt, tipPt, 0.088, 0.068, 10, true, true)
		// Upper tension tie-rod from gantry top to boom tip.
		mtwtkAddCylinder(b.chassis, [3]float64{sign * 0.56, mastTopY - 0.04, mastZ - 0.06}, tipPt, 0.042, 0.042, 8, true, true)
		// Hydraulic boom elevation ram from rear deck to mid-boom.
		ramBase := [3]float64{sign * 0.44, 1.04, bodyRearZ + 0.62}
		ramTop := mtwtkLerp3(basePt, tipPt, 0.58)
		ramMid := mtwtkLerp3(ramBase, ramTop, 0.52)
		mtwtkAddCylinder(b.chassis, ramBase, ramMid, 0.062, 0.062, 10, true, true)
		mtwtkAddCylinder(b.chrome, ramMid, ramTop, 0.040, 0.040, 10, true, true)
	}

	// Crosshead sheave block & chrome pulley wheel at boom tip.
	mtwtkAddBox(b.chassis, 0, boomTipY, boomTipZ, 0.42, 0.24, 0.28)
	mtwtkAddCylinder(b.chrome, [3]float64{-0.12, boomTipY - 0.06, boomTipZ - 0.06}, [3]float64{0.12, boomTipY - 0.06, boomTipZ - 0.06}, 0.12, 0.12, 14, true, true)

	// Main steel tow cable running from winch drum over boom sheave, hanging down to J-hook & tow sling.
	mtwtkAddCylinder(b.chassis, [3]float64{0, winchY + 0.12, winchZ}, [3]float64{0, boomTipY + 0.06, boomTipZ}, 0.018, 0.018, 8, true, true)

	hookDrop := 0.85 + cfg.deploy*1.15
	hookY := math.Max(0.42, boomTipY-0.12-hookDrop)
	mtwtkAddCylinder(b.chassis, [3]float64{0, boomTipY - 0.10, boomTipZ - 0.08}, [3]float64{0, hookY + 0.18, boomTipZ - 0.08}, 0.018, 0.018, 8, true, true)

	// Heavy chrome tow hook assembly & rubber-padded sling spreader bar.
	mtwtkAddBox(b.chassis, 0, hookY+0.12, boomTipZ-0.08, 0.16, 0.18, 0.12)
	mtwtkAddCylinder(b.chrome, [3]float64{0, hookY + 0.04, boomTipZ - 0.08}, [3]float64{0, hookY - 0.14, boomTipZ - 0.08}, 0.032, 0.028, 10, true, true)
	mtwtkAddCylinder(b.chrome, [3]float64{0, hookY - 0.14, boomTipZ - 0.08}, [3]float64{0, hookY - 0.12, boomTipZ - 0.24}, 0.028, 0.024, 10, true, true)

	// Classic rubber-padded tow sling bar suspended behind rear bumper.
	slingY := math.Max(0.32, hookY-0.04)
	slingZ := boomTipZ - 0.08
	mtwtkAddBox(b.rubber, 0, slingY, slingZ, 1.32, 0.12, 0.10)
	mtwtkAddBox(b.accent, 0, slingY, slingZ-0.055, 1.18, 0.05, 0.02)
	// Twin chains from hook block to sling bar ends.
	for _, sign := range []float64{-1, 1} {
		mtwtkAddCylinder(b.chrome, [3]float64{0, hookY + 0.10, slingZ}, [3]float64{sign * 0.58, slingY + 0.05, slingZ}, 0.016, 0.016, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Compact Urban Pickup-Chassis Wheel-Lift Repo Tow Truck
// -----------------------------------------------------------------------------

func mtwtkBuildWheelLift(cfg mtwtkNormalizedOpts, rng *mtwtkRNG, b *mtwtkBuckets) {
	sp := mtwtkCabSpec{
		cabWidth:       2.06,
		cabLen:         1.52,
		hoodLen:        1.14,
		cabBaseY:       0.76,
		cabHeight:      1.22,
		cabRearZ:       0.25,
		frameRearZ:     -2.42,
		frameFrontZ:    2.96,
		frameY:         0.62,
		wheelRadius:    0.42,
		wheelWidth:     0.25,
		frontAxleZ:     2.12,
		rearAxleZ:      -1.36,
		trackHalfX:     0.90,
		duallyRear:     false,
		exhaustStacks:  false,
		heavyPushGuard: false,
		lowProfileBar:  true,
	}

	mtwtkAddChassisAndWheels(b, sp, rng)
	mtwtkAddCab(b, sp, rng)

	// Sleek low-profile sloped repo utility body behind pickup cab.
	bodyFrontZ := 0.14
	bodyRearZ := -2.38
	bodyLen := bodyFrontZ - bodyRearZ
	bodyMidZ := 0.5 * (bodyFrontZ + bodyRearZ)
	bodyW := 2.12

	// Lower bed floor & sloped aerodynamic side tool fenders.
	mtwtkAddBox(b.deck, 0, 0.78, bodyMidZ, 1.24, 0.10, bodyLen)
	for _, sign := range []float64{-1, 1} {
		sx := sign * (bodyW*0.5 - 0.24)
		mtwtkAddBox(b.body, sx, 1.04, bodyMidZ, 0.46, 0.62, bodyLen)
		// Sloped upper aero fairing tapering from cab roof line down to rear.
		mtwtkAddOrientedBox(b.body, [3]float64{sx, 1.48, bodyMidZ + 0.28}, mtwtkRotX(0.32), 0.42, 0.26, bodyLen*0.66)
		// Flush side locker doors & handles.
		for k := 0; k < 2; k++ {
			dz := bodyRearZ + 0.64 + float64(k)*1.16
			mtwtkAddBox(b.chrome, sign*(bodyW*0.5+0.012), 1.04, dz, 0.025, 0.42, 0.88)
			mtwtkAddBox(b.chassis, sign*(bodyW*0.5+0.03), 1.08, dz, 0.02, 0.055, 0.11)
		}
		// High-vis accent stripe along utility body.
		mtwtkAddBox(b.accent, sign*(bodyW*0.5+0.008), 0.78, bodyMidZ, 0.018, 0.075, bodyLen*0.92)
	}

	// Compact headache bar behind pickup rear window with rear-facing repo work floodlights.
	barZ := bodyFrontZ - 0.14
	for _, sign := range []float64{-1, 1} {
		mtwtkAddCylinder(b.chassis, [3]float64{sign * 0.78, 1.32, barZ}, [3]float64{sign * 0.70, 1.98, barZ}, 0.04, 0.04, 8, true, true)
		mtwtkAddBox(b.chassis, sign*0.48, 2.02, barZ-0.03, 0.16, 0.10, 0.09)
		mtwtkAddBox(b.headlight, sign*0.48, 2.02, barZ-0.08, 0.12, 0.07, 0.025)
	}
	mtwtkAddCylinder(b.chrome, [3]float64{-0.72, 1.98, barZ}, [3]float64{0.72, 1.98, barZ}, 0.038, 0.038, 10, true, true)

	// Rear tailgate apron with recessed taillight clusters & wheel-lift cutout.
	mtwtkAddBox(b.body, 0, 1.08, bodyRearZ-0.04, bodyW*0.98, 0.34, 0.12)
	mtwtkAddBox(b.chassis, 0, 0.74, bodyRearZ-0.08, bodyW*0.98, 0.22, 0.16)
	for _, sign := range []float64{-1, 1} {
		mtwtkAddBox(b.taillight, sign*0.82, 1.08, bodyRearZ-0.105, 0.28, 0.13, 0.03)
		mtwtkAddBox(b.amber, sign*0.82, 0.96, bodyRearZ-0.105, 0.28, 0.06, 0.03)
	}

	// Rear hydraulic under-lift T-bar stinger controlled by cfg.deploy [0, 1].
	// Pivot hinge sits under the rear apron.
	hingeY := 0.64
	hingeZ := bodyRearZ + 0.12

	// At deploy=0: boom angled slightly upward (stowed) and retracted.
	// At deploy=1: boom lowered toward ground, telescoping stinger extended rearward, L-arms swung out.
	boomPitch := -0.34 + cfg.deploy*0.58 // positive RotX tilts -Z end downward
	outerLen := 0.88
	extendLen := 0.28 + cfg.deploy*0.86
	boomRot := mtwtkRotX(boomPitch)

	stingerPoint := func(lx, ly, lz float64) [3]float64 {
		r := mtwtkMat3Vec(boomRot, [3]float64{lx, ly, -lz})
		return [3]float64{r[0], math.Max(0.10, hingeY+r[1]), hingeZ + r[2]}
	}

	// Outer hydraulic stinger boom sleeve.
	mtwtkAddOrientedBox(b.chassis, stingerPoint(0, 0, outerLen*0.5), boomRot, 0.24, 0.18, outerLen)

	// Inner telescoping chrome/steel stinger tube.
	innerMid := outerLen + extendLen*0.5 - 0.10
	mtwtkAddOrientedBox(b.deck, stingerPoint(0, 0, innerMid), boomRot, 0.17, 0.13, extendLen+0.20)

	// Hydraulic lift cylinder connecting rear bed mount to outer stinger boom.
	cylBase := [3]float64{0, 1.08, bodyRearZ + 0.42}
	cylTop := stingerPoint(0, 0.10, outerLen*0.62)
	cylMid := mtwtkLerp3(cylBase, cylTop, 0.54)
	mtwtkAddCylinder(b.chassis, cylBase, cylMid, 0.055, 0.055, 10, true, true)
	mtwtkAddCylinder(b.chrome, cylMid, cylTop, 0.036, 0.036, 10, true, true)

	// Transverse T-bar wheel-lift crossbar at the tip of the stinger.
	tipZ := outerLen + extendLen
	tipPt := stingerPoint(0, 0, tipZ)
	tbarW := 1.72 + cfg.deploy*0.18
	mtwtkAddBox(b.chassis, tipPt[0], tipPt[1], tipPt[2], tbarW, 0.11, 0.14)
	mtwtkAddBox(b.accent, tipPt[0], tipPt[1]+0.06, tipPt[2], tbarW*0.88, 0.025, 0.10)

	// Left & right L-arm wheel-cradle scoops that swing rearward as deploy increases.
	lArmLen := 0.46 + cfg.deploy*0.14
	lArmYaw := (1.0 - cfg.deploy) * 0.72 // folded inward when stowed, straight back when deployed
	for _, sign := range []float64{-1, 1} {
		armRot := mtwtkRotY(sign * lArmYaw)
		endOff := mtwtkMat3Vec(armRot, [3]float64{0, 0, -lArmLen * 0.5})
		armCenter := [3]float64{
			sign*(tbarW*0.5-0.08) + endOff[0],
			math.Max(0.08, tipPt[1]-0.01),
			tipPt[2] + endOff[2],
		}
		mtwtkAddOrientedBox(b.chassis, armCenter, armRot, 0.09, 0.08, lArmLen)
		// High-vis yellow/accent wheel-retainer scoop tip.
		scoopOff := mtwtkMat3Vec(armRot, [3]float64{-sign * 0.08, 0, -lArmLen + 0.05})
		scoopCenter := [3]float64{
			sign*(tbarW*0.5-0.08) + scoopOff[0],
			math.Max(0.08, tipPt[1]-0.01),
			tipPt[2] + scoopOff[2],
		}
		mtwtkAddOrientedBox(b.accent, scoopCenter, armRot, 0.22, 0.08, 0.08)
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives (box, oriented box, arbitrary-axis cylinder)
// -----------------------------------------------------------------------------

func mtwtkAddBox(m *mtwtkSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mtwtkAddOrientedBox(m, [3]float64{cx, cy, cz}, mtwtkMat3Identity(), sx, sy, sz)
}

func mtwtkAddOrientedBox(m *mtwtkSubmesh, center [3]float64, rot mtwtkMat3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		r := mtwtkMat3Vec(rot, [3]float64{lx, ly, lz})
		return [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	// +X
	m.addFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), sz, sy)
	// -X
	m.addFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), sz, sy)
	// +Y
	m.addFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), sx, sz)
	// -Y
	m.addFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), sx, sz)
	// +Z
	m.addFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), sx, sy)
	// -Z
	m.addFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), sx, sy)
}

func mtwtkAddCylinder(m *mtwtkSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mtwtkCross3(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = mtwtkNormalize3(ux, uy, uz)
	vx, vy, vz := mtwtkCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mtwtkNormalize3(vx, vy, vz)

	slope := (r0 - r1) / length
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		nx, ny, nz := mtwtkNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, u, 0)
		m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, u, length)
	}
	for i := 0; i < segs; i++ {
		a0 := baseIdx + uint32(i*2)
		a1 := a0 + 1
		b0 := baseIdx + uint32((i+1)*2)
		b1 := b0 + 1
		m.addTri(a0, b0, b1)
		m.addTri(a0, b1, a1)
	}

	if cap0 && r0 > 1e-6 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ca*ux + sa*vx
			ry := ca*uy + sa*vy
			rz := ca*uz + sa*vz
			m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color & file helpers
// -----------------------------------------------------------------------------

type mtwtkMat3 [9]float64

func mtwtkMat3Identity() mtwtkMat3 {
	return mtwtkMat3{1, 0, 0, 0, 1, 0, 0, 0, 1}
}

func mtwtkRotX(a float64) mtwtkMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return mtwtkMat3{1, 0, 0, 0, c, -s, 0, s, c}
}

func mtwtkRotY(a float64) mtwtkMat3 {
	c, s := math.Cos(a), math.Sin(a)
	return mtwtkMat3{c, 0, s, 0, 1, 0, -s, 0, c}
}

func mtwtkMat3Mul(a, b mtwtkMat3) mtwtkMat3 {
	var out mtwtkMat3
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			out[r*3+c] = a[r*3+0]*b[0*3+c] + a[r*3+1]*b[1*3+c] + a[r*3+2]*b[2*3+c]
		}
	}
	return out
}

func mtwtkMat3Vec(m mtwtkMat3, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func mtwtkLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mtwtkCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mtwtkNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !mtwtkIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtwtkTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx, ny, nz := mtwtkCross3(ux, uy, uz, vx, vy, vz)
	return mtwtkNormalize3(nx, ny, nz)
}

func mtwtkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtwtkRound4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func mtwtkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtwtkRound4(v[0]), mtwtkRound4(v[1]), mtwtkRound4(v[2])}
}

type mtwtkRNG struct {
	state uint64
}

func mtwtkNewRNG(seed int64) *mtwtkRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtwtkRNG{state: s}
}

func (r *mtwtkRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtwtkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtwtkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtwtkParseHexLinear(hex string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected 6-digit hex color, got %q", hex)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", hex, err)
	}
	r := mtwtkSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mtwtkSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mtwtkSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mtwtkMustHexLinear(hex string) [3]float64 {
	rgb, err := mtwtkParseHexLinear(hex)
	if err != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return rgb
}

func mtwtkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtowtruck-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
