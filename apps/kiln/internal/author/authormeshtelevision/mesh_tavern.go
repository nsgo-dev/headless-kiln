package authormeshtelevision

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
	mtvnDefaultPreset   = "medieval"
	mtvnDefaultSegments = 16
	mtvnDefaultSeed     = int64(1)

	mtvnMinLength    = 4.0
	mtvnMaxLength    = 32.0
	mtvnMinWidth     = 3.5
	mtvnMaxWidth     = 24.0
	mtvnMinHeight    = 2.4
	mtvnMaxHeight    = 16.0
	mtvnMinStories   = 1
	mtvnMaxStories   = 3
	mtvnMinRoofPitch = 15.0
	mtvnMaxRoofPitch = 65.0
	mtvnMinSegments  = 8
	mtvnMaxSegments  = 48

	mtvnEmissiveScale = float32(1.45)
)

// MeshTavernOptions configures BuildMeshTavern and WriteMeshTavernGLB for
// procedural RPG hub tavern buildings across five architectural presets:
// medieval, nordic, saloon, pirate, and izakaya.
type MeshTavernOptions struct {
	// Preset selects the tavern archetype: medieval, nordic, saloon, pirate, or izakaya.
	Preset string
	// Length is the building length along X in meters (0 uses preset default; [4, 32]).
	Length float64
	// Width is the building depth along Z in meters (0 uses preset default; [3.5, 24]).
	Width float64
	// Height is the wall height from ground to main eaves along Y in meters (0 uses preset default; [2.4, 16]).
	Height float64
	// Stories is the number of architectural stories (0 uses preset default; [1, 3]).
	Stories int
	// RoofPitch is the main roof slope angle in degrees (0 uses preset default; [15, 65]).
	RoofPitch float64
	// Chimney enables a chimney stack, smoke louver, or exhaust flue (default true).
	Chimney bool
	// Sign enables the hanging tavern sign, saloon fascia, or izakaya noren & signboard (default true).
	Sign bool
	// Segments controls radial tessellation for barrels, lanterns, pilings, and curved eaves ([8, 48]).
	Segments int
	// Seed controls deterministic PRNG variation for props, shutters, and timber weathering.
	Seed int64
	// WallColor overrides the primary wall material base color in #RRGGBB hex (empty uses preset default).
	WallColor string
	// TimberColor overrides the dark oak/cedar timber framing color in #RRGGBB hex (empty uses preset default).
	TimberColor string
	// RoofColor overrides the slate/shingle/tile roof color in #RRGGBB hex (empty uses preset default).
	RoofColor string
	// GlassColor overrides the leaded-glass window / lantern base color in #RRGGBB hex (empty uses preset default).
	GlassColor string
	// GlowColor overrides the emissive window / lantern / brazier glow color in #RRGGBB hex (empty uses preset default).
	GlowColor string
}

// DefaultMeshTavernOptions returns the default options for BuildMeshTavern and WriteMeshTavernGLB.
func DefaultMeshTavernOptions() MeshTavernOptions {
	return MeshTavernOptions{
		Preset:   mtvnDefaultPreset,
		Chimney:  true,
		Sign:     true,
		Segments: mtvnDefaultSegments,
		Seed:     mtvnDefaultSeed,
	}
}

// MeshTavernPresetDefaults returns default (length, width, height, stories, roofPitch) for a preset.
func MeshTavernPresetDefaults(preset string) (length, width, height float64, stories int, roofPitch float64) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "nordic":
		return 14.0, 7.2, 4.0, 1, 52.0
	case "saloon":
		return 10.5, 8.0, 6.0, 2, 22.0
	case "pirate":
		return 10.0, 7.0, 5.4, 2, 38.0
	case "izakaya":
		return 9.0, 6.4, 5.2, 2, 30.0
	default: // medieval
		return 11.0, 7.5, 6.2, 2, 44.0
	}
}

