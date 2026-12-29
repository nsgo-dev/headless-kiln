package authormeshuvcopy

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
	mtnlDefaultStyle  = "mine"
	mtnlDefaultLength = 6.0
	mtnlDefaultWidth  = 3.6
	mtnlDefaultHeight = 3.2
	mtnlDefaultRibs   = 4

	mtnlMinLength = 1.0
	mtnlMaxLength = 40.0
	mtnlMinWidth  = 1.5
	mtnlMaxWidth  = 20.0
	mtnlMinHeight = 1.8
	mtnlMaxHeight = 16.0
	mtnlMinRibs   = 2
	mtnlMaxRibs   = 12
)

// MeshTunnelOptions configures BuildMeshTunnel and WriteMeshTunnelGLB for
// procedural modular interior-shell walkable tunnels (mineshaft, sewer, metro,
// highway, and sci-fi corridor).
type MeshTunnelOptions struct {
	// Style selects the tunnel archetype:
	// mine, sewer, metro, highway, or scifi (default "mine").
	Style string
	// Length is the tunnel module span along Z in meters (default 6.0, range [1.0, 40.0]).
	Length float64
	// Width is the interior tunnel width along X in meters (default 3.6, range [1.5, 20.0]).
	Width float64
	// Height is the interior tunnel height along Y in meters (default 3.2, range [1.8, 16.0]).
	Height float64
	// Ribs is the number of structural arch or timber support ribs along Length (default 4, range [2, 12]).
	Ribs int
	// Lit adds glowing emissive ceiling or wall light fixtures (default true).
	Lit bool
	// WallColor overrides the primary wall/vault color in #RRGGBB hex (empty uses style default).
	WallColor string
	// RibColor overrides the structural rib/timber/steel color in #RRGGBB hex (empty uses style default).
	RibColor string
	// GlowColor overrides the emissive light fixture color in #RRGGBB hex (empty uses style default).
	GlowColor string
}

// DefaultMeshTunnelOptions returns the default options for BuildMeshTunnel and WriteMeshTunnelGLB.
func DefaultMeshTunnelOptions() MeshTunnelOptions {
	return MeshTunnelOptions{
		Style:  mtnlDefaultStyle,
		Length: mtnlDefaultLength,
		Width:  mtnlDefaultWidth,
		Height: mtnlDefaultHeight,
		Ribs:   mtnlDefaultRibs,
		Lit:    true,
	}
}

