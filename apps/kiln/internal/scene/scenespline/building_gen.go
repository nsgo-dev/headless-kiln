package scenespline

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural building styles for BuildBuilding.
const (
	BuildingStyleMedieval  = "medieval"
	BuildingStyleModern    = "modern"
	BuildingStyleSciFi     = "scifi"
	BuildingStyleWarehouse = "warehouse"
	BuildingStyleTower     = "tower"
)

// Supported roof silhouettes for BuildBuilding.
const (
	BuildingRoofFlat  = "flat"
	BuildingRoofGable = "gable"
	BuildingRoofHip   = "hip"
	BuildingRoofSpire = "spire"
)

// Default dimensions, bounds, and counts for procedural buildings and city blocks.
const (
	DefaultBuildingStyle       = BuildingStyleModern
	DefaultBuildingFloors      = 4
	MinBuildingFloors          = 1
	MaxBuildingFloors          = 12
	DefaultBuildingWidth       = 8.0
	DefaultBuildingDepth       = 6.0
	DefaultBuildingFloorHeight = 3.2
	DefaultBuildingSeed        = int64(1)
	DefaultBuildingSpacing     = 2.0
	MaxCityBlockGrid           = 16

	buildingGlassRoughness    = 0.12
	buildingGlassMetallic     = 0.15
	buildingEmissiveRoughness = 0.15
	buildingEmissiveStrength  = 2.5
	buildingSidewalkHeight    = 0.16
)

// BuildingStyles returns all 5 supported building styles in canonical order.
func BuildingStyles() []string {
	return []string{
		BuildingStyleMedieval,
		BuildingStyleModern,
		BuildingStyleSciFi,
		BuildingStyleWarehouse,
		BuildingStyleTower,
	}
}

// BuildingRoofs returns all 4 supported roof types in canonical order.
func BuildingRoofs() []string {
	return []string{
		BuildingRoofFlat,
		BuildingRoofGable,
		BuildingRoofHip,
		BuildingRoofSpire,
	}
}

// BuildingSpec configures procedural multi-story game building generation.
// Generated buildings use a bottom-center pivot at (0, 0, 0) resting flush on Y = 0.
type BuildingSpec struct {
	Style       string  `json:"style"`
	Floors      int     `json:"floors,omitempty"`
	Width       float64 `json:"width,omitempty"`
	Depth       float64 `json:"depth,omitempty"`
	FloorHeight float64 `json:"floorHeight,omitempty"`
	Roof        string  `json:"roof,omitempty"`
	Seed        int64   `json:"seed,omitempty"`
	FacadeColor string  `json:"facadeColor,omitempty"`
	TrimColor   string  `json:"trimColor,omitempty"`
	RoofColor   string  `json:"roofColor,omitempty"`
}

// BuildingStats summarizes a generated procedural building.
type BuildingStats struct {
	Style       string         `json:"style"`
	Roof        string         `json:"roof"`
	Floors      int            `json:"floors"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	FloorHeight float64        `json:"floorHeight"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

// CityBlockSpec configures a street-aligned NxM city block of varied seeded buildings.
type CityBlockSpec struct {
	Cols    int          `json:"cols"`
	Rows    int          `json:"rows"`
	Spacing float64      `json:"spacing,omitempty"`
	Mixed   bool         `json:"mixed,omitempty"`
	Base    BuildingSpec `json:"base"`
}

// CityBlockLot describes one planned building lot inside a city block.
type CityBlockLot struct {
	Col      int          `json:"col"`
	Row      int          `json:"row"`
	Node     string       `json:"node"`
	Position [3]float64   `json:"position"`
	Spec     BuildingSpec `json:"spec"`
}

// CityBlockItemStats summarizes one building inside a generated city block.
type CityBlockItemStats struct {
	Col      int           `json:"col"`
	Row      int           `json:"row"`
	Node     string        `json:"node"`
	Position [3]float64    `json:"position"`
	Stats    BuildingStats `json:"stats"`
}

// CityBlockStats summarizes a generated combined city block scene.
type CityBlockStats struct {
	Cols        int                  `json:"cols"`
	Rows        int                  `json:"rows"`
	Spacing     float64              `json:"spacing"`
	Seed        int64                `json:"seed"`
	Vertices    int                  `json:"vertices"`
	Triangles   int                  `json:"triangles"`
	Materials   []string             `json:"materials"`
	Bounds      scenecore4.Box       `json:"bounds"`
	HasTangents bool                 `json:"hasTangents"`
	Buildings   []CityBlockItemStats `json:"buildings"`
}

type buildingStylePalette struct {
	defaultRoof     string
	facadeColor     string
	trimColor       string
	roofColor       string
	glassColor      string
	emissiveColor   string
	facadeRoughness float32
	facadeMetallic  float32
	trimRoughness   float32
	trimMetallic    float32
	roofRoughness   float32
	roofMetallic    float32
}

func paletteForBuildingStyle(style string) buildingStylePalette {
	switch style {
	case BuildingStyleMedieval:
		return buildingStylePalette{
			defaultRoof:     BuildingRoofGable,
			facadeColor:     "#e3d7c3",
			trimColor:       "#5c3d28",
			roofColor:       "#8b3e2f",
			glassColor:      "#2a3a48",
			emissiveColor:   "#ffba52",
			facadeRoughness: 0.88,
			facadeMetallic:  0.0,
			trimRoughness:   0.78,
			trimMetallic:    0.0,
			roofRoughness:   0.82,
			roofMetallic:    0.0,
		}
	case BuildingStyleSciFi:
		return buildingStylePalette{
			defaultRoof:     BuildingRoofFlat,
			facadeColor:     "#4b5563",
			trimColor:       "#1f2937",
			roofColor:       "#374151",
			glassColor:      "#1b3b4b",
			emissiveColor:   "#22d3ee",
			facadeRoughness: 0.45,
			facadeMetallic:  0.38,
			trimRoughness:   0.35,
			trimMetallic:    0.65,
			roofRoughness:   0.48,
			roofMetallic:    0.40,
		}
	case BuildingStyleWarehouse:
		return buildingStylePalette{
			defaultRoof:     BuildingRoofGable,
			facadeColor:     "#9e735c",
			trimColor:       "#4a4e54",
			roofColor:       "#646b73",
			glassColor:      "#354858",
			emissiveColor:   "#ffd166",
			facadeRoughness: 0.85,
			facadeMetallic:  0.05,
			trimRoughness:   0.45,
			trimMetallic:    0.55,
			roofRoughness:   0.58,
			roofMetallic:    0.35,
		}
	case BuildingStyleTower:
		return buildingStylePalette{
			defaultRoof:     BuildingRoofSpire,
			facadeColor:     "#9c9689",
			trimColor:       "#6b655a",
			roofColor:       "#3f4b5b",
			glassColor:      "#243442",
			emissiveColor:   "#ffae33",
			facadeRoughness: 0.88,
			facadeMetallic:  0.0,
			trimRoughness:   0.82,
			trimMetallic:    0.05,
			roofRoughness:   0.72,
			roofMetallic:    0.10,
		}
	default: // modern
		return buildingStylePalette{
			defaultRoof:     BuildingRoofFlat,
			facadeColor:     "#c8ccd0",
			trimColor:       "#3d444d",
			roofColor:       "#555a60",
			glassColor:      "#2c4964",
			emissiveColor:   "#ffe4a8",
			facadeRoughness: 0.78,
			facadeMetallic:  0.05,
			trimRoughness:   0.38,
			trimMetallic:    0.55,
			roofRoughness:   0.85,
			roofMetallic:    0.05,
		}
	}
}

type resolvedBuildingSpec struct {
	style         string
	roof          string
	floors        int
	width         float64
	depth         float64
	floorHeight   float64
	seed          int64
	palette       buildingStylePalette
	facadeColor   math3d.Vec4
	trimColor     math3d.Vec4
	roofColor     math3d.Vec4
	glassColor    math3d.Vec4
	emissiveColor math3d.Vec4
}

func resolveBuildingSpec(spec BuildingSpec) (resolvedBuildingSpec, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultBuildingStyle
	}
	validStyle := false
	for _, s := range BuildingStyles() {
		if style == s {
			validStyle = true
			break
		}
	}
	if !validStyle {
		return resolvedBuildingSpec{}, fmt.Errorf("scene: unsupported building style %q (want one of: %s)", spec.Style, strings.Join(BuildingStyles(), ", "))
	}

	pal := paletteForBuildingStyle(style)

	roof := strings.ToLower(strings.TrimSpace(spec.Roof))
	if roof == "" || roof == "auto" {
		roof = pal.defaultRoof
	}
	validRoof := false
	for _, r := range BuildingRoofs() {
		if roof == r {
			validRoof = true
			break
		}
	}
	if !validRoof {
		return resolvedBuildingSpec{}, fmt.Errorf("scene: unsupported building roof %q (want one of: %s)", spec.Roof, strings.Join(BuildingRoofs(), ", "))
	}

	floors := spec.Floors
	if floors == 0 {
		floors = DefaultBuildingFloors
	}
	if floors < MinBuildingFloors || floors > MaxBuildingFloors {
		return resolvedBuildingSpec{}, fmt.Errorf("scene: building floors must be between %d and %d, got %d", MinBuildingFloors, MaxBuildingFloors, spec.Floors)
	}

	width := spec.Width
	if width == 0 {
		width = DefaultBuildingWidth
	}
	if !sceneprop.IsPositiveFinite(width) || width < 2.0 || width > 100.0 {
		return resolvedBuildingSpec{}, fmt.Errorf("scene: building width must be between 2 and 100 metres, got %v", spec.Width)
	}

	depth := spec.Depth
	if depth == 0 {
		depth = DefaultBuildingDepth
	}
	if !sceneprop.IsPositiveFinite(depth) || depth < 2.0 || depth > 100.0 {
		return resolvedBuildingSpec{}, fmt.Errorf("scene: building depth must be between 2 and 100 metres, got %v", spec.Depth)
	}

	floorHeight := spec.FloorHeight
	if floorHeight == 0 {
		floorHeight = DefaultBuildingFloorHeight
	}
	if !sceneprop.IsPositiveFinite(floorHeight) || floorHeight < 2.0 || floorHeight > 12.0 {
		return resolvedBuildingSpec{}, fmt.Errorf("scene: building floor-height must be between 2 and 12 metres, got %v", spec.FloorHeight)
	}

	parseColor := func(raw, def, label string) (math3d.Vec4, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		col, err := scenescatter.ParseCurveColor(s)
		if err != nil {
			return math3d.Vec4{}, diag.Usagef("-%s: %v", label, err)
		}
		return col, nil
	}

	facadeCol, err := parseColor(spec.FacadeColor, pal.facadeColor, "facade-color")
	if err != nil {
		return resolvedBuildingSpec{}, err
	}
	trimCol, err := parseColor(spec.TrimColor, pal.trimColor, "trim-color")
	if err != nil {
		return resolvedBuildingSpec{}, err
	}
	roofCol, err := parseColor(spec.RoofColor, pal.roofColor, "roof-color")
	if err != nil {
		return resolvedBuildingSpec{}, err
	}
	glassCol, err := parseColor("", pal.glassColor, "glass-color")
	if err != nil {
		return resolvedBuildingSpec{}, err
	}
	emissiveCol, err := parseColor("", pal.emissiveColor, "emissive-color")
	if err != nil {
		return resolvedBuildingSpec{}, err
	}

	return resolvedBuildingSpec{
		style:         style,
		roof:          roof,
		floors:        floors,
		width:         width,
		depth:         depth,
		floorHeight:   floorHeight,
		seed:          spec.Seed,
		palette:       pal,
		facadeColor:   facadeCol,
		trimColor:     trimCol,
		roofColor:     roofCol,
		glassColor:    glassCol,
		emissiveColor: emissiveCol,
	}, nil
}

