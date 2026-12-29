package sceneobject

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

// Supported procedural game bridge styles for BuildBridge.
const (
	BridgeStyleStoneArch  = "stone-arch"
	BridgeStyleSuspension = "suspension"
	BridgeStyleTimber     = "timber"
	BridgeStyleCatwalk    = "catwalk"
)

// Default dimensions, counts, and seed for procedural game bridges.
const (
	DefaultBridgeLength = 10.0
	DefaultBridgeWidth  = 3.0
	DefaultBridgeHeight = 2.5
	DefaultBridgeArches = 1
	DefaultBridgeSag    = 0.6
	DefaultBridgeSeed   = int64(1)
)

// BridgeKitStyles returns all 4 classic game bridge styles in canonical kit order.
func BridgeKitStyles() []string {
	return []string{
		BridgeStyleStoneArch,
		BridgeStyleSuspension,
		BridgeStyleTimber,
		BridgeStyleCatwalk,
	}
}

// BridgeSpec configures procedural game bridge and elevated walkway generation.
// All bridges are centered at X=0, Z=0 with deck level at Y=0 and span
// [-Length/2, +Length/2] along Z.
type BridgeSpec struct {
	Style          string  `json:"style"`
	Length         float64 `json:"length,omitempty"`
	Width          float64 `json:"width,omitempty"`
	Height         float64 `json:"height,omitempty"`
	Arches         int     `json:"arches,omitempty"`
	ArchRise       float64 `json:"archRise,omitempty"`
	Sag            float64 `json:"sag,omitempty"`
	Seed           int64   `json:"seed,omitempty"`
	DeckColor      string  `json:"deckColor,omitempty"`
	StructureColor string  `json:"structureColor,omitempty"`
	RailingColor   string  `json:"railingColor,omitempty"`
	MetalColor     string  `json:"metalColor,omitempty"`
}

