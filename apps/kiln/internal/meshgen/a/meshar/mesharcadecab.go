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
	marbDefaultStyle   = "upright"
	marbDefaultPlayers = 2
	marbDefaultSeed    = int64(1)
)

var MesharcadecabCommand = &clikit.Command{
	Name:    "mesharcadecab",
	Summary: "Generate procedural arcade cabinet GLBs (upright, candy, racer)",
	Define:  marbDefine,
}

type marbOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Players int
	Stool   bool
	Seed    int64
}

type marbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Players   int        `json:"players"`
	Stool     bool       `json:"stool"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type marbResult struct {
	clikit.Result
	marbReport
}

func marbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		players int
		stool   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", marbDefaultStyle, "arcade cabinet `style`: upright, candy, or racer")
	fs.Float64Var(&width, "width", 0, "cabinet `width` along X in meters (0 uses style default, else 0.40..2.60)")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` along Z in meters (0 uses style default, else 0.40..2.80)")
	fs.Float64Var(&height, "height", 0, "overall cabinet `height` along Y in meters (0 uses style default, else 0.80..2.60)")
	fs.IntVar(&players, "players", marbDefaultPlayers, "player station `count` (1 or 2; single- or twin-seat for racer)")
	fs.BoolVar(&stool, "stool", true, "include matching cushioned arcade stool(s) for candy cabinets")
	fs.Int64Var(&seed, "seed", marbDefaultSeed, "deterministic PRNG `seed` for accent hues and screen/button variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arcadecab takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arcadecab needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !marbValidStyle(style) {
			return clikit.Usagef("-style must be upright, candy, or racer, got %q", style)
		}

		if !marbIsFinite(width) || width < 0 || (width > 0 && (width < 0.40 || width > 2.60)) {
			return clikit.Usagef("-width must be 0 or in [0.40, 2.60], got %v", width)
		}
		if !marbIsFinite(depth) || depth < 0 || (depth > 0 && (depth < 0.40 || depth > 2.80)) {
			return clikit.Usagef("-depth must be 0 or in [0.40, 2.80], got %v", depth)
		}
		if !marbIsFinite(height) || height < 0 || (height > 0 && (height < 0.80 || height > 2.60)) {
			return clikit.Usagef("-height must be 0 or in [0.80, 2.60], got %v", height)
		}
		if players < 1 || players > 2 {
			return clikit.Usagef("-players must be 1 or 2, got %d", players)
		}

		opts := marbOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Players: players,
			Stool:   stool,
			Seed:    seed,
		}

		rep, err := marbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "mesharcadecab"},
			marbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, players=%d, stool=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Players, rep.Stool, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func marbValidStyle(style string) bool {
	switch style {
	case "upright", "candy", "racer":
		return true
	default:
		return false
	}
}

func marbDefaultDims(style string, players int) (w, d, h float64) {
	switch style {
	case "candy":
		return 0.74, 0.90, 1.46
	case "racer":
		if players == 1 {
			return 0.86, 1.68, 1.92
		}
		return 1.64, 1.68, 1.92
	default: // upright
		return 0.68, 0.80, 1.78
	}
}

// marbRNG is a deterministic splitmix64 PRNG for accent hues and minor finish variation.
type marbRNG struct {
	state uint64
}

