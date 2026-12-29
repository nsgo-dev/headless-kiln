package meshai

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

const (
	maircDefaultStyle    = "split"
	maircDefaultBrackets = true
	maircDefaultSeed     = int64(1)

	maircMinWidth  = 0.35
	maircMaxWidth  = 4.50
	maircMinDepth  = 0.22
	maircMaxDepth  = 2.50
	maircMinHeight = 0.28
	maircMaxHeight = 3.00
)

var MeshairconditionerCommand = &clikit.Command{
	Name:    "meshairconditioner",
	Summary: "Generate procedural exterior HVAC split-system condenser, rooftop dual-fan chiller, and retro window-mount air-conditioner GLBs",
	Define:  maircDefine,
}

type maircOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Brackets bool
	Material string
	Seed     int64
}

type maircReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Brackets  bool       `json:"brackets"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type maircResult struct {
	clikit.Result
	maircReport
}

func maircStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "rooftop":
		return 1.90, 0.95, 1.25
	case "window":
		return 0.64, 0.56, 0.42
	default: // split
		return 0.86, 0.34, 0.62
	}
}

func maircDefaultMaterialForStyle(style string) string {
	switch style {
	case "rooftop":
		return "galvanized"
	case "window":
		return "beige"
	default: // split
		return "white"
	}
}

func maircValidStyle(style string) bool {
	switch style {
	case "split", "rooftop", "window":
		return true
	default:
		return false
	}
}

func maircValidMaterial(mat string) bool {
	switch mat {
	case "white", "beige", "galvanized", "weathered", "dark":
		return true
	default:
		return false
	}
}

func maircDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		brackets bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", maircDefaultStyle, "air-conditioner `style`: split, rooftop, or window")
	fs.Float64Var(&width, "width", 0, "cabinet `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "cabinet `height` in meters (0 = style default)")
	fs.BoolVar(&brackets, "brackets", maircDefaultBrackets, "include L-shaped steel mounting brackets and support hardware")
	fs.StringVar(&material, "material", "", "cabinet `material` preset: white, beige, galvanized, weathered, or dark (empty uses style default)")
	fs.Int64Var(&seed, "seed", maircDefaultSeed, "deterministic PRNG `seed` for fan angle and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airconditioner takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airconditioner needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !maircValidStyle(style) {
			return clikit.Usagef("-style must be split, rooftop, or window, got %q", style)
		}

		defW, defD, defH := maircStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < maircMinWidth || width > maircMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", maircMinWidth, maircMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < maircMinDepth || depth > maircMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", maircMinDepth, maircMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < maircMinHeight || height > maircMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", maircMinHeight, maircMaxHeight, height)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = maircDefaultMaterialForStyle(style)
		} else if !maircValidMaterial(material) {
			return clikit.Usagef("-material must be white, beige, galvanized, weathered, or dark, got %q", material)
		}

		opts := maircOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Brackets: brackets,
			Material: material,
			Seed:     seed,
		}

		rep, err := maircWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := maircResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshairconditioner"},
			maircReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, brackets=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Brackets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// maircSlots groups the 8 PBR material buckets for an air-conditioner unit.
type maircSlots struct {
	cabinet    maircBuilder // painted or galvanized sheet-metal cabinet housing, top cap, front fascia
	grille     maircBuilder // circular wire safety fan cage, fan shroud ring, louvered intake/discharge vents
	fan        maircBuilder // multi-blade axial fan rotor, motor hub, shroud interior backing
	coil       maircBuilder // aluminum heat-exchanger condenser coil fin banks
	copper     maircBuilder // bare copper refrigerant tubing, brass service valves, flare nuts
	insulation maircBuilder // black elastomeric pipe insulation, rubber vibration pads, flex conduit
	steel      maircBuilder // L-shaped steel mounting brackets, gussets, bolts, service disconnect box
	accent     maircBuilder // brand badge, rating nameplate, disconnect handle, control dials
}

func maircBuild(opts maircOptions) (*scenemodel.Built, maircReport, error) {
	if !maircValidStyle(opts.Style) {
		return nil, maircReport{}, fmt.Errorf("gen mesh airconditioner: unknown style %q", opts.Style)
	}
	if opts.Width < maircMinWidth || opts.Width > maircMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, maircReport{}, fmt.Errorf("gen mesh airconditioner: width must be in [%.2f, %.2f]", maircMinWidth, maircMaxWidth)
	}
	if opts.Depth < maircMinDepth || opts.Depth > maircMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, maircReport{}, fmt.Errorf("gen mesh airconditioner: depth must be in [%.2f, %.2f]", maircMinDepth, maircMaxDepth)
	}
	if opts.Height < maircMinHeight || opts.Height > maircMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, maircReport{}, fmt.Errorf("gen mesh airconditioner: height must be in [%.2f, %.2f]", maircMinHeight, maircMaxHeight)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = maircDefaultMaterialForStyle(opts.Style)
	}
	if !maircValidMaterial(matPreset) {
		return nil, maircReport{}, fmt.Errorf("gen mesh airconditioner: unknown material %q", opts.Material)
	}
	opts.Material = matPreset

	rng := rand.New(rand.NewSource(opts.Seed))
	var s maircSlots

	switch opts.Style {
	case "split":
		maircBuildSplit(&s, opts, rng)
	case "rooftop":
		maircBuildRooftop(&s, opts, rng)
	case "window":
		maircBuildWindow(&s, opts, rng)
	}

	builders := []*maircBuilder{
		&s.cabinet,
		&s.grille,
		&s.fan,
		&s.coil,
		&s.copper,
		&s.insulation,
		&s.steel,
		&s.accent,
	}

	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, maircReport{}, errors.New("gen mesh airconditioner: generated empty geometry")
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

	mats := maircMaterials(opts.Material)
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

	nodeName := "airconditioner_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, maircReport{}, fmt.Errorf("gen mesh airconditioner: attach node: %w", err)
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

	rep := maircReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Brackets:  opts.Brackets,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: maircCleanVec3(bMin),
		BoundsMax: maircCleanVec3(bMax),
	}
	return built, rep, nil
}

