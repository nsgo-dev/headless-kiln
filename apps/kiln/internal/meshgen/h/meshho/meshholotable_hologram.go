package meshho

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
	mhlgtStyleStarmap  = "starmap"
	mhlgtStyleTerrain  = "terrain"
	mhlgtStyleCitygrid = "citygrid"

	mhlgtMatTitanium = "titanium"
	mhlgtMatObsidian = "obsidian"
	mhlgtMatMilitary = "military"
	mhlgtMatCyber    = "cyber"
	mhlgtMatBrass    = "brass"

	mhlgtDefaultStyle = mhlgtStyleStarmap
	mhlgtDefaultSeed  = int64(1)

	mhlgtMinWidth  = 1.2
	mhlgtMaxWidth  = 6.0
	mhlgtMinDepth  = 1.2
	mhlgtMaxDepth  = 6.0
	mhlgtMinHeight = 0.7
	mhlgtMaxHeight = 2.5
)

type mhlgtOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Material string
	Lit      bool
	Seed     int64
}

type mhlgtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhlgtResult struct {
	clikit.Result
	mhlgtReport
}

// mhlgtOnly are the flags that only the -style values of gen mesh holotable read that build the starmap, terrain and citygrid war-room hologram tables kiln gen mesh hologramtable made, before it was merged into holotable, under that builder's own style names, which mhlgtValidStyle accepts.
var mhlgtOnly = []string{"width", "depth", "height"}

// mhlgtFlags are those presets' own flags.
type mhlgtFlags struct {
	width  float64
	depth  float64
	height float64
}

func (f *mhlgtFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", 0, "with -style starmap, terrain or citygrid, overall table `width` in meters (0 = style default; otherwise in [1.2, 6.0])")
	fs.Float64Var(&f.depth, "depth", 0, "with -style starmap, terrain or citygrid, overall table `depth` in meters (0 = style default; otherwise in [1.2, 6.0])")
	fs.Float64Var(&f.height, "height", 0, "with -style starmap, terrain or citygrid, overall table `height` in meters (0 = style default; otherwise in [0.7, 2.5])")
}

// mhlgtArgs are the holotable flags those presets read besides their own.
type mhlgtArgs struct {
	preset string
	finish string
	lit    bool
	seed   int64
	out    string
	asJSON bool
	flags  mhlgtFlags
}

// mhlgtRun builds -style starmap, terrain or citygrid; -finish defaults to the style's own chassis material for them, and -lit and -seed to true and 1 as for the holotable's own presets.
func mhlgtRun(a *clikit.IO, set map[string]bool, v mhlgtArgs) error {
	for _, name := range []string{"scale", "holo-color", "rings"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	material := ""
	if set["finish"] {
		material = strings.ToLower(strings.TrimSpace(v.finish))
	}
	if material != "" && !mhlgtValidMaterial(material) {
		return clikit.Usagef("-finish must be titanium, obsidian, military, cyber, or brass with -style %s, got %q", v.preset, material)
	}

	width, depth, height := v.flags.width, v.flags.depth, v.flags.height
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0, got %v", width)
	}
	if width > 0 && (width < mhlgtMinWidth || width > mhlgtMaxWidth) {
		return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mhlgtMinWidth, mhlgtMaxWidth, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
	}
	if depth > 0 && (depth < mhlgtMinDepth || depth > mhlgtMaxDepth) {
		return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mhlgtMinDepth, mhlgtMaxDepth, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	if height > 0 && (height < mhlgtMinHeight || height > mhlgtMaxHeight) {
		return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mhlgtMinHeight, mhlgtMaxHeight, height)
	}

	opts := mhlgtOptions{
		Style:    v.preset,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Material: material,
		Lit:      v.lit,
		Seed:     v.seed,
	}

	rep, err := mhlgtWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mhlgtResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshholotable"},
		mhlgtReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mhlgtValidStyle(s string) bool {
	switch s {
	case mhlgtStyleStarmap, mhlgtStyleTerrain, mhlgtStyleCitygrid:
		return true
	default:
		return false
	}
}

func mhlgtValidMaterial(s string) bool {
	switch s {
	case mhlgtMatTitanium, mhlgtMatObsidian, mhlgtMatMilitary, mhlgtMatCyber, mhlgtMatBrass:
		return true
	default:
		return false
	}
}

func mhlgtDefaultMaterial(style string) string {
	switch style {
	case mhlgtStyleTerrain:
		return mhlgtMatMilitary
	case mhlgtStyleCitygrid:
		return mhlgtMatCyber
	default:
		return mhlgtMatTitanium
	}
}

func mhlgtDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mhlgtStyleTerrain:
		return 2.80, 1.90, 1.55
	case mhlgtStyleCitygrid:
		return 2.60, 1.70, 1.65
	default: // starmap
		return 2.40, 2.40, 1.75
	}
}

type mhlgtPalette struct {
	hull          scenemodel.Material
	frame         scenemodel.Material
	trim          scenemodel.Material
	glass         scenemodel.Material
	console       scenemodel.Material
	accent        scenemodel.Material
	holoPrimary   scenemodel.Material
	holoSecondary scenemodel.Material
}

