package scene

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported procedural urban street furniture pieces for BuildStreet.
const (
	StreetPieceStreetlight    = "streetlight"
	StreetPieceTrafficLight   = "traffic-light"
	StreetPieceFireHydrant    = "fire-hydrant"
	StreetPieceBench          = "bench"
	StreetPieceTrashBin       = "trash-bin"
	StreetPieceBusStop        = "bus-stop"
	StreetPieceMailbox        = "mailbox"
	StreetPieceBollard        = "bollard"
	StreetPieceVendingMachine = "vending-machine"
	StreetPiecePhoneBooth     = "phone-booth"
)

// Supported visual themes for BuildStreet.
const (
	StreetThemeModern     = "modern"
	StreetThemeVintage    = "vintage"
	StreetThemeCyberpunk  = "cyberpunk"
	StreetThemeIndustrial = "industrial"
)

// Default parameters for procedural urban street furniture generation.
const (
	DefaultStreetPiece = StreetPieceStreetlight
	DefaultStreetTheme = StreetThemeModern
	DefaultStreetLit   = true
	DefaultStreetScale = 1.0
	DefaultStreetSeed  = int64(1)
)

// StreetPieces returns all 10 supported urban street furniture piece names in canonical order.
func StreetPieces() []string {
	return []string{
		StreetPieceStreetlight,
		StreetPieceTrafficLight,
		StreetPieceFireHydrant,
		StreetPieceBench,
		StreetPieceTrashBin,
		StreetPieceBusStop,
		StreetPieceMailbox,
		StreetPieceBollard,
		StreetPieceVendingMachine,
		StreetPiecePhoneBooth,
	}
}

// StreetThemes returns all 4 supported urban street themes in canonical order.
func StreetThemes() []string {
	return []string{
		StreetThemeModern,
		StreetThemeVintage,
		StreetThemeCyberpunk,
		StreetThemeIndustrial,
	}
}

// StreetSpec configures procedural urban street furniture and city prop generation.
// All pieces are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type StreetSpec struct {
	Piece string  `json:"piece"`
	Theme string  `json:"theme,omitempty"`
	Lit   *bool   `json:"lit,omitempty"`
	Scale float64 `json:"scale,omitempty"`
	Seed  int64   `json:"seed,omitempty"`
}

// StreetStats summarizes a generated procedural street furniture piece.
type StreetStats struct {
	Piece       string   `json:"piece"`
	Theme       string   `json:"theme"`
	Lit         bool     `json:"lit"`
	Scale       float64  `json:"scale"`
	Seed        int64    `json:"seed"`
	Vertices    int      `json:"vertices"`
	Triangles   int      `json:"triangles"`
	Materials   []string `json:"materials"`
	Sockets     []string `json:"sockets,omitempty"`
	Bounds      Box      `json:"bounds"`
	HasTangents bool     `json:"hasTangents"`
}

type streetMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type streetThemePalette struct {
	metal       streetMatDef
	accent      streetMatDef
	paint       streetMatDef
	wood        streetMatDef
	concrete    streetMatDef
	glass       streetMatDef
	emissive    streetMatDef
	emissiveAlt streetMatDef
}

type resolvedStreetSpec struct {
	piece   string
	theme   string
	lit     bool
	scale   float64
	seed    int64
	palette streetThemePalette
}

func streetColorAlpha(hex string, alpha float32) math3d.Vec4 {
	c := furnColor(hex)
	c.W = alpha
	return c
}

func resolveStreetPalette(theme, piece string, lit bool) (streetThemePalette, bool) {
	em := func(hex string, strength float32) math3d.Vec3 {
		if !lit {
			return math3d.Vec3{}
		}
		return furnEmissive(hex, strength)
	}
	litBase := func(litHex, unlitHex string) math3d.Vec4 {
		if lit {
			return furnColor(litHex)
		}
		return furnColor(unlitHex)
	}

	var pal streetThemePalette
	switch theme {
	case StreetThemeModern:
		pal = streetThemePalette{
			metal:       streetMatDef{color: furnColor("#3b434d"), roughness: 0.34, metallic: 0.84},
			accent:      streetMatDef{color: furnColor("#2660a4"), roughness: 0.38, metallic: 0.28},
			paint:       streetMatDef{color: furnColor("#c42828"), roughness: 0.40, metallic: 0.16},
			wood:        streetMatDef{color: furnColor("#9a693d"), roughness: 0.56, metallic: 0.0},
			concrete:    streetMatDef{color: furnColor("#8d9399"), roughness: 0.86, metallic: 0.0},
			glass:       streetMatDef{color: streetColorAlpha("#8ab8cc", 0.36), roughness: 0.08, metallic: 0.12, alphaMode: render3d.AlphaBlend, doubleSided: true},
			emissive:    streetMatDef{color: litBase("#fff5df", "#9ea4aa"), roughness: 0.14, metallic: 0.0, emissive: em("#fff5df", 2.8)},
			emissiveAlt: streetMatDef{color: litBase("#38c6ff", "#3b5664"), roughness: 0.16, metallic: 0.0, emissive: em("#38c6ff", 2.2)},
		}
	case StreetThemeVintage:
		pal = streetThemePalette{
			metal:       streetMatDef{color: furnColor("#242c28"), roughness: 0.52, metallic: 0.78},
			accent:      streetMatDef{color: furnColor("#9e7d3b"), roughness: 0.40, metallic: 0.72},
			paint:       streetMatDef{color: furnColor("#942020"), roughness: 0.44, metallic: 0.14},
			wood:        streetMatDef{color: furnColor("#5c3a21"), roughness: 0.78, metallic: 0.0},
			concrete:    streetMatDef{color: furnColor("#a69f90"), roughness: 0.90, metallic: 0.0},
			glass:       streetMatDef{color: streetColorAlpha("#b8c6b8", 0.40), roughness: 0.14, metallic: 0.08, alphaMode: render3d.AlphaBlend, doubleSided: true},
			emissive:    streetMatDef{color: litBase("#ffb347", "#8a7860"), roughness: 0.18, metallic: 0.0, emissive: em("#ffb347", 2.8)},
			emissiveAlt: streetMatDef{color: litBase("#ffd278", "#7d6f56"), roughness: 0.18, metallic: 0.0, emissive: em("#ffd278", 2.0)},
		}
	case StreetThemeCyberpunk:
		pal = streetThemePalette{
			metal:       streetMatDef{color: furnColor("#1a1f28"), roughness: 0.30, metallic: 0.88},
			accent:      streetMatDef{color: furnColor("#322245"), roughness: 0.36, metallic: 0.64},
			paint:       streetMatDef{color: furnColor("#b01e4a"), roughness: 0.34, metallic: 0.42},
			wood:        streetMatDef{color: furnColor("#28313d"), roughness: 0.46, metallic: 0.36},
			concrete:    streetMatDef{color: furnColor("#363c46"), roughness: 0.78, metallic: 0.05},
			glass:       streetMatDef{color: streetColorAlpha("#28b8d8", 0.38), roughness: 0.06, metallic: 0.18, alphaMode: render3d.AlphaBlend, doubleSided: true},
			emissive:    streetMatDef{color: litBase("#18f0ff", "#2c4c54"), roughness: 0.12, metallic: 0.0, emissive: em("#18f0ff", 3.4)},
			emissiveAlt: streetMatDef{color: litBase("#ff2299", "#52283e"), roughness: 0.12, metallic: 0.0, emissive: em("#ff2299", 3.2)},
		}
	case StreetThemeIndustrial:
		pal = streetThemePalette{
			metal:       streetMatDef{color: furnColor("#5a6168"), roughness: 0.50, metallic: 0.84},
			accent:      streetMatDef{color: furnColor("#d49b1a"), roughness: 0.54, metallic: 0.12},
			paint:       streetMatDef{color: furnColor("#c98818"), roughness: 0.52, metallic: 0.16},
			wood:        streetMatDef{color: furnColor("#785c3f"), roughness: 0.84, metallic: 0.0},
			concrete:    streetMatDef{color: furnColor("#777a78"), roughness: 0.92, metallic: 0.0},
			glass:       streetMatDef{color: streetColorAlpha("#8b9ca0", 0.44), roughness: 0.22, metallic: 0.08, alphaMode: render3d.AlphaBlend, doubleSided: true},
			emissive:    streetMatDef{color: litBase("#ff9824", "#7a6650"), roughness: 0.18, metallic: 0.0, emissive: em("#ff9824", 2.9)},
			emissiveAlt: streetMatDef{color: litBase("#ff5a18", "#6e4a3a"), roughness: 0.18, metallic: 0.0, emissive: em("#ff5a18", 2.4)},
		}
	default:
		return streetThemePalette{}, false
	}

	// Piece-specific authentic enamel tweaks.
	if piece == StreetPieceMailbox && theme == StreetThemeModern {
		pal.paint = streetMatDef{color: furnColor("#1d4e89"), roughness: 0.38, metallic: 0.22}
	}
	return pal, true
}

