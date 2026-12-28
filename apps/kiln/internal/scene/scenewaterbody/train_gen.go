package scenewaterbody

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural rail rolling-stock and mining cart types for BuildTrain.
const (
	TrainTypeMinecart   = "minecart"
	TrainTypeLocomotive = "locomotive"
	TrainTypeBoxcar     = "boxcar"
	TrainTypeFlatcar    = "flatcar"
	TrainTypeTram       = "tram"
	TrainTypeMonorail   = "monorail"
)

// Supported material themes for procedural rail vehicles.
const (
	TrainThemeIndustrial = "industrial"
	TrainThemeVintage    = "vintage"
	TrainThemeSciFi      = "scifi"
	TrainThemeRusty      = "rusty"
)

// Supported cargo load modes for cargo-bearing rail vehicles (minecart, flatcar).
const (
	TrainCargoOre   = "ore"
	TrainCargoCoal  = "coal"
	TrainCargoGems  = "gems"
	TrainCargoEmpty = "empty"
)

// Default parameters and standard track gauges (meters) for procedural rail vehicles.
const (
	DefaultTrainType          = TrainTypeLocomotive
	DefaultTrainTheme         = TrainThemeIndustrial
	DefaultTrainCargo         = TrainCargoOre
	DefaultTrainScale         = 1.0
	DefaultTrainSeed          = int64(1)
	DefaultTrainStandardGauge = 1.435 // Stephenson standard gauge in meters
	DefaultTrainMiningGauge   = 0.600 // narrow mining track gauge in meters
)

// TrainTypes returns all 6 procedural rail vehicle types in canonical order.
func TrainTypes() []string {
	return []string{
		TrainTypeMinecart,
		TrainTypeLocomotive,
		TrainTypeBoxcar,
		TrainTypeFlatcar,
		TrainTypeTram,
		TrainTypeMonorail,
	}
}

// TrainThemes returns all 4 rail vehicle material themes in canonical order.
func TrainThemes() []string {
	return []string{
		TrainThemeIndustrial,
		TrainThemeVintage,
		TrainThemeSciFi,
		TrainThemeRusty,
	}
}

// TrainCargoModes returns all 4 cargo modes in canonical order.
func TrainCargoModes() []string {
	return []string{
		TrainCargoOre,
		TrainCargoCoal,
		TrainCargoGems,
		TrainCargoEmpty,
	}
}

// DefaultTrainGaugeForType returns the default track gauge in meters for a rail vehicle type.
func DefaultTrainGaugeForType(trainType string) float64 {
	if strings.EqualFold(strings.TrimSpace(trainType), TrainTypeMinecart) {
		return DefaultTrainMiningGauge
	}
	return DefaultTrainStandardGauge
}

// TrainSpec configures procedural rail rolling-stock and mining cart generation.
// All rail vehicles rest with wheel rail contact at Y = 0, face +Z, are symmetric across X = 0,
// align flanged wheels to Gauge, and expose an articulated glTF hierarchy:
// train_body -> bogie_front / bogie_rear -> wheel_axle_* plus socket_coupler_front / socket_coupler_rear.
type TrainSpec struct {
	Type  string  `json:"type"`
	Theme string  `json:"theme,omitempty"`
	Cargo string  `json:"cargo,omitempty"`
	Gauge float64 `json:"gauge,omitempty"` // track gauge in meters (0 = auto: 0.6m minecart, 1.435m others)
	Scale float64 `json:"scale,omitempty"`
	Seed  int64   `json:"seed,omitempty"`
}

// TrainNodeInfo describes one articulated mesh or socket node in the rail vehicle hierarchy.
type TrainNodeInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent,omitempty"`
	Kind          string     `json:"kind"` // "mesh" or "socket"
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
	Triangles     int        `json:"triangles,omitempty"`
}

// TrainSocketInfo describes one empty coupler socket node attached to train_body.
type TrainSocketInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent"`
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
}

// TrainStats summarizes a generated articulated procedural rail vehicle.
type TrainStats struct {
	Type        string            `json:"type"`
	Theme       string            `json:"theme"`
	Cargo       string            `json:"cargo"`
	Gauge       float64           `json:"gauge"`
	WheelRadius float64           `json:"wheelRadius"`
	AxleCount   int               `json:"axleCount"`
	Scale       float64           `json:"scale"`
	Seed        int64             `json:"seed"`
	Vertices    int               `json:"vertices"`
	Triangles   int               `json:"triangles"`
	Materials   []string          `json:"materials"`
	Bounds      scenecore4.Box    `json:"bounds"`
	HasTangents bool              `json:"hasTangents"`
	Nodes       []TrainNodeInfo   `json:"nodes"`
	Sockets     []TrainSocketInfo `json:"sockets"`
}

type trainThemePalette struct {
	bodyHex          string
	bodyRough        float32
	bodyMetal        float32
	accentHex        string
	accentRough      float32
	accentMetal      float32
	metalHex         string
	metalRough       float32
	metalMetal       float32
	woodHex          string
	woodRough        float32
	woodMetal        float32
	glassHex         string
	glassRough       float32
	glassMetal       float32
	glassTrans       float32
	emissiveHex      string
	emissiveStrength float32
}

func resolveTrainTheme(theme string) (string, trainThemePalette, error) {
	t := strings.ToLower(strings.TrimSpace(theme))
	if t == "" {
		t = DefaultTrainTheme
	}
	switch t {
	case TrainThemeIndustrial:
		return t, trainThemePalette{
			bodyHex: "#3e586e", bodyRough: 0.48, bodyMetal: 0.34,
			accentHex: "#d68c24", accentRough: 0.44, accentMetal: 0.28,
			metalHex: "#3a3f46", metalRough: 0.34, metalMetal: 0.86,
			woodHex: "#7a5638", woodRough: 0.78, woodMetal: 0.04,
			glassHex: "#1c384d", glassRough: 0.08, glassMetal: 0.12, glassTrans: 0.45,
			emissiveHex: "#ffd266", emissiveStrength: 2.8,
		}, nil
	case TrainThemeVintage:
		return t, trainThemePalette{
			bodyHex: "#7b2626", bodyRough: 0.42, bodyMetal: 0.22,
			accentHex: "#c9a042", accentRough: 0.34, accentMetal: 0.65,
			metalHex: "#26282b", metalRough: 0.38, metalMetal: 0.84,
			woodHex: "#664026", woodRough: 0.70, woodMetal: 0.04,
			glassHex: "#253e4a", glassRough: 0.10, glassMetal: 0.08, glassTrans: 0.42,
			emissiveHex: "#ffbb55", emissiveStrength: 2.6,
		}, nil
	case TrainThemeSciFi:
		return t, trainThemePalette{
			bodyHex: "#d2dae4", bodyRough: 0.24, bodyMetal: 0.28,
			accentHex: "#245c96", accentRough: 0.30, accentMetal: 0.42,
			metalHex: "#515c6b", metalRough: 0.24, metalMetal: 0.90,
			woodHex: "#3d4652", woodRough: 0.50, woodMetal: 0.36,
			glassHex: "#10283d", glassRough: 0.06, glassMetal: 0.18, glassTrans: 0.52,
			emissiveHex: "#22e6ff", emissiveStrength: 3.2,
		}, nil
	case TrainThemeRusty:
		return t, trainThemePalette{
			bodyHex: "#6e422c", bodyRough: 0.82, bodyMetal: 0.32,
			accentHex: "#8c5630", accentRough: 0.78, accentMetal: 0.26,
			metalHex: "#4f3e35", metalRough: 0.72, metalMetal: 0.64,
			woodHex: "#544132", woodRough: 0.88, woodMetal: 0.02,
			glassHex: "#323d3b", glassRough: 0.32, glassMetal: 0.08, glassTrans: 0.28,
			emissiveHex: "#ff7722", emissiveStrength: 2.2,
		}, nil
	default:
		return "", trainThemePalette{}, fmt.Errorf("scene: unsupported train theme %q (want one of: %s)", theme, strings.Join(TrainThemes(), ", "))
	}
}

type trainCargoPalette struct {
	hex      string
	rough    float32
	metal    float32
	emissive float32
}

func resolveTrainCargo(cargo string) (string, trainCargoPalette, error) {
	c := strings.ToLower(strings.TrimSpace(cargo))
	if c == "" {
		c = DefaultTrainCargo
	}
	switch c {
	case TrainCargoOre:
		return c, trainCargoPalette{hex: "#8a5c3a", rough: 0.72, metal: 0.42, emissive: 0}, nil
	case TrainCargoCoal:
		return c, trainCargoPalette{hex: "#1c1d20", rough: 0.64, metal: 0.12, emissive: 0}, nil
	case TrainCargoGems:
		return c, trainCargoPalette{hex: "#28e0b8", rough: 0.12, metal: 0.18, emissive: 1.4}, nil
	case TrainCargoEmpty:
		return c, trainCargoPalette{hex: "#666666", rough: 0.8, metal: 0, emissive: 0}, nil
	default:
		return "", trainCargoPalette{}, fmt.Errorf("scene: unsupported train cargo %q (want one of: %s)", cargo, strings.Join(TrainCargoModes(), ", "))
	}
}

type resolvedTrainSpec struct {
	trainType    string
	theme        string
	palette      trainThemePalette
	cargo        string
	cargoPalette trainCargoPalette
	gauge        float64
	scale        float64
	seed         int64
}

func resolveTrainSpec(spec TrainSpec) (resolvedTrainSpec, error) {
	tType := strings.ToLower(strings.TrimSpace(spec.Type))
	if tType == "" {
		tType = DefaultTrainType
	}
	valid := false
	for _, t := range TrainTypes() {
		if tType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedTrainSpec{}, fmt.Errorf("scene: unsupported train type %q (want one of: %s)", spec.Type, strings.Join(TrainTypes(), ", "))
	}

	theme, palette, err := resolveTrainTheme(spec.Theme)
	if err != nil {
		return resolvedTrainSpec{}, err
	}

	cargo, cargoPalette, err := resolveTrainCargo(spec.Cargo)
	if err != nil {
		return resolvedTrainSpec{}, err
	}

	gauge := spec.Gauge
	if gauge == 0 {
		gauge = DefaultTrainGaugeForType(tType)
	}
	if !sceneprop.IsPositiveFinite(gauge) {
		return resolvedTrainSpec{}, fmt.Errorf("scene: train gauge must be positive, got %v", spec.Gauge)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultTrainScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedTrainSpec{}, fmt.Errorf("scene: train scale must be positive, got %v", spec.Scale)
	}

	return resolvedTrainSpec{
		trainType:    tType,
		theme:        theme,
		palette:      palette,
		cargo:        cargo,
		cargoPalette: cargoPalette,
		gauge:        gauge,
		scale:        scale,
		seed:         spec.Seed,
	}, nil
}

