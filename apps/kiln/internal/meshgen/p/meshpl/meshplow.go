package meshpl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshplowCommand = &clikit.Command{
	Name:    "meshplow",
	Summary: "Generate procedural moldboard walking plow, tractor furrow plow, and hydraulic V-blade snowplow GLBs",
	Define:  mplowDefine,
}

const (
	mplowDefaultStyle  = "moldboard"
	mplowDefaultBlades = 3
	mplowDefaultAngle  = 0.0
	mplowDefaultSeed   = int64(1)

	mplowMinWidth  = 0.4
	mplowMaxWidth  = 8.0
	mplowMinDepth  = 0.6
	mplowMaxDepth  = 12.0
	mplowMinHeight = 0.4
	mplowMaxHeight = 4.0
	mplowMinBlades = 2
	mplowMaxBlades = 5
	mplowMinAngle  = -30.0
	mplowMaxAngle  = 30.0
)

type mplowOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Blades int
	Angle  float64
	Seed   int64
}

type mplowReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Blades    int        `json:"blades"`
	Angle     float64    `json:"angle"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mplowResult struct {
	clikit.Result
	mplowReport
}

func mplowDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		blades  int
		angle   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mplowDefaultStyle, "plow `style`: moldboard, tractor, or snowplow; kiln gen mesh snowplow makes whole vehicles that clear snow")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 = style default; otherwise in [0.4, 8.0])")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 = style default; otherwise in [0.6, 12.0])")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 = style default; otherwise in [0.4, 4.0])")
	fs.IntVar(&blades, "blades", mplowDefaultBlades, "furrow bottom `count` for tractor style in [2, 5]")
	fs.Float64Var(&angle, "angle", mplowDefaultAngle, "blade or vee sweep `angle` in degrees in [-30, 30]")
	fs.Int64Var(&seed, "seed", mplowDefaultSeed, "deterministic PRNG `seed` for hardware and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh plow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh plow needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mplowValidStyle(style) {
			return clikit.Usagef("-style must be moldboard, tractor, or snowplow, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width > 0 && (width < mplowMinWidth || width > mplowMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mplowMinWidth, mplowMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth > 0 && (depth < mplowMinDepth || depth > mplowMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mplowMinDepth, mplowMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height > 0 && (height < mplowMinHeight || height > mplowMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mplowMinHeight, mplowMaxHeight, height)
		}
		if blades < mplowMinBlades || blades > mplowMaxBlades {
			return clikit.Usagef("-blades must be in [%d, %d], got %d", mplowMinBlades, mplowMaxBlades, blades)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < mplowMinAngle || angle > mplowMaxAngle {
			return clikit.Usagef("-angle must be finite and in [%.0f, %.0f], got %v", mplowMinAngle, mplowMaxAngle, angle)
		}

		opts := mplowOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Blades: blades,
			Angle:  angle,
			Seed:   seed,
		}

		rep, err := mplowWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplowResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshplow"},
			mplowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, blades=%d, angle=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Blades, rep.Angle, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mplowValidStyle(s string) bool {
	switch s {
	case "moldboard", "tractor", "snowplow":
		return true
	default:
		return false
	}
}

func mplowDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "tractor":
		return 1.85, 3.60, 1.45
	case "snowplow":
		return 2.65, 1.55, 1.15
	default: // moldboard
		return 0.85, 2.45, 1.05
	}
}

type mplowPalette struct {
	timber       scenemodel.Material
	ironForged   scenemodel.Material
	steelScoured scenemodel.Material
	paint        scenemodel.Material
	rubber       scenemodel.Material
	marker       scenemodel.Material
}

func mplowBuildPalette(style string, rng *rand.Rand) mplowPalette {
	var paintCol math3d.Vec4
	var paintRough, paintMetal float32
	switch style {
	case "tractor":
		// Classic heavy agricultural implement enamel: farm red or deep green based on seed.
		if rng.Intn(2) == 0 {
			paintCol = math3d.Vec4{X: 0.68, Y: 0.13, Z: 0.10, W: 1}
		} else {
			paintCol = math3d.Vec4{X: 0.11, Y: 0.39, Z: 0.16, W: 1}
		}
		paintRough, paintMetal = 0.38, 0.28
	case "snowplow":
		// Municipal safety-yellow heavy enamel.
		paintCol = math3d.Vec4{X: 0.90, Y: 0.66, Z: 0.08, W: 1}
		paintRough, paintMetal = 0.36, 0.26
	default: // moldboard
		// Weathered heritage iron-oxide red accent paint on wheel hub and iron collars.
		paintCol = math3d.Vec4{X: 0.48, Y: 0.16, Z: 0.12, W: 1}
		paintRough, paintMetal = 0.56, 0.22
	}

	return mplowPalette{
		timber: scenemodel.Material{
			Name:      "plow_timber",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.30, Z: 0.18, W: 1},
			Roughness: 0.78,
			Metallic:  0.02,
		},
		ironForged: scenemodel.Material{
			Name:        "plow_iron_forged",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
			Roughness:   0.56,
			Metallic:    0.84,
		},
		steelScoured: scenemodel.Material{
			Name:      "plow_steel_scoured",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1},
			Roughness: 0.24,
			Metallic:  0.94,
		},
		paint: scenemodel.Material{
			Name:      "plow_paint",
			BaseColor: paintCol,
			Roughness: paintRough,
			Metallic:  paintMetal,
		},
		rubber: scenemodel.Material{
			Name:      "plow_rubber",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1},
			Roughness: 0.86,
			Metallic:  0.04,
		},
		marker: scenemodel.Material{
			Name:      "plow_marker",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.33, Z: 0.08, W: 1},
			Roughness: 0.35,
			Metallic:  0.06,
		},
	}
}

type mplowSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mplowBuilder struct {
	timber       *mplowSubmesh
	ironForged   *mplowSubmesh
	steelScoured *mplowSubmesh
	paint        *mplowSubmesh
	rubber       *mplowSubmesh
	marker       *mplowSubmesh
	rng          *rand.Rand
}

func mplowNewBuilder(seed int64) *mplowBuilder {
	return &mplowBuilder{
		timber:       &mplowSubmesh{},
		ironForged:   &mplowSubmesh{},
		steelScoured: &mplowSubmesh{},
		paint:        &mplowSubmesh{},
		rubber:       &mplowSubmesh{},
		marker:       &mplowSubmesh{},
		rng:          rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func (b *mplowBuilder) allSubmeshes() []*mplowSubmesh {
	return []*mplowSubmesh{
		b.timber,
		b.ironForged,
		b.steelScoured,
		b.paint,
		b.rubber,
		b.marker,
	}
}

func mplowBuild(opts mplowOptions) (*scenemodel.Built, mplowReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mplowDefaultStyle
	}
	if !mplowValidStyle(style) {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mplowDefaultDims(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mplowMinWidth || width > mplowMaxWidth {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: width must be in [%.1f, %.1f], got %v", mplowMinWidth, mplowMaxWidth, opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mplowMinDepth || depth > mplowMaxDepth {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: depth must be in [%.1f, %.1f], got %v", mplowMinDepth, mplowMaxDepth, opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mplowMinHeight || height > mplowMaxHeight {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: height must be in [%.1f, %.1f], got %v", mplowMinHeight, mplowMaxHeight, opts.Height)
	}

	blades := opts.Blades
	if blades == 0 {
		blades = mplowDefaultBlades
	}
	if blades < mplowMinBlades || blades > mplowMaxBlades {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: blades must be in [%d, %d], got %d", mplowMinBlades, mplowMaxBlades, opts.Blades)
	}
	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) || opts.Angle < mplowMinAngle || opts.Angle > mplowMaxAngle {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: angle must be in [%.0f, %.0f], got %v", mplowMinAngle, mplowMaxAngle, opts.Angle)
	}

	b := mplowNewBuilder(opts.Seed)
	pal := mplowBuildPalette(style, b.rng)

	switch style {
	case "moldboard":
		mplowBuildMoldboard(b, opts.Angle)
	case "tractor":
		mplowBuildTractor(b, blades, opts.Angle)
	case "snowplow":
		mplowBuildSnowplow(b, opts.Angle)
	}

	b.fitAndGround(width, depth, height, opts.Width > 0, opts.Depth > 0, opts.Height > 0)

	entries := []struct {
		sub *mplowSubmesh
		mat scenemodel.Material
	}{
		{b.timber, pal.timber},
		{b.ironForged, pal.ironForged},
		{b.steelScoured, pal.steelScoured},
		{b.paint, pal.paint},
		{b.rubber, pal.rubber},
		{b.marker, pal.marker},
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
	node := scene3d.NewNode("plow")
	if err := root.AddChild(node); err != nil {
		return nil, mplowReport{}, fmt.Errorf("gen mesh plow: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"plow": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "plow",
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

	rep := mplowReport{
		Style:     style,
		Width:     mplowRound3(actualW),
		Depth:     mplowRound3(actualD),
		Height:    mplowRound3(actualH),
		Blades:    blades,
		Angle:     opts.Angle,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mplowCleanVec3(bMin),
		BoundsMax: mplowCleanVec3(bMax),
	}
	return built, rep, nil
}

func mplowWriteGLB(outPath string, opts mplowOptions) (mplowReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mplowReport{}, errors.New("gen mesh plow: output path is required")
	}
	built, rep, err := mplowBuild(opts)
	if err != nil {
		return mplowReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplowReport{}, fmt.Errorf("gen mesh plow: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplowReport{}, fmt.Errorf("gen mesh plow: mkdir: %w", err)
	}
	if err := mplowWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplowReport{}, fmt.Errorf("gen mesh plow: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func (b *mplowBuilder) fitAndGround(targetW, targetD, targetH float64, fitW, fitD, fitH bool) {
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
				s.normals[i] = mplowNorm3(math3d.Vec3{
					X: float32(float64(n.X) * invSX),
					Y: float32(float64(n.Y) * invSY),
					Z: float32(float64(n.Z) * invSZ),
				})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Moldboard — Medieval / Colonial Horse-Drawn Walking Plow
// ---------------------------------------------------------------------------

func mplowBuildMoldboard(b *mplowBuilder, angleDeg float64) {
	// Subtle seed-driven craft variation in arch height and iron collar spacing.
	archBoost := (b.rng.Float64() - 0.5) * 0.03
	yawRad := angleDeg * 0.35 * math.Pi / 180.0

	// 1. Arched seasoned timber main beam running from rear frog junction to front clevis hitch.
	beamPts := []math3d.Vec3{
		{X: 0, Y: 0.36, Z: -0.42},
		{X: 0, Y: 0.48 + float32(archBoost*0.5), Z: -0.10},
		{X: 0, Y: 0.58 + float32(archBoost), Z: 0.24},
		{X: 0, Y: 0.56 + float32(archBoost*0.6), Z: 0.58},
		{X: 0, Y: 0.50, Z: 0.96},
		{X: 0, Y: 0.46, Z: 1.32},
	}
	b.timber.addBeamCurve(beamPts, 0.044, 0.056)

	// Forged iron reinforcing bands and bolt heads along the timber beam.
	collarZ := []float64{-0.28, 0.14, 0.54, 0.96, 1.24}
	for i, cz := range collarZ {
		cy := mplowSampleCurveY(beamPts, cz)
		b.ironForged.addBox(0, cy, cz, 0.104, 0.128, 0.042)
		if i%2 == 0 {
			b.paint.addBox(0, cy, cz, 0.110, 0.030, 0.048)
		}
		// Side rivet heads.
		for _, side := range []float64{-1, 1} {
			b.ironForged.addSphere(side*0.055, cy, cz, 0.012, 4, 6)
		}
	}

	// 2. Curved twin steering handles sweeping up and outward to ergonomic grips.
	for _, side := range []float64{-1, 1} {
		hPts := []math3d.Vec3{
			{X: float32(side * 0.06), Y: 0.31, Z: -0.26},
			{X: float32(side * 0.12), Y: 0.44, Z: -0.50},
			{X: float32(side * 0.21), Y: 0.66, Z: -0.74},
			{X: float32(side * 0.30), Y: 0.88, Z: -0.96},
			{X: float32(side * 0.36), Y: 1.00, Z: -1.12},
		}
		b.timber.addBeamCurve(hPts, 0.024, 0.028)

		// Wrapped grip collars at the handle ends.
		g0 := hPts[len(hPts)-2]
		g1 := hPts[len(hPts)-1]
		gripStart := mplowLerp3(g0, g1, 0.28)
		b.rubber.addCylinder(gripStart, g1, 0.029, 0.026, 10)
		b.ironForged.addSphere(float64(g1.X), float64(g1.Y), float64(g1.Z), 0.027, 5, 8)

		// Diagonal forged iron stay rod from handle down to landside/beam.
		b.ironForged.addCylinder(
			math3d.Vec3{X: float32(side * 0.22), Y: 0.68, Z: -0.75},
			math3d.Vec3{X: float32(side * 0.05), Y: 0.22, Z: -0.34},
			0.011, 0.011, 6,
		)
	}

	// Horizontal wooden cross-rungs bracing the twin handles.
	b.timber.addCylinder(
		math3d.Vec3{X: -0.17, Y: 0.56, Z: -0.63},
		math3d.Vec3{X: 0.17, Y: 0.56, Z: -0.63},
		0.020, 0.020, 8,
	)
	b.timber.addCylinder(
		math3d.Vec3{X: -0.29, Y: 0.85, Z: -0.93},
		math3d.Vec3{X: 0.29, Y: 0.85, Z: -0.93},
		0.019, 0.019, 8,
	)

	// 3. Forged iron standard (frog) and flat landside runner grounded at y = 0.
	b.ironForged.addBox(0, 0.28, 0.02, 0.065, 0.44, 0.14)
	// Landside bar running along the furrow wall at x = -0.055, bottom at y = 0.
	b.ironForged.addBox(-0.055, 0.065, -0.02, 0.032, 0.13, 0.78)
	// Heel wear shoe at rear of landside.
	b.steelScoured.addBox(-0.055, 0.025, -0.36, 0.038, 0.05, 0.16)

	// 4. Swept helical scoured-steel moldboard & share blade grounded at y = 0.
	mplowAddMoldboardShare(b.steelScoured, math3d.Vec3{X: 0, Y: 0, Z: 0.02}, 1.0, yawRad)

	// Iron brace strap behind the moldboard wing connecting to right handle base.
	b.ironForged.addCylinder(
		math3d.Vec3{X: 0.22, Y: 0.30, Z: -0.18},
		math3d.Vec3{X: 0.06, Y: 0.26, Z: -0.34},
		0.013, 0.013, 6,
	)

	// 5. Vertical forged-steel coulter knife clamped ahead of the share shin.
	coulterZ := 0.62
	coulterTopY := mplowSampleCurveY(beamPts, coulterZ)
	// Clamp bracket & wedge around beam.
	b.ironForged.addBox(0, coulterTopY, coulterZ, 0.12, 0.15, 0.09)
	// Coulter shank angled slightly forward.
	b.ironForged.addCylinder(
		math3d.Vec3{X: -0.02, Y: float32(coulterTopY + 0.10), Z: float32(coulterZ)},
		math3d.Vec3{X: -0.02, Y: 0.32, Z: float32(coulterZ + 0.04)},
		0.022, 0.020, 8,
	)
	// Swept steel coulter knife blade slicing down to y = 0.03.
	b.steelScoured.addOrientedBox(
		math3d.Vec3{X: -0.02, Y: 0.19, Z: float32(coulterZ + 0.07)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		mplowNorm3(math3d.Vec3{X: 0, Y: 0.96, Z: -0.28}),
		mplowNorm3(math3d.Vec3{X: 0, Y: 0.28, Z: 0.96}),
		0.008, 0.17, 0.055,
	)

	// 6. Front adjustable depth / gauge wheel grounded at y = 0.
	wheelZ := 1.02
	wheelR := 0.165
	wheelBeamY := mplowSampleCurveY(beamPts, wheelZ)
	// Adjustable vertical iron stalk with clamp.
	b.ironForged.addBox(0.06, wheelBeamY, wheelZ, 0.055, 0.13, 0.075)
	b.ironForged.addCylinderY(0.08, wheelR, wheelBeamY+0.12, wheelZ, 0.018, 0.018, 8)
	// Axle stub & spoked iron-rimmed gauge wheel.
	b.ironForged.addCylinder(
		math3d.Vec3{X: 0.07, Y: float32(wheelR), Z: float32(wheelZ)},
		math3d.Vec3{X: 0.15, Y: float32(wheelR), Z: float32(wheelZ)},
		0.020, 0.020, 8,
	)
	mplowAddSpokedWheel(
		math3d.Vec3{X: 0.125, Y: float32(wheelR), Z: float32(wheelZ)},
		wheelR, 0.055, 6,
		b.ironForged, b.paint, b.ironForged,
	)

	// 7. Forged iron clevis hitch & notched bridle at front nose of beam.
	noseY := mplowSampleCurveY(beamPts, 1.32)
	b.ironForged.addBox(0, noseY, 1.36, 0.036, 0.22, 0.09)
	// Bridle adjustment notches.
	for _, dy := range []float64{-0.07, -0.02, 0.03, 0.08} {
		b.paint.addBox(0, noseY+dy, 1.41, 0.028, 0.018, 0.026)
	}
	// Swinging draft ring / clevis loop.
	ringPts := make([]math3d.Vec3, 13)
	for i := 0; i <= 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		ringPts[i] = math3d.Vec3{
			X: float32(0.052 * math.Cos(ang)),
			Y: float32(noseY),
			Z: float32(1.47 + 0.062*math.Sin(ang)),
		}
	}
	b.ironForged.addTube(ringPts, 0.013, 8)
}

// mplowAddMoldboardShare builds a curved helical moldboard and share blade resting on y = 0.
func mplowAddMoldboardShare(s *mplowSubmesh, origin math3d.Vec3, scale, yawRad float64) {
	const (
		rows = 8 // along height from share edge (0) to top curl (1)
		cols = 9 // along length from forward share tip (0) to rear wing tail (1)
	)
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	grid := make([][]math3d.Vec3, rows)
	for r := 0; r < rows; r++ {
		v := float64(r) / float64(rows-1) // 0 = bottom cutting edge, 1 = top curling crest
		grid[r] = make([]math3d.Vec3, cols)
		for c := 0; c < cols; c++ {
			u := float64(c) / float64(cols-1) // 0 = front point, 1 = rear moldboard tail

			// Z sweeps from forward share tip (+0.48) to rear tail (-0.34).
			// Top edge sweeps back more than the bottom point.
			zLocal := (0.48 - 0.80*u - 0.18*v*(1.0-u*0.4)) * scale

			// Height rises smoothly from y = 0 at the bottom share edge to 0.44m at the top wing.
			// Forward tip is low and sharp; rear rises into the full turning moldboard.
			wingHeight := (0.04 + 0.42*math.Pow(u, 0.62)) * scale
			yLocal := v * wingHeight

			// X sweeps outward (+X) to turn the furrow slice, with concave helical curl near top.
			baseX := -0.055 + 0.34*math.Pow(u, 1.15)
			curlX := 0.14 * math.Sin(v*math.Pi*0.85) * math.Pow(u, 0.85)
			tipLip := 0.045 * v * v * u
			xLocal := (baseX + curlX + tipLip) * scale

			// Apply optional yaw bias around origin.
			xr := xLocal*cy + zLocal*sy
			zr := -xLocal*sy + zLocal*cy

			grid[r][c] = math3d.Vec3{
				X: origin.X + float32(xr),
				Y: origin.Y + float32(yLocal),
				Z: origin.Z + float32(zr),
			}
		}
	}
	s.addCurvedPlate(grid, 0.018*scale)
}

// ---------------------------------------------------------------------------
// Style 2: Tractor — 3-Point-Hitch Multi-Bottom Reversible Furrow Plow
// ---------------------------------------------------------------------------

func mplowBuildTractor(b *mplowBuilder, blades int, angleDeg float64) {
	// Diagonal main toolbar sweep angle responds to -angle.
	sweepDeg := 26.0 + angleDeg*0.45
	if sweepDeg < 12.0 {
		sweepDeg = 12.0
	}
	if sweepDeg > 42.0 {
		sweepDeg = 42.0
	}
	sweepRad := sweepDeg * math.Pi / 180.0

	spacing := 0.84 // spacing between furrow bottoms along the diagonal spine
	beamY := 0.86

	// Spine runs from headstock at front (0, beamY, 0.72) diagonally back-and-right.
	startX := -0.25
	startZ := 0.72
	dirX := math.Sin(sweepRad)
	dirZ := -math.Cos(sweepRad)

	spineLen := 0.55 + float64(blades)*spacing
	endX := startX + dirX*spineLen
	endZ := startZ + dirZ*spineLen

	// 1. Heavy 3-point hitch A-frame tower & turnover headstock at front (+Z).
	hitchZ := startZ + 0.42
	// Lower hitch crossbar.
	b.paint.addBox(startX, 0.54, hitchZ, 0.92, 0.11, 0.11)
	// Twin lower Category-II hitch clevis ears & forged steel pins.
	for _, side := range []float64{-1, 1} {
		px := startX + side*0.44
		b.ironForged.addBox(px, 0.54, hitchZ+0.08, 0.08, 0.15, 0.14)
		b.steelScoured.addCylinder(
			math3d.Vec3{X: float32(px - 0.08), Y: 0.54, Z: float32(hitchZ + 0.12)},
			math3d.Vec3{X: float32(px + 0.08), Y: 0.54, Z: float32(hitchZ + 0.12)},
			0.024, 0.024, 10,
		)
	}
	// A-frame upright legs rising to top-link mast.
	for _, side := range []float64{-1, 1} {
		b.paint.addBeamCurve([]math3d.Vec3{
			{X: float32(startX + side*0.36), Y: 0.56, Z: float32(hitchZ)},
			{X: float32(startX + side*0.18), Y: 0.98, Z: float32(hitchZ - 0.02)},
			{X: float32(startX + side*0.08), Y: 1.36, Z: float32(hitchZ - 0.04)},
		}, 0.042, 0.048)
	}
	// Top-link clevis plates & pin.
	b.ironForged.addBox(startX, 1.38, hitchZ-0.02, 0.18, 0.14, 0.14)
	b.steelScoured.addCylinder(
		math3d.Vec3{X: float32(startX - 0.12), Y: 1.40, Z: float32(hitchZ + 0.02)},
		math3d.Vec3{X: float32(startX + 0.12), Y: 1.40, Z: float32(hitchZ + 0.02)},
		0.022, 0.022, 10,
	)

	// Cylindrical reversible turnover headstock & hydraulic turnover cylinder.
	b.ironForged.addCylinder(
		math3d.Vec3{X: float32(startX), Y: float32(beamY), Z: float32(hitchZ - 0.04)},
		math3d.Vec3{X: float32(startX), Y: float32(beamY), Z: float32(startZ - 0.14)},
		0.115, 0.115, 14,
	)
	// Turnover hydraulic ram (barrel + chrome rod) angled on the headstock.
	b.paint.addCylinder(
		math3d.Vec3{X: float32(startX + 0.24), Y: 1.18, Z: float32(hitchZ - 0.10)},
		math3d.Vec3{X: float32(startX + 0.18), Y: 0.96, Z: float32(startZ + 0.06)},
		0.052, 0.052, 12,
	)
	b.steelScoured.addCylinder(
		math3d.Vec3{X: float32(startX + 0.18), Y: 0.96, Z: float32(startZ + 0.06)},
		math3d.Vec3{X: float32(startX + 0.12), Y: 0.80, Z: float32(startZ + 0.16)},
		0.028, 0.028, 10,
	)
	// Looped hydraulic hoses on headstock.
	hoseOffset := (b.rng.Float64() - 0.5) * 0.04
	b.rubber.addTube([]math3d.Vec3{
		{X: float32(startX + 0.24), Y: 1.18, Z: float32(hitchZ - 0.06)},
		{X: float32(startX + 0.34), Y: 1.24 + float32(hoseOffset), Z: float32(hitchZ + 0.06)},
		{X: float32(startX + 0.16), Y: 1.08, Z: float32(hitchZ + 0.14)},
	}, 0.015, 6)

	// 2. Heavy diagonal square-tubular painted steel spine.
	spineAxis := mplowNorm3(math3d.Vec3{X: float32(dirX), Y: 0, Z: float32(dirZ)})
	spineUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
	spineRight := mplowNorm3(mplowCross3(spineUp, spineAxis))
	midSpine := math3d.Vec3{
		X: float32(0.5 * (startX + endX)),
		Y: float32(beamY),
		Z: float32(0.5 * (startZ + endZ)),
	}
	b.paint.addOrientedBox(midSpine, spineRight, spineUp, spineAxis, 0.085, 0.095, spineLen*0.52)

	// Secondary reinforcing truss bar along the headstock to second station.
	braceEnd := 0.35 + math.Min(float64(blades-1), 2.0)*spacing
	b.ironForged.addCylinder(
		math3d.Vec3{X: float32(startX - 0.24), Y: 0.62, Z: float32(hitchZ - 0.14)},
		math3d.Vec3{X: float32(startX + dirX*braceEnd), Y: float32(beamY), Z: float32(startZ + dirZ*braceEnd)},
		0.032, 0.032, 8,
	)

	// 3. Staggered furrow bottoms (curved shanks, scoured shares, landsides, notched coulter discs).
	for i := 0; i < blades; i++ {
		dist := 0.44 + float64(i)*spacing
		bx := startX + dirX*dist
		bz := startZ + dirZ*dist

		// Heavy bolted clamp bracket wrapping the diagonal spine.
		b.ironForged.addOrientedBox(
			math3d.Vec3{X: float32(bx), Y: float32(beamY), Z: float32(bz)},
			spineRight, spineUp, spineAxis,
			0.115, 0.125, 0.11,
		)

		// Curved C-shank descending from spine to plow frog.
		shankPts := []math3d.Vec3{
			{X: float32(bx), Y: float32(beamY - 0.06), Z: float32(bz)},
			{X: float32(bx + 0.02), Y: 0.64, Z: float32(bz - 0.14)},
			{X: float32(bx + 0.02), Y: 0.38, Z: float32(bz - 0.18)},
			{X: float32(bx), Y: 0.14, Z: float32(bz - 0.06)},
		}
		b.ironForged.addBeamCurve(shankPts, 0.028, 0.052)

		// Shear-bolt reset spring canister on upper shank.
		b.paint.addCylinder(
			math3d.Vec3{X: float32(bx - 0.04), Y: float32(beamY - 0.10), Z: float32(bz + 0.10)},
			math3d.Vec3{X: float32(bx - 0.04), Y: 0.56, Z: float32(bz - 0.08)},
			0.032, 0.032, 8,
		)

		// Landside stabilizer plate grounded at y = 0.
		b.ironForged.addBox(bx-0.055, 0.065, bz-0.06, 0.028, 0.13, 0.68)

		// Curved scoured-steel moldboard & share grounded at y = 0.
		mplowAddMoldboardShare(b.steelScoured, math3d.Vec3{X: float32(bx), Y: 0, Z: float32(bz - 0.04)}, 0.94, 0)

		// Trash-board skimmer wing above moldboard.
		b.paint.addOrientedBox(
			math3d.Vec3{X: float32(bx + 0.12), Y: 0.44, Z: float32(bz + 0.08)},
			mplowNorm3(math3d.Vec3{X: 0.85, Y: 0.15, Z: 0.50}),
			mplowNorm3(math3d.Vec3{X: -0.15, Y: 0.98, Z: -0.05}),
			mplowNorm3(math3d.Vec3{X: -0.50, Y: 0.0, Z: 0.86}),
			0.11, 0.065, 0.012,
		)

		// Notched rolling steel coulter disc ahead of each furrow bottom.
		coulterX := bx - 0.06
		coulterZ := bz + 0.46
		coulterY := 0.24
		// Coulter arm clamped to spine.
		b.ironForged.addBeamCurve([]math3d.Vec3{
			{X: float32(bx - dirX*0.18), Y: float32(beamY), Z: float32(bz - dirZ*0.18)},
			{X: float32(coulterX - 0.06), Y: 0.62, Z: float32(coulterZ + 0.04)},
			{X: float32(coulterX - 0.04), Y: float32(coulterY), Z: float32(coulterZ)},
		}, 0.020, 0.026)
		// Notched steel coulter disc & hub.
		b.steelScoured.addDisc(
			math3d.Vec3{X: float32(coulterX), Y: float32(coulterY), Z: float32(coulterZ)},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			0.21, 0.014, 24, true,
		)
		b.ironForged.addCylinder(
			math3d.Vec3{X: float32(coulterX - 0.045), Y: float32(coulterY), Z: float32(coulterZ)},
			math3d.Vec3{X: float32(coulterX + 0.025), Y: float32(coulterY), Z: float32(coulterZ)},
			0.036, 0.036, 10,
		)
	}

	// 4. Rear rubber gauge / depth wheel grounded at y = 0.
	wheelR := 0.24
	wheelX := endX + 0.24
	wheelZ := endZ - 0.14
	// Angled depth-wheel support arm + screw turnbuckle.
	b.ironForged.addBeamCurve([]math3d.Vec3{
		{X: float32(endX), Y: float32(beamY), Z: float32(endZ)},
		{X: float32(endX + 0.14), Y: 0.60, Z: float32(endZ - 0.10)},
		{X: float32(wheelX - 0.08), Y: float32(wheelR), Z: float32(wheelZ)},
	}, 0.030, 0.036)
	b.steelScoured.addCylinder(
		math3d.Vec3{X: float32(endX + 0.05), Y: float32(beamY + 0.12), Z: float32(endZ)},
		math3d.Vec3{X: float32(endX + 0.16), Y: 0.56, Z: float32(endZ - 0.10)},
		0.016, 0.016, 8,
	)
	mplowAddRubberWheel(
		math3d.Vec3{X: float32(wheelX), Y: float32(wheelR), Z: float32(wheelZ)},
		wheelR, 0.14,
		b.rubber, b.paint, b.ironForged,
	)

	// 5. High-visibility orange safety warning markers on rear beam & headstock.
	b.marker.addBox(endX, beamY+0.13, endZ, 0.04, 0.16, 0.16)
	b.marker.addBox(startX-0.46, 0.64, hitchZ, 0.03, 0.10, 0.10)
	b.marker.addBox(startX+0.46, 0.64, hitchZ, 0.03, 0.10, 0.10)
}

// ---------------------------------------------------------------------------
// Style 3: Snowplow — Heavy Municipal Truck-Mount Curved Steel V-Blade
// ---------------------------------------------------------------------------

func mplowBuildSnowplow(b *mplowBuilder, angleDeg float64) {
	// Left & right wing sweep angles around the center V-hinge.
	// At angleDeg=0 both wings sweep back at 22 deg forming a symmetric V-blade.
	// Positive angleDeg swings into a right-angled windrow; negative into left-angled.
	baseSweep := 22.0
	leftSweepDeg := baseSweep - angleDeg*0.65
	rightSweepDeg := baseSweep + angleDeg*0.65
	leftRad := leftSweepDeg * math.Pi / 180.0
	rightRad := rightSweepDeg * math.Pi / 180.0

	wingLen := 1.38
	bladeH := 0.88
	cuttingEdgeH := 0.10
	hingeZ := 0.56

	// 1. Center vertical forged-iron hinge barrel & steel kingpin.
	b.ironForged.addCylinderY(0, 0.04, bladeH+0.02, hingeZ, 0.056, 0.056, 12)
	b.steelScoured.addCylinderY(0, 0.01, bladeH+0.08, hingeZ, 0.030, 0.030, 10)
	// Center V-nose snow cover plate.
	b.paint.addBox(0, bladeH*0.50, hingeZ+0.05, 0.09, bladeH*0.86, 0.05)

	// 2. Left (-1) and right (+1) curved steel V-blade wings, cutting edges, ribs,
	//    trip springs, top rubber deflector flaps, skid shoes, and orange marker wands.
	var wingRamAnchor [2]math3d.Vec3
	for idx, side := range []float64{-1, 1} {
		sweepRad := leftRad
		if side > 0 {
			sweepRad = rightRad
		}
		cs, sn := math.Cos(sweepRad), math.Sin(sweepRad)

		// Wing span direction (outward from center hinge) and normal (forward into snow).
		ux := math3d.Vec3{X: float32(side * cs), Y: 0, Z: float32(-sn)}
		uf := math3d.Vec3{X: float32(side * sn), Y: 0, Z: float32(cs)}

		// Curved concave moldboard wing built with addCurvedPlate.
		const (
			rows = 9
			cols = 10
		)
		grid := make([][]math3d.Vec3, rows)
		for r := 0; r < rows; r++ {
			v := float64(r) / float64(rows-1) // 0 = bottom above cutting edge, 1 = top lip
			// Concave parabolic scoop profile: recedes in middle, curls forward at top lip.
			y := cuttingEdgeH + v*(bladeH-cuttingEdgeH)
			scoopFwd := -0.14*math.Sin(v*math.Pi) + 0.13*v*v
			grid[r] = make([]math3d.Vec3, cols)
			for c := 0; c < cols; c++ {
				u := float64(c) / float64(cols-1)
				sDist := 0.04 + u*(wingLen-0.04)
				// Slight outward flare at top outer corner for snow cast.
				flare := 0.04 * u * v
				px := float64(ux.X)*sDist + float64(uf.X)*(scoopFwd+flare)
				pz := hingeZ + float64(ux.Z)*sDist + float64(uf.Z)*(scoopFwd+flare)
				grid[r][c] = math3d.Vec3{X: float32(px), Y: float32(y), Z: float32(pz)}
			}
		}
		b.paint.addCurvedPlate(grid, 0.028)

		// Bolt-on scoured steel bottom cutting edge grounded at y = 0.
		edgeCenter := math3d.Vec3{
			X: ux.X * float32(wingLen*0.52),
			Y: float32(cuttingEdgeH * 0.5),
			Z: float32(hingeZ) + ux.Z*float32(wingLen*0.52),
		}
		b.steelScoured.addOrientedBox(
			edgeCenter, ux, math3d.Vec3{X: 0, Y: 1, Z: 0}, uf,
			wingLen*0.49, cuttingEdgeH*0.5, 0.022,
		)

		// Vertical steel reinforcement ribs along the back of each wing.
		for _, frac := range []float64{0.20, 0.45, 0.72, 0.94} {
			sDist := frac * wingLen
			ribBase := math3d.Vec3{
				X: ux.X*float32(sDist) - uf.X*0.16,
				Y: float32(bladeH * 0.50),
				Z: float32(hingeZ) + ux.Z*float32(sDist) - uf.Z*0.16,
			}
			b.paint.addOrientedBox(
				ribBase, ux, math3d.Vec3{X: 0, Y: 1, Z: 0}, uf,
				0.022, bladeH*0.42, 0.065,
			)
		}

		// Horizontal box-channel back stiffeners (upper and lower).
		for _, hy := range []float64{0.26, 0.72} {
			chPos := math3d.Vec3{
				X: ux.X*float32(wingLen*0.50) - uf.X*0.19,
				Y: float32(hy),
				Z: float32(hingeZ) + ux.Z*float32(wingLen*0.50) - uf.Z*0.19,
			}
			b.paint.addOrientedBox(
				chPos, ux, math3d.Vec3{X: 0, Y: 1, Z: 0}, uf,
				wingLen*0.46, 0.042, 0.045,
			)
		}

		// Coiled steel trip-edge return springs (2 per wing).
		for _, frac := range []float64{0.34, 0.76} {
			sDist := frac * wingLen
			spBot := math3d.Vec3{
				X: ux.X*float32(sDist) - uf.X*0.20,
				Y: 0.14,
				Z: float32(hingeZ) + ux.Z*float32(sDist) - uf.Z*0.20,
			}
			spTop := math3d.Vec3{
				X: ux.X*float32(sDist) - uf.X*0.24,
				Y: 0.52,
				Z: float32(hingeZ) + ux.Z*float32(sDist) - uf.Z*0.24,
			}
			b.ironForged.addCoilSpring(spBot, spTop, 0.038, 0.010, 7)
		}

		// Top black rubber snow-deflector flap + steel clamping strip.
		flapCenter := math3d.Vec3{
			X: ux.X*float32(wingLen*0.50) + uf.X*0.17,
			Y: float32(bladeH + 0.065),
			Z: float32(hingeZ) + ux.Z*float32(wingLen*0.50) + uf.Z*0.17,
		}
		b.rubber.addOrientedBox(
			flapCenter, ux, mplowNorm3(math3d.Vec3{X: uf.X * 0.32, Y: 0.94, Z: uf.Z * 0.32}), uf,
			wingLen*0.48, 0.085, 0.012,
		)
		// Retainer bolts bar.
		b.ironForged.addOrientedBox(
			math3d.Vec3{
				X: ux.X*float32(wingLen*0.50) + uf.X*0.14,
				Y: float32(bladeH + 0.01),
				Z: float32(hingeZ) + ux.Z*float32(wingLen*0.50) + uf.Z*0.14,
			},
			ux, math3d.Vec3{X: 0, Y: 1, Z: 0}, uf,
			wingLen*0.48, 0.018, 0.018,
		)

		// Heavy cast-iron mushroom skid shoe grounded at y = 0 behind outer wing.
		skidDist := wingLen * 0.80
		skidX := float64(ux.X)*skidDist - float64(uf.X)*0.24
		skidZ := hingeZ + float64(ux.Z)*skidDist - float64(uf.Z)*0.24
		b.ironForged.addCylinderY(skidX, 0.0, 0.045, skidZ, 0.11, 0.085, 12)
		b.ironForged.addCylinderY(skidX, 0.045, 0.28, skidZ, 0.022, 0.022, 8)
		b.ironForged.addBox(skidX, 0.24, skidZ, 0.08, 0.08, 0.08)

		// High-visibility orange flexible blade-edge marker wand at outer top corner.
		wandDist := wingLen * 0.97
		wandX := float64(ux.X)*wandDist + float64(uf.X)*0.12
		wandZ := hingeZ + float64(ux.Z)*wandDist + float64(uf.Z)*0.12
		b.ironForged.addCylinderY(wandX, bladeH-0.02, bladeH+0.05, wandZ, 0.018, 0.018, 8)
		b.marker.addCylinderY(wandX, bladeH+0.05, bladeH+0.44, wandZ, 0.014, 0.011, 8)
		b.marker.addSphere(wandX, bladeH+0.45, wandZ, 0.019, 5, 8)

		// Record hydraulic cylinder anchor on back of wing.
		ramDist := wingLen * 0.56
		wingRamAnchor[idx] = math3d.Vec3{
			X: ux.X*float32(ramDist) - uf.X*0.22,
			Y: 0.42,
			Z: float32(hingeZ) + ux.Z*float32(ramDist) - uf.Z*0.22,
		}
		b.ironForged.addBox(
			float64(wingRamAnchor[idx].X),
			float64(wingRamAnchor[idx].Y),
			float64(wingRamAnchor[idx].Z),
			0.09, 0.09, 0.09,
		)
	}

	// 3. Heavy rear push A-frame, lift tower, and truck-mount brackets.
	rearZ := -0.78
	frameY := 0.36
	// Left and right converging A-frame push beams from rear mount to center hinge.
	for _, side := range []float64{-1, 1} {
		b.ironForged.addBeamCurve([]math3d.Vec3{
			{X: float32(side * 0.48), Y: float32(frameY), Z: float32(rearZ)},
			{X: float32(side * 0.24), Y: float32(frameY), Z: float32(0.5 * (rearZ + hingeZ - 0.14))},
			{X: float32(side * 0.06), Y: float32(frameY), Z: float32(hingeZ - 0.14)},
		}, 0.044, 0.052)
	}
	// Rear truck-mount crossbar & quick-attach clevis ears.
	b.ironForged.addBox(0, frameY, rearZ, 1.06, 0.11, 0.11)
	for _, side := range []float64{-1, 1} {
		b.ironForged.addBox(side*0.48, frameY, rearZ-0.10, 0.09, 0.16, 0.14)
		b.steelScoured.addCylinder(
			math3d.Vec3{X: float32(side*0.48 - 0.07), Y: float32(frameY), Z: float32(rearZ - 0.13)},
			math3d.Vec3{X: float32(side*0.48 + 0.07), Y: float32(frameY), Z: float32(rearZ - 0.13)},
			0.022, 0.022, 10,
		)
	}
	// Cross brace on A-frame.
	b.ironForged.addBox(0, frameY, -0.22, 0.66, 0.08, 0.08)

	// Vertical lift-arm tower & hydraulic lift cylinder behind center hinge.
	b.ironForged.addBox(0, frameY+0.34, rearZ+0.12, 0.16, 0.68, 0.14)
	// Pivoting top lift arm.
	b.ironForged.addBeamCurve([]math3d.Vec3{
		{X: 0, Y: float32(frameY + 0.64), Z: float32(rearZ + 0.12)},
		{X: 0, Y: float32(frameY + 0.66), Z: float32(hingeZ - 0.34)},
	}, 0.036, 0.042)
	// Lift chain/link connecting top lift arm to center hinge tower.
	b.steelScoured.addCylinder(
		math3d.Vec3{X: 0, Y: float32(frameY + 0.62), Z: float32(hingeZ - 0.34)},
		math3d.Vec3{X: 0, Y: 0.44, Z: float32(hingeZ - 0.16)},
		0.018, 0.018, 8,
	)
	// Compact hydraulic power-pack housing on lift tower.
	b.paint.addBox(0, frameY+0.26, rearZ+0.26, 0.24, 0.22, 0.20)

	// 4. Twin hydraulic angling pistons connecting A-frame to each wing.
	hoseBump := (b.rng.Float64() - 0.5) * 0.04
	for idx, side := range []float64{-1, 1} {
		anchorFrame := math3d.Vec3{X: float32(side * 0.34), Y: 0.42, Z: -0.34}
		anchorWing := wingRamAnchor[idx]
		mid := mplowLerp3(anchorFrame, anchorWing, 0.56)

		// Painted outer hydraulic cylinder barrel.
		b.paint.addCylinder(anchorFrame, mid, 0.046, 0.046, 12)
		// Chrome scoured-steel piston rod extending to wing bracket.
		b.steelScoured.addCylinder(mid, anchorWing, 0.026, 0.026, 10)
		// Hydraulic end-cap collar.
		b.ironForged.addSphere(float64(anchorFrame.X), float64(anchorFrame.Y), float64(anchorFrame.Z), 0.050, 5, 8)

		// Curved black rubber hydraulic hose from power-pack to cylinder.
		b.rubber.addTube([]math3d.Vec3{
			{X: float32(side * 0.10), Y: float32(frameY + 0.30), Z: float32(rearZ + 0.28)},
			{X: float32(side * 0.26), Y: float32(frameY + 0.44 + hoseBump), Z: -0.46},
			{X: anchorFrame.X, Y: anchorFrame.Y + 0.05, Z: anchorFrame.Z + 0.04},
		}, 0.014, 6)
	}
}

// ---------------------------------------------------------------------------
// Wheel & Mechanical Component Helpers
// ---------------------------------------------------------------------------

func mplowAddSpokedWheel(center math3d.Vec3, radius, width float64, spokes int, rimSub, hubSub, spokeSub *mplowSubmesh) {
	const segs = 20
	hw := width * 0.5
	innerR := radius * 0.84
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0L := math3d.Vec3{X: center.X - float32(hw), Y: center.Y + float32(radius*s0), Z: center.Z + float32(radius*c0)}
		o0R := math3d.Vec3{X: center.X + float32(hw), Y: center.Y + float32(radius*s0), Z: center.Z + float32(radius*c0)}
		o1L := math3d.Vec3{X: center.X - float32(hw), Y: center.Y + float32(radius*s1), Z: center.Z + float32(radius*c1)}
		o1R := math3d.Vec3{X: center.X + float32(hw), Y: center.Y + float32(radius*s1), Z: center.Z + float32(radius*c1)}

		i0L := math3d.Vec3{X: center.X - float32(hw), Y: center.Y + float32(innerR*s0), Z: center.Z + float32(innerR*c0)}
		i0R := math3d.Vec3{X: center.X + float32(hw), Y: center.Y + float32(innerR*s0), Z: center.Z + float32(innerR*c0)}
		i1L := math3d.Vec3{X: center.X - float32(hw), Y: center.Y + float32(innerR*s1), Z: center.Z + float32(innerR*c1)}
		i1R := math3d.Vec3{X: center.X + float32(hw), Y: center.Y + float32(innerR*s1), Z: center.Z + float32(innerR*c1)}

		// Outer tread, inner bore, and left/right rim walls.
		rimSub.addQuad(o0L, o0R, o1R, o1L)
		rimSub.addQuad(i0R, i0L, i1L, i1R)
		rimSub.addQuad(i0L, o0L, o1L, i1L)
		rimSub.addQuad(o0R, i0R, i1R, o1R)
	}

	// Center hub.
	hubSub.addCylinder(
		math3d.Vec3{X: center.X - float32(hw*1.25), Y: center.Y, Z: center.Z},
		math3d.Vec3{X: center.X + float32(hw*1.25), Y: center.Y, Z: center.Z},
		radius*0.24, radius*0.24, 10,
	)

	// Spokes.
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(spokes)
		end := math3d.Vec3{
			X: center.X,
			Y: center.Y + float32(innerR*math.Sin(ang)),
			Z: center.Z + float32(innerR*math.Cos(ang)),
		}
		spokeSub.addCylinder(center, end, radius*0.065, radius*0.055, 6)
	}
}

func mplowAddRubberWheel(center math3d.Vec3, radius, width float64, tireSub, rimSub, hubSub *mplowSubmesh) {
	hw := width * 0.5
	// Rubber tire cylinder.
	tireSub.addCylinder(
		math3d.Vec3{X: center.X - float32(hw), Y: center.Y, Z: center.Z},
		math3d.Vec3{X: center.X + float32(hw), Y: center.Y, Z: center.Z},
		radius, radius, 20,
	)
	// Painted wheel rim disc.
	rimSub.addCylinder(
		math3d.Vec3{X: center.X - float32(hw*1.06), Y: center.Y, Z: center.Z},
		math3d.Vec3{X: center.X + float32(hw*1.06), Y: center.Y, Z: center.Z},
		radius*0.58, radius*0.58, 14,
	)
	// Center axle hub.
	hubSub.addCylinder(
		math3d.Vec3{X: center.X - float32(hw*1.22), Y: center.Y, Z: center.Z},
		math3d.Vec3{X: center.X + float32(hw*1.22), Y: center.Y, Z: center.Z},
		radius*0.22, radius*0.22, 10,
	)
}

// ---------------------------------------------------------------------------
// Low-level Geometry Primitives & Math Helpers
// ---------------------------------------------------------------------------

func (s *mplowSubmesh) addCurvedPlate(grid [][]math3d.Vec3, thickness float64) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}

	// Compute smooth per-vertex offset normals from adjacent grid neighbors.
	back := make([][]math3d.Vec3, rows)
	for r := 0; r < rows; r++ {
		back[r] = make([]math3d.Vec3, cols)
		for c := 0; c < cols; c++ {
			r0 := r - 1
			if r0 < 0 {
				r0 = 0
			}
			r1 := r + 1
			if r1 >= rows {
				r1 = rows - 1
			}
			c0 := c - 1
			if c0 < 0 {
				c0 = 0
			}
			c1 := c + 1
			if c1 >= cols {
				c1 = cols - 1
			}
			du := mplowSub3(grid[r][c1], grid[r][c0])
			dv := mplowSub3(grid[r1][c], grid[r0][c])
			n := mplowNorm3(mplowCross3(du, dv))
			back[r][c] = mplowAddScaled(grid[r][c], n, -thickness)
		}
	}

	// Front and back faces.
	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			f00 := grid[r][c]
			f10 := grid[r][c+1]
			f11 := grid[r+1][c+1]
			f01 := grid[r+1][c]
			s.addQuad(f00, f10, f11, f01)

			b00 := back[r][c]
			b10 := back[r][c+1]
			b11 := back[r+1][c+1]
			b01 := back[r+1][c]
			s.addQuad(b00, b01, b11, b10)
		}
	}

	// Stitch perimeter edges so the curved plate is a closed solid.
	for c := 0; c < cols-1; c++ {
		// Bottom edge (r = 0)
		s.addQuad(back[0][c], back[0][c+1], grid[0][c+1], grid[0][c])
		// Top edge (r = rows-1)
		s.addQuad(grid[rows-1][c], grid[rows-1][c+1], back[rows-1][c+1], back[rows-1][c])
	}
	for r := 0; r < rows-1; r++ {
		// Left edge (c = 0)
		s.addQuad(grid[r][0], grid[r+1][0], back[r+1][0], back[r][0])
		// Right edge (c = cols-1)
		s.addQuad(back[r][cols-1], back[r+1][cols-1], grid[r+1][cols-1], grid[r][cols-1])
	}
}

func (s *mplowSubmesh) addBeamCurve(pts []math3d.Vec3, halfW, halfH float64) {
	if len(pts) < 2 {
		return
	}
	rings := make([][4]math3d.Vec3, len(pts))
	for i, p := range pts {
		var tan math3d.Vec3
		switch {
		case i == 0:
			tan = mplowNorm3(mplowSub3(pts[1], pts[0]))
		case i == len(pts)-1:
			tan = mplowNorm3(mplowSub3(pts[i], pts[i-1]))
		default:
			tan = mplowNorm3(mplowSub3(pts[i+1], pts[i-1]))
		}
		ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
		if math.Abs(float64(tan.Y)) > 0.92 {
			ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
		}
		right := mplowNorm3(mplowCross3(ref, tan))
		up := mplowNorm3(mplowCross3(tan, right))

		rings[i] = [4]math3d.Vec3{
			mplowAddScaled(mplowAddScaled(p, right, -halfW), up, -halfH),
			mplowAddScaled(mplowAddScaled(p, right, halfW), up, -halfH),
			mplowAddScaled(mplowAddScaled(p, right, halfW), up, halfH),
			mplowAddScaled(mplowAddScaled(p, right, -halfW), up, halfH),
		}
	}
	for i := 0; i < len(rings)-1; i++ {
		for k := 0; k < 4; k++ {
			kn := (k + 1) % 4
			s.addQuad(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k])
		}
	}
	// Start and end caps.
	s.addQuad(rings[0][3], rings[0][2], rings[0][1], rings[0][0])
	last := rings[len(rings)-1]
	s.addQuad(last[0], last[1], last[2], last[3])
}

func (s *mplowSubmesh) addTube(pts []math3d.Vec3, radius float64, sides int) {
	for i := 0; i < len(pts)-1; i++ {
		s.addCylinder(pts[i], pts[i+1], radius, radius, sides)
		if i > 0 {
			s.addSphere(float64(pts[i].X), float64(pts[i].Y), float64(pts[i].Z), radius*1.02, 4, sides)
		}
	}
}

func (s *mplowSubmesh) addCoilSpring(p0, p1 math3d.Vec3, coilR, wireR float64, turns int) {
	if turns < 2 {
		turns = 2
	}
	ax := mplowNorm3(mplowSub3(p1, p0))
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(ax.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mplowNorm3(mplowCross3(ref, ax))
	v := mplowNorm3(mplowCross3(ax, u))

	steps := turns * 8
	pts := make([]math3d.Vec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * float64(turns) * 2.0 * math.Pi
		base := mplowLerp3(p0, p1, t)
		pts[i] = mplowAddScaled(mplowAddScaled(base, u, coilR*math.Cos(ang)), v, coilR*math.Sin(ang))
	}
	for i := 0; i < len(pts)-1; i++ {
		s.addCylinder(pts[i], pts[i+1], wireR, wireR, 5)
	}
}

func (s *mplowSubmesh) addDisc(center, axis math3d.Vec3, radius, thickness float64, sides int, notched bool) {
	if sides < 8 {
		sides = 8
	}
	ax := mplowNorm3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(ax.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mplowNorm3(mplowCross3(ref, ax))
	v := mplowNorm3(mplowCross3(ax, u))

	p0 := mplowAddScaled(center, ax, -thickness*0.5)
	p1 := mplowAddScaled(center, ax, thickness*0.5)

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		r := radius
		if notched && i%2 == 1 {
			r = radius * 0.87
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = mplowAddScaled(mplowAddScaled(p0, u, r*ca), v, r*sa)
		ring1[i] = mplowAddScaled(mplowAddScaled(p1, u, r*ca), v, r*sa)
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		s.addTri(p0, ring0[in], ring0[i])
		s.addTri(p1, ring1[i], ring1[in])
	}
}

func (s *mplowSubmesh) addTri(a, b, c math3d.Vec3) {
	s.addTriUV(a, b, c,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
}

func (s *mplowSubmesh) addTriUV(a, b, c math3d.Vec3, uva, uvb, uvc math3d.Vec2) {
	ab := mplowSub3(b, a)
	ac := mplowSub3(c, a)
	n := mplowCross3(ab, ac)
	nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if nLen < 1e-10 {
		return
	}
	inv := float32(1.0 / nLen)
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, uva, uvb, uvc)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mplowSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	w := mplowDist3(a, b)
	h := mplowDist3(a, d)
	if w < 1e-5 {
		w = 1
	}
	if h < 1e-5 {
		h = 1
	}
	u := float32(w)
	v := float32(h)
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

func (s *mplowSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (s *mplowSubmesh) addOrientedBox(center, ux, uy, uz math3d.Vec3, hx, hy, hz float64) {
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

func (s *mplowSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, sides int) {
	s.addCylinder(
		math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)},
		r0, r1, sides,
	)
}

func (s *mplowSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, sides int) {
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
	u := mplowNorm3(mplowCross3(ref, ax))
	v := mplowNorm3(mplowCross3(ax, u))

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

func (s *mplowSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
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

func mplowSampleCurveY(pts []math3d.Vec3, z float64) float64 {
	if len(pts) == 0 {
		return 0
	}
	if z <= float64(pts[0].Z) {
		return float64(pts[0].Y)
	}
	for i := 0; i < len(pts)-1; i++ {
		z0, z1 := float64(pts[i].Z), float64(pts[i+1].Z)
		if z >= z0 && z <= z1 && math.Abs(z1-z0) > 1e-6 {
			t := (z - z0) / (z1 - z0)
			return float64(pts[i].Y) + t*(float64(pts[i+1].Y)-float64(pts[i].Y))
		}
	}
	return float64(pts[len(pts)-1].Y)
}

func mplowLerp3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	ft := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
	}
}

func mplowSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mplowAddScaled(p, dir math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{
		X: p.X + dir.X*f,
		Y: p.Y + dir.Y*f,
		Z: p.Z + dir.Z*f,
	}
}

func mplowCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mplowNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mplowDist3(a, b math3d.Vec3) float64 {
	dx := float64(b.X - a.X)
	dy := float64(b.Y - a.Y)
	dz := float64(b.Z - a.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mplowRound3(v float64) float64 {
	return math.Round(v*1e3) / 1e3
}

func mplowCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mplowWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshplow-*.tmp")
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
