package authormeshsplit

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
	mskbDefaultPreset   = "street"
	mskbDefaultSegments = 20
	mskbDefaultSeed     = int64(1)

	mskbMinSegments = 8
	mskbMaxSegments = 64
)

// MeshSkateboardOptions configures BuildMeshSkateboard and WriteMeshSkateboardGLB.
// Zero values for numeric dimensions and empty strings for colors select the active preset's defaults.
type MeshSkateboardOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Thickness   float64
	KickAngle   float64
	WheelRadius float64
	TruckHeight float64
	Segments    int
	Seed        int64
	DeckColor   string
	GripColor   string
	TruckColor  string
	WheelColor  string
	AccentColor string
}

// DefaultMeshSkateboardOptions returns the default procedural skateboard generator options.
func DefaultMeshSkateboardOptions() MeshSkateboardOptions {
	return MeshSkateboardOptions{
		Preset:   mskbDefaultPreset,
		Segments: mskbDefaultSegments,
		Seed:     mskbDefaultSeed,
	}
}

// MeshSkateboardReport summarizes a BuildMeshSkateboard or WriteMeshSkateboardGLB run.
type MeshSkateboardReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Thickness   float64    `json:"thickness"`
	KickAngle   float64    `json:"kickAngle"`
	WheelRadius float64    `json:"wheelRadius"`
	TruckHeight float64    `json:"truckHeight"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mskbPresetDefaults struct {
	length      float64
	width       float64
	thickness   float64
	kickAngle   float64
	wheelRadius float64
	truckHeight float64
	deckColor   string
	gripColor   string
	truckColor  string
	wheelColor  string
	accentColor string
}

func mskbDefaultsForPreset(preset string) (mskbPresetDefaults, bool) {
	switch preset {
	case "street":
		return mskbPresetDefaults{
			length:      0.80,
			width:       0.205,
			thickness:   0.011,
			kickAngle:   18.0,
			wheelRadius: 0.027,
			truckHeight: 0.055,
			deckColor:   "#d6a365",
			gripColor:   "#1c1e21",
			truckColor:  "#c4c9cf",
			wheelColor:  "#f0ece1",
			accentColor: "#d93829",
		}, true
	case "longboard":
		return mskbPresetDefaults{
			length:      1.06,
			width:       0.245,
			thickness:   0.013,
			kickAngle:   6.0,
			wheelRadius: 0.036,
			truckHeight: 0.062,
			deckColor:   "#b87a42",
			gripColor:   "#202226",
			truckColor:  "#2c3138",
			wheelColor:  "#e86a24",
			accentColor: "#2ea3b8",
		}, true
	case "retro":
		return mskbPresetDefaults{
			length:      0.58,
			width:       0.155,
			thickness:   0.014,
			kickAngle:   20.0,
			wheelRadius: 0.030,
			truckHeight: 0.048,
			deckColor:   "#e6b422",
			gripColor:   "#c99616",
			truckColor:  "#d0d5da",
			wheelColor:  "#24a89e",
			accentColor: "#e04f33",
		}, true
	case "electric":
		return mskbPresetDefaults{
			length:      0.98,
			width:       0.260,
			thickness:   0.016,
			kickAngle:   12.0,
			wheelRadius: 0.075,
			truckHeight: 0.082,
			deckColor:   "#26292e",
			gripColor:   "#16181b",
			truckColor:  "#484f58",
			wheelColor:  "#1f2124",
			accentColor: "#f0a500",
		}, true
	case "hoverboard":
		return mskbPresetDefaults{
			length:      0.82,
			width:       0.230,
			thickness:   0.026,
			kickAngle:   10.0,
			wheelRadius: 0.022,
			truckHeight: 0.045,
			deckColor:   "#d92b7a",
			gripColor:   "#24202c",
			truckColor:  "#b8c4d0",
			wheelColor:  "#00f0ff",
			accentColor: "#ff2a85",
		}, true
	default:
		return mskbPresetDefaults{}, false
	}
}

type mskbNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	thickness   float64
	kickAngle   float64
	wheelRadius float64
	truckHeight float64
	segments    int
	seed        int64
	deckColor   [3]float64
	gripColor   [3]float64
	truckColor  [3]float64
	wheelColor  [3]float64
	accentColor [3]float64
}

func mskbNormalizeOptions(opts MeshSkateboardOptions) (mskbNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mskbDefaultPreset
	}
	def, ok := mskbDefaultsForPreset(preset)
	if !ok {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: unsupported preset %q (want street, longboard, retro, electric, or hoverboard)", opts.Preset)
	}

	length := opts.Length
	if length == 0 {
		length = def.length
	}
	if !mskbIsFinite(length) || length < 0.30 || length > 2.50 {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: length must be finite and in [0.30, 2.50], got %v", opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = def.width
	}
	if !mskbIsFinite(width) || width < 0.10 || width > 0.60 {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: width must be finite and in [0.10, 0.60], got %v", opts.Width)
	}

	thickness := opts.Thickness
	if thickness == 0 {
		thickness = def.thickness
	}
	if !mskbIsFinite(thickness) || thickness < 0.005 || thickness > 0.08 {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: thickness must be finite and in [0.005, 0.08], got %v", opts.Thickness)
	}

	kickAngle := opts.KickAngle
	if kickAngle == 0 {
		kickAngle = def.kickAngle
	}
	if !mskbIsFinite(kickAngle) || kickAngle < 0 || kickAngle > 45 {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: kick-angle must be finite and in [0, 45], got %v", opts.KickAngle)
	}

	wheelRadius := opts.WheelRadius
	if wheelRadius == 0 {
		wheelRadius = def.wheelRadius
	}
	if !mskbIsFinite(wheelRadius) || wheelRadius < 0.012 || wheelRadius > 0.15 {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: wheel-radius must be finite and in [0.012, 0.15], got %v", opts.WheelRadius)
	}

	truckHeight := opts.TruckHeight
	if truckHeight == 0 {
		truckHeight = def.truckHeight
	}
	if !mskbIsFinite(truckHeight) || truckHeight < 0.02 || truckHeight > 0.20 {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: truck-height must be finite and in [0.02, 0.20], got %v", opts.TruckHeight)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mskbDefaultSegments
	}
	if segments < mskbMinSegments || segments > mskbMaxSegments {
		return mskbNormalizedOpts{}, fmt.Errorf("gen mesh skateboard: segments must be in [%d, %d], got %d", mskbMinSegments, mskbMaxSegments, opts.Segments)
	}

	parseColor := func(label, raw, fallback string) ([3]float64, error) {
		c := strings.TrimSpace(raw)
		if c == "" {
			c = fallback
		}
		rgb, err := mskbParseHexRGBLinear(c)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	deckColor, err := parseColor("deck-color", opts.DeckColor, def.deckColor)
	if err != nil {
		return mskbNormalizedOpts{}, err
	}
	gripColor, err := parseColor("grip-color", opts.GripColor, def.gripColor)
	if err != nil {
		return mskbNormalizedOpts{}, err
	}
	truckColor, err := parseColor("truck-color", opts.TruckColor, def.truckColor)
	if err != nil {
		return mskbNormalizedOpts{}, err
	}
	wheelColor, err := parseColor("wheel-color", opts.WheelColor, def.wheelColor)
	if err != nil {
		return mskbNormalizedOpts{}, err
	}
	accentColor, err := parseColor("accent-color", opts.AccentColor, def.accentColor)
	if err != nil {
		return mskbNormalizedOpts{}, err
	}

	return mskbNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		thickness:   thickness,
		kickAngle:   kickAngle,
		wheelRadius: wheelRadius,
		truckHeight: truckHeight,
		segments:    segments,
		seed:        opts.Seed,
		deckColor:   deckColor,
		gripColor:   gripColor,
		truckColor:  truckColor,
		wheelColor:  wheelColor,
		accentColor: accentColor,
	}, nil
}

type mskbMaterials struct {
	deck   *mskbSubmesh
	grip   *mskbSubmesh
	trucks *mskbSubmesh
	wheels *mskbSubmesh
	accent *mskbSubmesh
}

// BuildMeshSkateboard constructs a deterministic procedural skateboard, longboard, retro cruiser,
// electric mountainboard, or futuristic hoverboard model.
func BuildMeshSkateboard(opts MeshSkateboardOptions) (*scenemodel.Built, MeshSkateboardReport, error) {
	cfg, err := mskbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSkateboardReport{}, err
	}

	meshes := &mskbMaterials{
		deck:   &mskbSubmesh{},
		grip:   &mskbSubmesh{},
		trucks: &mskbSubmesh{},
		wheels: &mskbSubmesh{},
		accent: &mskbSubmesh{},
	}
	rng := mskbNewRNG(cfg.seed)

	switch cfg.preset {
	case "street":
		mskbBuildStreet(cfg, rng, meshes)
	case "longboard":
		mskbBuildLongboard(cfg, rng, meshes)
	case "retro":
		mskbBuildRetro(cfg, rng, meshes)
	case "electric":
		mskbBuildElectric(cfg, rng, meshes)
	case "hoverboard":
		mskbBuildHoverboard(cfg, rng, meshes)
	}

	// Ground entire assembly cleanly at Y = 0.
	mskbGroundAll(meshes.deck, meshes.grip, meshes.trucks, meshes.wheels, meshes.accent)

	// Build preset-tuned PBR materials.
	deckRough, deckMetal := float32(0.42), float32(0.05)
	gripRough, gripMetal := float32(0.92), float32(0.00)
	truckRough, truckMetal := float32(0.28), float32(0.86)
	wheelRough, wheelMetal := float32(0.24), float32(0.05)
	accentRough, accentMetal := float32(0.35), float32(0.18)
	var wheelEmissive, accentEmissive math3d.Vec3

	switch cfg.preset {
	case "longboard":
		deckRough, deckMetal = 0.36, 0.04
		wheelRough, wheelMetal = 0.20, 0.04
	case "retro":
		deckRough, deckMetal = 0.34, 0.02
		gripRough, gripMetal = 0.48, 0.02
		truckRough, truckMetal = 0.22, 0.90
		wheelRough, wheelMetal = 0.22, 0.04
	case "electric":
		deckRough, deckMetal = 0.48, 0.14
		truckRough, truckMetal = 0.32, 0.82
		wheelRough, wheelMetal = 0.78, 0.02
		accentRough, accentMetal = 0.30, 0.45
	case "hoverboard":
		deckRough, deckMetal = 0.22, 0.28
		gripRough, gripMetal = 0.74, 0.05
		truckRough, truckMetal = 0.20, 0.92
		wheelRough, wheelMetal = 0.15, 0.10
		accentRough, accentMetal = 0.18, 0.15
		wheelEmissive = math3d.Vec3{
			X: float32(cfg.wheelColor[0] * 1.8),
			Y: float32(cfg.wheelColor[1] * 1.8),
			Z: float32(cfg.wheelColor[2] * 1.8),
		}
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 1.4),
			Y: float32(cfg.accentColor[1] * 1.4),
			Z: float32(cfg.accentColor[2] * 1.4),
		}
	}

	type matSpec struct {
		name string
		mesh *mskbSubmesh
		mat  scenemodel.Material
	}
	specs := []matSpec{
		{
			name: "skateboard_deck",
			mesh: meshes.deck,
			mat: scenemodel.Material{
				Name:      "skateboard_deck",
				BaseColor: mskbVec4(cfg.deckColor),
				Roughness: deckRough,
				Metallic:  deckMetal,
			},
		},
		{
			name: "skateboard_grip",
			mesh: meshes.grip,
			mat: scenemodel.Material{
				Name:      "skateboard_grip",
				BaseColor: mskbVec4(cfg.gripColor),
				Roughness: gripRough,
				Metallic:  gripMetal,
			},
		},
		{
			name: "skateboard_trucks",
			mesh: meshes.trucks,
			mat: scenemodel.Material{
				Name:      "skateboard_trucks",
				BaseColor: mskbVec4(cfg.truckColor),
				Roughness: truckRough,
				Metallic:  truckMetal,
			},
		},
		{
			name: "skateboard_wheels",
			mesh: meshes.wheels,
			mat: scenemodel.Material{
				Name:      "skateboard_wheels",
				BaseColor: mskbVec4(cfg.wheelColor),
				Roughness: wheelRough,
				Metallic:  wheelMetal,
				Emissive:  wheelEmissive,
			},
		},
		{
			name: "skateboard_accent",
			mesh: meshes.accent,
			mat: scenemodel.Material{
				Name:      "skateboard_accent",
				BaseColor: mskbVec4(cfg.accentColor),
				Roughness: accentRough,
				Metallic:  accentMetal,
				Emissive:  accentEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("skateboard")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSkateboardReport{}, fmt.Errorf("gen mesh skateboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"skateboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "skateboard",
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

	rep := MeshSkateboardReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Thickness:   cfg.thickness,
		KickAngle:   cfg.kickAngle,
		WheelRadius: cfg.wheelRadius,
		TruckHeight: cfg.truckHeight,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mskbCleanVec3(bMin),
		BoundsMax:   mskbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSkateboardGLB generates a procedural skateboard/hoverboard prop and writes it atomically to outPath.
func WriteMeshSkateboardGLB(outPath string, opts MeshSkateboardOptions) (MeshSkateboardReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSkateboardReport{}, errors.New("gen mesh skateboard: output path is required")
	}

	built, rep, err := BuildMeshSkateboard(opts)
	if err != nil {
		return MeshSkateboardReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSkateboardReport{}, fmt.Errorf("gen mesh skateboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSkateboardReport{}, fmt.Errorf("gen mesh skateboard: mkdir: %w", err)
	}
	if err := mskbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSkateboardReport{}, fmt.Errorf("gen mesh skateboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

func mskbBuildStreet(cfg mskbNormalizedOpts, rng *mskbRNG, m *mskbMaterials) {
	L := cfg.length
	W := cfg.width
	T := cfg.thickness
	wheelR := cfg.wheelRadius
	truckH := cfg.truckHeight
	kickRad := cfg.kickAngle * math.Pi / 180.0

	deckBaseY := wheelR + truckH
	concaveDepth := W * 0.042

	profile := mskbDeckProfile{
		length:    L,
		width:     W,
		thickness: T,
		baseY:     deckBaseY,
		nx:        mskbClampInt(cfg.segments*2, 24, 96),
		nz:        mskbClampInt(cfg.segments/2, 6, 20),
		halfWidth: func(u float64) float64 {
			// u in [-1, 1]; classic popsicle: parallel waist, rounded nose (+1) and tail (-1).
			au := math.Abs(u)
			if au <= 0.62 {
				// Subtle waist taper toward kicks.
				return (W * 0.5) * (1.0 - 0.02*(au/0.62)*(au/0.62))
			}
			t := (au - 0.62) / 0.38
			if t >= 1.0 {
				return W * 0.02
			}
			// Superellipse tip for authentic popsicle nose/tail.
			return (W * 0.5) * 0.98 * math.Pow(1.0-math.Pow(t, 2.2), 0.52)
		},
		centerY: func(u float64) float64 {
			// Subtle arch + symmetrical upturned nose & tail kicktails.
			au := math.Abs(u)
			y := deckBaseY
			if au > 0.56 {
				s := (au - 0.56) * (L * 0.5)
				// Smooth quadratic blend into kick slope.
				blend := math.Min(1.0, (au-0.56)/0.14)
				noseBoost := 1.0
				if u > 0 {
					noseBoost = 1.06
				}
				y += s * math.Tan(kickRad) * (0.45 + 0.55*blend) * noseBoost
			}
			return y
		},
		concave: func(u, v float64) float64 {
			// v in [-1, 1] across width; fade concave slightly near very tips.
			fade := 1.0 - 0.35*math.Pow(math.Abs(u), 4)
			return concaveDepth * fade * (v * v)
		},
	}

	mskbAddSculptedDeck(m.deck, m.grip, profile, true, 0.965)

	// Graphic underside accent strips (chevron / racing bands on underside).
	stripY := deckBaseY - T*0.5 - 0.0008
	mskbAddBox(m.accent, 0, stripY, 0, L*0.42, 0.0016, W*0.24, 0, 0)
	mskbAddBox(m.accent, L*0.18, stripY, 0, L*0.06, 0.0016, W*0.62, 0, 0)
	mskbAddBox(m.accent, -L*0.18, stripY, 0, L*0.06, 0.0016, W*0.62, 0, 0)

	// Twin street T-hanger trucks & 4 urethane wheels.
	truckOffset := L * 0.285
	hangerWidth := W * 0.92
	wheelWidth := wheelR * 1.28

	for _, dir := range []float64{-1, 1} {
		tx := dir * truckOffset
		mskbAddStandardTruck(m, tx, deckBaseY-T*0.5, wheelR, truckH, hangerWidth, dir, false, cfg.segments, rng)
		mskbAddDeckBolts(m.trucks, tx, deckBaseY+T*0.5+0.0012, 0.054, 0.042, rng)

		for _, side := range []float64{-1, 1} {
			zIn := side * (hangerWidth*0.5 - wheelWidth*0.35)
			zOut := zIn + side*wheelWidth
			z0, z1 := math.Min(zIn, zOut), math.Max(zIn, zOut)
			phase := rng.Float64() * 2 * math.Pi
			mskbAddUrethaneWheel(m.wheels, m.accent, m.trucks, tx, wheelR, z0, z1, wheelR, cfg.segments, phase)
		}
	}
}

func mskbBuildLongboard(cfg mskbNormalizedOpts, rng *mskbRNG, m *mskbMaterials) {
	L := cfg.length
	W := cfg.width
	T := cfg.thickness
	wheelR := cfg.wheelRadius
	truckH := cfg.truckHeight
	kickRad := cfg.kickAngle * math.Pi / 180.0

	// Drop-through deck sits slightly lower relative to axle than top-mount.
	deckBaseY := wheelR + truckH*0.82
	concaveDepth := W * 0.036

	profile := mskbDeckProfile{
		length:    L,
		width:     W,
		thickness: T,
		baseY:     deckBaseY,
		nx:        mskbClampInt(cfg.segments*2, 28, 96),
		nz:        mskbClampInt(cfg.segments/2, 6, 20),
		halfWidth: func(u float64) float64 {
			// Pintail/drop-through silhouette: widest forward of center, wheel-well necking near trucks, tapered tail.
			if u >= 0.99 || u <= -0.99 {
				return W * 0.015
			}
			// Base teardrop envelope.
			t := (u + 1.0) * 0.5 // 0 at tail (-1), 1 at nose (+1)
			env := math.Sin(math.Pow(t, 0.78) * math.Pi)
			hw := (W * 0.5) * math.Pow(math.Max(env, 0.01), 0.58)
			// Subtle wheel-well cutouts around u = ±0.70.
			wellFront := math.Exp(-math.Pow((u-0.70)/0.11, 2))
			wellRear := math.Exp(-math.Pow((u+0.70)/0.11, 2))
			hw *= 1.0 - 0.22*(wellFront+wellRear)
			return math.Max(hw, W*0.03)
		},
		centerY: func(u float64) float64 {
			// Gentle downhill camber arch in middle + subtle tail kick.
			y := deckBaseY + 0.008*math.Cos(u*math.Pi*0.5)
			if u < -0.74 {
				s := (-u - 0.74) * (L * 0.5)
				y += s * math.Tan(kickRad)
			}
			return y
		},
		concave: func(u, v float64) float64 {
			fade := math.Max(0, 1.0-math.Pow(u, 2))
			return concaveDepth * fade * (v * v)
		},
	}

	mskbAddSculptedDeck(m.deck, m.grip, profile, true, 0.94)

	// Center racing stripe accent along top & bottom.
	mskbAddBox(m.accent, 0, deckBaseY+T*0.5+0.0085, 0, L*0.64, 0.0014, W*0.075, 0, 0)
	mskbAddBox(m.accent, 0, deckBaseY-T*0.5+0.006, 0, L*0.60, 0.0016, W*0.18, 0, 0)

	// Wide Reverse-Kingpin (RKP) trucks & oversized soft cruiser wheels.
	truckOffset := L * 0.355
	hangerWidth := W * 1.08
	wheelWidth := wheelR * 1.48

	for _, dir := range []float64{-1, 1} {
		tx := dir * truckOffset
		// Drop-through top mounting collar plate visible on upper deck.
		mskbAddBox(m.trucks, tx, deckBaseY+T*0.5+0.0035, 0, 0.068, 0.004, 0.052, 0, 0)
		mskbAddDeckBolts(m.trucks, tx, deckBaseY+T*0.5+0.0065, 0.056, 0.042, rng)
		mskbAddStandardTruck(m, tx, deckBaseY-T*0.5, wheelR, truckH*0.82, hangerWidth, dir, true, cfg.segments, rng)

		for _, side := range []float64{-1, 1} {
			zIn := side * (hangerWidth*0.5 - wheelWidth*0.28)
			zOut := zIn + side*wheelWidth
			z0, z1 := math.Min(zIn, zOut), math.Max(zIn, zOut)
			phase := rng.Float64() * 2 * math.Pi
			mskbAddUrethaneWheel(m.wheels, m.accent, m.trucks, tx, wheelR, z0, z1, wheelR, cfg.segments, phase)
		}
	}
}

func mskbBuildRetro(cfg mskbNormalizedOpts, rng *mskbRNG, m *mskbMaterials) {
	L := cfg.length
	W := cfg.width
	T := cfg.thickness
	wheelR := cfg.wheelRadius
	truckH := cfg.truckHeight
	kickRad := cfg.kickAngle * math.Pi / 180.0

	deckBaseY := wheelR + truckH

	profile := mskbDeckProfile{
		length:    L,
		width:     W,
		thickness: T,
		baseY:     deckBaseY,
		nx:        mskbClampInt(cfg.segments*2, 24, 96),
		nz:        mskbClampInt(cfg.segments/2, 6, 18),
		halfWidth: func(u float64) float64 {
			// 1970s penny/cruiser: rounded narrow nose (+1), widest at +0.2, squared fish-tail (-1).
			if u > 0.20 {
				t := (u - 0.20) / 0.80
				if t >= 1.0 {
					return W * 0.02
				}
				return (W * 0.5) * math.Pow(1.0-math.Pow(t, 2.0), 0.52)
			}
			// Taper gently toward squared kicktail.
			t := (0.20 - u) / 1.20
			hw := (W * 0.5) * (1.0 - 0.30*t*t)
			if u < -0.92 {
				endT := (-u - 0.92) / 0.08
				hw *= 1.0 - 0.18*endT*endT
			}
			return math.Max(hw, W*0.04)
		},
		centerY: func(u float64) float64 {
			// Flat nose, single upturned kicktail at -X.
			y := deckBaseY
			if u < -0.52 {
				s := (-u - 0.52) * (L * 0.5)
				blend := math.Min(1.0, (-u-0.52)/0.16)
				y += s * math.Tan(kickRad) * (0.45 + 0.55*blend)
			}
			return y
		},
		concave: func(u, v float64) float64 {
			// Subtle molded rim lip on retro penny deck.
			return W * 0.015 * (v * v)
		},
	}

	// Build molded deck without flat sandpaper grip; add raised waffle-grid ribs instead.
	mskbAddSculptedDeck(m.deck, m.grip, profile, false, 1.0)

	// Molded waffle-textured top traction ribs (criss-cross diamond pattern).
	ribsX := 11
	ribsZ := 5
	for i := 0; i < ribsX; i++ {
		u := -0.62 + 1.32*float64(i)/float64(ribsX-1)
		x := u * L * 0.5
		hw := profile.halfWidth(u) * 0.82
		y := profile.centerY(u) + T*0.5 + 0.0014
		mskbAddBox(m.grip, x, y, 0, 0.006, 0.0024, hw*2.0, 0, 0)
	}
	for j := 0; j < ribsZ; j++ {
		v := -0.70 + 1.40*float64(j)/float64(ribsZ-1)
		z := v * W * 0.38
		y := deckBaseY + T*0.5 + 0.0014 + W*0.015*v*v
		mskbAddBox(m.grip, L*0.04, y, z, L*0.56, 0.0024, 0.0055, 0, 0)
	}

	// Molded underside structural reinforcement ribs & retro tail skid bumper.
	mskbAddBox(m.deck, 0.02*L, deckBaseY-T*0.5-0.003, 0, L*0.54, 0.006, 0.010, 0, 0)
	tailU := -0.88
	tailY := profile.centerY(tailU) - T*0.5 - 0.003
	mskbAddBox(m.accent, tailU*L*0.5, tailY, 0, 0.026, 0.007, profile.halfWidth(tailU)*1.3, 0, -kickRad*0.85)

	// Compact narrow cruiser trucks & soft cruiser wheels.
	truckFrontX := L * 0.27
	truckRearX := -L * 0.24
	hangerWidth := W * 0.86
	wheelWidth := wheelR * 1.42

	for _, tSpec := range []struct {
		x   float64
		dir float64
	}{
		{truckRearX, -1},
		{truckFrontX, 1},
	} {
		mskbAddStandardTruck(m, tSpec.x, deckBaseY-T*0.5, wheelR, truckH, hangerWidth, tSpec.dir, false, cfg.segments, rng)
		mskbAddDeckBolts(m.trucks, tSpec.x, deckBaseY+T*0.5+0.0022, 0.046, 0.036, rng)

		for _, side := range []float64{-1, 1} {
			zIn := side * (hangerWidth*0.5 - wheelWidth*0.30)
			zOut := zIn + side*wheelWidth
			z0, z1 := math.Min(zIn, zOut), math.Max(zIn, zOut)
			phase := rng.Float64() * 2 * math.Pi
			mskbAddUrethaneWheel(m.wheels, m.accent, m.trucks, tSpec.x, wheelR, z0, z1, wheelR, cfg.segments, phase)
		}
	}
}

func mskbBuildElectric(cfg mskbNormalizedOpts, rng *mskbRNG, m *mskbMaterials) {
	L := cfg.length
	W := cfg.width
	T := cfg.thickness
	wheelR := cfg.wheelRadius
	truckH := cfg.truckHeight
	kickRad := cfg.kickAngle * math.Pi / 180.0

	deckBaseY := wheelR + truckH
	concaveDepth := W * 0.040

	profile := mskbDeckProfile{
		length:    L,
		width:     W,
		thickness: T,
		baseY:     deckBaseY,
		nx:        mskbClampInt(cfg.segments*2, 28, 96),
		nz:        mskbClampInt(cfg.segments/2, 6, 20),
		halfWidth: func(u float64) float64 {
			// Mountainboard deck: wide flared standing platform, narrowed tips for giant off-road wheel clearance.
			au := math.Abs(u)
			if au <= 0.56 {
				return (W * 0.5) * (1.0 - 0.05*math.Pow(au/0.56, 2))
			}
			t := (au - 0.56) / 0.44
			if t >= 1.0 {
				return W * 0.16
			}
			return (W * 0.5) * (0.95 - 0.58*math.Pow(t, 1.35))
		},
		centerY: func(u float64) float64 {
			au := math.Abs(u)
			y := deckBaseY
			if au > 0.62 {
				s := (au - 0.62) * (L * 0.5)
				y += s * math.Tan(kickRad)
			}
			return y
		},
		concave: func(u, v float64) float64 {
			fade := 1.0 - 0.5*math.Pow(math.Abs(u), 3)
			return concaveDepth * fade * (v * v)
		},
	}

	mskbAddSculptedDeck(m.deck, m.grip, profile, true, 0.94)

	// Under-deck rugged battery & ESC enclosure with cooling fins and LED status accent bars.
	battL := L * 0.52
	battW := W * 0.72
	battH := math.Min(truckH*0.58, 0.052)
	battY := deckBaseY - T*0.5 - battH*0.5
	mskbAddBox(m.deck, 0.02*L, battY, 0, battL, battH, battW, 0, 0)
	// Lower skid bevel plate on battery box.
	mskbAddBox(m.trucks, 0.02*L, battY-battH*0.5-0.002, 0, battL*0.92, 0.004, battW*0.86, 0, 0)
	// Side accent status strips & charge port bezel.
	for _, side := range []float64{-1, 1} {
		mskbAddBox(m.accent, 0.02*L, battY, side*(battW*0.5+0.002), battL*0.76, battH*0.24, 0.004, 0, 0)
	}
	// Rear ESC heat-sink cooling fins.
	for i := 0; i < 6; i++ {
		fz := -battW*0.36 + battW*0.72*float64(i)/5.0
		mskbAddBox(m.trucks, -battL*0.40, battY-battH*0.5-0.005, fz, battL*0.24, 0.006, 0.005, 0, 0)
	}

	// Heavy-duty wide AT channel trucks & chunky pneumatic off-road wheels.
	truckOffset := L * 0.375
	hangerWidth := W * 1.24
	tireWidth := wheelR * 0.78

	for _, dir := range []float64{-1, 1} {
		tx := dir * truckOffset
		tipY := profile.centerY(dir * 0.75)
		mskbAddChannelTruck(m, tx, tipY-T*0.5, wheelR, hangerWidth, dir, cfg.segments, rng)
		mskbAddDeckBolts(m.trucks, tx, tipY+T*0.5+0.002, 0.062, 0.048, rng)

		for _, side := range []float64{-1, 1} {
			zIn := side * (hangerWidth*0.5 - tireWidth*0.18)
			zOut := zIn + side*tireWidth
			z0, z1 := math.Min(zIn, zOut), math.Max(zIn, zOut)
			phase := rng.Float64() * 2 * math.Pi
			mskbAddOffroadWheel(m.wheels, m.trucks, m.accent, tx, wheelR, z0, z1, wheelR, cfg.segments, phase)
		}
	}

	// Twin rear belt-drive brushless hub motors & drive belts behind rear truck (-X).
	rearX := -truckOffset
	motorR := wheelR * 0.42
	motorLen := W * 0.34
	motorX := rearX - wheelR*0.62
	motorY := wheelR + wheelR*0.18
	for _, side := range []float64{-1, 1} {
		z0 := side * (W * 0.08)
		z1 := side * (W*0.08 + motorLen)
		za, zb := math.Min(z0, z1), math.Max(z0, z1)
		// Brushless motor can.
		mskbAddCylinderZ(m.trucks, motorX, motorY, za, zb, motorR, motorR, cfg.segments, true, true, 0)
		// Accent motor end-cap ring.
		mskbAddCylinderZ(m.accent, motorX, motorY, za-0.003, zb+0.003, motorR*0.72, motorR*0.72, cfg.segments, true, true, 0)
		// Motor mount arm connecting rear hanger to motor.
		mskbAddBox(m.trucks, (rearX+motorX)*0.5, (wheelR+motorY)*0.5, side*(W*0.22), math.Abs(rearX-motorX)+motorR*0.6, motorR*0.55, 0.014, 0, -0.25)
		// Belt guard / drive belt connecting motor pulley to rear wheel pulley.
		beltZ := side * (hangerWidth*0.5 - tireWidth*0.26)
		mskbAddBox(m.accent, (rearX+motorX)*0.5, (wheelR+motorY)*0.5, beltZ, math.Abs(rearX-motorX)+wheelR*0.4, motorR*0.95, 0.012, 0, -0.22)
	}
}

func mskbBuildHoverboard(cfg mskbNormalizedOpts, rng *mskbRNG, m *mskbMaterials) {
	L := cfg.length
	W := cfg.width
	T := cfg.thickness
	podH := cfg.truckHeight
	kickRad := cfg.kickAngle * math.Pi / 180.0

	deckBaseY := podH + T*0.5

	profile := mskbDeckProfile{
		length:    L,
		width:     W,
		thickness: T,
		baseY:     deckBaseY,
		nx:        mskbClampInt(cfg.segments*2, 28, 96),
		nz:        mskbClampInt(cfg.segments/2, 6, 20),
		halfWidth: func(u float64) float64 {
			// Sculpted aerodynamic hoverboard: wide rounded nose, slight center waist, flared tail wing.
			au := math.Abs(u)
			if au >= 0.995 {
				return W * 0.02
			}
			// Waist pinch at center, wider pods at ±0.55.
			waist := 1.0 - 0.10*math.Exp(-math.Pow(u/0.32, 2))
			if au <= 0.62 {
				return (W * 0.5) * waist
			}
			t := (au - 0.62) / 0.38
			return (W * 0.5) * waist * math.Pow(math.Max(0.001, 1.0-math.Pow(t, 2.3)), 0.48)
		},
		centerY: func(u float64) float64 {
			au := math.Abs(u)
			y := deckBaseY
			if au > 0.60 {
				s := (au - 0.60) * (L * 0.5)
				blend := math.Min(1.0, (au-0.60)/0.18)
				y += s * math.Tan(kickRad) * (0.4 + 0.6*blend)
			}
			return y
		},
		concave: func(u, v float64) float64 {
			// Subtle aerodynamic crown (slightly convex center, beveled sides).
			return -T * 0.14 * (v * v)
		},
	}

	// Build sculpted hull body (no flat sandpaper grip sheet).
	mskbAddSculptedDeck(m.deck, m.grip, profile, false, 1.0)

	// Sculpted futuristic footpads on top (front & rear) with heel-lock ridges.
	for _, dir := range []float64{-1, 1} {
		fx := dir * L * 0.24
		fy := deckBaseY + T*0.5 + 0.003
		mskbAddBox(m.grip, fx, fy, 0, L*0.26, 0.006, W*0.72, 0, 0)
		// Raised neon chevron / foot-strap accent across pad.
		mskbAddBox(m.accent, fx+dir*L*0.04, fy+0.004, 0, L*0.04, 0.004, W*0.66, 0, 0)
		mskbAddBox(m.trucks, fx-dir*L*0.09, fy+0.005, 0, L*0.03, 0.007, W*0.58, 0, 0)
	}

	// Glowing neon edge trim strips running along both side rails.
	trimSegs := 16
	for _, side := range []float64{-1, 1} {
		for i := 0; i < trimSegs; i++ {
			u0 := -0.78 + 1.56*float64(i)/float64(trimSegs)
			u1 := -0.78 + 1.56*float64(i+1)/float64(trimSegs)
			um := 0.5 * (u0 + u1)
			x := um * L * 0.5
			segL := (u1 - u0) * L * 0.5 * 1.04
			z := side * (profile.halfWidth(um) + 0.0025)
			y := profile.centerY(um)
			mskbAddBox(m.accent, x, y, z, segL, T*0.36, 0.005, 0, 0)
		}
	}

	// Underside dual anti-grav repulsor thruster pods (replacing wheels & trucks).
	podOffset := L * 0.275
	podOuterR := math.Min(W*0.40, L*0.13)
	finPhase := rng.Float64() * 2 * math.Pi

	for _, dir := range []float64{-1, 1} {
		px := dir * podOffset
		topY := deckBaseY - T*0.45
		botY := 0.0

		// Metallic tapered thruster housing shroud.
		mskbAddCylinderY(m.trucks, px, 0, botY+podH*0.22, topY, podOuterR*0.86, podOuterR, cfg.segments, true, true, finPhase)
		// Lower metallic emitter lip ring.
		mskbAddCylinderY(m.trucks, px, 0, botY+podH*0.06, botY+podH*0.24, podOuterR*0.76, podOuterR*0.88, cfg.segments, false, true, finPhase)
		// Glowing cyan emissive repulsor emitter core (sits at bottom of pod, grounded at Y = 0).
		mskbAddCylinderY(m.wheels, px, 0, botY, botY+podH*0.16, podOuterR*0.66, podOuterR*0.72, cfg.segments, true, true, finPhase)
		// Secondary outer glowing neon halo ring.
		mskbAddCylinderY(m.accent, px, 0, botY+podH*0.24, botY+podH*0.34, podOuterR*0.92, podOuterR*0.92, cfg.segments, false, false, finPhase)

		// Radial intake cooling fins around each repulsor pod.
		numFins := 6
		for f := 0; f < numFins; f++ {
			ang := finPhase + 2*math.Pi*float64(f)/float64(numFins)
			fx := px + math.Cos(ang)*podOuterR*0.92
			fz := math.Sin(ang) * podOuterR * 0.92
			mskbAddBox(m.trucks, fx, botY+podH*0.58, fz, podOuterR*0.24, podH*0.42, 0.008, -ang, 0)
		}
	}

	// Underside central energy conduit rails linking front & rear repulsor pods.
	conduitY := deckBaseY - T*0.5 - podH*0.28
	mskbAddBox(m.trucks, 0, conduitY, 0, podOffset*1.75, podH*0.22, W*0.26, 0, 0)
	mskbAddBox(m.wheels, 0, conduitY-podH*0.12, 0, podOffset*1.55, podH*0.08, W*0.10, 0, 0)

	// Rear micro-thruster stabilizer nozzles at tail (-X).
	tailX := -L * 0.45
	tailY := profile.centerY(-0.90) - T*0.25
	for _, side := range []float64{-1, 1} {
		nz := side * W * 0.20
		mskbAddCylinderX(m.trucks, tailX-0.025, tailX+0.02, tailY, nz, 0.015, 0.019, cfg.segments, true, true, 0)
		mskbAddCylinderX(m.wheels, tailX-0.028, tailX-0.020, tailY, nz, 0.011, 0.012, cfg.segments, true, true, 0)
	}
}

// --- Truck & wheel assembly helpers ---

func mskbAddStandardTruck(m *mskbMaterials, tx, mountY, axleY, truckH, hangerW, dir float64, rkp bool, segs int, rng *mskbRNG) {
	// Rectangular cast-aluminum baseplate.
	bpLen := 0.068
	bpW := 0.052
	bpH := 0.008
	mskbAddBox(m.trucks, tx, mountY-bpH*0.5, 0, bpLen, bpH, bpW, 0, 0)

	// Pivot cup boss on outer side (standard) or inner side (RKP).
	pivotDir := dir
	if rkp {
		pivotDir = -dir
	}
	pivotX := tx + pivotDir*bpLen*0.32
	kingpinX := tx - pivotDir*bpLen*0.14
	midY := 0.5 * (mountY - bpH + axleY)

	// Angled pivot boss & riser neck.
	mskbAddCylinderY(m.trucks, pivotX, 0, axleY+truckH*0.22, mountY-bpH, 0.010, 0.013, segs/2+4, true, true, 0)
	mskbAddBox(m.trucks, (pivotX+tx)*0.5, midY, 0, 0.022, truckH*0.55, 0.018, 0, pivotDir*0.28)

	// Kingpin shaft & dual urethane bushings (accent color) with metallic washers.
	kpBot := axleY - 0.008
	kpTop := mountY - bpH
	mskbAddCylinderY(m.trucks, kingpinX, 0, kpBot, kpTop, 0.0045, 0.0045, 10, true, true, rng.Float64()*math.Pi)
	// Top & bottom bushings.
	bushH := math.Max(0.008, (kpTop-axleY)*0.26)
	mskbAddCylinderY(m.accent, kingpinX, 0, axleY+0.005, axleY+0.005+bushH, 0.0115, 0.0125, segs/2+4, true, true, 0)
	mskbAddCylinderY(m.accent, kingpinX, 0, axleY-0.005-bushH*0.85, axleY-0.005, 0.010, 0.0115, segs/2+4, true, true, 0)
	// Kingpin nut & washer.
	mskbAddCylinderY(m.trucks, kingpinX, 0, kpBot-0.003, kpBot+0.003, 0.008, 0.008, 6, true, true, rng.Float64()*math.Pi)

	// Sculpted T-hanger beam & central yoke along Z.
	hangerR := 0.011
	if rkp {
		hangerR = 0.013
	}
	mskbAddCylinderZ(m.trucks, tx, axleY, -hangerW*0.42, hangerW*0.42, hangerR, hangerR, segs/2+4, true, true, 0)
	mskbAddBox(m.trucks, (tx+kingpinX)*0.5, axleY+0.004, 0, 0.026, 0.018, 0.028, 0, 0)

	// Steel axle rod extending through hanger to wheels + end locknuts.
	axleHalf := hangerW*0.5 + 0.024
	mskbAddCylinderZ(m.trucks, tx, axleY, -axleHalf, axleHalf, 0.0045, 0.0045, 10, true, true, 0)
}

func mskbAddChannelTruck(m *mskbMaterials, tx, mountY, axleY, hangerW, dir float64, segs int, rng *mskbRNG) {
	// Wide CNC mountainboard baseplate.
	mskbAddBox(m.trucks, tx, mountY-0.006, 0, 0.085, 0.012, 0.092, 0, 0)
	// Heavy-duty hanger beam.
	mskbAddCylinderZ(m.trucks, tx, axleY, -hangerW*0.46, hangerW*0.46, 0.015, 0.015, segs/2+4, true, true, 0)
	mskbAddBox(m.trucks, tx, 0.5*(mountY+axleY), 0, 0.036, math.Abs(mountY-axleY)*0.85, 0.044, 0, 0)

	// Dual side shock springs / elastomer dampers in accent color.
	for _, side := range []float64{-1, 1} {
		sz := side * 0.034
		mskbAddCylinderY(m.accent, tx, sz, axleY+0.012, mountY-0.010, 0.011, 0.011, segs/2+4, true, true, rng.Float64()*math.Pi)
		mskbAddCylinderY(m.trucks, tx, sz, axleY+0.008, mountY-0.006, 0.005, 0.005, 8, true, true, 0)
	}

	// Heavy axle shaft.
	axleHalf := hangerW*0.5 + 0.026
	mskbAddCylinderZ(m.trucks, tx, axleY, -axleHalf, axleHalf, 0.0065, 0.0065, 12, true, true, 0)
}

func mskbAddDeckBolts(m *mskbSubmesh, tx, topY, dx, dz float64, rng *mskbRNG) {
	for _, sx := range []float64{-0.5, 0.5} {
		for _, sz := range []float64{-0.5, 0.5} {
			bx := tx + sx*dx
			bz := sz * dz
			mskbAddCylinderY(m, bx, bz, topY-0.001, topY+0.0018, 0.0038, 0.0034, 6, false, true, rng.Float64()*math.Pi)
		}
	}
}

func mskbAddUrethaneWheel(wheelMesh, accentMesh, metalMesh *mskbSubmesh, cx, cy, z0, z1, r float64, segs int, phase float64) {
	w := z1 - z0
	zm := 0.5 * (z0 + z1)
	// Multi-ring revolved profile with rounded contact lips and recessed bearing pocket.
	type ring struct {
		z float64
		r float64
	}
	rings := []ring{
		{z0 + w*0.04, r * 0.42},
		{z0, r * 0.78},
		{z0 + w*0.14, r * 0.96},
		{z0 + w*0.26, r},
		{z1 - w*0.26, r},
		{z1 - w*0.14, r * 0.96},
		{z1, r * 0.78},
		{z1 - w*0.04, r * 0.42},
	}

	// Revolve rings around Z axis.
	nRings := len(rings)
	startIdx := uint32(len(wheelMesh.positions))
	for ri, rg := range rings {
		vCoord := float64(ri) / float64(nRings-1)
		// Approximate outward radial/axial profile normal.
		var dz, dr float64
		if ri == 0 {
			dz = rings[1].z - rings[0].z
			dr = rings[1].r - rings[0].r
		} else if ri == nRings-1 {
			dz = rings[nRings-1].z - rings[nRings-2].z
			dr = rings[nRings-1].r - rings[nRings-2].r
		} else {
			dz = rings[ri+1].z - rings[ri-1].z
			dr = rings[ri+1].r - rings[ri-1].r
		}
		// Tangent is (dr radial, dz axial); outward normal is (dz radial, -dr axial).
		nr, nz := dz, -dr
		nl := math.Hypot(nr, nz)
		if nl < 1e-12 {
			nr, nz = 1, 0
		} else {
			nr /= nl
			nz /= nl
		}
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := phase + 2*math.Pi*uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + rg.r*ca
			py := cy + rg.r*sa
			nx := nr * ca
			ny := nr * sa
			wheelMesh.AddVertex(px, py, rg.z, nx, ny, nz, uCoord, vCoord)
		}
	}
	stride := uint32(segs + 1)
	for ri := 0; ri < nRings-1; ri++ {
		for s := 0; s < segs; s++ {
			a := startIdx + uint32(ri)*stride + uint32(s)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			wheelMesh.AddTri(a, b, c)
			wheelMesh.AddTri(a, c, d)
		}
	}

	// Inner bearing shield (accent) & outer axle locknut (metal).
	mskbAddCylinderZ(accentMesh, cx, cy, z0+w*0.02, z1-w*0.02, r*0.44, r*0.44, segs/2+4, true, true, phase)
	mskbAddCylinderZ(metalMesh, cx, cy, z0-0.002, z1+0.002, r*0.22, r*0.22, 6, true, true, phase)
	_ = zm
}

func mskbAddOffroadWheel(tireMesh, rimMesh, accentMesh *mskbSubmesh, cx, cy, z0, z1, r float64, segs int, phase float64) {
	// Main rounded pneumatic tire body.
	mskbAddUrethaneWheel(tireMesh, rimMesh, accentMesh, cx, cy, z0, z1, r*0.94, segs, phase)

	// Metallic hub rim & accent center ring.
	w := z1 - z0
	mskbAddCylinderZ(rimMesh, cx, cy, z0+w*0.08, z1-w*0.08, r*0.56, r*0.56, segs, true, true, phase)
	mskbAddCylinderZ(accentMesh, cx, cy, z0+w*0.05, z1-w*0.05, r*0.32, r*0.32, segs/2+4, true, true, phase)

	// Chunky knobby off-road tread lugs around the circumference.
	numLugs := mskbClampInt(segs, 12, 24)
	lugH := r * 0.085
	lugLen := (2 * math.Pi * r / float64(numLugs)) * 0.48
	lugW := w * 0.34
	zm := 0.5 * (z0 + z1)
	for i := 0; i < numLugs; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(numLugs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		lx := cx + (r-lugH*0.5)*ca
		ly := cy + (r-lugH*0.5)*sa
		// Alternating left/right staggered tread blocks.
		zOff := lugW * 0.55
		if i%2 == 1 {
			zOff = -zOff
		}
		mskbAddBox(tireMesh, lx, ly, zm+zOff, lugH, lugLen, lugW, 0, ang)
	}
}

// --- Parametric sculpted deck builder ---

type mskbDeckProfile struct {
	length    float64
	width     float64
	thickness float64
	baseY     float64
	nx        int
	nz        int
	halfWidth func(u float64) float64
	centerY   func(u float64) float64
	concave   func(u, v float64) float64
}

func mskbAddSculptedDeck(deckMesh, gripMesh *mskbSubmesh, p mskbDeckProfile, addGripSheet bool, gripScale float64) {
	nx := p.nx
	nz := p.nz
	halfL := p.length * 0.5
	halfT := p.thickness * 0.5

	type pt struct{ x, y, z float64 }
	top := make([][]pt, nx+1)
	bot := make([][]pt, nx+1)

	for i := 0; i <= nx; i++ {
		u := -1.0 + 2.0*float64(i)/float64(nx)
		x := u * halfL
		hw := p.halfWidth(u)
		cy := p.centerY(u)
		top[i] = make([]pt, nz+1)
		bot[i] = make([]pt, nz+1)
		for j := 0; j <= nz; j++ {
			v := -1.0 + 2.0*float64(j)/float64(nz)
			z := v * hw
			yMid := cy + p.concave(u, v)
			top[i][j] = pt{x, yMid + halfT, z}
			bot[i][j] = pt{x, yMid - halfT, z}
		}
	}

	// Helper to emit a grid surface (either top facing +Y or bottom facing -Y).
	emitGrid := func(target *mskbSubmesh, grid [][]pt, flipNormal bool, yOffset, zScale float64) {
		start := uint32(len(target.positions))
		for i := 0; i <= nx; i++ {
			uTex := float64(i) / float64(nx)
			for j := 0; j <= nz; j++ {
				vTex := float64(j) / float64(nz)
				// Finite difference tangents for smooth normal.
				i0, i1 := mskbClampInt(i-1, 0, nx), mskbClampInt(i+1, 0, nx)
				j0, j1 := mskbClampInt(j-1, 0, nz), mskbClampInt(j+1, 0, nz)
				dxX := grid[i1][j].x - grid[i0][j].x
				dxY := grid[i1][j].y - grid[i0][j].y
				dxZ := (grid[i1][j].z - grid[i0][j].z) * zScale
				dzX := grid[i][j1].x - grid[i][j0].x
				dzY := grid[i][j1].y - grid[i][j0].y
				dzZ := (grid[i][j1].z - grid[i][j0].z) * zScale
				// Cross(d/dz, d/dx) points toward +Y.
				nxv := dzY*dxZ - dzZ*dxY
				nyv := dzZ*dxX - dzX*dxZ
				nzv := dzX*dxY - dzY*dxX
				if flipNormal {
					nxv, nyv, nzv = -nxv, -nyv, -nzv
				}
				if nxv*nxv+nyv*nyv+nzv*nzv < 1e-12 {
					if flipNormal {
						nxv, nyv, nzv = 0, -1, 0
					} else {
						nxv, nyv, nzv = 0, 1, 0
					}
				}
				q := grid[i][j]
				target.AddVertex(q.x, q.y+yOffset, q.z*zScale, nxv, nyv, nzv, uTex, vTex)
			}
		}
		stride := uint32(nz + 1)
		for i := 0; i < nx; i++ {
			for j := 0; j < nz; j++ {
				a := start + uint32(i)*stride + uint32(j)
				b := a + stride
				c := b + 1
				d := a + 1
				if flipNormal {
					target.AddTri(a, b, c)
					target.AddTri(a, c, d)
				} else {
					target.AddTri(a, c, b)
					target.AddTri(a, d, c)
				}
			}
		}
	}

	// Emit deck top and underside.
	emitGrid(deckMesh, top, false, 0, 1.0)
	emitGrid(deckMesh, bot, true, 0, 1.0)

	// Emit side-edge ply strips along both edges (j=0 and j=nz) and nose/tail caps (i=0 and i=nx).
	emitSideStrip := func(aTop, bTop, bBot, aBot pt, outSign float64) {
		// Edge normal from cross product.
		e1x, e1y, e1z := bTop.x-aTop.x, bTop.y-aTop.y, bTop.z-aTop.z
		e2x, e2y, e2z := aBot.x-aTop.x, aBot.y-aTop.y, aBot.z-aTop.z
		nxv := (e1y*e2z - e1z*e2y) * outSign
		nyv := (e1z*e2x - e1x*e2z) * outSign
		nzv := (e1x*e2y - e1y*e2x) * outSign
		i0 := deckMesh.AddVertex(aTop.x, aTop.y, aTop.z, nxv, nyv, nzv, 0, 1)
		i1 := deckMesh.AddVertex(bTop.x, bTop.y, bTop.z, nxv, nyv, nzv, 1, 1)
		i2 := deckMesh.AddVertex(bBot.x, bBot.y, bBot.z, nxv, nyv, nzv, 1, 0)
		i3 := deckMesh.AddVertex(aBot.x, aBot.y, aBot.z, nxv, nyv, nzv, 0, 0)
		if outSign > 0 {
			deckMesh.AddTri(i0, i1, i2)
			deckMesh.AddTri(i0, i2, i3)
		} else {
			deckMesh.AddTri(i0, i2, i1)
			deckMesh.AddTri(i0, i3, i2)
		}
	}

	for i := 0; i < nx; i++ {
		// -Z edge (outward -Z).
		emitSideStrip(top[i][0], top[i+1][0], bot[i+1][0], bot[i][0], -1)
		// +Z edge (outward +Z).
		emitSideStrip(top[i][nz], top[i+1][nz], bot[i+1][nz], bot[i][nz], 1)
	}
	for j := 0; j < nz; j++ {
		// Tail end i=0 (outward -X).
		emitSideStrip(top[0][j], top[0][j+1], bot[0][j+1], bot[0][j], 1)
		// Nose end i=nx (outward +X).
		emitSideStrip(top[nx][j], top[nx][j+1], bot[nx][j+1], bot[nx][j], -1)
	}

	// Optional conforming griptape sheet slightly raised above deck top.
	if addGripSheet {
		emitGrid(gripMesh, top, false, 0.0012, gripScale)
	}
}

// --- Primitive mesh helpers ---

type mskbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mskbSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mskbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mskbSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mskbAddBox(m *mskbSubmesh, cx, cy, cz, sx, sy, sz, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyR, syR := math.Cos(rotY), math.Sin(rotY)
	czR, szR := math.Cos(rotZ), math.Sin(rotZ)

	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		// Rotate Z then Y.
		x1 := lx*czR - ly*szR
		y1 := lx*szR + ly*czR
		z1 := lz
		x2 := x1*cyR + z1*syR
		y2 := y1
		z2 := -x1*syR + z1*cyR
		return cx + x2, cy + y2, cz + z2
	}
	xfN := func(nx, ny, nz float64) (float64, float64, float64) {
		x1 := nx*czR - ny*szR
		y1 := nx*szR + ny*czR
		z1 := nz
		x2 := x1*cyR + z1*syR
		y2 := y1
		z2 := -x1*syR + z1*cyR
		return x2, y2, z2
	}

	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []face{
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := xfN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for k := 0; k < 4; k++ {
			px, py, pz := xf(f.v[k][0], f.v[k][1], f.v[k][2])
			idx[k] = m.AddVertex(px, py, pz, nx, ny, nz, uvs[k][0], uvs[k][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}
}

func mskbAddCylinderY(m *mskbSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, cap0, cap1 bool, phase float64) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r1 - r0
	sl := math.Hypot(dy, dr)
	nr, ny := 1.0, 0.0
	if sl > 1e-12 {
		nr = dy / sl
		ny = -dr / sl
	}

	start := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := phase + 2*math.Pi*u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(cx+r0*ca, y0, cz+r0*sa, nr*ca, ny, nr*sa, u, 0)
		m.AddVertex(cx+r1*ca, y1, cz+r1*sa, nr*ca, ny, nr*sa, u, 1)
	}
	for s := 0; s < segs; s++ {
		a := start + uint32(s*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.AddTri(a, b, d)
		m.AddTri(a, d, c)
	}

	if cap0 && r0 > 1e-9 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := phase + 2*math.Pi*float64(s)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ringStart+uint32(s), ringStart+uint32(s+1))
		}
	}
	if cap1 && r1 > 1e-9 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := phase + 2*math.Pi*float64(s)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ringStart+uint32(s+1), ringStart+uint32(s))
		}
	}
}

func mskbAddCylinderZ(m *mskbSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool, phase float64) {
	if segs < 3 {
		segs = 3
	}
	dz := z1 - z0
	dr := r1 - r0
	sl := math.Hypot(dz, dr)
	nr, nz := 1.0, 0.0
	if sl > 1e-12 {
		nr = dz / sl
		nz = -dr / sl
	}

	start := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := phase + 2*math.Pi*u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(cx+r0*ca, cy+r0*sa, z0, nr*ca, nr*sa, nz, u, 0)
		m.AddVertex(cx+r1*ca, cy+r1*sa, z1, nr*ca, nr*sa, nz, u, 1)
	}
	for s := 0; s < segs; s++ {
		a := start + uint32(s*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.AddTri(a, c, d)
		m.AddTri(a, d, b)
	}

	if cap0 && r0 > 1e-9 {
		center := m.AddVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := phase + 2*math.Pi*float64(s)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+r0*ca, cy+r0*sa, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ringStart+uint32(s+1), ringStart+uint32(s))
		}
	}
	if cap1 && r1 > 1e-9 {
		center := m.AddVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := phase + 2*math.Pi*float64(s)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+r1*ca, cy+r1*sa, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ringStart+uint32(s), ringStart+uint32(s+1))
		}
	}
}

func mskbAddCylinderX(m *mskbSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool, phase float64) {
	if segs < 3 {
		segs = 3
	}
	dx := x1 - x0
	dr := r1 - r0
	sl := math.Hypot(dx, dr)
	nr, nx := 1.0, 0.0
	if sl > 1e-12 {
		nr = dx / sl
		nx = -dr / sl
	}

	start := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := phase + 2*math.Pi*u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(x0, cy+r0*ca, cz+r0*sa, nx, nr*ca, nr*sa, u, 0)
		m.AddVertex(x1, cy+r1*ca, cz+r1*sa, nx, nr*ca, nr*sa, u, 1)
	}
	for s := 0; s < segs; s++ {
		a := start + uint32(s*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.AddTri(a, c, d)
		m.AddTri(a, d, b)
	}

	if cap0 && r0 > 1e-9 {
		center := m.AddVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := phase + 2*math.Pi*float64(s)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(x0, cy+r0*ca, cz+r0*sa, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ringStart+uint32(s+1), ringStart+uint32(s))
		}
	}
	if cap1 && r1 > 1e-9 {
		center := m.AddVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			ang := phase + 2*math.Pi*float64(s)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(x1, cy+r1*ca, cz+r1*sa, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ringStart+uint32(s), ringStart+uint32(s+1))
		}
	}
}

// --- Utility helpers ---

func mskbGroundAll(meshes ...*mskbSubmesh) {
	minY := math.Inf(1)
	for _, m := range meshes {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, m := range meshes {
		for i := range m.positions {
			m.positions[i].Y += shift
		}
	}
}

func mskbVec4(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0}
}

func mskbClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mskbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mskbRNG struct {
	state uint64
}

func mskbNewRNG(seed int64) *mskbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mskbRNG{state: s}
}

func (r *mskbRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mskbRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mskbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mskbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mskbCleanZero(v[0]), mskbCleanZero(v[1]), mskbCleanZero(v[2])}
}

func mskbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mskbParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mskbSRGBToLinear(float64(r) / 255.0),
		mskbSRGBToLinear(float64(g) / 255.0),
		mskbSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mskbSRGBToLinear(c float64) float64 {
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

func mskbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshskateboard-*.tmp")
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