func maircWriteGLB(outPath string, opts maircOptions) (maircReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return maircReport{}, errors.New("gen mesh airconditioner: output path is required")
	}

	built, rep, err := maircBuild(opts)
	if err != nil {
		return maircReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return maircReport{}, fmt.Errorf("gen mesh airconditioner: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return maircReport{}, fmt.Errorf("gen mesh airconditioner: mkdir: %w", err)
	}
	if err := maircWriteFileAtomic(outPath, glbBytes); err != nil {
		return maircReport{}, fmt.Errorf("gen mesh airconditioner: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func maircWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshairconditioner-*.tmp")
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

// maircMaterials returns the 8 PBR materials ordered as:
// [0] cabinet, [1] grille, [2] fan, [3] coil, [4] copper, [5] insulation, [6] steel, [7] accent.
func maircMaterials(preset string) [8]scenemodel.Material {
	cabCol := math3d.Vec4{X: 0.86, Y: 0.86, Z: 0.83, W: 1} // powder-coated off-white enamel
	cabMetal := float32(0.18)
	cabRough := float32(0.42)

	grilleCol := math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.27, W: 1} // dark painted wire/louver steel
	grilleMetal := float32(0.55)
	grilleRough := float32(0.44)

	steelCol := math3d.Vec4{X: 0.54, Y: 0.56, Z: 0.58, W: 1} // galvanized bracket steel
	steelMetal := float32(0.78)
	steelRough := float32(0.38)

	switch preset {
	case "beige":
		cabCol = math3d.Vec4{X: 0.81, Y: 0.76, Z: 0.65, W: 1} // retro warm almond/beige enamel
		cabMetal = 0.14
		cabRough = 0.48
		grilleCol = math3d.Vec4{X: 0.44, Y: 0.40, Z: 0.34, W: 1}
		grilleMetal = 0.25
		grilleRough = 0.54
	case "galvanized":
		cabCol = math3d.Vec4{X: 0.62, Y: 0.64, Z: 0.66, W: 1} // industrial galvanized sheet steel
		cabMetal = 0.82
		cabRough = 0.36
		grilleCol = math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.38, W: 1}
		grilleMetal = 0.72
		grilleRough = 0.40
	case "weathered":
		cabCol = math3d.Vec4{X: 0.67, Y: 0.64, Z: 0.58, W: 1} // sun-faded dusty chalky enamel
		cabMetal = 0.12
		cabRough = 0.76
		grilleCol = math3d.Vec4{X: 0.31, Y: 0.27, Z: 0.24, W: 1} // slightly oxidized dark steel
		grilleMetal = 0.48
		grilleRough = 0.68
		steelCol = math3d.Vec4{X: 0.46, Y: 0.43, Z: 0.39, W: 1}
		steelMetal = 0.62
		steelRough = 0.62
	case "dark":
		cabCol = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1} // matte charcoal architectural steel
		cabMetal = 0.32
		cabRough = 0.46
		grilleCol = math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1}
		grilleMetal = 0.58
		grilleRough = 0.42
		steelCol = math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.27, W: 1}
		steelMetal = 0.70
		steelRough = 0.44
	}

	return [8]scenemodel.Material{
		{Name: "ac_cabinet", DoubleSided: true, BaseColor: cabCol, Metallic: cabMetal, Roughness: cabRough},
		{Name: "ac_grille", BaseColor: grilleCol, Metallic: grilleMetal, Roughness: grilleRough},
		{Name: "ac_fan", BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1}, Metallic: 0.12, Roughness: 0.45},
		{Name: "ac_coil", BaseColor: math3d.Vec4{X: 0.68, Y: 0.70, Z: 0.73, W: 1}, Metallic: 0.86, Roughness: 0.32},
		{Name: "ac_copper", BaseColor: math3d.Vec4{X: 0.82, Y: 0.47, Z: 0.29, W: 1}, Metallic: 0.92, Roughness: 0.28},
		{Name: "ac_insulation", BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1}, Metallic: 0.02, Roughness: 0.86},
		{Name: "ac_steel", BaseColor: steelCol, Metallic: steelMetal, Roughness: steelRough},
		{Name: "ac_accent", BaseColor: math3d.Vec4{X: 0.76, Y: 0.20, Z: 0.16, W: 1}, Metallic: 0.18, Roughness: 0.36},
	}
}

// ---------------------------------------------------------------------------
// Style 1: Wall-Mounted Split-System Outdoor Condenser Box
// ---------------------------------------------------------------------------

func maircBuildSplit(s *maircSlots, opts maircOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseY := 0.04 // clearance for rubber feet / mounting rail

	// Main sheet-metal chassis core (slightly inset behind front/side/rear details).
	bodyH := h - 0.03
	bodyCY := baseY + bodyH*0.5
	s.cabinet.addBox([3]float64{0, bodyCY, 0}, w, bodyH, d)

	// Stamped overhanging top rain lid with beveled perimeter lip.
	lidH := 0.028
	s.cabinet.addBox([3]float64{0, baseY + bodyH + lidH*0.5, 0}, w+0.020, lidH, d+0.020)
	s.cabinet.addBox([3]float64{0, baseY + bodyH + lidH + 0.005, 0}, w-0.020, 0.010, d-0.020)

	// Bottom folded base pan & rubber anti-vibration feet.
	panH := 0.022
	s.cabinet.addBox([3]float64{0, baseY + panH*0.5, 0}, w+0.014, panH, d+0.012)
	footX := w * 0.34
	footZ := d * 0.36
	for _, sx := range []float64{-1, 1} {
		// Lower mounting foot channels.
		s.steel.addBox([3]float64{sx * footX, baseY - 0.010, 0}, 0.055, 0.020, d+0.036)
		for _, sz := range []float64{-1, 1} {
			s.insulation.addCylinder(
				[3]float64{sx * footX, baseY - 0.030, sz * footZ},
				[3]float64{sx * footX, baseY - 0.018, sz * footZ},
				0.022, 0.022, 10, true, true,
			)
		}
	}

	// Front panel trim seam & right-side compressor service cover plate.
	frontZ := d * 0.5
	seamX := w * 0.22
	s.cabinet.addBox([3]float64{seamX, bodyCY, frontZ + 0.003}, 0.008, bodyH-0.03, 0.006)
	// Right-side recessed access panel with grip indent.
	panelW := w*0.5 - seamX - 0.025
	if panelW > 0.08 {
		panelCX := seamX + 0.012 + panelW*0.5
		s.cabinet.addBox([3]float64{panelCX, bodyCY, frontZ + 0.005}, panelW, bodyH-0.06, 0.010)
		// Brand badge & rating decal on upper right front fascia.
		s.accent.addBox([3]float64{panelCX, baseY + bodyH*0.76, frontZ + 0.013}, math.Min(panelW*0.68, 0.14), 0.028, 0.006)
		s.grille.addBox([3]float64{panelCX, baseY + bodyH*0.66, frontZ + 0.012}, math.Min(panelW*0.52, 0.10), 0.012, 0.005)
	}

	// Recessed circular fan shroud, multi-blade axial fan rotor, and circular wire safety cage (+Z face).
	fanR := math.Min(bodyH*0.37, (w*0.5+seamX)*0.40)
	fanCX := -w*0.5 + (w*0.5+seamX)*0.50
	fanCY := baseY + bodyH*0.52
	fanPhase := rng.Float64() * 2.0 * math.Pi
	bladeCount := 3 + rng.Intn(2) // 3 or 4 wide axial blades
	maircAddFanAssemblyZ(s, [3]float64{fanCX, fanCY, frontZ}, +1, fanR, bladeCount, fanPhase)

	// Side louvered fin intake vents on left (-X) face with internal aluminum condenser coil bank.
	leftLouverW := d * 0.74
	leftLouverH := bodyH * 0.76
	maircAddLouverVentX(s, -w*0.5, bodyCY, 0, -1, leftLouverW, leftLouverH, 11)

	// Rear louvered condenser coil intake on back (-Z) face.
	rearLouverW := w * 0.78
	rearLouverH := bodyH * 0.78
	maircAddLouverVentZ(s, -w*0.06, bodyCY, -d*0.5, -1, rearLouverW, rearLouverH, 12)

	// Right-side (+X) service valve manifold, insulated copper refrigerant line bundle, and service disconnect box.
	rightX := w * 0.5
	maircAddSplitServiceAndLines(s, rightX, baseY, bodyH, d, rng)

	// L-shaped steel wall-mounting brackets under the condenser.
	if opts.Brackets {
		maircAddWallBrackets(s, footX, baseY-0.030, -d*0.5, d, math.Min(bodyH*0.58, 0.38))
	}
}

