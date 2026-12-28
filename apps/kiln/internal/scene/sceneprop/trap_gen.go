package sceneprop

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural dungeon trap and interactive mechanism types.
const (
	TrapTypeSpikeTrap     = "spike-trap"
	TrapTypePendulumAxe   = "pendulum-axe"
	TrapTypePressurePlate = "pressure-plate"
	TrapTypePortcullis    = "portcullis"
	TrapTypeLeverSwitch   = "lever-switch"
	TrapTypeDartWall      = "dart-wall"
	TrapTypeFlameGrate    = "flame-grate"
	TrapTypeSpinningBlade = "spinning-blade"
)

// Supported material themes for procedural dungeon traps.
const (
	TrapThemeDungeon    = "dungeon"
	TrapThemeTemple     = "temple"
	TrapThemeSciFi      = "scifi"
	TrapThemeIndustrial = "industrial"
)

// Default parameters for procedural dungeon trap generation.
const (
	DefaultTrapType  = TrapTypeSpikeTrap
	DefaultTrapTheme = TrapThemeDungeon
	DefaultTrapArmed = 0.5
	DefaultTrapScale = 1.0
	DefaultTrapSeed  = int64(1)
)

// TrapTypes returns all 8 supported trap types in canonical order.
func TrapTypes() []string {
	return []string{
		TrapTypeSpikeTrap,
		TrapTypePendulumAxe,
		TrapTypePressurePlate,
		TrapTypePortcullis,
		TrapTypeLeverSwitch,
		TrapTypeDartWall,
		TrapTypeFlameGrate,
		TrapTypeSpinningBlade,
	}
}

// TrapThemes returns all 4 supported material themes in canonical order.
func TrapThemes() []string {
	return []string{
		TrapThemeDungeon,
		TrapThemeTemple,
		TrapThemeSciFi,
		TrapThemeIndustrial,
	}
}

// TrapSpec configures procedural dungeon trap and interactive mechanism generation.
type TrapSpec struct {
	Type          string  `json:"type"`
	Theme         string  `json:"theme,omitempty"`
	Armed         float64 `json:"armed,omitempty"`
	ArmedExplicit bool    `json:"-"`
	Scale         float64 `json:"scale,omitempty"`
	ScaleExplicit bool    `json:"-"`
	Seed          int64   `json:"seed,omitempty"`
}

// TrapNodeInfo describes one node in the generated glTF trap hierarchy.
type TrapNodeInfo struct {
	Name     string     `json:"name"`
	Parent   string     `json:"parent,omitempty"`
	Role     string     `json:"role"` // "base", "hazard", "trigger", "socket"
	Movable  bool       `json:"movable"`
	Position [3]float64 `json:"position"`
	Rotation [4]float64 `json:"rotation"` // XYZW quaternion
}

// TrapMechanismInfo describes the movable mechanism node's articulation contract for game engines.
type TrapMechanismInfo struct {
	Node    string     `json:"node"`
	Motion  string     `json:"motion"` // "translate" or "rotate"
	Axis    [3]float64 `json:"axis"`
	Pivot   [3]float64 `json:"pivot"`
	Range   [2]float64 `json:"range"` // [valueAtArmed0, valueAtArmed1]
	Units   string     `json:"units"` // "m" or "deg"
	Current float64    `json:"current"`
}

// TrapStats summarizes a generated procedural dungeon trap and its articulated glTF hierarchy.
type TrapStats struct {
	Type        string            `json:"type"`
	Theme       string            `json:"theme"`
	Armed       float64           `json:"armed"`
	Scale       float64           `json:"scale"`
	Seed        int64             `json:"seed"`
	Vertices    int               `json:"vertices"`
	Triangles   int               `json:"triangles"`
	Materials   []string          `json:"materials"`
	Bounds      scenecore4.Box    `json:"bounds"`
	HasTangents bool              `json:"hasTangents"`
	Nodes       []TrapNodeInfo    `json:"nodes"`
	Mechanism   TrapMechanismInfo `json:"mechanism"`
	Sockets     []string          `json:"sockets,omitempty"`
}

type trapThemePalette struct {
	stoneColor      math3d.Vec4
	stoneMetallic   float32
	stoneRoughness  float32
	metalColor      math3d.Vec4
	metalMetallic   float32
	metalRoughness  float32
	bladeColor      math3d.Vec4
	bladeMetallic   float32
	bladeRoughness  float32
	accentColor     math3d.Vec4
	accentMetallic  float32
	accentRoughness float32
	glowColor       math3d.Vec4
	glowStrength    float32
}

type resolvedTrapSpec struct {
	trapType string
	theme    string
	armed    float64
	scale    float64
	seed     int64
	palette  trapThemePalette
}

func resolveTrapThemePalette(theme string) (trapThemePalette, bool) {
	switch theme {
	case TrapThemeDungeon:
		return trapThemePalette{
			stoneColor:      pickupColor("#55524d"),
			stoneMetallic:   0.04,
			stoneRoughness:  0.86,
			metalColor:      pickupColor("#33383f"),
			metalMetallic:   0.86,
			metalRoughness:  0.44,
			bladeColor:      pickupColor("#8c949e"),
			bladeMetallic:   0.94,
			bladeRoughness:  0.24,
			accentColor:     pickupColor("#6e4726"),
			accentMetallic:  0.08,
			accentRoughness: 0.74,
			glowColor:       pickupColor("#ff5a14"),
			glowStrength:    2.6,
		}, true
	case TrapThemeTemple:
		return trapThemePalette{
			stoneColor:      pickupColor("#b8a17a"),
			stoneMetallic:   0.02,
			stoneRoughness:  0.80,
			metalColor:      pickupColor("#b58932"),
			metalMetallic:   0.88,
			metalRoughness:  0.30,
			bladeColor:      pickupColor("#d4b158"),
			bladeMetallic:   0.92,
			bladeRoughness:  0.22,
			accentColor:     pickupColor("#2d4a3e"),
			accentMetallic:  0.22,
			accentRoughness: 0.42,
			glowColor:       pickupColor("#22e5b8"),
			glowStrength:    2.8,
		}, true
	case TrapThemeSciFi:
		return trapThemePalette{
			stoneColor:      pickupColor("#2a323f"),
			stoneMetallic:   0.48,
			stoneRoughness:  0.44,
			metalColor:      pickupColor("#738499"),
			metalMetallic:   0.90,
			metalRoughness:  0.28,
			bladeColor:      pickupColor("#c2d0e0"),
			bladeMetallic:   0.96,
			bladeRoughness:  0.16,
			accentColor:     pickupColor("#d49b24"),
			accentMetallic:  0.55,
			accentRoughness: 0.36,
			glowColor:       pickupColor("#18c8ff"),
			glowStrength:    3.0,
		}, true
	case TrapThemeIndustrial:
		return trapThemePalette{
			stoneColor:      pickupColor("#484b50"),
			stoneMetallic:   0.18,
			stoneRoughness:  0.76,
			metalColor:      pickupColor("#3a4047"),
			metalMetallic:   0.88,
			metalRoughness:  0.38,
			bladeColor:      pickupColor("#a2abb5"),
			bladeMetallic:   0.93,
			bladeRoughness:  0.22,
			accentColor:     pickupColor("#c85222"),
			accentMetallic:  0.32,
			accentRoughness: 0.48,
			glowColor:       pickupColor("#ff3c14"),
			glowStrength:    2.8,
		}, true
	default:
		return trapThemePalette{}, false
	}
}

