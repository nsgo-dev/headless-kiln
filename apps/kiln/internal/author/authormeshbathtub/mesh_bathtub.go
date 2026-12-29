package authormeshbathtub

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
	mbtbDefaultStyle  = "clawfoot"
	mbtbDefaultLength = 1.65
	mbtbDefaultWidth  = 0.78
	mbtbDefaultHeight = 0.62

	mbtbMinLength = 0.60
	mbtbMaxLength = 4.0
	mbtbMinWidth  = 0.45
	mbtbMaxWidth  = 3.0
	mbtbMinHeight = 0.30
	mbtbMaxHeight = 2.0
)

// MeshBathtubOptions configures BuildMeshBathtub and WriteMeshBathtubGLB for
// procedural Victorian clawfoot bathtubs, Japanese hinoki ofuro tubs, modern
// freestanding soaking tubs, medieval wooden stave wash tubs, and Roman
// sunken marble baths.
type MeshBathtubOptions struct {
	// Style selects the bathtub archetype:
	// clawfoot, hinoki, modern, wooden, or roman (default "clawfoot").
	Style string
	// Length is the outer tub length along X in meters (default 1.65, range [0.60, 4.0]).
	Length float64
	// Width is the outer tub width along Z in meters (default 0.78, range [0.45, 3.0]).
	Width float64
	// Height is the rim height along Y in meters (default 0.62, range [0.30, 2.0]).
	Height float64
	// Water fills the tub interior with a glossy translucent bathwater surface submesh (default false).
	Water bool
	// Faucet adds a style-appropriate metallic faucet spout and valve handles (default true).
	Faucet bool
	// TubColor overrides the primary tub body color in #RRGGBB hex (empty uses style default).
	TubColor string
	// MetalColor overrides the faucet, feet, hoops, and drain metal color in #RRGGBB hex (empty uses style default).
	MetalColor string
	// WaterColor overrides the bathwater surface color in #RRGGBB hex (empty uses style default).
	WaterColor string
}

// DefaultMeshBathtubOptions returns the default options for BuildMeshBathtub and WriteMeshBathtubGLB.
func DefaultMeshBathtubOptions() MeshBathtubOptions {
	return MeshBathtubOptions{
		Style:  mbtbDefaultStyle,
		Length: mbtbDefaultLength,
		Width:  mbtbDefaultWidth,
		Height: mbtbDefaultHeight,
		Water:  false,
		Faucet: true,
	}
}