// trainPartBuilders groups the 7 PBR material slot mesh builders for one articulated node.
type trainPartBuilders struct {
	body     sceneprop.VehicleMeshBuilder
	accent   sceneprop.VehicleMeshBuilder
	metal    sceneprop.VehicleMeshBuilder
	wood     sceneprop.VehicleMeshBuilder
	glass    sceneprop.VehicleMeshBuilder
	emissive sceneprop.VehicleMeshBuilder
	cargo    sceneprop.VehicleMeshBuilder
}

type trainAxleSpec struct {
	name   string
	localZ float64 // relative to parent bogie node
}

type trainBogieAssembly struct {
	name     string
	pivotPos [3]float64 // local translation under train_body
	frame    trainPartBuilders
	axles    []trainAxleSpec
}

type trainSocketDef struct {
	name     string
	localPos [3]float64
}

type trainAssembly struct {
	body        trainPartBuilders
	bogies      []trainBogieAssembly
	wheelRadius float64
	sockets     []trainSocketDef
}

// BuildTrain generates a deterministic articulated procedural rail vehicle or mining cart with a
// multi-node glTF hierarchy: train_body -> bogie_front / bogie_rear -> wheel_axle_*, plus
// socket_coupler_front / socket_coupler_rear empty nodes.
// Wheels are aligned to the track gauge and rest flush on Y = 0.
func BuildTrain(spec TrainSpec) (*sceneclothedit1.Scene, TrainStats, error) {
	norm, err := resolveTrainSpec(spec)
	if err != nil {
		return nil, TrainStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var asm trainAssembly

	switch norm.trainType {
	case TrainTypeMinecart:
		buildTrainMinecart(&asm, norm.gauge, norm.scale, norm.cargo, rng)
	case TrainTypeLocomotive:
		buildTrainLocomotive(&asm, norm.gauge, norm.scale, rng)
	case TrainTypeBoxcar:
		buildTrainBoxcar(&asm, norm.gauge, norm.scale, rng)
	case TrainTypeFlatcar:
		buildTrainFlatcar(&asm, norm.gauge, norm.scale, norm.cargo, rng)
	case TrainTypeTram:
		buildTrainTram(&asm, norm.gauge, norm.scale, rng)
	case TrainTypeMonorail:
		buildTrainMonorail(&asm, norm.gauge, norm.scale, rng)
	}

	bodyCol, err := scenescatter.ParseCurveColor(norm.palette.bodyHex)
	if err != nil {
		return nil, TrainStats{}, err
	}
	accentCol, err := scenescatter.ParseCurveColor(norm.palette.accentHex)
	if err != nil {
		return nil, TrainStats{}, err
	}
	metalCol, err := scenescatter.ParseCurveColor(norm.palette.metalHex)
	if err != nil {
		return nil, TrainStats{}, err
	}
	woodCol, err := scenescatter.ParseCurveColor(norm.palette.woodHex)
	if err != nil {
		return nil, TrainStats{}, err
	}
	glassCol, err := scenescatter.ParseCurveColor(norm.palette.glassHex)
	if err != nil {
		return nil, TrainStats{}, err
	}
	emissiveCol, err := scenescatter.ParseCurveColor(norm.palette.emissiveHex)
	if err != nil {
		return nil, TrainStats{}, err
	}
	cargoCol, err := scenescatter.ParseCurveColor(norm.cargoPalette.hex)
	if err != nil {
		return nil, TrainStats{}, err
	}

	type matDef struct {
		id   uint32
		name string
		mat  scenemodel.Material
	}
	cargoMat := scenemodel.Material{
		Name:      "cargo",
		BaseColor: cargoCol,
		Roughness: norm.cargoPalette.rough,
		Metallic:  norm.cargoPalette.metal,
	}
	if norm.cargoPalette.emissive > 0 {
		cargoMat.Emissive = math3d.Vec3{
			X: cargoCol.X * norm.cargoPalette.emissive,
			Y: cargoCol.Y * norm.cargoPalette.emissive,
			Z: cargoCol.Z * norm.cargoPalette.emissive,
		}
	}

	matDefs := []matDef{
		{
			id: 1, name: "body",
			mat: scenemodel.Material{
				Name:      "body",
				BaseColor: bodyCol,
				Roughness: norm.palette.bodyRough,
				Metallic:  norm.palette.bodyMetal,
			},
		},
		{
			id: 2, name: "accent",
			mat: scenemodel.Material{
				Name:      "accent",
				BaseColor: accentCol,
				Roughness: norm.palette.accentRough,
				Metallic:  norm.palette.accentMetal,
			},
		},
		{
			id: 3, name: "metal",
			mat: scenemodel.Material{
				Name:      "metal",
				BaseColor: metalCol,
				Roughness: norm.palette.metalRough,
				Metallic:  norm.palette.metalMetal,
			},
		},
		{
			id: 4, name: "wood",
			mat: scenemodel.Material{
				Name:      "wood",
				BaseColor: woodCol,
				Roughness: norm.palette.woodRough,
				Metallic:  norm.palette.woodMetal,
			},
		},
		{
			id: 5, name: "glass",
			mat: scenemodel.Material{
				Name:         "glass",
				BaseColor:    glassCol,
				Roughness:    norm.palette.glassRough,
				Metallic:     norm.palette.glassMetal,
				Transmission: norm.palette.glassTrans,
				IOR:          1.50,
			},
		},
		{
			id: 6, name: "emissive",
			mat: scenemodel.Material{
				Name:      "emissive",
				BaseColor: emissiveCol,
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive: math3d.Vec3{
					X: emissiveCol.X * norm.palette.emissiveStrength,
					Y: emissiveCol.Y * norm.palette.emissiveStrength,
					Z: emissiveCol.Z * norm.palette.emissiveStrength,
				},
			},
		},
		{
			id: 7, name: "cargo",
			mat: cargoMat,
		},
	}

	layerRoot := scene3d.NewNode("main")
	bodyNode := scene3d.NewNode("train_body")
	if err := layerRoot.AddChild(bodyNode); err != nil {
		return nil, TrainStats{}, err
	}

	type nodeBuild struct {
		name     string
		parent   string
		node     *scene3d.Node
		builders *trainPartBuilders
	}

	objects := map[string]*scene3d.Node{
		"train_body": bodyNode,
	}
	nodeBuilds := []nodeBuild{
		{name: "train_body", parent: "", node: bodyNode, builders: &asm.body},
	}

	axleCount := 0
	for bi := range asm.bogies {
		bg := &asm.bogies[bi]
		bgNode := scene3d.NewNode(bg.name)
		bgNode.SetPosition(math3d.Vec3{
			X: float32(bg.pivotPos[0]),
			Y: float32(bg.pivotPos[1]),
			Z: float32(bg.pivotPos[2]),
		})
		if err := bodyNode.AddChild(bgNode); err != nil {
			return nil, TrainStats{}, err
		}
		objects[bg.name] = bgNode
		nodeBuilds = append(nodeBuilds, nodeBuild{
			name:     bg.name,
			parent:   "train_body",
			node:     bgNode,
			builders: &bg.frame,
		})

		for _, ax := range bg.axles {
			axNode := scene3d.NewNode(ax.name)
			axNode.SetPosition(math3d.Vec3{
				X: 0,
				Y: float32(asm.wheelRadius - bg.pivotPos[1]),
				Z: float32(ax.localZ),
			})
			if err := bgNode.AddChild(axNode); err != nil {
				return nil, TrainStats{}, err
			}
			objects[ax.name] = axNode

			axleBuilders := new(trainPartBuilders)
			buildTrainWheelAxle(axleBuilders, norm.gauge, asm.wheelRadius, norm.scale, norm.trainType == TrainTypeMonorail)
			nodeBuilds = append(nodeBuilds, nodeBuild{
				name:     ax.name,
				parent:   bg.name,
				node:     axNode,
				builders: axleBuilders,
			})
			axleCount++
		}
	}

	socketNodes := make([]*scene3d.Node, 0, len(asm.sockets))
	for _, sd := range asm.sockets {
		sn := scene3d.NewNode(sd.name)
		sn.SetPosition(math3d.Vec3{
			X: float32(sd.localPos[0]),
			Y: float32(sd.localPos[1]),
			Z: float32(sd.localPos[2]),
		})
		if err := bodyNode.AddChild(sn); err != nil {
			return nil, TrainStats{}, err
		}
		socketNodes = append(socketNodes, sn)
		objects[sd.name] = sn
	}

	var (
		drawables   []*scenemodel.Drawable
		matNames    = make(map[uint32]string)
		usedMatSet  = make(map[uint32]bool)
		nextMeshID  = uint32(1)
		totalVerts  int
		totalTris   int
		hasTangents = true
		nodeInfos   []TrainNodeInfo
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, nb := range nodeBuilds {
		slots := []*sceneprop.VehicleMeshBuilder{
			&nb.builders.body,
			&nb.builders.accent,
			&nb.builders.metal,
			&nb.builders.wood,
			&nb.builders.glass,
			&nb.builders.emissive,
			&nb.builders.cargo,
		}
		var parts []scenemodel.Part
		nodeTris := 0
		worldMat := nb.node.WorldMatrix()

		for si, b := range slots {
			if len(b.Pos) == 0 || len(b.Idx) == 0 {
				continue
			}
			md := matDefs[si]
			mesh := sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.Pos,
				Normals:   b.Nrm,
				UVs:       b.Uv,
				Indices:   b.Idx,
			})
			if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
				return nil, TrainStats{}, fmt.Errorf("scene: train %s %s/%s tangents: %w", norm.trainType, nb.name, md.name, err)
			}
			if len(mesh.Tangents) != len(mesh.Positions) {
				hasTangents = false
			}
			for _, p := range mesh.Positions {
				wp := worldMat.TransformPoint(p)
				bounds.Min[0] = min(bounds.Min[0], float64(wp.X))
				bounds.Min[1] = min(bounds.Min[1], float64(wp.Y))
				bounds.Min[2] = min(bounds.Min[2], float64(wp.Z))
				bounds.Max[0] = max(bounds.Max[0], float64(wp.X))
				bounds.Max[1] = max(bounds.Max[1], float64(wp.Y))
				bounds.Max[2] = max(bounds.Max[2], float64(wp.Z))
			}

			parts = append(parts, scenemodel.Part{
				Mesh:       mesh,
				MeshID:     nextMeshID,
				MaterialID: md.id,
				Material:   md.mat,
			})
			nextMeshID++
			matNames[md.id] = md.name
			usedMatSet[md.id] = true
			totalVerts += len(mesh.Positions)
			tris := len(mesh.Indices) / 3
			totalTris += tris
			nodeTris += tris
		}

		if len(parts) == 0 {
			return nil, TrainStats{}, fmt.Errorf("scene: train %s node %s produced no geometry", norm.trainType, nb.name)
		}

		drawables = append(drawables, &scenemodel.Drawable{
			Node:   nb.node,
			Object: nb.name,
			Parts:  parts,
		})

		wt := nb.node.WorldTransform()
		nodeInfos = append(nodeInfos, TrainNodeInfo{
			Name:          nb.name,
			Parent:        nb.parent,
			Kind:          "mesh",
			LocalPosition: vec3ToArray64(nb.node.Local.Pos),
			WorldPosition: vec3ToArray64(wt.Pos),
			Triangles:     nodeTris,
		})
	}

	usedMats := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if usedMatSet[md.id] {
			usedMats = append(usedMats, md.name)
		}
	}

	socketInfos := make([]TrainSocketInfo, 0, len(socketNodes))
	for _, sn := range socketNodes {
		wt := sn.WorldTransform()
		si := TrainSocketInfo{
			Name:          sn.Name,
			Parent:        "train_body",
			LocalPosition: vec3ToArray64(sn.Local.Pos),
			WorldPosition: vec3ToArray64(wt.Pos),
		}
		socketInfos = append(socketInfos, si)
		nodeInfos = append(nodeInfos, TrainNodeInfo{
			Name:          sn.Name,
			Parent:        "train_body",
			Kind:          "socket",
			LocalPosition: si.LocalPosition,
			WorldPosition: si.WorldPosition,
		})
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layerRoot},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID - 1),
		Materials: len(usedMats),
	}

	fileStem := "train_" + strings.ReplaceAll(norm.trainType, "-", "_")
	sc := &sceneclothedit1.Scene{
		Path:          fileStem + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	stats := TrainStats{
		Type:        norm.trainType,
		Theme:       norm.theme,
		Cargo:       norm.cargo,
		Gauge:       roundTurretCoord(norm.gauge),
		WheelRadius: roundTurretCoord(asm.wheelRadius),
		AxleCount:   axleCount,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
		Nodes:       nodeInfos,
		Sockets:     socketInfos,
	}
	return sc, stats, nil
}