func resolveStreetSpec(spec StreetSpec) (resolvedStreetSpec, error) {
	piece := strings.ToLower(strings.TrimSpace(spec.Piece))
	if piece == "" {
		piece = DefaultStreetPiece
	}
	validPiece := false
	for _, p := range StreetPieces() {
		if piece == p {
			validPiece = true
			break
		}
	}
	if !validPiece {
		return resolvedStreetSpec{}, fmt.Errorf("scene: unsupported street piece %q (want one of: %s)", spec.Piece, strings.Join(StreetPieces(), ", "))
	}

	theme := strings.ToLower(strings.TrimSpace(spec.Theme))
	if theme == "" {
		theme = DefaultStreetTheme
	}
	lit := DefaultStreetLit
	if spec.Lit != nil {
		lit = *spec.Lit
	}
	palette, ok := resolveStreetPalette(theme, piece, lit)
	if !ok {
		return resolvedStreetSpec{}, fmt.Errorf("scene: unsupported street theme %q (want one of: %s)", spec.Theme, strings.Join(StreetThemes(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultStreetScale
	}
	if !isPositiveFinite(scale) {
		return resolvedStreetSpec{}, fmt.Errorf("scene: street scale must be positive, got %v", spec.Scale)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultStreetSeed
	}

	return resolvedStreetSpec{
		piece:   piece,
		theme:   theme,
		lit:     lit,
		scale:   scale,
		seed:    seed,
		palette: palette,
	}, nil
}

// streetMeshBuilder extends furnitureMeshBuilder with horizontal cylinders,
// domes, and half-cylinder visor hoods for urban street hardware.
type streetMeshBuilder struct {
	furnitureMeshBuilder
}

// addHorizontalCylinderX emits a closed cylinder aligned along X from x0 to x1,
// centered at (cy, cz) with radius r.
func (b *streetMeshBuilder) addHorizontalCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if x1 <= x0+1e-9 || r <= 1e-9 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		y0, z0 := cy+r*math.Cos(a0), cz+r*math.Sin(a0)
		y1, z1 := cy+r*math.Cos(a1), cz+r*math.Sin(a1)
		n := [3]float64{0, math.Cos(am), math.Sin(am)}
		b.addQuad(
			[3]float64{x0, y0, z0},
			[3]float64{x1, y0, z0},
			[3]float64{x1, y1, z1},
			[3]float64{x0, y1, z1},
			n,
		)
		// End caps.
		c0 := [3]float64{x0, cy, cz}
		c1 := [3]float64{x1, cy, cz}
		b.addQuad(c0, c0, [3]float64{x0, y1, z1}, [3]float64{x0, y0, z0}, [3]float64{-1, 0, 0})
		b.addQuad(c1, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z1}, c1, [3]float64{1, 0, 0})
	}
}

// addHorizontalCylinderZ emits a closed cylinder aligned along Z from z0 to z1,
// centered at (cx, cy) with radius r.
func (b *streetMeshBuilder) addHorizontalCylinderZ(cx, cy, z0, z1, r float64, segs int) {
	if z1 <= z0+1e-9 || r <= 1e-9 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		x0, y0 := cx+r*math.Cos(a0), cy+r*math.Sin(a0)
		x1, y1 := cx+r*math.Cos(a1), cy+r*math.Sin(a1)
		n := [3]float64{math.Cos(am), math.Sin(am), 0}
		b.addQuad(
			[3]float64{x0, y0, z0},
			[3]float64{x1, y1, z0},
			[3]float64{x1, y1, z1},
			[3]float64{x0, y0, z1},
			n,
		)
		c0 := [3]float64{cx, cy, z0}
		c1 := [3]float64{cx, cy, z1}
		b.addQuad(c0, c0, [3]float64{x1, y1, z0}, [3]float64{x0, y0, z0}, [3]float64{0, 0, -1})
		b.addQuad(c1, [3]float64{x0, y0, z1}, [3]float64{x1, y1, z1}, c1, [3]float64{0, 0, 1})
	}
}

// addDome emits an ellipsoidal dome cap rising from yBase to yBase+height with base radius r.
func (b *streetMeshBuilder) addDome(cx, cz, yBase, r, height float64, segs, rings int) {
	if r <= 1e-9 || height <= 1e-9 || segs < 3 || rings < 2 {
		return
	}
	profile := make([]latheRing, 0, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		ang := t * (math.Pi * 0.5)
		rr := r * math.Cos(ang)
		if i == rings && rr < 1e-4 {
			rr = 1e-4
		}
		profile = append(profile, latheRing{
			y: yBase + height*math.Sin(ang),
			r: rr,
		})
	}
	b.addLatheAt(cx, cz, profile, segs, true, true)
}

// addVisorHoodZ emits an upper semicircular visor hood projecting along +Z from z0 to z1.
func (b *streetMeshBuilder) addVisorHoodZ(cx, cy, z0, z1, rOuter, rInner float64, segs int) {
	if z1 <= z0+1e-9 || rOuter <= rInner+1e-9 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		// Taper front visor lip downward slightly for authentic signal hood profile.
		zFront0 := z1 - (z1-z0)*0.32*(1.0-math.Sin(a0))
		zFront1 := z1 - (z1-z0)*0.32*(1.0-math.Sin(a1))

		ox0, oy0 := cx+rOuter*math.Cos(a0), cy+rOuter*math.Sin(a0)
		ox1, oy1 := cx+rOuter*math.Cos(a1), cy+rOuter*math.Sin(a1)
		ix0, iy0 := cx+rInner*math.Cos(a0), cy+rInner*math.Sin(a0)
		ix1, iy1 := cx+rInner*math.Cos(a1), cy+rInner*math.Sin(a1)

		nOut := [3]float64{math.Cos(am), math.Sin(am), 0}
		nIn := [3]float64{-math.Cos(am), -math.Sin(am), 0}

		// Outer shell.
		b.addQuad([3]float64{ox0, oy0, z0}, [3]float64{ox1, oy1, z0}, [3]float64{ox1, oy1, zFront1}, [3]float64{ox0, oy0, zFront0}, nOut)
		// Inner shell.
		b.addQuad([3]float64{ix1, iy1, z0}, [3]float64{ix0, iy0, z0}, [3]float64{ix0, iy0, zFront0}, [3]float64{ix1, iy1, zFront1}, nIn)
		// Front rim.
		b.addQuad([3]float64{ix0, iy0, zFront0}, [3]float64{ox0, oy0, zFront0}, [3]float64{ox1, oy1, zFront1}, [3]float64{ix1, iy1, zFront1}, [3]float64{0, 0, 1})
		// Back rim.
		b.addQuad([3]float64{ox0, oy0, z0}, [3]float64{ix0, iy0, z0}, [3]float64{ix1, iy1, z0}, [3]float64{ox1, oy1, z0}, [3]float64{0, 0, -1})
	}
}

type streetSocketDef struct {
	name string
	pos  [3]float64
}

type streetBuilders struct {
	metal       streetMeshBuilder
	accent      streetMeshBuilder
	paint       streetMeshBuilder
	wood        streetMeshBuilder
	concrete    streetMeshBuilder
	glass       streetMeshBuilder
	emissive    streetMeshBuilder
	emissiveAlt streetMeshBuilder
	signalRed   streetMeshBuilder
	signalAmber streetMeshBuilder
	signalGreen streetMeshBuilder
	productA    streetMeshBuilder
	productB    streetMeshBuilder
	productC    streetMeshBuilder
	sockets     []streetSocketDef
}

