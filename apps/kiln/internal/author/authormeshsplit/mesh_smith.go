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
	msmtDefaultPreset        = "medieval"
	msmtDefaultLength        = 6.4
	msmtDefaultWidth         = 4.6
	msmtDefaultHeight        = 3.0
	msmtDefaultRoofPitch     = 32.0
	msmtDefaultChimneyHeight = 5.4
	msmtDefaultPorch         = true
	msmtDefaultSegments      = 16
	msmtDefaultSeed          = int64(1)

	msmtMinRoofPitch = 5.0
	msmtMaxRoofPitch = 65.0
	msmtMinSegments  = 8
	msmtMaxSegments  = 64
)

// MeshSmithOptions configures BuildMeshSmith and WriteMeshSmithGLB.
type MeshSmithOptions struct {
	Preset        string
	Length        float64
	Width         float64
	Height        float64
	RoofPitch     float64
	ChimneyHeight float64
	Porch         bool
	Segments      int
	Seed          int64
	StoneColor    string
	WoodColor     string
	RoofColor     string
	IronColor     string
	GlowColor     string
}

// DefaultMeshSmithOptions returns the default procedural blacksmith smithy generator options.
func DefaultMeshSmithOptions() MeshSmithOptions {
	return MeshSmithOptions{
		Preset:        msmtDefaultPreset,
		Length:        msmtDefaultLength,
		Width:         msmtDefaultWidth,
		Height:        msmtDefaultHeight,
		RoofPitch:     msmtDefaultRoofPitch,
		ChimneyHeight: msmtDefaultChimneyHeight,
		Porch:         msmtDefaultPorch,
		Segments:      msmtDefaultSegments,
		Seed:          msmtDefaultSeed,
	}
}

// MeshSmithReport summarizes a BuildMeshSmith or WriteMeshSmithGLB run.
type MeshSmithReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Length        float64    `json:"length"`
	Width         float64    `json:"width"`
	Height        float64    `json:"height"`
	RoofPitch     float64    `json:"roofPitch"`
	ChimneyHeight float64    `json:"chimneyHeight"`
	Porch         bool       `json:"porch"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	Materials     []string   `json:"materials"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type msmtNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	roofPitch     float64
	chimneyHeight float64
	porch         bool
	segments      int
	seed          int64
	stoneColor    [3]float64
	woodColor     [3]float64
	roofColor     [3]float64
	ironColor     [3]float64
	glowColor     [3]float64
}

func msmtDefaultPresetColors(preset string) (stone, wood, roof, iron, glow string) {
	switch preset {
	case "dwarven":
		return "#3E424A", "#5A4230", "#2A2E36", "#4A4E56", "#FF5A14"
	case "japanese":
		return "#8A8276", "#3E291C", "#363C44", "#282C32", "#FF6E1A"
	case "frontier":
		return "#8B4736", "#7E5B3A", "#56483C", "#2E3238", "#FF6618"
	case "arcane":
		return "#6C6E7C", "#58443A", "#384666", "#B08248", "#6B5CFF"
	default: // medieval
		return "#787268", "#624328", "#484442", "#2A2E34", "#FF5C12"
	}
}

func msmtNormalizeOptions(opts MeshSmithOptions) (msmtNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msmtDefaultPreset
	}
	switch preset {
	case "medieval", "dwarven", "japanese", "frontier", "arcane":
	default:
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: unsupported preset %q (want medieval, dwarven, japanese, frontier, or arcane)", opts.Preset)
	}

	if !msmtIsFinite(opts.Length) || opts.Length <= 0 {
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: length must be finite and > 0, got %v", opts.Length)
	}
	if !msmtIsFinite(opts.Width) || opts.Width <= 0 {
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: width must be finite and > 0, got %v", opts.Width)
	}
	if !msmtIsFinite(opts.Height) || opts.Height <= 0 {
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: height must be finite and > 0, got %v", opts.Height)
	}
	if !msmtIsFinite(opts.RoofPitch) || opts.RoofPitch < msmtMinRoofPitch || opts.RoofPitch > msmtMaxRoofPitch {
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: roof-pitch must be in [%g, %g], got %v", msmtMinRoofPitch, msmtMaxRoofPitch, opts.RoofPitch)
	}
	if !msmtIsFinite(opts.ChimneyHeight) || opts.ChimneyHeight <= 0 {
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: chimney-height must be finite and > 0, got %v", opts.ChimneyHeight)
	}
	if opts.Segments < msmtMinSegments || opts.Segments > msmtMaxSegments {
		return msmtNormalizedOpts{}, fmt.Errorf("gen mesh smith: segments must be in [%d, %d], got %d", msmtMinSegments, msmtMaxSegments, opts.Segments)
	}

	defStone, defWood, defRoof, defIron, defGlow := msmtDefaultPresetColors(preset)

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := msmtParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := parseColor(opts.StoneColor, defStone, "stone-color")
	if err != nil {
		return msmtNormalizedOpts{}, err
	}
	woodColor, err := parseColor(opts.WoodColor, defWood, "wood-color")
	if err != nil {
		return msmtNormalizedOpts{}, err
	}
	roofColor, err := parseColor(opts.RoofColor, defRoof, "roof-color")
	if err != nil {
		return msmtNormalizedOpts{}, err
	}
	ironColor, err := parseColor(opts.IronColor, defIron, "iron-color")
	if err != nil {
		return msmtNormalizedOpts{}, err
	}
	glowColor, err := parseColor(opts.GlowColor, defGlow, "glow-color")
	if err != nil {
		return msmtNormalizedOpts{}, err
	}

	return msmtNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		width:         opts.Width,
		height:        opts.Height,
		roofPitch:     opts.RoofPitch,
		chimneyHeight: opts.ChimneyHeight,
		porch:         opts.Porch,
		segments:      opts.Segments,
		seed:          opts.Seed,
		stoneColor:    stoneColor,
		woodColor:     woodColor,
		roofColor:     roofColor,
		ironColor:     ironColor,
		glowColor:     glowColor,
	}, nil
}

type msmtMaterials struct {
	stone *msmtSubmesh
	wood  *msmtSubmesh
	roof  *msmtSubmesh
	iron  *msmtSubmesh
	glow  *msmtSubmesh
}

func msmtNewMaterials(cfg msmtNormalizedOpts) msmtMaterials {
	stoneRough := float32(0.88)
	woodRough := float32(0.78)
	roofRough := float32(0.68)
	roofMetal := float32(0.05)
	ironRough := float32(0.36)
	ironMetal := float32(0.86)
	glowGain := float32(2.4)

	switch cfg.preset {
	case "dwarven":
		stoneRough = 0.78
		roofRough = 0.72
		roofMetal = 0.15
		ironRough = 0.34
		ironMetal = 0.88
		glowGain = 2.8
	case "japanese":
		stoneRough = 0.86
		woodRough = 0.72
		roofRough = 0.56
		roofMetal = 0.08
	case "frontier":
		stoneRough = 0.90
		woodRough = 0.84
		roofRough = 0.80
		ironRough = 0.44
		ironMetal = 0.80
	case "arcane":
		stoneRough = 0.76
		roofRough = 0.48
		roofMetal = 0.25
		ironRough = 0.26
		ironMetal = 0.90
		glowGain = 3.0
	}

	return msmtMaterials{
		stone: msmtNewSubmesh(scenemodel.Material{
			Name:      "smith_stone",
			BaseColor: msmtVec4Color(cfg.stoneColor),
			Roughness: stoneRough,
			Metallic:  0.0,
		}),
		wood: msmtNewSubmesh(scenemodel.Material{
			Name:      "smith_wood",
			BaseColor: msmtVec4Color(cfg.woodColor),
			Roughness: woodRough,
			Metallic:  0.0,
		}),
		roof: msmtNewSubmesh(scenemodel.Material{
			Name:      "smith_roof",
			BaseColor: msmtVec4Color(cfg.roofColor),
			Roughness: roofRough,
			Metallic:  roofMetal,
		}),
		iron: msmtNewSubmesh(scenemodel.Material{
			Name:      "smith_iron",
			BaseColor: msmtVec4Color(cfg.ironColor),
			Roughness: ironRough,
			Metallic:  ironMetal,
		}),
		glow: msmtNewSubmesh(scenemodel.Material{
			Name:      "smith_glow",
			BaseColor: msmtVec4Color(cfg.glowColor),
			Roughness: 0.20,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * glowGain,
				Y: float32(cfg.glowColor[1]) * glowGain,
				Z: float32(cfg.glowColor[2]) * glowGain,
			},
		}),
	}
}

func (m msmtMaterials) List() []*msmtSubmesh {
	return []*msmtSubmesh{m.stone, m.wood, m.roof, m.iron, m.glow}
}

