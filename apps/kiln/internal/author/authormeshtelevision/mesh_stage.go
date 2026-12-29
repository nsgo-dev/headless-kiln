package authormeshtelevision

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
	mstgDefaultStyle = "concert"
)

// MeshStageOptions configures BuildMeshStage and WriteMeshStageGLB.
type MeshStageOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Lit        bool
	DeckColor  string
	TrussColor string
	GlowColor  string
}

// DefaultMeshStageOptions returns the default procedural stage generator options.
func DefaultMeshStageOptions() MeshStageOptions {
	return MeshStageOptions{
		Style:  mstgDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Lit:    true,
	}
}

// MeshStageReport summarizes a BuildMeshStage or WriteMeshStageGLB run.
type MeshStageReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mstgStyleSpec struct {
	defaultWidth   float64
	defaultDepth   float64
	defaultHeight  float64
	deckHex        string
	trussHex       string
	glowHex        string
	deckMetallic   float32
	deckRoughness  float32
	trussMetallic  float32
	trussRoughness float32
	emissiveGain   float32
}

type mstgNormalizedOpts struct {
	style      string
	width      float64
	depth      float64
	height     float64
	lit        bool
	deckColor  [3]float64
	trussColor [3]float64
	glowColor  [3]float64
	spec       mstgStyleSpec
}

func mstgStyleDefaults(style string) (mstgStyleSpec, bool) {
	switch style {
	case "concert":
		return mstgStyleSpec{
			defaultWidth:   10.0,
			defaultDepth:   6.5,
			defaultHeight:  5.6,
			deckHex:        "#282a30",
			trussHex:       "#bcc4cc",
			glowHex:        "#ffbe3b",
			deckMetallic:   0.08,
			deckRoughness:  0.78,
			trussMetallic:  0.85,
			trussRoughness: 0.30,
			emissiveGain:   3.0,
		}, true
	case "ring":
		return mstgStyleSpec{
			defaultWidth:   6.4,
			defaultDepth:   6.4,
			defaultHeight:  2.4,
			deckHex:        "#d8d3c8",
			trussHex:       "#383e48",
			glowHex:        "#e03028",
			deckMetallic:   0.0,
			deckRoughness:  0.88,
			trussMetallic:  0.78,
			trussRoughness: 0.38,
			emissiveGain:   2.2,
		}, true
	case "medieval":
		return mstgStyleSpec{
			defaultWidth:   6.0,
			defaultDepth:   4.5,
			defaultHeight:  3.8,
			deckHex:        "#7a5536",
			trussHex:       "#423022",
			glowHex:        "#ff8c24",
			deckMetallic:   0.0,
			deckRoughness:  0.85,
			trussMetallic:  0.25,
			trussRoughness: 0.75,
			emissiveGain:   2.8,
		}, true
	case "podium":
		return mstgStyleSpec{
			defaultWidth:   5.6,
			defaultDepth:   4.2,
			defaultHeight:  2.6,
			deckHex:        "#d6cfc2",
			trussHex:       "#8c734b",
			glowHex:        "#ffd47a",
			deckMetallic:   0.0,
			deckRoughness:  0.62,
			trussMetallic:  0.72,
			trussRoughness: 0.36,
			emissiveGain:   2.4,
		}, true
	case "dj":
		return mstgStyleSpec{
			defaultWidth:   7.2,
			defaultDepth:   4.8,
			defaultHeight:  4.4,
			deckHex:        "#1a1d24",
			trussHex:       "#4c5566",
			glowHex:        "#00f0ff",
			deckMetallic:   0.35,
			deckRoughness:  0.42,
			trussMetallic:  0.82,
			trussRoughness: 0.32,
			emissiveGain:   3.4,
		}, true
	default:
		return mstgStyleSpec{}, false
	}
}