func resolveTrapSpec(spec TrapSpec) (resolvedTrapSpec, error) {
	trapType := strings.ToLower(strings.TrimSpace(spec.Type))
	if trapType == "" {
		trapType = DefaultTrapType
	}
	validType := false
	for _, t := range TrapTypes() {
		if trapType == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedTrapSpec{}, fmt.Errorf("scene: unsupported trap type %q (want one of: %s)", spec.Type, strings.Join(TrapTypes(), ", "))
	}

	theme := strings.ToLower(strings.TrimSpace(spec.Theme))
	if theme == "" {
		theme = DefaultTrapTheme
	}
	palette, ok := resolveTrapThemePalette(theme)
	if !ok {
		return resolvedTrapSpec{}, fmt.Errorf("scene: unsupported trap theme %q (want one of: %s)", spec.Theme, strings.Join(TrapThemes(), ", "))
	}

	armed := spec.Armed
	if !spec.ArmedExplicit && armed == 0 {
		armed = DefaultTrapArmed
	}
	if math.IsNaN(armed) || math.IsInf(armed, 0) || armed < 0 || armed > 1 {
		return resolvedTrapSpec{}, fmt.Errorf("scene: trap armed must be in [0, 1], got %v", spec.Armed)
	}

	scale := spec.Scale
	if !spec.ScaleExplicit && scale == 0 {
		scale = DefaultTrapScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedTrapSpec{}, fmt.Errorf("scene: trap scale must be positive, got %v", spec.Scale)
	}

	return resolvedTrapSpec{
		trapType: trapType,
		theme:    theme,
		armed:    armed,
		scale:    scale,
		seed:     spec.Seed,
		palette:  palette,
	}, nil
}

// trapPartSet holds per-material builders for one glTF node (either trap_base or a movable node).
type trapPartSet struct {
	stone  pickupMeshBuilder
	metal  pickupMeshBuilder
	blade  pickupMeshBuilder
	accent pickupMeshBuilder
	glow   pickupMeshBuilder
}