func marbNewRNG(seed int64) *marbRNG {
	return &marbRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *marbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *marbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *marbRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// marbParts holds per-material procedural mesh builders.
type marbParts struct {
	cabinet marbBuilder
	accent  marbBuilder
	bezel   marbBuilder
	chrome  marbBuilder
	cushion marbBuilder
	buttonA marbBuilder
	buttonB marbBuilder
	buttonC marbBuilder
	marquee marbBuilder
	screen  marbBuilder
}

func marbBuildScene(opts marbOptions) (*scenemodel.Built, marbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = marbDefaultStyle
	}
	if !marbValidStyle(style) {
		return nil, marbReport{}, fmt.Errorf("gen mesh arcadecab: unsupported style %q", opts.Style)
	}
	players := opts.Players
	if players == 0 {
		players = marbDefaultPlayers
	}
	if players < 1 || players > 2 {
		return nil, marbReport{}, fmt.Errorf("gen mesh arcadecab: players must be 1 or 2, got %d", opts.Players)
	}

	defW, defD, defH := marbDefaultDims(style, players)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if !marbIsFinite(w) || w < 0.40 || w > 2.60 {
		return nil, marbReport{}, fmt.Errorf("gen mesh arcadecab: width must be in [0.40, 2.60], got %v", w)
	}
	if !marbIsFinite(d) || d < 0.40 || d > 2.80 {
		return nil, marbReport{}, fmt.Errorf("gen mesh arcadecab: depth must be in [0.40, 2.80], got %v", d)
	}
	if !marbIsFinite(h) || h < 0.80 || h > 2.60 {
		return nil, marbReport{}, fmt.Errorf("gen mesh arcadecab: height must be in [0.80, 2.60], got %v", h)
	}

	rng := marbNewRNG(opts.Seed)
	var p marbParts
	hasStool := style == "candy" && opts.Stool

	switch style {
	case "upright":
		marbBuildUpright(&p, w, d, h, players)
	case "candy":
		marbBuildCandy(&p, w, d, h, players, opts.Stool)
	case "racer":
		marbBuildRacer(&p, w, d, h, players)
	}

	builders := []*marbBuilder{
		&p.cabinet, &p.accent, &p.bezel, &p.chrome, &p.cushion,
		&p.buttonA, &p.buttonB, &p.buttonC, &p.marquee, &p.screen,
	}

	// Ground cleanly on y = 0 and center horizontally on X and Z.
	var minV, maxV [3]float64
	hasVerts := false
	for _, b := range builders {
		for _, pos := range b.positions {
			x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
			if !hasVerts {
				minV = [3]float64{x, y, z}
				maxV = minV
				hasVerts = true
			} else {
				if x < minV[0] {
					minV[0] = x
				}
				if y < minV[1] {
					minV[1] = y
				}
				if z < minV[2] {
					minV[2] = z
				}
				if x > maxV[0] {
					maxV[0] = x
				}
				if y > maxV[1] {
					maxV[1] = y
				}
				if z > maxV[2] {
					maxV[2] = z
				}
			}
		}
	}
	if !hasVerts {
		return nil, marbReport{}, errors.New("gen mesh arcadecab: generated empty mesh")
	}

	cx := 0.5 * (minV[0] + maxV[0])
	cz := 0.5 * (minV[2] + maxV[2])
	shiftY := -minV[1]

	for _, b := range builders {
		for i := range b.positions {
			b.positions[i] = math3d.Vec3{
				X: float32(float64(b.positions[i].X) - cx),
				Y: float32(float64(b.positions[i].Y) + shiftY),
				Z: float32(float64(b.positions[i].Z) - cz),
			}
		}
	}

	mats := marbMaterials(style, rng)
	slots := []struct {
		builder *marbBuilder
		mat     scenemodel.Material
	}{
		{&p.cabinet, mats.cabinet},
		{&p.accent, mats.accent},
		{&p.bezel, mats.bezel},
		{&p.chrome, mats.chrome},
		{&p.cushion, mats.cushion},
		{&p.buttonA, mats.buttonA},
		{&p.buttonB, mats.buttonB},
		{&p.buttonC, mats.buttonC},
		{&p.marquee, mats.marquee},
		{&p.screen, mats.screen},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	var bMin, bMax [3]float64
	hasBounds := false

	for _, s := range slots {
		if len(s.builder.indices) == 0 {
			continue
		}
		mesh := s.builder.toMesh()
		for _, pos := range mesh.Positions {
			x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
			if !hasBounds {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				hasBounds = true
			} else {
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("arcadecab_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, marbReport{}, fmt.Errorf("gen mesh arcadecab: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: node.Name,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := marbReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Players:   players,
		Stool:     hasStool,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: marbCleanVec3(bMin),
		BoundsMax: marbCleanVec3(bMax),
	}
	return built, rep, nil
}

func marbWriteGLB(outPath string, opts marbOptions) (marbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return marbReport{}, errors.New("gen mesh arcadecab: output path is required")
	}

	built, rep, err := marbBuildScene(opts)
	if err != nil {
		return marbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marbReport{}, fmt.Errorf("gen mesh arcadecab: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marbReport{}, fmt.Errorf("gen mesh arcadecab: mkdir: %w", err)
	}
	if err := marbWriteFileAtomic(outPath, glbBytes); err != nil {
		return marbReport{}, fmt.Errorf("gen mesh arcadecab: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type marbMaterialSet struct {
	cabinet scenemodel.Material
	accent  scenemodel.Material
	bezel   scenemodel.Material
	chrome  scenemodel.Material
	cushion scenemodel.Material
	buttonA scenemodel.Material
	buttonB scenemodel.Material
	buttonC scenemodel.Material
	marquee scenemodel.Material
	screen  scenemodel.Material
}

func marbMaterials(style string, rng *marbRNG) marbMaterialSet {
	tint := rng.rangeF(-0.025, 0.025)

	var cabRGB, accRGB, cushRGB, marqRGB, marqEm, scrRGB, scrEm [3]float64
	var cabMetal, cabRough float32

	switch style {
	case "candy":
		// Sega Astro City warm glossy white fiberglass + emerald mint stripe + burgundy stool vinyl.
		cabRGB = [3]float64{0.93 + tint*0.3, 0.92 + tint*0.3, 0.89}
		cabMetal, cabRough = 0.04, 0.18
		accRGB = [3]float64{0.08, 0.66 + tint, 0.42 - tint*0.5}
		cushRGB = [3]float64{0.58 + tint, 0.10, 0.14}
		marqRGB = [3]float64{0.96, 0.98, 1.00}
		marqEm = [3]float64{0.82, 0.94, 0.88}
		scrRGB = [3]float64{0.12, 0.34, 0.56}
		scrEm = [3]float64{0.16, 0.52, 0.84}
	case "racer":
		// Motorsport crimson red racing shell + racing amber stripe + charcoal bucket seat vinyl.
		cabRGB = [3]float64{0.72 + tint, 0.10, 0.12}
		cabMetal, cabRough = 0.16, 0.22
		accRGB = [3]float64{0.92, 0.70 + tint, 0.08}
		cushRGB = [3]float64{0.13, 0.14, 0.17}
		marqRGB = [3]float64{1.00, 0.86, 0.28}
		marqEm = [3]float64{0.95, 0.68, 0.16}
		scrRGB = [3]float64{0.16, 0.44, 0.72}
		scrEm = [3]float64{0.20, 0.56, 0.90}
	default: // upright
		// Classic 80s midnight-cobalt lacquer + neon magenta/gold T-molding + glowing cyan/amber marquee.
		cabRGB = [3]float64{0.09 + tint*0.5, 0.16 + tint*0.5, 0.34}
		cabMetal, cabRough = 0.08, 0.26
		accRGB = [3]float64{0.92, 0.24 + tint, 0.52 - tint}
		cushRGB = [3]float64{0.16, 0.17, 0.20}
		marqRGB = [3]float64{1.00, 0.78, 0.26}
		marqEm = [3]float64{0.98, 0.62, 0.18}
		scrRGB = [3]float64{0.10, 0.42, 0.58}
		scrEm = [3]float64{0.14, 0.64, 0.86}
	}

	return marbMaterialSet{
		cabinet: scenemodel.Material{
			Name:      "cabinet_lacquer",
			BaseColor: marbVec4(cabRGB),
			Metallic:  cabMetal,
			Roughness: cabRough,
		},
		accent: scenemodel.Material{
			Name:      "trim_accent",
			BaseColor: marbVec4(accRGB),
			Metallic:  0.06,
			Roughness: 0.30,
		},
		bezel: scenemodel.Material{
			Name:      "matte_bezel",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
			Metallic:  0.05,
			Roughness: 0.78,
		},
		chrome: scenemodel.Material{
			Name:      "chrome_trim",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
			Metallic:  0.94,
			Roughness: 0.18,
		},
		cushion: scenemodel.Material{
			Name:      "vinyl_cushion",
			BaseColor: marbVec4(cushRGB),
			Metallic:  0.02,
			Roughness: 0.72,
		},
		buttonA: scenemodel.Material{
			Name:      "button_red",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.15, Z: 0.16, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.20,
		},
		buttonB: scenemodel.Material{
			Name:      "button_blue",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.40, Z: 0.90, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.20,
		},
		buttonC: scenemodel.Material{
			Name:      "button_yellow",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.10, W: 1.0},
			Metallic:  0.04,
			Roughness: 0.22,
		},
		marquee: scenemodel.Material{
			Name:      "marquee_glow",
			BaseColor: marbVec4(marqRGB),
			Metallic:  0.04,
			Roughness: 0.14,
			Emissive:  marbVec3(marqEm),
		},
		screen: scenemodel.Material{
			Name:      "crt_screen",
			BaseColor: marbVec4(scrRGB),
			Metallic:  0.05,
			Roughness: 0.10,
			Emissive:  marbVec3(scrEm),
		},
	}
}

// ============================================================================
// Style 1: Classic 1980s Upright Arcade Cabinet
// ============================================================================

// marbBuildUpright builds a classic 80s stand-up arcade cabinet with curved side panels,
// backlit overhead marquee, recessed angled CRT, 2P joystick/button deck, speaker grille, and coin door.
func marbBuildUpright(p *marbParts, w, d, h float64, players int) {
	sideT := math.Max(0.022, w*0.042)
	innerW := w - 2*sideT
	halfW := w * 0.5
	halfInnerW := innerW * 0.5
	zBack := -d * 0.5

	// Classic 80s upright side-panel silhouette (y, zBack, zFront).
	// Front faces +Z; control deck overhangs at y=0.47..0.54H, marquee visor overhangs at y=0.84..0.95H.
	profile := [][3]float64{
		{0.015 * h, zBack, 0.30 * d},
		{0.060 * h, zBack, 0.33 * d},
		{0.440 * h, zBack, 0.36 * d},
		{0.475 * h, zBack, 0.50 * d},
		{0.535 * h, zBack, 0.50 * d},
		{0.555 * h, zBack, 0.35 * d},
		{0.785 * h, zBack, 0.25 * d},
		{0.835 * h, zBack, 0.43 * d},
		{0.945 * h, zBack, 0.47 * d},
		{0.975 * h, zBack, 0.43 * d},
		{1.000 * h, zBack + 0.04*d, 0.12 * d},
		{0.985 * h, zBack, -0.45 * d},
	}

	// Left and right carved side panels.
	p.cabinet.addProfileStripX(-halfW, -halfInnerW, profile)
	p.cabinet.addProfileStripX(halfInnerW, halfW, profile)

	// Continuous neon T-molding along the front edge of both side panels.
	tmR := math.Max(0.006, sideT*0.26)
	for _, sx := range []float64{-halfW + sideT*0.5, halfW - sideT*0.5} {
		for i := 0; i < len(profile)-2; i++ {
			a := [3]float64{sx, profile[i][0], profile[i][2]}
			b := [3]float64{sx, profile[i+1][0], profile[i+1][2]}
			p.accent.addTube(a, b, tmR, tmR, 6, true, true)
		}
	}

	// Retro diagonal geometric side-art stripes embossed on outer side panels.
	for _, sign := range []float64{-1, 1} {
		ox := sign * (halfW + 0.0025)
		p.accent.addOrientedBox(
			[3]float64{ox, 0.34 * h, -0.08 * d},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.86, 0.51},
			[3]float64{0, -0.51, 0.86},
			0.0025, 0.24*h, 0.055*d,
		)
		p.accent.addOrientedBox(
			[3]float64{ox, 0.66 * h, -0.14 * d},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.78, 0.62},
			[3]float64{0, -0.62, 0.78},
			0.0025, 0.16*h, 0.042*d,
		)
	}

	// Leveling feet under the base plinth.
	footH := 0.015 * h
	footR := math.Max(0.018, w*0.032)
	for _, fx := range []float64{-halfInnerW + footR, halfInnerW - footR} {
		for _, fz := range []float64{zBack + 0.08*d, 0.24 * d} {
			p.chrome.addTube([3]float64{fx, 0, fz}, [3]float64{fx, footH, fz}, footR, footR*0.85, 10, true, true)
		}
	}

	// Lower cabinet carcass, rear wall, and top roof.
	p.cabinet.addBox(0, 0.245*h, -0.08*d, innerW, 0.46*h, 0.84*d)
	p.cabinet.addBox(0, 0.73*h, zBack+0.04*d, innerW, 0.52*h, 0.08*d)
	p.cabinet.addBox(0, 0.985*h, -0.02*d, innerW, 0.03*h, 0.90*d)

	// Recessed dark kickplate at bottom front.
	p.bezel.addBox(0, 0.042*h, 0.315*d, innerW*0.96, 0.056*h, 0.025*d)

	// Classic dual-slot coin-return door on lower front panel.
	marbAddCoinDoor(p, 0, 0.265*h, 0.342*d, innerW*0.56, 0.28*h)

	// Control deck housing (angled toward player) + joysticks & buttons.
	deckY := 0.515 * h
	deckFrontZ := 0.495 * d
	deckBackZ := 0.24 * d
	deckDepth := deckFrontZ - deckBackZ
	deckCenterZ := 0.5 * (deckFrontZ + deckBackZ)
	deckTilt := 0.16 // radians sloped down toward player (+Z)
	ayDeck := [3]float64{0, math.Cos(deckTilt), math.Sin(deckTilt)}
	azDeck := [3]float64{0, -math.Sin(deckTilt), math.Cos(deckTilt)}

	// Solid deck box & angled wrist panel.
	p.cabinet.addBox(0, 0.488*h, 0.38*d, innerW, 0.055*h, 0.24*d)
	p.bezel.addOrientedBox(
		[3]float64{0, deckY, deckCenterZ},
		[3]float64{1, 0, 0}, ayDeck, azDeck,
		halfInnerW*0.99, 0.012*h, deckDepth*0.50,
	)
	// Chrome front wrist lip strip.
	p.chrome.addBox(0, 0.502*h, deckFrontZ+0.004, innerW*0.98, 0.016*h, 0.012)

	// Player joystick & 6-button clusters on the angled control deck.
	marbAddControlDeckControls(p, 0, deckY+0.012*h, deckCenterZ+0.01*d, innerW*0.90, deckDepth*0.76, ayDeck, azDeck, players)

	// Recessed angled CRT screen bay & matte-black bezel.
	scrTilt := 0.36 // ~21 deg reclined
	scrCenter := [3]float64{0, 0.685 * h, 0.165 * d}
	scrW := innerW * 0.80
	scrH := 0.22 * h
	ayScr := [3]float64{0, math.Cos(scrTilt), math.Sin(scrTilt)}
	azScr := [3]float64{0, -math.Sin(scrTilt), math.Cos(scrTilt)}

	// Outer matte bezel surround.
	p.bezel.addOrientedBox(
		[3]float64{scrCenter[0], scrCenter[1], scrCenter[2] - 0.02*d},
		[3]float64{1, 0, 0}, ayScr, azScr,
		halfInnerW*0.99, scrH*0.66, 0.035*d,
	)
	// Gently convex emissive 4:3 CRT glass tube.
	marbAddCurvedScreen(&p.screen, scrCenter, [3]float64{1, 0, 0}, ayScr, azScr, scrW, scrH, 0.022*d, 10, 8)
	// Inner thin bezel picture frame around the CRT edges.
	marbAddScreenFrame(&p.bezel, scrCenter, [3]float64{1, 0, 0}, ayScr, azScr, scrW, scrH, 0.022*w, 0.028*d)

	// Angled underside speaker panel right above the CRT bay.
	spkY := 0.818 * h
	spkZ := 0.315 * d
	p.bezel.addOrientedBox(
		[3]float64{0, spkY, spkZ},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.90, -0.43},
		[3]float64{0, 0.43, 0.90},
		halfInnerW*0.98, 0.012*h, 0.09*d,
	)
	// Twin speaker grille louver bars.
	for _, sx := range []float64{-innerW * 0.26, innerW * 0.26} {
		for s := -2; s <= 2; s++ {
			p.chrome.addBox(sx, spkY-0.008*h+float64(s)*0.004*h, spkZ+0.01*d+float64(s)*0.012*d, innerW*0.26, 0.0035*h, 0.006*d)
		}
	}

	// Glowing backlit overhead marquee box with top & bottom chrome retainer strips.
	marqTilt := -0.22 // slight downward angle toward standing player
	marqCenter := [3]float64{0, 0.895 * h, 0.435 * d}
	ayMarq := [3]float64{0, math.Cos(marqTilt), math.Sin(marqTilt)}
	azMarq := [3]float64{0, -math.Sin(marqTilt), math.Cos(marqTilt)}
	marqH := 0.105 * h

	// Marquee housing behind the glowing acrylic.
	p.cabinet.addBox(0, 0.905*h, 0.12*d, innerW, 0.13*h, 0.62*d)
	// Glowing marquee panel.
	p.marquee.addOrientedBox(marqCenter, [3]float64{1, 0, 0}, ayMarq, azMarq, halfInnerW*0.96, marqH*0.46, 0.012*d)
	// Upper and lower chrome marquee retainer bars.
	for _, s := range []float64{-1, 1} {
		c := marbAdd(marqCenter, marbScale(ayMarq, s*(marqH*0.50)))
		c = marbAdd(c, marbScale(azMarq, 0.008*d))
		p.chrome.addOrientedBox(c, [3]float64{1, 0, 0}, ayMarq, azMarq, halfInnerW*0.98, 0.009*h, 0.014*d)
	}
}

// ============================================================================
// Style 2: Japanese Sit-Down Candy Cabinet (Astro City Style)
// ============================================================================

// marbBuildCandy builds a sleek Japanese molded fiberglass sit-down candy cabinet
// with rounded rear CRT cowl, twin top speaker pods, glowing header sign, wide low deck,
// and optional matching cushioned arcade stool(s).
func marbBuildCandy(p *marbParts, w, d, h float64, players int, includeStool bool) {
	halfW := w * 0.5
	zBack := -d * 0.5

	// Smooth curved molded white fiberglass body profile (y, zBack, zFront).
	shellProfile := [][3]float64{
		{0.020 * h, zBack + 0.12*d, 0.24 * d},
		{0.075 * h, zBack + 0.08*d, 0.30 * d},
		{0.340 * h, zBack + 0.06*d, 0.32 * d},
		{0.400 * h, zBack + 0.02*d, 0.49 * d},
		{0.465 * h, zBack - 0.01*d, 0.50 * d},
		{0.510 * h, zBack - 0.02*d, 0.34 * d},
		{0.640 * h, zBack - 0.03*d, 0.22 * d},
		{0.780 * h, zBack + 0.02*d, 0.24 * d},
		{0.870 * h, zBack + 0.10*d, 0.32 * d},
		{0.920 * h, zBack + 0.20*d, 0.28 * d},
		{0.945 * h, zBack + 0.34*d, 0.12 * d},
	}

	// Molded shell side cheeks + inner body.
	cheekT := w * 0.085
	innerW := w - 2*cheekT
	halfInnerW := innerW * 0.5
	p.cabinet.addProfileStripX(-halfW, -halfInnerW, shellProfile)
	p.cabinet.addProfileStripX(halfInnerW, halfW, shellProfile)

	// Center molded fiberglass core (lower pedestal + rounded CRT rear cowl).
	p.cabinet.addBox(0, 0.22*h, -0.05*d, innerW*1.01, 0.40*h, 0.72*d)
	p.cabinet.addBox(0, 0.67*h, -0.22*d, innerW*0.96, 0.44*h, 0.54*d)
	// Iconic rounded rear CRT tube hump protruding from the back cowl.
	p.cabinet.addTube(
		[3]float64{0, 0.66 * h, -0.44 * d},
		[3]float64{0, 0.66 * h, -0.54 * d},
		math.Min(innerW*0.36, 0.16*h),
		math.Min(innerW*0.24, 0.11*h),
		16, false, true,
	)

	// Signature emerald/mint accent stripe sweeping along both sides of the white shell.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW + 0.002)
		p.accent.addOrientedBox(
			[3]float64{sx, 0.64 * h, 0.02 * d},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.94, 0.34},
			[3]float64{0, -0.34, 0.94},
			0.003, 0.22*h, 0.065*d,
		)
		p.accent.addBox(sx, 0.435*h, 0.36*d, 0.006, 0.028*h, 0.26*d)
	}

	// Chrome casters / leveling glides at the base.
	footH := 0.020 * h
	footR := math.Max(0.018, w*0.032)
	for _, fx := range []float64{-halfW * 0.76, halfW * 0.76} {
		for _, fz := range []float64{-0.32 * d, 0.20 * d} {
			p.chrome.addTube([3]float64{fx, 0, fz}, [3]float64{fx, footH, fz}, footR, footR*0.8, 10, true, true)
		}
	}

	// Recessed dark service/coin door panel on the lower front pedestal.
	p.bezel.addBox(0, 0.21*h, 0.315*d, innerW*0.76, 0.28*h, 0.022*d)
	// Twin chrome coin-box locks + coin slot plate.
	p.chrome.addBox(innerW*0.24, 0.31*h, 0.330*d, 0.048*w, 0.055*h, 0.012)
	p.buttonA.addBox(innerW*0.24, 0.30*h, 0.337*d, 0.022*w, 0.018*h, 0.006)
	p.chrome.addTube([3]float64{-innerW * 0.26, 0.28 * h, 0.325 * d}, [3]float64{-innerW * 0.26, 0.28 * h, 0.336 * d}, 0.010, 0.010, 10, false, true)
	// Lower ventilation slots.
	for i := -2; i <= 2; i++ {
		p.chrome.addBox(0, 0.11*h+float64(i)*0.014*h, 0.328*d, innerW*0.52, 0.004*h, 0.005)
	}

	// Wide low-slung sit-down control panel deck.
	deckY := 0.450 * h
	deckFrontZ := 0.495 * d
	deckBackZ := 0.240 * d
	deckDepth := deckFrontZ - deckBackZ
	deckCenterZ := 0.5 * (deckFrontZ + deckBackZ)
	deckTilt := 0.12
	ayDeck := [3]float64{0, math.Cos(deckTilt), math.Sin(deckTilt)}
	azDeck := [3]float64{0, -math.Sin(deckTilt), math.Cos(deckTilt)}

	// White molded control box + accent graphic deck plate + front latch clips.
	p.cabinet.addBox(0, 0.425*h, 0.365*d, w*0.98, 0.065*h, 0.27*d)
	p.accent.addOrientedBox(
		[3]float64{0, deckY, deckCenterZ},
		[3]float64{1, 0, 0}, ayDeck, azDeck,
		halfW*0.90, 0.012*h, deckDepth*0.46,
	)
	for _, lx := range []float64{-w * 0.34, w * 0.34} {
		p.chrome.addBox(lx, 0.405*h, deckFrontZ+0.005, 0.032*w, 0.022*h, 0.014)
	}

	// Sanwa-style joysticks & 6-button clusters for 1P or 2P.
	marbAddControlDeckControls(p, 0, deckY+0.012*h, deckCenterZ+0.005*d, w*0.82, deckDepth*0.74, ayDeck, azDeck, players)

	// Wide 29" sit-down recessed CRT monitor & dark molded bezel.
	scrTilt := 0.42 // ~24 deg comfortable seated tilt
	scrCenter := [3]float64{0, 0.675 * h, 0.145 * d}
	scrW := innerW * 0.90
	scrH := 0.29 * h
	ayScr := [3]float64{0, math.Cos(scrTilt), math.Sin(scrTilt)}
	azScr := [3]float64{0, -math.Sin(scrTilt), math.Cos(scrTilt)}

	p.bezel.addOrientedBox(
		[3]float64{scrCenter[0], scrCenter[1], scrCenter[2] - 0.025*d},
		[3]float64{1, 0, 0}, ayScr, azScr,
		halfInnerW*1.02, scrH*0.64, 0.036*d,
	)
	marbAddCurvedScreen(&p.screen, scrCenter, [3]float64{1, 0, 0}, ayScr, azScr, scrW, scrH, 0.028*d, 12, 8)
	marbAddScreenFrame(&p.bezel, scrCenter, [3]float64{1, 0, 0}, ayScr, azScr, scrW, scrH, 0.020*w, 0.026*d)

	// Twin overhead sculpted speaker pods (signature Astro City silhouette).
	for _, sign := range []float64{-1, 1} {
		px := sign * (w * 0.34)
		p.cabinet.addBox(px, 0.915*h, 0.18*d, w*0.24, 0.095*h, 0.26*d)
		p.accent.addBox(px, 0.915*h, 0.314*d, w*0.20, 0.072*h, 0.012)
		p.bezel.addBox(px, 0.915*h, 0.320*d, w*0.16, 0.052*h, 0.008)
	}

	// Illuminated translucent top header marquee billboard mounted above the hood.
	marqY := 0.975 * h
	marqZ := 0.21 * d
	p.chrome.addBox(-w*0.20, 0.93*h, marqZ, 0.018*w, 0.055*h, 0.018*d)
	p.chrome.addBox(w*0.20, 0.93*h, marqZ, 0.018*w, 0.055*h, 0.018*d)
	p.cabinet.addBox(0, marqY, marqZ-0.012*d, w*0.72, 0.105*h, 0.028*d)
	p.marquee.addBox(0, marqY, marqZ+0.005*d, w*0.66, 0.088*h, 0.014*d)

	// Optional matching Japanese arcade stool(s) positioned cleanly in front of the deck.
	if includeStool {
		stoolH := 0.295 * h // ~43cm authentic Japanese arcade stool height
		stoolZ := deckFrontZ + 0.28*d
		if players == 1 {
			marbAddCandyStool(p, 0, stoolZ, math.Min(0.32, w*0.42), stoolH)
		} else {
			spacing := math.Max(0.18, w*0.25)
			stoolW := math.Min(0.28, w*0.36)
			marbAddCandyStool(p, -spacing, stoolZ, stoolW, stoolH)
			marbAddCandyStool(p, spacing, stoolZ, stoolW, stoolH)
		}
	}
}

