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

// Supported procedural articulated game turret and defense emplacement types.
const (
	TurretTypeGunTurret       = "gun-turret"
	TurretTypeMissilePod      = "missile-pod"
	TurretTypeRadarDish       = "radar-dish"
	TurretTypeShieldGenerator = "shield-generator"
	TurretTypeLaserPylon      = "laser-pylon"
	TurretTypeFlakCannon      = "flak-cannon"
)

// Supported faction/material themes for procedural turrets.
const (
	TurretThemeMilitary   = "military"
	TurretThemeSciFi      = "scifi"
	TurretThemeIndustrial = "industrial"
	TurretThemeAlien      = "alien"
	TurretThemeStealth    = "stealth"
)

// Default parameters for procedural turret generation.
const (
	DefaultTurretType  = TurretTypeGunTurret
	DefaultTurretTheme = TurretThemeMilitary
	DefaultTurretScale = 1.0
	DefaultTurretSeed  = int64(1)
	DefaultTurretYaw   = 0.0
	DefaultTurretPitch = 0.0
)

// TurretTypes returns all 6 procedural turret types in canonical order.
func TurretTypes() []string {
	return []string{
		TurretTypeGunTurret,
		TurretTypeMissilePod,
		TurretTypeRadarDish,
		TurretTypeShieldGenerator,
		TurretTypeLaserPylon,
		TurretTypeFlakCannon,
	}
}

// TurretThemes returns all 5 faction material themes in canonical order.
func TurretThemes() []string {
	return []string{
		TurretThemeMilitary,
		TurretThemeSciFi,
		TurretThemeIndustrial,
		TurretThemeAlien,
		TurretThemeStealth,
	}
}

// TurretSpec configures procedural articulated turret generation.
// All turrets rest flush on Y = 0 at yaw = 0, pitch = 0, face +Z, and expose
// a clean multi-node glTF hierarchy: turret_base -> turret_yaw -> turret_pitch -> socket_*.
type TurretSpec struct {
	Type     string  `json:"type"`
	Theme    string  `json:"theme,omitempty"`
	YawDeg   float64 `json:"yawDeg,omitempty"`
	PitchDeg float64 `json:"pitchDeg,omitempty"`
	Scale    float64 `json:"scale,omitempty"`
	Seed     int64   `json:"seed,omitempty"`
}

// TurretNodeInfo describes one articulated node or socket in the turret hierarchy.
type TurretNodeInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent,omitempty"`
	Kind          string     `json:"kind"` // "mesh" or "socket"
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
	LocalRotation [4]float64 `json:"localRotation,omitempty"`
	Triangles     int        `json:"triangles,omitempty"`
}

// TurretSocketInfo describes one empty socket node attached to the turret.
type TurretSocketInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent"`
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
}

// TurretStats summarizes a generated articulated procedural turret.
type TurretStats struct {
	Type        string             `json:"type"`
	Theme       string             `json:"theme"`
	YawDeg      float64            `json:"yawDeg"`
	PitchDeg    float64            `json:"pitchDeg"`
	Scale       float64            `json:"scale"`
	Seed        int64              `json:"seed"`
	Vertices    int                `json:"vertices"`
	Triangles   int                `json:"triangles"`
	Materials   []string           `json:"materials"`
	Bounds      scenecore4.Box     `json:"bounds"`
	HasTangents bool               `json:"hasTangents"`
	YawPivot    [3]float64         `json:"yawPivot"`
	PitchPivot  [3]float64         `json:"pitchPivot"`
	Nodes       []TurretNodeInfo   `json:"nodes"`
	Sockets     []TurretSocketInfo `json:"sockets"`
}

type turretThemePalette struct {
	armorHex         string
	armorRough       float32
	armorMetal       float32
	accentHex        string
	accentRough      float32
	accentMetal      float32
	metalHex         string
	metalRough       float32
	metalMetal       float32
	baseHex          string
	baseRough        float32
	baseMetal        float32
	emissiveHex      string
	emissiveStrength float32
}

func resolveTurretTheme(theme string) (string, turretThemePalette, error) {
	t := strings.ToLower(strings.TrimSpace(theme))
	if t == "" {
		t = DefaultTurretTheme
	}
	switch t {
	case TurretThemeMilitary:
		return t, turretThemePalette{
			armorHex: "#4d5742", armorRough: 0.58, armorMetal: 0.25,
			accentHex: "#b89a56", accentRough: 0.52, accentMetal: 0.22,
			metalHex: "#3a3f45", metalRough: 0.34, metalMetal: 0.88,
			baseHex: "#76756e", baseRough: 0.86, baseMetal: 0.05,
			emissiveHex: "#ff9922", emissiveStrength: 2.6,
		}, nil
	case TurretThemeSciFi:
		return t, turretThemePalette{
			armorHex: "#cfd6de", armorRough: 0.30, armorMetal: 0.22,
			accentHex: "#2b6cb0", accentRough: 0.36, accentMetal: 0.38,
			metalHex: "#5b6675", metalRough: 0.26, metalMetal: 0.90,
			baseHex: "#353c47", baseRough: 0.45, baseMetal: 0.42,
			emissiveHex: "#22e5ff", emissiveStrength: 3.0,
		}, nil
	case TurretThemeIndustrial:
		return t, turretThemePalette{
			armorHex: "#d49b27", armorRough: 0.50, armorMetal: 0.28,
			accentHex: "#3c3e42", accentRough: 0.58, accentMetal: 0.35,
			metalHex: "#4a4845", metalRough: 0.42, metalMetal: 0.82,
			baseHex: "#63625e", baseRough: 0.86, baseMetal: 0.06,
			emissiveHex: "#ff5511", emissiveStrength: 2.8,
		}, nil
	case TurretThemeAlien:
		return t, turretThemePalette{
			armorHex: "#3b2a54", armorRough: 0.22, armorMetal: 0.55,
			accentHex: "#1f8a78", accentRough: 0.28, accentMetal: 0.48,
			metalHex: "#222834", metalRough: 0.18, metalMetal: 0.88,
			baseHex: "#2a2433", baseRough: 0.62, baseMetal: 0.18,
			emissiveHex: "#55ff66", emissiveStrength: 3.2,
		}, nil
	case TurretThemeStealth:
		return t, turretThemePalette{
			armorHex: "#202429", armorRough: 0.68, armorMetal: 0.30,
			accentHex: "#363e4a", accentRough: 0.55, accentMetal: 0.38,
			metalHex: "#2b3038", metalRough: 0.44, metalMetal: 0.80,
			baseHex: "#252930", baseRough: 0.78, baseMetal: 0.15,
			emissiveHex: "#ff2244", emissiveStrength: 2.8,
		}, nil
	default:
		return "", turretThemePalette{}, fmt.Errorf("scene: unsupported turret theme %q (want one of: %s)", theme, strings.Join(TurretThemes(), ", "))
	}
}

