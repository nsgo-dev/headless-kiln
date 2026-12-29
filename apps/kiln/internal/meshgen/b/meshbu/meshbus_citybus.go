package meshbu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

// mctbsCommand builds the transit, transit-doubledecker and intercity-coach styles of kiln gen mesh bus, the models kiln gen mesh citybus made before it was merged into bus.
var mctbsCommand = &clikit.Command{
	Name:   "meshbus",
	Define: mctbsDefine,
}

const (
	mctbsDefaultStyle = "transit"
	mctbsDefaultSeed  = int64(1)

	mctbsMinWidth  = 1.8
	mctbsMaxWidth  = 4.0
	mctbsMinDepth  = 6.0
	mctbsMaxDepth  = 20.0
	mctbsMinHeight = 2.2
	mctbsMaxHeight = 6.0
)

type mctbsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Doors  bool
	Lit    bool
	Seed   int64
}

type mctbsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Doors     bool       `json:"doors"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mctbsResult struct {
	clikit.Result
	mctbsReport
}

func mctbsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		doors   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mctbsDefaultStyle, "city bus `style`: transit, doubledecker, or coach")
	fs.Float64Var(&width, "width", 0, "overall bus `width` in meters (0 uses style default; else in [1.8, 4.0])")
	fs.Float64Var(&depth, "depth", 0, "overall bus `length` in meters (0 uses style default; else in [6.0, 20.0])")
	fs.Float64Var(&height, "height", 0, "overall bus `height` in meters (0 uses style default; else in [2.2, 6.0])")
	fs.BoolVar(&doors, "doors", false, "slide or fold curbside passenger doors open")
	fs.BoolVar(&lit, "lit", true, "illuminate headlights, rear brake lights, and amber LED route destination board")
	fs.Int64Var(&seed, "seed", mctbsDefaultSeed, "deterministic PRNG `seed` for route LED matrix, vents, and trim details")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bus needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mctbsValidStyle(style) {
			return clikit.Usagef("-style must be transit, doubledecker, or coach, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (width > 0 && (width < mctbsMinWidth || width > mctbsMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mctbsMinWidth, mctbsMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (depth > 0 && (depth < mctbsMinDepth || depth > mctbsMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mctbsMinDepth, mctbsMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < mctbsMinHeight || height > mctbsMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mctbsMinHeight, mctbsMaxHeight, height)
		}

		opts := mctbsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Doors:  doors,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mctbsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctbsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbus"},
			mctbsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, doors=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Doors, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mctbsValidStyle(s string) bool {
	switch s {
	case "transit", "doubledecker", "coach":
		return true
	default:
		return false
	}
}

type mctbsPalette struct {
	body      scenemodel.Material
	accent    scenemodel.Material
	glass     scenemodel.Material
	trim      scenemodel.Material
	rubber    scenemodel.Material
	metal     scenemodel.Material
	roofPod   scenemodel.Material
	ledAmber  scenemodel.Material
	headlight scenemodel.Material
	taillight scenemodel.Material
}

func mctbsBuildPalette(style string, lit bool) mctbsPalette {
	var bodyCol, accentCol math3d.Vec4
	var bodyRough, bodyMetal, accentRough, accentMetal float32

	switch style {
	case "doubledecker":
		// Iconic London crimson red body with heritage gold-cream pinstripe.
		bodyCol = math3d.Vec4{X: 0.76, Y: 0.08, Z: 0.09, W: 1}
		bodyRough, bodyMetal = 0.22, 0.24
		accentCol = math3d.Vec4{X: 0.85, Y: 0.72, Z: 0.34, W: 1}
		accentRough, accentMetal = 0.30, 0.38
	case "coach":
		// Retro intercity ivory-cream body with highway teal livery band.
		bodyCol = math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.82, W: 1}
		bodyRough, bodyMetal = 0.24, 0.16
		accentCol = math3d.Vec4{X: 0.08, Y: 0.46, Z: 0.50, W: 1}
		accentRough, accentMetal = 0.24, 0.28
	default: // transit
		// Modern municipal white-silver body with crisp transit blue livery.
		bodyCol = math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.95, W: 1}
		bodyRough, bodyMetal = 0.23, 0.20
		accentCol = math3d.Vec4{X: 0.08, Y: 0.35, Z: 0.76, W: 1}
		accentRough, accentMetal = 0.25, 0.26
	}

	ledBase := math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.12, W: 1}
	ledEmit := math3d.Vec3{X: 2.25, Y: 1.35, Z: 0.18}

	headBase := math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.88, W: 1}
	headEmit := math3d.Vec3{X: 2.40, Y: 2.30, Z: 1.95}

	tailBase := math3d.Vec4{X: 0.96, Y: 0.10, Z: 0.08, W: 1}
	tailEmit := math3d.Vec3{X: 2.15, Y: 0.16, Z: 0.12}

	if !lit {
		ledBase = math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.05, W: 1}
		ledEmit = math3d.Vec3{}
		headBase = math3d.Vec4{X: 0.52, Y: 0.54, Z: 0.56, W: 1}
		headEmit = math3d.Vec3{}
		tailBase = math3d.Vec4{X: 0.36, Y: 0.05, Z: 0.05, W: 1}
		tailEmit = math3d.Vec3{}
	}

	return mctbsPalette{
		body: scenemodel.Material{
			Name:      "citybus_body",
			BaseColor: bodyCol,
			Roughness: bodyRough,
			Metallic:  bodyMetal,
		},
		accent: scenemodel.Material{
			Name:      "citybus_accent",
			BaseColor: accentCol,
			Roughness: accentRough,
			Metallic:  accentMetal,
		},
		glass: scenemodel.Material{
			Name:      "citybus_glass",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.09, Z: 0.13, W: 1},
			Roughness: 0.07,
			Metallic:  0.28,
		},
		trim: scenemodel.Material{
			Name:      "citybus_trim",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.11, W: 1},
			Roughness: 0.72,
			Metallic:  0.12,
		},
		rubber: scenemodel.Material{
			Name:      "citybus_rubber",
			BaseColor: math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.08, W: 1},
			Roughness: 0.88,
			Metallic:  0.03,
		},
		metal: scenemodel.Material{
			Name:      "citybus_metal",
			BaseColor: math3d.Vec4{X: 0.75, Y: 0.79, Z: 0.83, W: 1},
			Roughness: 0.24,
			Metallic:  0.90,
		},
		roofPod: scenemodel.Material{
			Name:      "citybus_roof_pod",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1},
			Roughness: 0.56,
			Metallic:  0.08,
		},
		ledAmber: scenemodel.Material{
			Name:      "citybus_led_amber",
			BaseColor: ledBase,
			Emissive:  ledEmit,
			Roughness: 0.22,
			Metallic:  0.08,
		},
		headlight: scenemodel.Material{
			Name:      "citybus_headlight",
			BaseColor: headBase,
			Emissive:  headEmit,
			Roughness: 0.14,
			Metallic:  0.10,
		},
		taillight: scenemodel.Material{
			Name:      "citybus_taillight",
			BaseColor: tailBase,
			Emissive:  tailEmit,
			Roughness: 0.16,
			Metallic:  0.08,
		},
	}
}

type mctbsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mctbsBuilder struct {
	body      *mctbsSubmesh
	accent    *mctbsSubmesh
	glass     *mctbsSubmesh
	trim      *mctbsSubmesh
	rubber    *mctbsSubmesh
	metal     *mctbsSubmesh
	roofPod   *mctbsSubmesh
	ledAmber  *mctbsSubmesh
	headlight *mctbsSubmesh
	taillight *mctbsSubmesh
	rng       *rand.Rand
}

func mctbsNewBuilder(seed int64) *mctbsBuilder {
	return &mctbsBuilder{
		body:      &mctbsSubmesh{},
		accent:    &mctbsSubmesh{},
		glass:     &mctbsSubmesh{},
		trim:      &mctbsSubmesh{},
		rubber:    &mctbsSubmesh{},
		metal:     &mctbsSubmesh{},
		roofPod:   &mctbsSubmesh{},
		ledAmber:  &mctbsSubmesh{},
		headlight: &mctbsSubmesh{},
		taillight: &mctbsSubmesh{},
		rng:       rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func (b *mctbsBuilder) allSubmeshes() []*mctbsSubmesh {
	return []*mctbsSubmesh{
		b.body, b.accent, b.glass, b.trim, b.rubber,
		b.metal, b.roofPod, b.ledAmber, b.headlight, b.taillight,
	}
}

func mctbsBuild(opts mctbsOptions) (*scenemodel.Built, mctbsReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mctbsDefaultStyle
	}
	if !mctbsValidStyle(style) {
		return nil, mctbsReport{}, fmt.Errorf("gen mesh bus: unsupported style %q", opts.Style)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 || (opts.Width > 0 && (opts.Width < mctbsMinWidth || opts.Width > mctbsMaxWidth)) {
		return nil, mctbsReport{}, fmt.Errorf("gen mesh bus: width must be 0 or in [%.1f, %.1f], got %v", mctbsMinWidth, mctbsMaxWidth, opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 || (opts.Depth > 0 && (opts.Depth < mctbsMinDepth || opts.Depth > mctbsMaxDepth)) {
		return nil, mctbsReport{}, fmt.Errorf("gen mesh bus: depth must be 0 or in [%.1f, %.1f], got %v", mctbsMinDepth, mctbsMaxDepth, opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 || (opts.Height > 0 && (opts.Height < mctbsMinHeight || opts.Height > mctbsMaxHeight)) {
		return nil, mctbsReport{}, fmt.Errorf("gen mesh bus: height must be 0 or in [%.1f, %.1f], got %v", mctbsMinHeight, mctbsMaxHeight, opts.Height)
	}

	b := mctbsNewBuilder(opts.Seed)

	switch style {
	case "transit":
		mctbsBuildTransit(b, opts.Doors)
	case "doubledecker":
		mctbsBuildDoubleDecker(b, opts.Doors)
	case "coach":
		mctbsBuildCoach(b, opts.Doors)
	}

	b.fitAndGround(opts.Width, opts.Height, opts.Depth)

	pal := mctbsBuildPalette(style, opts.Lit)
	entries := []struct {
		sub *mctbsSubmesh
		mat scenemodel.Material
	}{
		{b.body, pal.body},
		{b.accent, pal.accent},
		{b.glass, pal.glass},
		{b.trim, pal.trim},
		{b.rubber, pal.rubber},
		{b.metal, pal.metal},
		{b.roofPod, pal.roofPod},
		{b.ledAmber, pal.ledAmber},
		{b.headlight, pal.headlight},
		{b.taillight, pal.taillight},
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
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("citybus")
	if err := root.AddChild(node); err != nil {
		return nil, mctbsReport{}, fmt.Errorf("gen mesh bus: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"citybus": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "citybus",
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

	bMin = mctbsCleanVec3(bMin)
	bMax = mctbsCleanVec3(bMax)

	rep := mctbsReport{
		Style:     style,
		Width:     mctbsRound4(bMax[0] - bMin[0]),
		Depth:     mctbsRound4(bMax[2] - bMin[2]),
		Height:    mctbsRound4(bMax[1] - bMin[1]),
		Doors:     opts.Doors,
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

func mctbsWriteGLB(outPath string, opts mctbsOptions) (mctbsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mctbsReport{}, errors.New("gen mesh bus: output path is required")
	}
	built, rep, err := mctbsBuild(opts)
	if err != nil {
		return mctbsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mctbsReport{}, fmt.Errorf("gen mesh bus: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mctbsReport{}, fmt.Errorf("gen mesh bus: mkdir: %w", err)
	}
	if err := mctbsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mctbsReport{}, fmt.Errorf("gen mesh bus: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Shared Vehicle Sub-Assemblies
// ---------------------------------------------------------------------------

// mctbsAddWheel builds a heavy commercial bus wheel assembly with rubber tire,
// brushed aluminum rim, deep hub dish, lug nuts, and mudflap.
func mctbsAddWheel(b *mctbsBuilder, cx, cz, radius, width float64, dual bool) {
	innerR := radius * 0.56
	sideSign := 1.0
	if cx < 0 {
		sideSign = -1.0
	}

	if dual {
		// Twin rear tires mounted side-by-side.
		outerX := cx
		innerX := cx - sideSign*(width*0.92)
		b.rubber.addHollowRingX(outerX, radius, cz, innerR, radius, width*0.86, 28, 0.045)
		b.rubber.addHollowRingX(innerX, radius, cz, innerR, radius, width*0.86, 28, 0.045)
		b.metal.addHollowRingX(outerX, radius, cz, innerR*0.62, innerR+0.015, width*0.68, 22, 0.015)
		b.metal.addHollowRingX(innerX, radius, cz, innerR*0.62, innerR+0.015, width*0.68, 22, 0.015)
	} else {
		b.rubber.addHollowRingX(cx, radius, cz, innerR, radius, width, 28, 0.05)
		b.metal.addHollowRingX(cx, radius, cz, innerR*0.60, innerR+0.015, width*0.78, 22, 0.015)
	}

	// Hub plate & central axle cap.
	hubX := cx + sideSign*(width*0.18)
	b.metal.addCylinder(
		math3d.Vec3{X: float32(cx - sideSign*width*0.35), Y: float32(radius), Z: float32(cz)},
		math3d.Vec3{X: float32(hubX + sideSign*0.06), Y: float32(radius), Z: float32(cz)},
		innerR*0.58, innerR*0.52, 18, true, true,
	)
	b.trim.addCylinder(
		math3d.Vec3{X: float32(hubX + sideSign*0.03), Y: float32(radius), Z: float32(cz)},
		math3d.Vec3{X: float32(hubX + sideSign*0.10), Y: float32(radius), Z: float32(cz)},
		innerR*0.26, innerR*0.22, 14, true, true,
	)

	// 8 radial wheel lug nuts on the outer face.
	lugR := innerR * 0.42
	lugX0 := hubX + sideSign*0.04
	lugX1 := hubX + sideSign*0.085
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ly := radius + lugR*math.Cos(ang)
		lz := cz + lugR*math.Sin(ang)
		b.metal.addCylinder(
			math3d.Vec3{X: float32(lugX0), Y: float32(ly), Z: float32(lz)},
			math3d.Vec3{X: float32(lugX1), Y: float32(ly), Z: float32(lz)},
			0.018, 0.016, 6, true, true,
		)
	}

	// Wheel-arch matte black fender trim lip.
	archX := cx + sideSign*(width*0.44)
	b.trim.addArcShroudX(archX, radius, cz, radius+0.045, radius+0.11, 0.14, -0.05, math.Pi+0.05, 16)

	// Rearward rubber mudflap behind tire.
	flapW := width * 0.96
	if dual {
		flapW = width * 1.65
	}
	flapX := cx
	if dual {
		flapX = cx - sideSign*(width*0.44)
	}
	b.rubber.addBox(flapX, radius*0.46, cz-radius-0.06, flapW, radius*0.62, 0.025)
}

// mctbsAddAxle places left & right wheels plus a connecting dark chassis axle beam.
func mctbsAddAxle(b *mctbsBuilder, halfW, cz, radius, tireW float64, dual bool) {
	wheelX := halfW - tireW*0.52
	mctbsAddWheel(b, -wheelX, cz, radius, tireW, dual)
	mctbsAddWheel(b, wheelX, cz, radius, tireW, dual)
	b.trim.addCylinder(
		math3d.Vec3{X: float32(-wheelX + 0.15), Y: float32(radius), Z: float32(cz)},
		math3d.Vec3{X: float32(wheelX - 0.15), Y: float32(radius), Z: float32(cz)},
		0.075, 0.075, 10, true, true,
	)
}

// mctbsAddLEDMatrix populates a rectangular LED destination board with seeded amber
// pixel-block glyphs so the route display reads cleanly from afar.
func mctbsAddLEDMatrix(b *mctbsBuilder, cx, cy, cz, width, height float64, facingX bool) {
	cols := 14
	rows := 4
	if width < 1.1 {
		cols = 8
	}
	cellW := (width * 0.88) / float64(cols)
	cellH := (height * 0.72) / float64(rows)

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			// Deterministic route-number + destination text pattern.
			litCell := false
			if c < 3 {
				// Route number block (dense).
				litCell = (r == 0 || r == rows-1 || c == 0 || c == 2 || b.rng.Float64() < 0.55)
			} else if c == 3 {
				// Spacer between route number and text.
				litCell = false
			} else {
				// Destination text glyph strokes.
				litCell = (r == 1 || r == 2) && b.rng.Float64() < 0.68 || (r == 0 || r == 3) && b.rng.Float64() < 0.42
			}
			if !litCell {
				continue
			}
			u := (float64(c)+0.5)/float64(cols) - 0.5
			v := (float64(r)+0.5)/float64(rows) - 0.5
			if facingX {
				b.ledAmber.addBox(cx, cy+v*height*0.74, cz-u*width*0.88, 0.018, cellH*0.76, cellW*0.74)
			} else {
				b.ledAmber.addBox(cx+u*width*0.88, cy+v*height*0.74, cz, cellW*0.74, cellH*0.76, 0.018)
			}
		}
	}
}

// mctbsAddSideMirrors attaches left and right commercial bus mirrors on brushed aluminum arms.
func mctbsAddSideMirrors(b *mctbsBuilder, halfW, mirrorY, mirrorZ, armOut, housingH float64) {
	for _, side := range []float64{-1, 1} {
		// Upper & lower tubular support arms.
		b.metal.addCylinder(
			math3d.Vec3{X: float32(side * (halfW - 0.02)), Y: float32(mirrorY + housingH*0.32), Z: float32(mirrorZ - 0.06)},
			math3d.Vec3{X: float32(side * (halfW + armOut)), Y: float32(mirrorY + housingH*0.28), Z: float32(mirrorZ + 0.14)},
			0.018, 0.016, 8, true, true,
		)
		b.metal.addCylinder(
			math3d.Vec3{X: float32(side * (halfW - 0.02)), Y: float32(mirrorY - housingH*0.32), Z: float32(mirrorZ - 0.06)},
			math3d.Vec3{X: float32(side * (halfW + armOut)), Y: float32(mirrorY - housingH*0.28), Z: float32(mirrorZ + 0.14)},
			0.018, 0.016, 8, true, true,
		)
		// Mirror housing & reflective glass face.
		mx := side * (halfW + armOut)
		mz := mirrorZ + 0.14
		b.trim.addBox(mx, mirrorY, mz, 0.11, housingH, 0.07)
		b.glass.addBox(mx, mirrorY, mz-0.038, 0.088, housingH*0.86, 0.012)
	}
}

// mctbsAddWipers adds twin windshield wiper arms & blades.
func mctbsAddWipers(b *mctbsBuilder, baseY, frontZ, spanW, slopeZ float64) {
	for _, xOff := range []float64{-spanW * 0.28, spanW * 0.18} {
		p0 := math3d.Vec3{X: float32(xOff), Y: float32(baseY), Z: float32(frontZ)}
		p1 := math3d.Vec3{X: float32(xOff + 0.24), Y: float32(baseY + 0.44), Z: float32(frontZ - slopeZ*0.38)}
		b.trim.addCylinder(p0, p1, 0.012, 0.010, 6, true, true)
		b.rubber.addOrientedBox(
			math3d.Vec3{X: float32(xOff + 0.28), Y: float32(baseY + 0.52), Z: float32(frontZ - slopeZ*0.44)},
			math3d.Vec3{X: 0.90, Y: -0.43, Z: 0},
			math3d.Vec3{X: 0.43, Y: 0.90, Z: 0},
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.022, 0.56, 0.018,
		)
	}
}

// mctbsAddCurbsideDoor builds a twin-leaf folding/sliding passenger doorway on the +X curbside.
// When open is true, the leaves fold/slide outward revealing the recessed entry bay, steps, and handrails.
func mctbsAddCurbsideDoor(b *mctbsBuilder, halfW, cz, doorW, floorY, topY float64, open bool) {
	doorH := topY - floorY
	midY := floorY + doorH*0.5

	// Matte black doorway perimeter surround frame.
	b.trim.addBox(halfW+0.005, topY+0.025, cz, 0.06, 0.05, doorW+0.08)
	b.trim.addBox(halfW+0.005, midY, cz-doorW*0.5-0.025, 0.06, doorH, 0.05)
	b.trim.addBox(halfW+0.005, midY, cz+doorW*0.5+0.025, 0.06, doorH, 0.05)

	if open {
		// Recessed dark interior vestibule box & entry steps.
		b.trim.addBox(halfW-0.38, midY, cz, 0.06, doorH, doorW-0.02)
		b.trim.addBox(halfW-0.19, floorY+0.04, cz, 0.40, 0.08, doorW-0.02)
		b.trim.addBox(halfW-0.24, floorY+0.20, cz, 0.26, 0.06, doorW-0.04)
		// Illuminated step threshold strip.
		b.headlight.addBox(halfW-0.02, floorY+0.085, cz, 0.03, 0.02, doorW*0.86)
		// Vertical metal grab handrails flanking the entry steps.
		for _, dz := range []float64{-doorW*0.5 + 0.07, doorW*0.5 - 0.07} {
			b.metal.addCylinder(
				math3d.Vec3{X: float32(halfW - 0.08), Y: float32(floorY + 0.10), Z: float32(cz + dz)},
				math3d.Vec3{X: float32(halfW - 0.08), Y: float32(topY - 0.14), Z: float32(cz + dz)},
				0.020, 0.020, 8, true, true,
			)
		}
		// Twin door leaves slid/folded outward outside the doorway flanks.
		leafW := doorW * 0.46
		for _, side := range []float64{-1, 1} {
			lx := halfW + 0.14
			lz := cz + side*(doorW*0.5+leafW*0.42)
			b.trim.addBox(lx, midY, lz, 0.055, doorH*0.96, leafW)
			b.glass.addBox(lx+0.01, floorY+doorH*0.58, lz, 0.045, doorH*0.64, leafW*0.76)
			b.accent.addBox(lx+0.012, floorY+doorH*0.16, lz, 0.045, doorH*0.20, leafW*0.82)
		}
	} else {
		// Flush twin glazed door leaves with central rubber seal.
		leafW := doorW * 0.485
		for _, side := range []float64{-1, 1} {
			lz := cz + side*(leafW*0.5+0.01)
			b.trim.addBox(halfW+0.012, midY, lz, 0.045, doorH*0.98, leafW)
			b.glass.addBox(halfW+0.026, floorY+doorH*0.58, lz, 0.026, doorH*0.66, leafW*0.78)
			b.accent.addBox(halfW+0.022, floorY+doorH*0.15, lz, 0.026, doorH*0.18, leafW*0.84)
		}
		b.rubber.addBox(halfW+0.026, midY, cz, 0.03, doorH*0.98, 0.026)
	}
}

// mctbsAddRooftopHVAC adds a white composite rooftop HVAC condenser pod with louvered fans.
func mctbsAddRooftopHVAC(b *mctbsBuilder, cx, roofY, cz, width, height, length float64) {
	// Tapered main composite shroud using a 4-ring loft.
	hw := width * 0.5
	hl := length * 0.5
	rings := [][]math3d.Vec3{
		mctbsRectBevelRing(cz-hl, roofY, roofY+height*0.65, hw*0.86, 0.10),
		mctbsRectBevelRing(cz-hl*0.78, roofY, roofY+height, hw, 0.14),
		mctbsRectBevelRing(cz+hl*0.78, roofY, roofY+height, hw, 0.14),
		mctbsRectBevelRing(cz+hl, roofY, roofY+height*0.65, hw*0.86, 0.10),
	}
	b.roofPod.addLoft(rings, true, true)

	// Dark intake louver grilles along both sides.
	slatCount := int(math.Max(4, math.Round(length*2.2)))
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(hw+0.005), roofY+height*0.52, cz, 0.02, height*0.42, length*0.66)
		for i := 0; i < slatCount; i++ {
			t := (float64(i)+0.5)/float64(slatCount) - 0.5
			b.metal.addBox(side*(hw+0.014), roofY+height*0.52, cz+t*length*0.62, 0.012, height*0.36, 0.03)
		}
	}

	// Twin recessed top condenser fan rings.
	fanCount := 2
	if length > 3.2 {
		fanCount = 3
	}
	for i := 0; i < fanCount; i++ {
		t := (float64(i)+0.5)/float64(fanCount) - 0.5
		fz := cz + t*length*0.58
		b.trim.addDiscY(cx, roofY+height+0.015, fz, 0.0, math.Min(hw*0.56, 0.36), 0.03, 18)
		b.metal.addDiscY(cx, roofY+height+0.025, fz, math.Min(hw*0.44, 0.28), math.Min(hw*0.54, 0.35), 0.025, 18)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Transit (Modern Low-Floor Municipal Electric City Bus)
// ---------------------------------------------------------------------------

func mctbsBuildTransit(b *mctbsBuilder, doorsOpen bool) {
	const (
		halfW  = 1.275 // 2.55m wide
		halfL  = 5.90  // 11.80m long
		floorY = 0.36
		beltY  = 1.26
		winTop = 2.48
		roofY  = 2.86
		tireR  = 0.48
		tireW  = 0.29
		frontZ = 3.35
		rearZ  = -2.95
	)

	// --- Wheels & axles ---
	mctbsAddAxle(b, halfW, frontZ, tireR, tireW, false)
	mctbsAddAxle(b, halfW, rearZ, tireR, tireW, true)

	// --- Dark underbody chassis floor pan ---
	b.trim.addBox(0, floorY-0.04, -0.05, halfW*1.82, 0.14, halfL*1.90)

	// --- Main sculpted body shell (lofted longitudinal profile) ---
	bodyRings := [][]math3d.Vec3{
		mctbsRectBevelRing(-halfL, floorY+0.06, roofY-0.06, halfW*0.97, 0.14),
		mctbsRectBevelRing(-halfL+0.22, floorY, roofY, halfW, 0.16),
		mctbsRectBevelRing(halfL-0.55, floorY, roofY, halfW, 0.16),
		// Sleek sloped aerodynamic transit nose.
		mctbsSlopedNoseRing(halfL-0.08, floorY+0.05, beltY+0.10, roofY-0.08, halfW*0.98, 0.24),
		mctbsSlopedNoseRing(halfL+0.06, floorY+0.12, beltY+0.04, roofY-0.20, halfW*0.92, 0.36),
	}
	b.body.addLoft(bodyRings, true, true)

	// --- Lower blue transit livery band & diagonal accent swoosh ---
	b.accent.addBox(0, floorY+0.34, -0.15, halfW*2+0.025, 0.42, halfL*1.86)
	b.accent.addBox(0, beltY-0.04, -0.15, halfW*2+0.03, 0.11, halfL*1.88)
	// Roofline accent trim stripe.
	b.accent.addBox(0, roofY-0.14, -0.10, halfW*2+0.025, 0.12, halfL*1.84)

	// --- Side rub rails (matte black protective bumpers along flanks) ---
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW+0.02), floorY+0.14, -0.10, 0.04, 0.07, halfL*1.82)
	}

	// --- Panoramic side window bands (continuous dark glass + black mullions) ---
	winH := winTop - beltY
	winMidY := beltY + winH*0.5

	// Driver side (-X): full continuous window band.
	b.glass.addBox(-halfW-0.008, winMidY, -0.05, 0.04, winH, halfL*1.80)
	// Curbside (+X): segmented around front & middle doors.
	b.glass.addBox(halfW+0.008, winMidY, -3.55, 0.04, winH, 4.10) // behind mid door
	b.glass.addBox(halfW+0.008, winMidY, 1.95, 0.04, winH, 4.20)  // between front & mid doors
	// Top and bottom black window frame moldings.
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW+0.018), beltY, -0.05, 0.035, 0.05, halfL*1.82)
		b.trim.addBox(side*(halfW+0.018), winTop, -0.05, 0.035, 0.06, halfL*1.82)
		// Upper transom horizontal vent divider bar.
		b.trim.addBox(side*(halfW+0.022), winTop-0.28, -0.05, 0.025, 0.03, halfL*1.76)
	}

	// Vertical matte-black window mullions along both sides.
	mullionZs := []float64{-5.15, -3.90, -2.60, -1.30, 0.00, 1.30, 2.60, 3.85, 4.95}
	for _, mz := range mullionZs {
		b.trim.addBox(-halfW-0.022, winMidY, mz, 0.03, winH+0.04, 0.075)
		// Skip curbside mullions that fall inside the two doorways.
		if (mz < -1.45 || mz > -0.15) && (mz < 4.10 || mz > 5.35) {
			b.trim.addBox(halfW+0.022, winMidY, mz, 0.03, winH+0.04, 0.075)
		}
	}

	// --- Twin curbside passenger doors (+X) ---
	// Front boarding door ahead of front axle & center exit door.
	mctbsAddCurbsideDoor(b, halfW, 4.72, 1.16, floorY+0.02, winTop-0.04, doorsOpen)
	mctbsAddCurbsideDoor(b, halfW, -0.80, 1.24, floorY+0.02, winTop-0.04, doorsOpen)

	// --- Curbside LED route destination strip ---
	b.trim.addBox(halfW+0.022, winTop-0.14, 3.15, 0.03, 0.24, 1.15)
	mctbsAddLEDMatrix(b, halfW+0.038, winTop-0.14, 3.15, 1.04, 0.20, true)

	// --- Sloped wrap-around front windshield & amber destination header ---
	b.glass.addOrientedBox(
		math3d.Vec3{X: 0, Y: 1.78, Z: halfL - 0.14},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.96, Z: -0.28},
		math3d.Vec3{X: 0, Y: 0.28, Z: 0.96},
		halfW*1.82, 1.18, 0.05,
	)
	// Destination LED header box above windshield.
	b.trim.addBox(0, 2.52, halfL-0.29, halfW*1.68, 0.34, 0.12)
	mctbsAddLEDMatrix(b, 0, 2.52, halfL-0.22, halfW*1.52, 0.26, false)
	// Windshield wipers & side mirrors.
	mctbsAddWipers(b, 1.22, halfL-0.01, halfW*1.6, 0.28)
	mctbsAddSideMirrors(b, halfW, 2.08, halfL-0.42, 0.26, 0.42)

	// --- Front bumper, headlights & municipal bicycle rack ---
	b.trim.addBox(0, floorY+0.20, halfL+0.06, halfW*1.96, 0.34, 0.24)
	for _, side := range []float64{-1, 1} {
		// Modern quad LED headlight housing.
		b.trim.addBox(side*(halfW-0.30), floorY+0.52, halfL+0.01, 0.44, 0.22, 0.10)
		b.headlight.addBox(side*(halfW-0.30), floorY+0.52, halfL+0.055, 0.36, 0.13, 0.04)
		b.ledAmber.addBox(side*(halfW-0.12), floorY+0.42, halfL+0.055, 0.09, 0.05, 0.04)
	}
	// Fold-down aluminum 2-bike front rack.
	b.metal.addBox(0, floorY+0.28, halfL+0.26, 1.54, 0.045, 0.05)
	b.metal.addBox(0, floorY+0.14, halfL+0.24, 1.54, 0.04, 0.04)
	for _, bx := range []float64{-0.62, -0.18, 0.18, 0.62} {
		b.metal.addBox(bx, floorY+0.21, halfL+0.22, 0.045, 0.20, 0.14)
	}

	// --- Rooftop electric battery pack fairing, HVAC pod & escape hatches ---
	// Forward battery pack aerodynamic fairing.
	batRings := [][]math3d.Vec3{
		mctbsRectBevelRing(0.95, roofY-0.02, roofY+0.34, halfW*0.86, 0.14),
		mctbsRectBevelRing(1.50, roofY-0.02, roofY+0.38, halfW*0.88, 0.14),
		mctbsRectBevelRing(4.20, roofY-0.02, roofY+0.36, halfW*0.86, 0.14),
		mctbsRectBevelRing(4.95, roofY-0.02, roofY+0.12, halfW*0.78, 0.12),
	}
	b.roofPod.addLoft(batRings, true, true)
	b.accent.addBox(0, roofY+0.20, 2.85, halfW*1.78, 0.09, 2.80)
	// Rear HVAC condenser unit.
	mctbsAddRooftopHVAC(b, 0, roofY-0.02, -2.55, halfW*1.58, 0.36, 3.20)
	// Emergency roof escape hatches.
	b.roofPod.addBox(0, roofY+0.05, 0.15, 0.72, 0.09, 0.72)
	b.roofPod.addBox(0, roofY+0.05, -4.75, 0.72, 0.09, 0.72)

	// --- Side amber clearance marker lights ---
	for _, side := range []float64{-1, 1} {
		for _, mz := range []float64{-5.20, -1.60, 2.10, 5.10} {
			b.ledAmber.addBox(side*(halfW+0.02), roofY-0.08, mz, 0.025, 0.045, 0.11)
		}
	}

	// --- Rear fascia: engine/battery louvers, brake lights, bumper ---
	b.trim.addBox(0, floorY+0.20, -halfL-0.04, halfW*1.96, 0.32, 0.20)
	// Rear ventilation grille slats.
	b.trim.addBox(0, 1.38, -halfL-0.01, halfW*1.42, 0.74, 0.04)
	for i := 0; i < 6; i++ {
		sy := 1.08 + float64(i)*0.11
		b.metal.addBox(0, sy, -halfL-0.032, halfW*1.32, 0.025, 0.02)
	}
	// Rear route number LED box.
	b.trim.addBox(0, roofY-0.36, -halfL-0.015, 0.84, 0.28, 0.06)
	mctbsAddLEDMatrix(b, 0, roofY-0.36, -halfL-0.048, 0.74, 0.22, false)
	// High-mounted red center brake light + twin vertical taillight stacks.
	b.taillight.addBox(0, roofY-0.12, -halfL-0.03, 0.92, 0.07, 0.04)
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW-0.16), 1.18, -halfL-0.015, 0.20, 0.68, 0.06)
		b.taillight.addBox(side*(halfW-0.16), 1.28, -halfL-0.048, 0.14, 0.34, 0.03)
		b.ledAmber.addBox(side*(halfW-0.16), 1.00, -halfL-0.048, 0.14, 0.14, 0.03)
		// Upper corner red clearance lights.
		b.taillight.addBox(side*(halfW-0.14), roofY-0.12, -halfL-0.035, 0.12, 0.07, 0.035)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Double-Decker (Iconic Red London Double-Decker City Bus)
// ---------------------------------------------------------------------------

func mctbsBuildDoubleDecker(b *mctbsBuilder, doorsOpen bool) {
	const (
		halfW   = 1.275 // 2.55m wide
		halfL   = 5.30  // 10.60m long
		floorY  = 0.38
		lowBelt = 1.22
		lowTop  = 2.18
		upBelt  = 2.66
		upTop   = 3.74
		roofY   = 4.18
		tireR   = 0.50
		tireW   = 0.30
		frontZ  = 2.95
		rearZ   = -2.65
	)

	// --- Wheels & axles ---
	mctbsAddAxle(b, halfW, frontZ, tireR, tireW, false)
	mctbsAddAxle(b, halfW, rearZ, tireR, tireW, true)

	// --- Dark underbody chassis ---
	b.trim.addBox(0, floorY-0.04, 0, halfW*1.82, 0.16, halfL*1.90)

	// --- Tall iconic crimson double-decker body with rounded curved roof crown ---
	bodyRings := [][]math3d.Vec3{
		mctbsCrownBusRing(-halfL, floorY+0.06, roofY-0.14, halfW*0.97, 0.24),
		mctbsCrownBusRing(-halfL+0.28, floorY, roofY, halfW, 0.28),
		mctbsCrownBusRing(halfL-0.55, floorY, roofY, halfW, 0.28),
		mctbsCrownBusRing(halfL-0.10, floorY+0.04, roofY-0.12, halfW*0.98, 0.24),
		mctbsCrownBusRing(halfL+0.06, floorY+0.12, roofY-0.28, halfW*0.92, 0.20),
	}
	b.body.addLoft(bodyRings, true, true)

	// --- Heritage gold-cream waist pinstripe & lower skirt accent ---
	b.accent.addBox(0, lowTop+0.24, -0.05, halfW*2+0.03, 0.10, halfL*1.88)
	b.accent.addBox(0, floorY+0.14, -0.05, halfW*2+0.025, 0.14, halfL*1.86)

	// --- Lower deck side windows ---
	lowH := lowTop - lowBelt
	lowMidY := lowBelt + lowH*0.5
	b.glass.addBox(-halfW-0.008, lowMidY, -0.10, 0.04, lowH, halfL*1.76)
	b.glass.addBox(halfW+0.008, lowMidY, -3.15, 0.04, lowH, 3.30)
	b.glass.addBox(halfW+0.008, lowMidY, 1.55, 0.04, lowH, 3.60)

	// --- Upper deck wrap-around panoramic side windows ---
	upH := upTop - upBelt
	upMidY := upBelt + upH*0.5
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(side*(halfW+0.008), upMidY, -0.05, 0.04, upH, halfL*1.82)
		// Window frames for both decks.
		b.trim.addBox(side*(halfW+0.018), lowBelt, -0.05, 0.035, 0.05, halfL*1.80)
		b.trim.addBox(side*(halfW+0.018), lowTop, -0.05, 0.035, 0.05, halfL*1.80)
		b.trim.addBox(side*(halfW+0.018), upBelt, -0.05, 0.035, 0.05, halfL*1.84)
		b.trim.addBox(side*(halfW+0.018), upTop, -0.05, 0.035, 0.05, halfL*1.84)
		// Upper-deck sliding hopper transom bar.
		b.trim.addBox(side*(halfW+0.022), upTop-0.22, -0.05, 0.025, 0.028, halfL*1.78)
	}

	// Vertical window mullions for lower & upper decks.
	mullionZs := []float64{-4.55, -3.40, -2.25, -1.10, 0.05, 1.20, 2.35, 3.50, 4.55}
	for _, mz := range mullionZs {
		b.trim.addBox(-halfW-0.022, lowMidY, mz, 0.03, lowH+0.04, 0.075)
		b.trim.addBox(-halfW-0.022, upMidY, mz, 0.03, upH+0.04, 0.075)
		b.trim.addBox(halfW+0.022, upMidY, mz, 0.03, upH+0.04, 0.075)
		// Skip curbside lower mullions that fall inside the two boarding doors.
		if (mz < -1.55 || mz > -0.25) && (mz < 3.45 || mz > 4.70) {
			b.trim.addBox(halfW+0.022, lowMidY, mz, 0.03, lowH+0.04, 0.075)
		}
	}

	// --- Twin curbside boarding doors (+X) ---
	mctbsAddCurbsideDoor(b, halfW, 4.10, 1.14, floorY+0.02, lowTop+0.02, doorsOpen)
	mctbsAddCurbsideDoor(b, halfW, -0.90, 1.18, floorY+0.02, lowTop+0.02, doorsOpen)

	// --- Front twin-tier windshields & destination blind box ---
	// Upper deck panoramic brow windshield.
	b.glass.addOrientedBox(
		math3d.Vec3{X: 0, Y: float32(upMidY), Z: float32(halfL - 0.10)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.97, Z: -0.22},
		math3d.Vec3{X: 0, Y: 0.22, Z: 0.97},
		halfW*1.84, upH*0.96, 0.05,
	)
	// Lower cab windshield.
	b.glass.addOrientedBox(
		math3d.Vec3{X: 0, Y: float32(lowMidY + 0.06), Z: float32(halfL - 0.02)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.98, Z: -0.16},
		math3d.Vec3{X: 0, Y: 0.16, Z: 0.98},
		halfW*1.82, lowH*0.96, 0.05,
	)
	// Prominent front destination blind box between decks.
	b.trim.addBox(0, lowTop+0.24, halfL+0.01, halfW*1.76, 0.42, 0.12)
	mctbsAddLEDMatrix(b, 0, lowTop+0.24, halfL+0.072, halfW*1.58, 0.30, false)
	// Curbside route blind box between decks.
	b.trim.addBox(halfW+0.02, lowTop+0.24, 2.30, 0.03, 0.30, 1.10)
	mctbsAddLEDMatrix(b, halfW+0.038, lowTop+0.24, 2.30, 0.98, 0.22, true)

	// Wipers & extended side mirrors.
	mctbsAddWipers(b, lowBelt+0.02, halfL+0.05, halfW*1.58, 0.16)
	mctbsAddSideMirrors(b, halfW, 2.02, halfL-0.36, 0.28, 0.44)

	// --- Classic front bumper, radiator grille & round/modern headlights ---
	b.trim.addBox(0, floorY+0.18, halfL+0.08, halfW*1.94, 0.30, 0.22)
	b.trim.addBox(0, floorY+0.54, halfL+0.04, 1.05, 0.34, 0.06)
	for i := 0; i < 4; i++ {
		gy := floorY + 0.43 + float64(i)*0.075
		b.metal.addBox(0, gy, halfL+0.072, 0.96, 0.022, 0.02)
	}
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW-0.32), floorY+0.54, halfL+0.03, 0.38, 0.24, 0.08)
		b.headlight.addCylinder(
			math3d.Vec3{X: float32(side * (halfW - 0.34)), Y: float32(floorY + 0.54), Z: float32(halfL + 0.05)},
			math3d.Vec3{X: float32(side * (halfW - 0.34)), Y: float32(floorY + 0.54), Z: float32(halfL + 0.09)},
			0.095, 0.095, 16, true, true,
		)
		b.ledAmber.addBox(side*(halfW-0.18), floorY+0.54, halfL+0.075, 0.08, 0.14, 0.03)
	}

	// --- Curved roof crown pods & vents ---
	mctbsAddRooftopHVAC(b, 0, roofY-0.06, -0.40, halfW*1.32, 0.24, 2.80)
	b.roofPod.addBox(0, roofY-0.01, 2.65, 0.78, 0.08, 0.78)
	b.roofPod.addBox(0, roofY-0.01, -3.20, 0.78, 0.08, 0.78)

	// --- Rear fascia: upper deck rear window, route box, engine grille & taillights ---
	b.glass.addBox(0, upMidY, -halfL-0.01, halfW*1.66, upH*0.88, 0.04)
	b.trim.addBox(0, lowTop+0.24, -halfL-0.015, 0.92, 0.32, 0.06)
	mctbsAddLEDMatrix(b, 0, lowTop+0.24, -halfL-0.048, 0.80, 0.24, false)
	b.trim.addBox(0, 1.30, -halfL-0.01, halfW*1.46, 0.76, 0.05)
	for i := 0; i < 6; i++ {
		sy := 0.98 + float64(i)*0.12
		b.metal.addBox(0, sy, -halfL-0.038, halfW*1.36, 0.025, 0.02)
	}
	b.trim.addBox(0, floorY+0.18, -halfL-0.05, halfW*1.94, 0.30, 0.20)
	b.taillight.addBox(0, roofY-0.28, -halfL-0.03, 0.86, 0.07, 0.04)
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW-0.16), 1.18, -halfL-0.015, 0.20, 0.72, 0.06)
		b.taillight.addBox(side*(halfW-0.16), 1.30, -halfL-0.048, 0.14, 0.36, 0.03)
		b.ledAmber.addBox(side*(halfW-0.16), 0.98, -halfL-0.048, 0.14, 0.15, 0.03)
		b.taillight.addBox(side*(halfW-0.16), roofY-0.26, -halfL-0.035, 0.12, 0.08, 0.035)
		// Side clearance markers.
		for _, mz := range []float64{-4.60, 0.0, 4.60} {
			b.ledAmber.addBox(side*(halfW+0.02), lowTop+0.24, mz, 0.025, 0.045, 0.12)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Coach (Retro Intercity / Tour Highway Motorcoach)
// ---------------------------------------------------------------------------

func mctbsBuildCoach(b *mctbsBuilder, doorsOpen bool) {
	const (
		halfW  = 1.29 // 2.58m wide
		halfL  = 6.60 // 13.20m long
		floorY = 0.42
		bayTop = 1.48 // top of lower luggage bay compartments
		beltY  = 1.72 // raised passenger deck window sill
		winTop = 3.04
		roofY  = 3.44
		tireR  = 0.52
		tireW  = 0.30
		frontZ = 4.10
		driveZ = -2.65
		tagZ   = -3.95
	)

	// --- Tri-axle highway coach undercarriage ---
	mctbsAddAxle(b, halfW, frontZ, tireR, tireW, false)
	mctbsAddAxle(b, halfW, driveZ, tireR, tireW, true)
	mctbsAddAxle(b, halfW, tagZ, tireR, tireW, false)

	// --- Dark chassis frame ---
	b.trim.addBox(0, floorY-0.04, 0, halfW*1.82, 0.16, halfL*1.90)

	// --- Sculpted aerodynamic highway coach body ---
	bodyRings := [][]math3d.Vec3{
		mctbsRectBevelRing(-halfL, floorY+0.08, roofY-0.10, halfW*0.97, 0.16),
		mctbsRectBevelRing(-halfL+0.30, floorY, roofY, halfW, 0.18),
		mctbsRectBevelRing(halfL-0.75, floorY, roofY, halfW, 0.18),
		mctbsSlopedNoseRing(halfL-0.18, floorY+0.06, beltY-0.10, roofY-0.12, halfW*0.98, 0.30),
		mctbsSlopedNoseRing(halfL+0.08, floorY+0.14, beltY-0.22, roofY-0.28, halfW*0.91, 0.48),
	}
	b.body.addLoft(bodyRings, true, true)

	// --- Retro highway teal livery band & lower luggage bay doors ---
	b.accent.addBox(0, bayTop+0.06, -0.10, halfW*2+0.025, 0.38, halfL*1.86)
	b.accent.addBox(0, roofY-0.14, -0.15, halfW*2+0.025, 0.14, halfL*1.82)

	// Underfloor luggage bay doors between front & drive axles (both sides).
	bayZs := []float64{-1.05, 0.65, 2.35}
	for _, side := range []float64{-1, 1} {
		for _, bz := range bayZs {
			// Recessed luggage compartment seam & chrome latch handle.
			b.trim.addBox(side*(halfW+0.012), floorY+0.50, bz, 0.022, 0.88, 1.56)
			b.body.addBox(side*(halfW+0.018), floorY+0.50, bz, 0.022, 0.82, 1.50)
			b.metal.addBox(side*(halfW+0.032), floorY+0.24, bz, 0.024, 0.05, 0.22)
		}
		// Lower chrome rub strip.
		b.metal.addBox(side*(halfW+0.024), floorY+0.10, -0.05, 0.03, 0.055, halfL*1.84)
	}

	// --- Elevated panoramic tinted passenger deck windows ---
	winH := winTop - beltY
	winMidY := beltY + winH*0.5
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(side*(halfW+0.008), winMidY, -0.15, 0.04, winH, halfL*1.78)
		b.trim.addBox(side*(halfW+0.018), beltY, -0.15, 0.035, 0.055, halfL*1.80)
		b.trim.addBox(side*(halfW+0.018), winTop, -0.15, 0.035, 0.06, halfL*1.80)
	}

	// Forward-swept aerodynamic window mullions.
	mullionZs := []float64{-5.70, -4.35, -3.00, -1.65, -0.30, 1.05, 2.40, 3.75, 5.00}
	for _, side := range []float64{-1, 1} {
		for _, mz := range mullionZs {
			b.trim.addOrientedBox(
				math3d.Vec3{X: float32(side * (halfW + 0.022)), Y: float32(winMidY), Z: float32(mz)},
				math3d.Vec3{X: 1, Y: 0, Z: 0},
				math3d.Vec3{X: 0, Y: 0.99, Z: 0.14},
				math3d.Vec3{X: 0, Y: -0.14, Z: 0.99},
				0.032, winH+0.06, 0.085,
			)
		}
	}

	// --- Single front curbside pneumatic plug door (+X, ahead of front axle) ---
	mctbsAddCurbsideDoor(b, halfW, 5.38, 1.04, floorY+0.02, winTop-0.36, doorsOpen)

	// --- Swept two-tier panoramic front windshield & amber destination header ---
	// Main lower windshield.
	b.glass.addOrientedBox(
		math3d.Vec3{X: 0, Y: 1.98, Z: halfL - 0.14},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.94, Z: -0.34},
		math3d.Vec3{X: 0, Y: 0.34, Z: 0.94},
		halfW*1.84, 1.24, 0.05,
	)
	// Upper panoramic brow glass above destination sign.
	b.glass.addOrientedBox(
		math3d.Vec3{X: 0, Y: 2.96, Z: halfL - 0.46},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.90, Z: -0.44},
		math3d.Vec3{X: 0, Y: 0.44, Z: 0.90},
		halfW*1.76, 0.46, 0.05,
	)
	// Amber LED destination header bar.
	b.trim.addBox(0, 2.66, halfL-0.34, halfW*1.64, 0.28, 0.10)
	mctbsAddLEDMatrix(b, 0, 2.66, halfL-0.28, halfW*1.48, 0.21, false)
	// Curbside tour route sign.
	b.trim.addBox(halfW+0.022, winTop-0.18, 4.10, 0.03, 0.24, 0.96)
	mctbsAddLEDMatrix(b, halfW+0.038, winTop-0.18, 4.10, 0.86, 0.19, true)

	// Long-arm coach mirrors & wipers.
	mctbsAddWipers(b, 1.38, halfL+0.02, halfW*1.60, 0.34)
	mctbsAddSideMirrors(b, halfW, 2.24, halfL-0.32, 0.34, 0.48)

	// --- Sculpted front bumper, chrome emblem bar & fog/headlights ---
	b.trim.addBox(0, floorY+0.20, halfL+0.10, halfW*1.94, 0.32, 0.24)
	b.metal.addBox(0, floorY+0.78, halfL+0.06, halfW*1.48, 0.09, 0.05)
	b.trim.addBox(0, floorY+0.52, halfL+0.06, 1.10, 0.24, 0.05)
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW-0.32), floorY+0.58, halfL+0.04, 0.46, 0.22, 0.09)
		b.headlight.addBox(side*(halfW-0.32), floorY+0.58, halfL+0.085, 0.38, 0.14, 0.04)
		// Lower bumper fog light.
		b.headlight.addBox(side*(halfW-0.36), floorY+0.22, halfL+0.21, 0.18, 0.09, 0.03)
		b.ledAmber.addBox(side*(halfW-0.12), floorY+0.50, halfL+0.085, 0.09, 0.06, 0.03)
	}

	// --- Streamlined rooftop AC condenser pod & luggage/escape hatches ---
	mctbsAddRooftopHVAC(b, 0, roofY-0.02, -0.60, halfW*1.52, 0.32, 4.60)
	b.roofPod.addBox(0, roofY+0.05, 3.25, 0.80, 0.09, 0.80)
	b.roofPod.addBox(0, roofY+0.05, -4.45, 0.80, 0.09, 0.80)

	// --- Rear engine louvers, roof spoiler brake light, dual exhausts & taillights ---
	b.trim.addBox(0, roofY-0.06, -halfL-0.02, halfW*1.82, 0.14, 0.22)
	b.taillight.addBox(0, roofY-0.08, -halfL-0.13, 1.10, 0.06, 0.03)
	// Rear engine cooling grille.
	b.trim.addBox(0, 1.62, -halfL-0.01, halfW*1.52, 0.96, 0.05)
	for i := 0; i < 7; i++ {
		sy := 1.22 + float64(i)*0.13
		b.metal.addBox(0, sy, -halfL-0.038, halfW*1.42, 0.025, 0.02)
	}
	b.trim.addBox(0, floorY+0.20, -halfL-0.05, halfW*1.94, 0.32, 0.20)
	// Dual chrome exhaust tips.
	for _, ex := range []float64{-0.52, -0.34} {
		b.metal.addCylinder(
			math3d.Vec3{X: float32(ex), Y: float32(floorY + 0.04), Z: float32(-halfL + 0.10)},
			math3d.Vec3{X: float32(ex), Y: float32(floorY + 0.04), Z: float32(-halfL - 0.18)},
			0.042, 0.042, 12, true, true,
		)
	}
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*(halfW-0.18), 1.24, -halfL-0.015, 0.24, 0.72, 0.06)
		b.taillight.addBox(side*(halfW-0.18), 1.36, -halfL-0.048, 0.17, 0.36, 0.03)
		b.ledAmber.addBox(side*(halfW-0.18), 1.04, -halfL-0.048, 0.17, 0.16, 0.03)
		b.taillight.addBox(side*(halfW-0.15), roofY-0.14, -halfL-0.035, 0.14, 0.07, 0.035)
		// Side amber clearance markers.
		for _, mz := range []float64{-5.80, -2.00, 1.80, 5.60} {
			b.ledAmber.addBox(side*(halfW+0.02), roofY-0.10, mz, 0.025, 0.045, 0.12)
		}
	}
}

// ---------------------------------------------------------------------------
// Cross-Section Ring Builders
// ---------------------------------------------------------------------------

// mctbsRectBevelRing builds an 8-point chamfered rectangular bus cross-section
// at longitudinal coordinate z, ordered CCW in XY looking from +Z.
func mctbsRectBevelRing(z, yBot, yTop, halfW, bevel float64) []math3d.Vec3 {
	if bevel > halfW*0.35 {
		bevel = halfW * 0.35
	}
	if bevel > (yTop-yBot)*0.30 {
		bevel = (yTop - yBot) * 0.30
	}
	return []math3d.Vec3{
		{X: float32(halfW - bevel), Y: float32(yTop), Z: float32(z)},
		{X: float32(-(halfW - bevel)), Y: float32(yTop), Z: float32(z)},
		{X: float32(-halfW), Y: float32(yTop - bevel), Z: float32(z)},
		{X: float32(-halfW), Y: float32(yBot + bevel*0.5), Z: float32(z)},
		{X: float32(-(halfW - bevel*0.5)), Y: float32(yBot), Z: float32(z)},
		{X: float32(halfW - bevel*0.5), Y: float32(yBot), Z: float32(z)},
		{X: float32(halfW), Y: float32(yBot + bevel*0.5), Z: float32(z)},
		{X: float32(halfW), Y: float32(yTop - bevel), Z: float32(z)},
	}
}

// mctbsSlopedNoseRing builds an 8-point cross-section whose upper windshield edge
// sweeps backward by topBackZ relative to z, giving a sleek aerodynamic bus nose.
func mctbsSlopedNoseRing(z, yBot, yMid, yTop, halfW, topBackZ float64) []math3d.Vec3 {
	bevel := 0.16
	zTop := z - topBackZ
	zMid := z - topBackZ*0.25
	return []math3d.Vec3{
		{X: float32(halfW - bevel), Y: float32(yTop), Z: float32(zTop)},
		{X: float32(-(halfW - bevel)), Y: float32(yTop), Z: float32(zTop)},
		{X: float32(-halfW), Y: float32(yMid), Z: float32(zMid)},
		{X: float32(-halfW), Y: float32(yBot + bevel*0.5), Z: float32(z)},
		{X: float32(-(halfW - bevel*0.5)), Y: float32(yBot), Z: float32(z)},
		{X: float32(halfW - bevel*0.5), Y: float32(yBot), Z: float32(z)},
		{X: float32(halfW), Y: float32(yBot + bevel*0.5), Z: float32(z)},
		{X: float32(halfW), Y: float32(yMid), Z: float32(zMid)},
	}
}

// mctbsCrownBusRing builds a 10-point cross-section with a gently arched double-decker roof crown.
func mctbsCrownBusRing(z, yBot, yTop, halfW, crownH float64) []math3d.Vec3 {
	eaveY := yTop - crownH
	bevel := 0.12
	return []math3d.Vec3{
		{X: float32(halfW * 0.42), Y: float32(yTop), Z: float32(z)},
		{X: float32(-halfW * 0.42), Y: float32(yTop), Z: float32(z)},
		{X: float32(-halfW * 0.88), Y: float32(eaveY + crownH*0.55), Z: float32(z)},
		{X: float32(-halfW), Y: float32(eaveY), Z: float32(z)},
		{X: float32(-halfW), Y: float32(yBot + bevel), Z: float32(z)},
		{X: float32(-(halfW - bevel)), Y: float32(yBot), Z: float32(z)},
		{X: float32(halfW - bevel), Y: float32(yBot), Z: float32(z)},
		{X: float32(halfW), Y: float32(yBot + bevel), Z: float32(z)},
		{X: float32(halfW), Y: float32(eaveY), Z: float32(z)},
		{X: float32(halfW * 0.88), Y: float32(eaveY + crownH*0.55), Z: float32(z)},
	}
}

// ---------------------------------------------------------------------------
// Geometry & Mesh Primitives
// ---------------------------------------------------------------------------

func (b *mctbsBuilder) fitAndGround(targetW, targetH, targetD float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range b.allSubmeshes() {
		for _, p := range sub.positions {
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
	if math.IsInf(minY, 1) {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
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
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
		}
		if nonUniform {
			invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
			for i := range sub.normals {
				n := sub.normals[i]
				sub.normals[i] = mctbsNorm3(math3d.Vec3{
					X: float32(float64(n.X) * invX),
					Y: float32(float64(n.Y) * invY),
					Z: float32(float64(n.Z) * invZ),
				})
			}
		}
	}
}

func (s *mctbsSubmesh) addTri(a, b, c math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mctbsCross3(ab, ac)
	l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if l < 1e-10 {
		return
	}
	inv := float32(1.0 / l)
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, mctbsProjectUV(a, n), mctbsProjectUV(b, n), mctbsProjectUV(c, n))
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mctbsSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	s.addTri(a, b, c)
	s.addTri(a, c, d)
}

func mctbsProjectUV(p, n math3d.Vec3) math3d.Vec2 {
	ax := math.Abs(float64(n.X))
	ay := math.Abs(float64(n.Y))
	az := math.Abs(float64(n.Z))
	switch {
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: p.Z, Y: p.Y}
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: p.X, Y: p.Z}
	default:
		return math3d.Vec2{X: p.X, Y: p.Y}
	}
}

func (s *mctbsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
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

	s.addQuad(p001, p101, p111, p011) // +Z
	s.addQuad(p100, p000, p010, p110) // -Z
	s.addQuad(p101, p100, p110, p111) // +X
	s.addQuad(p000, p001, p011, p010) // -X
	s.addQuad(p011, p111, p110, p010) // +Y
	s.addQuad(p000, p100, p101, p001) // -Y
}

func (s *mctbsSubmesh) addOrientedBox(center, right, up, forward math3d.Vec3, sx, sy, sz float64) {
	r := mctbsNorm3(right)
	u := mctbsNorm3(up)
	f := mctbsNorm3(mctbsCross3(r, u))
	u = mctbsNorm3(mctbsCross3(f, r))

	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	pt := func(rx, uy, fz float32) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + r.X*rx + u.X*uy + f.X*fz,
			Y: center.Y + r.Y*rx + u.Y*uy + f.Y*fz,
			Z: center.Z + r.Z*rx + u.Z*uy + f.Z*fz,
		}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

func (s *mctbsSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	axisLen := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if axisLen < 1e-8 {
		return
	}
	w := math3d.Vec3{X: axis.X / float32(axisLen), Y: axis.Y / float32(axisLen), Z: axis.Z / float32(axisLen)}
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(w.Y)) > 0.9 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mctbsNorm3(mctbsCross3(ref, w))
	v := mctbsNorm3(mctbsCross3(w, u))

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2 * math.Pi / float64(sides)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		ring0[i] = math3d.Vec3{
			X: p0.X + float32(r0)*(u.X*ca+v.X*sa),
			Y: p0.Y + float32(r0)*(u.Y*ca+v.Y*sa),
			Z: p0.Z + float32(r0)*(u.Z*ca+v.Z*sa),
		}
		ring1[i] = math3d.Vec3{
			X: p1.X + float32(r1)*(u.X*ca+v.X*sa),
			Y: p1.Y + float32(r1)*(u.Y*ca+v.Y*sa),
			Z: p1.Z + float32(r1)*(u.Z*ca+v.Z*sa),
		}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		if cap0 {
			s.addTri(p0, ring0[in], ring0[i])
		}
		if cap1 {
			s.addTri(p1, ring1[i], ring1[in])
		}
	}
}

func (s *mctbsSubmesh) addHollowRingX(cx, cy, cz, innerR, outerR, width float64, segs int, bevel float64) {
	if segs < 8 || outerR <= innerR || width <= 0 {
		return
	}
	hw := width * 0.5
	if bevel > hw*0.6 {
		bevel = hw * 0.6
	}
	if bevel > (outerR-innerR)*0.45 {
		bevel = (outerR - innerR) * 0.45
	}

	type profPt struct{ dx, r float64 }
	prof := []profPt{
		{-hw, innerR},
		{hw, innerR},
		{hw, outerR - bevel},
		{hw - bevel, outerR},
		{-(hw - bevel), outerR},
		{-hw, outerR - bevel},
	}
	pn := len(prof)

	pt := func(i, j int) math3d.Vec3 {
		ang := float64(i%segs) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := prof[j%pn]
		return math3d.Vec3{
			X: float32(cx + p.dx),
			Y: float32(cy + p.r*ca),
			Z: float32(cz + p.r*sa),
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < pn; j++ {
			a := pt(i, j)
			b := pt(i, j+1)
			c := pt(i+1, j+1)
			d := pt(i+1, j)
			s.addQuad(a, b, c, d)
		}
	}
}

func (s *mctbsSubmesh) addArcShroudX(cx, cy, cz, innerR, outerR, width, startAng, endAng float64, segs int) {
	if segs < 2 || outerR <= innerR || width <= 0 {
		return
	}
	hw := width * 0.5
	ring := func(t float64) [4]math3d.Vec3 {
		ang := startAng + (endAng-startAng)*t
		sy, czOff := math.Sin(ang), math.Cos(ang)
		return [4]math3d.Vec3{
			{X: float32(cx - hw), Y: float32(cy + innerR*sy), Z: float32(cz + innerR*czOff)},
			{X: float32(cx + hw), Y: float32(cy + innerR*sy), Z: float32(cz + innerR*czOff)},
			{X: float32(cx + hw), Y: float32(cy + outerR*sy), Z: float32(cz + outerR*czOff)},
			{X: float32(cx - hw), Y: float32(cy + outerR*sy), Z: float32(cz + outerR*czOff)},
		}
	}
	prev := ring(0)
	s.addQuad(prev[0], prev[1], prev[2], prev[3])
	for i := 1; i <= segs; i++ {
		curr := ring(float64(i) / float64(segs))
		for j := 0; j < 4; j++ {
			jn := (j + 1) % 4
			s.addQuad(prev[j], curr[j], curr[jn], prev[jn])
		}
		prev = curr
	}
	s.addQuad(prev[0], prev[3], prev[2], prev[1])
}

func (s *mctbsSubmesh) addDiscY(cx, cy, cz, innerR, outerR, height float64, segs int) {
	if segs < 6 || outerR <= 0 || height <= 0 {
		return
	}
	hy := height * 0.5
	if innerR <= 1e-6 {
		s.addCylinder(
			math3d.Vec3{X: float32(cx), Y: float32(cy - hy), Z: float32(cz)},
			math3d.Vec3{X: float32(cx), Y: float32(cy + hy), Z: float32(cz)},
			outerR, outerR, segs, true, true,
		)
		return
	}
	pt := func(i int, r, dy float64) math3d.Vec3 {
		ang := float64(i%segs) * 2 * math.Pi / float64(segs)
		return math3d.Vec3{
			X: float32(cx + r*math.Cos(ang)),
			Y: float32(cy + dy),
			Z: float32(cz + r*math.Sin(ang)),
		}
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		s.addQuad(pt(i, outerR, -hy), pt(i, outerR, hy), pt(in, outerR, hy), pt(in, outerR, -hy))
		s.addQuad(pt(i, innerR, -hy), pt(in, innerR, -hy), pt(in, innerR, hy), pt(i, innerR, hy))
		s.addQuad(pt(i, outerR, hy), pt(i, innerR, hy), pt(in, innerR, hy), pt(in, outerR, hy))
		s.addQuad(pt(i, outerR, -hy), pt(in, outerR, -hy), pt(in, innerR, -hy), pt(i, innerR, -hy))
	}
}

func (s *mctbsSubmesh) addLoft(rings [][]math3d.Vec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}
	for r := 0; r < len(rings)-1; r++ {
		r0, r1 := rings[r], rings[r+1]
		if len(r0) != n || len(r1) != n {
			continue
		}
		for i := 0; i < n; i++ {
			in := (i + 1) % n
			s.addQuad(r0[i], r0[in], r1[in], r1[i])
		}
	}
	if capStart {
		c := mctbsRingCenter(rings[0])
		for i := 0; i < n; i++ {
			in := (i + 1) % n
			s.addTri(c, rings[0][in], rings[0][i])
		}
	}
	if capEnd {
		last := rings[len(rings)-1]
		c := mctbsRingCenter(last)
		for i := 0; i < n; i++ {
			in := (i + 1) % n
			s.addTri(c, last[i], last[in])
		}
	}
}

func mctbsRingCenter(ring []math3d.Vec3) math3d.Vec3 {
	var sx, sy, sz float64
	for _, p := range ring {
		sx += float64(p.X)
		sy += float64(p.Y)
		sz += float64(p.Z)
	}
	inv := 1.0 / float64(len(ring))
	return math3d.Vec3{X: float32(sx * inv), Y: float32(sy * inv), Z: float32(sz * inv)}
}

func mctbsCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mctbsNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mctbsRound4(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

func mctbsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mctbsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbus-*.tmp")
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
