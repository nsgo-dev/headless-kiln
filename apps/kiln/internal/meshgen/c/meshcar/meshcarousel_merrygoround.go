package meshcar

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
	mmrgdDefaultStyle = "classic"
	mmrgdDefaultBars  = 6
	mmrgdDefaultSpin  = 0.0
	mmrgdDefaultSeed  = int64(1)
)

// mmrgdCommand builds the roundabout, seated-spinner and mini-fairground styles of kiln gen mesh carousel, the models kiln gen mesh merrygoround made before it was merged into carousel.
var mmrgdCommand = &clikit.Command{
	Name:   "meshcarousel",
	Define: mmrgdDefine,
}

type mmrgdOptions struct {
	Style  string
	Radius float64
	Height float64
	Bars   int
	Spin   float64
	Seed   int64
}

type mmrgdReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	Bars      int        `json:"bars"`
	Spin      float64    `json:"spin"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmrgdResult struct {
	clikit.Result
	mmrgdReport
}

func mmrgdDefaultOptions() mmrgdOptions {
	return mmrgdOptions{
		Style:  mmrgdDefaultStyle,
		Radius: 0,
		Height: 0,
		Bars:   mmrgdDefaultBars,
		Spin:   mmrgdDefaultSpin,
		Seed:   mmrgdDefaultSeed,
	}
}

func mmrgdStyleDefaultRadius(style string) float64 {
	switch style {
	case "seated":
		return 1.65
	case "fairground":
		return 1.85
	default:
		return 1.45
	}
}

func mmrgdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mmrgdDefaultOptions()
	var (
		outPath string
		style   string
		radius  float64
		height  float64
		bars    int
		spin    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "merry-go-round `style`: classic, seated, or fairground")
	fs.Float64Var(&radius, "radius", defaults.Radius, "circular deck `radius` in meters (0 uses style default; 0.6..5.0)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 0.6..6.0)")
	fs.IntVar(&bars, "bars", defaults.Bars, "radial handrail or grab pole `count` (3..8)")
	fs.Float64Var(&spin, "spin-angle", defaults.Spin, "spinning deck rotation `angle` in degrees (-360..360)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for pie-slice color & detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh carousel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh carousel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classic", "seated", "fairground":
		default:
			return clikit.Usagef("-style must be classic, seated, or fairground, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || (radius != 0 && (radius < 0.6 || radius > 5.0)) {
			return clikit.Usagef("-radius must be 0 or in [0.6, 5.0], got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 0.6 || height > 6.0)) {
			return clikit.Usagef("-height must be 0 or in [0.6, 6.0], got %v", height)
		}
		if bars < 3 || bars > 8 {
			return clikit.Usagef("-bars must be in [3, 8], got %d", bars)
		}
		if math.IsNaN(spin) || math.IsInf(spin, 0) || spin < -360 || spin > 360 {
			return clikit.Usagef("-spin-angle must be in [-360, 360], got %v", spin)
		}

		opts := mmrgdOptions{
			Style:  style,
			Radius: radius,
			Height: height,
			Bars:   bars,
			Spin:   spin,
			Seed:   seed,
		}

		rep, err := mmrgdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmrgdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcarousel"},
			mmrgdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2fm, height=%.2fm, bars=%d, spin=%.0fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Height, rep.Bars, rep.Spin, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mmrgdMaterials struct {
	iron          *mmrgdSubmesh
	chrome        *mmrgdSubmesh
	rubber        *mmrgdSubmesh
	steelRed      *mmrgdSubmesh
	steelBlue     *mmrgdSubmesh
	steelYellow   *mmrgdSubmesh
	steelGreen    *mmrgdSubmesh
	hdpe          *mmrgdSubmesh
	timber        *mmrgdSubmesh
	brass         *mmrgdSubmesh
	canvasCream   *mmrgdSubmesh
	canvasCrimson *mmrgdSubmesh
}

func mmrgdNewMaterials() *mmrgdMaterials {
	return &mmrgdMaterials{
		iron:          &mmrgdSubmesh{},
		chrome:        &mmrgdSubmesh{},
		rubber:        &mmrgdSubmesh{},
		steelRed:      &mmrgdSubmesh{},
		steelBlue:     &mmrgdSubmesh{},
		steelYellow:   &mmrgdSubmesh{},
		steelGreen:    &mmrgdSubmesh{},
		hdpe:          &mmrgdSubmesh{},
		timber:        &mmrgdSubmesh{},
		brass:         &mmrgdSubmesh{},
		canvasCream:   &mmrgdSubmesh{},
		canvasCrimson: &mmrgdSubmesh{},
	}
}

func (m *mmrgdMaterials) allSubmeshes() []*mmrgdSubmesh {
	return []*mmrgdSubmesh{
		m.iron,
		m.chrome,
		m.rubber,
		m.steelRed,
		m.steelBlue,
		m.steelYellow,
		m.steelGreen,
		m.hdpe,
		m.timber,
		m.brass,
		m.canvasCream,
		m.canvasCrimson,
	}
}

func mmrgdBuild(opts mmrgdOptions) (*scenemodel.Built, mmrgdReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	switch style {
	case "classic", "seated", "fairground":
	default:
		return nil, mmrgdReport{}, fmt.Errorf("gen mesh carousel: unknown style %q", opts.Style)
	}
	if math.IsNaN(opts.Radius) || math.IsInf(opts.Radius, 0) || opts.Radius < 0 {
		return nil, mmrgdReport{}, errors.New("gen mesh carousel: radius must be finite and >= 0")
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mmrgdReport{}, errors.New("gen mesh carousel: height must be finite and >= 0")
	}
	if opts.Bars < 3 || opts.Bars > 8 {
		return nil, mmrgdReport{}, fmt.Errorf("gen mesh carousel: bars must be in [3, 8], got %d", opts.Bars)
	}
	if math.IsNaN(opts.Spin) || math.IsInf(opts.Spin, 0) {
		return nil, mmrgdReport{}, errors.New("gen mesh carousel: spin must be finite")
	}

	deckRadius := opts.Radius
	if deckRadius == 0 {
		deckRadius = mmrgdStyleDefaultRadius(style)
	}

	rng := mmrgdNewRNG(opts.Seed)
	baseMats := mmrgdNewMaterials()
	spinMats := mmrgdNewMaterials()

	switch style {
	case "classic":
		mmrgdBuildClassic(baseMats, spinMats, deckRadius, opts.Bars, rng)
	case "seated":
		mmrgdBuildSeated(baseMats, spinMats, deckRadius, opts.Bars, rng)
	case "fairground":
		mmrgdBuildFairground(baseMats, spinMats, deckRadius, opts.Bars, rng)
	}

	// Rotate the spinning carousel assembly around Y on top of the stationary bearing pedestal.
	if math.Abs(opts.Spin) > 1e-6 {
		rad := opts.Spin * math.Pi / 180.0
		for _, sub := range spinMats.allSubmeshes() {
			sub.rotateY(rad)
		}
	}

	baseList := baseMats.allSubmeshes()
	spinList := spinMats.allSubmeshes()
	for i := range baseList {
		baseList[i].appendSubmesh(spinList[i])
	}

	// Apply optional target overall height scaling.
	rawMin, rawMax := mmrgdComputeBounds(baseList)
	rawH := rawMax[1] - rawMin[1]
	if opts.Height > 0 && rawH > 1e-6 {
		sy := opts.Height / rawH
		if math.Abs(sy-1.0) > 1e-6 {
			for _, sub := range baseList {
				sub.scaleNonUniform(1.0, sy, 1.0)
			}
		}
	}

	// Ground cleanly onto Y=0.
	curMin, _ := mmrgdComputeBounds(baseList)
	if !math.IsInf(curMin[1], 0) && curMin[1] != 0 {
		shift := float32(-curMin[1])
		for _, sub := range baseList {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	type matEntry struct {
		sub *mmrgdSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: baseMats.iron,
			mat: scenemodel.Material{
				Name:      "merrygoround_iron",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.78,
			},
		},
		{
			sub: baseMats.chrome,
			mat: scenemodel.Material{
				Name:      "merrygoround_chrome",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.90,
			},
		},
		{
			sub: baseMats.rubber,
			mat: scenemodel.Material{
				Name:      "merrygoround_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: baseMats.steelRed,
			mat: scenemodel.Material{
				Name:      "merrygoround_steel_red",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.14, Z: 0.14, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.25,
			},
		},
		{
			sub: baseMats.steelBlue,
			mat: scenemodel.Material{
				Name:      "merrygoround_steel_blue",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.36, Z: 0.68, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.25,
			},
		},
		{
			sub: baseMats.steelYellow,
			mat: scenemodel.Material{
				Name:      "merrygoround_steel_yellow",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.12, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.22,
			},
		},
		{
			sub: baseMats.steelGreen,
			mat: scenemodel.Material{
				Name:      "merrygoround_steel_green",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.52, Z: 0.28, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.22,
			},
		},
		{
			sub: baseMats.hdpe,
			mat: scenemodel.Material{
				Name:      "merrygoround_hdpe",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.48, Z: 0.76, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.03,
			},
		},
		{
			sub: baseMats.timber,
			mat: scenemodel.Material{
				Name:      "merrygoround_timber",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.27, Z: 0.13, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.04,
			},
		},
		{
			sub: baseMats.brass,
			mat: scenemodel.Material{
				Name:      "merrygoround_brass",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.65, Z: 0.26, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			sub: baseMats.canvasCream,
			mat: scenemodel.Material{
				Name:      "merrygoround_canvas_cream",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.88, Z: 0.78, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.01,
			},
		},
		{
			sub: baseMats.canvasCrimson,
			mat: scenemodel.Material{
				Name:      "merrygoround_canvas_crimson",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.12, Z: 0.16, W: 1.0},
				Roughness: 0.80,
				Metallic:  0.01,
			},
		},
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
	nodeName := "merrygoround_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mmrgdReport{}, fmt.Errorf("gen mesh carousel: build scene graph: %w", err)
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

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mmrgdComputeBounds(baseList)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mmrgdCleanVec3(bMin)
	bMax = mmrgdCleanVec3(bMax)

	rep := mmrgdReport{
		Style:     style,
		Radius:    mmrgdRound4(deckRadius),
		Height:    mmrgdRound4(bMax[1] - bMin[1]),
		Bars:      opts.Bars,
		Spin:      opts.Spin,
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

func mmrgdWriteGLB(outPath string, opts mmrgdOptions) (mmrgdReport, error) {
	built, rep, err := mmrgdBuild(opts)
	if err != nil {
		return mmrgdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmrgdReport{}, fmt.Errorf("gen mesh carousel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmrgdReport{}, fmt.Errorf("gen mesh carousel: mkdir: %w", err)
	}
	if err := mmrgdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmrgdReport{}, fmt.Errorf("gen mesh carousel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmrgdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcarousel-*.tmp")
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

// --- Shared pedestal helper ---

// mmrgdBuildPedestal builds the stationary cast-iron central bearing pedestal
// and ground anchor flange resting at y = 0.
func mmrgdBuildPedestal(base *mmrgdMaterials, radius, deckBottomY float64) {
	baseFlangeR := math.Max(0.28, radius*0.24)
	shaftR := math.Max(0.11, radius*0.095)

	profile := []mmrgdProfPt{
		{y: 0.0, r: baseFlangeR},
		{y: 0.032, r: baseFlangeR},
		{y: 0.055, r: baseFlangeR * 0.72},
		{y: 0.085, r: shaftR * 1.35},
		{y: deckBottomY - 0.035, r: shaftR * 1.15},
		{y: deckBottomY - 0.015, r: shaftR * 1.55},
		{y: deckBottomY + 0.01, r: shaftR * 1.55},
	}
	mmrgdAddLatheY(base.iron, 0.0, profile, 24)
	// Solid bottom cap on y=0.
	mmrgdAddCylinder(base.iron, mmrgdVec3{0, 0, 0}, mmrgdVec3{0, 0.032, 0}, baseFlangeR*0.99, baseFlangeR*0.99, 24, true, false)

	// Anchor bolts around the cast-iron base flange.
	boltR := baseFlangeR * 0.84
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		bx := math.Cos(ang) * boltR
		bz := math.Sin(ang) * boltR
		mmrgdAddCylinder(base.chrome, mmrgdVec3{bx, 0.032, bz}, mmrgdVec3{bx, 0.052, bz}, 0.016, 0.016, 6, false, true)
	}
}

// --- Style 1: Classic Schoolyard Steel Spinning Roundabout ---

func mmrgdBuildClassic(base, spin *mmrgdMaterials, radius float64, bars int, rng *mmrgdRNG) {
	deckBottomY := 0.16
	deckTopY := 0.225
	mmrgdBuildPedestal(base, radius, deckBottomY)

	// Under-deck structural steel chassis ring and radial cross-beams.
	mmrgdAddCylinder(spin.iron, mmrgdVec3{0, deckBottomY - 0.02, 0}, mmrgdVec3{0, deckBottomY + 0.005, 0}, radius*0.94, radius*0.96, 36, true, true)
	for i := 0; i < bars; i++ {
		ang := 2 * math.Pi * float64(i) / float64(bars)
		p0 := mmrgdVec3{math.Cos(ang) * 0.14, deckBottomY - 0.018, math.Sin(ang) * 0.14}
		p1 := mmrgdVec3{math.Cos(ang) * (radius * 0.94), deckBottomY - 0.018, math.Sin(ang) * (radius * 0.94)}
		mmrgdAddBoxBetween(spin.iron, p0, p1, 0.045, 0.032)
	}

	// Pie-slice painted steel deck quadrants (4 alternating bright playground colors, seed-rotated).
	palette := []*mmrgdSubmesh{spin.steelRed, spin.steelBlue, spin.steelYellow, spin.steelGreen}
	colorOffset := int(rng.nextU64() % uint64(len(palette)))
	slices := bars
	if slices < 4 {
		slices = 4
	}
	sliceStep := 2 * math.Pi / float64(slices)
	innerHubR := math.Max(0.16, radius*0.13)
	outerDeckR := radius - 0.032

	for i := 0; i < slices; i++ {
		a0 := float64(i) * sliceStep
		a1 := float64(i+1) * sliceStep
		sub := palette[(i+colorOffset)%len(palette)]
		mmrgdAddPieSector(sub, innerHubR, outerDeckR, deckBottomY, deckTopY, a0+0.006, a1-0.006, 8)

		// Non-slip rubberized radial tread strips near perimeter of each slice.
		midA := 0.5 * (a0 + a1)
		treadSpan := sliceStep * 0.56
		mmrgdAddPieSector(spin.rubber, outerDeckR*0.62, outerDeckR*0.88, deckTopY, deckTopY+0.009, midA-treadSpan*0.5, midA+treadSpan*0.5, 4)
		mmrgdAddPieSector(spin.rubber, outerDeckR*0.30, outerDeckR*0.48, deckTopY, deckTopY+0.009, midA-treadSpan*0.35, midA+treadSpan*0.35, 3)
	}

	// Raised steel divider seams between pie slices.
	for i := 0; i < slices; i++ {
		ang := float64(i) * sliceStep
		p0 := mmrgdVec3{math.Cos(ang) * innerHubR, deckTopY + 0.004, math.Sin(ang) * innerHubR}
		p1 := mmrgdVec3{math.Cos(ang) * outerDeckR, deckTopY + 0.004, math.Sin(ang) * outerDeckR}
		mmrgdAddBoxBetween(spin.chrome, p0, p1, 0.016, 0.010)
	}

	// Heavy rubberized perimeter bumper rim wrapping the steel deck edge.
	mmrgdAddTorus(spin.rubber, 0.5*(deckBottomY+deckTopY), radius-0.018, 0.038, 48, 12)

	// Central bearing cap column & bolted collar on top of the deck.
	hubTopY := deckTopY + 0.56
	hubProfile := []mmrgdProfPt{
		{y: deckTopY, r: innerHubR * 1.08},
		{y: deckTopY + 0.035, r: innerHubR * 1.02},
		{y: deckTopY + 0.06, r: innerHubR * 0.62},
		{y: hubTopY - 0.06, r: innerHubR * 0.55},
		{y: hubTopY - 0.02, r: innerHubR * 0.72},
		{y: hubTopY, r: innerHubR * 0.68},
	}
	mmrgdAddLatheY(spin.iron, 0.0, hubProfile, 24)
	mmrgdAddSphere(spin.steelRed, mmrgdVec3{0, hubTopY, 0}, innerHubR*0.66, 20, 10, hubTopY-0.01)

	// Center collar bolts.
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		bx := math.Cos(ang) * innerHubR * 0.84
		bz := math.Sin(ang) * innerHubR * 0.84
		mmrgdAddCylinder(spin.chrome, mmrgdVec3{bx, deckTopY + 0.035, bz}, mmrgdVec3{bx, deckTopY + 0.052, bz}, 0.012, 0.012, 6, false, true)
	}

	// Central brushed-chrome grab ring mounted around the upper hub.
	centerRingR := math.Max(0.28, radius*0.24)
	centerRingY := deckTopY + 0.52
	mmrgdAddTorus(spin.chrome, centerRingY, centerRingR, 0.020, 32, 10)

	// Radial curved tubular safety handrails (classic schoolyard swept-arch dividers).
	handrailHeight := math.Max(0.76, radius*0.54)
	railTopY := deckTopY + handrailHeight
	tubeR := 0.021
	outerFootR := radius * 0.87
	innerJoinR := centerRingR

	for i := 0; i < bars; i++ {
		ang := 2 * math.Pi * float64(i) / float64(bars)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Swept arch path from center hub collar -> rises up -> arcs outward -> drops to deck socket.
		pts := make([]mmrgdVec3, 0, 14)
		pts = append(pts, mmrgdVec3{ca * (innerHubR * 0.52), centerRingY, sa * (innerHubR * 0.52)})
		pts = append(pts, mmrgdVec3{ca * innerJoinR, centerRingY, sa * innerJoinR})
		pts = append(pts, mmrgdVec3{ca * (innerJoinR + (outerFootR-innerJoinR)*0.15), railTopY * 0.94, sa * (innerJoinR + (outerFootR-innerJoinR)*0.15)})
		pts = append(pts, mmrgdVec3{ca * (innerJoinR + (outerFootR-innerJoinR)*0.40), railTopY, sa * (innerJoinR + (outerFootR-innerJoinR)*0.40)})
		pts = append(pts, mmrgdVec3{ca * (innerJoinR + (outerFootR-innerJoinR)*0.68), railTopY * 0.98, sa * (innerJoinR + (outerFootR-innerJoinR)*0.68)})
		pts = append(pts, mmrgdVec3{ca * (outerFootR * 0.95), railTopY * 0.84, sa * (outerFootR * 0.95)})
		pts = append(pts, mmrgdVec3{ca * outerFootR, deckTopY + handrailHeight*0.55, sa * outerFootR})
		pts = append(pts, mmrgdVec3{ca * outerFootR, deckTopY, sa * outerFootR})
		mmrgdAddTube(spin.chrome, pts, tubeR, 10, false)

		// Secondary lower horizontal brace bar linking outer leg to mid-deck stanchion.
		midFootR := radius * 0.48
		braceY := deckTopY + handrailHeight*0.44
		mmrgdAddCylinder(spin.chrome, mmrgdVec3{ca * midFootR, deckTopY, sa * midFootR}, mmrgdVec3{ca * midFootR, railTopY * 0.96, sa * midFootR}, tubeR*0.82, tubeR*0.82, 10, false, true)
		mmrgdAddCylinder(spin.chrome, mmrgdVec3{ca * midFootR, braceY, sa * midFootR}, mmrgdVec3{ca * outerFootR, braceY, sa * outerFootR}, tubeR*0.78, tubeR*0.78, 10, true, true)

		// Flanged deck mounting sockets for outer and mid handrail posts.
		mmrgdAddCylinder(spin.iron, mmrgdVec3{ca * outerFootR, deckTopY, sa * outerFootR}, mmrgdVec3{ca * outerFootR, deckTopY + 0.036, sa * outerFootR}, 0.044, 0.032, 12, false, true)
		mmrgdAddCylinder(spin.iron, mmrgdVec3{ca * midFootR, deckTopY, sa * midFootR}, mmrgdVec3{ca * midFootR, deckTopY + 0.032, sa * midFootR}, 0.038, 0.028, 12, false, true)
	}
}

// --- Style 2: Park Playground Inclusive Seated Spinner ---

func mmrgdBuildSeated(base, spin *mmrgdMaterials, radius float64, bars int, rng *mmrgdRNG) {
	// Low-profile inclusive deck close to ground level with beveled curb ring.
	deckBottomY := 0.075
	deckTopY := 0.135
	mmrgdBuildPedestal(base, radius*0.92, deckBottomY)

	// Ground-level stationary concrete/iron safety surround ring (flush bevel).
	mmrgdAddPieSector(base.iron, radius+0.025, radius+0.095, 0.0, 0.065, 0, 2*math.Pi, 48)

	// Main spinning non-slip rubberized deck disc.
	mmrgdAddCylinder(spin.iron, mmrgdVec3{0, deckBottomY, 0}, mmrgdVec3{0, deckTopY - 0.015, 0}, radius, radius, 48, true, true)
	mmrgdAddCylinder(spin.rubber, mmrgdVec3{0, deckTopY - 0.015, 0}, mmrgdVec3{0, deckTopY, 0}, radius-0.02, radius-0.02, 48, false, true)

	// High-visibility safety yellow perimeter trim ring.
	mmrgdAddTorus(spin.steelYellow, deckTopY-0.012, radius-0.015, 0.024, 48, 10)

	// Recessed concentric anti-slip grip rings on the deck.
	for _, frac := range []float64{0.34, 0.56, 0.78} {
		mmrgdAddTorus(spin.iron, deckTopY+0.002, radius*frac, 0.007, 40, 6)
	}

	// Central steering wheel hub column.
	colTopY := deckTopY + 0.78
	colR := math.Max(0.065, radius*0.048)
	colProfile := []mmrgdProfPt{
		{y: deckTopY, r: colR * 2.1},
		{y: deckTopY + 0.05, r: colR * 1.4},
		{y: colTopY - 0.12, r: colR},
		{y: colTopY, r: colR * 1.25},
	}
	mmrgdAddLatheY(spin.iron, 0.0, colProfile, 20)

	// Central spoked grab steering wheel.
	wheelR := math.Max(0.28, radius*0.21)
	wheelY := colTopY - 0.02
	mmrgdAddTorus(spin.steelYellow, wheelY, wheelR, 0.022, 32, 10)
	mmrgdAddSphere(spin.steelRed, mmrgdVec3{0, colTopY + 0.02, 0}, colR*1.35, 18, 10, colTopY-0.02)

	spokeCount := 4
	if bars >= 6 {
		spokeCount = 5
	}
	for i := 0; i < spokeCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(spokeCount)
		p0 := mmrgdVec3{math.Cos(ang) * colR, wheelY - 0.04, math.Sin(ang) * colR}
		p1 := mmrgdVec3{math.Cos(ang) * wheelR, wheelY, math.Sin(ang) * wheelR}
		mmrgdAddCylinder(spin.chrome, p0, p1, 0.015, 0.015, 10, true, true)
	}

	// Molded curved HDPE perimeter bench segments with wheelchair entry gaps.
	// Place bench segments across alternating or grouped bays so at least one wide entry gap stays open.
	bayStep := 2 * math.Pi / float64(bars)
	benchSeatY := deckTopY + 0.36
	benchInnerR := radius * 0.64
	benchOuterR := radius * 0.93
	backHeight := 0.34
	gapBay := int(rng.nextU64() % uint64(bars))

	for i := 0; i < bars; i++ {
		// Leave one wide inclusive wheelchair access bay open (and opposite bay if bars >= 6).
		if i == gapBay || (bars >= 6 && i == (gapBay+bars/2)%bars) {
			continue
		}
		a0 := float64(i)*bayStep + 0.08
		a1 := float64(i+1)*bayStep - 0.08
		if a1 <= a0+0.12 {
			continue
		}

		// Curved HDPE seat pan.
		mmrgdAddPieSector(spin.hdpe, benchInnerR, benchOuterR, benchSeatY-0.042, benchSeatY, a0, a1, 10)
		// Rounded front bullnose lip along inner edge of bench.
		mmrgdAddArcTube(spin.hdpe, benchInnerR, benchSeatY-0.021, a0, a1, 0.022, 10, 8)
		// Curved HDPE contoured backrest.
		mmrgdAddPieSector(spin.hdpe, benchOuterR-0.055, benchOuterR, benchSeatY, benchSeatY+backHeight, a0, a1, 10)
		mmrgdAddArcTube(spin.steelYellow, benchOuterR-0.027, benchSeatY+backHeight, a0, a1, 0.026, 10, 8)

		// Steel support stanchions under each bench end.
		for _, legA := range []float64{a0 + 0.08, a1 - 0.08} {
			ca, sa := math.Cos(legA), math.Sin(legA)
			legR := 0.5 * (benchInnerR + benchOuterR)
			mmrgdAddCylinder(spin.iron, mmrgdVec3{ca * legR, deckTopY, sa * legR}, mmrgdVec3{ca * legR, benchSeatY - 0.04, sa * legR}, 0.024, 0.024, 10, true, true)
			mmrgdAddCylinder(spin.iron, mmrgdVec3{ca * legR, deckTopY, sa * legR}, mmrgdVec3{ca * legR, deckTopY + 0.025, sa * legR}, 0.045, 0.036, 10, false, true)
		}
	}

	// Overhead spider dome arched safety bars converging at a central apex cap.
	domeHeight := deckTopY + math.Max(1.48, radius*0.95)
	apexR := 0.14
	for i := 0; i < bars; i++ {
		ang := float64(i) * bayStep
		ca, sa := math.Cos(ang), math.Sin(ang)
		footR := radius * 0.92

		pts := make([]mmrgdVec3, 0, 12)
		const steps = 10
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			// Quarter-ellipse dome curve from outer perimeter deck up to central apex.
			arcAng := t * (math.Pi * 0.5)
			r := apexR + (footR-apexR)*math.Cos(arcAng)
			y := deckTopY + (domeHeight-deckTopY)*math.Sin(arcAng)
			pts = append(pts, mmrgdVec3{ca * r, y, sa * r})
		}
		mmrgdAddTube(spin.chrome, pts, 0.022, 10, false)

		// Base socket at deck perimeter.
		mmrgdAddCylinder(spin.iron, mmrgdVec3{ca * footR, deckTopY, sa * footR}, mmrgdVec3{ca * footR, deckTopY + 0.045, sa * footR}, 0.048, 0.034, 12, false, true)

		// Horizontal perimeter grab handle bar between posts along open access bays.
		if i == gapBay || (bars >= 6 && i == (gapBay+bars/2)%bars) {
			nextA := float64(i+1) * bayStep
			mmrgdAddArcTube(spin.chrome, footR*0.97, deckTopY+0.72, ang, nextA, 0.018, 10, 8)
		}
	}

	// Overhead apex cap and horizontal ring bracing the spider dome.
	mmrgdAddTorus(spin.steelRed, domeHeight-0.02, apexR, 0.024, 24, 10)
	mmrgdAddSphere(spin.steelYellow, mmrgdVec3{0, domeHeight, 0}, apexR*0.85, 20, 10, domeHeight-0.05)
	midRingT := 0.65 * (math.Pi * 0.5)
	midRingR := apexR + (radius*0.92-apexR)*math.Cos(midRingT)
	midRingY := deckTopY + (domeHeight-deckTopY)*math.Sin(midRingT)
	mmrgdAddTorus(spin.chrome, midRingY, midRingR, 0.016, 36, 8)
}

// --- Style 3: Vintage Fairground Mini-Carousel Platform ---

func mmrgdBuildFairground(base, spin *mmrgdMaterials, radius float64, bars int, rng *mmrgdRNG) {
	deckBottomY := 0.20
	deckTopY := 0.30
	mmrgdBuildPedestal(base, radius*0.95, deckBottomY)

	// Stepped decorative cast-iron apron & under-deck skirt.
	mmrgdAddCylinder(spin.iron, mmrgdVec3{0, deckBottomY - 0.03, 0}, mmrgdVec3{0, deckBottomY + 0.02, 0}, radius*0.96, radius*0.98, 48, true, true)
	mmrgdAddCylinder(spin.steelRed, mmrgdVec3{0, deckBottomY + 0.02, 0}, mmrgdVec3{0, deckTopY - 0.015, 0}, radius, radius, 48, false, true)

	// Brass perimeter molding rings around the timber deck edge.
	mmrgdAddTorus(spin.brass, deckTopY-0.008, radius-0.004, 0.018, 48, 10)
	mmrgdAddTorus(spin.brass, deckBottomY+0.022, radius-0.008, 0.014, 48, 8)

	// Radial varnished timber plank decking.
	plankCount := bars * 3
	if plankCount < 16 {
		plankCount = 16
	}
	plankStep := 2 * math.Pi / float64(plankCount)
	innerColR := math.Max(0.20, radius*0.14)
	for i := 0; i < plankCount; i++ {
		a0 := float64(i)*plankStep + 0.005
		a1 := float64(i+1)*plankStep - 0.005
		mmrgdAddPieSector(spin.timber, innerColR, radius-0.025, deckTopY-0.022, deckTopY, a0, a1, 3)
	}
	// Recessed dark caulking/backing disc under timber seams.
	mmrgdAddCylinder(spin.iron, mmrgdVec3{0, deckTopY - 0.024, 0}, mmrgdVec3{0, deckTopY - 0.004, 0}, radius-0.022, radius-0.022, 48, false, true)

	// Turned ornamental center column rising to the canopy hub.
	eaveY := deckTopY + math.Max(1.92, radius*1.08)
	peakY := eaveY + math.Max(0.58, radius*0.34)
	colProfile := []mmrgdProfPt{
		{y: deckTopY, r: innerColR * 1.15},
		{y: deckTopY + 0.06, r: innerColR * 1.05},
		{y: deckTopY + 0.14, r: innerColR * 0.72},
		{y: deckTopY + 0.24, r: innerColR * 0.88},
		{y: deckTopY + 0.34, r: innerColR * 0.68},
		{y: eaveY - 0.35, r: innerColR * 0.62},
		{y: eaveY - 0.22, r: innerColR * 0.86},
		{y: eaveY - 0.10, r: innerColR * 0.70},
		{y: eaveY + 0.06, r: innerColR * 0.92},
	}
	mmrgdAddLatheY(spin.steelRed, 0.0, colProfile, 24)

	// Ornamental brass collar rings along the turned center column.
	for _, cy := range []float64{deckTopY + 0.06, deckTopY + 0.24, deckTopY + 0.95, eaveY - 0.22} {
		mmrgdAddTorus(spin.brass, cy, innerColR*0.86, 0.018, 24, 8)
	}

	// Ornamental brass grab poles from deck to canopy eaves + perimeter timber bench seats.
	poleR := radius * 0.82
	bayStep := 2 * math.Pi / float64(bars)
	benchSeatY := deckTopY + 0.42
	benchSkip := int(rng.nextU64() % uint64(bars))

	for i := 0; i < bars; i++ {
		ang := float64(i) * bayStep
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Vertical brass pole with decorative top and bottom collars.
		mmrgdAddCylinder(spin.brass, mmrgdVec3{ca * poleR, deckTopY, sa * poleR}, mmrgdVec3{ca * poleR, eaveY + 0.02, sa * poleR}, 0.022, 0.022, 12, false, true)
		mmrgdAddCylinder(spin.brass, mmrgdVec3{ca * poleR, deckTopY, sa * poleR}, mmrgdVec3{ca * poleR, deckTopY + 0.055, sa * poleR}, 0.048, 0.032, 12, false, true)
		mmrgdAddSphere(spin.brass, mmrgdVec3{ca * poleR, deckTopY + 0.92, sa * poleR}, 0.032, 12, 8, -1e9)
		mmrgdAddSphere(spin.brass, mmrgdVec3{ca * poleR, eaveY - 0.04, sa * poleR}, 0.034, 12, 8, -1e9)

		// Radial canopy structural rib from center column to outer eave.
		mmrgdAddCylinder(spin.iron, mmrgdVec3{ca * innerColR * 0.7, eaveY - 0.02, sa * innerColR * 0.7}, mmrgdVec3{ca * (radius * 1.04), eaveY - 0.02, sa * (radius * 1.04)}, 0.016, 0.014, 8, true, true)

		// Curved perimeter timber bench seats in alternating bays (leave entry gap).
		if i != benchSkip && i != (benchSkip+bars/2)%bars {
			a0 := ang + 0.10
			a1 := ang + bayStep - 0.10
			if a1 > a0+0.14 {
				bIn := radius * 0.56
				bOut := radius * 0.80
				mmrgdAddPieSector(spin.timber, bIn, bOut, benchSeatY-0.038, benchSeatY, a0, a1, 8)
				mmrgdAddPieSector(spin.timber, bOut-0.042, bOut, benchSeatY, benchSeatY+0.30, a0, a1, 8)
				mmrgdAddArcTube(spin.brass, bOut-0.021, benchSeatY+0.305, a0, a1, 0.016, 8, 8)

				for _, legA := range []float64{a0 + 0.06, a1 - 0.06} {
					lca, lsa := math.Cos(legA), math.Sin(legA)
					lr := 0.5 * (bIn + bOut)
					mmrgdAddCylinder(spin.iron, mmrgdVec3{lca * lr, deckTopY, lsa * lr}, mmrgdVec3{lca * lr, benchSeatY - 0.035, lsa * lr}, 0.020, 0.020, 8, true, true)
				}
			}
		}
	}

	// Scalloped alternating-stripe canvas umbrella canopy (crimson & cream).
	canopyR := radius * 1.08
	panelCount := bars * 2
	if panelCount < 8 {
		panelCount = 8
	}
	mmrgdAddScallopedCanopy(spin.canvasCrimson, spin.canvasCream, canopyR, eaveY, peakY, panelCount)

	// Brass eave trim ring and ornamental finial spire atop the canopy peak.
	mmrgdAddTorus(spin.brass, eaveY, canopyR-0.012, 0.018, 48, 8)
	finialProfile := []mmrgdProfPt{
		{y: peakY - 0.02, r: 0.11},
		{y: peakY + 0.04, r: 0.085},
		{y: peakY + 0.10, r: 0.045},
		{y: peakY + 0.16, r: 0.072},
		{y: peakY + 0.22, r: 0.038},
		{y: peakY + 0.34, r: 0.010},
		{y: peakY + 0.36, r: 0.001},
	}
	mmrgdAddLatheY(spin.brass, 0.0, finialProfile, 16)
}

// --- Submesh & Vector Math ---

type mmrgdVec3 struct {
	x, y, z float64
}

func mmrgdAdd(a, b mmrgdVec3) mmrgdVec3 { return mmrgdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mmrgdSub(a, b mmrgdVec3) mmrgdVec3 { return mmrgdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mmrgdScale(a mmrgdVec3, s float64) mmrgdVec3 {
	return mmrgdVec3{a.x * s, a.y * s, a.z * s}
}
func mmrgdDot(a, b mmrgdVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mmrgdCross(a, b mmrgdVec3) mmrgdVec3 {
	return mmrgdVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mmrgdLen(a mmrgdVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mmrgdUnit(a mmrgdVec3) mmrgdVec3 {
	l := mmrgdLen(a)
	if l < 1e-12 {
		return mmrgdVec3{0, 1, 0}
	}
	return mmrgdScale(a, 1.0/l)
}

func mmrgdOrthoBasis(axis mmrgdVec3) (mmrgdVec3, mmrgdVec3) {
	ref := mmrgdVec3{0, 1, 0}
	if math.Abs(mmrgdDot(axis, ref)) > 0.92 {
		ref = mmrgdVec3{1, 0, 0}
	}
	u := mmrgdUnit(mmrgdCross(ref, axis))
	v := mmrgdUnit(mmrgdCross(axis, u))
	return u, v
}

type mmrgdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmrgdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mmrgdUnit(mmrgdVec3{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mmrgdSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mmrgdSubmesh) appendSubmesh(other *mmrgdSubmesh) {
	if len(other.positions) == 0 || len(other.indices) == 0 {
		return
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, other.positions...)
	s.normals = append(s.normals, other.normals...)
	s.uvs = append(s.uvs, other.uvs...)
	for _, idx := range other.indices {
		s.indices = append(s.indices, base+idx)
	}
}

func (s *mmrgdSubmesh) rotateY(rad float64) {
	c := math.Cos(rad)
	sn := math.Sin(rad)
	for i := range s.positions {
		p := s.positions[i]
		x := float64(p.X)*c + float64(p.Z)*sn
		z := -float64(p.X)*sn + float64(p.Z)*c
		s.positions[i].X = float32(x)
		s.positions[i].Z = float32(z)

		n := s.normals[i]
		nx := float64(n.X)*c + float64(n.Z)*sn
		nz := -float64(n.X)*sn + float64(n.Z)*c
		nn := mmrgdUnit(mmrgdVec3{nx, float64(n.Y), nz})
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

func (s *mmrgdSubmesh) scaleNonUniform(sx, sy, sz float64) {
	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

		n := mmrgdUnit(mmrgdVec3{
			float64(s.normals[i].X) * invX,
			float64(s.normals[i].Y) * invY,
			float64(s.normals[i].Z) * invZ,
		})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

// --- Geometry Primitives ---

// mmrgdAddQuad adds a flat quad with automatic outward CCW winding matching normal n.
func mmrgdAddQuad(sub *mmrgdSubmesh, p0, p1, p2, p3, n mmrgdVec3, u0, v0, u1, v1 float64) {
	n = mmrgdUnit(n)
	cross := mmrgdCross(mmrgdSub(p1, p0), mmrgdSub(p2, p0))
	i0 := sub.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	i1 := sub.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	i2 := sub.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	i3 := sub.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	if mmrgdDot(cross, n) >= 0 {
		sub.addTri(i0, i1, i2)
		sub.addTri(i0, i2, i3)
	} else {
		sub.addTri(i0, i2, i1)
		sub.addTri(i0, i3, i2)
	}
}

func mmrgdAddBoxBetween(sub *mmrgdSubmesh, p0, p1 mmrgdVec3, width, height float64) {
	d := mmrgdSub(p1, p0)
	l := mmrgdLen(d)
	if l < 1e-6 || width <= 0 || height <= 0 {
		return
	}
	fwd := mmrgdScale(d, 1.0/l)
	up := mmrgdVec3{0, 1, 0}
	if math.Abs(mmrgdDot(fwd, up)) > 0.95 {
		up = mmrgdVec3{1, 0, 0}
	}
	right := mmrgdUnit(mmrgdCross(fwd, up))
	up = mmrgdUnit(mmrgdCross(right, fwd))

	hw := width * 0.5
	hh := height * 0.5
	pt := func(base mmrgdVec3, sx, sy float64) mmrgdVec3 {
		return mmrgdAdd(base, mmrgdAdd(mmrgdScale(right, sx), mmrgdScale(up, sy)))
	}

	b0 := pt(p0, -hw, -hh)
	b1 := pt(p0, hw, -hh)
	b2 := pt(p0, hw, hh)
	b3 := pt(p0, -hw, hh)
	t0 := pt(p1, -hw, -hh)
	t1 := pt(p1, hw, -hh)
	t2 := pt(p1, hw, hh)
	t3 := pt(p1, -hw, hh)

	mmrgdAddQuad(sub, b3, b2, t2, t3, up, 0, 0, 1, l)
	mmrgdAddQuad(sub, b0, t0, t1, b1, mmrgdScale(up, -1), 0, 0, 1, l)
	mmrgdAddQuad(sub, b1, t1, t2, b2, right, 0, 0, l, 1)
	mmrgdAddQuad(sub, b0, b3, t3, t0, mmrgdScale(right, -1), 0, 0, 1, l)
	mmrgdAddQuad(sub, b0, b1, b2, b3, mmrgdScale(fwd, -1), 0, 0, 1, 1)
	mmrgdAddQuad(sub, t0, t3, t2, t1, fwd, 0, 0, 1, 1)
}

func mmrgdAddCylinder(sub *mmrgdSubmesh, p0, p1 mmrgdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := mmrgdSub(p1, p0)
	l := mmrgdLen(d)
	if l < 1e-6 || segs < 3 {
		return
	}
	axis := mmrgdUnit(d)
	u, v := mmrgdOrthoBasis(axis)
	slope := (r0 - r1) / l

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmrgdAdd(mmrgdScale(u, ca), mmrgdScale(v, sa))
		n := mmrgdUnit(mmrgdAdd(rad, mmrgdScale(axis, slope)))

		q0 := mmrgdAdd(p0, mmrgdScale(rad, r0))
		q1 := mmrgdAdd(p1, mmrgdScale(rad, r1))
		ring0[i] = sub.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = sub.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, l)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mmrgdScale(axis, -1)
		ci := sub.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmrgdAdd(mmrgdScale(u, ca), mmrgdScale(v, sa))
			q := mmrgdAdd(p0, mmrgdScale(rad, r0))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i+1], rim[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		ci := sub.addVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmrgdAdd(mmrgdScale(u, ca), mmrgdScale(v, sa))
			q := mmrgdAdd(p1, mmrgdScale(rad, r1))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i], rim[i+1])
		}
	}
}

// mmrgdAddPieSector builds an extruded annular sector (rIn..rOut, y0..y1, ang0..ang1).
func mmrgdAddPieSector(sub *mmrgdSubmesh, rIn, rOut, y0, y1, ang0, ang1 float64, segs int) {
	if segs < 1 || rOut <= rIn+1e-6 || y1 <= y0+1e-6 || ang1 <= ang0+1e-6 {
		return
	}
	fullCircle := math.Abs((ang1-ang0)-2*math.Pi) < 1e-4

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := ang0 + (ang1-ang0)*t0
		a1 := ang0 + (ang1-ang0)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0Top := mmrgdVec3{c0 * rIn, y1, s0 * rIn}
		in1Top := mmrgdVec3{c1 * rIn, y1, s1 * rIn}
		out0Top := mmrgdVec3{c0 * rOut, y1, s0 * rOut}
		out1Top := mmrgdVec3{c1 * rOut, y1, s1 * rOut}

		in0Bot := mmrgdVec3{c0 * rIn, y0, s0 * rIn}
		in1Bot := mmrgdVec3{c1 * rIn, y0, s1 * rIn}
		out0Bot := mmrgdVec3{c0 * rOut, y0, s0 * rOut}
		out1Bot := mmrgdVec3{c1 * rOut, y0, s1 * rOut}

		// Top and bottom annular surfaces.
		mmrgdAddQuad(sub, in0Top, out0Top, out1Top, in1Top, mmrgdVec3{0, 1, 0}, t0, 0, t1, 1)
		mmrgdAddQuad(sub, in0Bot, in1Bot, out1Bot, out0Bot, mmrgdVec3{0, -1, 0}, t0, 0, t1, 1)

		// Outer and inner curved walls.
		midA := 0.5 * (a0 + a1)
		outN := mmrgdVec3{math.Cos(midA), 0, math.Sin(midA)}
		mmrgdAddQuad(sub, out0Bot, out1Bot, out1Top, out0Top, outN, t0, 0, t1, 1)
		if rIn > 1e-5 {
			inN := mmrgdScale(outN, -1)
			mmrgdAddQuad(sub, in0Bot, in0Top, in1Top, in1Bot, inN, t0, 0, t1, 1)
		}
	}

	// Radial end caps if not a full circle.
	if !fullCircle {
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)
		n0 := mmrgdVec3{s0, 0, -c0}
		n1 := mmrgdVec3{-s1, 0, c1}

		mmrgdAddQuad(sub,
			mmrgdVec3{c0 * rIn, y0, s0 * rIn},
			mmrgdVec3{c0 * rOut, y0, s0 * rOut},
			mmrgdVec3{c0 * rOut, y1, s0 * rOut},
			mmrgdVec3{c0 * rIn, y1, s0 * rIn},
			n0, 0, 0, 1, 1)
		mmrgdAddQuad(sub,
			mmrgdVec3{c1 * rIn, y0, s1 * rIn},
			mmrgdVec3{c1 * rIn, y1, s1 * rIn},
			mmrgdVec3{c1 * rOut, y1, s1 * rOut},
			mmrgdVec3{c1 * rOut, y0, s1 * rOut},
			n1, 0, 0, 1, 1)
	}
}

func mmrgdAddTorus(sub *mmrgdSubmesh, centerY, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 0 || minorR <= 0 || majSegs < 6 || minSegs < 4 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := 2 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := 2 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := r * ct
			py := centerY + minorR*sp
			pz := r * st
			nx := cp * ct
			ny := sp
			nz := cp * st
			grid[i][j] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
}

func mmrgdAddArcTube(sub *mmrgdSubmesh, majorR, centerY, ang0, ang1, tubeR float64, arcSegs, tubeSegs int) {
	if arcSegs < 2 || tubeR <= 0 || ang1 <= ang0+1e-6 {
		return
	}
	pts := make([]mmrgdVec3, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		a := ang0 + (ang1-ang0)*t
		pts[i] = mmrgdVec3{math.Cos(a) * majorR, centerY, math.Sin(a) * majorR}
	}
	mmrgdAddTube(sub, pts, tubeR, tubeSegs, false)
	mmrgdAddSphere(sub, pts[0], tubeR*0.98, 8, 6, -1e9)
	mmrgdAddSphere(sub, pts[len(pts)-1], tubeR*0.98, 8, 6, -1e9)
}

func mmrgdAddScallopedCanopy(subA, subB *mmrgdSubmesh, radius, eaveY, peakY float64, panels int) {
	if panels < 4 || radius <= 0 || peakY <= eaveY {
		return
	}
	step := 2 * math.Pi / float64(panels)
	const radialRings = 5
	thickness := 0.018
	valanceDrop := 0.16

	for p := 0; p < panels; p++ {
		sub := subA
		if p%2 == 1 {
			sub = subB
		}
		a0 := float64(p) * step
		a1 := float64(p+1) * step
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		// Conical roof wedge with gentle vintage tent drape sag.
		for r := 0; r < radialRings; r++ {
			t0 := float64(r) / float64(radialRings)
			t1 := float64(r+1) / float64(radialRings)
			rad0 := radius * t0
			rad1 := radius * t1
			sag0 := -0.055 * math.Sin(math.Pi*t0)
			sag1 := -0.055 * math.Sin(math.Pi*t1)
			y0 := peakY + (eaveY-peakY)*t0 + sag0
			y1 := peakY + (eaveY-peakY)*t1 + sag1

			p00 := mmrgdVec3{c0 * rad0, y0, s0 * rad0}
			p01 := mmrgdVec3{c1 * rad0, y0, s1 * rad0}
			p10 := mmrgdVec3{c0 * rad1, y1, s0 * rad1}
			p11 := mmrgdVec3{c1 * rad1, y1, s1 * rad1}

			slopeVec := mmrgdVec3{cm * (rad1 - rad0), y1 - y0, sm * (rad1 - rad0)}
			tanVec := mmrgdVec3{-sm, 0, cm}
			upN := mmrgdUnit(mmrgdCross(tanVec, slopeVec))
			if upN.y < 0 {
				upN = mmrgdScale(upN, -1)
			}
			downN := mmrgdScale(upN, -1)

			// Upper canvas face.
			mmrgdAddQuad(sub, p00, p01, p11, p10, upN, 0, t0, 1, t1)
			// Underside canvas face so looking up from deck shows solid canopy.
			u00 := mmrgdAdd(p00, mmrgdScale(downN, thickness))
			u01 := mmrgdAdd(p01, mmrgdScale(downN, thickness))
			u10 := mmrgdAdd(p10, mmrgdScale(downN, thickness))
			u11 := mmrgdAdd(p11, mmrgdScale(downN, thickness))
			mmrgdAddQuad(sub, u00, u10, u11, u01, downN, 0, t0, 1, t1)
		}

		// Hanging scalloped valance tab around the eave edge (3-segment rounded scallop).
		const scSegs = 4
		for s := 0; s < scSegs; s++ {
			u0 := float64(s) / float64(scSegs)
			u1 := float64(s+1) / float64(scSegs)
			sa0 := a0 + (a1-a0)*u0
			sa1 := a0 + (a1-a0)*u1
			drop0 := valanceDrop * (0.45 + 0.55*math.Sin(math.Pi*u0))
			drop1 := valanceDrop * (0.45 + 0.55*math.Sin(math.Pi*u1))

			ca0, sna0 := math.Cos(sa0), math.Sin(sa0)
			ca1, sna1 := math.Cos(sa1), math.Sin(sa1)
			outN := mmrgdUnit(mmrgdVec3{ca0 + ca1, 0, sna0 + sna1})
			inN := mmrgdScale(outN, -1)

			top0 := mmrgdVec3{ca0 * radius, eaveY, sna0 * radius}
			top1 := mmrgdVec3{ca1 * radius, eaveY, sna1 * radius}
			bot0 := mmrgdVec3{ca0 * radius, eaveY - drop0, sna0 * radius}
			bot1 := mmrgdVec3{ca1 * radius, eaveY - drop1, sna1 * radius}
			mmrgdAddQuad(sub, bot0, bot1, top1, top0, outN, u0, 0, u1, 1)

			rIn := radius - 0.012
			it0 := mmrgdVec3{ca0 * rIn, eaveY, sna0 * rIn}
			it1 := mmrgdVec3{ca1 * rIn, eaveY, sna1 * rIn}
			ib0 := mmrgdVec3{ca0 * rIn, eaveY - drop0, sna0 * rIn}
			ib1 := mmrgdVec3{ca1 * rIn, eaveY - drop1, sna1 * rIn}
			mmrgdAddQuad(sub, ib0, it0, it1, ib1, inN, u0, 0, u1, 1)
		}
	}
}

type mmrgdProfPt struct {
	y float64
	r float64
}

func mmrgdAddLatheY(sub *mmrgdSubmesh, baseY float64, profile []mmrgdProfPt, segs int) {
	for s := 0; s < len(profile)-1; s++ {
		pA := profile[s]
		pB := profile[s+1]
		dy := pB.y - pA.y
		dr := pB.r - pA.r
		segLen := math.Hypot(dy, dr)
		if segLen < 1e-7 {
			continue
		}
		ny := -dr / segLen
		nr := dy / segLen

		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := 2 * math.Pi * t
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mmrgdUnit(mmrgdVec3{ca * nr, ny, sa * nr})
			rowA[i] = sub.addVertex(ca*pA.r, baseY+pA.y, sa*pA.r, n.x, n.y, n.z, t, 0)
			rowB[i] = sub.addVertex(ca*pB.r, baseY+pB.y, sa*pB.r, n.x, n.y, n.z, t, 1)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(rowA[i], rowB[i+1], rowA[i+1])
			sub.addTri(rowA[i], rowB[i], rowB[i+1])
		}
	}
}

func mmrgdAddSphere(sub *mmrgdSubmesh, center mmrgdVec3, radius float64, segs, rings int, flatBottomY float64) {
	if segs < 6 || rings < 4 || radius <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			px := center.x + radius*nx
			py := center.y + radius*ny
			pz := center.z + radius*nz
			if py < flatBottomY {
				py = flatBottomY
				nx, ny, nz = 0, -1, 0
			}
			grid[r][s] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				sub.addTri(a, c, b)
			}
			if r < rings-1 {
				sub.addTri(a, d, c)
			}
		}
	}
}

func mmrgdAddTube(sub *mmrgdSubmesh, points []mmrgdVec3, radius float64, segs int, closed bool) {
	n := len(points)
	if n < 2 || segs < 4 || radius <= 0 {
		return
	}
	ringCount := n
	if closed {
		ringCount = n + 1
	}

	tangents := make([]mmrgdVec3, ringCount)
	for i := 0; i < ringCount; i++ {
		idx := i % n
		var prev, next mmrgdVec3
		if closed {
			prev = points[(idx-1+n)%n]
			next = points[(idx+1)%n]
		} else {
			if idx == 0 {
				prev = points[0]
				next = points[1]
			} else if idx == n-1 {
				prev = points[n-2]
				next = points[n-1]
			} else {
				prev = points[idx-1]
				next = points[idx+1]
			}
		}
		tangents[i] = mmrgdUnit(mmrgdSub(next, prev))
	}

	us := make([]mmrgdVec3, ringCount)
	vs := make([]mmrgdVec3, ringCount)
	us[0], vs[0] = mmrgdOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uProj := mmrgdSub(us[i-1], mmrgdScale(tCur, mmrgdDot(us[i-1], tCur)))
		if mmrgdLen(uProj) < 1e-6 {
			us[i], vs[i] = mmrgdOrthoBasis(tCur)
		} else {
			us[i] = mmrgdUnit(uProj)
			vs[i] = mmrgdUnit(mmrgdCross(tCur, us[i]))
			if mmrgdDot(mmrgdCross(us[i], vs[i]), tPrev) < -0.99 {
				vs[i] = mmrgdScale(vs[i], -1)
			}
		}
	}

	rings := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		p := points[i%n]
		vCoord := float64(i) / float64(ringCount-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmrgdAdd(mmrgdScale(us[i], ca), mmrgdScale(vs[i], sa))
			q := mmrgdAdd(p, mmrgdScale(rad, radius))
			rings[i][s] = sub.addVertex(q.x, q.y, q.z, rad.x, rad.y, rad.z, uCoord, vCoord)
		}
	}

	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

func mmrgdComputeBounds(subs []*mmrgdSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

// --- Deterministic PRNG & rounding helpers ---

type mmrgdRNG struct {
	state uint64
}

func mmrgdNewRNG(seed int64) *mmrgdRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmrgdRNG{state: s}
}

func (r *mmrgdRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func mmrgdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mmrgdRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}
