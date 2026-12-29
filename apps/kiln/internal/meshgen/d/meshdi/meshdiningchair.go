package meshdi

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
	mdnchDefaultStyle   = "medieval"
	mdnchDefaultWidth   = 0.50
	mdnchDefaultDepth   = 0.52
	mdnchDefaultHeight  = 0.94
	mdnchDefaultCushion = true
	mdnchDefaultSeed    = int64(1)
)

var MeshdiningchairCommand = &clikit.Command{
	Name:    "meshdiningchair",
	Summary: "Generate procedural dining chair GLBs (carved medieval oak banquet chair, steam-bent Parisian bistro chair, and Scandinavian walnut wishbone chair)",
	Define:  mdnchDefine,
}

type mdnchOptions struct {
	style   string
	width   float64
	depth   float64
	height  float64
	cushion bool
	seed    int64
}

type mdnchResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Cushion   bool       `json:"cushion"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mdnchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		cushion bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdnchDefaultStyle, "chair `style`: medieval, bistro, or modern")
	fs.Float64Var(&width, "width", mdnchDefaultWidth, "chair seat reference `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mdnchDefaultDepth, "chair seat reference `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mdnchDefaultHeight, "overall chair `height` in meters (> 0)")
	fs.BoolVar(&cushion, "cushion", mdnchDefaultCushion, "include tied or upholstered seat pad cushion")
	fs.Int64Var(&seed, "seed", mdnchDefaultSeed, "deterministic PRNG `seed` for subtle organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh diningchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh diningchair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "medieval", "bistro", "modern":
		default:
			return clikit.Usagef("-style must be medieval, bistro, or modern, got %q", style)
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

		opts := mdnchOptions{
			style:   style,
			width:   width,
			depth:   depth,
			height:  height,
			cushion: cushion,
			seed:    seed,
		}

		rep, err := mdnchWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshdiningchair"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, cushion=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Cushion, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mdnchRNG struct {
	state uint64
}

func mdnchNewRNG(seed int64) *mdnchRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdnchRNG{state: s}
}

