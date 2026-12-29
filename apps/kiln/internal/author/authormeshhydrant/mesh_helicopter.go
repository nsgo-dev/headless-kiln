package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mhlcDefaultStyle      = "utility"
	mhlcDefaultLength     = 10.5
	mhlcDefaultRotorAngle = 0.0
	mhlcEps               = 1e-12
)

// MeshHelicopterOptions configures BuildMeshHelicopter and WriteMeshHelicopterGLB.
type MeshHelicopterOptions struct {
	Style      string
	Length     float64
	RotorAngle float64
	Glow       bool
	HullColor  string
	GlassColor string
	TrimColor  string
}

// DefaultMeshHelicopterOptions returns the default options for procedural helicopter generation.
func DefaultMeshHelicopterOptions() MeshHelicopterOptions {
	return MeshHelicopterOptions{
		Style:      mhlcDefaultStyle,
		Length:     mhlcDefaultLength,
		RotorAngle: mhlcDefaultRotorAngle,
		Glow:       true,
	}
}

// MeshHelicopterReport summarizes a BuildMeshHelicopter or WriteMeshHelicopterGLB run.
type MeshHelicopterReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Length     float64    `json:"length"`
	RotorAngle float64    `json:"rotorAngle"`
	Glow       bool       `json:"glow"`
	Parts      int        `json:"parts"`
	Materials  []string   `json:"materials"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mhlcStylePalette struct {
	hullHex        string
	glassHex       string
	trimHex        string
	glowHex        string
	hullRoughness  float32
	hullMetallic   float32
	glassRoughness float32
	glassMetallic  float32
	trimRoughness  float32
	trimMetallic   float32
	glowStrength   float32
}

func mhlcPaletteForStyle(style string) mhlcStylePalette {
	switch style {
	case "utility":
		return mhlcStylePalette{
			hullHex:        "#4b5842",
			glassHex:       "#17222b",
			trimHex:        "#2c3138",
			glowHex:        "#ff3b24",
			hullRoughness:  0.58,
			hullMetallic:   0.22,
			glassRoughness: 0.08,
			glassMetallic:  0.18,
			trimRoughness:  0.36,
			trimMetallic:   0.76,
			glowStrength:   2.4,
		}
	case "gunship":
		return mhlcStylePalette{
			hullHex:        "#393f37",
			glassHex:       "#111920",
			trimHex:        "#23272c",
			glowHex:        "#ff661a",
			hullRoughness:  0.64,
			hullMetallic:   0.26,
			glassRoughness: 0.06,
			glassMetallic:  0.22,
			trimRoughness:  0.32,
			trimMetallic:   0.82,
			glowStrength:   2.4,
		}
	case "civilian":
		return mhlcStylePalette{
			hullHex:        "#d8dde4",
			glassHex:       "#142330",
			trimHex:        "#282e36",
			glowHex:        "#ff2a2a",
			hullRoughness:  0.26,
			hullMetallic:   0.18,
			glassRoughness: 0.05,
			glassMetallic:  0.15,
			trimRoughness:  0.34,
			trimMetallic:   0.74,
			glowStrength:   2.2,
		}
	case "cargo":
		return mhlcStylePalette{
			hullHex:        "#535b49",
			glassHex:       "#162028",
			trimHex:        "#292e34",
			glowHex:        "#ffaa24",
			hullRoughness:  0.62,
			hullMetallic:   0.20,
			glassRoughness: 0.09,
			glassMetallic:  0.18,
			trimRoughness:  0.38,
			trimMetallic:   0.75,
			glowStrength:   2.2,
		}
	case "vtol":
		return mhlcStylePalette{
			hullHex:        "#3c4756",
			glassHex:       "#0d1a26",
			trimHex:        "#222831",
			glowHex:        "#1ee6ff",
			hullRoughness:  0.36,
			hullMetallic:   0.62,
			glassRoughness: 0.06,
			glassMetallic:  0.24,
			trimRoughness:  0.28,
			trimMetallic:   0.86,
			glowStrength:   3.0,
		}
	default:
		return mhlcPaletteForStyle("utility")
	}
}

type mhlcNormalizedOpts struct {
	style      string
	length     float64
	rotorAngle float64
	rotorRad   float64
	glow       bool
	hullColor  [3]float64
	glassColor [3]float64
	trimColor  [3]float64
	glowColor  [3]float64
	palette    mhlcStylePalette
}

func mhlcNormalizeOptions(opts MeshHelicopterOptions) (mhlcNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhlcDefaultStyle
	}
	switch style {
	case "utility", "gunship", "civilian", "cargo", "vtol":
	default:
		return mhlcNormalizedOpts{}, fmt.Errorf("gen mesh helicopter: unsupported style %q (want utility, gunship, civilian, cargo, or vtol)", opts.Style)
	}

	if !mhlcIsFinite(opts.Length) || opts.Length <= 0 {
		return mhlcNormalizedOpts{}, fmt.Errorf("gen mesh helicopter: length must be finite and > 0, got %v", opts.Length)
	}
	if !mhlcIsFinite(opts.RotorAngle) {
		return mhlcNormalizedOpts{}, fmt.Errorf("gen mesh helicopter: rotor-angle must be finite, got %v", opts.RotorAngle)
	}

	pal := mhlcPaletteForStyle(style)

	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = pal.hullHex
	}
	hullCol, err := mhlcParseHexRGBLinear(hullHex)
	if err != nil {
		return mhlcNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = pal.glassHex
	}
	glassCol, err := mhlcParseHexRGBLinear(glassHex)
	if err != nil {
		return mhlcNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = pal.trimHex
	}
	trimCol, err := mhlcParseHexRGBLinear(trimHex)
	if err != nil {
		return mhlcNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	glowCol, err := mhlcParseHexRGBLinear(pal.glowHex)
	if err != nil {
		return mhlcNormalizedOpts{}, fmt.Errorf("gen mesh helicopter: glow-color: %w", err)
	}

	return mhlcNormalizedOpts{
		style:      style,
		length:     opts.Length,
		rotorAngle: opts.RotorAngle,
		rotorRad:   opts.RotorAngle * math.Pi / 180.0,
		glow:       opts.Glow,
		hullColor:  hullCol,
		glassColor: glassCol,
		trimColor:  trimCol,
		glowColor:  glowCol,
		palette:    pal,
	}, nil
}

// BuildMeshHelicopter generates a procedural multi-material helicopter scene graph and report.
func BuildMeshHelicopter(opts MeshHelicopterOptions) (*scenemodel.Built, MeshHelicopterReport, error) {
	cfg, err := mhlcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHelicopterReport{}, err
	}

	hull := &mhlcBuilder{}
	glass := &mhlcBuilder{}
	trim := &mhlcBuilder{}
	glow := &mhlcBuilder{}

	scale := cfg.length / mhlcDefaultLength

	switch cfg.style {
	case "utility":
		mhlcBuildUtility(cfg, scale, hull, glass, trim, glow)
	case "gunship":
		mhlcBuildGunship(cfg, scale, hull, glass, trim, glow)
	case "civilian":
		mhlcBuildCivilian(cfg, scale, hull, glass, trim, glow)
	case "cargo":
		mhlcBuildCargo(cfg, scale, hull, glass, trim, glow)
	case "vtol":
		mhlcBuildVTOL(cfg, scale, hull, glass, trim, glow)
	}

	// Ground the assembled helicopter cleanly at Y = 0.
	builders := []*mhlcBuilder{hull, glass, trim, glow}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshHelicopterReport{}, fmt.Errorf("gen mesh helicopter: style %q produced no geometry", cfg.style)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.pos {
				b.pos[i].Y += shift
			}
		}
	}

	var glowEmissive math3d.Vec3
	glowBase := math3d.Vec4{
		X: float32(cfg.glowColor[0]) * 0.25,
		Y: float32(cfg.glowColor[1]) * 0.25,
		Z: float32(cfg.glowColor[2]) * 0.25,
		W: 1.0,
	}
	if cfg.glow {
		glowBase = math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 1.0,
		}
		glowEmissive = math3d.Vec3{
			X: float32(cfg.glowColor[0]) * cfg.palette.glowStrength,
			Y: float32(cfg.glowColor[1]) * cfg.palette.glowStrength,
			Z: float32(cfg.glowColor[2]) * cfg.palette.glowStrength,
		}
	}

	type mhlcSlot struct {
		name    string
		builder *mhlcBuilder
		mat     scenemodel.Material
	}

	slots := []mhlcSlot{
		{
			name:    "heli_hull",
			builder: hull,
			mat: scenemodel.Material{
				Name: "heli_hull",
				BaseColor: math3d.Vec4{
					X: float32(cfg.hullColor[0]),
					Y: float32(cfg.hullColor[1]),
					Z: float32(cfg.hullColor[2]),
					W: 1.0,
				},
				Roughness: cfg.palette.hullRoughness,
				Metallic:  cfg.palette.hullMetallic,
			},
		},
		{
			name:    "heli_glass",
			builder: glass,
			mat: scenemodel.Material{
				Name: "heli_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: cfg.palette.glassRoughness,
				Metallic:  cfg.palette.glassMetallic,
			},
		},
		{
			name:    "heli_trim",
			builder: trim,
			mat: scenemodel.Material{
				Name: "heli_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: cfg.palette.trimRoughness,
				Metallic:  cfg.palette.trimMetallic,
			},
		},
		{
			name:    "heli_glow",
			builder: glow,
			mat: scenemodel.Material{
				Name:      "heli_glow",
				BaseColor: glowBase,
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  glowEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "helicopter_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshHelicopterReport{}, fmt.Errorf("gen mesh helicopter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshHelicopterReport{
		Style:      cfg.style,
		Length:     cfg.length,
		RotorAngle: cfg.rotorAngle,
		Glow:       cfg.glow,
		Parts:      len(parts),
		Materials:  matNames,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		BoundsMin:  mhlcCleanVec3(bMin),
		BoundsMax:  mhlcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHelicopterGLB generates a procedural helicopter mesh and writes it atomically to outPath.
func WriteMeshHelicopterGLB(outPath string, opts MeshHelicopterOptions) (MeshHelicopterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHelicopterReport{}, errors.New("gen mesh helicopter: output path is required")
	}

	built, rep, err := BuildMeshHelicopter(opts)
	if err != nil {
		return MeshHelicopterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHelicopterReport{}, fmt.Errorf("gen mesh helicopter: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHelicopterReport{}, fmt.Errorf("gen mesh helicopter: mkdir: %w", err)
	}
	if err := mhlcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHelicopterReport{}, fmt.Errorf("gen mesh helicopter: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Utility (Huey / Blackhawk military & rescue transport) ---

func mhlcBuildUtility(cfg mhlcNormalizedOpts, s float64, hull, glass, trim, glow *mhlcBuilder) {
	// Main cabin and nose loft (nose at +Z, tail transition at -Z).
	stations := []mhlcStation{
		{z: 4.10 * s, y: 1.12 * s, rx: 0.16 * s, ryTop: 0.14 * s, ryBot: 0.12 * s, pow: 2.0},
		{z: 3.75 * s, y: 1.24 * s, rx: 0.62 * s, ryTop: 0.36 * s, ryBot: 0.32 * s, pow: 2.2},
		{z: 3.05 * s, y: 1.44 * s, rx: 0.96 * s, ryTop: 0.66 * s, ryBot: 0.54 * s, pow: 2.6},
		{z: 2.15 * s, y: 1.66 * s, rx: 1.12 * s, ryTop: 0.86 * s, ryBot: 0.72 * s, pow: 3.0},
		{z: 0.80 * s, y: 1.72 * s, rx: 1.16 * s, ryTop: 0.90 * s, ryBot: 0.78 * s, pow: 3.2},
		{z: -0.95 * s, y: 1.72 * s, rx: 1.14 * s, ryTop: 0.88 * s, ryBot: 0.76 * s, pow: 3.2},
		{z: -1.85 * s, y: 1.84 * s, rx: 0.82 * s, ryTop: 0.66 * s, ryBot: 0.56 * s, pow: 2.6},
		{z: -2.65 * s, y: 2.02 * s, rx: 0.44 * s, ryTop: 0.36 * s, ryBot: 0.34 * s, pow: 2.2},
	}
	hull.addLoftedHull(stations, 16, true, true)

	// Upper turbine engine doghouse and twin exhaust cowlings.
	doghouse := []mhlcStation{
		{z: 1.45 * s, y: 2.52 * s, rx: 0.48 * s, ryTop: 0.24 * s, ryBot: 0.14 * s, pow: 2.4},
		{z: 0.65 * s, y: 2.68 * s, rx: 0.68 * s, ryTop: 0.36 * s, ryBot: 0.22 * s, pow: 2.8},
		{z: -1.10 * s, y: 2.64 * s, rx: 0.64 * s, ryTop: 0.34 * s, ryBot: 0.20 * s, pow: 2.8},
		{z: -1.95 * s, y: 2.46 * s, rx: 0.40 * s, ryTop: 0.20 * s, ryBot: 0.14 * s, pow: 2.2},
	}
	hull.addLoftedHull(doghouse, 12, true, true)

	for _, side := range []float64{-1, 1} {
		// Turbine air intake front rings & rear exhaust pipes.
		trim.AddCylinder(
			mhlcV3(side*0.42*s, 2.66*s, 1.45*s),
			mhlcV3(side*0.42*s, 2.66*s, 0.95*s),
			0.16*s, 0.18*s, 12, true, true,
		)
		trim.AddCylinder(
			mhlcV3(side*0.36*s, 2.58*s, -1.60*s),
			mhlcV3(side*0.44*s, 2.54*s, -2.25*s),
			0.16*s, 0.14*s, 12, true, true,
		)
	}

	// Glazed cockpit windshield + side pilot/cabin windows.
	glass.AddRotatedBox(mhlcV3(0, 1.98*s, 2.68*s), mhlcV3(1.56*s, 0.72*s, 0.14*s), -0.58, 0, 0)
	glass.AddRotatedBox(mhlcV3(0, 2.38*s, 2.15*s), mhlcV3(1.36*s, 0.36*s, 0.10*s), -1.08, 0, 0)
	for _, side := range []float64{-1, 1} {
		// Pilot side door glass.
		glass.AddBox(side*1.12*s, 1.88*s, 1.85*s, 0.10*s, 0.56*s, 0.92*s)
		// Sliding troop door window.
		glass.AddBox(side*1.16*s, 1.88*s, 0.20*s, 0.08*s, 0.54*s, 1.60*s)
		// Door track rail.
		trim.AddBox(side*1.18*s, 1.48*s, -0.45*s, 0.06*s, 0.06*s, 2.10*s)
	}

	// Tapered tail boom extending to -Z.
	boom := []mhlcStation{
		{z: -2.30 * s, y: 2.02 * s, rx: 0.44 * s, ryTop: 0.36 * s, ryBot: 0.34 * s, pow: 2.2},
		{z: -4.20 * s, y: 2.10 * s, rx: 0.28 * s, ryTop: 0.26 * s, ryBot: 0.24 * s, pow: 2.0},
		{z: -6.15 * s, y: 2.18 * s, rx: 0.16 * s, ryTop: 0.18 * s, ryBot: 0.16 * s, pow: 2.0},
	}
	hull.addLoftedHull(boom, 12, true, true)

	// Swept vertical tail fin and horizontal stabilizer.
	hull.AddRotatedBox(mhlcV3(0, 2.78*s, -5.85*s), mhlcV3(0.14*s, 1.45*s, 0.72*s), 0.36, 0, 0)
	hull.AddBox(0, 2.12*s, -4.85*s, 1.85*s, 0.09*s, 0.44*s)
	// Ventral tail bumper fin.
	trim.AddRotatedBox(mhlcV3(0, 1.75*s, -5.95*s), mhlcV3(0.08*s, 0.62*s, 0.22*s), -0.25, 0, 0)

	// Tail rotor (4 blades on port side).
	mhlcAddTailRotor(mhlcV3(0, 3.12*s, -6.08*s), -1, 4, 0.92*s, cfg.rotorRad*3.0, trim)

	// 4-blade main rotor assembly.
	mhlcAddMainRotor(mhlcV3(0, 2.98*s, 0.10*s), 0.56*s, 4, 5.10*s, 0.30*s, 0.05*s, cfg.rotorRad, trim, hull)

	// Twin landing skids.
	mhlcAddSkidGear(1.22*s, 4.40*s, 0.075*s, 0.55*s, 1.02*s, 0.88*s, trim)

	// Navigation lights (wingtip/cabin side strobes + tail top beacon).
	glow.AddBox(-1.22*s, 1.56*s, 1.10*s, 0.12*s, 0.10*s, 0.16*s)
	glow.AddBox(1.22*s, 1.56*s, 1.10*s, 0.12*s, 0.10*s, 0.16*s)
	glow.AddCylinder(mhlcV3(0, 3.44*s, -6.06*s), mhlcV3(0, 3.58*s, -6.06*s), 0.06*s, 0.05*s, 8, true, true)
}

// --- Style 2: Gunship (Apache / Cobra narrow armored attack helicopter) ---

func mhlcBuildGunship(cfg mhlcNormalizedOpts, s float64, hull, glass, trim, glow *mhlcBuilder) {
	// Sleek narrow armored fuselage with angular faceted cross-sections.
	stations := []mhlcStation{
		{z: 4.35 * s, y: 1.18 * s, rx: 0.22 * s, ryTop: 0.18 * s, ryBot: 0.16 * s, pow: 3.0},
		{z: 3.55 * s, y: 1.32 * s, rx: 0.52 * s, ryTop: 0.34 * s, ryBot: 0.28 * s, pow: 3.6},
		{z: 2.35 * s, y: 1.50 * s, rx: 0.64 * s, ryTop: 0.52 * s, ryBot: 0.42 * s, pow: 4.0},
		{z: 0.70 * s, y: 1.66 * s, rx: 0.70 * s, ryTop: 0.66 * s, ryBot: 0.50 * s, pow: 4.2},
		{z: -1.10 * s, y: 1.72 * s, rx: 0.62 * s, ryTop: 0.60 * s, ryBot: 0.46 * s, pow: 4.0},
		{z: -2.20 * s, y: 1.84 * s, rx: 0.40 * s, ryTop: 0.36 * s, ryBot: 0.32 * s, pow: 3.2},
	}
	hull.addLoftedHull(stations, 12, true, true)

	// Side avionics sponsons along lower fuselage flanks.
	for _, side := range []float64{-1, 1} {
		hull.AddBox(side*0.76*s, 1.38*s, 1.05*s, 0.30*s, 0.38*s, 2.75*s)
	}

	// Tandem stepped cockpit canopy (front gunner + elevated rear pilot).
	glass.AddRotatedBox(mhlcV3(0, 1.98*s, 2.40*s), mhlcV3(0.86*s, 0.48*s, 1.25*s), 0.18, 0, 0)
	glass.AddRotatedBox(mhlcV3(0, 2.34*s, 1.25*s), mhlcV3(0.92*s, 0.54*s, 1.35*s), -0.06, 0, 0)
	// Canopy armor divider frame.
	hull.AddBox(0, 2.16*s, 1.82*s, 0.96*s, 0.12*s, 0.14*s)

	// Nose electro-optical sensor turret + chin rotary cannon.
	trim.AddCylinder(mhlcV3(0, 1.22*s, 4.30*s), mhlcV3(0, 1.22*s, 4.72*s), 0.24*s, 0.20*s, 12, true, true)
	glow.AddCylinder(mhlcV3(0, 1.24*s, 4.70*s), mhlcV3(0, 1.24*s, 4.78*s), 0.11*s, 0.10*s, 10, true, true)
	// Chin turret housing + cannon barrel.
	trim.AddCylinder(mhlcV3(0, 0.96*s, 2.85*s), mhlcV3(0, 1.18*s, 2.85*s), 0.22*s, 0.26*s, 10, true, true)
	trim.AddCylinder(mhlcV3(0, 0.96*s, 2.95*s), mhlcV3(0, 0.92*s, 4.25*s), 0.055*s, 0.045*s, 10, true, true)

	// Twin side turbine nacelles flanking the rotor mast.
	for _, side := range []float64{-1, 1} {
		hull.AddCylinder(
			mhlcV3(side*0.86*s, 2.16*s, 0.75*s),
			mhlcV3(side*0.86*s, 2.16*s, -1.35*s),
			0.30*s, 0.26*s, 12, true, true,
		)
		trim.AddCylinder(
			mhlcV3(side*0.86*s, 2.16*s, 0.85*s),
			mhlcV3(side*0.86*s, 2.16*s, 0.60*s),
			0.24*s, 0.26*s, 12, true, true,
		)
		trim.AddBox(side*0.88*s, 2.16*s, -1.55*s, 0.34*s, 0.26*s, 0.42*s)
	}

	// Stub weapon wings with rocket pods and missile rails.
	for _, side := range []float64{-1, 1} {
		// Slightly anhedral stub wing.
		hull.AddRotatedBox(mhlcV3(side*1.58*s, 1.56*s, 0.15*s), mhlcV3(1.85*s, 0.16*s, 0.92*s), 0, 0, -side*0.08)
		// Inner pylon + 19-tube rocket pod.
		trim.AddBox(side*1.38*s, 1.32*s, 0.15*s, 0.10*s, 0.34*s, 0.62*s)
		trim.AddCylinder(
			mhlcV3(side*1.38*s, 1.08*s, 0.85*s),
			mhlcV3(side*1.38*s, 1.08*s, -0.55*s),
			0.22*s, 0.22*s, 12, true, true,
		)
		// Outer pylon + twin ATG missiles.
		trim.AddBox(side*2.18*s, 1.28*s, 0.15*s, 0.10*s, 0.30*s, 0.56*s)
		trim.AddBox(side*2.18*s, 1.12*s, 0.15*s, 0.38*s, 0.08*s, 0.54*s)
		for _, off := range []float64{-0.12, 0.12} {
			trim.AddCylinder(
				mhlcV3((side*2.18+off)*s, 1.00*s, 0.82*s),
				mhlcV3((side*2.18+off)*s, 1.00*s, -0.45*s),
				0.055*s, 0.055*s, 8, true, true,
			)
		}
		// Wingtip nav strobe.
		glow.AddBox(side*2.52*s, 1.50*s, 0.25*s, 0.12*s, 0.09*s, 0.18*s)
	}

	// Tapered angular tail boom.
	boom := []mhlcStation{
		{z: -2.00 * s, y: 1.84 * s, rx: 0.38 * s, ryTop: 0.34 * s, ryBot: 0.30 * s, pow: 3.0},
		{z: -4.10 * s, y: 1.94 * s, rx: 0.24 * s, ryTop: 0.24 * s, ryBot: 0.22 * s, pow: 2.6},
		{z: -5.90 * s, y: 2.04 * s, rx: 0.15 * s, ryTop: 0.18 * s, ryBot: 0.16 * s, pow: 2.4},
	}
	hull.addLoftedHull(boom, 10, true, true)

	// Swept vertical fin + low-mounted stabilator.
	hull.AddRotatedBox(mhlcV3(0, 2.74*s, -5.68*s), mhlcV3(0.14*s, 1.58*s, 0.78*s), 0.34, 0, 0)
	hull.AddBox(0, 1.92*s, -5.55*s, 1.96*s, 0.08*s, 0.44*s)
	glow.AddCylinder(mhlcV3(0, 3.48*s, -5.94*s), mhlcV3(0, 3.60*s, -5.94*s), 0.055*s, 0.045*s, 8, true, true)

	// Tail rotor (4 blades on port side).
	mhlcAddTailRotor(mhlcV3(0, 2.95*s, -5.85*s), -1, 4, 0.94*s, cfg.rotorRad*3.0, trim)

	// 4-blade heavy main rotor with mast-mounted radar dome.
	mhlcAddMainRotor(mhlcV3(0, 2.46*s, 0.15*s), 0.62*s, 4, 5.20*s, 0.32*s, 0.05*s, cfg.rotorRad, trim, hull)
	hull.AddCylinder(mhlcV3(0, 3.22*s, 0.15*s), mhlcV3(0, 3.52*s, 0.15*s), 0.42*s, 0.34*s, 14, true, true)

	// Twin main landing wheels + rear tail wheel.
	mhlcAddWheelGear(1.12*s, 0.34*s, 0.22*s, 1.45*s, 1.26*s, 0.72*s, trim)
	// Tail wheel strut & wheel.
	trim.AddCylinder(mhlcV3(0, 1.88*s, -5.75*s), mhlcV3(0, 0.22*s, -5.85*s), 0.05*s, 0.045*s, 8, true, true)
	trim.AddCylinder(mhlcV3(-0.08*s, 0.20*s, -5.85*s), mhlcV3(0.08*s, 0.20*s, -5.85*s), 0.18*s, 0.18*s, 12, true, true)
}

// --- Style 3: Civilian (Compact bubble-canopy light helicopter) ---

func mhlcBuildCivilian(cfg mhlcNormalizedOpts, s float64, hull, glass, trim, glow *mhlcBuilder) {
	// Compact teardrop egg-shaped cabin fuselage.
	stations := []mhlcStation{
		{z: 3.10 * s, y: 1.48 * s, rx: 0.18 * s, ryTop: 0.16 * s, ryBot: 0.14 * s, pow: 2.0},
		{z: 2.65 * s, y: 1.56 * s, rx: 0.72 * s, ryTop: 0.56 * s, ryBot: 0.42 * s, pow: 2.0},
		{z: 1.85 * s, y: 1.74 * s, rx: 1.02 * s, ryTop: 0.84 * s, ryBot: 0.64 * s, pow: 2.1},
		{z: 0.65 * s, y: 1.82 * s, rx: 1.06 * s, ryTop: 0.90 * s, ryBot: 0.68 * s, pow: 2.2},
		{z: -0.55 * s, y: 1.86 * s, rx: 0.88 * s, ryTop: 0.76 * s, ryBot: 0.56 * s, pow: 2.2},
		{z: -1.45 * s, y: 1.94 * s, rx: 0.44 * s, ryTop: 0.40 * s, ryBot: 0.34 * s, pow: 2.0},
	}
	hull.addLoftedHull(stations, 18, true, true)

	// Panoramic wraparound bubble canopy covering the upper nose.
	bubble := []mhlcStation{
		{z: 3.16 * s, y: 1.54 * s, rx: 0.16 * s, ryTop: 0.14 * s, ryBot: 0.08 * s, pow: 2.0},
		{z: 2.70 * s, y: 1.66 * s, rx: 0.74 * s, ryTop: 0.52 * s, ryBot: 0.22 * s, pow: 2.0},
		{z: 1.92 * s, y: 1.96 * s, rx: 1.04 * s, ryTop: 0.66 * s, ryBot: 0.24 * s, pow: 2.0},
		{z: 1.05 * s, y: 2.04 * s, rx: 1.08 * s, ryTop: 0.62 * s, ryBot: 0.22 * s, pow: 2.1},
	}
	glass.addLoftedHull(bubble, 16, true, true)

	// Compact engine cowling & single exhaust stack.
	hull.AddBox(0, 2.62*s, -0.15*s, 0.72*s, 0.36*s, 1.35*s)
	trim.AddCylinder(mhlcV3(0, 2.66*s, -0.82*s), mhlcV3(0, 2.68*s, -1.35*s), 0.15*s, 0.12*s, 12, true, true)

	// Slim tapered tail boom.
	boom := []mhlcStation{
		{z: -1.30 * s, y: 1.96 * s, rx: 0.36 * s, ryTop: 0.32 * s, ryBot: 0.30 * s, pow: 2.0},
		{z: -4.10 * s, y: 2.04 * s, rx: 0.20 * s, ryTop: 0.20 * s, ryBot: 0.18 * s, pow: 2.0},
		{z: -6.90 * s, y: 2.12 * s, rx: 0.11 * s, ryTop: 0.12 * s, ryBot: 0.11 * s, pow: 2.0},
	}
	hull.addLoftedHull(boom, 12, true, true)

	// Dorsal + ventral tail fins and mid-boom horizontal stabilizer.
	hull.AddRotatedBox(mhlcV3(0, 2.58*s, -6.58*s), mhlcV3(0.09*s, 1.05*s, 0.50*s), 0.28, 0, 0)
	hull.AddRotatedBox(mhlcV3(0, 1.72*s, -6.68*s), mhlcV3(0.08*s, 0.76*s, 0.38*s), -0.22, 0, 0)
	hull.AddBox(0, 2.06*s, -4.90*s, 1.45*s, 0.06*s, 0.34*s)

	// 2-blade tail rotor (starboard side).
	mhlcAddTailRotor(mhlcV3(0, 2.14*s, -6.82*s), 1, 2, 0.78*s, cfg.rotorRad*3.5, trim)

	// Lightweight 2-blade teetering main rotor.
	mhlcAddMainRotor(mhlcV3(0, 2.80*s, 0.35*s), 0.58*s, 2, 4.65*s, 0.24*s, 0.04*s, cfg.rotorRad, trim, hull)

	// High-arched tubular skids.
	mhlcAddSkidGear(1.12*s, 3.85*s, 0.065*s, 0.95*s, 1.24*s, 0.78*s, trim)

	// Belly searchlight + dorsal tail beacon + side nav lights.
	trim.AddCylinder(mhlcV3(0, 1.08*s, 2.15*s), mhlcV3(0, 1.04*s, 2.45*s), 0.16*s, 0.14*s, 12, true, true)
	glow.AddCylinder(mhlcV3(0, 1.04*s, 2.43*s), mhlcV3(0, 1.04*s, 2.50*s), 0.13*s, 0.12*s, 12, true, true)
	glow.AddCylinder(mhlcV3(0, 3.08*s, -6.72*s), mhlcV3(0, 3.20*s, -6.72*s), 0.05*s, 0.04*s, 8, true, true)
	glow.AddBox(-1.08*s, 1.62*s, 0.90*s, 0.08*s, 0.08*s, 0.14*s)
	glow.AddBox(1.08*s, 1.62*s, 0.90*s, 0.08*s, 0.08*s, 0.14*s)
}

// --- Style 4: Cargo (Heavy tandem-rotor Chinook transport) ---

func mhlcBuildCargo(cfg mhlcNormalizedOpts, s float64, hull, glass, trim, glow *mhlcBuilder) {
	// Long boxy tandem-rotor transport fuselage with sloped rear cargo ramp.
	stations := []mhlcStation{
		{z: 5.25 * s, y: 1.56 * s, rx: 0.24 * s, ryTop: 0.22 * s, ryBot: 0.20 * s, pow: 2.2},
		{z: 4.80 * s, y: 1.68 * s, rx: 0.92 * s, ryTop: 0.56 * s, ryBot: 0.52 * s, pow: 2.6},
		{z: 3.95 * s, y: 1.88 * s, rx: 1.24 * s, ryTop: 0.88 * s, ryBot: 0.82 * s, pow: 3.4},
		{z: 2.50 * s, y: 1.94 * s, rx: 1.32 * s, ryTop: 0.94 * s, ryBot: 0.88 * s, pow: 3.8},
		{z: -2.40 * s, y: 1.94 * s, rx: 1.32 * s, ryTop: 0.94 * s, ryBot: 0.88 * s, pow: 3.8},
		{z: -3.75 * s, y: 2.08 * s, rx: 1.22 * s, ryTop: 0.84 * s, ryBot: 0.62 * s, pow: 3.4},
		{z: -4.95 * s, y: 2.28 * s, rx: 0.96 * s, ryTop: 0.66 * s, ryBot: 0.34 * s, pow: 3.0},
		{z: -5.25 * s, y: 2.38 * s, rx: 0.72 * s, ryTop: 0.48 * s, ryBot: 0.24 * s, pow: 2.6},
	}
	hull.addLoftedHull(stations, 16, true, true)

	// Side fuel sponsons running along lower fuselage flanks.
	for _, side := range []float64{-1, 1} {
		hull.AddBox(side*1.48*s, 1.38*s, 0.15*s, 0.42*s, 0.62*s, 6.40*s)
	}

	// Rear loading ramp door (slightly sloped closed hatch).
	trim.AddRotatedBox(mhlcV3(0, 1.56*s, -4.15*s), mhlcV3(1.62*s, 0.14*s, 1.75*s), -0.32, 0, 0)

	// Glazed cockpit wraparound windshield + cabin porthole windows.
	glass.AddRotatedBox(mhlcV3(0, 2.22*s, 4.22*s), mhlcV3(1.88*s, 0.74*s, 0.14*s), -0.52, 0, 0)
	for _, side := range []float64{-1, 1} {
		glass.AddBox(side*1.26*s, 2.18*s, 3.45*s, 0.10*s, 0.54*s, 0.86*s)
		for _, wz := range []float64{1.65, 0.55, -0.55, -1.65} {
			glass.AddCylinder(
				mhlcV3(side*1.30*s, 2.10*s, wz*s),
				mhlcV3(side*1.36*s, 2.10*s, wz*s),
				0.20*s, 0.20*s, 10, true, true,
			)
		}
	}

	// Front rotor pylon + taller rear rotor pylon connected by dorsal tunnel.
	hull.AddBox(0, 2.94*s, 0.0*s, 0.68*s, 0.34*s, 6.40*s)
	hull.AddRotatedBox(mhlcV3(0, 3.24*s, 3.15*s), mhlcV3(0.92*s, 0.96*s, 1.30*s), -0.18, 0, 0)
	hull.AddRotatedBox(mhlcV3(0, 3.68*s, -3.75*s), mhlcV3(1.06*s, 1.88*s, 1.75*s), 0.24, 0, 0)

	// Twin rear turbine engine pods mounted on sides of rear pylon.
	for _, side := range []float64{-1, 1} {
		hull.AddCylinder(
			mhlcV3(side*1.26*s, 2.74*s, -2.15*s),
			mhlcV3(side*1.26*s, 2.74*s, -4.15*s),
			0.36*s, 0.32*s, 12, true, true,
		)
		trim.AddCylinder(
			mhlcV3(side*1.26*s, 2.74*s, -2.05*s),
			mhlcV3(side*1.26*s, 2.74*s, -2.25*s),
			0.30*s, 0.32*s, 12, true, true,
		)
		trim.AddCylinder(
			mhlcV3(side*1.26*s, 2.74*s, -4.10*s),
			mhlcV3(side*1.26*s, 2.74*s, -4.45*s),
			0.28*s, 0.24*s, 12, true, true,
		)
	}

	// Synchronized tandem 3-blade rotors (counter-rotating, phase-offset by 60 deg).
	mhlcAddMainRotor(mhlcV3(0, 3.68*s, 3.20*s), 0.56*s, 3, 4.35*s, 0.32*s, 0.055*s, cfg.rotorRad, trim, hull)
	mhlcAddMainRotor(mhlcV3(0, 4.54*s, -3.95*s), 0.58*s, 3, 4.35*s, 0.32*s, 0.055*s, -cfg.rotorRad+math.Pi/3.0, trim, hull)

	// Quadruple landing gear bogies (2 front, 2 rear under sponsons).
	mhlcAddWheelGear(1.38*s, 0.36*s, 0.26*s, 2.35*s, 1.15*s, 1.24*s, trim)
	mhlcAddWheelGear(1.38*s, 0.34*s, 0.24*s, -2.65*s, 1.15*s, 1.24*s, trim)

	// Nav beacons on sponsons and rear pylon crown.
	glow.AddBox(-1.72*s, 1.48*s, 3.05*s, 0.12*s, 0.12*s, 0.18*s)
	glow.AddBox(1.72*s, 1.48*s, 3.05*s, 0.12*s, 0.12*s, 0.18*s)
	glow.AddBox(0, 4.46*s, -4.68*s, 0.14*s, 0.14*s, 0.14*s)
}

// --- Style 5: VTOL (Sci-fi armored tilt-rotor / ducted-fan dropship) ---

func mhlcBuildVTOL(cfg mhlcNormalizedOpts, s float64, hull, glass, trim, glow *mhlcBuilder) {
	// Wide angular armored dropship fuselage.
	stations := []mhlcStation{
		{z: 5.20 * s, y: 1.38 * s, rx: 0.42 * s, ryTop: 0.24 * s, ryBot: 0.18 * s, pow: 4.0},
		{z: 4.35 * s, y: 1.54 * s, rx: 1.18 * s, ryTop: 0.56 * s, ryBot: 0.44 * s, pow: 4.4},
		{z: 2.85 * s, y: 1.82 * s, rx: 1.52 * s, ryTop: 0.92 * s, ryBot: 0.72 * s, pow: 4.8},
		{z: 0.60 * s, y: 1.94 * s, rx: 1.66 * s, ryTop: 1.04 * s, ryBot: 0.80 * s, pow: 5.0},
		{z: -2.10 * s, y: 1.96 * s, rx: 1.56 * s, ryTop: 0.98 * s, ryBot: 0.76 * s, pow: 4.8},
		{z: -3.90 * s, y: 2.12 * s, rx: 1.16 * s, ryTop: 0.74 * s, ryBot: 0.52 * s, pow: 4.2},
		{z: -5.15 * s, y: 2.34 * s, rx: 0.78 * s, ryTop: 0.48 * s, ryBot: 0.34 * s, pow: 3.6},
	}
	hull.addLoftedHull(stations, 16, true, true)

	// Dorsal armored spine & rear cargo ramp.
	hull.AddBox(0, 2.94*s, -0.45*s, 1.35*s, 0.34*s, 4.80*s)
	trim.AddRotatedBox(mhlcV3(0, 1.48*s, -3.95*s), mhlcV3(1.85*s, 0.16*s, 1.85*s), -0.34, 0, 0)

	// Recessed armored cockpit visor canopy.
	glass.AddRotatedBox(mhlcV3(0, 2.24*s, 3.62*s), mhlcV3(1.96*s, 0.62*s, 1.32*s), 0.36, 0, 0)
	hull.AddBox(0, 2.52*s, 3.12*s, 2.08*s, 0.14*s, 0.24*s)

	// Chin sensor pod / twin autocannon barrels.
	trim.AddBox(0, 1.04*s, 4.05*s, 0.48*s, 0.28*s, 0.72*s)
	for _, side := range []float64{-1, 1} {
		trim.AddCylinder(
			mhlcV3(side*0.14*s, 1.02*s, 4.35*s),
			mhlcV3(side*0.14*s, 1.02*s, 5.15*s),
			0.045*s, 0.04*s, 8, true, true,
		)
	}

	// High-mounted swept main wings supporting twin wingtip ducted-fan nacelles.
	for _, side := range []float64{-1, 1} {
		hull.AddRotatedBox(mhlcV3(side*2.62*s, 2.58*s, 0.25*s), mhlcV3(2.65*s, 0.24*s, 1.48*s), 0, -side*0.14, -side*0.06)

		// Wingtip nacelle center.
		nx := side * 4.25 * s
		ny := 2.48 * s
		nz := 0.05 * s

		// Armored nacelle bridge / pivot housing.
		hull.AddBox(side*3.85*s, ny, nz, 0.62*s, 0.56*s, 1.35*s)
		// Outer ducted-fan shroud ring (vertical lift orientation).
		hull.AddTorusRing(mhlcV3(nx, ny, nz), mhlcV3(0, 1, 0), 1.18*s, 0.24*s, 24, 10)
		trim.AddTorusRing(mhlcV3(nx, ny+0.12*s, nz), mhlcV3(0, 1, 0), 1.04*s, 0.10*s, 24, 8)

		// Glowing emissive thruster core rings (top intake + bottom exhaust).
		glow.AddTorusRing(mhlcV3(nx, ny-0.22*s, nz), mhlcV3(0, 1, 0), 0.94*s, 0.09*s, 24, 8)
		glow.AddTorusRing(mhlcV3(nx, ny+0.20*s, nz), mhlcV3(0, 1, 0), 0.86*s, 0.06*s, 24, 8)

		// Central thruster hub & 6-blade ducted fan rotated by -rotor-angle.
		trim.AddCylinder(mhlcV3(nx, ny-0.24*s, nz), mhlcV3(nx, ny+0.28*s, nz), 0.28*s, 0.22*s, 12, true, true)
		glow.AddCylinder(mhlcV3(nx, ny-0.28*s, nz), mhlcV3(nx, ny-0.20*s, nz), 0.22*s, 0.22*s, 12, true, true)
		fanAngle := cfg.rotorRad
		if side < 0 {
			fanAngle = -cfg.rotorRad
		}
		for bi := 0; bi < 6; bi++ {
			a := fanAngle + float64(bi)*2.0*math.Pi/6.0
			cx := nx + math.Cos(a)*0.58*s
			cz := nz + math.Sin(a)*0.58*s
			trim.AddRotatedBox(mhlcV3(cx, ny, cz), mhlcV3(0.76*s, 0.05*s, 0.22*s), 0.22, -a, 0)
		}

		// Wingtip nav strobe on outer shroud rim.
		glow.AddBox(nx+side*1.38*s, ny, nz+0.25*s, 0.14*s, 0.12*s, 0.28*s)
	}

	// Twin angled V-tail vertical stabilizers & rear thruster nozzles.
	for _, side := range []float64{-1, 1} {
		hull.AddRotatedBox(mhlcV3(side*1.28*s, 3.04*s, -4.52*s), mhlcV3(0.16*s, 1.68*s, 1.15*s), 0.28, 0, -side*0.42)
		trim.AddCylinder(
			mhlcV3(side*0.62*s, 2.38*s, -4.60*s),
			mhlcV3(side*0.62*s, 2.38*s, -5.25*s),
			0.34*s, 0.28*s, 12, true, true,
		)
		glow.AddCylinder(
			mhlcV3(side*0.62*s, 2.38*s, -5.18*s),
			mhlcV3(side*0.62*s, 2.38*s, -5.28*s),
			0.24*s, 0.22*s, 12, true, true,
		)
	}

	// Heavy armored quad landing gear pads & shock struts.
	for _, side := range []float64{-1, 1} {
		for _, gz := range []float64{2.35, -2.05} {
			// Angled armored leg strut.
			trim.AddCylinder(
				mhlcV3(side*1.28*s, 1.30*s, gz*s),
				mhlcV3(side*1.78*s, 0.16*s, gz*s),
				0.12*s, 0.10*s, 10, true, true,
			)
			// Flat armored footpad.
			trim.AddBox(side*1.80*s, 0.09*s, gz*s, 0.46*s, 0.18*s, 0.92*s)
		}
	}
}

// --- Shared Rotorcraft Sub-Assemblies ---

func mhlcAddMainRotor(base mhlcVec3, mastH float64, blades int, radius, chord, thick, angleRad float64, trim, hull *mhlcBuilder) {
	topY := base.y + mastH
	// Main rotor shaft + swashplate collar.
	trim.AddCylinder(base, mhlcV3(base.x, topY, base.z), 0.13*mastH*2.2, 0.11*mastH*2.2, 12, true, true)
	trim.AddCylinder(
		mhlcV3(base.x, base.y+mastH*0.42, base.z),
		mhlcV3(base.x, base.y+mastH*0.58, base.z),
		0.24*mastH*2.2, 0.24*mastH*2.2, 12, true, true,
	)
	// Rotor hub cap.
	hull.AddCylinder(
		mhlcV3(base.x, topY-0.06*mastH, base.z),
		mhlcV3(base.x, topY+0.26*mastH, base.z),
		0.28*mastH*2.2, 0.20*mastH*2.2, 14, true, true,
	)

	// Blades radiating symmetrically around Y, rotated by angleRad.
	for i := 0; i < blades; i++ {
		a := angleRad + float64(i)*2.0*math.Pi/float64(blades)
		// Root grip.
		gripR := radius * 0.14
		trim.AddRotatedBox(
			mhlcV3(base.x+math.Cos(a)*gripR*0.5, topY+0.08*mastH, base.z+math.Sin(a)*gripR*0.5),
			mhlcV3(gripR, thick*1.8, chord*0.75),
			0, -a, 0,
		)
		// Main blade airfoil span with slight natural droop.
		spanLen := radius - gripR
		midR := gripR + spanLen*0.5
		trim.AddRotatedBox(
			mhlcV3(base.x+math.Cos(a)*midR, topY+0.06*mastH, base.z+math.Sin(a)*midR),
			mhlcV3(spanLen, thick, chord),
			0.06, -a, -0.025,
		)
	}
}

func mhlcAddTailRotor(center mhlcVec3, sideSign float64, blades int, radius, angleRad float64, trim *mhlcBuilder) {
	hubX := center.x + sideSign*0.26*radius
	// Tail gearbox shaft.
	trim.AddCylinder(
		mhlcV3(center.x, center.y, center.z),
		mhlcV3(hubX, center.y, center.z),
		0.08*radius, 0.07*radius, 10, true, true,
	)
	// Hub cap.
	trim.AddCylinder(
		mhlcV3(hubX, center.y, center.z),
		mhlcV3(hubX+sideSign*0.09*radius, center.y, center.z),
		0.11*radius, 0.07*radius, 10, true, true,
	)

	bladeX := hubX + sideSign*0.04*radius
	for i := 0; i < blades; i++ {
		a := angleRad + float64(i)*2.0*math.Pi/float64(blades)
		midR := radius * 0.52
		cy := center.y + math.Cos(a)*midR
		cz := center.z + math.Sin(a)*midR
		trim.AddRotatedBox(
			mhlcV3(bladeX, cy, cz),
			mhlcV3(0.03*radius, radius*0.88, 0.14*radius),
			a, 0, 0,
		)
	}
}

func mhlcAddSkidGear(halfTrack, length, radius, zCenter, topY, topHalfW float64, trim *mhlcBuilder) {
	yTube := radius
	zFront := zCenter + length*0.44
	zBack := zCenter - length*0.50
	zTip := zCenter + length*0.54

	for _, side := range []float64{-1, 1} {
		x := side * halfTrack
		// Main horizontal skid tube.
		trim.AddCylinder(mhlcV3(x, yTube, zBack), mhlcV3(x, yTube, zFront), radius, radius, 12, true, true)
		// Upturned front sled tip.
		trim.AddCylinder(mhlcV3(x, yTube, zFront), mhlcV3(x, yTube+radius*3.8, zTip), radius, radius*0.85, 10, true, true)

		// Front and rear diagonal support struts connecting skid to fuselage belly.
		for _, sz := range []float64{zCenter + length*0.24, zCenter - length*0.24} {
			trim.AddCylinder(
				mhlcV3(x, yTube+radius*0.4, sz),
				mhlcV3(side*topHalfW, topY, sz),
				radius*0.78, radius*0.78, 10, true, true,
			)
		}
	}
}

func mhlcAddWheelGear(halfTrack, wheelR, wheelW, zCenter, topY, topHalfW float64, trim *mhlcBuilder) {
	for _, side := range []float64{-1, 1} {
		// Angled shock absorber strut.
		trim.AddCylinder(
			mhlcV3(side*topHalfW, topY, zCenter),
			mhlcV3(side*halfTrack, wheelR, zCenter),
			wheelR*0.22, wheelR*0.18, 10, true, true,
		)
		// Wheel tire cylinder along X axis.
		trim.AddCylinder(
			mhlcV3(side*halfTrack-wheelW*0.5, wheelR, zCenter),
			mhlcV3(side*halfTrack+wheelW*0.5, wheelR, zCenter),
			wheelR, wheelR, 16, true, true,
		)
	}
}

// --- Geometry Primitives & Builder ---

type mhlcVec3 struct {
	x, y, z float64
}

func mhlcV3(x, y, z float64) mhlcVec3 {
	return mhlcVec3{x: x, y: y, z: z}
}

func (v mhlcVec3) Add(o mhlcVec3) mhlcVec3 { return mhlcVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mhlcVec3) Sub(o mhlcVec3) mhlcVec3 { return mhlcVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mhlcVec3) Scale(s float64) mhlcVec3 { return mhlcVec3{v.x * s, v.y * s, v.z * s} }

func (v mhlcVec3) Dot(o mhlcVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mhlcVec3) Cross(o mhlcVec3) mhlcVec3 {
	return mhlcVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mhlcVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mhlcVec3) Norm() mhlcVec3 {
	l := v.Len()
	if l < mhlcEps {
		return mhlcVec3{0, 1, 0}
	}
	return mhlcVec3{v.x / l, v.y / l, v.z / l}
}

type mhlcStation struct {
	z     float64
	y     float64
	rx    float64
	ryTop float64
	ryBot float64
	pow   float64
}

type mhlcBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mhlcBuilder) AddVert(p, n mhlcVec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	n = n.Norm()
	b.pos = append(b.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mhlcBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mhlcBuilder) AddQuadFlat(p0, p1, p2, p3 mhlcVec3) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, 1, 0)
	v2 := b.AddVert(p2, n, 1, 1)
	v3 := b.AddVert(p3, n, 0, 1)
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mhlcBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddRotatedBox(mhlcV3(cx, cy, cz), mhlcV3(sx, sy, sz), 0, 0, 0)
}

func (b *mhlcBuilder) AddRotatedBox(center, size mhlcVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mhlcVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = mhlcRotateEuler(corners[i], rx, ry, rz).Add(center)
	}
	// Outward CCW faces.
	b.AddQuadFlat(corners[4], corners[5], corners[6], corners[7]) // +Z
	b.AddQuadFlat(corners[1], corners[0], corners[3], corners[2]) // -Z
	b.AddQuadFlat(corners[5], corners[1], corners[2], corners[6]) // +X
	b.AddQuadFlat(corners[0], corners[4], corners[7], corners[3]) // -X
	b.AddQuadFlat(corners[7], corners[6], corners[2], corners[3]) // +Y
	b.AddQuadFlat(corners[0], corners[1], corners[5], corners[4]) // -Y
}

func (b *mhlcBuilder) addLoftedHull(stations []mhlcStation, segs int, capFront, capBack bool) {
	if len(stations) < 2 || segs < 4 {
		return
	}
	rings := make([][]mhlcVec3, len(stations))
	for si, st := range stations {
		p := st.pow
		if p < 1.0 {
			p = 2.0
		}
		exp := 2.0 / p
		ring := make([]mhlcVec3, segs)
		for i := 0; i < segs; i++ {
			theta := float64(i) * 2.0 * math.Pi / float64(segs)
			ct := math.Cos(theta)
			stSin := math.Sin(theta)
			x := mhlcSign(ct) * math.Pow(math.Abs(ct), exp) * st.rx
			ry := st.ryTop
			if stSin < 0 {
				ry = st.ryBot
			}
			y := st.y + mhlcSign(stSin)*math.Pow(math.Abs(stSin), exp)*ry
			ring[i] = mhlcV3(x, y, st.z)
		}
		rings[si] = ring
	}

	// Check station Z ordering so side faces always wind outward.
	// When stations go from +Z (front) to -Z (back), (p10 - p00) is -Z and (p01 - p00) is +theta (CCW around +Z).
	// Wait: let's verify cross product:
	// At theta=0 (+X), p01 is (+X, +Y, z0), so (p01-p00) is +Y.
	// If z1 < z0, (p10-p00) is -Z.
	// (+Y) x (-Z) = -X (inward!). (-Z) x (+Y) = +X (outward!).
	// So if z1 < z0: quad(p00, p10, p11, p01) has (p10-p00) x (p11-p00) = (-Z) x (-Z + Y) = +X (outward!).
	zDecreasing := stations[len(stations)-1].z < stations[0].z

	for si := 0; si < len(stations)-1; si++ {
		r0 := rings[si]
		r1 := rings[si+1]
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			if zDecreasing {
				b.AddQuadFlat(r0[i], r1[i], r1[ni], r0[ni])
			} else {
				b.AddQuadFlat(r0[i], r0[ni], r1[ni], r1[i])
			}
		}
	}

	if capFront {
		st := stations[0]
		r := rings[0]
		center := mhlcV3(0, st.y, st.z)
		n := mhlcV3(0, 0, 1)
		if !zDecreasing {
			n = mhlcV3(0, 0, -1)
		}
		cIdx := b.AddVert(center, n, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			v0 := b.AddVert(r[i], n, float64(i)/float64(segs), 1)
			v1 := b.AddVert(r[ni], n, float64(i+1)/float64(segs), 1)
			if zDecreasing {
				b.AddTri(cIdx, v0, v1)
			} else {
				b.AddTri(cIdx, v1, v0)
			}
		}
	}

	if capBack {
		st := stations[len(stations)-1]
		r := rings[len(stations)-1]
		center := mhlcV3(0, st.y, st.z)
		n := mhlcV3(0, 0, -1)
		if !zDecreasing {
			n = mhlcV3(0, 0, 1)
		}
		cIdx := b.AddVert(center, n, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			v0 := b.AddVert(r[i], n, float64(i)/float64(segs), 0)
			v1 := b.AddVert(r[ni], n, float64(i+1)/float64(segs), 0)
			if zDecreasing {
				b.AddTri(cIdx, v1, v0)
			} else {
				b.AddTri(cIdx, v0, v1)
			}
		}
	}
}

func (b *mhlcBuilder) AddCylinder(p0, p1 mhlcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.Sub(p0)
	length := axis.Len()
	if length < mhlcEps || segs < 3 {
		return
	}
	w := axis.Scale(1.0 / length)
	u, v := mhlcOrthonormalBasis(w)

	ring0 := make([]mhlcVec3, segs)
	ring1 := make([]mhlcVec3, segs)
	for i := 0; i < segs; i++ {
		a := float64(i) * 2.0 * math.Pi / float64(segs)
		dir := u.Scale(math.Cos(a)).Add(v.Scale(math.Sin(a)))
		ring0[i] = p0.Add(dir.Scale(r0))
		ring1[i] = p1.Add(dir.Scale(r1))
	}

	// Since (u, v, w) is right-handed (u x v = w):
	// At a=0, dir=u, next dir moves toward +v, axis is +w.
	// (ring0[ni] - ring0[i]) is +v, (ring1[i] - ring0[i]) is +w.
	// (+v) x (+w) = +u (outward!).
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		b.AddQuadFlat(ring0[i], ring0[ni], ring1[ni], ring1[i])
	}

	if cap0 && r0 > mhlcEps {
		n := w.Scale(-1)
		cIdx := b.AddVert(p0, n, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			v0 := b.AddVert(ring0[i], n, 0.5+0.5*math.Cos(float64(i)*2*math.Pi/float64(segs)), 0.5+0.5*math.Sin(float64(i)*2*math.Pi/float64(segs)))
			v1 := b.AddVert(ring0[ni], n, 0.5+0.5*math.Cos(float64(ni)*2*math.Pi/float64(segs)), 0.5+0.5*math.Sin(float64(ni)*2*math.Pi/float64(segs)))
			b.AddTri(cIdx, v1, v0)
		}
	}

	if cap1 && r1 > mhlcEps {
		n := w
		cIdx := b.AddVert(p1, n, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			v0 := b.AddVert(ring1[i], n, 0.5+0.5*math.Cos(float64(i)*2*math.Pi/float64(segs)), 0.5+0.5*math.Sin(float64(i)*2*math.Pi/float64(segs)))
			v1 := b.AddVert(ring1[ni], n, 0.5+0.5*math.Cos(float64(ni)*2*math.Pi/float64(segs)), 0.5+0.5*math.Sin(float64(ni)*2*math.Pi/float64(segs)))
			b.AddTri(cIdx, v0, v1)
		}
	}
}

func (b *mhlcBuilder) AddTorusRing(center, axis mhlcVec3, majorR, minorR float64, segsMajor, segsMinor int) {
	if segsMajor < 6 || segsMinor < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	w := axis.Norm()
	u, v := mhlcOrthonormalBasis(w)

	grid := make([][]mhlcVec3, segsMajor)
	norms := make([][]mhlcVec3, segsMajor)
	for i := 0; i < segsMajor; i++ {
		theta := float64(i) * 2.0 * math.Pi / float64(segsMajor)
		radial := u.Scale(math.Cos(theta)).Add(v.Scale(math.Sin(theta)))
		ringCenter := center.Add(radial.Scale(majorR))
		grid[i] = make([]mhlcVec3, segsMinor)
		norms[i] = make([]mhlcVec3, segsMinor)
		for j := 0; j < segsMinor; j++ {
			phi := float64(j) * 2.0 * math.Pi / float64(segsMinor)
			n := radial.Scale(math.Cos(phi)).Add(w.Scale(math.Sin(phi))).Norm()
			grid[i][j] = ringCenter.Add(n.Scale(minorR))
			norms[i][j] = n
		}
	}

	// At theta=0, phi=0: radial=u, d/dtheta = +v, d/dphi = +w.
	// (+v) x (+w) = +u = outward normal!
	// So quad(i,j -> ni,j -> ni,nj -> i,nj) has (p[ni][j]-p[i][j]) x (p[i][nj]-p[i][j]) = (+v) x (+w) = +u (outward!).
	for i := 0; i < segsMajor; i++ {
		ni := (i + 1) % segsMajor
		u0 := float64(i) / float64(segsMajor)
		u1 := float64(i+1) / float64(segsMajor)
		for j := 0; j < segsMinor; j++ {
			nj := (j + 1) % segsMinor
			v0 := float64(j) / float64(segsMinor)
			v1 := float64(j+1) / float64(segsMinor)
			a := b.AddVert(grid[i][j], norms[i][j], u0, v0)
			c := b.AddVert(grid[ni][j], norms[ni][j], u1, v0)
			d := b.AddVert(grid[ni][nj], norms[ni][nj], u1, v1)
			e := b.AddVert(grid[i][nj], norms[i][nj], u0, v1)
			b.AddTri(a, c, d)
			b.AddTri(a, d, e)
		}
	}
}

func mhlcOrthonormalBasis(w mhlcVec3) (mhlcVec3, mhlcVec3) {
	up := mhlcV3(0, 1, 0)
	if math.Abs(w.Dot(up)) > 0.92 {
		up = mhlcV3(1, 0, 0)
	}
	u := up.Cross(w).Norm()
	v := w.Cross(u).Norm()
	return u, v
}

func mhlcRotateEuler(p mhlcVec3, rx, ry, rz float64) mhlcVec3 {
	// Z -> X -> Y intrinsic rotation.
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		p = mhlcVec3{x: p.x*c - p.y*s, y: p.x*s + p.y*c, z: p.z}
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		p = mhlcVec3{x: p.x, y: p.y*c - p.z*s, z: p.y*s + p.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		p = mhlcVec3{x: p.x*c + p.z*s, y: p.y, z: -p.x*s + p.z*c}
	}
	return p
}

func mhlcSign(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}

func mhlcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhlcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mhlcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhlcParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	val, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xff) / 255.0
	g := float64((val>>8)&0xff) / 255.0
	b := float64(val&0xff) / 255.0
	return [3]float64{
		mhlcSRGBToLinear(r),
		mhlcSRGBToLinear(g),
		mhlcSRGBToLinear(b),
	}, nil
}

func mhlcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhelicopter-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