// BuildMeshSmith constructs a deterministic procedural blacksmith smithy workshop building model.
func BuildMeshSmith(opts MeshSmithOptions) (*scenemodel.Built, MeshSmithReport, error) {
	cfg, err := msmtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSmithReport{}, err
	}

	rng := msmtNewRNG(cfg.seed)
	mats := msmtNewMaterials(cfg)

	switch cfg.preset {
	case "medieval":
		msmtBuildMedieval(cfg, rng, mats)
	case "dwarven":
		msmtBuildDwarven(cfg, rng, mats)
	case "japanese":
		msmtBuildJapanese(cfg, rng, mats)
	case "frontier":
		msmtBuildFrontier(cfg, rng, mats)
	case "arcane":
		msmtBuildArcane(cfg, rng, mats)
	}

	submeshes := mats.List()
	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshSmithReport{}, fmt.Errorf("gen mesh smith: preset %q produced no geometry", cfg.preset)
	}

	nodeName := "smith_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshSmithReport{}, fmt.Errorf("gen mesh smith: build scene graph: %w", err)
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

	rep := MeshSmithReport{
		Preset:        cfg.preset,
		Length:        cfg.length,
		Width:         cfg.width,
		Height:        cfg.height,
		RoofPitch:     cfg.roofPitch,
		ChimneyHeight: cfg.chimneyHeight,
		Porch:         cfg.porch,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		Materials:     matNames,
		BoundsMin:     msmtCleanVec3(bMin),
		BoundsMax:     msmtCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSmithGLB generates a procedural blacksmith smithy building and writes it atomically to outPath.
func WriteMeshSmithGLB(outPath string, opts MeshSmithOptions) (MeshSmithReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSmithReport{}, errors.New("gen mesh smith: output path is required")
	}

	built, rep, err := BuildMeshSmith(opts)
	if err != nil {
		return MeshSmithReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSmithReport{}, fmt.Errorf("gen mesh smith: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSmithReport{}, fmt.Errorf("gen mesh smith: mkdir: %w", err)
	}
	if err := msmtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSmithReport{}, fmt.Errorf("gen mesh smith: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset 1: Medieval Village Blacksmith Smithy ---

func msmtBuildMedieval(cfg msmtNormalizedOpts, rng *msmtRNG, mats msmtMaterials) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plinthH := 0.24
	wallT := 0.28
	halfL, halfW := L*0.5, W*0.5
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	ridgeH := (halfW + 0.35) * math.Tan(pitchRad)
	eaveY := plinthH + H

	// Cobblestone foundation slab and stone lower walls.
	mats.stone.AddBox(0, plinthH*0.5, 0, L+0.32, plinthH, W+0.32)
	stoneWallH := H * 0.44
	// Back wall (-Z), Left wall (-X), Right wall (+X), partial front wall (+Z) with open doorway.
	mats.stone.AddBox(0, plinthH+stoneWallH*0.5, -halfW+wallT*0.5, L, stoneWallH, wallT)
	mats.stone.AddBox(-halfL+wallT*0.5, plinthH+stoneWallH*0.5, 0, wallT, stoneWallH, W)
	mats.stone.AddBox(halfL-wallT*0.5, plinthH+stoneWallH*0.5, 0, wallT, stoneWallH, W)
	// Front wall flanking a wide forge entrance.
	doorW := math.Min(1.5, L*0.28)
	sideFrontW := (L - doorW) * 0.5
	if sideFrontW > 0.2 {
		mats.stone.AddBox(-halfL+sideFrontW*0.5, plinthH+stoneWallH*0.5, halfW-wallT*0.5, sideFrontW, stoneWallH, wallT)
		mats.stone.AddBox(halfL-sideFrontW*0.5, plinthH+stoneWallH*0.5, halfW-wallT*0.5, sideFrontW, stoneWallH, wallT)
	}

	// Upper half-timbered plaster-stone infill + exposed oak framing.
	upperH := H - stoneWallH
	upperMidY := plinthH + stoneWallH + upperH*0.5
	mats.stone.AddBox(0, upperMidY, -halfW+wallT*0.5, L-0.06, upperH, wallT*0.78)
	mats.stone.AddBox(-halfL+wallT*0.5, upperMidY, 0, wallT*0.78, upperH, W-0.06)
	mats.stone.AddBox(halfL-wallT*0.5, upperMidY, 0, wallT*0.78, upperH, W-0.06)
	if sideFrontW > 0.2 {
		mats.stone.AddBox(-halfL+sideFrontW*0.5, upperMidY, halfW-wallT*0.5, sideFrontW-0.04, upperH, wallT*0.78)
		mats.stone.AddBox(halfL-sideFrontW*0.5, upperMidY, halfW-wallT*0.5, sideFrontW-0.04, upperH, wallT*0.78)
	}
	// Door lintel wall above doorway.
	doorH := math.Min(2.1, H*0.76)
	if H-doorH > 0.15 {
		lintelH := H - doorH
		mats.stone.AddBox(0, plinthH+doorH+lintelH*0.5, halfW-wallT*0.5, doorW, lintelH, wallT*0.78)
	}

	// Heavy oak corner posts, horizontal girts, wall plates, and diagonal timber braces.
	beam := 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mats.wood.AddBox(sx*(halfL-beam*0.4), plinthH+H*0.5, sz*(halfW-beam*0.4), beam, H, beam)
		}
	}
	// Mid-height and top horizontal timber beams along all four walls.
	for _, by := range []float64{plinthH + stoneWallH, eaveY - beam*0.5} {
		mats.wood.AddBox(0, by, halfW-beam*0.35, L+0.08, beam, beam)
		mats.wood.AddBox(0, by, -halfW+beam*0.35, L+0.08, beam, beam)
		mats.wood.AddBox(-halfL+beam*0.35, by, 0, beam, beam, W+0.08)
		mats.wood.AddBox(halfL-beam*0.35, by, 0, beam, beam, W+0.08)
	}
	// Vertical studs & diagonal braces on side walls.
	studs := 3
	for i := 1; i < studs; i++ {
		t := float64(i) / float64(studs)
		zPos := -halfW + t*W
		mats.wood.AddBox(-halfL+beam*0.35, upperMidY, zPos, beam*0.85, upperH, beam*0.85)
		mats.wood.AddBox(halfL-beam*0.35, upperMidY, zPos, beam*0.85, upperH, beam*0.85)
	}
	// Door frame posts and lintel.
	mats.wood.AddBox(-doorW*0.5, plinthH+doorH*0.5, halfW-wallT*0.35, beam*0.9, doorH, wallT+0.06)
	mats.wood.AddBox(doorW*0.5, plinthH+doorH*0.5, halfW-wallT*0.35, beam*0.9, doorH, wallT+0.06)
	mats.wood.AddBox(0, plinthH+doorH+beam*0.4, halfW-wallT*0.35, doorW+beam*2, beam, wallT+0.08)

	// Gable infill walls on -X and +X ends.
	msmtAddGableTriangle(mats.stone, -halfL+wallT*0.5, eaveY, 0, W-0.1, ridgeH, wallT*0.76, true)
	msmtAddGableTriangle(mats.stone, halfL-wallT*0.5, eaveY, 0, W-0.1, ridgeH, wallT*0.76, true)

	// Pitched slate/shingle gable roof with timber ridge beam & bargeboards.
	overX, overZ := 0.42, 0.38
	msmtAddGableRoof(mats.roof, mats.wood, 0, eaveY, 0, L, W, cfg.roofPitch, overX, overZ, 0.14)

	// Massive stone hearth & tapered chimney on the -X side of the smithy.
	chimW := math.Min(1.35, W*0.34)
	chimD := math.Min(1.25, L*0.24)
	chimX := -halfL - chimD*0.32
	chimZ := -W * 0.08
	chimTop := math.Max(cfg.chimneyHeight, eaveY+0.6)
	// Hearth base.
	hearthH := 1.05
	mats.stone.AddBox(chimX+0.25, hearthH*0.5, chimZ, chimD+0.55, hearthH, chimW+0.35)
	// Firebox cheeks and arch hood.
	hoodY0 := hearthH
	hoodY1 := eaveY * 0.92
	mats.stone.AddBox(chimX-0.18, (hoodY0+hoodY1)*0.5, chimZ, chimD*0.55, hoodY1-hoodY0, chimW)
	mats.stone.AddBox(chimX+0.22, (hoodY0+hoodY1)*0.5, chimZ-chimW*0.42, chimD*0.65, hoodY1-hoodY0, 0.24)
	mats.stone.AddBox(chimX+0.22, (hoodY0+hoodY1)*0.5, chimZ+chimW*0.42, chimD*0.65, hoodY1-hoodY0, 0.24)
	// Chimney stack rising to chimTop.
	stackH := chimTop - hoodY1
	if stackH > 0.2 {
		mats.stone.AddBox(chimX-0.06, hoodY1+stackH*0.5, chimZ, chimD*0.74, stackH, chimW*0.78)
		// Corbelled stone chimney crown.
		mats.stone.AddBox(chimX-0.06, chimTop-0.11, chimZ, chimD*0.92, 0.22, chimW*0.94)
		// Chimney flue iron spark arrestor cap.
		mats.iron.AddBox(chimX-0.06, chimTop+0.03, chimZ, chimD*0.62, 0.06, chimW*0.64)
	}

	// Glowing coal forge bed & iron grate inside the hearth.
	forgeX := chimX + 0.30
	forgeY := hearthH + 0.04
	mats.iron.AddBox(forgeX, hearthH+0.02, chimZ, chimD*0.58, 0.05, chimW*0.68)
	msmtAddEmberBed(mats.glow, forgeX, forgeY, chimZ, chimD*0.48, chimW*0.56, 14, rng)

	// Leather & oak bellows feeding the forge.
	msmtAddBellows(mats.wood, mats.iron, forgeX+0.55, hearthH+0.22, chimZ-chimW*0.52, -0.35, 0.92)

	// Open lean-to forging porch in front (+Z) if enabled.
	porchD := math.Min(2.3, W*0.52)
	porchZ0 := halfW
	porchZ1 := halfW + porchD
	if cfg.porch {
		// Flagstone porch apron grounded at Y=0.
		mats.stone.AddBox(0, plinthH*0.42, porchZ0+porchD*0.5, L+0.28, plinthH*0.84, porchD+0.12)
		// Porch timber posts and eave beam.
		postH := H * 0.78
		postY := plinthH*0.84 + postH*0.5
		postXs := []float64{-halfL + 0.22, -halfL * 0.32, halfL * 0.32, halfL - 0.22}
		for _, px := range postXs {
			mats.wood.AddBox(px, postY, porchZ1-0.18, 0.16, postH, 0.16)
			// Stone post plinths.
			mats.stone.AddBox(px, plinthH*0.84+0.12, porchZ1-0.18, 0.26, 0.24, 0.26)
			// Diagonal knee braces.
			mats.wood.addAxisCylinder(
				msmtVec3{px, plinthH*0.84 + postH - 0.55, porchZ1 - 0.18},
				msmtVec3{px, plinthH*0.84 + postH - 0.08, porchZ1 - 0.65},
				0.055, 0.055, 6, true, true,
			)
		}
		mats.wood.AddBox(0, plinthH*0.84+postH, porchZ1-0.18, L+0.30, 0.16, 0.18)
		// Lean-to porch roof sloping down from main eave to porch posts.
		highY := eaveY - 0.12
		lowY := plinthH*0.84 + postH + 0.08
		msmtAddLeanToRoof(mats.roof, mats.wood, 0, highY, lowY, porchZ0-0.1, porchZ1+0.25, L+0.56, 0.12)

		// Horned iron anvil on oak stump under the forging porch.
		anvilX := -halfL*0.24 + (rng.Float64()-0.5)*0.16
		anvilZ := porchZ0 + porchD*0.48
		msmtAddAnvil(mats.iron, mats.wood, mats.stone, anvilX, plinthH*0.84, anvilZ, 1.0, cfg.segments, "stump")

		// Wooden quench barrel with iron hoops next to the anvil.
		barrelX := anvilX + 1.05
		barrelZ := porchZ0 + porchD*0.38
		msmtAddQuenchBarrel(mats.wood, mats.iron, mats.glow, barrelX, plinthH*0.84, barrelZ, 0.34, 0.78, cfg.segments, "barrel")

		// Weapon rack with forged blades on the right side of the porch.
		msmtAddWeaponRack(mats.wood, mats.iron, halfL*0.58, plinthH*0.84, porchZ0+0.45, 0.0, 4)

		// Hanging iron horseshoe sign suspended from a front-right porch bracket.
		msmtAddHorseshoeSign(mats.wood, mats.iron, halfL-0.22, plinthH*0.84+postH-0.18, porchZ1-0.18, cfg.segments)
	} else {
		// Place anvil, quench barrel, and horseshoe sign directly along the front apron.
		msmtAddAnvil(mats.iron, mats.wood, mats.stone, -halfL*0.22, 0, halfW+0.72, 1.0, cfg.segments, "stump")
		msmtAddQuenchBarrel(mats.wood, mats.iron, mats.glow, halfL*0.24, 0, halfW+0.68, 0.34, 0.78, cfg.segments, "barrel")
		msmtAddHorseshoeSign(mats.wood, mats.iron, halfL-0.25, eaveY-0.35, halfW+0.05, cfg.segments)
	}
}