func mstgNormalizeOptions(opts MeshStageOptions) (mstgNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mstgDefaultStyle
	}
	spec, ok := mstgStyleDefaults(style)
	if !ok {
		return mstgNormalizedOpts{}, fmt.Errorf("gen mesh stage: unsupported style %q (want concert, ring, medieval, podium, or dj)", opts.Style)
	}

	if !mstgIsFinite(opts.Width) || opts.Width < 0 {
		return mstgNormalizedOpts{}, fmt.Errorf("gen mesh stage: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mstgIsFinite(opts.Depth) || opts.Depth < 0 {
		return mstgNormalizedOpts{}, fmt.Errorf("gen mesh stage: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mstgIsFinite(opts.Height) || opts.Height < 0 {
		return mstgNormalizedOpts{}, fmt.Errorf("gen mesh stage: height must be finite and >= 0, got %v", opts.Height)
	}

	w := opts.Width
	if w == 0 {
		w = spec.defaultWidth
	}
	d := opts.Depth
	if d == 0 {
		d = spec.defaultDepth
	}
	h := opts.Height
	if h == 0 {
		h = spec.defaultHeight
	}

	deckHex := strings.TrimSpace(opts.DeckColor)
	if deckHex == "" {
		deckHex = spec.deckHex
	}
	deckColor, err := mstgParseHexRGBLinear(deckHex)
	if err != nil {
		return mstgNormalizedOpts{}, diag.Usagef("-deck-color: %v", err)
	}

	trussHex := strings.TrimSpace(opts.TrussColor)
	if trussHex == "" {
		trussHex = spec.trussHex
	}
	trussColor, err := mstgParseHexRGBLinear(trussHex)
	if err != nil {
		return mstgNormalizedOpts{}, diag.Usagef("-truss-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = spec.glowHex
	}
	glowColor, err := mstgParseHexRGBLinear(glowHex)
	if err != nil {
		return mstgNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mstgNormalizedOpts{
		style:      style,
		width:      w,
		depth:      d,
		height:     h,
		lit:        opts.Lit,
		deckColor:  deckColor,
		trussColor: trussColor,
		glowColor:  glowColor,
		spec:       spec,
	}, nil
}

// BuildMeshStage constructs a deterministic procedural stage scene model according to opts.
func BuildMeshStage(opts MeshStageOptions) (*scenemodel.Built, MeshStageReport, error) {
	cfg, err := mstgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshStageReport{}, err
	}

	deck := &mstgMeshBuilder{}
	truss := &mstgMeshBuilder{}
	glow := &mstgMeshBuilder{}

	switch cfg.style {
	case "concert":
		mstgBuildConcert(deck, truss, glow, cfg)
	case "ring":
		mstgBuildRing(deck, truss, glow, cfg)
	case "medieval":
		mstgBuildMedieval(deck, truss, glow, cfg)
	case "podium":
		mstgBuildPodium(deck, truss, glow, cfg)
	case "dj":
		mstgBuildDJ(deck, truss, glow, cfg)
	}

	// Ground all generated geometry so the lowest vertex sits exactly at Y = 0.
	builders := []*mstgMeshBuilder{deck, truss, glow}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if mstgIsFinite(minY) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	deckMat := scenemodel.Material{
		Name: "stage_deck",
		BaseColor: math3d.Vec4{
			X: float32(cfg.deckColor[0]),
			Y: float32(cfg.deckColor[1]),
			Z: float32(cfg.deckColor[2]),
			W: 1.0,
		},
		Metallic:  cfg.spec.deckMetallic,
		Roughness: cfg.spec.deckRoughness,
	}
	trussMat := scenemodel.Material{
		Name: "stage_truss",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trussColor[0]),
			Y: float32(cfg.trussColor[1]),
			Z: float32(cfg.trussColor[2]),
			W: 1.0,
		},
		Metallic:  cfg.spec.trussMetallic,
		Roughness: cfg.spec.trussRoughness,
	}

	var glowMat scenemodel.Material
	if cfg.lit {
		g := cfg.spec.emissiveGain
		glowMat = scenemodel.Material{
			Name: "stage_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 1.0,
			},
			Metallic:  0.0,
			Roughness: 0.18,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * g,
				Y: float32(cfg.glowColor[1]) * g,
				Z: float32(cfg.glowColor[2]) * g,
			},
		}
	} else {
		glowMat = scenemodel.Material{
			Name: "stage_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0] * 0.30),
				Y: float32(cfg.glowColor[1] * 0.30),
				Z: float32(cfg.glowColor[2] * 0.30),
				W: 1.0,
			},
			Metallic:  0.12,
			Roughness: 0.52,
		}
	}

	type mstgPartSpec struct {
		builder *mstgMeshBuilder
		mat     scenemodel.Material
	}
	specs := []mstgPartSpec{
		{builder: deck, mat: deckMat},
		{builder: truss, mat: trussMat},
		{builder: glow, mat: glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sp := range specs {
		if len(sp.builder.positions) == 0 || len(sp.builder.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.builder.positions,
			Normals:   sp.builder.normals,
			UVs:       sp.builder.uvs,
			Indices:   sp.builder.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     matID,
			MaterialID: matID,
			Material:   sp.mat,
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(sp.builder.indices) / 3
		pMin, pMax := mstgComputeBounds(sp.builder.positions)
		for k := 0; k < 3; k++ {
			if pMin[k] < bMin[k] {
				bMin[k] = pMin[k]
			}
			if pMax[k] > bMax[k] {
				bMax[k] = pMax[k]
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stage")
	if err := root.AddChild(node); err != nil {
		return nil, MeshStageReport{}, fmt.Errorf("gen mesh stage: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stage": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stage",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshStageReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Lit:       cfg.lit,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mstgCleanVec3(bMin),
		BoundsMax: mstgCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshStageGLB generates a procedural stage mesh and writes it atomically to outPath.
func WriteMeshStageGLB(outPath string, opts MeshStageOptions) (MeshStageReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshStageReport{}, errors.New("gen mesh stage: output path is required")
	}

	built, rep, err := BuildMeshStage(opts)
	if err != nil {
		return MeshStageReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshStageReport{}, fmt.Errorf("gen mesh stage: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshStageReport{}, fmt.Errorf("gen mesh stage: mkdir: %w", err)
	}
	if err := mstgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshStageReport{}, fmt.Errorf("gen mesh stage: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Outdoor Festival Concert Stage with Aluminum Truss Rig & Spotlights
// ---------------------------------------------------------------------------

func mstgBuildConcert(deck, truss, glow *mstgMeshBuilder, cfg mstgNormalizedOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deckY := mstgClamp(h*0.18, 0.55, math.Min(1.35, h*0.35))
	deckThick := mstgClamp(deckY*0.18, 0.10, 0.24)
	hw, hd := w*0.5, d*0.5

	// Main elevated stage deck and dark skirting apron.
	deck.AddBox(0, deckY-deckThick*0.5, 0, w, deckThick, d)
	deck.AddBox(0, (deckY-deckThick)*0.5, 0, w*0.96, deckY-deckThick, d*0.95)
	// Metallic deck edge trim rail around the perimeter.
	trimH := deckThick * 0.55
	truss.AddBox(0, deckY-trimH*0.5, hd+0.02, w+0.04, trimH, 0.04)
	truss.AddBox(0, deckY-trimH*0.5, -hd-0.02, w+0.04, trimH, 0.04)
	truss.AddBox(-hw-0.02, deckY-trimH*0.5, 0, 0.04, trimH, d)
	truss.AddBox(hw+0.02, deckY-trimH*0.5, 0, 0.04, trimH, d)

	// Under-deck corner & mid support legs.
	legR := mstgClamp(w*0.012, 0.04, 0.09)
	for _, sx := range []float64{-1, 0, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - legR*2.5)
			lz := sz * (hd - legR*2.5)
			truss.AddTube(
				math3d.Vec3{X: float32(lx), Y: 0, Z: float32(lz)},
				math3d.Vec3{X: float32(lx), Y: float32(deckY - deckThick), Z: float32(lz)},
				legR, legR, 8, true, true,
			)
		}
	}

	// Front access stairs centered at +Z face.
	stairW := mstgClamp(w*0.20, 1.0, 2.4)
	stairRun := mstgClamp(deckY*1.25, 0.7, 1.8)
	mstgAddStairs(deck, truss, 0, 0, deckY, hd, hd+stairRun, stairW, 5)

	// Front stage edge footlight strip.
	footStripW := w * 0.34
	for _, side := range []float64{-1, 1} {
		fx := side * (stairW*0.5 + footStripW*0.5 + w*0.04)
		if math.Abs(fx)+footStripW*0.5 < hw-0.2 {
			truss.AddBox(fx, deckY+0.02, hd-0.12, footStripW+0.06, 0.04, 0.09)
			glow.AddBox(fx, deckY+0.045, hd-0.12, footStripW, 0.025, 0.05)
		}
	}

	// 4 aluminum box-truss corner towers rising from deck to overhead rig height.
	trussSize := mstgClamp(math.Min(w, d)*0.055, 0.24, 0.44)
	chordR := trussSize * 0.09
	braceR := chordR * 0.65
	towerTopY := h - trussSize*0.5
	insetX := hw - trussSize*0.8
	insetZ := hd - trussSize*0.8

	corners := [4][2]float64{
		{-insetX, -insetZ},
		{insetX, -insetZ},
		{insetX, insetZ},
		{-insetX, insetZ},
	}
	for _, c := range corners {
		// Base plate on deck.
		truss.AddBox(c[0], deckY+0.03, c[1], trussSize*1.45, 0.06, trussSize*1.45)
		mstgAddVerticalBoxTruss(truss, c[0], c[1], deckY+0.06, towerTopY, trussSize, chordR, braceR)
		// Top corner junction block.
		truss.AddBox(c[0], towerTopY, c[1], trussSize*1.12, trussSize*1.12, trussSize*1.12)
	}

	// Overhead lighting truss grid connecting all 4 towers + mid cross-beam.
	beamY := towerTopY
	mstgAddHorizontalBoxTruss(truss, -insetX, beamY, insetZ, insetX, beamY, insetZ, trussSize, chordR, braceR)
	mstgAddHorizontalBoxTruss(truss, -insetX, beamY, -insetZ, insetX, beamY, -insetZ, trussSize, chordR, braceR)
	mstgAddHorizontalBoxTruss(truss, -insetX, beamY, -insetZ, -insetX, beamY, insetZ, trussSize, chordR, braceR)
	mstgAddHorizontalBoxTruss(truss, insetX, beamY, -insetZ, insetX, beamY, insetZ, trussSize, chordR, braceR)
	mstgAddHorizontalBoxTruss(truss, -insetX, beamY, 0, insetX, beamY, 0, trussSize*0.85, chordR*0.9, braceR*0.9)

	// Hanging glowing spotlights along front and center overhead truss bars.
	spotCount := 6
	if w < 6.0 {
		spotCount = 4
	}
	spotR := mstgClamp(trussSize*0.32, 0.08, 0.15)
	spotLen := spotR * 2.4
	for _, bz := range []float64{insetZ, 0} {
		for i := 0; i < spotCount; i++ {
			t := (float64(i) + 0.5) / float64(spotCount)
			sx := -insetX*0.82 + t*(insetX*1.64)
			hangY := beamY - trussSize*0.52
			// Clamp yoke bracket.
			truss.AddBox(sx, hangY-spotR*0.4, bz, spotR*0.6, spotR*0.8, spotR*0.4)
			// Lamp body tilted slightly downward toward stage center.
			topPt := math3d.Vec3{X: float32(sx), Y: float32(hangY - spotR*0.7), Z: float32(bz)}
			aimZ := bz - spotLen*0.35
			if bz == 0 {
				aimZ = spotLen * 0.25
			}
			botPt := math3d.Vec3{X: float32(sx), Y: float32(hangY - spotR*0.7 - spotLen), Z: float32(aimZ)}
			truss.AddTube(topPt, botPt, spotR*0.75, spotR, 10, true, false)
			// Glowing lens disc at the front of the spotlight barrel.
			lensStart := mstgLerpVec3(topPt, botPt, 0.88)
			lensEnd := mstgLerpVec3(topPt, botPt, 1.03)
			glow.AddTube(lensStart, lensEnd, spotR*0.86, spotR*0.86, 10, false, true)
		}
	}

	// Twin stacked speaker arrays on the left and right wings of the stage.
	spkW := mstgClamp(w*0.11, 0.55, 1.25)
	spkD := mstgClamp(d*0.14, 0.50, 1.05)
	spkH := mstgClamp((h-deckY)*0.16, 0.42, 0.85)
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - spkW*0.65 - trussSize*0.2)
		sz := hd - spkD*0.85 - trussSize*0.35
		for tier := 0; tier < 3; tier++ {
			cy := deckY + spkH*0.5 + float64(tier)*(spkH+0.04)
			tierScale := 1.0 - float64(tier)*0.08
			tw, td := spkW*tierScale, spkD*tierScale
			deck.AddBox(sx, cy, sz, tw, spkH, td)
			// Metallic front acoustic grille frame.
			truss.AddBox(sx, cy, sz+td*0.5+0.015, tw*0.88, spkH*0.84, 0.03)
			// Accent status LED bar on top of front grille.
			glow.AddBox(sx, cy+spkH*0.34, sz+td*0.5+0.035, tw*0.60, 0.025, 0.02)
		}
	}

	// Rear stage safety rail.
	railH := mstgClamp(deckY*0.9, 0.75, 1.05)
	for _, ry := range []float64{deckY + railH*0.5, deckY + railH} {
		truss.AddTube(
			math3d.Vec3{X: float32(-insetX), Y: float32(ry), Z: float32(-insetZ)},
			math3d.Vec3{X: float32(insetX), Y: float32(ry), Z: float32(-insetZ)},
			0.025, 0.025, 8, true, true,
		)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Classic Raised Square Boxing / Wrestling Combat Arena Ring
// ---------------------------------------------------------------------------

func mstgBuildRing(deck, truss, glow *mstgMeshBuilder, cfg mstgNormalizedOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deckY := mstgClamp(h*0.42, 0.65, math.Min(1.25, h*0.52))
	matThick := mstgClamp(deckY*0.16, 0.10, 0.20)
	hw, hd := w*0.5, d*0.5

	// Raised canvas mat deck and dark undercarriage skirt.
	deck.AddBox(0, deckY-matThick*0.5, 0, w, matThick, d)
	truss.AddBox(0, (deckY-matThick)*0.5, 0, w*0.92, deckY-matThick, d*0.92)
	// Steel perimeter chassis frame directly under canvas mat.
	frameH := matThick * 0.45
	truss.AddBox(0, deckY-matThick-frameH*0.5, 0, w*0.97, frameH, d*0.97)

	// 4 heavy corner steel posts rising from ground through deck corners up to height.
	postInset := mstgClamp(math.Min(w, d)*0.08, 0.30, 0.58)
	postR := mstgClamp(math.Min(w, d)*0.016, 0.055, 0.11)
	px, pz := hw-postInset, hd-postInset
	postCorners := [4][2]float64{
		{-px, -pz},
		{px, -pz},
		{px, pz},
		{-px, pz},
	}

	ropeSpanH := h - deckY
	ropeYs := [3]float64{
		deckY + ropeSpanH*0.30,
		deckY + ropeSpanH*0.58,
		deckY + ropeSpanH*0.86,
	}

	for _, c := range postCorners {
		// Steel post from ground to top.
		truss.AddTube(
			math3d.Vec3{X: float32(c[0]), Y: 0, Z: float32(c[1])},
			math3d.Vec3{X: float32(c[0]), Y: float32(h - postR*0.6), Z: float32(c[1])},
			postR, postR, 12, true, true,
		)
		// Glowing top beacon cap on each corner post.
		glow.AddTube(
			math3d.Vec3{X: float32(c[0]), Y: float32(h - postR*0.6), Z: float32(c[1])},
			math3d.Vec3{X: float32(c[0]), Y: float32(h), Z: float32(c[1])},
			postR*1.08, postR*0.90, 12, true, true,
		)
		// Padded corner turnbuckle cushion facing inward toward ring center.
		inX, inZ := -mstgSign(c[0]), -mstgSign(c[1])
		padX := c[0] + inX*postR*1.55
		padZ := c[1] + inZ*postR*1.55
		padH := ropeSpanH * 0.72
		padMidY := deckY + ropeSpanH*0.56
		glow.AddBox(padX, padMidY, padZ, postR*2.2, padH, postR*2.2)

		// Turnbuckle tension rods connecting post to inner rope anchor.
		for _, ry := range ropeYs {
			truss.AddTube(
				math3d.Vec3{X: float32(c[0]), Y: float32(ry), Z: float32(c[1])},
				math3d.Vec3{X: float32(padX), Y: float32(ry), Z: float32(padZ)},
				postR*0.26, postR*0.26, 8, true, true,
			)
		}
	}

	// 3 tiers of taut perimeter ring ropes connecting the 4 corner pads.
	ropeR := mstgClamp(math.Min(w, d)*0.0055, 0.018, 0.036)
	padOffset := postR * 1.55
	rx, rz := px-padOffset, pz-padOffset
	ropeAnchors := [4][2]float64{
		{-rx, -rz},
		{rx, -rz},
		{rx, rz},
		{-rx, rz},
	}
	for tierIdx, ry := range ropeYs {
		target := deck
		if tierIdx == 1 {
			target = glow // Middle rope carries arena color accent.
		}
		for i := 0; i < 4; i++ {
			a := ropeAnchors[i]
			b := ropeAnchors[(i+1)%4]
			target.AddTube(
				math3d.Vec3{X: float32(a[0]), Y: float32(ry), Z: float32(a[1])},
				math3d.Vec3{X: float32(b[0]), Y: float32(ry), Z: float32(b[1])},
				ropeR, ropeR, 8, true, true,
			)
		}
	}

	// Vertical rope spacer straps at the midpoint of each side.
	strapW := ropeR * 2.2
	strapH := ropeYs[2] - ropeYs[0] + ropeR*2.5
	strapMidY := (ropeYs[0] + ropeYs[2]) * 0.5
	truss.AddBox(0, strapMidY, rz, strapW, strapH, strapW)
	truss.AddBox(0, strapMidY, -rz, strapW, strapH, strapW)
	truss.AddBox(rx, strapMidY, 0, strapW, strapH, strapW)
	truss.AddBox(-rx, strapMidY, 0, strapW, strapH, strapW)

	// Corner entry stairs leading up to the front-right apron (+Z face).
	stairW := mstgClamp(w*0.18, 0.75, 1.35)
	stairRun := mstgClamp(deckY*1.1, 0.70, 1.35)
	stairX := hw - stairW*0.65 - 0.15
	mstgAddStairs(truss, truss, stairX, 0, deckY-matThick*0.2, hd, hd+stairRun, stairW, 4)

	// Perimeter apron accent light strip along the front face.
	glow.AddBox(0, deckY-matThick-frameH*0.5, hd*0.97+0.015, w*0.72, frameH*0.45, 0.03)
}

// ---------------------------------------------------------------------------
// Style 3: Medieval RPG Town-Square Wooden Timber Herald Dais
// ---------------------------------------------------------------------------

func mstgBuildMedieval(deck, truss, glow *mstgMeshBuilder, cfg mstgNormalizedOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deckY := mstgClamp(h*0.24, 0.60, math.Min(1.25, h*0.36))
	plankThick := mstgClamp(deckY*0.14, 0.08, 0.16)
	hw, hd := w*0.5, d*0.5

	// Planked timber deck (individual parallel planks with subtle seams).
	plankCount := 10
	if d > 5.0 {
		plankCount = 14
	}
	plankD := (d / float64(plankCount)) * 0.94
	for i := 0; i < plankCount; i++ {
		pz := -hd + (float64(i)+0.5)*(d/float64(plankCount))
		deck.AddBox(0, deckY-plankThick*0.5, pz, w, plankThick, plankD)
	}

	// Heavy under-deck timber perimeter joists.
	joistH := plankThick * 1.4
	truss.AddBox(0, deckY-plankThick-joistH*0.5, hd-0.12, w*0.96, joistH, 0.16)
	truss.AddBox(0, deckY-plankThick-joistH*0.5, -hd+0.12, w*0.96, joistH, 0.16)
	truss.AddBox(-hw+0.12, deckY-plankThick-joistH*0.5, 0, 0.16, joistH, d*0.94)
	truss.AddBox(hw-0.12, deckY-plankThick-joistH*0.5, 0, 0.16, joistH, d*0.94)

	// Heavy timber support posts and diagonal knee braces.
	postW := mstgClamp(math.Min(w, d)*0.036, 0.12, 0.22)
	px, pz := hw-postW*0.9, hd-postW*0.9
	for _, sx := range []float64{-1, 0, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*px, sz*pz
			truss.AddBox(lx, (deckY-plankThick)*0.5, lz, postW, deckY-plankThick, postW)
		}
	}
	// Knee braces on the front and back corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * px
			bz := sz * pz
			truss.AddTube(
				math3d.Vec3{X: float32(bx), Y: float32(deckY * 0.40), Z: float32(bz)},
				math3d.Vec3{X: float32(bx - sx*deckY*0.45), Y: float32(deckY - plankThick), Z: float32(bz)},
				postW*0.26, postW*0.26, 6, true, true,
			)
		}
	}

	// Front timber steps centered at +Z.
	stairW := mstgClamp(w*0.26, 1.1, 2.2)
	stairRun := mstgClamp(deckY*1.2, 0.75, 1.5)
	mstgAddStairs(deck, truss, 0, 0, deckY, hd, hd+stairRun, stairW, 4)

	// Draped cloth banner skirting hanging below the deck along front wings & sides.
	skirtH := deckY * 0.68
	skirtY := deckY - plankThick - skirtH*0.5
	wingW := (w - stairW) * 0.44
	for _, side := range []float64{-1, 1} {
		wx := side * (stairW*0.5 + wingW*0.5 + 0.08)
		if wingW > 0.3 {
			mstgAddDrapedBanner(glow, wx, skirtY, hd+0.02, wingW, skirtH, 0.04, 0, 0, 1)
		}
		// Side banners along -X and +X.
		mstgAddDrapedBanner(glow, side*(hw+0.02), skirtY, 0, d*0.78, skirtH, 0.04, side, 0, 0)
	}

	// 4 corner pennant poles rising from deck up to height.
	poleR := mstgClamp(postW*0.28, 0.032, 0.062)
	poleTopY := h
	pennantLen := mstgClamp(math.Min(w, d)*0.22, 0.65, 1.35)
	pennantH := pennantLen * 0.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*px, sz*pz
			// Pole shaft.
			truss.AddTube(
				math3d.Vec3{X: float32(cx), Y: float32(deckY), Z: float32(cz)},
				math3d.Vec3{X: float32(cx), Y: float32(poleTopY - poleR*2.2), Z: float32(cz)},
				poleR, poleR*0.72, 8, true, true,
			)
			// Iron finial spearhead tip.
			truss.AddTube(
				math3d.Vec3{X: float32(cx), Y: float32(poleTopY - poleR*2.2), Z: float32(cz)},
				math3d.Vec3{X: float32(cx), Y: float32(poleTopY), Z: float32(cz)},
				poleR*1.3, 0.004, 8, true, true,
			)
			// Fluttering triangular swallowtail pennant pointing outward in X.
			mstgAddPennant(glow, cx, poleTopY-poleR*2.8-pennantH*0.5, cz, sx*pennantLen, pennantH, 0.025)

			// Hanging iron lantern with glowing core on front corner poles.
			if sz > 0 {
				armY := deckY + (poleTopY-deckY)*0.56
				armEndX := cx + sx*0.32
				truss.AddTube(
					math3d.Vec3{X: float32(cx), Y: float32(armY), Z: float32(cz)},
					math3d.Vec3{X: float32(armEndX), Y: float32(armY), Z: float32(cz)},
					poleR*0.45, poleR*0.45, 6, true, true,
				)
				lanH := 0.26
				lanR := 0.10
				truss.AddTube(
					math3d.Vec3{X: float32(armEndX), Y: float32(armY - 0.08), Z: float32(cz)},
					math3d.Vec3{X: float32(armEndX), Y: float32(armY - 0.08 - lanH), Z: float32(cz)},
					lanR*0.5, lanR*1.15, 6, true, true,
				)
				glow.AddTube(
					math3d.Vec3{X: float32(armEndX), Y: float32(armY - 0.14), Z: float32(cz)},
					math3d.Vec3{X: float32(armEndX), Y: float32(armY - 0.14 - lanH*0.72), Z: float32(cz)},
					lanR*0.78, lanR*0.65, 6, true, true,
				)
			}
		}
	}

	// Rear timber balustrade railing and heraldic backdrop rail.
	railY := deckY + mstgClamp((poleTopY-deckY)*0.32, 0.78, 1.05)
	truss.AddBox(0, railY, -pz, px*2.0, 0.09, 0.09)
	truss.AddBox(0, deckY+(railY-deckY)*0.5, -pz, px*2.0, 0.07, 0.07)
	balusters := 7
	for i := 1; i < balusters; i++ {
		bx := -px + float64(i)*(2.0*px/float64(balusters))
		truss.AddBox(bx, deckY+(railY-deckY)*0.5, -pz, 0.07, railY-deckY, 0.07)
	}
}

// ---------------------------------------------------------------------------
// Style 4: Classical / Civic Stepped Speaker Podium & Curved Amphitheater Dais
// ---------------------------------------------------------------------------

func mstgBuildPodium(deck, truss, glow *mstgMeshBuilder, cfg mstgNormalizedOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	daisH := mstgClamp(h*0.32, 0.45, math.Min(1.05, h*0.42))
	tiers := 3
	tierH := daisH / float64(tiers)
	segs := 20

	// 3 stepped curved semi-elliptical amphitheater tiers rising from Y = 0.
	rxBase := w * 0.5
	rzBase := d * 0.5
	frontZ := rzBase * math.Sin(math.Pi*0.20) // the flat front edge of mstgBuildCurvedDaisPolygon
	for i := 0; i < tiers; i++ {
		scale := 1.0 - float64(i)*0.12
		y0 := float64(i) * tierH
		y1 := y0 + tierH
		pts := mstgBuildCurvedDaisPolygon(rxBase*scale, rzBase*scale, segs)
		deck.addExtrudedPolygon(pts, y0, y1)

		// Recessed warm architectural step uplight strip along the front edge of each riser.
		stripW := (rxBase * scale) * 1.15
		glow.AddBox(0, y0+tierH*0.25, frontZ*scale+0.012, stripW, tierH*0.18, 0.024)
	}

	// Curved rear classical colonnade / low parapet wall with bronze coping & pilasters.
	topScale := 1.0 - float64(tiers-1)*0.12
	topRx := rxBase * topScale
	topRz := rzBase * topScale
	colH := h - daisH
	parapetH := mstgClamp(colH*0.42, 0.55, 1.05)

	arcSteps := 12
	for i := 0; i < arcSteps; i++ {
		a0 := math.Pi + float64(i)*(math.Pi/float64(arcSteps))
		a1 := math.Pi + float64(i+1)*(math.Pi/float64(arcSteps))
		x0, z0 := topRx*0.92*math.Cos(a0), topRz*0.92*math.Sin(a0)
		x1, z1 := topRx*0.92*math.Cos(a1), topRz*0.92*math.Sin(a1)
		// Parapet wall segment.
		mstgAddWallSegment(deck, x0, z0, x1, z1, daisH, daisH+parapetH, 0.16)
		// Bronze coping rail on top of parapet.
		mstgAddWallSegment(truss, x0, z0, x1, z1, daisH+parapetH, daisH+parapetH+0.06, 0.21)
	}

	// Classical fluted columns rising along the rear arc up to full height with architrave beam.
	colCount := 5
	colR := mstgClamp(math.Min(w, d)*0.028, 0.08, 0.16)
	capH := colR * 1.3
	beamTopY := h
	beamH := mstgClamp(colH*0.12, 0.14, 0.26)
	colTopY := beamTopY - beamH

	colPts := make([][2]float64, colCount)
	for i := 0; i < colCount; i++ {
		angle := math.Pi*1.12 + float64(i)*(math.Pi*0.76/float64(colCount-1))
		cx := topRx * 0.90 * math.Cos(angle)
		cz := topRz * 0.90 * math.Sin(angle)
		colPts[i] = [2]float64{cx, cz}

		// Column plinth base.
		deck.AddBox(cx, daisH+capH*0.4, cz, colR*2.5, capH*0.8, colR*2.5)
		// Tapered column shaft.
		deck.AddTube(
			math3d.Vec3{X: float32(cx), Y: float32(daisH + capH*0.8), Z: float32(cz)},
			math3d.Vec3{X: float32(cx), Y: float32(colTopY - capH*0.6), Z: float32(cz)},
			colR, colR*0.86, 12, true, true,
		)
		// Bronze capital collar.
		truss.AddBox(cx, colTopY-capH*0.3, cz, colR*2.4, capH*0.6, colR*2.4)
	}
	// Curved classical architrave lintel spanning the columns.
	for i := 0; i < colCount-1; i++ {
		mstgAddWallSegment(deck, colPts[i][0], colPts[i][1], colPts[i+1][0], colPts[i+1][1], colTopY, beamTopY, colR*2.4)
		mstgAddWallSegment(truss, colPts[i][0], colPts[i][1], colPts[i+1][0], colPts[i+1][1], colTopY-0.04, colTopY, colR*2.6)
	}

	// Central speaker lectern stand positioned near the front center of the top dais.
	lecZ := topRz * 0.42
	lecH := mstgClamp(colH*0.62, 0.95, 1.25)
	lecW := mstgClamp(w*0.14, 0.58, 0.90)
	lecD := lecW * 0.65

	// Lectern base & fluted bronze-trimmed pedestal.
	deck.AddBox(0, daisH+0.05, lecZ, lecW*0.85, 0.10, lecD*0.95)
	truss.AddBox(0, daisH+0.10+lecH*0.42, lecZ, lecW*0.38, lecH*0.84, lecD*0.48)
	// Angled reading desk top.
	deskCenter := math3d.Vec3{X: 0, Y: float32(daisH + lecH), Z: float32(lecZ)}
	tilt := 0.24 // tilted toward speaker (-Z)
	rAxis := math3d.Vec3{X: 1, Y: 0, Z: 0}
	uAxis := math3d.Vec3{X: 0, Y: float32(math.Cos(tilt)), Z: float32(-math.Sin(tilt))}
	fAxis := math3d.Vec3{X: 0, Y: float32(math.Sin(tilt)), Z: float32(math.Cos(tilt))}
	deck.AddOrientedBox(deskCenter, rAxis, uAxis, fAxis, lecW, 0.06, lecD)
	// Brass lip & reading lamp bar on lectern.
	truss.AddBox(0, daisH+lecH+0.09, lecZ+lecD*0.36, lecW*0.65, 0.035, 0.04)
	glow.AddBox(0, daisH+lecH+0.075, lecZ+lecD*0.30, lecW*0.56, 0.025, 0.03)
}

// ---------------------------------------------------------------------------
// Style 5: Cyberpunk / Club Neon DJ Booth Stage with Overhead Geometric Arch
// ---------------------------------------------------------------------------

func mstgBuildDJ(deck, truss, glow *mstgMeshBuilder, cfg mstgNormalizedOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deckY := mstgClamp(h*0.19, 0.50, math.Min(1.10, h*0.30))
	hw, hd := w*0.5, d*0.5

	// Stepped chamfered hexagonal/octagonal stage riser.
	step1H := deckY * 0.45
	step2H := deckY
	outerPts := mstgBuildChamferedRectPolygon(hw, hd, math.Min(hw, hd)*0.22)
	innerPts := mstgBuildChamferedRectPolygon(hw*0.90, hd*0.88, math.Min(hw, hd)*0.20)
	deck.addExtrudedPolygon(outerPts, 0, step1H)
	deck.addExtrudedPolygon(innerPts, step1H, step2H)

	// Glowing neon LED trim strips along the front chamfered riser edges.
	glow.AddBox(0, step1H-0.025, hd+0.015, w*0.56, 0.035, 0.03)
	glow.AddBox(0, step2H-0.025, hd*0.88+0.015, w*0.50, 0.035, 0.03)

	// Front entry steps leading up to the riser.
	stairW := mstgClamp(w*0.22, 0.95, 1.8)
	mstgAddStairs(deck, glow, 0, 0, deckY, hd, hd+mstgClamp(deckY*1.05, 0.55, 1.15), stairW, 3)

	// Tiered LED-trimmed DJ console desk in center of stage.
	deskW := mstgClamp(w*0.44, 1.9, 3.6)
	deskD := mstgClamp(d*0.26, 0.85, 1.45)
	deskH := mstgClamp((h-deckY)*0.30, 0.92, 1.22)
	deskZ := hd * 0.14

	// Console body & angled front fascia.
	deck.AddBox(0, deckY+deskH*0.5, deskZ, deskW, deskH, deskD)
	truss.AddBox(0, deckY+deskH+0.03, deskZ, deskW*1.04, 0.06, deskD*1.06)
	// Horizontal neon LED accent bars across the front of the DJ booth.
	for _, frac := range []float64{0.25, 0.50, 0.75} {
		barW := deskW * (0.92 - math.Abs(frac-0.5)*0.32)
		glow.AddBox(0, deckY+deskH*frac, deskZ+deskD*0.5+0.02, barW, 0.04, 0.03)
	}
	// Dual turntable platters & central mixer on top of console.
	platR := mstgClamp(deskD*0.24, 0.16, 0.26)
	platY := deckY + deskH + 0.06
	for _, side := range []float64{-1, 1} {
		px := side * deskW * 0.28
		truss.AddTube(
			math3d.Vec3{X: float32(px), Y: float32(platY), Z: float32(deskZ)},
			math3d.Vec3{X: float32(px), Y: float32(platY + 0.045), Z: float32(deskZ)},
			platR, platR*0.95, 16, true, true,
		)
		// Glowing platter ring.
		glow.AddTube(
			math3d.Vec3{X: float32(px), Y: float32(platY + 0.045), Z: float32(deskZ)},
			math3d.Vec3{X: float32(px), Y: float32(platY + 0.058), Z: float32(deskZ)},
			platR*0.72, platR*0.72, 16, true, true,
		)
	}
	// Central mixer & glowing level-meter strip.
	truss.AddBox(0, platY+0.035, deskZ, deskW*0.24, 0.07, deskD*0.65)
	glow.AddBox(0, platY+0.075, deskZ, deskW*0.16, 0.02, deskD*0.42)

	// Dual stacked speaker towers flanking the DJ booth.
	spkW := mstgClamp(w*0.13, 0.60, 1.15)
	spkD := mstgClamp(d*0.18, 0.55, 0.95)
	spkH := mstgClamp((h-deckY)*0.22, 0.55, 0.92)
	for _, side := range []float64{-1, 1} {
		sx := side * (hw * 0.68)
		sz := deskZ - 0.10
		for tier := 0; tier < 2; tier++ {
			cy := deckY + spkH*0.5 + float64(tier)*(spkH+0.05)
			deck.AddBox(sx, cy, sz, spkW, spkH, spkD)
			truss.AddBox(sx, cy, sz+spkD*0.5+0.015, spkW*0.86, spkH*0.84, 0.03)
			// Glowing neon speaker ring frame.
			ringR := math.Min(spkW, spkH) * 0.28
			glow.AddTube(
				math3d.Vec3{X: float32(sx), Y: float32(cy), Z: float32(sz + spkD*0.5 + 0.02)},
				math3d.Vec3{X: float32(sx), Y: float32(cy), Z: float32(sz + spkD*0.5 + 0.045)},
				ringR, ringR, 14, true, true,
			)
		}
	}

	// Glowing overhead geometric neon arch (faceted polygonal portal behind/over booth).
	archZ := -hd * 0.42
	archSpanX := hw * 0.84
	archPts := [][2]float64{
		{-archSpanX, deckY},
		{-archSpanX * 0.92, deckY + (h-deckY)*0.62},
		{-archSpanX * 0.48, h},
		{archSpanX * 0.48, h},
		{archSpanX * 0.92, deckY + (h-deckY)*0.62},
		{archSpanX, deckY},
	}
	frameR := mstgClamp(math.Min(w, d)*0.022, 0.075, 0.14)
	neonR := frameR * 0.48

	// Twin parallel metallic arch ribs with glowing inner neon tube and cross struts.
	for i := 0; i < len(archPts)-1; i++ {
		p0, p1 := archPts[i], archPts[i+1]
		for _, dz := range []float64{-0.22, 0.22} {
			truss.AddTube(
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(archZ + dz)},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(archZ + dz)},
				frameR, frameR, 8, true, true,
			)
		}
		// Continuous glowing neon tube running down the center of the geometric arch.
		glow.AddTube(
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(archZ)},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(archZ)},
			neonR, neonR, 8, true, true,
		)
		// Cross-tie strut at each joint.
		truss.AddTube(
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(archZ - 0.24)},
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(archZ + 0.24)},
			frameR*0.65, frameR*0.65, 8, true, true,
		)
	}

	// Inner geometric neon chevron suspended under the top arch span.
	chevY := h - (h-deckY)*0.16
	chevDropY := chevY - (h-deckY)*0.14
	glow.AddTube(
		math3d.Vec3{X: float32(-archSpanX * 0.40), Y: float32(chevY), Z: float32(archZ + 0.18)},
		math3d.Vec3{X: 0, Y: float32(chevDropY), Z: float32(archZ + 0.18)},
		neonR*0.85, neonR*0.85, 8, true, true,
	)
	glow.AddTube(
		math3d.Vec3{X: 0, Y: float32(chevDropY), Z: float32(archZ + 0.18)},
		math3d.Vec3{X: float32(archSpanX * 0.40), Y: float32(chevY), Z: float32(archZ + 0.18)},
		neonR*0.85, neonR*0.85, 8, true, true,
	)
}

