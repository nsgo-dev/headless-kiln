package meshho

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

var MeshhovercarCommand = &clikit.Command{
	Name:    "meshhovercar",
	Summary: "Generate procedural cyberpunk spinner, sleek sci-fi hover sedan, and utility hover truck GLBs",
	Define:  mhvccDefine,
}

const (
	mhvccDefaultStyle = "spinner"
	mhvccDefaultSeed  = int64(1)

	mhvccMinWidth  = 1.2
	mhvccMaxWidth  = 6.0
	mhvccMinDepth  = 2.5
	mhvccMaxDepth  = 12.0
	mhvccMinHeight = 0.8
	mhvccMaxHeight = 4.5
	mhvccMinHover  = 0.0
	mhvccMaxHover  = 2.0
)

type mhvccOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Hover  float64
	Seed   int64
}

type mhvccReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Hover     float64    `json:"hover"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhvccResult struct {
	clikit.Result
	mhvccReport
}

func mhvccDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		hover   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhvccDefaultStyle, "hovercar `style`: spinner, sedan, or truck")
	fs.Float64Var(&width, "width", 0, "overall vehicle `width` in meters (0 = style default; otherwise in [1.2, 6.0])")
	fs.Float64Var(&depth, "depth", 0, "overall vehicle `length` in meters (0 = style default; otherwise in [2.5, 12.0])")
	fs.Float64Var(&height, "height", 0, "overall vehicle `height` in meters (0 = style default; otherwise in [0.8, 4.5])")
	fs.Float64Var(&hover, "hover", 0, "underside hover `clearance` in meters in [0.0, 2.0]")
	fs.Int64Var(&seed, "seed", mhvccDefaultSeed, "deterministic PRNG `seed` for hardware and cargo variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hovercar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hovercar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhvccValidStyle(style) {
			return clikit.Usagef("-style must be spinner, sedan, or truck, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width > 0 && (width < mhvccMinWidth || width > mhvccMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mhvccMinWidth, mhvccMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth > 0 && (depth < mhvccMinDepth || depth > mhvccMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mhvccMinDepth, mhvccMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height > 0 && (height < mhvccMinHeight || height > mhvccMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mhvccMinHeight, mhvccMaxHeight, height)
		}
		if math.IsNaN(hover) || math.IsInf(hover, 0) || hover < mhvccMinHover || hover > mhvccMaxHover {
			return clikit.Usagef("-hover must be finite and in [%.1f, %.1f], got %v", mhvccMinHover, mhvccMaxHover, hover)
		}

		opts := mhvccOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Hover:  hover,
			Seed:   seed,
		}

		rep, err := mhvccWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhvccResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhovercar"},
			mhvccReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, hover=%.2fm, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Hover, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhvccValidStyle(s string) bool {
	switch s {
	case "spinner", "sedan", "truck":
		return true
	default:
		return false
	}
}

func mhvccDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "sedan":
		return 2.05, 4.75, 1.28
	case "truck":
		return 2.55, 6.20, 2.20
	default: // spinner
		return 2.25, 4.90, 1.42
	}
}

type mhvccPalette struct {
	hull       scenemodel.Material
	trim       scenemodel.Material
	glass      scenemodel.Material
	metal      scenemodel.Material
	repulsor   scenemodel.Material
	lightWhite scenemodel.Material
	lightRed   scenemodel.Material
	lightBlue  scenemodel.Material
}

func mhvccBuildPalette(style string) mhvccPalette {
	hullMat := scenemodel.Material{
		Name:      "hovercar_hull",
		BaseColor: math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.27, W: 1}, // Matte cyberpunk slate
		Roughness: 0.44,
		Metallic:  0.58,
	}
	switch style {
	case "sedan":
		hullMat = scenemodel.Material{
			Name:      "hovercar_hull",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1}, // Metallic pearl silver
			Roughness: 0.22,
			Metallic:  0.76,
		}
	case "truck":
		hullMat = scenemodel.Material{
			Name:      "hovercar_hull",
			BaseColor: math3d.Vec4{X: 0.68, Y: 0.46, Z: 0.16, W: 1}, // Industrial ochre armor
			Roughness: 0.56,
			Metallic:  0.34,
		}
	}

	return mhvccPalette{
		hull: hullMat,
		trim: scenemodel.Material{
			Name:      "hovercar_trim",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1}, // Dark carbon trim
			Roughness: 0.52,
			Metallic:  0.35,
		},
		glass: scenemodel.Material{
			Name:      "hovercar_glass",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.15, Z: 0.22, W: 1}, // Tinted dark canopy glass
			Roughness: 0.10,
			Metallic:  0.22,
		},
		metal: scenemodel.Material{
			Name:      "hovercar_metal",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.63, W: 1}, // Brushed steel thrusters
			Roughness: 0.30,
			Metallic:  0.90,
		},
		repulsor: scenemodel.Material{
			Name:      "hovercar_repulsor",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.88, Z: 1.00, W: 1},
			Emissive:  math3d.Vec3{X: 0.35, Y: 1.75, Z: 2.30},
			Roughness: 0.18,
			Metallic:  0.10,
		},
		lightWhite: scenemodel.Material{
			Name:      "hovercar_light_white",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.97, Z: 1.00, W: 1},
			Emissive:  math3d.Vec3{X: 2.10, Y: 2.20, Z: 2.40},
			Roughness: 0.14,
			Metallic:  0.05,
		},
		lightRed: scenemodel.Material{
			Name:      "hovercar_light_red",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.14, Z: 0.16, W: 1},
			Emissive:  math3d.Vec3{X: 2.30, Y: 0.22, Z: 0.20},
			Roughness: 0.16,
			Metallic:  0.05,
		},
		lightBlue: scenemodel.Material{
			Name:      "hovercar_light_blue",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.45, Z: 1.00, W: 1},
			Emissive:  math3d.Vec3{X: 0.24, Y: 0.95, Z: 2.40},
			Roughness: 0.16,
			Metallic:  0.05,
		},
	}
}

type mhvccSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhvccBuilder struct {
	hull       *mhvccSubmesh
	trim       *mhvccSubmesh
	glass      *mhvccSubmesh
	metal      *mhvccSubmesh
	repulsor   *mhvccSubmesh
	lightWhite *mhvccSubmesh
	lightRed   *mhvccSubmesh
	lightBlue  *mhvccSubmesh
	rng        *rand.Rand
}

func mhvccNewBuilder(seed int64) *mhvccBuilder {
	return &mhvccBuilder{
		hull:       &mhvccSubmesh{},
		trim:       &mhvccSubmesh{},
		glass:      &mhvccSubmesh{},
		metal:      &mhvccSubmesh{},
		repulsor:   &mhvccSubmesh{},
		lightWhite: &mhvccSubmesh{},
		lightRed:   &mhvccSubmesh{},
		lightBlue:  &mhvccSubmesh{},
		rng:        rand.New(rand.NewSource(seed)),
	}
}

func (b *mhvccBuilder) allSubmeshes() []*mhvccSubmesh {
	return []*mhvccSubmesh{
		b.hull, b.trim, b.glass, b.metal,
		b.repulsor, b.lightWhite, b.lightRed, b.lightBlue,
	}
}

func mhvccBuild(opts mhvccOptions) (*scenemodel.Built, mhvccReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhvccDefaultStyle
	}
	if !mhvccValidStyle(style) {
		return nil, mhvccReport{}, fmt.Errorf("gen mesh hovercar: unknown style %q", opts.Style)
	}

	defW, defD, defH := mhvccDefaultDims(style)
	targetW, targetD, targetH := opts.Width, opts.Depth, opts.Height
	if targetW <= 0 {
		targetW = defW
	}
	if targetD <= 0 {
		targetD = defD
	}
	if targetH <= 0 {
		targetH = defH
	}
	hover := opts.Hover
	if hover < 0 {
		hover = 0
	}

	b := mhvccNewBuilder(opts.Seed)
	switch style {
	case "spinner":
		mhvccBuildSpinner(b)
	case "sedan":
		mhvccBuildSedan(b)
	case "truck":
		mhvccBuildTruck(b)
	}

	b.fitAndGround(targetW, targetH, targetD, hover)

	pal := mhvccBuildPalette(style)
	type matEntry struct {
		sub *mhvccSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{b.hull, pal.hull},
		{b.trim, pal.trim},
		{b.glass, pal.glass},
		{b.metal, pal.metal},
		{b.repulsor, pal.repulsor},
		{b.lightWhite, pal.lightWhite},
		{b.lightRed, pal.lightRed},
		{b.lightBlue, pal.lightBlue},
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
	node := scene3d.NewNode("hovercar")
	if err := root.AddChild(node); err != nil {
		return nil, mhvccReport{}, fmt.Errorf("gen mesh hovercar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hovercar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hovercar",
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

	rep := mhvccReport{
		Style:     style,
		Width:     mhvccRound6(bMax[0] - bMin[0]),
		Depth:     mhvccRound6(bMax[2] - bMin[2]),
		Height:    mhvccRound6(bMax[1] - bMin[1]),
		Hover:     mhvccRound6(hover),
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhvccCleanVec3(bMin),
		BoundsMax: mhvccCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhvccWriteGLB(outPath string, opts mhvccOptions) (mhvccReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhvccReport{}, errors.New("gen mesh hovercar: output path is required")
	}
	built, rep, err := mhvccBuild(opts)
	if err != nil {
		return mhvccReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhvccReport{}, fmt.Errorf("gen mesh hovercar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhvccReport{}, fmt.Errorf("gen mesh hovercar: mkdir: %w", err)
	}
	if err := mhvccWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhvccReport{}, fmt.Errorf("gen mesh hovercar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// fitAndGround scales the assembled vehicle to target (width, height, depth),
// centers X and Z around 0, places the lowest vertex at y = hover, and
// recomputes flat triangle normals so non-uniform scaling preserves unit normals.
func (b *mhvccBuilder) fitAndGround(targetW, targetH, targetD, hover float64) {
	minV := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxV := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range b.allSubmeshes() {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minV[0] {
				minV[0] = x
			}
			if y < minV[1] {
				minV[1] = y
			}
			if z < minV[2] {
				minV[2] = z
			}
			if x > maxV[0] {
				maxV[0] = x
			}
			if y > maxV[1] {
				maxV[1] = y
			}
			if z > maxV[2] {
				maxV[2] = z
			}
		}
	}
	if math.IsInf(minV[0], 0) {
		return
	}

	curW := maxV[0] - minV[0]
	curH := maxV[1] - minV[1]
	curD := maxV[2] - minV[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 && targetW > 0 {
		sx = targetW / curW
	}
	if curH > 1e-6 && targetH > 0 {
		sy = targetH / curH
	}
	if curD > 1e-6 && targetD > 0 {
		sz = targetD / curD
	}
	cx := (minV[0] + maxV[0]) * 0.5
	cz := (minV[2] + maxV[2]) * 0.5

	for _, s := range b.allSubmeshes() {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y)-minV[1])*sy + hover),
				Z: float32((float64(p.Z) - cz) * sz),
			}
		}
		// Recompute per-triangle flat normals after scaling.
		for i := 0; i+2 < len(s.indices); i += 3 {
			i0, i1, i2 := s.indices[i], s.indices[i+1], s.indices[i+2]
			p0, p1, p2 := s.positions[i0], s.positions[i1], s.positions[i2]
			e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
			e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
			n := mhvccNorm3(mhvccCross3(e1, e2))
			s.normals[i0] = n
			s.normals[i1] = n
			s.normals[i2] = n
		}
	}
}

// ---------------------------------------------------------------------------
// Style builders (Z+ is forward nose, Z- is tail, Y+ is up, X+ is starboard)
// ---------------------------------------------------------------------------

// mhvccBuildSpinner builds a Blade-Runner-inspired angular cyberpunk police
// patrol spinner with split cantilevered front thruster pods, sloped armored
// windshield canopy, rooftop red/blue lightbar, rear vectored jet vents, and
// glowing underside repulsor rings.
func mhvccBuildSpinner(b *mhvccBuilder) {
	antJitter := (b.rng.Float64() - 0.5) * 0.08
	podSpread := 0.72 + (b.rng.Float64()-0.5)*0.03

	// Central armored fuselage lofted along Z (-2.35 tail to +1.75 nose bridge).
	b.hull.addLoftZ([]mhvccSectionZ{
		{z: -2.35, yBot: 0.24, yTop: 0.86, wBot: 0.90, wTop: 0.76},
		{z: -1.75, yBot: 0.16, yTop: 0.96, wBot: 0.98, wTop: 0.86},
		{z: -0.75, yBot: 0.12, yTop: 1.02, wBot: 1.02, wTop: 0.90},
		{z: 0.45, yBot: 0.12, yTop: 0.86, wBot: 0.96, wTop: 0.76},
		{z: 1.45, yBot: 0.16, yTop: 0.60, wBot: 0.56, wTop: 0.44},
		{z: 1.85, yBot: 0.22, yTop: 0.48, wBot: 0.36, wTop: 0.30},
	})

	// Underbody dark carbon belly pan and recessed nose bumper chin.
	b.trim.addLoftZ([]mhvccSectionZ{
		{z: -2.30, yBot: 0.18, yTop: 0.28, wBot: 0.82, wTop: 0.92},
		{z: -1.40, yBot: 0.08, yTop: 0.18, wBot: 0.90, wTop: 0.98},
		{z: 0.70, yBot: 0.08, yTop: 0.18, wBot: 0.86, wTop: 0.94},
		{z: 1.80, yBot: 0.16, yTop: 0.26, wBot: 0.34, wTop: 0.42},
	})
	// Recessed center nose sensor grille & bumper bar.
	b.trim.addBox(0, 0.34, 1.88, 0.62, 0.18, 0.12)
	b.metal.addBox(0, 0.34, 1.94, 0.50, 0.06, 0.05)

	// Split cantilevered front thruster pods extending forward to +2.45.
	for _, side := range []float64{-1, 1} {
		px := side * podSpread
		// Connecting armored cantilever arm from central hull to pod.
		b.trim.addBox(side*0.48, 0.34, 1.38, 0.44, 0.22, 0.52)
		b.metal.addBox(side*0.48, 0.30, 1.66, 0.34, 0.10, 0.14)

		// Main armored pod cowling (sloped forward nose).
		b.hull.addLoftZOffsetX(px, []mhvccSectionZ{
			{z: 0.65, yBot: 0.14, yTop: 0.68, wBot: 0.32, wTop: 0.26},
			{z: 1.45, yBot: 0.12, yTop: 0.66, wBot: 0.34, wTop: 0.28},
			{z: 2.15, yBot: 0.14, yTop: 0.54, wBot: 0.31, wTop: 0.25},
			{z: 2.48, yBot: 0.20, yTop: 0.40, wBot: 0.24, wTop: 0.20},
		})
		// Outer armored fender guard plate.
		b.trim.addBox(px+side*0.33, 0.36, 1.56, 0.06, 0.28, 1.42)
		// Front intake cavity and horizontal steel louvers.
		b.trim.addBox(px, 0.30, 2.48, 0.38, 0.16, 0.08)
		for k := 0; k < 3; k++ {
			ly := 0.25 + float64(k)*0.05
			b.metal.addBox(px, ly, 2.52, 0.34, 0.018, 0.05)
		}
		// Recessed dual white LED headlights inside pod brow.
		b.lightWhite.addBox(px, 0.42, 2.46, 0.32, 0.055, 0.06)

		// Underside vertical-lift repulsor housing & glowing cyan ring.
		b.metal.addFrustumY(px, 0.03, 0.15, 1.55, 0.24, 0.27, 16)
		b.trim.addFrustumY(px, 0.02, 0.06, 1.55, 0.20, 0.23, 16)
		b.repulsor.addTorusY(px, 0.03, 1.55, 0.18, 0.032, 18, 8)
		b.repulsor.addFrustumY(px, 0.04, 0.08, 1.55, 0.10, 0.12, 12)
	}

	// Sloped armored windshield canopy & faceted cabin greenhouse.
	b.glass.addLoftZ([]mhvccSectionZ{
		{z: -1.15, yBot: 0.90, yTop: 1.24, wBot: 0.72, wTop: 0.54},
		{z: -0.35, yBot: 0.94, yTop: 1.32, wBot: 0.78, wTop: 0.58},
		{z: 0.45, yBot: 0.84, yTop: 1.28, wBot: 0.74, wTop: 0.54},
		{z: 1.28, yBot: 0.58, yTop: 0.82, wBot: 0.56, wTop: 0.44},
	})
	// Armored roof cap over canopy.
	b.hull.addLoftZ([]mhvccSectionZ{
		{z: -1.25, yBot: 1.22, yTop: 1.30, wBot: 0.58, wTop: 0.50},
		{z: -0.25, yBot: 1.30, yTop: 1.37, wBot: 0.60, wTop: 0.52},
		{z: 0.52, yBot: 1.26, yTop: 1.33, wBot: 0.56, wTop: 0.48},
	})
	// Heavy dark carbon A-pillars, B-pillars, and center windshield spine.
	b.trim.addBoxRotX(0, 1.06, 0.88, 0.07, 0.06, 0.96, 0.52)
	for _, side := range []float64{-1, 1} {
		// Sloped A-pillar.
		b.trim.addBoxRotX(side*0.58, 1.02, 0.86, 0.07, 0.07, 0.96, 0.52)
		// Rear C-pillar buttress.
		b.trim.addBoxRotX(side*0.64, 1.06, -1.05, 0.10, 0.09, 0.62, -0.38)
		// Gull-wing door seam rib & side sill skirt.
		b.trim.addBox(side*0.98, 0.48, -0.25, 0.08, 0.24, 1.90)
		// Side cooling vent louvers.
		for k := 0; k < 4; k++ {
			vz := -1.45 + float64(k)*0.18
			b.metal.addBox(side*0.97, 0.66, vz, 0.07, 0.16, 0.07)
		}
		// Side police marker LED.
		b.lightBlue.addBox(side*1.01, 0.52, 0.58, 0.04, 0.045, 0.16)
	}

	// Rooftop flashing red/blue police lightbar.
	b.metal.addBox(-0.34, 1.37, 0.05, 0.07, 0.06, 0.12)
	b.metal.addBox(0.34, 1.37, 0.05, 0.07, 0.06, 0.12)
	b.trim.addBox(0, 1.41, 0.05, 0.96, 0.07, 0.18)
	b.lightRed.addBox(-0.28, 1.42, 0.05, 0.34, 0.065, 0.16)
	b.lightBlue.addBox(0.28, 1.42, 0.05, 0.34, 0.065, 0.16)
	b.lightWhite.addBox(0, 1.42, 0.13, 0.14, 0.05, 0.04)

	// Rear deck engine louvers & twin whip comms antennas.
	for k := 0; k < 5; k++ {
		lz := -1.35 - float64(k)*0.18
		b.trim.addBoxRotX(0, 0.98-float64(k)*0.02, lz, 1.18, 0.035, 0.12, -0.22)
	}
	b.metal.addFrustumY(-0.56, 0.96, 1.46+antJitter, -1.98, 0.012, 0.005, 8)
	b.metal.addFrustumY(0.56, 0.96, 1.36-antJitter, -1.98, 0.012, 0.005, 8)

	// Rear vectored jet exhaust vents, taillight bar, and rear underside repulsors.
	b.trim.addBox(0, 0.54, -2.37, 1.66, 0.42, 0.12)
	b.lightRed.addBox(0, 0.78, -2.38, 1.54, 0.07, 0.06)
	for _, side := range []float64{-1, 1} {
		ex := side * 0.48
		// Vectored jet nozzle shroud & cyan afterburner core.
		b.metal.addFrustumZ(ex, 0.48, -2.48, -2.30, 0.21, 0.25, 14)
		b.trim.addFrustumZ(ex, 0.48, -2.49, -2.42, 0.17, 0.19, 14)
		b.repulsor.addFrustumZ(ex, 0.48, -2.46, -2.38, 0.13, 0.15, 12)
		b.metal.addTorusZ(ex, 0.48, -2.47, 0.20, 0.025, 14, 6)

		// Rear underside repulsor ring.
		rx := side * 0.58
		b.metal.addFrustumY(rx, 0.03, 0.15, -1.48, 0.27, 0.30, 16)
		b.trim.addFrustumY(rx, 0.02, 0.06, -1.48, 0.22, 0.25, 16)
		b.repulsor.addTorusY(rx, 0.03, -1.48, 0.20, 0.035, 18, 8)
		b.repulsor.addFrustumY(rx, 0.04, 0.08, -1.48, 0.11, 0.13, 12)
	}
}

// mhvccBuildSedan builds a sleek retro-futuristic wedge hover coupe with
// wraparound tinted greenhouse, concealed wheel-well hover nacelles, full-width
// LED headlight/taillight bars, and aerodynamic rear diffuser.
func mhvccBuildSedan(b *mhvccBuilder) {
	wingLift := 0.08 + (b.rng.Float64()-0.5)*0.02

	// Continuous sculpted wedge coupe hull along Z (-2.32 tail to +2.38 nose).
	b.hull.addLoftZ([]mhvccSectionZ{
		{z: -2.32, yBot: 0.30, yTop: 0.84, wBot: 0.88, wTop: 0.80},
		{z: -1.75, yBot: 0.18, yTop: 0.92, wBot: 0.98, wTop: 0.88},
		{z: -0.80, yBot: 0.14, yTop: 0.90, wBot: 1.02, wTop: 0.92},
		{z: 0.60, yBot: 0.14, yTop: 0.82, wBot: 1.00, wTop: 0.90},
		{z: 1.65, yBot: 0.16, yTop: 0.64, wBot: 0.92, wTop: 0.82},
		{z: 2.22, yBot: 0.20, yTop: 0.44, wBot: 0.78, wTop: 0.68},
		{z: 2.38, yBot: 0.24, yTop: 0.36, wBot: 0.66, wTop: 0.60},
	})

	// Lower carbon aero splitter, side skirts, and underbody floor.
	b.trim.addLoftZ([]mhvccSectionZ{
		{z: -2.30, yBot: 0.22, yTop: 0.32, wBot: 0.86, wTop: 0.90},
		{z: -1.60, yBot: 0.10, yTop: 0.20, wBot: 0.94, wTop: 1.00},
		{z: 1.60, yBot: 0.10, yTop: 0.20, wBot: 0.92, wTop: 0.98},
		{z: 2.40, yBot: 0.16, yTop: 0.24, wBot: 0.68, wTop: 0.74},
	})

	// Wraparound tinted panoramic greenhouse.
	b.glass.addLoftZ([]mhvccSectionZ{
		{z: -1.68, yBot: 0.88, yTop: 0.94, wBot: 0.76, wTop: 0.64},
		{z: -0.92, yBot: 0.86, yTop: 1.22, wBot: 0.82, wTop: 0.60},
		{z: 0.18, yBot: 0.82, yTop: 1.24, wBot: 0.82, wTop: 0.60},
		{z: 1.22, yBot: 0.66, yTop: 0.76, wBot: 0.74, wTop: 0.62},
	})
	// Sleek metallic roof strip and shark-fin sensor.
	b.hull.addLoftZ([]mhvccSectionZ{
		{z: -0.95, yBot: 1.20, yTop: 1.26, wBot: 0.62, wTop: 0.54},
		{z: 0.18, yBot: 1.22, yTop: 1.27, wBot: 0.62, wTop: 0.54},
	})
	b.trim.addBoxRotX(0, 1.28, -0.78, 0.04, 0.08, 0.22, -0.25)

	// Full-width recessed front LED headlight bar & dark intake slot.
	b.trim.addBox(0, 0.34, 2.38, 1.38, 0.12, 0.07)
	b.lightWhite.addBox(0, 0.38, 2.40, 1.32, 0.042, 0.05)

	// Full-width rear crimson LED taillight blade & dark fascia.
	b.trim.addBox(0, 0.66, -2.33, 1.64, 0.24, 0.08)
	b.lightRed.addBox(0, 0.74, -2.36, 1.56, 0.055, 0.05)

	// Aerodynamic rear multi-fin diffuser & twin flush ion exhausts.
	b.trim.addBox(0, 0.28, -2.30, 1.58, 0.18, 0.26)
	for i := -2; i <= 2; i++ {
		fx := float64(i) * 0.26
		b.trim.addBox(fx, 0.22, -2.34, 0.03, 0.16, 0.26)
	}
	for _, side := range []float64{-1, 1} {
		b.metal.addFrustumZ(side*0.48, 0.46, -2.40, -2.26, 0.11, 0.13, 14)
		b.repulsor.addFrustumZ(side*0.48, 0.46, -2.39, -2.31, 0.07, 0.08, 12)
	}

	// Floating aerodynamic rear wing spoiler.
	b.trim.addBox(-0.52, 0.88+wingLift*0.5, -2.14, 0.045, wingLift+0.06, 0.18)
	b.trim.addBox(0.52, 0.88+wingLift*0.5, -2.14, 0.045, wingLift+0.06, 0.18)
	b.hull.addBoxRotX(0, 0.90+wingLift, -2.18, 1.66, 0.042, 0.26, 0.10)

	// Side aero camera pods, side sill accent strips, and 4 concealed wheel-well hover nacelles.
	for _, side := range []float64{-1, 1} {
		// Aero camera winglet.
		b.trim.addBox(side*0.92, 0.84, 0.78, 0.16, 0.045, 0.10)
		// Subtle illuminated blue-cyan side sill accent line.
		b.lightBlue.addBox(side*1.00, 0.20, 0.0, 0.03, 0.028, 1.65)

		// Front and rear concealed hover nacelles tucked under fender arches.
		for _, nz := range []float64{1.32, -1.28} {
			nx := side * 0.72
			// Fender bulge arch.
			b.hull.addBoxRotZ(side*0.94, 0.42, nz, 0.18, 0.34, 0.78, side*0.18)
			// Gimbaled brushed-steel shroud ring & cyan repulsor glow underneath.
			b.metal.addFrustumY(nx, 0.02, 0.14, nz, 0.26, 0.29, 18)
			b.trim.addFrustumY(nx, 0.01, 0.05, nz, 0.21, 0.24, 18)
			b.repulsor.addTorusY(nx, 0.02, nz, 0.19, 0.030, 18, 8)
		}
	}
}

// mhvccBuildTruck builds a rugged sci-fi industrial hover cargo flatbed with
// boxy armored forward cab, 4 corner ducted anti-grav thruster housings, side
// guardrails, cargo deck, and deterministic strapped industrial cargo crates.
func mhvccBuildTruck(b *mhvccBuilder) {
	// Heavy structural steel underframe chassis (-3.00 tail to +2.85 front).
	b.trim.addBox(0, 0.42, -0.08, 1.88, 0.28, 5.85)
	for _, side := range []float64{-1, 1} {
		b.metal.addBox(side*0.76, 0.38, -0.08, 0.14, 0.34, 5.75)
	}

	// Boxy armored forward cab (+0.90 to +2.88).
	b.hull.addLoftZ([]mhvccSectionZ{
		{z: 0.90, yBot: 0.56, yTop: 2.02, wBot: 1.04, wTop: 0.96},
		{z: 2.30, yBot: 0.56, yTop: 2.02, wBot: 1.04, wTop: 0.96},
		{z: 2.75, yBot: 0.56, yTop: 1.40, wBot: 1.02, wTop: 0.96},
		{z: 2.92, yBot: 0.62, yTop: 1.24, wBot: 0.96, wTop: 0.90},
	})
	// Cab armored windshield, side cab windows, and sun visor brow.
	b.glass.addBoxRotX(0, 1.56, 2.54, 1.72, 0.52, 0.08, 0.48)
	b.hull.addBoxRotX(0, 1.94, 2.52, 1.84, 0.08, 0.28, 0.22)
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(side*1.01, 1.52, 1.72, 0.05, 0.48, 1.02)
		b.trim.addBox(side*1.04, 1.02, 1.72, 0.06, 0.16, 1.30)
		// Heavy side mirror bracket.
		b.metal.addBox(side*1.12, 1.52, 2.28, 0.18, 0.04, 0.04)
		b.trim.addBox(side*1.20, 1.46, 2.26, 0.06, 0.28, 0.12)
	}

	// Front armored bumper, steel bull-bar, and dual rectangular work headlights.
	b.trim.addBox(0, 0.68, 2.98, 2.06, 0.26, 0.22)
	b.metal.addCylinderX(-0.92, 0.92, 0.88, 3.06, 0.04, 10)
	b.metal.addCylinderX(-0.88, 0.88, 0.66, 3.08, 0.04, 10)
	for _, side := range []float64{-1, 1} {
		b.metal.addBox(side*0.62, 0.77, 3.06, 0.06, 0.28, 0.06)
		b.lightWhite.addBox(side*0.74, 0.98, 2.94, 0.28, 0.12, 0.07)
	}

	// Rooftop utility rack with work spotlights and warning beacons.
	b.metal.addBox(0, 2.08, 1.65, 1.72, 0.06, 1.10)
	for _, xOff := range []float64{-0.55, 0.55} {
		b.lightWhite.addBox(xOff, 2.13, 2.18, 0.20, 0.08, 0.08)
	}
	b.lightRed.addBox(-0.78, 2.14, 1.85, 0.12, 0.10, 0.12)
	b.lightBlue.addBox(0.78, 2.14, 1.85, 0.12, 0.10, 0.12)

	// Flatbed cargo deck (-2.95 to +0.85) with anti-slip ribs and cab headache rack.
	b.metal.addBox(0, 0.64, -1.05, 2.14, 0.16, 3.82)
	for k := 0; k < 6; k++ {
		rx := -0.82 + float64(k)*0.328
		b.trim.addBox(rx, 0.73, -1.05, 0.08, 0.03, 3.66)
	}
	// Cab-back headache rack.
	b.metal.addBox(0, 1.38, 0.82, 2.02, 0.08, 0.08)
	b.metal.addBox(0, 1.78, 0.82, 1.96, 0.08, 0.08)
	for _, xOff := range []float64{-0.94, -0.32, 0.32, 0.94} {
		b.metal.addBox(xOff, 1.26, 0.82, 0.07, 1.12, 0.07)
	}

	// Side guardrails along cargo bed & rear tailgate lip.
	for _, side := range []float64{-1, 1} {
		gx := side * 1.04
		b.metal.addBox(gx, 1.12, -1.05, 0.06, 0.06, 3.74)
		b.metal.addBox(gx, 0.90, -1.05, 0.05, 0.05, 3.74)
		for k := 0; k < 5; k++ {
			pz := -2.86 + float64(k)*0.90
			b.metal.addBox(gx, 0.92, pz, 0.06, 0.44, 0.06)
		}
	}
	// Rear bumper, taillights, and twin rear main propulsion thrusters.
	b.trim.addBox(0, 0.56, -2.98, 2.16, 0.24, 0.18)
	for _, side := range []float64{-1, 1} {
		b.lightRed.addBox(side*0.86, 0.62, -3.06, 0.28, 0.10, 0.06)
		b.metal.addFrustumZ(side*0.42, 0.44, -3.12, -2.92, 0.19, 0.23, 14)
		b.repulsor.addFrustumZ(side*0.42, 0.44, -3.10, -2.98, 0.13, 0.15, 12)
	}

	// 4 oversized corner ducted anti-grav thruster housings on heavy outriggers.
	for _, side := range []float64{-1, 1} {
		for _, tz := range []float64{2.05, -2.18} {
			tx := side * 1.12
			// Structural outrigger arm from chassis to nacelle.
			b.trim.addBox(side*0.86, 0.42, tz, 0.46, 0.22, 0.36)
			// Outer armored thruster shroud.
			b.hull.addFrustumY(tx, 0.14, 0.62, tz, 0.42, 0.40, 12)
			// Brushed-steel top intake lip & protective fan slats.
			b.metal.addTorusY(tx, 0.62, tz, 0.38, 0.045, 16, 8)
			for s := -1; s <= 1; s++ {
				b.metal.addBox(tx, 0.60, tz+float64(s)*0.14, 0.64, 0.03, 0.04)
			}
			// Lower nozzle collar & glowing cyan anti-grav repulsor ring.
			b.metal.addFrustumY(tx, 0.04, 0.18, tz, 0.36, 0.40, 16)
			b.trim.addFrustumY(tx, 0.03, 0.08, tz, 0.28, 0.33, 16)
			b.repulsor.addTorusY(tx, 0.04, tz, 0.28, 0.042, 18, 8)
			b.repulsor.addFrustumY(tx, 0.06, 0.12, tz, 0.15, 0.18, 12)
		}
	}

	// Deterministic strapped cargo crates on the flatbed.
	crateCount := 2 + b.rng.Intn(2) // 2 or 3 crates
	if crateCount == 2 {
		// Two large industrial shipping containers.
		b.trim.addBox(0, 1.18, -0.15, 1.56, 0.86, 1.48)
		b.metal.addBox(0, 1.18, -0.15, 1.60, 0.10, 1.52)
		b.hull.addBox(0, 1.12, -1.88, 1.48, 0.74, 1.36)
		b.trim.addBox(0, 1.12, -1.88, 1.52, 0.08, 1.40)
	} else {
		// One large container + two side-by-side supply crates.
		b.trim.addBox(0, 1.16, -0.05, 1.54, 0.82, 1.38)
		b.metal.addBox(0, 1.16, -0.05, 1.58, 0.09, 1.42)
		b.hull.addBox(-0.42, 1.06, -1.72, 0.74, 0.62, 1.24)
		b.hull.addBox(0.42, 1.08, -1.82, 0.74, 0.66, 1.12)
		b.trim.addBox(0, 1.08, -1.78, 1.62, 0.07, 0.10)
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives (valid unit normals, box-projected UVs, indexed tris)
// ---------------------------------------------------------------------------

type mhvccSectionZ struct {
	z    float64
	yBot float64
	yTop float64
	wBot float64
	wTop float64
}

func (s *mhvccSubmesh) addTri(a, b, c math3d.Vec3) {
	e1 := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	e2 := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	cr := mhvccCross3(e1, e2)
	area2 := float64(cr.X*cr.X + cr.Y*cr.Y + cr.Z*cr.Z)
	if area2 < 1e-16 {
		return
	}
	n := mhvccNorm3(cr)
	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, mhvccBoxUV(a, n), mhvccBoxUV(b, n), mhvccBoxUV(c, n))
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mhvccSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	s.addTri(a, b, c)
	s.addTri(a, c, d)
}

func mhvccBoxUV(p, n math3d.Vec3) math3d.Vec2 {
	ax := math.Abs(float64(n.X))
	ay := math.Abs(float64(n.Y))
	az := math.Abs(float64(n.Z))
	switch {
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: p.X * 0.5, Y: p.Z * 0.5}
	case ax >= az:
		return math3d.Vec2{X: p.Z * 0.5, Y: p.Y * 0.5}
	default:
		return math3d.Vec2{X: p.X * 0.5, Y: p.Y * 0.5}
	}
}

func (s *mhvccSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	s.addQuad(p001, p101, p111, p011) // +Z
	s.addQuad(p100, p000, p010, p110) // -Z
	s.addQuad(p101, p100, p110, p111) // +X
	s.addQuad(p000, p001, p011, p010) // -X
	s.addQuad(p011, p111, p110, p010) // +Y
	s.addQuad(p000, p100, p101, p001) // -Y
}

func (s *mhvccSubmesh) addBoxRotX(cx, cy, cz, sx, sy, sz, pitchRad float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		ry := ly*cp - lz*sp
		rz := ly*sp + lz*cp
		return math3d.Vec3{
			X: float32(cx + lx),
			Y: float32(cy + ry),
			Z: float32(cz + rz),
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

func (s *mhvccSubmesh) addBoxRotZ(cx, cy, cz, sx, sy, sz, rollRad float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cr, sr := math.Cos(rollRad), math.Sin(rollRad)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		rx := lx*cr - ly*sr
		ry := lx*sr + ly*cr
		return math3d.Vec3{
			X: float32(cx + rx),
			Y: float32(cy + ry),
			Z: float32(cz + lz),
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

func (s *mhvccSubmesh) addLoftZ(secs []mhvccSectionZ) {
	s.addLoftZOffsetX(0, secs)
}

// addLoftZOffsetX lofts a closed trapezoidal hull along increasing Z stations
// centered at x = ox.
func (s *mhvccSubmesh) addLoftZOffsetX(ox float64, secs []mhvccSectionZ) {
	if len(secs) < 2 {
		return
	}
	ring := func(sec mhvccSectionZ) [4]math3d.Vec3 {
		return [4]math3d.Vec3{
			{X: float32(ox - sec.wBot), Y: float32(sec.yBot), Z: float32(sec.z)}, // 0: bot-left
			{X: float32(ox + sec.wBot), Y: float32(sec.yBot), Z: float32(sec.z)}, // 1: bot-right
			{X: float32(ox + sec.wTop), Y: float32(sec.yTop), Z: float32(sec.z)}, // 2: top-right
			{X: float32(ox - sec.wTop), Y: float32(sec.yTop), Z: float32(sec.z)}, // 3: top-left
		}
	}
	r0 := ring(secs[0])
	// Back cap (-Z outward).
	s.addQuad(r0[1], r0[0], r0[3], r0[2])

	prev := r0
	for i := 1; i < len(secs); i++ {
		cur := ring(secs[i])
		// Bottom (-Y)
		s.addQuad(prev[0], prev[1], cur[1], cur[0])
		// Right (+X)
		s.addQuad(cur[1], prev[1], prev[2], cur[2])
		// Top (+Y)
		s.addQuad(cur[3], cur[2], prev[2], prev[3])
		// Left (-X)
		s.addQuad(prev[0], cur[0], cur[3], prev[3])
		prev = cur
	}
	// Front cap (+Z outward).
	s.addQuad(prev[0], prev[1], prev[2], prev[3])
}

func (s *mhvccSubmesh) addFrustumY(cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	botCenter := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	topCenter := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := math3d.Vec3{X: float32(cx + r0*c0), Y: float32(y0), Z: float32(cz + r0*s0)}
		b1 := math3d.Vec3{X: float32(cx + r0*c1), Y: float32(y0), Z: float32(cz + r0*s1)}
		t0 := math3d.Vec3{X: float32(cx + r1*c0), Y: float32(y1), Z: float32(cz + r1*s0)}
		t1 := math3d.Vec3{X: float32(cx + r1*c1), Y: float32(y1), Z: float32(cz + r1*s1)}

		s.addQuad(b0, t0, t1, b1)
		s.addTri(botCenter, b0, b1)
		s.addTri(topCenter, t1, t0)
	}
}

func (s *mhvccSubmesh) addFrustumZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	cBack := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)}
	cFront := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := math3d.Vec3{X: float32(cx + r0*c0), Y: float32(cy + r0*s0), Z: float32(z0)}
		b1 := math3d.Vec3{X: float32(cx + r0*c1), Y: float32(cy + r0*s1), Z: float32(z0)}
		f0 := math3d.Vec3{X: float32(cx + r1*c0), Y: float32(cy + r1*s0), Z: float32(z1)}
		f1 := math3d.Vec3{X: float32(cx + r1*c1), Y: float32(cy + r1*s1), Z: float32(z1)}

		s.addQuad(b0, b1, f1, f0)
		s.addTri(cBack, b1, b0)
		s.addTri(cFront, f0, f1)
	}
}

func (s *mhvccSubmesh) addCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	cLeft := math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}
	cRight := math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		l0 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}
		l1 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		r0 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}
		r1 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}

		s.addQuad(l0, l1, r1, r0)
		s.addTri(cLeft, l0, l1)
		s.addTri(cRight, r1, r0)
	}
}

func (s *mhvccSubmesh) addTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	s.addTorus(cx, cy, cz, majorR, minorR, majorSegs, minorSegs, false)
}

func (s *mhvccSubmesh) addTorusZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	s.addTorus(cx, cy, cz, majorR, minorR, majorSegs, minorSegs, true)
}

func (s *mhvccSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, xyPlane bool) {
	pt := func(i, j int) math3d.Vec3 {
		u := float64(i%majorSegs) * 2 * math.Pi / float64(majorSegs)
		v := float64(j%minorSegs) * 2 * math.Pi / float64(minorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		rr := majorR + minorR*cv
		if xyPlane {
			return math3d.Vec3{
				X: float32(cx + rr*cu),
				Y: float32(cy + rr*su),
				Z: float32(cz + minorR*sv),
			}
		}
		return math3d.Vec3{
			X: float32(cx + rr*cu),
			Y: float32(cy + minorR*sv),
			Z: float32(cz + rr*su),
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := pt(i, j)
			b := pt(i+1, j)
			c := pt(i+1, j+1)
			d := pt(i, j+1)
			s.addQuad(a, b, c, d)
		}
	}
}

func mhvccCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mhvccNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mhvccRound6(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mhvccCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mhvccRound6(v[i])
	}
	return v
}

func mhvccWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhovercar-*.tmp")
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