type resolvedTurretSpec struct {
	turretType string
	theme      string
	palette    turretThemePalette
	yawDeg     float64
	pitchDeg   float64
	scale      float64
	seed       int64
}

func resolveTurretSpec(spec TurretSpec) (resolvedTurretSpec, error) {
	tType := strings.ToLower(strings.TrimSpace(spec.Type))
	if tType == "" {
		tType = DefaultTurretType
	}
	valid := false
	for _, t := range TurretTypes() {
		if tType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedTurretSpec{}, fmt.Errorf("scene: unsupported turret type %q (want one of: %s)", spec.Type, strings.Join(TurretTypes(), ", "))
	}

	theme, palette, err := resolveTurretTheme(spec.Theme)
	if err != nil {
		return resolvedTurretSpec{}, err
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultTurretScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedTurretSpec{}, fmt.Errorf("scene: turret scale must be positive, got %v", spec.Scale)
	}
	if math.IsNaN(spec.YawDeg) || math.IsInf(spec.YawDeg, 0) {
		return resolvedTurretSpec{}, fmt.Errorf("scene: turret yaw must be finite, got %v", spec.YawDeg)
	}
	if math.IsNaN(spec.PitchDeg) || math.IsInf(spec.PitchDeg, 0) {
		return resolvedTurretSpec{}, fmt.Errorf("scene: turret pitch must be finite, got %v", spec.PitchDeg)
	}

	return resolvedTurretSpec{
		turretType: tType,
		theme:      theme,
		palette:    palette,
		yawDeg:     spec.YawDeg,
		pitchDeg:   spec.PitchDeg,
		scale:      scale,
		seed:       spec.Seed,
	}, nil
}

// turretPartBuilders groups the 5 PBR material slot mesh builders for one articulated node.
type turretPartBuilders struct {
	armor    sceneprop.VehicleMeshBuilder
	accent   sceneprop.VehicleMeshBuilder
	metal    sceneprop.VehicleMeshBuilder
	baseMat  sceneprop.VehicleMeshBuilder
	emissive sceneprop.VehicleMeshBuilder
}

// turretSocketDef defines a socket empty node in turret_pitch local space.
type turretSocketDef struct {
	name     string
	localPos [3]float64
}

// turretAssembly holds the local-space geometry for the 3 articulated nodes plus pivots and sockets.
type turretAssembly struct {
	base        turretPartBuilders
	yaw         turretPartBuilders
	pitch       turretPartBuilders
	yawPivot    [3]float64 // local translation of turret_yaw relative to turret_base
	pitchOffset [3]float64 // local translation of turret_pitch relative to turret_yaw
	sockets     []turretSocketDef
}