// BuildStreet generates a deterministic, ground-aligned (Y=0, facing +Z) urban street
// furniture or city prop with theme-specific silhouette, PBR material slots, world-scale
// UVs, unit normals, glTF tangents, and optional attachment sockets (e.g. socket_light).
func BuildStreet(spec StreetSpec) (*Scene, StreetStats, error) {
	norm, err := resolveStreetSpec(spec)
	if err != nil {
		return nil, StreetStats{}, err
	}

	rng := newPropRNG(norm.seed)
	var sb streetBuilders

	switch norm.piece {
	case StreetPieceStreetlight:
		buildStreetLight(&sb, norm.theme, norm.scale, rng)
	case StreetPieceTrafficLight:
		buildStreetTrafficLight(&sb, norm.theme, norm.scale, rng)
	case StreetPieceFireHydrant:
		buildStreetFireHydrant(&sb, norm.theme, norm.scale, rng)
	case StreetPieceBench:
		buildStreetBench(&sb, norm.theme, norm.scale, rng)
	case StreetPieceTrashBin:
		buildStreetTrashBin(&sb, norm.theme, norm.scale, rng)
	case StreetPieceBusStop:
		buildStreetBusStop(&sb, norm.theme, norm.scale, rng)
	case StreetPieceMailbox:
		buildStreetMailbox(&sb, norm.theme, norm.scale, rng)
	case StreetPieceBollard:
		buildStreetBollard(&sb, norm.theme, norm.scale, rng)
	case StreetPieceVendingMachine:
		buildStreetVendingMachine(&sb, norm.theme, norm.scale, rng)
	case StreetPiecePhoneBooth:
		buildStreetPhoneBooth(&sb, norm.theme, norm.scale, rng)
	}

	sigEm := func(hex string) math3d.Vec3 {
		if !norm.lit {
			return math3d.Vec3{}
		}
		return furnEmissive(hex, 3.0)
	}
	sigCol := func(litHex, dimHex string) math3d.Vec4 {
		if norm.lit {
			return furnColor(litHex)
		}
		return furnColor(dimHex)
	}

	type slotSpec struct {
		name    string
		builder *streetMeshBuilder
		mat     streetMatDef
	}
	pal := norm.palette
	slots := []slotSpec{
		{name: "metal", builder: &sb.metal, mat: pal.metal},
		{name: "accent", builder: &sb.accent, mat: pal.accent},
		{name: "paint", builder: &sb.paint, mat: pal.paint},
		{name: "wood", builder: &sb.wood, mat: pal.wood},
		{name: "concrete", builder: &sb.concrete, mat: pal.concrete},
		{name: "glass", builder: &sb.glass, mat: pal.glass},
		{name: "emissive", builder: &sb.emissive, mat: pal.emissive},
		{name: "emissive_alt", builder: &sb.emissiveAlt, mat: pal.emissiveAlt},
		{name: "signal_red", builder: &sb.signalRed, mat: streetMatDef{color: sigCol("#ff2a2a", "#4f1818"), roughness: 0.14, metallic: 0.0, emissive: sigEm("#ff2a2a")}},
		{name: "signal_amber", builder: &sb.signalAmber, mat: streetMatDef{color: sigCol("#ffaa18", "#543c16"), roughness: 0.14, metallic: 0.0, emissive: sigEm("#ffaa18")}},
		{name: "signal_green", builder: &sb.signalGreen, mat: streetMatDef{color: sigCol("#18e860", "#164828"), roughness: 0.14, metallic: 0.0, emissive: sigEm("#18e860")}},
		{name: "product_a", builder: &sb.productA, mat: streetMatDef{color: furnColor("#d63232"), roughness: 0.30, metallic: 0.35}},
		{name: "product_b", builder: &sb.productB, mat: streetMatDef{color: furnColor("#2882d6"), roughness: 0.30, metallic: 0.35}},
		{name: "product_c", builder: &sb.productC, mat: streetMatDef{color: furnColor("#38b858"), roughness: 0.32, metallic: 0.25}},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		}
		if err := regeneratePartTangents(&mesh); err != nil {
			return nil, StreetStats{}, fmt.Errorf("scene: street %s %s tangents: %w", norm.piece, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.mat.color,
			Roughness:   sl.mat.roughness,
			Metallic:    sl.mat.metallic,
			Emissive:    sl.mat.emissive,
			AlphaMode:   sl.mat.alphaMode,
			DoubleSided: sl.mat.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, StreetStats{}, fmt.Errorf("scene: street %q (%s) produced no geometry", norm.piece, norm.theme)
	}

	nodeName := "street_" + strings.ReplaceAll(norm.piece, "-", "_") + "_" + norm.theme
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, StreetStats{}, err
	}

	objects := map[string]*scene3d.Node{nodeName: meshNode}
	var socketNames []string
	for _, sd := range sb.sockets {
		sn := scene3d.NewNode(sd.name)
		sn.SetPosition(math3d.Vec3{
			X: float32(sd.pos[0]),
			Y: float32(sd.pos[1]),
			Z: float32(sd.pos[2]),
		})
		if err := meshNode.AddChild(sn); err != nil {
			return nil, StreetStats{}, err
		}
		objects[sd.name] = sn
		socketNames = append(socketNames, sd.name)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: objects,
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := StreetStats{
		Piece:       norm.piece,
		Theme:       norm.theme,
		Lit:         norm.lit,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Sockets:     socketNames,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// ExportStreetGLB encodes a generated street prop to GLB, preserving any empty
// attachment socket nodes (such as socket_light on streetlights) in the glTF node tree.
func ExportStreetGLB(sc *Scene, stats StreetStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil street scene")
	}
	glb, report, err := ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, report, err
	}
	if len(stats.Sockets) == 0 || len(sc.Built.Drawables) == 0 {
		return glb, report, nil
	}
	parentName := sc.Built.Drawables[0].Object
	sockInfos := make([]TurretSocketInfo, 0, len(stats.Sockets))
	for _, name := range stats.Sockets {
		sn, ok := sc.Built.Objects[name]
		if !ok {
			continue
		}
		p := sn.Local.Pos
		sockInfos = append(sockInfos, TurretSocketInfo{
			Name:          name,
			Parent:        parentName,
			LocalPosition: [3]float64{float64(p.X), float64(p.Y), float64(p.Z)},
		})
	}
	if len(sockInfos) == 0 {
		return glb, report, nil
	}
	patched, added, err := injectTurretSocketNodes(glb, sockInfos)
	if err != nil {
		return nil, report, err
	}
	report.Nodes += added
	return patched, report, nil
}

// buildStreetLight builds a ~4.8m streetlamp with tapered pole, cantilevered arm,
// lantern housing, glowing emissive diffuser, and a socket_light attachment node.
func buildStreetLight(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	h := rng.rangeF(4.65, 4.95) * s
	armReach := rng.rangeF(1.10, 1.30) * s
	var lightPos [3]float64

	switch theme {
	case StreetThemeVintage:
		// Ornate cast-iron plinth & fluted tapered column with scrolled bracket and hexagonal lantern.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: 0.24 * s},
			{y: 0.14 * s, r: 0.22 * s},
			{y: 0.24 * s, r: 0.17 * s},
			{y: 0.78 * s, r: 0.14 * s},
			{y: 0.90 * s, r: 0.16 * s},
			{y: 1.00 * s, r: 0.105 * s},
			{y: h - 0.55*s, r: 0.068 * s},
			{y: h - 0.42*s, r: 0.095 * s},
			{y: h - 0.35*s, r: 0.062 * s},
			{y: h, r: 0.045 * s},
		}, 12, true, true)
		// Finial spire atop pole.
		sb.accent.addLathe([]latheRing{
			{y: h, r: 0.065 * s},
			{y: h + 0.10*s, r: 0.045 * s},
			{y: h + 0.26*s, r: 0.008 * s},
		}, 10, true, true)

		// Cantilevered bracket arm + diagonal scroll brace toward +Z.
		armY := h - 0.26*s
		sb.metal.addBox(-0.024*s, 0.024*s, armY-0.024*s, armY+0.024*s, 0, armReach)
		// Angled scroll strut beneath arm.
		sb.metal.addOrientedBox(
			[3]float64{0, armY - 0.28*s, armReach * 0.42},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.85, -0.52},
			[3]float64{0, 0.52, 0.85},
			0.028*s, 0.030*s, armReach*0.88,
		)
		// Decorative brass collar & scroll ring.
		sb.accent.addTorus([3]float64{0, armY - 0.16*s, armReach * 0.26}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.12*s, 0.015*s, 14, 8)

		// Hanging hexagonal lantern at arm tip.
		lz := armReach - 0.06*s
		lanTop := armY - 0.08*s
		lanBot := lanTop - 0.46*s
		sb.metal.addCylinder(0, lz, lanTop, armY, 0.016*s, 8)
		sb.metal.addLatheAt(0, lz, []latheRing{
			{y: lanTop - 0.10*s, r: 0.24 * s},
			{y: lanTop + 0.02*s, r: 0.09 * s},
			{y: lanTop + 0.08*s, r: 0.02 * s},
		}, 6, true, true)
		sb.metal.addLatheAt(0, lz, []latheRing{
			{y: lanBot - 0.05*s, r: 0.05 * s},
			{y: lanBot, r: 0.14 * s},
			{y: lanBot + 0.05*s, r: 0.17 * s},
		}, 6, true, true)
		// Glowing lantern glass core.
		sb.emissive.addLatheAt(0, lz, []latheRing{
			{y: lanBot + 0.05*s, r: 0.125 * s},
			{y: lanTop - 0.10*s, r: 0.185 * s},
		}, 6, true, true)
		// Six corner ribs.
		for i := range 6 {
			ang := float64(i) * math.Pi / 3.0
			rx := 0.165 * s * math.Cos(ang)
			rz := lz + 0.165*s*math.Sin(ang)
			sb.metal.addCylinder(rx, rz, lanBot+0.04*s, lanTop-0.09*s, 0.011*s, 6)
		}
		lightPos = [3]float64{0, 0.5 * (lanBot + lanTop), lz}

	case StreetThemeCyberpunk:
		// Octagonal armored pylon with neon vertical accent channel and angled twin-boom emitter.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: 0.22 * s},
			{y: 0.35 * s, r: 0.18 * s},
			{y: 0.45 * s, r: 0.12 * s},
			{y: h - 0.30*s, r: 0.08 * s},
			{y: h, r: 0.095 * s},
		}, 8, true, true)
		// Neon vertical strips on front and back of mast.
		sb.emissiveAlt.addBox(-0.018*s, 0.018*s, 0.50*s, h-0.45*s, 0.085*s, 0.105*s)
		sb.emissiveAlt.addBox(-0.018*s, 0.018*s, 0.50*s, h-0.45*s, -0.105*s, -0.085*s)
		// Twin angled cantilevered struts toward +Z.
		for _, sx := range []float64{-0.065 * s, 0.065 * s} {
			sb.accent.addOrientedBox(
				[3]float64{sx, h - 0.12*s, armReach * 0.48},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.96, -0.28},
				[3]float64{0, 0.28, 0.96},
				0.032*s, 0.065*s, armReach*1.04,
			)
		}
		// Sleek wedge LED emitter housing.
		headY := h + 0.04*s
		sb.metal.addBeveledBox(-0.18*s, 0.18*s, headY-0.05*s, headY+0.07*s, armReach*0.72, armReach+0.26*s, 0.02*s)
		sb.emissive.addBox(-0.14*s, 0.14*s, headY-0.068*s, headY-0.045*s, armReach*0.76, armReach+0.22*s)
		// Neon side trim bars on luminaire.
		sb.emissiveAlt.addBox(-0.19*s, -0.175*s, headY-0.02*s, headY+0.02*s, armReach*0.78, armReach+0.20*s)
		sb.emissiveAlt.addBox(0.175*s, 0.19*s, headY-0.02*s, headY+0.02*s, armReach*0.78, armReach+0.20*s)
		lightPos = [3]float64{0, headY - 0.08*s, armReach * 0.96}

	case StreetThemeIndustrial:
		// Heavy bolted base plate, tubular galvanized mast, gusseted truss arm, caged floodlight.
		sb.concrete.addBox(-0.26*s, 0.26*s, 0, 0.14*s, -0.26*s, 0.26*s)
		sb.metal.addBox(-0.20*s, 0.20*s, 0.14*s, 0.18*s, -0.20*s, 0.20*s)
		sb.metal.addLathe([]latheRing{
			{y: 0.18 * s, r: 0.11 * s},
			{y: h * 0.5, r: 0.092 * s},
			{y: h, r: 0.074 * s},
		}, 12, true, true)
		// Hazard collar near base.
		sb.accent.addCylinder(0, 0, 0.50*s, 0.85*s, 0.112*s, 12)
		// Upper truss boom toward +Z.
		sb.metal.addHorizontalCylinderZ(0, h-0.08*s, 0, armReach, 0.036*s, 10)
		sb.metal.addOrientedBox(
			[3]float64{0, h - 0.34*s, armReach * 0.45},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.88, -0.47},
			[3]float64{0, 0.47, 0.88},
			0.042*s, 0.042*s, armReach*0.95,
		)
		// Heavy industrial flood lamp hood + glowing diffuser.
		lz := armReach - 0.04*s
		hoodY := h - 0.16*s
		sb.metal.addLatheAt(0, lz, []latheRing{
			{y: hoodY - 0.12*s, r: 0.26 * s},
			{y: hoodY + 0.02*s, r: 0.18 * s},
			{y: hoodY + 0.08*s, r: 0.08 * s},
		}, 12, true, true)
		sb.emissive.addCylinder(0, lz, hoodY-0.14*s, hoodY-0.11*s, 0.22*s, 12)
		lightPos = [3]float64{0, hoodY - 0.16*s, lz}

	default: // modern
		// Tapered cylindrical pole with clean flanged base, graceful upward-swept boom arm, flat cobra-head LED housing.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: 0.19 * s},
			{y: 0.06 * s, r: 0.185 * s},
			{y: 0.16 * s, r: 0.115 * s},
			{y: h - 0.40*s, r: 0.062 * s},
			{y: h, r: 0.056 * s},
		}, 16, true, true)
		// Access panel plate on lower pole.
		sb.accent.addBox(-0.045*s, 0.045*s, 0.55*s, 0.92*s, 0.095*s, 0.115*s)
		// Swept cantilevered arm toward +Z.
		sb.metal.addOrientedBox(
			[3]float64{0, h - 0.06*s, armReach * 0.46},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.985, -0.17},
			[3]float64{0, 0.17, 0.985},
			0.055*s, 0.052*s, armReach*0.98,
		)
		// Cobra-head LED luminaire housing + glowing bottom diffuser panel.
		headY := h + 0.02*s
		sb.metal.addBeveledBox(-0.15*s, 0.15*s, headY-0.045*s, headY+0.045*s, armReach*0.74, armReach+0.28*s, 0.018*s)
		sb.emissive.addBox(-0.115*s, 0.115*s, headY-0.060*s, headY-0.042*s, armReach*0.80, armReach+0.22*s)
		lightPos = [3]float64{0, headY - 0.07*s, armReach * 0.98}
	}

	sb.sockets = append(sb.sockets, streetSocketDef{name: "socket_light", pos: lightPos})
}

