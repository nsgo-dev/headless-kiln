package meshth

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mthsStyleCinema   = "cinema"
	mthsStyleOpera    = "opera"
	mthsStyleRecliner = "recliner"

	mthsDefaultStyle = mthsStyleCinema
	mthsDefaultSeats = 3
	mthsMinSeats     = 1
	mthsMaxSeats     = 8
	mthsDefaultSeed  = int64(1)
)

var MeshtheaterseatCommand = &clikit.Command{
	Name:    "meshtheaterseat",
	Summary: "Generate procedural cinema, gilded opera-house, and VIP recliner theater seating row GLBs",
	Define:  mthsDefine,
}

type mthsOptions struct {
	Style  string
	Seats  int
	Width  float64
	Depth  float64
	Height float64
	Folded bool
	Seed   int64
}

type mthsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Seats     int        `json:"seats"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Folded    bool       `json:"folded"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mthsResult struct {
	clikit.Result
	mthsReport
}

func mthsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		seats   int
		width   float64
		depth   float64
		height  float64
		folded  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mthsDefaultStyle, "seating `style`: cinema, opera, or recliner")
	fs.IntVar(&seats, "seats", mthsDefaultSeats, "number of `seats` in the row (1..8)")
	fs.Float64Var(&width, "width", 0, "per-seat center-to-center `width` in meters (0 uses style default; 0.40..1.50)")
	fs.Float64Var(&depth, "depth", 0, "row footprint `depth` in meters (0 uses style default; 0.45..1.80)")
	fs.Float64Var(&height, "height", 0, "overall backrest `height` in meters (0 uses style default; 0.70..1.80)")
	fs.BoolVar(&folded, "folded", false, "fold flip-up seats upright (cinema/opera) or stow recliner footrests upright (recliner)")
	fs.Int64Var(&seed, "seed", mthsDefaultSeed, "deterministic PRNG `seed` for subtle upholstery and plaque variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh theaterseat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh theaterseat needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case mthsStyleCinema, mthsStyleOpera, mthsStyleRecliner:
		default:
			return clikit.Usagef("-style must be cinema, opera, or recliner, got %q", style)
		}

		if seats < mthsMinSeats || seats > mthsMaxSeats {
			return clikit.Usagef("-seats must be in [%d, %d], got %d", mthsMinSeats, mthsMaxSeats, seats)
		}

		if !mthsIsFinite(width) || (width != 0 && (width < 0.40 || width > 1.50)) {
			return clikit.Usagef("-width must be 0 or in [0.40, 1.50], got %v", width)
		}
		if !mthsIsFinite(depth) || (depth != 0 && (depth < 0.45 || depth > 1.80)) {
			return clikit.Usagef("-depth must be 0 or in [0.45, 1.80], got %v", depth)
		}
		if !mthsIsFinite(height) || (height != 0 && (height < 0.70 || height > 1.80)) {
			return clikit.Usagef("-height must be 0 or in [0.70, 1.80], got %v", height)
		}

		opts := mthsOptions{
			Style:  styleNorm,
			Seats:  seats,
			Width:  width,
			Depth:  depth,
			Height: height,
			Folded: folded,
			Seed:   seed,
		}

		rep, err := mthsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mthsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtheaterseat"},
			mthsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, seats=%d, pitch=%.2fm, depth=%.2fm, height=%.2fm, folded=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Seats, rep.Width, rep.Depth, rep.Height, rep.Folded, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mthsConfig struct {
	style  string
	seats  int
	width  float64 // per-seat center-to-center pitch
	depth  float64 // nominal seat depth
	height float64 // nominal backrest height
	folded bool
	seed   int64
}

func mthsStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case mthsStyleOpera:
		return 0.64, 0.70, 1.06
	case mthsStyleRecliner:
		return 0.86, 0.96, 1.08
	default: // cinema
		return 0.58, 0.72, 1.00
	}
}

