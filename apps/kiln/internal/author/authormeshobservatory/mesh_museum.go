package authormeshobservatory

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mmsmDefaultPreset      = "pyramid"
	mmsmDefaultLength      = 36.0
	mmsmDefaultWidth       = 28.0
	mmsmDefaultHeight      = 16.0
	mmsmDefaultColumns     = 8
	mmsmDefaultBanners     = 4
	mmsmDefaultPedestals   = 6
	mmsmDefaultSegments    = 24
	mmsmDefaultSeed        = int64(1)
	mmsmDefaultStoneColor  = "#ded6c6"
	mmsmDefaultGlassColor  = "#8eb8cc"
	mmsmDefaultMetalColor  = "#5b6268"
	mmsmDefaultBannerColor = "#9e2a2b"
	mmsmDefaultAccentColor = "#d9b24c"

	mmsmMinColumns   = 2
	mmsmMaxColumns   = 24
	mmsmMinBanners   = 0
	mmsmMaxBanners   = 16
	mmsmMinPedestals = 0
	mmsmMaxPedestals = 16
	mmsmMinSegments  = 8
	mmsmMaxSegments  = 64
)

// MeshMuseumOptions configures BuildMeshMuseum and WriteMeshMuseumGLB.
type MeshMuseumOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	Columns     int
	Banners     int
	Pedestals   int
	Segments    int
	Seed        int64
	StoneColor  string
	GlassColor  string
	MetalColor  string
	BannerColor string
	AccentColor string
}

// DefaultMeshMuseumOptions returns the default procedural museum generator options.
func DefaultMeshMuseumOptions() MeshMuseumOptions {
	return MeshMuseumOptions{
		Preset:      mmsmDefaultPreset,
		Length:      mmsmDefaultLength,
		Width:       mmsmDefaultWidth,
		Height:      mmsmDefaultHeight,
		Columns:     mmsmDefaultColumns,
		Banners:     mmsmDefaultBanners,
		Pedestals:   mmsmDefaultPedestals,
		Segments:    mmsmDefaultSegments,
		Seed:        mmsmDefaultSeed,
		StoneColor:  mmsmDefaultStoneColor,
		GlassColor:  mmsmDefaultGlassColor,
		MetalColor:  mmsmDefaultMetalColor,
		BannerColor: mmsmDefaultBannerColor,
		AccentColor: mmsmDefaultAccentColor,
	}
}

