package meshfl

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
	mflsDefaultStyle   = "cart"
	mflsDefaultCanopy  = true
	mflsDefaultFlowers = true
	mflsDefaultSeed    = int64(1)
	mflsCylSegs        = 12
)

var MeshflowerstallCommand = &clikit.Command{
	Name:    "meshflowerstall",
	Summary: "Generate procedural street-market florist stall GLBs (cart, stand, booth)",
	Define:  mflsDefine,
}

type mflsOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Canopy  bool
	Flowers bool
	Seed    int64
}

type mflsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Canopy    bool       `json:"canopy"`
	Flowers   bool       `json:"flowers"`
	Seed      int64      `json:"seed"`
	Buckets   int        `json:"buckets"`
	Pots      int        `json:"pots"`
	Bouquets  int        `json:"bouquets"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mflsResult struct {
	clikit.Result
	mflsReport
}

func mflsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		canopy  bool
		flowers bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mflsDefaultStyle, "florist stall `style`: cart, stand, or booth")
	fs.Float64Var(&width, "width", 0, "overall stall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall stall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall stall `height` in meters (0 uses style default)")
	fs.BoolVar(&canopy, "canopy", mflsDefaultCanopy, "include overhead striped canvas awning or roof canopy")
	fs.BoolVar(&flowers, "flowers", mflsDefaultFlowers, "populate tiers with flower buckets, terracotta pots, and bouquets")
	fs.Int64Var(&seed, "seed", mflsDefaultSeed, "deterministic PRNG `seed` for flower arrangement and bouquet variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flowerstall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flowerstall needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mflsValidStyle(style) {
			return clikit.Usagef("-style must be cart, stand, or booth, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mflsOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Canopy:  canopy,
			Flowers: flowers,
			Seed:    seed,
		}

		rep, err := mflsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshflowerstall"},
			mflsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, canopy=%t, flowers=%t, buckets=%d, pots=%d, bouquets=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Canopy, rep.Flowers, rep.Buckets, rep.Pots, rep.Bouquets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mflsValidStyle(s string) bool {
	switch s {
	case "cart", "stand", "booth":
		return true
	default:
		return false
	}
}

func mflsDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "stand":
		return 1.90, 1.05, 2.15
	case "booth":
		return 2.60, 1.50, 2.55
	default: // cart
		return 2.10, 1.15, 2.35
	}
}

type mflsMatDef struct {
	name        string
	color       [4]float32
	roughness   float32
	metallic    float32
	doubleSided bool
}

// mflsRNG is a deterministic splitmix64 PRNG.
type mflsRNG struct {
	state uint64
}

func mflsNewRNG(seed int64) *mflsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mflsRNG{state: s}
}

func (r *mflsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mflsRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mflsRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mflsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mflsSubmesh) addVertex(pos, nrm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, nrm)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mflsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, c, b)
}

func (s *mflsSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

type mflsBuilder struct {
	woodPrimary     *mflsSubmesh
	woodDark        *mflsSubmesh
	wroughtIron     *mflsSubmesh
	awningPrimary   *mflsSubmesh
	awningCream     *mflsSubmesh
	zincBucket      *mflsSubmesh
	terracottaPot   *mflsSubmesh
	pottingSoil     *mflsSubmesh
	foliageGreen    *mflsSubmesh
	blossomCrimson  *mflsSubmesh
	blossomGold     *mflsSubmesh
	blossomLavender *mflsSubmesh
	blossomBlush    *mflsSubmesh
	chalkboard      *mflsSubmesh

	buckets  int
	pots     int
	bouquets int
	rng      *mflsRNG
}

func mflsNewBuilder(seed int64) *mflsBuilder {
	return &mflsBuilder{
		woodPrimary:     &mflsSubmesh{},
		woodDark:        &mflsSubmesh{},
		wroughtIron:     &mflsSubmesh{},
		awningPrimary:   &mflsSubmesh{},
		awningCream:     &mflsSubmesh{},
		zincBucket:      &mflsSubmesh{},
		terracottaPot:   &mflsSubmesh{},
		pottingSoil:     &mflsSubmesh{},
		foliageGreen:    &mflsSubmesh{},
		blossomCrimson:  &mflsSubmesh{},
		blossomGold:     &mflsSubmesh{},
		blossomLavender: &mflsSubmesh{},
		blossomBlush:    &mflsSubmesh{},
		chalkboard:      &mflsSubmesh{},
		rng:             mflsNewRNG(seed),
	}
}

func (b *mflsBuilder) allSubmeshes() []*mflsSubmesh {
	return []*mflsSubmesh{
		b.woodPrimary, b.woodDark, b.wroughtIron,
		b.awningPrimary, b.awningCream,
		b.zincBucket, b.terracottaPot, b.pottingSoil,
		b.foliageGreen, b.blossomCrimson, b.blossomGold,
		b.blossomLavender, b.blossomBlush, b.chalkboard,
	}
}

func mflsStyleMaterials(style string) (woodPrimary, woodDark, iron, awningPrimary mflsMatDef) {
	switch style {
	case "stand":
		woodPrimary = mflsMatDef{
			name:      "painted_wood_trim",
			color:     [4]float32{0.34, 0.25, 0.17, 1},
			roughness: 0.66,
			metallic:  0.0,
		}
		woodDark = mflsMatDef{
			name:      "walnut_accent",
			color:     [4]float32{0.20, 0.13, 0.08, 1},
			roughness: 0.62,
			metallic:  0.0,
		}
		iron = mflsMatDef{
			name:      "parisian_wrought_iron",
			color:     [4]float32{0.10, 0.22, 0.16, 1},
			roughness: 0.44,
			metallic:  0.72,
		}
		awningPrimary = mflsMatDef{
			name:        "awning_forest_canvas",
			color:       [4]float32{0.13, 0.34, 0.22, 1},
			roughness:   0.86,
			metallic:    0.0,
			doubleSided: true,
		}
	case "booth":
		woodPrimary = mflsMatDef{
			name:      "market_cedar_timber",
			color:     [4]float32{0.56, 0.37, 0.21, 1},
			roughness: 0.72,
			metallic:  0.0,
		}
		woodDark = mflsMatDef{
			name:      "aged_oak_counter",
			color:     [4]float32{0.31, 0.19, 0.11, 1},
			roughness: 0.60,
			metallic:  0.0,
		}
		iron = mflsMatDef{
			name:      "forged_iron_hardware",
			color:     [4]float32{0.16, 0.16, 0.17, 1},
			roughness: 0.48,
			metallic:  0.82,
		}
		awningPrimary = mflsMatDef{
			name:        "awning_sage_canvas",
			color:       [4]float32{0.18, 0.39, 0.26, 1},
			roughness:   0.85,
			metallic:    0.0,
			doubleSided: true,
		}
	default: // cart
		woodPrimary = mflsMatDef{
			name:      "cart_honey_wood",
			color:     [4]float32{0.58, 0.39, 0.22, 1},
			roughness: 0.66,
			metallic:  0.0,
		}
		woodDark = mflsMatDef{
			name:      "cart_dark_walnut",
			color:     [4]float32{0.26, 0.16, 0.09, 1},
			roughness: 0.58,
			metallic:  0.0,
		}
		iron = mflsMatDef{
			name:      "forged_cart_iron",
			color:     [4]float32{0.15, 0.15, 0.16, 1},
			roughness: 0.46,
			metallic:  0.84,
		}
		awningPrimary = mflsMatDef{
			name:        "awning_crimson_canvas",
			color:       [4]float32{0.68, 0.14, 0.16, 1},
			roughness:   0.84,
			metallic:    0.0,
			doubleSided: true,
		}
	}
	return woodPrimary, woodDark, iron, awningPrimary
}

// mflsBuild constructs the procedural florist stall scene and summary report.
func mflsBuild(opts mflsOptions) (*scenemodel.Built, mflsReport, error) {
	if !mflsValidStyle(opts.Style) {
		return nil, mflsReport{}, fmt.Errorf("gen mesh flowerstall: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mflsReport{}, fmt.Errorf("gen mesh flowerstall: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mflsReport{}, fmt.Errorf("gen mesh flowerstall: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mflsReport{}, fmt.Errorf("gen mesh flowerstall: invalid height %v", opts.Height)
	}

	defW, defD, defH := mflsDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW == 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD == 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH == 0 {
		targetH = defH
	}

	b := mflsNewBuilder(opts.Seed)
	switch opts.Style {
	case "cart":
		mflsBuildCart(b, opts)
	case "stand":
		mflsBuildStand(b, opts)
	case "booth":
		mflsBuildBooth(b, opts)
	}

	// Ground strictly on y=0 and apply dimension scaling relative to style defaults.
	minY := math.Inf(1)
	for _, sm := range b.allSubmeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mflsReport{}, errors.New("gen mesh flowerstall: generated empty geometry")
	}

	sx := float32(targetW / defW)
	sy := float32(targetH / defH)
	sz := float32(targetD / defD)
	yShift := float32(minY)
	nonUniform := math.Abs(float64(sx-sy)) > 1e-6 || math.Abs(float64(sx-sz)) > 1e-6

	for _, sm := range b.allSubmeshes() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: p.X * sx,
				Y: (p.Y - yShift) * sy,
				Z: p.Z * sz,
			}
			if nonUniform {
				n := sm.normals[i]
				sm.normals[i] = mflsNormalize3(math3d.Vec3{
					X: n.X / sx,
					Y: n.Y / sy,
					Z: n.Z / sz,
				})
			}
		}
	}

	woodPrimaryMat, woodDarkMat, ironMat, awningPrimaryMat := mflsStyleMaterials(opts.Style)
	specs := []struct {
		sub *mflsSubmesh
		mat mflsMatDef
	}{
		{b.woodPrimary, woodPrimaryMat},
		{b.woodDark, woodDarkMat},
		{b.wroughtIron, ironMat},
		{b.awningPrimary, awningPrimaryMat},
		{b.awningCream, mflsMatDef{
			name:        "awning_cream_canvas",
			color:       [4]float32{0.93, 0.89, 0.80, 1},
			roughness:   0.85,
			metallic:    0.0,
			doubleSided: true,
		}},
		{b.zincBucket, mflsMatDef{
			name:      "galvanized_zinc_bucket",
			color:     [4]float32{0.66, 0.69, 0.72, 1},
			roughness: 0.36,
			metallic:  0.78,
		}},
		{b.terracottaPot, mflsMatDef{
			name:      "terracotta_clay_pot",
			color:     [4]float32{0.72, 0.34, 0.20, 1},
			roughness: 0.84,
			metallic:  0.0,
		}},
		{b.pottingSoil, mflsMatDef{
			name:      "rich_potting_soil",
			color:     [4]float32{0.16, 0.11, 0.08, 1},
			roughness: 0.96,
			metallic:  0.0,
		}},
		{b.foliageGreen, mflsMatDef{
			name:      "garden_foliage_green",
			color:     [4]float32{0.16, 0.42, 0.17, 1},
			roughness: 0.68,
			metallic:  0.0,
		}},
		{b.blossomCrimson, mflsMatDef{
			name:      "blossom_crimson_rose",
			color:     [4]float32{0.78, 0.10, 0.16, 1},
			roughness: 0.52,
			metallic:  0.0,
		}},
		{b.blossomGold, mflsMatDef{
			name:      "blossom_sunflower_gold",
			color:     [4]float32{0.95, 0.72, 0.08, 1},
			roughness: 0.50,
			metallic:  0.0,
		}},
		{b.blossomLavender, mflsMatDef{
			name:      "blossom_provence_lavender",
			color:     [4]float32{0.48, 0.30, 0.74, 1},
			roughness: 0.56,
			metallic:  0.0,
		}},
		{b.blossomBlush, mflsMatDef{
			name:      "blossom_blush_petal",
			color:     [4]float32{0.94, 0.72, 0.76, 1},
			roughness: 0.54,
			metallic:  0.0,
		}},
		{b.chalkboard, mflsMatDef{
			name:      "chalkboard_slate",
			color:     [4]float32{0.12, 0.14, 0.13, 1},
			roughness: 0.90,
			metallic:  0.0,
		}},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		matNames = append(matNames, sp.mat.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.WithArea(sp.sub.positions, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: sp.mat.name,
				BaseColor: math3d.Vec4{
					X: sp.mat.color[0],
					Y: sp.mat.color[1],
					Z: sp.mat.color[2],
					W: sp.mat.color[3],
				},
				Roughness:   sp.mat.roughness,
				Metallic:    sp.mat.metallic,
				DoubleSided: sp.mat.doubleSided,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("flowerstall")
	if err := root.AddChild(node); err != nil {
		return nil, mflsReport{}, fmt.Errorf("gen mesh flowerstall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"flowerstall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "flowerstall",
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

	rep := mflsReport{
		Style:     opts.Style,
		Width:     mflsRound4(targetW),
		Depth:     mflsRound4(targetD),
		Height:    mflsRound4(targetH),
		Canopy:    opts.Canopy,
		Flowers:   opts.Flowers,
		Seed:      opts.Seed,
		Buckets:   b.buckets,
		Pots:      b.pots,
		Bouquets:  b.bouquets,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mflsCleanVec3(bMin),
		BoundsMax: mflsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mflsWriteGLB(outPath string, opts mflsOptions) (mflsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mflsReport{}, errors.New("gen mesh flowerstall: output path is required")
	}
	built, rep, err := mflsBuild(opts)
	if err != nil {
		return mflsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflsReport{}, fmt.Errorf("gen mesh flowerstall: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflsReport{}, fmt.Errorf("gen mesh flowerstall: mkdir: %w", err)
	}
	if err := mflsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mflsReport{}, fmt.Errorf("gen mesh flowerstall: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mflsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mfls-*.tmp")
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

// mflsBuildCart builds a European 2-wheeled wooden sidewalk flower cart with
// spoked wheels, push handles, scalloped striped canvas awning, and galvanized
// zinc flower buckets brimming with roses, sunflowers, and lavender.
func mflsBuildCart(b *mflsBuilder, opts mflsOptions) {
	const (
		bedW     = 1.62
		bedD     = 0.94
		bedY     = 0.72
		bedH     = 0.14
		wheelR   = 0.42
		wheelX   = -0.44
		wheelZ   = bedD/2 + 0.08
		legX     = 0.62
		postTopY = 2.04
	)

	// Axle and two large spoked wooden carriage wheels.
	mflsAddCylinder(b.wroughtIron, wheelX, wheelR, -wheelZ-0.06, wheelX, wheelR, wheelZ+0.06, 0.022, 0.022, 10, true, true)
	mflsAddSpokedWheel(b, wheelX, wheelR, -wheelZ, wheelR, 0.055, 10)
	mflsAddSpokedWheel(b, wheelX, wheelR, wheelZ, wheelR, 0.055, 10)

	// Axle-to-bed suspension blocks and iron straps.
	for _, zSide := range []float64{-bedD/2 + 0.09, bedD/2 - 0.09} {
		mflsAddBox(b.woodDark, wheelX, (wheelR+bedY)/2, zSide, 0.10, bedY-wheelR, 0.07)
		mflsAddBox(b.wroughtIron, wheelX, wheelR+0.04, zSide, 0.12, 0.03, 0.09)
	}

	// Two sturdy front support legs on the right (+X) end with crossbar and diagonal braces.
	for _, zSide := range []float64{-bedD/2 + 0.08, bedD/2 - 0.08} {
		mflsAddBox(b.woodDark, legX, bedY/2, zSide, 0.065, bedY, 0.065)
		mflsAddBox(b.wroughtIron, legX, 0.025, zSide, 0.075, 0.05, 0.075)
		// Diagonal knee brace from leg up to chassis.
		mflsAddRotBox(b.woodDark, legX-0.14, bedY-0.15, zSide, 0.28, 0.045, 0.045, 0, 0, 0.65)
	}
	mflsAddBox(b.woodDark, legX, 0.28, 0, 0.05, 0.055, bedD-0.16)

	// Main wooden chassis frame and slatted bed.
	mflsAddBox(b.woodDark, 0, bedY, 0, bedW, 0.055, bedD)
	// Side apron skirt panels with corner trim moldings.
	mflsAddBox(b.woodPrimary, 0, bedY+bedH/2+0.02, bedD/2-0.02, bedW, bedH, 0.04)
	mflsAddBox(b.woodPrimary, 0, bedY+bedH/2+0.02, -bedD/2+0.02, bedW, bedH, 0.04)
	mflsAddBox(b.woodPrimary, -bedW/2+0.02, bedY+bedH/2+0.02, 0, 0.04, bedH, bedD-0.04)
	mflsAddBox(b.woodPrimary, bedW/2-0.02, bedY+bedH/2+0.02, 0, 0.04, bedH, bedD-0.04)

	// Decorative dark wood corner caps and top ledge rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mflsAddBox(b.woodDark, sx*(bedW/2), bedY+bedH/2+0.02, sz*(bedD/2), 0.07, bedH+0.06, 0.07)
		}
	}
	mflsAddBox(b.woodDark, 0, bedY+bedH+0.04, bedD/2, bedW+0.06, 0.035, 0.065)
	mflsAddBox(b.woodDark, 0, bedY+bedH+0.04, -bedD/2, bedW+0.06, 0.035, 0.065)
	mflsAddBox(b.woodDark, -bedW/2, bedY+bedH+0.04, 0, 0.065, 0.035, bedD+0.04)
	mflsAddBox(b.woodDark, bedW/2, bedY+bedH+0.04, 0, 0.065, 0.035, bedD+0.04)

	// Wooden push handles extending from the right (+X) end with crossbar grip.
	handleStartX := bedW / 2
	handleEndX := bedW/2 + 0.36
	for _, zSide := range []float64{-0.26, 0.26} {
		mflsAddCylinder(b.woodDark, handleStartX-0.04, bedY+0.06, zSide, handleEndX, bedY+0.13, zSide, 0.024, 0.020, 10, true, true)
		mflsAddCylinder(b.wroughtIron, handleStartX-0.02, bedY+0.06, zSide, handleStartX+0.05, bedY+0.07, zSide, 0.028, 0.028, 10, true, true)
	}
	mflsAddCylinder(b.woodPrimary, handleEndX-0.02, bedY+0.13, -0.28, handleEndX-0.02, bedY+0.13, 0.28, 0.020, 0.020, 10, true, true)

	// Two-tier display shelving inside the cart bed (front lower deck + raised rear tier).
	lowerDeckY := bedY + 0.08
	upperDeckY := bedY + 0.34
	mflsAddBox(b.woodPrimary, 0, lowerDeckY, 0.18, bedW-0.12, 0.035, 0.46)
	mflsAddBox(b.woodPrimary, 0, upperDeckY, -0.22, bedW-0.12, 0.035, 0.40)
	// Rear tier risers and front retaining lip rails.
	for _, xPost := range []float64{-0.64, 0, 0.64} {
		mflsAddBox(b.woodDark, xPost, (lowerDeckY+upperDeckY)/2, -0.22, 0.05, upperDeckY-lowerDeckY, 0.34)
	}
	mflsAddBox(b.woodDark, 0, upperDeckY+0.055, -0.02, bedW-0.12, 0.04, 0.025)
	mflsAddBox(b.woodDark, 0, upperDeckY+0.055, -0.41, bedW-0.12, 0.04, 0.025)

	// Small hanging chalkboard price plaque on the front (+Z) cart apron.
	mflsAddBox(b.woodDark, 0.12, bedY+0.06, bedD/2+0.035, 0.44, 0.22, 0.024)
	mflsAddBox(b.chalkboard, 0.12, bedY+0.06, bedD/2+0.048, 0.38, 0.16, 0.008)

	// Striped gabled canvas awning on 4 corner poles with scalloped valance.
	if opts.Canopy {
		postX := bedW/2 - 0.04
		postZ := bedD/2 - 0.04
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				px, pz := sx*postX, sz*postZ
				mflsAddCylinder(b.woodDark, px, bedY+bedH, pz, px, postTopY, pz, 0.024, 0.020, 10, true, true)
				// Turned finial cap.
				mflsAddEllipsoid(b.wroughtIron, px, postTopY+0.035, pz, 0.028, 0.04, 0.028, 8, 6)
			}
		}
		// Top perimeter frame rails.
		mflsAddBox(b.woodDark, 0, postTopY-0.02, postZ, postX*2+0.04, 0.035, 0.035)
		mflsAddBox(b.woodDark, 0, postTopY-0.02, -postZ, postX*2+0.04, 0.035, 0.035)
		mflsAddBox(b.woodDark, -postX, postTopY-0.02, 0, 0.035, 0.035, postZ*2+0.04)
		mflsAddBox(b.woodDark, postX, postTopY-0.02, 0, 0.035, 0.035, postZ*2+0.04)

		// Striped gabled canopy roof (8 alternating crimson & cream stripes along X).
		awningW := bedW + 0.34
		awningD := bedD + 0.34
		ridgeY := postTopY + 0.30
		eaveY := postTopY - 0.03
		mflsAddGabledStripedAwning(b, 0, eaveY, ridgeY, 0, awningW, awningD, 8)

		// Scalloped hanging valance flaps around all 4 eaves.
		mflsAddScallopValanceX(b, -awningW/2, awningW/2, eaveY, awningD/2, 0.14, 8, false)
		mflsAddScallopValanceX(b, -awningW/2, awningW/2, eaveY, -awningD/2, 0.14, 8, true)
		mflsAddScallopValanceZ(b, -awningD/2, awningD/2, eaveY, awningW/2, 0.14, 4, false)
		mflsAddScallopValanceZ(b, -awningD/2, awningD/2, eaveY, -awningW/2, 0.14, 4, true)
	}

	// Galvanized zinc flower buckets brimming with crimson roses, sunflowers, and lavender.
	if opts.Flowers {
		// Rear elevated tier: 5 tall zinc buckets.
		rearCount := 5
		for i := 0; i < rearCount; i++ {
			t := float64(i) / float64(rearCount-1)
			bx := -0.60 + t*1.20 + b.rng.rangeF(-0.02, 0.02)
			bz := -0.22 + b.rng.rangeF(-0.02, 0.02)
			bh := 0.25 + b.rng.rangeF(-0.015, 0.02)
			mflsAddZincBucket(b, bx, upperDeckY+0.018, bz, 0.105, 0.078, bh)
			switch i % 3 {
			case 0:
				mflsAddSunflowerBouquet(b, bx, upperDeckY+0.018+bh-0.02, bz, 0.125, 0.24)
			case 1:
				mflsAddLavenderBouquet(b, bx, upperDeckY+0.018+bh-0.02, bz, 0.115, 0.26)
			default:
				mflsAddRoseBouquet(b, bx, upperDeckY+0.018+bh-0.02, bz, 0.12, 0.20, b.blossomCrimson)
			}
		}

		// Front lower tier: 5 buckets alternating roses, blush blooms, and sunflowers.
		frontCount := 5
		for i := 0; i < frontCount; i++ {
			t := float64(i) / float64(frontCount-1)
			bx := -0.60 + t*1.20 + b.rng.rangeF(-0.02, 0.02)
			bz := 0.19 + b.rng.rangeF(-0.02, 0.02)
			bh := 0.22 + b.rng.rangeF(-0.015, 0.015)
			mflsAddZincBucket(b, bx, lowerDeckY+0.018, bz, 0.10, 0.074, bh)
			switch i % 3 {
			case 0:
				mflsAddRoseBouquet(b, bx, lowerDeckY+0.018+bh-0.02, bz, 0.115, 0.19, b.blossomCrimson)
			case 1:
				mflsAddRoseBouquet(b, bx, lowerDeckY+0.018+bh-0.02, bz, 0.115, 0.18, b.blossomBlush)
			default:
				mflsAddLavenderBouquet(b, bx, lowerDeckY+0.018+bh-0.02, bz, 0.11, 0.22)
			}
		}

		// Two freestanding sidewalk zinc buckets flanking the front-right ground corner.
		mflsAddZincBucket(b, 0.56, 0, bedD/2+0.18, 0.12, 0.09, 0.28)
		mflsAddSunflowerBouquet(b, 0.56, 0.26, bedD/2+0.18, 0.14, 0.27)
		mflsAddZincBucket(b, -0.68, 0, bedD/2+0.20, 0.11, 0.085, 0.25)
		mflsAddLavenderBouquet(b, -0.68, 0.23, bedD/2+0.20, 0.13, 0.25)
	}
}

// mflsBuildStand builds a Parisian dark-green wrought-iron 3-tier stepped
// sidewalk flower rack filled with terracotta pots, lush foliage, and hanging
// flower baskets.
func mflsBuildStand(b *mflsBuilder, opts mflsOptions) {
	const (
		rackW     = 1.72
		rackD     = 0.96
		tierCount = 3
		archTopY  = 1.96
	)

	// 3 stepped shelf specifications (front low -> middle -> rear high).
	tiers := []struct {
		y float64
		z float64
		d float64
	}{
		{y: 0.34, z: 0.30, d: 0.30},
		{y: 0.72, z: 0.00, d: 0.30},
		{y: 1.10, z: -0.30, d: 0.30},
	}

	// Side A-frame wrought-iron uprights, feet, and ornamental C-scrolls.
	for _, sx := range []float64{-1, 1} {
		px := sx * (rackW / 2)
		// Rear tall vertical post.
		mflsAddCylinder(b.wroughtIron, px, 0.04, -rackD/2+0.05, px, archTopY-0.18, -rackD/2+0.05, 0.020, 0.018, 10, true, true)
		// Front stepped diagonal rail connecting ground to top rear post.
		mflsAddCylinder(b.wroughtIron, px, 0.04, rackD/2-0.04, px, 1.18, -rackD/2+0.05, 0.018, 0.018, 10, true, true)
		// Front low leg and bottom tie bar.
		mflsAddCylinder(b.wroughtIron, px, 0.04, rackD/2-0.04, px, 0.36, rackD/2-0.04, 0.018, 0.018, 10, true, true)
		mflsAddCylinder(b.wroughtIron, px, 0.14, -rackD/2+0.05, px, 0.14, rackD/2-0.04, 0.015, 0.015, 10, true, true)
		// Cast-iron scrolled feet resting on y=0.
		mflsAddCylinder(b.wroughtIron, px, 0, -rackD/2+0.05, px, 0.05, -rackD/2+0.05, 0.042, 0.026, 10, true, true)
		mflsAddCylinder(b.wroughtIron, px, 0, rackD/2-0.04, px, 0.05, rackD/2-0.04, 0.042, 0.026, 10, true, true)

		// Ornamental side wrought-iron C-scrolls under shelves.
		mflsAddArcTube(b.wroughtIron, px, 0.44, -0.22, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}, 0.15, 0.011, 0.1, math.Pi*1.45, 12, 6)
		mflsAddArcTube(b.wroughtIron, px, 0.82, -0.34, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}, 0.12, 0.011, 0.2, math.Pi*1.55, 12, 6)
		mflsAddArcTube(b.wroughtIron, px, 1.48, -0.36, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}, 0.14, 0.011, -0.4, math.Pi*1.2, 12, 6)
	}

	// Rear decorative cross-bracing and arched top Parisian wrought-iron crest.
	mflsAddBox(b.wroughtIron, 0, 0.14, -rackD/2+0.05, rackW, 0.024, 0.024)
	mflsAddBox(b.wroughtIron, 0, 1.56, -rackD/2+0.05, rackW, 0.026, 0.026)
	mflsAddBox(b.wroughtIron, 0, archTopY-0.18, -rackD/2+0.05, rackW+0.04, 0.028, 0.028)

	// Arched crest scrollwork and central medallion sign plaque.
	mflsAddArcTube(b.wroughtIron, 0, archTopY-0.28, -rackD/2+0.05, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, 0.46, 0.015, 0.12, math.Pi-0.12, 18, 8)
	mflsAddArcTube(b.wroughtIron, -0.58, archTopY-0.12, -rackD/2+0.05, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, 0.14, 0.011, 0, math.Pi*1.4, 12, 6)
	mflsAddArcTube(b.wroughtIron, 0.58, archTopY-0.12, -rackD/2+0.05, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, 0.14, 0.011, -math.Pi*0.4, math.Pi, 12, 6)
	// Central oval medallion frame + chalkboard sign insert.
	mflsAddBox(b.wroughtIron, 0, archTopY-0.06, -rackD/2+0.05, 0.46, 0.20, 0.028)
	mflsAddBox(b.chalkboard, 0, archTopY-0.06, -rackD/2+0.065, 0.40, 0.14, 0.008)

	// 3 stepped slatted iron shelves with front filigree guard rails.
	for _, t := range tiers {
		// Shelf perimeter frame.
		mflsAddBox(b.wroughtIron, 0, t.y, t.z-t.d/2+0.012, rackW, 0.026, 0.024)
		mflsAddBox(b.wroughtIron, 0, t.y, t.z+t.d/2-0.012, rackW, 0.026, 0.024)
		// Horizontal iron slats.
		for s := 0; s < 5; s++ {
			fz := t.z - t.d/2 + 0.04 + float64(s)*(t.d-0.08)/4.0
			mflsAddBox(b.wroughtIron, 0, t.y, fz, rackW-0.04, 0.014, 0.018)
		}
		// Front decorative guard rail with vertical balusters.
		railZ := t.z + t.d/2 - 0.012
		mflsAddBox(b.wroughtIron, 0, t.y+0.075, railZ, rackW, 0.016, 0.016)
		for p := 0; p <= 10; p++ {
			px := -rackW/2 + 0.06 + float64(p)*(rackW-0.12)/10.0
			mflsAddCylinder(b.wroughtIron, px, t.y+0.01, railZ, px, t.y+0.075, railZ, 0.007, 0.007, 6, true, true)
		}
	}

	// Curved Parisian wrought-iron hood canopy with striped canvas roof.
	if opts.Canopy {
		hoodW := rackW + 0.16
		ribTopY := archTopY + 0.18
		ribFrontY := archTopY - 0.14
		ribRearZ := -rackD/2 + 0.04
		ribFrontZ := 0.34
		// 3 curved iron canopy ribs.
		for _, rx := range []float64{-hoodW / 2, 0, hoodW / 2} {
			mflsAddCylinder(b.wroughtIron, rx, ribTopY-0.04, ribRearZ, rx, ribFrontY, ribFrontZ, 0.016, 0.014, 8, true, true)
			// Underside curved scroll bracket.
			mflsAddCylinder(b.wroughtIron, rx, archTopY-0.22, ribRearZ, rx, ribFrontY+0.04, ribFrontZ-0.12, 0.012, 0.012, 8, true, true)
		}
		mflsAddBox(b.wroughtIron, 0, ribFrontY, ribFrontZ, hoodW+0.02, 0.022, 0.022)
		mflsAddBox(b.wroughtIron, 0, ribTopY-0.04, ribRearZ, hoodW+0.02, 0.022, 0.022)

		// Sloped alternating forest-green & cream striped canvas canopy panels.
		stripes := 8
		stripeW := hoodW / float64(stripes)
		for i := 0; i < stripes; i++ {
			x0 := -hoodW/2 + float64(i)*stripeW
			x1 := x0 + stripeW
			sm := b.awningPrimary
			if i%2 == 1 {
				sm = b.awningCream
			}
			mflsAddSlopedPanel(sm, x0, x1, ribTopY-0.02, ribRearZ-0.02, ribFrontY+0.01, ribFrontZ+0.03)
		}
		mflsAddScallopValanceX(b, -hoodW/2, hoodW/2, ribFrontY+0.01, ribFrontZ+0.03, 0.11, stripes, false)
	}

	// Terracotta clay pots, lush foliage, and hanging flower baskets.
	if opts.Flowers {
		for ti, t := range tiers {
			potCount := 5
			for i := 0; i < potCount; i++ {
				u := float64(i) / float64(potCount-1)
				px := -rackW/2 + 0.20 + u*(rackW-0.40) + b.rng.rangeF(-0.02, 0.02)
				pz := t.z + b.rng.rangeF(-0.02, 0.02)
				potH := 0.15 + b.rng.rangeF(-0.01, 0.015)
				mflsAddTerracottaPot(b, px, t.y+0.012, pz, 0.092, 0.064, potH)
				bloomY := t.y + 0.012 + potH - 0.015
				switch (ti*3 + i) % 4 {
				case 0:
					mflsAddRoseBouquet(b, px, bloomY, pz, 0.11, 0.17, b.blossomCrimson)
				case 1:
					mflsAddHydrangeaPlant(b, px, bloomY, pz, 0.115, 0.16, b.blossomLavender)
				case 2:
					mflsAddSunflowerBouquet(b, px, bloomY, pz, 0.11, 0.19)
				default:
					mflsAddHydrangeaPlant(b, px, bloomY, pz, 0.11, 0.15, b.blossomBlush)
				}
			}
		}

		// Two hanging wrought-iron flower baskets suspended from the upper sides/eaves.
		hookY := archTopY - 0.16
		hookZ := 0.20
		if !opts.Canopy {
			hookZ = -0.10
			// Add hanging bracket arms when canopy is disabled.
			for _, sx := range []float64{-1, 1} {
				px := sx * (rackW / 2)
				mflsAddCylinder(b.wroughtIron, px, hookY, -rackD/2+0.05, px+sx*0.08, hookY, hookZ, 0.014, 0.012, 8, true, true)
			}
		}
		mflsAddHangingBasket(b, -rackW/2+0.26, hookY, hookZ, 0.28, 0.13, b.blossomCrimson)
		mflsAddHangingBasket(b, rackW/2-0.26, hookY, hookZ, 0.28, 0.13, b.blossomBlush)
	}
}

// mflsBuildBooth builds a cozy timber town-square farmer's market florist booth
// with counter, chalkboard price sign, hanging dried herb bundles, and potted
// hydrangeas & flower buckets.
func mflsBuildBooth(b *mflsBuilder, opts mflsOptions) {
	const (
		boothW   = 2.30
		boothD   = 1.24
		counterH = 0.88
		eaveY    = 2.12
		ridgeY   = 2.55
	)

	// 4 heavy timber corner posts on dark timber plinth bases.
	postX := boothW/2 - 0.06
	postZ := boothD/2 - 0.06
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*postX, sz*postZ
			mflsAddBox(b.woodDark, px, 0.04, pz, 0.14, 0.08, 0.14)
			mflsAddBox(b.woodPrimary, px, eaveY/2, pz, 0.095, eaveY, 0.095)
			// Angled upper knee braces.
			mflsAddRotBox(b.woodDark, px-sx*0.18, eaveY-0.18, pz, 0.34, 0.055, 0.055, 0, 0, sx*0.78)
		}
	}

	// Front and side timber wainscot counter enclosure (planked panels + rails).
	frontZ := postZ
	mflsAddBox(b.woodPrimary, 0, counterH/2, frontZ, boothW-0.12, counterH-0.06, 0.055)
	// Vertical plank trim strips along the front wainscot.
	for i := 0; i <= 10; i++ {
		px := -postX + 0.10 + float64(i)*(2*postX-0.20)/10.0
		mflsAddBox(b.woodDark, px, counterH/2, frontZ+0.032, 0.022, counterH-0.12, 0.014)
	}
	// Horizontal base and top counter rails.
	mflsAddBox(b.woodDark, 0, 0.06, frontZ+0.02, boothW-0.04, 0.08, 0.075)
	mflsAddBox(b.woodDark, 0, counterH-0.04, frontZ+0.02, boothW-0.04, 0.06, 0.075)

	// Left and right side wainscot walls.
	for _, sx := range []float64{-1, 1} {
		mflsAddBox(b.woodPrimary, sx*postX, counterH/2, 0, 0.055, counterH-0.06, boothD-0.12)
		mflsAddBox(b.woodDark, sx*postX, 0.06, 0, 0.075, 0.08, boothD-0.04)
	}

	// Thick overhanging aged-oak service counter top.
	mflsAddBox(b.woodDark, 0, counterH+0.025, frontZ-0.14, boothW+0.12, 0.055, 0.56)

	// Stepped front sidewalk display shelf mounted in front of the counter.
	stepY := 0.44
	stepZ := frontZ + 0.22
	mflsAddBox(b.woodPrimary, 0, stepY, stepZ, boothW-0.16, 0.04, 0.34)
	for _, bx := range []float64{-0.82, 0, 0.82} {
		mflsAddBox(b.woodDark, bx, stepY/2, stepZ+0.10, 0.055, stepY, 0.055)
		mflsAddBox(b.woodDark, bx, stepY-0.05, stepZ-0.02, 0.05, 0.06, 0.30)
	}
	mflsAddBox(b.woodDark, 0, stepY+0.04, stepZ+0.16, boothW-0.16, 0.035, 0.025)

	// Rear timber slatted back wall and two interior display shelves.
	rearZ := -postZ
	mflsAddBox(b.woodPrimary, 0, eaveY*0.48, rearZ, boothW-0.12, eaveY*0.92, 0.045)
	for _, sy := range []float64{1.05, 1.48} {
		mflsAddBox(b.woodDark, 0, sy, rearZ+0.18, boothW-0.22, 0.038, 0.30)
		for _, bx := range []float64{-0.76, 0, 0.76} {
			mflsAddRotBox(b.woodDark, bx, sy-0.11, rearZ+0.12, 0.04, 0.22, 0.04, -0.75, 0, 0)
		}
	}

	// Overhead fascia beam and market signboard plaque.
	mflsAddBox(b.woodDark, 0, eaveY-0.05, frontZ, boothW+0.08, 0.10, 0.08)
	mflsAddBox(b.woodDark, 0, eaveY-0.05, rearZ, boothW+0.08, 0.10, 0.08)
	mflsAddBox(b.woodDark, -postX, eaveY-0.05, 0, 0.08, 0.10, boothD+0.08)
	mflsAddBox(b.woodDark, postX, eaveY-0.05, 0, 0.08, 0.10, boothD+0.08)
	// Market signboard on front fascia.
	mflsAddBox(b.woodDark, 0, eaveY-0.04, frontZ+0.06, 1.05, 0.24, 0.035)
	mflsAddBox(b.chalkboard, 0, eaveY-0.04, frontZ+0.08, 0.96, 0.18, 0.010)

	// Freestanding A-frame chalkboard price sign placed beside the front-right corner.
	mflsAddChalkboardSign(b, boothW/2+0.26, 0, frontZ+0.14, -0.32, 0.42, 0.76)

	// Pitched gabled timber roof with striped canvas panels and hanging dried herb bundles.
	if opts.Canopy {
		roofW := boothW + 0.42
		roofD := boothD + 0.50
		// Timber ridge beam and gable end triangles / rafters.
		mflsAddBox(b.woodDark, 0, ridgeY-0.04, 0, roofW, 0.075, 0.075)
		for _, rx := range []float64{-roofW/2 + 0.06, -0.55, 0.55, roofW/2 - 0.06} {
			mflsAddCylinder(b.woodDark, rx, ridgeY-0.04, 0, rx, eaveY-0.02, roofD/2, 0.026, 0.026, 6, true, true)
			mflsAddCylinder(b.woodDark, rx, ridgeY-0.04, 0, rx, eaveY-0.02, -roofD/2, 0.026, 0.026, 6, true, true)
		}
		mflsAddGabledStripedAwning(b, 0, eaveY, ridgeY, 0, roofW, roofD, 10)
		mflsAddScallopValanceX(b, -roofW/2, roofW/2, eaveY, roofD/2, 0.13, 10, false)
		mflsAddScallopValanceX(b, -roofW/2, roofW/2, eaveY, -roofD/2, 0.13, 10, true)

		// Hanging rod under front eave with suspended dried herb & lavender bundles.
		rodY := eaveY - 0.16
		rodZ := frontZ - 0.14
		mflsAddCylinder(b.wroughtIron, -postX+0.12, rodY, rodZ, postX-0.12, rodY, rodZ, 0.012, 0.012, 8, true, true)
		if opts.Flowers {
			for i := 0; i < 6; i++ {
				hx := -0.78 + float64(i)*0.31 + b.rng.rangeF(-0.02, 0.02)
				hl := 0.24 + b.rng.rangeF(-0.03, 0.04)
				mflsAddDriedHerbBundle(b, hx, rodY, rodZ, hl)
			}
		}
	}

	// Potted hydrangeas on counter & back shelves + zinc flower buckets on front shelf.
	if opts.Flowers {
		// Main counter: 4 lush potted hydrangeas + small wooden display crate.
		counterTopY := counterH + 0.052
		for i := 0; i < 4; i++ {
			px := -0.82 + float64(i)*0.48 + b.rng.rangeF(-0.02, 0.02)
			pz := frontZ - 0.14 + b.rng.rangeF(-0.03, 0.03)
			mflsAddTerracottaPot(b, px, counterTopY, pz, 0.105, 0.075, 0.16)
			bloomMat := b.blossomLavender
			if i%2 == 1 {
				bloomMat = b.blossomBlush
			}
			mflsAddHydrangeaPlant(b, px, counterTopY+0.145, pz, 0.135, 0.19, bloomMat)
		}

		// Wooden display crate on right counter corner holding 2 small rose pots.
		crateX := 0.86
		crateZ := frontZ - 0.14
		mflsAddBox(b.woodPrimary, crateX, counterTopY+0.055, crateZ, 0.38, 0.11, 0.26)
		mflsAddTerracottaPot(b, crateX-0.09, counterTopY+0.10, crateZ, 0.068, 0.05, 0.11)
		mflsAddRoseBouquet(b, crateX-0.09, counterTopY+0.195, crateZ, 0.085, 0.13, b.blossomCrimson)
		mflsAddTerracottaPot(b, crateX+0.09, counterTopY+0.10, crateZ, 0.068, 0.05, 0.11)
		mflsAddRoseBouquet(b, crateX+0.09, counterTopY+0.195, crateZ, 0.085, 0.13, b.blossomGold)

		// Front sidewalk step shelf: 6 galvanized zinc flower buckets.
		for i := 0; i < 6; i++ {
			bx := -0.86 + float64(i)*0.344 + b.rng.rangeF(-0.015, 0.015)
			bz := stepZ + b.rng.rangeF(-0.015, 0.015)
			bh := 0.24 + b.rng.rangeF(-0.015, 0.015)
			mflsAddZincBucket(b, bx, stepY+0.02, bz, 0.102, 0.076, bh)
			switch i % 3 {
			case 0:
				mflsAddSunflowerBouquet(b, bx, stepY+0.02+bh-0.02, bz, 0.125, 0.24)
			case 1:
				mflsAddRoseBouquet(b, bx, stepY+0.02+bh-0.02, bz, 0.12, 0.20, b.blossomCrimson)
			default:
				mflsAddLavenderBouquet(b, bx, stepY+0.02+bh-0.02, bz, 0.115, 0.24)
			}
		}

		// Rear wall shelves: potted hydrangeas and terracotta pots.
		for si, sy := range []float64{1.07, 1.50} {
			for i := 0; i < 5; i++ {
				px := -0.80 + float64(i)*0.40 + b.rng.rangeF(-0.02, 0.02)
				pz := rearZ + 0.18
				mflsAddTerracottaPot(b, px, sy, pz, 0.085, 0.062, 0.13)
				if (si+i)%2 == 0 {
					mflsAddHydrangeaPlant(b, px, sy+0.12, pz, 0.11, 0.15, b.blossomLavender)
				} else {
					mflsAddRoseBouquet(b, px, sy+0.12, pz, 0.10, 0.15, b.blossomBlush)
				}
			}
		}
	}
}

// --- Prop & Floral Builders ---

func mflsAddZincBucket(b *mflsBuilder, cx, yBase, cz, topR, botR, height float64) {
	b.buckets++
	origin := math3d.Vec3{X: float32(cx), Y: float32(yBase), Z: float32(cz)}
	axis := math3d.Vec3{X: 0, Y: 1, Z: 0}
	profile := [][2]float64{
		{0, 0},
		{0, botR},
		{0.015, botR * 1.03},
		{height * 0.55, (botR + topR) * 0.50},
		{height * 0.58, (botR+topR)*0.50 + 0.005},
		{height * 0.61, (botR + topR) * 0.50},
		{height - 0.015, topR},
		{height, topR + 0.010},
		{height, topR - 0.006},
		{height - 0.035, topR - 0.010},
	}
	mflsAddLatheAlongAxis(b.zincBucket, origin, axis, profile, mflsCylSegs)
	// Recessed soil/water interior disk.
	mflsAddCylinder(b.pottingSoil, cx, yBase+height-0.045, cz, cx, yBase+height-0.025, cz, topR-0.012, topR-0.012, mflsCylSegs, false, true)
	// Twin side wire/iron handles.
	for _, sx := range []float64{-1, 1} {
		mflsAddArcTube(b.wroughtIron, cx+sx*(topR+0.006), yBase+height-0.04, cz,
			math3d.Vec3{Z: 1}, math3d.Vec3{Y: -1}, 0.028, 0.0045, 0, math.Pi, 8, 5)
	}
}

func mflsAddTerracottaPot(b *mflsBuilder, cx, yBase, cz, topR, botR, height float64) {
	b.pots++
	origin := math3d.Vec3{X: float32(cx), Y: float32(yBase), Z: float32(cz)}
	axis := math3d.Vec3{X: 0, Y: 1, Z: 0}
	collarY := height * 0.78
	profile := [][2]float64{
		{0, 0},
		{0, botR},
		{collarY, topR * 0.94},
		{collarY + 0.006, topR * 1.06},
		{height, topR * 1.08},
		{height, topR * 0.90},
		{height - 0.025, topR * 0.88},
	}
	mflsAddLatheAlongAxis(b.terracottaPot, origin, axis, profile, mflsCylSegs)
	mflsAddCylinder(b.pottingSoil, cx, yBase+height-0.03, cz, cx, yBase+height-0.014, cz, topR*0.88, topR*0.88, mflsCylSegs, false, true)
}

func mflsAddRoseBouquet(b *mflsBuilder, cx, yBase, cz, spread, height float64, petalMat *mflsSubmesh) {
	b.bouquets++
	// Base foliage mound.
	mflsAddEllipsoid(b.foliageGreen, cx, yBase+height*0.32, cz, spread*0.92, height*0.36, spread*0.92, 10, 6)
	// Individual rose stems and layered blossom heads.
	count := 7
	for i := 0; i < count; i++ {
		var r, ang, bh float64
		if i == 0 {
			r = 0.0
			ang = 0.0
			bh = height * 0.98
		} else {
			ang = float64(i-1)*2*math.Pi/float64(count-1) + b.rng.rangeF(-0.22, 0.22)
			r = spread * b.rng.rangeF(0.45, 0.78)
			bh = height * b.rng.rangeF(0.68, 0.90)
		}
		tx := cx + math.Cos(ang)*r
		tz := cz + math.Sin(ang)*r
		ty := yBase + bh
		mflsAddCylinder(b.foliageGreen, cx, yBase, cz, tx, ty-0.02, tz, 0.006, 0.005, 5, false, false)
		// Rose rosette: outer petal cup + inner bud.
		mflsAddEllipsoid(petalMat, tx, ty, tz, 0.036, 0.028, 0.036, 8, 6)
		mflsAddEllipsoid(petalMat, tx, ty+0.016, tz, 0.022, 0.022, 0.022, 6, 5)
	}
}

func mflsAddSunflowerBouquet(b *mflsBuilder, cx, yBase, cz, spread, height float64) {
	b.bouquets++
	mflsAddEllipsoid(b.foliageGreen, cx, yBase+height*0.26, cz, spread*0.88, height*0.30, spread*0.88, 10, 6)
	count := 5
	for i := 0; i < count; i++ {
		var r, ang, bh float64
		if i == 0 {
			r = 0.0
			ang = 0.0
			bh = height
		} else {
			ang = float64(i-1)*2*math.Pi/float64(count-1) + b.rng.rangeF(-0.20, 0.20)
			r = spread * b.rng.rangeF(0.48, 0.80)
			bh = height * b.rng.rangeF(0.72, 0.92)
		}
		tx := cx + math.Cos(ang)*r
		tz := cz + math.Sin(ang)*r
		ty := yBase + bh
		mflsAddCylinder(b.foliageGreen, cx, yBase, cz, tx, ty-0.015, tz, 0.008, 0.006, 5, false, false)
		// Dark seeded disk center.
		mflsAddEllipsoid(b.pottingSoil, tx, ty+0.005, tz, 0.028, 0.014, 0.028, 8, 5)
		// Radiating golden petals around the disk.
		petals := 8
		for p := 0; p < petals; p++ {
			pa := float64(p) * 2 * math.Pi / float64(petals)
			px := tx + math.Cos(pa)*0.036
			pz := tz + math.Sin(pa)*0.036
			mflsAddRotBox(b.blossomGold, px, ty+0.002, pz, 0.026, 0.007, 0.015, 0, -pa, 0.12)
		}
	}
}

func mflsAddLavenderBouquet(b *mflsBuilder, cx, yBase, cz, spread, height float64) {
	b.bouquets++
	mflsAddEllipsoid(b.foliageGreen, cx, yBase+height*0.22, cz, spread*0.82, height*0.25, spread*0.82, 8, 5)
	stalks := 9
	for i := 0; i < stalks; i++ {
		ang := float64(i)*2*math.Pi/float64(stalks) + b.rng.rangeF(-0.18, 0.18)
		r := spread * b.rng.rangeF(0.18, 0.85)
		sh := height * b.rng.rangeF(0.74, 1.02)
		tx := cx + math.Cos(ang)*r
		tz := cz + math.Sin(ang)*r
		midX := cx + math.Cos(ang)*r*0.58
		midZ := cz + math.Sin(ang)*r*0.58
		midY := yBase + sh*0.56
		mflsAddCylinder(b.foliageGreen, cx, yBase, cz, midX, midY, midZ, 0.005, 0.004, 5, false, false)
		// Tapered purple lavender flower spike.
		mflsAddCylinder(b.blossomLavender, midX, midY, midZ, tx, yBase+sh, tz, 0.016, 0.005, 6, true, true)
	}
}

func mflsAddHydrangeaPlant(b *mflsBuilder, cx, yBase, cz, spread, height float64, petalMat *mflsSubmesh) {
	b.bouquets++
	// Lush broad-leaf foliage cushion.
	mflsAddEllipsoid(b.foliageGreen, cx, yBase+height*0.30, cz, spread*1.02, height*0.34, spread*1.02, 10, 6)
	// 4 packed globular hydrangea heads.
	offsets := [][3]float64{
		{0, height * 0.72, 0},
		{-spread * 0.45, height * 0.56, spread * 0.28},
		{spread * 0.45, height * 0.58, spread * 0.24},
		{0, height * 0.58, -spread * 0.44},
	}
	for _, o := range offsets {
		hx := cx + o[0] + b.rng.rangeF(-0.01, 0.01)
		hy := yBase + o[1] + b.rng.rangeF(-0.01, 0.01)
		hz := cz + o[2] + b.rng.rangeF(-0.01, 0.01)
		mflsAddEllipsoid(petalMat, hx, hy, hz, spread*0.44, spread*0.38, spread*0.44, 8, 6)
	}
}

func mflsAddHangingBasket(b *mflsBuilder, cx, yHook, cz, chainLen, radius float64, bloomMat *mflsSubmesh) {
	b.pots++
	rimY := yHook - chainLen
	// 3 suspension chains from hook to basket rim.
	for i := 0; i < 3; i++ {
		a := float64(i) * 2 * math.Pi / 3.0
		rx := cx + math.Cos(a)*radius
		rz := cz + math.Sin(a)*radius
		mflsAddCylinder(b.wroughtIron, cx, yHook, cz, rx, rimY, rz, 0.0045, 0.0045, 5, true, true)
	}
	// Basket rim and tapered hemispherical wire/coco-liner bowl.
	mflsAddTorus(b.wroughtIron, cx, rimY, cz, math3d.Vec3{Y: 1}, radius, 0.009, 14, 6)
	origin := math3d.Vec3{X: float32(cx), Y: float32(rimY - radius*0.78), Z: float32(cz)}
	profile := [][2]float64{
		{0, 0},
		{0.01, radius * 0.42},
		{radius * 0.42, radius * 0.86},
		{radius * 0.78, radius},
		{radius * 0.78, radius * 0.86},
	}
	mflsAddLatheAlongAxis(b.woodDark, origin, math3d.Vec3{Y: 1}, profile, mflsCylSegs)
	// Overflowing foliage + flowers.
	mflsAddEllipsoid(b.foliageGreen, cx, rimY+0.03, cz, radius*1.12, 0.065, radius*1.12, 10, 6)
	mflsAddRoseBouquet(b, cx, rimY+0.02, cz, radius*0.95, 0.14, bloomMat)
}

func mflsAddDriedHerbBundle(b *mflsBuilder, cx, yHook, cz, length float64) {
	b.bouquets++
	// Twine cord from hanging rod.
	mflsAddCylinder(b.woodDark, cx, yHook, cz, cx, yHook-0.06, cz, 0.004, 0.004, 5, true, true)
	// Tied twine collar and inverted tapered herb/lavender bunch.
	topY := yHook - 0.06
	mflsAddCylinder(b.woodPrimary, cx, topY, cz, cx, topY-0.035, cz, 0.022, 0.024, 8, true, true)
	mflsAddCylinder(b.foliageGreen, cx, topY-0.03, cz, cx, topY-length*0.62, cz, 0.020, 0.048, 8, true, true)
	mflsAddCylinder(b.blossomLavender, cx, topY-length*0.58, cz, cx, topY-length, cz, 0.046, 0.032, 8, true, true)
}

func mflsAddSpokedWheel(b *mflsBuilder, cx, cy, cz, radius, width float64, spokes int) {
	axis := math3d.Vec3{X: 0, Y: 0, Z: 1}
	// Outer forged iron tire band.
	mflsAddTorus(b.wroughtIron, cx, cy, cz, axis, radius-0.012, 0.014, 24, 6)
	// Inner wooden felloe rim.
	mflsAddTorus(b.woodDark, cx, cy, cz, axis, radius-0.036, 0.022, 24, 8)
	// Wooden hub and iron axle cap.
	mflsAddCylinder(b.woodDark, cx, cy, cz-width*0.65, cx, cy, cz+width*0.65, 0.056, 0.056, 12, true, true)
	mflsAddCylinder(b.wroughtIron, cx, cy, cz-width*0.78, cx, cy, cz+width*0.78, 0.034, 0.034, 10, true, true)
	// Radial wooden spokes.
	for i := 0; i < spokes; i++ {
		a := float64(i) * 2 * math.Pi / float64(spokes)
		x1 := cx + math.Cos(a)*(radius-0.04)
		y1 := cy + math.Sin(a)*(radius-0.04)
		mflsAddCylinder(b.woodPrimary, cx, cy, cz, x1, y1, cz, 0.013, 0.010, 6, false, false)
	}
}

func mflsAddChalkboardSign(b *mflsBuilder, cx, yBase, cz, yaw, width, height float64) {
	cy := math.Cos(yaw)
	sy := math.Sin(yaw)
	// Helper to transform local (lx, ly, lz) into world coordinates.
	placeBox := func(sm *mflsSubmesh, lx, ly, lz, sx, syDim, sz, tiltX float64) {
		wx := cx + lx*cy + lz*sy
		wz := cz - lx*sy + lz*cy
		mflsAddRotBox(sm, wx, yBase+ly, wz, sx, syDim, sz, tiltX, yaw, 0)
	}
	// Front slanted chalkboard panel + wooden frame.
	placeBox(b.woodDark, 0, height*0.52, 0.09, width, height*0.86, 0.028, -0.22)
	placeBox(b.chalkboard, 0, height*0.54, 0.105, width-0.07, height*0.72, 0.008, -0.22)
	// Rear A-frame support panel.
	placeBox(b.woodDark, 0, height*0.52, -0.09, width, height*0.86, 0.026, 0.22)
	// Bottom chalk ledge and hinge chain bar.
	placeBox(b.woodPrimary, 0, height*0.24, 0, width-0.08, 0.022, 0.22, 0)
}

func mflsAddGabledStripedAwning(b *mflsBuilder, cx, eaveY, ridgeY, cz, width, depth float64, stripes int) {
	stripeW := width / float64(stripes)
	for i := 0; i < stripes; i++ {
		x0 := cx - width/2 + float64(i)*stripeW
		x1 := x0 + stripeW
		sm := b.awningPrimary
		if i%2 == 1 {
			sm = b.awningCream
		}
		// Front slope (+Z).
		mflsAddSlopedPanel(sm, x0, x1, ridgeY, cz, eaveY, cz+depth/2)
		// Rear slope (-Z).
		mflsAddSlopedPanel(sm, x0, x1, eaveY, cz-depth/2, ridgeY, cz)
	}
}

func mflsAddSlopedPanel(s *mflsSubmesh, x0, x1, yA, zA, yB, zB float64) {
	p00 := math3d.Vec3{X: float32(x0), Y: float32(yA), Z: float32(zA)}
	p10 := math3d.Vec3{X: float32(x1), Y: float32(yA), Z: float32(zA)}
	p11 := math3d.Vec3{X: float32(x1), Y: float32(yB), Z: float32(zB)}
	p01 := math3d.Vec3{X: float32(x0), Y: float32(yB), Z: float32(zB)}
	e1 := mflsSub3(p10, p00)
	e2 := mflsSub3(p01, p00)
	n := mflsNormalize3(mflsCross3(e2, e1))
	if n.Y < 0 {
		n = mflsScale3(n, -1)
	}
	i00 := s.addVertex(p00, n, math3d.Vec2{X: 0, Y: 0})
	i10 := s.addVertex(p10, n, math3d.Vec2{X: 1, Y: 0})
	i11 := s.addVertex(p11, n, math3d.Vec2{X: 1, Y: 1})
	i01 := s.addVertex(p01, n, math3d.Vec2{X: 0, Y: 1})
	s.addQuad(i00, i01, i11, i10)
}

func mflsAddScallopValanceX(b *mflsBuilder, x0, x1, yTop, z, drop float64, scallops int, flipZ bool) {
	sw := (x1 - x0) / float64(scallops)
	nz := float32(1)
	if flipZ {
		nz = -1
	}
	n := math3d.Vec3{X: 0, Y: 0, Z: nz}
	const arcSegs = 6
	for i := 0; i < scallops; i++ {
		sm := b.awningPrimary
		if i%2 == 1 {
			sm = b.awningCream
		}
		sx0 := x0 + float64(i)*sw
		for k := 0; k < arcSegs; k++ {
			t0 := float64(k) / float64(arcSegs)
			t1 := float64(k+1) / float64(arcSegs)
			ax0 := sx0 + t0*sw
			ax1 := sx0 + t1*sw
			d0 := drop * (0.45 + 0.55*math.Sin(t0*math.Pi))
			d1 := drop * (0.45 + 0.55*math.Sin(t1*math.Pi))

			v00 := sm.addVertex(math3d.Vec3{X: float32(ax0), Y: float32(yTop), Z: float32(z)}, n, math3d.Vec2{X: float32(t0), Y: 0})
			v10 := sm.addVertex(math3d.Vec3{X: float32(ax1), Y: float32(yTop), Z: float32(z)}, n, math3d.Vec2{X: float32(t1), Y: 0})
			v11 := sm.addVertex(math3d.Vec3{X: float32(ax1), Y: float32(yTop - d1), Z: float32(z)}, n, math3d.Vec2{X: float32(t1), Y: 1})
			v01 := sm.addVertex(math3d.Vec3{X: float32(ax0), Y: float32(yTop - d0), Z: float32(z)}, n, math3d.Vec2{X: float32(t0), Y: 1})
			if flipZ {
				sm.addQuad(v00, v10, v11, v01)
			} else {
				sm.addQuad(v00, v01, v11, v10)
			}
		}
	}
}

func mflsAddScallopValanceZ(b *mflsBuilder, z0, z1, yTop, x, drop float64, scallops int, flipX bool) {
	sw := (z1 - z0) / float64(scallops)
	nx := float32(1)
	if flipX {
		nx = -1
	}
	n := math3d.Vec3{X: nx, Y: 0, Z: 0}
	const arcSegs = 6
	for i := 0; i < scallops; i++ {
		sm := b.awningPrimary
		if i%2 == 1 {
			sm = b.awningCream
		}
		sz0 := z0 + float64(i)*sw
		for k := 0; k < arcSegs; k++ {
			t0 := float64(k) / float64(arcSegs)
			t1 := float64(k+1) / float64(arcSegs)
			az0 := sz0 + t0*sw
			az1 := sz0 + t1*sw
			d0 := drop * (0.45 + 0.55*math.Sin(t0*math.Pi))
			d1 := drop * (0.45 + 0.55*math.Sin(t1*math.Pi))

			v00 := sm.addVertex(math3d.Vec3{X: float32(x), Y: float32(yTop), Z: float32(az0)}, n, math3d.Vec2{X: float32(t0), Y: 0})
			v10 := sm.addVertex(math3d.Vec3{X: float32(x), Y: float32(yTop), Z: float32(az1)}, n, math3d.Vec2{X: float32(t1), Y: 0})
			v11 := sm.addVertex(math3d.Vec3{X: float32(x), Y: float32(yTop - d1), Z: float32(az1)}, n, math3d.Vec2{X: float32(t1), Y: 1})
			v01 := sm.addVertex(math3d.Vec3{X: float32(x), Y: float32(yTop - d0), Z: float32(az0)}, n, math3d.Vec2{X: float32(t0), Y: 1})
			if flipX {
				sm.addQuad(v00, v01, v11, v10)
			} else {
				sm.addQuad(v00, v10, v11, v01)
			}
		}
	}
}

// --- Low-level Geometry Primitives ---

func mflsAddBox(s *mflsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mflsAddRotBox(s, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mflsAddRotBox(s *mflsSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	rot := func(x, y, z float64) math3d.Vec3 {
		x1 := x*crz - y*srz
		y1 := x*srz + y*crz
		z1 := z
		x2 := x1*cry + z1*sry
		y2 := y1
		z2 := -x1*sry + z1*cry
		x3 := x2
		y3 := y2*crx - z2*srx
		z3 := y2*srx + z2*crx
		return math3d.Vec3{X: float32(x3), Y: float32(y3), Z: float32(z3)}
	}
	xf := func(x, y, z float64) math3d.Vec3 {
		v := rot(x, y, z)
		return math3d.Vec3{X: v.X + float32(cx), Y: v.Y + float32(cy), Z: v.Z + float32(cz)}
	}

	faces := []struct {
		n   [3]float64
		pts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		n := mflsNormalize3(rot(f.n[0], f.n[1], f.n[2]))
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVertex(xf(f.pts[i][0], f.pts[i][1], f.pts[i][2]), n, uvs[i])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mflsAddCylinder(s *mflsSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || segs < 3 {
		return
	}
	axis := math3d.Vec3{X: float32(dx / length), Y: float32(dy / length), Z: float32(dz / length)}
	profile := make([][2]float64, 0, 4)
	if cap0 && r0 > 0 {
		profile = append(profile, [2]float64{0, 0})
	}
	profile = append(profile, [2]float64{0, r0}, [2]float64{length, r1})
	if cap1 && r1 > 0 {
		profile = append(profile, [2]float64{length, 0})
	}
	mflsAddLatheAlongAxis(s, math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)}, axis, profile, segs)
}

func mflsAddLatheAlongAxis(s *mflsSubmesh, origin, axis math3d.Vec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	axis = mflsNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mflsNormalize3(mflsCross3(ref, axis))
	vAxis := mflsNormalize3(mflsCross3(axis, uAxis))

	for p := 0; p < len(profile)-1; p++ {
		z0, r0 := profile[p][0], profile[p][1]
		z1, r1 := profile[p+1][0], profile[p+1][1]
		dz := z1 - z0
		dr := r1 - r0
		segLen := math.Hypot(dz, dr)
		if segLen < 1e-8 {
			continue
		}
		nr := dz / segLen
		na := -dr / segLen

		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			rad0 := mflsAdd3(mflsScale3(uAxis, float32(c0)), mflsScale3(vAxis, float32(s0)))
			rad1 := mflsAdd3(mflsScale3(uAxis, float32(c1)), mflsScale3(vAxis, float32(s1)))

			p00 := mflsAdd3(origin, mflsAdd3(mflsScale3(axis, float32(z0)), mflsScale3(rad0, float32(r0))))
			p10 := mflsAdd3(origin, mflsAdd3(mflsScale3(axis, float32(z0)), mflsScale3(rad1, float32(r0))))
			p11 := mflsAdd3(origin, mflsAdd3(mflsScale3(axis, float32(z1)), mflsScale3(rad1, float32(r1))))
			p01 := mflsAdd3(origin, mflsAdd3(mflsScale3(axis, float32(z1)), mflsScale3(rad0, float32(r1))))

			n0 := mflsNormalize3(mflsAdd3(mflsScale3(rad0, float32(nr)), mflsScale3(axis, float32(na))))
			n1 := mflsNormalize3(mflsAdd3(mflsScale3(rad1, float32(nr)), mflsScale3(axis, float32(na))))

			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)
			v0 := float32(p) / float32(len(profile)-1)
			v1 := float32(p+1) / float32(len(profile)-1)

			i00 := s.addVertex(p00, n0, math3d.Vec2{X: u0, Y: v0})
			i10 := s.addVertex(p10, n1, math3d.Vec2{X: u1, Y: v0})
			i11 := s.addVertex(p11, n1, math3d.Vec2{X: u1, Y: v1})
			i01 := s.addVertex(p01, n0, math3d.Vec2{X: u0, Y: v1})
			s.addQuad(i00, i10, i11, i01)
		}
	}
}

func mflsAddTorus(s *mflsSubmesh, cx, cy, cz float64, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mflsNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mflsNormalize3(mflsCross3(ref, axis))
	vAxis := mflsNormalize3(mflsCross3(axis, uAxis))
	mflsAddArcTube(s, cx, cy, cz, uAxis, vAxis, majorR, minorR, 0, 2*math.Pi, majorSegs, minorSegs)
}

func mflsAddArcTube(s *mflsSubmesh, cx, cy, cz float64, uAxis, vAxis math3d.Vec3, radius, tubeR, startAng, endAng float64, segs, tubeSegs int) {
	if segs < 2 || tubeSegs < 3 {
		return
	}
	uAxis = mflsNormalize3(uAxis)
	vAxis = mflsNormalize3(vAxis)
	wAxis := mflsNormalize3(mflsCross3(uAxis, vAxis))
	center := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + t0*(endAng-startAng)
		a1 := startAng + t1*(endAng-startAng)

		rad0 := mflsAdd3(mflsScale3(uAxis, float32(math.Cos(a0))), mflsScale3(vAxis, float32(math.Sin(a0))))
		rad1 := mflsAdd3(mflsScale3(uAxis, float32(math.Cos(a1))), mflsScale3(vAxis, float32(math.Sin(a1))))
		c0 := mflsAdd3(center, mflsScale3(rad0, float32(radius)))
		c1 := mflsAdd3(center, mflsScale3(rad1, float32(radius)))

		for j := 0; j < tubeSegs; j++ {
			b0 := float64(j) * 2 * math.Pi / float64(tubeSegs)
			b1 := float64(j+1) * 2 * math.Pi / float64(tubeSegs)
			cb0, sb0 := float32(math.Cos(b0)), float32(math.Sin(b0))
			cb1, sb1 := float32(math.Cos(b1)), float32(math.Sin(b1))

			n00 := mflsNormalize3(mflsAdd3(mflsScale3(rad0, cb0), mflsScale3(wAxis, sb0)))
			n01 := mflsNormalize3(mflsAdd3(mflsScale3(rad0, cb1), mflsScale3(wAxis, sb1)))
			n10 := mflsNormalize3(mflsAdd3(mflsScale3(rad1, cb0), mflsScale3(wAxis, sb0)))
			n11 := mflsNormalize3(mflsAdd3(mflsScale3(rad1, cb1), mflsScale3(wAxis, sb1)))

			p00 := mflsAdd3(c0, mflsScale3(n00, float32(tubeR)))
			p01 := mflsAdd3(c0, mflsScale3(n01, float32(tubeR)))
			p10 := mflsAdd3(c1, mflsScale3(n10, float32(tubeR)))
			p11 := mflsAdd3(c1, mflsScale3(n11, float32(tubeR)))

			v0 := float32(j) / float32(tubeSegs)
			v1 := float32(j+1) / float32(tubeSegs)
			i00 := s.addVertex(p00, n00, math3d.Vec2{X: float32(t0), Y: v0})
			i10 := s.addVertex(p10, n10, math3d.Vec2{X: float32(t1), Y: v0})
			i11 := s.addVertex(p11, n11, math3d.Vec2{X: float32(t1), Y: v1})
			i01 := s.addVertex(p01, n01, math3d.Vec2{X: float32(t0), Y: v1})
			s.addQuad(i00, i10, i11, i01)
		}
	}
}

func mflsAddEllipsoid(s *mflsSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 3 || vSegs < 2 {
		return
	}
	for v := 0; v < vSegs; v++ {
		phi0 := -math.Pi/2 + math.Pi*float64(v)/float64(vSegs)
		phi1 := -math.Pi/2 + math.Pi*float64(v+1)/float64(vSegs)
		cPhi0, sPhi0 := math.Cos(phi0), math.Sin(phi0)
		cPhi1, sPhi1 := math.Cos(phi1), math.Sin(phi1)

		for u := 0; u < uSegs; u++ {
			th0 := 2 * math.Pi * float64(u) / float64(uSegs)
			th1 := 2 * math.Pi * float64(u+1) / float64(uSegs)
			cTh0, sTh0 := math.Cos(th0), math.Sin(th0)
			cTh1, sTh1 := math.Cos(th1), math.Sin(th1)

			pt := func(cP, sP, cT, sT float64) (math3d.Vec3, math3d.Vec3) {
				nx := cP * cT
				ny := sP
				nz := cP * sT
				pos := math3d.Vec3{
					X: float32(cx + rx*nx),
					Y: float32(cy + ry*ny),
					Z: float32(cz + rz*nz),
				}
				nrm := mflsNormalize3(math3d.Vec3{
					X: float32(nx / math.Max(rx, 1e-6)),
					Y: float32(ny / math.Max(ry, 1e-6)),
					Z: float32(nz / math.Max(rz, 1e-6)),
				})
				return pos, nrm
			}

			p00, n00 := pt(cPhi0, sPhi0, cTh0, sTh0)
			p10, n10 := pt(cPhi0, sPhi0, cTh1, sTh1)
			p11, n11 := pt(cPhi1, sPhi1, cTh1, sTh1)
			p01, n01 := pt(cPhi1, sPhi1, cTh0, sTh0)

			u0 := float32(u) / float32(uSegs)
			u1 := float32(u+1) / float32(uSegs)
			vf0 := float32(v) / float32(vSegs)
			vf1 := float32(v+1) / float32(vSegs)

			i00 := s.addVertex(p00, n00, math3d.Vec2{X: u0, Y: vf0})
			i10 := s.addVertex(p10, n10, math3d.Vec2{X: u1, Y: vf0})
			i11 := s.addVertex(p11, n11, math3d.Vec2{X: u1, Y: vf1})
			i01 := s.addVertex(p01, n01, math3d.Vec2{X: u0, Y: vf1})

			if v > 0 {
				s.addTri(i00, i10, i11)
			}
			if v < vSegs-1 {
				s.addTri(i00, i11, i01)
			}
		}
	}
}

func mflsAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mflsSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mflsScale3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mflsCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mflsNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l < 1e-7 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
}

func mflsRound4(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

func mflsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mflsRound4(v[0]), mflsRound4(v[1]), mflsRound4(v[2])}
}