// marbAddCandyStool adds a chromed-leg Japanese arcade stool with footrest ring and upholstered vinyl cushion.
func marbAddCandyStool(p *marbParts, cx, cz, seatW, stoolH float64) {
	cushH := stoolH * 0.20
	legTopY := stoolH - cushH
	legR := math.Max(0.009, seatW*0.032)
	splayTop := seatW * 0.36
	splayBot := seatW * 0.44

	// Four chromed steel legs slightly splayed outward.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := [3]float64{cx + sx*splayBot, 0, cz + sz*splayBot}
			p1 := [3]float64{cx + sx*splayTop, legTopY, cz + sz*splayTop}
			p.chrome.addTube(p0, p1, legR, legR, 8, true, true)
			// Rubber floor glide cap.
			p.bezel.addTube(p0, [3]float64{p0[0], 0.014, p0[2]}, legR*1.25, legR*1.2, 8, true, true)
		}
	}

	// Welded circular chrome footrest ring at ~32% height.
	ringY := stoolH * 0.32
	ringR := seatW * 0.42
	p.chrome.addTorusArc([3]float64{cx, ringY, cz}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, ringR, legR*0.72, 0, 2*math.Pi, 20, 8)

	// Under-seat frame plate + plush tufted vinyl cushion.
	p.bezel.addBox(cx, legTopY+0.008, cz, seatW*0.86, 0.016, seatW*0.86)
	p.cushion.addBox(cx, legTopY+0.016+cushH*0.42, cz, seatW, cushH*0.84, seatW)
	p.cushion.addBox(cx, legTopY+0.016+cushH*0.86, cz, seatW*0.92, cushH*0.18, seatW*0.92)
}

