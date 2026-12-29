package scenewaterbody

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural combat mech and sci-fi walker classes for BuildMech.
const (
	MechTypeScout        = "scout"
	MechTypeAssault      = "assault"
	MechTypeSiege        = "siege"
	MechTypeIndustrial   = "industrial"
	MechTypeSpiderWalker = "spider-walker"
	MechTypeSentinel     = "sentinel"
)

// Supported armor/frame/emissive color palettes for BuildMech.
const (
	MechPaletteMilitary = "military"
	MechPaletteDesert   = "desert"
	MechPaletteArctic   = "arctic"
	MechPaletteHazard   = "hazard"
	MechPaletteCrimson  = "crimson"
	MechPaletteObsidian = "obsidian"
)

// Supported weapon loadout presets for BuildMech.
const (
	MechWeaponsStandard = "standard"
	MechWeaponsHeavy    = "heavy"
	MechWeaponsMelee    = "melee"
	MechWeaponsUnarmed  = "unarmed"
)

// Default parameters for procedural combat mech generation.
const (
	DefaultMechType    = MechTypeAssault
	DefaultMechPalette = MechPaletteMilitary
	DefaultMechWeapons = MechWeaponsStandard
	DefaultMechSeed    = int64(1)
)

// MechTypes returns all 6 procedural combat mech classes in canonical order.
func MechTypes() []string {
	return []string{
		MechTypeScout,
		MechTypeAssault,
		MechTypeSiege,
		MechTypeIndustrial,
		MechTypeSpiderWalker,
		MechTypeSentinel,
	}
}

// MechPalettes returns all 6 combat mech material palettes in canonical order.
func MechPalettes() []string {
	return []string{
		MechPaletteMilitary,
		MechPaletteDesert,
		MechPaletteArctic,
		MechPaletteHazard,
		MechPaletteCrimson,
		MechPaletteObsidian,
	}
}

// MechWeaponsList returns all 4 combat mech weapon loadouts in canonical order.
func MechWeaponsList() []string {
	return []string{
		MechWeaponsStandard,
		MechWeaponsHeavy,
		MechWeaponsMelee,
		MechWeaponsUnarmed,
	}
}

// DefaultMechHeight returns the default overall height in metres for a mech class.
func DefaultMechHeight(mechType string) float64 {
	switch strings.ToLower(strings.TrimSpace(mechType)) {
	case MechTypeScout:
		return 4.5
	case MechTypeAssault:
		return 7.5
	case MechTypeSiege:
		return 9.0
	case MechTypeIndustrial:
		return 3.6
	case MechTypeSpiderWalker:
		return 5.0
	case MechTypeSentinel:
		return 6.0
	default:
		return 7.5
	}
}

// MechSpec configures procedural articulated combat mech generation.
// All mechs face +Z, are grounded flush at Y = 0, and export a clean articulated
// glTF node hierarchy so game engines can animate limbs independently.
type MechSpec struct {
	Type    string  `json:"type,omitempty"`
	Height  float64 `json:"height,omitempty"`
	Palette string  `json:"palette,omitempty"`
	Weapons string  `json:"weapons,omitempty"`
	Seed    int64   `json:"seed,omitempty"`

	// TorsoWidth, LegLength, ArmLength and WeaponScale scale those parts, 0 being 1; the mech keeps its Height.
	TorsoWidth  float64 `json:"torsoWidth,omitempty"`
	LegLength   float64 `json:"legLength,omitempty"`
	ArmLength   float64 `json:"armLength,omitempty"`
	WeaponScale float64 `json:"weaponScale,omitempty"`
	// TorsoYaw turns the torso, with the head and arms, by degrees around +Y.
	TorsoYaw float64 `json:"torsoYaw,omitempty"`
	// Segments is how many sides round parts have, 0 leaving each part its own.
	Segments int `json:"segments,omitempty"`
	// ArmorColor, FrameColor, VisorColor and AccentColor are #RRGGBB colors in place of the palette's armor, frame, emissive and trim.
	ArmorColor  string `json:"armorColor,omitempty"`
	FrameColor  string `json:"frameColor,omitempty"`
	VisorColor  string `json:"visorColor,omitempty"`
	AccentColor string `json:"accentColor,omitempty"`
}

// MechNodeInfo describes one articulated node in the exported mech hierarchy.
type MechNodeInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent,omitempty"`
	Kind          string     `json:"kind"` // "root" or "mesh"
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
	Triangles     int        `json:"triangles,omitempty"`
}