// ExportTrainGLB exports a rail vehicle Scene to binary glTF 2.0 (.glb), preserving the
// articulated node hierarchy (train_body -> bogie_front / bogie_rear -> wheel_axle_*)
// and attaching empty coupler socket nodes under train_body.
func ExportTrainGLB(sc *sceneclothedit1.Scene, stats TrainStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil train scene")
	}
	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, report, err
	}
	if len(stats.Sockets) == 0 {
		return glb, report, nil
	}

	patched, added, err := injectTrainSocketNodes(glb, stats.Sockets)
	if err != nil {
		return nil, report, err
	}
	report.Nodes += added
	return patched, report, nil
}

// injectTrainSocketNodes appends empty coupler socket nodes under their parent nodes
// in the exported GLB without modifying binary buffers or accessors.
func injectTrainSocketNodes(glb []byte, sockets []TrainSocketInfo) ([]byte, int, error) {
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: unpack train glb: %w", err)
	}
	nodesRaw, ok := rawDoc["nodes"]
	if !ok {
		return nil, 0, fmt.Errorf("scene: train glb missing nodes array")
	}
	var nodes []map[string]any
	if err := json.Unmarshal(nodesRaw, &nodes); err != nil {
		return nil, 0, fmt.Errorf("scene: decode train glb nodes: %w", err)
	}

	nodeIndexByName := make(map[string]int, len(nodes))
	for i, n := range nodes {
		if name, ok := n["name"].(string); ok && name != "" {
			nodeIndexByName[name] = i
		}
	}

	added := 0
	for _, s := range sockets {
		parentIdx, ok := nodeIndexByName[s.Parent]
		if !ok {
			return nil, 0, fmt.Errorf("scene: train socket %q parent node %q not found in glb", s.Name, s.Parent)
		}
		sockNode := map[string]any{
			"name": s.Name,
		}
		if s.LocalPosition[0] != 0 || s.LocalPosition[1] != 0 || s.LocalPosition[2] != 0 {
			sockNode["translation"] = []float64{
				roundTurretCoord(s.LocalPosition[0]),
				roundTurretCoord(s.LocalPosition[1]),
				roundTurretCoord(s.LocalPosition[2]),
			}
		}
		childIdx := len(nodes)
		nodes = append(nodes, sockNode)
		nodeIndexByName[s.Name] = childIdx

		var children []int
		if rawChildren, exists := nodes[parentIdx]["children"]; exists {
			switch existing := rawChildren.(type) {
			case []any:
				for _, item := range existing {
					if f, ok := item.(float64); ok {
						children = append(children, int(f))
					}
				}
			case []int:
				children = append(children, existing...)
			}
		}
		children = append(children, childIdx)
		nodes[parentIdx]["children"] = children
		added++
	}

	encodedNodes, err := json.Marshal(nodes)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode train glb nodes: %w", err)
	}
	rawDoc["nodes"] = encodedNodes
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode train glb json: %w", err)
	}
	return scenecore1.PackGLB(jb, bin), added, nil
}

// buildTrainWheelAxle builds a flanged steel wheelset centered at local (0, 0, 0),
// with wheel tread centers aligned to ±(gauge/2)*s and outer flange radius wheelR
// touching local Y = -wheelR (world Y = 0). Using 20 segments (multiple of 4) ensures
// exact vertices at -Y.
func buildTrainWheelAxle(b *trainPartBuilders, gauge, wheelR, s float64, monorailRoller bool) {
	halfG := 0.5 * gauge * s
	treadW := min(wheelR*0.30, max(halfG*0.32, 0.04*s))
	flangeW := treadW * 0.24
	treadR := wheelR * 0.92
	hubR := wheelR * 0.38
	axleR := wheelR * 0.20

	// Solid steel axle connecting left and right wheels.
	axleHalfLen := halfG + treadW*0.72
	b.metal.AddCylinderAxis([3]float64{-axleHalfLen, 0, 0}, [3]float64{axleHalfLen, 0, 0}, axleR, axleR, 12, true, true)

	// Left and right flanged steel wheels (20 radial segments = multiple of 4 for exact Y = -wheelR).
	for _, sign := range []float64{-1, 1} {
		cx := sign * halfG
		// Outer tread cylinder.
		xIn := cx - sign*(treadW*0.5)
		xOut := cx + sign*(treadW*0.5)
		if xIn > xOut {
			xIn, xOut = xOut, xIn
		}
		b.metal.AddCylinderAxis([3]float64{xIn, 0, 0}, [3]float64{xOut, 0, 0}, treadR, treadR, 20, true, true)

		// Inner rail flange ring (largest radius = wheelR, sits flush at world Y = 0).
		if !monorailRoller {
			fCenter := cx - sign*(treadW*0.5-flangeW*0.5)
			b.metal.AddCylinderAxis(
				[3]float64{fCenter - flangeW*0.5, 0, 0},
				[3]float64{fCenter + flangeW*0.5, 0, 0},
				wheelR, wheelR, 20, true, true,
			)
		} else {
			// Monorail rubber-tired guide roller with full-width outer tire touching Y = 0.
			b.accent.AddCylinderAxis([3]float64{xIn, 0, 0}, [3]float64{xOut, 0, 0}, wheelR, wheelR, 20, true, true)
		}

		// Central hub boss and visible rotation spokes.
		hIn := cx - sign*(treadW*0.62)
		hOut := cx + sign*(treadW*0.68)
		if hIn > hOut {
			hIn, hOut = hOut, hIn
		}
		b.metal.AddCylinderAxis([3]float64{hIn, 0, 0}, [3]float64{hOut, 0, 0}, hubR, hubR, 12, true, true)

		// Cross spokes inside wheel web so wheel spin is clearly readable in motion.
		spokeThick := wheelR * 0.10
		spokeHalf := treadR * 0.78
		sx0 := cx - treadW*0.54
		sx1 := cx + treadW*0.54
		b.accent.AddBox(sx0, sx1, -spokeHalf, spokeHalf, -spokeThick, spokeThick)
		b.accent.AddBox(sx0, sx1, -spokeThick, spokeThick, -spokeHalf, spokeHalf)
	}
}

