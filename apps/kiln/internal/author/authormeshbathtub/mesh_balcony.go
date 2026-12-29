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
	mblcDefaultStyle      = "iron"
	mblcDefaultWidth      = 2.6
	mblcDefaultDepth      = 1.1
	mblcDefaultRailHeight = 1.05
	mblcDefaultCorbels    = true
	mblcDefaultDeckColor  = "#b8b0a2"
	mblcDefaultRailColor  = "#26282b"
)

// MeshBalconyOptions configures BuildMeshBalcony and WriteMeshBalconyGLB.
type MeshBalconyOptions struct {
	Style      string
	Width      float64
	Depth      float64
	RailHeight float64
	Corbels    bool
	DeckColor  string
	RailColor  string
}

// DefaultMeshBalconyOptions returns the default modular balcony generator options.
func DefaultMeshBalconyOptions() MeshBalconyOptions {
	return MeshBalconyOptions{
		Style:      mblcDefaultStyle,
		Width:      mblcDefaultWidth,
		Depth:      mblcDefaultDepth,
		RailHeight: mblcDefaultRailHeight,
		Corbels:    mblcDefaultCorbels,
		DeckColor:  mblcDefaultDeckColor,
		RailColor:  mblcDefaultRailColor,
	}
}

// MeshBalconyReport summarizes a BuildMeshBalcony or WriteMeshBalconyGLB run.
type MeshBalconyReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	RailHeight float64    `json:"railHeight"`
	Corbels    bool       `json:"corbels"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mblcNormalizedOpts struct {
	style      string
	width      float64
	depth      float64
	railHeight float64
	corbels    bool
	deckColor  [3]float64
	railColor  [3]float64
}

func mblcNormalizeOptions(opts MeshBalconyOptions) (mblcNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mblcDefaultStyle
	}
	switch style {
	case "iron", "stone", "modern", "fireescape", "medieval":
	default:
		return mblcNormalizedOpts{}, fmt.Errorf("gen mesh balcony: unsupported style %q (want iron, stone, modern, fireescape, or medieval)", opts.Style)
	}

	if !mblcIsFinite(opts.Width) || opts.Width <= 0 {
		return mblcNormalizedOpts{}, fmt.Errorf("gen mesh balcony: width must be finite and > 0, got %v", opts.Width)
	}
	if !mblcIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mblcNormalizedOpts{}, fmt.Errorf("gen mesh balcony: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mblcIsFinite(opts.RailHeight) || opts.RailHeight <= 0 {
		return mblcNormalizedOpts{}, fmt.Errorf("gen mesh balcony: rail-height must be finite and > 0, got %v", opts.RailHeight)
	}

	deckHex := strings.TrimSpace(opts.DeckColor)
	if deckHex == "" {
		deckHex = mblcDefaultDeckColor
	}
	deckColor, err := mblcParseHexRGBLinear(deckHex)
	if err != nil {
		return mblcNormalizedOpts{}, diag.Usagef("-deck-color: %v", err)
	}

	railHex := strings.TrimSpace(opts.RailColor)
	if railHex == "" {
		railHex = mblcDefaultRailColor
	}
	railColor, err := mblcParseHexRGBLinear(railHex)
	if err != nil {
		return mblcNormalizedOpts{}, diag.Usagef("-rail-color: %v", err)
	}

	return mblcNormalizedOpts{
		style:      style,
		width:      opts.Width,
		depth:      opts.Depth,
		railHeight: opts.RailHeight,
		corbels:    opts.Corbels,
		deckColor:  deckColor,
		railColor:  railColor,
	}, nil
}

// BuildMeshBalcony constructs a deterministic wall-mounted modular balcony scene model.
// The back wall plane sits at Z = 0, projecting toward +Z, with the walkable deck floor at Y = 0.
func BuildMeshBalcony(opts MeshBalconyOptions) (*scenemodel.Built, MeshBalconyReport, error) {
	cfg, err := mblcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBalconyReport{}, err
	}

	deckBuf := &mblcMeshBuf{}
	railBuf := &mblcMeshBuf{}
	glassBuf := &mblcMeshBuf{}

	switch cfg.style {
	case "iron":
		mblcBuildIron(cfg, deckBuf, railBuf)
	case "stone":
		mblcBuildStone(cfg, deckBuf, railBuf)
	case "modern":
		mblcBuildModern(cfg, deckBuf, railBuf, glassBuf)
	case "fireescape":
		mblcBuildFireEscape(cfg, deckBuf, railBuf)
	case "medieval":
		mblcBuildMedieval(cfg, deckBuf, railBuf)
	}

	deckMat, railMat, glassMat := mblcBuildMaterials(cfg)

	var parts []scenemodel.Part
	appendPart := func(buf *mblcMeshBuf, mat scenemodel.Material) {
		if len(buf.positions) == 0 || len(buf.indices) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: buf.positions,
				Normals:   buf.normals,
				UVs:       buf.uvs,
				Indices:   buf.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	appendPart(deckBuf, deckMat)
	appendPart(railBuf, railMat)
	if cfg.style == "modern" {
		appendPart(glassBuf, glassMat)
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		pMin, pMax := mblcComputeBounds(p.Mesh.Positions)
		for k := 0; k < 3; k++ {
			if pMin[k] < bMin[k] {
				bMin[k] = pMin[k]
			}
			if pMax[k] > bMax[k] {
				bMax[k] = pMax[k]
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("balcony")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBalconyReport{}, fmt.Errorf("gen mesh balcony: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"balcony": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "balcony",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBalconyReport{
		Style:      cfg.style,
		Width:      cfg.width,
		Depth:      cfg.depth,
		RailHeight: cfg.railHeight,
		Corbels:    cfg.corbels,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mblcCleanVec3(bMin),
		BoundsMax:  mblcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBalconyGLB generates a modular balcony mesh and writes it atomically to outPath.
func WriteMeshBalconyGLB(outPath string, opts MeshBalconyOptions) (MeshBalconyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBalconyReport{}, errors.New("gen mesh balcony: output path is required")
	}

	built, rep, err := BuildMeshBalcony(opts)
	if err != nil {
		return MeshBalconyReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBalconyReport{}, fmt.Errorf("gen mesh balcony: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBalconyReport{}, fmt.Errorf("gen mesh balcony: mkdir: %w", err)
	}
	if err := mblcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBalconyReport{}, fmt.Errorf("gen mesh balcony: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mblcBuildMaterials(cfg mblcNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	var deckMetallic, deckRoughness float32
	var railMetallic, railRoughness float32

	switch cfg.style {
	case "iron":
		deckMetallic, deckRoughness = 0.0, 0.85
		railMetallic, railRoughness = 0.85, 0.35
	case "stone":
		deckMetallic, deckRoughness = 0.0, 0.88
		railMetallic, railRoughness = 0.0, 0.84
	case "modern":
		deckMetallic, deckRoughness = 0.0, 0.76
		railMetallic, railRoughness = 0.88, 0.25
	case "fireescape":
		deckMetallic, deckRoughness = 0.82, 0.44
		railMetallic, railRoughness = 0.86, 0.38
	case "medieval":
		deckMetallic, deckRoughness = 0.0, 0.86
		railMetallic, railRoughness = 0.0, 0.80
	}

	deckMat := scenemodel.Material{
		Name: "deck",
		BaseColor: math3d.Vec4{
			X: float32(cfg.deckColor[0]),
			Y: float32(cfg.deckColor[1]),
			Z: float32(cfg.deckColor[2]),
			W: 1.0,
		},
		Roughness: deckRoughness,
		Metallic:  deckMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	railMat := scenemodel.Material{
		Name: "rail",
		BaseColor: math3d.Vec4{
			X: float32(cfg.railColor[0]),
			Y: float32(cfg.railColor[1]),
			Z: float32(cfg.railColor[2]),
			W: 1.0,
		},
		Roughness: railRoughness,
		Metallic:  railMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	// Safety glass tint for modern style: cool architectural tint blended lightly with rail color.
	glassR := 0.38*0.75 + cfg.railColor[0]*0.25
	glassG := 0.62*0.75 + cfg.railColor[1]*0.25
	glassB := 0.72*0.75 + cfg.railColor[2]*0.25
	glassMat := scenemodel.Material{
		Name: "glass",
		BaseColor: math3d.Vec4{
			X: float32(glassR),
			Y: float32(glassG),
			Z: float32(glassB),
			W: 0.35,
		},
		Roughness:   0.08,
		Metallic:    0.0,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	return deckMat, railMat, glassMat
}

// mblcBuildIron builds a Parisian/European cantilevered stone slab balcony with sculpted corbels,
// wrought-iron vertical picket railing, upper decorative scroll rings, and molded handrail.
func mblcBuildIron(cfg mblcNormalizedOpts, deckBuf, railBuf *mblcMeshBuf) {
	w, d, rh := cfg.width, cfg.depth, cfg.railHeight
	hw := w * 0.5

	slabT := math.Min(0.16, math.Max(0.06, d*0.14))
	corniceStep := math.Min(0.035, d*0.04)

	// Main stone deck slab (top at Y = 0, back wall at Z = 0).
	deckBuf.AddBox(-hw, -slabT*0.62, 0, hw, 0, d)
	// Lower stepped cornice soffit.
	deckBuf.AddBox(-hw+corniceStep, -slabT, 0, hw-corniceStep, -slabT*0.62, math.Max(d-corniceStep, d*0.5))

	if cfg.corbels {
		corbelCount := mblcCorbelCount(w, 2)
		corbelW := math.Min(0.16, w*0.08)
		corbelH := math.Min(0.42, math.Max(0.16, d*0.38))
		corbelD := math.Min(d*0.82, d-corniceStep)
		for i := 0; i < corbelCount; i++ {
			cx := mblcCorbelX(hw, corbelW, i, corbelCount)
			mblcAddSteppedCorbel(deckBuf, cx, -slabT, corbelW, corbelH, corbelD, 5)
		}
	}

	// Wrought-iron railing inset slightly from the stone edge.
	inset := math.Min(0.05, math.Min(w, d)*0.08)
	rx := hw - inset
	rz := d - inset
	if rx <= 0.02 {
		rx = hw * 0.85
	}
	if rz <= 0.02 {
		rz = d * 0.85
	}

	postW := math.Min(0.036, math.Min(w, d)*0.04)
	railT := math.Min(0.026, rh*0.04)
	handrailW := postW * 1.45
	handrailH := math.Min(0.04, rh*0.05)
	botRailY := math.Min(0.07, rh*0.10)
	friezeH := math.Min(0.16, rh*0.18)
	midRailY := rh - handrailH - friezeH
	if midRailY <= botRailY+railT*2 {
		midRailY = (botRailY + rh - handrailH) * 0.65
	}

	// Corner and wall-mounted iron posts with ball finials.
	finR := postW * 0.65
	wallPostZ := math.Max(postW*0.5, finR)
	posts := [][2]float64{
		{-rx, wallPostZ},
		{rx, wallPostZ},
		{-rx, rz},
		{rx, rz},
	}
	// Intermediate front posts for wide balconies.
	frontPanels := int(math.Max(1, math.Round((2*rx)/1.1)))
	for i := 1; i < frontPanels; i++ {
		px := -rx + (2*rx)*float64(i)/float64(frontPanels)
		posts = append(posts, [2]float64{px, rz})
	}
	for _, p := range posts {
		railBuf.AddBox(p[0]-postW*0.5, 0, p[1]-postW*0.5, p[0]+postW*0.5, rh, p[1]+postW*0.5)
		// Finial cap at top of post.
		mblcAddCylinderY(railBuf, p[0], rh, rh+finR*1.4, p[1], finR, finR*0.3, 8)
	}

	// Top handrail (front and both sides, touching Z = 0).
	railBuf.AddBox(-rx-handrailW*0.5, rh-handrailH, rz-handrailW*0.5, rx+handrailW*0.5, rh, rz+handrailW*0.5)
	railBuf.AddBox(-rx-handrailW*0.5, rh-handrailH, 0, -rx+handrailW*0.5, rh, rz)
	railBuf.AddBox(rx-handrailW*0.5, rh-handrailH, 0, rx+handrailW*0.5, rh, rz)

	// Bottom and upper frieze rails.
	for _, y := range []float64{botRailY, midRailY} {
		railBuf.AddBox(-rx, y, rz-railT*0.5, rx, y+railT, rz+railT*0.5)
		railBuf.AddBox(-rx-railT*0.5, y, 0, -rx+railT*0.5, y+railT, rz)
		railBuf.AddBox(rx-railT*0.5, y, 0, rx+railT*0.5, y+railT, rz)
	}

	// Vertical wrought-iron pickets along front and sides.
	picketT := math.Min(0.014, postW*0.5)
	frontSpan := 2 * rx
	frontCount := int(math.Max(4, math.Round(frontSpan/0.11)))
	for i := 1; i < frontCount; i++ {
		px := -rx + frontSpan*float64(i)/float64(frontCount)
		railBuf.AddBox(px-picketT*0.5, botRailY+railT, rz-picketT*0.5, px+picketT*0.5, rh-handrailH, rz+picketT*0.5)
	}
	sideCount := int(math.Max(2, math.Round(rz/0.11)))
	for i := 1; i < sideCount; i++ {
		pz := rz * float64(i) / float64(sideCount)
		railBuf.AddBox(-rx-picketT*0.5, botRailY+railT, pz-picketT*0.5, -rx+picketT*0.5, rh-handrailH, pz+picketT*0.5)
		railBuf.AddBox(rx-picketT*0.5, botRailY+railT, pz-picketT*0.5, rx+picketT*0.5, rh-handrailH, pz+picketT*0.5)
	}

	// Decorative scroll diamonds in the upper frieze band along the front.
	friezeCenterY := (midRailY + railT + rh - handrailH) * 0.5
	friezeHalf := math.Max(0.015, ((rh-handrailH)-(midRailY+railT))*0.42)
	ringCount := int(math.Max(3, math.Round(frontSpan/0.22)))
	stepX := frontSpan / float64(ringCount)
	for i := 0; i < ringCount; i++ {
		cx := -rx + (float64(i)+0.5)*stepX
		rHalfX := math.Min(stepX*0.36, friezeHalf)
		topPt := [3]float64{cx, friezeCenterY + friezeHalf, rz}
		botPt := [3]float64{cx, friezeCenterY - friezeHalf, rz}
		leftPt := [3]float64{cx - rHalfX, friezeCenterY, rz}
		rightPt := [3]float64{cx + rHalfX, friezeCenterY, rz}
		mblcAddStrutBetween(railBuf, topPt, rightPt, picketT*0.85, picketT*0.85)
		mblcAddStrutBetween(railBuf, rightPt, botPt, picketT*0.85, picketT*0.85)
		mblcAddStrutBetween(railBuf, botPt, leftPt, picketT*0.85, picketT*0.85)
		mblcAddStrutBetween(railBuf, leftPt, topPt, picketT*0.85, picketT*0.85)
	}
}

// mblcBuildStone builds a Renaissance/classical carved stone balustrade balcony with molded cornice slab,
// stone corbels, corner plinth piers, and turned lathe-profile stone balusters.
func mblcBuildStone(cfg mblcNormalizedOpts, deckBuf, railBuf *mblcMeshBuf) {
	w, d, rh := cfg.width, cfg.depth, cfg.railHeight
	hw := w * 0.5

	slabT := math.Min(0.24, math.Max(0.08, d*0.20))
	mould1 := math.Min(0.045, d*0.05)
	mould2 := math.Min(0.09, d*0.10)

	// Three-tier classical cornice slab (top at Y = 0, back at Z = 0).
	deckBuf.AddBox(-hw, -slabT*0.42, 0, hw, 0, d)
	deckBuf.AddBox(-hw+mould1, -slabT*0.72, 0, hw-mould1, -slabT*0.42, math.Max(d-mould1, d*0.5))
	deckBuf.AddBox(-hw+mould2, -slabT, 0, hw-mould2, -slabT*0.72, math.Max(d-mould2, d*0.4))

	if cfg.corbels {
		corbelCount := mblcCorbelCount(w, 2)
		corbelW := math.Min(0.22, w*0.10)
		corbelH := math.Min(0.48, math.Max(0.18, d*0.42))
		corbelD := math.Min(d*0.80, d-mould2)
		for i := 0; i < corbelCount; i++ {
			cx := mblcCorbelX(hw, corbelW, i, corbelCount)
			mblcAddSteppedCorbel(deckBuf, cx, -slabT, corbelW, corbelH, corbelD, 6)
		}
	}

	// Balustrade geometry.
	pierW := math.Min(0.22, math.Min(w, d)*0.22)
	inset := pierW * 0.55
	rx := hw - inset
	rz := d - inset
	if rx <= pierW*0.5 {
		rx = hw * 0.78
	}
	if rz <= pierW*0.5 {
		rz = d * 0.78
	}

	plinthH := math.Min(0.14, rh*0.16)
	copingH := math.Min(0.12, rh*0.14)
	railW := pierW * 0.72
	copingW := pierW * 0.92

	// Corner and wall-adjacent stone plinth piers with base & cap moldings.
	pierPts := [][2]float64{
		{-rx, pierW * 0.5},
		{rx, pierW * 0.5},
		{-rx, rz},
		{rx, rz},
	}
	if w >= 3.2 {
		pierPts = append(pierPts, [2]float64{0, rz})
	}
	for _, p := range pierPts {
		hp := pierW * 0.5
		// Base molding
		railBuf.AddBox(p[0]-hp*1.08, 0, math.Max(0, p[1]-hp*1.08), p[0]+hp*1.08, plinthH*0.85, p[1]+hp*1.08)
		// Pier shaft
		railBuf.AddBox(p[0]-hp, plinthH*0.85, math.Max(0, p[1]-hp), p[0]+hp, rh-copingH*0.7, p[1]+hp)
		// Cap molding
		railBuf.AddBox(p[0]-hp*1.12, rh-copingH*0.7, math.Max(0, p[1]-hp*1.12), p[0]+hp*1.12, rh+copingH*0.18, p[1]+hp*1.12)
	}

	// Continuous bottom stone plinth rail and top molded coping rail.
	railBuf.AddBox(-rx, 0, rz-railW*0.5, rx, plinthH, rz+railW*0.5)
	railBuf.AddBox(-rx-railW*0.5, 0, 0, -rx+railW*0.5, plinthH, rz)
	railBuf.AddBox(rx-railW*0.5, 0, 0, rx+railW*0.5, plinthH, rz)

	railBuf.AddBox(-rx-copingW*0.5, rh-copingH, rz-copingW*0.5, rx+copingW*0.5, rh, rz+copingW*0.5)
	railBuf.AddBox(-rx-copingW*0.5, rh-copingH, 0, -rx+copingW*0.5, rh, rz)
	railBuf.AddBox(rx-copingW*0.5, rh-copingH, 0, rx+copingW*0.5, rh, rz)

	// Turned classical stone balusters along front and sides.
	balY0 := plinthH
	balY1 := rh - copingH
	balR := math.Min(0.055, railW*0.42)
	if balY1 > balY0+0.05 {
		// Front balusters
		frontStart := -rx + pierW*0.65
		frontEnd := rx - pierW*0.65
		if frontEnd > frontStart+balR*2 {
			span := frontEnd - frontStart
			count := int(math.Max(2, math.Round(span/0.24)))
			for i := 0; i < count; i++ {
				t := (float64(i) + 0.5) / float64(count)
				bx := frontStart + span*t
				if w >= 3.2 && math.Abs(bx) < pierW*0.75 {
					continue
				}
				mblcAddTurnedBaluster(railBuf, bx, balY0, balY1, rz, balR, 10)
			}
		}

		// Side balusters
		sideStart := pierW * 1.15
		sideEnd := rz - pierW*0.65
		if sideEnd > sideStart+balR*2 {
			span := sideEnd - sideStart
			count := int(math.Max(1, math.Round(span/0.24)))
			for i := 0; i < count; i++ {
				t := (float64(i) + 0.5) / float64(count)
				bz := sideStart + span*t
				mblcAddTurnedBaluster(railBuf, -rx, balY0, balY1, bz, balR, 10)
				mblcAddTurnedBaluster(railBuf, rx, balY0, balY1, bz, balR, 10)
			}
		}
	}
}

// mblcBuildModern builds a contemporary cantilevered concrete slab balcony with slim brushed-steel
// posts, handrail, mounting clamps, and translucent tinted safety-glass balustrade panels.
func mblcBuildModern(cfg mblcNormalizedOpts, deckBuf, railBuf, glassBuf *mblcMeshBuf) {
	w, d, rh := cfg.width, cfg.depth, cfg.railHeight
	hw := w * 0.5

	slabT := math.Min(0.18, math.Max(0.07, d*0.15))
	lipH := slabT * 0.25
	lipInset := math.Min(0.03, d*0.04)

	// Crisp cantilevered concrete slab with recessed underside drip-edge.
	deckBuf.AddBox(-hw, -slabT+lipH, 0, hw, 0, d)
	deckBuf.AddBox(-hw+lipInset, -slabT, 0, hw-lipInset, -slabT+lipH, math.Max(d-lipInset, d*0.5))

	if cfg.corbels {
		// Sleek tapered architectural steel/concrete support fins underneath.
		finCount := mblcCorbelCount(w, 2)
		finW := math.Min(0.08, w*0.04)
		finH := math.Min(0.28, math.Max(0.12, d*0.26))
		finD := d * 0.85
		for i := 0; i < finCount; i++ {
			cx := mblcCorbelX(hw, finW, i, finCount)
			mblcAddSteppedCorbel(deckBuf, cx, -slabT, finW, finH, finD, 3)
		}
	}

	inset := math.Min(0.055, math.Min(w, d)*0.08)
	rx := hw - inset
	rz := d - inset
	if rx <= 0.02 {
		rx = hw * 0.85
	}
	if rz <= 0.02 {
		rz = d * 0.85
	}

	postW := math.Min(0.038, math.Min(w, d)*0.04)
	handrailW := postW * 1.35
	handrailH := math.Min(0.038, rh*0.045)
	glassGapBot := math.Min(0.06, rh*0.08)
	glassGapTop := handrailH + math.Min(0.04, rh*0.05)
	glassT := math.Min(0.016, postW*0.5)

	// Front posts evenly spaced.
	frontSegs := int(math.Max(2, math.Round((2*rx)/0.95)))
	frontPostX := make([]float64, frontSegs+1)
	for i := 0; i <= frontSegs; i++ {
		px := -rx + (2*rx)*float64(i)/float64(frontSegs)
		frontPostX[i] = px
		railBuf.AddBox(px-postW*0.5, 0, rz-postW*0.5, px+postW*0.5, rh-handrailH, rz+postW*0.5)
	}
	// Wall-side posts at Z = postW*0.5.
	railBuf.AddBox(-rx-postW*0.5, 0, 0, -rx+postW*0.5, rh-handrailH, postW)
	railBuf.AddBox(rx-postW*0.5, 0, 0, rx+postW*0.5, rh-handrailH, postW)

	// Continuous slim brushed-steel handrail along front and sides.
	railBuf.AddBox(-rx-handrailW*0.5, rh-handrailH, rz-handrailW*0.5, rx+handrailW*0.5, rh, rz+handrailW*0.5)
	railBuf.AddBox(-rx-handrailW*0.5, rh-handrailH, 0, -rx+handrailW*0.5, rh, rz)
	railBuf.AddBox(rx-handrailW*0.5, rh-handrailH, 0, rx+handrailW*0.5, rh, rz)

	// Lower steel shoe channel for glass retention.
	shoeH := glassGapBot * 0.55
	railBuf.AddBox(-rx, 0, rz-postW*0.45, rx, shoeH, rz+postW*0.45)
	railBuf.AddBox(-rx-postW*0.45, 0, 0, -rx+postW*0.45, shoeH, rz)
	railBuf.AddBox(rx-postW*0.45, 0, 0, rx+postW*0.45, shoeH, rz)

	// Safety-glass balustrade panels between posts + glass clamps.
	gy0 := glassGapBot
	gy1 := rh - glassGapTop
	if gy1 > gy0+0.02 {
		clampS := postW * 0.85
		clampY1 := gy0 + (gy1-gy0)*0.20
		clampY2 := gy0 + (gy1-gy0)*0.80

		for i := 0; i < frontSegs; i++ {
			x0 := frontPostX[i] + postW*0.55
			x1 := frontPostX[i+1] - postW*0.55
			if x1 > x0+0.01 {
				glassBuf.AddBox(x0, gy0, rz-glassT*0.5, x1, gy1, rz+glassT*0.5)
				for _, cy := range []float64{clampY1, clampY2} {
					railBuf.AddBox(x0-clampS*0.4, cy-clampS*0.5, rz-postW*0.55, x0+clampS*0.5, cy+clampS*0.5, rz+postW*0.55)
					railBuf.AddBox(x1-clampS*0.5, cy-clampS*0.5, rz-postW*0.55, x1+clampS*0.4, cy+clampS*0.5, rz+postW*0.55)
				}
			}
		}

		// Left and right side glass panels.
		sz0 := postW * 1.1
		sz1 := rz - postW*0.55
		if sz1 > sz0+0.01 {
			glassBuf.AddBox(-rx-glassT*0.5, gy0, sz0, -rx+glassT*0.5, gy1, sz1)
			glassBuf.AddBox(rx-glassT*0.5, gy0, sz0, rx+glassT*0.5, gy1, sz1)
			for _, cy := range []float64{clampY1, clampY2} {
				railBuf.AddBox(-rx-postW*0.55, cy-clampS*0.5, sz0-clampS*0.3, -rx+postW*0.55, cy+clampS*0.5, sz0+clampS*0.5)
				railBuf.AddBox(-rx-postW*0.55, cy-clampS*0.5, sz1-clampS*0.5, -rx+postW*0.55, cy+clampS*0.5, sz1+clampS*0.3)
				railBuf.AddBox(rx-postW*0.55, cy-clampS*0.5, sz0-clampS*0.3, rx+postW*0.55, cy+clampS*0.5, sz0+clampS*0.5)
				railBuf.AddBox(rx-postW*0.55, cy-clampS*0.5, sz1-clampS*0.5, rx+postW*0.55, cy+clampS*0.5, sz1+clampS*0.3)
			}
		}
	}
}

// mblcBuildFireEscape builds an urban industrial steel-grate fire-escape landing platform
// with steel wall-mount diagonal struts, safety railing, and a compact side stair drop stub.
func mblcBuildFireEscape(cfg mblcNormalizedOpts, deckBuf, railBuf *mblcMeshBuf) {
	w, d, rh := cfg.width, cfg.depth, cfg.railHeight
	hw := w * 0.5

	frameH := math.Min(0.11, math.Max(0.05, d*0.09))
	frameT := math.Min(0.045, math.Min(w, d)*0.06)

	// Perimeter C-channel steel frame (top flush at Y = 0, back wall at Z = 0).
	deckBuf.AddBox(-hw, -frameH, 0, hw, 0, frameT)                // Wall ledger channel
	deckBuf.AddBox(-hw, -frameH, d-frameT, hw, 0, d)              // Front channel
	deckBuf.AddBox(-hw, -frameH, frameT, -hw+frameT, 0, d-frameT) // Left channel
	deckBuf.AddBox(hw-frameT, -frameH, frameT, hw, 0, d-frameT)   // Right channel

	// Open steel-grate slats across the platform floor (top flush at Y = 0).
	slatT := math.Min(0.025, frameH*0.45)
	slatW := math.Min(0.022, d*0.03)
	innerZ0, innerZ1 := frameT, d-frameT
	if innerZ1 > innerZ0+slatW {
		nSlats := int(math.Max(4, math.Round((innerZ1-innerZ0)/0.075)))
		for i := 0; i < nSlats; i++ {
			t := (float64(i) + 0.5) / float64(nSlats)
			z := innerZ0 + (innerZ1-innerZ0)*t
			deckBuf.AddBox(-hw+frameT, -slatT, z-slatW*0.5, hw-frameT, 0, z+slatW*0.5)
		}
	}
	// Cross bearer bars under the grate.
	nBearers := int(math.Max(3, math.Round(w/0.55)))
	for i := 1; i < nBearers; i++ {
		bx := -hw + w*float64(i)/float64(nBearers)
		deckBuf.AddBox(bx-slatW*0.5, -frameH*0.8, frameT, bx+slatW*0.5, -slatT, d-frameT)
	}

	if cfg.corbels {
		// Diagonal steel wall-mount struts + wall gusset plates.
		strutCount := mblcCorbelCount(w, 2)
		strutT := math.Min(0.045, w*0.03)
		strutDrop := math.Min(0.65, math.Max(0.24, d*0.58))
		for i := 0; i < strutCount; i++ {
			cx := mblcCorbelX(hw, strutT*2.5, i, strutCount)
			// Vertical wall mounting plate at Z = 0.
			deckBuf.AddBox(cx-strutT*1.2, -strutDrop-strutT, 0, cx+strutT*1.2, -frameH, strutT*0.7)
			// Angled diagonal strut from wall to front underside.
			pWall := [3]float64{cx, -strutDrop, strutT * 0.5}
			pFront := [3]float64{cx, -frameH * 0.65, d * 0.88}
			mblcAddStrutBetween(deckBuf, pWall, pFront, strutT, strutT)
		}
	}

	// Side stair drop stub descending on the +X side (stays within Z >= 0).
	stairW := math.Min(0.42, d*0.48)
	stairZ0 := math.Max(frameT, d-frameT-stairW)
	stairZ1 := d - frameT
	stairDrop := math.Min(0.55, math.Max(0.24, d*0.48))
	stairRun := math.Min(0.52, math.Max(0.24, w*0.22))
	if stairZ1 > stairZ0+0.08 {
		strT := math.Min(0.035, frameT)
		for _, sz := range []float64{stairZ0, stairZ1} {
			pTop := [3]float64{hw, -frameH * 0.5, sz}
			pBot := [3]float64{hw + stairRun, -stairDrop, sz}
			mblcAddStrutBetween(deckBuf, pTop, pBot, strT*1.6, strT*0.7)
		}
		// 3 descending steel grate treads.
		const treadCount = 3
		treadD := stairRun / float64(treadCount+1)
		for i := 1; i <= treadCount; i++ {
			t := float64(i) / float64(treadCount+1)
			tx := hw + stairRun*t
			ty := -frameH*0.5 - (stairDrop-frameH*0.5)*t
			deckBuf.AddBox(tx-treadD*0.55, ty-slatT*0.8, stairZ0, tx+treadD*0.55, ty, stairZ1)
		}
	}

	// Industrial steel safety railing.
	postW := math.Min(0.032, math.Min(w, d)*0.04)
	barT := math.Min(0.022, postW*0.75)
	rx := hw - postW*0.5
	rz := d - postW*0.5

	// Corner and mid posts.
	railBuf.AddBox(-rx-postW*0.5, 0, 0, -rx+postW*0.5, rh, postW)
	railBuf.AddBox(rx-postW*0.5, 0, 0, rx+postW*0.5, rh, postW)
	railBuf.AddBox(-rx-postW*0.5, 0, rz-postW*0.5, -rx+postW*0.5, rh, rz+postW*0.5)
	railBuf.AddBox(rx-postW*0.5, 0, rz-postW*0.5, rx+postW*0.5, rh, rz+postW*0.5)
	frontPosts := int(math.Max(2, math.Round(w/1.0)))
	for i := 1; i < frontPosts; i++ {
		px := -rx + (2*rx)*float64(i)/float64(frontPosts)
		railBuf.AddBox(px-postW*0.5, 0, rz-postW*0.5, px+postW*0.5, rh, rz+postW*0.5)
	}

	// Horizontal safety rails (top + 2 mid-rails + toe-kick).
	for _, frac := range []float64{0.12, 0.45, 0.75, 1.0} {
		ry := rh * frac
		railBuf.AddBox(-rx, ry-barT, rz-barT*0.5, rx, ry, rz+barT*0.5)
		railBuf.AddBox(-rx-barT*0.5, ry-barT, 0, -rx+barT*0.5, ry, rz)
		// Right side rail stops at the stair opening for realistic access.
		if stairZ0 > postW*1.5 {
			railBuf.AddBox(rx-barT*0.5, ry-barT, 0, rx+barT*0.5, ry, stairZ0)
		}
	}
	if stairZ0 > postW*1.5 {
		railBuf.AddBox(rx-postW*0.5, 0, stairZ0-postW*0.5, rx+postW*0.5, rh, stairZ0+postW*0.5)
	}

	// Vertical safety pickets along front and left side.
	picketT := math.Min(0.013, barT*0.65)
	nFrontP := int(math.Max(4, math.Round((2*rx)/0.14)))
	for i := 1; i < nFrontP; i++ {
		px := -rx + (2*rx)*float64(i)/float64(nFrontP)
		railBuf.AddBox(px-picketT*0.5, rh*0.12, rz-picketT*0.5, px+picketT*0.5, rh-barT, rz+picketT*0.5)
	}
	nSideP := int(math.Max(2, math.Round(rz/0.14)))
	for i := 1; i < nSideP; i++ {
		pz := rz * float64(i) / float64(nSideP)
		railBuf.AddBox(-rx-picketT*0.5, rh*0.12, pz-picketT*0.5, -rx+picketT*0.5, rh-barT, pz+picketT*0.5)
	}
}

// mblcBuildMedieval builds a half-timbered RPG overhanging wooden balcony deck with cantilevered
// floor joists, plank decking, angled oak knee-braces, and a heavy carved timber X-brace balustrade.
func mblcBuildMedieval(cfg mblcNormalizedOpts, deckBuf, railBuf *mblcMeshBuf) {
	w, d, rh := cfg.width, cfg.depth, cfg.railHeight
	hw := w * 0.5

	plankT := math.Min(0.055, math.Max(0.025, d*0.05))
	joistH := math.Min(0.14, math.Max(0.06, d*0.12))
	joistW := math.Min(0.11, math.Max(0.04, w*0.045))
	seam := math.Min(0.008, d*0.01)

	// Individual oak deck planks running along X (top surface at Y = 0, Z in [0, d]).
	nPlanks := int(math.Max(3, math.Round(d/0.18)))
	plankD := d / float64(nPlanks)
	for i := 0; i < nPlanks; i++ {
		z0 := float64(i) * plankD
		z1 := z0 + plankD - seam
		if i == nPlanks-1 {
			z1 = d
		}
		if z1 <= z0+0.005 {
			z1 = z0 + plankD
		}
		deckBuf.AddBox(-hw, -plankT, z0, hw, 0, z1)
	}

	// Wall ledger beam and front fascia timber beneath the planks.
	deckBuf.AddBox(-hw, -plankT-joistH, 0, hw, -plankT, joistW)
	deckBuf.AddBox(-hw, -plankT-joistH, math.Max(0, d-joistW*1.2), hw, -plankT, d-joistW*0.2)

	// Cantilevered floor joists projecting from Z = 0 to Z = d.
	joistCount := mblcCorbelCount(w, 3)
	for i := 0; i < joistCount; i++ {
		jx := mblcCorbelX(hw, joistW, i, joistCount)
		deckBuf.AddBox(jx-joistW*0.5, -plankT-joistH, 0, jx+joistW*0.5, -plankT, d)
	}

	if cfg.corbels {
		// Heavy angled oak knee-braces + vertical wall-post stubs.
		braceCount := mblcCorbelCount(w, 2)
		braceT := math.Min(0.11, math.Max(0.045, w*0.045))
		braceDrop := math.Min(0.68, math.Max(0.26, d*0.60))
		for i := 0; i < braceCount; i++ {
			bx := mblcCorbelX(hw, braceT*1.6, i, braceCount)
			// Vertical wall post at Z = 0.
			deckBuf.AddBox(bx-braceT*0.5, -plankT-joistH-braceDrop, 0, bx+braceT*0.5, -plankT-joistH, braceT)
			// Diagonal oak knee-brace from wall post to front joist underside.
			pWall := [3]float64{bx, -plankT - joistH - braceDrop*0.85, braceT * 0.5}
			pOut := [3]float64{bx, -plankT - joistH*0.7, d * 0.82}
			mblcAddStrutBetween(deckBuf, pWall, pOut, braceT, braceT)
		}
	}

	// Heavy carved timber balustrade.
	postW := math.Min(0.11, math.Min(w, d)*0.11)
	railH := math.Min(0.085, rh*0.10)
	railW := postW * 0.92
	rx := hw - postW*0.55
	rz := d - postW*0.55
	if rx <= postW*0.5 {
		rx = hw * 0.82
	}
	if rz <= postW*0.5 {
		rz = d * 0.82
	}

	// Corner, wall, and intermediate timber newel posts with pyramidal caps.
	frontBays := int(math.Max(2, math.Round((2*rx)/0.95)))
	frontPostX := make([]float64, frontBays+1)
	for i := 0; i <= frontBays; i++ {
		px := -rx + (2*rx)*float64(i)/float64(frontBays)
		frontPostX[i] = px
		mblcAddTimberPost(railBuf, px, rz, postW, rh)
	}
	mblcAddTimberPost(railBuf, -rx, postW*0.5, postW, rh)
	mblcAddTimberPost(railBuf, rx, postW*0.5, postW, rh)

	// Bottom sill rail and heavy top handrail.
	botY := math.Min(0.08, rh*0.10)
	railBuf.AddBox(-rx, botY, rz-railW*0.42, rx, botY+railH*0.75, rz+railW*0.42)
	railBuf.AddBox(-rx-railW*0.42, botY, 0, -rx+railW*0.42, botY+railH*0.75, rz)
	railBuf.AddBox(rx-railW*0.42, botY, 0, rx+railW*0.42, botY+railH*0.75, rz)

	topCapW := postW * 1.25
	railBuf.AddBox(-rx-topCapW*0.5, rh-railH, rz-topCapW*0.5, rx+topCapW*0.5, rh, rz+topCapW*0.5)
	railBuf.AddBox(-rx-topCapW*0.5, rh-railH, 0, -rx+topCapW*0.5, rh, rz)
	railBuf.AddBox(rx-topCapW*0.5, rh-railH, 0, rx+topCapW*0.5, rh, rz)

	// Timber X-brace infill panels in each front bay and side bay.
	inY0 := botY + railH*0.75
	inY1 := rh - railH
	braceT := math.Min(0.055, postW*0.55)
	if inY1 > inY0+0.06 {
		for i := 0; i < frontBays; i++ {
			x0 := frontPostX[i] + postW*0.45
			x1 := frontPostX[i+1] - postW*0.45
			if x1 > x0+0.04 {
				mblcAddStrutBetween(railBuf, [3]float64{x0, inY0, rz}, [3]float64{x1, inY1, rz}, braceT, braceT*0.75)
				mblcAddStrutBetween(railBuf, [3]float64{x0, inY1, rz}, [3]float64{x1, inY0, rz}, braceT, braceT*0.75)
				// Central vertical mullion in each bay.
				mx := (x0 + x1) * 0.5
				railBuf.AddBox(mx-braceT*0.4, inY0, rz-braceT*0.35, mx+braceT*0.4, inY1, rz+braceT*0.35)
			}
		}

		sz0 := postW * 0.95
		sz1 := rz - postW*0.45
		if sz1 > sz0+0.04 {
			mblcAddStrutBetween(railBuf, [3]float64{-rx, inY0, sz0}, [3]float64{-rx, inY1, sz1}, braceT*0.75, braceT)
			mblcAddStrutBetween(railBuf, [3]float64{-rx, inY1, sz0}, [3]float64{-rx, inY0, sz1}, braceT*0.75, braceT)
			mblcAddStrutBetween(railBuf, [3]float64{rx, inY0, sz0}, [3]float64{rx, inY1, sz1}, braceT*0.75, braceT)
			mblcAddStrutBetween(railBuf, [3]float64{rx, inY1, sz0}, [3]float64{rx, inY0, sz1}, braceT*0.75, braceT)
		}
	}
}

func mblcCorbelCount(width float64, minCount int) int {
	n := int(math.Round(width/1.2)) + 1
	if n < minCount {
		n = minCount
	}
	if n > 8 {
		n = 8
	}
	return n
}

func mblcCorbelX(hw, elemW float64, idx, count int) float64 {
	if count <= 1 {
		return 0
	}
	margin := math.Min(hw*0.35, math.Max(elemW*1.2, hw*0.18))
	span := 2 * (hw - margin)
	if span <= 0 {
		return 0
	}
	return -(hw - margin) + span*float64(idx)/float64(count-1)
}

// mblcAddSteppedCorbel adds a sculpted stepped architectural corbel bracket anchored at Z = 0,
// descending from topY down to topY - height.
func mblcAddSteppedCorbel(buf *mblcMeshBuf, cx, topY, width, height, depth float64, steps int) {
	if steps < 2 || width <= 0 || height <= 0 || depth <= 0 {
		return
	}
	hw := width * 0.5
	stepH := height / float64(steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		// S-curve taper from full depth at top to narrow wall console at bottom.
		frac := 1.0 - 0.72*math.Pow(t, 0.85)
		d := math.Max(depth*0.18, depth*frac)
		y1 := topY - float64(i)*stepH
		y0 := y1 - stepH
		buf.AddBox(cx-hw, y0, 0, cx+hw, y1, d)
	}
}

func mblcAddTimberPost(buf *mblcMeshBuf, cx, cz, postW, rh float64) {
	hp := postW * 0.5
	z0 := math.Max(0, cz-hp)
	z1 := z0 + postW
	buf.AddBox(cx-hp, 0, z0, cx+hp, rh+postW*0.18, z1)
	// Stepped pyramidal timber cap.
	capW := postW * 1.18
	hc := capW * 0.5
	cz0 := math.Max(0, cz-hc)
	cz1 := cz0 + capW
	buf.AddBox(cx-hc, rh+postW*0.18, cz0, cx+hc, rh+postW*0.34, cz1)
	buf.AddBox(cx-hp*0.65, rh+postW*0.34, math.Max(0, cz-hp*0.65), cx+hp*0.65, rh+postW*0.50, math.Max(0, cz-hp*0.65)+postW*0.65)
}

// mblcAddTurnedBaluster builds a classical vase-profile revolved stone baluster centered at (cx, cz)
// from y0 to y1.
func mblcAddTurnedBaluster(buf *mblcMeshBuf, cx, y0, y1, cz, maxR float64, segs int) {
	h := y1 - y0
	if h <= 1e-4 || maxR <= 1e-4 || segs < 6 {
		return
	}
	// Normalized (yFrac, radiusFrac) lathe profile for a Renaissance vase baluster.
	profile := [][2]float64{
		{0.00, 0.92},
		{0.08, 0.92},
		{0.14, 0.62},
		{0.26, 0.96},
		{0.42, 1.00},
		{0.60, 0.66},
		{0.76, 0.50},
		{0.88, 0.72},
		{0.93, 0.88},
		{1.00, 0.88},
	}
	mblcAddLatheY(buf, cx, y0, h, cz, maxR, profile, segs)
}

func mblcAddCylinderY(buf *mblcMeshBuf, cx, y0, y1, cz, rBot, rTop float64, segs int) {
	h := y1 - y0
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) || segs < 4 {
		return
	}
	maxR := math.Max(rBot, rTop)
	profile := [][2]float64{
		{0.0, rBot / maxR},
		{1.0, rTop / maxR},
	}
	mblcAddLatheY(buf, cx, y0, h, cz, maxR, profile, segs)
}

func mblcAddLatheY(buf *mblcMeshBuf, cx, y0, h, cz, maxR float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 || h <= 0 || maxR <= 0 {
		return
	}
	for j := 0; j < len(profile)-1; j++ {
		ya := y0 + h*profile[j][0]
		yb := y0 + h*profile[j+1][0]
		ra := maxR * profile[j][1]
		rb := maxR * profile[j+1][1]
		if ra <= 1e-6 && rb <= 1e-6 {
			continue
		}
		v0, v1 := profile[j][0]*h, profile[j+1][0]*h
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			a0 := u0 * 2.0 * math.Pi
			a1 := u1 * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p0 := [3]float64{cx + ra*c0, ya, cz + ra*s0}
			p1 := [3]float64{cx + rb*c0, yb, cz + rb*s0}
			p2 := [3]float64{cx + rb*c1, yb, cz + rb*s1}
			p3 := [3]float64{cx + ra*c1, ya, cz + ra*s1}
			buf.AddQuad(p0, p1, p2, p3,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Bottom cap (-Y normal).
	rBot := maxR * profile[0][1]
	if rBot > 1e-6 {
		cBot := [3]float64{cx, y0, cz}
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			p0 := [3]float64{cx + rBot*math.Cos(a0), y0, cz + rBot*math.Sin(a0)}
			p1 := [3]float64{cx + rBot*math.Cos(a1), y0, cz + rBot*math.Sin(a1)}
			buf.AddTri(cBot, p0, p1,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}

	// Top cap (+Y normal).
	rTop := maxR * profile[len(profile)-1][1]
	if rTop > 1e-6 {
		yTop := y0 + h*profile[len(profile)-1][0]
		cTop := [3]float64{cx, yTop, cz}
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			p0 := [3]float64{cx + rTop*math.Cos(a0), yTop, cz + rTop*math.Sin(a0)}
			p1 := [3]float64{cx + rTop*math.Cos(a1), yTop, cz + rTop*math.Sin(a1)}
			buf.AddTri(cTop, p1, p0,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
}

func mblcAddStrutBetween(buf *mblcMeshBuf, p0, p1 [3]float64, thicknessY, thicknessZ float64) {
	dx := p1[0] - p0[0]
	dy := p1[1] - p0[1]
	dz := p1[2] - p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-7 {
		return
	}
	ax := [3]float64{dx / length, dy / length, dz / length}
	ref := [3]float64{1, 0, 0}
	if math.Abs(ax[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	az := mblcNorm3(mblcCross3(ax, ref))
	ay := mblcNorm3(mblcCross3(az, ax))
	center := [3]float64{
		(p0[0] + p1[0]) * 0.5,
		(p0[1] + p1[1]) * 0.5,
		(p0[2] + p1[2]) * 0.5,
	}
	buf.AddOrientedBox(center, ax, ay, az, length*0.5, thicknessY*0.5, thicknessZ*0.5)
}

type mblcMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mblcMeshBuf) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mblcNorm3(mblcCross3(e1, e2))

	base := uint32(len(b.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	for i := 0; i < 4; i++ {
		b.positions = append(b.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mblcMeshBuf) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mblcNorm3(mblcCross3(e1, e2))

	base := uint32(len(b.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	for i := 0; i < 3; i++ {
		b.positions = append(b.positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mblcMeshBuf) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	// Front (+Z)
	b.AddQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// Back (-Z)
	b.AddQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// Right (+X)
	b.AddQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// Left (-X)
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// Top (+Y)
	b.AddQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
	// Bottom (-Y)
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
}

func (b *mblcMeshBuf) AddOrientedBox(center, ax, ay, az [3]float64, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*sx*hx + ay[0]*sy*hy + az[0]*sz*hz,
			center[1] + ax[1]*sx*hx + ay[1]*sy*hy + az[1]*sz*hz,
			center[2] + ax[2]*sx*hx + ay[2]*sy*hy + az[2]*sz*hz,
		}
	}
	dx, dy, dz := 2*hx, 2*hy, 2*hz
	// +Z
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// -Z
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// +X
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1),
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// -X
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1),
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// +Y
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
	// -Y
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1),
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
}

func mblcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mblcNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mblcComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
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
	return bMin, bMax
}

func mblcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return v
}

func mblcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mblcCleanZero(v[0]), mblcCleanZero(v[1]), mblcCleanZero(v[2])}
}

func mblcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblcParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mblcSRGBToLinear(float64(r) / 255.0),
		mblcSRGBToLinear(float64(g) / 255.0),
		mblcSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mblcSRGBToLinear(c float64) float64 {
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

func mblcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbalcony-*.tmp")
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