// BuildTurret generates a deterministic articulated procedural game turret with a
// multi-node hierarchy: turret_base -> turret_yaw -> turret_pitch -> socket_*.
// Local pivot origins sit on the exact yaw and pitch rotation axes, and YawDeg / PitchDeg
// are applied directly to the turret_yaw and turret_pitch node rotations.
func BuildTurret(spec TurretSpec) (*sceneclothedit1.Scene, TurretStats, error) {
	norm, err := resolveTurretSpec(spec)
	if err != nil {
		return nil, TurretStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var asm turretAssembly

	switch norm.turretType {
	case TurretTypeGunTurret:
		buildTurretGun(&asm, norm.scale, rng)
	case TurretTypeMissilePod:
		buildTurretMissilePod(&asm, norm.scale, rng)
	case TurretTypeRadarDish:
		buildTurretRadarDish(&asm, norm.scale, rng)
	case TurretTypeShieldGenerator:
		buildTurretShieldGenerator(&asm, norm.scale, rng)
	case TurretTypeLaserPylon:
		buildTurretLaserPylon(&asm, norm.scale, rng)
	case TurretTypeFlakCannon:
		buildTurretFlakCannon(&asm, norm.scale, rng)
	}

	// Parse theme colors into linear PBR Vec4 values.
	armorCol, err := scenescatter.ParseCurveColor(norm.palette.armorHex)
	if err != nil {
		return nil, TurretStats{}, err
	}
	accentCol, err := scenescatter.ParseCurveColor(norm.palette.accentHex)
	if err != nil {
		return nil, TurretStats{}, err
	}
	metalCol, err := scenescatter.ParseCurveColor(norm.palette.metalHex)
	if err != nil {
		return nil, TurretStats{}, err
	}
	baseCol, err := scenescatter.ParseCurveColor(norm.palette.baseHex)
	if err != nil {
		return nil, TurretStats{}, err
	}
	emissiveCol, err := scenescatter.ParseCurveColor(norm.palette.emissiveHex)
	if err != nil {
		return nil, TurretStats{}, err
	}

	type matDef struct {
		id   uint32
		name string
		mat  scenemodel.Material
	}
	matDefs := []matDef{
		{
			id: 1, name: "armor",
			mat: scenemodel.Material{
				Name:      "armor",
				BaseColor: armorCol,
				Roughness: norm.palette.armorRough,
				Metallic:  norm.palette.armorMetal,
			},
		},
		{
			id: 2, name: "accent",
			mat: scenemodel.Material{
				Name:      "accent",
				BaseColor: accentCol,
				Roughness: norm.palette.accentRough,
				Metallic:  norm.palette.accentMetal,
				// The reflector of a radar dish is an open sheet, seen from the front.
				DoubleSided: norm.turretType == TurretTypeRadarDish,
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
			id: 4, name: "base",
			mat: scenemodel.Material{
				Name:      "base",
				BaseColor: baseCol,
				Roughness: norm.palette.baseRough,
				Metallic:  norm.palette.baseMetal,
			},
		},
		{
			id: 5, name: "emissive",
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
	}

	// Build hierarchical scene3d nodes with exact pivot transforms.
	layerRoot := scene3d.NewNode("main")
	baseNode := scene3d.NewNode("turret_base")
	yawNode := scene3d.NewNode("turret_yaw")
	pitchNode := scene3d.NewNode("turret_pitch")

	if err := layerRoot.AddChild(baseNode); err != nil {
		return nil, TurretStats{}, err
	}
	if err := baseNode.AddChild(yawNode); err != nil {
		return nil, TurretStats{}, err
	}
	if err := yawNode.AddChild(pitchNode); err != nil {
		return nil, TurretStats{}, err
	}

	yawRad := float32(norm.yawDeg * math.Pi / 180.0)
	// Positive pitch elevates the +Z barrel upward toward +Y, which is a negative right-handed rotation around +X.
	pitchRad := float32(-norm.pitchDeg * math.Pi / 180.0)

	yawNode.SetPosition(math3d.Vec3{
		X: float32(asm.yawPivot[0]),
		Y: float32(asm.yawPivot[1]),
		Z: float32(asm.yawPivot[2]),
	})
	if norm.yawDeg != 0 {
		yawNode.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, yawRad))
	}

	pitchNode.SetPosition(math3d.Vec3{
		X: float32(asm.pitchOffset[0]),
		Y: float32(asm.pitchOffset[1]),
		Z: float32(asm.pitchOffset[2]),
	})
	if norm.pitchDeg != 0 {
		pitchNode.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, pitchRad))
	}

	socketNodes := make([]*scene3d.Node, 0, len(asm.sockets))
	objects := map[string]*scene3d.Node{
		"turret_base":  baseNode,
		"turret_yaw":   yawNode,
		"turret_pitch": pitchNode,
	}
	for _, sd := range asm.sockets {
		sn := scene3d.NewNode(sd.name)
		sn.SetPosition(math3d.Vec3{
			X: float32(sd.localPos[0]),
			Y: float32(sd.localPos[1]),
			Z: float32(sd.localPos[2]),
		})
		if err := pitchNode.AddChild(sn); err != nil {
			return nil, TurretStats{}, err
		}
		socketNodes = append(socketNodes, sn)
		objects[sd.name] = sn
	}

	type nodeBuild struct {
		name     string
		parent   string
		node     *scene3d.Node
		builders *turretPartBuilders
	}
	nodeBuilds := []nodeBuild{
		{name: "turret_base", parent: "", node: baseNode, builders: &asm.base},
		{name: "turret_yaw", parent: "turret_base", node: yawNode, builders: &asm.yaw},
		{name: "turret_pitch", parent: "turret_yaw", node: pitchNode, builders: &asm.pitch},
	}

	var (
		drawables   []*scenemodel.Drawable
		matNames    = make(map[uint32]string)
		usedMatSet  = make(map[uint32]bool)
		nextMeshID  = uint32(1)
		totalVerts  int
		totalTris   int
		hasTangents = true
		nodeInfos   []TurretNodeInfo
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, nb := range nodeBuilds {
		slots := []*sceneprop.VehicleMeshBuilder{
			&nb.builders.armor,
			&nb.builders.accent,
			&nb.builders.metal,
			&nb.builders.baseMat,
			&nb.builders.emissive,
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
				return nil, TurretStats{}, fmt.Errorf("scene: turret %s %s/%s tangents: %w", norm.turretType, nb.name, md.name, err)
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
			return nil, TurretStats{}, fmt.Errorf("scene: turret %s node %s produced no geometry", norm.turretType, nb.name)
		}

		drawables = append(drawables, &scenemodel.Drawable{
			Node:   nb.node,
			Object: nb.name,
			Parts:  parts,
		})

		wt := nb.node.WorldTransform()
		info := TurretNodeInfo{
			Name:          nb.name,
			Parent:        nb.parent,
			Kind:          "mesh",
			LocalPosition: vec3ToArray64(nb.node.Local.Pos),
			WorldPosition: vec3ToArray64(wt.Pos),
			Triangles:     nodeTris,
		}
		if nb.node.Local.Rot != math3d.QuatIdentity() {
			q := nb.node.Local.Rot
			info.LocalRotation = [4]float64{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
		}
		nodeInfos = append(nodeInfos, info)
	}

	usedMats := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if usedMatSet[md.id] {
			usedMats = append(usedMats, md.name)
		}
	}

	socketInfos := make([]TurretSocketInfo, 0, len(socketNodes))
	for _, sn := range socketNodes {
		wt := sn.WorldTransform()
		si := TurretSocketInfo{
			Name:          sn.Name,
			Parent:        "turret_pitch",
			LocalPosition: vec3ToArray64(sn.Local.Pos),
			WorldPosition: vec3ToArray64(wt.Pos),
		}
		socketInfos = append(socketInfos, si)
		nodeInfos = append(nodeInfos, TurretNodeInfo{
			Name:          sn.Name,
			Parent:        "turret_pitch",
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

	fileStem := "turret_" + strings.ReplaceAll(norm.turretType, "-", "_")
	sc := &sceneclothedit1.Scene{
		Path:          fileStem + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	pitchWorld := pitchNode.WorldTransform().Pos
	yawWorld := yawNode.WorldTransform().Pos
	stats := TurretStats{
		Type:        norm.turretType,
		Theme:       norm.theme,
		YawDeg:      norm.yawDeg,
		PitchDeg:    norm.pitchDeg,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
		YawPivot:    vec3ToArray64(yawWorld),
		PitchPivot:  vec3ToArray64(pitchWorld),
		Nodes:       nodeInfos,
		Sockets:     socketInfos,
	}
	return sc, stats, nil
}

// ExportTurretGLB exports a turret Scene to binary glTF 2.0 (.glb), preserving the full
// articulated node hierarchy (turret_base -> turret_yaw -> turret_pitch) and attaching
// all empty muzzle/VFX socket nodes under their parent nodes.
func ExportTurretGLB(sc *sceneclothedit1.Scene, stats TurretStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil turret scene")
	}
	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, report, err
	}
	if len(stats.Sockets) == 0 {
		return glb, report, nil
	}

	patched, added, err := injectTurretSocketNodes(glb, stats.Sockets)
	if err != nil {
		return nil, report, err
	}
	report.Nodes += added
	return patched, report, nil
}

// injectTurretSocketNodes appends empty glTF socket nodes to the exported GLB under
// their respective parent nodes without disturbing any binary buffer views or accessors.
func injectTurretSocketNodes(glb []byte, sockets []TurretSocketInfo) ([]byte, int, error) {
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: unpack turret glb: %w", err)
	}
	nodesRaw, ok := rawDoc["nodes"]
	if !ok {
		return nil, 0, fmt.Errorf("scene: turret glb missing nodes array")
	}
	var nodes []map[string]any
	if err := json.Unmarshal(nodesRaw, &nodes); err != nil {
		return nil, 0, fmt.Errorf("scene: decode turret glb nodes: %w", err)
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
			return nil, 0, fmt.Errorf("scene: turret socket %q parent node %q not found in glb", s.Name, s.Parent)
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
		return nil, 0, fmt.Errorf("scene: encode turret glb nodes: %w", err)
	}
	rawDoc["nodes"] = encodedNodes
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode turret glb json: %w", err)
	}
	return scenecore1.PackGLB(jb, bin), added, nil
}