// ---------------------------------------------------------------------------
// Composite Architectural Helpers
// ---------------------------------------------------------------------------

func mstgAddStairs(treadB, railB *mstgMeshBuilder, cx, y0, y1, zTop, zBot, width float64, steps int) {
	if steps < 2 {
		steps = 2
	}
	stepH := (y1 - y0) / float64(steps)
	stepD := (zBot - zTop) / float64(steps)
	for i := 0; i < steps; i++ {
		topY := y1 - float64(i)*stepH
		// Solid stepped riser block grounded to y0.
		sz := zTop + (float64(i)+0.5)*stepD
		treadB.AddBox(cx, y0+(topY-y0)*0.5, sz, width, topY-y0, stepD*1.02)
	}
	// Side stringer rails.
	for _, side := range []float64{-1, 1} {
		rx := cx + side*(width*0.5+0.03)
		railB.AddTube(
			math3d.Vec3{X: float32(rx), Y: float32(y1 + 0.06), Z: float32(zTop)},
			math3d.Vec3{X: float32(rx), Y: float32(y0 + stepH*0.5), Z: float32(zBot)},
			0.035, 0.035, 6, true, true,
		)
	}
}

func mstgAddVerticalBoxTruss(b *mstgMeshBuilder, cx, cz, y0, y1, size, chordR, braceR float64) {
	hs := size * 0.5
	chords := [4][2]float64{
		{cx - hs, cz - hs},
		{cx + hs, cz - hs},
		{cx + hs, cz + hs},
		{cx - hs, cz + hs},
	}
	for _, c := range chords {
		b.AddTube(
			math3d.Vec3{X: float32(c[0]), Y: float32(y0), Z: float32(c[1])},
			math3d.Vec3{X: float32(c[0]), Y: float32(y1), Z: float32(c[1])},
			chordR, chordR, 6, true, true,
		)
	}
	bays := int(math.Round((y1 - y0) / math.Max(size*1.15, 0.25)))
	if bays < 2 {
		bays = 2
	}
	dy := (y1 - y0) / float64(bays)
	for i := 0; i < bays; i++ {
		by0 := y0 + float64(i)*dy
		by1 := by0 + dy
		for f := 0; f < 4; f++ {
			c0 := chords[f]
			c1 := chords[(f+1)%4]
			// Diagonal lattice strut alternating direction per bay.
			var pA, pB math3d.Vec3
			if i%2 == 0 {
				pA = math3d.Vec3{X: float32(c0[0]), Y: float32(by0), Z: float32(c0[1])}
				pB = math3d.Vec3{X: float32(c1[0]), Y: float32(by1), Z: float32(c1[1])}
			} else {
				pA = math3d.Vec3{X: float32(c1[0]), Y: float32(by0), Z: float32(c1[1])}
				pB = math3d.Vec3{X: float32(c0[0]), Y: float32(by1), Z: float32(c0[1])}
			}
			b.AddTube(pA, pB, braceR, braceR, 5, true, true)
		}
	}
}