// --- Preset 2: Dwarven Subterranean Rune-Forge Hall ---

func msmtBuildDwarven(cfg msmtNormalizedOpts, rng *msmtRNG, mats msmtMaterials) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plinthH := 0.36
	halfL, halfW := L*0.5, W*0.5
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	ridgeH := (halfW * 0.62) * math.Tan(pitchRad)
	eaveY := plinthH + H

	// Stepped carved basalt dais grounded at Y=0.
	mats.stone.AddBox(0, plinthH*0.25, 0, L+0.60, plinthH*0.5, W+0.60)
	mats.stone.AddBox(0, plinthH*0.75, 0, L+0.20, plinthH*0.5, W+0.20)

	// Thick subterranean alcove back and side walls with beveled buttresses.
	wallT := 0.42
	mats.stone.AddBox(0, plinthH+H*0.5, -halfW+wallT*0.5, L, H, wallT)
	mats.stone.AddBox(-halfL+wallT*0.5, plinthH+H*0.5, 0, wallT, H, W)
	mats.stone.AddBox(halfL-wallT*0.5, plinthH+H*0.5, 0, wallT, H, W)

	// Heavy geometric rune pillars flanking the open front & along the walls.
	pillarW := 0.46
	pillarCoords := [][2]float64{
		{-halfL + pillarW*0.5, halfW - pillarW*0.5},
		{halfL - pillarW*0.5, halfW - pillarW*0.5},
		{-halfL + pillarW*0.5, 0},
		{halfL - pillarW*0.5, 0},
		{-halfL * 0.42, -halfW + wallT + 0.16},
		{halfL * 0.42, -halfW + wallT + 0.16},
	}
	for _, pc := range pillarCoords {
		px, pz := pc[0], pc[1]
		// Stepped base, shaft, capital.
		mats.stone.AddBox(px, plinthH+0.18, pz, pillarW*1.28, 0.36, pillarW*1.28)
		mats.stone.AddBox(px, plinthH+H*0.5, pz, pillarW, H-0.5, pillarW)
		mats.stone.AddBox(px, eaveY-0.18, pz, pillarW*1.32, 0.36, pillarW*1.32)
		// Glowing vertical geometric rune inlay strip on pillar face.
		mats.glow.AddBox(px, plinthH+H*0.52, pz+pillarW*0.51, 0.08, H*0.52, 0.03)
		// Forged bronze/iron collar rings around pillar.
		mats.iron.AddBox(px, plinthH+0.42, pz, pillarW*1.08, 0.08, pillarW*1.08)
		mats.iron.AddBox(px, eaveY-0.42, pz, pillarW*1.08, 0.08, pillarW*1.08)
	}

	// Monumental stepped trapezoidal dwarven roof / architrave.
	mats.stone.AddBox(0, eaveY+0.18, 0, L+0.36, 0.36, W+0.36)
	msmtAddGableRoof(mats.roof, mats.iron, 0, eaveY+0.34, 0, L+0.1, W+0.1, cfg.roofPitch*0.65, 0.25, 0.25, 0.22)
	// Crown frieze cap.
	mats.roof.AddBox(0, eaveY+0.34+ridgeH*0.65, 0, L+0.20, 0.26, W*0.36)

	// Twin exhaust chimney towers at the back wall reaching chimneyHeight.
	chimTop := math.Max(cfg.chimneyHeight, eaveY+0.8)
	for _, sx := range []float64{-1, 1} {
		cx := sx * (halfL * 0.48)
		cz := -halfW + 0.22
		stackH := chimTop - eaveY
		if stackH > 0.2 {
			mats.stone.AddBox(cx, eaveY+stackH*0.5, cz, 0.88, stackH, 0.88)
			mats.iron.AddBox(cx, chimTop-0.14, cz, 1.02, 0.16, 1.02)
			mats.glow.AddBox(cx, chimTop-0.36, cz+0.45, 0.42, 0.10, 0.04)
		}
	}

	// Monumental twin-trough magma forge centered against the back wall.
	forgeZ := -halfW + wallT + 0.72
	forgeW := math.Min(2.8, L*0.54)
	mats.stone.AddBox(0, plinthH+0.48, forgeZ, forgeW, 0.96, 1.15)
	// Twin magma troughs with stone divider and glowing lava fill.
	troughW := forgeW*0.42 - 0.08
	for _, sx := range []float64{-1, 1} {
		tx := sx * (forgeW * 0.24)
		mats.iron.AddBox(tx, plinthH+0.98, forgeZ, troughW+0.08, 0.08, 0.88)
		mats.glow.AddBox(tx, plinthH+1.00, forgeZ, troughW-0.06, 0.08, 0.72)
		msmtAddEmberBed(mats.glow, tx, plinthH+1.04, forgeZ, troughW-0.12, 0.60, 8, rng)
	}
	// Carved dwarven flue hood above the magma forge.
	mats.iron.AddBox(0, plinthH+2.15, forgeZ-0.08, forgeW*0.92, 0.48, 0.96)
	mats.stone.AddBox(0, plinthH+2.65, forgeZ-0.18, forgeW*0.72, 0.62, 0.76)

	// Heavy overhead iron chain hoist beam spanning across the alcove.
	hoistY := eaveY - 0.35
	mats.iron.AddBox(0, hoistY, 0.2, L-0.4, 0.20, 0.20)
	// Hoist trolley & vertical iron chain links.
	trolleyX := 0.35 + (rng.Float64()-0.5)*0.20
	mats.iron.AddBox(trolleyX, hoistY-0.14, 0.2, 0.42, 0.22, 0.34)
	chainBottom := plinthH + 1.45
	linkStep := 0.16
	for ly := hoistY - 0.28; ly > chainBottom; ly -= linkStep {
		mats.iron.AddTorus(trolleyX, ly, 0.2, 0.06, 0.022, 8, 6, 0)
	}
	// Heavy forged iron hook at chain bottom.
	mats.iron.addArcTube(trolleyX, chainBottom-0.10, 0.2, 0.12, 0.032, -math.Pi*1.15, math.Pi*0.25, 10, 6)

	// Oversized dwarven anvil on carved basalt pedestal in the center.
	msmtAddAnvil(mats.iron, mats.wood, mats.stone, -0.35, plinthH, 0.25, 1.32, cfg.segments, "basalt")

	// Timber tool chest & iron cooling trough.
	mats.wood.AddBox(halfL*0.56, plinthH+0.32, 0.4, 0.92, 0.64, 0.56)
	mats.iron.AddBox(halfL*0.56, plinthH+0.65, 0.4, 0.96, 0.06, 0.60)
	msmtAddQuenchBarrel(mats.wood, mats.iron, mats.glow, -halfL*0.55, plinthH, 0.55, 0.40, 0.76, cfg.segments, "trough")

	// Optional front subterranean terrace / porch with rune braziers.
	if cfg.porch {
		apronD := math.Min(1.9, W*0.42)
		apronZ := halfW + apronD*0.5
		mats.stone.AddBox(0, plinthH*0.35, apronZ, L+0.30, plinthH*0.70, apronD)
		// Two glowing rune braziers flanking the entrance steps.
		for _, sx := range []float64{-1, 1} {
			bx := sx * (halfL - 0.55)
			bz := halfW + apronD - 0.45
			mats.stone.AddCylinder(bx, plinthH*0.70, bz, 0.36, 0.26, 0.72, 8, true, true)
			mats.iron.AddCylinder(bx, plinthH*0.70+0.72, bz, 0.28, 0.42, 0.24, 8, true, true)
			msmtAddEmberBed(mats.glow, bx, plinthH*0.70+0.94, bz, 0.45, 0.45, 6, rng)
		}
	}
}