func roundTurretCoord(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func vec3ToArray64(v math3d.Vec3) [3]float64 {
	return [3]float64{
		roundTurretCoord(float64(v.X)),
		roundTurretCoord(float64(v.Y)),
		roundTurretCoord(float64(v.Z)),
	}
}

// buildTurretGun constructs an armored dual-autocannon defense turret:
//   - turret_base: octagonal armored pedestal + 3 tripod outrigger legs + hydraulic bearing ring
//   - turret_yaw: sloped armored turret housing + side trunnion cheeks + rear bustle + optic strip
//   - turret_pitch: twin autocannon barrels + perforated cooling jackets + muzzle brakes + ammo drums
func buildTurretGun(asm *turretAssembly, s float64, rng *sceneprop.PropRNG) {
	barrelLen := rng.RangeF(1.18, 1.38) * s
	barrelSep := 0.22 * s
	yawY := 0.62 * s

	// --- turret_base (Y = 0 at ground) ---
	b := &asm.base
	// Grounded octagonal pedestal core.
	b.baseMat.AddCylinder(0, 0, 0, 0.14*s, 0.56*s, 8)
	b.armor.AddCylinderAxis([3]float64{0, 0.12 * s, 0}, [3]float64{0, 0.54 * s, 0}, 0.44*s, 0.34*s, 8, true, true)
	// Bearing race collar at yaw pivot.
	b.metal.AddCylinder(0, 0, 0.52*s, yawY, 0.36*s, 16)
	b.accent.AddTorus([3]float64{0, 0.54 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.37*s, 0.025*s, 16, 6)

	// 3 symmetric tripod outrigger legs (one aft along -Z, two forward-flanking at ±60 deg).
	legAngles := []float64{-math.Pi / 2, math.Pi/2 - math.Pi/3, math.Pi/2 + math.Pi/3}
	for _, ang := range legAngles {
		dx, dz := math.Cos(ang), math.Sin(ang)
		footX, footZ := dx*0.92*s, dz*0.92*s
		// Anchor footpad flush on Y = 0.
		b.baseMat.AddCylinder(footX, footZ, 0, 0.08*s, 0.18*s, 8)
		b.metal.AddCylinder(footX, footZ, 0.07*s, 0.12*s, 0.11*s, 8)
		// Angled upper strut and lower hydraulic stabilizer.
		b.armor.AddCylinderAxis(
			[3]float64{dx * 0.30 * s, 0.46 * s, dz * 0.30 * s},
			[3]float64{footX, 0.10 * s, footZ},
			0.085*s, 0.065*s, 8, true, true,
		)
		b.metal.AddCylinderAxis(
			[3]float64{dx * 0.36 * s, 0.18 * s, dz * 0.36 * s},
			[3]float64{dx * 0.78 * s, 0.09 * s, dz * 0.78 * s},
			0.032*s, 0.028*s, 8, true, true,
		)
	}

	// --- turret_yaw (local origin at yaw pivot) ---
	asm.yawPivot = [3]float64{0, yawY, 0}
	y := &asm.yaw
	// Turntable collar.
	y.metal.AddCylinder(0, 0, 0, 0.10*s, 0.35*s, 16)
	// Faceted armored housing (lofted along Z).
	housingRing := func(z, halfW, botY, midY, topY float64) [][3]float64 {
		return [][3]float64{
			{0, topY, z},
			{halfW * 0.72, topY - 0.04*s, z},
			{halfW, midY, z},
			{halfW * 0.85, botY, z},
			{-halfW * 0.85, botY, z},
			{-halfW, midY, z},
			{-halfW * 0.72, topY - 0.04*s, z},
		}
	}
	y.armor.AddLoftClosed([][][3]float64{
		housingRing(-0.56*s, 0.34*s, 0.12*s, 0.30*s, 0.46*s),
		housingRing(-0.22*s, 0.44*s, 0.08*s, 0.30*s, 0.54*s),
		housingRing(0.24*s, 0.42*s, 0.08*s, 0.30*s, 0.50*s),
		housingRing(0.42*s, 0.28*s, 0.14*s, 0.28*s, 0.38*s),
	}, true, true)
	// Side trunnion cheeks supporting the pitch axis.
	y.accent.AddMirroredBox(0.36*s, 0.46*s, 0.14*s, 0.46*s, -0.14*s, 0.24*s)
	// Dorsal optical sensor blister & glowing target-lock bar.
	y.metal.AddBox(-0.14*s, 0.14*s, 0.52*s, 0.62*s, -0.18*s, 0.16*s)
	y.emissive.AddBox(-0.10*s, 0.10*s, 0.54*s, 0.60*s, 0.15*s, 0.19*s)
	// Rear counterweight radiator grille.
	y.metal.AddBox(-0.24*s, 0.24*s, 0.18*s, 0.40*s, -0.60*s, -0.52*s)

	// --- turret_pitch (local origin at trunnion pitch axis) ---
	asm.pitchOffset = [3]float64{0, 0.34 * s, 0.08 * s}
	p := &asm.pitch
	// Central armored mantlet & breech block.
	p.armor.AddBox(-0.34*s, 0.34*s, -0.16*s, 0.16*s, -0.26*s, 0.26*s)
	p.metal.AddCylinderAxis([3]float64{-0.48 * s, 0, 0}, [3]float64{0.48 * s, 0, 0}, 0.06*s, 0.06*s, 12, true, true)

	// Side-mounted cylindrical ammo drums (mirrored).
	p.accent.AddMirroredCylinderAxis([3]float64{0.35 * s, -0.02 * s, -0.16 * s}, [3]float64{0.52 * s, -0.02 * s, -0.16 * s}, 0.15*s, 0.15*s, 14, true, true)
	p.metal.AddMirroredCylinderAxis([3]float64{0.51 * s, -0.02 * s, -0.16 * s}, [3]float64{0.55 * s, -0.02 * s, -0.16 * s}, 0.08*s, 0.08*s, 10, true, true)

	// Twin autocannon barrels along +Z.
	barrelStart := 0.22 * s
	jacketEnd := barrelStart + barrelLen*0.48
	muzzleStart := barrelStart + barrelLen*0.86
	muzzleTip := barrelStart + barrelLen
	// Heavy outer cooling jacket + inner barrel + flared muzzle brake.
	p.armor.AddMirroredCylinderAxis([3]float64{barrelSep, 0, barrelStart}, [3]float64{barrelSep, 0, jacketEnd}, 0.072*s, 0.068*s, 12, true, true)
	p.metal.AddMirroredCylinderAxis([3]float64{barrelSep, 0, jacketEnd - 0.02*s}, [3]float64{barrelSep, 0, muzzleStart}, 0.044*s, 0.040*s, 12, true, true)
	p.accent.AddMirroredCylinderAxis([3]float64{barrelSep, 0, muzzleStart}, [3]float64{barrelSep, 0, muzzleTip}, 0.056*s, 0.062*s, 12, true, true)
	// Under-barrel recoil dampers.
	p.metal.AddMirroredCylinderAxis([3]float64{barrelSep, -0.09 * s, barrelStart}, [3]float64{barrelSep, -0.09 * s, jacketEnd * 0.85}, 0.026*s, 0.024*s, 8, true, true)
	// Glowing thermal rail strips on top of breech.
	p.emissive.AddMirroredBox(barrelSep-0.02*s, barrelSep+0.02*s, 0.14*s, 0.175*s, -0.10*s, 0.22*s)

	asm.sockets = []turretSocketDef{
		{name: "socket_muzzle_l", localPos: [3]float64{-barrelSep, 0, muzzleTip}},
		{name: "socket_muzzle_r", localPos: [3]float64{barrelSep, 0, muzzleTip}},
	}
}

// buildTurretMissilePod constructs a heavy armored SAM/ATGM missile launcher:
//   - turret_base: heavy reinforced octagonal base + 4 corner gusset stabilizer pads
//   - turret_yaw: armored rotary pedestal + dual elevation yoke arms + electronics box
//   - turret_pitch: armored rectangular launch rack with recessed missile tubes + targeting sensor
func buildTurretMissilePod(asm *turretAssembly, s float64, rng *sceneprop.PropRNG) {
	cols := 3
	if rng.Intn(2) == 1 {
		cols = 4
	}
	const rows = 2
	yawY := 0.52 * s

	// --- turret_base ---
	b := &asm.base
	b.baseMat.AddBox(-0.68*s, 0.68*s, 0, 0.14*s, -0.68*s, 0.68*s)
	b.armor.AddCylinderAxis([3]float64{0, 0.12 * s, 0}, [3]float64{0, 0.44 * s, 0}, 0.56*s, 0.46*s, 8, true, true)
	b.metal.AddCylinder(0, 0, 0.42*s, yawY, 0.44*s, 16)
	// 4 corner stabilizer pads flush on Y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.accent.AddBox(sx*0.56*s-0.14*s, sx*0.56*s+0.14*s, 0, 0.18*s, sz*0.56*s-0.14*s, sz*0.56*s+0.14*s)
			b.metal.AddCylinderAxis(
				[3]float64{sx * 0.34 * s, 0.40 * s, sz * 0.34 * s},
				[3]float64{sx * 0.58 * s, 0.14 * s, sz * 0.58 * s},
				0.048*s, 0.048*s, 8, true, true,
			)
		}
	}

	// --- turret_yaw ---
	asm.yawPivot = [3]float64{0, yawY, 0}
	y := &asm.yaw
	y.metal.AddCylinder(0, 0, 0, 0.12*s, 0.44*s, 16)
	y.armor.AddBox(-0.40*s, 0.40*s, 0.10*s, 0.28*s, -0.44*s, 0.38*s)
	// Dual elevation yoke arms flanking the launch pod.
	yokeX := (float64(cols)*0.115 + 0.12) * s
	y.armor.AddMirroredBox(yokeX, yokeX+0.12*s, 0.16*s, 0.68*s, -0.18*s, 0.18*s)
	y.accent.AddMirroredBox(yokeX+0.02*s, yokeX+0.14*s, 0.44*s, 0.64*s, -0.12*s, 0.12*s)
	// Rear avionics & fire-control cabinet.
	y.accent.AddBox(-0.28*s, 0.28*s, 0.22*s, 0.50*s, -0.52*s, -0.34*s)
	y.emissive.AddBox(-0.12*s, 0.12*s, 0.40*s, 0.45*s, -0.54*s, -0.50*s)

	// --- turret_pitch ---
	asm.pitchOffset = [3]float64{0, 0.56 * s, 0}
	p := &asm.pitch
	podHalfW := (float64(cols)*0.115 + 0.06) * s
	podHalfH := 0.28 * s
	podBackZ := -0.48 * s
	podFrontZ := 0.50 * s

	// Outer armored launch pod chassis (built with recessed front face so tubes sit cleanly).
	p.armor.AddBox(-podHalfW, podHalfW, -podHalfH, podHalfH, podBackZ, podFrontZ-0.08*s)
	// Front armored bezel frame (top, bottom, left, right rails) forming the recessed launch bay.
	frameT := 0.055 * s
	p.accent.AddBox(-podHalfW, podHalfW, podHalfH-frameT, podHalfH+0.02*s, podFrontZ-0.10*s, podFrontZ)
	p.accent.AddBox(-podHalfW, podHalfW, -podHalfH-0.02*s, -podHalfH+frameT, podFrontZ-0.10*s, podFrontZ)
	p.accent.AddMirroredBox(podHalfW-frameT, podHalfW+0.02*s, -podHalfH, podHalfH, podFrontZ-0.10*s, podFrontZ)
	// Rear blast deflector louver plates.
	p.metal.AddBox(-podHalfW*0.86, podHalfW*0.86, -podHalfH*0.76, podHalfH*0.76, podBackZ-0.06*s, podBackZ)
	// Trunnion axle.
	p.metal.AddCylinderAxis([3]float64{-(podHalfW + 0.14*s), 0, 0}, [3]float64{podHalfW + 0.14*s, 0, 0}, 0.055*s, 0.055*s, 12, true, true)

	// Recessed missile tubes + visible warhead nosecones inside.
	tubeR := 0.072 * s
	pitchX := 0.21 * s
	pitchY := 0.21 * s
	for r := range rows {
		ty := (float64(r) - 0.5*float64(rows-1)) * pitchY
		for c := range cols {
			tx := (float64(c) - 0.5*float64(cols-1)) * pitchX
			// Outer launch tube rim protruding slightly into bezel.
			p.metal.AddCylinderAxis([3]float64{tx, ty, podFrontZ - 0.14*s}, [3]float64{tx, ty, podFrontZ - 0.01*s}, tubeR, tubeR, 12, true, true)
			// Missile warhead nosecone seated inside tube.
			p.accent.AddCylinderAxis([3]float64{tx, ty, podFrontZ - 0.10*s}, [3]float64{tx, ty, podFrontZ - 0.02*s}, tubeR*0.64, 0.008*s, 10, true, true)
		}
	}

	// Side-mounted electro-optical targeting sensor pod (symmetric twin pods on top shoulders).
	p.metal.AddMirroredBox(podHalfW*0.42, podHalfW*0.78, podHalfH, podHalfH+0.14*s, -0.08*s, 0.34*s)
	p.emissive.AddMirroredCylinderAxis(
		[3]float64{podHalfW * 0.60, podHalfH + 0.07*s, 0.32 * s},
		[3]float64{podHalfW * 0.60, podHalfH + 0.07*s, 0.37 * s},
		0.042*s, 0.036*s, 12, true, true,
	)

	asm.sockets = []turretSocketDef{
		{name: "socket_muzzle", localPos: [3]float64{0, 0, podFrontZ}},
	}
}

