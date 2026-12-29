package authormeshweld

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
	mwwlDefaultStyle   = "overshot"
	mwwlDefaultRadius  = 1.8
	mwwlDefaultWidth   = 0.7
	mwwlDefaultBuckets = 16
	mwwlDefaultAngle   = 0.0

	mwwlMinRadius  = 0.4
	mwwlMaxRadius  = 8.0
	mwwlMinWidth   = 0.15
	mwwlMaxWidth   = 4.0
	mwwlMinBuckets = 8
	mwwlMaxBuckets = 32
)

// MeshWaterwheelOptions configures BuildMeshWaterwheel and WriteMeshWaterwheelGLB
// for procedural medieval overshot mill wheels, undershot paddle wheels, bamboo
// noria irrigation wheels, steampunk iron turbine wheels, and paddleboat drums.
type MeshWaterwheelOptions struct {
	// Style selects the wheel archetype:
	// overshot, undershot, noria, steampunk, or paddleboat (default "overshot").
	Style string
	// Radius is the outer wheel radius in meters (default 1.8, range [0.4, 8.0]).
	Radius float64
	// Width is the wheel face width along the Z axle in meters (default 0.7, range [0.15, 4.0]).
	Width float64
	// Buckets is the number of paddles, buckets, or bamboo scoop tubes around the rim (default 16, range [8, 32]).
	Buckets int
	// Angle is the wheel rotation angle in degrees around the Z axle (default 0).
	// Rotating the wheel while keeping the optional stand and flume fixed allows baking rotation frames.
	Angle float64
	// Stand adds a grounded timber or cast-iron A-frame axle support stand.
	// When false, the wheel axle is centered at (0, 0, 0).
	// When true, the stand base rests on Y = 0 and the axle is elevated above ground.
	Stand bool
	// Flume adds an overhead wooden/iron water flume chute and glossy flowing water stream feeding the wheel.
	Flume bool
	// WoodColor overrides the timber/bamboo base color in #RRGGBB hex (empty uses style default).
	WoodColor string
	// MetalColor overrides the forged/cast-iron base color in #RRGGBB hex (empty uses style default).
	MetalColor string
}

// DefaultMeshWaterwheelOptions returns the default options for BuildMeshWaterwheel and WriteMeshWaterwheelGLB.
func DefaultMeshWaterwheelOptions() MeshWaterwheelOptions {
	return MeshWaterwheelOptions{
		Style:   mwwlDefaultStyle,
		Radius:  mwwlDefaultRadius,
		Width:   mwwlDefaultWidth,
		Buckets: mwwlDefaultBuckets,
		Angle:   mwwlDefaultAngle,
		Stand:   false,
		Flume:   false,
	}
}

