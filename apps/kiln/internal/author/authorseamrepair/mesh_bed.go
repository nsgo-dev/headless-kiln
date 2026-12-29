package authorseamrepair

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
	mbedDefaultStyle        = "inn"
	mbedDefaultLength       = 2.0
	mbedDefaultWidth        = 1.1
	mbedDefaultPillows      = 1
	mbedDefaultFrameColor   = "#6b4423"
	mbedDefaultSheetColor   = "#e8e2d5"
	mbedDefaultBlanketColor = "#7c2d2d"
	mbedDefaultSeed         = int64(1)

	// The scifi style is a painted metal berth with a dark thermal blanket, next to its cyan lights.
	mbedSciFiFrameColor   = "#8d99a6"
	mbedSciFiSheetColor   = "#dfe6ea"
	mbedSciFiBlanketColor = "#1f5f73"

	mbedMinLength  = 0.6
	mbedMaxLength  = 8.0
	mbedMinWidth   = 0.4
	mbedMaxWidth   = 8.0
	mbedMinPillows = 0
	mbedMaxPillows = 2
)

// MeshBedOptions configures BuildMeshBed and WriteMeshBedGLB.
type MeshBedOptions struct {
	Style   string
	Length  float64
	Width   float64
	Pillows int
	Blanket bool
	// FrameColor, SheetColor and BlanketColor are #RRGGBB hex; empty uses the style's own color.
	FrameColor   string
	SheetColor   string
	BlanketColor string
	Seed         int64
}

// DefaultMeshBedOptions returns the default procedural bed generator options.
func DefaultMeshBedOptions() MeshBedOptions {
	return MeshBedOptions{
		Style:   mbedDefaultStyle,
		Length:  mbedDefaultLength,
		Width:   mbedDefaultWidth,
		Pillows: mbedDefaultPillows,
		Blanket: true,
		Seed:    mbedDefaultSeed,
	}
}