func maircAddSplitServiceAndLines(s *maircSlots, rightX, baseY, bodyH, d float64, rng *rand.Rand) {
	// Protective valve cover hood on lower-right side (+X).
	hoodH := math.Min(bodyH*0.34, 0.21)
	hoodD := math.Min(d*0.44, 0.15)
	hoodCY := baseY + hoodH*0.5 + 0.04
	hoodCZ := -d * 0.14
	s.cabinet.addBox([3]float64{rightX + 0.022, hoodCY + hoodH*0.26, hoodCZ}, 0.046, hoodH*0.48, hoodD)
	// Fastener bolts on cover.
	s.steel.addCylinder([3]float64{rightX + 0.044, hoodCY + hoodH*0.40, hoodCZ + hoodD*0.32}, [3]float64{rightX + 0.050, hoodCY + hoodH*0.40, hoodCZ + hoodD*0.32}, 0.005, 0.005, 6, true, true)
	s.steel.addCylinder([3]float64{rightX + 0.044, hoodCY + hoodH*0.40, hoodCZ - hoodD*0.32}, [3]float64{rightX + 0.050, hoodCY + hoodH*0.40, hoodCZ - hoodD*0.32}, 0.005, 0.005, 6, true, true)

	// Two brass/copper service valves (suction + liquid) protruding below the hood.
	valveY1 := hoodCY - hoodH*0.10
	valveY2 := hoodCY - hoodH*0.32
	for idx, vy := range []float64{valveY1, valveY2} {
		vz := hoodCZ + float64(idx)*0.034 - 0.017
		rPipe := 0.011
		if idx == 0 {
			rPipe = 0.014
		}
		// Valve body & hex flare nut.
		s.copper.addCylinder([3]float64{rightX, vy, vz}, [3]float64{rightX + 0.052, vy, vz}, rPipe*1.15, rPipe*1.15, 8, true, true)
		s.copper.addCylinder([3]float64{rightX + 0.030, vy, vz}, [3]float64{rightX + 0.044, vy, vz}, rPipe*1.55, rPipe*1.55, 6, true, true)
		// Bare copper bend leaving valve before entering black foam insulation.
		p0 := [3]float64{rightX + 0.050, vy, vz}
		p1 := [3]float64{rightX + 0.092, vy - 0.018, vz - 0.015}
		p2 := [3]float64{rightX + 0.112, vy - 0.055, vz - 0.045}
		maircAddPipePath(&s.copper, [][3]float64{p0, p1, p2}, rPipe*0.72, 10)

		// Insulated refrigerant line continuing back toward the wall (-Z) and up into wall penetration.
		jiggle := (rng.Float64() - 0.5) * 0.012
		insR := rPipe * 1.48
		wallZ := -d*0.5 - 0.06
		q0 := p2
		q1 := [3]float64{rightX + 0.118 + jiggle, baseY + 0.02, -d * 0.36}
		q2 := [3]float64{rightX + 0.108 + jiggle, baseY + 0.05, wallZ + 0.03}
		q3 := [3]float64{rightX + 0.102 + jiggle, baseY + bodyH*0.42, wallZ + 0.01}
		q4 := [3]float64{rightX + 0.102 + jiggle, baseY + bodyH*0.48, wallZ - 0.05}
		maircAddPipePath(&s.insulation, [][3]float64{q0, q1, q2, q3, q4}, insR, 10)
	}

	// Clamp straps binding the insulated line bundle together.
	wallZ := -d*0.5 - 0.06
	s.steel.addBox([3]float64{rightX + 0.105, baseY + bodyH*0.24, wallZ + 0.02}, 0.046, 0.016, 0.052)
	s.steel.addBox([3]float64{rightX + 0.105, baseY + bodyH*0.38, wallZ + 0.01}, 0.046, 0.016, 0.052)

	// Wall-mounted NEMA Service Disconnect Box to the upper-right-rear of the condenser.
	boxW := 0.13
	boxH := 0.18
	boxD := 0.085
	boxX := rightX + 0.19
	boxY := baseY + bodyH*0.74
	boxZ := -d*0.5 + boxD*0.5 - 0.015
	maircAddDisconnectBox(s, [3]float64{boxX, boxY, boxZ}, boxW, boxH, boxD)

	// Flexible liquid-tight electrical conduit whip from disconnect box bottom into condenser side knockout.
	whip := [][3]float64{
		{boxX - 0.015, boxY - boxH*0.5, boxZ},
		{boxX - 0.020, boxY - boxH*0.5 - 0.08, boxZ + 0.02},
		{rightX + 0.085, boxY - boxH*0.5 - 0.11, boxZ + 0.06},
		{rightX + 0.025, boxY - boxH*0.5 - 0.07, boxZ + 0.09},
		{rightX, boxY - boxH*0.5 - 0.06, boxZ + 0.09},
	}
	maircAddPipePath(&s.insulation, whip, 0.013, 8)
	// Brass/steel conduit fittings at both ends.
	s.steel.addCylinder(whip[0], [3]float64{whip[0][0], whip[0][1] - 0.022, whip[0][2]}, 0.018, 0.018, 8, true, true)
	s.steel.addCylinder([3]float64{rightX, whip[4][1], whip[4][2]}, [3]float64{rightX + 0.022, whip[4][1], whip[4][2]}, 0.018, 0.018, 8, true, true)

	// Rating nameplate on right side above valve hood.
	s.accent.addBox([3]float64{rightX + 0.004, baseY + bodyH*0.74, d * 0.18}, 0.006, 0.065, 0.095)
}

func maircAddDisconnectBox(s *maircSlots, center [3]float64, bw, bh, bd float64) {
	// Main steel NEMA enclosure.
	s.steel.addBox(center, bw, bh, bd)
	// Rain-shedding overhanging top lid.
	s.steel.addBox([3]float64{center[0], center[1] + bh*0.5 + 0.008, center[2] + 0.004}, bw+0.014, 0.016, bd+0.012)
	// Hinged front door panel.
	s.steel.addBox([3]float64{center[0], center[1] - 0.004, center[2] + bd*0.5 + 0.006}, bw-0.012, bh-0.020, 0.012)
	// Padlock latch tab on bottom.
	s.steel.addBox([3]float64{center[0], center[1] - bh*0.5 - 0.008, center[2] + bd*0.5 + 0.006}, 0.024, 0.018, 0.012)
	// Red safety disconnect switch handle / warning label on front.
	s.accent.addBox([3]float64{center[0] + bw*0.18, center[1] + bh*0.10, center[2] + bd*0.5 + 0.018}, 0.022, 0.052, 0.016)
	s.accent.addBox([3]float64{center[0] - bw*0.14, center[1] + bh*0.24, center[2] + bd*0.5 + 0.014}, bw*0.42, 0.024, 0.004)
	// Mounting ears at top/bottom back of disconnect box.
	for _, sy := range []float64{-1, 1} {
		s.steel.addBox([3]float64{center[0], center[1] + sy*(bh*0.5+0.014), center[2] - bd*0.5 + 0.004}, bw*0.45, 0.022, 0.008)
	}
}