// --- Preset 3: Japanese Katana Swordsmith Pavilion ---

func msmtBuildJapanese(cfg msmtNormalizedOpts, rng *msmtRNG, mats msmtMaterials) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plinthH := 0.26
	halfL, halfW := L*0.5, W*0.5
	eaveY := plinthH + H

	// Dressed river-stone foundation platform.
	mats.stone.AddBox(0, plinthH*0.5, 0, L+0.44, plinthH, W+0.44)
	// Raised wooden engawa floor inside back half, packed earthen/stone forging floor in front.
	mats.wood.AddBox(0, plinthH+0.06, -halfW*0.38, L-0.36, 0.12, W*0.52)

	// Open-air dark timber pavilion posts (4x2 colonnade) with stone foundation pads.
	postCountX := 4
	for i := 0; i < postCountX; i++ {
		t := float64(i) / float64(postCountX-1)
		px := -halfL + 0.24 + t*(L-0.48)
		for _, sz := range []float64{-1, 1} {
			pz := sz * (halfW - 0.24)
			mats.stone.AddCylinder(px, plinthH, pz, 0.18, 0.14, 0.14, 8, true, true)
			mats.wood.AddBox(px, plinthH+0.14+(H-0.14)*0.5, pz, 0.18, H-0.14, 0.18)
		}
	}
	// Back shoji/plaster screen wall & dark timber wainscoting.
	mats.wood.AddBox(0, plinthH+0.55, -halfW+0.20, L-0.44, 1.10, 0.14)
	mats.stone.AddBox(0, plinthH+1.10+(H-1.10)*0.5, -halfW+0.20, L-0.48, H-1.10, 0.10)
	// Horizontal tie beams (nuki) and eaves lintels.
	for _, by := range []float64{eaveY - 0.12, eaveY - 0.56} {
		mats.wood.AddBox(0, by, halfW-0.24, L+0.24, 0.14, 0.16)
		mats.wood.AddBox(0, by, -halfW+0.24, L+0.24, 0.14, 0.16)
		mats.wood.AddBox(-halfL+0.24, by, 0, 0.16, 0.14, W+0.24)
		mats.wood.AddBox(halfL-0.24, by, 0, 0.16, 0.14, W+0.24)
	}

	// Wide overhanging tiled kawara roof with upturned eaves & prominent ridge tiles.
	overX, overZ := 0.85, 0.82
	msmtAddGableRoof(mats.roof, mats.wood, 0, eaveY, 0, L, W, cfg.roofPitch*0.85, overX, overZ, 0.16)
	// Decorative tile ridge finial (onigawara) at both ends.
	pitchRad := (cfg.roofPitch * 0.85) * math.Pi / 180.0
	ridgeY := eaveY + (halfW+overZ)*math.Tan(pitchRad)
	mats.roof.AddBox(0, ridgeY+0.14, 0, L+overX*2+0.14, 0.24, 0.28)
	for _, sx := range []float64{-1, 1} {
		mats.roof.AddBox(sx*(halfL+overX+0.04), ridgeY+0.28, 0, 0.18, 0.36, 0.34)
	}

	// Smoke-vent monitor / clay flue rising to chimneyHeight.
	chimTop := math.Max(cfg.chimneyHeight, ridgeY+0.55)
	flueX := -halfL * 0.32
	flueZ := -halfW * 0.22
	flueH := chimTop - ridgeY + 0.45
	mats.stone.AddBox(flueX, ridgeY-0.45+flueH*0.5, flueZ, 0.82, flueH, 0.78)
	// Little tiled rain hood over the smoke vent.
	mats.roof.AddBox(flueX, chimTop-0.06, flueZ, 1.18, 0.12, 1.12)

	// Clay tatara charcoal hearth (hodo) with glowing charcoal bed and wooden box bellows (fuigo).
	hearthX := flueX
	hearthZ := flueZ + 0.15
	mats.stone.AddBox(hearthX, plinthH+0.34, hearthZ, 1.48, 0.68, 1.08)
	mats.stone.AddBox(hearthX, plinthH+0.78, hearthZ-0.38, 1.48, 0.34, 0.24)
	msmtAddEmberBed(mats.glow, hearthX, plinthH+0.70, hearthZ+0.06, 0.96, 0.56, 16, rng)
	// Wooden box bellows (fuigo) next to the hearth with iron handle.
	mats.wood.AddBox(hearthX+1.06, plinthH+0.36, hearthZ, 0.62, 0.54, 0.74)
	mats.iron.addAxisCylinder(
		msmtVec3{hearthX + 1.37, plinthH + 0.42, hearthZ},
		msmtVec3{hearthX + 1.66, plinthH + 0.42, hearthZ},
		0.025, 0.025, 8, true, true,
	)

	// Upright hardwood hammer block & rectangular Japanese kanatoko anvil.
	anvilX := 0.28 + (rng.Float64()-0.5)*0.14
	anvilZ := halfW * 0.24
	msmtAddAnvil(mats.iron, mats.wood, mats.stone, anvilX, plinthH, anvilZ, 0.95, cfg.segments, "japanese")

	// Bamboo & dark timber water quenching trough (mizubune).
	msmtAddQuenchBarrel(mats.wood, mats.iron, mats.glow, halfL*0.48, plinthH, halfW*0.26, 0.38, 0.72, cfg.segments, "bamboo")

	// Katana sword display & cooling rack on the engawa.
	msmtAddWeaponRack(mats.wood, mats.iron, halfL*0.44, plinthH+0.12, -halfW*0.36, 0.0, 3)

	// Optional front gravel/stone stepping veranda (porch).
	if cfg.porch {
		porchD := math.Min(1.75, W*0.40)
		mats.stone.AddBox(0, plinthH*0.35, halfW+porchD*0.5, L+0.36, plinthH*0.70, porchD)
		// Stone lantern (toro) at the corner of the veranda.
		lx, lz := -halfL+0.35, halfW+porchD-0.42
		mats.stone.AddCylinder(lx, plinthH*0.70, lz, 0.26, 0.16, 0.20, 6, true, true)
		mats.stone.AddCylinder(lx, plinthH*0.70+0.20, lz, 0.11, 0.10, 0.68, 6, true, true)
		mats.stone.AddBox(lx, plinthH*0.70+0.96, lz, 0.34, 0.10, 0.34)
		mats.glow.AddBox(lx, plinthH*0.70+1.14, lz, 0.20, 0.24, 0.20)
		mats.stone.AddCylinder(lx, plinthH*0.70+1.26, lz, 0.36, 0.04, 0.24, 6, true, true)
	}
}

// --- Preset 4: Wild West Frontier Farrier & Wheelwright Barn ---