// buildStandardBogieFrame builds a 2-axle rail bogie frame in bogie local coordinates,
// centered at the swivel kingpin (0, 0, 0) where world Y = pivotY.
func buildStandardBogieFrame(b *trainPartBuilders, gauge, wheelR, axleHalfSpread, pivotY, s float64, heavy bool) {
	halfG := 0.5 * gauge * s
	sideOffset := wheelR*0.32 + 0.07*s
	sideX := halfG + sideOffset
	sideW := 0.085 * s
	if heavy {
		sideW = 0.11 * s
	}

	axleLocalY := wheelR - pivotY
	frameY0 := axleLocalY - wheelR*0.24
	frameY1 := axleLocalY + wheelR*0.42
	frameHalfZ := axleHalfSpread + wheelR*0.72

	// Cast steel sideframes outside the wheels.
	b.metal.AddMirroredBox(sideX-sideW*0.5, sideX+sideW*0.5, frameY0, frameY1, -frameHalfZ, frameHalfZ)

	// Upper arch / equalization bar over each axle.
	b.metal.AddMirroredBox(sideX-sideW*0.6, sideX+sideW*0.6, frameY1, frameY1+0.08*s, -axleHalfSpread*0.85, axleHalfSpread*0.85)

	// Axle journal boxes at both axles.
	jbHalfZ := wheelR * 0.28
	for _, az := range []float64{-axleHalfSpread, axleHalfSpread} {
		b.metal.AddMirroredBox(sideX-sideW*0.75, sideX+sideW*0.75, axleLocalY-wheelR*0.28, axleLocalY+wheelR*0.28, az-jbHalfZ, az+jbHalfZ)
	}

	// Transverse bolster beam and swivel kingpin plate.
	bolsterHalfZ := 0.18 * s
	if heavy {
		bolsterHalfZ = 0.24 * s
	}
	b.metal.AddBox(-sideX, sideX, axleLocalY+wheelR*0.18, 0.02*s, -bolsterHalfZ, bolsterHalfZ)
	b.metal.AddCylinderAxis([3]float64{0, -0.02 * s, 0}, [3]float64{0, 0.06 * s, 0}, 0.24*s, 0.22*s, 12, true, true)

	// End transoms tying sideframes together.
	transomW := 0.06 * s
	b.metal.AddBox(-sideX, sideX, frameY0+0.04*s, frameY1-0.04*s, frameHalfZ-transomW, frameHalfZ)
	b.metal.AddBox(-sideX, sideX, frameY0+0.04*s, frameY1-0.04*s, -frameHalfZ, -frameHalfZ+transomW)

	// Coil spring packs on both sides of the bolster.
	springR := 0.055 * s
	for _, dz := range []float64{-0.08 * s, 0.08 * s} {
		b.accent.AddMirroredCylinderAxis(
			[3]float64{sideX, frameY0 + 0.03*s, dz},
			[3]float64{sideX, frameY1 - 0.02*s, dz},
			springR, springR, 8, true, true,
		)
	}
}

// addKnuckleCoupler adds a stylized rail knuckle coupler extending along +Z (dir = +1) or -Z (dir = -1).
func addKnuckleCoupler(b *trainPartBuilders, y, baseZ, dir, s float64) float64 {
	z0 := baseZ
	z1 := baseZ + dir*0.22*s
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// Draft gear housing and shank.
	b.metal.AddBox(-0.14*s, 0.14*s, y-0.09*s, y+0.09*s, z0, z1)
	headZ0 := baseZ + dir*0.20*s
	headZ1 := baseZ + dir*0.36*s
	if headZ0 > headZ1 {
		headZ0, headZ1 = headZ1, headZ0
	}
	b.metal.AddBox(-0.16*s, 0.16*s, y-0.12*s, y+0.12*s, headZ0, headZ1)
	// Buffer pads on left/right of end beam.
	bufZ0 := baseZ
	bufZ1 := baseZ + dir*0.18*s
	if bufZ0 > bufZ1 {
		bufZ0, bufZ1 = bufZ1, bufZ0
	}
	b.metal.AddMirroredCylinderAxis([3]float64{0.68 * s, y, bufZ0}, [3]float64{0.68 * s, y, bufZ1}, 0.09*s, 0.11*s, 10, true, true)
	return baseZ + dir*0.36*s
}

// buildTrainMinecart constructs a riveted iron/wood trapezoidal mining ore cart with
// 4 flanged steel wheels (2 articulated axles), bumper bars, and optional ore/coal/gems cargo mound.
func buildTrainMinecart(asm *trainAssembly, gauge, s float64, cargo string, rng *sceneprop.PropRNG) {
	wheelR := 0.16 * s
	asm.wheelRadius = wheelR
	halfG := 0.5 * gauge * s
	axleZ := 0.42 * s
	chassisY0 := wheelR*2.0 - 0.02*s // 0.30*s
	chassisY1 := chassisY0 + 0.09*s  // 0.39*s

	// Chassis beams wide enough to clear any requested track gauge.
	frameHalfX := max(0.34*s, halfG+0.06*s)
	frameHalfZ := 0.72 * s
	asm.body.metal.AddMirroredBox(frameHalfX-0.06*s, frameHalfX, chassisY0, chassisY1, -frameHalfZ, frameHalfZ)
	asm.body.metal.AddBox(-frameHalfX, frameHalfX, chassisY0, chassisY1, -frameHalfZ, -frameHalfZ+0.08*s)
	asm.body.metal.AddBox(-frameHalfX, frameHalfX, chassisY0, chassisY1, frameHalfZ-0.08*s, frameHalfZ)
	asm.body.wood.AddBox(-frameHalfX+0.05*s, frameHalfX-0.05*s, chassisY0+0.02*s, chassisY1+0.01*s, -frameHalfZ+0.08*s, frameHalfZ-0.08*s)

	// Front and rear heavy steel bumper bars + tow loops.
	bumperY := chassisY0 + 0.045*s
	bumperZ := frameHalfZ + 0.09*s
	asm.body.metal.AddBox(-0.28*s, 0.28*s, bumperY-0.045*s, bumperY+0.045*s, frameHalfZ, bumperZ)
	asm.body.metal.AddBox(-0.28*s, 0.28*s, bumperY-0.045*s, bumperY+0.045*s, -bumperZ, -frameHalfZ)
	asm.body.metal.AddCylinderAxis([3]float64{0, bumperY, bumperZ}, [3]float64{0, bumperY, bumperZ + 0.07*s}, 0.03*s, 0.03*s, 8, true, true)
	asm.body.metal.AddCylinderAxis([3]float64{0, bumperY, -bumperZ}, [3]float64{0, bumperY, -bumperZ - 0.07*s}, 0.03*s, 0.03*s, 8, true, true)

	// Trapezoidal ore hopper tub (flared outward from bottom to top rim, hollow interior).
	tubY0 := chassisY1
	tubY1 := tubY0 + 0.62*s
	botHX := 0.30 * s
	topHX := 0.46 * s
	botHZ := 0.56 * s
	topHZ := 0.70 * s
	wallT := 0.04 * s

	// Tub floor plate.
	asm.body.body.AddBox(-botHX, botHX, tubY0, tubY0+wallT, -botHZ, botHZ)

	// Left and right flared side walls (using oriented boxes tilted outward).
	sideRise := tubY1 - tubY0
	sideRunX := topHX - botHX
	sideSlopeLen := math.Hypot(sideRise, sideRunX)
	// +X wall normal points outward (+X, -Y) and up-axis tilts outward (+X, +Y).
	ayPos := scenescatter.CVecNormalize([3]float64{sideRunX, sideRise, 0})
	axPos := scenescatter.CVecNormalize([3]float64{sideRise, -sideRunX, 0})
	az := [3]float64{0, 0, 1}
	midY := 0.5 * (tubY0 + tubY1)
	midX := 0.5 * (botHX + topHX)
	midZ := 0.5 * (botHZ + topHZ)
	asm.body.body.AddMirroredOrientedBox([3]float64{midX, midY, 0}, axPos, ayPos, az, wallT, sideSlopeLen, midZ*2.0)

	// Front and rear flared end walls.
	endRunZ := topHZ - botHZ
	endSlopeLen := math.Hypot(sideRise, endRunZ)
	ayFront := scenescatter.CVecNormalize([3]float64{0, sideRise, endRunZ})
	azFront := scenescatter.CVecNormalize([3]float64{0, -endRunZ, sideRise})
	axUnit := [3]float64{1, 0, 0}
	asm.body.body.AddOrientedBox([3]float64{0, midY, midZ}, axUnit, ayFront, azFront, midX*2.0+wallT, endSlopeLen, wallT)
	ayRear := scenescatter.CVecNormalize([3]float64{0, sideRise, -endRunZ})
	azRear := scenescatter.CVecNormalize([3]float64{0, endRunZ, sideRise})
	asm.body.body.AddOrientedBox([3]float64{0, midY, -midZ}, axUnit, ayRear, azRear, midX*2.0+wallT, endSlopeLen, wallT)

	// Rolled top rim rail around the hopper lip.
	rimH := 0.045 * s
	rimW := 0.055 * s
	asm.body.accent.AddMirroredBox(topHX-rimW*0.4, topHX+rimW*0.6, tubY1-rimH*0.5, tubY1+rimH*0.5, -topHZ-rimW*0.5, topHZ+rimW*0.5)
	asm.body.accent.AddBox(-topHX-rimW*0.5, topHX+rimW*0.5, tubY1-rimH*0.5, tubY1+rimH*0.5, topHZ-rimW*0.4, topHZ+rimW*0.6)
	asm.body.accent.AddBox(-topHX-rimW*0.5, topHX+rimW*0.5, tubY1-rimH*0.5, tubY1+rimH*0.5, -topHZ-rimW*0.6, -topHZ+rimW*0.4)

	// Exterior reinforcing ribs and rivet rows along both flanks.
	for _, rz := range []float64{-0.36 * s, 0, 0.36 * s} {
		asm.body.metal.AddMirroredOrientedBox([3]float64{midX + wallT*0.6, midY, rz}, axPos, ayPos, az, 0.028*s, sideSlopeLen*0.92, 0.05*s)
		// Rivet heads along the rib.
		for ri := range 3 {
			t := 0.22 + 0.28*float64(ri)
			rx := botHX + sideRunX*t + wallT*0.95
			ry := tubY0 + sideRise*t
			asm.body.accent.AddMirroredBox(rx-0.014*s, rx+0.014*s, ry-0.014*s, ry+0.014*s, rz-0.014*s, rz+0.014*s)
		}
	}

	// Optional cargo mound inside the hopper tub.
	if cargo != TrainCargoEmpty {
		moundBaseY := tubY0 + wallT*1.2
		moundTopY := tubY1 + 0.16*s
		if cargo == TrainCargoCoal {
			moundTopY = tubY1 + 0.14*s
		}
		// Base heaped mound filling the tub.
		asm.body.cargo.AddUVSphere(
			[3]float64{0, tubY1 - 0.14*s, 0},
			topHX*0.86, (moundTopY-(tubY1-0.14*s))*0.92, topHZ*0.86,
			8, 12,
		)
		// Fill lower bed so there are no gaps near the rim.
		asm.body.cargo.AddBox(-botHX*0.92, botHX*0.92, moundBaseY, tubY1-0.10*s, -botHZ*0.92, botHZ*0.92)

		switch cargo {
		case TrainCargoOre:
			// Seeded chunky ore boulders protruding above the rim.
			for range 12 {
				ox := rng.RangeF(-topHX*0.55, topHX*0.55)
				oz := rng.RangeF(-topHZ*0.55, topHZ*0.55)
				orx := rng.RangeF(0.06, 0.11) * s
				ory := rng.RangeF(0.05, 0.09) * s
				orz := rng.RangeF(0.06, 0.11) * s
				oy := tubY1 - 0.02*s + (1.0-math.Hypot(ox/topHX, oz/topHZ)*0.55)*0.12*s
				asm.body.cargo.AddUVSphere([3]float64{ox, oy, oz}, orx, ory, orz, 4, 6)
			}
		case TrainCargoCoal:
			// Dense angular matte coal lumps.
			for range 16 {
				cx := rng.RangeF(-topHX*0.60, topHX*0.60)
				cz := rng.RangeF(-topHZ*0.60, topHZ*0.60)
				cr := rng.RangeF(0.045, 0.085) * s
				cy := tubY1 - 0.03*s + (1.0-math.Hypot(cx/topHX, cz/topHZ)*0.5)*0.10*s
				asm.body.cargo.AddBox(cx-cr, cx+cr, cy-cr*0.7, cy+cr*0.8, cz-cr, cz+cr)
			}
		case TrainCargoGems:
			// Faceted hexagonal crystal spires jutting upward from the ore bed.
			for range 9 {
				gx := rng.RangeF(-topHX*0.50, topHX*0.50)
				gz := rng.RangeF(-topHZ*0.50, topHZ*0.50)
				gh := rng.RangeF(0.14, 0.26) * s
				gr := rng.RangeF(0.035, 0.062) * s
				tiltX := rng.RangeF(-0.08, 0.08) * s
				tiltZ := rng.RangeF(-0.08, 0.08) * s
				baseY := tubY1 - 0.06*s
				asm.body.cargo.AddCylinderAxis(
					[3]float64{gx, baseY, gz},
					[3]float64{gx + tiltX, baseY + gh, gz + tiltZ},
					gr, gr*0.18, 6, true, true,
				)
			}
		}
	}

	// Front and rear bogie bearing assemblies (1 wheel axle each).
	pivotY := chassisY0
	for _, bgSpec := range []struct {
		name     string
		axleName string
		z        float64
	}{
		{"bogie_front", "wheel_axle_0", axleZ},
		{"bogie_rear", "wheel_axle_1", -axleZ},
	} {
		bg := trainBogieAssembly{
			name:     bgSpec.name,
			pivotPos: [3]float64{0, pivotY, bgSpec.z},
			axles:    []trainAxleSpec{{name: bgSpec.axleName, localZ: 0}},
		}
		axleLocalY := wheelR - pivotY
		bearingX := halfG + wheelR*0.30
		bg.frame.metal.AddMirroredBox(bearingX-0.04*s, bearingX+0.04*s, axleLocalY-0.05*s, 0.01*s, -0.06*s, 0.06*s)
		bg.frame.metal.AddBox(-bearingX, bearingX, -0.04*s, 0.01*s, -0.05*s, 0.05*s)
		asm.bogies = append(asm.bogies, bg)
	}

	asm.sockets = []trainSocketDef{
		{name: "socket_coupler_front", localPos: [3]float64{0, bumperY, bumperZ + 0.07*s}},
		{name: "socket_coupler_rear", localPos: [3]float64{0, bumperY, -bumperZ - 0.07*s}},
	}
}