// MeshTavernReport summarizes a BuildMeshTavern or WriteMeshTavernGLB run.
type MeshTavernReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Stories   int        `json:"stories"`
	RoofPitch float64    `json:"roofPitch"`
	Chimney   bool       `json:"chimney"`
	Sign      bool       `json:"sign"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtvnNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	stories     int
	roofPitch   float64
	chimney     bool
	sign        bool
	segments    int
	seed        int64
	wallColor   [3]float64
	stoneColor  [3]float64
	timberColor [3]float64
	roofColor   [3]float64
	glassColor  [3]float64
	glowColor   [3]float64
	ironColor   [3]float64
}

func mtvnPresetDefaultColors(preset string) (wallHex, stoneHex, timberHex, roofHex, glassHex, glowHex, ironHex string) {
	switch preset {
	case "nordic":
		return "#6e543a", "#6e6c66", "#3b2818", "#47523a", "#f0b860", "#ff7b24", "#2c2e32"
	case "saloon":
		return "#b89368", "#7b7265", "#5e3c24", "#4a4038", "#f4cf84", "#ffb84d", "#2d2a28"
	case "pirate":
		return "#7d6a54", "#666560", "#3d2e22", "#3d4a48", "#e8bd68", "#ff9d38", "#2a2d30"
	case "izakaya":
		return "#e2d8c5", "#6e6c68", "#2e2018", "#353b42", "#f7d788", "#ff4828", "#242629"
	default: // medieval
		return "#dfd4bc", "#7a756c", "#4a3220", "#3e4652", "#f5c878", "#ffad42", "#2b2e33"
	}
}

func mtvnNormalizeOptions(opts MeshTavernOptions) (mtvnNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtvnDefaultPreset
	}
	switch preset {
	case "medieval", "nordic", "saloon", "pirate", "izakaya":
	default:
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: unsupported preset %q (want medieval, nordic, saloon, pirate, or izakaya)", opts.Preset)
	}

	defLen, defWid, defHgt, defStories, defPitch := MeshTavernPresetDefaults(preset)

	length := opts.Length
	if length == 0 {
		length = defLen
	}
	if !mtvnIsFinite(length) || length < mtvnMinLength || length > mtvnMaxLength {
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: length must be in [%.1f, %.1f], got %v", mtvnMinLength, mtvnMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = defWid
	}
	if !mtvnIsFinite(width) || width < mtvnMinWidth || width > mtvnMaxWidth {
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: width must be in [%.1f, %.1f], got %v", mtvnMinWidth, mtvnMaxWidth, opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = defHgt
	}
	if !mtvnIsFinite(height) || height < mtvnMinHeight || height > mtvnMaxHeight {
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: height must be in [%.1f, %.1f], got %v", mtvnMinHeight, mtvnMaxHeight, opts.Height)
	}

	stories := opts.Stories
	if stories == 0 {
		stories = defStories
	}
	if stories < mtvnMinStories || stories > mtvnMaxStories {
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: stories must be in [%d, %d], got %d", mtvnMinStories, mtvnMaxStories, opts.Stories)
	}

	roofPitch := opts.RoofPitch
	if roofPitch == 0 {
		roofPitch = defPitch
	}
	if !mtvnIsFinite(roofPitch) || roofPitch < mtvnMinRoofPitch || roofPitch > mtvnMaxRoofPitch {
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: roof-pitch must be in [%.1f, %.1f], got %v", mtvnMinRoofPitch, mtvnMaxRoofPitch, opts.RoofPitch)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mtvnDefaultSegments
	}
	if segments < mtvnMinSegments || segments > mtvnMaxSegments {
		return mtvnNormalizedOpts{}, fmt.Errorf("gen mesh tavern: segments must be in [%d, %d], got %d", mtvnMinSegments, mtvnMaxSegments, opts.Segments)
	}

	defWall, defStone, defTimber, defRoof, defGlass, defGlow, defIron := mtvnPresetDefaultColors(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mtvnParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallCol, err := parseOrDefault(opts.WallColor, defWall, "wall-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}
	stoneCol, err := parseOrDefault("", defStone, "stone-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}
	timberCol, err := parseOrDefault(opts.TimberColor, defTimber, "timber-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}
	roofCol, err := parseOrDefault(opts.RoofColor, defRoof, "roof-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}
	glassCol, err := parseOrDefault(opts.GlassColor, defGlass, "glass-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}
	glowCol, err := parseOrDefault(opts.GlowColor, defGlow, "glow-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}
	ironCol, err := parseOrDefault("", defIron, "iron-color")
	if err != nil {
		return mtvnNormalizedOpts{}, err
	}

	return mtvnNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		stories:     stories,
		roofPitch:   roofPitch,
		chimney:     opts.Chimney,
		sign:        opts.Sign,
		segments:    segments,
		seed:        opts.Seed,
		wallColor:   wallCol,
		stoneColor:  stoneCol,
		timberColor: timberCol,
		roofColor:   roofCol,
		glassColor:  glassCol,
		glowColor:   glowCol,
		ironColor:   ironCol,
	}, nil
}

type mtvnParts struct {
	wall   *mtvnSubmesh
	stone  *mtvnSubmesh
	timber *mtvnSubmesh
	roof   *mtvnSubmesh
	glass  *mtvnSubmesh
	iron   *mtvnSubmesh
}

// BuildMeshTavern constructs a deterministic procedural tavern RPG hub building model.
func BuildMeshTavern(opts MeshTavernOptions) (*scenemodel.Built, MeshTavernReport, error) {
	cfg, err := mtvnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTavernReport{}, err
	}

	p := &mtvnParts{
		wall:   &mtvnSubmesh{},
		stone:  &mtvnSubmesh{},
		timber: &mtvnSubmesh{},
		roof:   &mtvnSubmesh{},
		glass:  &mtvnSubmesh{},
		iron:   &mtvnSubmesh{},
	}
	rng := mtvnNewRNG(cfg.seed)

	switch cfg.preset {
	case "medieval":
		mtvnBuildMedieval(cfg, rng, p)
	case "nordic":
		mtvnBuildNordic(cfg, rng, p)
	case "saloon":
		mtvnBuildSaloon(cfg, rng, p)
	case "pirate":
		mtvnBuildPirate(cfg, rng, p)
	case "izakaya":
		mtvnBuildIzakaya(cfg, rng, p)
	}

	// Ground the entire assembly so min Y is exactly 0.
	mtvnGroundParts(p)

	type matEntry struct {
		sub *mtvnSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: p.wall,
			mat: scenemodel.Material{
				Name:      "tavern_wall",
				BaseColor: math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1},
				Roughness: 0.84,
				Metallic:  0.0,
			},
		},
		{
			sub: p.stone,
			mat: scenemodel.Material{
				Name:      "tavern_stone",
				BaseColor: math3d.Vec4{X: float32(cfg.stoneColor[0]), Y: float32(cfg.stoneColor[1]), Z: float32(cfg.stoneColor[2]), W: 1},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: p.timber,
			mat: scenemodel.Material{
				Name:      "tavern_timber",
				BaseColor: math3d.Vec4{X: float32(cfg.timberColor[0]), Y: float32(cfg.timberColor[1]), Z: float32(cfg.timberColor[2]), W: 1},
				Roughness: 0.76,
				Metallic:  0.02,
			},
		},
		{
			sub: p.roof,
			mat: scenemodel.Material{
				Name:      "tavern_roof",
				BaseColor: math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1},
				Roughness: 0.72,
				Metallic:  0.05,
			},
		},
		{
			sub: p.glass,
			mat: scenemodel.Material{
				Name:      "tavern_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * mtvnEmissiveScale,
					Y: float32(cfg.glowColor[1]) * mtvnEmissiveScale,
					Z: float32(cfg.glowColor[2]) * mtvnEmissiveScale,
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			sub: p.iron,
			mat: scenemodel.Material{
				Name:      "tavern_iron",
				BaseColor: math3d.Vec4{X: float32(cfg.ironColor[0]), Y: float32(cfg.ironColor[1]), Z: float32(cfg.ironColor[2]), W: 1},
				Roughness: 0.42,
				Metallic:  0.85,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tavern")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTavernReport{}, fmt.Errorf("gen mesh tavern: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tavern": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tavern",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := MeshTavernReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Stories:   cfg.stories,
		RoofPitch: cfg.roofPitch,
		Chimney:   cfg.chimney,
		Sign:      cfg.sign,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtvnCleanVec3(bMin),
		BoundsMax: mtvnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTavernGLB generates a procedural tavern building and writes it atomically to outPath.
func WriteMeshTavernGLB(outPath string, opts MeshTavernOptions) (MeshTavernReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTavernReport{}, errors.New("gen mesh tavern: output path is required")
	}

	built, rep, err := BuildMeshTavern(opts)
	if err != nil {
		return MeshTavernReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTavernReport{}, fmt.Errorf("gen mesh tavern: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTavernReport{}, fmt.Errorf("gen mesh tavern: mkdir: %w", err)
	}
	if err := mtvnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTavernReport{}, fmt.Errorf("gen mesh tavern: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: Medieval Half-Timbered Tudor Fantasy Tavern
// -----------------------------------------------------------------------------

func mtvnBuildMedieval(cfg mtvnNormalizedOpts, rng *mtvnRNG, p *mtvnParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Ground floor height vs upper stories.
	storyH := H / float64(stories)
	groundH := storyH
	if stories >= 2 {
		groundH = H * 0.46
		storyH = (H - groundH) / float64(stories-1)
	}

	// Ground floor stone masonry core + plinth + corner quoins.
	plinthH := 0.32
	p.stone.AddBox(0, plinthH*0.5, 0, L+0.26, plinthH, W+0.26)
	p.stone.AddBox(0, groundH*0.5, 0, L, groundH, W)

	// Decorative corner quoins on the stone ground floor.
	quoinN := int(math.Max(3, math.Round(groundH/0.45)))
	quoinH := (groundH - plinthH) / float64(quoinN)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for i := 0; i < quoinN; i++ {
				qy := plinthH + (float64(i)+0.5)*quoinH
				qLen := 0.48
				qWid := 0.28
				if i%2 == 1 {
					qLen, qWid = qWid, qLen
				}
				p.stone.AddBox(sx*(L*0.5-qLen*0.5+0.05), qy, sz*(W*0.5-qWid*0.5+0.05), qLen, quoinH*0.86, qWid)
			}
		}
	}

	// Front covered timber porch and heavy tavern door on +Z.
	porchW := math.Min(3.0, L*0.30)
	porchD := 1.45
	porchZ := W*0.5 + porchD*0.5
	stepH := 0.24
	p.stone.AddBox(0, stepH*0.5, porchZ, porchW+0.2, stepH, porchD+0.2)
	p.stone.AddBox(0, stepH*0.25, W*0.5+porchD+0.22, porchW*0.75, stepH*0.5, 0.36)

	// Heavy plank tavern door + timber arch frame + iron hinges.
	doorW := math.Min(1.45, porchW*0.54)
	doorH := math.Min(2.25, groundH-0.45)
	doorY := stepH + doorH*0.5
	p.timber.AddBox(0, doorY, W*0.5+0.04, doorW, doorH, 0.12)
	p.timber.AddBox(-doorW*0.5-0.08, doorY, W*0.5+0.07, 0.16, doorH+0.12, 0.18)
	p.timber.AddBox(doorW*0.5+0.08, doorY, W*0.5+0.07, 0.16, doorH+0.12, 0.18)
	p.timber.AddBox(0, stepH+doorH+0.10, W*0.5+0.08, doorW+0.44, 0.20, 0.22)
	// Iron strap hinges and ring handle.
	for _, hy := range []float64{stepH + doorH*0.28, stepH + doorH*0.74} {
		p.iron.AddBox(-doorW*0.26, hy, W*0.5+0.11, doorW*0.44, 0.06, 0.03)
	}
	p.iron.AddCylinder(doorW*0.32, stepH+doorH*0.48, W*0.5+0.13, 0.05, 0.05, 0.04, 10)

	// Porch posts and pent-roof canopy.
	porchTopY := math.Min(groundH-0.12, stepH+doorH+0.42)
	for _, sx := range []float64{-1, 1} {
		px := sx * (porchW*0.5 - 0.12)
		pz := W*0.5 + porchD - 0.12
		p.timber.AddBox(px, stepH+(porchTopY-stepH)*0.5, pz, 0.18, porchTopY-stepH, 0.18)
		// Diagonal knee braces.
		p.timber.AddBeam(px, porchTopY-0.55, pz, px, porchTopY-0.05, W*0.5+0.05, 0.11)
	}
	p.timber.AddBox(0, porchTopY, W*0.5+porchD-0.12, porchW, 0.16, 0.18)
	mtvnAddSlopedRoofSlab(p.roof, 0, porchTopY+0.42, W*0.5-0.04, 0, porchTopY-0.04, W*0.5+porchD+0.26, porchW+0.50, 0.14)

	// Ground floor glowing leaded-glass windows on front (+Z), back (-Z), and sides.
	winY0 := stepH + math.Min(1.35, (groundH-stepH)*0.55)
	if L >= 6.8 {
		for _, sx := range []float64{-1, 1} {
			wx := sx * (porchW*0.5 + (L*0.5-porchW*0.5)*0.52)
			mtvnAddLeadedWindow(p, wx, winY0, W*0.5, 0, 1.10, 1.15, true)
		}
	}
	backCount := mtvnClampInt(int(L/3.2), 2, 5)
	for i := 0; i < backCount; i++ {
		wx := -L*0.36 + float64(i)*(L*0.72)/float64(mtvnMaxInt(1, backCount-1))
		mtvnAddLeadedWindow(p, wx, winY0, -W*0.5, math.Pi, 1.05, 1.10, true)
	}
	for _, sx := range []float64{-1, 1} {
		rot := math.Pi * 0.5
		if sx < 0 {
			rot = -math.Pi * 0.5
		}
		mtvnAddLeadedWindow(p, sx*L*0.5, winY0, 0, rot, 1.10, 1.10, true)
	}

	// Jettied overhanging upper stories (half-timbered plaster).
	topL := L
	topW := W
	curY := groundH
	for s := 1; s < stories; s++ {
		jetty := 0.36
		nextL := topL + jetty*2
		nextW := topW + jetty*2
		h := storyH

		// Timber jetty floor plate and underside corbels.
		p.timber.AddBox(0, curY+0.10, 0, nextL+0.06, 0.20, nextW+0.06)
		corbelCountX := mtvnClampInt(int(topL/1.45), 4, 14)
		for i := 0; i < corbelCountX; i++ {
			cx := -topL*0.46 + float64(i)*(topL*0.92)/float64(mtvnMaxInt(1, corbelCountX-1))
			for _, sz := range []float64{-1, 1} {
				p.timber.AddBeam(cx, curY-0.34, sz*topW*0.5, cx, curY+0.02, sz*(nextW*0.5-0.06), 0.13)
			}
		}
		corbelCountZ := mtvnClampInt(int(topW/1.55), 3, 10)
		for i := 0; i < corbelCountZ; i++ {
			cz := -topW*0.44 + float64(i)*(topW*0.88)/float64(mtvnMaxInt(1, corbelCountZ-1))
			for _, sx := range []float64{-1, 1} {
				p.timber.AddBeam(sx*topL*0.5, curY-0.34, cz, sx*(nextL*0.5-0.06), curY+0.02, cz, 0.13)
			}
		}

		// Plaster wall box.
		p.wall.AddBox(0, curY+h*0.5, 0, nextL, h, nextW)

		// Half-timber framing (posts, top/mid rails, diagonal braces).
		mtvnAddHalfTimberFacade(p.timber, nextL, nextW, curY, h, true)

		// Upper leaded-glass windows.
		wy := curY + h*0.52
		winCountX := mtvnClampInt(int(nextL/2.8), 2, 5)
		for i := 0; i < winCountX; i++ {
			wx := -nextL*0.34 + float64(i)*(nextL*0.68)/float64(mtvnMaxInt(1, winCountX-1))
			mtvnAddLeadedWindow(p, wx, wy, nextW*0.5, 0, 1.05, 1.15, true)
			mtvnAddLeadedWindow(p, wx, wy, -nextW*0.5, math.Pi, 1.05, 1.15, true)
		}
		for _, sx := range []float64{-1, 1} {
			rot := math.Pi * 0.5
			if sx < 0 {
				rot = -math.Pi * 0.5
			}
			for _, sz := range []float64{-0.22, 0.22} {
				mtvnAddLeadedWindow(p, sx*nextL*0.5, wy, sz*nextW, rot, 0.95, 1.05, true)
			}
		}

		topL = nextL
		topW = nextW
		curY += h
	}

	// Steep gabled slate/shingle roof with timber gable infill and bargeboards.
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	roofRise := (topW * 0.5) * math.Tan(pitchRad)
	eaveOverhangX := 0.55
	eaveOverhangZ := 0.52
	mtvnAddGabledRoof(p, topL, topW, curY, roofRise, eaveOverhangX, eaveOverhangZ, 0.18, true)

	// Dormer windows on the front (+Z) roof slope.
	dormerCount := 1
	if topL >= 9.5 {
		dormerCount = 2
	}
	dormerW := 1.45
	dormerH := math.Min(1.35, roofRise*0.48)
	if dormerH >= 0.75 {
		for i := 0; i < dormerCount; i++ {
			dx := 0.0
			if dormerCount == 2 {
				dx = -topL*0.24 + float64(i)*topL*0.48
			}
			mtvnAddDormer(p, dx, curY, topW*0.5, roofRise, dormerW, dormerH)
		}
	}

	// Tall stepped stone chimney on -X gable end.
	if cfg.chimney {
		chX := -topL*0.5 - 0.35
		chZ := -topW * 0.16
		chTop := curY + roofRise + 1.35
		mtvnAddStoneChimney(p, chX, chZ, chTop, 1.15, 0.95)
	}

	// Wrought-iron hanging tavern sign bracket on +Z facade.
	if cfg.sign {
		signX := porchW*0.5 + 0.55
		if signX > topL*0.44 {
			signX = topL * 0.36
		}
		signY := groundH + 0.55
		if stories == 1 {
			signY = groundH * 0.76
		}
		mtvnAddHangingSign(p, signX, signY, topW*0.5, cfg.segments)
	}

	// Ale barrels clustered beside the porch.
	barrelBaseX := -porchW*0.5 - 0.55
	barrelZ := W*0.5 + 0.52
	for i := 0; i < 3; i++ {
		bx := barrelBaseX - float64(i%2)*0.72 + (rng.Float64()-0.5)*0.08
		bz := barrelZ + float64(i/2)*0.68 + (rng.Float64()-0.5)*0.08
		br := 0.28 + rng.Float64()*0.04
		bh := 0.78 + rng.Float64()*0.10
		mtvnAddAleBarrel(p, bx, 0, bz, br, bh, cfg.segments)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Nordic Viking Mead Hall
// -----------------------------------------------------------------------------

func mtvnBuildNordic(cfg mtvnNormalizedOpts, rng *mtvnRNG, p *mtvnParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	// Stone foundation plinth.
	plinthH := 0.45
	p.stone.AddBox(0, plinthH*0.5, 0, L+0.55, plinthH, W+0.55)

	// Main timber hall walls (slight inward batter implied via buttresses).
	wallH := H - plinthH
	p.wall.AddBox(0, plinthH+wallH*0.5, 0, L, wallH, W)

	// Horizontal log courses accent + vertical corner stave posts & exterior buttresses.
	postCount := mtvnClampInt(int(L/2.1), 5, 14)
	for i := 0; i < postCount; i++ {
		px := -L*0.48 + float64(i)*(L*0.96)/float64(mtvnMaxInt(1, postCount-1))
		for _, sz := range []float64{-1, 1} {
			p.timber.AddBox(px, plinthH+wallH*0.5, sz*(W*0.5+0.04), 0.22, wallH+0.12, 0.22)
			// Slanted external stave buttress.
			if i > 0 && i < postCount-1 && (sz < 0 || math.Abs(px) > 1.8) {
				p.timber.AddBeam(px, plinthH, sz*(W*0.5+0.58), px, plinthH+wallH*0.92, sz*(W*0.5+0.06), 0.16)
			}
		}
	}
	// Top and bottom timber wall plates.
	for _, sz := range []float64{-1, 1} {
		p.timber.AddBox(0, plinthH+0.10, sz*(W*0.5+0.05), L+0.24, 0.20, 0.24)
		p.timber.AddBox(0, H-0.10, sz*(W*0.5+0.06), L+0.28, 0.22, 0.26)
	}

	// Narrow ember-lit hall windows along both flanks.
	winY := plinthH + wallH*0.54
	for _, sz := range []float64{-1, 1} {
		rot := 0.0
		if sz < 0 {
			rot = math.Pi
		}
		for _, frac := range []float64{-0.34, -0.18, 0.18, 0.34} {
			wx := frac * L
			if sz > 0 && math.Abs(wx) < 2.1 {
				continue
			}
			mtvnAddLeadedWindow(p, wx, winY, sz*W*0.5, rot, 0.62, 0.88, false)
		}
	}

	// Steeply-pitched Viking turf/shingle roof.
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	roofRise := (W * 0.5) * math.Tan(pitchRad)
	eaveX := 0.85
	eaveZ := 0.72
	mtvnAddGabledRoof(p, L, W, H, roofRise, eaveX, eaveZ, 0.24, false)

	// Dramatic crossed dragon-prow ridge beams extending past both gable peaks.
	ridgeY := H + roofRise
	for _, sx := range []float64{-1, 1} {
		gableX := sx * (L*0.5 + eaveX*0.85)
		// Sweeping upturned dragon prow neck & head.
		p.timber.AddBeam(gableX-sx*0.45, ridgeY-0.15, 0, gableX+sx*0.95, ridgeY+0.82, 0, 0.20)
		p.timber.AddBeam(gableX+sx*0.88, ridgeY+0.78, 0, gableX+sx*1.38, ridgeY+1.12, 0, 0.16)
		// Carved snout / tongue spike.
		p.timber.AddBeam(gableX+sx*1.32, ridgeY+1.08, 0, gableX+sx*1.62, ridgeY+0.92, 0, 0.10)
		// Crossed gable bargeboard horns.
		for _, sz := range []float64{-1, 1} {
			p.timber.AddBeam(gableX, ridgeY-0.55, sz*0.55, gableX+sx*0.25, ridgeY+0.68, -sz*0.42, 0.14)
		}
	}

	// Carved wooden entry portal projecting on +Z.
	portalW := math.Min(3.4, L*0.28)
	portalD := 1.75
	portalH := math.Min(wallH*0.95, 3.1)
	p.stone.AddBox(0, plinthH*0.5, W*0.5+portalD*0.5, portalW+0.4, plinthH, portalD+0.4)
	p.stone.AddBox(0, plinthH*0.25, W*0.5+portalD+0.35, portalW*0.82, plinthH*0.5, 0.45)

	// Portal side walls and carved stave doorway pillars.
	for _, sx := range []float64{-1, 1} {
		px := sx * (portalW * 0.5)
		p.timber.AddBox(px, plinthH+portalH*0.5, W*0.5+portalD*0.5, 0.28, portalH, portalD)
		// Carved front totem pillar.
		p.timber.AddCylinder(px, plinthH, W*0.5+portalD, 0.18, 0.15, portalH+0.15, cfg.segments)
		p.iron.AddCylinder(px, plinthH+portalH*0.5, W*0.5+portalD, 0.19, 0.19, 0.08, cfg.segments)
	}
	// Carved lintel and recessed double plank doors.
	p.timber.AddBox(0, plinthH+portalH-0.16, W*0.5+portalD, portalW+0.45, 0.34, 0.34)
	doorH := portalH - 0.36
	p.timber.AddBox(0, plinthH+doorH*0.5, W*0.5+0.12, portalW*0.72, doorH, 0.16)
	for _, sx := range []float64{-1, 1} {
		p.iron.AddCylinder(sx*0.24, plinthH+doorH*0.48, W*0.5+0.23, 0.08, 0.08, 0.04, 12)
	}
	// Portal mini gable roof.
	portalRise := (portalW * 0.5) * math.Tan(pitchRad*0.85)
	mtvnAddPortalGableZ(p, 0, plinthH+portalH, W*0.5-0.25, portalW+0.55, portalD+0.65, portalRise)

	// Twin fire-brazier posts flanking the entry portal.
	for _, sx := range []float64{-1, 1} {
		bx := sx * (portalW*0.5 + 1.05 + (rng.Float64()-0.5)*0.10)
		bz := W*0.5 + portalD + 0.55
		mtvnAddFireBrazier(p, bx, bz, 1.95, cfg.segments)
	}

	// Raised ridge smoke louver / hearth chimney.
	if cfg.chimney {
		ventL := math.Min(3.2, L*0.26)
		ventW := 1.25
		ventY := ridgeY - 0.15
		p.stone.AddBox(0, ventY+0.32, 0, ventL, 0.65, ventW)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p.timber.AddBox(sx*(ventL*0.44), ventY+0.88, sz*(ventW*0.42), 0.14, 0.55, 0.14)
			}
		}
		mtvnAddGabledRoof(p, ventL+0.35, ventW+0.35, ventY+1.12, 0.58, 0.20, 0.20, 0.12, false)
	}

	// Carved rune/shield tavern signpost.
	if cfg.sign {
		sx := portalW*0.5 + 2.15
		if sx > L*0.48 {
			sx = L * 0.45
		}
		sz := W*0.5 + portalD + 0.15
		p.timber.AddBox(sx, 1.45, sz, 0.18, 2.90, 0.18)
		p.iron.AddBox(sx+0.42, 2.68, sz, 0.95, 0.07, 0.07)
		p.timber.AddBox(sx+0.48, 2.16, sz, 0.78, 0.68, 0.08)
		p.iron.AddBox(sx+0.48, 2.16, sz, 0.84, 0.74, 0.04)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Wild West Wooden Frontier Saloon
// -----------------------------------------------------------------------------

func mtvnBuildSaloon(cfg mtvnNormalizedOpts, rng *mtvnRNG, p *mtvnParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Raised timber boardwalk porch along the entire +Z front.
	deckH := 0.36
	porchD := 2.10
	p.stone.AddBox(0, deckH*0.5, 0, L, deckH, W)
	p.timber.AddBox(0, deckH*0.5, W*0.5+porchD*0.5, L+0.20, deckH, porchD)
	// Front boardwalk steps.
	p.timber.AddBox(0, deckH*0.25, W*0.5+porchD+0.26, L*0.42, deckH*0.5, 0.46)

	// Main clapboard timber building body.
	bodyH := H - deckH
	p.wall.AddBox(0, deckH+bodyH*0.5, 0, L, bodyH, W)

	// Corner trim boards and horizontal story belt trim.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.timber.AddBox(sx*(L*0.5+0.02), deckH+bodyH*0.5, sz*(W*0.5+0.02), 0.20, bodyH, 0.20)
		}
	}

	storyH := bodyH / float64(stories)
	porchRoofY := deckH + storyH
	if stories == 1 {
		porchRoofY = deckH + bodyH*0.86
	}

	// Porch support posts and overhead canopy.
	postN := mtvnClampInt(int(L/2.3), 4, 8)
	for i := 0; i < postN; i++ {
		px := -L*0.46 + float64(i)*(L*0.92)/float64(mtvnMaxInt(1, postN-1))
		pz := W*0.5 + porchD - 0.14
		p.timber.AddBox(px, deckH+(porchRoofY-deckH)*0.5, pz, 0.16, porchRoofY-deckH, 0.16)
		// Decorative porch bracket.
		p.timber.AddBeam(px, porchRoofY-0.48, pz, px, porchRoofY-0.06, pz-0.38, 0.09)
	}
	p.timber.AddBox(0, porchRoofY-0.08, W*0.5+porchD-0.14, L+0.18, 0.18, 0.18)

	// Upper balcony (stories >= 2) or porch pent-roof (stories == 1).
	if stories >= 2 {
		// Balcony floor deck over the porch.
		p.timber.AddBox(0, porchRoofY+0.10, W*0.5+porchD*0.5, L+0.24, 0.20, porchD+0.10)
		// Balcony railing along front & sides.
		railH := 0.96
		railY := porchRoofY + 0.20 + railH
		p.timber.AddBox(0, railY, W*0.5+porchD-0.10, L+0.12, 0.09, 0.10)
		p.timber.AddBox(0, porchRoofY+0.34, W*0.5+porchD-0.10, L+0.12, 0.07, 0.08)
		balusterN := mtvnClampInt(int(L/0.45), 10, 32)
		for i := 0; i < balusterN; i++ {
			bx := -L*0.47 + float64(i)*(L*0.94)/float64(mtvnMaxInt(1, balusterN-1))
			p.timber.AddBox(bx, porchRoofY+0.20+railH*0.5, W*0.5+porchD-0.10, 0.06, railH, 0.06)
		}
		for _, sx := range []float64{-1, 1} {
			p.timber.AddBox(sx*(L*0.5+0.02), railY, W*0.5+porchD*0.5, 0.10, 0.09, porchD)
		}
	} else {
		mtvnAddSlopedRoofSlab(p.roof, 0, porchRoofY+0.32, W*0.5-0.05, 0, porchRoofY-0.04, W*0.5+porchD+0.22, L+0.35, 0.14)
	}

	// Twin batwing swinging doors in recessed entry on +Z.
	doorW := 1.65
	doorH := math.Min(2.35, storyH-0.35)
	p.timber.AddBox(-doorW*0.5-0.10, deckH+doorH*0.5, W*0.5+0.05, 0.18, doorH+0.10, 0.18)
	p.timber.AddBox(doorW*0.5+0.10, deckH+doorH*0.5, W*0.5+0.05, 0.18, doorH+0.10, 0.18)
	p.timber.AddBox(0, deckH+doorH+0.10, W*0.5+0.06, doorW+0.40, 0.20, 0.20)
	// Dark recessed interior backing behind batwings.
	p.iron.AddBox(0, deckH+doorH*0.5, W*0.5+0.01, doorW-0.04, doorH-0.04, 0.04)
	// Twin swinging batwing panels (half-height, slightly ajar).
	bwH := doorH * 0.58
	bwY := deckH + doorH*0.44
	bwW := doorW*0.46 - 0.04
	swing := 0.18 + (rng.Float64()-0.5)*0.08
	p.timber.AddOrientedBox(-doorW*0.26, bwY, W*0.5+0.12, bwW, bwH, 0.06, 0, swing, 0)
	p.timber.AddOrientedBox(doorW*0.26, bwY, W*0.5+0.12, bwW, bwH, 0.06, 0, -swing*0.85, 0)

	// Ground floor saloon windows flanking the batwing doors.
	winY0 := deckH + storyH*0.52
	if L >= 6.5 {
		for _, sx := range []float64{-1, 1} {
			wx := sx * (doorW*0.5 + (L*0.5-doorW*0.5)*0.52)
			mtvnAddLeadedWindow(p, wx, winY0, W*0.5, 0, 1.45, 1.35, true)
		}
	}
	// Upper story windows (front, back, sides).
	for s := 1; s < stories; s++ {
		wy := deckH + float64(s)*storyH + storyH*0.52
		wCount := mtvnClampInt(int(L/2.8), 3, 5)
		for i := 0; i < wCount; i++ {
			wx := -L*0.34 + float64(i)*(L*0.68)/float64(mtvnMaxInt(1, wCount-1))
			mtvnAddLeadedWindow(p, wx, wy, W*0.5, 0, 1.05, 1.35, true)
			mtvnAddLeadedWindow(p, wx, wy, -W*0.5, math.Pi, 1.05, 1.20, true)
		}
	}
	for _, sx := range []float64{-1, 1} {
		rot := math.Pi * 0.5
		if sx < 0 {
			rot = -math.Pi * 0.5
		}
		mtvnAddLeadedWindow(p, sx*L*0.5, winY0, 0, rot, 1.15, 1.15, true)
	}

	// Iconic stepped Wild West false front rising above the front eave on +Z.
	falseExtra := 1.85
	ffZ := W*0.5 - 0.14
	p.wall.AddBox(0, H+falseExtra*0.36, ffZ, L+0.16, falseExtra*0.72, 0.30)
	p.wall.AddBox(0, H+falseExtra*0.82, ffZ, L*0.64, falseExtra*0.44, 0.32)
	// Cornice crown moldings on false front.
	p.timber.AddBox(0, H+falseExtra*0.72, ffZ+0.08, L+0.36, 0.16, 0.44)
	p.timber.AddBox(0, H+falseExtra*1.04, ffZ+0.08, L*0.68+0.24, 0.18, 0.46)

	// Saloon fascia signboard & glowing porch lanterns.
	if cfg.sign {
		p.timber.AddBox(0, H+falseExtra*0.40, ffZ+0.19, L*0.68, 0.78, 0.10)
		p.iron.AddBox(0, H+falseExtra*0.40, ffZ+0.17, L*0.72, 0.86, 0.05)
		// Twin porch oil lanterns.
		for _, sx := range []float64{-1, 1} {
			mtvnAddLantern(p, sx*(doorW*0.5+0.42), porchRoofY-0.36, W*0.5+0.32, 0.14, 0.30, cfg.segments)
		}
	}

	// Hitching rail in front of the boardwalk.
	hitchX := L * 0.30
	hitchZ := W*0.5 + porchD + 1.05
	hitchLen := math.Min(3.2, L*0.32)
	p.timber.AddCylinder(hitchX-hitchLen*0.5, 0, hitchZ, 0.09, 0.08, 1.08, cfg.segments)
	p.timber.AddCylinder(hitchX+hitchLen*0.5, 0, hitchZ, 0.09, 0.08, 1.08, cfg.segments)
	p.timber.AddOrientedBox(hitchX, 0.96, hitchZ, hitchLen+0.28, 0.11, 0.11, 0, 0, 0)
	p.iron.AddCylinder(hitchX, 0.96, hitchZ+0.07, 0.05, 0.05, 0.03, 10)

	// Whiskey barrels on the boardwalk corner.
	for i := 0; i < 2; i++ {
		bx := -L*0.40 + float64(i)*0.72
		bz := W*0.5 + 0.52 + (rng.Float64()-0.5)*0.08
		mtvnAddAleBarrel(p, bx, deckH, bz, 0.27, 0.76, cfg.segments)
	}

	// Low-pitched gabled roof tucked behind the false front.
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	roofRise := (W * 0.5) * math.Tan(pitchRad)
	mtvnAddGabledRoof(p, L-0.10, W-0.32, H, roofRise, 0.28, 0.30, 0.16, false)

	// Brick/iron stovepipe chimney at the rear.
	if cfg.chimney {
		mtvnAddStoneChimney(p, -L*0.32, -W*0.28, H+roofRise+1.15, 0.72, 0.72)
		p.iron.AddCylinder(-L*0.32, H+roofRise+1.15, -W*0.28, 0.14, 0.12, 0.65, cfg.segments)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Harbor Pirate Rum-Inn on Pilings
// -----------------------------------------------------------------------------

func mtvnBuildPirate(cfg mtvnNormalizedOpts, rng *mtvnRNG, p *mtvnParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Elevated timber pier deck on stout harbor pilings.
	deckY := 1.45
	pierFront := 2.25
	pierL := L + 1.6
	pierW := W + pierFront + 0.6
	pierCenterZ := (pierFront - 0.6) * 0.5

	// Timber pilings grid reaching Y = 0.
	colsX := mtvnClampInt(int(pierL/2.2), 4, 8)
	colsZ := mtvnClampInt(int(pierW/2.2), 3, 6)
	for ix := 0; ix < colsX; ix++ {
		px := -pierL*0.46 + float64(ix)*(pierL*0.92)/float64(mtvnMaxInt(1, colsX-1))
		for iz := 0; iz < colsZ; iz++ {
			pz := pierCenterZ - pierW*0.46 + float64(iz)*(pierW*0.92)/float64(mtvnMaxInt(1, colsZ-1))
			r := 0.16 + (rng.Float64()-0.5)*0.02
			topExt := deckY
			if iz == colsZ-1 && (ix == 0 || ix == colsX-1) {
				topExt = deckY + 0.92 // bollard mooring posts at dock front corners
			}
			p.timber.AddCylinder(px, 0, pz, r*1.12, r, topExt, cfg.segments)
			if topExt > deckY {
				p.iron.AddCylinder(px, topExt-0.12, pz, r*1.10, r*1.10, 0.08, cfg.segments)
			}
		}
	}
	// Cross-bracing under the front pier pilings.
	frontZ := pierCenterZ + pierW*0.46
	p.timber.AddBeam(-pierL*0.44, 0.25, frontZ, -pierL*0.18, deckY-0.10, frontZ, 0.11)
	p.timber.AddBeam(pierL*0.44, 0.25, frontZ, pierL*0.18, deckY-0.10, frontZ, 0.11)

	// Pier deck planks & stone ballast blocks at piling feet.
	p.timber.AddBox(0, deckY-0.10, pierCenterZ, pierL, 0.20, pierW)
	p.stone.AddBox(0, 0.16, -W*0.15, L*0.85, 0.32, W*0.75)
	// Gangplank steps leading up onto the pier.
	p.timber.AddBeam(-0.7, 0.06, frontZ+1.35, -0.7, deckY-0.06, frontZ-0.05, 0.14)
	p.timber.AddBeam(0.7, 0.06, frontZ+1.35, 0.7, deckY-0.06, frontZ-0.05, 0.14)
	for i := 0; i < 6; i++ {
		t := (float64(i) + 0.5) / 6.0
		p.timber.AddBox(0, 0.08+t*(deckY-0.16), frontZ+1.35*(1-t), 1.55, 0.08, 0.24)
	}

	// Ground floor timber tavern body.
	bodyH := math.Max(2.2, H-deckY)
	storyH := bodyH / float64(stories)
	p.wall.AddBox(0, deckY+storyH*0.5, 0, L, storyH, W)
	mtvnAddHalfTimberFacade(p.timber, L, W, deckY, storyH, false)

	// Plank tavern door on +Z.
	doorW := 1.35
	doorH := math.Min(2.15, storyH-0.30)
	p.timber.AddBox(0, deckY+doorH*0.5, W*0.5+0.05, doorW, doorH, 0.14)
	p.iron.AddBox(-doorW*0.24, deckY+doorH*0.32, W*0.5+0.13, doorW*0.45, 0.06, 0.03)
	p.iron.AddBox(-doorW*0.24, deckY+doorH*0.72, W*0.5+0.13, doorW*0.45, 0.06, 0.03)

	// Patched plank shutters flanking glowing windows on ground floor.
	winY0 := deckY + storyH*0.54
	for _, sx := range []float64{-1, 1} {
		wx := sx * (L * 0.30)
		mtvnAddShutteredWindow(p, wx, winY0, W*0.5, 0, 1.05, 1.05, rng)
		mtvnAddShutteredWindow(p, wx, winY0, -W*0.5, math.Pi, 1.05, 1.05, rng)
	}

	// Lopsided overhanging upper story (subtle deterministic lean).
	topL := L
	topW := W
	curY := deckY + storyH
	leanZ := (rng.Float64() - 0.5) * 0.045
	for s := 1; s < stories; s++ {
		topL += 0.55
		topW += 0.48
		// Cantilevered lopsided upper box.
		p.wall.AddOrientedBox(0.10, curY+storyH*0.5, 0.08, topL, storyH, topW, 0, 0, leanZ)
		mtvnAddHalfTimberFacade(p.timber, topL, topW, curY, storyH, true)
		wy := curY + storyH*0.52
		for _, sx := range []float64{-0.28, 0.28} {
			mtvnAddShutteredWindow(p, sx*topL, wy, topW*0.5, 0, 0.95, 1.00, rng)
		}
		curY += storyH
	}

	// Weathered gabled roof.
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	roofRise := (topW * 0.5) * math.Tan(pitchRad)
	mtvnAddGabledRoof(p, topL, topW, curY, roofRise, 0.62, 0.55, 0.18, true)

	// Hanging rope lanterns from jib arms along the pier front.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (L * 0.36)
		ly := deckY + storyH - 0.25
		lz := W*0.5 + 0.85
		p.timber.AddBeam(lx, ly+0.15, W*0.5, lx, ly+0.28, lz+0.10, 0.09)
		p.iron.AddCylinder(lx, ly-0.08, lz, 0.015, 0.015, 0.34, 8)
		mtvnAddLantern(p, lx, ly-0.30, lz, 0.15, 0.32, cfg.segments)
	}

	// Dockside rum kegs clustered on the front pier.
	for i := 0; i < 4; i++ {
		kx := -L*0.36 + float64(i%2)*0.68 + (rng.Float64()-0.5)*0.08
		kz := W*0.5 + 0.62 + float64(i/2)*0.66 + (rng.Float64()-0.5)*0.08
		mtvnAddAleBarrel(p, kx, deckY, kz, 0.26, 0.72, cfg.segments)
	}

	// Galley chimney.
	if cfg.chimney {
		mtvnAddStoneChimney(p, topL*0.5+0.25, -topW*0.18, curY+roofRise+1.15, 0.90, 0.85)
	}

	// Hanging pirate rum-inn sign.
	if cfg.sign {
		mtvnAddHangingSign(p, L*0.24, deckY+storyH+0.10, topW*0.5, cfg.segments)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Japanese Izakaya Lantern Tavern
// -----------------------------------------------------------------------------

func mtvnBuildIzakaya(cfg mtvnNormalizedOpts, rng *mtvnRNG, p *mtvnParts) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Low stone foundation plinth and front entry stepping stone.
	plinthH := 0.28
	p.stone.AddBox(0, plinthH*0.5, 0, L+0.36, plinthH, W+0.36)
	p.stone.AddBox(0, 0.08, W*0.5+0.55, 1.85, 0.16, 0.75)

	bodyH := H - plinthH
	storyH := bodyH / float64(stories)

	// Main plaster & dark-cedar timber body.
	p.wall.AddBox(0, plinthH+bodyH*0.5, 0, L, bodyH, W)

	// Exposed dark-cedar corner posts, horizontal lintels (nageshi), and ground-floor koushi lattice.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.timber.AddBox(sx*(L*0.5+0.03), plinthH+bodyH*0.5, sz*(W*0.5+0.03), 0.18, bodyH+0.06, 0.18)
		}
	}
	for s := 0; s <= stories; s++ {
		by := plinthH + float64(s)*storyH
		p.timber.AddBox(0, by, W*0.5+0.04, L+0.18, 0.14, 0.14)
		p.timber.AddBox(0, by, -W*0.5-0.04, L+0.18, 0.14, 0.14)
		p.timber.AddBox(L*0.5+0.04, by, 0, 0.14, 0.14, W+0.18)
		p.timber.AddBox(-L*0.5-0.04, by, 0, 0.14, 0.14, W+0.18)
	}

	// Ground floor glowing shoji entrance + koushi wooden slat panels flanking doorway.
	doorW := math.Min(2.1, L*0.28)
	doorH := math.Min(2.15, storyH-0.30)
	p.glass.AddBox(0, plinthH+doorH*0.5, W*0.5+0.02, doorW, doorH, 0.06)
	// Shoji sliding door muntin grid.
	for i := -2; i <= 2; i++ {
		p.timber.AddBox(float64(i)*doorW*0.24, plinthH+doorH*0.5, W*0.5+0.06, 0.045, doorH, 0.05)
	}
	for j := 0; j <= 4; j++ {
		p.timber.AddBox(0, plinthH+float64(j)*doorH*0.25, W*0.5+0.06, doorW+0.08, 0.045, 0.05)
	}

	// Flanking ground-floor glowing shoji windows with vertical koushi slats.
	winY0 := plinthH + storyH*0.52
	for _, sx := range []float64{-1, 1} {
		wx := sx * (doorW*0.5 + (L*0.5-doorW*0.5)*0.52)
		winW := math.Min(1.75, (L*0.5-doorW*0.5)*0.72)
		winH := math.Min(1.35, storyH*0.56)
		p.glass.AddBox(wx, winY0, W*0.5+0.02, winW, winH, 0.05)
		p.timber.AddBox(wx, winY0+winH*0.5+0.04, W*0.5+0.06, winW+0.14, 0.08, 0.12)
		p.timber.AddBox(wx, winY0-winH*0.5-0.04, W*0.5+0.06, winW+0.14, 0.08, 0.12)
		slatN := 7
		for k := 0; k < slatN; k++ {
			slatX := wx - winW*0.45 + float64(k)*(winW*0.90)/float64(slatN-1)
			p.timber.AddBox(slatX, winY0, W*0.5+0.07, 0.04, winH, 0.05)
		}
	}

	// Lower pent-roof eave (hisashi) over the ground floor front.
	hisashiY := plinthH + storyH
	mtvnAddCurvedEaveSlope(p.roof, 0, hisashiY+0.35, W*0.5-0.05, W*0.5+1.15, L+0.65, 0.58, 0.12, 4)

	// Upper story shoji windows & timber balustrade.
	for s := 1; s < stories; s++ {
		wy := plinthH + float64(s)*storyH + storyH*0.50
		for _, sx := range []float64{-0.26, 0, 0.26} {
			mtvnAddLeadedWindow(p, sx*L, wy, W*0.5, 0, 1.25, 1.15, true)
			mtvnAddLeadedWindow(p, sx*L, wy, -W*0.5, math.Pi, 1.15, 1.05, true)
		}
	}

	// Curved tiled main kawara roof (upturned eaves on both slopes).
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	roofRise := (W * 0.5) * math.Tan(pitchRad)
	eaveX := 0.78
	eaveZ := 0.92
	mtvnAddCurvedJapaneseRoof(p, L, W, H, roofRise, eaveX, eaveZ, 0.18)

	// Noren doorway curtain (split fabric panels hanging from rod) + signboard.
	if cfg.sign {
		rodY := plinthH + doorH - 0.06
		rodZ := W*0.5 + 0.34
		p.timber.AddOrientedBox(0, rodY, rodZ, doorW+0.36, 0.05, 0.05, 0, 0, 0)
		panels := 4
		panelW := (doorW - 0.12) / float64(panels)
		for i := 0; i < panels; i++ {
			px := -doorW*0.5 + 0.06 + (float64(i)+0.5)*panelW
			sway := (rng.Float64() - 0.5) * 0.06
			p.wall.AddOrientedBox(px, rodY-0.34, rodZ+0.02, panelW*0.86, 0.62, 0.03, sway, 0, 0)
		}
		// Vertical cedar signboard beside the entrance.
		sbX := doorW*0.5 + 0.38
		p.timber.AddBox(sbX, plinthH+1.25, W*0.5+0.12, 0.32, 1.15, 0.07)
	}

	// Glowing red chochin paper lanterns hanging under the front eave.
	lanternY := hisashiY - 0.42
	lanternZ := W*0.5 + 0.82
	lanternOffsets := []float64{-doorW*0.5 - 0.25, doorW*0.5 + 0.25}
	if L >= 8.0 {
		lanternOffsets = append(lanternOffsets, -L*0.40, L*0.40)
	}
	for _, lx := range lanternOffsets {
		jitter := (rng.Float64() - 0.5) * 0.05
		mtvnAddChochinLantern(p, lx, lanternY+jitter, lanternZ, 0.17, 0.46, cfg.segments)
	}

	// Charcoal-grill exhaust chimney stack at the rear.
	if cfg.chimney {
		p.stone.AddBox(-L*0.30, H+roofRise*0.45, -W*0.26, 0.62, roofRise*0.95+0.90, 0.62)
		p.iron.AddCylinder(-L*0.30, H+roofRise+0.42, -W*0.26, 0.16, 0.16, 0.55, cfg.segments)
		p.iron.AddBox(-L*0.30, H+roofRise+0.98, -W*0.26, 0.50, 0.08, 0.50)
	}
}

// -----------------------------------------------------------------------------
// Shared Architectural Component Builders
// -----------------------------------------------------------------------------

func mtvnAddHalfTimberFacade(timber *mtvnSubmesh, L, W, baseY, h float64, withBraces bool) {
	t := 0.14
	// Corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			timber.AddBox(sx*(L*0.5+0.02), baseY+h*0.5, sz*(W*0.5+0.02), 0.18, h+0.04, 0.18)
		}
	}
	// Top and bottom wall plates.
	for _, y := range []float64{baseY + 0.08, baseY + h - 0.08} {
		timber.AddBox(0, y, W*0.5+0.03, L+0.14, t, t)
		timber.AddBox(0, y, -W*0.5-0.03, L+0.14, t, t)
		timber.AddBox(L*0.5+0.03, y, 0, t, t, W+0.14)
		timber.AddBox(-L*0.5-0.03, y, 0, t, t, W+0.14)
	}
	// Intermediate vertical studs along X.
	baysX := mtvnClampInt(int(L/2.2), 3, 8)
	for i := 1; i < baysX; i++ {
		x := -L*0.5 + float64(i)*L/float64(baysX)
		timber.AddBox(x, baseY+h*0.5, W*0.5+0.03, 0.12, h, 0.10)
		timber.AddBox(x, baseY+h*0.5, -W*0.5-0.03, 0.12, h, 0.10)
	}
	// Diagonal corner braces on front & back.
	if withBraces {
		bayW := L / float64(baysX)
		for _, sz := range []float64{-1, 1} {
			z := sz * (W*0.5 + 0.035)
			timber.AddBeam(-L*0.5+0.06, baseY+0.10, z, -L*0.5+bayW-0.06, baseY+h-0.10, z, 0.10)
			timber.AddBeam(L*0.5-0.06, baseY+0.10, z, L*0.5-bayW+0.06, baseY+h-0.10, z, 0.10)
		}
	}
}

func mtvnAddLeadedWindow(p *mtvnParts, x, y, z, rotY, w, h float64, withSill bool) {
	cosR, sinR := math.Cos(rotY), math.Sin(rotY)
	place := func(sub *mtvnSubmesh, lx, ly, lz, sx, sy, sz float64) {
		wx := x + lx*cosR + lz*sinR
		wz := z - lx*sinR + lz*cosR
		sub.AddOrientedBox(wx, y+ly, wz, sx, sy, sz, 0, rotY, 0)
	}
	// Glowing glass pane.
	place(p.glass, 0, 0, 0.03, w-0.12, h-0.12, 0.04)
	// Outer timber frame.
	place(p.timber, -w*0.5, 0, 0.06, 0.10, h+0.08, 0.12)
	place(p.timber, w*0.5, 0, 0.06, 0.10, h+0.08, 0.12)
	place(p.timber, 0, h*0.5, 0.06, w+0.14, 0.10, 0.12)
	place(p.timber, 0, -h*0.5, 0.06, w+0.14, 0.10, 0.12)
	// Mullion crossbars.
	place(p.timber, 0, 0, 0.06, 0.05, h-0.10, 0.06)
	place(p.timber, 0, 0, 0.06, w-0.10, 0.05, 0.06)
	if withSill {
		place(p.timber, 0, -h*0.5-0.06, 0.11, w+0.26, 0.09, 0.20)
	}
}

func mtvnAddShutteredWindow(p *mtvnParts, x, y, z, rotY, w, h float64, rng *mtvnRNG) {
	mtvnAddLeadedWindow(p, x, y, z, rotY, w, h, true)
	cosR, sinR := math.Cos(rotY), math.Sin(rotY)
	shutterW := w * 0.44
	for _, side := range []float64{-1, 1} {
		angle := rotY + side*(0.28+rng.Float64()*0.32)
		lx := side * (w*0.5 + shutterW*0.48)
		lz := 0.11
		wx := x + lx*cosR + lz*sinR
		wz := z - lx*sinR + lz*cosR
		p.timber.AddOrientedBox(wx, y, wz, shutterW, h-0.04, 0.06, 0, angle, 0)
	}
}

func mtvnAddGabledRoof(p *mtvnParts, L, W, eaveY, rise, overX, overZ, thick float64, withTimberGable bool) {
	halfL := L * 0.5
	halfW := W * 0.5
	roofL := L + overX*2

	// Gable triangle end-walls at -X and +X.
	mtvnAddGableTriangle(p.wall, -halfL, eaveY, -halfW, halfW, rise, -1)
	mtvnAddGableTriangle(p.wall, halfL, eaveY, -halfW, halfW, rise, 1)

	if withTimberGable {
		for _, sx := range []float64{-1, 1} {
			gx := sx * (halfL + 0.03)
			p.timber.AddBox(gx, eaveY+rise*0.5, 0, 0.12, rise, 0.14)
			p.timber.AddBox(gx, eaveY+rise*0.35, 0, 0.12, 0.12, W*0.64)
		}
	}

	// Front (+Z) and Back (-Z) roof slopes.
	slopeLen := math.Hypot(halfW+overZ, rise)
	dropZ := (rise / halfW) * overZ
	mtvnAddSlopedRoofSlab(p.roof, 0, eaveY+rise, 0, 0, eaveY-dropZ, halfW+overZ, roofL, thick)
	mtvnAddSlopedRoofSlab(p.roof, 0, eaveY+rise, 0, 0, eaveY-dropZ, -(halfW + overZ), roofL, thick)

	// Ridge cap beam.
	p.timber.AddBox(0, eaveY+rise+thick*0.45, 0, roofL+0.12, 0.18, 0.22)

	// Bargeboards on both gable ends.
	_ = slopeLen
	for _, sx := range []float64{-1, 1} {
		bx := sx * (halfL + overX*0.92)
		p.timber.AddBeam(bx, eaveY+rise+0.02, 0, bx, eaveY-dropZ, halfW+overZ, 0.13)
		p.timber.AddBeam(bx, eaveY+rise+0.02, 0, bx, eaveY-dropZ, -(halfW + overZ), 0.13)
	}
}

func mtvnAddPortalGableZ(p *mtvnParts, cx, eaveY, zStart, width, depth, rise float64) {
	halfW := width * 0.5
	zEnd := zStart + depth
	// Front gable triangle at zEnd.
	p.wall.AddFlatTri(cx-halfW, eaveY, zEnd, cx+halfW, eaveY, zEnd, cx, eaveY+rise, zEnd, 0, 0, width, 0, halfW, rise)
	// Left and right sloped roof planes running along Z.
	mtvnAddSlopedRoofSlabX(p.roof, cx, eaveY+rise, (zStart+zEnd)*0.5, cx-halfW-0.25, eaveY-0.18, (zStart+zEnd)*0.5, depth+0.25, 0.14)
	mtvnAddSlopedRoofSlabX(p.roof, cx, eaveY+rise, (zStart+zEnd)*0.5, cx+halfW+0.25, eaveY-0.18, (zStart+zEnd)*0.5, depth+0.25, 0.14)
	p.timber.AddBox(cx, eaveY+rise+0.06, (zStart+zEnd)*0.5, 0.16, 0.16, depth+0.35)
}

func mtvnAddDormer(p *mtvnParts, cx, eaveY, halfW, roofRise, w, h float64) {
	// Place dormer face at 55% of halfW along +Z.
	zFace := halfW * 0.58
	baseY := eaveY + roofRise*(1.0-zFace/halfW) - 0.15
	depth := halfW * 0.52
	p.wall.AddBox(cx, baseY+h*0.5, zFace-depth*0.5, w, h, depth)
	mtvnAddLeadedWindow(p, cx, baseY+h*0.48, zFace, 0, w*0.64, h*0.64, true)
	mtvnAddPortalGableZ(p, cx, baseY+h, zFace-depth-0.15, w+0.28, depth+0.42, w*0.42)
}

func mtvnAddCurvedJapaneseRoof(p *mtvnParts, L, W, eaveY, rise, overX, overZ, thick float64) {
	halfL := L * 0.5
	halfW := W * 0.5
	roofL := L + overX*2

	// Gable end triangles.
	mtvnAddGableTriangle(p.wall, -halfL, eaveY, -halfW, halfW, rise, -1)
	mtvnAddGableTriangle(p.wall, halfL, eaveY, -halfW, halfW, rise, 1)

	// Curved roof slopes on +Z and -Z.
	mtvnAddCurvedEaveSlope(p.roof, 0, eaveY+rise, 0, halfW+overZ, roofL, rise+0.28, thick, 5)
	mtvnAddCurvedEaveSlope(p.roof, 0, eaveY+rise, 0, -(halfW + overZ), roofL, rise+0.28, thick, 5)

	// Prominent kawara ridge beam & onigawara end-caps.
	p.roof.AddBox(0, eaveY+rise+0.18, 0, roofL+0.28, 0.28, 0.30)
	for _, sx := range []float64{-1, 1} {
		p.roof.AddBox(sx*(roofL*0.5+0.12), eaveY+rise+0.34, 0, 0.22, 0.36, 0.38)
	}
}

func mtvnAddCurvedEaveSlope(sub *mtvnSubmesh, cx, topY, zStart, zEnd, spanX, dropY, thick float64, steps int) {
	// Concave parabolic sag (steep near ridge, flaring gently outward at eaves).
	prevZ := zStart
	prevY := topY
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Concave curve: drops faster near ridge, levels out near eave.
		curve := 1.0 - math.Pow(1.0-t, 1.55)
		nz := zStart + (zEnd-zStart)*t
		ny := topY - dropY*curve
		mtvnAddSlopedRoofSlab(sub, cx, prevY, prevZ, cx, ny, nz, spanX, thick)
		prevZ, prevY = nz, ny
	}
}

func mtvnAddStoneChimney(p *mtvnParts, x, z, topY, w, d float64) {
	baseH := topY * 0.42
	p.stone.AddBox(x, baseH*0.5, z, w*1.18, baseH, d*1.18)
	midH := topY - baseH
	p.stone.AddBox(x, baseH+midH*0.5, z, w, midH, d)
	// Corbelled stone crown & chimney pot.
	p.stone.AddBox(x, topY+0.10, z, w*1.22, 0.20, d*1.22)
	p.stone.AddCylinder(x, topY+0.20, z, w*0.24, w*0.20, 0.42, 12)
}

func mtvnAddHangingSign(p *mtvnParts, x, y, wallZ float64, segments int) {
	armLen := 1.15
	// Wrought-iron bracket arm & diagonal scroll strut.
	p.iron.AddBox(x, y, wallZ+armLen*0.5, 0.06, 0.06, armLen)
	p.iron.AddBeam(x, y-0.46, wallZ+0.04, x, y-0.02, wallZ+armLen*0.72, 0.05)
	p.iron.AddBox(x, y-0.20, wallZ+0.04, 0.14, 0.62, 0.06)
	// Dual hanging iron chains.
	for _, dz := range []float64{0.34, 0.90} {
		p.iron.AddCylinder(x, y-0.22, wallZ+dz, 0.018, 0.018, 0.22, 8)
	}
	// Framed wooden tavern signboard.
	p.timber.AddBox(x, y-0.56, wallZ+0.62, 0.07, 0.66, 0.82)
	p.iron.AddBox(x, y-0.56, wallZ+0.62, 0.04, 0.72, 0.88)
	// Small warm lantern hanging from the tip of the bracket.
	mtvnAddLantern(p, x, y-0.30, wallZ+armLen-0.04, 0.12, 0.26, segments)
}

func mtvnAddLantern(p *mtvnParts, x, y, z, r, h float64, segments int) {
	p.iron.AddCylinder(x, y+h*0.5, z, r*1.15, r*0.45, h*0.28, segments)
	p.glass.AddCylinder(x, y-h*0.5, z, r*0.82, r*0.95, h, segments)
	p.iron.AddCylinder(x, y-h*0.5-h*0.14, z, r*0.75, r*0.90, h*0.14, segments)
}

func mtvnAddChochinLantern(p *mtvnParts, x, y, z, r, h float64, segments int) {
	// Glowing ribbed paper lantern body (tapered 3-tier approximation of ovoid).
	p.glass.AddCylinder(x, y-h*0.5, z, r*0.62, r, h*0.30, segments)
	p.glass.AddCylinder(x, y-h*0.20, z, r, r, h*0.40, segments)
	p.glass.AddCylinder(x, y+h*0.20, z, r, r*0.62, h*0.30, segments)
	// Dark lacquer top and bottom rims + hanging cord.
	p.iron.AddCylinder(x, y+h*0.5, z, r*0.68, r*0.62, 0.06, segments)
	p.iron.AddCylinder(x, y-h*0.5-0.06, z, r*0.62, r*0.68, 0.06, segments)
	p.iron.AddCylinder(x, y+h*0.56, z, 0.015, 0.015, 0.30, 8)
}

func mtvnAddFireBrazier(p *mtvnParts, x, z, h float64, segments int) {
	// Stout timber post with iron fire bowl and glowing ember core.
	p.timber.AddCylinder(x, 0, z, 0.14, 0.11, h*0.76, segments)
	p.iron.AddCylinder(x, h*0.74, z, 0.16, 0.34, h*0.20, segments)
	p.iron.AddCylinder(x, h*0.94, z, 0.36, 0.36, 0.06, segments)
	p.glass.AddCylinder(x, h*0.92, z, 0.26, 0.14, 0.24, segments)
}

func mtvnAddAleBarrel(p *mtvnParts, x, baseY, z, r, h float64, segments int) {
	// 3-section coopered wooden barrel with bulged belly.
	p.timber.AddCylinder(x, baseY, z, r*0.84, r, h*0.32, segments)
	p.timber.AddCylinder(x, baseY+h*0.32, z, r, r, h*0.36, segments)
	p.timber.AddCylinder(x, baseY+h*0.68, z, r, r*0.84, h*0.32, segments)
	// Dual iron barrel hoops.
	p.iron.AddCylinder(x, baseY+h*0.20, z, r*0.96, r*0.98, 0.045, segments)
	p.iron.AddCylinder(x, baseY+h*0.76, z, r*0.98, r*0.96, 0.045, segments)
}

func mtvnAddGableTriangle(sub *mtvnSubmesh, x, baseY, z0, z1, rise, dirX float64) {
	zm := (z0 + z1) * 0.5
	if dirX > 0 {
		sub.AddFlatTri(x, baseY, z1, x, baseY, z0, x, baseY+rise, zm, 0, 0, z1-z0, 0, (z1-z0)*0.5, rise)
	} else {
		sub.AddFlatTri(x, baseY, z0, x, baseY, z1, x, baseY+rise, zm, 0, 0, z1-z0, 0, (z1-z0)*0.5, rise)
	}
}

// mtvnAddSlopedRoofSlab adds a pitched roof slab spanning X (width spanX) from (y0, z0) to (y1, z1).
func mtvnAddSlopedRoofSlab(sub *mtvnSubmesh, cx, y0, z0, _ float64, y1, z1, spanX, thick float64) {
	dy := y1 - y0
	dz := z1 - z0
	slopeLen := math.Hypot(dy, dz)
	if slopeLen < 1e-6 {
		return
	}
	angleX := math.Atan2(-dy, dz)
	sub.AddOrientedBox(cx, (y0+y1)*0.5, (z0+z1)*0.5, spanX, thick, slopeLen, angleX, 0, 0)
}

// mtvnAddSlopedRoofSlabX adds a pitched roof slab spanning Z (length spanZ) from (x0, y0) to (x1, y1).
func mtvnAddSlopedRoofSlabX(sub *mtvnSubmesh, x0, y0, cz, x1, y1, _ float64, spanZ, thick float64) {
	dx := x1 - x0
	dy := y1 - y0
	slopeLen := math.Hypot(dx, dy)
	if slopeLen < 1e-6 {
		return
	}
	angleZ := math.Atan2(dy, dx)
	sub.AddOrientedBox((x0+x1)*0.5, (y0+y1)*0.5, cz, slopeLen, thick, spanZ, 0, 0, angleZ)
}

// -----------------------------------------------------------------------------
// Low-level Geometry Primitives & Helpers (prefix: mtvn)
// -----------------------------------------------------------------------------

type mtvnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtvnSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtvnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtvnSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtvnSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	i0 := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	i1 := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	i2 := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(i0, i1, i2)
}

func (m *mtvnSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddOrientedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// addOrientedBox appends an oriented rectangular prism with outward unit normals and metric UVs.
func (m *mtvnSubmesh) AddOrientedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rot := func(x, y, z float64) (float64, float64, float64) {
		if rx != 0 {
			c, s := math.Cos(rx), math.Sin(rx)
			y, z = y*c-z*s, y*s+z*c
		}
		if ry != 0 {
			c, s := math.Cos(ry), math.Sin(ry)
			x, z = x*c+z*s, -x*s+z*c
		}
		if rz != 0 {
			c, s := math.Cos(rz), math.Sin(rz)
			x, y = x*c-y*s, x*s+y*c
		}
		return x, y, z
	}
	emitFace := func(pts [4][3]float64, n [3]float64, uSpan, vSpan float64) {
		nx, ny, nz := rot(n[0], n[1], n[2])
		var idx [4]uint32
		uvs := [4][2]float64{{0, 0}, {uSpan, 0}, {uSpan, vSpan}, {0, vSpan}}
		for i := 0; i < 4; i++ {
			px, py, pz := rot(pts[i][0], pts[i][1], pts[i][2])
			idx[i] = m.AddVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}

	// +Z front
	emitFace([4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [3]float64{0, 0, 1}, sx, sy)
	// -Z back
	emitFace([4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [3]float64{0, 0, -1}, sx, sy)
	// +X right
	emitFace([4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [3]float64{1, 0, 0}, sz, sy)
	// -X left
	emitFace([4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [3]float64{-1, 0, 0}, sz, sy)
	// +Y top
	emitFace([4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [3]float64{0, 1, 0}, sx, sz)
	// -Y bottom
	emitFace([4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [3]float64{0, -1, 0}, sx, sz)
}

// addBeam creates a square-section timber/iron strut connecting (x0,y0,z0) to (x1,y1,z1).
func (m *mtvnSubmesh) AddBeam(x0, y0, z0, x1, y1, z1, thickness float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	tx, ty, tz := dx/length, dy/length, dz/length
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	// Right = cross(up, tangent)
	rx := upY*tz - upZ*ty
	ry := upZ*tx - upX*tz
	rz := upX*ty - upY*tx
	rx, ry, rz = mtvnNormalize3(rx, ry, rz)
	// Bitangent = cross(tangent, right)
	bx := ty*rz - tz*ry
	by := tz*rx - tx*rz
	bz := tx*ry - ty*rx
	bx, by, bz = mtvnNormalize3(bx, by, bz)

	ht := thickness * 0.5
	pt := func(base [3]float64, sr, sb float64) [3]float64 {
		return [3]float64{
			base[0] + rx*sr*ht + bx*sb*ht,
			base[1] + ry*sr*ht + by*sb*ht,
			base[2] + rz*sr*ht + bz*sb*ht,
		}
	}
	p0 := [3]float64{x0, y0, z0}
	p1 := [3]float64{x1, y1, z1}

	emitQuad := func(a, b, c, d [3]float64, nx, ny, nz, uSpan, vSpan float64) {
		i0 := m.AddVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
		i1 := m.AddVertex(b[0], b[1], b[2], nx, ny, nz, uSpan, 0)
		i2 := m.AddVertex(c[0], c[1], c[2], nx, ny, nz, uSpan, vSpan)
		i3 := m.AddVertex(d[0], d[1], d[2], nx, ny, nz, 0, vSpan)
		m.AddTri(i0, i1, i2)
		m.AddTri(i0, i2, i3)
	}

	// Four longitudinal faces.
	emitQuad(pt(p0, 1, -1), pt(p1, 1, -1), pt(p1, 1, 1), pt(p0, 1, 1), rx, ry, rz, length, thickness)
	emitQuad(pt(p0, -1, 1), pt(p1, -1, 1), pt(p1, -1, -1), pt(p0, -1, -1), -rx, -ry, -rz, length, thickness)
	emitQuad(pt(p0, 1, 1), pt(p1, 1, 1), pt(p1, -1, 1), pt(p0, -1, 1), bx, by, bz, length, thickness)
	emitQuad(pt(p0, -1, -1), pt(p1, -1, -1), pt(p1, 1, -1), pt(p0, 1, -1), -bx, -by, -bz, length, thickness)
	// End caps.
	emitQuad(pt(p0, -1, -1), pt(p0, -1, 1), pt(p0, 1, 1), pt(p0, 1, -1), -tx, -ty, -tz, thickness, thickness)
	emitQuad(pt(p1, -1, 1), pt(p1, -1, -1), pt(p1, 1, -1), pt(p1, 1, 1), tx, ty, tz, thickness, thickness)
}

// addCylinder appends a closed vertical frustum/cylinder from baseY to baseY+h.
func (m *mtvnSubmesh) AddCylinder(cx, baseY, cz, rBot, rTop, h float64, segments int) {
	if segments < 3 || h <= 0 {
		return
	}
	slopeY := (rBot - rTop) / h
	for i := 0; i < segments; i++ {
		t0 := float64(i) / float64(segments)
		t1 := float64(i+1) / float64(segments)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i0 := m.AddVertex(cx+c0*rBot, baseY, cz+s0*rBot, c0, slopeY, s0, t0, 0)
		i1 := m.AddVertex(cx+c1*rBot, baseY, cz+s1*rBot, c1, slopeY, s1, t1, 0)
		i2 := m.AddVertex(cx+c1*rTop, baseY+h, cz+s1*rTop, c1, slopeY, s1, t1, h)
		i3 := m.AddVertex(cx+c0*rTop, baseY+h, cz+s0*rTop, c0, slopeY, s0, t0, h)
		m.AddTri(i0, i2, i1)
		m.AddTri(i0, i3, i2)
	}
	// Top cap.
	topCenter := m.AddVertex(cx, baseY+h, cz, 0, 1, 0, 0.5, 0.5)
	for i := 0; i < segments; i++ {
		a0 := float64(i) / float64(segments) * 2 * math.Pi
		a1 := float64(i+1) / float64(segments) * 2 * math.Pi
		v0 := m.AddVertex(cx+math.Cos(a0)*rTop, baseY+h, cz+math.Sin(a0)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := m.AddVertex(cx+math.Cos(a1)*rTop, baseY+h, cz+math.Sin(a1)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.AddTri(topCenter, v1, v0)
	}
	// Bottom cap.
	botCenter := m.AddVertex(cx, baseY, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < segments; i++ {
		a0 := float64(i) / float64(segments) * 2 * math.Pi
		a1 := float64(i+1) / float64(segments) * 2 * math.Pi
		v0 := m.AddVertex(cx+math.Cos(a0)*rBot, baseY, cz+math.Sin(a0)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := m.AddVertex(cx+math.Cos(a1)*rBot, baseY, cz+math.Sin(a1)*rBot, 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.AddTri(botCenter, v0, v1)
	}
}

func mtvnGroundParts(p *mtvnParts) {
	subs := []*mtvnSubmesh{p.wall, p.stone, p.timber, p.roof, p.glass, p.iron}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

type mtvnRNG struct {
	state uint64
}

func mtvnNewRNG(seed int64) *mtvnRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtvnRNG{state: s}
}

func (r *mtvnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtvnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mtvnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtvnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtvnMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mtvnClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mtvnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtvnParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("want #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mtvnSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mtvnSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mtvnSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mtvnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtvnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mtvn-*.tmp")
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