// MeshMuseumReport summarizes a BuildMeshMuseum or WriteMeshMuseumGLB run.
type MeshMuseumReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Columns   int        `json:"columns"`
	Banners   int        `json:"banners"`
	Pedestals int        `json:"pedestals"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmsmNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	columns     int
	banners     int
	pedestals   int
	segments    int
	seed        int64
	stoneColor  [3]float64
	glassColor  [3]float64
	metalColor  [3]float64
	bannerColor [3]float64
	accentColor [3]float64
}

func mmsmNormalizeOptions(opts MeshMuseumOptions) (mmsmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmsmDefaultPreset
	}
	switch preset {
	case "pyramid", "classical", "spiral", "victorian", "gallery":
	default:
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: unsupported preset %q (want pyramid, classical, spiral, victorian, or gallery)", opts.Preset)
	}

	if !mmsmIsFinite(opts.Length) || opts.Length <= 0 {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: length must be finite and > 0, got %v", opts.Length)
	}
	if !mmsmIsFinite(opts.Width) || opts.Width <= 0 {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: width must be finite and > 0, got %v", opts.Width)
	}
	if !mmsmIsFinite(opts.Height) || opts.Height <= 0 {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Columns < mmsmMinColumns || opts.Columns > mmsmMaxColumns {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: columns must be in [%d, %d], got %d", mmsmMinColumns, mmsmMaxColumns, opts.Columns)
	}
	if opts.Banners < mmsmMinBanners || opts.Banners > mmsmMaxBanners {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: banners must be in [%d, %d], got %d", mmsmMinBanners, mmsmMaxBanners, opts.Banners)
	}
	if opts.Pedestals < mmsmMinPedestals || opts.Pedestals > mmsmMaxPedestals {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: pedestals must be in [%d, %d], got %d", mmsmMinPedestals, mmsmMaxPedestals, opts.Pedestals)
	}
	if opts.Segments < mmsmMinSegments || opts.Segments > mmsmMaxSegments {
		return mmsmNormalizedOpts{}, fmt.Errorf("gen mesh museum: segments must be in [%d, %d], got %d", mmsmMinSegments, mmsmMaxSegments, opts.Segments)
	}

	stoneColor, err := mmsmParseColorOrDefault(opts.StoneColor, mmsmDefaultStoneColor)
	if err != nil {
		return mmsmNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}
	glassColor, err := mmsmParseColorOrDefault(opts.GlassColor, mmsmDefaultGlassColor)
	if err != nil {
		return mmsmNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}
	metalColor, err := mmsmParseColorOrDefault(opts.MetalColor, mmsmDefaultMetalColor)
	if err != nil {
		return mmsmNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}
	bannerColor, err := mmsmParseColorOrDefault(opts.BannerColor, mmsmDefaultBannerColor)
	if err != nil {
		return mmsmNormalizedOpts{}, diag.Usagef("-banner-color: %v", err)
	}
	accentColor, err := mmsmParseColorOrDefault(opts.AccentColor, mmsmDefaultAccentColor)
	if err != nil {
		return mmsmNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mmsmNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		columns:     opts.Columns,
		banners:     opts.Banners,
		pedestals:   opts.Pedestals,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		glassColor:  glassColor,
		metalColor:  metalColor,
		bannerColor: bannerColor,
		accentColor: accentColor,
	}, nil
}

func mmsmParseColorOrDefault(raw, fallback string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	return mmsmParseHexRGBLinear(s)
}

type mmsmBuffers struct {
	stone  *mmsmSubmesh
	metal  *mmsmSubmesh
	glass  *mmsmSubmesh
	banner *mmsmSubmesh
	accent *mmsmSubmesh
}

// BuildMeshMuseum constructs a deterministic procedural museum building or interior exhibition gallery model.
func BuildMeshMuseum(opts MeshMuseumOptions) (*scenemodel.Built, MeshMuseumReport, error) {
	cfg, err := mmsmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMuseumReport{}, err
	}

	buf := &mmsmBuffers{
		stone:  &mmsmSubmesh{},
		metal:  &mmsmSubmesh{},
		glass:  &mmsmSubmesh{},
		banner: &mmsmSubmesh{},
		accent: &mmsmSubmesh{},
	}
	rng := mmsmNewRNG(cfg.seed)

	switch cfg.preset {
	case "pyramid":
		mmsmBuildPyramid(cfg, rng, buf)
	case "classical":
		mmsmBuildClassical(cfg, rng, buf)
	case "spiral":
		mmsmBuildSpiral(cfg, rng, buf)
	case "victorian":
		mmsmBuildVictorian(cfg, rng, buf)
	case "gallery":
		mmsmBuildGallery(cfg, rng, buf)
	}

	stoneMat, metalMat, glassMat, bannerMat, accentMat := mmsmBuildMaterials(cfg)

	type mmsmPartSpec struct {
		sub *mmsmSubmesh
		mat scenemodel.Material
	}
	specs := []mmsmPartSpec{
		{buf.stone, stoneMat},
		{buf.metal, metalMat},
		{buf.glass, glassMat},
		{buf.banner, bannerMat},
		{buf.accent, accentMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("museum")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMuseumReport{}, fmt.Errorf("gen mesh museum: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"museum": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "museum",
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

	rep := MeshMuseumReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Columns:   cfg.columns,
		Banners:   cfg.banners,
		Pedestals: cfg.pedestals,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mmsmCleanVec3(bMin),
		BoundsMax: mmsmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMuseumGLB generates a procedural museum building or gallery interior and writes it atomically to outPath.
func WriteMeshMuseumGLB(outPath string, opts MeshMuseumOptions) (MeshMuseumReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMuseumReport{}, errors.New("gen mesh museum: output path is required")
	}

	built, rep, err := BuildMeshMuseum(opts)
	if err != nil {
		return MeshMuseumReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMuseumReport{}, fmt.Errorf("gen mesh museum: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMuseumReport{}, fmt.Errorf("gen mesh museum: mkdir: %w", err)
	}
	if err := mmsmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMuseumReport{}, fmt.Errorf("gen mesh museum: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmsmBuildMaterials(cfg mmsmNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	stoneRough := float32(0.68)
	metalRough := float32(0.28)
	metalMetallic := float32(0.84)
	glassAlpha := float32(0.36)
	accentRough := float32(0.30)
	accentMetallic := float32(0.76)
	var accentEmissive math3d.Vec3

	switch cfg.preset {
	case "classical":
		stoneRough = 0.54
		metalRough = 0.34
		metalMetallic = 0.80
	case "spiral":
		stoneRough = 0.62
		metalRough = 0.24
		metalMetallic = 0.86
	case "victorian":
		stoneRough = 0.78
		metalRough = 0.36
		metalMetallic = 0.78
	case "gallery":
		stoneRough = 0.42
		glassAlpha = 0.28
		accentRough = 0.35
		accentMetallic = 0.25
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 1.4),
			Y: float32(cfg.accentColor[1] * 1.4),
			Z: float32(cfg.accentColor[2] * 1.4),
		}
	}

	stoneMat := scenemodel.Material{
		Name: "museum_stone",
		BaseColor: math3d.Vec4{
			X: float32(cfg.stoneColor[0]),
			Y: float32(cfg.stoneColor[1]),
			Z: float32(cfg.stoneColor[2]),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: stoneRough,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	metalMat := scenemodel.Material{
		Name: "museum_metal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1.0,
		},
		Metallic:  metalMetallic,
		Roughness: metalRough,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	glassMat := scenemodel.Material{
		Name: "museum_glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: glassAlpha,
		},
		Metallic:    0.06,
		Roughness:   0.05,
		IOR:         1.52,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	bannerMat := scenemodel.Material{
		Name: "museum_banner",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bannerColor[0]),
			Y: float32(cfg.bannerColor[1]),
			Z: float32(cfg.bannerColor[2]),
			W: 1.0,
		},
		Metallic:    0.0,
		Roughness:   0.78,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaOpaque,
		DoubleSided: true,
	}

	accentMat := scenemodel.Material{
		Name: "museum_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Metallic:  accentMetallic,
		Roughness: accentRough,
		Emissive:  accentEmissive,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	return stoneMat, metalMat, glassMat, bannerMat, accentMat
}

// ============================================================================
// Preset 1: pyramid (Louvre-style courtyard + central glazed glass pyramid)
// ============================================================================

func mmsmBuildPyramid(cfg mmsmNormalizedOpts, rng *mmsmRNG, buf *mmsmBuffers) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plazaH := math.Min(0.45, H*0.03)

	// Paved courtyard plinth grounded at Y=0.
	mmsmAddBox(buf.stone, -L*0.5, 0, -W*0.5, L*0.5, plazaH, W*0.5)

	// U-shaped classical stone palace wings framing the courtyard (back -Z, left -X, right +X).
	wingDepth := math.Min(W*0.24, L*0.20)
	wingWallH := H * 0.68
	roofTopH := H * 0.88
	backZ0 := -W * 0.5
	backZ1 := backZ0 + wingDepth
	leftX0 := -L * 0.5
	leftX1 := leftX0 + wingDepth
	rightX0 := L*0.5 - wingDepth
	rightX1 := L * 0.5
	sideZ1 := W * 0.36

	// Back wing mass, cornice, and mansard roof.
	mmsmAddPalaceWing(buf, leftX0, backZ0, rightX1, backZ1, plazaH, wingWallH, roofTopH, cfg.columns, "front", rng)
	// Left wing mass facing +X into the courtyard.
	mmsmAddPalaceWing(buf, leftX0, backZ1, leftX1, sideZ1, plazaH, wingWallH, roofTopH, max(2, cfg.columns/2), "right", rng)
	// Right wing mass facing -X into the courtyard.
	mmsmAddPalaceWing(buf, rightX0, backZ1, rightX1, sideZ1, plazaH, wingWallH, roofTopH, max(2, cfg.columns/2), "left", rng)

	// Central Louvre-style glazed glass entry pyramid rising to exact H.
	courtL := rightX0 - leftX1
	courtW := sideZ1 - backZ1
	pyrBase := math.Min(courtL*0.52, courtW*0.62)
	pyrCenterZ := backZ1 + courtW*0.50
	pyrBaseY := plazaH
	pyrH := H - pyrBaseY
	mmsmAddGlassPyramid(buf, 0, pyrBaseY, pyrCenterZ, pyrBase, pyrH, max(4, cfg.columns/2+2))

	// Flanking triangular/rectangular reflecting pools on left and right of the pyramid.
	poolGap := pyrBase * 0.58
	poolW := math.Max(1.2, (courtL*0.5-poolGap)*0.78)
	poolL := pyrBase * 0.85
	rimH := 0.24
	rimT := 0.28
	for _, sign := range []float64{-1, 1} {
		px := sign * (poolGap + poolW*0.5)
		x0, x1 := px-poolW*0.5, px+poolW*0.5
		z0, z1 := pyrCenterZ-poolL*0.5, pyrCenterZ+poolL*0.5
		// Four stone pool coping walls.
		mmsmAddBox(buf.stone, x0, plazaH, z0, x1, plazaH+rimH, z0+rimT)
		mmsmAddBox(buf.stone, x0, plazaH, z1-rimT, x1, plazaH+rimH, z1)
		mmsmAddBox(buf.stone, x0, plazaH, z0+rimT, x0+rimT, plazaH+rimH, z1-rimT)
		mmsmAddBox(buf.stone, x1-rimT, plazaH, z0+rimT, x1, plazaH+rimH, z1-rimT)
		// Reflective water plane using glossy glass material.
		mmsmAddQuad(buf.glass,
			mmsmVec3{x0 + rimT, plazaH + rimH*0.72, z1 - rimT},
			mmsmVec3{x1 - rimT, plazaH + rimH*0.72, z1 - rimT},
			mmsmVec3{x1 - rimT, plazaH + rimH*0.72, z0 + rimT},
			mmsmVec3{x0 + rimT, plazaH + rimH*0.72, z0 + rimT},
		)
		// Twin bronze fountain nozzles inside each reflecting pool.
		for _, nz := range []float64{-0.22, 0.22} {
			mmsmAddCylinder(buf.metal, px, plazaH+0.05, pyrCenterZ+nz*poolL, 0.08, 0.05, rimH*1.15, 8)
		}
	}

	// Hanging exhibition banners along the back palace facade.
	if cfg.banners > 0 {
		span := (rightX0 - leftX1) * 0.86
		bW := math.Min(1.6, span/float64(cfg.banners)*0.55)
		bH := (wingWallH - plazaH) * 0.44
		bTopY := plazaH + (wingWallH-plazaH)*0.78
		for i := 0; i < cfg.banners; i++ {
			t := 0.5
			if cfg.banners > 1 {
				t = float64(i) / float64(cfg.banners-1)
			}
			bx := -span*0.5 + t*span
			sway := (rng.Float64() - 0.5) * 0.08
			mmsmAddHangingBanner(buf, bx, bTopY, backZ1+0.22, bW, bH, 0, sway)
		}
	}

	// Courtyard sculpture pedestals framing the front plaza approach.
	if cfg.pedestals > 0 {
		span := L * 0.66
		frontZ := W*0.5 - math.Max(1.6, W*0.07)
		for i := 0; i < cfg.pedestals; i++ {
			t := 0.5
			if cfg.pedestals > 1 {
				t = float64(i) / float64(cfg.pedestals-1)
			}
			px := -span*0.5 + t*span
			mmsmAddCourtyardPedestal(buf, px, plazaH, frontZ, 0.95, 1.35, rng)
		}
	}
}

func mmsmAddPalaceWing(buf *mmsmBuffers, x0, z0, x1, z1, y0, wallTopY, roofTopY float64, bays int, faceDir string, rng *mmsmRNG) {
	// Main masonry volume.
	mmsmAddBox(buf.stone, x0, y0, z0, x1, wallTopY, z1)

	// Rusticated base plinth, mid stringcourse, and top projecting cornice.
	bandOverhang := 0.22
	mmsmAddBox(buf.stone, x0-bandOverhang*0.6, y0, z0-bandOverhang*0.6, x1+bandOverhang*0.6, y0+(wallTopY-y0)*0.16, z1+bandOverhang*0.6)
	midY := y0 + (wallTopY-y0)*0.50
	mmsmAddBox(buf.stone, x0-bandOverhang*0.45, midY-0.16, z0-bandOverhang*0.45, x1+bandOverhang*0.45, midY+0.16, z1+bandOverhang*0.45)
	mmsmAddBox(buf.stone, x0-bandOverhang, wallTopY-0.38, z0-bandOverhang, x1+bandOverhang, wallTopY, z1+bandOverhang)
	// Parapet balustrade rail.
	mmsmAddBox(buf.stone, x0-0.08, wallTopY, z0-0.08, x1+0.08, wallTopY+0.45, z1+0.08)

	// Sloped mansard roof in dark metal/slate with cresting ridge.
	inset := math.Min((x1-x0), (z1-z0)) * 0.22
	mmsmAddFrustumBox(buf.metal, x0-0.05, z0-0.05, x1+0.05, z1+0.05, x0+inset, z0+inset, x1-inset, z1-inset, wallTopY+0.42, roofTopY)
	mmsmAddBox(buf.accent, x0+inset, roofTopY, z0+inset, x1-inset, roofTopY+0.16, z1-inset)

	// Facade pilasters and tall arched/recessed glazed windows on the courtyard-facing side.
	if bays < 2 {
		bays = 2
	}
	pilasterW := 0.34
	pilasterD := 0.20
	winH1 := (wallTopY - y0) * 0.26
	winH2 := (wallTopY - y0) * 0.28
	y1Lo := y0 + (wallTopY-y0)*0.18
	y2Lo := midY + 0.35

	switch faceDir {
	case "front":
		span := x1 - x0 - 1.2
		for i := 0; i <= bays; i++ {
			px := x0 + 0.6 + span*float64(i)/float64(bays)
			mmsmAddBox(buf.stone, px-pilasterW*0.5, y0, z1, px+pilasterW*0.5, wallTopY-0.38, z1+pilasterD)
		}
		for i := 0; i < bays; i++ {
			wx := x0 + 0.6 + span*(float64(i)+0.5)/float64(bays)
			wW := math.Min(1.6, span/float64(bays)*0.52)
			mmsmAddFacadeWindowZ(buf, wx, y1Lo, z1+0.05, wW, winH1, 1)
			mmsmAddFacadeWindowZ(buf, wx, y2Lo, z1+0.05, wW, winH2, 1)
		}
	case "right":
		span := z1 - z0 - 1.2
		for i := 0; i <= bays; i++ {
			pz := z0 + 0.6 + span*float64(i)/float64(bays)
			mmsmAddBox(buf.stone, x1, y0, pz-pilasterW*0.5, x1+pilasterD, wallTopY-0.38, pz+pilasterW*0.5)
		}
		for i := 0; i < bays; i++ {
			wz := z0 + 0.6 + span*(float64(i)+0.5)/float64(bays)
			wW := math.Min(1.6, span/float64(bays)*0.52)
			mmsmAddFacadeWindowX(buf, x1+0.05, y1Lo, wz, wW, winH1, 1)
			mmsmAddFacadeWindowX(buf, x1+0.05, y2Lo, wz, wW, winH2, 1)
		}
	case "left":
		span := z1 - z0 - 1.2
		for i := 0; i <= bays; i++ {
			pz := z0 + 0.6 + span*float64(i)/float64(bays)
			mmsmAddBox(buf.stone, x0-pilasterD, y0, pz-pilasterW*0.5, x0, wallTopY-0.38, pz+pilasterW*0.5)
		}
		for i := 0; i < bays; i++ {
			wz := z0 + 0.6 + span*(float64(i)+0.5)/float64(bays)
			wW := math.Min(1.6, span/float64(bays)*0.52)
			mmsmAddFacadeWindowX(buf, x0-0.05, y1Lo, wz, wW, winH1, -1)
			mmsmAddFacadeWindowX(buf, x0-0.05, y2Lo, wz, wW, winH2, -1)
		}
	}
	_ = rng
}

func mmsmAddGlassPyramid(buf *mmsmBuffers, cx, baseY, cz, baseSize, height float64, divisions int) {
	half := baseSize * 0.5
	apex := mmsmVec3{cx, baseY + height, cz}
	c0 := mmsmVec3{cx - half, baseY, cz + half} // front-left
	c1 := mmsmVec3{cx + half, baseY, cz + half} // front-right
	c2 := mmsmVec3{cx + half, baseY, cz - half} // back-right
	c3 := mmsmVec3{cx - half, baseY, cz - half} // back-left

	// Perimeter structural metal base curb.
	curbT := 0.24
	curbH := 0.26
	mmsmAddBox(buf.metal, cx-half-curbT*0.5, baseY, cz+half-curbT*0.5, cx+half+curbT*0.5, baseY+curbH, cz+half+curbT*0.5)
	mmsmAddBox(buf.metal, cx-half-curbT*0.5, baseY, cz-half-curbT*0.5, cx+half+curbT*0.5, baseY+curbH, cz-half+curbT*0.5)
	mmsmAddBox(buf.metal, cx-half-curbT*0.5, baseY, cz-half, cx-half+curbT*0.5, baseY+curbH, cz+half)
	mmsmAddBox(buf.metal, cx+half-curbT*0.5, baseY, cz-half, cx+half+curbT*0.5, baseY+curbH, cz+half)

	// Four glazed triangular faces.
	faces := [][3]mmsmVec3{
		{c0, c1, apex},
		{c1, c2, apex},
		{c2, c3, apex},
		{c3, c0, apex},
	}
	for _, f := range faces {
		mmsmAddTri(buf.glass, f[0], f[1], f[2], 0, 0, 1, 0, 0.5, 1)
	}

	// Four structural corner hip struts.
	ribR := math.Max(0.06, baseSize*0.008)
	for _, corner := range []mmsmVec3{c0, c1, c2, c3} {
		mmsmAddBeam(buf.metal, corner, apex, ribR*1.35)
	}

	// Diamond / lattice steel mullions across each face.
	if divisions < 3 {
		divisions = 3
	}
	for _, f := range faces {
		a, b, top := f[0], f[1], f[2]
		for i := 1; i < divisions; i++ {
			t := float64(i) / float64(divisions)
			// Horizontal purlin.
			pL := mmsmLerp3(a, top, t)
			pR := mmsmLerp3(b, top, t)
			mmsmAddBeam(buf.metal, pL, pR, ribR*0.75)

			// Diagonal diamond mullions parallel to both sloped edges.
			bPt := mmsmLerp3(a, b, t)
			eR := mmsmLerp3(b, top, 1.0-t)
			eL := mmsmLerp3(a, top, t)
			mmsmAddBeam(buf.metal, bPt, eR, ribR*0.65)
			mmsmAddBeam(buf.metal, bPt, eL, ribR*0.65)
		}
	}

	// Recessed glazed entry portal frame on the front (+Z) face.
	portalW := baseSize * 0.24
	portalH := math.Min(height*0.32, 3.8)
	portalZ := cz + half + 0.08
	mmsmAddBox(buf.accent, cx-portalW*0.5-0.14, baseY, portalZ-0.25, cx-portalW*0.5, baseY+portalH, portalZ+0.12)
	mmsmAddBox(buf.accent, cx+portalW*0.5, baseY, portalZ-0.25, cx+portalW*0.5+0.14, baseY+portalH, portalZ+0.12)
	mmsmAddBox(buf.accent, cx-portalW*0.5-0.14, baseY+portalH, portalZ-0.25, cx+portalW*0.5+0.14, baseY+portalH+0.18, portalZ+0.16)

	// Gilded apex cap at exact Y = baseY + height.
	capH := math.Min(0.35, height*0.03)
	mmsmAddPyramid(buf.accent, cx, baseY+height-capH, cz, capH*1.1, capH)
}

// ============================================================================
// Preset 2: classical (Grand marble natural-history museum)
// ============================================================================

func mmsmBuildClassical(cfg mmsmNormalizedOpts, rng *mmsmRNG, buf *mmsmBuffers) {
	L, W, H := cfg.length, cfg.width, cfg.height
	podiumH := H * 0.14
	wallH := H * 0.54
	entabH := H * 0.09
	pedimentH := H * 0.15
	domeBaseY := podiumH + wallH + entabH
	domeTopY := H

	// Wide monumental front stair steps rising from Y=0 to podiumH.
	stairSteps := 7
	stairDepth := W * 0.22
	stairW := L * 0.72
	mainZ0 := -W * 0.5
	mainZ1 := W*0.5 - stairDepth
	podiumZ1 := mainZ1 + stairDepth*0.38
	for s := 0; s < stairSteps; s++ {
		stepY0 := podiumH * float64(s) / float64(stairSteps)
		stepY1 := podiumH * float64(s+1) / float64(stairSteps)
		frac := float64(s) / float64(stairSteps)
		sz1 := W*0.5 - frac*(W*0.5-podiumZ1)
		mmsmAddBox(buf.stone, -stairW*0.5, stepY0, podiumZ1, stairW*0.5, stepY1, sz1)
	}
	// Flanking cheek walls along the monumental staircase.
	cheekW := math.Max(0.9, L*0.04)
	for _, sign := range []float64{-1, 1} {
		cx0 := sign*(stairW*0.5) - cheekW*0.5
		if sign > 0 {
			cx0 = stairW * 0.5
		} else {
			cx0 = -stairW*0.5 - cheekW
		}
		mmsmAddBox(buf.stone, cx0, 0, podiumZ1, cx0+cheekW, podiumH*1.18, W*0.5)
	}

	// Main raised stone podium and neoclassical hall body.
	mmsmAddBox(buf.stone, -L*0.5, 0, mainZ0, L*0.5, podiumH, podiumZ1)
	bodyZ1 := mainZ1 - W*0.06
	mmsmAddBox(buf.stone, -L*0.48, podiumH, mainZ0+0.4, L*0.48, podiumH+wallH, bodyZ1)

	// Entablature frieze & cornice wrapping the building and projecting portico.
	porticoW := L * 0.68
	mmsmAddBox(buf.stone, -L*0.5, podiumH+wallH, mainZ0+0.15, L*0.5, podiumH+wallH+entabH, bodyZ1+0.35)
	mmsmAddBox(buf.stone, -porticoW*0.5-0.45, podiumH+wallH, bodyZ1, porticoW*0.5+0.45, podiumH+wallH+entabH, podiumZ1+0.25)

	// Fluted Ionic portico columns (cfg.columns).
	colCount := cfg.columns
	colSpan := porticoW - 1.8
	colZ := podiumZ1 - 0.85
	colR := math.Min(0.55, colSpan/float64(max(2, colCount))*0.24)
	colSegs := max(8, min(20, cfg.segments))
	for i := 0; i < colCount; i++ {
		t := 0.5
		if colCount > 1 {
			t = float64(i) / float64(colCount-1)
		}
		cx := -colSpan*0.5 + t*colSpan
		mmsmAddIonicColumn(buf, cx, podiumH, colZ, colR, wallH, colSegs)
	}

	// Carved triangular pediment over the portico.
	pedY := podiumH + wallH + entabH
	mmsmAddPediment(buf, 0, pedY, bodyZ1, podiumZ1+0.35, porticoW+0.9, pedimentH)

	// Tall glazed facade windows flanking the portico and along side elevations.
	winH := wallH * 0.52
	winY := podiumH + wallH*0.22
	sideWinCount := max(3, cfg.columns/2)
	for i := 0; i < sideWinCount; i++ {
		t := (float64(i) + 0.5) / float64(sideWinCount)
		wz := mainZ0 + 1.4 + t*(bodyZ1-mainZ0-2.8)
		wW := math.Min(1.9, (bodyZ1-mainZ0)/float64(sideWinCount)*0.48)
		mmsmAddFacadeWindowX(buf, -L*0.48-0.05, winY, wz, wW, winH, -1)
		mmsmAddFacadeWindowX(buf, L*0.48+0.05, winY, wz, wW, winH, 1)
	}
	// Recessed grand entrance doors behind the portico.
	doorW := math.Min(4.5, porticoW*0.24)
	mmsmAddFacadeWindowZ(buf, 0, podiumH+0.1, bodyZ1+0.05, doorW, wallH*0.62, 1)

	// Central stone drum and ribbed copper skylight dome rising to exact H.
	domeCenterZ := (mainZ0 + bodyZ1) * 0.5
	domeR := math.Min(L*0.20, (bodyZ1-mainZ0)*0.34)
	totalDomeH := domeTopY - domeBaseY
	drumH := totalDomeH * 0.28
	shellH := totalDomeH * 0.52
	lanternH := totalDomeH * 0.14
	finialH := totalDomeH * 0.06
	mmsmAddCylinder(buf.stone, 0, domeBaseY, domeCenterZ, domeR*1.04, domeR*1.02, drumH, cfg.segments)
	// Drum cornice ring.
	mmsmAddCylinder(buf.stone, 0, domeBaseY+drumH-0.25, domeCenterZ, domeR*1.10, domeR*1.10, 0.25, cfg.segments)
	// Ribbed copper dome shell.
	mmsmAddDome(buf.metal, 0, domeBaseY+drumH, domeCenterZ, domeR, shellH, cfg.segments, max(6, cfg.segments/3))
	// Glazed skylight lantern cupola on top of the dome.
	lanternR := domeR * 0.26
	lanternY := domeBaseY + drumH + shellH*0.92
	mmsmAddCylinder(buf.glass, 0, lanternY, domeCenterZ, lanternR, lanternR, lanternH, max(8, cfg.segments/2))
	// Lantern metal mullions and cap.
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		lx := math.Cos(ang) * lanternR * 1.04
		lz := domeCenterZ + math.Sin(ang)*lanternR*1.04
		mmsmAddCylinder(buf.metal, lx, lanternY, lz, 0.06, 0.06, lanternH, 6)
	}
	mmsmAddDome(buf.metal, 0, lanternY+lanternH, domeCenterZ, lanternR*1.12, finialH*0.55, max(8, cfg.segments/2), 4)
	// Gilded finial spire reaching exact H.
	mmsmAddCone(buf.accent, 0, lanternY+lanternH+finialH*0.45, domeCenterZ, lanternR*0.24, domeTopY-(lanternY+lanternH+finialH*0.45), 8)

	// Hanging exhibition banners between portico columns.
	if cfg.banners > 0 && colCount >= 2 {
		bH := wallH * 0.50
		bTopY := podiumH + wallH*0.84
		gaps := colCount - 1
		for i := 0; i < cfg.banners; i++ {
			gapIdx := i % gaps
			t := (float64(gapIdx) + 0.5) / float64(gaps)
			bx := -colSpan*0.5 + t*colSpan
			bW := math.Min(1.4, (colSpan/float64(gaps))*0.52)
			sway := (rng.Float64() - 0.5) * 0.08
			mmsmAddHangingBanner(buf, bx, bTopY, colZ+colR+0.12, bW, bH, 0, sway)
		}
	}

	// Flanking sculptural pedestals along the front plaza and stair cheeks.
	if cfg.pedestals > 0 {
		span := L * 0.84
		for i := 0; i < cfg.pedestals; i++ {
			t := 0.5
			if cfg.pedestals > 1 {
				t = float64(i) / float64(cfg.pedestals-1)
			}
			px := -span*0.5 + t*span
			pz := W*0.5 - 0.9
			if math.Abs(px) < stairW*0.5+cheekW {
				// Place outside the stair run on the front apron.
				if px < 0 {
					px = -stairW*0.5 - cheekW - 0.8 - float64(i)*0.45
				} else {
					px = stairW*0.5 + cheekW + 0.8 + float64(cfg.pedestals-1-i)*0.45
				}
				px = math.Max(-L*0.48, math.Min(L*0.48, px))
			}
			mmsmAddCourtyardPedestal(buf, px, 0, pz, 0.90, 1.40, rng)
		}
	}
}

func mmsmAddIonicColumn(buf *mmsmBuffers, cx, y0, cz, r, h float64, segs int) {
	plinthH := h * 0.06
	torusH := h * 0.04
	capH := h * 0.10
	shaftH := h - plinthH - torusH - capH

	// Square plinth base.
	mmsmAddBox(buf.stone, cx-r*1.45, y0, cz-r*1.45, cx+r*1.45, y0+plinthH, cz+r*1.45)
	// Base torus molding.
	mmsmAddCylinder(buf.stone, cx, y0+plinthH, cz, r*1.28, r*1.08, torusH, segs)
	// Slightly tapered fluted column shaft.
	mmsmAddFlutedShaft(buf.stone, cx, y0+plinthH+torusH, cz, r, r*0.88, shaftH, segs)
	// Ionic capital: echinus + scroll volute bolster + abacus.
	capY := y0 + plinthH + torusH + shaftH
	mmsmAddCylinder(buf.stone, cx, capY, cz, r*0.92, r*1.24, capH*0.55, segs)
	// Twin horizontal Ionic volute scrolls along X.
	mmsmAddBox(buf.stone, cx-r*1.55, capY+capH*0.25, cz-r*0.95, cx+r*1.55, capY+capH*0.72, cz+r*0.95)
	mmsmAddBox(buf.stone, cx-r*1.42, capY+capH*0.72, cz-r*1.38, cx+r*1.42, capY+capH, cz+r*1.38)
}

func mmsmAddFlutedShaft(sub *mmsmSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	rings := 2
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		ya := y0 + h*t0
		yb := y0 + h*t1
		ra := rBot + (rTop-rBot)*t0
		rb := rBot + (rTop-rBot)*t1
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			// Subtle sinusoidal fluting modulation around circumference.
			flute0 := 1.0 - 0.055*(0.5-0.5*math.Cos(float64(i)*2*math.Pi))
			fluteMid := 1.0 - 0.055
			if i%2 == 1 {
				flute0 = fluteMid
			}
			flute1 := 1.0
			if (i+1)%2 == 1 {
				flute1 = fluteMid
			}
			p00 := mmsmVec3{cx + math.Cos(a0)*ra*flute0, ya, cz + math.Sin(a0)*ra*flute0}
			p10 := mmsmVec3{cx + math.Cos(a1)*ra*flute1, ya, cz + math.Sin(a1)*ra*flute1}
			p11 := mmsmVec3{cx + math.Cos(a1)*rb*flute1, yb, cz + math.Sin(a1)*rb*flute1}
			p01 := mmsmVec3{cx + math.Cos(a0)*rb*flute0, yb, cz + math.Sin(a0)*rb*flute0}
			mmsmAddQuad(sub, p00, p01, p11, p10)
		}
	}
}

func mmsmAddPediment(buf *mmsmBuffers, cx, baseY, zBack, zFront, width, height float64) {
	half := width * 0.5
	// Front & back tympanum triangles.
	fL := mmsmVec3{cx - half, baseY, zFront}
	fR := mmsmVec3{cx + half, baseY, zFront}
	fT := mmsmVec3{cx, baseY + height, zFront}
	bL := mmsmVec3{cx - half, baseY, zBack}
	bR := mmsmVec3{cx + half, baseY, zBack}
	bT := mmsmVec3{cx, baseY + height, zBack}

	mmsmAddTri(buf.stone, fL, fR, fT, 0, 0, 1, 0, 0.5, 1)
	mmsmAddTri(buf.stone, bR, bL, bT, 0, 0, 1, 0, 0.5, 1)
	// Sloped raking cornice roof planes.
	mmsmAddQuad(buf.stone, fL, fT, bT, bL)
	mmsmAddQuad(buf.stone, fT, fR, bR, bT)
	// Bottom soffit.
	mmsmAddQuad(buf.stone, bL, bR, fR, fL)

	// Carved central relief medallion & corner acroteria ornaments.
	medR := math.Min(height*0.30, width*0.08)
	mmsmAddBox(buf.accent, cx-medR, baseY+height*0.24, zFront, cx+medR, baseY+height*0.24+medR*1.3, zFront+0.16)
	mmsmAddBox(buf.accent, cx-0.35, baseY+height, zFront-0.35, cx+0.35, baseY+height+0.42, zFront+0.10)
}

// ============================================================================
// Preset 3: spiral (Guggenheim-style sculptural inverted spiral rotunda)
// ============================================================================

func mmsmBuildSpiral(cfg mmsmNormalizedOpts, rng *mmsmRNG, buf *mmsmBuffers) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plazaH := math.Min(0.45, H*0.03)
	segs := cfg.segments

	// Broad plaza plinth grounded at Y=0.
	mmsmAddBox(buf.stone, -L*0.5, 0, -W*0.5, L*0.5, plazaH, W*0.5)

	// Sculptural inverted-conical expanding white-concrete spiral rotunda centered slightly left-of-center.
	rotX := -L * 0.08
	rotZ := 0.0
	maxRotR := math.Min(L*0.34, W*0.42)
	baseRotR := maxRotR * 0.62
	tiers := 4
	rotY0 := plazaH
	rotTopY := H * 0.90
	tierH := (rotTopY - rotY0) / float64(tiers)

	// Core recessed interior cylinder behind the ribbon skylights.
	mmsmAddCylinder(buf.stone, rotX, rotY0, rotZ, baseRotR*0.78, maxRotR*0.80, rotTopY-rotY0, segs)

	// Helically canted expanding concrete ribbon tiers with wraparound glass skylight bands.
	for t := 0; t < tiers; t++ {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		rBot := baseRotR + (maxRotR-baseRotR)*f0
		rTop := baseRotR + (maxRotR-baseRotR)*(f0+0.82*(f1-f0))
		yBot := rotY0 + float64(t)*tierH
		bandH := tierH * 0.72
		skylightH := tierH * 0.28

		// Sculptural white-concrete spiral parapet band with slight helical tilt.
		mmsmAddHelicalBand(buf.stone, rotX, yBot, rotZ, rBot, rTop, bandH, tierH*0.18, segs)

		// Recessed continuous wraparound glass ribbon skylight between bands.
		glassR := rTop * 0.92
		mmsmAddCylinder(buf.glass, rotX, yBot+bandH, rotZ, glassR, glassR*1.02, skylightH+0.12, segs)

		// Vertical steel mullions around the ribbon skylight.
		mullions := max(6, cfg.columns)
		for m := 0; m < mullions; m++ {
			ang := 2 * math.Pi * float64(m) / float64(mullions)
			mx := rotX + math.Cos(ang)*glassR*1.01
			mz := rotZ + math.Sin(ang)*glassR*1.01
			mmsmAddCylinder(buf.metal, mx, yBot+bandH, mz, 0.06, 0.06, skylightH+0.12, 6)
		}
	}

	// Top circular parapet rim and glazed circular oculus skylight dome reaching exact H.
	oculusR := maxRotR * 0.78
	mmsmAddHollowRing(buf.stone, rotX, rotTopY-0.35, rotZ, oculusR, maxRotR*1.02, 0.65, segs)
	oculusH := H - rotTopY
	mmsmAddDome(buf.glass, rotX, rotTopY, rotZ, oculusR, oculusH, segs, max(5, segs/4))

	// Radial structural steel oculus ribs converging on the crown ring.
	ribCount := max(6, cfg.columns)
	for i := 0; i < ribCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(ribCount)
		p0 := mmsmVec3{rotX + math.Cos(ang)*oculusR, rotTopY + 0.04, rotZ + math.Sin(ang)*oculusR}
		pMid := mmsmVec3{rotX + math.Cos(ang)*oculusR*0.5, rotTopY + oculusH*0.86, rotZ + math.Sin(ang)*oculusR*0.5}
		pTop := mmsmVec3{rotX, H - 0.06, rotZ}
		mmsmAddBeam(buf.metal, p0, pMid, 0.08)
		mmsmAddBeam(buf.metal, pMid, pTop, 0.08)
	}
	// Accent crown ring at the oculus apex.
	mmsmAddCylinder(buf.accent, rotX, H-0.16, rotZ, oculusR*0.12, oculusR*0.10, 0.16, max(8, segs/2))

	// Low modernist rectangular gallery annex wing on +X side with glazed entrance vestibule.
	annexX0 := rotX + baseRotR*0.65
	annexX1 := L * 0.48
	if annexX1-annexX0 > 2.5 {
		annexH := H * 0.44
		annexZ0 := -W * 0.34
		annexZ1 := W * 0.24
		mmsmAddBox(buf.stone, annexX0, plazaH, annexZ0, annexX1, plazaH+annexH, annexZ1)
		// Cantilevered entrance canopy & glass curtain vestibule.
		canopyY := plazaH + annexH*0.52
		mmsmAddBox(buf.metal, annexX0+0.6, canopyY, annexZ1, annexX1-0.6, canopyY+0.28, annexZ1+W*0.14)
		mmsmAddBox(buf.accent, annexX0+0.6, canopyY+0.28, annexZ1+W*0.14-0.16, annexX1-0.6, canopyY+0.44, annexZ1+W*0.14)
		mmsmAddFacadeWindowZ(buf, (annexX0+annexX1)*0.5, plazaH+0.1, annexZ1+0.04, (annexX1-annexX0)*0.72, annexH*0.48, 1)
	}

	// Exhibition banners along the annex facade / plaza pylons.
	if cfg.banners > 0 {
		bW := 1.15
		bH := H * 0.28
		bTopY := plazaH + bH + 0.65
		for i := 0; i < cfg.banners; i++ {
			ang := -0.45 + 0.90*float64(i)/float64(max(1, cfg.banners-1))
			px := rotX + math.Cos(ang)*(maxRotR+1.2)
			pz := rotZ + math.Sin(ang)*(maxRotR+1.2)
			px = math.Max(-L*0.46, math.Min(L*0.46, px))
			pz = math.Max(-W*0.46, math.Min(W*0.46, pz))
			mmsmAddCylinder(buf.metal, px, plazaH, pz, 0.06, 0.06, bTopY-plazaH+0.25, 8)
			sway := (rng.Float64() - 0.5) * 0.08
			mmsmAddHangingBanner(buf, px, bTopY, pz+0.12, bW, bH, 0, sway)
		}
	}

	// Modernist sculpture pedestals on the front plaza.
	if cfg.pedestals > 0 {
		span := L * 0.68
		frontZ := W*0.5 - math.Max(1.4, W*0.07)
		for i := 0; i < cfg.pedestals; i++ {
			t := 0.5
			if cfg.pedestals > 1 {
				t = float64(i) / float64(cfg.pedestals-1)
			}
			px := -span*0.5 + t*span
			mmsmAddCourtyardPedestal(buf, px, plazaH, frontZ, 0.90, 1.30, rng)
		}
	}
}

func mmsmAddHelicalBand(sub *mmsmSubmesh, cx, y0, cz, rBot, rTop, h, helicalRise float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	for i := 0; i < segs; i++ {
		f0 := float64(i) / float64(segs)
		f1 := float64(i+1) / float64(segs)
		a0 := 2 * math.Pi * f0
		a1 := 2 * math.Pi * f1
		// Smooth continuous wave so the seam joins cleanly without an open tear.
		rise0 := helicalRise * 0.5 * (1.0 - math.Cos(a0))
		rise1 := helicalRise * 0.5 * (1.0 - math.Cos(a1))

		p00 := mmsmVec3{cx + math.Cos(a0)*rBot, y0 + rise0, cz + math.Sin(a0)*rBot}
		p10 := mmsmVec3{cx + math.Cos(a1)*rBot, y0 + rise1, cz + math.Sin(a1)*rBot}
		p11 := mmsmVec3{cx + math.Cos(a1)*rTop, y0 + h + rise1, cz + math.Sin(a1)*rTop}
		p01 := mmsmVec3{cx + math.Cos(a0)*rTop, y0 + h + rise0, cz + math.Sin(a0)*rTop}
		// Outer cantilevered surface.
		mmsmAddQuad(sub, p00, p01, p11, p10)

		// Top ledge returning inward.
		inR := rTop * 0.88
		t0 := mmsmVec3{cx + math.Cos(a0)*inR, y0 + h + rise0, cz + math.Sin(a0)*inR}
		t1 := mmsmVec3{cx + math.Cos(a1)*inR, y0 + h + rise1, cz + math.Sin(a1)*inR}
		mmsmAddQuad(sub, p01, t0, t1, p11)

		// Bottom soffit returning inward.
		inB := rBot * 0.86
		b0 := mmsmVec3{cx + math.Cos(a0)*inB, y0 + rise0, cz + math.Sin(a0)*inB}
		b1 := mmsmVec3{cx + math.Cos(a1)*inB, y0 + rise1, cz + math.Sin(a1)*inB}
		mmsmAddQuad(sub, b0, p00, p10, b1)
	}
}

// ============================================================================
// Preset 4: victorian (Ornate terracotta exhibition palace + vaulted glass roof)
// ============================================================================

func mmsmBuildVictorian(cfg mmsmNormalizedOpts, rng *mmsmRNG, buf *mmsmBuffers) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plinthH := H * 0.06
	wallH := H * 0.52
	vaultSpan := W * 0.56
	vaultR := math.Min(vaultSpan*0.5, H*0.28)
	vaultBaseY := plinthH + wallH

	// Stepped base plinth grounded at Y=0.
	mmsmAddBox(buf.stone, -L*0.5, 0, -W*0.5, L*0.5, plinthH, W*0.5)

	// Main ornate terracotta-and-brick exhibition palace body.
	hallZ0 := -W * 0.44
	hallZ1 := W * 0.34
	hallX0 := -L * 0.48
	hallX1 := L * 0.48
	mmsmAddBox(buf.stone, hallX0, plinthH, hallZ0, hallX1, vaultBaseY, hallZ1)

	// Horizontal terracotta belt courses & decorative cornice.
	midY := plinthH + wallH*0.50
	mmsmAddBox(buf.stone, hallX0-0.20, midY-0.16, hallZ0-0.20, hallX1+0.20, midY+0.16, hallZ1+0.20)
	mmsmAddBox(buf.stone, hallX0-0.28, vaultBaseY-0.36, hallZ0-0.28, hallX1+0.28, vaultBaseY, hallZ1+0.28)

	// Twin symmetrical entrance towers flanking the central grand arched portal.
	towerW := math.Min(L*0.14, 4.6)
	towerD := math.Min(W*0.20, 4.6)
	towerWallTop := H * 0.74
	towerRoofTop := H * 0.93
	towerGap := math.Min(L*0.18, 6.2)
	towerZ0 := hallZ1 - towerD*0.45
	towerZ1 := towerZ0 + towerD
	for _, sign := range []float64{-1, 1} {
		tx := sign * (towerGap*0.5 + towerW*0.5)
		tx0, tx1 := tx-towerW*0.5, tx+towerW*0.5
		mmsmAddBox(buf.stone, tx0, plinthH, towerZ0, tx1, towerWallTop, towerZ1)
		// Corner quoins and upper belfry cornice.
		mmsmAddBox(buf.stone, tx0-0.18, towerWallTop-0.38, towerZ0-0.18, tx1+0.18, towerWallTop, towerZ1+0.18)
		mmsmAddBox(buf.stone, tx0-0.14, midY-0.18, towerZ0-0.14, tx1+0.14, midY+0.18, towerZ1+0.14)
		// Tower arched upper gallery windows.
		mmsmAddFacadeWindowZ(buf, tx, towerWallTop-wallH*0.36, towerZ1+0.05, towerW*0.42, wallH*0.28, 1)
		mmsmAddFacadeWindowZ(buf, tx, plinthH+wallH*0.14, towerZ1+0.05, towerW*0.42, wallH*0.28, 1)
		// Steep pyramidal/hipped metal tower roof + gilded spire finial reaching exact H.
		mmsmAddPyramid(buf.metal, tx, towerWallTop, (towerZ0+towerZ1)*0.5, towerW*1.08, towerRoofTop-towerWallTop)
		mmsmAddCone(buf.accent, tx, towerRoofTop, (towerZ0+towerZ1)*0.5, towerW*0.07, H-towerRoofTop, 8)
	}

	// Central projecting grand arched entrance portico between the twin towers.
	mmsmAddBox(buf.stone, -towerGap*0.5, plinthH, hallZ1, towerGap*0.5, plinthH+wallH*0.82, towerZ1-0.25)
	mmsmAddFacadeWindowZ(buf, 0, plinthH+0.12, towerZ1-0.20, towerGap*0.54, wallH*0.58, 1)
	// Ornamental gable triangle & keystone over the central portal.
	mmsmAddPediment(buf, 0, plinthH+wallH*0.82, hallZ1, towerZ1-0.20, towerGap+0.4, wallH*0.26)

	// Central barrel-vaulted glass-and-iron conservatory roof running along X.
	vaultZ := (hallZ0 + hallZ1) * 0.5
	vaultX0 := hallX0 + 1.2
	vaultX1 := hallX1 - 1.2
	archSegs := max(8, cfg.segments/2)
	mmsmAddBarrelVault(buf.glass, vaultX0, vaultBaseY, vaultZ, vaultX1-vaultX0, vaultR, archSegs)

	// Curved structural iron arch ribs and longitudinal purlins across the glass vault.
	ribCount := max(4, cfg.columns)
	for i := 0; i <= ribCount; i++ {
		rx := vaultX0 + (vaultX1-vaultX0)*float64(i)/float64(ribCount)
		mmsmAddVaultArchRib(buf.metal, rx, vaultBaseY, vaultZ, vaultR+0.07, 0.14, archSegs)
	}
	for p := 1; p < 5; p++ {
		ang := math.Pi * float64(p) / 5.0
		py := vaultBaseY + math.Sin(ang)*(vaultR+0.06)
		pz := vaultZ + math.Cos(ang)*(vaultR+0.06)
		mmsmAddBox(buf.metal, vaultX0, py-0.06, pz-0.06, vaultX1, py+0.06, pz+0.06)
	}
	// Conservatory ridge lantern cresting.
	mmsmAddBox(buf.accent, vaultX0, vaultBaseY+vaultR+0.08, vaultZ-0.14, vaultX1, vaultBaseY+vaultR+0.34, vaultZ+0.14)

	// Facade pilasters and tall arched windows along the left/right wings of the front elevation.
	baysPerWing := max(2, cfg.columns/2)
	for _, sign := range []float64{-1, 1} {
		wingStart := sign * (towerGap*0.5 + towerW + 0.6)
		wingEnd := sign * (L*0.48 - 0.6)
		lo, hi := wingStart, wingEnd
		if lo > hi {
			lo, hi = hi, lo
		}
		if hi-lo < 1.2 {
			continue
		}
		for i := 0; i < baysPerWing; i++ {
			wx := lo + (hi-lo)*(float64(i)+0.5)/float64(baysPerWing)
			wW := math.Min(1.6, (hi-lo)/float64(baysPerWing)*0.54)
			mmsmAddFacadeWindowZ(buf, wx, plinthH+wallH*0.12, hallZ1+0.05, wW, wallH*0.32, 1)
			mmsmAddFacadeWindowZ(buf, wx, midY+0.35, hallZ1+0.05, wW, wallH*0.32, 1)
		}
	}

	// Hanging exhibition banners along the front facade.
	if cfg.banners > 0 {
		span := L * 0.78
		bW := math.Min(1.35, span/float64(cfg.banners)*0.45)
		bH := wallH * 0.42
		bTopY := plinthH + wallH*0.80
		for i := 0; i < cfg.banners; i++ {
			t := 0.5
			if cfg.banners > 1 {
				t = float64(i) / float64(cfg.banners-1)
			}
			bx := -span*0.5 + t*span
			bz := hallZ1 + 0.24
			if math.Abs(bx) < towerGap*0.5+towerW {
				bz = towerZ1 + 0.18
			}
			sway := (rng.Float64() - 0.5) * 0.08
			mmsmAddHangingBanner(buf, bx, bTopY, bz, bW, bH, 0, sway)
		}
	}

	// Courtyard pedestals along the front promenade.
	if cfg.pedestals > 0 {
		span := L * 0.72
		frontZ := W*0.5 - 1.1
		for i := 0; i < cfg.pedestals; i++ {
			t := 0.5
			if cfg.pedestals > 1 {
				t = float64(i) / float64(cfg.pedestals-1)
			}
			px := -span*0.5 + t*span
			mmsmAddCourtyardPedestal(buf, px, plinthH, frontZ, 0.85, 1.35, rng)
		}
	}
}

// ============================================================================
// Preset 5: gallery (Heist-ready interior museum display gallery room)
// ============================================================================

func mmsmBuildGallery(cfg mmsmNormalizedOpts, rng *mmsmRNG, buf *mmsmBuffers) {
	L, W, H := cfg.length, cfg.width, cfg.height
	floorH := math.Min(0.30, H*0.04)
	wallT := math.Min(0.55, math.Min(L, W)*0.03)
	ceilH := math.Min(0.75, H*0.10)
	ceilY := H - ceilH
	inX0 := -L*0.5 + wallT
	inX1 := L*0.5 - wallT
	inZ0 := -W*0.5 + wallT
	inZ1 := W*0.5 - wallT

	// Polished marble floor slab grounded at Y=0.
	mmsmAddBox(buf.stone, -L*0.5, 0, -W*0.5, L*0.5, floorH, W*0.5)

	// Three full perimeter walls (back -Z, left -X, right +X) + low entrance threshold wall on +Z
	// so the heist-ready interior gallery is cleanly inspectable and playable from the front entrance.
	mmsmAddBox(buf.stone, -L*0.5, floorH, -W*0.5, L*0.5, ceilY, inZ0)
	mmsmAddBox(buf.stone, -L*0.5, floorH, inZ0, inX0, ceilY, W*0.5)
	mmsmAddBox(buf.stone, inX1, floorH, inZ0, L*0.5, ceilY, W*0.5)
	// Front entrance piers flanking a wide grand gallery archway on +Z.
	archGap := (inX1 - inX0) * 0.46
	mmsmAddBox(buf.stone, inX0, floorH, inZ1, -archGap*0.5, ceilY, W*0.5)
	mmsmAddBox(buf.stone, archGap*0.5, floorH, inZ1, inX1, ceilY, W*0.5)
	mmsmAddBox(buf.stone, -archGap*0.5, ceilY-(ceilY-floorH)*0.22, inZ1, archGap*0.5, ceilY, W*0.5)

	// Interior baseboards, crown moldings, and structural wall pilasters (cfg.columns).
	pilCount := max(2, cfg.columns/2)
	for i := 0; i <= pilCount; i++ {
		t := float64(i) / float64(pilCount)
		px := inX0 + 0.5 + t*(inX1-inX0-1.0)
		mmsmAddBox(buf.stone, px-0.22, floorH, inZ0, px+0.22, ceilY, inZ0+0.24)
		pz := inZ0 + 0.5 + t*(inZ1-inZ0-1.0)
		mmsmAddBox(buf.stone, inX0, floorH, pz-0.22, inX0+0.24, ceilY, pz+0.22)
		mmsmAddBox(buf.stone, inX1-0.24, floorH, pz-0.22, inX1, ceilY, pz+0.22)
	}
	// Baseboard & crown cornice trim along back and side walls.
	mmsmAddBox(buf.stone, inX0, floorH, inZ0, inX1, floorH+0.32, inZ0+0.12)
	mmsmAddBox(buf.stone, inX0, ceilY-0.38, inZ0, inX1, ceilY, inZ0+0.22)

	// Coffered skylight ceiling perimeter beams reaching exact H.
	skyInsetX := (inX1 - inX0) * 0.16
	skyInsetZ := (inZ1 - inZ0) * 0.18
	skyX0, skyX1 := inX0+skyInsetX, inX1-skyInsetX
	skyZ0, skyZ1 := inZ0+skyInsetZ, inZ1-skyInsetZ
	mmsmAddBox(buf.stone, -L*0.5, ceilY, -W*0.5, L*0.5, H, skyZ0)
	mmsmAddBox(buf.stone, -L*0.5, ceilY, skyZ1, L*0.5, H, W*0.5)
	mmsmAddBox(buf.stone, -L*0.5, ceilY, skyZ0, skyX0, H, skyZ1)
	mmsmAddBox(buf.stone, skyX1, ceilY, skyZ0, L*0.5, H, skyZ1)

	// Coffered skylight glass panes + structural metal grid mullions.
	skyY := H - ceilH*0.25
	mmsmAddQuad(buf.glass,
		mmsmVec3{skyX0, skyY, skyZ1},
		mmsmVec3{skyX1, skyY, skyZ1},
		mmsmVec3{skyX1, skyY, skyZ0},
		mmsmVec3{skyX0, skyY, skyZ0},
	)
	cofferX := max(2, cfg.columns/2)
	cofferZ := 2
	for i := 0; i <= cofferX; i++ {
		bx := skyX0 + (skyX1-skyX0)*float64(i)/float64(cofferX)
		mmsmAddBox(buf.metal, bx-0.10, ceilY+0.05, skyZ0, bx+0.10, H-0.02, skyZ1)
	}
	for j := 0; j <= cofferZ; j++ {
		bz := skyZ0 + (skyZ1-skyZ0)*float64(j)/float64(cofferZ)
		mmsmAddBox(buf.metal, skyX0, ceilY+0.05, bz-0.10, skyX1, H-0.02, bz+0.10)
	}

	// Framed wall paintings along the back and side interior walls.
	paintCount := cfg.banners
	if paintCount > 0 {
		wallMidY := floorH + (ceilY-floorH)*0.48
		pH := math.Min(2.8, (ceilY-floorH)*0.38)
		pW := pH * 1.35
		// Distribute across back wall first, then left/right walls.
		backCount := max(1, (paintCount+1)/2)
		if backCount > paintCount {
			backCount = paintCount
		}
		for i := 0; i < backCount; i++ {
			t := (float64(i) + 0.5) / float64(backCount)
			px := inX0 + 1.4 + t*(inX1-inX0-2.8)
			pw := math.Min(pW, (inX1-inX0-2.8)/float64(backCount)*0.64)
			ph := pH * (0.88 + 0.20*rng.Float64())
			mmsmAddFramedPaintingZ(buf, px, wallMidY, inZ0+0.10, pw, ph)
		}
		rem := paintCount - backCount
		for i := 0; i < rem; i++ {
			side := -1.0
			idx := i / 2
			perSide := (rem + 1) / 2
			if i%2 == 1 {
				side = 1.0
				perSide = rem / 2
			}
			t := (float64(idx) + 0.5) / float64(max(1, perSide))
			pz := inZ0 + 1.6 + t*(inZ1-inZ0-3.2)
			pw := math.Min(pW, (inZ1-inZ0-3.2)/float64(max(1, perSide))*0.64)
			ph := pH * (0.88 + 0.20*rng.Float64())
			if side < 0 {
				mmsmAddFramedPaintingX(buf, inX0+0.10, wallMidY, pz, pw, ph, 1)
			} else {
				mmsmAddFramedPaintingX(buf, inX1-0.10, wallMidY, pz, pw, ph, -1)
			}
		}
	}

	// Velvet-roped glass artifact display pedestals + glowing ceiling spotlight beams.
	if cfg.pedestals > 0 {
		cols := int(math.Ceil(math.Sqrt(float64(cfg.pedestals) * (L / W))))
		if cols < 1 {
			cols = 1
		}
		rows := int(math.Ceil(float64(cfg.pedestals) / float64(cols)))
		usableL := (inX1 - inX0) * 0.72
		usableW := (inZ1 - inZ0) * 0.66
		placed := 0
		for r := 0; r < rows && placed < cfg.pedestals; r++ {
			rowCount := min(cols, cfg.pedestals-placed)
			rz := 0.0
			if rows > 1 {
				rz = -usableW*0.5 + usableW*float64(r)/float64(rows-1)
			}
			for c := 0; c < rowCount; c++ {
				rx := 0.0
				if rowCount > 1 {
					rx = -usableL*0.5 + usableL*float64(c)/float64(rowCount-1)
				}
				mmsmAddGalleryDisplayPedestal(buf, rx, floorH, rz, ceilY, cfg.segments, rng)
				placed++
			}
		}
	}

	// Central marble museum viewing bench.
	benchL := math.Min(3.4, (inX1-inX0)*0.18)
	benchZ := inZ1 - math.Max(2.2, (inZ1-inZ0)*0.14)
	mmsmAddBox(buf.stone, -benchL*0.5, floorH+0.42, benchZ-0.45, benchL*0.5, floorH+0.56, benchZ+0.45)
	mmsmAddBox(buf.stone, -benchL*0.42, floorH, benchZ-0.36, -benchL*0.30, floorH+0.42, benchZ+0.36)
	mmsmAddBox(buf.stone, benchL*0.30, floorH, benchZ-0.36, benchL*0.42, floorH+0.42, benchZ+0.36)
}

func mmsmAddGalleryDisplayPedestal(buf *mmsmBuffers, cx, floorY, cz, ceilY float64, segs int, rng *mmsmRNG) {
	pedW := 1.10
	pedH := 1.15
	caseH := 1.25
	half := pedW * 0.5

	// Marble display pedestal base with stepped plinth and illuminated top collar.
	mmsmAddBox(buf.stone, cx-half*1.12, floorY, cz-half*1.12, cx+half*1.12, floorY+0.14, cz+half*1.12)
	mmsmAddBox(buf.stone, cx-half, floorY+0.14, cz-half, cx+half, floorY+pedH-0.08, cz+half)
	mmsmAddBox(buf.accent, cx-half*1.02, floorY+pedH-0.08, cz-half*1.02, cx+half*1.02, floorY+pedH, cz+half*1.02)

	// Glass artifact vitrine case with slim metallic corner mullions.
	cHalf := half * 0.88
	cY0 := floorY + pedH
	cY1 := cY0 + caseH
	mmsmAddBox(buf.glass, cx-cHalf, cY0, cz-cHalf, cx+cHalf, cY1, cz+cHalf)
	frameR := 0.025
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := cx + sx*cHalf
			fz := cz + sz*cHalf
			mmsmAddBox(buf.metal, fx-frameR, cY0, fz-frameR, fx+frameR, cY1, fz+frameR)
		}
	}
	mmsmAddBox(buf.metal, cx-cHalf-frameR, cY1-frameR, cz-cHalf-frameR, cx+cHalf+frameR, cY1+frameR, cz+cHalf+frameR)

	// Deterministic golden/sculptural artifact inside the glass vitrine.
	artifactKind := int(rng.NextUint64() % 3)
	artY := cY0 + 0.04
	switch artifactKind {
	case 0:
		// Gilded chalice / trophy urn.
		mmsmAddCylinder(buf.accent, cx, artY, cz, 0.20, 0.08, 0.24, max(8, segs/2))
		mmsmAddCylinder(buf.accent, cx, artY+0.24, cz, 0.07, 0.24, 0.34, max(8, segs/2))
		mmsmAddCylinder(buf.accent, cx, artY+0.58, cz, 0.24, 0.16, 0.16, max(8, segs/2))
	case 1:
		// Faceted obelisk / crystal relic.
		mmsmAddPyramid(buf.accent, cx, artY, cz, 0.36, 0.82)
	default:
		// Royal crown / sculptural bust on mini-plinth.
		mmsmAddBox(buf.accent, cx-0.20, artY, cz-0.20, cx+0.20, artY+0.20, cz+0.20)
		mmsmAddCylinder(buf.accent, cx, artY+0.20, cz, 0.22, 0.26, 0.30, max(8, segs/2))
		mmsmAddDome(buf.accent, cx, artY+0.50, cz, 0.22, 0.24, max(8, segs/2), 4)
	}

	// Four brass stanchions with sagging velvet ropes forming a perimeter barrier.
	stOff := half + 0.52
	stH := 0.88
	corners := [4]mmsmVec3{
		{cx - stOff, floorY + stH*0.86, cz - stOff},
		{cx + stOff, floorY + stH*0.86, cz - stOff},
		{cx + stOff, floorY + stH*0.86, cz + stOff},
		{cx - stOff, floorY + stH*0.86, cz + stOff},
	}
	for _, c := range corners {
		mmsmAddCylinder(buf.metal, c.x, floorY, c.z, 0.14, 0.12, 0.06, 8)
		mmsmAddCylinder(buf.metal, c.x, floorY+0.06, c.z, 0.03, 0.03, stH, 8)
		mmsmAddDome(buf.metal, c.x, floorY+stH, c.z, 0.055, 0.06, 8, 3)
	}
	for i := 0; i < 4; i++ {
		a := corners[i]
		b := corners[(i+1)%4]
		mmsmAddCatenaryRope(buf.banner, a, b, 0.20, 0.028, 6)
	}

	// Ceiling spotlight fixture and glowing spotlight beam cone aimed at the pedestal.
	spotY := ceilY - 0.12
	mmsmAddCylinder(buf.metal, cx, spotY-0.26, cz, 0.10, 0.14, 0.26, 10)
	beamH := math.Max(0.8, (spotY-0.26)-cY1)
	if beamH > 0.4 {
		// Tapered emissive spotlight beam cone from ceiling fixture down to the vitrine top.
		mmsmAddOpenCone(buf.accent, cx, cY1+0.04, cz, cHalf*1.05, 0.10, beamH, max(8, segs/2))
	}
}

func mmsmAddFramedPaintingZ(buf *mmsmBuffers, cx, cy, z, w, h float64) {
	ft := 0.12
	fd := 0.10
	// Outer metallic picture frame (4 bars).
	mmsmAddBox(buf.metal, cx-w*0.5-ft, cy-h*0.5-ft, z, cx+w*0.5+ft, cy-h*0.5, z+fd)
	mmsmAddBox(buf.metal, cx-w*0.5-ft, cy+h*0.5, z, cx+w*0.5+ft, cy+h*0.5+ft, z+fd)
	mmsmAddBox(buf.metal, cx-w*0.5-ft, cy-h*0.5, z, cx-w*0.5, cy+h*0.5, z+fd)
	mmsmAddBox(buf.metal, cx+w*0.5, cy-h*0.5, z, cx+w*0.5+ft, cy+h*0.5, z+fd)
	// Canvas panel.
	mmsmAddBox(buf.banner, cx-w*0.5, cy-h*0.5, z, cx+w*0.5, cy+h*0.5, z+fd*0.45)
}

func mmsmAddFramedPaintingX(buf *mmsmBuffers, x, cy, cz, w, h, dir float64) {
	ft := 0.12
	fd := 0.10
	x0, x1 := x, x+fd
	cx0, cx1 := x, x+fd*0.45
	if dir < 0 {
		x0, x1 = x-fd, x
		cx0, cx1 = x-fd*0.45, x
	}
	mmsmAddBox(buf.metal, x0, cy-h*0.5-ft, cz-w*0.5-ft, x1, cy-h*0.5, cz+w*0.5+ft)
	mmsmAddBox(buf.metal, x0, cy+h*0.5, cz-w*0.5-ft, x1, cy+h*0.5+ft, cz+w*0.5+ft)
	mmsmAddBox(buf.metal, x0, cy-h*0.5, cz-w*0.5-ft, x1, cy+h*0.5, cz-w*0.5)
	mmsmAddBox(buf.metal, x0, cy-h*0.5, cz+w*0.5, x1, cy+h*0.5, cz+w*0.5+ft)
	mmsmAddBox(buf.banner, cx0, cy-h*0.5, cz-w*0.5, cx1, cy+h*0.5, cz+w*0.5)
}

// ============================================================================
// Shared Architectural Detail Helpers
// ============================================================================

func mmsmAddFacadeWindowZ(buf *mmsmBuffers, cx, y0, z, w, h, dir float64) {
	frameT := 0.10
	d := 0.12
	z0, z1 := z, z+d
	if dir < 0 {
		z0, z1 = z-d, z
	}
	mmsmAddBox(buf.metal, cx-w*0.5-frameT, y0, z0, cx-w*0.5, y0+h, z1)
	mmsmAddBox(buf.metal, cx+w*0.5, y0, z0, cx+w*0.5+frameT, y0+h, z1)
	mmsmAddBox(buf.metal, cx-w*0.5-frameT, y0+h-frameT, z0, cx+w*0.5+frameT, y0+h, z1)
	mmsmAddBox(buf.metal, cx-w*0.5-frameT, y0, z0, cx+w*0.5+frameT, y0+frameT, z1)
	// Center mullion.
	mmsmAddBox(buf.metal, cx-0.04, y0+frameT, z0, cx+0.04, y0+h-frameT, z1)
	mmsmAddBox(buf.metal, cx-w*0.5, y0+h*0.5-0.04, z0, cx+w*0.5, y0+h*0.5+0.04, z1)
	// Glazed pane.
	zGlass := (z0 + z1) * 0.5
	if dir >= 0 {
		mmsmAddQuad(buf.glass,
			mmsmVec3{cx - w*0.5, y0 + frameT, zGlass},
			mmsmVec3{cx + w*0.5, y0 + frameT, zGlass},
			mmsmVec3{cx + w*0.5, y0 + h - frameT, zGlass},
			mmsmVec3{cx - w*0.5, y0 + h - frameT, zGlass},
		)
	} else {
		mmsmAddQuad(buf.glass,
			mmsmVec3{cx + w*0.5, y0 + frameT, zGlass},
			mmsmVec3{cx - w*0.5, y0 + frameT, zGlass},
			mmsmVec3{cx - w*0.5, y0 + h - frameT, zGlass},
			mmsmVec3{cx + w*0.5, y0 + h - frameT, zGlass},
		)
	}
}

func mmsmAddFacadeWindowX(buf *mmsmBuffers, x, y0, cz, w, h, dir float64) {
	frameT := 0.10
	d := 0.12
	x0, x1 := x, x+d
	if dir < 0 {
		x0, x1 = x-d, x
	}
	mmsmAddBox(buf.metal, x0, y0, cz-w*0.5-frameT, x1, y0+h, cz-w*0.5)
	mmsmAddBox(buf.metal, x0, y0, cz+w*0.5, x1, y0+h, cz+w*0.5+frameT)
	mmsmAddBox(buf.metal, x0, y0+h-frameT, cz-w*0.5-frameT, x1, y0+h, cz+w*0.5+frameT)
	mmsmAddBox(buf.metal, x0, y0, cz-w*0.5-frameT, x1, y0+frameT, cz+w*0.5+frameT)
	mmsmAddBox(buf.metal, x0, y0+frameT, cz-0.04, x1, y0+h-frameT, cz+0.04)
	mmsmAddBox(buf.metal, x0, y0+h*0.5-0.04, cz-w*0.5, x1, y0+h*0.5+0.04, cz+w*0.5)
	xGlass := (x0 + x1) * 0.5
	if dir >= 0 {
		mmsmAddQuad(buf.glass,
			mmsmVec3{xGlass, y0 + frameT, cz + w*0.5},
			mmsmVec3{xGlass, y0 + frameT, cz - w*0.5},
			mmsmVec3{xGlass, y0 + h - frameT, cz - w*0.5},
			mmsmVec3{xGlass, y0 + h - frameT, cz + w*0.5},
		)
	} else {
		mmsmAddQuad(buf.glass,
			mmsmVec3{xGlass, y0 + frameT, cz - w*0.5},
			mmsmVec3{xGlass, y0 + frameT, cz + w*0.5},
			mmsmVec3{xGlass, y0 + h - frameT, cz + w*0.5},
			mmsmVec3{xGlass, y0 + h - frameT, cz - w*0.5},
		)
	}
}

func mmsmAddHangingBanner(buf *mmsmBuffers, cx, topY, cz, w, h, rotY, sway float64) {
	// Horizontal metal mounting bar at top & weighted hem bar at bottom.
	barW := w * 1.12
	mmsmAddBox(buf.metal, cx-barW*0.5, topY-0.05, cz-0.05, cx+barW*0.5, topY+0.05, cz+0.05)
	mmsmAddBox(buf.metal, cx-barW*0.48, topY-h-0.04, cz+sway-0.04, cx+barW*0.48, topY-h+0.04, cz+sway+0.04)
	// Banner cloth sheet with subtle bottom sway.
	_ = rotY
	p00 := mmsmVec3{cx - w*0.5, topY - h, cz + sway}
	p10 := mmsmVec3{cx + w*0.5, topY - h, cz + sway}
	p11 := mmsmVec3{cx + w*0.5, topY, cz}
	p01 := mmsmVec3{cx - w*0.5, topY, cz}
	mmsmAddQuad(buf.banner, p00, p10, p11, p01)
}

func mmsmAddCourtyardPedestal(buf *mmsmBuffers, cx, y0, cz, w, h float64, rng *mmsmRNG) {
	half := w * 0.5
	mmsmAddBox(buf.stone, cx-half*1.15, y0, cz-half*1.15, cx+half*1.15, y0+h*0.18, cz+half*1.15)
	mmsmAddBox(buf.stone, cx-half*0.85, y0+h*0.18, cz-half*0.85, cx+half*0.85, y0+h*0.86, cz+half*0.85)
	mmsmAddBox(buf.stone, cx-half*1.05, y0+h*0.86, cz-half*1.05, cx+half*1.05, y0+h, cz+half*1.05)
	// Sculptural accent piece atop the pedestal.
	artH := h * (0.55 + 0.20*rng.Float64())
	if rng.NextUint64()%2 == 0 {
		mmsmAddPyramid(buf.accent, cx, y0+h, cz, w*0.52, artH)
	} else {
		mmsmAddCylinder(buf.accent, cx, y0+h, cz, w*0.24, w*0.18, artH*0.55, 8)
		mmsmAddDome(buf.accent, cx, y0+h+artH*0.55, cz, w*0.26, artH*0.45, 8, 4)
	}
}

func mmsmAddBarrelVault(sub *mmsmSubmesh, x0, baseY, cz, length, radius float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	x1 := x0 + length
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		y0 := baseY + math.Sin(a0)*radius
		z0 := cz + math.Cos(a0)*radius
		y1 := baseY + math.Sin(a1)*radius
		z1 := cz + math.Cos(a1)*radius
		mmsmAddQuad(sub,
			mmsmVec3{x0, y0, z0},
			mmsmVec3{x1, y0, z0},
			mmsmVec3{x1, y1, z1},
			mmsmVec3{x0, y1, z1},
		)
	}
	// Glazed end gables at x0 and x1.
	cStart := mmsmVec3{x0, baseY, cz}
	cEnd := mmsmVec3{x1, baseY, cz}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := mmsmVec3{x0, baseY + math.Sin(a0)*radius, cz + math.Cos(a0)*radius}
		p1 := mmsmVec3{x0, baseY + math.Sin(a1)*radius, cz + math.Cos(a1)*radius}
		mmsmAddTri(sub, cStart, p0, p1, 0.5, 0, float64(i)/float64(segs), 1, float64(i+1)/float64(segs), 1)

		q0 := mmsmVec3{x1, baseY + math.Sin(a0)*radius, cz + math.Cos(a0)*radius}
		q1 := mmsmVec3{x1, baseY + math.Sin(a1)*radius, cz + math.Cos(a1)*radius}
		mmsmAddTri(sub, cEnd, q1, q0, 0.5, 0, float64(i+1)/float64(segs), 1, float64(i)/float64(segs), 1)
	}
}

func mmsmAddVaultArchRib(sub *mmsmSubmesh, x, baseY, cz, radius, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := mmsmVec3{x, baseY + math.Sin(a0)*radius, cz + math.Cos(a0)*radius}
		p1 := mmsmVec3{x, baseY + math.Sin(a1)*radius, cz + math.Cos(a1)*radius}
		mmsmAddBeam(sub, p0, p1, thickness*0.5)
	}
}

func mmsmAddCatenaryRope(sub *mmsmSubmesh, a, b mmsmVec3, sag, radius float64, steps int) {
	if steps < 2 {
		steps = 2
	}
	prev := a
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pt := mmsmLerp3(a, b, t)
		pt.y -= sag * 4.0 * t * (1.0 - t)
		mmsmAddBeam(sub, prev, pt, radius)
		prev = pt
	}
}

// ============================================================================
// Low-Level Geometry Primitives
// ============================================================================

type mmsmVec3 struct {
	x, y, z float64
}

func mmsmLerp3(a, b mmsmVec3, t float64) mmsmVec3 {
	return mmsmVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

// mmsmSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mmsmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmsmSubmesh) AddVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmsmNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func mmsmAddTri(sub *mmsmSubmesh, a, b, c mmsmVec3, ua, va, ub, vb, uc, vc float64) {
	nx, ny, nz := mmsmTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	i0 := sub.AddVertex(a.x, a.y, a.z, nx, ny, nz, ua, va)
	i1 := sub.AddVertex(b.x, b.y, b.z, nx, ny, nz, ub, vb)
	i2 := sub.AddVertex(c.x, c.y, c.z, nx, ny, nz, uc, vc)
	sub.indices = append(sub.indices, i0, i1, i2)
}

func mmsmAddQuad(sub *mmsmSubmesh, a, b, c, d mmsmVec3) {
	nx, ny, nz := mmsmTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	i0 := sub.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	i1 := sub.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	i2 := sub.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
	i3 := sub.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

func mmsmAddBox(sub *mmsmSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	// +Z front
	mmsmAddQuad(sub, mmsmVec3{x0, y0, z1}, mmsmVec3{x1, y0, z1}, mmsmVec3{x1, y1, z1}, mmsmVec3{x0, y1, z1})
	// -Z back
	mmsmAddQuad(sub, mmsmVec3{x1, y0, z0}, mmsmVec3{x0, y0, z0}, mmsmVec3{x0, y1, z0}, mmsmVec3{x1, y1, z0})
	// +X right
	mmsmAddQuad(sub, mmsmVec3{x1, y0, z1}, mmsmVec3{x1, y0, z0}, mmsmVec3{x1, y1, z0}, mmsmVec3{x1, y1, z1})
	// -X left
	mmsmAddQuad(sub, mmsmVec3{x0, y0, z0}, mmsmVec3{x0, y0, z1}, mmsmVec3{x0, y1, z1}, mmsmVec3{x0, y1, z0})
	// +Y top
	mmsmAddQuad(sub, mmsmVec3{x0, y1, z1}, mmsmVec3{x1, y1, z1}, mmsmVec3{x1, y1, z0}, mmsmVec3{x0, y1, z0})
	// -Y bottom
	mmsmAddQuad(sub, mmsmVec3{x0, y0, z0}, mmsmVec3{x1, y0, z0}, mmsmVec3{x1, y0, z1}, mmsmVec3{x0, y0, z1})
}

func mmsmAddFrustumBox(sub *mmsmSubmesh, bx0, bz0, bx1, bz1, tx0, tz0, tx1, tz1, y0, y1 float64) {
	if y1 <= y0 {
		return
	}
	// +Z
	mmsmAddQuad(sub, mmsmVec3{bx0, y0, bz1}, mmsmVec3{bx1, y0, bz1}, mmsmVec3{tx1, y1, tz1}, mmsmVec3{tx0, y1, tz1})
	// -Z
	mmsmAddQuad(sub, mmsmVec3{bx1, y0, bz0}, mmsmVec3{bx0, y0, bz0}, mmsmVec3{tx0, y1, tz0}, mmsmVec3{tx1, y1, tz0})
	// +X
	mmsmAddQuad(sub, mmsmVec3{bx1, y0, bz1}, mmsmVec3{bx1, y0, bz0}, mmsmVec3{tx1, y1, tz0}, mmsmVec3{tx1, y1, tz1})
	// -X
	mmsmAddQuad(sub, mmsmVec3{bx0, y0, bz0}, mmsmVec3{bx0, y0, bz1}, mmsmVec3{tx0, y1, tz1}, mmsmVec3{tx0, y1, tz0})
	// +Y top
	mmsmAddQuad(sub, mmsmVec3{tx0, y1, tz1}, mmsmVec3{tx1, y1, tz1}, mmsmVec3{tx1, y1, tz0}, mmsmVec3{tx0, y1, tz0})
}

func mmsmAddPyramid(sub *mmsmSubmesh, cx, y0, cz, baseW, h float64) {
	if baseW <= 0 || h <= 0 {
		return
	}
	half := baseW * 0.5
	apex := mmsmVec3{cx, y0 + h, cz}
	c0 := mmsmVec3{cx - half, y0, cz + half}
	c1 := mmsmVec3{cx + half, y0, cz + half}
	c2 := mmsmVec3{cx + half, y0, cz - half}
	c3 := mmsmVec3{cx - half, y0, cz - half}
	mmsmAddTri(sub, c0, c1, apex, 0, 0, 1, 0, 0.5, 1)
	mmsmAddTri(sub, c1, c2, apex, 0, 0, 1, 0, 0.5, 1)
	mmsmAddTri(sub, c2, c3, apex, 0, 0, 1, 0, 0.5, 1)
	mmsmAddTri(sub, c3, c0, apex, 0, 0, 1, 0, 0.5, 1)
	mmsmAddQuad(sub, c3, c2, c1, c0)
}

func mmsmAddCylinder(sub *mmsmSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int) {
	if h <= 0 || segs < 3 {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mmsmVec3{cx + c0*rBot, y0, cz + s0*rBot}
		p10 := mmsmVec3{cx + c1*rBot, y0, cz + s1*rBot}
		p11 := mmsmVec3{cx + c1*rTop, y1, cz + s1*rTop}
		p01 := mmsmVec3{cx + c0*rTop, y1, cz + s0*rTop}
		mmsmAddQuad(sub, p00, p01, p11, p10)

		if rTop > 1e-6 {
			mmsmAddTri(sub, mmsmVec3{cx, y1, cz}, p11, p01, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
		}
		if rBot > 1e-6 {
			mmsmAddTri(sub, mmsmVec3{cx, y0, cz}, p00, p10, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
		}
	}
}

func mmsmAddOpenCone(sub *mmsmSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int) {
	if h <= 0 || segs < 3 {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mmsmVec3{cx + c0*rBot, y0, cz + s0*rBot}
		p10 := mmsmVec3{cx + c1*rBot, y0, cz + s1*rBot}
		p11 := mmsmVec3{cx + c1*rTop, y1, cz + s1*rTop}
		p01 := mmsmVec3{cx + c0*rTop, y1, cz + s0*rTop}
		mmsmAddQuad(sub, p00, p01, p11, p10)
	}
}

func mmsmAddCone(sub *mmsmSubmesh, cx, y0, cz, rBot, h float64, segs int) {
	if h <= 0 || rBot <= 0 || segs < 3 {
		return
	}
	apex := mmsmVec3{cx, y0 + h, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		p0 := mmsmVec3{cx + math.Cos(a0)*rBot, y0, cz + math.Sin(a0)*rBot}
		p1 := mmsmVec3{cx + math.Cos(a1)*rBot, y0, cz + math.Sin(a1)*rBot}
		mmsmAddTri(sub, p0, apex, p1, 0, 0, 0.5, 1, 1, 0)
		mmsmAddTri(sub, mmsmVec3{cx, y0, cz}, p0, p1, 0.5, 0.5, 0, 0, 1, 0)
	}
}

func mmsmAddDome(sub *mmsmSubmesh, cx, y0, cz, radius, height float64, segs, rings int) {
	if radius <= 0 || height <= 0 || segs < 4 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		rad0 := math.Cos(phi0) * radius
		rad1 := math.Cos(phi1) * radius
		ya := y0 + math.Sin(phi0)*height
		yb := y0 + math.Sin(phi1)*height
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p00 := mmsmVec3{cx + math.Cos(a0)*rad0, ya, cz + math.Sin(a0)*rad0}
			p10 := mmsmVec3{cx + math.Cos(a1)*rad0, ya, cz + math.Sin(a1)*rad0}
			if r == rings-1 {
				apex := mmsmVec3{cx, y0 + height, cz}
				mmsmAddTri(sub, p00, apex, p10, 0, 0, 0.5, 1, 1, 0)
			} else {
				p11 := mmsmVec3{cx + math.Cos(a1)*rad1, yb, cz + math.Sin(a1)*rad1}
				p01 := mmsmVec3{cx + math.Cos(a0)*rad1, yb, cz + math.Sin(a0)*rad1}
				mmsmAddQuad(sub, p00, p01, p11, p10)
			}
		}
	}
}

func mmsmAddHollowRing(sub *mmsmSubmesh, cx, y0, cz, rIn, rOut, h float64, segs int) {
	if h <= 0 || rOut <= rIn || segs < 4 {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := mmsmVec3{cx + c0*rOut, y0, cz + s0*rOut}
		o10 := mmsmVec3{cx + c1*rOut, y0, cz + s1*rOut}
		o11 := mmsmVec3{cx + c1*rOut, y1, cz + s1*rOut}
		o01 := mmsmVec3{cx + c0*rOut, y1, cz + s0*rOut}

		i00 := mmsmVec3{cx + c0*rIn, y0, cz + s0*rIn}
		i10 := mmsmVec3{cx + c1*rIn, y0, cz + s1*rIn}
		i11 := mmsmVec3{cx + c1*rIn, y1, cz + s1*rIn}
		i01 := mmsmVec3{cx + c0*rIn, y1, cz + s0*rIn}

		mmsmAddQuad(sub, o00, o01, o11, o10)
		mmsmAddQuad(sub, i10, i11, i01, i00)
		mmsmAddQuad(sub, o01, i01, i11, o11)
		mmsmAddQuad(sub, i00, o00, o10, i10)
	}
}

func mmsmAddBeam(sub *mmsmSubmesh, a, b mmsmVec3, radius float64) {
	dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-6 || radius <= 0 {
		return
	}
	tx, ty, tz := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v) perpendicular to beam axis t.
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mmsmNormalize3(ty*upZ-tz*upY, tz*upX-tx*upZ, tx*upY-ty*upX)
	vx, vy, vz := mmsmNormalize3(ty*uz-tz*uy, tz*ux-tx*uz, tx*uy-ty*ux)

	const sides = 4
	var ringA, ringB [sides]mmsmVec3
	for i := 0; i < sides; i++ {
		ang := math.Pi*0.25 + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang)*radius, math.Sin(ang)*radius
		ox := ux*ca + vx*sa
		oy := uy*ca + vy*sa
		oz := uz*ca + vz*sa
		ringA[i] = mmsmVec3{a.x + ox, a.y + oy, a.z + oz}
		ringB[i] = mmsmVec3{b.x + ox, b.y + oy, b.z + oz}
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		mmsmAddQuad(sub, ringA[i], ringA[next], ringB[next], ringB[i])
	}
}

// ============================================================================
// Math, Color, PRNG, and Atomic I/O Helpers
// ============================================================================

func mmsmTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mmsmNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mmsmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mmsmRNG struct {
	state uint64
}

func mmsmNewRNG(seed int64) *mmsmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmsmRNG{state: s}
}

func (r *mmsmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmsmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mmsmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmsmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmsmCleanZero(v[0]), mmsmCleanZero(v[1]), mmsmCleanZero(v[2])}
}

func mmsmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmsmParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mmsmSRGBToLinear(float64(r) / 255.0),
		mmsmSRGBToLinear(float64(g) / 255.0),
		mmsmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmsmSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmsmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmuseum-*.tmp")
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
