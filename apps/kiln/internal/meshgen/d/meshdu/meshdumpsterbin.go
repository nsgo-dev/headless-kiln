package meshdu

import (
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

const (
	mdmpbDefaultStyle    = "alley"
	mdmpbDefaultBase     = "auto"
	mdmpbDefaultMaterial = "auto"
	mdmpbDefaultSeed     = int64(1)

	mdmpbMinSpan   = 0.5
	mdmpbMaxSpan   = 10.0
	mdmpbMinHeight = 0.5
	mdmpbMaxHeight = 5.0
)

var MeshdumpsterbinCommand = &clikit.Command{
	Name:    "meshdumpsterbin",
	Summary: "Generate procedural alleyway dumpster, construction roll-off skip, and European recycling container GLBs",
	Define:  mdmpbDefine,
}

type mdmpbOptions struct {
	style    string
	width    float64
	depth    float64
	height   float64
	open     float64
	fill     float64
	base     string
	material string
	seed     int64
}

type mdmpbReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Base      string     `json:"base"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Fill      float64    `json:"fill"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdmpbResult struct {
	clikit.Result
	mdmpbReport
}

func mdmpbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		openFrac float64
		fillFrac float64
		base     string
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdmpbDefaultStyle, "container `style`: alley, rolloff, or recycling; kiln gen mesh trashcan makes the small bins of a street, a park or an office")
	fs.Float64Var(&width, "width", 0, "overall container `width` along X in meters (0 = style default, or 0.5..10.0)")
	fs.Float64Var(&depth, "depth", 0, "overall container `depth` along Z in meters (0 = style default, or 0.5..10.0)")
	fs.Float64Var(&height, "height", 0, "overall container `height` along Y in meters (0 = style default, or 0.5..5.0)")
	fs.Float64Var(&openFrac, "open", 0, "hinged lid or tailgate opening `fraction` (0..1)")
	fs.Float64Var(&fillFrac, "fill", 0, "interior trash bags and cardboard `fill` level (0..1)")
	fs.StringVar(&base, "base", mdmpbDefaultBase, "undercarriage `type`: auto, casters, or skids")
	fs.StringVar(&material, "material", mdmpbDefaultMaterial, "body finish `preset`: auto, green, blue, rusty, yellow, galvanized, or charcoal")
	fs.Int64Var(&seed, "seed", mdmpbDefaultSeed, "deterministic PRNG `seed` for waste fill and lid detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dumpsterbin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dumpsterbin needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mdmpbValidStyle(styleNorm) {
			return clikit.Usagef("-style must be alley, rolloff, or recycling, got %q", style)
		}

		baseNorm := strings.ToLower(strings.TrimSpace(base))
		if baseNorm == "" {
			baseNorm = mdmpbDefaultBase
		}
		if !mdmpbValidBase(baseNorm) {
			return clikit.Usagef("-base must be auto, casters, or skids, got %q", base)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = mdmpbDefaultMaterial
		}
		if !mdmpbValidMaterial(matNorm) {
			return clikit.Usagef("-material must be auto, green, blue, rusty, yellow, galvanized, or charcoal, got %q", material)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mdmpbMinSpan || width > mdmpbMaxSpan)) {
			return clikit.Usagef("-width must be 0 or finite in [%.1f, %.1f], got %v", mdmpbMinSpan, mdmpbMaxSpan, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mdmpbMinSpan || depth > mdmpbMaxSpan)) {
			return clikit.Usagef("-depth must be 0 or finite in [%.1f, %.1f], got %v", mdmpbMinSpan, mdmpbMaxSpan, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mdmpbMinHeight || height > mdmpbMaxHeight)) {
			return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f], got %v", mdmpbMinHeight, mdmpbMaxHeight, height)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be finite in [0, 1], got %v", openFrac)
		}
		if math.IsNaN(fillFrac) || math.IsInf(fillFrac, 0) || fillFrac < 0 || fillFrac > 1 {
			return clikit.Usagef("-fill must be finite in [0, 1], got %v", fillFrac)
		}

		opts := mdmpbOptions{
			style:    styleNorm,
			width:    width,
			depth:    depth,
			height:   height,
			open:     openFrac,
			fill:     fillFrac,
			base:     baseNorm,
			material: matNorm,
			seed:     seed,
		}

		rep, err := mdmpbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdmpbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdumpsterbin"},
			mdmpbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, base=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, fill=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Base, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Fill, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdmpbValidStyle(s string) bool {
	switch s {
	case "alley", "rolloff", "recycling":
		return true
	default:
		return false
	}
}

func mdmpbValidBase(s string) bool {
	switch s {
	case "auto", "casters", "skids":
		return true
	default:
		return false
	}
}

func mdmpbValidMaterial(s string) bool {
	switch s {
	case "auto", "green", "blue", "rusty", "yellow", "galvanized", "charcoal":
		return true
	default:
		return false
	}
}

func mdmpbCanonicalDims(style string) (w, d, h float64) {
	switch style {
	case "rolloff":
		return 2.30, 4.20, 1.65
	case "recycling":
		return 1.36, 1.08, 1.42
	default: // alley
		return 1.80, 1.35, 1.35
	}
}

func mdmpbDefaultBaseForStyle(style string) string {
	switch style {
	case "rolloff":
		return "skids"
	default:
		return "casters"
	}
}

func mdmpbDefaultMaterialForStyle(style string) string {
	switch style {
	case "rolloff":
		return "rusty"
	case "recycling":
		return "blue"
	default:
		return "green"
	}
}

func mdmpbResolveOptions(opts mdmpbOptions) mdmpbOptions {
	if opts.style == "" {
		opts.style = mdmpbDefaultStyle
	}
	cw, cd, ch := mdmpbCanonicalDims(opts.style)
	if opts.width <= 0 {
		opts.width = cw
	}
	if opts.depth <= 0 {
		opts.depth = cd
	}
	if opts.height <= 0 {
		opts.height = ch
	}
	if opts.base == "" || opts.base == "auto" {
		opts.base = mdmpbDefaultBaseForStyle(opts.style)
	}
	if opts.material == "" || opts.material == "auto" {
		opts.material = mdmpbDefaultMaterialForStyle(opts.style)
	}
	if opts.open < 0 {
		opts.open = 0
	} else if opts.open > 1 {
		opts.open = 1
	}
	if opts.fill < 0 {
		opts.fill = 0
	} else if opts.fill > 1 {
		opts.fill = 1
	}
	return opts
}

type mdmpbPalette struct {
	body      scenemodel.Material
	trim      scenemodel.Material
	lid       scenemodel.Material
	metal     scenemodel.Material
	rubber    scenemodel.Material
	decal     scenemodel.Material
	trashBag  scenemodel.Material
	cardboard scenemodel.Material
}

func mdmpbMaterials(style, preset string) mdmpbPalette {
	var body scenemodel.Material
	switch preset {
	case "blue":
		body = scenemodel.Material{
			Name:      "dumpster_body_blue",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.30, Z: 0.56, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.22,
		}
	case "rusty":
		body = scenemodel.Material{
			Name:      "dumpster_body_rusty",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.20, Z: 0.13, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.48,
		}
	case "yellow":
		body = scenemodel.Material{
			Name:      "dumpster_body_yellow",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.08, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.28,
		}
	case "galvanized":
		body = scenemodel.Material{
			Name:      "dumpster_body_galvanized",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.64, W: 1.0},
			Roughness: 0.40,
			Metallic:  0.86,
		}
	case "charcoal":
		body = scenemodel.Material{
			Name:      "dumpster_body_charcoal",
			BaseColor: math3d.Vec4{X: 0.17, Y: 0.19, Z: 0.21, W: 1.0},
			Roughness: 0.64,
			Metallic:  0.34,
		}
	default: // green
		body = scenemodel.Material{
			Name:      "dumpster_body_green",
			BaseColor: math3d.Vec4{X: 0.13, Y: 0.31, Z: 0.19, W: 1.0},
			Roughness: 0.58,
			Metallic:  0.32,
		}
	}

	if style == "recycling" && preset != "galvanized" && preset != "rusty" {
		// Commercial EN 840 recycling bins are molded HDPE plastic.
		body.Metallic = 0.04
		body.Roughness = 0.48
	}

	trim := scenemodel.Material{
		Name:      "dumpster_structural_steel",
		BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.24, W: 1.0},
		Roughness: 0.62,
		Metallic:  0.72,
	}
	if style == "recycling" {
		trim = scenemodel.Material{
			Name:      "dumpster_reinforced_collar",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.12,
		}
	}

	lid := scenemodel.Material{
		Name:      "dumpster_hdpe_lid",
		BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
		Roughness: 0.60,
		Metallic:  0.03,
	}
	if style == "recycling" {
		lid = scenemodel.Material{
			Name:      "dumpster_recycling_lid",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.04,
		}
	}

	decal := scenemodel.Material{
		Name:      "dumpster_hazard_decal",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.10, W: 1.0},
		Roughness: 0.36,
		Metallic:  0.12,
	}
	if style == "recycling" {
		decal = scenemodel.Material{
			Name:      "dumpster_recycling_badge",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.90, Z: 0.88, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.05,
		}
	}

	return mdmpbPalette{
		body: body,
		trim: trim,
		lid:  lid,
		metal: scenemodel.Material{
			Name:      "dumpster_galvanized_hardware",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.70, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.90,
		},
		rubber: scenemodel.Material{
			Name:      "dumpster_heavy_rubber",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.02,
		},
		decal: decal,
		trashBag: scenemodel.Material{
			Name:      "dumpster_trash_bag",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.11, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.04,
		},
		cardboard: scenemodel.Material{
			Name:      "dumpster_corrugated_cardboard",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.41, Z: 0.25, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		},
	}
}