func mstgAddHorizontalBoxTruss(b *mstgMeshBuilder, x0, y0, z0, x1, y1, z1, size, chordR, braceR float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-4 {
		return
	}
	dirX, dirY, dirZ := dx/length, dy/length, dz/length
	// Build right & up basis perpendicular to beam direction.
	rx, ry, rz := mstgCross3(dirX, dirY, dirZ, 0, 1, 0)
	if math.Sqrt(rx*rx+ry*ry+rz*rz) < 1e-4 {
		rx, ry, rz = 1, 0, 0
	} else {
		rx, ry, rz = mstgNormalize3(rx, ry, rz)
	}
	ux, uy, uz := mstgCross3(rx, ry, rz, dirX, dirY, dirZ)
	ux, uy, uz = mstgNormalize3(ux, uy, uz)

	hs := size * 0.5
	offsets := [4][2]float64{{-hs, -hs}, {hs, -hs}, {hs, hs}, {-hs, hs}}
	ptAt := func(t float64, off [2]float64) math3d.Vec3 {
		px := x0 + dx*t + rx*off[0] + ux*off[1]
		py := y0 + dy*t + ry*off[0] + uy*off[1]
		pz := z0 + dz*t + rz*off[0] + uz*off[1]
		return math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
	}

	for _, off := range offsets {
		b.AddTube(ptAt(0, off), ptAt(1, off), chordR, chordR, 6, true, true)
	}

	bays := int(math.Round(length / math.Max(size*1.25, 0.30)))
	if bays < 2 {
		bays = 2
	}
	for i := 0; i < bays; i++ {
		t0 := float64(i) / float64(bays)
		t1 := float64(i+1) / float64(bays)
		for f := 0; f < 4; f++ {
			o0 := offsets[f]
			o1 := offsets[(f+1)%4]
			if i%2 == 0 {
				b.AddTube(ptAt(t0, o0), ptAt(t1, o1), braceR, braceR, 5, true, true)
			} else {
				b.AddTube(ptAt(t0, o1), ptAt(t1, o0), braceR, braceR, 5, true, true)
			}
		}
	}
}