// buildStreetTrafficLight builds a ~4.6m cantilevered street traffic signal mast
// with a hooded 3-signal head (red, amber, green lenses facing +Z).
func buildStreetTrafficLight(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	h := rng.rangeF(4.45, 4.75) * s
	mastX := -0.75 * s
	armY := h - 0.32*s

	// Ground-aligned mast base and vertical column at x = mastX.
	if theme == StreetThemeVintage {
		sb.metal.addLatheAt(mastX, 0, []latheRing{
			{y: 0, r: 0.24 * s},
			{y: 0.16 * s, r: 0.21 * s},
			{y: 0.65 * s, r: 0.14 * s},
			{y: 0.78 * s, r: 0.155 * s},
			{y: 0.88 * s, r: 0.105 * s},
			{y: h, r: 0.072 * s},
		}, 12, true, true)
		sb.accent.addLatheAt(mastX, 0, []latheRing{
			{y: h, r: 0.08 * s},
			{y: h + 0.18*s, r: 0.012 * s},
		}, 10, true, true)
	} else {
		sb.concrete.addLatheAt(mastX, 0, []latheRing{
			{y: 0, r: 0.24 * s},
			{y: 0.12 * s, r: 0.22 * s},
		}, 12, true, true)
		sb.metal.addLatheAt(mastX, 0, []latheRing{
			{y: 0.12 * s, r: 0.13 * s},
			{y: h, r: 0.082 * s},
		}, 14, true, true)
	}

	// Pedestrian control box mounted on lower mast.
	sb.metal.addBox(mastX-0.09*s, mastX+0.09*s, 1.05*s, 1.48*s, 0.08*s, 0.22*s)
	sb.accent.addBox(mastX-0.05*s, mastX+0.05*s, 1.14*s, 1.28*s, 0.21*s, 0.24*s)

	// Cantilevered horizontal mast arm extending from mastX to +0.55*s.
	armEndX := 0.55 * s
	sb.metal.addHorizontalCylinderX(mastX, armEndX, armY, 0, 0.055*s, 12)
	// Gusseted collar clamp at mast junction.
	sb.accent.addBox(mastX-0.11*s, mastX+0.14*s, armY-0.10*s, armY+0.10*s, -0.10*s, 0.10*s)
	if theme == StreetThemeIndustrial {
		// Diagonal support strut + hazard stripes.
		sb.metal.addOrientedBox(
			[3]float64{mastX + 0.35*s, armY - 0.30*s, 0},
			[3]float64{0.82, 0.57, 0},
			[3]float64{-0.57, 0.82, 0},
			[3]float64{0, 0, 1},
			0.75*s, 0.045*s, 0.045*s,
		)
		sb.accent.addCylinder(mastX, 0, 0.35*s, 0.65*s, 0.132*s, 14)
	}
	if theme == StreetThemeCyberpunk {
		sb.emissiveAlt.addBox(mastX+0.16*s, armEndX-0.10*s, armY+0.058*s, armY+0.082*s, -0.025*s, 0.025*s)
	}

	// Signal head centered at x = 0.25*s, hanging cleanly below armY, facing +Z.
	hx := 0.25 * s
	headW := 0.34 * s
	headH := 0.96 * s
	headD := 0.28 * s
	headTop := armY - 0.06*s
	headBot := headTop - headH

	// Vertical mounting hanger rod.
	sb.metal.addCylinder(hx, 0, headTop, armY, 0.028*s, 10)
	// Backplate frame around signal head.
	sb.metal.addBeveledBox(hx-headW*0.5-0.04*s, hx+headW*0.5+0.04*s, headBot-0.04*s, headTop+0.04*s, -headD*0.5, -headD*0.5+0.04*s, 0.01*s)
	// Main 3-aspect housing body.
	bodyBuilder := &sb.metal
	if theme == StreetThemeIndustrial {
		bodyBuilder = &sb.accent
	}
	bodyBuilder.addBeveledBox(hx-headW*0.5, hx+headW*0.5, headBot, headTop, -headD*0.5, headD*0.5, 0.018*s)

	// Three vertical lenses (red top, amber middle, green bottom) + overhanging visor hoods facing +Z.
	lensR := 0.105 * s
	lensZ0 := headD*0.5 - 0.01*s
	lensZ1 := headD*0.5 + 0.028*s
	visorZ1 := headD*0.5 + 0.22*s
	lensBuilders := []*streetMeshBuilder{&sb.signalRed, &sb.signalAmber, &sb.signalGreen}
	lensYs := []float64{
		headTop - headH*0.18,
		headTop - headH*0.50,
		headTop - headH*0.82,
	}
	for i := range 3 {
		ly := lensYs[i]
		lensBuilders[i].addHorizontalCylinderZ(hx, ly, lensZ0, lensZ1, lensR, 16)
		sb.metal.addVisorHoodZ(hx, ly, headD*0.5-0.005*s, visorZ1, lensR+0.024*s, lensR+0.006*s, 12)
	}
}

// buildStreetFireHydrant builds a ~0.84m classic cast-iron fire hydrant with bolted
// base flange, ribbed barrel, side hose nozzles, front steamer nozzle, domed bonnet,
// and top pentagon operating nut.
func buildStreetFireHydrant(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	h := rng.rangeF(0.82, 0.88) * s
	bodySegs := 16
	if theme == StreetThemeCyberpunk {
		bodySegs = 8
	}

	// Ground-aligned cast-iron base flange and bolt ring.
	sb.paint.addLathe([]latheRing{
		{y: 0, r: 0.205 * s},
		{y: 0.048 * s, r: 0.205 * s},
		{y: 0.068 * s, r: 0.165 * s},
		{y: 0.13 * s, r: 0.138 * s},
		{y: h * 0.62, r: 0.132 * s},
		{y: h * 0.66, r: 0.165 * s},
		{y: h * 0.72, r: 0.165 * s},
		{y: h * 0.75, r: 0.138 * s},
	}, bodySegs, true, true)

	// Base flange bolts (6 bolts around perimeter).
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		bx := 0.175 * s * math.Cos(ang)
		bz := 0.175 * s * math.Sin(ang)
		sb.metal.addCylinder(bx, bz, 0.045*s, 0.072*s, 0.015*s, 6)
	}

	// Vertical reinforcing flutes along the barrel.
	for i := range 8 {
		ang := float64(i) * math.Pi * 0.25
		fx := 0.132 * s * math.Cos(ang)
		fz := 0.132 * s * math.Sin(ang)
		sb.paint.addCylinder(fx, fz, 0.13*s, h*0.61, 0.012*s, 6)
	}

	// Side hose nozzles (-X and +X) with hex/flanged caps.
	nozzleY := h * 0.50
	sb.paint.addHorizontalCylinderX(-0.215*s, 0.215*s, nozzleY, 0, 0.058*s, 12)
	sb.metal.addHorizontalCylinderX(-0.245*s, -0.205*s, nozzleY, 0, 0.068*s, 6)
	sb.metal.addHorizontalCylinderX(0.205*s, 0.245*s, nozzleY, 0, 0.068*s, 6)
	// Cap lugs on side nozzles.
	sb.metal.addHorizontalCylinderX(-0.265*s, -0.242*s, nozzleY, 0, 0.024*s, 5)
	sb.metal.addHorizontalCylinderX(0.242*s, 0.265*s, nozzleY, 0, 0.024*s, 5)

	// Large front steamer nozzle facing +Z with hex cap.
	sb.paint.addHorizontalCylinderZ(0, nozzleY-0.02*s, 0.08*s, 0.225*s, 0.076*s, 14)
	sb.metal.addHorizontalCylinderZ(0, nozzleY-0.02*s, 0.215*s, 0.255*s, 0.086*s, 6)
	sb.metal.addHorizontalCylinderZ(0, nozzleY-0.02*s, 0.250*s, 0.275*s, 0.028*s, 5)

	// Domed bonnet cap.
	domeBaseY := h * 0.74
	domeH := h * 0.17
	sb.paint.addDome(0, 0, domeBaseY, 0.142*s, domeH, bodySegs, 6)

	// Top pentagon operating nut (5-sided lathe!).
	nutBase := domeBaseY + domeH - 0.01*s
	sb.metal.addLathe([]latheRing{
		{y: nutBase, r: 0.048 * s},
		{y: nutBase + 0.03*s, r: 0.046 * s},
		{y: h, r: 0.036 * s},
	}, 5, true, true)

	// Theme accents.
	switch theme {
	case StreetThemeCyberpunk:
		sb.emissive.addCylinder(0, 0, h*0.67, h*0.71, 0.170*s, 8)
	case StreetThemeIndustrial:
		sb.accent.addCylinder(0, 0, h*0.66, h*0.72, 0.170*s, 12)
	case StreetThemeVintage:
		sb.accent.addTorus([3]float64{0, h * 0.69, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.155*s, 0.014*s, 16, 8)
	}
}

