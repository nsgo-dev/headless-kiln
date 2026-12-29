package authorseamrepair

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
	mbcnDefaultStyle  = "scifi"
	mbcnDefaultHeight = 3.2
	mbcnDefaultRadius = 0.75
	mbcnDefaultSeed   = int64(1)
)

// MeshBeaconOptions configures BuildMeshBeacon and WriteMeshBeaconGLB.
type MeshBeaconOptions struct {
	Style     string
	Height    float64
	Radius    float64
	Active    bool
	Beam      bool
	BodyColor string
	TrimColor string
	GlowColor string
	Seed      int64
}

// DefaultMeshBeaconOptions returns the default procedural beacon generator options.
func DefaultMeshBeaconOptions() MeshBeaconOptions {
	return MeshBeaconOptions{
		Style:  mbcnDefaultStyle,
		Height: mbcnDefaultHeight,
		Radius: mbcnDefaultRadius,
		Active: true,
		Beam:   false,
		Seed:   mbcnDefaultSeed,
	}
}

// MeshBeaconReport summarizes a BuildMeshBeacon or WriteMeshBeaconGLB run.
type MeshBeaconReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Radius    float64    `json:"radius"`
	Active    bool       `json:"active"`
	Beam      bool       `json:"beam"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbcnStylePalette struct {
	bodyHex       string
	trimHex       string
	glowHex       string
	bodyMetallic  float32
	bodyRoughness float32
	trimMetallic  float32
	trimRoughness float32
	emissiveGain  float32
}

type mbcnNormalizedOpts struct {
	style     string
	height    float64
	radius    float64
	active    bool
	beam      bool
	bodyColor [3]float64
	trimColor [3]float64
	glowColor [3]float64
	palette   mbcnStylePalette
	seed      int64
}

func mbcnStyleDefaults(style string) (mbcnStylePalette, bool) {
	switch style {
	case "scifi":
		return mbcnStylePalette{
			bodyHex:       "#c8d0d8",
			trimHex:       "#363d46",
			glowHex:       "#22d8ff",
			bodyMetallic:  0.35,
			bodyRoughness: 0.45,
			trimMetallic:  0.80,
			trimRoughness: 0.35,
			emissiveGain:  2.8,
		}, true
	case "radio":
		return mbcnStylePalette{
			bodyHex:       "#c94032",
			trimHex:       "#d8dce0",
			glowHex:       "#ff2a1f",
			bodyMetallic:  0.55,
			bodyRoughness: 0.48,
			trimMetallic:  0.72,
			trimRoughness: 0.38,
			emissiveGain:  3.0,
		}, true
	case "buoy":
		return mbcnStylePalette{
			bodyHex:       "#d43528",
			trimHex:       "#e2e5e8",
			glowHex:       "#38f080",
			bodyMetallic:  0.15,
			bodyRoughness: 0.42,
			trimMetallic:  0.55,
			trimRoughness: 0.45,
			emissiveGain:  2.8,
		}, true
	case "pylon":
		return mbcnStylePalette{
			bodyHex:       "#3e4452",
			trimHex:       "#7f8a9e",
			glowHex:       "#a844ff",
			bodyMetallic:  0.25,
			bodyRoughness: 0.65,
			trimMetallic:  0.78,
			trimRoughness: 0.32,
			emissiveGain:  3.2,
		}, true
	case "signal":
		return mbcnStylePalette{
			bodyHex:       "#6f6a62",
			trimHex:       "#5b402a",
			glowHex:       "#ff6a18",
			bodyMetallic:  0.0,
			bodyRoughness: 0.86,
			trimMetallic:  0.0,
			trimRoughness: 0.82,
			emissiveGain:  3.0,
		}, true
	default:
		return mbcnStylePalette{}, false
	}
}

func mbcnNormalizeOptions(opts MeshBeaconOptions) (mbcnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbcnDefaultStyle
	}
	pal, ok := mbcnStyleDefaults(style)
	if !ok {
		return mbcnNormalizedOpts{}, fmt.Errorf("gen mesh beacon: unsupported style %q (want scifi, radio, buoy, pylon, or signal)", opts.Style)
	}
	if !mbcnIsFinite(opts.Height) || opts.Height <= 0 {
		return mbcnNormalizedOpts{}, fmt.Errorf("gen mesh beacon: height must be finite and > 0, got %v", opts.Height)
	}
	if !mbcnIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mbcnNormalizedOpts{}, fmt.Errorf("gen mesh beacon: radius must be finite and > 0, got %v", opts.Radius)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = pal.bodyHex
	}
	bodyColor, err := mbcnParseHexRGBLinear(bodyHex)
	if err != nil {
		return mbcnNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = pal.trimHex
	}
	trimColor, err := mbcnParseHexRGBLinear(trimHex)
	if err != nil {
		return mbcnNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = pal.glowHex
	}
	glowColor, err := mbcnParseHexRGBLinear(glowHex)
	if err != nil {
		return mbcnNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mbcnNormalizedOpts{
		style:     style,
		height:    opts.Height,
		radius:    opts.Radius,
		active:    opts.Active,
		beam:      opts.Beam,
		bodyColor: bodyColor,
		trimColor: trimColor,
		glowColor: glowColor,
		palette:   pal,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshBeacon constructs a deterministic procedural beacon scene model according to opts.
func BuildMeshBeacon(opts MeshBeaconOptions) (*scenemodel.Built, MeshBeaconReport, error) {
	cfg, err := mbcnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBeaconReport{}, err
	}

	rng := mbcnNewRNG(cfg.seed)
	body := &mbcnMeshBuilder{}
	trim := &mbcnMeshBuilder{}
	glow := &mbcnMeshBuilder{}
	beam := &mbcnMeshBuilder{}

	var beamBaseY, beamRadius float64
	switch cfg.style {
	case "scifi":
		beamBaseY, beamRadius = mbcnBuildSciFi(body, trim, glow, cfg, rng)
	case "radio":
		beamBaseY, beamRadius = mbcnBuildRadio(body, trim, glow, cfg, rng)
	case "buoy":
		beamBaseY, beamRadius = mbcnBuildBuoy(body, trim, glow, cfg, rng)
	case "pylon":
		beamBaseY, beamRadius = mbcnBuildPylon(body, trim, glow, cfg, rng)
	case "signal":
		beamBaseY, beamRadius = mbcnBuildSignal(body, trim, glow, cfg, rng)
	}

	if cfg.beam {
		beamTop := cfg.height + math.Max(cfg.height*2.2, 4.0)
		mbcnAddBeamPillar(beam, beamBaseY, beamTop, beamRadius, beamRadius*0.35, 10)
		mbcnAddBeamPillar(beam, beamBaseY, beamTop*0.92, beamRadius*0.42, beamRadius*0.12, 8)
	}

	// Ground all generated geometry so the lowest vertex sits exactly at Y = 0.
	builders := []*mbcnMeshBuilder{body, trim, glow, beam}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if mbcnIsFinite(minY) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	bodyMat := scenemodel.Material{
		Name: "beacon_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1.0,
		},
		Metallic:  cfg.palette.bodyMetallic,
		Roughness: cfg.palette.bodyRoughness,
	}
	trimMat := scenemodel.Material{
		Name: "beacon_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Metallic:  cfg.palette.trimMetallic,
		Roughness: cfg.palette.trimRoughness,
	}

	var glowMat scenemodel.Material
	if cfg.active {
		g := cfg.palette.emissiveGain
		glowMat = scenemodel.Material{
			Name: "beacon_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 1.0,
			},
			Metallic:  0.0,
			Roughness: 0.15,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * g,
				Y: float32(cfg.glowColor[1]) * g,
				Z: float32(cfg.glowColor[2]) * g,
			},
		}
	} else {
		glowMat = scenemodel.Material{
			Name: "beacon_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0] * 0.28),
				Y: float32(cfg.glowColor[1] * 0.28),
				Z: float32(cfg.glowColor[2] * 0.28),
				W: 1.0,
			},
			Metallic:  0.1,
			Roughness: 0.55,
		}
	}

	var beamMat scenemodel.Material
	if cfg.active {
		bg := cfg.palette.emissiveGain * 0.8
		beamMat = scenemodel.Material{
			Name: "beacon_beam",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 0.32,
			},
			Metallic:    0.0,
			Roughness:   0.1,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * bg,
				Y: float32(cfg.glowColor[1]) * bg,
				Z: float32(cfg.glowColor[2]) * bg,
			},
		}
	} else {
		beamMat = scenemodel.Material{
			Name: "beacon_beam",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0] * 0.35),
				Y: float32(cfg.glowColor[1] * 0.35),
				Z: float32(cfg.glowColor[2] * 0.35),
				W: 0.14,
			},
			Metallic:    0.0,
			Roughness:   0.4,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	}

	type mbcnPartSpec struct {
		builder *mbcnMeshBuilder
		mat     scenemodel.Material
	}
	specs := []mbcnPartSpec{
		{builder: body, mat: bodyMat},
		{builder: trim, mat: trimMat},
		{builder: glow, mat: glowMat},
		{builder: beam, mat: beamMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sp := range specs {
		if len(sp.builder.positions) == 0 || len(sp.builder.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.builder.positions,
			Normals:   sp.builder.normals,
			UVs:       sp.builder.uvs,
			Indices:   sp.builder.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     matID,
			MaterialID: matID,
			Material:   sp.mat,
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(sp.builder.indices) / 3
		pMin, pMax := mbcnComputeBounds(sp.builder.positions)
		for k := 0; k < 3; k++ {
			if pMin[k] < bMin[k] {
				bMin[k] = pMin[k]
			}
			if pMax[k] > bMax[k] {
				bMax[k] = pMax[k]
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("beacon")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBeaconReport{}, fmt.Errorf("gen mesh beacon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"beacon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "beacon",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBeaconReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Radius:    cfg.radius,
		Active:    cfg.active,
		Beam:      cfg.beam,
		Seed:      cfg.seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mbcnCleanVec3(bMin),
		BoundsMax: mbcnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBeaconGLB generates a procedural beacon mesh and writes it atomically to outPath.
func WriteMeshBeaconGLB(outPath string, opts MeshBeaconOptions) (MeshBeaconReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBeaconReport{}, errors.New("gen mesh beacon: output path is required")
	}

	built, rep, err := BuildMeshBeacon(opts)
	if err != nil {
		return MeshBeaconReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBeaconReport{}, fmt.Errorf("gen mesh beacon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBeaconReport{}, fmt.Errorf("gen mesh beacon: mkdir: %w", err)
	}
	if err := mbcnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBeaconReport{}, fmt.Errorf("gen mesh beacon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Sci-Fi Deployable Extraction / Waypoint Beacon
// ---------------------------------------------------------------------------

func mbcnBuildSciFi(body, trim, glow *mbcnMeshBuilder, cfg mbcnNormalizedOpts, rng *mbcnRNG) (float64, float64) {
	h := cfg.height
	r := cfg.radius
	legCount := 3 + int(rng.NextUint64()%2) // 3 or 4 splayed stabilizer legs
	yawOff := rng.Float64() * (2.0 * math.Pi / float64(legCount))

	coreR := r * 0.42
	// Splayed hydraulic stabilizer legs and footpads.
	for i := 0; i < legCount; i++ {
		ang := yawOff + float64(i)*2.0*math.Pi/float64(legCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		footX, footZ := r*0.88*ca, r*0.88*sa

		// Grounded hexagonal footpad.
		trim.AddFrustum(footX, footZ, 0, h*0.035, r*0.16, r*0.13, 6, ang, true, true)
		// Lower hydraulic piston strut.
		p0 := math3d.Vec3{X: float32(footX), Y: float32(h * 0.03), Z: float32(footZ)}
		pMid := math3d.Vec3{X: float32(r * 0.62 * ca), Y: float32(h * 0.17), Z: float32(r * 0.62 * sa)}
		pTop := math3d.Vec3{X: float32(coreR * 0.92 * ca), Y: float32(h * 0.30), Z: float32(coreR * 0.92 * sa)}
		trim.AddStrut(p0, pMid, r*0.055, r*0.05, 8)
		body.AddStrut(pMid, pTop, r*0.085, r*0.075, 8)
		// Secondary upper stabilizer arm.
		pBr := math3d.Vec3{X: float32(coreR * 0.88 * ca), Y: float32(h * 0.44), Z: float32(coreR * 0.88 * sa)}
		trim.AddStrut(pMid, pBr, r*0.035, r*0.032, 6)
	}

	// Central armored drop-pod chassis.
	trim.AddFrustum(0, 0, h*0.14, h*0.21, coreR*0.82, coreR*1.04, 8, yawOff, true, true)
	body.AddFrustum(0, 0, h*0.21, h*0.56, coreR*1.02, coreR*0.86, 8, yawOff, true, true)
	// Armor ribs around core housing.
	for i := 0; i < legCount; i++ {
		ang := yawOff + float64(i)*2.0*math.Pi/float64(legCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, rz := coreR*0.95*ca, coreR*0.95*sa
		trim.AddBox(rx, h*0.39, rz, r*0.10, h*0.30, r*0.14, -ang)
	}
	// Sloped armored shoulder cap and emitter collar.
	body.AddFrustum(0, 0, h*0.56, h*0.64, coreR*0.88, coreR*0.55, 8, yawOff, true, true)
	trim.AddFrustum(0, 0, h*0.64, h*0.68, coreR*0.56, coreR*0.44, 8, yawOff, true, true)

	// Glowing vertical status rings and central core emitter.
	ringHeights := []float64{0.31, 0.42, 0.53}
	for idx, frac := range ringHeights {
		rr := coreR * (1.03 - float64(idx)*0.06)
		glow.AddTorusRing(0, h*frac, 0, rr, r*0.034, 16, 8)
	}
	glow.AddFrustum(0, 0, h*0.61, h*0.65, coreR*0.60, coreR*0.54, 12, 0, true, true)

	// Telescoping comms antenna mast.
	trim.AddFrustum(0, 0, h*0.68, h*0.81, r*0.09, r*0.065, 8, 0, true, true)
	body.AddFrustum(0, 0, h*0.81, h*0.91, r*0.06, r*0.042, 8, 0, true, true)
	trim.AddFrustum(0, 0, h*0.91, h*0.975, r*0.036, r*0.022, 8, 0, true, true)
	// Radial comms fins near upper mast.
	for i := 0; i < 3; i++ {
		ang := yawOff + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		a := math3d.Vec3{X: float32(r * 0.04 * ca), Y: float32(h * 0.85), Z: float32(r * 0.04 * sa)}
		b := math3d.Vec3{X: float32(r * 0.24 * ca), Y: float32(h * 0.90), Z: float32(r * 0.24 * sa)}
		trim.AddStrut(a, b, r*0.018, r*0.012, 6)
	}
	// Glowing apex transmitter tip reaching exact h.
	glow.AddFrustum(0, 0, h*0.975, h, r*0.048, r*0.022, 10, 0, true, true)

	return h * 0.66, coreR * 0.45
}

// ---------------------------------------------------------------------------
// Style 2: Radio Open-Lattice Steel Communications / Watch Relay Tower
// ---------------------------------------------------------------------------

func mbcnBuildRadio(body, trim, glow *mbcnMeshBuilder, cfg mbcnNormalizedOpts, rng *mbcnRNG) (float64, float64) {
	h := cfg.height
	r := cfg.radius
	tiers := 4 + int(rng.NextUint64()%2) // 4 or 5 lattice bays
	topFrac := 0.84
	rBot := r * 0.92
	rTop := r * 0.22

	cornerPos := func(yFrac float64, idx int) math3d.Vec3 {
		t := yFrac / topFrac
		rad := rBot + (rTop-rBot)*t
		ang := math.Pi*0.25 + float64(idx)*math.Pi*0.5
		return math3d.Vec3{
			X: float32(rad * math.Cos(ang)),
			Y: float32(h * yFrac),
			Z: float32(rad * math.Sin(ang)),
		}
	}

	// Grounded concrete/steel footings and 4 tapered corner legs.
	for i := 0; i < 4; i++ {
		pBot := cornerPos(0, i)
		pTop := cornerPos(topFrac, i)
		trim.AddBox(float64(pBot.X), h*0.025, float64(pBot.Z), r*0.22, h*0.05, r*0.22, 0)
		body.AddStrut(pBot, pTop, r*0.052, r*0.032, 8)
	}

	// Horizontal bay girders and X cross-bracing on all 4 faces.
	for tier := 0; tier < tiers; tier++ {
		y0 := topFrac * float64(tier) / float64(tiers)
		y1 := topFrac * float64(tier+1) / float64(tiers)
		if tier == 0 {
			y0 = 0.04
		}
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			a0 := cornerPos(y0, side)
			b0 := cornerPos(y0, next)
			a1 := cornerPos(y1, side)
			b1 := cornerPos(y1, next)
			body.AddStrut(a1, b1, r*0.026, r*0.026, 6)
			trim.AddStrut(a0, b1, r*0.018, r*0.018, 6)
			trim.AddStrut(b0, a1, r*0.018, r*0.018, 6)
		}
	}

	// Upper equipment gallery collar & guardrail.
	trim.AddFrustum(0, 0, h*0.80, h*0.84, rTop*1.35, rTop*1.35, 8, math.Pi/8, true, true)
	body.AddTorusRing(0, h*0.865, 0, rTop*1.30, r*0.02, 12, 6)

	// Microwave dish array (2 or 3 dishes at seed-varied azimuths).
	dishCount := 2 + int(rng.NextUint64()%2)
	baseAz := rng.Float64() * 2.0 * math.Pi
	for d := 0; d < dishCount; d++ {
		az := baseAz + float64(d)*2.0*math.Pi/float64(dishCount)
		yFrac := 0.64 + float64(d)*0.07
		if yFrac > 0.78 {
			yFrac = 0.78
		}
		t := yFrac / topFrac
		rad := rBot + (rTop-rBot)*t
		mountR := rad*0.78 + r*0.12
		dx, dz := mountR*math.Cos(az), mountR*math.Sin(az)
		dy := h * yFrac

		// Mounting arm.
		trim.AddStrut(
			math3d.Vec3{X: float32(rad * 0.55 * math.Cos(az)), Y: float32(dy), Z: float32(rad * 0.55 * math.Sin(az))},
			math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)},
			r*0.026, r*0.022, 6,
		)
		// Dish bowl + feed horn.
		trim.addDish(dx, dy, dz, r*0.24, r*0.075, az, 0.12, 12)
		body.AddStrut(
			math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)},
			math3d.Vec3{X: float32(dx + r*0.14*math.Cos(az)), Y: float32(dy + r*0.02), Z: float32(dz + r*0.14*math.Sin(az))},
			r*0.018, r*0.012, 6,
		)
	}

	// Apex antenna mast and glowing red aviation obstruction light.
	trim.AddFrustum(0, 0, h*0.84, h*0.955, r*0.055, r*0.028, 8, 0, true, true)
	glow.AddFrustum(0, 0, h*0.955, h, r*0.068, r*0.042, 12, 0, true, true)

	return h * 0.96, r * 0.16
}

// ---------------------------------------------------------------------------
// Style 3: Maritime Floating Harbor / Channel Navigation Buoy
// ---------------------------------------------------------------------------

func mbcnBuildBuoy(body, trim, glow *mbcnMeshBuilder, cfg mbcnNormalizedOpts, rng *mbcnRNG) (float64, float64) {
	h := cfg.height
	r := cfg.radius
	yawOff := rng.Float64() * math.Pi * 0.5

	// Wide cylindrical float hull grounded at Y = 0.
	trim.AddFrustum(0, 0, 0, h*0.05, r*0.82, r*0.98, 16, 0, true, true)
	body.AddFrustum(0, 0, h*0.05, h*0.33, r, r, 16, 0, true, true)
	// Waterline rub-rail fender ring.
	trim.AddTorusRing(0, h*0.20, 0, r*1.01, r*0.045, 20, 8)
	// Sloped deck shoulder.
	body.AddFrustum(0, 0, h*0.33, h*0.40, r, r*0.72, 16, 0, true, true)
	trim.AddFrustum(0, 0, h*0.40, h*0.425, r*0.70, r*0.66, 16, 0, true, true)

	// Tapered 4-leg lattice cage tower.
	cageBot := 0.41
	cageTop := 0.81
	rBot := r * 0.56
	rTop := r * 0.24
	cagePos := func(yFrac float64, idx int) math3d.Vec3 {
		t := (yFrac - cageBot) / (cageTop - cageBot)
		rad := rBot + (rTop-rBot)*t
		ang := yawOff + float64(idx)*math.Pi*0.5
		return math3d.Vec3{
			X: float32(rad * math.Cos(ang)),
			Y: float32(h * yFrac),
			Z: float32(rad * math.Sin(ang)),
		}
	}

	for i := 0; i < 4; i++ {
		trim.AddStrut(cagePos(cageBot, i), cagePos(cageTop, i), r*0.042, r*0.032, 8)
	}
	cageTiers := 3
	for tier := 0; tier < cageTiers; tier++ {
		y0 := cageBot + (cageTop-cageBot)*float64(tier)/float64(cageTiers)
		y1 := cageBot + (cageTop-cageBot)*float64(tier+1)/float64(cageTiers)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			a0 := cagePos(y0, side)
			b0 := cagePos(y0, next)
			a1 := cagePos(y1, side)
			b1 := cagePos(y1, next)
			trim.AddStrut(a1, b1, r*0.024, r*0.024, 6)
			trim.AddStrut(a0, b1, r*0.018, r*0.018, 6)
			trim.AddStrut(b0, a1, r*0.018, r*0.018, 6)
		}
	}

	// Daymark / radar reflector plates on two opposite faces.
	for i := 0; i < 2; i++ {
		ang := yawOff + float64(i)*math.Pi + math.Pi*0.25
		plateR := (rBot + rTop) * 0.48
		body.AddBox(plateR*math.Cos(ang), h*0.61, plateR*math.Sin(ang), r*0.30, h*0.14, r*0.04, -ang)
	}

	// Top lantern gallery deck and glowing Fresnel navigation lantern.
	trim.AddFrustum(0, 0, h*0.81, h*0.84, rTop*1.45, rTop*1.45, 12, 0, true, true)
	glow.AddFrustum(0, 0, h*0.84, h*0.945, rTop*0.88, rTop*0.82, 14, 0, true, true)
	// Protective lantern cage ribs.
	for i := 0; i < 4; i++ {
		ang := yawOff + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		trim.AddStrut(
			math3d.Vec3{X: float32(rTop * 1.10 * ca), Y: float32(h * 0.84), Z: float32(rTop * 1.10 * sa)},
			math3d.Vec3{X: float32(rTop * 1.05 * ca), Y: float32(h * 0.95), Z: float32(rTop * 1.05 * sa)},
			r*0.016, r*0.016, 6,
		)
	}
	// Conical weather cap reaching exact h.
	body.AddFrustum(0, 0, h*0.945, h, rTop*1.25, 0, 12, 0, true, false)

	return h * 0.90, rTop * 0.85
}

// ---------------------------------------------------------------------------
// Style 4: Alien / Arcane Hovering Crystal-Core Capture-Point Pylon
// ---------------------------------------------------------------------------

func mbcnBuildPylon(body, trim, glow *mbcnMeshBuilder, cfg mbcnNormalizedOpts, rng *mbcnRNG) (float64, float64) {
	h := cfg.height
	r := cfg.radius
	yawOff := rng.Float64() * (2.0 * math.Pi / 3.0)

	// Grounded stepped hexagonal ritual pedestal.
	body.AddFrustum(0, 0, 0, h*0.075, r, r*0.92, 6, yawOff, true, true)
	trim.AddFrustum(0, 0, h*0.075, h*0.13, r*0.80, r*0.66, 6, yawOff, true, true)
	glow.AddTorusRing(0, h*0.135, 0, r*0.56, r*0.032, 18, 8)

	// 3 angled metallic/stone containment fins flanking the hovering core.
	for i := 0; i < 3; i++ {
		ang := yawOff + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(r * 0.78 * ca), Y: float32(h * 0.08), Z: float32(r * 0.78 * sa)}
		p1 := math3d.Vec3{X: float32(r * 0.92 * ca), Y: float32(h * 0.50), Z: float32(r * 0.92 * sa)}
		p2 := math3d.Vec3{X: float32(r * 0.44 * ca), Y: float32(h * 0.95), Z: float32(r * 0.44 * sa)}

		body.AddStrut(p0, p1, r*0.15, r*0.13, 6)
		body.AddStrut(p1, p2, r*0.13, r*0.065, 6)
		// Inner metallic conduit spine.
		c0 := math3d.Vec3{X: float32(r * 0.64 * ca), Y: float32(h * 0.14), Z: float32(r * 0.64 * sa)}
		c1 := math3d.Vec3{X: float32(r * 0.74 * ca), Y: float32(h * 0.50), Z: float32(r * 0.74 * sa)}
		c2 := math3d.Vec3{X: float32(r * 0.34 * ca), Y: float32(h * 0.90), Z: float32(r * 0.34 * sa)}
		trim.AddStrut(c0, c1, r*0.052, r*0.048, 6)
		trim.AddStrut(c1, c2, r*0.048, r*0.032, 6)
	}

	// Hovering faceted crystal core.
	crystalYaw := yawOff + 0.35 + rng.Float64()*0.4
	glow.addOctaCrystal(0, h*0.54, 0, r*0.30, h*0.28, h*0.24, r*0.30, 6, crystalYaw)

	// Orbiting minor crystal shards.
	for i := 0; i < 3; i++ {
		ang := crystalYaw + math.Pi/3.0 + float64(i)*2.0*math.Pi/3.0
		sy := h * (0.46 + 0.08*float64(i%2))
		sr := r * 0.48
		glow.addOctaCrystal(sr*math.Cos(ang), sy, sr*math.Sin(ang), r*0.075, h*0.09, h*0.08, r*0.075, 5, ang)
	}

	// Glowing energy rings around core and crown.
	glow.AddTorusRing(0, h*0.38, 0, r*0.56, r*0.026, 20, 8)
	glow.AddTorusRing(0, h*0.72, 0, r*0.52, r*0.026, 20, 8)
	glow.AddTorusRing(0, h*0.97, 0, r*0.34, r*0.030, 18, 8)

	return h * 0.82, r * 0.34
}

// ---------------------------------------------------------------------------
// Style 5: Medieval Mountaintop Stone Signal-Fire Watch Beacon
// ---------------------------------------------------------------------------

func mbcnBuildSignal(body, trim, glow *mbcnMeshBuilder, cfg mbcnNormalizedOpts, rng *mbcnRNG) (float64, float64) {
	h := cfg.height
	r := cfg.radius

	// Stepped dry-stone mountaintop foundation platform grounded at Y = 0.
	body.AddFrustum(0, 0, 0, h*0.18, r, r*0.92, 8, math.Pi/8, true, true)
	body.AddFrustum(0, 0, h*0.18, h*0.34, r*0.84, r*0.76, 8, math.Pi/8, true, true)

	// 4 corner stone cairn bollards.
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		bx, bz := r*0.78*math.Cos(ang), r*0.78*math.Sin(ang)
		body.AddFrustum(bx, bz, h*0.16, h*0.44, r*0.13, r*0.10, 6, ang, true, true)
	}

	// Crisscross log-cabin timber platform crib.
	cribLayers := 4
	logR := math.Max(r*0.075, h*0.034) // thick enough for every layer to rest on the one below
	cribSpan := r * 0.62
	for layer := 0; layer < cribLayers; layer++ {
		y := h*0.36 + float64(layer)*(h*0.065)
		span := cribSpan * (1.0 - float64(layer)*0.04)
		if layer%2 == 0 {
			for _, s := range []float64{-1, 1} {
				trim.AddStrut(
					math3d.Vec3{X: float32(-span), Y: float32(y), Z: float32(s * span * 0.78)},
					math3d.Vec3{X: float32(span), Y: float32(y), Z: float32(s * span * 0.78)},
					logR, logR, 7,
				)
			}
		} else {
			for _, s := range []float64{-1, 1} {
				trim.AddStrut(
					math3d.Vec3{X: float32(s * span * 0.78), Y: float32(y), Z: float32(-span)},
					math3d.Vec3{X: float32(s * span * 0.78), Y: float32(y), Z: float32(span)},
					logR, logR, 7,
				)
			}
		}
	}

	// Stone/iron brazier fire-ring collar on top of crib.
	body.AddFrustum(0, 0, h*0.57, h*0.64, r*0.56, r*0.60, 10, 0, true, true)

	// Stacked firewood logs leaning into a signal-fire pyramid.
	logCount := 7 + int(rng.NextUint64()%3)
	for i := 0; i < logCount; i++ {
		ang := float64(i)*2.0*math.Pi/float64(logCount) + rng.Float64()*0.18
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{X: float32(r * 0.48 * ca), Y: float32(h * 0.61), Z: float32(r * 0.48 * sa)}
		p1 := math3d.Vec3{X: float32(r * 0.08 * ca), Y: float32(h * (0.79 + rng.Float64()*0.05)), Z: float32(r * 0.08 * sa)}
		trim.AddStrut(p0, p1, r*0.055, r*0.042, 6)
	}

	// Glowing ember bed and stylized signal-fire flames reaching h.
	glow.AddFrustum(0, 0, h*0.62, h*0.69, r*0.44, r*0.32, 10, 0, true, true)
	// Central main flame spire.
	glow.addOctaCrystal(0, h*0.77, 0, r*0.24, h*0.23, h*0.12, r*0.24, 6, rng.Float64()*math.Pi)
	// Surrounding secondary flame tongues.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + rng.Float64()*0.35
		fr := r * 0.20
		fh := h * (0.14 + rng.Float64()*0.06)
		glow.addOctaCrystal(fr*math.Cos(ang), h*0.74, fr*math.Sin(ang), r*0.13, fh, h*0.08, r*0.13, 5, ang)
	}

	return h * 0.72, r * 0.34
}

// ---------------------------------------------------------------------------
// Procedural Geometry Builder Helpers (Outward Unit Normals & Clean UVs)
// ---------------------------------------------------------------------------

type mbcnMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbcnMeshBuilder) AddVert(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, n)
	b.uvs = append(b.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (b *mbcnMeshBuilder) AddFlatQuad(p0, p1, p2, p3 math3d.Vec3) {
	nx, ny, nz := mbcnTriNormal(p0, p1, p2)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	i0 := b.AddVert(p0, n, 0, 0)
	i1 := b.AddVert(p1, n, 1, 0)
	i2 := b.AddVert(p2, n, 1, 1)
	i3 := b.AddVert(p3, n, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mbcnMeshBuilder) AddFlatTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 [2]float32) {
	nx, ny, nz := mbcnTriNormal(p0, p1, p2)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	i0 := b.AddVert(p0, n, uv0[0], uv0[1])
	i1 := b.AddVert(p1, n, uv1[0], uv1[1])
	i2 := b.AddVert(p2, n, uv2[0], uv2[1])
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mbcnMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) math3d.Vec3 {
		wx := lx*cosY + lz*sinY + cx
		wy := ly + cy
		wz := -lx*sinY + lz*cosY + cz
		return math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)}
	}
	v000 := pt(-hx, -hy, -hz)
	v100 := pt(hx, -hy, -hz)
	v110 := pt(hx, hy, -hz)
	v010 := pt(-hx, hy, -hz)
	v001 := pt(-hx, -hy, hz)
	v101 := pt(hx, -hy, hz)
	v111 := pt(hx, hy, hz)
	v011 := pt(-hx, hy, hz)

	// Outward CCW faces.
	b.AddFlatQuad(v001, v101, v111, v011) // +Z
	b.AddFlatQuad(v100, v000, v010, v110) // -Z
	b.AddFlatQuad(v101, v100, v110, v111) // +X
	b.AddFlatQuad(v000, v001, v011, v010) // -X
	b.AddFlatQuad(v011, v111, v110, v010) // +Y
	b.AddFlatQuad(v000, v100, v101, v001) // -Y
}

func (b *mbcnMeshBuilder) AddFrustum(cx, cz, y0, y1, r0, r1 float64, sides int, yawOff float64, capBot, capTop bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	// Outward radial slope normal magnitude.
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	nySlope := dr / slopeLen
	nrSlope := dy / slopeLen

	for i := 0; i < sides; i++ {
		t0 := yawOff + float64(i)*2.0*math.Pi/float64(sides)
		t1 := yawOff + float64(i+1)*2.0*math.Pi/float64(sides)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)

		p0 := math3d.Vec3{X: float32(cx + r0*c0), Y: float32(y0), Z: float32(cz + r0*s0)}
		p1 := math3d.Vec3{X: float32(cx + r0*c1), Y: float32(y0), Z: float32(cz + r0*s1)}

		n0 := math3d.Vec3{X: float32(c0 * nrSlope), Y: float32(nySlope), Z: float32(s0 * nrSlope)}
		n1 := math3d.Vec3{X: float32(c1 * nrSlope), Y: float32(nySlope), Z: float32(s1 * nrSlope)}

		if r1 <= 1e-7 {
			// Cone apex: single outward triangle per side.
			tm := 0.5 * (t0 + t1)
			nm := math3d.Vec3{X: float32(math.Cos(tm) * nrSlope), Y: float32(nySlope), Z: float32(math.Sin(tm) * nrSlope)}
			apex := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}
			i0 := b.AddVert(p0, n0, u0, 0)
			iApex := b.AddVert(apex, nm, 0.5*(u0+u1), 1)
			i1 := b.AddVert(p1, n1, u1, 0)
			b.indices = append(b.indices, i0, iApex, i1)
		} else {
			p2 := math3d.Vec3{X: float32(cx + r1*c1), Y: float32(y1), Z: float32(cz + r1*s1)}
			p3 := math3d.Vec3{X: float32(cx + r1*c0), Y: float32(y1), Z: float32(cz + r1*s0)}
			i0 := b.AddVert(p0, n0, u0, 0)
			i1 := b.AddVert(p1, n1, u1, 0)
			i2 := b.AddVert(p2, n1, u1, 1)
			i3 := b.AddVert(p3, n0, u0, 1)
			// Outward CCW winding: (p0, p3, p2) and (p0, p2, p1).
			b.indices = append(b.indices, i0, i3, i2, i0, i2, i1)
		}
	}

	if capBot && r0 > 1e-7 {
		nBot := math3d.Vec3{X: 0, Y: -1, Z: 0}
		cIdx := b.AddVert(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, nBot, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			t0 := yawOff + float64(i)*2.0*math.Pi/float64(sides)
			t1 := yawOff + float64(i+1)*2.0*math.Pi/float64(sides)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			i0 := b.AddVert(math3d.Vec3{X: float32(cx + r0*c0), Y: float32(y0), Z: float32(cz + r0*s0)}, nBot, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			i1 := b.AddVert(math3d.Vec3{X: float32(cx + r0*c1), Y: float32(y0), Z: float32(cz + r0*s1)}, nBot, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			b.indices = append(b.indices, cIdx, i0, i1)
		}
	}

	if capTop && r1 > 1e-7 {
		nTop := math3d.Vec3{X: 0, Y: 1, Z: 0}
		cIdx := b.AddVert(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, nTop, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			t0 := yawOff + float64(i)*2.0*math.Pi/float64(sides)
			t1 := yawOff + float64(i+1)*2.0*math.Pi/float64(sides)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			i0 := b.AddVert(math3d.Vec3{X: float32(cx + r1*c0), Y: float32(y1), Z: float32(cz + r1*s0)}, nTop, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			i1 := b.AddVert(math3d.Vec3{X: float32(cx + r1*c1), Y: float32(y1), Z: float32(cz + r1*s1)}, nTop, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			b.indices = append(b.indices, cIdx, i1, i0)
		}
	}
}

func (b *mbcnMeshBuilder) AddStrut(a, e math3d.Vec3, r0, r1 float64, sides int) {
	if sides < 3 {
		return
	}
	dx := float64(e.X - a.X)
	dy := float64(e.Y - a.Y)
	dz := float64(e.Z - a.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-7 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Build right-handed orthonormal basis (bx, by, bz) x (cx, cy, cz) = (ux, uy, uz).
	var refX, refY, refZ float64
	if math.Abs(uy) < 0.9 {
		refY = 1
	} else {
		refX = 1
	}
	bx, by, bz := mbcnNormalize3(mbcnCross3(refX, refY, refZ, ux, uy, uz))
	cx, cy, cz := mbcnNormalize3(mbcnCross3(ux, uy, uz, bx, by, bz))

	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nuSlope := dr / slopeLen
	nrSlope := length / slopeLen

	ringPt := func(base math3d.Vec3, rad, ang float64) (math3d.Vec3, float64, float64, float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := bx*ca + cx*sa
		ry := by*ca + cy*sa
		rz := bz*ca + cz*sa
		p := math3d.Vec3{
			X: base.X + float32(rad*rx),
			Y: base.Y + float32(rad*ry),
			Z: base.Z + float32(rad*rz),
		}
		return p, rx, ry, rz
	}

	for i := 0; i < sides; i++ {
		t0 := float64(i) * 2.0 * math.Pi / float64(sides)
		t1 := float64(i+1) * 2.0 * math.Pi / float64(sides)
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)

		p0, r0x, r0y, r0z := ringPt(a, r0, t0)
		p1, r1x, r1y, r1z := ringPt(a, r0, t1)
		p2, _, _, _ := ringPt(e, r1, t1)
		p3, _, _, _ := ringPt(e, r1, t0)

		n0x, n0y, n0z := mbcnNormalize3(r0x*nrSlope+ux*nuSlope, r0y*nrSlope+uy*nuSlope, r0z*nrSlope+uz*nuSlope)
		n1x, n1y, n1z := mbcnNormalize3(r1x*nrSlope+ux*nuSlope, r1y*nrSlope+uy*nuSlope, r1z*nrSlope+uz*nuSlope)
		n0 := math3d.Vec3{X: float32(n0x), Y: float32(n0y), Z: float32(n0z)}
		n1 := math3d.Vec3{X: float32(n1x), Y: float32(n1y), Z: float32(n1z)}

		// Since (b, c, u) is right-handed, as angle increases from b toward c,
		// tangent is +c and axis is +u; (+c) x (+u) = +b (outward).
		i0 := b.AddVert(p0, n0, u0, 0)
		i1 := b.AddVert(p1, n1, u1, 0)
		i2 := b.AddVert(p2, n1, u1, 1)
		i3 := b.AddVert(p3, n0, u0, 1)
		b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
	}

	// End caps.
	nStart := math3d.Vec3{X: float32(-ux), Y: float32(-uy), Z: float32(-uz)}
	nEnd := math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)}
	cStart := b.AddVert(a, nStart, 0.5, 0.5)
	cEnd := b.AddVert(e, nEnd, 0.5, 0.5)
	for i := 0; i < sides; i++ {
		t0 := float64(i) * 2.0 * math.Pi / float64(sides)
		t1 := float64(i+1) * 2.0 * math.Pi / float64(sides)
		p0, _, _, _ := ringPt(a, r0, t0)
		p1, _, _, _ := ringPt(a, r0, t1)
		q0, _, _, _ := ringPt(e, r1, t0)
		q1, _, _, _ := ringPt(e, r1, t1)

		is0 := b.AddVert(p0, nStart, float32(0.5+0.5*math.Cos(t0)), float32(0.5+0.5*math.Sin(t0)))
		is1 := b.AddVert(p1, nStart, float32(0.5+0.5*math.Cos(t1)), float32(0.5+0.5*math.Sin(t1)))
		b.indices = append(b.indices, cStart, is1, is0)

		ie0 := b.AddVert(q0, nEnd, float32(0.5+0.5*math.Cos(t0)), float32(0.5+0.5*math.Sin(t0)))
		ie1 := b.AddVert(q1, nEnd, float32(0.5+0.5*math.Cos(t1)), float32(0.5+0.5*math.Sin(t1)))
		b.indices = append(b.indices, cEnd, ie0, ie1)
	}
}

func (b *mbcnMeshBuilder) AddTorusRing(cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 3 || tubeSegs < 3 {
		return
	}
	ptAndNorm := func(u, v float64) (math3d.Vec3, math3d.Vec3) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		p := math3d.Vec3{
			X: float32(cx + r*cu),
			Y: float32(cy + minorR*sv),
			Z: float32(cz + r*su),
		}
		n := math3d.Vec3{
			X: float32(cv * cu),
			Y: float32(sv),
			Z: float32(cv * su),
		}
		return p, n
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) * 2.0 * math.Pi / float64(segs)
		u1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		fu0 := float32(i) / float32(segs)
		fu1 := float32(i+1) / float32(segs)
		for j := 0; j < tubeSegs; j++ {
			v0 := float64(j) * 2.0 * math.Pi / float64(tubeSegs)
			v1 := float64(j+1) * 2.0 * math.Pi / float64(tubeSegs)
			fv0 := float32(j) / float32(tubeSegs)
			fv1 := float32(j+1) / float32(tubeSegs)

			p00, n00 := ptAndNorm(u0, v0)
			p10, n10 := ptAndNorm(u1, v0)
			p11, n11 := ptAndNorm(u1, v1)
			p01, n01 := ptAndNorm(u0, v1)

			i00 := b.AddVert(p00, n00, fu0, fv0)
			i10 := b.AddVert(p10, n10, fu1, fv0)
			i11 := b.AddVert(p11, n11, fu1, fv1)
			i01 := b.AddVert(p01, n01, fu0, fv1)
			// Verify outward winding: du = (0,0,+1) at u=0, dv = (0,+1,0) at v=0 -> dv x du = (+1,0,0) = +n!
			b.indices = append(b.indices, i00, i01, i11, i00, i11, i10)
		}
	}
}

func (b *mbcnMeshBuilder) addOctaCrystal(cx, cy, cz, rx, ryTop, ryBot, rz float64, sides int, yaw float64) {
	if sides < 3 {
		return
	}
	top := math3d.Vec3{X: float32(cx), Y: float32(cy + ryTop), Z: float32(cz)}
	bot := math3d.Vec3{X: float32(cx), Y: float32(cy - ryBot), Z: float32(cz)}
	for i := 0; i < sides; i++ {
		t0 := yaw + float64(i)*2.0*math.Pi/float64(sides)
		t1 := yaw + float64(i+1)*2.0*math.Pi/float64(sides)
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)
		p0 := math3d.Vec3{X: float32(cx + rx*math.Cos(t0)), Y: float32(cy), Z: float32(cz + rz*math.Sin(t0))}
		p1 := math3d.Vec3{X: float32(cx + rx*math.Cos(t1)), Y: float32(cy), Z: float32(cz + rz*math.Sin(t1))}
		// Outward upper facet: (p0, top, p1); outward lower facet: (p0, p1, bot).
		b.AddFlatTri(p0, top, p1, [2]float32{u0, 0.5}, [2]float32{0.5 * (u0 + u1), 1}, [2]float32{u1, 0.5})
		b.AddFlatTri(p0, p1, bot, [2]float32{u0, 0.5}, [2]float32{u1, 0.5}, [2]float32{0.5 * (u0 + u1), 0})
	}
}

func (b *mbcnMeshBuilder) addDish(cx, cy, cz, radius, depth, azimuth, pitch float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	// Local dish axis points along +D = (cos(az)*cos(pitch), sin(pitch), sin(az)*cos(pitch)).
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	ca, sa := math.Cos(azimuth), math.Sin(azimuth)
	dx, dy, dz := ca*cp, sp, sa*cp
	// Right-handed basis (rx, ry, rz) x (ux, uy, uz) = (dx, dy, dz).
	rx, ry, rz := mbcnNormalize3(mbcnCross3(0, 1, 0, dx, dy, dz))
	ux, uy, uz := mbcnNormalize3(mbcnCross3(dx, dy, dz, rx, ry, rz))

	toWorld := func(lr, lu, ld float64) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(cx + lr*rx + lu*ux + ld*dx),
			Y: float32(cy + lr*ry + lu*uy + ld*dy),
			Z: float32(cz + lr*rz + lu*uz + ld*dz),
		}
	}

	thick := depth * 0.25
	frontCenter := toWorld(0, 0, 0)
	backCenter := toWorld(0, 0, -thick)
	for i := 0; i < segs; i++ {
		t0 := float64(i) * 2.0 * math.Pi / float64(segs)
		t1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		f0 := toWorld(radius*math.Cos(t0), radius*math.Sin(t0), depth)
		f1 := toWorld(radius*math.Cos(t1), radius*math.Sin(t1), depth)
		k0 := toWorld(radius*math.Cos(t0), radius*math.Sin(t0), depth-thick)
		k1 := toWorld(radius*math.Cos(t1), radius*math.Sin(t1), depth-thick)

		// Front concave bowl faces +D: (frontCenter, f0, f1) since r x u = +d.
		b.AddFlatTri(frontCenter, f0, f1, [2]float32{0.5, 0.5}, [2]float32{u0, 1}, [2]float32{u1, 1})
		// Back convex shell faces -D: (backCenter, k1, k0).
		b.AddFlatTri(backCenter, k1, k0, [2]float32{0.5, 0.5}, [2]float32{u1, 0}, [2]float32{u0, 0})
		// Outer rim connects front to back facing radially outward.
		b.AddFlatQuad(f0, k0, k1, f1)
	}
}

func mbcnAddBeamPillar(b *mbcnMeshBuilder, y0, y1, r0, r1 float64, sides int) {
	b.AddFrustum(0, 0, y0, y1, r0, r1, sides, 0, false, false)
}

// ---------------------------------------------------------------------------
// Math, Color, RNG, and Atomic File I/O Helpers
// ---------------------------------------------------------------------------

type mbcnRNG struct {
	state uint64
}

func mbcnNewRNG(seed int64) *mbcnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbcnRNG{state: s}
}

func (r *mbcnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbcnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mbcnCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mbcnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbcnTriNormal(p0, p1, p2 math3d.Vec3) (float64, float64, float64) {
	e1x := float64(p1.X - p0.X)
	e1y := float64(p1.Y - p0.Y)
	e1z := float64(p1.Z - p0.Z)
	e2x := float64(p2.X - p0.X)
	e2y := float64(p2.Y - p0.Y)
	e2z := float64(p2.Z - p0.Z)
	return mbcnNormalize3(mbcnCross3(e1x, e1y, e1z, e2x, e2y, e2z))
}

func mbcnComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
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
	return bMin, bMax
}

func mbcnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbcnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbcnCleanZero(v[0]), mbcnCleanZero(v[1]), mbcnCleanZero(v[2])}
}

func mbcnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbcnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbcnSRGBToLinear(float64(r) / 255.0),
		mbcnSRGBToLinear(float64(g) / 255.0),
		mbcnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbcnSRGBToLinear(c float64) float64 {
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

func mbcnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbeacon-*.tmp")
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
