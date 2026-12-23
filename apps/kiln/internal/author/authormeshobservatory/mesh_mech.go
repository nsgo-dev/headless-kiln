package authormeshobservatory

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mmchPresetAssault = "assault"
	mmchPresetScout   = "scout"
	mmchPresetLoader  = "loader"
	mmchPresetSpider  = "spider"
	mmchPresetSiege   = "siege"

	mmchDefaultPreset      = mmchPresetAssault
	mmchDefaultHeight      = 0.0
	mmchDefaultTorsoWidth  = 1.0
	mmchDefaultLegLength   = 1.0
	mmchDefaultArmLength   = 1.0
	mmchDefaultTorsoYaw    = 0.0
	mmchDefaultWeaponScale = 1.0
	mmchDefaultSegments    = 16
	mmchDefaultSeed        = int64(1)

	mmchMinScale       = 0.4
	mmchMaxScale       = 2.5
	mmchMinWeaponScale = 0.3
	mmchMaxWeaponScale = 2.5
	mmchMinSegments    = 8
	mmchMaxSegments    = 48
)

// MeshMechOptions configures BuildMeshMech and WriteMeshMechGLB.
type MeshMechOptions struct {
	Preset      string
	Height      float64
	TorsoWidth  float64
	LegLength   float64
	ArmLength   float64
	TorsoYaw    float64
	WeaponScale float64
	Segments    int
	Seed        int64
	ArmorColor  string
	FrameColor  string
	VisorColor  string
	AccentColor string
}

// DefaultMeshMechOptions returns the default procedural mech generator options.
func DefaultMeshMechOptions() MeshMechOptions {
	return MeshMechOptions{
		Preset:      mmchDefaultPreset,
		Height:      mmchDefaultHeight,
		TorsoWidth:  mmchDefaultTorsoWidth,
		LegLength:   mmchDefaultLegLength,
		ArmLength:   mmchDefaultArmLength,
		TorsoYaw:    mmchDefaultTorsoYaw,
		WeaponScale: mmchDefaultWeaponScale,
		Segments:    mmchDefaultSegments,
		Seed:        mmchDefaultSeed,
	}
}

// MeshMechReport summarizes a BuildMeshMech or WriteMeshMechGLB run.
type MeshMechReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Height      float64    `json:"height"`
	TorsoWidth  float64    `json:"torsoWidth"`
	LegLength   float64    `json:"legLength"`
	ArmLength   float64    `json:"armLength"`
	TorsoYaw    float64    `json:"torsoYaw"`
	WeaponScale float64    `json:"weaponScale"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	ArmorColor  string     `json:"armorColor"`
	FrameColor  string     `json:"frameColor"`
	VisorColor  string     `json:"visorColor"`
	AccentColor string     `json:"accentColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmchPresetDefaults struct {
	height      float64
	armorColor  string
	frameColor  string
	visorColor  string
	accentColor string
}

func mmchDefaultsForPreset(preset string) mmchPresetDefaults {
	switch preset {
	case mmchPresetScout:
		return mmchPresetDefaults{
			height:      3.8,
			armorColor:  "#5a6d7a",
			frameColor:  "#2b3036",
			visorColor:  "#38d9ff",
			accentColor: "#d96b27",
		}
	case mmchPresetLoader:
		return mmchPresetDefaults{
			height:      3.2,
			armorColor:  "#e0a81c",
			frameColor:  "#2f343a",
			visorColor:  "#2a6f8a",
			accentColor: "#1f2226",
		}
	case mmchPresetSpider:
		return mmchPresetDefaults{
			height:      2.6,
			armorColor:  "#4a5258",
			frameColor:  "#25292e",
			visorColor:  "#ff3344",
			accentColor: "#d99220",
		}
	case mmchPresetSiege:
		return mmchPresetDefaults{
			height:      5.6,
			armorColor:  "#7c725a",
			frameColor:  "#2e3236",
			visorColor:  "#30e8a8",
			accentColor: "#c47a28",
		}
	default: // assault
		return mmchPresetDefaults{
			height:      5.2,
			armorColor:  "#4f5d47",
			frameColor:  "#2c3136",
			visorColor:  "#ff9b26",
			accentColor: "#b83c2a",
		}
	}
}

type mmchNormalizedOpts struct {
	preset         string
	height         float64
	torsoWidth     float64
	legLength      float64
	armLength      float64
	torsoYawDeg    float64
	torsoYawRad    float64
	weaponScale    float64
	segments       int
	seed           int64
	armorColorHex  string
	frameColorHex  string
	visorColorHex  string
	accentColorHex string
	armorColor     [3]float64
	frameColor     [3]float64
	visorColor     [3]float64
	accentColor    [3]float64
}

func mmchNormalizeOptions(opts MeshMechOptions) (mmchNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmchDefaultPreset
	}
	switch preset {
	case mmchPresetAssault, mmchPresetScout, mmchPresetLoader, mmchPresetSpider, mmchPresetSiege:
	default:
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: unsupported preset %q (want assault, scout, loader, spider, or siege)", opts.Preset)
	}

	def := mmchDefaultsForPreset(preset)

	height := opts.Height
	if !mmchIsFinite(height) || height < 0 {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = def.height
	}

	torsoWidth := opts.TorsoWidth
	if torsoWidth == 0 {
		torsoWidth = mmchDefaultTorsoWidth
	}
	if !mmchIsFinite(torsoWidth) || torsoWidth < mmchMinScale || torsoWidth > mmchMaxScale {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: torso-width must be in [%.1f, %.1f], got %v", mmchMinScale, mmchMaxScale, opts.TorsoWidth)
	}

	legLength := opts.LegLength
	if legLength == 0 {
		legLength = mmchDefaultLegLength
	}
	if !mmchIsFinite(legLength) || legLength < mmchMinScale || legLength > mmchMaxScale {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: leg-length must be in [%.1f, %.1f], got %v", mmchMinScale, mmchMaxScale, opts.LegLength)
	}

	armLength := opts.ArmLength
	if armLength == 0 {
		armLength = mmchDefaultArmLength
	}
	if !mmchIsFinite(armLength) || armLength < mmchMinScale || armLength > mmchMaxScale {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: arm-length must be in [%.1f, %.1f], got %v", mmchMinScale, mmchMaxScale, opts.ArmLength)
	}

	if !mmchIsFinite(opts.TorsoYaw) {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: torso-yaw must be finite, got %v", opts.TorsoYaw)
	}

	weaponScale := opts.WeaponScale
	if weaponScale == 0 {
		weaponScale = mmchDefaultWeaponScale
	}
	if !mmchIsFinite(weaponScale) || weaponScale < mmchMinWeaponScale || weaponScale > mmchMaxWeaponScale {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: weapon-scale must be in [%.1f, %.1f], got %v", mmchMinWeaponScale, mmchMaxWeaponScale, opts.WeaponScale)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mmchDefaultSegments
	}
	if segments < mmchMinSegments || segments > mmchMaxSegments {
		return mmchNormalizedOpts{}, fmt.Errorf("gen mesh mech: segments must be in [%d, %d], got %d", mmchMinSegments, mmchMaxSegments, opts.Segments)
	}

	resolveColor := func(raw, fallback, label string) (string, [3]float64, error) {
		c := strings.TrimSpace(raw)
		if c == "" {
			c = fallback
		}
		lin, err := mmchParseHexRGBLinear(c)
		if err != nil {
			return "", [3]float64{}, fmt.Errorf("gen mesh mech: %s: %w", label, err)
		}
		if !strings.HasPrefix(c, "#") {
			c = "#" + c
		}
		return strings.ToLower(c), lin, nil
	}

	armorHex, armorLin, err := resolveColor(opts.ArmorColor, def.armorColor, "armor-color")
	if err != nil {
		return mmchNormalizedOpts{}, err
	}
	frameHex, frameLin, err := resolveColor(opts.FrameColor, def.frameColor, "frame-color")
	if err != nil {
		return mmchNormalizedOpts{}, err
	}
	visorHex, visorLin, err := resolveColor(opts.VisorColor, def.visorColor, "visor-color")
	if err != nil {
		return mmchNormalizedOpts{}, err
	}
	accentHex, accentLin, err := resolveColor(opts.AccentColor, def.accentColor, "accent-color")
	if err != nil {
		return mmchNormalizedOpts{}, err
	}

	return mmchNormalizedOpts{
		preset:         preset,
		height:         height,
		torsoWidth:     torsoWidth,
		legLength:      legLength,
		armLength:      armLength,
		torsoYawDeg:    opts.TorsoYaw,
		torsoYawRad:    opts.TorsoYaw * math.Pi / 180.0,
		weaponScale:    weaponScale,
		segments:       segments,
		seed:           opts.Seed,
		armorColorHex:  armorHex,
		frameColorHex:  frameHex,
		visorColorHex:  visorHex,
		accentColorHex: accentHex,
		armorColor:     armorLin,
		frameColor:     frameLin,
		visorColor:     visorLin,
		accentColor:    accentLin,
	}, nil
}