func mhlgtBuildPalette(style, matPreset string, lit bool) mhlgtPalette {
	hullCol := math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.52, W: 1}
	hullRough := float32(0.36)
	hullMetal := float32(0.76)

	frameCol := math3d.Vec4{X: 0.13, Y: 0.15, Z: 0.18, W: 1}
	frameRough := float32(0.56)
	frameMetal := float32(0.45)

	trimCol := math3d.Vec4{X: 0.70, Y: 0.74, Z: 0.79, W: 1}
	trimRough := float32(0.24)
	trimMetal := float32(0.88)

	switch matPreset {
	case mhlgtMatObsidian:
		hullCol = math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.12, W: 1}
		hullRough = 0.28
		hullMetal = 0.72
		frameCol = math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1}
		trimCol = math3d.Vec4{X: 0.48, Y: 0.52, Z: 0.58, W: 1}
		trimRough = 0.22
	case mhlgtMatMilitary:
		hullCol = math3d.Vec4{X: 0.23, Y: 0.27, Z: 0.21, W: 1}
		hullRough = 0.54
		hullMetal = 0.34
		frameCol = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.12, W: 1}
		frameRough = 0.68
		trimCol = math3d.Vec4{X: 0.46, Y: 0.47, Z: 0.44, W: 1}
		trimRough = 0.40
		trimMetal = 0.72
	case mhlgtMatCyber:
		hullCol = math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.20, W: 1}
		hullRough = 0.30
		hullMetal = 0.68
		frameCol = math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.11, W: 1}
		trimCol = math3d.Vec4{X: 0.56, Y: 0.54, Z: 0.66, W: 1}
		trimRough = 0.22
		trimMetal = 0.86
	case mhlgtMatBrass:
		hullCol = math3d.Vec4{X: 0.40, Y: 0.33, Z: 0.22, W: 1}
		hullRough = 0.34
		hullMetal = 0.80
		frameCol = math3d.Vec4{X: 0.15, Y: 0.12, Z: 0.10, W: 1}
		trimCol = math3d.Vec4{X: 0.82, Y: 0.67, Z: 0.32, W: 1}
		trimRough = 0.24
		trimMetal = 0.90
	}

	// Style-idiomatic holographic and emitter colors.
	holoPriCol := math3d.Vec4{X: 0.14, Y: 0.82, Z: 0.98, W: 0.46}
	holoPriEm := math3d.Vec3{X: 0.35, Y: 1.95, Z: 2.45}
	holoSecCol := math3d.Vec4{X: 0.98, Y: 0.74, Z: 0.24, W: 0.62}
	holoSecEm := math3d.Vec3{X: 2.20, Y: 1.50, Z: 0.38}
	accentEm := math3d.Vec3{X: 0.32, Y: 1.75, Z: 2.25}
	accentLitCol := math3d.Vec4{X: 0.24, Y: 0.88, Z: 1.00, W: 1}
	consoleEm := math3d.Vec3{X: 0.12, Y: 0.62, Z: 0.82}

	switch style {
	case mhlgtStyleTerrain:
		holoPriCol = math3d.Vec4{X: 0.16, Y: 0.90, Z: 0.56, W: 0.44}
		holoPriEm = math3d.Vec3{X: 0.28, Y: 2.05, Z: 1.15}
		holoSecCol = math3d.Vec4{X: 0.98, Y: 0.68, Z: 0.16, W: 0.66}
		holoSecEm = math3d.Vec3{X: 2.35, Y: 1.35, Z: 0.24}
		accentEm = math3d.Vec3{X: 0.24, Y: 1.75, Z: 0.95}
		accentLitCol = math3d.Vec4{X: 0.22, Y: 0.92, Z: 0.58, W: 1}
		consoleEm = math3d.Vec3{X: 0.10, Y: 0.66, Z: 0.38}
	case mhlgtStyleCitygrid:
		holoPriCol = math3d.Vec4{X: 0.16, Y: 0.86, Z: 0.98, W: 0.46}
		holoPriEm = math3d.Vec3{X: 0.32, Y: 1.95, Z: 2.45}
		holoSecCol = math3d.Vec4{X: 0.98, Y: 0.20, Z: 0.68, W: 0.66}
		holoSecEm = math3d.Vec3{X: 2.45, Y: 0.38, Z: 1.65}
		accentEm = math3d.Vec3{X: 2.15, Y: 0.32, Z: 1.48}
		accentLitCol = math3d.Vec4{X: 0.98, Y: 0.24, Z: 0.70, W: 1}
		consoleEm = math3d.Vec3{X: 0.20, Y: 0.55, Z: 0.85}
	}

	consoleMat := scenemodel.Material{
		Name:      "holotable_console",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.12, W: 1},
		Roughness: 0.18,
		Metallic:  0.14,
	}
	accentMat := scenemodel.Material{
		Name:      "holotable_accent",
		BaseColor: math3d.Vec4{X: 0.18, Y: 0.22, Z: 0.26, W: 1},
		Roughness: 0.26,
		Metallic:  0.24,
	}
	holoPrimaryMat := scenemodel.Material{
		Name:        "holotable_holo_primary",
		BaseColor:   holoPriCol,
		Roughness:   0.14,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	holoSecondaryMat := scenemodel.Material{
		Name:        "holotable_holo_secondary",
		BaseColor:   holoSecCol,
		Roughness:   0.12,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	if lit {
		consoleMat.BaseColor = math3d.Vec4{X: 0.10, Y: 0.24, Z: 0.32, W: 1}
		consoleMat.Emissive = consoleEm
		consoleMat.Roughness = 0.12

		accentMat.BaseColor = accentLitCol
		accentMat.Emissive = accentEm
		accentMat.Roughness = 0.14

		holoPrimaryMat.Emissive = holoPriEm
		holoSecondaryMat.Emissive = holoSecEm
	}

	return mhlgtPalette{
		hull: scenemodel.Material{
			Name:      "holotable_hull",
			BaseColor: hullCol,
			Roughness: hullRough,
			Metallic:  hullMetal,
		},
		frame: scenemodel.Material{
			Name:      "holotable_frame",
			BaseColor: frameCol,
			Roughness: frameRough,
			Metallic:  frameMetal,
		},
		trim: scenemodel.Material{
			Name:      "holotable_trim",
			BaseColor: trimCol,
			Roughness: trimRough,
			Metallic:  trimMetal,
		},
		glass: scenemodel.Material{
			Name:        "holotable_lens_glass",
			BaseColor:   math3d.Vec4{X: 0.18, Y: 0.36, Z: 0.46, W: 0.48},
			Roughness:   0.06,
			Metallic:    0.10,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		console:       consoleMat,
		accent:        accentMat,
		holoPrimary:   holoPrimaryMat,
		holoSecondary: holoSecondaryMat,
	}
}

type mhlgtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhlgtBuilder struct {
	hull          *mhlgtSubmesh
	frame         *mhlgtSubmesh
	trim          *mhlgtSubmesh
	glass         *mhlgtSubmesh
	console       *mhlgtSubmesh
	accent        *mhlgtSubmesh
	holoPrimary   *mhlgtSubmesh
	holoSecondary *mhlgtSubmesh
	rng           *rand.Rand
}

func mhlgtNewBuilder(seed int64) *mhlgtBuilder {
	return &mhlgtBuilder{
		hull:          &mhlgtSubmesh{},
		frame:         &mhlgtSubmesh{},
		trim:          &mhlgtSubmesh{},
		glass:         &mhlgtSubmesh{},
		console:       &mhlgtSubmesh{},
		accent:        &mhlgtSubmesh{},
		holoPrimary:   &mhlgtSubmesh{},
		holoSecondary: &mhlgtSubmesh{},
		rng:           rand.New(rand.NewSource(seed*7919 + 31337)),
	}
}

func (b *mhlgtBuilder) allSubmeshes() []*mhlgtSubmesh {
	return []*mhlgtSubmesh{
		b.hull,
		b.frame,
		b.trim,
		b.glass,
		b.console,
		b.accent,
		b.holoPrimary,
		b.holoSecondary,
	}
}

func mhlgtBuild(opts mhlgtOptions) (*scenemodel.Built, mhlgtReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhlgtDefaultStyle
	}
	if !mhlgtValidStyle(style) {
		return nil, mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: unsupported style %q", opts.Style)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mhlgtDefaultMaterial(style)
	}
	if !mhlgtValidMaterial(matPreset) {
		return nil, mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: unsupported material %q", opts.Material)
	}

	defW, defD, defH := mhlgtDefaultDims(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mhlgtMinWidth || width > mhlgtMaxWidth {
		return nil, mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: width must be in [%.1f, %.1f], got %v", mhlgtMinWidth, mhlgtMaxWidth, opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mhlgtMinDepth || depth > mhlgtMaxDepth {
		return nil, mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: depth must be in [%.1f, %.1f], got %v", mhlgtMinDepth, mhlgtMaxDepth, opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mhlgtMinHeight || height > mhlgtMaxHeight {
		return nil, mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: height must be in [%.1f, %.1f], got %v", mhlgtMinHeight, mhlgtMaxHeight, opts.Height)
	}

	b := mhlgtNewBuilder(opts.Seed)

	switch style {
	case mhlgtStyleStarmap:
		mhlgtBuildStarmap(b, opts.Lit)
	case mhlgtStyleTerrain:
		mhlgtBuildTerrain(b, opts.Lit)
	case mhlgtStyleCitygrid:
		mhlgtBuildCitygrid(b, opts.Lit)
	}

	b.fitAndGround(width, depth, height, opts.Width > 0, opts.Depth > 0, opts.Height > 0)

	pal := mhlgtBuildPalette(style, matPreset, opts.Lit)
	entries := []struct {
		sub *mhlgtSubmesh
		mat scenemodel.Material
	}{
		{b.hull, pal.hull},
		{b.frame, pal.frame},
		{b.trim, pal.trim},
		{b.glass, pal.glass},
		{b.console, pal.console},
		{b.accent, pal.accent},
		{b.holoPrimary, pal.holoPrimary},
		{b.holoSecondary, pal.holoSecondary},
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
	node := scene3d.NewNode("hologramtable")
	if err := root.AddChild(node); err != nil {
		return nil, mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hologramtable": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hologramtable",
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

	rep := mhlgtReport{
		Style:     style,
		Material:  matPreset,
		Width:     mhlgtRound3(bMax[0] - bMin[0]),
		Depth:     mhlgtRound3(bMax[2] - bMin[2]),
		Height:    mhlgtRound3(bMax[1] - bMin[1]),
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhlgtCleanVec3(bMin),
		BoundsMax: mhlgtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhlgtWriteGLB(outPath string, opts mhlgtOptions) (mhlgtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhlgtReport{}, errors.New("gen mesh hologramtable: output path is required")
	}
	built, rep, err := mhlgtBuild(opts)
	if err != nil {
		return mhlgtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: mkdir: %w", err)
	}
	if err := mhlgtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhlgtReport{}, fmt.Errorf("gen mesh hologramtable: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func (b *mhlgtBuilder) fitAndGround(targetW, targetD, targetH float64, fitW, fitD, fitH bool) {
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
	if math.IsInf(minX, 1) {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	sx, sy, sz := 1.0, 1.0, 1.0
	if fitW && curW > 1e-6 {
		sx = targetW / curW
	}
	if fitH && curH > 1e-6 {
		sy = targetH / curH
	}
	if fitD && curD > 1e-6 {
		sz = targetD / curD
	}

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, s := range b.allSubmeshes() {
		for i, p := range s.positions {
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
		}
		if sx != sy || sy != sz {
			for i, n := range s.normals {
				s.normals[i] = mhlgtNorm3(math3d.Vec3{
					X: float32(float64(n.X) * invX),
					Y: float32(float64(n.Y) * invY),
					Z: float32(float64(n.Z) * invZ),
				})
			}
		}
	}
}

// --- Style 1: Starship Circular Starmap Holotable ---

func mhlgtBuildStarmap(b *mhlgtBuilder, lit bool) {
	const (
		deckR  = 1.20
		wellR  = 0.72
		deckY0 = 0.76
		deckY1 = 0.94
		wellY0 = 0.80
	)

	// Sculpted cantilevered armored pedestal base.
	b.frame.addFrustum(0, 0.00, 0.06, 0.74, 0.70, 16, 0, true, true)
	b.hull.addFrustum(0, 0.06, 0.16, 0.68, 0.54, 16, 0, true, true)
	b.accent.addRingBand(0, 0.055, 0.085, 0.705, 0.66, 24, 0)
	b.trim.addRingBand(0, 0.15, 0.18, 0.56, 0.44, 16, 0)

	// Central armored pedestal core column with cooling ribs.
	b.frame.addFrustum(0, 0.16, 0.74, 0.38, 0.44, 16, 0, true, true)
	b.hull.addFrustum(0, 0.24, 0.66, 0.41, 0.46, 8, math.Pi/8, true, true)
	b.trim.addRingBand(0, 0.34, 0.37, 0.48, 0.41, 16, 0)
	b.trim.addRingBand(0, 0.54, 0.57, 0.50, 0.43, 16, 0)

	// 6 radial sculpted cantilevered buttress arms + hydraulic conduits.
	const numArms = 6
	for i := 0; i < numArms; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(numArms)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Lower armored knee block.
		pKnee := math3d.Vec3{X: float32(ca * 0.54), Y: 0.20, Z: float32(sa * 0.54)}
		pUpper := math3d.Vec3{X: float32(ca * 1.00), Y: 0.78, Z: float32(sa * 1.00)}
		b.hull.addOrientedBeam(pKnee, pUpper, 0.14, 0.11)

		// Inner structural rib truss.
		pRib0 := math3d.Vec3{X: float32(ca * 0.42), Y: 0.36, Z: float32(sa * 0.42)}
		pRib1 := math3d.Vec3{X: float32(ca * 0.88), Y: 0.76, Z: float32(sa * 0.88)}
		b.frame.addOrientedBeam(pRib0, pRib1, 0.08, 0.08)

		// Paired side hydraulic pipes.
		for _, side := range []float64{-1, 1} {
			tx, tz := -sa*0.095*side, ca*0.095*side
			c0 := math3d.Vec3{X: float32(ca*0.48 + tx), Y: 0.22, Z: float32(sa*0.48 + tz)}
			c1 := math3d.Vec3{X: float32(ca*0.86 + tx), Y: 0.74, Z: float32(sa*0.86 + tz)}
			b.trim.addTube(c0, c1, 0.018, 0.018, 8)
		}

		// Footpad anchor lug.
		b.trim.addRotatedBox(
			math3d.Vec3{X: float32(ca * 0.68), Y: 0.04, Z: float32(sa * 0.68)},
			math3d.Vec3{X: 0.12, Y: 0.04, Z: 0.09},
			ang, 0,
		)
	}

	// Main circular deck underside & outer armored hull ring.
	b.frame.addFrustum(0, deckY0-0.06, deckY0, deckR*0.80, deckR*0.96, 32, 0, true, false)
	b.hull.addRingBand(0, deckY0, deckY1-0.02, deckR, wellR+0.04, 32, 0)
	b.trim.addRingBand(0, deckY1-0.04, deckY1, deckR+0.02, deckR-0.03, 32, 0)
	b.accent.addRingBand(0, deckY0+0.02, deckY0+0.045, deckR+0.01, deckR-0.01, 32, 0)

	// Recessed projector lens well.
	b.frame.addFrustum(0, deckY0-0.02, wellY0, wellR+0.05, wellR+0.05, 32, 0, true, true)
	b.frame.addRingBand(0, wellY0, deckY1-0.02, wellR+0.05, wellR-0.02, 32, 0)
	b.trim.addRingBand(0, wellY0, wellY0+0.035, wellR-0.02, wellR-0.12, 24, 0)
	b.trim.addRingBand(0, wellY0+0.005, wellY0+0.04, 0.36, 0.28, 24, 0)
	b.accent.addRingBand(0, wellY0+0.02, wellY0+0.045, wellR-0.05, wellR-0.08, 32, 0)
	b.accent.addRingBand(0, wellY0+0.03, wellY0+0.055, 0.32, 0.29, 24, 0)

	// Radial emitter collimator fins inside the well.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.trim.addRotatedBox(
			math3d.Vec3{X: float32(ca * 0.49), Y: float32(wellY0 + 0.02), Z: float32(sa * 0.49)},
			math3d.Vec3{X: 0.14, Y: 0.018, Z: 0.022},
			ang, 0,
		)
	}

	// Central optical projector lens dome & recessed glass plate.
	b.glass.addFrustum(0, wellY0+0.042, wellY0+0.058, wellR-0.025, wellR-0.025, 32, 0, true, true)
	b.glass.addDome(0, wellY0+0.055, 0, 0.24, 0.075, 10, 24)

	// Perimeter angled touch-control rims (8 ergonomic operator stations).
	const numStations = 8
	for i := 0; i < numStations; i++ {
		ang := float64(i)*2.0*math.Pi/float64(numStations) + math.Pi/8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rMid := 0.96

		// Angled hull bezel housing.
		b.hull.addRotatedBox(
			math3d.Vec3{X: float32(ca * rMid), Y: float32(deckY1 + 0.012), Z: float32(sa * rMid)},
			math3d.Vec3{X: 0.19, Y: 0.028, Z: 0.28},
			ang, 0.22,
		)
		// Recessed touch-control display pad.
		b.console.addRotatedBox(
			math3d.Vec3{X: float32(ca * (rMid - 0.01)), Y: float32(deckY1 + 0.036), Z: float32(sa * (rMid - 0.01))},
			math3d.Vec3{X: 0.13, Y: 0.008, Z: 0.21},
			ang, 0.22,
		)
		// Status LED strip along inner rim.
		b.accent.addRotatedBox(
			math3d.Vec3{X: float32(ca * (rMid - 0.16)), Y: float32(deckY1 + 0.016), Z: float32(sa * (rMid - 0.16))},
			math3d.Vec3{X: 0.015, Y: 0.012, Z: 0.16},
			ang, 0.22,
		)
	}

	if !lit {
		return
	}

	// Floating translucent holographic starmap projection.
	holoCenterY := 1.38
	// Soft projection beam cone rising from the central lens.
	b.holoPrimary.addOpenFrustum(0, wellY0+0.06, holoCenterY-0.16, 0.22, 0.56, 24)

	// Central holographic planet sphere.
	planetR := 0.20 + b.rng.Float64()*0.03
	b.holoPrimary.addSphere(0, holoCenterY, 0, planetR, 12, 24)

	// Equatorial & meridian calibration rings around the planet.
	b.holoSecondary.addTorus(math3d.Vec3{Y: float32(holoCenterY)}, planetR+0.055, 0.007, 0.18, 0.08, 36, 6)
	b.holoSecondary.addTorus(math3d.Vec3{Y: float32(holoCenterY)}, planetR+0.055, 0.006, math.Pi/2.0, 0.25, 36, 6)

	// Concentric tilted orbital rings with moons and fleet markers.
	orbits := []struct {
		radius float64
		pitch  float64
		roll   float64
		moons  int
	}{
		{0.39, 0.22 + (b.rng.Float64()-0.5)*0.12, -0.14, 2},
		{0.56, -0.18 + (b.rng.Float64()-0.5)*0.12, 0.20, 3},
		{0.71, 0.08 + (b.rng.Float64()-0.5)*0.08, -0.06, 4},
	}
	for oi, orb := range orbits {
		ringSub := b.holoPrimary
		if oi == 1 {
			ringSub = b.holoSecondary
		}
		ringSub.addTorus(math3d.Vec3{Y: float32(holoCenterY)}, orb.radius, 0.008, orb.pitch, orb.roll, 48, 6)

		basePhase := b.rng.Float64() * 2.0 * math.Pi
		for m := 0; m < orb.moons; m++ {
			a := basePhase + float64(m)*2.0*math.Pi/float64(orb.moons)
			pt := mhlgtTiltPoint(orb.radius*math.Cos(a), 0, orb.radius*math.Sin(a), orb.pitch, orb.roll)
			pt.Y += float32(holoCenterY)
			if m%2 == 0 {
				// Orbiting moon sphere.
				b.holoSecondary.addSphere(float64(pt.X), float64(pt.Y), float64(pt.Z), 0.030-float64(oi)*0.004, 8, 12)
			} else {
				// Fleet waypoint diamond marker.
				b.holoSecondary.addOctahedron(pt, 0.028, 0.042)
			}
		}
	}

	// Outer sector calibration ring with radial degree ticks.
	b.holoSecondary.addTorus(math3d.Vec3{Y: float32(deckY1 + 0.14)}, wellR-0.04, 0.006, 0, 0, 48, 6)
	for i := 0; i < 12; i++ {
		ang := float64(i) * math.Pi / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(ca * (wellR - 0.11)), Y: float32(deckY1 + 0.14), Z: float32(sa * (wellR - 0.11))}
		p1 := math3d.Vec3{X: float32(ca * (wellR - 0.02)), Y: float32(deckY1 + 0.14), Z: float32(sa * (wellR - 0.02))}
		b.holoSecondary.addTube(p0, p1, 0.005, 0.005, 6)
	}
}

// --- Style 2: Military Rectangular Terrain-Map Command Table ---

func mhlgtBuildTerrain(b *mhlgtBuilder, lit bool) {
	const (
		halfW  = 1.40
		halfD  = 0.95
		wellHW = 1.04
		wellHD = 0.62
		deckY0 = 0.74
		deckY1 = 0.92
		wellY0 = 0.78
	)

	// Sculpted cantilevered armored pedestal base: twin A-frame stanchions + spine.
	for _, sx := range []float64{-0.88, 0.88} {
		// Floor stabilizer skid & armored footpad.
		b.frame.addBox(sx-0.22, 0.00, -0.58, sx+0.22, 0.06, 0.58)
		b.hull.addBox(sx-0.18, 0.06, -0.50, sx+0.18, 0.14, 0.50)
		b.trim.addBox(sx-0.24, 0.02, -0.54, sx+0.24, 0.07, -0.44)
		b.trim.addBox(sx-0.24, 0.02, 0.44, sx+0.24, 0.07, 0.54)

		// Swept armored pedestal legs rising to support the deck.
		for _, sz := range []float64{-1.0, 1.0} {
			p0 := math3d.Vec3{X: float32(sx), Y: 0.12, Z: float32(sz * 0.42)}
			p1 := math3d.Vec3{X: float32(sx * 1.12), Y: deckY0 + 0.02, Z: float32(sz * 0.62)}
			b.hull.addOrientedBeam(p0, p1, 0.22, 0.15)

			// Cantilevered corner gusset strut.
			g0 := math3d.Vec3{X: float32(sx), Y: 0.36, Z: float32(sz * 0.34)}
			g1 := math3d.Vec3{X: float32(sx * 1.44), Y: deckY0, Z: float32(sz * 0.80)}
			b.frame.addOrientedBeam(g0, g1, 0.10, 0.09)
		}

		// Inner vertical core pillar between the A-frame legs.
		b.frame.addBox(sx-0.12, 0.14, -0.22, sx+0.12, deckY0, 0.22)
		b.accent.addBox(sx-0.13, 0.34, -0.14, sx+0.13, 0.37, 0.14)
	}

	// Central armored cross-spine with power conduit pipes.
	b.hull.addBox(-0.76, 0.26, -0.16, 0.76, 0.46, 0.16)
	b.frame.addBox(-0.80, 0.22, -0.10, 0.80, 0.28, 0.10)
	for _, cz := range []float64{-0.18, 0.18} {
		b.trim.addTube(
			math3d.Vec3{X: -0.82, Y: 0.36, Z: float32(cz)},
			math3d.Vec3{X: 0.82, Y: 0.36, Z: float32(cz)},
			0.024, 0.024, 8,
		)
	}

	// Rectangular armored deck under-tray & perimeter hull rim.
	b.frame.addBox(-halfW+0.12, deckY0-0.06, -halfD+0.12, halfW-0.12, deckY0, halfD-0.12)
	b.hull.addRectRim(halfW, halfD, wellHW+0.03, wellHD+0.03, deckY0, deckY1-0.02)

	// Corner armored bumper blocks & heavy metallic grab rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.trim.addBox(
				sx*(halfW-0.08)-0.10, deckY0-0.01, sz*(halfD-0.08)-0.10,
				sx*(halfW-0.08)+0.10, deckY1+0.01, sz*(halfD-0.08)+0.10,
			)
		}
	}
	// Side grab rails along +/-Z.
	for _, sz := range []float64{-1, 1} {
		zRail := sz * (halfD + 0.055)
		b.trim.addTube(
			math3d.Vec3{X: -0.92, Y: float32(deckY0 + 0.08), Z: float32(zRail)},
			math3d.Vec3{X: 0.92, Y: float32(deckY0 + 0.08), Z: float32(zRail)},
			0.016, 0.016, 8,
		)
		for _, px := range []float64{-0.82, 0.0, 0.82} {
			b.trim.addTube(
				math3d.Vec3{X: float32(px), Y: float32(deckY0 + 0.08), Z: float32(sz * halfD)},
				math3d.Vec3{X: float32(px), Y: float32(deckY0 + 0.08), Z: float32(zRail)},
				0.014, 0.014, 6,
			)
		}
	}

	// Recessed projector lens well.
	b.frame.addBox(-wellHW-0.04, deckY0-0.02, -wellHD-0.04, wellHW+0.04, wellY0, wellHD+0.04)
	b.frame.addRectRim(wellHW+0.04, wellHD+0.04, wellHW-0.01, wellHD-0.01, wellY0, deckY1-0.02)
	b.accent.addRectRim(wellHW-0.01, wellHD-0.01, wellHW-0.035, wellHD-0.035, wellY0+0.02, wellY0+0.045)

	// 3x2 array of optical projector emitter rings inside the recessed well.
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz += 2 {
			ex := float64(ix) * 0.62
			ez := float64(iz) * 0.26
			b.trim.addRingBandOffset(ex, ez, wellY0, wellY0+0.035, 0.16, 0.11, 16)
			b.accent.addRingBandOffset(ex, ez, wellY0+0.02, wellY0+0.04, 0.115, 0.095, 16)
			b.glass.addDome(ex, wellY0+0.032, ez, 0.095, 0.036, 6, 16)
		}
	}
	// Recessed glass cover over the projector well.
	b.glass.addBox(-wellHW+0.02, wellY0+0.048, -wellHD+0.02, wellHW-0.02, wellY0+0.062, wellHD-0.02)

	// Perimeter angled touch-control rims along long sides (+/-Z) and short sides (+/-X).
	for _, sz := range []float64{-1, 1} {
		for _, cx := range []float64{-0.76, 0.0, 0.76} {
			cz := sz * (wellHD + 0.175)
			pitch := sz * 0.22
			b.hull.addRotatedBox(
				math3d.Vec3{X: float32(cx), Y: float32(deckY1 + 0.010), Z: float32(cz)},
				math3d.Vec3{X: 0.30, Y: 0.024, Z: 0.13},
				math.Pi/2, pitch,
			)
			b.console.addRotatedBox(
				math3d.Vec3{X: float32(cx), Y: float32(deckY1 + 0.032), Z: float32(cz - sz*0.005)},
				math3d.Vec3{X: 0.24, Y: 0.008, Z: 0.09},
				math.Pi/2, pitch,
			)
		}
	}
	for _, sx := range []float64{-1, 1} {
		cx := sx * (wellHW + 0.175)
		b.hull.addRotatedBox(
			math3d.Vec3{X: float32(cx), Y: float32(deckY1 + 0.010), Z: 0},
			math3d.Vec3{X: 0.13, Y: 0.024, Z: 0.44},
			0, -sx*0.22,
		)
		b.console.addRotatedBox(
			math3d.Vec3{X: float32(cx - sx*0.005), Y: float32(deckY1 + 0.032), Z: 0},
			math3d.Vec3{X: 0.09, Y: 0.008, Z: 0.36},
			0, -sx*0.22,
		)
	}

	if !lit {
		return
	}

	// Floating translucent contoured wireframe terrain ridges.
	baseY := deckY1 + 0.10
	const (
		nx = 18
		nz = 12
	)
	phaseX := b.rng.Float64() * 6.28
	phaseZ := b.rng.Float64() * 6.28
	peak1X := -0.35 + (b.rng.Float64()-0.5)*0.24
	peak1Z := -0.10 + (b.rng.Float64()-0.5)*0.18
	peak2X := 0.42 + (b.rng.Float64()-0.5)*0.22
	peak2Z := 0.12 + (b.rng.Float64()-0.5)*0.18

	heightAt := func(x, z float64) float64 {
		// Edge falloff so terrain tapers cleanly inside the projection well.
		ex := math.Max(0, 1.0-math.Pow(x/(wellHW*0.92), 4))
		ez := math.Max(0, 1.0-math.Pow(z/(wellHD*0.92), 4))
		mask := ex * ez

		d1 := (x-peak1X)*(x-peak1X)*5.5 + (z-peak1Z)*(z-peak1Z)*7.5
		d2 := (x-peak2X)*(x-peak2X)*6.5 + (z-peak2Z)*(z-peak2Z)*8.5
		ridge := 0.36*math.Exp(-d1) + 0.28*math.Exp(-d2)
		undulation := 0.07*math.Sin(x*4.4+phaseX)*math.Cos(z*5.2+phaseZ) +
			0.035*math.Sin((x+z)*8.0+phaseX)
		h := (ridge + math.Max(0, undulation) + 0.04) * mask
		return baseY + h
	}

	grid := make([][]math3d.Vec3, nx+1)
	for ix := 0; ix <= nx; ix++ {
		grid[ix] = make([]math3d.Vec3, nz+1)
		u := float64(ix)/float64(nx)*2.0 - 1.0
		x := u * wellHW * 0.90
		for iz := 0; iz <= nz; iz++ {
			v := float64(iz)/float64(nz)*2.0 - 1.0
			z := v * wellHD * 0.90
			grid[ix][iz] = math3d.Vec3{X: float32(x), Y: float32(heightAt(x, z)), Z: float32(z)}
		}
	}

	// Translucent terrain surface mesh.
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			b.holoPrimary.addQuad(grid[ix][iz], grid[ix+1][iz], grid[ix+1][iz+1], grid[ix][iz+1])
		}
	}

	// Wireframe contour grid lines lifted slightly above the terrain surface.
	for ix := 0; ix <= nx; ix += 2 {
		for iz := 0; iz < nz; iz++ {
			p0 := grid[ix][iz]
			p1 := grid[ix][iz+1]
			p0.Y += 0.008
			p1.Y += 0.008
			b.holoSecondary.addTube(p0, p1, 0.0045, 0.0045, 5)
		}
	}
	for iz := 0; iz <= nz; iz += 2 {
		for ix := 0; ix < nx; ix++ {
			p0 := grid[ix][iz]
			p1 := grid[ix+1][iz]
			p0.Y += 0.008
			p1.Y += 0.008
			b.holoSecondary.addTube(p0, p1, 0.0045, 0.0045, 5)
		}
	}

	// Floating perimeter bounding frame & tactical summit waypoint beacons.
	b.holoPrimary.addRectRim(wellHW*0.92, wellHD*0.92, wellHW*0.89, wellHD*0.89, baseY-0.01, baseY+0.01)
	for _, peak := range [][2]float64{{peak1X, peak1Z}, {peak2X, peak2Z}} {
		py := heightAt(peak[0], peak[1])
		p0 := math3d.Vec3{X: float32(peak[0]), Y: float32(py), Z: float32(peak[1])}
		p1 := math3d.Vec3{X: float32(peak[0]), Y: float32(py + 0.16), Z: float32(peak[1])}
		b.holoSecondary.addTube(p0, p1, 0.005, 0.005, 6)
		b.holoSecondary.addOctahedron(p1, 0.032, 0.048)
		b.holoSecondary.addTorus(math3d.Vec3{X: float32(peak[0]), Y: float32(py + 0.04), Z: float32(peak[1])}, 0.11, 0.005, 0, 0, 24, 5)
	}
}