// buildingMeshBuilder extends propMeshBuilder with architectural roof and chamfered hull primitives.
type buildingMeshBuilder struct {
	sceneprop.PropMeshBuilder
}

// addChamferedBox emits a closed vertical prism with 45-degree corner chamfers along Y in [y0, y1].
func (b *buildingMeshBuilder) addChamferedBox(x0, x1, y0, y1, z0, z1, bevel float64) {
	if x1 <= x0+1e-9 || y1 <= y0+1e-9 || z1 <= z0+1e-9 {
		return
	}
	maxBevel := min((x1-x0)*0.45, (z1-z0)*0.45)
	bv := min(max(bevel, 0), maxBevel)
	if bv <= 1e-6 {
		b.AddBox(x0, x1, y0, y1, z0, z1)
		return
	}

	// 8 CCW vertices in (X, -Z) horizontal plane (so going i -> i+1 has outward normal).
	// Ordered around the perimeter starting at front-left (+Z side):
	ring := [8][2]float64{
		{x0 + bv, z1}, // 0: front-left
		{x1 - bv, z1}, // 1: front-right
		{x1, z1 - bv}, // 2: right-front
		{x1, z0 + bv}, // 3: right-back
		{x1 - bv, z0}, // 4: back-right
		{x0 + bv, z0}, // 5: back-left
		{x0, z0 + bv}, // 6: left-back
		{x0, z1 - bv}, // 7: left-front
	}

	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)
	for i := range 8 {
		j := (i + 1) % 8
		ax, az := ring[i][0], ring[i][1]
		bx, bz := ring[j][0], ring[j][1]
		dx := bx - ax
		dz := bz - az
		// Outward horizontal normal for this winding is (-dz, 0, dx).
		n := scenescatter.CVecNormalize([3]float64{-dz, 0, dx})
		b.AddQuad(
			[3]float64{ax, y0, az},
			[3]float64{bx, y0, bz},
			[3]float64{bx, y1, bz},
			[3]float64{ax, y1, az},
			n,
		)
		// Top (+Y) and bottom (-Y) fan caps.
		b.AddTri([3]float64{cx, y1, cz}, [3]float64{ax, y1, az}, [3]float64{bx, y1, bz}, [3]float64{0, 1, 0})
		b.AddTri([3]float64{cx, y0, cz}, [3]float64{bx, y0, bz}, [3]float64{ax, y0, az}, [3]float64{0, -1, 0})
	}
}

// addPyramidSpire emits a closed N-sided tapered spire from y0 (radius r0) to y1 (radius r1).
func (b *buildingMeshBuilder) addPyramidSpire(cx, cz, y0, y1, rx0, rz0, rx1, rz1 float64, segs int) {
	if y1 <= y0+1e-9 || segs < 4 {
		return
	}
	for i := range segs {
		a0 := 2.0*math.Pi*(float64(i)+0.5)/float64(segs) - math.Pi/4.0
		a1 := 2.0*math.Pi*(float64(i+1)+0.5)/float64(segs) - math.Pi/4.0
		if segs == 4 {
			// Align 4-sided pyramid cleanly to X/Z axes.
			a0 = math.Pi/4.0 + float64(i)*math.Pi/2.0
			a1 = math.Pi/4.0 + float64(i+1)*math.Pi/2.0
		}
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		// For 4-sided pyramid, scale by sqrt(2) so vertices touch +/-rx, +/-rz corners.
		k := 1.0
		if segs == 4 {
			k = math.Sqrt2
		}

		p0 := [3]float64{cx + rx0*k*c0, y0, cz - rz0*k*s0}
		p1 := [3]float64{cx + rx0*k*c1, y0, cz - rz0*k*s1}
		p2 := [3]float64{cx + rx1*k*c1, y1, cz - rz1*k*s1}
		p3 := [3]float64{cx + rx1*k*c0, y1, cz - rz1*k*s0}

		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))

		if rx1 <= 1e-6 && rz1 <= 1e-6 {
			apex := [3]float64{cx, y1, cz}
			e2Apex := [3]float64{apex[0] - p0[0], apex[1] - p0[1], apex[2] - p0[2]}
			n = scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2Apex))
			b.AddTri(p0, p1, apex, n)
		} else {
			b.AddQuad(p0, p1, p2, p3, n)
			b.AddTri([3]float64{cx, y1, cz}, p3, p2, [3]float64{0, 1, 0})
		}
		b.AddTri([3]float64{cx, y0, cz}, p1, p0, [3]float64{0, -1, 0})
	}
}

type buildingSlots struct {
	facade   buildingMeshBuilder
	trim     buildingMeshBuilder
	glass    buildingMeshBuilder
	roof     buildingMeshBuilder
	emissive buildingMeshBuilder
}

// BuildBuilding generates a deterministic, multi-story procedural game building
// with a bottom-center pivot at (0, 0, 0), world-scale planar UVs (1 UV = 1m),
// crisp normals, glTF tangents, and named material slots ("facade", "trim", "glass", "roof", "emissive").
func BuildBuilding(spec BuildingSpec) (*sceneclothedit1.Scene, BuildingStats, error) {
	norm, err := resolveBuildingSpec(spec)
	if err != nil {
		return nil, BuildingStats{}, err
	}

	parts, stats, err := buildBuildingParts(norm, 1)
	if err != nil {
		return nil, BuildingStats{}, err
	}

	nodeName := "building_" + norm.style
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, BuildingStats{}, err
	}

	matNames := make(map[uint32]string, len(parts))
	for _, p := range parts {
		matNames[p.MaterialID] = p.Material.Name
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	return sc, stats, nil
}

