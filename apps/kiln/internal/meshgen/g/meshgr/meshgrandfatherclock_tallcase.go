package meshgr

import (
	"errors"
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

const (
	mgrdfDefaultStyle = "georgian"
	mgrdfDefaultHour  = 10.15
	mgrdfDefaultSwing = 8.0
	mgrdfDefaultLit   = true
	mgrdfDefaultSeed  = int64(1)

	mgrdfMinWidth  = 0.35
	mgrdfMaxWidth  = 1.40
	mgrdfMinDepth  = 0.22
	mgrdfMaxDepth  = 0.90
	mgrdfMinHeight = 1.40
	mgrdfMaxHeight = 4.20
	mgrdfMinHour   = 0.0
	mgrdfMaxHour   = 12.0
	mgrdfMinSwing  = -15.0
	mgrdfMaxSwing  = 15.0
)

type mgrdfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Hour   float64
	Swing  float64
	Lit    bool
	Seed   int64
}

type mgrdfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Hour      float64    `json:"hour"`
	Swing     float64    `json:"swing"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrdfResult struct {
	clikit.Result
	mgrdfReport
}

func mgrdfStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "gothic":
		return 0.58, 0.34, 2.52
	case "steampunk":
		return 0.60, 0.36, 2.34
	default: // georgian
		return 0.56, 0.32, 2.28
	}
}

// mgrdfStyleValues are the -style values of gen mesh grandfatherclock that build the clocks kiln gen mesh grandfather built before it was merged into grandfatherclock, each naming the grandfather style it builds.
var mgrdfStyleValues = map[string]string{
	"georgian":       "georgian",
	"gothic-mansion": "gothic",
	"steampunk":      "steampunk",
}

// mgrdfStyleNames lists mgrdfStyleValues in help order.
var mgrdfStyleNames = []string{"georgian", "gothic-mansion", "steampunk"}

// mgrdfArgs are the grandfatherclock flags the grandfather styles read.
type mgrdfArgs struct {
	style                             string
	width, depth, height, hour, swing float64
	lit                               bool
	seed                              int64
	out                               string
	asJSON                            bool
}

// mgrdfRun builds a grandfather style with its own builder: -width, -depth, -height, -hour, -swing (in degrees), -lit and -seed keep their names, each taking the style's default when unset and grandfather's range when set.
func mgrdfRun(a *clikit.IO, set map[string]bool, v mgrdfArgs) error {
	if set["minute"] {
		return clikit.Usagef("-minute does not apply to -style %s", v.style)
	}
	outPath := v.out
	style := mgrdfStyleValues[v.style]
	var width, depth, height float64
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["height"] {
		height = v.height
	}
	hour := mgrdfDefaultHour
	if set["hour"] {
		hour = v.hour
	}
	swing := mgrdfDefaultSwing
	if set["swing"] {
		swing = v.swing
	}
	lit := mgrdfDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := mgrdfDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	defW, defD, defH := mgrdfStyleDefaults(style)
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0, got %v", width)
	}
	if width == 0 {
		width = defW
	} else if width < mgrdfMinWidth || width > mgrdfMaxWidth {
		return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mgrdfMinWidth, mgrdfMaxWidth, width)
	}

	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
	}
	if depth == 0 {
		depth = defD
	} else if depth < mgrdfMinDepth || depth > mgrdfMaxDepth {
		return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mgrdfMinDepth, mgrdfMaxDepth, depth)
	}

	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	if height == 0 {
		height = defH
	} else if height < mgrdfMinHeight || height > mgrdfMaxHeight {
		return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mgrdfMinHeight, mgrdfMaxHeight, height)
	}

	if math.IsNaN(hour) || math.IsInf(hour, 0) || hour < mgrdfMinHour || hour > mgrdfMaxHour {
		return clikit.Usagef("-hour must be in [%.1f, %.1f], got %v", mgrdfMinHour, mgrdfMaxHour, hour)
	}
	if math.IsNaN(swing) || math.IsInf(swing, 0) || swing < mgrdfMinSwing || swing > mgrdfMaxSwing {
		return clikit.Usagef("-swing must be in [%.1f, %.1f], got %v", mgrdfMinSwing, mgrdfMaxSwing, swing)
	}

	opts := mgrdfOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Hour:   hour,
		Swing:  swing,
		Lit:    lit,
		Seed:   seed,
	}

	rep, err := mgrdfWriteGLB(outPath, opts)
	if err != nil {
		return err
	}

	doc := mgrdfResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgrandfatherclock"},
		mgrdfReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, hour=%.2f, swing=%.1fdeg, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.style, rep.Width, rep.Depth, rep.Height, rep.Hour, rep.Swing, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mgrdfSlots groups the 8 PBR material buckets for a tall-case grandfather clock.
type mgrdfSlots struct {
	wood  mgrdfBuilder // primary case timber (polished mahogany, dark ebony, or riveted walnut-bronze)
	trim  mgrdfBuilder // carved mouldings, door stiles, fluted columns, copper conduits
	brass mgrdfBuilder // lyre pendulum bob, chime weights, chapter ring, finials, exposed gears
	iron  mgrdfBuilder // chains, clock hands, hinges, keyhole escutcheon, gothic tracery, axles
	dial  mgrdfBuilder // clock dial face, hour markers, pressure gauge faces
	glass mgrdfBuilder // translucent glazed pendulum door pane, hood dial glass, vacuum tube bulbs
	moon  mgrdfBuilder // moonphase night sky arch & celestial disc
	glow  mgrdfBuilder // backlit dial/moonphase accent, eerie gothic glow, amber vacuum tube filaments
}

// mgrdfLayout stores shared vertical and horizontal section dimensions for a grandfather clock.
type mgrdfLayout struct {
	W, D, H       float64
	baseTop       float64
	waistTop      float64
	hoodBottom    float64
	hoodTop       float64
	waistW        float64
	waistD        float64
	hoodW         float64
	hoodD         float64
	dialCenterY   float64
	dialZ         float64
	dialR         float64
	moonCenterY   float64
	moonR         float64
	pendPivotY    float64
	pendLength    float64
	pendZ         float64
	weightTopY    float64
	weightBottomY float64
	weightZ       float64
}

func mgrdfComputeLayout(opts mgrdfOptions) mgrdfLayout {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseFrac := 0.21
	waistFrac := 0.65
	hoodFrac := 0.87
	switch opts.Style {
	case "gothic":
		baseFrac = 0.19
		waistFrac = 0.60
		hoodFrac = 0.80
	case "steampunk":
		baseFrac = 0.20
		waistFrac = 0.64
		hoodFrac = 0.88
	}

	baseTop := H * baseFrac
	waistTop := H * waistFrac
	hoodBottom := waistTop
	hoodTop := H * hoodFrac

	waistW := W * 0.72
	waistD := D * 0.78
	hoodW := W * 0.92
	hoodD := D * 0.94

	hoodH := hoodTop - hoodBottom
	dialR := math.Min(hoodW*0.33, hoodH*0.34)
	dialCenterY := hoodBottom + hoodH*0.44
	dialZ := hoodD*0.5 - 0.030

	moonR := dialR * 0.52
	moonCenterY := dialCenterY + dialR*0.78

	pendPivotY := waistTop - 0.035
	waistClearH := waistTop - baseTop
	pendLength := waistClearH * 0.70
	pendZ := -waistD * 0.08

	weightTopY := waistTop - 0.030
	weightBottomY := baseTop + waistClearH*0.24
	weightZ := waistD * 0.12

	return mgrdfLayout{
		W:             W,
		D:             D,
		H:             H,
		baseTop:       baseTop,
		waistTop:      waistTop,
		hoodBottom:    hoodBottom,
		hoodTop:       hoodTop,
		waistW:        waistW,
		waistD:        waistD,
		hoodW:         hoodW,
		hoodD:         hoodD,
		dialCenterY:   dialCenterY,
		dialZ:         dialZ,
		dialR:         dialR,
		moonCenterY:   moonCenterY,
		moonR:         moonR,
		pendPivotY:    pendPivotY,
		pendLength:    pendLength,
		pendZ:         pendZ,
		weightTopY:    weightTopY,
		weightBottomY: weightBottomY,
		weightZ:       weightZ,
	}
}

func mgrdfBuild(opts mgrdfOptions) (*scenemodel.Built, mgrdfReport, error) {
	if opts.Width < mgrdfMinWidth || opts.Width > mgrdfMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: width must be in [%.2f, %.2f]", mgrdfMinWidth, mgrdfMaxWidth)
	}
	if opts.Depth < mgrdfMinDepth || opts.Depth > mgrdfMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: depth must be in [%.2f, %.2f]", mgrdfMinDepth, mgrdfMaxDepth)
	}
	if opts.Height < mgrdfMinHeight || opts.Height > mgrdfMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: height must be in [%.2f, %.2f]", mgrdfMinHeight, mgrdfMaxHeight)
	}
	if opts.Hour < mgrdfMinHour || opts.Hour > mgrdfMaxHour || math.IsNaN(opts.Hour) || math.IsInf(opts.Hour, 0) {
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: hour must be in [%.1f, %.1f]", mgrdfMinHour, mgrdfMaxHour)
	}
	if opts.Swing < mgrdfMinSwing || opts.Swing > mgrdfMaxSwing || math.IsNaN(opts.Swing) || math.IsInf(opts.Swing, 0) {
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: swing must be in [%.1f, %.1f]", mgrdfMinSwing, mgrdfMaxSwing)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	lay := mgrdfComputeLayout(opts)
	var s mgrdfSlots

	switch opts.Style {
	case "georgian":
		mgrdfBuildGeorgian(&s, lay, opts, rng)
	case "gothic":
		mgrdfBuildGothic(&s, lay, opts, rng)
	case "steampunk":
		mgrdfBuildSteampunk(&s, lay, opts, rng)
	default:
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: unknown style %q", opts.Style)
	}

	builders := []*mgrdfBuilder{&s.wood, &s.trim, &s.brass, &s.iron, &s.dial, &s.glass, &s.moon, &s.glow}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mgrdfReport{}, errors.New("gen mesh grandfather: generated empty geometry")
	}

	for _, b := range builders {
		b.translateY(-minY)
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		for _, p := range b.pos {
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

	mats := mgrdfMaterials(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "grandfather_clock_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mgrdfReport{}, fmt.Errorf("gen mesh grandfather: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mgrdfReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Hour:      opts.Hour,
		Swing:     opts.Swing,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgrdfCleanVec3(bMin),
		BoundsMax: mgrdfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrdfWriteGLB(outPath string, opts mgrdfOptions) (mgrdfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrdfReport{}, errors.New("gen mesh grandfather: output path is required")
	}

	built, rep, err := mgrdfBuild(opts)
	if err != nil {
		return mgrdfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrdfReport{}, fmt.Errorf("gen mesh grandfather: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrdfReport{}, fmt.Errorf("gen mesh grandfather: mkdir: %w", err)
	}
	if err := mgrdfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrdfReport{}, fmt.Errorf("gen mesh grandfather: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgrdfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgrandfather-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// mgrdfMaterials returns the 8 PBR materials ordered as:
// [0] wood, [1] trim, [2] brass, [3] iron, [4] dial, [5] glass, [6] moon, [7] glow.
func mgrdfMaterials(style string, lit bool) [8]scenemodel.Material {
	woodCol := math3d.Vec4{X: 0.32, Y: 0.12, Z: 0.06, W: 1} // warm polished mahogany
	woodRough := float32(0.30)
	woodMetal := float32(0.04)

	trimCol := math3d.Vec4{X: 0.21, Y: 0.08, Z: 0.04, W: 1} // satin dark mahogany moulding
	trimRough := float32(0.26)
	trimMetal := float32(0.05)

	brassCol := math3d.Vec4{X: 0.85, Y: 0.67, Z: 0.26, W: 1} // polished Georgian brass
	brassRough := float32(0.20)

	ironCol := math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.17, W: 1} // blued clock steel / wrought iron
	ironRough := float32(0.36)

	dialCol := math3d.Vec4{X: 0.94, Y: 0.89, Z: 0.76, W: 1} // ivory-gold enamel dial
	dialRough := float32(0.32)
	dialEm := math3d.Vec3{X: 0.16, Y: 0.13, Z: 0.07}

	glassCol := math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.92, W: 0.24}

	moonCol := math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.34, W: 1} // midnight cobalt moonphase sky
	moonEm := math3d.Vec3{X: 0.06, Y: 0.10, Z: 0.24}

	glowCol := math3d.Vec4{X: 0.98, Y: 0.86, Z: 0.56, W: 1} // soft warm ivory-amber backlight
	glowEm := math3d.Vec3{X: 1.15, Y: 0.88, Z: 0.42}

	switch style {
	case "gothic":
		woodCol = math3d.Vec4{X: 0.08, Y: 0.07, Z: 0.08, W: 1} // dark ebony oak
		woodRough = 0.48
		trimCol = math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1} // carved charcoal ebony
		trimRough = 0.42
		brassCol = math3d.Vec4{X: 0.56, Y: 0.45, Z: 0.24, W: 1} // antique tarnished brass
		brassRough = 0.38
		ironCol = math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1} // tarnished wrought iron
		ironRough = 0.48
		dialCol = math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.78, W: 1} // eerie pale bone dial
		dialRough = 0.46
		dialEm = math3d.Vec3{X: 0.18, Y: 0.28, Z: 0.24}
		glassCol = math3d.Vec4{X: 0.70, Y: 0.80, Z: 0.82, W: 0.28}
		moonCol = math3d.Vec4{X: 0.06, Y: 0.10, Z: 0.18, W: 1} // haunted moonlit indigo
		moonEm = math3d.Vec3{X: 0.08, Y: 0.22, Z: 0.26}
		glowCol = math3d.Vec4{X: 0.66, Y: 0.94, Z: 0.84, W: 1} // eerie pale spectral glow
		glowEm = math3d.Vec3{X: 0.75, Y: 1.45, Z: 1.25}

	case "steampunk":
		woodCol = math3d.Vec4{X: 0.20, Y: 0.14, Z: 0.10, W: 1} // dark oiled walnut-bronze chassis
		woodRough = 0.40
		woodMetal = 0.25
		trimCol = math3d.Vec4{X: 0.74, Y: 0.39, Z: 0.22, W: 1} // burnished copper tubing & trim
		trimRough = 0.26
		trimMetal = 0.86
		brassCol = math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.24, W: 1} // machined clockwork brass
		brassRough = 0.22
		ironCol = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1} // forged steel struts & axles
		ironRough = 0.36
		dialCol = math3d.Vec4{X: 0.88, Y: 0.84, Z: 0.74, W: 1} // silvered regulator dial
		dialRough = 0.28
		dialEm = math3d.Vec3{X: 0.22, Y: 0.14, Z: 0.04}
		glassCol = math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.78, W: 0.26}
		moonCol = math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.28, W: 1} // observatory celestial dial
		moonEm = math3d.Vec3{X: 0.08, Y: 0.12, Z: 0.22}
		glowCol = math3d.Vec4{X: 1.00, Y: 0.64, Z: 0.18, W: 1} // glowing amber vacuum tubes
		glowEm = math3d.Vec3{X: 2.30, Y: 1.15, Z: 0.22}
	}

	if !lit {
		dialEm = math3d.Vec3{}
		moonEm = math3d.Vec3{}
		glowEm = math3d.Vec3{}
	}

	return [8]scenemodel.Material{
		{Name: "clock_case_wood", BaseColor: woodCol, Metallic: woodMetal, Roughness: woodRough},
		{Name: "clock_case_trim", BaseColor: trimCol, Metallic: trimMetal, Roughness: trimRough},
		{Name: "clock_brass", BaseColor: brassCol, Metallic: 0.90, Roughness: brassRough},
		{Name: "clock_iron", BaseColor: ironCol, Metallic: 0.84, Roughness: ironRough},
		{Name: "clock_dial", BaseColor: dialCol, Metallic: 0.06, Roughness: dialRough, Emissive: dialEm},
		{Name: "clock_glass", BaseColor: glassCol, Metallic: 0.08, Roughness: 0.06, AlphaMode: render3d.AlphaBlend, DoubleSided: true},
		{Name: "clock_moonphase", BaseColor: moonCol, Metallic: 0.10, Roughness: 0.28, Emissive: moonEm},
		{Name: "clock_glow", BaseColor: glowCol, Metallic: 0.04, Roughness: 0.18, Emissive: glowEm},
	}
}

// ---------------------------------------------------------------------------
// Shared Tall-Case Components (Pendulum, Weights, Dial, Hands, Moonphase)
// ---------------------------------------------------------------------------

// mgrdfAddPendulum builds the swinging brass lyre pendulum pivoted at (0, lay.pendPivotY, lay.pendZ).
func mgrdfAddPendulum(s *mgrdfSlots, lay mgrdfLayout, opts mgrdfOptions) {
	swingRad := opts.Swing * math.Pi / 180.0
	sinA, cosA := math.Sin(swingRad), math.Cos(swingRad)
	pivot := [3]float64{0, lay.pendPivotY, lay.pendZ}

	// Local-to-world helper: lx is perpendicular to rod in XY, ly is distance downward from pivot.
	pt := func(lx, ly, dz float64) [3]float64 {
		return [3]float64{
			pivot[0] + lx*cosA + ly*sinA,
			pivot[1] + lx*sinA - ly*cosA,
			pivot[2] + dz,
		}
	}

	// Suspension hanger bracket at pivot.
	s.brass.addBox([3]float64{0, pivot[1] + 0.010, pivot[2]}, [3]float64{0.036, 0.018, 0.024}, 0)
	s.iron.addCylinder([3]float64{0, pivot[1], pivot[2] - 0.016}, [3]float64{0, pivot[1], pivot[2] + 0.016}, 0.005, 0.005, 8, true, true)

	// Central steel/brass suspension rod from pivot to bob bottom.
	L := lay.pendLength
	bobR := math.Min(lay.waistW*0.24, 0.095)
	if bobR < 0.045 {
		bobR = 0.045
	}
	s.iron.addCylinder(pt(0, 0, 0), pt(0, L+bobR*0.65, 0), 0.0045, 0.0045, 8, true, true)

	// Lyre gridiron: 4 flanking parallel brass rods + 2 horizontal brass bridges.
	lyreTop := L * 0.16
	lyreBot := L - bobR*0.85
	lyreHalfW := bobR * 0.56
	rodOffsets := []float64{-lyreHalfW, -lyreHalfW * 0.48, lyreHalfW * 0.48, lyreHalfW}
	for _, ox := range rodOffsets {
		s.brass.addCylinder(pt(ox, lyreTop, 0), pt(ox, lyreBot, 0), 0.0032, 0.0032, 6, true, true)
	}
	for _, bridgeY := range []float64{lyreTop, (lyreTop + lyreBot) * 0.52, lyreBot} {
		s.brass.addCylinder(pt(-lyreHalfW*1.12, bridgeY, 0), pt(lyreHalfW*1.12, bridgeY, 0), 0.0055, 0.0055, 8, true, true)
	}

	// Lenticular brass pendulum bob (flattened disc + concentric raised rim).
	bobCenter := pt(0, L, 0)
	bobThick := bobR * 0.34
	s.brass.addDisc(bobCenter, bobR, bobThick, 20)
	s.brass.addTorus(bobCenter, bobR*0.92, bobThick*0.26, math.Pi*0.5, 0, 0, 20, 8)
	// Decorative central sunburst rosette on the bob face.
	s.brass.addSphere([3]float64{bobCenter[0], bobCenter[1], bobCenter[2] + bobThick*0.52}, bobR*0.24, 10, 6)
	// Bottom rating nut below bob.
	s.brass.addCylinder(pt(0, L+bobR*0.95, 0), pt(0, L+bobR*1.26, 0), 0.011, 0.006, 8, true, true)
}

// mgrdfAddWeights builds three suspended brass cylindrical chime weights on iron chains.
func mgrdfAddWeights(s *mgrdfSlots, lay mgrdfLayout, rng *rand.Rand) {
	spanX := lay.waistW * 0.25
	weightR := math.Min(lay.waistW*0.078, 0.032)
	if weightR < 0.018 {
		weightR = 0.018
	}
	weightH := math.Min((lay.waistTop-lay.baseTop)*0.22, 0.23)
	if weightH < 0.10 {
		weightH = 0.10
	}

	xPos := [3]float64{-spanX, 0, spanX}
	// Deterministic staggered drop heights for the 3 chime weights (time, strike, chime).
	baseFracs := [3]float64{0.34, 0.50, 0.26}
	clearSpan := lay.weightTopY - lay.weightBottomY - weightH
	if clearSpan < 0.06 {
		clearSpan = 0.06
	}

	for i := 0; i < 3; i++ {
		jitter := (rng.Float64() - 0.5) * 0.12
		frac := baseFracs[i] + jitter
		if frac < 0.12 {
			frac = 0.12
		}
		if frac > 0.82 {
			frac = 0.82
		}
		wBotY := lay.weightBottomY + clearSpan*frac
		wTopY := wBotY + weightH
		wx := xPos[i]
		wz := lay.weightZ

		// Brass weight cylinder with turned top & bottom caps and suspension hook.
		s.brass.addCylinder([3]float64{wx, wBotY, wz}, [3]float64{wx, wTopY, wz}, weightR, weightR, 14, true, true)
		s.brass.addCylinder([3]float64{wx, wBotY - 0.012, wz}, [3]float64{wx, wBotY, wz}, weightR*0.72, weightR*1.04, 14, true, true)
		s.brass.addCylinder([3]float64{wx, wTopY, wz}, [3]float64{wx, wTopY + 0.016, wz}, weightR*1.04, weightR*0.52, 14, true, true)
		// Pulley ring at top of weight.
		s.brass.addTorus([3]float64{wx, wTopY + 0.028, wz}, 0.013, 0.0032, math.Pi*0.5, 0, 0, 10, 6)

		// Chain from weight pulley up to the clockwork seatboard.
		chainStart := wTopY + 0.036
		chainEnd := lay.weightTopY
		linkStep := 0.018
		for y := chainStart; y < chainEnd; y += linkStep {
			linkIdx := int((y - chainStart) / linkStep)
			rotY := 0.0
			if linkIdx%2 == 1 {
				rotY = math.Pi * 0.5
			}
			s.iron.addTorus([3]float64{wx, y + linkStep*0.5, wz}, 0.0075, 0.0022, math.Pi*0.5, rotY, 0, 8, 5)
		}
		// Return chain counterweight tail slightly behind.
		s.iron.addCylinder([3]float64{wx + 0.014, wBotY + weightH*0.35, wz - 0.008}, [3]float64{wx + 0.014, chainEnd, wz - 0.008}, 0.0022, 0.0022, 6, true, true)
	}
}

// mgrdfAddDialAndHands builds the arched clock dial, 12 hour markers, hour/minute hands (by -hour), and moonphase arch.
func mgrdfAddDialAndHands(s *mgrdfSlots, lay mgrdfLayout, opts mgrdfOptions) {
	cx, cy, cz := 0.0, lay.dialCenterY, lay.dialZ
	R := lay.dialR

	// Backplate brass square/arched frame behind the dial.
	plateW := R * 2.26
	plateH := R * 2.26
	s.brass.addBox([3]float64{cx, cy, cz - 0.014}, [3]float64{plateW, plateH, 0.010}, 0)

	// Decorative brass corner spandrels at the 4 corners of the square dial plate.
	spOff := R * 0.90
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			s.brass.addSphere([3]float64{cx + sx*spOff, cy + sy*spOff, cz - 0.006}, R*0.14, 8, 6)
			s.brass.addTorus([3]float64{cx + sx*spOff, cy + sy*spOff, cz - 0.004}, R*0.15, R*0.025, math.Pi*0.5, 0, 0, 10, 6)
		}
	}

	// Main circular clock dial face.
	s.dial.addDisc([3]float64{cx, cy, cz - 0.003}, R*0.98, 0.008, 28)

	// Softly backlit ring halo behind chapter ring (always built; emissive controlled by -lit).
	s.glow.addTorus([3]float64{cx, cy, cz - 0.001}, R*0.72, R*0.032, math.Pi*0.5, 0, 0, 28, 6)

	// Raised brass outer & inner chapter rings.
	s.brass.addTorus([3]float64{cx, cy, cz + 0.004}, R*1.01, R*0.045, math.Pi*0.5, 0, 0, 28, 8)
	s.brass.addTorus([3]float64{cx, cy, cz + 0.003}, R*0.66, R*0.020, math.Pi*0.5, 0, 0, 24, 6)

	// 12 radial hour markers around the dial.
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2.0 * math.Pi / 12.0) // 0 = 12 o'clock (+Y), clockwise toward +X
		dx, dy := math.Sin(ang), math.Cos(ang)
		isCardinal := i%3 == 0
		mLen := R * 0.14
		mWid := R * 0.032
		if isCardinal {
			mLen = R * 0.19
			mWid = R * 0.048
		}
		mMidR := R * 0.83
		mx := cx + dx*mMidR
		my := cy + dy*mMidR
		// Rotate box in XY plane by -ang so its Y axis points radially outward.
		s.iron.addTiltedBox([3]float64{mx, my, cz + 0.004}, [3]float64{mWid, mLen, 0.006}, 0, 0, -ang)
	}

	// Winding keyholes at 4 and 8 o'clock.
	for _, sx := range []float64{-1, 1} {
		kx := cx + sx*R*0.32
		ky := cy - R*0.18
		s.brass.addTorus([3]float64{kx, ky, cz + 0.003}, R*0.055, R*0.015, math.Pi*0.5, 0, 0, 10, 5)
		s.iron.addDisc([3]float64{kx, ky, cz + 0.002}, R*0.040, 0.004, 8)
	}

	// Hour & minute hands positioned by opts.Hour (0.0..12.0).
	// Clockwise angle from 12 o'clock (+Y) toward 3 o'clock (+X).
	hourAngle := (opts.Hour / 12.0) * 2.0 * math.Pi
	minFrac := opts.Hour - math.Floor(opts.Hour)
	minAngle := minFrac * 2.0 * math.Pi

	mgrdfAddClockHand(s, cx, cy, cz+0.010, hourAngle, R*0.54, R*0.052, opts.Style == "gothic")
	mgrdfAddClockHand(s, cx, cy, cz+0.016, minAngle, R*0.80, R*0.036, opts.Style == "gothic")

	// Central brass pinion boss cap.
	s.brass.addCylinder([3]float64{cx, cy, cz + 0.002}, [3]float64{cx, cy, cz + 0.024}, R*0.075, R*0.045, 12, true, true)
	s.brass.addSphere([3]float64{cx, cy, cz + 0.024}, R*0.042, 10, 6)

	// Moonphase arch above the main dial.
	my := lay.moonCenterY
	mR := lay.moonR
	// Semicircular brass arch bezel + night-sky moonphase disc.
	s.moon.addDisc([3]float64{cx, my, cz - 0.006}, mR*0.95, 0.008, 20)
	s.brass.addTorus([3]float64{cx, my, cz + 0.002}, mR*1.00, mR*0.08, math.Pi*0.5, 0, 0, 22, 8)
	// Gilded moon sphere peeking in the moonphase arch + subtle backlit glow crescent.
	moonOffX := mR * 0.28
	moonOffY := mR * 0.22
	s.brass.addDisc([3]float64{cx + moonOffX, my + moonOffY, cz + 0.001}, mR*0.34, 0.006, 14)
	s.glow.addDisc([3]float64{cx + moonOffX, my + moonOffY, cz + 0.004}, mR*0.26, 0.004, 14)
	// Tiny brass stars on the left side of the lunar sky.
	for _, st := range [][2]float64{{-0.42, 0.28}, {-0.22, 0.48}, {-0.52, -0.05}} {
		s.brass.addSphere([3]float64{cx + st[0]*mR, my + st[1]*mR, cz + 0.001}, mR*0.06, 6, 4)
	}
}

// mgrdfAddClockHand adds a single clock hand in the XY plane rotated clockwise by ang from 12 o'clock (+Y).
func mgrdfAddClockHand(s *mgrdfSlots, cx, cy, z, ang, length, width float64, barbed bool) {
	// Direction unit vector for clockwise angle from +Y toward +X: (sin(ang), cos(ang)).
	dx, dy := math.Sin(ang), math.Cos(ang)
	// Main blade extending from -length*0.22 (counterpoise tail) to +length*0.86.
	midDist := length * 0.32
	bladeLen := length * 1.08
	s.iron.addTiltedBox(
		[3]float64{cx + dx*midDist, cy + dy*midDist, z},
		[3]float64{width, bladeLen, 0.0045},
		0, 0, -ang,
	)
	// Decorative spade / gothic barb tip near the pointer end.
	tipDist := length * 0.78
	if barbed {
		s.iron.addTiltedBox(
			[3]float64{cx + dx*tipDist, cy + dy*tipDist, z + 0.001},
			[3]float64{width * 2.2, width * 2.2, 0.0045},
			0, 0, -ang+math.Pi*0.25,
		)
	} else {
		s.brass.addTorus(
			[3]float64{cx + dx*tipDist, cy + dy*tipDist, z + 0.001},
			width*0.95, width*0.28, math.Pi*0.5, 0, 0, 10, 5,
		)
	}
	// Counterpoise ring at tail.
	tailDist := -length * 0.22
	s.iron.addTorus(
		[3]float64{cx + dx*tailDist, cy + dy*tailDist, z},
		width*0.85, width*0.26, math.Pi*0.5, 0, 0, 10, 5,
	)
}

// mgrdfAddFlutedColumn builds a classical fluted hood column with turned base and capital.
func mgrdfAddFlutedColumn(s *mgrdfSlots, x, z, yBot, yTop, radius float64, useBrassCaps bool) {
	colH := yTop - yBot
	if colH < 0.06 {
		return
	}
	capH := math.Min(colH*0.12, 0.045)
	shaftBot := yBot + capH
	shaftTop := yTop - capH

	// Plinth block + turned base ring.
	s.trim.addBox([3]float64{x, yBot + capH*0.25, z}, [3]float64{radius * 2.5, capH * 0.5, radius * 2.5}, 0)
	if useBrassCaps {
		s.brass.addCylinder([3]float64{x, yBot + capH*0.5, z}, [3]float64{x, shaftBot, z}, radius*1.32, radius*1.04, 12, true, true)
	} else {
		s.trim.addCylinder([3]float64{x, yBot + capH*0.5, z}, [3]float64{x, shaftBot, z}, radius*1.32, radius*1.04, 12, true, true)
	}

	// Core column shaft + 8 vertical flutes (ribs) around perimeter.
	s.wood.addCylinder([3]float64{x, shaftBot, z}, [3]float64{x, shaftTop, z}, radius*0.92, radius*0.86, 12, true, true)
	flutes := 8
	for i := 0; i < flutes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(flutes)
		fx := x + math.Cos(ang)*radius*0.88
		fz := z + math.Sin(ang)*radius*0.88
		s.trim.addCylinder([3]float64{fx, shaftBot + 0.008, fz}, [3]float64{fx, shaftTop - 0.008, fz}, radius*0.18, radius*0.16, 6, true, true)
	}

	// Turned capital + abacus block.
	if useBrassCaps {
		s.brass.addCylinder([3]float64{x, shaftTop, z}, [3]float64{x, yTop - capH*0.4, z}, radius*1.00, radius*1.36, 12, true, true)
	} else {
		s.trim.addCylinder([3]float64{x, shaftTop, z}, [3]float64{x, yTop - capH*0.4, z}, radius*1.00, radius*1.36, 12, true, true)
	}
	s.trim.addBox([3]float64{x, yTop - capH*0.2, z}, [3]float64{radius * 2.6, capH * 0.4, radius * 2.6}, 0)
}

// mgrdfAddSpireFinial adds a turned brass urn-and-spire finial starting at (x, yBase, z) of total height h.
func mgrdfAddSpireFinial(b *mgrdfBuilder, x, yBase, z, rMax, h float64) {
	profile := [][2]float64{
		{0.001, 0.00},
		{rMax * 0.92, h * 0.05},
		{rMax * 0.65, h * 0.14},
		{rMax * 0.42, h * 0.24},
		{rMax * 1.00, h * 0.42},
		{rMax * 0.92, h * 0.56},
		{rMax * 0.36, h * 0.68},
		{rMax * 0.48, h * 0.74},
		{rMax * 0.14, h * 0.92},
		{0.001, h},
	}
	b.addLathe(profile, 12, [3]float64{x, yBase, z})
}

// ---------------------------------------------------------------------------
// Style 1: Georgian Mahogany Grandfather Clock
// ---------------------------------------------------------------------------

func mgrdfBuildGeorgian(s *mgrdfSlots, lay mgrdfLayout, opts mgrdfOptions, rng *rand.Rand) {
	W, D, H := lay.W, lay.D, lay.H

	// 1. Stepped plinth base with carved ogee bracket feet.
	footH := 0.065
	plinthBodyH := lay.baseTop - footH - 0.055
	if plinthBodyH < 0.12 {
		plinthBodyH = 0.12
	}
	plinthMidY := footH + plinthBodyH*0.5

	// Four L-shaped ogee bracket feet at the plinth corners (grounded at y=0).
	footW := W * 0.20
	footD := D * 0.24
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (W*0.5 - footW*0.5)
			fz := sz * (D*0.5 - footD*0.5)
			s.trim.addBox([3]float64{fx, footH * 0.5, fz}, [3]float64{footW, footH, footD}, 0)
			// Stepped shoe pad under foot.
			s.wood.addBox([3]float64{fx, 0.010, fz}, [3]float64{footW * 1.06, 0.020, footD * 1.06}, 0)
		}
	}
	// Front & side apron skirts between feet.
	s.wood.addBox([3]float64{0, footH * 0.72, D*0.5 - 0.022}, [3]float64{W - footW*1.6, footH * 0.56, 0.032}, 0)
	s.wood.addBox([3]float64{0, footH * 0.72, -D*0.5 + 0.022}, [3]float64{W - footW*1.6, footH * 0.56, 0.032}, 0)

	// Main plinth box.
	s.wood.addBox([3]float64{0, plinthMidY, 0}, [3]float64{W * 0.96, plinthBodyH, D * 0.96}, 0)
	// Raised moulded panel on plinth front with brass corner rosettes.
	panelW := W * 0.74
	panelH := plinthBodyH * 0.68
	s.trim.addBox([3]float64{0, plinthMidY, D*0.48 + 0.008}, [3]float64{panelW, panelH, 0.016}, 0)
	s.wood.addBox([3]float64{0, plinthMidY, D*0.48 + 0.015}, [3]float64{panelW - 0.04, panelH - 0.04, 0.010}, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			s.brass.addSphere([3]float64{sx * (panelW*0.5 - 0.028), plinthMidY + sy*(panelH*0.5-0.028), D*0.48 + 0.021}, 0.009, 8, 6)
		}
	}

	// Two-tier stepped moulding bridging plinth to narrow waist trunk.
	m1Y := footH + plinthBodyH + 0.016
	m2Y := footH + plinthBodyH + 0.042
	s.trim.addBox([3]float64{0, m1Y, 0}, [3]float64{W * 1.02, 0.032, D * 1.02}, 0)
	s.trim.addBox([3]float64{0, m2Y, 0}, [3]float64{W * 0.86, 0.028, D * 0.88}, 0)

	// 2. Tall narrow waist trunk with open interior cavity and glazed pendulum door.
	waistH := lay.waistTop - lay.baseTop
	waistMidY := lay.baseTop + waistH*0.5
	wallT := 0.028

	// Back wall, left wall, right wall, floor & ceiling seatboard of the waist chamber.
	s.wood.addBox([3]float64{0, waistMidY, -lay.waistD*0.5 + wallT*0.5}, [3]float64{lay.waistW, waistH, wallT}, 0)
	s.wood.addBox([3]float64{-lay.waistW*0.5 + wallT*0.5, waistMidY, 0}, [3]float64{wallT, waistH, lay.waistD}, 0)
	s.wood.addBox([3]float64{lay.waistW*0.5 - wallT*0.5, waistMidY, 0}, [3]float64{wallT, waistH, lay.waistD}, 0)
	s.wood.addBox([3]float64{0, lay.baseTop + 0.012, 0}, [3]float64{lay.waistW, 0.024, lay.waistD}, 0)
	s.wood.addBox([3]float64{0, lay.waistTop - 0.012, 0}, [3]float64{lay.waistW, 0.024, lay.waistD}, 0)

	// Fluted corner quarter-columns on the front waist edges.
	for _, sx := range []float64{-1, 1} {
		mgrdfAddFlutedColumn(s, sx*(lay.waistW*0.5-0.010), lay.waistD*0.5-0.012, lay.baseTop+0.02, lay.waistTop-0.02, 0.018, true)
	}

	// Glazed front pendulum door frame + translucent glass pane + brass hinges & keyhole escutcheon.
	doorW := lay.waistW - 0.09
	doorH := waistH - 0.08
	doorZ := lay.waistD*0.5 - 0.008
	stileW := 0.036
	railH := 0.042
	// Left & right stiles.
	s.trim.addBox([3]float64{-doorW*0.5 + stileW*0.5, waistMidY, doorZ}, [3]float64{stileW, doorH, 0.022}, 0)
	s.trim.addBox([3]float64{doorW*0.5 - stileW*0.5, waistMidY, doorZ}, [3]float64{stileW, doorH, 0.022}, 0)
	// Top & bottom rails.
	s.trim.addBox([3]float64{0, waistMidY + doorH*0.5 - railH*0.5, doorZ}, [3]float64{doorW, railH, 0.022}, 0)
	s.trim.addBox([3]float64{0, waistMidY - doorH*0.5 + railH*0.5, doorZ}, [3]float64{doorW, railH, 0.022}, 0)
	// Translucent glass pane inside door frame.
	s.glass.addBox([3]float64{0, waistMidY, doorZ - 0.002}, [3]float64{doorW - stileW*1.8, doorH - railH*1.8, 0.006}, 0)
	// Brass door hinges on left & escutcheon/knob on right.
	for _, sy := range []float64{-0.34, 0.34} {
		s.brass.addCylinder(
			[3]float64{-doorW*0.5 - 0.004, waistMidY + doorH*sy - 0.018, doorZ + 0.010},
			[3]float64{-doorW*0.5 - 0.004, waistMidY + doorH*sy + 0.018, doorZ + 0.010},
			0.006, 0.006, 8, true, true,
		)
	}
	s.brass.addBox([3]float64{doorW*0.5 - stileW*0.5, waistMidY + 0.04, doorZ + 0.014}, [3]float64{0.016, 0.044, 0.006}, 0)
	s.brass.addSphere([3]float64{doorW*0.5 - stileW*0.5, waistMidY + 0.04, doorZ + 0.024}, 0.010, 8, 6)

	// Swinging brass lyre pendulum and 3 chime weights inside waist trunk.
	mgrdfAddPendulum(s, lay, opts)
	mgrdfAddWeights(s, lay, rng)

	// 3. Upper bonnet hood with fluted corner columns, arched dial & moonphase.
	hoodH := lay.hoodTop - lay.hoodBottom
	hoodMidY := lay.hoodBottom + hoodH*0.5
	// Stepped throat moulding expanding from waist to bonnet hood.
	s.trim.addBox([3]float64{0, lay.hoodBottom + 0.016, 0}, [3]float64{lay.hoodW * 0.90, 0.032, lay.hoodD * 0.90}, 0)
	s.trim.addBox([3]float64{0, lay.hoodBottom + 0.042, 0}, [3]float64{lay.hoodW * 1.02, 0.028, lay.hoodD * 1.02}, 0)

	// Hood enclosure walls (back, left, right, top roof) leaving front open for dial.
	s.wood.addBox([3]float64{0, hoodMidY, -lay.hoodD*0.5 + 0.016}, [3]float64{lay.hoodW * 0.94, hoodH - 0.04, 0.032}, 0)
	for _, sx := range []float64{-1, 1} {
		sideX := sx * (lay.hoodW*0.47 - 0.014)
		s.wood.addBox([3]float64{sideX, hoodMidY, -0.01}, [3]float64{0.026, hoodH - 0.06, lay.hoodD * 0.86}, 0)
		// Side sound-fret brass grille window.
		s.brass.addBox([3]float64{sx * (lay.hoodW*0.47 + 0.002), hoodMidY, 0.0}, [3]float64{0.008, hoodH * 0.42, lay.hoodD * 0.36}, 0)
	}
	s.wood.addBox([3]float64{0, lay.hoodTop - 0.016, 0}, [3]float64{lay.hoodW * 1.02, 0.032, lay.hoodD * 1.02}, 0)

	// Four fluted corner columns on the bonnet hood (front pair prominent, rear pair supporting).
	colBot := lay.hoodBottom + 0.055
	colTop := lay.hoodTop - 0.032
	for _, sx := range []float64{-1, 1} {
		mgrdfAddFlutedColumn(s, sx*(lay.hoodW*0.46), lay.hoodD*0.45, colBot, colTop, 0.022, true)
		mgrdfAddFlutedColumn(s, sx*(lay.hoodW*0.46), -lay.hoodD*0.44, colBot, colTop, 0.018, false)
	}

	// Front glazed hood door bezel + glass cover over the dial.
	s.trim.addTorus([3]float64{0, lay.dialCenterY, lay.hoodD*0.5 - 0.006}, lay.dialR*1.12, 0.016, math.Pi*0.5, 0, 0, 24, 8)
	s.glass.addDisc([3]float64{0, lay.dialCenterY, lay.hoodD*0.5 - 0.004}, lay.dialR*1.08, 0.005, 24)

	// Dial, 12 hour markers, hands & moonphase arch.
	mgrdfAddDialAndHands(s, lay, opts)

	// 4. Georgian Swan-Neck Pediment & 3 Brass Spire Finials (reaching height H).
	crownBaseY := lay.hoodTop
	crownH := H - crownBaseY
	if crownH < 0.16 {
		crownH = 0.16
	}
	// Stepped cornice cap.
	s.trim.addBox([3]float64{0, crownBaseY + 0.018, 0}, [3]float64{lay.hoodW * 1.08, 0.036, lay.hoodD * 1.08}, 0)

	// Twin swan-neck broken-arch scrolls curving upward and inward to central volute rosettes.
	scrollStartY := crownBaseY + 0.036
	scrollPeakY := crownBaseY + crownH*0.62
	for _, sx := range []float64{-1, 1} {
		outerX := sx * (lay.hoodW * 0.50)
		innerX := sx * (lay.hoodW * 0.14)
		// Sweeping arch rib for the swan-neck scroll.
		s.wood.addArchRib(
			[3]float64{outerX, scrollStartY, lay.hoodD * 0.34},
			[3]float64{innerX, scrollPeakY, lay.hoodD * 0.34},
			crownH*0.24, 0.022, 10,
		)
		s.trim.addArchRib(
			[3]float64{outerX, scrollStartY + 0.022, lay.hoodD * 0.38},
			[3]float64{innerX, scrollPeakY + 0.022, lay.hoodD * 0.38},
			crownH*0.25, 0.013, 10,
		)
		// Rear matching scroll depth backing.
		s.wood.addArchRib(
			[3]float64{outerX, scrollStartY, -lay.hoodD * 0.28},
			[3]float64{innerX, scrollPeakY, -lay.hoodD * 0.28},
			crownH*0.22, 0.020, 8,
		)
		// Carved brass volute rosette at the inner curl of each swan-neck.
		s.brass.addTorus([3]float64{innerX, scrollPeakY - 0.008, lay.hoodD * 0.38}, 0.026, 0.008, math.Pi*0.5, 0, 0, 12, 6)
		s.brass.addSphere([3]float64{innerX, scrollPeakY - 0.008, lay.hoodD * 0.40}, 0.014, 8, 6)
	}

	// Central pedestal plinth for the middle spire finial.
	pedH := crownH * 0.34
	s.trim.addBox([3]float64{0, crownBaseY + 0.036 + pedH*0.5, 0.02}, [3]float64{lay.hoodW * 0.16, pedH, lay.hoodD * 0.42}, 0)

	// Three turned brass spire finials: center tall finial + left/right corner finials.
	centerFinH := crownH - 0.036 - pedH
	if centerFinH < 0.09 {
		centerFinH = 0.09
	}
	mgrdfAddSpireFinial(&s.brass, 0, crownBaseY+0.036+pedH, 0.02, 0.028, centerFinH)

	sideFinH := crownH * 0.62
	for _, sx := range []float64{-1, 1} {
		fx := sx * (lay.hoodW * 0.48)
		s.trim.addBox([3]float64{fx, crownBaseY + 0.052, lay.hoodD * 0.34}, [3]float64{0.056, 0.032, 0.056}, 0)
		mgrdfAddSpireFinial(&s.brass, fx, crownBaseY+0.068, lay.hoodD*0.34, 0.022, sideFinH)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Gothic Haunted Mansion Pendulum Clock
// ---------------------------------------------------------------------------

func mgrdfBuildGothic(s *mgrdfSlots, lay mgrdfLayout, opts mgrdfOptions, rng *rand.Rand) {
	W, D, H := lay.W, lay.D, lay.H

	// 1. Stepped buttressed dark-ebony plinth base.
	step1H := 0.055
	plinthBodyH := lay.baseTop - step1H - 0.055
	if plinthBodyH < 0.12 {
		plinthBodyH = 0.12
	}
	plinthMidY := step1H + plinthBodyH*0.5

	// Heavy stepped gothic plinth skirt grounded at y=0.
	s.trim.addBox([3]float64{0, step1H * 0.5, 0}, [3]float64{W * 1.04, step1H, D * 1.04}, 0)
	s.wood.addBox([3]float64{0, plinthMidY, 0}, [3]float64{W * 0.94, plinthBodyH, D * 0.94}, 0)

	// Diagonal corner buttresses on the plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (W * 0.47)
			bz := sz * (D * 0.47)
			s.trim.addBox([3]float64{bx, plinthMidY - 0.015, bz}, [3]float64{0.055, plinthBodyH * 0.92, 0.055}, 0)
			// Sloped buttress cap.
			s.trim.addCylinder([3]float64{bx, plinthMidY + plinthBodyH*0.44, bz}, [3]float64{bx, plinthMidY + plinthBodyH*0.56, bz}, 0.036, 0.008, 4, true, true)
		}
	}

	// Pointed gothic blind arch tracery on the front plinth panel.
	archZ := D*0.47 + 0.010
	archW := W * 0.56
	archBot := step1H + 0.035
	archSpring := step1H + plinthBodyH*0.56
	archApex := step1H + plinthBodyH*0.86
	for _, sx := range []float64{-1, 1} {
		s.trim.addCylinder([3]float64{sx * archW * 0.5, archBot, archZ}, [3]float64{sx * archW * 0.5, archSpring, archZ}, 0.012, 0.012, 6, true, true)
		s.trim.addArchRib([3]float64{sx * archW * 0.5, archSpring, archZ}, [3]float64{0, archApex, archZ}, 0.022, 0.012, 6)
	}
	s.iron.addTorus([3]float64{0, archSpring + (archApex-archSpring)*0.42, archZ + 0.004}, 0.036, 0.007, math.Pi*0.5, 0, 0, 12, 5)

	// Stepped gothic transition moulding to waist.
	s.trim.addBox([3]float64{0, lay.baseTop - 0.036, 0}, [3]float64{W * 1.00, 0.032, D * 1.00}, 0)
	s.trim.addBox([3]float64{0, lay.baseTop - 0.012, 0}, [3]float64{lay.waistW * 1.12, 0.024, lay.waistD * 1.12}, 0)

	// 2. Tall narrow waist trunk with pointed lancet tracery door.
	waistH := lay.waistTop - lay.baseTop
	waistMidY := lay.baseTop + waistH*0.5
	wallT := 0.030

	s.wood.addBox([3]float64{0, waistMidY, -lay.waistD*0.5 + wallT*0.5}, [3]float64{lay.waistW, waistH, wallT}, 0)
	s.wood.addBox([3]float64{-lay.waistW*0.5 + wallT*0.5, waistMidY, 0}, [3]float64{wallT, waistH, lay.waistD}, 0)
	s.wood.addBox([3]float64{lay.waistW*0.5 - wallT*0.5, waistMidY, 0}, [3]float64{wallT, waistH, lay.waistD}, 0)
	s.wood.addBox([3]float64{0, lay.baseTop + 0.012, 0}, [3]float64{lay.waistW, 0.024, lay.waistD}, 0)
	s.wood.addBox([3]float64{0, lay.waistTop - 0.012, 0}, [3]float64{lay.waistW, 0.024, lay.waistD}, 0)

	// Clustered gothic corner ribs along the waist.
	for _, sx := range []float64{-1, 1} {
		cx := sx * (lay.waistW*0.5 + 0.004)
		cz := lay.waistD*0.5 - 0.006
		s.trim.addCylinder([3]float64{cx, lay.baseTop, cz}, [3]float64{cx, lay.waistTop, cz}, 0.018, 0.018, 8, true, true)
		s.iron.addCylinder([3]float64{cx + sx*0.012, lay.baseTop + 0.02, cz - 0.010}, [3]float64{cx + sx*0.012, lay.waistTop - 0.02, cz - 0.010}, 0.008, 0.008, 6, true, true)
	}

	// Glazed pendulum door with gothic pointed lancet arch & quatrefoil tracery.
	doorW := lay.waistW - 0.08
	doorH := waistH - 0.06
	doorZ := lay.waistD*0.5 - 0.006
	stileW := 0.032
	s.trim.addBox([3]float64{-doorW*0.5 + stileW*0.5, waistMidY, doorZ}, [3]float64{stileW, doorH, 0.024}, 0)
	s.trim.addBox([3]float64{doorW*0.5 - stileW*0.5, waistMidY, doorZ}, [3]float64{stileW, doorH, 0.024}, 0)
	s.trim.addBox([3]float64{0, lay.baseTop + 0.048, doorZ}, [3]float64{doorW, 0.038, 0.024}, 0)
	s.trim.addBox([3]float64{0, lay.waistTop - 0.048, doorZ}, [3]float64{doorW, 0.038, 0.024}, 0)

	// Pointed tracery arch inside upper half of the pendulum door.
	tracSpringY := lay.waistTop - doorH*0.30
	tracApexY := lay.waistTop - 0.072
	for _, sx := range []float64{-1, 1} {
		s.iron.addArchRib(
			[3]float64{sx * (doorW*0.5 - stileW), tracSpringY, doorZ + 0.006},
			[3]float64{0, tracApexY, doorZ + 0.006},
			0.035, 0.008, 8,
		)
	}
	// Tracery oculus ring in the pointed arch apex.
	s.iron.addTorus([3]float64{0, tracSpringY + (tracApexY-tracSpringY)*0.44, doorZ + 0.006}, doorW*0.14, 0.006, math.Pi*0.5, 0, 0, 12, 5)
	// Translucent glass pane.
	s.glass.addBox([3]float64{0, waistMidY, doorZ - 0.002}, [3]float64{doorW - stileW*1.8, doorH - 0.08, 0.006}, 0)
	// Wrought-iron strap hinges & ring pull.
	for _, sy := range []float64{-0.32, 0.32} {
		s.iron.addBox([3]float64{-doorW*0.5 + 0.032, waistMidY + doorH*sy, doorZ + 0.015}, [3]float64{0.064, 0.016, 0.006}, 0)
	}
	s.iron.addTorus([3]float64{doorW*0.5 - stileW*0.5, waistMidY + 0.03, doorZ + 0.018}, 0.014, 0.0035, math.Pi*0.5, 0, 0, 10, 5)

	// Swinging brass lyre pendulum and 3 chime weights.
	mgrdfAddPendulum(s, lay, opts)
	mgrdfAddWeights(s, lay, rng)

	// 3. Upper bonnet hood with gothic colonnettes & eerie dial.
	hoodH := lay.hoodTop - lay.hoodBottom
	hoodMidY := lay.hoodBottom + hoodH*0.5
	s.trim.addBox([3]float64{0, lay.hoodBottom + 0.018, 0}, [3]float64{lay.hoodW * 0.96, 0.036, lay.hoodD * 0.96}, 0)
	s.wood.addBox([3]float64{0, hoodMidY, -lay.hoodD*0.5 + 0.016}, [3]float64{lay.hoodW * 0.94, hoodH - 0.04, 0.032}, 0)
	for _, sx := range []float64{-1, 1} {
		s.wood.addBox([3]float64{sx * (lay.hoodW*0.47 - 0.014), hoodMidY, -0.01}, [3]float64{0.026, hoodH - 0.05, lay.hoodD * 0.86}, 0)
		// Gothic lancet side window with iron mullions.
		s.iron.addTorus([3]float64{sx * (lay.hoodW*0.47 + 0.004), hoodMidY + 0.04, 0}, 0.042, 0.006, 0, math.Pi*0.5, 0, 10, 5)
	}
	s.wood.addBox([3]float64{0, lay.hoodTop - 0.016, 0}, [3]float64{lay.hoodW * 1.02, 0.032, lay.hoodD * 1.02}, 0)

	// Gothic fluted corner colonnettes.
	colBot := lay.hoodBottom + 0.036
	colTop := lay.hoodTop - 0.028
	for _, sx := range []float64{-1, 1} {
		mgrdfAddFlutedColumn(s, sx*(lay.hoodW*0.47), lay.hoodD*0.46, colBot, colTop, 0.022, false)
		mgrdfAddFlutedColumn(s, sx*(lay.hoodW*0.47), -lay.hoodD*0.44, colBot, colTop, 0.018, false)
	}

	// Glazed front hood bezel + dial & moonphase.
	s.iron.addTorus([3]float64{0, lay.dialCenterY, lay.hoodD*0.5 - 0.005}, lay.dialR*1.12, 0.015, math.Pi*0.5, 0, 0, 24, 8)
	s.glass.addDisc([3]float64{0, lay.dialCenterY, lay.hoodD*0.5 - 0.003}, lay.dialR*1.08, 0.005, 24)
	mgrdfAddDialAndHands(s, lay, opts)

	// 4. Tall Dark-Ebony Cathedral Spire Hood with Pointed Gable, Rose Tracery & Crocket Pinnacles.
	crownBaseY := lay.hoodTop
	crownH := H - crownBaseY
	if crownH < 0.30 {
		crownH = 0.30
	}
	s.trim.addBox([3]float64{0, crownBaseY + 0.018, 0}, [3]float64{lay.hoodW * 1.08, 0.036, lay.hoodD * 1.08}, 0)

	// Steep pointed gable pediment frame rising to 55% of crown height.
	gablePeakY := crownBaseY + crownH*0.56
	gableHalfW := lay.hoodW * 0.48
	for _, sx := range []float64{-1, 1} {
		// Front & rear raking gable beams.
		s.wood.addCylinder(
			[3]float64{sx * gableHalfW, crownBaseY + 0.034, lay.hoodD * 0.38},
			[3]float64{0, gablePeakY, lay.hoodD * 0.38},
			0.024, 0.020, 8, true, true,
		)
		s.wood.addCylinder(
			[3]float64{sx * gableHalfW, crownBaseY + 0.034, -lay.hoodD * 0.36},
			[3]float64{0, gablePeakY, -lay.hoodD * 0.36},
			0.022, 0.018, 8, true, true,
		)
		// Crocket buds along the front raking gable edges.
		for k := 1; k <= 3; k++ {
			t := float64(k) / 4.0
			cx := sx * gableHalfW * (1.0 - t)
			cy := (crownBaseY + 0.034) + (gablePeakY-(crownBaseY+0.034))*t
			s.trim.addSphere([3]float64{cx + sx*0.018, cy + 0.016, lay.hoodD * 0.38}, 0.014, 8, 6)
		}
	}
	// Gable tympanum rose-window tracery with subtle eerie glow core.
	roseY := crownBaseY + 0.036 + (gablePeakY-crownBaseY-0.036)*0.40
	roseR := math.Min(lay.hoodW*0.16, (gablePeakY-crownBaseY)*0.24)
	s.iron.addTorus([3]float64{0, roseY, lay.hoodD * 0.38}, roseR, 0.008, math.Pi*0.5, 0, 0, 14, 6)
	s.glow.addDisc([3]float64{0, roseY, lay.hoodD*0.38 - 0.004}, roseR*0.86, 0.006, 14)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		s.iron.addCylinder(
			[3]float64{0, roseY, lay.hoodD * 0.38},
			[3]float64{math.Cos(ang) * roseR, roseY + math.Sin(ang)*roseR, lay.hoodD * 0.38},
			0.004, 0.004, 6, true, true,
		)
	}

	// Central octagonal cathedral spire rising from gable peak to H.
	spireBaseY := crownBaseY + 0.036
	spireBodyTop := crownBaseY + crownH*0.88
	s.wood.addCylinder([3]float64{0, spireBaseY, 0}, [3]float64{0, gablePeakY * 0.99, 0}, lay.hoodW*0.20, lay.hoodW*0.12, 8, true, true)
	s.trim.addCylinder([3]float64{0, gablePeakY - 0.02, 0}, [3]float64{0, spireBodyTop, 0}, lay.hoodW*0.13, 0.014, 8, true, true)
	// Iron spire needle & gothic cross-finial reaching H.
	s.iron.addCylinder([3]float64{0, spireBodyTop, 0}, [3]float64{0, H, 0}, 0.010, 0.003, 8, true, true)
	s.iron.addCylinder([3]float64{-0.032, spireBodyTop + (H-spireBodyTop)*0.58, 0}, [3]float64{0.032, spireBodyTop + (H-spireBodyTop)*0.58, 0}, 0.005, 0.005, 6, true, true)

	// Four corner gothic pinnacles flanking the cathedral spire.
	pinH := crownH * 0.52
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (lay.hoodW * 0.48)
			pz := sz * (lay.hoodD * 0.42)
			s.trim.addBox([3]float64{px, crownBaseY + 0.036 + pinH*0.22, pz}, [3]float64{0.048, pinH * 0.44, 0.048}, 0)
			s.wood.addCylinder([3]float64{px, crownBaseY + 0.036 + pinH*0.44, pz}, [3]float64{px, crownBaseY + 0.036 + pinH, pz}, 0.026, 0.003, 6, true, true)
			s.iron.addSphere([3]float64{px, crownBaseY + 0.036 + pinH, pz}, 0.008, 6, 4)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Steampunk Brass Observatory Regulator Clock
// ---------------------------------------------------------------------------

func mgrdfBuildSteampunk(s *mgrdfSlots, lay mgrdfLayout, opts mgrdfOptions, rng *rand.Rand) {
	W, D, H := lay.W, lay.D, lay.H

	// 1. Heavy cast-iron & riveted walnut-bronze plinth with leveling feet & pressure gauges.
	footH := 0.055
	plinthBodyH := lay.baseTop - footH - 0.045
	if plinthBodyH < 0.12 {
		plinthBodyH = 0.12
	}
	plinthMidY := footH + plinthBodyH*0.5

	// Four machined brass leveling feet grounded at y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (W*0.5 - 0.05)
			fz := sz * (D*0.5 - 0.05)
			s.brass.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, 0.020, fz}, 0.042, 0.036, 12, true, true)
			s.iron.addCylinder([3]float64{fx, 0.020, fz}, [3]float64{fx, footH, fz}, 0.022, 0.028, 10, true, true)
		}
	}

	// Main riveted plinth chassis + iron corner plates + brass rivets.
	s.wood.addBox([3]float64{0, plinthMidY, 0}, [3]float64{W * 0.96, plinthBodyH, D * 0.96}, 0)
	s.iron.addBox([3]float64{0, footH + 0.014, 0}, [3]float64{W * 1.02, 0.028, D * 1.02}, 0)
	s.iron.addBox([3]float64{0, lay.baseTop - 0.022, 0}, [3]float64{W * 1.02, 0.044, D * 1.02}, 0)

	// Riveted brass corner bands and twin front pressure dials on plinth.
	for _, sx := range []float64{-1, 1} {
		for k := 0; k < 4; k++ {
			ry := footH + 0.045 + float64(k)*(plinthBodyH-0.09)/3.0
			s.brass.addSphere([3]float64{sx * (W*0.48 - 0.022), ry, D*0.48 + 0.004}, 0.007, 6, 4)
		}
		// Twin brass pressure dials on the plinth front face.
		gx := sx * (W * 0.22)
		gy := plinthMidY
		gz := D*0.48 + 0.012
		gR := math.Min(W*0.13, plinthBodyH*0.30)
		mgrdfAddPressureGauge(s, gx, gy, gz, gR, -0.6+float64(sx)*0.8)
	}
	// Copper manifold pipe connecting the two plinth pressure gauges.
	s.trim.addCylinder([3]float64{-W * 0.22, plinthMidY - 0.04, D*0.48 + 0.018}, [3]float64{W * 0.22, plinthMidY - 0.04, D*0.48 + 0.018}, 0.009, 0.009, 8, true, true)

	// 2. Exposed Brass-and-Copper Mechanical Skeleton Waist Trunk.
	waistH := lay.waistTop - lay.baseTop
	waistMidY := lay.baseTop + waistH*0.5

	// Four structural iron-and-brass corner posts (open skeleton sides so pendulum/weights/gears are visible).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (lay.waistW*0.5 - 0.018)
			pz := sz * (lay.waistD*0.5 - 0.018)
			s.iron.addCylinder([3]float64{px, lay.baseTop, pz}, [3]float64{px, lay.waistTop, pz}, 0.018, 0.018, 10, true, true)
			// Brass collar rings along each post.
			for _, frac := range []float64{0.18, 0.50, 0.82} {
				s.brass.addCylinder([3]float64{px, lay.baseTop + waistH*frac - 0.010, pz}, [3]float64{px, lay.baseTop + waistH*frac + 0.010, pz}, 0.024, 0.024, 10, true, true)
			}
		}
		// Diagonal brass X-bracing on the left and right open skeleton sides.
		sideX := sx * (lay.waistW*0.5 - 0.018)
		s.brass.addCylinder(
			[3]float64{sideX, lay.baseTop + 0.04, -lay.waistD*0.5 + 0.02},
			[3]float64{sideX, lay.waistTop - 0.04, lay.waistD*0.5 - 0.02},
			0.006, 0.006, 6, true, true,
		)
		s.brass.addCylinder(
			[3]float64{sideX, lay.baseTop + 0.04, lay.waistD*0.5 - 0.02},
			[3]float64{sideX, lay.waistTop - 0.04, -lay.waistD*0.5 + 0.02},
			0.006, 0.006, 6, true, true,
		)
		// External copper steam/conduit pipe running vertically alongside each side.
		pipeX := sx * (lay.waistW*0.5 + 0.022)
		s.trim.addCylinder([3]float64{pipeX, lay.baseTop - 0.02, 0}, [3]float64{pipeX, lay.hoodBottom + 0.14, 0}, 0.011, 0.011, 10, true, true)
		// Pipe elbow brackets into chassis.
		for _, py := range []float64{lay.baseTop + 0.12, waistMidY, lay.waistTop - 0.10} {
			s.brass.addCylinder([3]float64{sx * (lay.waistW*0.5 - 0.018), py, 0}, [3]float64{pipeX, py, 0}, 0.008, 0.008, 6, true, true)
		}
	}

	// Open skeleton back cross-frame + translucent glazed front inspection door.
	s.iron.addBox([3]float64{0, lay.baseTop + 0.014, 0}, [3]float64{lay.waistW, 0.028, lay.waistD}, 0)
	s.iron.addBox([3]float64{0, lay.waistTop - 0.014, 0}, [3]float64{lay.waistW, 0.028, lay.waistD}, 0)
	doorZ := lay.waistD*0.5 - 0.006
	s.glass.addBox([3]float64{0, waistMidY, doorZ}, [3]float64{lay.waistW - 0.07, waistH - 0.07, 0.006}, 0)
	// Brass door trim rails.
	s.brass.addBox([3]float64{0, lay.baseTop + 0.036, doorZ + 0.004}, [3]float64{lay.waistW - 0.04, 0.018, 0.014}, 0)
	s.brass.addBox([3]float64{0, lay.waistTop - 0.036, doorZ + 0.004}, [3]float64{lay.waistW - 0.04, 0.018, 0.014}, 0)

	// Interlocking visible brass clockwork gears in the upper waist escapement chamber.
	gearZ := -lay.waistD * 0.22
	g1R := math.Min(lay.waistW*0.24, 0.095)
	g2R := g1R * 0.68
	g3R := g1R * 0.54
	g1Y := lay.waistTop - g1R*1.45
	s.brass.addGear([3]float64{-g1R * 0.32, g1Y, gearZ}, g1R, 0.016, 16, 0.12)
	s.trim.addGear([3]float64{g1R*0.68 + g2R*0.58, g1Y - g1R*0.48, gearZ + 0.004}, g2R, 0.014, 12, 0.35)
	s.brass.addGear([3]float64{-g1R * 0.72, g1Y - g1R*1.25, gearZ + 0.008}, g3R, 0.014, 10, 0.20)
	// Horizontal steel gear axles spanning front-to-back of skeleton frame.
	s.iron.addCylinder([3]float64{-g1R * 0.32, g1Y, -lay.waistD * 0.44}, [3]float64{-g1R * 0.32, g1Y, gearZ + 0.025}, 0.006, 0.006, 8, true, true)
	s.iron.addCylinder([3]float64{g1R*0.68 + g2R*0.58, g1Y - g1R*0.48, -lay.waistD * 0.44}, [3]float64{g1R*0.68 + g2R*0.58, g1Y - g1R*0.48, gearZ + 0.025}, 0.005, 0.005, 8, true, true)

	// Swinging brass lyre pendulum and 3 chime weights.
	mgrdfAddPendulum(s, lay, opts)
	mgrdfAddWeights(s, lay, rng)

	// 3. Upper Skeleton Observatory Bonnet Hood with Exposed Gears & Fluted Brass Columns.
	hoodH := lay.hoodTop - lay.hoodBottom
	hoodMidY := lay.hoodBottom + hoodH*0.5
	s.iron.addBox([3]float64{0, lay.hoodBottom + 0.018, 0}, [3]float64{lay.hoodW * 1.02, 0.036, lay.hoodD * 1.02}, 0)
	s.iron.addBox([3]float64{0, lay.hoodTop - 0.018, 0}, [3]float64{lay.hoodW * 1.02, 0.036, lay.hoodD * 1.02}, 0)

	// Open-frame rear brass gear train visible behind the dial.
	s.brass.addGear([3]float64{0, lay.dialCenterY, -0.02}, lay.dialR*0.92, 0.018, 20, 0.08)
	s.trim.addGear([3]float64{lay.dialR * 0.78, lay.dialCenterY + lay.dialR*0.55, -0.04}, lay.dialR*0.48, 0.015, 12, 0.25)
	s.brass.addGear([3]float64{-lay.dialR * 0.78, lay.dialCenterY + lay.dialR*0.55, -0.04}, lay.dialR*0.48, 0.015, 12, 0.42)

	// Fluted brass-and-copper corner columns around the bonnet hood.
	colBot := lay.hoodBottom + 0.036
	colTop := lay.hoodTop - 0.036
	for _, sx := range []float64{-1, 1} {
		mgrdfAddFlutedColumn(s, sx*(lay.hoodW*0.46), lay.hoodD*0.44, colBot, colTop, 0.022, true)
		mgrdfAddFlutedColumn(s, sx*(lay.hoodW*0.46), -lay.hoodD*0.44, colBot, colTop, 0.020, true)
		// Side translucent glass panels on the observatory hood.
		s.glass.addBox([3]float64{sx * (lay.hoodW * 0.46), hoodMidY, 0}, [3]float64{0.006, hoodH - 0.10, lay.hoodD * 0.72}, 0)
	}

	// Front riveted brass dial bezel + glass lens + dial, hands & moonphase.
	s.brass.addTorus([3]float64{0, lay.dialCenterY, lay.hoodD*0.5 - 0.006}, lay.dialR*1.12, 0.018, math.Pi*0.5, 0, 0, 24, 8)
	s.glass.addDisc([3]float64{0, lay.dialCenterY, lay.hoodD*0.5 - 0.004}, lay.dialR*1.08, 0.005, 24)
	mgrdfAddDialAndHands(s, lay, opts)

	// 4. Steampunk Observatory Dome Crown, Interlocking Top Gears & Glowing Amber Vacuum Tubes.
	crownBaseY := lay.hoodTop
	crownH := H - crownBaseY
	if crownH < 0.18 {
		crownH = 0.18
	}

	// Central brass observatory dome ribs + armillary rings + finial spire reaching H.
	domeR := math.Min(lay.hoodW*0.30, crownH*0.58)
	domeCenterY := crownBaseY + domeR*0.18
	for i := 0; i < 4; i++ {
		rotY := float64(i) * math.Pi / 4.0
		s.brass.addTorus([3]float64{0, domeCenterY, 0}, domeR, 0.009, 0, rotY, math.Pi*0.5, 20, 6)
	}
	s.trim.addTorus([3]float64{0, domeCenterY + domeR*0.25, 0}, domeR*0.92, 0.010, 0, 0, 0, 20, 6)
	// Central spire needle reaching H.
	spireStart := domeCenterY + domeR*0.92
	if spireStart < H-0.04 {
		mgrdfAddSpireFinial(&s.brass, 0, spireStart, 0, 0.022, H-spireStart)
	}

	// Glowing amber vacuum tubes mounted on left and right hood shoulders (4 tubes total: 2 front, 2 rear).
	tubeH := math.Min(crownH*0.62, 0.14)
	tubeR := 0.022
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.26, 0.28} {
			tx := sx * (lay.hoodW * 0.42)
			tz := sz * lay.hoodD
			mgrdfAddVacuumTube(s, tx, crownBaseY, tz, tubeR, tubeH)
		}
	}
	// Extra glowing amber vacuum tube on each waist shoulder bracket.
	for _, sx := range []float64{-1, 1} {
		tx := sx * (lay.waistW*0.5 + 0.045)
		ty := lay.baseTop + 0.015
		s.iron.addBox([3]float64{sx * (lay.waistW*0.5 + 0.025), ty, 0.05}, [3]float64{0.06, 0.016, 0.05}, 0)
		mgrdfAddVacuumTube(s, tx, ty+0.008, 0.05, 0.016, 0.085)
	}
}

// mgrdfAddPressureGauge adds a small round brass-bezeled pressure dial facing +Z.
func mgrdfAddPressureGauge(s *mgrdfSlots, cx, cy, cz, radius, needleAng float64) {
	s.brass.addDisc([3]float64{cx, cy, cz}, radius*1.08, 0.016, 16)
	s.dial.addDisc([3]float64{cx, cy, cz + 0.009}, radius*0.92, 0.004, 16)
	s.brass.addTorus([3]float64{cx, cy, cz + 0.011}, radius*0.98, radius*0.12, math.Pi*0.5, 0, 0, 16, 6)
	// Pressure needle.
	dx, dy := math.Sin(needleAng), math.Cos(needleAng)
	s.iron.addTiltedBox(
		[3]float64{cx + dx*radius*0.24, cy + dy*radius*0.24, cz + 0.013},
		[3]float64{radius * 0.10, radius * 0.72, 0.003},
		0, 0, -needleAng,
	)
	s.glass.addDisc([3]float64{cx, cy, cz + 0.016}, radius*0.94, 0.003, 14)
}

// mgrdfAddVacuumTube adds a steampunk brass-socketed glass vacuum tube with a glowing amber filament core.
func mgrdfAddVacuumTube(s *mgrdfSlots, x, yBase, z, radius, height float64) {
	sockH := height * 0.24
	// Brass socket collar.
	s.brass.addCylinder([3]float64{x, yBase, z}, [3]float64{x, yBase + sockH, z}, radius*1.22, radius*1.12, 12, true, true)
	// Internal glowing amber filament core (emissive zeroed when -lit=false).
	s.glow.addCylinder([3]float64{x, yBase + sockH*0.9, z}, [3]float64{x, yBase + height*0.78, z}, radius*0.42, radius*0.36, 10, true, true)
	s.glow.addSphere([3]float64{x, yBase + height*0.78, z}, radius*0.38, 8, 6)
	// Outer translucent glass bulb + domed top.
	s.glass.addCylinder([3]float64{x, yBase + sockH, z}, [3]float64{x, yBase + height*0.84, z}, radius, radius, 12, false, false)
	s.glass.addSphere([3]float64{x, yBase + height*0.84, z}, radius, 10, 6)
	// Copper anode tip cap.
	s.trim.addCylinder([3]float64{x, yBase + height*0.84 + radius*0.88, z}, [3]float64{x, yBase + height*0.84 + radius*1.28, z}, radius*0.24, radius*0.08, 8, true, true)
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (mgrdfBuilder)
// ---------------------------------------------------------------------------

type mgrdfBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mgrdfBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mgrdfNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mgrdfBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mgrdfBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mgrdfBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mgrdfBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func (b *mgrdfBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

// addTiltedBox adds a box rotated by R_y(rotY) * R_x(rotX) * R_z(rotZ).
func (b *mgrdfBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	type faceSpec struct {
		n [3]float64
		v [4][3]float64
	}
	faces := [6]faceSpec{
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, -hz}, {-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mgrdfRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mgrdfRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mgrdfBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := [3]float64{center[0] + nx*radius, center[1] + ny*radius, center[2] + nz*radius}
			b.addVert(p, [3]float64{nx, ny, nz}, u, v)
		}
	}
	stride := uint32(slices + 1)
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, c, d, e)
		}
	}
}

func (b *mgrdfBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mgrdfSub3(p1, p0)
	length := mgrdfLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mgrdfScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mgrdfDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mgrdfNorm3(mgrdfCross3(ref, up))
	vAxis := mgrdfCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mgrdfAdd3(mgrdfScale3(uAxis, ca), mgrdfScale3(vAxis, sa))
		n := mgrdfNorm3(mgrdfAdd3(radDir, mgrdfScale3(up, slope)))
		q0 := mgrdfAdd3(p0, mgrdfScale3(radDir, r0))
		q1 := mgrdfAdd3(p1, mgrdfScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mgrdfScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mgrdfAdd3(mgrdfScale3(uAxis, ca), mgrdfScale3(vAxis, sa))
			b.addVert(mgrdfAdd3(p0, mgrdfScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := up
		cID := b.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mgrdfAdd3(mgrdfScale3(uAxis, ca), mgrdfScale3(vAxis, sa))
			b.addVert(mgrdfAdd3(p1, mgrdfScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addDisc adds a thin circular disc oriented in the XY plane facing +Z.
func (b *mgrdfBuilder) addDisc(center [3]float64, radius, thickness float64, sides int) {
	halfT := thickness * 0.5
	b.addCylinder(
		[3]float64{center[0], center[1], center[2] - halfT},
		[3]float64{center[0], center[1], center[2] + halfT},
		radius, radius, sides, true, true,
	)
}

// addGear adds a procedural toothed clockwork cogwheel in the XY plane facing +Z.
func (b *mgrdfBuilder) addGear(center [3]float64, pitchR, thickness float64, teeth int, rotZ float64) {
	if teeth < 6 {
		teeth = 6
	}
	// Outer rim ring and central hub.
	rimR := pitchR * 0.88
	b.addTorus(center, rimR, pitchR*0.10, math.Pi*0.5, 0, 0, teeth*2, 6)
	b.addDisc(center, pitchR*0.24, thickness*1.35, 12)
	// Four radial spokes connecting hub to rim.
	for i := 0; i < 4; i++ {
		ang := rotZ + float64(i)*math.Pi*0.5
		b.addTiltedBox(center, [3]float64{pitchR * 0.11, rimR * 1.88, thickness * 0.72}, 0, 0, ang)
	}
	// Gear teeth around the perimeter.
	toothH := pitchR * 0.22
	toothW := (2.0 * math.Pi * pitchR / float64(teeth)) * 0.44
	for i := 0; i < teeth; i++ {
		ang := rotZ + float64(i)*2.0*math.Pi/float64(teeth)
		tx := center[0] + math.Sin(ang)*(pitchR*0.97)
		ty := center[1] + math.Cos(ang)*(pitchR*0.97)
		b.addTiltedBox([3]float64{tx, ty, center[2]}, [3]float64{toothW, toothH, thickness}, 0, 0, -ang)
	}
}

func (b *mgrdfBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
	if len(profile) < 2 || sides < 6 {
		return
	}
	base := uint32(len(b.pos))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case j == len(profile)-1:
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		v := float64(j) / float64(len(profile)-1)
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{center[0] + ca*r, center[1] + y, center[2] + sa*r}
			n := [3]float64{ca * dy, -dr, sa * dy}
			if mgrdfLen3(n) < 1e-7 {
				n = [3]float64{ca, 0, sa}
			}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(sides + 1)
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < sides; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mgrdfBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 5 {
		tubeSegs = 5
	}
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			rp := mgrdfRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mgrdfRotXYZ(ln, tiltX, tiltY, tiltZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			b.addVert(p, rn, u, v)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, c, d, e)
		}
	}
}

func (b *mgrdfBuilder) addArchRib(p0, p1 [3]float64, bulgeY, thickness float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		arc := 4.0 * t * (1.0 - t) * bulgeY
		cur := [3]float64{
			p0[0] + (p1[0]-p0[0])*t,
			p0[1] + (p1[1]-p0[1])*t + arc,
			p0[2] + (p1[2]-p0[2])*t,
		}
		b.addCylinder(prev, cur, thickness, thickness, 8, i == 1, i == segs)
		prev = cur
	}
}

// ---------------------------------------------------------------------------
// Small Vector Math Helpers
// ---------------------------------------------------------------------------

func mgrdfRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = c*x-s*y, s*x+c*y
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = c*y-s*z, s*y+c*z
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = c*x+s*z, -s*x+c*z
	}
	return [3]float64{x, y, z}
}

func mgrdfAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgrdfSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgrdfScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgrdfDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgrdfCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgrdfLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgrdfNorm3(a [3]float64) [3]float64 {
	l := mgrdfLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mgrdfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