// MechStats summarizes a generated articulated procedural combat mech.
type MechStats struct {
	Type        string         `json:"type"`
	Height      float64        `json:"height"`
	Palette     string         `json:"palette"`
	Weapons     string         `json:"weapons"`
	Seed        int64          `json:"seed"`
	Nodes       []MechNodeInfo `json:"nodes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mechPaletteSpec struct {
	armorHex         string
	armorRough       float32
	armorMetal       float32
	frameHex         string
	frameRough       float32
	frameMetal       float32
	pistonHex        string
	pistonRough      float32
	pistonMetal      float32
	emissiveHex      string
	emissiveStrength float32
	trimHex          string
	trimRough        float32
	trimMetal        float32
}

type mechResolvedSpec struct {
	mechProportions

	mechType string
	height   float64
	palette  string
	palSpec  mechPaletteSpec
	weapons  string
	seed     int64
}

func mechResolvePalette(name string) (string, mechPaletteSpec, error) {
	p := strings.ToLower(strings.TrimSpace(name))
	if p == "" {
		p = DefaultMechPalette
	}
	switch p {
	case MechPaletteMilitary:
		return p, mechPaletteSpec{
			armorHex: "#4d5943", armorRough: 0.54, armorMetal: 0.28,
			frameHex: "#363c44", frameRough: 0.36, frameMetal: 0.86,
			pistonHex: "#21252b", pistonRough: 0.26, pistonMetal: 0.92,
			emissiveHex: "#ff9e22", emissiveStrength: 2.8,
			trimHex: "#c99b2e", trimRough: 0.48, trimMetal: 0.24,
		}, nil
	case MechPaletteDesert:
		return p, mechPaletteSpec{
			armorHex: "#b89c72", armorRough: 0.60, armorMetal: 0.22,
			frameHex: "#4a433b", frameRough: 0.40, frameMetal: 0.82,
			pistonHex: "#282420", pistonRough: 0.28, pistonMetal: 0.90,
			emissiveHex: "#ff7e1a", emissiveStrength: 2.8,
			trimHex: "#7c4728", trimRough: 0.52, trimMetal: 0.20,
		}, nil
	case MechPaletteArctic:
		return p, mechPaletteSpec{
			armorHex: "#d5dde4", armorRough: 0.38, armorMetal: 0.24,
			frameHex: "#495463", frameRough: 0.32, frameMetal: 0.86,
			pistonHex: "#272e38", pistonRough: 0.24, pistonMetal: 0.92,
			emissiveHex: "#32e4ff", emissiveStrength: 3.0,
			trimHex: "#df6820", trimRough: 0.46, trimMetal: 0.22,
		}, nil
	case MechPaletteHazard:
		return p, mechPaletteSpec{
			armorHex: "#e0a51d", armorRough: 0.46, armorMetal: 0.26,
			frameHex: "#303338", frameRough: 0.38, frameMetal: 0.84,
			pistonHex: "#1c1f24", pistonRough: 0.26, pistonMetal: 0.92,
			emissiveHex: "#ffe266", emissiveStrength: 3.0,
			trimHex: "#232529", trimRough: 0.55, trimMetal: 0.30,
		}, nil
	case MechPaletteCrimson:
		return p, mechPaletteSpec{
			armorHex: "#8d2429", armorRough: 0.42, armorMetal: 0.34,
			frameHex: "#31363f", frameRough: 0.34, frameMetal: 0.88,
			pistonHex: "#1e2127", pistonRough: 0.25, pistonMetal: 0.92,
			emissiveHex: "#ffbc24", emissiveStrength: 3.0,
			trimHex: "#d4a438", trimRough: 0.40, trimMetal: 0.45,
		}, nil
	case MechPaletteObsidian:
		return p, mechPaletteSpec{
			armorHex: "#1e222a", armorRough: 0.36, armorMetal: 0.42,
			frameHex: "#343b47", frameRough: 0.30, frameMetal: 0.88,
			pistonHex: "#15181e", pistonRough: 0.22, pistonMetal: 0.94,
			emissiveHex: "#26f0ff", emissiveStrength: 3.2,
			trimHex: "#a8243a", trimRough: 0.44, trimMetal: 0.32,
		}, nil
	default:
		return "", mechPaletteSpec{}, fmt.Errorf("scene: unsupported mech palette %q (want one of: %s)", name, strings.Join(MechPalettes(), ", "))
	}
}

func mechResolveSpec(spec MechSpec) (mechResolvedSpec, error) {
	mType := strings.ToLower(strings.TrimSpace(spec.Type))
	if mType == "" {
		mType = DefaultMechType
	}
	if now, ok := map[string]string{"loader": MechTypeIndustrial, "spider": MechTypeSpiderWalker}[mType]; ok {
		return mechResolvedSpec{}, fmt.Errorf("scene: mech type %s is now %s", mType, now)
	}
	validType := false
	for _, t := range MechTypes() {
		if mType == t {
			validType = true
			break
		}
	}
	if !validType {
		return mechResolvedSpec{}, fmt.Errorf("scene: unsupported mech type %q (want one of: %s)", spec.Type, strings.Join(MechTypes(), ", "))
	}

	palName, palSpec, err := mechResolvePalette(spec.Palette)
	if err != nil {
		return mechResolvedSpec{}, err
	}

	weapons := strings.ToLower(strings.TrimSpace(spec.Weapons))
	if weapons == "" {
		weapons = DefaultMechWeapons
	}
	validWeapons := false
	for _, w := range MechWeaponsList() {
		if weapons == w {
			validWeapons = true
			break
		}
	}
	if !validWeapons {
		return mechResolvedSpec{}, fmt.Errorf("scene: unsupported mech weapons %q (want one of: %s)", spec.Weapons, strings.Join(MechWeaponsList(), ", "))
	}

	height := spec.Height
	if height == 0 {
		height = DefaultMechHeight(mType)
	}
	if !sceneprop.IsPositiveFinite(height) || height < 0.5 || height > 100.0 {
		return mechResolvedSpec{}, fmt.Errorf("scene: mech height must be in [0.5, 100] metres, got %v", spec.Height)
	}

	proportions, err := resolveMechProportions(spec, weapons)
	if err != nil {
		return mechResolvedSpec{}, err
	}
	for _, c := range []struct {
		flag, color string
		hex         *string
	}{{"armor-color", spec.ArmorColor, &palSpec.armorHex}, {"frame-color", spec.FrameColor, &palSpec.frameHex}, {"visor-color", spec.VisorColor, &palSpec.emissiveHex}, {"accent-color", spec.AccentColor, &palSpec.trimHex}} {
		if c.color == "" {
			continue
		}
		if _, err := scenescatter.ParseCurveColor(c.color); err != nil {
			return mechResolvedSpec{}, diag.Usagef("-%s must be #RRGGBB, got %q", c.flag, c.color)
		}
		*c.hex = c.color
	}

	return mechResolvedSpec{
		mechProportions: proportions,

		mechType: mType,
		height:   height,
		palette:  palName,
		palSpec:  palSpec,
		weapons:  weapons,
		seed:     spec.Seed,
	}, nil
}

// mechPartBuilders groups the 5 PBR material mesh builders for one articulated mech node.
type mechPartBuilders struct {
	armor    mechMeshBuilder
	frame    mechMeshBuilder
	piston   mechMeshBuilder
	emissive mechMeshBuilder
	trim     mechMeshBuilder

	// weapons are the vertices of the node's weapons, for -weapon-scale.
	weapons []mechWeaponPart
}

func (p *mechPartBuilders) mechSlots() []*mechMeshBuilder {
	return []*mechMeshBuilder{&p.armor, &p.frame, &p.piston, &p.emissive, &p.trim}
}

type mechNodeSpec struct {
	name     string
	parent   string
	localPos [3]float64
	builders mechPartBuilders
}

type mechAssembly struct {
	nodes []*mechNodeSpec
	// segments is how many sides round parts have, 0 leaving each part its own.
	segments int
}

func (a *mechAssembly) mechAddNode(name, parent string, localPos [3]float64) *mechNodeSpec {
	n := &mechNodeSpec{
		name:     name,
		parent:   parent,
		localPos: localPos,
	}
	for _, slot := range n.builders.mechSlots() {
		slot.segments = a.segments
	}
	a.nodes = append(a.nodes, n)
	return n
}

// mechNormalizeAndGround scales the entire articulated assembly uniformly so its total
// world-space height equals targetHeight and shifts mech_pelvis so minY == 0.
func (a *mechAssembly) mechNormalizeAndGround(targetHeight float64) {
	worldPos := make(map[string][3]float64, len(a.nodes))
	worldPos["mech_root"] = [3]float64{0, 0, 0}

	minY := math.Inf(1)
	maxY := math.Inf(-1)

	for _, n := range a.nodes {
		pw := worldPos[n.parent]
		wp := [3]float64{
			pw[0] + n.localPos[0],
			pw[1] + n.localPos[1],
			pw[2] + n.localPos[2],
		}
		worldPos[n.name] = wp

		for _, slot := range n.builders.mechSlots() {
			for _, v := range slot.Pos {
				wy := wp[1] + float64(v.Y)
				if wy < minY {
					minY = wy
				}
				if wy > maxY {
					maxY = wy
				}
			}
		}
	}

	rawH := maxY - minY
	if !sceneprop.IsPositiveFinite(rawH) || rawH < 1e-5 {
		return
	}
	scale := targetHeight / rawH
	shiftY := -minY * scale

	for _, n := range a.nodes {
		n.localPos[0] *= scale
		n.localPos[1] *= scale
		n.localPos[2] *= scale
		if n.parent == "mech_root" {
			n.localPos[1] += shiftY
		}
		s32 := float32(scale)
		for _, slot := range n.builders.mechSlots() {
			for i := range slot.Pos {
				slot.Pos[i].X *= s32
				slot.Pos[i].Y *= s32
				slot.Pos[i].Z *= s32
			}
		}
	}
}

// BuildMech generates a deterministic articulated procedural combat mech or sci-fi walker.
func BuildMech(spec MechSpec) (*sceneclothedit1.Scene, MechStats, error) {
	norm, err := mechResolveSpec(spec)
	if err != nil {
		return nil, MechStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	asm := mechAssembly{segments: norm.segments}

	switch norm.mechType {
	case MechTypeScout:
		mechBuildScout(&asm, norm.weapons, rng)
	case MechTypeAssault:
		mechBuildAssault(&asm, norm.weapons, rng)
	case MechTypeSiege:
		mechBuildSiege(&asm, norm.weapons, rng)
	case MechTypeIndustrial:
		mechBuildIndustrial(&asm, norm.weapons, rng)
	case MechTypeSpiderWalker:
		mechBuildSpiderWalker(&asm, norm.weapons, rng)
	case MechTypeSentinel:
		mechBuildSentinel(&asm, norm.weapons, rng)
	}

	asm.applyProportions(norm.mechProportions, norm.mechType == MechTypeSpiderWalker)
	asm.mechNormalizeAndGround(norm.height)

	armorCol, err := scenescatter.ParseCurveColor(norm.palSpec.armorHex)
	if err != nil {
		return nil, MechStats{}, err
	}
	frameCol, err := scenescatter.ParseCurveColor(norm.palSpec.frameHex)
	if err != nil {
		return nil, MechStats{}, err
	}
	pistonCol, err := scenescatter.ParseCurveColor(norm.palSpec.pistonHex)
	if err != nil {
		return nil, MechStats{}, err
	}
	emissiveCol, err := scenescatter.ParseCurveColor(norm.palSpec.emissiveHex)
	if err != nil {
		return nil, MechStats{}, err
	}
	trimCol, err := scenescatter.ParseCurveColor(norm.palSpec.trimHex)
	if err != nil {
		return nil, MechStats{}, err
	}

	type mechMatDef struct {
		id   uint32
		name string
		mat  scenemodel.Material
	}
	matDefs := []mechMatDef{
		{
			id: 1, name: "armor",
			mat: scenemodel.Material{
				Name:      "armor",
				BaseColor: armorCol,
				Roughness: norm.palSpec.armorRough,
				Metallic:  norm.palSpec.armorMetal,
			},
		},
		{
			id: 2, name: "frame",
			mat: scenemodel.Material{
				Name:      "frame",
				BaseColor: frameCol,
				Roughness: norm.palSpec.frameRough,
				Metallic:  norm.palSpec.frameMetal,
			},
		},
		{
			id: 3, name: "piston",
			mat: scenemodel.Material{
				Name:      "piston",
				BaseColor: pistonCol,
				Roughness: norm.palSpec.pistonRough,
				Metallic:  norm.palSpec.pistonMetal,
			},
		},
		{
			id: 4, name: "emissive",
			mat: scenemodel.Material{
				Name:      "emissive",
				BaseColor: emissiveCol,
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive: math3d.Vec3{
					X: emissiveCol.X * norm.palSpec.emissiveStrength,
					Y: emissiveCol.Y * norm.palSpec.emissiveStrength,
					Z: emissiveCol.Z * norm.palSpec.emissiveStrength,
				},
			},
		},
		{
			id: 5, name: "trim",
			mat: scenemodel.Material{
				Name:      "trim",
				BaseColor: trimCol,
				Roughness: norm.palSpec.trimRough,
				Metallic:  norm.palSpec.trimMetal,
			},
		},
	}

	layerRoot := scene3d.NewNode("main")
	mechRoot := scene3d.NewNode("mech_root")
	if err := layerRoot.AddChild(mechRoot); err != nil {
		return nil, MechStats{}, err
	}

	objects := map[string]*scene3d.Node{
		"mech_root": mechRoot,
	}
	sceneNodes := make(map[string]*scene3d.Node, len(asm.nodes)+1)
	sceneNodes["mech_root"] = mechRoot

	for _, ns := range asm.nodes {
		parentNode, ok := sceneNodes[ns.parent]
		if !ok {
			return nil, MechStats{}, fmt.Errorf("scene: mech node %q parent %q not found", ns.name, ns.parent)
		}
		sn := scene3d.NewNode(ns.name)
		sn.SetPosition(math3d.Vec3{
			X: float32(ns.localPos[0]),
			Y: float32(ns.localPos[1]),
			Z: float32(ns.localPos[2]),
		})
		if ns.name == "mech_torso" && norm.torsoYaw != 0 {
			sn.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(norm.torsoYaw*math.Pi/180.0)))
		}
		if err := parentNode.AddChild(sn); err != nil {
			return nil, MechStats{}, err
		}
		sceneNodes[ns.name] = sn
		objects[ns.name] = sn
	}

	var (
		drawables   []*scenemodel.Drawable
		matNames    = make(map[uint32]string)
		usedMatSet  = make(map[uint32]bool)
		nextMeshID  = uint32(1)
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		nodeInfos   = make([]MechNodeInfo, 0, len(asm.nodes)+1)
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nodeInfos = append(nodeInfos, MechNodeInfo{
		Name:          "mech_root",
		Kind:          "root",
		LocalPosition: [3]float64{0, 0, 0},
		WorldPosition: [3]float64{0, 0, 0},
	})

	for _, ns := range asm.nodes {
		sn := sceneNodes[ns.name]
		worldMat := sn.WorldMatrix()
		slots := ns.builders.mechSlots()
		var parts []scenemodel.Part
		nodeTris := 0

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
			if len(mesh.UVs) != len(mesh.Positions) {
				hasUVs = false
			}
			if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
				return nil, MechStats{}, fmt.Errorf("scene: mech %s %s/%s tangents: %w", norm.mechType, ns.name, md.name, err)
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
			return nil, MechStats{}, fmt.Errorf("scene: mech %s node %s produced no geometry", norm.mechType, ns.name)
		}

		drawables = append(drawables, &scenemodel.Drawable{
			Node:   sn,
			Object: ns.name,
			Parts:  parts,
		})

		wt := sn.WorldTransform()
		nodeInfos = append(nodeInfos, MechNodeInfo{
			Name:          ns.name,
			Parent:        ns.parent,
			Kind:          "mesh",
			LocalPosition: vec3ToArray64(sn.Local.Pos),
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

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layerRoot},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID - 1),
		Materials: len(usedMats),
	}

	fileStem := "mech_" + strings.ReplaceAll(norm.mechType, "-", "_")
	sc := &sceneclothedit1.Scene{
		Path:          fileStem + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	stats := MechStats{
		Type:        norm.mechType,
		Height:      norm.height,
		Palette:     norm.palette,
		Weapons:     norm.weapons,
		Seed:        norm.seed,
		Nodes:       nodeInfos,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// ExportMechGLB exports a generated mech Scene to binary glTF 2.0 (.glb) preserving
// its full articulated node hierarchy (mech_root -> mech_pelvis -> torso/head/arms/legs).
func ExportMechGLB(sc *sceneclothedit1.Scene, stats MechStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil mech scene")
	}
	return sceneexportglb.ExportGLB(sc.Built, nil)
}

// BuildMechSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, with dramatic hangar lighting and hero low-angle framing.
func BuildMechSceneYAML(glbRef string, stats MechStats) ([]byte, error) {
	h := stats.Height
	if !sceneprop.IsPositiveFinite(h) || h <= 0 {
		h = DefaultMechHeight(stats.Type)
	}
	spanX := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	spanZ := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	maxSpan := math.Max(h, math.Max(spanX, spanZ))
	if maxSpan < 2.0 {
		maxSpan = 2.0
	}

	// Hero low-angle three-quarter framing looking up at the mech's chest/head.
	dist := maxSpan * 1.65
	heroX := dist * 0.62
	heroY := h * 0.24
	heroZ := dist * 0.88
	targetY := h * 0.54
	heroPitch, heroYaw := scenebiome.LookAtEuler(heroX, heroY, heroZ, 0, targetY, 0)

	// Secondary hangar inspection camera from a higher rear-quarter angle.
	ovX := -dist * 0.78
	ovY := h * 0.92
	ovZ := dist * 0.85
	ovPitch, ovYaw := scenebiome.LookAtEuler(ovX, ovY, ovZ, 0, h*0.48, 0)

	fov := float32(42)
	near := float32(0.1)
	far := float32(math.Max(200, maxSpan*24))

	title := strings.ToUpper(stats.Type[:1]) + stats.Type[1:] + " Combat Mech"
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "hero_cam",
						Name: "Hero Low-Angle Camera",
						X:    scenebiome.RoundF32Signed(heroX),
						Y:    scenebiome.RoundF32Signed(heroY),
						PosZ: scenebiome.RoundF32Signed(heroZ),
						RotX: scenebiome.RoundF32Signed(heroPitch),
						RotY: scenebiome.RoundF32Signed(heroYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "hangar_cam",
						Name: "Hangar Overview Camera",
						X:    scenebiome.RoundF32Signed(ovX),
						Y:    scenebiome.RoundF32Signed(ovY),
						PosZ: scenebiome.RoundF32Signed(ovZ),
						RotX: scenebiome.RoundF32Signed(ovPitch),
						RotY: scenebiome.RoundF32Signed(ovYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:     "mech",
						Name:   title,
						Groups: []string{"mech", stats.Type, stats.Palette},
						Model:  glbRef,
					},
				},
			},
		},
	}

	moodPreset := "cyberpunk"
	if stats.Palette == MechPaletteDesert {
		moodPreset = "sunset"
	} else if stats.Palette == MechPaletteArctic {
		moodPreset = "snow"
	}
	if _, err := scenelighting.ApplyMood(doc, moodPreset, scenelighting.MoodOptions{Intensity: 1.15, Fog: 0.35}); err != nil {
		return nil, fmt.Errorf("scene: apply mech hangar mood %q: %w", moodPreset, err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate mech scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode mech scene: %w", err)
	}
	return encoded, nil
}

// mechAddSlopedPlate adds an angled armor plate centered at center, tilted by pitchRad around X.
func mechAddSlopedPlate(b *mechMeshBuilder, center [3]float64, sx, sy, sz, pitchRad float64) {
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, cp, sp}
	az := [3]float64{0, -sp, cp}
	b.AddOrientedBox(center, ax, ay, az, sx, sy, sz)
}

// mechAddMissilePod adds a rectangular shoulder/dorsal missile pod with recessed launch tubes.
func mechAddMissilePod(p *mechPartBuilders, cx, cy, cz, w, h, d float64, rows, cols int) {
	defer p.weapon([3]float64{cx, cy - h*0.5, cz})()
	p.armor.AddBox(cx-w*0.5, cx+w*0.5, cy-h*0.5, cy+h*0.5, cz-d*0.5, cz+d*0.5)
	p.trim.AddBox(cx-w*0.52, cx+w*0.52, cy+h*0.36, cy+h*0.52, cz-d*0.46, cz+d*0.46)
	p.frame.AddBox(cx-w*0.44, cx+w*0.44, cy-h*0.42, cy+h*0.42, cz+d*0.46, cz+d*0.53)
	for r := range rows {
		for c := range cols {
			u := (float64(c)+0.5)/float64(cols) - 0.5
			v := (float64(r)+0.5)/float64(rows) - 0.5
			tx := cx + u*w*0.74
			ty := cy + v*h*0.70
			rad := math.Min(w/float64(cols), h/float64(rows)) * 0.28
			p.piston.AddCylinderAxis([3]float64{tx, ty, cz + d*0.42}, [3]float64{tx, ty, cz + d*0.56}, rad, rad, 8, true, true)
			p.emissive.AddCylinderAxis([3]float64{tx, ty, cz + d*0.54}, [3]float64{tx, ty, cz + d*0.58}, rad*0.55, rad*0.35, 8, true, true)
		}
	}
}

// mechAddRotaryCannon adds a 6-barrel rotary autocannon along +Z starting at (0, y, z0).
func mechAddRotaryCannon(p *mechPartBuilders, x, y, z0, length, radius float64) {
	p.armor.AddBox(x-radius*1.4, x+radius*1.4, y-radius*1.3, y+radius*1.3, z0-length*0.32, z0+length*0.18)
	p.frame.AddCylinderAxis([3]float64{x, y, z0 + length*0.14}, [3]float64{x, y, z0 + length*0.26}, radius*1.15, radius*1.10, 12, true, true)
	p.trim.AddCylinderAxis([3]float64{x, y, z0 + length*0.78}, [3]float64{x, y, z0 + length*0.86}, radius*1.08, radius*1.08, 12, true, true)
	// Drum ammo feed underneath receiver.
	p.piston.AddCylinderAxis([3]float64{x - radius*1.1, y - radius*1.2, z0 - length*0.08}, [3]float64{x + radius*1.1, y - radius*1.2, z0 - length*0.08}, radius*0.85, radius*0.85, 12, true, true)
	// 6 rotating barrels.
	ringR := radius * 0.64
	bRad := radius * 0.20
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		bx := x + math.Cos(ang)*ringR
		by := y + math.Sin(ang)*ringR
		p.piston.AddCylinderAxis([3]float64{bx, by, z0 + length*0.22}, [3]float64{bx, by, z0 + length}, bRad, bRad*0.92, 8, true, true)
	}
}

// mechAddPlasmaRifle adds a sci-fi plasma/rail cannon with glowing accelerator rails along +Z.
func mechAddPlasmaRifle(p *mechPartBuilders, x, y, z0, length, w float64) {
	p.armor.AddBox(x-w*0.55, x+w*0.55, y-w*0.50, y+w*0.52, z0-length*0.24, z0+length*0.35)
	p.frame.AddBox(x-w*0.38, x+w*0.38, y-w*0.42, y-w*0.18, z0+length*0.30, z0+length*0.95)
	p.frame.AddBox(x-w*0.38, x+w*0.38, y+w*0.18, y+w*0.42, z0+length*0.30, z0+length*0.95)
	p.emissive.AddBox(x-w*0.22, x+w*0.22, y-w*0.16, y+w*0.16, z0+length*0.28, z0+length*0.92)
	// Cooling coil rings.
	for i := range 3 {
		rz := z0 + length*(0.42+float64(i)*0.18)
		p.trim.AddBox(x-w*0.46, x+w*0.46, y-w*0.48, y+w*0.48, rz, rz+length*0.05)
	}
}

// mechAddEnergyBlade adds a sleek sci-fi energy blade emitter along +Z.
func mechAddEnergyBlade(p *mechPartBuilders, x, y, z0, length, width float64) {
	p.frame.AddBox(x-width*0.45, x+width*0.45, y-width*0.35, y+width*0.35, z0-length*0.12, z0+length*0.16)
	p.armor.AddBox(x-width*0.55, x+width*0.55, y-width*0.18, y+width*0.42, z0-length*0.06, z0+length*0.14)
	// Tapered glowing energy blade segments.
	p.emissive.AddCylinderAxis([3]float64{x, y, z0 + length*0.14}, [3]float64{x, y, z0 + length*0.72}, width*0.26, width*0.18, 4, true, true)
	p.emissive.AddCylinderAxis([3]float64{x, y, z0 + length*0.72}, [3]float64{x, y, z0 + length}, width*0.18, width*0.02, 4, true, true)
}

// mechAddHydraulicClaw adds an articulated industrial power-claw pincer along +Z.
func mechAddHydraulicClaw(p *mechPartBuilders, x, y, z0, scale float64) {
	// Wrist rotator drum.
	p.frame.AddCylinderAxis([3]float64{x, y, z0 - 0.08*scale}, [3]float64{x, y, z0 + 0.14*scale}, 0.16*scale, 0.15*scale, 12, true, true)
	p.trim.AddBox(x-0.18*scale, x+0.18*scale, y-0.14*scale, y+0.14*scale, z0+0.10*scale, z0+0.24*scale)
	// Twin upper and lower pincer jaws.
	for _, sgn := range []float64{-1, 1} {
		jawRoot := [3]float64{x, y + sgn*0.12*scale, z0 + 0.22*scale}
		jawMid := [3]float64{x, y + sgn*0.24*scale, z0 + 0.46*scale}
		jawTip := [3]float64{x, y + sgn*0.08*scale, z0 + 0.72*scale}
		p.armor.AddCylinderAxis(jawRoot, jawMid, 0.075*scale, 0.062*scale, 6, true, true)
		p.frame.AddCylinderAxis(jawMid, jawTip, 0.058*scale, 0.030*scale, 6, true, true)
		p.piston.AddCylinderAxis([3]float64{x, y + sgn*0.06*scale, z0 + 0.14*scale}, jawMid, 0.028*scale, 0.024*scale, 8, true, true)
	}
}

// ============================================================================
// 1. SCOUT: lightweight reverse-joint chicken-walker recon mech (default 4.5m)
// ============================================================================
func mechBuildScout(asm *mechAssembly, weapons string, rng *sceneprop.PropRNG) {
	hipY := 2.45
	hipX := 0.56
	jitter := rng.RangeF(0.97, 1.03)

	// --- mech_pelvis ---
	pelvis := asm.mechAddNode("mech_pelvis", "mech_root", [3]float64{0, hipY, 0})
	pb := &pelvis.builders
	pb.frame.AddBox(-0.42, 0.42, -0.18, 0.22, -0.34, 0.36)
	pb.armor.AddBox(-0.26, 0.26, -0.26, 0.18, 0.14, 0.46)
	pb.piston.AddCylinderAxis([3]float64{-hipX, 0, 0}, [3]float64{hipX, 0, 0}, 0.11, 0.11, 12, true, true)
	pb.frame.AddCylinder(0, 0, 0.20, 0.36, 0.24, 14)

	// --- mech_torso ---
	torso := asm.mechAddNode("mech_torso", "mech_pelvis", [3]float64{0, 0.34, 0.06})
	tb := &torso.builders
	// Forward-leaning aerodynamic recon hull.
	tb.armor.AddBox(-0.62*jitter, 0.62*jitter, 0.0, 0.92, -0.46, 0.58)
	mechAddSlopedPlate(&tb.armor, [3]float64{0, 0.52, 0.62}, 1.06*jitter, 0.72, 0.16, 0.32)
	tb.trim.AddMirroredBox(0.58*jitter, 0.72*jitter, 0.18, 0.74, -0.32, 0.36)
	// Side air intakes.
	tb.frame.AddMirroredBox(0.46*jitter, 0.68*jitter, 0.44, 0.84, 0.10, 0.52)
	// Rear jump-jet pack with twin angled thruster nozzles & glowing cores.
	tb.armor.AddBox(-0.48, 0.48, 0.16, 0.96, -0.84, -0.44)
	tb.piston.AddMirroredCylinderAxis([3]float64{0.28, 0.36, -0.78}, [3]float64{0.34, -0.06, -1.02}, 0.16, 0.12, 12, true, true)
	tb.emissive.AddMirroredCylinderAxis([3]float64{0.34, -0.02, -0.98}, [3]float64{0.36, -0.10, -1.06}, 0.10, 0.07, 10, true, true)
	// Dorsal recon antenna mast.
	tb.frame.AddCylinderAxis([3]float64{-0.36, 0.94, -0.58}, [3]float64{-0.42, 1.56, -0.76}, 0.024, 0.012, 8, true, true)
	if weapons == MechWeaponsHeavy {
		mechAddMissilePod(tb, 0.44, 1.14, -0.18, 0.36, 0.34, 0.46, 2, 2)
		mechAddMissilePod(tb, -0.44, 1.14, -0.18, 0.36, 0.34, 0.46, 2, 2)
	}

	// --- mech_head (sensor dome) ---
	head := asm.mechAddNode("mech_head", "mech_torso", [3]float64{0, 0.96, 0.22})
	hb := &head.builders
	hb.frame.AddCylinder(0, 0, -0.08, 0.10, 0.22, 12)
	hb.armor.AddUVSphere([3]float64{0, 0.24, 0.0}, 0.34, 0.26, 0.40, 10, 14)
	// Wide glowing recon visor strip.
	hb.emissive.AddBox(-0.26, 0.26, 0.18, 0.29, 0.30, 0.42)
	hb.trim.AddBox(-0.18, 0.18, 0.44, 0.52, -0.20, 0.24)
	// Twin sensor ear pods.
	hb.frame.AddMirroredCylinderAxis([3]float64{0.32, 0.24, -0.04}, [3]float64{0.44, 0.24, -0.04}, 0.09, 0.07, 10, true, true)

	// --- mech_arm_l & mech_arm_r ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_arm_l", -1}, {"mech_arm_r", 1}} {
		arm := asm.mechAddNode(side.name, "mech_torso", [3]float64{side.sgn * 0.84 * jitter, 0.62, 0.04})
		ab := &arm.builders
		ab.frame.AddUVSphere([3]float64{0, 0, 0}, 0.16, 0.16, 0.16, 8, 10)
		ab.armor.AddBox(-0.18, 0.18, -0.08, 0.24, -0.22, 0.22)
		ab.frame.AddCylinderAxis([3]float64{0, -0.06, 0}, [3]float64{side.sgn * 0.08, -0.52, -0.04}, 0.10, 0.09, 10, true, true)
		ab.piston.AddUVSphere([3]float64{side.sgn * 0.08, -0.54, -0.04}, 0.11, 0.11, 0.11, 8, 10)
		ab.armor.AddBox(side.sgn*0.08-0.13, side.sgn*0.08+0.13, -0.68, -0.44, -0.08, 0.48)

		ax := side.sgn * 0.08
		mounted := ab.weapon([3]float64{ax, -0.56, 0.48})
		switch weapons {
		case MechWeaponsStandard:
			// Twin light autocannons.
			ab.frame.AddCylinderAxis([3]float64{ax - 0.05, -0.56, 0.44}, [3]float64{ax - 0.05, -0.56, 1.38}, 0.036, 0.030, 8, true, true)
			ab.frame.AddCylinderAxis([3]float64{ax + 0.05, -0.56, 0.44}, [3]float64{ax + 0.05, -0.56, 1.38}, 0.036, 0.030, 8, true, true)
			ab.trim.AddBox(ax-0.10, ax+0.10, -0.62, -0.50, 0.72, 0.84)
		case MechWeaponsHeavy:
			mechAddPlasmaRifle(ab, ax, -0.56, 0.48, 1.15, 0.26)
		case MechWeaponsMelee:
			mechAddEnergyBlade(ab, ax, -0.56, 0.48, 1.05, 0.22)
		case MechWeaponsUnarmed:
			// Streamlined recon sensor pods.
			ab.emissive.AddUVSphere([3]float64{ax, -0.56, 0.52}, 0.08, 0.08, 0.08, 8, 10)
		}
		mounted()
	}

	// --- mech_leg_l & mech_leg_r (reverse-joint chicken-walker legs) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_leg_l", -1}, {"mech_leg_r", 1}} {
		leg := asm.mechAddNode(side.name, "mech_pelvis", [3]float64{side.sgn * hipX, 0, 0})
		lb := &leg.builders
		// Hip drum.
		lb.frame.AddCylinderAxis([3]float64{-0.12, 0, 0}, [3]float64{0.12, 0, 0}, 0.18, 0.18, 12, true, true)
		// Forward-angled thigh.
		knee := [3]float64{side.sgn * 0.10, -0.82, 0.44}
		lb.armor.AddCylinderAxis([3]float64{0, 0, 0}, knee, 0.18, 0.15, 8, true, true)
		lb.frame.AddCylinderAxis([3]float64{knee[0] - 0.14, knee[1], knee[2]}, [3]float64{knee[0] + 0.14, knee[1], knee[2]}, 0.14, 0.14, 12, true, true)
		// Reverse-angled shin sweeping backward.
		hock := [3]float64{side.sgn * 0.12, -1.78, -0.34}
		lb.armor.AddCylinderAxis(knee, hock, 0.14, 0.11, 8, true, true)
		// Hydraulic piston strut behind thigh-to-hock.
		lb.piston.AddCylinderAxis([3]float64{0, -0.14, -0.16}, [3]float64{hock[0], hock[1] + 0.18, hock[2] - 0.08}, 0.045, 0.040, 8, true, true)
		lb.frame.AddCylinderAxis([3]float64{hock[0] - 0.12, hock[1], hock[2]}, [3]float64{hock[0] + 0.12, hock[1], hock[2]}, 0.12, 0.12, 10, true, true)
		// Lower tarsus descending forward to ankle.
		ankle := [3]float64{side.sgn * 0.10, -2.30, 0.08}
		lb.frame.AddCylinderAxis(hock, ankle, 0.10, 0.09, 8, true, true)
		// 3-toed talon foot grounded at -hipY.
		footY := -hipY
		lb.armor.AddBox(ankle[0]-0.18, ankle[0]+0.18, footY, ankle[1]+0.06, ankle[2]-0.18, ankle[2]+0.24)
		// Two front claws + rear spur.
		lb.frame.AddBox(ankle[0]-0.24, ankle[0]-0.06, footY, footY+0.12, ankle[2]+0.20, ankle[2]+0.56)
		lb.frame.AddBox(ankle[0]+0.06, ankle[0]+0.24, footY, footY+0.12, ankle[2]+0.20, ankle[2]+0.56)
		lb.trim.AddBox(ankle[0]-0.10, ankle[0]+0.10, footY, footY+0.11, ankle[2]-0.46, ankle[2]-0.14)
	}
}

// ============================================================================
// 2. ASSAULT: heavy broad-shouldered frontline battlemech (default 7.5m)
// ============================================================================
func mechBuildAssault(asm *mechAssembly, weapons string, rng *sceneprop.PropRNG) {
	hipY := 3.65
	hipX := 0.98
	shoulderW := rng.RangeF(1.78, 1.92)

	// --- mech_pelvis ---
	pelvis := asm.mechAddNode("mech_pelvis", "mech_root", [3]float64{0, hipY, 0})
	pb := &pelvis.builders
	pb.frame.AddBox(-0.76, 0.76, -0.30, 0.34, -0.56, 0.56)
	pb.armor.AddBox(-0.44, 0.44, -0.48, 0.28, 0.24, 0.72)
	pb.armor.AddMirroredBox(0.56, 0.88, -0.18, 0.36, -0.46, 0.48)
	pb.piston.AddCylinderAxis([3]float64{-hipX, 0, 0}, [3]float64{hipX, 0, 0}, 0.18, 0.18, 14, true, true)
	pb.frame.AddCylinder(0, 0, 0.32, 0.58, 0.48, 16)

	// --- mech_torso ---
	torso := asm.mechAddNode("mech_torso", "mech_pelvis", [3]float64{0, 0.56, 0.04})
	tb := &torso.builders
	// Heavy broad armored chest block.
	tb.armor.AddBox(-1.26, 1.26, 0.0, 1.82, -0.78, 0.92)
	mechAddSlopedPlate(&tb.armor, [3]float64{0, 1.14, 0.98}, 2.10, 1.10, 0.26, 0.24)
	// Armored chest vents & glowing cockpit viewport slit.
	tb.frame.AddMirroredBox(0.54, 1.04, 0.42, 0.92, 0.88, 1.04)
	tb.emissive.AddBox(-0.46, 0.46, 1.18, 1.34, 0.96, 1.12)
	tb.trim.AddBox(-0.82, 0.82, 0.08, 0.24, 0.88, 1.02)
	// High armored collar guard around head.
	tb.armor.AddBox(-0.74, 0.74, 1.76, 2.08, -0.68, -0.26)
	tb.armor.AddMirroredBox(0.58, 0.82, 1.76, 2.04, -0.42, 0.36)
	// Rear fusion reactor backpack with twin vertical exhaust stacks.
	tb.frame.AddBox(-0.92, 0.92, 0.18, 1.66, -1.36, -0.76)
	tb.piston.AddMirroredCylinderAxis([3]float64{0.58, 0.52, -1.24}, [3]float64{0.64, 1.88, -1.32}, 0.16, 0.14, 12, true, true)
	tb.emissive.AddBox(-0.34, 0.34, 0.68, 1.24, -1.40, -1.32)

	// Twin shoulder missile pods (unless unarmed).
	if weapons != MechWeaponsUnarmed {
		rows, cols := 2, 3
		if weapons == MechWeaponsHeavy {
			rows, cols = 3, 3
		}
		mechAddMissilePod(tb, -1.06, 2.16, -0.06, 0.72, 0.56, 0.76, rows, cols)
		mechAddMissilePod(tb, 1.06, 2.16, -0.06, 0.72, 0.56, 0.76, rows, cols)
	}

	// --- mech_head ---
	head := asm.mechAddNode("mech_head", "mech_torso", [3]float64{0, 1.92, 0.16})
	hb := &head.builders
	hb.frame.AddCylinder(0, 0, -0.10, 0.14, 0.30, 12)
	hb.armor.AddBox(-0.38, 0.38, 0.10, 0.64, -0.42, 0.44)
	mechAddSlopedPlate(&hb.armor, [3]float64{0, 0.68, 0.0}, 0.68, 0.16, 0.78, -0.10)
	hb.emissive.AddBox(-0.30, 0.30, 0.32, 0.44, 0.42, 0.50)
	hb.trim.AddMirroredBox(0.36, 0.46, 0.24, 0.56, -0.16, 0.18)

	// --- mech_arm_l & mech_arm_r ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_arm_l", -1}, {"mech_arm_r", 1}} {
		arm := asm.mechAddNode(side.name, "mech_torso", [3]float64{side.sgn * shoulderW, 1.44, 0.04})
		ab := &arm.builders
		// Massive armored shoulder pauldron.
		ab.frame.AddCylinderAxis([3]float64{-side.sgn * 0.54, 0, 0}, [3]float64{0, 0, 0}, 0.22, 0.22, 12, true, true)
		ab.armor.AddBox(-0.42, 0.42, -0.22, 0.52, -0.48, 0.48)
		ab.trim.AddBox(-0.44, 0.44, 0.38, 0.54, -0.42, 0.42)
		// Upper arm + elbow actuator + armored forearm.
		ab.frame.AddBox(-0.22, 0.22, -1.16, -0.16, -0.22, 0.22)
		ab.piston.AddCylinderAxis([3]float64{-0.26, -1.18, 0}, [3]float64{0.26, -1.18, 0}, 0.18, 0.18, 12, true, true)
		ab.armor.AddBox(-0.28, 0.28, -1.44, -0.96, -0.22, 0.86)

		mounted := ab.weapon([3]float64{0, -1.20, 0.86})
		switch weapons {
		case MechWeaponsStandard:
			if side.sgn > 0 {
				mechAddRotaryCannon(ab, 0, -1.20, 0.88, 1.75, 0.24)
			} else {
				mechAddPlasmaRifle(ab, 0, -1.20, 0.86, 1.65, 0.44)
			}
		case MechWeaponsHeavy:
			mechAddRotaryCannon(ab, 0, -1.20, 0.88, 1.95, 0.27)
		case MechWeaponsMelee:
			if side.sgn > 0 {
				mechAddEnergyBlade(ab, 0, -1.20, 0.86, 1.80, 0.38)
			} else {
				mechAddHydraulicClaw(ab, 0, -1.20, 0.86, 1.25)
			}
		case MechWeaponsUnarmed:
			ab.frame.AddBox(-0.22, 0.22, -1.36, -1.04, 0.84, 1.18)
		}
		mounted()
	}

	// --- mech_leg_l & mech_leg_r (heavy hydraulic bipedal legs) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_leg_l", -1}, {"mech_leg_r", 1}} {
		leg := asm.mechAddNode(side.name, "mech_pelvis", [3]float64{side.sgn * hipX, 0, 0})
		lb := &leg.builders
		// Armored thigh.
		lb.frame.AddUVSphere([3]float64{0, 0, 0}, 0.28, 0.28, 0.28, 10, 12)
		lb.armor.AddBox(-0.38, 0.38, -1.52, -0.06, -0.40, 0.44)
		lb.trim.AddBox(-0.40, 0.40, -0.96, -0.78, -0.34, 0.46)
		// Knee joint & armored knee guard.
		lb.frame.AddCylinderAxis([3]float64{-0.36, -1.62, 0.04}, [3]float64{0.36, -1.62, 0.04}, 0.24, 0.24, 12, true, true)
		lb.armor.AddBox(-0.34, 0.34, -1.86, -1.38, 0.28, 0.56)
		// Heavy shin + dual rear hydraulic pistons.
		lb.armor.AddBox(-0.42, 0.42, -3.26, -1.68, -0.38, 0.46)
		lb.piston.AddCylinderAxis([3]float64{-0.20, -1.68, -0.44}, [3]float64{-0.20, -3.16, -0.42}, 0.08, 0.07, 10, true, true)
		lb.piston.AddCylinderAxis([3]float64{0.20, -1.68, -0.44}, [3]float64{0.20, -3.16, -0.42}, 0.08, 0.07, 10, true, true)
		// Wide armored foot with dual front toes and heel spur grounded at -hipY.
		footY := -hipY
		lb.frame.AddCylinderAxis([3]float64{-0.32, -3.32, 0}, [3]float64{0.32, -3.32, 0}, 0.20, 0.20, 12, true, true)
		lb.armor.AddBox(-0.52, 0.52, footY, -3.26, -0.48, 0.54)
		lb.armor.AddBox(-0.54, -0.08, footY, footY+0.26, 0.48, 0.98)
		lb.armor.AddBox(0.08, 0.54, footY, footY+0.26, 0.48, 0.98)
		lb.trim.AddBox(-0.34, 0.34, footY, footY+0.24, -0.82, -0.44)
	}
}

// ============================================================================
// 3. SIEGE: massive artillery / quad-barrel bunker siege mech (default 9.0m)
// ============================================================================
func mechBuildSiege(asm *mechAssembly, weapons string, rng *sceneprop.PropRNG) {
	hipY := 4.10
	hipX := 1.48
	mortarTilt := rng.RangeF(0.46, 0.56) // radians upward from +Z

	// --- mech_pelvis ---
	pelvis := asm.mechAddNode("mech_pelvis", "mech_root", [3]float64{0, hipY, 0})
	pb := &pelvis.builders
	pb.frame.AddBox(-1.18, 1.18, -0.42, 0.42, -0.82, 0.82)
	pb.armor.AddBox(-0.68, 0.68, -0.62, 0.36, 0.36, 0.98)
	pb.piston.AddCylinderAxis([3]float64{-hipX, 0, 0}, [3]float64{hipX, 0, 0}, 0.26, 0.26, 14, true, true)
	pb.frame.AddCylinder(0, 0, 0.38, 0.72, 0.86, 16)

	// --- mech_torso (sloped bunker hull + twin back-mounted heavy mortar cannons) ---
	torso := asm.mechAddNode("mech_torso", "mech_pelvis", [3]float64{0, 0.70, 0})
	tb := &torso.builders
	// Wide fortified bunker hull.
	tb.armor.AddBox(-1.82, 1.82, 0.0, 2.24, -1.26, 1.28)
	mechAddSlopedPlate(&tb.armor, [3]float64{0, 1.32, 1.42}, 3.20, 1.46, 0.36, 0.34)
	tb.trim.AddBox(-1.68, 1.68, 0.14, 0.36, 1.24, 1.44)
	// Narrow glowing bunker viewport slit.
	tb.frame.AddBox(-0.82, 0.82, 1.32, 1.62, 1.36, 1.56)
	tb.emissive.AddBox(-0.68, 0.68, 1.40, 1.52, 1.52, 1.62)
	// Heavy rear counter-weight reactor bustle.
	tb.frame.AddBox(-1.42, 1.42, 0.22, 1.92, -1.96, -1.22)
	tb.emissive.AddMirroredBox(0.56, 1.12, 0.72, 1.32, -2.00, -1.92)

	// Twin back-mounted heavy mortar cannons (angled upward toward +Z/+Y).
	if weapons != MechWeaponsUnarmed {
		mLen := 2.95
		if weapons == MechWeaponsHeavy {
			mLen = 3.45
		}
		dy := math.Sin(mortarTilt) * mLen
		dz := math.Cos(mortarTilt) * mLen
		for _, sx := range []float64{-1.02, 1.02} {
			mounted := tb.weapon([3]float64{sx, 2.02, -0.96})
			p0 := [3]float64{sx, 2.18, -0.96}
			pMid := [3]float64{sx, 2.18 + dy*0.42, -0.96 + dz*0.42}
			p1 := [3]float64{sx, 2.18 + dy, -0.96 + dz}
			tb.armor.AddBox(sx-0.38, sx+0.38, 2.02, 2.58, -1.48, -0.46)
			tb.armor.AddCylinderAxis(p0, pMid, 0.30, 0.26, 12, true, true)
			tb.frame.AddCylinderAxis(pMid, p1, 0.22, 0.20, 12, true, true)
			tb.trim.AddCylinderAxis([3]float64{sx, 2.18 + dy*0.90, -0.96 + dz*0.90}, p1, 0.28, 0.28, 12, true, true)
			// Recoil hydraulic cylinder underneath mortar.
			tb.piston.AddCylinderAxis([3]float64{sx, 1.98, -0.82}, [3]float64{sx, 1.98 + dy*0.48, -0.82 + dz*0.48}, 0.08, 0.07, 8, true, true)
			mounted()
		}
	}

	// --- mech_head (low-profile armored command cupola) ---
	head := asm.mechAddNode("mech_head", "mech_torso", [3]float64{0, 2.26, 0.32})
	hb := &head.builders
	hb.armor.AddCylinder(0, 0, 0, 0.44, 0.64, 8)
	hb.frame.AddBox(-0.46, 0.46, 0.34, 0.62, -0.36, 0.42)
	hb.emissive.AddBox(-0.34, 0.34, 0.42, 0.54, 0.38, 0.48)
	hb.trim.AddCylinderAxis([3]float64{0.46, 0.44, -0.22}, [3]float64{0.46, 1.18, -0.22}, 0.032, 0.020, 8, true, true)

	// --- mech_arm_l & mech_arm_r (reinforced shield forearms + heavy siege guns) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_arm_l", -1}, {"mech_arm_r", 1}} {
		arm := asm.mechAddNode(side.name, "mech_torso", [3]float64{side.sgn * 2.48, 1.46, 0.08})
		ab := &arm.builders
		ab.frame.AddCylinderAxis([3]float64{-side.sgn * 0.68, 0, 0}, [3]float64{0, 0, 0}, 0.32, 0.32, 12, true, true)
		// Oversized sloped shoulder bunker pauldrons.
		ab.armor.AddBox(-0.56, 0.56, -0.28, 0.78, -0.68, 0.68)
		ab.trim.AddBox(-0.58, 0.58, 0.60, 0.80, -0.60, 0.60)
		// Upper arm + massive elbow + reinforced shield forearm.
		ab.frame.AddBox(-0.32, 0.32, -1.36, -0.24, -0.32, 0.32)
		ab.piston.AddCylinderAxis([3]float64{-0.38, -1.38, 0}, [3]float64{0.38, -1.38, 0}, 0.24, 0.24, 12, true, true)
		ab.armor.AddBox(-0.44, 0.44, -1.78, -1.04, -0.34, 1.18)
		// Reinforced outer siege shield plate on each forearm.
		ab.armor.AddBox(side.sgn*0.42-0.12, side.sgn*0.42+0.12, -2.06, -0.74, -0.28, 1.24)
		ab.trim.AddBox(side.sgn*0.52-0.06, side.sgn*0.52+0.06, -1.96, -0.84, 0.0, 1.18)

		mounted := ab.weapon([3]float64{0, -1.42, 1.14})
		switch weapons {
		case MechWeaponsStandard:
			// Dual heavy siege barrels per arm (quad-barrel total).
			for _, ox := range []float64{-0.18, 0.18} {
				ab.frame.AddCylinderAxis([3]float64{ox, -1.42, 1.14}, [3]float64{ox, -1.42, 2.75}, 0.11, 0.095, 10, true, true)
				ab.trim.AddCylinderAxis([3]float64{ox, -1.42, 2.52}, [3]float64{ox, -1.42, 2.82}, 0.14, 0.14, 10, true, true)
			}
		case MechWeaponsHeavy:
			// Quad-barrel cluster per arm.
			for _, ox := range []float64{-0.18, 0.18} {
				for _, oy := range []float64{-1.56, -1.26} {
					ab.frame.AddCylinderAxis([3]float64{ox, oy, 1.14}, [3]float64{ox, oy, 2.95}, 0.095, 0.085, 8, true, true)
				}
			}
		case MechWeaponsMelee:
			// Siege battering-ram pile-driver.
			ab.piston.AddCylinderAxis([3]float64{0, -1.42, 1.14}, [3]float64{0, -1.42, 2.45}, 0.24, 0.20, 10, true, true)
			ab.trim.AddBox(-0.46, 0.46, -1.82, -1.02, 2.36, 2.66)
		case MechWeaponsUnarmed:
			ab.frame.AddBox(-0.34, 0.34, -1.68, -1.16, 1.16, 1.56)
		}
		mounted()
	}

	// --- mech_leg_l & mech_leg_r (massive braced pillar legs + wide stabilizer feet) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_leg_l", -1}, {"mech_leg_r", 1}} {
		leg := asm.mechAddNode(side.name, "mech_pelvis", [3]float64{side.sgn * hipX, 0, 0})
		lb := &leg.builders
		lb.frame.AddUVSphere([3]float64{0, 0, 0}, 0.38, 0.38, 0.38, 10, 12)
		lb.armor.AddBox(-0.56, 0.56, -1.78, -0.08, -0.56, 0.62)
		lb.frame.AddCylinderAxis([3]float64{-0.52, -1.88, 0}, [3]float64{0.52, -1.88, 0}, 0.34, 0.34, 12, true, true)
		lb.armor.AddBox(-0.50, 0.50, -2.24, -1.52, 0.42, 0.78)
		lb.armor.AddBox(-0.62, 0.62, -3.62, -1.94, -0.58, 0.66)
		lb.piston.AddCylinderAxis([3]float64{-0.32, -1.90, -0.66}, [3]float64{-0.32, -3.56, -0.64}, 0.11, 0.10, 10, true, true)
		lb.piston.AddCylinderAxis([3]float64{0.32, -1.90, -0.66}, [3]float64{0.32, -3.56, -0.64}, 0.11, 0.10, 10, true, true)
		// Wide 4-pad braced siege foot grounded at -hipY.
		footY := -hipY
		lb.armor.AddBox(-0.82, 0.82, footY, -3.56, -0.78, 0.82)
		for _, sx := range []float64{-0.64, 0.64} {
			for _, sz := range []float64{-0.88, 0.94} {
				lb.frame.AddBox(sx-0.28, sx+0.28, footY, footY+0.34, sz-0.32, sz+0.32)
			}
		}
		lb.trim.AddBox(-0.84, 0.84, footY+0.26, footY+0.44, -0.72, 0.76)
	}
}

// ============================================================================
// 4. INDUSTRIAL: utilitarian loader exosuit with roll-cage & claws (default 3.6m)
// ============================================================================
func mechBuildIndustrial(asm *mechAssembly, weapons string, rng *sceneprop.PropRNG) {
	hipY := 1.65
	hipX := 0.52
	_ = rng.RangeF(0.98, 1.02)

	// --- mech_pelvis ---
	pelvis := asm.mechAddNode("mech_pelvis", "mech_root", [3]float64{0, hipY, 0})
	pb := &pelvis.builders
	pb.frame.AddBox(-0.46, 0.46, -0.18, 0.22, -0.34, 0.34)
	pb.trim.AddBox(-0.48, 0.48, -0.06, 0.12, 0.28, 0.40)
	pb.piston.AddCylinderAxis([3]float64{-hipX, 0, 0}, [3]float64{hipX, 0, 0}, 0.11, 0.11, 12, true, true)
	pb.frame.AddCylinder(0, 0, 0.20, 0.34, 0.32, 14)

	// --- mech_torso (open roll-cage cockpit + floodlights + rear battery pack) ---
	torso := asm.mechAddNode("mech_torso", "mech_pelvis", [3]float64{0, 0.32, 0})
	tb := &torso.builders
	// Cockpit deck floor & armored rear bulkhead.
	tb.armor.AddBox(-0.62, 0.62, 0.0, 0.22, -0.44, 0.56)
	tb.armor.AddBox(-0.62, 0.62, 0.18, 1.24, -0.52, -0.26)
	// Internal pilot seat & glowing instrument console.
	tb.frame.AddBox(-0.26, 0.26, 0.22, 0.92, -0.26, -0.06)
	tb.frame.AddBox(-0.26, 0.26, 0.22, 0.42, -0.10, 0.24)
	tb.emissive.AddBox(-0.24, 0.24, 0.56, 0.68, 0.36, 0.46)
	// Tubular hazard roll-cage bars around pilot.
	cageCorners := [][2][3]float64{
		{{-0.56, 0.20, 0.52}, {-0.52, 1.34, 0.36}},
		{{0.56, 0.20, 0.52}, {0.52, 1.34, 0.36}},
		{{-0.56, 0.20, -0.34}, {-0.52, 1.34, -0.34}},
		{{0.56, 0.20, -0.34}, {0.52, 1.34, -0.34}},
		{{-0.52, 1.34, 0.36}, {0.52, 1.34, 0.36}},
		{{-0.52, 1.34, -0.34}, {0.52, 1.34, -0.34}},
		{{-0.52, 1.34, -0.34}, {-0.52, 1.34, 0.36}},
		{{0.52, 1.34, -0.34}, {0.52, 1.34, 0.36}},
		{{-0.56, 0.62, 0.50}, {0.56, 0.62, 0.50}},
	}
	for _, seg := range cageCorners {
		tb.armor.AddCylinderAxis(seg[0], seg[1], 0.045, 0.045, 8, true, true)
	}
	// Dual top-mounted glowing floodlights.
	tb.frame.AddMirroredBox(0.28, 0.48, 1.36, 1.54, 0.20, 0.42)
	tb.emissive.AddMirroredBox(0.30, 0.46, 1.38, 1.52, 0.40, 0.46)
	// Bulky rear battery pack with charge indicator strip & hazard bumper.
	tb.armor.AddBox(-0.56, 0.56, 0.14, 1.18, -1.08, -0.50)
	tb.trim.AddBox(-0.58, 0.58, 0.16, 0.34, -1.10, -0.52)
	tb.emissive.AddBox(-0.28, 0.28, 0.84, 0.96, -1.12, -1.06)
	tb.piston.AddMirroredCylinderAxis([3]float64{0.34, 0.42, -0.52}, [3]float64{0.34, 0.96, -0.52}, 0.05, 0.05, 8, true, true)

	// --- mech_head (roof strobe beacon & sensor bar) ---
	head := asm.mechAddNode("mech_head", "mech_torso", [3]float64{0, 1.38, -0.02})
	hb := &head.builders
	hb.frame.AddBox(-0.34, 0.34, 0.0, 0.14, -0.22, 0.22)
	hb.trim.AddCylinder(0, 0, 0.12, 0.24, 0.14, 12)
	hb.emissive.AddCylinder(0, 0, 0.22, 0.38, 0.11, 12)

	// --- mech_arm_l & mech_arm_r (heavy hydraulic power-claw arms) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_arm_l", -1}, {"mech_arm_r", 1}} {
		arm := asm.mechAddNode(side.name, "mech_torso", [3]float64{side.sgn * 0.86, 0.94, 0.02})
		ab := &arm.builders
		ab.frame.AddCylinderAxis([3]float64{-side.sgn * 0.28, 0, 0}, [3]float64{0, 0, 0}, 0.14, 0.14, 10, true, true)
		ab.armor.AddBox(-0.22, 0.22, -0.16, 0.24, -0.24, 0.24)
		ab.trim.AddBox(-0.24, 0.24, 0.16, 0.26, -0.20, 0.20)
		// Heavy hydraulic boom upper arm + external actuator piston.
		ab.frame.AddBox(-0.14, 0.14, -0.76, -0.12, -0.14, 0.14)
		ab.piston.AddCylinderAxis([3]float64{side.sgn * 0.16, -0.14, -0.16}, [3]float64{side.sgn * 0.16, -0.74, -0.14}, 0.045, 0.040, 8, true, true)
		ab.armor.AddBox(-0.18, 0.18, -0.92, -0.62, -0.14, 0.58)

		mounted := ab.weapon([3]float64{0, -0.76, 0.56})
		switch weapons {
		case MechWeaponsStandard:
			mechAddHydraulicClaw(ab, 0, -0.76, 0.56, 0.85)
		case MechWeaponsHeavy:
			if side.sgn > 0 {
				mechAddPlasmaRifle(ab, 0, -0.76, 0.56, 0.98, 0.28)
			} else {
				mechAddHydraulicClaw(ab, 0, -0.76, 0.56, 0.95)
			}
		case MechWeaponsMelee:
			mechAddHydraulicClaw(ab, 0, -0.76, 0.56, 1.05)
			mechAddEnergyBlade(ab, side.sgn*0.18, -0.76, 0.56, 0.82, 0.18)
		case MechWeaponsUnarmed:
			// Flat cargo forklift tines.
			ab.frame.AddBox(-0.18, 0.18, -0.88, -0.66, 0.56, 0.72)
			ab.trim.AddBox(-0.14, -0.06, -0.84, -0.78, 0.70, 1.18)
			ab.trim.AddBox(0.06, 0.14, -0.84, -0.78, 0.70, 1.18)
		}
		mounted()
	}

	// --- mech_leg_l & mech_leg_r (sturdy industrial legs with work boots) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_leg_l", -1}, {"mech_leg_r", 1}} {
		leg := asm.mechAddNode(side.name, "mech_pelvis", [3]float64{side.sgn * hipX, 0, 0})
		lb := &leg.builders
		lb.frame.AddUVSphere([3]float64{0, 0, 0}, 0.16, 0.16, 0.16, 8, 10)
		lb.armor.AddBox(-0.20, 0.20, -0.74, -0.04, -0.22, 0.24)
		lb.frame.AddCylinderAxis([3]float64{-0.20, -0.78, 0}, [3]float64{0.20, -0.78, 0}, 0.14, 0.14, 10, true, true)
		lb.armor.AddBox(-0.22, 0.22, -1.48, -0.82, -0.22, 0.26)
		lb.piston.AddCylinderAxis([3]float64{0, -0.78, -0.26}, [3]float64{0, -1.44, -0.24}, 0.055, 0.050, 8, true, true)
		footY := -hipY
		lb.frame.AddBox(-0.28, 0.28, footY, -1.46, -0.32, 0.48)
		lb.trim.AddBox(-0.30, 0.30, footY+0.08, footY+0.16, -0.30, 0.46)
	}
}

// ============================================================================
// 5. SPIDER-WALKER: 4-legged articulated armored spider tank (default 5.0m)
// ============================================================================
func mechBuildSpiderWalker(asm *mechAssembly, weapons string, rng *sceneprop.PropRNG) {
	hipY := 2.05
	hipOff := 1.08
	_ = rng.RangeF(0.98, 1.02)

	// --- mech_pelvis (octagonal lower spider chassis) ---
	pelvis := asm.mechAddNode("mech_pelvis", "mech_root", [3]float64{0, hipY, 0})
	pb := &pelvis.builders
	pb.armor.AddCylinder(0, 0, -0.36, 0.36, 1.32, 8)
	pb.frame.AddCylinder(0, 0, 0.34, 0.56, 1.04, 16)
	pb.trim.AddTorus([3]float64{0, 0.42, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 1.06, 0.07, 16, 8)
	// Underside stabilizer sensor pod.
	pb.frame.AddCylinder(0, 0, -0.58, -0.34, 0.62, 8)

	// --- mech_torso (central rotating armored gun turret) ---
	torso := asm.mechAddNode("mech_torso", "mech_pelvis", [3]float64{0, 0.54, 0})
	tb := &torso.builders
	tb.armor.AddBox(-1.12, 1.12, 0.0, 1.08, -1.32, 1.24)
	mechAddSlopedPlate(&tb.armor, [3]float64{0, 0.62, 1.32}, 1.92, 0.88, 0.24, 0.36)
	tb.trim.AddBox(-1.16, 1.16, 0.88, 1.06, -1.24, 1.12)
	// Rear turret ammo bustle.
	tb.frame.AddBox(-0.88, 0.88, 0.16, 0.96, -1.84, -1.30)
	tb.emissive.AddBox(-0.46, 0.46, 0.44, 0.64, -1.88, -1.82)
	// Main dorsal cannon (when armed).
	if weapons == MechWeaponsStandard || weapons == MechWeaponsHeavy {
		bLen := 2.45
		if weapons == MechWeaponsHeavy {
			bLen = 2.95
		}
		mounted := tb.weapon([3]float64{0, 0.96, 0.13})
		tb.frame.AddBox(-0.34, 0.34, 0.96, 1.44, -0.46, 0.72)
		tb.piston.AddCylinderAxis([3]float64{0, 1.20, 0.68}, [3]float64{0, 1.20, 0.68 + bLen}, 0.15, 0.12, 12, true, true)
		tb.trim.AddCylinderAxis([3]float64{0, 1.20, 0.68 + bLen*0.86}, [3]float64{0, 1.20, 0.68 + bLen}, 0.19, 0.19, 12, true, true)
		mounted()
	}

	// --- mech_head (elevated glowing optic visor turret) ---
	head := asm.mechAddNode("mech_head", "mech_torso", [3]float64{0, 1.12, 0.36})
	hb := &head.builders
	hb.frame.AddCylinder(0, 0, -0.06, 0.22, 0.36, 12)
	hb.armor.AddBox(-0.44, 0.44, 0.18, 0.68, -0.38, 0.44)
	hb.emissive.AddBox(-0.36, 0.36, 0.32, 0.52, 0.42, 0.52)
	hb.frame.AddCylinderAxis([3]float64{-0.32, 0.66, -0.22}, [3]float64{-0.32, 1.32, -0.22}, 0.025, 0.015, 8, true, true)

	// --- mech_arm_l & mech_arm_r (turret side weapon sponsons) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_arm_l", -1}, {"mech_arm_r", 1}} {
		arm := asm.mechAddNode(side.name, "mech_torso", [3]float64{side.sgn * 1.38, 0.56, 0.14})
		ab := &arm.builders
		ab.frame.AddCylinderAxis([3]float64{-side.sgn * 0.32, 0, 0}, [3]float64{0, 0, 0}, 0.20, 0.20, 12, true, true)
		ab.armor.AddBox(-0.28, 0.28, -0.34, 0.36, -0.52, 0.68)
		ab.trim.AddBox(-0.30, 0.30, 0.22, 0.38, -0.44, 0.58)
		mounted := ab.weapon([3]float64{0, 0, 0.68})
		switch weapons {
		case MechWeaponsStandard:
			mechAddPlasmaRifle(ab, 0, 0, 0.68, 1.35, 0.34)
		case MechWeaponsHeavy:
			mechAddRotaryCannon(ab, 0, 0, 0.68, 1.65, 0.22)
		case MechWeaponsMelee:
			mechAddHydraulicClaw(ab, 0, 0, 0.68, 1.10)
		case MechWeaponsUnarmed:
			ab.emissive.AddUVSphere([3]float64{0, 0, 0.72}, 0.16, 0.16, 0.16, 8, 12)
		}
		mounted()
	}

	// --- mech_leg_fl, mech_leg_fr, mech_leg_bl, mech_leg_br (4 articulated spider legs) ---
	spiderLegs := []struct {
		name   string
		dx, dz float64
	}{
		{"mech_leg_fl", -1, 1},
		{"mech_leg_fr", 1, 1},
		{"mech_leg_bl", -1, -1},
		{"mech_leg_br", 1, -1},
	}
	invSqrt2 := 1.0 / math.Sqrt2
	for _, sl := range spiderLegs {
		nx, nz := sl.dx*invSqrt2, sl.dz*invSqrt2
		leg := asm.mechAddNode(sl.name, "mech_pelvis", [3]float64{nx * hipOff, 0, nz * hipOff})
		lb := &leg.builders
		// Hip servo drum.
		lb.frame.AddUVSphere([3]float64{0, 0, 0}, 0.28, 0.28, 0.28, 10, 12)
		// Upper armored femur rising outward.
		knee := [3]float64{nx * 1.18, 0.64, nz * 1.18}
		lb.armor.AddCylinderAxis([3]float64{0, 0, 0}, knee, 0.24, 0.20, 8, true, true)
		lb.piston.AddCylinderAxis([3]float64{0, -0.22, 0}, [3]float64{nx * 0.96, 0.36, nz * 0.96}, 0.08, 0.07, 8, true, true)
		lb.frame.AddUVSphere(knee, 0.24, 0.24, 0.24, 10, 12)
		// Lower sloped armored tibia descending to ankle.
		ankle := [3]float64{nx * 2.12, -hipY + 0.26, nz * 2.12}
		lb.armor.AddCylinderAxis(knee, ankle, 0.22, 0.14, 8, true, true)
		lb.trim.AddCylinderAxis([3]float64{nx * 1.56, 0.0, nz * 1.56}, [3]float64{nx * 1.82, -0.78, nz * 1.82}, 0.23, 0.19, 8, true, true)
		// Ground-anchoring armored spider footpad flush at -hipY.
		footY := -hipY
		lb.frame.AddCylinder(ankle[0], ankle[2], footY, ankle[1]+0.04, 0.34, 8)
		lb.trim.AddCylinder(ankle[0], ankle[2], footY, footY+0.12, 0.40, 8)
	}
}

// ============================================================================
// 6. SENTINEL: sleek tall sci-fi guardian automaton (default 6.0m)
// ============================================================================
func mechBuildSentinel(asm *mechAssembly, weapons string, rng *sceneprop.PropRNG) {
	hipY := 3.05
	hipX := 0.56
	_ = rng.RangeF(0.98, 1.02)

	// --- mech_pelvis ---
	pelvis := asm.mechAddNode("mech_pelvis", "mech_root", [3]float64{0, hipY, 0})
	pb := &pelvis.builders
	pb.frame.AddBox(-0.44, 0.44, -0.22, 0.24, -0.28, 0.30)
	pb.armor.AddBox(-0.24, 0.24, -0.36, 0.20, 0.14, 0.38)
	pb.armor.AddMirroredBox(0.32, 0.56, -0.26, 0.22, -0.24, 0.28)
	pb.piston.AddCylinderAxis([3]float64{-hipX, 0, 0}, [3]float64{hipX, 0, 0}, 0.12, 0.12, 12, true, true)
	// Narrow sculpted waist column.
	pb.frame.AddCylinder(0, 0, 0.22, 0.62, 0.28, 14)
	pb.emissive.AddTorus([3]float64{0, 0.42, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.30, 0.028, 16, 6)

	// --- mech_torso (angular V-chest + glowing core reactor + dorsal wings) ---
	torso := asm.mechAddNode("mech_torso", "mech_pelvis", [3]float64{0, 0.60, 0})
	tb := &torso.builders
	// Sculpted V-tapered armored torso.
	tb.armor.AddBox(-0.78, 0.78, 0.0, 1.36, -0.44, 0.48)
	mechAddSlopedPlate(&tb.armor, [3]float64{0, 0.88, 0.54}, 1.48, 0.86, 0.18, 0.22)
	tb.trim.AddMirroredBox(0.58, 0.86, 0.82, 1.38, -0.36, 0.44)
	// Prominent glowing chest core reactor ring + plasma orb.
	tb.frame.AddTorus([3]float64{0, 0.82, 0.62}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.24, 0.048, 18, 8)
	tb.emissive.AddUVSphere([3]float64{0, 0.82, 0.62}, 0.18, 0.18, 0.12, 10, 14)
	// Sleek dorsal stabilizer wing fins.
	tb.armor.AddMirroredCylinderAxis([3]float64{0.28, 1.12, -0.44}, [3]float64{1.18, 2.04, -0.96}, 0.10, 0.04, 6, true, true)
	tb.emissive.AddMirroredCylinderAxis([3]float64{0.34, 1.06, -0.48}, [3]float64{1.10, 1.90, -0.94}, 0.032, 0.018, 6, true, true)
	if weapons == MechWeaponsHeavy {
		mechAddMissilePod(tb, -0.76, 1.62, -0.14, 0.42, 0.36, 0.52, 2, 2)
		mechAddMissilePod(tb, 0.76, 1.62, -0.14, 0.42, 0.36, 0.52, 2, 2)
	}

	// --- mech_head (sleek angular sci-fi helm with V-visor & crest) ---
	head := asm.mechAddNode("mech_head", "mech_torso", [3]float64{0, 1.44, 0.06})
	hb := &head.builders
	hb.frame.AddCylinder(0, 0, -0.08, 0.14, 0.16, 12)
	hb.armor.AddUVSphere([3]float64{0, 0.34, 0}, 0.26, 0.32, 0.34, 10, 14)
	// Swept-back crest fin.
	hb.trim.AddBox(-0.045, 0.045, 0.46, 0.76, -0.44, 0.24)
	// Glowing angular visor.
	hb.emissive.AddBox(-0.22, 0.22, 0.28, 0.39, 0.24, 0.36)

	// --- mech_arm_l & mech_arm_r (sleek pauldrons + forearm energy blades/blasters) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_arm_l", -1}, {"mech_arm_r", 1}} {
		arm := asm.mechAddNode(side.name, "mech_torso", [3]float64{side.sgn * 1.04, 1.16, 0})
		ab := &arm.builders
		ab.frame.AddUVSphere([3]float64{0, 0, 0}, 0.18, 0.18, 0.18, 8, 10)
		// Angular layered shoulder pauldron.
		ab.armor.AddBox(-0.26, 0.26, -0.12, 0.36, -0.32, 0.32)
		ab.trim.AddBox(-0.28, 0.28, 0.24, 0.38, -0.26, 0.26)
		// Sleek upper arm, elbow, tapered forearm.
		ab.frame.AddCylinderAxis([3]float64{0, -0.08, 0}, [3]float64{0, -0.92, 0}, 0.12, 0.10, 10, true, true)
		ab.piston.AddUVSphere([3]float64{0, -0.96, 0}, 0.12, 0.12, 0.12, 8, 10)
		ab.armor.AddBox(-0.16, 0.16, -1.16, -0.82, -0.16, 0.72)
		ab.emissive.AddBox(side.sgn*0.14-0.02, side.sgn*0.14+0.02, -1.04, -0.94, 0.02, 0.64)

		mounted := ab.weapon([3]float64{0, -0.98, 0.70})
		switch weapons {
		case MechWeaponsStandard:
			// Twin forearm energy blade + integrated plasma blaster.
			mechAddEnergyBlade(ab, side.sgn*0.14, -0.98, 0.68, 1.18, 0.22)
			ab.frame.AddCylinderAxis([3]float64{-side.sgn * 0.06, -1.02, 0.68}, [3]float64{-side.sgn * 0.06, -1.02, 1.24}, 0.055, 0.045, 8, true, true)
		case MechWeaponsHeavy:
			mechAddPlasmaRifle(ab, 0, -0.98, 0.70, 1.55, 0.32)
		case MechWeaponsMelee:
			mechAddEnergyBlade(ab, 0, -0.98, 0.70, 1.85, 0.30)
		case MechWeaponsUnarmed:
			ab.frame.AddBox(-0.12, 0.12, -1.10, -0.88, 0.70, 0.96)
		}
		mounted()
	}

	// --- mech_leg_l & mech_leg_r (athletic tapered sci-fi guardian legs) ---
	for _, side := range []struct {
		name string
		sgn  float64
	}{{"mech_leg_l", -1}, {"mech_leg_r", 1}} {
		leg := asm.mechAddNode(side.name, "mech_pelvis", [3]float64{side.sgn * hipX, 0, 0})
		lb := &leg.builders
		lb.frame.AddUVSphere([3]float64{0, 0, 0}, 0.18, 0.18, 0.18, 8, 10)
		lb.armor.AddCylinderAxis([3]float64{0, -0.04, 0}, [3]float64{0, -1.36, 0.06}, 0.24, 0.18, 8, true, true)
		lb.frame.AddUVSphere([3]float64{0, -1.42, 0.06}, 0.18, 0.18, 0.18, 8, 10)
		lb.armor.AddBox(-0.18, 0.18, -1.56, -1.24, 0.16, 0.32)
		// Tapered armored shin greave with glowing energy conduit.
		lb.armor.AddCylinderAxis([3]float64{0, -1.48, 0.04}, [3]float64{0, -2.80, -0.02}, 0.22, 0.14, 8, true, true)
		lb.emissive.AddBox(side.sgn*0.18-0.02, side.sgn*0.18+0.02, -2.54, -1.64, -0.02, 0.06)
		// Sleek armored sabaton foot grounded at -hipY.
		footY := -hipY
		lb.frame.AddBox(-0.22, 0.22, footY, -2.78, -0.26, 0.56)
		lb.armor.AddBox(-0.24, 0.24, footY+0.06, -2.76, 0.14, 0.62)
		lb.trim.AddBox(-0.16, 0.16, footY, footY+0.12, -0.34, -0.18)
	}
}