func msmtBuildFrontier(cfg msmtNormalizedOpts, rng *msmtRNG, mats msmtMaterials) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plinthH := 0.20
	wallT := 0.22
	halfL, halfW := L*0.5, W*0.5
	eaveY := plinthH + H
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	ridgeH := (halfW + 0.30) * math.Tan(pitchRad)

	// Packed timber sill & stone pad foundation.
	mats.stone.AddBox(0, plinthH*0.5, 0, L+0.24, plinthH, W+0.24)

	// Weathered vertical planked barn walls.
	mats.wood.AddBox(0, plinthH+H*0.5, -halfW+wallT*0.5, L, H, wallT)
	mats.wood.AddBox(-halfL+wallT*0.5, plinthH+H*0.5, 0, wallT, H, W)
	mats.wood.AddBox(halfL-wallT*0.5, plinthH+H*0.5, 0, wallT, H, W)

	// Front wall with wide open double barn doorway.
	doorW := math.Min(2.4, L*0.42)
	doorH := math.Min(2.45, H*0.84)
	sideW := (L - doorW) * 0.5
	if sideW > 0.15 {
		mats.wood.AddBox(-halfL+sideW*0.5, plinthH+H*0.5, halfW-wallT*0.5, sideW, H, wallT)
		mats.wood.AddBox(halfL-sideW*0.5, plinthH+H*0.5, halfW-wallT*0.5, sideW, H, wallT)
	}
	if H-doorH > 0.12 {
		mats.wood.AddBox(0, plinthH+doorH+(H-doorH)*0.5, halfW-wallT*0.5, doorW, H-doorH, wallT)
	}

	// Open double barn doors swung outward with X-bracing and iron strap hinges.
	leafW := doorW * 0.48
	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (doorW * 0.5)
		hingeZ := halfW
		angle := sx * 0.92 // swung wide open
		ux := msmtVec3{math.Cos(angle), 0, -math.Sin(angle)}
		uz := msmtVec3{math.Sin(angle), 0, math.Cos(angle)}
		uy := msmtVec3{0, 1, 0}
		// Leaf center offset outward from hinge.
		dir := -sx
		center := msmtVec3{
			hingeX + ux.x*(dir*leafW*0.5),
			plinthH + doorH*0.5,
			hingeZ + ux.z*(dir*leafW*0.5),
		}
		mats.wood.AddOrientedBox(center, ux, uy, uz, leafW, doorH-0.06, 0.08)
		// Iron strap hinges near top and bottom of each door leaf.
		for _, hy := range []float64{plinthH + 0.45, plinthH + doorH - 0.45} {
			hCenter := msmtVec3{
				hingeX + ux.x*(dir*leafW*0.32),
				hy,
				hingeZ + ux.z*(dir*leafW*0.32),
			}
			mats.iron.AddOrientedBox(hCenter, ux, uy, uz, leafW*0.55, 0.08, 0.11)
		}
	}

	// Western false-front wooden parapet signboard above the front eave.
	parapetH := math.Min(1.25, ridgeH*0.85+0.35)
	mats.wood.AddBox(0, eaveY+parapetH*0.5, halfW-0.12, L+0.12, parapetH, 0.18)
	mats.wood.AddBox(0, eaveY+parapetH+0.07, halfW-0.12, L+0.26, 0.14, 0.24)
	// Iron horseshoe emblem mounted on the false-front parapet.
	mats.iron.addArcTube(0, eaveY+parapetH*0.52, halfW+0.02, 0.34, 0.045, -math.Pi*0.25, math.Pi*1.25, cfg.segments, 8)

	// Gable infill walls & weathered planked shingle roof.
	msmtAddGableTriangle(mats.wood, -halfL+wallT*0.5, eaveY, 0, W-0.08, ridgeH, wallT*0.85, true)
	msmtAddGableTriangle(mats.wood, halfL-wallT*0.5, eaveY, 0, W-0.08, ridgeH, wallT*0.85, true)
	msmtAddGableRoof(mats.roof, mats.wood, 0, eaveY, 0, L, W, cfg.roofPitch, 0.32, 0.34, 0.13)

	// Tall red-brick forge chimney on the right (+X) side reaching chimneyHeight.
	chimTop := math.Max(cfg.chimneyHeight, eaveY+0.6)
	chimX := halfL + 0.36
	chimZ := -W * 0.12
	mats.stone.AddBox(chimX-0.12, 0.52, chimZ, 1.15, 1.04, 1.24)
	mats.stone.AddBox(chimX, 1.04+(chimTop-1.04)*0.5, chimZ, 0.78, chimTop-1.04, 0.84)
	mats.stone.AddBox(chimX, chimTop-0.10, chimZ, 0.94, 0.20, 1.00)
	// Iron chimney cap & glowing brick hearth box.
	mats.iron.AddBox(chimX, chimTop+0.04, chimZ, 0.64, 0.08, 0.70)
	msmtAddEmberBed(mats.glow, chimX-0.36, 1.08, chimZ, 0.56, 0.74, 12, rng)

	// Leaning spoked wagon wheels against the front-left barn wall.
	wheelR := 0.56
	msmtAddWagonWheel(mats.wood, mats.iron, -halfL+0.88, wheelR*math.Cos(0.22)+0.03, halfW+0.26, wheelR, 0.22, 8, cfg.segments)
	wheelR2 := wheelR * 0.86
	msmtAddWagonWheel(mats.wood, mats.iron, -halfL+1.45, wheelR2*math.Cos(0.24)+0.03, halfW+0.24, wheelR2, 0.24, 8, cfg.segments)

	// Farrier anvil & water barrel inside/near the open doorway.
	msmtAddAnvil(mats.iron, mats.wood, mats.stone, 0.18+(rng.Float64()-0.5)*0.12, plinthH, halfW*0.35, 0.95, cfg.segments, "stump")
	msmtAddQuenchBarrel(mats.wood, mats.iron, mats.glow, -0.78, plinthH, halfW*0.30, 0.32, 0.74, cfg.segments, "barrel")

	// Optional front porch awning & timber hitching post.
	if cfg.porch {
		porchD := math.Min(2.0, W*0.44)
		mats.wood.AddBox(0, plinthH*0.42, halfW+porchD*0.5, L+0.16, plinthH*0.84, porchD)
		// Awning posts and lean-to roof.
		postH := H * 0.76
		for _, px := range []float64{-halfL + 0.18, halfL - 0.18} {
			mats.wood.AddBox(px, plinthH*0.84+postH*0.5, halfW+porchD-0.16, 0.15, postH, 0.15)
		}
		msmtAddLeanToRoof(mats.roof, mats.wood, 0, eaveY-0.18, plinthH*0.84+postH+0.05, halfW-0.08, halfW+porchD+0.20, L+0.34, 0.10)

		// Hitching post out front on the right side.
		hx := halfL - 0.85
		hz := halfW + porchD + 0.55
		mats.wood.AddCylinder(hx-0.75, 0, hz, 0.08, 0.075, 1.08, 8, true, true)
		mats.wood.AddCylinder(hx+0.75, 0, hz, 0.08, 0.075, 1.08, 8, true, true)
		mats.wood.addAxisCylinder(
			msmtVec3{hx - 0.92, 0.96, hz},
			msmtVec3{hx + 0.92, 0.96, hz},
			0.055, 0.055, 8, true, true,
		)
		// Iron tie rings on the hitching post.
		mats.iron.AddTorus(hx-0.32, 0.96, hz+0.05, 0.06, 0.014, 10, 6, 2)
		mats.iron.AddTorus(hx+0.32, 0.96, hz+0.05, 0.06, 0.014, 10, 6, 2)
	}
}

// --- Preset 5: Fantasy Arcane Weapon-Enchanter Smithy ---

func msmtBuildArcane(cfg msmtNormalizedOpts, rng *msmtRNG, mats msmtMaterials) {
	L, W, H := cfg.length, cfg.width, cfg.height
	plinthH := 0.30
	halfL, halfW := L*0.5, W*0.5
	eaveY := plinthH + H
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	ridgeH := (halfW + 0.35) * math.Tan(pitchRad)

	// Stepped ornate octagonal/chamfered stone foundation platform.
	mats.stone.AddBox(0, plinthH*0.30, 0, L+0.50, plinthH*0.60, W+0.50)
	mats.stone.AddBox(0, plinthH*0.80, 0, L+0.18, plinthH*0.40, W+0.18)

	// Ornate stone walls with bronze pilasters and arched front opening.
	wallT := 0.30
	mats.stone.AddBox(0, plinthH+H*0.5, -halfW+wallT*0.5, L, H, wallT)
	mats.stone.AddBox(-halfL+wallT*0.5, plinthH+H*0.5, 0, wallT, H, W)
	mats.stone.AddBox(halfL-wallT*0.5, plinthH+H*0.5, 0, wallT, H, W)

	// Bronze corner pilasters & arcane cornice trim.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfL - 0.12)
			pz := sz * (halfW - 0.12)
			mats.iron.AddCylinder(px, plinthH, pz, 0.18, 0.16, H, 8, true, true)
			mats.iron.AddBox(px, eaveY-0.12, pz, 0.42, 0.24, 0.42)
			// Glowing arcane crystal finial atop each corner.
			mats.glow.AddCrystal(px, eaveY+0.02, pz, 0.10, 0.34, 6)
		}
	}
	// Carved mahogany/timber trim bands & roof trusses.
	mats.wood.AddBox(0, eaveY-0.14, halfW-0.14, L+0.16, 0.20, 0.22)
	mats.wood.AddBox(0, eaveY-0.14, -halfW+0.14, L+0.16, 0.20, 0.22)

	// Steep arcane pitched roof with bronze ridge cresting.
	msmtAddGableTriangle(mats.stone, -halfL+wallT*0.5, eaveY, 0, W-0.1, ridgeH, wallT*0.82, true)
	msmtAddGableTriangle(mats.stone, halfL-wallT*0.5, eaveY, 0, W-0.1, ridgeH, wallT*0.82, true)
	msmtAddGableRoof(mats.roof, mats.iron, 0, eaveY, 0, L, W, cfg.roofPitch, 0.40, 0.40, 0.16)

	// Tall arcane resonance spire / chimney rising from the back hearth to chimneyHeight.
	chimTop := math.Max(cfg.chimneyHeight, eaveY+ridgeH+0.6)
	chimX := 0.0
	chimZ := -halfW + 0.15
	spireH := chimTop - eaveY
	mats.stone.AddCylinder(chimX, eaveY-0.4, chimZ, 0.62, 0.38, spireH+0.1, 8, true, true)
	mats.iron.AddTorus(chimX, chimTop-0.55, chimZ, 0.48, 0.055, cfg.segments, 8, 1)
	mats.glow.AddCrystal(chimX, chimTop-0.42, chimZ, 0.22, 0.42, 6)

	// Glowing blue/violet crystal forge hearth against the back wall.
	hearthZ := -halfW + wallT + 0.68
	mats.stone.AddCylinder(0, plinthH, hearthZ, 0.92, 0.84, 0.88, 8, true, true)
	mats.iron.AddTorus(0, plinthH+0.88, hearthZ, 0.86, 0.06, cfg.segments, 8, 1)
	// Cluster of glowing arcane forge crystals erupting from the hearth.
	mats.glow.AddCrystal(0, plinthH+0.86, hearthZ, 0.24, 0.86, 6)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.Float64()*0.25
		cr := 0.42
		mats.glow.AddCrystal(math.Cos(ang)*cr, plinthH+0.84, hearthZ+math.Sin(ang)*cr, 0.12, 0.42+rng.Float64()*0.22, 6)
	}

	// Ornate bronze-and-stone enchanting anvil in the center + hovering glowing rune ring above it!
	anvilX := 0.0
	anvilZ := 0.35
	msmtAddAnvil(mats.iron, mats.wood, mats.stone, anvilX, plinthH, anvilZ, 1.08, cfg.segments, "arcane")
	// Hovering glowing rune ring suspended above the anvil face.
	ringY := plinthH + 1.85
	mats.glow.AddTorus(anvilX, ringY, anvilZ, 0.72, 0.045, cfg.segments, 8, 1)
	mats.iron.AddTorus(anvilX, ringY, anvilZ, 0.80, 0.025, cfg.segments, 6, 1)
	// Orbiting miniature crystal shards around the rune ring.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		mats.glow.AddCrystal(anvilX+math.Cos(ang)*0.72, ringY+0.04, anvilZ+math.Sin(ang)*0.72, 0.065, 0.22, 6)
	}

	// Crystal quench basin on the right & enchanted weapon rack on the left.
	msmtAddQuenchBarrel(mats.wood, mats.iron, mats.glow, halfL*0.52, plinthH, 0.45, 0.44, 0.84, cfg.segments, "crystal")
	msmtAddWeaponRack(mats.wood, mats.iron, -halfL*0.52, plinthH, 0.35, 0.25, 3)

	// Optional front enchanting portico (porch).
	if cfg.porch {
		porchD := math.Min(2.0, W*0.44)
		mats.stone.AddBox(0, plinthH*0.35, halfW+porchD*0.5, L*0.86, plinthH*0.70, porchD)
		// Twin arcane obelisk pillars framing the portico.
		for _, sx := range []float64{-1, 1} {
			px := sx * (halfL * 0.62)
			pz := halfW + porchD - 0.35
			mats.stone.AddCylinder(px, plinthH*0.70, pz, 0.24, 0.18, H*0.74, 8, true, true)
			mats.iron.AddTorus(px, plinthH*0.70+H*0.74, pz, 0.24, 0.04, cfg.segments, 6, 1)
			mats.glow.AddCrystal(px, plinthH*0.70+H*0.74+0.02, pz, 0.14, 0.44, 6)
		}
		// Floating glowing archway beam connecting the portico pillars.
		mats.iron.AddBox(0, plinthH*0.70+H*0.72, halfW+porchD-0.35, halfL*1.24, 0.16, 0.20)
	}
}