// buildTurretRadarDish constructs an articulated military/comms parabolic radar emplacement:
//   - turret_base: tapered 4-leg steel lattice tower with X-bracing + upper platform
//   - turret_yaw: rotating azimuth turntable + U-yoke arms + transceiver box
//   - turret_pitch: tilting parabolic dish reflector + rear structural ribs + tripod feed horn
func buildTurretRadarDish(asm *turretAssembly, s float64, rng *sceneprop.PropRNG) {
	dishR := rng.RangeF(0.76, 0.90) * s
	towerH := 1.45 * s

	// --- turret_base (lattice tower) ---
	b := &asm.base
	botHalf := 0.56 * s
	topHalf := 0.28 * s
	// Grounded concrete/steel footing pads at 4 corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.baseMat.AddBox(sx*botHalf-0.12*s, sx*botHalf+0.12*s, 0, 0.12*s, sz*botHalf-0.12*s, sz*botHalf+0.12*s)
			// Tapered corner leg strut.
			b.metal.AddCylinderAxis(
				[3]float64{sx * botHalf, 0.08 * s, sz * botHalf},
				[3]float64{sx * topHalf, towerH - 0.10*s, sz * topHalf},
				0.042*s, 0.036*s, 8, true, true,
			)
		}
	}
	// 3 horizontal bays with diagonal X-bracing on all 4 faces.
	const bays = 3
	for bi := range bays {
		t0 := float64(bi) / float64(bays)
		t1 := float64(bi+1) / float64(bays)
		y0 := 0.12*s + t0*(towerH-0.24*s)
		y1 := 0.12*s + t1*(towerH-0.24*s)
		h0 := botHalf + t0*(topHalf-botHalf)
		h1 := botHalf + t1*(topHalf-botHalf)
		corners0 := [4][3]float64{{-h0, y0, -h0}, {h0, y0, -h0}, {h0, y0, h0}, {-h0, y0, h0}}
		corners1 := [4][3]float64{{-h1, y1, -h1}, {h1, y1, -h1}, {h1, y1, h1}, {-h1, y1, h1}}
		for fi := range 4 {
			fj := (fi + 1) % 4
			// Horizontal girt and X-diagonals.
			b.metal.AddCylinderAxis(corners1[fi], corners1[fj], 0.022*s, 0.022*s, 6, true, true)
			b.accent.AddCylinderAxis(corners0[fi], corners1[fj], 0.018*s, 0.018*s, 6, true, true)
			b.accent.AddCylinderAxis(corners0[fj], corners1[fi], 0.018*s, 0.018*s, 6, true, true)
		}
	}
	// Upper equipment deck & rotary azimuth bearing.
	b.armor.AddBox(-topHalf-0.08*s, topHalf+0.08*s, towerH-0.12*s, towerH-0.04*s, -topHalf-0.08*s, topHalf+0.08*s)
	b.metal.AddCylinder(0, 0, towerH-0.04*s, towerH, 0.24*s, 16)

	// --- turret_yaw ---
	asm.yawPivot = [3]float64{0, towerH, 0}
	y := &asm.yaw
	y.metal.AddCylinder(0, 0, 0, 0.10*s, 0.25*s, 16)
	y.armor.AddBox(-0.30*s, 0.30*s, 0.08*s, 0.20*s, -0.24*s, 0.22*s)
	// Twin U-yoke arms rising to elevation trunnions.
	y.armor.AddMirroredBox(0.24*s, 0.34*s, 0.16*s, 0.52*s, -0.10*s, 0.10*s)
	y.accent.AddBox(-0.22*s, 0.22*s, 0.12*s, 0.34*s, -0.36*s, -0.20*s)
	y.emissive.AddCylinder(0, -0.28*s, 0.34*s, 0.42*s, 0.036*s, 10)

	// --- turret_pitch (tilting parabolic dish facing +Z) ---
	asm.pitchOffset = [3]float64{0, 0.42 * s, 0}
	p := &asm.pitch
	// Central mounting hub & elevation axle.
	p.metal.AddCylinderAxis([3]float64{-0.36 * s, 0, 0}, [3]float64{0.36 * s, 0, 0}, 0.042*s, 0.042*s, 12, true, true)
	p.armor.AddCylinderAxis([3]float64{0, 0, -0.14 * s}, [3]float64{0, 0, 0.08 * s}, 0.22*s, 0.18*s, 14, true, true)

	// Parabolic dish shell built from concentric annular lofted rings along +Z.
	const radialSteps = 6
	const angSegs = 20
	dishDepth := 0.28 * s
	dishThick := 0.032 * s
	dishBaseZ := 0.04 * s

	// Build concentric ring pairs (front concave face + rear convex shell).
	for ri := range radialSteps {
		f0 := float64(ri) / float64(radialSteps)
		f1 := float64(ri+1) / float64(radialSteps)
		r0 := 0.08*s + f0*(dishR-0.08*s)
		r1 := 0.08*s + f1*(dishR-0.08*s)
		z0 := dishBaseZ + dishDepth*f0*f0
		z1 := dishBaseZ + dishDepth*f1*f1

		// Thickened frustum slice for each annular ring.
		p.armor.AddCylinderAxis([3]float64{0, 0, z0 - dishThick}, [3]float64{0, 0, z1 - dishThick}, r0, r1, angSegs, ri == 0, false)
		p.accent.AddCylinderAxis([3]float64{0, 0, z0}, [3]float64{0, 0, z1}, r0, r1, angSegs, ri == 0, false)
	}
	// Outer reinforcing rim torus around the dish perimeter.
	rimZ := dishBaseZ + dishDepth
	p.metal.AddTorus([3]float64{0, 0, rimZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, dishR, 0.028*s, angSegs, 8)

	// 4 rear structural stiffening ribs.
	for ri := range 4 {
		ang := float64(ri) * math.Pi / 2.0
		rx, ry := math.Cos(ang), math.Sin(ang)
		p.metal.AddCylinderAxis(
			[3]float64{rx * 0.14 * s, ry * 0.14 * s, dishBaseZ - 0.06*s},
			[3]float64{rx * dishR * 0.94, ry * dishR * 0.94, rimZ - 0.04*s},
			0.024*s, 0.018*s, 6, true, true,
		)
	}

	// Central feed horn + 3 tripod feed struts converging at focal point along +Z.
	feedZ := dishBaseZ + dishDepth + 0.42*s
	p.metal.AddCylinderAxis([3]float64{0, 0, feedZ - 0.14*s}, [3]float64{0, 0, feedZ}, 0.075*s, 0.045*s, 12, true, true)
	p.emissive.AddUVSphere([3]float64{0, 0, feedZ + 0.02*s}, 0.048*s, 0.048*s, 0.048*s, 8, 12)
	for si := range 3 {
		ang := math.Pi/2 + 2.0*math.Pi*float64(si)/3.0
		sr := dishR * 0.72
		sz := dishBaseZ + dishDepth*0.72*0.72
		p.metal.AddCylinderAxis(
			[3]float64{sr * math.Cos(ang), sr * math.Sin(ang), sz},
			[3]float64{0, 0, feedZ - 0.08*s},
			0.018*s, 0.016*s, 6, true, true,
		)
	}

	asm.sockets = []turretSocketDef{
		{name: "socket_muzzle", localPos: [3]float64{0, 0, feedZ + 0.06*s}},
	}
}