// BridgeStats summarizes a generated procedural bridge.
type BridgeStats struct {
	Style       string         `json:"style"`
	Length      float64        `json:"length"`
	Width       float64        `json:"width"`
	Height      float64        `json:"height"`
	Arches      int            `json:"arches,omitempty"`
	ArchRise    float64        `json:"archRise,omitempty"`
	Sag         float64        `json:"sag,omitempty"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type bridgeMaterialPreset struct {
	deckColor      string
	deckRoughness  float32
	deckMetallic   float32
	structColor    string
	structRough    float32
	structMetallic float32
	railColor      string
	railRoughness  float32
	railMetallic   float32
	metalColor     string
	metalRoughness float32
	metalMetallic  float32
}

func bridgeStylePreset(style string) bridgeMaterialPreset {
	switch style {
	case BridgeStyleStoneArch:
		return bridgeMaterialPreset{
			deckColor:      "#8d887f",
			deckRoughness:  0.88,
			deckMetallic:   0.0,
			structColor:    "#a39d92",
			structRough:    0.90,
			structMetallic: 0.0,
			railColor:      "#b5afa4",
			railRoughness:  0.85,
			railMetallic:   0.0,
			metalColor:     "#3d4248",
			metalRoughness: 0.45,
			metalMetallic:  0.85,
		}
	case BridgeStyleSuspension:
		return bridgeMaterialPreset{
			deckColor:      "#8a623c",
			deckRoughness:  0.82,
			deckMetallic:   0.0,
			structColor:    "#6b472a",
			structRough:    0.85,
			structMetallic: 0.0,
			railColor:      "#b49a6c",
			railRoughness:  0.92,
			railMetallic:   0.0,
			metalColor:     "#42474e",
			metalRoughness: 0.42,
			metalMetallic:  0.85,
		}
	case BridgeStyleTimber:
		return bridgeMaterialPreset{
			deckColor:      "#8c6239",
			deckRoughness:  0.80,
			deckMetallic:   0.0,
			structColor:    "#5e3e22",
			structRough:    0.84,
			structMetallic: 0.0,
			railColor:      "#7a5330",
			railRoughness:  0.78,
			railMetallic:   0.0,
			metalColor:     "#3f444a",
			metalRoughness: 0.40,
			metalMetallic:  0.85,
		}
	default: // BridgeStyleCatwalk
		return bridgeMaterialPreset{
			deckColor:      "#5c636b",
			deckRoughness:  0.42,
			deckMetallic:   0.82,
			structColor:    "#464d56",
			structRough:    0.45,
			structMetallic: 0.85,
			railColor:      "#d9a426",
			railRoughness:  0.38,
			railMetallic:   0.25,
			metalColor:     "#8c95a0",
			metalRoughness: 0.28,
			metalMetallic:  0.92,
		}
	}
}

type resolvedBridgeSpec struct {
	style          string
	length         float64
	width          float64
	height         float64
	arches         int
	archRise       float64
	sag            float64
	seed           int64
	preset         bridgeMaterialPreset
	deckColor      math3d.Vec4
	structureColor math3d.Vec4
	railingColor   math3d.Vec4
	metalColor     math3d.Vec4
}

func resolveBridgeSpec(spec BridgeSpec) (resolvedBridgeSpec, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = BridgeStyleStoneArch
	}
	valid := false
	for _, s := range BridgeKitStyles() {
		if style == s {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: unsupported bridge style %q (want one of: %s)", spec.Style, strings.Join(BridgeKitStyles(), ", "))
	}

	length := spec.Length
	if length == 0 {
		length = DefaultBridgeLength
	}
	if !sceneprop.IsPositiveFinite(length) || length < 1.0 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge length must be >= 1.0m, got %v", spec.Length)
	}

	width := spec.Width
	if width == 0 {
		width = DefaultBridgeWidth
	}
	if !sceneprop.IsPositiveFinite(width) || width < 0.5 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge width must be >= 0.5m, got %v", spec.Width)
	}

	height := spec.Height
	if height == 0 {
		height = DefaultBridgeHeight
	}
	if !sceneprop.IsPositiveFinite(height) || height < 0.5 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge height must be >= 0.5m, got %v", spec.Height)
	}

	arches := spec.Arches
	if arches == 0 {
		arches = DefaultBridgeArches
	}
	if arches < 1 || arches > 5 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge arches must be between 1 and 5, got %d", spec.Arches)
	}

	archRise := spec.ArchRise
	if math.IsNaN(archRise) || math.IsInf(archRise, 0) || archRise < 0 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge arch-rise must be >= 0, got %v", spec.ArchRise)
	}
	if style == BridgeStyleStoneArch {
		deckT := min(0.22, height*0.12)
		maxRise := height - deckT - 0.14
		if maxRise < 0.15 {
			maxRise = max(0.10, height*0.45)
		}
		if archRise == 0 {
			abutmentL := scenescatter.ClampFloat(length*0.09, 0.35, 1.1)
			pierW := scenescatter.ClampFloat(length/(float64(arches)*7.5), 0.30, 0.85)
			span := (length - 2*abutmentL - float64(arches-1)*pierW) / float64(arches)
			archRise = min(maxRise, max(0.25, span*0.42))
		} else if archRise > maxRise {
			return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge arch-rise (%v) exceeds available clearance below deck (%.3f)", spec.ArchRise, maxRise)
		}
	}

	sag := spec.Sag
	if math.IsNaN(sag) || math.IsInf(sag, 0) || sag < 0 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge sag must be >= 0, got %v", spec.Sag)
	}
	if sag == 0 {
		sag = DefaultBridgeSag
	}
	if style == BridgeStyleSuspension && sag >= length*0.45 {
		return resolvedBridgeSpec{}, fmt.Errorf("scene: bridge sag (%v) must be smaller than 45%% of length (%v)", sag, length)
	}

	preset := bridgeStylePreset(style)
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

	deckCol, err := parseColor(spec.DeckColor, preset.deckColor, "deck-color")
	if err != nil {
		return resolvedBridgeSpec{}, err
	}
	structCol, err := parseColor(spec.StructureColor, preset.structColor, "structure-color")
	if err != nil {
		return resolvedBridgeSpec{}, err
	}
	railCol, err := parseColor(spec.RailingColor, preset.railColor, "railing-color")
	if err != nil {
		return resolvedBridgeSpec{}, err
	}
	metalCol, err := parseColor(spec.MetalColor, preset.metalColor, "metal-color")
	if err != nil {
		return resolvedBridgeSpec{}, err
	}

	return resolvedBridgeSpec{
		style:          style,
		length:         length,
		width:          width,
		height:         height,
		arches:         arches,
		archRise:       archRise,
		sag:            sag,
		seed:           spec.Seed,
		preset:         preset,
		deckColor:      deckCol,
		structureColor: structCol,
		railingColor:   railCol,
		metalColor:     metalCol,
	}, nil
}

// bridgeMeshBuilder wraps propMeshBuilder with tubular segment helpers for cables and railings.
type BridgeMeshBuilder struct {
	sceneprop.PropMeshBuilder
}

// addTube emits a closed cylindrical tube connecting p0 to p1 with radius r and segs sides,
// smooth radial normals, world-scale arc-length UVs, and flat end caps.
func (b *BridgeMeshBuilder) AddTube(p0, p1 [3]float64, r float64, segs int) {
	if r <= 1e-9 || segs < 3 {
		return
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(scenescatter.CVecDot(axis, axis))
	if length <= 1e-9 {
		return
	}
	dir := sceneprop.PVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) >= 0.99 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(ref, dir))
	vAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(dir, uAxis))

	circ := 2.0 * math.Pi * r
	negDir := sceneprop.PVecScale(dir, -1)

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		r0 := sceneprop.PVecAdd(sceneprop.PVecScale(uAxis, math.Cos(a0)), sceneprop.PVecScale(vAxis, math.Sin(a0)))
		r1 := sceneprop.PVecAdd(sceneprop.PVecScale(uAxis, math.Cos(a1)), sceneprop.PVecScale(vAxis, math.Sin(a1)))

		q0 := sceneprop.PVecAdd(p0, sceneprop.PVecScale(r0, r))
		q1 := sceneprop.PVecAdd(p0, sceneprop.PVecScale(r1, r))
		q2 := sceneprop.PVecAdd(p1, sceneprop.PVecScale(r1, r))
		q3 := sceneprop.PVecAdd(p1, sceneprop.PVecScale(r0, r))

		n0 := math3d.Vec3{X: float32(r0[0]), Y: float32(r0[1]), Z: float32(r0[2])}
		n1 := math3d.Vec3{X: float32(r1[0]), Y: float32(r1[1]), Z: float32(r1[2])}
		u0 := float32(circ * float64(i) / float64(segs))
		u1 := float32(circ * float64(i+1) / float64(segs))
		v1 := float32(length)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
			math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
			math3d.Vec3{X: float32(q2[0]), Y: float32(q2[1]), Z: float32(q2[2])},
			math3d.Vec3{X: float32(q3[0]), Y: float32(q3[1]), Z: float32(q3[2])},
		)
		b.Nrm = append(b.Nrm, n0, n1, n1, n0)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u0, Y: v1},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)

		// Flat end caps.
		b.AddTri(p0, q1, q0, negDir)
		b.AddTri(p1, q3, q2, dir)
	}
}

// addBeamBetween emits an oriented rectangular beam connecting p0 to p1 with
// width w (perpendicular to up) and height h.
func (b *BridgeMeshBuilder) AddBeamBetween(p0, p1 [3]float64, w, h float64) {
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(scenescatter.CVecDot(axis, axis))
	if length <= 1e-9 || w <= 1e-9 || h <= 1e-9 {
		return
	}
	az := sceneprop.PVecScale(axis, 1.0/length)
	ref := [3]float64{1, 0, 0}
	if math.Abs(az[0]) >= 0.95 {
		ref = [3]float64{0, 1, 0}
	}
	ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ref))
	ax := scenescatter.CVecNormalize(scenescatter.SVecCross(ay, az))
	mid := sceneprop.PVecScale(sceneprop.PVecAdd(p0, p1), 0.5)
	b.AddOrientedBox(mid, ax, ay, az, w, h, length)
}

// BuildBridge generates a deterministic procedural game bridge or elevated walkway
// centered at X=0, Z=0 with deck level at Y=0, spanning [-Length/2, +Length/2]
// along Z, with world-scale UVs (1 UV = 1m), unit normals, glTF tangents, and
// named PBR material slots ("deck", "structure", "railing", "metal").
func BuildBridge(spec BridgeSpec) (*sceneclothedit1.Scene, BridgeStats, error) {
	norm, err := resolveBridgeSpec(spec)
	if err != nil {
		return nil, BridgeStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var deckB, structB, railB, metalB BridgeMeshBuilder

	switch norm.style {
	case BridgeStyleStoneArch:
		buildBridgeStoneArch(&deckB, &structB, &railB, &metalB, norm, rng)
	case BridgeStyleSuspension:
		buildBridgeSuspension(&deckB, &structB, &railB, &metalB, norm, rng)
	case BridgeStyleTimber:
		buildBridgeTimber(&deckB, &structB, &railB, &metalB, norm, rng)
	case BridgeStyleCatwalk:
		buildBridgeCatwalk(&deckB, &structB, &railB, &metalB, norm, rng)
	}

	type slotSpec struct {
		name      string
		builder   *BridgeMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
	}
	slots := []slotSpec{
		{name: "deck", builder: &deckB, color: norm.deckColor, roughness: norm.preset.deckRoughness, metallic: norm.preset.deckMetallic},
		{name: "structure", builder: &structB, color: norm.structureColor, roughness: norm.preset.structRough, metallic: norm.preset.structMetallic},
		{name: "railing", builder: &railB, color: norm.railingColor, roughness: norm.preset.railRoughness, metallic: norm.preset.railMetallic},
		{name: "metal", builder: &metalB, color: norm.metalColor, roughness: norm.preset.metalRoughness, metallic: norm.preset.metalMetallic},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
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
			return nil, BridgeStats{}, fmt.Errorf("scene: bridge %s %s tangents: %w", norm.style, sl.name, err)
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
		return nil, BridgeStats{}, fmt.Errorf("scene: bridge style %q produced no geometry", norm.style)
	}

	nodeName := "bridge_" + strings.ReplaceAll(norm.style, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, BridgeStats{}, err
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
	stats := BridgeStats{
		Style:       norm.style,
		Length:      norm.length,
		Width:       norm.width,
		Height:      norm.height,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	if norm.style == BridgeStyleStoneArch {
		stats.Arches = norm.arches
		stats.ArchRise = norm.archRise
	}
	if norm.style == BridgeStyleSuspension {
		stats.Sag = norm.sag
	}
	return sc, stats, nil
}

// buildBridgeStoneArch builds a vaulted stone arch bridge with parapet walls,
// stone coping, spandrel walls, arch voussoirs, keystones, and iron tie-rod plates.
func buildBridgeStoneArch(deck, structure, railing, metal *BridgeMeshBuilder, norm resolvedBridgeSpec, rng *sceneprop.PropRNG) {
	halfL := norm.length * 0.5
	halfW := norm.width * 0.5
	deckT := min(0.22, norm.height*0.12)
	parapetW := scenescatter.ClampFloat(norm.width*0.10, 0.16, 0.34)
	if parapetW*2 >= norm.width-0.3 {
		parapetW = norm.width * 0.12
	}
	innerHalfW := halfW - parapetW
	parapetH := scenescatter.ClampFloat(norm.height*0.38, 0.85, 1.15)

	// Segmented stone deck slab with walking surface flush at Y = 0.
	paveSteps := max(4, int(math.Round(norm.length/0.85)))
	paveStepZ := norm.length / float64(paveSteps)
	for i := range paveSteps {
		z0 := -halfL + float64(i)*paveStepZ
		z1 := z0 + paveStepZ
		inset := 0.004 * rng.Float64()
		deck.AddBox(-innerHalfW, innerHalfW, -deckT, -inset, z0+0.004, z1-0.004)
	}
	// Continuous sub-deck slab so there are no gaps between paving joints.
	deck.AddBox(-innerHalfW, innerHalfW, -deckT, -0.015, -halfL, halfL)

	// Arch layout: end abutments + intermediate piers + N vaulted arch bays.
	abutmentL := scenescatter.ClampFloat(norm.length*0.09, 0.35, 1.1)
	pierW := 0.0
	if norm.arches > 1 {
		pierW = scenescatter.ClampFloat(norm.length/(float64(norm.arches)*7.5), 0.30, 0.85)
	}
	availSpan := norm.length - 2*abutmentL - float64(norm.arches-1)*pierW
	if availSpan < float64(norm.arches)*0.5 {
		abutmentL = norm.length * 0.06
		pierW = norm.length * 0.04
		availSpan = norm.length - 2*abutmentL - float64(norm.arches-1)*pierW
	}
	archSpan := availSpan / float64(norm.arches)
	rx := archSpan * 0.5

	crownY := -deckT - 0.10
	rise := norm.archRise
	ySpring := crownY - rise
	if ySpring < -norm.height+0.12 {
		ySpring = -norm.height + 0.12
		rise = max(0.10, crownY-ySpring)
	}

	plinthH := min(0.24, norm.height*0.14)
	plinthOut := 0.08

	// End abutments at -Z and +Z.
	structure.AddBox(-halfW, halfW, -norm.height, -deckT, -halfL, -halfL+abutmentL)
	structure.AddBox(-halfW-plinthOut, halfW+plinthOut, -norm.height, -norm.height+plinthH, -halfL, -halfL+abutmentL+0.04)
	structure.AddBox(-halfW, halfW, -norm.height, -deckT, halfL-abutmentL, halfL)
	structure.AddBox(-halfW-plinthOut, halfW+plinthOut, -norm.height, -norm.height+plinthH, halfL-abutmentL-0.04, halfL)

	// Intermediate piers between arches with cutwater pilasters.
	for i := 0; i < norm.arches-1; i++ {
		z0 := -halfL + abutmentL + float64(i+1)*archSpan + float64(i)*pierW
		z1 := z0 + pierW
		zc := 0.5 * (z0 + z1)
		structure.AddBox(-halfW, halfW, -norm.height, -deckT, z0, z1)
		structure.AddBox(-halfW-plinthOut, halfW+plinthOut, -norm.height, -norm.height+plinthH, z0-0.04, z1+0.04)
		// Cutwater noses projecting on +X and -X.
		noseProj := min(0.24, norm.width*0.09)
		noseH := min(norm.height*0.55, ySpring+norm.height+0.20)
		if noseH > 0.25 {
			yTopNose := -norm.height + noseH
			structure.AddBox(halfW, halfW+noseProj, -norm.height, yTopNose, zc-pierW*0.32, zc+pierW*0.32)
			structure.AddBox(-halfW-noseProj, -halfW, -norm.height, yTopNose, zc-pierW*0.32, zc+pierW*0.32)
		}
		// Iron tie-rod anchor plate on spandrel wall above each pier.
		plateY := -deckT - 0.18
		if plateY > -norm.height+0.25 {
			for _, sx := range []float64{-1, 1} {
				x0, x1 := halfW, halfW+0.025
				if sx < 0 {
					x0, x1 = -halfW-0.025, -halfW
				}
				metal.AddBox(x0, x1, plateY-0.10, plateY+0.10, zc-0.025, zc+0.025)
				metal.AddBox(x0, x1, plateY-0.025, plateY+0.025, zc-0.10, zc+0.10)
			}
		}
	}

	// Vaulted arches, spandrel walls, and projecting stone voussoirs + keystones.
	const archSegs = 16
	voussoirThick := scenescatter.ClampFloat(archSpan*0.065, 0.08, 0.22)
	voussoirProj := 0.045

	for a := range norm.arches {
		zStart := -halfL + abutmentL + float64(a)*(archSpan+pierW)
		zc := zStart + rx

		// Spandrel wall + barrel vault segments.
		for i := range archSegs {
			th0 := math.Pi * float64(i) / float64(archSegs)
			th1 := math.Pi * float64(i+1) / float64(archSegs)
			z0 := zc - rx*math.Cos(th0)
			y0 := ySpring + rise*math.Sin(th0)
			z1 := zc - rx*math.Cos(th1)
			y1 := ySpring + rise*math.Sin(th1)

			// Extrude spandrel trapezoid along X from -halfW to +halfW.
			quad := [4][2]float64{
				{z0, y0},
				{z1, y1},
				{z1, -deckT},
				{z0, -deckT},
			}
			structure.AddExtrudedQuadX(-halfW, halfW, quad)

			// Projecting stone voussoir block on both exterior faces (+X and -X).
			extraOut := 0.0
			extraRad := 0.0
			if i == archSegs/2-1 || i == archSegs/2 {
				// Prominent keystone pair at the crown.
				extraOut = 0.025
				extraRad = voussoirThick * 0.35
			}
			rad := voussoirThick + extraRad
			z0Out := zc - (rx+rad)*math.Cos(th0)
			y0Out := min(-deckT+0.04, ySpring+(rise+rad)*math.Sin(th0))
			z1Out := zc - (rx+rad)*math.Cos(th1)
			y1Out := min(-deckT+0.04, ySpring+(rise+rad)*math.Sin(th1))
			vQuad := [4][2]float64{
				{z0, y0},
				{z1, y1},
				{z1Out, y1Out},
				{z0Out, y0Out},
			}
			railing.AddExtrudedQuadX(halfW, halfW+voussoirProj+extraOut, vQuad)
			railing.AddExtrudedQuadX(-halfW-voussoirProj-extraOut, -halfW, vQuad)
		}

		// Iron tie-rod anchor plates flanking the abutment ends of the first/last arches.
		if a == 0 || a == norm.arches-1 {
			plateZ := -halfL + abutmentL*0.5
			if a == norm.arches-1 && norm.arches > 1 {
				plateZ = halfL - abutmentL*0.5
			}
			plateY := -deckT - 0.18
			if plateY > -norm.height+0.25 {
				for _, sx := range []float64{-1, 1} {
					x0, x1 := halfW, halfW+0.025
					if sx < 0 {
						x0, x1 = -halfW-0.025, -halfW
					}
					metal.AddBox(x0, x1, plateY-0.10, plateY+0.10, plateZ-0.025, plateZ+0.025)
					metal.AddBox(x0, x1, plateY-0.025, plateY+0.025, plateZ-0.10, plateZ+0.10)
				}
			}
		}
	}

	// Parapet walls & overhanging stone coping along both sides.
	copingH := 0.10
	copingOver := 0.035
	stringCourseH := 0.08
	for _, sx := range []float64{-1, 1} {
		x0, x1 := innerHalfW, halfW
		if sx < 0 {
			x0, x1 = -halfW, -innerHalfW
		}
		// Decorative string course band at deck level.
		structure.AddBox(x0-0.02, x1+0.02, -deckT, -deckT+stringCourseH, -halfL, halfL)
		// Parapet wall.
		railing.AddBox(x0, x1, -deckT+stringCourseH, parapetH, -halfL, halfL)
		// Overhanging stone coping cap.
		railing.AddBox(x0-copingOver, x1+copingOver, parapetH, parapetH+copingH, -halfL, halfL)
	}

	// End parapet bollards/pilasters at ±halfL and above intermediate piers.
	pilasterPositions := []float64{-halfL + 0.20, halfL - 0.20}
	for i := 0; i < norm.arches-1; i++ {
		z0 := -halfL + abutmentL + float64(i+1)*archSpan + float64(i)*pierW
		pilasterPositions = append(pilasterPositions, z0+pierW*0.5)
	}
	for _, pz := range pilasterPositions {
		pHalfZ := min(0.20, abutmentL*0.45)
		z0 := max(-halfL, pz-pHalfZ)
		z1 := min(halfL, pz+pHalfZ)
		for _, sx := range []float64{-1, 1} {
			x0, x1 := innerHalfW-0.03, halfW+0.04
			if sx < 0 {
				x0, x1 = -halfW-0.04, -innerHalfW+0.03
			}
			railing.AddBox(x0, x1, 0, parapetH+copingH+0.06, z0, z1)
			railing.AddBox(x0-0.02, x1+0.02, parapetH+copingH+0.06, parapetH+copingH+0.13, z0, z1)
		}
	}
}

// suspensionCatenary evaluates a smooth normalized catenary curve in [-sag, 0]
// for u in [-1, 1], with f(±1) = 0 and f(0) = -sag.
func suspensionCatenary(u, sag float64) float64 {
	const a = 1.2
	denom := math.Cosh(a) - 1.0
	return -sag * (math.Cosh(a) - math.Cosh(a*u)) / denom
}

// suspensionCatenarySlope evaluates dy/dz of suspensionCatenary at z in [-halfL, +halfL].
func suspensionCatenarySlope(z, halfL, sag float64) float64 {
	const a = 1.2
	u := z / halfL
	denom := math.Cosh(a) - 1.0
	return sag * (a * math.Sinh(a*u)) / (denom * halfL)
}

// buildBridgeSuspension builds a rope-and-plank jungle/mountain suspension bridge
// with catenary sag, wooden slat planks, twin end towers, main suspension cables,
// and vertical hanger ropes.
func buildBridgeSuspension(deck, structure, railing, metal *BridgeMeshBuilder, norm resolvedBridgeSpec, rng *sceneprop.PropRNG) {
	halfL := norm.length * 0.5
	halfW := norm.width * 0.5
	sag := norm.sag
	towerH := max(1.6, norm.height)
	postR := scenescatter.ClampFloat(norm.width*0.055, 0.09, 0.18)
	postX := halfW + postR*0.65
	postDepth := 0.55

	// Twin wooden anchor towers at -Z and +Z ends.
	endZs := []float64{-halfL + postR, halfL - postR}
	for _, pz := range endZs {
		// End anchor sill beam under deck at Y = 0.
		structure.AddBox(-postX-postR, postX+postR, -0.18, -0.05, pz-postR, pz+postR)
		for _, sx := range []float64{-1, 1} {
			cx := sx * postX
			// Main vertical cylindrical timber post.
			structure.AddCylinder(cx, pz, -postDepth, towerH, postR, 12)
			// Base plinth block.
			structure.AddBox(cx-postR*1.35, cx+postR*1.35, -postDepth, -postDepth+0.16, pz-postR*1.35, pz+postR*1.35)
			// Top wooden cap.
			structure.AddCylinder(cx, pz, towerH, towerH+0.08, postR*1.2, 12)
			// Metal reinforcing bands and cable saddle bracket.
			metal.AddCylinder(cx, pz, towerH-0.22, towerH-0.14, postR*1.08, 12)
			metal.AddCylinder(cx, pz, 0.02, 0.10, postR*1.08, 12)
			metal.AddBox(cx-postR*0.55, cx+postR*0.55, towerH+0.05, towerH+0.14, pz-postR*0.8, pz+postR*0.8)
		}
		// Overhead portal crossbeam when towers are tall enough for clear headroom.
		if towerH >= 2.2 {
			beamY := towerH - 0.24
			structure.AddBox(-postX, postX, beamY, beamY+0.16, pz-postR*0.75, pz+postR*0.75)
		}
	}

	// Wooden slat planks following the catenary sag curve.
	plankPitch := scenescatter.ClampFloat(norm.length/36.0, 0.20, 0.34)
	plankCount := max(6, int(math.Round(norm.length/plankPitch)))
	actualPitch := norm.length / float64(plankCount)
	plankDepth := actualPitch * 0.78
	plankThick := 0.055

	for i := range plankCount {
		zc := -halfL + (float64(i)+0.5)*actualPitch
		u := zc / halfL
		yTop := suspensionCatenary(u, sag)
		slope := suspensionCatenarySlope(zc, halfL, sag)

		// Subtle deterministic weathered variation (endpoints stay level at Y=0).
		endFade := 1.0 - u*u
		jitterY := rng.RangeF(-0.008, 0.008) * endFade
		jitterRoll := rng.RangeF(-0.018, 0.018) * endFade
		jitterW := rng.RangeF(-0.03, 0.03) * endFade

		az := scenescatter.CVecNormalize([3]float64{0, slope, 1})
		ax := scenescatter.CVecNormalize([3]float64{1, jitterRoll, 0})
		ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ax))
		ax = scenescatter.CVecNormalize(scenescatter.SVecCross(ay, az))

		center := [3]float64{
			0,
			yTop - plankThick*0.5 + jitterY,
			zc,
		}
		deck.AddOrientedBox(center, ax, ay, az, norm.width+jitterW, plankThick, plankDepth)
	}

	// Main upper suspension cables, mid safety cables, and under-deck support ropes.
	const cableSegs = 24
	mainCableR := scenescatter.ClampFloat(norm.width*0.014, 0.028, 0.050)
	midCableR := mainCableR * 0.65
	underCableR := mainCableR * 0.85

	topAnchorY := towerH + 0.04
	midDipY := -sag + min(1.05, max(0.75, towerH*0.42))
	if midDipY > topAnchorY-0.25 {
		midDipY = topAnchorY - 0.25
	}
	cableSag := topAnchorY - midDipY

	mainCableY := func(z float64) float64 {
		u := z / halfL
		return topAnchorY + suspensionCatenary(u, cableSag)
	}
	midRailY := func(z float64) float64 {
		u := z / halfL
		return suspensionCatenary(u, sag) + 0.52
	}
	underCableY := func(z float64) float64 {
		u := z / halfL
		return suspensionCatenary(u, sag) - plankThick - underCableR*0.8
	}

	zCableStart := -halfL + postR
	zCableEnd := halfL - postR
	cableSpan := zCableEnd - zCableStart

	for _, sx := range []float64{-1, 1} {
		cx := sx * postX
		underX := sx * (halfW * 0.72)
		for i := range cableSegs {
			z0 := zCableStart + cableSpan*float64(i)/float64(cableSegs)
			z1 := zCableStart + cableSpan*float64(i+1)/float64(cableSegs)

			railing.AddTube([3]float64{cx, mainCableY(z0), z0}, [3]float64{cx, mainCableY(z1), z1}, mainCableR, 8)
			railing.AddTube([3]float64{cx, midRailY(z0), z0}, [3]float64{cx, midRailY(z1), z1}, midCableR, 6)
			railing.AddTube([3]float64{underX, underCableY(z0), z0}, [3]float64{underX, underCableY(z1), z1}, underCableR, 6)
		}
	}

	// Vertical hanger ropes connecting main suspension cables down to the deck edges.
	hangerCount := max(5, int(math.Round(cableSpan/0.95)))
	hangerR := scenescatter.ClampFloat(mainCableR*0.45, 0.012, 0.024)
	for i := 1; i < hangerCount; i++ {
		zh := zCableStart + cableSpan*float64(i)/float64(hangerCount)
		yTop := mainCableY(zh)
		yBot := suspensionCatenary(zh/halfL, sag) - plankThick*0.5
		for _, sx := range []float64{-1, 1} {
			cx := sx * postX
			railing.AddTube([3]float64{cx, yBot, zh}, [3]float64{cx, yTop, zh}, hangerR, 6)
			// Small iron cable clamp at top of hanger.
			metal.AddBox(cx-mainCableR*1.3, cx+mainCableR*1.3, yTop-mainCableR*1.3, yTop+mainCableR*1.3, zh-0.03, zh+0.03)
		}
	}
}

// buildBridgeTimber builds a medieval timber-truss footbridge with longitudinal
// stringers, cross-planks, support piers, wooden handrail posts, and diagonal truss braces.
func buildBridgeTimber(deck, structure, railing, metal *BridgeMeshBuilder, norm resolvedBridgeSpec, rng *sceneprop.PropRNG) {
	halfL := norm.length * 0.5
	halfW := norm.width * 0.5
	plankT := 0.07
	stringerH := scenescatter.ClampFloat(norm.height*0.10, 0.18, 0.30)
	stringerW := scenescatter.ClampFloat(norm.width*0.06, 0.12, 0.22)

	// Transverse wooden deck planks with top walking surface at Y = 0.
	plankPitch := scenescatter.ClampFloat(norm.length/38.0, 0.20, 0.30)
	plankCount := max(6, int(math.Round(norm.length/plankPitch)))
	actualPitch := norm.length / float64(plankCount)
	plankDepth := actualPitch * 0.90

	for i := range plankCount {
		z0 := -halfL + float64(i)*actualPitch + (actualPitch-plankDepth)*0.5
		z1 := z0 + plankDepth
		jitter := rng.RangeF(-0.003, 0.0)
		deck.AddBox(-halfW, halfW, -plankT, jitter, z0, z1)
	}

	// Longitudinal heavy timber stringers underneath the deck.
	stringerCount := 3
	if norm.width >= 3.2 {
		stringerCount = 4
	}
	outerStrX := halfW - stringerW*0.85
	for i := range stringerCount {
		t := float64(i) / float64(stringerCount-1)
		cx := -outerStrX + t*(2*outerStrX)
		structure.AddBox(cx-stringerW*0.5, cx+stringerW*0.5, -plankT-stringerH, -plankT, -halfL, halfL)
	}

	// Support piers / timber bents extending down to Y = -height.
	pierBays := max(1, int(math.Round(norm.length/4.0)))
	pierCount := pierBays + 1
	pileW := scenescatter.ClampFloat(norm.width*0.075, 0.16, 0.28)
	pierInset := min(0.45, norm.length*0.07)
	capH := 0.18
	capYTop := -plankT - stringerH
	capYBot := capYTop - capH
	pileX := halfW - pileW*0.85

	for i := range pierCount {
		t := float64(i) / float64(pierCount-1)
		pz := (-halfL + pierInset) + t*(norm.length-2*pierInset)

		// Transverse pier cap beam.
		structure.AddBox(-halfW-0.08, halfW+0.08, capYBot, capYTop, pz-pileW*0.65, pz+pileW*0.65)
		// Twin vertical timber piles.
		for _, sx := range []float64{-1, 1} {
			cx := sx * pileX
			structure.AddBox(cx-pileW*0.5, cx+pileW*0.5, -norm.height, capYBot, pz-pileW*0.5, pz+pileW*0.5)
			// Iron collar around pile cap junction.
			metal.AddBox(cx-pileW*0.56, cx+pileW*0.56, capYBot-0.08, capYBot+0.04, pz-pileW*0.56, pz+pileW*0.56)
		}
		// Diagonal X-bracing between the twin piles when tall enough.
		if capYBot-(-norm.height) > 0.65 {
			yLo := -norm.height + 0.20
			yHi := capYBot - 0.10
			braceW := pileW * 0.45
			structure.AddBeamBetween([3]float64{-pileX, yLo, pz}, [3]float64{pileX, yHi, pz}, braceW, braceW)
			structure.AddBeamBetween([3]float64{pileX, yLo, pz}, [3]float64{-pileX, yHi, pz}, braceW, braceW)
		}
	}

	// Wooden handrail posts, top rail, curb beam, and diagonal truss braces.
	railH := 1.05
	postW := scenescatter.ClampFloat(norm.width*0.045, 0.10, 0.16)
	railX := halfW - postW*0.5
	trussBays := max(2, int(math.Round(norm.length/1.8)))
	bayLen := (norm.length - postW) / float64(trussBays)
	zFirst := -halfL + postW*0.5

	for _, sx := range []float64{-1, 1} {
		cx := sx * railX
		// Continuous top handrail and lower curb rail.
		railing.AddBox(cx-postW*0.60, cx+postW*0.60, railH-0.08, railH, -halfL, halfL)
		railing.AddBox(cx-postW*0.45, cx+postW*0.45, 0.0, 0.12, -halfL, halfL)

		for i := 0; i <= trussBays; i++ {
			pz := zFirst + float64(i)*bayLen
			// Vertical handrail post anchored to stringer.
			railing.AddBox(cx-postW*0.5, cx+postW*0.5, -plankT-stringerH*0.5, railH-0.08, pz-postW*0.5, pz+postW*0.5)
			// Forged iron gusset bracket at deck junction.
			metal.AddBox(cx-postW*0.58, cx+postW*0.58, -0.06, 0.14, pz-postW*0.58, pz+postW*0.58)
			// Iron cap plate at top rail joint.
			metal.AddBox(cx-postW*0.64, cx+postW*0.64, railH-0.11, railH-0.06, pz-postW*0.54, pz+postW*0.54)

			// Diagonal timber truss brace inside each bay.
			if i < trussBays {
				pzNext := zFirst + float64(i+1)*bayLen
				braceW := postW * 0.65
				if i%2 == 0 {
					railing.AddBeamBetween([3]float64{cx, 0.10, pz + postW*0.3}, [3]float64{cx, railH - 0.10, pzNext - postW*0.3}, braceW, braceW)
				} else {
					railing.AddBeamBetween([3]float64{cx, railH - 0.10, pz + postW*0.3}, [3]float64{cx, 0.10, pzNext - postW*0.3}, braceW, braceW)
				}
			}
		}
	}
}

// buildBridgeCatwalk builds a sci-fi/industrial grated metal catwalk with I-beam
// side girders, ribbed/grated deck plates, under-deck support stanchions, and
// tubular safety railings.
func buildBridgeCatwalk(deck, structure, railing, metal *BridgeMeshBuilder, norm resolvedBridgeSpec, _ *sceneprop.PropRNG) {
	halfL := norm.length * 0.5
	halfW := norm.width * 0.5

	girderFlangeW := scenescatter.ClampFloat(norm.width*0.065, 0.12, 0.22)
	girderWebT := girderFlangeW * 0.28
	girderFlangeT := 0.032
	girderH := scenescatter.ClampFloat(norm.height*0.14, 0.22, 0.40)
	innerHalfW := halfW - girderFlangeW

	// Ribbed / grated industrial deck plates with top walking surface flush at Y = 0.
	basePlateTop := -0.018
	basePlateBot := -0.048
	deck.AddBox(-innerHalfW, innerHalfW, basePlateBot, basePlateTop, -halfL, halfL)

	// Transverse grating ribs flush to Y = 0.
	ribPitch := scenescatter.ClampFloat(norm.length/42.0, 0.18, 0.28)
	ribCount := max(8, int(math.Round(norm.length/ribPitch)))
	actualRibPitch := norm.length / float64(ribCount)
	ribW := actualRibPitch * 0.34
	for i := range ribCount {
		zc := -halfL + (float64(i)+0.5)*actualRibPitch
		deck.AddBox(-innerHalfW, innerHalfW, basePlateTop, 0.0, zc-ribW*0.5, zc+ribW*0.5)
	}
	// Longitudinal grating stringer ribs flush to Y = 0.
	longRibs := max(3, int(math.Round((2*innerHalfW)/0.38)))
	for i := range longRibs {
		t := (float64(i) + 0.5) / float64(longRibs)
		rx := -innerHalfW + t*(2*innerHalfW)
		deck.AddBox(rx-0.018, rx+0.018, basePlateTop, 0.0, -halfL, halfL)
	}

	// I-beam side girders along ±X.
	for _, sx := range []float64{-1, 1} {
		cx := sx * (halfW - girderFlangeW*0.5)
		// Top flange flush with deck Y = 0.
		structure.AddBox(cx-girderFlangeW*0.5, cx+girderFlangeW*0.5, -girderFlangeT, 0.0, -halfL, halfL)
		// Bottom flange.
		structure.AddBox(cx-girderFlangeW*0.5, cx+girderFlangeW*0.5, -girderH, -girderH+girderFlangeT, -halfL, halfL)
		// Central web.
		structure.AddBox(cx-girderWebT*0.5, cx+girderWebT*0.5, -girderH+girderFlangeT, -girderFlangeT, -halfL, halfL)
	}

	// Transverse under-deck cross-beams and vertical girder web stiffeners.
	crossBays := max(2, int(math.Round(norm.length/2.0)))
	for i := 0; i <= crossBays; i++ {
		zc := -halfL + norm.length*float64(i)/float64(crossBays)
		z0 := max(-halfL, zc-0.04)
		z1 := min(halfL, zc+0.04)
		// Transverse under-deck beam.
		structure.AddBox(-innerHalfW, innerHalfW, -girderH+girderFlangeT, basePlateBot, z0, z1)
		// Web stiffener plates & bolted splice plates on exterior of I-beams.
		for _, sx := range []float64{-1, 1} {
			cx := sx * (halfW - girderFlangeW*0.5)
			structure.AddBox(cx-girderFlangeW*0.48, cx+girderFlangeW*0.48, -girderH+girderFlangeT, -girderFlangeT, z0, z1)
			if i > 0 && i < crossBays {
				px0, px1 := halfW-0.01, halfW+0.012
				if sx < 0 {
					px0, px1 = -halfW-0.012, -halfW+0.01
				}
				metal.AddBox(px0, px1, -girderH+0.04, -0.04, zc-0.09, zc+0.09)
			}
		}
	}

	// Under-deck industrial conduit pipes running full length.
	conduitR := 0.032
	conduitY := -girderH - conduitR*0.6
	if conduitY > -norm.height+0.15 {
		for _, sx := range []float64{-1, 1} {
			cx := sx * (innerHalfW * 0.55)
			metal.AddTube([3]float64{cx, conduitY, -halfL}, [3]float64{cx, conduitY, halfL}, conduitR, 8)
		}
	}

	// Industrial support stanchion columns descending to Y = -height.
	stanchionBays := max(1, int(math.Round(norm.length/5.0)))
	stanchionCount := stanchionBays + 1
	colW := scenescatter.ClampFloat(norm.width*0.06, 0.12, 0.20)
	colInset := min(0.55, norm.length*0.08)
	colX := halfW - girderFlangeW*0.5

	for i := range stanchionCount {
		t := float64(i) / float64(stanchionCount-1)
		cz := (-halfL + colInset) + t*(norm.length-2*colInset)
		for _, sx := range []float64{-1, 1} {
			cx := sx * colX
			structure.AddBox(cx-colW*0.5, cx+colW*0.5, -norm.height, -girderH, cz-colW*0.5, cz+colW*0.5)
			// Bolted steel base mounting plate.
			metal.AddBox(cx-colW*0.85, cx+colW*0.85, -norm.height, -norm.height+0.04, cz-colW*0.85, cz+colW*0.85)
		}
		// Horizontal tie strut between paired stanchions.
		if norm.height-girderH > 0.6 {
			tieY := -0.5 * (norm.height + girderH)
			structure.AddBox(-colX, colX, tieY-0.045, tieY+0.045, cz-0.045, cz+0.045)
		}
	}

	// Tubular safety railings (vertical stanchions, top rail, mid rail, and kick-plate).
	railH := 1.10
	midRailH := 0.58
	tubeR := 0.024
	midTubeR := 0.019
	railX := halfW - girderFlangeW*0.35
	postBays := max(2, int(math.Round(norm.length/1.65)))
	postInset := 0.06

	for _, sx := range []float64{-1, 1} {
		cx := sx * railX
		// Continuous tubular top rail and mid rail.
		railing.AddTube([3]float64{cx, railH, -halfL}, [3]float64{cx, railH, halfL}, tubeR, 10)
		railing.AddTube([3]float64{cx, midRailH, -halfL}, [3]float64{cx, midRailH, halfL}, midTubeR, 8)
		// Safety toe-board / kick-plate strip along deck edge.
		railing.AddBox(cx-0.012, cx+0.012, 0.0, 0.12, -halfL, halfL)

		for i := 0; i <= postBays; i++ {
			t := float64(i) / float64(postBays)
			pz := (-halfL + postInset) + t*(norm.length-2*postInset)
			railing.AddTube([3]float64{cx, 0.0, pz}, [3]float64{cx, railH, pz}, tubeR, 8)
			// Steel base mounting flange collar.
			metal.AddBox(cx-0.05, cx+0.05, 0.0, 0.03, pz-0.05, pz+0.05)
		}
	}
}