// --- Style 3: Cyberpunk Neon City-Grid Projection Desk ---

func mhlgtBuildCitygrid(b *mhlgtBuilder, lit bool) {
	const (
		halfW  = 1.30
		halfD  = 0.85
		wellHW = 0.96
		wellHD = 0.54
		deckY0 = 0.72
		deckY1 = 0.90
		wellY0 = 0.76
	)

	// Sculpted cantilevered asymmetric cybernetic monolith base.
	// Floor stabilizer baseplate with beveled side rails.
	b.frame.addBox(-0.96, 0.00, -0.56, 0.96, 0.055, 0.42)
	b.hull.addBox(-0.84, 0.055, -0.50, 0.84, 0.13, 0.28)
	b.accent.addBox(-0.98, 0.045, -0.46, 0.98, 0.075, -0.43)
	b.accent.addBox(-0.98, 0.045, 0.36, 0.98, 0.075, 0.39)

	// Rear sloped monolith anchor core.
	b.hull.addOrientedBeam(
		math3d.Vec3{X: 0, Y: 0.10, Z: -0.34},
		math3d.Vec3{X: 0, Y: deckY0 + 0.02, Z: -0.14},
		1.06, 0.32,
	)
	// Rear neon vertical louver vents.
	for ix := -2; ix <= 2; ix++ {
		vx := float64(ix) * 0.20
		b.frame.addBox(vx-0.045, 0.20, -0.42, vx+0.045, 0.62, -0.30)
		b.accent.addBox(vx-0.015, 0.24, -0.43, vx+0.015, 0.58, -0.40)
	}

	// Sweeping twin cantilevered forward wing struts supporting the overhang.
	for _, sx := range []float64{-1, 1} {
		p0 := math3d.Vec3{X: float32(sx * 0.54), Y: 0.12, Z: -0.20}
		p1 := math3d.Vec3{X: float32(sx * 1.08), Y: deckY0, Z: 0.46}
		b.hull.addOrientedBeam(p0, p1, 0.16, 0.18)

		// Exposed metallic cable bundles looping beneath the cantilever.
		c0 := math3d.Vec3{X: float32(sx * 0.46), Y: 0.28, Z: -0.12}
		c1 := math3d.Vec3{X: float32(sx * 0.84), Y: 0.58, Z: 0.26}
		b.trim.addTube(c0, c1, 0.026, 0.022, 8)
		b.trim.addTube(
			math3d.Vec3{X: float32(sx * 0.38), Y: 0.22, Z: -0.06},
			math3d.Vec3{X: float32(sx * 0.72), Y: 0.54, Z: 0.34},
			0.020, 0.018, 8,
		)
	}

	// Sleek cantilevered projection desk chassis with neon trim strips.
	b.frame.addBox(-halfW+0.10, deckY0-0.05, -halfD+0.10, halfW-0.10, deckY0, halfD-0.10)
	b.hull.addRectRim(halfW, halfD, wellHW+0.03, wellHD+0.03, deckY0, deckY1-0.015)
	b.accent.addRectRim(halfW+0.015, halfD+0.015, halfW-0.01, halfD-0.01, deckY0+0.03, deckY0+0.06)

	// Recessed projector lens well with linear laser-emitter rails.
	b.frame.addBox(-wellHW-0.03, deckY0-0.02, -wellHD-0.03, wellHW+0.03, wellY0, wellHD+0.03)
	b.frame.addRectRim(wellHW+0.03, wellHD+0.03, wellHW-0.01, wellHD-0.01, wellY0, deckY1-0.015)
	for _, rz := range []float64{-0.32, 0.0, 0.32} {
		b.trim.addBox(-wellHW+0.06, wellY0, rz-0.035, wellHW-0.06, wellY0+0.028, rz+0.035)
		b.accent.addBox(-wellHW+0.08, wellY0+0.024, rz-0.012, wellHW-0.08, wellY0+0.038, rz+0.012)
	}
	b.glass.addBox(-wellHW+0.02, wellY0+0.046, -wellHD+0.02, wellHW-0.02, wellY0+0.060, wellHD-0.02)

	// Perimeter angled touch-control rims: wide front operator deck + side wing consoles + rotary dials.
	for _, cx := range []float64{-0.64, 0.0, 0.64} {
		b.hull.addRotatedBox(
			math3d.Vec3{X: float32(cx), Y: float32(deckY1 + 0.012), Z: float32(wellHD + 0.165)},
			math3d.Vec3{X: 0.28, Y: 0.022, Z: 0.13},
			math.Pi/2, 0.24,
		)
		b.console.addRotatedBox(
			math3d.Vec3{X: float32(cx), Y: float32(deckY1 + 0.032), Z: float32(wellHD + 0.160)},
			math3d.Vec3{X: 0.23, Y: 0.008, Z: 0.092},
			math.Pi/2, 0.24,
		)
	}
	// Rear angled data strip.
	b.hull.addRotatedBox(
		math3d.Vec3{X: 0, Y: float32(deckY1 + 0.016), Z: float32(-(wellHD + 0.155))},
		math3d.Vec3{X: 0.88, Y: 0.022, Z: 0.11},
		math.Pi/2, -0.22,
	)
	b.console.addRotatedBox(
		math3d.Vec3{X: 0, Y: float32(deckY1 + 0.034), Z: float32(-(wellHD + 0.150))},
		math3d.Vec3{X: 0.78, Y: 0.008, Z: 0.075},
		math.Pi/2, -0.22,
	)
	// Side wing angled rims with metallic rotary dial pods.
	for _, sx := range []float64{-1, 1} {
		cx := sx * (wellHW + 0.165)
		b.hull.addRotatedBox(
			math3d.Vec3{X: float32(cx), Y: float32(deckY1 + 0.012), Z: 0},
			math3d.Vec3{X: 0.125, Y: 0.022, Z: 0.42},
			0, -sx*0.20,
		)
		b.console.addRotatedBox(
			math3d.Vec3{X: float32(cx - sx*0.006), Y: float32(deckY1 + 0.030), Z: -0.10},
			math3d.Vec3{X: 0.085, Y: 0.008, Z: 0.22},
			0, -sx*0.20,
		)
		b.trim.addFrustumOffset(cx, 0.24, deckY1+0.018, deckY1+0.052, 0.042, 0.036, 12)
		b.accent.addRingBandOffset(cx, 0.24, deckY1+0.044, deckY1+0.056, 0.044, 0.036, 12)
	}

	if !lit {
		return
	}

	// Floating translucent neon city-grid projection.
	gridY := deckY1 + 0.09
	const (
		cols = 7
		rows = 5
	)
	gridW := wellHW * 1.72
	gridD := wellHD * 1.66
	cellW := gridW / float64(cols)
	cellD := gridD / float64(rows)

	// Glowing street-grid matrix lines.
	for c := 0; c <= cols; c++ {
		x := -gridW*0.5 + float64(c)*cellW
		b.holoSecondary.addTube(
			math3d.Vec3{X: float32(x), Y: float32(gridY), Z: float32(-gridD * 0.5)},
			math3d.Vec3{X: float32(x), Y: float32(gridY), Z: float32(gridD * 0.5)},
			0.0045, 0.0045, 5,
		)
	}
	for r := 0; r <= rows; r++ {
		z := -gridD*0.5 + float64(r)*cellD
		b.holoSecondary.addTube(
			math3d.Vec3{X: float32(-gridW * 0.5), Y: float32(gridY), Z: float32(z)},
			math3d.Vec3{X: float32(gridW * 0.5), Y: float32(gridY), Z: float32(z)},
			0.0045, 0.0045, 5,
		)
	}

	// Miniature glowing city skyline blocks.
	type towerInfo struct {
		x, z, h float64
	}
	var tallTowers []towerInfo
	for c := 0; c < cols; c++ {
		for r := 0; r < rows; r++ {
			cx := -gridW*0.5 + (float64(c)+0.5)*cellW
			cz := -gridD*0.5 + (float64(r)+0.5)*cellD

			// Radial downtown falloff so central towers rise highest.
			nx := cx / (gridW * 0.5)
			nz := cz / (gridD * 0.5)
			dist := math.Sqrt(nx*nx + nz*nz)
			if dist > 1.05 && b.rng.Float64() < 0.45 {
				continue // open plaza block on outskirts
			}

			bw := cellW * (0.46 + b.rng.Float64()*0.26)
			bd := cellD * (0.46 + b.rng.Float64()*0.26)
			bh := (0.10 + (1.0-math.Min(1.0, dist))*0.34) * (0.65 + b.rng.Float64()*0.65)
			if c == cols/2 && r == rows/2 {
				bh = 0.54 + b.rng.Float64()*0.10
			}

			targetSub := b.holoPrimary
			if (c+r)%3 == 0 && bh > 0.24 {
				targetSub = b.holoSecondary
			}
			targetSub.addBox(cx-bw*0.5, gridY, cz-bd*0.5, cx+bw*0.5, gridY+bh, cz+bd*0.5)

			// Stepped upper penthouse tier & antenna spire on taller blocks.
			if bh > 0.26 {
				tierH := bh * 0.24
				b.holoPrimary.addBox(cx-bw*0.32, gridY+bh, cz-bd*0.32, cx+bw*0.32, gridY+bh+tierH, cz+bd*0.32)
				if bh > 0.36 {
					spireTop := gridY + bh + tierH + 0.09
					b.holoSecondary.addTube(
						math3d.Vec3{X: float32(cx), Y: float32(gridY + bh + tierH), Z: float32(cz)},
						math3d.Vec3{X: float32(cx), Y: float32(spireTop), Z: float32(cz)},
						0.005, 0.002, 5,
					)
				}
				tallTowers = append(tallTowers, towerInfo{x: cx, z: cz, h: gridY + bh})
			}
		}
	}

	// Elevated holographic skybridges linking adjacent tall towers.
	for i := 0; i < len(tallTowers) && i < 4; i++ {
		for j := i + 1; j < len(tallTowers); j++ {
			dx := tallTowers[j].x - tallTowers[i].x
			dz := tallTowers[j].z - tallTowers[i].z
			d := math.Sqrt(dx*dx + dz*dz)
			if d > 0.14 && d < 0.36 {
				bridgeY := math.Min(tallTowers[i].h, tallTowers[j].h) - 0.04
				b.holoSecondary.addTube(
					math3d.Vec3{X: float32(tallTowers[i].x), Y: float32(bridgeY), Z: float32(tallTowers[i].z)},
					math3d.Vec3{X: float32(tallTowers[j].x), Y: float32(bridgeY), Z: float32(tallTowers[j].z)},
					0.008, 0.008, 6,
				)
				break
			}
		}
	}

	// Floating holographic data-ring halo encircling the central megatower.
	b.holoSecondary.addTorus(math3d.Vec3{Y: float32(gridY + 0.44)}, 0.32, 0.006, 0.12, -0.08, 36, 6)
}

