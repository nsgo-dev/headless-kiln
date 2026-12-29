package authormeshshrinkwrap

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mrrcDefaultPreset     = "loop"
	mrrcDefaultLength     = 36.0
	mrrcDefaultHeight     = 14.0
	mrrcDefaultLoopRadius = 6.5
	mrrcDefaultTrackWidth = 1.25
	mrrcDefaultCars       = 4
	mrrcDefaultSupports   = 8
	mrrcDefaultSegments   = 96
	mrrcDefaultSeed       = int64(1)

	mrrcMinCars     = 0
	mrrcMaxCars     = 12
	mrrcMinSupports = 2
	mrrcMaxSupports = 32
	mrrcMinSegments = 24
	mrrcMaxSegments = 256
)

// MeshRollercoasterOptions configures BuildMeshRollercoaster and WriteMeshRollercoasterGLB.
type MeshRollercoasterOptions struct {
	Preset       string
	Length       float64
	Height       float64
	LoopRadius   float64
	TrackWidth   float64
	Cars         int
	Supports     int
	Segments     int
	Seed         int64
	RailColor    string
	SupportColor string
	CarColor     string
	FooterColor  string
	LightColor   string
}

// DefaultMeshRollercoasterOptions returns default options for the procedural roller-coaster generator.
func DefaultMeshRollercoasterOptions() MeshRollercoasterOptions {
	return MeshRollercoasterOptions{
		Preset:     mrrcDefaultPreset,
		Length:     mrrcDefaultLength,
		Height:     mrrcDefaultHeight,
		LoopRadius: mrrcDefaultLoopRadius,
		TrackWidth: mrrcDefaultTrackWidth,
		Cars:       mrrcDefaultCars,
		Supports:   mrrcDefaultSupports,
		Segments:   mrrcDefaultSegments,
		Seed:       mrrcDefaultSeed,
	}
}

// MeshRollercoasterPresets returns the supported roller-coaster preset names in canonical order.
func MeshRollercoasterPresets() []string {
	return []string{"loop", "wooden", "corkscrew", "minetrain", "cyberpunk"}
}