// ============================================================================
// Style 3: Sit-Down Racing Arcade Simulator Pod (Single or Twin-Seat)
// ============================================================================

// marbBuildRacer builds a sit-down arcade driving simulator pod (twin-seat when players==2,
// single-seat when players==1) with racing bucket seat(s), force-feedback steering wheel,
// sequential shifter, pedal box, wide hooded monitor, and overhead race-number marquee arch.
func marbBuildRacer(p *marbParts, w, d, h float64, players int) {
	deckH := 0.045 * h
	halfD := d * 0.5

	// Unified anti-slip steel floor deck connecting monitor console and seat pedestal(s).
	p.bezel.addBox(0, deckH*0.5, 0, w, deckH, d)
	// Racing amber safety trim stripes along left & right deck edges.
	for _, sign := range []float64{-1, 1} {
		p.accent.addBox(sign*(w*0.5-0.012), deckH+0.004, 0, 0.024, 0.008, d*0.98)
	}

	// Center divider rail on twin-seat pods.
	if players == 2 {
		p.chrome.addBox(0, deckH+0.015, 0.04*d, 0.028, 0.030, d*0.88)
	}

	stationW := w / float64(players)
	for i := 0; i < players; i++ {
		var sx float64
		if players == 1 {
			sx = 0
		} else {
			sx = (float64(i) - 0.5) * stationW
		}
		marbAddRacerStation(p, sx, deckH, stationW*0.94, d, h, i)
	}

	// Overhead twin-stanchion race-number marquee arch spanning the full pod width.
	archZ := -0.14 * d
	archTopY := 0.90 * h
	postR := math.Max(0.022, w*0.018)
	for _, px := range []float64{-w * 0.46, w * 0.46} {
		p.chrome.addTube([3]float64{px, deckH, archZ}, [3]float64{px, archTopY, archZ}, postR, postR, 12, true, true)
		// Angled rear brace strut.
		p.chrome.addTube([3]float64{px, deckH + 0.16*h, archZ - 0.24*d}, [3]float64{px, archTopY - 0.06*h, archZ}, postR*0.72, postR*0.72, 10, true, true)
	}

	// Top aerodynamic race-banner lightbox + side fin fairings + beacon pods.
	marqH := 0.145 * h
	marqY := archTopY + marqH*0.42
	p.cabinet.addBox(0, marqY, archZ-0.02*d, w*0.96, marqH, 0.14*d)
	p.marquee.addBox(0, marqY, archZ+0.054*d, w*0.88, marqH*0.78, 0.014*d)
	p.accent.addBox(0, marqY+marqH*0.52, archZ, w*0.94, 0.016*h, 0.15*d)
	// Side winglet fairings flanking the overhead marquee.
	for _, sign := range []float64{-1, 1} {
		p.cabinet.addBox(sign*(w*0.49), marqY, archZ, 0.026*w, marqH*1.12, 0.19*d)
	}
	// Twin racing overhead speaker/beacon domes on top of the arch.
	for _, bx := range []float64{-w * 0.28, w * 0.28} {
		p.bezel.addTube([3]float64{bx, marqY + marqH*0.52, archZ}, [3]float64{bx, marqY + marqH*0.52 + 0.032*h, archZ}, 0.045, 0.032, 12, true, true)
		p.accent.addSphere([3]float64{bx, marqY + marqH*0.52 + 0.036*h, archZ}, 0.030, 10, 6)
	}

	_ = halfD
}

