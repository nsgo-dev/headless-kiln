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
	mbrdDefaultStyle          = "cottage"
	mbrdDefaultSeed           = int64(1)
	mbrdDefaultHeightPost     = 1.5
	mbrdDefaultHeightNoPost   = 0.36
	mbrdDefaultHeightDovecote = 2.2
	mbrdDefaultHeightBirdbath = 0.9

	mbrdMinHeight = 0.15
	mbrdMaxHeight = 10.0
)

// MeshBirdhouseOptions configures BuildMeshBirdhouse and WriteMeshBirdhouseGLB.
type MeshBirdhouseOptions struct {
	Style     string
	Height    float64
	Post      *bool
	BodyColor string
	RoofColor string
	PostColor string
	Seed      int64
}

// DefaultMeshBirdhouseOptions returns the default procedural birdhouse prop generator options.
func DefaultMeshBirdhouseOptions() MeshBirdhouseOptions {
	post := true
	return MeshBirdhouseOptions{
		Style:  mbrdDefaultStyle,
		Height: 0,
		Post:   &post,
		Seed:   mbrdDefaultSeed,
	}
}

// MeshBirdhouseReport summarizes a BuildMeshBirdhouse or WriteMeshBirdhouseGLB run.
type MeshBirdhouseReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Post      bool       `json:"post"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbrdNormalizedOpts struct {
	style     string
	height    float64
	post      bool
	bodyColor [3]float64
	roofColor [3]float64
	postColor [3]float64
	seed      int64
}

type mbrdStyleSpec struct {
	supportsPost    bool
	defaultBodyHex  string
	defaultRoofHex  string
	defaultPostHex  string
	accentHex       string
	bodyMatName     string
	roofMatName     string
	postMatName     string
	accentMatName   string
	bodyRoughness   float32
	bodyMetallic    float32
	roofRoughness   float32
	roofMetallic    float32
	postRoughness   float32
	postMetallic    float32
	accentRoughness float32
	accentMetallic  float32
}

func mbrdStyleDefaults(style string) (mbrdStyleSpec, bool) {
	switch style {
	case "cottage":
		return mbrdStyleSpec{
			supportsPost:    true,
			defaultBodyHex:  "#e8dfd1",
			defaultRoofHex:  "#6c412d",
			defaultPostHex:  "#8a5e38",
			accentHex:       "#14110f",
			bodyMatName:     "birdhouse_body",
			roofMatName:     "birdhouse_roof",
			postMatName:     "birdhouse_post",
			accentMatName:   "birdhouse_recess",
			bodyRoughness:   0.68,
			bodyMetallic:    0.0,
			roofRoughness:   0.82,
			roofMetallic:    0.0,
			postRoughness:   0.80,
			postMetallic:    0.0,
			accentRoughness: 0.96,
			accentMetallic:  0.0,
		}, true
	case "dovecote":
		return mbrdStyleSpec{
			supportsPost:    false,
			defaultBodyHex:  "#dcd4c4",
			defaultRoofHex:  "#4c5661",
			defaultPostHex:  "#7a5536",
			accentHex:       "#121010",
			bodyMatName:     "dovecote_body",
			roofMatName:     "dovecote_roof",
			postMatName:     "dovecote_pillar",
			accentMatName:   "dovecote_recess",
			bodyRoughness:   0.78,
			bodyMetallic:    0.0,
			roofRoughness:   0.76,
			roofMetallic:    0.04,
			postRoughness:   0.82,
			postMetallic:    0.0,
			accentRoughness: 0.96,
			accentMetallic:  0.0,
		}, true
	case "feeder":
		return mbrdStyleSpec{
			supportsPost:    true,
			defaultBodyHex:  "#b5834b",
			defaultRoofHex:  "#4e6946",
			defaultPostHex:  "#7c5230",
			accentHex:       "#c99b44",
			bodyMatName:     "feeder_body",
			roofMatName:     "feeder_roof",
			postMatName:     "feeder_post",
			accentMatName:   "feeder_seeds",
			bodyRoughness:   0.74,
			bodyMetallic:    0.0,
			roofRoughness:   0.80,
			roofMetallic:    0.0,
			postRoughness:   0.82,
			postMetallic:    0.0,
			accentRoughness: 0.90,
			accentMetallic:  0.0,
		}, true
	case "birdbath":
		return mbrdStyleSpec{
			supportsPost:    false,
			defaultBodyHex:  "#c8c3b8",
			defaultRoofHex:  "#b3ada0",
			defaultPostHex:  "#bab4a7",
			accentHex:       "#4b8fa8",
			bodyMatName:     "birdbath_basin",
			roofMatName:     "birdbath_trim",
			postMatName:     "birdbath_pedestal",
			accentMatName:   "birdbath_water",
			bodyRoughness:   0.86,
			bodyMetallic:    0.0,
			roofRoughness:   0.88,
			roofMetallic:    0.0,
			postRoughness:   0.88,
			postMetallic:    0.0,
			accentRoughness: 0.08,
			accentMetallic:  0.05,
		}, true
	case "gourd":
		return mbrdStyleSpec{
			supportsPost:    true,
			defaultBodyHex:  "#c79858",
			defaultRoofHex:  "#596b3b",
			defaultPostHex:  "#6e4b2c",
			accentHex:       "#17120d",
			bodyMatName:     "gourd_body",
			roofMatName:     "gourd_cap",
			postMatName:     "gourd_post",
			accentMatName:   "gourd_recess",
			bodyRoughness:   0.72,
			bodyMetallic:    0.0,
			roofRoughness:   0.85,
			roofMetallic:    0.0,
			postRoughness:   0.86,
			postMetallic:    0.0,
			accentRoughness: 0.96,
			accentMetallic:  0.0,
		}, true
	default:
		return mbrdStyleSpec{}, false
	}
}

func mbrdDefaultHeightFor(style string, post bool) float64 {
	switch style {
	case "dovecote":
		return mbrdDefaultHeightDovecote
	case "birdbath":
		return mbrdDefaultHeightBirdbath
	default:
		if post {
			return mbrdDefaultHeightPost
		}
		return mbrdDefaultHeightNoPost
	}
}

func mbrdNormalizeOptions(opts MeshBirdhouseOptions) (mbrdNormalizedOpts, mbrdStyleSpec, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbrdDefaultStyle
	}
	spec, ok := mbrdStyleDefaults(style)
	if !ok {
		return mbrdNormalizedOpts{}, mbrdStyleSpec{}, fmt.Errorf("gen mesh birdhouse: unsupported style %q (want cottage, dovecote, feeder, birdbath, or gourd)", opts.Style)
	}

	post := true
	if opts.Post != nil {
		post = *opts.Post
	}
	effectivePost := spec.supportsPost && post

	if !mbrdIsFinite(opts.Height) || opts.Height < 0 || (opts.Height > 0 && (opts.Height < mbrdMinHeight || opts.Height > mbrdMaxHeight)) {
		return mbrdNormalizedOpts{}, mbrdStyleSpec{}, fmt.Errorf("gen mesh birdhouse: height must be 0 or in [%.2f, %.2f], got %v", mbrdMinHeight, mbrdMaxHeight, opts.Height)
	}
	height := opts.Height
	if height == 0 {
		height = mbrdDefaultHeightFor(style, effectivePost)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = spec.defaultBodyHex
	}
	bodyColor, err := mbrdParseHexRGBLinear(bodyHex)
	if err != nil {
		return mbrdNormalizedOpts{}, mbrdStyleSpec{}, diag.Usagef("-body-color: %v", err)
	}

	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = spec.defaultRoofHex
	}
	roofColor, err := mbrdParseHexRGBLinear(roofHex)
	if err != nil {
		return mbrdNormalizedOpts{}, mbrdStyleSpec{}, diag.Usagef("-roof-color: %v", err)
	}

	postHex := strings.TrimSpace(opts.PostColor)
	if postHex == "" {
		postHex = spec.defaultPostHex
	}
	postColor, err := mbrdParseHexRGBLinear(postHex)
	if err != nil {
		return mbrdNormalizedOpts{}, mbrdStyleSpec{}, diag.Usagef("-post-color: %v", err)
	}

	return mbrdNormalizedOpts{
		style:     style,
		height:    height,
		post:      effectivePost,
		bodyColor: bodyColor,
		roofColor: roofColor,
		postColor: postColor,
		seed:      opts.Seed,
	}, spec, nil
}

// BuildMeshBirdhouse constructs a deterministic procedural garden birdhouse, dovecote,
// feeder, stone birdbath, or rustic gourd nestbox scene model grounded at Y = 0
// with outward unit normals, UVs, and multi-material PBR assignment.
func BuildMeshBirdhouse(opts MeshBirdhouseOptions) (*scenemodel.Built, MeshBirdhouseReport, error) {
	cfg, spec, err := mbrdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBirdhouseReport{}, err
	}

	rng := mbrdNewRNG(cfg.seed)
	body := &mbrdBuilder{}
	roof := &mbrdBuilder{}
	post := &mbrdBuilder{}
	accent := &mbrdBuilder{}

	switch cfg.style {
	case "cottage":
		mbrdBuildCottage(body, roof, post, accent, cfg, rng)
	case "dovecote":
		mbrdBuildDovecote(body, roof, post, accent, cfg, rng)
	case "feeder":
		mbrdBuildFeeder(body, roof, post, accent, cfg, rng)
	case "birdbath":
		mbrdBuildBirdbath(body, roof, post, accent, cfg, rng)
	case "gourd":
		mbrdBuildGourd(body, roof, post, accent, cfg, rng)
	}

	allBuilders := []*mbrdBuilder{body, roof, post, accent}

	// Ground all geometry strictly at Y = 0 and uniformly scale to match cfg.height.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range allBuilders {
		for _, p := range b.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && !math.IsInf(maxY, 0) && maxY > minY {
		scale := cfg.height / (maxY - minY)
		for _, b := range allBuilders {
			for i := range b.positions {
				p := b.positions[i]
				nx := float64(p.X) * scale
				ny := (float64(p.Y) - minY) * scale
				nz := float64(p.Z) * scale
				if math.Abs(ny) < 1e-6 {
					ny = 0
				}
				b.positions[i] = math3d.Vec3{
					X: float32(nx),
					Y: float32(ny),
					Z: float32(nz),
				}
			}
		}
	}

	accentColor, err := mbrdParseHexRGBLinear(spec.accentHex)
	if err != nil {
		return nil, MeshBirdhouseReport{}, fmt.Errorf("gen mesh birdhouse: accent color: %w", err)
	}

	type mbrdSlot struct {
		name      string
		builder   *mbrdBuilder
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []mbrdSlot{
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
			name:      spec.postMatName,
			builder:   post,
			color:     cfg.postColor,
			roughness: spec.postRoughness,
			metallic:  spec.postMetallic,
		},
		{
			name:      spec.accentMatName,
			builder:   accent,
			color:     accentColor,
			roughness: spec.accentRoughness,
			metallic:  spec.accentMetallic,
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
			Name:        sl.name,
			DoubleSided: sl.name == "birdbath_pedestal",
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
			Indices:   authorwinding.FaceOutward(sl.builder.positions, sl.builder.normals, sl.builder.indices),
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
		return nil, MeshBirdhouseReport{}, errors.New("gen mesh birdhouse: generated empty mesh")
	}

	nodeName := "birdhouse_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBirdhouseReport{}, fmt.Errorf("gen mesh birdhouse: build scene graph: %w", err)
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

	rep := MeshBirdhouseReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Post:      cfg.post,
		Seed:      cfg.seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mbrdCleanVec3(bMin),
		BoundsMax: mbrdCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBirdhouseGLB generates a birdhouse prop GLB and writes it atomically to outPath.
func WriteMeshBirdhouseGLB(outPath string, opts MeshBirdhouseOptions) (MeshBirdhouseReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBirdhouseReport{}, errors.New("gen mesh birdhouse: output path is required")
	}

	built, rep, err := BuildMeshBirdhouse(opts)
	if err != nil {
		return MeshBirdhouseReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBirdhouseReport{}, fmt.Errorf("gen mesh birdhouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBirdhouseReport{}, fmt.Errorf("gen mesh birdhouse: create output directory: %w", err)
	}
	if err := mbrdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBirdhouseReport{}, fmt.Errorf("gen mesh birdhouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Cottage (classic painted wooden gable-roof garden birdhouse)
// -----------------------------------------------------------------------------

func mbrdBuildCottage(body, roof, post, accent *mbrdBuilder, cfg mbrdNormalizedOpts, rng *mbrdRNG) {
	baseY := 0.0
	if cfg.post {
		postH := 1.12 + rng.Jitter(0.02)
		mbrdAddGardenPost(post, postH, 0.044, 0.14)
		baseY = postH
	}

	// Cabin dimensions in canonical meters.
	w := 0.21 + rng.Jitter(0.008)
	d := 0.23 + rng.Jitter(0.008)
	wallH := 0.20 + rng.Jitter(0.006)
	gableH := 0.125 + rng.Jitter(0.005)
	floorH := 0.022

	// Floor platform with overhang.
	body.AddBeveledBox(mbrdVec3{0, baseY + floorH*0.5, 0.015}, w+0.05, floorH, d+0.07, 0.004)

	// Main cabin walls + gable prism.
	wallBaseY := baseY + floorH
	body.AddBox(mbrdVec3{0, wallBaseY + wallH*0.5, 0}, w, wallH, d)
	body.addGablePrism(mbrdVec3{0, wallBaseY + wallH, 0}, w, gableH, d)

	// Subtle corner vertical trim strips on all four corners.
	trimW := 0.014
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			body.AddBox(
				mbrdVec3{sx * (w*0.5 + 0.001), wallBaseY + wallH*0.5, sz * (d*0.5 + 0.001)},
				trimW, wallH, trimW,
			)
		}
	}

	// Circular entry hole on the front (+Z) face: dark recess disc + wooden collar ring.
	holeR := 0.028 + rng.Jitter(0.0015)
	holeY := wallBaseY + wallH*0.58
	frontZ := d * 0.5
	mbrdAddEntryHole(body, accent, mbrdVec3{0, holeY, frontZ}, mbrdVec3{0, 0, 1}, holeR, 0.010, 16)

	// Protruding wooden dowel perch below entry hole.
	perchY := holeY - holeR - 0.028
	perchLen := 0.068 + rng.Jitter(0.004)
	perchR := 0.0075
	post.AddCylinder(
		mbrdVec3{0, perchY, frontZ - 0.006},
		mbrdVec3{0, perchY, frontZ + perchLen},
		perchR, perchR*0.92, 12,
	)
	// Small rounded collar where perch meets wall.
	post.AddCylinder(
		mbrdVec3{0, perchY, frontZ - 0.002},
		mbrdVec3{0, perchY, frontZ + 0.008},
		perchR*1.45, perchR*1.2, 12,
	)

	// Overhanging pitched gable roof with shingle courses and ridge cap.
	roofDepth := d + 0.10
	roofOverhangX := 0.052
	roofThick := 0.018
	roofRise := gableH
	halfSpanX := w*0.5 + roofOverhangX
	slopeLen := math.Hypot(halfSpanX, roofRise)
	slopeAngle := math.Atan2(roofRise, halfSpanX)
	apexY := wallBaseY + wallH + gableH + 0.008

	for _, side := range []float64{-1, 1} {
		// Main roof plank.
		midX := side * halfSpanX * 0.5
		midY := apexY - roofRise*0.5
		roof.addRotatedBoxZ(
			mbrdVec3{midX, midY, 0.008},
			slopeLen, roofThick, roofDepth,
			-side*slopeAngle,
		)

		// Layered shingle courses along each slope.
		courses := 4
		for c := 0; c < courses; c++ {
			t := (float64(c) + 0.5) / float64(courses)
			cx := side * halfSpanX * t
			cy := apexY - roofRise*t + roofThick*0.55
			shingleLen := (slopeLen / float64(courses)) * 0.92
			roof.addRotatedBoxZ(
				mbrdVec3{cx, cy, 0.008},
				shingleLen, 0.008, roofDepth+0.004,
				-side*(slopeAngle-0.04),
			)
		}
	}

	// Ridge cap beam along apex.
	roof.AddBeveledBox(mbrdVec3{0, apexY + 0.010, 0.008}, 0.032, 0.022, roofDepth+0.012, 0.004)
}

// -----------------------------------------------------------------------------
// Style 2: Dovecote (ornate octagonal medieval pigeon tower on turned pillar)
// -----------------------------------------------------------------------------

func mbrdBuildDovecote(body, roof, post, accent *mbrdBuilder, cfg mbrdNormalizedOpts, rng *mbrdRNG) {
	// Turned pillar + octagonal plinth base (canonical height ~2.2m).
	plinthH := 0.14
	post.addOctagonalPrism(mbrdVec3{0, plinthH * 0.5, 0}, 0.22, 0.20, plinthH)
	post.addOctagonalPrism(mbrdVec3{0, plinthH + 0.035, 0}, 0.16, 0.14, 0.07)

	// Lathe-turned wooden/stone supporting pillar.
	pillarStart := plinthH + 0.07
	pillarEnd := 1.24 + rng.Jitter(0.02)
	pillarProfile := [][2]float64{
		{0.115, pillarStart},
		{0.105, pillarStart + 0.06},
		{0.088, pillarStart + 0.12},
		{0.098, pillarStart + 0.17},
		{0.080, pillarStart + 0.24},
		{0.074, (pillarStart + pillarEnd) * 0.52},
		{0.068, pillarEnd - 0.18},
		{0.084, pillarEnd - 0.11},
		{0.072, pillarEnd - 0.06},
		{0.115, pillarEnd},
	}
	post.AddLathe(pillarProfile, 16, true, true)

	// Four diagonal support corbels under the octagonal platform.
	platformY := pillarEnd
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mbrdVec3{ca * 0.065, platformY - 0.22, sa * 0.065}
		p1 := mbrdVec3{ca * 0.26, platformY - 0.01, sa * 0.26}
		post.AddBeam(p0, p1, 0.038, 0.038)
	}

	// Octagonal gallery platform.
	platH := 0.048
	body.addOctagonalPrism(mbrdVec3{0, platformY + platH*0.5, 0}, 0.34, 0.35, platH)

	// Octagonal two-tier dovecote house body.
	houseBaseY := platformY + platH
	houseH := 0.52 + rng.Jitter(0.015)
	houseR := 0.27
	body.addOctagonalPrism(mbrdVec3{0, houseBaseY + houseH*0.5, 0}, houseR, houseR*1.02, houseH)

	// Mid-tier decorative cornice band and upper eaves cornice.
	midBandY := houseBaseY + houseH*0.50
	roof.addOctagonalPrism(mbrdVec3{0, midBandY, 0}, houseR+0.022, houseR+0.022, 0.024)
	roof.addOctagonalPrism(mbrdVec3{0, houseBaseY + houseH - 0.012, 0}, houseR+0.032, houseR+0.036, 0.032)

	// Pigeon entry holes and landing ledges around the 8 faces (two tiers, staggered).
	apotheme := houseR * math.Cos(math.Pi/8.0)
	for tier := 0; tier < 2; tier++ {
		holeY := houseBaseY + houseH*(0.26+float64(tier)*0.48)
		for f := 0; f < 8; f++ {
			if (f+tier)%2 != 0 {
				continue
			}
			ang := (float64(f) + 0.5) * math.Pi / 4.0
			dir := mbrdVec3{math.Cos(ang), 0, math.Sin(ang)}
			facePos := dir.Scale(apotheme + 0.002)
			facePos.y = holeY

			mbrdAddEntryHole(body, accent, facePos, dir, 0.032, 0.010, 12)

			// Tiny protruding landing ledge beneath each pigeon hole.
			ledgePos := dir.Scale(apotheme + 0.026)
			ledgePos.y = holeY - 0.038
			post.AddOrientedBox(ledgePos, dir, 0.095, 0.016, 0.052)
		}
	}

	// Conical 8-sided shingled roof with tiered shingle rings.
	roofBaseY := houseBaseY + houseH + 0.004
	roofH := 0.36 + rng.Jitter(0.015)
	eavesR := houseR + 0.115
	roof.addOctagonalPrism(mbrdVec3{0, roofBaseY + roofH*0.5, 0}, eavesR, 0.018, roofH)

	// Layered shingle step rings.
	tiers := 4
	for t := 0; t < tiers; t++ {
		frac := float64(t) / float64(tiers)
		rBot := eavesR*(1.0-frac) + 0.024
		rTop := eavesR*(1.0-frac-0.20) + 0.018
		if rTop < 0.02 {
			rTop = 0.02
		}
		hStep := roofH / float64(tiers) * 0.52
		yCenter := roofBaseY + roofH*frac + hStep*0.5
		roof.addOctagonalPrism(mbrdVec3{0, yCenter, 0}, rBot, rTop, hStep)
	}

	// Turned wooden/slate finial spire at apex.
	finialBase := roofBaseY + roofH - 0.01
	finialProfile := [][2]float64{
		{0.044, finialBase},
		{0.028, finialBase + 0.03},
		{0.036, finialBase + 0.06},
		{0.018, finialBase + 0.09},
		{0.004, finialBase + 0.16},
	}
	roof.AddLathe(finialProfile, 12, true, true)
}

// -----------------------------------------------------------------------------
// Style 3: Feeder (wooden gazebo-style seed tray feeder with pitched roof)
// -----------------------------------------------------------------------------

func mbrdBuildFeeder(body, roof, post, accent *mbrdBuilder, cfg mbrdNormalizedOpts, rng *mbrdRNG) {
	baseY := 0.0
	if cfg.post {
		postH := 1.14 + rng.Jitter(0.02)
		mbrdAddGardenPost(post, postH, 0.042, 0.15)
		baseY = postH
	}

	trayW := 0.28 + rng.Jitter(0.01)
	trayD := 0.28 + rng.Jitter(0.01)
	trayFloorH := 0.020
	railH := 0.036
	railT := 0.016

	// Seed tray floor.
	body.AddBeveledBox(mbrdVec3{0, baseY + trayFloorH*0.5, 0}, trayW, trayFloorH, trayD, 0.004)

	// Four raised seed-retention tray rails around perimeter.
	railY := baseY + trayFloorH + railH*0.5
	body.AddBox(mbrdVec3{0, railY, trayD*0.5 - railT*0.5}, trayW, railH, railT)
	body.AddBox(mbrdVec3{0, railY, -trayD*0.5 + railT*0.5}, trayW, railH, railT)
	body.AddBox(mbrdVec3{trayW*0.5 - railT*0.5, railY, 0}, railT, railH, trayD-railT*2)
	body.AddBox(mbrdVec3{-trayW*0.5 + railT*0.5, railY, 0}, railT, railH, trayD-railT*2)

	// Mounded birdseed pile inside the tray (accent material).
	seedBaseY := baseY + trayFloorH
	seedR := math.Min(trayW, trayD)*0.5 - railT - 0.006
	seedPeak := 0.044 + rng.Jitter(0.004)
	mbrdAddSeedMound(accent, mbrdVec3{0, seedBaseY, 0}, seedR, seedPeak, rng)

	// Four corner gazebo posts rising from tray corners to roof eaves.
	postBotY := baseY + trayFloorH
	postTopY := postBotY + 0.21 + rng.Jitter(0.008)
	postOffsetX := trayW*0.5 - 0.022
	postOffsetZ := trayD*0.5 - 0.022
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * postOffsetX
			cz := sz * postOffsetZ
			post.AddBox(mbrdVec3{cx, (postBotY + postTopY) * 0.5, cz}, 0.020, postTopY-postBotY, 0.020)
			// Small decorative capital block at top of each post.
			body.AddBox(mbrdVec3{cx, postTopY - 0.008, cz}, 0.028, 0.016, 0.028)
		}
	}

	// Eaves frame tying the 4 posts together.
	eaveFrameY := postTopY + 0.008
	body.AddBox(mbrdVec3{0, eaveFrameY, postOffsetZ}, trayW-0.01, 0.018, 0.018)
	body.AddBox(mbrdVec3{0, eaveFrameY, -postOffsetZ}, trayW-0.01, 0.018, 0.018)
	body.AddBox(mbrdVec3{postOffsetX, eaveFrameY, 0}, 0.018, 0.018, trayD-0.01)
	body.AddBox(mbrdVec3{-postOffsetX, eaveFrameY, 0}, 0.018, 0.018, trayD-0.01)

	// Pitched 4-sided pyramid/hip gazebo roof with shingled tiers.
	roofBaseY := eaveFrameY + 0.008
	roofH := 0.145 + rng.Jitter(0.006)
	eaveW := trayW + 0.12
	eaveD := trayD + 0.12
	roof.AddPyramidRoof(mbrdVec3{0, roofBaseY, 0}, eaveW, eaveD, roofH, 0.018)

	// Tiered shingle step bands on the gazebo roof.
	for step := 1; step <= 2; step++ {
		f := float64(step) / 3.0
		sw := eaveW*(1.0-f) + 0.02
		sd := eaveD*(1.0-f) + 0.02
		roof.AddPyramidRoof(mbrdVec3{0, roofBaseY + roofH*f, 0}, sw, sd, roofH*0.30, 0.010)
	}

	// Top finial cap (and hanging eye ring if unmounted).
	apexY := roofBaseY + roofH + 0.012
	roof.AddCylinder(mbrdVec3{0, apexY - 0.01, 0}, mbrdVec3{0, apexY + 0.028, 0}, 0.024, 0.008, 12)
	if !cfg.post {
		post.addTorusLoop(mbrdVec3{0, apexY + 0.044, 0}, 0.020, 0.0045, 16, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 4: Birdbath (carved stone pedestal with fluted column, scalloped basin, water)
// -----------------------------------------------------------------------------

func mbrdBuildBirdbath(body, roof, post, accent *mbrdBuilder, cfg mbrdNormalizedOpts, rng *mbrdRNG) {
	// Carved stone base plinth (canonical height ~0.9m).
	baseProfile := [][2]float64{
		{0.23, 0.00},
		{0.23, 0.045},
		{0.20, 0.065},
		{0.185, 0.095},
		{0.145, 0.13},
		{0.115, 0.165},
	}
	post.AddLathe(baseProfile, 24, true, false)

	// Fluted stone column shaft with subtle vertical flutes.
	colBotY := 0.165
	colTopY := 0.64 + rng.Jitter(0.01)
	mbrdAddFlutedColumn(post, colBotY, colTopY, 0.105, 0.088, 12, 36)

	// Flared carved stone capital collar under the basin.
	capProfile := [][2]float64{
		{0.092, colTopY - 0.01},
		{0.118, colTopY + 0.025},
		{0.108, colTopY + 0.05},
		{0.145, colTopY + 0.085},
		{0.165, colTopY + 0.105},
	}
	roof.AddLathe(capProfile, 24, false, true)

	// Scalloped shallow stone basin bowl (outer underside + thick carved rim + inner depression).
	bowlBotY := colTopY + 0.095
	bowlTopY := bowlBotY + 0.145
	bowlOuterR := 0.30 + rng.Jitter(0.01)
	bowlInnerR := bowlOuterR - 0.042
	bowlFloorY := bowlTopY - 0.068
	mbrdAddScallopedBasin(body, roof, bowlBotY, bowlFloorY, bowlTopY, bowlOuterR, bowlInnerR, 16, 48)

	// Glossy water pool surface inside the shallow basin.
	waterY := bowlTopY - 0.020
	waterR := bowlInnerR - 0.004
	mbrdAddWaterPool(accent, waterY, waterR, 28, rng)
}

// -----------------------------------------------------------------------------
// Style 5: Gourd (rustic woodland hanging hollow-gourd nestbox with perch twig)
// -----------------------------------------------------------------------------

func mbrdBuildGourd(body, roof, post, accent *mbrdBuilder, cfg mbrdNormalizedOpts, rng *mbrdRNG) {
	gourdH := 0.33 + rng.Jitter(0.01)
	gourdBaseY := 0.0
	gourdCenterX := 0.0

	if cfg.post {
		// Rustic wooden garden post with cantilevered hanger arm + diagonal brace.
		postH := 1.48 + rng.Jitter(0.02)
		postX := -0.17
		post.AddCylinder(mbrdVec3{postX, 0, 0}, mbrdVec3{postX, 0.08, 0}, 0.068, 0.056, 10)
		post.AddCylinder(mbrdVec3{postX, 0.07, 0}, mbrdVec3{postX, postH, 0}, 0.040, 0.032, 10)
		// Rounded post cap.
		post.AddCylinder(mbrdVec3{postX, postH, 0}, mbrdVec3{postX, postH + 0.022, 0}, 0.038, 0.012, 10)

		// Cantilevered wooden hanger arm extending to X = 0.04.
		armY := postH - 0.08
		post.AddBeam(mbrdVec3{postX - 0.01, armY, 0}, mbrdVec3{0.05, armY, 0}, 0.032, 0.032)
		// Diagonal support brace.
		post.AddBeam(mbrdVec3{postX + 0.015, armY - 0.16, 0}, mbrdVec3{-0.03, armY - 0.01, 0}, 0.024, 0.024)

		// Hanging cord/wire down to the gourd stem.
		cordLen := 0.12
		post.AddCylinder(mbrdVec3{0, armY - 0.01, 0}, mbrdVec3{0, armY - cordLen, 0}, 0.005, 0.005, 8)
		gourdBaseY = armY - cordLen - gourdH
	}

	// Organic rounded gourd body profile with subtle natural vertical lobes.
	mbrdAddGourdBody(body, mbrdVec3{gourdCenterX, gourdBaseY, 0}, gourdH, 0.115, rng)

	// Circular dark entry hole on the front belly (+Z) of the gourd.
	bellyY := gourdBaseY + gourdH*0.36
	bellyR := 0.112
	holeR := 0.028
	mbrdAddEntryHole(body, accent, mbrdVec3{gourdCenterX, bellyY, bellyR}, mbrdVec3{0, 0, 1}, holeR, 0.009, 14)

	// Rustic crooked perch twig jutting out below the entry hole.
	twigStart := mbrdVec3{gourdCenterX, bellyY - holeR - 0.024, bellyR - 0.012}
	twigMid := mbrdVec3{gourdCenterX + 0.008 + rng.Jitter(0.004), twigStart.y - 0.006, bellyR + 0.034}
	twigEnd := mbrdVec3{gourdCenterX + 0.014 + rng.Jitter(0.005), twigStart.y + 0.004, bellyR + 0.072}
	post.AddCylinder(twigStart, twigMid, 0.0085, 0.0065, 10)
	post.AddCylinder(twigMid, twigEnd, 0.0065, 0.0045, 10)
	// Tiny side twig fork.
	twigFork := mbrdVec3{twigMid.x + 0.022, twigMid.y + 0.014, twigMid.z + 0.016}
	post.AddCylinder(twigMid, twigFork, 0.0045, 0.0025, 8)

	// Rustic leafy/bark cap and curved stem at top of gourd.
	capY := gourdBaseY + gourdH*0.86
	capProfile := [][2]float64{
		{0.056, capY},
		{0.064, capY + 0.014},
		{0.044, capY + 0.032},
		{0.020, capY + 0.046},
		{0.014, capY + 0.062},
	}
	roof.addLatheAt(mbrdVec3{gourdCenterX, 0, 0}, capProfile, 16, true, true)

	// Curved stem / hanging eye at the top.
	stemBase := mbrdVec3{gourdCenterX, capY + 0.058, 0}
	stemTop := mbrdVec3{gourdCenterX + 0.008, capY + 0.088, 0}
	roof.AddCylinder(stemBase, stemTop, 0.011, 0.008, 10)
	if !cfg.post {
		post.addTorusLoop(mbrdVec3{gourdCenterX + 0.004, capY + 0.098, 0}, 0.016, 0.004, 14, 8)
	}
}

// -----------------------------------------------------------------------------
// Shared Architectural & Organic Feature Helpers
// -----------------------------------------------------------------------------

// mbrdAddGardenPost adds a grounded wooden garden post with plinth collar,
// top mounting flange, and 4 diagonal knee braces.
func mbrdAddGardenPost(post *mbrdBuilder, height, halfW, braceReach float64) {
	// Ground plinth collar.
	post.AddBeveledBox(mbrdVec3{0, 0.045, 0}, halfW*2.8, 0.09, halfW*2.8, 0.008)
	// Main square post shaft.
	post.AddBox(mbrdVec3{0, height * 0.5, 0}, halfW*2.0, height, halfW*2.0)
	// Mounting plate at top.
	post.AddBeveledBox(mbrdVec3{0, height - 0.012, 0}, braceReach*1.45, 0.024, braceReach*1.45, 0.004)
	// Four angled knee braces.
	for _, dir := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		p0 := mbrdVec3{dir[0] * halfW * 0.85, height - braceReach*1.05, dir[1] * halfW * 0.85}
		p1 := mbrdVec3{dir[0] * braceReach * 0.72, height - 0.018, dir[1] * braceReach * 0.72}
		post.AddBeam(p0, p1, 0.022, 0.022)
	}
}

// mbrdAddEntryHole adds a circular recessed dark cavity and raised surround collar
// centered at pos, facing outward along normal dir.
func mbrdAddEntryHole(frame, recess *mbrdBuilder, pos, dir mbrdVec3, radius, collarThick float64, segs int) {
	n := dir.Norm()
	ref := mbrdVec3{0, 1, 0}
	if math.Abs(n.Dot(ref)) > 0.92 {
		ref = mbrdVec3{1, 0, 0}
	}
	u := ref.Cross(n).Norm()
	v := n.Cross(u).Norm()

	innerR := radius
	outerR := radius + collarThick
	backOff := 0.002
	frontOff := 0.011

	// Dark recessed disc slightly proud of wall to avoid Z-fighting.
	discCenter := pos.Add(n.Scale(backOff))
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(j) / float64(segs)
		p0 := discCenter.Add(u.Scale(math.Cos(a0) * innerR)).Add(v.Scale(math.Sin(a0) * innerR))
		p1 := discCenter.Add(u.Scale(math.Cos(a1) * innerR)).Add(v.Scale(math.Sin(a1) * innerR))
		recess.AddTri(discCenter, p0, p1, n,
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
		)
	}

	// Raised wooden collar ring around the hole.
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(j) / float64(segs)
		r0 := u.Scale(math.Cos(a0)).Add(v.Scale(math.Sin(a0)))
		r1 := u.Scale(math.Cos(a1)).Add(v.Scale(math.Sin(a1)))
		rMid := r0.Add(r1).Norm()

		inBack0 := pos.Add(r0.Scale(innerR)).Add(n.Scale(backOff))
		inBack1 := pos.Add(r1.Scale(innerR)).Add(n.Scale(backOff))
		inFront0 := pos.Add(r0.Scale(innerR)).Add(n.Scale(frontOff))
		inFront1 := pos.Add(r1.Scale(innerR)).Add(n.Scale(frontOff))
		outBack0 := pos.Add(r0.Scale(outerR)).Add(n.Scale(backOff))
		outBack1 := pos.Add(r1.Scale(outerR)).Add(n.Scale(backOff))
		outFront0 := pos.Add(r0.Scale(outerR)).Add(n.Scale(frontOff))
		outFront1 := pos.Add(r1.Scale(outerR)).Add(n.Scale(frontOff))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Front face of collar.
		frame.AddQuad(inFront0, outFront0, outFront1, inFront1, n,
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Outer rim of collar.
		frame.AddQuad(outBack0, outBack1, outFront1, outFront0, rMid,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Inner throat of collar.
		frame.AddQuad(inBack1, inBack0, inFront0, inFront1, rMid.Scale(-1),
			[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1})
	}
}

// mbrdAddSeedMound builds an organic domed mound of birdseed inside a feeder tray.
func mbrdAddSeedMound(b *mbrdBuilder, center mbrdVec3, radius, peakH float64, rng *mbrdRNG) {
	rings := 5
	segs := 20
	phase := rng.Float64() * 2.0 * math.Pi

	ringPts := make([][]mbrdVec3, rings)
	for r := 0; r < rings; r++ {
		frac := float64(r+1) / float64(rings)
		rad := radius * frac
		baseH := peakH * math.Pow(math.Cos(frac*math.Pi*0.5), 1.35)
		ringPts[r] = make([]mbrdVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ripple := 1.0 + 0.08*math.Sin(3.0*ang+phase)*frac*(1.0-frac)
			y := center.y + baseH*ripple
			if r == rings-1 {
				y = center.y + 0.002
			}
			ringPts[r][s] = mbrdVec3{
				center.x + math.Cos(ang)*rad,
				y,
				center.z + math.Sin(ang)*rad,
			}
		}
	}

	apex := mbrdVec3{center.x, center.y + peakH, center.z}
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		p0 := ringPts[0][s]
		p1 := ringPts[0][ns]
		n := p1.Sub(apex).Cross(p0.Sub(apex)).Norm()
		if n.y < 0 {
			n = n.Scale(-1)
		}
		b.AddTri(apex, p1, p0, n, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}

	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			a0 := ringPts[r][s]
			a1 := ringPts[r][ns]
			b0 := ringPts[r+1][s]
			b1 := ringPts[r+1][ns]
			n := a1.Sub(a0).Cross(b0.Sub(a0)).Norm()
			if n.y < 0 {
				n = n.Scale(-1)
			}
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			v0 := float64(r) / float64(rings)
			v1 := float64(r+1) / float64(rings)
			b.AddQuad(a0, b0, b1, a1, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// mbrdAddFlutedColumn builds a classical carved stone column with sinusoidal vertical flutes.
func mbrdAddFlutedColumn(b *mbrdBuilder, y0, y1, rBot, rTop float64, flutes, segs int) {
	rings := 8
	pts := make([][]mbrdVec3, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		y := y0 + (y1-y0)*t
		// Subtle classical entasis bulge.
		entasis := 1.0 + 0.045*math.Sin(t*math.Pi)
		baseR := (rBot*(1.0-t) + rTop*t) * entasis
		fluteFade := math.Sin(t * math.Pi)
		pts[r] = make([]mbrdVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			flute := 1.0 - 0.055*fluteFade*(0.5+0.5*math.Cos(float64(flutes)*ang))
			rad := baseR * flute
			pts[r][s] = mbrdVec3{math.Cos(ang) * rad, y, math.Sin(ang) * rad}
		}
	}

	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			p00 := pts[r][s]
			p10 := pts[r][ns]
			p11 := pts[r+1][ns]
			p01 := pts[r+1][s]
			n := p01.Sub(p00).Cross(p10.Sub(p00)).Norm()
			radial := mbrdVec3{p00.x + p10.x, 0, p00.z + p10.z}
			if n.Dot(radial) < 0 {
				n = n.Scale(-1)
			}
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			b.AddQuad(p00, p01, p11, p10, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// mbrdAddScallopedBasin builds a shallow carved stone birdbath basin with a decorative scalloped rim.
func mbrdAddScallopedBasin(basin, trim *mbrdBuilder, botY, floorY, topY, outerR, innerR float64, scallops, segs int) {
	// Outer underside profile + rim + inner shallow basin profile.
	// Use a lathe-like grid with scalloped radial modulation on the rim.
	profile := [][3]float64{
		// {radius, y, scallopWeight}
		{0.145, botY, 0.0},
		{0.205, botY + (topY-botY)*0.22, 0.15},
		{0.265, botY + (topY-botY)*0.55, 0.45},
		{outerR, topY - 0.024, 1.0},
		{outerR + 0.008, topY - 0.008, 1.0},
		{outerR - 0.004, topY, 0.85},
		{innerR + 0.006, topY - 0.004, 0.35},
		{innerR, topY - 0.018, 0.10},
		{innerR * 0.65, floorY + 0.012, 0.0},
		{0.02, floorY, 0.0},
	}

	rings := len(profile)
	pts := make([][]mbrdVec3, rings)
	for r := 0; r < rings; r++ {
		radBase := profile[r][0]
		y := profile[r][1]
		sw := profile[r][2]
		pts[r] = make([]mbrdVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			scallop := 1.0 + 0.032*sw*math.Cos(float64(scallops)*ang)
			rad := radBase * scallop
			pts[r][s] = mbrdVec3{math.Cos(ang) * rad, y, math.Sin(ang) * rad}
		}
	}

	for r := 0; r < rings-1; r++ {
		target := basin
		if r == 3 || r == 4 {
			target = trim
		}
		v0 := float64(r) / float64(rings-1)
		v1 := float64(r+1) / float64(rings-1)
		// Determine expected outward normal direction for this ring band.
		// Outer underside (r < 4) points outward/downward; top rim (r == 4,5) points up; inner wall (r >= 6) points inward/up.
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			p00 := pts[r][s]
			p10 := pts[r][ns]
			p11 := pts[r+1][ns]
			p01 := pts[r+1][s]

			// Outward normal: traverse profile in order from bottom-outside around rim to inner floor.
			// Along the profile (p00 -> p01) crossed with tangent (p10 -> p00) points outward!
			eProfile := p01.Sub(p00)
			eCirc := p10.Sub(p00)
			n := eProfile.Cross(eCirc).Norm()
			if n.Len() < 1e-6 {
				n = mbrdVec3{0, 1, 0}
			}
			// Verify radial/vertical sign so underside faces down/out and interior faces up/in.
			radial := mbrdVec3{p00.x + p10.x, 0, p00.z + p10.z}
			if r <= 2 && n.Dot(radial) < 0 {
				n = n.Scale(-1)
			} else if r >= 5 && n.y < 0 {
				n = n.Scale(-1)
			}

			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			target.AddQuad(p00, p01, p11, p10, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Close center floor disc of the basin.
	centerFloor := mbrdVec3{0, floorY, 0}
	lastRing := pts[rings-1]
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		basin.AddTri(centerFloor, lastRing[ns], lastRing[s], mbrdVec3{0, 1, 0},
			[2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}
}

// mbrdAddWaterPool builds a glossy circular water surface with subtle concentric ripples.
func mbrdAddWaterPool(b *mbrdBuilder, y, radius float64, segs int, rng *mbrdRNG) {
	rings := 4
	phase := rng.Float64() * 2.0 * math.Pi
	pts := make([][]mbrdVec3, rings)
	for r := 0; r < rings; r++ {
		frac := float64(r+1) / float64(rings)
		rad := radius * frac
		ripple := 0.0012 * math.Sin(frac*math.Pi*3.0+phase) * (1.0 - frac)
		pts[r] = make([]mbrdVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			pts[r][s] = mbrdVec3{math.Cos(ang) * rad, y + ripple, math.Sin(ang) * rad}
		}
	}

	center := mbrdVec3{0, y + 0.001*math.Sin(phase), 0}
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		b.AddTri(center, pts[0][ns], pts[0][s], mbrdVec3{0, 1, 0},
			[2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			v0 := float64(r) / float64(rings)
			v1 := float64(r+1) / float64(rings)
			b.AddQuad(pts[r][s], pts[r+1][s], pts[r+1][ns], pts[r][ns], mbrdVec3{0, 1, 0},
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// mbrdAddGourdBody builds an organic hollow-gourd body with natural rounded belly and narrow neck.
func mbrdAddGourdBody(b *mbrdBuilder, base mbrdVec3, height, maxR float64, rng *mbrdRNG) {
	rings := 14
	segs := 24
	lobeCount := 8.0
	phase := rng.Float64() * 2.0 * math.Pi

	// Parametric teardrop/gourd radius curve r(t) for t in [0..1].
	radiusAt := func(t float64) float64 {
		// Bulbous lower belly around t=0.35, gentle pinch at t=0.72, small upper neck.
		belly := math.Sin(math.Pow(t, 0.72) * math.Pi)
		neck := 0.22 * math.Exp(-math.Pow((t-0.84)/0.14, 2.0))
		r := maxR * (0.94*belly + neck)
		if r < 0.012 {
			r = 0.012
		}
		return r
	}

	pts := make([][]mbrdVec3, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		y := base.y + t*height
		radBase := radiusAt(t)
		lobeStrength := 0.032 * math.Sin(t*math.Pi)
		pts[r] = make([]mbrdVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			rad := radBase * (1.0 + lobeStrength*math.Cos(lobeCount*ang+phase))
			pts[r][s] = mbrdVec3{
				base.x + math.Cos(ang)*rad,
				y,
				base.z + math.Sin(ang)*rad,
			}
		}
	}

	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			p00 := pts[r][s]
			p10 := pts[r][ns]
			p11 := pts[r+1][ns]
			p01 := pts[r+1][s]
			n := p01.Sub(p00).Cross(p10.Sub(p00)).Norm()
			radial := mbrdVec3{(p00.x+p10.x)*0.5 - base.x, 0, (p00.z+p10.z)*0.5 - base.z}
			if n.Dot(radial) < 0 {
				n = n.Scale(-1)
			}
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			b.AddQuad(p00, p01, p11, p10, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Bottom and top caps.
	botCenter := mbrdVec3{base.x, base.y, base.z}
	topCenter := mbrdVec3{base.x, base.y + height, base.z}
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		b.AddTri(botCenter, pts[0][s], pts[0][ns], mbrdVec3{0, -1, 0},
			[2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		b.AddTri(topCenter, pts[rings][ns], pts[rings][s], mbrdVec3{0, 1, 0},
			[2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}
}

// -----------------------------------------------------------------------------
// Low-level Vector & Mesh Builder Primitives (mbrd-prefixed)
// -----------------------------------------------------------------------------

type mbrdVec3 struct {
	x, y, z float64
}

func (v mbrdVec3) Add(o mbrdVec3) mbrdVec3 { return mbrdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mbrdVec3) Sub(o mbrdVec3) mbrdVec3 { return mbrdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mbrdVec3) Scale(s float64) mbrdVec3 {
	return mbrdVec3{v.x * s, v.y * s, v.z * s}
}

func (v mbrdVec3) Dot(o mbrdVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mbrdVec3) Cross(o mbrdVec3) mbrdVec3 {
	return mbrdVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mbrdVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mbrdVec3) Norm() mbrdVec3 {
	l := v.Len()
	if l <= 1e-12 {
		return mbrdVec3{0, 1, 0}
	}
	return v.Scale(1.0 / l)
}

type mbrdBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbrdBuilder) AddVertex(p, n mbrdVec3, uv [2]float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (b *mbrdBuilder) AddTri(p0, p1, p2, n mbrdVec3, uv0, uv1, uv2 [2]float64) {
	nn := n.Norm()
	geo := p1.Sub(p0).Cross(p2.Sub(p0))
	if geo.Len() <= 1e-12 {
		return
	}
	if geo.Dot(nn) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	i0 := b.AddVertex(p0, nn, uv0)
	i1 := b.AddVertex(p1, nn, uv1)
	i2 := b.AddVertex(p2, nn, uv2)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mbrdBuilder) AddQuad(p0, p1, p2, p3, n mbrdVec3, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, n, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, n, uv0, uv2, uv3)
}

func (b *mbrdBuilder) AddBox(center mbrdVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := center
	p := [8]mbrdVec3{
		{c.x - hx, c.y - hy, c.z + hz}, // 0
		{c.x + hx, c.y - hy, c.z + hz}, // 1
		{c.x + hx, c.y + hy, c.z + hz}, // 2
		{c.x - hx, c.y + hy, c.z + hz}, // 3
		{c.x - hx, c.y - hy, c.z - hz}, // 4
		{c.x + hx, c.y - hy, c.z - hz}, // 5
		{c.x + hx, c.y + hy, c.z - hz}, // 6
		{c.x - hx, c.y + hy, c.z - hz}, // 7
	}
	b.AddQuad(p[0], p[1], p[2], p[3], mbrdVec3{0, 0, 1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	b.AddQuad(p[5], p[4], p[7], p[6], mbrdVec3{0, 0, -1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	b.AddQuad(p[1], p[5], p[6], p[2], mbrdVec3{1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	b.AddQuad(p[4], p[0], p[3], p[7], mbrdVec3{-1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	b.AddQuad(p[3], p[2], p[6], p[7], mbrdVec3{0, 1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	b.AddQuad(p[4], p[5], p[1], p[0], mbrdVec3{0, -1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (b *mbrdBuilder) AddBeveledBox(center mbrdVec3, sx, sy, sz, bevel float64) {
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.35
	if bevel <= 1e-5 || maxB <= 1e-5 {
		b.AddBox(center, sx, sy, sz)
		return
	}
	if bevel > maxB {
		bevel = maxB
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel
	ring := func(rx, y, rz float64) [4]mbrdVec3 {
		return [4]mbrdVec3{
			center.Add(mbrdVec3{-rx, y, rz}),
			center.Add(mbrdVec3{rx, y, rz}),
			center.Add(mbrdVec3{rx, y, -rz}),
			center.Add(mbrdVec3{-rx, y, -rz}),
		}
	}
	r0 := ring(ix, -hy, iz)
	r1 := ring(hx, -iy, hz)
	r2 := ring(hx, iy, hz)
	r3 := ring(ix, hy, iz)

	b.AddQuad(r0[0], r0[3], r0[2], r0[1], mbrdVec3{0, -1, 0},
		[2]float64{0, 0}, [2]float64{0, iz * 2}, [2]float64{ix * 2, iz * 2}, [2]float64{ix * 2, 0})
	b.AddQuad(r3[0], r3[1], r3[2], r3[3], mbrdVec3{0, 1, 0},
		[2]float64{0, 0}, [2]float64{ix * 2, 0}, [2]float64{ix * 2, iz * 2}, [2]float64{0, iz * 2})

	sideNormals := [4]mbrdVec3{{0, 0, 1}, {1, 0, 0}, {0, 0, -1}, {-1, 0, 0}}
	diag := 0.7071067811865475
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		sn := sideNormals[i]
		nBot := mbrdVec3{sn.x * diag, -diag, sn.z * diag}
		nTop := mbrdVec3{sn.x * diag, diag, sn.z * diag}
		edgeLen := r1[j].Sub(r1[i]).Len()
		b.AddQuad(r0[i], r0[j], r1[j], r1[i], nBot,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
		b.AddQuad(r1[i], r1[j], r2[j], r2[i], sn,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, iy * 2}, [2]float64{0, iy * 2})
		b.AddQuad(r2[i], r2[j], r3[j], r3[i], nTop,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
	}
}

// addRotatedBoxZ adds a box centered at center rotated around the Z axis by angleRad.
func (b *mbrdBuilder) addRotatedBoxZ(center mbrdVec3, sx, sy, sz, angleRad float64) {
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	xAxis := mbrdVec3{ca, sa, 0}
	yAxis := mbrdVec3{-sa, ca, 0}
	zAxis := mbrdVec3{0, 0, 1}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) mbrdVec3 {
		return center.Add(xAxis.Scale(x)).Add(yAxis.Scale(y)).Add(zAxis.Scale(z))
	}
	p := [8]mbrdVec3{
		pt(-hx, -hy, hz),
		pt(hx, -hy, hz),
		pt(hx, hy, hz),
		pt(-hx, hy, hz),
		pt(-hx, -hy, -hz),
		pt(hx, -hy, -hz),
		pt(hx, hy, -hz),
		pt(-hx, hy, -hz),
	}
	b.AddQuad(p[0], p[1], p[2], p[3], zAxis, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	b.AddQuad(p[5], p[4], p[7], p[6], zAxis.Scale(-1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	b.AddQuad(p[1], p[5], p[6], p[2], xAxis, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	b.AddQuad(p[4], p[0], p[3], p[7], xAxis.Scale(-1), [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	b.AddQuad(p[3], p[2], p[6], p[7], yAxis, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	b.AddQuad(p[4], p[5], p[1], p[0], yAxis.Scale(-1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// addOrientedBox adds a box centered at center whose local +Z faces forward (horizontal).
func (b *mbrdBuilder) AddOrientedBox(center, forward mbrdVec3, width, height, depth float64) {
	f := mbrdVec3{forward.x, 0, forward.z}.Norm()
	up := mbrdVec3{0, 1, 0}
	right := up.Cross(f).Norm()
	hw, hh, hd := width*0.5, height*0.5, depth*0.5
	pt := func(x, y, z float64) mbrdVec3 {
		return center.Add(right.Scale(x)).Add(up.Scale(y)).Add(f.Scale(z))
	}
	p := [8]mbrdVec3{
		pt(-hw, -hh, hd), pt(hw, -hh, hd), pt(hw, hh, hd), pt(-hw, hh, hd),
		pt(-hw, -hh, -hd), pt(hw, -hh, -hd), pt(hw, hh, -hd), pt(-hw, hh, -hd),
	}
	b.AddQuad(p[0], p[1], p[2], p[3], f, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, height}, [2]float64{0, height})
	b.AddQuad(p[5], p[4], p[7], p[6], f.Scale(-1), [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, height}, [2]float64{0, height})
	b.AddQuad(p[1], p[5], p[6], p[2], right, [2]float64{0, 0}, [2]float64{depth, 0}, [2]float64{depth, height}, [2]float64{0, height})
	b.AddQuad(p[4], p[0], p[3], p[7], right.Scale(-1), [2]float64{0, 0}, [2]float64{depth, 0}, [2]float64{depth, height}, [2]float64{0, height})
	b.AddQuad(p[3], p[2], p[6], p[7], up, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, depth}, [2]float64{0, depth})
	b.AddQuad(p[4], p[5], p[1], p[0], up.Scale(-1), [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, depth}, [2]float64{0, depth})
}

// addGablePrism adds a triangular gable prism resting on baseCenter with width w, height h, and depth d along Z.
func (b *mbrdBuilder) addGablePrism(baseCenter mbrdVec3, w, h, d float64) {
	hw, hd := w*0.5, d*0.5
	fl := mbrdVec3{baseCenter.x - hw, baseCenter.y, baseCenter.z + hd}
	fr := mbrdVec3{baseCenter.x + hw, baseCenter.y, baseCenter.z + hd}
	ft := mbrdVec3{baseCenter.x, baseCenter.y + h, baseCenter.z + hd}
	bl := mbrdVec3{baseCenter.x - hw, baseCenter.y, baseCenter.z - hd}
	br := mbrdVec3{baseCenter.x + hw, baseCenter.y, baseCenter.z - hd}
	bt := mbrdVec3{baseCenter.x, baseCenter.y + h, baseCenter.z - hd}

	// Front and back gable triangles.
	b.AddTri(fl, fr, ft, mbrdVec3{0, 0, 1}, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{hw, h})
	b.AddTri(br, bl, bt, mbrdVec3{0, 0, -1}, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{hw, h})

	// Left and right sloped faces.
	nLeft := mbrdVec3{-h, hw, 0}.Norm()
	nRight := mbrdVec3{h, hw, 0}.Norm()
	slopeLen := math.Hypot(hw, h)
	b.AddQuad(bl, fl, ft, bt, nLeft, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d, slopeLen}, [2]float64{0, slopeLen})
	b.AddQuad(fr, br, bt, ft, nRight, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d, slopeLen}, [2]float64{0, slopeLen})
}

// addPyramidRoof adds a 4-sided pitched pyramid roof with thickness.
func (b *mbrdBuilder) AddPyramidRoof(baseCenter mbrdVec3, w, d, h, thick float64) {
	hw, hd := w*0.5, d*0.5
	bot := [4]mbrdVec3{
		{baseCenter.x - hw, baseCenter.y, baseCenter.z + hd},
		{baseCenter.x + hw, baseCenter.y, baseCenter.z + hd},
		{baseCenter.x + hw, baseCenter.y, baseCenter.z - hd},
		{baseCenter.x - hw, baseCenter.y, baseCenter.z - hd},
	}
	top := [4]mbrdVec3{
		{baseCenter.x - hw, baseCenter.y + thick, baseCenter.z + hd},
		{baseCenter.x + hw, baseCenter.y + thick, baseCenter.z + hd},
		{baseCenter.x + hw, baseCenter.y + thick, baseCenter.z - hd},
		{baseCenter.x - hw, baseCenter.y + thick, baseCenter.z - hd},
	}
	apex := mbrdVec3{baseCenter.x, baseCenter.y + thick + h, baseCenter.z}

	// Underside flat cap.
	b.AddQuad(bot[0], bot[3], bot[2], bot[1], mbrdVec3{0, -1, 0},
		[2]float64{0, 0}, [2]float64{0, d}, [2]float64{w, d}, [2]float64{w, 0})

	// Vertical eaves fascia strips + sloped pyramid triangles.
	eaveNormals := [4]mbrdVec3{{0, 0, 1}, {1, 0, 0}, {0, 0, -1}, {-1, 0, 0}}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		edgeLen := bot[j].Sub(bot[i]).Len()
		b.AddQuad(bot[i], bot[j], top[j], top[i], eaveNormals[i],
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, thick}, [2]float64{0, thick})
		nSlope := top[j].Sub(top[i]).Cross(apex.Sub(top[i])).Norm()
		b.AddTri(top[i], top[j], apex, nSlope,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen * 0.5, h})
	}
}

// addOctagonalPrism adds a capped 8-sided tapered prism centered at center.
func (b *mbrdBuilder) addOctagonalPrism(center mbrdVec3, rBot, rTop, height float64) {
	b.AddCylinder(
		mbrdVec3{center.x, center.y - height*0.5, center.z},
		mbrdVec3{center.x, center.y + height*0.5, center.z},
		rBot, rTop, 8,
	)
}

func (b *mbrdBuilder) AddBeam(p0, p1 mbrdVec3, width, thickness float64) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := mbrdVec3{1, 0, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = mbrdVec3{0, 1, 0}
	}
	wAxis := uAxis.Cross(ref).Norm()
	vAxis := wAxis.Cross(uAxis).Norm()

	hw, ht := width*0.5, thickness*0.5
	pt := func(base mbrdVec3, s, t float64) mbrdVec3 {
		return base.Add(vAxis.Scale(s)).Add(wAxis.Scale(t))
	}
	a0, a1, a2, a3 := pt(p0, -hw, -ht), pt(p0, hw, -ht), pt(p0, hw, ht), pt(p0, -hw, ht)
	b0, b1, b2, b3 := pt(p1, -hw, -ht), pt(p1, hw, -ht), pt(p1, hw, ht), pt(p1, -hw, ht)

	b.AddQuad(a0, a1, b1, b0, wAxis.Scale(-1), [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, length}, [2]float64{0, length})
	b.AddQuad(a1, a2, b2, b1, vAxis, [2]float64{0, 0}, [2]float64{thickness, 0}, [2]float64{thickness, length}, [2]float64{0, length})
	b.AddQuad(a2, a3, b3, b2, wAxis, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, length}, [2]float64{0, length})
	b.AddQuad(a3, a0, b0, b3, vAxis.Scale(-1), [2]float64{0, 0}, [2]float64{thickness, 0}, [2]float64{thickness, length}, [2]float64{0, length})
	b.AddQuad(a0, a3, a2, a1, uAxis.Scale(-1), [2]float64{0, 0}, [2]float64{0, thickness}, [2]float64{width, thickness}, [2]float64{width, 0})
	b.AddQuad(b0, b1, b2, b3, uAxis, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, thickness}, [2]float64{0, thickness})
}

func (b *mbrdBuilder) AddCylinder(p0, p1 mbrdVec3, r0, r1 float64, segs int) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 || segs < 3 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := mbrdVec3{0, 1, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = mbrdVec3{1, 0, 0}
	}
	vAxis := ref.Cross(uAxis).Norm()
	wAxis := uAxis.Cross(vAxis).Norm()

	ring0 := make([]mbrdVec3, segs)
	ring1 := make([]mbrdVec3, segs)
	radials := make([]mbrdVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		rad := vAxis.Scale(math.Cos(ang)).Add(wAxis.Scale(math.Sin(ang))).Norm()
		radials[i] = rad
		ring0[i] = p0.Add(rad.Scale(r0))
		ring1[i] = p1.Add(rad.Scale(r1))
	}

	circum := math.Pi * (r0 + r1)
	slopeDr := r0 - r1
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circum
		u1 := float64(i+1) / float64(segs) * circum
		nMid := radials[i].Add(radials[j]).Norm().Scale(length).Add(uAxis.Scale(slopeDr)).Norm()
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], nMid,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		b.AddTri(p0, ring0[j], ring0[i], uAxis.Scale(-1), [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		b.AddTri(p1, ring1[i], ring1[j], uAxis, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

func (b *mbrdBuilder) AddLathe(profile [][2]float64, segs int, capBot, capTop bool) {
	b.addLatheAt(mbrdVec3{0, 0, 0}, profile, segs, capBot, capTop)
}

func (b *mbrdBuilder) addLatheAt(offset mbrdVec3, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]mbrdVec3, len(profile))
	for r, pt := range profile {
		rad, y := pt[0], pt[1]
		rings[r] = make([]mbrdVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			rings[r][s] = mbrdVec3{offset.x + math.Cos(ang)*rad, offset.y + y, offset.z + math.Sin(ang)*rad}
		}
	}
	for r := 0; r < len(profile)-1; r++ {
		v0 := float64(r) / float64(len(profile)-1)
		v1 := float64(r+1) / float64(len(profile)-1)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			p00 := rings[r][s]
			p10 := rings[r][ns]
			p11 := rings[r+1][ns]
			p01 := rings[r+1][s]
			n := p01.Sub(p00).Cross(p10.Sub(p00)).Norm()
			radial := mbrdVec3{(p00.x+p10.x)*0.5 - offset.x, 0, (p00.z+p10.z)*0.5 - offset.z}
			if n.Dot(radial) < 0 {
				n = n.Scale(-1)
			}
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			b.AddQuad(p00, p01, p11, p10, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
	if capBot {
		c := mbrdVec3{offset.x, offset.y + profile[0][1], offset.z}
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			b.AddTri(c, rings[0][s], rings[0][ns], mbrdVec3{0, -1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
	if capTop {
		last := len(profile) - 1
		c := mbrdVec3{offset.x, offset.y + profile[last][1], offset.z}
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			b.AddTri(c, rings[last][ns], rings[last][s], mbrdVec3{0, 1, 0},
				[2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
}

// addTorusLoop adds a vertical hanging ring centered at center in the XY plane.
func (b *mbrdBuilder) addTorusLoop(center mbrdVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	pts := make([][]mbrdVec3, majorSegs)
	centers := make([]mbrdVec3, majorSegs)
	for i := 0; i < majorSegs; i++ {
		u := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		ringC := mbrdVec3{center.x + cu*majorR, center.y + su*majorR, center.z}
		centers[i] = ringC
		radial := mbrdVec3{cu, su, 0}
		zAxis := mbrdVec3{0, 0, 1}
		pts[i] = make([]mbrdVec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			off := radial.Scale(math.Cos(v) * minorR).Add(zAxis.Scale(math.Sin(v) * minorR))
			pts[i][j] = ringC.Add(off)
		}
	}
	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			p00, p10, p11, p01 := pts[i][j], pts[ni][j], pts[ni][nj], pts[i][nj]
			n := p00.Sub(centers[i]).Add(p10.Sub(centers[ni])).Norm()
			b.AddQuad(p00, p10, p11, p01, n,
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Utility Helpers (mbrd-prefixed)
// -----------------------------------------------------------------------------

type mbrdRNG struct {
	state uint64
}

func mbrdNewRNG(seed int64) *mbrdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbrdRNG{state: s}
}

func (r *mbrdRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrdRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mbrdRNG) Jitter(amplitude float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amplitude
}

func mbrdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbrdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbrdCleanZero(v[0]), mbrdCleanZero(v[1]), mbrdCleanZero(v[2])}
}

func mbrdParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbrdSRGBToLinear(float64(r) / 255.0),
		mbrdSRGBToLinear(float64(g) / 255.0),
		mbrdSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbrdSRGBToLinear(c float64) float64 {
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

func mbrdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbirdhouse-*.tmp")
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