// buildStreetBench builds a ~1.75m wide park/street bench with cast-iron or modern
// frame legs, armrests, and slatted timber seat & backrest facing +Z.
func buildStreetBench(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	w := rng.rangeF(1.68, 1.84) * s
	seatH := 0.44 * s
	backTop := 0.86 * s
	seatD := 0.48 * s

	legXs := []float64{-w*0.5 + 0.14*s, w*0.5 - 0.14*s}
	if w > 1.75*s {
		legXs = []float64{-w*0.5 + 0.14*s, 0, w*0.5 - 0.14*s}
	}

	// Build structural end/middle frames resting flush on Y = 0.
	for idx, lx := range legXs {
		isOuter := idx == 0 || idx == len(legXs)-1
		switch theme {
		case StreetThemeVintage:
			// Classic cast-iron curved/scrolled leg frame + armrest loop.
			sb.metal.addBox(lx-0.026*s, lx+0.026*s, 0, 0.04*s, -0.30*s, 0.28*s)
			sb.metal.addBox(lx-0.022*s, lx+0.022*s, 0.03*s, seatH, 0.17*s, 0.23*s)
			sb.metal.addBox(lx-0.022*s, lx+0.022*s, 0.03*s, seatH, -0.25*s, -0.19*s)
			// Seat support bar.
			sb.metal.addBox(lx-0.022*s, lx+0.022*s, seatH-0.04*s, seatH, -0.25*s, 0.24*s)
			// Decorative side scroll ring under seat.
			sb.metal.addTorus([3]float64{lx, seatH * 0.52, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.13*s, 0.016*s, 14, 8)
			// Tilted backrest upright.
			sb.metal.addOrientedBox(
				[3]float64{lx, seatH + (backTop-seatH)*0.5, -0.25 * s},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.96, 0.28},
				[3]float64{0, -0.28, 0.96},
				0.036*s, backTop-seatH+0.04*s, 0.042*s,
			)
			if isOuter {
				// Armrest + front support post.
				armY := seatH + 0.19*s
				sb.metal.addBox(lx-0.024*s, lx+0.024*s, seatH, armY, 0.17*s, 0.22*s)
				sb.metal.addBeveledBox(lx-0.028*s, lx+0.028*s, armY-0.018*s, armY+0.018*s, -0.24*s, 0.24*s, 0.008*s)
				// Brass finial ball on front armrest tip.
				sb.accent.addDome(lx, 0.24*s, armY-0.01*s, 0.024*s, 0.032*s, 10, 4)
			}

		case StreetThemeCyberpunk:
			// Angular dark-steel frame with cantilevered seat & neon under-glow.
			sb.metal.addBox(lx-0.035*s, lx+0.035*s, 0, 0.05*s, -0.32*s, 0.26*s)
			sb.metal.addTiltedBoxX(lx, 0.04*s, -0.08*s, 0.062*s, seatH-0.04*s, 0.11*s, -0.32)
			sb.accent.addBox(lx-0.032*s, lx+0.032*s, seatH-0.045*s, seatH, -0.28*s, 0.26*s)
			sb.metal.addOrientedBox(
				[3]float64{lx, seatH + (backTop-seatH)*0.5, -0.26 * s},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.95, 0.31},
				[3]float64{0, -0.31, 0.95},
				0.055*s, backTop-seatH+0.04*s, 0.055*s,
			)
			if isOuter {
				armY := seatH + 0.18*s
				sb.accent.addBox(lx-0.032*s, lx+0.032*s, armY-0.02*s, armY+0.02*s, -0.24*s, 0.22*s)
				sb.metal.addBox(lx-0.026*s, lx+0.026*s, seatH, armY, 0.14*s, 0.20*s)
			}

		case StreetThemeIndustrial:
			// Heavy bolted plate-steel legs with gusseted cross-ties.
			sb.metal.addBox(lx-0.04*s, lx+0.04*s, 0, 0.035*s, -0.30*s, 0.28*s)
			sb.metal.addBox(lx-0.032*s, lx+0.032*s, 0.035*s, seatH, -0.24*s, 0.22*s)
			sb.metal.addOrientedBox(
				[3]float64{lx, seatH + (backTop-seatH)*0.5, -0.24 * s},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.96, 0.28},
				[3]float64{0, -0.28, 0.96},
				0.052*s, backTop-seatH+0.02*s, 0.055*s,
			)
			if isOuter {
				armY := seatH + 0.18*s
				sb.accent.addBox(lx-0.032*s, lx+0.032*s, seatH, armY+0.02*s, 0.16*s, 0.22*s)
				sb.accent.addBox(lx-0.034*s, lx+0.034*s, armY-0.018*s, armY+0.02*s, -0.24*s, 0.22*s)
			}

		default: // modern
			// Clean rectangular steel loop frame.
			sb.metal.addBox(lx-0.028*s, lx+0.028*s, 0, 0.032*s, -0.26*s, 0.25*s)
			sb.metal.addBox(lx-0.026*s, lx+0.026*s, 0.032*s, seatH, 0.19*s, 0.25*s)
			sb.metal.addBox(lx-0.026*s, lx+0.026*s, 0.032*s, seatH, -0.26*s, -0.20*s)
			sb.metal.addBox(lx-0.026*s, lx+0.026*s, seatH-0.036*s, seatH, -0.26*s, 0.25*s)
			sb.metal.addOrientedBox(
				[3]float64{lx, seatH + (backTop-seatH)*0.5, -0.25 * s},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.96, 0.28},
				[3]float64{0, -0.28, 0.96},
				0.036*s, backTop-seatH+0.03*s, 0.040*s,
			)
			if isOuter {
				armY := seatH + 0.18*s
				sb.metal.addBox(lx-0.022*s, lx+0.022*s, seatH, armY, 0.19*s, 0.24*s)
				sb.metal.addBeveledBox(lx-0.026*s, lx+0.026*s, armY-0.015*s, armY+0.015*s, -0.24*s, 0.24*s, 0.006*s)
			}
		}
	}

	// Longitudinal tie bar connecting legs beneath seat.
	sb.metal.addHorizontalCylinderX(legXs[0], legXs[len(legXs)-1], seatH*0.42, -0.10*s, 0.020*s, 10)
	if theme == StreetThemeCyberpunk {
		// Glowing under-seat LED bar.
		sb.emissive.addBox(-w*0.44, w*0.44, seatH-0.055*s, seatH-0.035*s, 0.20*s, 0.23*s)
	}

	// 5 slatted timber seat planks.
	seatSlats := 5
	slatThick := 0.030 * s
	slatGap := 0.016 * s
	slatD := (seatD - slatGap*float64(seatSlats-1)) / float64(seatSlats)
	for i := range seatSlats {
		z0 := -seatD*0.46 + float64(i)*(slatD+slatGap)
		sb.wood.addBeveledBox(-w*0.5, w*0.5, seatH, seatH+slatThick, z0, z0+slatD, 0.005*s)
	}

	// 4 slatted timber backrest planks tilted slightly backward.
	backSlats := 4
	for i := range backSlats {
		t := float64(i) / float64(backSlats-1)
		by := seatH + 0.10*s + t*(backTop-seatH-0.12*s)
		bz := -0.22*s - t*0.09*s
		sb.wood.addOrientedBox(
			[3]float64{0, by, bz},
			[3]float64{1, 0, 0},
			[3]float64{0, 0.96, 0.28},
			[3]float64{0, -0.28, 0.96},
			w, 0.072*s, slatThick,
		)
	}
}

// buildStreetTrashBin builds a ~1.02m slatted/cylindrical street litter bin with
// weighted base, inner liner, side deposit opening facing +Z, and domed hooded lid.
func buildStreetTrashBin(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	h := rng.rangeF(0.98, 1.06) * s
	rBody := 0.24 * s
	bodyTop := h * 0.72
	hoodBase := h * 0.86

	segs := 16
	if theme == StreetThemeCyberpunk {
		segs = 8
	}

	// Ground-aligned weighted base plinth.
	sb.metal.addLathe([]latheRing{
		{y: 0, r: rBody + 0.04*s},
		{y: 0.06 * s, r: rBody + 0.03*s},
		{y: 0.09 * s, r: rBody},
	}, segs, true, true)

	// Inner dark metal liner cylinder.
	sb.metal.addCylinder(0, 0, 0.08*s, bodyTop, rBody-0.025*s, segs)

	// Upper and lower perimeter retaining bands.
	sb.metal.addCylinder(0, 0, 0.14*s, 0.18*s, rBody+0.015*s, segs)
	sb.metal.addCylinder(0, 0, bodyTop-0.045*s, bodyTop+0.015*s, rBody+0.022*s, segs)

	// Exterior vertical slats or armored ribs.
	slatCount := 16
	slatBuilder := &sb.wood
	if theme == StreetThemeIndustrial || theme == StreetThemeCyberpunk {
		slatBuilder = &sb.accent
	}
	if theme == StreetThemeCyberpunk {
		slatCount = 8
	}
	for i := range slatCount {
		ang := 2.0 * math.Pi * float64(i) / float64(slatCount)
		ax := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
		ay := [3]float64{0, 1, 0}
		az := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		rad := rBody + 0.008*s
		slatBuilder.addOrientedBox(
			[3]float64{rad * math.Cos(ang), 0.5 * (0.09*s + bodyTop), rad * math.Sin(ang)},
			ax, ay, az,
			0.055*s, bodyTop-0.11*s, 0.022*s,
		)
	}

	// Two side hood support pillars (-X and +X) leaving a wide deposit opening facing +Z and -Z.
	for _, sx := range []float64{-(rBody - 0.01*s), rBody - 0.01*s} {
		sb.metal.addBox(sx-0.022*s, sx+0.022*s, bodyTop, hoodBase+0.02*s, -0.045*s, 0.045*s)
	}
	// Back splash shield on -Z so the primary deposit chute faces +Z.
	sb.metal.addBox(-rBody*0.72, rBody*0.72, bodyTop, hoodBase+0.01*s, -rBody, -rBody+0.025*s)

	// Domed hooded rain lid.
	sb.metal.addCylinder(0, 0, hoodBase-0.02*s, hoodBase+0.02*s, rBody+0.032*s, segs)
	sb.metal.addDome(0, 0, hoodBase+0.015*s, rBody+0.028*s, h-hoodBase-0.015*s, segs, 6)

	// Theme-specific finishing details.
	switch theme {
	case StreetThemeVintage:
		sb.accent.addDome(0, 0, h-0.01*s, 0.038*s, 0.055*s, 10, 4)
	case StreetThemeCyberpunk:
		sb.emissive.addCylinder(0, 0, bodyTop-0.01*s, bodyTop+0.02*s, rBody+0.028*s, 8)
		sb.emissiveAlt.addBox(-0.11*s, 0.11*s, hoodBase-0.03*s, hoodBase-0.01*s, rBody-0.01*s, rBody+0.025*s)
	case StreetThemeModern:
		// Recessed cigarette/ash tray plate on top of dome.
		sb.accent.addCylinder(0, 0, h-0.015*s, h+0.005*s, 0.075*s, 14)
	}
}