// --- Geometry Primitives ---

func (s *mhlgtSubmesh) addTri(a, b, c math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	cr := mhlgtCross3(ab, ac)
	l := math.Sqrt(float64(cr.X*cr.X + cr.Y*cr.Y + cr.Z*cr.Z))
	if l < 1e-10 {
		return
	}
	inv := float32(1.0 / l)
	n := math3d.Vec3{X: cr.X * inv, Y: cr.Y * inv, Z: cr.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mhlgtSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	s.addTri(a, b, c)
	s.addTri(a, c, d)
}

func (s *mhlgtSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	v000 := math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)}
	v100 := math3d.Vec3{X: float32(x1), Y: float32(y0), Z: float32(z0)}
	v110 := math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z0)}
	v010 := math3d.Vec3{X: float32(x0), Y: float32(y1), Z: float32(z0)}
	v001 := math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z1)}
	v101 := math3d.Vec3{X: float32(x1), Y: float32(y0), Z: float32(z1)}
	v111 := math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)}
	v011 := math3d.Vec3{X: float32(x0), Y: float32(y1), Z: float32(z1)}

	s.addQuad(v001, v101, v111, v011) // +Z
	s.addQuad(v100, v000, v010, v110) // -Z
	s.addQuad(v101, v100, v110, v111) // +X
	s.addQuad(v000, v001, v011, v010) // -X
	s.addQuad(v011, v111, v110, v010) // +Y
	s.addQuad(v000, v100, v101, v001) // -Y
}

