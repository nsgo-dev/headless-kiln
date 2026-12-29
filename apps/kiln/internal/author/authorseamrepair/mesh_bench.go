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
	mbncDefaultStyle      = "park"
	mbncDefaultLength     = 1.8
	mbncDefaultSeatHeight = 0.45
	mbncDefaultSlats      = 4
	mbncDefaultSeed       = int64(1)

	mbncMinLength     = 0.6
	mbncMaxLength     = 6.0
	mbncMinSeatHeight = 0.25
	mbncMaxSeatHeight = 0.85
	mbncMinSlats      = 1
	mbncMaxSlats      = 12
)

// MeshBenchOptions configures BuildMeshBench and WriteMeshBenchGLB.
type MeshBenchOptions struct {
	Style      string
	Length     float64
	SeatHeight float64
	Backrest   *bool
	Armrests   *bool
	Slats      int
	WoodColor  string
	FrameColor string
	Seed       int64
}

// DefaultMeshBenchOptions returns the default procedural bench generator options.
func DefaultMeshBenchOptions() MeshBenchOptions {
	return MeshBenchOptions{
		Style:      mbncDefaultStyle,
		Length:     mbncDefaultLength,
		SeatHeight: mbncDefaultSeatHeight,
		Slats:      mbncDefaultSlats,
		Seed:       mbncDefaultSeed,
	}
}