// buildStreetBusStop builds a ~3.2m wide glass-and-steel transit shelter with
// cantilevered canopy, integrated slatted bench, and backlit ad panel lightbox.
func buildStreetBusStop(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	w := rng.rangeF(3.15, 3.35) * s
	d := 1.48 * s
	h := rng.rangeF(2.55, 2.68) * s
	backZ := -d * 0.44
	frontZ := d * 0.50

	// Ground-aligned base plinths & vertical structural posts.
	postXs := []float64{-w*0.5 + 0.08*s, -w * 0.12, w * 0.26, w*0.5 - 0.08*s}
	for _, px := range postXs {
		sb.concrete.addBox(px-0.09*s, px+0.09*s, 0, 0.06*s, backZ-0.09*s, backZ+0.09*s)
		sb.metal.addBox(px-0.048*s, px+0.048*s, 0.06*s, h-0.12*s, backZ-0.048*s, backZ+0.048*s)
	}
	// Front support posts on left (-X) and right (+X) framing the ad panel and side windbreak.
	for _, px := range []float64{-w*0.5 + 0.08*s, w*0.5 - 0.08*s} {
		sb.concrete.addBox(px-0.09*s, px+0.09*s, 0, 0.06*s, frontZ-0.28*s, frontZ-0.10*s)
		sb.metal.addBox(px-0.048*s, px+0.048*s, 0.06*s, h-0.12*s, frontZ-0.24*s, frontZ-0.14*s)
	}

	// Upper & lower horizontal transom rails along rear wall.
	sb.metal.addBox(-w*0.5+0.06*s, w*0.5-0.06*s, 0.18*s, 0.25*s, backZ-0.03*s, backZ+0.03*s)
	sb.metal.addBox(-w*0.5+0.06*s, w*0.5-0.06*s, h-0.20*s, h-0.12*s, backZ-0.035*s, backZ+0.035*s)

	// Glass rear windbreak panels between posts.
	for i := 0; i < len(postXs)-1; i++ {
		sb.glass.addBox(postXs[i]+0.05*s, postXs[i+1]-0.05*s, 0.25*s, h-0.20*s, backZ-0.01*s, backZ+0.01*s)
	}
	// Left (-X) glass windbreak panel.
	lx := -w*0.5 + 0.08*s
	sb.metal.addBox(lx-0.03*s, lx+0.03*s, 0.18*s, 0.25*s, backZ+0.04*s, frontZ-0.24*s)
	sb.metal.addBox(lx-0.03*s, lx+0.03*s, h-0.20*s, h-0.12*s, backZ+0.04*s, frontZ-0.24*s)
	sb.glass.addBox(lx-0.01*s, lx+0.01*s, 0.25*s, h-0.20*s, backZ+0.05*s, frontZ-0.24*s)

	// Right (+X) backlit ad-panel lightbox cabinet!
	rx := w*0.5 - 0.08*s
	adZ0 := backZ + 0.08*s
	adZ1 := frontZ - 0.24*s
	adY0 := 0.24 * s
	adY1 := h - 0.26*s
	sb.metal.addBeveledBox(rx-0.09*s, rx+0.09*s, adY0, adY1, adZ0, adZ1, 0.015*s)
	// Illuminated backlit ad poster surfaces on both inner (-X) and outer (+X) faces.
	sb.emissive.addBox(rx+0.085*s, rx+0.102*s, adY0+0.10*s, adY1-0.10*s, adZ0+0.08*s, adZ1-0.08*s)
	sb.emissive.addBox(rx-0.102*s, rx-0.085*s, adY0+0.10*s, adY1-0.10*s, adZ0+0.08*s, adZ1-0.08*s)

	// Cantilevered roof canopy projecting past frontZ toward +Z.
	canopyY0 := h - 0.12*s
	switch theme {
	case StreetThemeVintage:
		// Ornate cornice fascia + pitched gable-like canopy.
		sb.metal.addBeveledBox(-w*0.5-0.14*s, w*0.5+0.14*s, canopyY0, canopyY0+0.10*s, backZ-0.18*s, frontZ+0.26*s, 0.02*s)
		sb.accent.addBeveledBox(-w*0.5-0.06*s, w*0.5+0.06*s, canopyY0+0.10*s, h+0.10*s, backZ-0.10*s, frontZ+0.18*s, 0.04*s)
	case StreetThemeIndustrial:
		// Heavy sloped corrugated metal canopy with I-beam cantilever arms.
		sb.metal.addBeveledBox(-w*0.5-0.12*s, w*0.5+0.12*s, canopyY0, canopyY0+0.14*s, backZ-0.16*s, frontZ+0.24*s, 0.015*s)
		sb.accent.addBox(-w*0.5-0.13*s, w*0.5+0.13*s, canopyY0+0.02*s, canopyY0+0.08*s, frontZ+0.22*s, frontZ+0.26*s)
	case StreetThemeCyberpunk:
		// Dark angular cantilevered canopy with glowing neon front fascia & ceiling light strip.
		sb.metal.addBeveledBox(-w*0.5-0.14*s, w*0.5+0.14*s, canopyY0, canopyY0+0.12*s, backZ-0.16*s, frontZ+0.28*s, 0.02*s)
		sb.emissiveAlt.addBox(-w*0.5-0.12*s, w*0.5+0.12*s, canopyY0+0.02*s, canopyY0+0.07*s, frontZ+0.27*s, frontZ+0.30*s)
	default: // modern
		// Sleek glass-and-steel cantilevered canopy.
		sb.metal.addBeveledBox(-w*0.5-0.12*s, w*0.5+0.12*s, canopyY0, canopyY0+0.09*s, backZ-0.16*s, frontZ+0.26*s, 0.018*s)
		sb.glass.addBox(-w*0.44, w*0.44, canopyY0+0.08*s, canopyY0+0.105*s, backZ-0.06*s, frontZ+0.16*s)
		sb.accent.addBox(-w*0.5-0.12*s, w*0.5+0.12*s, canopyY0+0.02*s, canopyY0+0.07*s, frontZ+0.25*s, frontZ+0.275*s)
	}

	// Overhead ceiling luminaire strip under canopy.
	sb.emissive.addBox(-w*0.36, w*0.30, canopyY0-0.03*s, canopyY0, 0.0, 0.14*s)

	// Integrated bench along the rear interior (left & center bays).
	benchX0 := -w*0.5 + 0.24*s
	benchX1 := w * 0.24
	seatY := 0.45 * s
	for _, blx := range []float64{benchX0 + 0.14*s, 0.5 * (benchX0 + benchX1), benchX1 - 0.14*s} {
		sb.metal.addBox(blx-0.025*s, blx+0.025*s, 0, seatY, backZ+0.12*s, backZ+0.44*s)
	}
	for i := range 3 {
		sz := backZ + 0.12*s + float64(i)*0.12*s
		sb.wood.addBeveledBox(benchX0, benchX1, seatY, seatY+0.035*s, sz, sz+0.095*s, 0.005*s)
	}
}

// buildStreetMailbox builds a ~1.28m classic arched-top postal drop box on 4 short legs
// with a protruding front mail slot chute facing +Z.
func buildStreetMailbox(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	w := rng.rangeF(0.50, 0.54) * s
	d := 0.48 * s
	legH := 0.22 * s
	bodyH := 0.80 * s
	archH := 0.24 * s
	bodyTop := legH + bodyH

	// Four sturdy corner legs with foot pads resting flush on Y = 0.
	lxOff := w*0.5 - 0.055*s
	lzOff := d*0.5 - 0.055*s
	for _, sx := range []float64{-lxOff, lxOff} {
		for _, sz := range []float64{-lzOff, lzOff} {
			sb.metal.addBox(sx-0.042*s, sx+0.042*s, 0, 0.025*s, sz-0.042*s, sz+0.042*s)
			sb.paint.addBox(sx-0.032*s, sx+0.032*s, 0.025*s, legH+0.02*s, sz-0.032*s, sz+0.032*s)
		}
	}

	// Main sheet-metal rectangular cabinet body.
	sb.paint.addBeveledBox(-w*0.5, w*0.5, legH, bodyTop, -d*0.5, d*0.5, 0.012*s)

	// Arched/vaulted barrel top (vaulted along X, curved over Z).
	sb.paint.addVaultedArchX(-w*0.5, w*0.5, bodyTop, d*0.5, archH, 12)
	// Decorative drip molding along eaves.
	sb.metal.addBox(-w*0.5-0.015*s, w*0.5+0.015*s, bodyTop-0.018*s, bodyTop+0.018*s, -d*0.5-0.015*s, d*0.5+0.015*s)

	// Protruding front mail drop chute hood facing +Z.
	chuteY0 := bodyTop - 0.22*s
	chuteY1 := bodyTop - 0.04*s
	sb.paint.addBeveledBox(-w*0.36, w*0.36, chuteY0, chuteY1, d*0.5-0.02*s, d*0.5+0.13*s, 0.012*s)
	// Recessed dark mail slot opening & pull-down handle bar.
	sb.metal.addBox(-w*0.30, w*0.30, chuteY0+0.04*s, chuteY1-0.05*s, d*0.5+0.115*s, d*0.5+0.135*s)
	sb.metal.addHorizontalCylinderX(-w*0.22, w*0.22, chuteY0+0.025*s, d*0.5+0.148*s, 0.010*s, 8)

	// Front collection schedule placard & lock plate.
	sb.accent.addBox(-w*0.26, w*0.26, legH+0.26*s, legH+0.48*s, d*0.5-0.005*s, d*0.5+0.014*s)
	sb.metal.addBox(-0.045*s, 0.045*s, legH+0.12*s, legH+0.21*s, d*0.5-0.005*s, d*0.5+0.016*s)

	// Theme accents.
	switch theme {
	case StreetThemeCyberpunk:
		sb.emissive.addBox(-w*0.30, w*0.30, chuteY1-0.03*s, chuteY1-0.01*s, d*0.5+0.125*s, d*0.5+0.145*s)
		sb.emissiveAlt.addBox(-w*0.22, w*0.22, legH+0.44*s, legH+0.47*s, d*0.5+0.01*s, d*0.5+0.022*s)
	case StreetThemeVintage:
		sb.accent.addDome(0, 0, bodyTop+archH-0.01*s, 0.04*s, 0.05*s, 10, 4)
	}
}