func (s *mhlgtSubmesh) addRectRim(outerHW, outerHD, innerHW, innerHD, y0, y1 float64) {
	// Front (+Z) and back (-Z) full-width bars.
	s.addBox(-outerHW, y0, innerHD, outerHW, y1, outerHD)
	s.addBox(-outerHW, y0, -outerHD, outerHW, y1, -innerHD)
	// Left (-X) and right (+X) side bars between inner Z extents.
	s.addBox(-outerHW, y0, -innerHD, -innerHW, y1, innerHD)
	s.addBox(innerHW, y0, -innerHD, outerHW, y1, innerHD)
}

func (s *mhlgtSubmesh) addRotatedBox(center, half math3d.Vec3, yaw, pitch float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	// Local basis: X rotated by pitch in vertical plane, then rotated around Y by yaw.
	ax := math3d.Vec3{X: float32(cy * cp), Y: float32(-sp), Z: float32(sy * cp)}
	ay := math3d.Vec3{X: float32(cy * sp), Y: float32(cp), Z: float32(sy * sp)}
	az := math3d.Vec3{X: float32(-sy), Y: 0, Z: float32(cy)}

	corner := func(sx, sySign, sz float64) math3d.Vec3 {
		dx := sx * float64(half.X)
		dy := sySign * float64(half.Y)
		dz := sz * float64(half.Z)
		return math3d.Vec3{
			X: center.X + float32(dx*float64(ax.X)+dy*float64(ay.X)+dz*float64(az.X)),
			Y: center.Y + float32(dx*float64(ax.Y)+dy*float64(ay.Y)+dz*float64(az.Y)),
			Z: center.Z + float32(dx*float64(ax.Z)+dy*float64(ay.Z)+dz*float64(az.Z)),
		}
	}

	v000 := corner(-1, -1, -1)
	v100 := corner(1, -1, -1)
	v110 := corner(1, 1, -1)
	v010 := corner(-1, 1, -1)
	v001 := corner(-1, -1, 1)
	v101 := corner(1, -1, 1)
	v111 := corner(1, 1, 1)
	v011 := corner(-1, 1, 1)

	s.addQuad(v001, v101, v111, v011)
	s.addQuad(v100, v000, v010, v110)
	s.addQuad(v101, v100, v110, v111)
	s.addQuad(v000, v001, v011, v010)
	s.addQuad(v011, v111, v110, v010)
	s.addQuad(v000, v100, v101, v001)
}

