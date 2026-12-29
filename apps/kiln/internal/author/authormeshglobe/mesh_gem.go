package authormeshglobe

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
	mgemDefaultCut    = "brilliant"
	mgemDefaultRadius = 0.15
	mgemDefaultFacets = 12
	mgemMinFacets     = 6
	mgemMaxFacets     = 32
)

// MeshGemOptions configures BuildMeshGem and WriteMeshGemGLB.
type MeshGemOptions struct {
	Cut        string
	Radius     float64
	Facets     int
	Glow       bool
	Setting    bool
	GemColor   string
	MetalColor string
}

// DefaultMeshGemOptions returns the default procedural gemstone generator options.
func DefaultMeshGemOptions() MeshGemOptions {
	return MeshGemOptions{
		Cut:     mgemDefaultCut,
		Radius:  mgemDefaultRadius,
		Facets:  mgemDefaultFacets,
		Glow:    true,
		Setting: false,
	}
}

// MeshGemReport summarizes a BuildMeshGem or WriteMeshGemGLB run.
type MeshGemReport struct {
	Output    string     `json:"output,omitempty"`
	Cut       string     `json:"cut"`
	Radius    float64    `json:"radius"`
	Facets    int        `json:"facets"`
	Glow      bool       `json:"glow"`
	Setting   bool       `json:"setting"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgemNormalizedOpts struct {
	cut        string
	radius     float64
	facets     int
	glow       bool
	setting    bool
	gemColor   [3]float64
	metalColor [3]float64
}

type mgemCutPalette struct {
	gemHex         string
	gemMetallic    float32
	gemRoughness   float32
	metalHex       string
	metalMetallic  float32
	metalRoughness float32
}

func mgemPaletteForCut(cut string) mgemCutPalette {
	switch cut {
	case "emerald":
		return mgemCutPalette{
			gemHex:         "#18c964",
			gemMetallic:    0.08,
			gemRoughness:   0.08,
			metalHex:       "#e2b84a",
			metalMetallic:  0.92,
			metalRoughness: 0.22,
		}
	case "rupee":
		return mgemCutPalette{
			gemHex:         "#22d660",
			gemMetallic:    0.08,
			gemRoughness:   0.09,
			metalHex:       "#d9b24c",
			metalMetallic:  0.90,
			metalRoughness: 0.24,
		}
	case "bipyramid":
		return mgemCutPalette{
			gemHex:         "#4da6ff",
			gemMetallic:    0.10,
			gemRoughness:   0.07,
			metalHex:       "#cfd8e3",
			metalMetallic:  0.92,
			metalRoughness: 0.20,
		}
	case "cabochon":
		return mgemCutPalette{
			gemHex:         "#e02448",
			gemMetallic:    0.06,
			gemRoughness:   0.06,
			metalHex:       "#e5bc4e",
			metalMetallic:  0.92,
			metalRoughness: 0.20,
		}
	default: // brilliant
		return mgemCutPalette{
			gemHex:         "#8ce8ff",
			gemMetallic:    0.10,
			gemRoughness:   0.06,
			metalHex:       "#dce4ec",
			metalMetallic:  0.94,
			metalRoughness: 0.18,
		}
	}
}

func mgemNormalizeOptions(opts MeshGemOptions) (mgemNormalizedOpts, mgemCutPalette, error) {
	cut := strings.ToLower(strings.TrimSpace(opts.Cut))
	if cut == "" {
		cut = mgemDefaultCut
	}
	switch cut {
	case "brilliant", "emerald", "rupee", "bipyramid", "cabochon":
	default:
		return mgemNormalizedOpts{}, mgemCutPalette{}, fmt.Errorf("gen mesh gem: unsupported cut %q (want brilliant, emerald, rupee, bipyramid, or cabochon)", opts.Cut)
	}

	if !mgemIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mgemNormalizedOpts{}, mgemCutPalette{}, fmt.Errorf("gen mesh gem: radius must be finite and > 0, got %v", opts.Radius)
	}
	if opts.Facets < mgemMinFacets || opts.Facets > mgemMaxFacets {
		return mgemNormalizedOpts{}, mgemCutPalette{}, fmt.Errorf("gen mesh gem: facets must be in [%d, %d], got %d", mgemMinFacets, mgemMaxFacets, opts.Facets)
	}

	pal := mgemPaletteForCut(cut)

	gemHex := strings.TrimSpace(opts.GemColor)
	if gemHex == "" {
		gemHex = pal.gemHex
	}
	gemColor, err := mgemParseHexRGBLinear(gemHex)
	if err != nil {
		return mgemNormalizedOpts{}, mgemCutPalette{}, diag.Usagef("-gem-color: %v", err)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = pal.metalHex
	}
	metalColor, err := mgemParseHexRGBLinear(metalHex)
	if err != nil {
		return mgemNormalizedOpts{}, mgemCutPalette{}, diag.Usagef("-metal-color: %v", err)
	}

	return mgemNormalizedOpts{
		cut:        cut,
		radius:     opts.Radius,
		facets:     opts.Facets,
		glow:       opts.Glow,
		setting:    opts.Setting,
		gemColor:   gemColor,
		metalColor: metalColor,
	}, pal, nil
}

// BuildMeshGem constructs a deterministic procedural gemstone scene model centered at the origin.
func BuildMeshGem(opts MeshGemOptions) (*scenemodel.Built, MeshGemReport, error) {
	cfg, pal, err := mgemNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGemReport{}, err
	}

	var gemBuf, settingBuf mgemMeshBuf
	switch cfg.cut {
	case "brilliant":
		mgemBuildBrilliant(&gemBuf, &settingBuf, cfg.radius, cfg.facets, cfg.setting)
	case "emerald":
		mgemBuildEmerald(&gemBuf, &settingBuf, cfg.radius, cfg.setting)
	case "rupee":
		mgemBuildRupee(&gemBuf, &settingBuf, cfg.radius, cfg.setting)
	case "bipyramid":
		mgemBuildBipyramid(&gemBuf, &settingBuf, cfg.radius, cfg.facets, cfg.setting)
	case "cabochon":
		mgemBuildCabochon(&gemBuf, &settingBuf, cfg.radius, cfg.facets, cfg.setting)
	}

	// Center the gemstone (and setting together) around the origin (0, 0, 0).
	gMin, gMax := mgemComputeBounds(gemBuf.positions)
	center := [3]float64{
		(gMin[0] + gMax[0]) * 0.5,
		(gMin[1] + gMax[1]) * 0.5,
		(gMin[2] + gMax[2]) * 0.5,
	}
	gemBuf.Translate(-center[0], -center[1], -center[2])
	if len(settingBuf.positions) > 0 {
		settingBuf.Translate(-center[0], -center[1], -center[2])
	}

	gemMat := scenemodel.Material{
		Name: "gem",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gemColor[0]),
			Y: float32(cfg.gemColor[1]),
			Z: float32(cfg.gemColor[2]),
			W: 1.0,
		},
		Metallic:  pal.gemMetallic,
		Roughness: pal.gemRoughness,
	}
	if cfg.glow {
		gemMat.Emissive = math3d.Vec3{
			X: float32(cfg.gemColor[0] * 0.45),
			Y: float32(cfg.gemColor[1] * 0.45),
			Z: float32(cfg.gemColor[2] * 0.45),
		}
	}

	type submeshSpec struct {
		buf *mgemMeshBuf
		mat scenemodel.Material
	}
	specs := []submeshSpec{
		{buf: &gemBuf, mat: gemMat},
	}
	if cfg.setting && len(settingBuf.positions) > 0 {
		specs = append(specs, submeshSpec{
			buf: &settingBuf,
			mat: scenemodel.Material{
				Name: "setting",
				BaseColor: math3d.Vec4{
					X: float32(cfg.metalColor[0]),
					Y: float32(cfg.metalColor[1]),
					Z: float32(cfg.metalColor[2]),
					W: 1.0,
				},
				Metallic:  pal.metalMetallic,
				Roughness: pal.metalRoughness,
			},
		})
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for i, sp := range specs {
		if len(sp.buf.positions) == 0 {
			continue
		}
		pMin, pMax := mgemComputeBounds(sp.buf.positions)
		if !hasBounds {
			bMin, bMax = pMin, pMax
			hasBounds = true
		} else {
			for axis := 0; axis < 3; axis++ {
				if pMin[axis] < bMin[axis] {
					bMin[axis] = pMin[axis]
				}
				if pMax[axis] > bMax[axis] {
					bMax[axis] = pMax[axis]
				}
			}
		}
		totalTris += len(sp.buf.indices) / 3
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.buf.positions,
				Normals:   sp.buf.normals,
				UVs:       sp.buf.uvs,
				Indices:   sp.buf.indices,
			}),
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material:   sp.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
	}

	root := scene3d.NewNode("main")
	nodeName := "meshgem_" + cfg.cut
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGemReport{}, fmt.Errorf("gen mesh gem: build scene graph: %w", err)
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

	rep := MeshGemReport{
		Cut:       cfg.cut,
		Radius:    cfg.radius,
		Facets:    cfg.facets,
		Glow:      cfg.glow,
		Setting:   cfg.setting,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mgemCleanVec3(bMin),
		BoundsMax: mgemCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGemGLB generates a procedural gemstone mesh and writes it atomically to outPath.
func WriteMeshGemGLB(outPath string, opts MeshGemOptions) (MeshGemReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGemReport{}, errors.New("gen mesh gem: output path is required")
	}

	built, rep, err := BuildMeshGem(opts)
	if err != nil {
		return MeshGemReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGemReport{}, fmt.Errorf("gen mesh gem: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGemReport{}, fmt.Errorf("gen mesh gem: mkdir: %w", err)
	}
	if err := mgemWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGemReport{}, fmt.Errorf("gen mesh gem: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mgemBuildBrilliant builds a classic round brilliant-cut diamond with flat table,
// star and kite crown facets, girdle rim, lower girdle facets, and pointed pavilion culet.
func mgemBuildBrilliant(gem, setting *mgemMeshBuf, radius float64, facets int, withSetting bool) {
	hCrown := 0.34 * radius
	girdleHalf := 0.045 * radius
	hPav := 0.86 * radius

	yTable := hCrown + girdleHalf
	yStar := 0.52*hCrown + girdleHalf
	yGTop := girdleHalf
	yGBot := -girdleHalf
	yPav := -0.38*hPav - girdleHalf
	yCulet := -hPav - girdleHalf

	rTable := 0.56 * radius
	rStar := 0.78 * radius
	rPav := 0.52 * radius

	tableRing := mgemCircleRing(facets, rTable, yTable, 0)
	starRing := mgemCircleRing(facets, rStar, yStar, math.Pi/float64(facets))
	girdleTop := mgemCircleRing(2*facets, radius, yGTop, 0)
	girdleBot := mgemCircleRing(2*facets, radius, yGBot, 0)
	pavRing := mgemCircleRing(facets, rPav, yPav, math.Pi/float64(facets))

	tableCenter := [3]float64{0, yTable, 0}
	culet := [3]float64{0, yCulet, 0}

	// Flat top table polygon.
	for i := 0; i < facets; i++ {
		next := (i + 1) % facets
		gem.AddFlatTri(tableCenter, tableRing[i], tableRing[next])
	}

	// Star facets, crown kite facets, and upper girdle facets.
	for i := 0; i < facets; i++ {
		next := (i + 1) % facets
		prev := (i + facets - 1) % facets

		// Star facet triangle.
		gem.AddFlatTri(tableRing[i], starRing[i], tableRing[next])

		// Crown bezel/kite facet quad.
		gem.AddFlatQuad(tableRing[i], starRing[prev], girdleTop[2*i], starRing[i])

		// Upper girdle triangles.
		g0 := girdleTop[2*i]
		g1 := girdleTop[2*i+1]
		g2 := girdleTop[(2*i+2)%(2*facets)]
		gem.AddFlatTri(starRing[i], g0, g1)
		gem.AddFlatTri(starRing[i], g1, g2)
	}

	// Girdle rim quads.
	nG := 2 * facets
	for k := 0; k < nG; k++ {
		next := (k + 1) % nG
		gem.AddFlatQuad(girdleTop[k], girdleBot[k], girdleBot[next], girdleTop[next])
	}

	// Lower girdle triangles and main pavilion kite facets.
	for i := 0; i < facets; i++ {
		prev := (i + facets - 1) % facets
		g0 := girdleBot[2*i]
		g1 := girdleBot[2*i+1]
		g2 := girdleBot[(2*i+2)%(2*facets)]

		gem.AddFlatTri(g0, pavRing[i], g1)
		gem.AddFlatTri(g1, pavRing[i], g2)
		gem.AddFlatQuad(g0, pavRing[prev], culet, pavRing[i])
	}

	if withSetting {
		mgemAddBezelRing(setting, girdleTop, 0.015*radius, 0.09*radius, -0.14*radius, 0.05*radius)
		mgemAddRadialProngs(setting, 6, radius, yGBot-0.12*radius, yGTop+0.20*radius, 0.055*radius, 0)
	}
}

// mgemBuildEmerald builds a rectangular step-cut emerald with cropped octagonal corners,
// tiered crown table steps, girdle band, and stepped pavilion converging to a linear keel.
func mgemBuildEmerald(gem, setting *mgemMeshBuf, radius float64, withSetting bool) {
	rx := 0.78 * radius
	rz := radius
	chamfer := 0.24 * radius

	type stepTier struct {
		sx, sz float64
		y      float64
	}
	tiers := []stepTier{
		{sx: 0.54, sz: 0.62, y: 0.44 * radius},  // 0: table
		{sx: 0.76, sz: 0.80, y: 0.28 * radius},  // 1: crown step 1
		{sx: 0.92, sz: 0.94, y: 0.14 * radius},  // 2: crown step 2
		{sx: 1.00, sz: 1.00, y: 0.05 * radius},  // 3: girdle top
		{sx: 1.00, sz: 1.00, y: -0.05 * radius}, // 4: girdle bottom
		{sx: 0.78, sz: 0.82, y: -0.24 * radius}, // 5: pavilion step 1
		{sx: 0.48, sz: 0.56, y: -0.46 * radius}, // 6: pavilion step 2
	}

	rings := make([][][3]float64, len(tiers))
	for t, spec := range tiers {
		c := chamfer * (spec.sx + spec.sz) * 0.5
		rings[t] = mgemOctagonRing(rx*spec.sx, rz*spec.sz, c, spec.y)
	}

	// Flat top table.
	tableCenter := [3]float64{0, tiers[0].y, 0}
	for i := 0; i < 8; i++ {
		next := (i + 1) % 8
		gem.AddFlatTri(tableCenter, rings[0][i], rings[0][next])
	}

	// Step bands between consecutive octagonal rings.
	for t := 0; t < len(rings)-1; t++ {
		upper := rings[t]
		lower := rings[t+1]
		for i := 0; i < 8; i++ {
			next := (i + 1) % 8
			gem.AddFlatQuad(upper[i], lower[i], lower[next], upper[next])
		}
	}

	// Pavilion keel ridge along Z.
	yKeel := -0.66 * radius
	keelZ := 0.24 * radius
	kFront := [3]float64{0, yKeel, keelZ}
	kBack := [3]float64{0, yKeel, -keelZ}
	p := rings[len(rings)-1]

	gem.AddFlatTri(p[7], kFront, p[0])
	gem.AddFlatTri(p[0], kFront, p[1])
	gem.AddFlatQuad(p[1], kFront, kBack, p[2])
	gem.AddFlatTri(p[2], kBack, p[3])
	gem.AddFlatTri(p[3], kBack, p[4])
	gem.AddFlatTri(p[4], kBack, p[5])
	gem.AddFlatQuad(p[5], kBack, kFront, p[6])
	gem.AddFlatTri(p[6], kFront, p[7])

	if withSetting {
		mgemAddBezelRing(setting, rings[3], 0.015*radius, 0.09*radius, -0.16*radius, 0.04*radius)
		// 4 corner claw prongs positioned at the midpoints of the 4 cropped corners.
		corners := [][2]int{{0, 1}, {2, 3}, {4, 5}, {6, 7}}
		for _, pair := range corners {
			a := rings[3][pair[0]]
			b := rings[3][pair[1]]
			midX := (a[0] + b[0]) * 0.5
			midZ := (a[2] + b[2]) * 0.5
			dirX, _, dirZ := mgemNormalize3(midX, 0, midZ)
			mgemAddClawProng(setting, midX, midZ, dirX, dirZ, -0.18*radius, 0.22*radius, 0.06*radius)
		}
	}
}

// mgemBuildRupee builds an upright elongated hexagonal RPG rupee crystal with
// crisp beveled front/back faces, thin edge girdle, and pointed top/bottom tips.
func mgemBuildRupee(gem, setting *mgemMeshBuf, radius float64, withSetting bool) {
	hHalf := radius
	wHalf := 0.56 * radius
	midY := 0.48 * radius
	tHalf := 0.28 * radius
	gHalf := 0.04 * radius

	// 6 perimeter vertices in XY plane, ordered CCW when viewed from +Z.
	outline := [6][2]float64{
		{0, hHalf},      // 0: top tip
		{-wHalf, midY},  // 1: upper-left
		{-wHalf, -midY}, // 2: lower-left
		{0, -hHalf},     // 3: bottom tip
		{wHalf, -midY},  // 4: lower-right
		{wHalf, midY},   // 5: upper-right
	}

	var fTable, fGirdle, bGirdle, bTable [6][3]float64
	for i, pt := range outline {
		fTable[i] = [3]float64{pt[0] * 0.60, pt[1] * 0.64, tHalf}
		fGirdle[i] = [3]float64{pt[0], pt[1], gHalf}
		bGirdle[i] = [3]float64{pt[0], pt[1], -gHalf}
		bTable[i] = [3]float64{pt[0] * 0.60, pt[1] * 0.64, -tHalf}
	}

	frontCenter := [3]float64{0, 0, tHalf}
	backCenter := [3]float64{0, 0, -tHalf}

	for i := 0; i < 6; i++ {
		next := (i + 1) % 6
		// Front flat hexagonal face.
		gem.AddFlatTri(frontCenter, fTable[i], fTable[next])
		// Front beveled facets.
		gem.AddFlatQuad(fTable[i], fGirdle[i], fGirdle[next], fTable[next])
		// Thin outer girdle rim.
		gem.AddFlatQuad(fGirdle[i], bGirdle[i], bGirdle[next], fGirdle[next])
		// Back beveled facets.
		gem.AddFlatQuad(bGirdle[i], bTable[i], bTable[next], bGirdle[next])
		// Back flat hexagonal face.
		gem.AddFlatTri(backCenter, bTable[next], bTable[i])
	}

	if withSetting {
		// Metallic waist collar hugging the rupee's midsection cross-section.
		collarH := 0.14 * radius
		wx := wHalf + 0.02*radius
		wz := tHalf + 0.02*radius
		// Octagonal collar loop in XZ plane around the waist.
		waistLoop := mgemOctagonRing(wx, wz, 0.12*radius, 0)
		mgemAddBezelRing(setting, waistLoop, 0.0, 0.065*radius, -collarH, collarH)

		// 4 shoulder clasp prongs gripping the side corners.
		shoulders := [][2]float64{
			{-wHalf, midY},
			{-wHalf, -midY},
			{wHalf, -midY},
			{wHalf, midY},
		}
		for _, sh := range shoulders {
			sx := sh[0] * 1.03
			sy := sh[1] * 0.96
			s := 0.055 * radius
			setting.AddBox(sx-s, sy-s, -gHalf-s*1.2, sx+s, sy+s, gHalf+s*1.2)
		}
	}
}

// mgemBuildBipyramid builds a tall double-ended fantasy crystal diamond bipyramid
// with upper/lower faceted shoulders and a crisp equatorial girdle belt.
func mgemBuildBipyramid(gem, setting *mgemMeshBuf, radius float64, facets int, withSetting bool) {
	hApex := 1.45 * radius
	yMid := 0.56 * radius
	rMid := 0.74 * radius
	gHalf := 0.05 * radius

	topApex := [3]float64{0, hApex, 0}
	botApex := [3]float64{0, -hApex, 0}

	upperMid := mgemCircleRing(facets, rMid, yMid, 0)
	girdleTop := mgemCircleRing(facets, radius, gHalf, 0)
	girdleBot := mgemCircleRing(facets, radius, -gHalf, 0)
	lowerMid := mgemCircleRing(facets, rMid, -yMid, 0)

	for i := 0; i < facets; i++ {
		next := (i + 1) % facets
		// Top pyramid facets.
		gem.AddFlatTri(topApex, upperMid[i], upperMid[next])
		// Upper shoulder facets.
		gem.AddFlatQuad(upperMid[i], girdleTop[i], girdleTop[next], upperMid[next])
		// Equatorial girdle band.
		gem.AddFlatQuad(girdleTop[i], girdleBot[i], girdleBot[next], girdleTop[next])
		// Lower shoulder facets.
		gem.AddFlatQuad(girdleBot[i], lowerMid[i], lowerMid[next], girdleBot[next])
		// Bottom pyramid facets.
		gem.AddFlatTri(botApex, lowerMid[next], lowerMid[i])
	}

	if withSetting {
		mgemAddBezelRing(setting, girdleTop, 0.015*radius, 0.09*radius, -0.14*radius, 0.04*radius)
		mgemAddRadialProngs(setting, 6, radius, -0.16*radius, 0.24*radius, 0.055*radius, 0)
	}
}

// mgemBuildCabochon builds a smooth domed oval polished jewel with a subtle girdle
// and gently beveled underside, optionally set inside a metallic bezel and claw prongs.
func mgemBuildCabochon(gem, setting *mgemMeshBuf, radius float64, facets int, withSetting bool) {
	rx := 0.82 * radius
	rz := radius
	hDome := 0.62 * radius
	yGirdleBot := -0.07 * radius
	yBase := -0.18 * radius
	const domeRings = 8

	// Smooth dome rings from top crown down to equator (y = 0).
	ringPos := make([][][3]float64, domeRings+1)
	ringNrm := make([][][3]float64, domeRings+1)
	for r := 0; r <= domeRings; r++ {
		// phi goes from pi/2 (apex) down to 0 (equator).
		phi := (math.Pi * 0.5) * float64(domeRings-r) / float64(domeRings)
		cosP := math.Cos(phi)
		sinP := math.Sin(phi)
		ringPos[r] = make([][3]float64, facets)
		ringNrm[r] = make([][3]float64, facets)
		for i := 0; i < facets; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(facets)
			sinT := math.Sin(theta)
			cosT := math.Cos(theta)
			x := rx * cosP * sinT
			y := hDome * sinP
			z := rz * cosP * cosT
			ringPos[r][i] = [3]float64{x, y, z}
			// Analytical ellipsoid outward normal: (x/rx^2, y/hDome^2, z/rz^2).
			nx, ny, nz := mgemNormalize3(x/(rx*rx), y/(hDome*hDome), z/(rz*rz))
			ringNrm[r][i] = [3]float64{nx, ny, nz}
		}
	}

	apex := [3]float64{0, hDome, 0}
	apexNrm := [3]float64{0, 1, 0}

	// Dome cap triangles (r = 0 is apex, r = 1 is first ring).
	for i := 0; i < facets; i++ {
		next := (i + 1) % facets
		u0 := (float64(i) + 0.5) / float64(facets)
		u1 := float64(i) / float64(facets)
		u2 := float64(i+1) / float64(facets)
		v1 := 1.0 - 1.0/float64(domeRings)
		gem.AddSmoothTri(
			apex, apexNrm, [2]float64{u0, 1.0},
			ringPos[1][i], ringNrm[1][i], [2]float64{u1, v1},
			ringPos[1][next], ringNrm[1][next], [2]float64{u2, v1},
		)
	}

	// Dome latitude bands.
	for r := 1; r < domeRings; r++ {
		v0 := 1.0 - float64(r)/float64(domeRings)
		v1 := 1.0 - float64(r+1)/float64(domeRings)
		for i := 0; i < facets; i++ {
			next := (i + 1) % facets
			u0 := float64(i) / float64(facets)
			u1 := float64(i+1) / float64(facets)
			gem.AddSmoothQuad(
				ringPos[r][i], ringNrm[r][i], [2]float64{u0, v0},
				ringPos[r+1][i], ringNrm[r+1][i], [2]float64{u0, v1},
				ringPos[r+1][next], ringNrm[r+1][next], [2]float64{u1, v1},
				ringPos[r][next], ringNrm[r][next], [2]float64{u1, v0},
			)
		}
	}

	// Girdle band and beveled underside.
	equator := ringPos[domeRings]
	girdleBot := make([][3]float64, facets)
	baseRing := make([][3]float64, facets)
	for i := 0; i < facets; i++ {
		girdleBot[i] = [3]float64{equator[i][0], yGirdleBot, equator[i][2]}
		baseRing[i] = [3]float64{equator[i][0] * 0.84, yBase, equator[i][2] * 0.84}
	}
	baseCenter := [3]float64{0, yBase, 0}

	for i := 0; i < facets; i++ {
		next := (i + 1) % facets
		gem.AddFlatQuad(equator[i], girdleBot[i], girdleBot[next], equator[next])
		gem.AddFlatQuad(girdleBot[i], baseRing[i], baseRing[next], girdleBot[next])
		gem.AddFlatTri(baseCenter, baseRing[next], baseRing[i])
	}

	if withSetting {
		mgemAddBezelRing(setting, equator, 0.01*radius, 0.095*radius, yBase-0.02*radius, 0.09*radius)
		// 6 prongs around the oval perimeter.
		for k := 0; k < 6; k++ {
			theta := 2.0 * math.Pi * float64(k) / 6.0
			px := rx * math.Sin(theta)
			pz := rz * math.Cos(theta)
			dirX, _, dirZ := mgemNormalize3(px/(rx*rx), 0, pz/(rz*rz))
			mgemAddClawProng(setting, px, pz, dirX, dirZ, yBase-0.01*radius, 0.24*radius, 0.055*radius)
		}
	}
}

// mgemCircleRing returns n points in CCW order around +Y at radius r and height y.
func mgemCircleRing(n int, r, y, phase float64) [][3]float64 {
	ring := make([][3]float64, n)
	for i := 0; i < n; i++ {
		theta := phase + 2.0*math.Pi*float64(i)/float64(n)
		ring[i] = [3]float64{r * math.Sin(theta), y, r * math.Cos(theta)}
	}
	return ring
}

// mgemOctagonRing returns 8 cropped-corner rectangle points in CCW order around +Y.
func mgemOctagonRing(rx, rz, chamfer, y float64) [][3]float64 {
	c := math.Min(chamfer, math.Min(rx*0.45, rz*0.45))
	return [][3]float64{
		{rx - c, y, rz},   // 0
		{rx, y, rz - c},   // 1
		{rx, y, -rz + c},  // 2
		{rx - c, y, -rz},  // 3
		{-rx + c, y, -rz}, // 4
		{-rx, y, -rz + c}, // 5
		{-rx, y, rz - c},  // 6
		{-rx + c, y, rz},  // 7
	}
}

// mgemAddBezelRing extrudes a closed hollow metallic collet ring around a CCW perimeter loop.
func mgemAddBezelRing(buf *mgemMeshBuf, loop [][3]float64, innerOffset, thickness, yBot, yTop float64) {
	n := len(loop)
	if n < 3 {
		return
	}
	inTop := make([][3]float64, n)
	inBot := make([][3]float64, n)
	outTop := make([][3]float64, n)
	outBot := make([][3]float64, n)

	for i := 0; i < n; i++ {
		p := loop[i]
		dx, _, dz := mgemNormalize3(p[0], 0, p[2])
		inX := p[0] + dx*innerOffset
		inZ := p[2] + dz*innerOffset
		outX := p[0] + dx*(innerOffset+thickness)
		outZ := p[2] + dz*(innerOffset+thickness)

		inTop[i] = [3]float64{inX, yTop, inZ}
		inBot[i] = [3]float64{inX, yBot, inZ}
		outTop[i] = [3]float64{outX, yTop, outZ}
		outBot[i] = [3]float64{outX, yBot, outZ}
	}

	for i := 0; i < n; i++ {
		next := (i + 1) % n
		// Outer wall (CCW outward).
		buf.AddFlatQuad(outTop[i], outBot[i], outBot[next], outTop[next])
		// Inner wall (faces inward toward gem).
		buf.AddFlatQuad(inTop[next], inBot[next], inBot[i], inTop[i])
		// Top rim (+Y).
		buf.AddFlatQuad(inTop[i], outTop[i], outTop[next], inTop[next])
		// Bottom rim (-Y).
		buf.AddFlatQuad(outBot[i], inBot[i], inBot[next], outBot[next])
	}
}

// mgemAddRadialProngs places count evenly spaced metallic claw prongs around a circular girdle.
func mgemAddRadialProngs(buf *mgemMeshBuf, count int, radius, yBot, yTop, prongRadius, phase float64) {
	for k := 0; k < count; k++ {
		theta := phase + 2.0*math.Pi*float64(k)/float64(count)
		dirX := math.Sin(theta)
		dirZ := math.Cos(theta)
		mgemAddClawProng(buf, radius*dirX, radius*dirZ, dirX, dirZ, yBot, yTop, prongRadius)
	}
}

// mgemAddClawProng builds a tapered 6-sided metallic claw prong curving over the girdle onto the crown.
func mgemAddClawProng(buf *mgemMeshBuf, gx, gz, dirX, dirZ, yBot, yTop, prongR float64) {
	// Tangent perpendicular to radial direction in XZ.
	tanX := dirZ
	tanZ := -dirX

	yMid := (yBot + yTop) * 0.5
	// 4 cross-section stations from bottom collet up to inward-hooked claw tip.
	type station struct {
		radialOff float64
		y         float64
		r         float64
	}
	stations := []station{
		{radialOff: prongR * 0.85, y: yBot, r: prongR * 0.85},
		{radialOff: prongR * 0.95, y: yMid, r: prongR * 0.95},
		{radialOff: prongR * 0.35, y: yTop - prongR*0.5, r: prongR * 0.78},
		{radialOff: -prongR * 0.55, y: yTop, r: prongR * 0.42},
	}

	const sides = 6
	rings := make([][][3]float64, len(stations))
	for s, st := range stations {
		cx := gx + dirX*st.radialOff
		cy := st.y
		cz := gz + dirZ*st.radialOff
		rings[s] = make([][3]float64, sides)
		for i := 0; i < sides; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(sides)
			ca := math.Cos(a) * st.r
			sa := math.Sin(a) * st.r
			rings[s][i] = [3]float64{
				cx + dirX*ca + tanX*sa,
				cy,
				cz + dirZ*ca + tanZ*sa,
			}
		}
	}

	// Connect stations (note rings are ordered CCW around +Y since (dirX, 0, dirZ) x (tanX, 0, tanZ) = (0, -1, 0)?
	// Check: dir=(0,0,1), tan=(1,0,0) -> a=0 is +Z, a=pi/2 is +X -> CCW around +Y!).
	for s := 0; s < len(rings)-1; s++ {
		lower := rings[s]
		upper := rings[s+1]
		for i := 0; i < sides; i++ {
			next := (i + 1) % sides
			buf.AddFlatQuad(upper[i], lower[i], lower[next], upper[next])
		}
	}

	// Bottom cap.
	botC := [3]float64{gx + dirX*stations[0].radialOff, stations[0].y, gz + dirZ*stations[0].radialOff}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		buf.AddFlatTri(botC, rings[0][next], rings[0][i])
	}

	// Top rounded tip cap.
	last := stations[len(stations)-1]
	tip := [3]float64{gx + dirX*(last.radialOff-last.r*0.2), last.y + last.r*0.5, gz + dirZ*(last.radialOff-last.r*0.2)}
	topRing := rings[len(rings)-1]
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		buf.AddFlatTri(tip, topRing[i], topRing[next])
	}
}

type mgemMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mgemMeshBuf) AddVertex(p, n [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (b *mgemMeshBuf) AddFlatTri(p0, p1, p2 [3]float64) {
	n := mgemTriNormal(p0, p1, p2)
	i0 := b.AddVertex(p0, n, mgemSphericalUV(p0))
	i1 := b.AddVertex(p1, n, mgemSphericalUV(p1))
	i2 := b.AddVertex(p2, n, mgemSphericalUV(p2))
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mgemMeshBuf) AddFlatQuad(p0, p1, p2, p3 [3]float64) {
	n := mgemTriNormal(p0, p1, p2)
	i0 := b.AddVertex(p0, n, mgemSphericalUV(p0))
	i1 := b.AddVertex(p1, n, mgemSphericalUV(p1))
	i2 := b.AddVertex(p2, n, mgemSphericalUV(p2))
	i3 := b.AddVertex(p3, n, mgemSphericalUV(p3))
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mgemMeshBuf) AddSmoothTri(
	p0, n0 [3]float64, uv0 [2]float64,
	p1, n1 [3]float64, uv1 [2]float64,
	p2, n2 [3]float64, uv2 [2]float64,
) {
	i0 := b.AddVertex(p0, n0, uv0)
	i1 := b.AddVertex(p1, n1, uv1)
	i2 := b.AddVertex(p2, n2, uv2)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mgemMeshBuf) AddSmoothQuad(
	p0, n0 [3]float64, uv0 [2]float64,
	p1, n1 [3]float64, uv1 [2]float64,
	p2, n2 [3]float64, uv2 [2]float64,
	p3, n3 [3]float64, uv3 [2]float64,
) {
	i0 := b.AddVertex(p0, n0, uv0)
	i1 := b.AddVertex(p1, n1, uv1)
	i2 := b.AddVertex(p2, n2, uv2)
	i3 := b.AddVertex(p3, n3, uv3)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mgemMeshBuf) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddFlatQuad(p011, p001, p101, p111) // +Z
	b.AddFlatQuad(p110, p100, p000, p010) // -Z
	b.AddFlatQuad(p111, p101, p100, p110) // +X
	b.AddFlatQuad(p010, p000, p001, p011) // -X
	b.AddFlatQuad(p010, p011, p111, p110) // +Y
	b.AddFlatQuad(p001, p000, p100, p101) // -Y
}

func (b *mgemMeshBuf) Translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range b.positions {
		b.positions[i].X += fx
		b.positions[i].Y += fy
		b.positions[i].Z += fz
	}
}

func mgemSphericalUV(p [3]float64) [2]float64 {
	nx, ny, nz := mgemNormalize3(p[0], p[1], p[2])
	u := 0.5 + math.Atan2(nx, nz)/(2.0*math.Pi)
	if ny < -1 {
		ny = -1
	} else if ny > 1 {
		ny = 1
	}
	v := 0.5 + math.Asin(ny)/math.Pi
	return [2]float64{u, v}
}

func mgemTriNormal(p0, p1, p2 [3]float64) [3]float64 {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	return mgemNormVec3(mgemCross3(e1, e2))
}

func mgemCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgemNormVec3(v [3]float64) [3]float64 {
	x, y, z := mgemNormalize3(v[0], v[1], v[2])
	return [3]float64{x, y, z}
}

func mgemNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgemComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mgemCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgemCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgemCleanZero(v[0]), mgemCleanZero(v[1]), mgemCleanZero(v[2])}
}

func mgemIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgemParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mgemSRGBToLinear(float64(r) / 255.0),
		mgemSRGBToLinear(float64(g) / 255.0),
		mgemSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgemSRGBToLinear(c float64) float64 {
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

func mgemWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgem-*.tmp")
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