// --- Shared Architectural & Workshop Sub-Assemblies ---

func msmtAddAnvil(iron, wood, stone *msmtSubmesh, cx, y0, cz, scale float64, segs int, pedestal string) {
	pedH := 0.56 * scale
	switch pedestal {
	case "basalt":
		stone.AddCylinder(cx, y0, cz, 0.44*scale, 0.38*scale, pedH, 6, true, true)
		iron.AddCylinder(cx, y0+pedH-0.06*scale, cz, 0.40*scale, 0.40*scale, 0.06*scale, 6, true, true)
	case "japanese":
		wood.AddBox(cx, y0+pedH*0.5, cz, 0.44*scale, pedH, 0.44*scale)
		iron.AddBox(cx, y0+pedH+0.16*scale, cz, 0.32*scale, 0.32*scale, 0.28*scale)
		return
	case "arcane":
		stone.AddCylinder(cx, y0, cz, 0.42*scale, 0.34*scale, pedH, 8, true, true)
		iron.AddTorus(cx, y0+pedH*0.5, cz, 0.39*scale, 0.03*scale, segs, 6, 1)
	default: // oak stump
		wood.AddCylinder(cx, y0, cz, 0.36*scale, 0.31*scale, pedH, segs, true, true)
		iron.AddTorus(cx, y0+pedH*0.25, cz, 0.345*scale, 0.018*scale, segs, 6, 1)
		iron.AddTorus(cx, y0+pedH*0.78, cz, 0.322*scale, 0.018*scale, segs, 6, 1)
	}

	// Horned forged iron anvil body.
	ay := y0 + pedH
	// Stepped feet & base.
	iron.AddBox(cx, ay+0.05*scale, cz, 0.52*scale, 0.10*scale, 0.28*scale)
	// Narrow waist.
	iron.AddBox(cx, ay+0.16*scale, cz, 0.34*scale, 0.14*scale, 0.18*scale)
	// Broad top working face.
	iron.AddBox(cx, ay+0.28*scale, cz, 0.54*scale, 0.12*scale, 0.24*scale)
	// Tapered conical horn extending in +X.
	iron.addAxisCylinder(
		msmtVec3{cx + 0.24*scale, ay + 0.28*scale, cz},
		msmtVec3{cx + 0.62*scale, ay + 0.29*scale, cz},
		0.10*scale, 0.018*scale, msmtMaxInt(8, segs/2), true, true,
	)
	// Forging hammer resting diagonally on the anvil face.
	wood.addAxisCylinder(
		msmtVec3{cx - 0.14*scale, ay + 0.36*scale, cz - 0.08*scale},
		msmtVec3{cx + 0.18*scale, ay + 0.36*scale, cz + 0.14*scale},
		0.018*scale, 0.020*scale, 8, true, true,
	)
	iron.AddBox(cx+0.14*scale, ay+0.38*scale, cz+0.11*scale, 0.14*scale, 0.07*scale, 0.07*scale)
}

func msmtAddQuenchBarrel(wood, iron, glow *msmtSubmesh, cx, y0, cz, r, h float64, segs int, style string) {
	switch style {
	case "bamboo":
		// Rectangular timber/bamboo water trough on trestle legs.
		wood.AddBox(cx-0.36, y0+0.18, cz, 0.10, 0.36, 0.44)
		wood.AddBox(cx+0.36, y0+0.18, cz, 0.10, 0.36, 0.44)
		wood.AddBox(cx, y0+0.48, cz, 1.04, 0.32, 0.48)
		iron.AddBox(cx, y0+0.64, cz, 1.06, 0.04, 0.50)
		// Bamboo feed spout pipe.
		wood.addAxisCylinder(
			msmtVec3{cx - 0.55, y0 + 0.92, cz - 0.25},
			msmtVec3{cx - 0.28, y0 + 0.72, cz},
			0.035, 0.035, 8, true, true,
		)
	case "crystal":
		// Ornate bronze-rimmed crystal quench basin with glowing liquid.
		iron.AddCylinder(cx, y0, cz, r*0.72, r*0.58, h*0.45, 8, true, true)
		iron.AddCylinder(cx, y0+h*0.45, cz, r*0.62, r*1.05, h*0.55, 8, true, true)
		glow.AddCylinder(cx, y0+h*0.88, cz, r*0.88, r*0.88, 0.08, 8, true, true)
	case "trough":
		// Heavy iron-bound dwarven quenching trough.
		wood.AddBox(cx, y0+h*0.5, cz, r*2.4, h, r*1.5)
		iron.AddBox(cx, y0+h*0.2, cz, r*2.48, 0.07, r*1.58)
		iron.AddBox(cx, y0+h*0.84, cz, r*2.48, 0.07, r*1.58)
	default:
		// Staved oak barrel with subtle bulge and 3 iron hoops.
		midH := h * 0.5
		wood.AddCylinder(cx, y0, cz, r*0.88, r, midH, segs, true, false)
		wood.AddCylinder(cx, y0+midH, cz, r, r*0.88, midH, segs, false, true)
		for _, frac := range []float64{0.18, 0.50, 0.82} {
			hr := r * (1.0 - 0.12*math.Abs(frac-0.5)*2.0)
			iron.AddTorus(cx, y0+h*frac, cz, hr+0.012, 0.016, segs, 6, 1)
		}
	}
}

func msmtAddWeaponRack(wood, iron *msmtSubmesh, cx, y0, cz, yaw float64, count int) {
	ux := msmtVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	uy := msmtVec3{0, 1, 0}
	uz := msmtVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	rackW := 1.15
	rackH := 1.18

	pt := func(lx, ly, lz float64) msmtVec3 {
		return msmtVec3{
			cx + ux.x*lx + uz.x*lz,
			y0 + ly,
			cz + ux.z*lx + uz.z*lz,
		}
	}

	// Side A-frame legs and horizontal crossbars.
	for _, sx := range []float64{-1, 1} {
		wood.AddOrientedBox(pt(sx*rackW*0.46, rackH*0.5, 0), ux, uy, uz, 0.08, rackH, 0.10)
		wood.AddOrientedBox(pt(sx*rackW*0.46, 0.05, 0), ux, uy, uz, 0.12, 0.10, 0.46)
	}
	wood.AddOrientedBox(pt(0, 0.24, 0), ux, uy, uz, rackW, 0.08, 0.08)
	wood.AddOrientedBox(pt(0, rackH-0.22, 0), ux, uy, uz, rackW, 0.08, 0.08)

	// Forged swords resting vertically in the rack.
	if count < 1 {
		count = 1
	}
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		lx := -rackW*0.34 + t*(rackW*0.68)
		// Blade.
		iron.AddOrientedBox(pt(lx, 0.72, 0.04), ux, uy, uz, 0.055, 0.96, 0.018)
		// Crossguard.
		iron.AddOrientedBox(pt(lx, 1.22, 0.04), ux, uy, uz, 0.20, 0.035, 0.04)
		// Grip.
		wood.AddOrientedBox(pt(lx, 1.34, 0.04), ux, uy, uz, 0.032, 0.22, 0.032)
	}
}

func msmtAddBellows(wood, iron *msmtSubmesh, cx, cy, cz, yaw, scale float64) {
	ux := msmtVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	uy := msmtVec3{0, 1, 0}
	uz := msmtVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	pt := func(lx, ly, lz float64) msmtVec3 {
		return msmtVec3{
			cx + ux.x*lx + uz.x*lz,
			cy + ly,
			cz + ux.z*lx + uz.z*lz,
		}
	}
	// Timber stand & lower/upper bellows paddles.
	wood.AddOrientedBox(pt(0, -0.22*scale, 0), ux, uy, uz, 0.52*scale, 0.44*scale, 0.42*scale)
	wood.AddOrientedBox(pt(0, 0.04*scale, 0), ux, uy, uz, 0.78*scale, 0.06*scale, 0.54*scale)
	wood.AddOrientedBox(pt(0.04*scale, 0.28*scale, 0), ux, uy, uz, 0.72*scale, 0.06*scale, 0.50*scale)
	// Accordion leather body (dark timber/leather approximation).
	wood.AddOrientedBox(pt(0, 0.16*scale, 0), ux, uy, uz, 0.64*scale, 0.22*scale, 0.44*scale)
	// Iron tuyere nozzle pointing into the forge.
	iron.addAxisCylinder(pt(-0.36*scale, 0.12*scale, 0), pt(-0.78*scale, 0.08*scale, 0), 0.06*scale, 0.032*scale, 8, true, true)
}

