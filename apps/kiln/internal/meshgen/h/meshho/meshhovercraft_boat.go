package meshho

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
	mhvcrDefaultStyle = "patrol"
	mhvcrDefaultSeed  = int64(1)
	mhvcrMinWidth     = 2.0
	mhvcrMaxWidth     = 28.0
	mhvcrMinDepth     = 3.0
	mhvcrMaxDepth     = 48.0
	mhvcrMinHeight    = 1.5
	mhvcrMaxHeight    = 16.0
	mhvcrMinRudder    = -30.0
	mhvcrMaxRudder    = 30.0
)

type mhvcrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Rudder float64
	Lit    bool
	Seed   int64
}

type mhvcrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Rudder    float64    `json:"rudder"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhvcrResult struct {
	clikit.Result
	mhvcrReport
}

// mhvcrPresets are the -style values of gen mesh hovercraft that build the hovercraft kiln gen mesh hovercraftboat built before it was merged into hovercraft, each naming the hovercraftboat style it builds.
var mhvcrPresets = map[string]string{
	"patrol":          "patrol",
	"landing-craft":   "military",
	"passenger-ferry": "ferry",
}

// mhvcrPresetNames lists mhvcrPresets in help order.
var mhvcrPresetNames = []string{"patrol", "landing-craft", "passenger-ferry"}

// mhvcrOnly are the flags that only the hovercraftboat presets read.
var mhvcrOnly = []string{"rudder", "lit"}

// mhvcrFlags are the hovercraftboat presets' own flags.
type mhvcrFlags struct {
	rudder float64
	lit    bool
}

func (f *mhvcrFlags) define(fs *flag.FlagSet) {
	names := strings.Join(mhvcrPresetNames, ", ")
	fs.Float64Var(&f.rudder, "rudder", 0, "with "+names+", vertical steering rudder deflection in `degrees` in [-30, 30]")
	fs.BoolVar(&f.lit, "lit", true, "with "+names+", illuminate spotlight, navigation, and strobe lights")
}

// mhvcrArgs are the hovercraft flags the hovercraftboat presets read.
type mhvcrArgs struct {
	preset                string
	width, length, height float64
	seed                  int64
	out                   string
	asJSON                bool
	own                   mhvcrFlags
}

// mhvcrRun builds a hovercraftboat preset with its own builder: -length is its hull length, and -width, -height and -seed keep their names, each taking hovercraftboat's default when unset and its range when set.
func mhvcrRun(a *clikit.IO, set map[string]bool, v mhvcrArgs) error {
	for _, name := range []string{"skirt-height", "fan-count", "segments", "hull-color", "skirt-color", "glass-color", "accent-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	pickFloat := func(name string, flagValue float64) float64 {
		if set[name] {
			return flagValue
		}
		return 0
	}
	width := pickFloat("width", v.width)
	depth := pickFloat("length", v.length)
	height := pickFloat("height", v.height)
	rudder := v.own.rudder
	seed := mhvcrDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	if !mhvcrIsFinite(width) || (width != 0 && (width < mhvcrMinWidth || width > mhvcrMaxWidth)) {
		return clikit.Usagef("-width must be 0 or in [%v, %v] with -style %s, got %v", mhvcrMinWidth, mhvcrMaxWidth, v.preset, width)
	}
	if !mhvcrIsFinite(depth) || (depth != 0 && (depth < mhvcrMinDepth || depth > mhvcrMaxDepth)) {
		return clikit.Usagef("-length must be 0 or in [%v, %v] with -style %s, got %v", mhvcrMinDepth, mhvcrMaxDepth, v.preset, depth)
	}
	if !mhvcrIsFinite(height) || (height != 0 && (height < mhvcrMinHeight || height > mhvcrMaxHeight)) {
		return clikit.Usagef("-height must be 0 or in [%v, %v] with -style %s, got %v", mhvcrMinHeight, mhvcrMaxHeight, v.preset, height)
	}
	if !mhvcrIsFinite(rudder) || rudder < mhvcrMinRudder || rudder > mhvcrMaxRudder {
		return clikit.Usagef("-rudder must be in [%v, %v], got %v", mhvcrMinRudder, mhvcrMaxRudder, rudder)
	}

	opts := mhvcrOptions{
		Style:  mhvcrPresets[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Rudder: rudder,
		Lit:    v.own.lit,
		Seed:   seed,
	}

	rep, err := mhvcrWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mhvcrResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhovercraft"},
		mhvcrReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, rudder=%.1fdeg, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.preset, rep.Width, rep.Depth, rep.Height, rep.Rudder, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mhvcrValidStyle(style string) bool {
	switch style {
	case "patrol", "military", "ferry":
		return true
	default:
		return false
	}
}

func mhvcrDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "military":
		return 8.2, 16.4, 5.0
	case "ferry":
		return 6.4, 13.8, 4.2
	default: // patrol
		return 4.8, 9.6, 3.6
	}
}

func mhvcrNormalizeOptions(opts mhvcrOptions) (mhvcrOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mhvcrDefaultStyle
	}
	if !mhvcrValidStyle(opts.Style) {
		return mhvcrOptions{}, fmt.Errorf("gen mesh hovercraftboat: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mhvcrDefaultDims(opts.Style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	if !mhvcrIsFinite(opts.Width) || opts.Width < mhvcrMinWidth || opts.Width > mhvcrMaxWidth {
		return mhvcrOptions{}, fmt.Errorf("gen mesh hovercraftboat: width must be in [%v, %v], got %v", mhvcrMinWidth, mhvcrMaxWidth, opts.Width)
	}
	if !mhvcrIsFinite(opts.Depth) || opts.Depth < mhvcrMinDepth || opts.Depth > mhvcrMaxDepth {
		return mhvcrOptions{}, fmt.Errorf("gen mesh hovercraftboat: depth must be in [%v, %v], got %v", mhvcrMinDepth, mhvcrMaxDepth, opts.Depth)
	}
	if !mhvcrIsFinite(opts.Height) || opts.Height < mhvcrMinHeight || opts.Height > mhvcrMaxHeight {
		return mhvcrOptions{}, fmt.Errorf("gen mesh hovercraftboat: height must be in [%v, %v], got %v", mhvcrMinHeight, mhvcrMaxHeight, opts.Height)
	}
	if !mhvcrIsFinite(opts.Rudder) || opts.Rudder < mhvcrMinRudder || opts.Rudder > mhvcrMaxRudder {
		return mhvcrOptions{}, fmt.Errorf("gen mesh hovercraftboat: rudder must be in [%v, %v], got %v", mhvcrMinRudder, mhvcrMaxRudder, opts.Rudder)
	}
	return opts, nil
}

// ---------------------------------------------------------------------------
// Geometry buffers & PBR materials
// ---------------------------------------------------------------------------

type mhvcrVec3 struct {
	x, y, z float64
}

type mhvcrSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mhvcrNewSubmesh(mat scenemodel.Material) *mhvcrSubmesh {
	return &mhvcrSubmesh{material: mat}
}

type mhvcrMaterials struct {
	skirt     *mhvcrSubmesh
	hull      *mhvcrSubmesh
	deck      *mhvcrSubmesh
	accent    *mhvcrSubmesh
	metal     *mhvcrSubmesh
	darkMetal *mhvcrSubmesh
	glass     *mhvcrSubmesh
	emissive  *mhvcrSubmesh
	navRed    *mhvcrSubmesh
	navGreen  *mhvcrSubmesh
}

func (m mhvcrMaterials) list() []*mhvcrSubmesh {
	return []*mhvcrSubmesh{
		m.skirt,
		m.hull,
		m.deck,
		m.accent,
		m.metal,
		m.darkMetal,
		m.glass,
		m.emissive,
		m.navRed,
		m.navGreen,
	}
}

func mhvcrNewMaterials(cfg mhvcrOptions) mhvcrMaterials {
	skirtRGB := mhvcrHexLinear(0x1E, 0x21, 0x26)
	hullRGB := mhvcrHexLinear(0xED, 0xF0, 0xF3)
	deckRGB := mhvcrHexLinear(0x46, 0x4E, 0x56)
	accentRGB := mhvcrHexLinear(0xE8, 0x54, 0x1A)
	metalRGB := mhvcrHexLinear(0xB8, 0xC0, 0xC8)
	darkMetalRGB := mhvcrHexLinear(0x2D, 0x32, 0x3A)
	glassRGB := mhvcrHexLinear(0x1E, 0x38, 0x4C)

	hullRough := float32(0.38)
	hullMetal := float32(0.24)
	accentRough := float32(0.36)

	switch cfg.Style {
	case "military":
		hullRGB = mhvcrHexLinear(0x4B, 0x54, 0x3A)
		deckRGB = mhvcrHexLinear(0x32, 0x37, 0x33)
		accentRGB = mhvcrHexLinear(0x8E, 0x7E, 0x56)
		metalRGB = mhvcrHexLinear(0x74, 0x7A, 0x76)
		darkMetalRGB = mhvcrHexLinear(0x23, 0x27, 0x25)
		glassRGB = mhvcrHexLinear(0x18, 0x27, 0x24)
		hullRough = 0.64
		hullMetal = 0.34
		accentRough = 0.62
	case "ferry":
		hullRGB = mhvcrHexLinear(0xF2, 0xF5, 0xF8)
		deckRGB = mhvcrHexLinear(0x4E, 0x5B, 0x68)
		accentRGB = mhvcrHexLinear(0x1C, 0x58, 0x9C)
		glassRGB = mhvcrHexLinear(0x20, 0x40, 0x5A)
		hullRough = 0.32
		hullMetal = 0.18
	}

	var emissiveVec, redVec, greenVec math3d.Vec3
	emissiveBase := mhvcrHexLinear(0xFF, 0xF2, 0xCC)
	redBase := mhvcrHexLinear(0xFF, 0x2C, 0x1E)
	greenBase := mhvcrHexLinear(0x22, 0xE6, 0x5C)

	if cfg.Lit {
		emissiveVec = math3d.Vec3{
			X: float32(emissiveBase[0]) * 3.0,
			Y: float32(emissiveBase[1]) * 3.0,
			Z: float32(emissiveBase[2]) * 3.0,
		}
		redVec = math3d.Vec3{
			X: float32(redBase[0]) * 2.8,
			Y: float32(redBase[1]) * 2.8,
			Z: float32(redBase[2]) * 2.8,
		}
		greenVec = math3d.Vec3{
			X: float32(greenBase[0]) * 2.8,
			Y: float32(greenBase[1]) * 2.8,
			Z: float32(greenBase[2]) * 2.8,
		}
	} else {
		emissiveBase = mhvcrHexLinear(0x78, 0x80, 0x88)
		redBase = mhvcrHexLinear(0x5A, 0x22, 0x20)
		greenBase = mhvcrHexLinear(0x22, 0x52, 0x30)
	}

	return mhvcrMaterials{
		skirt: mhvcrNewSubmesh(scenemodel.Material{
			Name:        "hovercraftboat_skirt",
			DoubleSided: true,
			BaseColor:   mhvcrVec4Color(skirtRGB),
			Roughness:   0.88,
			Metallic:    0.0,
		}),
		hull: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_hull",
			BaseColor: mhvcrVec4Color(hullRGB),
			Roughness: hullRough,
			Metallic:  hullMetal,
		}),
		deck: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_deck",
			BaseColor: mhvcrVec4Color(deckRGB),
			Roughness: 0.78,
			Metallic:  0.16,
		}),
		accent: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_accent",
			BaseColor: mhvcrVec4Color(accentRGB),
			Roughness: accentRough,
			Metallic:  0.10,
		}),
		metal: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_metal",
			BaseColor: mhvcrVec4Color(metalRGB),
			Roughness: 0.30,
			Metallic:  0.88,
		}),
		darkMetal: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_dark_metal",
			BaseColor: mhvcrVec4Color(darkMetalRGB),
			Roughness: 0.46,
			Metallic:  0.78,
		}),
		glass: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_glass",
			BaseColor: mhvcrVec4Color(glassRGB),
			Roughness: 0.10,
			Metallic:  0.18,
		}),
		emissive: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_emissive",
			BaseColor: mhvcrVec4Color(emissiveBase),
			Roughness: 0.16,
			Metallic:  0.0,
			Emissive:  emissiveVec,
		}),
		navRed: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_nav_red",
			BaseColor: mhvcrVec4Color(redBase),
			Roughness: 0.18,
			Metallic:  0.0,
			Emissive:  redVec,
		}),
		navGreen: mhvcrNewSubmesh(scenemodel.Material{
			Name:      "hovercraftboat_nav_green",
			BaseColor: mhvcrVec4Color(greenBase),
			Roughness: 0.18,
			Metallic:  0.0,
			Emissive:  greenVec,
		}),
	}
}

// ---------------------------------------------------------------------------
// Top-level build & GLB export
// ---------------------------------------------------------------------------

func mhvcrBuild(opts mhvcrOptions) (*scenemodel.Built, mhvcrReport, error) {
	cfg, err := mhvcrNormalizeOptions(opts)
	if err != nil {
		return nil, mhvcrReport{}, err
	}

	rng := mhvcrNewRNG(cfg.Seed)
	mats := mhvcrNewMaterials(cfg)
	rudderRad := cfg.Rudder * math.Pi / 180.0

	switch cfg.Style {
	case "patrol":
		mhvcrBuildPatrol(rng, mats, rudderRad)
	case "military":
		mhvcrBuildMilitary(rng, mats, rudderRad)
	case "ferry":
		mhvcrBuildFerry(rng, mats, rudderRad)
	}

	submeshes := mats.list()

	// Measure raw canonical bounds before fitting to requested width/depth/height.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[0], 1) {
		return nil, mhvcrReport{}, fmt.Errorf("gen mesh hovercraftboat: style %q produced no geometry", cfg.Style)
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-4)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-4)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-4)
	midX := 0.5 * (rawMin[0] + rawMax[0])
	midZ := 0.5 * (rawMin[2] + rawMax[2])
	sx := cfg.Width / rawW
	sy := cfg.Height / rawH
	sz := cfg.Depth / rawD
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	// Fit to exact requested footprint/height, center on X/Z, and ground cleanly on Y=0.
	for _, sm := range submeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32((float64(sm.positions[i].X) - midX) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - rawMin[1]) * sy)
			sm.positions[i].Z = float32((float64(sm.positions[i].Z) - midZ) * sz)

			nx, ny, nz := mhvcrNormalize3(
				float64(sm.normals[i].X)*invSX,
				float64(sm.normals[i].Y)*invSY,
				float64(sm.normals[i].Z)*invSZ,
			)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mhvcrReport{}, fmt.Errorf("gen mesh hovercraftboat: style %q produced no renderable submeshes", cfg.Style)
	}

	nodeName := "hovercraftboat_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mhvcrReport{}, fmt.Errorf("gen mesh hovercraftboat: build scene graph: %w", err)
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

	rep := mhvcrReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Rudder:    cfg.Rudder,
		Lit:       cfg.Lit,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhvcrCleanVec3(bMin),
		BoundsMax: mhvcrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhvcrWriteGLB(outPath string, opts mhvcrOptions) (mhvcrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhvcrReport{}, errors.New("gen mesh hovercraftboat: output path is required")
	}

	built, rep, err := mhvcrBuild(opts)
	if err != nil {
		return mhvcrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhvcrReport{}, fmt.Errorf("gen mesh hovercraftboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhvcrReport{}, fmt.Errorf("gen mesh hovercraftboat: mkdir: %w", err)
	}
	if err := mhvcrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhvcrReport{}, fmt.Errorf("gen mesh hovercraftboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Shared amphibious hovercraft structural builders (+Z = bow, -Z = stern)
// ---------------------------------------------------------------------------

// mhvcrHullPoint returns a perimeter point and outward 2D normal on a rounded-bow
// hovercraft planform parameterized by u in [0, 1).
func mhvcrHullPoint(u, halfW, halfL, bowTaper float64) (x, z, nx, nz float64) {
	a := u * 2.0 * math.Pi
	ca := math.Cos(a)
	sa := math.Sin(a)

	// Superellipse base with softer bow taper (+Z) and squarer transom (-Z).
	expX := 2.6
	expZ := 3.2
	px := mhvcrSignedPow(ca, 2.0/expX) * halfW
	pz := mhvcrSignedPow(sa, 2.0/expZ) * halfL
	if pz > 0 {
		t := pz / halfL
		px *= 1.0 - bowTaper*t*t
	}

	// Finite-difference outward normal.
	du := 1e-4
	a2 := (u + du) * 2.0 * math.Pi
	px2 := mhvcrSignedPow(math.Cos(a2), 2.0/expX) * halfW
	pz2 := mhvcrSignedPow(math.Sin(a2), 2.0/expZ) * halfL
	if pz2 > 0 {
		t2 := pz2 / halfL
		px2 *= 1.0 - bowTaper*t2*t2
	}
	tx := px2 - px
	tz := pz2 - pz
	// Outward normal for CCW parameterization in (X, Z) where a=0 is +X, a=pi/2 is +Z.
	nx, _, nz = mhvcrNormalize3(tz, 0, -tx)
	return px, pz, nx, nz
}

// mhvcrAddSkirt builds the inflated rubber plenum bag, segmented finger-skirt
// cushion lobes grounded at y=0, and upper rub-strake bumper.
func mhvcrAddSkirt(rng *mhvcrRNG, m mhvcrMaterials, halfW, halfL, skirtH, bowTaper float64, fingerCount int) {
	// 1. Solid inner plenum floor skirt core so no underside gaps appear.
	const loopSegs = 40
	bagBaseY := skirtH * 0.34
	bagTopY := skirtH
	mhvcrAddPlanformBand(m.skirt, halfW*0.97, halfL*0.97, halfW*0.92, halfL*0.92, 0.0, bagBaseY, bowTaper, loopSegs)
	mhvcrAddPlanformBand(m.skirt, halfW*1.02, halfL*1.02, halfW*0.97, halfL*0.97, bagBaseY, skirtH*0.70, bowTaper, loopSegs)
	mhvcrAddPlanformBand(m.skirt, halfW*0.98, halfL*0.98, halfW*1.02, halfL*1.02, skirtH*0.70, bagTopY, bowTaper, loopSegs)

	// Bottom plenum cap grounded at y = 0.
	mhvcrAddPlanformCap(m.skirt, halfW*0.92, halfL*0.92, 0.0, bowTaper, loopSegs, false)

	// 2. Segmented inflated rubber finger-skirt lobes around the perimeter.
	if fingerCount < 16 {
		fingerCount = 32
	}
	perimApprox := 4.0 * (halfW + halfL)
	fingerW := (perimApprox / float64(fingerCount)) * 0.78
	fingerThick := math.Min(halfW*0.16, 0.36)

	for i := 0; i < fingerCount; i++ {
		u := float64(i) / float64(fingerCount)
		px, pz, nx, nz := mhvcrHullPoint(u, halfW*0.97, halfL*0.97, bowTaper)
		ripple := 1.0 + (rng.Float64()-0.5)*0.06
		yaw := math.Atan2(nx, nz)
		// Slightly canted outward finger lobe touching y=0.
		lobeH := skirtH * 0.76 * ripple
		cx := px + nx*fingerThick*0.30
		cz := pz + nz*fingerThick*0.30
		mhvcrAddTaperedBox(m.skirt,
			cx, 0.0, cz,
			fingerW*0.96, fingerThick*1.05,
			fingerW*0.78, fingerThick*0.62,
			lobeH, yaw,
		)
	}

	// 3. Heavy rubber rub-strake bumper molding at hull/skirt seam.
	mhvcrAddPlanformBand(m.skirt, halfW*1.03, halfL*1.03, halfW*1.01, halfL*1.01, bagTopY-0.06, bagTopY+0.12, bowTaper, loopSegs)
}

// mhvcrAddHullDeck builds the flared aluminum buoyancy hull, chine bevels,
// recessed non-skid deck, livery sheer stripe, and rear engine cowl.
func mhvcrAddHullDeck(m mhvcrMaterials, halfW, halfL, skirtH, hullH, bowTaper float64) {
	const loopSegs = 40
	y0 := skirtH
	yMid := skirtH + hullH*0.58
	yTop := skirtH + hullH

	// Flared lower buoyancy hull walls.
	mhvcrAddPlanformBand(m.hull, halfW*0.98, halfL*0.98, halfW*1.02, halfL*1.02, y0, yMid, bowTaper, loopSegs)
	// Accent livery stripe along upper sheer.
	mhvcrAddPlanformBand(m.accent, halfW*1.025, halfL*1.025, halfW*1.00, halfL*1.00, yMid, yMid+hullH*0.24, bowTaper, loopSegs)
	// Upper gunwale lip.
	mhvcrAddPlanformBand(m.hull, halfW*1.00, halfL*1.00, halfW*0.97, halfL*0.97, yMid+hullH*0.24, yTop, bowTaper, loopSegs)

	// Main aluminum hull top deck + recessed non-skid treadplate overlay.
	mhvcrAddPlanformCap(m.hull, halfW*0.97, halfL*0.97, yTop, bowTaper, loopSegs, true)
	mhvcrAddPlanformCap(m.deck, halfW*0.88, halfL*0.89, yTop+0.025, bowTaper, loopSegs, true)

	// Bow wave-breaker / spray deflector coaming at +Z.
	mhvcrAddTaperedBox(m.hull, 0, yTop, halfL*0.82, halfW*1.12, 0.34, halfW*0.94, 0.16, 0.18, 0)
}

// mhvcrAddDuctedFans builds twin rear shrouded airfoil propeller ducts, central
// nacelles, stator struts, 5-blade pitched rotors, and articulated vertical rudders.
func mhvcrAddDuctedFans(
	rng *mhvcrRNG,
	m mhvcrMaterials,
	fanSpacing, fanZ, deckY, fanRadius, ductDepth, rudderRad float64,
) {
	fanCenterY := deckY + fanRadius*1.08
	sides := []float64{-1.0, 1.0}

	for _, side := range sides {
		fx := side * fanSpacing * 0.5

		// Supporting twin A-frame engine deck pylons beneath each shroud.
		pylonH := fanCenterY - fanRadius*0.88 - deckY
		if pylonH < 0.22 {
			pylonH = 0.22
		}
		mhvcrAddBox(m.hull, fx, deckY+pylonH*0.5, fanZ, fanRadius*0.85, pylonH, ductDepth*0.95)
		mhvcrAddBox(m.darkMetal, fx-fanRadius*0.32, deckY+pylonH*0.45, fanZ, 0.14, pylonH*1.1, ductDepth*0.72)
		mhvcrAddBox(m.darkMetal, fx+fanRadius*0.32, deckY+pylonH*0.45, fanZ, 0.14, pylonH*1.1, ductDepth*0.72)

		// Annular airfoil fan shroud: outer painted shell, inner dark duct liner, accent intake ring.
		outerR := fanRadius * 1.12
		innerR := fanRadius * 0.96
		mhvcrAddHollowCylinderZ(m.hull, fx, fanCenterY, fanZ, outerR, fanRadius*1.02, ductDepth, 24)
		mhvcrAddHollowCylinderZ(m.darkMetal, fx, fanCenterY, fanZ, fanRadius*1.02, innerR, ductDepth*1.02, 24)
		mhvcrAddTorusZ(m.accent, fx, fanCenterY, fanZ+ductDepth*0.48, (outerR+innerR)*0.5, (outerR-innerR)*0.55, 24, 10)
		mhvcrAddTorusZ(m.metal, fx, fanCenterY, fanZ-ductDepth*0.48, (outerR+innerR)*0.5, (outerR-innerR)*0.32, 24, 8)

		// 4 radial stator struts holding the central propeller hub nacelle.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			sx := fx + math.Cos(ang)*innerR*0.52
			sy := fanCenterY + math.Sin(ang)*innerR*0.52
			mhvcrAddOrientedBox(m.darkMetal, sx, sy, fanZ-ductDepth*0.08, innerR*0.95, 0.08, 0.16, 0, 0, ang)
		}

		// Central engine nacelle & polished spinner nose cone.
		hubR := fanRadius * 0.22
		mhvcrAddCylinderZ(m.darkMetal, fx, fanCenterY, fanZ-ductDepth*0.05, hubR, hubR*0.86, ductDepth*0.72, 16)
		mhvcrAddCylinderZ(m.metal, fx, fanCenterY, fanZ+ductDepth*0.36, hubR*0.86, 0.03, ductDepth*0.28, 16)

		// 5-blade pitched propeller rotor with deterministic seed phase.
		phase := rng.Float64() * 2.0 * math.Pi
		bladeLen := innerR*0.94 - hubR*0.65
		bladeChord := fanRadius * 0.20
		bladeThick := 0.045
		for b := 0; b < 5; b++ {
			ang := phase + float64(b)*(2.0*math.Pi/5.0)
			midR := hubR*0.65 + bladeLen*0.5
			bx := fx + math.Cos(ang)*midR
			by := fanCenterY + math.Sin(ang)*midR
			// Pitch each blade around its span axis for realistic thrust twist.
			mhvcrAddOrientedBox(m.darkMetal, bx, by, fanZ+ductDepth*0.14, bladeLen, bladeChord, bladeThick, 0.36, 0.0, ang)
			// High-visibility tip stripe on propeller blade.
			tipR := hubR*0.65 + bladeLen*0.92
			tx := fx + math.Cos(ang)*tipR
			ty := fanCenterY + math.Sin(ang)*tipR
			mhvcrAddOrientedBox(m.accent, tx, ty, fanZ+ductDepth*0.14, bladeLen*0.16, bladeChord*0.92, bladeThick*1.08, 0.36, 0.0, ang)
		}

		// Protective front intake guard ring & crosswires.
		mhvcrAddTorusZ(m.metal, fx, fanCenterY, fanZ+ductDepth*0.50, innerR*0.62, 0.022, 20, 6)

		// Twin vertical steering rudder vanes mounted aft of the shroud, deflected by rudderRad.
		rudderZ := fanZ - ductDepth*0.58 - fanRadius*0.24
		rudderH := innerR * 1.66
		rudderChord := fanRadius * 0.52
		rudderThick := 0.065
		vaneOffsets := []float64{-innerR * 0.36, innerR * 0.36}

		// Upper and lower rudder mounting brackets extending aft from shroud.
		for _, ySign := range []float64{-1.0, 1.0} {
			by := fanCenterY + ySign*(rudderH*0.5+0.05)
			mhvcrAddBox(m.metal, fx, by, fanZ-ductDepth*0.56-fanRadius*0.16, innerR*0.86, 0.07, fanRadius*0.42)
		}

		for _, vxOff := range vaneOffsets {
			vx := fx + vxOff
			// Vertical hinge shaft.
			mhvcrAddCylinderY(m.metal, vx, fanCenterY-rudderH*0.52, rudderZ+rudderChord*0.22, 0.032, 0.032, rudderH*1.04, 10)
			// Deflected rudder vane blade rotating around the hinge shaft.
			pivotX := vx
			pivotZ := rudderZ + rudderChord*0.22
			vaneCenterOffset := -rudderChord * 0.35
			vcx := pivotX + math.Sin(rudderRad)*vaneCenterOffset
			vcz := pivotZ + math.Cos(rudderRad)*vaneCenterOffset
			mhvcrAddOrientedBox(m.accent, vcx, fanCenterY, vcz, rudderThick, rudderH, rudderChord, rudderRad, 0, 0)
			// Leading edge metal reinforcement on each vane.
			mhvcrAddOrientedBox(m.darkMetal, pivotX, fanCenterY, pivotZ, rudderThick*1.18, rudderH*0.96, rudderChord*0.18, rudderRad, 0, 0)
		}

		// Rudder actuator tie-bar connecting the trailing edges of the two vanes.
		tieOffset := -rudderChord * 0.55
		tieX := fx + math.Sin(rudderRad)*tieOffset
		tieZ := rudderZ + rudderChord*0.22 + math.Cos(rudderRad)*tieOffset
		mhvcrAddBox(m.metal, tieX, fanCenterY-rudderH*0.44, tieZ, innerR*0.76, 0.045, 0.045)
	}

	// Aft engine manifold & twin exhaust pipes between the two fan pylons.
	mhvcrAddBox(m.darkMetal, 0, deckY+0.34, fanZ+ductDepth*0.22, fanSpacing*0.48, 0.54, ductDepth*1.1)
	mhvcrAddBox(m.hull, 0, deckY+0.64, fanZ+ductDepth*0.22, fanSpacing*0.52, 0.12, ductDepth*1.14)
	for _, side := range sides {
		mhvcrAddCylinderY(m.darkMetal, side*fanSpacing*0.14, deckY+0.62, fanZ+ductDepth*0.52, 0.085, 0.075, 0.42, 12)
	}
}

// mhvcrAddGuardrailsAndBollards builds port/starboard tubular safety guardrails
// and mooring bollards around the walkaround deck.
func mhvcrAddGuardrailsAndBollards(m mhvcrMaterials, halfW, halfL, deckY, railStartZ, railEndZ, railH float64) {
	railX := halfW * 0.89
	span := railEndZ - railStartZ
	if span < 0.8 {
		return
	}
	posts := int(math.Max(3, math.Round(span/1.4)))

	for _, side := range []float64{-1.0, 1.0} {
		x := side * railX
		// Top & mid horizontal rails.
		midZ := 0.5 * (railStartZ + railEndZ)
		mhvcrAddCylinderZ(m.metal, x, deckY+railH, midZ, 0.026, 0.026, span, 8)
		mhvcrAddCylinderZ(m.metal, x, deckY+railH*0.52, midZ, 0.020, 0.020, span, 8)
		for i := 0; i <= posts; i++ {
			z := railStartZ + float64(i)/float64(posts)*span
			mhvcrAddCylinderY(m.metal, x, deckY, z, 0.024, 0.024, railH, 8)
		}
	}

	// 4 twin-horn mooring bollards at bow and stern quarters.
	bollardPos := [][2]float64{
		{-halfW * 0.72, halfL * 0.78},
		{halfW * 0.72, halfL * 0.78},
		{-halfW * 0.82, -halfL * 0.78},
		{halfW * 0.82, -halfL * 0.78},
	}
	for _, bp := range bollardPos {
		mhvcrAddBox(m.darkMetal, bp[0], deckY+0.03, bp[1], 0.24, 0.06, 0.16)
		mhvcrAddCylinderY(m.darkMetal, bp[0]-0.05, deckY+0.05, bp[1], 0.038, 0.038, 0.18, 10)
		mhvcrAddCylinderY(m.darkMetal, bp[0]+0.05, deckY+0.05, bp[1], 0.038, 0.038, 0.18, 10)
		mhvcrAddCylinderX(m.metal, bp[0], deckY+0.20, bp[1], 0.026, 0.026, 0.24, 8)
	}
}

// mhvcrAddRoofRadarAndNav builds a radome radar dome, whip antennas, and
// port/starboard/masthead navigation lights on the cabin roof.
func mhvcrAddRoofRadarAndNav(rng *mhvcrRNG, m mhvcrMaterials, cx, roofY, cz, cabW float64) {
	// Radar arch / mast pedestal.
	mhvcrAddTaperedBox(m.hull, cx, roofY, cz-0.25, 0.42, 0.34, 0.26, 0.22, 0.44, 0)
	// Flattened marine radome dome.
	mhvcrAddEllipsoid(m.hull, cx, roofY+0.56, cz-0.25, 0.36, 0.17, 0.36, 16, 10)
	mhvcrAddTorusY(m.accent, cx, roofY+0.56, cz-0.25, 0.36, 0.028, 18, 6)

	// Masthead white navigation light atop a short mast pole.
	mhvcrAddCylinderY(m.metal, cx, roofY+0.68, cz-0.30, 0.024, 0.018, 0.42, 8)
	mhvcrAddCylinderY(m.emissive, cx, roofY+1.08, cz-0.30, 0.055, 0.055, 0.09, 10)

	// Twin VHF whip antennas with tiny deterministic rake variation.
	rake := 0.06 + rng.Float64()*0.06
	for _, side := range []float64{-1.0, 1.0} {
		ax := cx + side*(cabW*0.36)
		mhvcrAddOrientedBox(m.metal, ax, roofY+0.52, cz-0.45, 0.022, 1.05, 0.022, 0, -rake, side*0.04)
	}

	// Port (red, -X) and starboard (green, +X) navigation light housings.
	navZ := cz + 0.35
	mhvcrAddBox(m.darkMetal, cx-cabW*0.48, roofY+0.09, navZ, 0.14, 0.12, 0.16)
	mhvcrAddBox(m.navRed, cx-cabW*0.52, roofY+0.09, navZ+0.05, 0.09, 0.08, 0.09)

	mhvcrAddBox(m.darkMetal, cx+cabW*0.48, roofY+0.09, navZ, 0.14, 0.12, 0.16)
	mhvcrAddBox(m.navGreen, cx+cabW*0.52, roofY+0.09, navZ+0.05, 0.09, 0.08, 0.09)
}

// mhvcrAddWipers adds twin marine windshield wiper pivot arms and blades on a
// sloped forward cockpit windshield.
func mhvcrAddWipers(m mhvcrMaterials, cx, baseY, frontZ, spanW, slopePitch float64) {
	for _, side := range []float64{-1.0, 1.0} {
		wx := cx + side*spanW*0.24
		// Pivot hub.
		mhvcrAddBox(m.darkMetal, wx, baseY+0.04, frontZ+0.03, 0.06, 0.06, 0.06)
		// Arm angled upward across the windshield.
		mhvcrAddOrientedBox(m.metal, wx-side*0.06, baseY+0.26, frontZ-0.06, 0.022, 0.46, 0.022, 0, slopePitch, side*0.24)
		// Rubber wiper blade.
		mhvcrAddOrientedBox(m.darkMetal, wx-side*0.12, baseY+0.44, frontZ-0.12, 0.026, 0.36, 0.030, 0, slopePitch, side*0.16)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Coast Guard / Rescue Patrol Hovercraft ("patrol")
// ---------------------------------------------------------------------------

func mhvcrBuildPatrol(rng *mhvcrRNG, m mhvcrMaterials, rudderRad float64) {
	halfW := 2.40
	halfL := 4.80
	skirtH := 0.72
	hullH := 0.56
	deckY := skirtH + hullH
	bowTaper := 0.28

	mhvcrAddSkirt(rng, m, halfW, halfL, skirtH, bowTaper, 34)
	mhvcrAddHullDeck(m, halfW, halfL, skirtH, hullH, bowTaper)

	// Forward coast-guard rescue cockpit cabin.
	cabW := 2.55
	cabL := 3.60
	cabH := 1.28
	cabZ := 0.85
	roofY := deckY + cabH

	// Cabin lower body & rescue-orange livery band.
	mhvcrAddTaperedBox(m.hull, 0, deckY, cabZ, cabW, cabL, cabW*0.92, cabL*0.86, cabH*0.48, 0)
	mhvcrAddBox(m.accent, 0, deckY+cabH*0.28, cabZ, cabW*0.99, 0.22, cabL*0.94)
	// Upper glazed wheelhouse.
	mhvcrAddTaperedBox(m.hull, 0, deckY+cabH*0.48, cabZ-0.12, cabW*0.92, cabL*0.82, cabW*0.78, cabL*0.68, cabH*0.52, 0)
	// Wrap-around tinted windshield & side windows.
	mhvcrAddTaperedBox(m.glass, 0, deckY+cabH*0.52, cabZ+cabL*0.28, cabW*0.82, 0.42, cabW*0.70, 0.22, cabH*0.42, 0)
	mhvcrAddBox(m.glass, 0, deckY+cabH*0.72, cabZ-0.14, cabW*0.88, cabH*0.36, cabL*0.56)
	// Center windshield mullion & roof brow visor.
	mhvcrAddOrientedBox(m.hull, 0, deckY+cabH*0.72, cabZ+cabL*0.38, 0.08, cabH*0.44, 0.08, 0, -0.32, 0)
	mhvcrAddBox(m.hull, 0, roofY+0.04, cabZ-0.05, cabW*0.82, 0.08, cabL*0.74)

	// Twin windshield wipers on front glass.
	mhvcrAddWipers(m, 0, deckY+cabH*0.50, cabZ+cabL*0.43, cabW*0.72, -0.32)

	// Roof radar dome, antennas, and nav lights.
	mhvcrAddRoofRadarAndNav(rng, m, 0, roofY+0.08, cabZ-0.10, cabW*0.78)

	// Patrol-specific roof searchlight & rescue strobe lightbar.
	mhvcrAddBox(m.darkMetal, 0, roofY+0.12, cabZ+cabL*0.20, cabW*0.56, 0.08, 0.22)
	mhvcrAddBox(m.navRed, -cabW*0.20, roofY+0.18, cabZ+cabL*0.20, 0.28, 0.12, 0.16)
	mhvcrAddBox(m.emissive, 0, roofY+0.18, cabZ+cabL*0.20, 0.26, 0.12, 0.16)
	mhvcrAddBox(m.navRed, cabW*0.20, roofY+0.18, cabZ+cabL*0.20, 0.28, 0.12, 0.16)

	// Gimbaled forward searchlight.
	slZ := cabZ + cabL*0.34
	mhvcrAddCylinderY(m.metal, 0.35, roofY+0.08, slZ, 0.04, 0.04, 0.18, 8)
	mhvcrAddCylinderZ(m.darkMetal, 0.35, roofY+0.28, slZ, 0.14, 0.11, 0.24, 14)
	mhvcrAddCylinderZ(m.emissive, 0.35, roofY+0.28, slZ+0.12, 0.12, 0.12, 0.04, 14)

	// Coast-guard life rings mounted on port and starboard cabin flanks.
	for _, side := range []float64{-1.0, 1.0} {
		rx := side * (cabW*0.48 + 0.08)
		mhvcrAddTorusX(m.accent, rx, deckY+0.58, cabZ-0.55, 0.32, 0.08, 18, 10)
		// Reflective white grab bands on life ring.
		for _, a := range []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5} {
			mhvcrAddBox(m.hull, rx, deckY+0.58+math.Sin(a)*0.32, cabZ-0.55+math.Cos(a)*0.32, 0.18, 0.09, 0.09)
		}
	}

	// Forward bow spotlight pair.
	for _, side := range []float64{-1.0, 1.0} {
		mhvcrAddBox(m.darkMetal, side*0.72, deckY+0.14, halfL*0.72, 0.18, 0.14, 0.16)
		mhvcrAddBox(m.emissive, side*0.72, deckY+0.14, halfL*0.72+0.09, 0.14, 0.10, 0.04)
	}

	// Twin rear shrouded ducted fans + rudders.
	mhvcrAddDuctedFans(rng, m, 2.25, -halfL*0.58, deckY, 0.96, 0.72, rudderRad)

	// Side guardrails & mooring bollards.
	mhvcrAddGuardrailsAndBollards(m, halfW, halfL, deckY, -halfL*0.28, halfL*0.68, 0.78)
}

// ---------------------------------------------------------------------------
// Style 2: Olive-Drab Military Assault Landing Craft ("military")
// ---------------------------------------------------------------------------

func mhvcrBuildMilitary(rng *mhvcrRNG, m mhvcrMaterials, rudderRad float64) {
	halfW := 4.10
	halfL := 8.20
	skirtH := 0.98
	hullH := 0.76
	deckY := skirtH + hullH
	bowTaper := 0.08 // Broad squared-off assault bow for vehicle ramp

	mhvcrAddSkirt(rng, m, halfW, halfL, skirtH, bowTaper, 44)
	mhvcrAddHullDeck(m, halfW, halfL, skirtH, hullH, bowTaper)

	// Articulated hinged bow loading ramp at +Z with treadplate ribs and hydraulic rams.
	rampW := halfW * 1.18
	rampH := 1.48
	rampZ := halfL * 0.88
	rampPitch := -0.34 // Partially raised assault ramp angle
	mhvcrAddOrientedBox(m.hull, 0, deckY+rampH*0.42, rampZ, rampW, rampH, 0.22, 0, rampPitch, 0)
	mhvcrAddOrientedBox(m.deck, 0, deckY+rampH*0.42, rampZ-0.11, rampW*0.92, rampH*0.88, 0.06, 0, rampPitch, 0)
	// Horizontal traction ribs on inner ramp face.
	for r := 0; r < 5; r++ {
		off := -rampH*0.36 + float64(r)*rampH*0.18
		mhvcrAddOrientedBox(m.darkMetal, 0, deckY+rampH*0.42+off*math.Cos(rampPitch), rampZ-0.14+off*math.Sin(rampPitch), rampW*0.88, 0.06, 0.06, 0, rampPitch, 0)
	}
	// Twin hydraulic ramp lift arms & hinge lugs.
	for _, side := range []float64{-1.0, 1.0} {
		hx := side * (rampW*0.5 + 0.14)
		mhvcrAddBox(m.darkMetal, hx, deckY+0.26, rampZ-0.25, 0.26, 0.52, 0.54)
		mhvcrAddOrientedBox(m.metal, hx, deckY+0.78, rampZ-0.48, 0.10, 0.10, 1.35, 0, 0.42, 0)
	}

	// Twin armored side superstructures / armor cowls flanking the open central cargo well deck.
	cowlW := 1.42
	cowlL := 10.6
	cowlH := 1.24
	cowlZ := -0.45
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * (halfW - cowlW*0.58)
		// Main angled armor cowl body.
		mhvcrAddTaperedBox(m.hull, cx, deckY, cowlZ, cowlW, cowlL, cowlW*0.82, cowlL*0.94, cowlH, 0)
		// Sloped forward glacis armor cheek.
		mhvcrAddTaperedBox(m.darkMetal, cx, deckY, cowlZ+cowlL*0.52, cowlW*0.92, 1.25, cowlW*0.76, 0.45, cowlH*0.88, 0)
		// Side bolted armor skirt plates & louvered turbine intakes.
		for k := -2; k <= 2; k++ {
			pz := cowlZ + float64(k)*1.95
			mhvcrAddBox(m.darkMetal, cx+side*cowlW*0.48, deckY+cowlH*0.52, pz, 0.10, cowlH*0.58, 1.45)
			mhvcrAddBox(m.accent, cx+side*cowlW*0.50, deckY+cowlH*0.18, pz, 0.08, 0.16, 1.35)
		}
		// Forward armored sensor / weapon cupola mount on each cowl.
		mhvcrAddCylinderY(m.darkMetal, cx, deckY+cowlH, cowlZ+cowlL*0.36, 0.44, 0.36, 0.48, 14)
		mhvcrAddCylinderZ(m.metal, cx, deckY+cowlH+0.30, cowlZ+cowlL*0.36+0.62, 0.065, 0.055, 1.05, 10)
	}

	// Elevated starboard command cockpit pilothouse atop the starboard armor cowl.
	cabX := halfW - cowlW*0.58
	cabZ := 2.40
	cabW := 1.56
	cabL := 3.10
	cabH := 1.28
	cabBaseY := deckY + cowlH
	roofY := cabBaseY + cabH

	mhvcrAddTaperedBox(m.hull, cabX, cabBaseY, cabZ, cabW, cabL, cabW*0.84, cabL*0.84, cabH, 0)
	// Armored slit-visor windshield & side observation ports.
	mhvcrAddBox(m.glass, cabX, cabBaseY+cabH*0.64, cabZ+cabL*0.43, cabW*0.74, 0.36, 0.14)
	mhvcrAddBox(m.glass, cabX, cabBaseY+cabH*0.64, cabZ+0.05, cabW*0.90, 0.34, cabL*0.54)
	mhvcrAddBox(m.darkMetal, cabX, cabBaseY+cabH*0.84, cabZ+cabL*0.45, cabW*0.82, 0.10, 0.22)
	mhvcrAddWipers(m, cabX, cabBaseY+cabH*0.46, cabZ+cabL*0.48, cabW*0.66, -0.18)

	// Roof radar dome, antennas, and nav lights on command tower.
	mhvcrAddRoofRadarAndNav(rng, m, cabX, roofY, cabZ-0.15, cabW*0.84)

	// Port-side tactical spotlight & strobes.
	portX := -(halfW - cowlW*0.58)
	mhvcrAddBox(m.darkMetal, portX, deckY+cowlH+0.18, 3.60, 0.34, 0.28, 0.36)
	mhvcrAddBox(m.emissive, portX, deckY+cowlH+0.18, 3.80, 0.26, 0.20, 0.06)

	// Tactical cargo crates secured in well-deck with subtle deterministic offset.
	crateShift := (rng.Float64() - 0.5) * 0.45
	mhvcrAddBox(m.accent, -0.78, deckY+0.46, 0.60+crateShift, 1.10, 0.88, 1.45)
	mhvcrAddBox(m.darkMetal, -0.78, deckY+0.92, 0.60+crateShift, 1.14, 0.08, 1.48)
	mhvcrAddBox(m.accent, 0.82, deckY+0.38, -0.90-crateShift, 0.96, 0.72, 1.20)

	// Twin large shrouded military thrust fans + rudders.
	mhvcrAddDuctedFans(rng, m, 3.90, -halfL*0.66, deckY, 1.56, 1.18, rudderRad)

	// Side guardrails & mooring bollards.
	mhvcrAddGuardrailsAndBollards(m, halfW, halfL, deckY, -halfL*0.40, halfL*0.64, 0.92)
}

// ---------------------------------------------------------------------------
// Style 3: Civilian Passenger Air-Cushion Ferry ("ferry")
// ---------------------------------------------------------------------------

func mhvcrBuildFerry(rng *mhvcrRNG, m mhvcrMaterials, rudderRad float64) {
	halfW := 3.20
	halfL := 6.90
	skirtH := 0.82
	hullH := 0.62
	deckY := skirtH + hullH
	bowTaper := 0.24

	mhvcrAddSkirt(rng, m, halfW, halfL, skirtH, bowTaper, 40)
	mhvcrAddHullDeck(m, halfW, halfL, skirtH, hullH, bowTaper)

	// Elongated streamlined passenger saloon cabin.
	cabW := 4.40
	cabL := 7.60
	cabH := 1.62
	cabZ := 0.75
	roofY := deckY + cabH

	// Main passenger cabin lower white shell + cobalt-blue beltline stripe.
	mhvcrAddTaperedBox(m.hull, 0, deckY, cabZ, cabW, cabL, cabW*0.92, cabL*0.92, cabH*0.48, 0)
	mhvcrAddBox(m.accent, 0, deckY+cabH*0.26, cabZ, cabW*0.98, 0.28, cabL*0.96)

	// Upper cabin superstructure with row windows.
	mhvcrAddTaperedBox(m.hull, 0, deckY+cabH*0.48, cabZ-0.12, cabW*0.92, cabL*0.88, cabW*0.82, cabL*0.78, cabH*0.52, 0)
	// Swept panoramic forward bridge windshield.
	mhvcrAddTaperedBox(m.glass, 0, deckY+cabH*0.52, cabZ+cabL*0.38, cabW*0.82, 0.56, cabW*0.72, 0.24, cabH*0.42, 0)
	mhvcrAddWipers(m, 0, deckY+cabH*0.50, cabZ+cabL*0.48, cabW*0.72, -0.34)

	// Row of 6 panoramic passenger windows along both port and starboard cabin flanks.
	winCount := 6
	winStartZ := cabZ - cabL*0.32
	winEndZ := cabZ + cabL*0.26
	winPitch := (winEndZ - winStartZ) / float64(winCount-1)
	for i := 0; i < winCount; i++ {
		wz := winStartZ + float64(i)*winPitch
		mhvcrAddBox(m.glass, 0, deckY+cabH*0.70, wz, cabW*0.89, cabH*0.32, winPitch*0.72)
		// Crisp blue window trim frame below each window.
		mhvcrAddBox(m.accent, 0, deckY+cabH*0.52, wz, cabW*0.91, 0.06, winPitch*0.76)
	}

	// Raised forward bridge brow & cabin roof cap.
	mhvcrAddBox(m.hull, 0, roofY+0.05, cabZ-0.08, cabW*0.84, 0.10, cabL*0.80)
	mhvcrAddBox(m.accent, 0, roofY+0.06, cabZ-0.08, cabW*0.86, 0.06, cabL*0.76)

	// Roof HVAC pods and luggage rack rails.
	for _, hz := range []float64{cabZ - 1.65, cabZ + 0.15} {
		mhvcrAddBox(m.hull, 0, roofY+0.20, hz, 1.55, 0.22, 1.15)
		mhvcrAddBox(m.darkMetal, 0, roofY+0.21, hz, 1.40, 0.18, 0.95)
	}

	// Roof radar dome, antennas, and nav lights.
	mhvcrAddRoofRadarAndNav(rng, m, 0, roofY+0.10, cabZ+cabL*0.22, cabW*0.78)

	// Outdoor aft deck passenger seating benches behind the saloon cabin.
	seatZBase := cabZ - cabL*0.5 - 0.55
	for _, side := range []float64{-1.0, 1.0} {
		sx := side * 1.45
		// Bench legs.
		mhvcrAddBox(m.metal, sx-0.45, deckY+0.22, seatZBase, 0.07, 0.42, 0.44)
		mhvcrAddBox(m.metal, sx+0.45, deckY+0.22, seatZBase, 0.07, 0.42, 0.44)
		// Blue molded bench seat & backrest.
		mhvcrAddBox(m.accent, sx, deckY+0.44, seatZBase, 1.18, 0.09, 0.48)
		mhvcrAddBox(m.accent, sx, deckY+0.72, seatZBase+0.20, 1.18, 0.42, 0.08)
	}

	// Illuminated deck courtesy lamps along cabin eaves.
	for _, side := range []float64{-1.0, 1.0} {
		for _, lz := range []float64{cabZ - 2.1, cabZ + 0.2, cabZ + 2.1} {
			mhvcrAddBox(m.emissive, side*(cabW*0.44), roofY-0.06, lz, 0.08, 0.07, 0.26)
		}
	}

	// Forward bow docking headlights.
	for _, side := range []float64{-1.0, 1.0} {
		mhvcrAddBox(m.darkMetal, side*0.95, deckY+0.16, halfL*0.76, 0.22, 0.14, 0.18)
		mhvcrAddBox(m.emissive, side*0.95, deckY+0.16, halfL*0.76+0.10, 0.18, 0.10, 0.04)
	}

	// Twin rear shrouded ferry propulsion fans + rudders.
	mhvcrAddDuctedFans(rng, m, 3.05, -halfL*0.64, deckY, 1.24, 0.92, rudderRad)

	// Side guardrails & mooring bollards.
	mhvcrAddGuardrailsAndBollards(m, halfW, halfL, deckY, -halfL*0.42, halfL*0.72, 0.86)
}

// ---------------------------------------------------------------------------
// Mesh primitive helpers
// ---------------------------------------------------------------------------

func mhvcrAddPlanformBand(sm *mhvcrSubmesh, halfW0, halfL0, halfW1, halfL1, y0, y1, bowTaper float64, segs int) {
	if segs < 8 {
		segs = 16
	}
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		x0, z0, nx0, nz0 := mhvcrHullPoint(u, halfW0, halfL0, bowTaper)
		x1, z1, nx1, nz1 := mhvcrHullPoint(u, halfW1, halfL1, bowTaper)

		dx := (x1-x0)*nx0 + (z1-z0)*nz0
		dy := y1 - y0
		snx, sny, snz := mhvcrNormalize3(nx0*dy, -dx, nz0*dy)
		snx1, sny1, snz1 := mhvcrNormalize3(nx1*dy, -dx, nz1*dy)

		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(snx), Y: float32(sny), Z: float32(snz)},
			math3d.Vec3{X: float32(snx1), Y: float32(sny1), Z: float32(snz1)},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(u * 6.0), Y: float32(y0)},
			math3d.Vec2{X: float32(u * 6.0), Y: float32(y1)},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, d, c, a, b, d)
	}
}

func mhvcrAddPlanformCap(sm *mhvcrSubmesh, halfW, halfL, y, bowTaper float64, segs int, up bool) {
	if segs < 8 {
		segs = 16
	}
	ny := float32(-1.0)
	if up {
		ny = 1.0
	}
	centerIdx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: 0, Y: float32(y), Z: 0})
	sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: ny, Z: 0})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	ringBase := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		px, pz, _, _ := mhvcrHullPoint(u, halfW, halfL, bowTaper)
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(y), Z: float32(pz)})
		sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: ny, Z: 0})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(px/(2*halfW) + 0.5), Y: float32(pz/(2*halfL) + 0.5)})
	}
	for i := 0; i < segs; i++ {
		a := ringBase + uint32(i)
		b := ringBase + uint32(i+1)
		if up {
			sm.indices = append(sm.indices, centerIdx, b, a)
		} else {
			sm.indices = append(sm.indices, centerIdx, a, b)
		}
	}
}

func mhvcrAppendQuad(sm *mhvcrSubmesh, p0, p1, p2, p3, n mhvcrVec3, u0, v0, u1, v1 float32) {
	base := uint32(len(sm.positions))
	nx, ny, nz := mhvcrNormalize3(n.x, n.y, n.z)
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
		math3d.Vec3{X: float32(p3.x), Y: float32(p3.y), Z: float32(p3.z)},
	)
	sm.normals = append(sm.normals, nv, nv, nv, nv)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mhvcrAddBox(sm *mhvcrSubmesh, cx, cy, cz, w, h, d float64) {
	mhvcrAddOrientedBox(sm, cx, cy, cz, w, h, d, 0, 0, 0)
}

func mhvcrAddOrientedBox(sm *mhvcrSubmesh, cx, cy, cz, w, h, d, yaw, pitch, roll float64) {
	ux, uy, uz := mhvcrBasisFromEuler(yaw, pitch, roll)
	c := mhvcrVec3{cx, cy, cz}
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	pt := func(lx, ly, lz float64) mhvcrVec3 {
		return mhvcrAdd(c, mhvcrAdd(mhvcrAdd(mhvcrScale(ux, lx), mhvcrScale(uy, ly)), mhvcrScale(uz, lz)))
	}

	// +Z front
	mhvcrAppendQuad(sm, pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), uz, 0, 0, float32(w), float32(h))
	// -Z back
	mhvcrAppendQuad(sm, pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mhvcrScale(uz, -1), 0, 0, float32(w), float32(h))
	// +X right
	mhvcrAppendQuad(sm, pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ux, 0, 0, float32(d), float32(h))
	// -X left
	mhvcrAppendQuad(sm, pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mhvcrScale(ux, -1), 0, 0, float32(d), float32(h))
	// +Y top
	mhvcrAppendQuad(sm, pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), uy, 0, 0, float32(w), float32(d))
	// -Y bottom
	mhvcrAppendQuad(sm, pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mhvcrScale(uy, -1), 0, 0, float32(w), float32(d))
}

func mhvcrAddTaperedBox(sm *mhvcrSubmesh, cx, baseY, cz, bw, bd, tw, td, h, yaw float64) {
	ux, _, uz := mhvcrBasisFromEuler(yaw, 0, 0)
	pt := func(lx, y, lz float64) mhvcrVec3 {
		return mhvcrVec3{
			x: cx + ux.x*lx + uz.x*lz,
			y: y,
			z: cz + ux.z*lx + uz.z*lz,
		}
	}

	b0 := pt(-bw*0.5, baseY, bd*0.5)
	b1 := pt(bw*0.5, baseY, bd*0.5)
	b2 := pt(bw*0.5, baseY, -bd*0.5)
	b3 := pt(-bw*0.5, baseY, -bd*0.5)

	t0 := pt(-tw*0.5, baseY+h, td*0.5)
	t1 := pt(tw*0.5, baseY+h, td*0.5)
	t2 := pt(tw*0.5, baseY+h, -td*0.5)
	t3 := pt(-tw*0.5, baseY+h, -td*0.5)

	addFace := func(p0, p1, p2, p3 mhvcrVec3, uSpan float64) {
		nx, ny, nz := mhvcrTriNormal(p0, p1, p2)
		mhvcrAppendQuad(sm, p0, p1, p2, p3, mhvcrVec3{nx, ny, nz}, 0, 0, float32(uSpan), float32(h))
	}
	addFace(b0, b1, t1, t0, bw)
	addFace(b1, b2, t2, t1, bd)
	addFace(b2, b3, t3, t2, bw)
	addFace(b3, b0, t0, t3, bd)
	mhvcrAppendQuad(sm, t0, t1, t2, t3, mhvcrVec3{0, 1, 0}, 0, 0, float32(tw), float32(td))
	mhvcrAppendQuad(sm, b3, b2, b1, b0, mhvcrVec3{0, -1, 0}, 0, 0, float32(bw), float32(bd))
}

func mhvcrAddCylinderY(sm *mhvcrSubmesh, cx, baseY, cz, rBottom, rTop, h float64, segs int) {
	if segs < 6 {
		segs = 12
	}
	base := uint32(len(sm.positions))
	dr := rBottom - rTop
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		nx, ny, nz := mhvcrNormalize3(ca*h, dr, sa*h)

		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(cx + ca*rBottom), Y: float32(baseY), Z: float32(cz + sa*rBottom)},
			math3d.Vec3{X: float32(cx + ca*rTop), Y: float32(baseY + h), Z: float32(cz + sa*rTop)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: float32(h)},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, d, c, a, b, d)
	}
	// Top & bottom caps.
	if rTop > 1e-4 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx), Y: float32(baseY + h), Z: float32(cz)})
		sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		rb := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx + math.Cos(a)*rTop), Y: float32(baseY + h), Z: float32(cz + math.Sin(a)*rTop)})
			sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a)), Y: float32(0.5 + 0.5*math.Sin(a))})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, rb+uint32(i+1), rb+uint32(i))
		}
	}
	if rBottom > 1e-4 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz)})
		sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		rb := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx + math.Cos(a)*rBottom), Y: float32(baseY), Z: float32(cz + math.Sin(a)*rBottom)})
			sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a)), Y: float32(0.5 + 0.5*math.Sin(a))})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, rb+uint32(i), rb+uint32(i+1))
		}
	}
}

func mhvcrAddCylinderZ(sm *mhvcrSubmesh, cx, cy, cz, rBack, rFront, length float64, segs int) {
	if segs < 6 {
		segs = 12
	}
	z0 := cz - length*0.5
	z1 := cz + length*0.5
	dr := rBack - rFront
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		nx, ny, nz := mhvcrNormalize3(ca*length, sa*length, dr)

		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(cx + ca*rBack), Y: float32(cy + sa*rBack), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + ca*rFront), Y: float32(cy + sa*rFront), Z: float32(z1)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, d, b, a, c, d)
	}
	// Front & back caps.
	if rFront > 1e-4 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)})
		sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		rb := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx + math.Cos(a)*rFront), Y: float32(cy + math.Sin(a)*rFront), Z: float32(z1)})
			sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a)), Y: float32(0.5 + 0.5*math.Sin(a))})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, rb+uint32(i), rb+uint32(i+1))
		}
	}
	if rBack > 1e-4 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)})
		sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		rb := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx + math.Cos(a)*rBack), Y: float32(cy + math.Sin(a)*rBack), Z: float32(z0)})
			sm.normals = append(sm.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a)), Y: float32(0.5 + 0.5*math.Sin(a))})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, rb+uint32(i+1), rb+uint32(i))
		}
	}
}

func mhvcrAddCylinderX(sm *mhvcrSubmesh, cx, cy, cz, r0, r1, length float64, segs int) {
	if segs < 6 {
		segs = 10
	}
	x0 := cx - length*0.5
	x1 := cx + length*0.5
	dr := r0 - r1
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		nx, ny, nz := mhvcrNormalize3(dr, ca*length, sa*length)
		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(x0), Y: float32(cy + ca*r0), Z: float32(cz + sa*r0)},
			math3d.Vec3{X: float32(x1), Y: float32(cy + ca*r1), Z: float32(cz + sa*r1)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
			math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, c, d, a, d, b)
	}
}

func mhvcrAddHollowCylinderZ(sm *mhvcrSubmesh, cx, cy, cz, rOuter, rInner, length float64, segs int) {
	if segs < 8 {
		segs = 16
	}
	z0 := cz - length*0.5
	z1 := cz + length*0.5

	// Outer wall.
	outBase := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(cx + ca*rOuter), Y: float32(cy + sa*rOuter), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + ca*rOuter), Y: float32(cy + sa*rOuter), Z: float32(z1)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(ca), Y: float32(sa), Z: 0},
			math3d.Vec3{X: float32(ca), Y: float32(sa), Z: 0},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(u * 2.0), Y: 0},
			math3d.Vec2{X: float32(u * 2.0), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		a := outBase + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, d, b, a, c, d)
	}

	// Inner wall (inward normals).
	inBase := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(cx + ca*rInner), Y: float32(cy + sa*rInner), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + ca*rInner), Y: float32(cy + sa*rInner), Z: float32(z1)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(-ca), Y: float32(-sa), Z: 0},
			math3d.Vec3{X: float32(-ca), Y: float32(-sa), Z: 0},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(u * 2.0), Y: 0},
			math3d.Vec2{X: float32(u * 2.0), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		a := inBase + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, b, d, a, d, c)
	}

	// Front & back annular end rings.
	addRing := func(z float64, nz float32) {
		rBase := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			a := u * 2.0 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			sm.positions = append(sm.positions,
				math3d.Vec3{X: float32(cx + ca*rInner), Y: float32(cy + sa*rInner), Z: float32(z)},
				math3d.Vec3{X: float32(cx + ca*rOuter), Y: float32(cy + sa*rOuter), Z: float32(z)},
			)
			sm.normals = append(sm.normals,
				math3d.Vec3{X: 0, Y: 0, Z: nz},
				math3d.Vec3{X: 0, Y: 0, Z: nz},
			)
			sm.uvs = append(sm.uvs,
				math3d.Vec2{X: float32(u), Y: 0},
				math3d.Vec2{X: float32(u), Y: 1},
			)
		}
		for i := 0; i < segs; i++ {
			a := rBase + uint32(i*2)
			b := a + 1
			c := a + 2
			d := a + 3
			if nz > 0 {
				sm.indices = append(sm.indices, a, b, d, a, d, c)
			} else {
				sm.indices = append(sm.indices, a, d, b, a, c, d)
			}
		}
	}
	addRing(z1, 1)
	addRing(z0, -1)
}

func mhvcrAddTorusZ(sm *mhvcrSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			nx, ny, nz := mhvcrNormalize3(cp*ct, cp*st, sp)
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
}

func mhvcrAddTorusY(sm *mhvcrSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx, ny, nz := mhvcrNormalize3(cp*ct, sp, cp*st)
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, c, b, a, d, c)
		}
	}
}

func mhvcrAddTorusX(sm *mhvcrSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + minorR*sp
			py := cy + r*st
			pz := cz + r*ct
			nx, ny, nz := mhvcrNormalize3(sp, cp*st, cp*ct)
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, c, b, a, d, c)
		}
	}
}

func mhvcrAddEllipsoid(sm *mhvcrSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx, ny, nz := mhvcrNormalize3(sp*ct/math.Max(rx, 1e-4), cp/math.Max(ry, 1e-4), sp*st/math.Max(rz, 1e-4))
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, c, b, a, d, c)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, color, deterministic PRNG & atomic IO helpers
// ---------------------------------------------------------------------------

func mhvcrSignedPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

func mhvcrBasisFromEuler(yaw, pitch, roll float64) (mhvcrVec3, mhvcrVec3, mhvcrVec3) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	ux := mhvcrVec3{
		x: cy*cr + sy*sp*sr,
		y: cp * sr,
		z: -sy*cr + cy*sp*sr,
	}
	uy := mhvcrVec3{
		x: -cy*sr + sy*sp*cr,
		y: cp * cr,
		z: sy*sr + cy*sp*cr,
	}
	uz := mhvcrVec3{
		x: sy * cp,
		y: -sp,
		z: cy * cp,
	}
	return mhvcrNormalizeVec(ux), mhvcrNormalizeVec(uy), mhvcrNormalizeVec(uz)
}

func mhvcrAdd(a, b mhvcrVec3) mhvcrVec3           { return mhvcrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mhvcrSub(a, b mhvcrVec3) mhvcrVec3           { return mhvcrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mhvcrScale(a mhvcrVec3, s float64) mhvcrVec3 { return mhvcrVec3{a.x * s, a.y * s, a.z * s} }

func mhvcrNormalizeVec(v mhvcrVec3) mhvcrVec3 {
	nx, ny, nz := mhvcrNormalize3(v.x, v.y, v.z)
	return mhvcrVec3{nx, ny, nz}
}

func mhvcrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mhvcrTriNormal(a, b, c mhvcrVec3) (float64, float64, float64) {
	u := mhvcrSub(b, a)
	v := mhvcrSub(c, a)
	return mhvcrNormalize3(
		u.y*v.z-u.z*v.y,
		u.z*v.x-u.x*v.z,
		u.x*v.y-u.y*v.x,
	)
}

func mhvcrHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mhvcrSRGBToLinear(float64(r) / 255.0),
		mhvcrSRGBToLinear(float64(g) / 255.0),
		mhvcrSRGBToLinear(float64(b) / 255.0),
	}
}

func mhvcrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhvcrVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mhvcrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhvcrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

type mhvcrRNG struct {
	state uint64
}

func mhvcrNewRNG(seed int64) *mhvcrRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mhvcrRNG{state: s}
}

func (r *mhvcrRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mhvcrRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mhvcrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhovercraftboat-*.tmp")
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
