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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mfrgDefaultStyle = "grindstone"
	mfrgDefaultScale = 1.0
	mfrgDefaultSeed  = int64(1)

	mfrgMinScale = 0.5
	mfrgMaxScale = 2.0

	mfrgEmissiveScale = float32(2.2)
)

// MeshForgeOptions configures BuildMeshForge and WriteMeshForgeGLB for procedural
// RPG blacksmith and crafting station props.
type MeshForgeOptions struct {
	// Style selects the crafting station archetype:
	// grindstone, quench, weaponrack, tanning, or alchemy (default "grindstone").
	Style string
	// Scale is the uniform size multiplier (default 1.0, range [0.5, 2.0]).
	Scale float64
	// Stocked populates the station with interactive props such as blades,
	// glowing flasks, resting tongs/ingots, or crafting tools (default true).
	Stocked bool
	// WoodColor overrides the primary timber base color in #RRGGBB hex (empty uses style default).
	WoodColor string
	// MetalColor overrides the forged hardware base color in #RRGGBB hex (empty uses style default).
	MetalColor string
	// AccentColor overrides the style accent color in #RRGGBB hex (empty uses style default).
	AccentColor string
	// Seed controls deterministic subtle placement and geometry variation (default 1).
	Seed int64
}

// DefaultMeshForgeOptions returns the default options for BuildMeshForge and WriteMeshForgeGLB.
func DefaultMeshForgeOptions() MeshForgeOptions {
	return MeshForgeOptions{
		Style:   mfrgDefaultStyle,
		Scale:   mfrgDefaultScale,
		Stocked: true,
		Seed:    mfrgDefaultSeed,
	}
}