func mthsNormalizeOptions(opts mthsOptions) (mthsConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mthsDefaultStyle
	}
	switch style {
	case mthsStyleCinema, mthsStyleOpera, mthsStyleRecliner:
	default:
		return mthsConfig{}, fmt.Errorf("gen mesh theaterseat: unsupported style %q", opts.Style)
	}

	seats := opts.Seats
	if seats == 0 {
		seats = mthsDefaultSeats
	}
	if seats < mthsMinSeats || seats > mthsMaxSeats {
		return mthsConfig{}, fmt.Errorf("gen mesh theaterseat: seats must be in [%d, %d], got %d", mthsMinSeats, mthsMaxSeats, seats)
	}

	defW, defD, defH := mthsStyleDefaults(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	if !mthsIsFinite(w) || w < 0.40 || w > 1.50 {
		return mthsConfig{}, fmt.Errorf("gen mesh theaterseat: width must be in [0.40, 1.50], got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	if !mthsIsFinite(d) || d < 0.45 || d > 1.80 {
		return mthsConfig{}, fmt.Errorf("gen mesh theaterseat: depth must be in [0.45, 1.80], got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if !mthsIsFinite(h) || h < 0.70 || h > 1.80 {
		return mthsConfig{}, fmt.Errorf("gen mesh theaterseat: height must be in [0.70, 1.80], got %v", opts.Height)
	}

	return mthsConfig{
		style:  style,
		seats:  seats,
		width:  w,
		depth:  d,
		height: h,
		folded: opts.Folded,
		seed:   opts.Seed,
	}, nil
}

// --- Geometry primitives & math helpers ---

type mthsVec3 struct {
	x, y, z float64
}

func mthsAdd(a, b mthsVec3) mthsVec3 { return mthsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mthsSub(a, b mthsVec3) mthsVec3 { return mthsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mthsMul(a mthsVec3, s float64) mthsVec3 {
	return mthsVec3{a.x * s, a.y * s, a.z * s}
}
func mthsCross(a, b mthsVec3) mthsVec3 {
	return mthsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mthsLen(a mthsVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mthsNorm(a mthsVec3) mthsVec3 {
	l := mthsLen(a)
	if l <= 1e-12 {
		return mthsVec3{0, 1, 0}
	}
	return mthsVec3{a.x / l, a.y / l, a.z / l}
}

func mthsRotX(p, pivot mthsVec3, angle float64) mthsVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	c := math.Cos(angle)
	s := math.Sin(angle)
	dy := p.y - pivot.y
	dz := p.z - pivot.z
	return mthsVec3{
		x: p.x,
		y: pivot.y + dy*c - dz*s,
		z: pivot.z + dy*s + dz*c,
	}
}

type mthsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mthsSubmesh) addVert(p, n mthsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mthsNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mthsSubmesh) addTri(a, b, c mthsVec3, ua, va, ub, vb, uc, vc float64) {
	n := mthsCross(mthsSub(b, a), mthsSub(c, a))
	if mthsLen(n) <= 1e-12 {
		return
	}
	nn := mthsNorm(n)
	i0 := s.addVert(a, nn, ua, va)
	i1 := s.addVert(b, nn, ub, vb)
	i2 := s.addVert(c, nn, uc, vc)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mthsSubmesh) addQuad(p0, p1, p2, p3 mthsVec3) {
	s.addTri(p0, p1, p2, 0, 0, 1, 0, 1, 1)
	s.addTri(p0, p2, p3, 0, 0, 1, 1, 0, 1)
}

func (s *mthsSubmesh) addQuadUV(p0, p1, p2, p3 mthsVec3, u0, v0, u1, v1 float64) {
	s.addTri(p0, p1, p2, u0, v0, u1, v0, u1, v1)
	s.addTri(p0, p2, p3, u0, v0, u1, v1, u0, v1)
}

// addBox adds an axis-aligned box with optional X-axis rotation around pivot.
func (s *mthsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64, rotX float64, pivot mthsVec3) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]mthsVec3{
		{cx - hx, cy - hy, cz - hz}, // 0: ---
		{cx + hx, cy - hy, cz - hz}, // 1: +--
		{cx + hx, cy + hy, cz - hz}, // 2: ++-
		{cx - hx, cy + hy, cz - hz}, // 3: -+-
		{cx - hx, cy - hy, cz + hz}, // 4: --+
		{cx + hx, cy - hy, cz + hz}, // 5: +-+
		{cx + hx, cy + hy, cz + hz}, // 6: +++
		{cx - hx, cy + hy, cz + hz}, // 7: -++
	}
	if math.Abs(rotX) > 1e-12 {
		for i := range corners {
			corners[i] = mthsRotX(corners[i], pivot, rotX)
		}
	}
	// +Z front
	s.addQuad(corners[4], corners[5], corners[6], corners[7])
	// -Z back
	s.addQuad(corners[1], corners[0], corners[3], corners[2])
	// +Y top
	s.addQuad(corners[7], corners[6], corners[2], corners[3])
	// -Y bottom
	s.addQuad(corners[0], corners[1], corners[5], corners[4])
	// +X right
	s.addQuad(corners[5], corners[1], corners[2], corners[6])
	// -X left
	s.addQuad(corners[0], corners[4], corners[7], corners[3])
}

// addTaperedBox adds a box whose top (y = cy + sy/2) is scaled by topScaleX/topScaleZ relative to its base.
func (s *mthsSubmesh) addTaperedBox(cx, cy, cz, sx, sy, sz, topScaleX, topScaleZ, rotX float64, pivot mthsVec3) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	tx, tz := hx*topScaleX, hz*topScaleZ
	corners := [8]mthsVec3{
		{cx - hx, cy - hy, cz - hz},
		{cx + hx, cy - hy, cz - hz},
		{cx + tx, cy + hy, cz - tz},
		{cx - tx, cy + hy, cz - tz},
		{cx - hx, cy - hy, cz + hz},
		{cx + hx, cy - hy, cz + hz},
		{cx + tx, cy + hy, cz + tz},
		{cx - tx, cy + hy, cz + tz},
	}
	if math.Abs(rotX) > 1e-12 {
		for i := range corners {
			corners[i] = mthsRotX(corners[i], pivot, rotX)
		}
	}
	s.addQuad(corners[4], corners[5], corners[6], corners[7])
	s.addQuad(corners[1], corners[0], corners[3], corners[2])
	s.addQuad(corners[7], corners[6], corners[2], corners[3])
	s.addQuad(corners[0], corners[1], corners[5], corners[4])
	s.addQuad(corners[5], corners[1], corners[2], corners[6])
	s.addQuad(corners[0], corners[4], corners[7], corners[3])
}

// addCylinderY adds a vertical cylinder along Y from y0 to y1 with radii r0 (bottom) and r1 (top).
func (s *mthsSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	bot := make([]mthsVec3, segs)
	top := make([]mthsVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mthsVec3{cx + r0*ca, y0, cz + r0*sa}
		top[i] = mthsVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuadUV(bot[i], bot[j], top[j], top[i], u0, 0, u1, 1)
	}
	if capBot && r0 > 1e-6 {
		c := mthsVec3{cx, y0, cz}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(c, bot[j], bot[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if capTop && r1 > 1e-6 {
		c := mthsVec3{cx, y1, cz}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(c, top[i], top[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// addCylinderX adds a horizontal cylinder along X from x0 to x1 centered at (cy, cz).
func (s *mthsSubmesh) addCylinderX(x0, x1, cy, cz, r float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	left := make([]mthsVec3, segs)
	right := make([]mthsVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		left[i] = mthsVec3{x0, cy + r*ca, cz + r*sa}
		right[i] = mthsVec3{x1, cy + r*ca, cz + r*sa}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuadUV(left[i], right[i], right[j], left[j], u0, 0, u1, 1)
	}
	if capEnds && r > 1e-6 {
		cL := mthsVec3{x0, cy, cz}
		cR := mthsVec3{x1, cy, cz}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(cL, left[i], left[j], 0.5, 0.5, 0, 0, 1, 0)
			s.addTri(cR, right[j], right[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

// addRingY adds a hollow cylindrical rim (cupholder ring or collar) along Y.
func (s *mthsSubmesh) addRingY(cx, y0, y1, cz, rIn, rOut float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	inBot := make([]mthsVec3, segs)
	inTop := make([]mthsVec3, segs)
	outBot := make([]mthsVec3, segs)
	outTop := make([]mthsVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		inBot[i] = mthsVec3{cx + rIn*ca, y0, cz + rIn*sa}
		inTop[i] = mthsVec3{cx + rIn*ca, y1, cz + rIn*sa}
		outBot[i] = mthsVec3{cx + rOut*ca, y0, cz + rOut*sa}
		outTop[i] = mthsVec3{cx + rOut*ca, y1, cz + rOut*sa}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outer wall
		s.addQuadUV(outBot[i], outBot[j], outTop[j], outTop[i], u0, 0, u1, 1)
		// Inner wall
		s.addQuadUV(inBot[j], inBot[i], inTop[i], inTop[j], u0, 0, u1, 1)
		// Top rim
		s.addQuadUV(outTop[i], outTop[j], inTop[j], inTop[i], u0, 0, u1, 1)
		// Bottom rim
		s.addQuadUV(inBot[i], inBot[j], outBot[j], outBot[i], u0, 0, u1, 1)
	}
}

// addSphere adds a UV sphere at (cx, cy, cz) with radii (rx, ry, rz) for tuft buttons, rivets, and finials.
func (s *mthsSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, stacks, slices int, rotX float64, pivot mthsVec3) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]mthsVec3, stacks+1)
	for st := 0; st <= stacks; st++ {
		phi := math.Pi * float64(st) / float64(stacks)
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]mthsVec3, slices)
		for sl := 0; sl < slices; sl++ {
			theta := 2 * math.Pi * float64(sl) / float64(slices)
			p := mthsVec3{
				x: cx + rx*sp*math.Cos(theta),
				y: cy + ry*cp,
				z: cz + rz*sp*math.Sin(theta),
			}
			if math.Abs(rotX) > 1e-12 {
				p = mthsRotX(p, pivot, rotX)
			}
			row[sl] = p
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)
		for sl := 0; sl < slices; sl++ {
			slNext := (sl + 1) % slices
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)
			p00 := grid[st][sl]
			p01 := grid[st][slNext]
			p11 := grid[st+1][slNext]
			p10 := grid[st+1][sl]
			if st > 0 {
				s.addTri(p00, p10, p01, u0, v0, u0, v1, u1, v0)
			}
			if st < stacks-1 {
				s.addTri(p01, p10, p11, u1, v0, u0, v1, u1, v1)
			}
		}
	}
}

// addPillowCushion builds a contoured, channel-pleated upholstered cushion with crowned top and waterfall edges.
// Channels > 1 creates subtle stitched pleats along X.
func (s *mthsSubmesh) addPillowCushion(
	cx, cy, cz, sx, sy, sz float64,
	crownY float64,
	channels int,
	rotX float64,
	pivot mthsVec3,
) {
	nx := 12
	nz := 8
	if channels > 1 {
		nx = channels * 4
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	top := make([][]mthsVec3, nx+1)
	bot := make([][]mthsVec3, nx+1)
	for ix := 0; ix <= nx; ix++ {
		u := float64(ix) / float64(nx) // 0..1
		xLocal := (u - 0.5) * sx
		edgeX := math.Sin(u * math.Pi) // 0 at edges, 1 at center
		pleat := 1.0
		if channels > 1 {
			phase := u * float64(channels) * math.Pi
			pleat = 0.72 + 0.28*math.Abs(math.Sin(phase))
		}
		top[ix] = make([]mthsVec3, nz+1)
		bot[ix] = make([]mthsVec3, nz+1)
		for iz := 0; iz <= nz; iz++ {
			v := float64(iz) / float64(nz) // 0..1
			zLocal := (v - 0.5) * sz
			edgeZ := math.Sin(v * math.Pi)
			// Waterfall slight rounding at front/back and side edges
			dome := crownY * math.Pow(edgeX, 0.55) * math.Pow(edgeZ, 0.55) * pleat
			edgeDrop := (1.0 - math.Pow(edgeX*edgeZ, 0.25)) * sy * 0.22
			yTop := cy + hy + dome - edgeDrop
			yBot := cy - hy + edgeDrop*0.35

			pT := mthsVec3{cx + xLocal, yTop, cz + zLocal}
			pB := mthsVec3{cx + xLocal, yBot, cz + zLocal}
			if math.Abs(rotX) > 1e-12 {
				pT = mthsRotX(pT, pivot, rotX)
				pB = mthsRotX(pB, pivot, rotX)
			}
			top[ix][iz] = pT
			bot[ix][iz] = pB
		}
	}

	// Top and bottom grids
	for ix := 0; ix < nx; ix++ {
		u0 := float64(ix) / float64(nx)
		u1 := float64(ix+1) / float64(nx)
		for iz := 0; iz < nz; iz++ {
			v0 := float64(iz) / float64(nz)
			v1 := float64(iz+1) / float64(nz)
			// Top face (+Y)
			s.addQuadUV(top[ix][iz+1], top[ix+1][iz+1], top[ix+1][iz], top[ix][iz], u0, v1, u1, v0)
			// Bottom face (-Y)
			s.addQuadUV(bot[ix][iz], bot[ix+1][iz], bot[ix+1][iz+1], bot[ix][iz+1], u0, v0, u1, v1)
		}
	}
	// Front (+Z, iz = nz) and Back (-Z, iz = 0) skirts
	for ix := 0; ix < nx; ix++ {
		u0 := float64(ix) / float64(nx)
		u1 := float64(ix+1) / float64(nx)
		s.addQuadUV(bot[ix][nz], bot[ix+1][nz], top[ix+1][nz], top[ix][nz], u0, 0, u1, 1)
		s.addQuadUV(bot[ix+1][0], bot[ix][0], top[ix][0], top[ix+1][0], u0, 0, u1, 1)
	}
	// Right (+X, ix = nx) and Left (-X, ix = 0) skirts
	for iz := 0; iz < nz; iz++ {
		v0 := float64(iz) / float64(nz)
		v1 := float64(iz+1) / float64(nz)
		s.addQuadUV(bot[nx][iz+1], bot[nx][iz], top[nx][iz], top[nx][iz+1], v0, 0, v1, 1)
		s.addQuadUV(bot[0][iz], bot[0][iz+1], top[0][iz+1], top[0][iz], v0, 0, v1, 1)
	}
	_ = hx
	_ = hz
}

// addCurvedBackrest builds a curved ergonomic backrest cushion or shell curving softly in X around the sitter.
func (s *mthsSubmesh) addCurvedBackrest(
	cx, yBot, yTop, cz, sx, thickness, curveDepth, bulgeZ float64,
	channels int,
	archTop float64,
	rotX float64,
	pivot mthsVec3,
) {
	nx := 12
	ny := 8
	if channels > 1 {
		nx = channels * 4
	}
	front := make([][]mthsVec3, nx+1)
	back := make([][]mthsVec3, nx+1)
	h := yTop - yBot

	for ix := 0; ix <= nx; ix++ {
		u := float64(ix) / float64(nx)
		xLocal := (u - 0.5) * sx
		// Wing wrap forward (+Z) at edges
		wing := curveDepth * math.Pow(2*u-1, 2)
		edgeX := math.Sin(u * math.Pi)
		pleat := 1.0
		if channels > 1 {
			pleat = 0.74 + 0.26*math.Abs(math.Sin(u*float64(channels)*math.Pi))
		}
		// Optional arched crest at top (opera medallion look)
		crest := archTop * math.Pow(edgeX, 0.85)

		front[ix] = make([]mthsVec3, ny+1)
		back[ix] = make([]mthsVec3, ny+1)
		for iy := 0; iy <= ny; iy++ {
			v := float64(iy) / float64(ny)
			yLocal := yBot + v*(h+crest)
			edgeY := math.Sin(v * math.Pi)
			// Lumbar contour + cushion puff forward (+Z)
			lumbar := bulgeZ * math.Pow(edgeX, 0.5) * math.Pow(edgeY, 0.5) * pleat
			zBack := cz - thickness*0.5 + wing
			zFront := cz + thickness*0.5 + wing + lumbar

			pF := mthsVec3{cx + xLocal, yLocal, zFront}
			pB := mthsVec3{cx + xLocal, yLocal, zBack}
			if math.Abs(rotX) > 1e-12 {
				pF = mthsRotX(pF, pivot, rotX)
				pB = mthsRotX(pB, pivot, rotX)
			}
			front[ix][iy] = pF
			back[ix][iy] = pB
		}
	}

	for ix := 0; ix < nx; ix++ {
		u0 := float64(ix) / float64(nx)
		u1 := float64(ix+1) / float64(nx)
		for iy := 0; iy < ny; iy++ {
			v0 := float64(iy) / float64(ny)
			v1 := float64(iy+1) / float64(ny)
			// Front (+Z)
			s.addQuadUV(front[ix][iy], front[ix+1][iy], front[ix+1][iy+1], front[ix][iy+1], u0, v0, u1, v1)
			// Back (-Z)
			s.addQuadUV(back[ix+1][iy], back[ix][iy], back[ix][iy+1], back[ix+1][iy+1], u0, v0, u1, v1)
		}
	}
	// Top and Bottom caps
	for ix := 0; ix < nx; ix++ {
		u0 := float64(ix) / float64(nx)
		u1 := float64(ix+1) / float64(nx)
		s.addQuadUV(front[ix][ny], front[ix+1][ny], back[ix+1][ny], back[ix][ny], u0, 0, u1, 1)
		s.addQuadUV(back[ix][0], back[ix+1][0], front[ix+1][0], front[ix][0], u0, 0, u1, 1)
	}
	// Side caps
	for iy := 0; iy < ny; iy++ {
		v0 := float64(iy) / float64(ny)
		v1 := float64(iy+1) / float64(ny)
		s.addQuadUV(front[nx][iy], back[nx][iy], back[nx][iy+1], front[nx][iy+1], v0, 0, v1, 1)
		s.addQuadUV(back[0][iy], front[0][iy], front[0][iy+1], back[0][iy+1], v0, 0, v1, 1)
	}
}

// addTubeSegment adds a rectangular-cross-section swept strut between p0 and p1 for scrolled brackets and scissor links.
func (s *mthsSubmesh) addTubeSegment(p0, p1 mthsVec3, wx, wy float64) {
	dir := mthsSub(p1, p0)
	l := mthsLen(dir)
	if l <= 1e-8 {
		return
	}
	d := mthsMul(dir, 1.0/l)
	up := mthsVec3{0, 1, 0}
	if math.Abs(d.y) > 0.95 {
		up = mthsVec3{0, 0, 1}
	}
	right := mthsNorm(mthsCross(d, up))
	uVec := mthsNorm(mthsCross(right, d))

	rx := mthsMul(right, wx*0.5)
	ry := mthsMul(uVec, wy*0.5)

	a0 := mthsAdd(mthsSub(p0, rx), mthsMul(ry, -1))
	a1 := mthsAdd(mthsAdd(p0, rx), mthsMul(ry, -1))
	a2 := mthsAdd(mthsAdd(p0, rx), ry)
	a3 := mthsAdd(mthsSub(p0, rx), ry)

	b0 := mthsAdd(mthsSub(p1, rx), mthsMul(ry, -1))
	b1 := mthsAdd(mthsAdd(p1, rx), mthsMul(ry, -1))
	b2 := mthsAdd(mthsAdd(p1, rx), ry)
	b3 := mthsAdd(mthsSub(p1, rx), ry)

	s.addQuad(a0, a1, b1, b0)
	s.addQuad(a1, a2, b2, b1)
	s.addQuad(a2, a3, b3, b2)
	s.addQuad(a3, b3, b0, a0)
	s.addQuad(a3, a2, a1, a0)
	s.addQuad(b0, b1, b2, b3)
}

// --- Material bucket structure ---

type mthsMaterials struct {
	upholstery *mthsSubmesh // crimson velvet / dark leather
	trim       *mthsSubmesh // stitched piping / brocade / bolster leather
	wood       *mthsSubmesh // mahogany / walnut / piano-black console
	iron       *mthsSubmesh // cast-iron standards / steel frame / hinges
	brass      *mthsSubmesh // burnished brass plaque / gilded trim / satin chrome
	emissive   *mthsSubmesh // aisle floor-guide light / ambient LED strip
}

func mthsNewMaterials() *mthsMaterials {
	return &mthsMaterials{
		upholstery: &mthsSubmesh{},
		trim:       &mthsSubmesh{},
		wood:       &mthsSubmesh{},
		iron:       &mthsSubmesh{},
		brass:      &mthsSubmesh{},
		emissive:   &mthsSubmesh{},
	}
}

// --- Style builders ---

// mthsBuildCinema builds a classic vintage red-velvet plush cinema seating row.
func mthsBuildCinema(cfg mthsConfig, rng *mthsRNG, mats *mthsMaterials) {
	pitch := cfg.width
	depth := cfg.depth
	height := cfg.height
	seats := cfg.seats

	seatY := height * 0.44
	armY := height * 0.62
	backZ := -depth * 0.30
	seatPivot := mthsVec3{0, seatY, backZ + depth*0.14}
	// When folded, the spring-loaded flip-up seat rotates ~78 degrees upright (negative X rotation lifts +Z toward +Y).
	seatTilt := -0.06 // slight ergonomic upward front tilt when down
	if cfg.folded {
		seatTilt = -1.36 // ~78 deg upright
	}
	backTilt := -0.19 // ~11 deg backward recline

	rowStart := -float64(seats) * pitch * 0.5
	stdCount := seats + 1

	// Continuous rear tie-bar linking all cast-iron stanchions
	if seats > 1 {
		mats.iron.addCylinderX(rowStart, -rowStart, height*0.20, backZ+0.05, 0.018, 10, true)
		mats.iron.addCylinderX(rowStart, -rowStart, seatY-0.05, seatPivot.z-0.03, 0.015, 10, true)
	}

	// Build cast-iron stanchions / standards & wooden armrests with recessed cupholders
	for i := 0; i < stdCount; i++ {
		sx := rowStart + float64(i)*pitch
		isLeftEnd := i == 0
		isRightEnd := i == stdCount-1
		isEnd := isLeftEnd || isRightEnd

		// Floor mounting plate with 4 hex bolt heads
		plateW := 0.09
		if isEnd {
			plateW = 0.11
		}
		plateD := depth * 0.54
		plateZ := backZ + depth*0.24
		mats.iron.addBox(sx, 0.012, plateZ, plateW, 0.024, plateD, 0, mthsVec3{})
		for _, bx := range []float64{-plateW * 0.34, plateW * 0.34} {
			for _, bz := range []float64{-plateD * 0.38, plateD * 0.38} {
				mats.brass.addCylinderY(sx+bx, 0.024, 0.034, plateZ+bz, 0.008, 0.008, 6, false, true)
			}
		}

		// Central tapered cast-iron stanchion column
		colW := 0.048
		if isEnd {
			colW = 0.058
		}
		mats.iron.addTaperedBox(sx, armY*0.5, plateZ-0.02, colW, armY-0.024, depth*0.22, 0.85, 0.72, 0, mthsVec3{})
		// Curved rear backrest support spine
		spineBot := mthsVec3{sx, armY * 0.52, backZ + 0.08}
		spineTop := mthsVec3{sx, height * 0.80, backZ - 0.03}
		mats.iron.addTubeSegment(spineBot, spineTop, colW*0.72, 0.036)

		// Sculpted art-deco cast-iron end standard panel on outer aisle ends
		if isEnd {
			outSign := -1.0
			if isRightEnd {
				outSign = 1.0
			}
			panelD := depth * 0.50
			panelH := armY - 0.04
			mats.iron.addBox(sx, 0.024+panelH*0.5, plateZ, 0.042, panelH, panelD, 0, mthsVec3{})

			// Raised scrolled relief ribs on the outer face
			faceX := sx + outSign*0.023
			for _, rIdx := range []int{-1, 0, 1} {
				rz := plateZ + float64(rIdx)*panelD*0.26
				ribH := panelH * (0.76 - 0.08*math.Abs(float64(rIdx)))
				mats.brass.addBox(faceX, 0.08+ribH*0.5, rz, 0.008, ribH, 0.014, 0, mthsVec3{})
			}
			// Scrolled top & bottom cast-iron curves
			for k := 0; k < 5; k++ {
				t0 := float64(k) / 5.0
				t1 := float64(k+1) / 5.0
				a0 := t0 * math.Pi
				a1 := t1 * math.Pi
				p0 := mthsVec3{faceX, armY*0.66 + 0.04*math.Sin(a0), plateZ - panelD*0.32 + t0*panelD*0.64}
				p1 := mthsVec3{faceX, armY*0.66 + 0.04*math.Sin(a1), plateZ - panelD*0.32 + t1*panelD*0.64}
				mats.iron.addTubeSegment(p0, p1, 0.012, 0.016)
			}

			// Brass row-number end plaque (upper outer aisle face)
			plaqueY := armY * 0.78
			plaqueZ := plateZ + panelD*0.18
			mats.brass.addBox(faceX+outSign*0.004, plaqueY, plaqueZ, 0.010, 0.075, 0.095, 0, mthsVec3{})
			// Embossed horizontal border & numeral bar on plaque
			mats.iron.addBox(faceX+outSign*0.010, plaqueY, plaqueZ, 0.004, 0.056, 0.074, 0, mthsVec3{})
			barOffset := (rng.float64() - 0.5) * 0.008
			mats.brass.addBox(faceX+outSign*0.013, plaqueY+barOffset, plaqueZ, 0.004, 0.036, 0.014, 0, mthsVec3{})
			mats.brass.addBox(faceX+outSign*0.013, plaqueY+0.012, plaqueZ+0.018, 0.004, 0.012, 0.022, 0, mthsVec3{})

			// Glowing low aisle floor-guide light with louvered cast-iron hood
			lightY := 0.14
			lightZ := plateZ + panelD*0.26
			mats.iron.addBox(faceX+outSign*0.008, lightY+0.024, lightZ, 0.024, 0.016, 0.072, 0, mthsVec3{})
			mats.iron.addBox(faceX+outSign*0.004, lightY-0.022, lightZ, 0.016, 0.012, 0.072, 0, mthsVec3{})
			mats.emissive.addBox(faceX+outSign*0.008, lightY, lightZ, 0.012, 0.036, 0.056, 0, mthsVec3{})
		}

		// Polished wooden armrest with rounded front overhang and recessed cupholder
		armW := 0.088
		armD := depth * 0.46
		armZ := plateZ + 0.03
		mats.wood.addBox(sx, armY+0.022, armZ, armW, 0.042, armD, 0, mthsVec3{})
		// Molded wooden side bevel underside
		mats.wood.addTaperedBox(sx, armY-0.006, armZ, armW*0.72, 0.018, armD*0.92, 1.25, 1.05, 0, mthsVec3{})

		// Recessed cupholder at front tip of armrest
		cupZ := armZ + armD*0.5 + 0.034
		cupY := armY + 0.004
		// Cupholder housing bracket
		mats.iron.addCylinderY(sx, cupY-0.068, cupY+0.024, cupZ, 0.040, 0.048, 16, true, false)
		// Dark recessed well lip & burnished brass rim
		mats.brass.addRingY(sx, cupY+0.022, cupY+0.036, cupZ, 0.037, 0.050, 16)
		// Connector tongue from armrest to cupholder
		mats.wood.addBox(sx, armY+0.012, cupZ-0.042, armW*0.86, 0.032, 0.055, 0, mthsVec3{})
	}

	// Build individual flip-up seats & curved stitched backrests
	for i := 0; i < seats; i++ {
		cx := rowStart + (float64(i)+0.5)*pitch
		seatW := pitch - 0.095
		seatD := depth * 0.62
		seatZ := seatPivot.z + seatD*0.42
		jitter := (rng.float64() - 0.5) * 0.004

		// Spring-loaded cast-iron hinge brackets & pivot shaft
		mats.iron.addCylinderX(cx-seatW*0.5-0.02, cx+seatW*0.5+0.02, seatPivot.y, seatPivot.z, 0.014, 10, true)
		for _, side := range []float64{-1, 1} {
			hx := cx + side*(seatW*0.5-0.012)
			mats.iron.addBox(hx, seatPivot.y-0.01, seatPivot.z+0.02, 0.018, 0.055, 0.09, seatTilt, seatPivot)
			mats.brass.addCylinderX(hx-0.014, hx+0.014, seatPivot.y, seatPivot.z, 0.019, 10, true)
		}

		// Molded wooden/pan underside seat shell
		mats.wood.addBox(cx, seatY-0.038, seatZ, seatW*0.97, 0.024, seatD*0.94, seatTilt, seatPivot)
		// Piped perimeter skirt around seat cushion
		mats.trim.addBox(cx, seatY-0.018, seatZ, seatW*0.99, 0.022, seatD*0.96, seatTilt, seatPivot)
		// Plush crimson-velvet seat cushion with channel stitching
		mats.upholstery.addPillowCushion(cx, seatY+0.034+jitter, seatZ, seatW*0.96, 0.088, seatD*0.95, 0.028, 3, seatTilt, seatPivot)

		// Curved backrest (reclined backward around lower mount pivot)
		backPivot := mthsVec3{cx, seatY + 0.06, backZ}
		backBot := seatY + 0.04
		backTop := height - 0.03
		// Polished mahogany curved rear shell
		mats.wood.addCurvedBackrest(cx, backBot, backTop, backZ-0.038, seatW*0.98, 0.026, 0.042, 0.0, 1, 0.025, backTilt, backPivot)
		// Stitched piping surround
		mats.trim.addCurvedBackrest(cx, backBot+0.01, backTop-0.005, backZ-0.015, seatW*0.97, 0.022, 0.040, 0.006, 1, 0.022, backTilt, backPivot)
		// Plush crimson-velvet front backrest pad with 3 vertical stitched channels
		mats.upholstery.addCurvedBackrest(cx, backBot+0.02, backTop-0.01, backZ+0.018, seatW*0.93, 0.062, 0.038, 0.034+jitter, 3, 0.018, backTilt, backPivot)
		// Small brass seat-number badge on top edge of backrest
		badgeP := mthsRotX(mthsVec3{cx, backTop + 0.004, backZ - 0.01}, backPivot, backTilt)
		mats.brass.addBox(badgeP.x, badgeP.y, badgeP.z, 0.056, 0.022, 0.014, backTilt, badgeP)
	}
}

// mthsBuildOpera builds opulent Victorian gilded-wood & tufted crimson-velvet opera-house gallery armchairs.
func mthsBuildOpera(cfg mthsConfig, rng *mthsRNG, mats *mthsMaterials) {
	pitch := cfg.width
	depth := cfg.depth
	height := cfg.height
	seats := cfg.seats

	seatY := height * 0.43
	armY := height * 0.63
	backZ := -depth * 0.30
	seatPivot := mthsVec3{0, seatY, backZ + depth*0.14}
	seatTilt := -0.04
	if cfg.folded {
		seatTilt = -1.32 // ~76 deg upright
	}
	backTilt := -0.15

	rowStart := -float64(seats) * pitch * 0.5

	// Low gilded bronze floor gallery tie-rail connecting the chairs
	if seats > 1 {
		mats.iron.addBox(0, 0.014, backZ+depth*0.18, float64(seats)*pitch, 0.028, 0.048, 0, mthsVec3{})
		mats.brass.addBox(0, 0.030, backZ+depth*0.18, float64(seats)*pitch, 0.008, 0.034, 0, mthsVec3{})
	}

	// Build ornate Victorian gallery frames & shared gilded scrolled armrests
	stdCount := seats + 1
	for i := 0; i < stdCount; i++ {
		sx := rowStart + float64(i)*pitch
		isLeftEnd := i == 0
		isRightEnd := i == stdCount-1
		isEnd := isLeftEnd || isRightEnd

		frontZ := backZ + depth*0.48
		rearZ := backZ + 0.02

		// Front and rear cabriole-inspired turned mahogany legs with brass claw ferrules
		for _, lz := range []float64{rearZ, frontZ} {
			// Brass floor footpad & ferrule
			mats.brass.addCylinderY(sx, 0.0, 0.022, lz, 0.028, 0.022, 12, true, true)
			mats.brass.addCylinderY(sx, 0.022, 0.075, lz, 0.018, 0.022, 12, false, true)
			// Curved lower leg shaft
			pFoot := mthsVec3{sx, 0.070, lz}
			pKnee := mthsVec3{sx, seatY * 0.56, lz + 0.018}
			pHip := mthsVec3{sx, seatY, lz}
			mats.wood.addTubeSegment(pFoot, pKnee, 0.038, 0.038)
			mats.wood.addTubeSegment(pKnee, pHip, 0.042, 0.044)
			// Gilded knee collar ring
			mats.brass.addCylinderY(sx, seatY*0.54, seatY*0.59, lz+0.016, 0.026, 0.026, 12, true, true)
		}

		// Side apron stretcher & cast-bronze under-rail
		mats.wood.addBox(sx, seatY-0.025, (rearZ+frontZ)*0.5, 0.040, 0.056, frontZ-rearZ, 0, mthsVec3{})
		mats.brass.addBox(sx, seatY-0.056, (rearZ+frontZ)*0.5, 0.024, 0.012, (frontZ-rearZ)*0.92, 0, mthsVec3{})
		mats.iron.addCylinderY(sx, 0.022, seatY-0.05, (rearZ+frontZ)*0.5, 0.014, 0.014, 10, true, true)

		// Sweeping gilded S-scroll front arm post
		armPostBot := mthsVec3{sx, seatY, frontZ - 0.01}
		armPostMid := mthsVec3{sx, (seatY + armY) * 0.52, frontZ + 0.035}
		armPostTop := mthsVec3{sx, armY, frontZ - 0.02}
		mats.wood.addTubeSegment(armPostBot, armPostMid, 0.036, 0.036)
		mats.wood.addTubeSegment(armPostMid, armPostTop, 0.034, 0.034)
		mats.brass.addSphere(sx, armPostMid.y, armPostMid.z+0.014, 0.018, 0.022, 0.018, 6, 10, 0, mthsVec3{})

		// Rear arm post rising to backrest
		mats.wood.addTubeSegment(mthsVec3{sx, seatY, rearZ}, mthsVec3{sx, armY + 0.04, rearZ - 0.02}, 0.038, 0.040)

		// Curved mahogany armrest rail + gilded front scroll finial + plush velvet armpad
		armCenterZ := (rearZ + frontZ) * 0.5
		armLen := frontZ - rearZ + 0.04
		mats.wood.addBox(sx, armY, armCenterZ, 0.072, 0.034, armLen, 0, mthsVec3{})
		mats.brass.addCylinderX(sx-0.040, sx+0.040, armY, frontZ+0.02, 0.022, 12, true)
		// Padded crimson velvet arm-pad on top of mahogany armrest
		mats.upholstery.addPillowCushion(sx, armY+0.026, armCenterZ-0.01, 0.062, 0.024, armLen*0.72, 0.012, 1, 0, mthsVec3{})
		mats.trim.addBox(sx, armY+0.016, armCenterZ-0.01, 0.066, 0.008, armLen*0.74, 0, mthsVec3{})

		// Ornate gilded box-number plaque & warm aisle lantern guide light on outer ends
		if isEnd {
			outSign := -1.0
			if isRightEnd {
				outSign = 1.0
			}
			// Decorative side filigree panel
			mats.wood.addBox(sx, (seatY+armY)*0.5, armCenterZ, 0.024, armY-seatY-0.04, armLen*0.76, 0, mthsVec3{})
			faceX := sx + outSign*0.016
			// Gilded medallion plaque
			mats.brass.addSphere(faceX, (seatY+armY)*0.52, armCenterZ, 0.010, 0.048, 0.058, 6, 12, 0, mthsVec3{})
			mats.trim.addSphere(faceX+outSign*0.006, (seatY+armY)*0.52, armCenterZ, 0.006, 0.032, 0.040, 6, 10, 0, mthsVec3{})
			// Warm candlelit aisle floor sconce near front outer leg
			sconceY := 0.16
			mats.brass.addBox(faceX+outSign*0.012, sconceY+0.026, frontZ-0.03, 0.024, 0.012, 0.054, 0, mthsVec3{})
			mats.brass.addBox(faceX+outSign*0.012, sconceY-0.026, frontZ-0.03, 0.024, 0.012, 0.054, 0, mthsVec3{})
			mats.emissive.addBox(faceX+outSign*0.010, sconceY, frontZ-0.03, 0.014, 0.040, 0.042, 0, mthsVec3{})
		}
	}

	// Build individual tufted crimson-velvet seats & curved mahogany medallion backrests
	for i := 0; i < seats; i++ {
		cx := rowStart + (float64(i)+0.5)*pitch
		seatW := pitch - 0.084
		seatD := depth * 0.62
		seatZ := seatPivot.z + seatD*0.42
		jitter := (rng.float64() - 0.5) * 0.004

		// Brass hinge pins & under-seat mahogany frame
		mats.iron.addCylinderX(cx-seatW*0.5-0.015, cx+seatW*0.5+0.015, seatPivot.y, seatPivot.z, 0.012, 10, true)
		mats.wood.addBox(cx, seatY-0.034, seatZ, seatW*0.97, 0.032, seatD*0.95, seatTilt, seatPivot)
		// Braided gold brocade piping around seat perimeter
		mats.trim.addBox(cx, seatY-0.012, seatZ, seatW*0.99, 0.016, seatD*0.97, seatTilt, seatPivot)
		// Deep crowned crimson-velvet seat cushion
		mats.upholstery.addPillowCushion(cx, seatY+0.042+jitter, seatZ, seatW*0.95, 0.098, seatD*0.94, 0.034, 1, seatTilt, seatPivot)

		// Curved mahogany medallion backrest with arched crest & diamond brass tufting
		backPivot := mthsVec3{cx, seatY + 0.05, backZ}
		backBot := seatY + 0.06
		backTop := height - 0.06
		// Outer curved mahogany shell with arched crest
		mats.wood.addCurvedBackrest(cx, backBot, backTop, backZ-0.040, seatW*0.98, 0.034, 0.048, 0.0, 1, 0.075, backTilt, backPivot)
		// Gilded inner molding rim
		mats.brass.addCurvedBackrest(cx, backBot+0.012, backTop-0.008, backZ-0.014, seatW*0.94, 0.018, 0.046, 0.008, 1, 0.068, backTilt, backPivot)
		// Gold-brocade piping liner
		mats.trim.addCurvedBackrest(cx, backBot+0.022, backTop-0.016, backZ-0.002, seatW*0.90, 0.016, 0.044, 0.012, 1, 0.062, backTilt, backPivot)
		// Plush tufted crimson-velvet backrest cushion
		mats.upholstery.addCurvedBackrest(cx, backBot+0.028, backTop-0.022, backZ+0.022, seatW*0.86, 0.058, 0.040, 0.040+jitter, 1, 0.056, backTilt, backPivot)

		// Diamond-pattern brass tuft buttons across backrest face
		tuftRows := [][2]float64{
			{0.34, -0.22}, {0.34, 0.22},
			{0.56, 0.0},
			{0.76, -0.20}, {0.76, 0.20},
		}
		backSpan := backTop - backBot
		for _, tf := range tuftRows {
			ty := backBot + tf[0]*backSpan
			tx := cx + tf[1]*seatW
			tz := backZ + 0.078
			mats.brass.addSphere(tx, ty, tz, 0.011, 0.011, 0.009, 6, 8, backTilt, backPivot)
		}

		// Ornate sculpted gilt crest ornament at the crown of the backrest
		crestY := backTop + 0.075
		mats.brass.addSphere(cx, crestY, backZ-0.022, 0.064, 0.034, 0.024, 6, 12, backTilt, backPivot)
		mats.brass.addSphere(cx, crestY+0.032, backZ-0.022, 0.024, 0.024, 0.020, 6, 10, backTilt, backPivot)
	}
}

// mthsBuildRecliner builds a modern VIP multiplex dark-leather power recliner seating row.
func mthsBuildRecliner(cfg mthsConfig, rng *mthsRNG, mats *mthsMaterials) {
	pitch := cfg.width
	depth := cfg.depth
	height := cfg.height
	seats := cfg.seats

	seatY := height * 0.42
	armY := height * 0.58
	backZ := -depth * 0.24
	rowTotalW := float64(seats) * pitch
	rowStart := -rowTotalW * 0.5

	// Heavy powder-coated steel floor rail & continuous plinth frame
	baseZ := backZ + depth*0.30
	baseD := depth * 0.72
	mats.iron.addBox(0, 0.024, baseZ, rowTotalW+0.06, 0.048, baseD, 0, mthsVec3{})
	// Front toe-kick valence & glowing blue VIP ambient base LED strip
	kickZ := baseZ + baseD*0.5
	mats.wood.addBox(0, 0.065, kickZ-0.015, rowTotalW+0.04, 0.060, 0.030, 0, mthsVec3{})
	mats.emissive.addBox(0, 0.032, kickZ+0.004, rowTotalW+0.02, 0.014, 0.012, 0, mthsVec3{})
	// Side aisle ambient base LED strips on outer ends
	for _, endSign := range []float64{-1, 1} {
		ex := endSign * (rowTotalW*0.5 + 0.032)
		mats.emissive.addBox(ex, 0.032, baseZ, 0.010, 0.014, baseD*0.86, 0, mthsVec3{})
	}

	// Wide center & end consoles with illuminated cupholders and power-recline controls
	stdCount := seats + 1
	consoleW := math.Min(0.20, pitch*0.24)
	consoleD := depth * 0.76
	consoleZ := backZ + depth*0.32
	for i := 0; i < stdCount; i++ {
		cx := rowStart + float64(i)*pitch
		// Lower upholstered leather console pedestal
		mats.upholstery.addBox(cx, (armY+0.048)*0.5, consoleZ, consoleW, armY-0.048, consoleD, 0, mthsVec3{})
		// Contrast-stitched side bolster strip
		mats.trim.addBox(cx, armY-0.04, consoleZ, consoleW+0.008, 0.024, consoleD*0.96, 0, mthsVec3{})
		// Padded leather top armrest cushion
		mats.upholstery.addPillowCushion(cx, armY+0.026, consoleZ-0.05, consoleW*1.04, 0.056, consoleD*0.74, 0.016, 1, 0, mthsVec3{})
		// Matte piano-black front cupholder tray insert
		trayZ := consoleZ + consoleD*0.38
		mats.wood.addBox(cx, armY+0.012, trayZ, consoleW*0.96, 0.026, consoleD*0.26, 0, mthsVec3{})

		// Illuminated recessed cupholder (brushed chrome bezel + blue LED ring)
		cupZ := trayZ + 0.01
		mats.iron.addCylinderY(cx, armY-0.06, armY+0.026, cupZ, 0.042, 0.044, 16, true, false)
		mats.emissive.addRingY(cx, armY+0.020, armY+0.028, cupZ, 0.040, 0.047, 16)
		mats.brass.addRingY(cx, armY+0.026, armY+0.034, cupZ, 0.042, 0.054, 16)

		// Side power-recline control bezel (on inner/outer right side of each console)
		if i < seats {
			ctrlX := cx + consoleW*0.5 + 0.004
			ctrlY := armY - 0.06
			ctrlZ := consoleZ + consoleD*0.22
			mats.brass.addBox(ctrlX, ctrlY, ctrlZ, 0.008, 0.046, 0.072, 0, mthsVec3{})
			mats.emissive.addBox(ctrlX+0.004, ctrlY, ctrlZ+0.014, 0.005, 0.016, 0.018, 0, mthsVec3{})
			mats.emissive.addBox(ctrlX+0.004, ctrlY, ctrlZ-0.014, 0.005, 0.016, 0.018, 0, mthsVec3{})
		}
	}

	// Build each VIP recliner seat, multi-bolster leather backrest, and articulated footrest
	backTilt := -0.36 // ~21 deg relaxed VIP recline when deployed
	if cfg.folded {
		backTilt = -0.16 // upright when stowed
	}

	for i := 0; i < seats; i++ {
		cx := rowStart + (float64(i)+0.5)*pitch
		seatW := pitch - consoleW - 0.018
		seatD := depth * 0.56
		seatZ := backZ + depth*0.36
		jitter := (rng.float64() - 0.5) * 0.004

		// Under-seat steel recliner box frame
		mats.iron.addBox(cx, seatY-0.14, seatZ-0.02, seatW*0.92, 0.16, seatD*0.84, 0, mthsVec3{})
		// Lower front leather skirt beneath seat
		mats.trim.addBox(cx, seatY-0.10, seatZ+seatD*0.44, seatW*0.94, 0.14, 0.036, 0, mthsVec3{})

		// Wide bucket-style dark-leather seat cushion + raised side bolsters
		mats.upholstery.addPillowCushion(cx, seatY+0.02+jitter, seatZ, seatW*0.96, 0.13, seatD, 0.032, 2, -0.05, mthsVec3{cx, seatY, seatZ})
		for _, side := range []float64{-1, 1} {
			bx := cx + side*(seatW*0.42)
			mats.trim.addPillowCushion(bx, seatY+0.048, seatZ, seatW*0.18, 0.095, seatD*0.96, 0.022, 1, -0.05, mthsVec3{cx, seatY, seatZ})
		}

		// Articulated extendable footrest & scissor-linkage steel mechanism
		footHinge := mthsVec3{cx, seatY - 0.06, seatZ + seatD*0.50}
		if !cfg.folded {
			// Extended VIP footrest pad tilted comfortably forward
			footAngle := 0.24
			footZ := footHinge.z + depth*0.24
			footY := seatY - 0.08
			// Twin steel scissor-linkage arms
			for _, side := range []float64{-1, 1} {
				lx := cx + side*seatW*0.32
				mats.iron.addTubeSegment(mthsVec3{lx, seatY - 0.14, footHinge.z - 0.08}, mthsVec3{lx, footY - 0.04, footZ + 0.04}, 0.016, 0.024)
				mats.iron.addTubeSegment(mthsVec3{lx, seatY - 0.06, footHinge.z - 0.02}, mthsVec3{lx, footY - 0.10, footZ - 0.02}, 0.014, 0.020)
			}
			// Padded leather calf/footrest bolster
			mats.trim.addBox(cx, footY-0.022, footZ, seatW*0.90, 0.028, depth*0.30, footAngle, mthsVec3{cx, footY, footZ})
			mats.upholstery.addPillowCushion(cx, footY+0.026, footZ, seatW*0.92, 0.074, depth*0.32, 0.026, 2, footAngle, mthsVec3{cx, footY, footZ})
		} else {
			// Stowed vertical footrest pad tucked cleanly under seat front
			stowedZ := footHinge.z + 0.026
			stowedY := seatY - 0.16
			mats.trim.addBox(cx, stowedY, stowedZ-0.016, seatW*0.90, 0.22, 0.024, 0, mthsVec3{})
			mats.upholstery.addBox(cx, stowedY, stowedZ+0.016, seatW*0.92, 0.23, 0.052, 0, mthsVec3{})
		}

		// High-back segmented leather backrest: lumbar bolster + upper cushion + winged headrest
		backPivot := mthsVec3{cx, seatY + 0.04, backZ + 0.06}
		backBot := seatY + 0.02
		lumbarTop := seatY + (height-seatY)*0.48
		upperTop := height - 0.16
		headTop := height

		// Rigid dark rear shell
		mats.wood.addCurvedBackrest(cx, backBot, headTop-0.02, backZ-0.05, seatW*0.96, 0.032, 0.038, 0.0, 1, 0.01, backTilt, backPivot)
		// Lower lumbar pillow bolster
		mats.upholstery.addCurvedBackrest(cx, backBot, lumbarTop, backZ+0.030, seatW*0.94, 0.095, 0.042, 0.045+jitter, 2, 0.0, backTilt, backPivot)
		// Contrast horizontal seam trim
		mats.trim.addCurvedBackrest(cx, lumbarTop-0.015, lumbarTop+0.018, backZ+0.035, seatW*0.92, 0.070, 0.040, 0.018, 1, 0.0, backTilt, backPivot)
		// Upper shoulder backrest pillow
		mats.upholstery.addCurvedBackrest(cx, lumbarTop+0.01, upperTop, backZ+0.028, seatW*0.94, 0.092, 0.044, 0.038, 2, 0.0, backTilt, backPivot)
		// Contoured winged headrest pillow
		mats.trim.addCurvedBackrest(cx, upperTop-0.005, headTop, backZ+0.042, seatW*0.86, 0.105, 0.055, 0.044, 1, 0.018, backTilt, backPivot)
	}
}

// --- Assembly, grounding, materials & GLB export ---

func mthsBuildTheaterSeat(opts mthsOptions) (*scenemodel.Built, mthsReport, error) {
	cfg, err := mthsNormalizeOptions(opts)
	if err != nil {
		return nil, mthsReport{}, err
	}

	rng := mthsNewRNG(cfg.seed)
	mats := mthsNewMaterials()

	switch cfg.style {
	case mthsStyleOpera:
		mthsBuildOpera(cfg, rng, mats)
	case mthsStyleRecliner:
		mthsBuildRecliner(cfg, rng, mats)
	default:
		mthsBuildCinema(cfg, rng, mats)
	}

	allSubs := []*mthsSubmesh{
		mats.upholstery,
		mats.trim,
		mats.wood,
		mats.iron,
		mats.brass,
		mats.emissive,
	}

	// Ground the entire assembly cleanly on Y = 0 and center on X = 0.
	minY := math.Inf(1)
	minX := math.Inf(1)
	maxX := math.Inf(-1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			if float64(p.X) < minX {
				minX = float64(p.X)
			}
			if float64(p.X) > maxX {
				maxX = float64(p.X)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		shiftX := float32(-0.5 * (minX + maxX))
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
				sub.positions[i].X += shiftX
			}
		}
	}

	matDefs := mthsMaterialSpecs(cfg.style, mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("theater_seat_row")
	if err := root.AddChild(node); err != nil {
		return nil, mthsReport{}, fmt.Errorf("gen mesh theaterseat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"theater_seat_row": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "theater_seat_row",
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

	rep := mthsReport{
		Style:     cfg.style,
		Seats:     cfg.seats,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Folded:    cfg.folded,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mthsCleanVec3(bMin),
		BoundsMax: mthsCleanVec3(bMax),
	}
	return built, rep, nil
}

type mthsMatDef struct {
	sub *mthsSubmesh
	mat scenemodel.Material
}

func mthsMaterialSpecs(style string, mats *mthsMaterials) []mthsMatDef {
	switch style {
	case mthsStyleOpera:
		return []mthsMatDef{
			{
				sub: mats.upholstery,
				mat: scenemodel.Material{
					Name:      "velvet_crimson",
					BaseColor: mthsVec4(mthsHexLinear("#8c1120")),
					Roughness: 0.85,
					Metallic:  0.03,
				},
			},
			{
				sub: mats.trim,
				mat: scenemodel.Material{
					Name:      "brocade_gold_trim",
					BaseColor: mthsVec4(mthsHexLinear("#a8853c")),
					Roughness: 0.55,
					Metallic:  0.25,
				},
			},
			{
				sub: mats.wood,
				mat: scenemodel.Material{
					Name:      "mahogany_lacquered",
					BaseColor: mthsVec4(mthsHexLinear("#451c0e")),
					Roughness: 0.30,
					Metallic:  0.05,
				},
			},
			{
				sub: mats.iron,
				mat: scenemodel.Material{
					Name:      "cast_bronze_frame",
					BaseColor: mthsVec4(mthsHexLinear("#2b231d")),
					Roughness: 0.50,
					Metallic:  0.84,
				},
			},
			{
				sub: mats.brass,
				mat: scenemodel.Material{
					Name:        "gilded_brass",
					DoubleSided: true,
					BaseColor:   mthsVec4(mthsHexLinear("#d9b14a")),
					Roughness:   0.24,
					Metallic:    0.94,
				},
			},
			{
				sub: mats.emissive,
				mat: scenemodel.Material{
					Name:      "aisle_lantern_glow",
					BaseColor: mthsVec4(mthsHexLinear("#ffe09a")),
					Roughness: 0.20,
					Metallic:  0.05,
					Emissive:  math3d.Vec3{X: 1.6, Y: 1.1, Z: 0.45},
				},
			},
		}

	case mthsStyleRecliner:
		return []mthsMatDef{
			{
				sub: mats.upholstery,
				mat: scenemodel.Material{
					Name:      "leather_dark",
					BaseColor: mthsVec4(mthsHexLinear("#1f2126")),
					Roughness: 0.42,
					Metallic:  0.05,
				},
			},
			{
				sub: mats.trim,
				mat: scenemodel.Material{
					Name:      "leather_bolster_slate",
					BaseColor: mthsVec4(mthsHexLinear("#31353d")),
					Roughness: 0.48,
					Metallic:  0.06,
				},
			},
			{
				sub: mats.wood,
				mat: scenemodel.Material{
					Name:      "console_piano_black",
					BaseColor: mthsVec4(mthsHexLinear("#17181c")),
					Roughness: 0.28,
					Metallic:  0.15,
				},
			},
			{
				sub: mats.iron,
				mat: scenemodel.Material{
					Name:      "steel_mechanism",
					BaseColor: mthsVec4(mthsHexLinear("#25282e")),
					Roughness: 0.46,
					Metallic:  0.86,
				},
			},
			{
				sub: mats.brass,
				mat: scenemodel.Material{
					Name:      "satin_chrome_bezel",
					BaseColor: mthsVec4(mthsHexLinear("#aeb6c0")),
					Roughness: 0.26,
					Metallic:  0.92,
				},
			},
			{
				sub: mats.emissive,
				mat: scenemodel.Material{
					Name:      "ambient_led_blue",
					BaseColor: mthsVec4(mthsHexLinear("#4fb8ff")),
					Roughness: 0.18,
					Metallic:  0.05,
					Emissive:  math3d.Vec3{X: 0.25, Y: 1.1, Z: 2.2},
				},
			},
		}

	default: // cinema
		return []mthsMatDef{
			{
				sub: mats.upholstery,
				mat: scenemodel.Material{
					Name:      "velvet_crimson",
					BaseColor: mthsVec4(mthsHexLinear("#7d141d")),
					Roughness: 0.88,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.trim,
				mat: scenemodel.Material{
					Name:      "burgundy_piping",
					BaseColor: mthsVec4(mthsHexLinear("#4a1016")),
					Roughness: 0.78,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.wood,
				mat: scenemodel.Material{
					Name:      "walnut_polished",
					BaseColor: mthsVec4(mthsHexLinear("#4f2814")),
					Roughness: 0.38,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.iron,
				mat: scenemodel.Material{
					Name:        "cast_iron_standard",
					DoubleSided: true,
					BaseColor:   mthsVec4(mthsHexLinear("#202226")),
					Roughness:   0.58,
					Metallic:    0.82,
				},
			},
			{
				sub: mats.brass,
				mat: scenemodel.Material{
					Name:      "burnished_brass",
					BaseColor: mthsVec4(mthsHexLinear("#c59b43")),
					Roughness: 0.30,
					Metallic:  0.90,
				},
			},
			{
				sub: mats.emissive,
				mat: scenemodel.Material{
					Name:      "aisle_guide_light",
					BaseColor: mthsVec4(mthsHexLinear("#ffcf75")),
					Roughness: 0.20,
					Metallic:  0.05,
					Emissive:  math3d.Vec3{X: 1.8, Y: 1.15, Z: 0.35},
				},
			},
		}
	}
}

func mthsWriteGLB(outPath string, opts mthsOptions) (mthsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mthsReport{}, errors.New("gen mesh theaterseat: output path is required")
	}
	built, rep, err := mthsBuildTheaterSeat(opts)
	if err != nil {
		return mthsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mthsReport{}, fmt.Errorf("gen mesh theaterseat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mthsReport{}, fmt.Errorf("gen mesh theaterseat: mkdir: %w", err)
	}
	if err := mthsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mthsReport{}, fmt.Errorf("gen mesh theaterseat: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Color, PRNG & IO helpers ---

func mthsVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: 1.0,
	}
}

func mthsHexLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	parseByte := func(sub string) float64 {
		var v uint8
		for i := 0; i < 2; i++ {
			c := sub[i]
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		return mthsSRGBToLinear(float64(v) / 255.0)
	}
	return [3]float64{parseByte(s[0:2]), parseByte(s[2:4]), parseByte(s[4:6])}
}

func mthsSRGBToLinear(c float64) float64 {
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

type mthsRNG struct {
	state uint64
}

func mthsNewRNG(seed int64) *mthsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mthsRNG{state: s}
}

func (r *mthsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mthsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mthsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mthsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mthsCleanZero(v[0]), mthsCleanZero(v[1]), mthsCleanZero(v[2])}
}

func mthsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mthsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtheaterseat-*.tmp")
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
