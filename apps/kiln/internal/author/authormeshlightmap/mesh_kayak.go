package authormeshlightmap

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
	mkykDefaultPreset   = "touring"
	mkykDefaultSegments = 24
	mkykDefaultPaddle   = true
	mkykDefaultSeed     = int64(1)

	mkykMinLength   = 1.5
	mkykMaxLength   = 8.0
	mkykMinWidth    = 0.40
	mkykMaxWidth    = 1.50
	mkykMinDepth    = 0.18
	mkykMaxDepth    = 0.70
	mkykMinRocker   = 0.0
	mkykMaxRocker   = 0.50
	mkykMinCockpits = 1
	mkykMaxCockpits = 2
	mkykMinSegments = 8
	mkykMaxSegments = 64
)

// MeshKayakOptions configures BuildMeshKayak and WriteMeshKayakGLB.
type MeshKayakOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Depth       float64
	Rocker      float64
	Cockpits    int
	Paddle      bool
	Segments    int
	Seed        int64
	HullColor   string
	DeckColor   string
	TrimColor   string
	SeatColor   string
	PaddleColor string
}

// DefaultMeshKayakOptions returns default procedural kayak generator options.
// Zero values for Length, Width, Depth, and Cockpits, negative Rocker, and empty
// color strings resolve to the selected preset's defaults.
func DefaultMeshKayakOptions() MeshKayakOptions {
	return MeshKayakOptions{
		Preset:   mkykDefaultPreset,
		Length:   0,
		Width:    0,
		Depth:    0,
		Rocker:   -1,
		Cockpits: 0,
		Paddle:   mkykDefaultPaddle,
		Segments: mkykDefaultSegments,
		Seed:     mkykDefaultSeed,
	}
}