type mdmpbBuilder struct {
	body      *mdmpbSubmesh
	trim      *mdmpbSubmesh
	lid       *mdmpbSubmesh
	metal     *mdmpbSubmesh
	rubber    *mdmpbSubmesh
	decal     *mdmpbSubmesh
	trashBag  *mdmpbSubmesh
	cardboard *mdmpbSubmesh
	rng       *rand.Rand
}

func mdmpbNewBuilder(seed int64) *mdmpbBuilder {
	return &mdmpbBuilder{
		body:      &mdmpbSubmesh{},
		trim:      &mdmpbSubmesh{},
		lid:       &mdmpbSubmesh{},
		metal:     &mdmpbSubmesh{},
		rubber:    &mdmpbSubmesh{},
		decal:     &mdmpbSubmesh{},
		trashBag:  &mdmpbSubmesh{},
		cardboard: &mdmpbSubmesh{},
		rng:       rand.New(rand.NewSource(seed)),
	}
}

func mdmpbBuildScene(opts mdmpbOptions) (*scenemodel.Built, mdmpbReport, error) {
	cfg := mdmpbResolveOptions(opts)
	b := mdmpbNewBuilder(cfg.seed)

	canonW, canonD, canonH := mdmpbCanonicalDims(cfg.style)

	switch cfg.style {
	case "alley":
		b.buildAlley(canonW, canonD, canonH, cfg.open, cfg.fill, cfg.base)
	case "rolloff":
		b.buildRolloff(canonW, canonD, canonH, cfg.open, cfg.fill, cfg.base)
	case "recycling":
		b.buildRecycling(canonW, canonD, canonH, cfg.open, cfg.fill, cfg.base)
	default:
		return nil, mdmpbReport{}, fmt.Errorf("gen mesh dumpsterbin: unsupported style %q", cfg.style)
	}

	pal := mdmpbMaterials(cfg.style, cfg.material)
	type mdmpbGroup struct {
		mesh *mdmpbSubmesh
		mat  scenemodel.Material
	}
	groups := []mdmpbGroup{
		{b.body, pal.body},
		{b.trim, pal.trim},
		{b.lid, pal.lid},
		{b.metal, pal.metal},
		{b.rubber, pal.rubber},
		{b.decal, pal.decal},
		{b.trashBag, pal.trashBag},
		{b.cardboard, pal.cardboard},
	}

	sx := cfg.width / canonW
	sy := cfg.height / canonH
	sz := cfg.depth / canonD
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	minY := math.Inf(1)
	for _, g := range groups {
		for i := range g.mesh.positions {
			p := g.mesh.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			g.mesh.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := g.mesh.normals[i]
			nv := mdmpbVec3{
				x: float64(n.X) * invSX,
				y: float64(n.Y) * invSY,
				z: float64(n.Z) * invSZ,
			}.norm()
			g.mesh.normals[i] = math3d.Vec3{X: float32(nv.x), Y: float32(nv.y), Z: float32(nv.z)}
		}
	}

	if !math.IsInf(minY, 0) && minY != 0 {
		for _, g := range groups {
			for i := range g.mesh.positions {
				g.mesh.positions[i].Y = float32(float64(g.mesh.positions[i].Y) - minY)
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dumpsterbin")
	if err := root.AddChild(node); err != nil {
		return nil, mdmpbReport{}, fmt.Errorf("gen mesh dumpsterbin: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dumpsterbin": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dumpsterbin",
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

	rep := mdmpbReport{
		Style:     cfg.style,
		Material:  cfg.material,
		Base:      cfg.base,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Open:      cfg.open,
		Fill:      cfg.fill,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdmpbCleanVec3(bMin),
		BoundsMax: mdmpbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdmpbWriteGLB(outPath string, opts mdmpbOptions) (mdmpbReport, error) {
	built, rep, err := mdmpbBuildScene(opts)
	if err != nil {
		return mdmpbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdmpbReport{}, fmt.Errorf("gen mesh dumpsterbin: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdmpbReport{}, fmt.Errorf("gen mesh dumpsterbin: mkdir: %w", err)
	}
	if err := mdmpbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdmpbReport{}, fmt.Errorf("gen mesh dumpsterbin: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdmpbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdumpsterbin-*.tmp")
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

func mdmpbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Style 1: Alleyway Slanted-Top Steel Dumpster with Split Plastic Lids
// ============================================================================

func (b *mdmpbBuilder) buildAlley(w, d, h, openFrac, fillFrac float64, base string) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.042
	floorT := 0.045

	var baseY float64
	if base == "skids" {
		baseY = 0.10
		b.addSkidRails(w*0.86, d*0.92, baseY, 0.09, false)
	} else {
		baseY = 0.16
		b.addCasterSet(w*0.78, d*0.74, baseY, 0.058, 0.042, true)
	}

	rearTopY := h * 0.96
	frontTopY := h * 0.72
	innerFloorY := baseY + floorT

	// Bottom floor plate.
	b.body.addBox(mdmpbVec3{0, baseY + floorT*0.5, 0}, mdmpbVec3{w, floorT, d})

	// Rear wall (tall).
	rearH := rearTopY - innerFloorY
	b.body.addBox(mdmpbVec3{0, innerFloorY + rearH*0.5, -hd + wallT*0.5}, mdmpbVec3{w, rearH, wallT})

	// Front wall (shorter).
	frontH := frontTopY - innerFloorY
	b.body.addBox(mdmpbVec3{0, innerFloorY + frontH*0.5, hd - wallT*0.5}, mdmpbVec3{w, frontH, wallT})

	// Slanted left and right side walls.
	for _, side := range []float64{-1, 1} {
		xOut := side * hw
		xIn := side * (hw - wallT)
		xMin, xMax := xIn, xOut
		if side < 0 {
			xMin, xMax = xOut, xIn
		}
		b.body.addPrism8([8]mdmpbVec3{
			{xMin, innerFloorY, -hd + wallT},
			{xMax, innerFloorY, -hd + wallT},
			{xMax, innerFloorY, hd - wallT},
			{xMin, innerFloorY, hd - wallT},
			{xMin, rearTopY, -hd + wallT},
			{xMax, rearTopY, -hd + wallT},
			{xMax, frontTopY, hd - wallT},
			{xMin, frontTopY, hd - wallT},
		})
	}

	// Corrugated vertical wall ribs on front and rear walls.
	frontRibs := 5
	for i := 0; i < frontRibs; i++ {
		u := -0.36 + 0.72*float64(i)/float64(frontRibs-1)
		rx := u * w
		ribH := frontH - 0.14
		b.body.addBeveledRibZ(rx, innerFloorY+0.07, innerFloorY+0.07+ribH, hd, 0.024, 0.048, 1)
		rearRibH := rearH - 0.16
		b.body.addBeveledRibZ(rx, innerFloorY+0.08, innerFloorY+0.08+rearRibH, -hd, 0.024, 0.048, -1)
	}

	// Corrugated vertical wall ribs on left and right sides (following the slant).
	sideRibs := 4
	for _, side := range []float64{-1, 1} {
		for i := 0; i < sideRibs; i++ {
			t := 0.16 + 0.68*float64(i)/float64(sideRibs-1)
			rz := -hd + t*d
			topY := rearTopY + (frontTopY-rearTopY)*t - 0.08
			b.body.addBeveledRibX(side*hw, innerFloorY+0.07, topY, rz, 0.022, 0.046, side)
		}
	}

	// Structural lower bumper rub-rail around the base of the tub.
	railH := 0.06
	railT := 0.026
	b.trim.addBox(mdmpbVec3{0, baseY + railH*0.5, hd + railT*0.5}, mdmpbVec3{w + railT*2, railH, railT})
	b.trim.addBox(mdmpbVec3{0, baseY + railH*0.5, -hd - railT*0.5}, mdmpbVec3{w + railT*2, railH, railT})
	b.trim.addBox(mdmpbVec3{-hw - railT*0.5, baseY + railH*0.5, 0}, mdmpbVec3{railT, railH, d})
	b.trim.addBox(mdmpbVec3{hw + railT*0.5, baseY + railH*0.5, 0}, mdmpbVec3{railT, railH, d})

	// Heavy tubular top rim following the slanted profile.
	rimT := 0.045
	b.trim.addBox(mdmpbVec3{0, rearTopY + rimT*0.35, -hd + rimT*0.3}, mdmpbVec3{w + 0.05, rimT, rimT * 1.2})
	b.trim.addBox(mdmpbVec3{0, frontTopY + rimT*0.35, hd - rimT*0.3}, mdmpbVec3{w + 0.05, rimT, rimT * 1.2})
	for _, side := range []float64{-1, 1} {
		x0 := side * (hw - 0.015)
		x1 := side * (hw + 0.028)
		xMin, xMax := x0, x1
		if side < 0 {
			xMin, xMax = x1, x0
		}
		b.trim.addPrism8([8]mdmpbVec3{
			{xMin, rearTopY - 0.01, -hd},
			{xMax, rearTopY - 0.01, -hd},
			{xMax, frontTopY - 0.01, hd},
			{xMin, frontTopY - 0.01, hd},
			{xMin, rearTopY + rimT*0.8, -hd},
			{xMax, rearTopY + rimT*0.8, -hd},
			{xMax, frontTopY + rimT*0.8, hd},
			{xMin, frontTopY + rimT*0.8, hd},
		})
	}

	// Vertical corner angle-iron guards.
	cornerW := 0.055
	for _, sx := range []float64{-1, 1} {
		b.trim.addBox(mdmpbVec3{sx * (hw + 0.008), baseY + (frontTopY-baseY)*0.5, hd + 0.008}, mdmpbVec3{cornerW, frontTopY - baseY, cornerW})
		b.trim.addBox(mdmpbVec3{sx * (hw + 0.008), baseY + (rearTopY-baseY)*0.5, -hd - 0.008}, mdmpbVec3{cornerW, rearTopY - baseY, cornerW})
	}

	// Reinforced side forklift pockets (front-loader sleeves) on both sides.
	pocketY := baseY + (frontTopY-baseY)*0.48
	pocketH := 0.16
	pocketOut := 0.11
	pocketLen := d * 0.72
	pocketWall := 0.018
	for _, side := range []float64{-1, 1} {
		cx := side * (hw + pocketOut*0.5)
		// Top plate, bottom plate, and outer steel sleeve plate forming a hollow fork channel.
		b.trim.addBox(mdmpbVec3{cx, pocketY + pocketH*0.5 - pocketWall*0.5, 0.02}, mdmpbVec3{pocketOut, pocketWall, pocketLen})
		b.trim.addBox(mdmpbVec3{cx, pocketY - pocketH*0.5 + pocketWall*0.5, 0.02}, mdmpbVec3{pocketOut, pocketWall, pocketLen})
		b.trim.addBox(mdmpbVec3{side * (hw + pocketOut - pocketWall*0.5), pocketY, 0.02}, mdmpbVec3{pocketWall, pocketH, pocketLen})
		// Rear stop cap.
		b.trim.addBox(mdmpbVec3{cx, pocketY, 0.02 - pocketLen*0.5 + pocketWall*0.5}, mdmpbVec3{pocketOut, pocketH, pocketWall})
		// Flared front fork entry bumper lip.
		b.trim.addBox(mdmpbVec3{side * (hw + pocketOut + 0.012), pocketY, 0.02 + pocketLen*0.5 - 0.015}, mdmpbVec3{0.032, pocketH + 0.03, 0.03})
		// Diagonal support gussets under the sleeve.
		for _, gz := range []float64{-pocketLen * 0.30, pocketLen * 0.30} {
			xIn := side * hw
			xOut := side * (hw + pocketOut*0.85)
			xMin, xMax := xIn, xOut
			if side < 0 {
				xMin, xMax = xOut, xIn
			}
			b.trim.addPrism8([8]mdmpbVec3{
				{xMin, pocketY - pocketH*0.5 - 0.10, gz - 0.012},
				{xMax, pocketY - pocketH*0.5 - 0.02, gz - 0.012},
				{xMax, pocketY - pocketH*0.5 - 0.02, gz + 0.012},
				{xMin, pocketY - pocketH*0.5 - 0.10, gz + 0.012},
				{xMin, pocketY - pocketH*0.5, gz - 0.012},
				{xMax, pocketY - pocketH*0.5, gz - 0.012},
				{xMax, pocketY - pocketH*0.5, gz + 0.012},
				{xMin, pocketY - pocketH*0.5, gz + 0.012},
			})
		}
	}

	// Front drain plug on lower-right side.
	b.metal.addCylinder(
		mdmpbVec3{hw - 0.16, baseY + 0.09, hd},
		mdmpbVec3{hw - 0.16, baseY + 0.09, hd + 0.035},
		0.028, 0.024, 8, false, true,
	)

	// Hazard/capacity decal plate on front wall and reflective corner bars.
	b.decal.addBox(mdmpbVec3{0, frontTopY - 0.13, hd + 0.008}, mdmpbVec3{w * 0.38, 0.12, 0.008})
	for _, sx := range []float64{-1, 1} {
		b.decal.addBox(mdmpbVec3{sx * (hw - 0.10), frontTopY - 0.13, hd + 0.010}, mdmpbVec3{0.10, 0.18, 0.008})
	}

	// Rubber lid bumper stops at the front top corners.
	for _, sx := range []float64{-1, 1} {
		b.rubber.addBox(mdmpbVec3{sx * (hw - 0.08), frontTopY + rimT*0.95, hd - 0.02}, mdmpbVec3{0.08, 0.022, 0.045})
	}

	// Rear hinge rod and hinge knuckles.
	hingePivot := mdmpbVec3{0, rearTopY + rimT*0.75, -hd - 0.012}
	b.metal.addCylinder(
		mdmpbVec3{-hw - 0.04, hingePivot.y, hingePivot.z},
		mdmpbVec3{hw + 0.04, hingePivot.y, hingePivot.z},
		0.014, 0.014, 12, true, true,
	)
	for _, kx := range []float64{-hw + 0.12, -0.08, 0.08, hw - 0.12} {
		b.trim.addBox(mdmpbVec3{kx, hingePivot.y - 0.025, hingePivot.z + 0.02}, mdmpbVec3{0.05, 0.055, 0.055})
	}

	// Split hinged HDPE plastic lids resting along the slanted rim.
	slopeLen := math.Hypot(d+0.08, rearTopY-frontTopY)
	slopeAngle := math.Atan2(rearTopY-frontTopY, d+0.08) // positive pitch down toward +Z
	lidW := w*0.5 - 0.018
	lidT := 0.036

	// Subtle organic asymmetry between left and right split lids when partially open.
	asym := 0.0
	if openFrac > 0.02 && openFrac < 0.98 {
		asym = (b.rng.Float64()*2.0 - 1.0) * 0.09
	}

	for idx, side := range []float64{-1, 1} {
		lidOpen := openFrac
		if idx == 0 {
			lidOpen = mdmpbClamp(openFrac+asym, 0, 1)
		} else {
			lidOpen = mdmpbClamp(openFrac-asym*0.7, 0, 1)
		}
		// Closed lid pitches down by +slopeAngle around +X; opening rotates negatively around +X (lifting front up and back).
		rotAngle := slopeAngle - lidOpen*(108.0*math.Pi/180.0)
		xCenter := side * (w*0.25 + 0.004)
		pivot := mdmpbVec3{xCenter, hingePivot.y, hingePivot.z}
		xform := func(local mdmpbVec3) mdmpbVec3 {
			return pivot.add(local.rotX(rotAngle))
		}

		// Main lid panel.
		b.lid.addBoxTransformed(mdmpbVec3{0, lidT * 0.5, slopeLen * 0.5}, mdmpbVec3{lidW, lidT, slopeLen}, xform)
		// Overlapping front rain lip & finger handle flange.
		b.lid.addBoxTransformed(mdmpbVec3{0, -0.025, slopeLen - 0.015}, mdmpbVec3{lidW, 0.065, 0.032}, xform)
		b.lid.addBoxTransformed(mdmpbVec3{0, -0.048, slopeLen + 0.012}, mdmpbVec3{lidW * 0.42, 0.022, 0.036}, xform)
		// Side drip edges.
		for _, edge := range []float64{-1, 1} {
			b.lid.addBoxTransformed(mdmpbVec3{edge * (lidW*0.5 - 0.016), -0.014, slopeLen * 0.5}, mdmpbVec3{0.032, 0.038, slopeLen}, xform)
		}
		// 4 molded stiffening ribs running front-to-back on top of each lid.
		for r := 0; r < 4; r++ {
			rx := -lidW*0.36 + lidW*0.72*float64(r)/3.0
			b.lid.addBoxTransformed(mdmpbVec3{rx, lidT + 0.012, slopeLen * 0.50}, mdmpbVec3{0.042, 0.024, slopeLen * 0.84}, xform)
		}
		// Rear hinge sleeves wrapping around the hinge rod.
		for _, hx := range []float64{-lidW * 0.32, lidW * 0.32} {
			b.lid.addBoxTransformed(mdmpbVec3{hx, 0.0, 0.02}, mdmpbVec3{0.08, 0.048, 0.055}, xform)
		}
	}

	if fillFrac > 0 {
		b.addInteriorWaste(w-wallT*2-0.06, d-wallT*2-0.06, innerFloorY, frontTopY-0.04, fillFrac)
	}
}

// ============================================================================
// Style 2: Heavy-Duty Open-Top Construction Roll-Off Skip Bin
// ============================================================================

func (b *mdmpbBuilder) buildRolloff(w, d, h, openFrac, fillFrac float64, base string) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.055
	floorT := 0.060
	flare := 0.14 // bottom narrower than top by flare on each side

	var baseY float64
	if base == "casters" {
		baseY = 0.20
		b.addCasterSet(w*0.72, d*0.80, baseY, 0.075, 0.055, true)
		// Mid-length caster pair for heavy roll-off load.
		b.addCasterPair(w*0.72, 0, baseY, 0.075, 0.055, false)
	} else {
		baseY = 0.18
		b.addSkidRails(w*0.62, d*0.96, baseY, 0.14, true)
	}

	topY := h * 0.96
	innerFloorY := baseY + floorT
	botHW := hw - flare

	// Heavy steel floor plate.
	b.body.addBox(mdmpbVec3{0, baseY + floorT*0.5, 0}, mdmpbVec3{botHW * 2, floorT, d})

	// Front bulkhead wall (+Z), trapezoidal to match flared sides.
	b.body.addPrism8([8]mdmpbVec3{
		{-botHW, innerFloorY, hd - wallT},
		{botHW, innerFloorY, hd - wallT},
		{botHW, innerFloorY, hd},
		{-botHW, innerFloorY, hd},
		{-hw, topY, hd - wallT},
		{hw, topY, hd - wallT},
		{hw, topY, hd},
		{-hw, topY, hd},
	})

	// Flared left and right side walls.
	for _, side := range []float64{-1, 1} {
		bxOut := side * botHW
		bxIn := side * (botHW - wallT)
		txOut := side * hw
		txIn := side * (hw - wallT)
		if side < 0 {
			b.body.addPrism8([8]mdmpbVec3{
				{bxOut, innerFloorY, -hd},
				{bxIn, innerFloorY, -hd},
				{bxIn, innerFloorY, hd - wallT},
				{bxOut, innerFloorY, hd - wallT},
				{txOut, topY, -hd},
				{txIn, topY, -hd},
				{txIn, topY, hd - wallT},
				{txOut, topY, hd - wallT},
			})
		} else {
			b.body.addPrism8([8]mdmpbVec3{
				{bxIn, innerFloorY, -hd},
				{bxOut, innerFloorY, -hd},
				{bxOut, innerFloorY, hd - wallT},
				{bxIn, innerFloorY, hd - wallT},
				{txIn, topY, -hd},
				{txOut, topY, -hd},
				{txOut, topY, hd - wallT},
				{txIn, topY, hd - wallT},
			})
		}
	}

	// Heavy vertical steel channel buttress ribs along both flared side walls.
	ribCount := 6
	for _, side := range []float64{-1, 1} {
		for i := 0; i < ribCount; i++ {
			t := 0.08 + 0.84*float64(i)/float64(ribCount-1)
			rz := -hd + t*d
			ribHalfZ := 0.042
			ribDepth := 0.065
			bx0 := side * botHW
			bx1 := side * (botHW + ribDepth)
			tx0 := side * hw
			tx1 := side * (hw + ribDepth)
			if side < 0 {
				bx0, bx1 = bx1, bx0
				tx0, tx1 = tx1, tx0
			}
			b.trim.addPrism8([8]mdmpbVec3{
				{bx0, baseY + 0.02, rz - ribHalfZ},
				{bx1, baseY + 0.02, rz - ribHalfZ},
				{bx1, baseY + 0.02, rz + ribHalfZ},
				{bx0, baseY + 0.02, rz + ribHalfZ},
				{tx0, topY - 0.04, rz - ribHalfZ},
				{tx1, topY - 0.04, rz - ribHalfZ},
				{tx1, topY - 0.04, rz + ribHalfZ},
				{tx0, topY - 0.04, rz + ribHalfZ},
			})
		}

		// Mid-height horizontal belly reinforcement band.
		midY := baseY + (topY-baseY)*0.50
		midX := side * (botHW + flare*0.50 + 0.022)
		b.trim.addBox(mdmpbVec3{midX, midY, 0}, mdmpbVec3{0.055, 0.09, d * 0.98})

		// Tarp tie-down hooks along lower exterior rail.
		for i := 0; i < 5; i++ {
			hz := -hd*0.76 + (d*0.76)*float64(i)/4.0
			hx := side * (botHW + 0.045)
			b.metal.addCylinder(
				mdmpbVec3{hx, baseY + 0.14, hz - 0.025},
				mdmpbVec3{hx, baseY + 0.14, hz + 0.025},
				0.012, 0.012, 8, true, true,
			)
		}
	}

	// Massive tubular top perimeter rail (front, left, right).
	topRailH := 0.09
	topRailW := 0.095
	b.trim.addBox(mdmpbVec3{0, topY + topRailH*0.35, hd - topRailW*0.3}, mdmpbVec3{w + 0.14, topRailH, topRailW})
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(mdmpbVec3{side * (hw + 0.015), topY + topRailH*0.35, 0}, mdmpbVec3{topRailW, topRailH, d + 0.04})
	}

	// Front tarp roller / header bumper bar.
	b.lid.addCylinder(
		mdmpbVec3{-hw + 0.08, topY + topRailH*0.85, hd - 0.04},
		mdmpbVec3{hw - 0.08, topY + topRailH*0.85, hd - 0.04},
		0.036, 0.036, 12, true, true,
	)

	// Front bulkhead vertical ribs and iconic hook-lift A-frame & bail bar.
	for _, rx := range []float64{-botHW * 0.58, botHW * 0.58} {
		b.trim.addBox(mdmpbVec3{rx, baseY + (topY-baseY)*0.5, hd + 0.035}, mdmpbVec3{0.085, topY - baseY - 0.06, 0.07})
	}
	// Hook-lift A-frame gussets and cylindrical bail bar.
	bailY := baseY + (topY-baseY)*0.68
	bailZ := hd + 0.15
	for _, sx := range []float64{-1, 1} {
		b.trim.addPrism8([8]mdmpbVec3{
			{sx*0.22 - 0.03, baseY + 0.08, hd},
			{sx*0.22 + 0.03, baseY + 0.08, hd},
			{sx*0.22 + 0.03, baseY + 0.08, hd + 0.10},
			{sx*0.22 - 0.03, baseY + 0.08, hd + 0.10},
			{sx*0.18 - 0.03, bailY + 0.10, hd},
			{sx*0.18 + 0.03, bailY + 0.10, hd},
			{sx*0.18 + 0.03, bailY + 0.10, bailZ + 0.04},
			{sx*0.18 - 0.03, bailY + 0.10, bailZ + 0.04},
		})
	}
	// Thick steel hook-lift bail bar.
	b.metal.addCylinder(
		mdmpbVec3{-0.22, bailY, bailZ},
		mdmpbVec3{0.22, bailY, bailZ},
		0.032, 0.032, 12, true, true,
	)
	// Lower winch cable hook pin.
	b.metal.addCylinder(
		mdmpbVec3{-0.12, baseY + 0.14, hd + 0.09},
		mdmpbVec3{0.12, baseY + 0.14, hd + 0.09},
		0.022, 0.022, 10, true, true,
	)

	// Side forklift guide pockets near front-lower sides.
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(mdmpbVec3{side * (botHW + 0.055), baseY + 0.22, hd * 0.45}, mdmpbVec3{0.10, 0.15, 0.46})
	}

	// Rear swinging tailgate door at -Z, hinged along the left vertical corner (-X).
	doorH := topY - innerFloorY - 0.02
	hingeX := -botHW - 0.03
	hingeZ := -hd - 0.02
	// 3 heavy vertical barrel hinges on the left rear post.
	for _, fy := range []float64{0.18, 0.52, 0.86} {
		hy := innerFloorY + doorH*fy
		b.metal.addCylinder(
			mdmpbVec3{hingeX, hy - 0.06, hingeZ},
			mdmpbVec3{hingeX, hy + 0.06, hingeZ},
			0.028, 0.028, 10, true, true,
		)
	}

	// Swing tailgate outward around vertical Y axis at (hingeX, 0, hingeZ).
	doorAngle := -openFrac * (105.0 * math.Pi / 180.0)
	doorPivot := mdmpbVec3{hingeX, innerFloorY, hingeZ}
	doorXform := func(local mdmpbVec3) mdmpbVec3 {
		return doorPivot.add(local.rotY(doorAngle))
	}

	doorW := botHW * 2.0
	// Main tailgate steel plate.
	b.body.addBoxTransformed(mdmpbVec3{doorW * 0.5, doorH * 0.5, 0.025}, mdmpbVec3{doorW, doorH, wallT}, doorXform)
	// Tailgate perimeter steel frame and cross-ribs.
	b.trim.addBoxTransformed(mdmpbVec3{doorW * 0.5, doorH - 0.04, -0.02}, mdmpbVec3{doorW + 0.04, 0.08, 0.055}, doorXform)
	b.trim.addBoxTransformed(mdmpbVec3{doorW * 0.5, 0.04, -0.02}, mdmpbVec3{doorW + 0.04, 0.08, 0.055}, doorXform)
	b.trim.addBoxTransformed(mdmpbVec3{doorW * 0.5, doorH * 0.5, -0.02}, mdmpbVec3{doorW, 0.075, 0.05}, doorXform)
	for _, fx := range []float64{0.04, 0.35, 0.65, 0.96} {
		b.trim.addBoxTransformed(mdmpbVec3{doorW * fx, doorH * 0.5, -0.02}, mdmpbVec3{0.075, doorH, 0.05}, doorXform)
	}
	// Cam-lock vertical latch bar and lever handle on the right edge of the tailgate.
	b.metal.addBoxTransformed(mdmpbVec3{doorW - 0.06, doorH * 0.48, -0.06}, mdmpbVec3{0.026, doorH * 0.82, 0.026}, doorXform)
	b.metal.addBoxTransformed(mdmpbVec3{doorW - 0.14, doorH * 0.38, -0.085}, mdmpbVec3{0.18, 0.032, 0.026}, doorXform)
	// Hazard chevron plates on tailgate corners.
	for _, fx := range []float64{0.16, 0.84} {
		b.decal.addBoxTransformed(mdmpbVec3{doorW * fx, doorH * 0.72, -0.052}, mdmpbVec3{0.24, 0.20, 0.010}, doorXform)
	}

	// Front corner hazard stripes and rubber rear bumper stops.
	for _, sx := range []float64{-1, 1} {
		b.decal.addBox(mdmpbVec3{sx * (hw - 0.24), topY - 0.24, hd + 0.012}, mdmpbVec3{0.24, 0.22, 0.010})
		b.rubber.addBox(mdmpbVec3{sx * (botHW + 0.02), baseY + 0.10, -hd - 0.02}, mdmpbVec3{0.08, 0.12, 0.04})
	}

	if fillFrac > 0 {
		b.addInteriorWaste(botHW*2-wallT*2-0.08, d-wallT*2-0.12, innerFloorY, topY-0.06, fillFrac)
	}
}

// ============================================================================
// Style 3: European 4-Wheel Commercial Recycling Container (EN 840 1100L)
// ============================================================================

func (b *mdmpbBuilder) buildRecycling(w, d, h, openFrac, fillFrac float64, base string) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.036
	floorT := 0.040
	taper := 0.055

	var baseY float64
	if base == "skids" {
		baseY = 0.12
		b.addSkidRails(w*0.80, d*0.88, baseY, 0.08, false)
	} else {
		baseY = 0.20
		b.addCasterSet(w*0.76, d*0.72, baseY, 0.072, 0.044, true)
	}

	rimY := h * 0.80
	domePeakY := h * 0.99
	innerFloorY := baseY + floorT
	botHW := hw - taper
	botHD := hd - taper

	// Tapered molded body floor.
	b.body.addBox(mdmpbVec3{0, baseY + floorT*0.5, 0}, mdmpbVec3{botHW * 2, floorT, botHD * 2})

	// 4 tapered walls forming a hollow bin cavity.
	// Front wall (+Z).
	b.body.addPrism8([8]mdmpbVec3{
		{-botHW, innerFloorY, botHD - wallT},
		{botHW, innerFloorY, botHD - wallT},
		{botHW, innerFloorY, botHD},
		{-botHW, innerFloorY, botHD},
		{-hw, rimY, hd - wallT},
		{hw, rimY, hd - wallT},
		{hw, rimY, hd},
		{-hw, rimY, hd},
	})
	// Rear wall (-Z).
	b.body.addPrism8([8]mdmpbVec3{
		{-botHW, innerFloorY, -botHD},
		{botHW, innerFloorY, -botHD},
		{botHW, innerFloorY, -botHD + wallT},
		{-botHW, innerFloorY, -botHD + wallT},
		{-hw, rimY, -hd},
		{hw, rimY, -hd},
		{hw, rimY, -hd + wallT},
		{-hw, rimY, -hd + wallT},
	})
	// Left and right tapered side walls.
	for _, side := range []float64{-1, 1} {
		bxOut, bxIn := side*botHW, side*(botHW-wallT)
		txOut, txIn := side*hw, side*(hw-wallT)
		if side < 0 {
			b.body.addPrism8([8]mdmpbVec3{
				{bxOut, innerFloorY, -botHD + wallT},
				{bxIn, innerFloorY, -botHD + wallT},
				{bxIn, innerFloorY, botHD - wallT},
				{bxOut, innerFloorY, botHD - wallT},
				{txOut, rimY, -hd + wallT},
				{txIn, rimY, -hd + wallT},
				{txIn, rimY, hd - wallT},
				{txOut, rimY, hd - wallT},
			})
		} else {
			b.body.addPrism8([8]mdmpbVec3{
				{bxIn, innerFloorY, -botHD + wallT},
				{bxOut, innerFloorY, -botHD + wallT},
				{bxOut, innerFloorY, botHD - wallT},
				{bxIn, innerFloorY, botHD - wallT},
				{txIn, rimY, -hd + wallT},
				{txOut, rimY, -hd + wallT},
				{txOut, rimY, hd - wallT},
				{txIn, rimY, hd - wallT},
			})
		}
	}

	// Molded vertical stiffening ribs on front, back, and sides.
	for i := 0; i < 4; i++ {
		rx := -botHW*0.66 + (botHW*1.32)*float64(i)/3.0
		b.body.addBeveledRibZ(rx, innerFloorY+0.05, rimY-0.08, botHD+taper*0.45, 0.020, 0.042, 1)
		b.body.addBeveledRibZ(rx, innerFloorY+0.05, rimY-0.08, -(botHD + taper*0.45), 0.020, 0.042, -1)
	}
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 3; i++ {
			rz := -botHD*0.56 + (botHD*1.12)*float64(i)/2.0
			b.body.addBeveledRibX(side*(botHW+taper*0.45), innerFloorY+0.05, rimY-0.08, rz, 0.020, 0.042, side)
		}
	}

	// Reinforced European comb-lifter upper collar around top rim.
	collarH := 0.085
	collarOut := 0.048
	b.trim.addBox(mdmpbVec3{0, rimY - collarH*0.35, hd + collarOut*0.45}, mdmpbVec3{w + collarOut*2, collarH, collarOut})
	b.trim.addBox(mdmpbVec3{0, rimY - collarH*0.35, -hd - collarOut*0.45}, mdmpbVec3{w + collarOut*2, collarH, collarOut})
	b.trim.addBox(mdmpbVec3{-hw - collarOut*0.45, rimY - collarH*0.35, 0}, mdmpbVec3{collarOut, collarH, d})
	b.trim.addBox(mdmpbVec3{hw + collarOut*0.45, rimY - collarH*0.35, 0}, mdmpbVec3{collarOut, collarH, d})

	// DIN trunnion lifting lugs on left and right sides + molded corner push handles.
	trunY := baseY + (rimY-baseY)*0.66
	for _, side := range []float64{-1, 1} {
		wallX := side * (botHW + taper*0.66)
		// Mounting boss plate.
		b.trim.addCylinder(
			mdmpbVec3{wallX - side*0.01, trunY, 0},
			mdmpbVec3{wallX + side*0.032, trunY, 0},
			0.072, 0.066, 14, false, true,
		)
		// Protruding DIN steel lifting pin with end cap.
		b.metal.addCylinder(
			mdmpbVec3{wallX + side*0.025, trunY, 0},
			mdmpbVec3{wallX + side*0.105, trunY, 0},
			0.024, 0.024, 12, false, true,
		)
		b.metal.addCylinder(
			mdmpbVec3{wallX + side*0.095, trunY, 0},
			mdmpbVec3{wallX + side*0.115, trunY, 0},
			0.034, 0.034, 12, true, true,
		)
		// Side push/pull ergonomic handles near top corners.
		for _, hz := range []float64{-hd * 0.65, hd * 0.65} {
			b.trim.addBox(mdmpbVec3{side * (hw + collarOut + 0.022), rimY - 0.04, hz}, mdmpbVec3{0.028, 0.036, 0.18})
			b.trim.addBox(mdmpbVec3{side * (hw + collarOut + 0.006), rimY - 0.04, hz - 0.075}, mdmpbVec3{0.036, 0.036, 0.03})
			b.trim.addBox(mdmpbVec3{side * (hw + collarOut + 0.006), rimY - 0.04, hz + 0.075}, mdmpbVec3{0.036, 0.036, 0.03})
		}
	}

	// Bottom drain bung.
	b.metal.addCylinder(
		mdmpbVec3{0, baseY + 0.01, 0},
		mdmpbVec3{0, baseY - 0.015, 0},
		0.032, 0.028, 10, false, true,
	)

	// Front recycling emblem placard and rubber corner lid bumpers.
	b.decal.addBox(mdmpbVec3{0, baseY + (rimY-baseY)*0.56, botHD + taper*0.56 + 0.012}, mdmpbVec3{w * 0.44, 0.28, 0.008})
	for _, sx := range []float64{-1, 1} {
		b.rubber.addBox(mdmpbVec3{sx * (hw - 0.08), rimY + 0.012, hd + 0.01}, mdmpbVec3{0.07, 0.020, 0.04})
	}

	// Rear hinge bar and knuckles.
	hingePivot := mdmpbVec3{0, rimY + 0.018, -hd - 0.02}
	b.metal.addCylinder(
		mdmpbVec3{-hw + 0.06, hingePivot.y, hingePivot.z},
		mdmpbVec3{hw - 0.06, hingePivot.y, hingePivot.z},
		0.014, 0.014, 12, true, true,
	)
	for _, kx := range []float64{-hw + 0.16, -hw * 0.34, hw * 0.34, hw - 0.16} {
		b.trim.addBox(mdmpbVec3{kx, hingePivot.y - 0.018, hingePivot.z + 0.018}, mdmpbVec3{0.055, 0.048, 0.048})
	}

	// Domed hinged HDPE lid pivoting around rear hinge axis.
	lidAngle := -openFrac * (105.0 * math.Pi / 180.0)
	lidXform := func(local mdmpbVec3) mdmpbVec3 {
		return hingePivot.add(local.rotX(lidAngle))
	}

	lidW := w + collarOut*1.6
	lidD := d + collarOut*1.8
	domeRise := domePeakY - rimY
	// Build curved dome lid from 6 arched prism segments along Z.
	segs := 6
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		z0 := t0 * lidD
		z1 := t1 * lidD
		// Smooth dome profile rising smoothly from 0 at front/back to domeRise at center.
		y0 := domeRise * math.Sin(t0*math.Pi)
		y1 := domeRise * math.Sin(t1*math.Pi)
		thick := 0.034
		hx := lidW * 0.5
		b.lid.addPrism8Transformed([8]mdmpbVec3{
			{-hx, y0, z0},
			{hx, y0, z0},
			{hx, y1, z1},
			{-hx, y1, z1},
			{-hx, y0 + thick, z0},
			{hx, y0 + thick, z0},
			{hx, y1 + thick, z1},
			{-hx, y1 + thick, z1},
		}, lidXform)
	}
	// Closed side gable walls of the dome lid.
	for _, side := range []float64{-1, 1} {
		sx0 := side * (lidW*0.5 - 0.032)
		sx1 := side * (lidW * 0.5)
		if side < 0 {
			sx0, sx1 = sx1, sx0
		}
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			z0, z1 := t0*lidD, t1*lidD
			y0, y1 := domeRise*math.Sin(t0*math.Pi), domeRise*math.Sin(t1*math.Pi)
			b.lid.addPrism8Transformed([8]mdmpbVec3{
				{sx0, 0, z0},
				{sx1, 0, z0},
				{sx1, 0, z1},
				{sx0, 0, z1},
				{sx0, y0 + 0.02, z0},
				{sx1, y0 + 0.02, z0},
				{sx1, y1 + 0.02, z1},
				{sx0, y1 + 0.02, z1},
			}, lidXform)
		}
	}
	// Front recycling slot aperture trim and lift handle on the dome lid.
	b.trim.addBoxTransformed(mdmpbVec3{0, domeRise*0.66 + 0.025, lidD * 0.74}, mdmpbVec3{lidW * 0.52, 0.032, 0.14}, lidXform)
	b.trim.addBoxTransformed(mdmpbVec3{0, 0.015, lidD + 0.025}, mdmpbVec3{lidW * 0.36, 0.030, 0.045}, lidXform)

	if fillFrac > 0 {
		b.addInteriorWaste(botHW*2-wallT*2-0.06, botHD*2-wallT*2-0.06, innerFloorY, rimY-0.03, fillFrac)
	}
}

// ============================================================================
// Shared Undercarriage & Interior Waste Helpers
// ============================================================================

func (b *mdmpbBuilder) addCasterSet(spanX, spanZ, mountY, wheelR, wheelW float64, frontBrakes bool) {
	b.addCasterPair(spanX, spanZ*0.5, mountY, wheelR, wheelW, frontBrakes)
	b.addCasterPair(spanX, -spanZ*0.5, mountY, wheelR, wheelW, false)
}

func (b *mdmpbBuilder) addCasterPair(spanX, zPos, mountY, wheelR, wheelW float64, withBrake bool) {
	for _, side := range []float64{-1, 1} {
		cx := side * spanX * 0.5
		// Steel top mounting plate bolted to container floor.
		b.trim.addBox(mdmpbVec3{cx, mountY - 0.010, zPos}, mdmpbVec3{0.11, 0.020, 0.11})
		// Swivel fork yoke plates flanking the wheel.
		forkTop := mountY - 0.020
		axleY := wheelR
		forkH := forkTop - axleY + 0.02
		for _, fSide := range []float64{-1, 1} {
			b.metal.addBox(
				mdmpbVec3{cx + fSide*(wheelW*0.5+0.010), axleY + forkH*0.5 - 0.01, zPos},
				mdmpbVec3{0.014, forkH, 0.055},
			)
		}
		// Steel wheel axle and hub.
		b.metal.addCylinder(
			mdmpbVec3{cx - wheelW*0.5 - 0.022, axleY, zPos},
			mdmpbVec3{cx + wheelW*0.5 + 0.022, axleY, zPos},
			0.012, 0.012, 10, true, true,
		)
		b.metal.addCylinder(
			mdmpbVec3{cx - wheelW*0.5 - 0.004, axleY, zPos},
			mdmpbVec3{cx + wheelW*0.5 + 0.004, axleY, zPos},
			wheelR*0.52, wheelR*0.52, 14, true, true,
		)
		// Heavy rubber tire cylinder.
		b.rubber.addCylinder(
			mdmpbVec3{cx - wheelW*0.5, axleY, zPos},
			mdmpbVec3{cx + wheelW*0.5, axleY, zPos},
			wheelR, wheelR, 18, true, true,
		)
		if withBrake {
			b.metal.addBox(mdmpbVec3{cx, axleY + wheelR*0.68, zPos + wheelR*0.85}, mdmpbVec3{wheelW + 0.02, 0.016, 0.055})
		}
	}
}

func (b *mdmpbBuilder) addSkidRails(spanX, lengthZ, railH, railW float64, withRearRollers bool) {
	hl := lengthZ * 0.5
	for _, side := range []float64{-1, 1} {
		rx := side * spanX * 0.5
		// Main longitudinal steel skid beam with sled-tapered ends.
		b.trim.addPrism8([8]mdmpbVec3{
			{rx - railW*0.5, 0, -hl + 0.08},
			{rx + railW*0.5, 0, -hl + 0.08},
			{rx + railW*0.5, 0, hl - 0.08},
			{rx - railW*0.5, 0, hl - 0.08},
			{rx - railW*0.5, railH, -hl},
			{rx + railW*0.5, railH, -hl},
			{rx + railW*0.5, railH, hl},
			{rx - railW*0.5, railH, hl},
		})
	}
	// Transverse steel cross-members connecting the skid rails.
	crossCount := 3
	if lengthZ > 2.5 {
		crossCount = 5
	}
	for i := 0; i < crossCount; i++ {
		tz := -hl*0.80 + (lengthZ*0.80)*float64(i)/float64(crossCount-1)
		b.trim.addBox(mdmpbVec3{0, railH * 0.68, tz}, mdmpbVec3{spanX + railW, railH * 0.48, 0.08})
	}
	if withRearRollers {
		rollerR := railH * 0.52
		rollerZ := -hl + 0.14
		for _, side := range []float64{-1, 1} {
			rx := side * (spanX*0.5 + railW*0.5 + 0.09)
			b.metal.addCylinder(
				mdmpbVec3{rx - 0.08, rollerR, rollerZ},
				mdmpbVec3{rx + 0.08, rollerR, rollerZ},
				rollerR, rollerR, 16, true, true,
			)
			b.metal.addCylinder(
				mdmpbVec3{rx - 0.11, rollerR, rollerZ},
				mdmpbVec3{rx + 0.11, rollerR, rollerZ},
				rollerR*0.32, rollerR*0.32, 10, true, true,
			)
		}
	}
}

func (b *mdmpbBuilder) addInteriorWaste(innerW, innerD, floorY, topY, fillFrac float64) {
	usableH := topY - floorY
	if usableH <= 0.1 || innerW <= 0.2 || innerD <= 0.2 {
		return
	}
	fillH := usableH * (0.18 + 0.82*fillFrac)
	area := innerW * innerD

	// Deterministically stack plump knotted polyethylene trash bags.
	bagCount := int(math.Round((4.0 + area*3.0) * (0.25 + 0.75*fillFrac)))
	if bagCount < 3 {
		bagCount = 3
	}
	if bagCount > 32 {
		bagCount = 32
	}

	layers := int(math.Ceil(fillFrac * 3.0))
	if layers < 1 {
		layers = 1
	}

	for i := 0; i < bagCount; i++ {
		layer := i % layers
		layerFrac := (float64(layer) + 0.5) / float64(layers)
		rx := 0.15 + b.rng.Float64()*0.11
		rz := 0.15 + b.rng.Float64()*0.11
		ry := 0.14 + b.rng.Float64()*0.09
		if rx > innerW*0.34 {
			rx = innerW * 0.34
		}
		if rz > innerD*0.34 {
			rz = innerD * 0.34
		}
		if ry > usableH*0.28 {
			ry = usableH * 0.28
		}

		maxX := math.Max(0.02, innerW*0.5-rx-0.02)
		maxZ := math.Max(0.02, innerD*0.5-rz-0.02)
		bx := (b.rng.Float64()*2.0 - 1.0) * maxX
		bz := (b.rng.Float64()*2.0 - 1.0) * maxZ
		by := floorY + ry*0.85 + layerFrac*math.Max(0, fillH-ry*1.65)
		if by+ry > topY+0.03 {
			by = topY + 0.03 - ry
		}
		phaseA := b.rng.Float64() * 2 * math.Pi
		phaseB := b.rng.Float64() * 2 * math.Pi
		b.trashBag.addLumpyBag(mdmpbVec3{bx, by, bz}, rx, ry, rz, 8, 12, phaseA, phaseB)

		// Pinched tie-knot neck and flared ears on top of the bag.
		knotY := by + ry*0.92
		b.trashBag.addCylinder(
			mdmpbVec3{bx, knotY - 0.02, bz},
			mdmpbVec3{bx, knotY + 0.045, bz},
			0.032, 0.018, 8, false, true,
		)
		b.trashBag.addCylinder(
			mdmpbVec3{bx, knotY + 0.040, bz},
			mdmpbVec3{bx, knotY + 0.085, bz},
			0.018, 0.052, 8, false, true,
		)
	}

	// Flattened & folded corrugated cardboard boxes wedged among/atop the bags.
	boxCount := int(math.Round((2.0 + area*1.5) * (0.30 + 0.70*fillFrac)))
	if boxCount < 2 {
		boxCount = 2
	}
	if boxCount > 16 {
		boxCount = 16
	}
	for i := 0; i < boxCount; i++ {
		cw := math.Min(innerW*0.65, 0.28+b.rng.Float64()*0.34)
		cd := math.Min(innerD*0.65, 0.24+b.rng.Float64()*0.32)
		ch := 0.022 + b.rng.Float64()*0.028

		maxX := math.Max(0.02, innerW*0.5-cw*0.52-0.02)
		maxZ := math.Max(0.02, innerD*0.5-cd*0.52-0.02)
		cx := (b.rng.Float64()*2.0 - 1.0) * maxX
		cz := (b.rng.Float64()*2.0 - 1.0) * maxZ
		cy := floorY + 0.05 + (0.45+0.55*b.rng.Float64())*math.Max(0.05, fillH-0.08)
		if cy > topY {
			cy = topY
		}

		yaw := (b.rng.Float64()*2.0 - 1.0) * 0.75
		pitch := (b.rng.Float64()*2.0 - 1.0) * 0.28
		roll := (b.rng.Float64()*2.0 - 1.0) * 0.24
		center := mdmpbVec3{cx, cy, cz}
		xform := func(local mdmpbVec3) mdmpbVec3 {
			return center.add(local.rotX(pitch).rotZ(roll).rotY(yaw))
		}
		b.cardboard.addBoxTransformed(mdmpbVec3{}, mdmpbVec3{cw, ch, cd}, xform)
		// Slightly ajar folded top flap.
		b.cardboard.addBoxTransformed(mdmpbVec3{0, ch*0.55 + 0.008, cd * 0.22}, mdmpbVec3{cw * 0.96, 0.012, cd * 0.48}, xform)
	}
}

// ============================================================================
// Geometry Primitives & Math Helpers
// ============================================================================

type mdmpbVec3 struct {
	x, y, z float64
}

func (v mdmpbVec3) add(o mdmpbVec3) mdmpbVec3 {
	return mdmpbVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mdmpbVec3) sub(o mdmpbVec3) mdmpbVec3 {
	return mdmpbVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mdmpbVec3) scale(s float64) mdmpbVec3 {
	return mdmpbVec3{v.x * s, v.y * s, v.z * s}
}

func (v mdmpbVec3) dot(o mdmpbVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mdmpbVec3) cross(o mdmpbVec3) mdmpbVec3 {
	return mdmpbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mdmpbVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mdmpbVec3) norm() mdmpbVec3 {
	l := v.len()
	if l < 1e-12 {
		return mdmpbVec3{0, 1, 0}
	}
	return mdmpbVec3{v.x / l, v.y / l, v.z / l}
}

func (v mdmpbVec3) rotX(rad float64) mdmpbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdmpbVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func (v mdmpbVec3) rotY(rad float64) mdmpbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdmpbVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func (v mdmpbVec3) rotZ(rad float64) mdmpbVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdmpbVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mdmpbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mdmpbOrthoBasis(axis mdmpbVec3) (u, v mdmpbVec3) {
	ref := mdmpbVec3{0, 1, 0}
	if math.Abs(axis.dot(ref)) > 0.92 {
		ref = mdmpbVec3{1, 0, 0}
	}
	u = ref.cross(axis).norm()
	v = axis.cross(u).norm()
	return u, v
}

type mdmpbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdmpbSubmesh) addVertex(p, n mdmpbVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdmpbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdmpbSubmesh) addQuad(a, b, c, d mdmpbVec3) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, 1, 0)
	i2 := m.addVertex(c, n, 1, 1)
	i3 := m.addVertex(d, n, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mdmpbSubmesh) addPrism8(v [8]mdmpbVec3) {
	// v[0..3]: bottom (-X,-Z), (+X,-Z), (+X,+Z), (-X,+Z)
	// v[4..7]: top    (-X,-Z), (+X,-Z), (+X,+Z), (-X,+Z)
	m.addQuad(v[0], v[1], v[2], v[3]) // bottom
	m.addQuad(v[4], v[7], v[6], v[5]) // top
	m.addQuad(v[3], v[2], v[6], v[7]) // front (+Z)
	m.addQuad(v[1], v[0], v[4], v[5]) // back (-Z)
	m.addQuad(v[2], v[1], v[5], v[6]) // right (+X)
	m.addQuad(v[0], v[3], v[7], v[4]) // left (-X)
}