type trapMatDef struct {
	name      string
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

func trapMaterialDefs(pal trapThemePalette) [5]trapMatDef {
	return [5]trapMatDef{
		{
			name:      "trap_stone",
			color:     pal.stoneColor,
			metallic:  pal.stoneMetallic,
			roughness: pal.stoneRoughness,
		},
		{
			name:      "trap_metal",
			color:     pal.metalColor,
			metallic:  pal.metalMetallic,
			roughness: pal.metalRoughness,
		},
		{
			name:      "trap_blade",
			color:     pal.bladeColor,
			metallic:  pal.bladeMetallic,
			roughness: pal.bladeRoughness,
		},
		{
			name:      "trap_accent",
			color:     pal.accentColor,
			metallic:  pal.accentMetallic,
			roughness: pal.accentRoughness,
		},
		{
			name:      "trap_glow",
			color:     pal.glowColor,
			metallic:  0.10,
			roughness: 0.25,
			emissive: math3d.Vec3{
				X: pal.glowColor.X * pal.glowStrength,
				Y: pal.glowColor.Y * pal.glowStrength,
				Z: pal.glowColor.Z * pal.glowStrength,
			},
		},
	}
}

func (ps *trapPartSet) builders() [5]*pickupMeshBuilder {
	return [5]*pickupMeshBuilder{&ps.stone, &ps.metal, &ps.blade, &ps.accent, &ps.glow}
}

func trapAddVertCylinder(b *pickupMeshBuilder, base [3]float64, r, h float64, segs int) {
	b.AddCylinder(base[0], base[2], base[1], base[1]+h, r, segs)
}

type trapSocketDef struct {
	name     string
	position [3]float64
}

// BuildTrap generates a procedural multi-node articulated dungeon trap or interactive mechanism.
func BuildTrap(spec TrapSpec) (*sceneclothedit1.Scene, TrapStats, error) {
	norm, err := resolveTrapSpec(spec)
	if err != nil {
		return nil, TrapStats{}, err
	}

	rng := NewPropRNG(norm.seed ^ 0x54524150) // "TRAP"
	s := norm.scale
	armed := norm.armed

	var (
		baseSet     trapPartSet
		movableSet  trapPartSet
		movableName string
		movableRole string
		movablePos  [3]float64
		movableRot  = math3d.QuatIdentity()
		mech        TrapMechanismInfo
		sockets     []trapSocketDef
	)

	switch norm.trapType {
	case TrapTypeSpikeTrap:
		movableName = "trap_hazard"
		movableRole = "hazard"
		y0, y1 := -0.38*s, 0.04*s
		curY := y0 + (y1-y0)*armed
		movablePos = [3]float64{0, curY, 0}
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "translate",
			Axis:    [3]float64{0, 1, 0},
			Pivot:   [3]float64{0, 0, 0},
			Range:   [2]float64{y0, y1},
			Units:   "m",
			Current: curY,
		}
		buildTrapSpikeTrap(&baseSet, &movableSet, s, rng)

	case TrapTypePendulumAxe:
		movableName = "trap_hazard"
		movableRole = "hazard"
		pivotY := 2.65 * s
		deg0, deg1 := -45.0, 45.0
		curDeg := deg0 + (deg1-deg0)*armed
		movablePos = [3]float64{0, pivotY, 0}
		movableRot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(curDeg*math.Pi/180.0))
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "rotate",
			Axis:    [3]float64{0, 0, 1},
			Pivot:   [3]float64{0, pivotY, 0},
			Range:   [2]float64{deg0, deg1},
			Units:   "deg",
			Current: curDeg,
		}
		buildTrapPendulumAxe(&baseSet, &movableSet, s, pivotY, rng)

	case TrapTypePressurePlate:
		movableName = "trap_trigger"
		movableRole = "trigger"
		y0, y1 := 0.07*s, 0.01*s
		curY := y0 + (y1-y0)*armed
		movablePos = [3]float64{0, curY, 0}
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "translate",
			Axis:    [3]float64{0, 1, 0},
			Pivot:   [3]float64{0, 0, 0},
			Range:   [2]float64{y0, y1},
			Units:   "m",
			Current: curY,
		}
		buildTrapPressurePlate(&baseSet, &movableSet, s, rng)

	case TrapTypePortcullis:
		movableName = "trap_hazard"
		movableRole = "hazard"
		y0, y1 := 0.0, 1.65*s
		curY := y0 + (y1-y0)*armed
		movablePos = [3]float64{0, curY, 0}
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "translate",
			Axis:    [3]float64{0, 1, 0},
			Pivot:   [3]float64{0, 0, 0},
			Range:   [2]float64{y0, y1},
			Units:   "m",
			Current: curY,
		}
		buildTrapPortcullis(&baseSet, &movableSet, s, rng)

	case TrapTypeLeverSwitch:
		movableName = "trap_trigger"
		movableRole = "trigger"
		pivotY := 0.24 * s
		deg0, deg1 := -35.0, 35.0
		curDeg := deg0 + (deg1-deg0)*armed
		movablePos = [3]float64{0, pivotY, 0}
		movableRot = math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(curDeg*math.Pi/180.0))
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "rotate",
			Axis:    [3]float64{1, 0, 0},
			Pivot:   [3]float64{0, pivotY, 0},
			Range:   [2]float64{deg0, deg1},
			Units:   "deg",
			Current: curDeg,
		}
		buildTrapLeverSwitch(&baseSet, &movableSet, s, pivotY, rng)

	case TrapTypeDartWall:
		movableName = "trap_hazard"
		movableRole = "hazard"
		z0, z1 := -0.06*s, 0.06*s
		curZ := z0 + (z1-z0)*armed
		movablePos = [3]float64{0, 0, curZ}
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "translate",
			Axis:    [3]float64{0, 0, 1},
			Pivot:   [3]float64{0, 0, 0},
			Range:   [2]float64{z0, z1},
			Units:   "m",
			Current: curZ,
		}
		sockets = append(sockets, trapSocketDef{
			name:     "socket_vfx_dart",
			position: [3]float64{0, 0.90 * s, 0.24 * s},
		})
		buildTrapDartWall(&baseSet, &movableSet, s, rng)

	case TrapTypeFlameGrate:
		movableName = "trap_hazard"
		movableRole = "hazard"
		y0, y1 := 0.01*s, 0.09*s
		curY := y0 + (y1-y0)*armed
		movablePos = [3]float64{0, curY, 0}
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "translate",
			Axis:    [3]float64{0, 1, 0},
			Pivot:   [3]float64{0, 0, 0},
			Range:   [2]float64{y0, y1},
			Units:   "m",
			Current: curY,
		}
		sockets = append(sockets, trapSocketDef{
			name:     "socket_vfx_flame",
			position: [3]float64{0, 0.20 * s, 0},
		})
		buildTrapFlameGrate(&baseSet, &movableSet, s, rng)

	case TrapTypeSpinningBlade:
		movableName = "trap_hazard"
		movableRole = "hazard"
		pivotY := 0.28 * s
		deg0, deg1 := 0.0, 180.0
		curDeg := deg0 + (deg1-deg0)*armed
		movablePos = [3]float64{0, pivotY, 0}
		movableRot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(curDeg*math.Pi/180.0))
		mech = TrapMechanismInfo{
			Node:    movableName,
			Motion:  "rotate",
			Axis:    [3]float64{0, 0, 1},
			Pivot:   [3]float64{0, pivotY, 0},
			Range:   [2]float64{deg0, deg1},
			Units:   "deg",
			Current: curDeg,
		}
		buildTrapSpinningBlade(&baseSet, &movableSet, s, pivotY, rng)
	}

	matDefs := trapMaterialDefs(norm.palette)
	var (
		matNames    = make(map[uint32]string)
		usedMatSet  = make(map[string]bool)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
		nextMeshID uint32 = 1
	)

	// Assign stable material IDs 1..5 so base and movable nodes share materials cleanly.
	buildNodeParts := func(ps *trapPartSet, nodeLabel string, nodePos [3]float64, nodeRot math3d.Quat) ([]scenemodel.Part, error) {
		var parts []scenemodel.Part
		builders := ps.builders()
		for i, b := range builders {
			if len(b.Pos) == 0 || len(b.Idx) == 0 {
				continue
			}
			md := matDefs[i]
			mesh := sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.Pos,
				Normals:   b.Nrm,
				UVs:       b.Uv,
				Indices:   b.Idx,
			})
			if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
				return nil, fmt.Errorf("scene: trap %s %s %s tangents: %w", norm.trapType, nodeLabel, md.name, err)
			}
			if len(mesh.Tangents) != len(mesh.Positions) {
				hasTangents = false
			}
			// Accumulate world-space bounds using the node's current transform.
			for _, p := range mesh.Positions {
				wp := nodeRot.RotateVec3(p)
				wx := float64(wp.X) + nodePos[0]
				wy := float64(wp.Y) + nodePos[1]
				wz := float64(wp.Z) + nodePos[2]
				bounds.Min[0] = min(bounds.Min[0], wx)
				bounds.Min[1] = min(bounds.Min[1], wy)
				bounds.Min[2] = min(bounds.Min[2], wz)
				bounds.Max[0] = max(bounds.Max[0], wx)
				bounds.Max[1] = max(bounds.Max[1], wy)
				bounds.Max[2] = max(bounds.Max[2], wz)
			}
			matID := uint32(i + 1)
			mat := scenemodel.Material{
				Name:      md.name,
				BaseColor: md.color,
				Roughness: md.roughness,
				Metallic:  md.metallic,
				Emissive:  md.emissive,
			}
			parts = append(parts, scenemodel.Part{
				Mesh:       mesh,
				MeshID:     nextMeshID,
				MaterialID: matID,
				Material:   mat,
			})
			nextMeshID++
			matNames[matID] = md.name
			if !usedMatSet[md.name] {
				usedMatSet[md.name] = true
				usedMats = append(usedMats, md.name)
			}
			totalVerts += len(mesh.Positions)
			totalTris += len(mesh.Indices) / 3
		}
		return parts, nil
	}

	baseParts, err := buildNodeParts(&baseSet, "trap_base", [3]float64{0, 0, 0}, math3d.QuatIdentity())
	if err != nil {
		return nil, TrapStats{}, err
	}
	movableParts, err := buildNodeParts(&movableSet, movableName, movablePos, movableRot)
	if err != nil {
		return nil, TrapStats{}, err
	}
	if len(baseParts) == 0 || len(movableParts) == 0 {
		return nil, TrapStats{}, fmt.Errorf("scene: trap %q produced incomplete geometry (base=%d, movable=%d)", norm.trapType, len(baseParts), len(movableParts))
	}

	// Build articulated scene3d node hierarchy: trap_base -> trap_hazard / trap_trigger.
	baseNode := scene3d.NewNode("trap_base")
	movableNode := scene3d.NewNode(movableName)
	movableNode.SetPosition(math3d.Vec3{
		X: float32(movablePos[0]),
		Y: float32(movablePos[1]),
		Z: float32(movablePos[2]),
	})
	movableNode.SetRotation(movableRot)
	if err := baseNode.AddChild(movableNode); err != nil {
		return nil, TrapStats{}, err
	}

	objects := map[string]*scene3d.Node{
		"trap_base": baseNode,
		movableName: movableNode,
	}

	nodeInfos := []TrapNodeInfo{
		{
			Name:     "trap_base",
			Role:     "base",
			Movable:  false,
			Position: [3]float64{0, 0, 0},
			Rotation: [4]float64{0, 0, 0, 1},
		},
		{
			Name:     movableName,
			Parent:   "trap_base",
			Role:     movableRole,
			Movable:  true,
			Position: movablePos,
			Rotation: [4]float64{float64(movableRot.X), float64(movableRot.Y), float64(movableRot.Z), float64(movableRot.W)},
		},
	}

	var socketNames []string
	for _, sk := range sockets {
		skNode := scene3d.NewNode(sk.name)
		skNode.SetPosition(math3d.Vec3{
			X: float32(sk.position[0]),
			Y: float32(sk.position[1]),
			Z: float32(sk.position[2]),
		})
		if err := baseNode.AddChild(skNode); err != nil {
			return nil, TrapStats{}, err
		}
		objects[sk.name] = skNode
		socketNames = append(socketNames, sk.name)
		nodeInfos = append(nodeInfos, TrapNodeInfo{
			Name:     sk.name,
			Parent:   "trap_base",
			Role:     "socket",
			Movable:  false,
			Position: sk.position,
			Rotation: [4]float64{0, 0, 0, 1},
		})
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"trap_base": baseNode},
		Objects: objects,
		Drawables: []*scenemodel.Drawable{
			{
				Node:   baseNode,
				Object: "trap_base",
				Parts:  baseParts,
			},
			{
				Node:   movableNode,
				Object: movableName,
				Parts:  movableParts,
			},
		},
		Meshes:    len(baseParts) + len(movableParts),
		Materials: len(usedMats),
	}

	fileSlug := "trap_" + strings.ReplaceAll(norm.trapType, "-", "_")
	sc := &sceneclothedit1.Scene{
		Path:          fileSlug + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := TrapStats{
		Type:        norm.trapType,
		Theme:       norm.theme,
		Armed:       norm.armed,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
		Nodes:       nodeInfos,
		Mechanism:   mech,
		Sockets:     socketNames,
	}
	return sc, stats, nil
}