func (s *mhlgtSubmesh) addOrientedBeam(p0, p1 math3d.Vec3, width, thickness float64) {
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	l := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if l < 1e-6 {
		return
	}
	dir := mhlgtNorm3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mhlgtNorm3(mhlgtCross3(dir, ref))
	v := mhlgtNorm3(mhlgtCross3(u, dir))

	hw := width * 0.5
	ht := thickness * 0.5
	pt := func(base math3d.Vec3, su, sv float64) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + float32(su*hw*float64(u.X)+sv*ht*float64(v.X)),
			Y: base.Y + float32(su*hw*float64(u.Y)+sv*ht*float64(v.Y)),
			Z: base.Z + float32(su*hw*float64(u.Z)+sv*ht*float64(v.Z)),
		}
	}

	a0 := pt(p0, -1, -1)
	a1 := pt(p0, 1, -1)
	a2 := pt(p0, 1, 1)
	a3 := pt(p0, -1, 1)
	b0 := pt(p1, -1, -1)
	b1 := pt(p1, 1, -1)
	b2 := pt(p1, 1, 1)
	b3 := pt(p1, -1, 1)

	s.addQuad(a0, b0, b1, a1)
	s.addQuad(a1, b1, b2, a2)
	s.addQuad(a2, a3, b3, b2)
	s.addQuad(a3, b3, b0, a0)
	s.addQuad(a3, a2, a1, a0)
	s.addQuad(b0, b1, b2, b3)
}