func msmtAddHorseshoeSign(wood, iron *msmtSubmesh, x, y, z float64, segs int) {
	// Projecting wrought-iron bracket arm & brace.
	iron.AddBox(x+0.36, y, z+0.02, 0.74, 0.05, 0.05)
	iron.addAxisCylinder(msmtVec3{x, y - 0.36, z + 0.02}, msmtVec3{x + 0.42, y, z + 0.02}, 0.022, 0.022, 6, true, true)
	// Hanging chains.
	iron.addAxisCylinder(msmtVec3{x + 0.24, y, z + 0.02}, msmtVec3{x + 0.24, y - 0.22, z + 0.02}, 0.015, 0.015, 6, true, true)
	iron.addAxisCylinder(msmtVec3{x + 0.58, y, z + 0.02}, msmtVec3{x + 0.58, y - 0.22, z + 0.02}, 0.015, 0.015, 6, true, true)
	// Wooden signboard & iron horseshoe emblem on both faces.
	wood.AddBox(x+0.41, y-0.44, z+0.02, 0.56, 0.44, 0.05)
	iron.addArcTube(x+0.41, y-0.44, z+0.06, 0.15, 0.024, -math.Pi*0.25, math.Pi*1.25, msmtMaxInt(10, segs/2), 6)
	iron.addArcTube(x+0.41, y-0.44, z-0.02, 0.15, 0.024, -math.Pi*0.25, math.Pi*1.25, msmtMaxInt(10, segs/2), 6)
}

func msmtAddWagonWheel(wood, iron *msmtSubmesh, cx, cy, cz, r, leanRad float64, spokes, segs int) {
	// Wheel lies in local XY plane, tilted backward by leanRad around X.
	ux := msmtVec3{1, 0, 0}
	uy := msmtVec3{0, math.Cos(leanRad), -math.Sin(leanRad)}
	uz := msmtVec3{0, math.Sin(leanRad), math.Cos(leanRad)}

	pt := func(lx, ly, lz float64) msmtVec3 {
		return msmtVec3{
			cx + ux.x*lx + uy.x*ly + uz.x*lz,
			cy + ux.y*lx + uy.y*ly + uz.y*lz,
			cz + ux.z*lx + uy.z*ly + uz.z*lz,
		}
	}

	// Hub.
	wood.addAxisCylinder(pt(0, 0, -0.09), pt(0, 0, 0.09), 0.09, 0.09, msmtMaxInt(8, segs/2), true, true)
	iron.addAxisCylinder(pt(0, 0, -0.10), pt(0, 0, 0.10), 0.05, 0.05, msmtMaxInt(8, segs/2), true, true)

	// Spokes.
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(spokes)
		p0 := pt(0, 0, 0)
		p1 := pt(math.Cos(ang)*(r-0.05), math.Sin(ang)*(r-0.05), 0)
		wood.addAxisCylinder(p0, p1, 0.026, 0.022, 6, true, true)
	}

	// Wooden felloe rim segments & iron outer tire ring.
	rimSegs := msmtMaxInt(12, segs)
	for i := 0; i < rimSegs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(rimSegs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(rimSegs)
		p0 := pt(math.Cos(a0)*(r-0.04), math.Sin(a0)*(r-0.04), 0)
		p1 := pt(math.Cos(a1)*(r-0.04), math.Sin(a1)*(r-0.04), 0)
		wood.addAxisCylinder(p0, p1, 0.042, 0.042, 6, false, false)

		t0 := pt(math.Cos(a0)*r, math.Sin(a0)*r, 0)
		t1 := pt(math.Cos(a1)*r, math.Sin(a1)*r, 0)
		iron.addAxisCylinder(t0, t1, 0.024, 0.024, 6, false, false)
	}
}

func msmtAddEmberBed(glow *msmtSubmesh, cx, y, cz, sx, sz float64, count int, rng *msmtRNG) {
	// Base glowing coal bed slab.
	glow.AddBox(cx, y+0.04, cz, sx*0.86, 0.08, sz*0.86)
	// Scattered glowing coal lumps.
	for i := 0; i < count; i++ {
		ox := (rng.Float64() - 0.5) * sx * 0.78
		oz := (rng.Float64() - 0.5) * sz * 0.78
		r := 0.055 + rng.Float64()*0.055
		h := 0.06 + rng.Float64()*0.07
		glow.AddCylinder(cx+ox, y+0.04, cz+oz, r, r*0.45, h, 6, true, true)
	}
}

func msmtAddGableRoof(roof, trim *msmtSubmesh, cx, eaveY, cz, lengthX, widthZ, pitchDeg, overX, overZ, thickness float64) {
	pitchRad := pitchDeg * math.Pi / 180.0
	run := widthZ*0.5 + overZ
	rise := run * math.Tan(pitchRad)
	slopeLen := math.Hypot(run, rise)
	roofLenX := lengthX + overX*2

	// Two pitched roof slopes (+Z and -Z).
	for _, sz := range []float64{-1, 1} {
		// Slope goes from ridge (z=cz, y=eaveY+rise) down to eave (z=cz+sz*run, y=eaveY).
		dirZ := sz * run / slopeLen
		dirY := -rise / slopeLen
		uz := msmtVec3{0, dirY, dirZ}
		ux := msmtVec3{1, 0, 0}
		// Outward normal points upward and outward in Z.
		uy := msmtNormalizeVec(msmtCross(uz, ux))
		if uy.y < 0 {
			uy = msmtScale(uy, -1)
		}
		// Re-orthogonalize uz so (ux, uy, uz) is right-handed.
		uz = msmtNormalizeVec(msmtCross(ux, uy))

		mid := msmtVec3{
			cx,
			eaveY + rise*0.5 + uy.y*(thickness*0.5),
			cz + sz*run*0.5 + uy.z*(thickness*0.5),
		}
		roof.AddOrientedBox(mid, ux, uy, uz, roofLenX, thickness, slopeLen+0.08)
	}
	// Ridge beam cap.
	trim.AddBox(cx, eaveY+rise+thickness*0.55, cz, roofLenX+0.06, thickness*1.05, 0.20)
}

func msmtAddLeanToRoof(roof, trim *msmtSubmesh, cx, highY, lowY, z0, z1, lengthX, thickness float64) {
	run := z1 - z0
	drop := highY - lowY
	slopeLen := math.Hypot(run, drop)
	if slopeLen < 1e-6 {
		return
	}
	ux := msmtVec3{1, 0, 0}
	uz := msmtVec3{0, -drop / slopeLen, run / slopeLen}
	uy := msmtNormalizeVec(msmtCross(uz, ux))
	if uy.y < 0 {
		uy = msmtScale(uy, -1)
	}
	uz = msmtNormalizeVec(msmtCross(ux, uy))

	mid := msmtVec3{
		cx,
		(highY+lowY)*0.5 + uy.y*(thickness*0.5),
		(z0+z1)*0.5 + uy.z*(thickness*0.5),
	}
	roof.AddOrientedBox(mid, ux, uy, uz, lengthX, thickness, slopeLen+0.06)
	// Rafters underneath.
	rafters := 4
	for i := 0; i < rafters; i++ {
		t := float64(i) / float64(rafters-1)
		rx := cx - lengthX*0.44 + t*(lengthX*0.88)
		rmid := msmtVec3{rx, (highY + lowY) * 0.5, (z0 + z1) * 0.5}
		trim.AddOrientedBox(rmid, ux, uy, uz, 0.09, 0.11, slopeLen)
	}
}

func msmtAddGableTriangle(m *msmtSubmesh, x, y0, cz, widthZ, ridgeH, thickness float64, alongX bool) {
	if ridgeH <= 0.02 || widthZ <= 0.02 {
		return
	}
	hz := widthZ * 0.5
	ht := thickness * 0.5
	if !alongX {
		return
	}
	// Front (+X) face.
	m.AddFlatTri(
		x+ht, y0, cz+hz,
		x+ht, y0, cz-hz,
		x+ht, y0+ridgeH, cz,
		0, 0, widthZ, 0, hz, ridgeH,
	)
	// Back (-X) face.
	m.AddFlatTri(
		x-ht, y0, cz-hz,
		x-ht, y0, cz+hz,
		x-ht, y0+ridgeH, cz,
		0, 0, widthZ, 0, hz, ridgeH,
	)
	// Two sloped edge strips.
	m.AddFlatQuad(
		x+ht, y0, cz-hz,
		x-ht, y0, cz-hz,
		x-ht, y0+ridgeH, cz,
		x+ht, y0+ridgeH, cz,
		thickness, math.Hypot(hz, ridgeH),
	)
	m.AddFlatQuad(
		x-ht, y0, cz+hz,
		x+ht, y0, cz+hz,
		x+ht, y0+ridgeH, cz,
		x-ht, y0+ridgeH, cz,
		thickness, math.Hypot(hz, ridgeH),
	)
}

// --- Low-Level Mesh Builder & Math Helpers ---

type msmtSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func msmtNewSubmesh(mat scenemodel.Material) *msmtSubmesh {
	return &msmtSubmesh{material: mat}
}

func (m *msmtSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msmtNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msmtSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msmtSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := msmtTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *msmtSubmesh) AddFlatQuad(ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz, uScale, vScale float64) {
	nx, ny, nz := msmtTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, uScale, 0)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, uScale, vScale)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, 0, vScale)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *msmtSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	m.AddFlatQuad(x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1, sx, sy)
	// -Z
	m.AddFlatQuad(x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0, sx, sy)
	// +X
	m.AddFlatQuad(x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1, sz, sy)
	// -X
	m.AddFlatQuad(x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0, sz, sy)
	// +Y
	m.AddFlatQuad(x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0, sx, sz)
	// -Y
	m.AddFlatQuad(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1, sx, sz)
}

func (m *msmtSubmesh) AddOrientedBox(center, ux, uy, uz msmtVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) msmtVec3 {
		return msmtVec3{
			center.x + ux.x*lx + uy.x*ly + uz.x*lz,
			center.y + ux.y*lx + uy.y*ly + uz.y*lz,
			center.z + ux.z*lx + uy.z*ly + uz.z*lz,
		}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	quad := func(a, b, c, d msmtVec3, u, v float64) {
		m.AddFlatQuad(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z, d.x, d.y, d.z, u, v)
	}
	quad(p001, p101, p111, p011, sx, sy) // +uz
	quad(p100, p000, p010, p110, sx, sy) // -uz
	quad(p101, p100, p110, p111, sz, sy) // +ux
	quad(p000, p001, p011, p010, sz, sy) // -ux
	quad(p011, p111, p110, p010, sx, sz) // +uy
	quad(p000, p100, p101, p001, sx, sz) // -uy
}

