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
	mbhvDefaultStyle    = "langstroth"
	mbhvDefaultBoxes    = 2
	mbhvDefaultSeed     = int64(1)
	mbhvDefaultHoneyHex = "#e69b12"

	mbhvMinBoxes = 1
	mbhvMaxBoxes = 4
)

// MeshBeehiveOptions configures BuildMeshBeehive and WriteMeshBeehiveGLB.
type MeshBeehiveOptions struct {
	Style      string
	Boxes      int
	Honey      *bool
	BodyColor  string
	RoofColor  string
	HoneyColor string
	Seed       int64
}

// DefaultMeshBeehiveOptions returns the default procedural beehive generator options.
func DefaultMeshBeehiveOptions() MeshBeehiveOptions {
	honey := true
	return MeshBeehiveOptions{
		Style: mbhvDefaultStyle,
		Boxes: mbhvDefaultBoxes,
		Honey: &honey,
		Seed:  mbhvDefaultSeed,
	}
}

// MeshBeehiveReport summarizes a BuildMeshBeehive or WriteMeshBeehiveGLB run.
type MeshBeehiveReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Boxes     int        `json:"boxes"`
	Honey     bool       `json:"honey"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbhvNormalizedOpts struct {
	style      string
	boxes      int
	honey      bool
	bodyColor  [3]float64
	roofColor  [3]float64
	honeyColor [3]float64
	seed       int64
}

type mbhvStyleSpec struct {
	defaultBodyHex string
	defaultRoofHex string
	bodyMatName    string
	roofMatName    string
	bodyRoughness  float32
	bodyMetallic   float32
	roofRoughness  float32
	roofMetallic   float32
}

func mbhvStyleDefaults(style string) (mbhvStyleSpec, bool) {
	switch style {
	case "langstroth":
		return mbhvStyleSpec{
			defaultBodyHex: "#f0e6d2",
			defaultRoofHex: "#78828a",
			bodyMatName:    "beehive_body",
			roofMatName:    "beehive_roof",
			bodyRoughness:  0.68,
			bodyMetallic:   0.0,
			roofRoughness:  0.42,
			roofMetallic:   0.55,
		}, true
	case "skep":
		return mbhvStyleSpec{
			defaultBodyHex: "#c9a252",
			defaultRoofHex: "#6b492b",
			bodyMatName:    "beehive_straw",
			roofMatName:    "beehive_stand",
			bodyRoughness:  0.88,
			bodyMetallic:   0.0,
			roofRoughness:  0.82,
			roofMetallic:   0.0,
		}, true
	case "wild":
		return mbhvStyleSpec{
			defaultBodyHex: "#c8963e",
			defaultRoofHex: "#4e3928",
			bodyMatName:    "beehive_wax",
			roofMatName:    "beehive_branch",
			bodyRoughness:  0.62,
			bodyMetallic:   0.0,
			roofRoughness:  0.88,
			roofMetallic:   0.0,
		}, true
	case "log":
		return mbhvStyleSpec{
			defaultBodyHex: "#5c432d",
			defaultRoofHex: "#7c5b3b",
			bodyMatName:    "beehive_bark",
			roofMatName:    "beehive_cap",
			bodyRoughness:  0.90,
			bodyMetallic:   0.0,
			roofRoughness:  0.82,
			roofMetallic:   0.0,
		}, true
	case "hotel":
		return mbhvStyleSpec{
			defaultBodyHex: "#a67546",
			defaultRoofHex: "#4f6b58",
			bodyMatName:    "beehive_timber",
			roofMatName:    "beehive_roof",
			bodyRoughness:  0.76,
			bodyMetallic:   0.0,
			roofRoughness:  0.68,
			roofMetallic:   0.05,
		}, true
	default:
		return mbhvStyleSpec{}, false
	}
}

func mbhvNormalizeOptions(opts MeshBeehiveOptions) (mbhvNormalizedOpts, mbhvStyleSpec, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbhvDefaultStyle
	}
	spec, ok := mbhvStyleDefaults(style)
	if !ok {
		return mbhvNormalizedOpts{}, mbhvStyleSpec{}, fmt.Errorf("gen mesh beehive: unsupported style %q (want langstroth, skep, wild, log, or hotel)", opts.Style)
	}

	if opts.Boxes < mbhvMinBoxes || opts.Boxes > mbhvMaxBoxes {
		return mbhvNormalizedOpts{}, mbhvStyleSpec{}, fmt.Errorf("gen mesh beehive: boxes must be in [%d, %d], got %d", mbhvMinBoxes, mbhvMaxBoxes, opts.Boxes)
	}

	honey := true
	if opts.Honey != nil {
		honey = *opts.Honey
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = spec.defaultBodyHex
	}
	bodyColor, err := mbhvParseHexRGBLinear(bodyHex)
	if err != nil {
		return mbhvNormalizedOpts{}, mbhvStyleSpec{}, diag.Usagef("-body-color: %v", err)
	}

	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = spec.defaultRoofHex
	}
	roofColor, err := mbhvParseHexRGBLinear(roofHex)
	if err != nil {
		return mbhvNormalizedOpts{}, mbhvStyleSpec{}, diag.Usagef("-roof-color: %v", err)
	}

	honeyHex := strings.TrimSpace(opts.HoneyColor)
	if honeyHex == "" {
		honeyHex = mbhvDefaultHoneyHex
	}
	honeyColor, err := mbhvParseHexRGBLinear(honeyHex)
	if err != nil {
		return mbhvNormalizedOpts{}, mbhvStyleSpec{}, diag.Usagef("-honey-color: %v", err)
	}

	return mbhvNormalizedOpts{
		style:      style,
		boxes:      opts.Boxes,
		honey:      honey,
		bodyColor:  bodyColor,
		roofColor:  roofColor,
		honeyColor: honeyColor,
		seed:       opts.Seed,
	}, spec, nil
}

// BuildMeshBeehive constructs a deterministic procedural beehive scene model
// grounded at Y = 0 with outward unit normals, UVs, and multi-material PBR assignment.
func BuildMeshBeehive(opts MeshBeehiveOptions) (*scenemodel.Built, MeshBeehiveReport, error) {
	cfg, spec, err := mbhvNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBeehiveReport{}, err
	}

	rng := mbhvNewRNG(cfg.seed)
	body := &mbhvBuilder{}
	roof := &mbhvBuilder{}
	honey := &mbhvBuilder{}

	switch cfg.style {
	case "langstroth":
		mbhvBuildLangstroth(body, roof, honey, cfg, rng)
	case "skep":
		mbhvBuildSkep(body, roof, honey, cfg, rng)
	case "wild":
		mbhvBuildWild(body, roof, honey, cfg, rng)
	case "log":
		mbhvBuildLog(body, roof, honey, cfg, rng)
	case "hotel":
		mbhvBuildHotel(body, roof, honey, cfg, rng)
	}

	// Ground all geometry strictly at Y = 0.
	minY := math.Inf(1)
	for _, b := range []*mbhvBuilder{body, roof, honey} {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, b := range []*mbhvBuilder{body, roof, honey} {
			for i := range b.positions {
				y := b.positions[i].Y + shift
				if math.Abs(float64(y)) < 1e-6 {
					y = 0
				}
				b.positions[i].Y = y
			}
		}
	}

	type mbhvSlot struct {
		name      string
		builder   *mbhvBuilder
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []mbhvSlot{
		{
			name:      spec.bodyMatName,
			builder:   body,
			color:     cfg.bodyColor,
			roughness: spec.bodyRoughness,
			metallic:  spec.bodyMetallic,
		},
		{
			name:      spec.roofMatName,
			builder:   roof,
			color:     cfg.roofColor,
			roughness: spec.roofRoughness,
			metallic:  spec.roofMetallic,
		},
		{
			name:      "beehive_honey",
			builder:   honey,
			color:     cfg.honeyColor,
			roughness: 0.14,
			metallic:  0.02,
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
		if len(sl.builder.positions) == 0 || len(sl.builder.indices) == 0 {
			continue
		}
		for _, p := range sl.builder.positions {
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

		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.positions,
			Normals:   sl.builder.normals,
			UVs:       sl.builder.uvs,
			Indices:   sl.builder.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshBeehiveReport{}, errors.New("gen mesh beehive: generated empty mesh")
	}

	nodeName := "beehive_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBeehiveReport{}, fmt.Errorf("gen mesh beehive: build scene graph: %w", err)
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

	rep := MeshBeehiveReport{
		Style:     cfg.style,
		Boxes:     cfg.boxes,
		Honey:     cfg.honey,
		Seed:      cfg.seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mbhvCleanVec3(bMin),
		BoundsMax: mbhvCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBeehiveGLB generates a beehive GLB and writes it atomically to outPath.
func WriteMeshBeehiveGLB(outPath string, opts MeshBeehiveOptions) (MeshBeehiveReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBeehiveReport{}, errors.New("gen mesh beehive: output path is required")
	}

	built, rep, err := BuildMeshBeehive(opts)
	if err != nil {
		return MeshBeehiveReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBeehiveReport{}, fmt.Errorf("gen mesh beehive: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBeehiveReport{}, fmt.Errorf("gen mesh beehive: mkdir: %w", err)
	}
	if err := mbhvWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBeehiveReport{}, fmt.Errorf("gen mesh beehive: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Langstroth stacked-box wooden apiary hive
// -----------------------------------------------------------------------------

func mbhvBuildLangstroth(body, roof, honey *mbhvBuilder, cfg mbhvNormalizedOpts, rng *mbhvRNG) {
	const (
		boxW    = 0.44
		boxD    = 0.52
		standH  = 0.24
		legW    = 0.046
		boardH  = 0.036
		landing = 0.085
	)

	halfW := boxW * 0.5
	halfD := boxD * 0.5

	// Four wooden stand legs with subtle organic jitter.
	legOffsets := [4][2]float64{
		{-halfW + legW*0.5 + 0.01, -halfD + legW*0.5 + 0.01},
		{halfW - legW*0.5 - 0.01, -halfD + legW*0.5 + 0.01},
		{-halfW + legW*0.5 + 0.01, halfD - legW*0.5 - 0.01},
		{halfW - legW*0.5 - 0.01, halfD - legW*0.5 - 0.01},
	}
	for _, lo := range legOffsets {
		jx := rng.Jitter(0.002)
		jz := rng.Jitter(0.002)
		body.AddBox(
			mbhvVec3{lo[0] - legW*0.5 + jx, 0, lo[1] - legW*0.5 + jz},
			mbhvVec3{lo[0] + legW*0.5 + jx, standH, lo[1] + legW*0.5 + jz},
		)
	}

	// Horizontal apron rails connecting the stand legs.
	railY0, railY1 := standH-0.065, standH-0.015
	body.AddBox(mbhvVec3{-halfW + 0.02, railY0, -halfD + 0.02}, mbhvVec3{halfW - 0.02, railY1, -halfD + 0.05})
	body.AddBox(mbhvVec3{-halfW + 0.02, railY0, halfD - 0.05}, mbhvVec3{halfW - 0.02, railY1, halfD - 0.02})
	body.AddBox(mbhvVec3{-halfW + 0.02, railY0, -halfD + 0.04}, mbhvVec3{-halfW + 0.05, railY1, halfD - 0.04})
	body.AddBox(mbhvVec3{halfW - 0.05, railY0, -halfD + 0.04}, mbhvVec3{halfW - 0.02, railY1, halfD - 0.04})

	// Bottom board with protruding front (+Z) landing board.
	body.AddBox(
		mbhvVec3{-halfW - 0.012, standH, -halfD - 0.012},
		mbhvVec3{halfW + 0.012, standH + boardH, halfD + 0.012},
	)
	// Slightly sloped front landing board.
	landingCenter := mbhvVec3{0, standH + boardH*0.45, halfD + landing*0.5 + 0.005}
	tilt := 0.12 // slight downward slope toward +Z
	ly := mbhvVec3{0, math.Cos(tilt), math.Sin(tilt)}
	lz := mbhvVec3{0, -math.Sin(tilt), math.Cos(tilt)}
	body.AddOrientedBox(landingCenter, mbhvVec3{halfW + 0.01, boardH * 0.38, landing * 0.52}, mbhvVec3{1, 0, 0}, ly, lz)

	// Entrance reducer blocks flanking the centered bee entrance slot.
	entY0 := standH + boardH
	entH := 0.024
	slotHalfW := 0.085
	body.AddBox(mbhvVec3{-halfW, entY0, halfD - 0.025}, mbhvVec3{-slotHalfW, entY0 + entH, halfD + 0.008})
	body.AddBox(mbhvVec3{slotHalfW, entY0, halfD - 0.025}, mbhvVec3{halfW, entY0 + entH, halfD + 0.008})
	// Dark recessed entrance slot backing.
	roof.AddBox(mbhvVec3{-slotHalfW, entY0, halfD - 0.032}, mbhvVec3{slotHalfW, entY0 + entH, halfD - 0.006})

	// Stacked hive super boxes (bottom brood box taller than upper supers).
	curY := entY0 + entH
	seamYs := make([]float64, 0, cfg.boxes)
	for i := 0; i < cfg.boxes; i++ {
		boxH := 0.18
		if i == 0 {
			boxH = 0.24
		}
		jx := rng.Jitter(0.003)
		jz := rng.Jitter(0.003)
		y0 := curY
		y1 := curY + boxH

		// Main box hull.
		body.AddBox(
			mbhvVec3{-halfW + jx, y0, -halfD + jz},
			mbhvVec3{halfW + jx, y1, halfD + jz},
		)

		// Subtle recessed seam lip between stacked boxes.
		if i > 0 {
			seamYs = append(seamYs, y0)
			body.AddBox(
				mbhvVec3{-halfW - 0.004 + jx, y0 - 0.004, -halfD - 0.004 + jz},
				mbhvVec3{halfW + 0.004 + jx, y0 + 0.004, halfD + 0.004 + jz},
			)
		}

		// Side hand-hold finger cleats on -X and +X faces.
		gripY0 := y0 + boxH*0.64
		gripY1 := gripY0 + 0.028
		gripHalfD := 0.072
		body.AddBox(mbhvVec3{-halfW - 0.016 + jx, gripY0, -gripHalfD + jz}, mbhvVec3{-halfW + jx, gripY1, gripHalfD + jz})
		body.AddBox(mbhvVec3{halfW + jx, gripY0, -gripHalfD + jz}, mbhvVec3{halfW + 0.016 + jx, gripY1, gripHalfD + jz})

		// Front and back trim cleats.
		cleatY0 := y0 + boxH*0.72
		cleatY1 := cleatY0 + 0.022
		body.AddBox(mbhvVec3{-halfW*0.42 + jx, cleatY0, halfD + jz}, mbhvVec3{halfW*0.42 + jx, cleatY1, halfD + 0.012 + jz})
		body.AddBox(mbhvVec3{-halfW*0.42 + jx, cleatY0, -halfD - 0.012 + jz}, mbhvVec3{halfW*0.42 + jx, cleatY1, -halfD + jz})

		curY = y1
	}

	// Inner cover collar right under the telescoping lid.
	body.AddBox(
		mbhvVec3{-halfW - 0.008, curY, -halfD - 0.008},
		mbhvVec3{halfW + 0.008, curY + 0.022, halfD + 0.008},
	)

	// Pitched telescoping galvanized/timber roof lid.
	skirtY0 := curY - 0.032
	skirtY1 := curY + 0.030
	roofHalfW := halfW + 0.038
	roofHalfD := halfD + 0.042
	roof.AddBox(
		mbhvVec3{-roofHalfW, skirtY0, -roofHalfD},
		mbhvVec3{roofHalfW, skirtY1, roofHalfD},
	)

	// Gable roof slopes pitching away from X=0 ridge.
	pitch := 0.26
	slopeSpan := (roofHalfW + 0.032) / math.Cos(pitch)
	roofThick := 0.026
	ridgeY := skirtY1 + math.Tan(pitch)*(roofHalfW+0.025)

	// Left slope (-X)
	lAxisX := mbhvVec3{math.Cos(pitch), math.Sin(pitch), 0}
	lAxisY := mbhvVec3{-math.Sin(pitch), math.Cos(pitch), 0}
	lCenter := mbhvVec3{-roofHalfW*0.5 - 0.012, skirtY1 + math.Tan(pitch)*roofHalfW*0.5 + roofThick*0.4, 0}
	roof.AddOrientedBox(lCenter, mbhvVec3{slopeSpan * 0.52, roofThick * 0.5, roofHalfD + 0.025}, lAxisX, lAxisY, mbhvVec3{0, 0, 1})

	// Right slope (+X)
	rAxisX := mbhvVec3{math.Cos(pitch), -math.Sin(pitch), 0}
	rAxisY := mbhvVec3{math.Sin(pitch), math.Cos(pitch), 0}
	rCenter := mbhvVec3{roofHalfW*0.5 + 0.012, skirtY1 + math.Tan(pitch)*roofHalfW*0.5 + roofThick*0.4, 0}
	roof.AddOrientedBox(rCenter, mbhvVec3{slopeSpan * 0.52, roofThick * 0.5, roofHalfD + 0.025}, rAxisX, rAxisY, mbhvVec3{0, 0, 1})

	// Ridge cap beam.
	roof.AddBox(
		mbhvVec3{-0.026, ridgeY - 0.008, -roofHalfD - 0.028},
		mbhvVec3{0.026, ridgeY + 0.020, roofHalfD + 0.028},
	)

	// Glossy golden honey accents around entrance, landing board, and box seams.
	if cfg.honey {
		honey.addPuddle(mbhvVec3{0.01 + rng.Jitter(0.015), standH + boardH + 0.003, halfD + 0.035}, 0.095, 0.048, 0.014, 14, rng)
		honey.addPuddle(mbhvVec3{-0.055 + rng.Jitter(0.01), standH + boardH + 0.002, halfD + 0.055}, 0.052, 0.032, 0.011, 12, rng)

		// Dripping golden droplets hanging from front edge of landing board.
		for i := 0; i < 5; i++ {
			dx := -0.08 + float64(i)*0.04 + rng.Jitter(0.012)
			dr := 0.011 + rng.Float64()*0.007
			dl := 0.032 + rng.Float64()*0.034
			honey.addDroplet(mbhvVec3{dx, standH + boardH*0.55, halfD + landing + 0.006}, dr, dl, 10)
		}

		// Small honey beads oozing along the box stack seam.
		for _, sy := range seamYs {
			sx := rng.Jitter(halfW * 0.55)
			honey.addDroplet(mbhvVec3{sx, sy + 0.004, halfD + 0.007}, 0.012, 0.028+rng.Float64()*0.018, 10)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Medieval woven coiled-straw domed skep on rustic wooden stool
// -----------------------------------------------------------------------------

func mbhvBuildSkep(body, roof, honey *mbhvBuilder, cfg mbhvNormalizedOpts, rng *mbhvRNG) {
	const (
		stoolH    = 0.28
		topThick  = 0.044
		stoolR    = 0.33
		skepBaseR = 0.255
		skepH     = 0.58
		numCoils  = 12
	)

	// Rustic wooden stool top (thick 14-sided rustic timber disc).
	roof.AddCylinder(mbhvVec3{0, stoolH - topThick, 0}, mbhvVec3{0, stoolH, 0}, stoolR*0.97, stoolR, 14)

	// Four slightly splayed turned wooden legs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25 + rng.Jitter(0.04)
		topR := stoolR * 0.66
		botR := stoolR * 0.84
		pTop := mbhvVec3{math.Cos(ang) * topR, stoolH - topThick + 0.008, math.Sin(ang) * topR}
		pBot := mbhvVec3{math.Cos(ang) * botR, 0, math.Sin(ang) * botR}
		roof.AddCylinder(pBot, pTop, 0.022, 0.028, 10)
	}
	// Cross-stretchers bracing the stool legs.
	braceY := stoolH * 0.36
	for i := 0; i < 4; i++ {
		a0 := float64(i)*math.Pi*0.5 + math.Pi*0.25
		a1 := float64((i+1)%4)*math.Pi*0.5 + math.Pi*0.25
		br := stoolR * 0.76
		p0 := mbhvVec3{math.Cos(a0) * br, braceY, math.Sin(a0) * br}
		p1 := mbhvVec3{math.Cos(a1) * br, braceY, math.Sin(a1) * br}
		roof.AddCylinder(p0, p1, 0.015, 0.015, 8)
	}

	// Stacked horizontal coiled-straw torus rings forming the domed skep.
	coilStep := skepH / float64(numCoils)
	for i := 0; i < numCoils; i++ {
		t := (float64(i) + 0.5) / float64(numCoils)
		cy := stoolH + float64(i)*coilStep + coilStep*0.48

		// Bell/dome profile: slight belly bulge near bottom, tapering cleanly to dome crown.
		var majorR float64
		if t < 0.28 {
			majorR = skepBaseR * (0.94 + 0.08*math.Sin(t/0.28*math.Pi*0.5))
		} else {
			u := (t - 0.28) / 0.72
			majorR = skepBaseR * 1.02 * math.Cos(u*math.Pi*0.47)
		}
		if majorR < 0.045 {
			majorR = 0.045
		}
		majorR += rng.Jitter(0.005)
		minorR := coilStep * (0.58 + rng.Jitter(0.03))

		// Bottom two coils leave an arched bee entrance opening facing +Z.
		gapHalf := 0.0
		if i == 0 {
			gapHalf = 0.34
		} else if i == 1 {
			gapHalf = 0.22
		}

		body.AddTorusRing(cy, majorR, minorR, 28, 10, 0.004, 14.0, gapHalf, rng)
	}

	// Top coiled straw knot finial cap.
	topY := stoolH + skepH
	body.AddCylinder(mbhvVec3{0, topY - 0.015, 0}, mbhvVec3{0, topY + 0.055, 0}, 0.052, 0.030, 12)
	roof.AddCylinder(mbhvVec3{0, topY + 0.040, 0}, mbhvVec3{0, topY + 0.068, 0}, 0.036, 0.014, 10)

	// Dark recessed interior backing behind the arched entrance.
	roof.AddBox(
		mbhvVec3{-0.085, stoolH + 0.002, skepBaseR - 0.075},
		mbhvVec3{0.085, stoolH + coilStep*2.05, skepBaseR - 0.025},
	)
	// Rustic landing sill board on the stool front in front of the entrance.
	roof.AddBox(
		mbhvVec3{-0.095, stoolH - 0.002, skepBaseR - 0.01},
		mbhvVec3{0.095, stoolH + 0.018, stoolR + 0.03},
	)

	// Glossy golden honey pooling at the arched skep entrance and dripping off the stool.
	if cfg.honey {
		honey.addPuddle(mbhvVec3{0.0 + rng.Jitter(0.01), stoolH + 0.019, skepBaseR + 0.035}, 0.078, 0.045, 0.013, 14, rng)
		for i := 0; i < 4; i++ {
			dx := -0.055 + float64(i)*0.036 + rng.Jitter(0.01)
			dr := 0.011 + rng.Float64()*0.006
			dl := 0.035 + rng.Float64()*0.032
			honey.addDroplet(mbhvVec3{dx, stoolH + 0.005, stoolR + 0.028}, dr, dl, 10)
		}
		honey.addDroplet(mbhvVec3{0.09 + rng.Jitter(0.015), stoolH + coilStep*1.6, skepBaseR + 0.005}, 0.012, 0.034, 10)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Hanging organic teardrop/ribbed golden-wax wild forest hive
// -----------------------------------------------------------------------------

func mbhvBuildWild(body, roof, honey *mbhvBuilder, cfg mbhvNormalizedOpts, rng *mbhvRNG) {
	const (
		hiveH      = 0.62
		maxR       = 0.22
		numRings   = 18
		radialSegs = 22
	)

	branchY := hiveH + 0.055
	leanX := rng.Jitter(0.018)
	leanZ := rng.Jitter(0.014)

	// Gnarled horizontal forest tree branch at top from which the wild hive hangs.
	bPts := []mbhvVec3{
		{-0.36, branchY + 0.04 + rng.Jitter(0.015), -0.02 + rng.Jitter(0.01)},
		{-0.16, branchY + 0.015, 0.005},
		{0.0, branchY, 0.0},
		{0.18, branchY - 0.015, -0.008},
		{0.34, branchY + 0.01 + rng.Jitter(0.015), 0.02 + rng.Jitter(0.01)},
	}
	bRads := []float64{0.052, 0.046, 0.042, 0.035, 0.024}
	for i := 0; i+1 < len(bPts); i++ {
		roof.AddCylinder(bPts[i], bPts[i+1], bRads[i], bRads[i+1], 10)
	}
	// Small forked side twig on the branch for natural silhouette.
	twigStart := mbhvVec3{-0.14, branchY + 0.015, 0.005}
	twigEnd := mbhvVec3{-0.26, branchY + 0.14, 0.08 + rng.Jitter(0.02)}
	roof.AddCylinder(twigStart, twigEnd, 0.022, 0.010, 8)

	// Lofted organic teardrop/ribbed golden-wax comb body.
	rings := make([][]mbhvVec3, numRings)
	phase := rng.Float64() * math.Pi * 2.0
	for ri := 0; ri < numRings; ri++ {
		// t=0 at bottom tip, t=1 at branch attachment neck.
		t := float64(ri) / float64(numRings-1)
		y := t * hiveH

		// Teardrop envelope: plump lower-mid belly, narrowing at bottom tip and top neck.
		env := math.Sin(math.Pow(t, 0.72) * math.Pi)
		baseR := 0.024 + maxR*env
		if t > 0.88 {
			// Flare slightly where wax grips the branch.
			baseR += (t - 0.88) * 0.25
		}

		// Prominent horizontal organic wax ribs (5.5 ribs along height).
		rib := 1.0 + 0.13*math.Sin(t*math.Pi*11.0+0.4)
		cx := leanX * (1.0 - t)
		cz := leanZ * (1.0 - t)

		ring := make([]mbhvVec3, radialSegs)
		for si := 0; si < radialSegs; si++ {
			ang := 2.0 * math.Pi * float64(si) / float64(radialSegs)
			wobble := 1.0 + 0.055*math.Sin(3.0*ang+phase+t*2.4) + 0.03*math.Cos(5.0*ang-t*3.1)
			r := baseR * rib * wobble
			ring[si] = mbhvVec3{cx + math.Cos(ang)*r, y, cz + math.Sin(ang)*r}
		}
		rings[ri] = ring
	}
	body.AddLoft(rings, 2.0, 2.0, true, true)

	// Entry hole on front (+Z) belly: raised wax collar ring + dark recessed interior plug.
	holeY := hiveH * 0.42
	holeZ := maxR * 0.94
	holeCenter := mbhvVec3{leanX * 0.58, holeY, leanZ*0.58 + holeZ}
	roof.AddCylinder(
		holeCenter.Add(mbhvVec3{0, 0, -0.045}),
		holeCenter.Add(mbhvVec3{0, 0, 0.012}),
		0.044, 0.042, 14,
	)
	// Raised organic wax lip around the dark entry hole.
	for i := 0; i < 12; i++ {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		p := holeCenter.Add(mbhvVec3{math.Cos(ang) * 0.048, math.Sin(ang) * 0.048, 0.012})
		body.AddCylinder(p.Add(mbhvVec3{0, 0, -0.016}), p.Add(mbhvVec3{0, 0, 0.014}), 0.015, 0.012, 8)
	}

	// Glossy golden dripping honey droplets from entry hole and lower wax ribs.
	if cfg.honey {
		// Thick honey bead oozing out the bottom of the entry hole.
		honey.addDroplet(holeCenter.Add(mbhvVec3{0, -0.042, 0.018}), 0.022, 0.075, 12)
		honey.addDroplet(holeCenter.Add(mbhvVec3{0.026, -0.036, 0.014}), 0.014, 0.048, 10)

		// Hanging golden droplets around the lower ribbed belly and bottom tip.
		honey.addDroplet(mbhvVec3{leanX, 0.055, leanZ}, 0.020, 0.070, 12)
		for i := 0; i < 5; i++ {
			ang := float64(i)*2.0*math.Pi/5.0 + rng.Jitter(0.25)
			dr := 0.013 + rng.Float64()*0.007
			dl := 0.045 + rng.Float64()*0.040
			rad := maxR * 0.68
			top := mbhvVec3{leanX*0.75 + math.Cos(ang)*rad, hiveH * (0.24 + rng.Float64()*0.08), leanZ*0.75 + math.Sin(ang)*rad}
			honey.addDroplet(top, dr, dl, 10)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 4: Survival hollow-log bee-gum hive
// -----------------------------------------------------------------------------

func mbhvBuildLog(body, roof, honey *mbhvBuilder, cfg mbhvNormalizedOpts, rng *mbhvRNG) {
	const (
		logH       = 0.78
		baseR      = 0.245
		topR       = 0.195
		numRings   = 14
		radialSegs = 20
	)

	phase := rng.Float64() * math.Pi * 2.0
	leanX := rng.Jitter(0.015)
	leanZ := rng.Jitter(0.012)

	// Organic bark-fluted hollow log trunk with flared root base.
	rings := make([][]mbhvVec3, numRings)
	for ri := 0; ri < numRings; ri++ {
		t := float64(ri) / float64(numRings-1)
		y := t * logH
		rLinear := baseR*(1.0-t) + topR*t
		// Root flare near ground.
		rootFlare := 0.0
		if t < 0.22 {
			u := 1.0 - t/0.22
			rootFlare = 0.045 * u * u
		}

		ring := make([]mbhvVec3, radialSegs)
		for si := 0; si < radialSegs; si++ {
			ang := 2.0 * math.Pi * float64(si) / float64(radialSegs)
			// Vertical bark ridges + subtle root lobes near ground.
			barkRidge := 0.010*math.Sin(7.0*ang+phase) + 0.006*math.Cos(11.0*ang-phase*0.5+t*1.5)
			rootLobe := rootFlare * (0.6 + 0.4*math.Cos(4.0*ang+phase))
			r := rLinear + barkRidge + rootLobe
			ring[si] = mbhvVec3{leanX*t + math.Cos(ang)*r, y, leanZ*t + math.Sin(ang)*r}
		}
		rings[ri] = ring
	}
	body.AddLoft(rings, 2.5, 2.5, true, true)

	// Carved entrance notch near lower front (+Z) with dark recessed interior & wooden landing peg.
	entY := 0.22
	entZ := baseR * 0.88
	roof.AddBox(
		mbhvVec3{-0.062, entY, entZ - 0.025},
		mbhvVec3{0.062, entY + 0.075, entZ + 0.022},
	)
	// Rustic landing sill board wedged below the entrance notch.
	roof.AddBox(
		mbhvVec3{-0.088, entY - 0.022, entZ - 0.01},
		mbhvVec3{0.088, entY + 0.004, entZ + 0.082},
	)

	// Two small organic side bark knots / mushroom-like forest ledges on the trunk.
	for i := 0; i < 2; i++ {
		side := 1.0
		if i == 1 {
			side = -1.0
		}
		ky := 0.34 + float64(i)*0.18 + rng.Jitter(0.03)
		ang := side*math.Pi*0.42 + rng.Jitter(0.2)
		p0 := mbhvVec3{math.Cos(ang) * (topR * 0.85), ky, math.Sin(ang) * (topR * 0.85)}
		p1 := mbhvVec3{math.Cos(ang) * (topR + 0.048), ky + 0.012, math.Sin(ang) * (topR + 0.048)}
		body.AddCylinder(p0, p1, 0.036, 0.022, 8)
	}

	// Pitched wooden board cap sitting atop the cut log end.
	capY := logH - 0.01
	capHalfW := topR + 0.095
	capHalfD := topR + 0.095
	pitch := 0.34
	slopeW := (capHalfW + 0.025) / math.Cos(pitch)
	boardT := 0.028

	// Support gable triangle blocks under the pitched boards.
	roof.AddBox(
		mbhvVec3{-topR * 0.72, capY, -topR * 0.65},
		mbhvVec3{topR * 0.72, capY + 0.045, topR * 0.65},
	)

	// Left roof slab (-X)
	lX := mbhvVec3{math.Cos(pitch), math.Sin(pitch), 0}
	lY := mbhvVec3{-math.Sin(pitch), math.Cos(pitch), 0}
	lC := mbhvVec3{leanX - capHalfW*0.48, capY + 0.035 + math.Tan(pitch)*capHalfW*0.48, leanZ}
	roof.AddOrientedBox(lC, mbhvVec3{slopeW * 0.52, boardT * 0.5, capHalfD}, lX, lY, mbhvVec3{0, 0, 1})

	// Right roof slab (+X)
	rX := mbhvVec3{math.Cos(pitch), -math.Sin(pitch), 0}
	rY := mbhvVec3{math.Sin(pitch), math.Cos(pitch), 0}
	rC := mbhvVec3{leanX + capHalfW*0.48, capY + 0.035 + math.Tan(pitch)*capHalfW*0.48, leanZ}
	roof.AddOrientedBox(rC, mbhvVec3{slopeW * 0.52, boardT * 0.5, capHalfD}, rX, rY, mbhvVec3{0, 0, 1})

	// Rough timber ridge cap beam.
	ridgeY := capY + 0.035 + math.Tan(pitch)*capHalfW
	roof.AddBox(
		mbhvVec3{leanX - 0.028, ridgeY - 0.008, leanZ - capHalfD - 0.012},
		mbhvVec3{leanX + 0.028, ridgeY + 0.024, leanZ + capHalfD + 0.012},
	)

	// Glossy golden honey seeping out of the carved entrance notch and down the bark.
	if cfg.honey {
		honey.addPuddle(mbhvVec3{rng.Jitter(0.012), entY + 0.006, entZ + 0.042}, 0.064, 0.036, 0.013, 12, rng)
		for i := 0; i < 4; i++ {
			dx := -0.048 + float64(i)*0.032 + rng.Jitter(0.01)
			dr := 0.011 + rng.Float64()*0.006
			dl := 0.036 + rng.Float64()*0.035
			honey.addDroplet(mbhvVec3{dx, entY - 0.005, entZ + 0.080}, dr, dl, 10)
		}
		// Small honey bead peeking from under the top log cap.
		honey.addDroplet(mbhvVec3{leanX + 0.04 + rng.Jitter(0.02), capY - 0.005, leanZ + topR + 0.008}, 0.013, 0.038, 10)
	}
}

// -----------------------------------------------------------------------------
// Style 5: Cozy garden timber solitary-bee hotel with cubbies & bamboo reeds
// -----------------------------------------------------------------------------

func mbhvBuildHotel(body, roof, honey *mbhvBuilder, cfg mbhvNormalizedOpts, rng *mbhvRNG) {
	const (
		standH = 0.26
		houseW = 0.46
		houseD = 0.26
		houseH = 0.44
		gableH = 0.22
		wallT  = 0.024
	)

	halfW := houseW * 0.5
	halfD := houseD * 0.5

	// Sturdy 4-leg garden stand with lower shelf.
	legW := 0.038
	legXs := []float64{-halfW + legW*0.5 + 0.012, halfW - legW*0.5 - 0.012}
	legZs := []float64{-halfD + legW*0.5 + 0.012, halfD - legW*0.5 - 0.012}
	for _, lx := range legXs {
		for _, lz := range legZs {
			body.AddBox(
				mbhvVec3{lx - legW*0.5, 0, lz - legW*0.5},
				mbhvVec3{lx + legW*0.5, standH, lz + legW*0.5},
			)
		}
	}
	// Lower cross shelf on the stand.
	body.AddBox(mbhvVec3{-halfW + 0.01, standH * 0.34, -halfD + 0.01}, mbhvVec3{halfW - 0.01, standH*0.34 + 0.022, halfD - 0.01})

	// Timber house base floor (extending slightly forward as a cozy ledge).
	floorY0 := standH
	floorY1 := standH + wallT
	body.AddBox(mbhvVec3{-halfW - 0.015, floorY0, -halfD - 0.01}, mbhvVec3{halfW + 0.015, floorY1, halfD + 0.045})

	// Left, right, and back outer timber walls.
	eaveY := floorY1 + houseH
	body.AddBox(mbhvVec3{-halfW, floorY1, -halfD}, mbhvVec3{-halfW + wallT, eaveY, halfD})
	body.AddBox(mbhvVec3{halfW - wallT, floorY1, -halfD}, mbhvVec3{halfW, eaveY, halfD})
	body.AddBox(mbhvVec3{-halfW + wallT, floorY1, -halfD}, mbhvVec3{halfW - wallT, eaveY, -halfD + wallT})

	// Triangular back gable wall up to the roof ridge.
	backSteps := 6
	for i := 0; i < backSteps; i++ {
		t0 := float64(i) / float64(backSteps)
		t1 := float64(i+1) / float64(backSteps)
		y0 := eaveY + t0*gableH
		y1 := eaveY + t1*gableH
		hw := (halfW - wallT*0.5) * (1.0 - (t0+t1)*0.5)
		if hw > 0.01 {
			body.AddBox(mbhvVec3{-hw, y0, -halfD}, mbhvVec3{hw, y1, -halfD + wallT})
		}
	}

	// Internal compartmentalized cubby dividers: middle shelf, attic floor, and vertical partitions.
	midY := floorY1 + houseH*0.5
	body.AddBox(mbhvVec3{-halfW + wallT, midY - wallT*0.4, -halfD + wallT}, mbhvVec3{halfW - wallT, midY + wallT*0.4, halfD - 0.004})
	body.AddBox(mbhvVec3{-halfW + wallT, eaveY - wallT*0.4, -halfD + wallT}, mbhvVec3{halfW - wallT, eaveY + wallT*0.4, halfD - 0.004})
	// Vertical partition in lower row (center) and upper row (offset slightly).
	body.AddBox(mbhvVec3{-wallT * 0.4, floorY1, -halfD + wallT}, mbhvVec3{wallT * 0.4, midY - wallT*0.4, halfD - 0.004})
	body.AddBox(mbhvVec3{-0.04 - wallT*0.4, midY + wallT*0.4, -halfD + wallT}, mbhvVec3{-0.04 + wallT*0.4, eaveY - wallT*0.4, halfD - 0.004})

	// Bundled bamboo reed tubes packed into the 4 main cubbies + attic loft.
	type mbhvCubby struct {
		x0, x1, y0, y1 float64
		cols, rows     int
	}
	cubbies := []mbhvCubby{
		{-halfW + wallT + 0.012, -wallT*0.4 - 0.012, floorY1 + 0.012, midY - wallT*0.4 - 0.012, 4, 3},
		{wallT*0.4 + 0.012, halfW - wallT - 0.012, floorY1 + 0.012, midY - wallT*0.4 - 0.012, 3, 3},
		{-halfW + wallT + 0.012, -0.04 - wallT*0.4 - 0.012, midY + wallT*0.4 + 0.012, eaveY - wallT*0.4 - 0.012, 3, 3},
		{-0.04 + wallT*0.4 + 0.012, halfW - wallT - 0.012, midY + wallT*0.4 + 0.012, eaveY - wallT*0.4 - 0.012, 4, 3},
	}
	reedBackZ := -halfD + wallT + 0.004
	for _, cb := range cubbies {
		dx := (cb.x1 - cb.x0) / float64(cb.cols)
		dy := (cb.y1 - cb.y0) / float64(cb.rows)
		rBase := math.Min(dx, dy) * 0.43
		for r := 0; r < cb.rows; r++ {
			for c := 0; c < cb.cols; c++ {
				cx := cb.x0 + (float64(c)+0.5)*dx + rng.Jitter(dx*0.08)
				cy := cb.y0 + (float64(r)+0.5)*dy + rng.Jitter(dy*0.08)
				rad := rBase * (0.82 + rng.Float64()*0.24)
				frontZ := halfD - 0.008 + rng.Jitter(0.014)
				roof.AddCylinder(mbhvVec3{cx, cy, reedBackZ}, mbhvVec3{cx, cy, frontZ}, rad, rad*0.95, 8)
			}
		}
	}

	// Attic loft bamboo bundle (triangular cluster).
	atticRows := []struct {
		y     float64
		count int
		span  float64
	}{
		{eaveY + wallT*0.4 + 0.026, 5, halfW * 0.66},
		{eaveY + wallT*0.4 + 0.072, 3, halfW * 0.40},
		{eaveY + wallT*0.4 + 0.118, 1, 0},
	}
	for _, ar := range atticRows {
		for i := 0; i < ar.count; i++ {
			var cx float64
			if ar.count == 1 {
				cx = 0
			} else {
				cx = -ar.span + 2.0*ar.span*float64(i)/float64(ar.count-1)
			}
			cx += rng.Jitter(0.006)
			rad := 0.017 + rng.Float64()*0.005
			frontZ := halfD - 0.010 + rng.Jitter(0.012)
			roof.AddCylinder(mbhvVec3{cx, ar.y, reedBackZ}, mbhvVec3{cx, ar.y, frontZ}, rad, rad*0.95, 8)
		}
	}

	// Pitched gable roof overhanging the timber bee hotel.
	pitch := math.Atan2(gableH, halfW)
	eaveOverhang := 0.065
	slopeLen := math.Hypot(halfW+eaveOverhang, gableH+eaveOverhang*math.Tan(pitch))
	roofThick := 0.028
	roofHalfD := halfD + 0.055

	// Left roof slope (-X)
	lX := mbhvVec3{math.Cos(pitch), math.Sin(pitch), 0}
	lY := mbhvVec3{-math.Sin(pitch), math.Cos(pitch), 0}
	lMidX := -(halfW + eaveOverhang) * 0.5
	lMidY := eaveY + gableH - math.Tan(pitch)*(-lMidX) + roofThick*0.45
	roof.AddOrientedBox(mbhvVec3{lMidX, lMidY, 0.01}, mbhvVec3{slopeLen * 0.51, roofThick * 0.5, roofHalfD}, lX, lY, mbhvVec3{0, 0, 1})

	// Right roof slope (+X)
	rX := mbhvVec3{math.Cos(pitch), -math.Sin(pitch), 0}
	rY := mbhvVec3{math.Sin(pitch), math.Cos(pitch), 0}
	rMidX := (halfW + eaveOverhang) * 0.5
	rMidY := eaveY + gableH - math.Tan(pitch)*rMidX + roofThick*0.45
	roof.AddOrientedBox(mbhvVec3{rMidX, rMidY, 0.01}, mbhvVec3{slopeLen * 0.51, roofThick * 0.5, roofHalfD}, rX, rY, mbhvVec3{0, 0, 1})

	// Ridge cap beam.
	roof.AddBox(
		mbhvVec3{-0.024, eaveY + gableH - 0.006, -roofHalfD + 0.005},
		mbhvVec3{0.024, eaveY + gableH + 0.026, roofHalfD + 0.015},
	)

	// Glossy golden honey / propolis nectar accents on the hotel ledge and reed tips.
	if cfg.honey {
		honey.addPuddle(mbhvVec3{0.05 + rng.Jitter(0.02), floorY1 + 0.003, halfD + 0.018}, 0.068, 0.028, 0.012, 12, rng)
		for i := 0; i < 4; i++ {
			dx := -0.09 + float64(i)*0.06 + rng.Jitter(0.015)
			dr := 0.010 + rng.Float64()*0.005
			dl := 0.028 + rng.Float64()*0.026
			honey.addDroplet(mbhvVec3{dx, floorY0 + wallT*0.4, halfD + 0.044}, dr, dl, 10)
		}
		// Amber wax-sealed honey caps on two prominent reed ends.
		honey.addDroplet(mbhvVec3{-0.08 + rng.Jitter(0.015), midY + 0.055, halfD + 0.004}, 0.013, 0.032, 10)
		honey.addDroplet(mbhvVec3{0.09 + rng.Jitter(0.015), floorY1 + 0.065, halfD + 0.004}, 0.012, 0.030, 10)
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh builder & geometry primitives (mbhv-prefixed)
// -----------------------------------------------------------------------------

type mbhvVec3 struct {
	x, y, z float64
}

func (v mbhvVec3) Add(o mbhvVec3) mbhvVec3 { return mbhvVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mbhvVec3) Sub(o mbhvVec3) mbhvVec3 { return mbhvVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mbhvVec3) Scale(s float64) mbhvVec3 {
	return mbhvVec3{v.x * s, v.y * s, v.z * s}
}

func (v mbhvVec3) Dot(o mbhvVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mbhvVec3) Cross(o mbhvVec3) mbhvVec3 {
	return mbhvVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mbhvVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mbhvVec3) Norm() mbhvVec3 {
	l := v.Len()
	if l <= 1e-12 {
		return mbhvVec3{0, 1, 0}
	}
	return v.Scale(1.0 / l)
}

type mbhvBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbhvBuilder) AddTri(p0, p1, p2, outwardHint mbhvVec3, uv0, uv1, uv2 [2]float64) {
	geo := p1.Sub(p0).Cross(p2.Sub(p0))
	gl := geo.Len()
	if gl <= 1e-10 {
		return
	}
	if geo.Dot(outwardHint) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
		geo = geo.Scale(-1)
	}
	n := geo.Scale(1.0 / gl)
	base := uint32(len(b.positions))
	nv := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
	)
	b.normals = append(b.normals, nv, nv, nv)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mbhvBuilder) AddQuad(p0, p1, p2, p3, outwardHint mbhvVec3, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, outwardHint, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, outwardHint, uv0, uv2, uv3)
}

func (b *mbhvBuilder) AddBox(minP, maxP mbhvVec3) {
	if maxP.x <= minP.x || maxP.y <= minP.y || maxP.z <= minP.z {
		return
	}
	c := minP.Add(maxP).Scale(0.5)
	h := maxP.Sub(minP).Scale(0.5)
	b.AddOrientedBox(c, h, mbhvVec3{1, 0, 0}, mbhvVec3{0, 1, 0}, mbhvVec3{0, 0, 1})
}

func (b *mbhvBuilder) AddOrientedBox(center, halfExtents, ax, ay, az mbhvVec3) {
	ux := ax.Norm()
	uy := ay.Norm()
	uz := az.Norm()
	ex := ux.Scale(halfExtents.x)
	ey := uy.Scale(halfExtents.y)
	ez := uz.Scale(halfExtents.z)

	p000 := center.Sub(ex).Sub(ey).Sub(ez)
	p100 := center.Add(ex).Sub(ey).Sub(ez)
	p110 := center.Add(ex).Add(ey).Sub(ez)
	p010 := center.Sub(ex).Add(ey).Sub(ez)
	p001 := center.Sub(ex).Sub(ey).Add(ez)
	p101 := center.Add(ex).Sub(ey).Add(ez)
	p111 := center.Add(ex).Add(ey).Add(ez)
	p011 := center.Sub(ex).Add(ey).Add(ez)

	sx, sy, sz := halfExtents.x*2, halfExtents.y*2, halfExtents.z*2
	// +Z front
	b.AddQuad(p001, p101, p111, p011, uz, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	b.AddQuad(p100, p000, p010, p110, uz.Scale(-1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	b.AddQuad(p101, p100, p110, p111, ux, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	b.AddQuad(p000, p001, p011, p010, ux.Scale(-1), [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	b.AddQuad(p011, p111, p110, p010, uy, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	b.AddQuad(p000, p100, p101, p001, uy.Scale(-1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (b *mbhvBuilder) AddCylinder(p0, p1 mbhvVec3, r0, r1 float64, segs int) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 || segs < 3 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := mbhvVec3{0, 1, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = mbhvVec3{1, 0, 0}
	}
	vAxis := ref.Cross(uAxis).Norm()
	wAxis := uAxis.Cross(vAxis).Norm()

	ring0 := make([]mbhvVec3, segs)
	ring1 := make([]mbhvVec3, segs)
	radials := make([]mbhvVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := vAxis.Scale(ca).Add(wAxis.Scale(sa)).Norm()
		radials[i] = rad
		ring0[i] = p0.Add(rad.Scale(r0))
		ring1[i] = p1.Add(rad.Scale(r1))
	}

	circum := math.Pi * (r0 + r1)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circum
		u1 := float64(i+1) / float64(segs) * circum
		nMid := radials[i].Add(radials[j]).Norm()
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], nMid,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}

	// Bottom and top caps.
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		if r0 > 1e-6 {
			b.AddTri(p0, ring0[j], ring0[i], uAxis.Scale(-1), [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
		if r1 > 1e-6 {
			b.AddTri(p1, ring1[i], ring1[j], uAxis, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// addTorusRing adds a horizontal coiled-straw torus ring centered at (0, centerY, 0).
// When gapHalfAngle > 0, the ring leaves an opening centered on +Z (theta = pi/2) and caps both ends.
func (b *mbhvBuilder) AddTorusRing(centerY, majorR, minorR float64, majorSegs, minorSegs int, waveAmp, waveFreq, gapHalfAngle float64, rng *mbhvRNG) {
	if majorSegs < 6 || minorSegs < 5 || majorR <= 1e-4 || minorR <= 1e-4 {
		return
	}
	phase := rng.Float64() * math.Pi * 2.0
	startAng := 0.0
	spanAng := 2.0 * math.Pi
	closed := true
	if gapHalfAngle > 0.02 && gapHalfAngle < math.Pi*0.8 {
		startAng = math.Pi*0.5 + gapHalfAngle
		spanAng = 2.0*math.Pi - 2.0*gapHalfAngle
		closed = false
	}

	numSteps := majorSegs
	if !closed {
		numSteps = majorSegs + 1
	}

	rings := make([][]mbhvVec3, numSteps)
	centers := make([]mbhvVec3, numSteps)
	for i := 0; i < numSteps; i++ {
		t := float64(i) / float64(majorSegs)
		theta := startAng + t*spanAng
		ct, st := math.Cos(theta), math.Sin(theta)
		wobbleR := majorR + waveAmp*math.Sin(waveFreq*theta+phase)
		wobbleY := centerY + waveAmp*0.6*math.Cos(waveFreq*0.5*theta+phase)
		c := mbhvVec3{ct * wobbleR, wobbleY, st * wobbleR}
		centers[i] = c

		radial := mbhvVec3{ct, 0, st}
		up := mbhvVec3{0, 1, 0}
		ring := make([]mbhvVec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			// Subtle braided straw ridge modulation.
			rLoc := minorR * (1.0 + 0.06*math.Sin(3.0*phi+theta*8.0))
			off := radial.Scale(math.Cos(phi) * rLoc).Add(up.Scale(math.Sin(phi) * rLoc))
			ring[j] = c.Add(off)
		}
		rings[i] = ring
	}

	segCount := majorSegs
	for i := 0; i < segCount; i++ {
		inext := (i + 1) % numSteps
		if !closed && i+1 >= numSteps {
			break
		}
		u0 := float64(i) / float64(majorSegs) * 2.0 * math.Pi * majorR
		u1 := float64(i+1) / float64(majorSegs) * 2.0 * math.Pi * majorR
		cMid := centers[i].Add(centers[inext]).Scale(0.5)
		for j := 0; j < minorSegs; j++ {
			jnext := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs) * 2.0 * math.Pi * minorR
			v1 := float64(j+1) / float64(minorSegs) * 2.0 * math.Pi * minorR
			p00 := rings[i][j]
			p10 := rings[inext][j]
			p11 := rings[inext][jnext]
			p01 := rings[i][jnext]
			mid := p00.Add(p10).Add(p11).Add(p01).Scale(0.25)
			outHint := mid.Sub(cMid).Norm()
			b.AddQuad(p00, p10, p11, p01, outHint,
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	// Cap open ends when a doorway gap is present.
	if !closed {
		tStart := centers[1].Sub(centers[0]).Scale(-1).Norm()
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			b.AddTri(centers[0], rings[0][j], rings[0][jn], tStart, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
		last := numSteps - 1
		tEnd := centers[last].Sub(centers[last-1]).Norm()
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			b.AddTri(centers[last], rings[last][j], rings[last][jn], tEnd, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// addLoft connects a stack of equal-length closed vertex rings into an organic mesh.
func (b *mbhvBuilder) AddLoft(rings [][]mbhvVec3, uScale, vScale float64, capBottom, capTop bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	numRings := len(rings)
	segs := len(rings[0])

	centers := make([]mbhvVec3, numRings)
	for ri, ring := range rings {
		var sum mbhvVec3
		for _, p := range ring {
			sum = sum.Add(p)
		}
		centers[ri] = sum.Scale(1.0 / float64(len(ring)))
	}

	for ri := 0; ri+1 < numRings; ri++ {
		v0 := float64(ri) / float64(numRings-1) * vScale
		v1 := float64(ri+1) / float64(numRings-1) * vScale
		cMid := centers[ri].Add(centers[ri+1]).Scale(0.5)
		for si := 0; si < segs; si++ {
			sn := (si + 1) % segs
			u0 := float64(si) / float64(segs) * uScale
			u1 := float64(si+1) / float64(segs) * uScale
			p00 := rings[ri][si]
			p10 := rings[ri][sn]
			p11 := rings[ri+1][sn]
			p01 := rings[ri+1][si]
			mid := p00.Add(p10).Add(p11).Add(p01).Scale(0.25)
			outHint := mid.Sub(cMid).Norm()
			b.AddQuad(p00, p10, p11, p01, outHint,
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	if capBottom {
		c0 := centers[0]
		for si := 0; si < segs; si++ {
			sn := (si + 1) % segs
			b.AddTri(c0, rings[0][sn], rings[0][si], mbhvVec3{0, -1, 0},
				[2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capTop {
		last := numRings - 1
		cLast := centers[last]
		for si := 0; si < segs; si++ {
			sn := (si + 1) % segs
			b.AddTri(cLast, rings[last][si], rings[last][sn], mbhvVec3{0, 1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// addDroplet creates a glossy hanging teardrop honey droplet starting at topCenter and hanging downward.
func (b *mbhvBuilder) addDroplet(topCenter mbhvVec3, radius, length float64, segs int) {
	if radius <= 1e-4 || length <= 1e-4 || segs < 5 {
		return
	}
	const vSteps = 7
	rings := make([][]mbhvVec3, vSteps)
	for vi := 0; vi < vSteps; vi++ {
		// t=0 at bottom rounded tip, t=1 at top attachment stem.
		t := float64(vi) / float64(vSteps-1)
		y := topCenter.y - (1.0-t)*length
		var r float64
		if t < 0.35 {
			// Rounded lower bulb.
			u := t / 0.35
			r = radius * math.Sin(u*math.Pi*0.5)
			if r < radius*0.18 {
				r = radius * 0.18
			}
		} else {
			// Tapered upper neck clinging to the edge.
			u := (t - 0.35) / 0.65
			r = radius * (1.0 - 0.62*u)
		}
		ring := make([]mbhvVec3, segs)
		for si := 0; si < segs; si++ {
			ang := 2.0 * math.Pi * float64(si) / float64(segs)
			ring[si] = mbhvVec3{topCenter.x + math.Cos(ang)*r, y, topCenter.z + math.Sin(ang)*r}
		}
		rings[vi] = ring
	}
	b.AddLoft(rings, 1.0, 1.0, true, true)
}

// addPuddle creates a flattened organic glossy honey puddle resting at center.y.
func (b *mbhvBuilder) addPuddle(center mbhvVec3, rx, rz, height float64, segs int, rng *mbhvRNG) {
	if rx <= 1e-4 || rz <= 1e-4 || height <= 1e-4 || segs < 6 {
		return
	}
	phase := rng.Float64() * math.Pi * 2.0
	rings := make([][]mbhvVec3, 3)
	scales := [3]float64{1.0, 0.88, 0.32}
	heights := [3]float64{0.0, height * 0.72, height}
	for ri := 0; ri < 3; ri++ {
		ring := make([]mbhvVec3, segs)
		for si := 0; si < segs; si++ {
			ang := 2.0 * math.Pi * float64(si) / float64(segs)
			wobble := 1.0 + 0.14*math.Sin(3.0*ang+phase) + 0.08*math.Cos(5.0*ang-phase)
			ring[si] = mbhvVec3{
				center.x + math.Cos(ang)*rx*scales[ri]*wobble,
				center.y + heights[ri],
				center.z + math.Sin(ang)*rz*scales[ri]*wobble,
			}
		}
		rings[ri] = ring
	}
	b.AddLoft(rings, 1.0, 1.0, true, true)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & utility helpers (mbhv-prefixed)
// -----------------------------------------------------------------------------

type mbhvRNG struct {
	state uint64
}

func mbhvNewRNG(seed int64) *mbhvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbhvRNG{state: s}
}

func (r *mbhvRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbhvRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mbhvRNG) Jitter(amplitude float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amplitude
}

func mbhvIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbhvCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbhvCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbhvCleanZero(v[0]), mbhvCleanZero(v[1]), mbhvCleanZero(v[2])}
}

func mbhvParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbhvSRGBToLinear(float64(r) / 255.0),
		mbhvSRGBToLinear(float64(g) / 255.0),
		mbhvSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbhvSRGBToLinear(c float64) float64 {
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

func mbhvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbeehive-*.tmp")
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