func (s *mhlgtSubmesh) addFrustum(cx, y0, y1, r0, r1 float64, sides int, rotOffset float64, capBottom, capTop bool) {
	s.addFrustumOffset(cx, 0, y0, y1, r0, r1, sides)
	_ = rotOffset
	_ = capBottom
	_ = capTop
}

func (s *mhlgtSubmesh) addFrustumOffset(cx, cz, y0, y1, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)}
		ring1[i] = math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)}
	}
	c0 := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	c1 := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring1[i], ring1[in], ring0[in])
		if r0 > 1e-6 {
			s.addTri(c0, ring0[in], ring0[i])
		}
		if r1 > 1e-6 {
			s.addTri(c1, ring1[i], ring1[in])
		}
	}
}

func (s *mhlgtSubmesh) addOpenFrustum(cx, y0, y1, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(r0 * sa)}
		ring1[i] = math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(r1 * sa)}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
	}
}

func (s *mhlgtSubmesh) addRingBand(cx, y0, y1, rOuter, rInner float64, sides int, rotOffset float64) {
	_ = rotOffset
	s.addRingBandOffset(cx, 0, y0, y1, rOuter, rInner, sides)
}

func (s *mhlgtSubmesh) addRingBandOffset(cx, cz, y0, y1, rOuter, rInner float64, sides int) {
	if sides < 3 || rOuter <= rInner {
		return
	}
	o0 := make([]math3d.Vec3, sides)
	o1 := make([]math3d.Vec3, sides)
	i0 := make([]math3d.Vec3, sides)
	i1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		o0[i] = math3d.Vec3{X: float32(cx + rOuter*ca), Y: float32(y0), Z: float32(cz + rOuter*sa)}
		o1[i] = math3d.Vec3{X: float32(cx + rOuter*ca), Y: float32(y1), Z: float32(cz + rOuter*sa)}
		i0[i] = math3d.Vec3{X: float32(cx + rInner*ca), Y: float32(y0), Z: float32(cz + rInner*sa)}
		i1[i] = math3d.Vec3{X: float32(cx + rInner*ca), Y: float32(y1), Z: float32(cz + rInner*sa)}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(o0[i], o0[in], o1[in], o1[i]) // outer wall
		s.addQuad(i0[in], i0[i], i1[i], i1[in]) // inner wall
		s.addQuad(i1[i], o1[i], o1[in], i1[in]) // top
		s.addQuad(o0[i], i0[i], i0[in], o0[in]) // bottom
	}
}