// marbAddRacerStation builds one complete driving cockpit: hooded wide monitor, dashboard,
// force-feedback steering wheel, sequential shifter, pedal box, and molded racing bucket seat.
func marbAddRacerStation(p *marbParts, cx, deckH, sw, d, h float64, idx int) {
	// ---- 1. Front Monitor Console & Aerodynamic Hood (-Z end of pod) ----
	monZ := -0.32 * d
	monBaseH := 0.44 * h
	// Lower monitor cabinet pedestal.
	p.cabinet.addBox(cx, deckH+monBaseH*0.5, monZ, sw*0.94, monBaseH, 0.34*d)
	// Racing accent stripe on the front nose.
	p.accent.addBox(cx, deckH+monBaseH*0.62, monZ-0.172*d, sw*0.76, 0.055*h, 0.010)
	// Rear ventilation grille on the front-facing nose.
	p.bezel.addBox(cx, deckH+monBaseH*0.28, monZ-0.172*d, sw*0.64, 0.14*h, 0.010)

	// Wide hooded monitor housing.
	hoodY := deckH + 0.56*h
	hoodH := 0.30 * h
	hoodD := 0.34 * d
	p.cabinet.addBox(cx, hoodY, monZ+0.02*d, sw*0.96, hoodH, hoodD)
	// Extended sun-visor overhang shading the screen.
	p.cabinet.addBox(cx, hoodY+hoodH*0.46, monZ+0.21*d, sw*0.96, 0.028*h, 0.12*d)
	for _, sign := range []float64{-1, 1} {
		p.cabinet.addBox(cx+sign*(sw*0.465), hoodY, monZ+0.20*d, 0.03*sw, hoodH*0.96, 0.10*d)
	}

	// Wide 16:9 slightly curved emissive racing monitor facing the driver (+Z).
	scrCenter := [3]float64{cx, hoodY, monZ + hoodD*0.52}
	scrW := sw * 0.80
	scrH := hoodH * 0.72
	ayScr := [3]float64{0, 0.99, 0.12}
	azScr := [3]float64{0, -0.12, 0.99}
	p.bezel.addOrientedBox([3]float64{cx, hoodY, monZ + hoodD*0.48}, [3]float64{1, 0, 0}, ayScr, azScr, sw*0.45, hoodH*0.44, 0.024*d)
	marbAddCurvedScreen(&p.screen, scrCenter, [3]float64{1, 0, 0}, ayScr, azScr, scrW, scrH, 0.020*d, 12, 8)
	marbAddScreenFrame(&p.bezel, scrCenter, [3]float64{1, 0, 0}, ayScr, azScr, scrW, scrH, 0.018*sw, 0.020*d)

	// ---- 2. Dashboard, Force-Feedback Steering Wheel & Shifter ----
	dashY := deckH + 0.38*h
	dashZ := -0.06 * d
	p.bezel.addBox(cx, dashY, dashZ, sw*0.88, 0.10*h, 0.22*d)
	p.cabinet.addBox(cx, dashY+0.052*h, dashZ-0.02*d, sw*0.90, 0.024*h, 0.20*d)
	// Emissive digital tachometer/speedometer cluster strip.
	p.marquee.addBox(cx, dashY+0.032*h, dashZ+0.112*d, sw*0.30, 0.024*h, 0.008)

	// VR View-change buttons on left side of dashboard.
	btnX0 := cx - sw*0.32
	for b := 0; b < 3; b++ {
		bx := btnX0 + float64(b)*sw*0.065
		var bb *marbBuilder
		switch b {
		case 0:
			bb = &p.buttonA
		case 1:
			bb = &p.buttonB
		default:
			bb = &p.buttonC
		}
		bb.addBox(bx, dashY+0.024*h, dashZ+0.114*d, sw*0.042, 0.022*h, 0.012)
	}

	// Steering column + force-feedback wheel facing driver (+Z, tilted up ~20 deg).
	wheelTilt := 0.34
	wAxis := marbNorm([3]float64{0, math.Sin(wheelTilt), math.Cos(wheelTilt)})
	wUp := marbNorm([3]float64{0, math.Cos(wheelTilt), -math.Sin(wheelTilt)})
	colStart := [3]float64{cx, dashY + 0.01*h, dashZ + 0.09*d}
	colEnd := marbAdd(colStart, marbScale(wAxis, 0.14*d))
	p.chrome.addTube(colStart, colEnd, 0.026, 0.022, 12, true, true)

	// Steering wheel leather rim (torus), 3 chrome spokes, and center horn button.
	wheelR := math.Min(0.155, sw*0.21)
	rimR := 0.017
	p.cushion.addTorusArc(colEnd, [3]float64{1, 0, 0}, wUp, wheelR, rimR, 0, 2*math.Pi, 22, 8)
	p.bezel.addTube(marbAdd(colEnd, marbScale(wAxis, -0.018)), marbAdd(colEnd, marbScale(wAxis, 0.016)), wheelR*0.24, wheelR*0.22, 12, true, true)
	p.buttonA.addTube(marbAdd(colEnd, marbScale(wAxis, 0.015)), marbAdd(colEnd, marbScale(wAxis, 0.022)), wheelR*0.14, wheelR*0.12, 10, false, true)
	// 3 spokes (left, right, bottom).
	for _, ang := range []float64{0, math.Pi, -math.Pi * 0.5} {
		dir := [3]float64{math.Cos(ang), wUp[1] * math.Sin(ang), wUp[2] * math.Sin(ang)}
		spokeEnd := marbAdd(colEnd, marbScale(dir, wheelR-rimR*0.5))
		p.chrome.addTube(colEnd, spokeEnd, 0.011, 0.009, 8, true, true)
	}

	// Right-side sequential / 4-speed arcade shifter pod.
	shX := cx + sw*0.33
	shY := dashY - 0.01*h
	shZ := dashZ + 0.08*d
	p.bezel.addBox(shX, shY, shZ, sw*0.15, 0.08*h, 0.14*d)
	p.chrome.addTube([3]float64{shX, shY + 0.03*h, shZ}, [3]float64{shX, shY + 0.115*h, shZ + 0.02*d}, 0.008, 0.007, 8, true, true)
	if idx%2 == 0 {
		p.buttonA.addSphere([3]float64{shX, shY + 0.125*h, shZ + 0.022*d}, 0.022, 10, 8)
	} else {
		p.buttonB.addSphere([3]float64{shX, shY + 0.125*h, shZ + 0.022*d}, 0.022, 10, 8)
	}

	// ---- 3. Recessed Footwell Pedal Box (Brake + Accelerator) ----
	pedZ := -0.14 * d
	pedY := deckH + 0.075*h
	p.bezel.addBox(cx, deckH+0.025*h, pedZ-0.04*d, sw*0.56, 0.05*h, 0.10*d)
	for i, px := range []float64{cx - sw*0.10, cx + sw*0.10} {
		p.chrome.addTube([3]float64{px, deckH + 0.02*h, pedZ - 0.02*d}, [3]float64{px, pedY, pedZ + 0.03*d}, 0.008, 0.008, 8, true, true)
		padH := 0.075 * h
		if i == 1 {
			padH = 0.095 * h // taller gas pedal on the right
		}
		p.chrome.addOrientedBox(
			[3]float64{px, pedY, pedZ + 0.038*d},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.86, 0.51},
			[3]float64{0, -0.51, 0.86},
			sw*0.055, padH*0.5, 0.008,
		)
	}

	// ---- 4. Molded Racing Bucket Seat (+Z end of pod) ----
	seatZ := 0.30 * d
	seatW := sw * 0.66
	pedH := 0.14 * h
	// Sliding rail pedestal base.
	p.bezel.addBox(cx, deckH+pedH*0.5, seatZ, seatW*0.72, pedH, 0.24*d)
	for _, rx := range []float64{cx - seatW*0.26, cx + seatW*0.26} {
		p.chrome.addBox(rx, deckH+pedH+0.012, seatZ, 0.022, 0.020, 0.28*d)
	}

	seatBaseY := deckH + pedH + 0.025
	// Glossy molded red fiberglass seat pan & sculpted side bolsters.
	p.cabinet.addBox(cx, seatBaseY+0.025*h, seatZ-0.02*d, seatW, 0.05*h, 0.27*d)
	p.cushion.addBox(cx, seatBaseY+0.056*h, seatZ-0.02*d, seatW*0.80, 0.032*h, 0.24*d)
	for _, sign := range []float64{-1, 1} {
		p.cushion.addBox(cx+sign*(seatW*0.42), seatBaseY+0.075*h, seatZ-0.01*d, seatW*0.16, 0.068*h, 0.24*d)
	}

	// Reclined racing bucket backrest shell + cushioned inner pad + side bolsters + headrest.
	backTilt := -0.24 // reclined backward toward +Z
	ayBack := [3]float64{0, math.Cos(backTilt), math.Sin(backTilt)}
	azBack := [3]float64{0, -math.Sin(backTilt), math.Cos(backTilt)}
	backH := 0.42 * h
	backC := [3]float64{cx, seatBaseY + 0.05*h + backH*0.48, seatZ + 0.12*d}

	// Outer glossy shell.
	p.cabinet.addOrientedBox(marbAdd(backC, marbScale(azBack, 0.026*d)), [3]float64{1, 0, 0}, ayBack, azBack, seatW*0.50, backH*0.50, 0.022*d)
	// Inner upholstered backrest cushion.
	p.cushion.addOrientedBox(marbAdd(backC, marbScale(azBack, -0.006*d)), [3]float64{1, 0, 0}, ayBack, azBack, seatW*0.36, backH*0.44, 0.022*d)
	// Sculpted shoulder/rib side bolsters wrapping forward.
	for _, sign := range []float64{-1, 1} {
		bolC := [3]float64{cx + sign*(seatW*0.43), backC[1], backC[2] - 0.028*d}
		p.cushion.addOrientedBox(bolC, [3]float64{1, 0, 0}, ayBack, azBack, seatW*0.10, backH*0.42, 0.044*d)
	}
	// Integrated headrest pad + twin chrome harness pass-through bezels.
	headC := marbAdd(backC, marbScale(ayBack, backH*0.56))
	p.cabinet.addOrientedBox(marbAdd(headC, marbScale(azBack, 0.016*d)), [3]float64{1, 0, 0}, ayBack, azBack, seatW*0.28, 0.075*h, 0.022*d)
	p.cushion.addOrientedBox(marbAdd(headC, marbScale(azBack, -0.012*d)), [3]float64{1, 0, 0}, ayBack, azBack, seatW*0.24, 0.068*h, 0.022*d)
	for _, sign := range []float64{-1, 1} {
		hC := marbAdd(backC, marbScale(ayBack, backH*0.34))
		hC[0] += sign * seatW * 0.16
		p.chrome.addOrientedBox(hC, [3]float64{1, 0, 0}, ayBack, azBack, seatW*0.07, 0.018*h, 0.038*d)
	}
}

