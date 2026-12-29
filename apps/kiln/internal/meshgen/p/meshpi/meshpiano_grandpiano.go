package meshpi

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

// mgrdpCommand builds the concert, salon and antique styles of kiln gen mesh piano, the models kiln gen mesh grandpiano made before it was merged into piano.
var mgrdpCommand = &clikit.Command{
	Name:   "meshpiano",
	Define: mgrdpDefine,
}

const (
	mgrdpDefaultStyle = "concert"
	mgrdpDefaultLid   = 33.75
	mgrdpDefaultBench = true
	mgrdpDefaultSeed  = int64(1)
	mgrdpMinDim       = 0.50
	mgrdpMaxDim       = 10.0
	mgrdpCylSegs      = 14
	mgrdpMaxLidAngle  = math.Pi / 4.0 // full stick
	mgrdpMaxLidDeg    = 45.0
)

type mgrdpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lid    float64
	Bench  bool
	Seed   int64
}

type mgrdpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lid       float64    `json:"lid"`
	Bench     bool       `json:"bench"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrdpResult struct {
	clikit.Result
	mgrdpReport
}

func mgrdpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lid     float64
		bench   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrdpDefaultStyle, "grand piano `style`: concert, salon, or antique")
	fs.Float64Var(&width, "width", 0, "piano body width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "piano length from keybed to tail in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "closed piano height in `metres` (0 uses style default)")
	fs.Float64Var(&lid, "lid-angle", mgrdpDefaultLid, "propped lid opening `angle` in degrees (0..45)")
	fs.BoolVar(&bench, "bench", mgrdpDefaultBench, "include tufted pianist bench in front of keyboard")
	fs.Int64Var(&seed, "seed", mgrdpDefaultSeed, "deterministic PRNG `seed` for sheet music and micro variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh piano takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh piano needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgrdpValidStyle(style) {
			return clikit.Usagef("-style must be concert, salon, or antique, got %q", style)
		}

		if err := mgrdpValidateDim("-width", width); err != nil {
			return err
		}
		if err := mgrdpValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mgrdpValidateDim("-height", height); err != nil {
			return err
		}
		if !mgrdpIsFinite(lid) || lid < 0 || lid > mgrdpMaxLidDeg {
			return clikit.Usagef("-lid-angle must be finite and in [0, %v], got %v", mgrdpMaxLidDeg, lid)
		}

		opts := mgrdpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lid:    lid / mgrdpMaxLidDeg,
			Bench:  bench,
			Seed:   seed,
		}

		rep, err := mgrdpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrdpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpiano"},
			mgrdpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lid=%.2f, bench=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lid, rep.Bench, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgrdpValidStyle(style string) bool {
	switch style {
	case "concert", "salon", "antique":
		return true
	default:
		return false
	}
}

func mgrdpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrdpValidateDim(flagName string, v float64) error {
	if !mgrdpIsFinite(v) || v < 0 {
		return clikit.Usagef("%s must be finite and >= 0, got %v", flagName, v)
	}
	if v > 0 && (v < mgrdpMinDim || v > mgrdpMaxDim) {
		return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", flagName, mgrdpMinDim, mgrdpMaxDim, v)
	}
	return nil
}

func mgrdpResolveDims(opts mgrdpOptions) (w, d, h float64) {
	switch opts.Style {
	case "salon":
		w, d, h = 1.48, 1.82, 0.98
	case "antique":
		w, d, h = 1.52, 2.12, 1.01
	default: // concert
		w, d, h = 1.56, 2.74, 1.02
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mgrdpRNG struct {
	state uint64
}

func mgrdpNewRNG(seed int64) *mgrdpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrdpRNG{state: s}
}

func (r *mgrdpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrdpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgrdpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette & Geometry Helpers
// -----------------------------------------------------------------------------

type mgrdpMatSpec struct {
	name        string
	color       [4]float32
	roughness   float32
	metallic    float32
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mgrdpMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgrdpParts struct {
	body        *mgrdpMesh // style primary case: ebony lacquer / pearl lacquer / mahogany
	soundboard  *mgrdpMesh // warm Sitka spruce soundboard & wooden bridges
	harp        *mgrdpMesh // cast-gold iron harp frame
	brass       *mgrdpMesh // pedals, hinges, casters, ferrules, candelabras
	gildedTrim  *mgrdpMesh // antique gilded scrollwork & decorative inlays
	steel       *mgrdpMesh // treble strings, tuning pins, lyre rods
	copper      *mgrdpMesh // overstrung copper-wound bass strings
	ivoryKeys   *mgrdpMesh // 52 white keys
	ebonyKeys   *mgrdpMesh // 36 black sharp/flat keys & dark felt/accents
	crimsonFelt *mgrdpMesh // nameboard felt & lid rest bumpers
	sheetMusic  *mgrdpMesh // sheet music pages & antique candle wax
	leather     *mgrdpMesh // tufted pianist bench cushion
}

func mgrdpNewParts() *mgrdpParts {
	return &mgrdpParts{
		body:        &mgrdpMesh{},
		soundboard:  &mgrdpMesh{},
		harp:        &mgrdpMesh{},
		brass:       &mgrdpMesh{},
		gildedTrim:  &mgrdpMesh{},
		steel:       &mgrdpMesh{},
		copper:      &mgrdpMesh{},
		ivoryKeys:   &mgrdpMesh{},
		ebonyKeys:   &mgrdpMesh{},
		crimsonFelt: &mgrdpMesh{},
		sheetMusic:  &mgrdpMesh{},
		leather:     &mgrdpMesh{},
	}
}

func (p *mgrdpParts) allMeshes() []*mgrdpMesh {
	return []*mgrdpMesh{
		p.body,
		p.soundboard,
		p.harp,
		p.brass,
		p.gildedTrim,
		p.steel,
		p.copper,
		p.ivoryKeys,
		p.ebonyKeys,
		p.crimsonFelt,
		p.sheetMusic,
		p.leather,
	}
}

type mgrdpTransform struct {
	active bool
	pivot  [3]float64
	axis   byte // 'x', 'y', or 'z'
	cosA   float64
	sinA   float64
}

func mgrdpIdentity() mgrdpTransform {
	return mgrdpTransform{}
}

func mgrdpRotateZ(px, py, pz, angle float64) mgrdpTransform {
	if math.Abs(angle) < 1e-9 {
		return mgrdpTransform{}
	}
	return mgrdpTransform{
		active: true,
		pivot:  [3]float64{px, py, pz},
		axis:   'z',
		cosA:   math.Cos(angle),
		sinA:   math.Sin(angle),
	}
}

func mgrdpRotateX(px, py, pz, angle float64) mgrdpTransform {
	if math.Abs(angle) < 1e-9 {
		return mgrdpTransform{}
	}
	return mgrdpTransform{
		active: true,
		pivot:  [3]float64{px, py, pz},
		axis:   'x',
		cosA:   math.Cos(angle),
		sinA:   math.Sin(angle),
	}
}

func (t mgrdpTransform) apply(p [3]float64) [3]float64 {
	if !t.active {
		return p
	}
	dx := p[0] - t.pivot[0]
	dy := p[1] - t.pivot[1]
	dz := p[2] - t.pivot[2]
	switch t.axis {
	case 'z':
		rx := dx*t.cosA - dy*t.sinA
		ry := dx*t.sinA + dy*t.cosA
		return [3]float64{t.pivot[0] + rx, t.pivot[1] + ry, t.pivot[2] + dz}
	case 'x':
		ry := dy*t.cosA - dz*t.sinA
		rz := dy*t.sinA + dz*t.cosA
		return [3]float64{t.pivot[0] + dx, t.pivot[1] + ry, t.pivot[2] + rz}
	case 'y':
		rx := dx*t.cosA + dz*t.sinA
		rz := -dx*t.sinA + dz*t.cosA
		return [3]float64{t.pivot[0] + rx, t.pivot[1] + dy, t.pivot[2] + rz}
	default:
		return p
	}
}

func (m *mgrdpMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mgrdpMesh) addTriT(xf mgrdpTransform, p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	m.addTri(xf.apply(p0), xf.apply(p1), xf.apply(p2), uv0, uv1, uv2)
}

func (m *mgrdpMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx := e1[1]*e2[2] - e1[2]*e2[1]
	ny := e1[2]*e2[0] - e1[0]*e2[2]
	nz := e1[0]*e2[1] - e1[1]*e2[0]
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nLen), Y: float32(ny / nLen), Z: float32(nz / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mgrdpMesh) addQuadT(xf mgrdpTransform, p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	m.addQuad(xf.apply(p0), xf.apply(p1), xf.apply(p2), xf.apply(p3), uv0, uv1, uv2, uv3)
}

func (m *mgrdpMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxT(mgrdpIdentity(), cx, cy, cz, sx, sy, sz)
}

func (m *mgrdpMesh) addBoxT(xf mgrdpTransform, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuadT(xf, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	m.addQuadT(xf, [3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	m.addQuadT(xf, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	m.addQuadT(xf, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	m.addQuadT(xf, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	m.addQuadT(xf, [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// addCylinderY builds a vertical tapered cylinder between y0 (radius r0) and y1 (radius r1).
func (m *mgrdpMesh) addCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0+1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(p10, p00, p01, p11,
			[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, y1 - y0}, [2]float64{u1, y1 - y0})

		if capTop && r1 > 1e-6 {
			m.addTri([3]float64{cx, y1, cz}, p11, p01,
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if capBot && r0 > 1e-6 {
			m.addTri([3]float64{cx, y0, cz}, p00, p10,
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

// addTube builds a cylinder connecting arbitrary 3D points pA and pB with radius r.
func (m *mgrdpMesh) addTube(pA, pB [3]float64, r float64, segs int) {
	if r <= 1e-6 || segs < 3 {
		return
	}
	dx, dy, dz := pB[0]-pA[0], pB[1]-pA[1], pB[2]-pA[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Choose perpendicular reference axis.
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	// u = normalize(cross(axis, ref))
	ux := ay*ref[2] - az*ref[1]
	uy := az*ref[0] - ax*ref[2]
	uz := ax*ref[1] - ay*ref[0]
	uLen := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/uLen, uy/uLen, uz/uLen

	// v = cross(axis, u)
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	pt := func(base [3]float64, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + r*(c*ux+s*vx),
			base[1] + r*(c*uy+s*vy),
			base[2] + r*(c*uz+s*vz),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		q00 := pt(pA, a0)
		q10 := pt(pA, a1)
		q11 := pt(pB, a1)
		q01 := pt(pB, a0)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(q00, q10, q11, q01,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		m.addTri(pA, q10, q00, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		m.addTri(pB, q01, q11, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
	}
}

// addLatheY builds a multi-profile turned shaft (legs, balusters, candlesticks) around (cx, cz).
func (m *mgrdpMesh) addLatheY(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		y0, r0 := profile[k][0], profile[k][1]
		y1, r1 := profile[k+1][0], profile[k+1][1]
		if y1 <= y0+1e-6 {
			continue
		}
		m.addCylinderY(cx, cz, y0, y1, r0, r1, segs, k == 0, k == len(profile)-2)
	}
}

// -----------------------------------------------------------------------------
// Grand Piano S-Curve Planform Math
// -----------------------------------------------------------------------------

type mgrdpPlanform struct {
	w           float64
	d           float64
	halfW       float64
	zKeyFront   float64 // front of keyboard bed (+Z)
	zRimFront   float64 // front of curved rim case (behind keybed)
	zTail       float64 // rear tip of tail (-Z)
	tailR       float64 // semicircular tail radius
	zTailCenter float64 // zTail + tailR
	xTailCenter float64 // -halfW + tailR
	zCheekBack  float64 // end of straight treble cheek before S-bend
}

func mgrdpNewPlanform(w, d float64) mgrdpPlanform {
	halfW := w * 0.5
	zKeyFront := d * 0.5
	zTail := -d * 0.5
	keybedDepth := math.Min(0.30, d*0.18)
	zRimFront := zKeyFront - keybedDepth
	tailR := math.Min(w*0.29, (zRimFront-zTail)*0.30)
	zTailCenter := zTail + tailR
	xTailCenter := -halfW + tailR
	cheekLen := math.Min(0.24, (zRimFront-zTailCenter)*0.22)
	zCheekBack := zRimFront - cheekLen
	return mgrdpPlanform{
		w:           w,
		d:           d,
		halfW:       halfW,
		zKeyFront:   zKeyFront,
		zRimFront:   zRimFront,
		zTail:       zTail,
		tailR:       tailR,
		zTailCenter: zTailCenter,
		xTailCenter: xTailCenter,
		zCheekBack:  zCheekBack,
	}
}

// xBoundsAtZ returns the bass (-X) and treble (+X) outer rim X coordinates at a given Z in [zTail, zRimFront].
func (pf mgrdpPlanform) xBoundsAtZ(z float64) (xLeft, xRight float64) {
	if z < pf.zTail {
		z = pf.zTail
	}
	if z > pf.zRimFront {
		z = pf.zRimFront
	}

	// Tail semicircular arc region.
	if z < pf.zTailCenter {
		dz := pf.zTailCenter - z
		radSq := pf.tailR*pf.tailR - dz*dz
		if radSq < 0 {
			radSq = 0
		}
		dx := math.Sqrt(radSq)
		return pf.xTailCenter - dx, pf.xTailCenter + dx
	}

	// Bass spine is straight along -halfW.
	xLeft = -pf.halfW

	// Treble straight cheek near front.
	if z >= pf.zCheekBack {
		return xLeft, pf.halfW
	}

	// Smooth S-curve bentside connecting (+halfW, zCheekBack) to (xTailRight, zTailCenter).
	// Using cubic smoothstep S(t) = 3t^2 - 2t^3 with slight asymmetric waist pull for iconic grand silhouette.
	span := pf.zCheekBack - pf.zTailCenter
	if span <= 1e-6 {
		return xLeft, pf.halfW
	}
	t := (pf.zCheekBack - z) / span // 0 at cheek, 1 at tail join
	// Shape curve: slightly quicker inward curve near the cheek, gentle convex sweep to tail.
	s := t * t * (3.0 - 2.0*t)
	sWaist := math.Pow(s, 0.85)
	xTailRight := pf.xTailCenter + pf.tailR
	xRight = pf.halfW + (xTailRight-pf.halfW)*sWaist
	return xLeft, xRight
}

// sampleSlices returns ordered Z values from zRimFront down to zTail with extra density along the tail curve.
func (pf mgrdpPlanform) sampleSlices() []float64 {
	const (
		nBody = 22
		nTail = 12
	)
	zs := make([]float64, 0, nBody+nTail+1)
	for i := 0; i < nBody; i++ {
		t := float64(i) / float64(nBody)
		zs = append(zs, pf.zRimFront+(pf.zTailCenter-pf.zRimFront)*t)
	}
	for i := 0; i <= nTail; i++ {
		ang := float64(i) / float64(nTail) * (math.Pi * 0.5)
		zs = append(zs, pf.zTailCenter-pf.tailR*math.Sin(ang))
	}
	return zs
}

// addSlab builds a closed 3D curved slab matching the piano planform (inset by margin) between yBot and yTop.
func (pf mgrdpPlanform) addSlab(m *mgrdpMesh, xf mgrdpTransform, yBot, yTop, inset float64, zStart float64) {
	zs := pf.sampleSlices()
	type slice struct {
		z, xl, xr float64
	}
	slices := make([]slice, 0, len(zs))
	for _, z := range zs {
		if z > zStart+1e-6 {
			continue
		}
		xl, xr := pf.xBoundsAtZ(z)
		xl += inset
		xr -= inset
		if xr <= xl+0.008 {
			// Taper cleanly to a narrow point at the very tail tip.
			mid := 0.5 * (xl + xr)
			xl = mid - 0.004
			xr = mid + 0.004
		}
		slices = append(slices, slice{z: z, xl: xl, xr: xr})
	}
	if len(slices) < 2 {
		return
	}

	// Front cap at slices[0].z (+Z).
	s0 := slices[0]
	m.addQuadT(xf,
		[3]float64{s0.xl, yBot, s0.z},
		[3]float64{s0.xr, yBot, s0.z},
		[3]float64{s0.xr, yTop, s0.z},
		[3]float64{s0.xl, yTop, s0.z},
		[2]float64{0, 0}, [2]float64{s0.xr - s0.xl, 0}, [2]float64{s0.xr - s0.xl, yTop - yBot}, [2]float64{0, yTop - yBot},
	)

	// Rear cap at slices[last].z (-Z).
	sl := slices[len(slices)-1]
	m.addQuadT(xf,
		[3]float64{sl.xr, yBot, sl.z},
		[3]float64{sl.xl, yBot, sl.z},
		[3]float64{sl.xl, yTop, sl.z},
		[3]float64{sl.xr, yTop, sl.z},
		[2]float64{0, 0}, [2]float64{sl.xr - sl.xl, 0}, [2]float64{sl.xr - sl.xl, yTop - yBot}, [2]float64{0, yTop - yBot},
	)

	// Strip quads for top, bottom, bass (-X) wall, treble (+X) wall.
	for i := 0; i < len(slices)-1; i++ {
		a := slices[i]
		b := slices[i+1]
		dz := math.Abs(a.z - b.z)

		// Top (+Y)
		m.addQuadT(xf,
			[3]float64{a.xl, yTop, a.z},
			[3]float64{a.xr, yTop, a.z},
			[3]float64{b.xr, yTop, b.z},
			[3]float64{b.xl, yTop, b.z},
			[2]float64{a.xl, a.z}, [2]float64{a.xr, a.z}, [2]float64{b.xr, b.z}, [2]float64{b.xl, b.z},
		)
		// Bottom (-Y)
		m.addQuadT(xf,
			[3]float64{b.xl, yBot, b.z},
			[3]float64{b.xr, yBot, b.z},
			[3]float64{a.xr, yBot, a.z},
			[3]float64{a.xl, yBot, a.z},
			[2]float64{b.xl, b.z}, [2]float64{b.xr, b.z}, [2]float64{a.xr, a.z}, [2]float64{a.xl, a.z},
		)
		// Treble (+X) outer side wall
		m.addQuadT(xf,
			[3]float64{a.xr, yBot, a.z},
			[3]float64{b.xr, yBot, b.z},
			[3]float64{b.xr, yTop, b.z},
			[3]float64{a.xr, yTop, a.z},
			[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, yTop - yBot}, [2]float64{0, yTop - yBot},
		)
		// Bass (-X) outer side wall
		m.addQuadT(xf,
			[3]float64{b.xl, yBot, b.z},
			[3]float64{a.xl, yBot, a.z},
			[3]float64{a.xl, yTop, a.z},
			[3]float64{b.xl, yTop, b.z},
			[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, yTop - yBot}, [2]float64{0, yTop - yBot},
		)
	}
}

// addRimWall builds a hollow perimeter rim around the S-curved piano contour between yBot and yTop.
func (pf mgrdpPlanform) addRimWall(m *mgrdpMesh, yBot, yTop, thick float64) {
	zs := pf.sampleSlices()
	type ring struct {
		z, oxL, oxR, ixL, ixR float64
	}
	rings := make([]ring, 0, len(zs))
	for _, z := range zs {
		oxL, oxR := pf.xBoundsAtZ(z)
		ixL := oxL + thick
		ixR := oxR - thick
		if ixR < ixL {
			mid := 0.5 * (oxL + oxR)
			ixL, ixR = mid, mid
		}
		rings = append(rings, ring{z: z, oxL: oxL, oxR: oxR, ixL: ixL, ixR: ixR})
	}
	if len(rings) < 2 {
		return
	}

	for i := 0; i < len(rings)-1; i++ {
		a := rings[i]
		b := rings[i+1]
		dz := math.Abs(a.z - b.z)
		hWall := yTop - yBot

		// Treble (+X) outer wall
		m.addQuad(
			[3]float64{a.oxR, yBot, a.z}, [3]float64{b.oxR, yBot, b.z},
			[3]float64{b.oxR, yTop, b.z}, [3]float64{a.oxR, yTop, a.z},
			[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, hWall}, [2]float64{0, hWall},
		)
		// Treble (+X) inner wall (faces inward toward -X)
		m.addQuad(
			[3]float64{b.ixR, yBot, b.z}, [3]float64{a.ixR, yBot, a.z},
			[3]float64{a.ixR, yTop, a.z}, [3]float64{b.ixR, yTop, b.z},
			[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, hWall}, [2]float64{0, hWall},
		)
		// Treble (+X) top ledge
		m.addQuad(
			[3]float64{a.ixR, yTop, a.z}, [3]float64{a.oxR, yTop, a.z},
			[3]float64{b.oxR, yTop, b.z}, [3]float64{b.ixR, yTop, b.z},
			[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, dz}, [2]float64{0, dz},
		)

		// Bass (-X) outer wall
		m.addQuad(
			[3]float64{b.oxL, yBot, b.z}, [3]float64{a.oxL, yBot, a.z},
			[3]float64{a.oxL, yTop, a.z}, [3]float64{b.oxL, yTop, b.z},
			[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, hWall}, [2]float64{0, hWall},
		)
		// Bass (-X) inner wall (faces inward toward +X)
		m.addQuad(
			[3]float64{a.ixL, yBot, a.z}, [3]float64{b.ixL, yBot, b.z},
			[3]float64{b.ixL, yTop, b.z}, [3]float64{a.ixL, yTop, a.z},
			[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, hWall}, [2]float64{0, hWall},
		)
		// Bass (-X) top ledge
		m.addQuad(
			[3]float64{a.oxL, yTop, a.z}, [3]float64{a.ixL, yTop, a.z},
			[3]float64{b.ixL, yTop, b.z}, [3]float64{b.oxL, yTop, b.z},
			[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, dz}, [2]float64{0, dz},
		)
	}

	// Close the front rim wall ends at zRimFront (cheeks connect here).
	r0 := rings[0]
	hWall := yTop - yBot
	m.addQuad(
		[3]float64{r0.oxL, yBot, r0.z}, [3]float64{r0.ixL, yBot, r0.z},
		[3]float64{r0.ixL, yTop, r0.z}, [3]float64{r0.oxL, yTop, r0.z},
		[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, hWall}, [2]float64{0, hWall},
	)
	m.addQuad(
		[3]float64{r0.ixR, yBot, r0.z}, [3]float64{r0.oxR, yBot, r0.z},
		[3]float64{r0.oxR, yTop, r0.z}, [3]float64{r0.ixR, yTop, r0.z},
		[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, hWall}, [2]float64{0, hWall},
	)
}

// -----------------------------------------------------------------------------
// Grand Piano Component Builders
// -----------------------------------------------------------------------------

func mgrdpBuildPiano(opts mgrdpOptions, w, d, h float64, rng *mgrdpRNG, p *mgrdpParts) {
	pf := mgrdpNewPlanform(w, d)

	// Key vertical elevations (grounded so caster bottoms sit at y = 0).
	rimTopY := h - 0.028 // top edge of curved rim beneath closed lid
	rimDepth := math.Max(0.24, math.Min(0.34, h*0.30))
	rimBotY := rimTopY - rimDepth // underside of piano case (~0.68m)
	keybedBotY := rimBotY - 0.03
	keybedTopY := keybedBotY + 0.065
	rimThick := math.Max(0.038, math.Min(0.058, w*0.034))

	// 1. S-curved outer rimmed case, bottom belly plate, and style molding.
	pf.addSlab(p.body, mgrdpIdentity(), rimBotY, rimBotY+0.042, 0.002, pf.zRimFront)
	pf.addRimWall(p.body, rimBotY+0.04, rimTopY, rimThick)
	// Front bridge rail separating keyboard from soundboard cavity.
	p.body.addBox(0, rimBotY+rimDepth*0.5, pf.zRimFront-0.025, w-rimThick*1.6, rimDepth*0.86, 0.05)

	// Subtle bottom decorative apron bead around rim.
	pf.addSlab(p.body, mgrdpIdentity(), rimBotY-0.012, rimBotY+0.008, -0.008, pf.zRimFront)

	// Antique style: gilded Victorian scrollwork trim bands along the outer rim.
	if opts.Style == "antique" {
		mgrdpAddAntiqueRimScrollwork(pf, rimBotY, rimTopY, p)
	}

	// 2. Spruce soundboard, cast-gold iron harp, bridges, tuning pins, and overstrung strings.
	mgrdpBuildSoundboardAndHarp(pf, rimBotY, rimTopY, rimThick, p)

	// 3. Hinged curved top lid, brass hinges, and articulated prop stick.
	mgrdpBuildHingedLid(pf, rimTopY, rimThick, opts.Lid, opts.Style, p)

	// 4. 88-key-style keyboard bed, cheeks, fallboard, and ornate music rack with sheet music.
	mgrdpBuildKeyboardAndRack(pf, keybedBotY, keybedTopY, rimTopY, opts.Style, rng, p)

	// 5. Three turned/styled legs on brass caster wheels (grounded at y = 0).
	mgrdpBuildLegs(pf, rimBotY, keybedBotY, opts.Style, p)

	// 6. Lyre pedal box with 3 brass foot pedals and diagonal stay rods.
	mgrdpBuildPedalLyre(pf, rimBotY, opts.Style, p)

	// 7. Antique style: twin Victorian brass candelabras mounted on front cheek blocks.
	if opts.Style == "antique" {
		mgrdpAddAntiqueCandelabras(pf, keybedTopY, rimTopY, p)
	}

	// 8. Optional tufted leather pianist bench positioned in front of the keyboard.
	if opts.Bench {
		mgrdpBuildBench(pf, keybedTopY, opts.Style, p)
	}
}

func mgrdpAddAntiqueRimScrollwork(pf mgrdpPlanform, rimBotY, rimTopY float64, p *mgrdpParts) {
	zs := pf.sampleSlices()
	yMid := 0.5 * (rimBotY + rimTopY)
	yLo := rimBotY + 0.045
	yHi := rimTopY - 0.045
	for i := 0; i < len(zs)-1; i++ {
		z0, z1 := zs[i], zs[i+1]
		xl0, xr0 := pf.xBoundsAtZ(z0)
		xl1, xr1 := pf.xBoundsAtZ(z1)
		// Gilded trim strips along upper and lower waist of treble and bass rim.
		p.gildedTrim.addTube([3]float64{xr0 + 0.005, yHi, z0}, [3]float64{xr1 + 0.005, yHi, z1}, 0.007, 6)
		p.gildedTrim.addTube([3]float64{xr0 + 0.005, yLo, z0}, [3]float64{xr1 + 0.005, yLo, z1}, 0.007, 6)
		p.gildedTrim.addTube([3]float64{xl0 - 0.005, yHi, z0}, [3]float64{xl1 - 0.005, yHi, z1}, 0.007, 6)
		p.gildedTrim.addTube([3]float64{xl0 - 0.005, yLo, z0}, [3]float64{xl1 - 0.005, yLo, z1}, 0.007, 6)

		// Periodic gilded rosette medallions along the curved waist.
		if i%3 == 1 && i < len(zs)-3 {
			xmR := 0.5*(xr0+xr1) + 0.007
			zm := 0.5 * (z0 + z1)
			p.gildedTrim.addBox(xmR, yMid, zm, 0.012, 0.045, 0.045)
			p.gildedTrim.addBox(xmR+0.004, yMid, zm, 0.008, 0.024, 0.024)
			xmL := 0.5*(xl0+xl1) - 0.007
			p.gildedTrim.addBox(xmL, yMid, zm, 0.012, 0.045, 0.045)
		}
	}
}

func mgrdpBuildSoundboardAndHarp(pf mgrdpPlanform, rimBotY, rimTopY, rimThick float64, p *mgrdpParts) {
	sbY := rimBotY + 0.068
	harpY := sbY + 0.032
	stringY := harpY + 0.022
	inset := rimThick + 0.006

	// Sitka spruce soundboard deck.
	pf.addSlab(p.soundboard, mgrdpIdentity(), sbY-0.018, sbY, inset, pf.zRimFront-0.06)

	// Cast-gold iron harp perimeter plate & structural cross-struts.
	pf.addSlab(p.harp, mgrdpIdentity(), harpY-0.014, harpY, inset+0.025, pf.zRimFront-0.06)

	// Raised pinblock (wrestplank) at the front of the harp.
	pinZ0 := pf.zRimFront - 0.24
	pinZ1 := pf.zRimFront - 0.07
	p.harp.addBox(0, harpY+0.014, 0.5*(pinZ0+pinZ1), pf.w-inset*2.4, 0.026, pinZ1-pinZ0)

	// Diagonal cast-gold structural struts across the harp fan.
	strutCoords := [][4]float64{
		{-pf.halfW + 0.16, pinZ0, pf.xTailCenter - pf.tailR*0.55, pf.zTail + 0.18},
		{-pf.halfW * 0.22, pinZ0, pf.xTailCenter + pf.tailR*0.05, pf.zTail + 0.16},
		{pf.halfW * 0.34, pinZ0, pf.xTailCenter + pf.tailR*0.62, pf.zTailCenter + 0.10},
		{pf.halfW * 0.72, pinZ0, pf.halfW * 0.55, pf.zCheekBack - 0.12},
	}
	for _, sc := range strutCoords {
		p.harp.addTube(
			[3]float64{sc[0], harpY + 0.028, sc[1]},
			[3]float64{sc[2], harpY + 0.024, sc[3]},
			0.016, 8,
		)
	}

	// Decorative cast-gold harp sound holes (embossed rings on the tail plate).
	holeCenters := [][2]float64{
		{pf.xTailCenter - pf.tailR*0.18, pf.zTailCenter - pf.tailR*0.15},
		{pf.xTailCenter + pf.tailR*0.26, pf.zTailCenter + pf.tailR*0.32},
		{-pf.halfW * 0.42, 0.5*(pf.zTailCenter+pinZ0) - 0.05},
	}
	for _, hc := range holeCenters {
		p.harp.addCylinderY(hc[0], hc[1], harpY, harpY+0.018, 0.052, 0.048, 12, false, true)
		p.ebonyKeys.addCylinderY(hc[0], hc[1], harpY+0.002, harpY+0.019, 0.036, 0.036, 12, false, true)
	}

	// Curved wooden treble bridge sitting across the soundboard.
	const bridgeSegs = 12
	var prevB [3]float64
	for i := 0; i <= bridgeSegs; i++ {
		t := float64(i) / float64(bridgeSegs)
		bx := -pf.halfW*0.42 + t*(pf.halfW*1.12)
		bz := pf.zTail + 0.28 + t*(pf.zCheekBack-pf.zTail-0.36) + 0.06*math.Sin(t*math.Pi)
		xl, xr := pf.xBoundsAtZ(bz)
		if bx < xl+inset+0.06 {
			bx = xl + inset + 0.06
		}
		if bx > xr-inset-0.06 {
			bx = xr - inset - 0.06
		}
		curB := [3]float64{bx, stringY - 0.008, bz}
		if i > 0 {
			p.soundboard.addTube(prevB, curB, 0.014, 6)
		}
		prevB = curB
	}

	// Tuning pins arranged in 3 staggered rows along the pinblock.
	const numPinCols = 28
	for col := 0; col < numPinCols; col++ {
		t := float64(col) / float64(numPinCols-1)
		px := -pf.halfW + inset + 0.06 + t*(pf.w-2*inset-0.12)
		for row := 0; row < 3; row++ {
			pz := pinZ0 + 0.035 + float64(row)*0.045
			p.steel.addCylinderY(px, pz, harpY+0.022, harpY+0.058, 0.0045, 0.004, 6, false, true)
		}
	}

	// Steel treble/tenor strings fanning from pinblock to curved tail hitch pins.
	const numTrebleStrings = 26
	for i := 0; i < numTrebleStrings; i++ {
		t := float64(i) / float64(numTrebleStrings-1)
		startX := -pf.halfW*0.32 + t*(pf.halfW*1.18)
		startZ := pinZ0 + 0.04
		// Longer strings on the left, shorter strings on the treble right.
		endZ := pf.zTail + 0.18 + t*(pf.zCheekBack-pf.zTail-0.32)
		xl, xr := pf.xBoundsAtZ(endZ)
		endX := xl + inset + 0.14 + t*(xr-xl-2*inset-0.22)
		if endX > xr-inset-0.05 {
			endX = xr - inset - 0.05
		}
		p.steel.addTube(
			[3]float64{startX, stringY, startZ},
			[3]float64{endX, stringY - 0.004, endZ},
			0.0024, 5,
		)
	}

	// Overstrung copper-wound bass strings crossing diagonally over the tenor strings.
	const numBassStrings = 12
	bassY := stringY + 0.014
	for i := 0; i < numBassStrings; i++ {
		t := float64(i) / float64(numBassStrings-1)
		startX := -pf.halfW + inset + 0.06 + t*(pf.w*0.26)
		startZ := pinZ0 + 0.06
		endZ := pf.zTail + 0.16 + t*0.36
		xl, xr := pf.xBoundsAtZ(endZ)
		endX := xl + (xr-xl)*0.58 + t*0.18
		if endX > xr-inset-0.06 {
			endX = xr - inset - 0.06
		}
		p.copper.addTube(
			[3]float64{startX, bassY, startZ},
			[3]float64{endX, bassY - 0.006, endZ},
			0.0038, 6,
		)
	}

	// Crimson felt string-damper strip near the pinblock.
	p.crimsonFelt.addBox(0, stringY+0.006, pinZ0-0.04, pf.w-inset*2.6, 0.012, 0.032)

	// Rim top inner felt pads where the closed lid rests.
	p.crimsonFelt.addBox(pf.halfW-rimThick*0.5, rimTopY+0.003, pf.zCheekBack+0.05, 0.018, 0.006, 0.035)
}

func mgrdpBuildHingedLid(pf mgrdpPlanform, rimTopY, rimThick, lidFrac float64, style string, p *mgrdpParts) {
	lidThick := 0.026
	lidAngle := lidFrac * mgrdpMaxLidAngle
	// Pivot along the bass spine (-X edge, top of rim).
	lidXF := mgrdpRotateZ(-pf.halfW, rimTopY, 0, lidAngle)

	// Main curved grand piano lid covering the S-curved body.
	pf.addSlab(p.body, lidXF, rimTopY, rimTopY+lidThick, -0.008, pf.zRimFront+0.02)

	// Subtle beveled edge molding on underside of lid.
	pf.addSlab(p.body, lidXF, rimTopY-0.006, rimTopY+0.004, 0.014, pf.zRimFront-0.01)

	// Front hinged lid flap extending slightly over the music desk area.
	flapDepth := 0.12
	p.body.addBoxT(lidXF, 0, rimTopY+lidThick*0.5, pf.zRimFront+0.02+flapDepth*0.5, pf.w+0.016, lidThick*0.92, flapDepth)

	// Brass lid hinges along the bass spine (-X).
	hingeZs := []float64{
		pf.zRimFront - 0.14,
		0.5 * (pf.zRimFront + pf.zTailCenter),
		pf.zTailCenter + 0.06,
	}
	for _, hz := range hingeZs {
		p.brass.addBox(-pf.halfW-0.006, rimTopY, hz, 0.014, 0.022, 0.075)
		p.brass.addCylinderY(-pf.halfW-0.010, hz, rimTopY-0.014, rimTopY+0.014, 0.006, 0.006, 8, true, true)
	}

	// Lid prop stick on the treble side (+X).
	propZ := pf.zCheekBack - 0.08
	_, xr := pf.xBoundsAtZ(propZ)
	propBaseX := xr - rimThick - 0.025
	propBase := [3]float64{propBaseX, rimTopY - 0.02, propZ}

	// Brass pivot bracket inside treble rim.
	p.brass.addBox(propBaseX, rimTopY-0.02, propZ, 0.028, 0.022, 0.042)

	if lidFrac > 0.02 {
		// Connect prop stick accurately from inner treble rim base to underside of raised lid.
		lidContact := lidXF.apply([3]float64{propBaseX - 0.04, rimTopY + 0.002, propZ})
		p.body.addTube(propBase, lidContact, 0.012, 8)
		// Brass tip cup engaging the underside of the lid.
		p.brass.addTube(
			[3]float64{
				propBase[0] + 0.92*(lidContact[0]-propBase[0]),
				propBase[1] + 0.92*(lidContact[1]-propBase[1]),
				propBase[2] + 0.92*(lidContact[2]-propBase[2]),
			},
			lidContact,
			0.014, 8,
		)
	} else {
		// Stowed prop stick resting flat along the inner treble rim when closed.
		stowedEnd := [3]float64{propBaseX - 0.01, rimTopY - 0.02, propZ - 0.42}
		p.body.addTube(propBase, stowedEnd, 0.011, 8)
	}

	// Salon style: brushed brass accent inlay along the lid perimeter edge.
	if style == "salon" {
		p.brass.addBoxT(lidXF, 0, rimTopY+lidThick*0.5, pf.zRimFront+0.02+flapDepth+0.003, pf.w+0.018, 0.008, 0.006)
	}
}

func mgrdpBuildKeyboardAndRack(pf mgrdpPlanform, keybedBotY, keybedTopY, rimTopY float64, style string, rng *mgrdpRNG, p *mgrdpParts) {
	keybedDepth := pf.zKeyFront - pf.zRimFront
	keybedCenterZ := 0.5 * (pf.zRimFront + pf.zKeyFront)
	keybedThick := keybedTopY - keybedBotY

	// Solid keybed shelf extending forward under the keys.
	p.body.addBox(0, keybedBotY+keybedThick*0.5, keybedCenterZ, pf.w, keybedThick, keybedDepth)

	// Front keyslip lip immediately in front of the white keys.
	keyslipH := 0.036
	p.body.addBox(0, keybedTopY+keyslipH*0.5-0.006, pf.zKeyFront-0.012, pf.w, keyslipH, 0.024)

	// Sculpted side cheek blocks flanking the keyboard on bass (-X) and treble (+X).
	cheekW := 0.085
	cheekH := (rimTopY - keybedBotY) * 0.72
	for _, side := range []float64{-1, 1} {
		cx := side * (pf.halfW - cheekW*0.5)
		// Rear tall section of cheek connecting to rim.
		p.body.addBox(cx, keybedBotY+cheekH*0.5, pf.zRimFront+keybedDepth*0.26, cheekW, cheekH, keybedDepth*0.56)
		// Front stepped-down armrest section of cheek.
		p.body.addBox(cx, keybedBotY+cheekH*0.32, pf.zKeyFront-keybedDepth*0.24, cheekW, cheekH*0.64, keybedDepth*0.48)
	}

	// 88-key-style keyboard (52 white keys + 36 black sharp/flat keys).
	kbSpanW := pf.w - 2*cheekW - 0.024
	const numWhiteKeys = 52
	whitePitch := kbSpanW / float64(numWhiteKeys)
	whiteKeyW := whitePitch * 0.89
	whiteKeyLen := math.Min(0.15, keybedDepth*0.56)
	whiteKeyH := 0.022
	whiteKeyZ := pf.zKeyFront - 0.026 - whiteKeyLen*0.5
	whiteKeyY := keybedTopY + whiteKeyH*0.5

	// Standard 88-key piano starts on A0 (index 0=A, 1=B, 2=C, 3=D, 4=E, 5=F, 6=G, ...).
	// A black key sits to the right of white key i if note is A, C, D, F, or G (and i < 51).
	for i := 0; i < numWhiteKeys; i++ {
		kx := -kbSpanW*0.5 + (float64(i)+0.5)*whitePitch
		p.ivoryKeys.addBox(kx, whiteKeyY, whiteKeyZ, whiteKeyW, whiteKeyH, whiteKeyLen)

		if i < numWhiteKeys-1 {
			note := i % 7 // 0=A, 1=B, 2=C, 3=D, 4=E, 5=F, 6=G
			if note == 0 || note == 2 || note == 3 || note == 5 || note == 6 {
				bx := kx + whitePitch*0.5
				blackW := whitePitch * 0.56
				blackLen := whiteKeyLen * 0.63
				blackH := 0.015
				bz := whiteKeyZ - whiteKeyLen*0.5 + blackLen*0.5
				by := keybedTopY + whiteKeyH + blackH*0.45
				p.ebonyKeys.addBox(bx, by, bz, blackW, blackH, blackLen)
			}
		}
	}

	// Crimson felt nameboard strip immediately behind the keys.
	nameZ := whiteKeyZ - whiteKeyLen*0.5 - 0.010
	p.crimsonFelt.addBox(0, keybedTopY+whiteKeyH+0.005, nameZ, kbSpanW+0.01, 0.012, 0.016)

	// Open folding fallboard (key lid) resting upright behind the keys.
	fallH := 0.11
	fallZ := nameZ - 0.022
	p.body.addBox(0, keybedTopY+whiteKeyH+fallH*0.5, fallZ, kbSpanW+0.02, fallH, 0.024)
	// Brass brand emblem plaque centered on fallboard.
	p.brass.addBox(0, keybedTopY+whiteKeyH+fallH*0.55, fallZ+0.013, 0.14, 0.016, 0.004)

	// Ornate music rack (desk) mounted above the fallboard with angled backrest and sheet music.
	rackW := math.Min(0.86, kbSpanW*0.66)
	rackH := 0.23
	rackBaseY := rimTopY + 0.005
	rackBaseZ := pf.zRimFront + 0.015
	rackTilt := mgrdpRotateX(0, rackBaseY, rackBaseZ, -0.24) // tilted slightly back toward harp

	// Lower sheet-music lip shelf.
	p.body.addBoxT(rackTilt, 0, rackBaseY+0.012, rackBaseZ+0.022, rackW, 0.016, 0.044)
	// Outer frame rails of music desk.
	p.body.addBoxT(rackTilt, 0, rackBaseY+rackH, rackBaseZ, rackW, 0.022, 0.016)
	p.body.addBoxT(rackTilt, -rackW*0.48, rackBaseY+rackH*0.5, rackBaseZ, 0.026, rackH, 0.016)
	p.body.addBoxT(rackTilt, rackW*0.48, rackBaseY+rackH*0.5, rackBaseZ, 0.026, rackH, 0.016)

	// Decorative fretwork slats inside the music desk.
	numSlats := 9
	for i := 0; i < numSlats; i++ {
		t := float64(i)/float64(numSlats-1)*2.0 - 1.0
		sx := t * (rackW * 0.40)
		slatMesh := p.body
		if style == "antique" && i%2 == 1 {
			slatMesh = p.gildedTrim
		} else if style == "salon" && (i == 0 || i == numSlats-1) {
			slatMesh = p.brass
		}
		slatMesh.addBoxT(rackTilt, sx, rackBaseY+rackH*0.5, rackBaseZ, 0.014, rackH-0.024, 0.010)
	}
	// Center decorative medallion / cross-bar on music rack.
	if style == "antique" {
		p.gildedTrim.addBoxT(rackTilt, 0, rackBaseY+rackH*0.5, rackBaseZ+0.002, rackW*0.86, 0.016, 0.012)
	} else {
		p.body.addBoxT(rackTilt, 0, rackBaseY+rackH*0.5, rackBaseZ, rackW*0.86, 0.014, 0.010)
	}

	// Open sheet music booklet resting on the music rack (2 cream pages with subtle printed staff bars).
	pageW := math.Min(0.22, rackW*0.28)
	pageH := math.Min(0.28, rackH*1.16)
	jitterX := rng.rangeF(-0.025, 0.025)
	for _, side := range []float64{-1, 1} {
		px := jitterX + side*(pageW*0.52)
		py := rackBaseY + 0.022 + pageH*0.5
		pz := rackBaseZ + 0.016
		p.sheetMusic.addBoxT(rackTilt, px, py, pz, pageW, pageH, 0.004)
		// Printed musical staff lines on front of page.
		for st := 0; st < 4; st++ {
			sy := py + pageH*0.32 - float64(st)*pageH*0.21
			p.ebonyKeys.addBoxT(rackTilt, px, sy, pz+0.003, pageW*0.76, 0.005, 0.002)
		}
	}
}

func mgrdpBuildLegs(pf mgrdpPlanform, rimBotY, keybedBotY float64, style string, p *mgrdpParts) {
	// Three leg positions: front-bass, front-treble, and rear tail.
	legPos := [3][3]float64{
		{-pf.halfW + 0.14, keybedBotY, pf.zRimFront + 0.06},
		{pf.halfW - 0.14, keybedBotY, pf.zRimFront + 0.06},
		{pf.xTailCenter, rimBotY, pf.zTailCenter + 0.04},
	}

	casterH := 0.068 // wheel + fork + collar
	wheelR := 0.024

	for _, lp := range legPos {
		lx, topY, lz := lp[0], lp[1], lp[2]
		shaftBotY := casterH
		shaftTopY := topY - 0.045
		shaftH := shaftTopY - shaftBotY

		// Square mounting block under case.
		p.body.addBox(lx, topY-0.024, lz, 0.125, 0.052, 0.125)

		switch style {
		case "antique":
			// Fluted Victorian turned leg with carved bulbous collars & gilded rings.
			prof := [][2]float64{
				{shaftBotY, 0.026},
				{shaftBotY + shaftH*0.10, 0.042},
				{shaftBotY + shaftH*0.18, 0.032},
				{shaftBotY + shaftH*0.62, 0.046},
				{shaftBotY + shaftH*0.76, 0.056},
				{shaftBotY + shaftH*0.86, 0.042},
				{shaftTopY, 0.052},
			}
			p.body.addLatheY(lx, lz, prof, 14)
			// Fluted vertical ribs around mid-shaft.
			for f := 0; f < 8; f++ {
				ang := 2 * math.Pi * float64(f) / 8.0
				rx := lx + 0.040*math.Cos(ang)
				rz := lz + 0.040*math.Sin(ang)
				p.body.addTube(
					[3]float64{rx, shaftBotY + shaftH*0.20, rz},
					[3]float64{rx, shaftBotY + shaftH*0.64, rz},
					0.006, 5,
				)
			}
			// Gilded collar rings on antique leg.
			p.gildedTrim.addCylinderY(lx, lz, shaftBotY+shaftH*0.73, shaftBotY+shaftH*0.79, 0.058, 0.058, 12, true, true)
			p.gildedTrim.addCylinderY(lx, lz, shaftBotY+shaftH*0.08, shaftBotY+shaftH*0.12, 0.044, 0.044, 12, true, true)

		case "salon":
			// Sleek tapered lounge leg with brushed-brass lower cuff.
			p.body.addCylinderY(lx, lz, shaftBotY+0.09, shaftTopY, 0.028, 0.046, 12, true, true)
			p.brass.addCylinderY(lx, lz, shaftBotY, shaftBotY+0.09, 0.025, 0.029, 12, true, true)

		default: // concert
			// Classic square-spade tapered concert grand leg with brass ferrule collar.
			steps := 4
			for s := 0; s < steps; s++ {
				t0 := float64(s) / float64(steps)
				t1 := float64(s+1) / float64(steps)
				y0 := shaftBotY + 0.05 + t0*(shaftH-0.05)
				y1 := shaftBotY + 0.05 + t1*(shaftH-0.05)
				wMid := 0.054 + 0.5*(t0+t1)*0.040
				p.body.addBox(lx, 0.5*(y0+y1), lz, wMid, y1-y0+0.002, wMid)
			}
			p.brass.addCylinderY(lx, lz, shaftBotY, shaftBotY+0.055, 0.026, 0.030, 10, true, true)
		}

		// Brass caster socket, fork, and rolling brass wheel touching y = 0.
		p.brass.addCylinderY(lx, lz, wheelR*2.0, casterH, 0.022, 0.026, 10, true, true)
		// Caster fork cheeks.
		p.brass.addBox(lx-0.016, wheelR*1.25, lz, 0.008, wheelR*1.5, 0.030)
		p.brass.addBox(lx+0.016, wheelR*1.25, lz, 0.008, wheelR*1.5, 0.030)
		// Horizontal caster wheel (cylinder along X, approximated via tube).
		p.brass.addTube(
			[3]float64{lx - 0.012, wheelR, lz},
			[3]float64{lx + 0.012, wheelR, lz},
			wheelR, 12,
		)
	}
}

func mgrdpBuildPedalLyre(pf mgrdpPlanform, rimBotY float64, style string, p *mgrdpParts) {
	lyreZ := pf.zRimFront - 0.14
	boxBotY := 0.065
	boxTopY := 0.155
	boxW := 0.25
	boxD := 0.11

	// Pedal box housing at base of lyre.
	p.body.addBox(0, 0.5*(boxBotY+boxTopY), lyreZ, boxW, boxTopY-boxBotY, boxD)
	if style == "antique" {
		p.gildedTrim.addBox(0, boxTopY+0.006, lyreZ, boxW+0.016, 0.012, boxD+0.012)
	}

	// Twin vertical lyre columns connecting pedal box up to underside of piano belly.
	colTopY := rimBotY + 0.02
	for _, side := range []float64{-1, 1} {
		cx := side * (boxW*0.5 - 0.028)
		if style == "antique" {
			p.body.addCylinderY(cx, lyreZ, boxTopY, colTopY, 0.018, 0.022, 10, true, true)
			p.gildedTrim.addCylinderY(cx, lyreZ, 0.5*(boxTopY+colTopY)-0.02, 0.5*(boxTopY+colTopY)+0.02, 0.026, 0.026, 10, true, true)
		} else {
			p.body.addBox(cx, 0.5*(boxTopY+colTopY), lyreZ, 0.030, colTopY-boxTopY, 0.036)
		}
	}

	// Top lyre mounting cross-bar under the belly.
	p.body.addBox(0, colTopY-0.02, lyreZ, boxW+0.06, 0.04, 0.08)

	// Three vertical brass push-rods rising from pedal box into action cavity.
	for i := -1; i <= 1; i++ {
		rx := float64(i) * 0.056
		p.brass.addCylinderY(rx, lyreZ-0.008, boxTopY, colTopY, 0.006, 0.006, 8, false, false)
	}

	// Twin diagonal steel/brass lyre stay rods bracing back to underside of piano belly.
	stayBackZ := lyreZ - math.Min(0.46, pf.d*0.24)
	for _, side := range []float64{-1, 1} {
		p.steel.addTube(
			[3]float64{side * 0.075, boxTopY + 0.01, lyreZ - 0.03},
			[3]float64{side * 0.14, rimBotY + 0.01, stayBackZ},
			0.007, 6,
		)
	}

	// Three brass foot pedals protruding forward (+Z) from the pedal box (una corda, sostenuto, sustain).
	for i := -1; i <= 1; i++ {
		px := float64(i) * 0.062
		// Pedal arm extending forward and gently curving down.
		p.brass.addTube(
			[3]float64{px, boxBotY + 0.042, lyreZ + boxD*0.35},
			[3]float64{px, boxBotY + 0.026, lyreZ + boxD*0.5 + 0.11},
			0.011, 8,
		)
		// Flattened brass foot pad tip.
		p.brass.addBox(px, boxBotY+0.024, lyreZ+boxD*0.5+0.125, 0.030, 0.012, 0.048)
	}
}

func mgrdpAddAntiqueCandelabras(pf mgrdpPlanform, keybedTopY, rimTopY float64, p *mgrdpParts) {
	baseY := rimTopY - 0.055
	candZ := pf.zRimFront + 0.09
	for _, side := range []float64{-1, 1} {
		cx := side * (pf.halfW - 0.045)
		// Ornate turned brass base & stem.
		p.brass.addLatheY(cx, candZ, [][2]float64{
			{baseY, 0.036},
			{baseY + 0.025, 0.016},
			{baseY + 0.075, 0.011},
			{baseY + 0.115, 0.018},
			{baseY + 0.145, 0.010},
		}, 10)
		// Twin curved candelabra branches + center candle cup.
		armY := baseY + 0.125
		cupYs := [3][3]float64{
			{cx, armY + 0.045, candZ},
			{cx - 0.055, armY + 0.025, candZ + 0.02},
			{cx + 0.055, armY + 0.025, candZ - 0.02},
		}
		p.brass.addTube([3]float64{cx, armY, candZ}, cupYs[1], 0.0055, 6)
		p.brass.addTube([3]float64{cx, armY, candZ}, cupYs[2], 0.0055, 6)
		for _, cup := range cupYs {
			// Brass drip pan.
			p.brass.addCylinderY(cup[0], cup[2], cup[1]-0.006, cup[1]+0.008, 0.010, 0.020, 10, true, true)
			// Ivory wax taper candle.
			p.sheetMusic.addCylinderY(cup[0], cup[2], cup[1]+0.008, cup[1]+0.105, 0.0085, 0.0075, 8, false, true)
			// Brass/gilded flame finial tip.
			p.gildedTrim.addCylinderY(cup[0], cup[2], cup[1]+0.105, cup[1]+0.128, 0.006, 0.001, 6, false, true)
		}
	}
	_ = keybedTopY
}

func mgrdpBuildBench(pf mgrdpPlanform, keybedTopY float64, style string, p *mgrdpParts) {
	benchW := math.Min(0.86, pf.w*0.56)
	benchD := 0.38
	seatTopY := math.Max(0.46, keybedTopY-0.21)
	cushionH := 0.068
	apronH := 0.062
	apronBotY := seatTopY - cushionH - apronH
	benchZ := pf.zKeyFront + 0.34 + benchD*0.5

	// Wooden apron frame under the cushion.
	p.body.addBox(0, apronBotY+apronH*0.5, benchZ, benchW, apronH, benchD)

	// Brass height-adjustment knobs on left and right sides of apron.
	for _, side := range []float64{-1, 1} {
		kx := side * (benchW*0.5 + 0.022)
		ky := apronBotY + apronH*0.5
		p.brass.addTube(
			[3]float64{side * benchW * 0.5, ky, benchZ},
			[3]float64{kx, ky, benchZ},
			0.008, 8,
		)
		p.brass.addTube(
			[3]float64{kx - side*0.006, ky, benchZ},
			[3]float64{kx + side*0.014, ky, benchZ},
			0.022, 10,
		)
	}

	// Tufted leather cushion base + raised pillowed tuft cells + recessed buttons.
	cushBaseY := seatTopY - cushionH
	p.leather.addBox(0, cushBaseY+cushionH*0.42, benchZ, benchW+0.016, cushionH*0.84, benchD+0.016)

	const (
		tuftCols = 5
		tuftRows = 2
	)
	cellW := (benchW - 0.03) / float64(tuftCols)
	cellD := (benchD - 0.03) / float64(tuftRows)
	for r := 0; r < tuftRows; r++ {
		for c := 0; c < tuftCols; c++ {
			tx := -(benchW-0.03)*0.5 + (float64(c)+0.5)*cellW
			tz := benchZ - (benchD-0.03)*0.5 + (float64(r)+0.5)*cellD
			// Raised leather cushion puff.
			p.leather.addBox(tx, seatTopY-0.012, tz, cellW*0.88, 0.024, cellD*0.86)
			// Tufted button center.
			p.ebonyKeys.addCylinderY(tx, tz, seatTopY-0.002, seatTopY+0.005, 0.008, 0.006, 8, false, true)
		}
	}

	// Four bench legs grounded cleanly at y = 0.
	legOffX := benchW*0.5 - 0.055
	legOffZ := benchD*0.5 - 0.050
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legOffX
			lz := benchZ + sz*legOffZ
			switch style {
			case "antique":
				p.body.addLatheY(lx, lz, [][2]float64{
					{0.0, 0.016},
					{0.05, 0.024},
					{apronBotY * 0.55, 0.020},
					{apronBotY * 0.80, 0.028},
					{apronBotY + 0.01, 0.024},
				}, 10)
				p.brass.addCylinderY(lx, lz, 0.0, 0.022, 0.017, 0.018, 8, true, true)
			case "salon":
				p.body.addCylinderY(lx, lz, 0.055, apronBotY+0.01, 0.017, 0.024, 10, true, true)
				p.brass.addCylinderY(lx, lz, 0.0, 0.055, 0.015, 0.018, 10, true, true)
			default: // concert
				// Sleek tapered square-profile concert bench leg with brass foot ferrule.
				p.body.addBox(lx, 0.04+(apronBotY-0.04)*0.5, lz, 0.036, apronBotY-0.03, 0.036)
				p.brass.addBox(lx, 0.02, lz, 0.034, 0.04, 0.034)
			}
		}
		// Concert style twin-post side stretcher bar connecting front & back legs.
		if style == "concert" {
			p.body.addBox(sx*legOffX, 0.14, benchZ, 0.022, 0.026, legOffZ*2.0)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Grounding & GLB Export
// -----------------------------------------------------------------------------

func mgrdpGroundParts(p *mgrdpParts) {
	minY := math.Inf(1)
	for _, m := range p.allMeshes() {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, m := range p.allMeshes() {
		for i := range m.positions {
			m.positions[i].Y += shift
		}
	}
}

func mgrdpStyleMaterials(style string) (bodySpec, brassSpec, leatherSpec mgrdpMatSpec) {
	switch style {
	case "salon":
		bodySpec = mgrdpMatSpec{
			name:      "PearlLacquer",
			color:     [4]float32{0.93, 0.92, 0.89, 1},
			roughness: 0.10,
			metallic:  0.04,
			alphaMode: render3d.AlphaOpaque,
		}
		brassSpec = mgrdpMatSpec{
			name:      "BrushedBrass",
			color:     [4]float32{0.84, 0.70, 0.34, 1},
			roughness: 0.28,
			metallic:  0.90,
			alphaMode: render3d.AlphaOpaque,
		}
		leatherSpec = mgrdpMatSpec{
			name:      "CreamLeather",
			color:     [4]float32{0.88, 0.83, 0.74, 1},
			roughness: 0.42,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
		}
	case "antique":
		bodySpec = mgrdpMatSpec{
			name:      "MahoganyWood",
			color:     [4]float32{0.25, 0.08, 0.05, 1},
			roughness: 0.24,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
		}
		brassSpec = mgrdpMatSpec{
			name:      "AntiqueBrass",
			color:     [4]float32{0.78, 0.59, 0.22, 1},
			roughness: 0.26,
			metallic:  0.92,
			alphaMode: render3d.AlphaOpaque,
		}
		leatherSpec = mgrdpMatSpec{
			name:      "BurgundyLeather",
			color:     [4]float32{0.34, 0.07, 0.09, 1},
			roughness: 0.44,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
		}
	default: // concert
		bodySpec = mgrdpMatSpec{
			name:      "EbonyLacquer",
			color:     [4]float32{0.03, 0.03, 0.035, 1},
			roughness: 0.08,
			metallic:  0.05,
			alphaMode: render3d.AlphaOpaque,
		}
		brassSpec = mgrdpMatSpec{
			name:      "PolishedBrass",
			color:     [4]float32{0.88, 0.70, 0.26, 1},
			roughness: 0.18,
			metallic:  0.95,
			alphaMode: render3d.AlphaOpaque,
		}
		leatherSpec = mgrdpMatSpec{
			name:      "BlackLeather",
			color:     [4]float32{0.07, 0.07, 0.08, 1},
			roughness: 0.40,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
		}
	}
	return bodySpec, brassSpec, leatherSpec
}

func mgrdpBuild(opts mgrdpOptions) (*scenemodel.Built, mgrdpReport, error) {
	w, d, h := mgrdpResolveDims(opts)
	rng := mgrdpNewRNG(opts.Seed)
	p := mgrdpNewParts()

	mgrdpBuildPiano(opts, w, d, h, rng, p)
	mgrdpGroundParts(p)

	bodySpec, brassSpec, leatherSpec := mgrdpStyleMaterials(opts.Style)
	entries := []struct {
		spec mgrdpMatSpec
		sub  *mgrdpMesh
	}{
		{spec: bodySpec, sub: p.body},
		{
			spec: mgrdpMatSpec{name: "SpruceSoundboard", color: [4]float32{0.76, 0.57, 0.31, 1}, roughness: 0.42, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.soundboard,
		},
		{
			spec: mgrdpMatSpec{name: "CastGoldHarp", color: [4]float32{0.83, 0.66, 0.24, 1}, roughness: 0.26, metallic: 0.86, alphaMode: render3d.AlphaOpaque},
			sub:  p.harp,
		},
		{spec: brassSpec, sub: p.brass},
		{
			spec: mgrdpMatSpec{name: "GildedTrim", color: [4]float32{0.86, 0.68, 0.22, 1}, roughness: 0.24, metallic: 0.90, alphaMode: render3d.AlphaOpaque},
			sub:  p.gildedTrim,
		},
		{
			spec: mgrdpMatSpec{name: "SteelStrings", color: [4]float32{0.78, 0.80, 0.84, 1}, roughness: 0.22, metallic: 0.92, alphaMode: render3d.AlphaOpaque},
			sub:  p.steel,
		},
		{
			spec: mgrdpMatSpec{name: "CopperStrings", color: [4]float32{0.76, 0.43, 0.21, 1}, roughness: 0.28, metallic: 0.88, alphaMode: render3d.AlphaOpaque},
			sub:  p.copper,
		},
		{
			spec: mgrdpMatSpec{name: "IvoryKeys", color: [4]float32{0.96, 0.95, 0.90, 1}, roughness: 0.18, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.ivoryKeys,
		},
		{
			spec: mgrdpMatSpec{name: "EbonyKeys", color: [4]float32{0.05, 0.05, 0.06, 1}, roughness: 0.30, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.ebonyKeys,
		},
		{
			spec: mgrdpMatSpec{name: "CrimsonFelt", color: [4]float32{0.56, 0.06, 0.08, 1}, roughness: 0.88, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.crimsonFelt,
		},
		{
			spec: mgrdpMatSpec{name: "SheetMusic", color: [4]float32{0.94, 0.91, 0.83, 1}, roughness: 0.78, metallic: 0.0, alphaMode: render3d.AlphaOpaque},
			sub:  p.sheetMusic,
		},
		{spec: leatherSpec, sub: p.leather},
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: e.spec.color[3],
			},
			Roughness:   e.spec.roughness,
			Metallic:    e.spec.metallic,
			AlphaMode:   e.spec.alphaMode,
			DoubleSided: e.spec.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("grandpiano")
	if err := root.AddChild(node); err != nil {
		return nil, mgrdpReport{}, fmt.Errorf("gen mesh piano: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grandpiano": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "grandpiano",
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

	rep := mgrdpReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Lid:       opts.Lid,
		Bench:     opts.Bench,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgrdpCleanVec3(bMin),
		BoundsMax: mgrdpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrdpCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mgrdpWriteGLB(outPath string, opts mgrdpOptions) (mgrdpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrdpReport{}, errors.New("gen mesh piano: output path is required")
	}

	built, rep, err := mgrdpBuild(opts)
	if err != nil {
		return mgrdpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrdpReport{}, fmt.Errorf("gen mesh piano: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrdpReport{}, fmt.Errorf("gen mesh piano: mkdir: %w", err)
	}
	if err := mgrdpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrdpReport{}, fmt.Errorf("gen mesh piano: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgrdpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpiano-*.tmp")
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