// MeshForgeReport summarizes a BuildMeshForge or WriteMeshForgeGLB run.
type MeshForgeReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Scale       float64    `json:"scale"`
	Stocked     bool       `json:"stocked"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfrgNormalizedOpts struct {
	style       string
	scale       float64
	stocked     bool
	woodColor   [3]float64
	metalColor  [3]float64
	accentColor [3]float64
	seed        int64
}

func mfrgStyleDefaultColors(style string) (woodHex, metalHex, accentHex string) {
	switch style {
	case "quench":
		return "#5c3d28", "#35393e", "#ff5a1f"
	case "weaponrack":
		return "#6b482c", "#7c848c", "#7a2c24"
	case "tanning":
		return "#735032", "#474a4f", "#b88450"
	case "alchemy":
		return "#593b27", "#4c4640", "#2ce69b"
	default: // grindstone
		return "#6b4a2e", "#3d4147", "#9e9585"
	}
}

func mfrgNormalizeOptions(opts MeshForgeOptions) (mfrgNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfrgDefaultStyle
	}
	switch style {
	case "grindstone", "quench", "weaponrack", "tanning", "alchemy":
	default:
		return mfrgNormalizedOpts{}, fmt.Errorf("gen mesh forge: style must be grindstone, quench, weaponrack, tanning, or alchemy, got %q", opts.Style)
	}

	if !mfrgIsFinite(opts.Scale) || opts.Scale < mfrgMinScale || opts.Scale > mfrgMaxScale {
		return mfrgNormalizedOpts{}, fmt.Errorf("gen mesh forge: scale must be finite and in [%v, %v], got %v", mfrgMinScale, mfrgMaxScale, opts.Scale)
	}

	defWood, defMetal, defAccent := mfrgStyleDefaultColors(style)
	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = defWood
	}
	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = defMetal
	}
	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = defAccent
	}

	woodCol, err := mfrgParseHexRGBLinear(woodHex)
	if err != nil {
		return mfrgNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}
	metalCol, err := mfrgParseHexRGBLinear(metalHex)
	if err != nil {
		return mfrgNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}
	accentCol, err := mfrgParseHexRGBLinear(accentHex)
	if err != nil {
		return mfrgNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mfrgNormalizedOpts{
		style:       style,
		scale:       opts.Scale,
		stocked:     opts.Stocked,
		woodColor:   woodCol,
		metalColor:  metalCol,
		accentColor: accentCol,
		seed:        opts.Seed,
	}, nil
}

// BuildMeshForge procedurally constructs a multi-material RPG crafting station prop.
func BuildMeshForge(opts MeshForgeOptions) (*scenemodel.Built, MeshForgeReport, error) {
	cfg, err := mfrgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshForgeReport{}, err
	}

	rng := mfrgNewRNG(cfg.seed)
	b := mfrgNewBuilder(cfg)

	switch cfg.style {
	case "grindstone":
		mfrgBuildGrindstone(b, cfg, rng)
	case "quench":
		mfrgBuildQuench(b, cfg, rng)
	case "weaponrack":
		mfrgBuildWeaponRack(b, cfg, rng)
	case "tanning":
		mfrgBuildTanning(b, cfg, rng)
	case "alchemy":
		mfrgBuildAlchemy(b, cfg, rng)
	}

	return b.Finalize(cfg)
}

// WriteMeshForgeGLB generates a procedural crafting station prop and writes it atomically to outPath.
func WriteMeshForgeGLB(outPath string, opts MeshForgeOptions) (MeshForgeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshForgeReport{}, errors.New("gen mesh forge: output path is required")
	}

	built, rep, err := BuildMeshForge(opts)
	if err != nil {
		return MeshForgeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshForgeReport{}, fmt.Errorf("gen mesh forge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshForgeReport{}, fmt.Errorf("gen mesh forge: mkdir: %w", err)
	}
	if err := mfrgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshForgeReport{}, fmt.Errorf("gen mesh forge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mfrgMatSlot int

const (
	mfrgMatWood mfrgMatSlot = iota
	mfrgMatWoodDark
	mfrgMatMetal
	mfrgMatStone
	mfrgMatWater
	mfrgMatLeather
	mfrgMatRope
	mfrgMatGlass
	mfrgMatEmissive
	mfrgMatCount
)

type mfrgBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfrgBuilder struct {
	buckets [mfrgMatCount]*mfrgBucket
}

func mfrgNewBuilder(cfg mfrgNormalizedOpts) *mfrgBuilder {
	woodDark := [3]float64{
		cfg.woodColor[0] * 0.58,
		cfg.woodColor[1] * 0.56,
		cfg.woodColor[2] * 0.54,
	}
	stoneCol := [3]float64{
		mfrgSRGBToLinear(0.56),
		mfrgSRGBToLinear(0.53),
		mfrgSRGBToLinear(0.47),
	}
	if cfg.style == "grindstone" {
		stoneCol = cfg.accentColor
	}

	waterCol := [3]float64{
		mfrgSRGBToLinear(0.08),
		mfrgSRGBToLinear(0.24),
		mfrgSRGBToLinear(0.32),
	}
	leatherCol := [3]float64{
		mfrgSRGBToLinear(0.45),
		mfrgSRGBToLinear(0.26),
		mfrgSRGBToLinear(0.16),
	}
	if cfg.style == "tanning" || cfg.style == "weaponrack" {
		leatherCol = cfg.accentColor
	}

	ropeCol := [3]float64{
		mfrgSRGBToLinear(0.68),
		mfrgSRGBToLinear(0.58),
		mfrgSRGBToLinear(0.41),
	}
	glassCol := [3]float64{
		mfrgSRGBToLinear(0.76),
		mfrgSRGBToLinear(0.88),
		mfrgSRGBToLinear(0.90),
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32, emissive math3d.Vec3) *mfrgBucket {
		return &mfrgBucket{
			name: name,
			material: scenemodel.Material{
				DoubleSided: name == "forge_leather",
				Name:        name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
				Emissive:  emissive,
			},
		}
	}

	emissiveVec := math3d.Vec3{
		X: float32(cfg.accentColor[0]) * mfrgEmissiveScale,
		Y: float32(cfg.accentColor[1]) * mfrgEmissiveScale,
		Z: float32(cfg.accentColor[2]) * mfrgEmissiveScale,
	}

	b := &mfrgBuilder{}
	b.buckets[mfrgMatWood] = makeBucket("forge_wood", cfg.woodColor, 0.78, 0.0, math3d.Vec3{})
	b.buckets[mfrgMatWoodDark] = makeBucket("forge_wood_dark", woodDark, 0.84, 0.0, math3d.Vec3{})
	b.buckets[mfrgMatMetal] = makeBucket("forge_metal", cfg.metalColor, 0.42, 0.86, math3d.Vec3{})
	b.buckets[mfrgMatStone] = makeBucket("forge_stone", stoneCol, 0.90, 0.0, math3d.Vec3{})
	b.buckets[mfrgMatWater] = makeBucket("forge_water", waterCol, 0.08, 0.06, math3d.Vec3{})
	b.buckets[mfrgMatLeather] = makeBucket("forge_leather", leatherCol, 0.72, 0.0, math3d.Vec3{})
	b.buckets[mfrgMatRope] = makeBucket("forge_rope", ropeCol, 0.92, 0.0, math3d.Vec3{})
	b.buckets[mfrgMatGlass] = makeBucket("forge_glass", glassCol, 0.10, 0.05, math3d.Vec3{})
	b.buckets[mfrgMatEmissive] = makeBucket("forge_emissive", cfg.accentColor, 0.28, 0.0, emissiveVec)
	return b
}

func (b *mfrgBuilder) Finalize(cfg mfrgNormalizedOpts) (*scenemodel.Built, MeshForgeReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	scaleF := float32(cfg.scale)
	for _, bk := range b.buckets {
		for i := range bk.positions {
			hasVerts = true
			bk.positions[i].X *= scaleF
			bk.positions[i].Y *= scaleF
			bk.positions[i].Z *= scaleF
			if float64(bk.positions[i].Y) < minY {
				minY = float64(bk.positions[i].Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshForgeReport{}, errors.New("gen mesh forge: generated empty geometry")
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
	hasEmissive := false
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
		if bk.material.Emissive.X > 0 || bk.material.Emissive.Y > 0 || bk.material.Emissive.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   authorwinding.FaceOutward(bk.positions, bk.normals, bk.indices),
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("forge_station")
	if err := root.AddChild(node); err != nil {
		return nil, MeshForgeReport{}, fmt.Errorf("gen mesh forge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"forge_station": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "forge_station",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshForgeReport{
		Style:       cfg.style,
		Scale:       cfg.scale,
		Stocked:     cfg.stocked,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mfrgCleanVec3(bMin),
		BoundsMax:   mfrgCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Grindstone Wheel
// ---------------------------------------------------------------------------

func mfrgBuildGrindstone(b *mfrgBuilder, cfg mfrgNormalizedOpts, rng *mfrgRNG) {
	wood := b.buckets[mfrgMatWood]
	woodDark := b.buckets[mfrgMatWoodDark]
	metal := b.buckets[mfrgMatMetal]
	stone := b.buckets[mfrgMatStone]
	water := b.buckets[mfrgMatWater]
	leather := b.buckets[mfrgMatLeather]

	wheelAngle := (rng.Float64() - 0.5) * 0.4

	// Four splayed timber A-frame legs.
	legPairs := [][2][3]float64{
		{{-0.44, 0.0, -0.26}, {-0.34, 0.78, -0.18}},
		{{-0.44, 0.0, 0.26}, {-0.34, 0.78, 0.18}},
		{{0.44, 0.0, -0.26}, {0.34, 0.78, -0.18}},
		{{0.44, 0.0, 0.26}, {0.34, 0.78, 0.18}},
	}
	for _, lp := range legPairs {
		mfrgAddBeamBetween(woodDark, lp[0], lp[1], 0.068, 0.068)
	}

	// Horizontal top bearing rails and lower stretchers along X.
	mfrgAddBox(wood, [3]float64{0, 0.76, -0.18}, [3]float64{0.82, 0.07, 0.065})
	mfrgAddBox(wood, [3]float64{0, 0.76, 0.18}, [3]float64{0.82, 0.07, 0.065})
	mfrgAddBox(woodDark, [3]float64{0, 0.24, -0.23}, [3]float64{0.82, 0.055, 0.055})
	mfrgAddBox(woodDark, [3]float64{0, 0.24, 0.23}, [3]float64{0.82, 0.055, 0.055})

	// End crossbars along Z.
	for _, sx := range []float64{-0.36, 0.36} {
		mfrgAddBox(wood, [3]float64{sx, 0.76, 0}, [3]float64{0.065, 0.065, 0.42})
		mfrgAddBox(woodDark, [3]float64{sx * 1.12, 0.24, 0}, [3]float64{0.055, 0.055, 0.50})
		// Diagonal X-brace on each end A-frame.
		mfrgAddBeamBetween(wood, [3]float64{sx * 1.12, 0.26, -0.21}, [3]float64{sx, 0.73, 0.16}, 0.036, 0.036)
		mfrgAddBeamBetween(wood, [3]float64{sx * 1.12, 0.26, 0.21}, [3]float64{sx, 0.73, -0.16}, 0.036, 0.036)
	}

	// Suspended wooden water trough under the stone wheel.
	troughY := 0.44
	mfrgAddBox(woodDark, [3]float64{0, troughY, 0}, [3]float64{0.62, 0.035, 0.30})
	mfrgAddBox(wood, [3]float64{0, troughY + 0.09, -0.14}, [3]float64{0.64, 0.16, 0.03})
	mfrgAddBox(wood, [3]float64{0, troughY + 0.09, 0.14}, [3]float64{0.64, 0.16, 0.03})
	mfrgAddBox(wood, [3]float64{-0.305, troughY + 0.09, 0}, [3]float64{0.03, 0.16, 0.28})
	mfrgAddBox(wood, [3]float64{0.305, troughY + 0.09, 0}, [3]float64{0.03, 0.16, 0.28})

	// Iron corner straps on the trough.
	for _, sx := range []float64{-0.315, 0.315} {
		mfrgAddBox(metal, [3]float64{sx, troughY + 0.10, 0}, [3]float64{0.014, 0.035, 0.32})
	}
	// Water inside the trough.
	mfrgAddBox(water, [3]float64{0, troughY + 0.11, 0}, [3]float64{0.57, 0.02, 0.24})

	// Sandstone grinding wheel centered at (0, 0.80, 0), rotating around Z axis.
	wheelCenter := [3]float64{0, 0.80, 0}
	wheelR := 0.32
	wheelHalfW := 0.068
	mfrgAddWheelZ(stone, wheelCenter, wheelR, wheelHalfW, 28, wheelAngle, rng)

	// Forged iron hub flanges and axle shaft along Z.
	mfrgAddCylinderBetween(metal, [3]float64{0, 0.80, -0.28}, [3]float64{0, 0.80, 0.30}, 0.022, 12)
	mfrgAddCylinderBetween(metal, [3]float64{0, 0.80, -wheelHalfW - 0.018}, [3]float64{0, 0.80, -wheelHalfW + 0.004}, 0.075, 16)
	mfrgAddCylinderBetween(metal, [3]float64{0, 0.80, wheelHalfW - 0.004}, [3]float64{0, 0.80, wheelHalfW + 0.018}, 0.075, 16)

	// Pillow-block iron bearings on top rails.
	for _, sz := range []float64{-0.18, 0.18} {
		mfrgAddBox(metal, [3]float64{0, 0.805, sz}, [3]float64{0.09, 0.05, 0.075})
		mfrgAddBox(metal, [3]float64{-0.035, 0.832, sz}, [3]float64{0.016, 0.016, 0.016})
		mfrgAddBox(metal, [3]float64{0.035, 0.832, sz}, [3]float64{0.016, 0.016, 0.016})
	}

	// Iron hand crank on the +Z side of the axle.
	crankX := 0.16 * math.Cos(wheelAngle+0.5)
	crankY := 0.80 + 0.16*math.Sin(wheelAngle+0.5)
	mfrgAddBeamBetween(metal, [3]float64{0, 0.80, 0.29}, [3]float64{crankX, crankY, 0.29}, 0.022, 0.016)
	mfrgAddCylinderBetween(wood, [3]float64{crankX, crankY, 0.29}, [3]float64{crankX, crankY, 0.42}, 0.018, 10)
	mfrgAddCylinderBetween(metal, [3]float64{crankX, crankY, 0.415}, [3]float64{crankX, crankY, 0.43}, 0.022, 10)

	// Foot treadle hinged at the rear bottom stretcher, linked to the crank pin.
	mfrgAddBoxRot(wood, [3]float64{0.06, 0.14, 0.26}, [3]float64{0.46, 0.028, 0.11}, 0, 0, -0.18)
	mfrgAddCylinderBetween(metal, [3]float64{-0.16, 0.18, 0.20}, [3]float64{-0.16, 0.18, 0.32}, 0.012, 8)
	mfrgAddCylinderBetween(metal, [3]float64{0.20, 0.12, 0.29}, [3]float64{crankX, crankY, 0.29}, 0.010, 8)

	// Wooden water drip box mounted on a vertical mast above the wheel.
	mfrgAddBox(woodDark, [3]float64{-0.35, 1.02, 0}, [3]float64{0.05, 0.48, 0.05})
	mfrgAddBox(wood, [3]float64{-0.22, 1.24, 0}, [3]float64{0.30, 0.04, 0.045})
	// Drip box container.
	dripC := [3]float64{-0.06, 1.24, 0}
	mfrgAddBox(wood, [3]float64{dripC[0], dripC[1] - 0.055, dripC[2]}, [3]float64{0.16, 0.02, 0.15})
	mfrgAddBox(wood, [3]float64{dripC[0], dripC[1], dripC[2] - 0.068}, [3]float64{0.16, 0.11, 0.018})
	mfrgAddBox(wood, [3]float64{dripC[0], dripC[1], dripC[2] + 0.068}, [3]float64{0.16, 0.11, 0.018})
	mfrgAddBox(wood, [3]float64{dripC[0] - 0.071, dripC[1], dripC[2]}, [3]float64{0.018, 0.11, 0.14})
	mfrgAddBox(wood, [3]float64{dripC[0] + 0.071, dripC[1], dripC[2]}, [3]float64{0.018, 0.11, 0.14})
	mfrgAddBox(water, [3]float64{dripC[0], dripC[1] + 0.015, dripC[2]}, [3]float64{0.125, 0.015, 0.115})
	// Drip spout nozzle.
	mfrgAddCylinderBetween(metal, [3]float64{dripC[0] + 0.03, dripC[1] - 0.065, 0}, [3]float64{dripC[0] + 0.05, dripC[1] - 0.11, 0}, 0.010, 8)

	// Side tool rest shelf on +X end.
	mfrgAddBox(wood, [3]float64{0.44, 0.79, 0}, [3]float64{0.16, 0.026, 0.34})
	if cfg.stocked {
		// Resting sharpening dagger & leather whetstone pouch on the side rest.
		mfrgAddDagger(metal, leather, [3]float64{0.44, 0.812, -0.02}, 0.08+(rng.Float64()-0.5)*0.12)
		mfrgAddBox(stone, [3]float64{0.44, 0.818, 0.11}, [3]float64{0.11, 0.028, 0.048})
	}
}

// ---------------------------------------------------------------------------
// Style 2: Quench Trough
// ---------------------------------------------------------------------------

func mfrgBuildQuench(b *mfrgBuilder, cfg mfrgNormalizedOpts, rng *mfrgRNG) {
	wood := b.buckets[mfrgMatWood]
	woodDark := b.buckets[mfrgMatWoodDark]
	metal := b.buckets[mfrgMatMetal]
	water := b.buckets[mfrgMatWater]
	emissive := b.buckets[mfrgMatEmissive]

	// Heavy timber base skids raising the trough off the floor.
	for _, sx := range []float64{-0.44, 0.44} {
		mfrgAddBox(woodDark, [3]float64{sx, 0.07, 0}, [3]float64{0.11, 0.14, 0.56})
	}
	mfrgAddBox(woodDark, [3]float64{0, 0.15, 0}, [3]float64{1.10, 0.05, 0.48})

	// Four sturdy plank walls (slightly tapered outward from bottom to rim).
	// Built from stacked horizontal planks with subtle bevel seams.
	plankLevels := 4
	wallH := 0.56
	baseY := 0.17
	for i := 0; i < plankLevels; i++ {
		t := (float64(i) + 0.5) / float64(plankLevels)
		py := baseY + t*wallH
		ph := wallH/float64(plankLevels) - 0.006
		flare := t * 0.045
		halfX := 0.54 + flare
		halfZ := 0.24 + flare

		// Front and back long planks.
		mfrgAddBox(wood, [3]float64{0, py, -halfZ}, [3]float64{halfX * 2, ph, 0.048})
		mfrgAddBox(wood, [3]float64{0, py, halfZ}, [3]float64{halfX * 2, ph, 0.048})
		// Left and right end planks.
		mfrgAddBox(wood, [3]float64{-halfX, py, 0}, [3]float64{0.048, ph, halfZ * 2})
		mfrgAddBox(wood, [3]float64{halfX, py, 0}, [3]float64{0.048, ph, halfZ * 2})
	}

	// Heavy corner timber posts reinforcing the trough exterior.
	for _, sx := range []float64{-0.565, 0.565} {
		for _, sz := range []float64{-0.265, 0.265} {
			mfrgAddBeamBetween(woodDark, [3]float64{sx * 0.96, 0.0, sz * 0.95}, [3]float64{sx * 1.03, 0.76, sz * 1.04}, 0.068, 0.068)
		}
	}

	// Rim coping planks around the top edge.
	rimY := 0.755
	mfrgAddBox(woodDark, [3]float64{0, rimY, -0.285}, [3]float64{1.24, 0.04, 0.065})
	mfrgAddBox(woodDark, [3]float64{0, rimY, 0.285}, [3]float64{1.24, 0.04, 0.065})
	mfrgAddBox(woodDark, [3]float64{-0.585, rimY, 0}, [3]float64{0.065, 0.04, 0.63})
	mfrgAddBox(woodDark, [3]float64{0.585, rimY, 0}, [3]float64{0.065, 0.04, 0.63})

	// Two forged iron binding bands wrapping the exterior with rivet studs.
	for _, by := range []float64{0.31, 0.60} {
		t := (by - baseY) / wallH
		flare := t * 0.045
		hx := 0.585 + flare
		hz := 0.285 + flare
		mfrgAddBox(metal, [3]float64{0, by, -hz}, [3]float64{hx*2 + 0.02, 0.042, 0.016})
		mfrgAddBox(metal, [3]float64{0, by, hz}, [3]float64{hx*2 + 0.02, 0.042, 0.016})
		mfrgAddBox(metal, [3]float64{-hx, by, 0}, [3]float64{0.016, 0.042, hz*2 + 0.02})
		mfrgAddBox(metal, [3]float64{hx, by, 0}, [3]float64{0.016, 0.042, hz*2 + 0.02})
		// Rivets along front and back.
		for _, rx := range []float64{-0.42, -0.14, 0.14, 0.42} {
			mfrgAddBox(metal, [3]float64{rx, by, -hz - 0.01}, [3]float64{0.016, 0.016, 0.012})
			mfrgAddBox(metal, [3]float64{rx, by, hz + 0.01}, [3]float64{0.016, 0.016, 0.012})
		}
	}

	// Iron carrying handles on the left and right ends.
	for _, sx := range []float64{-0.625, 0.625} {
		mfrgAddBox(metal, [3]float64{sx, 0.56, 0}, [3]float64{0.022, 0.06, 0.16})
		mfrgAddCylinderBetween(metal, [3]float64{sx + mfrgSign(sx)*0.03, 0.52, -0.06}, [3]float64{sx + mfrgSign(sx)*0.03, 0.52, 0.06}, 0.012, 8)
	}

	// Glossy quenching water surface with subtle ripple rings.
	waterY := 0.655
	mfrgAddBox(water, [3]float64{0, waterY, 0}, [3]float64{1.08, 0.025, 0.49})
	rippleX := (rng.Float64() - 0.5) * 0.16
	mfrgAddRingY(water, [3]float64{rippleX, waterY + 0.016, 0.02}, 0.09, 0.11, 0.008, 20)
	mfrgAddRingY(water, [3]float64{rippleX, waterY + 0.015, 0.02}, 0.16, 0.175, 0.006, 24)

	// Side forged-iron tool rest bracket on the right end.
	mfrgAddBox(metal, [3]float64{0.66, 0.73, 0}, [3]float64{0.14, 0.018, 0.44})
	mfrgAddBeamBetween(metal, [3]float64{0.60, 0.54, -0.16}, [3]float64{0.71, 0.72, -0.16}, 0.018, 0.018)
	mfrgAddBeamBetween(metal, [3]float64{0.60, 0.54, 0.16}, [3]float64{0.71, 0.72, 0.16}, 0.018, 0.018)

	if cfg.stocked {
		// Blacksmith tongs resting across the left-center rim.
		tongX := -0.22 + (rng.Float64()-0.5)*0.06
		mfrgAddBlacksmithTongs(metal, [3]float64{tongX, rimY + 0.03, 0.02}, 0.25)

		// Heated glowing forged blade/ingot resting diagonally across an iron dip bar into the water.
		mfrgAddBox(metal, [3]float64{0.24, rimY + 0.015, 0}, [3]float64{0.026, 0.022, 0.60})
		// Blade tang (dark metal) + glowing heated blade body (emissive).
		mfrgAddBoxRot(metal, [3]float64{0.34, rimY + 0.06, -0.14}, [3]float64{0.022, 0.014, 0.16}, -0.26, 0.18, 0)
		mfrgAddBoxRot(emissive, [3]float64{0.27, rimY - 0.005, 0.06}, [3]float64{0.052, 0.016, 0.34}, -0.26, 0.18, 0)

		// Second glowing heated ingot resting on the right tool shelf.
		mfrgAddBoxRot(emissive, [3]float64{0.66, 0.76, -0.05}, [3]float64{0.055, 0.036, 0.18}, 0, 0.12, 0)
		// Cooled dark ingot beside it.
		mfrgAddBoxRot(metal, [3]float64{0.67, 0.758, 0.13}, [3]float64{0.052, 0.034, 0.14}, 0, -0.15, 0)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Weapon Rack
// ---------------------------------------------------------------------------

func mfrgBuildWeaponRack(b *mfrgBuilder, cfg mfrgNormalizedOpts, rng *mfrgRNG) {
	wood := b.buckets[mfrgMatWood]
	woodDark := b.buckets[mfrgMatWoodDark]
	metal := b.buckets[mfrgMatMetal]
	leather := b.buckets[mfrgMatLeather]

	// Base feet skids on left and right.
	for _, sx := range []float64{-0.58, 0.58} {
		mfrgAddBox(woodDark, [3]float64{sx, 0.045, 0}, [3]float64{0.09, 0.09, 0.56})
		// Beveled foot caps.
		mfrgAddBox(wood, [3]float64{sx, 0.095, 0}, [3]float64{0.075, 0.025, 0.48})
	}

	// Bottom butt-rest tray beam with front lip.
	mfrgAddBox(wood, [3]float64{0, 0.11, 0.06}, [3]float64{1.26, 0.055, 0.24})
	mfrgAddBox(woodDark, [3]float64{0, 0.155, 0.17}, [3]float64{1.26, 0.045, 0.03})
	mfrgAddBox(woodDark, [3]float64{0, 0.155, -0.05}, [3]float64{1.26, 0.045, 0.03})

	// Twin A-frame side uprights tilted slightly toward the rear top rail.
	for _, sx := range []float64{-0.58, 0.58} {
		// Front angled strut.
		mfrgAddBeamBetween(wood, [3]float64{sx, 0.08, 0.22}, [3]float64{sx, 1.32, -0.08}, 0.07, 0.07)
		// Rear vertical-ish strut.
		mfrgAddBeamBetween(woodDark, [3]float64{sx, 0.08, -0.22}, [3]float64{sx, 1.32, -0.14}, 0.068, 0.068)
		// Side horizontal tie brace.
		mfrgAddBox(woodDark, [3]float64{sx, 0.62, -0.02}, [3]float64{0.055, 0.065, 0.34})
		// Iron corner strap at the A-frame apex.
		mfrgAddBox(metal, [3]float64{sx, 1.32, -0.11}, [3]float64{0.082, 0.06, 0.14})
	}

	// Top notched crown rail (horizontal bar with divider pegs).
	mfrgAddBox(wood, [3]float64{0, 1.24, -0.11}, [3]float64{1.26, 0.075, 0.075})
	mfrgAddBox(woodDark, [3]float64{0, 1.33, -0.11}, [3]float64{1.32, 0.045, 0.09})
	// Middle horizontal crossbar with front iron hooks for a horizontal sword.
	mfrgAddBox(wood, [3]float64{0, 0.66, 0.06}, [3]float64{1.22, 0.065, 0.055})

	// Wooden slot dividers along the top rail.
	for _, dx := range []float64{-0.42, -0.21, 0.0, 0.21, 0.42} {
		mfrgAddBox(woodDark, [3]float64{dx, 1.24, -0.04}, [3]float64{0.026, 0.06, 0.085})
	}

	// Forged iron brackets & horizontal display hooks on middle crossbar.
	for _, hx := range []float64{-0.32, 0.32} {
		mfrgAddBox(metal, [3]float64{hx, 0.66, 0.115}, [3]float64{0.026, 0.026, 0.08})
		mfrgAddBox(metal, [3]float64{hx, 0.695, 0.148}, [3]float64{0.026, 0.055, 0.018})
	}
	for _, bx := range []float64{-0.54, 0.54} {
		mfrgAddBox(metal, [3]float64{bx, 1.24, -0.11}, [3]float64{0.04, 0.09, 0.09})
	}

	if cfg.stocked {
		// 3 vertical-leaning medieval swords in the center slots.
		swordSlots := []float64{-0.31, -0.10, 0.11}
		for i, sx := range swordSlots {
			jitter := (rng.Float64() - 0.5) * 0.04
			bladeLen := 0.86 + float64(i%2)*0.08
			mfrgAddStandingSword(metal, leather, [3]float64{sx + jitter, 0.145, 0.06}, bladeLen, -0.15, (rng.Float64()-0.5)*0.08)
		}

		// 2 spears leaning at the outer slots.
		for _, spX := range []float64{-0.48, 0.33, 0.48} {
			jitter := (rng.Float64() - 0.5) * 0.03
			mfrgAddLeaningSpear(woodDark, metal, leather, [3]float64{spX + jitter, 0.145, 0.05}, 1.56, -0.14)
		}

		// 1 horizontal display broadsword resting on the front iron hooks.
		mfrgAddHorizontalSword(metal, leather, [3]float64{0.0, 0.695, 0.125})
	}
}

// ---------------------------------------------------------------------------
// Style 4: Tanning Rack
// ---------------------------------------------------------------------------

func mfrgBuildTanning(b *mfrgBuilder, cfg mfrgNormalizedOpts, rng *mfrgRNG) {
	wood := b.buckets[mfrgMatWood]
	woodDark := b.buckets[mfrgMatWoodDark]
	metal := b.buckets[mfrgMatMetal]
	leather := b.buckets[mfrgMatLeather]
	rope := b.buckets[mfrgMatRope]

	// Tilt the main hide frame slightly back (~9 deg) with rear A-frame support legs.
	frameTopZ := -0.12
	frameBotZ := 0.16
	frameH := 1.52
	halfW := 0.62

	// Left and right main rustic round poles.
	mfrgAddCylinderBetween(wood, [3]float64{-halfW, 0.0, frameBotZ}, [3]float64{-halfW, frameH, frameTopZ}, 0.042, 10)
	mfrgAddCylinderBetween(wood, [3]float64{halfW, 0.0, frameBotZ}, [3]float64{halfW, frameH, frameTopZ}, 0.042, 10)

	// Rear angled support legs forming a sturdy A-frame.
	mfrgAddCylinderBetween(woodDark, [3]float64{-halfW, 0.0, -0.46}, [3]float64{-halfW, 1.38, frameTopZ - 0.02}, 0.038, 10)
	mfrgAddCylinderBetween(woodDark, [3]float64{halfW, 0.0, -0.46}, [3]float64{halfW, 1.38, frameTopZ - 0.02}, 0.038, 10)

	// Side A-frame brace struts.
	mfrgAddCylinderBetween(woodDark, [3]float64{-halfW, 0.42, 0.08}, [3]float64{-halfW, 0.42, -0.35}, 0.028, 8)
	mfrgAddCylinderBetween(woodDark, [3]float64{halfW, 0.42, 0.08}, [3]float64{halfW, 0.42, -0.35}, 0.028, 8)

	// Horizontal top and bottom stretching cross-poles extending past the uprights.
	topY := 1.38
	botY := 0.24
	topZ := frameBotZ + (frameTopZ-frameBotZ)*(topY/frameH)
	botZ := frameBotZ + (frameTopZ-frameBotZ)*(botY/frameH)

	mfrgAddCylinderBetween(wood, [3]float64{-halfW - 0.12, topY, topZ}, [3]float64{halfW + 0.12, topY, topZ}, 0.036, 10)
	mfrgAddCylinderBetween(wood, [3]float64{-halfW - 0.12, botY, botZ}, [3]float64{halfW + 0.12, botY, botZ}, 0.036, 10)
	// Rear bottom tie pole.
	mfrgAddCylinderBetween(woodDark, [3]float64{-halfW - 0.05, 0.24, -0.40}, [3]float64{halfW + 0.05, 0.24, -0.40}, 0.030, 8)

	// Rope lashings at the 4 frame corners.
	for _, sx := range []float64{-halfW, halfW} {
		mfrgAddCylinderBetween(rope, [3]float64{sx - 0.045, topY - 0.04, topZ}, [3]float64{sx + 0.045, topY + 0.04, topZ}, 0.048, 10)
		mfrgAddCylinderBetween(rope, [3]float64{sx - 0.045, botY - 0.04, botZ}, [3]float64{sx + 0.045, botY + 0.04, botZ}, 0.048, 10)
	}

	// Stretched animal hide sheet with scalloped silhouette, real thickness, and subtle seed sag.
	mfrgAddStretchedHide(leather, rope, halfW, botY, topY, botZ, topZ, rng)

	if cfg.stocked {
		// Fleshing/scraping knife resting on the lower crossbar.
		mfrgAddBoxRot(metal, [3]float64{0.04, botY + 0.045, botZ + 0.01}, [3]float64{0.24, 0.012, 0.042}, 0.15, 0.06, 0)
		mfrgAddCylinderBetween(woodDark, [3]float64{-0.14, botY + 0.048, botZ + 0.015}, [3]float64{-0.07, botY + 0.048, botZ + 0.015}, 0.016, 8)
		mfrgAddCylinderBetween(woodDark, [3]float64{0.15, botY + 0.048, botZ + 0.015}, [3]float64{0.22, botY + 0.048, botZ + 0.015}, 0.016, 8)

		// Rolled spare leather hide leaning against the left base pole.
		mfrgAddCylinderBetween(leather, [3]float64{-halfW - 0.14, 0.0, 0.08}, [3]float64{-halfW - 0.06, 0.56, 0.02}, 0.075, 14)
		mfrgAddCylinderBetween(rope, [3]float64{-halfW - 0.11, 0.26, 0.05}, [3]float64{-halfW - 0.095, 0.30, 0.045}, 0.080, 12)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Alchemy Workbench
// ---------------------------------------------------------------------------

func mfrgBuildAlchemy(b *mfrgBuilder, cfg mfrgNormalizedOpts, rng *mfrgRNG) {
	wood := b.buckets[mfrgMatWood]
	woodDark := b.buckets[mfrgMatWoodDark]
	metal := b.buckets[mfrgMatMetal]
	stone := b.buckets[mfrgMatStone]
	leather := b.buckets[mfrgMatLeather]
	glass := b.buckets[mfrgMatGlass]
	emissive := b.buckets[mfrgMatEmissive]

	deskH := 0.82
	halfX := 0.62
	halfZ := 0.30

	// Four sturdy chamfered legs.
	for _, sx := range []float64{-halfX + 0.06, halfX - 0.06} {
		for _, sz := range []float64{-halfZ + 0.05, halfZ - 0.05} {
			mfrgAddBox(woodDark, [3]float64{sx, deskH * 0.5, sz}, [3]float64{0.07, deskH, 0.07})
		}
	}

	// Lower H-stretcher frame and side aprons.
	mfrgAddBox(woodDark, [3]float64{-halfX + 0.06, 0.18, 0}, [3]float64{0.05, 0.055, halfZ*2 - 0.12})
	mfrgAddBox(woodDark, [3]float64{halfX - 0.06, 0.18, 0}, [3]float64{0.05, 0.055, halfZ*2 - 0.12})
	mfrgAddBox(woodDark, [3]float64{0, 0.18, -0.04}, [3]float64{halfX*2 - 0.12, 0.055, 0.055})

	// Under-desk apron box and drawer front with iron pull handle.
	mfrgAddBox(wood, [3]float64{0, deskH - 0.10, 0}, [3]float64{halfX*2 - 0.10, 0.14, halfZ*2 - 0.10})
	mfrgAddBox(woodDark, [3]float64{-0.24, deskH - 0.10, halfZ - 0.035}, [3]float64{0.42, 0.11, 0.025})
	mfrgAddBox(woodDark, [3]float64{0.24, deskH - 0.10, halfZ - 0.035}, [3]float64{0.42, 0.11, 0.025})
	mfrgAddBox(metal, [3]float64{-0.24, deskH - 0.10, halfZ - 0.012}, [3]float64{0.09, 0.022, 0.024})
	mfrgAddBox(metal, [3]float64{0.24, deskH - 0.10, halfZ - 0.012}, [3]float64{0.09, 0.022, 0.024})

	// Thick plank tabletop.
	mfrgAddBox(wood, [3]float64{0, deskH + 0.025, 0}, [3]float64{halfX*2 + 0.08, 0.05, halfZ*2 + 0.08})
	// Iron corner brackets on tabletop.
	for _, sx := range []float64{-halfX - 0.035, halfX + 0.035} {
		for _, sz := range []float64{-halfZ - 0.035, halfZ + 0.035} {
			mfrgAddBox(metal, [3]float64{sx, deskH + 0.025, sz}, [3]float64{0.032, 0.056, 0.032})
		}
	}

	// Terraced 2-tier rear apothecary shelf unit.
	tableTopY := deskH + 0.05
	shelfBackZ := -halfZ + 0.01
	// Side cheeks and back panel.
	mfrgAddBox(woodDark, [3]float64{-halfX + 0.04, tableTopY + 0.28, shelfBackZ + 0.08}, [3]float64{0.04, 0.56, 0.18})
	mfrgAddBox(woodDark, [3]float64{halfX - 0.04, tableTopY + 0.28, shelfBackZ + 0.08}, [3]float64{0.04, 0.56, 0.18})
	mfrgAddBox(woodDark, [3]float64{0, tableTopY + 0.28, shelfBackZ}, [3]float64{halfX*2 - 0.06, 0.56, 0.028})
	// Lower shelf tier.
	tier1Y := tableTopY + 0.22
	mfrgAddBox(wood, [3]float64{0, tier1Y, shelfBackZ + 0.09}, [3]float64{halfX*2 - 0.08, 0.03, 0.17})
	mfrgAddBox(woodDark, [3]float64{0, tier1Y + 0.022, shelfBackZ + 0.17}, [3]float64{halfX*2 - 0.08, 0.02, 0.016})
	// Upper shelf tier.
	tier2Y := tableTopY + 0.45
	mfrgAddBox(wood, [3]float64{0, tier2Y, shelfBackZ + 0.075}, [3]float64{halfX*2 - 0.08, 0.03, 0.14})
	mfrgAddBox(woodDark, [3]float64{0, tier2Y + 0.022, shelfBackZ + 0.14}, [3]float64{halfX*2 - 0.08, 0.02, 0.016})
	// Top crown molding.
	mfrgAddBox(woodDark, [3]float64{0, tableTopY + 0.57, shelfBackZ + 0.07}, [3]float64{halfX*2 + 0.02, 0.036, 0.17})

	if cfg.stocked {
		// 1. Alembic retort flask on iron tripod stand (center-left of desk).
		retortX := -0.06 + (rng.Float64()-0.5)*0.04
		retortZ := 0.05
		// Iron tripod ring + 3 legs.
		mfrgAddRingY(metal, [3]float64{retortX, tableTopY + 0.10, retortZ}, 0.062, 0.074, 0.014, 16)
		for i := 0; i < 3; i++ {
			ang := float64(i)*2*math.Pi/3 + 0.4
			lx := retortX + math.Cos(ang)*0.085
			lz := retortZ + math.Sin(ang)*0.085
			tx := retortX + math.Cos(ang)*0.066
			tz := retortZ + math.Sin(ang)*0.066
			mfrgAddCylinderBetween(metal, [3]float64{lx, tableTopY, lz}, [3]float64{tx, tableTopY + 0.10, tz}, 0.008, 8)
		}
		// Small glowing spirit burner beneath the tripod.
		mfrgAddCylinderY(metal, [3]float64{retortX, tableTopY, retortZ}, 0.032, 0.032, 0.032, 12)
		mfrgAddSphere(emissive, [3]float64{retortX, tableTopY + 0.048, retortZ}, 0.018, 10, 6)

		// Glass retort bulb + glowing reagent core + neck + curved condenser tube to receiver flask.
		bulbC := [3]float64{retortX, tableTopY + 0.165, retortZ}
		mfrgAddSphere(glass, bulbC, 0.072, 14, 10)
		mfrgAddSphere(emissive, [3]float64{bulbC[0], bulbC[1] - 0.015, bulbC[2]}, 0.054, 12, 8)
		mfrgAddCylinderY(glass, [3]float64{bulbC[0], bulbC[1] + 0.062, bulbC[2]}, 0.022, 0.026, 0.065, 12)
		// Condenser tube arching right to receiver flask.
		p0 := [3]float64{bulbC[0], bulbC[1] + 0.115, bulbC[2]}
		p1 := [3]float64{bulbC[0] + 0.09, bulbC[1] + 0.155, bulbC[2] + 0.01}
		p2 := [3]float64{bulbC[0] + 0.18, bulbC[1] + 0.06, bulbC[2] + 0.02}
		p3 := [3]float64{bulbC[0] + 0.21, tableTopY + 0.085, bulbC[2] + 0.02}
		mfrgAddCylinderBetween(glass, p0, p1, 0.011, 8)
		mfrgAddCylinderBetween(glass, p1, p2, 0.010, 8)
		mfrgAddCylinderBetween(glass, p2, p3, 0.010, 8)
		// Receiver flask on tabletop.
		mfrgAddPotionFlask(glass, emissive, woodDark, [3]float64{p3[0], tableTopY, p3[2]}, 0.048, 0.09, false)

		// 2. Stone mortar and pestle (front-left of desk).
		mortarC := [3]float64{-0.40, tableTopY, 0.10}
		mfrgAddCylinderY(stone, mortarC, 0.055, 0.078, 0.085, 16)
		mfrgAddCylinderY(woodDark, [3]float64{mortarC[0], mortarC[1] + 0.075, mortarC[2]}, 0.058, 0.058, 0.012, 16)
		mfrgAddCylinderBetween(stone, [3]float64{mortarC[0] - 0.01, mortarC[1] + 0.06, mortarC[2]}, [3]float64{mortarC[0] + 0.06, mortarC[1] + 0.16, mortarC[2] + 0.03}, 0.016, 10)

		// 3. Open leather-bound alchemical grimoire (front-right of desk).
		mfrgAddBoxRot(leather, [3]float64{0.40, tableTopY + 0.016, 0.11}, [3]float64{0.24, 0.028, 0.18}, 0, -0.18, 0)
		mfrgAddBoxRot(wood, [3]float64{0.40, tableTopY + 0.032, 0.11}, [3]float64{0.22, 0.012, 0.16}, 0, -0.18, 0)

		// 4. Glowing reagent vials arranged across tier 1 and tier 2 shelves.
		tier1Spots := []float64{-0.44, -0.26, -0.05, 0.18, 0.40}
		for i, vx := range tier1Spots {
			jx := vx + (rng.Float64()-0.5)*0.03
			r := 0.030 + float64(i%2)*0.008
			h := 0.095 + float64((i+1)%3)*0.022
			mfrgAddPotionFlask(glass, emissive, woodDark, [3]float64{jx, tier1Y + 0.015, shelfBackZ + 0.095}, r, h, true)
		}
		tier2Spots := []float64{-0.38, -0.12, 0.14, 0.38}
		for i, vx := range tier2Spots {
			jx := vx + (rng.Float64()-0.5)*0.03
			r := 0.024 + float64(i%2)*0.006
			h := 0.075 + float64(i%3)*0.018
			mfrgAddPotionFlask(glass, emissive, woodDark, [3]float64{jx, tier2Y + 0.015, shelfBackZ + 0.08}, r, h, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Prop sub-assemblies
// ---------------------------------------------------------------------------

func mfrgAddWheelZ(bk *mfrgBucket, center [3]float64, radius, halfW float64, segs int, angleOffset float64, rng *mfrgRNG) {
	cx, cy, cz := center[0], center[1], center[2]
	bevel := radius * 0.04
	rInner := radius - bevel
	z0 := cz - halfW
	z1 := cz + halfW

	// Slight deterministic stone radius variation per angular segment.
	radii := make([]float64, segs)
	for i := 0; i < segs; i++ {
		radii[i] = radius + (rng.Float64()-0.5)*0.004
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		r0 := radii[i]
		r1 := radii[next]

		p00 := [3]float64{cx + c0*r0, cy + s0*r0, z0}
		p01 := [3]float64{cx + c1*r1, cy + s1*r1, z0}
		p10 := [3]float64{cx + c0*r0, cy + s0*r0, z1}
		p11 := [3]float64{cx + c1*r1, cy + s1*r1, z1}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer cylindrical grinding rim (outward normal in XY plane).
		mfrgAddQuad(bk, p00, p10, p11, p01, [3]float64{cm, sm, 0},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})

		// -Z face (normal = (0,0,-1)).
		mfrgAddTri(bk, [3]float64{cx, cy, z0}, p01, p00, [3]float64{0, 0, -1},
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*c1*(rInner/radius), 0.5 + 0.5*s1*(rInner/radius)},
			[2]float64{0.5 + 0.5*c0*(rInner/radius), 0.5 + 0.5*s0*(rInner/radius)})

		// +Z face (normal = (0,0,1)).
		mfrgAddTri(bk, [3]float64{cx, cy, z1}, p10, p11, [3]float64{0, 0, 1},
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*c0*(rInner/radius), 0.5 + 0.5*s0*(rInner/radius)},
			[2]float64{0.5 + 0.5*c1*(rInner/radius), 0.5 + 0.5*s1*(rInner/radius)})
	}
}

func mfrgAddDagger(metal, leather *mfrgBucket, center [3]float64, ry float64) {
	// Blade + crossguard + leather grip lying flat in XZ.
	mfrgAddBoxRot(metal, center, [3]float64{0.026, 0.008, 0.18}, 0, ry, 0)
	guardOff := mfrgRotateXYZ([3]float64{0, 0, -0.09}, 0, ry, 0)
	mfrgAddBoxRot(metal, [3]float64{center[0] + guardOff[0], center[1] + guardOff[1], center[2] + guardOff[2]}, [3]float64{0.068, 0.014, 0.014}, 0, ry, 0)
	gripOff := mfrgRotateXYZ([3]float64{0, 0, -0.145}, 0, ry, 0)
	mfrgAddBoxRot(leather, [3]float64{center[0] + gripOff[0], center[1] + gripOff[1], center[2] + gripOff[2]}, [3]float64{0.018, 0.016, 0.095}, 0, ry, 0)
}

func mfrgAddBlacksmithTongs(metal *mfrgBucket, center [3]float64, ry float64) {
	// Two crossed iron levers forming blacksmith tongs.
	for _, sign := range []float64{-1, 1} {
		// Long handle arm.
		p0 := mfrgRotateXYZ([3]float64{sign * 0.032, 0, -0.26}, 0, ry, 0)
		p1 := mfrgRotateXYZ([3]float64{0, 0, 0.04}, 0, ry, 0)
		mfrgAddCylinderBetween(metal,
			[3]float64{center[0] + p0[0], center[1] + p0[1], center[2] + p0[2]},
			[3]float64{center[0] + p1[0], center[1] + p1[1], center[2] + p1[2]},
			0.009, 8)
		// Jaw gripping end.
		p2 := mfrgRotateXYZ([3]float64{-sign * 0.022, 0, 0.15}, 0, ry, 0)
		mfrgAddBeamBetween(metal,
			[3]float64{center[0] + p1[0], center[1] + p1[1], center[2] + p1[2]},
			[3]float64{center[0] + p2[0], center[1] + p2[1], center[2] + p2[2]},
			0.016, 0.012)
	}
	// Pivot rivet.
	piv := mfrgRotateXYZ([3]float64{0, 0, 0.04}, 0, ry, 0)
	mfrgAddCylinderY(metal, [3]float64{center[0] + piv[0], center[1] - 0.014, center[2] + piv[2]}, 0.014, 0.014, 0.028, 10)
}

func mfrgAddStandingSword(metal, leather *mfrgBucket, base [3]float64, bladeLen, tiltX, tiltZ float64) {
	// Sword resting tip-down or pommel-down; here pommel rests on the bottom tray, blade points up.
	local := func(x, y, z float64) [3]float64 {
		p := mfrgRotateXYZ([3]float64{x, y, z}, tiltX, 0, tiltZ)
		return [3]float64{base[0] + p[0], base[1] + p[1], base[2] + p[2]}
	}
	// Pommel sphere/cap.
	mfrgAddSphere(metal, local(0, 0.025, 0), 0.024, 10, 6)
	// Leather grip.
	mfrgAddCylinderBetween(leather, local(0, 0.045, 0), local(0, 0.22, 0), 0.016, 10)
	// Crossguard.
	mfrgAddBeamBetween(metal, local(-0.10, 0.23, 0), local(0.10, 0.23, 0), 0.022, 0.024)
	// Blade body (lower wide section + tapered tip).
	mfrgAddBeamBetween(metal, local(0, 0.24, 0), local(0, 0.24+bladeLen*0.78, 0), 0.044, 0.012)
	mfrgAddBeamBetween(metal, local(0, 0.24+bladeLen*0.76, 0), local(0, 0.24+bladeLen, 0), 0.024, 0.008)
}

func mfrgAddHorizontalSword(metal, leather *mfrgBucket, center [3]float64) {
	// Horizontal broadsword along X.
	mfrgAddSphere(metal, [3]float64{center[0] - 0.50, center[1], center[2]}, 0.025, 10, 6)
	mfrgAddCylinderBetween(leather, [3]float64{center[0] - 0.48, center[1], center[2]}, [3]float64{center[0] - 0.30, center[1], center[2]}, 0.016, 10)
	mfrgAddBox(metal, [3]float64{center[0] - 0.29, center[1], center[2]}, [3]float64{0.022, 0.19, 0.022})
	mfrgAddBox(metal, [3]float64{center[0] + 0.08, center[1], center[2]}, [3]float64{0.72, 0.042, 0.012})
	mfrgAddBoxRot(metal, [3]float64{center[0] + 0.47, center[1], center[2]}, [3]float64{0.10, 0.026, 0.010}, 0, 0, 0)
}

func mfrgAddLeaningSpear(wood, metal, leather *mfrgBucket, base [3]float64, totalLen, tiltX float64) {
	local := func(x, y, z float64) [3]float64 {
		p := mfrgRotateXYZ([3]float64{x, y, z}, tiltX, 0, 0)
		return [3]float64{base[0] + p[0], base[1] + p[1], base[2] + p[2]}
	}
	shaftTop := totalLen - 0.24
	mfrgAddCylinderBetween(wood, local(0, 0, 0), local(0, shaftTop, 0), 0.016, 10)
	// Grip wrap.
	mfrgAddCylinderBetween(leather, local(0, 0.55, 0), local(0, 0.78, 0), 0.019, 10)
	// Socket ferrule and spearhead blade.
	mfrgAddCylinderBetween(metal, local(0, shaftTop-0.04, 0), local(0, shaftTop+0.04, 0), 0.020, 10)
	mfrgAddBeamBetween(metal, local(0, shaftTop+0.03, 0), local(0, totalLen, 0), 0.038, 0.012)
}

func mfrgAddStretchedHide(leather, rope *mfrgBucket, halfW, botY, topY, botZ, topZ float64, rng *mfrgRNG) {
	// Grid of 6x6 quads with organic scalloped edges and subtle tension depth.
	const nx, ny = 6, 6
	thick := 0.010
	hideW := halfW - 0.13
	hideBotY := botY + 0.14
	hideTopY := topY - 0.14

	// Compute grid points in world space.
	var grid [ny + 1][nx + 1][3]float64
	for j := 0; j <= ny; j++ {
		v := float64(j) / float64(ny)
		y := hideBotY + v*(hideTopY-hideBotY)
		baseZ := botZ + (topZ-botZ)*((y-botY)/(topY-botY))
		// Slight hourglass pinch along sides for an animal hide silhouette.
		sideFactor := 1.0 - 0.14*math.Sin(v*math.Pi)
		for i := 0; i <= nx; i++ {
			u := float64(i) / float64(nx)
			sx := (u*2 - 1) * hideW * sideFactor
			// Gentle natural curve & tiny seed ripple.
			sag := -0.022 * math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
			jitter := (rng.Float64() - 0.5) * 0.004
			grid[j][i] = [3]float64{sx, y, baseZ + sag + jitter}
		}
	}

	// Emit front and back faces with outward normals.
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			u0, u1 := float64(i)/float64(nx), float64(i+1)/float64(nx)
			v0, v1 := float64(j)/float64(ny), float64(j+1)/float64(ny)
			a := grid[j][i]
			b := grid[j][i+1]
			c := grid[j+1][i+1]
			d := grid[j+1][i]

			// Front face (+Z side).
			af := [3]float64{a[0], a[1], a[2] + thick*0.5}
			bf := [3]float64{b[0], b[1], b[2] + thick*0.5}
			cf := [3]float64{c[0], c[1], c[2] + thick*0.5}
			df := [3]float64{d[0], d[1], d[2] + thick*0.5}
			fn := mfrgTriNormal(af, bf, cf)
			mfrgAddQuad(leather, af, bf, cf, df, fn, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})

			// Back face (-Z side, reversed winding).
			ab := [3]float64{a[0], a[1], a[2] - thick*0.5}
			bb := [3]float64{b[0], b[1], b[2] - thick*0.5}
			cb := [3]float64{c[0], c[1], c[2] - thick*0.5}
			db := [3]float64{d[0], d[1], d[2] - thick*0.5}
			bn := mfrgTriNormal(ab, db, cb)
			mfrgAddQuad(leather, ab, db, cb, bb, bn, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Lashings connecting hide corners and mid-edges to the outer wooden frame.
	// 4 corners.
	mfrgAddCylinderBetween(rope, grid[0][0], [3]float64{-halfW, botY, botZ}, 0.008, 6)
	mfrgAddCylinderBetween(rope, grid[0][nx], [3]float64{halfW, botY, botZ}, 0.008, 6)
	mfrgAddCylinderBetween(rope, grid[ny][0], [3]float64{-halfW, topY, topZ}, 0.008, 6)
	mfrgAddCylinderBetween(rope, grid[ny][nx], [3]float64{halfW, topY, topZ}, 0.008, 6)

	// Side ties along left and right poles.
	for _, j := range []int{2, 4} {
		v := float64(j) / float64(ny)
		y := hideBotY + v*(hideTopY-hideBotY)
		z := botZ + (topZ-botZ)*((y-botY)/(topY-botY))
		mfrgAddCylinderBetween(rope, grid[j][0], [3]float64{-halfW, y, z}, 0.007, 6)
		mfrgAddCylinderBetween(rope, grid[j][nx], [3]float64{halfW, y, z}, 0.007, 6)
	}
	// Top and bottom mid ties.
	for _, i := range []int{2, 4} {
		mfrgAddCylinderBetween(rope, grid[0][i], [3]float64{grid[0][i][0], botY, botZ}, 0.007, 6)
		mfrgAddCylinderBetween(rope, grid[ny][i], [3]float64{grid[ny][i][0], topY, topZ}, 0.007, 6)
	}
}

func mfrgAddPotionFlask(glass, emissive, stopper *mfrgBucket, base [3]float64, radius, height float64, withStopper bool) {
	// Round-bottomed glass body + glowing liquid core + slender neck + optional cork stopper.
	bulbY := base[1] + radius*0.95
	mfrgAddSphere(glass, [3]float64{base[0], bulbY, base[2]}, radius, 12, 8)
	mfrgAddSphere(emissive, [3]float64{base[0], bulbY - radius*0.12, base[2]}, radius*0.74, 10, 6)
	neckH := height - radius*1.6
	if neckH < 0.02 {
		neckH = 0.02
	}
	neckBaseY := bulbY + radius*0.72
	mfrgAddCylinderY(glass, [3]float64{base[0], neckBaseY, base[2]}, radius*0.36, radius*0.42, neckH, 10)
	if withStopper {
		mfrgAddCylinderY(stopper, [3]float64{base[0], neckBaseY + neckH*0.85, base[2]}, radius*0.30, radius*0.36, 0.018, 8)
	}
}

// ---------------------------------------------------------------------------
// Primitive geometry helpers
// ---------------------------------------------------------------------------

func mfrgAddTri(bk *mfrgBucket, a, b, c, n [3]float64, uva, uvb, uvc [2]float64) {
	nx, ny, nz := mfrgNormalize3(n[0], n[1], n[2])
	// Ensure winding matches the requested outward normal.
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

func mfrgAddQuad(bk *mfrgBucket, a, b, c, d, n [3]float64, uva, uvb, uvc, uvd [2]float64) {
	mfrgAddTri(bk, a, b, c, n, uva, uvb, uvc)
	mfrgAddTri(bk, a, c, d, n, uva, uvc, uvd)
}

func mfrgAddBox(bk *mfrgBucket, center, size [3]float64) {
	mfrgAddBoxRot(bk, center, size, 0, 0, 0)
}

func mfrgAddBoxRot(bk *mfrgBucket, center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		p := mfrgRotateXYZ(corners[i], rx, ry, rz)
		corners[i] = [3]float64{center[0] + p[0], center[1] + p[1], center[2] + p[2]}
	}

	faces := []struct {
		idx [4]int
		n   [3]float64
		u   float64
		v   float64
	}{
		{[4]int{4, 5, 6, 7}, [3]float64{0, 0, 1}, size[0], size[1]},
		{[4]int{1, 0, 3, 2}, [3]float64{0, 0, -1}, size[0], size[1]},
		{[4]int{5, 1, 2, 6}, [3]float64{1, 0, 0}, size[2], size[1]},
		{[4]int{0, 4, 7, 3}, [3]float64{-1, 0, 0}, size[2], size[1]},
		{[4]int{7, 6, 2, 3}, [3]float64{0, 1, 0}, size[0], size[2]},
		{[4]int{0, 1, 5, 4}, [3]float64{0, -1, 0}, size[0], size[2]},
	}

	for _, f := range faces {
		rn := mfrgRotateXYZ(f.n, rx, ry, rz)
		mfrgAddQuad(bk,
			corners[f.idx[0]], corners[f.idx[1]], corners[f.idx[2]], corners[f.idx[3]],
			rn,
			[2]float64{0, 0}, [2]float64{f.u, 0}, [2]float64{f.u, f.v}, [2]float64{0, f.v},
		)
	}
}

func mfrgAddBeamBetween(bk *mfrgBucket, p0, p1 [3]float64, width, depth float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mfrgNormalize3(
		ay*upZ-az*upY,
		az*upX-ax*upZ,
		ax*upY-ay*upX,
	)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	hw, hd := width*0.5, depth*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + su*hw*ux + sv*hd*vx,
			base[1] + su*hw*uy + sv*hd*vy,
			base[2] + su*hw*uz + sv*hd*vz,
		}
	}

	a0 := pt(p0, -1, -1)
	b0 := pt(p0, 1, -1)
	c0 := pt(p0, 1, 1)
	d0 := pt(p0, -1, 1)

	a1 := pt(p1, -1, -1)
	b1 := pt(p1, 1, -1)
	c1 := pt(p1, 1, 1)
	d1 := pt(p1, -1, 1)

	mfrgAddQuad(bk, a0, b0, b1, a1, [3]float64{-vx, -vy, -vz}, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, length}, [2]float64{0, length})
	mfrgAddQuad(bk, b0, c0, c1, b1, [3]float64{ux, uy, uz}, [2]float64{0, 0}, [2]float64{depth, 0}, [2]float64{depth, length}, [2]float64{0, length})
	mfrgAddQuad(bk, c0, d0, d1, c1, [3]float64{vx, vy, vz}, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, length}, [2]float64{0, length})
	mfrgAddQuad(bk, d0, a0, a1, d1, [3]float64{-ux, -uy, -uz}, [2]float64{0, 0}, [2]float64{depth, 0}, [2]float64{depth, length}, [2]float64{0, length})
	mfrgAddQuad(bk, a0, d0, c0, b0, [3]float64{-ax, -ay, -az}, [2]float64{0, 0}, [2]float64{0, depth}, [2]float64{width, depth}, [2]float64{width, 0})
	mfrgAddQuad(bk, a1, b1, c1, d1, [3]float64{ax, ay, az}, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, depth}, [2]float64{0, depth})
}

func mfrgAddCylinderY(bk *mfrgBucket, base [3]float64, rBot, rTop, height float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	cx, y0, cz := base[0], base[1], base[2]
	y1 := y0 + height

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		p00 := [3]float64{cx + c0*rBot, y0, cz + s0*rBot}
		p01 := [3]float64{cx + c1*rBot, y0, cz + s1*rBot}
		p10 := [3]float64{cx + c0*rTop, y1, cz + s0*rTop}
		p11 := [3]float64{cx + c1*rTop, y1, cz + s1*rTop}

		slope := (rBot - rTop) / math.Max(height, 1e-6)
		nx, ny, nz := mfrgNormalize3(cm, slope, sm)
		u0, u1 := float64(i)/float64(segs), float64(i+1)/float64(segs)
		mfrgAddQuad(bk, p00, p10, p11, p01, [3]float64{nx, ny, nz},
			[2]float64{u0, 0}, [2]float64{u0, height}, [2]float64{u1, height}, [2]float64{u1, 0})

		mfrgAddTri(bk, [3]float64{cx, y0, cz}, p00, p01, [3]float64{0, -1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		mfrgAddTri(bk, [3]float64{cx, y1, cz}, p11, p10, [3]float64{0, 1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
	}
}

func mfrgAddCylinderBetween(bk *mfrgBucket, p0, p1 [3]float64, r float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mfrgNormalize3(
		ay*upZ-az*upY,
		az*upX-ax*upZ,
		ax*upY-ay*upX,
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

		u0, u1 := float64(i)/float64(segs), float64(i+1)/float64(segs)
		mfrgAddQuad(bk, q00, q01, q11, q10, nm,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		mfrgAddTri(bk, p0, q01, q00, [3]float64{-ax, -ay, -az},
			[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mfrgAddTri(bk, p1, q10, q11, [3]float64{ax, ay, az},
			[2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

func mfrgAddRingY(bk *mfrgBucket, center [3]float64, rIn, rOut, height float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	cx, cy, cz := center[0], center[1], center[2]
	y0 := cy - height*0.5
	y1 := cy + height*0.5

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		o00 := [3]float64{cx + c0*rOut, y0, cz + s0*rOut}
		o01 := [3]float64{cx + c1*rOut, y0, cz + s1*rOut}
		o10 := [3]float64{cx + c0*rOut, y1, cz + s0*rOut}
		o11 := [3]float64{cx + c1*rOut, y1, cz + s1*rOut}

		i00 := [3]float64{cx + c0*rIn, y0, cz + s0*rIn}
		i01 := [3]float64{cx + c1*rIn, y0, cz + s1*rIn}
		i10 := [3]float64{cx + c0*rIn, y1, cz + s0*rIn}
		i11 := [3]float64{cx + c1*rIn, y1, cz + s1*rIn}

		u0, u1 := float64(i)/float64(segs), float64(i+1)/float64(segs)
		mfrgAddQuad(bk, o00, o10, o11, o01, [3]float64{cm, 0, sm}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		mfrgAddQuad(bk, i01, i11, i10, i00, [3]float64{-cm, 0, -sm}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1}, [2]float64{u0, 0})
		mfrgAddQuad(bk, i10, i11, o11, o10, [3]float64{0, 1, 0}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mfrgAddQuad(bk, o00, o01, i01, i00, [3]float64{0, -1, 0}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
}

func mfrgAddSphere(bk *mfrgBucket, center [3]float64, r float64, segs, rings int) {
	cx, cy, cz := center[0], center[1], center[2]
	pt := func(lat, lon float64) [3]float64 {
		cl, sl := math.Cos(lat), math.Sin(lat)
		return [3]float64{cx + r*cl*math.Cos(lon), cy + r*sl, cz + r*cl*math.Sin(lon)}
	}
	for j := 0; j < rings; j++ {
		lat0 := -math.Pi/2 + math.Pi*float64(j)/float64(rings)
		lat1 := -math.Pi/2 + math.Pi*float64(j+1)/float64(rings)
		v0 := float64(j) / float64(rings)
		v1 := float64(j+1) / float64(rings)
		for i := 0; i < segs; i++ {
			lon0 := 2 * math.Pi * float64(i) / float64(segs)
			lon1 := 2 * math.Pi * float64(i+1) / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			p00 := pt(lat0, lon0)
			p01 := pt(lat0, lon1)
			p10 := pt(lat1, lon0)
			p11 := pt(lat1, lon1)
			midLat := 0.5 * (lat0 + lat1)
			midLon := 0.5 * (lon0 + lon1)
			n := [3]float64{math.Cos(midLat) * math.Cos(midLon), math.Sin(midLat), math.Cos(midLat) * math.Sin(midLon)}
			if j > 0 {
				mfrgAddTri(bk, p00, p10, p01, n, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v0})
			}
			if j < rings-1 {
				mfrgAddTri(bk, p01, p10, p11, n, [2]float64{u1, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mfrgTriNormal(a, b, c [3]float64) [3]float64 {
	e1x, e1y, e1z := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	e2x, e2y, e2z := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	nx, ny, nz := mfrgNormalize3(
		e1y*e2z-e1z*e2y,
		e1z*e2x-e1x*e2z,
		e1x*e2y-e1y*e2x,
	)
	return [3]float64{nx, ny, nz}
}

func mfrgSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func mfrgRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func mfrgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfrgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfrgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfrgCleanZero(v[0]), mfrgCleanZero(v[1]), mfrgCleanZero(v[2])}
}

func mfrgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

type mfrgRNG struct {
	state uint64
}

func mfrgNewRNG(seed int64) *mfrgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrgRNG{state: s}
}

func (r *mfrgRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrgRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mfrgParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mfrgSRGBToLinear(float64(r) / 255.0),
		mfrgSRGBToLinear(float64(g) / 255.0),
		mfrgSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfrgSRGBToLinear(c float64) float64 {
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

func mfrgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshforge-*.tmp")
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