func (m *mdmpbSubmesh) addPrism8Transformed(v [8]mdmpbVec3, xform func(mdmpbVec3) mdmpbVec3) {
	var out [8]mdmpbVec3
	for i := 0; i < 8; i++ {
		out[i] = xform(v[i])
	}
	m.addPrism8(out)
}

func (m *mdmpbSubmesh) addBox(center, size mdmpbVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz
	m.addPrism8([8]mdmpbVec3{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1},
		{x0, y1, z0}, {x1, y1, z0}, {x1, y1, z1}, {x0, y1, z1},
	})
}

func (m *mdmpbSubmesh) addBoxTransformed(center, size mdmpbVec3, xform func(mdmpbVec3) mdmpbVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz
	m.addPrism8Transformed([8]mdmpbVec3{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1},
		{x0, y1, z0}, {x1, y1, z0}, {x1, y1, z1}, {x0, y1, z1},
	}, xform)
}

// addBeveledRibZ adds a vertical corrugated rib protruding along dirZ (+1 or -1) from wallZ.
func (m *mdmpbSubmesh) addBeveledRibZ(cx, y0, y1, wallZ, depth, width, dirZ float64) {
	if y1 <= y0+1e-4 {
		return
	}
	hw := width * 0.5
	hwTip := width * 0.34
	zBase := wallZ
	zTip := wallZ + dirZ*depth
	if dirZ > 0 {
		m.addPrism8([8]mdmpbVec3{
			{cx - hw, y0, zBase},
			{cx + hw, y0, zBase},
			{cx + hwTip, y0 + 0.015, zTip},
			{cx - hwTip, y0 + 0.015, zTip},
			{cx - hw, y1, zBase},
			{cx + hw, y1, zBase},
			{cx + hwTip, y1 - 0.015, zTip},
			{cx - hwTip, y1 - 0.015, zTip},
		})
	} else {
		m.addPrism8([8]mdmpbVec3{
			{cx - hwTip, y0 + 0.015, zTip},
			{cx + hwTip, y0 + 0.015, zTip},
			{cx + hw, y0, zBase},
			{cx - hw, y0, zBase},
			{cx - hwTip, y1 - 0.015, zTip},
			{cx + hwTip, y1 - 0.015, zTip},
			{cx + hw, y1, zBase},
			{cx - hw, y1, zBase},
		})
	}
}