// MeshTunnelReport summarizes a BuildMeshTunnel or WriteMeshTunnelGLB run.
type MeshTunnelReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Ribs      int        `json:"ribs"`
	Lit       bool       `json:"lit"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtnlNormalizedOpts struct {
	style     string
	length    float64
	width     float64
	height    float64
	ribs      int
	lit       bool
	wallColor [3]float64
	ribColor  [3]float64
	glowColor [3]float64
}

func mtnlStyleDefaultColors(style string) (wallHex, ribHex, glowHex string) {
	switch style {
	case "sewer":
		return "#6d5c50", "#585550", "#c8e08a"
	case "metro":
		return "#787c80", "#5f6469", "#e8f4ff"
	case "highway":
		return "#888b8e", "#686c70", "#fff0cc"
	case "scifi":
		return "#4e5864", "#363e48", "#4de8ff"
	default: // mine
		return "#5c5248", "#6e4b2c", "#ffbe66"
	}
}

func mtnlNormalizeOptions(opts MeshTunnelOptions) (mtnlNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtnlDefaultStyle
	}
	switch style {
	case "mine", "sewer", "metro", "highway", "scifi":
	default:
		return mtnlNormalizedOpts{}, fmt.Errorf("gen mesh tunnel: style must be mine, sewer, metro, highway, or scifi, got %q", opts.Style)
	}

	if !mtnlIsFinite(opts.Length) || opts.Length < mtnlMinLength || opts.Length > mtnlMaxLength {
		return mtnlNormalizedOpts{}, fmt.Errorf("gen mesh tunnel: length must be finite and in [%v, %v], got %v", mtnlMinLength, mtnlMaxLength, opts.Length)
	}
	if !mtnlIsFinite(opts.Width) || opts.Width < mtnlMinWidth || opts.Width > mtnlMaxWidth {
		return mtnlNormalizedOpts{}, fmt.Errorf("gen mesh tunnel: width must be finite and in [%v, %v], got %v", mtnlMinWidth, mtnlMaxWidth, opts.Width)
	}
	if !mtnlIsFinite(opts.Height) || opts.Height < mtnlMinHeight || opts.Height > mtnlMaxHeight {
		return mtnlNormalizedOpts{}, fmt.Errorf("gen mesh tunnel: height must be finite and in [%v, %v], got %v", mtnlMinHeight, mtnlMaxHeight, opts.Height)
	}
	if opts.Ribs < mtnlMinRibs || opts.Ribs > mtnlMaxRibs {
		return mtnlNormalizedOpts{}, fmt.Errorf("gen mesh tunnel: ribs must be in [%d, %d], got %d", mtnlMinRibs, mtnlMaxRibs, opts.Ribs)
	}

	defWall, defRib, defGlow := mtnlStyleDefaultColors(style)
	wallHex := strings.TrimSpace(opts.WallColor)
	if wallHex == "" {
		wallHex = defWall
	}
	ribHex := strings.TrimSpace(opts.RibColor)
	if ribHex == "" {
		ribHex = defRib
	}
	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = defGlow
	}

	wallCol, err := mtnlParseHexRGBLinear(wallHex)
	if err != nil {
		return mtnlNormalizedOpts{}, diag.Usagef("-wall-color: %v", err)
	}
	ribCol, err := mtnlParseHexRGBLinear(ribHex)
	if err != nil {
		return mtnlNormalizedOpts{}, diag.Usagef("-rib-color: %v", err)
	}
	glowCol, err := mtnlParseHexRGBLinear(glowHex)
	if err != nil {
		return mtnlNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mtnlNormalizedOpts{
		style:     style,
		length:    opts.Length,
		width:     opts.Width,
		height:    opts.Height,
		ribs:      opts.Ribs,
		lit:       opts.Lit,
		wallColor: wallCol,
		ribColor:  ribCol,
		glowColor: glowCol,
	}, nil
}

// BuildMeshTunnel procedurally constructs a multi-material walkable interior
// tunnel module grounded at Y = 0 and open at Z = ±Length/2.
func BuildMeshTunnel(opts MeshTunnelOptions) (*scenemodel.Built, MeshTunnelReport, error) {
	cfg, err := mtnlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTunnelReport{}, err
	}

	b := mtnlNewBuilder(cfg)
	switch cfg.style {
	case "mine":
		mtnlBuildMine(b, cfg)
	case "sewer":
		mtnlBuildSewer(b, cfg)
	case "metro":
		mtnlBuildMetro(b, cfg)
	case "highway":
		mtnlBuildHighway(b, cfg)
	case "scifi":
		mtnlBuildSciFi(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshTunnelGLB generates a procedural tunnel module and writes it atomically to outPath.
func WriteMeshTunnelGLB(outPath string, opts MeshTunnelOptions) (MeshTunnelReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTunnelReport{}, errors.New("gen mesh tunnel: output path is required")
	}

	built, rep, err := BuildMeshTunnel(opts)
	if err != nil {
		return MeshTunnelReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTunnelReport{}, fmt.Errorf("gen mesh tunnel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTunnelReport{}, fmt.Errorf("gen mesh tunnel: mkdir: %w", err)
	}
	if err := mtnlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTunnelReport{}, fmt.Errorf("gen mesh tunnel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mtnlMatSlot int

const (
	mtnlMatWall mtnlMatSlot = iota
	mtnlMatFloor
	mtnlMatRib
	mtnlMatTrim
	mtnlMatAccent
	mtnlMatGlow
	mtnlMatCount
)

type mtnlBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtnlBuilder struct {
	buckets [mtnlMatCount]*mtnlBucket
}

func mtnlNewBuilder(cfg mtnlNormalizedOpts) *mtnlBuilder {
	var (
		wallRough, wallMetal     float32 = 0.88, 0.0
		ribRough, ribMetal       float32 = 0.78, 0.0
		floorCol                 [3]float64
		floorRough, floorMetal   float32 = 0.90, 0.0
		trimCol                  [3]float64
		trimRough, trimMetal     float32 = 0.75, 0.0
		accentCol                [3]float64
		accentRough, accentMetal float32 = 0.45, 0.75
	)

	switch cfg.style {
	case "mine":
		wallRough, wallMetal = 0.94, 0.0
		ribRough, ribMetal = 0.80, 0.0
		floorCol = mtnlRGBLinear(0.32, 0.26, 0.20) // compacted dirt
		floorRough, floorMetal = 0.95, 0.0
		trimCol = mtnlScaleColor(cfg.ribColor, 0.82) // overhead lagging planks
		trimRough, trimMetal = 0.84, 0.0
		accentCol = mtnlRGBLinear(0.24, 0.25, 0.27) // wrought iron brackets & rails
		accentRough, accentMetal = 0.48, 0.82
	case "sewer":
		wallRough, wallMetal = 0.84, 0.0
		ribRough, ribMetal = 0.86, 0.0
		floorCol = mtnlRGBLinear(0.24, 0.24, 0.22) // wet stone channel floor
		floorRough, floorMetal = 0.55, 0.0
		trimCol = mtnlRGBLinear(0.42, 0.41, 0.38) // raised stone walkways
		trimRough, trimMetal = 0.80, 0.0
		accentCol = mtnlRGBLinear(0.11, 0.18, 0.15) // murky sewer water & iron cages
		accentRough, accentMetal = 0.14, 0.08
	case "metro":
		wallRough, wallMetal = 0.82, 0.0
		ribRough, ribMetal = 0.80, 0.0
		floorCol = mtnlRGBLinear(0.34, 0.35, 0.36) // concrete trackbed
		floorRough, floorMetal = 0.86, 0.0
		trimCol = mtnlRGBLinear(0.26, 0.28, 0.31) // steel cable trays & lamp housings
		trimRough, trimMetal = 0.42, 0.72
		accentCol = mtnlRGBLinear(0.36, 0.34, 0.32) // subway rails
		accentRough, accentMetal = 0.38, 0.85
	case "highway":
		wallRough, wallMetal = 0.80, 0.0
		ribRough, ribMetal = 0.82, 0.0
		floorCol = mtnlRGBLinear(0.16, 0.17, 0.18) // dark asphalt deck
		floorRough, floorMetal = 0.88, 0.0
		trimCol = mtnlRGBLinear(0.84, 0.83, 0.78) // glossy tiled lower wall band
		trimRough, trimMetal = 0.30, 0.0
		accentCol = mtnlRGBLinear(0.90, 0.74, 0.18) // highway lane stripe
		accentRough, accentMetal = 0.65, 0.0
	case "scifi":
		wallRough, wallMetal = 0.42, 0.55
		ribRough, ribMetal = 0.36, 0.78
		floorCol = mtnlRGBLinear(0.22, 0.25, 0.29) // armored floor grate deck
		floorRough, floorMetal = 0.45, 0.68
		trimCol = mtnlRGBLinear(0.54, 0.58, 0.62) // brushed conduit pipes & rails
		trimRough, trimMetal = 0.32, 0.82
		accentCol = mtnlRGBLinear(0.14, 0.16, 0.19) // recessed dark deck vents
		accentRough, accentMetal = 0.55, 0.60
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32, emissive math3d.Vec3) *mtnlBucket {
		return &mtnlBucket{
			name: name,
			material: scenemodel.Material{
				Name: name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
				Emissive:  emissive,
			},
		}
	}

	glowEmissive := math3d.Vec3{
		X: float32(cfg.glowColor[0] * 2.4),
		Y: float32(cfg.glowColor[1] * 2.4),
		Z: float32(cfg.glowColor[2] * 2.4),
	}

	b := &mtnlBuilder{}
	b.buckets[mtnlMatWall] = makeBucket("tunnel_wall", cfg.wallColor, wallRough, wallMetal, math3d.Vec3{})
	b.buckets[mtnlMatFloor] = makeBucket("tunnel_floor", floorCol, floorRough, floorMetal, math3d.Vec3{})
	b.buckets[mtnlMatRib] = makeBucket("tunnel_rib", cfg.ribColor, ribRough, ribMetal, math3d.Vec3{})
	b.buckets[mtnlMatTrim] = makeBucket("tunnel_trim", trimCol, trimRough, trimMetal, math3d.Vec3{})
	b.buckets[mtnlMatAccent] = makeBucket("tunnel_accent", accentCol, accentRough, accentMetal, math3d.Vec3{})
	b.buckets[mtnlMatGlow] = makeBucket("tunnel_glow", cfg.glowColor, 0.20, 0.0, glowEmissive)
	return b
}

func (b *mtnlBuilder) Finalize(cfg mtnlNormalizedOpts) (*scenemodel.Built, MeshTunnelReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	for _, bk := range b.buckets {
		for _, p := range bk.positions {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshTunnelReport{}, errors.New("gen mesh tunnel: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		for _, p := range bk.positions {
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   bk.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tunnel")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTunnelReport{}, fmt.Errorf("gen mesh tunnel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tunnel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tunnel",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshTunnelReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Ribs:      cfg.ribs,
		Lit:       cfg.lit,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mtnlCleanVec3(bMin),
		BoundsMax: mtnlCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Mine (Timber-shored subterranean mineshaft tunnel)
// ---------------------------------------------------------------------------

func mtnlBuildMine(b *mtnlBuilder, cfg mtnlNormalizedOpts) {
	halfW := cfg.width * 0.5
	h := cfg.height
	halfL := cfg.length * 0.5

	// Flat walkable dirt floor at Y = 0 (CCW left -> right gives +Y inward normal).
	mtnlAddInteriorLoft(b.buckets[mtnlMatFloor], [][2]float64{
		{-halfW, 0},
		{halfW, 0},
	}, -halfL, halfL, 4, 2.0, nil)

	// Rough rock cavern walls and vaulted ceiling traced CCW from bottom-right -> ceiling -> bottom-left.
	// Ends at Z = ±halfL have zero displacement so adjacent modules snap seamlessly.
	rockProfile := [][2]float64{
		{halfW, 0},
		{halfW * 1.03, h * 0.30},
		{halfW * 0.99, h * 0.62},
		{halfW * 0.86, h * 0.88},
		{halfW * 0.44, h * 1.00},
		{0, h * 1.03},
		{-halfW * 0.44, h * 1.00},
		{-halfW * 0.86, h * 0.88},
		{-halfW * 0.99, h * 0.62},
		{-halfW * 1.03, h * 0.30},
		{-halfW, 0},
	}
	zSteps := cfg.ribs * 3
	if zSteps < 8 {
		zSteps = 8
	}
	rockAmp := math.Min(0.09, cfg.width*0.03)
	mtnlAddInteriorLoft(b.buckets[mtnlMatWall], rockProfile, -halfL, halfL, zSteps, 2.0, func(pi, zi int, x, y, z float64) (float64, float64) {
		if zi == 0 || zi == zSteps || pi == 0 || pi == len(rockProfile)-1 {
			return 0, 0
		}
		// Deterministic hash-like trig displacement for rough hand-hewn rock facets.
		h1 := math.Sin(float64(pi)*2.17 + float64(zi)*1.63)
		h2 := math.Cos(float64(pi)*3.41 - float64(zi)*2.29)
		return h1 * rockAmp, h2 * rockAmp * 0.65
	})

	// Heavy wooden H-frame support bents evenly spaced along Z.
	postW := mtnlClamp(cfg.width*0.065, 0.14, 0.34)
	postX := halfW - postW*0.60
	capY := h - postW*1.15
	braceLen := math.Min(cfg.width*0.24, h*0.26)

	for i := 0; i < cfg.ribs; i++ {
		rz := mtnlRibZ(i, cfg.ribs, cfg.length)

		// Left and right slightly battered vertical timber posts + sill foot blocks.
		for _, side := range []float64{-1, 1} {
			// Sill foot block grounded at Y = 0.
			mtnlAddBox(b.buckets[mtnlMatRib], side*postX, postW*0.22, rz, postW*1.35, postW*0.44, postW*1.35, 0, 0, 0)
			// Vertical timber post rising from sill to cap beam.
			postH := capY - postW*0.44
			mtnlAddBox(b.buckets[mtnlMatRib], side*postX, postW*0.44+postH*0.5, rz, postW, postH, postW, 0, 0, 0)
			// Diagonal 45-degree knee brace in upper corner.
			bx := side * (postX - braceLen*0.36)
			by := capY - braceLen*0.36
			mtnlAddBox(b.buckets[mtnlMatRib], bx, by, rz, braceLen, postW*0.62, postW*0.72, 0, 0, -side*math.Pi*0.25)
			// Wrought-iron corner strap plate.
			mtnlAddBox(b.buckets[mtnlMatAccent], side*(postX-postW*0.52), capY-postW*0.15, rz, 0.025, postW*0.95, postW*1.08, 0, 0, 0)
		}

		// Heavy horizontal overhead cap beam spanning across both posts.
		capSpan := postX*2 + postW*1.25
		mtnlAddBox(b.buckets[mtnlMatRib], 0, capY+postW*0.5, rz, capSpan, postW, postW*1.05, 0, 0, 0)

		// Optional hanging warm mine lanterns mounted on alternating posts.
		if cfg.lit {
			side := 1.0
			if i%2 == 1 {
				side = -1.0
			}
			lx := side * (postX - postW*0.85)
			ly := capY - postW*1.4
			// Iron wall bracket arm.
			mtnlAddBox(b.buckets[mtnlMatAccent], side*(postX-postW*0.62), ly+0.14, rz, postW*0.65, 0.035, 0.035, 0, 0, 0)
			// Lantern cap and base.
			mtnlAddBox(b.buckets[mtnlMatAccent], lx, ly+0.10, rz, 0.14, 0.04, 0.14, 0, 0, 0)
			mtnlAddBox(b.buckets[mtnlMatAccent], lx, ly-0.11, rz, 0.14, 0.04, 0.14, 0, 0, 0)
			// Glowing amber lantern glass core.
			mtnlAddBox(b.buckets[mtnlMatGlow], lx, ly-0.005, rz, 0.10, 0.17, 0.10, 0, 0, 0)
		}
	}

	// Longitudinal overhead lagging planks resting above the cap beams across the full module length.
	plankCount := 5
	plankThick := mtnlClamp(postW*0.28, 0.04, 0.09)
	plankY := capY + postW + plankThick*0.5
	plankSpanW := postX * 1.92
	plankW := (plankSpanW / float64(plankCount)) * 0.86
	for p := 0; p < plankCount; p++ {
		frac := (float64(p) + 0.5) / float64(plankCount)
		px := -plankSpanW*0.5 + frac*plankSpanW
		mtnlAddBox(b.buckets[mtnlMatTrim], px, plankY, 0, plankW, plankThick, cfg.length, 0, 0, 0)
	}

	// Upper side wall lagging boards behind the posts.
	for _, side := range []float64{-1, 1} {
		lx := side * (postX + postW*0.58)
		mtnlAddBox(b.buckets[mtnlMatTrim], lx, capY*0.72, 0, plankThick, postW*1.1, cfg.length, 0, 0, 0)
		mtnlAddBox(b.buckets[mtnlMatTrim], lx, capY*0.42, 0, plankThick, postW*1.1, cfg.length, 0, 0, 0)
	}

	// Low-profile minecart track rails & wooden sleepers grounded on the dirt floor.
	gauge := mtnlClamp(cfg.width*0.30, 0.60, 1.25)
	sleeperCount := int(math.Round(cfg.length / 0.75))
	if sleeperCount < 4 {
		sleeperCount = 4
	}
	for s := 0; s < sleeperCount; s++ {
		sz := -halfL + (float64(s)+0.5)*cfg.length/float64(sleeperCount)
		mtnlAddBox(b.buckets[mtnlMatTrim], 0, 0.015, sz, gauge+0.42, 0.03, 0.11, 0, 0, 0)
	}
	for _, side := range []float64{-1, 1} {
		mtnlAddBox(b.buckets[mtnlMatAccent], side*gauge*0.5, 0.05, 0, 0.045, 0.045, cfg.length, 0, 0, 0)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Sewer (Arched brick/stone subterranean city sewer tunnel)
// ---------------------------------------------------------------------------

func mtnlBuildSewer(b *mtnlBuilder, cfg mtnlNormalizedOpts) {
	halfW := cfg.width * 0.5
	h := cfg.height
	halfL := cfg.length * 0.5

	chanHalfW := halfW * 0.42
	walkY := mtnlClamp(h*0.11, 0.24, 0.50)
	springY := math.Max(walkY+0.55, h*0.48)
	archH := math.Max(0.45, h-springY)

	// Sunken central drainage channel floor & sloped channel side walls grounded at Y = 0.
	mtnlAddInteriorLoft(b.buckets[mtnlMatFloor], [][2]float64{
		{-chanHalfW, walkY},
		{-chanHalfW * 0.84, 0},
		{chanHalfW * 0.84, 0},
		{chanHalfW, walkY},
	}, -halfL, halfL, 2, 1.5, nil)

	// Shallow murky water strip inside the sunken drainage channel.
	waterY := walkY * 0.30
	waterHalfW := chanHalfW * (0.84 + 0.16*(waterY/walkY))
	mtnlAddInteriorLoft(b.buckets[mtnlMatAccent], [][2]float64{
		{-waterHalfW, waterY},
		{waterHalfW, waterY},
	}, -halfL, halfL, 2, 1.5, nil)

	// Raised side maintenance walkways on both -X and +X.
	for _, side := range []float64{-1, 1} {
		walkW := halfW - chanHalfW
		walkCX := side * (chanHalfW + walkW*0.5)
		// Walkway deck surface (inward-facing top strip) + coping curb lip.
		if side < 0 {
			mtnlAddInteriorLoft(b.buckets[mtnlMatTrim], [][2]float64{
				{-halfW, walkY},
				{-chanHalfW, walkY},
			}, -halfL, halfL, 2, 1.5, nil)
		} else {
			mtnlAddInteriorLoft(b.buckets[mtnlMatTrim], [][2]float64{
				{chanHalfW, walkY},
				{halfW, walkY},
			}, -halfL, halfL, 2, 1.5, nil)
		}
		// Stone coping curb at the channel edge.
		mtnlAddBox(b.buckets[mtnlMatTrim], side*(chanHalfW+0.07), walkY+0.025, 0, 0.14, 0.05, cfg.length, 0, 0, 0)
		_ = walkCX
	}

	// Arched brick/stone vault shell traced CCW from right walkway -> arch crown -> left walkway.
	archSegs := 16
	vaultProfile := make([][2]float64, 0, archSegs+3)
	vaultProfile = append(vaultProfile, [2]float64{halfW, walkY})
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		x := halfW * math.Cos(ang)
		y := springY + archH*math.Sin(ang)
		vaultProfile = append(vaultProfile, [2]float64{x, y})
	}
	vaultProfile = append(vaultProfile, [2]float64{-halfW, walkY})
	mtnlAddInteriorLoft(b.buckets[mtnlMatWall], vaultProfile, -halfL, halfL, 4, 2.0, nil)

	// Periodic projecting dressed stone arch ribs + keystone block at crown.
	ribDepth := mtnlClamp(cfg.length/float64(cfg.ribs)*0.18, 0.18, 0.42)
	ribThick := mtnlClamp(cfg.width*0.048, 0.10, 0.24)
	for i := 0; i < cfg.ribs; i++ {
		rz := mtnlRibZ(i, cfg.ribs, cfg.length)
		mtnlAddArchRib(b.buckets[mtnlMatRib], vaultProfile, rz, ribDepth, ribThick)
		// Slightly deeper keystone block at the arch apex.
		mtnlAddBox(b.buckets[mtnlMatRib], 0, h-ribThick*0.65, rz, ribThick*1.6, ribThick*1.3, ribDepth*1.12, 0, 0, 0)

		// Optional caged sewer wall sconces along springline.
		if cfg.lit {
			side := 1.0
			if i%2 == 1 {
				side = -1.0
			}
			sx := side * (halfW - 0.10)
			sy := springY - 0.05
			mtnlAddBox(b.buckets[mtnlMatAccent], side*(halfW-0.03), sy, rz, 0.06, 0.26, 0.18, 0, 0, 0)
			mtnlAddBox(b.buckets[mtnlMatGlow], sx, sy, rz, 0.11, 0.18, 0.11, 0, 0, 0)
			// Top & bottom cage caps.
			mtnlAddBox(b.buckets[mtnlMatAccent], sx, sy+0.11, rz, 0.14, 0.03, 0.14, 0, 0, 0)
			mtnlAddBox(b.buckets[mtnlMatAccent], sx, sy-0.11, rz, 0.14, 0.03, 0.14, 0, 0, 0)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Metro (Circular concrete urban subway tube tunnel)
// ---------------------------------------------------------------------------

func mtnlBuildMetro(b *mtnlBuilder, cfg mtnlNormalizedOpts) {
	rx := cfg.width * 0.5
	h := cfg.height
	halfL := cfg.length * 0.5

	// Circular/elliptical concrete tube truncated at the bottom by flat trackbed at Y = 0.
	// Place ellipse center at cy = h * 0.44 so the floor cuts across the lower chord.
	cy := h * 0.44
	ry := h - cy
	// Find angle where y = cy + ry*sin(theta) == 0 -> sin(theta) = -cy/ry.
	sinFloor := -cy / ry
	if sinFloor < -0.92 {
		sinFloor = -0.92
	}
	floorAng := math.Asin(sinFloor) // negative angle in (-pi/2, 0)
	floorHalfX := rx * math.Cos(floorAng)

	// Flat concrete trackbed floor grounded at Y = 0.
	mtnlAddInteriorLoft(b.buckets[mtnlMatFloor], [][2]float64{
		{-floorHalfX, 0},
		{floorHalfX, 0},
	}, -halfL, halfL, 2, 2.0, nil)

	// Curved concrete tube shell traced CCW from right floor edge over crown to left floor edge.
	arcSegs := 20
	startAng := floorAng
	endAng := math.Pi - floorAng
	tubeProfile := make([][2]float64, 0, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := startAng + t*(endAng-startAng)
		x := rx * math.Cos(ang)
		y := cy + ry*math.Sin(ang)
		if i == 0 || i == arcSegs {
			y = 0
		}
		tubeProfile = append(tubeProfile, [2]float64{x, y})
	}
	mtnlAddInteriorLoft(b.buckets[mtnlMatWall], tubeProfile, -halfL, halfL, 4, 2.0, nil)

	// Segmented concrete liner rings along Z.
	ribDepth := mtnlClamp(cfg.length/float64(cfg.ribs)*0.16, 0.15, 0.36)
	ribThick := mtnlClamp(cfg.width*0.036, 0.08, 0.18)
	for i := 0; i < cfg.ribs; i++ {
		rz := mtnlRibZ(i, cfg.ribs, cfg.length)
		mtnlAddArchRib(b.buckets[mtnlMatRib], tubeProfile, rz, ribDepth, ribThick)
	}

	// Side cable trays running longitudinally along both lower-mid curved walls.
	trayAngs := []float64{0.08, 0.32}
	for _, side := range []float64{-1, 1} {
		for _, ta := range trayAngs {
			tx := side * (rx*math.Cos(ta) - ribThick - 0.08)
			ty := cy + ry*math.Sin(ta)
			mtnlAddBox(b.buckets[mtnlMatTrim], tx, ty, 0, 0.14, 0.06, cfg.length, 0, 0, 0)
			// Mounting brackets at each rib.
			for i := 0; i < cfg.ribs; i++ {
				rz := mtnlRibZ(i, cfg.ribs, cfg.length)
				mtnlAddBox(b.buckets[mtnlMatTrim], side*(rx*math.Cos(ta)-ribThick*0.5), ty, rz, ribThick+0.12, 0.04, 0.06, 0, 0, 0)
			}
		}
	}

	// Subway trackbed twin steel rails on low concrete sleepers.
	gauge := mtnlClamp(floorHalfX*0.85, 0.70, 1.50)
	sleeperCount := int(math.Round(cfg.length / 0.80))
	if sleeperCount < 4 {
		sleeperCount = 4
	}
	for s := 0; s < sleeperCount; s++ {
		sz := -halfL + (float64(s)+0.5)*cfg.length/float64(sleeperCount)
		mtnlAddBox(b.buckets[mtnlMatRib], 0, 0.02, sz, gauge+0.50, 0.04, 0.14, 0, 0, 0)
	}
	for _, side := range []float64{-1, 1} {
		mtnlAddBox(b.buckets[mtnlMatAccent], side*gauge*0.5, 0.065, 0, 0.055, 0.055, cfg.length, 0, 0, 0)
	}

	// Overhead glowing fluorescent strip lights along the crown.
	if cfg.lit {
		lampY := h - ribThick - 0.08
		// Aluminum fixture housing spine.
		mtnlAddBox(b.buckets[mtnlMatTrim], 0, lampY+0.045, 0, 0.24, 0.05, cfg.length, 0, 0, 0)
		// Glowing diffuser strip.
		mtnlAddBox(b.buckets[mtnlMatGlow], 0, lampY, 0, 0.16, 0.045, cfg.length, 0, 0, 0)
	}
}

// ---------------------------------------------------------------------------
// Style 4: Highway (Wide semicircular concrete mountain road tunnel)
// ---------------------------------------------------------------------------

func mtnlBuildHighway(b *mtnlBuilder, cfg mtnlNormalizedOpts) {
	halfW := cfg.width * 0.5
	h := cfg.height
	halfL := cfg.length * 0.5

	curbW := mtnlClamp(cfg.width*0.10, 0.28, 0.85)
	curbH := mtnlClamp(h*0.075, 0.18, 0.34)
	tileTopY := math.Max(curbH+0.65, h*0.44)
	archH := math.Max(0.55, h-tileTopY)

	// Flat asphalt road deck grounded at Y = 0.
	roadHalfW := halfW - curbW
	mtnlAddInteriorLoft(b.buckets[mtnlMatFloor], [][2]float64{
		{-roadHalfW, 0},
		{roadHalfW, 0},
	}, -halfL, halfL, 2, 2.5, nil)

	// Dashed center lane stripe slightly above the asphalt deck.
	dashCount := int(math.Max(2, math.Round(cfg.length/2.2)))
	dashLen := (cfg.length / float64(dashCount)) * 0.52
	for d := 0; d < dashCount; d++ {
		dz := -halfL + (float64(d)+0.5)*cfg.length/float64(dashCount)
		mtnlAddBox(b.buckets[mtnlMatAccent], 0, 0.005, dz, 0.12, 0.01, dashLen, 0, 0, 0)
	}

	// Raised concrete side curbs / emergency walkways on both ±X.
	for _, side := range []float64{-1, 1} {
		cx := side * (roadHalfW + curbW*0.5)
		mtnlAddBox(b.buckets[mtnlMatRib], cx, curbH*0.5, 0, curbW, curbH, cfg.length, 0, 0, 0)
	}

	// Tiled lower wall bands rising from curb top to springline (glossier tunnel_trim).
	mtnlAddInteriorLoft(b.buckets[mtnlMatTrim], [][2]float64{
		{halfW, curbH},
		{halfW, tileTopY},
	}, -halfL, halfL, 2, 1.5, nil)
	mtnlAddInteriorLoft(b.buckets[mtnlMatTrim], [][2]float64{
		{-halfW, tileTopY},
		{-halfW, curbH},
	}, -halfL, halfL, 2, 1.5, nil)

	// Wide semicircular concrete upper vault from right springline over crown to left springline.
	archSegs := 18
	archProfile := make([][2]float64, 0, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		x := halfW * math.Cos(ang)
		y := tileTopY + archH*math.Sin(ang)
		archProfile = append(archProfile, [2]float64{x, y})
	}
	mtnlAddInteriorLoft(b.buckets[mtnlMatWall], archProfile, -halfL, halfL, 4, 2.5, nil)

	// Broad structural concrete arch ribs along the upper vault.
	ribDepth := mtnlClamp(cfg.length/float64(cfg.ribs)*0.15, 0.18, 0.42)
	ribThick := mtnlClamp(cfg.width*0.032, 0.08, 0.20)
	for i := 0; i < cfg.ribs; i++ {
		rz := mtnlRibZ(i, cfg.ribs, cfg.length)
		mtnlAddArchRib(b.buckets[mtnlMatRib], archProfile, rz, ribDepth, ribThick)
	}

	// Dual-row ceiling luminaire fixtures along the upper vault.
	if cfg.lit {
		lampOffsetX := halfW * 0.34
		lampLen := math.Min(0.85, (cfg.length/float64(cfg.ribs))*0.52)
		for i := 0; i < cfg.ribs; i++ {
			rz := mtnlRibZ(i, cfg.ribs, cfg.length)
			for _, side := range []float64{-1, 1} {
				lx := side * lampOffsetX
				// Evaluate vault height at lx.
				cosA := mtnlClamp(lx/halfW, -0.95, 0.95)
				ly := tileTopY + archH*math.Sqrt(1-cosA*cosA) - ribThick - 0.06
				mtnlAddBox(b.buckets[mtnlMatRib], lx, ly+0.035, rz, 0.28, 0.05, lampLen, 0, 0, 0)
				mtnlAddBox(b.buckets[mtnlMatGlow], lx, ly-0.01, rz, 0.22, 0.04, lampLen*0.88, 0, 0, 0)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 5: Sci-Fi (Octagonal armored spaceship/station bulkhead corridor)
// ---------------------------------------------------------------------------

func mtnlBuildSciFi(b *mtnlBuilder, cfg mtnlNormalizedOpts) {
	halfW := cfg.width * 0.5
	h := cfg.height
	halfL := cfg.length * 0.5

	chamX := mtnlClamp(cfg.width*0.16, 0.28, 1.2)
	chamBotY := mtnlClamp(h*0.14, 0.24, 0.75)
	chamTopY := mtnlClamp(h*0.20, 0.32, 1.0)
	floorHalfW := halfW - chamX
	ceilHalfW := halfW - chamX

	// Armored floor grate deck grounded at Y = 0.
	mtnlAddInteriorLoft(b.buckets[mtnlMatFloor], [][2]float64{
		{-floorHalfW, 0},
		{floorHalfW, 0},
	}, -halfL, halfL, 2, 1.5, nil)

	// Recessed dark deck louver strips along the center walkway grate.
	grateCount := int(math.Max(4, math.Round(cfg.length/0.65)))
	for g := 0; g < grateCount; g++ {
		gz := -halfL + (float64(g)+0.5)*cfg.length/float64(grateCount)
		mtnlAddBox(b.buckets[mtnlMatAccent], 0, 0.008, gz, floorHalfW*1.15, 0.016, 0.24, 0, 0, 0)
	}

	// Octagonal beveled hull bulkhead shell traced CCW from right floor edge -> ceiling -> left floor edge.
	octaProfile := [][2]float64{
		{floorHalfW, 0},
		{halfW, chamBotY},
		{halfW, h - chamTopY},
		{ceilHalfW, h},
		{-ceilHalfW, h},
		{-halfW, h - chamTopY},
		{-halfW, chamBotY},
		{-floorHalfW, 0},
	}
	mtnlAddInteriorLoft(b.buckets[mtnlMatWall], octaProfile, -halfL, halfL, 4, 2.0, nil)

	// Heavy octagonal structural steel bulkhead ribs wrapping the perimeter.
	ribDepth := mtnlClamp(cfg.length/float64(cfg.ribs)*0.18, 0.16, 0.38)
	ribThick := mtnlClamp(cfg.width*0.042, 0.09, 0.22)
	for i := 0; i < cfg.ribs; i++ {
		rz := mtnlRibZ(i, cfg.ribs, cfg.length)
		mtnlAddArchRib(b.buckets[mtnlMatRib], octaProfile, rz, ribDepth, ribThick)
		// Low floor threshold plate tying the bulkhead rib together.
		mtnlAddBox(b.buckets[mtnlMatRib], 0, 0.014, rz, floorHalfW*2.0, 0.028, ribDepth*0.75, 0, 0, 0)
	}

	// Longitudinal side conduit pipes running along lower & upper chamfered walls.
	pipeR := mtnlClamp(cfg.width*0.018, 0.032, 0.085)
	for _, side := range []float64{-1, 1} {
		// Lower conduit pair along the bottom chamfer.
		pxLow := side * (halfW - chamX*0.52 - ribThick*0.75)
		mtnlAddCylinderZ(b.buckets[mtnlMatTrim], pxLow, chamBotY*0.62, -halfL, halfL, pipeR, 8, false)
		mtnlAddCylinderZ(b.buckets[mtnlMatTrim], side*(halfW-ribThick-pipeR*1.4), chamBotY+pipeR*2.4, -halfL, halfL, pipeR*0.85, 8, false)

		// Upper conduit pipe along the top chamfer.
		pxHigh := side * (halfW - chamX*0.48 - ribThick*0.75)
		mtnlAddCylinderZ(b.buckets[mtnlMatTrim], pxHigh, h-chamTopY*0.58, -halfL, halfL, pipeR*0.90, 8, false)

		// Raised floor deck edge rails.
		mtnlAddBox(b.buckets[mtnlMatTrim], side*(floorHalfW-0.06), 0.03, 0, 0.09, 0.06, cfg.length, 0, 0, 0)
	}

	// Glowing sci-fi ceiling light strips and lower floor-edge trim strips.
	if cfg.lit {
		// Twin ceiling light strips flanking the ceiling centerline.
		ceilStripX := ceilHalfW * 0.42
		ceilStripY := h - ribThick - 0.025
		for _, side := range []float64{-1, 1} {
			mtnlAddBox(b.buckets[mtnlMatGlow], side*ceilStripX, ceilStripY, 0, 0.11, 0.04, cfg.length, 0, 0, 0)
			// Lower floor-edge glowing trim strip running along each deck rail.
			mtnlAddBox(b.buckets[mtnlMatGlow], side*(floorHalfW-0.13), 0.028, 0, 0.035, 0.035, cfg.length, 0, 0, 0)
		}
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives (walkable inward shell + solid ribs/props)
// ---------------------------------------------------------------------------

func mtnlRibZ(index, count int, length float64) float64 {
	// Evenly inset ribs inside [-length/2, +length/2] so adjacent modules have uniform rib pitch.
	return -length*0.5 + (float64(index)+0.5)*length/float64(count)
}

// mtnlAddInteriorLoft sweeps a 2D cross-section profile (ordered CCW in XY)
// from z0 to z1 with strictly inward-facing walkable normals.
func mtnlAddInteriorLoft(
	bk *mtnlBucket,
	profile [][2]float64,
	z0, z1 float64,
	zSteps int,
	uvScale float64,
	displace func(pi, zi int, x, y, z float64) (dx, dy float64),
) {
	if len(profile) < 2 || zSteps < 1 {
		return
	}
	if uvScale <= 0 {
		uvScale = 1.0
	}

	// Precompute cumulative arc length along the profile for uniform U coordinates.
	arcU := make([]float64, len(profile))
	for i := 1; i < len(profile); i++ {
		dx := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		arcU[i] = arcU[i-1] + math.Hypot(dx, dy)
	}

	// Evaluate grid of 3D positions.
	cols := len(profile)
	rows := zSteps + 1
	grid := make([][3]float64, rows*cols)
	for zi := 0; zi < rows; zi++ {
		tz := float64(zi) / float64(zSteps)
		z := z0 + tz*(z1-z0)
		for pi := 0; pi < cols; pi++ {
			x, y := profile[pi][0], profile[pi][1]
			if displace != nil {
				dx, dy := displace(pi, zi, x, y, z)
				x += dx
				y += dy
			}
			grid[zi*cols+pi] = [3]float64{x, y, z}
		}
	}

	for zi := 0; zi < zSteps; zi++ {
		v0 := (z0 + float64(zi)/float64(zSteps)*(z1-z0) - z0) / uvScale
		v1 := (z0 + float64(zi+1)/float64(zSteps)*(z1-z0) - z0) / uvScale
		for pi := 0; pi < cols-1; pi++ {
			p00 := grid[zi*cols+pi]
			p10 := grid[zi*cols+(pi+1)]
			p01 := grid[(zi+1)*cols+pi]
			p11 := grid[(zi+1)*cols+(pi+1)]

			u0 := arcU[pi] / uvScale
			u1 := arcU[pi+1] / uvScale

			// Split quad into two triangles with exact per-triangle inward normals:
			// (p00, p01, p11) and (p00, p11, p10).
			mtnlAddTriAutoNormal(bk, p00, p01, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			mtnlAddTriAutoNormal(bk, p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// mtnlAddArchRib extrudes a 2D CCW interior curve inward by ribThick and along Z
// over [zCenter - ribDepth/2, zCenter + ribDepth/2] as a solid 3D rib.
func mtnlAddArchRib(bk *mtnlBucket, curve [][2]float64, zCenter, ribDepth, ribThick float64) {
	n := len(curve)
	if n < 2 {
		return
	}
	z0 := zCenter - ribDepth*0.5
	z1 := zCenter + ribDepth*0.5

	// Compute smooth inward 2D normals at each curve vertex.
	inN := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var nx, ny float64
		if i > 0 {
			dx := curve[i][0] - curve[i-1][0]
			dy := curve[i][1] - curve[i-1][1]
			l := math.Hypot(dx, dy)
			if l > 1e-9 {
				nx += -dy / l
				ny += dx / l
			}
		}
		if i+1 < n {
			dx := curve[i+1][0] - curve[i][0]
			dy := curve[i+1][1] - curve[i][1]
			l := math.Hypot(dx, dy)
			if l > 1e-9 {
				nx += -dy / l
				ny += dx / l
			}
		}
		l := math.Hypot(nx, ny)
		if l > 1e-9 {
			inN[i] = [2]float64{nx / l, ny / l}
		} else {
			inN[i] = [2]float64{0, 1}
		}
	}

	inner := make([][2]float64, n)
	for i := 0; i < n; i++ {
		inner[i] = [2]float64{
			curve[i][0] + inN[i][0]*ribThick,
			curve[i][1] + inN[i][1]*ribThick,
		}
	}

	arcU := 0.0
	for i := 0; i < n-1; i++ {
		p0, p1 := curve[i], curve[i+1]
		q0, q1 := inner[i], inner[i+1]
		segLen := math.Hypot(p1[0]-p0[0], p1[1]-p0[1])
		u0 := arcU
		u1 := arcU + segLen
		arcU = u1

		p0z0 := [3]float64{p0[0], p0[1], z0}
		p1z0 := [3]float64{p1[0], p1[1], z0}
		p0z1 := [3]float64{p0[0], p0[1], z1}
		p1z1 := [3]float64{p1[0], p1[1], z1}

		q0z0 := [3]float64{q0[0], q0[1], z0}
		q1z0 := [3]float64{q1[0], q1[1], z0}
		q0z1 := [3]float64{q0[0], q0[1], z1}
		q1z1 := [3]float64{q1[0], q1[1], z1}

		// Inner walkable-facing surface: (q0z0, q0z1, q1z1, q1z0) -> normal points inward.
		mtnlAddQuadAutoNormal(bk, q0z0, q0z1, q1z1, q1z0, [2]float64{u0, 0}, [2]float64{u0, ribDepth}, [2]float64{u1, ribDepth}, [2]float64{u1, 0})
		// Front face (+Z): (p0z1, p1z1, q1z1, q0z1).
		mtnlAddQuadAutoNormal(bk, p0z1, p1z1, q1z1, q0z1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, ribThick}, [2]float64{u0, ribThick})
		// Back face (-Z): (p0z0, q0z0, q1z0, p1z0).
		mtnlAddQuadAutoNormal(bk, p0z0, q0z0, q1z0, p1z0, [2]float64{u0, 0}, [2]float64{u0, ribThick}, [2]float64{u1, ribThick}, [2]float64{u1, 0})
	}

	// Start cap (i == 0) and end cap (i == n-1).
	mtnlAddQuadAutoNormal(bk,
		[3]float64{curve[0][0], curve[0][1], z0},
		[3]float64{curve[0][0], curve[0][1], z1},
		[3]float64{inner[0][0], inner[0][1], z1},
		[3]float64{inner[0][0], inner[0][1], z0},
		[2]float64{0, 0}, [2]float64{ribDepth, 0}, [2]float64{ribDepth, ribThick}, [2]float64{0, ribThick},
	)
	last := n - 1
	mtnlAddQuadAutoNormal(bk,
		[3]float64{curve[last][0], curve[last][1], z0},
		[3]float64{inner[last][0], inner[last][1], z0},
		[3]float64{inner[last][0], inner[last][1], z1},
		[3]float64{curve[last][0], curve[last][1], z1},
		[2]float64{0, 0}, [2]float64{ribThick, 0}, [2]float64{ribThick, ribDepth}, [2]float64{0, ribDepth},
	)
}

func mtnlAddBox(bk *mtnlBucket, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, // 0
		{hx, -hy, -hz},  // 1
		{hx, hy, -hz},   // 2
		{-hx, hy, -hz},  // 3
		{-hx, -hy, hz},  // 4
		{hx, -hy, hz},   // 5
		{hx, hy, hz},    // 6
		{-hx, hy, hz},   // 7
	}
	for i := range corners {
		p := mtnlRotateXYZ(corners[i], rx, ry, rz)
		corners[i] = [3]float64{p[0] + cx, p[1] + cy, p[2] + cz}
	}

	faces := [6]struct {
		idx [4]int
		n   [3]float64
		u   float64
		v   float64
	}{
		{[4]int{4, 5, 6, 7}, [3]float64{0, 0, 1}, sx, sy},  // +Z
		{[4]int{1, 0, 3, 2}, [3]float64{0, 0, -1}, sx, sy}, // -Z
		{[4]int{5, 1, 2, 6}, [3]float64{1, 0, 0}, sz, sy},  // +X
		{[4]int{0, 4, 7, 3}, [3]float64{-1, 0, 0}, sz, sy}, // -X
		{[4]int{7, 6, 2, 3}, [3]float64{0, 1, 0}, sx, sz},  // +Y
		{[4]int{0, 1, 5, 4}, [3]float64{0, -1, 0}, sx, sz}, // -Y
	}
	for _, f := range faces {
		rn := mtnlRotateXYZ(f.n, rx, ry, rz)
		nx, ny, nz := mtnlNormalize3(rn[0], rn[1], rn[2])
		mtnlAddQuad(
			bk,
			corners[f.idx[0]], corners[f.idx[1]], corners[f.idx[2]], corners[f.idx[3]],
			[3]float64{nx, ny, nz},
			[2]float64{0, 0}, [2]float64{f.u, 0}, [2]float64{f.u, f.v}, [2]float64{0, f.v},
		)
	}
}

func mtnlAddCylinderZ(bk *mtnlBucket, cx, cy, z0, z1, radius float64, segs int, capEnds bool) {
	if segs < 4 || radius <= 0 || z1 <= z0 {
		return
	}
	length := z1 - z0
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + radius*c0, cy + radius*s0, z0}
		p10 := [3]float64{cx + radius*c1, cy + radius*s1, z0}
		p01 := [3]float64{cx + radius*c0, cy + radius*s0, z1}
		p11 := [3]float64{cx + radius*c1, cy + radius*s1, z1}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outward normal for cylinder along +Z: (p00, p10, p11, p01).
		mtnlAddQuadAutoNormal(bk, p00, p10, p11, p01, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})

		if capEnds {
			ctr0 := [3]float64{cx, cy, z0}
			ctr1 := [3]float64{cx, cy, z1}
			mtnlAddTriAutoNormal(bk, ctr0, p10, p00, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
			mtnlAddTriAutoNormal(bk, ctr1, p01, p11, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

func mtnlAddTriAutoNormal(bk *mtnlBucket, a, b, c [3]float64, uvA, uvB, uvC [2]float64) {
	e1x, e1y, e1z := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	e2x, e2y, e2z := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	if math.Sqrt(cx*cx+cy*cy+cz*cz) < 1e-11 {
		return
	}
	nx, ny, nz := mtnlNormalize3(cx, cy, cz)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	bk.normals = append(bk.normals, n, n, n)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvB[0]), Y: float32(uvB[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mtnlAddQuadAutoNormal(bk *mtnlBucket, p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	mtnlAddTriAutoNormal(bk, p0, p1, p2, uv0, uv1, uv2)
	mtnlAddTriAutoNormal(bk, p0, p2, p3, uv0, uv2, uv3)
}

func mtnlAddQuad(bk *mtnlBucket, p0, p1, p2, p3 [3]float64, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	nx, ny, nz := mtnlNormalize3(n[0], n[1], n[2])
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	bk.normals = append(bk.normals, nv, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
}

// ---------------------------------------------------------------------------
// Math, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mtnlRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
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
	return [3]float64{x, y, z}
}

func mtnlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtnlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtnlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtnlCleanZero(v[0]), mtnlCleanZero(v[1]), mtnlCleanZero(v[2])}
}

func mtnlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtnlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mtnlRGBLinear(r, g, b float64) [3]float64 {
	return [3]float64{mtnlSRGBToLinear(r), mtnlSRGBToLinear(g), mtnlSRGBToLinear(b)}
}

func mtnlScaleColor(c [3]float64, f float64) [3]float64 {
	return [3]float64{c[0] * f, c[1] * f, c[2] * f}
}

func mtnlParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtnlSRGBToLinear(float64(r) / 255.0),
		mtnlSRGBToLinear(float64(g) / 255.0),
		mtnlSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtnlSRGBToLinear(c float64) float64 {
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

func mtnlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtunnel-*.tmp")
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