// MeshBedReport summarizes a BuildMeshBed or WriteMeshBedGLB run.
type MeshBedReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Pillows   int        `json:"pillows"`
	Blanket   bool       `json:"blanket"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbedNormalizedOpts struct {
	style        string
	length       float64
	width        float64
	pillows      int
	blanket      bool
	frameColor   [3]float64
	sheetColor   [3]float64
	blanketColor [3]float64
	seed         int64
}

func mbedNormalizeOptions(opts MeshBedOptions) (mbedNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbedDefaultStyle
	}
	switch style {
	case "inn", "canopy", "bunk", "bedroll", "scifi":
	default:
		return mbedNormalizedOpts{}, fmt.Errorf("gen mesh bed: unsupported style %q (want inn, canopy, bunk, bedroll, or scifi)", opts.Style)
	}

	if !mbedIsFinite(opts.Length) || opts.Length < mbedMinLength || opts.Length > mbedMaxLength {
		return mbedNormalizedOpts{}, fmt.Errorf("gen mesh bed: length must be in [%g, %g], got %v", mbedMinLength, mbedMaxLength, opts.Length)
	}
	if !mbedIsFinite(opts.Width) || opts.Width < mbedMinWidth || opts.Width > mbedMaxWidth {
		return mbedNormalizedOpts{}, fmt.Errorf("gen mesh bed: width must be in [%g, %g], got %v", mbedMinWidth, mbedMaxWidth, opts.Width)
	}
	if opts.Pillows < mbedMinPillows || opts.Pillows > mbedMaxPillows {
		return mbedNormalizedOpts{}, fmt.Errorf("gen mesh bed: pillows must be in [%d, %d], got %d", mbedMinPillows, mbedMaxPillows, opts.Pillows)
	}

	defFrame, defSheet, defBlanket := mbedDefaultFrameColor, mbedDefaultSheetColor, mbedDefaultBlanketColor
	if style == "scifi" {
		defFrame, defSheet, defBlanket = mbedSciFiFrameColor, mbedSciFiSheetColor, mbedSciFiBlanketColor
	}
	frameRaw := strings.TrimSpace(opts.FrameColor)
	if frameRaw == "" {
		frameRaw = defFrame
	}
	frameCol, err := mbedParseHexRGBLinear(frameRaw)
	if err != nil {
		return mbedNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	sheetRaw := strings.TrimSpace(opts.SheetColor)
	if sheetRaw == "" {
		sheetRaw = defSheet
	}
	sheetCol, err := mbedParseHexRGBLinear(sheetRaw)
	if err != nil {
		return mbedNormalizedOpts{}, diag.Usagef("-sheet-color: %v", err)
	}

	blanketRaw := strings.TrimSpace(opts.BlanketColor)
	if blanketRaw == "" {
		blanketRaw = defBlanket
	}
	blanketCol, err := mbedParseHexRGBLinear(blanketRaw)
	if err != nil {
		return mbedNormalizedOpts{}, diag.Usagef("-blanket-color: %v", err)
	}

	return mbedNormalizedOpts{
		style:        style,
		length:       opts.Length,
		width:        opts.Width,
		pillows:      opts.Pillows,
		blanket:      opts.Blanket,
		frameColor:   frameCol,
		sheetColor:   sheetCol,
		blanketColor: blanketCol,
		seed:         opts.Seed,
	}, nil
}

// BuildMeshBed constructs a deterministic multi-material procedural bed scene model
// grounded flush at Y = 0 with outward unit normals and clean UVs.
func BuildMeshBed(opts MeshBedOptions) (*scenemodel.Built, MeshBedReport, error) {
	cfg, err := mbedNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBedReport{}, err
	}

	rng := mbedNewRNG(cfg.seed)
	var bs mbedBuilderSet

	switch cfg.style {
	case "inn":
		mbedBuildInn(&bs, cfg, rng)
	case "canopy":
		mbedBuildCanopy(&bs, cfg, rng)
	case "bunk":
		mbedBuildBunk(&bs, cfg, rng)
	case "bedroll":
		mbedBuildBedroll(&bs, cfg, rng)
	case "scifi":
		mbedBuildSciFi(&bs, cfg, rng)
	}

	// Ground flush at Y = 0.
	minY := math.Inf(1)
	for _, b := range bs.All() {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		dy := float32(-minY)
		for _, b := range bs.All() {
			for i := range b.pos {
				b.pos[i].Y += dy
			}
		}
	}

	slots := mbedMaterialSlots(&bs, cfg)

	var (
		parts      []scenemodel.Part
		usedMats   []string
		totalVerts int
		totalTris  int
		bMin       = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		bMax       = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			DoubleSided: sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshBedReport{}, fmt.Errorf("gen mesh bed: style %q produced no geometry", cfg.style)
	}

	nodeName := "bed_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBedReport{}, fmt.Errorf("gen mesh bed: build scene graph: %w", err)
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

	rep := MeshBedReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Width:     cfg.width,
		Pillows:   cfg.pillows,
		Blanket:   cfg.blanket,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		BoundsMin: mbedCleanVec3(bMin),
		BoundsMax: mbedCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBedGLB generates a procedural bed mesh and writes it atomically to outPath.
func WriteMeshBedGLB(outPath string, opts MeshBedOptions) (MeshBedReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBedReport{}, errors.New("gen mesh bed: output path is required")
	}

	built, rep, err := BuildMeshBed(opts)
	if err != nil {
		return MeshBedReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBedReport{}, fmt.Errorf("gen mesh bed: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBedReport{}, fmt.Errorf("gen mesh bed: mkdir: %w", err)
	}
	if err := mbedWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBedReport{}, fmt.Errorf("gen mesh bed: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Material slots
// -----------------------------------------------------------------------------

type mbedMatSlot struct {
	name        string
	builder     *mbedMeshBuilder
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	doubleSided bool
}

func mbedMaterialSlots(bs *mbedBuilderSet, cfg mbedNormalizedOpts) []mbedMatSlot {
	frameRough := float32(0.68)
	frameMetal := float32(0.04)
	accentColor := math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1.0}
	accentRough := float32(0.45)
	accentMetal := float32(0.75)

	switch cfg.style {
	case "canopy":
		// Brass finials and trim accents.
		accentColor = math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.22, W: 1.0}
		accentRough = 0.30
		accentMetal = 0.85
	case "bedroll":
		// Matte ground mat and leather straps.
		frameRough = 0.86
		frameMetal = 0.02
		accentColor = math3d.Vec4{X: 0.20, Y: 0.11, Z: 0.06, W: 1.0}
		accentRough = 0.72
		accentMetal = 0.05
	case "scifi":
		// Metallic alloy hull frame and dark rubberized trim.
		frameRough = 0.34
		frameMetal = 0.72
		accentColor = math3d.Vec4{X: 0.10, Y: 0.12, Z: 0.15, W: 1.0}
		accentRough = 0.50
		accentMetal = 0.35
	}

	return []mbedMatSlot{
		{
			name:      "bed_frame",
			builder:   &bs.frame,
			color:     math3d.Vec4{X: float32(cfg.frameColor[0]), Y: float32(cfg.frameColor[1]), Z: float32(cfg.frameColor[2]), W: 1.0},
			roughness: frameRough,
			metallic:  frameMetal,
		},
		{
			name:      "bed_sheet",
			builder:   &bs.sheet,
			color:     math3d.Vec4{X: float32(cfg.sheetColor[0]), Y: float32(cfg.sheetColor[1]), Z: float32(cfg.sheetColor[2]), W: 1.0},
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "bed_blanket",
			builder:   &bs.blanket,
			color:     math3d.Vec4{X: float32(cfg.blanketColor[0]), Y: float32(cfg.blanketColor[1]), Z: float32(cfg.blanketColor[2]), W: 1.0},
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "bed_accent",
			builder:   &bs.accent,
			color:     accentColor,
			roughness: accentRough,
			metallic:  accentMetal,
		},
		{
			name:      "bed_status_emissive",
			builder:   &bs.emissive,
			color:     math3d.Vec4{X: 0.08, Y: 0.78, Z: 0.95, W: 1.0},
			roughness: 0.20,
			metallic:  0.10,
			emissive:  math3d.Vec3{X: 0.12, Y: 0.82, Z: 0.98},
		},
	}
}

// -----------------------------------------------------------------------------
// Style 1: inn (medieval RPG wooden plank bed)
// -----------------------------------------------------------------------------

func mbedBuildInn(bs *mbedBuilderSet, cfg mbedNormalizedOpts, rng *mbedRNG) {
	w, l := cfg.width, cfg.length
	hw, hl := w*0.5, l*0.5

	postW := mbedClamp(math.Min(w, l)*0.07, 0.055, 0.095)
	railH := 0.14
	railY0 := 0.24
	railY1 := railY0 + railH
	headH := 1.02
	footH := 0.62

	// Four corner timber posts resting flush on Y = 0.
	for _, sx := range [2]float64{-1, 1} {
		px0 := sx*(hw-postW*0.5) - postW*0.5
		px1 := px0 + postW
		// Headboard posts (-Z).
		bs.frame.AddBox(px0, 0, -hl, px1, headH, -hl+postW)
		// Footboard posts (+Z).
		bs.frame.AddBox(px0, 0, hl-postW, px1, footH, hl)
		// Subtle chamfered cap finials on each post.
		bs.frame.AddBox(px0-0.008, headH, -hl-0.008, px1+0.008, headH+0.03, -hl+postW+0.008)
		bs.frame.AddBox(px0-0.008, footH, hl-postW-0.008, px1+0.008, footH+0.025, hl+0.008)
	}

	// Side rails connecting head and foot posts.
	railT := postW * 0.48
	bs.frame.AddBox(-hw+postW*0.18, railY0, -hl+postW, -hw+postW*0.18+railT, railY1, hl-postW)
	bs.frame.AddBox(hw-postW*0.18-railT, railY0, -hl+postW, hw-postW*0.18, railY1, hl-postW)

	// Headboard crossbeams and vertical rustic planks.
	hbZ0 := -hl + postW*0.25
	hbZ1 := -hl + postW*0.75
	bs.frame.AddBox(-hw+postW, railY0, hbZ0, hw-postW, railY0+0.07, hbZ1)
	bs.frame.AddBox(-hw+postW, headH-0.11, hbZ0-0.006, hw-postW, headH-0.03, hbZ1+0.006)
	innerW := w - 2*postW
	planks := int(math.Max(3, math.Round(innerW/0.18)))
	gap := 0.012
	plankW := (innerW - float64(planks+1)*gap) / float64(planks)
	for i := 0; i < planks; i++ {
		x0 := -hw + postW + gap + float64(i)*(plankW+gap)
		x1 := x0 + plankW
		bs.frame.AddBox(x0, railY0+0.07, hbZ0+0.005, x1, headH-0.11, hbZ1-0.005)
	}

	// Footboard lower & upper rails + inset panel.
	fbZ0 := hl - postW*0.75
	fbZ1 := hl - postW*0.25
	bs.frame.AddBox(-hw+postW, railY0, fbZ0, hw-postW, railY0+0.07, fbZ1)
	bs.frame.AddBox(-hw+postW, footH-0.09, fbZ0-0.005, hw-postW, footH-0.02, fbZ1+0.005)
	bs.frame.AddBox(-hw+postW+0.02, railY0+0.07, fbZ0+0.008, hw-postW-0.02, footH-0.09, fbZ1-0.008)

	// Transverse wooden mattress support slats.
	slatCount := 6
	slatZStart := -hl + postW + 0.08
	slatZEnd := hl - postW - 0.08
	for i := 0; i < slatCount; i++ {
		t := float64(i) / float64(slatCount-1)
		sz := slatZStart + t*(slatZEnd-slatZStart)
		bs.frame.AddBox(-hw+postW*0.5, railY0+0.03, sz-0.04, hw-postW*0.5, railY0+0.06, sz+0.04)
	}

	// Iron corner bracket accents on outer rails.
	for _, sx := range [2]float64{-1, 1} {
		bx0 := sx*(hw-0.006) - 0.008
		bx1 := bx0 + 0.016
		bs.accent.AddBox(bx0, railY0+0.02, -hl+postW-0.02, bx1, railY1-0.02, -hl+postW+0.06)
		bs.accent.AddBox(bx0, railY0+0.02, hl-postW-0.06, bx1, railY1-0.02, hl-postW+0.02)
	}

	// Rounded mattress, folded blanket, and plump pillows.
	matW := w - 2*railT - 0.03
	matL := l - 2*postW - 0.04
	matH := 0.21
	matY0 := railY0 + 0.06
	mbedAddBedding(bs, matW, matL, matH, matY0, 0, cfg.pillows, cfg.blanket, rng)
}

// -----------------------------------------------------------------------------
// Style 2: canopy (ornate four-poster noble timber bed)
// -----------------------------------------------------------------------------

func mbedBuildCanopy(bs *mbedBuilderSet, cfg mbedNormalizedOpts, rng *mbedRNG) {
	w, l := cfg.width, cfg.length
	hw, hl := w*0.5, l*0.5

	postW := mbedClamp(math.Min(w, l)*0.075, 0.06, 0.10)
	postR := postW * 0.48
	railY0 := 0.28
	railH := 0.15
	railY1 := railY0 + railH
	headH := 1.15
	footH := 0.64
	canopyH := mbedClamp(l*1.08, 1.95, 2.35)

	// Four tall corner columns with square plinth bases, turned shafts, and brass finials.
	for _, sx := range [2]float64{-1, 1} {
		for _, sz := range [2]float64{-1, 1} {
			cx := sx * (hw - postW*0.5)
			cz := sz * (hl - postW*0.5)
			// Square plinth base from Y=0 to railY1+0.12.
			bs.frame.AddBox(cx-postW*0.5, 0, cz-postW*0.5, cx+postW*0.5, railY1+0.10, cz+postW*0.5)
			// Turned cylindrical column rising to canopy frame.
			bs.frame.AddCylinder([3]float64{cx, railY1 + 0.10, cz}, [3]float64{cx, canopyH - 0.10, cz}, postR, postR*0.86, 12, true, true)
			// Upper capital block.
			bs.frame.AddBox(cx-postW*0.54, canopyH-0.10, cz-postW*0.54, cx+postW*0.54, canopyH, cz+postW*0.54)
			// Decorative brass collar & finial ball.
			bs.accent.AddCylinder([3]float64{cx, railY1 + 0.09, cz}, [3]float64{cx, railY1 + 0.14, cz}, postR*1.08, postR*1.08, 12, true, true)
			bs.accent.AddCylinder([3]float64{cx, canopyH, cz}, [3]float64{cx, canopyH + 0.09, cz}, postR*0.65, postR*0.18, 10, true, true)
		}
	}

	// Lower bed frame rails.
	railT := postW * 0.50
	bs.frame.AddBox(-hw+postW*0.2, railY0, -hl+postW, -hw+postW*0.2+railT, railY1, hl-postW)
	bs.frame.AddBox(hw-postW*0.2-railT, railY0, -hl+postW, hw-postW*0.2, railY1, hl-postW)
	bs.frame.AddBox(-hw+postW, railY0, -hl+postW*0.25, hw-postW, railY1, -hl+postW*0.75)
	bs.frame.AddBox(-hw+postW, railY0, hl-postW*0.75, hw-postW, railY1, hl-postW*0.25)

	// Ornate stepped headboard and footboard panels.
	hbZ0 := -hl + postW*0.28
	hbZ1 := -hl + postW*0.72
	bs.frame.AddBox(-hw+postW, railY1, hbZ0, hw-postW, headH-0.08, hbZ1)
	bs.frame.AddBox(-hw+postW*0.85, headH-0.08, hbZ0-0.015, hw-postW*0.85, headH, hbZ1+0.015)
	bs.accent.AddBox(-hw+postW+0.07, railY1+0.08, hbZ1, hw-postW-0.07, headH-0.16, hbZ1+0.012)

	fbZ0 := hl - postW*0.72
	fbZ1 := hl - postW*0.28
	bs.frame.AddBox(-hw+postW, railY1, fbZ0, hw-postW, footH-0.05, fbZ1)
	bs.frame.AddBox(-hw+postW*0.9, footH-0.05, fbZ0-0.012, hw-postW*0.9, footH, fbZ1+0.012)

	// Top canopy perimeter beams and cross-brace.
	beamH := 0.08
	beamT := postW * 0.55
	bs.frame.AddBox(-hw+postW*0.22, canopyH-beamH, -hl+postW, -hw+postW*0.22+beamT, canopyH, hl-postW)
	bs.frame.AddBox(hw-postW*0.22-beamT, canopyH-beamH, -hl+postW, hw-postW*0.22, canopyH, hl-postW)
	bs.frame.AddBox(-hw+postW, canopyH-beamH, -hl+postW*0.22, hw-postW, canopyH, -hl+postW*0.22+beamT)
	bs.frame.AddBox(-hw+postW, canopyH-beamH, hl-postW*0.22-beamT, hw-postW, canopyH, hl-postW*0.22)
	bs.frame.AddBox(-hw+postW, canopyH-beamH*0.75, -0.025, hw-postW, canopyH-beamH*0.2, 0.025)

	// Draped fabric canopy cornice valances around all four upper edges + corner curtains.
	valanceDrop := 0.20
	valanceT := 0.022
	mbedAddValance(&bs.blanket, -hw+postW*0.15, hw-postW*0.15, hl-postW*0.18, canopyH-0.02, valanceDrop, valanceT, true, rng)
	mbedAddValance(&bs.blanket, -hw+postW*0.15, hw-postW*0.15, -hl+postW*0.18, canopyH-0.02, valanceDrop, valanceT, true, rng)
	mbedAddValance(&bs.blanket, -hl+postW*0.15, hl-postW*0.15, -hw+postW*0.18, canopyH-0.02, valanceDrop, valanceT, false, rng)
	mbedAddValance(&bs.blanket, -hl+postW*0.15, hl-postW*0.15, hw-postW*0.18, canopyH-0.02, valanceDrop, valanceT, false, rng)

	// Corner draped tie-back fabric curtains hugging each column.
	for _, sx := range [2]float64{-1, 1} {
		for _, sz := range [2]float64{-1, 1} {
			cx := sx * (hw - postW*1.15)
			cz := sz * (hl - postW*1.15)
			bs.blanket.AddCylinder([3]float64{cx, railY1 + 0.04, cz}, [3]float64{cx, canopyH - 0.08, cz}, 0.042, 0.060, 10, true, true)
			// Brass tie-back ring at mid-height.
			bs.accent.AddCylinder([3]float64{cx, railY1 + 0.52, cz}, [3]float64{cx, railY1 + 0.56, cz}, 0.052, 0.052, 10, true, true)
		}
	}

	// Support deck + plush mattress, blanket, and pillows.
	bs.frame.AddBox(-hw+postW*0.6, railY0+0.03, -hl+postW, hw-postW*0.6, railY0+0.07, hl-postW)
	matW := w - 2*railT - 0.03
	matL := l - 2*postW - 0.04
	matH := 0.24
	mbedAddBedding(bs, matW, matL, matH, railY0+0.07, 0, cfg.pillows, cfg.blanket, rng)
}

// -----------------------------------------------------------------------------
// Style 3: bunk (military / barracks double-decker bunk bed)
// -----------------------------------------------------------------------------

func mbedBuildBunk(bs *mbedBuilderSet, cfg mbedNormalizedOpts, rng *mbedRNG) {
	w, l := cfg.width, cfg.length
	hw, hl := w*0.5, l*0.5

	postW := mbedClamp(math.Min(w, l)*0.068, 0.055, 0.09)
	railT := postW * 0.50
	railH := 0.12
	lowerY0 := 0.24
	upperY0 := 1.24
	totalH := 1.88

	// Four full-height corner posts resting flush on Y = 0.
	for _, sx := range [2]float64{-1, 1} {
		for _, sz := range [2]float64{-1, 1} {
			cx := sx * (hw - postW*0.5)
			cz := sz * (hl - postW*0.5)
			bs.frame.AddBox(cx-postW*0.5, 0, cz-postW*0.5, cx+postW*0.5, totalH, cz+postW*0.5)
			bs.accent.AddBox(cx-postW*0.54, totalH, cz-postW*0.54, cx+postW*0.54, totalH+0.02, cz+postW*0.54)
		}
	}

	// Lower and upper bed frames + support decks + head/foot crossbars.
	for _, y0 := range [2]float64{lowerY0, upperY0} {
		y1 := y0 + railH
		bs.frame.AddBox(-hw+postW*0.2, y0, -hl+postW, -hw+postW*0.2+railT, y1, hl-postW)
		bs.frame.AddBox(hw-postW*0.2-railT, y0, -hl+postW, hw-postW*0.2, y1, hl-postW)
		bs.frame.AddBox(-hw+postW, y0, -hl+postW*0.25, hw-postW, y1, -hl+postW*0.75)
		bs.frame.AddBox(-hw+postW, y0, hl-postW*0.75, hw-postW, y1, hl-postW*0.25)
		// Slat platform.
		bs.frame.AddBox(-hw+postW*0.6, y0+0.02, -hl+postW, hw-postW*0.6, y0+0.055, hl-postW)
		// Headboard and footboard crossbars above each mattress.
		bs.frame.AddBox(-hw+postW, y1+0.18, -hl+postW*0.32, hw-postW, y1+0.25, -hl+postW*0.68)
		bs.frame.AddBox(-hw+postW, y1+0.34, -hl+postW*0.32, hw-postW, y1+0.41, -hl+postW*0.68)
		bs.frame.AddBox(-hw+postW, y1+0.18, hl-postW*0.68, hw-postW, y1+0.25, hl-postW*0.32)
	}

	// Upper bunk safety guard rails (full rail on -X back side, partial rail on +X ladder side).
	guardY1 := upperY0 + railH + 0.30
	guardY2 := upperY0 + railH + 0.44
	// Back side (-X) full length.
	bs.frame.AddBox(-hw+postW*0.25, guardY1, -hl+postW, -hw+postW*0.25+0.032, guardY1+0.05, hl-postW)
	bs.frame.AddBox(-hw+postW*0.25, guardY2, -hl+postW, -hw+postW*0.25+0.032, guardY2+0.05, hl-postW)
	// Front side (+X) leaves a climbing opening near the foot (+Z).
	ladderOpenZ := hl - postW - 0.46
	if ladderOpenZ < -hl+postW+0.4 {
		ladderOpenZ = 0
	}
	bs.frame.AddBox(hw-postW*0.25-0.032, guardY1, -hl+postW, hw-postW*0.25, guardY1+0.05, ladderOpenZ)
	bs.frame.AddBox(hw-postW*0.25-0.032, guardY2, -hl+postW, hw-postW*0.25, guardY2+0.05, ladderOpenZ)
	// Vertical stanchion at the guard rail end.
	bs.frame.AddBox(hw-postW*0.25-0.036, upperY0+railH, ladderOpenZ-0.035, hw-postW*0.25, guardY2+0.05, ladderOpenZ)

	// Integrated climbing ladder on the +X side near the foot (+Z).
	ladX := hw + 0.035
	ladZ0 := ladderOpenZ + 0.04
	ladZ1 := hl - postW - 0.04
	if ladZ1-ladZ0 < 0.26 {
		ladZ0 = hl - postW - 0.34
		ladZ1 = hl - postW - 0.04
	}
	ladTopY := upperY0 + railH + 0.14
	// Two vertical ladder stiles grounded at Y = 0.
	bs.accent.AddBox(ladX-0.018, 0, ladZ0-0.018, ladX+0.018, ladTopY, ladZ0+0.018)
	bs.accent.AddBox(ladX-0.018, 0, ladZ1-0.018, ladX+0.018, ladTopY, ladZ1+0.018)
	// Top mounting hooks tying ladder to upper rail.
	bs.accent.AddBox(hw-postW*0.3, upperY0+0.04, ladZ0-0.018, ladX+0.018, upperY0+0.09, ladZ0+0.018)
	bs.accent.AddBox(hw-postW*0.3, upperY0+0.04, ladZ1-0.018, ladX+0.018, upperY0+0.09, ladZ1+0.018)
	// Five cylindrical climbing rungs.
	rungs := 5
	for i := 0; i < rungs; i++ {
		ry := 0.26 + float64(i)*((ladTopY-0.36)/float64(rungs-1))
		bs.accent.AddCylinder([3]float64{ladX, ry, ladZ0}, [3]float64{ladX, ry, ladZ1}, 0.015, 0.015, 8, true, true)
	}

	// Lower and upper mattresses, blankets, and pillows.
	matW := w - 2*railT - 0.03
	matL := l - 2*postW - 0.04
	matH := 0.18
	mbedAddBedding(bs, matW, matL, matH, lowerY0+0.055, 0, cfg.pillows, cfg.blanket, rng)
	mbedAddBedding(bs, matW, matL, matH, upperY0+0.055, 0, cfg.pillows, cfg.blanket, rng)
}

// -----------------------------------------------------------------------------
// Style 4: bedroll (survival / campground sleeping bag & ground mat)
// -----------------------------------------------------------------------------

func mbedBuildBedroll(bs *mbedBuilderSet, cfg mbedNormalizedOpts, rng *mbedRNG) {
	w, l := cfg.width, cfg.length
	hl := l * 0.5

	// Ground mat resting flush on Y = 0.
	matH := 0.035
	bs.frame.addRoundedBox(0, matH*0.5, 0, w, matH, l, 0.015, 5, 0.002, rng)

	// Quilted sleeping bag body resting on the ground mat.
	bagW := w * 0.88
	bagL := l * 0.90
	bagH := 0.14
	bagY0 := matH - 0.004
	// Lower insulated pad (sheet material) visible at the head collar.
	bs.sheet.addRoundedBox(0, bagY0+bagH*0.38, -bagL*0.02, bagW*0.98, bagH*0.76, bagL*0.96, 0.045, 7, 0.008, rng)

	// Upper quilted sleeping bag cover (blanket material) when blanket is enabled,
	// or a thinner unzipped liner when blanket is disabled.
	if cfg.blanket {
		coverL := bagL * 0.74
		coverCZ := bagL*0.48 - coverL*0.5
		bs.blanket.addRoundedBox(0, bagY0+bagH*0.68, coverCZ, bagW*1.02, bagH*0.66, coverL, 0.05, 8, 0.012, rng)
		// Folded-back sleeping bag collar cuff.
		cuffZ := coverCZ - coverL*0.5 + 0.06
		bs.sheet.addRoundedBox(0, bagY0+bagH*0.95, cuffZ, bagW*0.98, 0.055, 0.14, 0.022, 5, 0.004, rng)
	} else {
		// Rolled-up cover cylinder tucked at the foot end.
		rollR := 0.085
		rollZ := hl - 0.14
		bs.blanket.AddCylinder(
			[3]float64{-bagW * 0.46, matH + rollR, rollZ},
			[3]float64{bagW * 0.46, matH + rollR, rollZ},
			rollR, rollR, 12, true, true,
		)
	}

	// Rolled pillow bolster(s) at the head (-Z) end.
	bolsterR := 0.075
	bolsterY := bagY0 + bagH*0.68 + bolsterR*0.65
	bolsterZ := -hl + 0.20
	switch cfg.pillows {
	case 1:
		span := bagW * 0.74
		yaw := rng.RangeF(-0.04, 0.04)
		p0 := mbedRotY([3]float64{-span * 0.5, 0, 0}, yaw)
		p1 := mbedRotY([3]float64{span * 0.5, 0, 0}, yaw)
		bs.sheet.AddCylinder(
			[3]float64{p0[0], bolsterY, bolsterZ + p0[2]},
			[3]float64{p1[0], bolsterY, bolsterZ + p1[2]},
			bolsterR, bolsterR, 12, true, true,
		)
	case 2:
		span := bagW * 0.38
		for _, sx := range [2]float64{-1, 1} {
			cx := sx * bagW * 0.23
			yaw := rng.RangeF(-0.06, 0.06)
			p0 := mbedRotY([3]float64{-span * 0.5, 0, 0}, yaw)
			p1 := mbedRotY([3]float64{span * 0.5, 0, 0}, yaw)
			bs.sheet.AddCylinder(
				[3]float64{cx + p0[0], bolsterY, bolsterZ + p0[2]},
				[3]float64{cx + p1[0], bolsterY, bolsterZ + p1[2]},
				bolsterR*0.92, bolsterR*0.92, 12, true, true,
			)
		}
	}

	// Two leather/webbing tie-down straps across the foot end + buckles.
	for _, sx := range [2]float64{-0.28, 0.28} {
		sxPos := sx * w
		bs.accent.AddBox(sxPos-0.022, matH*0.4, hl-0.24, sxPos+0.022, bagY0+bagH*0.96, hl-0.18)
		bs.accent.AddBox(sxPos-0.028, bagY0+bagH*0.94, hl-0.23, sxPos+0.028, bagY0+bagH*1.02, hl-0.19)
	}
}

// -----------------------------------------------------------------------------
// Style 5: scifi (futuristic crew quarters / medbay berth)
// -----------------------------------------------------------------------------

func mbedBuildSciFi(bs *mbedBuilderSet, cfg mbedNormalizedOpts, rng *mbedRNG) {
	w, l := cfg.width, cfg.length
	hw, hl := w*0.5, l*0.5

	// Chamfered metallic hull plinth resting flush on Y = 0.
	baseH := 0.34
	bs.frame.AddChamferedBox(-hw, 0, -hl, hw, baseH, hl, 0.06)

	// Recessed dark rubberized toe-kick strip along left & right sides.
	bs.accent.AddBox(-hw-0.004, 0.02, -hl+0.12, -hw+0.025, 0.09, hl-0.12)
	bs.accent.AddBox(hw-0.025, 0.02, -hl+0.12, hw+0.004, 0.09, hl-0.12)

	// Raised metallic hull lip framing the contoured mattress pad.
	lipH := 0.07
	lipT := 0.055
	bs.frame.AddBox(-hw, baseH, -hl, -hw+lipT, baseH+lipH, hl)
	bs.frame.AddBox(hw-lipT, baseH, -hl, hw, baseH+lipH, hl)
	bs.frame.AddBox(-hw+lipT, baseH, hl-lipT, hw-lipT, baseH+lipH, hl)

	// Futuristic sloped headboard bulkhead console (-Z).
	hbH := 0.96
	hbT := 0.14
	bs.frame.AddChamferedBox(-hw, baseH, -hl, hw, hbH, -hl+hbT, 0.045)
	// Dark recessed control bezel on headboard face.
	bezelW := w * 0.78
	bs.accent.AddBox(-bezelW*0.5, baseH+0.28, -hl+hbT-0.01, bezelW*0.5, hbH-0.10, -hl+hbT+0.015)

	// Glowing emissive status header strip across the headboard console.
	stripW := bezelW * 0.86
	bs.emissive.AddBox(-stripW*0.5, hbH-0.21, -hl+hbT+0.005, stripW*0.5, hbH-0.145, -hl+hbT+0.026)
	// Small secondary status indicator LEDs along the side hull.
	bs.emissive.AddBox(-hw-0.006, baseH-0.09, -hl+0.18, -hw+0.006, baseH-0.06, -hl+0.34)
	bs.emissive.AddBox(hw-0.006, baseH-0.09, -hl+0.18, hw+0.006, baseH-0.06, -hl+0.34)

	// Side low-profile safety grab rails along the mid-section.
	railY := baseH + 0.17
	railZ0 := -hl + hbT + 0.14
	railZ1 := -hl + hbT + math.Min(l*0.42, 0.72)
	for _, sx := range [2]float64{-1, 1} {
		rx := sx * (hw - lipT*0.5)
		bs.accent.AddCylinder([3]float64{rx, railY, railZ0}, [3]float64{rx, railY, railZ1}, 0.016, 0.016, 10, true, true)
		bs.accent.AddCylinder([3]float64{rx, baseH + lipH, railZ0 + 0.04}, [3]float64{rx, railY, railZ0 + 0.04}, 0.014, 0.014, 8, true, true)
		bs.accent.AddCylinder([3]float64{rx, baseH + lipH, railZ1 - 0.04}, [3]float64{rx, railY, railZ1 - 0.04}, 0.014, 0.014, 8, true, true)
	}

	// Contoured mattress pad, thermal blanket, and ergonomic pillow(s).
	matW := w - 2*lipT - 0.02
	matL := l - hbT - lipT - 0.03
	matH := 0.16
	matCZ := (hbT - lipT) * 0.5
	mbedAddBedding(bs, matW, matL, matH, baseH, matCZ, cfg.pillows, cfg.blanket, rng)
}

// -----------------------------------------------------------------------------
// Shared bedding builder (mattress, folded blanket, pillows)
// -----------------------------------------------------------------------------

func mbedAddBedding(bs *mbedBuilderSet, matW, matL, matH, matY0, centerZ float64, pillows int, blanket bool, rng *mbedRNG) {
	// Rounded contoured mattress.
	bs.sheet.addRoundedBox(0, matY0+matH*0.5, centerZ, matW, matH, matL, math.Min(matH*0.36, 0.06), 7, 0.005, rng)
	matTop := matY0 + matH

	// Optional draped folded blanket covering the lower ~58% of the mattress.
	if blanket {
		blL := matL * 0.58
		blZ0 := centerZ + matL*0.5 - blL
		blZ1 := centerZ + matL*0.5 + 0.016
		blW := matW + 0.032
		blThick := 0.032
		blDrop := math.Min(matH*0.72, 0.14)
		mbedAddDrapedBlanket(&bs.blanket, -blW*0.5, blW*0.5, blZ0, blZ1, matTop-0.004, blDrop, blThick, rng)

		// Folded top cuff along the leading edge of the blanket.
		cuffL := math.Min(0.18, blL*0.24)
		bs.blanket.addRoundedBox(0, matTop+blThick+0.012, blZ0+cuffL*0.5, blW*0.98, 0.034, cuffL, 0.014, 5, 0.004, rng)
	}

	// Plump pillow(s) near the head (-Z) of the mattress.
	if pillows > 0 {
		pilD := mbedClamp(matL*0.18, 0.22, 0.38)
		pilH := 0.115
		pilZ := centerZ - matL*0.5 + pilD*0.5 + 0.07
		if pillows == 1 {
			pilW := mbedClamp(matW*0.64, 0.30, 0.74)
			dx := rng.RangeF(-0.02, 0.02)
			dz := rng.RangeF(-0.015, 0.015)
			bs.sheet.addRoundedBox(dx, matTop+pilH*0.44, pilZ+dz, pilW, pilH, pilD, 0.048, 7, 0.010, rng)
		} else {
			pilW := mbedClamp(matW*0.42, 0.22, 0.56)
			sep := matW * 0.24
			for _, sx := range [2]float64{-1, 1} {
				dx := sx*sep + rng.RangeF(-0.015, 0.015)
				dz := rng.RangeF(-0.015, 0.015)
				bs.sheet.addRoundedBox(dx, matTop+pilH*0.44, pilZ+dz, pilW, pilH, pilD, 0.046, 7, 0.010, rng)
			}
		}
	}
}

// mbedAddDrapedBlanket builds a solid draped blanket shell over the mattress top
// and overhanging down the left (-X), right (+X), and foot (+Z) edges.
func mbedAddDrapedBlanket(b *mbedMeshBuilder, x0, x1, z0, z1, topY, drop, thick float64, rng *mbedRNG) {
	cx := (x0 + x1) * 0.5
	cz := (z0 + z1) * 0.5
	sx := x1 - x0
	sz := z1 - z0

	// Top draped blanket slab with gentle organic cushion ripple.
	b.addRoundedBox(cx, topY+thick*0.5, cz, sx, thick, sz, thick*0.42, 7, 0.008, rng)

	// Left and right side overhang drapes.
	sideT := thick * 0.78
	b.addRoundedBox(x0+sideT*0.45, topY-drop*0.5+thick*0.35, cz, sideT, drop+thick*0.5, sz*0.98, sideT*0.4, 5, 0.004, rng)
	b.addRoundedBox(x1-sideT*0.45, topY-drop*0.5+thick*0.35, cz, sideT, drop+thick*0.5, sz*0.98, sideT*0.4, 5, 0.004, rng)

	// Foot (+Z) overhang drape.
	b.addRoundedBox(cx, topY-drop*0.5+thick*0.35, z1-sideT*0.45, sx*0.98, drop+thick*0.5, sideT, sideT*0.4, 5, 0.004, rng)
}

// mbedAddValance builds a gently scalloped canopy valance strip along X (alongX=true) or Z (alongX=false).
func mbedAddValance(b *mbedMeshBuilder, a0, a1, fixedCoord, topY, drop, thick float64, alongX bool, rng *mbedRNG) {
	segs := 10
	span := a1 - a0
	if span <= 0 {
		return
	}
	step := span / float64(segs)
	phase := rng.RangeF(0, math.Pi*2)
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		tm := 0.5 * (t0 + t1)
		scallop := 0.78 + 0.22*math.Sin(tm*math.Pi*4+phase)
		h := drop * scallop
		p0 := a0 + float64(i)*step
		p1 := p0 + step + 0.002
		if alongX {
			b.AddBox(p0, topY-h, fixedCoord-thick*0.5, p1, topY, fixedCoord+thick*0.5)
		} else {
			b.AddBox(fixedCoord-thick*0.5, topY-h, p0, fixedCoord+thick*0.5, topY, p1)
		}
	}
}

// -----------------------------------------------------------------------------
// Mesh builder & geometry primitives (all prefixed with mbed)
// -----------------------------------------------------------------------------

type mbedMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mbedBuilderSet struct {
	frame    mbedMeshBuilder
	sheet    mbedMeshBuilder
	blanket  mbedMeshBuilder
	accent   mbedMeshBuilder
	emissive mbedMeshBuilder
}

func (bs *mbedBuilderSet) All() []*mbedMeshBuilder {
	return []*mbedMeshBuilder{
		&bs.frame,
		&bs.sheet,
		&bs.blanket,
		&bs.accent,
		&bs.emissive,
	}
}

func (b *mbedMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	n := mbedVecNorm(mbedVecCross(mbedVecSub(p1, p0), mbedVecSub(p2, p0)))
	base := uint32(len(b.pos))
	nv := mbedToVec3(n)
	b.pos = append(b.pos, mbedToVec3(p0), mbedToVec3(p1), mbedToVec3(p2), mbedToVec3(p3))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

// addBox appends an axis-aligned box with outward unit normals and scaled planar UVs.
func (b *mbedMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-9 || dy < 1e-9 || dz < 1e-9 {
		return
	}
	// +Z front
	b.AddQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// -Z back
	b.AddQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// +X right
	b.AddQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// -X left
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// +Y top
	b.AddQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
	// -Y bottom
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
}

// addChamferedBox appends an axis-aligned box with 45-degree chamfered vertical corners.
func (b *mbedMeshBuilder) AddChamferedBox(x0, y0, z0, x1, y1, z1, bevel float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-9 || dy < 1e-9 || dz < 1e-9 {
		return
	}
	c := mbedClamp(bevel, 0, math.Min(dx, dz)*0.35)
	if c < 1e-5 {
		b.AddBox(x0, y0, z0, x1, y1, z1)
		return
	}

	// Octagonal footprint in XZ, CCW when viewed from +Y.
	ring := [8][2]float64{
		{x0 + c, z1},
		{x1 - c, z1},
		{x1, z1 - c},
		{x1, z0 + c},
		{x1 - c, z0},
		{x0 + c, z0},
		{x0, z0 + c},
		{x0, z1 - c},
	}

	// Side faces.
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		a := ring[i]
		cPt := ring[j]
		segLen := math.Hypot(cPt[0]-a[0], cPt[1]-a[1])
		b.AddQuad(
			[3]float64{a[0], y0, a[1]},
			[3]float64{cPt[0], y0, cPt[1]},
			[3]float64{cPt[0], y1, cPt[1]},
			[3]float64{a[0], y1, a[1]},
			[2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, dy}, [2]float64{0, dy},
		)
	}

	// Top (+Y) and bottom (-Y) caps as triangle fans from center.
	cx, cz := (x0+x1)*0.5, (z0+z1)*0.5
	topCenter := uint32(len(b.pos))
	b.pos = append(b.pos, mbedToVec3([3]float64{cx, y1, cz}))
	b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < 8; i++ {
		b.pos = append(b.pos, mbedToVec3([3]float64{ring[i][0], y1, ring[i][1]}))
		b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.uv = append(b.uv, math3d.Vec2{X: float32((ring[i][0] - x0) / dx), Y: float32((ring[i][1] - z0) / dz)})
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		b.idx = append(b.idx, topCenter, topCenter+1+uint32(i), topCenter+1+uint32(j))
	}

	botCenter := uint32(len(b.pos))
	b.pos = append(b.pos, mbedToVec3([3]float64{cx, y0, cz}))
	b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < 8; i++ {
		b.pos = append(b.pos, mbedToVec3([3]float64{ring[i][0], y0, ring[i][1]}))
		b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.uv = append(b.uv, math3d.Vec2{X: float32((ring[i][0] - x0) / dx), Y: float32((ring[i][1] - z0) / dz)})
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		b.idx = append(b.idx, botCenter, botCenter+1+uint32(j), botCenter+1+uint32(i))
	}
}

// addCylinder appends a closed or open tapered cylinder from p0 to p1 with outward unit normals.
func (b *mbedMeshBuilder) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mbedVecSub(p1, p0)
	length := mbedVecLen(axis)
	if length < 1e-9 {
		return
	}
	dir := mbedVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mbedVecDot(dir, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mbedVecNorm(mbedVecCross(ref, dir))
	vAxis := mbedVecCross(dir, uAxis)

	slope := (r0 - r1) / length

	// Side surface.
	sideBase := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbedVecAdd(mbedVecScale(uAxis, ca), mbedVecScale(vAxis, sa))
		n := mbedVecNorm(mbedVecAdd(radial, mbedVecScale(dir, slope)))

		q0 := mbedVecAdd(p0, mbedVecScale(radial, r0))
		q1 := mbedVecAdd(p1, mbedVecScale(radial, r1))

		b.pos = append(b.pos, mbedToVec3(q0), mbedToVec3(q1))
		b.nrm = append(b.nrm, mbedToVec3(n), mbedToVec3(n))
		b.uv = append(b.uv,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i00 := sideBase + uint32(i*2)
		i01 := i00 + 1
		i10 := i00 + 2
		i11 := i00 + 3
		b.idx = append(b.idx, i00, i10, i11, i00, i11, i01)
	}

	if cap0 && r0 > 1e-9 {
		n0 := mbedVecScale(dir, -1)
		cIdx := uint32(len(b.pos))
		b.pos = append(b.pos, mbedToVec3(p0))
		b.nrm = append(b.nrm, mbedToVec3(n0))
		b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbedVecAdd(mbedVecScale(uAxis, ca), mbedVecScale(vAxis, sa))
			q := mbedVecAdd(p0, mbedVecScale(radial, r0))
			b.pos = append(b.pos, mbedToVec3(q))
			b.nrm = append(b.nrm, mbedToVec3(n0))
			b.uv = append(b.uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, cIdx+1+uint32(j), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-9 {
		n1 := dir
		cIdx := uint32(len(b.pos))
		b.pos = append(b.pos, mbedToVec3(p1))
		b.nrm = append(b.nrm, mbedToVec3(n1))
		b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbedVecAdd(mbedVecScale(uAxis, ca), mbedVecScale(vAxis, sa))
			q := mbedVecAdd(p1, mbedVecScale(radial, r1))
			b.pos = append(b.pos, mbedToVec3(q))
			b.nrm = append(b.nrm, mbedToVec3(n1))
			b.uv = append(b.uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.idx = append(b.idx, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(j))
		}
	}
}

// addRoundedBox appends a subdivided rounded cushion/mattress box centered at (cx, cy, cz)
// with smooth outward unit normals and subtle deterministic top-surface variation.
func (b *mbedMeshBuilder) addRoundedBox(cx, cy, cz, sx, sy, sz, radius float64, segs int, rippleAmp float64, rng *mbedRNG) {
	if sx < 1e-9 || sy < 1e-9 || sz < 1e-9 {
		return
	}
	if segs < 2 {
		segs = 2
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	r := mbedClamp(radius, 0, math.Min(hx, math.Min(hy, hz))*0.92)
	ix, iy, iz := hx-r, hy-r, hz-r

	phX := rng.RangeF(0, math.Pi*2)
	phZ := rng.RangeF(0, math.Pi*2)

	type faceSpec struct {
		origin [3]float64
		uDir   [3]float64
		vDir   [3]float64
		normal [3]float64
	}
	// Each face is parameterized by (u, v) in [-1, 1]^2 with uDir x vDir == normal (CCW outward).
	faces := [6]faceSpec{
		{origin: [3]float64{0, 0, hz}, uDir: [3]float64{hx, 0, 0}, vDir: [3]float64{0, hy, 0}, normal: [3]float64{0, 0, 1}},
		{origin: [3]float64{0, 0, -hz}, uDir: [3]float64{-hx, 0, 0}, vDir: [3]float64{0, hy, 0}, normal: [3]float64{0, 0, -1}},
		{origin: [3]float64{hx, 0, 0}, uDir: [3]float64{0, 0, -hz}, vDir: [3]float64{0, hy, 0}, normal: [3]float64{1, 0, 0}},
		{origin: [3]float64{-hx, 0, 0}, uDir: [3]float64{0, 0, hz}, vDir: [3]float64{0, hy, 0}, normal: [3]float64{-1, 0, 0}},
		{origin: [3]float64{0, hy, 0}, uDir: [3]float64{hx, 0, 0}, vDir: [3]float64{0, 0, -hz}, normal: [3]float64{0, 1, 0}},
		{origin: [3]float64{0, -hy, 0}, uDir: [3]float64{hx, 0, 0}, vDir: [3]float64{0, 0, hz}, normal: [3]float64{0, -1, 0}},
	}

	startVert := len(b.pos)
	startIdx := len(b.idx)
	stride := segs + 1

	for _, f := range faces {
		faceBase := uint32(len(b.pos))
		for iv := 0; iv <= segs; iv++ {
			fv := float64(iv) / float64(segs)
			sv := fv*2.0 - 1.0
			for iu := 0; iu <= segs; iu++ {
				fu := float64(iu) / float64(segs)
				su := fu*2.0 - 1.0

				qx := f.origin[0] + f.uDir[0]*su + f.vDir[0]*sv
				qy := f.origin[1] + f.uDir[1]*su + f.vDir[1]*sv
				qz := f.origin[2] + f.uDir[2]*su + f.vDir[2]*sv

				clx := mbedClamp(qx, -ix, ix)
				cly := mbedClamp(qy, -iy, iy)
				clz := mbedClamp(qz, -iz, iz)

				dx, dy, dz := qx-clx, qy-cly, qz-clz
				dl := math.Sqrt(dx*dx + dy*dy + dz*dz)

				var px, py, pz float64
				var nx, ny, nz float64
				if dl > 1e-12 {
					nx, ny, nz = dx/dl, dy/dl, dz/dl
					px, py, pz = clx+r*nx, cly+r*ny, clz+r*nz
				} else {
					nx, ny, nz = f.normal[0], f.normal[1], f.normal[2]
					px, py, pz = qx, qy, qz
				}

				// Subtle organic crown + seed-driven fabric ripple on upper surface.
				if rippleAmp > 0 && ny > 0 {
					ux := px / hx
					uz := pz / hz
					envelope := math.Max(0, (1.0-ux*ux)*(1.0-uz*uz)) * ny
					crown := rippleAmp * 1.4 * envelope
					wave := rippleAmp * 0.6 * envelope * math.Sin(ux*math.Pi*2.0+phX) * math.Cos(uz*math.Pi*2.0+phZ)
					py += crown + wave
				}

				b.pos = append(b.pos, math3d.Vec3{
					X: float32(cx + px),
					Y: float32(cy + py),
					Z: float32(cz + pz),
				})
				b.nrm = append(b.nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
				b.uv = append(b.uv, math3d.Vec2{X: float32(fu), Y: float32(fv)})
			}
		}

		for iv := 0; iv < segs; iv++ {
			for iu := 0; iu < segs; iu++ {
				i00 := faceBase + uint32(iv*stride+iu)
				i10 := i00 + 1
				i01 := i00 + uint32(stride)
				i11 := i01 + 1
				b.idx = append(b.idx, i00, i10, i11, i00, i11, i01)
			}
		}
	}

	// Recompute smooth outward normals across shared cube-face edges when ripple displaced vertices.
	if rippleAmp > 0 {
		type vKey struct {
			X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
		}
		quant := func(v math3d.Vec3) vKey {
			return vKey{
				X: int64(math.Round(float64(v.X) * 1e5)),
				Y: int64(math.Round(float64(v.Y) * 1e5)),
				Z: int64(math.Round(float64(v.Z) * 1e5)),
			}
		}
		accum := make(map[vKey][3]float64, len(b.pos)-startVert)
		for i := startIdx; i < len(b.idx); i += 3 {
			i0, i1, i2 := b.idx[i], b.idx[i+1], b.idx[i+2]
			p0, p1, p2 := b.pos[i0], b.pos[i1], b.pos[i2]
			e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
			fn := mbedVecCross(e1, e2)
			for _, vi := range [3]uint32{i0, i1, i2} {
				k := quant(b.pos[vi])
				cur := accum[k]
				accum[k] = [3]float64{cur[0] + fn[0], cur[1] + fn[1], cur[2] + fn[2]}
			}
		}
		for i := startVert; i < len(b.pos); i++ {
			k := quant(b.pos[i])
			if n, ok := accum[k]; ok && mbedVecLen(n) > 1e-12 {
				b.nrm[i] = mbedToVec3(mbedVecNorm(n))
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, math, color, and atomic file helpers (all prefixed mbed)
// -----------------------------------------------------------------------------

type mbedRNG struct {
	state uint64
}

func mbedNewRNG(seed int64) *mbedRNG {
	s := uint64(seed) ^ 0x4d45534842454431
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbedRNG{state: s}
}

func (r *mbedRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbedRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mbedRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mbedClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbedVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbedVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbedVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbedVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbedVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbedVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbedVecNorm(a [3]float64) [3]float64 {
	l := mbedVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbedToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func mbedRotY(p [3]float64, ang float64) [3]float64 {
	c, s := math.Cos(ang), math.Sin(ang)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func mbedIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbedCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbedCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbedCleanZero(v[0]), mbedCleanZero(v[1]), mbedCleanZero(v[2])}
}

func mbedParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbedSRGBToLinear(float64(r) / 255.0),
		mbedSRGBToLinear(float64(g) / 255.0),
		mbedSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbedSRGBToLinear(c float64) float64 {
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

func mbedWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbed-*.tmp")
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