func (r *mdnchRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdnchRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mdnchRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ============================================================================
// Geometry Builder Primitives
// ============================================================================

type mdnchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdnchBuckets struct {
	woodPrimary   *mdnchSubmesh
	woodAccent    *mdnchSubmesh
	seatBase      *mdnchSubmesh
	cushion       *mdnchSubmesh
	cushionTrim   *mdnchSubmesh
	metalHardware *mdnchSubmesh
	glides        *mdnchSubmesh
}

func mdnchNewBuckets() *mdnchBuckets {
	return &mdnchBuckets{
		woodPrimary:   &mdnchSubmesh{},
		woodAccent:    &mdnchSubmesh{},
		seatBase:      &mdnchSubmesh{},
		cushion:       &mdnchSubmesh{},
		cushionTrim:   &mdnchSubmesh{},
		metalHardware: &mdnchSubmesh{},
		glides:        &mdnchSubmesh{},
	}
}

func (b *mdnchBuckets) all() []*mdnchSubmesh {
	return []*mdnchSubmesh{
		b.woodPrimary, b.woodAccent, b.seatBase,
		b.cushion, b.cushionTrim, b.metalHardware, b.glides,
	}
}

func mdnchV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdnchV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mdnchNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mdnchCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mdnchDot(ax, ay, az, bx, by, bz float64) float64 {
	return ax*bx + ay*by + az*bz
}

func mdnchClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mdnchLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mdnchCubicBezier(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	u := 1.0 - t
	u2 := u * u
	u3 := u2 * u
	t2 := t * t
	t3 := t2 * t
	return [3]float64{
		u3*p0[0] + 3*u2*t*p1[0] + 3*u*t2*p2[0] + t3*p3[0],
		u3*p0[1] + 3*u2*t*p1[1] + 3*u*t2*p2[1] + t3*p3[1],
		u3*p0[2] + 3*u2*t*p1[2] + 3*u*t2*p2[2] + t3*p3[2],
	}
}

func (s *mdnchSubmesh) addVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mdnchSubmesh) addQuadFlat(p0, p1, p2, p3 [3]float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mdnchCross(e1x, e1y, e1z, e2x, e2y, e2z)
	n := mdnchNorm3(nx, ny, nz)
	i0 := s.addVert(mdnchV3(p0[0], p0[1], p0[2]), n, mdnchV2(0, 0))
	i1 := s.addVert(mdnchV3(p1[0], p1[1], p1[2]), n, mdnchV2(1, 0))
	i2 := s.addVert(mdnchV3(p2[0], p2[1], p2[2]), n, mdnchV2(1, 1))
	i3 := s.addVert(mdnchV3(p3[0], p3[1], p3[2]), n, mdnchV2(0, 1))
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func mdnchRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func (s *mdnchSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mdnchSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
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
		x, y, z := mdnchRotateXYZ(corners[i][0], corners[i][1], corners[i][2], rx, ry, rz)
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

func (s *mdnchSubmesh) addCylinderY(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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
		n := mdnchNorm3(ca*nrSlope, nySlope, sa*nrSlope)
		s.addVert(mdnchV3(cx+rBot*ca, y0, cz+rBot*sa), n, mdnchV2(u, 0))
		s.addVert(mdnchV3(cx+rTop*ca, y1, cz+rTop*sa), n, mdnchV2(u, 1))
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
		center := s.addVert(mdnchV3(cx, y0, cz), nDown, mdnchV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mdnchV3(cx+rBot*ca, y0, cz+rBot*sa), nDown, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && rTop > 1e-6 {
		nUp := math3d.Vec3{Y: 1}
		center := s.addVert(mdnchV3(cx, y1, cz), nUp, mdnchV2(0.5, 0.5))
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mdnchV3(cx+rTop*ca, y1, cz+rTop*sa), nUp, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addTube connects p0 to p1 with a smooth cylindrical frustum of radii r0..r1.
func (s *mdnchSubmesh) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		return
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	tx, ty, tz := dx/length, dy/length, dz/length

	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ty) > 0.92 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mdnchCross(tx, ty, tz, rx, ry, rz)
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx, vy, vz := mdnchCross(tx, ty, tz, ux, uy, uz)

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		n := mdnchNorm3(nx, ny, nz)

		s.addVert(mdnchV3(p0[0]+nx*r0, p0[1]+ny*r0, p0[2]+nz*r0), n, mdnchV2(u, 0))
		s.addVert(mdnchV3(p1[0]+nx*r1, p1[1]+ny*r1, p1[2]+nz*r1), n, mdnchV2(u, 1))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mdnchNorm3(-tx, -ty, -tz)
		cIdx := s.addVert(mdnchV3(p0[0], p0[1], p0[2]), n0, mdnchV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
			s.addVert(mdnchV3(p0[0]+nx*r0, p0[1]+ny*r0, p0[2]+nz*r0), n0, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(i+1), rStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := mdnchNorm3(tx, ty, tz)
		cIdx := s.addVert(mdnchV3(p1[0], p1[1], p1[2]), n1, mdnchV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, ny, nz := ux*ca+vx*sa, uy*ca+vy*sa, uz*ca+vz*sa
			s.addVert(mdnchV3(p1[0]+nx*r1, p1[1]+ny*r1, p1[2]+nz*r1), n1, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(i), rStart+uint32(i+1))
		}
	}
}

// addSweptPipeVar sweeps an elliptical/circular cross-section with per-point radii along a 3D polyline.
func (s *mdnchSubmesh) addSweptPipeVar(pts [][3]float64, radiiU, radiiV []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radiiU) != nPts || len(radiiV) != nPts || segs < 3 {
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

	uVecs := make([][3]float64, nPts)
	vVecs := make([][3]float64, nPts)
	t0 := tangents[0]
	ref := [3]float64{0, 0, 1}
	if math.Abs(mdnchDot(t0[0], t0[1], t0[2], ref[0], ref[1], ref[2])) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mdnchCross(t0[0], t0[1], t0[2], ref[0], ref[1], ref[2])
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	uVecs[0] = [3]float64{ux / ul, uy / ul, uz / ul}
	vx, vy, vz := mdnchCross(t0[0], t0[1], t0[2], uVecs[0][0], uVecs[0][1], uVecs[0][2])
	vVecs[0] = [3]float64{vx, vy, vz}

	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevU := uVecs[i-1]
		d := mdnchDot(prevU[0], prevU[1], prevU[2], t[0], t[1], t[2])
		px, py, pz := prevU[0]-d*t[0], prevU[1]-d*t[1], prevU[2]-d*t[2]
		pl := math.Sqrt(px*px + py*py + pz*pz)
		if pl < 1e-6 {
			uVecs[i] = prevU
		} else {
			uVecs[i] = [3]float64{px / pl, py / pl, pz / pl}
		}
		vx, vy, vz := mdnchCross(t[0], t[1], t[2], uVecs[i][0], uVecs[i][1], uVecs[i][2])
		vVecs[i] = [3]float64{vx, vy, vz}
	}

	stride := uint32(segs + 1)
	baseIdx := uint32(len(s.positions))
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		u := uVecs[i]
		v := vVecs[i]
		p := pts[i]
		ru := radiiU[i]
		rv := radiiV[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ox := u[0]*ca*ru + v[0]*sa*rv
			oy := u[1]*ca*ru + v[1]*sa*rv
			oz := u[2]*ca*ru + v[2]*sa*rv
			nx := u[0]*ca/math.Max(ru, 1e-6) + v[0]*sa/math.Max(rv, 1e-6)
			ny := u[1]*ca/math.Max(ru, 1e-6) + v[1]*sa/math.Max(rv, 1e-6)
			nz := u[2]*ca/math.Max(ru, 1e-6) + v[2]*sa/math.Max(rv, 1e-6)
			s.addVert(mdnchV3(p[0]+ox, p[1]+oy, p[2]+oz), mdnchNorm3(nx, ny, nz), mdnchV2(uCoord, vCoord))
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

	if capStart && radiiU[0] > 1e-6 && radiiV[0] > 1e-6 {
		t := tangents[0]
		n0 := mdnchNorm3(-t[0], -t[1], -t[2])
		p := pts[0]
		u, v := uVecs[0], vVecs[0]
		cIdx := s.addVert(mdnchV3(p[0], p[1], p[2]), n0, mdnchV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ox := u[0]*ca*radiiU[0] + v[0]*sa*radiiV[0]
			oy := u[1]*ca*radiiU[0] + v[1]*sa*radiiV[0]
			oz := u[2]*ca*radiiU[0] + v[2]*sa*radiiV[0]
			s.addVert(mdnchV3(p[0]+ox, p[1]+oy, p[2]+oz), n0, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(j+1), rStart+uint32(j))
		}
	}
	if capEnd && radiiU[nPts-1] > 1e-6 && radiiV[nPts-1] > 1e-6 {
		last := nPts - 1
		t := tangents[last]
		n1 := mdnchNorm3(t[0], t[1], t[2])
		p := pts[last]
		u, v := uVecs[last], vVecs[last]
		cIdx := s.addVert(mdnchV3(p[0], p[1], p[2]), n1, mdnchV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ox := u[0]*ca*radiiU[last] + v[0]*sa*radiiV[last]
			oy := u[1]*ca*radiiU[last] + v[1]*sa*radiiV[last]
			oz := u[2]*ca*radiiU[last] + v[2]*sa*radiiV[last]
			s.addVert(mdnchV3(p[0]+ox, p[1]+oy, p[2]+oz), n1, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(j), rStart+uint32(j+1))
		}
	}
}

func (s *mdnchSubmesh) addSweptPipe(pts [][3]float64, radius float64, segs int, capStart, capEnd bool) {
	radii := make([]float64, len(pts))
	for i := range radii {
		radii[i] = radius
	}
	s.addSweptPipeVar(pts, radii, radii, segs, capStart, capEnd)
}

// addTorusXZ builds a horizontal torus ring centered at (cx, cy, cz).
func (s *mdnchSubmesh) addTorusXZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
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
			n := mdnchNorm3(cp*ct, sp, cp*st)
			s.addVert(mdnchV3(px, py, pz), n, mdnchV2(u, v))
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

// addSphere adds a UV sphere centered at (cx, cy, cz).
func (s *mdnchSubmesh) addSphere(cx, cy, cz, radius float64, rings, segs int) {
	if radius <= 0 || rings < 3 || segs < 4 {
		return
	}
	stride := uint32(segs + 1)
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			s.addVert(
				mdnchV3(cx+nx*radius, cy+ny*radius, cz+nz*radius),
				mdnchNorm3(nx, ny, nz),
				mdnchV2(u, v),
			)
		}
	}
	for i := 0; i < rings; i++ {
		r0 := baseIdx + uint32(i)*stride
		r1 := baseIdx + uint32(i+1)*stride
		for j := 0; j < segs; j++ {
			a := r0 + uint32(j)
			b := r1 + uint32(j)
			c := r1 + uint32(j+1)
			d := r0 + uint32(j+1)
			s.indices = append(s.indices, a, c, b, a, d, c)
		}
	}
}

// addLatheY revolves a 2D (radius, y) profile around the vertical axis at (cx, cz).
func (s *mdnchSubmesh) addLatheY(cx, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	nProf := len(profile)
	if nProf < 2 || segs < 4 {
		return
	}
	stride := uint32(segs + 1)
	baseIdx := uint32(len(s.positions))
	for i := 0; i < nProf; i++ {
		vCoord := float64(i) / float64(nProf-1)
		r := math.Max(profile[i][0], 1e-5)
		y := profile[i][1]

		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nProf-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal in (r, y) plane is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Sqrt(nr*nr + ny*ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/nl, ny/nl
		}

		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(
				mdnchV3(cx+r*ca, y, cz+r*sa),
				mdnchNorm3(ca*nr, ny, sa*nr),
				mdnchV2(uCoord, vCoord),
			)
		}
	}
	for i := 0; i < nProf-1; i++ {
		r0 := baseIdx + uint32(i)*stride
		r1 := baseIdx + uint32(i+1)*stride
		for j := 0; j < segs; j++ {
			a := r0 + uint32(j)
			b := r1 + uint32(j)
			c := r1 + uint32(j+1)
			d := r0 + uint32(j+1)
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
	if capBot && profile[0][0] > 1e-5 {
		y0 := profile[0][1]
		r0 := profile[0][0]
		nDown := math3d.Vec3{Y: -1}
		cIdx := s.addVert(mdnchV3(cx, y0, cz), nDown, mdnchV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mdnchV3(cx+r0*ca, y0, cz+r0*sa), nDown, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(j), rStart+uint32(j+1))
		}
	}
	if capTop && profile[nProf-1][0] > 1e-5 {
		y1 := profile[nProf-1][1]
		r1 := profile[nProf-1][0]
		nUp := math3d.Vec3{Y: 1}
		cIdx := s.addVert(mdnchV3(cx, y1, cz), nUp, mdnchV2(0.5, 0.5))
		rStart := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mdnchV3(cx+r1*ca, y1, cz+r1*sa), nUp, mdnchV2(0.5+0.5*ca, 0.5+0.5*sa))
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rStart+uint32(j+1), rStart+uint32(j))
		}
	}
}