// ============================================================================
// Shared arcade hardware sub-assemblies
// ============================================================================

// marbAddControlDeckControls places 1P or 2P arcade ball-top joysticks, 6-button layouts,
// and Start buttons cleanly aligned onto an angled control deck surface.
func marbAddControlDeckControls(p *marbParts, cx, cy, cz, deckW, deckD float64, ay, az [3]float64, players int) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx + ay[0]*ly + az[0]*lz,
			cy + ay[1]*ly + az[1]*lz,
			cz + ay[2]*ly + az[2]*lz,
		}
	}

	stationW := deckW / float64(players)
	for i := 0; i < players; i++ {
		var sx float64
		if players == 1 {
			sx = 0
		} else {
			sx = (float64(i) - 0.5) * stationW
		}

		// Ball-top joystick on left side of player station.
		jx := sx - stationW*0.24
		jz := 0.04 * deckD
		basePt := pt(jx, 0, jz)
		washTop := pt(jx, 0.005, jz)
		shaftTop := pt(jx, 0.056, jz)
		ballC := pt(jx, 0.068, jz)

		p.bezel.addTube(basePt, washTop, 0.026, 0.024, 14, false, true)
		p.chrome.addTube(washTop, shaftTop, 0.0055, 0.0055, 10, false, true)
		if i == 0 {
			p.buttonA.addSphere(ballC, 0.0185, 12, 8)
		} else {
			p.buttonB.addSphere(ballC, 0.0185, 12, 8)
		}

		// 6-button arcade layout (2 rows x 3 columns) on right side of player station.
		btnR := math.Min(0.0145, stationW*0.052)
		colStep := btnR * 2.45
		rowStep := btnR * 2.35
		bx0 := sx + stationW*0.06
		for row := 0; row < 2; row++ {
			for col := 0; col < 3; col++ {
				bx := bx0 + float64(col)*colStep
				// Slight ergonomic Japanese arcade arc on middle column.
				arcZ := 0.0
				if col == 1 {
					arcZ = -btnR * 0.45
				}
				bz := (float64(row)-0.5)*rowStep + 0.04*deckD + arcZ
				p0 := pt(bx, 0, bz)
				p1 := pt(bx, 0.006, bz)
				p2 := pt(bx, 0.013, bz)
				p.bezel.addTube(p0, p1, btnR*1.16, btnR*1.12, 12, false, true)
				var bb *marbBuilder
				switch (col + row*3 + i) % 3 {
				case 0:
					bb = &p.buttonA
				case 1:
					bb = &p.buttonB
				default:
					bb = &p.buttonC
				}
				bb.addTube(p1, p2, btnR*0.92, btnR*0.86, 12, false, true)
			}
		}

		// Player Start button near the rear edge of the control deck.
		stX := sx - stationW*0.04
		stZ := -0.34 * deckD
		p.bezel.addTube(pt(stX, 0, stZ), pt(stX, 0.005, stZ), btnR*0.95, btnR*0.92, 10, false, true)
		p.buttonC.addTube(pt(stX, 0.005, stZ), pt(stX, 0.011, stZ), btnR*0.76, btnR*0.72, 10, false, true)
	}
}