func buildBuildingParts(norm resolvedBuildingSpec, startID uint32) ([]scenemodel.Part, BuildingStats, error) {
	rng := sceneprop.NewPropRNG(norm.seed)
	var slots buildingSlots

	switch norm.style {
	case BuildingStyleMedieval:
		buildMedievalBuilding(&slots, norm, rng)
	case BuildingStyleModern:
		buildModernBuilding(&slots, norm, rng)
	case BuildingStyleSciFi:
		buildSciFiBuilding(&slots, norm, rng)
	case BuildingStyleWarehouse:
		buildWarehouseBuilding(&slots, norm, rng)
	case BuildingStyleTower:
		buildTowerBuilding(&slots, norm, rng)
	}

	type slotDef struct {
		name      string
		builder   *buildingMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	defs := []slotDef{
		{
			name:      "facade",
			builder:   &slots.facade,
			color:     norm.facadeColor,
			roughness: norm.palette.facadeRoughness,
			metallic:  norm.palette.facadeMetallic,
		},
		{
			name:      "trim",
			builder:   &slots.trim,
			color:     norm.trimColor,
			roughness: norm.palette.trimRoughness,
			metallic:  norm.palette.trimMetallic,
		},
		{
			name:      "glass",
			builder:   &slots.glass,
			color:     norm.glassColor,
			roughness: buildingGlassRoughness,
			metallic:  buildingGlassMetallic,
		},
		{
			name:      "roof",
			builder:   &slots.roof,
			color:     norm.roofColor,
			roughness: norm.palette.roofRoughness,
			metallic:  norm.palette.roofMetallic,
		},
		{
			name:      "emissive",
			builder:   &slots.emissive,
			color:     norm.emissiveColor,
			roughness: buildingEmissiveRoughness,
			metallic:  0,
			emissive: math3d.Vec3{
				X: norm.emissiveColor.X * buildingEmissiveStrength,
				Y: norm.emissiveColor.Y * buildingEmissiveStrength,
				Z: norm.emissiveColor.Z * buildingEmissiveStrength,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := startID
	for _, sl := range defs {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, BuildingStats{}, fmt.Errorf("scene: building %s %s tangents: %w", norm.style, sl.name, err)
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
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, BuildingStats{}, fmt.Errorf("scene: building %q produced no geometry", norm.style)
	}

	stats := BuildingStats{
		Style:       norm.style,
		Roof:        norm.roof,
		Floors:      norm.floors,
		Width:       norm.width,
		Depth:       norm.depth,
		FloorHeight: norm.floorHeight,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return parts, stats, nil
}

// addWallWindow adds a framed architectural window along a vertical facade face.
// face: 0=+Z, 1=-Z, 2=+X, 3=-X. uCenter is horizontal offset along the face.
// slotBox is one axis-aligned box of a building piece and the material slot it is drawn in: facade, trim, glass, roof or emissive.
type slotBox struct {
	slot                   string
	x0, x1, y0, y1, z0, z1 float64
}

// builder returns the mesh builder of slot name.
func (s *buildingSlots) builder(name string) *buildingMeshBuilder {
	switch name {
	case "trim":
		return &s.trim
	case "glass":
		return &s.glass
	case "roof":
		return &s.roof
	case "emissive":
		return &s.emissive
	}
	return &s.facade
}

func addWallWindow(slots *buildingSlots, face int, wallCoord, uCenter, y0, y1, winW, recessD float64, lit bool, addMullion bool) {
	for _, b := range wallWindowBoxes(face, wallCoord, uCenter, y0, y1, winW, recessD, lit, addMullion) {
		slots.builder(b.slot).AddBox(b.x0, b.x1, b.y0, b.y1, b.z0, b.z1)
	}
}

// wallWindowBoxes returns the boxes addWallWindow draws, in the order it draws them: the pane, the frame, the sill and the mullions.
func wallWindowBoxes(face int, wallCoord, uCenter, y0, y1, winW, recessD float64, lit bool, addMullion bool) []slotBox {
	if winW <= 0.12 || y1 <= y0+0.12 {
		return nil
	}
	frameW := min(0.08, winW*0.12)
	sillH := min(0.08, (y1-y0)*0.08)
	sillProj := recessD * 1.4
	pane := "glass"
	if lit {
		pane = "emissive"
	}

	u0 := uCenter - winW*0.5
	u1 := uCenter + winW*0.5
	inU0 := u0 + frameW
	inU1 := u1 - frameW
	inY0 := y0 + frameW
	inY1 := y1 - frameW

	var out []slotBox
	emit := func(slot string, a0, a1, by0, by1, d0, d1 float64) {
		switch face {
		case 0: // +Z
			out = append(out, slotBox{slot, a0, a1, by0, by1, wallCoord + d0, wallCoord + d1})
		case 1: // -Z
			out = append(out, slotBox{slot, a0, a1, by0, by1, wallCoord - d1, wallCoord - d0})
		case 2: // +X
			out = append(out, slotBox{slot, wallCoord + d0, wallCoord + d1, by0, by1, a0, a1})
		case 3: // -X
			out = append(out, slotBox{slot, wallCoord - d1, wallCoord - d0, by0, by1, a0, a1})
		}
	}

	// Recessed glass/emissive pane slightly protruding past the solid core behind frame.
	emit(pane, inU0, inU1, inY0, inY1, 0, recessD*0.35)
	// Outer window frame (left, right, top) and projecting sill.
	emit("trim", u0, inU0, y0, y1, 0, recessD)
	emit("trim", inU1, u1, y0, y1, 0, recessD)
	emit("trim", inU0, inU1, inY1, y1, 0, recessD)
	emit("trim", u0-frameW*0.5, u1+frameW*0.5, y0-sillH*0.5, inY0, 0, sillProj)

	if addMullion && inU1-inU0 > 0.25 && inY1-inY0 > 0.25 {
		mullW := min(0.04, winW*0.04)
		midU := 0.5 * (inU0 + inU1)
		midY := 0.5 * (inY0 + inY1)
		emit("trim", midU-mullW*0.5, midU+mullW*0.5, inY0, inY1, recessD*0.2, recessD*0.75)
		emit("trim", inU0, inU1, midY-mullW*0.5, midY+mullW*0.5, recessD*0.2, recessD*0.75)
	}
	return out
}

// buildMedievalBuilding creates a stone-plinth medieval building with overhanging
// half-timber upper floors, exposed timber framing & diagonal braces, and pitched roof.
func buildMedievalBuilding(slots *buildingSlots, norm resolvedBuildingSpec, rng *sceneprop.PropRNG) {
	hw := norm.width * 0.5
	hd := norm.depth * 0.5
	fh := norm.floorHeight
	beamT := min(0.18, min(norm.width, norm.depth)*0.045)
	beamProj := 0.055

	// Ground floor: stone plinth base + recessed stone wall core.
	plinthH := min(0.55, fh*0.20)
	slots.trim.AddBox(-hw-0.06, hw+0.06, 0, plinthH, -hd-0.06, hd+0.06)
	slots.facade.AddBox(-hw, hw, plinthH, fh, -hd, hd)

	// Ground-floor corner stone quoins.
	quoinW := min(0.32, norm.width*0.07)
	quoinD := min(0.32, norm.depth*0.07)
	for _, sx := range []float64{-1, 1} {
		qx0, qx1 := hw-quoinW, hw+0.04
		if sx < 0 {
			qx0, qx1 = -hw-0.04, -hw+quoinW
		}
		for _, sz := range []float64{-1, 1} {
			qz0, qz1 := hd-quoinD, hd+0.04
			if sz < 0 {
				qz0, qz1 = -hd-0.04, -hd+quoinD
			}
			slots.trim.AddBox(qx0, qx1, plinthH, fh, qz0, qz1)
		}
	}

	// Ground-floor front (+Z) heavy timber doorway + stone threshold.
	doorW := min(1.35, norm.width*0.28)
	doorH := min(2.25, fh*0.74)
	slots.trim.AddBox(-doorW*0.6, doorW*0.6, 0, 0.14, hd, hd+0.32)
	slots.trim.AddBox(-doorW*0.5-0.12, -doorW*0.5, 0, doorH+0.14, hd, hd+0.14)
	slots.trim.AddBox(doorW*0.5, doorW*0.5+0.12, 0, doorH+0.14, hd, hd+0.14)
	slots.trim.AddBox(-doorW*0.5-0.16, doorW*0.5+0.16, doorH, doorH+0.18, hd, hd+0.16)
	slots.trim.AddBox(-doorW*0.5, doorW*0.5, 0.14, doorH, hd, hd+0.06)
	// Warm lantern beside the doorway.
	slots.trim.AddBox(doorW*0.5+0.20, doorW*0.5+0.36, doorH*0.78, doorH*0.92, hd, hd+0.20)
	slots.emissive.AddBox(doorW*0.5+0.22, doorW*0.5+0.34, doorH*0.62, doorH*0.78, hd+0.04, hd+0.18)

	// Ground-floor side windows.
	gwY0 := plinthH + (fh-plinthH)*0.24
	gwY1 := min(fh-0.35, gwY0+min(1.15, fh*0.38))
	gwW := min(0.95, norm.depth*0.22)
	if norm.depth >= 4.0 {
		addWallWindow(slots, 2, hw, 0, gwY0, gwY1, gwW, 0.08, false, true)
		addWallWindow(slots, 3, -hw, 0, gwY0, gwY1, gwW, 0.08, false, true)
	}

	// Upper floors with jetty overhang and exposed half-timber framing.
	curHW, curHD := hw, hd
	for f := 1; f < norm.floors; f++ {
		y0 := float64(f) * fh
		y1 := float64(f+1) * fh
		jetty := 0.0
		if f == 1 {
			jetty = min(0.24, min(norm.width, norm.depth)*0.04)
		} else if f == 2 {
			jetty = min(0.10, min(norm.width, norm.depth)*0.02)
		}
		prevHW, prevHD := curHW, curHD
		curHW += jetty
		curHD += jetty

		// Corbel brackets under the jetty overhang.
		if jetty > 1e-4 {
			corbelH := min(0.26, fh*0.10)
			nCorbelsX := max(3, int(math.Round(curHW*2/1.8)))
			for i := 0; i <= nCorbelsX; i++ {
				cx := -prevHW + float64(i)*(2*prevHW)/float64(nCorbelsX)
				slots.trim.AddBox(cx-beamT*0.45, cx+beamT*0.45, y0-corbelH, y0, prevHD, curHD)
				slots.trim.AddBox(cx-beamT*0.45, cx+beamT*0.45, y0-corbelH, y0, -curHD, -prevHD)
			}
			nCorbelsZ := max(2, int(math.Round(curHD*2/1.8)))
			for i := 0; i <= nCorbelsZ; i++ {
				cz := -prevHD + float64(i)*(2*prevHD)/float64(nCorbelsZ)
				slots.trim.AddBox(prevHW, curHW, y0-corbelH, y0, cz-beamT*0.45, cz+beamT*0.45)
				slots.trim.AddBox(-curHW, -prevHW, y0-corbelH, y0, cz-beamT*0.45, cz+beamT*0.45)
			}
		}

		// Plaster wall core for this story.
		slots.facade.AddBox(-curHW, curHW, y0, y1, -curHD, curHD)

		// Horizontal timber floor and top beams on all 4 facades.
		slots.trim.AddBox(-curHW-beamProj, curHW+beamProj, y0, y0+beamT, -curHD-beamProj, curHD+beamProj)
		slots.trim.AddBox(-curHW-beamProj, curHW+beamProj, y1-beamT, y1, -curHD-beamProj, curHD+beamProj)

		// Vertical timber posts & diagonal braces + windows on front/back (+Z/-Z).
		baysX := max(2, int(math.Round(curHW*2/2.2)))
		bayW := (2 * curHW) / float64(baysX)
		for i := 0; i <= baysX; i++ {
			px := -curHW + float64(i)*bayW
			slots.trim.AddBox(px-beamT*0.5, px+beamT*0.5, y0, y1, curHD, curHD+beamProj)
			slots.trim.AddBox(px-beamT*0.5, px+beamT*0.5, y0, y1, -curHD-beamProj, -curHD)
		}
		winY0 := y0 + fh*0.30
		winY1 := y0 + fh*0.78
		winW := min(bayW*0.56, 1.15)
		for i := range baysX {
			cx := -curHW + (float64(i)+0.5)*bayW
			litFront := rng.Float64() < 0.35
			litBack := rng.Float64() < 0.25
			addWallWindow(slots, 0, curHD, cx, winY0, winY1, winW, 0.08, litFront, true)
			addWallWindow(slots, 1, -curHD, cx, winY0, winY1, winW, 0.08, litBack, true)

			// Diagonal timber braces on outer bays.
			if i == 0 || i == baysX-1 {
				dir := 1.0
				if i == baysX-1 {
					dir = -1.0
				}
				braceLen := math.Hypot(bayW*0.8, (fh-2*beamT)*0.85)
				ax := scenescatter.CVecNormalize([3]float64{1, dir, 0})
				az := [3]float64{0, 0, 1}
				ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ax))
				slots.trim.AddOrientedBox([3]float64{cx, 0.5 * (y0 + y1), curHD + beamProj*0.5}, ax, ay, az, braceLen, beamT*0.55, beamProj)
				slots.trim.AddOrientedBox([3]float64{cx, 0.5 * (y0 + y1), -curHD - beamProj*0.5}, ax, ay, [3]float64{0, 0, -1}, braceLen, beamT*0.55, beamProj)
			}
		}

		// Vertical timber posts & windows on left/right (+X/-X).
		baysZ := max(2, int(math.Round(curHD*2/2.2)))
		bayD := (2 * curHD) / float64(baysZ)
		for i := 0; i <= baysZ; i++ {
			pz := -curHD + float64(i)*bayD
			slots.trim.AddBox(curHW, curHW+beamProj, y0, y1, pz-beamT*0.5, pz+beamT*0.5)
			slots.trim.AddBox(-curHW-beamProj, -curHW, y0, y1, pz-beamT*0.5, pz+beamT*0.5)
		}
		winWZ := min(bayD*0.54, 1.05)
		for i := range baysZ {
			cz := -curHD + (float64(i)+0.5)*bayD
			addWallWindow(slots, 2, curHW, cz, winY0, winY1, winWZ, 0.08, rng.Float64() < 0.25, true)
			addWallWindow(slots, 3, -curHW, cz, winY0, winY1, winWZ, 0.08, rng.Float64() < 0.25, true)
		}
	}

	topY := float64(norm.floors) * fh
	addBuildingRoof(slots, norm, curHW, curHD, topY, rng)
}

// buildModernBuilding creates a contemporary commercial/residential building with a
// glass storefront ground floor, recessed window bays with concrete spandrels, and rooftop HVAC.
func buildModernBuilding(slots *buildingSlots, norm resolvedBuildingSpec, rng *sceneprop.PropRNG) {
	hw := norm.width * 0.5
	hd := norm.depth * 0.5
	fh := norm.floorHeight
	recess := min(0.18, min(norm.width, norm.depth)*0.035)
	pierW := min(0.45, norm.width*0.07)

	// Ground floor: recessed glazed storefront with concrete corner piers and canopy.
	slots.glass.AddBox(-hw+recess, hw-recess, 0.12, fh-0.35, -hd+recess, hd-recess)
	// Concrete floor slab & top spandrel band for ground floor.
	slots.facade.AddBox(-hw, hw, 0, 0.12, -hd, hd)
	slots.facade.AddBox(-hw, hw, fh-0.38, fh, -hd, hd)

	// 4 structural corner piers.
	for _, sx := range []float64{-1, 1} {
		x0, x1 := hw-pierW, hw
		if sx < 0 {
			x0, x1 = -hw, -hw+pierW
		}
		for _, sz := range []float64{-1, 1} {
			z0, z1 := hd-pierW, hd
			if sz < 0 {
				z0, z1 = -hd, -hd+pierW
			}
			slots.facade.AddBox(x0, x1, 0, fh, z0, z1)
		}
	}

	// Storefront vertical mullions & horizontal transom on +Z / -Z.
	mullW := 0.07
	storeBaysX := max(3, int(math.Round(norm.width/1.8)))
	spanX := 2 * (hw - pierW)
	for i := 0; i <= storeBaysX; i++ {
		mx := -(hw - pierW) + float64(i)*spanX/float64(storeBaysX)
		slots.trim.AddBox(mx-mullW*0.5, mx+mullW*0.5, 0.12, fh-0.38, hd-recess-0.02, hd-0.02)
		slots.trim.AddBox(mx-mullW*0.5, mx+mullW*0.5, 0.12, fh-0.38, -hd+0.02, -hd+recess+0.02)
	}
	// Storefront horizontal transom bar.
	transomY := min(2.35, fh*0.72)
	slots.trim.AddBox(-hw+pierW, hw-pierW, transomY-0.04, transomY+0.04, hd-recess-0.02, hd-0.02)
	slots.trim.AddBox(-hw+pierW, hw-pierW, transomY-0.04, transomY+0.04, -hd+0.02, -hd+recess+0.02)

	// Storefront entrance canopy on +Z and backlit sign strip.
	canopyW := min(norm.width*0.48, 3.6)
	slots.trim.AddBox(-canopyW*0.5, canopyW*0.5, transomY+0.08, transomY+0.24, hd-0.02, hd+0.85)
	slots.emissive.AddBox(-canopyW*0.42, canopyW*0.42, transomY+0.12, transomY+0.20, hd+0.85, hd+0.89)

	// Storefront side mullions (+X / -X).
	storeBaysZ := max(2, int(math.Round(norm.depth/1.8)))
	spanZ := 2 * (hd - pierW)
	for i := 0; i <= storeBaysZ; i++ {
		mz := -(hd - pierW) + float64(i)*spanZ/float64(storeBaysZ)
		slots.trim.AddBox(hw-recess-0.02, hw-0.02, 0.12, fh-0.38, mz-mullW*0.5, mz+mullW*0.5)
		slots.trim.AddBox(-hw+0.02, -hw+recess+0.02, 0.12, fh-0.38, mz-mullW*0.5, mz+mullW*0.5)
	}

	// Upper floors: concrete spandrels + recessed window bays with piers and mullions.
	baysX := max(2, int(math.Round(norm.width/2.0)))
	baysZ := max(2, int(math.Round(norm.depth/2.0)))
	spandrelBot := fh * 0.28
	spandrelTop := fh * 0.14
	for f := 1; f < norm.floors; f++ {
		y0 := float64(f) * fh
		y1 := float64(f+1) * fh
		winY0 := y0 + spandrelBot
		winY1 := y1 - spandrelTop

		// Recessed inner building core for the glazed zone.
		slots.facade.AddBox(-hw+recess, hw-recess, winY0, winY1, -hd+recess, hd-recess)
		// Concrete spandrel bands (lower & upper) flush with outer facade.
		slots.facade.AddBox(-hw, hw, y0, winY0, -hd, hd)
		slots.facade.AddBox(-hw, hw, winY1, y1, -hd, hd)
		// Subtle trim drip-edge along top of lower spandrel.
		slots.trim.AddBox(-hw-0.02, hw+0.02, winY0-0.05, winY0, -hd-0.02, hd+0.02)

		// Vertical concrete piers between window bays along X and Z.
		bayW := norm.width / float64(baysX)
		pierSep := min(0.32, bayW*0.18)
		for i := 0; i <= baysX; i++ {
			px := -hw + float64(i)*bayW
			p0 := max(-hw, px-pierSep*0.5)
			p1 := min(hw, px+pierSep*0.5)
			slots.facade.AddBox(p0, p1, winY0, winY1, hd-recess, hd)
			slots.facade.AddBox(p0, p1, winY0, winY1, -hd, -hd+recess)
		}
		for i := range baysX {
			cx := -hw + (float64(i)+0.5)*bayW
			w := bayW - pierSep - 0.04
			addWallWindow(slots, 0, hd-recess, cx, winY0, winY1, w, recess*0.85, rng.Float64() < 0.30, true)
			addWallWindow(slots, 1, -hd+recess, cx, winY0, winY1, w, recess*0.85, rng.Float64() < 0.25, true)
		}

		bayD := norm.depth / float64(baysZ)
		pierSepZ := min(0.32, bayD*0.18)
		for i := 0; i <= baysZ; i++ {
			pz := -hd + float64(i)*bayD
			p0 := max(-hd, pz-pierSepZ*0.5)
			p1 := min(hd, pz+pierSepZ*0.5)
			slots.facade.AddBox(hw-recess, hw, winY0, winY1, p0, p1)
			slots.facade.AddBox(-hw, -hw+recess, winY0, winY1, p0, p1)
		}
		for i := range baysZ {
			cz := -hd + (float64(i)+0.5)*bayD
			w := bayD - pierSepZ - 0.04
			addWallWindow(slots, 2, hw-recess, cz, winY0, winY1, w, recess*0.85, rng.Float64() < 0.25, true)
			addWallWindow(slots, 3, -hw+recess, cz, winY0, winY1, w, recess*0.85, rng.Float64() < 0.25, true)
		}
	}

	topY := float64(norm.floors) * fh
	addBuildingRoof(slots, norm, hw, hd, topY, rng)
}

// buildSciFiBuilding creates a chamfered armored-hull sci-fi structure with
// glowing emissive window/accent strips and rooftop antenna/vent modules.
func buildSciFiBuilding(slots *buildingSlots, norm resolvedBuildingSpec, rng *sceneprop.PropRNG) {
	hw := norm.width * 0.5
	hd := norm.depth * 0.5
	fh := norm.floorHeight
	bevel := min(0.85, min(norm.width, norm.depth)*0.14)

	// Ground armored foundation collar.
	baseH := min(0.45, fh*0.16)
	slots.trim.addChamferedBox(-hw-0.12, hw+0.12, 0, baseH, -hd-0.12, hd+0.12, bevel+0.06)

	// Airlock blast-door entrance on +Z ground floor.
	doorW := min(2.2, norm.width*0.34)
	doorH := min(2.6, fh*0.80)
	slots.trim.AddBox(-doorW*0.5-0.28, -doorW*0.5, 0, doorH+0.22, hd-0.05, hd+0.26)
	slots.trim.AddBox(doorW*0.5, doorW*0.5+0.28, 0, doorH+0.22, hd-0.05, hd+0.26)
	slots.trim.AddBox(-doorW*0.5-0.32, doorW*0.5+0.32, doorH, doorH+0.28, hd-0.05, hd+0.30)
	slots.facade.AddBox(-doorW*0.5, doorW*0.5, 0.08, doorH, hd-0.04, hd+0.08)
	// Glowing airlock arch accent strip.
	slots.emissive.AddBox(-doorW*0.48, doorW*0.48, doorH+0.08, doorH+0.18, hd+0.30, hd+0.34)

	for f := 0; f < norm.floors; f++ {
		y0 := float64(f) * fh
		y1 := float64(f+1) * fh
		if f == 0 {
			y0 = baseH
		}

		// Slight stepped inward armor taper on upper half of tall sci-fi buildings.
		taper := 0.0
		if norm.floors >= 5 && f >= norm.floors/2 {
			taper = min(0.30, min(norm.width, norm.depth)*0.04)
		}
		fhw := hw - taper
		fhd := hd - taper
		fbv := max(0.20, bevel-taper*0.5)

		// Main chamfered armored hull block.
		slots.facade.addChamferedBox(-fhw, fhw, y0, y1, -fhd, fhd, fbv)
		// Armored floor collar band.
		slots.trim.addChamferedBox(-fhw-0.06, fhw+0.06, y1-0.20, y1, -fhd-0.06, fhd+0.06, fbv+0.03)

		// Vertical armor ribs flanking the chamfered faces.
		ribW := min(0.24, min(norm.width, norm.depth)*0.04)
		ribD := 0.14
		ribX := fhw - fbv - ribW*0.5
		if ribX > 0.3 {
			for _, sx := range []float64{-1, 1} {
				slots.trim.AddBox(sx*ribX-ribW*0.5, sx*ribX+ribW*0.5, y0, y1, fhd, fhd+ribD)
				slots.trim.AddBox(sx*ribX-ribW*0.5, sx*ribX+ribW*0.5, y0, y1, -fhd-ribD, -fhd)
			}
		}
		ribZ := fhd - fbv - ribW*0.5
		if ribZ > 0.3 {
			for _, sz := range []float64{-1, 1} {
				slots.trim.AddBox(fhw, fhw+ribD, y0, y1, sz*ribZ-ribW*0.5, sz*ribZ+ribW*0.5)
				slots.trim.AddBox(-fhw-ribD, -fhw, y0, y1, sz*ribZ-ribW*0.5, sz*ribZ+ribW*0.5)
			}
		}

		// Horizontal dark glass viewport strip + glowing emissive strip.
		if f > 0 || norm.floors == 1 {
			stripY0 := y0 + (y1-y0)*0.36
			stripY1 := y0 + (y1-y0)*0.68
			emY0 := stripY0 - 0.11
			emY1 := stripY0 - 0.03
			spanX := max(0.5, fhw-fbv-ribW-0.12)
			spanZ := max(0.5, fhd-fbv-ribW-0.12)

			// Front & back viewport strips.
			slots.glass.AddBox(-spanX, spanX, stripY0, stripY1, fhd, fhd+0.05)
			slots.glass.AddBox(-spanX, spanX, stripY0, stripY1, -fhd-0.05, -fhd)
			// Left & right viewport strips.
			slots.glass.AddBox(fhw, fhw+0.05, stripY0, stripY1, -spanZ, spanZ)
			slots.glass.AddBox(-fhw-0.05, -fhw, stripY0, stripY1, -spanZ, spanZ)

			// Emissive accent strips below viewports.
			if f%2 == 1 || norm.floors <= 2 || rng.Float64() < 0.65 {
				slots.emissive.AddBox(-spanX, spanX, emY0, emY1, fhd, fhd+0.07)
				slots.emissive.AddBox(-spanX, spanX, emY0, emY1, -fhd-0.07, -fhd)
				slots.emissive.AddBox(fhw, fhw+0.07, emY0, emY1, -spanZ, spanZ)
				slots.emissive.AddBox(-fhw-0.07, -fhw, emY0, emY1, -spanZ, spanZ)
			}
		}
	}

	topTaper := 0.0
	if norm.floors >= 5 {
		topTaper = min(0.30, min(norm.width, norm.depth)*0.04)
	}
	topY := float64(norm.floors) * fh
	addBuildingRoof(slots, norm, hw-topTaper, hd-topTaper, topY, rng)
}

// buildWarehouseBuilding creates an industrial warehouse with exterior steel pilasters,
// a recessed loading dock door with roll-up slats, high clerestory windows, and low-pitch roof.
func buildWarehouseBuilding(slots *buildingSlots, norm resolvedBuildingSpec, rng *sceneprop.PropRNG) {
	hw := norm.width * 0.5
	hd := norm.depth * 0.5
	fh := norm.floorHeight
	totalH := float64(norm.floors) * fh

	// Foundation curb + main industrial body.
	curbH := min(0.40, fh*0.14)
	slots.trim.AddBox(-hw-0.05, hw+0.05, 0, curbH, -hd-0.05, hd+0.05)
	slots.facade.AddBox(-hw, hw, curbH, totalH, -hd, hd)

	// Exterior steel structural pilasters along all 4 walls.
	pilW := min(0.28, min(norm.width, norm.depth)*0.045)
	pilD := 0.14
	baysX := max(3, int(math.Round(norm.width/2.8)))
	for i := 0; i <= baysX; i++ {
		px := -hw + float64(i)*norm.width/float64(baysX)
		slots.trim.AddBox(px-pilW*0.5, px+pilW*0.5, 0, totalH, hd, hd+pilD)
		slots.trim.AddBox(px-pilW*0.5, px+pilW*0.5, 0, totalH, -hd-pilD, -hd)
	}
	baysZ := max(2, int(math.Round(norm.depth/2.8)))
	for i := 0; i <= baysZ; i++ {
		pz := -hd + float64(i)*norm.depth/float64(baysZ)
		slots.trim.AddBox(hw, hw+pilD, 0, totalH, pz-pilW*0.5, pz+pilW*0.5)
		slots.trim.AddBox(-hw-pilD, -hw, 0, totalH, pz-pilW*0.5, pz+pilW*0.5)
	}

	// Horizontal steel belt courses between stories.
	for f := 1; f <= norm.floors; f++ {
		y := float64(f) * fh
		slots.trim.AddBox(-hw-pilD*0.6, hw+pilD*0.6, y-0.14, y, -hd-pilD*0.6, hd+pilD*0.6)
	}

	// Wide loading dock roll-up door on +Z ground floor.
	dockW := min(3.4, norm.width*0.44)
	dockH := min(2.9, fh*0.86)
	// Concrete loading dock apron and rubber bumpers.
	slots.trim.AddBox(-dockW*0.58, dockW*0.58, 0, 0.18, hd, hd+0.70)
	slots.trim.AddBox(-dockW*0.5-0.18, -dockW*0.5, 0.18, dockH+0.18, hd, hd+0.20)
	slots.trim.AddBox(dockW*0.5, dockW*0.5+0.18, 0.18, dockH+0.18, hd, hd+0.20)
	slots.trim.AddBox(-dockW*0.5-0.22, dockW*0.5+0.22, dockH, dockH+0.22, hd, hd+0.22)
	// Ribbed roll-up door slats.
	slats := 7
	slatH := (dockH - 0.18) / float64(slats)
	for i := range slats {
		sy0 := 0.18 + float64(i)*slatH
		sy1 := sy0 + slatH*0.82
		slots.trim.AddBox(-dockW*0.48, dockW*0.48, sy0, sy1, hd, hd+0.08)
	}
	// Steel loading awning & glowing safety light bar above dock.
	slots.trim.AddBox(-dockW*0.56, dockW*0.56, dockH+0.22, dockH+0.34, hd, hd+0.95)
	slots.emissive.AddBox(-dockW*0.30, dockW*0.30, dockH+0.10, dockH+0.18, hd+0.22, hd+0.26)

	// High clerestory window bands on upper zone of top floor (and intermediate floors).
	bayW := norm.width / float64(baysX)
	bayD := norm.depth / float64(baysZ)
	for f := 0; f < norm.floors; f++ {
		if f == 0 && norm.floors > 1 {
			continue
		}
		yBase := float64(f) * fh
		clY0 := yBase + fh*0.60
		clY1 := yBase + fh*0.86
		for i := range baysX {
			cx := -hw + (float64(i)+0.5)*bayW
			w := max(0.3, bayW-pilW-0.24)
			if f > 0 || math.Abs(cx) > dockW*0.55 {
				addWallWindow(slots, 0, hd, cx, clY0, clY1, w, 0.08, rng.Float64() < 0.25, true)
			}
			addWallWindow(slots, 1, -hd, cx, clY0, clY1, w, 0.08, rng.Float64() < 0.25, true)
		}
		for i := range baysZ {
			cz := -hd + (float64(i)+0.5)*bayD
			w := max(0.3, bayD-pilW-0.24)
			addWallWindow(slots, 2, hw, cz, clY0, clY1, w, 0.08, rng.Float64() < 0.25, true)
			addWallWindow(slots, 3, -hw, cz, clY0, clY1, w, 0.08, rng.Float64() < 0.25, true)
		}
	}

	addBuildingRoof(slots, norm, hw, hd, totalH, rng)
}

// buildTowerBuilding creates a watchtower/belltower with stepped stone plinth,
// corner buttresses, narrow slit/belfry windows, corbeled battlement gallery, and crenellations/spire.
func buildTowerBuilding(slots *buildingSlots, norm resolvedBuildingSpec, rng *sceneprop.PropRNG) {
	hw := norm.width * 0.5
	hd := norm.depth * 0.5
	fh := norm.floorHeight
	totalH := float64(norm.floors) * fh

	// Stepped stone base plinth.
	p1H := min(0.65, fh*0.24)
	p2H := min(0.40, fh*0.15)
	slots.trim.AddBox(-hw-0.22, hw+0.22, 0, p1H, -hd-0.22, hd+0.22)
	slots.trim.AddBox(-hw-0.11, hw+0.11, p1H, p1H+p2H, -hd-0.11, hd+0.11)

	// Main stone tower shaft.
	slots.facade.AddBox(-hw, hw, p1H+p2H, totalH, -hd, hd)

	// Corner stone buttresses rising up the tower shaft.
	butW := min(0.45, min(norm.width, norm.depth)*0.11)
	butProj := min(0.18, butW*0.45)
	for _, sx := range []float64{-1, 1} {
		x0, x1 := hw-butW, hw+butProj
		if sx < 0 {
			x0, x1 = -hw-butProj, -hw+butW
		}
		for _, sz := range []float64{-1, 1} {
			z0, z1 := hd-butW, hd+butProj
			if sz < 0 {
				z0, z1 = -hd-butProj, -hd+butW
			}
			slots.trim.AddBox(x0, x1, p1H, totalH-0.35, z0, z1)
		}
	}

	// Ground-floor fortified arched entry doorway on +Z.
	doorW := min(1.30, norm.width*0.32)
	doorH := min(2.20, fh*0.72)
	slots.trim.AddBox(-doorW*0.5-0.16, doorW*0.5+0.16, 0, doorH+0.20, hd, hd+0.18)
	slots.trim.AddBox(-doorW*0.44, doorW*0.44, 0.10, doorH, hd+0.16, hd+0.22)

	// Story stringcourses and narrow watch/belfry windows on all 4 faces.
	for f := 1; f < norm.floors; f++ {
		y0 := float64(f) * fh
		slots.trim.AddBox(-hw-0.08, hw+0.08, y0-0.10, y0+0.06, -hd-0.08, hd+0.08)

		isTop := f == norm.floors-1
		winW := min(0.65, min(norm.width, norm.depth)*0.16)
		if isTop {
			winW = min(1.05, min(norm.width, norm.depth)*0.24)
		}
		winY0 := y0 + fh*0.28
		winY1 := y0 + fh*0.78
		lit := isTop || rng.Float64() < 0.35
		addWallWindow(slots, 0, hd, 0, winY0, winY1, winW, 0.10, lit, isTop)
		addWallWindow(slots, 1, -hd, 0, winY0, winY1, winW, 0.10, lit, isTop)
		addWallWindow(slots, 2, hw, 0, winY0, winY1, winW, 0.10, lit, isTop)
		addWallWindow(slots, 3, -hw, 0, winY0, winY1, winW, 0.10, lit, isTop)
	}
	// Ensure single-floor tower still has watch windows + glow.
	if norm.floors == 1 {
		winW := min(0.75, min(norm.width, norm.depth)*0.20)
		addWallWindow(slots, 1, -hd, 0, fh*0.35, fh*0.75, winW, 0.10, true, false)
		addWallWindow(slots, 2, hw, 0, fh*0.35, fh*0.75, winW, 0.10, false, false)
		addWallWindow(slots, 3, -hw, 0, fh*0.35, fh*0.75, winW, 0.10, false, false)
	}

	// Corbeled upper battlement gallery overhang.
	galOver := min(0.32, min(norm.width, norm.depth)*0.08)
	corbelH := 0.30
	galHW := hw + galOver
	galHD := hd + galOver
	slots.trim.AddBox(-galHW, galHW, totalH-0.12, totalH+0.12, -galHD, galHD)
	// Corbel stone teeth supporting the gallery.
	nX := max(3, int(math.Round(norm.width/0.9)))
	for i := 0; i <= nX; i++ {
		cx := -hw + float64(i)*norm.width/float64(nX)
		slots.trim.AddBox(cx-0.10, cx+0.10, totalH-0.12-corbelH, totalH-0.12, hd, galHD)
		slots.trim.AddBox(cx-0.10, cx+0.10, totalH-0.12-corbelH, totalH-0.12, -galHD, -hd)
	}
	nZ := max(3, int(math.Round(norm.depth/0.9)))
	for i := 0; i <= nZ; i++ {
		cz := -hd + float64(i)*norm.depth/float64(nZ)
		slots.trim.AddBox(hw, galHW, totalH-0.12-corbelH, totalH-0.12, cz-0.10, cz+0.10)
		slots.trim.AddBox(-galHW, -hw, totalH-0.12-corbelH, totalH-0.12, cz-0.10, cz+0.10)
	}

	// Crenellations around the battlement deck for flat and spire roofs.
	if norm.roof == BuildingRoofFlat || norm.roof == BuildingRoofSpire {
		addTowerCrenellations(slots, galHW, galHD, totalH+0.12)
	}

	addBuildingRoof(slots, norm, galHW, galHD, totalH+0.12, rng)
}

func addTowerCrenellations(slots *buildingSlots, hw, hd, yBase float64) {
	parapetH := 0.45
	parapetT := 0.24
	merlonH := 0.50

	// Continuous lower parapet ring.
	slots.facade.AddBox(-hw, hw, yBase, yBase+parapetH, hd-parapetT, hd)
	slots.facade.AddBox(-hw, hw, yBase, yBase+parapetH, -hd, -hd+parapetT)
	slots.facade.AddBox(hw-parapetT, hw, yBase, yBase+parapetH, -hd+parapetT, hd-parapetT)
	slots.facade.AddBox(-hw, -hw+parapetT, yBase, yBase+parapetH, -hd+parapetT, hd-parapetT)

	// Corner merlons + evenly spaced side merlons.
	mY0 := yBase + parapetH
	mY1 := mY0 + merlonH
	capH := 0.08

	addMerlon := func(x0, x1, z0, z1 float64) {
		slots.facade.AddBox(x0, x1, mY0, mY1, z0, z1)
		slots.trim.AddBox(x0-0.02, x1+0.02, mY1, mY1+capH, z0-0.02, z1+0.02)
	}

	countX := max(3, int(math.Round(hw*2/1.1)))
	stepX := (hw * 2) / float64(countX)
	for i := range countX {
		x0 := -hw + float64(i)*stepX + stepX*0.14
		x1 := -hw + float64(i+1)*stepX - stepX*0.14
		addMerlon(x0, x1, hd-parapetT, hd)
		addMerlon(x0, x1, -hd, -hd+parapetT)
	}
	countZ := max(3, int(math.Round(hd*2/1.1)))
	stepZ := (hd * 2) / float64(countZ)
	for i := 1; i < countZ-1; i++ {
		z0 := -hd + float64(i)*stepZ + stepZ*0.14
		z1 := -hd + float64(i+1)*stepZ - stepZ*0.14
		addMerlon(hw-parapetT, hw, z0, z1)
		addMerlon(-hw, -hw+parapetT, z0, z1)
	}
}

// addBuildingRoof emits the chosen roof silhouette (flat, gable, hip, spire) and style rooftop details.
func addBuildingRoof(slots *buildingSlots, norm resolvedBuildingSpec, hw, hd, yBase float64, rng *sceneprop.PropRNG) {
	switch norm.roof {
	case BuildingRoofGable:
		pitchRatio := 0.48
		if norm.style == BuildingStyleWarehouse {
			pitchRatio = 0.22
		} else if norm.style == BuildingStyleMedieval {
			pitchRatio = 0.62
		}
		ridgeH := max(0.8, hd*pitchRatio)
		overhang := min(0.35, min(hw, hd)*0.12)
		deckT := 0.16
		slopeLen := math.Hypot(hd, ridgeH)
		cosP := hd / slopeLen
		deckVert := deckT / max(cosP, 0.25)

		// Gable triangular end walls (-X and +X).
		slots.facade.AddTri([3]float64{-hw, yBase, -hd}, [3]float64{-hw, yBase, hd}, [3]float64{-hw, yBase + ridgeH, 0}, [3]float64{-1, 0, 0})
		slots.facade.AddTri([3]float64{hw, yBase, hd}, [3]float64{hw, yBase, -hd}, [3]float64{hw, yBase + ridgeH, 0}, [3]float64{1, 0, 0})
		// Flat ceiling closure at yBase.
		slots.roof.AddQuad([3]float64{-hw, yBase, -hd}, [3]float64{hw, yBase, -hd}, [3]float64{hw, yBase, hd}, [3]float64{-hw, yBase, hd}, [3]float64{0, -1, 0})

		eaveZ := hd + overhang
		eaveY := yBase - overhang*(ridgeH/hd)
		frontSlope := [4][2]float64{
			{0, yBase + ridgeH},
			{eaveZ, eaveY},
			{eaveZ, eaveY + deckVert},
			{0, yBase + ridgeH + deckVert},
		}
		backSlope := [4][2]float64{
			{-eaveZ, eaveY},
			{0, yBase + ridgeH},
			{0, yBase + ridgeH + deckVert},
			{-eaveZ, eaveY + deckVert},
		}
		slots.roof.AddExtrudedQuadX(-hw-overhang, hw+overhang, frontSlope)
		slots.roof.AddExtrudedQuadX(-hw-overhang, hw+overhang, backSlope)

		// Ridge cap & eave fascia boards.
		slots.trim.AddBox(-hw-overhang, hw+overhang, yBase+ridgeH+deckVert-0.02, yBase+ridgeH+deckVert+0.12, -0.10, 0.10)
		slots.trim.AddBox(-hw-overhang, hw+overhang, eaveY, eaveY+deckVert, eaveZ, eaveZ+0.06)
		slots.trim.AddBox(-hw-overhang, hw+overhang, eaveY, eaveY+deckVert, -eaveZ-0.06, -eaveZ)

		// Style rooftop accent on gable roofs: chimney for medieval, ridge vent monitor for warehouse.
		if norm.style == BuildingStyleMedieval {
			cx := hw * (0.35 + rng.RangeF(-0.1, 0.1))
			cz := -hd * 0.35
			slots.trim.AddBox(cx-0.32, cx+0.32, yBase+ridgeH*0.45, yBase+ridgeH+0.95, cz-0.32, cz+0.32)
			slots.trim.AddBox(cx-0.40, cx+0.40, yBase+ridgeH+0.95, yBase+ridgeH+1.08, cz-0.40, cz+0.40)
		} else if norm.style == BuildingStyleWarehouse {
			ventW := hw * 0.55
			slots.trim.AddBox(-ventW, ventW, yBase+ridgeH+deckVert, yBase+ridgeH+deckVert+0.55, -0.35, 0.35)
			slots.roof.AddBox(-ventW-0.12, ventW+0.12, yBase+ridgeH+deckVert+0.55, yBase+ridgeH+deckVert+0.68, -0.48, 0.48)
		}

	case BuildingRoofHip:
		overhang := min(0.32, min(hw, hd)*0.11)
		ew := hw + overhang
		ed := hd + overhang
		ridgeH := max(0.85, min(hw, hd)*0.52)

		// Fascia collar at eave base.
		slots.trim.AddBox(-ew, ew, yBase-0.12, yBase, -ed, ed)

		pFL := [3]float64{-ew, yBase, ed}
		pFR := [3]float64{ew, yBase, ed}
		pBR := [3]float64{ew, yBase, -ed}
		pBL := [3]float64{-ew, yBase, -ed}
		// Underside soffit.
		slots.roof.AddQuad(pBL, pBR, pFR, pFL, [3]float64{0, -1, 0})

		if ew >= ed+0.05 {
			rHalf := ew - ed
			rL := [3]float64{-rHalf, yBase + ridgeH, 0}
			rR := [3]float64{rHalf, yBase + ridgeH, 0}
			// Front (+Z), Back (-Z), Right (+X), Left (-X).
			slots.roof.AddQuad(pFL, pFR, rR, rL, [3]float64{0, ed, ridgeH})
			slots.roof.AddQuad(pBR, pBL, rL, rR, [3]float64{0, ed, -ridgeH})
			slots.roof.AddTri(pFR, pBR, rR, [3]float64{ridgeH, ed, 0})
			slots.roof.AddTri(pBL, pFL, rL, [3]float64{-ridgeH, ed, 0})
			slots.trim.AddBox(-rHalf-0.06, rHalf+0.06, yBase+ridgeH-0.02, yBase+ridgeH+0.10, -0.08, 0.08)
		} else if ed >= ew+0.05 {
			rHalf := ed - ew
			rF := [3]float64{0, yBase + ridgeH, rHalf}
			rB := [3]float64{0, yBase + ridgeH, -rHalf}
			slots.roof.AddQuad(pFR, pBR, rB, rF, [3]float64{ridgeH, ew, 0})
			slots.roof.AddQuad(pBL, pFL, rF, rB, [3]float64{-ridgeH, ew, 0})
			slots.roof.AddTri(pFL, pFR, rF, [3]float64{0, ew, ridgeH})
			slots.roof.AddTri(pBR, pBL, rB, [3]float64{0, ew, -ridgeH})
			slots.trim.AddBox(-0.08, 0.08, yBase+ridgeH-0.02, yBase+ridgeH+0.10, -rHalf-0.06, rHalf+0.06)
		} else {
			apex := [3]float64{0, yBase + ridgeH, 0}
			slots.roof.AddTri(pFL, pFR, apex, [3]float64{0, ed, ridgeH})
			slots.roof.AddTri(pFR, pBR, apex, [3]float64{ridgeH, ew, 0})
			slots.roof.AddTri(pBR, pBL, apex, [3]float64{0, ed, -ridgeH})
			slots.roof.AddTri(pBL, pFL, apex, [3]float64{-ridgeH, ew, 0})
		}

	case BuildingRoofSpire:
		// Recessed base collar + steep octagonal spire + finial + glowing beacon tip.
		baseScale := 0.86
		if norm.style == BuildingStyleTower {
			baseScale = 0.78
		}
		rx := hw * baseScale
		rz := hd * baseScale
		spireH := max(2.2, min(norm.width, norm.depth)*0.95)
		slots.roof.AddBox(-hw*0.92, hw*0.92, yBase, yBase+0.18, -hd*0.92, hd*0.92)
		slots.trim.AddBox(-rx*0.95, rx*0.95, yBase+0.18, yBase+0.34, -rz*0.95, rz*0.95)
		slots.roof.addPyramidSpire(0, 0, yBase+0.34, yBase+0.34+spireH, rx, rz, 0, 0, 8)
		// Finial mast + glowing beacon orb.
		tipY := yBase + 0.34 + spireH
		slots.trim.AddCylinder(0, 0, tipY-0.05, tipY+0.65, 0.055, 8)
		slots.emissive.AddBox(-0.11, 0.11, tipY+0.62, tipY+0.84, -0.11, 0.11)

	default: // flat
		parapetH := 0.55
		parapetT := min(0.26, min(hw, hd)*0.10)
		// Roof membrane slab.
		slots.roof.AddBox(-hw, hw, yBase, yBase+0.12, -hd, hd)

		if norm.style != BuildingStyleTower {
			// Perimeter parapet walls + metal coping cap.
			pY0 := yBase + 0.12
			pY1 := pY0 + parapetH
			slots.facade.AddBox(-hw, hw, pY0, pY1, hd-parapetT, hd)
			slots.facade.AddBox(-hw, hw, pY0, pY1, -hd, -hd+parapetT)
			slots.facade.AddBox(hw-parapetT, hw, pY0, pY1, -hd+parapetT, hd-parapetT)
			slots.facade.AddBox(-hw, -hw+parapetT, pY0, pY1, -hd+parapetT, hd-parapetT)

			capH := 0.07
			slots.trim.AddBox(-hw-0.03, hw+0.03, pY1, pY1+capH, hd-parapetT-0.03, hd+0.03)
			slots.trim.AddBox(-hw-0.03, hw+0.03, pY1, pY1+capH, -hd-0.03, -hd+parapetT+0.03)
			slots.trim.AddBox(hw-parapetT-0.03, hw+0.03, pY1, pY1+capH, -hd+parapetT, hd-parapetT)
			slots.trim.AddBox(-hw-0.03, -hw+parapetT+0.03, pY1, pY1+capH, -hd+parapetT, hd-parapetT)
		}

		deckY := yBase + 0.12
		switch norm.style {
		case BuildingStyleSciFi:
			// Rooftop vent modules + communications antenna with glowing beacon.
			ventW := min(hw*0.42, 1.8)
			ventD := min(hd*0.38, 1.4)
			vx := -hw * 0.30
			vz := -hd * 0.22
			slots.trim.addChamferedBox(vx-ventW*0.5, vx+ventW*0.5, deckY, deckY+0.95, vz-ventD*0.5, vz+ventD*0.5, 0.18)
			slots.emissive.AddBox(vx-ventW*0.38, vx+ventW*0.38, deckY+0.68, deckY+0.78, vz+ventD*0.5, vz+ventD*0.5+0.04)

			// Second smaller vent pod.
			vx2 := hw * 0.30
			vz2 := hd * 0.18
			slots.trim.addChamferedBox(vx2-ventW*0.35, vx2+ventW*0.35, deckY, deckY+0.65, vz2-ventD*0.35, vz2+ventD*0.35, 0.12)

			// Antenna mast + sensor fins + emissive beacon.
			ax := hw * 0.32
			az := -hd * 0.28
			mastH := max(1.8, norm.floorHeight*0.85)
			slots.trim.AddBox(ax-0.28, ax+0.28, deckY, deckY+0.35, az-0.28, az+0.28)
			slots.trim.AddCylinder(ax, az, deckY+0.35, deckY+0.35+mastH, 0.06, 8)
			slots.trim.AddBox(ax-0.45, ax+0.45, deckY+0.35+mastH*0.55, deckY+0.35+mastH*0.62, az-0.04, az+0.04)
			slots.emissive.AddBox(ax-0.10, ax+0.10, deckY+0.35+mastH, deckY+0.55+mastH, az-0.10, az+0.10)

		case BuildingStyleTower:
			// Central rooftop watch hatch + beacon brazier.
			slots.trim.AddBox(-0.55, 0.55, deckY, deckY+0.55, -0.55, 0.55)
			slots.emissive.AddBox(-0.22, 0.22, deckY+0.55, deckY+0.82, -0.22, 0.22)

		default: // modern, medieval, warehouse on flat roof -> HVAC box + rooftop penthouse
			hvacW := min(hw*0.55, 2.2)
			hvacD := min(hd*0.48, 1.7)
			hx := hw*0.26 + rng.RangeF(-0.15, 0.15)*min(hw, 2.0)
			hz := -hd*0.18 + rng.RangeF(-0.12, 0.12)*min(hd, 2.0)
			hx = clampBuildingF(hx, -hw+parapetT+hvacW*0.5+0.15, hw-parapetT-hvacW*0.5-0.15)
			hz = clampBuildingF(hz, -hd+parapetT+hvacD*0.5+0.15, hd-parapetT-hvacD*0.5-0.15)

			slots.trim.AddBox(hx-hvacW*0.5, hx+hvacW*0.5, deckY, deckY+0.95, hz-hvacD*0.5, hz+hvacD*0.5)
			// Exhaust fan shroud on top of HVAC unit.
			fanR := min(hvacW, hvacD) * 0.26
			slots.roof.AddCylinder(hx, hz, deckY+0.95, deckY+1.14, fanR, 12)

			// Rooftop stair access penthouse on opposite side if roof is wide enough.
			if hw >= 3.0 && hd >= 2.4 {
				phW := min(hw*0.44, 2.0)
				phD := min(hd*0.44, 1.8)
				px := -hw*0.34 + 0.1
				pz := hd * 0.15
				px = clampBuildingF(px, -hw+parapetT+phW*0.5+0.15, hw-parapetT-phW*0.5-0.15)
				pz = clampBuildingF(pz, -hd+parapetT+phD*0.5+0.15, hd-parapetT-phD*0.5-0.15)
				slots.facade.AddBox(px-phW*0.5, px+phW*0.5, deckY, deckY+1.65, pz-phD*0.5, pz+phD*0.5)
				slots.trim.AddBox(px-phW*0.5-0.06, px+phW*0.5+0.06, deckY+1.65, deckY+1.77, pz-phD*0.5-0.06, pz+phD*0.5+0.06)
			}
		}
	}
}

func clampBuildingF(v, lo, hi float64) float64 {
	if lo > hi {
		return 0.5 * (lo + hi)
	}
	return max(lo, min(hi, v))
}

// PlanCityBlock deterministically plans a street-aligned NxM city block of varied
// seeded buildings, returning each lot's placement and BuildingSpec.
func PlanCityBlock(spec CityBlockSpec) ([]CityBlockLot, float64, error) {
	if spec.Cols < 1 || spec.Cols > MaxCityBlockGrid {
		return nil, 0, fmt.Errorf("scene: city block cols must be between 1 and %d, got %d", MaxCityBlockGrid, spec.Cols)
	}
	if spec.Rows < 1 || spec.Rows > MaxCityBlockGrid {
		return nil, 0, fmt.Errorf("scene: city block rows must be between 1 and %d, got %d", MaxCityBlockGrid, spec.Rows)
	}
	spacing := spec.Spacing
	if spacing == 0 {
		spacing = DefaultBuildingSpacing
	}
	if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0 || spacing > 50 {
		return nil, 0, fmt.Errorf("scene: city block spacing must be between 0 and 50 metres, got %v", spec.Spacing)
	}

	baseSpec := spec.Base
	if spec.Mixed && strings.TrimSpace(baseSpec.Style) == "" {
		baseSpec.Style = DefaultBuildingStyle
	}
	baseNorm, err := resolveBuildingSpec(baseSpec)
	if err != nil {
		return nil, 0, err
	}

	rng := sceneprop.NewPropRNG(baseNorm.seed ^ 0x517cc1b727220a95)
	styles := BuildingStyles()
	lotPitchX := baseNorm.width + spacing
	lotPitchZ := baseNorm.depth + spacing
	originX := -0.5 * float64(spec.Cols-1) * lotPitchX
	originZ := -0.5 * float64(spec.Rows-1) * lotPitchZ

	lots := make([]CityBlockLot, 0, spec.Cols*spec.Rows)
	for r := range spec.Rows {
		for c := range spec.Cols {
			lotSeed := baseNorm.seed + int64(r*131+c*17+1)
			lotStyle := baseNorm.style
			if spec.Mixed {
				lotStyle = styles[rng.Intn(len(styles))]
			}

			// Vary floors deterministically around base floors.
			floorDelta := rng.Intn(5) - 2 // -2..+2
			lotFloors := max(MinBuildingFloors, min(MaxBuildingFloors, baseNorm.floors+floorDelta))

			// Slight footprint variation inside the lot so adjacent buildings feel varied without overlapping.
			wScale := rng.RangeF(0.82, 1.0)
			dScale := rng.RangeF(0.82, 1.0)
			lotW := max(2.0, math.Round(baseNorm.width*wScale*100)/100)
			lotD := max(2.0, math.Round(baseNorm.depth*dScale*100)/100)
			if lotStyle == BuildingStyleTower {
				lotW = max(2.5, min(lotW, lotD*0.85))
				lotD = lotW
				lotFloors = max(lotFloors, min(MaxBuildingFloors, baseNorm.floors+1))
			}

			lotSpec := BuildingSpec{
				Style:       lotStyle,
				Floors:      lotFloors,
				Width:       lotW,
				Depth:       lotD,
				FloorHeight: baseNorm.floorHeight,
				Roof:        spec.Base.Roof,
				Seed:        lotSeed,
				FacadeColor: spec.Base.FacadeColor,
				TrimColor:   spec.Base.TrimColor,
				RoofColor:   spec.Base.RoofColor,
			}

			cx := originX + float64(c)*lotPitchX
			cz := originZ + float64(r)*lotPitchZ
			lots = append(lots, CityBlockLot{
				Col:      c,
				Row:      r,
				Node:     fmt.Sprintf("building_r%d_c%d_%s", r, c, lotStyle),
				Position: [3]float64{cx, buildingSidewalkHeight, cz},
				Spec:     lotSpec,
			})
		}
	}
	return lots, spacing, nil
}

// BuildCityBlock generates a single combined street-aligned NxM city block scene
// with a sidewalk slab resting on Y = 0 and varied seeded buildings placed on each lot.
func BuildCityBlock(spec CityBlockSpec) (*sceneclothedit1.Scene, CityBlockStats, error) {
	lots, spacing, err := PlanCityBlock(spec)
	if err != nil {
		return nil, CityBlockStats{}, err
	}

	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(lots)+1)
	drawables := make([]*scenemodel.Drawable, 0, len(lots)+1)
	matNames := make(map[uint32]string)
	seenMat := make(map[string]bool)
	var usedMats []string

	recordMat := func(name string) {
		if !seenMat[name] {
			seenMat[name] = true
			usedMats = append(usedMats, name)
		}
	}

	var (
		totalVerts  int
		totalTris   int
		totalParts  int
		hasTangents = true
		nextID      = uint32(1)
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	// Build each lot's building as a positioned child node.
	items := make([]CityBlockItemStats, 0, len(lots))
	var blockMinX, blockMaxX, blockMinZ, blockMaxZ float64
	blockMinX, blockMinZ = math.Inf(1), math.Inf(1)
	blockMaxX, blockMaxZ = math.Inf(-1), math.Inf(-1)

	for _, lot := range lots {
		norm, err := resolveBuildingSpec(lot.Spec)
		if err != nil {
			return nil, CityBlockStats{}, err
		}
		parts, st, err := buildBuildingParts(norm, nextID)
		if err != nil {
			return nil, CityBlockStats{}, err
		}
		nextID += uint32(len(parts))

		node := scene3d.NewNode(lot.Node)
		node.SetPosition(math3d.Vec3{
			X: float32(lot.Position[0]),
			Y: float32(lot.Position[1]),
			Z: float32(lot.Position[2]),
		})
		if err := root.AddChild(node); err != nil {
			return nil, CityBlockStats{}, err
		}
		objects[lot.Node] = node
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: lot.Node,
			Parts:  parts,
		})

		for _, p := range parts {
			matNames[p.MaterialID] = p.Material.Name
			recordMat(p.Material.Name)
		}
		if !st.HasTangents {
			hasTangents = false
		}
		totalVerts += st.Vertices
		totalTris += st.Triangles
		totalParts += len(parts)

		// Accumulate world bounds for this building.
		wx0 := lot.Position[0] + st.Bounds.Min[0]
		wx1 := lot.Position[0] + st.Bounds.Max[0]
		wy0 := lot.Position[1] + st.Bounds.Min[1]
		wy1 := lot.Position[1] + st.Bounds.Max[1]
		wz0 := lot.Position[2] + st.Bounds.Min[2]
		wz1 := lot.Position[2] + st.Bounds.Max[2]
		bounds.Min[0] = min(bounds.Min[0], wx0)
		bounds.Max[0] = max(bounds.Max[0], wx1)
		bounds.Min[1] = min(bounds.Min[1], wy0)
		bounds.Max[1] = max(bounds.Max[1], wy1)
		bounds.Min[2] = min(bounds.Min[2], wz0)
		bounds.Max[2] = max(bounds.Max[2], wz1)

		blockMinX = min(blockMinX, lot.Position[0]-norm.width*0.5)
		blockMaxX = max(blockMaxX, lot.Position[0]+norm.width*0.5)
		blockMinZ = min(blockMinZ, lot.Position[2]-norm.depth*0.5)
		blockMaxZ = max(blockMaxZ, lot.Position[2]+norm.depth*0.5)

		items = append(items, CityBlockItemStats{
			Col:      lot.Col,
			Row:      lot.Row,
			Node:     lot.Node,
			Position: lot.Position,
			Stats:    st,
		})
	}

	// Sidewalk & curb slab spanning the block with a perimeter apron, resting flush on Y = 0.
	apron := max(0.8, spacing*0.45)
	swX0, swX1 := blockMinX-apron, blockMaxX+apron
	swZ0, swZ1 := blockMinZ-apron, blockMaxZ+apron
	var swB buildingMeshBuilder
	swB.AddBox(swX0, swX1, 0, buildingSidewalkHeight, swZ0, swZ1)

	swMesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions: swB.Pos,
		Normals:   swB.Nrm,
		UVs:       swB.Uv,
		Indices:   swB.Idx,
	})
	if err := sceneuvpack.RegeneratePartTangents(&swMesh); err != nil {
		return nil, CityBlockStats{}, fmt.Errorf("scene: city block sidewalk tangents: %w", err)
	}
	if len(swMesh.Tangents) != len(swMesh.Positions) {
		hasTangents = false
	}
	swColor, _ := scenescatter.ParseCurveColor("#8d9196")
	swPart := scenemodel.Part{
		Mesh:       swMesh,
		MeshID:     nextID,
		MaterialID: nextID,
		Material: scenemodel.Material{
			Name:      "sidewalk",
			BaseColor: swColor,
			Roughness: 0.88,
			Metallic:  0,
		},
	}
	matNames[nextID] = "sidewalk"
	recordMat("sidewalk")

	swNode := scene3d.NewNode("city_block_sidewalk")
	if err := root.AddChild(swNode); err != nil {
		return nil, CityBlockStats{}, err
	}
	objects["city_block_sidewalk"] = swNode
	drawables = append(drawables, &scenemodel.Drawable{
		Node:   swNode,
		Object: "city_block_sidewalk",
		Parts:  []scenemodel.Part{swPart},
	})

	totalVerts += len(swMesh.Positions)
	totalTris += len(swMesh.Indices) / 3
	totalParts++
	bounds.Min[0] = min(bounds.Min[0], swX0)
	bounds.Max[0] = max(bounds.Max[0], swX1)
	bounds.Min[1] = min(bounds.Min[1], 0)
	bounds.Max[1] = max(bounds.Max[1], buildingSidewalkHeight)
	bounds.Min[2] = min(bounds.Min[2], swZ0)
	bounds.Max[2] = max(bounds.Max[2], swZ1)

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    totalParts,
		Materials: totalParts,
	}
	sc := &sceneclothedit1.Scene{
		Path:          fmt.Sprintf("city_block_%dx%d.glb", spec.Cols, spec.Rows),
		Built:         built,
		MaterialNames: matNames,
	}
	stats := CityBlockStats{
		Cols:        spec.Cols,
		Rows:        spec.Rows,
		Spacing:     spacing,
		Seed:        spec.Base.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
		Buildings:   items,
	}
	return sc, stats, nil
}