// addBeveledRibX adds a vertical corrugated rib protruding along dirX (+1 or -1) from wallX.
func (m *mdmpbSubmesh) addBeveledRibX(wallX, y0, y1, cz, depth, width, dirX float64) {
	if y1 <= y0+1e-4 {
		return
	}
	hw := width * 0.5
	hwTip := width * 0.34
	xBase := wallX
	xTip := wallX + dirX*depth
	if dirX > 0 {
		m.addPrism8([8]mdmpbVec3{
			{xBase, y0, cz - hw},
			{xTip, y0 + 0.015, cz - hwTip},
			{xTip, y0 + 0.015, cz + hwTip},
			{xBase, y0, cz + hw},
			{xBase, y1, cz - hw},
			{xTip, y1 - 0.015, cz - hwTip},
			{xTip, y1 - 0.015, cz + hwTip},
			{xBase, y1, cz + hw},
		})
	} else {
		m.addPrism8([8]mdmpbVec3{
			{xTip, y0 + 0.015, cz - hwTip},
			{xBase, y0, cz - hw},
			{xBase, y0, cz + hw},
			{xTip, y0 + 0.015, cz + hwTip},
			{xTip, y1 - 0.015, cz - hwTip},
			{xBase, y1, cz - hw},
			{xBase, y1, cz + hw},
			{xTip, y1 - 0.015, cz + hwTip},
		})
	}
}

