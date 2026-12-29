package meshbas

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

const (
	mbkhpDefaultStyle  = "street"
	mbkhpDefaultWidth  = 1.83
	mbkhpDefaultDepth  = 1.80
	mbkhpDefaultHeight = 3.05
	mbkhpDefaultNet    = true
	mbkhpDefaultLit    = true
	mbkhpDefaultSeed   = int64(1)
)

// mbkhpCommand builds the street-hoop, arena-hoop and driveway-hoop styles of kiln gen mesh basketball, the models kiln gen mesh basketballhoop made before it was merged into basketball.
var mbkhpCommand = &clikit.Command{
	Name:   "meshbasketball",
	Define: mbkhpDefine,
}

type mbkhpOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	net    bool
	lit    bool
	seed   int64
}

type mbkhpResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Net       bool       `json:"net"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mbkhpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		net     bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbkhpDefaultStyle, "hoop `style`: street, arena, or driveway")
	fs.Float64Var(&width, "width", mbkhpDefaultWidth, "backboard reference `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mbkhpDefaultDepth, "stanchion and overhang `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mbkhpDefaultHeight, "rim `height` above ground in meters (> 0)")
	fs.BoolVar(&net, "net", mbkhpDefaultNet, "include hanging woven nylon or metallic chain-link net")
	fs.BoolVar(&lit, "lit", mbkhpDefaultLit, "enable glowing red LED shot-clock and backboard buzzer border")
	fs.Int64Var(&seed, "seed", mbkhpDefaultSeed, "deterministic PRNG `seed` for net sway and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh basketball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh basketball needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "street", "arena", "driveway":
		default:
			return clikit.Usagef("-style must be street, arena, or driveway, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mbkhpOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			net:    net,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mbkhpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshbasketball"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, net=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Net, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mbkhpRNG struct {
	state uint64
}

func mbkhpNewRNG(seed int64) *mbkhpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbkhpRNG{state: s}
}

func (r *mbkhpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbkhpRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mbkhpRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mbkhpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbkhpBuckets struct {
	steel     *mbkhpSubmesh
	frame     *mbkhpSubmesh
	backboard *mbkhpSubmesh
	paint     *mbkhpSubmesh
	padding   *mbkhpSubmesh
	base      *mbkhpSubmesh
	rubber    *mbkhpSubmesh
	rim       *mbkhpSubmesh
	net       *mbkhpSubmesh
	led       *mbkhpSubmesh
}

func mbkhpNewBuckets() *mbkhpBuckets {
	return &mbkhpBuckets{
		steel:     &mbkhpSubmesh{},
		frame:     &mbkhpSubmesh{},
		backboard: &mbkhpSubmesh{},
		paint:     &mbkhpSubmesh{},
		padding:   &mbkhpSubmesh{},
		base:      &mbkhpSubmesh{},
		rubber:    &mbkhpSubmesh{},
		rim:       &mbkhpSubmesh{},
		net:       &mbkhpSubmesh{},
		led:       &mbkhpSubmesh{},
	}
}

func (b *mbkhpBuckets) all() []*mbkhpSubmesh {
	return []*mbkhpSubmesh{
		b.steel, b.frame, b.backboard, b.paint, b.padding,
		b.base, b.rubber, b.rim, b.net, b.led,
	}
}

func mbkhpV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbkhpV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mbkhpNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mbkhpCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mbkhpDot(ax, ay, az, bx, by, bz float64) float64 {
	return ax*bx + ay*by + az*bz
}

func mbkhpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *mbkhpSubmesh) addVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mbkhpSubmesh) addTriFlat(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mbkhpCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mbkhpNorm3(nx, ny, nz)
	i0 := s.addVert(mbkhpV3(p0[0], p0[1], p0[2]), n, mbkhpV2(uv0[0], uv0[1]))
	i1 := s.addVert(mbkhpV3(p1[0], p1[1], p1[2]), n, mbkhpV2(uv1[0], uv1[1]))
	i2 := s.addVert(mbkhpV3(p2[0], p2[1], p2[2]), n, mbkhpV2(uv2[0], uv2[1]))
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mbkhpSubmesh) addQuadFlat(p0, p1, p2, p3 [3]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mbkhpCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mbkhpNorm3(nx, ny, nz)
	i0 := s.addVert(mbkhpV3(p0[0], p0[1], p0[2]), n, mbkhpV2(0, 0))
	i1 := s.addVert(mbkhpV3(p1[0], p1[1], p1[2]), n, mbkhpV2(1, 0))
	i2 := s.addVert(mbkhpV3(p2[0], p2[1], p2[2]), n, mbkhpV2(1, 1))
	i3 := s.addVert(mbkhpV3(p3[0], p3[1], p3[2]), n, mbkhpV2(0, 1))
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func mbkhpRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func (s *mbkhpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mbkhpSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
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
		x, y, z := mbkhpRotateXYZ(corners[i][0], corners[i][1], corners[i][2], rx, ry, rz)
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

// addTaperedBox creates a frustum box between bottom (y0) and top (y1) with independent XZ dimensions.
func (s *mbkhpSubmesh) addTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
	if y1 <= y0 {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5
	c := [8][3]float64{
		{cx - hx0, y0, cz - hz0}, // 0
		{cx + hx0, y0, cz - hz0}, // 1
		{cx + hx1, y1, cz - hz1}, // 2
		{cx - hx1, y1, cz - hz1}, // 3
		{cx - hx0, y0, cz + hz0}, // 4
		{cx + hx0, y0, cz + hz0}, // 5
		{cx + hx1, y1, cz + hz1}, // 6
		{cx - hx1, y1, cz + hz1}, // 7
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
		s.addQuadFlat(c[f[0]], c[f[1]], c[f[2]], c[f[3]])
	}
}

func (s *mbkhpSubmesh) addCylinderY(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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
		n := mbkhpNorm3(ca*nrSlope, nySlope, sa*nrSlope)
		s.addVert(mbkhpV3(cx+rBot*ca, y0, cz+rBot*sa), n, mbkhpV2(u, 0))
		s.addVert(mbkhpV3(cx+rTop*ca, y1, cz+rTop*sa), n, mbkhpV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i1, i3, i0, i3, i2)
	}

	if capBot && rBot > 1e-6 {
		nDown := math3d.Vec3{Y: -1}
		center := s.addVert(mbkhpV3(cx, y0, cz), nDown, mbkhpV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mbkhpV3(cx+rBot*ca, y0, cz+rBot*sa), nDown, mbkhpV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && rTop > 1e-6 {
		nUp := math3d.Vec3{Y: 1}
		center := s.addVert(mbkhpV3(cx, y1, cz), nUp, mbkhpV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mbkhpV3(cx+rTop*ca, y1, cz+rTop*sa), nUp, mbkhpV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addTube connects p0 to p1 with a smooth cylindrical frustum of radii r0..r1.
func (s *mbkhpSubmesh) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	tx, ty, tz := dx/length, dy/length, dz/length

	// Choose stable reference up vector not parallel to tangent.
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mbkhpCross(tx, ty, tz, rx, ry, rz)
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx, vy, vz := mbkhpCross(tx, ty, tz, ux, uy, uz)

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		n := mbkhpNorm3(nx, ny, nz)

		s.addVert(
			mbkhpV3(p0[0]+nx*r0, p0[1]+ny*r0, p0[2]+nz*r0),
			n,
			mbkhpV2(u, 0),
		)
		s.addVert(
			mbkhpV3(p1[0]+nx*r1, p1[1]+ny*r1, p1[2]+nz*r1),
			n,
			mbkhpV2(u, 1),
		)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbkhpNorm3(-tx, -ty, -tz)
		cIdx := s.addVert(mbkhpV3(p0[0], p0[1], p0[2]), n0, mbkhpV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
			s.addVert(mbkhpV3(p0[0]+nx*r0, p0[1]+ny*r0, p0[2]+nz*r0), n0, mbkhpV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(i+1), rStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := mbkhpNorm3(tx, ty, tz)
		cIdx := s.addVert(mbkhpV3(p1[0], p1[1], p1[2]), n1, mbkhpV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
			s.addVert(mbkhpV3(p1[0]+nx*r1, p1[1]+ny*r1, p1[2]+nz*r1), n1, mbkhpV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(i), rStart+uint32(i+1))
		}
	}
}

// addSweptPipe sweeps a circular cross-section along a polyline in the YZ plane (or general 3D).
func (s *mbkhpSubmesh) addSweptPipe(pts [][3]float64, radius float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || segs < 3 || radius <= 0 {
		return
	}
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dx, dy, dz float64
		if i == 0 {
			dx, dy, dz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		} else if i == nPts-1 {
			dx, dy, dz = pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1], pts[i][2]-pts[i-1][2]
		} else {
			dx, dy, dz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		l := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if l < 1e-9 {
			tangents[i] = [3]float64{0, 1, 0}
		} else {
			tangents[i] = [3]float64{dx / l, dy / l, dz / l}
		}
	}

	// Parallel transport frame along the polyline.
	uVecs := make([][3]float64, nPts)
	vVecs := make([][3]float64, nPts)
	t0 := tangents[0]
	ref := [3]float64{1, 0, 0}
	if math.Abs(mbkhpDot(t0[0], t0[1], t0[2], ref[0], ref[1], ref[2])) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	ux, uy, uz := mbkhpCross(t0[0], t0[1], t0[2], ref[0], ref[1], ref[2])
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	uVecs[0] = [3]float64{ux / ul, uy / ul, uz / ul}
	vx, vy, vz := mbkhpCross(t0[0], t0[1], t0[2], uVecs[0][0], uVecs[0][1], uVecs[0][2])
	vVecs[0] = [3]float64{vx, vy, vz}

	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevU := uVecs[i-1]
		d := mbkhpDot(prevU[0], prevU[1], prevU[2], t[0], t[1], t[2])
		px, py, pz := prevU[0]-d*t[0], prevU[1]-d*t[1], prevU[2]-d*t[2]
		pl := math.Sqrt(px*px + py*py + pz*pz)
		if pl < 1e-6 {
			uVecs[i] = prevU
		} else {
			uVecs[i] = [3]float64{px / pl, py / pl, pz / pl}
		}
		vx, vy, vz := mbkhpCross(t[0], t[1], t[2], uVecs[i][0], uVecs[i][1], uVecs[i][2])
		vVecs[i] = [3]float64{vx, vy, vz}
	}

	stride := uint32(segs + 1)
	baseIdx := uint32(len(s.positions))
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		u := uVecs[i]
		v := vVecs[i]
		p := pts[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := u[0]*ca + v[0]*sa
			ny := u[1]*ca + v[1]*sa
			nz := u[2]*ca + v[2]*sa
			s.addVert(
				mbkhpV3(p[0]+nx*radius, p[1]+ny*radius, p[2]+nz*radius),
				mbkhpNorm3(nx, ny, nz),
				mbkhpV2(uCoord, vCoord),
			)
		}
	}
	for i := 0; i < nPts-1; i++ {
		r0 := baseIdx + uint32(i)*stride
		r1 := baseIdx + uint32(i+1)*stride
		for j := 0; j < segs; j++ {
			a := r0 + uint32(j)
			b := r0 + uint32(j+1)
			c := r1 + uint32(j+1)
			d := r1 + uint32(j)
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}

	if capStart {
		t := tangents[0]
		n0 := mbkhpNorm3(-t[0], -t[1], -t[2])
		p := pts[0]
		u, v := uVecs[0], vVecs[0]
		cIdx := s.addVert(mbkhpV3(p[0], p[1], p[2]), n0, mbkhpV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := u[0]*ca+v[0]*sa, u[1]*ca+v[1]*sa, u[2]*ca+v[2]*sa
			s.addVert(mbkhpV3(p[0]+nx*radius, p[1]+ny*radius, p[2]+nz*radius), n0, mbkhpV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(j+1), rStart+uint32(j))
		}
	}
	if capEnd {
		last := nPts - 1
		t := tangents[last]
		n1 := mbkhpNorm3(t[0], t[1], t[2])
		p := pts[last]
		u, v := uVecs[last], vVecs[last]
		cIdx := s.addVert(mbkhpV3(p[0], p[1], p[2]), n1, mbkhpV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := u[0]*ca+v[0]*sa, u[1]*ca+v[1]*sa, u[2]*ca+v[2]*sa
			s.addVert(mbkhpV3(p[0]+nx*radius, p[1]+ny*radius, p[2]+nz*radius), n1, mbkhpV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(j), rStart+uint32(j+1))
		}
	}
}

// addTorusXZ builds a horizontal torus ring centered at (cx, cy, cz).
func (s *mbkhpSubmesh) addTorusXZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	stride := uint32(minorSegs + 1)
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			n := mbkhpNorm3(cp*ct, sp, cp*st)
			s.addVert(mbkhpV3(px, py, pz), n, mbkhpV2(u, v))
		}
	}
	for i := 0; i < majorSegs; i++ {
		r0 := baseIdx + uint32(i)*stride
		r1 := baseIdx + uint32(i+1)*stride
		for j := 0; j < minorSegs; j++ {
			a := r0 + uint32(j)
			b := r1 + uint32(j)
			c := r1 + uint32(j+1)
			d := r0 + uint32(j+1)
			s.indices = append(s.indices, a, d, c, a, c, b)
		}
	}
}

// addFanBackboard builds an authentic rounded-top fan-shaped streetball backboard.
func (s *mbkhpSubmesh) addFanBackboard(cx, yBot, zFront, w, h, thick float64, archSegs int) {
	if archSegs < 8 || w <= 0 || h <= 0 || thick <= 0 {
		return
	}
	hw := w * 0.5
	sideH := h * 0.36
	archH := h - sideH
	zBack := zFront - thick

	// Outline CCW in XY plane when viewed from +Z:
	// bottom-left -> bottom-right -> right-shoulder -> arch right-to-left -> left-shoulder.
	outline := make([][2]float64, 0, archSegs+3)
	outline = append(outline, [2]float64{cx - hw, yBot})
	outline = append(outline, [2]float64{cx + hw, yBot})
	for i := 0; i <= archSegs; i++ {
		ang := float64(i) / float64(archSegs) * math.Pi
		px := cx + hw*math.Cos(ang)
		py := yBot + sideH + archH*math.Sin(ang)
		outline = append(outline, [2]float64{px, py})
	}

	centerX := cx
	centerY := yBot + h*0.42
	nFront := math3d.Vec3{Z: 1}
	nBack := math3d.Vec3{Z: -1}

	// Front face triangle fan (+Z).
	fc := s.addVert(mbkhpV3(centerX, centerY, zFront), nFront, mbkhpV2(0.5, 0.42))
	fStart := uint32(len(s.positions))
	for _, pt := range outline {
		u := (pt[0] - (cx - hw)) / w
		v := (pt[1] - yBot) / h
		s.addVert(mbkhpV3(pt[0], pt[1], zFront), nFront, mbkhpV2(u, v))
	}
	nOut := len(outline)
	for i := 0; i < nOut; i++ {
		next := (i + 1) % nOut
		s.indices = append(s.indices, fc, fStart+uint32(i), fStart+uint32(next))
	}

	// Back face triangle fan (-Z).
	bc := s.addVert(mbkhpV3(centerX, centerY, zBack), nBack, mbkhpV2(0.5, 0.42))
	bStart := uint32(len(s.positions))
	for _, pt := range outline {
		u := (pt[0] - (cx - hw)) / w
		v := (pt[1] - yBot) / h
		s.addVert(mbkhpV3(pt[0], pt[1], zBack), nBack, mbkhpV2(u, v))
	}
	for i := 0; i < nOut; i++ {
		next := (i + 1) % nOut
		s.indices = append(s.indices, bc, bStart+uint32(next), bStart+uint32(i))
	}

	// Perimeter edge quads.
	for i := 0; i < nOut; i++ {
		next := (i + 1) % nOut
		p0 := [3]float64{outline[i][0], outline[i][1], zFront}
		p1 := [3]float64{outline[i][0], outline[i][1], zBack}
		p2 := [3]float64{outline[next][0], outline[next][1], zBack}
		p3 := [3]float64{outline[next][0], outline[next][1], zFront}
		s.addQuadFlat(p0, p1, p2, p3)
	}
}

// ============================================================================
// Shared Hoop Sub-Assemblies (Rim, Bracket, Shooter's Square, Net, Buzzer LED)
// ============================================================================

func mbkhpAddShooterSquare(b *mbkhpBuckets, cx, yRim, zFace, sqW, sqH, stripeW float64) {
	// Positioned slightly in front of the backboard face (+Z) to avoid z-fighting.
	z := zFace + 0.003
	t := 0.004
	yBot := yRim + 0.02
	yTop := yBot + sqH
	yMid := (yBot + yTop) * 0.5

	// Bottom, top, left, right white target stripes.
	b.paint.addBox(cx, yBot+stripeW*0.5, z, sqW, stripeW, t)
	b.paint.addBox(cx, yTop-stripeW*0.5, z, sqW, stripeW, t)
	b.paint.addBox(cx-sqW*0.5+stripeW*0.5, yMid, z, stripeW, sqH, t)
	b.paint.addBox(cx+sqW*0.5-stripeW*0.5, yMid, z, stripeW, sqH, t)
}

func mbkhpAddRectBorderPaint(b *mbkhpBuckets, cx, yBot, zFace, bbW, bbH, inset, stripeW float64) {
	z := zFace + 0.003
	t := 0.004
	w := bbW - inset*2
	h := bbH - inset*2
	yMid := yBot + bbH*0.5
	b.paint.addBox(cx, yBot+inset+stripeW*0.5, z, w, stripeW, t)
	b.paint.addBox(cx, yBot+bbH-inset-stripeW*0.5, z, w, stripeW, t)
	b.paint.addBox(cx-w*0.5+stripeW*0.5, yMid, z, stripeW, h, t)
	b.paint.addBox(cx+w*0.5-stripeW*0.5, yMid, z, stripeW, h, t)
}

func mbkhpAddBuzzerBorderLED(b *mbkhpBuckets, cx, yBot, zFace, bbW, bbH, stripW float64) {
	z := zFace + 0.008
	t := 0.012
	yMid := yBot + bbH*0.5
	b.led.addBox(cx, yBot+stripW*0.5, z, bbW, stripW, t)
	b.led.addBox(cx, yBot+bbH-stripW*0.5, z, bbW, stripW, t)
	b.led.addBox(cx-bbW*0.5+stripW*0.5, yMid, z, stripW, bbH, t)
	b.led.addBox(cx+bbW*0.5-stripW*0.5, yMid, z, stripW, bbH, t)
}

func mbkhpAddRimAndBracket(b *mbkhpBuckets, cx, rimY, bbFrontZ, rimR float64, style string) (rimCenterZ float64) {
	minorR := mbkhpClamp(rimR*0.048, 0.008, 0.016)
	rimGap := rimR * 0.62
	rimCenterZ = bbFrontZ + rimGap + rimR

	// Main powder-coated orange steel rim.
	b.rim.addTorusXZ(cx, rimY, rimCenterZ, rimR, minorR, 28, 10)

	if style == "street" {
		// Heavy-duty playground double-rim (second ring welded directly below).
		b.rim.addTorusXZ(cx, rimY-minorR*2.1, rimCenterZ, rimR*0.995, minorR*0.92, 28, 10)
		// Welded side gusset plates between backboard and double-rim.
		b.rim.addBox(cx, rimY-minorR*1.2, bbFrontZ+rimGap*0.5, rimR*0.70, minorR*3.4, rimGap+minorR*1.5)
		// Steel mounting plate on backboard.
		b.rim.addBox(cx, rimY-0.04, bbFrontZ+0.012, rimR*0.92, 0.14, 0.024)
		// Twin diagonal support struts under rim.
		b.rim.addTube(
			[3]float64{cx - rimR*0.32, rimY - 0.10, bbFrontZ + 0.02},
			[3]float64{cx - rimR*0.38, rimY - minorR*2.0, rimCenterZ - rimR*0.72},
			minorR*0.85, minorR*0.75, 8, true, true,
		)
		b.rim.addTube(
			[3]float64{cx + rimR*0.32, rimY - 0.10, bbFrontZ + 0.02},
			[3]float64{cx + rimR*0.38, rimY - minorR*2.0, rimCenterZ - rimR*0.72},
			minorR*0.85, minorR*0.75, 8, true, true,
		)
	} else if style == "arena" {
		// Pro breakaway rim spring-box housing.
		boxW := rimR * 0.78
		boxH := 0.13
		boxD := rimGap + 0.02
		b.rim.addBox(cx, rimY-boxH*0.42, bbFrontZ+boxD*0.5, boxW, boxH, boxD)
		// Mounting flange bolted to steel spider through glass.
		b.rim.addBox(cx, rimY-0.045, bbFrontZ+0.014, boxW*1.25, boxH*1.18, 0.024)
		// Side wrap gussets embracing the rim rear arc.
		for _, side := range []float64{-1, 1} {
			b.rim.addTube(
				[3]float64{cx + side*boxW*0.42, rimY - boxH*0.55, bbFrontZ + boxD*0.85},
				[3]float64{cx + side*rimR*0.52, rimY - minorR*0.4, rimCenterZ - rimR*0.76},
				minorR*0.9, minorR*0.7, 8, true, true,
			)
		}
	} else {
		// Driveway standard mounting bracket + twin under-braces.
		b.rim.addBox(cx, rimY-0.035, bbFrontZ+0.012, rimR*0.86, 0.13, 0.022)
		b.rim.addBox(cx, rimY-0.015, bbFrontZ+rimGap*0.52, rimR*0.56, 0.045, rimGap+0.01)
		for _, side := range []float64{-1, 1} {
			b.rim.addTube(
				[3]float64{cx + side*rimR*0.28, rimY - 0.09, bbFrontZ + 0.02},
				[3]float64{cx + side*rimR*0.35, rimY - minorR*0.5, rimCenterZ - rimR*0.78},
				minorR*0.8, minorR*0.7, 8, true, true,
			)
		}
	}

	// 12 small net attachment loops around underside of rim.
	for i := 0; i < 12; i++ {
		ang := (float64(i) + 0.5) / 12.0 * 2 * math.Pi
		lx := cx + math.Cos(ang)*rimR*0.96
		lz := rimCenterZ + math.Sin(ang)*rimR*0.96
		b.rim.addCylinderY(lx, rimY-minorR*2.2, lz, minorR*0.42, minorR*0.42, minorR*1.4, 6, true, true)
	}

	return rimCenterZ
}

// mbkhpAddNet builds a 3D tapered diamond lattice net (nylon rope or metallic chain-link).
func mbkhpAddNet(b *mbkhpBuckets, cx, rimY, rimCenterZ, rimR float64, style string, rng *mbkhpRNG) {
	const loops = 12
	const tiers = 5
	netLen := rimR * 2.05
	strandR := mbkhpClamp(rimR*0.018, 0.0028, 0.0055)
	if style == "street" {
		// Slightly heavier metallic chain-link strands.
		strandR *= 1.18
	}

	// Deterministic gentle wind sway from seed.
	swayX := rng.rangeFloat(-0.022, 0.022) * (rimR / 0.23)
	swayZ := rng.rangeFloat(-0.022, 0.022) * (rimR / 0.23)

	// Precompute node rings: tiers+1 rings of `loops` vertices, staggered by half a step each tier.
	rings := make([][][3]float64, tiers+1)
	for t := 0; t <= tiers; t++ {
		frac := float64(t) / float64(tiers)
		// Realistic basketball net silhouette: tapers inward then flares very slightly at bottom.
		rFrac := 0.96 - 0.42*frac + 0.08*frac*frac
		rad := rimR * rFrac
		y := rimY - 0.018 - netLen*frac
		phase := 0.0
		if t%2 == 1 {
			phase = math.Pi / float64(loops)
		}
		swayFactor := frac * frac
		ring := make([][3]float64, loops)
		for i := 0; i < loops; i++ {
			ang := float64(i)/float64(loops)*2*math.Pi + phase
			jitter := rng.rangeFloat(-0.003, 0.003) * frac
			ring[i] = [3]float64{
				cx + (rad+jitter)*math.Cos(ang) + swayX*swayFactor,
				y,
				rimCenterZ + (rad+jitter)*math.Sin(ang) + swayZ*swayFactor,
			}
		}
		rings[t] = ring
	}

	segs := 5
	for t := 0; t < tiers; t++ {
		for i := 0; i < loops; i++ {
			pTop := rings[t][i]
			var nextA, nextB int
			if t%2 == 0 {
				nextA = i
				nextB = (i + loops - 1) % loops
			} else {
				nextA = i
				nextB = (i + 1) % loops
			}
			b.net.addTube(pTop, rings[t+1][nextA], strandR, strandR, segs, false, false)
			b.net.addTube(pTop, rings[t+1][nextB], strandR, strandR, segs, false, false)
		}
	}

	// Bottom woven scallops / chain links.
	last := rings[tiers]
	for i := 0; i < loops; i++ {
		b.net.addTube(last[i], last[(i+1)%loops], strandR*0.95, strandR*0.95, segs, false, false)
	}
}

// ============================================================================
// Style 1: Streetball Chain-Net Park Goal (Gooseneck Pole + Fan Backboard)
// ============================================================================

func mbkhpBuildStreet(b *mbkhpBuckets, opts mbkhpOptions, rng *mbkhpRNG) {
	rimY := opts.height
	scaleW := opts.width / mbkhpDefaultWidth
	scaleH := opts.height / mbkhpDefaultHeight
	rimR := mbkhpClamp(0.23*math.Min(scaleW, scaleH), 0.12, opts.width*0.24)

	poleZ := -opts.depth * 0.45
	bbFrontZ := opts.depth * 0.22
	poleR := mbkhpClamp(0.068*math.Sqrt(scaleW*scaleH), 0.038, 0.11)

	// Grounded concrete footing collar (y = 0..0.32).
	collarH := 0.28 * mbkhpClamp(scaleH, 0.5, 1.5)
	b.base.addCylinderY(0, 0, poleZ, poleR*3.2, poleR*2.7, collarH, 16, true, true)
	// Base anchor flange & 4 anchor bolts on top of concrete footing.
	b.steel.addCylinderY(0, collarH, poleZ, poleR*1.85, poleR*1.75, 0.03, 16, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := math.Cos(ang) * poleR * 1.42
		bz := poleZ + math.Sin(ang)*poleR*1.42
		b.frame.addCylinderY(bx, collarH+0.025, bz, poleR*0.22, poleR*0.22, 0.035, 6, true, true)
	}

	// Heavy galvanized steel gooseneck pole sweeping smoothly up and forward.
	bendStartY := rimY * 0.72
	bendTopY := rimY + 0.22*scaleH
	attachZ := bbFrontZ - 0.08
	pts := make([][3]float64, 0, 14)
	pts = append(pts, [3]float64{0, collarH * 0.5, poleZ})
	pts = append(pts, [3]float64{0, bendStartY, poleZ})
	const curveSteps = 10
	for i := 1; i <= curveSteps; i++ {
		t := float64(i) / float64(curveSteps)
		// Quadratic Bezier from (poleZ, bendStartY) -> (poleZ, bendTopY+0.28) -> (attachZ, bendTopY).
		u := 1.0 - t
		c1y := bendTopY + 0.24*scaleH
		c1z := poleZ + (attachZ-poleZ)*0.18
		y := u*u*bendStartY + 2*u*t*c1y + t*t*bendTopY
		z := u*u*poleZ + 2*u*t*c1z + t*t*attachZ
		pts = append(pts, [3]float64{0, y, z})
	}
	b.steel.addSweptPipe(pts, poleR, 14, true, true)

	// Gusset brace sleeve where gooseneck meets backboard mounting bracket.
	b.steel.addBox(0, rimY+0.12*scaleH, bbFrontZ-0.065, poleR*3.4, 0.26*scaleH, 0.11)
	b.steel.addTube(
		[3]float64{0, bendStartY + (bendTopY-bendStartY)*0.55, poleZ + (attachZ-poleZ)*0.32},
		[3]float64{0, rimY - 0.04, bbFrontZ - 0.045},
		poleR*0.42, poleR*0.38, 10, true, true,
	)

	// Fan-shaped perforated urban metal backboard.
	bbW := opts.width * 0.80
	bbH := bbW * 0.68
	bbThick := 0.036
	bbBotY := rimY - 0.13*scaleH
	b.backboard.addFanBackboard(0, bbBotY, bbFrontZ, bbW, bbH, bbThick, 18)

	// Dark rear horizontal & vertical reinforcement ribs on the metal backboard.
	b.frame.addBox(0, rimY+0.02, bbFrontZ-bbThick-0.015, bbW*0.86, 0.045, 0.03)
	b.frame.addBox(0, bbBotY+bbH*0.58, bbFrontZ-bbThick-0.015, bbW*0.66, 0.04, 0.03)
	for _, side := range []float64{-1, 1} {
		b.frame.addBox(side*bbW*0.24, bbBotY+bbH*0.42, bbFrontZ-bbThick-0.015, 0.04, bbH*0.68, 0.03)
	}
	// Bottom edge trim bar.
	b.frame.addBox(0, bbBotY+0.015, bbFrontZ-bbThick*0.5, bbW+0.012, 0.032, bbThick+0.012)

	// White painted shooter's square.
	sqW := mbkhpClamp(bbW*0.38, 0.30, 0.62)
	sqH := sqW * 0.74
	mbkhpAddShooterSquare(b, 0, rimY, bbFrontZ, sqW, sqH, 0.032)

	// Optional glowing LED buzzer bar across bottom & top edge when -lit=true.
	if opts.lit {
		b.led.addBox(0, bbBotY+0.022, bbFrontZ+0.008, bbW*0.92, 0.022, 0.014)
		b.led.addBox(0, bbBotY+bbH-0.02, bbFrontZ+0.008, bbW*0.34, 0.024, 0.016)
	}

	// Double-rim and metallic chain-link net.
	rimCenterZ := mbkhpAddRimAndBracket(b, 0, rimY, bbFrontZ, rimR, "street")
	if opts.net {
		mbkhpAddNet(b, 0, rimY, rimCenterZ, rimR, "street", rng)
	}
}

// ============================================================================
// Style 2: Pro Acrylic Arena Hydraulic Stanchion
// ============================================================================

func mbkhpBuildArena(b *mbkhpBuckets, opts mbkhpOptions, rng *mbkhpRNG) {
	rimY := opts.height
	scaleW := opts.width / mbkhpDefaultWidth
	scaleH := opts.height / mbkhpDefaultHeight
	rimR := mbkhpClamp(0.23*math.Min(scaleW, scaleH), 0.12, opts.width*0.24)

	bbFrontZ := opts.depth * 0.34
	baseFrontZ := -opts.depth * 0.16
	baseBackZ := -opts.depth * 0.92
	baseCenterZ := (baseFrontZ + baseBackZ) * 0.5
	baseDepth := baseFrontZ - baseBackZ
	baseW := mbkhpClamp(opts.width*0.58, 0.68, 1.30)
	baseH := mbkhpClamp(0.92*scaleH, 0.55, 1.25)

	// 4 heavy-duty rolling caster wheels & floor stabilizer feet touching y = 0.
	wheelR := 0.085
	wheelT := 0.055
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.36, 0.34} {
			wx := sx * (baseW * 0.42)
			wz := baseCenterZ + sz*baseDepth
			// Wheel tire (cylinder rotated around X/Z axis using addTube along X).
			b.rubber.addTube(
				[3]float64{wx - wheelT*0.5, wheelR, wz},
				[3]float64{wx + wheelT*0.5, wheelR, wz},
				wheelR, wheelR, 14, true, true,
			)
			// Caster steel fork.
			b.steel.addBox(wx, wheelR+0.055, wz, wheelT*1.35, 0.11, 0.09)
		}
	}
	// Front rubber floor anchor pads touching y = 0.
	for _, sx := range []float64{-1, 1} {
		b.rubber.addCylinderY(sx*baseW*0.36, 0, baseFrontZ-0.06, 0.065, 0.058, 0.04, 12, true, true)
		b.steel.addCylinderY(sx*baseW*0.36, 0.04, baseFrontZ-0.06, 0.028, 0.028, wheelR*1.4, 10, true, true)
	}

	// Heavy steel rolling chassis housing.
	chassisY0 := wheelR * 1.35
	b.base.addBox(0, chassisY0+baseH*0.5, baseCenterZ, baseW, baseH, baseDepth)
	// Rear counterweight ballast box.
	b.frame.addBox(0, chassisY0+baseH*0.44, baseBackZ-0.04, baseW*0.92, baseH*0.76, 0.10)

	// Thick safety foam front wedge & side wrap padding facing the court.
	padThick := 0.14
	b.padding.addTaperedBox(
		0, baseFrontZ+padThick*0.48,
		chassisY0-0.02, chassisY0+baseH*1.12,
		baseW+0.08, padThick*1.25,
		baseW+0.04, padThick*0.85,
	)
	// Side foam pads.
	for _, sx := range []float64{-1, 1} {
		b.padding.addBox(sx*(baseW*0.5+0.035), chassisY0+baseH*0.52, baseCenterZ+baseDepth*0.14, 0.07, baseH*0.96, baseDepth*0.72)
	}

	// Main angled hydraulic boom arm from stanchion base up to backboard spider mount.
	boomStart := [3]float64{0, chassisY0 + baseH*0.82, baseCenterZ - baseDepth*0.12}
	boomElbow := [3]float64{0, rimY + 0.18*scaleH, baseFrontZ + (bbFrontZ-baseFrontZ)*0.32}
	boomEnd := [3]float64{0, rimY + 0.16*scaleH, bbFrontZ - 0.14}

	// Lower angled boom section (heavy square steel beam + foam wrap).
	b.steel.addTube(boomStart, boomElbow, 0.095, 0.085, 8, true, true)
	// Padded safety sleeve on the forward-facing section of the angled boom.
	midBoom := [3]float64{
		0,
		boomStart[1] + (boomElbow[1]-boomStart[1])*0.58,
		boomStart[2] + (boomElbow[2]-boomStart[2])*0.58,
	}
	b.padding.addTube(boomStart, midBoom, 0.135, 0.125, 10, true, true)

	// Upper horizontal extension boom to backboard.
	b.steel.addTube(boomElbow, boomEnd, 0.082, 0.078, 8, true, true)
	// Hydraulic actuator piston strut beneath the main boom.
	b.steel.addTube(
		[3]float64{0, chassisY0 + baseH*0.48, baseFrontZ - 0.08},
		[3]float64{0, boomElbow[1] - 0.14, boomElbow[2] + 0.06},
		0.048, 0.036, 10, true, true,
	)
	// Twin lateral stabilizer struts from chassis shoulders to boom elbow.
	for _, sx := range []float64{-1, 1} {
		b.steel.addTube(
			[3]float64{sx * baseW * 0.34, chassisY0 + baseH*0.88, baseCenterZ},
			[3]float64{sx * 0.10, boomElbow[1] - 0.08, boomElbow[2] - 0.04},
			0.034, 0.030, 8, true, true,
		)
	}

	// Regulation rectangular tempered-glass backboard.
	bbW := opts.width
	bbH := bbW * 0.58
	bbThick := 0.022
	bbBotY := rimY - 0.15*scaleH
	bbMidY := bbBotY + bbH*0.5

	// Translucent tempered-glass slab.
	b.backboard.addBox(0, bbMidY, bbFrontZ-bbThick*0.5, bbW-0.06, bbH-0.06, bbThick)

	// Brushed aluminum outer perimeter frame.
	frameBar := 0.038
	frameD := bbThick + 0.022
	b.frame.addBox(0, bbBotY+frameBar*0.5, bbFrontZ-bbThick*0.5, bbW, frameBar, frameD)
	b.frame.addBox(0, bbBotY+bbH-frameBar*0.5, bbFrontZ-bbThick*0.5, bbW, frameBar, frameD)
	b.frame.addBox(-bbW*0.5+frameBar*0.5, bbMidY, bbFrontZ-bbThick*0.5, frameBar, bbH, frameD)
	b.frame.addBox(bbW*0.5-frameBar*0.5, bbMidY, bbFrontZ-bbThick*0.5, frameBar, bbH, frameD)

	// Arena bottom-edge safety foam backboard padding (wraps bottom + lower corners).
	b.padding.addBox(0, bbBotY-0.018, bbFrontZ-bbThick*0.5, bbW+0.04, 0.062, frameD+0.032)
	for _, sx := range []float64{-1, 1} {
		b.padding.addBox(sx*(bbW*0.5+0.016), bbBotY+bbH*0.16, bbFrontZ-bbThick*0.5, 0.055, bbH*0.36, frameD+0.030)
	}

	// 4-point steel H-frame spider mount behind the glass connecting to boomEnd.
	spiderZ := bbFrontZ - bbThick - 0.055
	b.steel.addBox(0, bbMidY, spiderZ, 0.14, 0.22, 0.09)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			b.steel.addTube(
				[3]float64{0, bbMidY, spiderZ},
				[3]float64{sx * bbW * 0.42, bbMidY + sy*bbH*0.38, bbFrontZ - bbThick - 0.012},
				0.026, 0.022, 8, true, true,
			)
		}
	}
	b.steel.addTube(boomEnd, [3]float64{0, bbMidY, spiderZ}, 0.065, 0.060, 8, true, true)

	// Crisp white painted outer border & shooter's square.
	mbkhpAddRectBorderPaint(b, 0, bbBotY, bbFrontZ, bbW, bbH, 0.042, 0.032)
	sqW := mbkhpClamp(bbW*0.33, 0.34, 0.62)
	sqH := sqW * 0.74
	mbkhpAddShooterSquare(b, 0, rimY, bbFrontZ, sqW, sqH, 0.034)

	// Perimeter red LED buzzer strip around backboard edge (glows when -lit=true).
	mbkhpAddBuzzerBorderLED(b, 0, bbBotY, bbFrontZ, bbW-0.01, bbH-0.01, 0.016)

	// Top-mounted dual-faced LED Shot-Clock box on vertical mast.
	mastTopY := bbBotY + bbH + 0.34*scaleH
	b.steel.addCylinderY(0, bbBotY+bbH-0.02, bbFrontZ-0.06, 0.032, 0.030, 0.36*scaleH, 10, true, true)
	clockW := mbkhpClamp(bbW*0.34, 0.42, 0.68)
	clockH := clockW * 0.56
	clockD := 0.16
	clockCenterY := mastTopY + clockH*0.42
	b.frame.addBox(0, clockCenterY, bbFrontZ-0.06, clockW, clockH, clockD)
	// Glowing 24-second shot-clock LED digit bars (front & rear faces).
	for _, zSide := range []float64{-1, 1} {
		zLED := bbFrontZ - 0.06 + zSide*(clockD*0.5+0.004)
		// "2" digit bars on left, "4" digit bars on right.
		dW := clockW * 0.18
		dH := clockH * 0.56
		lx := -clockW * 0.16
		rx := clockW * 0.16
		bar := 0.018
		// Left digit ("2")
		b.led.addBox(lx, clockCenterY+dH*0.45, zLED, dW, bar, 0.008)
		b.led.addBox(lx, clockCenterY, zLED, dW, bar, 0.008)
		b.led.addBox(lx, clockCenterY-dH*0.45, zLED, dW, bar, 0.008)
		b.led.addBox(lx+dW*0.45, clockCenterY+dH*0.22, zLED, bar, dH*0.46, 0.008)
		b.led.addBox(lx-dW*0.45, clockCenterY-dH*0.22, zLED, bar, dH*0.46, 0.008)
		// Right digit ("4")
		b.led.addBox(rx-dW*0.45, clockCenterY+dH*0.22, zLED, bar, dH*0.46, 0.008)
		b.led.addBox(rx, clockCenterY, zLED, dW, bar, 0.008)
		b.led.addBox(rx+dW*0.45, clockCenterY, zLED, bar, dH*0.92, 0.008)
	}

	// Breakaway orange rim & braided white nylon net.
	rimCenterZ := mbkhpAddRimAndBracket(b, 0, rimY, bbFrontZ, rimR, "arena")
	if opts.net {
		mbkhpAddNet(b, 0, rimY, rimCenterZ, rimR, "arena", rng)
	}
}