// buildTrainLocomotive constructs a classic steam/diesel rail engine with cylindrical boiler,
// smokestack, slatted cowcatcher plow, enclosed engineer cab with windows, glowing headlamp,
// and dual 2-axle wheel bogies.
func buildTrainLocomotive(asm *trainAssembly, gauge, s float64, rng *sceneprop.PropRNG) {
	wheelR := 0.46 * s
	asm.wheelRadius = wheelR
	bogiePivotY := wheelR*2.0 + 0.14*s // 1.06*s
	deckY0 := bogiePivotY + 0.04*s     // 1.10*s
	deckY1 := deckY0 + 0.24*s          // 1.34*s
	halfW := 1.34 * s
	halfL := 4.10 * s

	// Heavy underframe deck and side walkways.
	asm.body.metal.AddBox(-halfW, halfW, deckY0, deckY1, -halfL, halfL)
	asm.body.accent.AddMirroredBox(halfW-0.08*s, halfW+0.02*s, deckY0+0.04*s, deckY1+0.02*s, -halfL, halfL)

	// Side handrail stanchions and top rail along the boiler walkway.
	railY := deckY1 + 0.72*s
	asm.body.metal.AddMirroredCylinderAxis([3]float64{halfW - 0.06*s, railY, -1.2 * s}, [3]float64{halfW - 0.06*s, railY, halfL - 0.15*s}, 0.022*s, 0.022*s, 6, true, true)
	for _, pz := range []float64{-1.1 * s, 0.2 * s, 1.5 * s, 2.8 * s, halfL - 0.2*s} {
		asm.body.metal.AddMirroredCylinderAxis([3]float64{halfW - 0.06*s, deckY1, pz}, [3]float64{halfW - 0.06*s, railY, pz}, 0.02*s, 0.02*s, 6, true, true)
	}

	// Cylindrical boiler / main engine hood along +Z.
	boilerR := 0.86 * s
	boilerY := deckY1 + boilerR + 0.06*s
	boilerZ0 := -1.30 * s
	boilerZ1 := 3.55 * s
	asm.body.body.AddCylinderAxis([3]float64{0, boilerY, boilerZ0}, [3]float64{0, boilerY, boilerZ1}, boilerR, boilerR, 20, true, true)
	// Smokebox front face collar.
	asm.body.metal.AddCylinderAxis([3]float64{0, boilerY, boilerZ1 - 0.45*s}, [3]float64{0, boilerY, boilerZ1 + 0.06*s}, boilerR*1.01, boilerR*1.01, 20, true, true)
	// Boiler support saddle under the cylinder.
	asm.body.metal.AddBox(-0.78*s, 0.78*s, deckY1, boilerY-boilerR*0.35, boilerZ0+0.15*s, boilerZ1-0.15*s)
	// Brass/accent boiler bands.
	for _, bz := range []float64{-0.4 * s, 0.6 * s, 1.6 * s, 2.6 * s} {
		asm.body.accent.AddCylinderAxis([3]float64{0, boilerY, bz - 0.04*s}, [3]float64{0, boilerY, bz + 0.04*s}, boilerR*1.025, boilerR*1.025, 20, false, false)
	}

	// Flared smokestack near the front of the boiler.
	stackZ := 2.95 * s
	stackH := rng.RangeF(0.82, 0.96) * s
	stackBaseY := boilerY + boilerR*0.72
	asm.body.metal.AddCylinderAxis([3]float64{0, stackBaseY, stackZ}, [3]float64{0, stackBaseY + stackH*0.78, stackZ}, 0.22*s, 0.20*s, 14, true, true)
	asm.body.metal.AddCylinderAxis([3]float64{0, stackBaseY + stackH*0.78, stackZ}, [3]float64{0, stackBaseY + stackH, stackZ}, 0.20*s, 0.30*s, 14, true, true)

	// Steam dome & sand dome along the boiler top.
	domeY := boilerY + boilerR*0.82
	asm.body.accent.AddCylinderAxis([3]float64{0, domeY, 1.35 * s}, [3]float64{0, domeY + 0.38*s, 1.35 * s}, 0.30*s, 0.26*s, 14, true, true)
	asm.body.accent.AddUVSphere([3]float64{0, domeY + 0.38*s, 1.35 * s}, 0.26*s, 0.16*s, 0.26*s, 6, 12)
	asm.body.body.AddCylinderAxis([3]float64{0, domeY, 0.15 * s}, [3]float64{0, domeY + 0.30*s, 0.15 * s}, 0.26*s, 0.24*s, 12, true, true)

	// Side air brake reservoir cylinders under the running boards.
	asm.body.metal.AddMirroredCylinderAxis([3]float64{1.02 * s, deckY0 - 0.18*s, -0.4 * s}, [3]float64{1.02 * s, deckY0 - 0.18*s, 1.4 * s}, 0.16*s, 0.16*s, 10, true, true)

	// Glowing front headlamp in a metal housing on the smokebox nose.
	lampY := boilerY + 0.12*s
	lampZ := boilerZ1 + 0.06*s
	asm.body.metal.AddCylinderAxis([3]float64{0, lampY, lampZ}, [3]float64{0, lampY, lampZ + 0.20*s}, 0.22*s, 0.24*s, 14, true, true)
	asm.body.emissive.AddCylinderAxis([3]float64{0, lampY, lampZ + 0.18*s}, [3]float64{0, lampY, lampZ + 0.23*s}, 0.19*s, 0.19*s, 14, true, true)

	// V-shaped slatted cowcatcher plow at the front (+Z), staying cleanly above Y = 0.08*s.
	plowY0 := 0.10 * s
	plowY1 := deckY0
	plowZBack := halfL - 0.05*s
	plowZTip := halfL + 0.85*s
	// Top and bottom angled V-rails.
	for _, py := range []float64{plowY0 + 0.04*s, plowY1 - 0.04*s} {
		asm.body.metal.AddMirroredCylinderAxis([3]float64{0, py, plowZTip}, [3]float64{halfW * 0.92, py, plowZBack}, 0.045*s, 0.045*s, 8, true, true)
	}
	// Slatted plow bars.
	for i := range 5 {
		t := float64(i) / 4.0
		bx := t * halfW * 0.88
		bz := plowZTip + t*(plowZBack-plowZTip)
		asm.body.metal.AddMirroredCylinderAxis([3]float64{bx, plowY0 + 0.04*s, bz}, [3]float64{bx * 0.92, plowY1 - 0.02*s, plowZBack - 0.08*s}, 0.032*s, 0.032*s, 6, true, true)
	}

	// Enclosed rear engineer cab with windows and overhanging arched roof.
	cabZ0 := -halfL + 0.20*s
	cabZ1 := -1.25 * s
	cabW := 1.28 * s
	cabY0 := deckY1
	cabY1 := deckY1 + 2.28*s
	// Lower solid cab body.
	asm.body.body.AddBox(-cabW, cabW, cabY0, cabY0+1.18*s, cabZ0, cabZ1)
	// Upper corner pillars & window mullions.
	asm.body.body.AddMirroredBox(cabW-0.14*s, cabW, cabY0+1.18*s, cabY1, cabZ0, cabZ0+0.24*s)
	asm.body.body.AddMirroredBox(cabW-0.14*s, cabW, cabY0+1.18*s, cabY1, cabZ1-0.24*s, cabZ1)
	asm.body.body.AddMirroredBox(cabW-0.14*s, cabW, cabY0+1.18*s, cabY1, 0.5*(cabZ0+cabZ1)-0.08*s, 0.5*(cabZ0+cabZ1)+0.08*s)
	// Upper header band above windows.
	asm.body.body.AddBox(-cabW, cabW, cabY1-0.22*s, cabY1, cabZ0, cabZ1)
	// Rear cab wall with window cutout framing.
	asm.body.body.AddBox(-cabW, cabW, cabY0+1.18*s, cabY1, cabZ0, cabZ0+0.14*s)
	// Side and front cab windows (glass).
	asm.body.glass.AddMirroredBox(cabW-0.10*s, cabW-0.02*s, cabY0+1.20*s, cabY1-0.22*s, cabZ0+0.24*s, cabZ1-0.24*s)
	asm.body.glass.AddBox(-cabW+0.22*s, cabW-0.22*s, cabY0+1.28*s, cabY1-0.24*s, cabZ1-0.12*s, cabZ1+0.02*s)
	// Overhanging cab roof with clerestory cap.
	asm.body.accent.AddBox(-cabW-0.12*s, cabW+0.12*s, cabY1, cabY1+0.14*s, cabZ0-0.28*s, cabZ1+0.22*s)
	asm.body.accent.AddBox(-cabW*0.72, cabW*0.72, cabY1+0.14*s, cabY1+0.28*s, cabZ0-0.18*s, cabZ1+0.14*s)

	// Rear glowing marker lamps.
	asm.body.emissive.AddMirroredBox(cabW-0.24*s, cabW-0.08*s, deckY1+0.25*s, deckY1+0.42*s, cabZ0-0.06*s, cabZ0)

	// Front and rear couplers.
	couplerY := deckY0 + 0.08*s
	frontTipZ := addKnuckleCoupler(&asm.body, couplerY, halfL, 1, s)
	rearTipZ := addKnuckleCoupler(&asm.body, couplerY, -halfL, -1, s)

	// Dual heavy 2-axle bogies.
	axleHalfSpread := 0.88 * s
	for bi, bz := range []float64{2.25 * s, -2.25 * s} {
		bgName := "bogie_front"
		a0, a1 := "wheel_axle_0", "wheel_axle_1"
		if bi == 1 {
			bgName = "bogie_rear"
			a0, a1 = "wheel_axle_2", "wheel_axle_3"
		}
		bg := trainBogieAssembly{
			name:     bgName,
			pivotPos: [3]float64{0, bogiePivotY, bz},
			axles: []trainAxleSpec{
				{name: a0, localZ: axleHalfSpread},
				{name: a1, localZ: -axleHalfSpread},
			},
		}
		buildStandardBogieFrame(&bg.frame, gauge, wheelR, axleHalfSpread, bogiePivotY, s, true)
		asm.bogies = append(asm.bogies, bg)
	}

	asm.sockets = []trainSocketDef{
		{name: "socket_coupler_front", localPos: [3]float64{0, couplerY, max(frontTipZ, plowZTip)}},
		{name: "socket_coupler_rear", localPos: [3]float64{0, couplerY, rearTipZ}},
	}
}

