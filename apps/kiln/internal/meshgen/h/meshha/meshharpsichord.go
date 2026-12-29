package meshha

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshharpsichordCommand = &clikit.Command{
	Name:    "meshharpsichord",
	Summary: "Generate procedural Baroque wing-shaped harpsichord GLBs (french, flemish, spinet) with propped lid, manuals, strings, and bench",
	Define:  mhrpsDefine,
}

type mhrpsResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Manuals   int        `json:"manuals"`
	Bench     bool       `json:"bench"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhrpsOptions struct {
	style   string
	width   float64
	depth   float64
	height  float64
	open    float64
	manuals int
	bench   bool
	seed    int64
}

func mhrpsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		manuals int
		bench   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", "french", "harpsichord `style`: french, flemish, or spinet")
	fs.Float64Var(&width, "width", 0, "keyboard-end case `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall case `depth` from keyboard to tail in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "closed case rim `height` above floor in meters (0 uses style default)")
	fs.Float64Var(&openAmt, "open", 0.72, "hinged lid prop `open` fraction in [0.0, 1.0]")
	fs.IntVar(&manuals, "manuals", 2, "number of keyboard `manuals` (1 or 2)")
	fs.BoolVar(&bench, "bench", true, "include matching upholstered player's bench")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for ornamental and finish variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh harpsichord takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh harpsichord needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "french", "flemish", "spinet":
		default:
			return clikit.Usagef("-style must be french, flemish, or spinet, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be in [0.0, 1.0], got %v", openAmt)
		}
		if manuals < 1 || manuals > 2 {
			return clikit.Usagef("-manuals must be 1 or 2, got %d", manuals)
		}

		opts := mhrpsOptions{
			style:   style,
			width:   width,
			depth:   depth,
			height:  height,
			open:    openAmt,
			manuals: manuals,
			bench:   bench,
			seed:    seed,
		}

		rep, err := mhrpsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshharpsichord"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, manuals=%d, bench=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Open, doc.Manuals, doc.Bench, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG & Style Configuration
// ============================================================================

type mhrpsRNG struct {
	state uint64
}

func mhrpsNewRNG(seed int64) *mhrpsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhrpsRNG{state: s}
}