// MeshKayakReport summarizes a BuildMeshKayak or WriteMeshKayakGLB run.
type MeshKayakReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Rocker    float64    `json:"rocker"`
	Cockpits  int        `json:"cockpits"`
	Paddle    bool       `json:"paddle"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mkykPresetDefaults struct {
	length      float64
	width       float64
	depth       float64
	rocker      float64
	cockpits    int
	hullColor   string
	deckColor   string
	trimColor   string
	seatColor   string
	paddleColor string
	hullRough   float32
	hullMetal   float32
	deckRough   float32
	deckMetal   float32
	trimRough   float32
	trimMetal   float32
	seatRough   float32
	seatMetal   float32
	paddleRough float32
	paddleMetal float32
}

func mkykPresetSpec(preset string) (mkykPresetDefaults, bool) {
	switch preset {
	case "touring":
		return mkykPresetDefaults{
			length: 5.10, width: 0.58, depth: 0.34, rocker: 0.14, cockpits: 1,
			hullColor: "#f29f05", deckColor: "#e86a17", trimColor: "#1f2428",
			seatColor: "#2e353b", paddleColor: "#262a2e",
			hullRough: 0.22, hullMetal: 0.04,
			deckRough: 0.24, deckMetal: 0.04,
			trimRough: 0.72, trimMetal: 0.06,
			seatRough: 0.68, seatMetal: 0.08,
			paddleRough: 0.28, paddleMetal: 0.18,
		}, true
	case "whitewater":
		return mkykPresetDefaults{
			length: 2.45, width: 0.65, depth: 0.36, rocker: 0.34, cockpits: 1,
			hullColor: "#d92b2b", deckColor: "#ff6b1a", trimColor: "#1b1e22",
			seatColor: "#2b3036", paddleColor: "#f0c419",
			hullRough: 0.38, hullMetal: 0.02,
			deckRough: 0.40, deckMetal: 0.02,
			trimRough: 0.74, trimMetal: 0.05,
			seatRough: 0.72, seatMetal: 0.04,
			paddleRough: 0.32, paddleMetal: 0.12,
		}, true
	case "tandem":
		return mkykPresetDefaults{
			length: 5.80, width: 0.72, depth: 0.38, rocker: 0.12, cockpits: 2,
			hullColor: "#1f78b4", deckColor: "#e6f0f5", trimColor: "#1e2328",
			seatColor: "#323a42", paddleColor: "#2a2f35",
			hullRough: 0.22, hullMetal: 0.04,
			deckRough: 0.25, deckMetal: 0.04,
			trimRough: 0.72, trimMetal: 0.06,
			seatRough: 0.68, seatMetal: 0.08,
			paddleRough: 0.28, paddleMetal: 0.18,
		}, true
	case "inuit":
		return mkykPresetDefaults{
			length: 5.20, width: 0.52, depth: 0.28, rocker: 0.18, cockpits: 1,
			hullColor: "#d8cbb2", deckColor: "#cfc0a4", trimColor: "#6b4a2b",
			seatColor: "#59402a", paddleColor: "#9c7144",
			hullRough: 0.64, hullMetal: 0.0,
			deckRough: 0.66, deckMetal: 0.0,
			trimRough: 0.78, trimMetal: 0.02,
			seatRough: 0.76, seatMetal: 0.0,
			paddleRough: 0.46, paddleMetal: 0.02,
		}, true
	case "fishing":
		return mkykPresetDefaults{
			length: 3.65, width: 0.86, depth: 0.38, rocker: 0.10, cockpits: 1,
			hullColor: "#4b573b", deckColor: "#5f6b47", trimColor: "#252924",
			seatColor: "#3c4238", paddleColor: "#373d36",
			hullRough: 0.42, hullMetal: 0.02,
			deckRough: 0.46, deckMetal: 0.02,
			trimRough: 0.70, trimMetal: 0.12,
			seatRough: 0.66, seatMetal: 0.14,
			paddleRough: 0.34, paddleMetal: 0.14,
		}, true
	default:
		return mkykPresetDefaults{}, false
	}
}

type mkykNormalizedOpts struct {
	preset      string
	spec        mkykPresetDefaults
	length      float64
	width       float64
	depth       float64
	rocker      float64
	cockpits    int
	paddle      bool
	segments    int
	seed        int64
	hullColor   [3]float64
	deckColor   [3]float64
	trimColor   [3]float64
	seatColor   [3]float64
	paddleColor [3]float64
}

func mkykNormalizeOptions(opts MeshKayakOptions) (mkykNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mkykDefaultPreset
	}
	spec, ok := mkykPresetSpec(preset)
	if !ok {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: unsupported preset %q (want touring, whitewater, tandem, inuit, or fishing)", opts.Preset)
	}

	length := opts.Length
	if length == 0 {
		length = spec.length
	}
	if !mkykIsFinite(length) || length < mkykMinLength || length > mkykMaxLength {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: length must be finite and in [%.2f, %.2f], got %v", mkykMinLength, mkykMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = spec.width
	}
	if !mkykIsFinite(width) || width < mkykMinWidth || width > mkykMaxWidth {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: width must be finite and in [%.2f, %.2f], got %v", mkykMinWidth, mkykMaxWidth, opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = spec.depth
	}
	if !mkykIsFinite(depth) || depth < mkykMinDepth || depth > mkykMaxDepth {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: depth must be finite and in [%.2f, %.2f], got %v", mkykMinDepth, mkykMaxDepth, opts.Depth)
	}

	rocker := opts.Rocker
	if rocker < 0 {
		rocker = spec.rocker
	}
	if !mkykIsFinite(rocker) || rocker < mkykMinRocker || rocker > mkykMaxRocker {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: rocker must be finite and in [%.2f, %.2f], got %v", mkykMinRocker, mkykMaxRocker, opts.Rocker)
	}

	cockpits := opts.Cockpits
	if cockpits == 0 {
		cockpits = spec.cockpits
	}
	if cockpits < mkykMinCockpits || cockpits > mkykMaxCockpits {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: cockpits must be in [%d, %d], got %d", mkykMinCockpits, mkykMaxCockpits, opts.Cockpits)
	}

	if opts.Segments < mkykMinSegments || opts.Segments > mkykMaxSegments {
		return mkykNormalizedOpts{}, fmt.Errorf("gen mesh kayak: segments must be in [%d, %d], got %d", mkykMinSegments, mkykMaxSegments, opts.Segments)
	}

	parseColor := func(flagName, raw, fallback string) ([3]float64, error) {
		val := strings.TrimSpace(raw)
		if val == "" {
			val = fallback
		}
		c, err := mkykParseHexRGBLinear(val)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return c, nil
	}

	hullColor, err := parseColor("hull-color", opts.HullColor, spec.hullColor)
	if err != nil {
		return mkykNormalizedOpts{}, err
	}
	deckColor, err := parseColor("deck-color", opts.DeckColor, spec.deckColor)
	if err != nil {
		return mkykNormalizedOpts{}, err
	}
	trimColor, err := parseColor("trim-color", opts.TrimColor, spec.trimColor)
	if err != nil {
		return mkykNormalizedOpts{}, err
	}
	seatColor, err := parseColor("seat-color", opts.SeatColor, spec.seatColor)
	if err != nil {
		return mkykNormalizedOpts{}, err
	}
	paddleColor, err := parseColor("paddle-color", opts.PaddleColor, spec.paddleColor)
	if err != nil {
		return mkykNormalizedOpts{}, err
	}

	return mkykNormalizedOpts{
		preset:      preset,
		spec:        spec,
		length:      length,
		width:       width,
		depth:       depth,
		rocker:      rocker,
		cockpits:    cockpits,
		paddle:      opts.Paddle,
		segments:    opts.Segments,
		seed:        opts.Seed,
		hullColor:   hullColor,
		deckColor:   deckColor,
		trimColor:   trimColor,
		seatColor:   seatColor,
		paddleColor: paddleColor,
	}, nil
}

// BuildMeshKayak constructs a deterministic procedural kayak and paddle watercraft model.
func BuildMeshKayak(opts MeshKayakOptions) (*scenemodel.Built, MeshKayakReport, error) {
	cfg, err := mkykNormalizeOptions(opts)
	if err != nil {
		return nil, MeshKayakReport{}, err
	}

	hull := &mkykSubmesh{}
	deck := &mkykSubmesh{}
	trim := &mkykSubmesh{}
	seat := &mkykSubmesh{}
	paddle := &mkykSubmesh{}
	rng := mkykNewRNG(cfg.seed)

	// Build primary hull & deck loft shared across presets with preset-tuned cross sections.
	mkykBuildHullAndDeck(cfg, rng, hull, deck, trim)

	// Build preset-specific cockpit(s), seats, hatches, rigging, and hardware.
	switch cfg.preset {
	case "touring":
		mkykBuildTouringDetails(cfg, rng, deck, trim, seat)
	case "whitewater":
		mkykBuildWhitewaterDetails(cfg, rng, deck, trim, seat)
	case "tandem":
		mkykBuildTandemDetails(cfg, rng, deck, trim, seat)
	case "inuit":
		mkykBuildInuitDetails(cfg, rng, hull, deck, trim, seat)
	case "fishing":
		mkykBuildFishingDetails(cfg, rng, deck, trim, seat)
	}

	// Build resting double-bladed paddle(s) on the deck when enabled.
	if cfg.paddle {
		mkykBuildPaddles(cfg, rng, trim, paddle)
	}

	type matSpec struct {
		name  string
		sub   *mkykSubmesh
		color [3]float64
		rough float32
		metal float32
	}
	specs := []matSpec{
		{"kayak_hull", hull, cfg.hullColor, cfg.spec.hullRough, cfg.spec.hullMetal},
		{"kayak_deck", deck, cfg.deckColor, cfg.spec.deckRough, cfg.spec.deckMetal},
		{"kayak_trim", trim, cfg.trimColor, cfg.spec.trimRough, cfg.spec.trimMetal},
		{"kayak_seat", seat, cfg.seatColor, cfg.spec.seatRough, cfg.spec.seatMetal},
		{"kayak_paddle", paddle, cfg.paddleColor, cfg.spec.paddleRough, cfg.spec.paddleMetal},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sp.name,
				DoubleSided: sp.name == "kayak_hull" || sp.name == "kayak_paddle" || sp.name == "kayak_trim", // seen from both sides
				BaseColor: math3d.Vec4{
					X: float32(sp.color[0]),
					Y: float32(sp.color[1]),
					Z: float32(sp.color[2]),
					W: 1.0,
				},
				Roughness: sp.rough,
				Metallic:  sp.metal,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kayak")
	if err := root.AddChild(node); err != nil {
		return nil, MeshKayakReport{}, fmt.Errorf("gen mesh kayak: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kayak": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kayak",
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

	rep := MeshKayakReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Rocker:    cfg.rocker,
		Cockpits:  cfg.cockpits,
		Paddle:    cfg.paddle,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mkykCleanVec3(bMin),
		BoundsMax: mkykCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshKayakGLB generates a procedural kayak GLB and writes it atomically to outPath.
func WriteMeshKayakGLB(outPath string, opts MeshKayakOptions) (MeshKayakReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshKayakReport{}, errors.New("gen mesh kayak: output path is required")
	}

	built, rep, err := BuildMeshKayak(opts)
	if err != nil {
		return MeshKayakReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshKayakReport{}, fmt.Errorf("gen mesh kayak: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshKayakReport{}, fmt.Errorf("gen mesh kayak: mkdir: %w", err)
	}
	if err := mkykWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshKayakReport{}, fmt.Errorf("gen mesh kayak: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mkykHullEval evaluates hull beam, keel Y, sheer Y, and deck crown Y at normalized longitudinal
// coordinate u in [-1, 1] (-1 = stern, +1 = bow).
type mkykStation struct {
	z       float64
	halfW   float64
	keelY   float64
	sheerY  float64
	crownY  float64
	ribBump float64
}

func mkykEvalStation(cfg mkykNormalizedOpts, u float64) mkykStation {
	u = mkykClamp(u, -1.0, 1.0)
	au := math.Abs(u)
	z := 0.5 * cfg.length * u

	// Beam envelope tapers smoothly to 0 at bow and stern.
	var halfW float64
	switch cfg.preset {
	case "whitewater":
		// Wide planing midsection with stubby rounded bow and stern.
		t := math.Max(0, 1.0-math.Pow(au, 2.35))
		halfW = 0.5 * cfg.width * math.Pow(t, 0.55)
	case "inuit":
		// Sleek narrow needle-bow Arctic qajaq.
		t := math.Max(0, 1.0-u*u)
		halfW = 0.5 * cfg.width * math.Pow(t, 0.86)
	case "fishing":
		// Broad stable angler hull with flared bow and squared-off stern.
		powExp := 2.85
		if u < 0 {
			powExp = 3.1
		}
		t := math.Max(0, 1.0-math.Pow(au, powExp))
		halfW = 0.5 * cfg.width * math.Pow(t, 0.50)
	case "tandem":
		// Elongated fuller midbody for two paddlers.
		t := math.Max(0, 1.0-math.Pow(au, 2.35))
		halfW = 0.5 * cfg.width * math.Pow(t, 0.72)
	default: // touring
		// Classic sea-kayak Swede-form taper (slightly sleeker bow entry).
		asym := u + 0.04*(1.0-u*u)
		asym = mkykClamp(asym, -1.0, 1.0)
		t := math.Max(0, 1.0-asym*asym)
		halfW = 0.5 * cfg.width * math.Pow(t, 0.74)
	}

	// Keel rocker curve (minimum 0 at midship so hull rests at Y = 0).
	rockerH := cfg.rocker * cfg.depth
	bowBoost := 1.0
	if u > 0 {
		switch cfg.preset {
		case "touring", "inuit":
			bowBoost = 1.28
		case "whitewater":
			bowBoost = 1.18
		case "fishing":
			bowBoost = 1.15
		}
	}
	rockerPow := 2.4
	if cfg.preset == "whitewater" {
		rockerPow = 2.0
	}
	keelY := rockerH * bowBoost * math.Pow(au, rockerPow)

	// Depth envelope: tapers down toward tips while retaining upturned bow/stern sheer.
	depthEnv := 0.36 + 0.64*math.Pow(math.Max(0, 1.0-au*au), 0.55)
	if cfg.preset == "inuit" {
		depthEnv = 0.30 + 0.70*math.Pow(math.Max(0, 1.0-au*au), 0.65)
	} else if cfg.preset == "fishing" {
		depthEnv = 0.52 + 0.48*math.Pow(math.Max(0, 1.0-math.Pow(au, 2.6)), 0.45)
	}

	sheerFrac := 0.64
	crownFrac := 1.00
	switch cfg.preset {
	case "whitewater":
		sheerFrac = 0.52
		// Pronounced domed knee deck over cockpit, flattening toward ends.
		crownFrac = 0.76 + 0.28*math.Exp(-6.5*(u-0.06)*(u-0.06))
	case "inuit":
		sheerFrac = 0.60
		crownFrac = 0.94
	case "fishing":
		sheerFrac = 0.78
		crownFrac = 0.92
	}

	// Slight sheer upsweep at bow and stern for authentic watercraft lines.
	sheerSweep := 0.08 * cfg.depth * math.Pow(au, 2.2)
	if u > 0 {
		sheerSweep *= 1.35
	}

	localDepth := cfg.depth * depthEnv
	sheerY := keelY + localDepth*sheerFrac + sheerSweep
	crownY := keelY + localDepth*crownFrac + sheerSweep

	// Subtle transverse skin-on-frame rib undulations for Inuit qajaq.
	ribBump := 0.0
	if cfg.preset == "inuit" && au < 0.88 {
		ribPhase := math.Sin(u * math.Pi * 18.0)
		ribBump = 0.0045 * cfg.width * (0.5 + 0.5*ribPhase) * (1.0 - au)
	}

	return mkykStation{
		z:       z,
		halfW:   halfW,
		keelY:   keelY,
		sheerY:  sheerY,
		crownY:  crownY,
		ribBump: ribBump,
	}
}

// mkykCrossPoint evaluates a point on the hull or deck cross-section at station st.
// s in [-1, 1] runs from port sheer (-1) through centerline (0) to starboard sheer (+1).
func mkykCrossPoint(cfg mkykNormalizedOpts, st mkykStation, s float64, upper bool) mkykVec3 {
	as := math.Abs(s)
	x := st.halfW * s

	if !upper {
		// Lower hull from keel (s=0) to sheerline (|s|=1).
		var yFrac float64
		switch cfg.preset {
		case "whitewater":
			// Flat planing hull bottom turning sharply into vertical sidewalls.
			yFrac = math.Pow(as, 3.2)
		case "inuit":
			// Hard-chined Greenland skin-on-frame hull (distinct keel and chine).
			if as < 0.62 {
				yFrac = 0.42 * (as / 0.62)
			} else {
				yFrac = 0.42 + 0.58*((as-0.62)/0.38)
			}
			// Add subtle rib relief along lower hull.
			if st.halfW > 1e-4 {
				x += mkykSign(s) * st.ribBump * math.Sin(as*math.Pi)
			}
		case "fishing":
			// Wide stable flat-chined angler hull for standing stability (grounded at Y = 0).
			if as <= 0.32 {
				yFrac = 0
			} else {
				yFrac = math.Pow((as-0.32)/0.68, 2.2)
			}
		default: // touring & tandem
			// Shallow V-hull with soft chines for tracking.
			yFrac = 0.28*as + 0.72*math.Pow(as, 2.3)
		}
		y := st.keelY + (st.sheerY-st.keelY)*yFrac
		return mkykVec3{x, y, st.z}
	}

	// Upper deck from sheerline (|s|=1) to centerline crown (s=0).
	var crownShape float64
	switch cfg.preset {
	case "inuit":
		// Peaked ridged Greenland deck.
		crownShape = 1.0 - math.Pow(as, 1.15)
	case "fishing":
		// Recessed flatter sit-on-top working deck with raised gunwale coaming edges.
		if as > 0.78 {
			crownShape = 0.55 + 0.45*((1.0-as)/0.22)
		} else {
			// Flat recessed deck well.
			crownShape = 0.52 + 0.08*(1.0-as*as)
		}
	case "whitewater":
		// Smooth rounded dome deck.
		crownShape = math.Cos(as * math.Pi * 0.5)
	default: // touring & tandem
		// Gently ridged foredeck/aftdeck crown.
		crownShape = math.Pow(math.Max(0, 1.0-as*as), 0.78)
	}
	y := st.sheerY + (st.crownY-st.sheerY)*crownShape
	return mkykVec3{x, y, st.z}
}

// mkykDeckSurfaceY returns the deck surface Y at (x, z) for seating hardware cleanly on the deck.
func mkykDeckSurfaceY(cfg mkykNormalizedOpts, x, z float64) float64 {
	u := mkykClamp(2.0*z/cfg.length, -1.0, 1.0)
	st := mkykEvalStation(cfg, u)
	if st.halfW < 1e-5 {
		return st.crownY
	}
	s := mkykClamp(x/st.halfW, -1.0, 1.0)
	return mkykCrossPoint(cfg, st, s, true).y
}

// mkykBuildHullAndDeck lofts the lower hull (hull submesh), upper deck (deck submesh),
// and sheerline rub-rail seam strip (trim submesh).
func mkykBuildHullAndDeck(cfg mkykNormalizedOpts, rng *mkykRNG, hull, deck, trim *mkykSubmesh) {
	nz := cfg.segments * 2
	if nz < 16 {
		nz = 16
	}
	ns := cfg.segments
	if ns < 8 {
		ns = 8
	}
	// Make ns even so s=0 (keel / deck ridge centerline) is an exact vertex row.
	if ns%2 != 0 {
		ns++
	}

	stations := make([]mkykStation, nz+1)
	for i := 0; i <= nz; i++ {
		u := -1.0 + 2.0*float64(i)/float64(nz)
		stations[i] = mkykEvalStation(cfg, u)
	}

	loftSurface := func(target *mkykSubmesh, upper bool) {
		grid := make([][]mkykVec3, nz+1)
		norms := make([][]mkykVec3, nz+1)
		for i := 0; i <= nz; i++ {
			grid[i] = make([]mkykVec3, ns+1)
			norms[i] = make([]mkykVec3, ns+1)
			for j := 0; j <= ns; j++ {
				s := -1.0 + 2.0*float64(j)/float64(ns)
				grid[i][j] = mkykCrossPoint(cfg, stations[i], s, upper)
			}
		}

		// Compute smooth outward normals via central finite differences.
		for i := 0; i <= nz; i++ {
			i0, i1 := i-1, i+1
			if i0 < 0 {
				i0 = 0
			}
			if i1 > nz {
				i1 = nz
			}
			for j := 0; j <= ns; j++ {
				j0, j1 := j-1, j+1
				if j0 < 0 {
					j0 = 0
				}
				if j1 > ns {
					j1 = ns
				}
				tz := mkykSub(grid[i1][j], grid[i0][j])
				ts := mkykSub(grid[i][j1], grid[i][j0])
				// For upper deck, outward is +Y => tz x ts points +Y when tz=(0,0,+) and ts=(+,0,0) -> (0,1,0).
				// Wait: (0,0,1) x (1,0,0) = (0, 1, 0)!
				// For lower hull, outward is -Y => ts x tz points -Y.
				var n mkykVec3
				if upper {
					n = mkykCross(tz, ts)
				} else {
					n = mkykCross(ts, tz)
				}
				if mkykLen(n) < 1e-9 {
					if upper {
						n = mkykVec3{0, 1, 0}
					} else {
						n = mkykVec3{0, -1, 0}
					}
				} else {
					n = mkykUnit(n)
				}
				norms[i][j] = n
			}
		}

		for i := 0; i < nz; i++ {
			v0 := float64(i) / float64(nz)
			v1 := float64(i+1) / float64(nz)
			for j := 0; j < ns; j++ {
				u0 := float64(j) / float64(ns)
				u1 := float64(j+1) / float64(ns)

				p00 := grid[i][j]
				p10 := grid[i+1][j]
				p11 := grid[i+1][j+1]
				p01 := grid[i][j+1]

				n00 := norms[i][j]
				n10 := norms[i+1][j]
				n11 := norms[i+1][j+1]
				n01 := norms[i][j+1]

				mkykAddQuadGuided(target, p00, p10, p11, p01, n00, n10, n11, n01, u0, v0, u0, v1, u1, v1, u1, v0)
			}
		}
	}

	loftSurface(hull, false)
	loftSurface(deck, true)

	// Add sleek sheerline rub-rail / hull-deck seam tape along both sides.
	railR := 0.0085 * cfg.width
	if cfg.preset == "inuit" {
		railR = 0.014 * cfg.width
	} else if cfg.preset == "fishing" {
		railR = 0.011 * cfg.width
	}
	railSegs := 6
	for _, side := range []float64{-1.0, 1.0} {
		pts := make([]mkykVec3, 0, nz+1)
		for i := 0; i <= nz; i++ {
			st := stations[i]
			pts = append(pts, mkykVec3{side * st.halfW, st.sheerY, st.z})
		}
		mkykAddTubePolyline(trim, pts, railR, railSegs, false)
	}

	// Subtle seed-driven micro-jitter used later in hardware; consume one draw here to keep RNG stream active.
	_ = rng.Float64()
}

// mkykAddCockpit builds a recessed cockpit tub, raised rolled oval/keyhole coaming rim,
// and contoured seat pan + backrest inside the cockpit at longitudinal position cz.
func mkykAddCockpit(cfg mkykNormalizedOpts, deck, trim, seat *mkykSubmesh, cz, rx, rz float64, keyhole bool) {
	ringSegs := cfg.segments
	if ringSegs < 16 {
		ringSegs = 16
	}
	if ringSegs > 40 {
		ringSegs = 40
	}

	// Evaluate oval/keyhole perimeter radius as function of angle a (a=0 is bow +Z, a=pi is stern -Z).
	evalPerim := func(a float64, scale float64) (float64, float64) {
		ca := math.Cos(a)
		sa := math.Sin(a)
		widthMod := 1.0
		if keyhole && ca > 0 {
			// Slightly narrower forward thigh-brace pinch for modern keyhole cockpit.
			widthMod = 1.0 - 0.16*ca*ca
		}
		x := rx * scale * widthMod * sa
		z := cz + rz*scale*ca
		return x, z
	}

	coamingH := 0.095 * cfg.depth
	lipR := 0.016 * cfg.width
	if cfg.preset == "inuit" {
		coamingH = 0.085 * cfg.depth
		lipR = 0.013 * cfg.width
	} else if cfg.preset == "whitewater" {
		coamingH = 0.125 * cfg.depth
		lipR = 0.019 * cfg.width
	}

	// Build vertical coaming wall (rising from deck surface up by coamingH).
	topPts := make([]mkykVec3, ringSegs+1)
	botPts := make([]mkykVec3, ringSegs+1)
	for i := 0; i <= ringSegs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		x, z := evalPerim(a, 1.0)
		baseY := mkykDeckSurfaceY(cfg, x, z) - 0.012*cfg.depth
		topY := baseY + coamingH
		botPts[i] = mkykVec3{x, baseY, z}
		topPts[i] = mkykVec3{x, topY, z}
	}

	// Outer coaming collar wall.
	for i := 0; i < ringSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(ringSegs)
		n0 := mkykUnit(mkykVec3{math.Sin(a0), 0.15, math.Cos(a0)})
		n1 := mkykUnit(mkykVec3{math.Sin(a1), 0.15, math.Cos(a1)})
		u0 := float64(i) / float64(ringSegs)
		u1 := float64(i+1) / float64(ringSegs)
		mkykAddQuadGuided(trim, botPts[i], botPts[i+1], topPts[i+1], topPts[i], n0, n1, n1, n0, u0, 0, u1, 0, u1, 1, u0, 1)
	}

	// Rolled coaming lip tube around top perimeter (sprayskirt lip).
	mkykAddTubePolyline(trim, topPts, lipR, 8, true)

	// Dark interior cockpit floor/tub liner recessed slightly below deck crown so cockpit reads clearly.
	floorY := mkykDeckSurfaceY(cfg, 0, cz) - 0.055*cfg.depth
	minFloorY := mkykEvalStation(cfg, 2.0*cz/cfg.length).keelY + 0.03*cfg.depth
	if floorY < minFloorY {
		floorY = minFloorY
	}
	centerIdx := trim.AddVertex(0, floorY, cz, 0, 1, 0, 0.5, 0.5)
	ringIdx := make([]uint32, ringSegs+1)
	for i := 0; i <= ringSegs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		x, z := evalPerim(a, 0.94)
		ringIdx[i] = trim.AddVertex(x, floorY+0.008*cfg.depth, z, 0, 1, 0, 0.5+0.45*math.Sin(a), 0.5+0.45*math.Cos(a))
	}
	for i := 0; i < ringSegs; i++ {
		trim.AddTri(centerIdx, ringIdx[i], ringIdx[i+1])
	}

	// Contoured ergonomic seat pan inside the cockpit.
	seatW := rx * 1.48
	seatL := rz * 0.72
	seatCenterZ := cz - rz*0.18
	seatBaseY := floorY + 0.015*cfg.depth
	mkykAddBox(seat, mkykVec3{0, seatBaseY + 0.025*cfg.depth, seatCenterZ}, mkykVec3{seatW, 0.05 * cfg.depth, seatL}, 0)

	// Side hip bolsters.
	for _, side := range []float64{-1.0, 1.0} {
		mkykAddBox(seat,
			mkykVec3{side * seatW * 0.45, seatBaseY + 0.075*cfg.depth, seatCenterZ - seatL*0.05},
			mkykVec3{0.07 * seatW, 0.11 * cfg.depth, seatL * 0.85},
			0)
	}

	// Contoured backrest leaning slightly aft at rear of cockpit.
	backZ := cz - rz*0.56
	backH := 0.28 * cfg.depth
	if cfg.preset == "inuit" {
		backH = 0.16 * cfg.depth
	}
	backW := rx * 1.38
	backSegs := 8
	for i := 0; i < backSegs; i++ {
		t0 := -0.5 + float64(i)/float64(backSegs)
		t1 := -0.5 + float64(i+1)/float64(backSegs)
		x0 := t0 * backW
		x1 := t1 * backW
		// Curved lumbar wrap.
		dz0 := 0.18 * rz * (t0 * t0)
		dz1 := 0.18 * rz * (t1 * t1)
		p0 := mkykVec3{x0, seatBaseY + 0.04*cfg.depth, backZ + dz0}
		p1 := mkykVec3{x1, seatBaseY + 0.04*cfg.depth, backZ + dz1}
		p2 := mkykVec3{x1, seatBaseY + 0.04*cfg.depth + backH, backZ + dz1 - 0.04*rz}
		p3 := mkykVec3{x0, seatBaseY + 0.04*cfg.depth + backH, backZ + dz0 - 0.04*rz}
		thick := mkykVec3{0, 0, -0.024 * cfg.depth}
		mkykAddThickQuad(seat, p0, p1, p2, p3, thick)
	}

	// Subtle deck-colored cockpit knee-pad trim lip on fore side for visual contrast.
	_ = deck
}

// mkykAddHatchCover places a watertight oval/circular rubber hatch cover on the deck at z = cz.
func mkykAddHatchCover(cfg mkykNormalizedOpts, trim *mkykSubmesh, cz, rx, rz float64) {
	segs := cfg.segments
	if segs < 12 {
		segs = 12
	}
	if segs > 28 {
		segs = 28
	}
	rimH := 0.032 * cfg.depth
	domeH := 0.024 * cfg.depth

	// Rim cylinder conformed to deck curvature.
	bot := make([]mkykVec3, segs+1)
	top := make([]mkykVec3, segs+1)
	for i := 0; i <= segs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		x := rx * math.Sin(a)
		z := cz + rz*math.Cos(a)
		y := mkykDeckSurfaceY(cfg, x, z) - 0.006*cfg.depth
		bot[i] = mkykVec3{x, y, z}
		top[i] = mkykVec3{x, y + rimH, z}
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		n0 := mkykUnit(mkykVec3{math.Sin(a0), 0.1, math.Cos(a0)})
		n1 := mkykUnit(mkykVec3{math.Sin(a1), 0.1, math.Cos(a1)})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mkykAddQuadGuided(trim, bot[i], bot[i+1], top[i+1], top[i], n0, n1, n1, n0, u0, 0, u1, 0, u1, 1, u0, 1)
	}

	// Raised domed rubber lid cap.
	centerY := mkykDeckSurfaceY(cfg, 0, cz) + rimH + domeH
	centerIdx := trim.AddVertex(0, centerY, cz, 0, 1, 0, 0.5, 0.5)
	ringIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		n := mkykUnit(mkykVec3{0.28 * math.Sin(a), 0.96, 0.28 * math.Cos(a)})
		ringIdx[i] = trim.AddVertex(top[i].x, top[i].y, top[i].z, n.x, n.y, n.z, 0.5+0.5*math.Sin(a), 0.5+0.5*math.Cos(a))
	}
	for i := 0; i < segs; i++ {
		trim.AddTri(centerIdx, ringIdx[i], ringIdx[i+1])
	}
}

// mkykAddDeckBungees adds crisscrossing elastic deck rigging cords and small deck pad-eyes between z0 and z1.
func mkykAddDeckBungees(cfg mkykNormalizedOpts, trim *mkykSubmesh, z0, z1 float64, pairs int, cordR float64, rng *mkykRNG) {
	if pairs < 1 {
		return
	}
	lift := cordR * 1.45
	padR := cordR * 1.9
	anchors := make([][2]mkykVec3, pairs+1)
	for i := 0; i <= pairs; i++ {
		t := float64(i) / float64(pairs)
		z := z0 + (z1-z0)*t
		st := mkykEvalStation(cfg, 2.0*z/cfg.length)
		ax := st.halfW * 0.62
		if ax < 0.04*cfg.width {
			ax = 0.04 * cfg.width
		}
		for sideIdx, side := range []float64{-1.0, 1.0} {
			x := side * ax
			y := mkykDeckSurfaceY(cfg, x, z) + lift
			anchors[i][sideIdx] = mkykVec3{x, y, z}
			// Small pad-eye deck fitting.
			mkykAddCylinderOriented(trim,
				mkykVec3{x, y - lift, z},
				mkykVec3{x, y + padR*0.4, z},
				padR, padR*0.75, 6, 0, false, false, true)
		}
	}

	addCordSpan := func(a, b mkykVec3) {
		steps := 4
		pts := make([]mkykVec3, steps+1)
		sag := (0.002 + rng.Float64()*0.002) * cfg.depth
		for s := 0; s <= steps; s++ {
			f := float64(s) / float64(steps)
			px := a.x + (b.x-a.x)*f
			pz := a.z + (b.z-a.z)*f
			py := mkykDeckSurfaceY(cfg, px, pz) + lift + sag*math.Sin(f*math.Pi)
			pts[s] = mkykVec3{px, py, pz}
		}
		mkykAddTubePolyline(trim, pts, cordR, 5, false)
	}

	for i := 0; i < pairs; i++ {
		// Crisscross X pattern + transverse strap.
		addCordSpan(anchors[i][0], anchors[i+1][1])
		addCordSpan(anchors[i][1], anchors[i+1][0])
		addCordSpan(anchors[i][0], anchors[i][1])
	}
	addCordSpan(anchors[pairs][0], anchors[pairs][1])
}

// mkykAddSternRudder adds a stern rudder mount bracket and hydrofoil rudder blade at the stern (-Z).
func mkykAddSternRudder(cfg mkykNormalizedOpts, trim *mkykSubmesh, rng *mkykRNG) {
	sternZ := -0.495 * cfg.length
	st := mkykEvalStation(cfg, -0.98)
	mountY := st.crownY
	// Keep rudder bottom strictly above Y = 0 so the hull keel remains grounded at Y = 0.
	bladeLen := math.Min(0.24*cfg.depth, math.Max(0.06, mountY-0.02))
	if bladeLen < 0.04 {
		bladeLen = 0.04
	}
	yaw := (rng.Float64() - 0.5) * 0.14 // subtle deterministic rudder deflection

	// Stern rudder gudgeon/pintle bracket.
	mkykAddBox(trim, mkykVec3{0, mountY - 0.01*cfg.depth, sternZ - 0.025*cfg.length},
		mkykVec3{0.055 * cfg.width, 0.06 * cfg.depth, 0.05 * cfg.length}, 0)

	// Hydrofoil blade extending aft and slightly downward.
	pivotZ := sternZ - 0.038*cfg.length
	chord := 0.045 * cfg.length
	thick := 0.016 * cfg.width
	nx := math.Sin(yaw)
	nz := -math.Cos(yaw)

	pTopF := mkykVec3{0, mountY + 0.01*cfg.depth, pivotZ}
	pTopA := mkykVec3{nx * chord * 0.85, mountY - 0.01*cfg.depth, pivotZ + nz*chord*0.85}
	pBotA := mkykVec3{nx * chord, mountY - bladeLen, pivotZ + nz*chord}
	pBotF := mkykVec3{0, mountY - bladeLen*0.82, pivotZ + nz*chord*0.18}
	mkykAddThickQuad(trim, pTopF, pTopA, pBotA, pBotF, mkykVec3{thick, 0, 0})
}

// mkykAddToggleHandles places bow and stern carry toggle handles.
func mkykAddToggleHandles(cfg mkykNormalizedOpts, trim *mkykSubmesh) {
	for _, end := range []float64{-1.0, 1.0} {
		zAnchor := end * 0.465 * cfg.length
		zTip := end * 0.495 * cfg.length
		yA := mkykDeckSurfaceY(cfg, 0, zAnchor) + 0.012*cfg.depth
		yT := mkykDeckSurfaceY(cfg, 0, zTip) + 0.020*cfg.depth
		cordR := 0.008 * cfg.width
		mkykAddCylinderOriented(trim, mkykVec3{0, yA, zAnchor}, mkykVec3{0, yT, zTip}, cordR, cordR, 6, 0, false, true, true)
		// T-toggle grip bar perpendicular to centerline.
		gripW := 0.095 * cfg.width
		mkykAddCylinderOriented(trim,
			mkykVec3{-gripW, yT + 0.01*cfg.depth, zTip},
			mkykVec3{gripW, yT + 0.01*cfg.depth, zTip},
			cordR*1.6, cordR*1.6, 8, 0, false, true, true)
	}
}

func mkykBuildTouringDetails(cfg mkykNormalizedOpts, rng *mkykRNG, deck, trim, seat *mkykSubmesh) {
	if cfg.cockpits == 2 {
		mkykBuildTandemDetails(cfg, rng, deck, trim, seat)
		return
	}
	// Single ocean touring cockpit slightly aft of midship.
	cz := -0.04 * cfg.length
	rx := 0.34 * cfg.width
	rz := 0.088 * cfg.length
	mkykAddCockpit(cfg, deck, trim, seat, cz, rx, rz, true)

	// Fore & aft watertight rubber hatch covers + day hatch.
	mkykAddHatchCover(cfg, trim, 0.25*cfg.length, 0.24*cfg.width, 0.048*cfg.length)
	mkykAddHatchCover(cfg, trim, -0.27*cfg.length, 0.26*cfg.width, 0.056*cfg.length)
	mkykAddHatchCover(cfg, trim, -0.165*cfg.length, 0.16*cfg.width, 0.024*cfg.length)

	// Crisscrossing fore & aft deck bungee rigging cords.
	cordR := 0.0065 * cfg.width
	mkykAddDeckBungees(cfg, trim, 0.08*cfg.length, 0.21*cfg.length, 2, cordR, rng)
	mkykAddDeckBungees(cfg, trim, -0.41*cfg.length, -0.32*cfg.length, 2, cordR, rng)

	// Stern rudder fin & bow/stern toggle handles.
	mkykAddSternRudder(cfg, trim, rng)
	mkykAddToggleHandles(cfg, trim)
}

func mkykBuildTandemDetails(cfg mkykNormalizedOpts, rng *mkykRNG, deck, trim, seat *mkykSubmesh) {
	rx := 0.34 * cfg.width
	rz := 0.074 * cfg.length
	if cfg.cockpits == 1 {
		mkykAddCockpit(cfg, deck, trim, seat, -0.04*cfg.length, rx, rz*1.15, true)
	} else {
		// Twin touring cockpits (fore and aft paddlers).
		mkykAddCockpit(cfg, deck, trim, seat, 0.165*cfg.length, rx, rz, true)
		mkykAddCockpit(cfg, deck, trim, seat, -0.195*cfg.length, rx, rz, true)
		// Center dry-storage hatch between cockpits.
		mkykAddHatchCover(cfg, trim, -0.015*cfg.length, 0.20*cfg.width, 0.032*cfg.length)
	}

	// Fore and aft watertight hatches.
	mkykAddHatchCover(cfg, trim, 0.345*cfg.length, 0.22*cfg.width, 0.042*cfg.length)
	mkykAddHatchCover(cfg, trim, -0.365*cfg.length, 0.22*cfg.width, 0.044*cfg.length)

	// Fore & aft bungee rigging.
	cordR := 0.006 * cfg.width
	mkykAddDeckBungees(cfg, trim, 0.26*cfg.length, 0.32*cfg.length, 1, cordR, rng)
	mkykAddDeckBungees(cfg, trim, -0.44*cfg.length, -0.39*cfg.length, 1, cordR, rng)

	mkykAddSternRudder(cfg, trim, rng)
	mkykAddToggleHandles(cfg, trim)
}

func mkykBuildWhitewaterDetails(cfg mkykNormalizedOpts, rng *mkykRNG, deck, trim, seat *mkykSubmesh) {
	// High-walled keyhole cockpit centered slightly aft.
	if cfg.cockpits == 2 {
		mkykAddCockpit(cfg, deck, trim, seat, 0.15*cfg.length, 0.35*cfg.width, 0.12*cfg.length, true)
		mkykAddCockpit(cfg, deck, trim, seat, -0.18*cfg.length, 0.35*cfg.width, 0.12*cfg.length, true)
	} else {
		mkykAddCockpit(cfg, deck, trim, seat, -0.03*cfg.length, 0.36*cfg.width, 0.165*cfg.length, true)
	}

	// Reinforced bow & stern skid-plate bumper caps.
	for _, end := range []float64{-1.0, 1.0} {
		z0 := end * 0.455 * cfg.length
		z1 := end * 0.500 * cfg.length
		st0 := mkykEvalStation(cfg, 2.0*z0/cfg.length)
		st1 := mkykEvalStation(cfg, 2.0*z1/cfg.length)
		p0 := mkykVec3{0, 0.5 * (st0.keelY + st0.crownY), z0}
		p1 := mkykVec3{0, 0.5 * (st1.keelY + st1.crownY), z1}
		r0 := math.Max(0.04*cfg.width, st0.halfW*0.58)
		r1 := math.Max(0.028*cfg.width, st1.halfW*0.42+0.025*cfg.width)
		mkykAddCylinderOriented(trim, p0, p1, r0, r1, 10, 0, false, true, true)
	}

	// Wide heavy-duty river-runner grab handles fore, aft, and flanking the cockpit.
	barR := 0.015 * cfg.width
	addArchHandle := func(p0, p1 mkykVec3, archH float64) {
		steps := 6
		pts := make([]mkykVec3, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			px := p0.x + (p1.x-p0.x)*t
			pz := p0.z + (p1.z-p0.z)*t
			py := p0.y + (p1.y-p0.y)*t + archH*math.Sin(t*math.Pi)
			pts[i] = mkykVec3{px, py, pz}
		}
		mkykAddTubePolyline(trim, pts, barR, 6, false)
	}

	// Fore and aft wide transverse grab handles.
	for _, zFrac := range []float64{0.34, -0.36} {
		z := zFrac * cfg.length
		st := mkykEvalStation(cfg, 2.0*z/cfg.length)
		hx := st.halfW * 0.55
		y := mkykDeckSurfaceY(cfg, hx, z)
		addArchHandle(mkykVec3{-hx, y, z}, mkykVec3{hx, y, z}, 0.085*cfg.depth)
	}

	// Flanking security grab bars beside the rear deck.
	for _, side := range []float64{-1.0, 1.0} {
		zA := -0.22 * cfg.length
		zB := -0.30 * cfg.length
		stA := mkykEvalStation(cfg, 2.0*zA/cfg.length)
		stB := mkykEvalStation(cfg, 2.0*zB/cfg.length)
		xA := side * stA.halfW * 0.62
		xB := side * stB.halfW * 0.62
		addArchHandle(
			mkykVec3{xA, mkykDeckSurfaceY(cfg, xA, zA), zA},
			mkykVec3{xB, mkykDeckSurfaceY(cfg, xB, zB), zB},
			0.065*cfg.depth)
	}

	// Compact stern drain plug.
	zPlug := -0.42 * cfg.length
	yPlug := mkykDeckSurfaceY(cfg, 0.04*cfg.width, zPlug)
	mkykAddCylinderOriented(trim,
		mkykVec3{0.04 * cfg.width, yPlug - 0.005, zPlug},
		mkykVec3{0.04 * cfg.width, yPlug + 0.025*cfg.depth, zPlug},
		0.020*cfg.width, 0.018*cfg.width, 8, rng.Float64()*math.Pi, false, false, true)
}

func mkykBuildInuitDetails(cfg mkykNormalizedOpts, rng *mkykRNG, hull, deck, trim, seat *mkykSubmesh) {
	// Traditional narrow round/oval steam-bent wooden coaming.
	rx := 0.36 * cfg.width
	rz := 0.062 * cfg.length
	if cfg.cockpits == 2 {
		mkykAddCockpit(cfg, deck, trim, seat, 0.14*cfg.length, rx, rz, false)
		mkykAddCockpit(cfg, deck, trim, seat, -0.18*cfg.length, rx, rz, false)
	} else {
		mkykAddCockpit(cfg, deck, trim, seat, -0.05*cfg.length, rx, rz, false)
	}

	// Exposed external deck ridge stringer & transverse rawhide lashing thongs with carved beads.
	cordR := 0.009 * cfg.width
	thongZs := []float64{0.34, 0.24, 0.15, 0.08, -0.18, -0.28, -0.37}
	for _, zf := range thongZs {
		z := zf * cfg.length
		st := mkykEvalStation(cfg, 2.0*z/cfg.length)
		if st.halfW < 0.05*cfg.width {
			continue
		}
		steps := 8
		pts := make([]mkykVec3, steps+1)
		for s := 0; s <= steps; s++ {
			frac := -1.0 + 2.0*float64(s)/float64(steps)
			x := st.halfW * 0.96 * frac
			y := mkykDeckSurfaceY(cfg, x, z) + cordR*1.15
			pts[s] = mkykVec3{x, y, z}
		}
		mkykAddTubePolyline(trim, pts, cordR, 5, false)

		// Traditional bone/wood tensioning bead near centerline.
		bx := (rng.Float64() - 0.5) * 0.22 * st.halfW
		by := mkykDeckSurfaceY(cfg, bx, z) + cordR*1.35
		mkykAddCylinderOriented(trim,
			mkykVec3{bx - cordR*1.6, by, z},
			mkykVec3{bx + cordR*1.6, by, z},
			cordR*1.85, cordR*1.85, 6, 0, false, true, true)
	}

	// External stitched keel strip along bottom centerline (stays >= Y = 0).
	keelR := 0.006 * cfg.width
	keelPts := make([]mkykVec3, 0, 21)
	for i := 0; i <= 20; i++ {
		u := -0.94 + 1.88*float64(i)/20.0
		st := mkykEvalStation(cfg, u)
		keelPts = append(keelPts, mkykVec3{0, st.keelY + keelR, st.z})
	}
	mkykAddTubePolyline(trim, keelPts, keelR, 5, false)
	_ = hull
}

func mkykBuildFishingDetails(cfg mkykNormalizedOpts, rng *mkykRNG, deck, trim, seat *mkykSubmesh) {
	// Sit-on-top angler kayak: elevated framed stadium seat(s), rear crate well, dual rod holders,
	// molded footwells, and center tackle hatch.
	seatPositions := []float64{-0.06 * cfg.length}
	if cfg.cockpits == 2 {
		seatPositions = []float64{0.14 * cfg.length, -0.18 * cfg.length}
	}

	frameR := 0.013 * cfg.width
	for _, sz := range seatPositions {
		st := mkykEvalStation(cfg, 2.0*sz/cfg.length)
		sw := math.Min(0.56*cfg.width, st.halfW*1.35)
		sd := 0.115 * cfg.length
		deckY := mkykDeckSurfaceY(cfg, 0, sz)
		seatH := 0.24 * cfg.depth
		backH := 0.72 * cfg.depth

		// Tubular aluminum seat frame legs (4 corners + crossbars).
		for _, sx := range []float64{-0.46 * sw, 0.46 * sw} {
			yF := mkykDeckSurfaceY(cfg, sx, sz+0.42*sd)
			yR := mkykDeckSurfaceY(cfg, sx, sz-0.42*sd)
			topY := deckY + seatH
			// Front & rear vertical legs.
			mkykAddCylinderOriented(trim, mkykVec3{sx, yF, sz + 0.42*sd}, mkykVec3{sx, topY, sz + 0.42*sd}, frameR, frameR, 8, 0, false, true, true)
			mkykAddCylinderOriented(trim, mkykVec3{sx, yR, sz - 0.42*sd}, mkykVec3{sx, topY, sz - 0.42*sd}, frameR, frameR, 8, 0, false, true, true)
			// Side seat rail + angled backrest upright.
			mkykAddCylinderOriented(trim, mkykVec3{sx, topY, sz + 0.44*sd}, mkykVec3{sx, topY, sz - 0.44*sd}, frameR, frameR, 8, 0, false, true, true)
			mkykAddCylinderOriented(trim, mkykVec3{sx, topY, sz - 0.42*sd}, mkykVec3{sx, topY + backH, sz - 0.56*sd}, frameR, frameR, 8, 0, false, true, true)
		}
		// Top & bottom crossbars.
		topY := deckY + seatH
		mkykAddCylinderOriented(trim, mkykVec3{-0.46 * sw, topY, sz + 0.42*sd}, mkykVec3{0.46 * sw, topY, sz + 0.42*sd}, frameR, frameR, 8, 0, false, true, true)
		mkykAddCylinderOriented(trim, mkykVec3{-0.46 * sw, topY + backH, sz - 0.56*sd}, mkykVec3{0.46 * sw, topY + backH, sz - 0.56*sd}, frameR, frameR, 8, 0, false, true, true)

		// Breathable mesh seat cushion & tall stadium backrest.
		mkykAddBox(seat, mkykVec3{0, topY + 0.02*cfg.depth, sz}, mkykVec3{sw * 0.90, 0.045 * cfg.depth, sd * 0.84}, 0)
		p0 := mkykVec3{-0.44 * sw, topY + 0.04*cfg.depth, sz - 0.42*sd}
		p1 := mkykVec3{0.44 * sw, topY + 0.04*cfg.depth, sz - 0.42*sd}
		p2 := mkykVec3{0.44 * sw, topY + backH - 0.02*cfg.depth, sz - 0.55*sd}
		p3 := mkykVec3{-0.44 * sw, topY + backH - 0.02*cfg.depth, sz - 0.55*sd}
		mkykAddThickQuad(seat, p0, p1, p2, p3, mkykVec3{0, 0, -0.03 * cfg.depth})

		// Molded adjustable footwell pegs forward of the seat.
		for _, side := range []float64{-1.0, 1.0} {
			fz := sz + 0.14*cfg.length
			fx := side * 0.24 * cfg.width
			fy := mkykDeckSurfaceY(cfg, fx, fz)
			mkykAddBox(trim, mkykVec3{fx, fy + 0.03*cfg.depth, fz}, mkykVec3{0.05 * cfg.width, 0.06 * cfg.depth, 0.045 * cfg.length}, 0)
		}
	}

	// Rear tank/crate well raised rectangular perimeter lip + crisscrossing bungee retainers.
	wellZ := -0.32 * cfg.length
	wellW := 0.48 * cfg.width
	wellL := 0.18 * cfg.length
	wellY := mkykDeckSurfaceY(cfg, 0, wellZ)
	wallH := 0.08 * cfg.depth
	wallT := 0.025 * cfg.width
	// Four perimeter walls of the rear crate well.
	mkykAddBox(trim, mkykVec3{0, wellY + wallH*0.5, wellZ + wellL*0.5}, mkykVec3{wellW, wallH, wallT}, 0)
	mkykAddBox(trim, mkykVec3{0, wellY + wallH*0.5, wellZ - wellL*0.5}, mkykVec3{wellW, wallH, wallT}, 0)
	mkykAddBox(trim, mkykVec3{-wellW * 0.5, wellY + wallH*0.5, wellZ}, mkykVec3{wallT, wallH, wellL}, 0)
	mkykAddBox(trim, mkykVec3{wellW * 0.5, wellY + wallH*0.5, wellZ}, mkykVec3{wallT, wallH, wellL}, 0)

	// Crisscross bungees across the rear crate well.
	mkykAddDeckBungees(cfg, trim, wellZ-wellL*0.44, wellZ+wellL*0.44, 1, 0.0065*cfg.width, rng)

	// Dual angled flush-mount fishing rod holders behind the seat (port and starboard).
	rodZ := -0.20 * cfg.length
	rodR := 0.030 * cfg.width
	rodLen := 0.26 * cfg.depth
	for _, side := range []float64{-1.0, 1.0} {
		st := mkykEvalStation(cfg, 2.0*rodZ/cfg.length)
		rx := side * st.halfW * 0.64
		ry := mkykDeckSurfaceY(cfg, rx, rodZ)
		angleOut := 0.26 + (rng.Float64()-0.5)*0.06
		dir := mkykUnit(mkykVec3{side * math.Sin(angleOut), 0.78, -0.52})
		p0 := mkykVec3{rx, ry - 0.02*cfg.depth, rodZ}
		p1 := mkykAdd(p0, mkykScale(dir, rodLen))
		// Rod holder mounting flange + angled tube.
		mkykAddCylinderOriented(trim,
			mkykVec3{rx, ry - 0.01*cfg.depth, rodZ},
			mkykVec3{rx, ry + 0.022*cfg.depth, rodZ},
			rodR*1.45, rodR*1.45, 10, 0, false, true, true)
		mkykAddCylinderOriented(trim, p0, p1, rodR, rodR*1.08, 12, 0, false, true, true)
	}

	// Center console tackle hatch & bow storage hatch.
	if cfg.cockpits == 1 {
		mkykAddHatchCover(cfg, trim, 0.14*cfg.length, 0.18*cfg.width, 0.055*cfg.length)
	}
	mkykAddHatchCover(cfg, trim, 0.34*cfg.length, 0.24*cfg.width, 0.052*cfg.length)

	// Bow & stern carry handles.
	mkykAddToggleHandles(cfg, trim)
	_ = deck
}

// mkykBuildPaddles adds one (or two for tandem/2-cockpit) double-bladed paddle(s) resting cleanly on the deck.
func mkykBuildPaddles(cfg mkykNormalizedOpts, rng *mkykRNG, trim, paddle *mkykSubmesh) {
	count := 1
	if cfg.cockpits >= 2 {
		count = 2
	}

	paddleLen := 2.22
	if cfg.preset == "whitewater" {
		paddleLen = 1.94
	} else if cfg.preset == "fishing" {
		paddleLen = 2.38
	} else if cfg.preset == "inuit" {
		paddleLen = 2.18
	}
	// Scale paddle gracefully if user specified a very short or very long hull.
	maxFit := cfg.length * 0.88
	if paddleLen > maxFit {
		paddleLen = maxFit
	}

	shaftR := 0.0145
	if cfg.preset == "inuit" {
		shaftR = 0.0165
	}

	for idx := 0; idx < count; idx++ {
		side := 1.0
		if idx == 1 {
			side = -1.0
		}
		// Subtle deterministic offset & resting angle from seed.
		zCenter := 0.03*cfg.length + (rng.Float64()-0.5)*0.04*cfg.length
		if count == 2 {
			if idx == 0 {
				zCenter = 0.12 * cfg.length
			} else {
				zCenter = -0.14 * cfg.length
			}
		}
		xOff := side * (0.38*cfg.width + shaftR*1.4)
		yawJitter := side * (0.04 + (rng.Float64()-0.5)*0.025)

		// Compute resting height above deck so paddle clears the hull/deck cleanly.
		zStart := zCenter - 0.5*paddleLen
		zEnd := zCenter + 0.5*paddleLen
		yMid := mkykDeckSurfaceY(cfg, xOff*0.72, zCenter) + 0.065*cfg.depth
		yStart := mkykDeckSurfaceY(cfg, xOff*0.65, zStart) + 0.065*cfg.depth
		yEnd := mkykDeckSurfaceY(cfg, xOff*0.65, zEnd) + 0.065*cfg.depth
		yBase := math.Max(yMid, math.Max(yStart, yEnd)) + shaftR*1.6

		dir := mkykUnit(mkykVec3{math.Sin(yawJitter), 0, math.Cos(yawJitter)})
		center := mkykVec3{xOff, yBase, zCenter}

		bladeLen := 0.44
		if cfg.preset == "inuit" {
			bladeLen = 0.72
		} else if cfg.preset == "whitewater" {
			bladeLen = 0.40
		}
		if bladeLen > 0.34*paddleLen {
			bladeLen = 0.34 * paddleLen
		}
		shaftHalf := 0.5*paddleLen - bladeLen

		pShaftA := mkykAdd(center, mkykScale(dir, -shaftHalf))
		pShaftB := mkykAdd(center, mkykScale(dir, shaftHalf))

		// Main paddle shaft.
		shaftSegs := 10
		if cfg.segments < 12 {
			shaftSegs = 8
		}
		mkykAddCylinderOriented(paddle, pShaftA, pShaftB, shaftR, shaftR, shaftSegs, 0, false, true, true)

		// Rubber drip rings near blade throats (omitted on traditional wooden Greenland paddle).
		if cfg.preset != "inuit" {
			for _, sgn := range []float64{-1.0, 1.0} {
				ringPos := mkykAdd(center, mkykScale(dir, sgn*(shaftHalf-0.06)))
				p0 := mkykAdd(ringPos, mkykScale(dir, -0.012))
				p1 := mkykAdd(ringPos, mkykScale(dir, 0.012))
				mkykAddCylinderOriented(trim, p0, p1, shaftR*1.85, shaftR*1.85, 10, 0, false, true, true)
			}
		}

		// Twin feathered blades at both ends.
		feather := 0.52 // ~30 degrees feathering for modern paddles
		if cfg.preset == "inuit" {
			feather = 0.0 // Greenland paddles are unfeathered
		}
		mkykAddPaddleBlade(paddle, pShaftB, dir, bladeLen, shaftR, 0.0, cfg.preset)
		mkykAddPaddleBlade(paddle, pShaftA, mkykScale(dir, -1.0), bladeLen, shaftR, feather, cfg.preset)
	}
}

// mkykAddPaddleBlade lofts a contoured hydrofoil kayak paddle blade extending from root along dir.
func mkykAddPaddleBlade(m *mkykSubmesh, root, dir mkykVec3, bladeLen, shaftR, rollAngle float64, preset string) {
	uAxis, vAxis, wAxis := mkykOrthoBasis(dir)
	// Rotate blade face by rollAngle around shaft axis wAxis.
	cr, sr := math.Cos(rollAngle), math.Sin(rollAngle)
	bWidthAxis := mkykAdd(mkykScale(uAxis, cr), mkykScale(vAxis, sr))
	bThickAxis := mkykAdd(mkykScale(uAxis, -sr), mkykScale(vAxis, cr))

	maxHalfW := 0.088
	maxHalfT := 0.0075
	switch preset {
	case "inuit":
		// Traditional narrow straight Greenland wooden paddle blade.
		maxHalfW = 0.044
		maxHalfT = 0.0095
	case "whitewater":
		// Short, wide, high-catch playboat blade.
		maxHalfW = 0.102
		maxHalfT = 0.0085
	case "fishing":
		maxHalfW = 0.094
		maxHalfT = 0.0080
	}

	stepsL := 8
	stepsW := 6
	topGrid := make([][]mkykVec3, stepsL+1)
	botGrid := make([][]mkykVec3, stepsL+1)

	for i := 0; i <= stepsL; i++ {
		t := float64(i) / float64(stepsL)
		// Width profile: flares smoothly from shaft throat to wide tip, then rounds off.
		var wEnv float64
		if preset == "inuit" {
			wEnv = 0.35 + 0.65*math.Pow(t, 0.6)
			if t > 0.92 {
				wEnv *= 1.0 - 0.35*((t-0.92)/0.08)
			}
		} else {
			wEnv = math.Sin(math.Pow(t, 0.62) * math.Pi * 0.92)
			if wEnv < 0.18 && t < 0.2 {
				wEnv = 0.18 + (wEnv-0.18)*t/0.2
			}
		}
		hw := shaftR + (maxHalfW-shaftR)*wEnv
		ht := maxHalfT * (1.0 - 0.55*t)
		// Subtle spoon cup along blade length.
		spoon := 0.012 * math.Sin(t*math.Pi)
		if preset == "inuit" {
			spoon = 0
		}

		topGrid[i] = make([]mkykVec3, stepsW+1)
		botGrid[i] = make([]mkykVec3, stepsW+1)
		base := mkykAdd(root, mkykScale(wAxis, t*bladeLen))
		for j := 0; j <= stepsW; j++ {
			s := -1.0 + 2.0*float64(j)/float64(stepsW)
			// Lenticular airfoil cross-section thickness tapers to sharp edges.
			edgeThick := ht * math.Sqrt(math.Max(0.04, 1.0-s*s))
			cup := spoon * (1.0 - s*s)
			pBase := mkykAdd(base, mkykScale(bWidthAxis, s*hw))
			topGrid[i][j] = mkykAdd(pBase, mkykScale(bThickAxis, cup+edgeThick))
			botGrid[i][j] = mkykAdd(pBase, mkykScale(bThickAxis, cup-edgeThick))
		}
	}

	// Emit top and bottom blade faces with outward normals.
	for i := 0; i < stepsL; i++ {
		v0 := float64(i) / float64(stepsL)
		v1 := float64(i+1) / float64(stepsL)
		for j := 0; j < stepsW; j++ {
			u0 := float64(j) / float64(stepsW)
			u1 := float64(j+1) / float64(stepsW)
			mkykAddQuadGuided(m,
				topGrid[i][j], topGrid[i+1][j], topGrid[i+1][j+1], topGrid[i][j+1],
				bThickAxis, bThickAxis, bThickAxis, bThickAxis,
				u0, v0, u0, v1, u1, v1, u1, v0)
			negThick := mkykScale(bThickAxis, -1)
			mkykAddQuadGuided(m,
				botGrid[i][j], botGrid[i][j+1], botGrid[i+1][j+1], botGrid[i+1][j],
				negThick, negThick, negThick, negThick,
				u0, v0, u1, v0, u1, v1, u0, v1)
		}
	}

	// Close blade tip edge.
	for j := 0; j < stepsW; j++ {
		u0 := float64(j) / float64(stepsW)
		u1 := float64(j+1) / float64(stepsW)
		mkykAddQuadGuided(m,
			botGrid[stepsL][j], topGrid[stepsL][j], topGrid[stepsL][j+1], botGrid[stepsL][j+1],
			wAxis, wAxis, wAxis, wAxis,
			u0, 0, u0, 1, u1, 1, u1, 0)
	}
}

// --- Geometry primitives and math helpers (all prefixed with mkyk) ---

type mkykSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mkykSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mkykNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mkykSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mkykVec3 struct {
	x, y, z float64
}

func mkykAdd(a, b mkykVec3) mkykVec3 { return mkykVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mkykSub(a, b mkykVec3) mkykVec3 { return mkykVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mkykScale(a mkykVec3, s float64) mkykVec3 { return mkykVec3{a.x * s, a.y * s, a.z * s} }

func mkykDot(a, b mkykVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mkykLen(a mkykVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mkykCross(a, b mkykVec3) mkykVec3 {
	return mkykVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mkykUnit(a mkykVec3) mkykVec3 {
	nx, ny, nz := mkykNormalize3(a.x, a.y, a.z)
	return mkykVec3{nx, ny, nz}
}

func mkykOrthoBasis(axis mkykVec3) (mkykVec3, mkykVec3, mkykVec3) {
	w := mkykUnit(axis)
	ref := mkykVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mkykVec3{1, 0, 0}
	}
	u := mkykUnit(mkykCross(ref, w))
	v := mkykUnit(mkykCross(w, u))
	return u, v, w
}

// mkykAddQuadGuided emits two triangles for quad (p0,p1,p2,p3) with smooth normals (n0..n3),
// ensuring winding agrees with the average outward normal.
func mkykAddQuadGuided(m *mkykSubmesh, p0, p1, p2, p3, n0, n1, n2, n3 mkykVec3, u0, v0, u1, v1, u2, v2, u3, v3 float64) {
	va := m.AddVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, u0, v0)
	vb := m.AddVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, u1, v1)
	vc := m.AddVertex(p2.x, p2.y, p2.z, n2.x, n2.y, n2.z, u2, v2)
	vd := m.AddVertex(p3.x, p3.y, p3.z, n3.x, n3.y, n3.z, u3, v3)

	avgN := mkykAdd(mkykAdd(n0, n1), mkykAdd(n2, n3))
	g1 := mkykCross(mkykSub(p1, p0), mkykSub(p2, p0))
	g2 := mkykCross(mkykSub(p2, p0), mkykSub(p3, p0))

	if mkykLen(g1) > 1e-12 {
		if mkykDot(g1, avgN) >= 0 {
			m.AddTri(va, vb, vc)
		} else {
			m.AddTri(va, vc, vb)
		}
	}
	if mkykLen(g2) > 1e-12 {
		if mkykDot(g2, avgN) >= 0 {
			m.AddTri(va, vc, vd)
		} else {
			m.AddTri(va, vd, vc)
		}
	}
}

// mkykAddThickQuad extrudes a quad (p0,p1,p2,p3) by offset thick into a closed thin slab.
func mkykAddThickQuad(m *mkykSubmesh, p0, p1, p2, p3, thick mkykVec3) {
	q0 := mkykAdd(p0, thick)
	q1 := mkykAdd(p1, thick)
	q2 := mkykAdd(p2, thick)
	q3 := mkykAdd(p3, thick)

	nFront := mkykUnit(mkykCross(mkykSub(p1, p0), mkykSub(p2, p0)))
	if mkykDot(nFront, thick) > 0 {
		nFront = mkykScale(nFront, -1)
	}
	nBack := mkykScale(nFront, -1)

	mkykAddQuadGuided(m, p0, p1, p2, p3, nFront, nFront, nFront, nFront, 0, 0, 1, 0, 1, 1, 0, 1)
	mkykAddQuadGuided(m, q0, q3, q2, q1, nBack, nBack, nBack, nBack, 0, 0, 0, 1, 1, 1, 1, 0)

	// Side edges.
	edges := [][4]mkykVec3{
		{p0, p1, q1, q0},
		{p1, p2, q2, q1},
		{p2, p3, q3, q2},
		{p3, p0, q0, q3},
	}
	center := mkykScale(mkykAdd(mkykAdd(p0, p2), mkykAdd(q0, q2)), 0.25)
	for _, e := range edges {
		ec := mkykScale(mkykAdd(mkykAdd(e[0], e[1]), mkykAdd(e[2], e[3])), 0.25)
		n := mkykUnit(mkykSub(ec, center))
		mkykAddQuadGuided(m, e[0], e[1], e[2], e[3], n, n, n, n, 0, 0, 1, 0, 1, 1, 0, 1)
	}
}

// mkykAddBox adds a closed axis-aligned (or yaw-rotated around Y) box centered at center with extents size.
func mkykAddBox(m *mkykSubmesh, center, size mkykVec3, yaw float64) {
	hx, hy, hz := 0.5*size.x, 0.5*size.y, 0.5*size.z
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xform := func(x, y, z float64) mkykVec3 {
		return mkykVec3{
			x: center.x + x*cy + z*sy,
			y: center.y + y,
			z: center.z - x*sy + z*cy,
		}
	}
	rotN := func(nx, ny, nz float64) mkykVec3 {
		return mkykVec3{nx*cy + nz*sy, ny, -nx*sy + nz*cy}
	}

	c := [8]mkykVec3{
		xform(-hx, -hy, -hz),
		xform(hx, -hy, -hz),
		xform(hx, hy, -hz),
		xform(-hx, hy, -hz),
		xform(-hx, -hy, hz),
		xform(hx, -hy, hz),
		xform(hx, hy, hz),
		xform(-hx, hy, hz),
	}

	faces := []struct {
		i [4]int
		n mkykVec3
	}{
		{[4]int{4, 5, 6, 7}, rotN(0, 0, 1)},
		{[4]int{1, 0, 3, 2}, rotN(0, 0, -1)},
		{[4]int{5, 1, 2, 6}, rotN(1, 0, 0)},
		{[4]int{0, 4, 7, 3}, rotN(-1, 0, 0)},
		{[4]int{7, 6, 2, 3}, rotN(0, 1, 0)},
		{[4]int{0, 1, 5, 4}, rotN(0, -1, 0)},
	}
	for _, f := range faces {
		mkykAddQuadGuided(m, c[f.i[0]], c[f.i[1]], c[f.i[2]], c[f.i[3]], f.n, f.n, f.n, f.n, 0, 0, 1, 0, 1, 1, 0, 1)
	}
}

// mkykAddCylinderOriented adds a cylinder/frustum from p0 to p1 with outward normals and UVs.
func mkykAddCylinderOriented(m *mkykSubmesh, p0, p1 mkykVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mkykSub(p1, p0)
	length := mkykLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mkykOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mkykVec3, rad, angle float64) mkykVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mkykAdd(base, mkykAdd(mkykScale(uAxis, rad*c), mkykScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mkykVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mkykAdd(mkykScale(uAxis, c), mkykScale(vAxis, s))
		return mkykUnit(mkykAdd(mkykScale(radDir, nr), mkykScale(wAxis, nw)))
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
			mkykAddQuadGuided(m, a, b, c, d, n, n, n, n, u0, 0, u1, 0, u1, 1, u0, 1)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			mkykAddQuadGuided(m, a, b, c, d, n0, n1, n1, n0, u0, 0, u1, 0, u1, 1, u0, 1)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mkykScale(wAxis, -1)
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

// mkykAddTubePolyline sweeps a circular tube of radius r along pts.
func mkykAddTubePolyline(m *mkykSubmesh, pts []mkykVec3, r float64, sides int, closed bool) {
	if len(pts) < 2 || r <= 0 || sides < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		capS := !closed && i == 0
		capE := !closed && i == len(pts)-2
		mkykAddCylinderOriented(m, pts[i], pts[i+1], r, r, sides, 0, false, capS, capE)
	}
}

func mkykNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mkykClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mkykSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	if v > 0 {
		return 1
	}
	return 0
}

type mkykRNG struct {
	state uint64
}

func mkykNewRNG(seed int64) *mkykRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mkykRNG{state: s}
}

func (r *mkykRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mkykRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mkykCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mkykCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mkykCleanZero(v[0]), mkykCleanZero(v[1]), mkykCleanZero(v[2])}
}

func mkykIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mkykParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mkykSRGBToLinear(float64(r) / 255.0),
		mkykSRGBToLinear(float64(g) / 255.0),
		mkykSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mkykSRGBToLinear(c float64) float64 {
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

func mkykWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshkayak-*.tmp")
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