// buildStreetBollard builds a ~0.92m cylindrical or octagonal traffic bollard with
// base flange, reflective/emissive upper collar band, and domed or beveled cap.
func buildStreetBollard(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	h := rng.rangeF(0.88, 0.96) * s
	r := 0.105 * s

	switch theme {
	case StreetThemeCyberpunk:
		// Octagonal armored security bollard with recessed neon collar & glowing top crown.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: r * 1.42},
			{y: 0.05 * s, r: r * 1.38},
			{y: 0.10 * s, r: r * 1.10},
			{y: h * 0.72, r: r * 0.96},
			{y: h * 0.74, r: r * 0.86},
			{y: h * 0.84, r: r * 0.86},
			{y: h * 0.86, r: r * 0.98},
			{y: h - 0.04*s, r: r * 0.94},
			{y: h, r: r * 0.65},
		}, 8, true, true)
		sb.emissive.addCylinder(0, 0, h*0.745, h*0.835, r*0.92, 8)
		sb.emissiveAlt.addCylinder(0, 0, h-0.005*s, h+0.012*s, r*0.52, 8)

	case StreetThemeVintage:
		// Fluted cast-iron heritage cannon bollard with ornate rings & brass band.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: r * 1.50},
			{y: 0.08 * s, r: r * 1.42},
			{y: 0.16 * s, r: r * 1.15},
			{y: h * 0.68, r: r * 0.92},
			{y: h * 0.72, r: r * 1.08},
			{y: h * 0.78, r: r * 0.90},
			{y: h * 0.86, r: r * 1.04},
		}, 16, true, true)
		sb.emissive.addCylinder(0, 0, h*0.78, h*0.85, r*0.96, 16)
		sb.metal.addDome(0, 0, h*0.86, r*1.02, h*0.14, 16, 6)

	case StreetThemeIndustrial:
		// Heavy flanged steel pipe bollard with dual hazard bands & bolted flat cap.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: r * 1.55},
			{y: 0.035 * s, r: r * 1.55},
			{y: 0.045 * s, r: r * 1.05},
			{y: h - 0.03*s, r: r * 1.05},
			{y: h, r: r * 0.92},
		}, 12, true, true)
		sb.accent.addCylinder(0, 0, h*0.56, h*0.66, r*1.08, 12)
		sb.emissive.addCylinder(0, 0, h*0.74, h*0.84, r*1.08, 12)
		for i := range 4 {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			sb.metal.addCylinder(r*1.32*math.Cos(ang), r*1.32*math.Sin(ang), 0.03*s, 0.055*s, 0.014*s, 6)
		}

	default: // modern
		// Sleek cylindrical architectural steel bollard with recessed glowing collar & domed cap.
		sb.metal.addLathe([]latheRing{
			{y: 0, r: r * 1.28},
			{y: 0.04 * s, r: r * 1.24},
			{y: 0.07 * s, r: r},
			{y: h * 0.74, r: r},
			{y: h * 0.75, r: r * 0.92},
			{y: h * 0.84, r: r * 0.92},
			{y: h * 0.85, r: r},
			{y: h * 0.90, r: r},
		}, 20, true, true)
		sb.emissive.addCylinder(0, 0, h*0.755, h*0.835, r*0.97, 20)
		sb.metal.addDome(0, 0, h*0.90, r, h*0.10, 20, 6)
	}
}

// buildStreetVendingMachine builds a ~1.92m illuminated beverage/snack kiosk with
// recessed glass front, stocked product shelves, glowing push buttons, and dispensing chute.
func buildStreetVendingMachine(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	w := rng.rangeF(1.02, 1.08) * s
	d := 0.80 * s
	h := rng.rangeF(1.88, 1.96) * s
	footH := 0.05 * s

	// Four leveling feet resting flush on Y = 0.
	for _, fx := range []float64{-w*0.5 + 0.08*s, w*0.5 - 0.08*s} {
		for _, fz := range []float64{-d*0.5 + 0.08*s, d*0.5 - 0.08*s} {
			sb.metal.addCylinder(fx, fz, 0, footH, 0.036*s, 10)
		}
	}

	// Main outer cabinet shell (back, top, bottom, left/right side walls around recessed display bay).
	bayX0 := -w*0.5 + 0.07*s
	bayX1 := w*0.5 - 0.30*s
	bayY0 := 0.56 * s
	bayY1 := h - 0.24*s
	bayBackZ := d*0.5 - 0.26*s

	// Rear solid cabinet volume behind display recess.
	sb.paint.addBeveledBox(-w*0.5, w*0.5, footH, h, -d*0.5, bayBackZ, 0.014*s)
	// Left cheek wall.
	sb.paint.addBox(-w*0.5, bayX0, footH, h, bayBackZ, d*0.5)
	// Right control column (full depth, houses buttons, coin slot, bill acceptor).
	sb.paint.addBox(bayX1, w*0.5, footH, h, bayBackZ, d*0.5)
	// Upper header canopy above display bay.
	sb.paint.addBox(bayX0, bayX1, bayY1, h, bayBackZ, d*0.5)
	// Lower apron below display bay (contains dispensing chute).
	sb.paint.addBox(bayX0, bayX1, footH, bayY0, bayBackZ, d*0.5)

	// Illuminated header marquee sign across top front (+Z).
	sb.emissive.addBox(-w*0.44, w*0.44, h-0.19*s, h-0.05*s, d*0.5-0.01*s, d*0.5+0.018*s)

	// Illuminated showcase back wall & 4 stocked product shelves inside the recessed bay.
	sb.emissive.addBox(bayX0+0.01*s, bayX1-0.01*s, bayY0+0.02*s, bayY1-0.02*s, bayBackZ, bayBackZ+0.014*s)
	shelfCount := 4
	prodBuilders := []*streetMeshBuilder{&sb.productA, &sb.productB, &sb.productC}
	for row := range shelfCount {
		sy := bayY0 + 0.04*s + float64(row)*(bayY1-bayY0-0.08*s)/float64(shelfCount)
		sb.metal.addBox(bayX0+0.01*s, bayX1-0.01*s, sy, sy+0.018*s, bayBackZ+0.015*s, d*0.5-0.045*s)
		// Stock 5 cylindrical beverage cans / snack packs per shelf (seeded variations).
		cols := 5
		colSpan := (bayX1 - bayX0 - 0.08*s)
		for col := range cols {
			px := bayX0 + 0.04*s + (float64(col)+0.5)*colSpan/float64(cols)
			pz := bayBackZ + 0.11*s
			pb := prodBuilders[(row*3+col+rng.intn(3))%len(prodBuilders)]
			canH := rng.rangeF(0.11, 0.15) * s
			if row%2 == 0 {
				pb.addCylinder(px, pz, sy+0.018*s, sy+0.018*s+canH, 0.032*s, 10)
			} else {
				pb.addBox(px-0.034*s, px+0.034*s, sy+0.018*s, sy+0.018*s+canH, pz-0.032*s, pz+0.032*s)
			}
		}
	}

	// Translucent glass front pane over display bay.
	sb.glass.addBox(bayX0, bayX1, bayY0, bayY1, d*0.5-0.022*s, d*0.5-0.006*s)
	// Metallic bezel framing glass bay.
	sb.metal.addBox(bayX0-0.015*s, bayX1+0.015*s, bayY1-0.015*s, bayY1+0.015*s, d*0.5-0.01*s, d*0.5+0.012*s)
	sb.metal.addBox(bayX0-0.015*s, bayX1+0.015*s, bayY0-0.015*s, bayY0+0.015*s, d*0.5-0.01*s, d*0.5+0.012*s)

	// Right-side control panel: recessed bezel, glowing bill acceptor, coin slot, and 2x4 glowing push buttons.
	ctrlX0 := bayX1 + 0.04*s
	ctrlX1 := w*0.5 - 0.04*s
	sb.metal.addBox(ctrlX0, ctrlX1, 0.72*s, 1.56*s, d*0.5-0.008*s, d*0.5+0.012*s)
	// Bill acceptor & coin return.
	sb.emissiveAlt.addBox(ctrlX0+0.03*s, ctrlX1-0.03*s, 1.40*s, 1.48*s, d*0.5+0.01*s, d*0.5+0.024*s)
	sb.metal.addBox(ctrlX0+0.05*s, ctrlX1-0.05*s, 0.78*s, 0.88*s, d*0.5+0.01*s, d*0.5+0.028*s)
	// 2x4 grid of glowing selection push buttons.
	for r := range 4 {
		for c := range 2 {
			bx := ctrlX0 + 0.055*s + float64(c)*0.10*s
			by := 0.98*s + float64(r)*0.095*s
			sb.emissiveAlt.addBox(bx-0.032*s, bx+0.032*s, by-0.022*s, by+0.022*s, d*0.5+0.01*s, d*0.5+0.026*s)
		}
	}

	// Lower dispensing chute recess + push flap facing +Z.
	chuteX0 := bayX0 + 0.06*s
	chuteX1 := bayX1 - 0.06*s
	sb.metal.addBox(chuteX0, chuteX1, 0.16*s, 0.44*s, d*0.5-0.012*s, d*0.5+0.022*s)
	sb.accent.addBox(chuteX0+0.03*s, chuteX1-0.03*s, 0.20*s, 0.38*s, d*0.5+0.018*s, d*0.5+0.032*s)

	// Theme accents.
	if theme == StreetThemeIndustrial {
		// Protective steel side bumper rails.
		sb.accent.addBox(-w*0.5-0.03*s, -w*0.5, 0.25*s, 0.34*s, -d*0.45, d*0.48)
		sb.accent.addBox(w*0.5, w*0.5+0.03*s, 0.25*s, 0.34*s, -d*0.45, d*0.48)
	}
	if theme == StreetThemeCyberpunk {
		sb.emissiveAlt.addBox(-w*0.5-0.012*s, -w*0.5+0.01*s, 0.15*s, h-0.10*s, d*0.5-0.03*s, d*0.5+0.01*s)
		sb.emissiveAlt.addBox(w*0.5-0.01*s, w*0.5+0.012*s, 0.15*s, h-0.10*s, d*0.5-0.03*s, d*0.5+0.01*s)
	}
}