// addBarleyTwistY generates a classic medieval turned helical barley-twist column shaft.
func (s *mdnchSubmesh) addBarleyTwistY(cx, y0, y1, cz, coreR, helixAmp, turns float64, vSteps, segs int) {
	if y1 <= y0 || vSteps < 4 || segs < 6 {
		return
	}
	pts := make([][3]float64, vSteps+1)
	radii := make([]float64, vSteps+1)
	for i := 0; i <= vSteps; i++ {
		t := float64(i) / float64(vSteps)
		y := mdnchLerp(y0, y1, t)
		// Smoothly taper helical offset to 0 at both ends so it joins collars cleanly.
		env := math.Sin(t * math.Pi)
		amp := helixAmp * env
		phase := t * turns * 2 * math.Pi
		pts[i] = [3]float64{
			cx + amp*math.Cos(phase),
			y,
			cz + amp*math.Sin(phase),
		}
		radii[i] = coreR * (1.0 + 0.10*env)
	}
	s.addSweptPipeVar(pts, radii, radii, segs, true, true)
}

// addRoundedCushion builds a softly crowned, beveled trapezoidal or rectangular upholstered seat cushion.
func (s *mdnchSubmesh) addRoundedCushion(cx, yBot, cz, wFront, wBack, depth, thick, crown float64, nx, nz int) {
	if nx < 4 || nz < 4 || thick <= 0 || depth <= 0 {
		return
	}
	// Build top dome grid and bottom flat grid, then stitch perimeter sides.
	stride := uint32(nx + 1)

	evalXZ := func(ix, iz int) (x, z, edgeDist float64) {
		u := float64(ix)/float64(nx)*2 - 1 // -1..1 left..right
		v := float64(iz)/float64(nz)*2 - 1 // -1..1 back..front (+Z is front)
		tFront := (v + 1) * 0.5
		w := mdnchLerp(wBack, wFront, tFront)
		// Slight corner rounding via superellipse squeeze.
		r2 := u*u + v*v
		if r2 > 1e-6 {
			// Blend square and circle slightly at corners for soft upholstery silhouette.
			sq := math.Max(math.Abs(u), math.Abs(v))
			rad := math.Sqrt(r2)
			blend := 0.12
			scale := mdnchLerp(1.0, sq/rad, blend)
			u *= scale
			v *= scale
		}
		x = cx + u*(w*0.5)
		z = cz + v*(depth*0.5)
		edgeDist = math.Max(math.Abs(u), math.Abs(v))
		return x, z, mdnchClamp(edgeDist, 0, 1)
	}

	topBase := uint32(len(s.positions))
	for iz := 0; iz <= nz; iz++ {
		for ix := 0; ix <= nx; ix++ {
			x, z, ed := evalXZ(ix, iz)
			// Smooth dome rise in center, rounded bevel drop at perimeter.
			bevel := 1.0 - math.Pow(ed, 4.0)
			y := yBot + thick*0.55 + (thick*0.45+crown)*math.Sqrt(math.Max(bevel, 0.02))
			// Approximate smooth outward-upward normal.
			u := float64(ix)/float64(nx)*2 - 1
			v := float64(iz)/float64(nz)*2 - 1
			slope := math.Pow(ed, 3.0) * 0.55
			n := mdnchNorm3(u*slope, 1.0, v*slope)
			s.addVert(mdnchV3(x, y, z), n, mdnchV2(float64(ix)/float64(nx), float64(iz)/float64(nz)))
		}
	}
	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			a := topBase + uint32(iz)*stride + uint32(ix)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			s.indices = append(s.indices, a, d, c, a, c, b)
		}
	}

	// Bottom face.
	botBase := uint32(len(s.positions))
	nDown := math3d.Vec3{Y: -1}
	for iz := 0; iz <= nz; iz++ {
		for ix := 0; ix <= nx; ix++ {
			x, z, _ := evalXZ(ix, iz)
			s.addVert(mdnchV3(x, yBot, z), nDown, mdnchV2(float64(ix)/float64(nx), float64(iz)/float64(nz)))
		}
	}
	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			a := botBase + uint32(iz)*stride + uint32(ix)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}

	// Stitch perimeter walls cleanly using boundary coordinates.
	stitchEdge := func(p0Top, p1Top, p1Bot, p0Bot [3]float64) {
		s.addQuadFlat(p0Bot, p1Bot, p1Top, p0Top)
	}
	topPos := func(ix, iz int) [3]float64 {
		v := s.positions[topBase+uint32(iz)*stride+uint32(ix)]
		return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	botPos := func(ix, iz int) [3]float64 {
		v := s.positions[botBase+uint32(iz)*stride+uint32(ix)]
		return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	// Front edge (iz = nz, ix: 0 -> nx)
	for ix := 0; ix < nx; ix++ {
		stitchEdge(topPos(ix, nz), topPos(ix+1, nz), botPos(ix+1, nz), botPos(ix, nz))
	}
	// Back edge (iz = 0, ix: nx -> 0)
	for ix := nx; ix > 0; ix-- {
		stitchEdge(topPos(ix, 0), topPos(ix-1, 0), botPos(ix-1, 0), botPos(ix, 0))
	}
	// Right edge (ix = nx, iz: nz -> 0)
	for iz := nz; iz > 0; iz-- {
		stitchEdge(topPos(nx, iz), topPos(nx, iz-1), botPos(nx, iz-1), botPos(nx, iz))
	}
	// Left edge (ix = 0, iz: 0 -> nz)
	for iz := 0; iz < nz; iz++ {
		stitchEdge(topPos(0, iz), topPos(0, iz+1), botPos(0, iz+1), botPos(0, iz))
	}
}

// addRoundCushion builds a circular tufted/crowned bistro seat pad.
func (s *mdnchSubmesh) addRoundCushion(cx, yBot, cz, radius, thick, crown float64, rings, segs int) {
	if radius <= 0 || thick <= 0 || rings < 3 || segs < 8 {
		return
	}
	// Build a lathe profile from bottom center -> bottom outer -> rounded edge -> top dome -> top center.
	profile := make([][2]float64, 0, rings+5)
	profile = append(profile, [2]float64{radius * 0.94, yBot})
	profile = append(profile, [2]float64{radius, yBot + thick*0.28})
	profile = append(profile, [2]float64{radius, yBot + thick*0.72})
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings) // 0 = rim, 1 = center
		r := radius * math.Cos(t*math.Pi*0.5)
		y := yBot + thick + crown*math.Sin(t*math.Pi*0.5)
		profile = append(profile, [2]float64{math.Max(r, 1e-4), y})
	}
	s.addLatheY(cx, cz, profile, segs, true, true)
}

// ============================================================================
// Style 1: Medieval Carved High-Back Oak Banquet Chair
// ============================================================================