func mstgAddDrapedBanner(b *mstgMeshBuilder, cx, cy, cz, span, height, thick, nx, ny, nz float64) {
	// Pleated cloth banner panels oriented with outward normal (nx, ny, nz).
	pleats := 5
	pSpan := span / float64(pleats)
	// Tangent perpendicular to (0,1,0) and normal.
	tx, _, tz := mstgCross3(0, 1, 0, nx, ny, nz)
	tx, _, tz = mstgNormalize3(tx, 0, tz)
	for i := 0; i < pleats; i++ {
		off := -span*0.5 + (float64(i)+0.5)*pSpan
		wave := 0.0
		if i%2 == 1 {
			wave = thick * 0.45
		}
		px := cx + tx*off + nx*wave
		pz := cz + tz*off + nz*wave
		// Scalloped lower hem variation.
		ph := height * (0.92 + 0.08*math.Cos(float64(i)*math.Pi))
		py := cy + (height-ph)*0.5
		if math.Abs(nx) > math.Abs(nz) {
			b.AddBox(px, py, pz, thick, ph, pSpan*0.96)
		} else {
			b.AddBox(px, py, pz, pSpan*0.96, ph, thick)
		}
	}
}

func mstgAddPennant(b *mstgMeshBuilder, x0, cy, z0, dxLen, height, thick float64) {
	// Tapered triangular pennant flag extending from x0 to x0+dxLen.
	segs := 4
	segDx := dxLen / float64(segs)
	for i := 0; i < segs; i++ {
		t := (float64(i) + 0.5) / float64(segs)
		h := height * (1.0 - t*0.78)
		px := x0 + (float64(i)+0.5)*segDx
		pz := z0 + math.Sin(t*math.Pi)*0.04
		b.AddBox(px, cy, pz, math.Abs(segDx)*1.04, h, thick)
	}
}