func maircAddWallBrackets(s *maircSlots, footX, bottomY, backZ, depth, dropH float64) {
	armW := 0.044
	armThick := 0.008
	wallZ := backZ - 0.028
	horizLen := depth + 0.048
	horizCZ := wallZ + horizLen*0.5

	for _, sx := range []float64{-1, 1} {
		bx := sx * footX
		// Horizontal L-arm supporting the condenser base.
		s.steel.addBox([3]float64{bx, bottomY - armThick*0.5, horizCZ}, armW, armThick, horizLen)
		// Side stiffening flanges along horizontal arm.
		s.steel.addBox([3]float64{bx - armW*0.5 + 0.004, bottomY - 0.018, horizCZ}, 0.007, 0.028, horizLen-0.01)
		s.steel.addBox([3]float64{bx + armW*0.5 - 0.004, bottomY - 0.018, horizCZ}, 0.007, 0.028, horizLen-0.01)

		// Vertical wall-mounting L-arm descending down the wall.
		vertCY := bottomY - dropH*0.5
		s.steel.addBox([3]float64{bx, vertCY, wallZ + armThick*0.5}, armW+0.008, dropH, armThick)
		// Wall anchor bolts (3 per bracket).
		for _, frac := range []float64{0.16, 0.50, 0.84} {
			by := bottomY - dropH*frac
			s.steel.addCylinder(
				[3]float64{bx, by, wallZ},
				[3]float64{bx, by, wallZ + 0.020},
				0.009, 0.009, 6, true, true,
			)
		}

		// Diagonal steel gusset strut bracing horizontal arm to vertical wall arm.
		pTop := [3]float64{bx, bottomY - 0.012, wallZ + horizLen*0.78}
		pBot := [3]float64{bx, bottomY - dropH*0.82, wallZ + 0.012}
		s.steel.addCylinder(pBot, pTop, 0.013, 0.013, 6, true, true)
	}

	// Horizontal wall ledger crossbar tying both brackets together.
	s.steel.addBox([3]float64{0, bottomY - dropH*0.18, wallZ + 0.006}, footX*2.0+armW+0.04, 0.036, 0.010)
}

// ---------------------------------------------------------------------------
// Style 2: Industrial Rooftop Dual-Fan HVAC Chiller Unit
// ---------------------------------------------------------------------------

func maircBuildRooftop(s *maircSlots, opts maircOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseY := 0.09
	if !opts.Brackets {
		baseY = 0.03
	}

	// Industrial structural chassis (cabinet body height leaves room for top fan shrouds).
	shroudH := math.Min(h*0.14, 0.16)
	bodyH := h - baseY - shroudH
	if bodyH < 0.20 {
		bodyH = h * 0.72
		shroudH = h * 0.18
	}
	bodyCY := baseY + bodyH*0.5
	s.cabinet.addBox([3]float64{0, bodyCY, 0}, w, bodyH, d)

	// Corner heavy structural frame posts & top rain-hood drip trim.
	postW := math.Min(w*0.045, 0.075)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			s.steel.addBox([3]float64{sx * (w*0.5 - postW*0.4), bodyCY, sz * (d*0.5 - postW*0.4)}, postW, bodyH+0.016, postW)
			// Crane lifting lug at each top corner.
			lugY := baseY + bodyH + 0.038
			s.steel.addBox([3]float64{sx * (w*0.5 - 0.03), lugY, sz * (d*0.5 - 0.03)}, 0.032, 0.055, 0.014)
		}
	}
	// Top perimeter flanged roof deck cap.
	s.cabinet.addBox([3]float64{0, baseY + bodyH + 0.016, 0}, w+0.032, 0.032, d+0.032)

	// Dual top-discharge circular fan shrouds, multi-blade axial rotors, and domed wire safety cages (+Y).
	fanR := math.Min(w*0.21, d*0.38)
	topDeckY := baseY + bodyH + 0.032
	for _, sx := range []float64{-1, 1} {
		fanCX := sx * w * 0.24
		phase := rng.Float64() * 2.0 * math.Pi
		maircAddTopFanAssemblyY(s, [3]float64{fanCX, topDeckY, 0}, fanR, shroudH, 5, phase)
	}

	// Side louvered fin intake vents on both left (-X) and right (+X) walls over condenser coils.
	sideLouverW := d * 0.76
	sideLouverH := bodyH * 0.74
	maircAddLouverVentX(s, -w*0.5, bodyCY, 0, -1, sideLouverW, sideLouverH, 14)
	maircAddLouverVentX(s, +w*0.5, bodyCY, 0, +1, sideLouverW, sideLouverH, 14)

	// Rear (-Z) full-width dual-bay louvered intake vents over condenser coil.
	maircAddLouverVentZ(s, -w*0.24, bodyCY, -d*0.5, -1, w*0.40, bodyH*0.74, 14)
	maircAddLouverVentZ(s, +w*0.24, bodyCY, -d*0.5, -1, w*0.40, bodyH*0.74, 14)

	// Front (+Z) compressor access doors, latches, lower intake louver strip, and status panel.
	frontZ := d * 0.5
	for _, sx := range []float64{-1, 1} {
		doorW := w * 0.36
		doorH := bodyH * 0.58
		doorCX := sx * w * 0.22
		doorCY := baseY + bodyH*0.56
		s.cabinet.addBox([3]float64{doorCX, doorCY, frontZ + 0.010}, doorW, doorH, 0.020)
		// Flush steel handle latches.
		s.steel.addBox([3]float64{doorCX - sx*(doorW*0.38), doorCY, frontZ + 0.024}, 0.024, 0.085, 0.014)
	}
	// Lower front ventilation louver strip.
	maircAddLouverVentZ(s, 0, baseY+bodyH*0.16, frontZ, +1, w*0.76, bodyH*0.18, 5)
	// Control status panel & warning badge on center-front mullion.
	s.steel.addBox([3]float64{0, baseY + bodyH*0.64, frontZ + 0.016}, 0.14, 0.20, 0.024)
	s.accent.addBox([3]float64{0, baseY + bodyH*0.68, frontZ + 0.030}, 0.09, 0.055, 0.008)
	s.accent.addBox([3]float64{0, baseY + bodyH*0.58, frontZ + 0.030}, 0.08, 0.022, 0.006)

	// Right-front heavy insulated copper refrigerant header bundle & NEMA-3R service disconnect box.
	rightX := w * 0.5
	maircAddRooftopPipingAndDisconnect(s, rightX, baseY, bodyH, d)

	// Rooftop vibration-isolated steel skid rails and L-shaped seismic hold-down brackets.
	if opts.Brackets {
		maircAddRooftopSkidsAndBrackets(s, w, d, baseY)
	} else {
		// Minimal rubber isolator pads when brackets are disabled.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				s.insulation.addBox([3]float64{sx * w * 0.40, baseY * 0.5, sz * d * 0.38}, 0.10, baseY, 0.10)
			}
		}
	}
}