// MeshWaterwheelReport summarizes a BuildMeshWaterwheel or WriteMeshWaterwheelGLB run.
type MeshWaterwheelReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Width     float64    `json:"width"`
	Buckets   int        `json:"buckets"`
	Angle     float64    `json:"angle"`
	Stand     bool       `json:"stand"`
	Flume     bool       `json:"flume"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwwlNormalizedOpts struct {
	style      string
	radius     float64
	width      float64
	buckets    int
	angle      float64
	angleRad   float64
	stand      bool
	flume      bool
	woodColor  [3]float64
	metalColor [3]float64
}

func mwwlStyleDefaultColors(style string) (woodHex, metalHex string) {
	switch style {
	case "undershot":
		return "#6e4f32", "#363a40"
	case "noria":
		return "#8a7c45", "#4a4238"
	case "steampunk":
		return "#3f352e", "#454b52"
	case "paddleboat":
		return "#7a462b", "#34383d"
	default: // overshot
		return "#5e4028", "#3a3d42"
	}
}

func mwwlNormalizeOptions(opts MeshWaterwheelOptions) (mwwlNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwwlDefaultStyle
	}
	switch style {
	case "overshot", "undershot", "noria", "steampunk", "paddleboat":
	default:
		return mwwlNormalizedOpts{}, fmt.Errorf("gen mesh waterwheel: style must be overshot, undershot, noria, steampunk, or paddleboat, got %q", opts.Style)
	}

	if !mwwlIsFinite(opts.Radius) || opts.Radius < mwwlMinRadius || opts.Radius > mwwlMaxRadius {
		return mwwlNormalizedOpts{}, fmt.Errorf("gen mesh waterwheel: radius must be finite and in [%v, %v], got %v", mwwlMinRadius, mwwlMaxRadius, opts.Radius)
	}
	if !mwwlIsFinite(opts.Width) || opts.Width < mwwlMinWidth || opts.Width > mwwlMaxWidth {
		return mwwlNormalizedOpts{}, fmt.Errorf("gen mesh waterwheel: width must be finite and in [%v, %v], got %v", mwwlMinWidth, mwwlMaxWidth, opts.Width)
	}
	if opts.Buckets < mwwlMinBuckets || opts.Buckets > mwwlMaxBuckets {
		return mwwlNormalizedOpts{}, fmt.Errorf("gen mesh waterwheel: buckets must be in [%d, %d], got %d", mwwlMinBuckets, mwwlMaxBuckets, opts.Buckets)
	}
	if !mwwlIsFinite(opts.Angle) {
		return mwwlNormalizedOpts{}, fmt.Errorf("gen mesh waterwheel: angle must be finite, got %v", opts.Angle)
	}

	defWood, defMetal := mwwlStyleDefaultColors(style)
	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = defWood
	}
	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = defMetal
	}

	woodCol, err := mwwlParseHexRGBLinear(woodHex)
	if err != nil {
		return mwwlNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}
	metalCol, err := mwwlParseHexRGBLinear(metalHex)
	if err != nil {
		return mwwlNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	return mwwlNormalizedOpts{
		style:      style,
		radius:     opts.Radius,
		width:      opts.Width,
		buckets:    opts.Buckets,
		angle:      opts.Angle,
		angleRad:   opts.Angle * math.Pi / 180.0,
		stand:      opts.Stand,
		flume:      opts.Flume,
		woodColor:  woodCol,
		metalColor: metalCol,
	}, nil
}

// BuildMeshWaterwheel procedurally constructs a multi-material kinetic mill waterwheel
// prop as a scenemodel.Built.
func BuildMeshWaterwheel(opts MeshWaterwheelOptions) (*scenemodel.Built, MeshWaterwheelReport, error) {
	cfg, err := mwwlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWaterwheelReport{}, err
	}

	b := mwwlNewBuilder(cfg)

	// Build rotating wheel assembly centered at axle (0, 0, 0) with axle along Z.
	switch cfg.style {
	case "overshot":
		mwwlBuildOvershot(b, cfg)
	case "undershot":
		mwwlBuildUndershot(b, cfg)
	case "noria":
		mwwlBuildNoria(b, cfg)
	case "steampunk":
		mwwlBuildSteampunk(b, cfg)
	case "paddleboat":
		mwwlBuildPaddleboat(b, cfg)
	}

	// Determine axle elevation: centered at Y = 0 when stand is disabled,
	// or elevated above ground so the A-frame support stand rests cleanly on Y = 0.
	axleY := 0.0
	if cfg.stand {
		axleY = cfg.radius * 1.15
	}

	// Rotate the wheel around the Z axle and elevate to axleY.
	b.transformAllZ(cfg.angleRad, axleY)

	// Build stationary support stand and/or overhead water flume chute.
	if cfg.stand {
		mwwlBuildStand(b, cfg, axleY)
	}
	if cfg.flume {
		mwwlBuildFlume(b, cfg, axleY)
	}

	return b.Finalize(cfg)
}

// WriteMeshWaterwheelGLB generates a procedural waterwheel prop and writes it atomically to outPath.
func WriteMeshWaterwheelGLB(outPath string, opts MeshWaterwheelOptions) (MeshWaterwheelReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWaterwheelReport{}, errors.New("gen mesh waterwheel: output path is required")
	}

	built, rep, err := BuildMeshWaterwheel(opts)
	if err != nil {
		return MeshWaterwheelReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWaterwheelReport{}, fmt.Errorf("gen mesh waterwheel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWaterwheelReport{}, fmt.Errorf("gen mesh waterwheel: mkdir: %w", err)
	}
	if err := mwwlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWaterwheelReport{}, fmt.Errorf("gen mesh waterwheel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mwwlMatSlot int

const (
	mwwlMatWood mwwlMatSlot = iota
	mwwlMatWoodDark
	mwwlMatMetal
	mwwlMatBronze
	mwwlMatRope
	mwwlMatWater
	mwwlMatCount
)

type mwwlBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwwlBuilder struct {
	buckets [mwwlMatCount]*mwwlBucket
}

func mwwlNewBuilder(cfg mwwlNormalizedOpts) *mwwlBuilder {
	darkWood := [3]float64{
		cfg.woodColor[0] * 0.68,
		cfg.woodColor[1] * 0.68,
		cfg.woodColor[2] * 0.68,
	}
	bronzeCol := [3]float64{
		mwwlSRGBToLinear(0.69),
		mwwlSRGBToLinear(0.49),
		mwwlSRGBToLinear(0.26),
	}
	ropeCol := [3]float64{
		mwwlSRGBToLinear(0.72),
		mwwlSRGBToLinear(0.61),
		mwwlSRGBToLinear(0.42),
	}
	waterCol := [3]float64{
		mwwlSRGBToLinear(0.17),
		mwwlSRGBToLinear(0.48),
		mwwlSRGBToLinear(0.58),
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32) *mwwlBucket {
		return &mwwlBucket{
			name: name,
			material: scenemodel.Material{
				Name: name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
			},
		}
	}

	b := &mwwlBuilder{}
	b.buckets[mwwlMatWood] = makeBucket("waterwheel_wood", cfg.woodColor, 0.72, 0.0)
	b.buckets[mwwlMatWoodDark] = makeBucket("waterwheel_wood_dark", darkWood, 0.64, 0.0)
	b.buckets[mwwlMatMetal] = makeBucket("waterwheel_metal", cfg.metalColor, 0.42, 0.85)
	b.buckets[mwwlMatBronze] = makeBucket("waterwheel_bronze", bronzeCol, 0.32, 0.88)
	b.buckets[mwwlMatRope] = makeBucket("waterwheel_rope", ropeCol, 0.90, 0.0)
	b.buckets[mwwlMatWater] = makeBucket("waterwheel_water", waterCol, 0.08, 0.05)
	return b
}

// transformAllZ rotates all currently accumulated vertices and normals around the Z axis
// by angleRad and shifts Y by translateY.
func (b *mwwlBuilder) transformAllZ(angleRad, translateY float64) {
	if angleRad == 0 && translateY == 0 {
		return
	}
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	for _, bk := range b.buckets {
		for i := range bk.positions {
			px := float64(bk.positions[i].X)
			py := float64(bk.positions[i].Y)
			rx := px*c - py*s
			ry := px*s + py*c + translateY
			bk.positions[i].X = float32(rx)
			bk.positions[i].Y = float32(ry)

			nx := float64(bk.normals[i].X)
			ny := float64(bk.normals[i].Y)
			bk.normals[i].X = float32(nx*c - ny*s)
			bk.normals[i].Y = float32(nx*s + ny*c)
		}
	}
}

func (b *mwwlBuilder) Finalize(cfg mwwlNormalizedOpts) (*scenemodel.Built, MeshWaterwheelReport, error) {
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
		return nil, MeshWaterwheelReport{}, errors.New("gen mesh waterwheel: generated empty geometry")
	}

	// Ground to Y = 0 when stand is enabled; otherwise keep axle centered at (0, 0, 0).
	if cfg.stand && math.Abs(minY) > 1e-9 {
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
	node := scene3d.NewNode("waterwheel")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWaterwheelReport{}, fmt.Errorf("gen mesh waterwheel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"waterwheel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "waterwheel",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshWaterwheelReport{
		Style:     cfg.style,
		Radius:    cfg.radius,
		Width:     cfg.width,
		Buckets:   cfg.buckets,
		Angle:     cfg.angle,
		Stand:     cfg.stand,
		Flume:     cfg.flume,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mwwlCleanVec3(bMin),
		BoundsMax: mwwlCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Overshot (Medieval wooden gristmill wheel with angled box buckets)
// ---------------------------------------------------------------------------

func mwwlBuildOvershot(b *mwwlBuilder, cfg mwwlNormalizedOpts) {
	r := cfg.radius
	w := cfg.width
	halfW := w * 0.5
	innerR := r * 0.72
	shroudT := math.Max(0.035, w*0.075)
	rimSegs := mwwlMaxInt(24, cfg.buckets*2)

	// Heavy central timber axle shaft extending beyond wheel faces.
	axleR := math.Max(0.08, r*0.095)
	axleHalfZ := halfW + math.Max(0.28, r*0.22)
	mwwlAddCylinderZ(b.buckets[mwwlMatWoodDark], -axleHalfZ, axleHalfZ, axleR, 12)

	// Forged iron end gudgeon pins and axle reinforcing collars.
	gudgeonLen := math.Max(0.10, r*0.07)
	for _, side := range []float64{-1, 1} {
		z0 := side * axleHalfZ
		z1 := side * (axleHalfZ + gudgeonLen)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		mwwlAddCylinderZ(b.buckets[mwwlMatMetal], z0, z1, axleR*0.48, 12)
		// Iron band near axle ends and hub flanks.
		bandZ := side * (axleHalfZ - 0.05)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], bandZ-0.025, bandZ+0.025, axleR*0.98, axleR*1.12, 16)
		hubZ := side * (halfW - shroudT*0.5)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], hubZ-shroudT*0.7, hubZ+shroudT*0.7, axleR*0.99, axleR*2.05, 16)
	}

	// Twin timber shroud rims (left and right faces) with forged iron outer bands.
	bandT := math.Max(0.014, r*0.011)
	for _, side := range []float64{-1, 1} {
		zInner := side * (halfW - shroudT)
		zOuter := side * halfW
		if zInner > zOuter {
			zInner, zOuter = zOuter, zInner
		}
		mwwlAddAnnularRingZ(b.buckets[mwwlMatWood], zInner, zOuter, innerR, r-bandT, rimSegs)
		// Forged iron outer rim band.
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], zInner-0.004, zOuter+0.004, r-bandT, r, rimSegs)
		// Forged iron inner shroud reinforcing band.
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], zInner-0.003, zOuter+0.003, innerR-bandT*0.7, innerR+bandT*0.3, rimSegs)
	}

	// Inner drum sole-board cylinder closing the bottom of the bucket trough.
	soleT := math.Max(0.022, r*0.016)
	mwwlAddAnnularRingZ(b.buckets[mwwlMatWoodDark], -halfW+shroudT*0.6, halfW-shroudT*0.6, innerR, innerR+soleT, rimSegs)

	// Radial timber spokes (8 arms on each side) + diagonal hub-to-rim cross braces.
	numSpokes := 8
	spokeW := math.Max(0.055, r*0.055)
	spokeZThick := math.Max(0.04, shroudT*0.95)
	spokeLen := innerR - axleR*0.8 + (r-innerR)*0.35
	spokeMidR := axleR*0.8 + spokeLen*0.5
	for _, side := range []float64{-1, 1} {
		spokeZ := side * (halfW - shroudT*0.55)
		for i := 0; i < numSpokes; i++ {
			ang := 2 * math.Pi * float64(i) / float64(numSpokes)
			cx := math.Cos(ang) * spokeMidR
			cy := math.Sin(ang) * spokeMidR
			mwwlAddBox(b.buckets[mwwlMatWood], cx, cy, spokeZ, spokeLen, spokeW, spokeZThick, 0, 0, ang)

			// Forged iron bolt head where spoke meets shroud rim.
			boltR := innerR + (r-innerR)*0.22
			bx := math.Cos(ang) * boltR
			by := math.Sin(ang) * boltR
			mwwlAddBox(b.buckets[mwwlMatMetal], bx, by, side*(halfW+0.012), spokeW*0.55, spokeW*0.55, 0.024, 0, 0, ang)
		}
	}

	// Angled water-catching box buckets around the perimeter (elbow profile: riser + angled outer lip).
	bucketSpanZ := w - shroudT*1.8
	if bucketSpanZ < 0.05 {
		bucketSpanZ = w * 0.6
	}
	plankT := math.Max(0.022, r*0.015)
	bucketDepth := (r - bandT) - (innerR + soleT)
	riserLen := bucketDepth * 0.48
	lipLen := bucketDepth * 0.72
	for i := 0; i < cfg.buckets; i++ {
		ang := 2 * math.Pi * float64(i) / float64(cfg.buckets)
		c, s := math.Cos(ang), math.Sin(ang)

		// Inner radial riser plank.
		r0 := innerR + soleT + riserLen*0.5
		mwwlAddBox(b.buckets[mwwlMatWoodDark], c*r0, s*r0, 0, riserLen, plankT, bucketSpanZ, 0, 0, ang)

		// Angled outer lip plank tilted forward by +32 degrees so water pools as it descends.
		elbowR := innerR + soleT + riserLen*0.92
		lipAng := ang + 0.56
		lx := c*elbowR + math.Cos(lipAng)*(lipLen*0.46)
		ly := s*elbowR + math.Sin(lipAng)*(lipLen*0.46)
		mwwlAddBox(b.buckets[mwwlMatWood], lx, ly, 0, lipLen, plankT, bucketSpanZ, 0, 0, lipAng)
	}
	// Perimeter iron tie bolts connecting left & right shrouds.
	boltRingR := innerR + bucketDepth*0.82
	boltRad := math.Max(0.01, r*0.007)
	for i := 0; i < cfg.buckets; i++ {
		ang := 2 * math.Pi * (float64(i) + 0.5) / float64(cfg.buckets)
		bx := math.Cos(ang) * boltRingR
		by := math.Sin(ang) * boltRingR
		mwwlAddStrut(b.buckets[mwwlMatMetal], [3]float64{bx, by, -halfW - 0.015}, [3]float64{bx, by, halfW + 0.015}, boltRad, 6)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Undershot (River-stream flat radial plank paddle wheel)
// ---------------------------------------------------------------------------

func mwwlBuildUndershot(b *mwwlBuilder, cfg mwwlNormalizedOpts) {
	r := cfg.radius
	w := cfg.width
	halfW := w * 0.5
	rimOuterR := r * 0.76
	rimInnerR := r * 0.64
	ringT := math.Max(0.04, w*0.085)
	rimSegs := mwwlMaxInt(24, cfg.buckets*2)

	// Heavy central timber axle shaft with iron gudgeon pins & hub bands.
	axleR := math.Max(0.08, r*0.09)
	axleHalfZ := halfW + math.Max(0.28, r*0.22)
	mwwlAddCylinderZ(b.buckets[mwwlMatWoodDark], -axleHalfZ, axleHalfZ, axleR, 12)

	gudgeonLen := math.Max(0.10, r*0.07)
	for _, side := range []float64{-1, 1} {
		z0, z1 := side*axleHalfZ, side*(axleHalfZ+gudgeonLen)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		mwwlAddCylinderZ(b.buckets[mwwlMatMetal], z0, z1, axleR*0.48, 12)
		hubZ := side * (halfW * 0.72)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], hubZ-ringT*0.7, hubZ+ringT*0.7, axleR*0.99, axleR*1.95, 16)
	}

	// Twin narrow timber rim rings with iron outer hoops.
	ringZOff := halfW * 0.72
	hoopT := math.Max(0.012, r*0.01)
	for _, side := range []float64{-1, 1} {
		z0 := side*ringZOff - ringT*0.5
		z1 := side*ringZOff + ringT*0.5
		mwwlAddAnnularRingZ(b.buckets[mwwlMatWood], z0, z1, rimInnerR, rimOuterR, rimSegs)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], z0-0.004, z1+0.004, rimOuterR, rimOuterR+hoopT, rimSegs)
	}

	// Braced radial timber spokes (8 per side).
	numSpokes := 8
	spokeW := math.Max(0.055, r*0.052)
	spokeLen := rimOuterR - axleR*0.7
	spokeMidR := axleR*0.7 + spokeLen*0.5
	for _, side := range []float64{-1, 1} {
		sz := side * ringZOff
		for i := 0; i < numSpokes; i++ {
			ang := 2 * math.Pi * float64(i) / float64(numSpokes)
			mwwlAddBox(b.buckets[mwwlMatWood], math.Cos(ang)*spokeMidR, math.Sin(ang)*spokeMidR, sz,
				spokeLen, spokeW, ringT*0.9, 0, 0, ang)
		}
	}

	// Flat radial plank paddles projecting outward from rimInnerR to outer radius R.
	paddleStartR := rimInnerR * 0.96
	paddleLen := r - paddleStartR
	paddleMidR := paddleStartR + paddleLen*0.5
	paddleT := math.Max(0.026, r*0.018)
	clampLen := paddleLen * 0.36
	clampR := rimInnerR + clampLen*0.4
	for i := 0; i < cfg.buckets; i++ {
		ang := 2 * math.Pi * float64(i) / float64(cfg.buckets)
		c, s := math.Cos(ang), math.Sin(ang)

		// Main flat wooden paddle board spanning full wheel width.
		mwwlAddBox(b.buckets[mwwlMatWoodDark], c*paddleMidR, s*paddleMidR, 0, paddleLen, paddleT, w, 0, 0, ang)

		// Twin iron clamping brackets straddling each paddle where it crosses the rim rings.
		for _, side := range []float64{-1, 1} {
			mwwlAddBox(b.buckets[mwwlMatMetal], c*clampR, s*clampR, side*ringZOff,
				clampLen, paddleT*1.9, ringT*1.25, 0, 0, ang)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Noria (Tall slender bamboo-and-rope irrigation lifting wheel)
// ---------------------------------------------------------------------------

func mwwlBuildNoria(b *mwwlBuilder, cfg mwwlNormalizedOpts) {
	r := cfg.radius
	w := cfg.width
	halfW := w * 0.5
	rimSegs := mwwlMaxInt(24, cfg.buckets*2)

	// Slender timber axle with iron pins & rope-lashed central hub drum.
	axleR := math.Max(0.055, r*0.06)
	axleHalfZ := halfW + math.Max(0.24, r*0.20)
	mwwlAddCylinderZ(b.buckets[mwwlMatWoodDark], -axleHalfZ, axleHalfZ, axleR, 12)
	for _, side := range []float64{-1, 1} {
		z0, z1 := side*axleHalfZ, side*(axleHalfZ+0.09)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		mwwlAddCylinderZ(b.buckets[mwwlMatMetal], z0, z1, axleR*0.45, 10)
	}
	// Rope-lashed hub collar.
	mwwlAddAnnularRingZ(b.buckets[mwwlMatRope], -halfW*0.55, halfW*0.55, axleR*0.99, axleR*1.45, 16)

	// Twin slender circular bamboo rim hoops (outer rim & mid bracing ring).
	hoopR := math.Max(0.022, r*0.017)
	outerRimR := r * 0.93
	midRimR := r * 0.58
	rimZOff := halfW * 0.42
	for _, side := range []float64{-1, 1} {
		z0, z1 := side*rimZOff-hoopR, side*rimZOff+hoopR
		mwwlAddAnnularRingZ(b.buckets[mwwlMatWood], z0, z1, outerRimR-hoopR*1.6, outerRimR, rimSegs)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatWood], z0, z1, midRimR-hoopR*1.3, midRimR, rimSegs)
	}

	// Crisscrossed tangential bamboo lattice spokes passing either side of the axle.
	poleR := math.Max(0.018, r*0.014)
	offsetR := axleR * 1.35
	numPairs := 6
	for i := 0; i < numPairs; i++ {
		ang := math.Pi * float64(i) / float64(numPairs)
		c, s := math.Cos(ang), math.Sin(ang)
		tx, ty := -s, c
		halfChord := math.Sqrt(math.Max(0.01, outerRimR*outerRimR-offsetR*offsetR))
		for _, side := range []float64{-1, 1} {
			sz := side * (rimZOff * 0.72)
			for _, offSign := range []float64{-1, 1} {
				ox := tx * offSign * offsetR
				oy := ty * offSign * offsetR
				p0 := [3]float64{ox - c*halfChord, oy - s*halfChord, sz}
				p1 := [3]float64{ox + c*halfChord, oy + s*halfChord, sz}
				mwwlAddStrut(b.buckets[mwwlMatWood], p0, p1, poleR, 8)
			}
		}
	}

	// Cross-rim bamboo spreader bars and angled bamboo water-scoop tubes tied with rope.
	tubeR := math.Max(0.032, math.Min(w*0.22, r*0.045))
	tubeLen := math.Max(0.24, r*0.24)
	vaneLen := r * 0.14
	vaneT := math.Max(0.012, r*0.008)
	for i := 0; i < cfg.buckets; i++ {
		ang := 2 * math.Pi * float64(i) / float64(cfg.buckets)
		c, s := math.Cos(ang), math.Sin(ang)

		// Transverse bamboo tie-bar linking the twin outer rims.
		mwwlAddStrut(b.buckets[mwwlMatWoodDark],
			[3]float64{c * outerRimR, s * outerRimR, -rimZOff - hoopR},
			[3]float64{c * outerRimR, s * outerRimR, rimZOff + hoopR},
			poleR*0.9, 8)

		// Thin river-current bamboo vane extending slightly past the outer rim.
		vaneR := outerRimR + vaneLen*0.35
		mwwlAddBox(b.buckets[mwwlMatWoodDark], c*vaneR, s*vaneR, 0, vaneLen, vaneT, w*0.88, 0, 0, ang)

		// Angled bamboo water-scoop tube tied obliquely along the outer rim face.
		// Tilted ~52 degrees from radial so it scoops at bottom and pours at top.
		tilt := ang + 0.92
		tc, ts := math.Cos(tilt), math.Sin(tilt)
		tubeCenterR := outerRimR - tubeR*0.6
		cx, cy := c*tubeCenterR, s*tubeCenterR
		tz := rimZOff + tubeR*1.15
		p0 := [3]float64{cx - tc*tubeLen*0.5, cy - ts*tubeLen*0.5, tz}
		p1 := [3]float64{cx + tc*tubeLen*0.5, cy + ts*tubeLen*0.5, tz}
		mwwlAddStrut(b.buckets[mwwlMatWood], p0, p1, tubeR, 10)

		// Rope lashing rings binding the bamboo scoop tube to the rim.
		for _, frac := range []float64{-0.25, 0.25} {
			lx := cx + tc*tubeLen*frac
			ly := cy + ts*tubeLen*frac
			l0 := [3]float64{lx - tc*0.018, ly - ts*0.018, tz}
			l1 := [3]float64{lx + tc*0.018, ly + ts*0.018, tz}
			mwwlAddStrut(b.buckets[mwwlMatRope], l0, l1, tubeR*1.18, 10)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 4: Steampunk (Riveted cast-iron turbine hydro-wheel with bronze gears)
// ---------------------------------------------------------------------------

func mwwlBuildSteampunk(b *mwwlBuilder, cfg mwwlNormalizedOpts) {
	r := cfg.radius
	w := cfg.width
	halfW := w * 0.5
	innerR := r * 0.68
	shroudT := math.Max(0.03, w*0.07)
	rimSegs := mwwlMaxInt(28, cfg.buckets*2)

	// Heavy machined cast-iron axle shaft.
	axleR := math.Max(0.085, r*0.095)
	axleHalfZ := halfW + math.Max(0.28, r*0.22)
	mwwlAddCylinderZ(b.buckets[mwwlMatMetal], -axleHalfZ, axleHalfZ, axleR, 16)

	// Twin bronze toothed hub spur gears flanking the wheel hub.
	gearR := math.Max(axleR*2.4, r*0.24)
	gearThick := math.Max(0.045, w*0.09)
	gearTeeth := 16
	toothLen := gearR * 0.16
	toothW := 2 * math.Pi * gearR / float64(gearTeeth) * 0.44
	for _, side := range []float64{-1, 1} {
		gz := side * (halfW + gearThick*0.55)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatBronze], gz-gearThick*0.5, gz+gearThick*0.5, axleR*0.95, gearR, 24)
		// Gear teeth around the bronze disc.
		for t := 0; t < gearTeeth; t++ {
			ang := 2 * math.Pi * float64(t) / float64(gearTeeth)
			tr := gearR + toothLen*0.45
			mwwlAddBox(b.buckets[mwwlMatBronze], math.Cos(ang)*tr, math.Sin(ang)*tr, gz,
				toothLen, toothW, gearThick*0.92, 0, 0, ang)
		}
		// Bronze end cap bearing journal.
		capZ0, capZ1 := side*axleHalfZ, side*(axleHalfZ+0.09)
		if capZ0 > capZ1 {
			capZ0, capZ1 = capZ1, capZ0
		}
		mwwlAddCylinderZ(b.buckets[mwwlMatBronze], capZ0, capZ1, axleR*0.62, 14)
	}

	// Twin flanged cast-iron shroud rims with raised outer/inner lip rings and rivets.
	lipT := shroudT * 1.5
	for _, side := range []float64{-1, 1} {
		z0 := side * (halfW - shroudT)
		z1 := side * halfW
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], z0, z1, innerR, r, rimSegs)
		// Raised outer flange bead.
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], side*(halfW-lipT*0.5)-lipT*0.5, side*(halfW-lipT*0.5)+lipT*0.5, r*0.96, r*1.01, rimSegs)
		// Raised bronze inner trim ring.
		mwwlAddAnnularRingZ(b.buckets[mwwlMatBronze], z0-0.008, z1+0.008, innerR-0.015, innerR+0.02, rimSegs)
	}

	// Inner cast-iron drum cylinder.
	mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], -halfW+shroudT*0.5, halfW-shroudT*0.5, innerR-0.018, innerR+0.012, rimSegs)

	// Bolted steel I-beam radial spokes (8 per side) with bronze rivets.
	numSpokes := 8
	spokeW := math.Max(0.055, r*0.05)
	spokeLen := innerR - axleR*0.85
	spokeMidR := axleR*0.85 + spokeLen*0.5
	for _, side := range []float64{-1, 1} {
		sz := side * (halfW - shroudT*0.5)
		for i := 0; i < numSpokes; i++ {
			ang := 2 * math.Pi * float64(i) / float64(numSpokes)
			c, s := math.Cos(ang), math.Sin(ang)
			// Web of the steel spoke.
			mwwlAddBox(b.buckets[mwwlMatMetal], c*spokeMidR, s*spokeMidR, sz, spokeLen, spokeW*0.55, shroudT*0.7, 0, 0, ang)
			// Outer reinforcing flange ribs along spoke edges.
			mwwlAddBox(b.buckets[mwwlMatMetal], c*spokeMidR, s*spokeMidR, sz, spokeLen*0.92, spokeW, shroudT*0.32, 0, 0, ang)
			// Rivet studs on the shroud face.
			rivetR := innerR + (r-innerR)*0.5
			mwwlAddBox(b.buckets[mwwlMatBronze], c*rivetR, s*rivetR, side*(halfW+0.014), 0.032, 0.032, 0.028, 0, 0, ang)
		}
	}

	// Curved cast-iron bucket troughs (3-segment curved blade profile) with bronze lip bars.
	bucketSpanZ := w - shroudT*1.8
	if bucketSpanZ < 0.05 {
		bucketSpanZ = w * 0.6
	}
	bladeT := math.Max(0.018, r*0.012)
	bucketDepth := r - innerR
	for i := 0; i < cfg.buckets; i++ {
		ang := 2 * math.Pi * float64(i) / float64(cfg.buckets)
		// 3 curved iron vane segments curving forward from innerR to r.
		segs := 3
		for sIdx := 0; sIdx < segs; sIdx++ {
			f0 := float64(sIdx) / float64(segs)
			f1 := float64(sIdx+1) / float64(segs)
			r0 := innerR + bucketDepth*f0
			r1 := innerR + bucketDepth*f1
			a0 := ang + 0.34*f0*f0
			a1 := ang + 0.34*f1*f1
			p0x, p0y := math.Cos(a0)*r0, math.Sin(a0)*r0
			p1x, p1y := math.Cos(a1)*r1, math.Sin(a1)*r1
			mx, my := 0.5*(p0x+p1x), 0.5*(p0y+p1y)
			segLen := math.Hypot(p1x-p0x, p1y-p0y) * 1.06
			segAng := math.Atan2(p1y-p0y, p1x-p0x)
			mwwlAddBox(b.buckets[mwwlMatMetal], mx, my, 0, segLen, bladeT, bucketSpanZ, 0, 0, segAng)
		}
		// Riveted bronze lip bar at outer bucket edge.
		lipAng := ang + 0.34
		lx, ly := math.Cos(lipAng)*(r-bladeT), math.Sin(lipAng)*(r-bladeT)
		mwwlAddStrut(b.buckets[mwwlMatBronze],
			[3]float64{lx, ly, -halfW - 0.012},
			[3]float64{lx, ly, halfW + 0.012},
			math.Max(0.012, r*0.009), 8)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Paddleboat (Wide stern-wheeler riverboat timber-and-iron drum)
// ---------------------------------------------------------------------------

func mwwlBuildPaddleboat(b *mwwlBuilder, cfg mwwlNormalizedOpts) {
	r := cfg.radius
	w := cfg.width
	halfW := w * 0.5
	rimSegs := mwwlMaxInt(24, cfg.buckets*2)

	// Heavy iron-bound central crank shaft.
	axleR := math.Max(0.075, r*0.085)
	axleHalfZ := halfW + math.Max(0.28, r*0.22)
	mwwlAddCylinderZ(b.buckets[mwwlMatMetal], -axleHalfZ, axleHalfZ, axleR, 14)

	// Twin cast-iron eccentric crank disks and protruding bronze crankpins on outer shaft ends.
	crankR := math.Max(axleR*2.2, r*0.22)
	crankThick := math.Max(0.045, r*0.03)
	for _, side := range []float64{-1, 1} {
		cz := side * (axleHalfZ - crankThick*0.5)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], cz-crankThick*0.5, cz+crankThick*0.5, 0.001, crankR, 18)
		// Offset crankpin protruding outward from the crank disk.
		pinX := crankR * 0.62
		pinZ0 := side * axleHalfZ
		pinZ1 := side * (axleHalfZ + math.Max(0.12, r*0.08))
		if pinZ0 > pinZ1 {
			pinZ0, pinZ1 = pinZ1, pinZ0
		}
		mwwlAddStrut(b.buckets[mwwlMatBronze], [3]float64{pinX, 0, pinZ0}, [3]float64{pinX, 0, pinZ1}, axleR*0.42, 10)
	}

	// Three parallel circular iron wheel spider rings (left, center, right along Z).
	spiderZs := []float64{-halfW * 0.82, 0, halfW * 0.82}
	ringOuterR := r * 0.80
	ringInnerR := r * 0.72
	ringT := math.Max(0.028, r*0.02)
	hubR := axleR * 1.95
	for _, sz := range spiderZs {
		// Iron hub flange.
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], sz-ringT, sz+ringT, axleR*0.95, hubR, 16)
		// Outer & mid iron spider rings.
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], sz-ringT*0.5, sz+ringT*0.5, ringInnerR, ringOuterR, rimSegs)
		mwwlAddAnnularRingZ(b.buckets[mwwlMatMetal], sz-ringT*0.4, sz+ringT*0.4, r*0.44, r*0.49, rimSegs)

		// Radial iron spokes connecting hub to outer plank floats.
		spokeW := math.Max(0.036, r*0.028)
		spokeLen := r*0.96 - axleR*0.85
		spokeMidR := axleR*0.85 + spokeLen*0.5
		for i := 0; i < cfg.buckets; i++ {
			ang := 2 * math.Pi * float64(i) / float64(cfg.buckets)
			mwwlAddBox(b.buckets[mwwlMatMetal], math.Cos(ang)*spokeMidR, math.Sin(ang)*spokeMidR, sz,
				spokeLen, spokeW, ringT*0.75, 0, 0, ang)
		}
	}

	// Wide horizontal timber plank floats bolted across the full drum width.
	floatH := math.Max(0.16, r*0.17)
	floatT := math.Max(0.028, r*0.018)
	floatR := r - floatH*0.45
	for i := 0; i < cfg.buckets; i++ {
		ang := 2 * math.Pi * float64(i) / float64(cfg.buckets)
		c, s := math.Cos(ang), math.Sin(ang)

		// Horizontal riverboat timber plank float.
		mwwlAddBox(b.buckets[mwwlMatWood], c*floatR, s*floatR, 0, floatH, floatT, w, 0, 0, ang)

		// Iron U-bolt clamping stirrups at each spider plane.
		for _, sz := range spiderZs {
			mwwlAddBox(b.buckets[mwwlMatMetal], c*floatR, s*floatR, sz, floatH*0.55, floatT*2.0, ringT*1.4, 0, 0, ang)
		}
	}
}

// ---------------------------------------------------------------------------
// Stationary A-frame axle support stand (-stand)
// ---------------------------------------------------------------------------

func mwwlBuildStand(b *mwwlBuilder, cfg mwwlNormalizedOpts, axleY float64) {
	r := cfg.radius
	halfW := cfg.width * 0.5

	// Use cast-iron for steampunk stand, timber for all other styles.
	frameBucket := b.buckets[mwwlMatWoodDark]
	if cfg.style == "steampunk" {
		frameBucket = b.buckets[mwwlMatMetal]
	}

	beamW := math.Max(0.11, r*0.085)
	standZOff := halfW + math.Max(0.18, r*0.14)
	baseHalfX := r * 0.78
	sillLen := baseHalfX*2 + beamW*2.2
	sillH := beamW * 1.1

	for _, side := range []float64{-1, 1} {
		sz := side * standZOff

		// Grounded horizontal base sill beam resting on Y = 0.
		mwwlAddBox(frameBucket, 0, sillH*0.5, sz, sillLen, sillH, beamW*1.15, 0, 0, 0)

		// Two angled A-frame legs rising from the base sill to the axle pillow-block cradle.
		topY := axleY - beamW*0.35
		for _, xSide := range []float64{-1, 1} {
			x0 := xSide * baseHalfX
			y0 := sillH * 0.85
			x1 := xSide * (beamW * 0.42)
			y1 := topY
			mx, my := 0.5*(x0+x1), 0.5*(y0+y1)
			legLen := math.Hypot(x1-x0, y1-y0)
			legAng := math.Atan2(y1-y0, x1-x0)
			mwwlAddBox(frameBucket, mx, my, sz, legLen, beamW*0.9, beamW*0.95, 0, 0, legAng)
		}

		// Mid-height horizontal cross-tie beam between the two A-frame legs.
		midY := axleY * 0.46
		midSpan := baseHalfX * 1.18
		mwwlAddBox(frameBucket, 0, midY, sz, midSpan, beamW*0.75, beamW*0.85, 0, 0, 0)

		// Top pillow-block cradle beam & forged iron/bronze bearing cap around the axle.
		mwwlAddBox(frameBucket, 0, axleY-beamW*0.55, sz, beamW*2.4, beamW*0.8, beamW*1.15, 0, 0, 0)
		capBucket := b.buckets[mwwlMatMetal]
		if cfg.style == "steampunk" {
			capBucket = b.buckets[mwwlMatBronze]
		}
		mwwlAddBox(capBucket, 0, axleY+beamW*0.25, sz, beamW*1.9, beamW*0.7, beamW*1.05, 0, 0, 0)
	}

	// Longitudinal tie-beams joining left and right A-frame base sills outside the wheel sweep.
	tieSpanZ := standZOff*2 + beamW*0.4
	for _, xSide := range []float64{-1, 1} {
		mwwlAddBox(frameBucket, xSide*baseHalfX*0.86, sillH*0.45, 0, beamW*0.9, sillH*0.85, tieSpanZ, 0, 0, 0)
	}
}

// ---------------------------------------------------------------------------
// Stationary overhead water flume chute & glossy water stream (-flume)
// ---------------------------------------------------------------------------

func mwwlBuildFlume(b *mwwlBuilder, cfg mwwlNormalizedOpts, axleY float64) {
	r := cfg.radius
	w := cfg.width

	troughBucket := b.buckets[mwwlMatWood]
	if cfg.style == "steampunk" {
		troughBucket = b.buckets[mwwlMatMetal]
	}

	// Flume trough runs horizontally from -X to just past the top crown of the wheel.
	flumeX0 := -r * 1.45
	flumeX1 := r * 0.18
	flumeLen := flumeX1 - flumeX0
	flumeMidX := 0.5 * (flumeX0 + flumeX1)
	flumeBaseY := axleY + r + math.Max(0.14, r*0.10)
	flumeInnerW := math.Max(0.22, w*0.68)
	wallT := math.Max(0.032, r*0.022)
	wallH := math.Max(0.18, r*0.13)

	// Wooden/iron flume bottom plank.
	mwwlAddBox(troughBucket, flumeMidX, flumeBaseY+wallT*0.5, 0, flumeLen, wallT, flumeInnerW+wallT*2, 0, 0, 0)

	// Twin vertical side walls of the trough.
	for _, side := range []float64{-1, 1} {
		wz := side * (flumeInnerW*0.5 + wallT*0.5)
		mwwlAddBox(troughBucket, flumeMidX, flumeBaseY+wallT+wallH*0.5, wz, flumeLen, wallH, wallT, 0, 0, 0)
	}

	// Exterior reinforcing yokes and iron tie straps along the flume length.
	yokeCount := 3
	for i := 0; i < yokeCount; i++ {
		frac := 0.15 + 0.70*float64(i)/float64(yokeCount-1)
		yx := flumeX0 + flumeLen*frac
		// Bottom yoke cross-beam.
		mwwlAddBox(b.buckets[mwwlMatWoodDark], yx, flumeBaseY-wallT*0.45, 0, wallT*1.6, wallT*1.1, flumeInnerW+wallT*4.4, 0, 0, 0)
		// Iron tie strap around the flume.
		for _, side := range []float64{-1, 1} {
			sz := side * (flumeInnerW*0.5 + wallT*1.2)
			mwwlAddBox(b.buckets[mwwlMatMetal], yx, flumeBaseY+wallT+wallH*0.45, sz, wallT*1.1, wallH*1.15, wallT*0.45, 0, 0, 0)
		}
	}

	// If stand is enabled, add twin vertical trestle posts supporting the outer end of the flume to Y = 0.
	if cfg.stand {
		postX := flumeX0 + flumeLen*0.22
		postW := math.Max(0.09, r*0.065)
		postH := flumeBaseY
		postZOff := flumeInnerW*0.5 + wallT*1.4
		for _, side := range []float64{-1, 1} {
			mwwlAddBox(b.buckets[mwwlMatWoodDark], postX, postH*0.5, side*postZOff, postW, postH, postW, 0, 0, 0)
		}
		// Horizontal cross-brace between the two flume support posts.
		mwwlAddBox(b.buckets[mwwlMatWoodDark], postX, postH*0.45, 0, postW*0.8, postW*0.9, postZOff*2+postW, 0, 0, 0)
	}

	// Glossy flowing water stream inside the flume trough.
	waterDepth := wallH * 0.58
	waterY := flumeBaseY + wallT + waterDepth*0.5
	mwwlAddBox(b.buckets[mwwlMatWater], flumeMidX+0.02, waterY, 0, flumeLen+0.04, waterDepth, flumeInnerW*0.96, 0, 0, 0)

	// Parabolic falling waterfall cascade spilling from the flume mouth onto the top wheel buckets.
	cascadeSegs := 6
	startX := flumeX1
	startY := flumeBaseY + wallT + waterDepth*0.5
	dropH := (startY - (axleY + r*0.72))
	reachX := r * 0.34
	waterThick := math.Max(0.03, waterDepth*0.48)
	for i := 0; i < cascadeSegs; i++ {
		t0 := float64(i) / float64(cascadeSegs)
		t1 := float64(i+1) / float64(cascadeSegs)
		x0 := startX + reachX*t0
		y0 := startY - dropH*t0*t0
		x1 := startX + reachX*t1
		y1 := startY - dropH*t1*t1
		mx, my := 0.5*(x0+x1), 0.5*(y0+y1)
		segLen := math.Hypot(x1-x0, y1-y0) * 1.12
		segAng := math.Atan2(y1-y0, x1-x0)
		mwwlAddBox(b.buckets[mwwlMatWater], mx, my, 0, segLen, waterThick, flumeInnerW*0.90, 0, 0, segAng)
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives (outward unit normals & finite UVs)
// ---------------------------------------------------------------------------

func mwwlAddTri(bk *mwwlBucket, a, b, c, n [3]float64, uva, uvb, uvc [2]float64) {
	nx, ny, nz := mwwlNormalize3(n[0], n[1], n[2])

	// Ensure counter-clockwise winding matches the outward normal direction.
	e1x, e1y, e1z := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	e2x, e2y, e2z := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	if cx*nx+cy*ny+cz*nz < 0 {
		b, c = c, b
		uvb, uvc = uvc, uvb
	}

	base := uint32(len(bk.positions))
	nm := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	bk.normals = append(bk.normals, nm, nm, nm)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mwwlAddQuad(bk *mwwlBucket, a, b, c, d, n [3]float64, uva, uvb, uvc, uvd [2]float64) {
	mwwlAddTri(bk, a, b, c, n, uva, uvb, uvc)
	mwwlAddTri(bk, a, c, d, n, uva, uvc, uvd)
}

// mwwlAddBox emits an oriented box centered at (cx, cy, cz) with full extents (sx, sy, sz)
// rotated by Euler angles (rx, ry, rz) in radians.
func mwwlAddBox(bk *mwwlBucket, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mwwlRotateXYZ([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	xn := func(lx, ly, lz float64) [3]float64 {
		return mwwlRotateXYZ([3]float64{lx, ly, lz}, rx, ry, rz)
	}

	// +X face
	mwwlAddQuad(bk, xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), xn(1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X face
	mwwlAddQuad(bk, xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), xn(-1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y face
	mwwlAddQuad(bk, xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), xn(0, 1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y face
	mwwlAddQuad(bk, xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), xn(0, -1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z face
	mwwlAddQuad(bk, xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), xn(0, 0, 1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z face
	mwwlAddQuad(bk, xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), xn(0, 0, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
}

// mwwlAddCylinderZ emits a capped cylinder aligned along the Z axis from z0 to z1.
func mwwlAddCylinderZ(bk *mwwlBucket, z0, z1, r float64, segs int) {
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if z1-z0 <= 1e-8 || r <= 1e-8 {
		return
	}
	length := z1 - z0
	c0 := [3]float64{0, 0, z0}
	c1 := [3]float64{0, 0, z1}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		p00 := [3]float64{ca0 * r, sa0 * r, z0}
		p01 := [3]float64{ca1 * r, sa1 * r, z0}
		p10 := [3]float64{ca0 * r, sa0 * r, z1}
		p11 := [3]float64{ca1 * r, sa1 * r, z1}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer side wall.
		mwwlAddQuad(bk, p00, p01, p11, p10, [3]float64{cm, sm, 0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		// -Z end cap.
		mwwlAddTri(bk, c0, p01, p00, [3]float64{0, 0, -1},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1}, [2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0})
		// +Z end cap.
		mwwlAddTri(bk, c1, p10, p11, [3]float64{0, 0, 1},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0}, [2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1})
	}
}

// mwwlAddAnnularRingZ emits a hollow cylindrical ring aligned along the Z axis from z0 to z1
// with radial span [innerR, outerR].
func mwwlAddAnnularRingZ(bk *mwwlBucket, z0, z1, innerR, outerR float64, segs int) {
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if z1-z0 <= 1e-8 || outerR <= innerR+1e-8 {
		return
	}
	length := z1 - z0
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		o00 := [3]float64{ca0 * outerR, sa0 * outerR, z0}
		o01 := [3]float64{ca1 * outerR, sa1 * outerR, z0}
		o10 := [3]float64{ca0 * outerR, sa0 * outerR, z1}
		o11 := [3]float64{ca1 * outerR, sa1 * outerR, z1}

		i00 := [3]float64{ca0 * innerR, sa0 * innerR, z0}
		i01 := [3]float64{ca1 * innerR, sa1 * innerR, z0}
		i10 := [3]float64{ca0 * innerR, sa0 * innerR, z1}
		i11 := [3]float64{ca1 * innerR, sa1 * innerR, z1}

		// Outer cylindrical wall.
		mwwlAddQuad(bk, o00, o01, o11, o10, [3]float64{cm, sm, 0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		// Inner cylindrical wall.
		mwwlAddQuad(bk, i01, i00, i10, i11, [3]float64{-cm, -sm, 0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		// +Z annular face.
		mwwlAddQuad(bk, i10, o10, o11, i11, [3]float64{0, 0, 1},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// -Z annular face.
		mwwlAddQuad(bk, o00, i00, i01, o01, [3]float64{0, 0, -1},
			[2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
	}
}

// mwwlAddStrut emits a capped cylinder connecting arbitrary 3D points p0 to p1 with radius r.
func mwwlAddStrut(bk *mwwlBucket, p0, p1 [3]float64, r float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-8 || r <= 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var up [3]float64
	if math.Abs(ay) < 0.9 {
		up = [3]float64{0, 1, 0}
	} else {
		up = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mwwlNormalize3(
		up[1]*az-up[2]*ay,
		up[2]*ax-up[0]*az,
		up[0]*ay-up[1]*ax,
	)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		o0 := [3]float64{(c0*ux + s0*vx) * r, (c0*uy + s0*vy) * r, (c0*uz + s0*vz) * r}
		o1 := [3]float64{(c1*ux + s1*vx) * r, (c1*uy + s1*vy) * r, (c1*uz + s1*vz) * r}
		nm := [3]float64{cm*ux + sm*vx, cm*uy + sm*vy, cm*uz + sm*vz}

		q00 := [3]float64{p0[0] + o0[0], p0[1] + o0[1], p0[2] + o0[2]}
		q01 := [3]float64{p0[0] + o1[0], p0[1] + o1[1], p0[2] + o1[2]}
		q10 := [3]float64{p1[0] + o0[0], p1[1] + o0[1], p1[2] + o0[2]}
		q11 := [3]float64{p1[0] + o1[0], p1[1] + o1[1], p1[2] + o1[2]}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mwwlAddQuad(bk, q00, q01, q11, q10, nm,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		mwwlAddTri(bk, p0, q01, q00, [3]float64{-ax, -ay, -az},
			[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mwwlAddTri(bk, p1, q10, q11, [3]float64{ax, ay, az},
			[2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

// ---------------------------------------------------------------------------
// Math, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mwwlRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mwwlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mwwlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwwlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwwlCleanZero(v[0]), mwwlCleanZero(v[1]), mwwlCleanZero(v[2])}
}

func mwwlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwwlMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mwwlParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mwwlSRGBToLinear(float64(r) / 255.0),
		mwwlSRGBToLinear(float64(g) / 255.0),
		mwwlSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwwlSRGBToLinear(c float64) float64 {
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

func mwwlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwaterwheel-*.tmp")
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
