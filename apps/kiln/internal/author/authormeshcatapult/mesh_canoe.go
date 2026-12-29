package authormeshcatapult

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
	mcnoDefaultPreset   = "birchbark"
	mcnoDefaultLength   = 4.8
	mcnoDefaultBeam     = 0.88
	mcnoDefaultDepth    = 0.36
	mcnoDefaultRocker   = 0.10
	mcnoDefaultSeats    = 2
	mcnoDefaultPaddles  = 2
	mcnoDefaultSail     = true
	mcnoDefaultSegments = 24
	mcnoDefaultSeed     = int64(1)

	mcnoMinSegments = 8
	mcnoMaxSegments = 64
	mcnoMaxSeats    = 4
	mcnoMaxPaddles  = 4
)

// MeshCanoeOptions configures BuildMeshCanoe and WriteMeshCanoeGLB.
type MeshCanoeOptions struct {
	Preset       string
	Length       float64
	Beam         float64
	Depth        float64
	Rocker       float64
	Seats        int
	Paddles      int
	Sail         bool
	Segments     int
	Seed         int64
	HullColor    string
	GunwaleColor string
	RibColor     string
	SeatColor    string
	PaddleColor  string
}

// DefaultMeshCanoeOptions returns the default procedural canoe generator options.
func DefaultMeshCanoeOptions() MeshCanoeOptions {
	return MeshCanoeOptions{
		Preset:   mcnoDefaultPreset,
		Length:   mcnoDefaultLength,
		Beam:     mcnoDefaultBeam,
		Depth:    mcnoDefaultDepth,
		Rocker:   mcnoDefaultRocker,
		Seats:    mcnoDefaultSeats,
		Paddles:  mcnoDefaultPaddles,
		Sail:     mcnoDefaultSail,
		Segments: mcnoDefaultSegments,
		Seed:     mcnoDefaultSeed,
	}
}