// ExportTrapGLB exports a built trap scene to GLB and ensures empty socket nodes (such as
// socket_vfx_flame or socket_vfx_dart) are preserved as children of trap_base in the glTF hierarchy.
func ExportTrapGLB(sc *sceneclothedit1.Scene, stats TrapStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil trap scene")
	}
	glbBytes, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, report, err
	}

	var emptySockets []TrapNodeInfo
	for _, n := range stats.Nodes {
		if n.Role == "socket" {
			emptySockets = append(emptySockets, n)
		}
	}
	if len(emptySockets) == 0 {
		return glbBytes, report, nil
	}

	patched, err := injectTrapSocketNodes(glbBytes, emptySockets)
	if err != nil {
		return nil, report, err
	}
	return patched, report, nil
}

// injectTrapSocketNodes appends empty socket nodes as children of trap_base in a GLB document.
func injectTrapSocketNodes(glb []byte, sockets []TrapNodeInfo) ([]byte, error) {
	doc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, err
	}
	var nodes []map[string]any
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, err
		}
	}
	baseIdx := -1
	for i, n := range nodes {
		if name, _ := n["name"].(string); name == "trap_base" {
			baseIdx = i
			break
		}
	}
	if baseIdx < 0 {
		return nil, fmt.Errorf("scene: trap_base node not found in exported GLB")
	}

	var children []int
	if rawKids, ok := nodes[baseIdx]["children"]; ok {
		if list, ok := rawKids.([]any); ok {
			for _, item := range list {
				if f, ok := item.(float64); ok {
					children = append(children, int(f))
				}
			}
		}
	}

	for _, sk := range sockets {
		idx := len(nodes)
		nodeObj := map[string]any{
			"name":        sk.Name,
			"translation": []float64{sk.Position[0], sk.Position[1], sk.Position[2]},
		}
		nodes = append(nodes, nodeObj)
		children = append(children, idx)
	}
	nodes[baseIdx]["children"] = children

	nodesJSON, err := json.Marshal(nodes)
	if err != nil {
		return nil, err
	}
	doc["nodes"] = nodesJSON

	docJSON, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(docJSON, bin), nil
}

// ---------------------------------------------------------------------------
// 1. spike-trap: perforated stone/iron floor plate + vertically sliding spike bed
// ---------------------------------------------------------------------------

func buildTrapSpikeTrap(base, hazard *trapPartSet, s float64, rng *PropRNG) {
	halfW := 0.70 * s
	innerW := 0.52 * s
	frameTop := 0.08 * s
	frameBot := -0.06 * s

	// Outer beveled stone frame (4 border slabs around the perforated pit).
	borderW := halfW - innerW
	base.stone.AddBeveledBox([3]float64{0, 0.5 * (frameBot + frameTop), halfW - 0.5*borderW}, 2*halfW, frameTop-frameBot, borderW, 0.015*s)
	base.stone.AddBeveledBox([3]float64{0, 0.5 * (frameBot + frameTop), -halfW + 0.5*borderW}, 2*halfW, frameTop-frameBot, borderW, 0.015*s)
	base.stone.AddBeveledBox([3]float64{halfW - 0.5*borderW, 0.5 * (frameBot + frameTop), 0}, borderW, frameTop-frameBot, 2*innerW, 0.015*s)
	base.stone.AddBeveledBox([3]float64{-halfW + 0.5*borderW, 0.5 * (frameBot + frameTop), 0}, borderW, frameTop-frameBot, 2*innerW, 0.015*s)

	// Recessed pit liner walls underneath so spikes retract cleanly into a dark housing.
	pitBot := -0.42 * s
	wallT := 0.04 * s
	base.metal.AddBox(-innerW-wallT, innerW+wallT, pitBot, frameBot, innerW, innerW+wallT)
	base.metal.AddBox(-innerW-wallT, innerW+wallT, pitBot, frameBot, -innerW-wallT, -innerW)
	base.metal.AddBox(innerW, innerW+wallT, pitBot, frameBot, -innerW, innerW)
	base.metal.AddBox(-innerW-wallT, -innerW, pitBot, frameBot, -innerW, innerW)
	base.metal.AddBox(-innerW-wallT, innerW+wallT, pitBot-0.03*s, pitBot, -innerW-wallT, innerW+wallT)

	// Perforated iron grate plate: 5x5 crisscrossing ribs creating a 4x4 grid of spike holes.
	const gridN = 4
	plateTop := frameTop - 0.008*s
	plateBot := plateTop - 0.036*s
	span := 2 * innerW
	cell := span / float64(gridN)
	barW := 0.042 * s
	for i := 0; i <= gridN; i++ {
		off := -innerW + float64(i)*cell
		base.metal.AddBox(off-barW*0.5, off+barW*0.5, plateBot, plateTop, -innerW, innerW)
		base.metal.AddBox(-innerW, innerW, plateBot, plateTop, off-barW*0.5, off+barW*0.5)
	}

	// Corner reinforcement brackets, rivets, and subtle warning indicator pips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfW - 0.08*s)
			cz := sz * (halfW - 0.08*s)
			base.metal.AddBeveledBox([3]float64{cx, frameTop + 0.008*s, cz}, 0.12*s, 0.020*s, 0.12*s, 0.004*s)
			trapAddVertCylinder(&base.accent, [3]float64{cx, frameTop + 0.018*s, cz}, 0.022*s, 0.014*s, 8)
			base.glow.AddBox(
				sx*(innerW+0.02*s)-0.014*s, sx*(innerW+0.02*s)+0.014*s,
				frameTop-0.002*s, frameTop+0.008*s,
				sz*(innerW+0.02*s)-0.014*s, sz*(innerW+0.02*s)+0.014*s,
			)
		}
	}

	// Movable trap_hazard: iron backing plate + 4x4 grid of sharpened 4-sided iron spikes.
	bedHalf := innerW - 0.015*s
	hazard.metal.AddBox(-bedHalf, bedHalf, -0.04*s, 0.0, -bedHalf, bedHalf)

	for ix := range gridN {
		for iz := range gridN {
			sx := -innerW + (float64(ix)+0.5)*cell
			sz := -innerW + (float64(iz)+0.5)*cell
			jitterH := rng.RangeF(-0.015, 0.015) * s
			spikeH := 0.42*s + jitterH
			collarR := 0.036 * s
			baseR := 0.028 * s

			// Forged iron socket collar at spike root.
			trapAddVertCylinder(&hazard.metal, [3]float64{sx, 0.0, sz}, collarR, 0.035*s, 8)

			// Sharpened 4-sided pyramid spike blade.
			ring := [][3]float64{
				{sx + baseR, 0.03 * s, sz},
				{sx, 0.03 * s, sz - baseR},
				{sx - baseR, 0.03 * s, sz},
				{sx, 0.03 * s, sz + baseR},
			}
			tip := [3]float64{sx, spikeH, sz}
			hazard.blade.AddRingToTip(ring, tip)
		}
	}
}

// ---------------------------------------------------------------------------
// 2. pendulum-axe: ceiling anchor bracket + swinging crescent battleaxe
// ---------------------------------------------------------------------------

