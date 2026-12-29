package scenewaterbody

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural sci-fi space and orbital asset types for BuildSpace.
const (
	SpaceTypeStationRing   = "station-ring"
	SpaceTypeHangarBay     = "hangar-bay"
	SpaceTypeSatellite     = "satellite"
	SpaceTypeSolarArray    = "solar-array"
	SpaceTypeAsteroid      = "asteroid"
	SpaceTypeJumpGate      = "jump-gate"
	SpaceTypeCryoPod       = "cryo-pod"
	SpaceTypeCommandBridge = "command-bridge"
)

// Supported sci-fi faction hull/material themes for BuildSpace.
const (
	SpaceFactionFederation = "federation"
	SpaceFactionIndustrial = "industrial"
	SpaceFactionEmpire     = "empire"
	SpaceFactionAlien      = "alien"
)

// Default parameters for procedural sci-fi space asset generation.
const (
	DefaultSpaceType     = SpaceTypeStationRing
	DefaultSpaceFaction  = SpaceFactionFederation
	DefaultSpaceEmissive = 1.0
	DefaultSpaceScale    = 1.0
	DefaultSpaceSeed     = int64(1)
)

// SpaceTypes returns all 8 procedural sci-fi space asset types in canonical order.
func SpaceTypes() []string {
	return []string{
		SpaceTypeStationRing,
		SpaceTypeHangarBay,
		SpaceTypeSatellite,
		SpaceTypeSolarArray,
		SpaceTypeAsteroid,
		SpaceTypeJumpGate,
		SpaceTypeCryoPod,
		SpaceTypeCommandBridge,
	}
}

// SpaceFactions returns all 4 sci-fi faction hull themes in canonical order.
func SpaceFactions() []string {
	return []string{
		SpaceFactionFederation,
		SpaceFactionIndustrial,
		SpaceFactionEmpire,
		SpaceFactionAlien,
	}
}

// SpaceSpec configures procedural sci-fi space station, orbital prop, jump-gate,
// asteroid, and spacecraft interior generation.
type SpaceSpec struct {
	Type     string   `json:"type"`
	Faction  string   `json:"faction,omitempty"`
	Emissive *float64 `json:"emissive,omitempty"`
	Scale    float64  `json:"scale,omitempty"`
	Seed     int64    `json:"seed,omitempty"`
}

// SpaceSocketInfo describes one empty glTF socket node attached to a generated space asset.
type SpaceSocketInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent"`
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
}

// SpaceStats summarizes a generated procedural sci-fi space asset.
type SpaceStats struct {
	Type        string            `json:"type"`
	Faction     string            `json:"faction"`
	Emissive    float64           `json:"emissive"`
	Scale       float64           `json:"scale"`
	Seed        int64             `json:"seed"`
	Vertices    int               `json:"vertices"`
	Triangles   int               `json:"triangles"`
	Materials   []string          `json:"materials"`
	Bounds      scenecore4.Box    `json:"bounds"`
	HasTangents bool              `json:"hasTangents"`
	Sockets     []SpaceSocketInfo `json:"sockets"`
}

type spaceFactionPalette struct {
	hullHex          string
	hullRough        float32
	hullMetal        float32
	accentHex        string
	accentRough      float32
	accentMetal      float32
	metalHex         string
	metalRough       float32
	metalMetal       float32
	foilHex          string
	foilRough        float32
	foilMetal        float32
	solarHex         string
	solarRough       float32
	solarMetal       float32
	glassHex         string
	glassRough       float32
	glassTrans       float32
	rockHex          string
	rockRough        float32
	rockMetal        float32
	emissiveHex      string
	emissiveStrength float32
}

func resolveSpaceFaction(faction string) (string, spaceFactionPalette, error) {
	f := strings.ToLower(strings.TrimSpace(faction))
	if f == "" {
		f = DefaultSpaceFaction
	}
	switch f {
	case SpaceFactionFederation:
		return f, spaceFactionPalette{
			hullHex: "#e4e9ef", hullRough: 0.28, hullMetal: 0.18,
			accentHex: "#1c8eb8", accentRough: 0.34, accentMetal: 0.32,
			metalHex: "#626d7a", metalRough: 0.28, metalMetal: 0.88,
			foilHex: "#d8a832", foilRough: 0.22, foilMetal: 0.96,
			solarHex: "#143062", solarRough: 0.16, solarMetal: 0.62,
			glassHex: "#55c8e8", glassRough: 0.08, glassTrans: 0.62,
			rockHex: "#5a5856", rockRough: 0.90, rockMetal: 0.08,
			emissiveHex: "#26ecff", emissiveStrength: 3.0,
		}, nil
	case SpaceFactionIndustrial:
		return f, spaceFactionPalette{
			hullHex: "#c9962c", hullRough: 0.56, hullMetal: 0.26,
			accentHex: "#484c52", accentRough: 0.62, accentMetal: 0.38,
			metalHex: "#52504c", metalRough: 0.44, metalMetal: 0.84,
			foilHex: "#c89628", foilRough: 0.28, foilMetal: 0.92,
			solarHex: "#183254", solarRough: 0.22, solarMetal: 0.58,
			glassHex: "#8298a6", glassRough: 0.14, glassTrans: 0.54,
			rockHex: "#5c534a", rockRough: 0.92, rockMetal: 0.12,
			emissiveHex: "#ff9b24", emissiveStrength: 2.8,
		}, nil
	case SpaceFactionEmpire:
		return f, spaceFactionPalette{
			hullHex: "#252930", hullRough: 0.36, hullMetal: 0.48,
			accentHex: "#7c1824", accentRough: 0.32, accentMetal: 0.42,
			metalHex: "#383e48", metalRough: 0.26, metalMetal: 0.92,
			foilHex: "#b88a28", foilRough: 0.24, foilMetal: 0.94,
			solarHex: "#101b36", solarRough: 0.18, solarMetal: 0.68,
			glassHex: "#4a1c26", glassRough: 0.08, glassTrans: 0.50,
			rockHex: "#3e3c42", rockRough: 0.90, rockMetal: 0.14,
			emissiveHex: "#ff2038", emissiveStrength: 3.2,
		}, nil
	case SpaceFactionAlien:
		return f, spaceFactionPalette{
			hullHex: "#1f5a60", hullRough: 0.22, hullMetal: 0.52,
			accentHex: "#5c2e82", accentRough: 0.24, accentMetal: 0.46,
			metalHex: "#2a3548", metalRough: 0.20, metalMetal: 0.86,
			foilHex: "#8a5cd4", foilRough: 0.20, foilMetal: 0.92,
			solarHex: "#1c4a58", solarRough: 0.14, solarMetal: 0.70,
			glassHex: "#44d4be", glassRough: 0.06, glassTrans: 0.66,
			rockHex: "#3d4652", rockRough: 0.84, rockMetal: 0.16,
			emissiveHex: "#3dffb8", emissiveStrength: 3.4,
		}, nil
	default:
		return "", spaceFactionPalette{}, fmt.Errorf("scene: unsupported space faction %q (want one of: %s)", faction, strings.Join(SpaceFactions(), ", "))
	}
}

type resolvedSpaceSpec struct {
	spaceType string
	faction   string
	palette   spaceFactionPalette
	emissive  float64
	scale     float64
	seed      int64
}

func resolveSpaceSpec(spec SpaceSpec) (resolvedSpaceSpec, error) {
	sType := strings.ToLower(strings.TrimSpace(spec.Type))
	if sType == "" {
		sType = DefaultSpaceType
	}
	valid := false
	for _, t := range SpaceTypes() {
		if sType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedSpaceSpec{}, fmt.Errorf("scene: unsupported space type %q (want one of: %s)", spec.Type, strings.Join(SpaceTypes(), ", "))
	}

	faction, palette, err := resolveSpaceFaction(spec.Faction)
	if err != nil {
		return resolvedSpaceSpec{}, err
	}

	emissive := DefaultSpaceEmissive
	if spec.Emissive != nil {
		emissive = *spec.Emissive
	}
	if math.IsNaN(emissive) || math.IsInf(emissive, 0) || emissive < 0 {
		return resolvedSpaceSpec{}, fmt.Errorf("scene: space emissive must be finite and >= 0, got %v", emissive)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultSpaceScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedSpaceSpec{}, fmt.Errorf("scene: space scale must be positive, got %v", spec.Scale)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultSpaceSeed
	}

	return resolvedSpaceSpec{
		spaceType: sType,
		faction:   faction,
		palette:   palette,
		emissive:  emissive,
		scale:     scale,
		seed:      seed,
	}, nil
}

type spaceSocketDef struct {
	name     string
	localPos [3]float64
}

type spacePartBuilders struct {
	hull     sceneprop.VehicleMeshBuilder
	accent   sceneprop.VehicleMeshBuilder
	metal    sceneprop.VehicleMeshBuilder
	foil     sceneprop.VehicleMeshBuilder
	solar    sceneprop.VehicleMeshBuilder
	glass    sceneprop.VehicleMeshBuilder
	rock     sceneprop.VehicleMeshBuilder
	emissive sceneprop.VehicleMeshBuilder
	sockets  []spaceSocketDef
}