// MeshCanoeReport summarizes a BuildMeshCanoe or WriteMeshCanoeGLB run.
type MeshCanoeReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Beam      float64    `json:"beam"`
	Depth     float64    `json:"depth"`
	Rocker    float64    `json:"rocker"`
	Seats     int        `json:"seats"`
	Paddles   int        `json:"paddles"`
	Sail      bool       `json:"sail"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnoPalette struct {
	hullHex     string
	gunwaleHex  string
	ribHex      string
	seatHex     string
	paddleHex   string
	hullRough   float32
	hullMetal   float32
	gunRough    float32
	gunMetal    float32
	ribRough    float32
	ribMetal    float32
	seatRough   float32
	seatMetal   float32
	paddleRough float32
	paddleMetal float32
}

func mcnoPresetPalette(preset string) mcnoPalette {
	switch preset {
	case "cedar":
		return mcnoPalette{
			hullHex: "#8e3d1e", gunwaleHex: "#3d2416", ribHex: "#b97c43", seatHex: "#c9a66c", paddleHex: "#9e5e2e",
			hullRough: 0.22, hullMetal: 0.02,
			gunRough: 0.28, gunMetal: 0.02,
			ribRough: 0.30, ribMetal: 0.02,
			seatRough: 0.78, seatMetal: 0.0,
			paddleRough: 0.28, paddleMetal: 0.02,
		}
	case "outrigger":
		return mcnoPalette{
			hullHex: "#5d3720", gunwaleHex: "#6d4425", ribHex: "#8f653c", seatHex: "#e5d6b5", paddleHex: "#7e4f2a",
			hullRough: 0.48, hullMetal: 0.0,
			gunRough: 0.50, gunMetal: 0.0,
			ribRough: 0.56, ribMetal: 0.0,
			seatRough: 0.86, seatMetal: 0.0,
			paddleRough: 0.54, paddleMetal: 0.0,
		}
	case "dugout":
		return mcnoPalette{
			hullHex: "#4e3927", gunwaleHex: "#6a4d34", ribHex: "#6e5239", seatHex: "#7c5c3e", paddleHex: "#745032",
			hullRough: 0.86, hullMetal: 0.0,
			gunRough: 0.82, gunMetal: 0.0,
			ribRough: 0.84, ribMetal: 0.0,
			seatRough: 0.84, seatMetal: 0.0,
			paddleRough: 0.78, paddleMetal: 0.0,
		}
	case "aluminum":
		return mcnoPalette{
			hullHex: "#c6cdd4", gunwaleHex: "#aeb6be", ribHex: "#9aa3ac", seatHex: "#8c96a0", paddleHex: "#b37e46",
			hullRough: 0.30, hullMetal: 0.88,
			gunRough: 0.26, gunMetal: 0.90,
			ribRough: 0.34, ribMetal: 0.86,
			seatRough: 0.42, seatMetal: 0.72,
			paddleRough: 0.46, paddleMetal: 0.0,
		}
	default: // birchbark
		return mcnoPalette{
			hullHex: "#dfd3b8", gunwaleHex: "#7a4f2b", ribHex: "#b57a46", seatHex: "#c8a872", paddleHex: "#a97642",
			hullRough: 0.78, hullMetal: 0.0,
			gunRough: 0.62, gunMetal: 0.0,
			ribRough: 0.68, ribMetal: 0.0,
			seatRough: 0.82, seatMetal: 0.0,
			paddleRough: 0.58, paddleMetal: 0.0,
		}
	}
}

type mcnoNormalizedOpts struct {
	preset       string
	length       float64
	beam         float64
	depth        float64
	rocker       float64
	seats        int
	paddles      int
	sail         bool
	segments     int
	seed         int64
	palette      mcnoPalette
	hullColor    [3]float64
	gunwaleColor [3]float64
	ribColor     [3]float64
	seatColor    [3]float64
	paddleColor  [3]float64
}

func mcnoNormalizeOptions(opts MeshCanoeOptions) (mcnoNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcnoDefaultPreset
	}
	switch preset {
	case "birchbark", "cedar", "outrigger", "dugout", "aluminum":
	default:
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: unsupported preset %q (want birchbark, cedar, outrigger, dugout, or aluminum)", opts.Preset)
	}

	if !mcnoIsFinite(opts.Length) || opts.Length <= 0 {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: length must be finite and > 0, got %v", opts.Length)
	}
	if !mcnoIsFinite(opts.Beam) || opts.Beam <= 0 {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: beam must be finite and > 0, got %v", opts.Beam)
	}
	if !mcnoIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mcnoIsFinite(opts.Rocker) || opts.Rocker < 0 {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: rocker must be finite and >= 0, got %v", opts.Rocker)
	}
	if opts.Seats < 0 || opts.Seats > mcnoMaxSeats {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: seats must be in [0, %d], got %d", mcnoMaxSeats, opts.Seats)
	}
	if opts.Paddles < 0 || opts.Paddles > mcnoMaxPaddles {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: paddles must be in [0, %d], got %d", mcnoMaxPaddles, opts.Paddles)
	}
	if opts.Segments < mcnoMinSegments || opts.Segments > mcnoMaxSegments {
		return mcnoNormalizedOpts{}, fmt.Errorf("gen mesh canoe: segments must be in [%d, %d], got %d", mcnoMinSegments, mcnoMaxSegments, opts.Segments)
	}

	pal := mcnoPresetPalette(preset)
	parseCol := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcnoParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	hullColor, err := parseCol(opts.HullColor, pal.hullHex, "hull-color")
	if err != nil {
		return mcnoNormalizedOpts{}, err
	}
	gunwaleColor, err := parseCol(opts.GunwaleColor, pal.gunwaleHex, "gunwale-color")
	if err != nil {
		return mcnoNormalizedOpts{}, err
	}
	ribColor, err := parseCol(opts.RibColor, pal.ribHex, "rib-color")
	if err != nil {
		return mcnoNormalizedOpts{}, err
	}
	seatColor, err := parseCol(opts.SeatColor, pal.seatHex, "seat-color")
	if err != nil {
		return mcnoNormalizedOpts{}, err
	}
	paddleColor, err := parseCol(opts.PaddleColor, pal.paddleHex, "paddle-color")
	if err != nil {
		return mcnoNormalizedOpts{}, err
	}

	return mcnoNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		beam:         opts.Beam,
		depth:        opts.Depth,
		rocker:       opts.Rocker,
		seats:        opts.Seats,
		paddles:      opts.Paddles,
		sail:         opts.Sail && preset == "outrigger",
		segments:     opts.Segments,
		seed:         opts.Seed,
		palette:      pal,
		hullColor:    hullColor,
		gunwaleColor: gunwaleColor,
		ribColor:     ribColor,
		seatColor:    seatColor,
		paddleColor:  paddleColor,
	}, nil
}

// BuildMeshCanoe constructs a deterministic procedural multi-material canoe GLB model.
func BuildMeshCanoe(opts MeshCanoeOptions) (*scenemodel.Built, MeshCanoeReport, error) {
	cfg, err := mcnoNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCanoeReport{}, err
	}

	hull := &mcnoSubmesh{}
	gunwale := &mcnoSubmesh{}
	ribs := &mcnoSubmesh{}
	seats := &mcnoSubmesh{}
	paddles := &mcnoSubmesh{}
	rng := mcnoNewRNG(cfg.seed)

	spec := mcnoBuildHullSpec(cfg, rng)

	// Build double-walled hull shell.
	mcnoBuildHullShell(hull, spec, cfg)

	// Preset-specific structural details.
	switch cfg.preset {
	case "birchbark":
		mcnoBuildBirchbarkDetails(cfg, spec, rng, hull, gunwale, ribs, seats, paddles)
	case "cedar":
		mcnoBuildCedarDetails(cfg, spec, rng, hull, gunwale, ribs, seats, paddles)
	case "outrigger":
		mcnoBuildOutriggerDetails(cfg, spec, rng, hull, gunwale, ribs, seats, paddles)
	case "dugout":
		mcnoBuildDugoutDetails(cfg, spec, rng, hull, gunwale, ribs, seats, paddles)
	case "aluminum":
		mcnoBuildAluminumDetails(cfg, spec, rng, hull, gunwale, ribs, seats, paddles)
	}

	// Add resting carved wooden paddles.
	if cfg.paddles > 0 {
		mcnoAddRestingPaddles(paddles, spec, cfg, rng)
	}

	// Ground the entire canoe cleanly at Y = 0.
	allMeshes := []*mcnoSubmesh{hull, gunwale, ribs, seats, paddles}
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	makeMat := func(name string, col [3]float64, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	pal := cfg.palette
	matDefs := []struct {
		sm  *mcnoSubmesh
		mat scenemodel.Material
	}{
		{hull, makeMat("canoe_hull", cfg.hullColor, pal.hullRough, pal.hullMetal)},
		{gunwale, makeMat("canoe_gunwale", cfg.gunwaleColor, pal.gunRough, pal.gunMetal)},
		{ribs, makeMat("canoe_ribs", cfg.ribColor, pal.ribRough, pal.ribMetal)},
		{seats, makeMat("canoe_seats", cfg.seatColor, pal.seatRough, pal.seatMetal)},
		{paddles, makeMat("canoe_paddles", cfg.paddleColor, pal.paddleRough, pal.paddleMetal)},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 || len(md.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   authorwinding.FaceOutward(md.sm.positions, md.sm.normals, md.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("canoe")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCanoeReport{}, fmt.Errorf("gen mesh canoe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"canoe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "canoe",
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

	rep := MeshCanoeReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Beam:      cfg.beam,
		Depth:     cfg.depth,
		Rocker:    cfg.rocker,
		Seats:     cfg.seats,
		Paddles:   cfg.paddles,
		Sail:      cfg.sail,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcnoCleanVec3(bMin),
		BoundsMax: mcnoCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCanoeGLB generates a procedural canoe model and writes it atomically to outPath.
func WriteMeshCanoeGLB(outPath string, opts MeshCanoeOptions) (MeshCanoeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCanoeReport{}, errors.New("gen mesh canoe: output path is required")
	}

	built, rep, err := BuildMeshCanoe(opts)
	if err != nil {
		return MeshCanoeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCanoeReport{}, fmt.Errorf("gen mesh canoe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCanoeReport{}, fmt.Errorf("gen mesh canoe: mkdir: %w", err)
	}
	if err := mcnoWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCanoeReport{}, fmt.Errorf("gen mesh canoe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcnoHullSpec parameterizes the canoe hull geometry for a given preset.
type mcnoHullSpec struct {
	halfLen     float64
	halfBeam    float64
	depth       float64
	rocker      float64
	wall        float64
	planPower   float64
	sheerRise   float64
	bowExtra    float64
	tumblehome  float64
	bilgePower  float64
	flatBottom  float64
	solidEndU   float64
	noiseAmp    float64
	noisePhase1 float64
	noisePhase2 float64
}

func mcnoBuildHullSpec(cfg mcnoNormalizedOpts, rng *mcnoRNG) mcnoHullSpec {
	s := mcnoHullSpec{
		halfLen:     cfg.length * 0.5,
		halfBeam:    cfg.beam * 0.5,
		depth:       cfg.depth,
		rocker:      cfg.rocker,
		noisePhase1: rng.Float64() * 2.0 * math.Pi,
		noisePhase2: rng.Float64() * 2.0 * math.Pi,
	}

	switch cfg.preset {
	case "birchbark":
		s.wall = math.Max(0.014, cfg.beam*0.018)
		s.planPower = 0.68
		s.sheerRise = cfg.depth * 0.58
		s.tumblehome = 0.05
		s.bilgePower = 0.72
		s.flatBottom = 1.15
		s.noiseAmp = 0.004 * cfg.beam
	case "cedar":
		s.wall = math.Max(0.012, cfg.beam*0.016)
		s.planPower = 0.72
		s.sheerRise = cfg.depth * 0.34
		s.tumblehome = 0.04
		s.bilgePower = 0.76
		s.flatBottom = 1.10
		s.noiseAmp = 0.0015 * cfg.beam
	case "outrigger":
		s.halfBeam = cfg.beam * 0.34
		s.wall = math.Max(0.016, s.halfBeam*0.06)
		s.planPower = 0.78
		s.sheerRise = cfg.depth * 0.42
		s.bowExtra = cfg.depth * 0.14
		s.tumblehome = 0.06
		s.bilgePower = 0.85
		s.flatBottom = 1.02
		s.noiseAmp = 0.002 * cfg.beam
	case "dugout":
		s.wall = math.Max(0.040, cfg.beam*0.062)
		s.planPower = 0.48
		s.sheerRise = cfg.depth * 0.16
		s.tumblehome = -0.02
		s.bilgePower = 0.88
		s.flatBottom = 1.25
		s.solidEndU = 0.84
		s.noiseAmp = 0.012 * cfg.beam
	case "aluminum":
		s.wall = math.Max(0.009, cfg.beam*0.012)
		s.planPower = 0.62
		s.sheerRise = cfg.depth * 0.28
		s.tumblehome = -0.04
		s.bilgePower = 0.68
		s.flatBottom = 1.22
		s.noiseAmp = 0.0008 * cfg.beam
	}
	return s
}

func (s mcnoHullSpec) halfWidthAt(u float64) float64 {
	au := math.Abs(u)
	if au >= 1.0 {
		return 0
	}
	base := math.Pow(1.0-au*au, s.planPower)
	w := s.halfBeam * base
	if s.noiseAmp > 0 && au < 0.96 {
		w += s.noiseAmp * (0.6*math.Sin(u*7.0+s.noisePhase1) + 0.4*math.Cos(u*13.0+s.noisePhase2)) * (1.0 - au*au)
	}
	if w < 0 {
		return 0
	}
	return w
}

func (s mcnoHullSpec) keelYAt(u float64) float64 {
	au := math.Abs(u)
	if au > 1.0 {
		au = 1.0
	}
	return s.rocker * math.Pow(au*au, 1.35)
}

func (s mcnoHullSpec) sheerYAt(u float64) float64 {
	au := math.Abs(u)
	if au > 1.0 {
		au = 1.0
	}
	y := s.depth + s.sheerRise*math.Pow(au*au, 1.75)
	if u > 0 && s.bowExtra > 0 {
		y += s.bowExtra * math.Pow(u, 2.2)
	}
	if s.noiseAmp > 0 && au < 0.98 {
		y += s.noiseAmp * 0.45 * math.Sin(u*9.0+s.noisePhase2)
	}
	return y
}

// outerPoint returns the outer hull surface point for u in [-1, 1], t in [0, 1] (keel to gunwale), side in {-1, +1}.
func (s mcnoHullSpec) outerPoint(u, t, side float64) mcnoVec3 {
	z := u * s.halfLen
	hw := s.halfWidthAt(u)
	ky := s.keelYAt(u)
	sy := s.sheerYAt(u)
	h := sy - ky
	if h < 1e-4 {
		h = 1e-4
	}

	ang := t * 0.5 * math.Pi
	xFrac := math.Pow(math.Sin(ang), s.bilgePower)
	// Optional tumblehome near gunwale.
	if t > 0.72 && s.tumblehome != 0 {
		f := (t - 0.72) / 0.28
		xFrac *= 1.0 - s.tumblehome*f*f
	}
	yFrac := 1.0 - math.Pow(math.Cos(ang), s.flatBottom)

	x := side * hw * xFrac
	y := ky + h*yFrac
	return mcnoVec3{x, y, z}
}

// innerPoint returns the inner hull surface point offset inward by wall thickness.
func (s mcnoHullSpec) innerPoint(u, t, side float64) mcnoVec3 {
	p := s.outerPoint(u, t, side)
	ky := s.keelYAt(u)
	sy := s.sheerYAt(u)
	hw := s.halfWidthAt(u)

	// Dugout solid carved log ends.
	if s.solidEndU > 0 && math.Abs(u) > s.solidEndU {
		blend := (math.Abs(u) - s.solidEndU) / (1.0 - s.solidEndU)
		if blend > 1 {
			blend = 1
		}
		targetY := sy - s.wall*0.35
		innerX := p.x * (1.0 - blend)
		if math.Abs(innerX) > math.Max(0, math.Abs(p.x)-s.wall) {
			innerX = side * math.Max(0, math.Abs(p.x)-s.wall)
		}
		innerY := p.y + (targetY-p.y)*blend
		if innerY < ky+s.wall {
			innerY = ky + s.wall
		}
		return mcnoVec3{innerX, innerY, p.z}
	}

	if hw <= s.wall*1.05 {
		return mcnoVec3{0, math.Min(sy, p.y+s.wall*0.4), p.z}
	}

	// Compute cross-section tangent to get inward normal in XY plane.
	dt := 0.01
	t0 := math.Max(0, t-dt)
	t1 := math.Min(1, t+dt)
	p0 := s.outerPoint(u, t0, side)
	p1 := s.outerPoint(u, t1, side)
	tx, ty := p1.x-p0.x, p1.y-p0.y
	tl := math.Hypot(tx, ty)
	var inX, inY float64
	if tl > 1e-9 {
		if side >= 0 {
			inX, inY = -ty/tl, tx/tl
		} else {
			inX, inY = ty/tl, -tx/tl
		}
	} else {
		inX, inY = 0, 1
	}

	// At gunwale (t=1), offset purely horizontally inward so the rim sits flush at sheerY.
	if t > 0.92 {
		f := (t - 0.92) / 0.08
		inX = inX*(1-f) + (-side)*f
		inY = inY * (1 - f)
	}

	nx := p.x + inX*s.wall
	ny := p.y + inY*s.wall
	if side >= 0 && nx < 0 {
		nx = 0
	}
	if side < 0 && nx > 0 {
		nx = 0
	}
	if ny < ky+s.wall*0.65 {
		ny = ky + s.wall*0.65
	}
	if ny > sy {
		ny = sy
	}
	return mcnoVec3{nx, ny, p.z}
}

func mcnoBuildHullShell(hull *mcnoSubmesh, spec mcnoHullSpec, cfg mcnoNormalizedOpts) {
	uSteps := cfg.segments
	tSteps := cfg.segments / 2
	if tSteps < 6 {
		tSteps = 6
	}
	if tSteps > 20 {
		tSteps = 20
	}

	// Build outer and inner grids for starboard (+1) and port (-1).
	for _, side := range []float64{1, -1} {
		outerGrid := make([][]mcnoVec3, uSteps+1)
		innerGrid := make([][]mcnoVec3, uSteps+1)
		for i := 0; i <= uSteps; i++ {
			u := -1.0 + 2.0*float64(i)/float64(uSteps)
			outerGrid[i] = make([]mcnoVec3, tSteps+1)
			innerGrid[i] = make([]mcnoVec3, tSteps+1)
			for j := 0; j <= tSteps; j++ {
				t := float64(j) / float64(tSteps)
				outerGrid[i][j] = spec.outerPoint(u, t, side)
				innerGrid[i][j] = spec.innerPoint(u, t, side)
			}
		}

		// Starboard (+1): u increases (+Z), t increases (+X, +Y).
		// (p[i+1][j] - p[i][j]) x (p[i][j+1] - p[i][j]) points inward for side=+1,
		// so outward CCW for side=+1 is flip=true; for side=-1 is flip=false.
		mcnoEmitGrid(hull, outerGrid, side > 0)
		mcnoEmitGrid(hull, innerGrid, side < 0)

		// Top rim strip connecting outer gunwale (j=tSteps) to inner gunwale (j=tSteps).
		rimGrid := make([][]mcnoVec3, uSteps+1)
		for i := 0; i <= uSteps; i++ {
			rimGrid[i] = []mcnoVec3{outerGrid[i][tSteps], innerGrid[i][tSteps]}
		}
		// From outer to inner at top: for side=+1, du=(0,0,+), dt=(-1,0,0), du x dt = (0,+1,0) -> flip=false.
		mcnoEmitGrid(hull, rimGrid, side < 0)
	}
}

// mcnoEmitGrid emits a smooth-normal UV-mapped quad grid into m.
// When flip is false, triangle winding follows (p[i][j], p[i+1][j], p[i+1][j+1]) and (p[i][j], p[i+1][j+1], p[i][j+1]).
func mcnoEmitGrid(m *mcnoSubmesh, grid [][]mcnoVec3, flip bool) {
	nu := len(grid)
	if nu < 2 {
		return
	}
	nt := len(grid[0])
	if nt < 2 {
		return
	}

	// Compute smooth per-vertex normals from neighboring surface tangents.
	idxGrid := make([][]uint32, nu)
	for i := 0; i < nu; i++ {
		idxGrid[i] = make([]uint32, nt)
		uCoord := float64(i) / float64(nu-1)
		for j := 0; j < nt; j++ {
			vCoord := float64(j) / float64(nt-1)
			iPrev := i - 1
			if iPrev < 0 {
				iPrev = 0
			}
			iNext := i + 1
			if iNext >= nu {
				iNext = nu - 1
			}
			jPrev := j - 1
			if jPrev < 0 {
				jPrev = 0
			}
			jNext := j + 1
			if jNext >= nt {
				jNext = nt - 1
			}
			du := mcnoSub(grid[iNext][j], grid[iPrev][j])
			dt := mcnoSub(grid[i][jNext], grid[i][jPrev])
			n := mcnoCross(du, dt)
			if flip {
				n = mcnoScale(n, -1)
			}
			if mcnoLen(n) < 1e-9 {
				// Degenerate tip (bow/stern pole): fallback to outward lateral/up normal.
				p := grid[i][j]
				if math.Abs(p.x) > 1e-6 {
					n = mcnoVec3{p.x, 0.2, 0}
				} else {
					n = mcnoVec3{0, 1, 0}
				}
			}
			p := grid[i][j]
			idxGrid[i][j] = m.AddVertex(p.x, p.y, p.z, n.x, n.y, n.z, uCoord, vCoord)
		}
	}

	for i := 0; i < nu-1; i++ {
		for j := 0; j < nt-1; j++ {
			a := idxGrid[i][j]
			b := idxGrid[i+1][j]
			c := idxGrid[i+1][j+1]
			d := idxGrid[i][j+1]
			if flip {
				m.AddTri(a, c, b)
				m.AddTri(a, d, c)
			} else {
				m.AddTri(a, b, c)
				m.AddTri(a, c, d)
			}
		}
	}
}

// mcnoAddGunwales sweeps left and right gunwale rails along the sheer line.
func mcnoAddGunwales(m *mcnoSubmesh, spec mcnoHullSpec, steps int, radius float64, sides int) {
	for _, side := range []float64{1, -1} {
		path := make([]mcnoVec3, steps+1)
		for i := 0; i <= steps; i++ {
			u := -1.0 + 2.0*float64(i)/float64(steps)
			p := spec.outerPoint(u, 1.0, side)
			p.y += radius * 0.25
			path[i] = p
		}
		mcnoAddTubePath(m, path, radius, sides, true, true)
	}
}

// mcnoAddInteriorRibs adds U-shaped curved ribs hugging the inner hull cross-section.
func mcnoAddInteriorRibs(m *mcnoSubmesh, spec mcnoHullSpec, count int, ribWidth, ribThick float64) {
	if count <= 0 {
		return
	}
	tSteps := 10
	for k := 0; k < count; k++ {
		u := -0.76 + 1.52*float64(k)/float64(math.Max(1, float64(count-1)))
		if count == 1 {
			u = 0
		}
		path := make([]mcnoVec3, 2*tSteps+1)
		idx := 0
		// From port gunwale (t=0.95) down to keel (t=0) and up to starboard gunwale (t=0.95).
		for j := tSteps; j >= 1; j-- {
			t := 0.95 * float64(j) / float64(tSteps)
			p := spec.innerPoint(u, t, -1)
			p.y += ribThick * 0.35
			path[idx] = p
			idx++
		}
		keel := spec.innerPoint(u, 0, 1)
		keel.x = 0
		keel.y += ribThick * 0.35
		path[idx] = keel
		idx++
		for j := 1; j <= tSteps; j++ {
			t := 0.95 * float64(j) / float64(tSteps)
			p := spec.innerPoint(u, t, 1)
			p.y += ribThick * 0.35
			path[idx] = p
			idx++
		}
		mcnoAddRibbonPath(m, path, ribWidth, ribThick)
	}
}

// mcnoAddThwart adds a transverse thwart bar across the hull at longitudinal parameter u.
func mcnoAddThwart(m *mcnoSubmesh, spec mcnoHullSpec, u, width, thick float64, yoke bool) {
	pL := spec.innerPoint(u, 0.96, -1)
	pR := spec.innerPoint(u, 0.96, 1)
	span := pR.x - pL.x
	if span < 0.08 {
		return
	}
	y := 0.5*(pL.y+pR.y) - thick*0.6
	z := u * spec.halfLen

	if !yoke {
		mcnoAddBox(m, mcnoVec3{0, y, z}, mcnoVec3{span + spec.wall, thick, width})
		return
	}

	// Contoured carrying yoke with wider shoulders and central neck notch.
	segs := 12
	for i := 0; i < segs; i++ {
		f0 := -1.0 + 2.0*float64(i)/float64(segs)
		f1 := -1.0 + 2.0*float64(i+1)/float64(segs)
		fm := 0.5 * (f0 + f1)
		x0 := f0 * (span*0.5 + spec.wall*0.5)
		x1 := f1 * (span*0.5 + spec.wall*0.5)
		// Deeper curved profile near center, tapered ends.
		af := math.Abs(fm)
		localW := width * (1.35 - 0.55*af)
		zOff := 0.0
		if af < 0.28 {
			// Neck cutout curves slightly aft.
			zOff = -width * 0.32 * math.Cos(af/0.28*math.Pi*0.5)
			localW *= 0.72
		}
		mcnoAddBox(m, mcnoVec3{0.5 * (x0 + x1), y, z + zOff}, mcnoVec3{math.Abs(x1-x0) * 1.02, thick, localW})
	}
}

// mcnoAddSeats places woven bench seats suspended just below the gunwales.
func mcnoAddSeats(frameMesh, seatMesh *mcnoSubmesh, spec mcnoHullSpec, count int) {
	if count <= 0 {
		return
	}
	seatUs := mcnoSeatPositions(count)
	for _, u := range seatUs {
		pL := spec.innerPoint(u, 0.80, -1)
		pR := spec.innerPoint(u, 0.80, 1)
		span := pR.x - pL.x
		if span < 0.14 {
			continue
		}
		y := 0.5 * (pL.y + pR.y)
		z := u * spec.halfLen
		seatDepth := math.Min(0.28, spec.halfLen*0.14)
		railH := 0.024
		railW := 0.028

		// Front and rear hardwood seat rails.
		mcnoAddBox(frameMesh, mcnoVec3{0, y, z - seatDepth*0.42}, mcnoVec3{span, railH, railW})
		mcnoAddBox(frameMesh, mcnoVec3{0, y, z + seatDepth*0.42}, mcnoVec3{span, railH, railW})
		// Side stiles.
		sideX := span*0.5 - railW*0.6
		mcnoAddBox(frameMesh, mcnoVec3{-sideX, y, z}, mcnoVec3{railW, railH, seatDepth * 0.84})
		mcnoAddBox(frameMesh, mcnoVec3{sideX, y, z}, mcnoVec3{railW, railH, seatDepth * 0.84})

		// Vertical hanger dowels up to gunwale.
		gL := spec.innerPoint(u, 0.98, -1)
		gR := spec.innerPoint(u, 0.98, 1)
		hangerR := 0.008
		for _, dz := range []float64{-seatDepth * 0.36, seatDepth * 0.36} {
			mcnoAddCylinder(frameMesh, mcnoVec3{-sideX, y, z + dz}, mcnoVec3{gL.x + 0.01, gL.y, z + dz}, hangerR, hangerR, 6, true, true)
			mcnoAddCylinder(frameMesh, mcnoVec3{sideX, y, z + dz}, mcnoVec3{gR.x - 0.01, gR.y, z + dz}, hangerR, hangerR, 6, true, true)
		}

		// Woven cane / slatted seat panel.
		panelW := math.Max(0.06, span-railW*2.2)
		panelD := math.Max(0.06, seatDepth-railW*1.6)
		mcnoAddBox(seatMesh, mcnoVec3{0, y + 0.003, z}, mcnoVec3{panelW, 0.012, panelD})
	}
}

func mcnoSeatPositions(count int) []float64 {
	switch count {
	case 1:
		return []float64{-0.18}
	case 2:
		return []float64{-0.54, 0.48}
	case 3:
		return []float64{-0.58, -0.05, 0.50}
	default:
		return []float64{-0.62, -0.22, 0.18, 0.56}
	}
}

// mcnoAddDeckPlates adds triangular/curved end decks (walnut decks for cedar, floatation tanks for aluminum).
func mcnoAddDeckPlates(m *mcnoSubmesh, spec mcnoHullSpec, startU float64, tank bool) {
	steps := 8
	for _, endSign := range []float64{-1, 1} {
		for i := 0; i < steps; i++ {
			f0 := float64(i) / float64(steps)
			f1 := float64(i+1) / float64(steps)
			u0 := endSign * (startU + (1.0-startU)*f0)
			u1 := endSign * (startU + (1.0-startU)*f1)

			l0 := spec.innerPoint(u0, 0.98, -1)
			r0 := spec.innerPoint(u0, 0.98, 1)
			l1 := spec.innerPoint(u1, 0.98, -1)
			r1 := spec.innerPoint(u1, 0.98, 1)

			// Slight upward crown at centerline.
			thick := 0.016
			if tank {
				// Top deck face of buoyant aluminum end tank.
				if endSign > 0 {
					mcnoAddQuadFlat(m, l0, l1, r1, r0)
				} else {
					mcnoAddQuadFlat(m, l1, l0, r0, r1)
				}
			} else {
				// Solid thin deck plate (top + bottom).
				if endSign > 0 {
					mcnoAddQuadFlat(m, l0, l1, r1, r0)
				} else {
					mcnoAddQuadFlat(m, l1, l0, r0, r1)
				}
				bl0 := mcnoVec3{l0.x, l0.y - thick, l0.z}
				br0 := mcnoVec3{r0.x, r0.y - thick, r0.z}
				bl1 := mcnoVec3{l1.x, l1.y - thick, l1.z}
				br1 := mcnoVec3{r1.x, r1.y - thick, r1.z}
				if endSign < 0 {
					mcnoAddQuadFlat(m, bl1, br1, br0, bl0)
				} else {
					mcnoAddQuadFlat(m, bl0, br0, br1, bl1)
				}
			}
		}

		// Inner bulkhead wall at startU.
		uB := endSign * startU
		lTop := spec.innerPoint(uB, 0.98, -1)
		rTop := spec.innerPoint(uB, 0.98, 1)
		if tank {
			lBot := spec.innerPoint(uB, 0.20, -1)
			rBot := spec.innerPoint(uB, 0.20, 1)
			if endSign > 0 {
				mcnoAddQuadFlat(m, lBot, lTop, rTop, rBot)
			} else {
				mcnoAddQuadFlat(m, rBot, rTop, lTop, lBot)
			}
		} else {
			thick := 0.016
			lBot := mcnoVec3{lTop.x, lTop.y - thick, lTop.z}
			rBot := mcnoVec3{rTop.x, rTop.y - thick, rTop.z}
			if endSign < 0 {
				mcnoAddQuadFlat(m, lBot, rBot, rTop, lTop)
			} else {
				mcnoAddQuadFlat(m, rBot, lBot, lTop, rTop)
			}
		}
	}
}

// mcnoAddKeelStrip adds a narrow external keel strip running along the bottom centerline.
func mcnoAddKeelStrip(m *mcnoSubmesh, spec mcnoHullSpec, steps int, width, height float64) {
	for i := 0; i < steps; i++ {
		u0 := -0.92 + 1.84*float64(i)/float64(steps)
		u1 := -0.92 + 1.84*float64(i+1)/float64(steps)
		p0 := mcnoVec3{0, spec.keelYAt(u0) - height*0.5, u0 * spec.halfLen}
		p1 := mcnoVec3{0, spec.keelYAt(u1) - height*0.5, u1 * spec.halfLen}
		mcnoAddBeam(m, p0, p1, width, height)
	}
}

// mcnoBuildBirchbarkDetails constructs high swept stems, spruce-root lashings, cedar ribs, yoke, and cane seats.
func mcnoBuildBirchbarkDetails(cfg mcnoNormalizedOpts, spec mcnoHullSpec, rng *mcnoRNG, hull, gunwale, ribs, seats, paddles *mcnoSubmesh) {
	// Hardwood gunwales.
	mcnoAddGunwales(gunwale, spec, cfg.segments, 0.016, 8)

	// High curved birchbark bow & stern stem posts.
	for _, endSign := range []float64{-1, 1} {
		stem := make([]mcnoVec3, 8)
		for i := 0; i < 8; i++ {
			f := float64(i) / 7.0
			u := endSign * (0.86 + 0.14*f)
			y := spec.keelYAt(u) + (spec.sheerYAt(u)-spec.keelYAt(u))*math.Pow(f, 0.72)
			z := u * spec.halfLen
			if i == 7 {
				// Subtle recurved stem crown.
				y += cfg.depth * 0.10
				z -= endSign * cfg.length * 0.012
			}
			stem[i] = mcnoVec3{0, y, z}
		}
		mcnoAddTubePath(gunwale, stem, 0.018, 8, true, true)
	}

	// Spruce-root gunwale lashings spaced along both rails.
	lashingCount := 18
	for _, side := range []float64{-1, 1} {
		for i := 1; i < lashingCount; i++ {
			u := -0.88 + 1.76*float64(i)/float64(lashingCount)
			p := spec.outerPoint(u, 1.0, side)
			p.y += 0.004
			u2 := u + 0.012
			p2 := spec.outerPoint(u2, 1.0, side)
			dir := mcnoUnit(mcnoSub(p2, p))
			mcnoAddTorus(paddles, p, dir, 0.019, 0.0045, 8, 5)
		}
	}

	// Interior bent cedar ribs.
	ribCount := 15 + int(rng.Float64()*3)
	mcnoAddInteriorRibs(ribs, spec, ribCount, 0.036, 0.009)

	// Central carrying yoke thwart + bow/stern thwarts.
	mcnoAddThwart(gunwale, spec, 0.0, 0.068, 0.022, true)
	mcnoAddThwart(gunwale, spec, -0.74, 0.042, 0.018, false)
	mcnoAddThwart(gunwale, spec, 0.74, 0.042, 0.018, false)

	// Woven cane bench seats.
	mcnoAddSeats(gunwale, seats, spec, cfg.seats)
}

// mcnoBuildCedarDetails constructs dark walnut gunwales, deck plates, keel strip, ribs, yoke, and cane seats.
func mcnoBuildCedarDetails(cfg mcnoNormalizedOpts, spec mcnoHullSpec, _ *mcnoRNG, hull, gunwale, ribs, seats, _ *mcnoSubmesh) {
	// Dark walnut gunwales.
	mcnoAddGunwales(gunwale, spec, cfg.segments, 0.017, 8)
	// External keel strip.
	mcnoAddKeelStrip(gunwale, spec, cfg.segments, 0.024, 0.016)
	// Pointed walnut bow & stern deck plates.
	mcnoAddDeckPlates(gunwale, spec, 0.80, false)
	// Interior varnished floor ribs.
	mcnoAddInteriorRibs(ribs, spec, 12, 0.030, 0.008)
	// Curved carrying yoke & thwarts.
	mcnoAddThwart(gunwale, spec, 0.0, 0.072, 0.024, true)
	mcnoAddThwart(gunwale, spec, -0.68, 0.046, 0.018, false)
	mcnoAddThwart(gunwale, spec, 0.68, 0.046, 0.018, false)
	// Woven cane bench seats.
	mcnoAddSeats(gunwale, seats, spec, cfg.seats)
}

// mcnoBuildOutriggerDetails constructs the Polynesian iako crossbeams, ama outrigger float, lashings, and optional crab-claw sail.
func mcnoBuildOutriggerDetails(cfg mcnoNormalizedOpts, spec mcnoHullSpec, rng *mcnoRNG, hull, gunwale, ribs, seats, paddles *mcnoSubmesh) {
	// Slender hull gunwales & interior frames.
	mcnoAddGunwales(gunwale, spec, cfg.segments, 0.015, 8)
	mcnoAddDeckPlates(gunwale, spec, 0.84, false)
	mcnoAddInteriorRibs(ribs, spec, 10, 0.028, 0.010)
	mcnoAddThwart(gunwale, spec, -0.22, 0.048, 0.020, false)
	mcnoAddThwart(gunwale, spec, 0.22, 0.048, 0.020, false)
	mcnoAddSeats(gunwale, seats, spec, cfg.seats)

	// Starboard (+X) parallel cigar-shaped ama outrigger float.
	amaX := cfg.beam * 1.18
	amaHalfLen := cfg.length * 0.34
	amaR := math.Max(0.065, cfg.depth*0.26)
	amaY := amaR * 1.05
	amaSegs := cfg.segments
	if amaSegs < 14 {
		amaSegs = 14
	}
	mcnoAddAmaFloat(ribs, amaX, amaY, amaHalfLen, amaR, amaSegs)

	// Two curved hardwood iako crossbeams connecting hull to ama float.
	iakoUs := []float64{-0.22, 0.22}
	for _, u := range iakoUs {
		z := u * spec.halfLen
		gL := spec.outerPoint(u, 1.0, -1)
		gR := spec.outerPoint(u, 1.0, 1)
		topY := gR.y + 0.024

		// Curved path from port gunwale across hull and arching smoothly down to the ama float.
		pts := make([]mcnoVec3, 10)
		pts[0] = mcnoVec3{gL.x - 0.04, topY, z}
		pts[1] = mcnoVec3{gR.x + 0.02, topY, z}
		for k := 2; k < 10; k++ {
			f := float64(k-1) / 8.0
			x := gR.x + 0.02 + (amaX-(gR.x+0.02))*f
			// Arch gently upward then curve down to ama top.
			arch := math.Sin(f*math.Pi) * cfg.depth * 0.16
			y := topY*(1.0-f*f) + (amaY+amaR*1.15)*(f*f) + arch
			pts[k] = mcnoVec3{x, y, z}
		}
		mcnoAddTubePath(gunwale, pts, 0.022, 8, true, true)

		// Connective stanchion pegs between iako tip and ama.
		tip := pts[9]
		mcnoAddCylinder(gunwale, mcnoVec3{amaX - 0.02, amaY, z - 0.04}, mcnoVec3{tip.x, tip.y, z}, 0.011, 0.011, 6, true, true)
		mcnoAddCylinder(gunwale, mcnoVec3{amaX + 0.02, amaY, z + 0.04}, mcnoVec3{tip.x, tip.y, z}, 0.011, 0.011, 6, true, true)

		// Sennit cordage lashings at gunwales and ama joint.
		mcnoAddTorus(paddles, mcnoVec3{gL.x, topY - 0.008, z}, mcnoVec3{0, 0, 1}, 0.028, 0.008, 8, 6)
		mcnoAddTorus(paddles, mcnoVec3{gR.x, topY - 0.008, z}, mcnoVec3{0, 0, 1}, 0.028, 0.008, 8, 6)
		mcnoAddTorus(paddles, tip, mcnoVec3{0, 0, 1}, 0.030, 0.009, 8, 6)
	}

	// Optional Polynesian crab-claw sail.
	if cfg.sail {
		mcnoAddCrabClawSail(gunwale, seats, spec, cfg, rng)
	}
}

// mcnoAddAmaFloat creates a smooth cigar-shaped outrigger float along Z centered at (cx, cy, 0).
func mcnoAddAmaFloat(m *mcnoSubmesh, cx, cy, halfLen, maxR float64, segs int) {
	radial := 12
	grid := make([][]mcnoVec3, segs+1)
	for i := 0; i <= segs; i++ {
		u := -1.0 + 2.0*float64(i)/float64(segs)
		z := u * halfLen
		r := maxR * math.Pow(math.Max(0, 1.0-u*u), 0.58)
		// Slight upturned bow nose on the ama.
		noseLift := 0.0
		if u > 0.4 {
			f := (u - 0.4) / 0.6
			noseLift = maxR * 0.65 * f * f
		}
		grid[i] = make([]mcnoVec3, radial+1)
		for j := 0; j <= radial; j++ {
			a := 2.0 * math.Pi * float64(j) / float64(radial)
			grid[i][j] = mcnoVec3{
				x: cx + r*math.Cos(a),
				y: cy + noseLift + r*math.Sin(a),
				z: z,
			}
		}
	}
	mcnoEmitGrid(m, grid, true)
}

// mcnoAddCrabClawSail constructs a stepped mast, curved upper/lower spars, and double-sided cambered sail cloth.
func mcnoAddCrabClawSail(sparMesh, sailMesh *mcnoSubmesh, spec mcnoHullSpec, cfg mcnoNormalizedOpts, rng *mcnoRNG) {
	mastZ := spec.halfLen * 0.14
	baseY := spec.keelYAt(0.14) + spec.wall
	sailH := cfg.length * 0.62
	sailLen := cfg.length * 0.44
	billow := cfg.beam * (0.14 + rng.Float64()*0.04)

	// Stepped mast.
	mastBase := mcnoVec3{0, baseY, mastZ}
	mastTop := mcnoVec3{0, baseY + sailH*0.72, mastZ + sailLen*0.08}
	mcnoAddCylinder(sparMesh, mastBase, mastTop, 0.026, 0.017, 8, true, true)

	// Tack (apex of crab-claw V) near mast foot.
	tack := mcnoVec3{0, spec.depth + 0.14, mastZ + 0.06}

	// Curved upper spar (yard) and lower spar (boom) sweeping aft and upward.
	nPts := 10
	upper := make([]mcnoVec3, nPts)
	lower := make([]mcnoVec3, nPts)
	for i := 0; i < nPts; i++ {
		f := float64(i) / float64(nPts-1)
		// Upper spar rises steeply then curves slightly aft.
		upper[i] = mcnoVec3{
			x: billow * 0.25 * math.Sin(f*math.Pi),
			y: tack.y + sailH*0.86*math.Pow(f, 0.82),
			z: tack.z - sailLen*0.72*math.Pow(f, 1.25),
		}
		// Lower spar sweeps aft with an upturned tip (classic crab-claw crescent).
		lower[i] = mcnoVec3{
			x: billow * 0.25 * math.Sin(f*math.Pi),
			y: tack.y + sailH*0.42*math.Pow(f, 1.35),
			z: tack.z - sailLen*0.92*f,
		}
	}
	mcnoAddTubePath(sparMesh, upper, 0.014, 7, true, true)
	mcnoAddTubePath(sparMesh, lower, 0.014, 7, true, true)

	// Double-sided cambered sail surface between upper and lower spars.
	vSteps := 6
	frontGrid := make([][]mcnoVec3, nPts)
	backGrid := make([][]mcnoVec3, nPts)
	thick := 0.005
	for i := 0; i < nPts; i++ {
		f := float64(i) / float64(nPts-1)
		frontGrid[i] = make([]mcnoVec3, vSteps+1)
		backGrid[i] = make([]mcnoVec3, vSteps+1)
		for j := 0; j <= vSteps; j++ {
			g := float64(j) / float64(vSteps)
			p := mcnoLerp(lower[i], upper[i], g)
			// Crescent cutout along the trailing leech (near f=1).
			if f > 0.65 {
				cut := ((f - 0.65) / 0.35) * math.Sin(g*math.Pi) * sailLen * 0.14
				p.z += cut
			}
			// Wind billow outward in +X.
			camber := billow * math.Sin(f*math.Pi) * math.Sin(g*math.Pi)
			p.x += camber
			frontGrid[i][j] = mcnoVec3{p.x + thick*0.5, p.y, p.z}
			backGrid[i][j] = mcnoVec3{p.x - thick*0.5, p.y, p.z}
		}
	}
	mcnoEmitGrid(sailMesh, frontGrid, false)
	mcnoEmitGrid(sailMesh, backGrid, true)
}

// mcnoBuildDugoutDetails constructs rough adzed log ends, simple plank thwarts, and hand-hewn seats.
func mcnoBuildDugoutDetails(cfg mcnoNormalizedOpts, spec mcnoHullSpec, rng *mcnoRNG, hull, gunwale, ribs, seats, _ *mcnoSubmesh) {
	// Rough-hewn plank thwarts wedged across interior.
	mcnoAddThwart(gunwale, spec, 0.0, 0.095, 0.032, false)
	mcnoAddThwart(gunwale, spec, -0.62, 0.075, 0.028, false)
	mcnoAddThwart(gunwale, spec, 0.62, 0.075, 0.028, false)

	// Carved bow & stern mooring handles / adzed log extensions.
	for _, endSign := range []float64{-1, 1} {
		zBase := endSign * spec.halfLen * 0.94
		yBase := spec.sheerYAt(endSign*0.95) - 0.04
		jitter := (rng.Float64() - 0.5) * 0.015
		mcnoAddBox(hull, mcnoVec3{0, yBase + jitter, zBase + endSign*0.06}, mcnoVec3{spec.halfBeam * 0.28, 0.055, 0.14})
	}

	// Floor duckboards / interior ribs.
	mcnoAddInteriorRibs(ribs, spec, 6, 0.055, 0.014)

	// Simple plank bench seats.
	if cfg.seats > 0 {
		for _, u := range mcnoSeatPositions(cfg.seats) {
			pL := spec.innerPoint(u, 0.72, -1)
			pR := spec.innerPoint(u, 0.72, 1)
			span := pR.x - pL.x
			if span < 0.12 {
				continue
			}
			y := 0.5 * (pL.y + pR.y)
			z := u * spec.halfLen
			mcnoAddBox(seats, mcnoVec3{0, y, z}, mcnoVec3{span + 0.02, 0.030, math.Min(0.24, spec.halfLen*0.12)})
		}
	}
}

// mcnoBuildAluminumDetails constructs rolled aluminum gunwales, buoyant end tanks, riveted ribs, and camp seats.
func mcnoBuildAluminumDetails(cfg mcnoNormalizedOpts, spec mcnoHullSpec, _ *mcnoRNG, hull, gunwale, ribs, seats, _ *mcnoSubmesh) {
	// Rolled tubular aluminum gunwales.
	mcnoAddGunwales(gunwale, spec, cfg.segments, 0.019, 10)
	// External aluminum keel fin.
	mcnoAddKeelStrip(gunwale, spec, cfg.segments, 0.022, 0.020)
	// Buoyant sealed end floatation tanks at bow and stern.
	mcnoAddDeckPlates(gunwale, spec, 0.80, true)

	// Bow & stern carry handle tubes across end decks.
	for _, endSign := range []float64{-1, 1} {
		u := endSign * 0.87
		pL := spec.outerPoint(u, 1.0, -1)
		pR := spec.outerPoint(u, 1.0, 1)
		y := 0.5*(pL.y+pR.y) + 0.018
		mcnoAddCylinder(gunwale, mcnoVec3{pL.x, y, pL.z}, mcnoVec3{pR.x, y, pR.z}, 0.012, 0.012, 8, true, true)
	}

	// Riveted internal aluminum ribs.
	mcnoAddInteriorRibs(ribs, spec, 11, 0.026, 0.012)

	// Subtle exterior rivet heads along the gunwale seam.
	rivetCount := 20
	for _, side := range []float64{-1, 1} {
		for i := 1; i < rivetCount; i++ {
			u := -0.88 + 1.76*float64(i)/float64(rivetCount)
			p := spec.outerPoint(u, 0.96, side)
			p.x += side * 0.004
			mcnoAddBox(gunwale, p, mcnoVec3{0.007, 0.007, 0.007})
		}
	}

	// Tubular aluminum center thwart.
	pL := spec.innerPoint(0, 0.94, -1)
	pR := spec.innerPoint(0, 0.94, 1)
	mcnoAddCylinder(gunwale, mcnoVec3{pL.x, pL.y, 0}, mcnoVec3{pR.x, pR.y, 0}, 0.016, 0.016, 8, true, true)

	// Suspended camp canoe seats.
	mcnoAddSeats(gunwale, seats, spec, cfg.seats)
}

// mcnoAddRestingPaddles places carved wooden paddles resting inside the canoe across the seats/thwarts.
func mcnoAddRestingPaddles(m *mcnoSubmesh, spec mcnoHullSpec, cfg mcnoNormalizedOpts, rng *mcnoRNG) {
	paddleLen := math.Min(1.52, cfg.length*0.36)
	if paddleLen < 0.70 {
		paddleLen = 0.70
	}

	for i := 0; i < cfg.paddles; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		zShift := (float64(i/2) - 0.25) * cfg.length * 0.16
		zShift += (rng.Float64() - 0.5) * 0.06
		xBase := side * spec.halfBeam * 0.34
		yBase := spec.depth * 0.55

		p0 := mcnoVec3{xBase - side*0.06, yBase - 0.04, zShift - paddleLen*0.5}
		p1 := mcnoVec3{xBase + side*0.08, yBase + 0.08, zShift + paddleLen*0.5}
		mcnoAddSinglePaddle(m, p0, p1)
	}
}

// mcnoAddSinglePaddle builds one carved wooden canoe paddle from grip end (p0) to blade tip (p1).
func mcnoAddSinglePaddle(m *mcnoSubmesh, p0, p1 mcnoVec3) {
	axis := mcnoSub(p1, p0)
	length := mcnoLen(axis)
	if length < 0.2 {
		return
	}
	uAxis, vAxis, wAxis := mcnoOrthoBasis(axis)

	// Pear / T-grip at p0.
	gripEnd := mcnoAdd(p0, mcnoScale(wAxis, 0.065))
	mcnoAddCylinder(m, p0, gripEnd, 0.022, 0.015, 8, true, true)
	tLeft := mcnoAdd(p0, mcnoScale(uAxis, -0.048))
	tRight := mcnoAdd(p0, mcnoScale(uAxis, 0.048))
	mcnoAddCylinder(m, tLeft, tRight, 0.014, 0.014, 8, true, true)

	// Cylindrical shaft from grip to throat.
	throat := mcnoAdd(p0, mcnoScale(wAxis, length*0.64))
	mcnoAddCylinder(m, gripEnd, throat, 0.015, 0.016, 8, true, true)

	// Tapered beaver-tail flat blade from throat to p1.
	bladeSegs := 7
	bladeLen := length * 0.36
	maxBladeW := math.Min(0.15, length*0.11)
	for i := 0; i < bladeSegs; i++ {
		f0 := float64(i) / float64(bladeSegs)
		f1 := float64(i+1) / float64(bladeSegs)
		fm := 0.5 * (f0 + f1)
		// Smooth teardrop width profile.
		w := maxBladeW * math.Sin(math.Pow(fm, 0.72)*math.Pi)
		if w < 0.022 {
			w = 0.022
		}
		thick := 0.016*(1.0-0.62*fm) + 0.004
		c0 := mcnoAdd(throat, mcnoScale(wAxis, bladeLen*f0))
		c1 := mcnoAdd(throat, mcnoScale(wAxis, bladeLen*f1))
		mcnoAddOrientedBox(m, mcnoLerp(c0, c1, 0.5), uAxis, vAxis, wAxis, w, thick, (bladeLen/float64(bladeSegs))*1.04)
	}
}

// mcnoSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mcnoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcnoSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcnoNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnoSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mcnoVec3 struct {
	x, y, z float64
}

func mcnoAdd(a, b mcnoVec3) mcnoVec3 { return mcnoVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcnoSub(a, b mcnoVec3) mcnoVec3 { return mcnoVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcnoScale(a mcnoVec3, s float64) mcnoVec3 { return mcnoVec3{a.x * s, a.y * s, a.z * s} }

func mcnoLerp(a, b mcnoVec3, t float64) mcnoVec3 {
	return mcnoVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mcnoLen(a mcnoVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mcnoCross(a, b mcnoVec3) mcnoVec3 {
	return mcnoVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcnoUnit(a mcnoVec3) mcnoVec3 {
	nx, ny, nz := mcnoNormalize3(a.x, a.y, a.z)
	return mcnoVec3{nx, ny, nz}
}

func mcnoOrthoBasis(axis mcnoVec3) (mcnoVec3, mcnoVec3, mcnoVec3) {
	w := mcnoUnit(axis)
	ref := mcnoVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcnoVec3{1, 0, 0}
	}
	u := mcnoUnit(mcnoCross(ref, w))
	v := mcnoUnit(mcnoCross(w, u))
	return u, v, w
}

func mcnoAddQuadFlat(m *mcnoSubmesh, a, b, c, d mcnoVec3) {
	n := mcnoCross(mcnoSub(b, a), mcnoSub(c, a))
	if mcnoLen(n) < 1e-12 {
		n = mcnoCross(mcnoSub(c, a), mcnoSub(d, a))
	}
	n = mcnoUnit(n)
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func mcnoAddBox(m *mcnoSubmesh, center, size mcnoVec3) {
	mcnoAddOrientedBox(m, center, mcnoVec3{1, 0, 0}, mcnoVec3{0, 1, 0}, mcnoVec3{0, 0, 1}, size.x, size.y, size.z)
}

func mcnoAddOrientedBox(m *mcnoSubmesh, center, u, v, w mcnoVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) mcnoVec3 {
		return mcnoAdd(center, mcnoAdd(mcnoScale(u, ax), mcnoAdd(mcnoScale(v, ay), mcnoScale(w, az))))
	}
	// 8 corners.
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(hx, -hy, -hz)
	c110 := pt(hx, hy, -hz)
	c010 := pt(-hx, hy, -hz)
	c001 := pt(-hx, -hy, hz)
	c101 := pt(hx, -hy, hz)
	c111 := pt(hx, hy, hz)
	c011 := pt(-hx, hy, hz)

	// 6 faces with outward CCW winding.
	mcnoAddQuadFlat(m, c001, c101, c111, c011) // +W
	mcnoAddQuadFlat(m, c100, c000, c010, c110) // -W
	mcnoAddQuadFlat(m, c101, c100, c110, c111) // +U
	mcnoAddQuadFlat(m, c000, c001, c011, c010) // -U
	mcnoAddQuadFlat(m, c011, c111, c110, c010) // +V
	mcnoAddQuadFlat(m, c000, c100, c101, c001) // -V
}

func mcnoAddBeam(m *mcnoSubmesh, p0, p1 mcnoVec3, width, height float64) {
	axis := mcnoSub(p1, p0)
	l := mcnoLen(axis)
	if l < 1e-8 {
		return
	}
	u, v, w := mcnoOrthoBasis(axis)
	mcnoAddOrientedBox(m, mcnoLerp(p0, p1, 0.5), u, v, w, width, height, l)
}

func mcnoAddCylinder(m *mcnoSubmesh, p0, p1 mcnoVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mcnoSub(p1, p0)
	length := mcnoLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcnoOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcnoVec3, rad, angle float64) mcnoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcnoAdd(base, mcnoAdd(mcnoScale(uAxis, rad*c), mcnoScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcnoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcnoAdd(mcnoScale(uAxis, c), mcnoScale(vAxis, s))
		return mcnoUnit(mcnoAdd(mcnoScale(radDir, nr), mcnoScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		n0 := ringNorm(t0)
		n1 := ringNorm(t1)
		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mcnoScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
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
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

func mcnoAddTubePath(m *mcnoSubmesh, pts []mcnoVec3, radius float64, sides int, capStart, capEnd bool) {
	if len(pts) < 2 || sides < 3 || radius <= 0 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mcnoAddCylinder(m, pts[i], pts[i+1], radius, radius, sides, capStart && i == 0, capEnd && i == len(pts)-2)
	}
}

func mcnoAddRibbonPath(m *mcnoSubmesh, pts []mcnoVec3, width, thick float64) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		axis := mcnoSub(pts[i+1], pts[i])
		l := mcnoLen(axis)
		if l < 1e-8 {
			continue
		}
		w := mcnoUnit(axis)
		u := mcnoVec3{0, 0, 1}
		v := mcnoUnit(mcnoCross(w, u))
		u = mcnoUnit(mcnoCross(v, w))
		mcnoAddOrientedBox(m, mcnoLerp(pts[i], pts[i+1], 0.5), u, v, w, width, thick, l*1.04)
	}
}

func mcnoAddTorus(m *mcnoSubmesh, center, axis mcnoVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 5 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcnoOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mcnoVec3, mcnoVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcnoAdd(mcnoScale(uAxis, ca), mcnoScale(vAxis, sa))
		n := mcnoUnit(mcnoAdd(mcnoScale(radDir, cb), mcnoScale(wAxis, sb)))
		p := mcnoAdd(center, mcnoAdd(mcnoScale(radDir, majorR+minorR*cb), mcnoScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

func mcnoNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcnoRNG struct {
	state uint64
}

func mcnoNewRNG(seed int64) *mcnoRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnoRNG{state: s}
}

func (r *mcnoRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnoRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcnoCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcnoCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnoCleanZero(v[0]), mcnoCleanZero(v[1]), mcnoCleanZero(v[2])}
}

func mcnoIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcnoParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcnoSRGBToLinear(float64(r) / 255.0),
		mcnoSRGBToLinear(float64(g) / 255.0),
		mcnoSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcnoSRGBToLinear(c float64) float64 {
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

func mcnoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcanoe-*.tmp")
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