func mdnchBuildMedieval(b *mdnchBuckets, opts mdnchOptions, rng *mdnchRNG) {
	w := opts.width
	d := opts.depth
	h := opts.height

	seatH := mdnchClamp(h*0.44, h*0.30, h*0.56)
	legS := mdnchClamp(math.Min(w, d)*0.088, 0.032, 0.056)
	xLeg := w*0.5 - legS*0.55
	zFront := d*0.5 - legS*0.55
	zBack := -d*0.5 + legS*0.55
	apronH := mdnchClamp(seatH*0.16, 0.055, 0.085)
	apronY := seatH - apronH*0.5 - 0.015
	stretcherY := seatH * 0.30
	jitter := rng.rangeFloat(-0.002, 0.002)

	// --- Front legs: bun foot + square lower block + turned barley-twist shaft + square upper block ---
	for _, sx := range []float64{-1, 1} {
		lx := sx * xLeg
		// Turned bun foot at floor.
		footH := seatH * 0.11
		b.woodPrimary.addLatheY(lx, zFront, [][2]float64{
			{legS * 0.38, 0.0},
			{legS * 0.60, footH * 0.45},
			{legS * 0.56, footH * 0.78},
			{legS * 0.40, footH},
		}, 14, true, true)

		// Lower square tenon block for stretcher joinery.
		lowBlockBot := footH
		lowBlockTop := stretcherY + legS*0.65
		b.woodPrimary.addBox(lx, (lowBlockBot+lowBlockTop)*0.5, zFront, legS*1.02, lowBlockTop-lowBlockBot, legS*1.02)

		// Upper square tenon block under seat apron.
		upBlockBot := seatH - apronH - legS*0.45
		upBlockTop := seatH - 0.012
		b.woodPrimary.addBox(lx, (upBlockBot+upBlockTop)*0.5, zFront, legS*1.04, upBlockTop-upBlockBot, legS*1.04)

		// Turned collar rings framing the barley-twist shaft.
		b.woodAccent.addCylinderY(lx, lowBlockTop, zFront, legS*0.50, legS*0.44, 0.014, 12, true, true)
		b.woodAccent.addCylinderY(lx, upBlockBot-0.014, zFront, legS*0.44, legS*0.50, 0.014, 12, true, true)

		// Helical barley-twist shaft.
		twistY0 := lowBlockTop + 0.012
		twistY1 := upBlockBot - 0.012
		if twistY1 > twistY0+0.02 {
			b.woodPrimary.addBarleyTwistY(lx, twistY0, twistY1, zFront, legS*0.33, legS*0.14, 2.5, 22, 10)
		}
	}

	// --- Rear legs / tall continuous backrest stiles ---
	stileTopY := h * 0.90
	backRakeZ := -d * 0.06 // slight ergonomic backward rake above seat
	for _, sx := range []float64{-1, 1} {
		lx := sx * xLeg
		// Lower solid square post up to seat.
		b.woodPrimary.addBox(lx, seatH*0.5, zBack, legS, seatH, legS)

		// Upper backrest stile rising with subtle rake.
		segCount := 6
		for k := 0; k < segCount; k++ {
			t0 := float64(k) / float64(segCount)
			t1 := float64(k+1) / float64(segCount)
			y0 := mdnchLerp(seatH, stileTopY, t0)
			y1 := mdnchLerp(seatH, stileTopY, t1)
			z0 := zBack + backRakeZ*t0
			z1 := zBack + backRakeZ*t1
			dy := y1 - y0
			dz := z1 - z0
			segLen := math.Sqrt(dy*dy + dz*dz)
			pitch := math.Atan2(dz, dy)
			b.woodPrimary.addRotatedBox(lx, (y0+y1)*0.5, (z0+z1)*0.5, legS*0.96, segLen*1.04, legS*0.92, -pitch, 0, 0)
		}

		// Carved acorn/crown finial atop each rear stile.
		finialBaseY := stileTopY
		finialTopY := h * 0.985
		finialZ := zBack + backRakeZ
		fh := finialTopY - finialBaseY
		b.woodAccent.addLatheY(lx, finialZ, [][2]float64{
			{legS * 0.54, finialBaseY},
			{legS * 0.42, finialBaseY + fh*0.18},
			{legS * 0.56, finialBaseY + fh*0.42},
			{legS * 0.48, finialBaseY + fh*0.70},
			{legS * 0.24, finialBaseY + fh*0.90},
			{legS * 0.06, finialTopY},
		}, 14, true, true)
	}

	// --- H-Stretcher + Front decorative stretcher ---
	stThick := legS * 0.62
	// Side stretchers connecting front & rear legs.
	for _, sx := range []float64{-1, 1} {
		b.woodPrimary.addBox(sx*xLeg, stretcherY, (zFront+zBack)*0.5, stThick, stThick*1.15, zFront-zBack)
	}
	// Center cross-stretcher with turned central medallion.
	midZ := (zFront + zBack) * 0.5
	b.woodPrimary.addTube([3]float64{-xLeg, stretcherY, midZ}, [3]float64{xLeg, stretcherY, midZ}, stThick*0.45, stThick*0.45, 10, true, true)
	b.woodAccent.addSphere(0, stretcherY, midZ, stThick*0.78, 8, 12)
	// Front turned stretcher rail.
	b.woodPrimary.addTube([3]float64{-xLeg, stretcherY + 0.025, zFront}, [3]float64{xLeg, stretcherY + 0.025, zFront}, stThick*0.42, stThick*0.42, 10, true, true)
	b.woodAccent.addSphere(0, stretcherY+0.025, zFront, stThick*0.72, 8, 12)
	// Rear lower stretcher rail.
	b.woodPrimary.addBox(0, stretcherY, zBack, xLeg*2, stThick*0.95, stThick*0.85)

	// --- Seat apron rails + wrought-iron corner brackets ---
	railT := legS * 0.65
	b.woodPrimary.addBox(0, apronY, zFront, xLeg*2, apronH, railT)
	b.woodPrimary.addBox(0, apronY, zBack, xLeg*2, apronH, railT)
	b.woodPrimary.addBox(-xLeg, apronY, midZ, railT, apronH, zFront-zBack)
	b.woodPrimary.addBox(xLeg, apronY, midZ, railT, apronH, zFront-zBack)

	// Wrought-iron corner reinforcement plates beneath the seat apron.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (xLeg - railT*0.85)
			bz := midZ + sz*((zFront-zBack)*0.5-railT*0.85)
			b.metalHardware.addRotatedBox(bx, apronY-apronH*0.25, bz, 0.065, 0.008, 0.024, 0, sx*sz*math.Pi*0.25, 0)
		}
	}

	// --- Seat plank deck ---
	deckThick := 0.024
	deckY := seatH - deckThick*0.5
	b.seatBase.addBox(0, deckY, 0, w*0.98, deckThick, d*0.96)
	// Molded front bullnose trim.
	b.woodAccent.addTube(
		[3]float64{-w * 0.49, seatH - deckThick*0.45, d * 0.48},
		[3]float64{w * 0.49, seatH - deckThick*0.45, d * 0.48},
		deckThick*0.52, deckThick*0.52, 10, true, true,
	)

	// --- Upholstered crimson leather seat cushion & brass studs (when -cushion=true) ---
	if opts.cushion {
		cushThick := mdnchClamp(h*0.048, 0.032, 0.056)
		b.cushion.addRoundedCushion(0, seatH-0.002, 0.005+jitter, w*0.94, w*0.88, d*0.90, cushThick, cushThick*0.28, 10, 10)

		// Leather piping welt along front & sides.
		weltY := seatH + cushThick*0.18
		b.cushionTrim.addBox(0, weltY, d*0.455, w*0.93, 0.010, 0.010)
		b.cushionTrim.addBox(-w*0.465, weltY, 0.005, 0.010, 0.010, d*0.88)
		b.cushionTrim.addBox(w*0.465, weltY, 0.005, 0.010, 0.010, d*0.88)

		// Brass upholstery dome studs along front & side seat edges.
		studR := mdnchClamp(w*0.014, 0.0055, 0.009)
		studY := seatH - deckThick*0.35
		nFrontStuds := 9
		for i := 0; i < nFrontStuds; i++ {
			t := float64(i) / float64(nFrontStuds-1)
			sx := mdnchLerp(-w*0.44, w*0.44, t)
			b.metalHardware.addSphere(sx, studY, d*0.485+studR*0.3, studR, 6, 8)
		}
		nSideStuds := 7
		for _, side := range []float64{-1, 1} {
			for i := 1; i < nSideStuds-1; i++ {
				t := float64(i) / float64(nSideStuds-1)
				sz := mdnchLerp(-d*0.42, d*0.42, t)
				b.metalHardware.addSphere(side*(w*0.49+studR*0.3), studY, sz, studR, 6, 8)
			}
		}
	}

	// --- High carved backrest: lower rail, center panel/splats, upper crest rail & carved crest finial ---
	backBotY := seatH + (stileTopY-seatH)*0.20
	backTopY := stileTopY - 0.045
	backSpanW := xLeg*2 - legS*0.7
	backZAt := func(y float64) float64 {
		t := mdnchClamp((y-seatH)/(stileTopY-seatH), 0, 1)
		return zBack + backRakeZ*t
	}
	backPitch := math.Atan2(backRakeZ, stileTopY-seatH)

	// Lower & upper horizontal oak rails.
	b.woodPrimary.addRotatedBox(0, backBotY, backZAt(backBotY), backSpanW, 0.048, legS*0.72, -backPitch, 0, 0)
	b.woodPrimary.addRotatedBox(0, backTopY, backZAt(backTopY), backSpanW, 0.056, legS*0.76, -backPitch, 0, 0)

	// Carved arched pediment crest rail & central gothic finial rising to exact overall height h.
	crestBaseY := backTopY + 0.025
	crestPeakY := h
	crestH := crestPeakY - crestBaseY
	nCrestSegs := 7
	for i := 0; i < nCrestSegs; i++ {
		t := (float64(i) + 0.5) / float64(nCrestSegs)
		cx := mdnchLerp(-backSpanW*0.46, backSpanW*0.46, t)
		arch := math.Sin(t * math.Pi)
		segH := crestH * (0.35 + 0.65*arch)
		cy := crestBaseY + segH*0.5
		b.woodAccent.addRotatedBox(cx, cy, backZAt(cy), backSpanW/float64(nCrestSegs)*1.08, segH, legS*0.64, -backPitch, 0, 0)
	}
	// Central carved medallion / fleur-de-lis crest boss.
	bossY := crestBaseY + crestH*0.55
	b.woodAccent.addSphere(0, bossY, backZAt(bossY)+legS*0.32, legS*0.52, 8, 12)

	// Backrest center fill: crimson leather upholstered panel with brass studs when cushioned, else carved oak gothic splats.
	panelMidY := (backBotY + backTopY) * 0.5
	panelH := (backTopY - backBotY) * 0.90
	panelW := backSpanW * 0.84
	if opts.cushion {
		// Recessed wooden backing board.
		b.woodPrimary.addRotatedBox(0, panelMidY, backZAt(panelMidY)-0.008, panelW, panelH, 0.016, -backPitch, 0, 0)
		// Plush crimson leather backrest pad.
		b.cushion.addRotatedBox(0, panelMidY, backZAt(panelMidY)+0.012, panelW*0.94, panelH*0.92, 0.026, -backPitch, 0, 0)
		// Brass studs framing the backrest leather panel.
		studR := mdnchClamp(w*0.012, 0.005, 0.008)
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < 6; i++ {
				t := float64(i) / 5.0
				sy := mdnchLerp(panelMidY-panelH*0.42, panelMidY+panelH*0.42, t)
				b.metalHardware.addSphere(sx*panelW*0.43, sy, backZAt(sy)+0.025, studR, 6, 8)
			}
		}
	} else {
		// Three carved vertical oak gothic splats with decorative diamond bosses.
		for _, sx := range []float64{-0.30, 0.0, 0.30} {
			splatW := panelW * 0.17
			if sx == 0 {
				splatW = panelW * 0.24
			}
			b.woodAccent.addRotatedBox(sx*panelW, panelMidY, backZAt(panelMidY), splatW, panelH, 0.018, -backPitch, 0, 0)
		}
		b.woodAccent.addRotatedBox(0, panelMidY, backZAt(panelMidY)+0.010, panelW*0.18, panelW*0.18, 0.016, -backPitch, 0, math.Pi*0.25)
	}
}