// BuildMeshMech constructs a deterministic procedural mech or walker model.
func BuildMeshMech(opts MeshMechOptions) (*scenemodel.Built, MeshMechReport, error) {
	cfg, err := mmchNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMechReport{}, err
	}

	armor := &mmchSubmesh{}
	frame := &mmchSubmesh{}
	visor := &mmchSubmesh{}
	accent := &mmchSubmesh{}
	rng := mmchNewRNG(cfg.seed)

	switch cfg.preset {
	case mmchPresetAssault:
		mmchBuildAssault(cfg, rng, armor, frame, visor, accent)
	case mmchPresetScout:
		mmchBuildScout(cfg, rng, armor, frame, visor, accent)
	case mmchPresetLoader:
		mmchBuildLoader(cfg, rng, armor, frame, visor, accent)
	case mmchPresetSpider:
		mmchBuildSpider(cfg, rng, armor, frame, visor, accent)
	case mmchPresetSiege:
		mmchBuildSiege(cfg, rng, armor, frame, visor, accent)
	}

	allSubs := []*mmchSubmesh{armor, frame, visor, accent}
	mmchGroundSubmeshes(allSubs)

	armorRough := float32(0.42)
	armorMetal := float32(0.38)
	visorEmit := float32(0.85)
	switch cfg.preset {
	case mmchPresetLoader:
		armorRough = 0.36
		armorMetal = 0.28
		visorEmit = 0.35
	case mmchPresetScout:
		armorRough = 0.38
		armorMetal = 0.42
		visorEmit = 0.95
	case mmchPresetSpider:
		armorRough = 0.40
		armorMetal = 0.46
		visorEmit = 1.15
	case mmchPresetSiege:
		armorRough = 0.48
		armorMetal = 0.34
		visorEmit = 0.80
	}

	matSpecs := []struct {
		sub *mmchSubmesh
		mat scenemodel.Material
	}{
		{
			sub: armor,
			mat: scenemodel.Material{
				Name: "mech_armor",
				BaseColor: math3d.Vec4{
					X: float32(cfg.armorColor[0]),
					Y: float32(cfg.armorColor[1]),
					Z: float32(cfg.armorColor[2]),
					W: 1.0,
				},
				Roughness:          armorRough,
				Metallic:           armorMetal,
				Clearcoat:          0.18,
				ClearcoatRoughness: 0.35,
			},
		},
		{
			sub: frame,
			mat: scenemodel.Material{
				Name: "mech_frame",
				BaseColor: math3d.Vec4{
					X: float32(cfg.frameColor[0]),
					Y: float32(cfg.frameColor[1]),
					Z: float32(cfg.frameColor[2]),
					W: 1.0,
				},
				Roughness: 0.32,
				Metallic:  0.82,
			},
		},
		{
			sub: visor,
			mat: scenemodel.Material{
				Name: "mech_visor",
				BaseColor: math3d.Vec4{
					X: float32(cfg.visorColor[0]),
					Y: float32(cfg.visorColor[1]),
					Z: float32(cfg.visorColor[2]),
					W: 1.0,
				},
				Roughness:          0.12,
				Metallic:           0.15,
				Clearcoat:          0.65,
				ClearcoatRoughness: 0.10,
				Emissive: math3d.Vec3{
					X: float32(cfg.visorColor[0]) * visorEmit,
					Y: float32(cfg.visorColor[1]) * visorEmit,
					Z: float32(cfg.visorColor[2]) * visorEmit,
				},
			},
		},
		{
			sub: accent,
			mat: scenemodel.Material{
				Name: "mech_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: 0.42,
				Metallic:  0.26,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matSpecs))
	for _, spec := range matSpecs {
		if len(spec.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: spec.sub.positions,
				Normals:   spec.sub.normals,
				UVs:       spec.sub.uvs,
				Indices:   spec.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   spec.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mech")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMechReport{}, fmt.Errorf("gen mesh mech: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mech": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mech",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshMechReport{
		Preset:      cfg.preset,
		Height:      cfg.height,
		TorsoWidth:  cfg.torsoWidth,
		LegLength:   cfg.legLength,
		ArmLength:   cfg.armLength,
		TorsoYaw:    cfg.torsoYawDeg,
		WeaponScale: cfg.weaponScale,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		ArmorColor:  cfg.armorColorHex,
		FrameColor:  cfg.frameColorHex,
		VisorColor:  cfg.visorColorHex,
		AccentColor: cfg.accentColorHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mmchCleanVec3(bMin),
		BoundsMax:   mmchCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMechGLB generates a procedural mech/walker model and writes it atomically to outPath.
func WriteMeshMechGLB(outPath string, opts MeshMechOptions) (MeshMechReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMechReport{}, errors.New("gen mesh mech: output path is required")
	}

	built, rep, err := BuildMeshMech(opts)
	if err != nil {
		return MeshMechReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMechReport{}, fmt.Errorf("gen mesh mech: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMechReport{}, fmt.Errorf("gen mesh mech: mkdir: %w", err)
	}
	if err := mmchWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMechReport{}, fmt.Errorf("gen mesh mech: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mmchSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mmchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmchSubmesh) AddVertex(p, n mmchVec3, u, v float64) uint32 {
	n = n.Norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmchSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mmchGroundSubmeshes(subs []*mmchSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += dy
		}
	}
}

type mmchVec3 struct {
	x, y, z float64
}

func (a mmchVec3) Add(b mmchVec3) mmchVec3 { return mmchVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mmchVec3) Sub(b mmchVec3) mmchVec3 { return mmchVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mmchVec3) Scale(s float64) mmchVec3 {
	return mmchVec3{a.x * s, a.y * s, a.z * s}
}

func (a mmchVec3) Dot(b mmchVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mmchVec3) Cross(b mmchVec3) mmchVec3 {
	return mmchVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mmchVec3) Length() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mmchVec3) Norm() mmchVec3 {
	l := a.Length()
	if l <= 1e-12 {
		return mmchVec3{0, 1, 0}
	}
	return mmchVec3{a.x / l, a.y / l, a.z / l}
}

// mmchXform transforms local coordinates by a yaw rotation around the Y axis.
type mmchXform struct {
	cosY float64
	sinY float64
}

func mmchIdentityXform() mmchXform {
	return mmchXform{cosY: 1, sinY: 0}
}

func mmchYawXform(yawRad float64) mmchXform {
	return mmchXform{cosY: math.Cos(yawRad), sinY: math.Sin(yawRad)}
}

func (x mmchXform) Point(p mmchVec3) mmchVec3 {
	return mmchVec3{
		x: p.x*x.cosY + p.z*x.sinY,
		y: p.y,
		z: -p.x*x.sinY + p.z*x.cosY,
	}
}

func (x mmchXform) Dir(d mmchVec3) mmchVec3 {
	return x.Point(d).Norm()
}

// mmchAddQuadOutward adds a flat-shaded quad oriented so its normal points away from refCenter.
func mmchAddQuadOutward(m *mmchSubmesh, a, b, c, d, refCenter mmchVec3, uScale, vScale float64) {
	n := b.Sub(a).Cross(c.Sub(a))
	fc := a.Add(b).Add(c).Add(d).Scale(0.25)
	if n.Dot(fc.Sub(refCenter)) < 0 {
		b, d = d, b
		n = b.Sub(a).Cross(c.Sub(a))
	}
	n = n.Norm()
	ia := m.AddVertex(a, n, 0, 0)
	ib := m.AddVertex(b, n, uScale, 0)
	ic := m.AddVertex(c, n, uScale, vScale)
	id := m.AddVertex(d, n, 0, vScale)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mmchAddBox adds an axis-aligned box in the given yaw transform frame.
func mmchAddBox(m *mmchSubmesh, xf mmchXform, center, size mmchVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	c := xf.Point(center)
	v := [8]mmchVec3{
		xf.Point(mmchVec3{center.x - hx, center.y - hy, center.z - hz}), // 0: L B Rr
		xf.Point(mmchVec3{center.x + hx, center.y - hy, center.z - hz}), // 1: R B Rr
		xf.Point(mmchVec3{center.x + hx, center.y - hy, center.z + hz}), // 2: R B Fr
		xf.Point(mmchVec3{center.x - hx, center.y - hy, center.z + hz}), // 3: L B Fr
		xf.Point(mmchVec3{center.x - hx, center.y + hy, center.z - hz}), // 4: L T Rr
		xf.Point(mmchVec3{center.x + hx, center.y + hy, center.z - hz}), // 5: R T Rr
		xf.Point(mmchVec3{center.x + hx, center.y + hy, center.z + hz}), // 6: R T Fr
		xf.Point(mmchVec3{center.x - hx, center.y + hy, center.z + hz}), // 7: L T Fr
	}
	mmchAddQuadOutward(m, v[3], v[2], v[6], v[7], c, size.x, size.y) // +Z front
	mmchAddQuadOutward(m, v[1], v[0], v[4], v[5], c, size.x, size.y) // -Z back
	mmchAddQuadOutward(m, v[2], v[1], v[5], v[6], c, size.z, size.y) // +X right
	mmchAddQuadOutward(m, v[0], v[3], v[7], v[4], c, size.z, size.y) // -X left
	mmchAddQuadOutward(m, v[7], v[6], v[5], v[4], c, size.x, size.z) // +Y top
	mmchAddQuadOutward(m, v[0], v[1], v[2], v[3], c, size.x, size.z) // -Y bottom
}

// mmchAddBeveledHull adds a 6-sided trapezoidal armored hull prism with sloped front/rear/side walls.
func mmchAddBeveledHull(m *mmchSubmesh, xf mmchXform, center mmchVec3, botW, botD, topW, topD, height, topZOffset float64) {
	hy := height * 0.5
	if height <= 1e-6 || botW <= 1e-6 || topW <= 1e-6 {
		return
	}
	c := xf.Point(center)
	bhx, bhz := botW*0.5, botD*0.5
	thx, thz := topW*0.5, topD*0.5
	v := [8]mmchVec3{
		xf.Point(mmchVec3{center.x - bhx, center.y - hy, center.z - bhz}),
		xf.Point(mmchVec3{center.x + bhx, center.y - hy, center.z - bhz}),
		xf.Point(mmchVec3{center.x + bhx, center.y - hy, center.z + bhz}),
		xf.Point(mmchVec3{center.x - bhx, center.y - hy, center.z + bhz}),
		xf.Point(mmchVec3{center.x - thx, center.y + hy, center.z + topZOffset - thz}),
		xf.Point(mmchVec3{center.x + thx, center.y + hy, center.z + topZOffset - thz}),
		xf.Point(mmchVec3{center.x + thx, center.y + hy, center.z + topZOffset + thz}),
		xf.Point(mmchVec3{center.x - thx, center.y + hy, center.z + topZOffset + thz}),
	}
	mmchAddQuadOutward(m, v[3], v[2], v[6], v[7], c, botW, height)
	mmchAddQuadOutward(m, v[1], v[0], v[4], v[5], c, botW, height)
	mmchAddQuadOutward(m, v[2], v[1], v[5], v[6], c, botD, height)
	mmchAddQuadOutward(m, v[0], v[3], v[7], v[4], c, botD, height)
	mmchAddQuadOutward(m, v[7], v[6], v[5], v[4], c, topW, topD)
	mmchAddQuadOutward(m, v[0], v[1], v[2], v[3], c, botW, botD)
}

func mmchOrthoBasis(axis mmchVec3) (mmchVec3, mmchVec3) {
	a := axis.Norm()
	ref := mmchVec3{0, 1, 0}
	if math.Abs(a.Dot(ref)) > 0.92 {
		ref = mmchVec3{1, 0, 0}
	}
	u := ref.Cross(a).Norm()
	v := a.Cross(u).Norm()
	return u, v
}

// mmchAddStrutBox adds a tapered rectangular beam oriented from p0 to p1.
func mmchAddStrutBox(m *mmchSubmesh, xf mmchXform, p0, p1 mmchVec3, w0, d0, w1, d1 float64) {
	a := xf.Point(p0)
	b := xf.Point(p1)
	axis := b.Sub(a)
	length := axis.Length()
	if length <= 1e-6 {
		return
	}
	u, v := mmchOrthoBasis(axis)
	c := a.Add(b).Scale(0.5)

	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5

	pts := [8]mmchVec3{
		a.Add(u.Scale(-hw0)).Add(v.Scale(-hd0)),
		a.Add(u.Scale(hw0)).Add(v.Scale(-hd0)),
		a.Add(u.Scale(hw0)).Add(v.Scale(hd0)),
		a.Add(u.Scale(-hw0)).Add(v.Scale(hd0)),
		b.Add(u.Scale(-hw1)).Add(v.Scale(-hd1)),
		b.Add(u.Scale(hw1)).Add(v.Scale(-hd1)),
		b.Add(u.Scale(hw1)).Add(v.Scale(hd1)),
		b.Add(u.Scale(-hw1)).Add(v.Scale(hd1)),
	}
	mmchAddQuadOutward(m, pts[0], pts[1], pts[5], pts[4], c, w0, length)
	mmchAddQuadOutward(m, pts[1], pts[2], pts[6], pts[5], c, d0, length)
	mmchAddQuadOutward(m, pts[2], pts[3], pts[7], pts[6], c, w0, length)
	mmchAddQuadOutward(m, pts[3], pts[0], pts[4], pts[7], c, d0, length)
	mmchAddQuadOutward(m, pts[0], pts[3], pts[2], pts[1], c, w0, d0)
	mmchAddQuadOutward(m, pts[4], pts[5], pts[6], pts[7], c, w1, d1)
}

// mmchAddCylinder adds a smooth-sided cylinder or frustum from p0 to p1 with optional flat end caps.
func mmchAddCylinder(m *mmchSubmesh, xf mmchXform, p0, p1 mmchVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	a := xf.Point(p0)
	b := xf.Point(p1)
	axis := b.Sub(a)
	length := axis.Length()
	if length <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := axis.Scale(1.0 / length)
	u, v := mmchOrthoBasis(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.Scale(ca).Add(v.Scale(sa))
		normal := radial.Add(dir.Scale(slope)).Norm()
		pos0 := a.Add(radial.Scale(r0))
		pos1 := b.Add(radial.Scale(r1))
		ring0[i] = m.AddVertex(pos0, normal, t, 0)
		ring1[i] = m.AddVertex(pos1, normal, t, length)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.Scale(-1)
		cIdx := m.AddVertex(a, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.Scale(ca).Add(v.Scale(sa))
			capVerts[i] = m.AddVertex(a.Add(radial.Scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := m.AddVertex(b, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.Scale(ca).Add(v.Scale(sa))
			capVerts[i] = m.AddVertex(b.Add(radial.Scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// mmchAddJointDrum adds a mechanical hinge drum centered at center along axis.
func mmchAddJointDrum(m *mmchSubmesh, xf mmchXform, center, axis mmchVec3, radius, width float64, segs int) {
	dir := axis.Norm()
	half := dir.Scale(width * 0.5)
	mmchAddCylinder(m, xf, center.Sub(half), center.Add(half), radius, radius, segs, true, true)
	// Outer end caps / bearing rings.
	ringHalf := dir.Scale(width * 0.56)
	mmchAddCylinder(m, xf, center.Sub(ringHalf), center.Add(ringHalf), radius*0.62, radius*0.62, segs, true, true)
}

// mmchAddDome adds a smooth ellipsoid or upper hemisphere centered at center.
func mmchAddDome(m *mmchSubmesh, xf mmchXform, center mmchVec3, rx, ry, rz float64, segs, rings int, hemi bool) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	minLat := -math.Pi * 0.5
	if hemi {
		minLat = 0.0
	}
	maxLat := math.Pi * 0.5
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		lat := minLat + (maxLat-minLat)*v
		cl, sl := math.Cos(lat), math.Sin(lat)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			lon := u * 2.0 * math.Pi
			cn, sn := math.Cos(lon), math.Sin(lon)
			lp := mmchVec3{
				x: center.x + rx*cl*cn,
				y: center.y + ry*sl,
				z: center.z + rz*cl*sn,
			}
			ln := mmchVec3{
				x: (cl * cn) / math.Max(rx, 1e-6),
				y: sl / math.Max(ry, 1e-6),
				z: (cl * sn) / math.Max(rz, 1e-6),
			}
			row[s] = m.AddVertex(xf.Point(lp), xf.Dir(ln), u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			m.AddTri(a, c, b)
			m.AddTri(a, d, c)
		}
	}
	if hemi {
		// Close base cap downward.
		nDown := xf.Dir(mmchVec3{0, -1, 0})
		cIdx := m.AddVertex(xf.Point(center), nDown, 0.5, 0.5)
		base := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			lon := float64(s) / float64(segs) * 2.0 * math.Pi
			cn, sn := math.Cos(lon), math.Sin(lon)
			lp := mmchVec3{center.x + rx*cn, center.y, center.z + rz*sn}
			base[s] = m.AddVertex(xf.Point(lp), nDown, 0.5+0.5*cn, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(cIdx, base[s], base[s+1])
		}
	}
}

// mmchAddMissilePod adds an armored missile pod with a grid of cylindrical launch tubes and warhead tips.
func mmchAddMissilePod(armor, frame, accent *mmchSubmesh, xf mmchXform, center mmchVec3, w, h, d float64, rows, cols, segs int) {
	mmchAddBeveledHull(armor, xf, center, w, d, w*0.92, d*0.92, h, -d*0.04)
	// Dark recessed front launch face.
	mmchAddBox(frame, xf, mmchVec3{center.x, center.y, center.z + d*0.46}, mmchVec3{w * 0.84, h * 0.80, d * 0.08})
	tubeSegs := segs / 2
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	cellW := (w * 0.78) / float64(cols)
	cellH := (h * 0.74) / float64(rows)
	r := math.Min(cellW, cellH) * 0.34
	for ry := 0; ry < rows; ry++ {
		py := center.y - h*0.37 + cellH*(float64(ry)+0.5)
		for cx := 0; cx < cols; cx++ {
			px := center.x - w*0.39 + cellW*(float64(cx)+0.5)
			p0 := mmchVec3{px, py, center.z + d*0.46}
			p1 := mmchVec3{px, py, center.z + d*0.54}
			mmchAddCylinder(frame, xf, p0, p1, r*1.12, r*1.05, tubeSegs, false, true)
			mmchAddCylinder(accent, xf, p1, mmchVec3{px, py, center.z + d*0.60}, r*0.82, r*0.20, tubeSegs, false, true)
		}
	}
}

// mmchAddCannonAssembly adds a heavy armored breech, stepped barrel, cooling collar, and muzzle brake.
func mmchAddCannonAssembly(armor, frame, accent *mmchSubmesh, xf mmchXform, origin, dir mmchVec3, length, radius float64, segs int) {
	d := dir.Norm()
	// Armored receiver shroud.
	pBreechEnd := origin.Add(d.Scale(length * 0.28))
	mmchAddStrutBox(armor, xf, origin.Sub(d.Scale(length*0.08)), pBreechEnd, radius*3.2, radius*3.0, radius*2.7, radius*2.5)
	// Main barrel tube.
	pMid := origin.Add(d.Scale(length * 0.72))
	pTip := origin.Add(d.Scale(length))
	mmchAddCylinder(frame, xf, pBreechEnd, pMid, radius*1.15, radius*0.95, segs, true, true)
	mmchAddCylinder(frame, xf, pMid, pTip, radius*0.88, radius*0.78, segs, false, true)
	// Cooling jacket collar & accent band.
	c0 := origin.Add(d.Scale(length * 0.34))
	c1 := origin.Add(d.Scale(length * 0.56))
	mmchAddCylinder(frame, xf, c0, c1, radius*1.42, radius*1.38, segs, true, true)
	a0 := origin.Add(d.Scale(length * 0.58))
	a1 := origin.Add(d.Scale(length * 0.64))
	mmchAddCylinder(accent, xf, a0, a1, radius*1.22, radius*1.22, segs, true, true)
	// Muzzle brake.
	m0 := origin.Add(d.Scale(length * 0.90))
	m1 := origin.Add(d.Scale(length * 1.04))
	mmchAddStrutBox(frame, xf, m0, m1, radius*2.2, radius*1.9, radius*2.0, radius*1.8)
}

// mmchBuildAssault builds a heavy armored bipedal battle-mech with angular cockpit torso,
// twin shoulder missile pods, articulated dual-cannon weapon arms, armored pelvis, and
// heavy reverse-jointed hydraulic legs with splayed armored feet.
func mmchBuildAssault(cfg mmchNormalizedOpts, rng *mmchRNG, armor, frame, visor, accent *mmchSubmesh) {
	H := cfg.height
	tw := cfg.torsoWidth
	ll := cfg.legLength
	al := cfg.armLength
	ws := cfg.weaponScale
	segs := cfg.segments

	lowerXf := mmchIdentityXform()
	upperXf := mmchYawXform(cfg.torsoYawRad)

	// Vertical landmarks.
	ankleY := 0.085 * H
	hockY := (0.085 + 0.195*ll) * H
	kneeY := (0.085 + 0.330*ll) * H
	hipY := (0.085 + 0.435*ll) * H
	waistY := hipY + 0.075*H
	torsoBaseY := waistY + 0.035*H
	torsoH := 0.315 * H
	torsoMidY := torsoBaseY + torsoH*0.5

	hipSpreadX := 0.185 * H * (0.7 + 0.3*tw)

	// Legs and splayed armored feet.
	for _, side := range []float64{-1, 1} {
		fx := side * hipSpreadX

		// Heavy armored foot sole + twin splayed toes + rear heel spur.
		mmchAddBeveledHull(frame, lowerXf, mmchVec3{fx, 0.024 * H, 0.015 * H}, 0.145*H, 0.220*H, 0.120*H, 0.170*H, 0.048*H, -0.010*H)
		for _, toeSide := range []float64{-1, 1} {
			tx := fx + toeSide*0.048*H
			pToe0 := mmchVec3{fx + toeSide*0.022*H, 0.026 * H, 0.065 * H}
			pToe1 := mmchVec3{tx + toeSide*0.018*H, 0.018 * H, 0.195 * H}
			mmchAddStrutBox(armor, lowerXf, pToe0, pToe1, 0.048*H, 0.046*H, 0.036*H, 0.028*H)
			mmchAddBox(frame, lowerXf, mmchVec3{pToe1.x, 0.012 * H, pToe1.z + 0.008*H}, mmchVec3{0.034 * H, 0.024 * H, 0.032 * H})
		}
		// Rear heel spur.
		mmchAddStrutBox(armor, lowerXf, mmchVec3{fx, 0.032 * H, -0.055 * H}, mmchVec3{fx, 0.018 * H, -0.165 * H}, 0.068*H, 0.045*H, 0.046*H, 0.030*H)
		// Ankle drum joint.
		pAnkle := mmchVec3{fx, ankleY, 0.015 * H}
		mmchAddJointDrum(frame, lowerXf, pAnkle, mmchVec3{1, 0, 0}, 0.042*H, 0.115*H, segs)

		// Reverse-jointed lower shin (ankle -> rear-swept hock).
		pHock := mmchVec3{fx, hockY, -0.085 * H}
		mmchAddStrutBox(frame, lowerXf, pAnkle, pHock, 0.062*H, 0.068*H, 0.056*H, 0.062*H)
		// Sloped front shin armor greave.
		mmchAddStrutBox(armor, lowerXf,
			mmchVec3{fx, ankleY + 0.02*H, 0.050 * H},
			mmchVec3{fx, hockY + 0.01*H, -0.025 * H},
			0.110*H, 0.065*H, 0.095*H, 0.058*H)
		// Twin hydraulic damper pistons behind shin.
		for _, ps := range []float64{-1, 1} {
			px := fx + ps*0.036*H
			mmchAddCylinder(frame, lowerXf, mmchVec3{px, ankleY - 0.01*H, -0.045 * H}, mmchVec3{px, hockY, -0.115 * H}, 0.014*H, 0.011*H, segs/2, true, true)
		}
		mmchAddJointDrum(frame, lowerXf, pHock, mmchVec3{1, 0, 0}, 0.046*H, 0.120*H, segs)

		// Mid-leg forward reverse link (hock -> forward knee).
		pKnee := mmchVec3{fx, kneeY, 0.075 * H}
		mmchAddStrutBox(frame, lowerXf, pHock, pKnee, 0.066*H, 0.072*H, 0.072*H, 0.076*H)
		mmchAddStrutBox(armor, lowerXf,
			pHock.Add(mmchVec3{0, 0.015 * H, 0.025 * H}),
			pKnee.Add(mmchVec3{0, 0.015 * H, 0.032 * H}),
			0.118*H, 0.062*H, 0.125*H, 0.068*H)
		// Knee guard accent bumper.
		mmchAddBeveledHull(accent, lowerXf, pKnee.Add(mmchVec3{0, 0.008 * H, 0.058 * H}), 0.095*H, 0.045*H, 0.072*H, 0.028*H, 0.072*H, -0.008*H)
		mmchAddJointDrum(frame, lowerXf, pKnee, mmchVec3{1, 0, 0}, 0.050*H, 0.130*H, segs)

		// Upper thigh (knee -> hip).
		pHip := mmchVec3{fx, hipY, -0.010 * H}
		mmchAddStrutBox(frame, lowerXf, pKnee, pHip, 0.078*H, 0.082*H, 0.084*H, 0.088*H)
		mmchAddStrutBox(armor, lowerXf,
			pKnee.Add(mmchVec3{side * 0.018 * H, 0.010 * H, 0.008 * H}),
			pHip.Add(mmchVec3{side * 0.024 * H, -0.008 * H, 0.005 * H}),
			0.135*H, 0.115*H, 0.142*H, 0.125*H)
		mmchAddJointDrum(frame, lowerXf, pHip, mmchVec3{1, 0, 0}, 0.055*H, 0.125*H, segs)
	}

	// Armored pelvis & hip axle.
	mmchAddCylinder(frame, lowerXf, mmchVec3{-hipSpreadX, hipY, -0.010 * H}, mmchVec3{hipSpreadX, hipY, -0.010 * H}, 0.044*H, 0.044*H, segs, true, true)
	pelvisW := 0.235 * H * (0.75 + 0.25*tw)
	mmchAddBeveledHull(armor, lowerXf, mmchVec3{0, hipY + 0.018*H, 0.010 * H}, pelvisW*0.78, 0.185*H, pelvisW, 0.220*H, 0.115*H, 0.010*H)
	mmchAddBox(accent, lowerXf, mmchVec3{0, hipY + 0.018*H, 0.112 * H}, mmchVec3{pelvisW * 0.42, 0.055 * H, 0.022 * H})
	// Waist turret ring.
	mmchAddCylinder(frame, lowerXf, mmchVec3{0, waistY - 0.012*H, 0}, mmchVec3{0, torsoBaseY + 0.012*H, 0}, 0.115*H*tw, 0.125*H*tw, segs, true, true)

	// Upper angular cockpit torso (rotated by torsoYaw).
	torsoW := 0.42 * H * tw
	torsoD := 0.34 * H
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, torsoMidY, 0.010 * H}, torsoW*0.86, torsoD*0.88, torsoW, torsoD, torsoH, 0.020*H)
	// Forward armored cockpit prow.
	prowY := torsoMidY + 0.015*H
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, prowY, torsoD*0.48 + 0.045*H}, torsoW*0.62, 0.145*H, torsoW*0.48, 0.105*H, torsoH*0.66, -0.022*H)
	// Multi-pane glowing cockpit visor.
	visorY := prowY + 0.025*H
	mmchAddBeveledHull(visor, upperXf, mmchVec3{0, visorY, torsoD*0.48 + 0.102*H}, torsoW*0.44, 0.045*H, torsoW*0.36, 0.032*H, torsoH*0.24, -0.012*H)
	// Armored brow overhang & chest insignia stripes.
	mmchAddBox(armor, upperXf, mmchVec3{0, visorY + torsoH*0.16, torsoD*0.48 + 0.095*H}, mmchVec3{torsoW * 0.50, 0.032 * H, 0.075 * H})
	mmchAddBox(accent, upperXf, mmchVec3{0, prowY - torsoH*0.24, torsoD*0.48 + 0.105*H}, mmchVec3{torsoW * 0.48, 0.028 * H, 0.024 * H})

	// Rear reactor pack & exhaust stacks.
	mmchAddBeveledHull(frame, upperXf, mmchVec3{0, torsoMidY + 0.010*H, -torsoD*0.52 - 0.045*H}, torsoW*0.68, 0.120*H, torsoW*0.62, 0.100*H, torsoH*0.78, 0)
	for _, side := range []float64{-1, 1} {
		exX := side * torsoW * 0.22
		mmchAddCylinder(frame, upperXf,
			mmchVec3{exX, torsoBaseY + torsoH*0.60, -torsoD*0.52 - 0.055*H},
			mmchVec3{exX, torsoBaseY + torsoH*1.16, -torsoD*0.52 - 0.095*H},
			0.032*H, 0.026*H, segs/2+4, true, true)
	}
	// Dorsal comms mast with subtle seed-driven tilt.
	mastTilt := (rng.Float64() - 0.5) * 0.03 * H
	mmchAddCylinder(frame, upperXf,
		mmchVec3{-torsoW * 0.18, torsoBaseY + torsoH, -0.04 * H},
		mmchVec3{-torsoW*0.18 + mastTilt, torsoBaseY + torsoH + 0.135*H, -0.08 * H},
		0.010*H, 0.004*H, 8, true, true)

	// Twin shoulder pauldrons, shoulder missile pods, and articulated dual-cannon weapon arms.
	shoulderY := torsoBaseY + torsoH*0.74
	for _, side := range []float64{-1, 1} {
		shX := side * (torsoW*0.5 + 0.068*H)
		// Shoulder axle & armored pauldron.
		mmchAddJointDrum(frame, upperXf, mmchVec3{shX - side*0.035*H, shoulderY, 0}, mmchVec3{1, 0, 0}, 0.056*H, 0.125*H, segs)
		mmchAddBeveledHull(armor, upperXf, mmchVec3{shX + side*0.025*H, shoulderY + 0.035*H, 0}, 0.145*H, 0.205*H, 0.115*H, 0.165*H, 0.135*H, 0)
		mmchAddBox(accent, upperXf, mmchVec3{shX + side*0.095*H, shoulderY + 0.035*H, 0}, mmchVec3{0.020 * H, 0.075 * H, 0.145 * H})

		// Twin dorsal shoulder missile pods (3x2 tubes each).
		podW := 0.125 * H * ws
		podH := 0.105 * H * ws
		podD := 0.155 * H * ws
		mmchAddMissilePod(armor, frame, accent, upperXf,
			mmchVec3{side * (torsoW*0.36 + 0.045*H), torsoBaseY + torsoH + podH*0.48, -0.015 * H},
			podW, podH, podD, 2, 3, segs)

		// Articulated weapon arm: upper arm -> elbow drum -> forearm cannon housing -> dual cannons.
		pShoulder := mmchVec3{shX + side*0.025*H, shoulderY - 0.035*H, 0}
		pElbow := mmchVec3{shX + side*0.048*H, shoulderY - 0.205*H*al, -0.020 * H}
		mmchAddStrutBox(frame, upperXf, pShoulder, pElbow, 0.062*H, 0.068*H, 0.058*H, 0.064*H)
		mmchAddStrutBox(armor, upperXf,
			pShoulder.Add(mmchVec3{side * 0.014 * H, -0.015 * H, 0}),
			pElbow.Add(mmchVec3{side * 0.014 * H, 0.015 * H, 0}),
			0.092*H, 0.098*H, 0.084*H, 0.090*H)
		mmchAddJointDrum(frame, upperXf, pElbow, mmchVec3{1, 0, 0}, 0.044*H, 0.105*H, segs)

		// Forearm weapon housing extending forward (+Z).
		pForeEnd := pElbow.Add(mmchVec3{0, -0.015 * H, 0.195 * H * al})
		mmchAddStrutBox(armor, upperXf, pElbow, pForeEnd, 0.108*H, 0.102*H, 0.095*H*ws, 0.092*H*ws)
		// Underslung ammo drum.
		mmchAddCylinder(frame, upperXf,
			pElbow.Add(mmchVec3{-0.042 * H, -0.062 * H, 0.075 * H * al}),
			pElbow.Add(mmchVec3{0.042 * H, -0.062 * H, 0.075 * H * al}),
			0.038*H*ws, 0.038*H*ws, segs, true, true)

		// Dual heavy cannons per arm.
		barrelLen := 0.245 * H * ws
		barrelR := 0.018 * H * ws
		for _, bo := range []float64{-1, 1} {
			orig := pForeEnd.Add(mmchVec3{bo * 0.028 * H * ws, 0.008 * H, -0.020 * H})
			mmchAddCannonAssembly(armor, frame, accent, upperXf, orig, mmchVec3{0, 0, 1}, barrelLen, barrelR, segs)
		}
	}
}

// mmchBuildScout builds an agile lightweight chicken-walker recon mech with forward-sloped
// glass cockpit canopy, chin autocannon, comms antennas, and slender digitigrade legs.
func mmchBuildScout(cfg mmchNormalizedOpts, rng *mmchRNG, armor, frame, visor, accent *mmchSubmesh) {
	H := cfg.height
	tw := cfg.torsoWidth
	ll := cfg.legLength
	al := cfg.armLength
	ws := cfg.weaponScale
	segs := cfg.segments

	lowerXf := mmchIdentityXform()
	upperXf := mmchYawXform(cfg.torsoYawRad)

	ankleY := 0.070 * H
	hockY := (0.070 + 0.245*ll) * H
	kneeY := (0.070 + 0.415*ll) * H
	hipY := (0.070 + 0.520*ll) * H
	waistY := hipY + 0.045*H
	podBaseY := waistY + 0.025*H
	podH := 0.265 * H
	podMidY := podBaseY + podH*0.5

	hipSpreadX := 0.145 * H * (0.75 + 0.25*tw)

	// Slender digitigrade chicken-walker legs.
	for _, side := range []float64{-1, 1} {
		fx := side * hipSpreadX

		// 3-toed talon foot.
		mmchAddBox(frame, lowerXf, mmchVec3{fx, 0.018 * H, 0.010 * H}, mmchVec3{0.088 * H, 0.036 * H, 0.110 * H})
		for _, toeSide := range []float64{-1, 1} {
			p0 := mmchVec3{fx + toeSide*0.020*H, 0.022 * H, 0.040 * H}
			p1 := mmchVec3{fx + toeSide*0.052*H, 0.012 * H, 0.175 * H}
			mmchAddStrutBox(armor, lowerXf, p0, p1, 0.032*H, 0.030*H, 0.020*H, 0.018*H)
		}
		mmchAddStrutBox(frame, lowerXf, mmchVec3{fx, 0.022 * H, -0.035 * H}, mmchVec3{fx, 0.012 * H, -0.145 * H}, 0.036*H, 0.028*H, 0.022*H, 0.018*H)

		pAnkle := mmchVec3{fx, ankleY, 0.010 * H}
		pHock := mmchVec3{fx, hockY, -0.110 * H}
		pKnee := mmchVec3{fx, kneeY, 0.065 * H}
		pHip := mmchVec3{fx, hipY, -0.015 * H}

		mmchAddJointDrum(frame, lowerXf, pAnkle, mmchVec3{1, 0, 0}, 0.028*H, 0.075*H, segs)
		// Lower slender strut + hydraulic rod.
		mmchAddStrutBox(frame, lowerXf, pAnkle, pHock, 0.036*H, 0.042*H, 0.032*H, 0.038*H)
		mmchAddCylinder(frame, lowerXf, pAnkle.Add(mmchVec3{0, 0, -0.032 * H}), pHock.Add(mmchVec3{0, 0, -0.032 * H}), 0.009*H, 0.008*H, segs/2, true, true)
		mmchAddStrutBox(armor, lowerXf,
			pAnkle.Add(mmchVec3{0, 0.02 * H, 0.022 * H}),
			pHock.Add(mmchVec3{0, 0.01 * H, 0.020 * H}),
			0.056*H, 0.036*H, 0.048*H, 0.032*H)

		mmchAddJointDrum(frame, lowerXf, pHock, mmchVec3{1, 0, 0}, 0.032*H, 0.082*H, segs)
		mmchAddStrutBox(frame, lowerXf, pHock, pKnee, 0.042*H, 0.048*H, 0.046*H, 0.052*H)
		mmchAddStrutBox(armor, lowerXf,
			pHock.Add(mmchVec3{side * 0.012 * H, 0.01 * H, 0.018 * H}),
			pKnee.Add(mmchVec3{side * 0.012 * H, 0.01 * H, 0.022 * H}),
			0.068*H, 0.048*H, 0.072*H, 0.052*H)

		mmchAddJointDrum(frame, lowerXf, pKnee, mmchVec3{1, 0, 0}, 0.036*H, 0.088*H, segs)
		mmchAddStrutBox(frame, lowerXf, pKnee, pHip, 0.048*H, 0.052*H, 0.054*H, 0.058*H)
		mmchAddStrutBox(armor, lowerXf,
			pKnee.Add(mmchVec3{side * 0.016 * H, 0, 0}),
			pHip.Add(mmchVec3{side * 0.018 * H, 0, 0}),
			0.078*H, 0.068*H, 0.084*H, 0.074*H)
		mmchAddJointDrum(frame, lowerXf, pHip, mmchVec3{1, 0, 0}, 0.040*H, 0.090*H, segs)
	}

	// Lightweight gyro pelvis & waist ring.
	mmchAddCylinder(frame, lowerXf, mmchVec3{-hipSpreadX, hipY, -0.015 * H}, mmchVec3{hipSpreadX, hipY, -0.015 * H}, 0.030*H, 0.030*H, segs, true, true)
	mmchAddBeveledHull(armor, lowerXf, mmchVec3{0, hipY + 0.012*H, 0}, 0.165*H*tw, 0.145*H, 0.195*H*tw, 0.175*H, 0.078*H, 0.010*H)
	mmchAddCylinder(frame, lowerXf, mmchVec3{0, waistY - 0.010*H, 0}, mmchVec3{0, podBaseY + 0.012*H, 0}, 0.082*H*tw, 0.090*H*tw, segs, true, true)

	// Sleek forward-sloped recon cockpit fuselage (rotated by torsoYaw).
	podW := 0.295 * H * tw
	podD := 0.420 * H
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, podMidY, 0.045 * H}, podW, podD, podW*0.78, podD*0.74, podH, -0.055*H)
	// Wrap-around forward-sloped glass cockpit canopy.
	mmchAddBeveledHull(visor, upperXf, mmchVec3{0, podMidY + 0.018*H, 0.215 * H}, podW*0.76, 0.135*H, podW*0.58, 0.070*H, podH*0.64, -0.042*H)
	// Canopy frame divider struts.
	for _, side := range []float64{-1, 1} {
		mmchAddStrutBox(frame, upperXf,
			mmchVec3{side * podW * 0.26, podMidY - podH*0.26, 0.275 * H},
			mmchVec3{side * podW * 0.21, podMidY + podH*0.34, 0.205 * H},
			0.016*H, 0.018*H, 0.016*H, 0.018*H)
	}
	// High-vis accent stripes on fuselage flanks.
	for _, side := range []float64{-1, 1} {
		mmchAddBox(accent, upperXf, mmchVec3{side * (podW*0.48 + 0.006*H), podMidY - 0.010*H, 0.030 * H}, mmchVec3{0.018 * H, 0.038 * H, 0.240 * H})
	}
	// Rear turbine pack.
	mmchAddBeveledHull(frame, upperXf, mmchVec3{0, podMidY + 0.015*H, -0.190 * H}, podW*0.72, 0.125*H, podW*0.60, 0.105*H, podH*0.72, 0)
	for _, side := range []float64{-1, 1} {
		mmchAddCylinder(frame, upperXf,
			mmchVec3{side * podW * 0.20, podMidY + 0.025*H, -0.240 * H},
			mmchVec3{side * podW * 0.20, podMidY + 0.025*H, -0.285 * H},
			0.036*H, 0.028*H, segs, true, true)
	}

	// Chin-mounted gimballed autocannon & optics pod.
	chinY := podBaseY - 0.028*H
	mmchAddJointDrum(frame, upperXf, mmchVec3{0, chinY + 0.018*H, 0.185 * H}, mmchVec3{1, 0, 0}, 0.034*H*ws, 0.095*H*ws, segs)
	mmchAddCannonAssembly(armor, frame, accent, upperXf,
		mmchVec3{0, chinY, 0.200 * H}, mmchVec3{0, -0.04, 1}, 0.300*H*ws, 0.016*H*ws, segs)
	// Side optic targeter lens next to chin gun.
	mmchAddBox(frame, upperXf, mmchVec3{0.068 * H * ws, chinY + 0.010*H, 0.225 * H}, mmchVec3{0.042 * H * ws, 0.042 * H * ws, 0.072 * H * ws})
	mmchAddDome(visor, upperXf, mmchVec3{0.068 * H * ws, chinY + 0.010*H, 0.262 * H}, 0.016*H*ws, 0.016*H*ws, 0.012*H*ws, segs/2+4, 4, false)

	// Side-mounted compact recon pods / light arms.
	for _, side := range []float64{-1, 1} {
		ax := side * (podW*0.52 + 0.035*H*al)
		mmchAddJointDrum(frame, upperXf, mmchVec3{ax - side*0.022*H, podMidY - 0.015*H, 0.010 * H}, mmchVec3{1, 0, 0}, 0.032*H, 0.072*H, segs)
		mmchAddBeveledHull(armor, upperXf, mmchVec3{ax + side*0.028*H, podMidY - 0.015*H, 0.045 * H * al}, 0.068*H, 0.165*H*al, 0.054*H, 0.135*H*al, 0.088*H, 0)
		mmchAddCylinder(frame, upperXf,
			mmchVec3{ax + side*0.028*H, podMidY - 0.015*H, 0.125 * H * al},
			mmchVec3{ax + side*0.028*H, podMidY - 0.015*H, (0.125*al + 0.115*ws) * H},
			0.014*H*ws, 0.011*H*ws, segs/2+4, true, true)
	}

	// Twin swept-back comms antennas & dorsal radar mast.
	antJitter := (rng.Float64() - 0.5) * 0.025 * H
	for _, side := range []float64{-1, 1} {
		base := mmchVec3{side * podW * 0.28, podBaseY + podH*0.92, -0.105 * H}
		tip := mmchVec3{side*podW*0.36 + antJitter, podBaseY + podH + 0.170*H, -0.235 * H}
		mmchAddCylinder(frame, upperXf, base, tip, 0.008*H, 0.003*H, 8, true, true)
		mmchAddDome(accent, upperXf, tip, 0.010*H, 0.010*H, 0.010*H, 8, 4, false)
	}
	// Dorsal recon dish.
	dishCenter := mmchVec3{0, podBaseY + podH + 0.062*H, -0.085 * H}
	mmchAddCylinder(frame, upperXf, mmchVec3{0, podBaseY + podH*0.92, -0.085 * H}, dishCenter, 0.016*H, 0.014*H, 8, true, true)
	mmchAddCylinder(armor, upperXf, dishCenter.Add(mmchVec3{0, 0, -0.012 * H}), dishCenter.Add(mmchVec3{0, 0.012 * H, 0.018 * H}), 0.058*H, 0.044*H, segs, true, true)
	mmchAddDome(visor, upperXf, dishCenter.Add(mmchVec3{0, 0.014 * H, 0.022 * H}), 0.016*H, 0.016*H, 0.016*H, 8, 4, false)
}

// mmchBuildLoader builds a yellow industrial warehouse exo-loader with open roll-cage
// operator frame, hydraulic forklift claw arms, rear battery pack, and hazard striping.
func mmchBuildLoader(cfg mmchNormalizedOpts, rng *mmchRNG, armor, frame, visor, accent *mmchSubmesh) {
	H := cfg.height
	tw := cfg.torsoWidth
	ll := cfg.legLength
	al := cfg.armLength
	ws := cfg.weaponScale
	segs := cfg.segments

	lowerXf := mmchIdentityXform()
	upperXf := mmchYawXform(cfg.torsoYawRad)

	ankleY := 0.080 * H
	kneeY := (0.080 + 0.195*ll) * H
	hipY := (0.080 + 0.365*ll) * H
	deckY := hipY + 0.060*H
	cageH := 0.430 * H
	cageTopY := deckY + cageH

	hipSpreadX := 0.180 * H * (0.75 + 0.25*tw)

	// Sturdy industrial hydraulic legs and tread boots.
	for _, side := range []float64{-1, 1} {
		fx := side * hipSpreadX
		// Flat steel tread boot + yellow bumper + hazard stripe.
		mmchAddBox(frame, lowerXf, mmchVec3{fx, 0.026 * H, 0.025 * H}, mmchVec3{0.150 * H, 0.052 * H, 0.265 * H})
		mmchAddBeveledHull(armor, lowerXf, mmchVec3{fx, 0.056 * H, 0.045 * H}, 0.145*H, 0.230*H, 0.125*H, 0.180*H, 0.042*H, -0.012*H)
		mmchAddBox(accent, lowerXf, mmchVec3{fx, 0.052 * H, 0.155 * H}, mmchVec3{0.130 * H, 0.024 * H, 0.018 * H})

		pAnkle := mmchVec3{fx, ankleY, 0.015 * H}
		pKnee := mmchVec3{fx, kneeY, 0.045 * H}
		pHip := mmchVec3{fx, hipY, 0.0}

		mmchAddJointDrum(frame, lowerXf, pAnkle, mmchVec3{1, 0, 0}, 0.040*H, 0.120*H, segs)
		// Shin column + twin front hydraulic pistons + yellow shin guard.
		mmchAddStrutBox(frame, lowerXf, pAnkle, pKnee, 0.075*H, 0.085*H, 0.078*H, 0.088*H)
		for _, ps := range []float64{-1, 1} {
			mmchAddCylinder(frame, lowerXf,
				mmchVec3{fx + ps*0.036*H, ankleY, -0.042 * H},
				mmchVec3{fx + ps*0.036*H, kneeY, -0.025 * H},
				0.016*H, 0.013*H, segs/2+4, true, true)
		}
		mmchAddStrutBox(armor, lowerXf,
			pAnkle.Add(mmchVec3{0, 0.015 * H, 0.048 * H}),
			pKnee.Add(mmchVec3{0, 0.010 * H, 0.048 * H}),
			0.118*H, 0.042*H, 0.118*H, 0.042*H)

		mmchAddJointDrum(frame, lowerXf, pKnee, mmchVec3{1, 0, 0}, 0.046*H, 0.130*H, segs)
		mmchAddStrutBox(frame, lowerXf, pKnee, pHip, 0.082*H, 0.090*H, 0.088*H, 0.096*H)
		mmchAddStrutBox(armor, lowerXf,
			pKnee.Add(mmchVec3{side * 0.020 * H, 0, 0}),
			pHip.Add(mmchVec3{side * 0.024 * H, 0, 0}),
			0.128*H, 0.115*H, 0.135*H, 0.120*H)
		mmchAddJointDrum(frame, lowerXf, pHip, mmchVec3{1, 0, 0}, 0.052*H, 0.125*H, segs)
	}

	// Pelvis crossbeam & swivel turret base.
	pelvisW := 0.360 * H * tw
	mmchAddBox(armor, lowerXf, mmchVec3{0, hipY + 0.015*H, 0}, mmchVec3{pelvisW, 0.095 * H, 0.210 * H})
	mmchAddCylinder(frame, lowerXf, mmchVec3{0, deckY - 0.025*H, 0}, mmchVec3{0, deckY + 0.018*H, 0}, 0.125*H*tw, 0.130*H*tw, segs, true, true)

	// Open roll-cage operator frame (rotated by torsoYaw).
	cageW := 0.360 * H * tw
	cageD := 0.310 * H
	tubeR := 0.018 * H

	// Operator floor deck & hazard front bumper.
	mmchAddBox(armor, upperXf, mmchVec3{0, deckY + 0.024*H, 0.025 * H}, mmchVec3{cageW, 0.050 * H, cageD})
	for i := 0; i < 5; i++ {
		sx := -cageW*0.40 + float64(i)*cageW*0.20
		mmchAddBox(accent, upperXf, mmchVec3{sx, deckY + 0.024*H, 0.025*H + cageD*0.51}, mmchVec3{cageW * 0.10, 0.044 * H, 0.014 * H})
	}

	// Operator seat, backrest, and illuminated control console.
	mmchAddBox(frame, upperXf, mmchVec3{0, deckY + 0.095*H, -0.025 * H}, mmchVec3{cageW * 0.44, 0.045 * H, 0.140 * H})
	mmchAddBox(frame, upperXf, mmchVec3{0, deckY + 0.215*H, -0.085 * H}, mmchVec3{cageW * 0.44, 0.220 * H, 0.042 * H})
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, deckY + 0.165*H, 0.135 * H}, cageW*0.56, 0.090*H, cageW*0.48, 0.065*H, 0.130*H, -0.015*H)
	mmchAddBox(visor, upperXf, mmchVec3{0, deckY + 0.215*H, 0.125 * H}, mmchVec3{cageW * 0.36, 0.048 * H, 0.018 * H})

	// Tubular roll-cage pillars & roof frame.
	cL, cR := -cageW*0.46, cageW*0.46
	cB, cF := -cageD*0.44+0.025*H, cageD*0.44+0.025*H
	botCorners := [4]mmchVec3{
		{cL, deckY + 0.045*H, cB},
		{cR, deckY + 0.045*H, cB},
		{cR, deckY + 0.045*H, cF},
		{cL, deckY + 0.045*H, cF},
	}
	topCorners := [4]mmchVec3{
		{cL * 0.90, cageTopY, cB * 0.92},
		{cR * 0.90, cageTopY, cB * 0.92},
		{cR * 0.86, cageTopY - 0.025*H, cF * 0.78},
		{cL * 0.86, cageTopY - 0.025*H, cF * 0.78},
	}
	for i := 0; i < 4; i++ {
		mmchAddCylinder(armor, upperXf, botCorners[i], topCorners[i], tubeR, tubeR, segs/2+4, true, true)
		next := (i + 1) % 4
		mmchAddCylinder(armor, upperXf, topCorners[i], topCorners[next], tubeR, tubeR, segs/2+4, true, true)
	}
	// Overhead safety grate slats + warning strobe beacon.
	for i := 1; i <= 3; i++ {
		t := float64(i) / 4.0
		p0 := topCorners[0].Add(topCorners[3].Sub(topCorners[0]).Scale(t))
		p1 := topCorners[1].Add(topCorners[2].Sub(topCorners[1]).Scale(t))
		mmchAddCylinder(accent, upperXf, p0, p1, tubeR*0.72, tubeR*0.72, 8, true, true)
	}
	beaconX := (rng.Float64() - 0.5) * 0.04 * H
	mmchAddCylinder(frame, upperXf, mmchVec3{beaconX, cageTopY, -0.02 * H}, mmchVec3{beaconX, cageTopY + 0.025*H, -0.02 * H}, 0.032*H, 0.028*H, segs, true, true)
	mmchAddDome(visor, upperXf, mmchVec3{beaconX, cageTopY + 0.025*H, -0.02 * H}, 0.026*H, 0.038*H, 0.026*H, segs, 6, true)

	// Rear industrial battery pack with cooling fins & hazard stripe band.
	batZ := cB - 0.115*H
	batMidY := deckY + cageH*0.48
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, batMidY, batZ}, cageW*0.84, 0.185*H, cageW*0.78, 0.165*H, cageH*0.72, 0)
	mmchAddBox(accent, upperXf, mmchVec3{0, batMidY - cageH*0.18, batZ - 0.095*H}, mmchVec3{cageW * 0.80, 0.042 * H, 0.016 * H})
	mmchAddBox(visor, upperXf, mmchVec3{0, batMidY + cageH*0.20, batZ - 0.092*H}, mmchVec3{cageW * 0.36, 0.028 * H, 0.014 * H})
	for i := -2; i <= 2; i++ {
		mmchAddBox(frame, upperXf, mmchVec3{float64(i) * cageW * 0.14, batMidY, batZ - 0.095*H}, mmchVec3{0.018 * H, cageH * 0.32, 0.024 * H})
	}

	// Hydraulic forklift claw arms.
	shoulderY := deckY + cageH*0.66
	for _, side := range []float64{-1, 1} {
		shX := side * (cageW*0.50 + 0.068*H)
		mmchAddJointDrum(frame, upperXf, mmchVec3{shX - side*0.032*H, shoulderY, 0.020 * H}, mmchVec3{1, 0, 0}, 0.050*H, 0.115*H, segs)

		pSh := mmchVec3{shX + side*0.018*H, shoulderY, 0.020 * H}
		pEl := mmchVec3{shX + side*0.038*H, shoulderY - 0.210*H*al, 0.085 * H * al}
		pWr := mmchVec3{shX + side*0.018*H, shoulderY - 0.195*H*al, 0.320 * H * al}

		// Upper boom + hydraulic ram.
		mmchAddStrutBox(armor, upperXf, pSh, pEl, 0.088*H, 0.092*H, 0.078*H, 0.082*H)
		mmchAddCylinder(frame, upperXf,
			pSh.Add(mmchVec3{0, 0.055 * H, 0.025 * H}),
			pEl.Add(mmchVec3{0, 0.045 * H, 0.030 * H}),
			0.020*H, 0.016*H, segs/2+4, true, true)
		mmchAddJointDrum(frame, upperXf, pEl, mmchVec3{1, 0, 0}, 0.044*H, 0.105*H, segs)

		// Forearm hydraulic boom.
		mmchAddStrutBox(armor, upperXf, pEl, pWr, 0.082*H, 0.085*H, 0.074*H, 0.078*H)
		mmchAddCylinder(frame, upperXf,
			pEl.Add(mmchVec3{0, -0.050 * H, 0.020 * H}),
			pWr.Add(mmchVec3{0, -0.042 * H, -0.015 * H}),
			0.018*H, 0.015*H, segs/2+4, true, true)
		// Wrist rotator drum.
		mmchAddCylinder(frame, upperXf, pWr.Add(mmchVec3{0, 0, -0.020 * H}), pWr.Add(mmchVec3{0, 0, 0.045 * H}), 0.046*H*ws, 0.046*H*ws, segs, true, true)

		// Articulated upper & lower forklift pincer claws.
		clawBase := pWr.Add(mmchVec3{0, 0, 0.048 * H})
		clawLen := 0.215 * H * ws
		// Upper claw finger.
		uMid := clawBase.Add(mmchVec3{0, 0.068 * H * ws, clawLen * 0.55})
		uTip := clawBase.Add(mmchVec3{0, 0.024 * H * ws, clawLen})
		mmchAddStrutBox(frame, upperXf, clawBase.Add(mmchVec3{0, 0.028 * H * ws, 0}), uMid, 0.044*H*ws, 0.032*H*ws, 0.038*H*ws, 0.028*H*ws)
		mmchAddStrutBox(accent, upperXf, uMid, uTip, 0.036*H*ws, 0.026*H*ws, 0.022*H*ws, 0.018*H*ws)
		// Lower forklift blade.
		lMid := clawBase.Add(mmchVec3{0, -0.062 * H * ws, clawLen * 0.50})
		lTip := clawBase.Add(mmchVec3{0, -0.052 * H * ws, clawLen * 1.05})
		mmchAddStrutBox(frame, upperXf, clawBase.Add(mmchVec3{0, -0.028 * H * ws, 0}), lMid, 0.056*H*ws, 0.028*H*ws, 0.052*H*ws, 0.024*H*ws)
		mmchAddStrutBox(accent, upperXf, lMid, lTip, 0.050*H*ws, 0.024*H*ws, 0.038*H*ws, 0.014*H*ws)
	}
}