// buildTrainBoxcar constructs a corrugated steel/timber freight boxcar with sliding side doors,
// rooftop catwalk, end ladders, couplers, and dual 2-axle freight bogies.
func buildTrainBoxcar(asm *trainAssembly, gauge, s float64, rng *sceneprop.PropRNG) {
	wheelR := 0.42 * s
	asm.wheelRadius = wheelR
	bogiePivotY := wheelR*2.0 + 0.12*s // 0.96*s
	deckY0 := bogiePivotY + 0.04*s     // 1.00*s
	deckY1 := deckY0 + 0.22*s          // 1.22*s
	halfW := 1.38 * s
	halfL := 4.40 * s
	bodyTopY := deckY1 + 2.38*s

	// Steel underframe center sill, side sills, and brake tank.
	asm.body.metal.AddBox(-0.34*s, 0.34*s, deckY0-0.12*s, deckY1, -halfL, halfL)
	asm.body.metal.AddBox(-halfW, halfW, deckY0, deckY1, -halfL, halfL)
	asm.body.metal.AddCylinderAxis([3]float64{0.58 * s, deckY0 - 0.16*s, -0.75 * s}, [3]float64{0.58 * s, deckY0 - 0.16*s, 0.75 * s}, 0.15*s, 0.15*s, 10, true, true)

	// Main freight boxcar body.
	asm.body.body.AddBox(-halfW, halfW, deckY1, bodyTopY, -halfL+0.12*s, halfL-0.12*s)

	// Vertical corrugated reinforcing ribs along both side walls (skipping central sliding door zone).
	doorHalfZ := 0.95 * s
	ribCount := 12
	for i := range ribCount {
		t := float64(i) / float64(ribCount-1)
		rz := (-halfL + 0.30*s) + t*(2.0*(halfL-0.30*s))
		if math.Abs(rz) < doorHalfZ+0.12*s {
			continue
		}
		asm.body.body.AddMirroredBox(halfW, halfW+0.045*s, deckY1+0.08*s, bodyTopY-0.08*s, rz-0.05*s, rz+0.05*s)
	}

	// Central sliding freight doors on both sides with upper/lower steel guide tracks.
	doorSlide := rng.RangeF(-0.08, 0.08) * s
	asm.body.accent.AddMirroredBox(halfW, halfW+0.08*s, deckY1+0.08*s, bodyTopY-0.10*s, -doorHalfZ+doorSlide, doorHalfZ+doorSlide)
	// Vertical panels on the sliding door.
	for _, dz := range []float64{-0.55 * s, 0, 0.55 * s} {
		asm.body.metal.AddMirroredBox(halfW+0.07*s, halfW+0.10*s, deckY1+0.16*s, bodyTopY-0.18*s, dz+doorSlide-0.03*s, dz+doorSlide+0.03*s)
	}
	// Door tracks extending beyond the door opening.
	asm.body.metal.AddMirroredBox(halfW, halfW+0.11*s, deckY1+0.02*s, deckY1+0.08*s, -doorHalfZ*1.65, doorHalfZ*1.65)
	asm.body.metal.AddMirroredBox(halfW, halfW+0.11*s, bodyTopY-0.10*s, bodyTopY-0.03*s, -doorHalfZ*1.65, doorHalfZ*1.65)

	// Gently peaked roof + longitudinal wooden roof walk (catwalk).
	roofMidY := bodyTopY + 0.14*s
	roofPeakY := bodyTopY + 0.24*s
	asm.body.metal.AddBox(-halfW-0.06*s, halfW+0.06*s, bodyTopY, roofMidY, -halfL+0.04*s, halfL-0.04*s)
	asm.body.metal.AddBox(-halfW*0.62, halfW*0.62, roofMidY, roofPeakY, -halfL+0.06*s, halfL-0.06*s)
	// Roof walk planks.
	walkY0 := roofPeakY + 0.03*s
	walkY1 := walkY0 + 0.05*s
	asm.body.wood.AddBox(-0.34*s, 0.34*s, walkY0, walkY1, -halfL-0.04*s, halfL+0.04*s)
	// Roof walk support brackets.
	for _, wz := range []float64{-3.6 * s, -1.8 * s, 0, 1.8 * s, 3.6 * s} {
		asm.body.metal.AddBox(-0.32*s, 0.32*s, roofPeakY, walkY0, wz-0.04*s, wz+0.04*s)
	}

	// End ladders on front and rear walls.
	for _, endSign := range []float64{-1, 1} {
		ez := endSign * (halfL - 0.08*s)
		lx0, lx1 := 0.56*s, 0.94*s
		asm.body.metal.AddCylinderAxis([3]float64{lx0, deckY1, ez}, [3]float64{lx0, roofPeakY + 0.10*s, ez}, 0.02*s, 0.02*s, 6, true, true)
		asm.body.metal.AddCylinderAxis([3]float64{lx1, deckY1, ez}, [3]float64{lx1, roofPeakY + 0.10*s, ez}, 0.02*s, 0.02*s, 6, true, true)
		for rung := range 6 {
			ry := deckY1 + 0.25*s + float64(rung)*0.40*s
			asm.body.metal.AddCylinderAxis([3]float64{lx0, ry, ez}, [3]float64{lx1, ry, ez}, 0.016*s, 0.016*s, 6, true, true)
		}
	}

	// Subtle end marker lamps.
	asm.body.emissive.AddMirroredBox(halfW-0.22*s, halfW-0.08*s, bodyTopY-0.28*s, bodyTopY-0.14*s, halfL-0.12*s, halfL-0.06*s)
	asm.body.emissive.AddMirroredBox(halfW-0.22*s, halfW-0.08*s, bodyTopY-0.28*s, bodyTopY-0.14*s, -halfL+0.06*s, -halfL+0.12*s)

	// Couplers.
	couplerY := deckY0 + 0.08*s
	frontTipZ := addKnuckleCoupler(&asm.body, couplerY, halfL, 1, s)
	rearTipZ := addKnuckleCoupler(&asm.body, couplerY, -halfL, -1, s)

	// Dual 2-axle freight bogies.
	axleHalfSpread := 0.82 * s
	for bi, bz := range []float64{2.75 * s, -2.75 * s} {
		bgName := "bogie_front"
		a0, a1 := "wheel_axle_0", "wheel_axle_1"
		if bi == 1 {
			bgName = "bogie_rear"
			a0, a1 = "wheel_axle_2", "wheel_axle_3"
		}
		bg := trainBogieAssembly{
			name:     bgName,
			pivotPos: [3]float64{0, bogiePivotY, bz},
			axles: []trainAxleSpec{
				{name: a0, localZ: axleHalfSpread},
				{name: a1, localZ: -axleHalfSpread},
			},
		}
		buildStandardBogieFrame(&bg.frame, gauge, wheelR, axleHalfSpread, bogiePivotY, s, false)
		asm.bogies = append(asm.bogies, bg)
	}

	asm.sockets = []trainSocketDef{
		{name: "socket_coupler_front", localPos: [3]float64{0, couplerY, frontTipZ}},
		{name: "socket_coupler_rear", localPos: [3]float64{0, couplerY, rearTipZ}},
	}
}