// buildTurretShieldGenerator constructs a sci-fi/industrial energy shield emitter:
//   - turret_base: hexagonal stepped industrial plinth + 6 radial buttresses + magnetic collar
//   - turret_yaw: rotating emitter stator + 3 or 4 angled energy pylons with glowing coils
//   - turret_pitch: gimballed upper emitter crown with dual gyro rings + glowing plasma core
func buildTurretShieldGenerator(asm *turretAssembly, s float64, rng *sceneprop.PropRNG) {
	pylonCount := 3
	if rng.Intn(2) == 1 {
		pylonCount = 4
	}
	yawY := 0.58 * s

	// --- turret_base ---
	b := &asm.base
	// Stepped hexagonal industrial plinth grounded at Y = 0.
	b.baseMat.AddCylinder(0, 0, 0, 0.18*s, 0.88*s, 6)
	b.armor.AddCylinderAxis([3]float64{0, 0.16 * s, 0}, [3]float64{0, 0.48 * s, 0}, 0.74*s, 0.54*s, 6, true, true)
	b.metal.AddCylinder(0, 0, 0.46*s, yawY, 0.44*s, 18)
	b.emissive.AddTorus([3]float64{0, 0.50 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.46*s, 0.024*s, 18, 6)

	// 6 radial conduit buttresses.
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		b.accent.AddCylinderAxis(
			[3]float64{dx * 0.46 * s, 0.42 * s, dz * 0.46 * s},
			[3]float64{dx * 0.82 * s, 0.12 * s, dz * 0.82 * s},
			0.075*s, 0.090*s, 6, true, true,
		)
	}

	// --- turret_yaw (rotating emitter stator + energy pylons) ---
	asm.yawPivot = [3]float64{0, yawY, 0}
	y := &asm.yaw
	y.metal.AddCylinder(0, 0, 0, 0.16*s, 0.42*s, 16)
	y.armor.AddCylinderAxis([3]float64{0, 0.14 * s, 0}, [3]float64{0, 0.62 * s, 0}, 0.34*s, 0.24*s, 12, true, true)
	// Angled radial energy pylons surrounding the upper core.
	for i := range pylonCount {
		ang := 2.0 * math.Pi * float64(i) / float64(pylonCount)
		// Offset angle by pi/2 for 3 pylons or pi/4 for 4 pylons to guarantee X-symmetry!
		if pylonCount == 3 {
			ang += math.Pi / 2.0
		} else {
			ang += math.Pi / 4.0
		}
		dx, dz := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{dx * 0.36 * s, 0.14 * s, dz * 0.36 * s}
		p1 := [3]float64{dx * 0.56 * s, 0.68 * s, dz * 0.56 * s}
		p2 := [3]float64{dx * 0.42 * s, 1.18 * s, dz * 0.42 * s}
		y.armor.AddCylinderAxis(p0, p1, 0.082*s, 0.068*s, 6, true, true)
		y.accent.AddCylinderAxis(p1, p2, 0.064*s, 0.042*s, 6, true, true)
		// Glowing energy coil on the inner face of each pylon.
		y.emissive.AddCylinderAxis(
			[3]float64{dx * 0.46 * s, 0.58 * s, dz * 0.46 * s},
			[3]float64{dx * 0.36 * s, 1.08 * s, dz * 0.36 * s},
			0.026*s, 0.022*s, 8, true, true,
		)
	}

	// --- turret_pitch (gimballed emitter core + gyro rings) ---
	asm.pitchOffset = [3]float64{0, 0.92 * s, 0}
	p := &asm.pitch
	// Dual orthogonal emitter gyro rings.
	p.metal.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.30*s, 0.026*s, 20, 8)
	p.accent.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.24*s, 0.022*s, 20, 8)
	// Central glowing energy core sphere + polar caps.
	p.emissive.AddUVSphere([3]float64{0, 0, 0}, 0.14*s, 0.14*s, 0.14*s, 10, 16)
	p.armor.AddCylinderAxis([3]float64{0, 0.16 * s, 0}, [3]float64{0, 0.30 * s, 0}, 0.08*s, 0.03*s, 8, true, true)
	p.armor.AddCylinderAxis([3]float64{0, -0.16 * s, 0}, [3]float64{0, -0.30 * s, 0}, 0.08*s, 0.03*s, 8, true, true)

	asm.sockets = []turretSocketDef{
		{name: "socket_vfx_core", localPos: [3]float64{0, 0, 0}},
	}
}

