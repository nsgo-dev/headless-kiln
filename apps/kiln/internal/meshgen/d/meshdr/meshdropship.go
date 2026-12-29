package meshdr

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshdropshipCommand = &clikit.Command{
	Name:    "meshdropship",
	Summary: "Generate procedural sci-fi troop transport, VTOL gunship, and heavy cargo lifter dropship GLBs",
	Define:  mdshDefine,
}

const (
	mdshDefaultStyle     = "troop"
	mdshDefaultVTOLAngle = 0.0
	mdshDefaultSeed      = int64(1)

	mdshMinWidth  = 4.0
	mdshMaxWidth  = 60.0
	mdshMinDepth  = 5.0
	mdshMaxDepth  = 80.0
	mdshMinHeight = 2.0
	mdshMaxHeight = 30.0
	mdshMinVTOL   = -90.0
	mdshMaxVTOL   = 90.0
)

type mdshOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	RampOpen  bool
	VTOLAngle float64
	Glow      bool
	Seed      int64
}

type mdshReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	RampOpen  bool       `json:"rampOpen"`
	VTOLAngle float64    `json:"vtolAngle"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdshResult struct {
	clikit.Result
	mdshReport
}

func mdshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		rampOpen  bool
		vtolAngle float64
		glow      bool
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdshDefaultStyle, "dropship `style`: troop, gunship, or cargo")
	fs.Float64Var(&width, "width", 0, "overall wingspan `width` in meters (0 = style default; otherwise in [4.0, 60.0])")
	fs.Float64Var(&depth, "depth", 0, "overall fuselage length `depth` in meters (0 = style default; otherwise in [5.0, 80.0])")
	fs.Float64Var(&height, "height", 0, "overall hull `height` in meters (0 = style default; otherwise in [2.0, 30.0])")
	fs.BoolVar(&rampOpen, "ramp-open", false, "lower rear boarding ramp or deploy underbelly cargo clamps")
	fs.Float64Var(&vtolAngle, "vtol-angle", mdshDefaultVTOLAngle, "VTOL thruster pod pitch `angle` in degrees in [-90, 90]")
	fs.BoolVar(&glow, "lit", true, "illuminate thruster nozzles, nav strobes, and floodlights")
	fs.Int64Var(&seed, "seed", mdshDefaultSeed, "deterministic PRNG `seed` for hull panels, antennas, and greebles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dropship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dropship needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdshValidStyle(style) {
			return clikit.Usagef("-style must be troop, gunship, or cargo, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width > 0 && (width < mdshMinWidth || width > mdshMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mdshMinWidth, mdshMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth > 0 && (depth < mdshMinDepth || depth > mdshMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mdshMinDepth, mdshMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height > 0 && (height < mdshMinHeight || height > mdshMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mdshMinHeight, mdshMaxHeight, height)
		}
		if math.IsNaN(vtolAngle) || math.IsInf(vtolAngle, 0) || vtolAngle < mdshMinVTOL || vtolAngle > mdshMaxVTOL {
			return clikit.Usagef("-vtol-angle must be finite and in [%.0f, %.0f], got %v", mdshMinVTOL, mdshMaxVTOL, vtolAngle)
		}

		opts := mdshOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			RampOpen:  rampOpen,
			VTOLAngle: vtolAngle,
			Glow:      glow,
			Seed:      seed,
		}

		rep, err := mdshWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdshResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdropship"},
			mdshReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, ramp-open=%t, vtol=%.1fdeg, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.RampOpen, rep.VTOLAngle, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdshValidStyle(s string) bool {
	switch s {
	case "troop", "gunship", "cargo":
		return true
	default:
		return false
	}
}

func mdshDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "gunship":
		return 15.5, 17.0, 4.6
	case "cargo":
		return 18.0, 22.0, 6.4
	default: // troop
		return 14.0, 18.0, 5.2
	}
}

type mdshPalette struct {
	hull         scenemodel.Material
	armorDark    scenemodel.Material
	gunmetal     scenemodel.Material
	trim         scenemodel.Material
	glass        scenemodel.Material
	thrusterGlow scenemodel.Material
	navRed       scenemodel.Material
	navCyan      scenemodel.Material
}

func mdshBuildPalette(style string, glow bool) mdshPalette {
	var hullCol math3d.Vec4
	var hullRough, hullMetal float32
	switch style {
	case "gunship":
		// Stealth dark slate hull armor.
		hullCol = math3d.Vec4{X: 0.21, Y: 0.24, Z: 0.28, W: 1}
		hullRough, hullMetal = 0.40, 0.66
	case "cargo":
		// Industrial weathered steel-grey hull armor.
		hullCol = math3d.Vec4{X: 0.40, Y: 0.42, Z: 0.44, W: 1}
		hullRough, hullMetal = 0.54, 0.50
	default: // troop
		// Tactical colonial marine olive-slate armor.
		hullCol = math3d.Vec4{X: 0.26, Y: 0.30, Z: 0.23, W: 1}
		hullRough, hullMetal = 0.48, 0.56
	}

	thrusterMat := scenemodel.Material{
		Name:      "dropship_thruster_glow",
		BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1},
		Roughness: 0.65,
		Metallic:  0.40,
	}
	navRedMat := scenemodel.Material{
		Name:      "dropship_nav_red",
		BaseColor: math3d.Vec4{X: 0.30, Y: 0.08, Z: 0.08, W: 1},
		Roughness: 0.35,
		Metallic:  0.10,
	}
	navCyanMat := scenemodel.Material{
		Name:      "dropship_nav_cyan",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.26, Z: 0.30, W: 1},
		Roughness: 0.35,
		Metallic:  0.10,
	}

	if glow {
		switch style {
		case "gunship":
			thrusterMat.BaseColor = math3d.Vec4{X: 0.18, Y: 0.74, Z: 0.98, W: 1}
			thrusterMat.Emissive = math3d.Vec3{X: 0.36, Y: 1.65, Z: 2.40}
		case "cargo":
			thrusterMat.BaseColor = math3d.Vec4{X: 0.96, Y: 0.56, Z: 0.14, W: 1}
			thrusterMat.Emissive = math3d.Vec3{X: 2.05, Y: 1.05, Z: 0.22}
		default: // troop
			thrusterMat.BaseColor = math3d.Vec4{X: 0.98, Y: 0.46, Z: 0.12, W: 1}
			thrusterMat.Emissive = math3d.Vec3{X: 2.25, Y: 0.86, Z: 0.18}
		}
		thrusterMat.Roughness = 0.20
		thrusterMat.Metallic = 0.10

		navRedMat.BaseColor = math3d.Vec4{X: 0.96, Y: 0.15, Z: 0.12, W: 1}
		navRedMat.Emissive = math3d.Vec3{X: 2.10, Y: 0.20, Z: 0.16}
		navRedMat.Roughness = 0.18

		navCyanMat.BaseColor = math3d.Vec4{X: 0.16, Y: 0.88, Z: 0.96, W: 1}
		navCyanMat.Emissive = math3d.Vec3{X: 0.25, Y: 1.85, Z: 2.15}
		navCyanMat.Roughness = 0.18
	}

	return mdshPalette{
		hull: scenemodel.Material{
			Name:      "dropship_hull",
			BaseColor: hullCol,
			Roughness: hullRough,
			Metallic:  hullMetal,
		},
		armorDark: scenemodel.Material{
			Name:      "dropship_armor_dark",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1},
			Roughness: 0.52,
			Metallic:  0.62,
		},
		gunmetal: scenemodel.Material{
			Name:      "dropship_gunmetal",
			BaseColor: math3d.Vec4{X: 0.19, Y: 0.20, Z: 0.23, W: 1},
			Roughness: 0.34,
			Metallic:  0.86,
		},
		trim: scenemodel.Material{
			Name:      "dropship_trim",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.64, Z: 0.14, W: 1},
			Roughness: 0.42,
			Metallic:  0.24,
		},
		glass: scenemodel.Material{
			Name:      "dropship_glass",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.22, W: 1},
			Roughness: 0.10,
			Metallic:  0.22,
		},
		thrusterGlow: thrusterMat,
		navRed:       navRedMat,
		navCyan:      navCyanMat,
	}
}

type mdshSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdshBuilder struct {
	hull         *mdshSubmesh
	armorDark    *mdshSubmesh
	gunmetal     *mdshSubmesh
	trim         *mdshSubmesh
	glass        *mdshSubmesh
	thrusterGlow *mdshSubmesh
	navRed       *mdshSubmesh
	navCyan      *mdshSubmesh
	rng          *rand.Rand
}

func mdshNewBuilder(seed int64) *mdshBuilder {
	return &mdshBuilder{
		hull:         &mdshSubmesh{},
		armorDark:    &mdshSubmesh{},
		gunmetal:     &mdshSubmesh{},
		trim:         &mdshSubmesh{},
		glass:        &mdshSubmesh{},
		thrusterGlow: &mdshSubmesh{},
		navRed:       &mdshSubmesh{},
		navCyan:      &mdshSubmesh{},
		rng:          rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func (b *mdshBuilder) allSubmeshes() []*mdshSubmesh {
	return []*mdshSubmesh{
		b.hull,
		b.armorDark,
		b.gunmetal,
		b.trim,
		b.glass,
		b.thrusterGlow,
		b.navRed,
		b.navCyan,
	}
}

func mdshBuild(opts mdshOptions) (*scenemodel.Built, mdshReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdshDefaultStyle
	}
	if !mdshValidStyle(style) {
		return nil, mdshReport{}, fmt.Errorf("gen mesh dropship: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mdshDefaultDims(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mdshMinWidth || width > mdshMaxWidth {
		return nil, mdshReport{}, fmt.Errorf("gen mesh dropship: width must be in [%.1f, %.1f], got %v", mdshMinWidth, mdshMaxWidth, opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdshMinDepth || depth > mdshMaxDepth {
		return nil, mdshReport{}, fmt.Errorf("gen mesh dropship: depth must be in [%.1f, %.1f], got %v", mdshMinDepth, mdshMaxDepth, opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mdshMinHeight || height > mdshMaxHeight {
		return nil, mdshReport{}, fmt.Errorf("gen mesh dropship: height must be in [%.1f, %.1f], got %v", mdshMinHeight, mdshMaxHeight, opts.Height)
	}
	if math.IsNaN(opts.VTOLAngle) || math.IsInf(opts.VTOLAngle, 0) || opts.VTOLAngle < mdshMinVTOL || opts.VTOLAngle > mdshMaxVTOL {
		return nil, mdshReport{}, fmt.Errorf("gen mesh dropship: vtol-angle must be in [%.0f, %.0f], got %v", mdshMinVTOL, mdshMaxVTOL, opts.VTOLAngle)
	}

	b := mdshNewBuilder(opts.Seed)

	switch style {
	case "troop":
		mdshBuildTroop(b, opts.RampOpen, opts.VTOLAngle)
	case "gunship":
		mdshBuildGunship(b, opts.RampOpen, opts.VTOLAngle)
	case "cargo":
		mdshBuildCargo(b, opts.RampOpen, opts.VTOLAngle)
	}

	// Scale to target dimensions and ground cleanly onto y = 0.
	b.fitAndGround(width, depth, height, opts.Width > 0, opts.Depth > 0, opts.Height > 0)

	pal := mdshBuildPalette(style, opts.Glow)
	entries := []struct {
		sub *mdshSubmesh
		mat scenemodel.Material
	}{
		{b.hull, pal.hull},
		{b.armorDark, pal.armorDark},
		{b.gunmetal, pal.gunmetal},
		{b.trim, pal.trim},
		{b.glass, pal.glass},
		{b.thrusterGlow, pal.thrusterGlow},
		{b.navRed, pal.navRed},
		{b.navCyan, pal.navCyan},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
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
	node := scene3d.NewNode("dropship")
	if err := root.AddChild(node); err != nil {
		return nil, mdshReport{}, fmt.Errorf("gen mesh dropship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dropship": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dropship",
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

	actualW := bMax[0] - bMin[0]
	actualH := bMax[1] - bMin[1]
	actualD := bMax[2] - bMin[2]

	rep := mdshReport{
		Style:     style,
		Width:     mdshRound3(actualW),
		Depth:     mdshRound3(actualD),
		Height:    mdshRound3(actualH),
		RampOpen:  opts.RampOpen,
		VTOLAngle: opts.VTOLAngle,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdshCleanVec3(bMin),
		BoundsMax: mdshCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdshWriteGLB(outPath string, opts mdshOptions) (mdshReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdshReport{}, errors.New("gen mesh dropship: output path is required")
	}
	built, rep, err := mdshBuild(opts)
	if err != nil {
		return mdshReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdshReport{}, fmt.Errorf("gen mesh dropship: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdshReport{}, fmt.Errorf("gen mesh dropship: mkdir: %w", err)
	}
	if err := mdshWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdshReport{}, fmt.Errorf("gen mesh dropship: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func (b *mdshBuilder) fitAndGround(targetW, targetD, targetH float64, fitW, fitD, fitH bool) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range b.allSubmeshes() {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 0) {
		return
	}
	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ

	sx, sy, sz := 1.0, 1.0, 1.0
	if fitW && curW > 1e-5 {
		sx = targetW / curW
	}
	if fitH && curH > 1e-5 {
		sy = targetH / curH
	}
	if fitD && curD > 1e-5 {
		sz = targetD / curD
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	for _, s := range b.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].X = float32((float64(s.positions[i].X) - cx) * sx)
			s.positions[i].Y = float32((float64(s.positions[i].Y) - minY) * sy)
			s.positions[i].Z = float32((float64(s.positions[i].Z) - cz) * sz)

			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := s.normals[i]
				s.normals[i] = mdshNorm3(math3d.Vec3{
					X: float32(float64(n.X) * invSX),
					Y: float32(float64(n.Y) * invSY),
					Z: float32(float64(n.Z) * invSZ),
				})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Troop — Armored Colonial Marine Assault Dropship
// ---------------------------------------------------------------------------

func mdshBuildTroop(b *mdshBuilder, rampOpen bool, vtolAngle float64) {
	// Main octagonal-chamfered armored fuselage loft from aft troop bulkhead (-6.4) to forward nose (+8.5).
	sections := []mdshSection{
		{z: -6.4, yBot: 1.15, yTop: 3.95, halfW: 2.05, bevel: 0.42},
		{z: -5.2, yBot: 1.05, yTop: 4.15, halfW: 2.25, bevel: 0.48},
		{z: 2.4, yBot: 1.05, yTop: 4.15, halfW: 2.25, bevel: 0.48},
		{z: 4.4, yBot: 1.20, yTop: 3.75, halfW: 1.85, bevel: 0.40},
		{z: 6.8, yBot: 1.45, yTop: 2.95, halfW: 1.25, bevel: 0.30},
		{z: 8.5, yBot: 1.75, yTop: 2.35, halfW: 0.65, bevel: 0.16},
	}
	b.hull.addLoftZ(sections, true, true)

	// Underbelly dark composite heatshield keel plate.
	b.armorDark.addBox(0, 0.98, -0.8, 3.3, 0.18, 9.8)
	b.armorDark.addBox(0, 1.12, 5.2, 2.2, 0.16, 3.0)

	// Sloped cheek armor panels along troop bay flanks.
	for _, side := range []float64{-1, 1} {
		// Armored flank sponsons.
		b.hull.addBox(side*2.32, 2.30, -1.4, 0.38, 1.85, 6.8)
		b.armorDark.addBox(side*2.52, 2.30, -1.4, 0.10, 1.40, 6.2)
		// Hazard trim strip along flank cheek.
		b.trim.addBox(side*2.55, 1.55, -1.4, 0.08, 0.16, 6.0)
		// Side troop airlock hatch frame & recessed viewport slit.
		b.armorDark.addBox(side*2.46, 2.40, 0.9, 0.16, 1.35, 1.30)
		b.glass.addBox(side*2.55, 2.75, 0.9, 0.06, 0.24, 0.72)
		// Flank reinforcement ribs.
		for rz := -4.2; rz <= -0.2; rz += 1.0 {
			b.gunmetal.addBox(side*2.56, 2.35, rz, 0.10, 1.55, 0.16)
		}
	}

	// Dorsal armored spine, cooling louvers, and comms/sensor ridge.
	b.armorDark.addBox(0, 4.30, -1.2, 2.10, 0.34, 7.6)
	b.hull.addBox(0, 4.52, -0.5, 1.40, 0.26, 5.4)
	for lz := -4.4; lz <= 1.8; lz += 0.55 {
		b.gunmetal.addBox(0, 4.46, lz, 1.75, 0.10, 0.24)
	}
	// Dorsal radar/sensor blister and whip antennas.
	b.gunmetal.addCylinderY(0, 4.65, 4.92, 1.8, 0.42, 0.32, 10)
	b.navCyan.addBox(0, 4.96, 1.8, 0.24, 0.10, 0.24)

	// Angular faceted forward cockpit canopy with heavy frame mullions.
	canopy := []mdshSection{
		{z: 3.1, yBot: 3.20, yTop: 4.18, halfW: 1.52, bevel: 0.28},
		{z: 4.8, yBot: 2.85, yTop: 3.72, halfW: 1.32, bevel: 0.24},
		{z: 6.4, yBot: 2.40, yTop: 3.05, halfW: 0.92, bevel: 0.18},
	}
	b.glass.addLoftZ(canopy, true, true)
	// Cockpit armored frame bars.
	b.armorDark.addOrientedBox(
		math3d.Vec3{X: 0, Y: 3.60, Z: 4.80},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		mdshNorm3(math3d.Vec3{X: 0, Y: 0.92, Z: 0.39}),
		mdshNorm3(math3d.Vec3{X: 0, Y: -0.39, Z: 0.92}),
		0.10, 0.08, 1.70,
	)
	for _, side := range []float64{-1, 1} {
		b.armorDark.addOrientedBox(
			math3d.Vec3{X: float32(side * 0.96), Y: 3.45, Z: 4.80},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			mdshNorm3(math3d.Vec3{X: 0, Y: 0.92, Z: 0.39}),
			mdshNorm3(math3d.Vec3{X: 0, Y: -0.39, Z: 0.92}),
			0.09, 0.08, 1.75,
		)
	}
	// Nose FLIR sensor ball and forward headlights.
	b.gunmetal.addSphere(0, 1.62, 8.35, 0.28, 6, 10)
	b.navCyan.addSphere(0, 1.62, 8.60, 0.11, 5, 8)
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*0.72, 2.02, 8.10, 0.24, 0.14, 0.35)
	}

	// Chin autocannon turret under forward cockpit.
	b.gunmetal.addCylinderY(0, 1.15, 1.48, 5.7, 0.48, 0.52, 10)
	b.armorDark.addBox(0, 1.00, 5.85, 0.72, 0.42, 0.95)
	b.trim.addBox(0, 0.88, 5.55, 0.52, 0.14, 0.40)
	for _, bx := range []float64{-0.16, 0.16} {
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(bx), Y: 0.98, Z: 6.25},
			math3d.Vec3{X: float32(bx), Y: 0.96, Z: 7.75},
			0.075, 0.065, 8,
		)
		// Muzzle brake collar.
		b.armorDark.addCylinder(
			math3d.Vec3{X: float32(bx), Y: 0.96, Z: 7.55},
			math3d.Vec3{X: float32(bx), Y: 0.96, Z: 7.82},
			0.10, 0.10, 8,
		)
	}

	// Rear boarding ramp (lowered vs closed).
	mdshBuildTroopRamp(b, rampOpen)

	// Twin stubby high-mounted armored wings + under-wing rocket pods.
	for _, side := range []float64{-1, 1} {
		// Main swept stub wing slab.
		ux := mdshNorm3(math3d.Vec3{X: float32(side * 0.96), Y: -0.10, Z: -0.26})
		uy := mdshNorm3(math3d.Vec3{X: float32(side * 0.10), Y: 0.99, Z: 0})
		uz := mdshNorm3(mdshCross3(ux, uy))
		b.hull.addOrientedBox(
			math3d.Vec3{X: float32(side * 4.15), Y: 3.35, Z: -2.25},
			ux, uy, uz,
			2.35, 0.24, 1.45,
		)
		// Wing leading edge armor strip and hazard stripe.
		b.armorDark.addOrientedBox(
			math3d.Vec3{X: float32(side * 4.15), Y: 3.38, Z: -0.95},
			ux, uy, uz,
			2.25, 0.14, 0.22,
		)
		b.trim.addBox(side*4.60, 3.55, -2.35, 0.35, 0.08, 2.20)

		// Under-wing 6-tube rocket pod.
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 3.85), Y: 2.72, Z: -2.95},
			math3d.Vec3{X: float32(side * 3.85), Y: 2.72, Z: -0.95},
			0.36, 0.36, 10,
		)
		b.trim.addCylinder(
			math3d.Vec3{X: float32(side * 3.85), Y: 2.72, Z: -0.95},
			math3d.Vec3{X: float32(side * 3.85), Y: 2.72, Z: -0.82},
			0.34, 0.30, 10,
		)

		// Forward outrigger arm for front VTOL thruster pod.
		b.armorDark.addBox(side*3.35, 2.95, 2.20, 2.20, 0.36, 0.72)

		// Quad pivoting VTOL thruster pods (2 forward, 2 aft wingtip).
		mdshAddVTOLPod(b, side*4.65, 2.95, 2.20, 0.72, 1.65, vtolAngle, side)
		mdshAddVTOLPod(b, side*6.25, 3.10, -3.20, 0.88, 2.05, vtolAngle, side)

		// Wingtip nav strobes (port=red, starboard=cyan).
		if side < 0 {
			b.navRed.addBox(side*6.85, 3.15, -2.55, 0.18, 0.16, 0.42)
		} else {
			b.navCyan.addBox(side*6.85, 3.15, -2.55, 0.18, 0.16, 0.42)
		}

		// Canted twin vertical tail stabilizers.
		tailUX := mdshNorm3(math3d.Vec3{X: float32(side * 0.24), Y: 0.97, Z: 0})
		tailUY := mdshNorm3(math3d.Vec3{X: float32(-side * 0.97), Y: 0.24, Z: 0})
		b.hull.addOrientedBox(
			math3d.Vec3{X: float32(side * 2.25), Y: 4.55, Z: -5.30},
			tailUX, tailUY, math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.95, 0.10, 1.35,
		)
		b.trim.addOrientedBox(
			math3d.Vec3{X: float32(side * 2.48), Y: 5.10, Z: -5.75},
			tailUX, tailUY, math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.18, 0.11, 0.95,
		)
	}

	// Aft twin cruise thruster exhausts on upper rear bulkhead.
	for _, side := range []float64{-1, 1} {
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 1.15), Y: 3.55, Z: -6.20},
			math3d.Vec3{X: float32(side * 1.15), Y: 3.55, Z: -7.10},
			0.54, 0.42, 12,
		)
		b.thrusterGlow.addCylinder(
			math3d.Vec3{X: float32(side * 1.15), Y: 3.55, Z: -6.95},
			math3d.Vec3{X: float32(side * 1.15), Y: 3.55, Z: -7.12},
			0.36, 0.34, 12,
		)
	}

	// 4 Heavy oleo-pneumatic landing gear struts + articulated footpads resting on y = 0.
	gearCoords := [][3]float64{
		{-2.45, 1.25, 2.85},
		{2.45, 1.25, 2.85},
		{-2.65, 1.25, -4.35},
		{2.65, 1.25, -4.35},
	}
	for _, g := range gearCoords {
		side := 1.0
		if g[0] < 0 {
			side = -1.0
		}
		mdshAddLandingStrut(b, g[0], g[1], g[2], g[0]+side*0.42, 0.0, g[2], 0.55)
	}

	// Seed-driven deterministic antennas & reactive armor greebles.
	mdshAddHullGreebles(b, 4.65, -3.8, 1.2, 1.8)
}

func mdshBuildTroopRamp(b *mdshBuilder, open bool) {
	if !open {
		// Closed armored boarding ramp flush with aft bulkhead.
		b.armorDark.addBox(0, 2.15, -6.55, 3.10, 1.85, 0.28)
		b.hull.addBox(0, 2.15, -6.68, 2.80, 1.55, 0.14)
		b.trim.addBox(0, 1.48, -6.76, 2.75, 0.18, 0.08)
		// Twin hydraulic rams.
		for _, side := range []float64{-1, 1} {
			b.gunmetal.addCylinder(
				math3d.Vec3{X: float32(side * 1.35), Y: 3.10, Z: -6.45},
				math3d.Vec3{X: float32(side * 1.35), Y: 2.05, Z: -6.72},
				0.09, 0.08, 8,
			)
		}
		return
	}

	// Open lowered boarding ramp sloping from aft sill (y=1.18, z=-6.4) down to ground (y=0.06, z=-9.0).
	ux := math3d.Vec3{X: 1, Y: 0, Z: 0}
	uz := mdshNorm3(math3d.Vec3{X: 0, Y: -1.12, Z: -2.60})
	uy := mdshNorm3(mdshCross3(uz, ux))
	b.armorDark.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.62, Z: -7.70},
		ux, uy, uz,
		1.48, 0.11, 1.42,
	)
	// Non-slip tread ribs along ramp deck.
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		ry := 1.12 - t*0.96
		rz := -6.60 - t*2.15
		b.gunmetal.addBox(0, ry+0.09, rz, 2.60, 0.06, 0.10)
	}
	// Hazard edge rails & hydraulic struts.
	for _, side := range []float64{-1, 1} {
		b.trim.addOrientedBox(
			math3d.Vec3{X: float32(side * 1.44), Y: 0.72, Z: -7.70},
			ux, uy, uz,
			0.08, 0.12, 1.42,
		)
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 1.38), Y: 3.10, Z: -6.42},
			math3d.Vec3{X: float32(side * 1.38), Y: 0.85, Z: -7.65},
			0.08, 0.07, 8,
		)
	}
	// Illuminated troop bay threshold light strip.
	b.navCyan.addBox(0, 3.12, -6.48, 2.40, 0.10, 0.12)
}

// ---------------------------------------------------------------------------
// Style 2: Gunship — Sleek Twin-Tail Heavy Escort Dropship
// ---------------------------------------------------------------------------

func mdshBuildGunship(b *mdshBuilder, rampOpen bool, vtolAngle float64) {
	// Sleek stealth-faceted attack fuselage.
	sections := []mdshSection{
		{z: -4.2, yBot: 1.25, yTop: 3.15, halfW: 1.45, bevel: 0.36},
		{z: -1.0, yBot: 1.15, yTop: 3.40, halfW: 1.62, bevel: 0.42},
		{z: 2.2, yBot: 1.18, yTop: 3.25, halfW: 1.42, bevel: 0.38},
		{z: 5.2, yBot: 1.32, yTop: 2.55, halfW: 0.96, bevel: 0.28},
		{z: 8.2, yBot: 1.60, yTop: 2.02, halfW: 0.44, bevel: 0.12},
	}
	b.hull.addLoftZ(sections, true, true)

	// Stealth underbelly armor keel.
	b.armorDark.addBox(0, 1.10, 0.6, 2.20, 0.16, 8.6)

	// Stepped tandem cockpit (lower forward gunner + elevated rear pilot).
	gunnerCanopy := []mdshSection{
		{z: 3.2, yBot: 2.45, yTop: 3.35, halfW: 0.82, bevel: 0.18},
		{z: 5.4, yBot: 2.18, yTop: 2.86, halfW: 0.64, bevel: 0.14},
		{z: 6.8, yBot: 1.98, yTop: 2.38, halfW: 0.44, bevel: 0.10},
	}
	b.glass.addLoftZ(gunnerCanopy, true, true)

	pilotCanopy := []mdshSection{
		{z: 0.8, yBot: 3.15, yTop: 3.92, halfW: 0.92, bevel: 0.22},
		{z: 2.6, yBot: 2.95, yTop: 3.72, halfW: 0.86, bevel: 0.20},
		{z: 3.8, yBot: 2.70, yTop: 3.25, halfW: 0.72, bevel: 0.16},
	}
	b.glass.addLoftZ(pilotCanopy, true, true)

	// Canopy roll-cage spine & arch frames.
	b.armorDark.addBox(0, 3.86, 2.0, 0.16, 0.12, 2.6)
	b.armorDark.addBox(0, 3.36, 3.4, 1.65, 0.14, 0.22)
	b.armorDark.addBox(0, 2.92, 5.1, 1.32, 0.12, 0.18)

	// Nose electro-optical targeting pod + triple-barrel gatling chin turret.
	b.gunmetal.addSphere(0, 1.72, 8.15, 0.26, 6, 10)
	b.navRed.addSphere(0, 1.72, 8.40, 0.09, 5, 8)
	b.gunmetal.addCylinderY(0, 1.05, 1.38, 6.1, 0.38, 0.42, 10)
	b.armorDark.addBox(0, 0.92, 6.2, 0.56, 0.34, 0.88)
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		bx := 0.08 * math.Cos(ang)
		by := 0.92 + 0.08*math.Sin(ang)
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(bx), Y: float32(by), Z: 6.55},
			math3d.Vec3{X: float32(bx), Y: float32(by), Z: 8.10},
			0.045, 0.045, 6,
		)
	}
	// Gatling barrel clamp rings.
	b.trim.addCylinder(
		math3d.Vec3{X: 0, Y: 0.92, Z: 7.45},
		math3d.Vec3{X: 0, Y: 0.92, Z: 7.62},
		0.14, 0.14, 8,
	)

	// Twin tail booms & H-tail horizontal stabilizer bridge.
	for _, side := range []float64{-1, 1} {
		boom := []mdshSection{
			{z: -8.3, yBot: 2.35, yTop: 2.95, halfW: 0.30, bevel: 0.08},
			{z: -5.0, yBot: 2.15, yTop: 2.95, halfW: 0.42, bevel: 0.10},
			{z: -1.8, yBot: 1.95, yTop: 3.10, halfW: 0.55, bevel: 0.12},
		}
		mdshAddLoftZOffsetX(b.hull, boom, side*1.95)

		// Vertical tail fin canted slightly outward.
		finUX := mdshNorm3(math3d.Vec3{X: float32(side * 0.18), Y: 0.98, Z: 0})
		finUY := mdshNorm3(math3d.Vec3{X: float32(-side * 0.98), Y: 0.18, Z: 0})
		b.hull.addOrientedBox(
			math3d.Vec3{X: float32(side * 2.12), Y: 3.68, Z: -7.55},
			finUX, finUY, math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.92, 0.08, 1.05,
		)
		b.trim.addOrientedBox(
			math3d.Vec3{X: float32(side * 2.24), Y: 4.25, Z: -7.85},
			finUX, finUY, math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.16, 0.09, 0.72,
		)
	}
	// High horizontal stabilizer linking twin tail fins.
	b.armorDark.addBox(0, 4.15, -7.85, 4.25, 0.14, 0.95)

	// Stub missile-pod wings, under-wing ATG missiles, side door guns, and dual vectored ducted thrusters.
	for _, side := range []float64{-1, 1} {
		// Swept stub attack wing.
		ux := mdshNorm3(math3d.Vec3{X: float32(side * 0.95), Y: -0.08, Z: -0.30})
		uy := mdshNorm3(math3d.Vec3{X: float32(side * 0.08), Y: 0.99, Z: 0})
		uz := mdshNorm3(mdshCross3(ux, uy))
		b.hull.addOrientedBox(
			math3d.Vec3{X: float32(side * 4.45), Y: 2.55, Z: -0.65},
			ux, uy, uz,
			3.05, 0.18, 1.15,
		)
		b.armorDark.addOrientedBox(
			math3d.Vec3{X: float32(side * 4.45), Y: 2.58, Z: 0.35},
			ux, uy, uz,
			2.95, 0.10, 0.18,
		)

		// Dual heavy vectored ducted thrusters mounted inboard on wing shoulders.
		mdshAddDuctedThruster(b, side*2.85, 2.75, -1.75, 0.96, 1.85, vtolAngle)

		// Mid-wing multi-tube missile pod.
		b.armorDark.addBox(side*4.65, 2.05, -0.75, 0.82, 0.68, 2.15)
		b.trim.addBox(side*4.65, 2.05, 0.36, 0.74, 0.60, 0.12)
		for _, mx := range []float64{-0.20, 0.20} {
			for _, my := range []float64{-0.15, 0.15} {
				b.gunmetal.addCylinder(
					math3d.Vec3{X: float32(side*4.65 + mx), Y: float32(2.05 + my), Z: 0.38},
					math3d.Vec3{X: float32(side*4.65 + mx), Y: float32(2.05 + my), Z: 0.62},
					0.10, 0.04, 8,
				)
			}
		}

		// Outboard under-wing guided ATG missiles (2 per wing).
		for _, offX := range []float64{5.85, 6.45} {
			b.gunmetal.addCylinder(
				math3d.Vec3{X: float32(side * offX), Y: 2.02, Z: -1.85},
				math3d.Vec3{X: float32(side * offX), Y: 2.02, Z: 0.35},
				0.10, 0.09, 8,
			)
			b.trim.addCylinder(
				math3d.Vec3{X: float32(side * offX), Y: 2.02, Z: 0.35},
				math3d.Vec3{X: float32(side * offX), Y: 2.02, Z: 0.68},
				0.09, 0.01, 8,
			)
		}

		// Wingtip ECM pod & navigation light.
		b.armorDark.addCylinder(
			math3d.Vec3{X: float32(side * 7.45), Y: 2.42, Z: -2.45},
			math3d.Vec3{X: float32(side * 7.45), Y: 2.42, Z: -0.65},
			0.18, 0.16, 8,
		)
		if side < 0 {
			b.navRed.addBox(side*7.65, 2.44, -1.45, 0.14, 0.14, 0.38)
		} else {
			b.navCyan.addBox(side*7.65, 2.44, -1.45, 0.14, 0.14, 0.38)
		}

		// Side door gun mount & pintle-mounted heavy autocannon.
		doorZ := -0.45
		b.armorDark.addBox(side*1.58, 2.10, doorZ, 0.24, 1.15, 1.55)
		b.gunmetal.addCylinderY(side*1.82, 1.55, 2.02, doorZ, 0.08, 0.08, 8)
		b.gunmetal.addBox(side*1.92, 2.05, doorZ, 0.42, 0.22, 0.36)
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 2.05), Y: 2.05, Z: float32(doorZ)},
			math3d.Vec3{X: float32(side * 3.05), Y: 1.92, Z: float32(doorZ + 0.35)},
			0.07, 0.055, 8,
		)

		// Aft cruise jet nozzle at rear of fuselage.
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 0.72), Y: 2.25, Z: -4.15},
			math3d.Vec3{X: float32(side * 0.72), Y: 2.25, Z: -5.05},
			0.46, 0.36, 12,
		)
		b.thrusterGlow.addCylinder(
			math3d.Vec3{X: float32(side * 0.72), Y: 2.25, Z: -4.92},
			math3d.Vec3{X: float32(side * 0.72), Y: 2.25, Z: -5.08},
			0.31, 0.29, 12,
		)
	}

	// Aft insertion belly ramp when rampOpen is enabled.
	if rampOpen {
		ux := math3d.Vec3{X: 1, Y: 0, Z: 0}
		uz := mdshNorm3(math3d.Vec3{X: 0, Y: -1.10, Z: -2.20})
		uy := mdshNorm3(mdshCross3(uz, ux))
		b.armorDark.addOrientedBox(
			math3d.Vec3{X: 0, Y: 0.65, Z: -5.25},
			ux, uy, uz,
			1.05, 0.09, 1.25,
		)
		b.trim.addBox(0, 0.16, -6.28, 2.05, 0.08, 0.16)
		b.navCyan.addBox(0, 2.45, -4.22, 1.65, 0.08, 0.10)
	}

	// Heavy combat landing skids (port & starboard) + nose support strut grounded on y = 0.
	for _, side := range []float64{-1, 1} {
		// Long armored skid runner.
		b.gunmetal.addBox(side*1.85, 0.12, 0.50, 0.26, 0.24, 6.80)
		b.trim.addBox(side*1.85, 0.16, 3.85, 0.28, 0.18, 0.35)
		// Twin angled shock struts per skid.
		for _, sz := range []float64{-1.85, 2.25} {
			b.gunmetal.addCylinder(
				math3d.Vec3{X: float32(side * 1.15), Y: 1.22, Z: float32(sz)},
				math3d.Vec3{X: float32(side * 1.85), Y: 0.22, Z: float32(sz)},
				0.12, 0.10, 8,
			)
		}
	}
	// Forward nose landing pad.
	mdshAddLandingStrut(b, 0, 1.25, 5.05, 0, 0.0, 5.25, 0.42)

	// Seed-driven deterministic dorsal ECM fins & sensor nodes.
	mdshAddHullGreebles(b, 3.48, -2.5, 0.4, 1.1)
}

// ---------------------------------------------------------------------------
// Style 3: Cargo — Industrial Orbital Heavy Cargo Lifter
// ---------------------------------------------------------------------------

func mdshBuildCargo(b *mdshBuilder, rampOpen bool, vtolAngle float64) {
	// Central dorsal spine truss & heavy engineering core elevated high above the cargo bay.
	spine := []mdshSection{
		{z: -8.6, yBot: 3.85, yTop: 5.55, halfW: 2.15, bevel: 0.38},
		{z: -5.0, yBot: 3.75, yTop: 5.75, halfW: 2.35, bevel: 0.42},
		{z: 4.8, yBot: 3.75, yTop: 5.75, halfW: 2.35, bevel: 0.42},
		{z: 6.2, yBot: 3.50, yTop: 5.45, halfW: 2.65, bevel: 0.40},
		{z: 10.2, yBot: 3.40, yTop: 5.15, halfW: 2.55, bevel: 0.35},
		{z: 11.0, yBot: 3.65, yTop: 4.75, halfW: 2.10, bevel: 0.28},
	}
	b.hull.addLoftZ(spine, true, true)

	// Wide glazed industrial flight deck wrap-around bridge windows.
	b.glass.addBox(0, 4.38, 10.65, 4.10, 0.88, 0.85)
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(side*2.48, 4.38, 8.55, 0.28, 0.84, 3.30)
		// Window divider mullions.
		b.armorDark.addBox(side*1.20, 4.38, 11.06, 0.14, 0.94, 0.14)
		b.armorDark.addBox(side*2.58, 4.38, 8.60, 0.14, 0.94, 0.18)
	}
	// Heavy hazard-yellow bridge bumper guard & overhead floodlights.
	b.trim.addBox(0, 3.62, 11.10, 4.35, 0.24, 0.28)
	b.trim.addBox(0, 5.18, 10.45, 4.25, 0.18, 0.26)
	for _, lx := range []float64{-1.5, -0.5, 0.5, 1.5} {
		b.navCyan.addBox(lx, 5.34, 10.48, 0.36, 0.14, 0.16)
	}

	// Dorsal industrial crane gantry, communications radar dish, and fuel tanks.
	b.armorDark.addBox(0, 5.95, 0.2, 3.10, 0.42, 11.2)
	for _, side := range []float64{-1, 1} {
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 1.15), Y: 6.28, Z: -4.6},
			math3d.Vec3{X: float32(side * 1.15), Y: 6.28, Z: 3.8},
			0.44, 0.44, 10,
		)
		b.trim.addCylinder(
			math3d.Vec3{X: float32(side * 1.15), Y: 6.28, Z: -0.6},
			math3d.Vec3{X: float32(side * 1.15), Y: 6.28, Z: 0.2},
			0.47, 0.47, 10,
		)
	}
	// Rotating radar mast above flight deck.
	b.gunmetal.addCylinderY(0, 5.65, 6.45, 7.2, 0.22, 0.16, 8)
	b.trim.addBox(0, 6.50, 7.2, 1.90, 0.18, 0.32)

	// Twin outrigger boom nacelles & heavy cross-truss wing bridges.
	for _, side := range []float64{-1, 1} {
		// Fore & aft heavy cross-wing truss bridges linking central spine to outrigger booms.
		for _, bz := range []float64{-4.2, 3.2} {
			b.hull.addBox(side*4.55, 4.45, bz, 4.65, 1.15, 2.35)
			b.armorDark.addBox(side*4.55, 4.45, bz, 4.30, 1.28, 0.55)
			b.trim.addBox(side*4.55, 5.10, bz, 3.80, 0.12, 0.36)
		}

		// Massive outrigger boom nacelle (runs from z = -8.4 to +6.4).
		boom := []mdshSection{
			{z: -8.4, yBot: 3.45, yTop: 5.15, halfW: 1.05, bevel: 0.24},
			{z: -6.8, yBot: 3.30, yTop: 5.35, halfW: 1.32, bevel: 0.30},
			{z: 4.8, yBot: 3.30, yTop: 5.35, halfW: 1.32, bevel: 0.30},
			{z: 6.4, yBot: 3.55, yTop: 5.05, halfW: 0.98, bevel: 0.22},
		}
		mdshAddLoftZOffsetX(b.hull, boom, side*6.85)
		b.trim.addBox(side*8.22, 4.35, -1.0, 0.10, 0.28, 10.6)

		// Quad heavy-lift pivoting VTOL thruster pods (fore & aft on each boom).
		mdshAddVTOLPod(b, side*8.35, 4.25, 4.10, 1.02, 2.25, vtolAngle, side)
		mdshAddVTOLPod(b, side*8.35, 4.25, -5.80, 1.02, 2.25, vtolAngle, side)

		// Boom nav beacons (port=red, starboard=cyan).
		if side < 0 {
			b.navRed.addBox(side*8.22, 4.85, 5.65, 0.22, 0.22, 0.45)
		} else {
			b.navCyan.addBox(side*8.22, 4.85, 5.65, 0.22, 0.22, 0.45)
		}

		// Aft twin main orbital pusher engines on boom ends.
		b.gunmetal.addCylinder(
			math3d.Vec3{X: float32(side * 6.85), Y: 4.30, Z: -8.25},
			math3d.Vec3{X: float32(side * 6.85), Y: 4.30, Z: -9.45},
			0.82, 0.66, 12,
		)
		b.thrusterGlow.addCylinder(
			math3d.Vec3{X: float32(side * 6.85), Y: 4.30, Z: -9.28},
			math3d.Vec3{X: float32(side * 6.85), Y: 4.30, Z: -9.48},
			0.58, 0.55, 12,
		)

		// 4 Splayed heavy industrial landing legs (2 per boom) resting on y = 0.
		for _, lz := range []float64{-6.2, 4.4} {
			mdshAddLandingStrut(b, side*6.85, 3.40, lz, side*7.95, 0.0, lz, 0.92)
		}
	}

	// Underbelly magnetic container clamp frame & modular sci-fi cargo container.
	mdshBuildCargoClampBay(b, rampOpen)

	// Seed-driven industrial conduits & beacon greebles.
	mdshAddHullGreebles(b, 6.20, -4.0, 2.8, 1.6)
}

func mdshBuildCargoClampBay(b *mdshBuilder, deployed bool) {
	// Overhead magnetic clamp gantry rails beneath central spine.
	b.armorDark.addBox(0, 3.60, -1.0, 3.80, 0.30, 10.6)
	b.trim.addBox(0, 3.44, -1.0, 3.60, 0.14, 10.2)

	// Container resting height: lifted high when clamped, grounded at y=0 when deployed.
	contBotY := 0.85
	clampSpread := 0.0
	if deployed {
		contBotY = 0.0
		clampSpread = 0.72
	}
	contH := 2.45
	contW := 3.25
	contD := 8.80
	contCY := contBotY + contH*0.5

	// Ribbed ISO sci-fi cargo container.
	b.armorDark.addBox(0, contCY, -1.0, contW, contH, contD)
	b.hull.addBox(0, contCY, -1.0, contW-0.14, contH-0.14, contD-0.16)
	// Container vertical stiffening ribs & yellow corner hazard castings.
	for rz := -4.8; rz <= 2.8; rz += 1.25 {
		b.gunmetal.addBox(0, contCY, rz, contW+0.08, contH-0.25, 0.18)
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-5.32, 3.32} {
			b.trim.addBox(sx*(contW*0.5+0.02), contBotY+0.26, sz, 0.24, 0.52, 0.28)
			b.trim.addBox(sx*(contW*0.5+0.02), contBotY+contH-0.26, sz, 0.24, 0.52, 0.28)
		}
	}

	// 4 Pairs of articulated magnetic grapple clamp arms descending from the gantry.
	for _, cz := range []float64{-4.2, -1.0, 2.2} {
		for _, side := range []float64{-1, 1} {
			topX := side * 1.95
			armX := side * (contW*0.5 + 0.18 + clampSpread)
			b.gunmetal.addCylinder(
				math3d.Vec3{X: float32(topX), Y: 3.55, Z: float32(cz)},
				math3d.Vec3{X: float32(armX), Y: float32(contCY), Z: float32(cz)},
				0.14, 0.12, 8,
			)
			// Clamp jaw pad with hazard yellow housing.
			b.trim.addBox(armX, contCY, cz, 0.26, 0.85, 0.55)
			if deployed {
				b.navCyan.addBox(armX-side*0.14, contCY, cz, 0.08, 0.55, 0.35)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Dropship Sub-Assemblies
// ---------------------------------------------------------------------------

// mdshAddVTOLPod builds an armored pivoting VTOL thruster nacelle at (cx, cy, cz) rotated by pitchDeg around X.
func mdshAddVTOLPod(b *mdshBuilder, cx, cy, cz, radius, length, pitchDeg, side float64) {
	rad := pitchDeg * math.Pi / 180.0
	// Local axis: uy points along thruster exhaust-to-intake axis (at 0 deg, exhaust points -Y, intake +Y).
	// Positive pitchDeg rotates exhaust aft (-Z), intake forward (+Z) for cruise flight.
	ux := math3d.Vec3{X: 1, Y: 0, Z: 0}
	uy := mdshNorm3(math3d.Vec3{X: 0, Y: float32(math.Cos(rad)), Z: float32(math.Sin(rad))})
	uz := mdshNorm3(mdshCross3(ux, uy))

	center := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}

	// Pivot trunnion hub connecting pod to wing/boom.
	b.gunmetal.addCylinder(
		math3d.Vec3{X: float32(cx - side*radius*1.25), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: float32(cx + side*radius*0.4), Y: float32(cy), Z: float32(cz)},
		radius*0.36, radius*0.36, 10,
	)

	// Armored outer nacelle cowling box.
	b.hull.addOrientedBox(center, ux, uy, uz, radius*0.92, length*0.46, radius*1.02)
	// Hazard trim band around mid-pod.
	b.trim.addOrientedBox(center, ux, uy, uz, radius*0.96, length*0.10, radius*1.06)

	// Upper air intake shroud.
	intakeStart := mdshAddScaled(center, uy, length*0.38)
	intakeEnd := mdshAddScaled(center, uy, length*0.58)
	b.armorDark.addCylinder(intakeStart, intakeEnd, radius*0.72, radius*0.58, 12)

	// Lower vectored exhaust nozzle bell.
	nozzleStart := mdshAddScaled(center, uy, -length*0.40)
	nozzleEnd := mdshAddScaled(center, uy, -length*0.72)
	b.gunmetal.addCylinder(nozzleStart, nozzleEnd, radius*0.74, radius*0.56, 12)

	// Emissive plasma core recessed inside nozzle bell.
	glowStart := mdshAddScaled(center, uy, -length*0.62)
	glowEnd := mdshAddScaled(center, uy, -length*0.74)
	b.thrusterGlow.addCylinder(glowStart, glowEnd, radius*0.46, radius*0.44, 12)
}

// mdshAddDuctedThruster builds a large octagonal armored vectored ducted fan/jet nacelle for the gunship.
func mdshAddDuctedThruster(b *mdshBuilder, cx, cy, cz, radius, length, pitchDeg float64) {
	rad := pitchDeg * math.Pi / 180.0
	ux := math3d.Vec3{X: 1, Y: 0, Z: 0}
	uy := mdshNorm3(math3d.Vec3{X: 0, Y: float32(math.Cos(rad)), Z: float32(math.Sin(rad))})
	uz := mdshNorm3(mdshCross3(ux, uy))
	center := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}

	// Armored nacelle shroud.
	b.armorDark.addOrientedBox(center, ux, uy, uz, radius*0.96, length*0.44, radius*0.96)
	b.hull.addOrientedBox(center, ux, uy, uz, radius*1.02, length*0.26, radius*0.86)
	b.trim.addOrientedBox(mdshAddScaled(center, uy, length*0.18), ux, uy, uz, radius*1.04, length*0.06, radius*0.92)

	// Intake lip & exhaust nozzle.
	b.gunmetal.addCylinder(
		mdshAddScaled(center, uy, length*0.36),
		mdshAddScaled(center, uy, length*0.56),
		radius*0.82, radius*0.70, 12,
	)
	b.gunmetal.addCylinder(
		mdshAddScaled(center, uy, -length*0.38),
		mdshAddScaled(center, uy, -length*0.68),
		radius*0.80, radius*0.62, 12,
	)
	b.thrusterGlow.addCylinder(
		mdshAddScaled(center, uy, -length*0.58),
		mdshAddScaled(center, uy, -length*0.70),
		radius*0.54, radius*0.50, 12,
	)
}

// mdshAddLandingStrut builds a telescopic hydraulic landing leg and articulated footpad resting at footY.
func mdshAddLandingStrut(b *mdshBuilder, topX, topY, topZ, footX, footY, footZ, padRadius float64) {
	pTop := math3d.Vec3{X: float32(topX), Y: float32(topY), Z: float32(topZ)}
	pMid := math3d.Vec3{
		X: float32(topX + (footX-topX)*0.55),
		Y: float32(topY + (footY+0.18-topY)*0.55),
		Z: float32(topZ + (footZ-topZ)*0.55),
	}
	pFoot := math3d.Vec3{X: float32(footX), Y: float32(footY + 0.16), Z: float32(footZ)}

	// Upper armored strut sleeve & lower chrome/gunmetal oleo piston.
	b.armorDark.addCylinder(pTop, pMid, padRadius*0.34, padRadius*0.28, 8)
	b.gunmetal.addCylinder(pMid, pFoot, padRadius*0.20, padRadius*0.18, 8)

	// Diagonal stabilizer brace.
	braceTop := math3d.Vec3{X: float32(topX * 0.85), Y: float32(topY + 0.15), Z: float32(topZ + 0.45)}
	b.gunmetal.addCylinder(braceTop, pMid, padRadius*0.11, padRadius*0.10, 6)

	// Wide articulated footpad resting cleanly on footY.
	b.armorDark.addCylinderY(footX, footY, footY+0.14, footZ, padRadius, padRadius*0.78, 8)
	b.trim.addCylinderY(footX, footY+0.14, footY+0.20, footZ, padRadius*0.58, padRadius*0.48, 8)
}

// mdshAddHullGreebles adds deterministic seed-driven dorsal antennas, sensor masts, and reactive armor blocks.
func mdshAddHullGreebles(b *mdshBuilder, baseY, minZ, maxZ, halfSpanX float64) {
	antCount := 2 + b.rng.Intn(3)
	for i := 0; i < antCount; i++ {
		ax := (b.rng.Float64()*2 - 1) * halfSpanX * 0.65
		az := minZ + b.rng.Float64()*(maxZ-minZ)
		ah := 0.45 + b.rng.Float64()*0.55
		b.gunmetal.addCylinderY(ax, baseY, baseY+ah, az, 0.035, 0.015, 6)
		b.armorDark.addBox(ax, baseY+0.05, az, 0.16, 0.10, 0.16)
	}

	// Dorsal ERA / equipment canisters placed symmetrically.
	podCount := 2 + b.rng.Intn(2)
	for i := 0; i < podCount; i++ {
		px := 0.35 + b.rng.Float64()*(halfSpanX*0.55)
		pz := minZ + b.rng.Float64()*(maxZ-minZ)
		pw := 0.24 + b.rng.Float64()*0.18
		pd := 0.45 + b.rng.Float64()*0.40
		for _, side := range []float64{-1, 1} {
			b.armorDark.addBox(side*px, baseY+0.07, pz, pw, 0.14, pd)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-level Geometry Primitives & Math Helpers
// ---------------------------------------------------------------------------

type mdshSection struct {
	z     float64
	yBot  float64
	yTop  float64
	halfW float64
	bevel float64
}

func mdshSectionRing(sec mdshSection, offsetX float64) [8]math3d.Vec3 {
	hw := sec.halfW
	h := sec.yTop - sec.yBot
	b := math.Min(sec.bevel, math.Min(hw*0.48, h*0.45))
	z := float32(sec.z)
	// Counter-clockwise ring when viewed from +Z looking toward -Z.
	return [8]math3d.Vec3{
		{X: float32(offsetX - hw + b), Y: float32(sec.yBot), Z: z},
		{X: float32(offsetX + hw - b), Y: float32(sec.yBot), Z: z},
		{X: float32(offsetX + hw), Y: float32(sec.yBot + b), Z: z},
		{X: float32(offsetX + hw), Y: float32(sec.yTop - b), Z: z},
		{X: float32(offsetX + hw - b), Y: float32(sec.yTop), Z: z},
		{X: float32(offsetX - hw + b), Y: float32(sec.yTop), Z: z},
		{X: float32(offsetX - hw), Y: float32(sec.yTop - b), Z: z},
		{X: float32(offsetX - hw), Y: float32(sec.yBot + b), Z: z},
	}
}

func (s *mdshSubmesh) addLoftZ(sections []mdshSection, capBack, capFront bool) {
	mdshAddLoftZOffsetX(s, sections, 0)
	_ = capBack
	_ = capFront
}

func mdshAddLoftZOffsetX(s *mdshSubmesh, sections []mdshSection, offsetX float64) {
	if len(sections) < 2 {
		return
	}
	rings := make([][8]math3d.Vec3, len(sections))
	for i, sec := range sections {
		rings[i] = mdshSectionRing(sec, offsetX)
	}
	for i := 0; i < len(rings)-1; i++ {
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			// Outward-facing quad between ring i (smaller z) and ring i+1 (larger z).
			s.addQuad(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k])
		}
	}
	// Back cap (-Z outward normal).
	sec0 := sections[0]
	c0 := math3d.Vec3{X: float32(offsetX), Y: float32(0.5 * (sec0.yBot + sec0.yTop)), Z: float32(sec0.z)}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTri(c0, rings[0][kn], rings[0][k])
	}
	// Front cap (+Z outward normal).
	secN := sections[len(sections)-1]
	cN := math3d.Vec3{X: float32(offsetX), Y: float32(0.5 * (secN.yBot + secN.yTop)), Z: float32(secN.z)}
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		s.addTri(cN, rings[len(rings)-1][k], rings[len(rings)-1][kn])
	}
}

func (s *mdshSubmesh) addTri(a, b, c math3d.Vec3) {
	s.addTriUV(a, b, c,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
}

func (s *mdshSubmesh) addTriUV(a, b, c math3d.Vec3, uva, uvb, uvc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mdshCross3(ab, ac)
	nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if nLen < 1e-10 {
		return
	}
	inv := float32(1.0 / nLen)
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, uva, uvb, uvc)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mdshSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	w := mdshDist3(a, b)
	h := mdshDist3(a, d)
	if w < 1e-5 {
		w = 1
	}
	if h < 1e-5 {
		h = 1
	}
	// Scale UVs proportionally to world meters (1 UV unit per 2 meters).
	u := float32(w * 0.5)
	v := float32(h * 0.5)
	s.addTriUV(a, b, c,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: u, Y: 0},
		math3d.Vec2{X: u, Y: v},
	)
	s.addTriUV(a, c, d,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: u, Y: v},
		math3d.Vec2{X: 0, Y: v},
	)
}

func (s *mdshSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

func (s *mdshSubmesh) addOrientedBox(center, ux, uy, uz math3d.Vec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + ux.X*float32(sx*hx) + uy.X*float32(sy*hy) + uz.X*float32(sz*hz),
			Y: center.Y + ux.Y*float32(sx*hx) + uy.Y*float32(sy*hy) + uz.Y*float32(sz*hz),
			Z: center.Z + ux.Z*float32(sx*hx) + uy.Z*float32(sy*hy) + uz.Z*float32(sz*hz),
		}
	}
	v000 := pt(-1, -1, -1)
	v100 := pt(1, -1, -1)
	v110 := pt(1, 1, -1)
	v010 := pt(-1, 1, -1)
	v001 := pt(-1, -1, 1)
	v101 := pt(1, -1, 1)
	v111 := pt(1, 1, 1)
	v011 := pt(-1, 1, 1)

	s.addQuad(v001, v101, v111, v011) // +Z
	s.addQuad(v100, v000, v010, v110) // -Z
	s.addQuad(v101, v100, v110, v111) // +X
	s.addQuad(v000, v001, v011, v010) // -X
	s.addQuad(v011, v111, v110, v010) // +Y
	s.addQuad(v000, v100, v101, v001) // -Y
}

func (s *mdshSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, sides int) {
	s.addCylinder(
		math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)},
		r0, r1, sides,
	)
}

func (s *mdshSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 3
	}
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if segLen < 1e-7 {
		return
	}
	ax := math3d.Vec3{X: float32(dx / segLen), Y: float32(dy / segLen), Z: float32(dz / segLen)}
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(ax.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mdshNorm3(mdshCross3(ref, ax))
	v := mdshNorm3(mdshCross3(ax, u))

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(sides))
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = math3d.Vec3{
			X: p0.X + float32(r0)*(u.X*float32(ca)+v.X*float32(sa)),
			Y: p0.Y + float32(r0)*(u.Y*float32(ca)+v.Y*float32(sa)),
			Z: p0.Z + float32(r0)*(u.Z*float32(ca)+v.Z*float32(sa)),
		}
		ring1[i] = math3d.Vec3{
			X: p1.X + float32(r1)*(u.X*float32(ca)+v.X*float32(sa)),
			Y: p1.Y + float32(r1)*(u.Y*float32(ca)+v.Y*float32(sa)),
			Z: p1.Z + float32(r1)*(u.Z*float32(ca)+v.Z*float32(sa)),
		}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		if r0 > 1e-6 {
			s.addTri(p0, ring0[in], ring0[i])
		}
		if r1 > 1e-6 {
			s.addTri(p1, ring1[i], ring1[in])
		}
	}
}

func (s *mdshSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	pt := func(lat, lon int) math3d.Vec3 {
		theta := float64(lat) * math.Pi / float64(latSegs)
		phi := float64(lon) * 2.0 * math.Pi / float64(lonSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		return math3d.Vec3{
			X: float32(cx + r*st*math.Cos(phi)),
			Y: float32(cy + r*ct),
			Z: float32(cz + r*st*math.Sin(phi)),
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := pt(lat, lon)
			b := pt(lat+1, lon)
			c := pt(lat+1, lon+1)
			d := pt(lat, lon+1)
			if lat > 0 {
				s.addTri(a, b, d)
			}
			if lat < latSegs-1 {
				s.addTri(b, c, d)
			}
		}
	}
}

func mdshAddScaled(p, dir math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{
		X: p.X + dir.X*f,
		Y: p.Y + dir.Y*f,
		Z: p.Z + dir.Z*f,
	}
}

func mdshCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mdshNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mdshDist3(a, b math3d.Vec3) float64 {
	dx := float64(b.X - a.X)
	dy := float64(b.Y - a.Y)
	dz := float64(b.Z - a.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mdshRound3(v float64) float64 {
	return math.Round(v*1e3) / 1e3
}

func mdshCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mdshWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdropship-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