func mstgAddWallSegment(b *mstgMeshBuilder, x0, z0, x1, z1, y0, y1, thick float64) {
	dx, dz := x1-x0, z1-z0
	length := math.Sqrt(dx*dx + dz*dz)
	if length < 1e-5 {
		return
	}
	fx, fz := dx/length, dz/length
	// Right vector in XZ plane: (0,1,0) x (fx,0,fz) = (fz, 0, -fx).
	rx, rz := fz, -fx
	center := math3d.Vec3{
		X: float32((x0 + x1) * 0.5),
		Y: float32((y0 + y1) * 0.5),
		Z: float32((z0 + z1) * 0.5),
	}
	b.AddOrientedBox(
		center,
		math3d.Vec3{X: float32(rx), Y: 0, Z: float32(rz)},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: float32(fx), Y: 0, Z: float32(fz)},
		thick, y1-y0, length+thick*0.18,
	)
}

func mstgBuildCurvedDaisPolygon(rx, rz float64, arcSegs int) [][2]float64 {
	// Flat front edge at +rz, curved semi-elliptical back arc from angle 0 to 2*pi?
	// Specifically: front corners at (-rx*0.88, rz) and (+rx*0.88, rz), curved rear arc behind.
	pts := make([][2]float64, 0, arcSegs+2)
	// Sweep from front-right (angle ~0.18*pi) around back (-Z, angle ~1.5*pi) to front-left (~0.82*pi)
	// Wait: in XZ plane, angle=0 is (+X, 0), angle=pi/2 is (0, +Z), angle=pi is (-X, 0), angle=3pi/2 is (0, -Z).
	// For CCW when viewed from +Y (where +X is right, -Z is up), angles must DECREASE (or we orient in addExtrudedPolygon).
	startA := math.Pi * 0.20
	endA := -math.Pi * 1.20
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		a := startA + t*(endA-startA)
		pts = append(pts, [2]float64{rx * math.Cos(a), rz * math.Sin(a)})
	}
	return pts
}