func (m *mdmpbSubmesh) addCylinder(p0, p1 mdmpbVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	axisVec := p1.sub(p0)
	h := axisVec.len()
	if h < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	axis := axisVec.scale(1.0 / h)
	u, v := mdmpbOrthoBasis(axis)
	dr := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uCoord := float64(j) / float64(segs)
		ang := 2 * math.Pi * uCoord
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(axis.scale(dr)).norm()
		ring0[j] = m.addVertex(p0.add(radial.scale(r0)), n, uCoord, 0)
		ring1[j] = m.addVertex(p1.add(radial.scale(r1)), n, uCoord, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capStart && r0 > 1e-7 {
		n0 := axis.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, capRing[(j+1)%segs], capRing[j])
		}
	}
	if capEnd && r1 > 1e-7 {
		n1 := axis
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, capRing[j], capRing[(j+1)%segs])
		}
	}
}

func (m *mdmpbSubmesh) addLumpyBag(center mdmpbVec3, rx, ry, rz float64, stacks, slices int, phaseA, phaseB float64) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		vFrac := float64(i) / float64(stacks)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			uFrac := float64(j) / float64(slices)
			theta := 2 * math.Pi * uFrac
			st, ct := math.Sin(theta), math.Cos(theta)
			// Organic gravity-sagging + lumpy silhouette.
			lump := 1.0 + 0.08*math.Sin(3*theta+phaseA)*sp + 0.06*math.Cos(2*phi+phaseB)*sp
			sag := 1.0 + 0.10*math.Max(0, -cp)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mdmpbVec3{
				x: center.x + rx*lump*sag*nx,
				y: center.y + ry*lump*ny,
				z: center.z + rz*lump*sag*nz,
			}
			n := mdmpbVec3{nx / rx, ny / ry, nz / rz}.norm()
			grid[i][j] = m.addVertex(p, n, uFrac, vFrac)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				m.addTri(a, b, c)
			}
			if i < stacks-1 {
				m.addTri(a, c, d)
			}
		}
	}
}