func buildTrapPendulumAxe(base, hazard *trapPartSet, s, pivotY float64, rng *PropRNG) {
	// Ceiling anchor stone/iron block above pivotY.
	base.stone.AddBeveledBox([3]float64{0, pivotY + 0.30*s, 0}, 0.86*s, 0.24*s, 0.64*s, 0.025*s)
	base.metal.AddBeveledBox([3]float64{0, pivotY + 0.16*s, 0}, 0.62*s, 0.08*s, 0.44*s, 0.012*s)

	// Twin pillow-block bearing cheeks flanking the axle along Z.
	for _, sz := range []float64{-0.14 * s, 0.14 * s} {
		base.metal.AddBeveledBox([3]float64{0, pivotY + 0.02*s, sz}, 0.24*s, 0.26*s, 0.06*s, 0.010*s)
		base.accent.AddCylinderBetween(
			[3]float64{0, pivotY, sz - 0.04*s},
			[3]float64{0, pivotY, sz + 0.04*s},
			0.055*s, 10, true,
		)
	}
	// Horizontal axle shaft spanning the two bearing cheeks.
	base.blade.AddCylinderBetween(
		[3]float64{0, pivotY, -0.22 * s},
		[3]float64{0, pivotY, 0.22 * s},
		0.038*s, 12, true,
	)

	// 4 anchor bolts on the ceiling plate.
	for _, sx := range []float64{-0.32 * s, 0.32 * s} {
		for _, sz := range []float64{-0.22 * s, 0.22 * s} {
			trapAddVertCylinder(&base.accent, [3]float64{sx, pivotY + 0.11*s, sz}, 0.028*s, 0.05*s, 6)
		}
	}

	// Movable trap_hazard in local space (origin = ceiling axle pivot).
	// Axle hub collar + counterweight finial above pivot.
	hazard.metal.AddCylinderBetween(
		[3]float64{0, 0, -0.09 * s},
		[3]float64{0, 0, 0.09 * s},
		0.078*s, 14, true,
	)
	trapAddVertCylinder(&hazard.metal, [3]float64{0, 0.04 * s, 0}, 0.045*s, 0.18*s, 10)
	hazard.accent.addFacetedCrystalOrb([3]float64{0, 0.24 * s, 0}, 0.068*s, 3, 8)

	// Long reinforced pendulum shaft hanging downward from y = 0 to y = -1.96*s.
	shaftLen := 1.96 * s
	trapAddVertCylinder(&hazard.metal, [3]float64{0, -shaftLen, 0}, 0.038*s, shaftLen, 12)
	// Decorative reinforcement collars along the shaft.
	for _, cy := range []float64{-0.52 * s, -1.04 * s, -1.48 * s} {
		trapAddVertCylinder(&hazard.accent, [3]float64{0, cy - 0.03*s, 0}, 0.054*s, 0.06*s, 10)
	}

	// Axe head central socket spine housing (y = -1.52*s to -2.06*s).
	hazard.metal.AddBeveledBox([3]float64{0, -1.78 * s, 0}, 0.14*s, 0.50*s, 0.11*s, 0.014*s)
	// Glowing arcane/warning inlay strip on both faces of the axe spine.
	hazard.glow.AddBox(-0.022*s, 0.022*s, -1.94*s, -1.62*s, -0.062*s, 0.062*s)

	// Double-bit crescent battleaxe blades extending to -X and +X.
	const segs = 9
	bladeSpan := 0.62*s + rng.RangeF(-0.02, 0.02)*s
	for _, dir := range []float64{-1, 1} {
		var spineRing, edgeRing [][3]float64
		// Build a lofted wedge cross-section along the curved crescent arc.
		rings := make([][][3]float64, 0, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs) // 0 = top horn, 1 = bottom horn
			theta := (u - 0.5) * math.Pi * 0.82
			innerX := dir * (0.065*s + 0.05*s*math.Cos(theta))
			outerX := dir * (bladeSpan * (0.82 + 0.18*math.Cos(theta)))
			cy := -1.78*s + 0.36*s*math.Sin(theta)
			spineZ := 0.036 * s * (0.65 + 0.35*math.Cos(theta))
			midX := 0.55*innerX + 0.45*outerX
			midZ := 0.018 * s

			// 4-vertex diamond/wedge cross-section from spine to razor edge.
			var ring [][3]float64
			if dir > 0 {
				ring = [][3]float64{
					{innerX, cy, spineZ},
					{midX, cy, midZ},
					{outerX, cy, 0},
					{midX, cy, -midZ},
					{innerX, cy, -spineZ},
				}
			} else {
				ring = [][3]float64{
					{innerX, cy, -spineZ},
					{midX, cy, -midZ},
					{outerX, cy, 0},
					{midX, cy, midZ},
					{innerX, cy, spineZ},
				}
			}
			rings = append(rings, ring)
			_ = spineRing
			_ = edgeRing
		}
		hazard.blade.AddLoftedRings(rings, true, true, false)
	}

	// Bottom spear finial tip beneath the axe head.
	finRing := [][3]float64{
		{0.036 * s, -2.02 * s, 0},
		{0, -2.02 * s, 0.036 * s},
		{-0.036 * s, -2.02 * s, 0},
		{0, -2.02 * s, -0.036 * s},
	}
	hazard.blade.AddRingToTip(finRing, [3]float64{0, -2.22 * s, 0})
}

// ---------------------------------------------------------------------------
// 3. pressure-plate: stone floor bezel + depressing spring-mounted stone slab
// ---------------------------------------------------------------------------