// ============================================================================
// Style 2: Classic Bentwood Parisian Thonet Bistro Chair
// ============================================================================

func mdnchBuildBistro(b *mdnchBuckets, opts mdnchOptions, rng *mdnchRNG) {
	w := opts.width
	d := opts.depth
	h := opts.height

	seatH := mdnchClamp(h*0.50, h*0.36, h*0.58)
	seatR := math.Min(w, d) * 0.48
	tubeR := mdnchClamp(seatR*0.068, 0.012, 0.020)
	rimMinorR := tubeR * 1.15
	jitter := rng.rangeFloat(-0.0015, 0.0015)

	// --- Circular steam-bent beechwood seat rim ---
	b.woodPrimary.addTorusXZ(0, seatH-rimMinorR*0.5, 0, seatR-rimMinorR*0.5, rimMinorR, 32, 12)

	// --- Circular cane-woven seat disk ---
	caneY := seatH - rimMinorR*0.4
	caneR := seatR - rimMinorR*0.85
	b.seatBase.addCylinderY(0, caneY-0.008, 0, caneR, caneR, 0.012, 28, true, true)
	// Subtle criss-cross rattan weave ribs across the cane seat surface.
	nRibs := 7
	for i := -nRibs / 2; i <= nRibs/2; i++ {
		off := float64(i) * (caneR * 1.45 / float64(nRibs))
		halfChord := math.Sqrt(math.Max(caneR*caneR-off*off, 0.0004))
		if halfChord > 0.02 {
			b.seatBase.addBox(off, caneY+0.005, 0, 0.004, 0.003, halfChord*1.92)
			b.seatBase.addBox(0, caneY+0.005, off, halfChord*1.92, 0.003, 0.004)
		}
	}

	// --- Gently splayed steam-bent front legs ---
	frontAngs := []float64{math.Pi * 0.28, math.Pi * 0.72} // +Z front left & right
	for _, ang := range frontAngs {
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * seatR * 0.88, seatH - rimMinorR, sa * seatR * 0.88}
		p1 := [3]float64{ca * seatR * 0.96, seatH * 0.68, sa * seatR * 0.96}
		p2 := [3]float64{ca * seatR * 1.06, seatH * 0.32, sa * seatR * 1.06}
		p3 := [3]float64{ca * seatR * 1.12, 0.010, sa * seatR * 1.12}
		pts := make([][3]float64, 13)
		rads := make([]float64, 13)
		for i := range pts {
			t := float64(i) / float64(len(pts)-1)
			pts[i] = mdnchCubicBezier(p0, p1, p2, p3, t)
			rads[i] = mdnchLerp(tubeR*1.02, tubeR*0.78, t)
		}
		b.woodPrimary.addSweptPipeVar(pts, rads, rads, 10, true, true)
		// Floor glide tip.
		b.glides.addCylinderY(p3[0], 0, p3[2], tubeR*0.80, tubeR*0.82, 0.012, 10, true, true)
		// Brass carriage bolt head at seat ring attachment.
		b.metalHardware.addSphere(p0[0]*1.04, p0[1], p0[2]*1.04, tubeR*0.34, 6, 8)
	}

	// --- Continuous iconic outer steam-bent U-arch (rear-left foot -> up over crest -> rear-right foot) ---
	rearSpreadBot := seatR * 0.92
	rearSpreadSeat := seatR * 0.76
	backTopZ := -seatR * 1.12
	backSeatZ := -seatR * 0.74
	rearFootZ := -seatR * 1.06

	outerPts := make([][3]float64, 0, 39)
	outerRads := make([]float64, 0, 39)

	// Left leg rising from floor to seat level.
	for i := 0; i <= 8; i++ {
		t := float64(i) / 8.0
		p := mdnchCubicBezier(
			[3]float64{-rearSpreadBot, 0.010, rearFootZ},
			[3]float64{-rearSpreadBot * 0.94, seatH * 0.35, mdnchLerp(rearFootZ, backSeatZ, 0.35)},
			[3]float64{-rearSpreadSeat * 1.02, seatH * 0.72, mdnchLerp(rearFootZ, backSeatZ, 0.78)},
			[3]float64{-rearSpreadSeat, seatH, backSeatZ},
			t,
		)
		outerPts = append(outerPts, p)
		outerRads = append(outerRads, mdnchLerp(tubeR*0.80, tubeR*1.04, t))
	}
	// Sweeping top arch loop from left seat -> top crest -> right seat.
	archH := h - seatH - tubeR
	archSteps := 22
	for i := 1; i < archSteps; i++ {
		t := float64(i) / float64(archSteps)
		ang := math.Pi * (1.0 - t) // pi -> 0
		px := math.Cos(ang) * rearSpreadSeat * (0.96 + 0.06*math.Sin(ang))
		py := seatH + math.Pow(math.Sin(ang), 0.78)*archH
		pz := mdnchLerp(backSeatZ, backTopZ, math.Sin(ang))
		outerPts = append(outerPts, [3]float64{px, py, pz})
		outerRads = append(outerRads, tubeR*1.02)
	}
	// Right leg descending from seat level to floor.
	for i := 0; i <= 8; i++ {
		t := float64(i) / 8.0
		p := mdnchCubicBezier(
			[3]float64{rearSpreadSeat, seatH, backSeatZ},
			[3]float64{rearSpreadSeat * 1.02, seatH * 0.72, mdnchLerp(rearFootZ, backSeatZ, 0.78)},
			[3]float64{rearSpreadBot * 0.94, seatH * 0.35, mdnchLerp(rearFootZ, backSeatZ, 0.35)},
			[3]float64{rearSpreadBot, 0.010, rearFootZ},
			t,
		)
		outerPts = append(outerPts, p)
		outerRads = append(outerRads, mdnchLerp(tubeR*1.04, tubeR*0.80, t))
	}
	b.woodPrimary.addSweptPipeVar(outerPts, outerRads, outerRads, 12, true, true)

	// Rear leg floor glides.
	for _, sx := range []float64{-1, 1} {
		b.glides.addCylinderY(sx*rearSpreadBot, 0, rearFootZ, tubeR*0.80, tubeR*0.82, 0.012, 10, true, true)
	}

	// --- Iconic inner hairpin bentwood arch loop inside the backrest ---
	innerW := rearSpreadSeat * 0.54
	innerPeakY := seatH + archH*0.84
	innerPts := make([][3]float64, 21)
	for i := range innerPts {
		t := float64(i) / float64(len(innerPts)-1)
		ang := math.Pi * (1.0 - t)
		px := math.Cos(ang) * innerW
		py := seatH + math.Pow(math.Sin(ang), 0.85)*(innerPeakY-seatH)
		pz := mdnchLerp(backSeatZ+0.012, backTopZ+0.018, math.Sin(ang))
		innerPts[i] = [3]float64{px, py, pz}
	}
	b.woodAccent.addSweptPipe(innerPts, tubeR*0.76, 10, true, true)

	// --- Curved circular leg stretcher ring ---
	ringY := seatH * 0.36
	ringR := seatR * 0.99
	b.woodAccent.addTorusXZ(0, ringY, -seatR*0.03, ringR, tubeR*0.72, 32, 10)

	// Under-seat diagonal bentwood braces connecting rear stiles to front seat ring.
	for _, sx := range []float64{-1, 1} {
		b.woodAccent.addTube(
			[3]float64{sx * rearSpreadSeat * 0.92, seatH + 0.045, backSeatZ + 0.01},
			[3]float64{sx * seatR * 0.72, seatH - rimMinorR*0.6, 0.02},
			tubeR*0.62, tubeR*0.62, 8, true, true,
		)
		// Brass bolt at rear stile junction.
		b.metalHardware.addSphere(sx*rearSpreadSeat, seatH-rimMinorR*0.4, backSeatZ-tubeR*0.8, tubeR*0.32, 6, 8)
	}

	// --- Tied fabric bistro seat cushion (when -cushion=true) ---
	if opts.cushion {
		cushThick := mdnchClamp(h*0.040, 0.024, 0.046)
		b.cushion.addRoundCushion(0, seatH-0.002, jitter, seatR*0.88, cushThick, cushThick*0.26, 8, 28)
		// Contrast fabric piping ring around the cushion edge.
		b.cushionTrim.addTorusXZ(0, seatH+cushThick*0.50, jitter, seatR*0.88, 0.0055, 28, 8)
		// Two pairs of fabric tie ribbons looping toward the rear backrest stiles.
		for _, sx := range []float64{-1, 1} {
			b.cushionTrim.addTube(
				[3]float64{sx * seatR * 0.56, seatH + cushThick*0.35, -seatR * 0.58},
				[3]float64{sx * rearSpreadSeat * 0.95, seatH + 0.015, backSeatZ + 0.01},
				0.006, 0.005, 6, true, true,
			)
		}
	}
}