func mstgBuildChamferedRectPolygon(hx, hz, c float64) [][2]float64 {
	// 8-point chamfered octagon in XZ plane.
	return [][2]float64{
		{hx - c, hz},
		{hx, hz - c},
		{hx, -hz + c},
		{hx - c, -hz},
		{-hx + c, -hz},
		{-hx, -hz + c},
		{-hx, hz - c},
		{-hx + c, hz},
	}
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (Outward Normals + Clean UVs)
// ---------------------------------------------------------------------------

type mstgMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mstgMeshBuilder) AddFlatTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 [2]float32) {
	nx, ny, nz := mstgTriNormal(p0, p1, p2)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(b.positions))
	b.positions = append(b.positions, p0, p1, p2)
	b.normals = append(b.normals, n, n, n)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: uv0[0], Y: uv0[1]},
		math3d.Vec2{X: uv1[0], Y: uv1[1]},
		math3d.Vec2{X: uv2[0], Y: uv2[1]},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mstgMeshBuilder) AddFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	nx, ny, nz := mstgTriNormal(p0, p1, p2)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(b.positions))
	b.positions = append(b.positions, p0, p1, p2, p3)
	b.normals = append(b.normals, n, n, n, n)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mstgMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	// +X
	b.AddFlatQuad(
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
	)
	// -X
	b.AddFlatQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
	)
	// +Y
	b.AddFlatQuad(
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
	)
	// -Y
	b.AddFlatQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
	)
	// +Z
	b.AddFlatQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
	)
	// -Z
	b.AddFlatQuad(
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
	)
}