func buildTrapPressurePlate(base, trigger *trapPartSet, s float64, rng *PropRNG) {
	outerHalf := 0.62 * s
	innerHalf := 0.47 * s
	bezelH := 0.10 * s
	border := outerHalf - innerHalf

	// Floor bezel bottom pan + 4 beveled stone border curbs.
	base.metal.AddBox(-outerHalf, outerHalf, 0, 0.025*s, -outerHalf, outerHalf)
	base.stone.AddBeveledBox([3]float64{0, 0.5 * bezelH, outerHalf - 0.5*border}, 2*outerHalf, bezelH, border, 0.016*s)
	base.stone.AddBeveledBox([3]float64{0, 0.5 * bezelH, -outerHalf + 0.5*border}, 2*outerHalf, bezelH, border, 0.016*s)
	base.stone.AddBeveledBox([3]float64{outerHalf - 0.5*border, 0.5 * bezelH, 0}, border, bezelH, 2*innerHalf, 0.016*s)
	base.stone.AddBeveledBox([3]float64{-outerHalf + 0.5*border, 0.5 * bezelH, 0}, border, bezelH, 2*innerHalf, 0.016*s)

	// 4 corner metal clamp plates + glowing trigger indicator strips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (outerHalf - 0.065*s)
			cz := sz * (outerHalf - 0.065*s)
			base.metal.AddBeveledBox([3]float64{cx, bezelH + 0.008*s, cz}, 0.11*s, 0.020*s, 0.11*s, 0.004*s)
			trapAddVertCylinder(&base.accent, [3]float64{cx, bezelH + 0.016*s, cz}, 0.018*s, 0.014*s, 8)
		}
	}
	// Recessed glowing seam lines along the 4 inner bezel walls.
	for _, sign := range []float64{-1, 1} {
		base.glow.AddBox(-0.24*s, 0.24*s, bezelH-0.015*s, bezelH-0.002*s, sign*(innerHalf+0.002*s)-0.006*s, sign*(innerHalf+0.002*s)+0.006*s)
		base.glow.AddBox(sign*(innerHalf+0.002*s)-0.006*s, sign*(innerHalf+0.002*s)+0.006*s, bezelH-0.015*s, bezelH-0.002*s, -0.24*s, 0.24*s)
	}

	// Movable trap_trigger: raised stone pressure slab + carved relief + 4 spring plungers.
	slabHalf := 0.44 * s
	slabH := 0.072 * s
	trigger.stone.AddBeveledBox([3]float64{0, 0.5 * slabH, 0}, 2*slabHalf, slabH, 2*slabHalf, 0.014*s)

	// Carved stepped inner relief border on top of the pressure slab.
	reliefH := 0.014 * s
	trigger.stone.AddBeveledBox([3]float64{0, slabH + 0.5*reliefH, 0}, 1.44*slabHalf, reliefH, 1.44*slabHalf, 0.006*s)
	// Central geometric rune diamond / cross emblem.
	emblemR := (0.16 + rng.RangeF(-0.01, 0.01)) * s
	trigger.accent.AddBeveledBox([3]float64{0, slabH + reliefH + 0.006*s, 0}, emblemR*1.8, 0.014*s, 0.048*s, 0.004*s)
	trigger.accent.AddBeveledBox([3]float64{0, slabH + reliefH + 0.006*s, 0}, 0.048*s, 0.014*s, emblemR*1.8, 0.004*s)
	trigger.glow.AddBeveledBox([3]float64{0, slabH + reliefH + 0.012*s, 0}, 0.065*s, 0.012*s, 0.065*s, 0.003*s)

	// 4 iron spring plungers underneath the slab.
	for _, sx := range []float64{-0.28 * s, 0.28 * s} {
		for _, sz := range []float64{-0.28 * s, 0.28 * s} {
			trapAddVertCylinder(&trigger.metal, [3]float64{sx, -0.055 * s, sz}, 0.036*s, 0.06*s, 10)
			trigger.blade.AddTorus(
				[3]float64{sx, -0.032 * s, sz},
				[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
				0.042*s, 0.009*s, 12, 6,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// 4. portcullis: stone archway frame + vertically rising iron-barred gate
// ---------------------------------------------------------------------------

func buildTrapPortcullis(base, hazard *trapPartSet, s float64, rng *PropRNG) {
	openHalfW := 0.80 * s
	pierW := 0.36 * s
	depth := 0.54 * s
	pierH := 2.25 * s
	headerH := 0.56 * s

	// Twin vertical stone piers with stepped plinths and capitals.
	for _, sign := range []float64{-1, 1} {
		px := sign * (openHalfW + 0.5*pierW)
		base.stone.AddBeveledBox([3]float64{px, 0.12 * s, 0}, pierW+0.08*s, 0.24*s, depth+0.08*s, 0.018*s)
		base.stone.AddBeveledBox([3]float64{px, 0.5 * pierH, 0}, pierW, pierH, depth, 0.020*s)
		base.stone.AddBeveledBox([3]float64{px, pierH - 0.08*s, 0}, pierW+0.06*s, 0.16*s, depth+0.06*s, 0.015*s)

		// Recessed iron guide rails on the inner pier faces flanking the gate.
		gx := sign * (openHalfW + 0.01*s)
		base.metal.AddBox(gx-0.025*s, gx+0.025*s, 0, pierH, -0.11*s, -0.06*s)
		base.metal.AddBox(gx-0.025*s, gx+0.025*s, 0, pierH, 0.06*s, 0.11*s)
	}

	// Heavy stone arch lintel header beam + protruding central keystone.
	totalW := 2 * (openHalfW + pierW)
	base.stone.AddBeveledBox([3]float64{0, pierH + 0.5*headerH, 0}, totalW+0.12*s, headerH, depth+0.06*s, 0.022*s)
	base.stone.AddBeveledBox([3]float64{0, pierH + 0.22*s, 0}, 0.26*s, 0.38*s, depth+0.14*s, 0.016*s)
	// Subtle warning rune carved into the keystone front/back.
	base.glow.AddBox(-0.045*s, 0.045*s, pierH+0.14*s, pierH+0.30*s, -0.5*depth-0.075*s, 0.5*depth+0.075*s)

	// Top iron winch drum & side brackets mounted above the lintel.
	winchY := pierH + headerH + 0.14*s
	base.metal.AddCylinderBetween([3]float64{-0.75 * s, winchY, 0}, [3]float64{0.75 * s, winchY, 0}, 0.075*s, 12, true)
	for _, sx := range []float64{-0.76 * s, 0.76 * s} {
		base.metal.AddBeveledBox([3]float64{sx, winchY - 0.06*s, 0}, 0.08*s, 0.24*s, 0.22*s, 0.010*s)
	}

	// Movable trap_hazard: heavy forged iron-barred gate with bottom spear spikes.
	gateHalfW := openHalfW - 0.03*s
	gateTop := pierH - 0.08*s
	barBot := 0.18 * s
	const barCount = 6

	for i := range barCount {
		u := float64(i) / float64(barCount-1)
		bx := -gateHalfW + 0.06*s + u*(2*gateHalfW-0.12*s)
		trapAddVertCylinder(&hazard.metal, [3]float64{bx, barBot, 0}, 0.028*s, gateTop-barBot, 8)

		// Sharpened bottom spear-tip spike pointing down at Y = 0.
		tipJitter := rng.RangeF(-0.008, 0.008) * s
		r := 0.032 * s
		ring := [][3]float64{
			{bx + r, barBot, 0},
			{bx, barBot, r},
			{bx - r, barBot, 0},
			{bx, barBot, -r},
		}
		hazard.blade.AddRingToTip(ring, [3]float64{bx, tipJitter, 0})
	}

	// 3 horizontal riveted iron crossbeams + outer vertical side stiles.
	for _, cy := range []float64{0.42 * s, 1.24 * s, gateTop - 0.08*s} {
		hazard.metal.AddBeveledBox([3]float64{0, cy, 0}, 2*gateHalfW, 0.11*s, 0.075*s, 0.008*s)
		// Rivet studs at each bar intersection.
		for i := range barCount {
			u := float64(i) / float64(barCount-1)
			bx := -gateHalfW + 0.06*s + u*(2*gateHalfW-0.12*s)
			hazard.accent.AddBox(bx-0.018*s, bx+0.018*s, cy-0.018*s, cy+0.018*s, -0.048*s, 0.048*s)
		}
	}
	for _, sx := range []float64{-gateHalfW + 0.03*s, gateHalfW - 0.03*s} {
		hazard.metal.AddBeveledBox([3]float64{sx, 0.5 * (barBot + gateTop), 0}, 0.065*s, gateTop-barBot, 0.075*s, 0.006*s)
	}

	// Top chain-lift rings on the gate top beam.
	for _, sx := range []float64{-0.52 * s, 0.52 * s} {
		hazard.accent.AddTorus(
			[3]float64{sx, gateTop + 0.05*s, 0},
			[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
			0.052*s, 0.014*s, 14, 6,
		)
	}
}

// ---------------------------------------------------------------------------
// 5. lever-switch: floor/wall ratchet housing + pivoting lever arm with handle
// ---------------------------------------------------------------------------

func buildTrapLeverSwitch(base, trigger *trapPartSet, s, pivotY float64, rng *PropRNG) {
	// Beveled stone/metal mounting plinth resting on Y = 0.
	base.stone.AddBeveledBox([3]float64{0, 0.05 * s, 0}, 0.50*s, 0.10*s, 0.64*s, 0.016*s)
	// 4 corner mounting bolts.
	for _, sx := range []float64{-0.19 * s, 0.19 * s} {
		for _, sz := range []float64{-0.25 * s, 0.25 * s} {
			trapAddVertCylinder(&base.metal, [3]float64{sx, 0.095 * s, sz}, 0.022*s, 0.025*s, 6)
		}
	}

	// Twin iron quadrant ratchet cheek plates flanking the lever slot (X = ±0.085*s).
	for _, sx := range []float64{-0.085 * s, 0.085 * s} {
		base.metal.AddBeveledBox([3]float64{sx, 0.19 * s, 0}, 0.042*s, 0.22*s, 0.44*s, 0.008*s)
		// Arched ratchet teeth along the upper quadrant rim.
		const teeth = 7
		for i := range teeth {
			a := (-55.0 + float64(i)*(110.0/float64(teeth-1))) * math.Pi / 180.0
			ty := pivotY + 0.18*s*math.Cos(a)
			tz := 0.18 * s * math.Sin(a)
			base.blade.AddBeveledBox([3]float64{sx, ty, tz}, 0.032*s, 0.030*s, 0.030*s, 0.004*s)
		}
	}

	// Horizontal axle pin along X at (0, pivotY, 0).
	base.blade.AddCylinderBetween([3]float64{-0.14 * s, pivotY, 0}, [3]float64{0.14 * s, pivotY, 0}, 0.032*s, 12, true)
	// Front status indicator bezel + glowing jewel.
	base.metal.AddBeveledBox([3]float64{0, 0.12 * s, 0.26 * s}, 0.10*s, 0.08*s, 0.05*s, 0.006*s)
	base.glow.AddBox(-0.028*s, 0.028*s, 0.10*s, 0.14*s, 0.28*s, 0.295*s)

	// Movable trap_trigger in local space (origin = lever pivot axle).
	// Forged iron pivot collar + lever arm shaft rising along +Y.
	trigger.metal.AddCylinderBetween([3]float64{-0.055 * s, 0, 0}, [3]float64{0.055 * s, 0, 0}, 0.058*s, 12, true)
	armLen := (0.64 + rng.RangeF(-0.02, 0.02)) * s
	trapAddVertCylinder(&trigger.metal, [3]float64{0, 0, 0}, 0.024*s, armLen, 10)
	// Decorative collar ferrule below handle.
	trapAddVertCylinder(&trigger.blade, [3]float64{0, armLen - 0.06*s, 0}, 0.036*s, 0.06*s, 10)
	// T-bar wooden/themed grip handle spanning X at top of lever arm.
	handleY := armLen + 0.02*s
	trigger.accent.AddCylinderBetween([3]float64{-0.16 * s, handleY, 0}, [3]float64{0.16 * s, handleY, 0}, 0.034*s, 12, true)
	// Metal end caps on the grip handle.
	for _, sx := range []float64{-0.16 * s, 0.16 * s} {
		trigger.metal.AddCylinderBetween([3]float64{sx - 0.015*s, handleY, 0}, [3]float64{sx + 0.015*s, handleY, 0}, 0.038*s, 10, true)
	}
}

// ---------------------------------------------------------------------------
// 6. dart-wall: carved stone relief wall block + recessed dart apertures + rune
// ---------------------------------------------------------------------------

func buildTrapDartWall(base, hazard *trapPartSet, s float64, rng *PropRNG) {
	w := 1.60 * s
	h := 1.80 * s
	d := 0.42 * s
	halfW := 0.5 * w
	halfD := 0.5 * d

	// Main carved stone wall block with stepped base plinth and crown cornice.
	base.stone.AddBeveledBox([3]float64{0, 0.5 * h, 0}, w, h, d, 0.024*s)
	base.stone.AddBeveledBox([3]float64{0, 0.09 * s, 0}, w+0.12*s, 0.18*s, d+0.10*s, 0.018*s)
	base.stone.AddBeveledBox([3]float64{0, h - 0.08*s, 0}, w+0.12*s, 0.16*s, d+0.10*s, 0.018*s)

	// Carved side relief pilasters framing the central dart face (+Z).
	for _, sx := range []float64{-halfW + 0.16*s, halfW - 0.16*s} {
		base.stone.AddBeveledBox([3]float64{sx, 0.5 * h, halfD + 0.025*s}, 0.22*s, h-0.36*s, 0.06*s, 0.012*s)
	}
	// Central relief plaque bezel.
	base.accent.AddBeveledBox([3]float64{0, 0.90 * s, halfD + 0.015*s}, 0.96*s, 0.92*s, 0.04*s, 0.012*s)

	// Glowing warning rune chevron & border inset above the dart plaque.
	runeY := 1.48 * s
	base.metal.AddBeveledBox([3]float64{0, runeY, halfD + 0.018*s}, 0.72*s, 0.16*s, 0.04*s, 0.008*s)
	base.glow.AddBox(-0.28*s, 0.28*s, runeY-0.028*s, runeY+0.028*s, halfD+0.032*s, halfD+0.046*s)
	for _, sx := range []float64{-0.20 * s, 0, 0.20 * s} {
		base.glow.AddBox(sx-0.025*s, sx+0.025*s, runeY-0.055*s, runeY+0.055*s, halfD+0.032*s, halfD+0.048*s)
	}

	// 5 recessed dark iron dart apertures (quincunx layout) + 5 movable sharpened darts in trap_hazard.
	ports := [][2]float64{
		{0, 0.90 * s},
		{-0.28 * s, 1.14 * s},
		{0.28 * s, 1.14 * s},
		{-0.28 * s, 0.66 * s},
		{0.28 * s, 0.66 * s},
	}
	for _, p := range ports {
		px, py := p[0], p[1]
		// Recessed dark iron barrel ring bezel protruding slightly from plaque.
		base.metal.AddTorus(
			[3]float64{px, py, halfD + 0.032*s},
			[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
			0.068*s, 0.018*s, 14, 6,
		)
		base.metal.AddCylinderBetween(
			[3]float64{px, py, halfD - 0.04*s},
			[3]float64{px, py, halfD + 0.03*s},
			0.050*s, 10, false,
		)

		// Movable dart projectile inside each aperture.
		lenVar := rng.RangeF(-0.01, 0.01) * s
		dartBackZ := halfD - 0.12*s
		dartNeckZ := halfD + 0.03*s + lenVar
		dartTipZ := halfD + 0.14*s + lenVar
		hazard.metal.AddCylinderBetween([3]float64{px, py, dartBackZ}, [3]float64{px, py, dartNeckZ}, 0.016*s, 8, true)
		r := 0.022 * s
		ring := [][3]float64{
			{px + r, py, dartNeckZ},
			{px, py + r, dartNeckZ},
			{px - r, py, dartNeckZ},
			{px, py - r, dartNeckZ},
		}
		hazard.blade.AddRingToTip(ring, [3]float64{px, py, dartTipZ})
	}
}

// ---------------------------------------------------------------------------
// 7. flame-grate: heavy cast-iron floor grate over glowing coal trough + socket_vfx_flame
// ---------------------------------------------------------------------------

func buildTrapFlameGrate(base, hazard *trapPartSet, s float64, rng *PropRNG) {
	outerHalf := 0.72 * s
	innerHalf := 0.56 * s
	frameH := 0.18 * s
	border := outerHalf - innerHalf

	// Outer stone/iron trough curb walls resting on Y = 0.
	base.stone.AddBeveledBox([3]float64{0, 0.5 * frameH, outerHalf - 0.5*border}, 2*outerHalf, frameH, border, 0.018*s)
	base.stone.AddBeveledBox([3]float64{0, 0.5 * frameH, -outerHalf + 0.5*border}, 2*outerHalf, frameH, border, 0.018*s)
	base.stone.AddBeveledBox([3]float64{outerHalf - 0.5*border, 0.5 * frameH, 0}, border, frameH, 2*innerHalf, 0.018*s)
	base.stone.AddBeveledBox([3]float64{-outerHalf + 0.5*border, 0.5 * frameH, 0}, border, frameH, 2*innerHalf, 0.018*s)

	// Sunken cast-iron trough bottom pan + glowing coal/oil ember bed.
	base.metal.AddBox(-innerHalf, innerHalf, 0, 0.03*s, -innerHalf, innerHalf)
	base.glow.AddBox(-innerHalf+0.02*s, innerHalf-0.02*s, 0.03*s, 0.075*s, -innerHalf+0.02*s, innerHalf-0.02*s)

	// Procedural glowing ember/coal chunks scattered inside the trough.
	for range 12 {
		cx := rng.RangeF(-innerHalf*0.76, innerHalf*0.76)
		cz := rng.RangeF(-innerHalf*0.76, innerHalf*0.76)
		cr := rng.RangeF(0.045, 0.085) * s
		base.glow.addFacetedCrystalOrb([3]float64{cx, 0.072*s + cr*0.25, cz}, cr, 2, 6)
	}

	// Heavy cast-iron floor grate bars spanning the trough at Y = frameH - 0.02*s.
	grateY := frameH - 0.022*s
	barH := 0.034 * s
	barW := 0.036 * s
	for i := range 5 {
		u := float64(i)/4.0 - 0.5
		off := u * (2*innerHalf - 0.14*s)
		base.metal.AddBeveledBox([3]float64{off, grateY, 0}, barW, barH, 2*innerHalf, 0.005*s)
	}
	for i := range 3 {
		u := float64(i)/2.0 - 0.5
		off := u * (2*innerHalf - 0.24*s)
		base.metal.AddBeveledBox([3]float64{0, grateY - 0.004*s, off}, 2*innerHalf, barH*0.85, barW*0.9, 0.004*s)
	}
	// Corner iron clamp brackets with rivets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (outerHalf - 0.08*s)
			cz := sz * (outerHalf - 0.08*s)
			base.metal.AddBeveledBox([3]float64{cx, frameH + 0.008*s, cz}, 0.12*s, 0.022*s, 0.12*s, 0.004*s)
			trapAddVertCylinder(&base.accent, [3]float64{cx, frameH + 0.018*s, cz}, 0.022*s, 0.014*s, 8)
		}
	}

	// Movable trap_hazard: rising cast-iron burner nozzle manifold & damper ring.
	hazard.metal.AddTorus(
		[3]float64{0, 0.06 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		0.24*s, 0.032*s, 16, 8,
	)
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		nx := math.Cos(a) * 0.24 * s
		nz := math.Sin(a) * 0.24 * s
		trapAddVertCylinder(&hazard.blade, [3]float64{nx, 0.04 * s, nz}, 0.038*s, 0.075*s, 10)
		trapAddVertCylinder(&hazard.glow, [3]float64{nx, 0.11 * s, nz}, 0.024*s, 0.016*s, 8)
	}
}

// ---------------------------------------------------------------------------
// 8. spinning-blade: floor track slot + rotating toothed circular sawblade disk
// ---------------------------------------------------------------------------

func buildTrapSpinningBlade(base, hazard *trapPartSet, s, pivotY float64, rng *PropRNG) {
	trackLen := 2.20 * s
	halfL := 0.5 * trackLen
	trackW := 0.58 * s
	halfW := 0.5 * trackW
	slotHalfW := 0.055 * s
	railH := 0.14 * s

	// Floor track bottom pan + twin beveled stone/iron side curb rails flanking the central slot.
	base.metal.AddBox(-halfL+0.02*s, halfL-0.02*s, 0.005*s, 0.03*s, -halfW+0.01*s, halfW-0.01*s)
	railW := halfW - slotHalfW
	base.stone.AddBeveledBox([3]float64{0, 0.5 * railH, slotHalfW + 0.5*railW}, trackLen-0.02*s, railH, railW, 0.016*s)
	base.stone.AddBeveledBox([3]float64{0, 0.5 * railH, -slotHalfW - 0.5*railW}, trackLen-0.02*s, railH, railW, 0.016*s)

	// Metallic inner guide lips along both edges of the track slot.
	for _, sign := range []float64{-1, 1} {
		base.metal.AddBox(-halfL+0.12*s, halfL-0.12*s, railH-0.02*s, railH+0.012*s, sign*slotHalfW-0.018*s, sign*slotHalfW+0.018*s)
	}

	// End bumper stops at X = ±(halfL - 0.08*s) with warning rune strips.
	for _, sign := range []float64{-1, 1} {
		bx := sign * (halfL - 0.08*s)
		base.metal.AddBeveledBox([3]float64{bx, 0.5*railH + 0.02*s, 0}, 0.16*s, railH+0.04*s, trackW+0.04*s, 0.012*s)
		base.glow.AddBox(bx-0.025*s, bx+0.025*s, railH+0.038*s, railH+0.050*s, -0.18*s, 0.18*s)
	}

	// Central axle carriage pedestal rising from the slot up to pivotY.
	base.metal.AddBeveledBox([3]float64{0, 0.5 * pivotY, 0}, 0.24*s, pivotY, 0.10*s, 0.008*s)
	base.accent.AddCylinderBetween([3]float64{0, pivotY, -0.09 * s}, [3]float64{0, pivotY, 0.09 * s}, 0.048*s, 12, true)

	// Movable trap_hazard in local space (origin = sawblade axle at (0, pivotY, 0)).
	diskR := 0.36 * s
	outerR := 0.45 * s
	halfT := 0.014 * s
	const teeth = 16

	// Central circular sawblade disk (faceted cylinder along Z).
	hazard.blade.AddCylinderBetween([3]float64{0, 0, -halfT}, [3]float64{0, 0, halfT}, diskR, teeth*2, true)

	// Bolted hub flange + decorative accent ring.
	hazard.metal.AddCylinderBetween([3]float64{0, 0, -0.036 * s}, [3]float64{0, 0, 0.036 * s}, 0.11*s, 14, true)
	hazard.glow.AddTorus(
		[3]float64{0, 0, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
		0.19*s, 0.012*s, 20, 6,
	)

	// 16 angled razor-sharp saw teeth around the perimeter.
	toothJitter := rng.RangeF(-0.004, 0.004) * s
	step := 2 * math.Pi / float64(teeth)
	for i := range teeth {
		a0 := float64(i) * step
		a1 := a0 + step*0.62
		aTip := a0 + step*0.86

		p0F := [3]float64{math.Cos(a0) * (diskR - 0.01*s), math.Sin(a0) * (diskR - 0.01*s), halfT}
		p0B := [3]float64{p0F[0], p0F[1], -halfT}
		p1F := [3]float64{math.Cos(a1) * (diskR - 0.01*s), math.Sin(a1) * (diskR - 0.01*s), halfT}
		p1B := [3]float64{p1F[0], p1F[1], -halfT}
		tip := [3]float64{math.Cos(aTip) * (outerR + toothJitter), math.Sin(aTip) * (outerR + toothJitter), 0}

		// Front face, back face, leading edge, trailing edge (CCW outward normals).
		hazard.blade.addFacetedTri(p1F, p0F, tip)
		hazard.blade.addFacetedTri(p0B, p1B, tip)
		hazard.blade.addFacetedTri(p1B, p1F, tip)
		hazard.blade.addFacetedTri(p0F, p0B, tip)
	}
}