// BuildSpace generates a deterministic procedural sci-fi space asset with clean UVs,
// unit normals, glTF tangents, faction PBR materials, and socket metadata.
func BuildSpace(spec SpaceSpec) (*sceneclothedit1.Scene, SpaceStats, error) {
	norm, err := resolveSpaceSpec(spec)
	if err != nil {
		return nil, SpaceStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var b spacePartBuilders

	switch norm.spaceType {
	case SpaceTypeStationRing:
		buildSpaceStationRing(&b, norm.scale, norm.emissive, rng)
	case SpaceTypeHangarBay:
		buildSpaceHangarBay(&b, norm.scale, norm.emissive, rng)
	case SpaceTypeSatellite:
		buildSpaceSatellite(&b, norm.scale, norm.emissive, rng)
	case SpaceTypeSolarArray:
		buildSpaceSolarArray(&b, norm.scale, norm.emissive, rng)
	case SpaceTypeAsteroid:
		buildSpaceAsteroid(&b, norm.scale, norm.emissive, norm.seed, rng)
	case SpaceTypeJumpGate:
		buildSpaceJumpGate(&b, norm.scale, norm.emissive, rng)
	case SpaceTypeCryoPod:
		buildSpaceCryoPod(&b, norm.scale, norm.emissive, rng)
	case SpaceTypeCommandBridge:
		buildSpaceCommandBridge(&b, norm.scale, norm.emissive, rng)
	}

	parseCol := func(hex string) (math3d.Vec4, error) {
		return scenescatter.ParseCurveColor(hex)
	}
	hullCol, err := parseCol(norm.palette.hullHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	accentCol, err := parseCol(norm.palette.accentHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	metalCol, err := parseCol(norm.palette.metalHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	foilCol, err := parseCol(norm.palette.foilHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	solarCol, err := parseCol(norm.palette.solarHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	glassCol, err := parseCol(norm.palette.glassHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	rockCol, err := parseCol(norm.palette.rockHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}
	emissiveCol, err := parseCol(norm.palette.emissiveHex)
	if err != nil {
		return nil, SpaceStats{}, err
	}

	emScale := float32(norm.emissive) * norm.palette.emissiveStrength

	type slotDef struct {
		name    string
		builder *sceneprop.VehicleMeshBuilder
		mat     scenemodel.Material
	}
	slots := []slotDef{
		{
			name:    "hull",
			builder: &b.hull,
			mat: scenemodel.Material{
				Name:      "hull",
				BaseColor: hullCol,
				Roughness: norm.palette.hullRough,
				Metallic:  norm.palette.hullMetal,
			},
		},
		{
			name:    "accent",
			builder: &b.accent,
			mat: scenemodel.Material{
				Name:      "accent",
				BaseColor: accentCol,
				Roughness: norm.palette.accentRough,
				Metallic:  norm.palette.accentMetal,
			},
		},
		{
			name:    "metal",
			builder: &b.metal,
			mat: scenemodel.Material{
				Name:      "metal",
				BaseColor: metalCol,
				Roughness: norm.palette.metalRough,
				Metallic:  norm.palette.metalMetal,
			},
		},
		{
			name:    "foil",
			builder: &b.foil,
			mat: scenemodel.Material{
				Name:      "foil",
				BaseColor: foilCol,
				Roughness: norm.palette.foilRough,
				Metallic:  norm.palette.foilMetal,
			},
		},
		{
			name:    "solar",
			builder: &b.solar,
			mat: scenemodel.Material{
				Name:      "solar",
				BaseColor: solarCol,
				Roughness: norm.palette.solarRough,
				Metallic:  norm.palette.solarMetal,
			},
		},
		{
			name:    "glass",
			builder: &b.glass,
			mat: scenemodel.Material{
				Name:         "glass",
				BaseColor:    math3d.Vec4{X: glassCol.X, Y: glassCol.Y, Z: glassCol.Z, W: 0.45},
				Roughness:    norm.palette.glassRough,
				Metallic:     0.08,
				Transmission: norm.palette.glassTrans,
				IOR:          1.48,
				DoubleSided:  true,
			},
		},
		{
			name:    "rock",
			builder: &b.rock,
			mat: scenemodel.Material{
				Name:      "rock",
				BaseColor: rockCol,
				Roughness: norm.palette.rockRough,
				Metallic:  norm.palette.rockMetal,
			},
		},
		{
			name:    "emissive",
			builder: &b.emissive,
			mat: scenemodel.Material{
				Name:      "emissive",
				BaseColor: emissiveCol,
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive: math3d.Vec3{
					X: emissiveCol.X * emScale,
					Y: emissiveCol.Y * emScale,
					Z: emissiveCol.Z * emScale,
				},
			},
		},
	}

	rootName := "space_" + strings.ReplaceAll(norm.spaceType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(rootName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SpaceStats{}, err
	}

	objects := map[string]*scene3d.Node{
		rootName: meshNode,
	}
	socketInfos := make([]SpaceSocketInfo, 0, len(b.sockets))
	for _, sd := range b.sockets {
		sn := scene3d.NewNode(sd.name)
		sn.SetPosition(math3d.Vec3{
			X: float32(sd.localPos[0]),
			Y: float32(sd.localPos[1]),
			Z: float32(sd.localPos[2]),
		})
		if err := meshNode.AddChild(sn); err != nil {
			return nil, SpaceStats{}, err
		}
		objects[sd.name] = sn
		wt := sn.WorldTransform()
		socketInfos = append(socketInfos, SpaceSocketInfo{
			Name:          sd.name,
			Parent:        rootName,
			LocalPosition: vec3ToArray64(sn.Local.Pos),
			WorldPosition: vec3ToArray64(wt.Pos),
		})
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, SpaceStats{}, fmt.Errorf("scene: space %s %s tangents: %w", norm.spaceType, sl.name, err)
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

		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, SpaceStats{}, fmt.Errorf("scene: space %s produced no geometry", norm.spaceType)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: objects,
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: rootName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          rootName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	stats := SpaceStats{
		Type:        norm.spaceType,
		Faction:     norm.faction,
		Emissive:    norm.emissive,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
		Sockets:     socketInfos,
	}
	return sc, stats, nil
}

// ExportSpaceGLB exports a generated space Scene to binary glTF 2.0 (.glb),
// preserving all empty socket nodes (e.g. socket_dock_top, socket_dock_bottom,
// socket_warp_center) under their parent node.
func ExportSpaceGLB(sc *sceneclothedit1.Scene, stats SpaceStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil space scene")
	}
	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, report, err
	}
	if len(stats.Sockets) == 0 {
		return glb, report, nil
	}

	patched, added, err := injectSpaceSocketNodes(glb, stats.Sockets)
	if err != nil {
		return nil, report, err
	}
	report.Nodes += added
	return patched, report, nil
}

func injectSpaceSocketNodes(glb []byte, sockets []SpaceSocketInfo) ([]byte, int, error) {
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: unpack space glb: %w", err)
	}
	nodesRaw, ok := rawDoc["nodes"]
	if !ok {
		return nil, 0, fmt.Errorf("scene: space glb missing nodes array")
	}
	var nodes []map[string]any
	if err := json.Unmarshal(nodesRaw, &nodes); err != nil {
		return nil, 0, fmt.Errorf("scene: decode space glb nodes: %w", err)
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
			return nil, 0, fmt.Errorf("scene: space socket %q parent node %q not found in glb", s.Name, s.Parent)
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
		return nil, 0, fmt.Errorf("scene: encode space glb nodes: %w", err)
	}
	rawDoc["nodes"] = encodedNodes
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode space glb json: %w", err)
	}
	return scenecore1.PackGLB(jb, bin), added, nil
}

// ---------------------------------------------------------------------------
// 1. station-ring: central docking hub core + 4 structural spokes + rotating
//    outer habitat ring with lit viewport strips + socket_dock_top/bottom
// ---------------------------------------------------------------------------

func buildSpaceStationRing(b *spacePartBuilders, s float64, _ float64, rng *sceneprop.PropRNG) {
	ringR := rng.RangeF(3.05, 3.35) * s
	ringHalfW := 0.36 * s
	ringHalfH := 0.28 * s
	hubHalfH := 1.60 * s

	// Central vertical docking hub core (stepped octagonal/cylindrical spindle).
	b.hull.AddCylinder(0, 0, -0.52*s, 0.52*s, 0.78*s, 12)
	b.accent.AddCylinderAxis([3]float64{0, 0.50 * s, 0}, [3]float64{0, 1.12 * s, 0}, 0.72*s, 0.46*s, 12, true, true)
	b.accent.AddCylinderAxis([3]float64{0, -0.50 * s, 0}, [3]float64{0, -1.12 * s, 0}, 0.72*s, 0.46*s, 12, true, true)
	b.hull.AddCylinder(0, 0, 1.08*s, 1.46*s, 0.48*s, 12)
	b.hull.AddCylinder(0, 0, -1.46*s, -1.08*s, 0.48*s, 12)

	// Upper and lower docking collars + alignment airlock rings + beacons.
	for _, sign := range []float64{1, -1} {
		yBase := sign * 1.44 * s
		yTip := sign * hubHalfH
		b.metal.AddCylinderAxis([3]float64{0, yBase, 0}, [3]float64{0, yTip, 0}, 0.42*s, 0.34*s, 16, true, true)
		b.emissive.AddTorus([3]float64{0, sign * 1.56 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.36*s, 0.022*s, 16, 6)
		// 4 docking guide clamps around each collar.
		for ci := range 4 {
			ang := float64(ci)*0.5*math.Pi + 0.25*math.Pi
			dx, dz := math.Cos(ang), math.Sin(ang)
			b.accent.AddCylinderAxis(
				[3]float64{dx * 0.44 * s, sign * 1.24 * s, dz * 0.44 * s},
				[3]float64{dx * 0.38 * s, sign * 1.58 * s, dz * 0.38 * s},
				0.045*s, 0.032*s, 6, true, true,
			)
		}
	}

	// Equatorial bearing drum & communications dishes on core.
	b.metal.AddTorus([3]float64{0, 0.48 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.80*s, 0.045*s, 20, 6)
	b.metal.AddTorus([3]float64{0, -0.48 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.80*s, 0.045*s, 20, 6)
	b.emissive.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.80*s, 0.024*s, 24, 6)

	// 4 structural spokes connecting central hub to the outer habitat ring.
	spokeInner := 0.72 * s
	spokeOuter := ringR - ringHalfW*0.85
	for si := range 4 {
		ang := float64(si) * 0.5 * math.Pi
		dx, dz := math.Cos(ang), math.Sin(ang)
		tx, tz := -dz, dx

		// Main pressurized transit tube.
		b.hull.AddCylinderAxis(
			[3]float64{dx * spokeInner, 0, dz * spokeInner},
			[3]float64{dx * spokeOuter, 0, dz * spokeOuter},
			0.20*s, 0.18*s, 10, true, true,
		)
		// Twin upper and lower structural truss rails flanking each spoke.
		for _, dy := range []float64{-0.18 * s, 0.18 * s} {
			for _, dt := range []float64{-0.16 * s, 0.16 * s} {
				p0 := [3]float64{dx*spokeInner + tx*dt, dy, dz*spokeInner + tz*dt}
				p1 := [3]float64{dx*spokeOuter + tx*dt, dy, dz*spokeOuter + tz*dt}
				b.metal.AddCylinderAxis(p0, p1, 0.032*s, 0.032*s, 6, true, true)
			}
		}
		// Mid-spoke reinforcement collars and glowing guide strips.
		for _, frac := range []float64{0.35, 0.68} {
			rMid := spokeInner + (spokeOuter-spokeInner)*frac
			center := [3]float64{dx * rMid, 0, dz * rMid}
			ax := [3]float64{dx, 0, dz}
			ay := [3]float64{0, 1, 0}
			az := [3]float64{tx, 0, tz}
			b.accent.AddOrientedBox(center, ax, ay, az, 0.16*s, 0.46*s, 0.44*s)
		}
		// Lit corridor strip along top of spoke.
		midR := 0.5 * (spokeInner + spokeOuter)
		b.emissive.AddOrientedBox(
			[3]float64{dx * midR, 0.21 * s, dz * midR},
			[3]float64{dx, 0, dz}, [3]float64{0, 1, 0}, [3]float64{tx, 0, tz},
			(spokeOuter-spokeInner)*0.82, 0.025*s, 0.055*s,
		)
	}

	// Rotating outer habitat ring: 24 armored habitat modules forming a continuous ring.
	const ringSegs = 24
	segArcLen := 2.0 * math.Pi * ringR / float64(ringSegs)
	for i := range ringSegs {
		aMid := (float64(i) + 0.5) * 2.0 * math.Pi / float64(ringSegs)
		dx, dz := math.Cos(aMid), math.Sin(aMid)
		tx, tz := -dz, dx
		center := [3]float64{dx * ringR, 0, dz * ringR}
		ax := [3]float64{dx, 0, dz}
		ay := [3]float64{0, 1, 0}
		az := [3]float64{tx, 0, tz}

		// Primary habitat hull deck block.
		b.hull.AddOrientedBox(center, ax, ay, az, ringHalfW*2.0, ringHalfH*2.0, segArcLen*1.04)
		// Structural bulkhead rib between every segment.
		aJoint := float64(i) * 2.0 * math.Pi / float64(ringSegs)
		jdx, jdz := math.Cos(aJoint), math.Sin(aJoint)
		jtx, jtz := -jdz, jdx
		b.accent.AddOrientedBox(
			[3]float64{jdx * ringR, 0, jdz * ringR},
			[3]float64{jdx, 0, jdz}, ay, [3]float64{jtx, 0, jtz},
			ringHalfW*2.24, ringHalfH*2.22, 0.11*s,
		)

		// Lit viewport strips on both outer and inner faces of the habitat ring.
		outerR := ringR + ringHalfW + 0.014*s
		innerR := ringR - ringHalfW - 0.014*s
		b.emissive.AddOrientedBox(
			[3]float64{dx * outerR, 0.04 * s, dz * outerR},
			ax, ay, az, 0.028*s, 0.10*s, segArcLen*0.72,
		)
		b.emissive.AddOrientedBox(
			[3]float64{dx * innerR, 0.04 * s, dz * innerR},
			ax, ay, az, 0.028*s, 0.09*s, segArcLen*0.66,
		)
		// Translucent viewport glazing band below the emissive strip.
		b.glass.AddOrientedBox(
			[3]float64{dx * (outerR + 0.008*s), -0.09 * s, dz * (outerR + 0.008*s)},
			ax, ay, az, 0.018*s, 0.07*s, segArcLen*0.70,
		)
	}

	// Upper and lower structural reinforcement rings hugging the habitat torus.
	b.metal.AddTorus([3]float64{0, ringHalfH + 0.05*s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, ringR, 0.045*s, 32, 6)
	b.metal.AddTorus([3]float64{0, -ringHalfH - 0.05*s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, ringR, 0.045*s, 32, 6)

	// 4 outer sensor/radiator pylons at 45-degree offsets on the habitat ring.
	for i := range 4 {
		ang := float64(i)*0.5*math.Pi + 0.25*math.Pi
		dx, dz := math.Cos(ang), math.Sin(ang)
		tx, tz := -dz, dx
		pOuter := ringR + ringHalfW + 0.26*s
		b.metal.AddOrientedBox(
			[3]float64{dx * pOuter, 0, dz * pOuter},
			[3]float64{dx, 0, dz}, [3]float64{0, 1, 0}, [3]float64{tx, 0, tz},
			0.42*s, 0.16*s, 0.18*s,
		)
		b.emissive.AddUVSphere([3]float64{dx * (pOuter + 0.24*s), 0, dz * (pOuter + 0.24*s)}, 0.045*s, 0.045*s, 0.045*s, 6, 10)
	}

	b.sockets = []spaceSocketDef{
		{name: "socket_dock_top", localPos: [3]float64{0, hubHalfH + 0.04*s, 0}},
		{name: "socket_dock_bottom", localPos: [3]float64{0, -(hubHalfH + 0.04*s), 0}},
	}
}

// ---------------------------------------------------------------------------
// 2. hangar-bay: ribbed sci-fi spacecraft bay enclosure + glowing landing pad
//    deck markings + overhead crane gantry + blast doors
// ---------------------------------------------------------------------------

func buildSpaceHangarBay(b *spacePartBuilders, s float64, _ float64, rng *sceneprop.PropRNG) {
	halfW := 4.0 * s
	halfL := 4.6 * s
	deckH := 0.22 * s
	bayH := 3.8 * s
	gantryZ := rng.RangeF(-1.4, 1.4) * s

	// Heavy armored deck floor grounded at Y = 0.
	b.hull.AddBox(-halfW, halfW, 0, deckH, -halfL, halfL)
	// Side safety curbs and recessed deck trim.
	b.accent.AddMirroredBox(halfW-0.55*s, halfW, deckH, deckH+0.14*s, -halfL, halfL)
	b.metal.AddBox(-2.2*s, 2.2*s, deckH, deckH+0.03*s, -2.6*s, 2.6*s)

	// Glowing landing pad deck markings: perimeter strips, corner strobes, and central H-pad.
	padY0 := deckH + 0.025*s
	padY1 := deckH + 0.055*s
	b.emissive.AddMirroredBox(1.85*s, 2.02*s, padY0, padY1, -2.2*s, 2.2*s)
	b.emissive.AddBox(-2.02*s, 2.02*s, padY0, padY1, -2.2*s, -2.04*s)
	b.emissive.AddBox(-2.02*s, 2.02*s, padY0, padY1, 2.04*s, 2.2*s)
	// Central H landing bar.
	b.emissive.AddMirroredBox(0.65*s, 0.82*s, padY0, padY1, -0.95*s, 0.95*s)
	b.emissive.AddBox(-0.68*s, 0.68*s, padY0, padY1, -0.10*s, 0.10*s)
	// Runway approach guide chevrons leading toward +Z open bay threshold.
	for i := range 3 {
		cz := 2.65*s + float64(i)*0.58*s
		b.emissive.AddMirroredBox(0.55*s, 1.10*s, padY0, padY1, cz, cz+0.10*s)
	}

	// Ribbed sci-fi bay enclosure: 6 massive arched structural ribs along Z.
	const ribCount = 6
	for i := range ribCount {
		frac := float64(i) / float64(ribCount-1)
		rz := -halfL + 0.35*s + frac*(2*halfL-0.70*s)

		// Lower vertical wall stanchions.
		b.hull.AddMirroredBox(halfW-0.36*s, halfW, deckH, bayH*0.58, rz-0.22*s, rz+0.22*s)
		// Angled upper haunch ribs sloping inward to the ceiling.
		b.accent.AddMirroredCylinderAxis(
			[3]float64{halfW - 0.18*s, bayH * 0.56, rz},
			[3]float64{halfW - 1.15*s, bayH, rz},
			0.22*s, 0.20*s, 6, true, true,
		)
		// Overhead ceiling truss beam spanning across X.
		b.hull.AddBox(-(halfW - 1.10*s), halfW-1.10*s, bayH-0.28*s, bayH+0.12*s, rz-0.20*s, rz+0.20*s)
		// Glowing rib work-light strips on inner haunches.
		b.emissive.AddMirroredBox(halfW-0.44*s, halfW-0.36*s, bayH*0.36, bayH*0.52, rz-0.06*s, rz+0.06*s)
	}

	// Longitudinal outer hull wall panels & roof spine connecting the ribs.
	b.metal.AddMirroredBox(halfW-0.12*s, halfW+0.06*s, deckH, bayH*0.56, -halfL, halfL)
	b.hull.AddBox(-1.4*s, 1.4*s, bayH+0.04*s, bayH+0.22*s, -halfL, halfL)
	// Side elevated maintenance catwalks along both bay walls.
	b.metal.AddMirroredBox(halfW-0.95*s, halfW-0.35*s, 1.42*s, 1.52*s, -halfL+0.5*s, halfL-0.5*s)
	b.accent.AddMirroredBox(halfW-0.98*s, halfW-0.92*s, 1.52*s, 2.02*s, -halfL+0.5*s, halfL-0.5*s)

	// Overhead crane gantry: twin longitudinal rails + spanning bridge girder + trolley hoist.
	railY := bayH - 0.54*s
	b.metal.AddMirroredBox(2.45*s, 2.68*s, railY, railY+0.18*s, -halfL+0.3*s, halfL-0.3*s)
	// Spanning bridge girder at gantryZ.
	b.accent.AddBox(-2.65*s, 2.65*s, railY-0.18*s, railY+0.12*s, gantryZ-0.24*s, gantryZ+0.24*s)
	// Trolley carriage + twin hoist cables + grapple clamp.
	trolleyX := rng.RangeF(-1.1, 1.1) * s
	b.metal.AddBox(trolleyX-0.38*s, trolleyX+0.38*s, railY-0.42*s, railY-0.14*s, gantryZ-0.28*s, gantryZ+0.28*s)
	b.metal.AddCylinderAxis([3]float64{trolleyX - 0.16*s, railY - 0.42*s, gantryZ}, [3]float64{trolleyX - 0.16*s, railY - 1.05*s, gantryZ}, 0.025*s, 0.025*s, 6, true, true)
	b.metal.AddCylinderAxis([3]float64{trolleyX + 0.16*s, railY - 0.42*s, gantryZ}, [3]float64{trolleyX + 0.16*s, railY - 1.05*s, gantryZ}, 0.025*s, 0.025*s, 6, true, true)
	b.accent.AddBox(trolleyX-0.32*s, trolleyX+0.32*s, railY-1.18*s, railY-1.02*s, gantryZ-0.16*s, gantryZ+0.16*s)
	b.emissive.AddBox(trolleyX-0.14*s, trolleyX+0.14*s, railY-0.34*s, railY-0.24*s, gantryZ+0.27*s, gantryZ+0.31*s)

	// Rear massive split interlocking blast doors at -Z bulkhead.
	doorZ := -halfL + 0.16*s
	b.hull.AddBox(-halfW, halfW, deckH, bayH, -halfL-0.08*s, doorZ-0.08*s)
	// Left & right heavy armored blast door leaves with interlocking central seam.
	b.accent.AddMirroredBox(0.06*s, 2.35*s, deckH+0.04*s, 2.85*s, doorZ-0.06*s, doorZ+0.26*s)
	// Diagonal armored reinforcement ribs on each blast door leaf.
	b.metal.AddMirroredBox(0.32*s, 2.05*s, 1.35*s, 1.62*s, doorZ+0.24*s, doorZ+0.36*s)
	b.metal.AddMirroredBox(0.32*s, 2.05*s, 2.15*s, 2.35*s, doorZ+0.24*s, doorZ+0.36*s)
	// Overhead blast door lintel + glowing lock-status bar.
	b.metal.AddBox(-2.60*s, 2.60*s, 2.84*s, 3.24*s, doorZ-0.06*s, doorZ+0.34*s)
	b.emissive.AddBox(-1.20*s, 1.20*s, 2.98*s, 3.10*s, doorZ+0.33*s, doorZ+0.38*s)

	b.sockets = []spaceSocketDef{
		{name: "socket_landing_pad", localPos: [3]float64{0, deckH + 0.04*s, 0.20 * s}},
	}
}

// ---------------------------------------------------------------------------
// 3. satellite: octagonal gold-foil/metallic bus body + twin unfolding blue
//    photovoltaic solar wings + high-gain parabolic dish + thruster nozzles
// ---------------------------------------------------------------------------

func buildSpaceSatellite(b *spacePartBuilders, s float64, _ float64, rng *sceneprop.PropRNG) {
	wingPitch := rng.RangeF(-0.35, 0.35) // radians solar tracking angle

	// Octagonal gold-foil MLI thermal blanket bus body centered at origin.
	b.foil.AddCylinder(0, 0, -0.62*s, 0.62*s, 0.66*s, 8)
	// Upper and lower metallic/hull endcap bulkheads + corner bumper rings.
	b.hull.AddCylinder(0, 0, 0.60*s, 0.72*s, 0.68*s, 8)
	b.hull.AddCylinder(0, 0, -0.72*s, -0.60*s, 0.68*s, 8)
	b.metal.AddTorus([3]float64{0, 0.62 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.67*s, 0.032*s, 16, 6)
	b.metal.AddTorus([3]float64{0, -0.62 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.67*s, 0.032*s, 16, 6)

	// Side avionics/sensor instrument bays on +Z and -Z faces.
	b.accent.AddBox(-0.30*s, 0.30*s, -0.26*s, 0.28*s, 0.60*s, 0.78*s)
	b.glass.AddBox(-0.18*s, 0.18*s, -0.10*s, 0.16*s, 0.77*s, 0.81*s)
	b.emissive.AddBox(-0.22*s, 0.22*s, 0.20*s, 0.25*s, 0.77*s, 0.81*s)
	b.accent.AddBox(-0.24*s, 0.24*s, -0.22*s, 0.22*s, -0.76*s, -0.60*s)

	// Twin unfolding blue photovoltaic solar wings along -X and +X (3 hinged panels per wing).
	cP, sP := math.Cos(wingPitch), math.Sin(wingPitch)
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, cP, sP}
	az := [3]float64{0, -sP, cP}

	for _, side := range []float64{-1, 1} {
		// Deployment rotary drive boom & yoke.
		b.metal.AddCylinderAxis(
			[3]float64{side * 0.64 * s, 0, 0},
			[3]float64{side * 1.12 * s, 0, 0},
			0.055*s, 0.042*s, 10, true, true,
		)
		// Twin yoke spreader arms.
		b.metal.AddOrientedBox(
			[3]float64{side * 1.06 * s, 0, 0},
			ax, ay, az, 0.08*s, 0.06*s, 0.88*s,
		)

		// 3 hinged photovoltaic wing panels per side.
		panelLen := 0.92 * s
		panelW := 0.96 * s
		panelGap := 0.08 * s
		for pi := range 3 {
			cx := side * (1.16*s + float64(pi)*(panelLen+panelGap) + panelLen*0.5)
			// Metallic structural backing frame.
			b.metal.AddOrientedBox([3]float64{cx, 0, 0}, ax, ay, az, panelLen, 0.036*s, panelW)
			// Blue photovoltaic solar cells on both +ay and -ay surfaces.
			b.solar.AddOrientedBox(
				sceneprop.PVecAdd([3]float64{cx, 0, 0}, sceneprop.PVecScale(ay, 0.018*s)),
				ax, ay, az, panelLen*0.92, 0.018*s, panelW*0.92,
			)
			b.solar.AddOrientedBox(
				sceneprop.PVecAdd([3]float64{cx, 0, 0}, sceneprop.PVecScale(ay, -0.018*s)),
				ax, ay, az, panelLen*0.92, 0.018*s, panelW*0.92,
			)
			// Hinge pins between adjacent panels.
			if pi < 2 {
				hx := side * (1.16*s + float64(pi+1)*(panelLen+panelGap) - panelGap*0.5)
				for _, hz := range []float64{-0.34 * s, 0.34 * s} {
					hp := sceneprop.PVecAdd([3]float64{hx, 0, 0}, sceneprop.PVecScale(az, hz))
					b.accent.AddOrientedBox(hp, ax, ay, az, panelGap*1.1, 0.055*s, 0.08*s)
				}
			}
		}
		// Wingtip telemetry beacon.
		tipX := side * (1.16*s + 3*(panelLen+panelGap) - panelGap + 0.04*s)
		b.emissive.AddUVSphere([3]float64{tipX, 0, 0}, 0.038*s, 0.038*s, 0.038*s, 6, 10)
	}

	// High-gain parabolic dish on top (+Y) of the bus.
	dishBaseY := 0.86 * s
	b.metal.AddCylinder(0, 0, 0.70*s, dishBaseY+0.04*s, 0.14*s, 12)
	const dishRings = 5
	const dishSegs = 20
	dishR := 0.68 * s
	dishDepth := 0.24 * s
	dishFrom := len(b.hull.Idx)
	for ri := range dishRings {
		t0 := float64(ri) / float64(dishRings)
		t1 := float64(ri+1) / float64(dishRings)
		r0, r1 := dishR*t0, dishR*t1
		y0 := dishBaseY + dishDepth*t0*t0
		y1 := dishBaseY + dishDepth*t1*t1
		if r0 < 0.02*s {
			r0 = 0.02 * s
		}
		b.hull.AddCylinderAxis([3]float64{0, y0, 0}, [3]float64{0, y1, 0}, r0, r1, dishSegs, ri == 0, false)
	}
	// The rings face the bus; the dish's reflector is the other side of its wall.
	authorwinding.Thicken(&b.hull.Pos, &b.hull.Nrm, &b.hull.Uv, &b.hull.Idx, dishFrom, float32(0.016*s))
	// Outer dish rim ring.
	b.accent.AddTorus([3]float64{0, dishBaseY + dishDepth, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, dishR, 0.024*s, 20, 6)
	// Central feed horn + 3 tripod struts converging at dish focus.
	feedY := dishBaseY + dishDepth + 0.34*s
	b.metal.AddCylinder(0, 0, feedY-0.12*s, feedY, 0.055*s, 10)
	b.emissive.AddUVSphere([3]float64{0, feedY + 0.02*s, 0}, 0.042*s, 0.042*s, 0.042*s, 8, 12)
	for si := range 3 {
		ang := 2.0 * math.Pi * float64(si) / 3.0
		sr := dishR * 0.76
		sy := dishBaseY + dishDepth*0.76*0.76
		b.metal.AddCylinderAxis(
			[3]float64{math.Cos(ang) * sr, sy, math.Sin(ang) * sr},
			[3]float64{0, feedY - 0.06*s, 0},
			0.016*s, 0.014*s, 6, true, true,
		)
	}

	// Aft thruster nozzles on -Y bottom bulkhead (main orbital engine bell + 4 RCS verniers).
	mainNozzleTipY := -1.16 * s
	b.metal.AddCylinderAxis([3]float64{0, -0.72 * s, 0}, [3]float64{0, -0.84 * s, 0}, 0.22*s, 0.14*s, 14, true, true)
	b.metal.AddCylinderAxis([3]float64{0, -0.84 * s, 0}, [3]float64{0, mainNozzleTipY, 0}, 0.14*s, 0.28*s, 16, true, true)
	b.emissive.AddCylinder(0, 0, mainNozzleTipY-0.01*s, mainNozzleTipY+0.04*s, 0.20*s, 12)
	for vi := range 4 {
		ang := float64(vi)*0.5*math.Pi + 0.25*math.Pi
		vx, vz := math.Cos(ang)*0.46*s, math.Sin(ang)*0.46*s
		b.metal.AddCylinderAxis(
			[3]float64{vx, -0.70 * s, vz},
			[3]float64{vx * 1.12, -0.92 * s, vz * 1.12},
			0.045*s, 0.068*s, 8, true, true,
		)
	}

	b.sockets = []spaceSocketDef{
		{name: "socket_dish_focus", localPos: [3]float64{0, feedY + 0.05*s, 0}},
		{name: "socket_thruster", localPos: [3]float64{0, mainNozzleTipY - 0.04*s, 0}},
	}
}

// ---------------------------------------------------------------------------
// 4. solar-array: truss mast + dual articulated photovoltaic wing panels
// ---------------------------------------------------------------------------

func buildSpaceSolarArray(b *spacePartBuilders, s float64, _ float64, rng *sceneprop.PropRNG) {
	mastH := rng.RangeF(2.85, 3.25) * s
	wingTilt := rng.RangeF(-0.40, 0.40) // radians pitch tilt

	// Grounded octagonal mounting base & rotary azimuth drive drum at Y = 0.
	b.hull.AddCylinder(0, 0, 0, 0.20*s, 0.62*s, 8)
	b.accent.AddCylinderAxis([3]float64{0, 0.18 * s, 0}, [3]float64{0, 0.44 * s, 0}, 0.50*s, 0.34*s, 10, true, true)
	b.metal.AddCylinder(0, 0, 0.42*s, 0.56*s, 0.36*s, 14)

	// Open-frame structural truss mast (4 corner longerons + 5 bays of diagonal bracing).
	const bays = 5
	mastY0 := 0.54 * s
	mastY1 := mastH
	bayH := (mastY1 - mastY0) / float64(bays)
	halfM := 0.18 * s
	corners := [4][2]float64{
		{-halfM, -halfM},
		{halfM, -halfM},
		{halfM, halfM},
		{-halfM, halfM},
	}
	for _, c := range corners {
		b.metal.AddCylinderAxis([3]float64{c[0], mastY0, c[1]}, [3]float64{c[0], mastY1, c[1]}, 0.028*s, 0.028*s, 6, true, true)
	}
	// Central glowing power conduit rising through the truss.
	b.emissive.AddCylinder(0, 0, mastY0, mastY1-0.08*s, 0.032*s, 8)

	for bi := range bays {
		y0 := mastY0 + float64(bi)*bayH
		y1 := y0 + bayH
		for ci := range 4 {
			c0 := corners[ci]
			c1 := corners[(ci+1)%4]
			// Horizontal collar bar at top of bay.
			b.metal.AddCylinderAxis([3]float64{c0[0], y1, c0[1]}, [3]float64{c1[0], y1, c1[1]}, 0.020*s, 0.020*s, 6, true, true)
			// Alternating diagonal X-brace.
			if (bi+ci)%2 == 0 {
				b.metal.AddCylinderAxis([3]float64{c0[0], y0, c0[1]}, [3]float64{c1[0], y1, c1[1]}, 0.016*s, 0.016*s, 6, true, true)
			} else {
				b.metal.AddCylinderAxis([3]float64{c1[0], y0, c1[1]}, [3]float64{c0[0], y1, c0[1]}, 0.016*s, 0.016*s, 6, true, true)
			}
		}
	}

	// Rotary gimbal head at top of truss mast.
	yokeY := mastY1 + 0.16*s
	b.hull.AddBox(-0.28*s, 0.28*s, mastY1-0.04*s, yokeY+0.18*s, -0.26*s, 0.26*s)
	b.accent.AddCylinderAxis([3]float64{-0.46 * s, yokeY, 0}, [3]float64{0.46 * s, yokeY, 0}, 0.10*s, 0.10*s, 12, true, true)

	// Dual articulated photovoltaic wing panels extending along -X and +X.
	cT, sT := math.Cos(wingTilt), math.Sin(wingTilt)
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, cT, sT}
	az := [3]float64{0, -sT, cT}

	for _, side := range []float64{-1, 1} {
		// Inner & outer articulated wing sections.
		secLen := 1.48 * s
		secW := 1.18 * s
		gap := 0.10 * s
		for si := range 2 {
			cx := side * (0.56*s + float64(si)*(secLen+gap) + secLen*0.5)
			center := [3]float64{cx, yokeY, 0}
			// Perimeter metal frame & spine.
			b.metal.AddOrientedBox(center, ax, ay, az, secLen, 0.042*s, secW)
			// Blue photovoltaic cells on top and bottom faces.
			b.solar.AddOrientedBox(sceneprop.PVecAdd(center, sceneprop.PVecScale(ay, 0.022*s)), ax, ay, az, secLen*0.92, 0.020*s, secW*0.92)
			b.solar.AddOrientedBox(sceneprop.PVecAdd(center, sceneprop.PVecScale(ay, -0.022*s)), ax, ay, az, secLen*0.92, 0.020*s, secW*0.92)
			// Transverse structural collector ribs across each section.
			for _, off := range []float64{-0.32, 0.0, 0.32} {
				rc := [3]float64{cx + off*secLen, yokeY, 0}
				b.accent.AddOrientedBox(rc, ax, ay, az, 0.045*s, 0.056*s, secW*0.98)
			}
		}
		// Articulation hinge knuckle between inner and outer panels.
		hx := side * (0.56*s + secLen + gap*0.5)
		for _, hz := range []float64{-0.42 * s, 0.42 * s} {
			hp := sceneprop.PVecAdd([3]float64{hx, yokeY, 0}, sceneprop.PVecScale(az, hz))
			b.accent.AddOrientedBox(hp, ax, ay, az, gap*1.2, 0.07*s, 0.10*s)
		}
		// Wingtip status marker light.
		tipX := side * (0.56*s + 2*secLen + gap + 0.05*s)
		b.emissive.AddUVSphere([3]float64{tipX, yokeY, 0}, 0.045*s, 0.045*s, 0.045*s, 6, 10)
	}

	b.sockets = []spaceSocketDef{
		{name: "socket_mount_base", localPos: [3]float64{0, 0, 0}},
	}
}

// ---------------------------------------------------------------------------
// 5. asteroid: cratered 3D fBM-displaced irregular space rock with concave
//    impact craters + optional glowing mineral ore veins
// ---------------------------------------------------------------------------

type spaceCrater struct {
	dir    [3]float64
	radius float64 // angular radius in radians
	depth  float64 // radial depression depth
	rimH   float64 // raised ejecta rim height
}

func buildSpaceAsteroid(b *spacePartBuilders, s float64, emissive float64, seed int64, rng *sceneprop.PropRNG) {
	dirs, indices := sceneperf.BuildGeodesicIcosphere(3)
	if len(dirs) == 0 || len(indices) == 0 {
		return
	}

	// Non-uniform triaxial asteroid proportions.
	scaleX := rng.RangeF(0.95, 1.38) * s
	scaleY := rng.RangeF(0.76, 1.12) * s
	scaleZ := rng.RangeF(0.88, 1.28) * s

	// Generate 7-10 deterministic impact craters distributed across the sphere.
	craterCount := 7 + rng.Intn(4)
	craters := make([]spaceCrater, 0, craterCount)
	for i := range craterCount {
		// Fibonacci-like base direction with deterministic jitter so craters spread evenly.
		u := (float64(i) + 0.5) / float64(craterCount)
		z := 1.0 - 2.0*u + rng.RangeF(-0.18, 0.18)
		z = max(-0.96, min(0.96, z))
		phi := float64(i)*2.399963229728653 + rng.RangeF(-0.4, 0.4)
		rxy := math.Sqrt(max(0, 1.0-z*z))
		dir := scenescatter.CVecNormalize([3]float64{rxy * math.Cos(phi), z, rxy * math.Sin(phi)})
		craters = append(craters, spaceCrater{
			dir:    dir,
			radius: rng.RangeF(0.24, 0.48),
			depth:  rng.RangeF(0.14, 0.26),
			rimH:   rng.RangeF(0.035, 0.075),
		})
	}

	noiseOffset1 := [3]float64{rng.RangeF(-40, 40), rng.RangeF(-40, 40), rng.RangeF(-40, 40)}
	noiseOffset2 := [3]float64{rng.RangeF(-40, 40), rng.RangeF(-40, 40), rng.RangeF(-40, 40)}
	noiseSeed := uint64(seed) ^ 0x517cc1b727220a95

	evalRadius := func(dir [3]float64) float64 {
		p1 := [3]float64{dir[0]*2.1 + noiseOffset1[0], dir[1]*2.1 + noiseOffset1[1], dir[2]*2.1 + noiseOffset1[2]}
		p2 := [3]float64{dir[0]*3.4 + noiseOffset2[0], dir[1]*3.4 + noiseOffset2[1], dir[2]*3.4 + noiseOffset2[2]}
		fbm := sceneperf.RockFBM(p1, 4, noiseSeed)
		ridged := sceneperf.RockRidged(p2, 3, noiseSeed^0x9e3779b97f4a7c15)
		r := 1.0 + 0.22*fbm + 0.10*(ridged*2.0-1.0)

		// Apply concave impact craters with raised ejecta rims.
		for _, cr := range craters {
			dot := max(-1.0, min(1.0, scenescatter.CVecDot(dir, cr.dir)))
			ang := math.Acos(dot)
			if ang >= cr.radius*1.45 {
				continue
			}
			t := ang / cr.radius
			if t < 1.0 {
				// Smooth concave bowl depression (deepest at crater center).
				bowl := math.Cos(t * 0.5 * math.Pi)
				r -= cr.depth * bowl * bowl
			}
			// Raised ejecta rim peaking around t = 1.05.
			rimDist := (t - 1.05) / 0.28
			r += cr.rimH * math.Exp(-rimDist*rimDist)
		}
		return max(0.32, r)
	}

	pts := make([][3]float64, len(dirs))
	for i, dir := range dirs {
		r := evalRadius(dir)
		pts[i] = [3]float64{dir[0] * r * scaleX, dir[1] * r * scaleY, dir[2] * r * scaleZ}
	}

	// Accumulate smooth area-weighted vertex normals.
	nrms := make([][3]float64, len(pts))
	for ti := 0; ti+2 < len(indices); ti += 3 {
		i0, i1, i2 := indices[ti], indices[ti+1], indices[ti+2]
		e1 := sceneprop.VVecSub(pts[i1], pts[i0])
		e2 := sceneprop.VVecSub(pts[i2], pts[i0])
		fn := scenescatter.SVecCross(e1, e2)
		for _, vi := range []uint32{i0, i1, i2} {
			nrms[vi][0] += fn[0]
			nrms[vi][1] += fn[1]
			nrms[vi][2] += fn[2]
		}
	}
	for i := range nrms {
		nrms[i] = scenescatter.CVecNormalize(nrms[i])
	}

	// Emit rock mesh into b.rock with clean spherical/planar UVs per triangle to avoid seam distortion.
	for ti := 0; ti+2 < len(indices); ti += 3 {
		i0, i1, i2 := indices[ti], indices[ti+1], indices[ti+2]
		p0, p1, p2 := pts[i0], pts[i1], pts[i2]
		n0, n1, n2 := nrms[i0], nrms[i1], nrms[i2]

		// Compute local tangent-plane UVs from face normal for crisp, distortion-free tangents.
		fn := scenescatter.CVecNormalize(scenescatter.SVecCross(sceneprop.VVecSub(p1, p0), sceneprop.VVecSub(p2, p0)))
		uAx, vAx := sceneprop.VBasisFromAxis(fn)
		uvOf := func(p [3]float64) math3d.Vec2 {
			return math3d.Vec2{
				X: float32(scenescatter.CVecDot(p, uAx) * 0.5),
				Y: float32(scenescatter.CVecDot(p, vAx) * 0.5),
			}
		}

		base := uint32(len(b.rock.Pos))
		b.rock.Pos = append(b.rock.Pos,
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		)
		b.rock.Nrm = append(b.rock.Nrm,
			math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
			math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
			math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
		)
		b.rock.Uv = append(b.rock.Uv, uvOf(p0), uvOf(p1), uvOf(p2))
		b.rock.Idx = append(b.rock.Idx, base, base+1, base+2)
	}

	// Optional glowing mineral ore veins embedded along crater rims & surface fractures when emissive > 0.
	if emissive > 0 {
		veinCount := min(4, len(craters))
		for vi := range veinCount {
			cr := craters[vi]
			uAx, vAx := sceneprop.VBasisFromAxis(cr.dir)
			// Place a cluster of 3 faceted mineral ore crystals along the crater rim.
			for ci := range 3 {
				ang := float64(ci)*1.8 + rng.RangeF(-0.3, 0.3)
				rimAng := cr.radius * rng.RangeF(0.72, 1.08)
				tanDir := sceneprop.PVecAdd(sceneprop.PVecScale(uAx, math.Cos(ang)), sceneprop.PVecScale(vAx, math.Sin(ang)))
				vDir := scenescatter.CVecNormalize(sceneprop.PVecAdd(sceneprop.PVecScale(cr.dir, math.Cos(rimAng)), sceneprop.PVecScale(tanDir, math.Sin(rimAng))))
				surfR := evalRadius(vDir)
				pBase := [3]float64{
					vDir[0] * (surfR - 0.05) * scaleX,
					vDir[1] * (surfR - 0.05) * scaleY,
					vDir[2] * (surfR - 0.05) * scaleZ,
				}
				crystalLen := rng.RangeF(0.14, 0.26) * s
				pTip := sceneprop.PVecAdd(pBase, sceneprop.PVecScale(vDir, crystalLen))
				b.emissive.AddCylinderAxis(pBase, pTip, rng.RangeF(0.055, 0.095)*s, 0.015*s, 5, true, true)
			}
		}
	}

	b.sockets = []spaceSocketDef{
		{name: "socket_core_center", localPos: [3]float64{0, 0, 0}},
	}
}

// ---------------------------------------------------------------------------
// 6. jump-gate: massive segmented metallic interstellar ring gate with glowing
//    plasma field aperture + stabilizing pylons + socket_warp_center
// ---------------------------------------------------------------------------

func buildSpaceJumpGate(b *spacePartBuilders, s float64, emissive float64, rng *sceneprop.PropRNG) {
	ringR := rng.RangeF(3.55, 3.85) * s
	const segCount = 12
	segArc := 2.0 * math.Pi * ringR / float64(segCount)

	// Continuous inner metallic structural backbone torus in the XY plane (aperture faces +Z/-Z).
	b.metal.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, ringR, 0.24*s, 36, 10)
	b.metal.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, ringR-0.36*s, 0.075*s, 36, 6)

	// 12 massive segmented armored hull blocks around the ring with expansion gaps.
	for i := range segCount {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(segCount)
		dx, dy := math.Cos(ang), math.Sin(ang)
		tx, ty := -dy, dx
		ax := [3]float64{dx, dy, 0}
		ay := [3]float64{tx, ty, 0}
		az := [3]float64{0, 0, 1}

		center := [3]float64{dx * ringR, dy * ringR, 0}
		// Outer armored hull segment.
		b.hull.AddOrientedBox(center, ax, ay, az, 0.72*s, segArc*0.82, 0.76*s)
		// Stepped outer dorsal armor cap.
		b.accent.AddOrientedBox(
			[3]float64{dx * (ringR + 0.34*s), dy * (ringR + 0.34*s), 0},
			ax, ay, az, 0.24*s, segArc*0.64, 0.52*s,
		)
		// Glowing warp-coil emitter bar on the inner aperture rim of every segment.
		b.emissive.AddOrientedBox(
			[3]float64{dx * (ringR - 0.38*s), dy * (ringR - 0.38*s), 0},
			ax, ay, az, 0.10*s, segArc*0.58, 0.18*s,
		)
	}

	// 4 massive radial stabilizing pylons at 45°, 135°, 225°, 315°.
	for pi := range 4 {
		ang := float64(pi)*0.5*math.Pi + 0.25*math.Pi
		dx, dy := math.Cos(ang), math.Sin(ang)
		tx, ty := -dy, dx
		ax := [3]float64{dx, dy, 0}
		ay := [3]float64{tx, ty, 0}
		az := [3]float64{0, 0, 1}

		// Heavy outward stabilizer boom & counterweight pod.
		b.hull.AddOrientedBox(
			[3]float64{dx * (ringR + 0.85*s), dy * (ringR + 0.85*s), 0},
			ax, ay, az, 1.25*s, 0.42*s, 0.62*s,
		)
		b.accent.AddOrientedBox(
			[3]float64{dx * (ringR + 1.48*s), dy * (ringR + 1.48*s), 0},
			ax, ay, az, 0.48*s, 0.64*s, 0.46*s,
		)
		// Inward-pointing plasma-field focusing emitter prong.
		b.metal.AddCylinderAxis(
			[3]float64{dx * (ringR - 0.26*s), dy * (ringR - 0.26*s), 0},
			[3]float64{dx * (ringR - 0.96*s), dy * (ringR - 0.96*s), 0},
			0.16*s, 0.065*s, 8, true, true,
		)
		b.emissive.AddUVSphere(
			[3]float64{dx * (ringR - 1.00*s), dy * (ringR - 1.00*s), 0},
			0.095*s, 0.095*s, 0.095*s, 8, 12,
		)
		// Twin forward/aft navigation beacons on each pylon.
		for _, dz := range []float64{-0.36 * s, 0.36 * s} {
			b.emissive.AddUVSphere([3]float64{dx * (ringR + 1.64*s), dy * (ringR + 1.64*s), dz}, 0.06*s, 0.06*s, 0.06*s, 6, 8)
		}
	}

	// Glowing plasma field aperture spanning the ring interior at Z = 0.
	apertureR := ringR - 0.44*s
	b.glass.AddCylinderAxis([3]float64{0, 0, -0.025 * s}, [3]float64{0, 0, 0.025 * s}, apertureR, apertureR, 32, true, true)
	if emissive > 0 {
		// Concentric glowing plasma vortex rings inside the aperture.
		for _, frac := range []float64{0.88, 0.62, 0.34} {
			b.emissive.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, apertureR*frac, 0.032*s, 32, 6)
		}
		b.emissive.AddUVSphere([3]float64{0, 0, 0}, 0.16*s, 0.16*s, 0.06*s, 8, 14)
	}

	b.sockets = []spaceSocketDef{
		{name: "socket_warp_center", localPos: [3]float64{0, 0, 0}},
	}
}

// ---------------------------------------------------------------------------
// 7. cryo-pod: upright/angled sci-fi stasis capsule with translucent glass
//    canopy, glowing life-support console, floor base
// ---------------------------------------------------------------------------

func buildSpaceCryoPod(b *spacePartBuilders, s float64, _ float64, rng *sceneprop.PropRNG) {
	reclineRad := rng.RangeF(0.10, 0.22) // slight backward recline angle
	cR, sR := math.Cos(reclineRad), math.Sin(reclineRad)

	// Heavy grounded floor base plinth at Y = 0..0.28s.
	b.hull.AddBox(-0.68*s, 0.68*s, 0, 0.18*s, -0.62*s, 0.72*s)
	b.accent.AddBox(-0.56*s, 0.56*s, 0.18*s, 0.30*s, -0.52*s, 0.56*s)
	// Corner deck clamp bolts & side floor status strips.
	b.metal.AddMirroredBox(0.58*s, 0.72*s, 0, 0.12*s, -0.54*s, -0.34*s)
	b.metal.AddMirroredBox(0.58*s, 0.72*s, 0, 0.12*s, 0.36*s, 0.56*s)
	b.emissive.AddMirroredBox(0.55*s, 0.58*s, 0.20*s, 0.25*s, -0.36*s, 0.36*s)

	// Reclined capsule local frame rooted at pivot (0, 0.30s, -0.06s).
	pivot := [3]float64{0, 0.30 * s, -0.06 * s}
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, cR, -sR} // capsule spine upward (tilted slightly toward -Z)
	az := [3]float64{0, sR, cR}  // capsule front normal (+Z tilted slightly up)
	toWorld := func(lx, ly, lz float64) [3]float64 {
		return sceneprop.PVecAdd(pivot, sceneprop.PVecAdd(sceneprop.PVecScale(ax, lx), sceneprop.PVecAdd(sceneprop.PVecScale(ay, ly), sceneprop.PVecScale(az, lz))))
	}

	capH := 1.98 * s
	// Armored rear stasis chassis shell & internal stasis bed.
	b.hull.AddOrientedBox(toWorld(0, capH*0.5, -0.18*s), ax, ay, az, 0.88*s, capH, 0.36*s)
	b.accent.AddOrientedBox(toWorld(0, capH*0.5, -0.01*s), ax, ay, az, 0.66*s, capH*0.88, 0.08*s)
	// Top and bottom armored bulkhead caps of the stasis pod.
	b.hull.AddOrientedBox(toWorld(0, 0.10*s, 0.06*s), ax, ay, az, 0.94*s, 0.20*s, 0.78*s)
	b.hull.AddOrientedBox(toWorld(0, capH-0.10*s, 0.06*s), ax, ay, az, 0.94*s, 0.20*s, 0.78*s)

	// Side structural frame ribs & cryo-coolant pipes flanking the glass canopy.
	for _, side := range []float64{-1, 1} {
		b.metal.AddOrientedBox(toWorld(side*0.44*s, capH*0.5, 0.10*s), ax, ay, az, 0.10*s, capH*0.92, 0.36*s)
		b.metal.AddCylinderAxis(toWorld(side*0.52*s, 0.16*s, -0.10*s), toWorld(side*0.52*s, capH-0.16*s, -0.10*s), 0.042*s, 0.042*s, 8, true, true)
		// Internal vertical cryo-chamber illumination strips.
		b.emissive.AddOrientedBox(toWorld(side*0.36*s, capH*0.5, 0.08*s), ax, ay, az, 0.032*s, capH*0.74, 0.045*s)
	}

	// Translucent faceted curved glass canopy arching over the front (+az) of the stasis chamber.
	const canopySegs = 6
	canopyR := 0.42 * s
	canopyH := capH - 0.36*s
	for ci := range canopySegs {
		a0 := -0.45*math.Pi + 0.90*math.Pi*float64(ci)/float64(canopySegs)
		a1 := -0.45*math.Pi + 0.90*math.Pi*float64(ci+1)/float64(canopySegs)
		am := 0.5 * (a0 + a1)
		segW := 2.0 * canopyR * math.Sin(0.5*(a1-a0))
		lx := math.Sin(am) * canopyR
		lz := 0.04*s + math.Cos(am)*canopyR
		cAx := [3]float64{math.Cos(am), -math.Sin(am) * sR, -math.Sin(am) * cR}
		cAz := scenescatter.CVecNormalize(scenescatter.SVecCross(cAx, ay))
		b.glass.AddOrientedBox(toWorld(lx, capH*0.5, lz), cAx, ay, cAz, segW*1.04, canopyH, 0.028*s)
	}
	// Canopy perimeter sealing gasket ribs.
	b.accent.AddOrientedBox(toWorld(0, capH-0.20*s, 0.42*s), ax, ay, az, 0.72*s, 0.06*s, 0.08*s)
	b.accent.AddOrientedBox(toWorld(0, 0.22*s, 0.42*s), ax, ay, az, 0.72*s, 0.06*s, 0.08*s)

	// Glowing life-support console pedestal mounted at front-right of floor base.
	conX := 0.62 * s
	conZ := 0.56 * s
	b.metal.AddBox(conX-0.14*s, conX+0.14*s, 0.16*s, 1.02*s, conZ-0.12*s, conZ+0.12*s)
	// Angled life-support display head.
	cTilt := 0.52 // radians tilted toward viewer
	cAx := [3]float64{1, 0, 0}
	cAy := [3]float64{0, math.Cos(cTilt), -math.Sin(cTilt)}
	cAz := [3]float64{0, math.Sin(cTilt), math.Cos(cTilt)}
	conCenter := [3]float64{conX, 1.08 * s, conZ + 0.04*s}
	b.hull.AddOrientedBox(conCenter, cAx, cAy, cAz, 0.42*s, 0.30*s, 0.08*s)
	b.emissive.AddOrientedBox(sceneprop.PVecAdd(conCenter, sceneprop.PVecScale(cAz, 0.045*s)), cAx, cAy, cAz, 0.34*s, 0.22*s, 0.018*s)

	occWorld := toWorld(0, capH*0.48, 0.14*s)
	b.sockets = []spaceSocketDef{
		{name: "socket_occupant", localPos: occWorld},
	}
}

// ---------------------------------------------------------------------------
// 8. command-bridge: semi-circular starship deck console array + holographic
//    tactical table + captain's raised pedestal
// ---------------------------------------------------------------------------

func buildSpaceCommandBridge(b *spacePartBuilders, s float64, emissive float64, rng *sceneprop.PropRNG) {
	deckR := 3.65 * s
	deckH := 0.18 * s

	// Circular/octagonal starship bridge deck floor grounded at Y = 0.
	b.hull.AddCylinder(0, 0, 0, deckH, deckR, 20)
	b.metal.AddTorus([3]float64{0, deckH + 0.02*s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, deckR-0.08*s, 0.055*s, 24, 6)
	b.emissive.AddTorus([3]float64{0, deckH + 0.015*s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, deckR-0.36*s, 0.022*s, 24, 6)

	// Semi-circular starship deck console array facing inward toward the bridge center.
	consoleCount := 5
	if rng.Intn(2) == 1 {
		consoleCount = 7
	}
	consoleR := 2.65 * s
	for i := range consoleCount {
		frac := float64(i) / float64(consoleCount-1)
		// Span from -72 deg to +72 deg centered on +Z (forward viewscreen direction).
		ang := -0.40*math.Pi + frac*0.80*math.Pi
		cx := math.Sin(ang) * consoleR
		cz := math.Cos(ang) * consoleR
		// Local frame: az points radially inward toward bridge center, ax is tangent along arc.
		inX, inZ := -math.Sin(ang), -math.Cos(ang)
		tanX, tanZ := math.Cos(ang), -math.Sin(ang)
		ax := [3]float64{tanX, 0, tanZ}
		ay := [3]float64{0, 1, 0}
		az := [3]float64{inX, 0, inZ}

		// Lower armored console pedestal.
		b.hull.AddOrientedBox([3]float64{cx, deckH + 0.44*s, cz}, ax, ay, az, 0.88*s, 0.88*s, 0.56*s)
		// Sloped input desk & illuminated control surface.
		tilt := 0.48
		sAy := sceneprop.PVecAdd(sceneprop.PVecScale(ay, math.Cos(tilt)), sceneprop.PVecScale(az, -math.Sin(tilt)))
		sAz := sceneprop.PVecAdd(sceneprop.PVecScale(ay, math.Sin(tilt)), sceneprop.PVecScale(az, math.Cos(tilt)))
		deskCenter := [3]float64{cx + inX*0.14*s, deckH + 0.92*s, cz + inZ*0.14*s}
		b.accent.AddOrientedBox(deskCenter, ax, sAy, sAz, 0.92*s, 0.46*s, 0.10*s)
		b.emissive.AddOrientedBox(sceneprop.PVecAdd(deskCenter, sceneprop.PVecScale(sAz, 0.055*s)), ax, sAy, sAz, 0.78*s, 0.34*s, 0.018*s)

		// Upper translucent HUD monitor hood.
		hudCenter := [3]float64{cx - inX*0.16*s, deckH + 1.24*s, cz - inZ*0.16*s}
		b.metal.AddOrientedBox(hudCenter, ax, ay, az, 0.84*s, 0.38*s, 0.05*s)
		b.glass.AddOrientedBox(sceneprop.PVecAdd(hudCenter, sceneprop.PVecScale(az, 0.03*s)), ax, ay, az, 0.76*s, 0.30*s, 0.016*s)
	}

	// Holographic tactical table positioned centrally forward of the captain's pedestal.
	holoZ := 0.82 * s
	holoTableY := deckH + 0.82*s
	b.hull.AddCylinder(0, holoZ, deckH, deckH+0.58*s, 0.62*s, 8)
	b.accent.AddCylinderAxis([3]float64{0, deckH + 0.56*s, holoZ}, [3]float64{0, holoTableY, holoZ}, 0.62*s, 0.96*s, 8, true, true)
	b.metal.AddTorus([3]float64{0, holoTableY, holoZ}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.94*s, 0.05*s, 16, 6)
	b.emissive.AddTorus([3]float64{0, holoTableY + 0.02*s, holoZ}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.76*s, 0.028*s, 16, 6)

	// Floating holographic tactical projection above the table.
	holoCenterY := holoTableY + 0.48*s
	b.glass.AddCylinder(0, holoZ, holoTableY+0.02*s, holoCenterY, 0.58*s, 16)
	if emissive > 0 {
		b.emissive.AddUVSphere([3]float64{0, holoCenterY, holoZ}, 0.16*s, 0.16*s, 0.16*s, 8, 14)
		b.emissive.AddTorus([3]float64{0, holoCenterY, holoZ}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.48*s, 0.018*s, 20, 6)
		b.emissive.AddTorus([3]float64{0, holoCenterY, holoZ}, [3]float64{0.866, 0.5, 0}, [3]float64{0, 0, 1}, [3]float64{-0.5, 0.866, 0}, 0.34*s, 0.015*s, 18, 6)
	}

	// Captain's raised command pedestal behind the holo-table at Z = -1.05s.
	pedZ := -1.05 * s
	pedTopY := deckH + 0.32*s
	b.hull.AddCylinder(0, pedZ, deckH, pedTopY, 1.05*s, 8)
	b.emissive.AddTorus([3]float64{0, pedTopY + 0.01*s, pedZ}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 1.02*s, 0.02*s, 16, 6)
	// Front access steps up onto the captain's pedestal.
	b.metal.AddBox(-0.48*s, 0.48*s, deckH, deckH+0.16*s, pedZ+0.88*s, pedZ+1.26*s)

	// Captain's armored command chair facing +Z.
	chairY := pedTopY
	b.metal.AddCylinder(0, pedZ, chairY, chairY+0.34*s, 0.22*s, 10)
	// Seat cushion & side bolsters.
	b.accent.AddBox(-0.38*s, 0.38*s, chairY+0.32*s, chairY+0.44*s, pedZ-0.30*s, pedZ+0.34*s)
	// High armored winged backrest.
	b.hull.AddBox(-0.40*s, 0.40*s, chairY+0.42*s, chairY+1.34*s, pedZ-0.38*s, pedZ-0.24*s)
	b.accent.AddMirroredBox(0.34*s, 0.46*s, chairY+0.84*s, chairY+1.28*s, pedZ-0.36*s, pedZ-0.14*s)
	// Twin command armrests with glowing status pads.
	b.hull.AddMirroredBox(0.36*s, 0.52*s, chairY+0.44*s, chairY+0.68*s, pedZ-0.24*s, pedZ+0.36*s)
	b.emissive.AddMirroredBox(0.39*s, 0.49*s, chairY+0.68*s, chairY+0.71*s, pedZ+0.04*s, pedZ+0.30*s)

	// Rear curved bridge command bulkhead framing arch behind captain's pedestal.
	b.hull.AddMirroredBox(1.55*s, 1.95*s, deckH, deckH+2.45*s, -2.55*s, -2.15*s)
	b.accent.AddBox(-1.95*s, 1.95*s, deckH+2.25*s, deckH+2.62*s, -2.55*s, -2.15*s)
	b.emissive.AddBox(-1.35*s, 1.35*s, deckH+2.36*s, deckH+2.46*s, -2.16*s, -2.12*s)

	b.sockets = []spaceSocketDef{
		{name: "socket_captain_seat", localPos: [3]float64{0, chairY + 0.46*s, pedZ + 0.04*s}},
		{name: "socket_holo_center", localPos: [3]float64{0, holoCenterY, holoZ}},
	}
}