// ============================================================================
// Style 3: Portable Driveway Hoop (Water-Weighted Molded Base + Angled Pole)
// ============================================================================

func mbkhpBuildDriveway(b *mbkhpBuckets, opts mbkhpOptions, rng *mbkhpRNG) {
	rimY := opts.height
	scaleW := opts.width / mbkhpDefaultWidth
	scaleH := opts.height / mbkhpDefaultHeight
	rimR := mbkhpClamp(0.23*math.Min(scaleW, scaleH), 0.12, opts.width*0.24)

	bbFrontZ := opts.depth * 0.20
	baseBackZ := -opts.depth * 0.80
	baseFrontZ := -opts.depth * 0.02
	baseCenterZ := (baseFrontZ + baseBackZ) * 0.5
	baseDepth := baseFrontZ - baseBackZ
	baseW := mbkhpClamp(opts.width*0.52, 0.62, 1.15)
	baseH := 0.24

	// Water-weighted molded black HDPE plastic base resting solidly at y = 0.
	b.base.addTaperedBox(0, baseCenterZ, 0, baseH, baseW, baseDepth, baseW*0.86, baseDepth*0.88)
	// Raised rear ballast hump & water-filler cap.
	b.base.addTaperedBox(0, baseBackZ+baseDepth*0.28, baseH*0.85, baseH*1.38, baseW*0.76, baseDepth*0.44, baseW*0.64, baseDepth*0.34)
	b.frame.addCylinderY(0, baseH*1.36, baseBackZ+baseDepth*0.22, 0.045, 0.042, 0.032, 12, true, true)

	// Two front transport rolling wheels on axle touching y = 0.
	wheelR := 0.062
	wheelT := 0.038
	for _, sx := range []float64{-1, 1} {
		wx := sx * (baseW * 0.44)
		b.rubber.addTube(
			[3]float64{wx - wheelT*0.5, wheelR, baseFrontZ - 0.04},
			[3]float64{wx + wheelT*0.5, wheelR, baseFrontZ - 0.04},
			wheelR, wheelR, 14, true, true,
		)
	}
	b.steel.addTube(
		[3]float64{-baseW * 0.46, wheelR, baseFrontZ - 0.04},
		[3]float64{baseW * 0.46, wheelR, baseFrontZ - 0.04},
		0.014, 0.014, 8, true, true,
	)

	// Angled telescoping round steel pole rising from front pocket of base toward backboard.
	poleR := mbkhpClamp(0.046*math.Sqrt(scaleW*scaleH), 0.030, 0.075)
	poleBot := [3]float64{0, baseH * 0.72, baseFrontZ - baseDepth*0.18}
	poleMid := [3]float64{0, rimY * 0.56, poleBot[2] + (bbFrontZ-0.14-poleBot[2])*0.55}
	poleTop := [3]float64{0, rimY + 0.16*scaleH, bbFrontZ - 0.14}

	// Lower & upper telescoping pole sections + height-adjustment collar.
	b.steel.addTube(poleBot, poleMid, poleR*1.08, poleR*1.02, 14, true, true)
	b.steel.addTube(poleMid, poleTop, poleR*0.92, poleR*0.88, 14, true, true)
	b.frame.addTube(
		[3]float64{0, poleMid[1] - 0.06, poleMid[2] - 0.01},
		[3]float64{0, poleMid[1] + 0.06, poleMid[2] + 0.01},
		poleR*1.28, poleR*1.28, 14, true, true,
	)

	// Protective foam pole pad wrapping lower half of pole.
	padStart := [3]float64{0, baseH + 0.06, poleBot[2] + (poleMid[2]-poleBot[2])*0.08}
	padEnd := [3]float64{0, rimY * 0.48, poleBot[2] + (poleMid[2]-poleBot[2])*0.85}
	b.padding.addTube(padStart, padEnd, poleR*1.58, poleR*1.52, 12, true, true)

	// Twin diagonal steel support struts from rear base corners up to mid-pole.
	for _, sx := range []float64{-1, 1} {
		b.steel.addTube(
			[3]float64{sx * baseW * 0.36, baseH * 0.92, baseBackZ + baseDepth*0.16},
			[3]float64{sx * poleR * 0.9, rimY * 0.36, poleBot[2] + (poleMid[2]-poleBot[2])*0.58},
			0.020, 0.018, 8, true, true,
		)
	}

	// Rectangular polycarbonate backboard.
	bbW := opts.width * 0.86
	bbH := bbW * 0.62
	bbThick := 0.018
	bbBotY := rimY - 0.14*scaleH
	bbMidY := bbBotY + bbH*0.5

	// Slightly translucent polycarbonate slab.
	b.backboard.addBox(0, bbMidY, bbFrontZ-bbThick*0.5, bbW-0.05, bbH-0.05, bbThick)

	// Dark molded outer trim frame.
	frameBar := 0.036
	frameD := bbThick + 0.018
	b.frame.addBox(0, bbBotY+frameBar*0.5, bbFrontZ-bbThick*0.5, bbW, frameBar, frameD)
	b.frame.addBox(0, bbBotY+bbH-frameBar*0.5, bbFrontZ-bbThick*0.5, bbW, frameBar, frameD)
	b.frame.addBox(-bbW*0.5+frameBar*0.5, bbMidY, bbFrontZ-bbThick*0.5, frameBar, bbH, frameD)
	b.frame.addBox(bbW*0.5-frameBar*0.5, bbMidY, bbFrontZ-bbThick*0.5, frameBar, bbH, frameD)

	// Rear Y-bracket mounting poleTop to backboard corners.
	b.steel.addBox(0, rimY+0.06*scaleH, bbFrontZ-0.09, 0.16, 0.24, 0.12)
	for _, sx := range []float64{-1, 1} {
		b.steel.addTube(
			poleTop,
			[3]float64{sx * bbW * 0.32, bbBotY + bbH*0.74, bbFrontZ - bbThick - 0.01},
			0.020, 0.018, 8, true, true,
		)
		b.steel.addTube(
			[3]float64{0, rimY - 0.04, bbFrontZ - 0.11},
			[3]float64{sx * bbW * 0.28, bbBotY + bbH*0.18, bbFrontZ - bbThick - 0.01},
			0.018, 0.016, 8, true, true,
		)
	}

	// White painted border & shooter's square.
	mbkhpAddRectBorderPaint(b, 0, bbBotY, bbFrontZ, bbW, bbH, 0.040, 0.028)
	sqW := mbkhpClamp(bbW*0.35, 0.30, 0.58)
	sqH := sqW * 0.74
	mbkhpAddShooterSquare(b, 0, rimY, bbFrontZ, sqW, sqH, 0.030)

	// Optional LED backboard perimeter strip when -lit=true.
	if opts.lit {
		mbkhpAddBuzzerBorderLED(b, 0, bbBotY, bbFrontZ, bbW-0.01, bbH-0.01, 0.014)
	}

	// Orange rim & braided white nylon net.
	rimCenterZ := mbkhpAddRimAndBracket(b, 0, rimY, bbFrontZ, rimR, "driveway")
	if opts.net {
		mbkhpAddNet(b, 0, rimY, rimCenterZ, rimR, "driveway", rng)
	}
}