// marbAddCoinDoor adds a classic dual-slot arcade coin-return door on the front lower panel.
func marbAddCoinDoor(p *marbParts, cx, cy, cz, w, h float64) {
	// Outer recessed metal door frame.
	p.bezel.addBox(cx, cy, cz, w, h, 0.022)
	// Upper and lower hinged door leaves.
	p.bezel.addBox(cx, cy+h*0.21, cz+0.013, w*0.90, h*0.44, 0.012)
	p.bezel.addBox(cx, cy-h*0.25, cz+0.013, w*0.90, h*0.38, 0.012)

	// Twin quarter coin-entry bezels with glowing red-amber reject buttons.
	for _, sx := range []float64{-w * 0.22, w * 0.22} {
		p.chrome.addBox(cx+sx, cy+h*0.26, cz+0.022, w*0.19, h*0.18, 0.012)
		p.buttonA.addBox(cx+sx, cy+h*0.28, cz+0.030, w*0.11, h*0.075, 0.008)
		// Coin return pocket recess below.
		p.chrome.addBox(cx+sx, cy+h*0.09, cz+0.021, w*0.15, h*0.09, 0.010)
	}

	// Tubular key locks on upper and lower doors.
	p.chrome.addTube([3]float64{cx + w*0.36, cy + h*0.34, cz + 0.016}, [3]float64{cx + w*0.36, cy + h*0.34, cz + 0.028}, 0.009, 0.009, 10, false, true)
	p.chrome.addTube([3]float64{cx + w*0.36, cy - h*0.16, cz + 0.016}, [3]float64{cx + w*0.36, cy - h*0.16, cz + 0.028}, 0.009, 0.009, 10, false, true)
}

// marbAddCurvedScreen builds a gently convex CRT glass surface oriented in the local (ax, ay, az) frame.
func marbAddCurvedScreen(b *marbBuilder, center, ax, ay, az [3]float64, w, h, bulge float64, cols, rows int) {
	ax = marbNorm(ax)
	ay = marbNorm(ay)
	az = marbNorm(az)

	pt := func(u, v float64) [3]float64 {
		// u, v in [-1, 1]; parabolic spherical bulge peaks at center (0, 0).
		zOff := bulge * (1.0 - 0.55*u*u - 0.55*v*v)
		if zOff < 0 {
			zOff = 0
		}
		lx := u * w * 0.5
		ly := v * h * 0.5
		return [3]float64{
			center[0] + ax[0]*lx + ay[0]*ly + az[0]*zOff,
			center[1] + ax[1]*lx + ay[1]*ly + az[1]*zOff,
			center[2] + ax[2]*lx + ay[2]*ly + az[2]*zOff,
		}
	}

	for r := 0; r < rows; r++ {
		v0 := -1.0 + 2.0*float64(r)/float64(rows)
		v1 := -1.0 + 2.0*float64(r+1)/float64(rows)
		tv0 := float64(r) / float64(rows)
		tv1 := float64(r+1) / float64(rows)
		for c := 0; c < cols; c++ {
			u0 := -1.0 + 2.0*float64(c)/float64(cols)
			u1 := -1.0 + 2.0*float64(c+1)/float64(cols)
			tu0 := float64(c) / float64(cols)
			tu1 := float64(c+1) / float64(cols)
			p00 := pt(u0, v0)
			p10 := pt(u1, v0)
			p11 := pt(u1, v1)
			p01 := pt(u0, v1)
			b.addQuad(p00, p10, p11, p01, [2]float64{tu0, tv0}, [2]float64{tu1, tv0}, [2]float64{tu1, tv1}, [2]float64{tu0, tv1})
		}
	}
}

// marbAddScreenFrame adds a 4-bar bezel surround framing a screen aperture.
func marbAddScreenFrame(b *marbBuilder, center, ax, ay, az [3]float64, scrW, scrH, barW, depth float64) {
	ax = marbNorm(ax)
	ay = marbNorm(ay)
	az = marbNorm(az)
	// Top & bottom bars.
	for _, s := range []float64{-1, 1} {
		c := marbAdd(center, marbScale(ay, s*(scrH*0.5+barW*0.5)))
		b.addOrientedBox(c, ax, ay, az, scrW*0.5+barW, barW*0.5, depth*0.5)
	}
	// Left & right bars.
	for _, s := range []float64{-1, 1} {
		c := marbAdd(center, marbScale(ax, s*(scrW*0.5+barW*0.5)))
		b.addOrientedBox(c, ax, ay, az, barW*0.5, scrH*0.5, depth*0.5)
	}
}

// ============================================================================
// Low-level procedural mesh builder (marbBuilder)
// ============================================================================

type marbBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *marbBuilder) toMesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	}
}

func (b *marbBuilder) addTri(a, c, d [3]float64, uva, uvc, uvd [2]float64) {
	ab := marbSub(c, a)
	ac := marbSub(d, a)
	n := marbCross(ab, ac)
	l := marbLen(n)
	if l < 1e-10 {
		return
	}
	inv := 1.0 / l
	nf := math3d.Vec3{X: float32(n[0] * inv), Y: float32(n[1] * inv), Z: float32(n[2] * inv)}

	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
	)
	b.normals = append(b.normals, nf, nf, nf)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
		math3d.Vec2{X: float32(uvd[0]), Y: float32(uvd[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *marbBuilder) addQuad(a, c, d, e [3]float64, uva, uvc, uvd, uve [2]float64) {
	b.addTri(a, c, d, uva, uvc, uvd)
	b.addTri(a, d, e, uva, uvd, uve)
}

func (b *marbBuilder) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}

	b.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, u00, u10, u11, u01)
	b.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, u00, u10, u11, u01)
	b.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, u00, u10, u11, u01)
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	b.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, u00, u10, u11, u01)
}