// ============================================================================
// Style 3: Sleek Modern Scandinavian Walnut Wishbone Dining Chair
// ============================================================================

func mdnchBuildModern(b *mdnchBuckets, opts mdnchOptions, rng *mdnchRNG) {
	w := opts.width
	d := opts.depth
	h := opts.height

	seatH := mdnchClamp(h*0.48, h*0.35, h*0.56)
	legRTop := mdnchClamp(math.Min(w, d)*0.038, 0.015, 0.024)
	legRBot := legRTop * 0.66
	jitter := rng.rangeFloat(-0.0015, 0.0015)

	xFrontTop := w * 0.45
	xFrontBot := w * 0.50
	zFrontTop := d * 0.44
	zFrontBot := d * 0.48

	xRearTop := w * 0.40
	xRearBot := w * 0.44
	zRearTop := -d * 0.42
	zRearBot := -d * 0.49

	armH := seatH + (h-seatH)*0.68
	crestH := h - legRTop*1.1

	// --- Splayed tapered front legs (rise cleanly up to support the wrap-around armrest ends) ---
	for _, sx := range []float64{-1, 1} {
		// Floor to seat rail.
		pFoot := [3]float64{sx * xFrontBot, 0.008, zFrontBot}
		pSeat := [3]float64{sx * xFrontTop, seatH, zFrontTop}
		pArm := [3]float64{sx * (w * 0.49), armH - 0.012, zFrontTop * 0.42}
		b.woodPrimary.addTube(pFoot, pSeat, legRBot, legRTop, 12, true, true)
		// Sweeping side arm support post rising from front leg to armrest rail.
		b.woodPrimary.addTube(pSeat, pArm, legRTop*0.92, legRTop*0.80, 12, true, true)
		// Felt/brass floor glide.
		b.glides.addCylinderY(pFoot[0], 0, pFoot[2], legRBot*0.96, legRBot*1.0, 0.009, 10, true, true)
	}

	// --- Splayed rear legs bending gracefully upward into the curved wishbone top rail ---
	for _, sx := range []float64{-1, 1} {
		p0 := [3]float64{sx * xRearBot, 0.008, zRearBot}
		p1 := [3]float64{sx * xRearTop, seatH * 0.52, mdnchLerp(zRearBot, zRearTop, 0.55)}
		p2 := [3]float64{sx * xRearTop, seatH * 1.05, zRearTop}
		p3 := [3]float64{sx * (w * 0.36), crestH - 0.015, zRearTop - d*0.10}
		pts := make([][3]float64, 15)
		rads := make([]float64, 15)
		for i := range pts {
			t := float64(i) / float64(len(pts)-1)
			pts[i] = mdnchCubicBezier(p0, p1, p2, p3, t)
			if t < 0.55 {
				rads[i] = mdnchLerp(legRBot, legRTop, t/0.55)
			} else {
				rads[i] = mdnchLerp(legRTop, legRTop*0.84, (t-0.55)/0.45)
			}
		}
		b.woodPrimary.addSweptPipeVar(pts, rads, rads, 12, true, true)
		b.glides.addCylinderY(p0[0], 0, p0[2], legRBot*0.96, legRBot*1.0, 0.009, 10, true, true)
	}

	// --- Tapered walnut seat frame rails & subtle lower side stretchers ---
	railR := legRTop * 0.88
	// Front, back, left, right rounded seat rails.
	b.woodPrimary.addTube([3]float64{-xFrontTop, seatH - railR, zFrontTop}, [3]float64{xFrontTop, seatH - railR, zFrontTop}, railR, railR, 10, true, true)
	b.woodPrimary.addTube([3]float64{-xRearTop, seatH - railR, zRearTop}, [3]float64{xRearTop, seatH - railR, zRearTop}, railR, railR, 10, true, true)
	b.woodPrimary.addTube([3]float64{-xFrontTop, seatH - railR, zFrontTop}, [3]float64{-xRearTop, seatH - railR, zRearTop}, railR, railR, 10, true, true)
	b.woodPrimary.addTube([3]float64{xFrontTop, seatH - railR, zFrontTop}, [3]float64{xRearTop, seatH - railR, zRearTop}, railR, railR, 10, true, true)

	// Minimalist Scandinavian side stretchers.
	stY := seatH * 0.34
	for _, sx := range []float64{-1, 1} {
		fx := mdnchLerp(sx*xFrontBot, sx*xFrontTop, 0.34)
		fz := mdnchLerp(zFrontBot, zFrontTop, 0.34)
		rx := mdnchLerp(sx*xRearBot, sx*xRearTop, 0.34)
		rz := mdnchLerp(zRearBot, zRearTop, 0.34)
		b.woodPrimary.addTube([3]float64{fx, stY, fz}, [3]float64{rx, stY, rz}, legRBot*0.72, legRBot*0.72, 10, true, true)
	}

	// Brushed brass under-seat L-brackets.
	for _, sx := range []float64{-1, 1} {
		b.metalHardware.addBox(sx*(xFrontTop-0.025), seatH-railR*1.6, zFrontTop-0.025, 0.036, 0.006, 0.036)
		b.metalHardware.addBox(sx*(xRearTop-0.025), seatH-railR*1.6, zRearTop+0.025, 0.036, 0.006, 0.036)
	}

	// --- Sweeping curved steam-bent walnut top rail & wrap-around armrests ---
	arcSteps := 26
	arcPts := make([][3]float64, arcSteps+1)
	arcRU := make([]float64, arcSteps+1)
	arcRV := make([]float64, arcSteps+1)
	for i := 0; i <= arcSteps; i++ {
		t := float64(i) / float64(arcSteps)
		// Angle sweeps from right front arm (-0.15*pi) around back (0.5*pi) to left front arm (1.15*pi).
		ang := mdnchLerp(-0.08*math.Pi, 1.08*math.Pi, t)
		px := math.Cos(ang) * (w * 0.50)
		// Back reaches rear crest behind rear legs, sides sweep forward past mid-seat.
		pz := zFrontTop*0.46 - math.Sin(ang)*(d*0.74)
		// Smoothly rises from armrest height at tips to full crest height at center back.
		rise := math.Pow(math.Max(math.Sin(ang), 0), 1.3)
		py := mdnchLerp(armH, crestH, rise)
		arcPts[i] = [3]float64{px, py, pz}
		// Gently flattened ergonomic oval profile at crest, rounder at armrest tips.
		arcRU[i] = legRTop * (0.85 + 0.35*rise)
		arcRV[i] = legRTop * (0.90 + 0.12*rise)
	}
	b.woodPrimary.addSweptPipeVar(arcPts, arcRU, arcRV, 12, true, true)

	// --- Signature sculpted Wishbone / Y-shaped backrest splat ---
	ySplitY := mdnchLerp(seatH, crestH, 0.54)
	zBase := zRearTop
	zSplit := zRearTop - d*0.075
	zTop := zRearTop - d*0.125

	// Lower Y stem rising from center of rear seat rail.
	stemPts := make([][3]float64, 9)
	stemRU := make([]float64, 9)
	stemRV := make([]float64, 9)
	for i := range stemPts {
		t := float64(i) / float64(len(stemPts)-1)
		stemPts[i] = [3]float64{
			0,
			mdnchLerp(seatH-railR*0.4, ySplitY, t),
			mdnchLerp(zBase, zSplit, t),
		}
		stemRU[i] = mdnchLerp(w*0.055, w*0.075, t)
		stemRV[i] = 0.009
	}
	b.woodAccent.addSweptPipeVar(stemPts, stemRU, stemRV, 10, true, true)

	// Left and right upper Y branches sweeping to the curved top rail.
	for _, sx := range []float64{-1, 1} {
		branchPts := make([][3]float64, 10)
		bRU := make([]float64, 10)
		bRV := make([]float64, 10)
		p0 := [3]float64{0, ySplitY - 0.01, zSplit}
		p1 := [3]float64{sx * w * 0.06, mdnchLerp(ySplitY, crestH, 0.38), mdnchLerp(zSplit, zTop, 0.4)}
		p2 := [3]float64{sx * w * 0.14, mdnchLerp(ySplitY, crestH, 0.78), mdnchLerp(zSplit, zTop, 0.85)}
		p3 := [3]float64{sx * w * 0.19, crestH - 0.008, zTop + 0.015}
		for i := range branchPts {
			t := float64(i) / float64(len(branchPts)-1)
			branchPts[i] = mdnchCubicBezier(p0, p1, p2, p3, t)
			bRU[i] = mdnchLerp(w*0.042, w*0.026, t)
			bRV[i] = 0.0085
		}
		b.woodAccent.addSweptPipeVar(branchPts, bRU, bRV, 10, true, true)
	}

	// --- Woven Danish paper-cord seat deck ---
	cordY := seatH - railR*0.65
	nCords := 12
	for i := 0; i < nCords; i++ {
		t := (float64(i) + 0.5) / float64(nCords)
		cz := mdnchLerp(zRearTop+railR, zFrontTop-railR, t)
		rowW := mdnchLerp(xRearTop, xFrontTop, t) * 1.94
		b.seatBase.addBox(0, cordY, cz, rowW, 0.012, (zFrontTop-zRearTop)/float64(nCords)*0.82)
	}

	// --- Sleek tailored cream fabric seat cushion (when -cushion=true) ---
	if opts.cushion {
		cushThick := mdnchClamp(h*0.036, 0.024, 0.044)
		b.cushion.addRoundedCushion(0, seatH-0.002, jitter, xFrontTop*1.86, xRearTop*1.84, (zFrontTop-zRearTop)*0.92, cushThick, cushThick*0.22, 10, 10)
		// Subtle tonal stitched seam trim along front edge.
		b.cushionTrim.addTube(
			[3]float64{-xFrontTop * 0.86, seatH + cushThick*0.45, zFrontTop * 0.88},
			[3]float64{xFrontTop * 0.86, seatH + cushThick*0.45, zFrontTop * 0.88},
			0.0045, 0.0045, 8, true, true,
		)
	}
}

