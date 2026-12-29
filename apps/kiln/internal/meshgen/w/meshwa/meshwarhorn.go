package meshwa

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

const (
	mwrhnDefaultStyle = "norse"
	mwrhnDefaultStand = true
	mwrhnDefaultSeed  = int64(1)

	mwrhnMinWidth  = 0.25
	mwrhnMaxWidth  = 4.00
	mwrhnMinDepth  = 0.15
	mwrhnMaxDepth  = 2.50
	mwrhnMinHeight = 0.20
	mwrhnMaxHeight = 3.00
)

var MeshwarhornCommand = &clikit.Command{
	Name:    "meshwarhorn",
	Summary: "Generate procedural Norse curved ox-horn, gilded royal signal horn, and monumental Dwarven runic warhorn GLBs",
	Define:  mwrhnDefine,
}

type mwrhnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Stand  bool
	Seed   int64
}

type mwrhnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stand     bool       `json:"stand"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwrhnResult struct {
	clikit.Result
	mwrhnReport
}

func mwrhnStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "royal":
		return 1.28, 0.42, 0.68
	case "dwarven":
		return 1.85, 1.05, 1.65
	default: // norse
		return 0.92, 0.44, 0.62
	}
}

func mwrhnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stand   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwrhnDefaultStyle, "warhorn `style`: norse, royal, or dwarven")
	fs.Float64Var(&width, "width", 0, "overall horn span `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall horn and cradle `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall assembly `height` in meters (0 = style default)")
	fs.BoolVar(&stand, "stand", mwrhnDefaultStand, "include carved timber, mahogany, or runic stone display cradle stand")
	fs.Int64Var(&seed, "seed", mwrhnDefaultSeed, "deterministic PRNG `seed` for surface variation, rivets, and drapery")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh warhorn takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh warhorn needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "norse", "royal", "dwarven":
		default:
			return clikit.Usagef("-style must be norse, royal, or dwarven, got %q", style)
		}

		defW, defD, defH := mwrhnStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mwrhnMinWidth || width > mwrhnMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mwrhnMinWidth, mwrhnMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mwrhnMinDepth || depth > mwrhnMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mwrhnMinDepth, mwrhnMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mwrhnMinHeight || height > mwrhnMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mwrhnMinHeight, mwrhnMaxHeight, height)
		}

		opts := mwrhnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Stand:  stand,
			Seed:   seed,
		}

		rep, err := mwrhnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwrhnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwarhorn"},
			mwrhnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, stand=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stand, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mwrhnSlots groups the 7 PBR material buckets for a procedural warhorn.
type mwrhnSlots struct {
	horn    mwrhnBuilder // primary horn body: ivory bone, gleaming royal brass, or dark faceted bronze
	hornTip mwrhnBuilder // charcoal horn tip/inner bore, silver mouthpiece/bell trim, or dark armored plates
	metal   mwrhnBuilder // bronze knotwork ferrules, gilded gold filigree bands, or dwarven gold runic bands
	iron    mwrhnBuilder // suspension rings, braided chains, forged iron bracing and bolts
	strap   mwrhnBuilder // hanging leather sling strap, crimson silk tassel banner, or studded damper wrap
	stand   mwrhnBuilder // carved oak trestle, mahogany ceremonial stand, or stepped runic granite pedestal
	accent  mwrhnBuilder // leather cradle pads/pegs, crimson velvet/gold tassels, or golden runic inlays
}

func mwrhnBuild(opts mwrhnOptions) (*scenemodel.Built, mwrhnReport, error) {
	if opts.Width < mwrhnMinWidth || opts.Width > mwrhnMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mwrhnReport{}, fmt.Errorf("gen mesh warhorn: width must be in [%.2f, %.2f]", mwrhnMinWidth, mwrhnMaxWidth)
	}
	if opts.Depth < mwrhnMinDepth || opts.Depth > mwrhnMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mwrhnReport{}, fmt.Errorf("gen mesh warhorn: depth must be in [%.2f, %.2f]", mwrhnMinDepth, mwrhnMaxDepth)
	}
	if opts.Height < mwrhnMinHeight || opts.Height > mwrhnMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mwrhnReport{}, fmt.Errorf("gen mesh warhorn: height must be in [%.2f, %.2f]", mwrhnMinHeight, mwrhnMaxHeight)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mwrhnSlots

	switch opts.Style {
	case "norse":
		mwrhnBuildNorse(&s, opts, rng)
	case "royal":
		mwrhnBuildRoyal(&s, opts, rng)
	case "dwarven":
		mwrhnBuildDwarven(&s, opts, rng)
	default:
		return nil, mwrhnReport{}, fmt.Errorf("gen mesh warhorn: unknown style %q", opts.Style)
	}

	builders := []*mwrhnBuilder{&s.horn, &s.hornTip, &s.metal, &s.iron, &s.strap, &s.stand, &s.accent}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mwrhnReport{}, errors.New("gen mesh warhorn: generated empty geometry")
	}

	for _, b := range builders {
		b.translateY(-minY)
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		for _, p := range b.pos {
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
	}

	mats := mwrhnMaterials(opts.Style)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "warhorn_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mwrhnReport{}, fmt.Errorf("gen mesh warhorn: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mwrhnReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Stand:     opts.Stand,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwrhnCleanVec3(bMin),
		BoundsMax: mwrhnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwrhnWriteGLB(outPath string, opts mwrhnOptions) (mwrhnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwrhnReport{}, errors.New("gen mesh warhorn: output path is required")
	}

	built, rep, err := mwrhnBuild(opts)
	if err != nil {
		return mwrhnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwrhnReport{}, fmt.Errorf("gen mesh warhorn: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwrhnReport{}, fmt.Errorf("gen mesh warhorn: mkdir: %w", err)
	}
	if err := mwrhnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwrhnReport{}, fmt.Errorf("gen mesh warhorn: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwrhnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwarhorn-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// mwrhnMaterials returns the 7 PBR materials ordered as:
// [0] horn, [1] hornTip, [2] metal, [3] iron, [4] strap, [5] stand, [6] accent.
func mwrhnMaterials(style string) [7]scenemodel.Material {
	switch style {
	case "royal":
		return [7]scenemodel.Material{
			{Name: "warhorn_royal_brass", BaseColor: math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.28, W: 1}, Metallic: 0.92, Roughness: 0.20},
			{Name: "warhorn_royal_silver", BaseColor: math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.86, W: 1}, Metallic: 0.94, Roughness: 0.18},
			{Name: "warhorn_royal_gold", BaseColor: math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.22, W: 1}, Metallic: 0.95, Roughness: 0.16},
			{Name: "warhorn_royal_chain", BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1}, Metallic: 0.90, Roughness: 0.24},
			{Name: "warhorn_crimson_silk", BaseColor: math3d.Vec4{X: 0.56, Y: 0.06, Z: 0.08, W: 1}, Metallic: 0.04, Roughness: 0.52},
			{Name: "warhorn_mahogany_stand", BaseColor: math3d.Vec4{X: 0.24, Y: 0.09, Z: 0.06, W: 1}, Metallic: 0.05, Roughness: 0.34},
			{Name: "warhorn_velvet_tassel", BaseColor: math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.16, W: 1}, Metallic: 0.35, Roughness: 0.42},
		}
	case "dwarven":
		return [7]scenemodel.Material{
			{Name: "warhorn_dwarven_bronze", BaseColor: math3d.Vec4{X: 0.34, Y: 0.25, Z: 0.16, W: 1}, Metallic: 0.88, Roughness: 0.34},
			{Name: "warhorn_dwarven_bore", BaseColor: math3d.Vec4{X: 0.16, Y: 0.13, Z: 0.11, W: 1}, Metallic: 0.82, Roughness: 0.44},
			{Name: "warhorn_dwarven_gold", BaseColor: math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.20, W: 1}, Metallic: 0.94, Roughness: 0.22},
			{Name: "warhorn_forged_iron", BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1}, Metallic: 0.86, Roughness: 0.42},
			{Name: "warhorn_studded_leather", BaseColor: math3d.Vec4{X: 0.20, Y: 0.12, Z: 0.08, W: 1}, Metallic: 0.06, Roughness: 0.68},
			{Name: "warhorn_runic_granite", BaseColor: math3d.Vec4{X: 0.28, Y: 0.29, Z: 0.31, W: 1}, Metallic: 0.04, Roughness: 0.82},
			{Name: "warhorn_runic_inlay", BaseColor: math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.22, W: 1}, Metallic: 0.82, Roughness: 0.26, Emissive: math3d.Vec3{X: 0.35, Y: 0.22, Z: 0.04}},
		}
	default: // norse
		return [7]scenemodel.Material{
			{Name: "warhorn_norse_ivory", BaseColor: math3d.Vec4{X: 0.86, Y: 0.81, Z: 0.70, W: 1}, Metallic: 0.02, Roughness: 0.42},
			{Name: "warhorn_norse_charcoal", BaseColor: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.12, W: 1}, Metallic: 0.04, Roughness: 0.48},
			{Name: "warhorn_norse_bronze", BaseColor: math3d.Vec4{X: 0.64, Y: 0.46, Z: 0.20, W: 1}, Metallic: 0.86, Roughness: 0.32},
			{Name: "warhorn_norse_iron", BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1}, Metallic: 0.84, Roughness: 0.44},
			{Name: "warhorn_norse_leather", BaseColor: math3d.Vec4{X: 0.28, Y: 0.15, Z: 0.08, W: 1}, Metallic: 0.04, Roughness: 0.66},
			{Name: "warhorn_oak_cradle", BaseColor: math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.12, W: 1}, Metallic: 0.03, Roughness: 0.62},
			{Name: "warhorn_charred_trim", BaseColor: math3d.Vec4{X: 0.18, Y: 0.11, Z: 0.07, W: 1}, Metallic: 0.04, Roughness: 0.70},
		}
	}
}

// ---------------------------------------------------------------------------
// Curve Frame Sampling (Parallel Transport / Bishop Frame)
// ---------------------------------------------------------------------------

type mwrhnFrame struct {
	p [3]float64 // centerline position
	t [3]float64 // unit tangent
	n [3]float64 // unit normal
	b [3]float64 // unit binormal
	r float64    // nominal radius at this sample
}

func mwrhnSampleCurve(steps int, posFn func(float64) [3]float64, radFn func(float64) float64) []mwrhnFrame {
	if steps < 4 {
		steps = 4
	}
	frames := make([]mwrhnFrame, steps+1)
	for i := 0; i <= steps; i++ {
		u := float64(i) / float64(steps)
		frames[i].p = posFn(u)
		frames[i].r = radFn(u)
	}
	for i := 0; i <= steps; i++ {
		var tan [3]float64
		switch {
		case i == 0:
			tan = mwrhnSub3(frames[1].p, frames[0].p)
		case i == steps:
			tan = mwrhnSub3(frames[steps].p, frames[steps-1].p)
		default:
			tan = mwrhnSub3(frames[i+1].p, frames[i-1].p)
		}
		frames[i].t = mwrhnNorm3(tan)
	}

	// Seed initial normal perpendicular to t0.
	ref := [3]float64{0, 1, 0}
	if math.Abs(mwrhnDot3(frames[0].t, ref)) > 0.92 {
		ref = [3]float64{0, 0, 1}
	}
	frames[0].b = mwrhnNorm3(mwrhnCross3(frames[0].t, ref))
	frames[0].n = mwrhnNorm3(mwrhnCross3(frames[0].b, frames[0].t))

	// Parallel transport along the centerline to avoid sudden frame flips.
	for i := 1; i <= steps; i++ {
		prev := frames[i-1]
		tCur := frames[i].t
		axis := mwrhnCross3(prev.t, tCur)
		axisLen := mwrhnLen3(axis)
		if axisLen < 1e-8 {
			frames[i].n = prev.n
			frames[i].b = prev.b
			continue
		}
		k := mwrhnScale3(axis, 1.0/axisLen)
		cosA := math.Max(-1.0, math.Min(1.0, mwrhnDot3(prev.t, tCur)))
		ang := math.Acos(cosA)
		frames[i].n = mwrhnNorm3(mwrhnRotAxis(prev.n, k, ang))
		frames[i].b = mwrhnNorm3(mwrhnCross3(tCur, frames[i].n))
	}
	return frames
}

func mwrhnFrameAt(frames []mwrhnFrame, u float64) mwrhnFrame {
	if u <= 0 {
		return frames[0]
	}
	if u >= 1 {
		return frames[len(frames)-1]
	}
	fIdx := u * float64(len(frames)-1)
	i0 := int(math.Floor(fIdx))
	i1 := i0 + 1
	if i1 >= len(frames) {
		return frames[len(frames)-1]
	}
	frac := fIdx - float64(i0)
	a, b := frames[i0], frames[i1]
	t := mwrhnNorm3(mwrhnLerp3(a.t, b.t, frac))
	n := mwrhnNorm3(mwrhnSub3(mwrhnLerp3(a.n, b.n, frac), mwrhnScale3(t, mwrhnDot3(mwrhnLerp3(a.n, b.n, frac), t))))
	bn := mwrhnNorm3(mwrhnCross3(t, n))
	return mwrhnFrame{
		p: mwrhnLerp3(a.p, b.p, frac),
		t: t,
		n: n,
		b: bn,
		r: a.r + (b.r-a.r)*frac,
	}
}

// mwrhnLoftHorn builds a lofted tapered horn section between sample indices [iStart, iEnd],
// with optional cross-section modulation shapeFn(u, theta) returning a radius multiplier.
func mwrhnLoftHorn(
	dst *mwrhnBuilder,
	frames []mwrhnFrame,
	iStart, iEnd, sides int,
	radScale float64,
	shapeFn func(u, theta float64) float64,
	invertNormals bool,
) {
	if iEnd <= iStart || sides < 6 {
		return
	}
	rows := iEnd - iStart + 1
	ringPts := make([][][3]float64, rows)
	totalSteps := float64(len(frames) - 1)
	for r := 0; r < rows; r++ {
		f := frames[iStart+r]
		u := float64(iStart+r) / totalSteps
		ringPts[r] = make([][3]float64, sides+1)
		for j := 0; j <= sides; j++ {
			theta := float64(j) * 2.0 * math.Pi / float64(sides)
			mult := 1.0
			if shapeFn != nil {
				mult = shapeFn(u, theta)
			}
			rad := f.r * radScale * mult
			dir := mwrhnAdd3(mwrhnScale3(f.n, math.Cos(theta)), mwrhnScale3(f.b, math.Sin(theta)))
			ringPts[r][j] = mwrhnAdd3(f.p, mwrhnScale3(dir, rad))
		}
	}

	base := uint32(len(dst.pos))
	for r := 0; r < rows; r++ {
		v := float64(r) / float64(rows-1)
		for j := 0; j <= sides; j++ {
			uTex := float64(j) / float64(sides)
			// Compute smooth tangent vectors along u (circumference) and v (length).
			jPrev := (j - 1 + sides) % sides
			jNext := (j + 1) % sides
			dTheta := mwrhnSub3(ringPts[r][jNext], ringPts[r][jPrev])

			var dLen [3]float64
			switch {
			case r == 0:
				dLen = mwrhnSub3(ringPts[1][j], ringPts[0][j])
			case r == rows-1:
				dLen = mwrhnSub3(ringPts[rows-1][j], ringPts[rows-2][j])
			default:
				dLen = mwrhnSub3(ringPts[r+1][j], ringPts[r-1][j])
			}

			nrm := mwrhnNorm3(mwrhnCross3(dTheta, dLen))
			if invertNormals {
				nrm = mwrhnScale3(nrm, -1)
			}
			dst.addVert(ringPts[r][j], nrm, uTex, v)
		}
	}

	stride := uint32(sides + 1)
	for r := 0; r < rows-1; r++ {
		for j := 0; j < sides; j++ {
			a := base + uint32(r)*stride + uint32(j)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			if invertNormals {
				dst.addQuad(a, e, d, c)
			} else {
				dst.addQuad(a, c, d, e)
			}
		}
	}
}

// mwrhnAddBellLipAndBore connects the outer bell opening at frames[last] to a rolled lip
// and deep hollow inner acoustic bore receding inward to iBoreStart.
func mwrhnAddBellLipAndBore(
	lipDst, boreDst *mwrhnBuilder,
	frames []mwrhnFrame,
	iBoreStart, sides int,
	wallThick float64,
	shapeFn func(u, theta float64) float64,
) {
	last := len(frames) - 1
	fEnd := frames[last]
	uEnd := 1.0

	// Rolled bell lip rim bridging outer radius to inner radius.
	lipSteps := 5
	lipPts := make([][][3]float64, lipSteps+1)
	for k := 0; k <= lipSteps; k++ {
		ang := float64(k) * math.Pi / float64(lipSteps) // 0 = outer edge, pi = inner edge
		lipPts[k] = make([][3]float64, sides+1)
		for j := 0; j <= sides; j++ {
			theta := float64(j) * 2.0 * math.Pi / float64(sides)
			mult := 1.0
			if shapeFn != nil {
				mult = shapeFn(uEnd, theta)
			}
			rOuter := fEnd.r * mult
			rInner := math.Max(rOuter*0.65, rOuter-wallThick)
			rMid := 0.5 * (rOuter + rInner)
			rHalf := 0.5 * (rOuter - rInner)
			rad := rMid + rHalf*math.Cos(ang)
			axial := rHalf * math.Sin(ang) * 1.15
			dir := mwrhnAdd3(mwrhnScale3(fEnd.n, math.Cos(theta)), mwrhnScale3(fEnd.b, math.Sin(theta)))
			lipPts[k][j] = mwrhnAdd3(mwrhnAdd3(fEnd.p, mwrhnScale3(fEnd.t, axial)), mwrhnScale3(dir, rad))
		}
	}

	base := uint32(len(lipDst.pos))
	for k := 0; k <= lipSteps; k++ {
		v := float64(k) / float64(lipSteps)
		for j := 0; j <= sides; j++ {
			uTex := float64(j) / float64(sides)
			jPrev := (j - 1 + sides) % sides
			jNext := (j + 1) % sides
			dTheta := mwrhnSub3(lipPts[k][jNext], lipPts[k][jPrev])
			var dK [3]float64
			switch {
			case k == 0:
				dK = mwrhnSub3(lipPts[1][j], lipPts[0][j])
			case k == lipSteps:
				dK = mwrhnSub3(lipPts[lipSteps][j], lipPts[lipSteps-1][j])
			default:
				dK = mwrhnSub3(lipPts[k+1][j], lipPts[k-1][j])
			}
			nrm := mwrhnNorm3(mwrhnCross3(dTheta, dK))
			lipDst.addVert(lipPts[k][j], nrm, uTex, v)
		}
	}
	stride := uint32(sides + 1)
	for k := 0; k < lipSteps; k++ {
		for j := 0; j < sides; j++ {
			a := base + uint32(k)*stride + uint32(j)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			lipDst.addQuad(a, c, d, e)
		}
	}

	// Hollow inner bore receding inward to iBoreStart.
	innerScale := math.Max(0.65, 1.0-wallThick/math.Max(fEnd.r, 1e-4))
	mwrhnLoftHorn(boreDst, frames, iBoreStart, last, sides, innerScale, shapeFn, true)

	// Cap the deep interior throat cleanly facing toward the bell opening.
	fThroat := frames[iBoreStart]
	cID := boreDst.addVert(fThroat.p, fThroat.t, 0.5, 0.5)
	ringStart := uint32(len(boreDst.pos))
	uThroat := float64(iBoreStart) / float64(last)
	for j := 0; j <= sides; j++ {
		theta := float64(j) * 2.0 * math.Pi / float64(sides)
		mult := 1.0
		if shapeFn != nil {
			mult = shapeFn(uThroat, theta)
		}
		rad := fThroat.r * innerScale * mult
		dir := mwrhnAdd3(mwrhnScale3(fThroat.n, math.Cos(theta)), mwrhnScale3(fThroat.b, math.Sin(theta)))
		boreDst.addVert(mwrhnAdd3(fThroat.p, mwrhnScale3(dir, rad)), fThroat.t, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
	}
	for j := 0; j < sides; j++ {
		boreDst.addTri(cID, ringStart+uint32(j), ringStart+uint32(j+1))
	}
}

// mwrhnAddFerruleBand places a beveled decorative metal ferrule band aligned to frame f,
// with optional embossed dome rivets around the band circumference.
func mwrhnAddFerruleBand(
	dst *mwrhnBuilder,
	f mwrhnFrame,
	bandWidth, bandThick float64,
	sides, rivetCount int,
	shapeFn func(theta float64) float64,
) {
	halfW := bandWidth * 0.5
	bevel := bandWidth * 0.16
	// 4 longitudinal profile points: [-halfW, r], [-halfW+bevel, r+thick], [halfW-bevel, r+thick], [halfW, r]
	profZ := [4]float64{-halfW, -halfW + bevel, halfW - bevel, halfW}
	profR := [4]float64{bandThick * 0.15, bandThick, bandThick, bandThick * 0.15}

	ringPts := make([][][3]float64, 4)
	for k := 0; k < 4; k++ {
		ringPts[k] = make([][3]float64, sides+1)
		c := mwrhnAdd3(f.p, mwrhnScale3(f.t, profZ[k]))
		for j := 0; j <= sides; j++ {
			theta := float64(j) * 2.0 * math.Pi / float64(sides)
			mult := 1.0
			if shapeFn != nil {
				mult = shapeFn(theta)
			}
			rad := f.r*mult + profR[k]
			dir := mwrhnAdd3(mwrhnScale3(f.n, math.Cos(theta)), mwrhnScale3(f.b, math.Sin(theta)))
			ringPts[k][j] = mwrhnAdd3(c, mwrhnScale3(dir, rad))
		}
	}

	base := uint32(len(dst.pos))
	for k := 0; k < 4; k++ {
		v := float64(k) / 3.0
		for j := 0; j <= sides; j++ {
			uTex := float64(j) / float64(sides)
			jPrev := (j - 1 + sides) % sides
			jNext := (j + 1) % sides
			dTheta := mwrhnSub3(ringPts[k][jNext], ringPts[k][jPrev])
			var dK [3]float64
			switch k {
			case 0:
				dK = mwrhnSub3(ringPts[1][j], ringPts[0][j])
			case 3:
				dK = mwrhnSub3(ringPts[3][j], ringPts[2][j])
			default:
				dK = mwrhnSub3(ringPts[k+1][j], ringPts[k-1][j])
			}
			nrm := mwrhnNorm3(mwrhnCross3(dTheta, dK))
			dst.addVert(ringPts[k][j], nrm, uTex, v)
		}
	}
	stride := uint32(sides + 1)
	for k := 0; k < 3; k++ {
		for j := 0; j < sides; j++ {
			a := base + uint32(k)*stride + uint32(j)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			dst.addQuad(a, c, d, e)
		}
	}

	if rivetCount > 0 {
		rivetR := math.Max(bandThick*0.65, bandWidth*0.14)
		for i := 0; i < rivetCount; i++ {
			theta := float64(i) * 2.0 * math.Pi / float64(rivetCount)
			mult := 1.0
			if shapeFn != nil {
				mult = shapeFn(theta)
			}
			dir := mwrhnAdd3(mwrhnScale3(f.n, math.Cos(theta)), mwrhnScale3(f.b, math.Sin(theta)))
			pos := mwrhnAdd3(f.p, mwrhnScale3(dir, f.r*mult+bandThick*0.92))
			dst.addSphere(pos, rivetR, 8, 6)
		}
	}
}

// mwrhnAddMouthpiece adds a turned flared mouthpiece cup aligned to frames[0] pointing along -t.
func mwrhnAddMouthpiece(dst *mwrhnBuilder, f mwrhnFrame, cupRadius, length float64, sides int) {
	back := mwrhnScale3(f.t, -1)
	// Collar neck -> narrow throat -> flared lip rim.
	p0 := f.p
	p1 := mwrhnAdd3(f.p, mwrhnScale3(back, length*0.42))
	p2 := mwrhnAdd3(f.p, mwrhnScale3(back, length*0.85))
	p3 := mwrhnAdd3(f.p, mwrhnScale3(back, length))

	rBase := f.r * 1.12
	rNeck := math.Max(f.r*0.72, cupRadius*0.45)
	dst.addCylinder(p0, p1, rBase, rNeck, sides, true, false)
	dst.addCylinder(p1, p2, rNeck, cupRadius, sides, false, false)
	dst.addCylinder(p2, p3, cupRadius, cupRadius*0.92, sides, false, true)
}

// mwrhnAddTorusFrame adds a torus centered at center with its ring lying in the (uAxis, vAxis) plane.
func (b *mwrhnBuilder) addTorusFrame(center, uAxis, vAxis [3]float64, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	wAxis := mwrhnNorm3(mwrhnCross3(uAxis, vAxis))
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mwrhnAdd3(mwrhnScale3(uAxis, ct), mwrhnScale3(vAxis, st))
		ringCenter := mwrhnAdd3(center, mwrhnScale3(radDir, majorR))
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mwrhnNorm3(mwrhnAdd3(mwrhnScale3(radDir, cp), mwrhnScale3(wAxis, sp)))
			pos := mwrhnAdd3(ringCenter, mwrhnScale3(nrm, minorR))
			b.addVert(pos, nrm, u, v)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, c, d, e)
		}
	}
}

// mwrhnAddLeatherStrap builds a flat, smooth catenary leather sling strap between p0 and p1.
func mwrhnAddLeatherStrap(dst *mwrhnBuilder, p0, p1 [3]float64, sag, strapWidth, strapThick float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	pts := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		p := mwrhnLerp3(p0, p1, t)
		p[1] -= 4.0 * t * (1.0 - t) * sag
		pts[i] = p
	}
	for i := 0; i < segs; i++ {
		a, c := pts[i], pts[i+1]
		seg := mwrhnSub3(c, a)
		segLen := mwrhnLen3(seg)
		if segLen < 1e-6 {
			continue
		}
		mid := mwrhnLerp3(a, c, 0.5)
		dir := mwrhnScale3(seg, 1.0/segLen)
		// Orient flat strap ribbon with width along Z and thickness perpendicular to tangent.
		yaw := math.Atan2(-dir[2], dir[0])
		pitch := math.Asin(math.Max(-1.0, math.Min(1.0, dir[1])))
		dst.addTiltedBox(mid, [3]float64{segLen * 1.06, strapThick, strapWidth}, 0, yaw, pitch)
	}
}

// mwrhnAddChain builds an interlocking metal link chain hanging in a catenary between p0 and p1.
func mwrhnAddChain(dst *mwrhnBuilder, p0, p1 [3]float64, sag, linkR, wireR float64, links int) {
	if links < 4 {
		links = 4
	}
	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		p := mwrhnLerp3(p0, p1, t)
		p[1] -= 4.0 * t * (1.0 - t) * sag

		t0 := float64(i) / float64(links)
		t1 := float64(i+1) / float64(links)
		q0 := mwrhnLerp3(p0, p1, t0)
		q0[1] -= 4.0 * t0 * (1.0 - t0) * sag
		q1 := mwrhnLerp3(p0, p1, t1)
		q1[1] -= 4.0 * t1 * (1.0 - t1) * sag
		tan := mwrhnNorm3(mwrhnSub3(q1, q0))

		ref := [3]float64{0, 0, 1}
		if math.Abs(mwrhnDot3(tan, ref)) > 0.9 {
			ref = [3]float64{0, 1, 0}
		}
		uA := mwrhnNorm3(mwrhnCross3(tan, ref))
		vA := mwrhnNorm3(mwrhnCross3(tan, uA))
		if i%2 == 0 {
			dst.addTorusFrame(p, tan, uA, linkR, wireR, 10, 6)
		} else {
			dst.addTorusFrame(p, tan, vA, linkR, wireR, 10, 6)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Norse Curved Aurochs Warhorn on Carved Oak X-Frame Cradle
// ---------------------------------------------------------------------------

func mwrhnBuildNorse(s *mwrhnSlots, opts mwrhnOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseLift := H * 0.36
	if !opts.Stand {
		baseLift = H * 0.16
	}
	ridgePhase := rng.Float64() * 2.0 * math.Pi

	// Organic sweeping aurochs horn centerline: left-back mouthpiece dipping low,
	// then sweeping forward-right and rising into a wide acoustic bell.
	posFn := func(t float64) [3]float64 {
		x := -W*0.46 + W*0.92*t
		dip := math.Sin(t*math.Pi) * (-H * 0.24)
		rise := math.Pow(t, 1.85) * (H * 0.44)
		tipLift := math.Pow(1.0-t, 2.2) * (H * 0.20)
		y := baseLift + dip + rise + tipLift
		z := -D*0.18*math.Cos(t*math.Pi) + D*0.10*math.Sin(t*math.Pi*1.5)
		return [3]float64{x, y, z}
	}
	minDim := math.Min(W, H)
	radFn := func(t float64) float64 {
		rMouth := minDim * 0.026
		rBell := minDim * 0.175
		return rMouth + (rBell-rMouth)*math.Pow(t, 1.48)
	}
	shapeFn := func(u, theta float64) float64 {
		// Subtle organic ovality and longitudinal growth ridges.
		oval := 1.0 + 0.06*math.Cos(2.0*theta+0.4*u)
		ridge := 1.0 + 0.018*math.Sin(u*38.0+ridgePhase)*(1.0-0.5*u)
		return oval * ridge
	}

	steps := 44
	sides := 24
	splitIdx := 10 // t ~ 0.227 charcoal tip transitions to pale ivory bone
	frames := mwrhnSampleCurve(steps, posFn, radFn)

	// Charcoal blackened tip + pale ivory curved horn body.
	mwrhnLoftHorn(&s.hornTip, frames, 0, splitIdx, sides, 1.0, shapeFn, false)
	mwrhnLoftHorn(&s.horn, frames, splitIdx, steps, sides, 1.0, shapeFn, false)

	// Rolled bell rim (bronze ferrule lip) and deep dark inner bore.
	wallThick := minDim * 0.014
	mwrhnAddBellLipAndBore(&s.metal, &s.hornTip, frames, int(float64(steps)*0.62), sides, wallThick, shapeFn)

	// Flared bronze mouthpiece cup at t = 0.
	mwrhnAddMouthpiece(&s.metal, frames[0], minDim*0.036, minDim*0.068, 16)

	// Leather grip wrap near the mouthpiece collar.
	for i := 0; i < 4; i++ {
		u := 0.07 + float64(i)*0.024
		f := mwrhnFrameAt(frames, u)
		mwrhnAddFerruleBand(&s.accent, f, W*0.018, minDim*0.008, 16, 0, func(th float64) float64 { return shapeFn(u, th) })
	}

	// 4 riveted bronze knotwork ferrule bands.
	bandUs := [4]float64{0.23, 0.48, 0.74, 0.96}
	bandWidths := [4]float64{W * 0.042, W * 0.052, W * 0.058, W * 0.048}
	bandRivets := [4]int{8, 10, 12, 14}
	for i, u := range bandUs {
		f := mwrhnFrameAt(frames, u)
		th := minDim * (0.010 + 0.002*float64(i))
		mwrhnAddFerruleBand(&s.metal, f, bandWidths[i], th, sides, bandRivets[i], func(theta float64) float64 { return shapeFn(u, theta) })
	}

	// Twin forged iron suspension rings attached to bands at u=0.25 and u=0.75.
	ringA := mwrhnFrameAt(frames, 0.25)
	ringB := mwrhnFrameAt(frames, 0.75)
	lugOffsetA := [3]float64{0, -(ringA.r + minDim*0.024), 0}
	lugOffsetB := [3]float64{0, -(ringB.r + minDim*0.026), 0}
	pRingA := mwrhnAdd3(ringA.p, lugOffsetA)
	pRingB := mwrhnAdd3(ringB.p, lugOffsetB)

	s.iron.addCylinder(ringA.p, pRingA, minDim*0.010, minDim*0.010, 8, true, true)
	s.iron.addCylinder(ringB.p, pRingB, minDim*0.011, minDim*0.011, 8, true, true)
	ringR := minDim * 0.036
	ringWire := minDim * 0.009
	s.iron.addTorusFrame(pRingA, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, ringR, ringWire, 14, 8)
	s.iron.addTorusFrame(pRingB, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, ringR, ringWire, 14, 8)

	// Hanging oiled leather sling strap draped between the two iron rings.
	strapSag := H * 0.16
	if !opts.Stand {
		strapSag = H * 0.08
	}
	strapP0 := [3]float64{pRingA[0], pRingA[1] - ringR, pRingA[2]}
	strapP1 := [3]float64{pRingB[0], pRingB[1] - ringR, pRingB[2]}
	mwrhnAddLeatherStrap(&s.strap, strapP0, strapP1, strapSag, minDim*0.042, minDim*0.008, 18)

	// Bronze buckle at the midpoint of the sling strap.
	midStrap := mwrhnLerp3(strapP0, strapP1, 0.5)
	midStrap[1] -= strapSag
	s.metal.addBox(midStrap, [3]float64{minDim * 0.055, minDim * 0.018, minDim * 0.058}, 0)

	// Optional carved oak X-frame trestle cradle stand.
	if opts.Stand {
		mwrhnBuildNorseStand(s, frames, W, D, H)
	}
}

func mwrhnBuildNorseStand(s *mwrhnSlots, frames []mwrhnFrame, W, D, H float64) {
	uLeft, uRight := 0.32, 0.68
	fL := mwrhnFrameAt(frames, uLeft)
	fR := mwrhnFrameAt(frames, uRight)
	standTopL := fL.p[1] - fL.r*0.92
	standTopR := fR.p[1] - fR.r*0.92
	floorY := 0.0
	beamT := math.Min(W, H) * 0.055
	footHalfZ := D * 0.44

	for _, side := range []struct {
		x, z, topY, hornR float64
	}{
		{fL.p[0], fL.p[2], standTopL, fL.r},
		{fR.p[0], fR.p[2], standTopR, fR.r},
	} {
		// Broad chamfered oak foot runner resting on y = 0.
		s.stand.addBox([3]float64{side.x, floorY + beamT*0.45, side.z}, [3]float64{beamT * 1.45, beamT * 0.9, footHalfZ * 2.0}, 0)
		// Crossed X-frame oak legs rising from foot runner to support the curved horn.
		legTopY := side.topY + side.hornR*0.65
		pFrontBot := [3]float64{side.x, floorY + beamT*0.7, side.z + footHalfZ*0.78}
		pBackBot := [3]float64{side.x, floorY + beamT*0.7, side.z - footHalfZ*0.78}
		pFrontTop := [3]float64{side.x, legTopY, side.z - side.hornR*1.08}
		pBackTop := [3]float64{side.x, legTopY, side.z + side.hornR*1.08}

		mwrhnAddTimberBeam(&s.stand, pFrontBot, pFrontTop, beamT*1.05, beamT*0.85)
		mwrhnAddTimberBeam(&s.stand, pBackBot, pBackTop, beamT*1.05, beamT*0.85)

		// Leather cradle cushion pads lining the V-notch where the horn sits.
		padL := [3]float64{side.x, side.topY + side.hornR*0.18, side.z - side.hornR*0.58}
		padR := [3]float64{side.x, side.topY + side.hornR*0.18, side.z + side.hornR*0.58}
		s.accent.addTiltedBox(padL, [3]float64{beamT * 1.15, beamT * 0.28, side.hornR * 0.85}, 0.58, 0, 0)
		s.accent.addTiltedBox(padR, [3]float64{beamT * 1.15, beamT * 0.28, side.hornR * 0.85}, -0.58, 0, 0)

		// Charred oak peg at the X-intersection.
		crossY := floorY + (side.topY-floorY)*0.54
		s.accent.addCylinder(
			[3]float64{side.x - beamT*0.82, crossY, side.z},
			[3]float64{side.x + beamT*0.82, crossY, side.z},
			beamT*0.24, beamT*0.24, 8, true, true,
		)
	}

	// Mortised lower oak stretcher rail joining the two X-trestles with protruding pegs.
	railY := floorY + math.Min(standTopL, standTopR)*0.36
	pRailL := [3]float64{fL.p[0] - beamT*1.1, railY, (fL.p[2] + fR.p[2]) * 0.5}
	pRailR := [3]float64{fR.p[0] + beamT*1.1, railY, (fL.p[2] + fR.p[2]) * 0.5}
	mwrhnAddTimberBeam(&s.stand, pRailL, pRailR, beamT*0.95, beamT*0.75)

	for _, px := range []float64{fL.p[0] - beamT*0.85, fR.p[0] + beamT*0.85} {
		s.accent.addBox([3]float64{px, railY, (fL.p[2] + fR.p[2]) * 0.5}, [3]float64{beamT * 0.28, beamT * 1.35, beamT * 0.35}, 0)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Gilded Royal Brass Signal Horn on Velvet-Lined Mahogany Stand
// ---------------------------------------------------------------------------

func mwrhnBuildRoyal(s *mwrhnSlots, opts mwrhnOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseLift := H * 0.56
	if !opts.Stand {
		baseLift = H * 0.28
	}
	bannerWave := rng.Float64() * math.Pi

	// Elegant long ceremonial royal signal horn with subtle upward S-flare into a dramatic bell.
	posFn := func(t float64) [3]float64 {
		x := -W*0.48 + W*0.96*t
		y := baseLift + H*0.06*math.Sin(t*math.Pi*1.15) + H*0.18*math.Pow(t, 2.4)
		z := D * 0.04 * math.Sin(t*math.Pi)
		return [3]float64{x, y, z}
	}
	minDim := math.Min(W, H)
	radFn := func(t float64) float64 {
		rLead := minDim * 0.022
		rMid := minDim * 0.056
		rBell := minDim * 0.235
		return rLead + (rMid-rLead)*math.Pow(t, 0.85) + (rBell-rMid)*math.Pow(t, 4.4)
	}

	steps := 48
	sides := 28
	frames := mwrhnSampleCurve(steps, posFn, radFn)

	// Silver leadpipe collar at t in [0, 0.10], gleaming royal brass horn body for [0.10, 1.0].
	silverSplit := 5
	mwrhnLoftHorn(&s.hornTip, frames, 0, silverSplit, sides, 1.0, nil, false)
	mwrhnLoftHorn(&s.horn, frames, silverSplit, steps, sides, 1.0, nil, false)

	// Silver rolled bell rim + dark reflective inner bell throat.
	wallThick := minDim * 0.011
	mwrhnAddBellLipAndBore(&s.hornTip, &s.hornTip, frames, int(float64(steps)*0.66), sides, wallThick, nil)

	// Turned silver mouthpiece cup.
	mwrhnAddMouthpiece(&s.hornTip, frames[0], minDim*0.036, minDim*0.075, 18)

	// Gilded royal gold filigree bands & turned decorative knops.
	bandUs := [5]float64{0.11, 0.32, 0.54, 0.76, 0.94}
	bandWs := [5]float64{W * 0.024, W * 0.030, W * 0.034, W * 0.038, W * 0.032}
	for i, u := range bandUs {
		f := mwrhnFrameAt(frames, u)
		mwrhnAddFerruleBand(&s.metal, f, bandWs[i], minDim*0.009, sides, 10+i*2, nil)
	}

	// Ornamental spherical pommel knop near the leadpipe grip.
	fKnop := mwrhnFrameAt(frames, 0.22)
	s.metal.addSphere(fKnop.p, fKnop.r*1.65, 14, 10)

	// Braided silver-steel suspension chain draped between ornamental lugs.
	fLugA := mwrhnFrameAt(frames, 0.20)
	fLugB := mwrhnFrameAt(frames, 0.72)
	pLugA := [3]float64{fLugA.p[0], fLugA.p[1] - fLugA.r - minDim*0.022, fLugA.p[2] + minDim*0.015}
	pLugB := [3]float64{fLugB.p[0], fLugB.p[1] - fLugB.r - minDim*0.024, fLugB.p[2] + minDim*0.015}
	s.metal.addTorusFrame(pLugA, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, minDim*0.022, minDim*0.006, 12, 6)
	s.metal.addTorusFrame(pLugB, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, minDim*0.022, minDim*0.006, 12, 6)
	mwrhnAddChain(&s.iron, pLugA, pLugB, H*0.14, minDim*0.014, minDim*0.0045, 16)

	// Crimson silk heraldic tassel banner hanging beneath the mid-horn bell.
	fBanL := mwrhnFrameAt(frames, 0.36)
	fBanR := mwrhnFrameAt(frames, 0.70)
	barY := math.Min(fBanL.p[1]-fBanL.r, fBanR.p[1]-fBanR.r) - minDim*0.032
	barZ := (fBanL.p[2] + fBanR.p[2]) * 0.5
	barL := [3]float64{fBanL.p[0], barY, barZ}
	barR := [3]float64{fBanR.p[0], barY, barZ}
	s.metal.addCylinder(barL, barR, minDim*0.009, minDim*0.009, 10, true, true)
	s.metal.addSphere(barL, minDim*0.016, 10, 8)
	s.metal.addSphere(barR, minDim*0.016, 10, 8)
	// Twin hanging silver links from horn bands to crossbar.
	s.iron.addCylinder([3]float64{fBanL.p[0], fBanL.p[1] - fBanL.r, barZ}, barL, minDim*0.005, minDim*0.005, 8, true, true)
	s.iron.addCylinder([3]float64{fBanR.p[0], fBanR.p[1] - fBanR.r, barZ}, barR, minDim*0.005, minDim*0.005, 8, true, true)

	// Undulating swallowtail crimson silk banner cloth with gold embroidery & tassels.
	banW := fBanR.p[0] - fBanL.p[0]
	banH := H * 0.34
	if !opts.Stand {
		banH = H * 0.24
	}
	banCols := 12
	banRows := 10
	banThick := minDim * 0.007
	for r := 0; r < banRows; r++ {
		v0 := float64(r) / float64(banRows)
		v1 := float64(r+1) / float64(banRows)
		vm := 0.5 * (v0 + v1)
		for c := 0; c < banCols; c++ {
			u0 := float64(c) / float64(banCols)
			u1 := float64(c+1) / float64(banCols)
			um := 0.5 * (u0 + u1)
			// Swallowtail V-notch cutout at bottom center.
			notchDepth := 0.28 * (1.0 - math.Abs(2.0*um-1.0))
			if vm > 1.0-notchDepth {
				continue
			}
			cx := barL[0] + um*banW
			cy := barY - vm*banH
			cz := barZ + math.Sin(um*math.Pi*2.0+bannerWave)*minDim*0.022*vm
			cellW := (banW / float64(banCols)) * 1.04
			cellH := (banH / float64(banRows)) * 1.04
			s.strap.addBox([3]float64{cx, cy, cz}, [3]float64{cellW, cellH, banThick}, 0)
		}
	}

	// Gold heraldic crest diamond on both faces of the banner.
	crestCenter := [3]float64{(barL[0] + barR[0]) * 0.5, barY - banH*0.42, barZ}
	s.metal.addTiltedBox(crestCenter, [3]float64{banW * 0.22, banW * 0.22, banThick * 2.2}, 0, 0, math.Pi*0.25)

	// Gold silk tassels hanging from the two swallowtail corners and center.
	tasselPts := [][3]float64{
		{barL[0] + banW*0.06, barY - banH*0.98, barZ},
		{barR[0] - banW*0.06, barY - banH*0.98, barZ},
		{(barL[0] + barR[0]) * 0.5, barY - banH*0.72, barZ},
	}
	for _, tp := range tasselPts {
		s.accent.addSphere(tp, minDim*0.016, 10, 8)
		s.accent.addCylinder(tp, [3]float64{tp[0], tp[1] - minDim*0.075, tp[2]}, minDim*0.008, minDim*0.020, 10, true, true)
	}

	// Optional velvet-lined mahogany ceremonial display stand.
	if opts.Stand {
		mwrhnBuildRoyalStand(s, frames, W, D, H)
	}
}

func mwrhnBuildRoyalStand(s *mwrhnSlots, frames []mwrhnFrame, W, D, H float64) {
	fL := mwrhnFrameAt(frames, 0.26)
	fR := mwrhnFrameAt(frames, 0.78)
	minDim := math.Min(W, H)

	baseW := (fR.p[0] - fL.p[0]) * 1.38
	baseD := D * 0.86
	baseCX := (fL.p[0] + fR.p[0]) * 0.5
	baseCZ := (fL.p[2] + fR.p[2]) * 0.5
	footH := H * 0.045
	plinthH := H * 0.075

	// 4 turned mahogany bun feet grounded at y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := baseCX + sx*baseW*0.42
			fz := baseCZ + sz*baseD*0.36
			s.stand.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, footH, fz}, minDim*0.048, minDim*0.036, 12, true, true)
		}
	}

	// Two-tier beveled mahogany plinth with inlaid royal gold trim band.
	s.stand.addBox([3]float64{baseCX, footH + plinthH*0.35, baseCZ}, [3]float64{baseW, plinthH * 0.70, baseD}, 0)
	s.metal.addBox([3]float64{baseCX, footH + plinthH*0.72, baseCZ}, [3]float64{baseW * 0.94, plinthH * 0.14, baseD * 0.92}, 0)
	s.stand.addBox([3]float64{baseCX, footH + plinthH*0.92, baseCZ}, [3]float64{baseW * 0.88, plinthH * 0.36, baseD * 0.84}, 0)

	plinthTopY := footH + plinthH*1.10

	// Twin turned mahogany baluster columns rising to velvet-lined U-cradles.
	for _, f := range []mwrhnFrame{fL, fR} {
		cradleBotY := f.p[1] - f.r*1.08
		colH := math.Max(0.06, cradleBotY-plinthTopY)
		colR := minDim * 0.032

		// Turned baluster profile via lathe.
		profile := [][2]float64{
			{colR * 1.45, 0},
			{colR * 1.35, colH * 0.10},
			{colR * 0.85, colH * 0.25},
			{colR * 1.25, colH * 0.50},
			{colR * 0.78, colH * 0.78},
			{colR * 1.20, colH * 0.92},
			{colR * 1.05, colH},
		}
		s.stand.addLathe(profile, 14, [3]float64{f.p[0], plinthTopY, f.p[2]})

		// Gold collar ring at the base and neck of each column.
		s.metal.addCylinder([3]float64{f.p[0], plinthTopY, f.p[2]}, [3]float64{f.p[0], plinthTopY + colH*0.07, f.p[2]}, colR*1.52, colR*1.48, 14, true, true)
		s.metal.addCylinder([3]float64{f.p[0], cradleBotY - colH*0.07, f.p[2]}, [3]float64{f.p[0], cradleBotY, f.p[2]}, colR*1.28, colR*1.32, 14, true, true)

		// Curved U-shaped mahogany cradle yoke + plush velvet cushion lining.
		yokeR := f.r + minDim*0.028
		yokeThick := minDim * 0.022
		yokeSegs := 10
		for k := 0; k < yokeSegs; k++ {
			a0 := -math.Pi*0.72 + float64(k)*math.Pi*1.44/float64(yokeSegs)
			a1 := -math.Pi*0.72 + float64(k+1)*math.Pi*1.44/float64(yokeSegs)
			p0 := [3]float64{f.p[0], f.p[1] - math.Cos(a0)*yokeR, f.p[2] + math.Sin(a0)*yokeR}
			p1 := [3]float64{f.p[0], f.p[1] - math.Cos(a1)*yokeR, f.p[2] + math.Sin(a1)*yokeR}
			s.stand.addCylinder(p0, p1, yokeThick, yokeThick, 8, k == 0, k == yokeSegs-1)

			// Inner velvet pad lining the yoke.
			padR := f.r + minDim*0.010
			q0 := [3]float64{f.p[0], f.p[1] - math.Cos(a0)*padR, f.p[2] + math.Sin(a0)*padR}
			q1 := [3]float64{f.p[0], f.p[1] - math.Cos(a1)*padR, f.p[2] + math.Sin(a1)*padR}
			s.accent.addCylinder(q0, q1, yokeThick*0.65, yokeThick*0.65, 8, k == 0, k == yokeSegs-1)
		}
	}

	// Lower stretcher rail connecting the two columns.
	barY := plinthTopY + (fL.p[1]-fL.r-plinthTopY)*0.28
	s.stand.addCylinder([3]float64{fL.p[0], barY, baseCZ}, [3]float64{fR.p[0], barY, baseCZ}, minDim*0.020, minDim*0.020, 12, true, true)
}

// ---------------------------------------------------------------------------
// Style 3: Monumental Dwarven Runic Mountain Watchtower Warhorn
// ---------------------------------------------------------------------------

func mwrhnBuildDwarven(s *mwrhnSlots, opts mwrhnOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	baseLift := H * 0.44
	if !opts.Stand {
		baseLift = H * 0.24
	}
	_ = rng.Float64() // consume deterministic seed stream consistently

	// Colossal angular mountain watchtower warhorn sweeping upward from a thick
	// blowing throat into a massive booming faceted bell.
	posFn := func(t float64) [3]float64 {
		x := -W*0.44 + W*0.88*t
		y := baseLift + H*0.08*t + H*0.36*math.Pow(t, 2.05) - H*0.08*math.Sin(t*math.Pi)
		z := 0.0
		return [3]float64{x, y, z}
	}
	minDim := math.Min(W, H)
	radFn := func(t float64) float64 {
		rMouth := minDim * 0.048
		rBell := minDim * 0.265
		return rMouth + (rBell-rMouth)*math.Pow(t, 1.55)
	}
	// Faceted octagonal cross-section with crisp beveled ridges.
	shapeFn := func(u, theta float64) float64 {
		return 1.0 + 0.045*math.Cos(8.0*theta)
	}

	steps := 36
	sides := 8 // bold dwarven octagonal facets
	frames := mwrhnSampleCurve(steps, posFn, radFn)

	// Main colossal faceted dark-bronze warhorn body.
	mwrhnLoftHorn(&s.horn, frames, 0, steps, sides, 1.0, shapeFn, false)

	// Heavy beveled gold bell rim + deep dark acoustic bore.
	wallThick := minDim * 0.024
	mwrhnAddBellLipAndBore(&s.metal, &s.hornTip, frames, int(float64(steps)*0.55), sides, wallThick, shapeFn)

	// Massive stepped bronze-and-gold dwarven mouthpiece collar.
	mwrhnAddMouthpiece(&s.metal, frames[0], minDim*0.068, minDim*0.105, 8)

	// Studded leather acoustic damper wrap around the lower throat.
	for i := 0; i < 3; i++ {
		u := 0.08 + float64(i)*0.032
		f := mwrhnFrameAt(frames, u)
		mwrhnAddFerruleBand(&s.strap, f, W*0.028, minDim*0.012, 8, 8, func(th float64) float64 { return shapeFn(u, th) })
	}

	// 5 heavy dwarven gold runic ferrule bands with recessed glowing runic inlay strips.
	bandUs := [5]float64{0.20, 0.42, 0.64, 0.84, 0.96}
	for i, u := range bandUs {
		f := mwrhnFrameAt(frames, u)
		bw := W * (0.044 + 0.005*float64(i))
		bt := minDim * 0.018
		mwrhnAddFerruleBand(&s.metal, f, bw, bt, 8, 8, func(th float64) float64 { return shapeFn(u, th) })
		// Runic golden inlay band centered inside each gold ferrule.
		mwrhnAddFerruleBand(&s.accent, f, bw*0.36, bt*1.12, 8, 0, func(th float64) float64 { return shapeFn(u, th) })
	}

	// Longitudinal forged black iron reinforcing spines along top & bottom ridges.
	for _, theta := range []float64{0.0, math.Pi, math.Pi * 0.5, -math.Pi * 0.5} {
		for i := 4; i < steps-2; i += 2 {
			f0, f1 := frames[i], frames[i+2]
			u0 := float64(i) / float64(steps)
			u1 := float64(i+2) / float64(steps)
			d0 := mwrhnAdd3(mwrhnScale3(f0.n, math.Cos(theta)), mwrhnScale3(f0.b, math.Sin(theta)))
			d1 := mwrhnAdd3(mwrhnScale3(f1.n, math.Cos(theta)), mwrhnScale3(f1.b, math.Sin(theta)))
			p0 := mwrhnAdd3(f0.p, mwrhnScale3(d0, f0.r*shapeFn(u0, theta)+minDim*0.012))
			p1 := mwrhnAdd3(f1.p, mwrhnScale3(d1, f1.r*shapeFn(u1, theta)+minDim*0.012))
			s.iron.addCylinder(p0, p1, minDim*0.014, minDim*0.014, 6, i == 4, i+2 >= steps-2)
		}
	}

	// Side forged iron shackles & heavy anchor chains.
	fShackleA := mwrhnFrameAt(frames, 0.34)
	fShackleB := mwrhnFrameAt(frames, 0.78)
	for _, sz := range []float64{-1.0, 1.0} {
		pA := [3]float64{fShackleA.p[0], fShackleA.p[1], sz * (fShackleA.r + minDim*0.030)}
		pB := [3]float64{fShackleB.p[0], fShackleB.p[1], sz * (fShackleB.r + minDim*0.034)}
		s.iron.addTorusFrame(pA, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, minDim*0.036, minDim*0.011, 10, 6)
		s.iron.addTorusFrame(pB, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, minDim*0.042, minDim*0.012, 10, 6)
		mwrhnAddChain(&s.iron, pA, pB, H*0.14, minDim*0.022, minDim*0.008, 12)
	}

	// Optional stepped runic granite pedestal with forged iron bracing.
	if opts.Stand {
		mwrhnBuildDwarvenStand(s, frames, W, D, H)
	}
}

func mwrhnBuildDwarvenStand(s *mwrhnSlots, frames []mwrhnFrame, W, D, H float64) {
	fL := mwrhnFrameAt(frames, 0.28)
	fR := mwrhnFrameAt(frames, 0.72)
	minDim := math.Min(W, H)

	pedW := W * 0.78
	pedD := D * 0.92
	pedCX := (fL.p[0] + fR.p[0]) * 0.5
	tier1H := H * 0.10
	tier2H := H * 0.11
	tier3H := H * 0.09

	// 3-tier stepped monumental granite foundation plinth grounded at y = 0.
	s.stand.addBox([3]float64{pedCX, tier1H * 0.5, 0}, [3]float64{pedW, tier1H, pedD}, 0)
	s.stand.addBox([3]float64{pedCX, tier1H + tier2H*0.5, 0}, [3]float64{pedW * 0.88, tier2H, pedD * 0.86}, 0)
	s.stand.addBox([3]float64{pedCX, tier1H + tier2H + tier3H*0.5, 0}, [3]float64{pedW * 0.76, tier3H, pedD * 0.74}, 0)

	plinthTopY := tier1H + tier2H + tier3H

	// Recessed golden runic inlay panels on the front and back faces of tier 2.
	inlayY := tier1H + tier2H*0.5
	for _, sz := range []float64{-1.0, 1.0} {
		zFace := sz * (pedD*0.43 + 0.004)
		s.metal.addBox([3]float64{pedCX, inlayY, zFace}, [3]float64{pedW * 0.68, tier2H * 0.58, minDim * 0.016}, 0)
		// Runic geometric inlay bars inside the gold frame.
		for k := -2; k <= 2; k++ {
			rx := pedCX + float64(k)*pedW*0.12
			s.accent.addBox([3]float64{rx, inlayY, zFace + sz*minDim*0.009}, [3]float64{pedW * 0.026, tier2H * 0.36, minDim * 0.010}, 0)
			s.accent.addTiltedBox([3]float64{rx, inlayY, zFace + sz*minDim*0.009}, [3]float64{pedW * 0.055, tier2H * 0.10, minDim * 0.010}, 0, 0, 0.55)
		}
	}

	// Twin stepped granite buttress piers rising to cradle the colossal horn,
	// reinforced by forged iron saddle clamps and diagonal A-frame struts.
	for _, f := range []mwrhnFrame{fL, fR} {
		pierTopY := math.Max(plinthTopY+H*0.08, f.p[1]-f.r*0.92)
		pierH := pierTopY - plinthTopY
		pierW := minDim * 0.16
		pierD := f.r*2.15 + minDim*0.10

		// Stepped granite pier shaft.
		s.stand.addBox([3]float64{f.p[0], plinthTopY + pierH*0.5, 0}, [3]float64{pierW, pierH, pierD}, 0)
		// Corner gold trim plates on the pier.
		s.metal.addBox([3]float64{f.p[0], plinthTopY + pierH*0.5, 0}, [3]float64{pierW * 1.06, pierH * 0.14, pierD * 1.04}, 0)

		// Forged iron saddle brackets cradling the horn's octagonal lower facets.
		for _, sz := range []float64{-1.0, 1.0} {
			pBase := [3]float64{f.p[0], plinthTopY + minDim*0.02, sz * pedD * 0.36}
			pTop := [3]float64{f.p[0], f.p[1] - f.r*0.15, sz * (f.r + minDim*0.03)}
			mwrhnAddTimberBeam(&s.iron, pBase, pTop, minDim*0.045, minDim*0.045)

			// Forged iron corner bolt plate at pier base.
			s.iron.addBox([3]float64{f.p[0], plinthTopY + minDim*0.03, sz * pedD * 0.36}, [3]float64{pierW * 0.9, minDim * 0.05, minDim * 0.09}, 0)
		}

		// Heavy forged iron cradle collar wrapping underneath the horn.
		s.iron.addBox([3]float64{f.p[0], pierTopY + minDim*0.025, 0}, [3]float64{pierW * 1.15, minDim * 0.05, pierD * 1.06}, 0)
	}

	// Central forged iron X-brace between the two granite piers.
	pBL := [3]float64{fL.p[0], plinthTopY + minDim*0.04, 0}
	pBR := [3]float64{fR.p[0], plinthTopY + minDim*0.04, 0}
	pTL := [3]float64{fL.p[0], math.Max(plinthTopY+H*0.08, fL.p[1]-fL.r*1.0), 0}
	pTR := [3]float64{fR.p[0], math.Max(plinthTopY+H*0.08, fR.p[1]-fR.r*1.0), 0}
	mwrhnAddTimberBeam(&s.iron, pBL, pTR, minDim*0.038, minDim*0.038)
	mwrhnAddTimberBeam(&s.iron, pBR, pTL, minDim*0.038, minDim*0.038)

	// Gold boss medallion at the X-brace junction.
	midX := mwrhnLerp3(pBL, pTR, 0.5)
	s.metal.addSphere(midX, minDim*0.048, 10, 8)
}

// mwrhnAddTimberBeam builds a rectangular beam connecting p0 to p1 with cross-section (w, h).
func mwrhnAddTimberBeam(dst *mwrhnBuilder, p0, p1 [3]float64, w, h float64) {
	axis := mwrhnSub3(p1, p0)
	length := mwrhnLen3(axis)
	if length < 1e-6 {
		return
	}
	dir := mwrhnScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mwrhnDot3(dir, ref)) > 0.94 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mwrhnNorm3(mwrhnCross3(ref, dir))
	vAxis := mwrhnNorm3(mwrhnCross3(dir, uAxis))

	hw, hh := w*0.5, h*0.5
	corners := [4][2]float64{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
	var q0, q1 [4][3]float64
	for i, c := range corners {
		off := mwrhnAdd3(mwrhnScale3(uAxis, c[0]), mwrhnScale3(vAxis, c[1]))
		q0[i] = mwrhnAdd3(p0, off)
		q1[i] = mwrhnAdd3(p1, off)
	}
	// 4 side faces.
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		a, b, c, d := q0[i], q0[ni], q1[ni], q1[i]
		nrm := mwrhnFaceNormal(a, b, c)
		ia := dst.addVert(a, nrm, 0, 0)
		ib := dst.addVert(b, nrm, 1, 0)
		ic := dst.addVert(c, nrm, 1, 1)
		id := dst.addVert(d, nrm, 0, 1)
		dst.addQuad(ia, ib, ic, id)
	}
	// Start and end caps.
	n0 := mwrhnScale3(dir, -1)
	i0 := dst.addVert(q0[0], n0, 0, 0)
	i1 := dst.addVert(q0[3], n0, 0, 1)
	i2 := dst.addVert(q0[2], n0, 1, 1)
	i3 := dst.addVert(q0[1], n0, 1, 0)
	dst.addQuad(i0, i1, i2, i3)

	j0 := dst.addVert(q1[0], dir, 0, 0)
	j1 := dst.addVert(q1[1], dir, 1, 0)
	j2 := dst.addVert(q1[2], dir, 1, 1)
	j3 := dst.addVert(q1[3], dir, 0, 1)
	dst.addQuad(j0, j1, j2, j3)
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (mwrhnBuilder)
// ---------------------------------------------------------------------------

type mwrhnBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mwrhnBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mwrhnNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mwrhnBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mwrhnBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mwrhnBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mwrhnBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

func (b *mwrhnBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

// addTiltedBox adds a box rotated by R_y(rotY) * R_x(rotX) * R_z(rotZ).
func (b *mwrhnBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	type faceSpec struct {
		n [3]float64
		v [4][3]float64
	}
	faces := [6]faceSpec{
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, -hz}, {-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mwrhnRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mwrhnRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mwrhnBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := [3]float64{center[0] + nx*radius, center[1] + ny*radius, center[2] + nz*radius}
			b.addVert(p, [3]float64{nx, ny, nz}, u, v)
		}
	}
	stride := uint32(slices + 1)
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mwrhnBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mwrhnSub3(p1, p0)
	length := mwrhnLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mwrhnScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mwrhnDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mwrhnNorm3(mwrhnCross3(ref, up))
	vAxis := mwrhnCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mwrhnAdd3(mwrhnScale3(uAxis, ca), mwrhnScale3(vAxis, sa))
		n := mwrhnNorm3(mwrhnAdd3(radDir, mwrhnScale3(up, slope)))
		q0 := mwrhnAdd3(p0, mwrhnScale3(radDir, r0))
		q1 := mwrhnAdd3(p1, mwrhnScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mwrhnScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mwrhnAdd3(mwrhnScale3(uAxis, ca), mwrhnScale3(vAxis, sa))
			b.addVert(mwrhnAdd3(p0, mwrhnScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := up
		cID := b.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mwrhnAdd3(mwrhnScale3(uAxis, ca), mwrhnScale3(vAxis, sa))
			b.addVert(mwrhnAdd3(p1, mwrhnScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mwrhnBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
	if len(profile) < 2 || sides < 6 {
		return
	}
	base := uint32(len(b.pos))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case j == len(profile)-1:
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		v := float64(j) / float64(len(profile)-1)
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{center[0] + ca*r, center[1] + y, center[2] + sa*r}
			n := [3]float64{ca * dy, -dr, sa * dy}
			if mwrhnLen3(n) < 1e-7 {
				n = [3]float64{ca, 0, sa}
			}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(sides + 1)
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < sides; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			b.addQuad(a, e, d, c)
		}
	}
}

// ---------------------------------------------------------------------------
// Small Vector Math Helpers
// ---------------------------------------------------------------------------

func mwrhnRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = c*x-s*y, s*x+c*y
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = c*y-s*z, s*y+c*z
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = c*x+s*z, -s*x+c*z
	}
	return [3]float64{x, y, z}
}

func mwrhnRotAxis(v, k [3]float64, ang float64) [3]float64 {
	c, s := math.Cos(ang), math.Sin(ang)
	kv := mwrhnCross3(k, v)
	kdv := mwrhnDot3(k, v)
	return [3]float64{
		v[0]*c + kv[0]*s + k[0]*kdv*(1-c),
		v[1]*c + kv[1]*s + k[1]*kdv*(1-c),
		v[2]*c + kv[2]*s + k[2]*kdv*(1-c),
	}
}

func mwrhnLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mwrhnAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mwrhnSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwrhnScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mwrhnDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mwrhnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwrhnLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mwrhnNorm3(a [3]float64) [3]float64 {
	l := mwrhnLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mwrhnFaceNormal(a, b, c [3]float64) [3]float64 {
	return mwrhnNorm3(mwrhnCross3(mwrhnSub3(b, a), mwrhnSub3(c, a)))
}

func mwrhnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