// ============================================================================
// Scene Assembly, Grounding, PBR Materials & GLB Export
// ============================================================================

func mbkhpBuildScene(opts mbkhpOptions) (*scenemodel.Built, mbkhpResult, error) {
	b := mbkhpNewBuckets()
	rng := mbkhpNewRNG(opts.seed)

	switch opts.style {
	case "street":
		mbkhpBuildStreet(b, opts, rng)
	case "arena":
		mbkhpBuildArena(b, opts, rng)
	case "driveway":
		mbkhpBuildDriveway(b, opts, rng)
	default:
		return nil, mbkhpResult{}, fmt.Errorf("gen mesh basketball: unsupported style %q", opts.style)
	}

	// Ground entire mesh assembly cleanly at y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
	}

	// Configure style-specific PBR materials.
	steelMat := scenemodel.Material{
		Name:      "steel_pole",
		BaseColor: math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.68, W: 1},
		Roughness: 0.42,
		Metallic:  0.86,
	}
	frameMat := scenemodel.Material{
		Name:      "frame_trim",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1},
		Roughness: 0.46,
		Metallic:  0.55,
	}
	backboardMat := scenemodel.Material{
		Name:      "backboard_metal",
		BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1},
		Roughness: 0.52,
		Metallic:  0.35,
	}
	paintMat := scenemodel.Material{
		Name:      "shooter_square_paint",
		BaseColor: math3d.Vec4{X: 0.96, Y: 0.96, Z: 0.96, W: 1},
		Roughness: 0.42,
		Metallic:  0.0,
	}
	paddingMat := scenemodel.Material{
		Name:      "safety_foam_padding",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.46, W: 1},
		Roughness: 0.84,
		Metallic:  0.0,
	}
	baseMat := scenemodel.Material{
		Name:      "concrete_collar",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.52, W: 1},
		Roughness: 0.92,
		Metallic:  0.0,
	}
	rubberMat := scenemodel.Material{
		Name:      "rubber_wheels",
		BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1},
		Roughness: 0.86,
		Metallic:  0.0,
	}
	rimMat := scenemodel.Material{
		Name:      "rim_orange",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.26, Z: 0.04, W: 1},
		Roughness: 0.30,
		Metallic:  0.62,
	}
	netMat := scenemodel.Material{
		Name:      "nylon_net",
		BaseColor: math3d.Vec4{X: 0.95, Y: 0.95, Z: 0.93, W: 1},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	ledMat := scenemodel.Material{
		Name:      "led_buzzer_clock",
		BaseColor: math3d.Vec4{X: 0.24, Y: 0.05, Z: 0.05, W: 1},
		Roughness: 0.25,
		Metallic:  0.10,
	}

	switch opts.style {
	case "street":
		steelMat.Name = "galvanized_steel"
		steelMat.BaseColor = math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.63, W: 1}
		steelMat.Roughness = 0.48
		steelMat.Metallic = 0.84
		netMat.Name = "chain_link_net"
		netMat.BaseColor = math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1}
		netMat.Roughness = 0.34
		netMat.Metallic = 0.90
	case "arena":
		steelMat.Name = "stanchion_steel"
		steelMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1}
		steelMat.Roughness = 0.36
		steelMat.Metallic = 0.78
		frameMat.Name = "aluminum_frame"
		frameMat.BaseColor = math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1}
		frameMat.Roughness = 0.26
		frameMat.Metallic = 0.88
		backboardMat.Name = "tempered_glass_backboard"
		backboardMat.BaseColor = math3d.Vec4{X: 0.82, Y: 0.92, Z: 0.96, W: 0.30}
		backboardMat.Roughness = 0.06
		backboardMat.Metallic = 0.05
		backboardMat.AlphaMode = render3d.AlphaBlend
		baseMat.Name = "stanchion_chassis"
		baseMat.BaseColor = math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.17, W: 1}
		baseMat.Roughness = 0.44
		baseMat.Metallic = 0.70
	case "driveway":
		steelMat.Name = "powdercoated_pole"
		steelMat.BaseColor = math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1}
		steelMat.Roughness = 0.40
		steelMat.Metallic = 0.65
		backboardMat.Name = "polycarbonate_backboard"
		backboardMat.BaseColor = math3d.Vec4{X: 0.86, Y: 0.91, Z: 0.95, W: 0.42}
		backboardMat.Roughness = 0.12
		backboardMat.Metallic = 0.04
		backboardMat.AlphaMode = render3d.AlphaBlend
		baseMat.Name = "weighted_plastic_base"
		baseMat.BaseColor = math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1}
		baseMat.Roughness = 0.62
		baseMat.Metallic = 0.0
		paddingMat.BaseColor = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1}
	}

	if opts.lit {
		ledMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.18, Z: 0.08, W: 1}
		ledMat.Roughness = 0.14
		ledMat.Emissive = math3d.Vec3{X: 2.2, Y: 0.25, Z: 0.08}
	}

	type mbkhpEntry struct {
		sub *mbkhpSubmesh
		mat scenemodel.Material
	}
	entries := []mbkhpEntry{
		{b.steel, steelMat},
		{b.frame, frameMat},
		{b.backboard, backboardMat},
		{b.paint, paintMat},
		{b.padding, paddingMat},
		{b.base, baseMat},
		{b.rubber, rubberMat},
		{b.rim, rimMat},
		{b.net, netMat},
		{b.led, ledMat},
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
	node := scene3d.NewNode("basketball_hoop")
	if err := root.AddChild(node); err != nil {
		return nil, mbkhpResult{}, fmt.Errorf("gen mesh basketball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"basketball_hoop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "basketball_hoop",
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

	rep := mbkhpResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Net:       opts.net,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbkhpCleanVec3(bMin),
		BoundsMax: mbkhpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbkhpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbkhpWriteGLB(outPath string, opts mbkhpOptions) (mbkhpResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbkhpResult{}, errors.New("gen mesh basketball: output path is required")
	}
	built, rep, err := mbkhpBuildScene(opts)
	if err != nil {
		return mbkhpResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbkhpResult{}, fmt.Errorf("gen mesh basketball: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbkhpResult{}, fmt.Errorf("gen mesh basketball: mkdir: %w", err)
	}
	if err := mbkhpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbkhpResult{}, fmt.Errorf("gen mesh basketball: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbkhpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbasketball-*.tmp")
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