func maircAddRooftopPipingAndDisconnect(s *maircSlots, rightX, baseY, bodyH, d float64) {
	// Service disconnect box mounted on right-front corner.
	boxW, boxH, boxD := 0.18, 0.26, 0.11
	boxCenter := [3]float64{rightX + boxW*0.5 + 0.01, baseY + bodyH*0.62, d * 0.26}
	maircAddDisconnectBox(s, boxCenter, boxW, boxH, boxD)

	// Conduit whip from disconnect box into chiller cabinet.
	conduit := [][3]float64{
		{boxCenter[0], boxCenter[1] - boxH*0.5, boxCenter[2]},
		{boxCenter[0], boxCenter[1] - boxH*0.5 - 0.09, boxCenter[2] - 0.02},
		{rightX + 0.04, boxCenter[1] - boxH*0.5 - 0.11, boxCenter[2] - 0.04},
		{rightX, boxCenter[1] - boxH*0.5 - 0.10, boxCenter[2] - 0.04},
	}
	maircAddPipePath(&s.insulation, conduit, 0.018, 8)

	// Dual heavy copper + insulated refrigerant headers exiting lower-right side down to roof curb.
	for idx, zOff := range []float64{-0.18, -0.30} {
		rCop := 0.018
		if idx == 0 {
			rCop = 0.022
		}
		yStart := baseY + bodyH*0.28 + float64(idx)*0.07
		// Exposed copper stub & brass shutoff valve.
		p0 := [3]float64{rightX, yStart, zOff}
		p1 := [3]float64{rightX + 0.09, yStart, zOff}
		p2 := [3]float64{rightX + 0.14, yStart - 0.04, zOff}
		maircAddPipePath(&s.copper, [][3]float64{p0, p1, p2}, rCop, 10)
		s.copper.addCylinder([3]float64{rightX + 0.05, yStart, zOff}, [3]float64{rightX + 0.08, yStart, zOff}, rCop*1.45, rCop*1.45, 6, true, true)
		// Insulated header drop toward roof deck.
		q0 := p2
		q1 := [3]float64{rightX + 0.16, baseY + 0.05, zOff}
		q2 := [3]float64{rightX + 0.16, 0.02, zOff}
		maircAddPipePath(&s.insulation, [][3]float64{q0, q1, q2}, rCop*1.55, 10)
		// Roof flashing collar.
		s.steel.addCylinder([3]float64{rightX + 0.16, 0.0, zOff}, [3]float64{rightX + 0.16, 0.04, zOff}, rCop*2.2, rCop*1.8, 10, true, true)
	}
}