// buildTrainFlatcar constructs a low-deck rail carrier with fishbelly center-sill,
// timber plank deck, side stake pockets, brake wheel, and optional timber/crate cargo load.
func buildTrainFlatcar(asm *trainAssembly, gauge, s float64, cargo string, rng *sceneprop.PropRNG) {
	wheelR := 0.42 * s
	asm.wheelRadius = wheelR
	bogiePivotY := wheelR*2.0 + 0.10*s // 0.94*s
	deckY0 := bogiePivotY + 0.04*s     // 0.98*s
	deckY1 := deckY0 + 0.18*s          // 1.16*s
	plankTopY := deckY1 + 0.08*s       // 1.24*s
	halfW := 1.36 * s
	halfL := 4.30 * s

	// Steel underframe and fishbelly center girder.
	asm.body.metal.AddBox(-0.36*s, 0.36*s, deckY0-0.22*s, deckY0, -2.10*s, 2.10*s)
	asm.body.body.AddBox(-halfW, halfW, deckY0, deckY1, -halfL, halfL)
	asm.body.accent.AddMirroredBox(halfW-0.06*s, halfW+0.02*s, deckY0+0.02*s, deckY1, -halfL, halfL)

	// Planked timber deck.
	asm.body.wood.AddBox(-halfW+0.04*s, halfW-0.04*s, deckY1, plankTopY, -halfL+0.06*s, halfL-0.06*s)

	// Side stake pockets along both edges.
	stakeZs := []float64{-3.5 * s, -2.1 * s, -0.7 * s, 0.7 * s, 2.1 * s, 3.5 * s}
	for _, sz := range stakeZs {
		asm.body.metal.AddMirroredBox(halfW, halfW+0.09*s, deckY0+0.02*s, plankTopY+0.02*s, sz-0.07*s, sz+0.07*s)
	}

	// Vertical brake wheel post at rear end.
	bwZ := -halfL + 0.16*s
	asm.body.metal.AddCylinderAxis([3]float64{-0.82 * s, deckY1, bwZ}, [3]float64{-0.82 * s, plankTopY + 0.78*s, bwZ}, 0.025*s, 0.025*s, 8, true, true)
	asm.body.metal.AddTorus([3]float64{-0.82 * s, plankTopY + 0.80*s, bwZ}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.20*s, 0.025*s, 12, 6)

	// Optional timber / crate cargo load secured by side stakes when cargo != empty.
	if cargo != TrainCargoEmpty {
		// Insert vertical side stakes into the pockets.
		for _, sz := range stakeZs {
			asm.body.wood.AddMirroredBox(halfW+0.01*s, halfW+0.08*s, plankTopY, plankTopY+1.25*s, sz-0.045*s, sz+0.045*s)
		}

		// Two heavy wooden shipping crates + timber log bundle with steel tie-down straps.
		crateY0 := plankTopY
		crateY1 := crateY0 + 1.05*s
		for _, cz := range []float64{-2.25 * s, 2.25 * s} {
			cw := rng.RangeF(0.95, 1.10) * s
			cl := 0.92 * s
			asm.body.wood.AddBox(-cw, cw, crateY0, crateY1, cz-cl, cz+cl)
			// Crate frame battens and cargo accent panels.
			asm.body.accent.AddBox(-cw-0.03*s, cw+0.03*s, crateY0, crateY0+0.10*s, cz-cl-0.03*s, cz+cl+0.03*s)
			asm.body.accent.AddBox(-cw-0.03*s, cw+0.03*s, crateY1-0.10*s, crateY1+0.02*s, cz-cl-0.03*s, cz+cl+0.03*s)
			asm.body.cargo.AddBox(-cw*0.86, cw*0.86, crateY1+0.02*s, crateY1+0.18*s, cz-cl*0.82, cz+cl*0.82)
			// Steel tie-down strap over crate.
			asm.body.metal.AddBox(-cw-0.05*s, cw+0.05*s, crateY0, crateY1+0.20*s, cz-0.05*s, cz+0.05*s)
		}

		// Central stacked timber logs / pipe bundle between crates.
		logR := 0.22 * s
		for row := range 2 {
			cols := 3 - row
			ly := plankTopY + logR + float64(row)*logR*1.72
			for col := range cols {
				lx := (float64(col) - 0.5*float64(cols-1)) * logR * 2.08
				asm.body.cargo.AddCylinderAxis([3]float64{lx, ly, -1.05 * s}, [3]float64{lx, ly, 1.05 * s}, logR, logR, 12, true, true)
			}
		}
		// Steel banding around the central bundle.
		for _, bz := range []float64{-0.55 * s, 0.55 * s} {
			asm.body.metal.AddBox(-0.74*s, 0.74*s, plankTopY, plankTopY+0.86*s, bz-0.04*s, bz+0.04*s)
		}
	}

	// Couplers.
	couplerY := deckY0 + 0.08*s
	frontTipZ := addKnuckleCoupler(&asm.body, couplerY, halfL, 1, s)
	rearTipZ := addKnuckleCoupler(&asm.body, couplerY, -halfL, -1, s)

	// Dual 2-axle freight bogies.
	axleHalfSpread := 0.82 * s
	for bi, bz := range []float64{2.70 * s, -2.70 * s} {
		bgName := "bogie_front"
		a0, a1 := "wheel_axle_0", "wheel_axle_1"
		if bi == 1 {
			bgName = "bogie_rear"
			a0, a1 = "wheel_axle_2", "wheel_axle_3"
		}
		bg := trainBogieAssembly{
			name:     bgName,
			pivotPos: [3]float64{0, bogiePivotY, bz},
			axles: []trainAxleSpec{
				{name: a0, localZ: axleHalfSpread},
				{name: a1, localZ: -axleHalfSpread},
			},
		}
		buildStandardBogieFrame(&bg.frame, gauge, wheelR, axleHalfSpread, bogiePivotY, s, false)
		asm.bogies = append(asm.bogies, bg)
	}

	asm.sockets = []trainSocketDef{
		{name: "socket_coupler_front", localPos: [3]float64{0, couplerY, frontTipZ}},
		{name: "socket_coupler_rear", localPos: [3]float64{0, couplerY, rearTipZ}},
	}
}