// buildStreetPhoneBooth builds a ~2.44m classic paned kiosk enclosure with pitched/domed
// cap, framed glass sides, backlit crown sign, and interior handset pedestal.
func buildStreetPhoneBooth(sb *streetBuilders, theme string, s float64, rng *propRNG) {
	w := rng.rangeF(0.96, 1.02) * s
	d := w
	h := rng.rangeF(2.40, 2.52) * s
	plinthH := 0.09 * s
	kickH := 0.44 * s
	eaveY := h - 0.32*s
	hw := w * 0.5
	hd := d * 0.5
	postW := 0.068 * s

	frameBuilder := &sb.paint
	if theme == StreetThemeModern || theme == StreetThemeIndustrial || theme == StreetThemeCyberpunk {
		frameBuilder = &sb.metal
	}

	// Ground-aligned plinth floor resting flush on Y = 0.
	sb.concrete.addBeveledBox(-hw-0.03*s, hw+0.03*s, 0, plinthH, -hd-0.03*s, hd+0.03*s, 0.012*s)

	// Four corner structural pilasters.
	for _, cx := range []float64{-hw + postW*0.5, hw - postW*0.5} {
		for _, cz := range []float64{-hd + postW*0.5, hd - postW*0.5} {
			frameBuilder.addBox(cx-postW*0.5, cx+postW*0.5, plinthH, eaveY, cz-postW*0.5, cz+postW*0.5)
		}
	}

	// Lower kickplates & upper header beams on all 4 sides.
	wallT := 0.042 * s
	// Back (-Z), Left (-X), Right (+X) kickplates.
	frameBuilder.addBox(-hw+postW, hw-postW, plinthH, kickH, -hd, -hd+wallT)
	frameBuilder.addBox(-hw, -hw+wallT, plinthH, kickH, -hd+postW, hd-postW)
	frameBuilder.addBox(hw-wallT, hw, plinthH, kickH, -hd+postW, hd-postW)
	// Front door (+Z) framed bottom kickplate + vertical stiles + pull handle.
	frameBuilder.addBox(-hw+postW, hw-postW, plinthH+0.02*s, kickH, hd-wallT, hd)
	sb.metal.addCylinder(hw-postW-0.08*s, hd+0.035*s, 0.95*s, 1.25*s, 0.014*s, 8)
	sb.metal.addHorizontalCylinderZ(hw-postW-0.08*s, 0.98*s, hd-0.01*s, hd+0.035*s, 0.010*s, 8)
	sb.metal.addHorizontalCylinderZ(hw-postW-0.08*s, 1.22*s, hd-0.01*s, hd+0.035*s, 0.010*s, 8)

	// Upper header frieze around all 4 sides + illuminated "PHONE" transom strips.
	friezeBot := eaveY - 0.18*s
	frameBuilder.addBox(-hw, hw, friezeBot, eaveY, -hd, -hd+wallT)
	frameBuilder.addBox(-hw, hw, friezeBot, eaveY, hd-wallT, hd)
	frameBuilder.addBox(-hw, -hw+wallT, friezeBot, eaveY, -hd, hd)
	frameBuilder.addBox(hw-wallT, hw, friezeBot, eaveY, -hd, hd)
	// Backlit sign strips on front and sides.
	sb.emissive.addBox(-hw*0.64, hw*0.64, friezeBot+0.035*s, eaveY-0.035*s, hd-0.005*s, hd+0.012*s)
	sb.emissive.addBox(-hw-0.012*s, -hw+0.005*s, friezeBot+0.035*s, eaveY-0.035*s, -hd*0.64, hd*0.64)
	sb.emissive.addBox(hw-0.005*s, hw+0.012*s, friezeBot+0.035*s, eaveY-0.035*s, -hd*0.64, hd*0.64)

	// Glass panels and classic multi-pane muntin grid on all 4 sides.
	paneY0 := kickH
	paneY1 := friezeBot
	sb.glass.addBox(-hw+postW, hw-postW, paneY0, paneY1, -hd+wallT*0.4, -hd+wallT*0.6)
	sb.glass.addBox(-hw+postW, hw-postW, paneY0, paneY1, hd-wallT*0.6, hd-wallT*0.4)
	sb.glass.addBox(-hw+wallT*0.4, -hw+wallT*0.6, paneY0, paneY1, -hd+postW, hd-postW)
	sb.glass.addBox(hw-wallT*0.6, hw-wallT*0.4, paneY0, paneY1, -hd+postW, hd-postW)

	// Horizontal & vertical window mullions (classic paned look).
	mulRows := 3
	if theme == StreetThemeModern || theme == StreetThemeCyberpunk {
		mulRows = 1
	}
	for r := 1; r <= mulRows; r++ {
		my := paneY0 + (paneY1-paneY0)*float64(r)/float64(mulRows+1)
		frameBuilder.addBox(-hw+postW, hw-postW, my-0.012*s, my+0.012*s, -hd, -hd+wallT)
		frameBuilder.addBox(-hw+postW, hw-postW, my-0.012*s, my+0.012*s, hd-wallT, hd)
		frameBuilder.addBox(-hw, -hw+wallT, my-0.012*s, my+0.012*s, -hd+postW, hd-postW)
		frameBuilder.addBox(hw-wallT, hw, my-0.012*s, my+0.012*s, -hd+postW, hd-postW)
	}
	// Center vertical mullion on each side.
	frameBuilder.addBox(-0.014*s, 0.014*s, paneY0, paneY1, -hd, -hd+wallT)
	frameBuilder.addBox(-0.014*s, 0.014*s, paneY0, paneY1, hd-wallT, hd)
	frameBuilder.addBox(-hw, -hw+wallT, paneY0, paneY1, -0.014*s, 0.014*s)
	frameBuilder.addBox(hw-wallT, hw, paneY0, paneY1, -0.014*s, 0.014*s)

	// Roof cap (pitched/domed cap depending on theme).
	capH := h - eaveY
	frameBuilder.addBeveledBox(-hw-0.04*s, hw+0.04*s, eaveY, eaveY+0.06*s, -hd-0.04*s, hd+0.04*s, 0.015*s)
	switch theme {
	case StreetThemeVintage:
		// Classic domed/vaulted cap + crown vent.
		frameBuilder.addVaultedArchX(-hw, hw, eaveY+0.06*s, hd, capH-0.06*s, 10)
	case StreetThemeCyberpunk:
		// Stepped dark-titanium cap with glowing antenna plinth & neon front strip.
		frameBuilder.addBeveledBox(-hw*0.86, hw*0.86, eaveY+0.06*s, eaveY+capH*0.65, -hd*0.86, hd*0.86, 0.03*s)
		frameBuilder.addBeveledBox(-hw*0.54, hw*0.54, eaveY+capH*0.65, eaveY+capH, -hd*0.54, hd*0.54, 0.02*s)
		sb.emissiveAlt.addBox(-hw-0.02*s, hw+0.02*s, eaveY+0.01*s, eaveY+0.045*s, hd+0.02*s, hd+0.05*s)
	default: // modern & industrial
		// Pitched 4-sided pyramid-frustum roof cap.
		steps := 4
		for i := range steps {
			t0 := float64(i) / float64(steps)
			t1 := float64(i+1) / float64(steps)
			r0 := 1.0 - t0*0.65
			y0 := eaveY + 0.06*s + t0*(capH-0.06*s)
			y1 := eaveY + 0.06*s + t1*(capH-0.06*s)
			frameBuilder.addBeveledBox(-hw*r0, hw*r0, y0, y1, -hd*r0, hd*r0, 0.015*s)
		}
	}

	// Interior overhead ceiling light fixture.
	sb.emissive.addCylinder(0, 0, eaveY-0.04*s, eaveY, 0.14*s, 14)

	// Interior handset pedestal & payphone unit mounted against the rear wall (-Z).
	pedZ := -hd + 0.18*s
	sb.metal.addBox(-0.14*s, 0.14*s, plinthH, 0.96*s, pedZ-0.10*s, pedZ+0.08*s)
	// Angled directory shelf.
	sb.wood.addBeveledBox(-0.28*s, 0.28*s, 0.94*s, 0.98*s, pedZ-0.12*s, pedZ+0.16*s, 0.008*s)
	// Payphone coin box & dial keypad housing.
	sb.metal.addBeveledBox(-0.14*s, 0.14*s, 1.08*s, 1.54*s, pedZ-0.10*s, pedZ+0.06*s, 0.012*s)
	sb.accent.addBox(-0.08*s, 0.08*s, 1.24*s, 1.44*s, pedZ+0.055*s, pedZ+0.075*s)
	// Handset receiver resting on left cradle.
	sb.metal.addCylinder(-0.16*s, pedZ+0.02*s, 1.20*s, 1.44*s, 0.022*s, 10)
	sb.metal.addDome(-0.16*s, pedZ+0.02*s, 1.43*s, 0.036*s, 0.035*s, 10, 4)
	sb.metal.addDome(-0.16*s, pedZ+0.02*s, 1.18*s, 0.036*s, 0.035*s, 10, 4)
	if theme == StreetThemeCyberpunk {
		sb.emissive.addBox(-0.09*s, 0.09*s, 1.32*s, 1.48*s, pedZ+0.06*s, pedZ+0.08*s)
	}
}