func (s *mhlgtSubmesh) addTube(p0, p1 math3d.Vec3, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	l := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if l < 1e-6 {
		return
	}
	dir := mhlgtNorm3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mhlgtNorm3(mhlgtCross3(dir, ref))
	v := mhlgtNorm3(mhlgtCross3(u, dir))

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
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

func (s *mhlgtSubmesh) addTorus(center math3d.Vec3, majorR, minorR, pitch, roll float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ring := make([][]math3d.Vec3, majorSegs)
	for i := 0; i < majorSegs; i++ {
		ring[i] = make([]math3d.Vec3, minorSegs)
		u := float64(i) * 2.0 * math.Pi / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		for j := 0; j < minorSegs; j++ {
			v := float64(j) * 2.0 * math.Pi / float64(minorSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			pt := mhlgtTiltPoint(r*cu, minorR*sv, r*su, pitch, roll)
			ring[i][j] = math3d.Vec3{
				X: center.X + pt.X,
				Y: center.Y + pt.Y,
				Z: center.Z + pt.Z,
			}
		}
	}
	for i := 0; i < majorSegs; i++ {
		in := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			s.addQuad(ring[i][j], ring[in][j], ring[in][jn], ring[i][jn])
		}
	}
}

func (s *mhlgtSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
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

func (s *mhlgtSubmesh) addDome(cx, cy, cz, r, h float64, latSegs, lonSegs int) {
	if latSegs < 2 {
		latSegs = 2
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	pt := func(lat, lon int) math3d.Vec3 {
		theta := float64(lat) * (math.Pi * 0.5) / float64(latSegs)
		phi := float64(lon) * 2.0 * math.Pi / float64(lonSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		return math3d.Vec3{
			X: float32(cx + r*st*math.Cos(phi)),
			Y: float32(cy + h*ct),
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
			s.addTri(b, c, d)
		}
	}
}

func (s *mhlgtSubmesh) addOctahedron(center math3d.Vec3, r, h float64) {
	top := math3d.Vec3{X: center.X, Y: center.Y + float32(h), Z: center.Z}
	bot := math3d.Vec3{X: center.X, Y: center.Y - float32(h), Z: center.Z}
	px := math3d.Vec3{X: center.X + float32(r), Y: center.Y, Z: center.Z}
	nx := math3d.Vec3{X: center.X - float32(r), Y: center.Y, Z: center.Z}
	pz := math3d.Vec3{X: center.X, Y: center.Y, Z: center.Z + float32(r)}
	nz := math3d.Vec3{X: center.X, Y: center.Y, Z: center.Z - float32(r)}

	s.addTri(top, px, pz)
	s.addTri(top, pz, nx)
	s.addTri(top, nx, nz)
	s.addTri(top, nz, px)

	s.addTri(bot, pz, px)
	s.addTri(bot, nx, pz)
	s.addTri(bot, nz, nx)
	s.addTri(bot, px, nz)
}

func mhlgtTiltPoint(x, y, z, pitch, roll float64) math3d.Vec3 {
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	y1 := y*cp - z*sp
	z1 := y*sp + z*cp

	cr, sr := math.Cos(roll), math.Sin(roll)
	x2 := x*cr - y1*sr
	y2 := x*sr + y1*cr

	return math3d.Vec3{X: float32(x2), Y: float32(y2), Z: float32(z1)}
}

func mhlgtCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mhlgtNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mhlgtRound3(v float64) float64 {
	return math.Round(v*1e3) / 1e3
}

func mhlgtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mhlgtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhologramtable-*.tmp")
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