// buildTrainTram constructs a vintage/modern city streetcar with rounded nose/tail,
// panoramic windows, rooftop pantograph arm, glowing headlights, and dual transit bogies.
func buildTrainTram(asm *trainAssembly, gauge, s float64, rng *sceneprop.PropRNG) {
	wheelR := 0.34 * s
	asm.wheelRadius = wheelR
	bogiePivotY := wheelR*2.0 + 0.06*s // 0.74*s
	skirtY0 := 0.24 * s
	floorY := bogiePivotY + 0.06*s // 0.80*s
	beltY := floorY + 0.86*s       // 1.66*s
	winTopY := beltY + 1.18*s      // 2.84*s
	roofTopY := winTopY + 0.32*s   // 3.16*s
	halfW := 1.20 * s
	bodyHalfL := 3.45 * s
	noseHalfL := 4.10 * s

	// Low skirted chassis & floor pan.
	asm.body.metal.AddBox(-halfW+0.06*s, halfW-0.06*s, floorY-0.14*s, floorY, -bodyHalfL, bodyHalfL)
	// Lower body shell between bogies and along flanks.
	asm.body.body.AddBox(-halfW, halfW, floorY, beltY, -bodyHalfL, bodyHalfL)
	// Low side apron between front and rear bogies.
	asm.body.body.AddMirroredBox(halfW-0.08*s, halfW, skirtY0, floorY, -1.25*s, 1.25*s)
	// Accent beltline stripe wrapping the sides.
	asm.body.accent.AddMirroredBox(halfW-0.02*s, halfW+0.03*s, beltY-0.14*s, beltY+0.04*s, -bodyHalfL, bodyHalfL)

	// Rounded/tapered front and rear tram noses.
	for _, dir := range []float64{1, -1} {
		zInner := dir * bodyHalfL
		zMid := dir * (bodyHalfL + 0.40*s)
		zOuter := dir * noseHalfL
		zA, zB := zInner, zMid
		if zA > zB {
			zA, zB = zB, zA
		}
		zC, zD := zMid, zOuter
		if zC > zD {
			zC, zD = zD, zC
		}
		// Tapered lower nose steps.
		asm.body.body.AddBox(-halfW*0.92, halfW*0.92, floorY, beltY, zA, zB)
		asm.body.body.AddBox(-halfW*0.74, halfW*0.74, floorY+0.06*s, beltY, zC, zD)
		// Rounded bumper fender.
		asm.body.metal.AddBox(-halfW*0.80, halfW*0.80, skirtY0+0.08*s, floorY+0.06*s, zC, zD)
		// Accent stripe across nose.
		asm.body.accent.AddBox(-halfW*0.76, halfW*0.76, beltY-0.14*s, beltY+0.04*s, zC, zD)
		// Panoramic curved front/rear windshield.
		asm.body.glass.AddBox(-halfW*0.70, halfW*0.70, beltY+0.04*s, winTopY-0.08*s, zC, zD)
		// Destination headsign housing above windshield.
		asm.body.accent.AddBox(-0.56*s, 0.56*s, winTopY-0.08*s, roofTopY-0.04*s, zC, zD)
		// Dual glowing headlights (front) / marker lights (rear).
		lampZ := zOuter + dir*0.03*s
		lz0, lz1 := zOuter, lampZ
		if lz0 > lz1 {
			lz0, lz1 = lz1, lz0
		}
		asm.body.emissive.AddMirroredBox(0.42*s, 0.62*s, floorY+0.26*s, floorY+0.44*s, lz0, lz1)
	}

	// Panoramic side windows with slim structural pillars.
	asm.body.glass.AddMirroredBox(halfW-0.08*s, halfW-0.01*s, beltY+0.04*s, winTopY-0.06*s, -bodyHalfL+0.12*s, bodyHalfL-0.12*s)
	pillarZs := []float64{-3.35 * s, -2.15 * s, -0.95 * s, 0.95 * s, 2.15 * s, 3.35 * s}
	for _, pz := range pillarZs {
		asm.body.body.AddMirroredBox(halfW-0.10*s, halfW+0.01*s, beltY, winTopY, pz-0.08*s, pz+0.08*s)
	}
	// Recessed center double passenger door frame.
	asm.body.accent.AddMirroredBox(halfW-0.05*s, halfW+0.02*s, floorY+0.04*s, winTopY-0.04*s, -0.04*s, 0.04*s)

	// Arched roof crown and HVAC equipment pod.
	asm.body.accent.AddBox(-halfW-0.03*s, halfW+0.03*s, winTopY, winTopY+0.16*s, -bodyHalfL-0.30*s, bodyHalfL+0.30*s)
	asm.body.body.AddBox(-halfW*0.80, halfW*0.80, winTopY+0.16*s, roofTopY, -bodyHalfL-0.10*s, bodyHalfL+0.10*s)
	asm.body.metal.AddBox(-0.62*s, 0.62*s, roofTopY, roofTopY+0.22*s, -1.95*s, -0.55*s)

	// Articulated rooftop diamond/Z-arm pantograph.
	pantoBaseZ := 0.85 * s
	pantoH := rng.RangeF(0.95, 1.15) * s
	pantoY0 := roofTopY
	pantoMidY := pantoY0 + pantoH*0.52
	pantoTopY := pantoY0 + pantoH
	// Base insulator frame.
	asm.body.metal.AddBox(-0.46*s, 0.46*s, pantoY0, pantoY0+0.10*s, pantoBaseZ-0.36*s, pantoBaseZ+0.36*s)
	// Lower arms going backward, upper arms returning forward to contact shoe.
	asm.body.metal.AddMirroredCylinderAxis([3]float64{0.32 * s, pantoY0 + 0.08*s, pantoBaseZ + 0.15*s}, [3]float64{0.22 * s, pantoMidY, pantoBaseZ - 0.68*s}, 0.024*s, 0.024*s, 6, true, true)
	asm.body.metal.AddMirroredCylinderAxis([3]float64{0.22 * s, pantoMidY, pantoBaseZ - 0.68*s}, [3]float64{0.26 * s, pantoTopY, pantoBaseZ + 0.10*s}, 0.022*s, 0.022*s, 6, true, true)
	// Contact collector bow / carbon shoe.
	asm.body.accent.AddBox(-0.78*s, 0.78*s, pantoTopY-0.02*s, pantoTopY+0.05*s, pantoBaseZ+0.04*s, pantoBaseZ+0.16*s)

	// Compact urban transit bogies.
	axleHalfSpread := 0.72 * s
	for bi, bz := range []float64{2.25 * s, -2.25 * s} {
		bgName := "bogie_front"
		a0, a1 := "wheel_axle_0", "wheel_axle_1"
		if bi == 1 {
			bgName = "bogie_rear"
			a0, a1 = "wheel_axle_2", "wheel_axle_3"
		}
		bg := trainBogieAssembly{
			name:     bgName,
			pivotPos: [3]float64{0, bogiePivotY, bz},
			axles: []trainAxleSpec{
				{name: a0, localZ: axleHalfSpread},
				{name: a1, localZ: -axleHalfSpread},
			},
		}
		buildStandardBogieFrame(&bg.frame, gauge, wheelR, axleHalfSpread, bogiePivotY, s, false)
		asm.bogies = append(asm.bogies, bg)
	}

	couplerY := floorY - 0.08*s
	frontTipZ := noseHalfL + 0.18*s
	rearTipZ := -noseHalfL - 0.18*s
	asm.body.metal.AddBox(-0.10*s, 0.10*s, couplerY-0.06*s, couplerY+0.06*s, noseHalfL-0.05*s, frontTipZ)
	asm.body.metal.AddBox(-0.10*s, 0.10*s, couplerY-0.06*s, couplerY+0.06*s, rearTipZ, -noseHalfL+0.05*s)

	asm.sockets = []trainSocketDef{
		{name: "socket_coupler_front", localPos: [3]float64{0, couplerY, frontTipZ}},
		{name: "socket_coupler_rear", localPos: [3]float64{0, couplerY, rearTipZ}},
	}
}

// buildTrainMonorail constructs a sleek futuristic aerodynamic straddle-beam monorail car
// with tinted cockpit canopy, glowing LED accent strips, straddle skirts, and guideway bogies.
func buildTrainMonorail(asm *trainAssembly, gauge, s float64, rng *sceneprop.PropRNG) {
	wheelR := 0.36 * s
	asm.wheelRadius = wheelR
	bogiePivotY := wheelR*2.0 + 0.08*s // 0.80*s
	halfW := 1.34 * s
	midHalfL := 3.15 * s
	noseTipL := 4.65 * s
	skirtY0 := 0.18 * s
	bellyY := bogiePivotY + 0.10*s // 0.90*s
	waistY := bellyY + 0.88*s      // 1.78*s
	roofY := waistY + 1.32*s       // 3.10*s

	// Aerodynamic lofted fuselage with tapered bullet nose and tail.
	profileAt := func(z, wScale, yBot, yTop float64) [][3]float64 {
		hw := halfW * wScale
		yMid := yBot + (yTop-yBot)*0.44
		return [][3]float64{
			{0, yTop, z},
			{hw * 0.72, yTop - 0.08*s, z},
			{hw, yMid, z},
			{hw * 0.94, yBot, z},
			{-hw * 0.94, yBot, z},
			{-hw, yMid, z},
			{-hw * 0.72, yTop - 0.08*s, z},
		}
	}
	sections := [][][3]float64{
		profileAt(-noseTipL, 0.28, bellyY+0.12*s, waistY+0.36*s),
		profileAt(-midHalfL-0.85*s, 0.76, bellyY+0.02*s, roofY-0.34*s),
		profileAt(-midHalfL, 1.00, bellyY, roofY),
		profileAt(midHalfL, 1.00, bellyY, roofY),
		profileAt(midHalfL+0.85*s, 0.76, bellyY+0.02*s, roofY-0.34*s),
		profileAt(noseTipL, 0.28, bellyY+0.12*s, waistY+0.36*s),
	}
	asm.body.body.AddLoftClosed(sections, true, true)

	// Deep straddle-beam side skirts wrapping down around the guideway slot.
	skirtThick := 0.18 * s
	asm.body.accent.AddMirroredBox(halfW-skirtThick, halfW+0.02*s, skirtY0, bellyY+0.12*s, -midHalfL-0.40*s, midHalfL+0.40*s)

	// Tinted ribbon side windows.
	asm.body.glass.AddMirroredBox(halfW-0.06*s, halfW+0.02*s, waistY+0.06*s, roofY-0.44*s, -midHalfL+0.10*s, midHalfL-0.10*s)

	// Tinted aerodynamic cockpit canopies at front and rear.
	for _, dir := range []float64{1, -1} {
		z0 := dir * (midHalfL + 0.05*s)
		z1 := dir * (midHalfL + 1.05*s)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		asm.body.glass.AddBox(-halfW*0.74, halfW*0.74, waistY+0.02*s, roofY-0.32*s, z0, z1)
		// Sleek nose visor LED light bar.
		vz0 := dir * (noseTipL - 0.10*s)
		vz1 := dir * (noseTipL + 0.04*s)
		if vz0 > vz1 {
			vz0, vz1 = vz1, vz0
		}
		asm.body.emissive.AddBox(-halfW*0.30, halfW*0.30, bellyY+0.28*s, bellyY+0.46*s, vz0, vz1)
	}

	// Glowing LED accent strips along both lower flanks and roof fairing.
	stripY := bellyY + 0.16*s
	asm.body.emissive.AddMirroredBox(halfW-0.01*s, halfW+0.04*s, stripY, stripY+0.08*s, -midHalfL-0.55*s, midHalfL+0.55*s)

	// Aerodynamic rooftop fairing spine.
	spineH := rng.RangeF(0.14, 0.22) * s
	asm.body.accent.AddBox(-0.48*s, 0.48*s, roofY-0.04*s, roofY+spineH, -midHalfL+0.25*s, midHalfL-0.25*s)

	// Futuristic guideway bogie carriages with 2 roller axles each.
	axleHalfSpread := 0.78 * s
	for bi, bz := range []float64{2.55 * s, -2.55 * s} {
		bgName := "bogie_front"
		a0, a1 := "wheel_axle_0", "wheel_axle_1"
		if bi == 1 {
			bgName = "bogie_rear"
			a0, a1 = "wheel_axle_2", "wheel_axle_3"
		}
		bg := trainBogieAssembly{
			name:     bgName,
			pivotPos: [3]float64{0, bogiePivotY, bz},
			axles: []trainAxleSpec{
				{name: a0, localZ: axleHalfSpread},
				{name: a1, localZ: -axleHalfSpread},
			},
		}
		buildStandardBogieFrame(&bg.frame, gauge, wheelR, axleHalfSpread, bogiePivotY, s, false)
		asm.bogies = append(asm.bogies, bg)
	}

	couplerY := bellyY + 0.12*s
	asm.sockets = []trainSocketDef{
		{name: "socket_coupler_front", localPos: [3]float64{0, couplerY, noseTipL + 0.05*s}},
		{name: "socket_coupler_rear", localPos: [3]float64{0, couplerY, -noseTipL - 0.05*s}},
	}
}