// MeshBathtubReport summarizes a BuildMeshBathtub or WriteMeshBathtubGLB run.
type MeshBathtubReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Water     bool       `json:"water"`
	Faucet    bool       `json:"faucet"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbtbNormalizedOpts struct {
	style      string
	length     float64
	width      float64
	height     float64
	water      bool
	faucet     bool
	tubColor   [3]float64
	metalColor [3]float64
	waterColor [3]float64
}

func mbtbStyleDefaultColors(style string) (tubHex, metalHex, waterHex string) {
	switch style {
	case "hinoki":
		return "#d2a46c", "#8b6f3e", "#78c2bc"
	case "modern":
		return "#f4f6f8", "#d6dce2", "#6ec6d8"
	case "wooden":
		return "#7d5333", "#34373c", "#6c9ea8"
	case "roman":
		return "#dfd8cb", "#b88b3d", "#74c2c8"
	default: // clawfoot
		return "#f3efe6", "#c59b45", "#6ec6d8"
	}
}

func mbtbNormalizeOptions(opts MeshBathtubOptions) (mbtbNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbtbDefaultStyle
	}
	switch style {
	case "clawfoot", "hinoki", "modern", "wooden", "roman":
	default:
		return mbtbNormalizedOpts{}, fmt.Errorf("gen mesh bathtub: style must be clawfoot, hinoki, modern, wooden, or roman, got %q", opts.Style)
	}

	if !mbtbIsFinite(opts.Length) || opts.Length < mbtbMinLength || opts.Length > mbtbMaxLength {
		return mbtbNormalizedOpts{}, fmt.Errorf("gen mesh bathtub: length must be finite and in [%v, %v], got %v", mbtbMinLength, mbtbMaxLength, opts.Length)
	}
	if !mbtbIsFinite(opts.Width) || opts.Width < mbtbMinWidth || opts.Width > mbtbMaxWidth {
		return mbtbNormalizedOpts{}, fmt.Errorf("gen mesh bathtub: width must be finite and in [%v, %v], got %v", mbtbMinWidth, mbtbMaxWidth, opts.Width)
	}
	if !mbtbIsFinite(opts.Height) || opts.Height < mbtbMinHeight || opts.Height > mbtbMaxHeight {
		return mbtbNormalizedOpts{}, fmt.Errorf("gen mesh bathtub: height must be finite and in [%v, %v], got %v", mbtbMinHeight, mbtbMaxHeight, opts.Height)
	}

	defTub, defMetal, defWater := mbtbStyleDefaultColors(style)
	tubHex := strings.TrimSpace(opts.TubColor)
	if tubHex == "" {
		tubHex = defTub
	}
	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = defMetal
	}
	waterHex := strings.TrimSpace(opts.WaterColor)
	if waterHex == "" {
		waterHex = defWater
	}

	tubCol, err := mbtbParseHexRGBLinear(tubHex)
	if err != nil {
		return mbtbNormalizedOpts{}, diag.Usagef("-tub-color: %v", err)
	}
	metalCol, err := mbtbParseHexRGBLinear(metalHex)
	if err != nil {
		return mbtbNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}
	waterCol, err := mbtbParseHexRGBLinear(waterHex)
	if err != nil {
		return mbtbNormalizedOpts{}, diag.Usagef("-water-color: %v", err)
	}

	return mbtbNormalizedOpts{
		style:      style,
		length:     opts.Length,
		width:      opts.Width,
		height:     opts.Height,
		water:      opts.Water,
		faucet:     opts.Faucet,
		tubColor:   tubCol,
		metalColor: metalCol,
		waterColor: waterCol,
	}, nil
}

// BuildMeshBathtub procedurally constructs a multi-material bathtub prop as a scenemodel.Built.
func BuildMeshBathtub(opts MeshBathtubOptions) (*scenemodel.Built, MeshBathtubReport, error) {
	cfg, err := mbtbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBathtubReport{}, err
	}

	b := mbtbNewBuilder(cfg)
	switch cfg.style {
	case "clawfoot":
		mbtbBuildClawfoot(b, cfg)
	case "hinoki":
		mbtbBuildHinoki(b, cfg)
	case "modern":
		mbtbBuildModern(b, cfg)
	case "wooden":
		mbtbBuildWooden(b, cfg)
	case "roman":
		mbtbBuildRoman(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshBathtubGLB generates a procedural bathtub prop and writes it atomically to outPath.
func WriteMeshBathtubGLB(outPath string, opts MeshBathtubOptions) (MeshBathtubReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBathtubReport{}, errors.New("gen mesh bathtub: output path is required")
	}

	built, rep, err := BuildMeshBathtub(opts)
	if err != nil {
		return MeshBathtubReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBathtubReport{}, fmt.Errorf("gen mesh bathtub: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBathtubReport{}, fmt.Errorf("gen mesh bathtub: mkdir: %w", err)
	}
	if err := mbtbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBathtubReport{}, fmt.Errorf("gen mesh bathtub: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mbtbMatSlot int

const (
	mbtbMatTub mbtbMatSlot = iota
	mbtbMatTrim
	mbtbMatMetal
	mbtbMatRope
	mbtbMatWater
	mbtbMatCount
)

type mbtbBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbtbBuilder struct {
	buckets [mbtbMatCount]*mbtbBucket
}

func mbtbNewBuilder(cfg mbtbNormalizedOpts) *mbtbBuilder {
	tubRough := float32(0.16)
	tubClearcoat := float32(0.75)
	tubClearcoatRough := float32(0.08)

	trimCol := [3]float64{cfg.tubColor[0] * 0.78, cfg.tubColor[1] * 0.78, cfg.tubColor[2] * 0.78}
	trimRough := float32(0.50)

	metalRough := float32(0.26)
	metalMetallic := float32(0.90)

	switch cfg.style {
	case "hinoki":
		tubRough = 0.62
		tubClearcoat = 0.0
		tubClearcoatRough = 0.0
		trimCol = [3]float64{cfg.tubColor[0] * 0.72, cfg.tubColor[1] * 0.68, cfg.tubColor[2] * 0.64}
		trimRough = 0.68
		metalRough = 0.36
		metalMetallic = 0.85
	case "modern":
		tubRough = 0.20
		tubClearcoat = 0.55
		tubClearcoatRough = 0.10
		trimCol = [3]float64{mbtbSRGBToLinear(0.22), mbtbSRGBToLinear(0.23), mbtbSRGBToLinear(0.25)}
		trimRough = 0.55
		metalRough = 0.12
		metalMetallic = 0.96
	case "wooden":
		tubRough = 0.78
		tubClearcoat = 0.0
		tubClearcoatRough = 0.0
		trimCol = [3]float64{cfg.tubColor[0] * 0.65, cfg.tubColor[1] * 0.63, cfg.tubColor[2] * 0.60}
		trimRough = 0.82
		metalRough = 0.48
		metalMetallic = 0.84
	case "roman":
		tubRough = 0.34
		tubClearcoat = 0.25
		tubClearcoatRough = 0.18
		trimCol = [3]float64{cfg.tubColor[0] * 0.84, cfg.tubColor[1] * 0.82, cfg.tubColor[2] * 0.79}
		trimRough = 0.42
		metalRough = 0.30
		metalMetallic = 0.88
	}

	ropeCol := [3]float64{
		mbtbSRGBToLinear(0.70),
		mbtbSRGBToLinear(0.59),
		mbtbSRGBToLinear(0.42),
	}

	b := &mbtbBuilder{}
	b.buckets[mbtbMatTub] = &mbtbBucket{
		name: "bathtub_body",
		material: scenemodel.Material{
			Name:               "bathtub_body",
			BaseColor:          math3d.Vec4{X: float32(cfg.tubColor[0]), Y: float32(cfg.tubColor[1]), Z: float32(cfg.tubColor[2]), W: 1.0},
			Roughness:          tubRough,
			Metallic:           0.0,
			Clearcoat:          tubClearcoat,
			ClearcoatRoughness: tubClearcoatRough,
		},
	}
	b.buckets[mbtbMatTrim] = &mbtbBucket{
		name: "bathtub_trim",
		material: scenemodel.Material{
			Name:      "bathtub_trim",
			BaseColor: math3d.Vec4{X: float32(trimCol[0]), Y: float32(trimCol[1]), Z: float32(trimCol[2]), W: 1.0},
			Roughness: trimRough,
			Metallic:  0.0,
		},
	}
	b.buckets[mbtbMatMetal] = &mbtbBucket{
		name: "bathtub_metal",
		material: scenemodel.Material{
			Name:      "bathtub_metal",
			BaseColor: math3d.Vec4{X: float32(cfg.metalColor[0]), Y: float32(cfg.metalColor[1]), Z: float32(cfg.metalColor[2]), W: 1.0},
			Roughness: metalRough,
			Metallic:  metalMetallic,
		},
	}
	b.buckets[mbtbMatRope] = &mbtbBucket{
		name: "bathtub_rope",
		material: scenemodel.Material{
			Name:      "bathtub_rope",
			BaseColor: math3d.Vec4{X: float32(ropeCol[0]), Y: float32(ropeCol[1]), Z: float32(ropeCol[2]), W: 1.0},
			Roughness: 0.90,
			Metallic:  0.0,
		},
	}
	b.buckets[mbtbMatWater] = &mbtbBucket{
		name: "bathtub_water",
		material: scenemodel.Material{
			Name:               "bathtub_water",
			BaseColor:          math3d.Vec4{X: float32(cfg.waterColor[0]), Y: float32(cfg.waterColor[1]), Z: float32(cfg.waterColor[2]), W: 0.78},
			Roughness:          0.06,
			Metallic:           0.02,
			IOR:                1.333,
			Clearcoat:          0.80,
			ClearcoatRoughness: 0.05,
			AlphaMode:          render3d.AlphaBlend,
		},
	}
	return b
}

func (b *mbtbBuilder) Finalize(cfg mbtbNormalizedOpts) (*scenemodel.Built, MeshBathtubReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	for _, bk := range b.buckets {
		for _, p := range bk.positions {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshBathtubReport{}, errors.New("gen mesh bathtub: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		for _, p := range bk.positions {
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   bk.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bathtub")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBathtubReport{}, fmt.Errorf("gen mesh bathtub: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bathtub": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bathtub",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBathtubReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Water:     cfg.water,
		Faucet:    cfg.faucet,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mbtbCleanVec3(bMin),
		BoundsMax: mbtbCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Clawfoot (Victorian enameled cast-iron roll-top oval bathtub)
// ---------------------------------------------------------------------------

func mbtbBuildClawfoot(b *mbtbBuilder, cfg mbtbNormalizedOpts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rx := L * 0.5
	rz := W * 0.5
	footH := math.Min(H*0.24, 0.16)
	basinH := H - footH
	rollR := math.Min(math.Min(L, W)*0.045, 0.036)
	wallT := math.Min(math.Min(L, W)*0.04, 0.032)

	// Lofted double-walled Victorian roll-top oval basin.
	// Profile runs from outer bottom -> outer belly -> roll-top rim -> inner wall -> inner floor.
	type ringSpec struct {
		sx, sz float64
		y      float64
	}
	y0 := footH
	yRim := H - rollR
	innerFloorY := y0 + wallT*1.35

	profile := []ringSpec{
		{0.72, 0.68, y0},
		{0.80, 0.77, y0 + basinH*0.08},
		{0.89, 0.87, y0 + basinH*0.25},
		{0.94, 0.93, y0 + basinH*0.52},
		{0.97, 0.96, y0 + basinH*0.78},
		{1.00, 1.00, yRim - rollR*0.25},
		{1.00 + rollR/rx*0.85, 1.00 + rollR/rz*0.85, yRim + rollR*0.35},
		{1.00 + rollR/rx*0.35, 1.00 + rollR/rz*0.35, H},
		{1.00 - rollR/rx*0.35, 1.00 - rollR/rz*0.35, H - rollR*0.18},
		{0.96 - wallT/rx, 0.95 - wallT/rz, yRim - rollR*0.55},
		{0.91 - wallT/rx, 0.90 - wallT/rz, y0 + basinH*0.55},
		{0.84 - wallT/rx, 0.82 - wallT/rz, y0 + basinH*0.26},
		{0.73 - wallT/rx, 0.70 - wallT/rz, innerFloorY + wallT*0.4},
		{0.64 - wallT/rx, 0.60 - wallT/rz, innerFloorY},
	}

	segs := 40
	rings := make([][]mbtbVec3, len(profile))
	for rIdx, p := range profile {
		ring := make([]mbtbVec3, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			// Slightly superelliptical oval for authentic cast-iron silhouette.
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			sx := mbtbSignPow(ca, 0.92)
			sz := mbtbSignPow(-sa, 0.92)
			ring[i] = mbtbVec3{
				x: sx * rx * p.sx,
				y: p.y,
				z: sz * rz * p.sz,
			}
		}
		rings[rIdx] = ring
	}

	mbtbAddLoftedLoop(b.buckets[mbtbMatTub], rings, true)
	// Outer underside cap facing -Y and inner basin floor cap facing +Y.
	mbtbAddEllipticalCap(b.buckets[mbtbMatTub], rings[0], false)
	mbtbAddEllipticalCap(b.buckets[mbtbMatTub], rings[len(rings)-1], true)

	// Drain ring & overflow plate in brass.
	drainX := rx * 0.42
	mbtbAddCylinder(b.buckets[mbtbMatMetal],
		mbtbVec3{drainX, innerFloorY - 0.002, 0},
		mbtbVec3{drainX, innerFloorY + 0.008, 0},
		0.032, 0.032, 16, true, true)
	// Overflow circular escutcheon on +X inner wall.
	overflowX := (0.91 - wallT/rx) * rx
	overflowY := y0 + basinH*0.64
	mbtbAddCylinder(b.buckets[mbtbMatMetal],
		mbtbVec3{overflowX - 0.012, overflowY, 0},
		mbtbVec3{overflowX + 0.006, overflowY, 0},
		0.026, 0.024, 16, true, true)

	// 4 curved brass claw feet gripping brass balls at Y = 0.
	footAngles := []float64{
		math.Pi * 0.22,
		math.Pi * 0.78,
		math.Pi * 1.22,
		math.Pi * 1.78,
	}
	ballR := math.Min(footH*0.20, 0.026)
	for _, ang := range footAngles {
		dx := math.Cos(ang)
		dz := -math.Sin(ang)
		mountX := dx * rx * 0.80
		mountZ := dz * rz * 0.76
		footX := dx * rx * 0.87
		footZ := dz * rz * 0.86

		// Decorative mounting bracket hugging the tub belly.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{mountX, y0 + basinH*0.14, mountZ},
			mbtbVec3{mountX + dx*0.025, y0 + basinH*0.04, mountZ + dz*0.025},
			0.034, 0.026, 12, true, true)

		// S-curved brass leg down to the ball.
		legPts := []mbtbVec3{
			{mountX + dx*0.012, y0 + basinH*0.09, mountZ + dz*0.012},
			{mountX + dx*0.042, y0 + basinH*0.01, mountZ + dz*0.042},
			{footX + dx*0.015, footH * 0.52, footZ + dz*0.015},
			{footX, ballR * 1.45, footZ},
		}
		mbtbAddTube(b.buckets[mbtbMatMetal], legPts, 0.020, 0.015, 10, true, true)

		// Brass ball foot grounded at Y = 0.
		mbtbAddSphere(b.buckets[mbtbMatMetal], mbtbVec3{footX, ballR, footZ}, ballR, 12, 8)

		// Three gripping talons curving over the ball.
		for _, spread := range []float64{-0.55, 0.0, 0.55} {
			ta := ang + spread
			tdx := math.Cos(ta)
			tdz := -math.Sin(ta)
			talon := []mbtbVec3{
				{footX + tdx*ballR*0.35, ballR * 1.65, footZ + tdz*ballR*0.35},
				{footX + tdx*ballR*1.08, ballR * 1.15, footZ + tdz*ballR*1.08},
				{footX + tdx*ballR*1.12, ballR * 0.35, footZ + tdz*ballR*1.12},
			}
			mbtbAddTube(b.buckets[mbtbMatMetal], talon, 0.007, 0.004, 6, true, true)
		}
	}

	// Curved brass swan-neck faucet & dual cross-handles at +X end.
	if cfg.faucet {
		mbtbAddClawfootFaucet(b.buckets[mbtbMatMetal], rx+rollR*0.5, H, rz)
	}

	// Optional glossy translucent bathwater surface inside the basin.
	if cfg.water {
		waterY := innerFloorY + (H-innerFloorY)*0.74
		mbtbAddEllipticalWater(b.buckets[mbtbMatWater], rx*0.86, rz*0.85, waterY, 0.92, 32, 6)
	}
}

func mbtbAddClawfootFaucet(bk *mbtbBucket, endX, rimH, rz float64) {
	riserX := endX + 0.045
	spreadZ := math.Min(rz*0.32, 0.11)
	mixerY := rimH + 0.055

	// Twin floor-to-mixer brass supply pipes with floor escutcheons.
	for _, sign := range []float64{-1, 1} {
		z := sign * spreadZ
		mbtbAddCylinder(bk, mbtbVec3{riserX, 0, z}, mbtbVec3{riserX, 0.025, z}, 0.026, 0.018, 12, true, true)
		mbtbAddCylinder(bk, mbtbVec3{riserX, 0.025, z}, mbtbVec3{riserX, mixerY, z}, 0.012, 0.012, 10, false, true)
		// Valve bonnet & cross-handle.
		handleY := mixerY + 0.048
		mbtbAddCylinder(bk, mbtbVec3{riserX, mixerY, z}, mbtbVec3{riserX, handleY, z}, 0.016, 0.011, 10, true, true)
		// Cross-handle bars along X and Z.
		mbtbAddCylinder(bk, mbtbVec3{riserX - 0.036, handleY, z}, mbtbVec3{riserX + 0.036, handleY, z}, 0.006, 0.006, 8, true, true)
		mbtbAddCylinder(bk, mbtbVec3{riserX, handleY, z - 0.036}, mbtbVec3{riserX, handleY, z + 0.036}, 0.006, 0.006, 8, true, true)
		mbtbAddSphere(bk, mbtbVec3{riserX, handleY + 0.004, z}, 0.011, 8, 6)
	}

	// Horizontal mixer manifold connecting the two risers.
	mbtbAddCylinder(bk,
		mbtbVec3{riserX, mixerY, -spreadZ},
		mbtbVec3{riserX, mixerY, spreadZ},
		0.016, 0.016, 12, true, true)

	// Swan-neck curved spout arcing up and over the rim into the basin.
	spoutPts := []mbtbVec3{
		{riserX, mixerY, 0},
		{riserX, mixerY + 0.09, 0},
		{riserX - 0.02, mixerY + 0.17, 0},
		{riserX - 0.08, mixerY + 0.21, 0},
		{riserX - 0.16, mixerY + 0.19, 0},
		{riserX - 0.21, mixerY + 0.12, 0},
		{riserX - 0.22, mixerY + 0.06, 0},
	}
	mbtbAddTube(bk, spoutPts, 0.014, 0.012, 12, true, true)
	// Flared spout aerator tip.
	mbtbAddCylinder(bk,
		mbtbVec3{riserX - 0.22, mixerY + 0.062, 0},
		mbtbVec3{riserX - 0.22, mixerY + 0.044, 0},
		0.013, 0.016, 12, true, true)
}

// ---------------------------------------------------------------------------
// Style 2: Hinoki (Traditional Japanese cedar-plank rectangular ofuro tub)
// ---------------------------------------------------------------------------

func mbtbBuildHinoki(b *mbtbBuilder, cfg mbtbNormalizedOpts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hx := L * 0.5
	hz := W * 0.5
	runnerH := math.Min(H*0.08, 0.045)
	wallT := math.Min(math.Min(L, W)*0.075, 0.055)
	rimH := math.Min(H*0.07, 0.042)
	floorT := math.Min(H*0.07, 0.04)
	innerFloorY := runnerH + floorT

	// Cedar floor runners underneath the tub grounded at Y = 0.
	runnerCount := 3
	for i := 0; i < runnerCount; i++ {
		t := float64(i) / float64(runnerCount-1)
		rxPos := -hx*0.78 + t*(hx*1.56)
		mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{rxPos, runnerH * 0.5, 0}, 0.06, runnerH, W*0.92)
	}

	// Bottom cedar floor slab.
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, runnerH + floorT*0.5, 0}, L-wallT*0.4, floorT, W-wallT*0.4)

	// Interlocking horizontal cedar planks for the 4 walls.
	wallSpan := H - runnerH - rimH
	planks := int(math.Max(4, math.Round(wallSpan/0.11)))
	plankH := wallSpan / float64(planks)
	gap := 0.003

	for i := 0; i < planks; i++ {
		cy := runnerH + (float64(i)+0.5)*plankH
		ph := plankH - gap
		// Alternate corner interlocking projection slightly like traditional timber joinery.
		extX := 0.0
		extZ := 0.0
		if i%2 == 0 {
			extX = 0.012
		} else {
			extZ = 0.012
		}
		// Front (+Z) and Back (-Z) long walls.
		mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, cy, hz - wallT*0.5}, L+extX*2, ph, wallT)
		mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, cy, -hz + wallT*0.5}, L+extX*2, ph, wallT)
		// Left (-X) and Right (+X) short walls.
		mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{-hx + wallT*0.5, cy, 0}, wallT, ph, W-wallT*2+extZ*2)
		mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{hx - wallT*0.5, cy, 0}, wallT, ph, W-wallT*2+extZ*2)
	}

	// Corner vertical timber battens / dovetail trim.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbtbAddBox(b.buckets[mbtbMatTrim],
				mbtbVec3{sx * (hx - wallT*0.35), runnerH + wallSpan*0.5, sz * (hz - wallT*0.35)},
				wallT*0.95, wallSpan, wallT*0.95)
		}
	}

	// Thick wide overhanging hinoki top rim (4 mitered-style beams).
	rimW := wallT * 1.45
	rimY := H - rimH*0.5
	rimOverhang := 0.014
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, rimY, hz - rimW*0.5 + rimOverhang}, L+rimOverhang*2, rimH, rimW)
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, rimY, -hz + rimW*0.5 - rimOverhang}, L+rimOverhang*2, rimH, rimW)
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{-hx + rimW*0.5 - rimOverhang, rimY, 0}, rimW, rimH, W-rimW*2+rimOverhang*2)
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{hx - rimW*0.5 + rimOverhang, rimY, 0}, rimW, rimH, W-rimW*2+rimOverhang*2)

	// Interior wooden soaking bench seat at the -X end.
	seatD := math.Min(L*0.24, 0.34)
	seatH := (H - innerFloorY) * 0.42
	seatX := -hx + wallT + seatD*0.5
	innerW := W - wallT*2
	mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{seatX, innerFloorY + seatH - 0.018, 0}, seatD, 0.036, innerW-0.01)
	mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{seatX + seatD*0.42, innerFloorY + (seatH-0.036)*0.5, 0}, 0.032, seatH-0.036, innerW-0.02)

	// Brass drain ring near +X end.
	mbtbAddCylinder(b.buckets[mbtbMatMetal],
		mbtbVec3{hx - wallT - 0.16, innerFloorY - 0.002, 0},
		mbtbVec3{hx - wallT - 0.16, innerFloorY + 0.007, 0},
		0.030, 0.030, 14, true, true)

	// Traditional Japanese stepped wooden bath stool (furo-isu) beside the +Z side.
	stoolL := math.Min(L*0.26, 0.38)
	stoolW := math.Min(W*0.32, 0.24)
	stoolH := math.Min(H*0.38, 0.24)
	stoolZ := hz + rimOverhang + stoolW*0.5 + 0.08
	stoolX := -hx * 0.22
	legT := 0.032
	topT := 0.028

	// Slatted stool top (3 cedar slats).
	slatW := (stoolW - 0.016) / 3.0
	for s := 0; s < 3; s++ {
		sz := stoolZ - stoolW*0.5 + slatW*(float64(s)+0.5) + 0.008*float64(s)
		mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{stoolX, stoolH - topT*0.5, sz}, stoolL, topT, slatW)
	}
	// Side panel legs + lower cross stretcher grounded at Y = 0.
	mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{stoolX - stoolL*0.40, (stoolH - topT) * 0.5, stoolZ}, legT, stoolH-topT, stoolW*0.88)
	mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{stoolX + stoolL*0.40, (stoolH - topT) * 0.5, stoolZ}, legT, stoolH-topT, stoolW*0.88)
	mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{stoolX, stoolH * 0.34, stoolZ}, stoolL*0.76, 0.028, 0.032)

	// Optional bronze/brass onsen spout & twin valves at +X end.
	if cfg.faucet {
		postX := hx + rimOverhang + 0.035
		spoutY := H + 0.14
		// Vertical wooden/bronze filler post.
		mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{postX, (H + 0.20) * 0.5, 0}, 0.075, H+0.20, 0.095)
		// Angled bronze spout extending over the rim.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{postX - 0.02, spoutY, 0},
			mbtbVec3{hx - wallT - 0.06, spoutY - 0.035, 0},
			0.020, 0.016, 12, true, true)
		// Twin rotary knobs.
		for _, sz := range []float64{-0.075, 0.075} {
			mbtbAddCylinder(b.buckets[mbtbMatMetal],
				mbtbVec3{postX - 0.02, H + 0.04, sz},
				mbtbVec3{postX - 0.06, H + 0.04, sz},
				0.012, 0.012, 10, true, true)
			mbtbAddCylinder(b.buckets[mbtbMatMetal],
				mbtbVec3{postX - 0.055, H + 0.04, sz},
				mbtbVec3{postX - 0.075, H + 0.04, sz},
				0.022, 0.020, 12, true, true)
		}
	}

	// Optional glossy translucent bathwater surface inside the cedar basin.
	if cfg.water {
		waterY := innerFloorY + (H-rimH-innerFloorY)*0.80
		mbtbAddRectangularWater(b.buckets[mbtbMatWater], L-wallT*2-0.008, W-wallT*2-0.008, waterY, 20, 12)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Modern (Sleek contemporary freestanding elliptical soaking tub)
// ---------------------------------------------------------------------------

func mbtbBuildModern(b *mbtbBuilder, cfg mbtbNormalizedOpts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rx := L * 0.5
	rz := W * 0.5
	plinthH := math.Min(H*0.06, 0.035)
	wallT := math.Min(math.Min(L, W)*0.045, 0.034)
	innerFloorY := plinthH + wallT*1.45

	// Subtle recessed dark matte plinth grounded at Y = 0.
	plinthSegs := 44
	plinthBot := make([]mbtbVec3, plinthSegs)
	plinthTop := make([]mbtbVec3, plinthSegs)
	for i := 0; i < plinthSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(plinthSegs)
		sx := mbtbSignPow(math.Cos(ang), 0.85)
		sz := mbtbSignPow(-math.Sin(ang), 0.85)
		plinthBot[i] = mbtbVec3{sx * rx * 0.72, 0, sz * rz * 0.70}
		plinthTop[i] = mbtbVec3{sx * rx * 0.74, plinthH, sz * rz * 0.72}
	}
	mbtbAddLoftedLoop(b.buckets[mbtbMatTrim], [][]mbtbVec3{plinthBot, plinthTop}, true)
	mbtbAddEllipticalCap(b.buckets[mbtbMatTrim], plinthBot, false)

	// Sculptural tapered egg/elliptical double-walled acrylic/stone basin.
	type ringSpec struct {
		sx, sz float64
		y      float64
	}
	span := H - plinthH
	profile := []ringSpec{
		{0.74, 0.72, plinthH},
		{0.82, 0.80, plinthH + span*0.14},
		{0.90, 0.89, plinthH + span*0.36},
		{0.96, 0.95, plinthH + span*0.64},
		{0.99, 0.99, plinthH + span*0.86},
		{1.00, 1.00, H - 0.012},
		{0.99, 0.99, H},
		{0.96, 0.95, H},
		{0.95 - wallT/rx*0.6, 0.94 - wallT/rz*0.6, H - 0.018},
		{0.91 - wallT/rx, 0.90 - wallT/rz, plinthH + span*0.65},
		{0.84 - wallT/rx, 0.83 - wallT/rz, plinthH + span*0.36},
		{0.75 - wallT/rx, 0.73 - wallT/rz, innerFloorY + wallT*0.45},
		{0.66 - wallT/rx, 0.64 - wallT/rz, innerFloorY},
	}

	rings := make([][]mbtbVec3, len(profile))
	for rIdx, p := range profile {
		ring := make([]mbtbVec3, plinthSegs)
		for i := 0; i < plinthSegs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(plinthSegs)
			sx := mbtbSignPow(math.Cos(ang), 0.85)
			sz := mbtbSignPow(-math.Sin(ang), 0.85)
			ring[i] = mbtbVec3{sx * rx * p.sx, p.y, sz * rz * p.sz}
		}
		rings[rIdx] = ring
	}
	mbtbAddLoftedLoop(b.buckets[mbtbMatTub], rings, true)
	mbtbAddEllipticalCap(b.buckets[mbtbMatTub], rings[len(rings)-1], true)

	// Center chrome pop-up drain disc & sleek linear overflow slot on -Z inner wall.
	mbtbAddCylinder(b.buckets[mbtbMatMetal],
		mbtbVec3{0, innerFloorY - 0.002, 0},
		mbtbVec3{0, innerFloorY + 0.008, 0},
		0.034, 0.034, 18, true, true)
	mbtbAddBox(b.buckets[mbtbMatMetal],
		mbtbVec3{0, H - span*0.18, -(0.93-wallT/rz)*rz + 0.004},
		0.095, 0.014, 0.008)

	// Minimalist floor-standing chrome pillar faucet at +X end.
	if cfg.faucet {
		colX := rx + 0.095
		colH := H + 0.24
		// Floor escutcheon base plate grounded at Y = 0.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{colX, 0, 0},
			mbtbVec3{colX, 0.020, 0},
			0.068, 0.056, 20, true, true)
		// Slender cylindrical floor pillar.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{colX, 0.020, 0},
			mbtbVec3{colX, colH, 0},
			0.022, 0.020, 16, false, true)
		// Sweeping modern spout overhanging the rim.
		spoutPts := []mbtbVec3{
			{colX, colH - 0.02, 0},
			{colX - 0.03, colH + 0.035, 0},
			{colX - 0.10, colH + 0.045, 0},
			{colX - 0.21, colH + 0.025, 0},
			{colX - 0.25, colH - 0.025, 0},
		}
		mbtbAddTube(b.buckets[mbtbMatMetal], spoutPts, 0.014, 0.012, 12, true, true)
		// Minimalist single-lever mixer handle on +Z side of pillar.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{colX, colH - 0.055, 0.018},
			mbtbVec3{colX, colH - 0.055, 0.055},
			0.012, 0.012, 10, true, true)
		mbtbAddBox(b.buckets[mbtbMatMetal],
			mbtbVec3{colX, colH - 0.005, 0.052},
			0.012, 0.11, 0.010)
		// Docked cylindrical hand-shower wand on -Z side.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{colX, colH - 0.12, -0.020},
			mbtbVec3{colX, colH - 0.12, -0.052},
			0.009, 0.009, 8, true, true)
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{colX, colH - 0.24, -0.056},
			mbtbVec3{colX, colH - 0.02, -0.056},
			0.011, 0.014, 12, true, true)
	}

	// Optional glossy translucent bathwater surface.
	if cfg.water {
		waterY := innerFloorY + (H-innerFloorY)*0.76
		mbtbAddEllipticalWater(b.buckets[mbtbMatWater], rx*0.88, rz*0.87, waterY, 0.85, 36, 6)
	}
}

// ---------------------------------------------------------------------------
// Style 4: Wooden (Medieval RPG coopered oak round stave bathing tub)
// ---------------------------------------------------------------------------

func mbtbBuildWooden(b *mbtbBuilder, cfg mbtbNormalizedOpts) {
	H := cfg.height
	// Round coopered tub scaled cleanly from Length and Width.
	diam := math.Min(cfg.length, cfg.width) * 1.15
	if diam > cfg.length {
		diam = cfg.length
	}
	if diam < mbtbMinWidth {
		diam = mbtbMinWidth
	}
	rTop := diam * 0.5
	rBot := rTop * 0.86
	staveT := math.Min(diam*0.048, 0.042)
	staves := 24
	chimeH := math.Min(H*0.09, 0.05)
	floorT := 0.032
	innerFloorY := chimeH + floorT

	// Individual tapered vertical oak staves flaring outward from base to rim.
	for i := 0; i < staves; i++ {
		ang0 := 2 * math.Pi * float64(i) / float64(staves)
		ang1 := 2 * math.Pi * float64(i+1) / float64(staves)
		midAng := (ang0 + ang1) * 0.5
		// Narrow bevel seam between staves.
		gapAng := (ang1 - ang0) * 0.04
		a0 := ang0 + gapAng
		a1 := ang1 - gapAng

		// Two opposite ear-staves at X = +r / -r rise slightly taller for rope handles.
		staveH := H
		isEar := i == 0 || i == staves/2
		if isEar {
			staveH = H + math.Min(H*0.14, 0.085)
		}

		// Slight deterministic warmth/shade contrast on alternating staves via trim bucket?
		// Keep all staves in primary tub material for clean color control.
		mbtbAddStave(b.buckets[mbtbMatTub], a0, a1, rBot, rTop, staveT, 0, staveH)

		// Side rope handles anchored to the two ear-staves.
		if isEar {
			dx := math.Cos(midAng)
			dz := -math.Sin(midAng)
			anchorR := rTop + staveT*0.15
			eyeY := H + (staveH-H)*0.48
			// Iron eyelet ring on the ear stave.
			mbtbAddCylinder(b.buckets[mbtbMatMetal],
				mbtbVec3{dx * (anchorR - 0.025), eyeY, dz * (anchorR - 0.025)},
				mbtbVec3{dx * (anchorR + 0.022), eyeY, dz * (anchorR + 0.022)},
				0.016, 0.016, 10, true, true)
			// Hanging rope loop drooping outward along the tub side.
			tx := -dz
			tz := dx
			ropePts := []mbtbVec3{
				{dx*(anchorR+0.015) + tx*0.012, eyeY, dz*(anchorR+0.015) + tz*0.012},
				{dx*(anchorR+0.055) + tx*0.048, eyeY - 0.045, dz*(anchorR+0.055) + tz*0.048},
				{dx*(anchorR+0.068) + tx*0.032, eyeY - 0.115, dz*(anchorR+0.068) + tz*0.032},
				{dx * (anchorR + 0.072), eyeY - 0.145, dz * (anchorR + 0.072)},
				{dx*(anchorR+0.068) - tx*0.032, eyeY - 0.115, dz*(anchorR+0.068) - tz*0.032},
				{dx*(anchorR+0.055) - tx*0.048, eyeY - 0.045, dz*(anchorR+0.055) - tz*0.048},
				{dx*(anchorR+0.015) - tx*0.012, eyeY, dz*(anchorR+0.015) - tz*0.012},
			}
			mbtbAddTube(b.buckets[mbtbMatRope], ropePts, 0.011, 0.011, 8, true, true)
		}
	}

	// Planked circular oak interior floor set above the bottom chime.
	rFloor := rBot + (rTop-rBot)*(innerFloorY/H) - staveT*0.85
	mbtbAddCylinder(b.buckets[mbtbMatTrim],
		mbtbVec3{0, chimeH, 0},
		mbtbVec3{0, innerFloorY, 0},
		rFloor, rFloor, staves, true, true)

	// 3 forged wrought-iron hoops wrapping the staves with riveted overlap seams.
	hoopFracs := []float64{0.18, 0.52, 0.84}
	hoopH := math.Min(H*0.065, 0.038)
	hoopT := 0.008
	for _, f := range hoopFracs {
		y0 := H*f - hoopH*0.5
		y1 := H*f + hoopH*0.5
		r0 := rBot + (rTop-rBot)*(y0/H)
		r1 := rBot + (rTop-rBot)*(y1/H)
		mbtbAddHoop(b.buckets[mbtbMatMetal], y0, y1, r0, r1, hoopT, staves*2)
		// Riveted overlap plate at +Z.
		rMid := (r0+r1)*0.5 + hoopT
		mbtbAddBox(b.buckets[mbtbMatMetal], mbtbVec3{0, (y0 + y1) * 0.5, rMid + 0.003}, 0.055, hoopH*1.12, 0.008)
	}

	// Rustic wooden/iron side filler spigot on +Z side when faucet=true.
	if cfg.faucet {
		postZ := rTop + 0.065
		postH := H + 0.18
		mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{0, postH * 0.5, postZ}, 0.085, postH, 0.085)
		// Iron supply pipe + curved spigot overhanging the stave rim.
		spigotPts := []mbtbVec3{
			{0, H + 0.08, postZ - 0.03},
			{0, H + 0.08, rTop - 0.04},
			{0, H + 0.04, rTop - 0.09},
			{0, H - 0.01, rTop - 0.10},
		}
		mbtbAddTube(b.buckets[mbtbMatMetal], spigotPts, 0.016, 0.013, 10, true, true)
		// Forged iron T-bar valve handle on top of spigot.
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{0, H + 0.09, rTop + 0.01},
			mbtbVec3{0, H + 0.14, rTop + 0.01},
			0.009, 0.009, 8, true, true)
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{-0.045, H + 0.14, rTop + 0.01},
			mbtbVec3{0.045, H + 0.14, rTop + 0.01},
			0.007, 0.007, 8, true, true)
	}

	// Optional glossy translucent bathwater surface inside the round tub.
	if cfg.water {
		waterY := innerFloorY + (H-innerFloorY)*0.78
		rWater := rBot + (rTop-rBot)*(waterY/H) - staveT*0.95
		mbtbAddEllipticalWater(b.buckets[mbtbMatWater], rWater, rWater, waterY, 1.0, 32, 6)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Roman (Classical carved marble rectangular sunken-stepped bath)
// ---------------------------------------------------------------------------

func mbtbBuildRoman(b *mbtbBuilder, cfg mbtbNormalizedOpts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	hx := L * 0.5
	hz := W * 0.5

	plinthH := math.Min(H*0.12, 0.075)
	rimH := math.Min(H*0.12, 0.070)
	wallT := math.Min(math.Min(L, W)*0.11, 0.095)
	floorT := math.Min(H*0.09, 0.055)
	innerFloorY := plinthH + floorT

	// Stepped classical marble base plinth grounded at Y = 0.
	plinthOverhang := 0.032
	mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{0, plinthH * 0.5, 0}, L+plinthOverhang*2, plinthH, W+plinthOverhang*2)
	// Inner marble floor slab.
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, plinthH + floorT*0.5, 0}, L-wallT*0.5, floorT, W-wallT*0.5)

	// Thick carved marble main walls.
	wallH := H - plinthH - rimH
	wallCY := plinthH + wallH*0.5
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, wallCY, hz - wallT*0.5}, L, wallH, wallT)
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{0, wallCY, -hz + wallT*0.5}, L, wallH, wallT)
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{-hx + wallT*0.5, wallCY, 0}, wallT, wallH, W-wallT*2)
	mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{hx - wallT*0.5, wallCY, 0}, wallT, wallH, W-wallT*2)

	// Classical corner pilasters & decorative side panel frames on exterior.
	pilasterW := wallT * 1.15
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbtbAddBox(b.buckets[mbtbMatTrim],
				mbtbVec3{sx * (hx - pilasterW*0.42), wallCY, sz * (hz - pilasterW*0.42)},
				pilasterW, wallH, pilasterW)
		}
	}
	// Recessed classical molding bands along long outer sides (+Z / -Z).
	panelL := math.Max(0.20, L-pilasterW*2.4)
	for _, sz := range []float64{-1, 1} {
		mbtbAddBox(b.buckets[mbtbMatTrim],
			mbtbVec3{0, wallCY, sz * (hz + 0.008)},
			panelL, wallH*0.66, 0.016)
	}

	// Two-tier classical molded overhanging marble rim.
	rimW := wallT * 1.32
	rimOverhang := 0.026
	rimLowerH := rimH * 0.45
	rimUpperH := rimH * 0.55
	rimLowerY := H - rimH + rimLowerH*0.5
	rimUpperY := H - rimUpperH*0.5

	// Lower fillet molding.
	mbtbAddRectFrame(b.buckets[mbtbMatTrim], L+rimOverhang, W+rimOverhang, rimW*0.92, rimLowerY, rimLowerH)
	// Upper wide classical coping rim.
	mbtbAddRectFrame(b.buckets[mbtbMatTub], L+rimOverhang*2, W+rimOverhang*2, rimW, rimUpperY, rimUpperH)

	// Sunken interior marble bench steps along -X end (2 descending steps).
	innerW := W - wallT*2
	availH := H - rimH - innerFloorY
	step1D := math.Min(L*0.18, 0.24)
	step2D := math.Min(L*0.14, 0.18)
	step1H := availH * 0.56
	step2H := availH * 0.28
	mbtbAddBox(b.buckets[mbtbMatTrim],
		mbtbVec3{-hx + wallT + step1D*0.5, innerFloorY + step1H*0.5, 0},
		step1D, step1H, innerW-0.006)
	mbtbAddBox(b.buckets[mbtbMatTrim],
		mbtbVec3{-hx + wallT + step1D + step2D*0.5, innerFloorY + step2H*0.5, 0},
		step2D, step2H, innerW-0.006)

	// Brass floor drain grate.
	mbtbAddCylinder(b.buckets[mbtbMatMetal],
		mbtbVec3{hx - wallT - 0.18, innerFloorY - 0.002, 0},
		mbtbVec3{hx - wallT - 0.18, innerFloorY + 0.008, 0},
		0.036, 0.036, 16, true, true)

	// Carved marble pedestal & brass lion-spout filler at +X end when faucet=true.
	if cfg.faucet {
		pedW := math.Min(W*0.36, 0.26)
		pedD := wallT * 1.45
		pedH := 0.24
		pedX := hx - wallT*0.5 + rimOverhang*0.4
		mbtbAddBox(b.buckets[mbtbMatTub], mbtbVec3{pedX, H + pedH*0.5, 0}, pedD, pedH, pedW)
		// Pedestal cap molding.
		mbtbAddBox(b.buckets[mbtbMatTrim], mbtbVec3{pedX, H + pedH + 0.016, 0}, pedD+0.028, 0.032, pedW+0.028)

		// Sculpted brass lion-head medallion on inner face of pedestal.
		lionX := pedX - pedD*0.5
		lionY := H + pedH*0.54
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{lionX + 0.005, lionY, 0},
			mbtbVec3{lionX - 0.022, lionY, 0},
			0.068, 0.056, 16, true, true)
		// Mane radial ridges around the medallion.
		for i := 0; i < 10; i++ {
			a := 2 * math.Pi * float64(i) / 10.0
			my := lionY + math.Sin(a)*0.058
			mz := math.Cos(a) * 0.058
			mbtbAddSphere(b.buckets[mbtbMatMetal], mbtbVec3{lionX - 0.014, my, mz}, 0.016, 8, 6)
		}
		// Brass snout & open-mouth filler spout projecting into the bath.
		mbtbAddSphere(b.buckets[mbtbMatMetal], mbtbVec3{lionX - 0.032, lionY + 0.008, 0}, 0.026, 10, 8)
		mbtbAddCylinder(b.buckets[mbtbMatMetal],
			mbtbVec3{lionX - 0.025, lionY - 0.014, 0},
			mbtbVec3{lionX - 0.095, lionY - 0.042, 0},
			0.018, 0.014, 12, true, true)

		// Twin classical brass wheel-valve handles flanking the pedestal.
		for _, sz := range []float64{-1, 1} {
			vz := sz * (pedW*0.5 + 0.055)
			mbtbAddCylinder(b.buckets[mbtbMatMetal],
				mbtbVec3{pedX, H, vz},
				mbtbVec3{pedX, H + 0.055, vz},
				0.014, 0.012, 10, true, true)
			mbtbAddCylinder(b.buckets[mbtbMatMetal],
				mbtbVec3{pedX, H + 0.050, vz},
				mbtbVec3{pedX, H + 0.064, vz},
				0.030, 0.030, 14, true, true)
		}
	}

	// Optional glossy translucent bathwater surface inside the marble basin.
	if cfg.water {
		waterY := innerFloorY + (H-rimH-innerFloorY)*0.78
		mbtbAddRectangularWater(b.buckets[mbtbMatWater], L-wallT*2-0.008, W-wallT*2-0.008, waterY, 22, 14)
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives (deterministic, outward unit normals, clean UVs)
// ---------------------------------------------------------------------------

type mbtbVec3 struct {
	x, y, z float64
}

func (v mbtbVec3) Add(o mbtbVec3) mbtbVec3 { return mbtbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mbtbVec3) Sub(o mbtbVec3) mbtbVec3 { return mbtbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mbtbVec3) Mul(s float64) mbtbVec3 { return mbtbVec3{v.x * s, v.y * s, v.z * s} }

func (v mbtbVec3) Dot(o mbtbVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mbtbVec3) Cross(o mbtbVec3) mbtbVec3 {
	return mbtbVec3{v.y*o.z - v.z*o.y, v.z*o.x - v.x*o.z, v.x*o.y - v.y*o.x}
}

func (v mbtbVec3) Length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mbtbVec3) Norm() mbtbVec3 {
	l := v.Length()
	if l < 1e-12 {
		return mbtbVec3{0, 1, 0}
	}
	return mbtbVec3{v.x / l, v.y / l, v.z / l}
}

func (v mbtbVec3) ToVec3() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mbtbSignPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

func mbtbAddVert(bk *mbtbBucket, p, n mbtbVec3, u, v float64) uint32 {
	n = n.Norm()
	idx := uint32(len(bk.positions))
	bk.positions = append(bk.positions, p.ToVec3())
	bk.normals = append(bk.normals, n.ToVec3())
	bk.uvs = append(bk.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

// mbtbAddTriOutward appends a triangle ensuring its geometric winding agrees with nRef.
func mbtbAddTriOutward(bk *mbtbBucket, a, b, c mbtbVec3, na, nb, nc mbtbVec3, ua, va, ub, vb, uc, vc float64) {
	e1 := b.Sub(a)
	e2 := c.Sub(a)
	cr := e1.Cross(e2)
	if cr.Length() < 1e-12 {
		return
	}
	ref := na.Add(nb).Add(nc)
	if cr.Dot(ref) < 0 {
		b, c = c, b
		nb, nc = nc, nb
		ub, uc = uc, ub
		vb, vc = vc, vb
	}
	ia := mbtbAddVert(bk, a, na, ua, va)
	ib := mbtbAddVert(bk, b, nb, ub, vb)
	ic := mbtbAddVert(bk, c, nc, uc, vc)
	bk.indices = append(bk.indices, ia, ib, ic)
}

// mbtbAddQuadFlat appends a flat-shaded quad whose outward normal is computed from (p0,p1,p2,p3).
func mbtbAddQuadFlat(bk *mbtbBucket, p0, p1, p2, p3 mbtbVec3, u0, v0, u1, v1 float64) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	i0 := mbtbAddVert(bk, p0, n, u0, v0)
	i1 := mbtbAddVert(bk, p1, n, u1, v0)
	i2 := mbtbAddVert(bk, p2, n, u1, v1)
	i3 := mbtbAddVert(bk, p3, n, u0, v1)
	bk.indices = append(bk.indices, i0, i1, i2, i0, i2, i3)
}

// mbtbAddBox adds an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func mbtbAddBox(bk *mbtbBucket, c mbtbVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	// +Z
	mbtbAddQuadFlat(bk, mbtbVec3{x0, y0, z1}, mbtbVec3{x1, y0, z1}, mbtbVec3{x1, y1, z1}, mbtbVec3{x0, y1, z1}, 0, 0, sx, sy)
	// -Z
	mbtbAddQuadFlat(bk, mbtbVec3{x1, y0, z0}, mbtbVec3{x0, y0, z0}, mbtbVec3{x0, y1, z0}, mbtbVec3{x1, y1, z0}, 0, 0, sx, sy)
	// +X
	mbtbAddQuadFlat(bk, mbtbVec3{x1, y0, z1}, mbtbVec3{x1, y0, z0}, mbtbVec3{x1, y1, z0}, mbtbVec3{x1, y1, z1}, 0, 0, sz, sy)
	// -X
	mbtbAddQuadFlat(bk, mbtbVec3{x0, y0, z0}, mbtbVec3{x0, y0, z1}, mbtbVec3{x0, y1, z1}, mbtbVec3{x0, y1, z0}, 0, 0, sz, sy)
	// +Y
	mbtbAddQuadFlat(bk, mbtbVec3{x0, y1, z1}, mbtbVec3{x1, y1, z1}, mbtbVec3{x1, y1, z0}, mbtbVec3{x0, y1, z0}, 0, 0, sx, sz)
	// -Y
	mbtbAddQuadFlat(bk, mbtbVec3{x0, y0, z0}, mbtbVec3{x1, y0, z0}, mbtbVec3{x1, y0, z1}, mbtbVec3{x0, y0, z1}, 0, 0, sx, sz)
}

// mbtbAddRectFrame adds a rectangular hollow frame of outer size (outerL, outerW), bar thickness barW, centered at Y=cy with height h.
func mbtbAddRectFrame(bk *mbtbBucket, outerL, outerW, barW, cy, h float64) {
	hx := outerL * 0.5
	hz := outerW * 0.5
	mbtbAddBox(bk, mbtbVec3{0, cy, hz - barW*0.5}, outerL, h, barW)
	mbtbAddBox(bk, mbtbVec3{0, cy, -hz + barW*0.5}, outerL, h, barW)
	innerW := math.Max(0.01, outerW-barW*2)
	mbtbAddBox(bk, mbtbVec3{-hx + barW*0.5, cy, 0}, barW, h, innerW)
	mbtbAddBox(bk, mbtbVec3{hx - barW*0.5, cy, 0}, barW, h, innerW)
}

// mbtbOrthoBasis returns two unit vectors perpendicular to unit vector axis.
func mbtbOrthoBasis(axis mbtbVec3) (mbtbVec3, mbtbVec3) {
	up := mbtbVec3{0, 1, 0}
	if math.Abs(axis.Dot(up)) > 0.92 {
		up = mbtbVec3{1, 0, 0}
	}
	u := up.Cross(axis).Norm()
	v := axis.Cross(u).Norm()
	return u, v
}

// mbtbAddCylinder adds a tapered cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func mbtbAddCylinder(bk *mbtbBucket, p0, p1 mbtbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := p1.Sub(p0)
	h := delta.Length()
	if h < 1e-8 || segs < 3 {
		return
	}
	axis := delta.Mul(1.0 / h)
	u, v := mbtbOrthoBasis(axis)
	slope := (r0 - r1) / h

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		d0 := u.Mul(math.Cos(a0)).Add(v.Mul(math.Sin(a0)))
		d1 := u.Mul(math.Cos(a1)).Add(v.Mul(math.Sin(a1)))

		q00 := p0.Add(d0.Mul(r0))
		q10 := p0.Add(d1.Mul(r0))
		q11 := p1.Add(d1.Mul(r1))
		q01 := p1.Add(d0.Mul(r1))

		n0 := d0.Add(axis.Mul(slope)).Norm()
		n1 := d1.Add(axis.Mul(slope)).Norm()

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		mbtbAddTriOutward(bk, q00, q10, q11, n0, n1, n1, u0, 0, u1, 0, u1, 1)
		mbtbAddTriOutward(bk, q00, q11, q01, n0, n1, n0, u0, 0, u1, 1, u0, 1)

		if cap0 && r0 > 1e-7 {
			nCap := axis.Mul(-1)
			mbtbAddTriOutward(bk, p0, q10, q00, nCap, nCap, nCap, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
		if cap1 && r1 > 1e-7 {
			nCap := axis
			mbtbAddTriOutward(bk, p1, q01, q11, nCap, nCap, nCap, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
}

// mbtbAddSphere adds a UV sphere centered at c with radius r.
func mbtbAddSphere(bk *mbtbBucket, c mbtbVec3, r float64, lonSegs, latSegs int) {
	if r <= 0 || lonSegs < 3 || latSegs < 2 {
		return
	}
	for j := 0; j < latSegs; j++ {
		v0 := float64(j) / float64(latSegs)
		v1 := float64(j+1) / float64(latSegs)
		phi0 := math.Pi * v0
		phi1 := math.Pi * v1
		for i := 0; i < lonSegs; i++ {
			u0 := float64(i) / float64(lonSegs)
			u1 := float64(i+1) / float64(lonSegs)
			th0 := 2 * math.Pi * u0
			th1 := 2 * math.Pi * u1

			n00 := mbtbVec3{math.Sin(phi0) * math.Cos(th0), math.Cos(phi0), -math.Sin(phi0) * math.Sin(th0)}
			n10 := mbtbVec3{math.Sin(phi0) * math.Cos(th1), math.Cos(phi0), -math.Sin(phi0) * math.Sin(th1)}
			n11 := mbtbVec3{math.Sin(phi1) * math.Cos(th1), math.Cos(phi1), -math.Sin(phi1) * math.Sin(th1)}
			n01 := mbtbVec3{math.Sin(phi1) * math.Cos(th0), math.Cos(phi1), -math.Sin(phi1) * math.Sin(th0)}

			p00 := c.Add(n00.Mul(r))
			p10 := c.Add(n10.Mul(r))
			p11 := c.Add(n11.Mul(r))
			p01 := c.Add(n01.Mul(r))

			if j > 0 {
				mbtbAddTriOutward(bk, p00, p01, p10, n00, n01, n10, u0, v0, u0, v1, u1, v0)
			}
			if j < latSegs-1 {
				mbtbAddTriOutward(bk, p10, p01, p11, n10, n01, n11, u1, v0, u0, v1, u1, v1)
			}
		}
	}
}

// mbtbAddTube sweeps a circular cross-section along pts with linear radius interpolation from rStart to rEnd.
func mbtbAddTube(bk *mbtbBucket, pts []mbtbVec3, rStart, rEnd float64, segs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || segs < 3 {
		return
	}

	tangents := make([]mbtbVec3, n)
	for i := 0; i < n; i++ {
		switch i {
		case 0:
			tangents[i] = pts[1].Sub(pts[0]).Norm()
		case n - 1:
			tangents[i] = pts[n-1].Sub(pts[n-2]).Norm()
		default:
			t0 := pts[i].Sub(pts[i-1]).Norm()
			t1 := pts[i+1].Sub(pts[i]).Norm()
			sum := t0.Add(t1)
			if sum.Length() < 1e-8 {
				tangents[i] = t1
			} else {
				tangents[i] = sum.Norm()
			}
		}
	}

	// Parallel-transport (Bishop) frames along the polyline.
	us := make([]mbtbVec3, n)
	vs := make([]mbtbVec3, n)
	us[0], vs[0] = mbtbOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		rotAxis := tPrev.Cross(tCur)
		sinA := rotAxis.Length()
		if sinA < 1e-7 {
			us[i] = us[i-1]
		} else {
			axis := rotAxis.Mul(1.0 / sinA)
			cosA := math.Max(-1, math.Min(1, tPrev.Dot(tCur)))
			angle := math.Atan2(sinA, cosA)
			us[i] = mbtbRotateAroundAxis(us[i-1], axis, angle).Norm()
		}
		// Re-orthogonalize against tCur.
		us[i] = us[i].Sub(tCur.Mul(us[i].Dot(tCur))).Norm()
		vs[i] = tCur.Cross(us[i]).Norm()
	}

	rings := make([][]mbtbVec3, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		rad := rStart + (rEnd-rStart)*t
		ring := make([]mbtbVec3, segs)
		for s := 0; s < segs; s++ {
			a := 2 * math.Pi * float64(s) / float64(segs)
			dir := us[i].Mul(math.Cos(a)).Add(vs[i].Mul(math.Sin(a)))
			ring[s] = pts[i].Add(dir.Mul(rad))
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00 := rings[i][s]
			p10 := rings[i][sNext]
			p11 := rings[i+1][sNext]
			p01 := rings[i+1][s]

			n00 := p00.Sub(pts[i]).Norm()
			n10 := p10.Sub(pts[i]).Norm()
			n11 := p11.Sub(pts[i+1]).Norm()
			n01 := p01.Sub(pts[i+1]).Norm()

			mbtbAddTriOutward(bk, p00, p10, p11, n00, n10, n11, u0, v0, u1, v0, u1, v1)
			mbtbAddTriOutward(bk, p00, p11, p01, n00, n11, n01, u0, v0, u1, v1, u0, v1)
		}
	}

	if capStart {
		nCap := tangents[0].Mul(-1)
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			mbtbAddTriOutward(bk, pts[0], rings[0][sNext], rings[0][s], nCap, nCap, nCap, 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if capEnd {
		nCap := tangents[n-1]
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			mbtbAddTriOutward(bk, pts[n-1], rings[n-1][s], rings[n-1][sNext], nCap, nCap, nCap, 0.5, 0.5, 0, 1, 1, 1)
		}
	}
}

func mbtbRotateAroundAxis(v, axis mbtbVec3, angle float64) mbtbVec3 {
	c := math.Cos(angle)
	s := math.Sin(angle)
	return v.Mul(c).Add(axis.Cross(v).Mul(s)).Add(axis.Mul(axis.Dot(v) * (1 - c)))
}

// mbtbAddLoftedLoop connects a sequence of closed rings with smooth outward normals.
func mbtbAddLoftedLoop(bk *mbtbBucket, rings [][]mbtbVec3, smooth bool) {
	nr := len(rings)
	if nr < 2 {
		return
	}
	segs := len(rings[0])
	if segs < 3 {
		return
	}

	// Compute smooth vertex normals by averaging adjacent ring quad normals.
	normals := make([][]mbtbVec3, nr)
	for r := 0; r < nr; r++ {
		normals[r] = make([]mbtbVec3, segs)
	}
	for r := 0; r < nr-1; r++ {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			p00 := rings[r][s]
			p10 := rings[r][sNext]
			p11 := rings[r+1][sNext]
			p01 := rings[r+1][s]
			// Ring goes CCW from +Y (increasing theta), profile goes up outside then down inside.
			// (p10 - p00) x (p01 - p00) points outward on outside walls, up on rim, inward on inside walls.
			fn := p10.Sub(p00).Cross(p01.Sub(p00))
			if fn.Length() < 1e-12 {
				fn = p10.Sub(p00).Cross(p11.Sub(p00))
			}
			fn = fn.Norm()
			normals[r][s] = normals[r][s].Add(fn)
			normals[r][sNext] = normals[r][sNext].Add(fn)
			normals[r+1][s] = normals[r+1][s].Add(fn)
			normals[r+1][sNext] = normals[r+1][sNext].Add(fn)
		}
	}
	for r := 0; r < nr; r++ {
		for s := 0; s < segs; s++ {
			normals[r][s] = normals[r][s].Norm()
		}
	}

	for r := 0; r < nr-1; r++ {
		v0 := float64(r) / float64(nr-1)
		v1 := float64(r+1) / float64(nr-1)
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00 := rings[r][s]
			p10 := rings[r][sNext]
			p11 := rings[r+1][sNext]
			p01 := rings[r+1][s]

			if smooth {
				n00 := normals[r][s]
				n10 := normals[r][sNext]
				n11 := normals[r+1][sNext]
				n01 := normals[r+1][s]
				mbtbAddTriOutward(bk, p00, p10, p11, n00, n10, n11, u0, v0, u1, v0, u1, v1)
				mbtbAddTriOutward(bk, p00, p11, p01, n00, n11, n01, u0, v0, u1, v1, u0, v1)
			} else {
				mbtbAddQuadFlat(bk, p00, p10, p11, p01, u0, v0, u1, v1)
			}
		}
	}
}

// mbtbAddEllipticalCap caps a horizontal ring with a triangle fan facing +Y (up=true) or -Y (up=false).
func mbtbAddEllipticalCap(bk *mbtbBucket, ring []mbtbVec3, up bool) {
	segs := len(ring)
	if segs < 3 {
		return
	}
	var cx, cy, cz float64
	for _, p := range ring {
		cx += p.x
		cy += p.y
		cz += p.z
	}
	center := mbtbVec3{cx / float64(segs), cy / float64(segs), cz / float64(segs)}
	n := mbtbVec3{0, 1, 0}
	if !up {
		n = mbtbVec3{0, -1, 0}
	}
	for i := 0; i < segs; i++ {
		iNext := (i + 1) % segs
		a := 2 * math.Pi * float64(i) / float64(segs)
		b := 2 * math.Pi * float64(iNext) / float64(segs)
		mbtbAddTriOutward(bk, center, ring[i], ring[iNext], n, n, n,
			0.5, 0.5,
			0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a),
			0.5+0.5*math.Cos(b), 0.5+0.5*math.Sin(b))
	}
}

// mbtbAddStave adds a single tapered wooden barrel stave spanning angle [a0, a1] from y0 to y1.
func mbtbAddStave(bk *mbtbBucket, a0, a1, rBot, rTop, thick, y0, y1 float64) {
	c0, s0 := math.Cos(a0), -math.Sin(a0)
	c1, s1 := math.Cos(a1), -math.Sin(a1)

	rBotIn := math.Max(0.02, rBot-thick)
	rTopIn := math.Max(0.02, rTop-thick)

	bo0 := mbtbVec3{c0 * rBot, y0, s0 * rBot}
	bo1 := mbtbVec3{c1 * rBot, y0, s1 * rBot}
	to0 := mbtbVec3{c0 * rTop, y1, s0 * rTop}
	to1 := mbtbVec3{c1 * rTop, y1, s1 * rTop}

	bi0 := mbtbVec3{c0 * rBotIn, y0, s0 * rBotIn}
	bi1 := mbtbVec3{c1 * rBotIn, y0, s1 * rBotIn}
	ti0 := mbtbVec3{c0 * rTopIn, y1, s0 * rTopIn}
	ti1 := mbtbVec3{c1 * rTopIn, y1, s1 * rTopIn}

	// Outer face
	mbtbAddQuadFlat(bk, bo0, bo1, to1, to0, 0, 0, 1, 1)
	// Inner face
	mbtbAddQuadFlat(bk, bi1, bi0, ti0, ti1, 0, 0, 1, 1)
	// Top end
	mbtbAddQuadFlat(bk, to0, to1, ti1, ti0, 0, 0, 1, 1)
	// Bottom end
	mbtbAddQuadFlat(bk, bi0, bi1, bo1, bo0, 0, 0, 1, 1)
	// Left seam
	mbtbAddQuadFlat(bk, bi0, bo0, to0, ti0, 0, 0, 1, 1)
	// Right seam
	mbtbAddQuadFlat(bk, bo1, bi1, ti1, to1, 0, 0, 1, 1)
}

// mbtbAddHoop adds a circular iron band wrapping a tapered stave tub from y0 to y1.
func mbtbAddHoop(bk *mbtbBucket, y0, y1, r0, r1, thick float64, segs int) {
	r0Out := r0 + thick
	r1Out := r1 + thick
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), -math.Sin(a0)
		c1, s1 := math.Cos(a1), -math.Sin(a1)

		bo0 := mbtbVec3{c0 * r0Out, y0, s0 * r0Out}
		bo1 := mbtbVec3{c1 * r0Out, y0, s1 * r0Out}
		to0 := mbtbVec3{c0 * r1Out, y1, s0 * r1Out}
		to1 := mbtbVec3{c1 * r1Out, y1, s1 * r1Out}

		bi0 := mbtbVec3{c0 * r0, y0, s0 * r0}
		bi1 := mbtbVec3{c1 * r0, y0, s1 * r0}
		ti0 := mbtbVec3{c0 * r1, y1, s0 * r1}
		ti1 := mbtbVec3{c1 * r1, y1, s1 * r1}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer sloped face
		n0 := mbtbVec3{c0, 0, s0}
		n1 := mbtbVec3{c1, 0, s1}
		mbtbAddTriOutward(bk, bo0, bo1, to1, n0, n1, n1, u0, 0, u1, 0, u1, 1)
		mbtbAddTriOutward(bk, bo0, to1, to0, n0, n1, n0, u0, 0, u1, 1, u0, 1)
		// Top lip
		mbtbAddQuadFlat(bk, to0, to1, ti1, ti0, u0, 0, u1, 1)
		// Bottom lip
		mbtbAddQuadFlat(bk, bi0, bi1, bo1, bo0, u0, 0, u1, 1)
	}
}

// mbtbAddEllipticalWater adds a gently rippled elliptical/superelliptical water surface facing +Y.
func mbtbAddEllipticalWater(bk *mbtbBucket, rx, rz, y, superExp float64, segs, radialRings int) {
	if radialRings < 2 {
		radialRings = 2
	}
	rippleAmp := 0.0028

	rippleY := func(px, pz, rFrac float64) float64 {
		// Smooth concentric + cross ripple that fades to 0 at the tub wall.
		fade := 1.0 - rFrac*rFrac
		return y + fade*rippleAmp*(math.Sin(rFrac*14.0)*0.6+math.Cos(px*11.0)*math.Sin(pz*11.0)*0.4)
	}

	grid := make([][]mbtbVec3, radialRings+1)
	for r := 0; r <= radialRings; r++ {
		frac := float64(r) / float64(radialRings)
		ring := make([]mbtbVec3, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			sx := mbtbSignPow(math.Cos(ang), superExp) * rx * frac
			sz := mbtbSignPow(-math.Sin(ang), superExp) * rz * frac
			ring[i] = mbtbVec3{sx, rippleY(sx, sz, frac), sz}
		}
		grid[r] = ring
	}

	up := mbtbVec3{0, 1, 0}
	center := mbtbVec3{0, rippleY(0, 0, 0), 0}
	for i := 0; i < segs; i++ {
		iNext := (i + 1) % segs
		p1 := grid[1][i]
		p2 := grid[1][iNext]
		fn := p1.Sub(center).Cross(p2.Sub(center)).Norm()
		if fn.y < 0 {
			fn = fn.Mul(-1)
		}
		mbtbAddTriOutward(bk, center, p1, p2, up, fn, fn, 0.5, 0.5, 0.5+p1.x/(2*rx), 0.5+p1.z/(2*rz), 0.5+p2.x/(2*rx), 0.5+p2.z/(2*rz))
	}

	for r := 1; r < radialRings; r++ {
		for i := 0; i < segs; i++ {
			iNext := (i + 1) % segs
			p00 := grid[r][i]
			p10 := grid[r][iNext]
			p11 := grid[r+1][iNext]
			p01 := grid[r+1][i]

			fn := p11.Sub(p00).Cross(p10.Sub(p00)).Norm()
			if fn.y < 0 {
				fn = fn.Mul(-1)
			}
			u00, v00 := 0.5+p00.x/(2*rx), 0.5+p00.z/(2*rz)
			u10, v10 := 0.5+p10.x/(2*rx), 0.5+p10.z/(2*rz)
			u11, v11 := 0.5+p11.x/(2*rx), 0.5+p11.z/(2*rz)
			u01, v01 := 0.5+p01.x/(2*rx), 0.5+p01.z/(2*rz)

			mbtbAddTriOutward(bk, p00, p01, p11, fn, fn, fn, u00, v00, u01, v01, u11, v11)
			mbtbAddTriOutward(bk, p00, p11, p10, fn, fn, fn, u00, v00, u11, v11, u10, v10)
		}
	}
}

// mbtbAddRectangularWater adds a gently rippled rectangular water surface facing +Y.
func mbtbAddRectangularWater(bk *mbtbBucket, sizeX, sizeZ, y float64, segX, segZ int) {
	if segX < 2 {
		segX = 2
	}
	if segZ < 2 {
		segZ = 2
	}
	hx, hz := sizeX*0.5, sizeZ*0.5
	rippleAmp := 0.0025

	pts := make([][]mbtbVec3, segZ+1)
	for j := 0; j <= segZ; j++ {
		fz := float64(j) / float64(segZ)
		z := -hz + fz*sizeZ
		row := make([]mbtbVec3, segX+1)
		for i := 0; i <= segX; i++ {
			fx := float64(i) / float64(segX)
			x := -hx + fx*sizeX
			fade := math.Sin(fx*math.Pi) * math.Sin(fz*math.Pi)
			dy := fade * rippleAmp * (math.Sin(x*10.0)*math.Cos(z*10.0)*0.6 + math.Sin((x+z)*13.0)*0.4)
			row[i] = mbtbVec3{x, y + dy, z}
		}
		pts[j] = row
	}

	for j := 0; j < segZ; j++ {
		v0 := float64(j) / float64(segZ)
		v1 := float64(j+1) / float64(segZ)
		for i := 0; i < segX; i++ {
			u0 := float64(i) / float64(segX)
			u1 := float64(i+1) / float64(segX)

			p00 := pts[j][i]
			p10 := pts[j][i+1]
			p11 := pts[j+1][i+1]
			p01 := pts[j+1][i]

			fn := p01.Sub(p00).Cross(p10.Sub(p00)).Norm()
			if fn.y < 0 {
				fn = fn.Mul(-1)
			}
			mbtbAddTriOutward(bk, p00, p01, p11, fn, fn, fn, u0, v0, u0, v1, u1, v1)
			mbtbAddTriOutward(bk, p00, p11, p10, fn, fn, fn, u0, v0, u1, v1, u1, v0)
		}
	}
}

// ---------------------------------------------------------------------------
// Utility helpers (color conversion, rounding, atomic write)
// ---------------------------------------------------------------------------

func mbtbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbtbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbtbParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mbtbSRGBToLinear(r), mbtbSRGBToLinear(g), mbtbSRGBToLinear(b)}, nil
}

func mbtbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		r := math.Round(v[i]*1e6) / 1e6
		if r == 0 {
			r = 0
		}
		v[i] = r
	}
	return v
}

func mbtbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbathtub-*.tmp")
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
