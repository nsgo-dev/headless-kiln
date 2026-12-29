package meshsc

import (
	"errors"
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshschoolbusCommand = &clikit.Command{
	Name:    "meshschoolbus",
	Summary: "Generate procedural yellow conventional, flat-nose transit, and short school bus GLBs",
	Define:  mschbDefine,
}

const (
	mschbDefaultStyle = "classic"
	mschbDefaultSeed  = int64(1)

	mschbMinWidth  = 1.6
	mschbMaxWidth  = 6.0
	mschbMinDepth  = 3.5
	mschbMaxDepth  = 22.0
	mschbMinHeight = 2.0
	mschbMaxHeight = 6.0
)

type mschbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Stop   bool
	Lit    bool
	Seed   int64
}

type mschbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stop      bool       `json:"stop"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mschbResult struct {
	clikit.Result
	mschbReport
}

func mschbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stopArm bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mschbDefaultStyle, "school bus `style`: classic, transit, or short")
	fs.Float64Var(&width, "width", 0, "overall body `width` in meters (0 = style default; otherwise in [1.6, 6.0])")
	fs.Float64Var(&depth, "depth", 0, "overall vehicle length `depth` in meters (0 = style default; otherwise in [3.5, 22.0])")
	fs.Float64Var(&height, "height", 0, "overall roof `height` in meters (0 = style default; otherwise in [2.0, 6.0])")
	fs.BoolVar(&stopArm, "stop", false, "swing out driver-side octagonal STOP sign arm and front yellow crossing gate arm")
	fs.BoolVar(&lit, "lit", true, "illuminate headlights, taillights, and flashing red/amber roof warning lights")
	fs.Int64Var(&seed, "seed", mschbDefaultSeed, "deterministic PRNG `seed` for window sash offsets, roof vents, and trim details")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh schoolbus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh schoolbus needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mschbValidStyle(style) {
			return clikit.Usagef("-style must be classic, transit, or short, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width > 0 && (width < mschbMinWidth || width > mschbMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mschbMinWidth, mschbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth > 0 && (depth < mschbMinDepth || depth > mschbMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mschbMinDepth, mschbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height > 0 && (height < mschbMinHeight || height > mschbMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mschbMinHeight, mschbMaxHeight, height)
		}

		opts := mschbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Stop:   stopArm,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mschbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mschbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshschoolbus"},
			mschbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, stop=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stop, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mschbValidStyle(s string) bool {
	switch s {
	case "classic", "transit", "short":
		return true
	default:
		return false
	}
}

func mschbDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "transit":
		return 2.60, 12.2, 3.30
	case "short":
		return 2.30, 6.8, 2.85
	default: // classic
		return 2.55, 11.2, 3.25
	}
}

type mschbPalette struct {
	bodyYellow   scenemodel.Material
	roofWhite    scenemodel.Material
	trimBlack    scenemodel.Material
	chrome       scenemodel.Material
	glass        scenemodel.Material
	rubber       scenemodel.Material
	stopRed      scenemodel.Material
	headlight    scenemodel.Material
	flasherRed   scenemodel.Material
	flasherAmber scenemodel.Material
}

func mschbBuildPalette(style string, lit bool) mschbPalette {
	// National School Bus Glossy Chrome Yellow with subtle per-style warmth.
	bodyCol := math3d.Vec4{X: 0.96, Y: 0.68, Z: 0.04, W: 1}
	bodyRough := float32(0.26)
	switch style {
	case "transit":
		bodyCol = math3d.Vec4{X: 0.95, Y: 0.70, Z: 0.05, W: 1}
		bodyRough = 0.24
	case "short":
		bodyCol = math3d.Vec4{X: 0.97, Y: 0.66, Z: 0.03, W: 1}
		bodyRough = 0.28
	}

	headlightMat := scenemodel.Material{
		Name:      "schoolbus_headlight",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1},
		Roughness: 0.16,
		Metallic:  0.12,
	}
	flasherRedMat := scenemodel.Material{
		Name:      "schoolbus_flasher_red",
		BaseColor: math3d.Vec4{X: 0.34, Y: 0.05, Z: 0.04, W: 1},
		Roughness: 0.24,
		Metallic:  0.08,
	}
	flasherAmberMat := scenemodel.Material{
		Name:      "schoolbus_flasher_amber",
		BaseColor: math3d.Vec4{X: 0.44, Y: 0.24, Z: 0.04, W: 1},
		Roughness: 0.24,
		Metallic:  0.08,
	}

	if lit {
		headlightMat.BaseColor = math3d.Vec4{X: 0.99, Y: 0.96, Z: 0.86, W: 1}
		headlightMat.Emissive = math3d.Vec3{X: 2.20, Y: 2.05, Z: 1.65}
		headlightMat.Roughness = 0.10

		flasherRedMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.14, Z: 0.10, W: 1}
		flasherRedMat.Emissive = math3d.Vec3{X: 2.30, Y: 0.18, Z: 0.12}
		flasherRedMat.Roughness = 0.16

		flasherAmberMat.BaseColor = math3d.Vec4{X: 0.99, Y: 0.62, Z: 0.08, W: 1}
		flasherAmberMat.Emissive = math3d.Vec3{X: 2.25, Y: 1.25, Z: 0.10}
		flasherAmberMat.Roughness = 0.16
	}

	return mschbPalette{
		bodyYellow: scenemodel.Material{
			Name:      "schoolbus_body_yellow",
			BaseColor: bodyCol,
			Roughness: bodyRough,
			Metallic:  0.12,
		},
		roofWhite: scenemodel.Material{
			Name:        "schoolbus_roof_white",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.92, W: 1},
			Roughness:   0.36,
			Metallic:    0.06,
		},
		trimBlack: scenemodel.Material{
			Name:      "schoolbus_trim_black",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1},
			Roughness: 0.58,
			Metallic:  0.22,
		},
		chrome: scenemodel.Material{
			Name:      "schoolbus_chrome",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.84, W: 1},
			Roughness: 0.22,
			Metallic:  0.88,
		},
		glass: scenemodel.Material{
			Name:      "schoolbus_glass",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.13, Z: 0.17, W: 1},
			Roughness: 0.08,
			Metallic:  0.18,
		},
		rubber: scenemodel.Material{
			Name:      "schoolbus_rubber",
			BaseColor: math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.08, W: 1},
			Roughness: 0.86,
			Metallic:  0.02,
		},
		stopRed: scenemodel.Material{
			Name:      "schoolbus_stop_red",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.08, Z: 0.07, W: 1},
			Roughness: 0.32,
			Metallic:  0.08,
		},
		headlight:    headlightMat,
		flasherRed:   flasherRedMat,
		flasherAmber: flasherAmberMat,
	}
}

type mschbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mschbBuilder struct {
	bodyYellow   *mschbSubmesh
	roofWhite    *mschbSubmesh
	trimBlack    *mschbSubmesh
	chrome       *mschbSubmesh
	glass        *mschbSubmesh
	rubber       *mschbSubmesh
	stopRed      *mschbSubmesh
	headlight    *mschbSubmesh
	flasherRed   *mschbSubmesh
	flasherAmber *mschbSubmesh
	rng          *rand.Rand
}

func mschbNewBuilder(seed int64) *mschbBuilder {
	return &mschbBuilder{
		bodyYellow:   &mschbSubmesh{},
		roofWhite:    &mschbSubmesh{},
		trimBlack:    &mschbSubmesh{},
		chrome:       &mschbSubmesh{},
		glass:        &mschbSubmesh{},
		rubber:       &mschbSubmesh{},
		stopRed:      &mschbSubmesh{},
		headlight:    &mschbSubmesh{},
		flasherRed:   &mschbSubmesh{},
		flasherAmber: &mschbSubmesh{},
		rng:          rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func (b *mschbBuilder) allSubmeshes() []*mschbSubmesh {
	return []*mschbSubmesh{
		b.bodyYellow,
		b.roofWhite,
		b.trimBlack,
		b.chrome,
		b.glass,
		b.rubber,
		b.stopRed,
		b.headlight,
		b.flasherRed,
		b.flasherAmber,
	}
}

func mschbBuild(opts mschbOptions) (*scenemodel.Built, mschbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mschbDefaultStyle
	}
	if !mschbValidStyle(style) {
		return nil, mschbReport{}, fmt.Errorf("gen mesh schoolbus: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mschbDefaultDims(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mschbMinWidth || width > mschbMaxWidth {
		return nil, mschbReport{}, fmt.Errorf("gen mesh schoolbus: width must be in [%.1f, %.1f], got %v", mschbMinWidth, mschbMaxWidth, opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mschbMinDepth || depth > mschbMaxDepth {
		return nil, mschbReport{}, fmt.Errorf("gen mesh schoolbus: depth must be in [%.1f, %.1f], got %v", mschbMinDepth, mschbMaxDepth, opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mschbMinHeight || height > mschbMaxHeight {
		return nil, mschbReport{}, fmt.Errorf("gen mesh schoolbus: height must be in [%.1f, %.1f], got %v", mschbMinHeight, mschbMaxHeight, opts.Height)
	}

	b := mschbNewBuilder(opts.Seed)

	switch style {
	case "classic":
		mschbBuildClassic(b, opts.Stop)
	case "transit":
		mschbBuildTransit(b, opts.Stop)
	case "short":
		mschbBuildShort(b, opts.Stop)
	}

	// Scale to requested dimensions (if overridden) and ground cleanly onto y = 0.
	b.fitAndGround(width, depth, height, opts.Width > 0, opts.Depth > 0, opts.Height > 0)

	pal := mschbBuildPalette(style, opts.Lit)
	entries := []struct {
		sub *mschbSubmesh
		mat scenemodel.Material
	}{
		{b.bodyYellow, pal.bodyYellow},
		{b.roofWhite, pal.roofWhite},
		{b.trimBlack, pal.trimBlack},
		{b.chrome, pal.chrome},
		{b.glass, pal.glass},
		{b.rubber, pal.rubber},
		{b.stopRed, pal.stopRed},
		{b.headlight, pal.headlight},
		{b.flasherRed, pal.flasherRed},
		{b.flasherAmber, pal.flasherAmber},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("schoolbus")
	if err := root.AddChild(node); err != nil {
		return nil, mschbReport{}, fmt.Errorf("gen mesh schoolbus: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"schoolbus": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "schoolbus",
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

	actualW := bMax[0] - bMin[0]
	actualH := bMax[1] - bMin[1]
	actualD := bMax[2] - bMin[2]

	rep := mschbReport{
		Style:     style,
		Width:     mschbRound3(actualW),
		Depth:     mschbRound3(actualD),
		Height:    mschbRound3(actualH),
		Stop:      opts.Stop,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mschbCleanVec3(bMin),
		BoundsMax: mschbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mschbWriteGLB(outPath string, opts mschbOptions) (mschbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mschbReport{}, errors.New("gen mesh schoolbus: output path is required")
	}
	built, rep, err := mschbBuild(opts)
	if err != nil {
		return mschbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mschbReport{}, fmt.Errorf("gen mesh schoolbus: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mschbReport{}, fmt.Errorf("gen mesh schoolbus: mkdir: %w", err)
	}
	if err := mschbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mschbReport{}, fmt.Errorf("gen mesh schoolbus: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func (b *mschbBuilder) fitAndGround(targetW, targetD, targetH float64, fitW, fitD, fitH bool) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range b.allSubmeshes() {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 0) {
		return
	}
	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ

	sx, sy, sz := 1.0, 1.0, 1.0
	if fitW && curW > 1e-5 {
		sx = targetW / curW
	}
	if fitH && curH > 1e-5 {
		sy = targetH / curH
	}
	if fitD && curD > 1e-5 {
		sz = targetD / curD
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	for _, s := range b.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].X = float32((float64(s.positions[i].X) - cx) * sx)
			s.positions[i].Y = float32((float64(s.positions[i].Y) - minY) * sy)
			s.positions[i].Z = float32((float64(s.positions[i].Z) - cz) * sz)

			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := s.normals[i]
				s.normals[i] = mschbNorm3(math3d.Vec3{
					X: float32(float64(n.X) * invSX),
					Y: float32(float64(n.Y) * invSY),
					Z: float32(float64(n.Z) * invSZ),
				})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Classic — Conventional Long-Nose Yellow School Bus (Type C)
// ---------------------------------------------------------------------------

func mschbBuildClassic(b *mschbBuilder, stopArm bool) {
	halfW := 1.24
	bodyZ0 := -5.45 // Rear wall
	bodyZ1 := 3.25  // Windshield cowl
	floorY := 0.78
	beltY := 1.72
	headerY := 2.66
	roofY := 3.12

	wheelR := 0.48
	frontAxleZ := 4.05
	rearAxleZ := -2.85

	// Undercarriage frame, axles, fuel tank, exhaust, and mudflaps.
	mschbAddChassis(b, halfW, bodyZ0, frontAxleZ+1.10, floorY, wheelR, frontAxleZ, rearAxleZ, true)

	// Main passenger cabin body with crowned roof profile.
	mschbAddCabinShell(b, halfW, bodyZ0, bodyZ1, floorY, headerY, roofY)

	// Iconic 4 horizontal satin-black rub-rails on both sides.
	mschbAddRubRails(b, halfW, bodyZ0+0.08, bodyZ1-0.06, floorY, beltY, frontAxleZ, rearAxleZ, wheelR)

	// Passenger window row (8 tall split-sash windows per side).
	mschbAddWindowRow(b, halfW, bodyZ0+0.42, bodyZ1-1.15, beltY+0.04, headerY-0.05, 8)

	// Driver side window (+X) and curb-side bi-fold boarding door (-X).
	mschbAddDriverWindow(b, halfW, bodyZ1-1.08, bodyZ1-0.14, beltY+0.04, headerY-0.06)
	mschbAddBoardingDoor(b, -halfW, bodyZ1-1.05, bodyZ1-0.12, floorY-0.22, headerY-0.06)

	// Raked split front windshield with center pillar and twin wipers.
	mschbAddFrontWindshield(b, halfW, bodyZ1, beltY+0.08, headerY-0.04, 0.24)

	// Conventional sloped long engine hood, front fenders, chrome grille, and round headlights.
	hoodZ0 := bodyZ1 - 0.04
	hoodZ1 := 5.28
	mschbAddConventionalNose(b, halfW, hoodZ0, hoodZ1, floorY, beltY+0.08, frontAxleZ, wheelR)

	// Heavy front & rear black steel bumpers with vertical bumper guards.
	mschbAddFrontBumper(b, halfW+0.03, hoodZ1+0.14, 0.56, 0.28, true)
	mschbAddRearBumper(b, halfW+0.03, bodyZ0-0.16, 0.58, 0.28)

	// Front & rear 8-way roof warning light visors and clearance markers.
	mschbAddRoofWarningBar(b, halfW-0.12, bodyZ1-0.02, headerY+0.14, true)
	mschbAddRoofWarningBar(b, halfW-0.12, bodyZ0+0.02, headerY+0.14, false)

	// White roof emergency hatches and optional roof strobe.
	mschbAddRoofEquipment(b, halfW, bodyZ0+0.8, bodyZ1-0.8, roofY, 2, false)

	// Rear emergency door, window glazing, red trim, and taillight clusters.
	mschbAddRearFace(b, halfW, bodyZ0, floorY, beltY, headerY)

	// Crossover hood mirrors and West Coast side mirrors.
	mschbAddMirrors(b, halfW, hoodZ1-0.18, bodyZ1-0.15, beltY+0.05, headerY-0.15, true)

	// Driver-side octagonal STOP sign arm (+X) and front yellow crossing gate arm.
	mschbAddStopSignArm(b, halfW, bodyZ1-0.62, beltY-0.18, stopArm)
	mschbAddCrossingGate(b, halfW, hoodZ1+0.26, 0.58, stopArm)

	// Wheels: single front, dual rear.
	mschbAddWheel(b, halfW-0.14, wheelR, frontAxleZ, 0.26, false, 1)
	mschbAddWheel(b, -(halfW - 0.14), wheelR, frontAxleZ, 0.26, false, -1)
	mschbAddWheel(b, halfW-0.22, wheelR, rearAxleZ, 0.24, true, 1)
	mschbAddWheel(b, -(halfW - 0.22), wheelR, rearAxleZ, 0.24, true, -1)
}

// ---------------------------------------------------------------------------
// Style 2: Transit — High-Capacity Flat-Nose Forward-Control School Bus (Type D)
// ---------------------------------------------------------------------------

func mschbBuildTransit(b *mschbBuilder, stopArm bool) {
	halfW := 1.27
	bodyZ0 := -5.95
	bodyZ1 := 5.95
	floorY := 0.78
	beltY := 1.74
	headerY := 2.70
	roofY := 3.16

	wheelR := 0.49
	frontAxleZ := 3.65
	rearAxleZ := -3.15

	// Undercarriage frame, axles, fuel tank, exhaust, and mudflaps.
	mschbAddChassis(b, halfW, bodyZ0, bodyZ1-0.25, floorY, wheelR, frontAxleZ, rearAxleZ, true)

	// Full-length flat-nose cabin body with gently raked front face.
	mschbAddCabinShell(b, halfW, bodyZ0, bodyZ1-0.12, floorY, headerY, roofY)

	// Flat-nose front fascia (lower yellow panel, slight upper rake, recessed black grille).
	mschbAddTransitFront(b, halfW, bodyZ1-0.12, bodyZ1, floorY, beltY, headerY, roofY)

	// Iconic 4 horizontal satin-black rub-rails on both sides.
	mschbAddRubRails(b, halfW, bodyZ0+0.08, bodyZ1-0.22, floorY, beltY, frontAxleZ, rearAxleZ, wheelR)

	// Long 10-window passenger bank along both sides.
	mschbAddWindowRow(b, halfW, bodyZ0+0.44, bodyZ1-1.35, beltY+0.04, headerY-0.05, 10)

	// Driver side window (+X) and forward curb-side bi-fold boarding door (-X).
	mschbAddDriverWindow(b, halfW, bodyZ1-1.28, bodyZ1-0.24, beltY+0.04, headerY-0.06)
	mschbAddBoardingDoor(b, -halfW, bodyZ1-1.24, bodyZ1-0.26, floorY-0.22, headerY-0.06)

	// Heavy front & rear black bumpers with guards.
	mschbAddFrontBumper(b, halfW+0.03, bodyZ1+0.12, 0.56, 0.28, true)
	mschbAddRearBumper(b, halfW+0.03, bodyZ0-0.16, 0.58, 0.28)

	// Front & rear 8-way roof warning light bars.
	mschbAddRoofWarningBar(b, halfW-0.10, bodyZ1-0.10, headerY+0.15, true)
	mschbAddRoofWarningBar(b, halfW-0.10, bodyZ0+0.02, headerY+0.15, false)

	// Roof emergency hatches + roof A/C condenser pod.
	mschbAddRoofEquipment(b, halfW, bodyZ0+0.9, bodyZ1-0.9, roofY, 2, true)

	// Rear emergency door, window glazing, red trim, and taillights.
	mschbAddRearFace(b, halfW, bodyZ0, floorY, beltY, headerY)

	// Transit front crossover mirrors & side mirrors.
	mschbAddMirrors(b, halfW, bodyZ1-0.10, bodyZ1-0.30, beltY+0.06, headerY-0.12, false)

	// Driver-side octagonal STOP sign arm (+X) and front yellow crossing gate arm.
	mschbAddStopSignArm(b, halfW, bodyZ1-0.82, beltY-0.16, stopArm)
	mschbAddCrossingGate(b, halfW, bodyZ1+0.24, 0.58, stopArm)

	// Wheels: single front, dual rear.
	mschbAddWheel(b, halfW-0.14, wheelR, frontAxleZ, 0.26, false, 1)
	mschbAddWheel(b, -(halfW - 0.14), wheelR, frontAxleZ, 0.26, false, -1)
	mschbAddWheel(b, halfW-0.22, wheelR, rearAxleZ, 0.24, true, 1)
	mschbAddWheel(b, -(halfW - 0.22), wheelR, rearAxleZ, 0.24, true, -1)
}

// ---------------------------------------------------------------------------
// Style 3: Short — Compact Cutaway Van-Chassis School Minibus (Type A)
// ---------------------------------------------------------------------------

func mschbBuildShort(b *mschbBuilder, stopArm bool) {
	halfW := 1.12
	bodyZ0 := -3.30
	bodyZ1 := 1.75
	floorY := 0.66
	beltY := 1.54
	headerY := 2.38
	roofY := 2.74

	wheelR := 0.41
	frontAxleZ := 2.25
	rearAxleZ := -1.45

	// Undercarriage frame, axles, fuel tank, exhaust, and mudflaps.
	mschbAddChassis(b, halfW, bodyZ0, frontAxleZ+0.88, floorY, wheelR, frontAxleZ, rearAxleZ, false)

	// Main cutaway minibus cabin body.
	mschbAddCabinShell(b, halfW, bodyZ0, bodyZ1, floorY, headerY, roofY)

	// 4 horizontal black rub-rails.
	mschbAddRubRails(b, halfW, bodyZ0+0.08, bodyZ1-0.06, floorY, beltY, frontAxleZ, rearAxleZ, wheelR)

	// Compact 4-window passenger row per side.
	mschbAddWindowRow(b, halfW, bodyZ0+0.36, bodyZ1-0.92, beltY+0.04, headerY-0.05, 4)

	// Driver side window (+X) and curb-side bi-fold boarding door (-X).
	mschbAddDriverWindow(b, halfW, bodyZ1-0.86, bodyZ1-0.10, beltY+0.04, headerY-0.06)
	mschbAddBoardingDoor(b, -halfW, bodyZ1-0.86, bodyZ1-0.10, floorY-0.18, headerY-0.06)

	// Van-style raked windshield.
	mschbAddFrontWindshield(b, halfW-0.06, bodyZ1, beltY+0.02, headerY-0.12, 0.30)

	// Compact van cutaway nose, grille, and wide rectangular headlights.
	noseZ1 := 3.22
	mschbAddVanNose(b, halfW-0.08, bodyZ1-0.04, noseZ1, floorY-0.04, beltY+0.02, frontAxleZ, wheelR)

	// Front & rear bumpers.
	mschbAddFrontBumper(b, halfW-0.04, noseZ1+0.12, 0.48, 0.24, false)
	mschbAddRearBumper(b, halfW+0.02, bodyZ0-0.14, 0.50, 0.24)

	// Front & rear roof warning light bars.
	mschbAddRoofWarningBar(b, halfW-0.10, bodyZ1-0.02, headerY+0.12, true)
	mschbAddRoofWarningBar(b, halfW-0.10, bodyZ0+0.02, headerY+0.12, false)

	// Single white roof emergency escape hatch + amber roof strobe beacon.
	mschbAddRoofEquipment(b, halfW, bodyZ0+0.55, bodyZ1-0.55, roofY, 1, false)

	// Rear emergency door and taillight clusters.
	mschbAddRearFace(b, halfW, bodyZ0, floorY, beltY, headerY)

	// Compact side and crossover mirrors.
	mschbAddMirrors(b, halfW, noseZ1-0.12, bodyZ1-0.10, beltY, headerY-0.18, true)

	// Driver-side octagonal STOP sign arm (+X) and front crossing gate arm.
	mschbAddStopSignArm(b, halfW, bodyZ1-0.50, beltY-0.16, stopArm)
	mschbAddCrossingGate(b, halfW-0.06, noseZ1+0.22, 0.50, stopArm)

	// Wheels: single front, dual rear.
	mschbAddWheel(b, halfW-0.18, wheelR, frontAxleZ, 0.22, false, 1)
	mschbAddWheel(b, -(halfW - 0.18), wheelR, frontAxleZ, 0.22, false, -1)
	mschbAddWheel(b, halfW-0.19, wheelR, rearAxleZ, 0.20, true, 1)
	mschbAddWheel(b, -(halfW - 0.19), wheelR, rearAxleZ, 0.20, true, -1)
}

// ---------------------------------------------------------------------------
// Shared School Bus Sub-Assemblies
// ---------------------------------------------------------------------------

func mschbAddCabinShell(b *mschbBuilder, halfW, z0, z1, floorY, headerY, roofY float64) {
	// Main yellow side body + crowned yellow upper shoulder.
	bodySections := []mschbSection{
		{z: z0, yBot: floorY, yTop: headerY + 0.16, halfW: halfW, bevelTop: 0.20, bevelBot: 0.04},
		{z: z1, yBot: floorY, yTop: headerY + 0.16, halfW: halfW, bevelTop: 0.20, bevelBot: 0.04},
	}
	b.bodyYellow.addLoftZ(bodySections, true, true)

	// Painted heat-reflective white roof cap crowning cleanly above the yellow header.
	roofSections := []mschbSection{
		{z: z0 + 0.04, yBot: headerY + 0.14, yTop: roofY, halfW: halfW - 0.12, bevelTop: 0.24, bevelBot: 0.02},
		{z: z1 - 0.04, yBot: headerY + 0.14, yTop: roofY, halfW: halfW - 0.12, bevelTop: 0.24, bevelBot: 0.02},
	}
	b.roofWhite.addLoftZ(roofSections, true, true)

	// Subtle side rain gutter trim along the roof-wall seam.
	gutterY := headerY + 0.12
	lenZ := z1 - z0
	cz := 0.5 * (z0 + z1)
	b.trimBlack.addBox(halfW+0.012, gutterY, cz, 0.03, 0.035, lenZ-0.06)
	b.trimBlack.addBox(-(halfW + 0.012), gutterY, cz, 0.03, 0.035, lenZ-0.06)
}

func mschbAddRubRails(b *mschbBuilder, halfW, z0, z1, floorY, beltY, frontAxleZ, rearAxleZ, wheelR float64) {
	// Four classic horizontal black rub-rails along the yellow side panels.
	railYs := []float64{
		floorY + 0.09,
		floorY + 0.34,
		beltY - 0.22,
		beltY - 0.02,
	}
	wheelClear := wheelR + 0.12
	for _, ry := range railYs {
		isLow := ry < floorY+0.42
		for _, side := range []float64{-1, 1} {
			x := side * (halfW + 0.016)
			if !isLow {
				// Continuous upper rub-rails.
				b.trimBlack.addBox(x, ry, 0.5*(z0+z1), 0.036, 0.065, z1-z0)
				continue
			}
			// Lower rub-rails break cleanly around rear wheel arch (and front wheel arch if within cabin).
			segs := mschbSplitInterval(z0, z1, rearAxleZ-wheelClear, rearAxleZ+wheelClear)
			if frontAxleZ < z1-0.20 {
				var next [][2]float64
				for _, seg := range segs {
					next = append(next, mschbSplitInterval(seg[0], seg[1], frontAxleZ-wheelClear, frontAxleZ+wheelClear)...)
				}
				segs = next
			}
			for _, seg := range segs {
				if seg[1]-seg[0] < 0.12 {
					continue
				}
				b.trimBlack.addBox(x, ry, 0.5*(seg[0]+seg[1]), 0.036, 0.065, seg[1]-seg[0])
			}
		}
	}

	// Black rubber wheel arch flares over rear wheels (and front wheels when inside cabin).
	for _, side := range []float64{-1, 1} {
		mschbAddWheelArch(b, side*(halfW+0.018), rearAxleZ, floorY, wheelR+0.10, side)
		if frontAxleZ < z1-0.25 {
			mschbAddWheelArch(b, side*(halfW+0.018), frontAxleZ, floorY, wheelR+0.10, side)
		}
	}
}

func mschbAddWheelArch(b *mschbBuilder, x, axleZ, floorY, r, side float64) {
	// Semi-octagonal wheel arch trim flare around the upper wheel cutout.
	archY := math.Max(floorY+0.05, r*0.85)
	const segs = 6
	for i := 0; i < segs; i++ {
		a0 := float64(i) * math.Pi / float64(segs)
		a1 := float64(i+1) * math.Pi / float64(segs)
		z0 := axleZ + math.Cos(a0)*r
		y0 := archY - r*0.42 + math.Sin(a0)*r*0.58
		z1 := axleZ + math.Cos(a1)*r
		y1 := archY - r*0.42 + math.Sin(a1)*r*0.58
		if y0 < floorY-0.06 && y1 < floorY-0.06 {
			continue
		}
		p0 := math3d.Vec3{X: float32(x), Y: float32(y0), Z: float32(z0)}
		p1 := math3d.Vec3{X: float32(x), Y: float32(y1), Z: float32(z1)}
		b.trimBlack.addCylinder(p0, p1, 0.042, 0.042, 6)
	}
	_ = side
}

func mschbAddWindowRow(b *mschbBuilder, halfW, z0, z1, y0, y1 float64, count int) {
	if count < 1 {
		count = 1
	}
	totalLen := z1 - z0
	pitch := totalLen / float64(count)
	winH := y1 - y0
	winMidY := 0.5 * (y0 + y1)

	// Continuous black window frame border top and bottom.
	for _, side := range []float64{-1, 1} {
		fx := side * (halfW + 0.010)
		b.trimBlack.addBox(fx, y0, 0.5*(z0+z1), 0.024, 0.042, totalLen+0.06)
		b.trimBlack.addBox(fx, y1, 0.5*(z0+z1), 0.024, 0.042, totalLen+0.06)

		// End mullions.
		b.trimBlack.addBox(fx, winMidY, z0, 0.026, winH+0.04, 0.055)
		b.trimBlack.addBox(fx, winMidY, z1, 0.026, winH+0.04, 0.055)

		for i := 0; i < count; i++ {
			wz0 := z0 + float64(i)*pitch
			wz1 := wz0 + pitch
			wcz := 0.5 * (wz0 + wz1)
			paneLen := pitch - 0.065

			// Slight deterministic seed variation: 1-2 windows partially lowered upper sash.
			sashDrop := 0.0
			if b.rng.Float64() < 0.22 {
				sashDrop = 0.08 + b.rng.Float64()*0.10
			}

			// Tinted glass pane.
			b.glass.addBox(side*(halfW+0.004), winMidY, wcz, 0.018, winH-0.04, paneLen)

			// Classic school bus horizontal split-sash bar.
			sashY := y0 + winH*0.56 - sashDrop
			b.trimBlack.addBox(side*(halfW+0.014), sashY, wcz, 0.026, 0.028, paneLen)

			// Vertical pillar mullion between windows.
			if i > 0 {
				b.trimBlack.addBox(fx, winMidY, wz0, 0.026, winH+0.04, 0.055)
			}
		}

		// Side amber & red safety marker reflectors along the lower skirt.
		b.flasherAmber.addBox(side*(halfW+0.016), y0-0.78, z1-0.25, 0.026, 0.055, 0.14)
		b.flasherAmber.addBox(side*(halfW+0.016), y0-0.78, 0.5*(z0+z1), 0.026, 0.055, 0.14)
		b.flasherRed.addBox(side*(halfW+0.016), y0-0.78, z0+0.25, 0.026, 0.055, 0.14)
	}
}

func mschbAddDriverWindow(b *mschbBuilder, halfW, z0, z1, y0, y1 float64) {
	cz := 0.5 * (z0 + z1)
	dz := z1 - z0
	cy := 0.5 * (y0 + y1)
	dy := y1 - y0
	b.trimBlack.addBox(halfW+0.012, cy, cz, 0.026, dy+0.05, dz+0.05)
	b.glass.addBox(halfW+0.018, cy, cz, 0.018, dy-0.04, dz-0.06)
	// Vertical sliding divider.
	b.trimBlack.addBox(halfW+0.022, cy, cz-0.04, 0.024, dy-0.02, 0.032)
}

func mschbAddBoardingDoor(b *mschbBuilder, x, z0, z1, yBot, yTop float64) {
	cz := 0.5 * (z0 + z1)
	dz := z1 - z0
	cy := 0.5 * (yBot + yTop)
	dy := yTop - yBot

	// Outer black door frame.
	b.trimBlack.addBox(x-0.012, cy, cz, 0.030, dy+0.04, dz+0.04)

	// Two bi-fold glazed door leaves (upper + lower glass panels each).
	halfLeaf := dz*0.5 - 0.05
	for _, offset := range []float64{-dz * 0.25, dz * 0.25} {
		lz := cz + offset
		// Upper glass pane.
		b.glass.addBox(x-0.020, yBot+dy*0.72, lz, 0.018, dy*0.42, halfLeaf)
		// Lower glass pane.
		b.glass.addBox(x-0.020, yBot+dy*0.26, lz, 0.018, dy*0.36, halfLeaf)
	}
	// Center rubber weatherstrip and horizontal crossbar.
	b.rubber.addBox(x-0.022, cy, cz, 0.024, dy, 0.045)
	b.trimBlack.addBox(x-0.020, yBot+dy*0.49, cz, 0.026, 0.055, dz)

	// Exterior chrome boarding grab bar.
	b.chrome.addCylinderY(x-0.055, yBot+0.25, yBot+1.05, z0-0.05, 0.016, 0.016, 8)
	b.chrome.addBox(x-0.030, yBot+0.25, z0-0.05, 0.06, 0.025, 0.025)
	b.chrome.addBox(x-0.030, yBot+1.05, z0-0.05, 0.06, 0.025, 0.025)
}

func mschbAddFrontWindshield(b *mschbBuilder, halfW, zBase, yBot, yTop, rake float64) {
	// Raked split front windshield with black perimeter gasket, center divider, and twin wipers.
	w := halfW - 0.10
	zTop := zBase - rake
	zBot := zBase + 0.04

	// Black gasket frame backing.
	p00 := math3d.Vec3{X: float32(-w - 0.04), Y: float32(yBot - 0.03), Z: float32(zBot)}
	p10 := math3d.Vec3{X: float32(w + 0.04), Y: float32(yBot - 0.03), Z: float32(zBot)}
	p11 := math3d.Vec3{X: float32(w + 0.04), Y: float32(yTop + 0.03), Z: float32(zTop)}
	p01 := math3d.Vec3{X: float32(-w - 0.04), Y: float32(yTop + 0.03), Z: float32(zTop)}
	b.trimBlack.addThickQuad(p00, p10, p11, p01, 0.035)

	// Left and right tinted glass panes.
	for _, side := range []float64{-1, 1} {
		x0 := 0.03 * side
		x1 := w * side
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		g00 := math3d.Vec3{X: float32(x0), Y: float32(yBot + 0.02), Z: float32(zBot + 0.02)}
		g10 := math3d.Vec3{X: float32(x1), Y: float32(yBot + 0.02), Z: float32(zBot + 0.02)}
		g11 := math3d.Vec3{X: float32(x1), Y: float32(yTop - 0.02), Z: float32(zTop + 0.02)}
		g01 := math3d.Vec3{X: float32(x0), Y: float32(yTop - 0.02), Z: float32(zTop + 0.02)}
		b.glass.addThickQuad(g00, g10, g11, g01, 0.022)
	}

	// Twin black windshield wipers.
	for _, wx := range []float64{-w * 0.45, w * 0.45} {
		base := math3d.Vec3{X: float32(wx), Y: float32(yBot + 0.03), Z: float32(zBot + 0.05)}
		tip := math3d.Vec3{X: float32(wx - 0.36), Y: float32(yBot + 0.46), Z: float32(zBot - rake*0.48 + 0.05)}
		b.trimBlack.addCylinder(base, tip, 0.012, 0.010, 6)
	}
}

func mschbAddConventionalNose(b *mschbBuilder, halfW, z0, z1, floorY, cowlY, frontAxleZ, wheelR float64) {
	// Sloped central engine hood loft from cowl to front grille.
	hoodW := halfW * 0.68
	noseTopY := cowlY - 0.24
	hoodSections := []mschbSection{
		{z: z0, yBot: floorY + 0.06, yTop: cowlY, halfW: hoodW, bevelTop: 0.16, bevelBot: 0.04},
		{z: z1 - 0.18, yBot: floorY + 0.06, yTop: noseTopY + 0.04, halfW: hoodW * 0.94, bevelTop: 0.14, bevelBot: 0.04},
		{z: z1, yBot: floorY + 0.08, yTop: noseTopY - 0.04, halfW: hoodW * 0.88, bevelTop: 0.12, bevelBot: 0.04},
	}
	b.bodyYellow.addLoftZ(hoodSections, true, true)

	// Sculpted front fenders flanking the hood over the front wheels.
	fenderY := floorY + 0.68
	fenderLen := z1 - z0 - 0.08
	fenderCZ := 0.5 * (z0 + z1)
	for _, side := range []float64{-1, 1} {
		fx := side * (hoodW + (halfW-hoodW)*0.48)
		fw := halfW - hoodW + 0.08
		b.bodyYellow.addBox(fx, fenderY, fenderCZ, fw, 0.34, fenderLen)
		// Sloped front fender drop.
		b.bodyYellow.addBox(fx, fenderY-0.22, z1-0.20, fw*0.95, 0.36, 0.36)
		// Black rubber wheel arch flare on front fender.
		mschbAddWheelArch(b, side*(halfW-0.01), frontAxleZ, floorY, wheelR+0.10, side)
		// Side hood air intake louver.
		b.trimBlack.addBox(side*(hoodW+0.01), cowlY-0.30, z0+0.42, 0.03, 0.18, 0.36)
	}

	// Chrome radiator grille surround + vertical chrome slats.
	grilleY := 0.5 * (floorY + 0.18 + noseTopY - 0.08)
	grilleH := (noseTopY - 0.08) - (floorY + 0.18)
	grilleW := hoodW * 1.44
	b.trimBlack.addBox(0, grilleY, z1+0.01, grilleW+0.06, grilleH+0.06, 0.05)
	b.chrome.addBox(0, grilleY+grilleH*0.5+0.02, z1+0.03, grilleW+0.08, 0.04, 0.05)
	b.chrome.addBox(0, grilleY-grilleH*0.5-0.02, z1+0.03, grilleW+0.08, 0.04, 0.05)
	const slats = 9
	for i := 0; i < slats; i++ {
		t := -0.45 + 0.90*float64(i)/float64(slats-1)
		b.chrome.addBox(t*grilleW, grilleY, z1+0.035, 0.032, grilleH-0.04, 0.04)
	}

	// Twin round headlights in black bezels + amber turn signal lamps.
	hlY := floorY + 0.38
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - 0.24)
		b.trimBlack.addBox(hx, hlY, z1-0.02, 0.26, 0.24, 0.08)
		b.chrome.addCylinderZ(hx, hlY, z1+0.01, z1+0.05, 0.095, 0.095, 12)
		b.headlight.addCylinderZ(hx, hlY, z1+0.03, z1+0.06, 0.078, 0.078, 12)
		// Amber turn signal next to headlight.
		b.flasherAmber.addBox(hx-side*0.16, hlY-0.14, z1+0.02, 0.12, 0.065, 0.04)
	}
}

func mschbAddTransitFront(b *mschbBuilder, halfW, z0, z1, floorY, beltY, headerY, roofY float64) {
	// Flat-nose front yellow fascia below the panoramic windshield.
	b.bodyYellow.addBox(0, 0.5*(floorY+beltY+0.06), 0.5*(z0+z1), halfW*2.0, (beltY+0.06)-floorY, z1-z0+0.04)

	// Upper overhead destination/SCHOOL BUS brow visor.
	b.bodyYellow.addBox(0, 0.5*(headerY+roofY-0.14), z1-0.04, halfW*1.92, (roofY-0.14)-headerY+0.12, 0.18)
	b.trimBlack.addBox(0, headerY+0.04, z1+0.05, halfW*1.36, 0.18, 0.03)

	// Panoramic split windshield.
	mschbAddFrontWindshield(b, halfW-0.04, z1-0.02, beltY+0.06, headerY-0.06, 0.14)

	// Wide black lower grille with horizontal chrome bars.
	grilleY := floorY + 0.42
	grilleW := halfW * 1.18
	b.trimBlack.addBox(0, grilleY, z1+0.02, grilleW, 0.46, 0.05)
	for i := 0; i < 4; i++ {
		by := grilleY - 0.15 + float64(i)*0.10
		b.chrome.addBox(0, by, z1+0.045, grilleW-0.08, 0.028, 0.03)
	}

	// Quad recessed rectangular headlights + outer amber turn signals.
	hlY := floorY + 0.34
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - 0.24)
		b.trimBlack.addBox(hx, hlY, z1+0.02, 0.36, 0.18, 0.05)
		b.headlight.addBox(hx-side*0.07, hlY, z1+0.045, 0.12, 0.12, 0.03)
		b.headlight.addBox(hx+side*0.08, hlY, z1+0.045, 0.12, 0.12, 0.03)
		b.flasherAmber.addBox(hx, hlY+0.16, z1+0.04, 0.16, 0.06, 0.03)
	}
}

func mschbAddVanNose(b *mschbBuilder, halfW, z0, z1, floorY, cowlY, frontAxleZ, wheelR float64) {
	// Compact cutaway van hood sloping forward.
	noseTopY := cowlY - 0.28
	noseSections := []mschbSection{
		{z: z0, yBot: floorY, yTop: cowlY, halfW: halfW, bevelTop: 0.18, bevelBot: 0.06},
		{z: z1 - 0.22, yBot: floorY, yTop: noseTopY + 0.06, halfW: halfW * 0.96, bevelTop: 0.16, bevelBot: 0.06},
		{z: z1, yBot: floorY + 0.06, yTop: noseTopY - 0.06, halfW: halfW * 0.90, bevelTop: 0.14, bevelBot: 0.06},
	}
	b.bodyYellow.addLoftZ(noseSections, true, true)

	// Wheel arches on compact van front fenders.
	for _, side := range []float64{-1, 1} {
		mschbAddWheelArch(b, side*(halfW+0.01), frontAxleZ, floorY+0.06, wheelR+0.09, side)
	}

	// Chrome van grille with horizontal bars.
	grilleY := floorY + 0.38
	grilleW := halfW * 1.10
	b.trimBlack.addBox(0, grilleY, z1+0.015, grilleW, 0.36, 0.05)
	for i := 0; i < 3; i++ {
		by := grilleY - 0.10 + float64(i)*0.10
		b.chrome.addBox(0, by, z1+0.04, grilleW-0.06, 0.032, 0.03)
	}

	// Wide rectangular van headlights and amber corner signals.
	hlY := floorY + 0.40
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - 0.24)
		b.trimBlack.addBox(hx, hlY, z1+0.015, 0.30, 0.18, 0.05)
		b.headlight.addBox(hx-side*0.04, hlY, z1+0.04, 0.18, 0.13, 0.03)
		b.flasherAmber.addBox(hx+side*0.10, hlY, z1+0.04, 0.08, 0.13, 0.03)
	}
}

func mschbAddFrontBumper(b *mschbBuilder, halfW, z, y, h float64, guards bool) {
	// Heavy satin-black steel front bumper with rubber end caps.
	b.trimBlack.addBox(0, y, z, halfW*2.02, h, 0.18)
	for _, side := range []float64{-1, 1} {
		b.rubber.addBox(side*(halfW+0.02), y, z-0.06, 0.08, h*0.92, 0.24)
		if guards {
			// Vertical steel bumper guards.
			b.trimBlack.addBox(side*0.44, y+0.04, z+0.10, 0.08, h+0.12, 0.08)
		}
	}
	// License plate backing.
	b.chrome.addBox(0, y, z+0.10, 0.32, 0.16, 0.02)
}

func mschbAddRearBumper(b *mschbBuilder, halfW, z, y, h float64) {
	b.trimBlack.addBox(0, y, z, halfW*2.04, h, 0.22)
	for _, side := range []float64{-1, 1} {
		b.rubber.addBox(side*(halfW+0.02), y, z+0.06, 0.08, h*0.92, 0.26)
	}
}

func mschbAddRoofWarningBar(b *mschbBuilder, halfW, z, y float64, isFront bool) {
	dir := 1.0
	if !isFront {
		dir = -1.0
	}
	// Recessed black light-bar brow housing.
	b.trimBlack.addBox(0, y, z+dir*0.04, halfW*1.82, 0.24, 0.10)

	// 8-way school bus warning lights: outer red flashers, inner amber flashers.
	outerX := halfW * 0.76
	innerX := halfW * 0.56
	for _, side := range []float64{-1, 1} {
		// Red outer flasher with black visor hood.
		b.trimBlack.addBox(side*outerX, y+0.08, z+dir*0.10, 0.18, 0.04, 0.10)
		b.flasherRed.addCylinderZ(side*outerX, y, z+dir*0.07, z+dir*0.11, 0.072, 0.072, 12)

		// Amber inner flasher with black visor hood.
		b.trimBlack.addBox(side*innerX, y+0.08, z+dir*0.10, 0.18, 0.04, 0.10)
		b.flasherAmber.addCylinderZ(side*innerX, y, z+dir*0.07, z+dir*0.11, 0.072, 0.072, 12)
	}

	// Center 3-cluster roof clearance marker lights (amber front, red rear).
	for _, mx := range []float64{-0.22, 0.0, 0.22} {
		if isFront {
			b.flasherAmber.addBox(mx, y+0.14, z+dir*0.06, 0.08, 0.045, 0.05)
		} else {
			b.flasherRed.addBox(mx, y+0.14, z+dir*0.06, 0.08, 0.045, 0.05)
		}
	}
}

func mschbAddRoofEquipment(b *mschbBuilder, halfW, z0, z1, roofY float64, hatchCount int, hasAC bool) {
	// Emergency roof escape hatches along the white roof centerline.
	for i := 0; i < hatchCount; i++ {
		t := 0.5
		if hatchCount > 1 {
			t = 0.25 + 0.50*float64(i)/float64(hatchCount-1)
		}
		hz := z0 + t*(z1-z0) + (b.rng.Float64()-0.5)*0.18
		b.trimBlack.addBox(0, roofY+0.025, hz, 0.68, 0.05, 0.68)
		b.roofWhite.addBox(0, roofY+0.065, hz, 0.62, 0.05, 0.62)
	}

	// Optional transit roof A/C condenser pod.
	if hasAC {
		acZ := z0 + 0.55*(z1-z0)
		b.roofWhite.addBox(0, roofY+0.12, acZ, halfW*1.12, 0.22, 1.85)
		b.trimBlack.addBox(0, roofY+0.24, acZ-0.35, 0.68, 0.04, 0.68)
		b.trimBlack.addBox(0, roofY+0.24, acZ+0.35, 0.68, 0.04, 0.68)
	}

	// Low-profile roof strobe beacon near the rear.
	strobeZ := z0 + 0.35 + b.rng.Float64()*0.25
	b.chrome.addCylinderY(0, roofY, roofY+0.04, strobeZ, 0.07, 0.06, 10)
	b.headlight.addCylinderY(0, roofY+0.04, roofY+0.11, strobeZ, 0.055, 0.048, 10)
}

func mschbAddRearFace(b *mschbBuilder, halfW, z0, floorY, beltY, headerY float64) {
	// Centered rear emergency exit door.
	doorW := 0.96
	doorY0 := floorY + 0.08
	doorY1 := headerY - 0.06
	doorCY := 0.5 * (doorY0 + doorY1)
	doorH := doorY1 - doorY0

	// Black door seam frame + red emergency door header trim.
	b.trimBlack.addBox(0, doorCY, z0-0.015, doorW+0.06, doorH+0.06, 0.03)
	b.bodyYellow.addBox(0, doorCY, z0-0.020, doorW, doorH, 0.025)
	b.stopRed.addBox(0, doorY1+0.06, z0-0.022, doorW+0.16, 0.09, 0.025)

	// Upper and lower emergency door glass panes.
	b.glass.addBox(0, beltY+0.42, z0-0.030, doorW-0.18, 0.66, 0.02)
	b.glass.addBox(0, beltY-0.34, z0-0.030, doorW-0.22, 0.44, 0.02)

	// Chrome door handle and hinges.
	b.chrome.addBox(doorW*0.38, beltY-0.02, z0-0.045, 0.04, 0.18, 0.04)
	for _, hy := range []float64{doorY0 + 0.32, doorY1 - 0.32} {
		b.trimBlack.addBox(-doorW*0.50, hy, z0-0.035, 0.05, 0.14, 0.04)
	}

	// Flanking rear corner windows + rear taillight, turn, and backup clusters.
	for _, side := range []float64{-1, 1} {
		cx := side * (doorW*0.5 + (halfW-doorW*0.5)*0.52)
		cw := (halfW - doorW*0.5) * 0.68
		b.trimBlack.addBox(cx, beltY+0.42, z0-0.018, cw+0.04, 0.70, 0.03)
		b.glass.addBox(cx, beltY+0.42, z0-0.028, cw-0.04, 0.62, 0.02)

		// Rear brake/tail lamp (red), turn lamp (amber), and backup lamp (white).
		lx := side * (halfW - 0.24)
		b.trimBlack.addBox(lx, floorY+0.68, z0-0.020, 0.22, 0.62, 0.04)
		b.flasherRed.addCylinderZ(lx, floorY+0.84, z0-0.05, z0-0.02, 0.072, 0.072, 12)
		b.flasherAmber.addCylinderZ(lx, floorY+0.66, z0-0.05, z0-0.02, 0.068, 0.068, 12)
		b.headlight.addCylinderZ(lx, floorY+0.49, z0-0.05, z0-0.02, 0.056, 0.056, 10)
	}
}

func mschbAddMirrors(b *mschbBuilder, halfW, frontZ, cabZ, beltY, headerY float64, hasHood bool) {
	// West Coast rectangular side mirrors on chrome tubing brackets.
	for _, side := range []float64{-1, 1} {
		mx := side * (halfW + 0.24)
		topAnchor := math3d.Vec3{X: float32(side * halfW), Y: float32(headerY - 0.04), Z: float32(cabZ)}
		topOut := math3d.Vec3{X: float32(mx), Y: float32(headerY - 0.04), Z: float32(cabZ + 0.08)}
		botAnchor := math3d.Vec3{X: float32(side * halfW), Y: float32(beltY + 0.06), Z: float32(cabZ)}
		botOut := math3d.Vec3{X: float32(mx), Y: float32(beltY + 0.06), Z: float32(cabZ + 0.08)}
		b.chrome.addCylinder(topAnchor, topOut, 0.014, 0.014, 6)
		b.chrome.addCylinder(botAnchor, botOut, 0.014, 0.014, 6)
		b.chrome.addCylinder(topOut, botOut, 0.014, 0.014, 6)

		// Mirror housing + reflective face.
		my := 0.5 * (headerY + beltY)
		b.trimBlack.addBox(mx, my, cabZ+0.09, 0.14, 0.36, 0.05)
		b.chrome.addBox(mx, my, cabZ+0.06, 0.11, 0.32, 0.02)

		// Front convex crossover pedestrian mirrors.
		crossX := side * (halfW + 0.16)
		crossY := beltY - 0.05
		if !hasHood {
			crossY = beltY + 0.12
		}
		anchor := math3d.Vec3{X: float32(side * (halfW - 0.14)), Y: float32(crossY - 0.16), Z: float32(frontZ)}
		head := math3d.Vec3{X: float32(crossX), Y: float32(crossY + 0.12), Z: float32(frontZ + 0.26)}
		b.chrome.addCylinder(anchor, head, 0.014, 0.014, 6)
		b.trimBlack.addSphere(float64(head.X), float64(head.Y), float64(head.Z), 0.10, 6, 10)
	}
}

func mschbAddStopSignArm(b *mschbBuilder, halfW, hingeZ, centerY float64, deployed bool) {
	// Actuator housing bolted to the driver-side (+X) body below the driver window.
	hx := halfW + 0.03
	b.trimBlack.addBox(hx, centerY, hingeZ, 0.06, 0.24, 0.14)

	signR := 0.24
	if deployed {
		// Swung out 90 degrees into the traffic lane (+X).
		armLen := 0.34
		signX := hx + armLen + signR*0.62
		b.trimBlack.addBox(hx+armLen*0.5, centerY, hingeZ, armLen, 0.07, 0.04)
		// White/chrome octagonal border rim + red octagonal STOP blade facing +Z/-Z.
		b.roofWhite.addOctagonPrismZ(signX, centerY, hingeZ-0.016, hingeZ+0.016, signR+0.022)
		b.stopRed.addOctagonPrismZ(signX, centerY, hingeZ-0.020, hingeZ+0.020, signR)
		// Top & bottom flashing red LEDs on both front and back faces.
		for _, dy := range []float64{-0.12, 0.12} {
			b.flasherRed.addCylinderZ(signX, centerY+dy, hingeZ-0.032, hingeZ+0.032, 0.036, 0.036, 10)
		}
	} else {
		// Stowed flush against the driver-side wall (+X), extending rearward along -Z.
		signZ := hingeZ - 0.30
		signX := hx + 0.035
		b.trimBlack.addBox(signX-0.015, centerY, hingeZ-0.12, 0.035, 0.07, 0.22)
		b.roofWhite.addOctagonPrismX(signX-0.014, signX+0.014, centerY, signZ, signR+0.020)
		b.stopRed.addOctagonPrismX(signX-0.018, signX+0.018, centerY, signZ, signR)
		for _, dy := range []float64{-0.12, 0.12} {
			b.flasherRed.addCylinderX(signX-0.026, signX+0.026, centerY+dy, signZ, 0.034, 0.034, 10)
		}
	}
}

func mschbAddCrossingGate(b *mschbBuilder, halfW, bumperZ, bumperY float64, deployed bool) {
	// Front yellow pedestrian crossing gate arm mounted on the curb side (-X) of the front bumper.
	pivotX := -(halfW - 0.16)
	b.trimBlack.addBox(pivotX, bumperY, bumperZ+0.02, 0.14, 0.18, 0.12)

	armLen := halfW * 1.55
	if deployed {
		// Swung forward (+Z) ahead of the nose to keep students visible to the driver.
		armZ := bumperZ + 0.06 + armLen*0.5
		b.bodyYellow.addBox(pivotX, bumperY, armZ, 0.042, 0.055, armLen)
		b.rubber.addBox(pivotX, bumperY, bumperZ+0.06+armLen, 0.052, 0.065, 0.06)
	} else {
		// Folded neatly across the front bumper along +X.
		armX := pivotX + armLen*0.5
		b.bodyYellow.addBox(armX, bumperY, bumperZ+0.05, armLen, 0.050, 0.038)
		b.rubber.addBox(pivotX+armLen, bumperY, bumperZ+0.05, 0.06, 0.058, 0.048)
	}
}

func mschbAddChassis(b *mschbBuilder, halfW, z0, z1, floorY, wheelR, frontAxleZ, rearAxleZ float64, fullSize bool) {
	railY := floorY - 0.14
	railLen := z1 - z0 - 0.16
	railCZ := 0.5 * (z0 + z1)
	railX := halfW * 0.42

	// Twin steel frame rails and crossmembers.
	for _, side := range []float64{-1, 1} {
		b.trimBlack.addBox(side*railX, railY, railCZ, 0.12, 0.18, railLen)
	}
	for _, z := range []float64{z0 + 0.55, rearAxleZ, 0.5 * (rearAxleZ + frontAxleZ), frontAxleZ} {
		b.trimBlack.addBox(0, railY, z, railX*2.0, 0.12, 0.14)
	}

	// Front and rear solid axles + rear differential pumpkin.
	b.trimBlack.addCylinderX(-(halfW - 0.20), halfW-0.20, wheelR, frontAxleZ, 0.06, 0.06, 8)
	b.trimBlack.addCylinderX(-(halfW - 0.24), halfW-0.24, wheelR, rearAxleZ, 0.075, 0.075, 8)
	b.trimBlack.addSphere(0, wheelR, rearAxleZ, 0.17, 6, 10)

	// Under-floor fuel tank and battery compartment.
	tankLen := 1.15
	if !fullSize {
		tankLen = 0.78
	}
	b.trimBlack.addBox(-(railX + 0.28), railY-0.10, 0.5*(rearAxleZ+frontAxleZ)-0.25, 0.42, 0.30, tankLen)
	b.trimBlack.addBox(railX+0.26, railY-0.08, frontAxleZ-1.45, 0.38, 0.26, 0.65)

	// Chrome exhaust pipe exiting at rear driver side.
	b.chrome.addCylinderZ(railX+0.12, railY-0.14, z0-0.08, rearAxleZ-0.30, 0.042, 0.042, 8)

	// Black rubber mudflaps behind rear wheels.
	for _, side := range []float64{-1, 1} {
		b.rubber.addBox(side*(halfW-0.24), wheelR*0.62, rearAxleZ-wheelR-0.14, 0.44, 0.42, 0.03)
	}
}

func mschbAddWheel(b *mschbBuilder, cx, wheelR, cz, tireW float64, dual bool, side float64) {
	// Build a grounded wheel whose lowest tire vertex rests at y = 0.
	addSingleTire := func(xCenter float64) {
		x0 := xCenter - tireW*0.5
		x1 := xCenter + tireW*0.5
		// Main rubber tire cylinder (18 sides for smooth rolling silhouette).
		b.rubber.addCylinderX(x0, x1, wheelR, cz, wheelR, wheelR, 18)
		// Slightly beveled outer tread crown.
		b.rubber.addCylinderX(x0-0.012, x1+0.012, wheelR, cz, wheelR*0.92, wheelR*0.92, 18)
	}

	if dual {
		// Outer + inner dual rear tires.
		addSingleTire(cx)
		addSingleTire(cx - side*(tireW+0.04))
	} else {
		addSingleTire(cx)
	}

	// Steel wheel rim and chrome center hub cap on the outward-facing side.
	outX := cx + side*(tireW*0.5+0.01)
	rimR := wheelR * 0.58
	b.trimBlack.addCylinderX(outX-side*0.03, outX+side*0.01, wheelR, cz, rimR, rimR, 14)
	b.chrome.addCylinderX(outX, outX+side*0.025, wheelR, cz, rimR*0.82, rimR*0.76, 14)
	b.chrome.addCylinderX(outX+side*0.02, outX+side*0.06, wheelR, cz, rimR*0.30, rimR*0.24, 10)

	// Circular lug-nut ring.
	const lugs = 8
	lugR := rimR * 0.56
	for i := 0; i < lugs; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(lugs))
		ly := wheelR + math.Cos(ang)*lugR
		lz := cz + math.Sin(ang)*lugR
		b.chrome.addCylinderX(outX+side*0.015, outX+side*0.045, ly, lz, 0.022, 0.020, 6)
	}
}

func mschbSplitInterval(a, b, cut0, cut1 float64) [][2]float64 {
	if cut1 <= a || cut0 >= b {
		return [][2]float64{{a, b}}
	}
	var out [][2]float64
	if cut0 > a {
		out = append(out, [2]float64{a, cut0})
	}
	if cut1 < b {
		out = append(out, [2]float64{cut1, b})
	}
	return out
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

type mschbSection struct {
	z        float64
	yBot     float64
	yTop     float64
	halfW    float64
	bevelTop float64
	bevelBot float64
}

func (s *mschbSubmesh) addLoftZ(sections []mschbSection, capBack, capFront bool) {
	if len(sections) < 2 {
		return
	}
	ringPts := func(sec mschbSection) [8]math3d.Vec3 {
		bt := sec.bevelTop
		bb := sec.bevelBot
		w := sec.halfW
		y0 := sec.yBot
		y1 := sec.yTop
		z := sec.z
		// 8-point counter-clockwise ring when viewed from +Z.
		return [8]math3d.Vec3{
			{X: float32(-w + bb), Y: float32(y0), Z: float32(z)},
			{X: float32(w - bb), Y: float32(y0), Z: float32(z)},
			{X: float32(w), Y: float32(y0 + bb), Z: float32(z)},
			{X: float32(w), Y: float32(y1 - bt), Z: float32(z)},
			{X: float32(w - bt), Y: float32(y1), Z: float32(z)},
			{X: float32(-w + bt), Y: float32(y1), Z: float32(z)},
			{X: float32(-w), Y: float32(y1 - bt), Z: float32(z)},
			{X: float32(-w), Y: float32(y0 + bb), Z: float32(z)},
		}
	}

	rings := make([][8]math3d.Vec3, len(sections))
	for i, sec := range sections {
		rings[i] = ringPts(sec)
	}

	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addQuad(r0[k], r0[kn], r1[kn], r1[k])
		}
	}

	if capBack {
		r := rings[0]
		c := math3d.Vec3{
			X: 0,
			Y: float32(0.5 * (sections[0].yBot + sections[0].yTop)),
			Z: float32(sections[0].z),
		}
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addTri(c, r[kn], r[k])
		}
	}
	if capFront {
		last := len(rings) - 1
		r := rings[last]
		c := math3d.Vec3{
			X: 0,
			Y: float32(0.5 * (sections[last].yBot + sections[last].yTop)),
			Z: float32(sections[last].z),
		}
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			s.addTri(c, r[k], r[kn])
		}
	}
}

func (s *mschbSubmesh) addTri(a, b, c math3d.Vec3) {
	s.addTriUV(a, b, c,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
}

func (s *mschbSubmesh) addTriUV(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	cr := mschbCross3(ab, ac)
	l := math.Sqrt(float64(cr.X*cr.X + cr.Y*cr.Y + cr.Z*cr.Z))
	if l < 1e-10 {
		return
	}
	inv := float32(1.0 / l)
	n := math3d.Vec3{X: cr.X * inv, Y: cr.Y * inv, Z: cr.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, ua, ub, uc)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mschbSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	w := mschbDist3(a, b)
	h := mschbDist3(a, d)
	if w < 1e-5 {
		w = 1
	}
	if h < 1e-5 {
		h = 1
	}
	u := float32(w * 0.5)
	v := float32(h * 0.5)
	s.addTriUV(a, b, c,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: u, Y: 0},
		math3d.Vec2{X: u, Y: v},
	)
	s.addTriUV(a, c, d,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: u, Y: v},
		math3d.Vec2{X: 0, Y: v},
	)
}

func (s *mschbSubmesh) addThickQuad(a, b, c, d math3d.Vec3, thickness float64) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ad := math3d.Vec3{X: d.X - a.X, Y: d.Y - a.Y, Z: d.Z - a.Z}
	n := mschbNorm3(mschbCross3(ab, ad))
	h := thickness * 0.5
	f0 := mschbAddScaled(a, n, h)
	f1 := mschbAddScaled(b, n, h)
	f2 := mschbAddScaled(c, n, h)
	f3 := mschbAddScaled(d, n, h)
	b0 := mschbAddScaled(a, n, -h)
	b1 := mschbAddScaled(b, n, -h)
	b2 := mschbAddScaled(c, n, -h)
	b3 := mschbAddScaled(d, n, -h)

	s.addQuad(f0, f1, f2, f3)
	s.addQuad(b1, b0, b3, b2)
	s.addQuad(b0, b1, f1, f0)
	s.addQuad(b1, b2, f2, f1)
	s.addQuad(b2, b3, f3, f2)
	s.addQuad(b3, b0, f0, f3)
}

func (s *mschbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (s *mschbSubmesh) addOrientedBox(center, ux, uy, uz math3d.Vec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + ux.X*float32(sx*hx) + uy.X*float32(sy*hy) + uz.X*float32(sz*hz),
			Y: center.Y + ux.Y*float32(sx*hx) + uy.Y*float32(sy*hy) + uz.Y*float32(sz*hz),
			Z: center.Z + ux.Z*float32(sx*hx) + uy.Z*float32(sy*hy) + uz.Z*float32(sz*hz),
		}
	}
	v000 := pt(-1, -1, -1)
	v100 := pt(1, -1, -1)
	v110 := pt(1, 1, -1)
	v010 := pt(-1, 1, -1)
	v001 := pt(-1, -1, 1)
	v101 := pt(1, -1, 1)
	v111 := pt(1, 1, 1)
	v011 := pt(-1, 1, 1)

	s.addQuad(v001, v101, v111, v011) // +Z
	s.addQuad(v100, v000, v010, v110) // -Z
	s.addQuad(v101, v100, v110, v111) // +X
	s.addQuad(v000, v001, v011, v010) // -X
	s.addQuad(v011, v111, v110, v010) // +Y
	s.addQuad(v000, v100, v101, v001) // -Y
}

func (s *mschbSubmesh) addCylinderX(x0, x1, cy, cz, r0, r1 float64, sides int) {
	s.addCylinder(
		math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)},
		r0, r1, sides,
	)
}

func (s *mschbSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, sides int) {
	s.addCylinder(
		math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)},
		r0, r1, sides,
	)
}

func (s *mschbSubmesh) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, sides int) {
	s.addCylinder(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)},
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)},
		r0, r1, sides,
	)
}

func (s *mschbSubmesh) addOctagonPrismZ(cx, cy, z0, z1, r float64) {
	// Regular 8-sided STOP sign prism oriented with flat horizontal/vertical edges.
	const sides = 8
	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := math.Pi/8.0 + float64(i)*(2.0*math.Pi/float64(sides))
		x := cx + r*math.Cos(ang)
		y := cy + r*math.Sin(ang)
		ring0[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z0)}
		ring1[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z1)}
	}
	c0 := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)}
	c1 := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		s.addTri(c0, ring0[in], ring0[i])
		s.addTri(c1, ring1[i], ring1[in])
	}
}

func (s *mschbSubmesh) addOctagonPrismX(x0, x1, cy, cz, r float64) {
	// Regular 8-sided STOP sign prism lying in the YZ plane (stowed against bus side).
	const sides = 8
	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := math.Pi/8.0 + float64(i)*(2.0*math.Pi/float64(sides))
		z := cz + r*math.Cos(ang)
		y := cy + r*math.Sin(ang)
		ring0[i] = math3d.Vec3{X: float32(x0), Y: float32(y), Z: float32(z)}
		ring1[i] = math3d.Vec3{X: float32(x1), Y: float32(y), Z: float32(z)}
	}
	c0 := math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}
	c1 := math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring1[i], ring1[in], ring0[in])
		s.addTri(c0, ring0[i], ring0[in])
		s.addTri(c1, ring1[in], ring1[i])
	}
}

func (s *mschbSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if segLen < 1e-7 {
		return
	}
	ax := math3d.Vec3{X: float32(dx / segLen), Y: float32(dy / segLen), Z: float32(dz / segLen)}
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(ax.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mschbNorm3(mschbCross3(ref, ax))
	v := mschbNorm3(mschbCross3(ax, u))

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(sides))
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = math3d.Vec3{
			X: p0.X + float32(r0)*(u.X*float32(ca)+v.X*float32(sa)),
			Y: p0.Y + float32(r0)*(u.Y*float32(ca)+v.Y*float32(sa)),
			Z: p0.Z + float32(r0)*(u.Z*float32(ca)+v.Z*float32(sa)),
		}
		ring1[i] = math3d.Vec3{
			X: p1.X + float32(r1)*(u.X*float32(ca)+v.X*float32(sa)),
			Y: p1.Y + float32(r1)*(u.Y*float32(ca)+v.Y*float32(sa)),
			Z: p1.Z + float32(r1)*(u.Z*float32(ca)+v.Z*float32(sa)),
		}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		if r0 > 1e-6 {
			s.addTri(p0, ring0[in], ring0[i])
		}
		if r1 > 1e-6 {
			s.addTri(p1, ring1[i], ring1[in])
		}
	}
}

func (s *mschbSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	pt := func(lat, lon int) math3d.Vec3 {
		theta := float64(lat) * math.Pi / float64(latSegs)
		phi := float64(lon) * 2.0 * math.Pi / float64(lonSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		return math3d.Vec3{
			X: float32(cx + r*st*math.Cos(phi)),
			Y: float32(cy + r*ct),
			Z: float32(cz + r*st*math.Sin(phi)),
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := pt(lat, lon)
			b := pt(lat+1, lon)
			c := pt(lat+1, lon+1)
			d := pt(lat, lon+1)
			if lat > 0 {
				s.addTri(a, b, d)
			}
			if lat < latSegs-1 {
				s.addTri(b, c, d)
			}
		}
	}
}

func mschbAddScaled(p, dir math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{
		X: p.X + dir.X*f,
		Y: p.Y + dir.Y*f,
		Z: p.Z + dir.Z*f,
	}
}

func mschbCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mschbNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mschbDist3(a, b math3d.Vec3) float64 {
	dx := float64(b.X - a.X)
	dy := float64(b.Y - a.Y)
	dz := float64(b.Z - a.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mschbRound3(v float64) float64 {
	return math.Round(v*1e3) / 1e3
}

func mschbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mschbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshschoolbus-*.tmp")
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