// ============================================================================
// Scene Assembly, Grounding, Materials, and GLB Writing
// ============================================================================

func mdnchBuildScene(opts mdnchOptions) (*scenemodel.Built, mdnchResult, error) {
	b := mdnchNewBuckets()
	rng := mdnchNewRNG(opts.seed)

	switch opts.style {
	case "medieval":
		mdnchBuildMedieval(b, opts, rng)
	case "bistro":
		mdnchBuildBistro(b, opts, rng)
	case "modern":
		mdnchBuildModern(b, opts, rng)
	default:
		return nil, mdnchResult{}, fmt.Errorf("gen mesh diningchair: unsupported style %q", opts.style)
	}

	// Ground entire chair assembly cleanly at y = 0.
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
	var (
		woodPrimaryMat   scenemodel.Material
		woodAccentMat    scenemodel.Material
		seatBaseMat      scenemodel.Material
		cushionMat       scenemodel.Material
		cushionTrimMat   scenemodel.Material
		metalHardwareMat scenemodel.Material
		glidesMat        scenemodel.Material
	)

	switch opts.style {
	case "medieval":
		woodPrimaryMat = scenemodel.Material{
			Name:      "dark_oak_frame",
			BaseColor: math3d.Vec4{X: 0.17, Y: 0.10, Z: 0.06, W: 1},
			Roughness: 0.62,
			Metallic:  0.0,
		}
		woodAccentMat = scenemodel.Material{
			Name:      "carved_oak_accent",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.13, Z: 0.07, W: 1},
			Roughness: 0.54,
			Metallic:  0.0,
		}
		seatBaseMat = scenemodel.Material{
			Name:      "oak_seat_planks",
			BaseColor: math3d.Vec4{X: 0.19, Y: 0.11, Z: 0.06, W: 1},
			Roughness: 0.60,
			Metallic:  0.0,
		}
		cushionMat = scenemodel.Material{
			Name:      "crimson_leather_upholstery",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.07, Z: 0.08, W: 1},
			Roughness: 0.48,
			Metallic:  0.0,
		}
		cushionTrimMat = scenemodel.Material{
			Name:      "crimson_leather_piping",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.05, Z: 0.06, W: 1},
			Roughness: 0.44,
			Metallic:  0.0,
		}
		metalHardwareMat = scenemodel.Material{
			Name:      "aged_brass_studs",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.24, W: 1},
			Roughness: 0.36,
			Metallic:  0.88,
		}
		glidesMat = scenemodel.Material{
			Name:      "wrought_iron_feet",
			BaseColor: math3d.Vec4{X: 0.15, Y: 0.15, Z: 0.16, W: 1},
			Roughness: 0.58,
			Metallic:  0.82,
		}
	case "bistro":
		woodPrimaryMat = scenemodel.Material{
			Name:      "steam_bent_beechwood",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.33, Z: 0.17, W: 1},
			Roughness: 0.38,
			Metallic:  0.0,
		}
		woodAccentMat = scenemodel.Material{
			Name:      "bentwood_arch_beech",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.28, Z: 0.14, W: 1},
			Roughness: 0.40,
			Metallic:  0.0,
		}
		seatBaseMat = scenemodel.Material{
			Name:      "woven_cane_seat",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.63, Z: 0.38, W: 1},
			Roughness: 0.78,
			Metallic:  0.0,
		}
		cushionMat = scenemodel.Material{
			Name:      "parisian_bistro_linen",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.20, Z: 0.18, W: 1},
			Roughness: 0.86,
			Metallic:  0.0,
		}
		cushionTrimMat = scenemodel.Material{
			Name:      "bistro_cushion_ties",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.82, W: 1},
			Roughness: 0.84,
			Metallic:  0.0,
		}
		metalHardwareMat = scenemodel.Material{
			Name:      "brass_carriage_bolts",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.65, Z: 0.28, W: 1},
			Roughness: 0.28,
			Metallic:  0.90,
		}
		glidesMat = scenemodel.Material{
			Name:      "rubber_floor_glides",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1},
			Roughness: 0.82,
			Metallic:  0.0,
		}
	case "modern":
		woodPrimaryMat = scenemodel.Material{
			Name:      "scandinavian_walnut",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.20, Z: 0.11, W: 1},
			Roughness: 0.42,
			Metallic:  0.0,
		}
		woodAccentMat = scenemodel.Material{
			Name:      "walnut_wishbone_splat",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.17, Z: 0.09, W: 1},
			Roughness: 0.40,
			Metallic:  0.0,
		}
		seatBaseMat = scenemodel.Material{
			Name:      "danish_paper_cord",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.70, Z: 0.54, W: 1},
			Roughness: 0.88,
			Metallic:  0.0,
		}
		cushionMat = scenemodel.Material{
			Name:      "cream_fabric_cushion",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.88, Z: 0.81, W: 1},
			Roughness: 0.88,
			Metallic:  0.0,
		}
		cushionTrimMat = scenemodel.Material{
			Name:      "cream_fabric_piping",
			BaseColor: math3d.Vec4{X: 0.83, Y: 0.79, Z: 0.72, W: 1},
			Roughness: 0.85,
			Metallic:  0.0,
		}
		metalHardwareMat = scenemodel.Material{
			Name:      "brushed_brass_brackets",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.64, Z: 0.38, W: 1},
			Roughness: 0.32,
			Metallic:  0.86,
		}
		glidesMat = scenemodel.Material{
			Name:      "felt_floor_glides",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.21, Z: 0.20, W: 1},
			Roughness: 0.92,
			Metallic:  0.0,
		}
	}

	type mdnchEntry struct {
		sub *mdnchSubmesh
		mat scenemodel.Material
	}
	entries := []mdnchEntry{
		{b.woodPrimary, woodPrimaryMat},
		{b.woodAccent, woodAccentMat},
		{b.seatBase, seatBaseMat},
		{b.cushion, cushionMat},
		{b.cushionTrim, cushionTrimMat},
		{b.metalHardware, metalHardwareMat},
		{b.glides, glidesMat},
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
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dining_chair")
	if err := root.AddChild(node); err != nil {
		return nil, mdnchResult{}, fmt.Errorf("gen mesh diningchair: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dining_chair": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dining_chair",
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

	rep := mdnchResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Cushion:   opts.cushion,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdnchCleanVec3(bMin),
		BoundsMax: mdnchCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdnchCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mdnchWriteGLB(outPath string, opts mdnchOptions) (mdnchResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdnchResult{}, errors.New("gen mesh diningchair: output path is required")
	}
	built, rep, err := mdnchBuildScene(opts)
	if err != nil {
		return mdnchResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdnchResult{}, fmt.Errorf("gen mesh diningchair: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdnchResult{}, fmt.Errorf("gen mesh diningchair: mkdir: %w", err)
	}
	if err := mdnchWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdnchResult{}, fmt.Errorf("gen mesh diningchair: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdnchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdiningchair-*.tmp")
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