// buildTurretLaserPylon constructs a sleek sci-fi obelisk laser defense pylon:
//   - turret_base: tapered sci-fi obelisk pedestal with angled armor fins + power conduits
//   - turret_yaw: rotating sleek gimbal fork + radial heat-sink cooling fins
//   - turret_pitch: gimballed focusing crystal lens assembly + magnetic focusing rings
func buildTurretLaserPylon(asm *turretAssembly, s float64, rng *sceneprop.PropRNG) {
	finCount := 4
	if rng.Intn(2) == 1 {
		finCount = 6
	}
	yawY := 1.28 * s

	// --- turret_base (sleek obelisk) ---
	b := &asm.base
	b.baseMat.AddCylinder(0, 0, 0, 0.14*s, 0.64*s, 6)
	b.armor.AddCylinderAxis([3]float64{0, 0.12 * s, 0}, [3]float64{0, yawY - 0.08*s, 0}, 0.44*s, 0.24*s, 6, true, true)
	b.metal.AddCylinder(0, 0, yawY-0.10*s, yawY, 0.26*s, 16)

	// Symmetric side obelisk fins + glowing vertical energy conduits.
	b.accent.AddMirroredBox(0.24*s, 0.48*s, 0.04*s, 0.66*s, -0.06*s, 0.06*s)
	b.accent.AddBox(-0.06*s, 0.06*s, 0.04*s, 0.66*s, -0.48*s, -0.24*s)
	b.accent.AddBox(-0.06*s, 0.06*s, 0.04*s, 0.66*s, 0.24*s, 0.48*s)
	b.emissive.AddMirroredBox(0.22*s, 0.27*s, 0.20*s, yawY-0.16*s, -0.025*s, 0.025*s)

	// --- turret_yaw (gimbal fork + cooling fins) ---
	asm.yawPivot = [3]float64{0, yawY, 0}
	y := &asm.yaw
	y.metal.AddCylinder(0, 0, 0, 0.12*s, 0.26*s, 16)
	// Sleek split gimbal yoke arms.
	y.armor.AddMirroredCylinderAxis([3]float64{0.18 * s, 0.08 * s, 0}, [3]float64{0.34 * s, 0.42 * s, 0}, 0.068*s, 0.052*s, 8, true, true)
	y.accent.AddMirroredBox(0.28*s, 0.37*s, 0.34*s, 0.50*s, -0.08*s, 0.08*s)
	// Rear heat-sink cooling fins arrayed symmetrically.
	for i := range finCount {
		fy := 0.10*s + float64(i)*0.055*s
		y.metal.AddBox(-0.18*s, 0.18*s, fy, fy+0.022*s, -0.34*s, -0.14*s)
	}

	// --- turret_pitch (gimballed focusing crystal lens assembly) ---
	asm.pitchOffset = [3]float64{0, 0.42 * s, 0}
	p := &asm.pitch
	// Armored lens barrel housing along +Z.
	p.armor.AddCylinderAxis([3]float64{0, 0, -0.28 * s}, [3]float64{0, 0, 0.38 * s}, 0.22*s, 0.18*s, 14, true, true)
	p.metal.AddCylinderAxis([3]float64{-0.36 * s, 0, 0}, [3]float64{0.36 * s, 0, 0}, 0.044*s, 0.044*s, 10, true, true)
	// Focusing magnetic coil rings along the emitter barrel.
	for _, rz := range []float64{0.18 * s, 0.34 * s, 0.48 * s} {
		p.accent.AddTorus([3]float64{0, 0, rz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.19*s, 0.024*s, 16, 6)
	}
	// Glowing faceted focusing crystal protruding at the emitter aperture.
	lensTipZ := 0.62 * s
	p.emissive.AddCylinderAxis([3]float64{0, 0, 0.26 * s}, [3]float64{0, 0, 0.46 * s}, 0.11*s, 0.12*s, 6, true, true)
	p.emissive.AddCylinderAxis([3]float64{0, 0, 0.46 * s}, [3]float64{0, 0, lensTipZ}, 0.12*s, 0.012*s, 6, true, true)
	// 3 focusing emitter prongs flanking the crystal.
	for si := range 3 {
		ang := math.Pi/2 + 2.0*math.Pi*float64(si)/3.0
		px, py := math.Cos(ang)*0.17*s, math.Sin(ang)*0.17*s
		p.metal.AddCylinderAxis(
			[3]float64{px, py, 0.28 * s},
			[3]float64{px * 0.85, py * 0.85, lensTipZ - 0.04*s},
			0.024*s, 0.016*s, 6, true, true,
		)
	}

	asm.sockets = []turretSocketDef{
		{name: "socket_muzzle", localPos: [3]float64{0, 0, lensTipZ + 0.02*s}},
	}
}

// buildTurretFlakCannon constructs a fortified quad-barrel anti-aircraft flak emplacement:
//   - turret_base: fortified concrete/steel bunker ring with sloped parapet + barbette ring
//   - turret_yaw: rotating sloped armored gun shield + carriage + rear ammo rack
//   - turret_pitch: elevating quad flak barrels (2x2) with conical flash hiders + recoil cylinders
func buildTurretFlakCannon(asm *turretAssembly, s float64, rng *sceneprop.PropRNG) {
	barrelLen := rng.RangeF(1.32, 1.52) * s
	yawY := 0.68 * s

	// --- turret_base (fortified bunker ring) ---
	b := &asm.base
	// Outer octagonal fortified concrete bunker parapet grounded at Y = 0.
	b.baseMat.AddCylinderAxis([3]float64{0, 0, 0}, [3]float64{0, 0.56 * s, 0}, 1.06*s, 0.92*s, 8, true, true)
	// Top armored steel parapet rim & central barbette bearing.
	b.metal.AddTorus([3]float64{0, 0.56 * s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.88*s, 0.055*s, 16, 6)
	b.armor.AddCylinder(0, 0, 0.50*s, yawY, 0.54*s, 16)
	// 8 radial steel bunker reinforcement buttresses.
	for i := range 8 {
		ang := float64(i) * math.Pi / 4.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		b.metal.AddCylinderAxis(
			[3]float64{dx * 0.88 * s, 0.50 * s, dz * 0.88 * s},
			[3]float64{dx * 1.08 * s, 0.04 * s, dz * 1.08 * s},
			0.058*s, 0.068*s, 6, true, true,
		)
	}

	// --- turret_yaw (rotating gun shield + carriage) ---
	asm.yawPivot = [3]float64{0, yawY, 0}
	y := &asm.yaw
	// Turntable deck.
	y.metal.AddCylinder(0, 0, 0, 0.10*s, 0.56*s, 16)
	// Carriage side stanchions.
	y.armor.AddMirroredBox(0.32*s, 0.44*s, 0.08*s, 0.54*s, -0.22*s, 0.26*s)
	// Sloped armored frontal gun shield (left & right wings leaving central barrel embrasure).
	y.armor.AddMirroredBox(0.28*s, 0.64*s, 0.10*s, 0.72*s, 0.28*s, 0.36*s)
	y.armor.AddBox(-0.64*s, 0.64*s, 0.10*s, 0.26*s, 0.28*s, 0.36*s)
	// Angled side armor wing plates.
	y.accent.AddMirroredBox(0.56*s, 0.64*s, 0.12*s, 0.68*s, -0.18*s, 0.30*s)
	// Rear ammunition locker & target-tracking rangefinder beacon.
	y.accent.AddBox(-0.34*s, 0.34*s, 0.10*s, 0.42*s, -0.56*s, -0.24*s)
	y.emissive.AddMirroredBox(0.42*s, 0.50*s, 0.62*s, 0.68*s, 0.34*s, 0.38*s)

	// --- turret_pitch (elevating quad flak barrels) ---
	asm.pitchOffset = [3]float64{0, 0.40 * s, 0.14 * s}
	p := &asm.pitch
	// Heavy central armored cradle & breech block.
	p.armor.AddBox(-0.28*s, 0.28*s, -0.22*s, 0.22*s, -0.34*s, 0.28*s)
	p.metal.AddCylinderAxis([3]float64{-0.46 * s, 0, 0}, [3]float64{0.46 * s, 0, 0}, 0.055*s, 0.055*s, 12, true, true)
	// Twin side ammo feed hoppers.
	p.accent.AddMirroredBox(0.26*s, 0.38*s, -0.14*s, 0.14*s, -0.26*s, 0.06*s)

	// Quad barrels arranged in a 2x2 cluster.
	bx := 0.14 * s
	by := 0.11 * s
	bStart := 0.24 * s
	bMid := bStart + barrelLen*0.36
	bCone := bStart + barrelLen*0.88
	bTip := bStart + barrelLen

	quadCoords := []struct {
		name string
		x, y float64
	}{
		{name: "socket_muzzle_tl", x: -bx, y: by},
		{name: "socket_muzzle_tr", x: bx, y: by},
		{name: "socket_muzzle_bl", x: -bx, y: -by},
		{name: "socket_muzzle_br", x: bx, y: -by},
	}
	sockets := make([]turretSocketDef, 0, len(quadCoords))
	for _, qc := range quadCoords {
		// Thick breech sleeve -> tapered flak barrel -> conical flash hider.
		p.armor.AddCylinderAxis([3]float64{qc.x, qc.y, bStart}, [3]float64{qc.x, qc.y, bMid}, 0.052*s, 0.044*s, 10, true, true)
		p.metal.AddCylinderAxis([3]float64{qc.x, qc.y, bMid - 0.02*s}, [3]float64{qc.x, qc.y, bCone}, 0.036*s, 0.028*s, 10, true, true)
		p.accent.AddCylinderAxis([3]float64{qc.x, qc.y, bCone}, [3]float64{qc.x, qc.y, bTip}, 0.028*s, 0.048*s, 10, true, true)
		sockets = append(sockets, turretSocketDef{
			name:     qc.name,
			localPos: [3]float64{qc.x, qc.y, bTip},
		})
	}
	// Glowing elevation indicator strip on breech top.
	p.emissive.AddBox(-0.10*s, 0.10*s, 0.21*s, 0.24*s, -0.18*s, 0.12*s)

	asm.sockets = sockets
}
