package meshsu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshsurfboardCommand = &clikit.Command{
	Name:    "meshsurfboard",
	Summary: "Generate procedural surfboard, longboard, swallowtail fish, paddleboard (SUP), windsurfer, and beach rack GLBs",
	Define:  msrfDefine,
}

const (
	msrfDefaultPreset = "shortboard"
	msrfDefaultScale  = 1.0
	msrfDefaultFins   = 3
	msrfDefaultBoards = 4
	msrfDefaultStripe = "classic"
	msrfDefaultSeed   = int64(1)

	msrfMinFins   = 1
	msrfMaxFins   = 4
	msrfMinBoards = 2
	msrfMaxBoards = 6
)

type msrfOptions struct {
	Preset       string
	Scale        float64
	Fins         int
	FinsExplicit bool
	Boards       int
	Stand        bool
	Stripe       string
	Seed         int64
}

type msrfReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Fins      int        `json:"fins"`
	Boards    int        `json:"boards"`
	Stand     bool       `json:"stand"`
	Stripe    string     `json:"stripe"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msrfResult struct {
	clikit.Result
	msrfReport
}

func msrfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		fins    int
		boards  int
		stand   bool
		stripe  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msrfDefaultPreset, "surfboard `style`: shortboard, longboard, fish, sup, windsurf, or rack; kiln gen mesh surfboardrack is the full version of rack")
	fs.Float64Var(&scale, "scale", msrfDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.IntVar(&fins, "fins", msrfDefaultFins, "number of skeg `fins` (1, 2, 3, or 4; style default used when omitted)")
	fs.IntVar(&boards, "boards", msrfDefaultBoards, "number of upright `boards` for the rack style (2..6)")
	fs.BoolVar(&stand, "stand", false, "include an upright wooden display stand")
	fs.StringVar(&stripe, "stripe", msrfDefaultStripe, "board color and `stripe` theme: classic, tropical, wood, neon, or vintage")
	fs.Int64Var(&seed, "seed", msrfDefaultSeed, "deterministic PRNG `seed` for board and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh surfboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh surfboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "shortboard", "longboard", "fish", "sup", "windsurf", "rack":
		default:
			return clikit.Usagef("-style must be shortboard, longboard, fish, sup, windsurf, or rack, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if fins < msrfMinFins || fins > msrfMaxFins {
			return clikit.Usagef("-fins must be in [%d, %d], got %d", msrfMinFins, msrfMaxFins, fins)
		}
		if boards < msrfMinBoards || boards > msrfMaxBoards {
			return clikit.Usagef("-boards must be in [%d, %d], got %d", msrfMinBoards, msrfMaxBoards, boards)
		}

		stripe = strings.ToLower(strings.TrimSpace(stripe))
		switch stripe {
		case "classic", "tropical", "wood", "neon", "vintage":
		default:
			return clikit.Usagef("-stripe must be classic, tropical, wood, neon, or vintage, got %q", stripe)
		}

		finsExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "fins" {
				finsExplicit = true
			}
		})

		opts := msrfOptions{
			Preset:       preset,
			Scale:        scale,
			Fins:         fins,
			FinsExplicit: finsExplicit,
			Boards:       boards,
			Stand:        stand,
			Stripe:       stripe,
			Seed:         seed,
		}

		rep, err := msrfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msrfResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsurfboard"},
			msrfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, stripe=%s, fins=%d, boards=%d, stand=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Stripe, rep.Fins, rep.Boards, rep.Stand, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// msrfPalette defines linear RGB colors for each stripe theme.
type msrfPalette struct {
	hull        [3]float64
	stripe      [3]float64
	pad         [3]float64
	fin         [3]float64
	wood        [3]float64
	sail        [3]float64
	carbon      [3]float64
	stripeWood  bool
	stripeStyle int // 0=center stringer, 1=twin bands, 2=nose/tail block, 3=chevron
}

func msrfThemePalette(stripe string) msrfPalette {
	switch stripe {
	case "tropical":
		return msrfPalette{
			hull:        msrfHexRGB(0x28, 0xb8, 0xc8),
			stripe:      msrfHexRGB(0xff, 0x6b, 0x4a),
			pad:         msrfHexRGB(0x1e, 0x24, 0x2b),
			fin:         msrfHexRGB(0xf2, 0xc9, 0x4c),
			wood:        msrfHexRGB(0xb8, 0x93, 0x64),
			sail:        msrfHexRGB(0xff, 0xa8, 0x3b),
			carbon:      msrfHexRGB(0x1c, 0x20, 0x26),
			stripeStyle: 2,
		}
	case "wood":
		return msrfPalette{
			hull:        msrfHexRGB(0xc8, 0x98, 0x5c),
			stripe:      msrfHexRGB(0x52, 0x32, 0x1a),
			pad:         msrfHexRGB(0x22, 0x1e, 0x1a),
			fin:         msrfHexRGB(0x3a, 0x24, 0x14),
			wood:        msrfHexRGB(0xa6, 0x80, 0x54),
			sail:        msrfHexRGB(0xe8, 0xd8, 0xb8),
			carbon:      msrfHexRGB(0x24, 0x22, 0x20),
			stripeWood:  true,
			stripeStyle: 0,
		}
	case "neon":
		return msrfPalette{
			hull:        msrfHexRGB(0xf2, 0xf5, 0xf8),
			stripe:      msrfHexRGB(0xd6, 0xff, 0x26),
			pad:         msrfHexRGB(0x16, 0x18, 0x1e),
			fin:         msrfHexRGB(0xff, 0x2e, 0x88),
			wood:        msrfHexRGB(0xb4, 0x98, 0x72),
			sail:        msrfHexRGB(0x38, 0xf2, 0xd4),
			carbon:      msrfHexRGB(0x18, 0x1a, 0x20),
			stripeStyle: 3,
		}
	case "vintage":
		return msrfPalette{
			hull:        msrfHexRGB(0xf0, 0xe4, 0xc8),
			stripe:      msrfHexRGB(0xc4, 0x46, 0x30),
			pad:         msrfHexRGB(0x2c, 0x28, 0x24),
			fin:         msrfHexRGB(0x9a, 0x36, 0x26),
			wood:        msrfHexRGB(0x9c, 0x7c, 0x56),
			sail:        msrfHexRGB(0xe6, 0x9c, 0x46),
			carbon:      msrfHexRGB(0x28, 0x28, 0x2a),
			stripeStyle: 1,
		}
	default: // classic
		return msrfPalette{
			hull:        msrfHexRGB(0xf4, 0xf6, 0xf8),
			stripe:      msrfHexRGB(0x1c, 0x5c, 0x9e),
			pad:         msrfHexRGB(0x1b, 0x1e, 0x22),
			fin:         msrfHexRGB(0x22, 0x26, 0x2c),
			wood:        msrfHexRGB(0xb2, 0x8f, 0x62),
			sail:        msrfHexRGB(0x4a, 0xa8, 0xe8),
			carbon:      msrfHexRGB(0x1e, 0x20, 0x24),
			stripeStyle: 0,
		}
	}
}

func msrfHexRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		msrfSRGBToLinear(float64(r) / 255.0),
		msrfSRGBToLinear(float64(g) / 255.0),
		msrfSRGBToLinear(float64(b) / 255.0),
	}
}

func msrfSRGBToLinear(c float64) float64 {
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

// msrfMatSet holds the submesh accumulators for each material slot.
type msrfMatSet struct {
	hull   *msrfSubmesh
	stripe *msrfSubmesh
	pad    *msrfSubmesh
	fin    *msrfSubmesh
	wood   *msrfSubmesh
	sail   *msrfSubmesh
	carbon *msrfSubmesh
}

func msrfNewMatSet() *msrfMatSet {
	return &msrfMatSet{
		hull:   &msrfSubmesh{},
		stripe: &msrfSubmesh{},
		pad:    &msrfSubmesh{},
		fin:    &msrfSubmesh{},
		wood:   &msrfSubmesh{},
		sail:   &msrfSubmesh{},
		carbon: &msrfSubmesh{},
	}
}

func (m *msrfMatSet) all() []*msrfSubmesh {
	return []*msrfSubmesh{m.hull, m.stripe, m.pad, m.fin, m.wood, m.sail, m.carbon}
}

// msrfTransform represents a rigid-body placement (translation + Euler XYZ in radians).
type msrfTransform struct {
	pos [3]float64
	rx  float64
	ry  float64
	rz  float64
}

func (t msrfTransform) applyPoint(p [3]float64) [3]float64 {
	v := t.applyDir(p)
	return [3]float64{v[0] + t.pos[0], v[1] + t.pos[1], v[2] + t.pos[2]}
}

func (t msrfTransform) applyDir(v [3]float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if t.rx != 0 {
		c, s := math.Cos(t.rx), math.Sin(t.rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if t.ry != 0 {
		c, s := math.Cos(t.ry), math.Sin(t.ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if t.rz != 0 {
		c, s := math.Cos(t.rz), math.Sin(t.rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

// msrfBoardSpec defines parametric dimensions and shaping for a surfboard variant.
type msrfBoardSpec struct {
	kind          string // shortboard, longboard, fish, sup, windsurf
	length        float64
	maxWidth      float64
	thickness     float64
	noseRocker    float64
	tailRocker    float64
	swallowNotch  float64 // depth of swallowtail V-notch (meters)
	railConcave   float64 // bottom concave depth
	fins          int
	stripeStyle   int
	hasTraction   bool
	hasFullPad    bool
	hasBungee     bool
	hasFootstraps bool
}

func msrfDefaultFinsForPreset(preset string) int {
	switch preset {
	case "longboard", "sup", "windsurf":
		return 1
	case "fish":
		return 2
	default:
		return 3
	}
}

func msrfSpecForKind(kind string, fins int, stripeStyle int) msrfBoardSpec {
	switch kind {
	case "longboard":
		return msrfBoardSpec{
			kind:        "longboard",
			length:      2.74,
			maxWidth:    0.58,
			thickness:   0.076,
			noseRocker:  0.11,
			tailRocker:  0.045,
			railConcave: 0.004,
			fins:        fins,
			stripeStyle: stripeStyle,
			hasTraction: false,
		}
	case "fish":
		return msrfBoardSpec{
			kind:         "fish",
			length:       1.73,
			maxWidth:     0.55,
			thickness:    0.068,
			noseRocker:   0.10,
			tailRocker:   0.035,
			swallowNotch: 0.13,
			railConcave:  0.008,
			fins:         fins,
			stripeStyle:  stripeStyle,
			hasTraction:  true,
		}
	case "sup":
		return msrfBoardSpec{
			kind:        "sup",
			length:      3.15,
			maxWidth:    0.82,
			thickness:   0.125,
			noseRocker:  0.12,
			tailRocker:  0.03,
			railConcave: 0.003,
			fins:        fins,
			stripeStyle: stripeStyle,
			hasFullPad:  true,
			hasBungee:   true,
		}
	case "windsurf":
		return msrfBoardSpec{
			kind:          "windsurf",
			length:        2.45,
			maxWidth:      0.68,
			thickness:     0.105,
			noseRocker:    0.13,
			tailRocker:    0.025,
			railConcave:   0.006,
			fins:          fins,
			stripeStyle:   stripeStyle,
			hasFullPad:    true,
			hasFootstraps: true,
		}
	default: // shortboard
		return msrfBoardSpec{
			kind:        "shortboard",
			length:      1.88,
			maxWidth:    0.49,
			thickness:   0.060,
			noseRocker:  0.14,
			tailRocker:  0.055,
			railConcave: 0.009,
			fins:        fins,
			stripeStyle: stripeStyle,
			hasTraction: true,
		}
	}
}

func msrfBuild(opts msrfOptions) (*scenemodel.Built, msrfReport, error) {
	fins := opts.Fins
	if !opts.FinsExplicit {
		fins = msrfDefaultFinsForPreset(opts.Preset)
	}
	pal := msrfThemePalette(opts.Stripe)
	rng := msrfNewRNG(opts.Seed)
	mats := msrfNewMatSet()

	boardCount := 1
	if opts.Preset == "rack" {
		boardCount = opts.Boards
		msrfBuildRack(mats, opts.Boards, fins, opts.FinsExplicit, pal.stripeStyle, rng)
	} else {
		spec := msrfSpecForKind(opts.Preset, fins, pal.stripeStyle)
		boardXform := msrfTransform{}
		if opts.Stand {
			// Tilt board upright into display stand: nose pointing +Y, deck facing +Z.
			// Local board has +Z toward nose, +Y toward deck.
			// Rotating -78 deg around X maps +Z (nose) -> +Y (up) and +Y (deck) -> +Z (forward).
			boardXform = msrfTransform{
				pos: [3]float64{0, spec.length*0.5 + 0.08, 0},
				rx:  -78.0 * math.Pi / 180.0,
			}
		}

		msrfAddBoard(mats, spec, boardXform)

		switch opts.Preset {
		case "sup":
			msrfAddSUPPaddle(mats, spec, boardXform, opts.Stand, rng)
		case "windsurf":
			msrfAddWindsurfRig(mats, spec, boardXform)
		}

		if opts.Stand {
			msrfAddDisplayStand(mats, spec)
		}
	}

	// Apply uniform scale and ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].X *= float32(opts.Scale)
			sub.positions[i].Y *= float32(opts.Scale)
			sub.positions[i].Z *= float32(opts.Scale)
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	stripeRough := float32(0.16)
	stripeClearcoat := float32(0.85)
	if pal.stripeWood {
		stripeRough = 0.42
		stripeClearcoat = 0.35
	}

	type matDef struct {
		sub *msrfSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name: "surfboard_hull",
				BaseColor: math3d.Vec4{
					X: float32(pal.hull[0]),
					Y: float32(pal.hull[1]),
					Z: float32(pal.hull[2]),
					W: 1.0,
				},
				Roughness:          0.14,
				Metallic:           0.02,
				Clearcoat:          0.90,
				ClearcoatRoughness: 0.08,
			},
		},
		{
			sub: mats.stripe,
			mat: scenemodel.Material{
				Name: "surfboard_stripe",
				BaseColor: math3d.Vec4{
					X: float32(pal.stripe[0]),
					Y: float32(pal.stripe[1]),
					Z: float32(pal.stripe[2]),
					W: 1.0,
				},
				Roughness:          stripeRough,
				Metallic:           0.04,
				Clearcoat:          stripeClearcoat,
				ClearcoatRoughness: 0.12,
			},
		},
		{
			sub: mats.pad,
			mat: scenemodel.Material{
				Name: "surfboard_pad",
				BaseColor: math3d.Vec4{
					X: float32(pal.pad[0]),
					Y: float32(pal.pad[1]),
					Z: float32(pal.pad[2]),
					W: 1.0,
				},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.fin,
			mat: scenemodel.Material{
				Name:        "surfboard_fin",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(pal.fin[0]),
					Y: float32(pal.fin[1]),
					Z: float32(pal.fin[2]),
					W: 1.0,
				},
				Roughness: 0.28,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name: "surfboard_wood",
				BaseColor: math3d.Vec4{
					X: float32(pal.wood[0]),
					Y: float32(pal.wood[1]),
					Z: float32(pal.wood[2]),
					W: 1.0,
				},
				Roughness: 0.72,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.sail,
			mat: scenemodel.Material{
				Name: "surfboard_sail",
				BaseColor: math3d.Vec4{
					X: float32(pal.sail[0]),
					Y: float32(pal.sail[1]),
					Z: float32(pal.sail[2]),
					W: 0.62,
				},
				Roughness:          0.18,
				Metallic:           0.05,
				Clearcoat:          0.60,
				ClearcoatRoughness: 0.12,
				AlphaMode:          render3d.AlphaBlend,
				DoubleSided:        true,
			},
		},
		{
			sub: mats.carbon,
			mat: scenemodel.Material{
				Name: "surfboard_carbon",
				BaseColor: math3d.Vec4{
					X: float32(pal.carbon[0]),
					Y: float32(pal.carbon[1]),
					Z: float32(pal.carbon[2]),
					W: 1.0,
				},
				Roughness: 0.35,
				Metallic:  0.45,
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
	node := scene3d.NewNode("surfboard")
	if err := root.AddChild(node); err != nil {
		return nil, msrfReport{}, fmt.Errorf("gen mesh surfboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"surfboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "surfboard",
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

	rep := msrfReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Fins:      fins,
		Boards:    boardCount,
		Stand:     opts.Stand,
		Stripe:    opts.Stripe,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: msrfCleanVec3(bMin),
		BoundsMax: msrfCleanVec3(bMax),
	}
	return built, rep, nil
}

func msrfWriteGLB(outPath string, opts msrfOptions) (msrfReport, error) {
	built, rep, err := msrfBuild(opts)
	if err != nil {
		return msrfReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msrfReport{}, fmt.Errorf("gen mesh surfboard: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msrfReport{}, fmt.Errorf("gen mesh surfboard: mkdir: %w", err)
	}
	if err := msrfWriteFileAtomic(outPath, glbBytes); err != nil {
		return msrfReport{}, fmt.Errorf("gen mesh surfboard: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// msrfPlanformHalfWidth returns half-width at normalized length parameter t in [0, 1] (0=tail, 1=nose).
func msrfPlanformHalfWidth(spec msrfBoardSpec, t float64) float64 {
	t = msrfClamp(t, 0, 1)
	hw := spec.maxWidth * 0.5
	switch spec.kind {
	case "longboard":
		// Classic Mal longboard: wide rounded nose and gently tapered tail.
		if t < 0.15 {
			u := t / 0.15
			return hw * (0.58 + 0.34*math.Sin(u*math.Pi*0.5))
		}
		if t > 0.82 {
			u := (1.0 - t) / 0.18
			return hw * (0.94 * math.Sqrt(math.Max(0, 1.0-(1.0-u)*(1.0-u))))
		}
		// Full mid-body with gentle fullness around t=0.52.
		return hw * (0.92 + 0.08*math.Sin((t-0.15)/0.67*math.Pi))

	case "fish":
		// Wide retro fish: fuller forward chest, wide swallowtail aft.
		if t > 0.58 {
			u := (1.0 - t) / 0.42
			return hw * math.Pow(u, 0.52)
		}
		// Tail stays wide (72% at swallowtail tips).
		u := t / 0.58
		return hw * (0.72 + 0.28*math.Sin(u*math.Pi*0.5))

	case "sup":
		// Wide stable stand-up paddleboard.
		if t < 0.12 {
			u := t / 0.12
			return hw * (0.66 + 0.28*math.Sin(u*math.Pi*0.5))
		}
		if t > 0.80 {
			u := (1.0 - t) / 0.20
			return hw * math.Pow(u, 0.48)
		}
		return hw * (0.94 + 0.06*math.Sin((t-0.12)/0.68*math.Pi))

	case "windsurf":
		// Wide planing hull with rounded performance nose.
		if t < 0.16 {
			u := t / 0.16
			return hw * (0.68 + 0.26*math.Sin(u*math.Pi*0.5))
		}
		if t > 0.76 {
			u := (1.0 - t) / 0.24
			return hw * math.Pow(u, 0.50)
		}
		return hw * (0.94 + 0.06*math.Sin((t-0.16)/0.60*math.Pi))

	default: // shortboard
		// Pointed performance nose, narrower squash tail.
		if t > 0.52 {
			u := (1.0 - t) / 0.48
			return hw * math.Pow(u, 0.64)
		}
		u := t / 0.52
		return hw * (0.56 + 0.44*math.Sin(u*math.Pi*0.5))
	}
}

// msrfRockerY returns the centerline bottom rocker height at t in [0, 1].
func msrfRockerY(spec msrfBoardSpec, t float64) float64 {
	t = msrfClamp(t, 0, 1)
	if t >= 0.45 {
		u := (t - 0.45) / 0.55
		return spec.noseRocker * u * u * (0.55 + 0.45*u)
	}
	u := (0.45 - t) / 0.45
	return spec.tailRocker * u * u
}

// msrfThicknessAt returns the foil thickness at t in [0, 1].
func msrfThicknessAt(spec msrfBoardSpec, t float64) float64 {
	t = msrfClamp(t, 0, 1)
	// Thicker through the chest (t ~ 0.48), tapered smoothly to nose and tail.
	foil := math.Sin(math.Pow(t, 0.85) * math.Pi)
	minFrac := 0.22
	if spec.kind == "sup" || spec.kind == "windsurf" {
		minFrac = 0.35
	}
	return spec.thickness * (minFrac + (1.0-minFrac)*math.Pow(math.Max(0, foil), 0.55))
}

// msrfDeckY returns the local Y coordinate on the board deck at normalized (t, sx in [-1, 1]).
func msrfDeckY(spec msrfBoardSpec, t, sx float64) float64 {
	rocker := msrfRockerY(spec, t)
	thick := msrfThicknessAt(spec, t)
	sx = msrfClamp(sx, -1, 1)
	dome := math.Sqrt(math.Max(0, 1.0-sx*sx*0.85))
	return rocker + thick*(0.28+0.72*dome)
}

// msrfBottomY returns the local Y coordinate on the board bottom at normalized (t, sx in [-1, 1]).
func msrfBottomY(spec msrfBoardSpec, t, sx float64) float64 {
	rocker := msrfRockerY(spec, t)
	thick := msrfThicknessAt(spec, t)
	sx = msrfClamp(sx, -1, 1)
	// Subtle single-to-double concave bottom with tucked rails near |sx| -> 1.
	railLift := thick * 0.24 * math.Pow(math.Abs(sx), 3.0)
	concave := spec.railConcave * math.Sin(math.Abs(sx)*math.Pi) * math.Sin(t*math.Pi)
	return rocker + railLift + concave
}

// msrfAddBoard builds the complete board (hull, stripe, traction/deck pad, bungee/footstraps, fins).
func msrfAddBoard(mats *msrfMatSet, spec msrfBoardSpec, xf msrfTransform) {
	msrfAddBoardHull(mats.hull, spec, xf)
	msrfAddBoardStripe(mats.stripe, spec, xf)
	if spec.hasTraction {
		msrfAddTailTractionPad(mats.pad, spec, xf)
	}
	if spec.hasFullPad {
		msrfAddFullDeckPad(mats.pad, spec, xf)
	}
	if spec.hasBungee {
		msrfAddSUPBungee(mats.pad, mats.carbon, spec, xf)
	}
	if spec.hasFootstraps {
		msrfAddWindsurfFootstraps(mats.pad, spec, xf)
	}
	msrfAddFins(mats.fin, spec, xf)
}

// msrfAddBoardHull lofts the smooth surfboard body with rocker, domed deck, concave rails, and optional swallowtail.
func msrfAddBoardHull(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	const (
		nLen  = 34
		nRing = 24
	)

	// Generate station grid: rings[i][j] = local position.
	rings := make([][][3]float64, nLen+1)
	for i := 0; i <= nLen; i++ {
		t := float64(i) / float64(nLen)
		// Slightly denser sampling near nose and tail for crisp curvature.
		if t > 0 && t < 1 {
			t = 0.5 - 0.5*math.Cos(t*math.Pi)
		}
		hw := msrfPlanformHalfWidth(spec, t)
		zBase := (t - 0.5) * spec.length
		rocker := msrfRockerY(spec, t)
		thick := msrfThicknessAt(spec, t)

		ring := make([][3]float64, nRing)
		for j := 0; j < nRing; j++ {
			theta := float64(j) / float64(nRing) * 2.0 * math.Pi
			// theta=0: right rail (+X), theta=pi/2: deck (+Y), theta=pi: left rail (-X), theta=3pi/2: bottom (-Y).
			cosT := math.Cos(theta)
			sinT := math.Sin(theta)
			x := hw * cosT

			var y float64
			if sinT >= 0 {
				// Domed deck with soft rail transition.
				dome := math.Pow(sinT, 0.72)
				y = rocker + thick*(0.28+0.72*dome)
			} else {
				// Tucked rail with subtle concave bottom.
				absS := -sinT
				railDrop := math.Pow(absS, 0.65)
				concave := spec.railConcave * math.Sin(math.Abs(cosT)*math.Pi) * math.Sin(t*math.Pi) * absS
				y = rocker + thick*0.28*(1.0-railDrop) + concave
			}

			// Swallowtail V-notch indentation near the tail (t close to 0).
			z := zBase
			if spec.swallowNotch > 0 && t < 0.22 {
				tailWeight := 1.0 - t/0.22
				tailWeight = tailWeight * tailWeight
				centerWeight := 1.0 - math.Abs(cosT)
				z += spec.swallowNotch * tailWeight * centerWeight
			}

			ring[j] = [3]float64{x, y, z}
		}
		rings[i] = ring
	}

	// Build smooth vertex normals from finite differences along length and ring.
	norms := make([][][3]float64, nLen+1)
	for i := 0; i <= nLen; i++ {
		norms[i] = make([][3]float64, nRing)
		for j := 0; j < nRing; j++ {
			jPrev := (j + nRing - 1) % nRing
			jNext := (j + 1) % nRing
			iPrev := i - 1
			if iPrev < 0 {
				iPrev = 0
			}
			iNext := i + 1
			if iNext > nLen {
				iNext = nLen
			}
			tRing := msrfSub3(rings[i][jNext], rings[i][jPrev])
			tLen := msrfSub3(rings[iNext][j], rings[iPrev][j])
			// Outward normal: tLen x tRing (since tLen points +Z, tRing goes +X -> +Y -> -X -> -Y).
			n := msrfCross3(tLen, tRing)
			if msrfLen3(n) < 1e-8 {
				theta := float64(j) / float64(nRing) * 2.0 * math.Pi
				n = [3]float64{math.Cos(theta), math.Sin(theta), 0}
			}
			norms[i][j] = msrfNorm3(n)
		}
	}

	// Emit vertices for each ring (with seam duplication at j = nRing for clean UV).
	stride := nRing + 1
	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= nLen; i++ {
		vCoord := float64(i) / float64(nLen)
		for j := 0; j <= nRing; j++ {
			jj := j % nRing
			uCoord := float64(j) / float64(nRing)
			wp := xf.applyPoint(rings[i][jj])
			wn := xf.applyDir(norms[i][jj])
			sub.addVertex(wp[0], wp[1], wp[2], wn[0], wn[1], wn[2], uCoord, vCoord)
		}
	}

	// Connect interior rings (skip tip collapse at i=nLen where hw=0 if pointed).
	for i := 0; i < nLen; i++ {
		r0 := baseIdx + uint32(i*stride)
		r1 := baseIdx + uint32((i+1)*stride)
		for j := 0; j < nRing; j++ {
			a := r0 + uint32(j)
			b := r0 + uint32(j+1)
			c := r1 + uint32(j+1)
			d := r1 + uint32(j)
			if !msrfDegenerateTri(rings[i][j%nRing], rings[i][(j+1)%nRing], rings[i+1][(j+1)%nRing]) {
				sub.addTri(a, c, b)
			}
			if !msrfDegenerateTri(rings[i][j%nRing], rings[i+1][(j+1)%nRing], rings[i+1][j%nRing]) {
				sub.addTri(a, d, c)
			}
		}
	}

	// Cap the tail (i = 0) with a clean fan toward tail center.
	tailCenter := [3]float64{0, 0, 0}
	for j := 0; j < nRing; j++ {
		tailCenter[0] += rings[0][j][0]
		tailCenter[1] += rings[0][j][1]
		tailCenter[2] += rings[0][j][2]
	}
	invR := 1.0 / float64(nRing)
	tailCenter[0] *= invR
	tailCenter[1] *= invR
	tailCenter[2] *= invR
	if spec.swallowNotch > 0 {
		// Keep center at the apex of the swallowtail notch.
		tailCenter[2] = -0.5*spec.length + spec.swallowNotch
	}

	tcW := xf.applyPoint(tailCenter)
	tnW := xf.applyDir([3]float64{0, 0, -1})
	tailCenterIdx := sub.addVertex(tcW[0], tcW[1], tcW[2], tnW[0], tnW[1], tnW[2], 0.5, 0)
	tailRingStart := uint32(len(sub.positions))
	for j := 0; j <= nRing; j++ {
		jj := j % nRing
		wp := xf.applyPoint(rings[0][jj])
		sub.addVertex(wp[0], wp[1], wp[2], tnW[0], tnW[1], tnW[2], float64(j)/float64(nRing), 0)
	}
	for j := 0; j < nRing; j++ {
		p0 := rings[0][j]
		p1 := rings[0][(j+1)%nRing]
		if !msrfDegenerateTri(tailCenter, p0, p1) {
			sub.addTri(tailCenterIdx, tailRingStart+uint32(j+1), tailRingStart+uint32(j))
		}
	}

	// Cap the nose (i = nLen) if non-zero width.
	noseCenter := [3]float64{0, 0, 0}
	for j := 0; j < nRing; j++ {
		noseCenter[0] += rings[nLen][j][0]
		noseCenter[1] += rings[nLen][j][1]
		noseCenter[2] += rings[nLen][j][2]
	}
	noseCenter[0] *= invR
	noseCenter[1] *= invR
	noseCenter[2] *= invR
	ncW := xf.applyPoint(noseCenter)
	nnW := xf.applyDir([3]float64{0, 0, 1})
	noseCenterIdx := sub.addVertex(ncW[0], ncW[1], ncW[2], nnW[0], nnW[1], nnW[2], 0.5, 1)
	noseRingStart := uint32(len(sub.positions))
	for j := 0; j <= nRing; j++ {
		jj := j % nRing
		wp := xf.applyPoint(rings[nLen][jj])
		sub.addVertex(wp[0], wp[1], wp[2], nnW[0], nnW[1], nnW[2], float64(j)/float64(nRing), 1)
	}
	for j := 0; j < nRing; j++ {
		p0 := rings[nLen][j]
		p1 := rings[nLen][(j+1)%nRing]
		if !msrfDegenerateTri(noseCenter, p1, p0) {
			sub.addTri(noseCenterIdx, noseRingStart+uint32(j+1), noseRingStart+uint32(j))
		}
	}
}

// msrfAddBoardStripe places a raised gelcoat stripe or center wood stringer conforming to the deck.
func msrfAddBoardStripe(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	switch spec.stripeStyle {
	case 1:
		// Twin racing stripes (vintage).
		msrfAddDeckRibbon(sub, spec, xf, 0.06, 0.94, -0.22, -0.07, 0.0018, 22)
		msrfAddDeckRibbon(sub, spec, xf, 0.06, 0.94, 0.07, 0.22, 0.0018, 22)
	case 2:
		// Wide tropical nose color block + center pin stripe.
		msrfAddDeckRibbon(sub, spec, xf, 0.68, 0.97, -0.82, 0.82, 0.0018, 12)
		msrfAddDeckRibbon(sub, spec, xf, 0.08, 0.68, -0.05, 0.05, 0.0016, 16)
	case 3:
		// Bold neon diagonal/chevron mid-band + stringer.
		msrfAddDeckRibbon(sub, spec, xf, 0.38, 0.62, -0.85, 0.85, 0.0018, 10)
		msrfAddDeckRibbon(sub, spec, xf, 0.06, 0.94, -0.04, 0.04, 0.0016, 20)
	default:
		// Classic center stringer / racing stripe.
		halfFrac := 0.08
		if spec.kind == "longboard" {
			halfFrac = 0.06
		}
		msrfAddDeckRibbon(sub, spec, xf, 0.05, 0.95, -halfFrac, halfFrac, 0.0018, 24)
	}
}

// msrfAddDeckRibbon creates a thin contoured ribbon strip over the deck surface.
func msrfAddDeckRibbon(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform, t0, t1, sx0, sx1, lift float64, steps int) {
	const cols = 6
	grid := make([][][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := t0 + (t1-t0)*float64(i)/float64(steps)
		hw := msrfPlanformHalfWidth(spec, t)
		z := (t - 0.5) * spec.length
		row := make([][3]float64, cols+1)
		for j := 0; j <= cols; j++ {
			sx := sx0 + (sx1-sx0)*float64(j)/float64(cols)
			x := hw * sx
			y := msrfDeckY(spec, t, sx) + lift
			row[j] = [3]float64{x, y, z}
		}
		grid[i] = row
	}

	baseIdx := uint32(len(sub.positions))
	stride := cols + 1
	for i := 0; i <= steps; i++ {
		v := float64(i) / float64(steps)
		for j := 0; j <= cols; j++ {
			u := float64(j) / float64(cols)
			// Estimate deck normal via finite differences.
			i0 := i - 1
			if i0 < 0 {
				i0 = 0
			}
			i1 := i + 1
			if i1 > steps {
				i1 = steps
			}
			j0 := j - 1
			if j0 < 0 {
				j0 = 0
			}
			j1 := j + 1
			if j1 > cols {
				j1 = cols
			}
			dz := msrfSub3(grid[i1][j], grid[i0][j])
			dx := msrfSub3(grid[i][j1], grid[i][j0])
			n := msrfNorm3(msrfCross3(dz, dx))
			if n[1] < 0 {
				n = [3]float64{-n[0], -n[1], -n[2]}
			}
			wp := xf.applyPoint(grid[i][j])
			wn := xf.applyDir(n)
			sub.addVertex(wp[0], wp[1], wp[2], wn[0], wn[1], wn[2], u, v)
		}
	}

	for i := 0; i < steps; i++ {
		for j := 0; j < cols; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32(i*stride+j+1)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32((i+1)*stride+j)
			if !msrfDegenerateTri(grid[i][j], grid[i+1][j+1], grid[i][j+1]) {
				sub.addTri(a, d, c)
			}
			if !msrfDegenerateTri(grid[i][j], grid[i+1][j], grid[i+1][j+1]) {
				sub.addTri(a, c, b)
			}
		}
	}
}

// msrfAddTailTractionPad builds a sculpted 3-piece EVA traction pad with a raised tail kick block.
func msrfAddTailTractionPad(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	tStart := 0.05
	if spec.swallowNotch > 0 {
		tStart = 0.11
	}
	tEnd := tStart + 0.20
	msrfAddContouredPad(sub, spec, xf, tStart, tEnd, -0.72, 0.72, 0.005, 0.022, 10)
}

// msrfAddFullDeckPad builds a wide EVA foam standing deck pad for SUP and windsurf boards.
func msrfAddFullDeckPad(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	tStart := 0.12
	tEnd := 0.76
	if spec.kind == "windsurf" {
		tStart = 0.06
		tEnd = 0.56
	}
	msrfAddContouredPad(sub, spec, xf, tStart, tEnd, -0.78, 0.78, 0.006, 0.0, 18)
}

// msrfAddContouredPad emits a solid raised pad following the board deck contour with optional tail kick.
func msrfAddContouredPad(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform, t0, t1, sx0, sx1, thickness, tailKick float64, steps int) {
	const cols = 8
	top := make([][][3]float64, steps+1)
	bot := make([][][3]float64, steps+1)

	for i := 0; i <= steps; i++ {
		frac := float64(i) / float64(steps)
		t := t0 + (t1-t0)*frac
		hw := msrfPlanformHalfWidth(spec, t)
		z := (t - 0.5) * spec.length
		kick := 0.0
		if tailKick > 0 && frac < 0.25 {
			u := 1.0 - frac/0.25
			kick = tailKick * u * u
		}
		top[i] = make([][3]float64, cols+1)
		bot[i] = make([][3]float64, cols+1)
		for j := 0; j <= cols; j++ {
			sx := sx0 + (sx1-sx0)*float64(j)/float64(cols)
			x := hw * sx
			baseY := msrfDeckY(spec, t, sx) + 0.001
			bot[i][j] = [3]float64{x, baseY, z}
			top[i][j] = [3]float64{x, baseY + thickness + kick, z}
		}
	}

	// Top surface.
	for i := 0; i < steps; i++ {
		for j := 0; j < cols; j++ {
			msrfAddQuadLocal(sub, xf, top[i][j], top[i+1][j], top[i+1][j+1], top[i][j+1])
		}
	}
	// Perimeter side walls.
	for i := 0; i < steps; i++ {
		msrfAddQuadLocal(sub, xf, bot[i][0], bot[i+1][0], top[i+1][0], top[i][0])
		msrfAddQuadLocal(sub, xf, bot[i+1][cols], bot[i][cols], top[i][cols], top[i+1][cols])
	}
	for j := 0; j < cols; j++ {
		msrfAddQuadLocal(sub, xf, bot[0][j+1], bot[0][j], top[0][j], top[0][j+1])
		msrfAddQuadLocal(sub, xf, bot[steps][j], bot[steps][j+1], top[steps][j+1], top[steps][j])
	}
}

// msrfAddSUPBungee adds crossed bungee cargo cords and 4 D-ring tie-down patches on the SUP nose deck.
func msrfAddSUPBungee(padSub, hardwareSub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	anchors := [4][2]float64{
		{0.78, -0.58},
		{0.78, 0.58},
		{0.88, -0.44},
		{0.88, 0.44},
	}
	pts := make([][3]float64, 4)
	for i, a := range anchors {
		hw := msrfPlanformHalfWidth(spec, a[0])
		x := hw * a[1]
		z := (a[0] - 0.5) * spec.length
		y := msrfDeckY(spec, a[0], a[1]) + 0.008
		pts[i] = [3]float64{x, y, z}
		// Tie-down patch.
		msrfAddBoxLocal(hardwareSub, xf, [3]float64{x, y - 0.003, z}, [3]float64{0.036, 0.010, 0.036})
	}
	// Crossed elastic cords + perimeter cords.
	pairs := [][2]int{{0, 1}, {2, 3}, {0, 2}, {1, 3}, {0, 3}, {1, 2}}
	for _, pair := range pairs {
		p0 := pts[pair[0]]
		p1 := pts[pair[1]]
		msrfAddTubeLocal(padSub, xf, p0, p1, 0.0045, 0.0045, 6)
	}
}

// msrfAddWindsurfFootstraps adds 3 arched aft deck footstraps for windsurfing.
func msrfAddWindsurfFootstraps(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	straps := []struct {
		t  float64
		sx float64
	}{
		{0.22, -0.46},
		{0.22, 0.46},
		{0.10, 0.0},
	}
	for _, st := range straps {
		hw := msrfPlanformHalfWidth(spec, st.t)
		cx := hw * st.sx
		cz := (st.t - 0.5) * spec.length
		cy := msrfDeckY(spec, st.t, st.sx) + 0.006
		// Arch spanning across X.
		const segs = 8
		span := 0.14
		archH := 0.055
		prev := [3]float64{cx - span*0.5, cy, cz}
		for i := 1; i <= segs; i++ {
			u := float64(i) / float64(segs)
			x := cx - span*0.5 + span*u
			y := cy + archH*math.Sin(u*math.Pi)
			cur := [3]float64{x, y, cz}
			msrfAddTubeLocal(sub, xf, prev, cur, 0.014, 0.014, 6)
			prev = cur
		}
	}
}

// msrfAddFins adds 1, 2, 3, or 4 hydrodynamic swept skeg fins to the underside of the board.
func msrfAddFins(sub *msrfSubmesh, spec msrfBoardSpec, xf msrfTransform) {
	type finSpec struct {
		t     float64
		xFrac float64
		depth float64
		chord float64
		sweep float64
		cant  float64 // radians outward
		toeIn float64 // radians inward
	}

	var fins []finSpec
	switch spec.fins {
	case 1:
		depth := 0.21
		chord := 0.16
		if spec.kind == "windsurf" {
			depth = 0.30
			chord = 0.14
		} else if spec.kind == "sup" {
			depth = 0.22
			chord = 0.17
		}
		fins = []finSpec{
			{t: 0.12, xFrac: 0, depth: depth, chord: chord, sweep: 0.07},
		}
	case 2:
		fins = []finSpec{
			{t: 0.14, xFrac: -0.42, depth: 0.14, chord: 0.15, sweep: 0.06, cant: -0.09, toeIn: 0.04},
			{t: 0.14, xFrac: 0.42, depth: 0.14, chord: 0.15, sweep: 0.06, cant: 0.09, toeIn: -0.04},
		}
	case 4:
		fins = []finSpec{
			{t: 0.18, xFrac: -0.46, depth: 0.12, chord: 0.11, sweep: 0.05, cant: -0.10, toeIn: 0.04},
			{t: 0.18, xFrac: 0.46, depth: 0.12, chord: 0.11, sweep: 0.05, cant: 0.10, toeIn: -0.04},
			{t: 0.09, xFrac: -0.26, depth: 0.10, chord: 0.095, sweep: 0.045, cant: -0.06, toeIn: 0.02},
			{t: 0.09, xFrac: 0.26, depth: 0.10, chord: 0.095, sweep: 0.045, cant: 0.06, toeIn: -0.02},
		}
	default: // 3 (thruster)
		fins = []finSpec{
			{t: 0.08, xFrac: 0, depth: 0.12, chord: 0.115, sweep: 0.055},
			{t: 0.17, xFrac: -0.44, depth: 0.12, chord: 0.115, sweep: 0.055, cant: -0.10, toeIn: 0.04},
			{t: 0.17, xFrac: 0.44, depth: 0.12, chord: 0.115, sweep: 0.055, cant: 0.10, toeIn: -0.04},
		}
	}

	for _, f := range fins {
		hw := msrfPlanformHalfWidth(spec, f.t)
		fx := hw * f.xFrac
		fz := (f.t - 0.5) * spec.length
		fy := msrfBottomY(spec, f.t, f.xFrac) + 0.005 // slightly embedded into hull bottom

		// Fin box flange.
		msrfAddBoxLocal(sub, xf, [3]float64{fx, fy - 0.004, fz}, [3]float64{0.022, 0.008, f.chord * 1.15})

		// Swept airfoil blade extruded in -Y.
		const (
			nSpan = 6
			nProf = 10
		)
		rings := make([][][3]float64, nSpan+1)
		for i := 0; i <= nSpan; i++ {
			s := float64(i) / float64(nSpan) // 0=root, 1=tip
			chord := f.chord * (1.0 - 0.72*s*s)
			thick := 0.012 * (1.0 - 0.75*s)
			zOff := -f.sweep * math.Pow(s, 1.35)
			yOff := -f.depth * s

			ring := make([][3]float64, nProf)
			for j := 0; j < nProf; j++ {
				ang := float64(j) / float64(nProf) * 2.0 * math.Pi
				// Symmetric airfoil profile along local Z (leading edge +Z, trailing edge -Z).
				lz := 0.5 * chord * math.Cos(ang)
				lx := 0.5 * thick * math.Sin(ang) * (0.65 + 0.35*math.Cos(ang))

				// Apply toe-in around Y and cant around Z.
				ct, st := math.Cos(f.toeIn), math.Sin(f.toeIn)
				rx := lx*ct + lz*st
				rz := -lx*st + lz*ct

				cc, sc := math.Cos(f.cant), math.Sin(f.cant)
				cx := rx*cc - yOff*sc
				cy := rx*sc + yOff*cc

				ring[j] = [3]float64{fx + cx, fy + cy, fz + rz + zOff}
			}
			rings[i] = ring
		}

		for i := 0; i < nSpan; i++ {
			for j := 0; j < nProf; j++ {
				jn := (j + 1) % nProf
				msrfAddQuadLocal(sub, xf, rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j])
			}
		}
		// Cap fin tip.
		tip := [3]float64{}
		for j := 0; j < nProf; j++ {
			tip[0] += rings[nSpan][j][0]
			tip[1] += rings[nSpan][j][1]
			tip[2] += rings[nSpan][j][2]
		}
		invP := 1.0 / float64(nProf)
		tip[0] *= invP
		tip[1] *= invP
		tip[2] *= invP
		for j := 0; j < nProf; j++ {
			jn := (j + 1) % nProf
			msrfAddTriLocal(sub, xf, tip, rings[nSpan][j], rings[nSpan][jn])
		}
	}
}

// msrfAddSUPPaddle adds a leaning carbon-fiber stand-up paddleboard oar beside the board.
func msrfAddSUPPaddle(mats *msrfMatSet, spec msrfBoardSpec, boardXF msrfTransform, standing bool, rng *msrfRNG) {
	paddleLen := 2.02
	leanJitter := (rng.float64() - 0.5) * 0.08
	var pXF msrfTransform
	if standing {
		// Leaning next to the upright SUP stand.
		pXF = msrfTransform{
			pos: [3]float64{spec.maxWidth*0.62 + 0.06, 0.04, 0.08},
			rx:  -0.14 + leanJitter,
			rz:  0.12,
		}
	} else {
		// Resting diagonally across the deck/side of the horizontal SUP.
		_ = boardXF
		pXF = msrfTransform{
			pos: [3]float64{spec.maxWidth*0.58 + 0.05, 0.06, -0.35},
			rx:  math.Pi * 0.46,
			ry:  0.12 + leanJitter,
			rz:  -0.08,
		}
	}

	// Carbon shaft from blade neck (y=0.42) to T-grip (y=paddleLen).
	msrfAddTubeLocal(mats.carbon, pXF, [3]float64{0, 0.42, 0}, [3]float64{0, paddleLen, 0}, 0.015, 0.014, 10)
	// Ergonomic T-grip handle at top.
	msrfAddTubeLocal(mats.pad, pXF, [3]float64{-0.065, paddleLen, 0}, [3]float64{0.065, paddleLen, 0}, 0.015, 0.015, 8)
	// Angled teardrop paddle blade (y=0.0 to y=0.44, slight 8-degree forward kick).
	const (
		bSteps = 10
		bRing  = 12
	)
	bladeRings := make([][][3]float64, bSteps+1)
	for i := 0; i <= bSteps; i++ {
		u := float64(i) / float64(bSteps) // 0=tip, 1=neck
		y := u * 0.44
		zKick := (1.0 - u) * 0.045
		// Teardrop width profile: widest around u=0.35.
		w := 0.095 * math.Sin(math.Pow(u, 0.65)*math.Pi)
		if w < 0.014 {
			w = 0.014
		}
		th := 0.008 + 0.006*u
		ring := make([][3]float64, bRing)
		for j := 0; j < bRing; j++ {
			ang := float64(j) / float64(bRing) * 2.0 * math.Pi
			ring[j] = [3]float64{w * math.Cos(ang), y, zKick + th*math.Sin(ang)}
		}
		bladeRings[i] = ring
	}
	for i := 0; i < bSteps; i++ {
		for j := 0; j < bRing; j++ {
			jn := (j + 1) % bRing
			msrfAddQuadLocal(mats.carbon, pXF, bladeRings[i][j], bladeRings[i+1][j], bladeRings[i+1][jn], bladeRings[i][jn])
		}
	}
	// Cap blade bottom tip.
	msrfAddCapLocal(mats.carbon, pXF, bladeRings[0], [3]float64{0, 0, 0.045}, false)
}

// msrfAddWindsurfRig adds the mast foot, curved carbon mast, arched wishbone boom, battens, and translucent monofilm sail.
func msrfAddWindsurfRig(mats *msrfMatSet, spec msrfBoardSpec, boardXF msrfTransform) {
	// Mast foot position on deck track (t = 0.56).
	mastT := 0.56
	mastZ := (mastT - 0.5) * spec.length
	mastBaseY := msrfDeckY(spec, mastT, 0) + 0.005

	// Universal joint mast foot.
	msrfAddTubeLocal(mats.carbon, boardXF, [3]float64{0, mastBaseY, mastZ}, [3]float64{0, mastBaseY + 0.14, mastZ}, 0.038, 0.028, 10)

	// Curved tapered carbon mast (height ~3.55m, raked slightly aft toward -Z).
	const mastSegs = 16
	mastH := 3.55
	mastPts := make([][3]float64, mastSegs+1)
	for i := 0; i <= mastSegs; i++ {
		u := float64(i) / float64(mastSegs)
		y := mastBaseY + 0.12 + mastH*u
		z := mastZ - 0.18*u - 0.24*u*u
		mastPts[i] = [3]float64{0, y, z}
	}
	for i := 0; i < mastSegs; i++ {
		u0 := float64(i) / float64(mastSegs)
		u1 := float64(i+1) / float64(mastSegs)
		r0 := 0.026 * (1.0 - 0.45*u0)
		r1 := 0.026 * (1.0 - 0.45*u1)
		msrfAddTubeLocal(mats.carbon, boardXF, mastPts[i], mastPts[i+1], r0, r1, 10)
	}

	// Luff sleeve along the mast (accent stripe material).
	for i := 0; i < mastSegs-1; i++ {
		u0 := float64(i) / float64(mastSegs)
		u1 := float64(i+1) / float64(mastSegs)
		r0 := 0.032 * (1.0 - 0.35*u0)
		r1 := 0.032 * (1.0 - 0.35*u1)
		p0 := [3]float64{0, mastPts[i][1], mastPts[i][2] - 0.015}
		p1 := [3]float64{0, mastPts[i+1][1], mastPts[i+1][2] - 0.015}
		msrfAddTubeLocal(mats.stripe, boardXF, p0, p1, r0, r1, 8)
	}

	// Sail geometry: triangular cambered monofilm sail from mast (luff) to clew.
	// Clew is located at boom height (~1.38m above deck) and ~1.62m aft of mast.
	clewY := mastBaseY + 1.38
	clewZ := mastZ - 1.62

	// Sail grid: i along mast (0=foot, mastSegs=head), j from luff (0) to leech (nChord).
	const nChord = 8
	sailGrid := make([][][3]float64, mastSegs+1)
	for i := 0; i <= mastSegs; i++ {
		u := float64(i) / float64(mastSegs) // 0=foot, 1=head
		luff := mastPts[i]
		// Leech point interpolates from foot-clew (u < 0.36) and clew-head (u >= 0.36).
		var leech [3]float64
		if u <= 0.36 {
			s := u / 0.36
			// Foot edge curves cleanly from mast base to clew.
			leech = [3]float64{
				0,
				mastBaseY + 0.18 + (clewY-(mastBaseY+0.18))*s,
				mastZ - 0.15 + (clewZ-(mastZ-0.15))*s,
			}
		} else {
			s := (u - 0.36) / 0.64
			head := mastPts[mastSegs]
			// Roach curve adds slight fullness along the upper leech.
			roach := 0.16 * math.Sin(s*math.Pi)
			leech = [3]float64{
				0,
				clewY + (head[1]-clewY)*s,
				clewZ + (head[2]-clewZ)*s - roach,
			}
		}

		row := make([][3]float64, nChord+1)
		for j := 0; j <= nChord; j++ {
			v := float64(j) / float64(nChord)
			// Subtle aerodynamic belly camber in +X.
			camber := 0.11 * math.Sin(v*math.Pi) * math.Sin(u*math.Pi)
			row[j] = [3]float64{
				camber,
				luff[1] + (leech[1]-luff[1])*v,
				luff[2] + (leech[2]-luff[2])*v,
			}
		}
		sailGrid[i] = row
	}

	// Emit sail quads (DoubleSided material handles both sides cleanly).
	for i := 0; i < mastSegs; i++ {
		for j := 0; j < nChord; j++ {
			msrfAddQuadLocal(mats.sail, boardXF, sailGrid[i][j], sailGrid[i+1][j], sailGrid[i+1][j+1], sailGrid[i][j+1])
		}
	}

	// 4 horizontal fiberglass sail battens.
	battenRows := []int{4, 7, 10, 13}
	for _, r := range battenRows {
		for j := 0; j < nChord; j++ {
			msrfAddTubeLocal(mats.carbon, boardXF, sailGrid[r][j], sailGrid[r][j+1], 0.008, 0.007, 6)
		}
	}

	// Arched wishbone boom clamping onto the mast at u ~ 0.36 and wrapping both sides to the clew.
	boomFront := mastPts[6]
	boomRear := [3]float64{0, clewY, clewZ - 0.04}
	const boomSegs = 12
	for _, side := range []float64{-1.0, 1.0} {
		prev := boomFront
		for i := 1; i <= boomSegs; i++ {
			u := float64(i) / float64(boomSegs)
			archX := side * 0.22 * math.Sin(u*math.Pi)
			y := boomFront[1] + (boomRear[1]-boomFront[1])*u
			z := boomFront[2] + (boomRear[2]-boomFront[2])*u
			cur := [3]float64{archX, y, z}
			msrfAddTubeLocal(mats.carbon, boardXF, prev, cur, 0.017, 0.017, 8)
			prev = cur
		}
	}
}

// msrfAddDisplayStand builds a sturdy driftwood/bamboo upright display cradle for a single board.
func msrfAddDisplayStand(mats *msrfMatSet, spec msrfBoardSpec) {
	id := msrfTransform{}
	halfSpan := spec.maxWidth*0.5 + 0.10
	depth := 0.56
	postH := 0.72

	// Two grounded base skids along Z.
	for _, sx := range []float64{-halfSpan, halfSpan} {
		msrfAddBoxLocal(mats.wood, id, [3]float64{sx, 0.03, 0}, [3]float64{0.06, 0.06, depth})
		// Upright support posts tilted slightly back.
		msrfAddTubeLocal(mats.wood, id, [3]float64{sx, 0.05, -0.08}, [3]float64{sx, postH, -0.18}, 0.026, 0.024, 8)
		// Rear diagonal brace.
		msrfAddTubeLocal(mats.wood, id, [3]float64{sx, 0.05, -depth * 0.44}, [3]float64{sx, postH * 0.65, -0.14}, 0.020, 0.020, 8)
		// Front cradle stop post.
		msrfAddTubeLocal(mats.wood, id, [3]float64{sx, 0.05, depth * 0.36}, [3]float64{sx, 0.24, depth * 0.26}, 0.022, 0.020, 8)
	}
	// Lower deck cradle crossbar and upper padded backrest crossbar.
	msrfAddBoxLocal(mats.wood, id, [3]float64{0, 0.07, 0.06}, [3]float64{halfSpan*2 + 0.06, 0.045, 0.08})
	msrfAddTubeLocal(mats.wood, id, [3]float64{-halfSpan - 0.02, postH - 0.04, -0.17}, [3]float64{halfSpan + 0.02, postH - 0.04, -0.17}, 0.024, 0.024, 8)
	msrfAddTubeLocal(mats.pad, id, [3]float64{-halfSpan + 0.04, postH - 0.04, -0.17}, [3]float64{halfSpan - 0.04, postH - 0.04, -0.17}, 0.030, 0.030, 8)
}

// msrfBuildRack builds a freestanding bamboo/driftwood beach shop rack holding multiple upright surfboards.
func msrfBuildRack(mats *msrfMatSet, count int, fins int, finsExplicit bool, baseStripeStyle int, rng *msrfRNG) {
	id := msrfTransform{}
	slotSpacing := 0.34
	rackW := float64(count)*slotSpacing + 0.24
	halfW := rackW * 0.5
	rackDepth := 0.72
	railH := 0.96

	// Grounded A-frame side skids and uprights.
	for _, sx := range []float64{-halfW, halfW} {
		msrfAddBoxLocal(mats.wood, id, [3]float64{sx, 0.035, 0}, [3]float64{0.07, 0.07, rackDepth})
		// Rear tall upright post.
		msrfAddTubeLocal(mats.wood, id, [3]float64{sx, 0.06, -rackDepth * 0.36}, [3]float64{sx, railH + 0.14, -rackDepth * 0.26}, 0.032, 0.028, 10)
		// Front shorter post.
		msrfAddTubeLocal(mats.wood, id, [3]float64{sx, 0.06, rackDepth * 0.36}, [3]float64{sx, 0.34, rackDepth * 0.24}, 0.028, 0.025, 10)
		// Diagonal side brace connecting front to rear upright.
		msrfAddTubeLocal(mats.wood, id, [3]float64{sx, 0.30, rackDepth * 0.25}, [3]float64{sx, railH, -rackDepth * 0.24}, 0.024, 0.024, 8)
	}

	// Horizontal bamboo crossbars (front base rail, rear base rail, upper divider beam).
	msrfAddTubeLocal(mats.wood, id, [3]float64{-halfW - 0.04, 0.09, rackDepth * 0.22}, [3]float64{halfW + 0.04, 0.09, rackDepth * 0.22}, 0.028, 0.028, 10)
	msrfAddTubeLocal(mats.wood, id, [3]float64{-halfW - 0.04, 0.09, -rackDepth * 0.16}, [3]float64{halfW + 0.04, 0.09, -rackDepth * 0.16}, 0.028, 0.028, 10)
	msrfAddTubeLocal(mats.wood, id, [3]float64{-halfW - 0.04, railH, -rackDepth * 0.24}, [3]float64{halfW + 0.04, railH, -rackDepth * 0.24}, 0.032, 0.032, 10)

	// Foam bumper pad along the base rails.
	msrfAddTubeLocal(mats.pad, id, [3]float64{-halfW + 0.05, 0.09, rackDepth * 0.22}, [3]float64{halfW - 0.05, 0.09, rackDepth * 0.22}, 0.033, 0.033, 8)

	// Divider pegs separating each surfboard slot.
	for i := 0; i <= count; i++ {
		px := -halfW + 0.12 + float64(i)*slotSpacing
		msrfAddTubeLocal(mats.wood, id,
			[3]float64{px, railH, -rackDepth * 0.24},
			[3]float64{px, railH + 0.04, rackDepth * 0.22},
			0.018, 0.016, 8)
	}

	// Populate rack bays with varied upright surfboards.
	kinds := []string{"shortboard", "longboard", "fish", "shortboard", "sup", "fish"}
	for i := 0; i < count; i++ {
		kind := kinds[(i+int(rng.nextUint64()%uint64(len(kinds))))%len(kinds)]
		boardFins := fins
		if !finsExplicit {
			boardFins = msrfDefaultFinsForPreset(kind)
		}
		style := (baseStripeStyle + i) % 4
		spec := msrfSpecForKind(kind, boardFins, style)
		// Subtle deterministic size variation per board.
		sizeMul := 0.92 + 0.14*rng.float64()
		spec.length *= sizeMul
		spec.maxWidth *= 0.94 + 0.10*rng.float64()

		bx := -halfW + 0.12 + (float64(i)+0.5)*slotSpacing
		lean := (-76.0 + (rng.float64()-0.5)*5.0) * math.Pi / 180.0
		yaw := (rng.float64() - 0.5) * 0.08
		// Stand each board sideways in its slot (rotated 90 deg around Y so rails face front/back).
		bXF := msrfTransform{
			pos: [3]float64{bx, spec.length*0.5 + 0.10, 0.02},
			rx:  lean,
			ry:  math.Pi*0.5 + yaw,
		}
		msrfAddBoard(mats, spec, bXF)
	}
}

// --- Geometry Primitives ---

type msrfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msrfSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := msrfNorm3([3]float64{nx, ny, nz})
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msrfSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func msrfAddTriLocal(sub *msrfSubmesh, xf msrfTransform, p0, p1, p2 [3]float64) {
	if msrfDegenerateTri(p0, p1, p2) {
		return
	}
	w0 := xf.applyPoint(p0)
	w1 := xf.applyPoint(p1)
	w2 := xf.applyPoint(p2)
	n := msrfNorm3(msrfCross3(msrfSub3(w1, w0), msrfSub3(w2, w0)))
	i0 := sub.addVertex(w0[0], w0[1], w0[2], n[0], n[1], n[2], 0, 0)
	i1 := sub.addVertex(w1[0], w1[1], w1[2], n[0], n[1], n[2], 1, 0)
	i2 := sub.addVertex(w2[0], w2[1], w2[2], n[0], n[1], n[2], 0.5, 1)
	sub.addTri(i0, i1, i2)
}

func msrfAddQuadLocal(sub *msrfSubmesh, xf msrfTransform, p0, p1, p2, p3 [3]float64) {
	w0 := xf.applyPoint(p0)
	w1 := xf.applyPoint(p1)
	w2 := xf.applyPoint(p2)
	w3 := xf.applyPoint(p3)
	n := msrfCross3(msrfSub3(w1, w0), msrfSub3(w2, w0))
	if msrfLen3(n) < 1e-10 {
		n = msrfCross3(msrfSub3(w2, w0), msrfSub3(w3, w0))
	}
	if msrfLen3(n) < 1e-10 {
		return
	}
	n = msrfNorm3(n)
	i0 := sub.addVertex(w0[0], w0[1], w0[2], n[0], n[1], n[2], 0, 0)
	i1 := sub.addVertex(w1[0], w1[1], w1[2], n[0], n[1], n[2], 1, 0)
	i2 := sub.addVertex(w2[0], w2[1], w2[2], n[0], n[1], n[2], 1, 1)
	i3 := sub.addVertex(w3[0], w3[1], w3[2], n[0], n[1], n[2], 0, 1)
	if !msrfDegenerateTri(p0, p1, p2) {
		sub.addTri(i0, i1, i2)
	}
	if !msrfDegenerateTri(p0, p2, p3) {
		sub.addTri(i0, i2, i3)
	}
}

func msrfAddBoxLocal(sub *msrfSubmesh, xf msrfTransform, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]
	v := [8][3]float64{
		{cx - hx, cy - hy, cz - hz},
		{cx + hx, cy - hy, cz - hz},
		{cx + hx, cy + hy, cz - hz},
		{cx - hx, cy + hy, cz - hz},
		{cx - hx, cy - hy, cz + hz},
		{cx + hx, cy - hy, cz + hz},
		{cx + hx, cy + hy, cz + hz},
		{cx - hx, cy + hy, cz + hz},
	}
	msrfAddQuadLocal(sub, xf, v[4], v[5], v[6], v[7]) // +Z
	msrfAddQuadLocal(sub, xf, v[1], v[0], v[3], v[2]) // -Z
	msrfAddQuadLocal(sub, xf, v[5], v[1], v[2], v[6]) // +X
	msrfAddQuadLocal(sub, xf, v[0], v[4], v[7], v[3]) // -X
	msrfAddQuadLocal(sub, xf, v[7], v[6], v[2], v[3]) // +Y
	msrfAddQuadLocal(sub, xf, v[0], v[1], v[5], v[4]) // -Y
}

func msrfAddTubeLocal(sub *msrfSubmesh, xf msrfTransform, p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := msrfSub3(p1, p0)
	length := msrfLen3(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := msrfNorm3(msrfCross3(ref, dir))
	vAxis := msrfNorm3(msrfCross3(dir, uAxis))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		rn := [3]float64{
			uAxis[0]*c + vAxis[0]*s,
			uAxis[1]*c + vAxis[1]*s,
			uAxis[2]*c + vAxis[2]*s,
		}
		norms[i] = rn
		ring0[i] = [3]float64{p0[0] + rn[0]*r0, p0[1] + rn[1]*r0, p0[2] + rn[2]*r0}
		ring1[i] = [3]float64{p1[0] + rn[0]*r1, p1[1] + rn[1]*r1, p1[2] + rn[2]*r1}
	}

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ii := i % segs
		uCoord := float64(i) / float64(segs)
		w0 := xf.applyPoint(ring0[ii])
		w1 := xf.applyPoint(ring1[ii])
		wn := xf.applyDir(norms[ii])
		sub.addVertex(w0[0], w0[1], w0[2], wn[0], wn[1], wn[2], uCoord, 0)
		sub.addVertex(w1[0], w1[1], w1[2], wn[0], wn[1], wn[2], uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		a := baseIdx + uint32(i*2)
		b := a + 1
		c := baseIdx + uint32((i+1)*2)
		d := c + 1
		sub.addTri(a, c, d)
		sub.addTri(a, d, b)
	}
	msrfAddCapLocal(sub, xf, ring0, p0, true)
	msrfAddCapLocal(sub, xf, ring1, p1, false)
}

func msrfAddCapLocal(sub *msrfSubmesh, xf msrfTransform, ring [][3]float64, center [3]float64, flip bool) {
	n := len(ring)
	for i := 0; i < n; i++ {
		in := (i + 1) % n
		if flip {
			msrfAddTriLocal(sub, xf, center, ring[in], ring[i])
		} else {
			msrfAddTriLocal(sub, xf, center, ring[i], ring[in])
		}
	}
}

// --- Math & Utilities ---

func msrfSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func msrfCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msrfLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func msrfNorm3(v [3]float64) [3]float64 {
	l := msrfLen3(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func msrfDegenerateTri(a, b, c [3]float64) bool {
	return msrfLen3(msrfCross3(msrfSub3(b, a), msrfSub3(c, a))) < 1e-11
}

func msrfClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msrfCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func msrfCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msrfCleanZero(v[0]), msrfCleanZero(v[1]), msrfCleanZero(v[2])}
}

type msrfRNG struct {
	state uint64
}

func msrfNewRNG(seed int64) *msrfRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msrfRNG{state: s}
}

func (r *msrfRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msrfRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func msrfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsurfboard-*.tmp")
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