func maircAddRooftopSkidsAndBrackets(s *maircSlots, w, d, baseY float64) {
	railH := baseY * 0.72
	railW := 0.075
	padH := baseY - railH

	// Two full-length steel C-channel skid rails under front/rear edges.
	for _, sz := range []float64{-1, 1} {
		rz := sz * (d*0.5 - 0.09)
		s.steel.addBox([3]float64{0, padH + railH*0.5, rz}, w+0.16, railH, railW)
		// Rubber vibration isolation pads beneath the skid rails.
		for _, sx := range []float64{-0.42, 0, 0.42} {
			s.insulation.addBox([3]float64{sx * w, padH * 0.5, rz}, 0.14, padH, railW+0.02)
		}
	}

	// 4 heavy L-shaped steel hold-down brackets anchoring the chiller corners to the roof curb.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (w*0.5 + 0.04)
			bz := sz * (d*0.5 - 0.09)
			// Vertical L-leg bolted to chassis corner.
			s.steel.addBox([3]float64{bx - sx*0.032, baseY + 0.065, bz}, 0.014, 0.15, 0.085)
			// Horizontal L-foot extending outward onto roof curb.
			s.steel.addBox([3]float64{bx + sx*0.022, 0.010, bz}, 0.11, 0.018, 0.085)
			// Anchor bolt through horizontal foot.
			s.steel.addCylinder([3]float64{bx + sx*0.045, 0.018, bz}, [3]float64{bx + sx*0.045, 0.042, bz}, 0.012, 0.012, 6, true, true)
			// Diagonal gusset rib.
			s.steel.addCylinder(
				[3]float64{bx + sx*0.045, 0.020, bz},
				[3]float64{bx - sx*0.024, baseY + 0.11, bz},
				0.012, 0.012, 6, true, true,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Retro Apartment Window-Mount Louvered AC Box
// ---------------------------------------------------------------------------

func maircBuildWindow(s *maircSlots, opts maircOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseY := 0.03

	// Main outer sheet-metal sleeve (rear 82% sits outside window, front 18% is indoor bezel).
	bodyCY := baseY + h*0.5
	s.cabinet.addBox([3]float64{0, bodyCY, -d * 0.04}, w, h, d*0.92)

	// Top rolled window-sash locking rail & side accordion window-filler frames.
	s.steel.addBox([3]float64{0, baseY + h + 0.016, d * 0.24}, w+0.08, 0.032, 0.022)
	for _, sx := range []float64{-1, 1} {
		// Accordion side curtain channels extending slightly past cabinet sides.
		s.steel.addBox([3]float64{sx * (w*0.5 + 0.038), bodyCY, d * 0.24}, 0.076, h-0.014, 0.020)
		for k := 0; k < 5; k++ {
			fx := sx * (w*0.5 + 0.014 + float64(k)*0.013)
			s.grille.addBox([3]float64{fx, bodyCY, d*0.24 + 0.008}, 0.004, h-0.030, 0.008)
		}
	}

	// Indoor front molded/metal bezel (+Z face).
	frontZ := d * 0.5
	bezelD := d * 0.12
	s.cabinet.addBox([3]float64{0, bodyCY, frontZ - bezelD*0.5}, w+0.024, h+0.020, bezelD)

	// Upper horizontal air-discharge louver bank on front (+Z).
	maircAddLouverVentZ(s, 0, baseY+h*0.76, frontZ, +1, w*0.86, h*0.28, 6)
	// Lower-left return-air intake grille on front (+Z).
	maircAddLouverVentZ(s, -w*0.14, baseY+h*0.30, frontZ, +1, w*0.56, h*0.42, 8)

	// Lower-right retro control panel with rotary temperature/fan dials & vintage badge.
	ctrlW := w * 0.24
	ctrlH := h * 0.42
	ctrlCX := w*0.5 - ctrlW*0.5 - 0.025
	ctrlCY := baseY + h*0.30
	s.grille.addBox([3]float64{ctrlCX, ctrlCY, frontZ + 0.006}, ctrlW, ctrlH, 0.012)
	// Two rotary control knobs.
	for _, dy := range []float64{0.045, -0.035} {
		ky := ctrlCY + dy
		s.cabinet.addCylinder(
			[3]float64{ctrlCX, ky, frontZ + 0.010},
			[3]float64{ctrlCX, ky, frontZ + 0.028},
			0.022, 0.020, 14, true, true,
		)
		s.accent.addBox([3]float64{ctrlCX, ky + 0.008, frontZ + 0.029}, 0.005, 0.016, 0.004)
	}
	// Vintage brand emblem strip & pilot light.
	s.accent.addBox([3]float64{ctrlCX, ctrlCY + ctrlH*0.38, frontZ + 0.014}, ctrlW*0.76, 0.018, 0.006)

	// Exterior side louvered fin intake vents on both -X and +X faces (behind window plane).
	sideLouverW := d * 0.54
	sideLouverH := h * 0.68
	sideLouverZ := -d * 0.14
	maircAddLouverVentX(s, -w*0.5, bodyCY, sideLouverZ, -1, sideLouverW, sideLouverH, 9)
	maircAddLouverVentX(s, +w*0.5, bodyCY, sideLouverZ, +1, sideLouverW, sideLouverH, 9)

	// Exterior rear (-Z) recessed circular condenser fan shroud, axial fan rotor, and wire safety cage.
	rearZ := -d * 0.5
	fanR := math.Min(h*0.35, w*0.26)
	fanCX := -w * 0.14
	fanCY := bodyCY
	fanPhase := rng.Float64() * 2.0 * math.Pi
	maircAddFanAssemblyZ(s, [3]float64{fanCX, fanCY, rearZ}, -1, fanR, 4, fanPhase)

	// Rear-right condenser coil radiator panel next to fan cage.
	maircAddLouverVentZ(s, w*0.27, bodyCY, rearZ, -1, w*0.34, h*0.74, 9)

	// Compact exterior refrigerant service stub, insulated line loop, drain spout & junction/disconnect box.
	rightX := w * 0.5
	stubY := baseY + 0.06
	stubZ := -d * 0.36
	maircAddPipePath(&s.copper, [][3]float64{
		{rightX, stubY, stubZ},
		{rightX + 0.036, stubY, stubZ},
		{rightX + 0.044, stubY - 0.018, stubZ - 0.02},
	}, 0.008, 8)
	maircAddPipePath(&s.insulation, [][3]float64{
		{rightX + 0.044, stubY - 0.018, stubZ - 0.02},
		{rightX + 0.052, stubY - 0.032, stubZ - 0.06},
		{rightX + 0.032, stubY + 0.045, stubZ - 0.07},
		{rightX, stubY + 0.065, stubZ - 0.05},
	}, 0.013, 8)
	// Rear condensate drain spout.
	s.copper.addCylinder(
		[3]float64{w * 0.32, baseY + 0.016, rearZ},
		[3]float64{w * 0.32, baseY + 0.008, rearZ - 0.035},
		0.009, 0.008, 8, true, true,
	)
	// Exterior weatherproof junction/disconnect box on right-rear side.
	maircAddDisconnectBox(s, [3]float64{rightX + 0.055, baseY + h*0.66, -d * 0.42}, 0.095, 0.13, 0.065)

	// L-shaped steel under-sill window support brackets (-brackets=true).
	if opts.Brackets {
		bracketX := w * 0.36
		sillZ := d * 0.22
		armLen := d*0.72 + 0.02
		dropH := math.Min(h*0.78, 0.32)
		for _, sx := range []float64{-1, 1} {
			bx := sx * bracketX
			// Horizontal support rail under exterior half of AC box.
			s.steel.addBox([3]float64{bx, baseY - 0.012, sillZ - armLen*0.5}, 0.038, 0.012, armLen)
			// Vertical exterior wall-buttress leg under window sill.
			s.steel.addBox([3]float64{bx, baseY - 0.012 - dropH*0.5, sillZ - 0.012}, 0.042, dropH, 0.012)
			// Angled support strut from outer rear tip to lower wall pad.
			s.steel.addCylinder(
				[3]float64{bx, baseY - 0.018, sillZ - armLen*0.86},
				[3]float64{bx, baseY - dropH*0.86, sillZ - 0.018},
				0.011, 0.011, 6, true, true,
			)
			// Rubber wall bumper pad at bottom of buttress.
			s.insulation.addBox([3]float64{bx, baseY - dropH*0.88, sillZ + 0.004}, 0.048, 0.042, 0.018)
		}
		// Tie bar connecting both under-sill brackets.
		s.steel.addBox([3]float64{0, baseY - 0.018, sillZ - armLen*0.78}, bracketX*2.0+0.04, 0.012, 0.026)
	}
}

// ---------------------------------------------------------------------------
// Shared HVAC Sub-Assemblies (Fan Shroud + Rotor + Wire Cage, Louver Vents)
// ---------------------------------------------------------------------------

// maircAddFanAssemblyZ builds a recessed circular shroud, multi-blade axial fan rotor,
// and circular wire safety fan cage oriented along +Z (dir=+1) or -Z (dir=-1).
func maircAddFanAssemblyZ(s *maircSlots, center [3]float64, dir, radius float64, blades int, phase float64) {
	cx, cy, faceZ := center[0], center[1], center[2]

	// Recessed dark shroud throat backing disc + outer beveled bezel ring.
	s.fan.addCylinder(
		[3]float64{cx, cy, faceZ - dir*0.022},
		[3]float64{cx, cy, faceZ + dir*0.002},
		radius*0.97, radius*0.97, 28, true, true,
	)
	// Outer shroud collar ring (torus + stepped lip).
	s.grille.addTorus([3]float64{cx, cy, faceZ + dir*0.010}, radius, 0.013, math.Pi*0.5, 0, 0, 32, 8)
	s.cabinet.addTorus([3]float64{cx, cy, faceZ + dir*0.004}, radius*1.045, 0.011, math.Pi*0.5, 0, 0, 32, 8)

	// Central motor hub & spinner cap.
	hubR := radius * 0.24
	s.fan.addCylinder(
		[3]float64{cx, cy, faceZ - dir*0.010},
		[3]float64{cx, cy, faceZ + dir*0.022},
		hubR, hubR*0.86, 18, true, true,
	)

	// Multi-blade axial fan rotor (swept pitched blades).
	bladeZ := faceZ + dir*0.010
	for i := 0; i < blades; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(blades)
		maircAddAxialBladeZ(&s.fan, cx, cy, bladeZ, dir, hubR*0.85, radius*0.88, ang, 0.44)
	}

	// Circular wire safety fan cage: concentric wire rings stepping slightly outward + radial spokes.
	wireR := math.Max(radius*0.016, 0.0030)
	rings := 6
	for r := 1; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		ringR := radius * (0.16 + 0.84*frac)
		domeZ := faceZ + dir*(0.024+0.016*(1.0-frac*frac))
		s.grille.addTorus([3]float64{cx, cy, domeZ}, ringR, wireR, math.Pi*0.5, 0, 0, 28, 6)
	}
	// Center badge disc on wire cage.
	s.grille.addCylinder(
		[3]float64{cx, cy, faceZ + dir*0.036},
		[3]float64{cx, cy, faceZ + dir*0.044},
		radius*0.16, radius*0.15, 16, true, true,
	)
	// 4 radial wire spokes curving from hub to outer mounting feet on the shroud.
	spokes := 4
	for k := 0; k < spokes; k++ {
		ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := make([][3]float64, 0, 6)
		for step := 0; step <= 5; step++ {
			t := float64(step) / 5.0
			rr := radius * (0.15 + 0.90*t)
			zz := faceZ + dir*(0.024+0.016*(1.0-t*t))
			if step == 5 {
				zz = faceZ + dir*0.006
			}
			pts = append(pts, [3]float64{cx + ca*rr, cy + sa*rr, zz})
		}
		maircAddPipePath(&s.grille, pts, wireR*1.25, 6)
		// Mounting screw tab at outer end of spoke.
		s.steel.addCylinder(
			[3]float64{cx + ca*radius*1.05, cy + sa*radius*1.05, faceZ},
			[3]float64{cx + ca*radius*1.05, cy + sa*radius*1.05, faceZ + dir*0.014},
			0.006, 0.006, 6, true, true,
		)
	}
}

