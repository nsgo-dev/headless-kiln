package authormeshdam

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
	mcinDefaultStyle       = "pickup"
	mcinDefaultCount       = 12
	mcinDefaultGlow        = false
	mcinDefaultSeed  int64 = 1

	mcinDefaultPickupRadius = 0.12
	mcinDefaultStackRadius  = 0.03

	mcinMinCount = 1
	mcinMaxCount = 40
)

// MeshCoinOptions configures BuildMeshCoin and WriteMeshCoinGLB.
type MeshCoinOptions struct {
	Style       string
	Radius      float64
	Count       int
	Glow        bool
	MetalColor  string
	AccentColor string
	Seed        int64
}

// DefaultMeshCoinOptions returns the default procedural coin generator options.
func DefaultMeshCoinOptions() MeshCoinOptions {
	return MeshCoinOptions{
		Style: mcinDefaultStyle,
		Count: mcinDefaultCount,
		Glow:  mcinDefaultGlow,
		Seed:  mcinDefaultSeed,
	}
}

// MeshCoinReport summarizes a BuildMeshCoin or WriteMeshCoinGLB run.
type MeshCoinReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Count     int        `json:"count"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcinNormalizedOpts struct {
	style       string
	radius      float64
	count       int
	glow        bool
	metalColor  [3]float64
	accentColor [3]float64
	seed        int64
}

func mcinStyleDefaults(style string) (radius float64, metalHex, accentHex string) {
	switch style {
	case "stack", "pile":
		return mcinDefaultStackRadius, "#e8b923", "#fff0a6"
	case "ancient":
		return mcinDefaultPickupRadius, "#b8863b", "#d9b25f"
	case "credchip":
		return mcinDefaultPickupRadius, "#6d7d8c", "#00e5ff"
	default: // pickup
		return mcinDefaultPickupRadius, "#e8b923", "#fff0a6"
	}
}

func mcinNormalizeOptions(opts MeshCoinOptions) (mcinNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcinDefaultStyle
	}
	switch style {
	case "pickup", "stack", "pile", "ancient", "credchip":
	default:
		return mcinNormalizedOpts{}, fmt.Errorf("gen mesh coin: unsupported style %q (want pickup, stack, pile, ancient, or credchip)", opts.Style)
	}

	defRadius, defMetal, defAccent := mcinStyleDefaults(style)

	if !mcinIsFinite(opts.Radius) || opts.Radius < 0 {
		return mcinNormalizedOpts{}, fmt.Errorf("gen mesh coin: radius must be finite and >= 0, got %v", opts.Radius)
	}
	radius := opts.Radius
	if radius == 0 {
		radius = defRadius
	}

	count := opts.Count
	if count < mcinMinCount || count > mcinMaxCount {
		return mcinNormalizedOpts{}, fmt.Errorf("gen mesh coin: count must be in [%d, %d], got %d", mcinMinCount, mcinMaxCount, count)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = defMetal
	}
	metalColor, err := mcinParseHexRGBLinear(metalHex)
	if err != nil {
		return mcinNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = defAccent
	}
	accentColor, err := mcinParseHexRGBLinear(accentHex)
	if err != nil {
		return mcinNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mcinNormalizedOpts{
		style:       style,
		radius:      radius,
		count:       count,
		glow:        opts.Glow,
		metalColor:  metalColor,
		accentColor: accentColor,
		seed:        opts.Seed,
	}, nil
}

// BuildMeshCoin constructs a deterministic procedural coin, stack, treasure pile,
// ancient square-hole coin, or sci-fi credit chip scene model.
func BuildMeshCoin(opts MeshCoinOptions) (*scenemodel.Built, MeshCoinReport, error) {
	cfg, err := mcinNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCoinReport{}, err
	}

	metalBuf := &mcinMeshBuf{}
	accentBuf := &mcinMeshBuf{}
	contactBuf := &mcinMeshBuf{}

	switch cfg.style {
	case "pickup":
		mcinBuildPickup(cfg, metalBuf, accentBuf)
	case "stack":
		mcinBuildStack(cfg, metalBuf, accentBuf)
	case "pile":
		mcinBuildPile(cfg, metalBuf, accentBuf)
	case "ancient":
		mcinBuildAncient(cfg, metalBuf, accentBuf)
	case "credchip":
		mcinBuildCredChip(cfg, metalBuf, accentBuf, contactBuf)
	}

	// Ground all generated geometry uniformly so BoundsMin[1] == 0.
	mcinGroundBuffers(metalBuf, accentBuf, contactBuf)

	metalMat, accentMat, contactMat := mcinBuildMaterials(cfg)

	var parts []scenemodel.Part
	appendPart := func(buf *mcinMeshBuf, mat scenemodel.Material) {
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

	appendPart(metalBuf, metalMat)
	appendPart(contactBuf, contactMat)
	appendPart(accentBuf, accentMat)

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		pMin, pMax := mcinComputeBounds(p.Mesh.Positions)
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
	node := scene3d.NewNode("coin")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCoinReport{}, fmt.Errorf("gen mesh coin: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"coin": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "coin",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshCoinReport{
		Style:     cfg.style,
		Radius:    cfg.radius,
		Count:     cfg.count,
		Glow:      cfg.glow,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcinCleanVec3(bMin),
		BoundsMax: mcinCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCoinGLB generates a coin mesh and writes it atomically to outPath.
func WriteMeshCoinGLB(outPath string, opts MeshCoinOptions) (MeshCoinReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCoinReport{}, errors.New("gen mesh coin: output path is required")
	}

	built, rep, err := BuildMeshCoin(opts)
	if err != nil {
		return MeshCoinReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCoinReport{}, fmt.Errorf("gen mesh coin: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCoinReport{}, fmt.Errorf("gen mesh coin: mkdir: %w", err)
	}
	if err := mcinWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCoinReport{}, fmt.Errorf("gen mesh coin: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcinBuildMaterials(cfg mcinNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	metalMetallic := float32(0.92)
	metalRoughness := float32(0.22)
	accentMetallic := float32(0.95)
	accentRoughness := float32(0.16)
	glowScale := 0.85

	switch cfg.style {
	case "ancient":
		metalMetallic = 0.84
		metalRoughness = 0.38
		accentMetallic = 0.88
		accentRoughness = 0.30
		glowScale = 0.75
	case "credchip":
		metalMetallic = 0.88
		metalRoughness = 0.28
		accentMetallic = 0.20
		accentRoughness = 0.18
		glowScale = 1.60
	}

	var emissive math3d.Vec3
	if cfg.glow {
		emissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * glowScale),
			Y: float32(cfg.accentColor[1] * glowScale),
			Z: float32(cfg.accentColor[2] * glowScale),
		}
	}

	metalMat := scenemodel.Material{
		Name: "metal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1.0,
		},
		Roughness: metalRoughness,
		Metallic:  metalMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	accentMat := scenemodel.Material{
		Name: "accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Roughness: accentRoughness,
		Metallic:  accentMetallic,
		Emissive:  emissive,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	contactColor := [3]float64{
		mcinSRGBToLinear(0.90),
		mcinSRGBToLinear(0.72),
		mcinSRGBToLinear(0.24),
	}
	contactMat := scenemodel.Material{
		Name: "contacts",
		BaseColor: math3d.Vec4{
			X: float32(contactColor[0]),
			Y: float32(contactColor[1]),
			Z: float32(contactColor[2]),
			W: 1.0,
		},
		Roughness: 0.20,
		Metallic:  0.95,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	return metalMat, accentMat, contactMat
}

// mcinBuildPickup builds a standing vertical beveled gold coin/medallion with a raised
// outer rim, recessed faces, and a double-sided embossed 4-point star/diamond crest.
func mcinBuildPickup(cfg mcinNormalizedOpts, metalBuf, accentBuf *mcinMeshBuf) {
	r := cfg.radius
	halfThick := r * 0.14
	xform := mcinMakeXform([3]float64{0, r, 0}, math.Pi*0.5, 0, 0)

	mcinAddBeveledCoin(metalBuf, r, halfThick, 28, xform)
	mcinAddStarCrest(accentBuf, r*0.54, halfThick*0.62, halfThick*1.08, 4, true, xform)
}

// mcinBuildStack builds neat, slightly jittered vertical coin stack(s) grounded at Y=0.
func mcinBuildStack(cfg mcinNormalizedOpts, metalBuf, accentBuf *mcinMeshBuf) {
	r := cfg.radius
	halfThick := r * 0.11
	coinH := halfThick * 2.0
	rng := mcinNewRNG(cfg.seed)

	type stackSpec struct {
		cx, cz float64
		n      int
	}
	var stacks []stackSpec
	switch {
	case cfg.count <= 14:
		stacks = []stackSpec{{0, 0, cfg.count}}
	case cfg.count <= 26:
		n1 := (cfg.count * 3) / 5
		n2 := cfg.count - n1
		sep := r * 2.18
		stacks = []stackSpec{
			{-sep * 0.45, -r * 0.15, n1},
			{sep * 0.55, r * 0.18, n2},
		}
	default:
		n1 := (cfg.count * 4) / 9
		n2 := (cfg.count - n1) / 2
		n3 := cfg.count - n1 - n2
		sep := r * 2.18
		stacks = []stackSpec{
			{0, -sep * 0.45, n1},
			{-sep * 0.52, sep * 0.45, n2},
			{sep * 0.52, sep * 0.45, n3},
		}
	}

	for _, st := range stacks {
		dx, dz := 0.0, 0.0
		for i := 0; i < st.n; i++ {
			if i > 0 {
				dx = mcinClamp(dx+rng.RangeFloat(-r*0.055, r*0.055), -r*0.14, r*0.14)
				dz = mcinClamp(dz+rng.RangeFloat(-r*0.055, r*0.055), -r*0.14, r*0.14)
			}
			cy := halfThick + float64(i)*coinH
			yaw := rng.RangeFloat(0, 2*math.Pi)
			xform := mcinMakeXform([3]float64{st.cx + dx, cy, st.cz + dz}, 0, yaw, 0)
			mcinAddBeveledCoin(metalBuf, r, halfThick, 20, xform)
			// Top coin always gets a crisp visible crest; lower coins get subtle recessed crest.
			if i == st.n-1 || i%3 == 0 {
				mcinAddStarCrest(accentBuf, r*0.48, halfThick*0.62, halfThick*0.98, 4, false, xform)
			}
		}
	}
}

// mcinBuildPile builds a low golden hoard mound covered with overlapping tilted coins
// and scattered loose coins around its perimeter.
func mcinBuildPile(cfg mcinNormalizedOpts, metalBuf, accentBuf *mcinMeshBuf) {
	r := cfg.radius
	halfThick := r * 0.11
	rng := mcinNewRNG(cfg.seed)

	// Low organic golden treasure heap base.
	moundR := r * (2.1 + 0.32*math.Sqrt(float64(cfg.count)))
	moundH := r * (0.95 + 0.22*math.Sqrt(float64(cfg.count)))
	mcinAddTreasureMound(metalBuf, moundR, moundH, 20, 6, cfg.seed)

	// Distribute overlapping tilted coins over the mound plus loose perimeter coins.
	goldenAngle := math.Pi * (3.0 - math.Sqrt(5.0))
	looseCount := cfg.count / 4
	if cfg.count >= 4 && looseCount < 2 {
		looseCount = 2
	}
	moundCoins := cfg.count - looseCount

	for i := 0; i < moundCoins; i++ {
		t := (float64(i) + 0.35) / float64(max(1, moundCoins))
		radFrac := math.Sqrt(t) * 0.88
		ang := float64(i)*goldenAngle + rng.RangeFloat(-0.22, 0.22)
		dist := radFrac * moundR
		cx := dist * math.Cos(ang)
		cz := dist * math.Sin(ang)

		// Match local mound height and slope so coins hug the heap naturally.
		surfY, slope := mcinMoundSurface(radFrac, ang, moundR, moundH, cfg.seed)
		cy := surfY + halfThick*0.85

		// Tilt along radial outward direction plus subtle random wobble.
		tilt := slope + rng.RangeFloat(-0.18, 0.18)
		tilt = mcinClamp(tilt, -0.68, 0.68)
		roll := rng.RangeFloat(-0.15, 0.15)
		yaw := ang + rng.RangeFloat(-0.35, 0.35)

		// Apply pitch around local Z/X aligned with radial angle via Y-X-Z Euler.
		xform := mcinMakeXform([3]float64{cx, cy, cz}, tilt, yaw, roll)
		mcinAddBeveledCoin(metalBuf, r, halfThick, 18, xform)
		mcinAddStarCrest(accentBuf, r*0.46, halfThick*0.62, halfThick*0.96, 4, false, xform)
	}

	// Scattered loose coins around the perimeter resting on the ground.
	for i := 0; i < looseCount; i++ {
		ang := float64(i)*goldenAngle*1.7 + rng.RangeFloat(0, 2*math.Pi/float64(max(1, looseCount)))
		dist := moundR*rng.RangeFloat(0.96, 1.38) + r*0.35
		cx := dist * math.Cos(ang)
		cz := dist * math.Sin(ang)
		pitch := rng.RangeFloat(-0.04, 0.04)
		roll := rng.RangeFloat(-0.04, 0.04)
		yaw := rng.RangeFloat(0, 2*math.Pi)
		cy := halfThick + r*math.Max(math.Abs(math.Sin(pitch)), math.Abs(math.Sin(roll)))
		xform := mcinMakeXform([3]float64{cx, cy, cz}, pitch, yaw, roll)
		mcinAddBeveledCoin(metalBuf, r, halfThick, 18, xform)
		mcinAddStarCrest(accentBuf, r*0.46, halfThick*0.62, halfThick*0.96, 4, false, xform)
	}
}

// mcinBuildAncient builds a standing traditional East-Asian / fantasy bronze coin
// with a clean square central through-hole, raised inner and outer rims, and 4 cardinal seal bosses.
func mcinBuildAncient(cfg mcinNormalizedOpts, metalBuf, accentBuf *mcinMeshBuf) {
	r := cfg.radius
	halfThick := r * 0.11
	faceThick := halfThick * 0.62
	holeHalf := r * 0.27
	innerRimHalf := r * 0.37
	outerRimInnerR := r * 0.80
	bevelR := r * 0.045

	xform := mcinMakeXform([3]float64{0, r, 0}, math.Pi*0.5, 0, 0)

	// 32 segments (8 per quadrant), starting at pi/4 so square corners align with vertices 0, 8, 16, 24.
	const segs = 32
	startAng := math.Pi * 0.25

	squareRadius := func(half, ang float64) float64 {
		c := math.Abs(math.Cos(ang))
		s := math.Abs(math.Sin(ang))
		m := math.Max(c, s)
		if m < 1e-9 {
			return half
		}
		return half / m
	}

	// Cross-section ring loop around the coin from inner hole -> top -> outer edge -> bottom -> back to hole.
	type ringPt struct {
		rFn func(ang float64) float64
		y   float64
		v   float64
	}
	constR := func(val float64) func(float64) float64 {
		return func(float64) float64 { return val }
	}
	sqR := func(half float64) func(float64) float64 {
		return func(ang float64) float64 { return squareRadius(half, ang) }
	}

	rings := []ringPt{
		// Inner hole wall bottom -> top (normals point inward toward center)
		{sqR(holeHalf), -halfThick, 0.00},
		{sqR(holeHalf), halfThick, 0.08},
		// Top inner square rim
		{sqR(innerRimHalf), halfThick, 0.14},
		{sqR(innerRimHalf + bevelR*0.6), faceThick, 0.18},
		// Top recessed face
		{constR(outerRimInnerR - bevelR*0.5), faceThick, 0.36},
		{constR(outerRimInnerR), halfThick, 0.40},
		// Top outer circular rim + chamfer
		{constR(r - bevelR), halfThick, 0.46},
		{constR(r), halfThick * 0.55, 0.50},
		// Outer cylindrical rim wall
		{constR(r), -halfThick * 0.55, 0.56},
		{constR(r - bevelR), -halfThick, 0.60},
		// Bottom outer rim
		{constR(outerRimInnerR), -halfThick, 0.66},
		{constR(outerRimInnerR - bevelR*0.5), -faceThick, 0.70},
		// Bottom recessed face
		{sqR(innerRimHalf + bevelR*0.6), -faceThick, 0.88},
		{sqR(innerRimHalf), -halfThick, 0.92},
		{sqR(holeHalf), -halfThick, 1.00},
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		rA := rings[ri]
		rB := rings[ri+1]
		for si := 0; si < segs; si++ {
			u0 := float64(si) / float64(segs)
			u1 := float64(si+1) / float64(segs)
			a0 := startAng + u0*2*math.Pi
			a1 := startAng + u1*2*math.Pi

			ra0, ra1 := rA.rFn(a0), rA.rFn(a1)
			rb0, rb1 := rB.rFn(a0), rB.rFn(a1)

			p00 := xform.Point([3]float64{ra0 * math.Cos(a0), rA.y, ra0 * math.Sin(a0)})
			p10 := xform.Point([3]float64{rb0 * math.Cos(a0), rB.y, rb0 * math.Sin(a0)})
			p11 := xform.Point([3]float64{rb1 * math.Cos(a1), rB.y, rb1 * math.Sin(a1)})
			p01 := xform.Point([3]float64{ra1 * math.Cos(a1), rA.y, ra1 * math.Sin(a1)})

			// Note: ring loop runs bottom-hole -> top-hole -> top-outer -> bottom-outer -> bottom-hole,
			// which is reverse of bottom-center -> outer -> top-center; flip quad winding for outward normals.
			metalBuf.AddQuad(p00, p01, p11, p10,
				[2]float64{u0, rA.v}, [2]float64{u1, rA.v}, [2]float64{u1, rB.v}, [2]float64{u0, rB.v})
		}
	}

	// Four cardinal embossed seal tablets around the square hole on both faces.
	tabletDist := r * 0.59
	tabletW := r * 0.16
	tabletH := r * 0.12
	bossTop := halfThick * 0.98
	bossBase := faceThick * 0.95
	for _, side := range []float64{1, -1} {
		y0 := side * bossBase
		y1 := side * bossTop
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		for k := 0; k < 4; k++ {
			ang := float64(k) * math.Pi * 0.5
			cx := tabletDist * math.Cos(ang)
			cz := tabletDist * math.Sin(ang)
			hw, hd := tabletW*0.5, tabletH*0.5
			if k%2 == 0 {
				hw, hd = tabletH*0.5, tabletW*0.5
			}
			mcinAddBoxXform(accentBuf, cx-hw, y0, cz-hd, cx+hw, y1, cz+hd, xform)
		}
	}
}

// mcinBuildCredChip builds a standing octagonal beveled sci-fi metallic credit chip
// with recessed gold contact pads and glowing emissive denomination strips.
func mcinBuildCredChip(cfg mcinNormalizedOpts, metalBuf, accentBuf, contactBuf *mcinMeshBuf) {
	r := cfg.radius
	halfThick := r * 0.14
	faceThick := halfThick * 0.68
	bevel := r * 0.06
	innerR := r * 0.80

	// Octagon rotated by pi/8 so bottom and top edges are horizontal; standing vertically in XY.
	const sides = 8
	startAng := math.Pi / 8.0
	flatHalfH := r * math.Cos(startAng)
	xform := mcinMakeXform([3]float64{0, flatHalfH, 0}, math.Pi*0.5, 0, 0)

	// Main beveled octagonal body.
	profile := []mcinLathePt{
		{0, -faceThick},
		{innerR - bevel*0.5, -faceThick},
		{innerR, -halfThick},
		{r - bevel, -halfThick},
		{r, -halfThick * 0.48},
		{r, halfThick * 0.48},
		{r - bevel, halfThick},
		{innerR, halfThick},
		{innerR - bevel*0.5, faceThick},
		{0, faceThick},
	}
	mcinAddLathe(metalBuf, profile, sides, startAng, xform)

	// Recessed metallic contact pads (2x3 array on lower-left face) and emissive denomination strips on both faces.
	for _, side := range []float64{1, -1} {
		// Glowing primary denomination strip across upper face.
		stripY0 := side * (faceThick * 0.96)
		stripY1 := side * (halfThick * 0.94)
		if stripY0 > stripY1 {
			stripY0, stripY1 = stripY1, stripY0
		}
		mcinAddBoxXform(accentBuf, -r*0.52, stripY0, -r*0.36, r*0.52, stripY1, -r*0.20, xform)

		// Two small glowing denomination pip bars on right side.
		mcinAddBoxXform(accentBuf, r*0.22, stripY0, r*0.02, r*0.52, stripY1, r*0.12, xform)
		mcinAddBoxXform(accentBuf, r*0.22, stripY0, r*0.20, r*0.42, stripY1, r*0.30, xform)

		// Gold contact pad array (3 columns x 2 rows) on lower-left quadrant.
		padY0 := side * (faceThick * 0.95)
		padY1 := side * (faceThick + (halfThick-faceThick)*0.55)
		if padY0 > padY1 {
			padY0, padY1 = padY1, padY0
		}
		padW := r * 0.13
		padH := r * 0.10
		gapX := r * 0.04
		gapZ := r * 0.05
		baseX := -r * 0.50
		baseZ := r * 0.02
		for row := 0; row < 2; row++ {
			for col := 0; col < 3; col++ {
				x0 := baseX + float64(col)*(padW+gapX)
				z0 := baseZ + float64(row)*(padH+gapZ)
				mcinAddBoxXform(contactBuf, x0, padY0, z0, x0+padW, padY1, z0+padH, xform)
			}
		}
	}
}

// mcinAddBeveledCoin adds a single beveled circular coin with raised outer rim and recessed faces.
func mcinAddBeveledCoin(buf *mcinMeshBuf, r, halfThick float64, segs int, xform mcinXform) {
	faceThick := halfThick * 0.62
	rimInner := r * 0.80
	bevel := r * 0.05

	profile := []mcinLathePt{
		{0, -faceThick},
		{rimInner - bevel*0.5, -faceThick},
		{rimInner, -halfThick},
		{r - bevel, -halfThick},
		{r, -halfThick * 0.55},
		{r, halfThick * 0.55},
		{r - bevel, halfThick},
		{rimInner, halfThick},
		{rimInner - bevel*0.5, faceThick},
		{0, faceThick},
	}
	mcinAddLathe(buf, profile, segs, 0, xform)
}

// mcinAddStarCrest adds an embossed faceted N-point star/diamond crest on the +Y face
// (and optionally the -Y face when doubleSided is true).
func mcinAddStarCrest(buf *mcinMeshBuf, outerR, baseY, peakY float64, points int, doubleSided bool, xform mcinXform) {
	innerR := outerR * 0.42
	n := points * 2

	addSide := func(sign float64) {
		apex := xform.Point([3]float64{0, sign * peakY, 0})
		yBase := sign * baseY
		for i := 0; i < n; i++ {
			a0 := float64(i) * (2 * math.Pi / float64(n))
			a1 := float64(i+1) * (2 * math.Pi / float64(n))
			r0 := outerR
			if i%2 == 1 {
				r0 = innerR
			}
			r1 := outerR
			if (i+1)%2 == 1 {
				r1 = innerR
			}
			p0 := xform.Point([3]float64{r0 * math.Cos(a0), yBase, r0 * math.Sin(a0)})
			p1 := xform.Point([3]float64{r1 * math.Cos(a1), yBase, r1 * math.Sin(a1)})

			uvApex := [2]float64{0.5, 0.5}
			uv0 := [2]float64{0.5 + 0.5*(r0/outerR)*math.Cos(a0), 0.5 + 0.5*(r0/outerR)*math.Sin(a0)}
			uv1 := [2]float64{0.5 + 0.5*(r1/outerR)*math.Cos(a1), 0.5 + 0.5*(r1/outerR)*math.Sin(a1)}

			if sign > 0 {
				// +Y outward: apex -> p1 -> p0 is CCW when viewed from +Y.
				buf.AddTri(apex, p1, p0, uvApex, uv1, uv0)
			} else {
				// -Y outward: apex -> p0 -> p1 is CCW when viewed from -Y.
				buf.AddTri(apex, p0, p1, uvApex, uv0, uv1)
			}
		}
	}

	addSide(1)
	if doubleSided {
		addSide(-1)
	}
}

// mcinMoundSurface evaluates the height and radial slope angle of the treasure heap at (radFrac, ang).
func mcinMoundSurface(radFrac, ang, moundR, moundH float64, seed int64) (y, slope float64) {
	t := mcinClamp(radFrac, 0, 1)
	// Smooth cosine dome with subtle deterministic undulation.
	phase1 := float64(seed%97) * 0.13
	phase2 := float64((seed/97)%89) * 0.17
	ripple := 1.0 + 0.07*math.Sin(3*ang+phase1)*t*(1-t) + 0.05*math.Cos(5*ang+phase2)*t*(1-t)
	dome := 0.5 * (1.0 + math.Cos(math.Pi*t))
	y = moundH * dome * ripple
	// Derivative dy/dr = -(pi/2) * moundH * sin(pi*t) / moundR.
	dydr := -0.5 * math.Pi * moundH * math.Sin(math.Pi*t) / math.Max(1e-6, moundR)
	slope = math.Atan(-dydr)
	return y, slope
}

// mcinAddTreasureMound builds a closed low golden treasure heap grounded at Y=0.
func mcinAddTreasureMound(buf *mcinMeshBuf, moundR, moundH float64, radialSegs, rings int, seed int64) {
	if radialSegs < 8 {
		radialSegs = 8
	}
	if rings < 3 {
		rings = 3
	}

	// Build ring grid from apex (r=0) to outer rim (r=moundR).
	grid := make([][][3]float64, rings+1)
	for ri := 0; ri <= rings; ri++ {
		t := float64(ri) / float64(rings)
		grid[ri] = make([][3]float64, radialSegs)
		for si := 0; si < radialSegs; si++ {
			ang := float64(si) * (2 * math.Pi / float64(radialSegs))
			rad := t * moundR
			y, _ := mcinMoundSurface(t, ang, moundR, moundH, seed)
			if ri == rings {
				y = 0
			}
			grid[ri][si] = [3]float64{rad * math.Cos(ang), y, rad * math.Sin(ang)}
		}
	}

	// Top dome faces.
	for ri := 0; ri < rings; ri++ {
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)
		for si := 0; si < radialSegs; si++ {
			next := (si + 1) % radialSegs
			u0 := float64(si) / float64(radialSegs)
			u1 := float64(si+1) / float64(radialSegs)

			p00 := grid[ri][si]
			p10 := grid[ri+1][si]
			p11 := grid[ri+1][next]
			p01 := grid[ri][next]

			if ri == 0 {
				// Apex fan triangle: p00 -> p11 -> p10 is +Y outward.
				buf.AddTri(p00, p11, p10, [2]float64{0.5, 0.5}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else {
				// Quad: p00 -> p01 -> p11 -> p10 is +Y outward.
				buf.AddQuad(p00, p01, p11, p10,
					[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}

	// Flat bottom cap at Y=0 (normal -Y).
	center := [3]float64{0, 0, 0}
	for si := 0; si < radialSegs; si++ {
		next := (si + 1) % radialSegs
		p0 := grid[rings][si]
		p1 := grid[rings][next]
		a0 := float64(si) * (2 * math.Pi / float64(radialSegs))
		a1 := float64(next) * (2 * math.Pi / float64(radialSegs))
		// center -> p0 -> p1 has normal -Y.
		buf.AddTri(center, p0, p1,
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
	}
}

type mcinLathePt struct {
	r float64
	y float64
}

// mcinAddLathe revolves a profile (ordered bottom-center -> outer -> top-center) around +Y.
func mcinAddLathe(buf *mcinMeshBuf, profile []mcinLathePt, segs int, startAng float64, xform mcinXform) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	vCoords := make([]float64, len(profile))
	totalLen := 0.0
	for i := 1; i < len(profile); i++ {
		dr := profile[i].r - profile[i-1].r
		dy := profile[i].y - profile[i-1].y
		totalLen += math.Hypot(dr, dy)
		vCoords[i] = totalLen
	}
	if totalLen > 1e-12 {
		for i := range vCoords {
			vCoords[i] /= totalLen
		}
	}

	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i].r, profile[i].y
		r1, y1 := profile[i+1].r, profile[i+1].y
		v0, v1 := vCoords[i], vCoords[i+1]

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			a0 := startAng + u0*2*math.Pi
			a1 := startAng + u1*2*math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := xform.Point([3]float64{r0 * c0, y0, r0 * s0})
			p10 := xform.Point([3]float64{r1 * c0, y1, r1 * s0})
			p11 := xform.Point([3]float64{r1 * c1, y1, r1 * s1})
			p01 := xform.Point([3]float64{r0 * c1, y0, r0 * s1})

			if r0 <= 1e-9 && r1 > 1e-9 {
				buf.AddTri(p00, p10, p11, [2]float64{0.5, 0.5},
					[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0},
					[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
			} else if r1 <= 1e-9 && r0 > 1e-9 {
				buf.AddTri(p00, p10, p01,
					[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0},
					[2]float64{0.5, 0.5},
					[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
			} else if r0 > 1e-9 && r1 > 1e-9 {
				buf.AddQuad(p00, p10, p11, p01,
					[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}
}

func mcinAddBoxXform(buf *mcinMeshBuf, x0, y0, z0, x1, y1, z1 float64, xform mcinXform) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	pt := func(x, y, z float64) [3]float64 {
		return xform.Point([3]float64{x, y, z})
	}
	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +Z
	buf.AddQuad(pt(x0, y0, z1), pt(x1, y0, z1), pt(x1, y1, z1), pt(x0, y1, z1), uv00, uv10, uv11, uv01)
	// -Z
	buf.AddQuad(pt(x1, y0, z0), pt(x0, y0, z0), pt(x0, y1, z0), pt(x1, y1, z0), uv00, uv10, uv11, uv01)
	// +X
	buf.AddQuad(pt(x1, y0, z1), pt(x1, y0, z0), pt(x1, y1, z0), pt(x1, y1, z1), uv00, uv10, uv11, uv01)
	// -X
	buf.AddQuad(pt(x0, y0, z0), pt(x0, y0, z1), pt(x0, y1, z1), pt(x0, y1, z0), uv00, uv10, uv11, uv01)
	// +Y
	buf.AddQuad(pt(x0, y1, z1), pt(x1, y1, z1), pt(x1, y1, z0), pt(x0, y1, z0), uv00, uv10, uv11, uv01)
	// -Y
	buf.AddQuad(pt(x0, y0, z0), pt(x1, y0, z0), pt(x1, y0, z1), pt(x0, y0, z1), uv00, uv10, uv11, uv01)
}

func mcinGroundBuffers(bufs ...*mcinMeshBuf) {
	minY := math.Inf(1)
	for _, b := range bufs {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || minY == 0 {
		return
	}
	shift := float32(minY)
	for _, b := range bufs {
		for i := range b.positions {
			b.positions[i].Y -= shift
		}
	}
}

type mcinXform struct {
	t [3]float64
	m [3][3]float64
}

// mcinMakeXform builds a rigid transform R_y(yaw) * R_x(pitch) * R_z(roll) + translation.
func mcinMakeXform(t [3]float64, pitch, yaw, roll float64) mcinXform {
	cx, sx := math.Cos(pitch), math.Sin(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cz, sz := math.Cos(roll), math.Sin(roll)

	// R = Ry * Rx * Rz
	m := [3][3]float64{
		{cy*cz + sy*sx*sz, -cy*sz + sy*sx*cz, sy * cx},
		{cx * sz, cx * cz, -sx},
		{-sy*cz + cy*sx*sz, sy*sz + cy*sx*cz, cy * cx},
	}
	return mcinXform{t: t, m: m}
}

func (xf mcinXform) Point(p [3]float64) [3]float64 {
	return [3]float64{
		xf.m[0][0]*p[0] + xf.m[0][1]*p[1] + xf.m[0][2]*p[2] + xf.t[0],
		xf.m[1][0]*p[0] + xf.m[1][1]*p[1] + xf.m[1][2]*p[2] + xf.t[1],
		xf.m[2][0]*p[0] + xf.m[2][1]*p[1] + xf.m[2][2]*p[2] + xf.t[2],
	}
}

type mcinMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mcinMeshBuf) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	c := mcinCross3(e1, e2)
	if math.Sqrt(c[0]*c[0]+c[1]*c[1]+c[2]*c[2]) <= 1e-12 {
		return
	}
	n := mcinNorm3(c)
	base := uint32(len(b.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	b.normals = append(b.normals, nv, nv, nv)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mcinMeshBuf) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, uv0, uv2, uv3)
}

type mcinRNG struct {
	state uint64
}

func mcinNewRNG(seed int64) *mcinRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mcinRNG{state: s}
}

func (r *mcinRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcinRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcinRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mcinCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcinNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mcinClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcinComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mcinCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return v
}

func mcinCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcinCleanZero(v[0]), mcinCleanZero(v[1]), mcinCleanZero(v[2])}
}

func mcinIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcinParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcinSRGBToLinear(float64(r) / 255.0),
		mcinSRGBToLinear(float64(g) / 255.0),
		mcinSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcinSRGBToLinear(c float64) float64 {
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

func mcinWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcoin-*.tmp")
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