// MeshBenchReport summarizes a BuildMeshBench or WriteMeshBenchGLB run.
type MeshBenchReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Length     float64    `json:"length"`
	SeatHeight float64    `json:"seatHeight"`
	Backrest   bool       `json:"backrest"`
	Armrests   bool       `json:"armrests"`
	Slats      int        `json:"slats"`
	Seed       int64      `json:"seed"`
	Materials  []string   `json:"materials"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mbncNormalizedOpts struct {
	style      string
	length     float64
	seatHeight float64
	backrest   bool
	armrests   bool
	slats      int
	woodColor  [3]float64
	frameColor [3]float64
	seed       int64
}

type mbncStyleSpec struct {
	defaultBackrest bool
	defaultArmrests bool
	defaultWoodHex  string
	defaultFrameHex string
	woodMatName     string
	frameMatName    string
	woodRoughness   float32
	woodMetallic    float32
	frameRoughness  float32
	frameMetallic   float32
}

func mbncStyleDefaults(style string) (mbncStyleSpec, bool) {
	switch style {
	case "park":
		return mbncStyleSpec{
			defaultBackrest: true,
			defaultArmrests: true,
			defaultWoodHex:  "#8b5a2b",
			defaultFrameHex: "#262a2e",
			woodMatName:     "bench_wood",
			frameMatName:    "bench_frame",
			woodRoughness:   0.72,
			woodMetallic:    0.0,
			frameRoughness:  0.42,
			frameMetallic:   0.85,
		}, true
	case "tavern":
		return mbncStyleSpec{
			defaultBackrest: false,
			defaultArmrests: false,
			defaultWoodHex:  "#6f4726",
			defaultFrameHex: "#4a3320",
			woodMatName:     "bench_wood",
			frameMatName:    "bench_frame",
			woodRoughness:   0.84,
			woodMetallic:    0.0,
			frameRoughness:  0.78,
			frameMetallic:   0.15,
		}, true
	case "stone":
		return mbncStyleSpec{
			defaultBackrest: false,
			defaultArmrests: false,
			defaultWoodHex:  "#c8c2b6",
			defaultFrameHex: "#a69f92",
			woodMatName:     "bench_stone",
			frameMatName:    "bench_frame",
			woodRoughness:   0.88,
			woodMetallic:    0.0,
			frameRoughness:  0.90,
			frameMetallic:   0.0,
		}, true
	case "picnic":
		return mbncStyleSpec{
			defaultBackrest: false,
			defaultArmrests: false,
			defaultWoodHex:  "#9c6b3b",
			defaultFrameHex: "#6b4827",
			woodMatName:     "bench_wood",
			frameMatName:    "bench_frame",
			woodRoughness:   0.78,
			woodMetallic:    0.0,
			frameRoughness:  0.82,
			frameMetallic:   0.0,
		}, true
	case "modern":
		return mbncStyleSpec{
			defaultBackrest: false,
			defaultArmrests: false,
			defaultWoodHex:  "#b5834c",
			defaultFrameHex: "#7c8085",
			woodMatName:     "bench_wood",
			frameMatName:    "bench_frame",
			woodRoughness:   0.64,
			woodMetallic:    0.0,
			frameRoughness:  0.76,
			frameMetallic:   0.20,
		}, true
	default:
		return mbncStyleSpec{}, false
	}
}

func mbncNormalizeOptions(opts MeshBenchOptions) (mbncNormalizedOpts, mbncStyleSpec, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbncDefaultStyle
	}
	spec, ok := mbncStyleDefaults(style)
	if !ok {
		return mbncNormalizedOpts{}, mbncStyleSpec{}, fmt.Errorf("gen mesh bench: unsupported style %q (want park, tavern, stone, picnic, or modern)", opts.Style)
	}

	if !mbncIsFinite(opts.Length) || opts.Length < mbncMinLength || opts.Length > mbncMaxLength {
		return mbncNormalizedOpts{}, mbncStyleSpec{}, fmt.Errorf("gen mesh bench: length must be in [%.2f, %.2f], got %v", mbncMinLength, mbncMaxLength, opts.Length)
	}
	if !mbncIsFinite(opts.SeatHeight) || opts.SeatHeight < mbncMinSeatHeight || opts.SeatHeight > mbncMaxSeatHeight {
		return mbncNormalizedOpts{}, mbncStyleSpec{}, fmt.Errorf("gen mesh bench: seat-height must be in [%.2f, %.2f], got %v", mbncMinSeatHeight, mbncMaxSeatHeight, opts.SeatHeight)
	}
	if opts.Slats < mbncMinSlats || opts.Slats > mbncMaxSlats {
		return mbncNormalizedOpts{}, mbncStyleSpec{}, fmt.Errorf("gen mesh bench: slats must be in [%d, %d], got %d", mbncMinSlats, mbncMaxSlats, opts.Slats)
	}

	backrest := spec.defaultBackrest
	if opts.Backrest != nil {
		backrest = *opts.Backrest
	}
	armrests := spec.defaultArmrests
	if opts.Armrests != nil {
		armrests = *opts.Armrests
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = spec.defaultWoodHex
	}
	woodColor, err := mbncParseHexRGBLinear(woodHex)
	if err != nil {
		return mbncNormalizedOpts{}, mbncStyleSpec{}, diag.Usagef("-wood-color: %v", err)
	}

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = spec.defaultFrameHex
	}
	frameColor, err := mbncParseHexRGBLinear(frameHex)
	if err != nil {
		return mbncNormalizedOpts{}, mbncStyleSpec{}, diag.Usagef("-frame-color: %v", err)
	}

	return mbncNormalizedOpts{
		style:      style,
		length:     opts.Length,
		seatHeight: opts.SeatHeight,
		backrest:   backrest,
		armrests:   armrests,
		slats:      opts.Slats,
		woodColor:  woodColor,
		frameColor: frameColor,
		seed:       opts.Seed,
	}, spec, nil
}

// BuildMeshBench constructs a deterministic procedural bench or picnic table scene model
// grounded at Y = 0 with outward unit normals, UVs, and multi-material PBR assignment.
func BuildMeshBench(opts MeshBenchOptions) (*scenemodel.Built, MeshBenchReport, error) {
	cfg, spec, err := mbncNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBenchReport{}, err
	}

	rng := mbncNewRNG(cfg.seed)
	wood := &mbncBuilder{}
	frame := &mbncBuilder{}

	switch cfg.style {
	case "park":
		mbncBuildPark(wood, frame, cfg, rng)
	case "tavern":
		mbncBuildTavern(wood, frame, cfg, rng)
	case "stone":
		mbncBuildStone(wood, frame, cfg, rng)
	case "picnic":
		mbncBuildPicnic(wood, frame, cfg, rng)
	case "modern":
		mbncBuildModern(wood, frame, cfg, rng)
	}

	// Ground all geometry strictly at Y = 0.
	minY := math.Inf(1)
	for _, b := range []*mbncBuilder{wood, frame} {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, b := range []*mbncBuilder{wood, frame} {
			for i := range b.positions {
				y := b.positions[i].Y + shift
				if math.Abs(float64(y)) < 1e-6 {
					y = 0
				}
				b.positions[i].Y = y
			}
		}
	}

	type mbncSlot struct {
		name      string
		builder   *mbncBuilder
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []mbncSlot{
		{
			name:      spec.woodMatName,
			builder:   wood,
			color:     cfg.woodColor,
			roughness: spec.woodRoughness,
			metallic:  spec.woodMetallic,
		},
		{
			name:      spec.frameMatName,
			builder:   frame,
			color:     cfg.frameColor,
			roughness: spec.frameRoughness,
			metallic:  spec.frameMetallic,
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
		return nil, MeshBenchReport{}, errors.New("gen mesh bench: generated empty mesh")
	}

	nodeName := "bench_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBenchReport{}, fmt.Errorf("gen mesh bench: build scene graph: %w", err)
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

	rep := MeshBenchReport{
		Style:      cfg.style,
		Length:     cfg.length,
		SeatHeight: cfg.seatHeight,
		Backrest:   cfg.backrest,
		Armrests:   cfg.armrests,
		Slats:      cfg.slats,
		Seed:       cfg.seed,
		Materials:  matNames,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		BoundsMin:  mbncCleanVec3(bMin),
		BoundsMax:  mbncCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBenchGLB generates a bench GLB and writes it atomically to outPath.
func WriteMeshBenchGLB(outPath string, opts MeshBenchOptions) (MeshBenchReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBenchReport{}, errors.New("gen mesh bench: output path is required")
	}

	built, rep, err := BuildMeshBench(opts)
	if err != nil {
		return MeshBenchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBenchReport{}, fmt.Errorf("gen mesh bench: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBenchReport{}, fmt.Errorf("gen mesh bench: mkdir: %w", err)
	}
	if err := mbncWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBenchReport{}, fmt.Errorf("gen mesh bench: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// mbncBuildPark builds a classic city-park slat bench with curved slatted wood
// seat & backrest, cast-iron legs, crossbars, and armrests.
func mbncBuildPark(wood, frame *mbncBuilder, cfg mbncNormalizedOpts, rng *mbncRNG) {
	L := cfg.length
	H := cfg.seatHeight
	seatDepth := 0.46
	slatThick := 0.026
	slats := cfg.slats

	// Seat slats: gentle ergonomic dip toward the rear with rounded front lip drop.
	seatSpanZ := seatDepth - 0.04
	gapZ := 0.014
	slatDepth := (seatSpanZ - gapZ*float64(slats-1)) / float64(slats)
	if slatDepth < 0.024 {
		slatDepth = 0.024
		gapZ = math.Max(0.004, (seatSpanZ-slatDepth*float64(slats))/math.Max(1, float64(slats-1)))
	}

	for i := 0; i < slats; i++ {
		t := 0.5
		if slats > 1 {
			t = float64(i) / float64(slats-1) // 0 = rear, 1 = front
		}
		z := -seatSpanZ*0.5 + slatDepth*0.5 + float64(i)*(slatDepth+gapZ)
		// Ergonomic profile: rear slightly lower, slight cradle dip at t=0.35, front lip rolls gently.
		curveY := 0.018*math.Sin(t*math.Pi) - 0.012*(1.0-t)
		pitchX := -0.06 * (1.0 - 2.0*t) // slight tilt following curve
		if i == slats-1 && slats >= 3 {
			// Front bullnose slat rolls slightly downward.
			pitchX = 0.14
			curveY -= 0.006
		}
		jY := rng.Jitter(0.0018)
		jPitch := rng.Jitter(0.008)
		wood.AddBox(
			mbncVec3{0, H - slatThick*0.5 + curveY + jY, z},
			mbncVec3{L, slatThick, slatDepth},
			pitchX+jPitch, 0, rng.Jitter(0.002),
		)
	}

	// Backrest slats (angled comfortably backward).
	backHeight := 0.42
	backTilt := 0.24 // ~14 degrees backward
	backBaseY := H + 0.08
	backBaseZ := -seatDepth*0.5 - 0.02

	if cfg.backrest {
		backSlats := slats
		backSpan := backHeight - 0.05
		backGap := 0.016
		backSlatH := (backSpan - backGap*float64(backSlats-1)) / float64(backSlats)
		if backSlatH < 0.024 {
			backSlatH = 0.024
			backGap = math.Max(0.004, (backSpan-backSlatH*float64(backSlats))/math.Max(1, float64(backSlats-1)))
		}
		for i := 0; i < backSlats; i++ {
			s := backSlatH*0.5 + float64(i)*(backSlatH+backGap)
			t := 0.5
			if backSlats > 1 {
				t = float64(i) / float64(backSlats-1)
			}
			// Gentle lumbar curve forward in the lower-middle back.
			lumbar := 0.014 * math.Sin(t*math.Pi)
			y := backBaseY + s*math.Cos(backTilt) + rng.Jitter(0.0015)
			z := backBaseZ - s*math.Sin(backTilt) + lumbar
			wood.AddBox(
				mbncVec3{0, y, z},
				mbncVec3{L, backSlatH, slatThick},
				-backTilt+rng.Jitter(0.006), 0, rng.Jitter(0.002),
			)
		}
	}

	// Cast-iron frame assemblies: 2 end frames, plus a center frame for longer benches.
	frameXs := mbncSupportPositions(L, 0.11, 2.2)
	legW := 0.036
	legD := 0.042
	frontZ := seatDepth*0.5 - 0.055
	rearZ := -seatDepth*0.5 + 0.045

	for idx, fx := range frameXs {
		isEnd := idx == 0 || idx == len(frameXs)-1

		// Front leg (slightly splayed forward at foot) + foot pad.
		frame.AddBeam(mbncVec3{fx, 0.015, frontZ + 0.035}, mbncVec3{fx, H - slatThick, frontZ - 0.01}, legW, legD)
		frame.AddBox(mbncVec3{fx, 0.012, frontZ + 0.04}, mbncVec3{legW * 1.6, 0.024, 0.075}, 0, 0, 0)

		// Rear leg (slightly splayed backward at foot) + foot pad.
		frame.AddBeam(mbncVec3{fx, 0.015, rearZ - 0.045}, mbncVec3{fx, H - slatThick, rearZ}, legW, legD)
		frame.AddBox(mbncVec3{fx, 0.012, rearZ - 0.05}, mbncVec3{legW * 1.6, 0.024, 0.075}, 0, 0, 0)

		// Seat cradle rail connecting front and rear legs under the slats.
		frame.AddBeam(mbncVec3{fx, H - slatThick - 0.018, rearZ - 0.015}, mbncVec3{fx, H - slatThick - 0.01, frontZ + 0.01}, legW*0.95, 0.036)

		// Decorative lower horizontal tie bar + curved arch strut between front and rear legs.
		tieY := H * 0.36
		frame.AddBeam(mbncVec3{fx, tieY, rearZ - 0.028}, mbncVec3{fx, tieY, frontZ + 0.02}, legW*0.75, 0.024)
		frame.AddBeam(mbncVec3{fx, tieY, (frontZ + rearZ) * 0.5}, mbncVec3{fx, H - slatThick - 0.02, frontZ - 0.02}, legW*0.65, 0.022)
		frame.AddBeam(mbncVec3{fx, tieY, (frontZ + rearZ) * 0.5}, mbncVec3{fx, H - slatThick - 0.02, rearZ + 0.02}, legW*0.65, 0.022)

		// Backrest iron standard.
		if cfg.backrest {
			topY := backBaseY + backHeight*math.Cos(backTilt)
			topZ := backBaseZ - backHeight*math.Sin(backTilt) - slatThick*0.5
			frame.AddBeam(mbncVec3{fx, H - slatThick - 0.015, rearZ - 0.01}, mbncVec3{fx, topY, topZ}, legW*0.9, 0.032)
			// Cast-iron finial cap on top of standard.
			frame.AddBox(mbncVec3{fx, topY + 0.012, topZ - 0.004}, mbncVec3{legW * 1.15, 0.024, 0.038}, -backTilt, 0, 0)
		}

		// Cast-iron armrests on the outer frames only.
		if cfg.armrests && isEnd {
			armH := H + 0.20
			armFrontZ := frontZ + 0.01
			armRearZ := rearZ - 0.025
			if cfg.backrest {
				// Connect into the backrest standard at arm height.
				s := (armH - backBaseY) / math.Cos(backTilt)
				if s > 0 {
					armRearZ = backBaseZ - s*math.Sin(backTilt) - slatThick*0.5
				}
			}
			// Vertical front riser from seat front to armrest.
			frame.AddBeam(mbncVec3{fx, H - slatThick, frontZ - 0.005}, mbncVec3{fx, armH - 0.012, armFrontZ - 0.01}, legW*0.85, 0.028)
			// Curved/scroll horizontal armrest bar.
			frame.AddBeam(mbncVec3{fx, armH, armRearZ}, mbncVec3{fx, armH, armFrontZ}, legW*1.15, 0.024)
			// Front scroll drop accent.
			frame.AddBox(mbncVec3{fx, armH - 0.018, armFrontZ + 0.012}, mbncVec3{legW * 1.15, 0.032, 0.028}, 0.35, 0, 0)
			if !cfg.backrest {
				// Rear armrest riser when there is no backrest standard.
				frame.AddBeam(mbncVec3{fx, H - slatThick, rearZ}, mbncVec3{fx, armH - 0.01, armRearZ}, legW*0.85, 0.028)
			}
		}
	}

	// Longitudinal steel under-seat stretcher & diagonal stability struts.
	spanLen := frameXs[len(frameXs)-1] - frameXs[0]
	if spanLen > 0.05 {
		frame.AddBox(mbncVec3{0, H * 0.36, 0}, mbncVec3{spanLen, 0.022, 0.024}, 0, 0, 0)
		frame.AddBeam(mbncVec3{frameXs[0], H * 0.36, 0}, mbncVec3{frameXs[0] + math.Min(0.28, spanLen*0.35), H - slatThick - 0.015, 0}, 0.02, 0.02)
		frame.AddBeam(mbncVec3{frameXs[len(frameXs)-1], H * 0.36, 0}, mbncVec3{frameXs[len(frameXs)-1] - math.Min(0.28, spanLen*0.35), H - slatThick - 0.015, 0}, 0.02, 0.02)
	}
}

// mbncBuildTavern builds a medieval/RPG heavy timber plank bench with A-frame
// trestle legs, a wedged stretcher beam, and optional timber backrest/armrests.
func mbncBuildTavern(wood, frame *mbncBuilder, cfg mbncNormalizedOpts, rng *mbncRNG) {
	L := cfg.length
	H := cfg.seatHeight
	seatDepth := 0.38
	plankThick := 0.052
	slats := cfg.slats

	// Heavy timber seat planks with subtle gaps and chamfered edges.
	gapZ := 0.010
	if slats == 1 {
		gapZ = 0
	}
	plankD := (seatDepth - gapZ*float64(slats-1)) / float64(slats)
	if plankD < 0.028 {
		plankD = 0.028
		gapZ = math.Max(0.003, (seatDepth-plankD*float64(slats))/math.Max(1, float64(slats-1)))
	}

	for i := 0; i < slats; i++ {
		z := -seatDepth*0.5 + plankD*0.5 + float64(i)*(plankD+gapZ)
		jY := rng.Jitter(0.0025)
		jL := rng.Jitter(0.006)
		wood.AddBeveledBox(
			mbncVec3{0, H - plankThick*0.5 + jY, z},
			mbncVec3{L + jL, plankThick, plankD},
			0.006,
		)
	}

	// Heavy A-frame trestle legs (2 or 3 for very long tavern benches).
	legXs := mbncSupportPositions(L, 0.16, 2.4)
	timberW := 0.068
	timberT := 0.056
	topHalfZ := seatDepth*0.5 - 0.055
	footHalfZ := seatDepth*0.5 + 0.055
	stretcherY := H * 0.34

	for idx, lx := range legXs {
		isEnd := idx == 0 || idx == len(legXs)-1

		// Splayed A-frame front and rear legs.
		frame.AddBeam(mbncVec3{lx, 0.025, footHalfZ}, mbncVec3{lx, H - plankThick, topHalfZ}, timberW, timberT)
		frame.AddBeam(mbncVec3{lx, 0.025, -footHalfZ}, mbncVec3{lx, H - plankThick, -topHalfZ}, timberW, timberT)

		// Wide bottom timber foot sill tying the A-frame base at Y = 0.
		frame.AddBeveledBox(mbncVec3{lx, 0.025, 0}, mbncVec3{timberW * 1.15, 0.05, footHalfZ*2.0 + 0.06}, 0.005)

		// Under-seat cleat beam.
		frame.AddBeveledBox(mbncVec3{lx, H - plankThick - 0.028, 0}, mbncVec3{timberW * 1.1, 0.056, seatDepth - 0.03}, 0.005)

		// Cross-brace at stretcher level.
		midZ := topHalfZ + (footHalfZ-topHalfZ)*(1.0-stretcherY/(H-plankThick))
		frame.AddBox(mbncVec3{lx, stretcherY, 0}, mbncVec3{timberW * 0.85, 0.052, midZ * 2.0}, 0, 0, 0)

		// Optional rustic timber backrest posts.
		if cfg.backrest {
			postTopY := H + 0.42
			postTopZ := -seatDepth*0.5 - 0.09
			frame.AddBeam(mbncVec3{lx, H - plankThick, -topHalfZ}, mbncVec3{lx, postTopY, postTopZ}, timberW*0.85, timberT*0.85)
		}

		// Optional rustic timber armrests on ends.
		if cfg.armrests && isEnd {
			armY := H + 0.21
			frame.AddBeam(mbncVec3{lx, H, topHalfZ - 0.01}, mbncVec3{lx, armY - 0.02, topHalfZ}, timberW*0.75, timberT*0.75)
			frame.AddBeam(mbncVec3{lx, H, -topHalfZ + 0.01}, mbncVec3{lx, armY - 0.02, -topHalfZ - 0.02}, timberW*0.75, timberT*0.75)
			wood.AddBeveledBox(mbncVec3{lx, armY, -0.01}, mbncVec3{timberW * 1.15, 0.038, seatDepth + 0.02}, 0.005)
		}
	}

	// Longitudinal heavy stretcher beam protruding slightly past outer trestles with wedged tenon pegs.
	spanLen := legXs[len(legXs)-1] - legXs[0]
	stretcherLen := spanLen + 0.22
	frame.AddBeveledBox(mbncVec3{0, stretcherY, 0}, mbncVec3{stretcherLen, 0.064, 0.052}, 0.005)

	// Protruding tenon wedges outside each outer trestle.
	for _, sign := range []float64{-1, 1} {
		pegX := sign * (spanLen*0.5 + 0.075)
		frame.AddBox(mbncVec3{pegX, stretcherY, 0}, mbncVec3{0.022, 0.11, 0.022}, 0, 0, sign*0.12)
	}

	// Under-seat longitudinal apron rail.
	frame.AddBox(mbncVec3{0, H - plankThick - 0.038, 0}, mbncVec3{spanLen, 0.048, 0.044}, 0, 0, 0)

	// Optional rustic backrest planks.
	if cfg.backrest {
		backSlats := max(1, min(slats, 4))
		backTilt := 0.20
		backBaseY := H + 0.11
		backBaseZ := -seatDepth*0.5 - 0.025
		backSpan := 0.28
		backGap := 0.018
		backH := (backSpan - backGap*float64(backSlats-1)) / float64(backSlats)
		for i := 0; i < backSlats; i++ {
			s := backH*0.5 + float64(i)*(backH+backGap)
			y := backBaseY + s*math.Cos(backTilt) + rng.Jitter(0.002)
			z := backBaseZ - s*math.Sin(backTilt)
			wood.AddBox(
				mbncVec3{0, y, z},
				mbncVec3{L, backH, 0.034},
				-backTilt, 0, 0,
			)
		}
	}
}

// mbncBuildStone builds a classical/garden carved stone bench with pedestal
// supports, molded bevel slab seat, and carved side volutes.
func mbncBuildStone(wood, frame *mbncBuilder, cfg mbncNormalizedOpts, rng *mbncRNG) {
	L := cfg.length
	H := cfg.seatHeight
	seatDepth := 0.48
	slabThick := 0.085
	bevel := 0.014 + rng.Jitter(0.0015)
	if bevel < 0.008 {
		bevel = 0.008
	}

	// Molded classical stone slab seat (upper wide cornice + stepped lower fillet).
	upperThick := slabThick * 0.68
	lowerThick := slabThick - upperThick
	wood.AddBeveledBox(
		mbncVec3{0, H - upperThick*0.5, 0},
		mbncVec3{L, upperThick, seatDepth},
		bevel,
	)
	wood.AddBeveledBox(
		mbncVec3{0, H - upperThick - lowerThick*0.5, 0},
		mbncVec3{L - 0.045, lowerThick, seatDepth - 0.045},
		bevel*0.6,
	)

	// Classical carved stone pedestals (2 for standard benches, 3 for long >= 2.2m).
	pedXs := mbncSupportPositions(L, 0.24, 2.2)
	pedH := H - slabThick
	plinthH := math.Max(0.045, pedH*0.18)
	capH := math.Max(0.04, pedH*0.15)
	shaftH := math.Max(0.06, pedH-plinthH-capH)

	for idx, px := range pedXs {
		isEnd := idx == 0 || idx == len(pedXs)-1
		jW := rng.Jitter(0.003)

		// Stepped plinth base resting at Y = 0.
		frame.AddBeveledBox(mbncVec3{px, plinthH * 0.5, 0}, mbncVec3{0.18 + jW, plinthH, seatDepth - 0.04}, 0.008)
		frame.AddBeveledBox(mbncVec3{px, plinthH + 0.012, 0}, mbncVec3{0.145 + jW, 0.024, seatDepth - 0.08}, 0.005)

		// Carved pedestal shaft with recessed central panel + front/back scroll ribs.
		shaftCenterY := plinthH + shaftH*0.5
		frame.AddBeveledBox(mbncVec3{px, shaftCenterY, 0}, mbncVec3{0.115 + jW, shaftH, seatDepth - 0.13}, 0.008)

		// Carved front and rear classical volute scrolls on the pedestal flanks.
		for _, zSign := range []float64{-1, 1} {
			volZ := zSign * (seatDepth*0.5 - 0.075)
			// Upper and lower scroll cylinders (volutes).
			frame.AddCylinder(
				mbncVec3{px - 0.065, plinthH + shaftH - 0.035, volZ},
				mbncVec3{px + 0.065, plinthH + shaftH - 0.035, volZ},
				0.036, 0.036, 12,
			)
			frame.AddCylinder(
				mbncVec3{px - 0.06, plinthH + 0.038, volZ + zSign*0.008},
				mbncVec3{px + 0.06, plinthH + 0.038, volZ + zSign*0.008},
				0.032, 0.032, 12,
			)
			// Connecting curved rib between upper and lower scrolls.
			frame.AddBeam(
				mbncVec3{px, plinthH + 0.038, volZ + zSign*0.008},
				mbncVec3{px, plinthH + shaftH - 0.035, volZ},
				0.088, 0.044,
			)
		}

		// Molded capital collar meeting the underside of the slab.
		frame.AddBeveledBox(mbncVec3{px, H - slabThick - capH*0.5, 0}, mbncVec3{0.165 + jW, capH, seatDepth - 0.055}, 0.008)

		// Optional carved raised stone volute armrests at the two ends of the slab.
		if cfg.armrests && isEnd {
			endX := math.Copysign(L*0.5-0.055, px)
			armH := 0.17
			frame.AddBeveledBox(mbncVec3{endX, H + armH*0.5, 0}, mbncVec3{0.095, armH, seatDepth - 0.06}, 0.010)
			// Top scroll bolsters along the armrest ends.
			for _, zSign := range []float64{-1, 1} {
				frame.AddCylinder(
					mbncVec3{endX - 0.052, H + armH - 0.025, zSign * (seatDepth*0.5 - 0.04)},
					mbncVec3{endX + 0.052, H + armH - 0.025, zSign * (seatDepth*0.5 - 0.04)},
					0.038, 0.038, 12,
				)
			}
		}
	}

	// Optional carved stone backrest with classical cap molding.
	if cfg.backrest {
		backH := 0.36
		backThick := 0.075
		backZ := -seatDepth*0.5 + backThick*0.5 + 0.015
		wood.AddBeveledBox(mbncVec3{0, H + backH*0.5, backZ}, mbncVec3{L - 0.06, backH, backThick}, 0.008)
		// Molded cap rail on top of stone backrest.
		frame.AddBeveledBox(mbncVec3{0, H + backH + 0.022, backZ}, mbncVec3{L - 0.02, 0.044, backThick + 0.03}, 0.008)
	}
}

// mbncBuildPicnic builds an outdoor wooden picnic table with tabletop plank
// gaps, integrated dual side benches, and A-frame support legs.
func mbncBuildPicnic(wood, frame *mbncBuilder, cfg mbncNormalizedOpts, rng *mbncRNG) {
	L := cfg.length
	seatH := cfg.seatHeight
	tableH := math.Min(0.95, seatH*1.65)
	tableDepth := 0.74
	benchDepth := 0.28
	benchCenterZ := tableDepth*0.5 + 0.24 // outer side benches on +Z and -Z
	plankThick := 0.038

	// Tabletop planks with clean gaps.
	topPlanks := cfg.slats
	if topPlanks < 2 {
		topPlanks = 2
	}
	topGap := 0.014
	topPlankD := (tableDepth - topGap*float64(topPlanks-1)) / float64(topPlanks)
	if topPlankD < 0.035 {
		topPlankD = 0.035
		topGap = math.Max(0.004, (tableDepth-topPlankD*float64(topPlanks))/math.Max(1, float64(topPlanks-1)))
	}
	for i := 0; i < topPlanks; i++ {
		z := -tableDepth*0.5 + topPlankD*0.5 + float64(i)*(topPlankD+topGap)
		wood.AddBeveledBox(
			mbncVec3{0, tableH - plankThick*0.5 + rng.Jitter(0.0018), z},
			mbncVec3{L + rng.Jitter(0.004), plankThick, topPlankD},
			0.004,
		)
	}

	// Integrated dual side benches (+Z and -Z).
	benchPlanks := 2
	if cfg.slats == 1 {
		benchPlanks = 1
	} else if cfg.slats >= 6 {
		benchPlanks = 3
	}
	bGap := 0.012
	if benchPlanks == 1 {
		bGap = 0
	}
	bPlankD := (benchDepth - bGap*float64(benchPlanks-1)) / float64(benchPlanks)
	for _, zSign := range []float64{-1, 1} {
		baseZ := zSign * benchCenterZ
		for i := 0; i < benchPlanks; i++ {
			z := baseZ - benchDepth*0.5 + bPlankD*0.5 + float64(i)*(bPlankD+bGap)
			wood.AddBeveledBox(
				mbncVec3{0, seatH - plankThick*0.5 + rng.Jitter(0.0018), z},
				mbncVec3{L + rng.Jitter(0.004), plankThick, bPlankD},
				0.004,
			)
		}
	}

	// A-frame support leg assemblies (2 or 3 for long picnic tables).
	legXs := mbncSupportPositions(L, 0.22, 2.2)
	legW := 0.048
	legD := 0.088
	topLegZ := tableDepth*0.5 - 0.14
	footLegZ := benchCenterZ - 0.02
	beamSpanZ := (benchCenterZ + benchDepth*0.5 - 0.02) * 2.0

	for _, lx := range legXs {
		// Splayed A-frame legs from ground up to tabletop cleats.
		frame.AddBeam(mbncVec3{lx, 0.0, footLegZ}, mbncVec3{lx, tableH - plankThick, topLegZ}, legW, legD)
		frame.AddBeam(mbncVec3{lx, 0.0, -footLegZ}, mbncVec3{lx, tableH - plankThick, -topLegZ}, legW, legD)

		// Under-table cross cleat.
		frame.AddBox(mbncVec3{lx, tableH - plankThick - 0.04, 0}, mbncVec3{legW * 1.1, 0.08, tableDepth - 0.08}, 0, 0, 0)

		// Horizontal bench-support cross-beam spanning both side benches.
		frame.AddBox(mbncVec3{lx, seatH - plankThick - 0.042, 0}, mbncVec3{legW * 1.15, 0.084, beamSpanZ}, 0, 0, 0)
	}

	// Longitudinal center spine under the tabletop + diagonal anti-racking braces.
	spanLen := legXs[len(legXs)-1] - legXs[0]
	if spanLen > 0.1 {
		spineY := tableH - plankThick - 0.04
		frame.AddBox(mbncVec3{0, spineY, 0}, mbncVec3{spanLen, 0.056, 0.056}, 0, 0, 0)
		// Diagonal braces from outer A-frame cross-beams up to the center of the tabletop spine.
		for _, lx := range []float64{legXs[0], legXs[len(legXs)-1]} {
			targetX := lx * 0.35
			frame.AddBeam(mbncVec3{lx, seatH - plankThick - 0.042, 0}, mbncVec3{targetX, spineY, 0}, 0.044, 0.044)
		}
	}
}

// mbncBuildModern builds a contemporary minimalist urban bench with a
// cantilevered concrete/metal base and a clean slatted timber deck.
func mbncBuildModern(wood, frame *mbncBuilder, cfg mbncNormalizedOpts, rng *mbncRNG) {
	L := cfg.length
	H := cfg.seatHeight
	seatDepth := 0.48
	slatThick := 0.036
	slats := cfg.slats

	// Recessed shadow-gap cantilevered architectural concrete/metal base.
	baseH := H - slatThick - 0.022 // leaves a clean 22mm steel shadow-gap riser
	if baseH < 0.12 {
		baseH = 0.12
	}
	baseDepth := seatDepth * 0.68
	cantileverInset := math.Min(0.24, L*0.16)
	baseLen := L - cantileverInset*2.0
	if baseLen < 0.30 {
		baseLen = L * 0.72
	}

	// Two architectural cantilevered concrete monoliths (or 3 for long benches) linked by a recessed plinth.
	if L >= 1.2 {
		pedXs := mbncSupportPositions(L, cantileverInset+0.09, 2.4)
		for _, px := range pedXs {
			// Tapered/beveled architectural monolith resting at Y = 0.
			frame.AddBeveledBox(mbncVec3{px, baseH * 0.5, -0.02}, mbncVec3{0.18, baseH, baseDepth}, 0.008)
		}
		// Recessed architectural concrete/steel connecting beam floating with a shadow gap above ground.
		beamSpan := pedXs[len(pedXs)-1] - pedXs[0]
		frame.AddBeveledBox(mbncVec3{0, baseH - 0.065, -0.02}, mbncVec3{beamSpan, 0.11, baseDepth * 0.72}, 0.006)
	} else {
		frame.AddBeveledBox(mbncVec3{0, baseH * 0.5, -0.02}, mbncVec3{baseLen, baseH, baseDepth}, 0.008)
	}

	// Recessed steel mounting rails creating a crisp architectural shadow line under the timber deck.
	railY := H - slatThick - 0.011
	for _, rz := range []float64{-seatDepth * 0.32, seatDepth * 0.32} {
		frame.AddBox(mbncVec3{0, railY, rz}, mbncVec3{L - 0.08, 0.022, 0.032}, 0, 0, 0)
	}

	// Clean slatted timber deck.
	gapZ := 0.012
	if slats == 1 {
		gapZ = 0
	}
	slatD := (seatDepth - gapZ*float64(slats-1)) / float64(slats)
	if slatD < 0.024 {
		slatD = 0.024
		gapZ = math.Max(0.004, (seatDepth-slatD*float64(slats))/math.Max(1, float64(slats-1)))
	}
	for i := 0; i < slats; i++ {
		z := -seatDepth*0.5 + slatD*0.5 + float64(i)*(slatD+gapZ)
		wood.AddBeveledBox(
			mbncVec3{0, H - slatThick*0.5 + rng.Jitter(0.0008), z},
			mbncVec3{L, slatThick, slatD},
			0.004,
		)
	}

	// Optional minimalist angled slatted backrest on flat-bar steel risers.
	if cfg.backrest {
		riserXs := mbncSupportPositions(L, math.Min(0.26, L*0.18), 2.0)
		backTilt := 0.18
		backH := 0.36
		backBaseY := H + 0.05
		backBaseZ := -seatDepth*0.5 + 0.01
		for _, rx := range riserXs {
			topY := backBaseY + backH*math.Cos(backTilt)
			topZ := backBaseZ - backH*math.Sin(backTilt) - 0.018
			frame.AddBeam(mbncVec3{rx, railY, -seatDepth * 0.32}, mbncVec3{rx, backBaseY, backBaseZ - 0.018}, 0.016, 0.048)
			frame.AddBeam(mbncVec3{rx, backBaseY, backBaseZ - 0.018}, mbncVec3{rx, topY, topZ}, 0.016, 0.048)
		}
		backSlats := max(1, min(slats, 5))
		bGap := 0.012
		bSpan := backH - 0.04
		bSlatH := (bSpan - bGap*float64(backSlats-1)) / float64(backSlats)
		if bSlatH < 0.024 {
			bSlatH = 0.024
		}
		for i := 0; i < backSlats; i++ {
			s := bSlatH*0.5 + float64(i)*(bSlatH+bGap)
			y := backBaseY + s*math.Cos(backTilt)
			z := backBaseZ - s*math.Sin(backTilt)
			wood.AddBox(mbncVec3{0, y, z}, mbncVec3{L, bSlatH, 0.028}, -backTilt, 0, 0)
		}
	}

	// Optional minimalist flat-bar steel loop armrests.
	if cfg.armrests {
		armH := H + 0.19
		barW := 0.014
		barD := 0.048
		for _, sign := range []float64{-1, 1} {
			ax := sign * (L*0.5 - 0.06)
			frame.AddBox(mbncVec3{ax, armH, 0}, mbncVec3{barW, 0.016, seatDepth - 0.06}, 0, 0, 0)
			frame.AddBox(mbncVec3{ax, H + (armH-H)*0.5, seatDepth*0.5 - 0.04}, mbncVec3{barW, armH - H, barD * 0.5}, 0, 0, 0)
			frame.AddBox(mbncVec3{ax, H + (armH-H)*0.5, -seatDepth*0.5 + 0.04}, mbncVec3{barW, armH - H, barD * 0.5}, 0, 0, 0)
		}
	}
}

// mbncSupportPositions returns symmetrical X coordinates for 2 or 3 support legs/pedestals.
func mbncSupportPositions(length, inset, threeThreshold float64) []float64 {
	half := length*0.5 - inset
	if half < 0.12 {
		half = length * 0.35
	}
	if length >= threeThreshold {
		return []float64{-half, 0, half}
	}
	return []float64{-half, half}
}

// -----------------------------------------------------------------------------
// Pure-Go mesh builder primitives with guaranteed outward unit normals & UVs
// -----------------------------------------------------------------------------

type mbncVec3 struct {
	x, y, z float64
}

func (a mbncVec3) Add(b mbncVec3) mbncVec3 { return mbncVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a mbncVec3) Sub(b mbncVec3) mbncVec3 { return mbncVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a mbncVec3) Scale(s float64) mbncVec3 {
	return mbncVec3{a.x * s, a.y * s, a.z * s}
}

func (a mbncVec3) Dot(b mbncVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mbncVec3) Cross(b mbncVec3) mbncVec3 {
	return mbncVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mbncVec3) Len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func (a mbncVec3) Norm() mbncVec3 {
	l := a.Len()
	if l <= 1e-12 {
		return mbncVec3{0, 1, 0}
	}
	return mbncVec3{a.x / l, a.y / l, a.z / l}
}

type mbncBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbncBuilder) AddVertex(p, n mbncVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	nn := n.Norm()
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

// addQuad emits two CCW triangles with guaranteed outward winding matching desiredN.
func (b *mbncBuilder) AddQuad(p0, p1, p2, p3, desiredN mbncVec3, uv0, uv1, uv2, uv3 [2]float64) {
	n := desiredN.Norm()
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	if e1.Cross(e2).Dot(n) < 0 {
		// Flip winding to guarantee CCW outward order.
		p1, p3 = p3, p1
		uv1, uv3 = uv3, uv1
	}
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	i3 := b.AddVertex(p3, n, uv3[0], uv3[1])
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mbncBuilder) AddTri(p0, p1, p2, desiredN mbncVec3, uv0, uv1, uv2 [2]float64) {
	n := desiredN.Norm()
	if p1.Sub(p0).Cross(p2.Sub(p0)).Dot(n) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.indices = append(b.indices, i0, i1, i2)
}

func mbncRotateEuler(v mbncVec3, rx, ry, rz float64) mbncVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mbncVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mbncVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mbncVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

// addBox adds an oriented rectangular box with flat outward normals and meter-scaled UVs.
func (b *mbncBuilder) AddBox(center, size mbncVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(x, y, z float64) mbncVec3 {
		return center.Add(mbncRotateEuler(mbncVec3{x, y, z}, rx, ry, rz))
	}
	nf := func(x, y, z float64) mbncVec3 {
		return mbncRotateEuler(mbncVec3{x, y, z}, rx, ry, rz).Norm()
	}

	// +X face
	b.AddQuad(
		xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz),
		nf(1, 0, 0),
		[2]float64{0, 0}, [2]float64{size.z, 0}, [2]float64{size.z, size.y}, [2]float64{0, size.y},
	)
	// -X face
	b.AddQuad(
		xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz),
		nf(-1, 0, 0),
		[2]float64{0, 0}, [2]float64{size.z, 0}, [2]float64{size.z, size.y}, [2]float64{0, size.y},
	)
	// +Y face
	b.AddQuad(
		xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz),
		nf(0, 1, 0),
		[2]float64{0, 0}, [2]float64{size.x, 0}, [2]float64{size.x, size.z}, [2]float64{0, size.z},
	)
	// -Y face
	b.AddQuad(
		xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz),
		nf(0, -1, 0),
		[2]float64{0, 0}, [2]float64{size.x, 0}, [2]float64{size.x, size.z}, [2]float64{0, size.z},
	)
	// +Z face
	b.AddQuad(
		xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz),
		nf(0, 0, 1),
		[2]float64{0, 0}, [2]float64{size.x, 0}, [2]float64{size.x, size.y}, [2]float64{0, size.y},
	)
	// -Z face
	b.AddQuad(
		xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz),
		nf(0, 0, -1),
		[2]float64{0, 0}, [2]float64{size.x, 0}, [2]float64{size.x, size.y}, [2]float64{0, size.y},
	)
}

// addBeveledBox adds an axis-aligned box with chamfered top and bottom horizontal edges.
func (b *mbncBuilder) AddBeveledBox(center, size mbncVec3, bevel float64) {
	maxB := math.Min(size.x, math.Min(size.y, size.z)) * 0.35
	if bevel <= 1e-5 || maxB <= 1e-5 {
		b.AddBox(center, size, 0, 0, 0)
		return
	}
	if bevel > maxB {
		bevel = maxB
	}

	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel

	// 4 vertical rings: bottom inner (-hy), lower outer (-iy), upper outer (+iy), top inner (+hy).
	ring := func(rx, y, rz float64) [4]mbncVec3 {
		return [4]mbncVec3{
			center.Add(mbncVec3{-rx, y, rz}),
			center.Add(mbncVec3{rx, y, rz}),
			center.Add(mbncVec3{rx, y, -rz}),
			center.Add(mbncVec3{-rx, y, -rz}),
		}
	}
	r0 := ring(ix, -hy, iz)
	r1 := ring(hx, -iy, hz)
	r2 := ring(hx, iy, hz)
	r3 := ring(ix, hy, iz)

	// Bottom cap (-Y) and Top cap (+Y).
	b.AddQuad(r0[0], r0[3], r0[2], r0[1], mbncVec3{0, -1, 0},
		[2]float64{0, 0}, [2]float64{0, iz * 2}, [2]float64{ix * 2, iz * 2}, [2]float64{ix * 2, 0})
	b.AddQuad(r3[0], r3[1], r3[2], r3[3], mbncVec3{0, 1, 0},
		[2]float64{0, 0}, [2]float64{ix * 2, 0}, [2]float64{ix * 2, iz * 2}, [2]float64{0, iz * 2})

	sideNormals := [4]mbncVec3{
		{0, 0, 1},
		{1, 0, 0},
		{0, 0, -1},
		{-1, 0, 0},
	}
	diag := 0.7071067811865475
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		sn := sideNormals[i]
		nBot := mbncVec3{sn.x * diag, -diag, sn.z * diag}
		nTop := mbncVec3{sn.x * diag, diag, sn.z * diag}
		edgeLen := r1[j].Sub(r1[i]).Len()

		// Lower bevel strip.
		b.AddQuad(r0[i], r0[j], r1[j], r1[i], nBot,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
		// Vertical side strip.
		b.AddQuad(r1[i], r1[j], r2[j], r2[i], sn,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, iy * 2}, [2]float64{0, iy * 2})
		// Upper bevel strip.
		b.AddQuad(r2[i], r2[j], r3[j], r3[i], nTop,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
	}
}

// addBeam adds a rectangular structural beam spanning from p0 to p1 with cross-section (width, thickness).
func (b *mbncBuilder) AddBeam(p0, p1 mbncVec3, width, thickness float64) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := mbncVec3{1, 0, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = mbncVec3{0, 1, 0}
	}
	wAxis := uAxis.Cross(ref).Norm()
	vAxis := wAxis.Cross(uAxis).Norm()

	hw := width * 0.5
	ht := thickness * 0.5
	pt := func(base mbncVec3, s, t float64) mbncVec3 {
		return base.Add(vAxis.Scale(s)).Add(wAxis.Scale(t))
	}

	// 4 corners at p0 and p1.
	a0, a1, a2, a3 := pt(p0, -hw, -ht), pt(p0, hw, -ht), pt(p0, hw, ht), pt(p0, -hw, ht)
	b0, b1, b2, b3 := pt(p1, -hw, -ht), pt(p1, hw, -ht), pt(p1, hw, ht), pt(p1, -hw, ht)

	// 4 side faces.
	b.AddQuad(a0, a1, b1, b0, wAxis.Scale(-1), [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, length}, [2]float64{0, length})
	b.AddQuad(a1, a2, b2, b1, vAxis, [2]float64{0, 0}, [2]float64{thickness, 0}, [2]float64{thickness, length}, [2]float64{0, length})
	b.AddQuad(a2, a3, b3, b2, wAxis, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, length}, [2]float64{0, length})
	b.AddQuad(a3, a0, b0, b3, vAxis.Scale(-1), [2]float64{0, 0}, [2]float64{thickness, 0}, [2]float64{thickness, length}, [2]float64{0, length})

	// End caps.
	b.AddQuad(a0, a3, a2, a1, uAxis.Scale(-1), [2]float64{0, 0}, [2]float64{0, thickness}, [2]float64{width, thickness}, [2]float64{width, 0})
	b.AddQuad(b0, b1, b2, b3, uAxis, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, thickness}, [2]float64{0, thickness})
}

// addCylinder adds a capped tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (b *mbncBuilder) AddCylinder(p0, p1 mbncVec3, r0, r1 float64, segs int) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 || segs < 3 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := mbncVec3{0, 1, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = mbncVec3{1, 0, 0}
	}
	vAxis := ref.Cross(uAxis).Norm()
	wAxis := uAxis.Cross(vAxis).Norm()

	ring0 := make([]mbncVec3, segs)
	ring1 := make([]mbncVec3, segs)
	radials := make([]mbncVec3, segs)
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
		b.AddTri(p0, ring0[j], ring0[i], uAxis.Scale(-1), [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		b.AddTri(p1, ring1[i], ring1[j], uAxis, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & utility helpers (mbnc-prefixed)
// -----------------------------------------------------------------------------

type mbncRNG struct {
	state uint64
}

func mbncNewRNG(seed int64) *mbncRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbncRNG{state: s}
}

func (r *mbncRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbncRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mbncRNG) Jitter(amplitude float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amplitude
}

func mbncIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbncCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbncCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbncCleanZero(v[0]), mbncCleanZero(v[1]), mbncCleanZero(v[2])}
}

func mbncParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbncSRGBToLinear(float64(r) / 255.0),
		mbncSRGBToLinear(float64(g) / 255.0),
		mbncSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbncSRGBToLinear(c float64) float64 {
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

func mbncWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbench-*.tmp")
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