// maircAddTopFanAssemblyY builds a top-discharge (+Y) venturi shroud, axial rotor, and domed wire cage.
func maircAddTopFanAssemblyY(s *maircSlots, baseCenter [3]float64, radius, shroudH float64, blades int, phase float64) {
	cx, baseY, cz := baseCenter[0], baseCenter[1], baseCenter[2]
	topY := baseY + shroudH

	// Recessed dark fan throat well.
	s.fan.addCylinder(
		[3]float64{cx, baseY - 0.01, cz},
		[3]float64{cx, baseY + shroudH*0.25, cz},
		radius*0.92, radius*0.92, 28, true, true,
	)
	// Raised venturi shroud ring wall (outer + inner bevel rings).
	s.cabinet.addCylinder(
		[3]float64{cx, baseY, cz},
		[3]float64{cx, topY, cz},
		radius*1.08, radius*1.02, 28, true, false,
	)
	s.grille.addTorus([3]float64{cx, topY, cz}, radius*1.00, 0.018, 0, 0, 0, 32, 8)

	// Motor hub & mounting spider arms.
	hubR := radius * 0.22
	hubY := baseY + shroudH*0.58
	s.fan.addCylinder(
		[3]float64{cx, baseY + shroudH*0.18, cz},
		[3]float64{cx, hubY + 0.03, cz},
		hubR, hubR*0.86, 18, true, true,
	)
	// Multi-blade axial fan rotor.
	for i := 0; i < blades; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(blades)
		maircAddAxialBladeY(&s.fan, cx, hubY, cz, hubR*0.85, radius*0.90, ang, 0.42)
	}

	// Domed circular wire safety fan cage over top discharge opening.
	wireR := math.Max(radius*0.015, 0.0045)
	rings := 6
	for r := 1; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		ringR := radius * (0.15 + 0.85*frac)
		domeY := topY + 0.014 + 0.045*(1.0-frac*frac)
		s.grille.addTorus([3]float64{cx, domeY, cz}, ringR, wireR, 0, 0, 0, 28, 6)
	}
	s.grille.addCylinder(
		[3]float64{cx, topY + 0.052, cz},
		[3]float64{cx, topY + 0.064, cz},
		radius*0.14, radius*0.13, 16, true, true,
	)
	for k := 0; k < 4; k++ {
		ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := make([][3]float64, 0, 6)
		for step := 0; step <= 5; step++ {
			t := float64(step) / 5.0
			rr := radius * (0.14 + 0.90*t)
			yy := topY + 0.014 + 0.045*(1.0-t*t)
			if step == 5 {
				yy = topY - 0.004
			}
			pts = append(pts, [3]float64{cx + ca*rr, yy, cz + sa*rr})
		}
		maircAddPipePath(&s.grille, pts, wireR*1.25, 6)
	}
}