func (m *msmtSubmesh) AddCylinder(cx, y0, cz, r0, r1, h float64, segs int, capBottom, capTop bool) {
	if h <= 0 || segs < 3 {
		return
	}
	y1 := y0 + h
	slopeY := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2.0 * math.Pi
		a1 := u1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i0 := m.AddVertex(cx+r0*c0, y0, cz+r0*s0, c0, slopeY, s0, u0, 0)
		i1 := m.AddVertex(cx+r0*c1, y0, cz+r0*s1, c1, slopeY, s1, u1, 0)
		i2 := m.AddVertex(cx+r1*c1, y1, cz+r1*s1, c1, slopeY, s1, u1, 1)
		i3 := m.AddVertex(cx+r1*c0, y1, cz+r1*s0, c0, slopeY, s0, u0, 1)
		// Outward winding for (c, s) in XZ with +Y up: (i0, i2, i1) and (i0, i3, i2).
		m.AddTri(i0, i2, i1)
		m.AddTri(i0, i3, i2)
	}
	if capBottom && r0 > 1e-6 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.AddVertex(cx+r0*c0, y0, cz+r0*s0, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.AddVertex(cx+r0*c1, y0, cz+r0*s1, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.AddTri(center, v0, v1)
		}
	}
	if capTop && r1 > 1e-6 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.AddVertex(cx+r1*c0, y1, cz+r1*s0, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.AddVertex(cx+r1*c1, y1, cz+r1*s1, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.AddTri(center, v1, v0)
		}
	}
}

func (m *msmtSubmesh) addAxisCylinder(p0, p1 msmtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := msmtSub(p1, p0)
	length := msmtLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := msmtScale(axis, 1.0/length)
	ref := msmtVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.95 {
		ref = msmtVec3{1, 0, 0}
	}
	u := msmtNormalizeVec(msmtCross(ref, dir))
	v := msmtNormalizeVec(msmtCross(dir, u))
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := msmtAdd(msmtScale(u, c0), msmtScale(v, s0))
		rad1 := msmtAdd(msmtScale(u, c1), msmtScale(v, s1))
		n0 := msmtNormalizeVec(msmtAdd(rad0, msmtScale(dir, slope)))
		n1 := msmtNormalizeVec(msmtAdd(rad1, msmtScale(dir, slope)))

		q0 := msmtAdd(p0, msmtScale(rad0, r0))
		q1 := msmtAdd(p0, msmtScale(rad1, r0))
		q2 := msmtAdd(p1, msmtScale(rad1, r1))
		q3 := msmtAdd(p1, msmtScale(rad0, r1))

		i0 := m.AddVertex(q0.x, q0.y, q0.z, n0.x, n0.y, n0.z, t0, 0)
		i1 := m.AddVertex(q1.x, q1.y, q1.z, n1.x, n1.y, n1.z, t1, 0)
		i2 := m.AddVertex(q2.x, q2.y, q2.z, n1.x, n1.y, n1.z, t1, 1)
		i3 := m.AddVertex(q3.x, q3.y, q3.z, n0.x, n0.y, n0.z, t0, 1)
		m.AddTri(i0, i1, i2)
		m.AddTri(i0, i2, i3)
	}
	if cap0 && r0 > 1e-6 {
		neg := msmtScale(dir, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, neg.x, neg.y, neg.z, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			q0 := msmtAdd(p0, msmtScale(msmtAdd(msmtScale(u, c0), msmtScale(v, s0)), r0))
			q1 := msmtAdd(p0, msmtScale(msmtAdd(msmtScale(u, c1), msmtScale(v, s1)), r0))
			v0 := m.AddVertex(q0.x, q0.y, q0.z, neg.x, neg.y, neg.z, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.AddVertex(q1.x, q1.y, q1.z, neg.x, neg.y, neg.z, 0.5+0.5*c1, 0.5+0.5*s1)
			m.AddTri(center, v1, v0)
		}
	}
	if cap1 && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, dir.x, dir.y, dir.z, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			q0 := msmtAdd(p1, msmtScale(msmtAdd(msmtScale(u, c0), msmtScale(v, s0)), r1))
			q1 := msmtAdd(p1, msmtScale(msmtAdd(msmtScale(u, c1), msmtScale(v, s1)), r1))
			v0 := m.AddVertex(q0.x, q0.y, q0.z, dir.x, dir.y, dir.z, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.AddVertex(q1.x, q1.y, q1.z, dir.x, dir.y, dir.z, 0.5+0.5*c1, 0.5+0.5*s1)
			m.AddTri(center, v0, v1)
		}
	}
}

// addTorus adds a torus centered at (cx,cy,cz). axis: 0=X, 1=Y (horizontal ring), 2=Z.
func (m *msmtSubmesh) AddTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	pt := func(u, v float64) (msmtVec3, msmtVec3) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		rr := majorR + minorR*cv
		var lx, ly, lz, nx, ny, nz float64
		switch axis {
		case 0: // ring in YZ plane
			lx, ly, lz = minorR*sv, rr*cu, rr*su
			nx, ny, nz = sv, cv*cu, cv*su
		case 2: // ring in XY plane
			lx, ly, lz = rr*cu, rr*su, minorR*sv
			nx, ny, nz = cv*cu, cv*su, sv
		default: // ring in XZ plane (axis == 1)
			lx, ly, lz = rr*cu, minorR*sv, rr*su
			nx, ny, nz = cv*cu, sv, cv*su
		}
		return msmtVec3{cx + lx, cy + ly, cz + lz}, msmtVec3{nx, ny, nz}
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) * 2.0 * math.Pi / float64(majorSegs)
		u1 := float64(i+1) * 2.0 * math.Pi / float64(majorSegs)
		tu0, tu1 := float64(i)/float64(majorSegs), float64(i+1)/float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) * 2.0 * math.Pi / float64(minorSegs)
			v1 := float64(j+1) * 2.0 * math.Pi / float64(minorSegs)
			tv0, tv1 := float64(j)/float64(minorSegs), float64(j+1)/float64(minorSegs)

			p00, n00 := pt(u0, v0)
			p10, n10 := pt(u1, v0)
			p11, n11 := pt(u1, v1)
			p01, n01 := pt(u0, v1)

			i0 := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, tu0, tv0)
			i1 := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, tu1, tv0)
			i2 := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, tu1, tv1)
			i3 := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, tu0, tv1)
			m.AddTri(i0, i2, i1)
			m.AddTri(i0, i3, i2)
		}
	}
}

// addArcTube adds a partial curved tube in the XY plane (used for horseshoes and hoist hooks).
func (m *msmtSubmesh) addArcTube(cx, cy, cz, majorR, minorR, a0, a1 float64, segs, ringSegs int) {
	if segs < 2 {
		return
	}
	for i := 0; i < segs; i++ {
		t0 := a0 + (a1-a0)*float64(i)/float64(segs)
		t1 := a0 + (a1-a0)*float64(i+1)/float64(segs)
		p0 := msmtVec3{cx + majorR*math.Cos(t0), cy + majorR*math.Sin(t0), cz}
		p1 := msmtVec3{cx + majorR*math.Cos(t1), cy + majorR*math.Sin(t1), cz}
		m.addAxisCylinder(p0, p1, minorR, minorR, ringSegs, i == 0, i == segs-1)
	}
}

// addCrystal adds a pointed faceted hexagonal/polygonal crystal spire grounded at y0.
func (m *msmtSubmesh) AddCrystal(cx, y0, cz, r, h float64, sides int) {
	if sides < 4 || h <= 0 || r <= 0 {
		return
	}
	shaftH := h * 0.68
	tipY := y0 + h
	m.AddCylinder(cx, y0, cz, r*0.85, r, shaftH, sides, true, false)
	// Pointed pyramid cap.
	for i := 0; i < sides; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(sides)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(sides)
		p0x, p0z := cx+r*math.Cos(a0), cz+r*math.Sin(a0)
		p1x, p1z := cx+r*math.Cos(a1), cz+r*math.Sin(a1)
		m.AddFlatTri(p1x, y0+shaftH, p1z, p0x, y0+shaftH, p0z, cx, tipY, cz, 0, 0, 1, 0, 0.5, 1)
	}
}

type msmtVec3 struct {
	x, y, z float64
}

func msmtAdd(a, b msmtVec3) msmtVec3 { return msmtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msmtSub(a, b msmtVec3) msmtVec3 { return msmtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msmtScale(a msmtVec3, s float64) msmtVec3 { return msmtVec3{a.x * s, a.y * s, a.z * s} }

func msmtLen(a msmtVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func msmtCross(a, b msmtVec3) msmtVec3 {
	return msmtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msmtNormalizeVec(v msmtVec3) msmtVec3 {
	nx, ny, nz := msmtNormalize3(v.x, v.y, v.z)
	return msmtVec3{nx, ny, nz}
}

func msmtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msmtTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msmtNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func msmtVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func msmtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msmtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func msmtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msmtParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := msmtSRGBToLinear(float64((v>>16)&0xFF) / 255.0)
	g := msmtSRGBToLinear(float64((v>>8)&0xFF) / 255.0)
	b := msmtSRGBToLinear(float64(v&0xFF) / 255.0)
	return [3]float64{r, g, b}, nil
}

func msmtSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// msmtRNG is a deterministic xorshift64* PRNG.
type msmtRNG struct {
	state uint64
}

func msmtNewRNG(seed int64) *msmtRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &msmtRNG{state: s}
}

func (r *msmtRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *msmtRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func msmtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsmith-*.tmp")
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