func (b *marbBuilder) addOrientedBox(center, ax, ay, az [3]float64, hx, hy, hz float64) {
	ax = marbNorm(ax)
	ay = marbNorm(ay)
	az = marbNorm(az)
	if marbDot(marbCross(ax, ay), az) < 0 {
		az = marbScale(az, -1)
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*sx*hx + ay[0]*sy*hy + az[0]*sz*hz,
			center[1] + ax[1]*sx*hx + ay[1]*sy*hy + az[1]*sz*hz,
			center[2] + ax[2]*sx*hx + ay[2]*sy*hy + az[2]*sz*hz,
		}
	}
	p000, p100, p110, p010 := pt(-1, -1, -1), pt(1, -1, -1), pt(1, 1, -1), pt(-1, 1, -1)
	p001, p101, p111, p011 := pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	b.addQuad(p001, p101, p111, p011, u00, u10, u11, u01)
	b.addQuad(p100, p000, p010, p110, u00, u10, u11, u01)
	b.addQuad(p101, p100, p110, p111, u00, u10, u11, u01)
	b.addQuad(p000, p001, p011, p010, u00, u10, u11, u01)
	b.addQuad(p011, p111, p110, p010, u00, u10, u11, u01)
	b.addQuad(p000, p100, p101, p001, u00, u10, u11, u01)
}

// addProfileStripX extrudes a vertical (y, zBack, zFront) side-panel profile along X from x0 to x1 (x0 < x1).
func (b *marbBuilder) addProfileStripX(x0, x1 float64, profile [][3]float64) {
	if len(profile) < 2 || x1 <= x0 {
		return
	}
	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	n := len(profile)

	for i := 0; i < n-1; i++ {
		y0, zb0, zf0 := profile[i][0], profile[i][1], profile[i][2]
		y1, zb1, zf1 := profile[i+1][0], profile[i+1][1], profile[i+1][2]
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)

		// +X outer face
		b.addQuad(
			[3]float64{x1, y0, zf0}, [3]float64{x1, y0, zb0}, [3]float64{x1, y1, zb1}, [3]float64{x1, y1, zf1},
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1},
		)
		// -X outer face
		b.addQuad(
			[3]float64{x0, y0, zb0}, [3]float64{x0, y0, zf0}, [3]float64{x0, y1, zf1}, [3]float64{x0, y1, zb1},
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1},
		)
		// Front edge (+Z)
		b.addQuad(
			[3]float64{x0, y0, zf0}, [3]float64{x1, y0, zf0}, [3]float64{x1, y1, zf1}, [3]float64{x0, y1, zf1},
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1},
		)
		// Back edge (-Z)
		b.addQuad(
			[3]float64{x1, y0, zb0}, [3]float64{x0, y0, zb0}, [3]float64{x0, y1, zb1}, [3]float64{x1, y1, zb1},
			[2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1},
		)
	}

	// Bottom cap (-Y)
	yB, zbB, zfB := profile[0][0], profile[0][1], profile[0][2]
	b.addQuad([3]float64{x0, yB, zbB}, [3]float64{x1, yB, zbB}, [3]float64{x1, yB, zfB}, [3]float64{x0, yB, zfB}, u00, u10, u11, u01)
	// Top cap (+Y)
	yT, zbT, zfT := profile[n-1][0], profile[n-1][1], profile[n-1][2]
	b.addQuad([3]float64{x0, yT, zfT}, [3]float64{x1, yT, zfT}, [3]float64{x1, yT, zbT}, [3]float64{x0, yT, zbT}, u00, u10, u11, u01)
}

func (b *marbBuilder) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := marbSub(p1, p0)
	length := marbLen(dir)
	if length < 1e-8 || segs < 3 {
		return
	}
	axis := marbScale(dir, 1.0/length)
	u, v := marbBasis(axis)

	ringPt := func(t, r float64, seg int) [3]float64 {
		ang := 2 * math.Pi * float64(seg) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			p0[0] + axis[0]*t + (u[0]*ca+v[0]*sa)*r,
			p0[1] + axis[1]*t + (u[1]*ca+v[1]*sa)*r,
			p0[2] + axis[2]*t + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for s := 0; s < segs; s++ {
		sNext := (s + 1) % segs
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		q00 := ringPt(0, r0, s)
		q10 := ringPt(0, r0, sNext)
		q11 := ringPt(length, r1, sNext)
		q01 := ringPt(length, r1, s)
		b.addQuad(q00, q01, q11, q10, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
	if cap0 && r0 > 1e-6 {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			b.addTri(p0, ringPt(0, r0, s), ringPt(0, r0, sNext), [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			b.addTri(p1, ringPt(length, r1, sNext), ringPt(length, r1, s), [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
}

func (b *marbBuilder) addTorusArc(center, axisU, axisV [3]float64, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	u := marbNorm(axisU)
	v := marbNorm(axisV)
	w := marbNorm(marbCross(u, v))
	v = marbNorm(marbCross(w, u))

	closed := math.Abs((endAng-startAng)-2*math.Pi) < 1e-4
	steps := majorSegs
	if !closed {
		steps = majorSegs + 1
	}

	rings := make([][][3]float64, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(majorSegs)
		ang := startAng + t*(endAng-startAng)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		rc := [3]float64{
			center[0] + radial[0]*majorR,
			center[1] + radial[1]*majorR,
			center[2] + radial[2]*majorR,
		}
		ring := make([][3]float64, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			ring[j] = [3]float64{
				rc[0] + (radial[0]*cp+w[0]*sp)*minorR,
				rc[1] + (radial[1]*cp+w[1]*sp)*minorR,
				rc[2] + (radial[2]*cp+w[2]*sp)*minorR,
			}
		}
		rings[i] = ring
	}

	for i := 0; i < majorSegs; i++ {
		iNext := i + 1
		if closed {
			iNext = (i + 1) % majorSegs
		}
		v0 := float64(i) / float64(majorSegs)
		v1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			jNext := (j + 1) % minorSegs
			u0 := float64(j) / float64(minorSegs)
			u1 := float64(j+1) / float64(minorSegs)
			b.addQuad(rings[i][j], rings[iNext][j], rings[iNext][jNext], rings[i][jNext],
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

func (b *marbBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 || stacks < 4 || radius <= 0 {
		return
	}
	pt := func(st, sl int) [3]float64 {
		phi := math.Pi * float64(st) / float64(stacks)
		theta := 2 * math.Pi * float64(sl) / float64(slices)
		sp := math.Sin(phi)
		return [3]float64{
			center[0] + radius*sp*math.Cos(theta),
			center[1] + radius*math.Cos(phi),
			center[2] + radius*sp*math.Sin(theta),
		}
	}
	for st := 0; st < stacks; st++ {
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)
		for sl := 0; sl < slices; sl++ {
			slNext := (sl + 1) % slices
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)
			p00, p10, p11, p01 := pt(st, sl), pt(st+1, sl), pt(st+1, slNext), pt(st, slNext)
			if st == 0 {
				b.addTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if st == stacks-1 {
				b.addTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				b.addQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// ============================================================================
// Math and I/O helpers
// ============================================================================

func marbAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func marbSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func marbScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func marbDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func marbCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func marbLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func marbNorm(a [3]float64) [3]float64 {
	l := marbLen(a)
	if l < 1e-12 {
		return [3]float64{1, 0, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func marbBasis(axis [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(marbDot(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u = marbNorm(marbCross(ref, axis))
	v = marbNorm(marbCross(axis, u))
	return u, v
}

func marbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func marbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func marbVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(marbClamp01(rgb[0])),
		Y: float32(marbClamp01(rgb[1])),
		Z: float32(marbClamp01(rgb[2])),
		W: 1.0,
	}
}

func marbVec3(rgb [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(marbClamp01(rgb[0])),
		Y: float32(marbClamp01(rgb[1])),
		Z: float32(marbClamp01(rgb[2])),
	}
}

func marbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func marbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{marbCleanZero(v[0]), marbCleanZero(v[1]), marbCleanZero(v[2])}
}

func marbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-mesharcadecab-*.tmp")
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
