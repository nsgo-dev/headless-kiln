package meshbo

import (
	"errors"
	"flag"
	"fmt"
	"math"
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

const (
	mbkbdDefaultStyle  = "press"
	mbkbdDefaultWidth  = 1.25
	mbkbdDefaultDepth  = 0.72
	mbkbdDefaultHeight = 0.84
	mbkbdDefaultBooks  = 5
	mbkbdDefaultPress  = 0.65
	mbkbdDefaultSeed   = int64(1)

	mbkbdMinWidth  = 0.45
	mbkbdMaxWidth  = 4.00
	mbkbdMinDepth  = 0.35
	mbkbdMaxDepth  = 2.50
	mbkbdMinHeight = 0.35
	mbkbdMaxHeight = 2.00
	mbkbdMinBooks  = 1
	mbkbdMaxBooks  = 24
	mbkbdMinPress  = 0.0
	mbkbdMaxPress  = 1.0
)

var MeshbookbinderyCommand = &clikit.Command{
	Name:    "meshbookbindery",
	Summary: "Generate procedural artisan bookbinding standing press, sewing frame, guillotine cutter, and leather-bound folio GLBs (press, sewing, workshop)",
	Define:  mbkbdDefine,
}

type mbkbdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Books  int
	Press  float64
	Seed   int64
}

type mbkbdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Books     int        `json:"books"`
	Press     float64    `json:"press"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbkbdResult struct {
	clikit.Result
	mbkbdReport
}

func mbkbdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		books   int
		press   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbkbdDefaultStyle, "bookbindery `style`: press, sewing, or workshop")
	fs.Float64Var(&width, "width", mbkbdDefaultWidth, "workbench `width` in meters (0.45..4.0)")
	fs.Float64Var(&depth, "depth", mbkbdDefaultDepth, "workbench `depth` in meters (0.35..2.5)")
	fs.Float64Var(&height, "height", mbkbdDefaultHeight, "workbench tabletop `height` in meters (0.35..2.0)")
	fs.IntVar(&books, "books", mbkbdDefaultBooks, "number of stacked/clamped `books` or parchment signatures (1..24)")
	fs.Float64Var(&press, "press", mbkbdDefaultPress, "screw/platen compression `amount` (0.0 open .. 1.0 compressed)")
	fs.Int64Var(&seed, "seed", mbkbdDefaultSeed, "deterministic PRNG `seed` for folio stacking and tool micro-variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bookbindery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bookbindery needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbkbdValidStyle(style) {
			return clikit.Usagef("-style must be press, sewing, or workshop, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mbkbdMinWidth || width > mbkbdMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %v", mbkbdMinWidth, mbkbdMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbkbdMinDepth || depth > mbkbdMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %v", mbkbdMinDepth, mbkbdMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mbkbdMinHeight || height > mbkbdMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", mbkbdMinHeight, mbkbdMaxHeight, height)
		}
		if books < mbkbdMinBooks || books > mbkbdMaxBooks {
			return clikit.Usagef("-books must be in [%d, %d], got %d", mbkbdMinBooks, mbkbdMaxBooks, books)
		}
		if math.IsNaN(press) || math.IsInf(press, 0) || press < mbkbdMinPress || press > mbkbdMaxPress {
			return clikit.Usagef("-press must be in [%.2f, %.2f], got %v", mbkbdMinPress, mbkbdMaxPress, press)
		}

		opts := mbkbdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Books:  books,
			Press:  press,
			Seed:   seed,
		}

		rep, err := mbkbdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbkbdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbookbindery"},
			mbkbdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, books=%d, press=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Books, rep.Press, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbkbdValidStyle(style string) bool {
	switch style {
	case "press", "sewing", "workshop":
		return true
	default:
		return false
	}
}

// ============================================================================
// Deterministic PRNG & math helpers
// ============================================================================

type mbkbdRNG struct {
	state uint64
}

func mbkbdNewRNG(seed int64) *mbkbdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbkbdRNG{state: s}
}

func (r *mbkbdRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbkbdRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbkbdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func mbkbdSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mbkbdRGBA(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mbkbdSRGBToLinear(r),
		Y: mbkbdSRGBToLinear(g),
		Z: mbkbdSRGBToLinear(b),
		W: float32(a),
	}
}

func mbkbdCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mbkbdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbkbdCleanFloat(v[0]), mbkbdCleanFloat(v[1]), mbkbdCleanFloat(v[2])}
}

func mbkbdClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ============================================================================
// Procedural mesh builder & material slots
// ============================================================================

type mbkbdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbkbdBuilder struct {
	oak             mbkbdSubmesh
	oakDark         mbkbdSubmesh
	castIron        mbkbdSubmesh
	steel           mbkbdSubmesh
	goldBrass       mbkbdSubmesh
	parchment       mbkbdSubmesh
	linenCord       mbkbdSubmesh
	leatherBurgundy mbkbdSubmesh
	leatherEmerald  mbkbdSubmesh
	leatherNavy     mbkbdSubmesh
	glue            mbkbdSubmesh
	rng             *mbkbdRNG
}

func (b *mbkbdBuilder) leatherByIndex(idx int) *mbkbdSubmesh {
	switch ((idx % 3) + 3) % 3 {
	case 0:
		return &b.leatherBurgundy
	case 1:
		return &b.leatherEmerald
	default:
		return &b.leatherNavy
	}
}

type mbkbdMatSlot struct {
	name string
	mesh *mbkbdSubmesh
	mat  scenemodel.Material
}

func mbkbdBuildScene(opts mbkbdOptions) (*scenemodel.Built, mbkbdReport, error) {
	if !mbkbdValidStyle(opts.Style) {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: unsupported style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mbkbdMinWidth || opts.Width > mbkbdMaxWidth {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mbkbdMinDepth || opts.Depth > mbkbdMaxDepth {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mbkbdMinHeight || opts.Height > mbkbdMaxHeight {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: invalid height %v", opts.Height)
	}
	if opts.Books < mbkbdMinBooks || opts.Books > mbkbdMaxBooks {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: invalid books %d", opts.Books)
	}
	if math.IsNaN(opts.Press) || math.IsInf(opts.Press, 0) || opts.Press < mbkbdMinPress || opts.Press > mbkbdMaxPress {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: invalid press %v", opts.Press)
	}

	b := &mbkbdBuilder{
		rng: mbkbdNewRNG(opts.Seed),
	}

	switch opts.Style {
	case "press":
		mbkbdBuildPressStyle(b, opts)
	case "sewing":
		mbkbdBuildSewingStyle(b, opts)
	case "workshop":
		mbkbdBuildWorkshopStyle(b, opts)
	}

	allMeshes := []*mbkbdSubmesh{
		&b.oak, &b.oakDark, &b.castIron, &b.steel, &b.goldBrass,
		&b.parchment, &b.linenCord, &b.leatherBurgundy, &b.leatherEmerald,
		&b.leatherNavy, &b.glue,
	}

	// Ground strictly at y = 0.
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mbkbdReport{}, errors.New("gen mesh bookbindery: builder produced empty geometry")
	}
	shiftY := float32(minY)
	for _, sm := range allMeshes {
		for i := range sm.positions {
			sm.positions[i].Y -= shiftY
		}
	}

	slots := []mbkbdMatSlot{
		{
			name: "oak",
			mesh: &b.oak,
			mat: scenemodel.Material{
				Name:      "oak",
				BaseColor: mbkbdRGBA(0.60, 0.42, 0.24, 1.0),
				Metallic:  0.0,
				Roughness: 0.56,
			},
		},
		{
			name: "oak_dark",
			mesh: &b.oakDark,
			mat: scenemodel.Material{
				Name:      "oak_dark",
				BaseColor: mbkbdRGBA(0.36, 0.23, 0.13, 1.0),
				Metallic:  0.0,
				Roughness: 0.62,
			},
		},
		{
			name: "cast_iron",
			mesh: &b.castIron,
			mat: scenemodel.Material{
				Name:               "cast_iron",
				BaseColor:          mbkbdRGBA(0.11, 0.12, 0.13, 1.0),
				Metallic:           0.78,
				Roughness:          0.36,
				Clearcoat:          0.35,
				ClearcoatRoughness: 0.25,
			},
		},
		{
			name: "steel",
			mesh: &b.steel,
			mat: scenemodel.Material{
				Name:      "steel",
				BaseColor: mbkbdRGBA(0.78, 0.80, 0.83, 1.0),
				Metallic:  0.92,
				Roughness: 0.22,
			},
		},
		{
			name: "gold_brass",
			mesh: &b.goldBrass,
			mat: scenemodel.Material{
				Name:      "gold_brass",
				BaseColor: mbkbdRGBA(0.84, 0.66, 0.25, 1.0),
				Metallic:  0.88,
				Roughness: 0.24,
			},
		},
		{
			name: "parchment",
			mesh: &b.parchment,
			mat: scenemodel.Material{
				Name:      "parchment",
				BaseColor: mbkbdRGBA(0.92, 0.87, 0.75, 1.0),
				Metallic:  0.0,
				Roughness: 0.80,
			},
		},
		{
			name: "linen_cord",
			mesh: &b.linenCord,
			mat: scenemodel.Material{
				Name:      "linen_cord",
				BaseColor: mbkbdRGBA(0.80, 0.74, 0.60, 1.0),
				Metallic:  0.0,
				Roughness: 0.88,
			},
		},
		{
			name: "leather_burgundy",
			mesh: &b.leatherBurgundy,
			mat: scenemodel.Material{
				Name:               "leather_burgundy",
				BaseColor:          mbkbdRGBA(0.42, 0.10, 0.12, 1.0),
				Metallic:           0.02,
				Roughness:          0.44,
				Clearcoat:          0.18,
				ClearcoatRoughness: 0.32,
			},
		},
		{
			name: "leather_emerald",
			mesh: &b.leatherEmerald,
			mat: scenemodel.Material{
				Name:               "leather_emerald",
				BaseColor:          mbkbdRGBA(0.10, 0.30, 0.20, 1.0),
				Metallic:           0.02,
				Roughness:          0.44,
				Clearcoat:          0.18,
				ClearcoatRoughness: 0.32,
			},
		},
		{
			name: "leather_navy",
			mesh: &b.leatherNavy,
			mat: scenemodel.Material{
				Name:               "leather_navy",
				BaseColor:          mbkbdRGBA(0.11, 0.17, 0.34, 1.0),
				Metallic:           0.02,
				Roughness:          0.44,
				Clearcoat:          0.18,
				ClearcoatRoughness: 0.32,
			},
		},
		{
			name: "glue",
			mesh: &b.glue,
			mat: scenemodel.Material{
				Name:               "glue",
				BaseColor:          mbkbdRGBA(0.76, 0.48, 0.14, 1.0),
				Metallic:           0.0,
				Roughness:          0.16,
				Clearcoat:          0.70,
				ClearcoatRoughness: 0.12,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	usedMats := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		usedMats = append(usedMats, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bookbindery")
	if err := root.AddChild(node); err != nil {
		return nil, mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bookbindery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bookbindery",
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

	rep := mbkbdReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Books:     opts.Books,
		Press:     opts.Press,
		Seed:      opts.Seed,
		Materials: usedMats,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbkbdCleanVec3(bMin),
		BoundsMax: mbkbdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbkbdWriteGLB(outPath string, opts mbkbdOptions) (mbkbdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbkbdReport{}, errors.New("gen mesh bookbindery: output path is required")
	}

	built, rep, err := mbkbdBuildScene(opts)
	if err != nil {
		return mbkbdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: mkdir: %w", err)
	}
	if err := mbkbdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbkbdReport{}, fmt.Errorf("gen mesh bookbindery: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbkbdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mbkbd-*.tmp")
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

// ============================================================================
// Style 1: Victorian Cast-Iron Standing Nipping Press on Heavy Oak Workbench
// ============================================================================

func mbkbdBuildPressStyle(b *mbkbdBuilder, opts mbkbdOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	shelfY := mbkbdAddWorkbench(b, w, d, h, 1, false)

	// Standing nipping press placed on the left-center of the workbench.
	pressScale := mbkbdClamp(math.Min(w/1.15, d/0.68), 0.55, 1.35)
	pressX := -w * 0.18
	pressZ := -d * 0.04
	clampedCount := opts.Books / 2
	if clampedCount < 1 {
		clampedCount = 1
	}
	if clampedCount > 4 {
		clampedCount = 4
	}
	mbkbdAddNippingPress(b, pressX, h, pressZ, pressScale, clampedCount, opts.Press)

	// Stacked finished tomes on the right side of the bench.
	remainBooks := opts.Books - clampedCount
	if remainBooks < 1 {
		remainBooks = 1
	}
	topStack := remainBooks
	shelfStack := 0
	if topStack > 6 {
		shelfStack = topStack - 6
		topStack = 6
	}
	mbkbdAddBookStack(b, w*0.26, h, -d*0.06, topStack, 0.24*pressScale, 0.175*pressScale, 0.032*pressScale, 0)

	if shelfStack > 0 {
		mbkbdAddBookStack(b, w*0.16, shelfY, 0.0, shelfStack, 0.26*pressScale, 0.19*pressScale, 0.034*pressScale, 2)
	}

	// Upright leaning display folio next to the stack.
	mbkbdAddBookRotated(b, w*0.38, h+0.11*pressScale, d*0.14, 0.16*pressScale, 0.22*pressScale, 0.032*pressScale, 0.22, 0.18, 1)

	// Brass glue pot with amber glue and brush near front-right.
	mbkbdAddGluePot(b, w*0.12, h, d*0.24, 0.85*pressScale)

	// Bone folder and steel awl resting near front-center.
	mbkbdAddBoneFolder(b, -w*0.02, h, d*0.28, 0.16*pressScale, 0.15+b.rng.rangeF(-0.08, 0.08))
	mbkbdAddAwl(b, -w*0.22, h, d*0.30, 0.14*pressScale, -0.32+b.rng.rangeF(-0.08, 0.08))
}

// ============================================================================
// Style 2: Medieval/Monastic Oak Bookbinder's Sewing Frame
// ============================================================================

func mbkbdBuildSewingStyle(b *mbkbdBuilder, opts mbkbdOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	shelfY := mbkbdAddTrestleTable(b, w, d, h)

	frameScale := mbkbdClamp(math.Min(w/1.18, d/0.68), 0.55, 1.35)
	frameX := -w * 0.10
	frameZ := -d * 0.03

	// Sewing frame with twin wooden threaded posts, cross-bar, taut linen cords, and stacked parchment signatures.
	sigCount := opts.Books
	if sigCount > 14 {
		sigCount = 14
	}
	mbkbdAddSewingFrame(b, frameX, h, frameZ, frameScale, sigCount, opts.Press)

	// Pair of leather cover boards waiting beside the sewing frame.
	boardW := 0.22 * frameScale
	boardD := 0.16 * frameScale
	boardH := 0.011 * frameScale
	mbkbdAddLeatherCoverBoard(b, w*0.29, h, -d*0.08, boardW, boardH, boardD, 0.06, 0)
	mbkbdAddLeatherCoverBoard(b, w*0.30, h+boardH*1.05, -d*0.06, boardW, boardH, boardD, -0.11, 1)

	// Linen thread spools, bone folder, and brass bodkin.
	mbkbdAddThreadSpool(b, w*0.24, h, d*0.18, 0.024*frameScale, 0.056*frameScale)
	mbkbdAddThreadSpool(b, w*0.31, h, d*0.22, 0.022*frameScale, 0.052*frameScale)
	mbkbdAddBoneFolder(b, w*0.14, h, d*0.27, 0.16*frameScale, -0.18+b.rng.rangeF(-0.06, 0.06))
	mbkbdAddAwl(b, -w*0.34, h, d*0.24, 0.15*frameScale, 0.42+b.rng.rangeF(-0.06, 0.06))

	// Finished leather volumes on the lower trestle shelf.
	shelfBooks := opts.Books / 2
	if shelfBooks < 2 {
		shelfBooks = 2
	}
	if shelfBooks > 6 {
		shelfBooks = 6
	}
	mbkbdAddBookStack(b, -w*0.18, shelfY, 0.0, shelfBooks, 0.25*frameScale, 0.18*frameScale, 0.032*frameScale, 2)
	mbkbdAddBookStack(b, w*0.18, shelfY, 0.02, (shelfBooks+1)/2, 0.23*frameScale, 0.17*frameScale, 0.030*frameScale, 0)
}

// ============================================================================
// Style 3: Full Artisan Bindery Workshop Desk
// ============================================================================

func mbkbdBuildWorkshopStyle(b *mbkbdBuilder, opts mbkbdOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	shelfY := mbkbdAddWorkbench(b, w, d, h, 2, true)

	uScale := mbkbdClamp(math.Min(w/1.30, d/0.72), 0.55, 1.35)

	// Left side: compact tabletop cast-iron nipping press.
	clamped := 2
	if opts.Books == 1 {
		clamped = 1
	} else if opts.Books >= 8 {
		clamped = 3
	}
	mbkbdAddNippingPress(b, -w*0.29, h, -d*0.02, 0.80*uScale, clamped, opts.Press)

	// Right side: cast-iron & oak board shear guillotine paper cutter.
	mbkbdAddBoardShear(b, w*0.25, h, -d*0.02, 0.90*uScale, opts.Press)

	// Center-back: stacked gilded leather volumes.
	centerBooks := opts.Books - clamped
	if centerBooks < 1 {
		centerBooks = 1
	}
	deskBooks := centerBooks
	shelfBooks := 0
	if deskBooks > 5 {
		shelfBooks = deskBooks - 5
		deskBooks = 5
	}
	mbkbdAddBookStack(b, -w*0.02, h, -d*0.16, deskBooks, 0.22*uScale, 0.165*uScale, 0.030*uScale, 1)

	if shelfBooks > 0 {
		mbkbdAddBookStack(b, -w*0.20, shelfY, 0.0, shelfBooks, 0.25*uScale, 0.185*uScale, 0.033*uScale, 0)
	}
	// Extra leather reference volumes on lower shelf right.
	mbkbdAddBookStack(b, w*0.22, shelfY, 0.0, 3, 0.24*uScale, 0.18*uScale, 0.032*uScale, 2)

	// Center-front tools: brass glue pot, 3-spool wooden rack, bone folder, and shears.
	mbkbdAddGluePot(b, -w*0.06, h, d*0.18, 0.78*uScale)
	mbkbdAddSpoolRack(b, w*0.06, h, -d*0.30, 0.88*uScale)
	mbkbdAddBoneFolder(b, w*0.06, h, d*0.24, 0.15*uScale, 0.12+b.rng.rangeF(-0.08, 0.08))
	mbkbdAddAwl(b, -w*0.16, h, d*0.28, 0.14*uScale, -0.25+b.rng.rangeF(-0.08, 0.08))
}

// ============================================================================
// Reusable Bindery Sub-Assemblies
// ============================================================================

// mbkbdAddWorkbench builds a heavy oak bindery workbench with legs, lower shelf,
// optional drawers, and optional raised back tool ledge. Returns the top Y of the lower shelf.
func mbkbdAddWorkbench(b *mbkbdBuilder, w, d, h float64, drawers int, backRail bool) float64 {
	topThick := mbkbdClamp(h*0.075, 0.04, 0.085)
	legW := mbkbdClamp(math.Min(w, d)*0.085, 0.045, 0.085)
	apronH := mbkbdClamp(h*0.12, 0.06, 0.13)
	insetX := w*0.5 - legW*0.85
	insetZ := d*0.5 - legW*0.85

	// Thick butcher-block oak tabletop.
	mbkbdAddBox(&b.oak, 0, h-topThick*0.5, 0, w, topThick, d)
	// Dark oak edge banding trim strips along front and back.
	trimH := topThick * 0.28
	mbkbdAddBox(&b.oakDark, 0, h-topThick+trimH*0.5, d*0.5+0.004, w+0.008, trimH, 0.008)
	mbkbdAddBox(&b.oakDark, 0, h-topThick+trimH*0.5, -d*0.5-0.004, w+0.008, trimH, 0.008)

	// Optional back tool ledge rail.
	if backRail {
		railH := mbkbdClamp(h*0.10, 0.05, 0.11)
		mbkbdAddBox(&b.oakDark, 0, h+railH*0.5, -d*0.5+0.015, w, railH, 0.03)
		mbkbdAddBox(&b.oak, 0, h+railH+0.01, -d*0.5+0.025, w, 0.02, 0.05)
	}

	// Four heavy oak legs resting at y = 0.
	legH := h - topThick
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * insetX
			lz := sz * insetZ
			mbkbdAddBox(&b.oakDark, lx, legH*0.5, lz, legW, legH, legW)
			// Cast-iron foot ferrule at bottom of each leg.
			mbkbdAddBox(&b.castIron, lx, 0.012, lz, legW+0.008, 0.024, legW+0.008)
		}
	}

	// Apron frame beneath tabletop.
	apronY := h - topThick - apronH*0.5
	mbkbdAddBox(&b.oakDark, 0, apronY, -insetZ, insetX*2-legW, apronH, legW*0.55)
	mbkbdAddBox(&b.oakDark, -insetX, apronY, 0, legW*0.55, apronH, insetZ*2-legW)
	mbkbdAddBox(&b.oakDark, insetX, apronY, 0, legW*0.55, apronH, insetZ*2-legW)
	mbkbdAddBox(&b.oakDark, 0, apronY, insetZ, insetX*2-legW, apronH, legW*0.55)

	// Front drawers with brass cup pulls.
	if drawers > 0 {
		span := insetX*2 - legW*1.3
		dw := (span - float64(drawers-1)*0.025) / float64(drawers)
		dh := apronH * 0.78
		for i := 0; i < drawers; i++ {
			cx := -span*0.5 + dw*0.5 + float64(i)*(dw+0.025)
			fz := insetZ + legW*0.28 + 0.010
			mbkbdAddBox(&b.oak, cx, apronY, fz, dw, dh, 0.02)
			// Brass pull handle.
			mbkbdAddBox(&b.goldBrass, cx, apronY, fz+0.016, mbkbdClamp(dw*0.26, 0.05, 0.11), 0.014, 0.012)
			mbkbdAddCylinderAxis(&b.goldBrass,
				math3d.Vec3{X: float32(cx - 0.025), Y: float32(apronY), Z: float32(fz + 0.010)},
				math3d.Vec3{X: float32(cx - 0.025), Y: float32(apronY), Z: float32(fz + 0.022)},
				0.005, 0.005, 8, true, true)
			mbkbdAddCylinderAxis(&b.goldBrass,
				math3d.Vec3{X: float32(cx + 0.025), Y: float32(apronY), Z: float32(fz + 0.010)},
				math3d.Vec3{X: float32(cx + 0.025), Y: float32(apronY), Z: float32(fz + 0.022)},
				0.005, 0.005, 8, true, true)
		}
	}

	// Lower stretchers and oak storage shelf.
	shelfBaseY := h * 0.22
	stretcherH := legW * 0.65
	mbkbdAddBox(&b.oakDark, -insetX, shelfBaseY, 0, legW*0.65, stretcherH, insetZ*2-legW)
	mbkbdAddBox(&b.oakDark, insetX, shelfBaseY, 0, legW*0.65, stretcherH, insetZ*2-legW)
	mbkbdAddBox(&b.oakDark, 0, shelfBaseY, -insetZ, insetX*2-legW, stretcherH, legW*0.65)
	mbkbdAddBox(&b.oakDark, 0, shelfBaseY, insetZ, insetX*2-legW, stretcherH, legW*0.65)

	shelfThick := 0.024
	shelfTopY := shelfBaseY + stretcherH*0.5 + shelfThick
	mbkbdAddBox(&b.oak, 0, shelfBaseY+stretcherH*0.5+shelfThick*0.5, 0, insetX*2-legW*0.2, shelfThick, insetZ*2-legW*0.2)
	return shelfTopY
}

// mbkbdAddTrestleTable builds a traditional monastic oak trestle table for the sewing frame.
func mbkbdAddTrestleTable(b *mbkbdBuilder, w, d, h float64) float64 {
	topThick := mbkbdClamp(h*0.072, 0.038, 0.08)
	legX := w * 0.36
	trestleThick := mbkbdClamp(w*0.055, 0.045, 0.085)

	// Thick plank oak tabletop, its ends inside the cleats.
	mbkbdAddBox(&b.oak, 0, h-topThick*0.5, 0, w-0.004, topThick, d)
	// Breadboard end cleats.
	mbkbdAddBox(&b.oakDark, -w*0.5+0.03, h-topThick*0.5, 0, 0.06, topThick+0.004, d+0.006)
	mbkbdAddBox(&b.oakDark, w*0.5-0.03, h-topThick*0.5, 0, 0.06, topThick+0.004, d+0.006)

	// Twin trestle end frames.
	footH := 0.055
	footD := d * 0.86
	colH := h - topThick - footH
	for _, sx := range []float64{-1, 1} {
		tx := sx * legX
		// Splayed floor sled foot.
		mbkbdAddBox(&b.oakDark, tx, footH*0.5, 0, trestleThick*1.35, footH, footD)
		// Twin vertical trestle posts per end.
		mbkbdAddBox(&b.oakDark, tx, footH+colH*0.5, -d*0.22, trestleThick, colH, trestleThick*1.1)
		mbkbdAddBox(&b.oakDark, tx, footH+colH*0.5, d*0.22, trestleThick, colH, trestleThick*1.1)
		// Upper bearer under tabletop.
		mbkbdAddBox(&b.oakDark, tx, h-topThick-0.03, 0, trestleThick*1.25, 0.06, footD*0.92)
	}

	// Central pegged stretcher beam + lower storage plank.
	shelfY := h * 0.24
	mbkbdAddBox(&b.oakDark, 0, shelfY-0.03, 0, legX*2+trestleThick*2.6, 0.06, trestleThick*0.95)
	// Wedged tenon pegs outside each trestle.
	for _, sx := range []float64{-1, 1} {
		px := sx * (legX + trestleThick*1.0)
		mbkbdAddBox(&b.oak, px, shelfY-0.02, 0, 0.018, 0.11, 0.022)
	}
	// Lower oak plank shelf.
	plankThick := 0.024
	mbkbdAddBox(&b.oak, 0, shelfY+plankThick*0.5, 0, legX*2-trestleThick*1.1, plankThick, d*0.52)
	return shelfY + plankThick
}

// mbkbdAddNippingPress builds a Victorian black-enameled cast-iron standing nipping press
// with gold pinstripes, central steel acme screw, spoked handwheel, movable platen driven by pressAmt,
// and clamped leather-bound folios.
func mbkbdAddNippingPress(b *mbkbdBuilder, cx, yBase, cz, sc float64, clampedBooks int, pressAmt float64) {
	bedW := 0.40 * sc
	bedD := 0.30 * sc
	bedH := 0.042 * sc

	// Heavy cast-iron flanged base bed.
	mbkbdAddBox(&b.castIron, cx, yBase+bedH*0.5, cz, bedW, bedH, bedD)
	// Four corner bolt lugs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := cx + sx*(bedW*0.5+0.012*sc)
			lz := cz + sz*(bedD*0.42)
			mbkbdAddCylinderY(&b.castIron, lx, lz, yBase, yBase+bedH*0.55, 0.018*sc, 0.016*sc, 10, true, true)
			mbkbdAddCylinderY(&b.goldBrass, lx, lz, yBase+bedH*0.55, yBase+bedH*0.75, 0.009*sc, 0.009*sc, 8, true, true)
		}
	}
	// Gold pinstripe accent around base bed.
	mbkbdAddBox(&b.goldBrass, cx, yBase+bedH*0.55, cz+bedD*0.5+0.0015*sc, bedW*0.92, 0.006*sc, 0.003*sc)
	mbkbdAddBox(&b.goldBrass, cx, yBase+bedH*0.55, cz-bedD*0.5-0.0015*sc, bedW*0.92, 0.006*sc, 0.003*sc)

	// Press arch height and uprights.
	archH := 0.42 * sc
	yokeY := yBase + bedH + archH
	pillarX := bedW * 0.44

	// Twin cast-iron side uprights curving into the central yoke arch.
	for _, sx := range []float64{-1, 1} {
		px := cx + sx*pillarX
		// Vertical base column.
		mbkbdAddBox(&b.castIron, px, yBase+bedH+archH*0.36, cz, 0.044*sc, archH*0.72, 0.056*sc)
		// Flanged rib along outer edge.
		mbkbdAddBox(&b.castIron, px+sx*0.018*sc, yBase+bedH+archH*0.36, cz, 0.014*sc, archH*0.66, 0.032*sc)
		// Gold pinstripe vertical line on front face of upright.
		mbkbdAddBox(&b.goldBrass, px, yBase+bedH+archH*0.36, cz+0.029*sc, 0.006*sc, archH*0.58, 0.003*sc)

		// Curved upper arch shoulder segments joining upright to central yoke boss.
		steps := 5
		for i := 0; i < steps; i++ {
			t0 := float64(i) / float64(steps)
			t1 := float64(i+1) / float64(steps)
			ang0 := t0 * math.Pi * 0.5
			ang1 := t1 * math.Pi * 0.5
			p0 := math3d.Vec3{
				X: float32(cx + sx*pillarX*math.Cos(ang0)),
				Y: float32(yBase + bedH + archH*0.68 + archH*0.32*math.Sin(ang0)),
				Z: float32(cz),
			}
			p1 := math3d.Vec3{
				X: float32(cx + sx*pillarX*math.Cos(ang1)),
				Y: float32(yBase + bedH + archH*0.68 + archH*0.32*math.Sin(ang1)),
				Z: float32(cz),
			}
			mbkbdAddCylinderAxis(&b.castIron, p0, p1, 0.026*sc, 0.025*sc, 10, true, true)
		}
	}

	// Central cast-iron yoke boss & brass maker's medallion.
	mbkbdAddCylinderY(&b.castIron, cx, cz, yokeY-0.048*sc, yokeY+0.042*sc, 0.048*sc, 0.044*sc, 16, true, true)
	mbkbdAddCylinderY(&b.goldBrass, cx, cz, yokeY+0.042*sc, yokeY+0.054*sc, 0.038*sc, 0.034*sc, 16, true, true)
	// Front medallion plate on yoke.
	mbkbdAddCylinderAxis(&b.goldBrass,
		math3d.Vec3{X: float32(cx), Y: float32(yokeY - 0.005*sc), Z: float32(cz + 0.043*sc)},
		math3d.Vec3{X: float32(cx), Y: float32(yokeY - 0.005*sc), Z: float32(cz + 0.050*sc)},
		0.022*sc, 0.020*sc, 14, true, true)

	// Clamped folio stack resting on an oak pressing board on the cast-iron bed.
	boardThick := 0.014 * sc
	mbkbdAddBox(&b.oak, cx, yBase+bedH+boardThick*0.5, cz, bedW*0.78, boardThick, bedD*0.84)

	bookThick := 0.030 * sc
	stackBaseY := yBase + bedH + boardThick
	for i := 0; i < clampedBooks; i++ {
		by := stackBaseY + float64(i)*bookThick
		yaw := b.rng.rangeF(-0.025, 0.025)
		mbkbdAddBook(&b.oak, b, cx, by, cz, 0.23*sc, bookThick*0.96, 0.175*sc, yaw, i)
	}
	stackTopY := stackBaseY + float64(clampedBooks)*bookThick
	// Upper oak pressing board on top of the folios.
	mbkbdAddBox(&b.oak, cx, stackTopY+boardThick*0.5, cz, bedW*0.78, boardThick, bedD*0.84)
	clampedTopY := stackTopY + boardThick

	// Movable cast-iron upper platen: pressAmt=1.0 rests directly on clampedTopY; pressAmt=0.0 lifts up near yoke.
	platenH := 0.026 * sc
	maxOpenY := yokeY - 0.075*sc - platenH
	if maxOpenY < clampedTopY+0.02*sc {
		maxOpenY = clampedTopY + 0.02*sc
	}
	platenY := maxOpenY - pressAmt*(maxOpenY-clampedTopY)
	platenW := bedW * 0.78
	platenD := bedD * 0.84

	mbkbdAddBox(&b.castIron, cx, platenY+platenH*0.5, cz, platenW, platenH, platenD)
	// Diagonal reinforcing ribs on top of platen.
	mbkbdAddBox(&b.castIron, cx, platenY+platenH+0.010*sc, cz, platenW*0.88, 0.020*sc, 0.022*sc)
	mbkbdAddBox(&b.castIron, cx, platenY+platenH+0.010*sc, cz, 0.022*sc, 0.020*sc, platenD*0.82)
	// Guide collars hugging the side uprights.
	for _, sx := range []float64{-1, 1} {
		mbkbdAddBox(&b.castIron, cx+sx*pillarX, platenY+platenH*0.5, cz, 0.056*sc, platenH*1.3, 0.072*sc)
	}
	// Brass swivel collar where screw meets platen.
	mbkbdAddCylinderY(&b.goldBrass, cx, cz, platenY+platenH, platenY+platenH+0.028*sc, 0.028*sc, 0.024*sc, 14, true, true)

	// Central vertical steel acme screw rising from platen through yoke to handwheel.
	screwR := 0.017 * sc
	screwLen := 0.44 * sc
	screwBotY := platenY + platenH + 0.020*sc
	screwTopY := screwBotY + screwLen
	if screwTopY < yokeY+0.12*sc {
		screwTopY = yokeY + 0.12*sc
	}
	mbkbdAddCylinderY(&b.steel, cx, cz, screwBotY, screwTopY, screwR, screwR, 14, true, true)
	// Machined thread rings along the steel screw.
	threadPitch := 0.016 * sc
	for ty := screwBotY + threadPitch; ty < screwTopY-0.02*sc; ty += threadPitch {
		mbkbdAddTorus(&b.steel, cx, ty, cz, screwR*1.05, 0.0032*sc, 14, 6, 1)
	}

	// Spoked Victorian cast-iron handwheel at top of screw.
	wheelY := screwTopY - 0.018*sc
	wheelR := 0.175 * sc
	// Outer wheel rim.
	mbkbdAddTorus(&b.castIron, cx, wheelY, cz, wheelR, 0.014*sc, 24, 10, 1)
	// Gold pinstripe ring on top of wheel rim.
	mbkbdAddTorus(&b.goldBrass, cx, wheelY+0.012*sc, cz, wheelR, 0.003*sc, 24, 6, 1)
	// Central hub + brass finial nut.
	mbkbdAddCylinderY(&b.castIron, cx, cz, wheelY-0.022*sc, wheelY+0.022*sc, 0.032*sc, 0.028*sc, 14, true, true)
	mbkbdAddSphere(&b.goldBrass, cx, wheelY+0.032*sc, cz, 0.018*sc, 0.016*sc, 0.018*sc, 8, 12)
	// 6 spokes.
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		p0 := math3d.Vec3{X: float32(cx + 0.024*sc*math.Cos(ang)), Y: float32(wheelY), Z: float32(cz + 0.024*sc*math.Sin(ang))}
		p1 := math3d.Vec3{X: float32(cx + wheelR*0.95*math.Cos(ang)), Y: float32(wheelY), Z: float32(cz + wheelR*0.95*math.Sin(ang))}
		mbkbdAddCylinderAxis(&b.castIron, p0, p1, 0.009*sc, 0.007*sc, 8, true, true)
	}
	// Upright turned wooden spinning handle on the wheel rim.
	hAng := 0.45
	hx := cx + wheelR*math.Cos(hAng)
	hz := cz + wheelR*math.Sin(hAng)
	mbkbdAddCylinderY(&b.steel, hx, hz, wheelY+0.010*sc, wheelY+0.030*sc, 0.006*sc, 0.006*sc, 8, true, true)
	mbkbdAddLathe(&b.oakDark, hx, wheelY+0.028*sc, hz, [][2]float64{
		{0.009 * sc, 0.000},
		{0.014 * sc, 0.018 * sc},
		{0.016 * sc, 0.048 * sc},
		{0.012 * sc, 0.072 * sc},
		{0.000, 0.080 * sc},
	}, 12)
}

// mbkbdAddSewingFrame builds a traditional monastic oak bookbinder's sewing frame with
// twin wooden threaded posts, adjustable wooden nuts, cross-bar, taut vertical linen cords,
// and stacked parchment signatures.
func mbkbdAddSewingFrame(b *mbkbdBuilder, cx, yBase, cz, sc float64, sigCount int, tensionAmt float64) {
	bedW := 0.54 * sc
	bedD := 0.34 * sc
	footH := 0.028 * sc
	bedH := 0.026 * sc

	// Two cheek feet supporting the sewing bed above the table.
	mbkbdAddBox(&b.oakDark, cx-bedW*0.44, yBase+footH*0.5, cz, 0.055*sc, footH, bedD)
	mbkbdAddBox(&b.oakDark, cx+bedW*0.44, yBase+footH*0.5, cz, 0.055*sc, footH, bedD)

	// Main oak sewing bed (split into main back slab and narrow front lip leaving a cord slot).
	bedY := yBase + footH
	slotZ := cz + bedD*0.30
	backSlabD := bedD * 0.78
	mbkbdAddBox(&b.oak, cx, bedY+bedH*0.5, cz-bedD*0.11, bedW, bedH, backSlabD)
	// Narrow front lip ahead of the cord slot.
	mbkbdAddBox(&b.oak, cx, bedY+bedH*0.5, cz+bedD*0.45, bedW, bedH, bedD*0.10)
	// Side bridge cheeks joining front lip and back slab.
	mbkbdAddBox(&b.oak, cx-bedW*0.45, bedY+bedH*0.5, slotZ, bedW*0.10, bedH, bedD*0.24)
	mbkbdAddBox(&b.oak, cx+bedW*0.45, bedY+bedH*0.5, slotZ, bedW*0.10, bedH, bedD*0.24)

	// Twin tall wooden threaded vertical screw posts rising near the front corners.
	postX := bedW * 0.41
	postH := 0.42 * sc
	postR := 0.017 * sc
	postBaseY := bedY + bedH
	postTopY := postBaseY + postH

	for _, sx := range []float64{-1, 1} {
		px := cx + sx*postX
		mbkbdAddCylinderY(&b.oak, px, slotZ, postBaseY, postTopY, postR, postR, 14, true, true)
		// Wooden screw thread ridges along the upper two-thirds of each post.
		for ty := postBaseY + 0.08*sc; ty < postTopY-0.03*sc; ty += 0.018 * sc {
			mbkbdAddTorus(&b.oakDark, px, ty, slotZ, postR*1.04, 0.0034*sc, 14, 6, 1)
		}
		// Turned acorn finial at top of post.
		mbkbdAddLathe(&b.oakDark, px, postTopY, slotZ, [][2]float64{
			{postR * 1.05, 0.0},
			{postR * 1.25, 0.014 * sc},
			{postR * 0.95, 0.030 * sc},
			{0.0, 0.042 * sc},
		}, 12)
	}

	// Cross-bar height controlled by tensionAmt (0.0 lower, 1.0 higher taut).
	barY := postBaseY + (0.24+0.11*tensionAmt)*sc
	barH := 0.030 * sc
	barD := 0.042 * sc
	mbkbdAddBox(&b.oak, cx, barY+barH*0.5, slotZ, bedW*0.96, barH, barD)

	// Wooden adjusting wing-nuts beneath the cross-bar on each threaded post.
	for _, sx := range []float64{-1, 1} {
		px := cx + sx*postX
		nutY := barY - 0.016*sc
		mbkbdAddCylinderY(&b.oakDark, px, slotZ, nutY-0.014*sc, nutY+0.014*sc, 0.030*sc, 0.030*sc, 12, true, true)
		// Twin wing handles on each wooden nut.
		mbkbdAddCylinderAxis(&b.oakDark,
			math3d.Vec3{X: float32(px - 0.052*sc), Y: float32(nutY), Z: float32(slotZ)},
			math3d.Vec3{X: float32(px + 0.052*sc), Y: float32(nutY), Z: float32(slotZ)},
			0.008*sc, 0.008*sc, 8, true, true)
	}

	// 5 taut vertical linen sewing cords stretched from the bed slot to the cross-bar.
	cordCount := 5
	cordSpan := bedW * 0.56
	cordTopY := barY + barH + 0.004*sc
	cordBotY := bedY + 0.004*sc
	for i := 0; i < cordCount; i++ {
		frac := float64(i)/float64(cordCount-1) - 0.5
		kx := cx + frac*cordSpan
		mbkbdAddCylinderY(&b.linenCord, kx, slotZ, cordBotY, cordTopY, 0.0028*sc, 0.0028*sc, 8, true, true)
		// Small brass/wood toggle loop sitting atop the cross-bar.
		mbkbdAddTorus(&b.linenCord, kx, barY+barH*0.5, slotZ, barD*0.54, 0.0032*sc, 12, 6, 0)
		mbkbdAddCylinderAxis(&b.goldBrass,
			math3d.Vec3{X: float32(kx - 0.012*sc), Y: float32(cordTopY + 0.004*sc), Z: float32(slotZ)},
			math3d.Vec3{X: float32(kx + 0.012*sc), Y: float32(cordTopY + 0.004*sc), Z: float32(slotZ)},
			0.004*sc, 0.004*sc, 8, true, true)
	}

	// Stacked parchment signatures pressed against the vertical cords.
	sigW := cordSpan * 1.12
	sigD := bedD * 0.58
	sigThick := 0.011 * sc
	maxStackH := (barY - postBaseY) - 0.045*sc
	if float64(sigCount)*sigThick > maxStackH && sigCount > 0 {
		sigThick = maxStackH / float64(sigCount)
	}
	sigZ := slotZ - sigD*0.5 - 0.003*sc
	for i := 0; i < sigCount; i++ {
		sy := postBaseY + float64(i)*sigThick
		jitterX := b.rng.rangeF(-0.003*sc, 0.003*sc)
		mbkbdAddBox(&b.parchment, cx+jitterX, sy+sigThick*0.46, sigZ, sigW, sigThick*0.86, sigD)
		// Stitched linen thread line across the front spine edge of each signature.
		mbkbdAddCylinderAxis(&b.linenCord,
			math3d.Vec3{X: float32(cx - cordSpan*0.52), Y: float32(sy + sigThick*0.5), Z: float32(slotZ - 0.002*sc)},
			math3d.Vec3{X: float32(cx + cordSpan*0.52), Y: float32(sy + sigThick*0.5), Z: float32(slotZ - 0.002*sc)},
			0.0018*sc, 0.0018*sc, 6, true, true)
	}
}

// mbkbdAddBoardShear builds a tabletop artisan guillotine / board shear paper cutter
// with graduated brass ruler, steel clamp bar, pivoting long steel blade arm, counterweight,
// and trimmed parchment stack.
func mbkbdAddBoardShear(b *mbkbdBuilder, cx, yBase, cz, sc float64, clampAmt float64) {
	bedW := 0.36 * sc
	bedD := 0.38 * sc
	bedH := 0.032 * sc

	// Oak & cast-iron cutting table base.
	mbkbdAddBox(&b.castIron, cx, yBase+0.010*sc, cz, bedW+0.02*sc, 0.020*sc, bedD+0.02*sc)
	mbkbdAddBox(&b.oak, cx, yBase+0.020*sc+bedH*0.5, cz, bedW, bedH, bedD)
	bedTopY := yBase + 0.020*sc + bedH

	// Graduated brass ruler fence along the back edge.
	mbkbdAddBox(&b.goldBrass, cx, bedTopY+0.006*sc, cz-bedD*0.44, bedW*0.92, 0.012*sc, 0.024*sc)
	// Steel cutting edge strip along the right side of the bed.
	bladeEdgeX := cx + bedW*0.5 + 0.004*sc
	mbkbdAddBox(&b.steel, bladeEdgeX, bedTopY-0.004*sc, cz, 0.010*sc, 0.016*sc, bedD*0.98)

	// Stack of parchment sheets being trimmed on the bed.
	mbkbdAddBox(&b.parchment, cx-0.01*sc, bedTopY+0.014*sc, cz+0.01*sc, bedW*0.68, 0.028*sc, bedD*0.66)

	// Steel hold-down clamp bar (lowers slightly with clampAmt).
	clampY := bedTopY + 0.028*sc + (1.0-clampAmt)*0.022*sc
	mbkbdAddBox(&b.castIron, cx+bedW*0.32, clampY+0.008*sc, cz, 0.028*sc, 0.016*sc, bedD*0.86)

	// Pivot bracket at back-right corner.
	pivotX := bladeEdgeX + 0.008*sc
	pivotY := bedTopY + 0.014*sc
	pivotZ := cz - bedD*0.46
	mbkbdAddCylinderAxis(&b.castIron,
		math3d.Vec3{X: float32(pivotX - 0.018*sc), Y: float32(pivotY), Z: float32(pivotZ)},
		math3d.Vec3{X: float32(pivotX + 0.018*sc), Y: float32(pivotY), Z: float32(pivotZ)},
		0.022*sc, 0.022*sc, 12, true, true)
	mbkbdAddCylinderAxis(&b.goldBrass,
		math3d.Vec3{X: float32(pivotX - 0.022*sc), Y: float32(pivotY), Z: float32(pivotZ)},
		math3d.Vec3{X: float32(pivotX + 0.022*sc), Y: float32(pivotY), Z: float32(pivotZ)},
		0.010*sc, 0.010*sc, 10, true, true)

	// Pivoting guillotine blade arm (angle lowers as clampAmt approaches 1.0).
	armAngle := (1.0-clampAmt)*0.48 + 0.05 // radians above horizontal
	armLen := bedD * 1.12
	cosA, sinA := math.Cos(armAngle), math.Sin(armAngle)

	// Steel blade spine & cutting blade along the arm.
	pPivot := math3d.Vec3{X: float32(pivotX), Y: float32(pivotY), Z: float32(pivotZ)}
	pTip := math3d.Vec3{
		X: float32(pivotX),
		Y: float32(pivotY + armLen*sinA),
		Z: float32(pivotZ + armLen*cosA),
	}
	mbkbdAddCylinderAxis(&b.steel, pPivot, pTip, 0.012*sc, 0.009*sc, 10, true, true)
	// Blade web below spine.
	pWeb0 := math3d.Vec3{X: float32(pivotX - 0.002*sc), Y: float32(pivotY - 0.012*sc), Z: float32(pivotZ + 0.02*sc)}
	pWeb1 := math3d.Vec3{
		X: float32(pivotX - 0.002*sc),
		Y: float32(pivotY - 0.012*sc + armLen*0.92*sinA),
		Z: float32(pivotZ + 0.02*sc + armLen*0.92*cosA),
	}
	mbkbdAddCylinderAxis(&b.steel, pWeb0, pWeb1, 0.008*sc, 0.006*sc, 8, true, true)

	// Turned oak grip handle at the front tip of the blade arm.
	pHandleEnd := math3d.Vec3{
		X: float32(pivotX),
		Y: float32(pivotY + (armLen+0.11*sc)*sinA),
		Z: float32(pivotZ + (armLen+0.11*sc)*cosA),
	}
	mbkbdAddCylinderAxis(&b.oakDark, pTip, pHandleEnd, 0.014*sc, 0.017*sc, 10, true, true)
	mbkbdAddSphere(&b.goldBrass, float64(pHandleEnd.X), float64(pHandleEnd.Y), float64(pHandleEnd.Z), 0.015*sc, 0.015*sc, 0.015*sc, 8, 10)

	// Cast-iron counterweight ball extending behind the pivot.
	tailLen := 0.10 * sc
	pTail := math3d.Vec3{
		X: float32(pivotX),
		Y: float32(pivotY - tailLen*sinA),
		Z: float32(pivotZ - tailLen*cosA),
	}
	mbkbdAddCylinderAxis(&b.castIron, pPivot, pTail, 0.009*sc, 0.009*sc, 8, true, true)
	mbkbdAddSphere(&b.castIron, float64(pTail.X), float64(pTail.Y), float64(pTail.Z), 0.026*sc, 0.026*sc, 0.026*sc, 10, 12)
}

// mbkbdAddBookStack adds a vertical stack of leather-bound gilded folios with subtle seed jitter.
func mbkbdAddBookStack(b *mbkbdBuilder, cx, yBase, cz float64, count int, bw, bd, bh float64, colorOffset int) {
	y := yBase
	for i := 0; i < count; i++ {
		scaleVar := 1.0 - float64(i)*0.022
		if scaleVar < 0.72 {
			scaleVar = 0.72
		}
		w := bw * scaleVar
		d := bd * scaleVar
		h := bh * b.rng.rangeF(0.90, 1.12)
		jx := b.rng.rangeF(-0.009, 0.009)
		jz := b.rng.rangeF(-0.009, 0.009)
		yaw := b.rng.rangeF(-0.14, 0.14)
		mbkbdAddBook(&b.oak, b, cx+jx, y, cz+jz, w, h, d, yaw, i+colorOffset)
		y += h
	}
}

// mbkbdAddBook builds one leather-bound folio resting at yBase, rotated by yaw around Y,
// featuring upper/lower morocco leather boards, rounded spine, raised gold spine bands,
// and recessed parchment page block.
func mbkbdAddBook(_ *mbkbdSubmesh, b *mbkbdBuilder, cx, yBase, cz, bw, bh, bd, yaw float64, colorIdx int) {
	leather := b.leatherByIndex(colorIdx)
	coverH := bh * 0.14
	pageH := bh - coverH*2
	if pageH < 0.004 {
		pageH = 0.004
	}

	// Bottom and top leather cover boards.
	mbkbdAddBoxYaw(leather, cx, yBase+coverH*0.5, cz, bw, coverH, bd, yaw)
	mbkbdAddBoxYaw(leather, cx, yBase+bh-coverH*0.5, cz, bw, coverH, bd, yaw)

	// Recessed parchment page block.
	mbkbdAddBoxYaw(&b.parchment, cx, yBase+bh*0.5, cz, bw*0.95, pageH, bd*0.94, yaw)

	// Spine along -X edge in local coordinates.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	spineLocalX := -bw * 0.48
	sx := cx + spineLocalX*cosY
	sz := cz - spineLocalX*sinY
	mbkbdAddBoxYaw(leather, sx, yBase+bh*0.5, sz, bw*0.06, bh*0.96, bd*1.005, yaw)

	// 4 raised gold spine bands along the spine.
	for _, frac := range []float64{-0.36, -0.12, 0.12, 0.36} {
		localX := -bw * 0.502
		localZ := bd * frac
		bx := cx + localX*cosY + localZ*sinY
		bz := cz - localX*sinY + localZ*cosY
		mbkbdAddBoxYaw(&b.goldBrass, bx, yBase+bh*0.5, bz, 0.006, bh*0.86, 0.007, yaw)
	}
	// Gold corner bosses on top cover.
	cornerX := bw * 0.44
	for _, szSign := range []float64{-1, 1} {
		cornerZ := szSign * bd * 0.43
		gx := cx + cornerX*cosY + cornerZ*sinY
		gz := cz - cornerX*sinY + cornerZ*cosY
		mbkbdAddBoxYaw(&b.goldBrass, gx, yBase+bh+0.001, gz, bw*0.08, 0.0025, bd*0.08, yaw)
	}
}

// mbkbdAddBookRotated adds an upright/tilted leather volume (e.g. leaning folio).
func mbkbdAddBookRotated(b *mbkbdBuilder, cx, cy, cz, bw, bh, bd, yaw, tiltZ float64, colorIdx int) {
	leather := b.leatherByIndex(colorIdx)
	// Approximate tilted standing book via yawed boards shifted slightly by tiltZ.
	shift := math.Sin(tiltZ) * bh * 0.12
	mbkbdAddBoxYaw(leather, cx+shift, cy, cz, bd, bh, bw, yaw)
	mbkbdAddBoxYaw(&b.parchment, cx+shift, cy, cz, bd*0.72, bh*0.94, bw*0.94, yaw)
	// Gold spine bands on front edge.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	for _, frac := range []float64{-0.32, 0.0, 0.32} {
		localZ := bw * 0.505
		bx := cx + shift + localZ*sinY
		bz := cz + localZ*cosY
		mbkbdAddBoxYaw(&b.goldBrass, bx, cy+bh*frac, bz, bd*0.92, 0.006, 0.006, yaw)
	}
}

func mbkbdAddLeatherCoverBoard(b *mbkbdBuilder, cx, yBase, cz, bw, bh, bd, yaw float64, colorIdx int) {
	leather := b.leatherByIndex(colorIdx)
	mbkbdAddBoxYaw(leather, cx, yBase+bh*0.5, cz, bw, bh, bd, yaw)
	mbkbdAddBoxYaw(&b.goldBrass, cx, yBase+bh+0.001, cz, bw*0.76, 0.002, bd*0.76, yaw)
	mbkbdAddBoxYaw(leather, cx, yBase+bh+0.0015, cz, bw*0.70, 0.002, bd*0.70, yaw)
}

// mbkbdAddGluePot builds a traditional brass double-boiler hide-glue pot with
// amber glue surface and wooden-handled bristle brush.
func mbkbdAddGluePot(b *mbkbdBuilder, cx, yBase, cz, sc float64) {
	// Lathe-turned brass pot body.
	mbkbdAddLathe(&b.goldBrass, cx, yBase, cz, [][2]float64{
		{0.000, 0.000},
		{0.044 * sc, 0.000},
		{0.052 * sc, 0.025 * sc},
		{0.054 * sc, 0.065 * sc},
		{0.046 * sc, 0.095 * sc},
		{0.052 * sc, 0.105 * sc},
		{0.044 * sc, 0.105 * sc},
		{0.042 * sc, 0.088 * sc},
	}, 18)

	// Amber hide glue inside the pot.
	mbkbdAddCylinderY(&b.glue, cx, cz, yBase+0.080*sc, yBase+0.092*sc, 0.041*sc, 0.041*sc, 16, false, true)

	// Side brass bail lugs.
	for _, sx := range []float64{-1, 1} {
		mbkbdAddTorus(&b.goldBrass, cx+sx*0.054*sc, yBase+0.082*sc, cz, 0.011*sc, 0.003*sc, 10, 6, 2)
	}

	// Wooden-handled glue brush resting diagonally out of the pot.
	pBristle := math3d.Vec3{X: float32(cx - 0.012*sc), Y: float32(yBase + 0.088*sc), Z: float32(cz)}
	pFerrule := math3d.Vec3{X: float32(cx + 0.016*sc), Y: float32(yBase + 0.118*sc), Z: float32(cz + 0.010*sc)}
	pHandle := math3d.Vec3{X: float32(cx + 0.085*sc), Y: float32(yBase + 0.185*sc), Z: float32(cz + 0.032*sc)}
	mbkbdAddCylinderAxis(&b.linenCord, pBristle, pFerrule, 0.011*sc, 0.009*sc, 10, true, true)
	mbkbdAddCylinderAxis(&b.steel, pFerrule, math3d.Vec3{
		X: (pFerrule.X*2 + pHandle.X) / 3,
		Y: (pFerrule.Y*2 + pHandle.Y) / 3,
		Z: (pFerrule.Z*2 + pHandle.Z) / 3,
	}, 0.009*sc, 0.008*sc, 10, true, true)
	mbkbdAddCylinderAxis(&b.oakDark, pFerrule, pHandle, 0.007*sc, 0.005*sc, 10, true, true)
}

func mbkbdAddThreadSpool(b *mbkbdBuilder, cx, yBase, cz, r, h float64) {
	flangeH := h * 0.14
	mbkbdAddCylinderY(&b.oakDark, cx, cz, yBase, yBase+flangeH, r, r, 14, true, true)
	mbkbdAddCylinderY(&b.oakDark, cx, cz, yBase+h-flangeH, yBase+h, r, r, 14, true, true)
	mbkbdAddCylinderY(&b.linenCord, cx, cz, yBase+flangeH, yBase+h-flangeH, r*0.84, r*0.84, 14, true, true)
}

func mbkbdAddSpoolRack(b *mbkbdBuilder, cx, yBase, cz, sc float64) {
	rackW := 0.18 * sc
	rackD := 0.065 * sc
	mbkbdAddBox(&b.oakDark, cx, yBase+0.009*sc, cz, rackW, 0.018*sc, rackD)
	for i := -1; i <= 1; i++ {
		sx := cx + float64(i)*0.054*sc
		mbkbdAddCylinderY(&b.oak, sx, cz, yBase+0.018*sc, yBase+0.095*sc, 0.004*sc, 0.004*sc, 8, true, true)
		mbkbdAddThreadSpool(b, sx, yBase+0.018*sc, cz, 0.020*sc, 0.056*sc)
	}
}

func mbkbdAddBoneFolder(b *mbkbdBuilder, cx, yBase, cz, length, yaw float64) {
	w := length * 0.14
	h := length * 0.032
	mbkbdAddBoxYaw(&b.parchment, cx, yBase+h*0.5, cz, length*0.82, h, w, yaw)
	// Rounded ends.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	for _, s := range []float64{-1, 1} {
		ex := cx + s*(length*0.41)*cosY
		ez := cz - s*(length*0.41)*sinY
		mbkbdAddCylinderY(&b.parchment, ex, ez, yBase, yBase+h, w*0.5, w*0.5, 10, true, true)
	}
}

func mbkbdAddAwl(b *mbkbdBuilder, cx, yBase, cz, length, yaw float64) {
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	r := length * 0.065
	p0 := math3d.Vec3{X: float32(cx - length*0.45*cosY), Y: float32(yBase + r), Z: float32(cz + length*0.45*sinY)}
	pMid := math3d.Vec3{X: float32(cx + length*0.02*cosY), Y: float32(yBase + r), Z: float32(cz - length*0.02*sinY)}
	pTip := math3d.Vec3{X: float32(cx + length*0.52*cosY), Y: float32(yBase + r), Z: float32(cz - length*0.52*sinY)}
	mbkbdAddCylinderAxis(&b.oakDark, p0, pMid, r*0.85, r, 10, true, true)
	mbkbdAddCylinderAxis(&b.goldBrass, pMid, math3d.Vec3{
		X: pMid.X + (pTip.X-pMid.X)*0.16,
		Y: pMid.Y,
		Z: pMid.Z + (pTip.Z-pMid.Z)*0.16,
	}, r*0.72, r*0.62, 10, true, true)
	mbkbdAddCylinderAxis(&b.steel, pMid, pTip, r*0.26, 0.001, 8, true, true)
}

// ============================================================================
// Low-level Geometry Primitives (clean normals, UVs, outward CCW winding)
// ============================================================================

func mbkbdAddBox(m *mbkbdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mbkbdAddBoxYaw(m, cx, cy, cz, sx, sy, sz, 0)
}

func mbkbdAddBoxYaw(m *mbkbdSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	rot := func(x, y, z float64) math3d.Vec3 {
		rx := x*cosY + z*sinY
		rz := -x*sinY + z*cosY
		return math3d.Vec3{X: float32(cx + rx), Y: float32(cy + y), Z: float32(cz + rz)}
	}
	rotN := func(nx, ny, nz float64) math3d.Vec3 {
		rx := nx*cosY + nz*sinY
		rz := -nx*sinY + nz*cosY
		return math3d.Vec3{X: float32(rx), Y: float32(ny), Z: float32(rz)}
	}

	faces := []struct {
		n     [3]float64
		verts [4][3]float64
	}{
		// +Z front
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z back
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X right
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X left
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y top
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y bottom
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}

	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(m.positions))
		n := rotN(f.n[0], f.n[1], f.n[2])
		for i := 0; i < 4; i++ {
			v := f.verts[i]
			m.positions = append(m.positions, rot(v[0], v[1], v[2]))
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, uvs[i])
		}
		m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func mbkbdAddCylinderY(m *mbkbdSubmesh, cx, cz, y0, y1, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	if y1 <= y0 || segs < 3 {
		return
	}
	h := y1 - y0
	slope := (rBottom - rTop) / h
	nLen := math.Hypot(1.0, slope)
	nr := float32(1.0 / nLen)
	ny := float32(slope / nLen)

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca) * nr, Y: ny, Z: float32(sa) * nr}
		m.positions = append(m.positions,
			math3d.Vec3{X: float32(cx + rBottom*ca), Y: float32(y0), Z: float32(cz + rBottom*sa)},
			math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)},
		)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.indices = append(m.indices, i0, i0+3, i0+2, i0, i0+1, i0+3)
	}

	if capBottom && rBottom > 0 {
		cb := uint32(len(m.positions))
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		m.normals = append(m.normals, math3d.Vec3{Y: -1})
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{X: float32(cx + rBottom*ca), Y: float32(y0), Z: float32(cz + rBottom*sa)})
			m.normals = append(m.normals, math3d.Vec3{Y: -1})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cb, cb+1+uint32(i), cb+1+uint32(i+1))
		}
	}

	if capTop && rTop > 0 {
		ct := uint32(len(m.positions))
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		m.normals = append(m.normals, math3d.Vec3{Y: 1})
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)})
			m.normals = append(m.normals, math3d.Vec3{Y: 1})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, ct, ct+1+uint32(i+1), ct+1+uint32(i))
		}
	}
}

func mbkbdAddCylinderAxis(m *mbkbdSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	var refX, refY, refZ float64
	if math.Abs(ay) < 0.9 {
		refX, refY, refZ = 0, 1, 0
	} else {
		refX, refY, refZ = 0, 0, 1
	}
	ux := refY*az - refZ*ay
	uy := refZ*ax - refX*az
	uz := refX*ay - refY*ax
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	slope := (r0 - r1) / length
	nLen := math.Hypot(1.0, slope)
	nRad := 1.0 / nLen
	nAx := slope / nLen

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := uFrac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		n := math3d.Vec3{
			X: float32(rx*nRad + ax*nAx),
			Y: float32(ry*nRad + ay*nAx),
			Z: float32(rz*nRad + az*nAx),
		}
		m.positions = append(m.positions,
			math3d.Vec3{X: p0.X + float32(rx*r0), Y: p0.Y + float32(ry*r0), Z: p0.Z + float32(rz*r0)},
			math3d.Vec3{X: p1.X + float32(rx*r1), Y: p1.Y + float32(ry*r1), Z: p1.Z + float32(rz*r1)},
		)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(uFrac), Y: 0},
			math3d.Vec2{X: float32(uFrac), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.indices = append(m.indices, i0, i0+2, i0+3, i0, i0+3, i0+1)
	}

	if cap0 && r0 > 0 {
		cIdx := uint32(len(m.positions))
		n := math3d.Vec3{X: float32(-ax), Y: float32(-ay), Z: float32(-az)}
		m.positions = append(m.positions, p0)
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			m.positions = append(m.positions, math3d.Vec3{X: p0.X + float32(rx*r0), Y: p0.Y + float32(ry*r0), Z: p0.Z + float32(rz*r0)})
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 0 {
		cIdx := uint32(len(m.positions))
		n := math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(az)}
		m.positions = append(m.positions, p1)
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			m.positions = append(m.positions, math3d.Vec3{X: p1.X + float32(rx*r1), Y: p1.Y + float32(ry*r1), Z: p1.Z + float32(rz*r1)})
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mbkbdAddLathe(m *mbkbdSubmesh, cx, yBase, cz float64, profile [][2]float64, segs int) {
	nPts := len(profile)
	if nPts < 2 || segs < 3 {
		return
	}
	nr := make([]float64, nPts)
	ny := make([]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		nx, nz := dy, -dr
		l := math.Hypot(nx, nz)
		if l < 1e-9 {
			nr[i], ny[i] = 1, 0
		} else {
			nr[i], ny[i] = nx/l, nz/l
		}
	}

	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		r := profile[j][0]
		y := yBase + profile[j][1]
		vCoord := float32(j) / float32(nPts-1)
		for i := 0; i <= segs; i++ {
			uFrac := float64(i) / float64(segs)
			ang := uFrac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(y),
				Z: float32(cz + r*sa),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(nr[j] * ca),
				Y: float32(ny[j]),
				Z: float32(nr[j] * sa),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(uFrac), Y: vCoord})
		}
	}
	for j := 0; j < nPts-1; j++ {
		row0 := base + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < segs; i++ {
			a := row0 + uint32(i)
			b := a + 1
			c := row1 + uint32(i)
			d := c + 1
			m.indices = append(m.indices, a, d, b, a, c, d)
		}
	}
}

func mbkbdAddSphere(m *mbkbdSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		row0 := base + uint32(r)*stride
		row1 := row0 + stride
		for s := 0; s < segs; s++ {
			a := row0 + uint32(s)
			b := a + 1
			c := row1 + uint32(s)
			d := c + 1
			m.indices = append(m.indices, a, d, c, a, b, d)
		}
	}
}

// mbkbdAddTorus creates a torus centered at (cx, cy, cz) whose hole axis is
// axis: 0=X, 1=Y, 2=Z.
func mbkbdAddTorus(m *mbkbdSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp

			lx, ly, lz := rr*ct, minorR*sp, rr*st
			nx, ny, nz := cp*ct, sp, cp*st

			var px, py, pz, fnx, fny, fnz float64
			switch axis {
			case 0:
				px, py, pz = ly, lx, lz
				fnx, fny, fnz = ny, nx, nz
			case 2:
				px, py, pz = lx, lz, ly
				fnx, fny, fnz = nx, nz, ny
			default:
				px, py, pz = lx, ly, lz
				fnx, fny, fnz = nx, ny, nz
			}
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + px),
				Y: float32(cy + py),
				Z: float32(cz + pz),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(fnx),
				Y: float32(fny),
				Z: float32(fnz),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		row0 := base + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			a := row0 + uint32(j)
			b := a + 1
			c := row1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}
}