func (b *mstgMeshBuilder) AddOrientedBox(center, right, up, fwd math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + right.X*float32(lx) + up.X*float32(ly) + fwd.X*float32(lz),
			Y: center.Y + right.Y*float32(lx) + up.Y*float32(ly) + fwd.Y*float32(lz),
			Z: center.Z + right.Z*float32(lx) + up.Z*float32(ly) + fwd.Z*float32(lz),
		}
	}
	// +X
	b.AddFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	// -X
	b.AddFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	// +Y
	b.AddFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	// -Y
	b.AddFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
	// +Z
	b.AddFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	// -Z
	b.AddFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
}

func (b *mstgMeshBuilder) AddTube(a, end math3d.Vec3, r0, r1 float64, sides int, capA, capB bool) {
	if sides < 3 {
		sides = 3
	}
	dx := float64(end.X - a.X)
	dy := float64(end.Y - a.Y)
	dz := float64(end.Z - a.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	dirX, dirY, dirZ := dx/length, dy/length, dz/length

	// Choose a helper vector not parallel to dir.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(dirY) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mstgCross3(refX, refY, refZ, dirX, dirY, dirZ)
	ux, uy, uz = mstgNormalize3(ux, uy, uz)
	vx, vy, vz := mstgCross3(dirX, dirY, dirZ, ux, uy, uz)
	vx, vy, vz = mstgNormalize3(vx, vy, vz)

	ringPt := func(base math3d.Vec3, r, angle float64) math3d.Vec3 {
		ca, sa := math.Cos(angle), math.Sin(angle)
		return math3d.Vec3{
			X: base.X + float32(r*(ca*ux+sa*vx)),
			Y: base.Y + float32(r*(ca*uy+sa*vy)),
			Z: base.Z + float32(r*(ca*uz+sa*vz)),
		}
	}

	for i := 0; i < sides; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(sides)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(sides)
		p00 := ringPt(a, r0, t0)
		p01 := ringPt(a, r0, t1)
		p11 := ringPt(end, r1, t1)
		p10 := ringPt(end, r1, t0)

		b.AddFlatQuad(p00, p01, p11, p10)
		if capA && r0 > 1e-5 {
			b.AddFlatTri(a, p01, p00, [2]float32{0.5, 0.5}, [2]float32{1, 0}, [2]float32{0, 0})
		}
		if capB && r1 > 1e-5 {
			b.AddFlatTri(end, p10, p11, [2]float32{0.5, 0.5}, [2]float32{0, 1}, [2]float32{1, 1})
		}
	}
}

func (b *mstgMeshBuilder) addExtrudedPolygon(pts [][2]float64, y0, y1 float64) {
	n := len(pts)
	if n < 3 || y1 <= y0+1e-6 {
		return
	}
	// Ensure polygon is CCW when viewed from +Y (in XZ, signed area of (x, -z) > 0).
	area2 := 0.0
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		area2 += p0[0]*(-p1[1]) - p1[0]*(-p0[1])
	}
	ordered := make([][2]float64, n)
	if area2 >= 0 {
		copy(ordered, pts)
	} else {
		for i := 0; i < n; i++ {
			ordered[i] = pts[n-1-i]
		}
	}

	// Centroid for star-convex top/bottom caps.
	cx, cz := 0.0, 0.0
	for _, p := range ordered {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)
	topC := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}
	botC := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}

	for i := 0; i < n; i++ {
		p0 := ordered[i]
		p1 := ordered[(i+1)%n]
		v00 := math3d.Vec3{X: float32(p0[0]), Y: float32(y0), Z: float32(p0[1])}
		v10 := math3d.Vec3{X: float32(p1[0]), Y: float32(y0), Z: float32(p1[1])}
		v11 := math3d.Vec3{X: float32(p1[0]), Y: float32(y1), Z: float32(p1[1])}
		v01 := math3d.Vec3{X: float32(p0[0]), Y: float32(y1), Z: float32(p0[1])}

		// Side wall facing outward.
		b.AddFlatQuad(v00, v10, v11, v01)
		// Top cap facing +Y.
		b.AddFlatTri(topC, v01, v11, [2]float32{0.5, 0.5}, [2]float32{0, 1}, [2]float32{1, 1})
		// Bottom cap facing -Y.
		b.AddFlatTri(botC, v10, v00, [2]float32{0.5, 0.5}, [2]float32{1, 0}, [2]float32{0, 0})
	}
}

// ---------------------------------------------------------------------------
// Math, Color, and Atomic File I/O Helpers
// ---------------------------------------------------------------------------

func mstgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mstgSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func mstgLerpVec3(a, b math3d.Vec3, t float32) math3d.Vec3 {
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

func mstgCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mstgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mstgTriNormal(p0, p1, p2 math3d.Vec3) (float64, float64, float64) {
	e1x := float64(p1.X - p0.X)
	e1y := float64(p1.Y - p0.Y)
	e1z := float64(p1.Z - p0.Z)
	e2x := float64(p2.X - p0.X)
	e2y := float64(p2.Y - p0.Y)
	e2z := float64(p2.Z - p0.Z)
	return mstgNormalize3(mstgCross3(e1x, e1y, e1z, e2x, e2y, e2z))
}

func mstgComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mstgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mstgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstgCleanZero(v[0]), mstgCleanZero(v[1]), mstgCleanZero(v[2])}
}

func mstgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstgParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mstgSRGBToLinear(float64(r) / 255.0),
		mstgSRGBToLinear(float64(g) / 255.0),
		mstgSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mstgSRGBToLinear(c float64) float64 {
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

func mstgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshstage-*.tmp")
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