// mmchBuildSpider builds a four-legged armored tactical walker with a low central
// sensor dome turret, twin railguns, and articulated 3-segment spider legs.
func mmchBuildSpider(cfg mmchNormalizedOpts, rng *mmchRNG, armor, frame, visor, accent *mmchSubmesh) {
	H := cfg.height
	tw := cfg.torsoWidth
	ll := cfg.legLength
	al := cfg.armLength
	ws := cfg.weaponScale
	segs := cfg.segments

	lowerXf := mmchIdentityXform()
	upperXf := mmchYawXform(cfg.torsoYawRad)

	hullY := (0.42 * ll) * H
	hullH := 0.22 * H
	hullR := 0.36 * H * tw
	turretBaseY := hullY + hullH*0.5 + 0.035*H
	turretH := 0.21 * H

	// Low central armored chassis.
	mmchAddBeveledHull(armor, lowerXf, mmchVec3{0, hullY, 0}, hullR*1.65, hullR*1.75, hullR*1.45, hullR*1.55, hullH, 0)
	mmchAddCylinder(frame, lowerXf, mmchVec3{0, hullY - hullH*0.56, 0}, mmchVec3{0, hullY - hullH*0.42, 0}, hullR*0.65, hullR*0.72, segs, true, true)
	// Corner bumper accents.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmchAddBox(accent, lowerXf, mmchVec3{sx * hullR * 0.72, hullY, sz * hullR * 0.76}, mmchVec3{0.095 * H, hullH * 0.42, 0.095 * H})
		}
	}

	// Four articulated 3-segment spider legs at ±42°, ±138°.
	legAngles := []float64{
		42.0 * math.Pi / 180.0,
		138.0 * math.Pi / 180.0,
		-42.0 * math.Pi / 180.0,
		-138.0 * math.Pi / 180.0,
	}
	for _, ang := range legAngles {
		dx, dz := math.Sin(ang), math.Cos(ang)
		radDir := mmchVec3{dx, 0, dz}
		tangDir := mmchVec3{dz, 0, -dx}

		pHip := mmchVec3{dx * hullR * 0.78, hullY - 0.015*H, dz * hullR * 0.78}
		pKnee := mmchVec3{dx * (hullR*0.78 + 0.30*H*ll), hullY + 0.24*H*ll, dz * (hullR*0.78 + 0.30*H*ll)}
		pAnkle := mmchVec3{dx * (hullR*0.78 + 0.56*H*ll), hullY * 0.46, dz * (hullR*0.78 + 0.56*H*ll)}
		pFoot := mmchVec3{dx * (hullR*0.78 + 0.66*H*ll), 0.025 * H, dz * (hullR*0.78 + 0.66*H*ll)}

		// Hip socket drum.
		mmchAddJointDrum(frame, lowerXf, pHip, tangDir, 0.068*H, 0.115*H, segs)

		// Segment 1: Femur (angled up & out).
		mmchAddStrutBox(frame, lowerXf, pHip, pKnee, 0.072*H, 0.082*H, 0.064*H, 0.074*H)
		mmchAddStrutBox(armor, lowerXf,
			pHip.Add(mmchVec3{0, 0.042 * H, 0}),
			pKnee.Add(mmchVec3{0, 0.040 * H, 0}),
			0.105*H, 0.056*H, 0.095*H, 0.052*H)
		// Underslung femur hydraulic piston.
		mmchAddCylinder(frame, lowerXf,
			pHip.Add(mmchVec3{0, -0.050 * H, 0}),
			pKnee.Add(mmchVec3{0, -0.042 * H, 0}),
			0.020*H, 0.016*H, segs/2+4, true, true)

		// Knee hinge drum + armor cap.
		mmchAddJointDrum(frame, lowerXf, pKnee, tangDir, 0.062*H, 0.110*H, segs)
		mmchAddDome(accent, lowerXf, pKnee.Add(mmchVec3{0, 0.052 * H, 0}), 0.055*H, 0.042*H, 0.055*H, segs/2+4, 4, true)

		// Segment 2: Tibia (out & down).
		mmchAddStrutBox(frame, lowerXf, pKnee, pAnkle, 0.062*H, 0.068*H, 0.050*H, 0.056*H)
		mmchAddStrutBox(armor, lowerXf,
			pKnee.Add(radDir.Scale(0.032*H)),
			pAnkle.Add(radDir.Scale(0.026*H)),
			0.092*H, 0.048*H, 0.076*H, 0.042*H)

		// Ankle drum.
		mmchAddJointDrum(frame, lowerXf, pAnkle, tangDir, 0.048*H, 0.092*H, segs)

		// Segment 3: Tarsus + circular stabilizer foot pad at Y=0.
		mmchAddCylinder(frame, lowerXf, pAnkle, pFoot, 0.044*H, 0.028*H, segs, true, true)
		mmchAddCylinder(armor, lowerXf, mmchVec3{pFoot.x, 0, pFoot.z}, mmchVec3{pFoot.x, 0.036 * H, pFoot.z}, 0.088*H, 0.068*H, segs, true, true)
	}

	// Central turret ring (rotated by torsoYaw).
	mmchAddCylinder(frame, lowerXf, mmchVec3{0, hullY + hullH*0.5, 0}, mmchVec3{0, turretBaseY + 0.020*H, 0}, hullR*0.72, hullR*0.68, segs, true, true)
	turretW := hullR * 1.25
	turretD := hullR * 1.38
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, turretBaseY + turretH*0.5, -0.020 * H}, turretW, turretD, turretW*0.78, turretD*0.80, turretH, -0.020*H)

	// Central glowing sensor dome turret & forward optic slit.
	domeY := turretBaseY + turretH
	mmchAddCylinder(frame, upperXf, mmchVec3{0, domeY - 0.010*H, 0.015 * H}, mmchVec3{0, domeY + 0.028*H, 0.015 * H}, 0.145*H, 0.135*H, segs, true, true)
	mmchAddDome(visor, upperXf, mmchVec3{0, domeY + 0.025*H, 0.015 * H}, 0.125*H, 0.115*H, 0.125*H, segs, 8, true)
	// Forward main optical sensor eye.
	mmchAddBox(frame, upperXf, mmchVec3{0, turretBaseY + turretH*0.55, turretD * 0.48}, mmchVec3{turretW * 0.44, turretH * 0.42, 0.065 * H})
	mmchAddBox(visor, upperXf, mmchVec3{0, turretBaseY + turretH*0.55, turretD*0.51 + 0.015*H}, mmchVec3{turretW * 0.34, turretH * 0.24, 0.028 * H})

	// Rear capacitor rack & antenna.
	mmchAddBox(frame, upperXf, mmchVec3{0, turretBaseY + turretH*0.52, -turretD*0.52 - 0.055*H}, mmchVec3{turretW * 0.68, turretH * 0.72, 0.115 * H})
	antOff := (rng.Float64() - 0.5) * 0.04 * H
	mmchAddCylinder(frame, upperXf,
		mmchVec3{turretW*0.24 + antOff, domeY, -turretD * 0.32},
		mmchVec3{turretW*0.28 + antOff, domeY + 0.18*H, -turretD * 0.42},
		0.012*H, 0.005*H, 8, true, true)

	// Twin cheek-mounted electromagnetic railguns.
	railY := turretBaseY + turretH*0.52
	for _, side := range []float64{-1, 1} {
		rx := side * (turretW*0.50 + 0.095*H*al)
		// Cheek mount bracket & trunnion.
		mmchAddJointDrum(frame, upperXf, mmchVec3{rx - side*0.048*H, railY, 0.020 * H}, mmchVec3{1, 0, 0}, 0.056*H, 0.110*H, segs)
		// Armored railgun breech receiver.
		mmchAddBeveledHull(armor, upperXf, mmchVec3{rx, railY, 0.060 * H}, 0.115*H*ws, 0.295*H*ws, 0.098*H*ws, 0.255*H*ws, 0.125*H*ws, 0)
		// Parallel upper & lower accelerator rails.
		railStartZ := 0.190 * H * ws
		railEndZ := (0.190 + 0.480*ws) * H
		for _, rSign := range []float64{-1, 1} {
			mmchAddStrutBox(frame, upperXf,
				mmchVec3{rx, railY + rSign*0.032*H*ws, railStartZ},
				mmchVec3{rx, railY + rSign*0.026*H*ws, railEndZ},
				0.042*H*ws, 0.026*H*ws, 0.032*H*ws, 0.020*H*ws)
		}
		// Glowing central electromagnetic core strip between rails.
		mmchAddBox(visor, upperXf, mmchVec3{rx, railY, (railStartZ + railEndZ) * 0.5}, mmchVec3{0.020 * H * ws, 0.022 * H * ws, (railEndZ - railStartZ) * 0.92})
		// Side cooling fins.
		for f := 0; f < 3; f++ {
			fz := railStartZ + (railEndZ-railStartZ)*(0.20+0.25*float64(f))
			mmchAddBox(accent, upperXf, mmchVec3{rx + side*0.030*H*ws, railY, fz}, mmchVec3{0.018 * H * ws, 0.088 * H * ws, 0.028 * H * ws})
		}
	}
}