// maircAddAxialBladeZ adds a pitched, swept axial fan blade rotating in the XY plane.
func maircAddAxialBladeZ(b *maircBuilder, cx, cy, cz, dir, rInner, rOuter, angle, pitch float64) {
	midR := (rInner + rOuter) * 0.5
	bladeLen := rOuter - rInner
	chord := bladeLen * 0.48
	thick := math.Max(bladeLen*0.045, 0.004)
	// Local blade lies along +X (radial), width along Y, thickness along Z.
	// Pitch around X axis so blade scoops air, then rotate around Z by angle.
	ca, sa := math.Cos(angle), math.Sin(angle)
	px := cx + ca*midR
	py := cy + sa*midR
	// Build pitched blade box using local axes.
	hx, hy, hz := bladeLen*0.5, chord*0.5, thick*0.5
	corners := [8][3]float64{
		{-hx, -hy * 0.65, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy * 0.65, -hz},
		{-hx, -hy * 0.65, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy * 0.65, +hz},
	}
	cp, sp := math.Cos(pitch*dir), math.Sin(pitch*dir)
	for i := range corners {
		lx, ly, lz := corners[i][0], corners[i][1], corners[i][2]
		// Pitch around radial X axis.
		ly2 := cp*ly - sp*lz
		lz2 := sp*ly + cp*lz
		// Rotate around Z by blade angle.
		rx := ca*lx - sa*ly2
		ry := sa*lx + ca*ly2
		corners[i] = [3]float64{px + rx, py + ry, cz + lz2}
	}
	faces := [6][4]int{
		{4, 5, 6, 7},
		{1, 0, 3, 2},
		{5, 1, 2, 6},
		{0, 4, 7, 3},
		{7, 6, 2, 3},
		{0, 1, 5, 4},
	}
	for _, f := range faces {
		b.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

// maircAddAxialBladeY adds a pitched, swept axial fan blade rotating in the XZ plane.
func maircAddAxialBladeY(b *maircBuilder, cx, cy, cz, rInner, rOuter, angle, pitch float64) {
	midR := (rInner + rOuter) * 0.5
	bladeLen := rOuter - rInner
	chord := bladeLen * 0.42
	thick := math.Max(bladeLen*0.045, 0.005)
	ca, sa := math.Cos(angle), math.Sin(angle)
	px := cx + ca*midR
	pz := cz + sa*midR

	hx, hy, hz := bladeLen*0.5, thick*0.5, chord*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz * 0.65},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz * 0.65},
		{-hx, -hy, +hz * 0.65},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz * 0.65},
	}
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	for i := range corners {
		lx, ly, lz := corners[i][0], corners[i][1], corners[i][2]
		// Pitch around radial X axis.
		ly2 := cp*ly - sp*lz
		lz2 := sp*ly + cp*lz
		// Rotate around Y by blade angle.
		rx := ca*lx - sa*lz2
		rz := sa*lx + ca*lz2
		corners[i] = [3]float64{px + rx, cy + ly2, pz + rz}
	}
	faces := [6][4]int{
		{4, 5, 6, 7},
		{1, 0, 3, 2},
		{5, 1, 2, 6},
		{0, 4, 7, 3},
		{7, 6, 2, 3},
		{0, 1, 5, 4},
	}
	for _, f := range faces {
		b.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

// maircAddLouverVentX builds a framed side louvered intake vent on an X face (dir=-1 or +1)
// with angled slats and an aluminum condenser coil fin bank behind them.
func maircAddLouverVentX(s *maircSlots, faceX, cy, cz, dir, widthZ, heightY float64, slats int) {
	if slats < 3 {
		slats = 3
	}
	frameT := 0.012
	// Recessed aluminum condenser coil backing + vertical heat-exchanger fins.
	s.coil.addBox([3]float64{faceX + dir*0.002, cy, cz}, 0.006, heightY-frameT, widthZ-frameT)
	finCount := 8
	for f := 0; f < finCount; f++ {
		fz := cz - (widthZ-0.03)*0.5 + (widthZ-0.03)*float64(f)/float64(finCount-1)
		s.coil.addBox([3]float64{faceX + dir*0.006, cy, fz}, 0.004, heightY-0.02, 0.003)
	}

	// Perimeter louver frame.
	s.grille.addBox([3]float64{faceX + dir*0.008, cy + heightY*0.5, cz}, 0.016, frameT, widthZ)
	s.grille.addBox([3]float64{faceX + dir*0.008, cy - heightY*0.5, cz}, 0.016, frameT, widthZ)
	s.grille.addBox([3]float64{faceX + dir*0.008, cy, cz - widthZ*0.5}, 0.016, heightY, frameT)
	s.grille.addBox([3]float64{faceX + dir*0.008, cy, cz + widthZ*0.5}, 0.016, heightY, frameT)

	// Angled downward-shedding louver slats.
	usableH := heightY - frameT*2.0
	stepY := usableH / float64(slats)
	slatDepth := math.Min(stepY*0.85, 0.022)
	for i := 0; i < slats; i++ {
		sy := (cy - usableH*0.5) + (float64(i)+0.5)*stepY
		s.grille.addOrientedBox([3]float64{faceX + dir*0.012, sy, cz}, slatDepth, 0.004, widthZ-frameT*1.6, 0, 0, -dir*0.52)
	}
}

// maircAddLouverVentZ builds a framed louvered vent on a Z face (dir=-1 or +1)
// with angled slats and an aluminum condenser coil fin bank behind them.
func maircAddLouverVentZ(s *maircSlots, cx, cy, faceZ, dir, widthX, heightY float64, slats int) {
	if slats < 3 {
		slats = 3
	}
	frameT := 0.012
	// Recessed aluminum condenser coil backing + vertical fins.
	s.coil.addBox([3]float64{cx, cy, faceZ + dir*0.002}, widthX-frameT, heightY-frameT, 0.006)
	finCount := 8
	for f := 0; f < finCount; f++ {
		fx := cx - (widthX-0.03)*0.5 + (widthX-0.03)*float64(f)/float64(finCount-1)
		s.coil.addBox([3]float64{fx, cy, faceZ + dir*0.006}, 0.003, heightY-0.02, 0.004)
	}

	// Perimeter louver frame.
	s.grille.addBox([3]float64{cx, cy + heightY*0.5, faceZ + dir*0.008}, widthX, frameT, 0.016)
	s.grille.addBox([3]float64{cx, cy - heightY*0.5, faceZ + dir*0.008}, widthX, frameT, 0.016)
	s.grille.addBox([3]float64{cx - widthX*0.5, cy, faceZ + dir*0.008}, frameT, heightY, 0.016)
	s.grille.addBox([3]float64{cx + widthX*0.5, cy, faceZ + dir*0.008}, frameT, heightY, 0.016)

	// Angled downward-shedding louver slats.
	usableH := heightY - frameT*2.0
	stepY := usableH / float64(slats)
	slatDepth := math.Min(stepY*0.85, 0.022)
	for i := 0; i < slats; i++ {
		sy := (cy - usableH*0.5) + (float64(i)+0.5)*stepY
		s.grille.addOrientedBox([3]float64{cx, sy, faceZ + dir*0.012}, widthX-frameT*1.6, 0.004, slatDepth, dir*0.52, 0, 0)
	}
}

func maircAddPipePath(b *maircBuilder, pts [][3]float64, radius float64, sides int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.addCylinder(pts[i], pts[i+1], radius, radius, sides, i == 0, i == len(pts)-2)
		if i > 0 {
			b.addSphere(pts[i], radius*1.02, sides, 5)
		}
	}
}

// ---------------------------------------------------------------------------
// Procedural Mesh Builder & Math Helpers
// ---------------------------------------------------------------------------

type maircBuilder struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (b *maircBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := maircNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.norm = append(b.norm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *maircBuilder) addTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *maircBuilder) addQuad(i0, i1, i2, i3 uint32) {
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *maircBuilder) addFlatQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	n := maircFaceNormal(p0, p1, p2)
	i0 := b.addVert(p0, n, u0, v0)
	i1 := b.addVert(p1, n, u1, v0)
	i2 := b.addVert(p2, n, u1, v1)
	i3 := b.addVert(p3, n, u0, v1)
	b.addQuad(i0, i1, i2, i3)
}

func (b *maircBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *maircBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.norm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.norm, b.idx),
	})
}

func (b *maircBuilder) addBox(center [3]float64, sx, sy, sz float64) {
	b.addOrientedBox(center, sx, sy, sz, 0, 0, 0)
}

func (b *maircBuilder) addOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		r := maircRotXYZ(corners[i], rx, ry, rz)
		corners[i] = [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		b.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func (b *maircBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := maircSub3(p1, p0)
	length := maircLen3(axis)
	if length < 1e-7 {
		return
	}
	up := maircScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(maircDot3(up, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := maircNorm3(maircCross3(ref, up))
	vAxis := maircCross3(up, uAxis)

	base := uint32(len(b.pos))
	slope := (r0 - r1) / length
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := maircAdd3(maircScale3(uAxis, ca), maircScale3(vAxis, sa))
		n := maircNorm3(maircAdd3(radDir, maircScale3(up, slope)))
		b.addVert(maircAdd3(p0, maircScale3(radDir, r0)), n, u, 0)
		b.addVert(maircAdd3(p1, maircScale3(radDir, r1)), n, u, 1)
	}
	for i := 0; i < sides; i++ {
		a := base + uint32(i*2)
		c := a + 1
		d := a + 3
		e := a + 2
		b.addQuad(a, e, d, c)
	}

	if cap0 && r0 > 1e-6 {
		n0 := maircScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := maircAdd3(maircScale3(uAxis, ca), maircScale3(vAxis, sa))
			b.addVert(maircAdd3(p0, maircScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := maircAdd3(maircScale3(uAxis, ca), maircScale3(vAxis, sa))
			b.addVert(maircAdd3(p1, maircScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *maircBuilder) addSphere(center [3]float64, radius float64, segs, rings int) {
	if radius <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(b.pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := [3]float64{sp * ct, cp, sp * st}
			p := [3]float64{center[0] + n[0]*radius, center[1] + n[1]*radius, center[2] + n[2]*radius}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *maircBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 4 {
		tubeSegs = 4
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
			rp := maircRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := maircRotXYZ(ln, tiltX, tiltY, tiltZ)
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
			b.addQuad(a, e, d, c)
		}
	}
}

func maircRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func maircAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func maircSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func maircScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func maircDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func maircCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func maircLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func maircNorm3(a [3]float64) [3]float64 {
	l := maircLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func maircFaceNormal(a, b, c [3]float64) [3]float64 {
	return maircNorm3(maircCross3(maircSub3(b, a), maircSub3(c, a)))
}

func maircCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