func (r *mhrpsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhrpsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mhrpsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mhrpsPalette struct {
	caseColor      [3]float64
	caseRough      float64
	goldColor      [3]float64
	spruceColor    [3]float64
	lidPaintColor  [3]float64
	brassColor     [3]float64
	ebonyColor     [3]float64
	ivoryColor     [3]float64
	standColor     [3]float64
	standRough     float64
	parchmentColor [3]float64
	velvetColor    [3]float64
}

func mhrpsResolveDimensions(opts mhrpsOptions) (width, depth, height float64) {
	switch opts.style {
	case "flemish":
		width, depth, height = 0.88, 2.16, 0.90
	case "spinet":
		width, depth, height = 1.48, 0.78, 0.82
	default: // french
		width, depth, height = 0.96, 2.38, 0.92
	}
	if opts.width > 0 {
		width = opts.width
	}
	if opts.depth > 0 {
		depth = opts.depth
	}
	if opts.height > 0 {
		height = opts.height
	}
	return width, depth, height
}

func mhrpsBuildPalette(style string, rng *mhrpsRNG) mhrpsPalette {
	p := mhrpsPalette{
		goldColor:      [3]float64{0.86, 0.69, 0.24},
		spruceColor:    [3]float64{0.82, 0.69, 0.46},
		brassColor:     [3]float64{0.84, 0.68, 0.28},
		ebonyColor:     [3]float64{0.08, 0.08, 0.09},
		ivoryColor:     [3]float64{0.94, 0.91, 0.83},
		parchmentColor: [3]float64{0.93, 0.89, 0.78},
	}

	tint := rng.rangeFloat(-0.02, 0.02)
	switch style {
	case "flemish":
		// Antwerp walnut & marbled-paper interior
		p.caseColor = [3]float64{mhrpsClamp01(0.26 + tint), mhrpsClamp01(0.15 + tint*0.6), 0.09}
		p.caseRough = 0.40
		p.lidPaintColor = [3]float64{0.76, 0.71, 0.58}
		p.standColor = [3]float64{0.21, 0.12, 0.07}
		p.standRough = 0.44
		p.velvetColor = [3]float64{0.11, 0.27, 0.18}
	case "spinet":
		// Warm English parlor mahogany
		p.caseColor = [3]float64{mhrpsClamp01(0.35 + tint), mhrpsClamp01(0.14 + tint*0.5), 0.08}
		p.caseRough = 0.30
		p.lidPaintColor = [3]float64{0.64, 0.44, 0.26}
		p.standColor = [3]float64{0.31, 0.12, 0.07}
		p.standRough = 0.34
		p.velvetColor = [3]float64{0.38, 0.10, 0.14}
	default: // french
		// 18th-century Parisian crimson or turquoise lacquer
		if rng.float64() < 0.35 {
			p.caseColor = [3]float64{0.08, mhrpsClamp01(0.33 + tint), mhrpsClamp01(0.31 + tint)}
			p.velvetColor = [3]float64{0.48, 0.10, 0.12}
		} else {
			p.caseColor = [3]float64{mhrpsClamp01(0.50 + tint), 0.08, 0.10}
			p.velvetColor = [3]float64{0.44, 0.06, 0.09}
		}
		p.caseRough = 0.22
		p.lidPaintColor = [3]float64{0.46, 0.56, 0.58}
		p.standColor = [3]float64{0.18, 0.15, 0.14}
		p.standRough = 0.28
	}
	return p
}

func mhrpsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mhrpsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhrpsBuckets struct {
	caseLacquer *mhrpsSubmesh
	goldGilt    *mhrpsSubmesh
	soundboard  *mhrpsSubmesh
	lidPainting *mhrpsSubmesh
	brass       *mhrpsSubmesh
	ebony       *mhrpsSubmesh
	ivory       *mhrpsSubmesh
	standWood   *mhrpsSubmesh
	parchment   *mhrpsSubmesh
	velvet      *mhrpsSubmesh
}

func mhrpsNewBuckets() *mhrpsBuckets {
	return &mhrpsBuckets{
		caseLacquer: &mhrpsSubmesh{},
		goldGilt:    &mhrpsSubmesh{},
		soundboard:  &mhrpsSubmesh{},
		lidPainting: &mhrpsSubmesh{},
		brass:       &mhrpsSubmesh{},
		ebony:       &mhrpsSubmesh{},
		ivory:       &mhrpsSubmesh{},
		standWood:   &mhrpsSubmesh{},
		parchment:   &mhrpsSubmesh{},
		velvet:      &mhrpsSubmesh{},
	}
}

func (b *mhrpsBuckets) all() []*mhrpsSubmesh {
	return []*mhrpsSubmesh{
		b.caseLacquer, b.goldGilt, b.soundboard, b.lidPainting,
		b.brass, b.ebony, b.ivory, b.standWood, b.parchment, b.velvet,
	}
}

func mhrpsV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mhrpsV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mhrpsNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mhrpsCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func (s *mhrpsSubmesh) addVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mhrpsSubmesh) addQuadFlat(p0, p1, p2, p3 [3]float64) {
	s.addQuadFlatUV(p0, p1, p2, p3, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

func (s *mhrpsSubmesh) addQuadFlatUV(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mhrpsCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mhrpsNorm3(nx, ny, nz)
	i0 := s.addVert(mhrpsV3(p0[0], p0[1], p0[2]), n, mhrpsV2(uv0[0], uv0[1]))
	i1 := s.addVert(mhrpsV3(p1[0], p1[1], p1[2]), n, mhrpsV2(uv1[0], uv1[1]))
	i2 := s.addVert(mhrpsV3(p2[0], p2[1], p2[2]), n, mhrpsV2(uv2[0], uv2[1]))
	i3 := s.addVert(mhrpsV3(p3[0], p3[1], p3[2]), n, mhrpsV2(uv3[0], uv3[1]))
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func mhrpsRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, sn := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*sn, y*sn+z*c
	}
	if ry != 0 {
		c, sn := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*sn, -x*sn+z*c
	}
	if rz != 0 {
		c, sn := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*sn, x*sn+y*c
	}
	return x, y, z
}

func (s *mhrpsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mhrpsSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		x, y, z := mhrpsRotateXYZ(corners[i][0], corners[i][1], corners[i][2], rx, ry, rz)
		corners[i] = [3]float64{cx + x, cy + y, cz + z}
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		s.addQuadFlat(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

func (s *mhrpsSubmesh) addCylinderY(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	nySlope := dr / slopeLen
	nrSlope := height / slopeLen

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhrpsNorm3(ca*nrSlope, nySlope, sa*nrSlope)
		s.addVert(mhrpsV3(cx+ca*rBot, y0, cz+sa*rBot), n, mhrpsV2(u, 0))
		s.addVert(mhrpsV3(cx+ca*rTop, y1, cz+sa*rTop), n, mhrpsV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
	}
	if capBot && rBot > 1e-6 {
		nDown := math3d.Vec3{Y: -1}
		center := s.addVert(mhrpsV3(cx, y0, cz), nDown, mhrpsV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mhrpsV3(cx+ca*rBot, y0, cz+sa*rBot), nDown, mhrpsV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && rTop > 1e-6 {
		nUp := math3d.Vec3{Y: 1}
		center := s.addVert(mhrpsV3(cx, y1, cz), nUp, mhrpsV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mhrpsV3(cx+ca*rTop, y1, cz+sa*rTop), nUp, mhrpsV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addLatheY builds a smooth lathed solid of revolution from (y, radius) profile points.
func (s *mhrpsSubmesh) addLatheY(cx, cz float64, prof [][2]float64, segs int, capBot, capTop bool) {
	if len(prof) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(prof)-1; k++ {
		y0, r0 := prof[k][0], prof[k][1]
		y1, r1 := prof[k+1][0], prof[k+1][1]
		if y1 <= y0+1e-7 {
			continue
		}
		s.addCylinderY(cx, y0, cz, r0, r1, y1-y0, segs, k == 0 && capBot, k == len(prof)-2 && capTop)
	}
}

// addTubeSegment builds a capped cylindrical rod between two 3D points.
func (s *mhrpsSubmesh) addTubeSegment(a, b [3]float64, rA, rB float64, segs int) {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Pick a non-parallel up vector to construct orthonormal basis (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mhrpsCross(refX, refY, refZ, ax, ay, az)
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx, vy, vz := mhrpsCross(ax, ay, az, ux, uy, uz)

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		n := mhrpsNorm3(rx, ry, rz)
		s.addVert(mhrpsV3(a[0]+rx*rA, a[1]+ry*rA, a[2]+rz*rA), n, mhrpsV2(t, 0))
		s.addVert(mhrpsV3(b[0]+rx*rB, b[1]+ry*rB, b[2]+rz*rB), n, mhrpsV2(t, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}
}

// mhrpsTransformSubmesh applies an arbitrary point+normal transform to vertices from startIdx onward.
func (s *mhrpsSubmesh) transformFrom(startIdx int, fn func(x, y, z float64) (float64, float64, float64), fnNorm func(x, y, z float64) (float64, float64, float64)) {
	for i := startIdx; i < len(s.positions); i++ {
		p := s.positions[i]
		px, py, pz := fn(float64(p.X), float64(p.Y), float64(p.Z))
		s.positions[i] = mhrpsV3(px, py, pz)
		n := s.normals[i]
		nx, ny, nz := fnNorm(float64(n.X), float64(n.Y), float64(n.Z))
		s.normals[i] = mhrpsNorm3(nx, ny, nz)
	}
}

// ============================================================================
// Harpsichord Wing Planform (Z-Monotone Strips)
// ============================================================================

type mhrpsSlice struct {
	z  float64
	xL float64
	xR float64
}

type mhrpsPlan struct {
	style      string
	width      float64
	depth      float64
	height     float64
	zFront     float64
	zKeyBack   float64
	zTail      float64
	xSpine     float64
	xCheek     float64
	yCaseBot   float64
	yCaseTop   float64
	ySound     float64
	wallThick  float64
	floorThick float64
	slices     []mhrpsSlice // ordered from zFront (descending) to zTail
}

func mhrpsBuildPlan(opts mhrpsOptions, width, depth, height float64) mhrpsPlan {
	caseHeight := 0.25
	if opts.style == "spinet" {
		caseHeight = 0.20
	} else if opts.style == "flemish" {
		caseHeight = 0.24
	}
	if caseHeight > height*0.42 {
		caseHeight = height * 0.42
	}

	yCaseTop := height
	yCaseBot := height - caseHeight
	floorThick := 0.024
	wallThick := 0.022
	if opts.style == "spinet" {
		wallThick = 0.018
	}
	ySound := yCaseTop - caseHeight*0.36

	// Place keyboard front at +Z so the instrument is well-centered around origin.
	zFront := depth * 0.42
	zTail := zFront - depth
	keyWellDepth := 0.24
	if opts.manuals == 2 {
		keyWellDepth = 0.30
	}
	if opts.style == "spinet" {
		keyWellDepth = 0.20
		if opts.manuals == 2 {
			keyWellDepth = 0.25
		}
	}
	if keyWellDepth > depth*0.38 {
		keyWellDepth = depth * 0.38
	}
	zKeyBack := zFront - keyWellDepth

	xSpine := -width * 0.5
	xCheek := width * 0.5

	p := mhrpsPlan{
		style:      opts.style,
		width:      width,
		depth:      depth,
		height:     height,
		zFront:     zFront,
		zKeyBack:   zKeyBack,
		zTail:      zTail,
		xSpine:     xSpine,
		xCheek:     xCheek,
		yCaseBot:   yCaseBot,
		yCaseTop:   yCaseTop,
		ySound:     ySound,
		wallThick:  wallThick,
		floorThick: floorThick,
	}

	// Build monotone Z slices from zFront to zTail.
	const nCurve = 18
	if opts.style == "spinet" {
		// Compact angled bentside parlor spinet:
		// straight spine on -X, wide keyboard + sweeping right wing tapering to rear tail.
		cheekEndZ := zFront - depth*0.30
		p.slices = append(p.slices,
			mhrpsSlice{z: zFront, xL: xSpine, xR: xCheek * 0.65},
			mhrpsSlice{z: cheekEndZ, xL: xSpine, xR: xCheek},
		)
		for i := 1; i <= nCurve; i++ {
			t := float64(i) / float64(nCurve)
			z := cheekEndZ + t*(zTail-cheekEndZ)
			// Concave sweeping bentside from xCheek down to narrow tail.
			curve := math.Pow(1.0-t, 1.55)
			xR := xSpine + 0.18*width + (xCheek-(xSpine+0.18*width))*curve
			p.slices = append(p.slices, mhrpsSlice{z: z, xL: xSpine, xR: xR})
		}
	} else {
		// Classic French or Flemish grand wing harpsichord:
		// straight spine along -X, straight treble cheek, concave exponential bentside, angled tail.
		cheekFrac := 0.27
		if opts.style == "flemish" {
			cheekFrac = 0.24
		}
		zCheekEnd := zFront - depth*cheekFrac
		zTailCorner := zTail + depth*0.10
		xTailRight := xSpine + width*0.29
		if opts.style == "flemish" {
			xTailRight = xSpine + width*0.33
		}

		p.slices = append(p.slices,
			mhrpsSlice{z: zFront, xL: xSpine, xR: xCheek},
			mhrpsSlice{z: zCheekEnd, xL: xSpine, xR: xCheek},
		)
		for i := 1; i <= nCurve; i++ {
			t := float64(i) / float64(nCurve)
			z := zCheekEnd + t*(zTailCorner-zCheekEnd)
			// Authentic Baroque concave S-curve bentside.
			curve := math.Pow(1.0-t, 1.85)
			if opts.style == "flemish" {
				curve = math.Pow(1.0-t, 1.65)
			}
			xR := xTailRight + (xCheek-xTailRight)*curve
			p.slices = append(p.slices, mhrpsSlice{z: z, xL: xSpine, xR: xR})
		}
		// Angled tail bevel to spine tip.
		p.slices = append(p.slices, mhrpsSlice{z: zTail, xL: xSpine, xR: xSpine + width*0.09})
	}

	return p
}

// evalXR returns the right-side bentside X coordinate at a given Z by linear interpolation.
func (p *mhrpsPlan) evalXR(z float64) float64 {
	if len(p.slices) == 0 {
		return p.xCheek
	}
	if z >= p.slices[0].z {
		return p.slices[0].xR
	}
	last := p.slices[len(p.slices)-1]
	if z <= last.z {
		return last.xR
	}
	for i := 0; i < len(p.slices)-1; i++ {
		a, b := p.slices[i], p.slices[i+1]
		if z <= a.z && z >= b.z {
			denom := a.z - b.z
			if math.Abs(denom) < 1e-9 {
				return a.xR
			}
			t := (a.z - z) / denom
			return a.xR + t*(b.xR-a.xR)
		}
	}
	return last.xR
}

// insetSlices returns slices clipped to z <= zMax and inset from the outer perimeter by margin.
func (p *mhrpsPlan) insetSlices(zMax, margin float64) []mhrpsSlice {
	var out []mhrpsSlice
	zMin := p.zTail + margin
	if zMax <= zMin+0.02 {
		return out
	}

	// Start with zMax interpolated.
	xR0 := p.evalXR(zMax) - margin
	xL0 := p.xSpine + margin
	if xR0 > xL0+0.02 {
		out = append(out, mhrpsSlice{z: zMax, xL: xL0, xR: xR0})
	}
	for _, sl := range p.slices {
		if sl.z < zMax-1e-4 && sl.z > zMin+1e-4 {
			xL := sl.xL + margin
			xR := sl.xR - margin
			if xR > xL+0.02 {
				out = append(out, mhrpsSlice{z: sl.z, xL: xL, xR: xR})
			}
		}
	}
	xRN := p.evalXR(zMin) - margin
	xLN := p.xSpine + margin
	if xRN > xLN+0.015 {
		out = append(out, mhrpsSlice{z: zMin, xL: xLN, xR: xRN})
	}
	return out
}

// mhrpsAddMonotoneSlab extrudes a Z-monotone slice list between yBot and yTop.
func mhrpsAddMonotoneSlab(s *mhrpsSubmesh, slices []mhrpsSlice, yBot, yTop float64) {
	if len(slices) < 2 || yTop <= yBot {
		return
	}
	zStart := slices[0].z
	zEnd := slices[len(slices)-1].z
	zSpan := zStart - zEnd
	if zSpan < 1e-6 {
		zSpan = 1
	}

	for i := 0; i < len(slices)-1; i++ {
		a, b := slices[i], slices[i+1]
		va := (zStart - a.z) / zSpan
		vb := (zStart - b.z) / zSpan

		// Top (+Y)
		s.addQuadFlatUV(
			[3]float64{a.xL, yTop, a.z},
			[3]float64{a.xR, yTop, a.z},
			[3]float64{b.xR, yTop, b.z},
			[3]float64{b.xL, yTop, b.z},
			[2]float64{0, va}, [2]float64{1, va}, [2]float64{1, vb}, [2]float64{0, vb},
		)
		// Bottom (-Y)
		s.addQuadFlatUV(
			[3]float64{a.xL, yBot, a.z},
			[3]float64{b.xL, yBot, b.z},
			[3]float64{b.xR, yBot, b.z},
			[3]float64{a.xR, yBot, a.z},
			[2]float64{0, va}, [2]float64{0, vb}, [2]float64{1, vb}, [2]float64{1, va},
		)
		// Left wall (spine, outward -X)
		s.addQuadFlat(
			[3]float64{b.xL, yBot, b.z},
			[3]float64{a.xL, yBot, a.z},
			[3]float64{a.xL, yTop, a.z},
			[3]float64{b.xL, yTop, b.z},
		)
		// Right wall (cheek / bentside / tail, outward +X/+Z)
		s.addQuadFlat(
			[3]float64{a.xR, yBot, a.z},
			[3]float64{b.xR, yBot, b.z},
			[3]float64{b.xR, yTop, b.z},
			[3]float64{a.xR, yTop, a.z},
		)
	}
	// Front cap (+Z)
	f := slices[0]
	s.addQuadFlat(
		[3]float64{f.xL, yBot, f.z},
		[3]float64{f.xR, yBot, f.z},
		[3]float64{f.xR, yTop, f.z},
		[3]float64{f.xL, yTop, f.z},
	)
	// Back cap (-Z)
	l := slices[len(slices)-1]
	s.addQuadFlat(
		[3]float64{l.xR, yBot, l.z},
		[3]float64{l.xL, yBot, l.z},
		[3]float64{l.xL, yTop, l.z},
		[3]float64{l.xR, yTop, l.z},
	)
}

// mhrpsAddWallRibbon builds a thick perimeter wall segment between outer and inner points (p0->p1).
func mhrpsAddWallRibbon(s *mhrpsSubmesh, x0, z0, x1, z1, yBot, yTop, thick float64, inwardSign float64) {
	dx, dz := x1-x0, z1-z0
	segLen := math.Sqrt(dx*dx + dz*dz)
	if segLen < 1e-6 {
		return
	}
	// Right-hand perpendicular in XZ
	nx := (-dz / segLen) * inwardSign
	nz := (dx / segLen) * inwardSign

	ox0, oz0 := x0, z0
	ox1, oz1 := x1, z1
	ix0, iz0 := x0+nx*thick, z0+nz*thick
	ix1, iz1 := x1+nx*thick, z1+nz*thick

	// Outer face
	if inwardSign > 0 {
		s.addQuadFlat(
			[3]float64{ox1, yBot, oz1},
			[3]float64{ox0, yBot, oz0},
			[3]float64{ox0, yTop, oz0},
			[3]float64{ox1, yTop, oz1},
		)
		// Inner face
		s.addQuadFlat(
			[3]float64{ix1, yBot, iz1},
			[3]float64{ix1, yTop, iz1},
			[3]float64{ix0, yTop, iz0},
			[3]float64{ix0, yBot, iz0},
		)
		// Top rim
		s.addQuadFlat(
			[3]float64{ox0, yTop, oz0},
			[3]float64{ix0, yTop, iz0},
			[3]float64{ix1, yTop, iz1},
			[3]float64{ox1, yTop, oz1},
		)
		// Bottom rim
		s.addQuadFlat(
			[3]float64{ox0, yBot, oz0},
			[3]float64{ox1, yBot, oz1},
			[3]float64{ix1, yBot, iz1},
			[3]float64{ix0, yBot, iz0},
		)
	} else {
		s.addQuadFlat(
			[3]float64{ox1, yBot, oz1},
			[3]float64{ox1, yTop, oz1},
			[3]float64{ox0, yTop, oz0},
			[3]float64{ox0, yBot, oz0},
		)
		s.addQuadFlat(
			[3]float64{ix0, yBot, iz0},
			[3]float64{ix0, yTop, iz0},
			[3]float64{ix1, yTop, iz1},
			[3]float64{ix1, yBot, iz1},
		)
		s.addQuadFlat(
			[3]float64{ox1, yTop, oz1},
			[3]float64{ix1, yTop, iz1},
			[3]float64{ix0, yTop, iz0},
			[3]float64{ox0, yTop, oz0},
		)
		s.addQuadFlat(
			[3]float64{ox1, yBot, oz1},
			[3]float64{ox0, yBot, oz0},
			[3]float64{ix0, yBot, iz0},
			[3]float64{ix1, yBot, iz1},
		)
	}
}

// ============================================================================
// Component Builders
// ============================================================================

func mhrpsAddWingCase(b *mhrpsBuckets, p mhrpsPlan) {
	// 1. Solid bottom floor slab of the wing case.
	mhrpsAddMonotoneSlab(b.caseLacquer, p.slices, p.yCaseBot, p.yCaseBot+p.floorThick)

	// 2. Perimeter walls rising from floor to rim (hollow interior for soundboard & keywell).
	yWallBot := p.yCaseBot + p.floorThick
	yWallTop := p.yCaseTop

	// Straight spine wall on -X (from zFront to zTail).
	b.caseLacquer.addBox(
		p.xSpine+p.wallThick*0.5,
		(yWallBot+yWallTop)*0.5,
		(p.zFront+p.zTail)*0.5,
		p.wallThick,
		yWallTop-yWallBot,
		p.zFront-p.zTail,
	)

	// Right-side cheek, curved bentside, and angled tail walls.
	for i := 0; i < len(p.slices)-1; i++ {
		a, c := p.slices[i], p.slices[i+1]
		mhrpsAddWallRibbon(b.caseLacquer, a.xR, a.z, c.xR, c.z, yWallBot, yWallTop, p.wallThick, -1.0)
	}

	// Tail end cap wall closing the back (-Z).
	tail := p.slices[len(p.slices)-1]
	b.caseLacquer.addBox(
		(tail.xL+tail.xR)*0.5,
		(yWallBot+yWallTop)*0.5,
		tail.z+p.wallThick*0.5,
		tail.xR-tail.xL,
		yWallTop-yWallBot,
		p.wallThick,
	)

	// Front lower keybed fascia beam (underneath the keyboards).
	keybedTop := p.yCaseBot + p.floorThick + 0.042
	frontSlice := p.slices[0]
	b.caseLacquer.addBox(
		(frontSlice.xL+frontSlice.xR)*0.5,
		(p.yCaseBot+keybedTop)*0.5,
		p.zFront-p.wallThick*0.5,
		frontSlice.xR-frontSlice.xL,
		keybedTop-p.yCaseBot,
		p.wallThick,
	)

	// 3. Gilded lower base molding & upper rim trim bands around the wing case.
	moldOut := 0.012
	moldH := 0.018
	// Spine moldings
	b.goldGilt.addBox(p.xSpine-moldOut*0.5, p.yCaseBot+moldH*0.5, (p.zFront+p.zTail)*0.5, moldOut, moldH, p.zFront-p.zTail+moldOut)
	b.goldGilt.addBox(p.xSpine-moldOut*0.4, p.yCaseTop-moldH*0.4, (p.zFront+p.zTail)*0.5, moldOut*0.8, moldH*0.75, p.zFront-p.zTail+moldOut)
	// Front moldings
	b.goldGilt.addBox((frontSlice.xL+frontSlice.xR)*0.5, p.yCaseBot+moldH*0.5, p.zFront+moldOut*0.5, frontSlice.xR-frontSlice.xL+moldOut*2, moldH, moldOut)
	// Right cheek + bentside + tail moldings
	for i := 0; i < len(p.slices)-1; i++ {
		a, c := p.slices[i], p.slices[i+1]
		mhrpsAddWallRibbon(b.goldGilt, a.xR, a.z, c.xR, c.z, p.yCaseBot, p.yCaseBot+moldH, moldOut, 1.0)
		mhrpsAddWallRibbon(b.goldGilt, a.xR, a.z, c.xR, c.z, p.yCaseTop-moldH*0.75, p.yCaseTop, moldOut*0.8, 1.0)
	}
	// Decorative gilded panel frame along the straight spine side.
	panelLen := (p.zFront - p.zTail) * 0.78
	panelZ := (p.zFront + p.zTail) * 0.5
	panelY := (p.yCaseBot + p.yCaseTop) * 0.5
	panelH := (p.yCaseTop - p.yCaseBot) * 0.56
	b.goldGilt.addBox(p.xSpine-0.004, panelY+panelH*0.5, panelZ, 0.006, 0.010, panelLen)
	b.goldGilt.addBox(p.xSpine-0.004, panelY-panelH*0.5, panelZ, 0.006, 0.010, panelLen)
	b.goldGilt.addBox(p.xSpine-0.004, panelY, panelZ+panelLen*0.5, 0.006, panelH, 0.010)
	b.goldGilt.addBox(p.xSpine-0.004, panelY, panelZ-panelLen*0.5, 0.006, panelH, 0.010)

	// 4. Recessed spruce soundboard inside the wing cavity.
	sbSlices := p.insetSlices(p.zKeyBack-0.08, p.wallThick*0.9)
	mhrpsAddMonotoneSlab(b.soundboard, sbSlices, p.ySound-0.014, p.ySound)

	// 5. Wrestplank (tuning pinblock) between keywell back and soundboard.
	wrestZ0 := p.zKeyBack
	wrestZ1 := p.zKeyBack - 0.14
	wrestXR := p.evalXR((wrestZ0+wrestZ1)*0.5) - p.wallThick
	wrestXL := p.xSpine + p.wallThick
	wrestW := wrestXR - wrestXL
	if wrestW > 0.05 {
		b.soundboard.addBox((wrestXL+wrestXR)*0.5, p.ySound+0.010, (wrestZ0+wrestZ1)*0.5, wrestW, 0.026, wrestZ0-wrestZ1)
		// Nameboard rising behind the keyboard manuals.
		nameH := p.yCaseTop - (p.yCaseBot + p.floorThick + 0.04)
		b.caseLacquer.addBox((wrestXL+wrestXR)*0.5, p.yCaseTop-nameH*0.42, p.zKeyBack+0.008, wrestW, nameH*0.64, 0.016)
		b.goldGilt.addBox((wrestXL+wrestXR)*0.5, p.yCaseTop-0.024, p.zKeyBack+0.018, wrestW*0.92, 0.014, 0.006)
	}
}

func mhrpsAddStringsAndRose(b *mhrpsBuckets, p mhrpsPlan, rng *mhrpsRNG) {
	wrestXL := p.xSpine + p.wallThick + 0.03
	wrestXR := p.evalXR(p.zKeyBack-0.05) - p.wallThick - 0.03
	if wrestXR <= wrestXL+0.08 {
		return
	}

	yPinBase := p.ySound + 0.023
	yString := p.ySound + 0.030
	zPinFront := p.zKeyBack - 0.035
	zNut := p.zKeyBack - 0.115

	// Nut strip on wrestplank.
	b.ebony.addBox((wrestXL+wrestXR)*0.5, p.ySound+0.026, zNut, wrestXR-wrestXL, 0.010, 0.012)

	// Jackrail spanning across the string choir with gilded end caps & register knobs.
	zJack := p.zKeyBack - 0.165
	jackXR := p.evalXR(zJack) - p.wallThick
	jackXL := p.xSpine + p.wallThick
	b.ebony.addBox((jackXL+jackXR)*0.5, yString+0.024, zJack, jackXR-jackXL, 0.018, 0.036)
	b.goldGilt.addBox((jackXL+jackXR)*0.5, yString+0.034, zJack, (jackXR-jackXL)*0.96, 0.005, 0.014)
	// Brass register stop knobs protruding at the treble cheek.
	for k := 0; k < 2; k++ {
		kz := zJack + float64(k)*0.022 - 0.011
		b.brass.addCylinderY(jackXR-0.015, yString+0.033, kz, 0.007, 0.009, 0.018, 10, true, true)
	}

	// Curved soundboard bridge & taut brass strings.
	nStrings := 30
	if p.style == "spinet" {
		nStrings = 22
	}
	var prevBridge [3]float64
	hasPrevBridge := false

	for i := 0; i < nStrings; i++ {
		t := float64(i) / float64(nStrings-1) // 0 = bass (spine), 1 = treble (cheek)
		sx := wrestXL + t*(wrestXR-wrestXL)

		// Find hitchpin Z along the bentside/tail for this string X.
		zHitch := mhrpsFindBackZForX(p, sx) + p.wallThick + 0.035
		if zHitch > zNut-0.12 {
			continue
		}

		// Two staggered rows of brass tuning pins on the wrestplank.
		zPin := zPinFront - float64(i%2)*0.024
		b.brass.addCylinderY(sx, yPinBase, zPin, 0.0032, 0.0032, 0.020, 6, false, true)

		// Bridge position sits ~72% of the way from nut to hitchpin, creating the classic S-curve.
		zBridge := zNut + (zHitch-zNut)*(0.68+0.06*math.Sin(t*math.Pi))
		bridgePt := [3]float64{sx, p.ySound + 0.016, zBridge}
		if hasPrevBridge {
			b.ebony.addTubeSegment(prevBridge, bridgePt, 0.0065, 0.0065, 6)
		}
		prevBridge = bridgePt
		hasPrevBridge = true

		// Hitchpin at the bentside rail.
		b.brass.addCylinderY(sx, p.ySound, zHitch, 0.0026, 0.0026, 0.016, 6, false, true)

		// Taut brass string (bass slightly thicker than treble).
		strR := 0.0016 - 0.0005*t
		b.brass.addTubeSegment([3]float64{sx, yString, zPin}, [3]float64{sx, yString - 0.004, zBridge}, strR, strR, 5)
		b.brass.addTubeSegment([3]float64{sx, yString - 0.004, zBridge}, [3]float64{sx, yString - 0.012, zHitch}, strR, strR, 5)
	}

	// Carved gilded soundboard rose medallion.
	roseZ := p.zKeyBack - (p.zKeyBack-p.zTail)*0.30
	roseXL := p.xSpine + p.wallThick
	roseXR := p.evalXR(roseZ) - p.wallThick
	if roseXR-roseXL > 0.22 {
		roseX := roseXL + (roseXR-roseXL)*0.44 + rng.rangeFloat(-0.015, 0.015)
		roseR := math.Min(0.062, (roseXR-roseXL)*0.16)
		// Dark sound-hole disc underneath.
		b.ebony.addCylinderY(roseX, p.ySound-0.001, roseZ, roseR*0.86, roseR*0.86, 0.004, 18, false, true)
		// Concentric gilded rose rings.
		b.goldGilt.addCylinderY(roseX, p.ySound+0.002, roseZ, roseR, roseR*0.92, 0.005, 20, false, true)
		b.goldGilt.addCylinderY(roseX, p.ySound+0.005, roseZ, roseR*0.36, roseR*0.28, 0.005, 14, false, true)
		// 8 radial Baroque filigree spokes.
		for k := 0; k < 8; k++ {
			ang := float64(k) * math.Pi / 4.0
			p0 := [3]float64{roseX + math.Cos(ang)*roseR*0.22, p.ySound + 0.006, roseZ + math.Sin(ang)*roseR*0.22}
			p1 := [3]float64{roseX + math.Cos(ang)*roseR*0.92, p.ySound + 0.006, roseZ + math.Sin(ang)*roseR*0.92}
			b.goldGilt.addTubeSegment(p0, p1, 0.0032, 0.0025, 6)
		}
	}
}

// mhrpsFindBackZForX returns the rearmost Z inside the case where x <= xR(z).
func mhrpsFindBackZForX(p mhrpsPlan, x float64) float64 {
	for i := 0; i < len(p.slices)-1; i++ {
		a, c := p.slices[i], p.slices[i+1]
		if x <= a.xR && x >= c.xR {
			denom := a.xR - c.xR
			if math.Abs(denom) < 1e-9 {
				return c.z
			}
			t := (a.xR - x) / denom
			return a.z + t*(c.z-a.z)
		}
	}
	return p.zTail
}

func mhrpsAddManuals(b *mhrpsBuckets, p mhrpsPlan, opts mhrpsOptions) {
	frontSlice := p.slices[0]
	wellXL := frontSlice.xL + p.wallThick + 0.025
	wellXR := frontSlice.xR - p.wallThick - 0.025
	if opts.style == "spinet" {
		// Spinet keyboard sits nicely across the left-center of the front.
		wellXR = math.Min(wellXR, wellXL+p.width*0.58)
	}
	wellW := wellXR - wellXL
	if wellW < 0.25 {
		return
	}

	// Decorative carved keycheeks flanking the keyboard well.
	cheekH := p.yCaseTop - (p.yCaseBot + p.floorThick + 0.03)
	cheekD := p.zFront - p.zKeyBack
	b.caseLacquer.addBox(wellXL-0.014, p.yCaseBot+p.floorThick+0.03+cheekH*0.38, p.zKeyBack+cheekD*0.5, 0.026, cheekH*0.76, cheekD)
	b.caseLacquer.addBox(wellXR+0.014, p.yCaseBot+p.floorThick+0.03+cheekH*0.38, p.zKeyBack+cheekD*0.5, 0.026, cheekH*0.76, cheekD)
	b.ivory.addBox(wellXL-0.014, p.yCaseBot+p.floorThick+0.03+cheekH*0.77, p.zKeyBack+cheekD*0.5, 0.020, 0.008, cheekD*0.92)
	b.ivory.addBox(wellXR+0.014, p.yCaseBot+p.floorThick+0.03+cheekH*0.77, p.zKeyBack+cheekD*0.5, 0.020, 0.008, cheekD*0.92)

	// Build 1 or 2 reverse-color Baroque manuals (ebony naturals, ivory sharps).
	nNaturals := 34
	if opts.style == "spinet" {
		nNaturals = 28
	}
	keyPitch := wellW / float64(nNaturals)
	natW := keyPitch * 0.88
	sharpW := keyPitch * 0.54
	natLen := 0.118
	sharpLen := 0.074

	baseKeyY := p.yCaseBot + p.floorThick + 0.052
	lowerZFront := p.zFront - 0.018

	for m := 0; m < opts.manuals; m++ {
		ky := baseKeyY + float64(m)*0.044
		kzFront := lowerZFront - float64(m)*0.095
		kzCenter := kzFront - natLen*0.5

		// Wooden keyframe bed beneath the keys.
		b.ebony.addBox((wellXL+wellXR)*0.5, ky-0.012, kzCenter, wellW, 0.012, natLen+0.01)

		for k := 0; k < nNaturals; k++ {
			kx := wellXL + (float64(k)+0.5)*keyPitch
			// Ebony natural key.
			b.ebony.addBox(kx, ky, kzCenter, natW, 0.014, natLen)
			// Carved ivory arcade keyfront cap.
			b.ivory.addBox(kx, ky, kzFront+0.0015, natW*0.86, 0.012, 0.003)

			// Ivory sharp key (omitted after E and B in 7-note octave pattern).
			noteInOct := k % 7
			if k < nNaturals-1 && noteInOct != 2 && noteInOct != 6 {
				sx := wellXL + float64(k+1)*keyPitch
				szCenter := kzFront - natLen + sharpLen*0.5 + 0.006
				b.ivory.addBox(sx, ky+0.011, szCenter, sharpW, 0.012, sharpLen)
			}
		}

		// Gilded divider rail between lower and upper manual.
		if m == 0 && opts.manuals == 2 {
			b.goldGilt.addBox((wellXL+wellXR)*0.5, ky+0.022, kzFront-natLen-0.004, wellW, 0.010, 0.008)
		}
	}

	// Spinet folding key-flap hinged at the front edge of the keywell.
	if opts.style == "spinet" {
		flapH := 0.085
		flapAngle := -opts.open * 1.45 // swings downward/forward out of the way when open
		pivY := p.yCaseBot + p.floorThick + 0.04
		pivZ := p.zFront
		start := len(b.caseLacquer.positions)
		b.caseLacquer.addBox((wellXL+wellXR)*0.5, pivY+flapH*0.5, pivZ+0.008, wellW+0.04, flapH, 0.014)
		b.caseLacquer.transformFrom(start,
			func(x, y, z float64) (float64, float64, float64) {
				ry, rz := y-pivY, z-pivZ
				c, sn := math.Cos(flapAngle), math.Sin(flapAngle)
				return x, pivY + ry*c - rz*sn, pivZ + ry*sn + rz*c
			},
			func(nx, ny, nz float64) (float64, float64, float64) {
				c, sn := math.Cos(flapAngle), math.Sin(flapAngle)
				return nx, ny*c - nz*sn, ny*sn + nz*c
			},
		)
	}
}

func mhrpsAddLidAndProp(b *mhrpsBuckets, p mhrpsPlan, openAmt float64) {
	lidThick := 0.018
	yLidBot := p.yCaseTop
	yLidTop := p.yCaseTop + lidThick

	// Lid hinges along the straight spine edge (x = p.xSpine, y = p.yCaseTop).
	// Rotation angle around -Z axis swings +X upward (+Y).
	maxAngle := 0.76 // ~43.5 degrees fully propped
	if p.style == "spinet" {
		maxAngle = 0.68
	}
	angle := openAmt * maxAngle
	ca, sa := math.Cos(angle), math.Sin(angle)

	rotPt := func(x, y, z float64) (float64, float64, float64) {
		dx := x - p.xSpine
		dy := y - p.yCaseTop
		return p.xSpine + dx*ca - dy*sa, p.yCaseTop + dx*sa + dy*ca, z
	}
	rotNrm := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*ca - ny*sa, nx*sa + ny*ca, nz
	}

	// Main wing lid slab.
	startCase := len(b.caseLacquer.positions)
	mhrpsAddMonotoneSlab(b.caseLacquer, p.slices, yLidBot, yLidTop)
	b.caseLacquer.transformFrom(startCase, rotPt, rotNrm)

	// Painted Baroque interior panel inset on the underside of the lid.
	paintSlices := p.insetSlices(p.zFront-0.04, 0.045)
	startPaint := len(b.lidPainting.positions)
	mhrpsAddMonotoneSlab(b.lidPainting, paintSlices, yLidBot-0.003, yLidBot+0.002)
	b.lidPainting.transformFrom(startPaint, rotPt, rotNrm)

	// Gilded border moldings on the lid outer rim & underside frame.
	startGold := len(b.goldGilt.positions)
	for i := 0; i < len(p.slices)-1; i++ {
		a, c := p.slices[i], p.slices[i+1]
		mhrpsAddWallRibbon(b.goldGilt, a.xR, a.z, c.xR, c.z, yLidBot, yLidTop, 0.008, 1.0)
	}
	// Gilded interior molding frame around the lid painting.
	if len(paintSlices) >= 2 {
		f := paintSlices[0]
		b.goldGilt.addBox((f.xL+f.xR)*0.5, yLidBot-0.003, f.z, f.xR-f.xL, 0.006, 0.012)
		b.goldGilt.addBox(f.xL, yLidBot-0.003, (f.z+paintSlices[len(paintSlices)-1].z)*0.5, 0.012, 0.006, f.z-paintSlices[len(paintSlices)-1].z)
	}
	b.goldGilt.transformFrom(startGold, rotPt, rotNrm)

	// 3 Brass strap hinges along the spine edge.
	for k := 0; k < 3; k++ {
		hz := p.zFront - (p.zFront-p.zTail)*(0.18+0.30*float64(k))
		b.brass.addCylinderY(p.xSpine-0.006, p.yCaseTop-0.012, hz, 0.006, 0.006, 0.024, 8, true, true)
		b.brass.addBox(p.xSpine-0.004, p.yCaseTop-0.014, hz, 0.008, 0.028, 0.042)
	}

	// Turned wooden prop stick when lid is propped open.
	if openAmt > 0.05 {
		propZ := p.zKeyBack - (p.zKeyBack-p.zTail)*0.22
		propBaseX := p.evalXR(propZ) - p.wallThick*0.6
		// Target point on underside of lid in local coordinates before rotation.
		lidTargetLocalX := p.evalXR(propZ) - p.wallThick - 0.04
		tx, ty, tz := rotPt(lidTargetLocalX, yLidBot, propZ)
		basePt := [3]float64{propBaseX, p.yCaseTop - 0.005, propZ}
		topPt := [3]float64{tx, ty, tz}
		b.standWood.addTubeSegment(basePt, topPt, 0.010, 0.008, 10)
		// Brass ferrule tips at both ends of the prop stick.
		b.brass.addCylinderY(propBaseX, p.yCaseTop-0.010, propZ, 0.013, 0.011, 0.016, 10, true, true)
	}
}

func mhrpsAddMusicDesk(b *mhrpsBuckets, p mhrpsPlan, openAmt float64) {
	if openAmt < 0.15 {
		return
	}
	deskW := math.Min(0.44, p.width*0.48)
	deskH := 0.24
	deskX := (p.xSpine + p.xCheek) * 0.5
	if p.style == "spinet" {
		deskX = p.xSpine + p.width*0.34
	}
	deskZ := p.zKeyBack - 0.02
	deskY := p.yCaseTop + 0.004
	tilt := -0.26 // leaned back toward the soundboard

	startDesk := len(b.ebony.positions)
	// Bottom ledge supporting the sheet music.
	b.ebony.addBox(deskX, deskY+0.010, deskZ+0.016, deskW, 0.012, 0.036)
	// Outer frame rails.
	b.ebony.addBox(deskX-deskW*0.46, deskY+deskH*0.5, deskZ, 0.016, deskH, 0.012)
	b.ebony.addBox(deskX+deskW*0.46, deskY+deskH*0.5, deskZ, 0.016, deskH, 0.012)
	b.ebony.addBox(deskX, deskY+deskH, deskZ, deskW, 0.016, 0.012)
	// Decorative vertical lattice bars.
	for k := -2; k <= 2; k++ {
		bx := deskX + float64(k)*deskW*0.16
		b.ebony.addBox(bx, deskY+deskH*0.5, deskZ, 0.008, deskH*0.92, 0.008)
	}

	rotDesk := func(x, y, z float64) (float64, float64, float64) {
		dy, dz := y-deskY, z-deskZ
		c, sn := math.Cos(tilt), math.Sin(tilt)
		return x, deskY + dy*c - dz*sn, deskZ + dy*sn + dz*c
	}
	rotDeskN := func(nx, ny, nz float64) (float64, float64, float64) {
		c, sn := math.Cos(tilt), math.Sin(tilt)
		return nx, ny*c - nz*sn, ny*sn + nz*c
	}
	b.ebony.transformFrom(startDesk, rotDesk, rotDeskN)

	// Open two-page parchment sheet music resting on the desk.
	startPage := len(b.parchment.positions)
	pageW := deskW * 0.40
	pageH := deskH * 0.84
	b.parchment.addRotatedBox(deskX-pageW*0.52, deskY+0.018+pageH*0.5, deskZ+0.012, pageW, pageH, 0.004, 0, 0.08, 0)
	b.parchment.addRotatedBox(deskX+pageW*0.52, deskY+0.018+pageH*0.5, deskZ+0.012, pageW, pageH, 0.004, 0, -0.08, 0)
	b.parchment.transformFrom(startPage, rotDesk, rotDeskN)

	// Gilded music-desk crest medallion.
	startCrest := len(b.goldGilt.positions)
	b.goldGilt.addBox(deskX, deskY+deskH+0.012, deskZ+0.004, 0.055, 0.018, 0.008)
	b.goldGilt.transformFrom(startCrest, rotDesk, rotDeskN)
}

func mhrpsAddStand(b *mhrpsBuckets, p mhrpsPlan) {
	legH := p.yCaseBot
	if legH <= 0.05 {
		return
	}

	type legPos struct {
		x, z float64
	}
	var legs []legPos

	if p.style == "spinet" {
		// 4 slender tapered parlor legs.
		zF := p.zFront - 0.09
		zMid := p.zFront - p.depth*0.42
		zB := p.zTail + 0.14
		legs = []legPos{
			{p.xSpine + 0.08, zF},
			{p.evalXR(zF) - 0.09, zF},
			{p.evalXR(zMid) - 0.12, zMid},
			{p.xSpine + 0.12, zB},
		}
	} else {
		// 5 legs supporting front-left, front-right, mid-bentside, mid-spine, and tail.
		zF := p.zFront - 0.12
		zM := p.zFront - p.depth*0.48
		zB := p.zTail + 0.16
		legs = []legPos{
			{p.xSpine + 0.09, zF},
			{p.xCheek - 0.09, zF},
			{p.evalXR(zM) - 0.09, zM},
			{p.xSpine + 0.09, zM - 0.08},
			{p.xSpine + p.width*0.14, zB},
		}
	}

	// Build each leg resting cleanly at y = 0.0.
	for _, lp := range legs {
		switch p.style {
		case "flemish":
			mhrpsAddBalusterLeg(b, lp.x, lp.z, legH)
		case "spinet":
			mhrpsAddTaperedLeg(b, lp.x, lp.z, legH)
		default:
			mhrpsAddFrenchFlutedLeg(b, lp.x, lp.z, legH)
		}
	}

	// Structural apron rails underneath the case connecting the legs.
	apronY := legH - 0.045
	if apronY < 0.04 {
		apronY = legH * 0.5
	}
	if len(legs) >= 4 {
		// Front apron beam.
		mhrpsAddRailBetween(b.standWood, legs[0].x, legs[0].z, legs[1].x, legs[1].z, apronY, 0.036, 0.068)
		b.goldGilt.addBox((legs[0].x+legs[1].x)*0.5, apronY-0.036, legs[0].z+0.018, math.Abs(legs[1].x-legs[0].x)*0.94, 0.010, 0.008)
		if len(legs) == 5 {
			mhrpsAddRailBetween(b.standWood, legs[0].x, legs[0].z, legs[3].x, legs[3].z, apronY, 0.034, 0.062)
			mhrpsAddRailBetween(b.standWood, legs[3].x, legs[3].z, legs[4].x, legs[4].z, apronY, 0.034, 0.062)
			mhrpsAddRailBetween(b.standWood, legs[1].x, legs[1].z, legs[2].x, legs[2].z, apronY, 0.034, 0.062)
			mhrpsAddRailBetween(b.standWood, legs[2].x, legs[2].z, legs[4].x, legs[4].z, apronY, 0.034, 0.062)
			mhrpsAddRailBetween(b.standWood, legs[3].x, legs[3].z, legs[2].x, legs[2].z, apronY, 0.030, 0.052)
		} else {
			mhrpsAddRailBetween(b.standWood, legs[0].x, legs[0].z, legs[3].x, legs[3].z, apronY, 0.028, 0.052)
			mhrpsAddRailBetween(b.standWood, legs[1].x, legs[1].z, legs[2].x, legs[2].z, apronY, 0.028, 0.052)
			mhrpsAddRailBetween(b.standWood, legs[2].x, legs[2].z, legs[3].x, legs[3].z, apronY, 0.028, 0.052)
		}
	}

	// Flemish trestle stand includes heavy lower stretchers near the floor.
	if p.style == "flemish" && len(legs) == 5 {
		stY := math.Min(0.16, legH*0.24)
		mhrpsAddRailBetween(b.standWood, legs[0].x, legs[0].z, legs[1].x, legs[1].z, stY, 0.040, 0.038)
		mhrpsAddRailBetween(b.standWood, legs[0].x, legs[0].z, legs[3].x, legs[3].z, stY, 0.038, 0.036)
		mhrpsAddRailBetween(b.standWood, legs[3].x, legs[3].z, legs[4].x, legs[4].z, stY, 0.038, 0.036)
		mhrpsAddRailBetween(b.standWood, legs[1].x, legs[1].z, legs[2].x, legs[2].z, stY, 0.038, 0.036)
		mhrpsAddRailBetween(b.standWood, legs[2].x, legs[2].z, legs[4].x, legs[4].z, stY, 0.038, 0.036)
		mhrpsAddRailBetween(b.standWood, legs[3].x, legs[3].z, legs[2].x, legs[2].z, stY, 0.036, 0.034)
	}
}

func mhrpsAddFrenchFlutedLeg(b *mhrpsBuckets, x, z, h float64) {
	// Brass foot sabot resting at y = 0.0.
	sabotH := math.Min(0.048, h*0.10)
	b.brass.addCylinderY(x, 0, z, 0.017, 0.020, sabotH, 12, true, false)

	// Tapered fluted Baroque shaft with gilded collar rings.
	prof := [][2]float64{
		{sabotH, 0.020},
		{h * 0.14, 0.025},
		{h * 0.68, 0.033},
		{h * 0.76, 0.026},
		{h * 0.84, 0.040},
		{h * 0.92, 0.036},
		{h, 0.038},
	}
	b.standWood.addLatheY(x, z, prof, 12, false, true)
	// Gilded collar rings and capital band.
	b.goldGilt.addCylinderY(x, h*0.72, z, 0.036, 0.036, 0.014, 12, true, true)
	b.goldGilt.addCylinderY(x, h*0.86, z, 0.043, 0.041, 0.016, 12, true, true)
}

func mhrpsAddBalusterLeg(b *mhrpsBuckets, x, z, h float64) {
	// Turned bun foot resting at y = 0.0 + chunky Flemish baluster profile.
	prof := [][2]float64{
		{0.0, 0.024},
		{h * 0.05, 0.038},
		{h * 0.11, 0.026},
		{h * 0.24, 0.032},
		{h * 0.36, 0.024},
		{h * 0.56, 0.044},
		{h * 0.74, 0.030},
		{h * 0.86, 0.042},
		{h, 0.040},
	}
	b.standWood.addLatheY(x, z, prof, 14, true, true)
	// Square stretcher block at lower trestle junction.
	b.standWood.addBox(x, math.Min(0.16, h*0.24), z, 0.068, 0.068, 0.068)
}

func mhrpsAddTaperedLeg(b *mhrpsBuckets, x, z, h float64) {
	// Slender parlor leg with brass ferrule resting at y = 0.0.
	ferrH := math.Min(0.036, h*0.08)
	b.brass.addCylinderY(x, 0, z, 0.013, 0.015, ferrH, 10, true, false)
	b.standWood.addCylinderY(x, ferrH, z, 0.015, 0.029, h-ferrH, 10, false, true)
	b.goldGilt.addCylinderY(x, h-0.026, z, 0.032, 0.032, 0.012, 10, true, true)
}

func mhrpsAddRailBetween(s *mhrpsSubmesh, x0, z0, x1, z1, cy, thick, height float64) {
	dx, dz := x1-x0, z1-z0
	length := math.Sqrt(dx*dx + dz*dz)
	if length < 1e-5 {
		return
	}
	ang := math.Atan2(dx, dz)
	s.addRotatedBox((x0+x1)*0.5, cy, (z0+z1)*0.5, thick, height, length, 0, ang, 0)
}

func mhrpsAddBench(b *mhrpsBuckets, p mhrpsPlan) {
	benchW := math.Min(0.74, p.width*0.76)
	benchD := 0.34
	benchH := math.Min(0.50, p.yCaseBot*0.74)
	if benchH < 0.32 {
		benchH = 0.32
	}
	benchX := (p.xSpine + p.xCheek) * 0.5
	if p.style == "spinet" {
		benchX = p.xSpine + p.width*0.32
	}
	benchZ := p.zFront + 0.38

	apronH := 0.062
	cushH := 0.048
	legH := benchH - cushH - apronH*0.2

	hx := benchW*0.5 - 0.045
	hz := benchD*0.5 - 0.045
	corners := [4][2]float64{
		{benchX - hx, benchZ - hz},
		{benchX + hx, benchZ - hz},
		{benchX + hx, benchZ + hz},
		{benchX - hx, benchZ + hz},
	}

	for _, c := range corners {
		switch p.style {
		case "flemish":
			mhrpsAddBalusterLeg(b, c[0], c[1], legH)
		case "spinet":
			mhrpsAddTaperedLeg(b, c[0], c[1], legH)
		default:
			mhrpsAddFrenchFlutedLeg(b, c[0], c[1], legH)
		}
	}

	// Seat frame apron.
	apronY := legH - apronH*0.35
	b.standWood.addBox(benchX, apronY, benchZ, benchW, apronH, benchD)
	b.goldGilt.addBox(benchX, apronY-apronH*0.48, benchZ, benchW+0.008, 0.010, benchD+0.008)

	// Flemish bench stretcher bar.
	if p.style == "flemish" {
		stY := legH * 0.28
		b.standWood.addBox(benchX, stY, benchZ, benchW-0.09, 0.026, 0.028)
		b.standWood.addBox(benchX-hx, stY, benchZ, 0.026, 0.026, benchD-0.09)
		b.standWood.addBox(benchX+hx, stY, benchZ, 0.026, 0.026, benchD-0.09)
	}

	// Upholstered velvet cushion with beveled top crown and brass tufting studs.
	cushBot := apronY + apronH*0.5
	b.velvet.addBox(benchX, cushBot+cushH*0.42, benchZ, benchW+0.010, cushH*0.84, benchD+0.010)
	b.velvet.addBox(benchX, cushBot+cushH*0.88, benchZ, benchW-0.024, cushH*0.24, benchD-0.024)
	for k := -1; k <= 1; k++ {
		tx := benchX + float64(k)*benchW*0.26
		b.goldGilt.addCylinderY(tx, cushBot+cushH*0.95, benchZ, 0.008, 0.006, 0.006, 8, false, true)
	}
}

// ============================================================================
// Scene Assembly & GLB Export
// ============================================================================

func mhrpsBuildScene(opts mhrpsOptions) (*scenemodel.Built, mhrpsResult, error) {
	rng := mhrpsNewRNG(opts.seed)
	width, depth, height := mhrpsResolveDimensions(opts)
	pal := mhrpsBuildPalette(opts.style, rng)
	plan := mhrpsBuildPlan(opts, width, depth, height)

	b := mhrpsNewBuckets()
	mhrpsAddWingCase(b, plan)
	mhrpsAddStringsAndRose(b, plan, rng)
	mhrpsAddManuals(b, plan, opts)
	mhrpsAddLidAndProp(b, plan, opts.open)
	mhrpsAddMusicDesk(b, plan, opts.open)
	mhrpsAddStand(b, plan)
	if opts.bench {
		mhrpsAddBench(b, plan)
	}

	// Enforce exact grounding at y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, pos := range sub.positions {
			if float64(pos.Y) < minY {
				minY = float64(pos.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
	}

	vec4 := func(c [3]float64, a float64) math3d.Vec4 {
		return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(a)}
	}

	type mhrpsEntry struct {
		sub *mhrpsSubmesh
		mat scenemodel.Material
	}
	entries := []mhrpsEntry{
		{
			sub: b.caseLacquer,
			mat: scenemodel.Material{
				Name:      "case_lacquer",
				BaseColor: vec4(pal.caseColor, 1),
				Roughness: float32(pal.caseRough),
				Metallic:  0.04,
			},
		},
		{
			sub: b.goldGilt,
			mat: scenemodel.Material{
				Name:      "gold_gilt",
				BaseColor: vec4(pal.goldColor, 1),
				Roughness: 0.25,
				Metallic:  0.88,
			},
		},
		{
			sub: b.soundboard,
			mat: scenemodel.Material{
				Name:      "soundboard_spruce",
				BaseColor: vec4(pal.spruceColor, 1),
				Roughness: 0.56,
				Metallic:  0.0,
			},
		},
		{
			sub: b.lidPainting,
			mat: scenemodel.Material{
				Name:      "lid_painting",
				BaseColor: vec4(pal.lidPaintColor, 1),
				Roughness: 0.42,
				Metallic:  0.02,
			},
		},
		{
			sub: b.brass,
			mat: scenemodel.Material{
				Name:      "brass_metal",
				BaseColor: vec4(pal.brassColor, 1),
				Roughness: 0.22,
				Metallic:  0.92,
			},
		},
		{
			sub: b.ebony,
			mat: scenemodel.Material{
				Name:      "ebony_wood",
				BaseColor: vec4(pal.ebonyColor, 1),
				Roughness: 0.34,
				Metallic:  0.0,
			},
		},
		{
			sub: b.ivory,
			mat: scenemodel.Material{
				Name:      "ivory_keys",
				BaseColor: vec4(pal.ivoryColor, 1),
				Roughness: 0.30,
				Metallic:  0.0,
			},
		},
		{
			sub: b.standWood,
			mat: scenemodel.Material{
				Name:      "stand_wood",
				BaseColor: vec4(pal.standColor, 1),
				Roughness: float32(pal.standRough),
				Metallic:  0.02,
			},
		},
		{
			sub: b.parchment,
			mat: scenemodel.Material{
				Name:      "parchment_music",
				BaseColor: vec4(pal.parchmentColor, 1),
				Roughness: 0.82,
				Metallic:  0.0,
			},
		},
		{
			sub: b.velvet,
			mat: scenemodel.Material{
				Name:      "velvet_cushion",
				BaseColor: vec4(pal.velvetColor, 1),
				Roughness: 0.88,
				Metallic:  0.0,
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
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("harpsichord")
	if err := root.AddChild(node); err != nil {
		return nil, mhrpsResult{}, fmt.Errorf("gen mesh harpsichord: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"harpsichord": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "harpsichord",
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

	rep := mhrpsResult{
		Style:     opts.style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Open:      opts.open,
		Manuals:   opts.manuals,
		Bench:     opts.bench,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhrpsCleanVec3(bMin),
		BoundsMax: mhrpsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhrpsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mhrpsWriteGLB(outPath string, opts mhrpsOptions) (mhrpsResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhrpsResult{}, errors.New("gen mesh harpsichord: output path is required")
	}
	built, rep, err := mhrpsBuildScene(opts)
	if err != nil {
		return mhrpsResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhrpsResult{}, fmt.Errorf("gen mesh harpsichord: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhrpsResult{}, fmt.Errorf("gen mesh harpsichord: mkdir: %w", err)
	}
	if err := mhrpsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhrpsResult{}, fmt.Errorf("gen mesh harpsichord: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhrpsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshharpsichord-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