// MeshRollercoasterReport summarizes a BuildMeshRollercoaster or WriteMeshRollercoasterGLB run.
type MeshRollercoasterReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Height      float64    `json:"height"`
	LoopRadius  float64    `json:"loopRadius"`
	TrackWidth  float64    `json:"trackWidth"`
	Cars        int        `json:"cars"`
	Supports    int        `json:"supports"`
	Segments    int        `json:"segments"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrrcPalette struct {
	rail    string
	support string
	car     string
	footer  string
	light   string
}

func mrrcPresetPalette(preset string) mrrcPalette {
	switch preset {
	case "wooden":
		return mrrcPalette{
			rail:    "#6e757c",
			support: "#e8e3d5",
			car:     "#c83228",
			footer:  "#8b8d8f",
			light:   "#ffd97a",
		}
	case "corkscrew":
		return mrrcPalette{
			rail:    "#1e88c8",
			support: "#e0e4e8",
			car:     "#f0b429",
			footer:  "#7d8287",
			light:   "#fff0b8",
		}
	case "minetrain":
		return mrrcPalette{
			rail:    "#585c60",
			support: "#7a583b",
			car:     "#5b3a24",
			footer:  "#73685c",
			light:   "#ffaa3b",
		}
	case "cyberpunk":
		return mrrcPalette{
			rail:    "#1f2430",
			support: "#181d28",
			car:     "#232938",
			footer:  "#2b303c",
			light:   "#ff2ad4",
		}
	default: // "loop"
		return mrrcPalette{
			rail:    "#d92b2b",
			support: "#2c5f9e",
			car:     "#f4c430",
			footer:  "#8a8e94",
			light:   "#fff2c2",
		}
	}
}

type mrrcNormalizedOpts struct {
	preset       string
	length       float64
	height       float64
	loopRadius   float64
	trackWidth   float64
	cars         int
	supports     int
	segments     int
	seed         int64
	railColor    [3]float64
	supportColor [3]float64
	carColor     [3]float64
	footerColor  [3]float64
	lightColor   [3]float64
}

func mrrcNormalizeOptions(opts MeshRollercoasterOptions) (mrrcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mrrcDefaultPreset
	}
	switch preset {
	case "loop", "wooden", "corkscrew", "minetrain", "cyberpunk":
	default:
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: unsupported preset %q (want loop, wooden, corkscrew, minetrain, or cyberpunk)", opts.Preset)
	}

	if !mrrcIsFinite(opts.Length) || opts.Length <= 0 {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: length must be finite and > 0, got %v", opts.Length)
	}
	if !mrrcIsFinite(opts.Height) || opts.Height <= 0 {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: height must be finite and > 0, got %v", opts.Height)
	}
	if !mrrcIsFinite(opts.LoopRadius) || opts.LoopRadius <= 0 {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: loop-radius must be finite and > 0, got %v", opts.LoopRadius)
	}
	if !mrrcIsFinite(opts.TrackWidth) || opts.TrackWidth <= 0 {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: track-width must be finite and > 0, got %v", opts.TrackWidth)
	}
	if opts.Cars < mrrcMinCars || opts.Cars > mrrcMaxCars {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: cars must be in [%d, %d], got %d", mrrcMinCars, mrrcMaxCars, opts.Cars)
	}
	if opts.Supports < mrrcMinSupports || opts.Supports > mrrcMaxSupports {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: supports must be in [%d, %d], got %d", mrrcMinSupports, mrrcMaxSupports, opts.Supports)
	}
	if opts.Segments < mrrcMinSegments || opts.Segments > mrrcMaxSegments {
		return mrrcNormalizedOpts{}, fmt.Errorf("gen mesh rollercoaster: segments must be in [%d, %d], got %d", mrrcMinSegments, mrrcMaxSegments, opts.Segments)
	}

	pal := mrrcPresetPalette(preset)
	pickColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mrrcParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	railColor, err := pickColor(opts.RailColor, pal.rail, "rail-color")
	if err != nil {
		return mrrcNormalizedOpts{}, err
	}
	supportColor, err := pickColor(opts.SupportColor, pal.support, "support-color")
	if err != nil {
		return mrrcNormalizedOpts{}, err
	}
	carColor, err := pickColor(opts.CarColor, pal.car, "car-color")
	if err != nil {
		return mrrcNormalizedOpts{}, err
	}
	footerColor, err := pickColor(opts.FooterColor, pal.footer, "footer-color")
	if err != nil {
		return mrrcNormalizedOpts{}, err
	}
	lightColor, err := pickColor(opts.LightColor, pal.light, "light-color")
	if err != nil {
		return mrrcNormalizedOpts{}, err
	}

	return mrrcNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		height:       opts.Height,
		loopRadius:   opts.LoopRadius,
		trackWidth:   opts.TrackWidth,
		cars:         opts.Cars,
		supports:     opts.Supports,
		segments:     opts.Segments,
		seed:         opts.Seed,
		railColor:    railColor,
		supportColor: supportColor,
		carColor:     carColor,
		footerColor:  footerColor,
		lightColor:   lightColor,
	}, nil
}

// BuildMeshRollercoaster constructs a deterministic procedural roller-coaster landmark model.
func BuildMeshRollercoaster(opts MeshRollercoasterOptions) (*scenemodel.Built, MeshRollercoasterReport, error) {
	cfg, err := mrrcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRollercoasterReport{}, err
	}

	rng := mrrcNewRNG(cfg.seed)
	rails := &mrrcSubmesh{}
	supports := &mrrcSubmesh{}
	footers := &mrrcSubmesh{}
	cars := &mrrcSubmesh{}
	lights := &mrrcSubmesh{}

	frames := mrrcSampleTrackFrames(cfg, rng)

	switch cfg.preset {
	case "loop":
		mrrcBuildSteelTrack(cfg, frames, rails, nil)
		mrrcBuildTubularSupports(cfg, frames, supports, footers, rng)
		mrrcBuildTrain(cfg, frames, cars, lights, false, false)
	case "wooden":
		mrrcBuildWoodenTrack(cfg, frames, rails, supports)
		mrrcBuildWoodenTrestle(cfg, frames, supports, footers, false, rng)
		mrrcBuildTrain(cfg, frames, cars, lights, false, false)
	case "corkscrew":
		mrrcBuildSteelTrack(cfg, frames, rails, nil)
		mrrcBuildCorkscrewSupports(cfg, frames, supports, footers, rng)
		mrrcBuildTrain(cfg, frames, cars, lights, false, false)
	case "minetrain":
		mrrcBuildWoodenTrack(cfg, frames, rails, supports)
		mrrcBuildWoodenTrestle(cfg, frames, supports, footers, true, rng)
		mrrcBuildTrain(cfg, frames, cars, lights, true, false)
	case "cyberpunk":
		mrrcBuildSteelTrack(cfg, frames, rails, lights)
		mrrcBuildTubularSupports(cfg, frames, supports, footers, rng)
		mrrcBuildTrain(cfg, frames, cars, lights, false, true)
	}

	railRough, railMetal := float32(0.30), float32(0.72)
	suppRough, suppMetal := float32(0.38), float32(0.62)
	carRough, carMetal := float32(0.24), float32(0.45)
	footRough, footMetal := float32(0.86), float32(0.04)
	emissiveScale := float32(2.2)

	switch cfg.preset {
	case "wooden":
		railRough, railMetal = 0.40, 0.55
		suppRough, suppMetal = 0.78, 0.05
		carRough, carMetal = 0.34, 0.20
	case "minetrain":
		railRough, railMetal = 0.52, 0.65
		suppRough, suppMetal = 0.84, 0.04
		carRough, carMetal = 0.62, 0.58
		footRough, footMetal = 0.90, 0.02
	case "cyberpunk":
		railRough, railMetal = 0.22, 0.85
		suppRough, suppMetal = 0.28, 0.82
		carRough, carMetal = 0.18, 0.78
		emissiveScale = 3.6
	}

	type mrrcBucket struct {
		sub *mrrcSubmesh
		mat scenemodel.Material
	}
	buckets := []mrrcBucket{
		{
			sub: rails,
			mat: scenemodel.Material{
				Name:      "coaster_rails",
				BaseColor: mrrcVec4(cfg.railColor),
				Roughness: railRough,
				Metallic:  railMetal,
			},
		},
		{
			sub: supports,
			mat: scenemodel.Material{
				Name:      "coaster_supports",
				BaseColor: mrrcVec4(cfg.supportColor),
				Roughness: suppRough,
				Metallic:  suppMetal,
			},
		},
		{
			sub: footers,
			mat: scenemodel.Material{
				Name:      "coaster_footers",
				BaseColor: mrrcVec4(cfg.footerColor),
				Roughness: footRough,
				Metallic:  footMetal,
			},
		},
		{
			sub: cars,
			mat: scenemodel.Material{
				Name:      "coaster_cars",
				BaseColor: mrrcVec4(cfg.carColor),
				Roughness: carRough,
				Metallic:  carMetal,
			},
		},
		{
			sub: lights,
			mat: scenemodel.Material{
				Name:      "coaster_lights",
				BaseColor: mrrcVec4(cfg.lightColor),
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * emissiveScale,
					Y: float32(cfg.lightColor[1]) * emissiveScale,
					Z: float32(cfg.lightColor[2]) * emissiveScale,
				},
				Roughness: 0.15,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(buckets))
	hasEmissive := false
	for _, b := range buckets {
		if len(b.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		if b.mat.Emissive.X > 0 || b.mat.Emissive.Y > 0 || b.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.sub.positions,
				Normals:   b.sub.normals,
				UVs:       b.sub.uvs,
				Indices:   authorwinding.FaceOutward(b.sub.positions, b.sub.normals, b.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   b.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("rollercoaster")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRollercoasterReport{}, fmt.Errorf("gen mesh rollercoaster: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rollercoaster": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "rollercoaster",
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

	rep := MeshRollercoasterReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Height:      cfg.height,
		LoopRadius:  cfg.loopRadius,
		TrackWidth:  cfg.trackWidth,
		Cars:        cfg.cars,
		Supports:    cfg.supports,
		Segments:    cfg.segments,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mrrcCleanVec3(bMin),
		BoundsMax:   mrrcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRollercoasterGLB generates a procedural roller-coaster landmark and writes it atomically to outPath.
func WriteMeshRollercoasterGLB(outPath string, opts MeshRollercoasterOptions) (MeshRollercoasterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRollercoasterReport{}, errors.New("gen mesh rollercoaster: output path is required")
	}

	built, rep, err := BuildMeshRollercoaster(opts)
	if err != nil {
		return MeshRollercoasterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRollercoasterReport{}, fmt.Errorf("gen mesh rollercoaster: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRollercoasterReport{}, fmt.Errorf("gen mesh rollercoaster: mkdir: %w", err)
	}
	if err := mrrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRollercoasterReport{}, fmt.Errorf("gen mesh rollercoaster: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// -----------------------------------------------------------------------------
// Track spline & frame sampling
// -----------------------------------------------------------------------------

type mrrcFrame struct {
	pos mrrcVec3
	tan mrrcVec3 // forward unit tangent along track
	up  mrrcVec3 // track normal (pointing toward rider head)
	rgt mrrcVec3 // track right (cross(tan, up))
	s   float64  // cumulative arc length
	t   float64  // parameter in [0, 1]
}

func mrrcSampleTrackFrames(cfg mrrcNormalizedOpts, rng *mrrcRNG) []mrrcFrame {
	n := cfg.segments
	frames := make([]mrrcFrame, n+1)
	jitter := (rng.Float64() - 0.5) * 0.04

	switch cfg.preset {
	case "loop", "cyberpunk":
		mrrcSampleLoopTrack(cfg, frames, jitter)
	case "wooden":
		mrrcSampleWoodenTrack(cfg, frames, jitter)
	case "corkscrew":
		mrrcSampleCorkscrewTrack(cfg, frames, jitter)
	case "minetrain":
		mrrcSampleMinetrainTrack(cfg, frames, jitter)
	}

	// Compute cumulative arc length.
	frames[0].s = 0
	for i := 1; i <= n; i++ {
		frames[i].s = frames[i-1].s + mrrcLen(mrrcSub(frames[i].pos, frames[i-1].pos))
	}
	return frames
}

// mrrcSampleLoopTrack builds a dramatic vertical clothoid/teardrop inversion loop with
// lateral Z offset so entry and exit spans pass cleanly side by side.
func mrrcSampleLoopTrack(cfg mrrcNormalizedOpts, frames []mrrcFrame, jitter float64) {
	n := len(frames) - 1
	L := cfg.length
	R := cfg.loopRadius * (1.0 + jitter)
	// Base deck height so the loop clears the ground with strong A-frame piers underneath.
	baseY := math.Max(2.4, cfg.height-2.0*R)
	if baseY > cfg.height*0.42 {
		baseY = cfg.height * 0.42
	}
	// Lateral shift separates entry and exit rails cleanly.
	zShift := cfg.trackWidth * 1.45

	tLoopStart := 0.22
	tLoopEnd := 0.78

	evalPos := func(t float64) mrrcVec3 {
		if t < tLoopStart {
			u := t / tLoopStart
			x := -0.5*L + u*(0.5*L)
			// Slight entry drop into the loop.
			y := baseY + 0.22*R*(1.0-mrrcSmoothstep(u))*(1.0-mrrcSmoothstep(u))
			z := -0.5 * zShift
			return mrrcVec3{x, y, z}
		}
		if t > tLoopEnd {
			u := (t - tLoopEnd) / (1.0 - tLoopEnd)
			x := u * (0.5 * L)
			y := baseY + 0.18*R*mrrcSmoothstep(u)*mrrcSmoothstep(u)
			z := 0.5 * zShift
			return mrrcVec3{x, y, z}
		}
		u := (t - tLoopStart) / (tLoopEnd - tLoopStart)
		theta := 2.0 * math.Pi * u // 0 at bottom entry -> pi at apex -> 2*pi at bottom exit
		// Clothoid/teardrop loop: narrower horizontally near the apex.
		rx := R * (0.76 + 0.24*math.Cos(theta)*math.Cos(theta)*0.65)
		x := rx * math.Sin(theta)
		y := baseY + R*(1.0-math.Cos(theta))
		z := (-0.5 + mrrcSmoothstep(u)) * zShift
		return mrrcVec3{x, y, z}
	}

	eps := 1e-4
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		p := evalPos(t)
		t0 := math.Max(0, t-eps)
		t1 := math.Min(1, t+eps)
		tan := mrrcUnit(mrrcSub(evalPos(t1), evalPos(t0)))

		var up mrrcVec3
		if t <= tLoopStart || t >= tLoopEnd {
			up = mrrcVec3{0, 1, 0}
		} else {
			u := (t - tLoopStart) / (tLoopEnd - tLoopStart)
			theta := 2.0 * math.Pi * u
			// Inward radial normal in XY plane: (-sin(theta), cos(theta), 0).
			up = mrrcVec3{-math.Sin(theta), math.Cos(theta), 0}
		}
		// Orthonormalize up against tangent.
		up = mrrcUnit(mrrcSub(up, mrrcScale(tan, mrrcDot(up, tan))))
		rgt := mrrcUnit(mrrcCross(tan, up))
		up = mrrcUnit(mrrcCross(rgt, tan))

		frames[i] = mrrcFrame{pos: p, tan: tan, up: up, rgt: rgt, t: t}
	}
}

// mrrcSampleWoodenTrack builds a classic Coney-Island style camelback crest hill with a subtle boardwalk S-bend.
func mrrcSampleWoodenTrack(cfg mrrcNormalizedOpts, frames []mrrcFrame, jitter float64) {
	L := cfg.length
	H := cfg.height * (1.0 + jitter)
	baseY := math.Max(2.2, H*0.26)
	zAmp := math.Min(L*0.09, cfg.trackWidth*3.2)

	evalPos := func(t float64) mrrcVec3 {
		x := (t - 0.5) * L
		// Primary tall crest at t ~ 0.36 + secondary camelback hill at t ~ 0.74.
		h1 := math.Exp(-math.Pow((t-0.36)/0.21, 2.0))
		h2 := 0.64 * math.Exp(-math.Pow((t-0.75)/0.16, 2.0))
		env := math.Sin(math.Pi * t)
		y := baseY + (H-baseY)*math.Min(1.0, (h1+h2)*0.94+0.12*env)
		z := zAmp * math.Sin(2.0*math.Pi*t) * math.Sin(math.Pi*t)
		return mrrcVec3{x, y, z}
	}

	mrrcPopulateBankedFrames(frames, evalPos, 0.22)
}

// mrrcSampleCorkscrewTrack builds a helical steel barrel-roll corkscrew inversion span.
func mrrcSampleCorkscrewTrack(cfg mrrcNormalizedOpts, frames []mrrcFrame, jitter float64) {
	n := len(frames) - 1
	L := cfg.length
	R := cfg.loopRadius * 0.62 * (1.0 + jitter)
	baseY := math.Max(2.6, cfg.height-2.0*R)
	if baseY > cfg.height*0.48 {
		baseY = cfg.height * 0.48
	}

	tStart := 0.18
	tEnd := 0.82

	evalPos := func(t float64) mrrcVec3 {
		x := (t - 0.5) * L
		if t <= tStart {
			return mrrcVec3{x, baseY, 0}
		}
		if t >= tEnd {
			return mrrcVec3{x, baseY, 0}
		}
		u := (t - tStart) / (tEnd - tStart)
		phi := 2.0 * math.Pi * u
		// Smooth radial envelope at very ends so entry/exit join smoothly.
		env := 1.0
		if u < 0.08 {
			env = mrrcSmoothstep(u / 0.08)
		} else if u > 0.92 {
			env = mrrcSmoothstep((1.0 - u) / 0.08)
		}
		y := baseY + R*(1.0-math.Cos(phi))*env
		z := R * math.Sin(phi) * env
		return mrrcVec3{x, y, z}
	}

	eps := 1e-4
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		p := evalPos(t)
		t0 := math.Max(0, t-eps)
		t1 := math.Min(1, t+eps)
		tan := mrrcUnit(mrrcSub(evalPos(t1), evalPos(t0)))

		var up mrrcVec3
		if t <= tStart || t >= tEnd {
			up = mrrcVec3{0, 1, 0}
		} else {
			u := (t - tStart) / (tEnd - tStart)
			phi := 2.0 * math.Pi * u
			// Barrel roll: up vector rotates full 360 deg around the helix axis.
			up = mrrcVec3{0, math.Cos(phi), -math.Sin(phi)}
		}
		up = mrrcUnit(mrrcSub(up, mrrcScale(tan, mrrcDot(up, tan))))
		rgt := mrrcUnit(mrrcCross(tan, up))
		up = mrrcUnit(mrrcCross(rgt, tan))

		frames[i] = mrrcFrame{pos: p, tan: tan, up: up, rgt: rgt, t: t}
	}
}

// mrrcSampleMinetrainTrack builds a curving canyon mine-coaster with rolling terrain hills and banked turns.
func mrrcSampleMinetrainTrack(cfg mrrcNormalizedOpts, frames []mrrcFrame, jitter float64) {
	L := cfg.length
	H := cfg.height * (1.0 + jitter)
	baseY := math.Max(2.4, H*0.36)
	zAmp := math.Min(L*0.20, cfg.trackWidth*5.8)

	evalPos := func(t float64) mrrcVec3 {
		x := (t - 0.5) * L
		// Rolling canyon profile with two hills and a central dip.
		hillA := math.Exp(-math.Pow((t-0.28)/0.22, 2.0))
		hillB := 0.82 * math.Exp(-math.Pow((t-0.76)/0.20, 2.0))
		y := baseY + (H-baseY)*math.Min(1.0, (hillA+hillB)*0.90+0.10*math.Sin(math.Pi*t))
		z := zAmp * math.Sin(2.0*math.Pi*t)
		return mrrcVec3{x, y, z}
	}

	mrrcPopulateBankedFrames(frames, evalPos, 0.45)
}

func mrrcPopulateBankedFrames(frames []mrrcFrame, evalPos func(float64) mrrcVec3, bankStrength float64) {
	n := len(frames) - 1
	eps := 1e-4
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		p := evalPos(t)
		t0 := math.Max(0, t-eps)
		t1 := math.Min(1, t+eps)
		p0 := evalPos(t0)
		p1 := evalPos(t1)
		tan := mrrcUnit(mrrcSub(p1, p0))

		// Estimate lateral curvature for realistic banking.
		pPrev := evalPos(math.Max(0, t-0.015))
		pNext := evalPos(math.Min(1, t+0.015))
		accelZ := (pNext.z - 2.0*p.z + pPrev.z) / (0.015 * 0.015)
		bank := math.Atan(accelZ*0.012) * bankStrength
		if bank > 0.48 {
			bank = 0.48
		}
		if bank < -0.48 {
			bank = -0.48
		}

		worldUp := mrrcVec3{0, 1, 0}
		rgt0 := mrrcUnit(mrrcCross(tan, worldUp))
		up0 := mrrcUnit(mrrcCross(rgt0, tan))

		cb, sb := math.Cos(bank), math.Sin(bank)
		up := mrrcUnit(mrrcAdd(mrrcScale(up0, cb), mrrcScale(rgt0, sb)))
		rgt := mrrcUnit(mrrcCross(tan, up))
		up = mrrcUnit(mrrcCross(rgt, tan))

		frames[i] = mrrcFrame{pos: p, tan: tan, up: up, rgt: rgt, t: t}
	}
}

// -----------------------------------------------------------------------------
// Track builders (steel tubular & wooden trestle)
// -----------------------------------------------------------------------------

// mrrcBuildSteelTrack sweeps twin tubular running rails, a larger central spine tube,
// cross-tie truss ribs, and optional cyberpunk emissive LED rails.
func mrrcBuildSteelTrack(cfg mrrcNormalizedOpts, frames []mrrcFrame, rails, lights *mrrcSubmesh) {
	halfW := cfg.trackWidth * 0.5
	railR := math.Max(0.055, cfg.trackWidth*0.065)
	spineR := railR * 2.15
	spineDrop := cfg.trackWidth * 0.42
	tubeSides := 8

	// Sweep twin running rails.
	for _, side := range []float64{-1, 1} {
		pts := make([]mrrcVec3, len(frames))
		for i, f := range frames {
			pts[i] = mrrcAdd(f.pos, mrrcScale(f.rgt, side*halfW))
		}
		mrrcSweepTube(rails, pts, frames, railR, tubeSides, true)
	}

	// Sweep central spine tube underneath the running rails.
	spinePts := make([]mrrcVec3, len(frames))
	for i, f := range frames {
		spinePts[i] = mrrcAdd(f.pos, mrrcScale(f.up, -spineDrop))
	}
	mrrcSweepTube(rails, spinePts, frames, spineR, 10, true)

	// Add cross-tie ribs connecting the spine to both running rails.
	tieStep := max(1, len(frames)/48)
	ribR := railR * 0.58
	for i := 0; i < len(frames); i += tieStep {
		f := frames[i]
		pL := mrrcAdd(f.pos, mrrcScale(f.rgt, -halfW))
		pR := mrrcAdd(f.pos, mrrcScale(f.rgt, halfW))
		pS := mrrcAdd(f.pos, mrrcScale(f.up, -spineDrop))
		pMid := mrrcAdd(f.pos, mrrcScale(f.up, -railR*0.6))
		mrrcAddCylinderOriented(rails, pS, pL, ribR, ribR*0.85, 6, 0, false, true, true)
		mrrcAddCylinderOriented(rails, pS, pR, ribR, ribR*0.85, 6, 0, false, true, true)
		mrrcAddCylinderOriented(rails, pL, pR, ribR*0.68, ribR*0.68, 6, 0, false, true, true)
		mrrcAddCylinderOriented(rails, pS, pMid, ribR*0.62, ribR*0.62, 6, 0, false, true, true)
	}

	// Cyberpunk glowing neon LED rails along both outer flanks and spine underside.
	if lights != nil {
		ledR := railR * 0.44
		for _, side := range []float64{-1, 1} {
			ledPts := make([]mrrcVec3, len(frames))
			for i, f := range frames {
				ledPts[i] = mrrcAdd(
					mrrcAdd(f.pos, mrrcScale(f.rgt, side*(halfW+railR*1.25))),
					mrrcScale(f.up, -railR*0.25),
				)
			}
			mrrcSweepTube(lights, ledPts, frames, ledR, 6, true)
		}
		underPts := make([]mrrcVec3, len(frames))
		for i, f := range frames {
			underPts[i] = mrrcAdd(f.pos, mrrcScale(f.up, -(spineDrop+spineR*1.12)))
		}
		mrrcSweepTube(lights, underPts, frames, ledR*0.85, 6, true)
	}
}

// mrrcBuildWoodenTrack builds timber laminated track rails topped with steel running strips,
// wooden crossties/ledgers, and a side maintenance catwalk with handrail.
func mrrcBuildWoodenTrack(cfg mrrcNormalizedOpts, frames []mrrcFrame, rails, supports *mrrcSubmesh) {
	halfW := cfg.trackWidth * 0.5
	railH := math.Max(0.10, cfg.trackWidth*0.11)
	railW := math.Max(0.08, cfg.trackWidth*0.09)

	// Sweep steel-topped running rails (rails material) and laminated timber stringers underneath (supports material).
	for _, side := range []float64{-1, 1} {
		mrrcSweepBoxStrip(rails, frames, side*halfW, 0, railW, railH*0.45)
		mrrcSweepBoxStrip(supports, frames, side*halfW, -railH*0.85, railW*1.35, railH*1.25)
	}

	// Wooden crossties (sleepers) spaced along the track.
	tieStep := max(1, len(frames)/56)
	tieLen := cfg.trackWidth * 1.48
	tieW := math.Max(0.10, cfg.trackWidth*0.09)
	tieH := math.Max(0.09, cfg.trackWidth*0.085)
	for i := 0; i < len(frames); i += tieStep {
		f := frames[i]
		center := mrrcAdd(f.pos, mrrcScale(f.up, -railH*1.55))
		mrrcAddOrientedBox(supports, center, f.tan, f.up, f.rgt, tieW, tieH, tieLen)
	}

	// Boardwalk catwalk deck & handrail along +R side.
	catOffset := halfW + cfg.trackWidth*0.46
	catW := cfg.trackWidth * 0.44
	mrrcSweepBoxStrip(supports, frames, catOffset, -railH*1.35, catW, tieH*0.7)

	// Top and mid handrail bars.
	railOuter := catOffset + catW*0.45
	mrrcSweepBoxStrip(supports, frames, railOuter, 0.92, 0.06, 0.06)
	mrrcSweepBoxStrip(supports, frames, railOuter, 0.46, 0.05, 0.05)

	// Handrail stanchion posts.
	postStep := max(2, len(frames)/24)
	for i := 0; i < len(frames); i += postStep {
		f := frames[i]
		p0 := mrrcAdd(mrrcAdd(f.pos, mrrcScale(f.rgt, railOuter)), mrrcScale(f.up, -railH*1.3))
		p1 := mrrcAdd(mrrcAdd(f.pos, mrrcScale(f.rgt, railOuter)), mrrcScale(f.up, 0.95))
		mrrcAddBeamBetween(supports, p0, p1, 0.06, 0.06)
	}
}

// -----------------------------------------------------------------------------
// Support structures & grounded concrete/rock footers
// -----------------------------------------------------------------------------

// mrrcBuildTubularSupports builds modern tubular steel A-frame support columns seated on
// concrete foundation footers grounded at Y = 0.
func mrrcBuildTubularSupports(cfg mrrcNormalizedOpts, frames []mrrcFrame, supports, footers *mrrcSubmesh, rng *mrrcRNG) {
	spineDrop := cfg.trackWidth * 0.42
	colR := math.Max(0.16, cfg.trackWidth*0.16)
	footerH := 0.55
	footerW := colR * 3.4

	indices := mrrcSupportIndices(len(frames), cfg.supports)
	for _, idx := range indices {
		f := frames[idx]
		// Anchor point on the track spine.
		anchor := mrrcAdd(f.pos, mrrcScale(f.up, -spineDrop))
		if anchor.y < footerH+0.4 {
			continue
		}

		// Determine lateral spread for A-frame legs; wider for taller columns.
		spread := math.Max(cfg.trackWidth*0.95, anchor.y*0.18)
		// Compute horizontal lateral direction perpendicular to track X-Z projection.
		lat := mrrcVec3{-f.tan.z, 0, f.tan.x}
		if mrrcLen(lat) < 0.15 {
			lat = mrrcVec3{0, 0, 1}
		} else {
			lat = mrrcUnit(lat)
		}

		// Collar bracket around spine.
		mrrcAddCylinderOriented(supports,
			mrrcAdd(anchor, mrrcScale(f.tan, -colR*0.8)),
			mrrcAdd(anchor, mrrcScale(f.tan, colR*0.8)),
			colR*1.38, colR*1.38, 10, 0, false, true, true)

		// Twin A-frame tubular legs down to concrete footers at Y = 0.
		jitter := 1.0 + (rng.Float64()-0.5)*0.04
		var basePts [2]mrrcVec3
		for li, sign := range []float64{-1, 1} {
			bx := anchor.x + lat.x*sign*spread*jitter
			bz := anchor.z + lat.z*sign*spread*jitter
			footTop := mrrcVec3{bx, footerH, bz}
			basePts[li] = footTop

			mrrcAddCylinderOriented(supports, footTop, anchor, colR*1.08, colR*0.92, 10, 0, false, true, true)
			// Concrete pedestal footer strictly grounded at Y = 0.
			mrrcAddConcreteFooter(footers, bx, bz, footerW, footerH)
		}

		// Horizontal cross-strut on tall A-frames.
		if anchor.y > 4.5 {
			midFrac := 0.45
			m0 := mrrcLerp(basePts[0], anchor, midFrac)
			m1 := mrrcLerp(basePts[1], anchor, midFrac)
			mrrcAddCylinderOriented(supports, m0, m1, colR*0.62, colR*0.62, 8, 0, false, true, true)
		}
	}
}

// mrrcBuildCorkscrewSupports builds angled tubular steel V/A-frame supports tailored to the
// corkscrew helix, cradling both entry/exit spans and the elevated helical barrel roll.
func mrrcBuildCorkscrewSupports(cfg mrrcNormalizedOpts, frames []mrrcFrame, supports, footers *mrrcSubmesh, rng *mrrcRNG) {
	spineDrop := cfg.trackWidth * 0.42
	colR := math.Max(0.15, cfg.trackWidth*0.15)
	footerH := 0.55
	footerW := colR * 3.4

	indices := mrrcSupportIndices(len(frames), cfg.supports)
	for _, idx := range indices {
		f := frames[idx]
		anchor := mrrcAdd(f.pos, mrrcScale(f.up, -spineDrop))
		if anchor.y < footerH+0.4 {
			continue
		}

		spread := math.Max(cfg.trackWidth*1.05, anchor.y*0.20)
		// Splay outward in Z for corkscrew stability.
		jitter := 1.0 + (rng.Float64()-0.5)*0.04
		leftFoot := mrrcVec3{anchor.x, footerH, anchor.z - spread*jitter}
		rightFoot := mrrcVec3{anchor.x, footerH, anchor.z + spread*jitter}

		mrrcAddCylinderOriented(supports,
			mrrcAdd(anchor, mrrcScale(f.tan, -colR*0.75)),
			mrrcAdd(anchor, mrrcScale(f.tan, colR*0.75)),
			colR*1.35, colR*1.35, 10, 0, false, true, true)

		mrrcAddCylinderOriented(supports, leftFoot, anchor, colR*1.05, colR*0.88, 10, 0, false, true, true)
		mrrcAddCylinderOriented(supports, rightFoot, anchor, colR*1.05, colR*0.88, 10, 0, false, true, true)
		mrrcAddConcreteFooter(footers, leftFoot.x, leftFoot.z, footerW, footerH)
		mrrcAddConcreteFooter(footers, rightFoot.x, rightFoot.z, footerW, footerH)

		if anchor.y > 4.2 {
			m0 := mrrcLerp(leftFoot, anchor, 0.48)
			m1 := mrrcLerp(rightFoot, anchor, 0.48)
			mrrcAddCylinderOriented(supports, m0, m1, colR*0.58, colR*0.58, 8, 0, false, true, true)
		}
	}
}

// mrrcBuildWoodenTrestle constructs classic cross-braced timber trestle bents with horizontal
// ledgers, diagonal X-bracing, longitudinal stringers between bents, and concrete or canyon rock piers.
func mrrcBuildWoodenTrestle(cfg mrrcNormalizedOpts, frames []mrrcFrame, supports, footers *mrrcSubmesh, rockPiers bool, rng *mrrcRNG) {
	postW := math.Max(0.18, cfg.trackWidth*0.15)
	braceW := postW * 0.65
	footerH := 0.50
	if rockPiers {
		footerH = 1.25
	}

	indices := mrrcSupportIndices(len(frames), cfg.supports)
	type bentInfo struct {
		topL, topR mrrcVec3
		botL, botR mrrcVec3
		tiers      int
	}
	bents := make([]bentInfo, 0, len(indices))

	for _, idx := range indices {
		f := frames[idx]
		topY := f.pos.y - cfg.trackWidth*0.18
		if topY < footerH+0.5 {
			continue
		}

		// Lateral unit vector in XZ plane.
		lat := mrrcVec3{-f.tan.z, 0, f.tan.x}
		if mrrcLen(lat) < 0.15 {
			lat = mrrcVec3{0, 0, 1}
		} else {
			lat = mrrcUnit(lat)
		}

		topHalf := cfg.trackWidth * 0.78
		// Battered outer posts widen smoothly toward the base.
		batter := math.Min(topY*0.11, cfg.trackWidth*1.45)
		botHalf := topHalf + batter

		topL := mrrcVec3{f.pos.x - lat.x*topHalf, topY, f.pos.z - lat.z*topHalf}
		topR := mrrcVec3{f.pos.x + lat.x*topHalf, topY, f.pos.z + lat.z*topHalf}
		botL := mrrcVec3{f.pos.x - lat.x*botHalf, footerH, f.pos.z - lat.z*botHalf}
		botR := mrrcVec3{f.pos.x + lat.x*botHalf, footerH, f.pos.z + lat.z*botHalf}

		// Cap beam under track.
		mrrcAddBeamBetween(supports, topL, topR, postW*1.15, postW*1.15)
		// Left and right battered main timber posts.
		mrrcAddBeamBetween(supports, botL, topL, postW, postW)
		mrrcAddBeamBetween(supports, botR, topR, postW, postW)

		// Center vertical post on wider bents.
		botM := mrrcVec3{f.pos.x, footerH, f.pos.z}
		topM := mrrcVec3{f.pos.x, topY, f.pos.z}
		mrrcAddBeamBetween(supports, botM, topM, postW*0.85, postW*0.85)

		// Horizontal ledgers and diagonal X-bracing per tier.
		tierH := 2.6
		tiers := int(math.Max(1, math.Round((topY-footerH)/tierH)))
		for ti := 0; ti < tiers; ti++ {
			a0 := float64(ti) / float64(tiers)
			a1 := float64(ti+1) / float64(tiers)
			l0 := mrrcLerp(botL, topL, a0)
			r0 := mrrcLerp(botR, topR, a0)
			l1 := mrrcLerp(botL, topL, a1)
			r1 := mrrcLerp(botR, topR, a1)
			if ti > 0 {
				mrrcAddBeamBetween(supports, l0, r0, braceW*1.1, braceW*1.1)
			}
			// Diagonal X-braces inside the bent.
			mrrcAddBeamBetween(supports, l0, r1, braceW, braceW)
			mrrcAddBeamBetween(supports, r0, l1, braceW, braceW)
		}

		// Grounded footers or stepped canyon rock piers at Y = 0.
		if rockPiers {
			mrrcAddRockPier(footers, botL.x, botL.z, postW*4.4, footerH, rng)
			mrrcAddRockPier(footers, botR.x, botR.z, postW*4.4, footerH, rng)
			mrrcAddRockPier(footers, botM.x, botM.z, postW*3.6, footerH*0.92, rng)
		} else {
			mrrcAddConcreteFooter(footers, botL.x, botL.z, postW*2.8, footerH)
			mrrcAddConcreteFooter(footers, botR.x, botR.z, postW*2.8, footerH)
			mrrcAddConcreteFooter(footers, botM.x, botM.z, postW*2.4, footerH)
		}

		bents = append(bents, bentInfo{
			topL: topL, topR: topR, botL: botL, botR: botR, tiers: tiers,
		})
	}

	// Longitudinal girts and X-bracing connecting adjacent wooden bents.
	for i := 0; i < len(bents)-1; i++ {
		a := bents[i]
		b := bents[i+1]
		tiers := a.tiers
		if b.tiers < tiers {
			tiers = b.tiers
		}
		if tiers < 1 {
			tiers = 1
		}
		for ti := 0; ti < tiers; ti++ {
			f0 := float64(ti) / float64(tiers)
			f1 := float64(ti+1) / float64(tiers)
			// Left side longitudinal ledger & diagonal brace.
			al0 := mrrcLerp(a.botL, a.topL, f0)
			bl0 := mrrcLerp(b.botL, b.topL, f0)
			bl1 := mrrcLerp(b.botL, b.topL, f1)
			if ti > 0 {
				mrrcAddBeamBetween(supports, al0, bl0, braceW*0.95, braceW*0.95)
			}
			mrrcAddBeamBetween(supports, al0, bl1, braceW*0.82, braceW*0.82)

			// Right side longitudinal ledger & diagonal brace.
			ar0 := mrrcLerp(a.botR, a.topR, f0)
			ar1 := mrrcLerp(a.botR, a.topR, f1)
			br0 := mrrcLerp(b.botR, b.topR, f0)
			if ti > 0 {
				mrrcAddBeamBetween(supports, ar0, br0, braceW*0.95, braceW*0.95)
			}
			mrrcAddBeamBetween(supports, ar1, br0, braceW*0.82, braceW*0.82)
		}
	}
}

func mrrcSupportIndices(numFrames, count int) []int {
	if count < 2 {
		count = 2
	}
	out := make([]int, 0, count)
	seen := make(map[int]bool, count)
	for i := 0; i < count; i++ {
		u := 0.04 + 0.92*float64(i)/float64(count-1)
		idx := int(math.Round(u * float64(numFrames-1)))
		if idx < 1 {
			idx = 1
		}
		if idx >= numFrames-1 {
			idx = numFrames - 2
		}
		if !seen[idx] {
			seen[idx] = true
			out = append(out, idx)
		}
	}
	return out
}

// mrrcAddConcreteFooter builds a stepped concrete foundation block grounded strictly at Y = 0.
func mrrcAddConcreteFooter(m *mrrcSubmesh, x, z, width, height float64) {
	baseH := height * 0.45
	topH := height - baseH
	mrrcAddAxisBox(m, x, baseH*0.5, z, width*1.18, baseH, width*1.18)
	mrrcAddAxisBox(m, x, baseH+topH*0.5, z, width*0.88, topH, width*0.88)
}

// mrrcAddRockPier builds a weathered multi-tiered canyon stone pier grounded strictly at Y = 0.
func mrrcAddRockPier(m *mrrcSubmesh, x, z, width, height float64, rng *mrrcRNG) {
	tiers := 3
	y0 := 0.0
	for i := 0; i < tiers; i++ {
		frac := float64(i) / float64(tiers)
		th := height / float64(tiers)
		rBot := width * 0.55 * (1.0 - 0.16*frac) * (0.94 + rng.Float64()*0.12)
		rTop := width * 0.50 * (1.0 - 0.16*(frac+1.0/float64(tiers))) * (0.94 + rng.Float64()*0.12)
		ox := (rng.Float64() - 0.5) * width * 0.08
		oz := (rng.Float64() - 0.5) * width * 0.08
		rot := rng.Float64() * math.Pi * 0.5
		mrrcAddCylinderOriented(m,
			mrrcVec3{x + ox, y0, z + oz},
			mrrcVec3{x + ox, y0 + th, z + oz},
			rBot, rTop, 7, rot, true, i == 0, true)
		y0 += th
	}
}

// -----------------------------------------------------------------------------
// Coaster train & emissive headlights / neon accents
// -----------------------------------------------------------------------------

// mrrcBuildTrain places a multi-car coaster train perched along the track spline.
func mrrcBuildTrain(cfg mrrcNormalizedOpts, frames []mrrcFrame, cars, lights *mrrcSubmesh, mineCart, cyberpunk bool) {
	if cfg.cars <= 0 || len(frames) < 4 {
		return
	}

	totalArc := frames[len(frames)-1].s
	carLen := math.Max(1.45, cfg.trackWidth*1.45)
	carGap := carLen * 0.18
	stepArc := carLen + carGap

	// Choose a dramatic showcase position along the track per preset.
	leadFrac := 0.44
	switch cfg.preset {
	case "loop", "cyberpunk":
		// Lead car climbing toward the upper half of the vertical loop.
		leadFrac = 0.46
	case "wooden":
		// Crested right over the main boardwalk hill.
		leadFrac = 0.40
	case "corkscrew":
		// Mid barrel-roll inside the corkscrew helix.
		leadFrac = 0.48
	case "minetrain":
		leadFrac = 0.36
	}

	leadS := totalArc * leadFrac
	trainSpan := float64(cfg.cars-1) * stepArc
	if leadS-trainSpan < carLen {
		leadS = math.Min(totalArc-carLen, trainSpan+carLen)
	}

	carW := cfg.trackWidth * 0.96
	carH := math.Max(0.62, cfg.trackWidth*0.54)
	wheelR := math.Max(0.11, cfg.trackWidth*0.10)

	var prevRear mrrcVec3
	for ci := 0; ci < cfg.cars; ci++ {
		s := leadS - float64(ci)*stepArc
		if s < carLen*0.5 || s > totalArc-carLen*0.5 {
			continue
		}
		f := mrrcFrameAtArc(frames, s)
		baseCenter := mrrcAdd(f.pos, mrrcScale(f.up, wheelR*1.25))

		if mineCart {
			mrrcAddMineOreCart(cars, lights, f, baseCenter, carLen, carW, carH, wheelR, ci == 0)
		} else {
			mrrcAddCoasterCar(cars, lights, f, baseCenter, carLen, carW, carH, wheelR, ci == 0, cyberpunk)
		}

		// Coupler bar linking consecutive cars.
		if ci > 0 {
			frontAnchor := mrrcAdd(baseCenter, mrrcScale(f.tan, carLen*0.48))
			mrrcAddCylinderOriented(cars, prevRear, frontAnchor, wheelR*0.35, wheelR*0.35, 6, 0, false, true, true)
		}
		prevRear = mrrcAdd(baseCenter, mrrcScale(f.tan, -carLen*0.48))
	}
}

func mrrcAddCoasterCar(cars, lights *mrrcSubmesh, f mrrcFrame, base mrrcVec3, carLen, carW, carH, wheelR float64, isLead, cyberpunk bool) {
	// Lower chassis floor & side cowls.
	floorCenter := mrrcAdd(base, mrrcScale(f.up, carH*0.18))
	mrrcAddOrientedBox(cars, floorCenter, f.tan, f.up, f.rgt, carLen*0.92, carH*0.34, carW)

	// Side body panels & backrest.
	sideH := carH * 0.56
	for _, side := range []float64{-1, 1} {
		sideCenter := mrrcAdd(
			mrrcAdd(base, mrrcScale(f.up, carH*0.48)),
			mrrcScale(f.rgt, side*(carW*0.44)),
		)
		mrrcAddOrientedBox(cars, sideCenter, f.tan, f.up, f.rgt, carLen*0.86, sideH, carW*0.12)
	}
	// Seat backrest at rear of car.
	backCenter := mrrcAdd(
		mrrcAdd(base, mrrcScale(f.up, carH*0.62)),
		mrrcScale(f.tan, -carLen*0.32),
	)
	mrrcAddOrientedBox(cars, backCenter, f.tan, f.up, f.rgt, carLen*0.16, carH*0.62, carW*0.76)

	// Front cowling / aerodynamic nose cone on lead car.
	if isLead {
		noseCenter := mrrcAdd(
			mrrcAdd(base, mrrcScale(f.up, carH*0.36)),
			mrrcScale(f.tan, carLen*0.52),
		)
		mrrcAddOrientedBox(cars, noseCenter, f.tan, f.up, f.rgt, carLen*0.26, carH*0.46, carW*0.82)
		// Twin emissive headlights on the lead nose.
		for _, side := range []float64{-1, 1} {
			lampPos := mrrcAdd(
				mrrcAdd(
					mrrcAdd(base, mrrcScale(f.up, carH*0.40)),
					mrrcScale(f.tan, carLen*0.66),
				),
				mrrcScale(f.rgt, side*(carW*0.26)),
			)
			mrrcAddOrientedBox(lights, lampPos, f.tan, f.up, f.rgt, carLen*0.05, carH*0.16, carW*0.18)
		}
	} else {
		frontWall := mrrcAdd(
			mrrcAdd(base, mrrcScale(f.up, carH*0.42)),
			mrrcScale(f.tan, carLen*0.40),
		)
		mrrcAddOrientedBox(cars, frontWall, f.tan, f.up, f.rgt, carLen*0.12, carH*0.46, carW*0.86)
	}

	// Overhead lap-bar / restraint rail.
	barL := mrrcAdd(mrrcAdd(base, mrrcScale(f.up, carH*0.72)), mrrcScale(f.rgt, -carW*0.36))
	barR := mrrcAdd(mrrcAdd(base, mrrcScale(f.up, carH*0.72)), mrrcScale(f.rgt, carW*0.36))
	mrrcAddCylinderOriented(cars, barL, barR, wheelR*0.26, wheelR*0.26, 6, 0, false, true, true)

	// Wheel bogies hugging the running rails.
	halfTrack := carW * 0.52
	for _, ax := range []float64{-carLen * 0.30, carLen * 0.30} {
		for _, side := range []float64{-1, 1} {
			w0 := mrrcAdd(
				mrrcAdd(f.pos, mrrcScale(f.tan, ax)),
				mrrcScale(f.rgt, side*(halfTrack-wheelR*0.45)),
			)
			w1 := mrrcAdd(
				mrrcAdd(f.pos, mrrcScale(f.tan, ax)),
				mrrcScale(f.rgt, side*(halfTrack+wheelR*0.45)),
			)
			mrrcAddCylinderOriented(cars, w0, w1, wheelR, wheelR, 8, 0, false, true, true)
		}
	}

	// Cyberpunk illuminated side lightbars & underglow strips on every car.
	if cyberpunk {
		for _, side := range []float64{-1, 1} {
			strip := mrrcAdd(
				mrrcAdd(base, mrrcScale(f.up, carH*0.30)),
				mrrcScale(f.rgt, side*(carW*0.52)),
			)
			mrrcAddOrientedBox(lights, strip, f.tan, f.up, f.rgt, carLen*0.78, carH*0.10, carW*0.05)
		}
	}
}

func mrrcAddMineOreCart(cars, lights *mrrcSubmesh, f mrrcFrame, base mrrcVec3, carLen, carW, carH, wheelR float64, isLead bool) {
	// Heavy timber/iron chassis bed.
	bed := mrrcAdd(base, mrrcScale(f.up, carH*0.14))
	mrrcAddOrientedBox(cars, bed, f.tan, f.up, f.rgt, carLen*0.92, carH*0.24, carW*0.92)

	// Tapered iron hopper body (lower narrow box + wider upper rim).
	lowerBody := mrrcAdd(base, mrrcScale(f.up, carH*0.42))
	mrrcAddOrientedBox(cars, lowerBody, f.tan, f.up, f.rgt, carLen*0.78, carH*0.34, carW*0.84)
	upperRim := mrrcAdd(base, mrrcScale(f.up, carH*0.72))
	mrrcAddOrientedBox(cars, upperRim, f.tan, f.up, f.rgt, carLen*0.90, carH*0.28, carW*1.02)

	// Iron wheelsets.
	halfTrack := carW * 0.52
	for _, ax := range []float64{-carLen * 0.30, carLen * 0.30} {
		axleL := mrrcAdd(mrrcAdd(f.pos, mrrcScale(f.tan, ax)), mrrcScale(f.rgt, -halfTrack))
		axleR := mrrcAdd(mrrcAdd(f.pos, mrrcScale(f.tan, ax)), mrrcScale(f.rgt, halfTrack))
		mrrcAddCylinderOriented(cars, axleL, axleR, wheelR*0.36, wheelR*0.36, 6, 0, false, true, true)
		for _, side := range []float64{-1, 1} {
			w0 := mrrcAdd(mrrcAdd(f.pos, mrrcScale(f.tan, ax)), mrrcScale(f.rgt, side*(halfTrack-wheelR*0.4)))
			w1 := mrrcAdd(mrrcAdd(f.pos, mrrcScale(f.tan, ax)), mrrcScale(f.rgt, side*(halfTrack+wheelR*0.4)))
			mrrcAddCylinderOriented(cars, w0, w1, wheelR*1.08, wheelR*1.08, 8, 0, false, true, true)
		}
	}

	// Warm glowing mining lantern mounted at the front of the lead cart.
	if isLead {
		lantern := mrrcAdd(
			mrrcAdd(base, mrrcScale(f.up, carH*0.66)),
			mrrcScale(f.tan, carLen*0.50),
		)
		mrrcAddOrientedBox(lights, lantern, f.tan, f.up, f.rgt, carLen*0.10, carH*0.22, carW*0.22)
	}
}

func mrrcFrameAtArc(frames []mrrcFrame, targetS float64) mrrcFrame {
	if targetS <= frames[0].s {
		return frames[0]
	}
	last := frames[len(frames)-1]
	if targetS >= last.s {
		return last
	}
	// Binary search for segment containing targetS.
	lo, hi := 0, len(frames)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if frames[mid].s <= targetS {
			lo = mid
		} else {
			hi = mid
		}
	}
	a := frames[lo]
	b := frames[hi]
	span := b.s - a.s
	alpha := 0.0
	if span > 1e-9 {
		alpha = (targetS - a.s) / span
	}
	pos := mrrcLerp(a.pos, b.pos, alpha)
	tan := mrrcUnit(mrrcLerp(a.tan, b.tan, alpha))
	up := mrrcUnit(mrrcLerp(a.up, b.up, alpha))
	up = mrrcUnit(mrrcSub(up, mrrcScale(tan, mrrcDot(up, tan))))
	rgt := mrrcUnit(mrrcCross(tan, up))
	up = mrrcUnit(mrrcCross(rgt, tan))
	return mrrcFrame{
		pos: pos,
		tan: tan,
		up:  up,
		rgt: rgt,
		s:   targetS,
		t:   a.t + (b.t-a.t)*alpha,
	}
}

// -----------------------------------------------------------------------------
// Low-level geometry primitives (outward normals, clean UVs, indexed tris)
// -----------------------------------------------------------------------------

type mrrcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrrcSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrrcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrrcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// mrrcSweepTube sweeps a circular tube of radius r along pts using frame up/right axes.
func mrrcSweepTube(m *mrrcSubmesh, pts []mrrcVec3, frames []mrrcFrame, r float64, sides int, capEnds bool) {
	if len(pts) < 2 || sides < 3 || r <= 0 {
		return
	}
	ringVerts := make([][]uint32, len(pts))
	for i, p := range pts {
		f := frames[i]
		vCoord := f.s * 0.25
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			n := mrrcUnit(mrrcAdd(mrrcScale(f.rgt, ca), mrrcScale(f.up, sa)))
			pos := mrrcAdd(p, mrrcScale(n, r))
			uCoord := float64(s) / float64(sides)
			ring[s] = m.AddVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, uCoord, vCoord)
		}
		ringVerts[i] = ring
	}

	for i := 0; i < len(pts)-1; i++ {
		r0 := ringVerts[i]
		r1 := ringVerts[i+1]
		for s := 0; s < sides; s++ {
			// Outward winding: right x up = -tan, so along +tan we wind (r0[s], r1[s], r1[s+1]).
			m.AddTri(r0[s], r1[s], r1[s+1])
			m.AddTri(r0[s], r1[s+1], r0[s+1])
		}
	}

	if capEnds {
		// Start cap (-tan)
		f0 := frames[0]
		nStart := mrrcScale(f0.tan, -1)
		c0 := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		capRing := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			dir := mrrcAdd(mrrcScale(f0.rgt, ca), mrrcScale(f0.up, sa))
			pos := mrrcAdd(pts[0], mrrcScale(dir, r))
			capRing[s] = m.AddVertex(pos.x, pos.y, pos.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(c0, capRing[s], capRing[s+1])
		}

		// End cap (+tan)
		last := len(pts) - 1
		f1 := frames[last]
		nEnd := f1.tan
		c1 := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			dir := mrrcAdd(mrrcScale(f1.rgt, ca), mrrcScale(f1.up, sa))
			pos := mrrcAdd(pts[last], mrrcScale(dir, r))
			capRing[s] = m.AddVertex(pos.x, pos.y, pos.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(c1, capRing[s+1], capRing[s])
		}
	}
}

// mrrcSweepBoxStrip sweeps a rectangular beam cross-section along frames at local (offR, offU).
func mrrcSweepBoxStrip(m *mrrcSubmesh, frames []mrrcFrame, offR, offU, width, height float64) {
	if len(frames) < 2 || width <= 0 || height <= 0 {
		return
	}
	hw := width * 0.5
	hh := height * 0.5

	// 4 faces: +U, -U, +R, -R.
	type faceDef struct {
		r0, u0, r1, u1 float64
		nr, nu         float64
	}
	faces := []faceDef{
		{offR - hw, offU + hh, offR + hw, offU + hh, 0, 1},  // top (+U)
		{offR + hw, offU - hh, offR - hw, offU - hh, 0, -1}, // bottom (-U)
		{offR + hw, offU + hh, offR + hw, offU - hh, 1, 0},  // right (+R)
		{offR - hw, offU - hh, offR - hw, offU + hh, -1, 0}, // left (-R)
	}

	for _, fd := range faces {
		for i := 0; i < len(frames)-1; i++ {
			f0 := frames[i]
			f1 := frames[i+1]
			v0 := f0.s * 0.25
			v1 := f1.s * 0.25

			p00 := mrrcAdd(f0.pos, mrrcAdd(mrrcScale(f0.rgt, fd.r0), mrrcScale(f0.up, fd.u0)))
			p01 := mrrcAdd(f0.pos, mrrcAdd(mrrcScale(f0.rgt, fd.r1), mrrcScale(f0.up, fd.u1)))
			p11 := mrrcAdd(f1.pos, mrrcAdd(mrrcScale(f1.rgt, fd.r1), mrrcScale(f1.up, fd.u1)))
			p10 := mrrcAdd(f1.pos, mrrcAdd(mrrcScale(f1.rgt, fd.r0), mrrcScale(f1.up, fd.u0)))

			n0 := mrrcUnit(mrrcAdd(mrrcScale(f0.rgt, fd.nr), mrrcScale(f0.up, fd.nu)))
			n1 := mrrcUnit(mrrcAdd(mrrcScale(f1.rgt, fd.nr), mrrcScale(f1.up, fd.nu)))

			va := m.AddVertex(p00.x, p00.y, p00.z, n0.x, n0.y, n0.z, 0, v0)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n0.x, n0.y, n0.z, 1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n1.x, n1.y, n1.z, 1, v1)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n1.x, n1.y, n1.z, 0, v1)
			m.AddTri(va, vd, vc)
			m.AddTri(va, vc, vb)
		}
	}
}

// mrrcAddBeamBetween builds a rectangular timber/steel beam from p0 to p1.
func mrrcAddBeamBetween(m *mrrcSubmesh, p0, p1 mrrcVec3, w, h float64) {
	axis := mrrcSub(p1, p0)
	length := mrrcLen(axis)
	if length < 1e-6 {
		return
	}
	uAxis, vAxis, wAxis := mrrcOrthoBasis(axis)
	center := mrrcLerp(p0, p1, 0.5)
	mrrcAddOrientedBox(m, center, wAxis, vAxis, uAxis, length, h, w)
}

// mrrcAddAxisBox builds an axis-aligned box centered at (cx, cy, cz).
func mrrcAddAxisBox(m *mrrcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mrrcAddOrientedBox(m, mrrcVec3{cx, cy, cz}, mrrcVec3{1, 0, 0}, mrrcVec3{0, 1, 0}, mrrcVec3{0, 0, 1}, sx, sy, sz)
}

// mrrcAddOrientedBox builds a box centered at center with orthonormal axes (axX, axY, axZ) and dimensions (sx, sy, sz).
func mrrcAddOrientedBox(m *mrrcSubmesh, center, axX, axY, axZ mrrcVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) mrrcVec3 {
		return mrrcAdd(center, mrrcAdd(mrrcScale(axX, x), mrrcAdd(mrrcScale(axY, y), mrrcScale(axZ, z))))
	}
	addQuad := func(a, b, c, d, n mrrcVec3) {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// Ensure right-handed frame so winding is strictly outward.
	if mrrcDot(mrrcCross(axX, axY), axZ) < 0 {
		axZ = mrrcScale(axZ, -1)
	}

	// +X
	addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), axX)
	// -X
	addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mrrcScale(axX, -1))
	// +Y
	addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), axY)
	// -Y
	addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mrrcScale(axY, -1))
	// +Z
	addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), axZ)
	// -Z
	addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mrrcScale(axZ, -1))
}

// mrrcAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mrrcAddCylinderOriented(m *mrrcSubmesh, p0, p1 mrrcVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mrrcSub(p1, p0)
	length := mrrcLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mrrcOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mrrcVec3, rad, angle float64) mrrcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mrrcAdd(base, mrrcAdd(mrrcScale(uAxis, rad*c), mrrcScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mrrcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mrrcAdd(mrrcScale(uAxis, c), mrrcScale(vAxis, s))
		return mrrcUnit(mrrcAdd(mrrcScale(radDir, nr), mrrcScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mrrcScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Vector, RNG, color & file utilities (prefixed with mrrc)
// -----------------------------------------------------------------------------

type mrrcVec3 struct {
	x, y, z float64
}

func mrrcAdd(a, b mrrcVec3) mrrcVec3 { return mrrcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mrrcSub(a, b mrrcVec3) mrrcVec3 { return mrrcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mrrcScale(a mrrcVec3, s float64) mrrcVec3 { return mrrcVec3{a.x * s, a.y * s, a.z * s} }

func mrrcDot(a, b mrrcVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrrcLen(a mrrcVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mrrcLerp(a, b mrrcVec3, t float64) mrrcVec3 {
	return mrrcVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mrrcCross(a, b mrrcVec3) mrrcVec3 {
	return mrrcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrrcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mrrcUnit(a mrrcVec3) mrrcVec3 {
	nx, ny, nz := mrrcNormalize3(a.x, a.y, a.z)
	return mrrcVec3{nx, ny, nz}
}

func mrrcOrthoBasis(axis mrrcVec3) (mrrcVec3, mrrcVec3, mrrcVec3) {
	w := mrrcUnit(axis)
	ref := mrrcVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mrrcVec3{1, 0, 0}
	}
	u := mrrcUnit(mrrcCross(ref, w))
	v := mrrcUnit(mrrcCross(w, u))
	return u, v, w
}

func mrrcSmoothstep(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func mrrcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrrcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mrrcVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: 1.0,
	}
}

func mrrcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mrrcParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mrrcSRGBToLinear(r), mrrcSRGBToLinear(g), mrrcSRGBToLinear(b)}, nil
}

type mrrcRNG struct {
	state uint64
}

func mrrcNewRNG(seed int64) *mrrcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrrcRNG{state: s}
}

func (r *mrrcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrrcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mrrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mrrc-*.tmp")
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