// mmchBuildSiege builds a broad fortress-walker with twin long-barrel dorsal artillery
// cannons, reactive armor plates, and wide stabilizing foot pads.
func mmchBuildSiege(cfg mmchNormalizedOpts, rng *mmchRNG, armor, frame, visor, accent *mmchSubmesh) {
	H := cfg.height
	tw := cfg.torsoWidth
	ll := cfg.legLength
	al := cfg.armLength
	ws := cfg.weaponScale
	segs := cfg.segments

	lowerXf := mmchIdentityXform()
	upperXf := mmchYawXform(cfg.torsoYawRad)

	ankleY := 0.085 * H
	kneeY := (0.085 + 0.195*ll) * H
	hipY := (0.085 + 0.365*ll) * H
	waistY := hipY + 0.070*H
	hullBaseY := waistY + 0.030*H
	hullH := 0.290 * H
	hullMidY := hullBaseY + hullH*0.5

	hipSpreadX := 0.235 * H * (0.70 + 0.30*tw)

	// Broad stabilizing foot pads & heavy pillar legs.
	for _, side := range []float64{-1, 1} {
		fx := side * hipSpreadX

		// Massive armored fortress foot pad.
		mmchAddBeveledHull(frame, lowerXf, mmchVec3{fx, 0.028 * H, 0.010 * H}, 0.215*H, 0.305*H, 0.185*H, 0.255*H, 0.056*H, 0)
		mmchAddBeveledHull(armor, lowerXf, mmchVec3{fx, 0.062 * H, 0.015 * H}, 0.195*H, 0.250*H, 0.160*H, 0.200*H, 0.042*H, 0)
		// Front & rear deployable recoil stabilizer spades.
		for _, zSign := range []float64{-1, 1} {
			mmchAddStrutBox(frame, lowerXf,
				mmchVec3{fx, 0.048 * H, zSign * 0.125 * H},
				mmchVec3{fx, 0.016 * H, zSign * 0.215 * H},
				0.135*H, 0.038*H, 0.155*H, 0.028*H)
			mmchAddBox(accent, lowerXf, mmchVec3{fx, 0.036 * H, zSign * 0.175 * H}, mmchVec3{0.120 * H, 0.020 * H, 0.026 * H})
		}

		pAnkle := mmchVec3{fx, ankleY, 0.005 * H}
		pKnee := mmchVec3{fx, kneeY, 0.030 * H}
		pHip := mmchVec3{fx, hipY, -0.010 * H}

		mmchAddJointDrum(frame, lowerXf, pAnkle, mmchVec3{1, 0, 0}, 0.052*H, 0.165*H, segs)
		// Heavy shin pillar + massive front armored shield + dual recoil pistons.
		mmchAddStrutBox(frame, lowerXf, pAnkle, pKnee, 0.095*H, 0.105*H, 0.102*H, 0.112*H)
		mmchAddStrutBox(armor, lowerXf,
			pAnkle.Add(mmchVec3{0, 0.010 * H, 0.058 * H}),
			pKnee.Add(mmchVec3{0, 0.020 * H, 0.064 * H}),
			0.168*H, 0.065*H, 0.178*H, 0.072*H)
		for _, ps := range []float64{-1, 1} {
			mmchAddCylinder(frame, lowerXf,
				mmchVec3{fx + ps*0.052*H, ankleY, -0.055 * H},
				mmchVec3{fx + ps*0.052*H, kneeY, -0.045 * H},
				0.022*H, 0.018*H, segs/2+4, true, true)
		}

		mmchAddJointDrum(frame, lowerXf, pKnee, mmchVec3{1, 0, 0}, 0.058*H, 0.175*H, segs)
		mmchAddStrutBox(frame, lowerXf, pKnee, pHip, 0.108*H, 0.115*H, 0.118*H, 0.125*H)
		mmchAddStrutBox(armor, lowerXf,
			pKnee.Add(mmchVec3{side * 0.025 * H, 0, 0.010 * H}),
			pHip.Add(mmchVec3{side * 0.028 * H, 0, 0.005 * H}),
			0.180*H, 0.155*H, 0.190*H, 0.165*H)
		mmchAddJointDrum(frame, lowerXf, pHip, mmchVec3{1, 0, 0}, 0.065*H, 0.165*H, segs)
	}

	// Heavy armored pelvis & wide turret ring.
	mmchAddCylinder(frame, lowerXf, mmchVec3{-hipSpreadX, hipY, -0.010 * H}, mmchVec3{hipSpreadX, hipY, -0.010 * H}, 0.056*H, 0.056*H, segs, true, true)
	pelvisW := 0.340 * H * tw
	mmchAddBeveledHull(armor, lowerXf, mmchVec3{0, hipY + 0.018*H, 0.005 * H}, pelvisW*0.86, 0.225*H, pelvisW, 0.255*H, 0.120*H, 0)
	mmchAddCylinder(frame, lowerXf, mmchVec3{0, waistY - 0.015*H, 0}, mmchVec3{0, hullBaseY + 0.018*H, 0}, 0.165*H*tw, 0.175*H*tw, segs, true, true)

	// Broad fortress upper hull (rotated by torsoYaw).
	hullW := 0.560 * H * tw
	hullD := 0.420 * H
	mmchAddBeveledHull(armor, upperXf, mmchVec3{0, hullMidY, 0}, hullW, hullD, hullW*0.90, hullD*0.88, hullH, -0.015*H)

	// Heavily recessed armored bunker slit visor.
	mmchAddBox(frame, upperXf, mmchVec3{0, hullMidY + 0.032*H, hullD*0.48 + 0.018*H}, mmchVec3{hullW * 0.52, 0.068 * H, 0.052 * H})
	mmchAddBox(visor, upperXf, mmchVec3{0, hullMidY + 0.032*H, hullD*0.48 + 0.038*H}, mmchVec3{hullW * 0.42, 0.032 * H, 0.022 * H})

	// Front reactive armor (ERA) brick array.
	eraCols := 4
	eraRows := 2
	brickW := (hullW * 0.72) / float64(eraCols)
	for r := 0; r < eraRows; r++ {
		by := hullBaseY + 0.048*H + float64(r)*0.068*H
		for c := 0; c < eraCols; c++ {
			bx := -hullW*0.36 + brickW*(float64(c)+0.5)
			jitter := (rng.Float64() - 0.5) * 0.004 * H
			mmchAddBeveledHull(armor, upperXf, mmchVec3{bx, by, hullD*0.50 + 0.022*H + jitter}, brickW*0.86, 0.036*H, brickW*0.78, 0.026*H, 0.052*H, -0.006*H)
			if r == 0 {
				mmchAddBox(accent, upperXf, mmchVec3{bx, by - 0.022*H, hullD*0.50 + 0.036*H + jitter}, mmchVec3{brickW * 0.72, 0.012 * H, 0.010 * H})
			}
		}
	}

	// Rear generator radiator blocks.
	mmchAddBeveledHull(frame, upperXf, mmchVec3{0, hullMidY, -hullD*0.50 - 0.068*H}, hullW*0.76, 0.145*H, hullW*0.68, 0.125*H, hullH*0.80, 0)

	// Side auxiliary defense weapon sponsons (scaled by armLength & weaponScale).
	for _, side := range []float64{-1, 1} {
		sx := side * (hullW*0.50 + 0.088*H*al)
		mmchAddJointDrum(frame, upperXf, mmchVec3{sx - side*0.045*H, hullMidY - 0.010*H, 0.025 * H}, mmchVec3{1, 0, 0}, 0.052*H, 0.110*H, segs)
		mmchAddBeveledHull(armor, upperXf, mmchVec3{sx, hullMidY - 0.010*H, 0.055 * H * al}, 0.125*H, 0.225*H*al, 0.105*H, 0.185*H*al, 0.135*H, 0)
		mmchAddBox(accent, upperXf, mmchVec3{sx + side*0.062*H, hullMidY - 0.010*H, 0.055 * H * al}, mmchVec3{0.018 * H, 0.065 * H, 0.140 * H * al})
		// Twin sponson autocannons.
		for _, bo := range []float64{-1, 1} {
			mmchAddCylinder(frame, upperXf,
				mmchVec3{sx, hullMidY - 0.010*H + bo*0.026*H*ws, 0.140 * H * al},
				mmchVec3{sx, hullMidY - 0.010*H + bo*0.026*H*ws, (0.140*al + 0.185*ws) * H},
				0.016*H*ws, 0.013*H*ws, segs/2+4, true, true)
		}
	}

	// Twin long-barrel dorsal artillery cannons on reinforced trunnion cradles.
	cradleBaseY := hullBaseY + hullH
	elevDir := mmchVec3{0, 0.24, 0.97}.Norm()
	for _, side := range []float64{-1, 1} {
		cx := side * hullW * 0.25
		// Armored trunnion cradle cheeks.
		for _, cs := range []float64{-1, 1} {
			mmchAddBeveledHull(frame, upperXf, mmchVec3{cx + cs*0.052*H*ws, cradleBaseY + 0.058*H, -0.055 * H}, 0.028*H, 0.175*H, 0.024*H, 0.125*H, 0.118*H, 0)
		}
		pivot := mmchVec3{cx, cradleBaseY + 0.095*H, -0.055 * H}
		mmchAddJointDrum(frame, upperXf, pivot, mmchVec3{1, 0, 0}, 0.044*H*ws, 0.135*H*ws, segs)

		// Heavy artillery breech block extending behind pivot.
		breechBack := pivot.Sub(elevDir.Scale(0.165 * H * ws))
		breechFront := pivot.Add(elevDir.Scale(0.135 * H * ws))
		mmchAddStrutBox(armor, upperXf, breechBack, breechFront, 0.115*H*ws, 0.115*H*ws, 0.102*H*ws, 0.102*H*ws)
		// Twin recoil recuperator cylinders under barrel.
		for _, rs := range []float64{-1, 1} {
			r0 := pivot.Add(mmchVec3{rs * 0.032 * H * ws, -0.048 * H * ws, 0})
			r1 := r0.Add(elevDir.Scale(0.245 * H * ws))
			mmchAddCylinder(frame, upperXf, r0, r1, 0.020*H*ws, 0.018*H*ws, segs/2+4, true, true)
		}
		// Long tapered artillery barrel + accent collar + heavy slotted muzzle brake.
		barrelLen := 0.560 * H * ws
		mmchAddCannonAssembly(armor, frame, accent, upperXf,
			pivot.Add(elevDir.Scale(0.060*H*ws)), elevDir, barrelLen, 0.028*H*ws, segs)
	}
}

type mmchRNG struct {
	state uint64
}

func mmchNewRNG(seed int64) *mmchRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmchRNG{state: s}
}

func (r *mmchRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmchRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mmchCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmchCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmchCleanZero(v[0]), mmchCleanZero(v[1]), mmchCleanZero(v[2])}
}

func mmchIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmchParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mmchSRGBToLinear(float64(r) / 255.0),
		mmchSRGBToLinear(float64(g) / 255.0),
		mmchSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmchSRGBToLinear(c float64) float64 {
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

func mmchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshmech-*.tmp")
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
